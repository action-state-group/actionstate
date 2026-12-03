#!/usr/bin/env python3
"""Judge the case books on one shelf and report them as ONE Result, ONE bundle, ONE page (#712).

The shelf holds one book per support ticket (`capsulectl book backfill run --case-books`,
the conversation Capsule of each put in by `capsulectl book case publish`). This script takes
them, with a compiled pack contract, through the whole sequence and calls only capsulectl verbs:

    run_case_set.py --profile tickets --spec packs/eu-ai-act-obligations/compiled/compiled.json \\
        --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" --out RUN_DIR \\
        --holder-checkpoint-key <64 hex> [--cases all|person=ID] [--judge-backend mock|live]

 1. `book case set seal --payloads none`: one `case_bundle` per case, its records' Capsules and headers
    (conversation text withheld by digest). `get` and `cll list` take no --case, so this bundle is how a
    case book's records are listed; each conversation and earlier judgment is then read by its own
    `get --capsule-id`, which has no size limit. Over the bundle size limit capsulectl refuses the seal;
    the run then stops, naming the narrower selection (`--cases person=ID`), and judges nothing.
 2. Judge each case with scripts/run_daily.py's own functions and publish every judgment into
    its own case book (`book case publish --case ID`). A clause is judged again only when no
    report of this contract, judge pin and pack digest names this conversation Capsule as its
    source, so an interrupted run resumes and a changed pin, source or pack judges afresh.
 3. `book case set seal --payloads none` (or `--payloads selected`, the caller's choice) again: the case books grew, so this seals the new case_bundle
    records and the case_set the Result cites.
 4. Roll up with scripts/rollup_day.py's functions into one Result v0 over the whole shelf, then
    point every claim's evidence (`evidence`, `presentation.evidence`) at its case's
    `case_bundle` record and the `case_set`: a Result may not cite a case book's own record
    (evidencebook docs/design/1210-case-set-result.md). No backfill-only coverage_report is
    written: the case books now also hold our judgments, which are not imported records, and a
    Result stating backfill-only over them is refused.
 5. When the pack declares a calendar view and this capsulectl has `book record append`
    (evidencebook#1217), append the days' `daily_run` and `case` rows (scripts/calendar_rows.py's own
    functions, each case on the UTC day its conversation says it happened) and build the Result over
    the dataset plan that selects them, so the page draws the calendar. Then `book result build`, `cll checkpoint create`, `disclose --payloads all`, `verify --bundle`
    (must read VALID), the pack's presentation block wired as report.sh does, `book report
    build --holder-checkpoint-key` and `book report coverage` (the third-party check).

A --spec that is a report-spec/v1 YAML (scripts/report_spec.py, e.g. scripts/specs/tau2-airline-no-judge.yaml)
takes the NO-JUDGE path: nothing is judged or published into a case book. Step 1 reads each case's
conversation, scripts/report_spec.py's own functions compute every claim from those conversations as one
group (the --date, as the judged path's Result is), each claim's evidence is pointed at the case_bundle
records of the conversations it rests on and the case_set, and step 5 runs as above with the spec's own
card and no calendar (the calendar views belong to compiled packs). Its coverage_report stays, pointed at
the case_bundles: a set whose records were all imported must read backfill-only.

One Result over the whole selection, never one per day: a Result must cite every case of its
case_set, so the calendar is drawn from the appended rows, not from per-day Results. --from/--to choose the cases of a UTC period (evidencebook#1219). The whole
selection must fit one bundle (capsulectl refuses a bundle over its size limit and names the size; the
limit was 8 MiB, and a capsulectl with evidencebook#1224 carries 64 MiB; about 40 EU cases fit 8 MiB at
headers only). --judge-backend defaults to mock (no model reads
the conversation, and the sealed model id says so); live needs the coordinator's go.
"""

import argparse
import copy
import datetime
import hashlib
import json
import pathlib
import subprocess
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent / "judges"))
REPO_ROOT = pathlib.Path(__file__).resolve().parents[1]
import calendar_rows  # noqa: E402
import report_spec  # noqa: E402
from capsulectl_calls import EvidenceUnavailable, case_id_of, payload, provenance_mode_of, run, seal_request  # noqa: E402
from judge_pin import DEFAULT_JUDGE_TIMEOUT, describe_judge, pin_input as build_pin_input  # noqa: E402
from result_v0 import CASE_SEPARATOR, _digest_ref, report_title, resolve_contract_ref  # noqa: E402
from rollup import (RollupError, all_criteria_from_clauses, informational_from_clauses,  # noqa: E402
                    never_out_of_scope_from_clauses)
from rollup_day import (clause_tiers, day_document, granted_out_of_scope, group_reports,  # noqa: E402
                        report_determinations, report_gate_records, require_pin_for_judged_clauses)
