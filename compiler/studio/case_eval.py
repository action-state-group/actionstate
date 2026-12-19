"""Run the met / not_met cases of a non-deal pack for `terms test`.

Each runner takes the pack's cases (compiler/studio/two_case.py) and returns one
dict per row. A row either ran (`evaluated: True`, with `met_case`, `miss_case`
and `passed`, and who decided it) or did not (`evaluated: False`, with the
reason). A case that cannot run -- no engine, no model key -- is never reported
passed: the caller sets `passed` to null while any row is unrun.

    admission  the capsule-engine binary (`capsule-engine admission evaluate`),
               named by --engine or $CAPSULE_ENGINE, optionally pinned to a
               commit with --engine-commit
    evaluator  the pack's own evaluator in compiler/evaluators, over the
               records the case carries: {"records": [<capsule>, ...], "date": "YYYY-MM-DD"}
    live       the Python capsule-engine CLI (`capsule-engine packs evaluate`, capsule-engine#286),
               named by --live-engine or $CAPSULE_LIVE_ENGINE, optionally pinned with
               --engine-commit. Its version is a release number that a source install
               shares with the release before it, so a git install is identified by the
               commit its install record names
    judged     the pinned judge (judge/judges/jev_judge.py), one paid model call per
               case, so only with --judge live and a key (TYPESAFE_API_KEY, or
               OPENROUTER_API_KEY for TypeSafe's jev-1.13 via OpenRouter); otherwise not evaluated
"""
import pathlib as _pl, sys as _sys
_sibling_dirs = ('..', '../../judge/judges', '../evaluators',)  # code folders this module imports from; one flat import namespace
for _rel in _sibling_dirs:
    _p = str((_pl.Path(__file__).resolve().parent / _rel).resolve())
    if _p not in _sys.path:
        _sys.path.append(_p)

import datetime
import hashlib
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile

import admission_pack
import two_case
import wording_base

ROW_RESULTS = {"pass": "met", "fail": "not_met"}
GENERATED_AT = "2026-01-01T00:00:00Z"  # a case's Result is read, never kept


def not_run(source, reason):
    return [{"row": r, "met_case": "not_evaluated", "miss_case": "not_evaluated", "evaluated": False,
             "reason": reason} for r in two_case.row_ids(source)]


def by_row(cases):
    out = {}
    for c in cases:
        out.setdefault(c["row"], {})[c["case"]] = c["input"]
    return out


def row_report(row, got, who):
    ok = got == ("met", "not_met")
    return {"row": row, "met_case": got[0], "miss_case": got[1], "evaluated": True, "passed": ok, **who}


def build_info(path):
    """`go version -m` of a binary: the text its Go build info prints, or "" when it has none."""
    try:
        return subprocess.run(["go", "version", "-m", str(path)], capture_output=True, text=True, timeout=30,
                              stdin=subprocess.DEVNULL).stdout
    except (OSError, subprocess.SubprocessError):
        return ""


def engine_identity(engine):
    """(identity, None) of the capsule-engine binary `engine` names, or (None, why not). `path` is
    the file that is both identified and run (a bare name is looked up on PATH once, here). `commit`
    is the revision it was built from, and `modified` says the tree was dirty; `sha256` is of its bytes."""
    found = shutil.which(engine)
    if not found:
        return None, f"{engine} is not an executable capsule-engine"
    p = pathlib.Path(found).resolve()
    ident = {"name": "capsule-engine", "path": str(p), "sha256": hashlib.sha256(p.read_bytes()).hexdigest()}
    for line in build_info(p).splitlines():
        parts = line.split()
        if len(parts) == 2 and parts[0] == "build":
            if parts[1].startswith("vcs.revision="):
                ident["commit"] = parts[1].split("=", 1)[1]
            elif parts[1] == "vcs.modified=true":
                ident["modified"] = True
    return ident, None


