#!/usr/bin/env python3
"""Exercise script for skills/weekly-blind-expert: run one week, end to end.

It performs the skill's steps in order and calls only the verbs the skill lists:
cll list, get, verify, publish, calibration summarize, book close. It pauses for the
rater the user designates (who rates is the user's responsibility): without --ratings
it seals the sample manifest, writes the blind packets, and stops (exit 3). With --ratings it seals one human-rating per rated packet, the
calibration summary (agreement as k of n, nothing else) and the week's Close. It
never fills in a rating and reports any shortfall against the drawn sample.

The week's sample is drawn once: every later run of the week, the one given the
ratings included, reads the sealed manifest back from the profile's own book and
draws nothing (#841). The frame holds only the --spec pack's reports, so each pack
runs with its own --out.

    run_weekly.py --profile tau2 --spec packs/tau2-airline-policy/compiled/compiled.json --date 2026-09-16 --out RUN_DIR
    run_weekly.py ... --ratings RATINGS.json
"""

import argparse
import concurrent.futures
import contextlib
import datetime
import hashlib
import json
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import threading

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
# The repo this script lives in. A spec's own depth no longer says where the root is: it sits at
# packs/<pack>/compiled/compiled.json, not examples/<name>/compiled.json (#709).
REPO_ROOT = pathlib.Path(__file__).resolve().parents[1]
from calibration_summary import (URN as CALIBRATION_URN, EXCLUDED, calibration_summaries, checked_tally,  # noqa: E402
                                 clause_groups)
from judgment_names import expert_parameters, name_judgment  # noqa: E402
from human_rating import STATED_BY, checked_statement, human_rating_record, statements  # noqa: E402
from capsulectl_calls import (EvidenceUnavailable, list_capsules, payload, publish,  # noqa: E402
                              run, seal_request, sha256_file, verify)
from clause_report import is_clause_report  # noqa: E402
from day_record import rfc3339  # noqa: E402
from run_daily import DEFAULT_REFERENCE_FILES, _bundle_root, as_asked, judge_reference_files  # noqa: E402
from case_shelf import REPORT_ACTION, bundle_of, read_shelf, seal_set, shelf_lock, source_day  # noqa: E402
from skill_record import SKILL_ACTION, emit_skill_action, json_digest, skill_action_record  # noqa: E402

SAMPLING_RULE = ("per stratum, order by hex(SHA-256(u32be(len(seed)) || seed || report_capsule_id)), "
                 "ties by capsule id, take the first n (docs/skills/calibration-sampling-spec.md)")


# The only fields a blind packet may carry. Anything not listed here -- the verdict, rationale, axis
# judgments, stratum, report id, judge pin -- never reaches the reviewer. `clause_claim` is the wording the
# judge was asked against, as the sampled report sealed it; `rubric`, `policy` and `booking_db` name files in
# the packets directory's MATERIALS folder, copied there by content (#850).
PACKET_FIELDS = ("packet_id", "case_id", "clause", "clause_claim", "agent_interaction", "ratings", "rubric",
                 "policy", "booking_db")
MANIFEST = "sample-manifest/v1"
# The folder beside the packets that holds what every packet shares. A folder, so the stray-packet check
# (`*.json` in the packets folder) never reads its files as packets. Each file has a fixed name by its role,
# so no two sources can land on one name; a reference file keeps its own suffix (material_name).
MATERIALS = "materials"
MATERIAL_NAMES = {"rubric": "rubric.json", "readme": "README.md"}
# The bundle members a pack's `disclosure.suppress` may name (capsulectl `bundle --suppress`).
BUNDLE_MEMBERS = ("agent_input", "agent_output")
MATERIALS_README = """# Materials for the blind packets in this folder

Each packet (`<packet_id>.json` beside this folder) names one conversation (`agent_interaction`) and one
criterion: `clause` is its id and `clause_claim` the exact wording the judge was asked against. Rate that
wording for that conversation with one of the packet's `ratings`:

- `met`: the conversation meets the criterion's wording.
- `not_met`: it does not.
- `not_evaluable`: the conversation, with these files, does not let you tell.
- `out_of_scope` (only where the packet lists it): the criterion does not apply to this conversation.

Send your ratings back as one JSON file holding only the array below: no text before or after it and no
Markdown code fence. Rate every packet (where you cannot tell, `not_evaluable`) and give one entry per
packet, each with the date and time you
rated it and your time zone, written like `2026-11-03T14:05:00-06:00` (3 Nov 2026, 2:05 pm, six hours behind
UTC; the offset takes a colon, or write the time in UTC ending in `Z`, such as `2026-11-03T20:05:00Z`). The time
is sealed as you give it, so give the time you actually rated: not before you received these packets, and not
in the future. If you have no clock (a model session has none), say when you have rated every packet,
before you write the file, and use the current time you are then given, which stands for when you
finished, as every `rated_at`.
`[{{"packet_id": "<the packet's packet_id>", "rating": "<one of its ratings>", "rated_at": "<when you rated it>"}}]`.

- `rubric.json`: the pack's rubric, every criterion of the pack. Where a criterion's text in the rubric
  differs from a packet's `clause_claim` (a pack switch can reword a criterion), the packet's
  `clause_claim` is the one judged and governs.
- `{policy_file}`: the policy text the judge was given ({policy}).
- `{booking_db_file}`: the booking database the judge was given ({booking_db}).

Each file is the one the sampled reports were judged against: the run checked its SHA-256 against the
digest each report sealed when it was judged.
"""


def material_name(spec, key):
    """The name a reference file (`policy`, `booking_db`) is published under: its role, with the suffix of
    the file the pack names (`policy.md`, `booking_db.json`), so a reviewer's system can open it."""
    named = (spec.get("judge") or {}).get("reference_files") or DEFAULT_REFERENCE_FILES
    return key + pathlib.PurePosixPath(named[key]).suffix


def packet_id(manifest_id, report_id):
    """The key a reviewer rates one packet by: opaque to them (a hash they cannot invert without the
    book), bound to one sampled report of one sealed manifest, so two reports of one case are two
    packets and two ratings (#841). The manifest's own order would not do: it is by stratum."""
    return hashlib.sha256(f"{manifest_id}:{report_id}".encode()).hexdigest()[:32]


def _contained(root, value, what):
    """`root / value`, refused unless `value` is a relative path with no `..` that resolves inside `root`:
    run_daily.judge_reference_files' rule, applied to the rubric too."""
    parts = pathlib.PurePosixPath(value) if isinstance(value, str) and value.strip() else None
    if parts is None or parts.is_absolute() or ".." in parts.parts:
        raise EvidenceUnavailable(f"{what} must be a path relative to the repo root with no '..': {value!r}")
    path = (root / value).resolve()
    if not path.is_relative_to(root.resolve()):
        raise EvidenceUnavailable(f"{what} resolves outside the repo root: {value!r}")
    return path


def _read(path, role):
    try:
        return path.read_bytes()
    except OSError as e:
        raise EvidenceUnavailable(f"cannot read the {role} file {path}: {e}") from e


