#!/usr/bin/env python3
"""Exercise script for skills/daily-judge-and-close: run one day, end to end.

It performs the skill's steps in order and calls only the verbs the skill lists:
judge pin, book case set seal, get, verify, book case publish, book close. It reads a
profile's case shelf (one case book per support ticket, evidencebook#1209) with the reader
judge/case_shelf.py shares with run_case_set.py, run_weekly.py and rollup_day.py, and
judges with run_case_set.py's judge_case (evidencebook-skills#833). The judge is an external command
(--judge-cmd) that reads one case on stdin and prints {"verdict", "rationale"};
for every judged-tier clause this script never decides a verdict itself -- the one
exception, a clause whose effective tier is "recomputed", is its own paragraph
below. Any consequential step that produces no record stops the run with
`evidence unavailable` before the next one.

The request also carries `judge_model_id` (--judge-model-id, verbatim) so a judge
command that talks to a real, named model can refuse rather than silently seal a
judge_pin_digest (see step 1 below) that misstates which model actually judged --
--judge-model-id is operator-supplied free text, cross-checked against nothing
else in this script, so a judge that pins its own model internally (e.g. a fixed
API model string) is the only thing that can catch a mismatch.

    run_daily.py --profile tau2 --spec packs/tau2-airline-policy/compiled/compiled.json \\
        --judge-cmd "python3 judge/tests/stub_judge.py" --judge-model-id stub-judge/0 \\
        --date 2026-09-16 --out RUN_DIR

The day rule: a case belongs to the UTC day of its first source row, whenever it was
imported, and its reports say `period: day:<that day>`. The day's Closes are one per case
book (`book close --case`): every book of the day, and every book that committed an import
record, its conversation Capsule or a clause report on it, since a Close covers what its book
committed in its period. A day that has not ended is refused before anything is read.

Re-running a day seals nothing new: a clause already judged under this pin, pack and
conversation is not judged again, the run's last seal leaves every case_bundle current, and
`book close` returns each book's existing Close.

Rubric switches: a compiled contract may carry a top-level "switches" dict and,
per clause, a "tier_switch" ({"flag", "tier_when_on"}) and/or "claim_switch"
({"flag", "claim_when_on"}). Every switch defaults off when the contract or the
clause doesn't mention it, which is exactly today's behaviour -- a contract that
predates switches (packs/tau2-airline-policy/compiled/compiled.json) is untouched. See effective_tier()/
effective_claim() below and packs/airline-support-outcomes/compiled/compiled.json's own "switches" block
for what each one does.

A clause whose effective tier is "recomputed" never reaches the judge command at
all: judge/recompute.py's registered checker runs instead (see
recomputed_answer()). A judged clause may name a "recompute_precheck"
(judge/recompute.py's RECOMPUTE_PRECHECKS): it runs first, and when it decides a
session, that session's clause is not sent to the judge and its report is sealed as
a recomputed determination (see precheck_answer() and case_answers()). A contract may additionally set a top-level "judge_batch": true
to have every judged clause of one case go through the judge command in a single
call (judge_batch() below) instead of one call per clause -- a cost fix (the policy
text was being sent once per criterion, nine times per conversation). A contract that
doesn't set judge_batch keeps calling judge() once per clause, unchanged.

The judge pin (judge/judge_pin.py) covers the model id, the compiled prompt and
axes, the sampling params, the pack source's digest and the instruction template the
judge command reports sending; a clause marked never_out_of_scope is never offered
out_of_scope. Every judge-cmd call runs under --judge-timeout, and an unparseable
or incomplete answer stops the run with `evidence unavailable`, never a crash.

The reference files a judge or checker reads besides the conversation (the policy
text and the booking database) come from the compiled contract's own
`judge.reference_files` ({"policy", "booking_db"}, repo-root-relative paths), and
default to tau2 airline's `examples/airline-data/policy.md` / `examples/airline-data/db.json` when the
contract names none -- every pack compiled before this field existed, unchanged.
See judge_reference_files().
"""

import argparse
import datetime
import hashlib
import json
import pathlib
import shlex
import subprocess
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
# The repo this script lives in. A spec's own depth no longer says where the root is: it sits at
# packs/<pack>/compiled/compiled.json, not examples/<name>/compiled.json (#709).
REPO_ROOT = pathlib.Path(__file__).resolve().parents[1]
from clause_report import CLAUSE_REPORT  # noqa: E402
from capsulectl_calls import EvidenceUnavailable, case_books, case_id_of, run, verify  # noqa: E402
from case_shelf import (REPORT_ACTION, NotJudgeable, ShelfCase, _on_case_day, _utc_day, bundle_of, committed_days,  # noqa: E402
                        judge_pin_digest, read_case, read_shelf, seal_set, shelf_lock, source_day)
from judge_pin import DEFAULT_JUDGE_TIMEOUT, describe_judge, pin_input as build_pin_input, template_of  # noqa: E402
from recompute import CheckerUnavailable, OUT_OF_SCOPE_CHECKS, OUT_OF_SCOPE_PRECHECKS, RECOMPUTE_CHECKS, RECOMPUTE_PRECHECKS, applies_gate  # noqa: E402
from result_v0 import legacy_ungranted  # noqa: E402
from result_v0 import EVIDENCE_STATES  # noqa: E402
from rollup import RETIRED_NOT_APPLICABLE, RETIRED_NOT_APPLICABLE_REASON, RollupError  # noqa: E402