def run_admission(source, cases, engine, engine_commit):
    if not engine:
        return not_run(source, "no capsule-engine to decide it: pass --engine PATH or set CAPSULE_ENGINE "
                               "(a build of go/cmd/capsule-engine)")
    ident, why = engine_identity(engine)
    if why:
        return not_run(source, why)
    # A result names the version that decided it: a binary whose build revision is unknown decides nothing.
    if not ident.get("commit"):
        return not_run(source, "the engine's build revision is unknown (no Go build info with vcs.revision), "
                               "so the output could not say which version decided the cases")
    if engine_commit and (not ident["commit"].startswith(engine_commit) or ident.get("modified")):
        return not_run(source, f"the engine is built from {ident['commit']}"
                               f"{' with local changes' if ident.get('modified') else ''}, not the pinned {engine_commit}")
    definition = admission_pack.compiled_bytes(source)
    definition = definition if isinstance(definition, bytes) else definition.encode()
    digest = hashlib.sha256(definition).hexdigest()
    rows = []
    with tempfile.TemporaryDirectory() as tmp:
        pack_file = pathlib.Path(tmp) / "pack-definition.json"
        pack_file.write_bytes(definition)
        for row, pair in by_row(cases).items():
            got = []
            for name in two_case.CASES:
                case_file = pathlib.Path(tmp) / "case.json"
                case_file.write_text(json.dumps(pair[name]))
                try:
                    r = subprocess.run([ident["path"], "admission", "evaluate", "--pack", str(pack_file), "--pack-id",
                                        source["pack_id"], "--digest", digest, "--input", str(case_file)],
                                       capture_output=True, text=True, timeout=60, stdin=subprocess.DEVNULL)
                    if r.returncode != 0:
                        raise ValueError(f"refused: {(r.stderr or r.stdout).strip()[:300]}")
                    decided = {x["row"]: x["result"] for x in json.loads(r.stdout)["rows"]}
                except (OSError, subprocess.SubprocessError, ValueError, KeyError, TypeError) as e:
                    rows.append({"row": row, "met_case": "not_evaluated", "miss_case": "not_evaluated",
                                 "evaluated": False, "reason": f"the engine could not decide the {name} case: "
                                 f"{type(e).__name__}: {e}"})
                    break
                got.append(ROW_RESULTS.get(decided.get(row), decided.get(row, "not_decided")))
            else:
                rows.append(row_report(row, tuple(got), {"decided_by": ident, "pack_digest": digest}))
    return rows


def evaluator_identity(module):
    """The evaluator that ran, by the digest of its source: it has no release of its own."""
    f = pathlib.Path(module.__file__)
    return {"name": f.stem, "path": f"compiler/evaluators/{f.name}", "sha256": hashlib.sha256(f.read_bytes()).hexdigest()}


def run_inference_deals(source, cases):
    import inference_deals
    import pack_compile
    # Compiled from the source under test, never read from a compiled/ file that may be stale.
    compiled = pack_compile.build_deterministic_compiled_json(source)
    rows = []
    for row, pair in by_row(cases).items():
        got = []
        for name in two_case.CASES:
            inp = pair[name]
            try:
                records = [(c["capsule_id"], c) for c in inp["records"]]
                doc, _ = inference_deals.build_result(records, compiled, datetime.date.fromisoformat(inp["date"]),
                                                      GENERATED_AT)
                mine = [c for c in doc["claims"] if c["requirement_ref"] == row]
                if len(mine) != 1:
                    raise ValueError(f"a case must carry exactly one counted deal for the row; it gave {len(mine)}")
            except (KeyError, TypeError, ValueError, AttributeError, inference_deals.DealsError) as e:
                got.append(None)
                why = f"the {name} case could not be built into a Result: {type(e).__name__}: {e}"
                break
            got.append(mine[0]["verdict"])
        if None in got:
            rows.append({"row": row, "met_case": "not_evaluated", "miss_case": "not_evaluated",
                         "evaluated": False, "reason": why})
            continue
        rows.append(row_report(row, tuple(got), {"decided_by": evaluator_identity(inference_deals)}))
    return rows