def refuse_suppression(spec):
    """Refuse a pack whose `disclosure.suppress` names anything: it withholds part of a case from
    disclosures (capsulectl `bundle --suppress`), and a blind check needs the whole case and the rule, so
    the pack has no blind packets. An entry that is not a bundle member is refused as unknown."""
    suppress = (spec.get("disclosure") or {}).get("suppress") or []
    if suppress:
        unknown = [e for e in suppress if e not in BUNDLE_MEMBERS] if isinstance(suppress, list) else [suppress]
        raise EvidenceUnavailable(
            (f"disclosure.suppress names {unknown!r}, which is not a bundle member ({', '.join(BUNDLE_MEMBERS)}): "
             if unknown else f"disclosure.suppress withholds {', '.join(suppress)} from disclosures: ") +
            "a blind check needs the whole case and the rule, so this pack has no blind packets to write")


def never_out_of_scope_clauses(spec):
    """The clauses neither the judge nor a reviewer may answer out_of_scope (run_daily.as_asked)."""
    return {c["id"] for c in spec.get("clauses") or [] if as_asked(c).get("never_out_of_scope")}


def allowed_ratings(spec, clause_id):
    """The ratings a reviewer may give a packet of `clause_id`: the rule checked_ratings() applies."""
    never = never_out_of_scope_clauses(spec)
    oos = bool((spec.get("switches") or {}).get("out_of_scope_verdict")) and clause_id not in never
    return ["met", "not_met", "not_evaluable"] + (["out_of_scope"] if oos else [])


def reviewer_materials(spec, root, reports):
    """The files the packets directory shares across its packets, each read once and checked to be the one
    the judge used, for the sampled report bodies `reports`: {published name: bytes}, named by
    MATERIAL_NAMES. Refused (EvidenceUnavailable) before anything is written:

    - a pack whose `disclosure.suppress` names anything: a blind check needs the whole case and the
      rule, so a pack that withholds part of a case from a disclosure has no blind packets (an entry
      outside capsulectl's bundle members is refused as unknown, never ignored);
    - a rubric (the compiled `judge.axes`) whose SHA-256 is not the `judge_pin.axes_digest` every
      sampled report sealed;
    - a reference file (`judge.reference_files`, run_daily.judge_reference_files) whose SHA-256 is not
      the `reference_digests` entry every sampled report sealed; a report judged before reports carried
      them cannot show it, and refuses. The current file is never handed out unchecked."""
    refuse_suppression(spec)
    axes = (spec.get("judge") or {}).get("axes")
    rubric = _read(_contained(root, axes, "judge.axes"), "rubric")
    digest = hashlib.sha256(rubric).hexdigest()
    for report in reports:
        sealed = (report.get("judge_pin") or {}).get("axes_digest")
        if sealed != digest:
            raise EvidenceUnavailable(
                f"the rubric {axes} on disk (SHA-256 {digest}) is not the one the sampled report of case "
                f"{report.get('case_id')}, clause {report.get('clause_id')} was judged against "
                f"({sealed or 'it seals no axes digest'}): the run writes no packets rather than hand out another rubric")
    files = {MATERIAL_NAMES["rubric"]: rubric}
    paths = judge_reference_files(spec, root)
    for key in ("policy", "booking_db"):
        data = _read(pathlib.Path(paths[key]), key)
        digest = hashlib.sha256(data).hexdigest()
        for report in reports:
            sealed = (report.get("reference_digests") or {}).get(key)
            if sealed != digest:
                why = (f"its sealed digest is {sealed}" if sealed else
                       "the report records no reference file digests: it was judged before reports carried them")
                raise EvidenceUnavailable(
                    f"the {key} file {paths[key]} on disk (SHA-256 {digest}) cannot be shown to be the one the sampled "
                    f"report of case {report.get('case_id')}, clause {report.get('clause_id')} was judged against "
                    f"({why}): the run writes no packets rather than hand out a file the judge may not have read")
        files[material_name(spec, key)] = data
    named = (spec.get("judge") or {}).get("reference_files") or DEFAULT_REFERENCE_FILES
    files[MATERIAL_NAMES["readme"]] = MATERIALS_README.format(
        policy_file=material_name(spec, "policy"), booking_db_file=material_name(spec, "booking_db"),
        policy=pathlib.PurePosixPath(named["policy"]).name,
        booking_db=pathlib.PurePosixPath(named["booking_db"]).name).encode()
    return files


def blind_packet(key, report, case, spec):
    """The packet a reviewer sees for one sampled report: the case, the criterion's sealed wording, the
    ratings it may be given (allowed_ratings) and the names of the shared materials, built field by field
    from PACKET_FIELDS, under its packet id `key`."""
    claim = report.get("clause_claim")
    if not isinstance(claim, str) or not claim:
        raise EvidenceUnavailable(f"the sampled report of case {report.get('case_id')}, clause "
                                  f"{report.get('clause_id')} seals no clause_claim to show the reviewer")
    packet = {"packet_id": key, "case_id": report["case_id"], "clause": report["clause_id"], "clause_claim": claim,
              "agent_interaction": case["agent_interaction"], "ratings": allowed_ratings(spec, report["clause_id"]),
              "rubric": f"{MATERIALS}/{MATERIAL_NAMES['rubric']}", "policy": f"{MATERIALS}/{material_name(spec, 'policy')}",
              "booking_db": f"{MATERIALS}/{material_name(spec, 'booking_db')}"}
    assert tuple(packet) == PACKET_FIELDS
    return packet


def directory_digest(packets, materials):
    """What the reviewer is handed, as one digest's input: every published path (relative to the packets
    directory) -> the SHA-256 of its bytes, so a change to a shared file changes the disclosure record."""
    published = {f"{key}.json": hashlib.sha256(packet_bytes(packet)).hexdigest() for key, packet in packets.items()}
    published.update({f"{MATERIALS}/{name}": hashlib.sha256(data).hexdigest() for name, data in materials.items()})
    return dict(sorted(published.items()))


def packet_bytes(packet):
    return json.dumps(packet, indent=2).encode()


def refuse_strays(folder, keys):
    """Refuse a packets folder that holds anything but packets whose ids are in `keys` and the MATERIALS
    folder: a packet of another sample (another pack's or week's run given the same --out), or any other
    file, would be handed to the reviewer with these and is not in the disclosure record. A folder that is
    not there yet holds nothing."""
    if not folder.is_symlink() and not folder.exists():
        return
    if folder.is_symlink() or not folder.is_dir():
        raise EvidenceUnavailable(f"the blind packets folder {folder} is not a folder")
    stray = sorted(f.name for f in folder.iterdir()
                   if not (f.suffix == ".json" and f.stem in keys and f.is_file() and not f.is_symlink())
                   and not (f.name == MATERIALS and f.is_dir() and not f.is_symlink()))
    if stray:
        raise EvidenceUnavailable(f"the blind packets folder {folder} holds packets of another sample or files not "
                                  f"of this run ({', '.join(stray[:3])}{', ...' if len(stray) > 3 else ''}): give "
                                  f"each pack its own --out, or remove the folder if it is an older run's")


def write_packets(folder, packets, materials, work):
    """Publish the packets directory as one directory: the whole export (each packet and the MATERIALS
    folder) is written into a private folder under the run's `work` directory, then that folder takes the
    shared folder's place with one rename. An earlier export is moved aside first with one rename, put back
    if the new one cannot take its place, and removed only once it has; nothing half-written is ever in the
    folder the reviewer is given. An empty export publishes an empty folder."""
    staged = pathlib.Path(tempfile.mkdtemp(prefix="blind-packets-", dir=work))
    try:
        if materials:
            (staged / MATERIALS).mkdir()
            for name, data in materials.items():
                (staged / MATERIALS / name).write_bytes(data)
        for key, packet in packets.items():
            (staged / f"{key}.json").write_bytes(packet_bytes(packet))
        aside = None
        if folder.exists():
            aside = pathlib.Path(tempfile.mkdtemp(prefix="blind-packets-earlier-", dir=work)) / "earlier"
            folder.rename(aside)
        try:
            staged.rename(folder)
        except OSError:
            if aside is not None:
                aside.rename(folder)  # if this fails too, the earlier export stays whole in `aside`
            raise
        if aside is not None:
            shutil.rmtree(aside.parent)
    finally:
        if staged.exists():
            shutil.rmtree(staged, ignore_errors=True)


