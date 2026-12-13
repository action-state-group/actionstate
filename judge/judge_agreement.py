#!/usr/bin/env python3
"""Measure a judge command against a pack's labelled cases, resumably.

  python3 scripts/judge_agreement.py --judge-cmd CMD --judge-model-id ID --out DIR \
      [--cases packs/eu-ai-act-obligations/fixtures/cases.json] \
      [--spec packs/eu-ai-act-obligations/compiled/compiled.json] [--only CASE,...] [--retry-errors]
      [--retry-unknown]

Each labelled case (the #199 form: case, rule_id, clause_id, why, expected, plus the conversation in
agent_interaction) becomes the request scripts/run_daily.py sends for one conversation with
judge_batch on: every judged clause of the contract, effective claim wording, the contract's
min_confidence, one call (run_daily._judge_request, judge_batch's shape). Only the labelled clause is
scored. The label never reaches the judge: the request carries the conversation, the contract's
clauses, the reference file paths and an opaque case header, never the case name, why or expected.

Calibration, not production: the declared precondition's gate (recompute.applies_gate) and the
recompute pre-checks are not run, so every judged clause, the high-risk-gated ones included, goes to
the judge; run_daily decides those before any model call (tests/test_judge_agreement.py tests that
separately). The report says so.

Agreement is an exact verdict match, so a not_evaluable answer to a not_evaluable label agrees. A call
that gives no valid answer (the judge failed, timed out or answered outside the contract) is an error:
reported apart and counted in the denominator as a disagreement.

Resumable, one checkpoint per case under --out (the paid-batch-runs rules), one run at a time
(.lock; a second run on the same --out is refused):
  manifest.json      frozen before the first call: the case list digest, the judge pin input (from the
                     judge's own description, scripts/judge_pin.py) and its digest, each reference
                     file's digest (policy, booking db) and each case's full request digest. A resume
                     whose cases, judge, reference files or requests differ is refused, naming what
                     changed.
  reference/         a copy of each reference file, taken when the manifest is frozen; every request
                     names these copies, so every call reads the bytes the manifest names.
  attempts/<case>.jsonl  the one record of a case: a "started" line before each call and a "finished"
                     line (verdict or error, rationale, usage) after it, each one write. A call with
                     no finished line was sent but its outcome is unknown. The case's result is its
                     latest attempt: a verdict is kept; an error is sent again only with
                     --retry-errors; an unknown outcome only with --retry-unknown. The report (report.json, report.md) counts every attempt as a call and sums the usage
of every finished attempt.
"""
import argparse
import datetime
import hashlib
import json
import fcntl
import os
import re
import shutil
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from capsulectl_calls import EvidenceUnavailable  # noqa: E402
from judge_pin import DEFAULT_JUDGE_TIMEOUT, describe_judge, pin_input  # noqa: E402
import run_daily  # noqa: E402

REPO = pathlib.Path(__file__).resolve().parents[1]
DEFAULT_CASES = REPO / "packs" / "eu-ai-act-obligations" / "fixtures" / "cases.json"
DEFAULT_SPEC = REPO / "packs" / "eu-ai-act-obligations" / "compiled" / "compiled.json"
LABEL_KEYS = ("case", "rule_id", "clause_id", "why", "expected")
CASE_ID = re.compile(r"[a-z0-9][a-z0-9-]{0,63}")  # a case id is a file name under --out, nothing more
CALIBRATION_NOTE = ("calibration: every judged clause goes to the judge in one batch per case; the declared "
                    "precondition's gate and the recompute pre-checks are not run, so the high-risk-gated "
                    "clauses are judged as if the precondition were high_risk")


class AgreementError(Exception):
    """A reason the run refuses to start or resume."""


