#!/usr/bin/env python3
"""Where the all-required rollup (judge/rollup.py) meets the book: read every
clause-report/v1 capsule judge/run_daily.py sealed for this --spec's clauses,
group by case, and for every case with every clause, compute the per-check and
all-required verdicts plus a Result v0 document (judge/result_v0.py) -- the input
`capsulectl book result build` takes.

Pack-driven: the check groupings, the full criteria set, each clause's EFFECTIVE
tier (its tier_switch applied) and the never_out_of_scope set all come from
--spec's own clauses[] and switches, never from code here.

Pin-scoped whenever a judge model id is available (--judge-model-id, or
spec["judge"]["model_id"]): a judged report counts only under the CURRENT judge pin
(judge/judge_pin.py, recomputed here exactly as run_daily.py builds it, which
needs --judge-cmd to report its instruction template), and a recomputed report
only under the current pack_source_digest. A clause reworded but kept at the same
id is therefore never combined with an older judgment of it. A contract with a
judged clause and no judge model id is refused (exit 2), never rolled up
unscoped; only a contract whose clauses are all recomputed runs without a pin.
Every report of this contract that scoping leaves out is counted in the
summary's "reports_excluded", by reason; each one that no current report of
the same case and clause replaces (what a pack bump leaves behind) is listed
in "reports_skipped", and "rerun" gives, per day, the judge/run_daily.py
command that reseals that day under the current pack.

Conflicts are refused, not resolved by order: two reports under one pin for the
same case and clause with different verdicts (a re-judgment that disagrees) put
the case under "cases_conflicting" and keep it out of every rollup. Nothing is
dropped silently: every case left out of a day document is listed with its reason
in that day's "cases_skipped".

This script SEALS NOTHING: it is a read of the book plus a pure computation,
written to --out as plain files.

    python3 judge/rollup_day.py --profile tau2 --spec packs/tau2-airline-policy/compiled/compiled.json \\
        --capsulectl CTL --judge-cmd "python3 judge/judges/jev_judge.py" \\
        --judge-model-id MODEL_ID --generated-at 2026-09-23T23:59:59Z --out RUN_DIR/rollup

--judge-model-id is required here: packs/tau2-airline-policy/compiled/compiled.json compiles no
judge.model_id, and a contract with judged clauses and no model id is refused.

Each claim's tier is what that session's own report records (its
epistemic_type), so a judged criterion whose recompute pre-check decided a
session reads `recomputed` for that session and `judged` for the rest.

Writes one JSON file per fully-judged case (rollup + the Result v0 document), one
Result v0 per day, and a summary.json whose per-day headline is re-derived from
each day document and the contract's informational clauses (judge/result_v0.py:headline_from_result).
"""
import pathlib as _pl, sys as _sys
_sibling_dirs = ('../compiler',)  # code folders this module imports from; one flat import namespace
for _rel in _sibling_dirs:
    _p = str((_pl.Path(__file__).resolve().parent / _rel).resolve())
    if _p not in _sys.path:
        _sys.path.append(_p)

import argparse
import datetime
import json
import os
import pathlib
import re
import shlex
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
# The repo this script lives in. A spec's own depth no longer says where the root is: it sits at
# packs/<pack>/compiled/compiled.json, not examples/<name>/compiled.json (#709).
REPO_ROOT = pathlib.Path(__file__).resolve().parents[1]
from capsulectl_calls import (EvidenceUnavailable, case_books, list_capsules, payload,  # noqa: E402
                              provenance_mode_of, run)
from case_shelf import judge_pin_digest, read_shelf  # noqa: E402
from judge_pin import DEFAULT_JUDGE_TIMEOUT, describe_judge, pin_input  # noqa: E402
from result_v0 import (CASE_SEPARATOR, EVIDENCE_STATES, build_result_v0, build_result_v0_for_day, contract_dates,  # noqa: E402
                       headline_from_result, report_title, resolve_contract_ref)
from rollup import (RollupError, all_criteria_from_clauses, all_required_met,  # noqa: E402
                    checks_from_clauses, check_verdicts, informational_from_clauses,
                    never_out_of_scope_from_clauses)
import calibration_claims  # noqa: E402
import pack_approval  # noqa: E402
import day_record  # noqa: E402
import subject_history  # noqa: E402
from calibration_summary import URN as CALIBRATION_URN  # noqa: E402
from clause_report import is_clause_report  # noqa: E402
from run_daily import effective_tier  # noqa: E402
from evidence_contract import grants_out_of_scope  # noqa: E402


def safe_filename(case_id):
    """Same convention as the file-name rule of examples/quickstart/tau2_reader.py's seal requests: case_id is
    built from fixed literals and dataset fields, plus the agent model when a
    case was sealed with tau2_reader.py rows --case-model (capsulectl_calls.check_agent_model
    restricts it to [A-Za-z0-9._-]+). A report body is still book-sourced data,
    not a trusted literal -- never interpolate it into a filesystem path
    unescaped."""
    return re.sub(r"[^A-Za-z0-9._-]", "_", case_id)


def _in_scope(body, contract, expected_pin, expected_pack):
    """A report counts when it is an clause-report/v1 for this contract and,
    when scoping is on, under the current pin (a judged report) or the current
    pack source (a recomputed report, which carries no judge pin)."""
    if not is_clause_report(body):
        return False
    if body.get("contract") != contract:
        return False
    if "judge_pin_digest" in body:
        return expected_pin is None or body["judge_pin_digest"] == expected_pin
    if expected_pin is not None and body.get("epistemic_type") == "semantic_judgment":
        return False  # a judgment sealed under no pin is never scoped in by its pack digest
    return expected_pack is None or body.get("pack_source_digest") == expected_pack


_HEX64 = re.compile(r"[0-9a-f]{64}")