def is_judged(report):
    """Whether a clause-report was judged, so it names the judge pin it can
    be calibrated against. A recomputed report has no judge_pin_digest and is
    not a judge's output: it is never in the calibration frame."""
    return bool(report.get("judge_pin_digest"))


def of_pack(spec):
    """Whether a clause-report was sealed under the `spec` pack: its own `contract` and
    `pack_source_digest` are the pack's (both absent from an older pack's). The quickstart judges
    two packs into the same case books, and a week's sample is one pack's."""
    contract, digest = spec["contract"], spec.get("pack_source_digest")
    return lambda body: body.get("contract") == contract and body.get("pack_source_digest") == digest


def week_frame(entries, load, check, week_days, pack=None):
    """The calibration frame: the week's judged clause-reports, each
    authenticated with `check` before it counts, and how many of the week's
    reports were skipped because no judge wrote them (is_judged). Skipped
    reports are not verified. `week_days` keeps only the reports whose period
    is one of those days; None keeps every report given (the caller already
    chose the week's cases, judge/run_weekly.py's own reading). `pack`
    (of_pack) keeps one pack's reports; another pack's are not counted at all."""
    reports, unjudged = [], 0
    for entry in entries:
        body = load(entry["capsule_id"])
        if not is_clause_report(body):
            continue
        if pack is not None and not pack(body):
            continue
        if week_days is not None and body.get("period", "").removeprefix("day:") not in week_days:
            continue
        if not is_judged(body):
            unjudged += 1
            continue
        reports.append((entry["capsule_id"], body))
    # Re-running a day seals a second capsule when the record's content changed (the clause-report/v1
    # rename did), so one slot can hold the same verdict twice: keep the lexicographically first
    # capsule id, as rollup_day._group does. Different verdicts for one slot both stay.
    first = {}
    for capsule_id, body in reports:
        slot = (body.get("case_id"), body.get("clause_id"), body.get("period"),
                body.get("judge_pin_digest"), body.get("verdict"))
        if slot not in first or capsule_id < first[slot]:
            first[slot] = capsule_id
    reports = [(c, b) for c, b in reports
               if first[(b.get("case_id"), b.get("clause_id"), b.get("period"),
                         b.get("judge_pin_digest"), b.get("verdict"))] == c]
    for capsule_id, _body in reports:
        check(capsule_id)
    return reports, unjudged


def rated_instant(value, what):
    """The instant of a rating's `rated_at`: an RFC 3339 timestamp with a UTC offset (day_record.rfc3339), to
    the microsecond at most. A sealed capsule keeps its time to the microsecond, and so does the datetime a
    re-run compares, so a finer value could differ from the sealed one and still compare equal: refused
    (ValueError)."""
    try:
        at = rfc3339(value, what)
    except ValueError as e:
        raise ValueError(f"{e} (such as 2026-11-03T14:05:00-06:00)") from None
    if len(value[19:].split("Z")[0].split("+")[0].split("-")[0]) > 7:  # the "." and up to six digits
        raise ValueError(f"{what} is finer than a microsecond: {value!r}")
    return at


def checked_ratings(ratings, sampled_packets, allow_out_of_scope=False, never_out_of_scope_packets=frozenset(), rater_ref=None):
    """The designated rater's ratings, refused unless each names a packet of this sample
    (its `packet_id`) exactly once: a rating outside the sample (another pack's
    or week's packet), or a second rating for one packet, would make rated
    exceed drawn and the shortfall go negative. `out_of_scope` is a rating only
    when the contract lets the judge answer it: the switch out_of_scope_verdict
    is on AND the sampled report's clause is not never_out_of_scope
    (`never_out_of_scope_packets` names the packets whose clause is). The
    sample then holds out_of_scope reports, and the reviewer must be able to
    agree with them; on a clause that can never be out of scope, such a rating
    would be sealed and count against the judge. A `rated_at`, when given, must
    be an RFC 3339 timestamp with a UTC offset, to the microsecond at most;
    whether one is needed, and when it may fall, depends on whether the rating
    is already sealed (main). An entry's own `rater` statement, when given, is
    checked here; whether a rating needs one depends on the same (main)."""
    if not isinstance(ratings, list) or not all(isinstance(r, dict) for r in ratings):
        raise ValueError("the ratings file must be a JSON array of {packet_id, rating, rated_at, rater_ref?, rater?, "
                         "packet_digest?}")
    base = {"met", "not_met", "not_evaluable"}
    seen = set()
    for r in ratings:
        key = r.get("packet_id")
        if not isinstance(key, str) or not isinstance(r.get("rating"), str):
            raise ValueError(f"each rating needs a packet_id and a rating, both strings: {r!r}")
        if key not in sampled_packets:
            raise ValueError(f"rating for a packet outside this sample: {key!r} (each rating names the packet_id "
                             f"of one of this run's blind packets)")
        if key in seen:
            raise ValueError(f"more than one rating for packet {key!r}")
        allowed = base | ({"out_of_scope"} if allow_out_of_scope and key not in never_out_of_scope_packets
                          else set())
        if r.get("rating") not in allowed:
            raise ValueError(f"rating for {key!r} is not one of {', '.join(sorted(allowed))}")
        own = r.get("rater_ref", rater_ref)
        if not isinstance(own, str) or not own or own != own.strip():
            raise ValueError(f"rating for {key!r} has no usable rater_ref (a non-empty opaque string, no surrounding "
                             f"spaces): give each rating one, or pass --rater-ref")
        if "rated_at" in r:
            rated_instant(r["rated_at"], f"rated_at of the rating for packet {key!r}")
        if "rater" in r:
            checked_statement(r["rater"], f"rater of the rating for packet {key!r}")
        seen.add(key)
    return [{**r, "rater_ref": r.get("rater_ref", rater_ref)} for r in ratings]


def checked_bindings(path, rater_refs):
    """The Controller Binding records the user supplies, {rater_ref: binding file}, read
    for the raters who rated this week: the digest of each file's octets as given (AAC
    ts/docs/controller-binding-carriage.md, not the CB section 4 binding digest). A rater
    with no entry is cited for nothing: the page then says its book and controller are
    not in this bundle. A name in the file that rated nothing is refused, so a typo
    never reads as a binding for someone."""
    if path is None:
        return {}
    given = json.loads(path.read_text())
    if not isinstance(given, dict):
        raise ValueError("controller bindings file must be a JSON object {rater_ref: binding record file}")
    stray = sorted(set(given) - set(rater_refs))
    if stray:
        raise ValueError(f"controller binding for a rater who rated nothing this week: {', '.join(stray)}")
    cited = {}
    for ref in sorted(given):
        if not isinstance(given[ref], str):
            raise ValueError(f"controller binding for {ref!r} must be a file path")
        record = pathlib.Path(given[ref])
        if not record.is_absolute():
            record = path.parent / record
        if not record.is_file():
            raise ValueError(f"controller binding file for {ref!r} not found: {record}")
        cited[ref] = sha256_file(record)
    return cited