def sha256_json(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def sha256_file(path):
    return hashlib.sha256(pathlib.Path(path).read_bytes()).hexdigest()


def judged_clauses(spec):
    """The contract's judged clauses as run_daily sends them: effective tier judged, effective claim."""
    switches = spec.get("switches") or {}
    return [dict(c, claim=run_daily.effective_claim(c, switches)) for c in spec["clauses"]
            if run_daily.effective_tier(c, switches) == "judged"]


def check_cases(doc, clauses, allow_out_of_scope):
    """Refuse a case list that cannot be scored: duplicate case ids, a clause_id that is not exactly
    one judged clause, a label the clause may not take, or no conversation."""
    by_id = {c["id"]: c for c in clauses}
    cases = doc.get("cases") if isinstance(doc, dict) else None
    if not isinstance(cases, list) or not cases:
        raise AgreementError("the cases file holds no cases")
    seen = set()
    for case in cases:
        name = case.get("case")
        if not isinstance(name, str) or not CASE_ID.fullmatch(name) or name in seen:
            raise AgreementError(f"case id {name!r} is missing, repeated or not lowercase letters, digits and "
                                 f"hyphens (it names files under --out)")
        seen.add(name)
        clause = by_id.get(case.get("clause_id"))
        if clause is None:
            raise AgreementError(f"case {name!r}: clause_id {case.get('clause_id')!r} is not a judged clause of the contract")
        if case.get("expected") not in run_daily.valid_verdicts(clause, allow_out_of_scope):
            raise AgreementError(f"case {name!r}: expected {case.get('expected')!r} is not a verdict {clause['id']!r} may take")
        messages = (case.get("agent_interaction") or {}).get("messages")
        if not isinstance(messages, list) or not messages:
            raise AgreementError(f"case {name!r} carries no conversation")
    return cases


def opaque_case(case):
    """The case header the judge sees: nothing of the case's name, which can carry its label."""
    return {"benchmark": "tau2", "domain": "airline",
            "task_id": "labelled-" + hashlib.sha256(case["case"].encode()).hexdigest()[:12], "trial": 0}


def build_request(case, clauses, judge_model_id, allow_out_of_scope, reference_files, min_confidence=None):
    body = {"case": opaque_case(case), "agent_interaction": case["agent_interaction"]}
    request = dict(run_daily._judge_request(body, REPO, judge_model_id, allow_out_of_scope, min_confidence,
                                            reference_files), clauses=clauses)
    sent = json.dumps(request)
    leaked = [k for k in LABEL_KEYS if k in ("case", "why") and json.dumps(case[k])[1:-1] in sent]
    if leaked:
        raise AgreementError(f"case {case['case']!r}: the request would carry its {leaked} to the judge")
    return request


def snapshot_paths(out, reference_files):
    """Where each reference file's copy lives under --out (the paths every request names)."""
    return {key: str((out / "reference" / f"{key}-{pathlib.Path(path).name}").resolve())
            for key, path in reference_files.items()}


def take_snapshot(out, reference_files, manifest):
    """Copy each reference file once, then check every copy holds the bytes the manifest names."""
    for key, copy in snapshot_paths(out, reference_files).items():
        copy = pathlib.Path(copy)
        if not copy.exists():
            copy.parent.mkdir(exist_ok=True)
            shutil.copyfile(reference_files[key], copy.with_name(copy.name + ".tmp"))
            os.replace(copy.with_name(copy.name + ".tmp"), copy)
        if sha256_file(copy) != manifest["reference_sha256"][key]:
            raise AgreementError(f"{copy} does not hold the {key} file the manifest names; use a new --out")


def manifest_for(out, cases_path, cases, clauses, spec, judge_cmd, judge_model_id, allow_out_of_scope, timeout):
    reference_files = run_daily.judge_reference_files(spec, REPO)
    pin = pin_input(spec, REPO, judge_model_id, describe_judge(judge_cmd, timeout))
    snapshot = snapshot_paths(out, reference_files)
    min_confidence = (spec.get("judge") or {}).get("min_confidence")
    requests = {c["case"]: build_request(c, clauses, judge_model_id, allow_out_of_scope, snapshot, min_confidence)
                for c in cases}
    return {"cases_file": str(pathlib.Path(cases_path).resolve().relative_to(REPO))
            if pathlib.Path(cases_path).resolve().is_relative_to(REPO) else str(cases_path),
            "cases_sha256": sha256_file(cases_path),
            "contract": spec.get("contract"), "contract_version": spec.get("contract_version"),
            "judge_model_id": judge_model_id, "judge_pin": pin, "judge_pin_sha256": sha256_json(pin),
            "reference_sha256": {key: sha256_file(path) for key, path in reference_files.items()},
            "request_sha256": {name: sha256_json(r) for name, r in requests.items()},
            "note": CALIBRATION_NOTE}, requests, reference_files


def freeze(out, manifest):
    """Write the manifest on the first run; on a resume, refuse any difference."""
    path = out / "manifest.json"
    if not path.exists():
        out.mkdir(parents=True, exist_ok=True)
        atomic_write(path, manifest)
        return
    frozen = json.loads(path.read_text())
    changed = [k for k in sorted(set(frozen) | set(manifest)) if frozen.get(k) != manifest.get(k)]
    if changed:
        raise AgreementError(f"{path} was frozen for another run; changed: {changed}. Use a new --out to start over")


def atomic_write(path, value):
    tmp = path.with_name(path.name + ".tmp")
    tmp.write_text(json.dumps(value, indent=1, sort_keys=True))
    os.replace(tmp, path)


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds")


def _lines(path):
    """The log's lines; one cut short by a crash mid-write is ignored (its attempt stays unknown)."""
    out = []
    for line in path.read_text().splitlines() if path.exists() else []:
        try:
            out.append(json.loads(line))
        except json.JSONDecodeError:
            continue
    return out


def attempts_of(out, name):
    """[{attempt, started_at, finished: the finished line or None}] for one case, in order."""
    lines = _lines(out / "attempts" / f"{name}.jsonl")
    finished = {line["attempt"]: line for line in lines if line.get("finished_at")}
    return [dict(line, finished=finished.get(line["attempt"])) for line in lines if not line.get("finished_at")]


def append_line(path, value):
    """One line in one write(2) on an O_APPEND descriptor, on a line of its own even after a line a
    crash cut short."""
    torn = path.exists() and path.stat().st_size and not path.read_bytes().endswith(b"\n")
    fd = os.open(path, os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o644)
    try:
        data = (("\n" if torn else "") + json.dumps(value) + "\n").encode()
        if os.write(fd, data) != len(data):
            raise AgreementError(f"{path}: a short write; stopping before any call it would leave unrecorded")
    finally:
        os.close(fd)


def latest(out, name):
    """The case's latest attempt (attempts_of()), or None if it has none."""
    attempts = attempts_of(out, name)
    return attempts[-1] if attempts else None


def hold_lock(out):
    """One run per --out: an exclusive lock held until this process exits."""
    out.mkdir(parents=True, exist_ok=True)
    handle = open(out / ".lock", "w")
    try:
        fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        handle.close()
        raise AgreementError(f"another judge_agreement run holds {out / '.lock'}; wait for it to finish")
    return handle


def run_case(out, case, request, clause, judge_cmd, timeout):
    """One attempt: a started line before the call, its finished line after it."""
    name = case["case"]
    (out / "attempts").mkdir(exist_ok=True)
    attempt = len(attempts_of(out, name)) + 1
    log = out / "attempts" / f"{name}.jsonl"
    append_line(log, {"attempt": attempt, "started_at": now()})
    result = {"attempt": attempt, "finished_at": None, "verdict": None, "rationale": None, "error": None,
              "usage": None}
    try:
        parsed = run_daily._call_judge(judge_cmd, request, timeout)
        if isinstance(parsed, dict):
            result["usage"] = parsed.get("call")
        if not isinstance(parsed, dict) or not isinstance(parsed.get("answers"), dict):
            raise EvidenceUnavailable(f"judge returned no valid batch answers: {str(parsed)[:300]}")
        for c in request["clauses"]:
            run_daily.checked_answer(parsed["answers"].get(c["id"]),
                                     run_daily.valid_verdicts(c, request["allow_out_of_scope"]))
        answer = parsed["answers"][clause["id"]]
        result["verdict"], result["rationale"] = answer["verdict"], answer.get("rationale")
    except EvidenceUnavailable as e:
        result["error"] = str(e)
    result["finished_at"] = now()
    append_line(log, result)
    return result


def report(out, cases, manifest):
    rows, calls, unknown, cost, cost_missing = {}, 0, [], 0.0, 0
    for case in cases:
        name = case["case"]
        attempts = attempts_of(out, name)
        calls += len(attempts)
        for a in attempts:
            if a["finished"] is None:
                unknown.append({"case": name, "attempt": a["attempt"]})
                continue
            usage = a["finished"].get("usage") or {}
            if isinstance(usage.get("cost_usd"), (int, float)):
                cost += usage["cost_usd"]
            else:
                cost_missing += 1
        last = attempts[-1] if attempts else None
        result = last["finished"] if last else None
        row = rows.setdefault(case["clause_id"], {"clause_id": case["clause_id"], "rule_id": case.get("rule_id"),
                                                  "n": 0, "agree": 0, "disagree": 0, "errors": 0, "pending": 0,
                                                  "cases": []})
        if result is None:
            row["pending"] += 1
            continue
        row["n"] += 1
        outcome = "error" if result["error"] else ("agree" if result["verdict"] == case["expected"] else "disagree")
        row[{"error": "errors", "agree": "agree", "disagree": "disagree"}[outcome]] += 1
        row["cases"].append({"case": name, "expected": case["expected"], "verdict": result["verdict"],
                             "outcome": outcome, **({"error": result["error"]} if result["error"] else {})})
    total = {k: sum(r[k] for r in rows.values()) for k in ("n", "agree", "disagree", "errors", "pending")}
    doc = {"judge_model_id": manifest["judge_model_id"], "judge_pin": manifest["judge_pin"],
           "judge_pin_sha256": manifest["judge_pin_sha256"], "cases_sha256": manifest["cases_sha256"],
           "contract": manifest["contract"], "contract_version": manifest["contract_version"],
           "note": manifest["note"], "rows": list(rows.values()), "overall": total,
           "calls": calls, "unknown_outcome_attempts": unknown,
           "cost_usd_reported": round(cost, 6), "attempts_without_cost": cost_missing}
    atomic_write(out / "report.json", doc)
    (out / "report.md").write_text(markdown(doc))
    return doc


def rate(agree, n):
    return f"{agree}/{n} ({100 * agree / n:.0f}%)" if n else "0/0"


def markdown(doc):
    lines = [f"Judge `{doc['judge_model_id']}` on {doc['contract']} {doc['contract_version']} "
             f"(pin input sha256 `{doc['judge_pin_sha256'][:16]}`, cases sha256 `{doc['cases_sha256'][:16]}`).",
             "", f"_{doc['note']}._", "",
             "| Row | Rule | Agree / n | Errors |", "|---|---|---|---|"]
    for r in doc["rows"]:
        lines.append(f"| `{r['clause_id']}` | {r['rule_id'] or '-'} | {rate(r['agree'], r['n'])} | {r['errors']} |")
    o = doc["overall"]
    lines.append(f"| **overall** | | **{rate(o['agree'], o['n'])}** | {o['errors']} |")
    lines += ["", f"Calls: {doc['calls']} (unknown outcomes: {len(doc['unknown_outcome_attempts'])}); "
                  f"cost Goose reported: ${doc['cost_usd_reported']} "
                  f"over every finished attempt ({doc['attempts_without_cost']} reported none). "
                  f"Pending: {o['pending']}.", ""]
    misses = [c for r in doc["rows"] for c in r["cases"] if c["outcome"] != "agree"]
    if misses:
        lines += ["Disagreements and errors:", ""]
        lines += [f"- `{c['case']}`: expected {c['expected']}, got {c['verdict'] or 'no answer'}"
                  + (f" ({c['error'][:160]})" if c.get("error") else "") for c in misses]
    return "\n".join(lines) + "\n"


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--judge-cmd", required=True)
    ap.add_argument("--judge-model-id", required=True)
    ap.add_argument("--out", required=True, type=pathlib.Path)
    ap.add_argument("--cases", type=pathlib.Path, default=DEFAULT_CASES)
    ap.add_argument("--spec", type=pathlib.Path, default=DEFAULT_SPEC)
    ap.add_argument("--only", help="comma-separated case ids: run only these (the rest stay pending)")
    ap.add_argument("--retry-errors", action="store_true", help="rerun cases whose last result is an error")
    ap.add_argument("--retry-unknown", action="store_true",
                    help="send again a case whose last call's outcome is unknown (sent, never written back)")
    ap.add_argument("--timeout", type=int, default=DEFAULT_JUDGE_TIMEOUT)
    args = ap.parse_args(argv)
    lock = None
    try:
        spec = json.loads(args.spec.read_text())
        allow = bool((spec.get("switches") or {}).get("out_of_scope_verdict"))
        clauses = judged_clauses(spec)
        doc = json.loads(args.cases.read_text())
        cases = check_cases(doc, clauses, allow)
        only = set(args.only.split(",")) if args.only else None
        if only and only - {c["case"] for c in cases}:
            raise AgreementError(f"--only names unknown cases: {sorted(only - {c['case'] for c in cases})}")
        lock = hold_lock(args.out)
        manifest, requests, reference_files = manifest_for(args.out, args.cases, cases, clauses, spec, args.judge_cmd,
                                                           args.judge_model_id, allow, args.timeout)
        freeze(args.out, manifest)
        take_snapshot(args.out, reference_files, manifest)
        by_id = {c["id"]: c for c in clauses}
        for case in cases:
            if only and case["case"] not in only:
                continue
            last = latest(args.out, case["case"])
            if last is not None:
                if last["finished"] is None:
                    if not args.retry_unknown:
                        print(f"judge_agreement: {case['case']}: its last call's outcome is unknown; not sent "
                              f"again without --retry-unknown", file=sys.stderr)
                        continue
                elif not (last["finished"]["error"] and args.retry_errors):
                    continue
            result = run_case(args.out, case, requests[case["case"]], by_id[case["clause_id"]], args.judge_cmd,
                              args.timeout)
            print(json.dumps({"case": case["case"], "expected": case["expected"], "verdict": result["verdict"],
                              "error": result["error"]}), file=sys.stderr)
        summary = report(args.out, cases, manifest)
    except (AgreementError, EvidenceUnavailable, OSError, ValueError, KeyError) as e:
        print(f"judge_agreement: {type(e).__name__}: {e}", file=sys.stderr)
        return 2
    except KeyboardInterrupt:
        print("judge_agreement: interrupted; the call in flight is an unknown outcome. Run the same command "
              "to resume", file=sys.stderr)
        return 130
    finally:
        if lock:
            lock.close()
    print(json.dumps({"overall": summary["overall"], "calls": summary["calls"],
                      "unknown_outcome_attempts": len(summary["unknown_outcome_attempts"]),
                      "report": str(args.out / "report.md")}, indent=1))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