def _is_digest(value):
    return isinstance(value, str) and _HEX64.fullmatch(value) is not None


def count_excluded(capsule_bodies, contract, expected_pin, expected_pack):
    """How many of this contract's clause-report/v1 records scoping left
    out, by reason: a judged report under another judge pin, a recomputed
    report under another pack source. Reported in the summary so a rollup that
    finds nothing current says what it set aside, never a bare zero."""
    counts = {"judge_pin_mismatch": 0, "pack_source_mismatch": 0}
    for _capsule_id, body in capsule_bodies:
        if not is_clause_report(body):
            continue
        if body.get("contract") != contract or _in_scope(body, contract, expected_pin, expected_pack):
            continue
        counts["judge_pin_mismatch" if "judge_pin_digest" in body else "pack_source_mismatch"] += 1
    return counts


_DAY_PERIOD = re.compile(r"day:(\d{4}-\d{2}-\d{2})")
REASON_RETIRED = "clause_not_in_current_pack"


def _rerun_day(period):
    """The YYYY-MM-DD a `day:` period names, or None: not a string, not a day period, or not a
    calendar date (run_daily.py refuses one)."""
    m = _DAY_PERIOD.fullmatch(period) if isinstance(period, str) else None
    if m is None:
        return None
    try:
        return datetime.date.fromisoformat(m.group(1)).isoformat()
    except ValueError:
        return None


def skipped_reports(capsule_bodies, contract, expected_pin, expected_pack, clause_ids=None):
    """The reports of this contract that scoping left out (count_excluded) and that nothing current
    replaces: no in-scope report of the same period, case and clause. Each as {capsule_id,
    case_id, clause_id, period, reason}, sorted. They are what a pack bump leaves behind (a report
    sealed under the older pack's digest or judge pin), listed so none is dropped silently (#798).
    A report whose clause the current pack no longer has (`clause_ids`) is listed with reason
    clause_not_in_current_pack: no rerun replaces it."""
    def slot(body):  # a JSON key, so a malformed (unhashable) period is listed, never a crash
        return json.dumps([body.get("period"), body.get("case_id"), body.get("clause_id")], sort_keys=True)
    current = {slot(b) for _, b in capsule_bodies if _in_scope(b, contract, expected_pin, expected_pack)}
    out = []
    for capsule_id, body in capsule_bodies:
        if not is_clause_report(body) or body.get("contract") != contract:
            continue
        if _in_scope(body, contract, expected_pin, expected_pack):
            continue
        if slot(body) in current:
            continue
        if clause_ids is not None and body.get("clause_id") not in clause_ids:
            reason = REASON_RETIRED
        else:
            reason = "judge_pin_mismatch" if "judge_pin_digest" in body else "pack_source_mismatch"
        out.append({"capsule_id": capsule_id, "case_id": body.get("case_id"), "clause_id": body.get("clause_id"),
                    "period": body.get("period"), "reason": reason})
    return sorted(out, key=lambda r: (str(r["period"]), str(r["case_id"]), str(r["clause_id"]), r["capsule_id"]))


def rerun_commands(skipped, run_daily_args, env=None):
    """[{period, command}] per day a skipped report that a rerun can replace was sealed for: the
    judge/run_daily.py command (shell-quoted) that seals that day again under the current pack.
    `run_daily_args` is the argument list every command shares (profile, spec, capsulectl, judge,
    out); each adds its --date. `env` (name -> value) is set in front of the command, so a judge
    backend the rollup ran under (JEV_JUDGE_BACKEND, set by report.sh) is the rerun's too. A period
    that is not a calendar `day:YYYY-MM-DD` gets no command, saying so; a report whose clause the
    current pack no longer has needs none."""
    out, seen = [], set()
    prefix = ["env", *(f"{k}={v}" for k, v in sorted((env or {}).items()))] if env else []
    for report in skipped:
        if report["reason"] == REASON_RETIRED:
            continue
        period = report["period"]
        key = json.dumps(period, sort_keys=True)
        if key in seen:
            continue
        seen.add(key)
        day = _rerun_day(period)
        if day is None:
            out.append({"period": period, "command": None, "reason": "not a calendar day:YYYY-MM-DD period"})
            continue
        out.append({"period": period,
                    "command": shlex.join([*prefix, "python3", str(REPO_ROOT / "judge" / "run_daily.py"),
                                           *run_daily_args, "--date", day])})
    return out


def _group(capsule_bodies, contract, expected_pin, expected_pack, conflicts, key):
    """key(body) -> grouping key tuple prefix; returns nested dicts of
    {clause_id: (verdict, capsule_id, source_capsule_id)}. `source_capsule_id` is
    the report's own citation of the case record it judged (run_daily.py's
    build_report always sets it); absent on a malformed or pre-citation report,
    never fabricated here. Two in-scope reports for one slot with the
    same verdict keep the lexicographically first capsule id (deterministic); with
    different verdicts the slot is a conflict: recorded in `conflicts`
    (case_id -> {clause_id: sorted verdicts}) when given, else RollupError."""
    slots = {}
    for capsule_id, body in capsule_bodies:
        if not _in_scope(body, contract, expected_pin, expected_pack):
            continue
        try:
            slot = key(body) + (body["case_id"], body["clause_id"])
            verdict = body["verdict"]
        except (KeyError, TypeError) as e:
            raise RollupError(f"report {capsule_id} is malformed: missing or mistyped {e}")
        source_capsule_id = body.get("source_capsule_id")
        if source_capsule_id is not None and not _is_digest(source_capsule_id):
            raise RollupError(f"report {capsule_id} is malformed: source_capsule_id must be a 64-hex capsule id, "
                              f"got {source_capsule_id!r}")
        slots.setdefault(slot, []).append((verdict, capsule_id, source_capsule_id))
    grouped = {}
    for slot, entries in slots.items():
        verdicts = sorted({v for v, _, _ in entries})
        *prefix, case_id, clause_id = slot
        if len(verdicts) > 1:
            if conflicts is None:
                raise RollupError(f"case {case_id!r} clause {clause_id!r} was judged {verdicts!r} under one pin")
            conflicts.setdefault(case_id, {})[clause_id] = verdicts
            continue
        node = grouped
        for part in prefix:
            node = node.setdefault(part, {})
        node.setdefault(case_id, {})[clause_id] = min(entries, key=lambda e: e[1])
    conflicted = set(conflicts or ())
    if conflicted:
        def prune(node, depth):
            if depth == 0:
                for case_id in conflicted:
                    node.pop(case_id, None)
                return
            for child in node.values():
                prune(child, depth - 1)
        prune(grouped, len(key({})))
    return grouped