EVALUATORS = {"inference_deals": run_inference_deals}


LIVE_IDENTITY = """
import importlib.metadata as m, json
d = m.distribution("capsule-engine")
print(json.dumps({"version": d.version, "direct_url": json.loads(d.read_text("direct_url.json") or "null")}))
"""


def classify_install(info):
    """(identity fields, None) or (None, why not) for an installed capsule-engine: `info` is its
    version and its PEP 610 install record (None for an install from an index). A git install is
    named by its commit; an index install by its version alone. A directory, an archive or a wheel
    file is neither a commit nor a release, so it names no engine."""
    record = info.get("direct_url")
    if record is None:
        return {"version": info["version"], "commit": None}, None
    commit = (record.get("vcs_info") or {}).get("commit_id") if isinstance(record, dict) else None
    if not commit:
        return None, ("the engine was installed from a directory or an archive, not from a git commit or an index: "
                      "it has no commit or release to name")
    return {"version": info["version"], "commit": commit}, None


def live_engine_identity(engine):
    """(identity, None) of the Python capsule-engine CLI `engine` names, or (None, why not). It is
    identified by the interpreter its console script names; `python` in the identity is that
    interpreter, which also runs the script (isolated, so what was identified is what runs)."""
    found = shutil.which(engine)
    if not found:
        return None, f"{engine} is not an executable capsule-engine"
    p = pathlib.Path(found).resolve()
    try:
        first = p.read_bytes()[:256].split(b"\n", 1)[0].decode()
    except (OSError, UnicodeDecodeError):
        first = ""
    interp = first[2:].split() if first.startswith("#!") else []
    if len(interp) != 1 or not pathlib.Path(interp[0]).name.startswith("python"):
        return None, (f"{found} is not a console script that names its Python interpreter in its shebang "
                      "(pip writes a /bin/sh launcher when that path has a space or is long), so its install cannot be read")
    try:
        r = subprocess.run([interp[0], "-I", "-c", LIVE_IDENTITY], capture_output=True, text=True, timeout=30,
                           stdin=subprocess.DEVNULL)
        info = json.loads(r.stdout)
        fields, why = classify_install(info)
    except (OSError, subprocess.SubprocessError, ValueError, KeyError, TypeError):
        return None, f"could not read the capsule-engine install under {interp[0]}"
    if why:
        return None, why
    return {"name": "capsule-engine", "path": str(p), "python": interp[0], **fields}, None


def run_live(source, cases, engine, engine_commit, src):
    if not engine:
        return not_run(source, "no capsule-engine to decide it: pass --live-engine PATH or set CAPSULE_LIVE_ENGINE "
                               "(the Python CLI with `packs evaluate`, capsule-engine#286)")
    if src is None or pathlib.Path(src).name != "pack-source.yaml":
        return not_run(source, "the engine reads a pack directory holding pack-source.yaml; this source is not named so")
    ident, why = live_engine_identity(engine)
    if why:
        return not_run(source, why)
    if engine_commit and not (ident["commit"] or "").startswith(engine_commit):
        return not_run(source, f"the engine is {ident['version']} from {ident['commit'] or 'no recorded commit'}, "
                               f"not the pinned {engine_commit}")
    rows = []
    with tempfile.TemporaryDirectory() as tmp:
        for row, pair in by_row(cases).items():
            got, digest = [], None
            for name in two_case.CASES:
                case_file = pathlib.Path(tmp) / "case.json"
                case_file.write_text(json.dumps(pair[name]))
                try:
                    r = subprocess.run([ident["python"], "-I", ident["path"], "packs", "evaluate", "--pack", str(pathlib.Path(src).parent),
                                        "--input", str(case_file)],
                                       capture_output=True, text=True, timeout=60, stdin=subprocess.DEVNULL)
                    if r.returncode != 0:
                        raise ValueError(f"refused: {(r.stderr or r.stdout).strip()[:300]}")
                    doc = json.loads(r.stdout)
                    digest = doc["pack"]["digest"]
                    (gone,) = [x for x in doc.get("excluded_not_applicable", []) if x["row"] == row] or [None]
                    if gone:
                        raise ValueError(f"the row does not apply to this case: {gone.get('reason', '')}")
                    (mine,) = [x for x in doc["rows"] if x["row"] == row]
                    if mine["result"] not in ROW_RESULTS.values():
                        raise ValueError(f"the row is {mine['result']}: {mine.get('reason', '')}")
                except (OSError, subprocess.SubprocessError, ValueError, KeyError, TypeError) as e:
                    rows.append({"row": row, "met_case": "not_evaluated", "miss_case": "not_evaluated",
                                 "evaluated": False, "reason": f"the engine could not decide the {name} case: "
                                 f"{type(e).__name__}: {e}"})
                    break
                got.append(mine["result"])
            else:
                rows.append(row_report(row, tuple(got), {"decided_by": ident, "pack_digest": digest}))
    return rows


