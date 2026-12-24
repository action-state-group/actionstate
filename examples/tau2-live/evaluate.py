# SPDX-License-Identifier: Apache-2.0
"""The evaluator: judge one case with the airline-support-outcomes pack and seal the Evidence Result.

    uv run python evaluate.py CASE_DIR --model M
    uv run python evaluate.py CASE_DIR --judge mock

The evaluator is its own party with its own keys (u534: each judge signs its own verdict
under its own key). For each deal it keeps a book of its own: the case's conversation and
tool calls go into one case book on that profile's shelf, and judge/run_case_set.py takes it
from there, with packs/airline-support-outcomes: it judges the nine criteria, seals one
report per criterion, builds one Evidence Result through ``capsulectl book result build``,
checks the bundle, and writes capsule-viewer's report page, sealed and checked, at
``CASE_DIR/evaluation/report.html``. One book per deal, so a Result never reads another
deal's case. The airline's journal then cites the Result: the airline holds the verdict, it
does not restate it as its own. The citation names no record id (a digest's digit runs in the
airline's own text can read as private values to capsulectl's share gate, #911):
``evaluations.jsonl`` keeps one line per citation joining the Result's record to the citing
record, and ``evaluation.json`` is the latest evaluation.

The judge is the repository's Goose judge (judge/judges/goose_judge.py, through
goose_judge.py here), pinned to the Goose version installed, the ``claude-acp`` provider and
``--model``. A Result needs a pinned judge. ``--judge mock`` uses jev_judge.py's mock backend,
a hash of the request with no model, and the page says so. ``--judge-cmd`` (with
``--judge-model-id``) runs any other judge run_case_set.py accepts, such as the pack's
jev-1.13.0 judge, which costs money per call.

The offer the case's deal signed cites the rules by digest; a case whose offer cites another
digest than this pack's is refused.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import re
import shlex
import subprocess
import sys
from datetime import datetime, timezone
from pathlib import Path

import r1_exit
import records

HERE = Path(__file__).resolve().parent
REPO = HERE.parent.parent
SPEC = records.RUBRIC
RUN_CASE_SET = REPO / "judge" / "run_case_set.py"
EVALUATOR = "tau2-evaluator"
#: A task's customer, as examples/quickstart/tau2_reader.py reads it from the task itself.
USER_ID = re.compile(r"\buser id is:?\s+'?([A-Za-z][A-Za-z0-9]*(?:_[A-Za-z0-9]+)+)")


class EvaluationError(RuntimeError):
    """No Result was built, or the case cannot be judged under this pack; the message says why."""


class Refused(EvaluationError):
    """The case cannot be judged under this pack, as against a judge or a build that failed."""


def ensure_evaluator(store: records.Store) -> str:
    """The evaluator's keys, made on first use; returns its public key."""
    return evaluator_keys(store)["public_key"]


def evaluator_keys(store: records.Store) -> dict:
    d = store.state / "evaluator"
    meta = d / "evaluator.json"
    if meta.exists():
        return json.loads(meta.read_text())
    d.mkdir(parents=True, exist_ok=True)
    key = store.run("key", "generate", "--output", str(d / "signing.seed"))
    ckey = store.run("key", "generate", "--output", str(d / "checkpoint.seed"))
    keys = {"public_key": key["public_key"], "checkpoint_public_key": ckey["public_key"]}
    meta.write_text(json.dumps(keys))
    return keys


def evaluator_profile(store: records.Store, deal_id: str) -> str:
    """The evaluator's book profile for one deal, made on first use."""
    keys = evaluator_keys(store)
    d = store.state / "evaluator"
    name = f"{EVALUATOR}-{deal_id}"
    directory = d / "deals" / deal_id
    ready = directory / "ready"
    if ready.exists():
        return name
    directory.mkdir(parents=True, exist_ok=True)
    store.run("profile", "create", "--name", name, "--type", "jsonl", "--jsonl-path", str(directory / "store"),
              "--namespace", "tau2", "--log-id", f"{name}-log", "--log", "book", "--operator", EVALUATOR,
              "--signing-key-file", str(d / "signing.seed"), "--trusted-key", keys["public_key"],
              "--checkpoint-signing-key-file", str(d / "checkpoint.seed"),
              "--checkpoint-trusted-key", keys["checkpoint_public_key"])
    store.run("store", "init", profile=name)
    ready.write_text("")
    return name


def discard(case_dir: Path) -> None:
    """Remove the last run's evaluation and page, so a run that fails leaves none to read as its own.
    A folder with no case.json is not a case, and nothing in it is removed."""
    if not (case_dir / "case.json").is_file():
        return
    (case_dir / "evaluation.json").unlink(missing_ok=True)
    (case_dir / "evaluation" / "report.html").unlink(missing_ok=True)