def raters_of_pin(rater_of_report, bodies, pin):
    """The rater_refs who rated a sampled report that names `pin` ({report id: rater_ref},
    {report id: body}): a pin's summary cites the bindings of its own raters only."""
    return {ref for rid, ref in rater_of_report.items() if bodies[rid]["judge_pin_digest"] == pin}


def citations(manifest_id, binding_digests):
    """The `references[]` the week's calibration summaries carry: the sample manifest
    (which holds the period and the sampling policy) and each rater's Controller Binding
    record, by digest. Nothing is added to calibration-summary/v1 itself. The keys are the
    seal request's capsule keys (capsule-cli decodes them strictly, as `Type`, `DigestAlg`,
    `Digest`, `CitationPurpose`), not the snake_case of a record body."""
    cited = [{"Type": "agent-action-capsule", "DigestAlg": "SHA-256", "Digest": manifest_id,
              "CitationPurpose": "acted_on"}]
    cited += [{"Type": "controller-binding", "DigestAlg": "SHA-256", "Digest": d, "CitationPurpose": "acted_on"}
              for d in sorted(set(binding_digests.values()))]
    return cited


def manifest_action_id(spec, week_key):
    """The ActionID the week's sample manifest is sealed under: the pack's contract and week, and its
    pack_source_digest when it has one, so a pack recompiled under the same contract draws its own
    sample. A pack with no digest keeps the id manifests had before #841."""
    digest = spec.get("pack_source_digest")
    return f"urn:evidencebook-skills:sample-manifest:{spec['contract']}:{week_key}" + (f":{digest}" if digest else "")


# How many `get` processes read the book's own capsules at once (case_shelf.READ_WORKERS reads a case's the same way).
OWN_READ_WORKERS = 8


def own_records(ctl, profile):
    """(capsule id, ActionID, payload, appended_at) of each Capsule this profile sealed itself
    (`own_capsule`) in its own book, read with `cll list` and `get`: where this skill's manifests and
    ratings are. `appended_at` is when the book committed the record (`cll list`). A Capsule published
    into the book from elsewhere is never read as one of them. The book has one window (#842), so
    `cll list` reads all of it."""
    entries = [e for e in list_capsules(ctl, profile) if e.get("record_type") == "own_capsule" and e.get("capsule_id")]

    stop = threading.Event()  # set by the first failed read: a read that has not begun then starts no process

    def read(entry):
        if stop.is_set():
            return None
        try:
            record = run(ctl, "get", "--profile", profile, "--capsule-id", entry["capsule_id"]) or {}
        except BaseException:
            stop.set()
            raise
        body = next((a.get("content") for a in record.get("artifacts") or [] if a.get("name") == "payload"), None)
        # A capsule with no readable payload is kept (as {}): one under a manifest's id must be refused,
        # never read as absent.
        return (entry["capsule_id"], (record.get("capsule") or {}).get("action_id"),
                body if isinstance(body, dict) else {}, entry.get("appended_at"))

    # One `capsulectl get` process per capsule, about 0.2 s each and one per report the book holds (a 50-case
    # EU report is some 900): read OWN_READ_WORKERS at a time, results in the listing's order (evidencebook#1993).
    # A `get` only reads, so concurrent reads change nothing, and the first failure is raised as before.
    with concurrent.futures.ThreadPoolExecutor(max_workers=OWN_READ_WORKERS) as pool:
        return list(pool.map(read, entries))


def sealed_manifest(records, spec, week_key, load, pack):
    """The week's sealed sample-manifest/v1 of this pack, from `own_records`: (capsule id, body), or
    None when none is sealed. Refused (EvidenceUnavailable), never guessed or redrawn: two of them, a
    manifest of this contract and week that cannot be told to be this pack's (sealed before #841
    under the id without the pack digest), a capsule under this week's manifest id that is not its
    manifest, or one whose selection is not a list of distinct clause reports of this pack. Each
    selected report is read by its id (`load`: report id -> body), not from today's frame, so a later
    equal report does not hide the one the reviewer saw, and no other report of the week is read.
    Returns (capsule id, body, {report id: report body})."""
    ours, legacy = manifest_action_id(spec, week_key), manifest_action_id({"contract": spec["contract"]}, week_key)
    found, unknown = {}, []
    for capsule_id, action_id, body, _ in records:
        if action_id in (ours, legacy) and (body.get("record_type") != MANIFEST or body.get("contract") != spec["contract"]
                                  or body.get("period") != week_key):
            raise EvidenceUnavailable(f"capsule {capsule_id} is sealed under this week's sample manifest id but is not "
                                      f"its sample manifest")
        if body.get("record_type") != MANIFEST or body.get("contract") != spec["contract"] or body.get("period") != week_key:
            continue
        if action_id == ours:
            found[capsule_id] = body
        elif action_id == legacy:
            unknown.append(capsule_id)
    if unknown:
        raise EvidenceUnavailable(f"a sample manifest for {spec['contract']} {week_key} was sealed without its pack's "
                                  f"digest ({', '.join(unknown)}): the run cannot tell which pack it sampled, so it "
                                  f"neither reuses it nor draws again")
    if len(found) > 1:
        raise EvidenceUnavailable(f"more than one sample manifest is sealed for {spec['contract']} {week_key}: "
                                  f"{', '.join(sorted(found))}; the run cannot tell which sample was rated")
    if not found:
        return None
    (capsule_id, body), = found.items()
    selected = body.get("selected")
    if not isinstance(selected, list) or not all(isinstance(r, str) for r in selected) or len(set(selected)) != len(selected):
        raise EvidenceUnavailable(f"the sealed sample manifest {capsule_id} has no list of distinct report ids")
    reports = {r: load(r) for r in selected}
    stray = [r for r, b in reports.items() if not is_clause_report(b) or not pack(b)]
    if stray:
        raise EvidenceUnavailable(f"the sealed sample manifest {capsule_id} for {week_key} selected report(s) that are "
                                  f"not this pack's clause reports: {', '.join(stray)}")
    return capsule_id, body, reports


def sealed_ratings(records, report_ids, week_key):
    """report id -> (capsule id, label, rater_ref, rated_at, rater) of the human-rating/v1 record already sealed
    this week for each sampled report in `report_ids`, under either record id form (`...:<case>:<week>`
    before #841, `...:<case>:<week>:<report>` since): a resume never seals a second rating for a report.
    `rated_at` is the sealed instant (a datetime), `rater` the sealed statement or None. Two different
    ratings of one report (label, rater, statement or instant) are refused (EvidenceUnavailable), never one chosen."""
    sealed = {}
    for capsule_id, _, body, _ in records:
        if body.get("record_version") != "human-rating/v1":
            continue
        rid, record_id = (body.get("case") or {}).get("digest"), body.get("record_id") or ""
        if rid not in report_ids or not (record_id.endswith(f":{week_key}") or record_id.endswith(f":{week_key}:{rid}")):
            continue
        try:
            at = rated_instant(body.get("rated_at"), f"the rated_at of sealed rating {capsule_id}")
        except ValueError as e:
            raise EvidenceUnavailable(str(e)) from e
        rating = (capsule_id, body.get("label"), body.get("rater_ref"), at, body.get("rater"))
        if rid in sealed and sealed[rid][1:] != rating[1:]:
            raise EvidenceUnavailable(f"report {rid} has two different sealed ratings this week ({sealed[rid][0]}, "
                                      f"{capsule_id}): the run cannot tell which one stands")
        sealed.setdefault(rid, rating)
    return sealed


