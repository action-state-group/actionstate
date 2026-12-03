#!/usr/bin/env python3
"""A reader for the outcome report runbook (demo/quickstart/RUNBOOK.md): tau2 airline logs in, capsulectl's formats out.

capsulectl holds no host-specific code. A reader like this one selects what the
host recorded and writes it in capsulectl's two input formats: the effects rows
`capsulectl book backfill run` reads (backfill-source-record/v0), and one
capsule-seal-request/v1 per conversation for `capsulectl book case publish`,
each conversation in a case book of its own. Your own reader does the same for
your own logs.

The "host" here is a published tau2-bench results file (airline-data/). Every
conversation in it was recorded on one day. To show a book that spans months,
the reader can spread the chosen conversations over a replay schedule: each
one is moved by whole days onto its replay day, clock time kept. The replayed
time is the host time the backfill records (self-attested; no witness corroborates it),
and each case record states the replay in words and keeps the original time.
Leave --replay-from out and the original times are used unchanged.

--spread-month YYYY-MM --seed N spreads them over one ended calendar month
instead: each day of the month gets a random 0 to 3 of the conversations, the
total exactly the number chosen, and the same seed gives the same days on every
run. The two schedules exclude each other.

    tau2_reader.py rows --results FILE [--tasks 0,1,4] [--trial 0] [--case-model] \\
        [--replay-from 2025-07-01 --replay-step-days 18 | --spread-month 2025-11 --seed 1] --out DIR
        writes DIR/rows.jsonl (one backfill-source-record/v0 row per agent tool
        call, cursor monotonic per source in host-time order, `handoff` signal
        on transfer_to_human_agents, one horizon line per source) and
        DIR/plan.json (what was chosen, each conversation's host time, its book id
        (the capsule's ActionID) and its person: the tau2 task's own user id, or
        null with a note when the task names none; never guessed). Without
        --tasks, every task's run for the trial is chosen. Each conversation is
        a case: the file declares it first (a `case` line: its book id and its
        person, or why there is none) and every row names it, for `capsulectl
        book backfill run --case-books`: one book per ticket on the profile's
        shelf, a person's books listed together (`book case list --person`).

    tau2_reader.py cases --plan DIR --pass PASS.json
        writes DIR/requests/<task>.json: one capsule-seal-request/v1 per
        conversation, provenance_mode "backfilled", source_asserted_at its host
        time, time_rung self_attested. PASS.json is capsulectl's `book backfill
        run --case-books` output: each ticket takes the import_batch and
        imported_at of its own case book's import record, which a repeated pass
        keeps from the pass that brought it its rows. Each request goes into its
        ticket's book with `capsulectl book case publish --case BOOK_ID`. Each
        request's provenance names the suite and its revision (`suite`:
        tau2-bench at the results file's own `info.git_commit`). A book is
        published into once: a shelf an earlier reader made (no `suite`) keeps
        its conversations, and a rerun of the runbook starts a new profile.
"""
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
import pathlib
import random
import re
import sys

import rfc8785

OPERATOR = "tau2-demo"
DEVELOPER = "tau2@backfill-v1"
# A tau2 task states who calls in its known_info ("Your user id is emma_kim_9957", with
# a colon or quotes in a few tasks).
USER_ID = re.compile(r"\buser id is:?\s+'?([A-Za-z][A-Za-z0-9]*(?:_[A-Za-z0-9]+)+)")
NO_PERSON = "no person named"
# capsulectl's case id: lowercase letters, digits and `. _ : -` (capsulectl/BACKFILL.md, One book per source case).
CASE_ID = re.compile(r"^[a-z0-9][a-z0-9._:-]*$")

HANDOFF_TOOLS = {"transfer_to_human_agents"}


def normalize_timestamp(value: object, simulation_id: object) -> str:
    """Whole-seconds UTC RFC3339 from the simulation's own timestamp. A fabricated
    (wall-clock) stamp would make the content-addressed Capsule ID non-reproducible,
    so a missing or unparseable stamp is a hard error."""
    if not isinstance(value, str) or not value:
        raise SystemExit(f"simulation {simulation_id!r} has no usable timestamp")
    try:
        parsed = dt.datetime.fromisoformat(value.replace("Z", "+00:00"))
    except ValueError:
        raise SystemExit(f"simulation {simulation_id!r} has an unparseable timestamp {value!r}")
    if parsed.tzinfo is None:
        parsed = parsed.replace(tzinfo=dt.timezone.utc)
    return parsed.astimezone(dt.timezone.utc).replace(microsecond=0).strftime("%Y-%m-%dT%H:%M:%SZ")