def _no_key(body):
    return ()


def _period_key(body):
    return (body.get("period"),)


def group_reports(capsule_bodies, contract, expected_pin=None, expected_pack=None, conflicts=None):
    """Pure: case_id -> {clause_id: (verdict, capsule_id, source_capsule_id)}, over clause-report/v1
    bodies FOR THIS CONTRACT ONLY -- `capsule_bodies` is an iterable of
    (capsule_id, body) pairs, already read from the book by collect_reports().

    Scoped by the report's own `contract` field: a book can carry more than one
    compiled contract's reports against the same case_id, and merging their clause
    ids into one rollup would mix two contracts' verdicts under one case.

    `expected_pin`, when given, excludes any judged report whose
    `judge_pin_digest` doesn't match it, and `expected_pack` any recomputed report
    whose `pack_source_digest` doesn't: a pack recompiled with a criterion's
    wording changed but its id kept would otherwise let an older judgment share
    the current one's slot. A disagreeing re-judgment under one pin is a conflict
    (see _group), never last-writer-wins."""
    return _group(capsule_bodies, contract, expected_pin, expected_pack, conflicts, _no_key)


def collect_reports(capsulectl, profile, contract, expected_pin=None, expected_pack=None, conflicts=None):
    """case_id -> {clause_id: (verdict, capsule_id, source_capsule_id)}, over every clause-report/v1
    capsule the profile carries for this contract -- not scoped to one day: a
    case's clauses may have been judged and sealed across more than one run. A profile
    with case books holds them there, one book per case (judge/run_daily.py judges into
    them): they are read with judge/run_case_set.py's shelf reader (#833); any other
    profile's are in its own book. Also returns every (capsule_id, body) read, and those the
    profile sealed itself (`own_capsule`) in its own book, in log order: where the weekly skill
    seals its ratings and calibration summaries (judge/run_weekly.py own_records)."""
    entries = list_capsules(capsulectl, profile)
    book = [(e["capsule_id"], payload(capsulectl, profile, e["capsule_id"])) for e in entries]
    own = [pair for e, pair in zip(entries, book) if e.get("record_type") == "own_capsule"]
    if case_books(capsulectl, profile):
        _, shelf = read_shelf(capsulectl, profile, "all", "none", None, strict=False)
        bodies = [pair for case in shelf for pair in case.bodies] + book
    else:
        bodies = book
    return group_reports(bodies, contract, expected_pin, expected_pack, conflicts), bodies, own


def resolve_pin(capsulectl, spec, judge_model_id, judge_cmd, root, work, timeout=DEFAULT_JUDGE_TIMEOUT):
    """(judge_pin_digest, pin input) for the current compiled spec, built exactly as
    judge/run_daily.py builds them (judge/judge_pin.py) -- or (None, None) when no
    model id is available. None is only usable for a contract with no judged clause
    (require_pin_for_judged_clauses refuses it otherwise). Needs the judge command,
    which reports the instruction template it sends (and, for a harness such as Goose,
    its version, provider and model). The pin input is what each judged claim of the
    day Result states as its `x-judge-pin.pin`, as judge/run_case_set.py's do."""
    if not judge_model_id:
        return None, None
    judge = spec.get("judge")
    if not isinstance(judge, dict) or not judge.get("prompt") or not judge.get("axes"):
        raise EvidenceUnavailable("a judge model id was given, but the contract has no judge prompt and axes "
                                  "to pin it against")
    if not judge_cmd:
        raise EvidenceUnavailable("--judge-cmd is required to recompute the judge pin "
                                  "(the pin covers the instruction template the judge reports)")
    built = pin_input(spec, root, judge_model_id, describe_judge(judge_cmd, timeout))
    return judge_pin_digest(capsulectl, built, work), built


def resolve_expected_pin(capsulectl, spec, judge_model_id, judge_cmd, root, work, timeout=DEFAULT_JUDGE_TIMEOUT):
    """The current compiled spec's judge_pin_digest (resolve_pin()), or None."""
    return resolve_pin(capsulectl, spec, judge_model_id, judge_cmd, root, work, timeout)[0]


def group_reports_by_day(capsule_bodies, contract, expected_pin=None, expected_pack=None, conflicts=None):
    """period ('day:YYYY-MM-DD', run_daily.py's own value) -> case_id ->
    {clause_id: (verdict, capsule_id, source_capsule_id)}, same contract, pin and conflict rules as
    group_reports(). The report records are the only source for which cases share
    a day: each carries the `period` it was sealed under."""
    return _group(capsule_bodies, contract, expected_pin, expected_pack, conflicts, _period_key)


def clause_tiers(spec):
    """clause_id -> EFFECTIVE tier, from the compiled contract: a clause's
    tier_switch applies when its flag is on (run_daily.effective_tier, the same
    function that decided whether the clause was judged or recomputed), so a claim
    never says "judged" for a clause whose report was recomputed."""
    switches = spec.get("switches") or {}
    return {clause["id"]: effective_tier(clause, switches) for clause in spec["clauses"]}