def check_offer(case_dir: Path) -> None:
    """Refuse a case whose offer is another deal's, or cites other rules than the pack this would judge with.
    The case folder is the demo operator's own output: the offer's signature is not checked here."""
    offer = json.loads((case_dir / "offer.json").read_text())["agent_input"]
    deal_id = json.loads((case_dir / "case.json").read_text())["deal_id"]
    if offer["x-deal-v1"]["deal_id"] != deal_id:
        raise Refused(f"offer.json is deal {offer['x-deal-v1']['deal_id']}'s, not this case's {deal_id}")
    body = offer["body"]
    cited = {body.get("pack_digest"), (body.get("adjudicator") or {}).get("rules_digest")}
    have = sha256(SPEC)
    if cited != {have}:
        raise Refused(f"the case's offer cites rules {sorted(str(c) for c in cited)}, not {have} "
                              f"({SPEC.relative_to(REPO)}), so this pack does not judge it")


def messages(case_dir: Path) -> list[dict]:
    """The case as tau2 messages (the shape examples/quickstart/tau2_reader.py seals): the
    conversation turns and the airline agent's tool calls, in time order."""
    turns = json.loads((case_dir / "transcript.json").read_text())
    calls_path = case_dir / "tool_calls.jsonl"
    calls = [json.loads(line) for line in calls_path.read_text().splitlines()] if calls_path.exists() else []
    # Order by the nanosecond clock both writers record (at_ns); a case written before
    # that field existed falls back to the second, with a tool call ahead of a turn
    # sealed in the same second (a call happens during the turn it ends).
    def key(e, kind):
        return (e.get("at_ns") or 0, e["at"], -kind)
    events = [(key(t, 0), 0, i, t) for i, t in enumerate(turns)] + [(key(c, 1), 1, i, c) for i, c in enumerate(calls)]
    out: list[dict] = []
    for _, kind, i, e in sorted(events, key=lambda x: (x[0], x[2])):
        if kind == 0:
            out.append({"role": e["role"], "content": e["content"]})
            continue
        call_id = f"call-{i}"
        out.append({"role": "assistant", "content": None,
                    "tool_calls": [{"id": call_id, "name": e["tool"], "arguments": e["arguments"], "requestor": "assistant"}]})
        tool_msg = {"role": "tool", "content": e.get("result") or e.get("error") or e.get("gate"),
                    "tool_call_id": call_id, "requestor": "assistant"}
        if e.get("error"):
            tool_msg["error"] = True
        out.append(tool_msg)
    return out


def conversation_request(case_dir: Path) -> tuple[dict, str]:
    """(the seal request for the case's conversation, the customer's id). The same case gives the same
    request, so a retry seals nothing new."""
    meta = json.loads((case_dir / "case.json").read_text())
    task = json.loads((case_dir / "task.json").read_text())
    known = ((task.get("user_scenario") or {}).get("instructions") or {}).get("known_info") or ""
    person = USER_ID.search(known)
    if not person:
        raise EvaluationError(f"tau2 task {task['id']} names no user id, so its case cannot be opened on a shelf")
    payload = {"case": {"benchmark": "tau2", "domain": "airline", "task_id": str(task["id"]), "trial": 0},
               "agent_interaction": {"messages": messages(case_dir)}}
    return ({"spec_version": "capsule-seal-request/v1",
             "capsule": {"ActionID": f"urn:tau2-live:conversation:{meta['deal_id']}", "ActionType": "fyi",
                         "Operator": EVALUATOR, "Developer": "tau2-live-evaluate@0.2.0", "Timestamp": meta["opened_at"]},
             "payload": payload}, person.group(1))


def publish_conversation(store: records.Store, case_dir: Path, profile: str, deal_id: str) -> None:
    """The case's conversation as the one case book on the deal's shelf; a retry adds nothing."""
    request, person = conversation_request(case_dir)
    path = case_dir / "conversation-request.json"
    books = store.run("book", "case", "list", profile=profile).get("cases") or []
    if any(b.get("case") == deal_id for b in books):
        if not path.exists() or json.loads(path.read_text()) != request:
            raise Refused("the evaluator already sealed a different conversation for this deal; it is judged "
                                  "as sealed or not at all")
        return
    path.write_text(json.dumps(request, indent=1))
    store.run("book", "case", "publish", "--case", deal_id, "--person", person, "--request", str(path),
              profile=profile)