def trim_message(message: dict) -> dict:
    """Keep the interaction-bearing fields and tool-call attribution; drop cost/usage/raw
    bookkeeping but keep `requestor`, so an agent tool call is never confused with a
    user-simulator one."""
    kept: dict = {"role": message.get("role"), "content": message.get("content")}
    if message.get("tool_calls"):
        kept["tool_calls"] = [{"id": c.get("id"), "name": c.get("name"),
                               "arguments": c.get("arguments"), "requestor": c.get("requestor")}
                              for c in message["tool_calls"]]
    if message.get("role") == "tool":
        kept["tool_call_id"] = message.get("id")
        kept["requestor"] = message.get("requestor")
        if message.get("error"):
            kept["error"] = message["error"]
    return kept


def check_agent_model(model: str) -> str:
    """The agent model as a case-id segment (scripts/capsulectl_calls.check_agent_model)."""
    sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "scripts"))
    from capsulectl_calls import check_agent_model as check  # noqa: E402
    return check(model)


def case_block(domain, task_id, trial, agent_llm, with_model: bool) -> dict:
    """The sealed `case` block. With `with_model` it names the agent model too, so runs of
    one task and trial by different agents are different cases."""
    case = {"benchmark": "tau2", "domain": domain, "task_id": task_id, "trial": trial}
    if with_model:
        if not isinstance(agent_llm, str) or not agent_llm:
            raise SystemExit("--case-model: the results file names no agent_info.llm")
        try:  # checked before sealing: the book is append-only
            case["agent_model"] = check_agent_model(agent_llm)
        except ValueError:
            raise SystemExit(f"--case-model: agent model {agent_llm!r} can't go in a case id; it must match "
                             f"[A-Za-z0-9._-]+ (no ':' or '/')")
    return case


def action_id(domain: str, task_id, trial, model: str | None) -> str:
    """The capsule's ActionID, which is also the ticket's book id."""
    return f"urn:tau2:{domain}:{model + ':' if model else ''}task-{task_id}:trial-{trial}"


def case_line(book_id: str, person: str | None, note: str | None) -> dict:
    """The `case` line `capsulectl book backfill run --case-books` reads: the ticket's book id and
    exactly one of the person (the task's own user id) and why the task names none."""
    if not CASE_ID.match(book_id):
        raise SystemExit(f"rows: {book_id!r} can't be a case id; it must be lowercase letters, digits and . _ : - "
                         "(an agent model with an uppercase letter can't go in one)")
    return {"kind": "case", "case": book_id, **({"person": person} if person else {"no_person": note})}


def person_of(task: dict | None) -> tuple[str | None, str | None]:
    """(person, note): the user id the task's known_info states, else (None, NO_PERSON)."""
    known = (((task or {}).get("user_scenario") or {}).get("instructions") or {}).get("known_info") or ""
    m = USER_ID.search(known)
    return (m.group(1), None) if m else (None, NO_PERSON)


SUITE = "tau2-bench"


def suite_block(info: dict) -> dict:
    """The evaluation suite and its revision, from the benchmark runner's own record: the results file's
    `info.git_commit`, the tau2-bench commit that ran every simulation in the file. A file name or one
    simulation's digest identifies only that input, never the suite. A file that records no commit gives
    no revision (never a guess)."""
    commit = info.get("git_commit")
    if isinstance(commit, str) and re.fullmatch(r"[0-9a-f]{7,64}", commit):
        return {"name": SUITE, "revision": commit, "revision_from": "results file info.git_commit"}
    return {"name": SUITE}