# A sealed report's own epistemic_type (judge/run_daily.py:build_report) ->
# the Result v0 claim tier it supports.
_DETERMINATION_TIERS = {"semantic_judgment": "judged", "recomputed_determination": "recomputed"}


def report_determinations(capsule_bodies):
    """capsule_id -> the tier its clause-report/v1 actually records
    ("judged" for a semantic_judgment, "recomputed" for a
    recomputed_determination), for every report that names one. A judged
    clause whose recompute pre-check decided a session is sealed as a
    recomputed_determination for that session only (run_daily.py's
    precheck_answer()), so one criterion can be recomputed in some sessions
    and judged in others: the claim's tier must come from the report, not
    from the clause's static tier."""
    return {capsule_id: body["epistemic_type"] for capsule_id, body in capsule_bodies
            if is_clause_report(body)
            and body.get("epistemic_type") is not None}


def report_pins(capsule_bodies, expected_pin):
    """The capsule ids of the clause reports sealed under `expected_pin` (day_document()'s
    pinned_reports), or None when there is no pin."""
    if expected_pin is None:
        return None
    return {capsule_id for capsule_id, body in capsule_bodies
            if is_clause_report(body) and body.get("judge_pin_digest") == expected_pin}


def report_gate_records(capsule_bodies, gated_clauses):
    """capsule_id -> the `gate` member a clause report sealed (judge/run_daily.py build_report):
    which of the declared-precondition gate's out_of_scope branches decided it (#798). Only a
    report the gate itself decided counts: verdict out_of_scope, a recomputed determination whose
    checker is recompute.applies_gate, on a clause the current spec gates (`gated_clauses`: the
    clause ids with `applies_if`); any other `gate` member is ignored, never shown on a claim."""
    return {capsule_id: body["gate"] for capsule_id, body in capsule_bodies
            if is_clause_report(body) and isinstance(body.get("gate"), dict)
            and isinstance(body.get("clause_id"), str) and body["clause_id"] in gated_clauses
            and body.get("verdict") == "out_of_scope" and body.get("epistemic_type") == "recomputed_determination"
            and body.get("checker_ref") == "recompute.applies_gate"}


def report_evidence_states(capsule_bodies):
    """capsule_id -> the `evidence_state` a not_evaluable clause report sealed (INSUFFICIENT, GAP or UNKNOWN,
    Evidence Result v0 section 1). A report sealed with a judge pin before the member existed was a judge handed the
    case record that could not decide: INSUFFICIENT (Sherlock2, 2026-12-15). Any other report with none is absent:
    its claim reads UNKNOWN (result_v0.claim_for). Never inferred from whether the report cites a record."""
    out = {}
    for capsule_id, body in capsule_bodies:
        if not is_clause_report(body) or body.get("verdict") != "not_evaluable":
            continue
        state = body.get("evidence_state")
        if isinstance(state, str) and state in EVIDENCE_STATES:
            out[capsule_id] = state
        elif state is None and body.get("judge_pin_digest"):
            out[capsule_id] = "INSUFFICIENT"
    return out


def gate_extras(clause_verdicts, gate_records, evidence_states=None):
    """criterion_id -> {"x-gate": the gate record, "evidence_state": the state} for one case's clauses:
    `x-gate` for a clause whose report a gate decided (the claim states which branch applied, and whether the
    declaration is the pack's sample, beside citing that report), `evidence_state` for a not_evaluable one
    whose report states it."""
    out = {}
    for cid, entry in clause_verdicts.items():
        extra = {}
        if entry[1] in (gate_records or {}):
            extra["x-gate"] = dict(gate_records[entry[1]])
        if entry[1] in (evidence_states or {}):
            extra["evidence_state"] = evidence_states[entry[1]]
        if extra:
            out[cid] = extra
    return out


def case_tiers(clause_verdicts, tiers, determinations=None):
    """criterion_id -> tier for ONE case: each criterion's own report's
    determination (report_determinations()) when it records one, else the
    clause's effective tier (clause_tiers()). A report recording an
    epistemic_type this rollup does not know is refused (RollupError), never
    guessed."""
    out = dict(tiers)
    for cid, entry in clause_verdicts.items():
        capsule_id = entry[1]
        kind = (determinations or {}).get(capsule_id)
        if kind is None:
            continue
        if kind not in _DETERMINATION_TIERS:
            raise RollupError(f"report {capsule_id} for {cid!r} records an unknown epistemic_type {kind!r}")
        out[cid] = _DETERMINATION_TIERS[kind]
    return out


def partition_stale(clause_verdicts, all_criteria):
    """Split a case's {clause_id: (verdict, capsule_id, source_capsule_id)} into (current, stale).
    `stale` is every clause id the current contract no longer defines --
    necessarily left over from an earlier compiled version of this same
    contract id (a pack recompiled with a criterion removed or renamed,
    compiler/pack_compile.py's `contract` id stays stable across a
    pack_version/rubric_version bump by design). Dropped from the rollup here,
    never silently merged into it, and never a reason to refuse the case
    forever either -- the caller records what was dropped rather than hiding
    it or raising "unrecognized criteria" on every future run."""
    stale = sorted(c for c in clause_verdicts if c not in all_criteria)
    current = {c: v for c, v in clause_verdicts.items() if c in all_criteria}
    return current, stale