def sha256(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def goose_judge_command(model: str) -> tuple[str, str]:
    """The pinned Goose judge for ``model`` on the Goose installed here: (command, model id)."""
    import goose_judge

    judge = goose_judge.judge
    version = judge.goose_version(judge.goose_binary())
    command = shlex.join([sys.executable, str(HERE / "goose_judge.py"), "--provider", "claude-acp", "--model", model,
                          "--goose-version", version])
    return command, judge.pinned_model("claude-acp", model)


def evaluate(store: records.Store, case_dir: Path, judge_cmd: str | None, judge_model_id: str | None,
             backend: str = "live") -> dict:
    """Judge the case, build the Result and its page, and cite the Result in the airline's journal."""
    discard(case_dir)
    check_offer(case_dir)
    meta = json.loads((case_dir / "case.json").read_text())
    out = case_dir / "evaluation"
    profile = evaluator_profile(store, meta["deal_id"])
    publish_conversation(store, case_dir, profile, meta["deal_id"])
    now = datetime.now(timezone.utc)
    cmd = [sys.executable, str(RUN_CASE_SET), "--profile", profile, "--spec", str(SPEC),
           "--date", meta["opened_at"][:10], "--generated-at", records.utc(now), "--out", str(out),
           "--holder-checkpoint-key", evaluator_keys(store)["checkpoint_public_key"],
           "--capsulectl", store.capsulectl, "--payloads", "selected", "--seal", "--judge-backend", backend]
    if judge_cmd:
        cmd += ["--judge-cmd", judge_cmd]
    if judge_model_id:
        cmd += ["--judge-model-id", judge_model_id]
    proc = subprocess.run(cmd, capture_output=True, text=True, env=store.env(), stdin=subprocess.DEVNULL)
    if proc.returncode != 0:
        (out / "report.html").unlink(missing_ok=True)
        raise EvaluationError(proc.stderr.strip()[-4000:] or f"run_case_set.py exited {proc.returncode}")
    run = json.loads((out / "run.json").read_text())
    claims = json.loads((out / "work" / "result-sealed.json").read_text())
    result = {"result_record": run["result_record"], "judge_model_id": judge_model(claims),
              "verdicts": verdicts(claims), "page": "evaluation/report.html"}
    case = records.load_case(store, case_dir)
    cite = case.write("evaluation-cite.json", {"about": "the evaluator's signed Evidence Result on this case",
                                              "source": "evaluator_verdict",
                                              "detail": "the tau2 evaluator's Evidence Result, signed by the evaluator's own key"})
    cited = store.run("deal", "note", "--deal", case.deal_id, "--kind", "evidence", "--input", str(cite), profile=case.book)
    result["cited_by"] = cited.get("capsule_id")
    save(case_dir, result)
    return result


def claims_of(document: dict) -> list[dict]:
    """The claims of the sealed Result file, whichever wrapper capsulectl wrote it in."""
    for node in (document, document.get("result") or {}, document.get("document") or {}):
        if isinstance(node.get("claims"), list):
            return node["claims"]
    raise EvaluationError("the sealed Result file carries no claims")


def verdicts(document: dict) -> dict[str, str]:
    """{criterion id: verdict} from the Result's claims, whose ids read ``<case>::<criterion>``."""
    return {c["id"].partition("::")[2]: c.get("verdict") for c in claims_of(document) if "::" in c["id"]}


def judge_model(document: dict) -> str:
    """The judge model id the Result's judged claims name."""
    ids = {(c.get("x-judge-pin") or {}).get("pin", {}).get("model_id") for c in claims_of(document)} - {None}
    return ", ".join(sorted(ids))


def save(case_dir: Path, result: dict) -> None:
    """Add the Result-to-citation pairing to ``evaluations.jsonl``, then write ``evaluation.json``.

    The history line goes first: every pairing ``evaluation.json`` has held is then in the history,
    so a re-evaluation (or a retry after a failed write) never overwrites the only copy of one."""
    with (case_dir / "evaluations.jsonl").open("a") as log:
        log.write(json.dumps({"result_record": result["result_record"], "cited_by": result["cited_by"],
                              "judge_model_id": result["judge_model_id"]}) + "\n")
    (case_dir / "evaluation.json").write_text(json.dumps(result, indent=1))


def main() -> None:
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("case_dir", type=Path)
    p.add_argument("--state", type=Path, default=HERE / "state")
    p.add_argument("--judge", choices=("goose", "mock"), default="goose",
                   help="goose: a model through Goose, pinned (needs --model); mock: jev_judge.py's hash, no model")
    p.add_argument("--model", help="the model the claude-acp provider is asked for, sealed as written")
    p.add_argument("--judge-cmd", default=None, help="any run_case_set.py judge command instead (with --judge-model-id)")
    p.add_argument("--judge-model-id", default=None)
    p.add_argument("--allow-incomplete", action="store_true", help="evaluate a case whose role-play did not complete")
    a = p.parse_args()
    if a.judge_cmd and a.judge == "mock":
        p.error("--judge mock and --judge-cmd are two judges: give one")
    discard(a.case_dir.resolve())
    records.require_complete(a.case_dir.resolve(), a.allow_incomplete)
    backend = "live"
    if a.judge_cmd:
        if not a.judge_model_id:
            p.error("--judge-cmd needs --judge-model-id")
        judge_cmd, model_id = a.judge_cmd, a.judge_model_id
    elif a.judge == "mock":
        judge_cmd, model_id, backend = None, None, "mock"
    else:
        if not a.model:
            p.error("--model is needed: a Result needs a pinned judge (or --judge mock)")
        import goose_judge
        try:
            judge_cmd, model_id = goose_judge_command(a.model)
        except goose_judge.judge.JudgeError as e:
            sys.exit(f"evaluate.py: {e}")
    try:
        result = evaluate(records.Store(state=a.state.resolve()), a.case_dir.resolve(), judge_cmd, model_id, backend)
    except EvaluationError as e:
        stopped = r1_exit.Refusal if isinstance(e, Refused) else SystemExit
        raise stopped(f"evaluate.py: no Result was built, so nothing was cited.\n{e}")
    print(json.dumps(result, indent=1))


if __name__ == "__main__":
    r1_exit.run(main)