from clause_report import is_clause_report  # noqa: E402
from run_daily import build_report, case_answers, judge_reference_files  # noqa: E402

DEFAULT_JUDGE_CMD = f"python3 {REPO_ROOT / 'scripts' / 'judges' / 'jev_judge.py'}"
DEVELOPER = "evidencebook-skills/run-case-set"


def seal_set(ctl, profile, cases, payloads, period=None):
    """`book case set seal`; returns its JSON (set, cases: [{case, log_id, record}], size). `period` is
    (from, to), UTC dates both included: the cases whose first source row falls in it (evidencebook#1219)."""
    return run(ctl, "book", "case", "set", "seal", "--profile", profile, "--cases", cases, "--payloads", payloads,
               *(["--from", period[0], "--to", period[1]] if period else []))


def bundle_of(ctl, profile, record_id):
    """The evidence bundle a case_bundle record carries as its payload."""
    record = run(ctl, "get", "--profile", profile, "--capsule-id", record_id)
    for artifact in record.get("artifacts") or []:
        content = artifact.get("content")
        if isinstance(content, dict) and "bundle_kind" in content:
            return content
    raise EvidenceUnavailable(f"case_bundle {record_id} carries no bundle payload "
                              f"(sealed without its text, or its payload was purged)")


REPORT_ACTION = "urn:evidencebook-skills:evaluation-report:"


def read_case(ctl, profile, book_case, bundle):
    """(conversation capsule id, conversation body, [(capsule id, body)...], day) of one case. The bundle
    (sealed without text, so it always fits) lists the book's records; the payloads of the conversation and of
    our own reports are read one by one with `get --capsule-id`, which has no size limit. The conversation is
    the one record whose payload names a `case` block."""
    bodies, conversations = [], []
    for record in bundle.get("records") or []:
        action_id = record.get("action_id") or ""
        if "/case/" in action_id:
            continue  # the book's own root, import and index records
        body = payload(ctl, profile, record["capsule_id"])
        if not isinstance(body, dict):
            continue
        if action_id.startswith(REPORT_ACTION):
            bodies.append((record["capsule_id"], body))
        elif isinstance(body.get("case"), dict):
            conversations.append((record["capsule_id"], body))
    if len(conversations) != 1:
        raise EvidenceUnavailable(f"case {book_case}: its book holds {len(conversations)} conversation Capsules, "
                                  "not one; it cannot be judged")
    conv_id, conv = conversations[0]
    day = case_day(bundle, conv_id)
    # A report that names another conversation Capsule judged a conversation this book no longer holds:
    # it takes no part in reuse, the rollup or the determinations, whatever its verdict.
    bodies = [(i, b) for i, b in bodies if not is_clause_report(b) or b.get("source_capsule_id") == conv_id]
    bodies.append((conv_id, conv))
    return conv_id, conv, bodies, day


def _utc_day(stated):
    """The UTC date of an RFC 3339 time (a time with no offset is read as UTC), or None when it does not read."""
    if not isinstance(stated, str):
        return None
    try:
        when = datetime.datetime.fromisoformat(stated.replace("Z", "+00:00"))
    except ValueError:
        return None
    return (when.astimezone(datetime.timezone.utc) if when.tzinfo else when).date().isoformat()


def _first_source_times(bundle):
    """The `source_time_span.earliest` of each backfill_import record's own statement in a case bundle, as
    evidencebook reads them (report.CaseSourceStart over the import records' headers): not a same-named field
    of any other record or of a nested value."""
    for disclosure in (bundle.get("disclosures") or {}).values():
        record = disclosure.get("agent_input") if isinstance(disclosure, dict) else None
        if not isinstance(record, dict) or record.get("record_type") != "backfill_import":
            continue
        span = (record.get("statement") or {}).get("source_time_span")
        if isinstance(span, dict) and isinstance(span.get("earliest"), str):
            yield span["earliest"]


def case_day(bundle, conv_id):
    """The UTC day a case belongs to: the day of its first source row, the earliest `source_time_span.earliest`
    of its import records, which is evidencebook's rule (report.CaseSourceStart, the one `--from/--to` selects
    by), so the calendar and the period never place a case apart. A book with no timed import row falls back
    to the conversation Capsule's own time (provenance_mode.source_asserted_at, else its timestamp). Never
    today's date."""
    days = sorted(filter(None, map(_utc_day, _first_source_times(bundle))))
    if days:
        return days[0]
    for record in bundle.get("records") or []:
        if record.get("capsule_id") == conv_id:
            day = _utc_day((record.get("provenance_mode") or {}).get("source_asserted_at") or record.get("timestamp"))
            if day:
                return day
    raise EvidenceUnavailable(f"conversation Capsule {conv_id} states no time, so its day on the calendar is unknown")