def rollup_case(case_id, clause_verdicts, generated_at, checks, all_criteria, contract_ref, tiers,
                allow_out_of_scope=False, never_out_of_scope=frozenset(), determinations=None,
                informational=frozenset(), out_of_scope_allowed=frozenset(), gate_records=None,
                evidence_states=None):
    tiers = case_tiers(clause_verdicts, tiers, determinations)
    verdicts = {cid: v for cid, (v, _, _) in clause_verdicts.items()}
    digests = {cid: cap_id for cid, (_, cap_id, _) in clause_verdicts.items()}
    source_capsule_ids = {cid: src for cid, (_, _, src) in clause_verdicts.items() if src}
    check_results = check_verdicts(verdicts, checks, allow_out_of_scope)
    resolved = all_required_met(verdicts, all_criteria, allow_out_of_scope, never_out_of_scope, informational)
    result_v0, resolved_again = build_result_v0(case_id, verdicts, digests, generated_at, all_criteria, contract_ref,
                                                 tiers, allow_out_of_scope, never_out_of_scope,
                                                 source_capsule_ids=source_capsule_ids, informational=informational,
                                                 out_of_scope_allowed=out_of_scope_allowed,
                                                 claim_extras=gate_extras(clause_verdicts, gate_records, evidence_states))
    assert resolved == resolved_again  # same rollup, computed twice on purpose: must agree
    return {
        "case_id": case_id,
        "criterion_verdicts": verdicts,
        "check_verdicts": check_results,
        "resolved": resolved,
        "result_v0": result_v0,
    }


REASON_CONFLICTING = "conflicting verdicts under one pin"


def day_document(period, day_cases, generated_at, all_criteria, contract_ref, tiers,
                 allow_out_of_scope=False, never_out_of_scope=frozenset(), determinations=None,
                 conflicting=None, informational=frozenset(), case_provenance=None,
                 out_of_scope_allowed=frozenset(), gate_records=None, judge_pin=None, pinned_reports=None,
                 evidence_states=None):
    """Pure: one day's Result v0 over every case that can be rolled up, plus the
    list of cases left out and why -- nothing is dropped silently. Returns
    (document or None, skipped). `determinations` (report_determinations())
    sets each case's claim tiers from its own reports (case_tiers()).
    `conflicting` (case_id -> {clause_id: sorted verdicts}) names the cases this
    day carried reports for that were kept out of every rollup for a conflict
    (see _group); each is listed in `skipped` too, with the conflicting clauses.
    `case_provenance` (case_id -> (mode, case record id), case_provenance_of()) gives the document a
    coverage_report when every case in it states its provenance. `out_of_scope_allowed`: the
    clauses whose contract grants out_of_scope (granted_out_of_scope()), whose out_of_scope
    verdicts are claims (judge/result_v0.py). `gate_records` (report_gate_records()) gives a
    claim whose report a gate decided its `x-gate` member (gate_extras()). `judge_pin`, the
    (digest, pin input) pair resolve_pin() recomputed, is stated on every judged claim as its
    `x-judge-pin` (pin_digest and pin); a gated or recomputed claim states none. `pinned_reports`
    (report_pins()) are the reports sealed under that pin: a case with a judged claim citing any
    other report (one scoped in by pack digest alone) is skipped, never stated under a pin its
    report did not carry."""
    pin_digest, pin = judge_pin if judge_pin else (None, None)
    case_rollups, skipped, source_capsule_ids, extras = [], [], {}, {}
    for case_id, clauses in sorted((conflicting or {}).items()):
        skipped.append({"case_id": case_id, "reason": REASON_CONFLICTING, "clauses": clauses})
    for case_id, clause_verdicts in sorted(day_cases.items()):
        current, stale = partition_stale(clause_verdicts, all_criteria)
        missing = [c for c in all_criteria if c not in current]
        if missing:
            skipped.append({"case_id": case_id, "reason": "incomplete on this day", "missing": missing})
            continue
        verdicts = {cid: v for cid, (v, _, _) in current.items()}
        digests = {cid: cap_id for cid, (_, cap_id, _) in current.items()}
        case_sources = {cid: src for cid, (_, _, src) in current.items() if src}
        case_extras = gate_extras(current, gate_records, evidence_states)
        try:
            this_case_tiers = case_tiers(current, tiers, determinations)
            if pin_digest and pinned_reports is not None:
                unpinned = sorted(cid for cid, tier in this_case_tiers.items()
                                  if tier == "judged" and cid in digests and digests[cid] not in pinned_reports)
                if unpinned:
                    raise RollupError(f"judged claims {unpinned} cite reports sealed under no judge pin; "
                                      "the current pin is not theirs to state")
            build_result_v0_for_day(period, [(case_id, verdicts, digests, this_case_tiers)], generated_at,
                                    all_criteria, contract_ref, allow_out_of_scope, never_out_of_scope,
                                    source_capsule_ids={case_id: case_sources}, informational=informational,
                                    out_of_scope_allowed=out_of_scope_allowed, claim_extras={case_id: case_extras},
                                    judge_pin_digest=pin_digest, judge_pin=pin)
        except RollupError as e:
            skipped.append({"case_id": case_id, "reason": str(e)})
            continue
        case_rollups.append((case_id, verdicts, digests, this_case_tiers))
        source_capsule_ids[case_id] = case_sources
        extras[case_id] = case_extras
    if not case_rollups:
        return None, skipped
    return build_result_v0_for_day(period, case_rollups, generated_at, all_criteria, contract_ref,
                                   allow_out_of_scope, never_out_of_scope,
                                   source_capsule_ids=source_capsule_ids, informational=informational,
                                   case_provenance=case_provenance, out_of_scope_allowed=out_of_scope_allowed,
                                   claim_extras=extras, judge_pin_digest=pin_digest, judge_pin=pin), skipped