def judge_messages(conversation):
    """A report case's conversation ([{role, text}]) as the judge's transcript messages."""
    return [{"role": {"agent": "assistant"}.get(m["role"], m["role"]), "content": m["text"]} for m in conversation]


def run_judged(kind, source, cases, environ):
    """Each case of each row judged by the pinned judge: two paid model calls per row, each made once
    (a refused or failed case is not asked again, and its row stops there). Needs a key; the judge
    model id is the pack's own `judge.model_id`, which must be the pinned one."""
    if not (environ.get("TYPESAFE_API_KEY") or environ.get("OPENROUTER_API_KEY")):
        return not_run(source, "the pinned judge needs TYPESAFE_API_KEY, or OPENROUTER_API_KEY for TypeSafe's jev-1.13 via OpenRouter, "
                               "and neither is set")
    import pack_compile
    judges = pathlib.Path(__file__).resolve().parents[1] / "judges"
    sys.path.insert(0, str(judges))
    try:
        import jev_judge
    finally:
        sys.path.remove(str(judges))
    model_id = (source.get("judge") or {}).get("model_id")
    if model_id != jev_judge.PINNED_MODEL:
        return not_run(source, f"the pack's judge.model_id {model_id!r} is not the pinned {jev_judge.PINNED_MODEL}")
    clauses = {c["id"]: c for c in pack_compile.build_clauses(source)}
    allow_oos = bool((source.get("switches") or {}).get("out_of_scope_verdict"))
    try:
        backend = jev_judge.resolve_backend()
    except jev_judge.JudgeError as e:
        return not_run(source, f"the judge backend was refused: {e}")
    if jev_judge.backend_kind(backend) != "jev":  # JEV_JUDGE_BACKEND=mock hashes the request; no model reads the case
        return not_run(source, f"the judge backend is {jev_judge.backend_kind(backend)}, not the real pinned judge")
    min_confidence = (source.get("judge") or {}).get("min_confidence")
    route = "openrouter:" + jev_judge.OPENROUTER_MODEL if isinstance(backend, jev_judge.OpenRouterBackend) else "typesafe"
    # OpenRouter serves a dated build of jev-1.13 and nothing maps it to jev-1.13.0, so that route
    # does not claim the pinned patch version.
    model = (jev_judge.OPENROUTER_MODEL + " (patch build not pinned)"
             if isinstance(backend, jev_judge.OpenRouterBackend) else jev_judge.PINNED_MODEL)
    decided_by = {"name": "jev", "model": model, "route": route,
                  "instruction_template_digest": jev_judge.instruction_template_digest("transcript")}
    rows = []
    for row, pair in by_row(cases).items():
        got, why, calls_before, said, asked, asked_for = [], None, len(getattr(backend, "calls", [])), {}, 0, None
        for name in two_case.CASES:
            clause = clauses.get(row)
            try:
                if clause is None or clause.get("tier") != "judged":
                    raise ValueError("the row is not a judged criterion")
                request = {"clause": clause, "judge_model_id": model_id, "allow_out_of_scope": allow_oos,
                           "agent_interaction": {"messages": judge_messages(pair[name]["conversation"])}}
                if min_confidence is not None:
                    request["min_confidence"] = min_confidence  # below it the judge answers not_evaluable
                asked += 1
                answer = jev_judge.judge(request, backend)
                said[name] = answer["verdict"]
                if answer["verdict"] not in ROW_RESULTS.values():
                    asked_for = ask_for(clause, answer["verdict"], row, "principal")
                    raise ValueError(f"the judge answered {answer['verdict']!r}: {answer.get('rationale', '')}")
            except (jev_judge.JudgeError, KeyError, TypeError, ValueError) as e:
                why = f"the judge could not decide the {name} case: {type(e).__name__}: {e}"
                break
            got.append(answer["verdict"])
        spent = [c["cost_usd"] for c in getattr(backend, "calls", [])[calls_before:]]
        usage = {"judge_calls": asked}  # judge() calls made, each charged whether or not it answered
        if spent and len(spent) == asked and all(x is not None for x in spent):
            usage["judge_cost_usd"] = round(sum(spent), 6)
        if why:
            rows.append({"row": row, "met_case": "not_evaluated", "miss_case": "not_evaluated", "evaluated": False,
                         "reason": why, "judge_said": said, **usage, **({"evidence_request": asked_for} if asked_for else {})})
        else:
            rows.append(row_report(row, tuple(got), {"decided_by": decided_by, **usage}))
    return rows