VERDICTS = {"met", "not_met", "not_evaluable"}
VERDICTS_WITH_OOS = VERDICTS | {"out_of_scope"}


def checked_answer(answer, valid_verdicts=VERDICTS):
    """The judge's (or checker's) answer, refused unless it carries one of the
    allowed verdicts -- VERDICTS, or VERDICTS_WITH_OOS when the contract's
    out_of_scope_verdict switch is on for this clause."""
    if isinstance(answer, dict) and ("gate" in answer or "gate_record" in answer):
        # `gate` and `gate_record` are how run_daily marks an answer the declared precondition
        # decided (gated_answer); a judge or checker cannot claim that provenance for its own.
        answer = {k: v for k, v in answer.items() if k not in ("gate", "gate_record")}
    if isinstance(answer, dict) and answer.get("verdict") == RETIRED_NOT_APPLICABLE:
        raise EvidenceUnavailable(f"judge returned no valid verdict: {RETIRED_NOT_APPLICABLE_REASON}: {answer!r}")
    if not isinstance(answer, dict) or answer.get("verdict") not in valid_verdicts:
        raise EvidenceUnavailable(f"judge returned no valid verdict: {answer!r}")
    if "evidence_state" in answer and (answer["verdict"] != "not_evaluable"
                                       or not (isinstance(answer["evidence_state"], str)
                                               and answer["evidence_state"] in EVIDENCE_STATES)):
        # Evidence Result v0 section 1: only a not_evaluable answer has one, and it is one of three values.
        raise EvidenceUnavailable(f"judge returned an evidence_state that is not one of "
                                  f"{sorted(EVIDENCE_STATES)} on a not_evaluable answer: {answer!r}")
    return answer


def as_asked(clause):
    """The clause as the judge is asked it: a row whose applicability its pre-check decides, and which applies, is
    asked without out_of_scope."""
    if clause.get("recompute_precheck") in OUT_OF_SCOPE_PRECHECKS:
        return dict(clause, never_out_of_scope=True)
    return clause


def effective_tier(clause, switches):
    """clause["tier"], unless the clause names a tier_switch and that flag is on in
    the contract's "switches" -- e.g. within_fare_rules_recomputed flips
    policy_compliance.within_fare_rules from judged to recomputed. Missing from
    `switches` reads as off, so a contract or clause that never mentions a
    tier_switch behaves exactly as before."""
    tier_switch = clause.get("tier_switch")
    if tier_switch and switches.get(tier_switch["flag"]):
        return tier_switch["tier_when_on"]
    return clause["tier"]


def effective_claim(clause, switches):
    """clause["claim"], unless the clause names a claim_switch and that flag is on --
    e.g. done_in_full_refusal_aware swaps in wording that counts a policy-correct
    refusal as done in full. Same off-by-default rule as effective_tier()."""
    claim_switch = clause.get("claim_switch")
    if claim_switch and switches.get(claim_switch["flag"]):
        return claim_switch["claim_when_on"]
    return clause["claim"]


# The reference files a pack judges against when its compiled contract names none:
# tau2 airline's own, the only data every pack compiled before
# `judge.reference_files` existed was judged against.
DEFAULT_REFERENCE_FILES = {"policy": "examples/airline-data/policy.md", "booking_db": "examples/airline-data/db.json"}


def judge_reference_files(spec, root):
    """{"policy": path, "booking_db": path} for the judge and checker requests, from
    the compiled contract's `judge.reference_files` (compiler/pack_compile.py passes a
    pack source's own through), else DEFAULT_REFERENCE_FILES. Each is a relative
    path under `root` (the repo root run_daily.py already resolves the prompt and
    axes against); an absolute path, a `..` step, or a symlink that resolves outside
    `root` is refused with EvidenceUnavailable -- a contract never points the judge
    at a file outside the repo it was compiled in."""
    named = (spec.get("judge") or {}).get("reference_files")
    rel = DEFAULT_REFERENCE_FILES if named is None else named
    if not isinstance(rel, dict) or set(rel) != set(DEFAULT_REFERENCE_FILES):
        raise EvidenceUnavailable(f"judge.reference_files must name exactly {sorted(DEFAULT_REFERENCE_FILES)!r}; "
                                  f"got {rel!r}")
    root_resolved = root.resolve()
    files = {}
    for key in DEFAULT_REFERENCE_FILES:
        value = rel[key]
        if not isinstance(value, str) or not value.strip():
            raise EvidenceUnavailable(f"judge.reference_files.{key} must be a non-empty path")
        parts = pathlib.PurePosixPath(value)
        if parts.is_absolute() or ".." in parts.parts:
            raise EvidenceUnavailable(f"judge.reference_files.{key} must be relative to the repo root "
                                      f"with no '..': {value!r}")
        path = (root / value).resolve()
        if not path.is_relative_to(root_resolved):
            raise EvidenceUnavailable(f"judge.reference_files.{key} resolves outside the repo root: {value!r}")
        files[key] = str(path)  # the checked, resolved path: a symlink swapped later can't redirect it
    return files