def publish_into_case(ctl, profile, book_case, request, work, name):
    """Seal one record into one case book; the request's Timestamp is fixed by the caller, so the same
    judgment is the same Capsule on a re-run."""
    path = pathlib.Path(work) / f"{name}.request.json"
    path.write_text(json.dumps(request, sort_keys=True))
    return run(ctl, "book", "case", "publish", "--profile", profile, "--case", book_case,
               "--request", str(path))["capsule_id"]


def current_reports(bodies, contract, pin, pack_digest, report_case_id, conv_id):
    """clause_id -> (verdict, capsule id) of this case's reports under the current contract, judge pin
    and pack digest that name this conversation Capsule as their source."""
    grouped = group_reports(bodies, contract, pin, pack_digest, {})
    return {cid: (v, cap) for cid, (v, cap, src) in (grouped.get(report_case_id) or {}).items() if src == conv_id}


def judge_case(ctl, profile, book_case, conv_id, conv, bodies, spec, switches, pin, pin_input, judge_cmd,
               judge_model_id, day, operator, work, root, timeout):
    """Judge the clauses of one case no current report covers and publish each into its case book.
    Returns [(capsule id, report body)] of the new reports."""
    report_case_id = case_id_of(conv["case"])
    have = current_reports(bodies, spec["contract"], pin, spec.get("pack_source_digest"), report_case_id, conv_id)
    todo = [c for c in spec["clauses"] if c["id"] not in have]
    if not todo:
        return []
    allow_oos = bool(switches.get("out_of_scope_verdict"))
    min_confidence = (spec.get("judge") or {}).get("min_confidence")
    answers, prechecked = case_answers(conv, dict(spec, clauses=todo), switches, root, judge_cmd, judge_model_id,
                                       allow_oos, bool(spec.get("judge_batch")), min_confidence, timeout,
                                       judge_reference_files(spec, root))
    stamp = f"{day}T23:59:59Z"
    new = []
    for clause in todo:
        if clause["id"] not in answers:
            continue  # a tier neither judged nor recomputed
        report = build_report(clause, switches, answers[clause["id"]], spec["contract"], report_case_id, conv_id,
                              pin, day, contract_ref=spec.get("contract_ref"), judge_pin=pin_input,
                              pack_source_digest=spec.get("pack_source_digest"),
                              prechecked=clause["id"] in prechecked)
        capsule_id = publish_into_case(
            ctl, profile, book_case,
            seal_request(f"urn:evidencebook-skills:evaluation-report:{report_case_id}:{clause['id']}", operator,
                         DEVELOPER, stamp, report), work, f"report-{conv_id[:16]}-{clause['id']}")
        new.append((capsule_id, report))
    return new


def cite_case_bundles(document, case_records, set_id):
    """Point every claim's evidence at its case's case_bundle record and the case_set, in `evidence` and
    `presentation.evidence`, and drop any coverage_report (it would cite case-book records and read
    backfill-only over books that now hold judgments). `case_records`: report case id -> case_bundle
    record id. Returns the document; raises when a claim's case has no record."""
    doc = copy.deepcopy(document)
    doc.pop("coverage_report", None)
    for claim in doc["claims"]:
        report_case_id = claim["id"].split(CASE_SEPARATOR)[0]
        if report_case_id not in case_records:
            raise EvidenceUnavailable(f"claim {claim['id']}: its case has no case_bundle record to cite")
        refs = [_digest_ref(case_records[report_case_id]), _digest_ref(set_id)]
        claim["evidence"] = copy.deepcopy(refs)
        if isinstance(claim.get("presentation"), dict):
            claim["presentation"]["evidence"] = copy.deepcopy(refs)
    return doc


def collect_conversations(ctl, args):
    """The no-judge path's step 1: each case's conversation, read from the one seal of the selection the
    Result cites (with the caller's --payloads). Nothing is published, so the books do not grow, and the
    claims are computed from exactly the case_bundles they cite. Returns (that case_set seal,
    {conversation capsule id: case_bundle record id}, [(conversation capsule id, payload, case day, its
    provenance mode)])."""
    final = seal_set(ctl, args.profile, args.cases, args.payloads, args.period)
    if not final.get("cases"):
        raise EvidenceUnavailable("the shelf selection holds no case books")
    conversations, records = [], {}
    for entry in final["cases"]:
        bundle = bundle_of(ctl, args.profile, entry["record"])
        conv_id, conv, _, day = read_case(ctl, args.profile, entry["case"], bundle)
        conversations.append((conv_id, conv, day, provenance_mode_of(ctl, args.profile, conv_id)))
        records[conv_id] = entry["record"]
    return final, records, conversations