def run(kind, source, cases, engine=None, engine_commit=None, environ=None, live_engine=None, src=None, judge=None):
    environ = os.environ if environ is None else environ
    if kind == "admission":
        return run_admission(source, cases, engine or environ.get("CAPSULE_ENGINE"), engine_commit)
    if kind == "live":
        return run_live(source, cases, live_engine or environ.get("CAPSULE_LIVE_ENGINE"), engine_commit, src)
    if source.get("evaluator"):
        runner = EVALUATORS.get(source["evaluator"])
        if runner is None:
            return not_run(source, f"no case runner for the {source['evaluator']} evaluator")
        return runner(source, cases)
    if judge == "live":
        return run_judged(kind, source, cases, environ)
    return not_run(source, f"a {kind} pack's cases are judged by its pinned judge, one paid model call per case "
                           "(two per row); pass --judge live to spend it")


# --- judged rows of a deal pack (evidencebook#1724) -------------------------------------------------------------

DEFAULT_SAMPLE_SALES = 5   # a rehearsal sends the judge this many sales unless the pack's sample_policy says another
SECONDS_PER_CALL = 8       # a rough figure for the time said before a paid run, never a promise
JUDGE_VERDICTS = {"met": "met", "not_met": "not_met"}  # jev_judge.VERDICTS; not_evaluable and out_of_scope leave the row undecided


def sample_of(source, deals, everything=False):
    """The sales a rehearsal sends the judge: the first `sample_policy.sales` after a seeded shuffle of the
    sale ids (so the same pack and sales always pick the same ones), or all of them with `everything`."""
    ids = sorted(d["deal_id"] for d in deals)
    policy = source.get("sample_policy") or {}
    n = len(ids) if everything else min(len(ids), policy.get("sales", DEFAULT_SAMPLE_SALES))
    seed = policy.get("seed", source["pack_id"])
    ranked = sorted(ids, key=lambda i: hashlib.sha256(f"{seed}:{i}".encode()).hexdigest())
    return set(ranked[:n])


def judge_plan(source, deals, everything=False):
    """What a judged run would spend, said before it spends it: how many sales go to the model, how many
    calls, and about how long."""
    rows = [r for r in source["rows"] if r["tier"] == "judged"]
    sales = len(sample_of(source, deals, everything)) if rows else 0
    calls = sales * len(rows)
    return {"judged_rows": len(rows), "sales_sent": sales, "sales_total": len(deals), "calls": calls,
            "about_seconds": calls * SECONDS_PER_CALL}