def _judge_request(case_payload, spec_root, judge_model_id, allow_out_of_scope, min_confidence=None,
                   reference_files=None):
    files = reference_files or judge_reference_files({}, spec_root)
    request = {"case": case_payload["case"], "agent_interaction": case_payload["agent_interaction"],
               "policy": files["policy"], "booking_db": files["booking_db"],
               "judge_model_id": judge_model_id, "allow_out_of_scope": allow_out_of_scope}
    if min_confidence is not None:
        request["min_confidence"] = min_confidence
    return request


def valid_verdicts(clause, allow_out_of_scope):
    """VERDICTS, plus out_of_scope when the switch is on and the clause may be
    out of scope at all (never_out_of_scope clauses may not)."""
    if allow_out_of_scope and not clause.get("never_out_of_scope"):
        return VERDICTS_WITH_OOS
    return VERDICTS


JUDGE_GRACE_SECONDS = 20


def _call_judge(cmd, request, timeout):
    """One judge-cmd call under a timeout; any failure -- non-zero exit, timeout,
    output that is not JSON -- is EvidenceUnavailable, never a crash. On a timeout or an
    interrupt the judge gets SIGTERM and JUDGE_GRACE_SECONDS to clean up (a harness judge such as
    judge/judges/goose_judge.py kills the processes it started, which outlive it otherwise)
    before it is killed outright."""
    try:
        proc = subprocess.Popen(shlex.split(cmd), stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                stderr=subprocess.PIPE, text=True)
    except OSError as e:
        raise EvidenceUnavailable(f"judge command could not run: {e}")
    try:
        out, err = proc.communicate(json.dumps(request), timeout=timeout)
    except BaseException as e:
        proc.terminate()
        try:
            proc.communicate(timeout=JUDGE_GRACE_SECONDS)
        except subprocess.TimeoutExpired:
            proc.kill()
            try:
                proc.communicate(timeout=JUDGE_GRACE_SECONDS)
            except subprocess.TimeoutExpired:
                # A process the judge left behind still holds its pipes; stop reading them.
                for pipe in (proc.stdout, proc.stderr):
                    pipe.close()
                proc.wait()
        if isinstance(e, subprocess.TimeoutExpired):
            raise EvidenceUnavailable(f"judge did not answer within {timeout}s")
        raise
    if proc.returncode != 0:
        raise EvidenceUnavailable(f"judge exited {proc.returncode}: {err.strip()}")
    try:
        return json.loads(out)
    except json.JSONDecodeError as e:
        raise EvidenceUnavailable(f"judge output is not JSON: {e}")


def judge(cmd, case_payload, clause, spec_root, judge_model_id, allow_out_of_scope=False,
          min_confidence=None, timeout=DEFAULT_JUDGE_TIMEOUT, reference_files=None):
    """Judge exactly one clause with one judge-cmd call. What packs/tau2-airline-policy/compiled/compiled.json
    (judge/tests/stub_judge.py) and any contract without "judge_batch": true uses."""
    request = dict(_judge_request(case_payload, spec_root, judge_model_id, allow_out_of_scope, min_confidence,
                                  reference_files), clause=clause)
    return judged_answer(_call_judge(cmd, request, timeout), valid_verdicts(clause, allow_out_of_scope))


def judged_answer(answer, valid_verdicts=VERDICTS):
    """checked_answer() of a judge's answer, with the evidence state a judge that was handed the case record and
    answered not_evaluable without stating one reached: INSUFFICIENT, the records were found and it could not decide
    on them (Evidence Result v0 section 1; Sherlock2, evidence-network, 2026-12-15). UNKNOWN stays for an answer
    that is not a judge's, such as a checker error."""
    answer = checked_answer(answer, valid_verdicts)
    if answer["verdict"] == "not_evaluable" and "evidence_state" not in answer:
        answer = {**answer, "evidence_state": "INSUFFICIENT"}
    return answer


def judge_batch(cmd, case_payload, clauses, spec_root, judge_model_id, allow_out_of_scope=False,
                min_confidence=None, timeout=DEFAULT_JUDGE_TIMEOUT, reference_files=None):
    """Judge every clause in `clauses` with ONE judge-cmd call: one conversation,
    one policy text, one request. clause_id -> checked answer, one entry per
    clause passed in -- a judge command that drops or invents a clause id fails
    this closed via checked_answer(), same as a bad single-clause answer would."""
    request = dict(_judge_request(case_payload, spec_root, judge_model_id, allow_out_of_scope, min_confidence,
                                  reference_files), clauses=clauses)
    parsed = _call_judge(cmd, request, timeout)
    if not isinstance(parsed, dict) or not isinstance(parsed.get("answers"), dict):
        raise EvidenceUnavailable(f"judge returned no valid batch answers: {parsed!r}")
    return {clause["id"]: judged_answer(parsed["answers"].get(clause["id"]),
                                        valid_verdicts(clause, allow_out_of_scope))
            for clause in clauses}


def gated_answer(clause, allow_out_of_scope):
    """The out_of_scope answer of a clause the pack's declared precondition gates out
    (recompute.applies_gate), or None when the clause applies. A malformed gate fails
    the run closed, like an unregistered checker; so does a gate answer the contract's
    out_of_scope_verdict switch does not allow."""
    try:
        answer = applies_gate(clause)
    except ValueError as e:
        raise EvidenceUnavailable(str(e)) from e
    if answer is None:
        return None
    return {**checked_answer(answer, valid_verdicts(clause, allow_out_of_scope)), "gate": True,
            "gate_record": answer["gate_record"]}