def build_request(sim: dict, info: dict, results_name: str, domain: str, with_model: bool = False) -> dict:
    task_id, trial = sim["task_id"], sim["trial"]
    case = case_block(domain, task_id, trial, (info.get("agent_info") or {}).get("llm"), with_model)
    return {
        "spec_version": "capsule-seal-request/v1",
        "capsule": {
            "ActionID": action_id(domain, task_id, trial, case.get("agent_model")),
            "ActionType": "fyi",
            "Operator": OPERATOR,
            "Developer": DEVELOPER,
            "Timestamp": normalize_timestamp(sim.get("timestamp") or sim.get("start_time"), sim.get("id")),
        },
        "payload": {
            "case": case,
            "provenance": {
                "results_file": results_name,
                "suite": suite_block(info),
                "agent_llm": (info.get("agent_info") or {}).get("llm"),
                "user_simulator_llm": (info.get("user_info") or {}).get("llm"),
                "simulation_id": sim.get("id"),
                "seed": sim.get("seed"),
                "termination_reason": sim.get("termination_reason"),
            },
            "agent_interaction": {"messages": [trim_message(m) for m in sim.get("messages", [])]},
        },
    }


def jcs_digest(value) -> str:
    return hashlib.sha256(rfc8785.dumps(value)).hexdigest()


def utc(ts: str) -> dt.datetime:
    t = dt.datetime.fromisoformat(ts.replace("Z", "+00:00"))
    # tau2 writes no zone; read its clock times as UTC
    return t.replace(tzinfo=None) if t.tzinfo is None else t.astimezone(dt.timezone.utc).replace(tzinfo=None)


def rfc(t: dt.datetime) -> str:
    return t.strftime("%Y-%m-%dT%H:%M:%S") + (f".{t.microsecond:06d}" if t.microsecond else "") + "Z"


def load(results: pathlib.Path, tasks: list[str] | None, trial: int):
    data = json.loads(results.read_text())
    info = data["info"]
    sims = {str(s["task_id"]): s for s in data["simulations"] if s["trial"] == trial}
    if tasks is None:  # every task's run for the trial, in task-id order
        tasks = sorted(sims, key=lambda t: (len(t), t))
    missing = [t for t in tasks if t not in sims]
    if missing:
        sys.exit(f"{results.name} has no trial-{trial} run for task(s) {', '.join(missing)}")
    if not tasks:
        sys.exit(f"{results.name} has no trial-{trial} simulations")
    by_id = {str(t["id"]): t for t in data.get("tasks", [])}
    return info, [sims[t] for t in tasks], by_id


SPREAD_MAX_PER_DAY = 3


def spread_days(n: int, month: str, seed: int, today: dt.date | None = None) -> list[dt.date]:
    """n days (sorted, repeats allowed) in the ended calendar month `month` (YYYY-MM), 0 to 3 per day,
    drawn with `seed` so a run reproduces. A month that has not ended is refused: a report window over it
    would still be open."""
    try:
        first = dt.date.fromisoformat(month + "-01")
    except ValueError:
        raise SystemExit(f"--spread-month: {month!r} is not YYYY-MM") from None
    today = today or dt.datetime.now(dt.timezone.utc).date()
    nxt = (first.replace(day=28) + dt.timedelta(days=4)).replace(day=1)
    if nxt > today:
        raise SystemExit(f"--spread-month: {month} has not ended (today is {today}); pick an earlier month")
    days = [first + dt.timedelta(days=i) for i in range((nxt - first).days)]
    if n > SPREAD_MAX_PER_DAY * len(days):
        raise SystemExit(f"--spread-month: {n} conversations do not fit in {month} at {SPREAD_MAX_PER_DAY} a day")
    rng = random.Random(seed)
    counts = [0] * len(days)
    for _ in range(n):
        counts[rng.choice([i for i, c in enumerate(counts) if c < SPREAD_MAX_PER_DAY])] += 1
    return [d for d, c in zip(days, counts) for _ in range(c)]