def facts_of(row, deal):
    """What the judge may read of a sale for one row: the fields the row's `proves` names, and nothing else."""
    return {f: deal.get(f) for f in row["proves"]}


def ask_for(row, verdict, deal_id, side):
    """The Evidence Request a row names when it could not decide (`ask:` on a judged row, PRD section 12 item 2):
    a deal row asks the counterparty, a report or conduct row asks the principal. None when the row decided or
    names none."""
    if verdict != "not_evaluable" or not (row.get("ask") or {}).get("derivation"):
        return None
    return {"row": row["id"], "deal": deal_id, "derivation": row["ask"]["derivation"], "ask": side}


def judge_deal_rows(source, deals, environ, consent=False, everything=False, judge=None):
    """({deal_id: {row_id: verdict}}, record) of a deal pack's judged rows.

    No raw sale goes to a model unless the user said so (`consent`): without it every judged row of every sale
    is not_evaluable and no call is made. With it, the sampled sales (sample_of) are judged, one call per sale and
    row, each reading only the fields the row's `proves` names; the others stay not_evaluable. `judge(request)` is
    the judging function (tests pass a stand-in; None is the pinned judge through jev_judge, which needs a key and
    refuses a mock backend). The record names the model, the route, the sales sent and the calls made; it is
    kept beside the run, never sealed."""
    rows = [r for r in source["rows"] if r["tier"] == "judged"]
    plan = judge_plan(source, deals, everything)
    verdicts = {d["deal_id"]: {r["id"]: "not_evaluable" for r in rows} for d in deals}
    # `planned` is what a run would send; `sales_sent` and `calls_made` are what this run did, so a run that
    # refused to send anything says zero.
    record = {"model_id": (source.get("judge") or {}).get("model_id"), "consent": bool(consent), "planned": plan,
              "sales_sent": 0, "calls_made": 0, "sent": [], "answered": [], "undecided": []}
    if not rows:
        return verdicts, None
    if not consent:
        record["reason"] = "no sale was sent to a model: say --judge live to send the sampled sales"
        return verdicts, record
    min_confidence = (source.get("judge") or {}).get("min_confidence")
    if judge is None:
        judge, decided_by, why = pinned_judge(source, environ)
        if why:
            record["reason"] = why
            return verdicts, record
        record.update(decided_by)
    sampled = sample_of(source, deals, everything)
    for deal in sorted(deals, key=lambda d: d["deal_id"]):
        if deal["deal_id"] not in sampled:
            continue
        record["sent"].append(deal["deal_id"])
        for row in rows:
            request = {"clause": {"id": row["id"], "claim": row["statement"]},
                       "judge_model_id": record["model_id"], "disclosed_facts": facts_of(row, deal)}
            if min_confidence is not None:
                request["min_confidence"] = min_confidence
            record["calls_made"] += 1
            try:
                answer = judge(request)
            except (ValueError, KeyError, TypeError, OSError) as e:
                record.setdefault("failures", []).append(f"{deal['deal_id']}::{row['id']}: {type(e).__name__}: {e}")
                continue
            verdicts[deal["deal_id"]][row["id"]] = JUDGE_VERDICTS.get(answer.get("verdict"), "not_evaluable")
            record["answered"].append([deal["deal_id"], row["id"]])  # a failed call is not an answer
            if answer.get("verdict") == "not_evaluable":
                record["undecided"].append([deal["deal_id"], row["id"]])  # the judge itself found the facts insufficient
    record["sales_sent"] = len(record["sent"])
    return verdicts, record