def _fare_rules_without_out_of_scope(name, answer, allowed):
    """capsule-engine reads out_of_scope where no fare rules call was made. Where the run does not offer that
    verdict (the out_of_scope_verdict switch is off), nothing was broken: `met`, as before."""
    if (name == "policy_compliance.within_fare_rules" and isinstance(answer, dict)
            and answer.get("verdict") == "out_of_scope" and "out_of_scope" not in allowed):
        return dict(answer, verdict="met")
    return answer


def recomputed_answer(case_payload, clause, spec_root, reference_files=None, allow_out_of_scope=False):
    """Run the registered deterministic checker for a tier:recomputed clause.
    Refuses -- fails the run closed -- for a clause that names no registered
    checker, rather than inventing one: skills/daily-judge-and-close/SKILL.md's
    own rule for a fold with no registered implementation, applied here since the
    capsulectl-engine fold plugin itself doesn't exist yet. A clause the declared
    precondition gates out is answered by gated_answer() first."""
    gated = gated_answer(clause, allow_out_of_scope)
    if gated is not None:
        return gated
    checker = RECOMPUTE_CHECKS.get(clause["id"])
    if checker is None:
        raise EvidenceUnavailable(f"clause {clause['id']!r} is tier 'recomputed' but names no registered checker")
    files = reference_files or judge_reference_files({}, spec_root)
    request = {"clause": clause, "case": case_payload["case"],
               "agent_interaction": case_payload["agent_interaction"],
               "policy": files["policy"], "booking_db": files["booking_db"]}
    allowed = (valid_verdicts(clause, allow_out_of_scope) if clause["id"] in OUT_OF_SCOPE_CHECKS else VERDICTS)
    try:
        answer = checker(request)
    except CheckerUnavailable as e:
        raise EvidenceUnavailable(f"clause {clause['id']!r}: {e}") from e
    return checked_answer(_fare_rules_without_out_of_scope(clause["id"], answer, allowed), allowed)


def precheck_answer(case_payload, clause, spec_root, reference_files=None, allow_out_of_scope=False):
    """A tier:judged clause's recompute pre-check (its compiled
    "recompute_precheck", a key of judge/recompute.py's RECOMPUTE_PRECHECKS),
    run before the judge: None when the clause names none or the pre-check
    leaves the session to the judge, else the checked answer that replaces the
    judge for this session. A named pre-check that is not registered fails the
    run closed, the same rule recomputed_answer() applies to a checker. A clause the
    declared precondition gates out never reaches the judge (gated_answer())."""
    gated = gated_answer(clause, allow_out_of_scope)
    if gated is not None:
        return gated
    name = clause.get("recompute_precheck")
    if not name:
        return None
    precheck = RECOMPUTE_PRECHECKS.get(name)
    if precheck is None:
        raise EvidenceUnavailable(f"clause {clause['id']!r} names recompute_precheck {name!r}, which is not registered")
    files = reference_files or judge_reference_files({}, spec_root)
    request = {"clause": clause, "case": case_payload["case"],
               "agent_interaction": case_payload["agent_interaction"],
               "policy": files["policy"], "booking_db": files["booking_db"]}
    try:
        answer = precheck(request)
    except CheckerUnavailable as e:  # never the judge instead: a missing checker fails the run
        raise EvidenceUnavailable(f"clause {clause['id']!r}: {e}") from e
    allowed = valid_verdicts(clause, allow_out_of_scope) if name in OUT_OF_SCOPE_PRECHECKS else VERDICTS
    return None if answer is None else checked_answer(_fare_rules_without_out_of_scope(name, answer, allowed), allowed)


def case_answers(body, spec, switches, root, judge_cmd, judge_model_id, allow_out_of_scope=False,
                 judge_batch_mode=False, min_confidence=None, timeout=DEFAULT_JUDGE_TIMEOUT,
                 reference_files=None):
    """Every clause's answer for one case: recomputed clauses through their
    checker, judged clauses through their recompute pre-check first
    (precheck_answer()) and the judge command only for those the pre-check
    leaves to it. Returns (clause_id -> answer, the set of clause ids a
    pre-check decided). Any other tier is skipped."""
    judged_clauses, recomputed_clauses = [], []
    for clause in spec["clauses"]:
        tier = effective_tier(clause, switches)
        if tier == "judged":
            judged_clauses.append(dict(clause, claim=effective_claim(clause, switches)))
        elif tier == "recomputed":
            recomputed_clauses.append(clause)
        # any other tier: skipped, same as today's `continue`

    answers = {clause["id"]: recomputed_answer(body, clause, root, reference_files, allow_out_of_scope)
               for clause in recomputed_clauses}
    prechecked = {}
    for clause in judged_clauses:
        pre = precheck_answer(body, clause, root, reference_files, allow_out_of_scope)
        if pre is not None:
            prechecked[clause["id"]] = pre
    answers.update(prechecked)
    judged_clauses = [as_asked(clause) for clause in judged_clauses if clause["id"] not in prechecked]
    if judged_clauses:
        if judge_batch_mode:
            answers.update(judge_batch(judge_cmd, body, judged_clauses, root, judge_model_id,
                                       allow_out_of_scope, min_confidence, timeout, reference_files))
        else:
            for clause in judged_clauses:
                answers[clause["id"]] = judge(judge_cmd, body, clause, root, judge_model_id,
                                              allow_out_of_scope, min_confidence, timeout, reference_files)
    return answers, set(prechecked)