def rows(a) -> None:
    tasks = [t.strip() for t in a.tasks.split(",") if t.strip()] if a.tasks else None
    info, sims, task_defs = load(a.results, tasks, a.trial)
    dom, llm = info["environment_info"]["domain_name"], (info.get("agent_info") or {}).get("llm")
    source = f"tau2.{dom}.{llm}".lower() if llm else f"tau2.{dom}"
    convs = []
    spread = spread_days(len(sims), a.spread_month, a.seed) if a.spread_month else None
    by_time = sorted(range(len(sims)), key=lambda i: utc(sims[i]["timestamp"])) if spread else []
    spread_day = {i: spread[k] for k, i in enumerate(by_time)} if spread else {}
    for i, sim in enumerate(sims):
        orig = utc(sim["timestamp"])
        shift = dt.timedelta(0)
        if a.replay_from or spread:
            day = spread_day[i] if spread else dt.date.fromisoformat(a.replay_from) + dt.timedelta(days=i * a.replay_step_days)
            shift = dt.datetime.combine(day, dt.time()) - dt.datetime.combine(orig.date(), dt.time())
        convs.append((sim, orig, shift))
    out_rows, cursor, plan, case_lines = [], 0, [], []
    # the cursor follows the host's own order (host time), never a timestamp watermark
    for sim, orig, shift in sorted(convs, key=lambda c: c[1] + c[2]):
        case_id = f"tau2:{dom}:task-{sim['task_id']}:trial-{sim['trial']}"
        person, note = person_of(task_defs.get(str(sim["task_id"])))
        model = case_block(dom, sim["task_id"], sim["trial"], llm, a.case_model).get("agent_model")
        book_id = action_id(dom, sim["task_id"], sim["trial"], model)
        case_lines.append(case_line(book_id, person, note))
        results = {m.get("id"): m for m in sim["messages"] if m.get("role") == "tool"}
        for msg in sim["messages"]:
            for call in msg.get("tool_calls") or []:
                if call.get("requestor") != "assistant":
                    continue
                result = results.get(call["id"])
                row = {"kind": "row", "source": source, "cursor": cursor, "id": call["id"],
                       "at": rfc(utc(msg["timestamp"]) + shift), "record_kind": "tool_call", "task": case_id,
                       "tool_call_id": call["id"], "tool": call["name"],
                       "status": "missing" if result is None else ("error" if result.get("error") else "ok"),
                       # SHA-256 of the whole row as the host stored it: the call and its result
                       "raw_digest": jcs_digest({"tool_call": call, "tool_result": result}),
                       "case": book_id}
                if call["name"] in HANDOFF_TOOLS and not a.no_handoff:
                    row["signals"] = ["handoff"]
                out_rows.append(row)
                cursor += 1
        plan.append({"task_id": str(sim["task_id"]), "trial": sim["trial"], "case_id": case_id,
                     "book_id": book_id,
                     "person": person, **({"person_note": note} if note else {}),
                     "original_recorded_at": sim["timestamp"], "host_time": rfc(orig + shift),
                     "shift_days": shift.days})
    if out_rows:
        out_rows.append({"kind": "horizon", "source": source, "cursor": 0, "at": out_rows[0]["at"], "limited": False})
    a.out.mkdir(parents=True, exist_ok=True)
    # the case lines come first: capsulectl reads each case declared before its rows
    (a.out / "rows.jsonl").write_text("".join(json.dumps(r, separators=(",", ":")) + "\n" for r in case_lines + out_rows))
    (a.out / "plan.json").write_text(json.dumps({
        "results": str(a.results.resolve()), "trial": a.trial, "source": source, "case_model": a.case_model,
        "replay": ({"from": a.replay_from, "step_days": a.replay_step_days} if a.replay_from else
                   {"spread_month": a.spread_month, "seed": a.seed} if a.spread_month else None),
        "conversations": plan}, indent=1) + "\n")
    print(json.dumps({"conversations": len(plan), "rows": len(out_rows) - (1 if out_rows else 0),
                      "source": source, "host_time_span": [plan[0]["host_time"], plan[-1]["host_time"]] if plan else []}))