def case_provenance_of(capsulectl, profile, by_case):
    """case_id -> (provenance mode, case record id) for every case whose reports cite exactly one case
    record that states a mode. A case that cites none, several or one stating no mode is left out, so the
    Result carries no coverage_report rather than a guess."""
    out = {}
    for case_id, clause_verdicts in by_case.items():
        sources = sorted({src for _, _, src in clause_verdicts.values() if src})
        mode = provenance_mode_of(capsulectl, profile, sources[0]) if len(sources) == 1 else None
        if mode:
            out[case_id] = (mode, sources[0])
    return out


def case_messages(capsulectl, profile, clause_verdicts):
    """The conversation (agent_interaction.messages) of a case, read from the case record
    its reports cite. RollupError when the reports cite none or the record carries no messages."""
    sources = sorted({src for _, _, src in clause_verdicts.values() if src})
    if not sources:
        raise RollupError("a case's reports cite no case record; its subject-history entry cannot be read")
    if len(sources) > 1:
        raise RollupError(f"a case's reports cite {len(sources)} different case records; which conversation it is is ambiguous")
    body = payload(capsulectl, profile, sources[0])
    messages = ((body or {}).get("agent_interaction") or {}).get("messages")
    if not isinstance(messages, list):
        raise RollupError(f"case record {sources[0]} carries no agent_interaction.messages")
    return messages


def resolve_judge_model_id(cli_judge_model_id, spec):
    """--judge-model-id, or spec["judge"]["model_id"] when present, else None.
    Never raises on a missing or non-mapping "judge" key ("judge": "jev",
    "judge": []): a hand-written contract gets None here, and
    require_pin_for_judged_clauses then decides whether the rollup may run."""
    judge = spec.get("judge")
    return cli_judge_model_id or (judge.get("model_id") if isinstance(judge, dict) else None)


def require_pin_for_judged_clauses(spec, expected_pin):
    """Fail closed: a contract with any judged clause rolls up only under a
    pin. Without one, _in_scope would accept a judged report under ANY
    judge_pin_digest, so an older rule's `met` under the same contract and
    clause id could be rolled up as satisfied for the current contract. A
    contract with no judged clause (every clause recomputed) has no pin to
    scope by and runs on pack_source_digest alone."""
    if expected_pin is not None:
        return
    judged = sorted(cid for cid, tier in clause_tiers(spec).items() if tier == "judged")
    if judged:
        raise EvidenceUnavailable(f"the contract has {len(judged)} judged clause(s) (e.g. {judged[0]!r}) but no judge "
                                  "model id to pin them to: pass --judge-model-id, or compile the contract with "
                                  "judge.model_id; refusing to roll up judged reports unscoped by pin")


def conflicting_cases_by_day(capsule_bodies, contract, expected_pin, expected_pack, conflicts):
    """period -> {case_id: conflicting clauses} for every in-scope report of a
    case in `conflicts`: the days a conflicting case was pruned from, whichever
    grouping (per case across days, or per day) found the conflict."""
    out = {}
    for _capsule_id, body in capsule_bodies:
        if not _in_scope(body, contract, expected_pin, expected_pack):
            continue
        case_id = body.get("case_id")
        if case_id in conflicts:
            out.setdefault(body.get("period"), {})[case_id] = conflicts[case_id]
    return out


def day_results(capsule_bodies, contract, expected_pin, expected_pack, conflicts, generated_at, all_criteria,
                contract_ref, tiers, allow_out_of_scope=False, never_out_of_scope=frozenset(),
                determinations=None, informational=frozenset(), case_provenance=None,
                out_of_scope_allowed=frozenset(), gate_records=None, judge_pin=None, pinned_reports=None,
                evidence_states=None):
    """Pure: [(period, day document or None, cases_skipped)] for every period
    the book carries an in-scope report for. `conflicts` is the record
    collect_reports() already filled (per case, across days); the per-day
    grouping adds to it. A conflicting case is pruned from every day document
    and listed in each affected day's cases_skipped."""
    by_day = group_reports_by_day(capsule_bodies, contract, expected_pin, expected_pack, conflicts)
    conflicted = conflicting_cases_by_day(capsule_bodies, contract, expected_pin, expected_pack, conflicts)
    out = []
    for period in sorted(set(by_day) | set(conflicted), key=lambda p: (p is None, p)):
        doc, skipped = day_document(period, by_day.get(period, {}), generated_at, all_criteria, contract_ref,
                                    tiers, allow_out_of_scope, never_out_of_scope, determinations,
                                    conflicted.get(period), informational, case_provenance, out_of_scope_allowed,
                                    gate_records, judge_pin, pinned_reports, evidence_states)
        out.append((period, doc, skipped))
    return out