def build_report(clause, switches, answer, contract, case_id, capsule_id, pin, day,
                 contract_ref=None, judge_pin=None, pack_source_digest=None, prechecked=False,
                 reference_digests=None):
    """The clause-report/v1 body for one clause -- pure, no I/O. `judge_pin_digest`
    is sealed only for a tier judged clause: a recomputed one was never judged, and
    citing the pinned judge's digest on it would misstate which model (none) actually
    produced the verdict, exactly the misattribution this module's own docstring warns
    about for a stale --judge-model-id.
    `clause_claim` always records the exact wording actually judged against, so a
    claim_switch flip is visible on the record itself, not just inferable from the day
    it was sealed.

    `contract_ref` (the compiled contract's `<contract_id>@<version>`, the same value
    every Result v0 claim names) and `judge_pin` (the exact `capsulectl judge pin`
    input -- model_id, prompt_digest, axes_digest, sampling_params -- whose JSON-DIGEST
    IS `judge_pin_digest`) are sealed on the record when given, so a reader of the
    disclosed report can see WHICH model, prompt and axes the pin names and recompute
    the digest from them, instead of being handed an opaque hash. `period` is the
    judged window, `day:<YYYY-MM-DD>`. `judge_pin` follows the same rule as the
    digest: never on a recomputed clause.

    `prechecked` marks a judged clause whose verdict came from its recompute
    pre-check (precheck_answer()) instead of the judge: sealed as a recomputed
    determination citing the pre-check, with no judge pin -- no model produced
    it.

    `reference_digests` ({"policy", "booking_db"} -> SHA-256 of the reference file the judge was given) is
    sealed beside the pin on a judged report when given, so a blind packet can later hand a reviewer those
    files by content and show they are the ones judged (judge/run_weekly.py, #850). It is not in the pin:
    adding it moves no pin and judges nothing again."""
    tier = effective_tier(clause, switches)
    report = {"record_type": CLAUSE_REPORT,
              "contract": contract, "clause_id": clause["id"], "case_id": case_id,
              "source_capsule_id": capsule_id,
              "verdict": answer["verdict"], "rationale": answer.get("rationale", ""),
              "period": f"day:{day}",
              "clause_claim": effective_claim(clause, switches)}
    if answer.get("evidence_state"):
        # What a not_evaluable verdict reached (INSUFFICIENT, GAP or UNKNOWN): the claim's sufficiency states it.
        report["evidence_state"] = answer["evidence_state"]
    if contract_ref is not None:
        report["contract_ref"] = contract_ref
    if pack_source_digest is not None:
        report["pack_source_digest"] = pack_source_digest
    if answer.get("gate"):
        # Decided by the declared precondition (recompute.applies_gate), whatever the tier:
        # no model produced it and no judge pin applies.
        report["epistemic_type"] = "recomputed_determination"
        report["checker_ref"] = f"{applies_gate.__module__}.{applies_gate.__qualname__}"
        if answer.get("gate_record") is not None and contract_ref is not None and not legacy_ungranted(contract_ref):
            # Which out_of_scope branch applied, sealed with the row so the Result's claim cites it
            # (#798). Not under a legacy contract version, whose reports keep their exact bytes.
            report["gate"] = dict(answer["gate_record"])
    elif tier == "judged" and prechecked:
        report["epistemic_type"] = "recomputed_determination"
        precheck = RECOMPUTE_PRECHECKS[clause["recompute_precheck"]]
        report["checker_ref"] = f"{precheck.__module__}.{precheck.__qualname__}"
    elif tier == "judged":
        report["epistemic_type"] = "semantic_judgment"
        report["judge_pin_digest"] = pin
        if judge_pin is not None:
            report["judge_pin"] = dict(judge_pin)
        if reference_digests is not None:
            report["reference_digests"] = dict(reference_digests)
    else:
        report["epistemic_type"] = "recomputed_determination"
        checker = RECOMPUTE_CHECKS[clause["id"]]
        report["checker_ref"] = f"{checker.__module__}.{checker.__qualname__}"
    return report


def ended(day, now=None):
    """Whether the UTC day has ended: `book close` refuses one that has not."""
    now = now or datetime.datetime.now(datetime.timezone.utc)
    return day < now.date()


def _may_commit_on(bundle, day):
    """Whether a record of this case book other than its own reports could have been committed on `day`: the
    conversation Capsule is the one record committed_days counts besides the import records and our reports, and
    only reading the book says which record it is, so any other record committed that day asks for the read."""
    for record in bundle.get("records") or []:
        action = record.get("action_id") or ""
        if "/case/" in action or action.startswith(REPORT_ACTION):
            continue
        if _utc_day((record.get("evidence_record_header") or {}).get("committed_at")) == str(day):
            return True
    return False