def check_spec_reads_a_case_set(spec):
    """Refuse, before anything is sealed, a report spec a case set cannot answer: one grouped by anything
    but the day (the Result over a case set is one group, the selection) or one with a `kind: record`
    source (a case book holds a conversation, not the other records such a source selects)."""
    if spec.get("group_by", "day") != "day":
        raise EvidenceUnavailable(f"report spec {spec['id']}: group_by {spec['group_by']!r}; over a case set "
                                  "the Result is one group, the selection, so only group_by: day reads it")
    for source in spec["sources"]:
        if source.get("kind") == "record":
            raise EvidenceUnavailable(f"report spec {spec['id']}: source {source.get('name')!r} is a `kind: record` "
                                      "source, which reads a book's own records, and a case set holds conversations only")


def build_spec_document(spec, args, final, records, conversations):
    """The no-judge path's step 4: one Result v0 over the whole selection, every claim computed by
    scripts/report_spec.py from the conversations (one group, the --date), citing the case_bundle records
    of the conversations each claim rests on and the case_set. When every conversation states its
    provenance, the Result keeps report_spec's coverage_report, its evidence pointed at the case_bundles
    too: over a set whose records were all imported, `book result build` refuses a Result that does not
    read backfill-only (evidencebook report/caseset.go). Returns (document, the group's summary)."""
    try:
        rows = report_spec.build_rows(spec, None, None, cases=[(c, body, args.date, mode)
                                                              for c, body, _, mode in conversations])
        docs, groups = report_spec.build_documents(spec, rows, args.generated_at)
    except report_spec.ReportSpecError as e:
        raise EvidenceUnavailable(str(e)) from e
    if args.date not in docs:
        raise EvidenceUnavailable(f"report spec {spec['id']}: no claim reads these cases")
    document = cite_examined_conversations(spec, docs[args.date], rows)
    uncited = set(records) - {e.get("digest") for c in document["claims"] for e in c.get("evidence") or []}
    if uncited:
        raise EvidenceUnavailable(f"report spec {spec['id']}: no claim cites {len(uncited)} of the selection's "
                                  "conversations, and a Result over a case set must cite every case")
    group = next(g for g in groups if g["day"] == args.date)
    document["view"]["title"] = args.title or report_spec.render_title(spec, args.period_label, group["metrics"])
    return cite_conversation_bundles(document, records, final["set"]), group


def cite_examined_conversations(spec, document, rows):
    """A forall claim over a case set cites every conversation of its source, the ones its `where` set
    aside included: each was examined to decide the claim did not apply to it (report_spec's own
    out_of_scope rule cites what was examined the same way). Over one book report_spec cites only the rows
    the claim checked; a case set's Result must cite every case (evidencebook report/caseset.go), and a
    conversation a `where` set aside on every claim would otherwise be cited by none."""
    doc = copy.deepcopy(document)
    by_id = {c["id"]: c for c in spec["claims"]}
    for claim in doc["claims"]:
        source = by_id.get(claim.get("requirement_ref"), {})
        if source.get("kind") != "forall":
            continue
        cited = [e.get("digest") for e in claim.get("evidence") or []]
        extra = sorted(report_spec._cited(rows.get(source["source"], [])) - set(cited))
        claim["evidence"] = (claim.get("evidence") or []) + [_digest_ref(d) for d in extra]
        if isinstance(claim.get("presentation"), dict):
            claim["presentation"]["evidence"] = copy.deepcopy(claim["evidence"])
    return doc


def cite_conversation_bundles(document, records, set_id):
    """Point every claim's evidence (`evidence`, `presentation.evidence`) at the case_bundle records of the
    conversations it cites and the case_set, and each coverage_report source's evidence at the case_bundles
    of the conversations it counts (its counts unchanged): a Result may not cite a case book's own record.
    `records`: conversation capsule id -> case_bundle record id. Raises when either cites a record no
    case_bundle of the set carries."""
    def bundles_of(refs, what):
        out = []
        for ref in refs or []:
            record = records.get(ref.get("digest"))
            if record is None:
                raise EvidenceUnavailable(f"{what}: cites {ref.get('digest')}, which no case_bundle of this case set carries")
            if record not in out:
                out.append(record)
        return out

    doc = copy.deepcopy(document)
    for claim in doc["claims"]:
        refs = [_digest_ref(r) for r in bundles_of(claim.get("evidence"), f"claim {claim['id']}")] + [_digest_ref(set_id)]
        claim["evidence"] = copy.deepcopy(refs)
        if isinstance(claim.get("presentation"), dict):
            claim["presentation"]["evidence"] = copy.deepcopy(refs)
    for requirement in (doc.get("coverage_report") or {}).get("requirements") or []:
        for source in requirement.get("sources") or []:
            source["evidence"] = [_digest_ref(r) for r in bundles_of(
                source.get("evidence"), f"coverage_report {requirement.get('requirement_ref')}")]
    return doc