def granted_out_of_scope(spec):
    """The clauses whose compiled contract requirement carries out_of_scope_allowed, under the
    contract version the compiled spec names (an older one keeps its older grant)."""
    ref = resolve_contract_ref(spec) if spec.get("contract_ref") or spec.get("contract") else None
    return frozenset(c["id"] for c in spec["clauses"]
                     if grants_out_of_scope(c, spec.get("switches"), ref, spec.get("evaluator")))


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--profile", required=True)
    ap.add_argument("--spec", required=True, type=pathlib.Path,
                     help="the compiled contract (e.g. packs/airline-support-outcomes/compiled/compiled.json) -- its "
                          "spec['contract'] id scopes which reports this rollup combines, and its "
                          "clauses[] define the check groupings and full criteria set")
    ap.add_argument("--capsulectl", default="capsulectl")
    ap.add_argument("--generated-at", required=True, help="RFC3339 timestamp for the Result v0 documents (never fabricated wall-clock; caller supplies it)")
    ap.add_argument("--out", required=True, type=pathlib.Path)
    ap.add_argument("--judge-cmd", default=None,
                    help="the judge command run_daily.py used; asked to describe its instruction template so "
                         "the judge pin can be recomputed (required whenever a judge model id is available)")
    ap.add_argument("--judge-timeout", type=int, default=DEFAULT_JUDGE_TIMEOUT)
    ap.add_argument("--judge-model-id", default=None,
                     help="the pinned judge's model id, as given to run_daily.py --judge-model-id. "
                          "Defaults to spec['judge']['model_id'] when present (every "
                          "compiler/pack_compile.py-compiled contract carries one). When neither is "
                          "available and the contract has a judged clause, the rollup refuses "
                          "(evidence_unavailable, exit 2); a contract with no judged clause runs "
                          "scoped by pack_source_digest alone. Judged reports "
                          "under any other pin are excluded and counted in the summary's reports_excluded.")
    ap.add_argument("--subject-tier", choices=subject_history.TIERS, default=None,
                    help="add the pack's subject-history member (judge/subject_history.py) to every day Result: "
                         "request labels, USD band, halves, a salted customer handle and follow_up_of per conversation; "
                         "'operator' salts the handle per pack, 'shared' per share (--subject-share-id). Off by default.")
    ap.add_argument("--subject-salt-file", type=pathlib.Path, default=None,
                    help="the producer-held handle salt (at least 16 bytes; read raw, never written out); "
                         "required with --subject-tier")
    ap.add_argument("--subject-share-id", default=None,
                    help="with --subject-tier shared, required: an id picked fresh for each share (one receiver, one "
                         "report) that the handles are salted under; never written out. Reusing it across shares "
                         "makes their handles match.")
    ap.add_argument("--subject-facts", type=pathlib.Path, default=None,
                    help="JSON {case_id: {follow_up_of: case_id, halves: {present, of}}}: the references[] cite and "
                         "bilateral-record counts the caller read; validated, never inferred")
    ap.add_argument("--day-record", action="store_true",
                    help="add the pack's day_record section (judge/day_record.py) to every day Result: per case request "
                         "labels, USD band and per-term results, the run time, and the spans and lane totals. Off by default.")
    ap.add_argument("--day-spans", type=pathlib.Path, default=None,
                    help="with --day-record, JSON [{lane: routed_action|incident_flag, case_id, start, end}]: the routed "
                         "actions' and incident flags' start and end the caller read; validated, never inferred")
    args = ap.parse_args(argv)
    if args.day_spans and not args.day_record:
        ap.error("--day-spans goes with --day-record")
    if args.subject_tier and not args.subject_salt_file:
        ap.error(f"--subject-tier {args.subject_tier} needs --subject-salt-file")
    if args.subject_salt_file and not args.subject_tier:
        ap.error("--subject-salt-file goes with --subject-tier")
    if (args.subject_tier == "shared") != (args.subject_share_id is not None):
        ap.error("--subject-share-id goes with --subject-tier shared, and only with it")
    # An explicit blank id (an unset shell variable, say) is a caller error,
    # never a silent fall back to the spec's model id or to no pin at all.
    if args.judge_model_id is not None and not args.judge_model_id.strip():
        ap.error("--judge-model-id must name the judge's model id; an empty one would admit "
                 "reports sealed under any pin")

    spec_raw = args.spec.read_bytes()  # the digest is of what is judged, whatever the file holds later
    spec = json.loads(spec_raw)
    root = REPO_ROOT
    contract = spec["contract"]
    contract_ref = resolve_contract_ref(spec)
    checks = checks_from_clauses(spec["clauses"])
    all_criteria = all_criteria_from_clauses(spec["clauses"])
    tiers = clause_tiers(spec)
    never_oos = never_out_of_scope_from_clauses(spec["clauses"])
    informational = informational_from_clauses(spec["clauses"])
    allow_out_of_scope = bool((spec.get("switches") or {}).get("out_of_scope_verdict"))
    granted = granted_out_of_scope(spec)
    args.out.mkdir(parents=True, exist_ok=True)
    work = args.out / "work"
    work.mkdir(parents=True, exist_ok=True)

    judge_model_id = resolve_judge_model_id(args.judge_model_id, spec)
    expected_pack = spec.get("pack_source_digest")
    conflicts = {}
    try:
        # The contract's dates and generated_at, checked before any work (Result v0 section 4.3): a
        # bad one would otherwise skip every case of every day rather than fail the run.
        contract_dates(contract_ref, args.generated_at)
        expected_pin, expected_pin_input = resolve_pin(args.capsulectl, spec, judge_model_id, args.judge_cmd, root,
                                                       work, args.judge_timeout)
        require_pin_for_judged_clauses(spec, expected_pin)
        template = ((expected_pin_input or {}).get("sampling_params") or {}).get("instruction_template_digest")
        approval = pack_approval.status(args.capsulectl, args.profile,
                                        pack_approval.spec_digest_of(spec_raw), template)
        by_case, bodies, own = collect_reports(args.capsulectl, args.profile, contract, expected_pin, expected_pack,
                                          conflicts)
        determinations = report_determinations(bodies)
        gate_records = report_gate_records(bodies, {c["id"] for c in spec["clauses"] if c.get("applies_if")})
        evidence_states = report_evidence_states(bodies)
        days = day_results(bodies, contract, expected_pin, expected_pack, conflicts, args.generated_at,
                           all_criteria, contract_ref, tiers, allow_out_of_scope, never_oos, determinations, informational,
                           case_provenance_of(args.capsulectl, args.profile, by_case), granted, gate_records,
                           (expected_pin, expected_pin_input) if expected_pin else None,
                           report_pins(bodies, expected_pin), evidence_states)
    except (EvidenceUnavailable, RollupError) as e:
        print(json.dumps({"evidence_unavailable": str(e)}, indent=2))
        return 2

    complete, incomplete = [], []
    for case_id, clause_verdicts in sorted(by_case.items()):
        current, stale = partition_stale(clause_verdicts, all_criteria)
        missing = [c for c in all_criteria if c not in current]
        if missing:
            entry = {"case_id": case_id, "missing": missing, "have": sorted(current)}
            if stale:
                entry["stale_criteria_ignored"] = stale
            incomplete.append(entry)
            continue
        try:
            case_rollup = rollup_case(case_id, current, args.generated_at, checks, all_criteria, contract_ref, tiers,
                                      allow_out_of_scope, never_oos, determinations, informational, granted,
                                      gate_records, evidence_states)
        except RollupError as e:
            incomplete.append({"case_id": case_id, "error": str(e)})
            continue
        if stale:
            case_rollup["stale_criteria_ignored"] = stale
        pack_approval.annotate(case_rollup["result_v0"]["claims"], approval, spec, bodies)
        (args.out / f"{safe_filename(case_id)}.json").write_text(json.dumps(case_rollup, indent=2))
        complete.append({"case_id": case_id, "resolved": case_rollup["resolved"]})

    # One Result v0 per day/period, over every case that day that rolls up, beside
    # the per-case documents above. Built from the same sealed reports and tiers.
    try:
        subject_facts = json.loads(args.subject_facts.read_text()) if args.subject_facts else None
        # read_subject_args words a failure without the salt file's path (#950).
        subject_salt = (subject_history.read_subject_args(args.subject_tier, args.subject_salt_file, args.subject_share_id)
                        if args.subject_tier else None)
    except (OSError, ValueError, RollupError) as e:
        ap.error(f"--subject-*: {e}")
    try:
        day_spans = json.loads(args.day_spans.read_text()) if args.day_spans else None
        day_record.check_spans(day_spans or [], set(by_case))
    except (OSError, ValueError) as e:
        ap.error(f"--day-spans: {e}")
    placed = {c["id"].rpartition(CASE_SEPARATOR)[0] for _, d, _ in days if d for c in d["claims"]}
    unplaced = sorted({s["case_id"] for s in day_spans or []} - placed)
    if unplaced:
        print(json.dumps({"evidence_unavailable": f"--day-spans name case(s) that are in no day Result: {unplaced!r}"}, indent=2))
        return 2
    day_entries = []
    for period, day_doc, skipped in days:
        entry = {"period": period, "cases_skipped": skipped}
        if day_doc is not None:
            day_label = period.split(":", 1)[1] if period and ":" in period else (period or "unknown-period")
            day_doc["view"]["title"] = report_title(spec, day_label)
            if args.subject_tier or args.day_record:
                pack_id = contract_ref.rpartition("@")[0]
                day_cases = sorted({c["id"].rpartition(CASE_SEPARATOR)[0] for c in day_doc["claims"]})
                try:
                    conversations = {cid: case_messages(args.capsulectl, args.profile, by_case[cid]) for cid in day_cases}
                    member = day_doc.setdefault(subject_history.extension_name(pack_id), {})
                    if args.subject_tier:
                        member.update(subject_history.build_subject_history(
                            pack_id, args.subject_tier, conversations,
                            subject_facts, subject_salt, known_cases=set(by_case), share_id=args.subject_share_id))
                    if args.day_record:
                        member["day_record"] = day_record.build_day_record(
                            args.generated_at, day_doc["claims"], spec["clauses"], conversations,
                            day_spans, known_cases=set(by_case))
                except RollupError as e:
                    print(json.dumps({"evidence_unavailable": str(e)}, indent=2))
                    return 2
            pack_approval.annotate(day_doc["claims"], approval, spec, bodies)
            out_path = args.out / f"result-v0-{safe_filename(day_label)}.json"
            out_path.write_text(json.dumps(day_doc, indent=2))
            entry.update(cases=headline_from_result(day_doc, informational)["cases"], claims=len(day_doc["claims"]),
                         headline=headline_from_result(day_doc, informational), out=str(out_path))
        day_entries.append(entry)

    # Reports an older pack sealed that nothing current replaces, and the command to reseal their
    # days under this pack (packs/eu-ai-act-obligations/README.md). Placeholders stand for a judge
    # this rollup was not given; run_daily needs one even when every clause is recomputed.
    skipped = skipped_reports(bodies, contract, expected_pin, expected_pack, {c["id"] for c in spec["clauses"]})
    run_daily_args = ["--profile", args.profile, "--spec", str(args.spec.resolve()), "--capsulectl", args.capsulectl,
                      "--judge-cmd", args.judge_cmd or "<judge command>",
                      "--judge-model-id", judge_model_id or "<judge model id>",
                      "--judge-timeout", str(args.judge_timeout), "--out", str((args.out / "rerun").resolve())]
    rerun_env = {k: os.environ[k] for k in ("JEV_JUDGE_BACKEND",) if os.environ.get(k)}
    # The week's calibration records, for judge/merge_results.py to cite in the window Result: only
    # those this profile sealed itself, never a Capsule published into its book (#858).
    (args.out / "calibration-records.json").write_text(json.dumps(calibration_claims.calibration_records(
        own, f"{CALIBRATION_URN}:{contract}:", expected_pin), indent=2))
    summary = {
        "cases_judged": len(by_case),
        "cases_resolved": sum(1 for c in complete if c["resolved"]),
        "cases_complete": len(complete),
        "cases_incomplete": incomplete,
        "cases_conflicting": [{"case_id": c, "clauses": v} for c, v in sorted(conflicts.items())],
        "reports_excluded": count_excluded(bodies, contract, expected_pin, expected_pack),
        "reports_skipped": skipped,
        "rerun": rerun_commands(skipped, run_daily_args, rerun_env),
        "day_results": day_entries,
        "judge_pin_digest": expected_pin,
    }
    (args.out / "summary.json").write_text(json.dumps(summary, indent=2))
    print(json.dumps(summary, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