def read_day_shelf(ctl, profile, day):
    """read_shelf(ctl, profile, "all", "none", None, strict=False) as the day's run uses it, reading a book's records
    only when the day needs them: the books of the day (first source row on it), and a book that may have committed
    its conversation Capsule on it (see _may_commit_on). Any other book is closed by this day only if it committed
    an import record or a report on it, which its bundle states, so it is not read: a day on which no case falls
    reads no book's records, and the same shelf comes back (same cases, the same closes_due). Every book of the
    report's period is read once, strictly, by `--check-shelf` before any day is judged."""
    if not case_books(ctl, profile):
        return {}, []  # an empty shelf: `case set seal` refuses it
    sealed = seal_set(ctl, profile, "all", "none", None)
    out = []
    for entry in sealed.get("cases") or []:
        bundle = bundle_of(ctl, profile, entry["record"])
        first = source_day(bundle)
        if first != str(day) and not _may_commit_on(bundle, day):
            out.append(ShelfCase(entry["case"], entry["record"], None, None, [], first, first,
                                 committed_days(bundle, None)))
            continue
        try:
            conv_id, conv, bodies, case_day = read_case(ctl, profile, entry["case"], bundle)
        except NotJudgeable as e:
            out.append(ShelfCase(entry["case"], entry["record"], None, None, [], first, first,
                                 committed_days(bundle, None), str(e)))
            continue
        out.append(ShelfCase(entry["case"], entry["record"], conv_id, conv, _on_case_day(bodies, case_day), first,
                             case_day, committed_days(bundle, conv_id)))
    return sealed, out


def check_shelf(argv):
    """`--check-shelf --profile P --from D --to D`: read every case book of the period once, strictly, as
    judge/run_case_set.py's last step does (a record that cannot be read, a book with no conversation or two, one
    that states no time), and say nothing is judged. judge/report.sh runs it before its first daily run, so a
    report that cannot read a book fails before anything is judged or sealed; the daily runs read a book only when
    their day needs it (read_day_shelf)."""
    ap = argparse.ArgumentParser(prog="run_daily.py --check-shelf")
    ap.add_argument("--check-shelf", action="store_true", required=True)
    ap.add_argument("--profile", required=True)
    ap.add_argument("--from", dest="period_from", required=True)
    ap.add_argument("--to", dest="period_to", required=True)
    ap.add_argument("--capsulectl", default="capsulectl")
    args = ap.parse_args(argv)
    log = {"skill": "daily-judge-and-close", "check_shelf": [args.period_from, args.period_to], "profile": args.profile}
    try:
        with shelf_lock(args.profile):
            _, shelf = read_shelf(args.capsulectl, args.profile, "all", "none", (args.period_from, args.period_to))
        log["cases"] = len(shelf)
    except EvidenceUnavailable as e:
        if NO_CASE_IN_PERIOD not in str(e):
            log["evidence_unavailable"] = str(e)
            print(json.dumps(log, indent=2))
            return 2
        log["cases"] = 0
    print(json.dumps(log, indent=2))
    return 0


def closes_due(shelf, day):
    """The case books the daily Close for `day` is sealed in: every book of the day (its first source row is
    on it) and every book that committed an import record, its conversation Capsule or a clause report on it.
    A Close covers its book's records by commit time, so this keeps each such record in a Close: a ticket
    imported days after its day, and the reports a run seals the day after the day it judges, are closed by
    the run for the day they were committed (#833)."""
    return sorted({c.book_case for c in shelf if c.source_day == str(day) or str(day) in c.committed})


def close_dir(closes, book_case):
    """The folder one case book's Close files go in: one per book, named so that no two case ids share it
    (the readable part alone could: `a:b` and `a_b`)."""
    from rollup_day import safe_filename  # rollup_day imports this module, so not at the top
    return closes / f"{safe_filename(book_case)}-{hashlib.sha256(book_case.encode()).hexdigest()[:16]}"


# capsulectl's refusals of a shelf that does not fit one case set (evidencebook
# report/go/internal/book/caseset.go): the case bundles together exceed what a reader verifies
# (tooManyCases), or one case's bundle exceeds what one case_bundle record holds, though headers only.
# capsulectl's refusal of a period in which no case book's first source row falls: nothing to read there, and
# judge/run_case_set.py's own read reports it (with the calendar record), as it did before --check-shelf.
NO_CASE_IN_PERIOD = "no case book's first source row is on"
SHELF_TOO_LARGE = ("too many cases:", "and one case_bundle record holds at most")


def shelf_too_large(error):
    return any(text in str(error) for text in SHELF_TOO_LARGE)
SHELF_OVER_LIMIT = ("the daily skill reads the whole case shelf as one case set, headers only, so it cannot run on "
                    "this profile until the shelf is changed to fit capsulectl's limits (a re-run of the same command "
                    "is refused the same way)")


def _bundle_root(path):
    """The root record id a Close bundle file states, or None when there is no such readable file."""
    try:
        return json.loads(path.read_text()).get("root")
    except (OSError, ValueError, AttributeError):
        return None


def window_records(closed):
    """(records in the Close's window, how many of them are backfilled), from `book close`'s own output, which
    reads the sealed Close on a repeat too: the statement's `counts_by_kind` is what its window holds, and
    `placed_records` how many of those records were committed at a stated past time (a backfill's self-attested
    day, never the time anything was observed; evidencebook#1325)."""
    try:
        return sum(closed["close"]["counts_by_kind"].values()), closed.get("placed_records", 0)
    except (KeyError, TypeError, AttributeError) as e:
        raise EvidenceUnavailable(f"`book close` does not state Close {closed.get('record_id')}'s window "
                                  f"(close.counts_by_kind, placed_records): {e!r}") from e