def run_report_spec(args, work):
    """The no-judge path end to end; returns what main() logs."""
    spec = report_spec.load_spec(args.spec)
    check_spec_reads_a_case_set(spec)
    final, records, conversations = collect_conversations(args.capsulectl, args)
    document, group = build_spec_document(spec, args, final, records, conversations)
    log = {"case_set": final["set"], "cases": len(records), "metrics": group["metrics"],
           **({"not_evaluable": group["not_evaluable"]} if group.get("not_evaluable") else {}),
           **({"out_of_scope": group["out_of_scope"]} if group.get("out_of_scope") else {}),
           "calendar": "none (a report spec declares no calendar view)"}
    result = work / "result-v0.json"
    result.write_text(json.dumps(document, indent=2))
    card = args.card or (spec.get("presentation") or {}).get("card") or "outcome"
    log.update(publish_report(args.capsulectl, args, result, None, card, work, args.out / "report.html"))
    return log


def effective_model_id(spec, args):
    """The judge model id the pin and the reports carry: mock says no model read the conversation."""
    model = args.judge_model_id or (spec.get("judge") or {}).get("model_id")
    if not model:
        raise EvidenceUnavailable("no judge model id: give --judge-model-id or use a contract whose judge names one")
    if args.judge_backend == "mock":
        return f"{model} (mock backend, no model read the conversation)"
    if args.judge_cmd == DEFAULT_JUDGE_CMD:
        import jev_judge
        try:
            return jev_judge.sealed_model_id(model, jev_judge.resolve_backend())
        except jev_judge.JudgeError as e:
            raise EvidenceUnavailable(str(e)) from e
    return model


def collect(ctl, args, spec, work):
    """Steps 1-3: read the shelf, judge what is not judged, seal the set. Returns
    (final seal result, {report case id: case_bundle record id}, all report bodies)."""
    switches = spec.get("switches") or {}
    day = args.date
    judge_model_id = effective_model_id(spec, args)
    pin_input = build_pin_input(spec, REPO_ROOT, judge_model_id, describe_judge(args.judge_cmd, args.judge_timeout))
    (work / "judge-pin.json").write_text(json.dumps(pin_input))
    pin = run(ctl, "judge", "pin", str(work / "judge-pin.json"))["judge_pin_digest"]
    require_pin_for_judged_clauses(spec, pin)
    operator = run(ctl, "profile", "show", args.profile)["Operator"]

    first = seal_set(ctl, args.profile, args.cases, "none", args.period)
    if not first.get("cases"):
        raise EvidenceUnavailable("the shelf selection holds no case books")
    all_bodies, book_case_of, days = [], {}, {}
    for entry in first["cases"]:
        bundle = bundle_of(ctl, args.profile, entry["record"])
        conv_id, conv, bodies, day_of_case = read_case(ctl, args.profile, entry["case"], bundle)
        report_case_id = case_id_of(conv["case"])
        if report_case_id in book_case_of:
            raise EvidenceUnavailable(f"two case books are the same case {report_case_id!r}")
        book_case_of[report_case_id] = entry["case"]
        days[report_case_id] = day_of_case
        new = judge_case(ctl, args.profile, entry["case"], conv_id, conv, bodies, spec, switches, pin, pin_input,
                         args.judge_cmd, judge_model_id, day, operator, work, REPO_ROOT, args.judge_timeout)
        all_bodies.extend(bodies)
        all_bodies.extend(new)
    final = seal_set(ctl, args.profile, args.cases, args.payloads, args.period)
    records = {cid: next(e["record"] for e in final["cases"] if e["case"] == book) for cid, book in book_case_of.items()}
    return final, records, all_bodies, pin, days