def cases(a) -> None:
    plan = json.loads((a.plan / "plan.json").read_text())
    per_case = {c["case"]: c for c in json.loads(a.pass_file.read_text()).get("cases") or []}
    absent = [c["book_id"] for c in plan["conversations"] if c["book_id"] not in per_case]
    if absent:
        raise SystemExit(f"--pass: the pass has no case book for {', '.join(absent)}")
    tasks = [c["task_id"] for c in plan["conversations"]]
    info, sims, _ = load(pathlib.Path(plan["results"]), tasks, plan["trial"])
    dom = info["environment_info"]["domain_name"]
    out = a.plan / "requests"
    out.mkdir(parents=True, exist_ok=True)
    # Requests an earlier reader wrote (no `suite`) may be half published: rewriting them would publish a
    # second conversation into a book that holds one, which the judging then refuses. Publish them as written.
    older = sorted(p.name for p in out.glob("task-*.json")
                   if "suite" not in (json.loads(p.read_text()).get("payload") or {}).get("provenance", {}))
    if older:
        raise SystemExit(f"cases: {out} holds requests an earlier reader wrote ({', '.join(older[:3])}"
                         f"{', ...' if len(older) > 3 else ''}); publish those as written, or start a new --out "
                         "and a new profile")
    for stale in out.glob("task-*.json"):  # a reused plan dir must not leak an earlier run's tasks
        stale.unlink()
    for conv, sim in zip(plan["conversations"], sims):
        req = build_request(sim, info, pathlib.Path(plan["results"]).name, dom, plan.get("case_model", False))
        prov = req["payload"]["provenance"]
        if conv["shift_days"]:
            prov["original_recorded_at"] = conv["original_recorded_at"]
            prov["replay"] = (f"Replay schedule: originally recorded {conv['original_recorded_at'][:10]}, moved "
                              f"{conv['shift_days']} days onto {conv['host_time'][:10]}, clock time kept. "
                              "The date is the replay schedule's, not when the run happened.")
        batch = per_case[conv["book_id"]]
        req["capsule"]["Timestamp"] = batch["imported_at"]
        req["provenance_mode"] = {
            "mode": "backfilled",
            "source_ref": {"type": "tau2-simulation", "digest_alg": "SHA-256", "digest": jcs_digest(sim)},
            "source_asserted_at": conv["host_time"],
            "import_batch": batch["import_batch"],
            "imported_at": batch["imported_at"],
            "time_rung": "self_attested",
        }
        (out / f"task-{re.sub(r'[^A-Za-z0-9._-]', '_', conv['task_id'])}.json").write_text(json.dumps(req, indent=1) + "\n")
    print(json.dumps({"seal_requests": len(sims), "dir": str(out)}))


def main(argv) -> None:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    r = sub.add_parser("rows")
    r.add_argument("--results", type=pathlib.Path, required=True)
    r.add_argument("--tasks", help="comma-separated tau2 task ids (default: every task's run for the trial)")
    r.add_argument("--case-model", action="store_true",
                   help="name the agent model in each case and book id, so several agents' runs of one task and trial can share a book")
    r.add_argument("--trial", type=int, default=0)
    r.add_argument("--no-handoff", action="store_true",
                   help="mark no row with the handoff signal, so the pass retains none as a Tier B Capsule "
                        "(a pipeline that judges conversations and never shows handoffs)")
    r.add_argument("--replay-from", help="YYYY-MM-DD: spread the conversations over a replay schedule from this day")
    r.add_argument("--replay-step-days", type=int, default=1)
    r.add_argument("--spread-month", help="YYYY-MM, an ended month: spread the conversations over it, a random 0 to 3 per day")
    r.add_argument("--seed", type=int, help="with --spread-month: the seed that makes the spread reproduce")
    r.add_argument("--out", type=pathlib.Path, required=True)
    c = sub.add_parser("cases")
    c.add_argument("--plan", type=pathlib.Path, required=True, help="the --out DIR of `rows`")
    c.add_argument("--pass", dest="pass_file", type=pathlib.Path, required=True,
                   help="capsulectl's `book backfill run --case-books` output: each ticket's batch and time come from its own case book")
    a = ap.parse_args(argv)
    if a.cmd == "rows" and a.trial < 0:
        ap.error("--trial must be 0 or more")
    if a.cmd == "rows" and a.spread_month and a.replay_from:
        ap.error("--spread-month and --replay-from exclude each other")
    if a.cmd == "rows" and a.spread_month and a.seed is None:
        ap.error("--spread-month needs --seed")
    if a.cmd == "rows" and a.seed is not None and not a.spread_month:
        ap.error("--seed needs --spread-month")
    rows(a) if a.cmd == "rows" else cases(a)


if __name__ == "__main__":
    main(sys.argv[1:])