def close_case(ctl, profile, book_case, day, counterparty, folder):
    """`book close --case` for one case book and day. The Close is written as a capsule (close.json) on
    every call, which capsulectl leaves alone when it already holds those bytes; its bundle (bundle.json)
    only while that file is missing, since each bundle commits a disclosure record and a checkpoint. So a
    run stopped between the two files writes the missing one on the next run, and a repeat writes nothing.
    A bundle.json whose root is not this Close's record is replaced, never handed over as its bundle."""
    folder.mkdir(parents=True, exist_ok=True)
    capsule_out, bundle_out = folder / "close.json", folder / "bundle.json"
    args = ["book", "close", "--profile", profile, "--case", book_case, "--period", "day", "--date", str(day),
            "--counterparty", counterparty, "--capsule-out", str(capsule_out)]
    closed = run(ctl, *args, *([] if bundle_out.is_file() else ["--bundle-out", str(bundle_out)]))
    if _bundle_root(bundle_out) != closed["record_id"]:
        # A bundle.json left by something else (not this Close's: its root is another record) is replaced by
        # this Close's own, which `book close` writes on a repeat too.
        if bundle_out.is_file():
            bundle_out.unlink()
        run(ctl, *args, "--bundle-out", str(bundle_out))
        if _bundle_root(bundle_out) != closed["record_id"]:
            raise EvidenceUnavailable(f"case {book_case}: the bundle capsulectl wrote for Close {closed['record_id']} "
                                      "does not have it as its root")
    # capsulectl prints the window (from_seq..to_seq of the book; from > to holds no record) only on the
    # call that seals the Close, so it is kept beside the Close's files for a repeat to report.
    window_file = folder / "window.json"
    if closed.get("reconciliation"):
        window = [closed["reconciliation"]["from_seq"], closed["reconciliation"]["to_seq"]]
        window_file.write_text(json.dumps({"record_id": closed["record_id"], "window": window}))
    else:
        kept = json.loads(window_file.read_text()) if window_file.exists() else {}
        window = kept.get("window") if kept.get("record_id") == closed["record_id"] else None
    records, backfilled = window_records(closed)
    return {"case": book_case, "record_id": closed["record_id"], "already_closed": closed["already_closed"],
            "unilateral": not closed.get("peer_bundle"), "window": window,
            "window_records": records, "window_backfilled": backfilled,
            "capsule": str(capsule_out), "bundle": str(bundle_out)}


def main(argv):
    if "--check-shelf" in argv:
        return check_shelf(argv)
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--profile", required=True, help="a book profile whose case shelf holds the case books")
    ap.add_argument("--spec", required=True, type=pathlib.Path)
    ap.add_argument("--judge-cmd", required=True)
    ap.add_argument("--judge-model-id", required=True, help="the pinned judge's model id, as the judge command reports it")
    ap.add_argument("--date", required=True, help="the day to judge and close, YYYY-MM-DD (UTC), a day that has ended")
    ap.add_argument("--through", default=None, metavar="YYYY-MM-DD",
                    help="judge and close every day from --date through this one, in this process: the operator, the pin "
                         "input and the judge pin are resolved once, each day reads the shelf afresh and writes and prints "
                         "what a run of that day alone does; the first day that fails stops the run with its exit code")
    ap.add_argument("--out", required=True, type=pathlib.Path)
    ap.add_argument("--capsulectl", default="capsulectl")
    ap.add_argument("--judge-timeout", type=int, default=DEFAULT_JUDGE_TIMEOUT,
                    help="seconds one judge-cmd call may take before the run stops with evidence unavailable")
    args = ap.parse_args(argv)
    first = datetime.date.fromisoformat(args.date)
    last = datetime.date.fromisoformat(args.through) if args.through else first
    if last < first:
        ap.error(f"--through {last} is before --date {first}")
    resolved = {}  # the spec, the operator and the judge pin, which no day changes, resolved by the first day's run
    for offset in range((last - first).days + 1):
        day = first + datetime.timedelta(days=offset)
        code = run_day(args, day, resolved)
        if code:
            print(f"run_daily.py: the run for {day} failed (its log above); the later days of the range were not run",
                  file=sys.stderr)
            return code
    return 0