def build_document(spec, args, final, records, bodies, pin, pin_input):
    """Step 4: one Result v0 over the whole shelf, citing the case_bundle records and the case_set."""
    contract = spec["contract"]
    all_criteria = all_criteria_from_clauses(spec["clauses"])
    conflicts = {}
    by_case = group_reports(bodies, contract, pin, spec.get("pack_source_digest"), conflicts)
    by_case = {c: v for c, v in by_case.items() if c in records}
    document, skipped = day_document(
        f"day:{args.date}", by_case, args.generated_at, all_criteria, resolve_contract_ref(spec),
        clause_tiers(spec), bool((spec.get("switches") or {}).get("out_of_scope_verdict")),
        never_out_of_scope_from_clauses(spec["clauses"]), report_determinations(bodies), conflicts or None,
        informational_from_clauses(spec["clauses"]),
        # The contract's out_of_scope grants and the gate records, as rollup_day passes them (#798):
        # an out_of_scope verdict the contract grants is a claim, an ungranted one is refused.
        out_of_scope_allowed=granted_out_of_scope(spec),
        gate_records=report_gate_records(bodies, {c["id"] for c in spec["clauses"] if c.get("applies_if")}))
    if document is None:
        raise EvidenceUnavailable(f"no case rolls up: {json.dumps(skipped)}")
    document["view"]["title"] = args.title or report_title(spec, args.period_label)
    # The case bundles are sealed headers-only, so the clause reports (which carry the judge pin) are not on
    # the page: each judged claim states the pin itself, as result_v0 does, and a recomputed claim states
    # none (no model produced its verdict). The viewer's mock marker can read it from here.
    for claim in document["claims"]:
        if claim.get("tier") == "judged":
            claim["x-judge-pin"] = {**claim.get("x-judge-pin", {}), "pin_digest": pin, "pin": dict(pin_input)}
    return cite_case_bundles(document, {c: r for c, r in records.items() if c in by_case}, final["set"]), skipped


def calendar(ctl, args, spec, document, days, work, set_id):
    """The calendar's rows and the dataset plan the Result is built over (scripts/calendar_rows.py's own
    functions): each case's rows are dated by the day its conversation says, so the calendar shows the days
    the cases happened on and "not run" between them. Returns the plan's path, or None when the pack
    declares no calendar view or this capsulectl cannot append rows (the page is then built without one)."""
    decl = calendar_rows.calendar_decl(args.spec)
    if decl is None:
        return None
    probe = subprocess.run([ctl, "book", "record", "append", "--help"], capture_output=True, text=True)
    if probe.returncode != 0:
        return None
    _, good = decl
    contract_ref = spec.get("contract_ref") or spec["contract"]
    by_day = {}
    for claim in document["claims"]:
        by_day.setdefault(days[claim["id"].split(CASE_SEPARATOR)[0]], []).append(claim)
    rows = [(kind, f"{day}T00:00:00Z", statement) for day in sorted(by_day)
            for kind, _, statement in calendar_rows.day_rows(day, {"claims": by_day[day]}, good)]
    # Rows are tagged with the case set AND a digest of the rows themselves, so the plan selects exactly this
    # run's rows: another selection, another judge pin's verdicts or a case judged otherwise in the same book
    # (the case set can be the same when nothing new was published) never enter this calendar. Dated at the
    # day's start, never its end: capsulectl refuses a row dated in the future, and a case of today is judged
    # before today ends. The same day and verdict give the same row on a re-run.
    digest = hashlib.sha256(json.dumps(rows, sort_keys=True).encode()).hexdigest()
    pack = f"{contract_ref}+{set_id[:8]}{digest[:8]}"
    appended = [calendar_rows.append_rows(run, ctl, args.profile, [row], pack) for row in rows]
    # An append that finds its row held returns the older seq, so the plan reads through the highest of all.
    last = max(appended, key=lambda a: a["seq"])
    # The calendar spans the whole period when one is given, so its empty days read "not run".
    period = args.period or ()
    first_day, last_day = min([*by_day, *period[:1]]), max([*by_day, *period[1:]])
    plan = calendar_rows.dataset_plan(last["book_id"], last["seq"], first_day, last_day, contract_ref, pack)
    path = work / "calendar-plan.json"
    path.write_text(json.dumps(plan, indent=2))
    return path


def wire(args, spec_path, document, work):
    """The pack's presentation block, pinned in the Result before it is sealed (report.sh's way).
    Returns (result path, presentation path or None, card)."""
    result = work / "result-v0.json"
    result.write_text(json.dumps(document, indent=2))
    candidate = pathlib.Path(str(spec_path).replace("compiled.json", "presentation.json"))
    if candidate == spec_path or not candidate.is_file():
        return result, None, args.card
    sealed = work / "result-v0-with-presentation-digest.json"
    done = subprocess.run([sys.executable, str(REPO_ROOT / "scripts" / "wire_presentation.py"), "seal",
                           "--presentation", str(candidate), "--result", str(result), "--out", str(sealed)],
                          capture_output=True, text=True)
    if done.returncode != 0:
        raise EvidenceUnavailable(f"could not pin {candidate}'s digest in the Result: {done.stderr.strip()}")
    return sealed, candidate, args.card or json.loads(done.stdout)["card"]