def pinned_judge(source, environ):
    """(judge function, what decided, None) for the pinned judge, or (None, None, why not)."""
    if not (environ.get("TYPESAFE_API_KEY") or environ.get("OPENROUTER_API_KEY")):
        return None, None, ("the pinned judge needs TYPESAFE_API_KEY, or OPENROUTER_API_KEY for TypeSafe's jev-1.13 via "
                            "OpenRouter, and neither is set")
    judges = pathlib.Path(__file__).resolve().parents[1] / "judges"
    sys.path.insert(0, str(judges))
    try:
        import jev_judge
    except ImportError as e:
        return None, None, (f"the pinned judge needs the jevals package ({e.name or e}): "
                            "pip install jevals==0.1.4 (scripts/skills-requirements.txt pins it)")
    finally:
        sys.path.remove(str(judges))
    model_id = (source.get("judge") or {}).get("model_id")
    if model_id != jev_judge.PINNED_MODEL:
        return None, None, f"the pack's judge.model_id {model_id!r} is not the pinned {jev_judge.PINNED_MODEL}"
    try:
        backend = jev_judge.resolve_backend()
    except jev_judge.JudgeError as e:
        return None, None, f"the judge backend was refused: {e}"
    if jev_judge.backend_kind(backend) != "jev":
        return None, None, f"the judge backend is {jev_judge.backend_kind(backend)}, not the real pinned judge"
    route = "openrouter:" + jev_judge.OPENROUTER_MODEL if isinstance(backend, jev_judge.OpenRouterBackend) else "typesafe"

    def judge(request):
        try:
            return jev_judge.judge(request, backend)
        except jev_judge.JudgeError as e:
            raise ValueError(str(e))
    # OpenRouter serves a dated build of jev-1.13 and nothing maps it to the pinned patch version, so that route
    # does not claim the pin (the same rule run_judged states).
    model = (jev_judge.OPENROUTER_MODEL + " (patch build not pinned)"
             if isinstance(backend, jev_judge.OpenRouterBackend) else jev_judge.PINNED_MODEL)
    return judge, {"model": model, "route": route,
                   "instruction_template_digest": jev_judge.instruction_template_digest("disclosed_facts")}, None


def run_labeled(source, cases, environ, consent=False, judge=None):
    """One report per judged row for its labeled fixtures: every case judged on the fields the row reads (one call
    per case), passed only when the judge's verdict is the label on all of them. Without `consent` nothing is
    sent and the row is not evaluated. `executed` counts the cases that really ran."""
    rows = [r for r in source["rows"] if r["tier"] == "judged"]
    reports = []
    if not consent:
        return [{"row": r["id"], "evaluated": False, "executed": 0,
                 "reason": "labelled sales go to the pinned judge, one paid call each; pass --judge live to spend it"}
                for r in rows]
    record = {}
    if judge is None:
        judge, record, why = pinned_judge(source, environ)
        if why:
            return [{"row": r["id"], "evaluated": False, "executed": 0, "reason": why} for r in rows]
    min_confidence = (source.get("judge") or {}).get("min_confidence")
    for row in rows:
        got = []
        for c in [c for c in cases if c["row"] == row["id"]]:
            request = {"clause": {"id": row["id"], "claim": row["statement"]},
                       "judge_model_id": (source.get("judge") or {}).get("model_id"),
                       "disclosed_facts": {f: c["input"].get(f) for f in row["proves"]}}
            if min_confidence is not None:
                request["min_confidence"] = min_confidence
            try:
                verdict = JUDGE_VERDICTS.get(judge(request).get("verdict"), "not_evaluable")
            except (ValueError, KeyError, TypeError, OSError) as e:
                verdict = f"error: {type(e).__name__}: {e}"
            got.append({"case": c["id"], "expect": c["expect"], "got": verdict, "ok": verdict == c["expect"],
                        "said": (f"{c['id']}: you labelled it {wording_base.word(c['expect'])}; the judge "
                                 + ("could not decide" if verdict == "not_evaluable" else
                                    f"said {wording_base.word(verdict)}" if verdict in ("met", "not_met") else "failed to answer"))})
        reports.append({"row": row["id"], "evaluated": True, "executed": len(got), "cases": got,
                        "summary": [g["said"] for g in got],
                        "passed": all(g["ok"] for g in got), "decided_by": record})
    return reports