def sealed_summaries(records, contract, week_key, pins):
    """The capsule ids of the calibration summaries already sealed for this contract, week and one of the
    sample's judge `pins` (each summary's record id names its pin; a pack's revision has pins of its
    own): once the sample is summarized, a rating added later would make a second, different summary
    under the same id."""
    ids = {f"{CALIBRATION_URN}:{contract}:{week_key}:{pin[:16]}" for pin in pins}
    return sorted(c for c, _, b, _ in records if b.get("record_version") == "calibration-summary/v1"
                  and b.get("record_id") in ids)


def exported_actions(records, manifest_id):
    """{capsule id: appended_at}, from `own_records`, of the blind-packets skill actions sealed for the sample
    manifest `manifest_id` that succeeded and commit to what was written: the record that its packets were
    written, and when the book committed it."""
    return dict(sorted((c, at) for c, _, b, at in records
                       if b.get("record_type") == SKILL_ACTION and b.get("skill") == "weekly-blind-expert"
                       and b.get("action") == "blind-packets" and b.get("outcome") == "ok" and b.get("output_digest")
                       and {"role": "sample_manifest", "digest": manifest_id} in (b.get("inputs") or [])))


def delivered_packets(records, exported):
    """{packet id: [(committed at, (JSON-DIGEST, record id))]}, oldest first, of the packets the blind-packets
    records in `exported` sealed."""
    bodies = {c: b for c, _, b, _ in records}
    out = {}
    for capsule_id, at in exported.items():
        what = f"the appended_at of blind-packets record {capsule_id}"
        committed, order = committed_by(at, what), appended_order(at, what)
        for entry in bodies[capsule_id].get("inputs") or []:
            if entry.get("role", "").startswith("packet-"):
                out.setdefault(entry["role"][len("packet-"):], []).append((order, committed, (entry.get("digest"), capsule_id)))
    return {key: [(committed, digest) for _, committed, digest in sorted(deliveries)]
            for key, deliveries in out.items()}


def sealed_packet(ctl, profile, rating_id, deliveries):
    """The packet digest the sealed rating `rating_id` is of: that of the delivery it cites with judged_from; None
    when it cites none of `deliveries`."""
    capsule = run(ctl, "get", "--profile", profile, "--capsule-id", rating_id).get("capsule") or {}
    cited = {r.get("digest") for r in capsule.get("references") or [] if r.get("citation_purpose") == "judged_from"}
    return next((digest for _, (digest, delivery_id) in deliveries if delivery_id in cited), None)


def appended_order(appended_at, what):
    """What orders two records' `appended_at`, to the nanosecond it is written to."""
    finer = re.search(r"\.\d{6}(\d+)", appended_at)
    return rfc3339(appended_at, what), int(finer.group(1).ljust(3, "0")[:3]) if finer else 0


def committed_by(appended_at, what):
    """`appended_at` to the microsecond, rounded up: it is written to the nanosecond, and a time cut short would
    put a delivery before a rating made just ahead of it."""
    parsed = rfc3339(appended_at, what)
    finer = re.search(r"\.\d{6}(\d+)", appended_at)
    return parsed + datetime.timedelta(microseconds=1) if finer and finer.group(1).strip("0") else parsed


def delivery_rated(deliveries, at, named=None):
    """The delivery a rating made at `at` is of, as (packet digest, record id): the last one committed by then;
    None when there was none. Deliveries before `at` that differ cannot be told apart from a time (the reviewer
    may still hold an earlier one), so the rating then names its packet (`named`, its JSON-DIGEST)."""
    seen = [value for committed, value in deliveries if committed <= at]
    if not seen:
        return None
    digests = sorted({digest for digest, _ in seen})
    if named is None and len(digests) == 1:
        return seen[-1]
    of = [value for value in seen if value[0] == named]
    if not of:
        raise ValueError(f"the packet was delivered with more than one content, or not with the packet_digest the "
                         f"rating names: give the rating a `packet_digest`, the digest of the packet the reviewer "
                         f"rated, one of {', '.join(digests)}")
    return of[-1]


def windowed(ctl, profile):
    """The window period of a profile whose own book is split by window (`book window list`), or None
    for one book with no window. On a split store `cll list` reads only the newest window, so a
    manifest sealed last month reads as never sealed, and a week across two months can never close:
    the run refuses such a profile before it writes anything (#842)."""
    proc = subprocess.run([ctl, "book", "window", "list", "--profile", profile], capture_output=True, text=True)
    if proc.returncode != 0:
        if "not split by window" in proc.stderr + proc.stdout:
            return None
        raise EvidenceUnavailable(f"capsulectl book window list exited {proc.returncode}: {proc.stderr.strip()}")
    try:
        period = json.loads(proc.stdout).get("period")
    except (ValueError, AttributeError):
        period = None
    if not isinstance(period, str):
        raise EvidenceUnavailable(f"capsulectl book window list: no period in its answer {proc.stdout.strip()!r}")
    return period if period != "none" else None