def publish_report(ctl, args, result_path, presentation, card, work, out, plan=None):
    """Step 5: Result, checkpoint, one bundle, its check, the page, the third-party check."""
    sealed = work / "result-sealed.json"
    # capsulectl will not write over a file an earlier run left (`disclose` and `report build` refuse with
    # an unreadable "operation failed"), so each output of this run starts from none.
    for name in ("result-sealed.json", "bundle.json", "bundle-wired.json", "report.html"):
        (work / name).unlink(missing_ok=True)
    built = run(ctl, "book", "result", "build", "--profile", args.profile, "--result", str(result_path),
                "--out", str(sealed), *(["--plan", str(plan)] if plan else []))
    record_id = built.get("record_id")
    if not record_id:
        raise EvidenceUnavailable("book result build printed no record_id")
    run(ctl, "cll", "checkpoint", "create", "--profile", args.profile)
    bundle = work / "bundle.json"
    run(ctl, "disclose", "--profile", args.profile, "--root", record_id, "--payloads", "all",
        "--closure-depth", "2", "--out", str(bundle))
    verified = run(ctl, "verify", "--profile", args.profile, "--bundle", str(bundle))
    if (verified or {}).get("verdict") != "VALID":
        raise EvidenceUnavailable(f"verify --bundle did not read VALID: {json.dumps(verified)[:300]}")
    if presentation is not None:
        wired = work / "bundle-wired.json"
        done = subprocess.run([sys.executable, str(REPO_ROOT / "scripts" / "wire_presentation.py"),
                               "--bundle", str(bundle), "--presentation", str(presentation),
                               "--sealed-result", str(sealed), "--out", str(wired)], capture_output=True, text=True)
        if done.returncode != 0:
            raise EvidenceUnavailable(f"could not wire {presentation} into the bundle: {done.stderr.strip()}")
        bundle = wired
    title_file = work / "presentation-title.json"
    title_file.write_text(json.dumps({"title": json.loads(result_path.read_text())["view"]["title"]}))
    out.parent.mkdir(parents=True, exist_ok=True)
    # The pack's chart views (calendar, by-period) are drawn from the dataset the plan seals, and only when the
    # build is given them: `book report build --charts`. Without a plan there is no dataset to draw from.
    charts = []
    if plan is not None and calendar_rows.write_charts(args.spec, work / "charts.json"):
        charts = ["--charts", str(work / "charts.json")]
    # The page is built in the run directory and reaches --out only once it is built (and, with --seal, once
    # `report check` says it is the page the book sealed, as report.sh --seal does): an earlier page at --out
    # stays until then, so a run that stops early leaves the previous page, never a half-made one.
    built = work / "report.html"
    def build(*extra):
        return run(ctl, "book", "report", "build", "--profile", args.profile, "--bundle", str(bundle), "--card", card,
                   "--presentation", str(title_file), "--holder-checkpoint-key", args.holder_checkpoint_key,
                   "--out", str(built), *extra, *(["--seal"] if args.seal else []))
    warning = None
    try:
        page = build(*charts)
    except EvidenceUnavailable as e:
        # A viewer that draws only whole-month calendar windows (capsule-viewer#819 lifts it) refuses a week or
        # an open month: the page is then built without the calendar and the run says so, as report.sh does.
        # Any other refusal stops the run.
        if not charts or "view-window-not-months" not in str(e):
            raise
        built.unlink(missing_ok=True)
        warning = ("this capsulectl's viewer cannot draw the calendar over this window (view-window-not-months); "
                   "the page is built without it")
        page = build()
    if args.seal:
        checked = run(ctl, "book", "report", "check", "--profile", args.profile, "--page", str(built), check=False)
        if (checked or {}).get("page") != "match" or checked.get("verification") != "VALID":
            raise EvidenceUnavailable(f"report check did not match (page and verification: "
                                      f"{json.dumps(checked)[:300]}); the page is not handed over, it stays in {built}")
    built.replace(out)
    coverage = run(ctl, "book", "report", "coverage", "--bundle", str(bundle),
                   "--holder-checkpoint-key", args.holder_checkpoint_key)
    return {"result_record": record_id, "bundle": str(bundle), "page_of_this_run": str(out),
            "report_build": page, "coverage": coverage, **({"warning": warning} if warning else {})}


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--profile", required=True, help="a book profile whose case shelf holds the case books")
    ap.add_argument("--spec", required=True, type=pathlib.Path,
                    help="the compiled pack contract (compiled.json), or a report-spec/v1 YAML (the no-judge path)")
    ap.add_argument("--date", required=True, help="the judging day, YYYY-MM-DD (UTC): reports are stamped with it")
    ap.add_argument("--generated-at", required=True, help="RFC3339 time the Result states (caller supplied)")
    ap.add_argument("--out", required=True, type=pathlib.Path, help="run directory (work files) ; the page is out/report.html")
    ap.add_argument("--holder-checkpoint-key", required=True,
                    help="the holder's checkpoint public key (64 hex), obtained independently of the bundle")
    ap.add_argument("--cases", default="all", help="the selection `case set seal` takes: all or person=ID")
    ap.add_argument("--from", dest="period_from", default=None, metavar="YYYY-MM-DD",
                    help="with --to: only the cases whose first source row is on or after this UTC date")
    ap.add_argument("--to", dest="period_to", default=None, metavar="YYYY-MM-DD",
                    help="with --from: only the cases whose first source row is on or before this UTC date; the "
                         "report states the period and its calendar spans it")
    ap.add_argument("--seal", action="store_true",
                    help="grade 2 (sealed and checked): `book report build --seal`, then `book report check` must "
                         "say the page matches with the evidence VALID before the page reaches --out")
    ap.add_argument("--payloads", choices=("none", "selected"), default="none",
                    help="what the sealed case bundles the Result cites carry: none (default) withholds the "
                         "conversation text by digest; selected carries it, so the page can show it (a larger "
                         "bundle). Listing the cases and reading them always uses a headers-only seal")
    ap.add_argument("--capsulectl", default="capsulectl")
    ap.add_argument("--judge-backend", choices=("mock", "live"), default="mock")
    ap.add_argument("--judge-cmd", default=DEFAULT_JUDGE_CMD)
    ap.add_argument("--judge-model-id", default=None, help="default: the contract's own judge.model_id")
    ap.add_argument("--judge-timeout", type=int, default=DEFAULT_JUDGE_TIMEOUT)
    ap.add_argument("--card", default=None, help="default: the card the pack's presentation selects, else outcome")
    ap.add_argument("--title", default=None)
    ap.add_argument("--period-label", default=None,
                    help="what the title says the Result covers; default: the --from/--to period, else the selection "
                         "(all cases on the shelf, or one person's cases)")
    args = ap.parse_args(argv)
    if bool(args.period_from) != bool(args.period_to):
        ap.error("--from and --to are given together")
    args.period = (args.period_from, args.period_to) if args.period_from else None
    if args.period_label is None:
        # never the person's id: a title is shown to whoever the page is handed to
        selection = "all cases on the shelf" if args.cases == "all" else "one person's cases on the shelf"
        args.period_label = f"{args.period[0]} to {args.period[1]} (UTC)" if args.period else selection
    no_judge = args.spec.suffix in (".yaml", ".yml")
    work = args.out / "work"
    work.mkdir(parents=True, exist_ok=True)
    log = {"profile": args.profile, "spec": str(args.spec),
           "judge_backend": None if no_judge else args.judge_backend,
           "selection": {"cases": args.cases, "period": list(args.period) if args.period else None,
                         "payloads": args.payloads}}
    import os
    os.environ["JEV_JUDGE_BACKEND"] = "mock" if args.judge_backend == "mock" else "jev"
    try:
        if no_judge:
            log.update(run_report_spec(args, work))
            (args.out / "run.json").write_text(json.dumps(log, indent=2))
            print(json.dumps(log, indent=2))
            return 0
        spec = json.loads(args.spec.read_text())
        final, records, bodies, pin, days = collect(args.capsulectl, args, spec, work)
        log.update(case_set=final["set"], cases=len(records), judge_pin_digest=pin)
        document, skipped = build_document(spec, args, final, records, bodies, pin, json.loads((work / "judge-pin.json").read_text()))
        log["cases_skipped"] = skipped
        plan = calendar(args.capsulectl, args, spec, document, days, work, final["set"])
        log["calendar"] = "rows appended" if plan else "none (no calendar view declared, or no `book record append`)"
        result_path, presentation, card = wire(args, args.spec, document, work)
        log.update(publish_report(args.capsulectl, args, result_path, presentation, card or "outcome", work,
                                  args.out / "report.html", plan))
    except (EvidenceUnavailable, RollupError, report_spec.ReportSpecError, KeyError, TypeError) as e:
        log["evidence_unavailable"] = str(e) if not isinstance(e, (KeyError, TypeError)) else f"malformed input: missing or mistyped {e}"
        # This run built no page. Say so, and which page (if any) is still in --out from an earlier run, so
        # run.json and report.html are never read as one run.
        old = args.out / "report.html"
        log["page_of_this_run"] = None
        if old.is_file():
            log["page_kept_from_earlier_run"] = {"path": str(old), "sha256": hashlib.sha256(old.read_bytes()).hexdigest()}
        (args.out / "run.json").write_text(json.dumps(log, indent=2))
        print(json.dumps(log, indent=2))
        kept = " The page from an earlier run is kept." if "page_kept_from_earlier_run" in log else ""
        print(f"run_case_set: no page built: {log['evidence_unavailable']}{kept}", file=sys.stderr)
        return 2
    (args.out / "run.json").write_text(json.dumps(log, indent=2))
    print(json.dumps(log, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