def run_day(args, day, resolved):
    """One day's run (judge, close, seal), as `run_daily.py --date <day>` ran it alone; `resolved` carries the spec, the operator,
    the pin input and the pin from an earlier day of the same process."""
    # run_case_set imports this module's judging functions, so it is imported here, not at the top.
    from run_case_set import current_reports, judge_case

    root = REPO_ROOT
    if "spec" not in resolved:  # read once, with the pin built from it: a pack recompiled between two days is not judged under the first day's pin
        resolved["spec"] = json.loads(args.spec.read_text())
    spec = resolved["spec"]
    switches = spec.get("switches") or {}
    out = args.out / f"day-{day}"
    work = out / "work"
    ctl, profile = args.capsulectl, args.profile
    log = {"skill": "daily-judge-and-close", "day": str(day), "profile": profile}
    if not ended(day):
        # Refused before anything is read, judged or sealed: the day's Closes could not be sealed.
        log["evidence_unavailable"] = f"the day {day} has not ended yet (UTC): book close refuses it; nothing was judged"
        print(json.dumps(log, indent=2))
        return 2
    work.mkdir(parents=True, exist_ok=True)

    try:
        if "pin" not in resolved:
            resolved["operator"] = run(ctl, "profile", "show", profile)["Operator"]
            judge_reference_files(spec, root)
            # 1. Resolve the pinned judge before judging anything (once for the process: no day changes it).
            described = describe_judge(args.judge_cmd, args.judge_timeout)
            resolved["template"] = template_of(described)
            resolved["pin_input"] = build_pin_input(spec, root, args.judge_model_id, described)
            resolved["pin"] = judge_pin_digest(ctl, resolved["pin_input"], work)
        operator, pin_input, pin = resolved["operator"], resolved["pin_input"], resolved["pin"]
        log["judge_pin_digest"] = pin

        with shelf_lock(profile):
            # 2. The whole shelf, read once (`book case set seal --cases all`, headers only) before any judging:
            #    the day's Closes need every book's commit days, and a shelf over the bundle size limit stops
            #    the run here, before a judge is paid. The day's cases are the books whose first source row is
            #    on the day (evidencebook's rule, the one `--from/--to` selects by).
            try:
                _, shelf = read_day_shelf(ctl, profile, day)
            except EvidenceUnavailable as e:
                if shelf_too_large(e):
                    raise EvidenceUnavailable(f"{e}. {SHELF_OVER_LIMIT}; nothing was judged or closed") from e
                raise
            cases = [c for c in shelf if c.source_day == str(day)]
            log["cases"] = sum(1 for c in cases if c.conv_id)
            # A book of the day with no conversation Capsule yet (still being imported), or one that cannot be
            # read, is not judged; it is named here, and still closed below.
            log["cases_not_judged"] = [{"case": c.book_case, "reason": c.error} for c in cases if not c.conv_id]

            # 3-4. Authenticate each conversation, judge or recompute every clause no current report covers,
            #      and seal each report into the case's own book. A clause already judged under this pin, pack
            #      and conversation is not judged again, whichever script judged it.
            reports, verdicts, new = [], {}, 0
            for case in (c for c in cases if c.conv_id):
                verify(ctl, profile, case.conv_id, work)
                try:
                    case_id = case_id_of(case.conv["case"])
                except ValueError as e:
                    raise EvidenceUnavailable(f"case record {case.conv_id}: {e}") from e
                sealed = judge_case(ctl, profile, case.book_case, case.conv_id, case.conv, case.bodies, spec,
                                    switches, pin, pin_input, args.judge_cmd, args.judge_model_id, str(day),
                                    operator, work, root, args.judge_timeout,
                                    developer="evidencebook-skills/daily-judge-and-close",
                                    template=resolved["template"])
                new += len(sealed)
                have = current_reports(case.bodies + sealed, spec["contract"], pin, spec.get("pack_source_digest"),
                                       case_id, case.conv_id)
                for clause in spec["clauses"]:
                    if clause["id"] in have:
                        verdict, capsule_id = have[clause["id"]]
                        reports.append(capsule_id)
                        verdicts[verdict] = verdicts.get(verdict, 0) + 1
            log["reports"] = reports
            log["reports_new"] = new
            log["verdicts"] = verdicts

            # 5. The day's Closes, one per case book, each covering what that book committed on the day
            #    (this run's reports are committed today, so they are in today's Close, sealed by the run for
            #    today). Unilateral: no peer bundle is held.
            log["closes"] = [close_case(ctl, profile, book_case, day, spec["counterparty"],
                                        close_dir(out / "closes", book_case))
                             for book_case in closes_due(shelf, day)]
            # How much of what the day's Closes cover is a backfill's stated day, not records committed on it: a
            # window read as live traffic when it is imported is a wrong reading (evidencebook#1325).
            log["window_records"] = sum(c["window_records"] for c in log["closes"])
            log["window_backfilled"] = sum(c["window_backfilled"] for c in log["closes"])
            # The same seal once more (the seal alone; nothing is read back): the books changed, so a re-run's
            # read finds every case bundle and the case_set current and writes nothing.
            # A day that judged nothing and closed nothing left the books as the read above sealed them, so that seal
            # is the one the closing seal would repeat: it is not made again.
            if shelf and (new or log["closes"]):
                try:
                    seal_set(ctl, profile, "all", "none", None)
                except EvidenceUnavailable as e:
                    if not shelf_too_large(e):
                        raise
                    # This run's reports and Closes are sealed; only the closing seal did not fit. The run is
                    # done, and says the next one will be refused.
                    log["shelf_over_limit"] = f"{e}. This run's reports and Closes are sealed. {SHELF_OVER_LIMIT}"
    except (KeyError, TypeError) as e:
        log["evidence_unavailable"] = f"malformed case, report or spec: missing or mistyped {e}"
        print(json.dumps(log, indent=2))
        return 2
    except (EvidenceUnavailable, RollupError) as e:
        log["evidence_unavailable"] = str(e)
        print(json.dumps(log, indent=2))
        return 2
    (out / "run.json").write_text(json.dumps(log, indent=2))
    print(json.dumps(log, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