def sample_key(seed, capsule_id):
    s = seed.encode()
    return hashlib.sha256(len(s).to_bytes(4, "big") + s + capsule_id.encode()).hexdigest(), capsule_id


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--profile", required=True)
    ap.add_argument("--spec", required=True, type=pathlib.Path)
    ap.add_argument("--date", required=True, help="any day in the week, YYYY-MM-DD (UTC; weeks start Monday)")
    ap.add_argument("--out", required=True, type=pathlib.Path)
    ap.add_argument("--ratings", type=pathlib.Path, help="the designated rater's blind ratings: [{packet_id, rating, rated_at, "
                    "rater_ref?, rater?: {role, qualification, stated_by}}], one per blind packet. A new rating's rated_at is when the packet was rated, RFC "
                    "3339 with a UTC offset to the microsecond at most, not before the packets were first written "
                    "nor in the future; a rating sealed in an earlier run may leave it out or give its sealed time")
    ap.add_argument("--rater-ref", help="an opaque principal reference for the rater (never a name), for each rating "
                    "that carries no rater_ref of its own; the run refuses a rating with neither")
    ap.add_argument("--rater-role", help="--rater-ref's role, as stated and never verified (never a name or number "
                    "that identifies them). A new rating needs role, qualification and stated-by, from these flags or "
                    "its own `rater`")
    ap.add_argument("--rater-qualification", help="what qualifies --rater-ref, as stated and never verified")
    ap.add_argument("--stated-by", choices=STATED_BY, help="who states the role and qualification: the rater, or "
                    "the person who designated the rater (always designator when the rater is not a person)")
    ap.add_argument("--controller-bindings", type=pathlib.Path, help="JSON {rater_ref: Controller Binding record file}: "
                    "the week's summaries cite each file by the SHA-256 of its octets, so a page can read the rater's "
                    "controller from the binding; a rater with no entry is cited for nothing")
    ap.add_argument("--capsulectl", default="capsulectl")
    args = ap.parse_args(argv)
    given = (args.rater_role, args.rater_qualification, args.stated_by)
    if any(v is not None for v in given) and (args.rater_ref is None or any(v is None for v in given)):
        ap.error("--rater-role, --rater-qualification and --stated-by go together, with --rater-ref")
    statement = None
    if args.stated_by is not None:
        try:
            statement = checked_statement({"role": args.rater_role, "qualification": args.rater_qualification,
                                           "stated_by": args.stated_by}, "--rater-role/--rater-qualification")
        except ValueError as e:
            ap.error(str(e))

    spec = json.loads(args.spec.read_text())
    day = datetime.date.fromisoformat(args.date)
    monday = day - datetime.timedelta(days=day.weekday())
    week_days = {str(monday + datetime.timedelta(days=i)) for i in range(7)}
    year, week, _ = monday.isocalendar()
    week_key = f"week:{year:04d}-W{week:02d}"
    if monday + datetime.timedelta(days=7) > datetime.datetime.now(datetime.timezone.utc).date():
        # Its sample is sealed once and read back by every later run, so a week still running would
        # keep the sample of its first days.
        print(json.dumps({"skill": "weekly-blind-expert", "week": week_key, "evidence_unavailable": (
            f"{week_key} has not ended (UTC): its sample is drawn once, after its last day")}, indent=2))
        return 2
    out = args.out / week_key.replace(":", "-")
    # The packets directory is a sibling of the run directory, never inside it:
    # the run directory holds the raw report capsules, verdicts included. A
    # reviewer is given the packets directory and nothing else.
    work, packets = out / "work", args.out / (week_key.replace(":", "-") + "-blind-packets")
    ctl, profile = args.capsulectl, args.profile
    try:
        period = windowed(ctl, profile)
    except EvidenceUnavailable as e:
        print(json.dumps({"skill": "weekly-blind-expert", "evidence_unavailable": str(e)}, indent=2))
        return 2
    if period is not None:
        print(json.dumps({"skill": "weekly-blind-expert", "evidence_unavailable": (
            f"profile {profile}'s own book is split by {period}: the weekly skill needs one book with no window. Set "
            f"up a new profile with `capsulectl book window init --profile NAME --period none`, then `capsulectl "
            f"store init --profile NAME` (a store's window cannot be changed)")}, indent=2))
        return 2
    work.mkdir(parents=True, exist_ok=True)
    operator = run(ctl, "profile", "show", profile)["Operator"]
    stamp = f"{monday + datetime.timedelta(days=6)}T23:59:59Z"
    now = datetime.datetime.now(datetime.timezone.utc)
    log = {"skill": "weekly-blind-expert", "week": week_key, "profile": profile}
    actions = log["actions"] = []

    def action(name, **fields):
        """Seal one skill action of this run (judge/skill_record.py, skill-action/v1)."""
        actions.append(emit_skill_action(ctl, profile, work, operator, stamp,
                                         skill_action_record("weekly-blind-expert", name, **fields)))

    # One weekly or daily run at a time on this profile: the sample is looked up, drawn and sealed
    # from one read of the shelf and the book, so two runs never seal two samples of one week.
    lock = contextlib.ExitStack()
    try:
        lock.enter_context(shelf_lock(profile))
        # 1. The week's clause reports, authenticated before sampling: the judged reports in the case books
        #    of the week's days (their first source row falls in the week, the rule the daily run judges by),
        #    whatever day a report states, so a case whose day an earlier source row moved, or a report an
        #    older run stamped with its run date, is sampled in the week its case belongs to now. The whole
        #    shelf is read with the daily run's own seal, which that run left current. Only the --spec
        #    pack's reports count: the quickstart judges two packs into the same case books.
        #    The sample (step 2) is drawn once and sealed before anyone sees a case. A later run of the
        #    week (a repeat, or the one given the ratings) reads that sealed manifest back, verifies it and
        #    the reports it selected, and reads no frame: reports added to the week since are not drawn, so
        #    the ratings bind to the reports the reviewer saw.
        pack = of_pack(spec)
        check = lambda cid: verify(ctl, profile, cid, work)  # noqa: E731

        def exportable(sample):
            """({report id: case payload}, {material name: bytes}) for the sampled (report id, body) pairs:
            every case read and every packet and shared file checked (reviewer_materials, blind_packet), so
            a refusal comes before anything is sealed or written."""
            cases = {rid: payload(ctl, profile, body["source_capsule_id"]) for rid, body in sample}
            for rid, body in sample:
                blind_packet("", body, cases[rid], spec)
            refuse_suppression(spec)
            return cases, (reviewer_materials(spec, REPO_ROOT, [body for _, body in sample]) if sample else {})

        export = None
        records = own_records(ctl, profile)
        found = sealed_manifest(records, spec, week_key, lambda rid: payload(ctl, profile, rid), pack)
        if found is not None:
            manifest_id, manifest, chosen = found
            check(manifest_id)
            # Each selected report must still be one of this week's: a report of a case whose first source
            # row falls in the week (the frame's rule), read from the case bundles of the same `--cases all`
            # seal the paused run made (reused while no book changed, so a refused run seals nothing), not
            # from any report's payload. A backfill that moved a selected case to another week refuses.
            in_week = set()
            for entry in seal_set(ctl, profile, "all", "none").get("cases") or [] if manifest["selected"] else []:
                bundle = bundle_of(ctl, profile, entry["record"])
                if source_day(bundle) in week_days:
                    in_week.update(r["capsule_id"] for r in bundle.get("records") or []
                                   if (r.get("action_id") or "").startswith(REPORT_ACTION))
            moved = [rid for rid in manifest["selected"] if rid not in in_week]
            if moved:
                raise EvidenceUnavailable(f"the sealed sample manifest {manifest_id} selected report(s) no longer of "
                                          f"{week_key}'s cases: {', '.join(moved)}")
            for rid in manifest["selected"]:
                check(rid)
            selected = [(rid, chosen[rid]) for rid in manifest["selected"]]
            log["frame"] = manifest.get("frame_size")
            log["sample_manifest_reused"] = True
        elif args.ratings is not None:
            raise EvidenceUnavailable(f"no sample manifest of {spec['contract']} is sealed for {week_key}: run the week "
                                      f"without --ratings first, so the sample is drawn and its blind packets written")
        else:
            # Only the week's case books are read: every other one's records would be read and then dropped.
            _, shelf = read_shelf(ctl, profile, "all", "none", None, strict=False, days=week_days)
            bodies = {cid: body for case in shelf for cid, body in case.bodies}
            reports, unjudged = week_frame(
                [{"capsule_id": cid} for cid in sorted(bodies)], bodies.get, check, None, pack)
            log["frame"] = len(reports)
            log["frame_unjudged_skipped"] = unjudged
            action("read-frame", output_digest=json_digest(sorted(rid for rid, _ in reports)))

            # 2. Draw the sample and seal the manifest before anyone sees a case.
            policy = spec["sample_policy"]
            strata = {}
            for rid, body in reports:
                strata.setdefault(body[policy["stratify_by"]], []).append((rid, body))
            selected = []
            for name in sorted(strata):
                ranked = sorted(strata[name], key=lambda rb: sample_key(policy["seed"], rb[0]))
                selected.extend(ranked[:policy["per_stratum"]])
            # Everything the export needs is read and checked before the sample is sealed (#850): a week is
            # never left with a sealed sample whose packets cannot be written. The folder must hold no packet
            # yet: with no sample sealed, any packet in it is another sample's.
            refuse_strays(packets, ())
            export = exportable(selected)
            manifest = {"record_type": MANIFEST, "epistemic_type": "derived_metric",
                        "contract": spec["contract"], "period": week_key, "frame_size": len(reports),
                        "strata": {k: len(v) for k, v in sorted(strata.items())}, "seed": policy["seed"],
                        "rule": SAMPLING_RULE, "selected": [rid for rid, _ in selected]}
            manifest_id = publish(ctl, profile, seal_request(
                manifest_action_id(spec, week_key), operator,
                "evidencebook-skills/weekly-blind-expert", stamp, manifest), work, "sample-manifest")
        log["sample_manifest"] = manifest_id
        log["drawn"] = len(selected)

        # 3. Blind packets: the case, the criterion's sealed wording and the evidence the judge had, by content;
        #    never the verdict, rationale, axis judgments, stratum, report id or judge pin. Each is keyed by an
        #    opaque packet id bound to its report, so two reports of one case are two packets. A packet of
        #    another sample in the folder (another pack's or week's run given the same --out) is refused, never
        #    handed to the reviewer with these. Only a run without --ratings writes the folder: the run given
        #    the ratings finds the packets already with the reviewer and neither rewrites nor re-checks them.
        by_packet = {packet_id(manifest_id, rid): (rid, body) for rid, body in selected}
        if args.ratings is None:
            refuse_strays(packets, by_packet)
            if export is None:
                export = exportable(selected)
            cases, materials = export
            written = {key: blind_packet(key, body, cases[rid], spec) for key, (rid, body) in by_packet.items()}
            write_packets(packets, written, materials, work)
            # What the reviewer is shown, every published file by digest: the disclosure itself is a skill action.
            # Each packet by its own JSON-DIGEST too: a rating takes its packet_digest from this record, so it
            # works after the folder is removed (judge/judgment_names.py).
            action("blind-packets", inputs=[("sample_manifest", manifest_id),
                                            *((f"packet-{key}", json_digest(packet)) for key, packet in
                                              written.items())],
                   output_digest=json_digest(directory_digest(written, materials)))

        if args.ratings is None:
            log["status"] = f"awaiting the designated rater's blind ratings for {len(selected)} packet(s) in {packets}"
            print(json.dumps(log, indent=2))
            return 3

        # 4. The designated rater's ratings, one record each, citing the report audited. Only a sample whose packets were
        #    handed out is rated: the blind-packets action of an earlier run, citing this manifest, says they
        #    were (a run stopped between the seal and the packets has none).
        exported = exported_actions(records, manifest_id)
        if not exported:
            raise EvidenceUnavailable(f"no blind packets were recorded as written for the sample {manifest_id}: run the "
                                      f"week without --ratings first, so its packets are written and given to the reviewer")
        for capsule_id in exported:
            check(capsule_id)
        try:
            never_oos_clauses = never_out_of_scope_clauses(spec)
            never_oos = {k for k, (_, b) in by_packet.items() if b.get("clause_id") in never_oos_clauses}
            ratings = checked_ratings(json.loads(args.ratings.read_text()), set(by_packet),
                                      bool((spec.get("switches") or {}).get("out_of_scope_verdict")),
                                      never_oos, args.rater_ref)
            # A report rated in an earlier run of the week keeps that sealed rating: the same rating again
            # seals nothing, a different one is refused before any rating is sealed. Once the week's
            # calibration is sealed, no rating is added: it would need a second, different summary.
            # A sealed rating is recognised first and compared at its sealed instant, so an earlier run's file
            # (with no rated_at, or the week's end the run used to seal) runs again unchanged. A new rating
            # needs its rated_at: not in the future, and not before the week's packets were first written
            # (the earliest blind-packets record's appended_at, so writing them again never moves it).
            earlier = sealed_ratings(records, {rid for rid, _ in by_packet.values()}, week_key)
            for capsule_id, *_ in earlier.values():
                check(capsule_id)
            delivered = delivered_packets(records, exported)
            first_export = min(rfc3339(at, f"the appended_at of blind-packets record {c}") for c, at in exported.items())
            new, rated_of = [], {}
            for r in ratings:
                rid = by_packet[r["packet_id"]][0]
                at = rated_instant(r["rated_at"], "rated_at") if "rated_at" in r else None
                if rid in earlier:
                    capsule_id, label, ref, sealed_at, sealed_rater = earlier[rid]
                    # Only a statement the entry itself makes is compared: the flags are for new ratings, so a
                    # rating sealed with none (before #36) still runs again beside one that states it.
                    if "rater" in r and r["rater"] != sealed_rater:
                        raise ValueError(f"packet {r['packet_id']!r} was sealed with rater {json.dumps(sealed_rater)} "
                                         f"(capsule {capsule_id}); a sealed rating is not replaced")
                    if (label, ref) != (r["rating"], r["rater_ref"]) or at not in (None, sealed_at):
                        raise ValueError(f"packet {r['packet_id']!r} was rated {label!r} by {ref!r} at "
                                         f"{sealed_at.isoformat()} in an earlier run (capsule {capsule_id}); your file "
                                         f"says {r['rating']!r} by {r['rater_ref']!r}"
                                         + (f" at {r['rated_at']}" if at is not None else "")
                                         + "; a sealed rating is not replaced")
                    named = r.get("packet_digest")
                    if named is not None and named != sealed_packet(ctl, profile, capsule_id,
                                                                    delivered.get(r["packet_id"], [])):
                        raise ValueError(f"packet {r['packet_id']!r} was sealed as rated on another packet than "
                                         f"{named!r} (capsule {capsule_id}); a sealed rating is not replaced")
                    continue
                if at is None:
                    raise ValueError(f"rating for packet {r['packet_id']!r} by {r['rater_ref']!r} has no rated_at: give "
                                     f"the time it was rated "
                                     f"as an RFC 3339 timestamp with a UTC offset, such as 2026-11-03T14:05:00-06:00")
                if at > now:
                    raise ValueError(f"rated_at {r['rated_at']!r} of the rating for packet {r['packet_id']!r} by "
                                     f"{r['rater_ref']!r} is in the future (this run's clock reads {now.isoformat(timespec='seconds')})")
                if at < first_export:
                    raise ValueError(f"rated_at {r['rated_at']!r} of the rating for packet {r['packet_id']!r} by "
                                     f"{r['rater_ref']!r} is before its packets were written ({first_export.isoformat()})")
                # The flags speak for --rater-ref alone, never for another rater.
                if "rater" not in r and statement is not None and r["rater_ref"] == args.rater_ref:
                    r["rater"] = statement
                if "rater" not in r:
                    raise ValueError(f"rating for packet {r['packet_id']!r} by {r['rater_ref']!r} states no role and "
                                     f"qualification: give its `rater` {{role, qualification, stated_by}}, or for "
                                     f"--rater-ref's ratings pass --rater-role, --rater-qualification and --stated-by")
                delivery = delivery_rated(delivered.get(r["packet_id"], []), at, r.get("packet_digest"))
                if delivery is None:
                    raise ValueError(f"no blind-packets record of this sample from before rated_at carries the digest "
                                     f"of packet {r['packet_id']!r}: run the week without --ratings again, give the reviewer "
                                     f"the packets it writes, and rate those")
                packet_digest = delivery[0]
                on_disk = packets / f"{r['packet_id']}.json"
                # The folder holds the latest delivery; a rating that names an earlier one is not of it.
                if (r.get("packet_digest") is None and on_disk.is_file()
                        and json_digest(json.loads(on_disk.read_text())) != packet_digest):
                    raise ValueError(f"the packet {on_disk} differs from the one the blind-packets record sealed; "
                                     f"a rating is of the packet that was delivered")
                new.append(r["packet_id"])
                rated_of[r["packet_id"]] = delivery
            summarized = sealed_summaries(records, spec["contract"], week_key,
                                          {b["judge_pin_digest"] for _, b in by_packet.values()})
            if new and summarized:
                raise ValueError(f"{week_key} is already summarized ({', '.join(summarized)}): packet(s) "
                                 f"{', '.join(new)} rated after that are not added")
            bindings = checked_bindings(args.controller_bindings,
                                        {r["rater_ref"] for r in ratings} | {v[2] for v in earlier.values()})
        except ValueError as e:
            raise EvidenceUnavailable(f"ratings refused: {e}") from e
        rated, rater_of = [], {}
        for r in ratings:
            rid, body = by_packet[r["packet_id"]]
            rated.append({"report_id": rid, "rating": r["rating"]})
            rater_of[rid] = r["rater_ref"]
        # A report rated in an earlier run and left out of this file still counts: it is sealed.
        for rid, (_, label, ref, _, _) in sorted(earlier.items()):
            if rid not in rater_of:
                rated.append({"report_id": rid, "rating": label})
                rater_of[rid] = ref
        log["rated"] = len(rated)
        log["shortfall"] = len(selected) - len(rated)
        # What the sealed ratings say about their raters (the one just sealed, or the earlier one that stands).
        log["raters"] = statements(
            [{"rater_ref": v[2], "rater": v[4]} for v in earlier.values()]
            + [{"rater_ref": r["rater_ref"], "rater": r["rater"]} for r in ratings
               if by_packet[r["packet_id"]][0] not in earlier])

        # 5. Agreement as k of n over the drawn sample; nothing else. The verb owns which pairs count
        # (capsule-cli judge/judge.go summarizeCalibration), so it gets every drawn report and every rating,
        # unfiltered, once per (pin, clause) group: it answers per pin and the record carries k of n per
        # clause. Every answer is checked before this run seals its new human-rating records, the summaries or the
        # weekly Close (the case set the resume path refreshes above is sealed earlier, as before).
        tallies, excluded = {}, {}
        try:
            for (pin, clause), (reports, group_ratings) in clause_groups(selected, rated).items():
                gdir = work / f"calibration-{pin[:16]}-{hashlib.sha256(clause.encode()).hexdigest()[:16]}"
                gdir.mkdir(parents=True, exist_ok=True)
                (gdir / "sampled-reports.json").write_text(json.dumps(reports))
                (gdir / "ratings.json").write_text(json.dumps(group_ratings))
                tally, counts = checked_tally(
                    run(ctl, "calibration", "summarize", str(gdir / "sampled-reports.json"), str(gdir / "ratings.json")),
                    pin, clause, reports, group_ratings)
                tallies[(pin, clause)] = tally
                for key, value in counts.items():
                    excluded.setdefault(pin, dict.fromkeys(EXCLUDED, 0))[key] += value
        except ValueError as e:
            raise EvidenceUnavailable(str(e)) from e
        for r in ratings:
            rid, body = by_packet[r["packet_id"]]
            if rid not in earlier:
                # Sealed at the time the rater rated, as given (its offset kept), not the week's end.
                record = human_rating_record(body["case_id"], week_key, rid, r["rating"], r["rater_ref"], r["rated_at"],
                                             r["rater"])
                request = seal_request(record["record_id"], operator, "evidencebook-skills/weekly-blind-expert",
                                       r["rated_at"], record)
                rubric = body.get("rubric")
                # What a rater judged from is the delivered packet, so the record that delivered it is cited: it
                # is in this book. The conversation is in the case's book, and a citation of it would leave every
                # bundle that carries the rating incomplete.
                packet_digest, delivery_id = rated_of[r["packet_id"]]
                name_judgment(request, r["rater"]["role"], r["rating"], "", delivery_id, rubric,
                              body["contract"], expert_parameters(packet_digest), publish_preimages=False)
                publish(ctl, profile, request, work, f"rating-{rid[:16]}")
        records = calibration_summaries(selected, tallies, spec["contract"], week_key, stamp)
        sampled_bodies = dict(selected)
        log["calibration_summaries"] = []
        for record in records:
            request = seal_request(record["record_id"], operator, "evidencebook-skills/weekly-blind-expert",
                                   stamp, record)
            own = raters_of_pin(rater_of, sampled_bodies, record["judge_pin"]["digest"])
            request["capsule"]["References"] = citations(
                manifest_id, {ref: d for ref, d in bindings.items() if ref in own})
            log["calibration_summaries"].append(publish(
                ctl, profile, request, work, f"calibration-summary-{record['judge_pin']['digest'][:16]}"))
        # This action ties the summaries to the sample they summarize (the manifest),
        # as the blind-packets action does.
        action("calibration-summary", inputs=[("sample_manifest", manifest_id)], output_digest=json_digest(log["calibration_summaries"]))
        # Per pin: k and n sum the clauses' scored pairs; the pairs the verb left out are counted, not dropped.
        log["agreement"] = [{"judge_pin_digest": pin,
                             "k": sum(k for (p, _), (k, _) in tallies.items() if p == pin),
                             "n": sum(n for (p, _), (_, n) in tallies.items() if p == pin),
                             **excluded.get(pin, dict.fromkeys(EXCLUDED, 0))}
                            for pin in sorted({p for p, _ in tallies})
                            if any(n for (p, _), (_, n) in tallies.items() if p == pin)
                            or any(excluded.get(pin, {}).values())]

        # 6. The week's Close; unilateral, no peer bundle is held.
        # The Close capsule is written on every call (capsulectl leaves the same bytes alone); its bundle
        # only while that file is missing, since each bundle commits a disclosure record. A run stopped
        # between the two files writes the missing one next time; a bundle of another record is replaced.
        capsule_out, bundle_out = out / "close.json", out / "close-bundle.json"
        close_args = ["book", "close", "--profile", profile, "--period", "week", "--date", str(day),
                      "--counterparty", spec["counterparty"], "--capsule-out", str(capsule_out)]
        closed = run(ctl, *close_args, *([] if bundle_out.is_file() else ["--bundle-out", str(bundle_out)]))
        if _bundle_root(bundle_out) != closed["record_id"]:
            if bundle_out.is_file():
                bundle_out.unlink()
            run(ctl, *close_args, "--bundle-out", str(bundle_out))
            if _bundle_root(bundle_out) != closed["record_id"]:
                raise EvidenceUnavailable(f"the bundle capsulectl wrote for the week's Close {closed['record_id']} "
                                          "does not have it as its root")
        log["close"] = {"record_id": closed["record_id"], "already_closed": closed["already_closed"],
                        "unilateral": not closed.get("peer_bundle"),
                        # capsulectl returns the reconciliation only on the call that closes the period.
                        "window": ([closed["reconciliation"]["from_seq"], closed["reconciliation"]["to_seq"]]
                                   if closed.get("reconciliation") else None),
                        "capsule": str(capsule_out), "bundle": str(bundle_out)}
    except EvidenceUnavailable as e:
        log["evidence_unavailable"] = str(e)
        print(json.dumps(log, indent=2))
        return 2
    finally:
        lock.close()
    (out / "run.json").write_text(json.dumps(log, indent=2))
    print(json.dumps(log, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
