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
 2. Judge each case with judge/run_daily.py's own functions and publish every judgment into
    its own case book (`book case publish --case ID`), its period the day the case belongs to (its first
    source row), as judge/run_daily.py's reports say (#833). A clause is judged again only when no
    report of this contract, judge pin and pack digest names this conversation Capsule as its
    source, so an interrupted run resumes and a changed pin, source or pack judges afresh.
 3. `book case set seal --payloads none` (or `--payloads selected`, the caller's choice) again: the case books grew, so this seals the new case_bundle
    records and the case_set the Result cites.
 4. Roll up with judge/rollup_day.py's functions into one Result v0 over the whole shelf, then
    point every claim's evidence (`evidence`, `presentation.evidence`) at its case's
    `case_bundle` record and the `case_set`: a Result may not cite a case book's own record
    (evidencebook docs/skills/design/1210-case-set-result.md). No backfill-only coverage_report is
    written: the case books now also hold our judgments, which are not imported records, and a
    Result stating backfill-only over them is refused. The Result also states, as `x-` members (#847): the
    evaluation suite each case's conversation names (`x-evaluation-suite`), for a pack that names a companion
    report, how this Result's (case book, conversation Capsule) members compare with the newest companion
    Result's over the same selection and period (`x-case-set-comparison`), and the human re-grades of its
    judged reports, paired by report digest as calibration claims, or that there are none (`x-human-regrades`).
 5. When the pack declares a calendar view, append the days' `daily_run` and `case` rows (judge/calendar_rows.py's own
    functions, each case on the UTC day its conversation says it happened) and one row per paired re-grade whose label and verdict are both
    met or not_met, on the UTC day it was rated (#862), and build the Result over the dataset plan that
    selects them, so the page draws the calendar. Such a pack gets its calendar or no page (#916): a
    capsulectl that cannot batch-append the rows (`book record append rows`) or pass `--charts` is refused before anything is judged or sealed
    (calendar_rows.preflight), and an older viewer's refusal of the calendar stops the run naming
    capsulectl v0.1.7; run.json's `calendar` reads "drawn" once the page is built. Then `book result build`, `cll checkpoint create`, `disclose --payloads all`, `verify --bundle`
    (must read VALID), the pack's presentation block wired as report.sh does, `book report
    build --holder-checkpoint-key` and `book report coverage` (the third-party check). A pack whose contract
    is published (compiler/contracts/<id>/<version>.json for its contract_ref) has its page built with it
    (`--contract`, a snapshot of the checked bytes, and `--contract-digest`), so the page reads each rule's
    tier as the rollup does (capsule-viewer#1044); that contract, the pack's tiers and this capsulectl's
    `--contract` are checked before step 1 (compiler/published_contracts.py handoff), and a refusal judges
    and seals nothing.

A --spec that is a report-spec/v1 YAML (judge/report_spec.py, e.g. compiler/specs/tau2-airline-no-judge.yaml)
takes the NO-JUDGE path: nothing is judged or published into a case book. Step 1 reads each case's
conversation, judge/report_spec.py's own functions compute every claim from those conversations as one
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

import pathlib as _pl, sys as _sys
_sibling_dirs = ('../compiler', 'judges',)  # code folders this module imports from; one flat import namespace
for _rel in _sibling_dirs:
    _p = str((_pl.Path(__file__).resolve().parent / _rel).resolve())
    if _p not in _sys.path:
        _sys.path.append(_p)

import argparse
import atexit
import base64
import concurrent.futures
import copy
import datetime
import hashlib
import json
import os
import pathlib
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
import threading

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent / "judges"))
REPO_ROOT = pathlib.Path(__file__).resolve().parents[1]
import calendar_rows  # noqa: E402
import published_contracts  # noqa: E402
import calibration_claims  # noqa: E402
import human_rating  # noqa: E402
import report_spec  # noqa: E402
import subject_history  # noqa: E402
import wire_presentation  # noqa: E402
import wording_pack  # noqa: E402
from calibration_summary import URN as CALIBRATION_URN  # noqa: E402
from capsulectl_calls import (EvidenceUnavailable, case_id_of, list_capsules, parse_rfc3339, payload, payloads,  # noqa: E402
                              provenance_mode_of, run, seal_request)
from judge_pin import DEFAULT_JUDGE_TIMEOUT, describe_judge, pin_input as build_pin_input, template_of  # noqa: E402
import pack_approval  # noqa: E402
from result_v0 import CASE_SEPARATOR, _digest_ref, report_title, resolve_contract_ref, TITLE_SEPARATOR  # noqa: E402
from rollup import (RollupError, all_criteria_from_clauses, informational_from_clauses,  # noqa: E402
                    never_out_of_scope_from_clauses)
from rollup_day import (clause_tiers, day_document, granted_out_of_scope, group_reports,  # noqa: E402
                        report_determinations, report_evidence_states, report_gate_records, report_pins, require_pin_for_judged_clauses)
from clause_report import is_clause_report  # noqa: E402
from judgment_names import judge_parameters, name_judgment, rubric_document  # noqa: E402
from run_daily import as_asked, build_report, case_answers, effective_tier, judge_reference_files, valid_verdicts  # noqa: E402
# The shelf reader every script shares; its names stay importable from here.
from case_shelf import (REPORT_ACTION, ShelfCase, _first_source_times, _utc_day, bundle_of,  # noqa: E402,F401
                        case_day, committed_days, judge_pin_digest, read_case, read_shelf, seal_set, shelf_lock)



def default_judge_cmd(repo_root):
    """The default judge command. Its consumers split it with shlex (run_daily.py, judge_pin.py), so the script path
    is quoted: a checkout path with a space stays one argument (#1102)."""
    return shlex.join(["python3", str(pathlib.Path(repo_root) / "judge" / "judges" / "jev_judge.py")])


DEFAULT_JUDGE_CMD = default_judge_cmd(REPO_ROOT)
DEVELOPER = "evidencebook-skills/run-case-set"
# The pack whose Result over the same sessions a report of this pack is compared with (#847, E), kept here
# beside compiler/pack_compile.py's PACK_TITLES convention, not in the pack source (a field there moves every
# judge pin). The EU AI Act report and the airline outcomes report read the same conversations.
COMPANION_REPORTS = {"eu-ai-act-obligations": "airline-support-outcomes"}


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


_SNAPSHOTS = {}
_SNAPSHOT_LOCK = threading.Lock()


def reference_snapshot(files, work):
    """({key: snapshot path}, {key: SHA-256}) for the checked reference files `files` ({"policy",
    "booking_db"} -> path): each read once per run (this process) into a folder of its own under `work`, so every judge and checker call of the run
    reads the very bytes whose digest its reports seal (#850), even if the file in the checkout changes
    mid-run. A file that cannot be read stops the run (EvidenceUnavailable)."""
    memo = (str(pathlib.Path(work).resolve()), tuple(sorted(files.items())))
    with _SNAPSHOT_LOCK:  # --jobs judges cases at once: every case takes the first snapshot, never a second one of a file changed meanwhile
        return _reference_snapshot_locked(memo, files, work)


def _reference_snapshot_locked(memo, files, work):
    if memo not in _SNAPSHOTS:
        # A folder of this run's own: another run given the same --out never writes into it.
        pathlib.Path(work).mkdir(parents=True, exist_ok=True)
        folder = pathlib.Path(tempfile.mkdtemp(prefix="reference-files-", dir=work))
        atexit.register(shutil.rmtree, folder, True)  # the run's own copies go when the run does
        paths, digests = {}, {}
        for key, path in sorted(files.items()):
            try:
                data = pathlib.Path(path).read_bytes()
            except OSError as e:
                raise EvidenceUnavailable(f"cannot read the {key} reference file {path}: {e}") from e
            copy = folder / f"{key}{pathlib.PurePosixPath(path).suffix}"
            copy.write_bytes(data)
            paths[key], digests[key] = str(copy), hashlib.sha256(data).hexdigest()
        _SNAPSHOTS[memo] = (paths, digests)
    return _SNAPSHOTS[memo]


def _request_name(conv_id, clause_id):
    """A request file name of fixed length, one per conversation and clause: cases judged together never share
    a request file, and a long clause id cannot overrun the file system's name limit."""
    return hashlib.sha256(f"{conv_id}\n{clause_id}".encode()).hexdigest()[:32]


def judge_case(ctl, profile, book_case, conv_id, conv, bodies, spec, switches, pin, pin_input, judge_cmd,
               judge_model_id, day, operator, work, root, timeout, developer=DEVELOPER, template=None):
    """Judge the clauses of one case no current report covers and publish each into its case book.
    Returns [(capsule id, report body)] of the new reports. `developer` names the script that seals them
    (judge/run_daily.py passes its skill's). A judged report is a judgment (judge/judgment_names.py): it cites
    the conversation it judged and names the judge as developer, with x-judgment-v1 when the judge publishes its
    instruction `template` object."""
    report_case_id = case_id_of(conv["case"])
    have = current_reports(bodies, spec["contract"], pin, spec.get("pack_source_digest"), report_case_id, conv_id)
    todo = [c for c in spec["clauses"] if c["id"] not in have]
    if not todo:
        return []
    allow_oos = bool(switches.get("out_of_scope_verdict"))
    min_confidence = (spec.get("judge") or {}).get("min_confidence")
    files, digests = reference_snapshot(judge_reference_files(spec, root), work)
    answers, prechecked = case_answers(conv, dict(spec, clauses=todo), switches, root, judge_cmd, judge_model_id,
                                       allow_oos, bool(spec.get("judge_batch")), min_confidence, timeout, files)
    stamp = f"{day}T23:59:59Z"
    new = []
    for clause in todo:
        if clause["id"] not in answers:
            continue  # a tier neither judged nor recomputed
        report = build_report(clause, switches, answers[clause["id"]], spec["contract"], report_case_id, conv_id,
                              pin, day, contract_ref=spec.get("contract_ref"), judge_pin=pin_input,
                              pack_source_digest=spec.get("pack_source_digest"),
                              prechecked=clause["id"] in prechecked, reference_digests=digests)
        request = seal_request(f"urn:evidencebook-skills:evaluation-report:{report_case_id}:{clause['id']}",
                               operator, developer, stamp, report)
        if report.get("epistemic_type") == "semantic_judgment":
            rubric = rubric_document(spec["contract"], clause["id"], report["clause_claim"],
                                     valid_verdicts(as_asked(clause), allow_oos), digests.get("policy"))
            parameters = judge_parameters(template, pin_input, bool(spec.get("judge_batch")))
            name_judgment(request, judge_model_id, report["verdict"], report["rationale"], conv_id, rubric,
                          spec["contract"], parameters, "hosted")
            report = request["payload"]
        capsule_id = publish_into_case(ctl, profile, book_case, request, work,
                                       f"report-{_request_name(conv_id, clause['id'])}")
        new.append((capsule_id, report))
    return new


PAGE_LIMIT_BYTES = 3_000_000  # a page at or above this size is refused (docs/design/sealed-report-size.md, evidencebook#2102)
FETCH_LIMIT_BYTES = (8 << 20) - (128 << 10)  # one record's base64url payload in one 8 MiB reply


def case_verdicts(claims):
    """{report case id: {rule: verdict}} from a Result's claims, whose ids read `<case>::<rule>`."""
    out = {}
    for claim in claims:
        case, sep, rule = claim["id"].partition(CASE_SEPARATOR)
        if sep:
            out.setdefault(case, {})[rule] = claim.get("verdict")
    return out


def _pairs(verdicts, which):
    """The (rule, verdict) pairs a case is an example of: only `not_met` and `met`, never `not_evaluable` or
    `out_of_scope`, which are not shown as an example of either."""
    return {(rule, v) for rule, v in verdicts.items() if v in which}


def example_cases(verdicts, sizes):
    """The cases layer one of a page carries in full: for each rule some case did not meet, one case that failed
    it, and for each rule some case met, one that met it, chosen greedily so one case serves every pair it can
    (docs/design/sealed-report-size.md, "Which cases go on the page"). Each step takes the case covering the most
    uncovered pairs; ties go to the smaller decoded bundle (`sizes`, bytes), then to the case id in byte order.
    Returns the carried case ids in the order taken."""
    covers = {c: _pairs(v, ("not_met", "met")) for c, v in verdicts.items()}
    left = set().union(*covers.values()) if covers else set()
    carried = []
    while left:
        best = min(covers, key=lambda c: (-len(covers[c] & left), sizes.get(c, 0), c.encode()))
        if not covers[best] & left:
            break
        carried.append(best)
        left -= covers[best]
    return carried


def carry_within_budget(verdicts, sizes, base, limit=PAGE_LIMIT_BYTES, cost=None):
    """`example_cases`, kept under `limit`: `base` is the page's size with no case carried and `sizes` each case's
    size on the page. When the greedy cover would reach `limit`, take the `not_met` pairs first (rule order, the
    smallest case that failed the rule, one already carried preferred), then the `met` pairs, adding a case only
    while the page stays under `limit`. `cost` is each case's size on the page when that differs from `sizes`
    (the page's own measure of a case, as publish_report calibrates it); it defaults to `sizes`. Returns (carried case ids,
    [(rule, verdict) pairs with no carried example]). Raises EvidenceUnavailable when `base` alone is `limit` or more: there is no page to build."""
    if base >= limit:
        raise EvidenceUnavailable(f"the page is {base} bytes with no case carried, at or over the {limit}-byte limit")
    cost = sizes if cost is None else cost
    cover = example_cases(verdicts, sizes)
    if base + sum(cost.get(c, 0) for c in cover) < limit:
        return cover, []
    carried, total = [], base
    wanted = [(r, "not_met") for r in sorted({r for v in verdicts.values() for r, x in v.items() if x == "not_met"})]
    wanted += [(r, "met") for r in sorted({r for v in verdicts.values() for r, x in v.items() if x == "met"})]
    for rule, verdict in wanted:
        holders = [c for c, v in verdicts.items() if v.get(rule) == verdict]
        if any(c in carried for c in holders):
            continue
        pick = min(holders, key=lambda c: (sizes.get(c, 0), c.encode()))
        if total + cost.get(pick, 0) < limit:
            carried.append(pick)
            total += cost.get(pick, 0)
    # Left from what was finally carried, not from what was skipped: a case taken for a later rule can serve an
    # earlier one that was skipped for its own cost.
    uncovered = [(r, v) for r, v in wanted if not any(verdicts[c].get(r) == v for c in carried)]
    return carried, uncovered


def measure_cases(bundle, claims):
    """What the first disclose (every case carried) says about each case of a Result's claims: ({report case id:
    [its case_bundle record ids]}, {case: their decoded bundle bytes}, {record id: the length of its payload as the
    bundle holds it}). A claim's case_bundle records are the evidence it cites whose disclosure says
    `case_bundle` (a report-spec claim cites one per case of its group); each payload commitment names a
    bundle in the bundle's `evidencebook/payloads` extension. Raises EvidenceUnavailable on a record whose
    bundle is not carried, which leaves nothing to measure it by."""
    held = ((bundle.get("extensions") or {}).get("evidencebook/payloads")) or {}
    disclosures = bundle.get("disclosures") or {}
    records, decoded, text = {}, {}, {}
    for claim in claims:
        case, sep, _ = claim["id"].partition(CASE_SEPARATOR)
        if not sep:
            continue
        cited = [e["digest"] for e in claim["evidence"]
                 if ((disclosures.get(e["digest"]) or {}).get("agent_input") or {}).get("record_type") == "case_bundle"]
        if not cited and case not in records:
            raise EvidenceUnavailable(f"case {case}: its claims cite no case_bundle record, so it cannot be measured")
        # Every claim of the group counts: claims of one group may cite different bundles.
        for record in cited:
            if record in records.setdefault(case, []):
                continue
            commitments = ((disclosures[record].get("agent_input") or {}).get("payload_commitments")) or []
            if len(commitments) != 1 or commitments[0] not in held:
                raise EvidenceUnavailable(f"case {case}: its case_bundle record {record} carries no sealed bundle in "
                                          "the first disclose, so its size on the page cannot be measured")
            raw = held[commitments[0]]
            records[case].append(record)
            decoded[case] = decoded.get(case, 0) + len(base64.urlsafe_b64decode(raw + "=" * (-len(raw) % 4)))
            text[record] = len(raw)
    return records, decoded, text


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
    final, shelf = read_shelf(ctl, args.profile, args.cases, args.payloads, args.period)
    if not shelf:
        raise EvidenceUnavailable("the shelf selection holds no case books")
    conversations, records = [], {}
    for case in shelf:
        conversations.append((case.conv_id, case.conv, case.day, provenance_mode_of(ctl, args.profile, case.conv_id)))
        records[case.conv_id] = case.record
    return final, records, conversations


def reads_as_report_spec(path):
    """Whether `path` is a report-spec/v1 (no judge) spec: by its content, as judge/report.sh decides, so a spec
    named spec.YAML or with no extension takes the same path; a .yaml/.yml file is one whatever it holds, as before
    (report_spec.load_spec then refuses what is not)."""
    if path.suffix in (".yaml", ".yml"):
        return True
    try:
        import yaml
        spec = yaml.safe_load(path.read_text())
    except Exception:  # unreadable or not YAML: a compiled pack contract is read as JSON below, with its own error
        return False
    return isinstance(spec, dict) and spec.get("spec_version") == "report-spec/v1"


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


def selection_title(spec, cases, total):
    """The title of a report over a whole selection (--cases, no period): the spec's or pack's name, then how
    many conversations it covers. "all" is true of every page that exists: a Result that leaves a selected
    conversation uncited is refused. Never the person's id: a title is shown to whoever the page is handed to."""
    if total == 1:
        said = "1 conversation"
    else:
        said = f"all {total} conversations{'' if cases == 'all' else ' of one person'} in these records"
    name = report_title(spec, "").removesuffix(TITLE_SEPARATOR)
    return f"{name}: {said}"


def build_spec_document(spec, args, final, records, conversations):
    """The no-judge path's step 4: one Result v0 over the whole selection, every claim computed by
    judge/report_spec.py from the conversations (one group, the --date), citing the case_bundle records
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
    if args.title:
        document["view"]["title"] = args.title
    elif args.period_label is None:  # no period asked for
        document["view"]["title"] = selection_title(spec, args.cases, len(records))
    else:
        document["view"]["title"] = report_spec.render_title(spec, args.period_label, group["metrics"])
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
        # The record an unusable value was read from moves with the evidence: the page tells a value
        # this copy leaves out from an unknown one only through a record the claim cites.
        member = claim.get("x-not-evaluable")
        if member and "record" in member:
            if member["record"] in records:
                member["record"] = records[member["record"]]
            else:
                del member["record"]
                member.pop("path", None)
    for requirement in (doc.get("coverage_report") or {}).get("requirements") or []:
        for source in requirement.get("sources") or []:
            source["evidence"] = [_digest_ref(r) for r in bundles_of(
                source.get("evidence"), f"coverage_report {requirement.get('requirement_ref')}")]
    return doc


def run_report_spec(args, work):
    """The no-judge path end to end; returns what main() logs."""
    spec = report_spec.load_spec(args.spec)
    check_spec_reads_a_case_set(spec)
    refuse_unmarkable_card(args, args.card or (spec.get("presentation") or {}).get("card"))
    before_seal = window_now(args.capsulectl, args.profile)
    final, records, conversations = collect_conversations(args.capsulectl, args)
    document, group = build_spec_document(spec, args, final, records, conversations)
    log = {"case_set": final["set"], "cases": len(records), "metrics": group["metrics"],
           **({"not_evaluable": group["not_evaluable"]} if group.get("not_evaluable") else {}),
           **({"out_of_scope": group["out_of_scope"]} if group.get("out_of_scope") else {}),
           "calendar": "none: a report spec declares no calendar view"}
    result = work / "result-v0.json"
    result.write_text(json.dumps(document, indent=2))
    card = args.card or (spec.get("presentation") or {}).get("card") or "outcome"
    log.update(publish_report(args.capsulectl, args, result, None, card, work, args.out / "report.html",
                              window_before_seal=before_seal))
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


def _jobs(text):
    """--jobs: a whole number, 1 or more."""
    try:
        n = int(text)
    except ValueError:
        n = 0
    if n < 1:
        raise argparse.ArgumentTypeError(f"{text!r} is not a whole number of 1 or more (--jobs, $RUN_CASE_SET_JOBS)")
    return n


def collect(ctl, args, spec, work):
    """Steps 1-3: read the shelf, judge what is not judged, seal the set. Returns
    (final seal result, {report case id: case_bundle record id}, all report bodies, the judge pin, its pin
    input, each case's day, how many reports this run sealed). With --reuse-only a case that lacks a current
    report is refused, naming its day, instead of judged."""
    switches = spec.get("switches") or {}
    judge_model_id = effective_model_id(spec, args)
    described = describe_judge(args.judge_cmd, args.judge_timeout)
    pin_input = build_pin_input(spec, REPO_ROOT, judge_model_id, described)
    pin = judge_pin_digest(ctl, pin_input, work)
    require_pin_for_judged_clauses(spec, pin)
    operator = run(ctl, "profile", "show", args.profile)["Operator"]

    first, shelf = read_shelf(ctl, args.profile, args.cases, "none", args.period)
    if not shelf:
        raise EvidenceUnavailable("the shelf selection holds no case books")
    all_bodies, book_case_of, days, sealed, conversations = [], {}, {}, 0, {}
    for case in shelf:
        report_case_id = case_id_of(case.conv["case"])
        if report_case_id in book_case_of:
            raise EvidenceUnavailable(f"two case books are the same case {report_case_id!r}")
        book_case_of[report_case_id] = case.book_case
        conversations[report_case_id] = (case.book_case, case.conv_id, case.conv)
        days[report_case_id] = case.day
        if args.reuse_only:
            have = current_reports(case.bodies, spec["contract"], pin, spec.get("pack_source_digest"),
                                   report_case_id, case.conv_id)
            missing = [c["id"] for c in spec["clauses"]
                       if c["id"] not in have and effective_tier(c, switches) in ("judged", "recomputed")]
            if missing:
                raise EvidenceUnavailable(
                    f"case {case.book_case} (day {case.day}) has no current report for {', '.join(missing)}: "
                    f"--reuse-only judges nothing; run judge/run_daily.py --date {case.day} first")

    # Each report says the day its case belongs to (its first source row), never the run's --date, so the
    # daily run and this script seal the same report for a case (#833).
    template = template_of(described)
    named = {} if template is None else {"template": template}

    def judge(case):
        return judge_case(ctl, args.profile, case.book_case, case.conv_id, case.conv, case.bodies, spec, switches,
                          pin, pin_input, args.judge_cmd, judge_model_id, case.day, operator, work, REPO_ROOT,
                          args.judge_timeout, **named)

    # A case writes only into its own book, so --jobs cases are judged and sealed together (#1080, #817, #830: one
    # `capsulectl book case publish` process per clause report was most of the obligations-report job); the results
    # are taken in the shelf's order, and a failure is raised as the serial run raised it, the first case's first.
    if args.jobs > 1:
        stop = threading.Event()  # a failure, or an interrupt, starts no case that has not begun; a case under way finishes

        def judge_unless_stopped(case):
            if stop.is_set():
                return []
            try:
                return judge(case)
            except BaseException:
                stop.set()
                raise

        pool = concurrent.futures.ThreadPoolExecutor(max_workers=args.jobs)
        try:
            judged = list(pool.map(judge_unless_stopped, shelf))
        except BaseException:
            stop.set()
            raise
        finally:
            pool.shutdown(wait=True, cancel_futures=True)
    else:
        judged = map(judge, shelf)
    for case, new in zip(shelf, judged):
        all_bodies.extend(case.bodies)
        all_bodies.extend(new)
        sealed += len(new)
    final = seal_set(ctl, args.profile, args.cases, args.payloads, args.period)
    records = {cid: next(e["record"] for e in final["cases"] if e["case"] == book) for cid, book in book_case_of.items()}
    return final, records, all_bodies, pin, pin_input, days, sealed, conversations


def add_subject_history(document, spec, args, conversations):
    """The pack's `x-<pack>` subject_history member (judge/subject_history.py) for the cases the Result
    states, with the handle key of the tier the build was given: the operator's own copy keys it per pack, a
    copy for someone else per share (evidencebook-skills#950).
    main() reads the salt from --subject-salt-file (subject_history.read_subject_args); nothing written holds its
    bytes. Case ids stay as they are (Sherlock2, #950:
    copies of one report are linkable through their shared records; the handle never carries across shares)."""
    if args.subject_tier is None:
        return document
    cited = sorted({c["id"].split(CASE_SEPARATOR)[0] for c in document["claims"]})
    messages = {}
    for case in cited:
        body = conversations[case][2]
        found = ((body or {}).get("agent_interaction") or {}).get("messages")
        if not isinstance(found, list):
            raise EvidenceUnavailable(f"case {case!r}: its conversation carries no agent_interaction.messages, so "
                                      "its subject-history entry cannot be built")
        messages[case] = found
    pack_id = resolve_contract_ref(spec).rpartition("@")[0]
    member = subject_history.build_subject_history(
        pack_id, args.subject_tier, messages, None, args.subject_salt, known_cases=set(conversations),
        share_id=args.subject_share_id)
    document = copy.deepcopy(document)
    document.setdefault(subject_history.extension_name(pack_id), {}).update(member)
    return document


def build_document(spec, args, final, records, bodies, pin, pin_input):
    """Step 4: one Result v0 over the whole shelf, citing the case_bundle records and the case_set. Returns
    (document, skipped cases, {claim id: the clause-report capsule id it rolls up}): the claims cite case_bundle
    records, so which report each rests on is said here, before that evidence is rewritten."""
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
        gate_records=report_gate_records(bodies, {c["id"] for c in spec["clauses"] if c.get("applies_if")}),
        evidence_states=report_evidence_states(bodies),
        # Only a judged claim whose report carries this pin may state it (rollup_day.day_document).
        judge_pin=(pin, pin_input) if pin else None, pinned_reports=report_pins(bodies, pin))
    if document is None:
        raise EvidenceUnavailable(f"no case rolls up: {json.dumps(skipped)}")
    document["view"]["title"] = args.title or (selection_title(spec, args.cases, len(records))
                                               if args.period_label is None else report_title(spec, args.period_label))
    # The case bundles are sealed headers-only, so the clause reports (which carry the judge pin) are not on
    # the page: each judged claim states the pin itself, as result_v0 does, and a recomputed claim states
    # none (no model produced its verdict). The viewer's mock marker can read it from here.
    for claim in document["claims"]:
        if claim.get("tier") == "judged":
            claim["x-judge-pin"] = {**claim.get("x-judge-pin", {}), "pin_digest": pin, "pin": dict(pin_input)}
    report_of = {f"{case}{CASE_SEPARATOR}{clause}": cap
                 for case, clauses in by_case.items() for clause, (_, cap, _) in clauses.items()}
    report_of = {c["id"]: report_of[c["id"]] for c in document["claims"] if c["id"] in report_of}
    return (cite_case_bundles(document, {c: r for c, r in records.items() if c in by_case}, final["set"]), skipped,
            report_of)


_SUITE_NAME = re.compile(r"[A-Za-z0-9][A-Za-z0-9._-]{0,63}")
_SUITE_REVISION = re.compile(r"[0-9a-f]{7,64}")
_SUITE_REVISION_FROM = {"results file info.git_commit"}


def _suite_identity(suite):
    """Only the suite's name, revision and where the revision was read, each from a closed shape: a sealed
    conversation's other provenance never reaches the Result, whatever a producer put beside them
    (a page sealed with `--payloads none` withholds the conversation). None when no well-formed name."""
    if not isinstance(suite, dict) or not isinstance(suite.get("name"), str) or not _SUITE_NAME.fullmatch(suite["name"]):
        return None
    out = {"name": suite["name"]}
    revision, source = suite.get("revision"), suite.get("revision_from")
    if (isinstance(revision, str) and _SUITE_REVISION.fullmatch(revision) and isinstance(source, str)
            and source in _SUITE_REVISION_FROM):
        out.update(revision=revision, revision_from=source)
    return out


def suite_statement(conversations, cited_cases):
    """B (#847): the evaluation suite each cited case's sealed conversation names (`provenance.suite`, the
    suite and its revision as the benchmark runner recorded it, examples/quickstart/tau2_reader.py), with how
    many cases name each, and how many name none. Never one suite for a mixed or partly unstated set."""
    counts, unstated = {}, 0
    for case in sorted(cited_cases):
        suite = _suite_identity(((conversations[case][2] or {}).get("provenance") or {}).get("suite"))
        if suite is None:
            unstated += 1
            continue
        key = json.dumps(suite, sort_keys=True)
        counts[key] = counts.get(key, 0) + 1
    return {"suites": [{**json.loads(k), "cases": n} for k, n in sorted(counts.items())], "cases_not_stating": unstated,
            "read_from": "each cited case's conversation Capsule, provenance.suite"}


def list_records(ctl, profile):
    """(log id, every record of the profile's current window in log order, with its record_type): `cll list
    --all`. A windowed store lists its newest window only (evidencebook report/go/internal/book/window.go)."""
    entries, after, log_id = [], 0, None
    while True:
        page = run(ctl, "cll", "list", "--profile", profile, "--all", "--after", str(after), "--limit", "1000")
        log_id = page.get("log_id", log_id)
        batch = page.get("entries") or []
        if not batch:
            return log_id, entries
        entries.extend(batch)
        after = page["next_after"]


def _statements(bundle):
    """{record id: (record_type, statement)} of a disclosed bundle's records."""
    out = {}
    for record_id, disclosed in (bundle.get("disclosures") or {}).items():
        statement = ((disclosed or {}).get("agent_input") or {}).get("statement")
        if isinstance(statement, dict):
            out[record_id] = ((disclosed["agent_input"].get("record_type")), statement)
    return out


def member_there(book, bundle, ours):
    """This run's member of `book` as the other Result's sealed case bundle holds it: (book, our conversation
    Capsule) when that bundle's records hold it, else (book, None). A case book holds one conversation (the
    shelf reader refuses a book with two), so our conversation in their sealed bundle is their conversation;
    a Tier B Capsule or any other record beside it changes nothing. A book this run does not have is (book, None)."""
    held = {r.get("capsule_id") for r in bundle.get("records") or []}
    return (book, ours if ours is not None and ours in held else None)


def compare_members(here, there):
    """The comparison of two Results' (case book, conversation Capsule) members: `same_members` only when the
    two sets are equal; the books on one side only are named, and a book on both sides whose conversation
    differs, or could not be found in the other's sealed bundle, is on neither list but named apart."""
    here, there = set(here), set(there)
    books_here, books_there = {b for b, _ in here}, {b for b, _ in there}
    return {"members": {"here": len(here), "there": len(there), "in_both": len(here & there)},
            "same_members": here == there,
            "only_here": sorted(books_here - books_there), "only_there": sorted(books_there - books_here),
            "conversation_differs": sorted(b for b in books_here & books_there
                                           if {c for x, c in here if x == b} != {c for x, c in there if x == b})}


def companion_comparison(ctl, args, spec, members, work):
    """E (#847): this Result's (case book, conversation Capsule) members against those of the newest Result of
    the companion pack (COMPANION_REPORTS) over the same `all` selection and period, read from the book's sealed
    records: that Result, its case_set and its case_bundles (`disclose --payloads selected --closure-depth 1`,
    which appends one disclosure record per Result read), then each case_bundle's sealed bundle. Results are read
    newest first until one matches. Each keeps its own case_set seal. None when the pack names no companion."""
    companion = COMPANION_REPORTS.get(spec["contract"].split("/")[0])
    if companion is None:
        return None
    if args.cases != "all":
        return {"companion_pack": companion, "result": None,
                "note": "not compared: this run selects one person's cases, and a comparison is made over the whole shelf"}
    log_id, entries = list_records(ctl, args.profile)
    searched = {"log": log_id, "scope": "the newest window of this log that the book holds"}
    period = {"from": args.period[0], "to": args.period[1]} if args.period else None
    read, unreadable = 0, []
    for entry in sorted((e for e in entries if e.get("record_type") == "evidence_result"),
                        key=lambda e: -e["sequence"]):
        path = work / f"companion-{entry['record_id'][:16]}.json"
        path.unlink(missing_ok=True)
        try:
            run(ctl, "disclose", "--profile", args.profile, "--root", entry["record_id"], "--payloads", "selected",
                "--closure-depth", "1", "--out", str(path))
            statements = _statements(json.loads(path.read_text()))
        except (EvidenceUnavailable, OSError, ValueError):
            # One Result this book cannot disclose (over the size limit, say) never stops this report: it is
            # named, and the comparison says it is incomplete unless a newer match is found first.
            unreadable.append(entry["record_id"])
            continue
        finally:
            path.unlink(missing_ok=True)
        read += 1
        kind, result = statements.get(entry["record_id"], (None, None))
        if kind != "evidence_result":
            unreadable.append(entry["record_id"])
            continue
        claims = [c for c in result.get("claims") or [] if c.get("type") in (None, "requirement")]
        if not claims or {c.get("contract_ref", "").rpartition("@")[0] for c in claims} != {companion}:
            continue
        cited = {e.get("digest") for c in claims for e in c.get("evidence") or []}
        sets = [(rid, st) for rid, (k, st) in statements.items() if k == "case_set" and rid in cited]
        if len(sets) != 1:
            continue
        set_id, case_set = sets[0]
        selection = case_set.get("selection") or {}
        if selection.get("kind") != "all" or (selection.get("period") or None) != period:
            continue
        ours = dict(members)
        try:
            there = [member_there(case["case"], bundle_of(ctl, args.profile, case["record"]), ours.get(case["case"]))
                     for case in case_set.get("cases") or [] if case.get("record") in cited]
        except (EvidenceUnavailable, OSError, ValueError):
            unreadable.append(entry["record_id"])
            continue
        # Newer Results that could not be read are named: the bound one is the newest match among those read.
        return {"companion_pack": companion, "searched": searched, "result": entry["record_id"],
                "contract_ref": claims[0]["contract_ref"], "case_set": set_id, "period": period,
                "results_unreadable": unreadable, **compare_members(members, there)}
    return {"companion_pack": companion, "searched": searched, "result": None, "results_read": read,
            "results_unreadable": unreadable,
            "note": (f"no Result of {companion} over this selection and period in the searched window"
                     + (f"; {len(unreadable)} Result(s) could not be read, so the search is incomplete" if unreadable else ""))}


def human_regrades(ctl, args, spec, document, report_of, pin, days):
    """F (#847), the producer side: the week's calibration summaries of this contract and judge pin and the
    human ratings in the profile's own book (judge/run_weekly.py seals them there), cited as calibration
    claims (judge/calibration_claims.py) where a rating's `case.digest` is a clause report a claim of this
    Result rolls up, so each pairs with that claim (the judge's verdict) by report digest; ratings of other
    reports are not cited. Appends the claims to `document` and returns (the `x-human-regrades` statement: its
    state (`none`, `sampled_none_rated`, `rated`), the pairs, the summaries, and how many ratings of this
    Result's reports no cited summary carries; each distinct (report, rating capsule id, rating body) pair,
    which the calendar's adjudication rows are made from (#862))."""
    # Only what the profile sealed itself (`own_capsule`), never a Capsule published into its book (#858), and
    # in log order, so the week's newest summary stands for it (calibration_records).
    own = [e["capsule_id"] for e in list_capsules(ctl, args.profile) if e.get("record_type") == "own_capsule"]
    bodies = list(zip(own, payloads(ctl, args.profile, own)))
    log_id = run(ctl, "cll", "list", "--profile", args.profile, "--limit", "1").get("log_id")
    records = calibration_claims.calibration_records(bodies, f"{CALIBRATION_URN}:{spec['contract']}:", pin)
    claim_of = {report: claim for claim, report in report_of.items()}
    first = datetime.date.fromisoformat(args.period[0] if args.period else min(days.values()))
    last = datetime.date.fromisoformat(args.period[1] if args.period else max(days.values()))
    before = len(document["claims"])
    if document["claims"]:
        calibration_claims.add_calibration_claims(document, records, first, last, cited=set(claim_of))
    added = document["claims"][before:]
    rating_of = {r["capsule_id"]: r for r in records["ratings"]}
    body_of = dict(bodies)
    pairs, summaries = [], []
    for claim in added:
        digests = [e["digest"] for e in claim["evidence"]]
        summaries.append(digests[0])
        for rating in digests[1:]:
            report = rating_of[rating]["case_digest"]
            pairs.append({"claim": claim_of[report], "report": report, "rating": rating,
                          "week": rating_of[rating]["week"], "calibration_claim": claim["id"]})
    paired = {p["rating"] for p in pairs}
    unpaired = sum(1 for r in records["ratings"] if r["case_digest"] in claim_of and r["capsule_id"] not in paired)
    state = ("rated" if pairs else "rated_awaiting_summary" if unpaired else "sampled_none_rated" if added
             else "none")
    statement = {"state": state, "searched": {"log": log_id, "scope": "the newest window of this log that the book holds"},
                 "pairs": sorted(pairs, key=lambda p: (p["claim"], p["rating"])),
                 "summaries": summaries, "unpaired_ratings": unpaired,
                 "note": {"none": "No blind re-grade of this Result's judged reports is in the searched window.",
                          "sampled_none_rated": "A week's re-grades were summarized; none is of this Result's judged "
                                                "reports in the searched window.",
                          "rated_awaiting_summary": "Re-grades of this Result's judged reports are in the searched window, "
                                                    "but no calibration summary of their week carries them yet.",
                          "rated": "Each pair is a judged claim and the designated rater's blind re-grade of the report it rests on."}[state]}
    return statement, [(report, rating, body_of[rating]) for report, rating in sorted({(p["report"], p["rating"]) for p in pairs})]


def adjudication_rows(pairs, verdict_of, first_day, last_day):
    """The calendar's `adjudication` rows of the paired re-grades (#862) and what was left out: one row per
    (report, rating capsule id, rating body) of `pairs` (human_regrades), dated by the rating's rated_at, with
    no agreement (capsulectl works it out from the two capsules, evidencebook#1283). A pair has a row only
    when the rating's label and the judged report's verdict (`verdict_of`: judged report capsule id -> its
    verdict; a recomputed report is not a judge's output and has none) are both met or not_met, the pairs
    `capsulectl calibration summarize` scores (capsule-cli judge/judge.go) and the only ones `book record append adjudication` seals:
    any other is neither agreement nor disagreement (`left_out`). A rating whose rated_at falls on a UTC day
    outside [first_day, last_day] is not in this calendar's window and is not appended (`outside_window`)."""
    rows, counts = [], {"left_out": 0, "outside_window": 0}
    for report, rating, body in pairs:
        if body.get("label") not in human_rating.COUNTED or verdict_of.get(report) not in human_rating.COUNTED:
            counts["left_out"] += 1
            continue
        at = body.get("rated_at")
        try:
            when = parse_rfc3339(at)
            if when.tzinfo is None:  # RFC 3339 always states an offset; a bare time would be read as local
                raise ValueError("no UTC offset")
            day = when.astimezone(datetime.timezone.utc).date()
        except (AttributeError, ValueError, OverflowError) as e:  # OverflowError: a time UTC cannot hold
            raise EvidenceUnavailable(f"the rating {rating} states no RFC 3339 rated_at ({at!r}), so its re-grade "
                                      "cannot be put on the calendar") from e
        if not first_day <= day.isoformat() <= last_day:
            counts["outside_window"] += 1
            continue
        rows.append((calendar_rows.ADJUDICATION, at, {"report_digest": report, "rating_capsule_id": rating}))
    return rows, counts


def calendar(ctl, args, spec, claims, days, work, set_id, regrades, verdict_of, decl):
    """The calendar's rows and the dataset plan the Result is built over (judge/calendar_rows.py's own
    functions): each case's rows are dated by the day its conversation says, so the calendar shows the days
    the cases happened on and "not run" between them, and each countable re-grade of a judged report in the
    window (`regrades`, from human_regrades; adjudication_rows) is a row on the day it was rated (#862).
    `claims` are the case claims only: a calibration claim names no case, so it never enters the per-day rows.
    `decl` is calendar_rows.preflight's answer, read before anything was sealed.
    Returns (the plan's path, or None when the pack declares no calendar view; what run.json's `calendar` says
    until the page is built; its `adjudication_rows`). A pack that declares one gets its plan or the run stops
    (EvidenceUnavailable, #916)."""
    if decl is None:
        return None, "none: the pack declares no calendar view", None
    _, good = decl
    contract_ref = resolve_contract_ref(spec)
    informational = informational_from_clauses(spec["clauses"])
    by_day = {}
    for claim in claims:
        by_day.setdefault(days[claim["id"].split(CASE_SEPARATOR)[0]], []).append(claim)
    # The calendar spans the whole period when one is given, so its empty days read "not run".
    period = args.period or ()
    first_day, last_day = min([*by_day, *period[:1]]), max([*by_day, *period[1:]])
    rows = [(kind, f"{day}T00:00:00Z", statement) for day in sorted(by_day)
            for kind, _, statement in calendar_rows.day_rows(day, {"claims": by_day[day]}, good, informational)]
    regrade_rows, counts = adjudication_rows(regrades, verdict_of, first_day, last_day)
    rows += regrade_rows
    # Rows are tagged with the case set AND a digest of the rows themselves, so the plan selects exactly this
    # run's rows: another selection, another judge pin's verdicts, a case judged otherwise or other re-grades in
    # the same book (the case set can be the same when nothing new was published) never enter this calendar.
    # Dated at the day's start, never its end: capsulectl refuses a row dated in the future, and a case of today
    # is judged before today ends. The same day and verdict give the same row on a re-run.
    pack = calendar_rows.rows_tag(contract_ref, rows, set_id)
    appended = calendar_rows.append_rows(ctl, args.profile, rows, pack)
    regrade_appends = [a for a, row in zip(appended, rows) if row[0] == calendar_rows.ADJUDICATION]
    counts["appended"] = sum(1 for a in regrade_appends if not a.get("already_recorded"))
    counts["already_recorded"] = len(regrade_appends) - counts["appended"]
    # The plan reads one book, the profile's current one. The tag digests the whole case-set id, which names the
    # window the set was sealed in, so a run after a roll seals its rows afresh; a row still held in another book
    # means the window rolled during this run, and the run stops rather than build a calendar missing that row.
    book_id, through_seq, elsewhere = calendar_rows.plan_book(calendar_rows.current_book(ctl, args.profile),
                                                              appended)
    if elsewhere or book_id is None:
        raise EvidenceUnavailable(
            f"{elsewhere} of this run's {len(appended)} calendar row(s) are held in another book than the profile's "
            "current one (the window rolled during this run), and the calendar's plan reads one book; no Result "
            "and no page were built. Rerun judge/run_case_set.py: it seals the case set and its rows again in "
            "the current window")
    plan = calendar_rows.dataset_plan(book_id, through_seq, first_day, last_day, contract_ref, pack)
    path = work / "calendar-plan.json"
    path.write_text(json.dumps(plan, indent=2))
    return path, "rows appended", counts


def pack_page(args, spec_path):
    """The pack's presentation file and the card its wording pack selects: (presentation path or None, card).
    Fills args.wording and args.wording_digest with the pack's own wording pack unless one was given, and
    refuses a presentation or wording that cannot build the page. Called before anything is judged."""
    candidate = pathlib.Path(str(spec_path).replace("compiled.json", "presentation.json"))
    if candidate == spec_path or not candidate.is_file():
        return None, args.card
    try:
        wire_presentation.check_presentation(json.loads(candidate.read_text()))
        if args.wording is None:
            args.wording, args.wording_digest = wire_presentation.default_wording(candidate)
        card = wire_presentation.page_card(candidate, args.wording, args.wording_digest, args.capsulectl)
    except (OSError, json.JSONDecodeError, wire_presentation.WireError) as e:
        raise EvidenceUnavailable(f"the pack's page cannot be built from {candidate}: {e}") from e
    return candidate, args.card or card


def wire(args, spec_path, document, work):
    """Write the Result and say what its page is built with (report.sh's way).
    Returns (result path, presentation path or None, card)."""
    result = work / "result-v0.json"
    result.write_text(json.dumps(document, indent=2))
    return (result, *pack_page(args, spec_path))


# capsulectl's refusals of a Result that cites, or a calendar plan that reads, what the book `book result build`
# writes into does not hold: evidencebook report/go/internal/book/resultbuild.go (resolveResultCitations),
# resultplan.go (the plan's book; it names the book written into), and the calibration gate the build runs
# (agent-action-capsule go/evidenceresult/rules.go).
_OTHER_BOOK_REFUSALS = (
    re.compile(r"cites \S+ as .+?, which is not in this book \(neither a published capsule nor a record id\)"),
    re.compile(r'--plan reads book "[^"]*", but this profile\'s book is "(?P<book>[^"]*)"'),
    # An older capsulectl prints the gate's finding; a newer one counts findings, and says this line when all
    # of them are a missing record (report/go/internal/book/resultrecords.go missingRecordRefusal).
    re.compile(r"cites \S+, which names no record among the records supplied"),
    re.compile(r"the Result does not cross-check: \d+ claim\(s\) cite a record that is not in this book "
               r"\(claims\[\d+\](?:, claims\[\d+\])*(?: and \d+ more)?\)\Z"),
)


# An older capsulectl lists the gate's findings on one line. A missing record, and the summary a claim then lacks,
# are what a window roll explains; any other finding beside them is not.
_CROSS_CHECK = "the Result does not cross-check: "
_MISSING_FINDING = re.compile(r"(claims\[\d+\])(?: cites [0-9a-f.]+, which|\.close\.close_ref) names no record among "
                              r"the records supplied; its (?:kind cannot be read|state cannot be recomputed)")
_NO_SUMMARY_FINDING = re.compile(r"(claims\[\d+\]) cites 0 calibration-summary/v1 record\(s\); "
                                 r"a calibration claim cites exactly one")


def _other_finding(line):
    """Whether an older capsulectl's finding list holds one that a missing record does not explain."""
    _, listed, findings = line.partition(_CROSS_CHECK)
    missing = set(_MISSING_FINDING.findall(findings))
    if not listed or not missing:
        return False
    rest = _NO_SUMMARY_FINDING.sub(lambda m: "" if m[1] in missing else m[0], _MISSING_FINDING.sub("", findings))
    return rest.strip("; ") != ""


# A file the build could not read is never one of those refusals, whatever its path spells: a diagnostic that
# starts as capsule-cli's InputFileError (cli/seal.go) or as Go's open error does.
_FILE_ERROR = re.compile(r"(?:input file not found: |cannot read input file: |(?:--[\w-]+: )?open \S)")


def _diagnostics(message):
    """capsulectl's error lines in `message`, each without the `<name>: ` capsulectl puts before it (capsule-cli
    cli/narration.go exitTo) and the first without capsulectl_calls.run's `capsulectl ... exited N: `."""
    text = re.sub(r"\Acapsulectl .*? exited -?\d+: ", "", message)
    return [re.sub(r"\A[\w.-]+: ", "", line) for line in text.splitlines()]


def other_book_refusal(message):
    """(whether `message` holds one of capsulectl's refusals above, the book the build wrote into when the
    refusal names it, else None). A file error anywhere means it does not."""
    lines = _diagnostics(message)
    if any(_FILE_ERROR.match(line) for line in lines):
        return False, None
    if any(_other_finding(line) for line in lines):
        return False, None
    for line in lines:
        for pattern in _OTHER_BOOK_REFUSALS:
            found = pattern.search(line)
            if found:
                return True, found.groupdict().get("book")
    return False, None


def window_now(ctl, profile):
    """The profile's newest window (calendar_rows.current_book), or None when the store has none or it cannot be
    read: this read only names a window roll (#864), so it never stops a run that would otherwise go on."""
    try:
        return calendar_rows.current_book(ctl, profile)
    except (EvidenceUnavailable, OSError):
        return None


def refuse_unmarkable_card(args, card):
    """--demo on a card that cannot show the mark stops the run where the card is first known. `report build`
    refuses every other page that cannot show it."""
    if getattr(args, "demo", False) and card not in (None, "outcome"):
        raise EvidenceUnavailable("This page cannot show the sample-data mark: only an Outcomes page over a case set "
                                  "with conversations does. Nothing was built.")


def publish_report(ctl, args, result_path, presentation, card, work, out, plan=None, window_before_seal=None,
                   contract_args=()):
    """Step 5: Result, checkpoint, one bundle, its check, the page, the third-party check. `window_before_seal` is
    the profile's newest window read just before the case set was sealed (window_now), if any. `contract_args`
    are the `book report build` flags of the pack's published contract (contract_handoff), given to every
    build of the page."""
    refuse_unmarkable_card(args, card)
    sealed = work / "result-sealed.json"
    # capsulectl will not write over a file an earlier run left (`disclose` and `report build` refuse with
    # an unreadable "operation failed"), so each output of this run starts from none.
    for name in ("result-sealed.json", "bundle.json", "bundle-wired.json", "report.html"):
        (work / name).unlink(missing_ok=True)
    try:
        built = run(ctl, "book", "result", "build", "--profile", args.profile, "--result", str(result_path),
                    "--out", str(sealed), *(["--plan", str(plan)] if plan else []))
    except EvidenceUnavailable as e:
        # The build writes into the current window and resolves the Result's citations and its plan there only.
        # When the window rolled since the seal, by any write or by the build's own first write (a writing open
        # opens the current window, evidencebook report/go/internal/book/window.go), what the run sealed and read
        # is in an earlier window's book: name that, so the operator reruns (#864). The window read before the
        # seal is the earliest the set can be in (windows only move forward). Any other failure is raised as it was.
        refused, built_in = other_book_refusal(str(e))
        now = (built_in or window_now(ctl, args.profile)) if refused and window_before_seal else None
        if now is None or now == window_before_seal:
            raise
        # Only the plan refusal names the book the build wrote into; otherwise the window read after the refusal
        # is the newest seen, which another write may have moved on again.
        where = (f"`book result build` wrote into {now}" if built_in else
                 f"after `book result build` refused, the newest window is {now}")
        raise EvidenceUnavailable(
            f"the store's window rolled during this run: it was {window_before_seal} before the case set was sealed, "
            f"and {where}; the build's book does not hold the case set and the records this run read in an earlier "
            f"window, so this run built no Result and no page. Rerun judge/run_case_set.py: it seals the case set "
            f"again in the current window. capsulectl said: {e}") from e
    record_id = built.get("record_id")
    if not record_id:
        raise EvidenceUnavailable("book result build printed no record_id")
    run(ctl, "cll", "checkpoint", "create", "--profile", args.profile)
    claims = json.loads(result_path.read_text()).get("claims") or []
    title_file = work / "presentation-title.json"
    title_file.write_text(json.dumps({"title": json.loads(result_path.read_text())["view"]["title"]}))
    out.parent.mkdir(parents=True, exist_ok=True)
    # The pack's chart views (calendar, by-period) are drawn from the dataset the plan seals, and only when the
    # build is given them: `book report build --charts`. Without a plan there is no dataset to draw from.
    charts = []
    if plan is not None:
        try:
            written = calendar_rows.write_charts(args.spec, work / "charts.json")
        except OSError as e:
            raise EvidenceUnavailable(f"the pack's chart views could not be written ({e}), so the page would have no "
                                      "calendar; no page was written") from e
        if not written:
            raise EvidenceUnavailable("the calendar's rows were planned but the pack's chart views could not be "
                                      "written, so the page would have no calendar; no page was written")
        charts = ["--charts", str(work / "charts.json")]
    wording = ["--wording", str(args.wording), "--wording-digest", args.wording_digest] if args.wording else []
    endpoint = getattr(args, "fetch_endpoint", None)
    fetch = ["--fetch-endpoint", endpoint] if endpoint else []

    def make(withheld=(), seal=None):
        """One bundle (the case bundles of the records in `withheld` left out, named as withheld) and the page
        built from it, in the run directory. The page reaches --out only once it is built (and, with --seal, once
        `report check` says it is the page the book sealed, as report.sh --seal does): an earlier page at --out
        stays until then, so a run that stops early leaves the previous page, never a half-made one.
        `seal` defaults to --seal; the carry flow builds unsealed while it measures and seals only the final page.
        Returns (bundle path, page path, `book report build`'s answer)."""
        seal = args.seal if seal is None else seal
        bundle = work / "bundle.json"
        built = work / "report.html"
        for path in (bundle, work / "bundle-wired.json", built):
            path.unlink(missing_ok=True)
        run(ctl, "disclose", "--profile", args.profile, "--root", record_id,
            "--payloads", "selected" if getattr(args, "carry", "all") == "examples" else "all", "--closure-depth", "2",
            *(a for r in withheld for a in ("--withhold-payload", r)), "--out", str(bundle))
        verified = run(ctl, "verify", "--profile", args.profile, "--bundle", str(bundle))
        if (verified or {}).get("verdict") != "VALID":
            raise EvidenceUnavailable(f"verify --bundle did not read VALID: {json.dumps(verified)[:300]}")
        if presentation is not None:
            wired = work / "bundle-wired.json"
            done = subprocess.run([sys.executable, str(REPO_ROOT / "compiler" / "wire_presentation.py"),
                                   "--bundle", str(bundle), "--presentation", str(presentation),
                                   "--out", str(wired)], capture_output=True, text=True)
            if done.returncode != 0:
                raise EvidenceUnavailable(f"could not wire {presentation} into the bundle: {done.stderr.strip()}")
            bundle = wired
        # Only the sealing build names the profile: `report build` refuses to leave a case off that its book
        # shows nobody could fetch, and a measuring build leaves cases off that the final page carries. The
        # check below refuses the final page's own left-off cases.
        sealing = ["--profile", args.profile] if seal else []
        try:
            page = run(ctl, "book", "report", "build", *sealing, "--bundle", str(bundle),
                       "--card", card, "--presentation", str(title_file),
                       "--holder-checkpoint-key", args.holder_checkpoint_key, "--out", str(built), *wording,
                       *contract_args, *charts, *fetch, *(["--seal"] if seal else []),
                       *(["--demo"] if getattr(args, "demo", False) else []))
        except EvidenceUnavailable as e:
            # An older viewer's refusal of the calendar (a week or open month before capsule-viewer#819, an empty
            # lane before evidencebook#1226) stops the run and names the release that draws it; it is never rebuilt
            # without the calendar (#916). Any other refusal stops it as it was.
            built.unlink(missing_ok=True)
            stop = calendar_rows.old_viewer_refusal(str(e)) if charts else None
            if stop is None:
                raise
            raise EvidenceUnavailable(f"{stop}. capsulectl said: {e}") from e
        return bundle, built, page

    carried_note = {}
    if getattr(args, "carry", "all") == "examples":
        # Layer one of the page: the example cases in full, every other case named and fetched by Evidence Request
        # (docs/design/sealed-report-size.md). The first disclose carries every case so each can be measured; the
        # page is then built with the examples only, and checked against the limit as built.
        measured = work / "bundle-measure.json"
        measured.unlink(missing_ok=True)
        run(ctl, "disclose", "--profile", args.profile, "--root", record_id, "--payloads", "selected",
            "--closure-depth", "2", "--out", str(measured))
        records, decoded, text = measure_cases(json.loads(measured.read_text()), claims)
        measured.unlink(missing_ok=True)
        verdicts = case_verdicts(claims)
        every = [r for rs in records.values() for r in dict.fromkeys(rs)]

        def withheld_for(carried_cases):
            kept = {r for c in carried_cases for r in records[c]}  # a record two cases share stays if either is carried
            return [r for r in every if r not in kept]

        # The base page (no case carried) is what the limit leaves for the cases; a case's share is its payload
        # text scaled by what the first page with the examples measures per byte, so the page's own size, not an
        # estimate of a packing the viewer may not do, decides.
        bundle, built, page = make(withheld_for([]), seal=False)
        base = built.stat().st_size
        if base >= PAGE_LIMIT_BYTES:
            built.unlink(missing_ok=True)
            raise EvidenceUnavailable(f"the page is {base} bytes with no case carried, at or over the "
                                      f"{PAGE_LIMIT_BYTES}-byte limit; it is not handed over")
        carried = example_cases(verdicts, decoded)
        uncovered = []
        for attempt in (1, 2):
            bundle, built, page = make(withheld_for(carried), seal=False)
            size = built.stat().st_size
            if size < PAGE_LIMIT_BYTES:
                break
            if attempt == 2:
                built.unlink(missing_ok=True)
                raise EvidenceUnavailable(
                    f"the page is {size} bytes with the examples {sorted(carried)} carried, at or over the "
                    f"{PAGE_LIMIT_BYTES}-byte limit; it is not handed over")
            # A record two cases hold is on the page once, so it counts once in what the carried cases add; each
            # case is charged the whole of its records, since a case carried alone brings them all.
            held = sum(text[r] for r in {r for c in carried for r in records[c]})
            per_byte = (size - base) / held if held else 1.0
            cost = {c: int(sum(text[r] for r in rs) * per_byte) + 1 for c, rs in records.items()}
            carried, uncovered = carry_within_budget(verdicts, decoded, base, limit=PAGE_LIMIT_BYTES, cost=cost)
        # Each case_bundle record left off the page is fetched in one Evidence Request reply, which has a size
        # limit (docs/design/er-case-bundle-responder.md, Size); a larger one could never be fetched.
        left_out = set(withheld_for(carried))
        over = sorted(c for c, rs in records.items() if any(r in left_out and text[r] > FETCH_LIMIT_BYTES for r in rs))
        if over:
            built.unlink(missing_ok=True)
            raise EvidenceUnavailable(f"the cases {over} are left off the page but are over the limit of one fetch "
                                      "reply; the page is not handed over")
        if args.seal:
            # Sealing writes the page's digest into the book, so only the page that is handed over is sealed;
            # the sealed page is measured again, as the limit applies to the page as handed over.
            bundle, built, page = make(withheld_for(carried), seal=True)
            size = built.stat().st_size
            if size >= PAGE_LIMIT_BYTES:
                built.unlink(missing_ok=True)
                raise EvidenceUnavailable(f"the sealed page is {size} bytes, at or over the {PAGE_LIMIT_BYTES}-byte "
                                          "limit; it is not handed over")
        carried_note = {"carry": "examples", "cases": len(records), "carried": sorted(carried),
                        "examples_not_carried": [{"rule": r, "verdict": v} for r, v in uncovered],
                        "page_bytes": size}
    else:
        bundle, built, page = make()
    if args.seal:
        checked = run(ctl, "book", "report", "check", "--profile", args.profile, "--page", str(built), check=False)
        if (checked or {}).get("page") != "match" or checked.get("bundle_verification", checked.get("verification")) != "VALID":  # releases up to 0.45.0 print `verification`
            raise EvidenceUnavailable(f"report check did not match (page and verification: "
                                      f"{json.dumps(checked)[:300]}); the page is not handed over, it stays in {built}")
    built.replace(out)
    coverage = run(ctl, "book", "report", "coverage", "--bundle", str(bundle),
                   "--holder-checkpoint-key", args.holder_checkpoint_key)
    return {"result_record": record_id, "bundle": str(bundle), "page_of_this_run": str(out),
            "report_build": page, "coverage": coverage, **carried_note}


def contract_handoff(args, spec, work):
    """The pack's published contract for the page build (compiler/published_contracts.py handoff), checked
    before anything is judged or sealed: {"args", "contract_ref", "sha256", "notice"}. A refusal is
    EvidenceUnavailable, so the run writes nothing to the book and run.json says why."""
    try:
        handed = published_contracts.handoff(spec, args.capsulectl, work)
    except (published_contracts.PublishedContractError, KeyError, TypeError) as e:
        raise EvidenceUnavailable(f"the page cannot be built with the pack's contract, so nothing was judged or "
                                  f"sealed: {e}") from e
    if handed["notice"]:
        print(f"run_case_set: {handed['notice']}", file=sys.stderr)
    return handed


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--profile", required=True, help="a book profile whose case shelf holds the case books")
    ap.add_argument("--spec", required=True, type=pathlib.Path,
                    help="the compiled pack contract (compiled.json), or a report-spec/v1 YAML (the no-judge path)")
    ap.add_argument("--date", required=True, help="the day the Result states, YYYY-MM-DD (UTC); each report says the day its case belongs to (its first source row)")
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
    ap.add_argument("--reuse-only", action="store_true",
                    help="judge nothing: refuse a case with a clause no current report covers, naming the day whose "
                         "judge/run_daily.py run judges it (judge/report.sh, after its daily runs)")
    ap.add_argument("--seal", action="store_true",
                    help="grade 2 (sealed and checked): `book report build --seal`, then `book report check` must "
                         "say the page matches with the evidence VALID before the page reaches --out")
    ap.add_argument("--payloads", choices=("none", "selected"), default=None,
                    help="what the sealed case bundles the Result cites carry: none (default, except with "
                         "--carry examples, which needs selected and defaults to it) withholds the "
                         "conversation text by digest; selected carries it, so the page can show it (a larger "
                         "bundle). Listing the cases and reading them always uses a headers-only seal")
    ap.add_argument("--carry", choices=("all", "examples"), default="all",
                    help="all: the page carries every case in full. examples: it carries, per rule, one case "
                         "that failed it and one that met it (greedy cover, under 3,000,000 bytes), and every other "
                         "case by id and digest only, to fetch with an Evidence Request (needs capsulectl "
                         "disclose --withhold-payload). Default: all")
    ap.add_argument("--capsulectl", default="capsulectl")
    ap.add_argument("--fetch-endpoint", default=None,
                    help="the holder's https origin the page's fetch line names (book report build --fetch-endpoint)")
    ap.add_argument("--judge-backend", choices=("mock", "live"), default="mock")
    ap.add_argument("--judge-cmd", default=DEFAULT_JUDGE_CMD)
    ap.add_argument("--judge-model-id", default=None, help="default: the contract's own judge.model_id")
    ap.add_argument("--judge-timeout", type=int, default=DEFAULT_JUDGE_TIMEOUT)
    ap.add_argument("--jobs", type=_jobs, default=os.environ.get("RUN_CASE_SET_JOBS", "1"), metavar="N",
                    help="judge and seal N cases at once (default 1, or $RUN_CASE_SET_JOBS); each case writes only into its own book")
    ap.add_argument("--card", default=None, help="default: the card the pack's wording selects, else outcome")
    ap.add_argument("--wording", type=pathlib.Path, default=None,
                    help="an aac.wording-pack/v0 pack in place of the pack's own (compiled/wording.en.json); "
                         "with --wording-digest")
    ap.add_argument("--wording-digest", default=None, help="the SHA-256 of --wording's bytes")
    ap.add_argument("--title", default=None)
    ap.add_argument("--demo", action="store_true",
                    help="Say on the page that its data is sample data. This is the publisher's own statement and is "
                         "not in the sealed records, so the bundle does not carry it. Only an Outcomes page over a "
                         "case set with conversations shows it. Never use it for real data.")
    ap.add_argument("--period-label", default=None,
                    help="what the title says the Result covers; default: the --from/--to period, else how many "
                         "conversations the report covers")
    ap.add_argument("--subject-tier", choices=subject_history.TIERS, default=None,
                    help="add the pack's subject-history member (judge/subject_history.py): 'operator' for your own "
                         "copy, 'shared' for a copy handed to someone else (handles salted per share, so a contact's "
                         "handle never carries from one share to another). Judged packs only. Off by default")
    ap.add_argument("--subject-salt-file", type=pathlib.Path, default=None,
                    help="the producer's salt (at least 16 random bytes), kept outside this repository and never "
                         "written to any output; required with --subject-tier")
    ap.add_argument("--subject-share-id", default=None,
                    help="with --subject-tier shared, required: an id picked fresh for each share")
    args = ap.parse_args(argv)
    if args.payloads is None:
        args.payloads = "selected" if args.carry == "examples" else "none"
    if args.fetch_endpoint and not args.seal:
        ap.error("--fetch-endpoint needs --seal: the holder answers fetches only for a page its book sealed")
    if args.carry == "examples" and args.payloads == "none":
        ap.error("--carry examples needs --payloads selected: the example cases carry their conversation text")
    # Checked before anything is judged, sealed or written: a shared build with no salt or share id, or one
    # that would put a raw customer id in the copy, delivers nothing (evidencebook-skills#950).
    try:
        args.subject_salt = subject_history.read_subject_args(args.subject_tier, args.subject_salt_file,
                                                              args.subject_share_id)
    except RollupError as e:
        ap.error(str(e))
    if args.subject_tier and reads_as_report_spec(args.spec):
        ap.error("--subject-tier applies to a judged pack: a report spec's Result has one claim per question, "
                 "not one row per conversation, so there is nothing to group by contact")
    if args.subject_tier == "shared":
        if args.payloads != "none":
            ap.error("--subject-tier shared needs --payloads none: a conversation's text carries the customer's "
                     "own id")
        if args.cases != "all":
            ap.error("--subject-tier shared needs --cases all: a person's id would be written into run.json")
    if bool(args.wording) != bool(args.wording_digest):
        ap.error("--wording and --wording-digest come together")
    if args.wording:
        try:  # every path hands it to the page build, so a bad one is refused before anything is written
            wording_pack.check(args.wording, args.wording_digest, args.capsulectl)
        except wording_pack.PackError as e:
            ap.error(str(e))
    if bool(args.period_from) != bool(args.period_to):
        ap.error("--from and --to are given together")
    args.period = (args.period_from, args.period_to) if args.period_from else None
    if args.period_label is None and args.period:
        if args.period[0] == args.period[1]:  # one day: the date once, not "D to D" (#1216)
            args.period_label = f"{args.period[0]} (UTC)"
        else:
            args.period_label = f"{args.period[0]} to {args.period[1]} (UTC)"
    no_judge = reads_as_report_spec(args.spec)
    work = args.out / "work"
    work.mkdir(parents=True, exist_ok=True)
    log = {"profile": args.profile, "spec": str(args.spec),
           "judge_backend": None if no_judge else args.judge_backend,
           "selection": {"cases": args.cases, "period": list(args.period) if args.period else None,
                         "payloads": args.payloads}}
    os.environ["JEV_JUDGE_BACKEND"] = "mock" if args.judge_backend == "mock" else "jev"
    contract = None
    try:
        if no_judge:
            log.update(run_report_spec(args, work))
            (args.out / "run.json").write_text(json.dumps(log, indent=2))
            print(json.dumps(log, indent=2))
            return 0
        spec_raw = args.spec.read_bytes()  # the digest is of what is judged, whatever the file holds later
        spec = json.loads(spec_raw)
        pack_page(args, args.spec)  # refused here, before anything is judged or sealed
        contract = contract_handoff(args, spec, work)
        log["contract"] = ({"contract_ref": contract["contract_ref"], "sha256": contract["sha256"]}
                           if contract["args"] else f"none ({contract['notice'] or 'no contract is published for ' + contract['contract_ref']})")
        # A pack that declares a calendar view gets its calendar or no page (#916): a capsulectl that cannot draw it
        # is refused here, before anything is judged or sealed.
        try:
            decl = calendar_rows.preflight(args.spec, args.capsulectl)
        except calendar_rows.CalendarUnavailable as e:
            log["calendar"] = "none: this capsulectl cannot draw the pack's calendar view"
            raise EvidenceUnavailable(f"nothing was judged or sealed: {e}") from e
        # Until calendar() answers, a run that stops says so in report.sh's vocabulary (drawn, or none: <why>).
        log["calendar"] = ("none: the pack declares no calendar view" if decl is None
                           else "none: the run stopped before the calendar was planned")
        refuse_unmarkable_card(args, args.card)
        with shelf_lock(args.profile):  # no other run judges these books between our read and our publish
            before_seal = window_now(args.capsulectl, args.profile)
            final, records, bodies, pin, pin_input, days, sealed, conversations = collect(args.capsulectl, args, spec, work)
        log.update(case_set=final["set"], cases=len(records), judge_pin_digest=pin, reports_new=sealed)
        document, skipped, report_of = build_document(spec, args, final, records, bodies, pin, pin_input)
        document = add_subject_history(document, spec, args, conversations)
        if args.subject_tier:
            log["subject_tier"] = args.subject_tier  # never the salt, its path or the share id
        log["cases_skipped"] = skipped
        # #847: what the report states about its suite, the companion report and the human re-grades, as `x-`
        # members of the signed Result. The case claims are taken before the calibration claims are added: the
        # calendar's per-day rows read case claims only, and its adjudication rows the pairs (#862).
        case_claims = list(document["claims"])
        cited_cases = {c["id"].split(CASE_SEPARATOR)[0] for c in case_claims}
        document["x-evaluation-suite"] = suite_statement(conversations, cited_cases)
        comparison = companion_comparison(args.capsulectl, args, spec,
                                          [conversations[c][:2] for c in cited_cases], work)
        if comparison is not None:
            document["x-case-set-comparison"] = comparison
        document["x-human-regrades"], regrades = human_regrades(args.capsulectl, args, spec, document, report_of,
                                                                pin, days)
        # A re-grade row's judged side: the verdict of each judged clause report (a recomputed one names no pin).
        verdict_of = {cid: body.get("verdict") for cid, body in bodies
                      if isinstance(body, dict) and is_clause_report(body) and body.get("judge_pin_digest")}
        plan, log["calendar"], log["adjudication_rows"] = calendar(
            args.capsulectl, args, spec, case_claims, days, work, final["set"], regrades, verdict_of, decl)
        log["evaluation_suite"] = document["x-evaluation-suite"]["suites"]
        log["companion"] = {k: comparison[k] for k in ("result", "same_members") if k in comparison} if comparison else None
        log["human_regrades"] = document["x-human-regrades"]["state"]
        # Who graded, from the ratings this Result cites and nowhere else (#36); not part of the sealed Result.
        log["graders"] = human_rating.statements([body for _, _, body in regrades])
        # Whether a person approved the spec this run judged with (#3944); the run goes on either way.
        template = ((pin_input or {}).get("sampling_params") or {}).get("instruction_template_digest")
        log["spec_approval"] = pack_approval.status(args.capsulectl, args.profile,
                                                    pack_approval.spec_digest_of(spec_raw), template)
        # The judged case claims only: a calibration claim is not one of the spec's criteria.
        pack_approval.annotate(case_claims, log["spec_approval"], spec, bodies, report_of)
        result_path, presentation, card = wire(args, args.spec, document, work)
        log.update(publish_report(args.capsulectl, args, result_path, presentation, card or "outcome", work,
                                  args.out / "report.html", plan, window_before_seal=before_seal,
                                  contract_args=contract["args"]))
        if plan is not None:
            log["calendar"] = "drawn"
    except (EvidenceUnavailable, RollupError, report_spec.ReportSpecError, KeyError, TypeError) as e:
        log["evidence_unavailable"] = str(e) if not isinstance(e, (KeyError, TypeError)) else f"malformed input: missing or mistyped {e}"
        # This run built no page. Say so, and which page (if any) is still in --out from an earlier run, so
        # run.json and report.html are never read as one run.
        old = args.out / "report.html"
        log["page_of_this_run"] = None
        if log.get("calendar") == "rows appended":  # one vocabulary with report.sh: drawn, or none: <why>
            log["calendar"] = "none: the rows are in the book but no page drew them (evidence_unavailable says why)"
        if old.is_file():
            log["page_kept_from_earlier_run"] = {"path": str(old), "sha256": hashlib.sha256(old.read_bytes()).hexdigest()}
        (args.out / "run.json").write_text(json.dumps(log, indent=2))
        print(json.dumps(log, indent=2))
        kept = " The page from an earlier run is kept." if "page_kept_from_earlier_run" in log else ""
        print(f"run_case_set: no page built: {log['evidence_unavailable']}{kept}", file=sys.stderr)
        return 2
    finally:
        if contract and contract["args"]:  # this run's own copy of the contract, read by its builds only
            try:
                pathlib.Path(contract["args"][1]).unlink(missing_ok=True)
            except OSError as e:  # the run's outcome stands; the copy is only left behind
                print(f"run_case_set: could not remove the contract copy {contract['args'][1]}: {e}", file=sys.stderr)
    (args.out / "run.json").write_text(json.dumps(log, indent=2))
    print(json.dumps(log, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
