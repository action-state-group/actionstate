#!/usr/bin/env python3
"""Judge a whole evidence-bundle/v2 file against a compiled pack's rows
(packs/everyday-rules/pack-source.yaml, compiled by compiler/pack_compile.py),
and write one Evidence Result v0 document plus its judge sidecar.

    python3 judge/judge_bundle.py --bundle BUNDLE.json --pack COMPILED.json \\
        --generated-at 2026-10-08T00:00:00Z --out RESULT.json [--capsule-id ID] \\
        [--rule-ids 8,9,26] [--judge-model-id jev-1.13.0]

writes RESULT.json and, next to it, RESULT.judge.json (see "Judge sidecar"
below). Without --out the Result goes to stdout and --sidecar PATH is required.

Bundle shape (evidence-bundle/v2 -- capsule-cli's `internal/cli/bundle.go`,
`AssembleBundle`): a top-level object with `bundle_kind`, `records` (a list of
capsule objects, each self-addressed by its own `capsule_id`), `completeness`
(`records_mode`, `payloads_mode`, `missing`), an optional `disclosures` object
keyed by `capsule_id` (present only when the bundle was assembled with
`--payloads all|selected`), and an optional `extensions` object -- deal-wide
context riding alongside the per-record disclosures, not scoped to any one
record. Confirmed real: `capsulectl deal report --bundle out.json` (capsule-cli
main, `internal/cli/deal_report.go`'s `dealReportBundle`) emits exactly this
shape, with `extensions["x-deal-v0"]` and every deal step's own disclosed
payload carrying a `x-deal-v0` sub-block (`internal/cli/assets/x-deal-v0.schema.json`)
under its own `disclosures[capsule_id]` entry -- run end to end against the
`skills/deal/demo/jet-ski` fixture (open, 4 notes, check, an unapproved act,
then `deal report`): a real 10-record bundle, not a hand-built stand-in.

By default (no --capsule-id) this script judges the WHOLE bundle: every
disclosed record's payload, plus the bundle's own `extensions` block, go to
the judge together as one batched request's shared disclosed_facts -- the
judge decides each row from whatever of the deal it was actually given, same
as a real `capsulectl deal` bundle discloses more than one record at once
(roughly 8 action records plus the deal's x-deal-v0 extension, not one).
`evidence[]` on a judged claim cites every record capsule_id that actually
contributed facts, not an arbitrary single one.

--capsule-id narrows the judged per-record facts to one specific record (for
focusing on one step, or re-judging after a later disclosure) -- never the
only way to call this script. The bundle's `extensions` still ride along
even when narrowed: they describe the deal as a whole, not any one record,
so there is no single record's worth of them to narrow to.

Fail-closed rules, never inferred:

  contradictory        completeness that is not a mapping, an unknown
  completeness         records_mode/payloads_mode, or payloads_mode "none"
                       beside a populated disclosures map: refused as bad
                       input (exit 1) before anything is judged.
  WITHHELD bundle      completeness.payloads_mode == "none" AND no
                       "disclosures" key at all (capsule-anchor's countersign
                       `parse_bundle` rule, reused verbatim). Checked first,
                       whatever --capsule-id says. Every in-scope row:
                       not_evaluable, reason "payload withheld". No judge call
                       is made at all.
  nothing disclosed    (whole-bundle mode only) no record in the bundle has a
                       non-empty entry in `disclosures` -- a
                       selectively-disclosed bundle that disclosed nothing
                       this script can use, or every disclosed entry being
                       `{}`. Every in-scope row: not_evaluable, reason "no
                       disclosed record in this bundle". Distinct from the
                       bundle being globally WITHHELD above.
  record not found     (--capsule-id narrowing only) the named capsule_id is
                       not in `records[]`. If it IS listed in
                       completeness.missing[], the reason is "record declared
                       missing"; otherwise "record not found in bundle".
                       Every in-scope row: not_evaluable, citing the root
                       record -- never an inferred verdict.
  declared incomplete  the bundle says records are missing
                       (completeness.records_mode "declared_incomplete", or a
                       non-empty completeness.missing): never judged as if it
                       were whole, narrowed or not. Every in-scope row:
                       not_evaluable, reason "bundle declares missing
                       records", citing abstention_citation()'s record.
                       Checked after the two narrowing reasons above for a
                       target that is itself absent.
  payload withheld     (--capsule-id narrowing only) the named record exists
                       in `records[]` but has no entry (or an empty one) in
                       `disclosures`. Every in-scope row: not_evaluable,
                       reason "payload withheld".
  absence over a       (after the judge answered) a judged record (the
  partly withheld      --capsule-id target, or every record of a whole-bundle
  bundle               run) commits to a payload member the bundle does not
                       carry (partly_withheld()): an out_of_scope answer is
                       recorded
                       not_evaluable with reason REASON_ABSENCE_WITHHELD, since
                       the situation may have arisen in a record the judge did
                       not see. Its sidecar still names the answer.
  nothing to cite      the bundle holds neither the --capsule-id record nor
                       its root record (an empty bundle among them): refused
                       as bad input, since every Result claim cites at least
                       one record (agent-action-capsule#353).

Only when none of the above applies does this script call the real (or mock)
judge: one jev_judge.judge_many() call, "disclosed_facts" mode
(judge/judges/jev_judge.py) -- transcript-blind, every in-scope row sharing
the same batched request's shared state, same cost-fix packs/airline-support-outcomes
uses for one conversation's criteria.

Every claim the judge actually ran on carries an `x-judge-pin` member {rule_id, pin_digest, pin} (the
judged-instrument pin, judge/instrument_pin.py: model_id,
prompt_template_hash, schema_hash, input_refs and model_hosting -- matching
capsule-engine PR #96's own judge_pin key set -- a `judged` claim names its
model and what it actually read, not only a policy digest) and cites every
bundle record it was actually judged from (evidence[] -- each record's own
capsule_id, the same self-addressing the bundle itself uses). The pin's own
input_refs is a DIFFERENT set: the normalized action fields (capsule-engine
#96's own closed vocabulary) ANY judged clause in this call declares its
prompt reads (declared_input_refs(), below -- the UNION of every selected
clause's own packs/everyday-rules/pack-source.yaml `judge_input_refs`, never
a record or capsule_id). This is scoped to the whole batched call, not to
one claim alone: judge_batch's one shared jev_judge.judge_many() request
(every in-scope clause sharing the same disclosed_facts in one call) seals
one pin, so every claim from that call carries the identical pin -- a claim
for a clause that itself declares no judge_input_refs still carries the
batch's pin, same as it was decided from the batch's one shared request, not
a request of its own. A reader of the pin alone learns what kind of fact
THIS CALL's shared judge request could read from, across every clause
batched into it; evidence[] on each claim itself still says WHICH record
that specific claim was actually judged from. The judged selection
(`judged_selection`: the rows sent, in order, and which came back out_of_scope;
claims[] also holds the rows outside --rule-ids, which were not sent) is recorded in the judge sidecar, not the Result, so a
reader holding the pack, the Result and its sidecar recomputes the pin's
prompt_template_hash and input_refs without being told which rows were asked.
A fail-closed abstention
(withheld/missing/undisclosed, above) carries no pin: no model was ever
consulted, so no judge identity is sealed on it -- only the reason. Its
evidence[] cites only the record the run was asked about: the --capsule-id
record when the bundle holds it, otherwise the bundle's root record, since
every claim cites at least one record (agent-action-capsule#353). A bundle
holding neither is refused, before the judge is consulted. A call
whose selected clauses declare no normalized action field at all cannot
seal an honest pin; run() refuses it as a BadInput, before the judge is
ever consulted, rather than invent a field name or omit the pin silently
(see build_judge_pin()).

No forbidden vocabulary: every string this script emits (rationale, reasons) is
either the judge's own answer or one of the fixed reason strings above -- checked
by compiler/tests/test_forbidden_vocabulary.py against compiler/vocab/forbidden-vocabulary.yaml.

Judge sidecar: the Result document carries only the top-level keys of the
evidence-result-v0 schema's EvidenceResult (result_version, generated_at,
claims, aggregate, view). What the judge run adds beside it goes in a sidecar
file, by default `<result>.judge.json` next to the Result (RESULT.json ->
RESULT.judge.json):

    {"spec_version": "judge-sidecar/v1",
     "result_sha256": "<sha256 hex of the exact Result bytes written>",
     "instruction_template_digest": "<jev_judge's disclosed_facts digest>",
     "judge_source_sha256": "<sha256 hex of judge/judges/jev_judge.py's bytes>",
     "judged_selection": {"rule_ids": [...], "requirement_refs": [...],
                          "out_of_scope": [...], "allow_out_of_scope": <the pack's switch>}}

spec_version names the format and its version in one value, as this repo's
other formats do (presentation/v1, clause-report/v1); a reader refuses one
it does not know. The sidecar cites its Result by digest, never by path: a
sidecar whose result_sha256 does not match the Result in hand is not that
Result's sidecar.
judged_selection.requirement_refs and .out_of_scope hold the compiled pack's
clause ids. instruction_template_digest is
jev_judge.instruction_template_digest("disclosed_facts") of the judge that
produced the Result, the part of the judge prompt_template_hash folds in.
judge_source_sha256 is the sha256 of that judge's judge/judges/jev_judge.py
bytes: the file that renders every question (build_eval) and computes
prompt_template_hash. Recomputing the pin needs that file exactly, and the
sidecar names it by digest rather than leave it to a guess; its questions are
jevals.ChoiceEval subclasses, so use the jevals version pinned in that
revision's scripts/skills-requirements.txt. An abstention document (every row not_evaluable, no judge call) gets a
sidecar too: its judged_selection is the selection asked for, not rows sent,
its out_of_scope is empty, no claim carries a judge_pin, and its
instruction_template_digest and judge_source_sha256 are those of the judge in
the tree, which did not run. The sidecar is
moved into place before the Result is published (both are staged first), so
a failed write never leaves a Result without its sidecar.

Exit codes: 0 on a successful run (whatever the verdicts, out_of_scope on every
selected row included: each is an out_of_scope claim), 1 on a malformed request
(the "bad input" cases above), 2 on a judge backend failure, an answer outside
the verdicts offered included (out_of_scope from a pack whose switch is off: the
jev_judge adapter refuses it; result_v0 refuses it again should any answer get
past). Never a guessed verdict; never a partial document on stdout.

    JEV_JUDGE_BACKEND=mock python3 judge/judge_bundle.py --bundle ... --pack ...
"""
import pathlib as _pl, sys as _sys
_sibling_dirs = ('../compiler', '../compiler/studio', 'judges',)  # code folders this module imports from; one flat import namespace
for _rel in _sibling_dirs:
    _p = str((_pl.Path(__file__).resolve().parent / _rel).resolve())
    if _p not in _sys.path:
        _sys.path.append(_p)

import argparse
import hashlib
import json
import os
import re
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent / "judges"))

from capsulectl_calls import EvidenceUnavailable  # noqa: E402
from evidence_contract import grants_out_of_scope  # noqa: E402
import deal_store  # noqa: E402
import file_check  # noqa: E402
import pack_compile  # noqa: E402
import instrument_pin  # noqa: E402
import jev_judge  # noqa: E402
import pack_approval  # noqa: E402
from result_v0 import build_result_v0, contract_dates, report_title  # noqa: E402
from rollup import RollupError  # noqa: E402
from run_daily import _call_judge, effective_claim, effective_tier, judged_answer, valid_verdicts  # noqa: E402
from judge_pin import DEFAULT_JUDGE_TIMEOUT  # noqa: E402

BUNDLE_KIND = "evidence-bundle/v2"
# The judge sidecar's format id and version (see "Judge sidecar" above). A
# public format: any change to its keys or their meaning is a new version.
JUDGE_SIDECAR_VERSION = "judge-sidecar/v1"
# A --judge-cmd run's sidecar: judge_source_sha256 is null, so it is a new version.
COMMAND_SIDECAR_VERSION = "judge-sidecar/v2"

REASON_PAYLOAD_WITHHELD = "payload withheld"
REASON_RECORD_DECLARED_MISSING = "record declared missing"
REASON_RECORD_NOT_FOUND = "record not found in bundle"
REASON_NOTHING_DISCLOSED = "no disclosed record in this bundle"
REASON_NOT_SELECTED = "not judged in this run: outside the --rule-ids selection"
REASON_BUNDLE_INCOMPLETE = "bundle declares missing records"
REASON_ABSENCE_WITHHELD = ("judged out_of_scope, but the bundle withholds some records' payloads, "
                           "so the situation may have arisen in one the judge could not read")

REASON_DEAL_OPEN = "not judged: the deal is not closed, and a judge never answers before payment"
REASON_CODE_NOT_RUN = "no code check answered this rule, and only a code check decides it"
# A check ran from a tool that sends no notes of the agent's work, so this rule was not looked at (#3628).
REASON_OLDER_TOOL = "not checked by this version: the tool sent no notes of what the agent did before the purchase"
# The deal took a purchase no Everyday check ran for (#3628); never the line of a deal with no purchase.
CODE_PURCHASE_NOT_CHECKED = "no check ran before a purchase, so what was recorded before it was not looked at"
# The check ran and could not decide: the records were found (INSUFFICIENT), unlike the abstentions above.
CODE_COULD_NOT_DECIDE = "the code check could not decide this rule, and only a code check decides it"

# actionstate#2875: the holder's own bundle carries what the code checks answered, one entry per rule of the
# Everyday ruleset ({"rule", "rule_id", "answer", "record"}), and whether the deal is closed.
CODE_CHECKS_EXTENSION = "x-deal-code-checks/v0"
# The documents the holder kept on the deal, with their bytes (actionstate#4573):
# the holder's own copy's alone, and never sent to a model.
KEPT_DOCUMENTS_EXTENSION = "x-deal-kept-documents/v0"
# The members of the bundle the judge request leaves out.
NOT_JUDGED_EXTENSIONS = (CODE_CHECKS_EXTENSION, KEPT_DOCUMENTS_EXTENSION)
# The only pack whose rows are the Everyday ruleset's: a rule number of another pack means another rule.
# A code answer and the verdict it is claimed as; a judged answer never replaces one.
CODE_VERDICTS = {"pass": "met", "fail": "not_met", "not_applicable": "out_of_scope"}
# The answers a judge may fill in, after the fact only: the code check could not say, or none measures the rule.
CODE_OPEN = ("not_evaluable", "not_run")

RECORDS_MODES = ("complete", "declared_incomplete")
PAYLOADS_MODES = ("none", "selected", "all")


class BadInput(Exception):
    """Malformed input -- refused before anything is judged."""


class JudgeBackendFailure(Exception):
    """The judge backend itself failed (not a malformed request)."""


def load_json(path, what, **options):
    try:
        return json.loads(pathlib.Path(path).read_text(), **options)
    except OSError as e:
        raise BadInput(f"cannot read {what} {path!r}: {e}")
    except json.JSONDecodeError as e:
        raise BadInput(f"{what} {path!r} is not valid JSON: {e}")


def check_pack(pack, where):
    """Every clause this script will read carries the fields it reads: an id, a
    claim and a check_id (request_clauses() sends all three to the judge), and a
    tier, with a well-formed tier_switch if any (select_clauses() reads both)."""
    if not isinstance(pack, dict) or not isinstance(pack.get("clauses"), list) or not pack["clauses"]:
        raise BadInput(f"pack {where!r} carries no clauses -- not a compiled pack")
    for clause in pack["clauses"]:
        if not isinstance(clause, dict) or not clause.get("id") or not clause.get("claim"):
            raise BadInput(f"pack {where!r} carries a clause with no id/claim: {clause!r}")
        if not isinstance(clause.get("check_id"), str) or not clause["check_id"]:
            raise BadInput(f"pack {where!r} carries a clause with no check_id: {clause['id']!r}")
        # select_clauses() reads the effective tier (run_daily.effective_tier)
        if not isinstance(clause.get("tier"), str) or clause["tier"] not in pack_compile.TIERS:
            raise BadInput(f"pack {where!r} clause {clause['id']!r} has tier {clause.get('tier')!r}, "
                           f"not one of {sorted(pack_compile.TIERS)}")
        switch = clause.get("tier_switch")
        if switch is not None and not (isinstance(switch, dict) and isinstance(switch.get("flag"), str)
                                       and isinstance(switch.get("tier_when_on"), str)
                                       and switch["tier_when_on"] in pack_compile.TIERS):
            raise BadInput(f"pack {where!r} clause {clause['id']!r} has a malformed tier_switch: {switch!r}")
    return pack


def load_pack(path):
    return check_pack(load_json(path, "pack"), path)


def select_clauses(pack, rule_ids):
    """Every tier:judged clause, or the --rule-ids subset of them (matched against
    each clause's own `rule_id`, packs/pack_compile.py's pass-through field --
    never the compound clause id, which is an implementation detail of how the
    pack groups its checks). Refuses a requested rule id that names no clause at
    all, rather than silently judging fewer rows than asked for; refuses a
    repeated rule id too, rather than silently judging (and claiming) the same
    row twice. An empty (but not None) rule_ids -- e.g. a malformed --rule-ids
    "," on the CLI -- is refused the same way, rather than silently judging
    zero rows and only surfacing as a confusing judge-backend failure later.
    Judged means the clause's effective tier (run_daily.effective_tier: its
    tier_switch applied), the tier its contract requirement states."""
    switches = pack.get("switches") or {}
    judged = [c for c in pack["clauses"] if effective_tier(c, switches) == "judged"]
    if rule_ids is None:
        return judged
    if not rule_ids:
        raise BadInput("--rule-ids named no rule id at all")
    wanted = set(rule_ids)
    by_rule_id = {c["rule_id"]: c for c in judged if c.get("rule_id")}
    unknown = sorted(wanted - set(by_rule_id))
    if unknown:
        raise BadInput(f"--rule-ids names rule(s) this pack has no judged clause for: {unknown!r}")
    duplicates = sorted({r for r in rule_ids if rule_ids.count(r) > 1})
    if duplicates:
        raise BadInput(f"--rule-ids repeats rule(s) {duplicates!r}; each rule_id must be named at most once")
    return [by_rule_id[r] for r in rule_ids]


def bundle_as_sent(raw):
    """The bundle as the file has it, before load_bundle takes anything out."""
    return json.loads(raw.decode("utf-8"))


def load_bundle(path, raw=None):
    """The bundle at path, its carried payloads checked (actionstate#3799): one that does not hash to its name, or
    a key given twice, is refused before anything reads it; one no record names is dropped, and said, so the judge
    never reads it."""
    try:
        if raw is None:
            bundle = load_json(path, "bundle", object_pairs_hook=deal_store.no_duplicate_keys)
        else:
            bundle = json.loads(raw.decode("utf-8"), object_pairs_hook=deal_store.no_duplicate_keys)
    except json.JSONDecodeError as e:
        raise BadInput(f"bundle {path!r} is not valid JSON: {e}")
    except ValueError as e:
        raise BadInput(f"bundle {path!r}: {e}")
    if not isinstance(bundle, dict) or bundle.get("bundle_kind") != BUNDLE_KIND:
        raise BadInput(f"bundle {path!r} is not a {BUNDLE_KIND} bundle "
                       f"(bundle_kind={bundle.get('bundle_kind') if isinstance(bundle, dict) else None!r})")
    drop_unnamed_payloads(bundle, f"bundle {path!r}: ")
    held = (bundle.get("extensions") or {}).get(deal_store.PAYLOADS_EXTENSION) or {}
    for digest, record in deal_store.committed_payloads(bundle).items():
        if digest not in held:
            print(f"note: this file does not carry the contents of record {record[:8]}; the judge rules without them",
                  file=sys.stderr)
    return bundle


def drop_unnamed_payloads(bundle, where=""):
    """Refuse a carried payload that does not hash to its name, and take out of `bundle` any no record names."""
    try:
        unnamed = deal_store.carried_payloads(bundle)[1]
    except ValueError as e:
        raise BadInput(f"{where}{e}")
    for digest in unnamed:
        del bundle["extensions"][deal_store.PAYLOADS_EXTENSION][digest]
        print(f"note: no record in this file names the contents filed as {digest[:8]}; the judge is not given them",
              file=sys.stderr)


def completeness_of(bundle):
    """bundle.completeness, checked: a mapping (absent reads as {}), records_mode
    and payloads_mode each absent or a known value, missing absent or a list,
    and never payloads_mode "none" beside a populated disclosures map -- a
    bundle that says it disclosed no payloads and then discloses some
    contradicts itself, and which half to believe is not this script's call."""
    completeness = bundle.get("completeness")
    if completeness is None:
        completeness = {}
    if not isinstance(completeness, dict):
        raise BadInput(f"bundle.completeness must be a mapping, got {type(completeness).__name__}")
    for key, known in (("records_mode", RECORDS_MODES), ("payloads_mode", PAYLOADS_MODES)):
        if key in completeness and completeness[key] not in known:
            raise BadInput(f"bundle.completeness.{key} {completeness[key]!r} is not one of {list(known)}")
    if "missing" in completeness and not isinstance(completeness["missing"], list):
        raise BadInput("bundle.completeness.missing must be a list")
    if completeness.get("payloads_mode") == "none" and bundle.get("disclosures"):
        raise BadInput("bundle.completeness.payloads_mode is \"none\" but bundle.disclosures discloses "
                       "payloads: the bundle contradicts itself")
    return completeness


def declares_incomplete(bundle):
    """True when the bundle itself says records are missing: records_mode
    "declared_incomplete", or a non-empty completeness.missing. Such a bundle is
    never judged as if it were whole -- a missing record may be exactly the one
    a rule turns on."""
    completeness = completeness_of(bundle)
    return completeness.get("records_mode") == "declared_incomplete" or bool(completeness.get("missing"))


def is_withheld(bundle):
    """capsule-anchor's countersign `parse_bundle` rule, reused verbatim: a bundle
    is WITHHELD when completeness.payloads_mode is "none" and it carries no
    `disclosures` key at all (not merely an empty one -- key absence is the
    signal)."""
    return completeness_of(bundle).get("payloads_mode") == "none" and "disclosures" not in bundle


def _bundle_records(bundle):
    records = bundle.get("records")
    if not isinstance(records, list):
        raise BadInput("bundle.records must be a list")
    return records


def _bundle_disclosures(bundle):
    disclosures = bundle.get("disclosures")
    if disclosures is not None and not isinstance(disclosures, dict):
        raise BadInput("bundle.disclosures must be a mapping")
    for cid, entry in (disclosures or {}).items():
        # an entry maps payload member -> value; partly_withheld() reads its keys
        if not isinstance(entry, dict):
            raise BadInput(f"bundle.disclosures[{cid!r}] must be a mapping, got {type(entry).__name__}")
    return disclosures or {}


def disclosed_records(bundle):
    """{capsule_id: facts} for every record in bundle.records[] that is both
    self-addressed (carries its own non-empty capsule_id) and meaningfully
    disclosed (a non-empty entry in bundle.disclosures) -- the whole-bundle
    default's "every disclosed record". A record with no capsule_id, no
    disclosure entry, or an explicitly-disclosed-but-empty ({}) one
    contributes nothing: this is never "every record", only every one this
    script can actually read something from."""
    disclosures = _bundle_disclosures(bundle)
    out = {}
    for r in _bundle_records(bundle):
        if not isinstance(r, dict):
            continue
        cid = r.get("capsule_id")
        if not cid:
            continue
        facts = disclosures.get(cid)
        if facts:
            out[cid] = facts
    return out


def resolve_target(bundle, capsule_id):
    """(record_or_None, reason_or_None). Only called when --capsule-id narrows
    to one specific record. reason is set exactly when record is None:
    REASON_RECORD_DECLARED_MISSING if completeness.missing[] names the target,
    REASON_RECORD_NOT_FOUND otherwise."""
    records = _bundle_records(bundle)
    record = next((r for r in records if isinstance(r, dict) and r.get("capsule_id") == capsule_id), None)
    if record is not None:
        return record, None
    missing = completeness_of(bundle).get("missing") or []
    reason = REASON_RECORD_DECLARED_MISSING if capsule_id in missing else REASON_RECORD_NOT_FOUND
    return None, reason


#: The evidence state each abstention reaches (Evidence Result v0 section 1; Sherlock2, evidence-network, 2026-12-15):
#: GAP when the evaluation established that no record the rule needs was found (a withheld payload, nothing
#: disclosed, a record not in the bundle, an absence set aside because payloads are withheld); UNKNOWN when it could
#: not establish whether such a record exists (declared missing, a bundle that declares missing records, a rule
#: this run did not select).
ABSTENTION_STATE = {
    REASON_PAYLOAD_WITHHELD: "GAP", REASON_NOTHING_DISCLOSED: "GAP", REASON_RECORD_NOT_FOUND: "GAP",
    REASON_ABSENCE_WITHHELD: "GAP", REASON_RECORD_DECLARED_MISSING: "UNKNOWN",
    REASON_BUNDLE_INCOMPLETE: "UNKNOWN", REASON_NOT_SELECTED: "UNKNOWN", REASON_DEAL_OPEN: "UNKNOWN",
    REASON_CODE_NOT_RUN: "UNKNOWN",
    REASON_OLDER_TOOL: "UNKNOWN",
}


def abstention_withheld(reason, bundle_has_records):
    """Whether an abstention means the evidence exists but is withheld (the claim's status WITHHELD), not that
    none was found (NOT_FOUND), for the reasons whose state is GAP (Sherlock2, evidencebook#1906, 2026-12-15):
    a withheld payload, an absence set aside because payloads are withheld, and nothing disclosed from a bundle
    that does hold records."""
    if reason in (REASON_PAYLOAD_WITHHELD, REASON_ABSENCE_WITHHELD):
        return True
    return reason == REASON_NOTHING_DISCLOSED and bundle_has_records


def not_evaluable_answers(clauses, reason, bundle_has_records=False):
    answer = {"verdict": "not_evaluable", "rationale": reason, "evidence_state": ABSTENTION_STATE[reason]}
    if abstention_withheld(reason, bundle_has_records):
        answer["withheld"] = True
    return {c["id"]: dict(answer) for c in clauses}


def allows_out_of_scope(pack):
    """The pack's out_of_scope_verdict switch: whether the judge is offered out_of_scope
    at all. The same value goes into the judge request, the pin and the sidecar."""
    return bool((pack.get("switches") or {}).get("out_of_scope_verdict"))


def _committed_members(record):
    """The payload members a record commits to: agent_input and agent_output, each
    where model_attestation.compute_attestation carries its digest (capsule-cli
    cli/bundle.go committedEligibleMembers); None when the record states no
    compute_attestation, so what it commits to is unknown."""
    attestation = record.get("model_attestation")
    compute = attestation.get("compute_attestation") if isinstance(attestation, dict) else None
    if not isinstance(compute, dict):
        return None
    return [m for m in ("agent_input", "agent_output") if isinstance(compute.get(f"{m}_digest"), str)]


def partly_withheld(bundle, capsule_id=None):
    """True when payload material the judged records commit to is not in the bundle,
    so an out_of_scope answer over what the judge read is not a claim that the
    situation never arose. The judged records are the --capsule-id target, or every
    record of a whole-bundle run. A record withholds when a member it commits to
    (_committed_members) is missing from its disclosure entry; a record stating no
    commitments withholds when the bundle suppresses any field, or, when payloads_mode
    is not "all", when it has no payload the judge can read. Under "all" with
    nothing suppressed, capsulectl refuses to emit a bundle missing a committed
    member, and a record with no disclosure entry has nothing to withhold."""
    completeness = completeness_of(bundle)
    suppressed = bool(completeness.get("suppressed_fields"))
    every_payload = completeness.get("payloads_mode") == "all"
    disclosures = _bundle_disclosures(bundle)
    records = [r for r in _bundle_records(bundle) if isinstance(r, dict)]
    if capsule_id:
        records = [r for r in records if r.get("capsule_id") == capsule_id]
    for record in records:
        entry = disclosures.get(record.get("capsule_id")) or {}
        committed = _committed_members(record)
        if committed is not None:
            if any(m not in entry for m in committed):
                return True
        elif suppressed or (not every_payload and not entry):
            return True
    return False


def set_case_books(bundle):
    """(listed, carried) case books when the bundle's root is a readable case_set record (report/go/caseset.go), else
    None. A case_set's statement is its record header, disclosed as agent_input. A listed book is carried when the
    payload its case_bundle record commits is in the bundle's evidencebook/payloads extension."""
    disclosures = _bundle_disclosures(bundle)
    def header_of(record_id):
        entry = disclosures.get(record_id) if isinstance(record_id, str) else None
        header = entry.get("agent_input") if entry else None
        return header if isinstance(header, dict) else {}
    header = header_of(bundle.get("root"))
    statement = header.get("statement")
    cases = statement.get("cases") if isinstance(statement, dict) else None
    if header.get("record_type") != "case_set" or not isinstance(cases, list):
        return None
    extensions = bundle.get("extensions")
    held = extensions.get("evidencebook/payloads") if isinstance(extensions, dict) else None
    carried = 0
    for case in cases:
        record = header_of(case.get("record") if isinstance(case, dict) else None)
        commitments = record.get("payload_commitments")
        # As CheckCaseSet reads it: a case_bundle record with exactly one commitment.
        carried += (record.get("record_type") == "case_bundle" and isinstance(commitments, list) and len(commitments) == 1
                    and isinstance(commitments[0], str) and isinstance(held, dict) and commitments[0] in held)
    return len(cases), carried


def abstention_citation(bundle, capsule_id):
    """The one record a not_evaluable claim without a judged read cites: every
    Result claim cites at least one record (agent-action-capsule#353). A
    --capsule-id run cites the record it was asked about when the bundle holds
    it; otherwise the claim cites the bundle's root record. None when the bundle
    holds neither, so there is nothing honest to cite."""
    held = {r.get("capsule_id") for r in _bundle_records(bundle) if isinstance(r, dict)}
    if capsule_id and capsule_id in held:
        return capsule_id
    root = bundle.get("root")
    return root if isinstance(root, str) and root in held else None


def request_clauses(clauses):
    """The clause objects one judge_many() request carries: exactly what
    build_judge_pin() hashes, so the pin covers the questions the judge was
    actually sent."""
    return [{"id": c["id"], "check_id": c["check_id"], "claim": c["claim"],
             "never_out_of_scope": c.get("never_out_of_scope", False)} for c in clauses]


class CommandJudge:
    """A --judge-cmd, run_daily.py's contract, in place of the Jev judge: the person's own pinned model
    (judge/judges/cli_judge.py) judges, and the pin names the model id they gave and the instructions the
    command says it sends for disclosed_facts. Every failure of the command is a JudgeBackendFailure."""

    def __init__(self, cmd, model_id, timeout=DEFAULT_JUDGE_TIMEOUT):
        self.cmd, self.timeout = cmd, timeout
        described = self._call({"describe": True, "mode": "disclosed_facts"})
        digest = described.get("instruction_template_digest") if isinstance(described, dict) else None
        if not isinstance(digest, str) or not re.fullmatch(r"[0-9a-f]{64}", digest):
            raise JudgeBackendFailure("the judge command does not say which instructions it sends "
                                      "(no instruction_template_digest)")
        pinned = described.get("pinned_model")
        if pinned is not None and pinned != model_id:
            raise JudgeBackendFailure(f"the judge command judges with {pinned!r}, not --judge-model-id {model_id!r}")
        self.instruction_template_digest = digest

    def _call(self, request):
        try:
            return _call_judge(self.cmd, request, self.timeout)
        except EvidenceUnavailable as e:
            raise JudgeBackendFailure(str(e))

    def judge_many(self, request):
        parsed = self._call(request)
        answers = parsed.get("answers") if isinstance(parsed, dict) else None
        asked = {c["id"] for c in request["clauses"]}
        if not isinstance(answers, dict) or set(answers) != asked:
            raise JudgeBackendFailure(f"the judge command did not answer exactly the rules it was asked: {parsed!r}")
        if not all(isinstance(a, dict) and isinstance(a.get("rationale"), str) for a in answers.values()):
            raise JudgeBackendFailure(f"the judge command answered without a rationale: {parsed!r}")
        try:
            return {c["id"]: judged_answer(answers.get(c["id"]), valid_verdicts(c, request["allow_out_of_scope"]))
                    for c in request["clauses"]}
        except EvidenceUnavailable as e:
            raise JudgeBackendFailure(str(e))


def code_checks(bundle, prefix):
    """(closed, {rule number as a string: entry}) from the bundle's code-check extension, or None for a bundle
    without it (an older one). Where no Everyday check ran (ruleset_id null, rules empty) there is no entry, and
    `closed` still holds. A malformed extension is refused: a code answer is never guessed."""
    extensions = bundle.get("extensions")
    if not isinstance(extensions, dict) or CODE_CHECKS_EXTENSION not in extensions:
        return None
    value = extensions[CODE_CHECKS_EXTENSION]
    rules = value.get("rules") if isinstance(value, dict) else None
    if not isinstance(rules, list) or not isinstance(value.get("closed"), bool):
        raise BadInput(f"{CODE_CHECKS_EXTENSION} needs `closed` (true or false) and a `rules` list")
    ruleset = value.get("ruleset_id")
    if ruleset is None and not rules:
        return value["closed"], {}
    # With no check run there is no ruleset, and the only list there can be is rule 28's entry saying so.
    only = rules[0] if len(rules) == 1 and isinstance(rules[0], dict) else {}
    unchecked = ruleset is None and value.get("definition_digest") is None and (
        only.get("rule"), only.get("rule_id"), only.get("answer"), only.get("not_evaluable_reason"), only.get("verdict")
    ) == (28, "r28-record-how-the-purchase-was-chosen", "not_evaluable", "purchase_not_checked", None)
    if not unchecked and (not isinstance(ruleset, str) or not ruleset.startswith(prefix)):
        raise BadInput(f"{CODE_CHECKS_EXTENSION}: ruleset_id {ruleset!r} is not one of the pack's {prefix!r} rulesets")
    held = {r["capsule_id"] for r in _bundle_records(bundle)
            if isinstance(r, dict) and isinstance(r.get("capsule_id"), str) and r["capsule_id"]}
    by_rule = {}
    for entry in rules:
        rule, answer = (entry.get("rule"), entry.get("answer")) if isinstance(entry, dict) else (None, None)
        if not isinstance(rule, int) or answer not in (*CODE_VERDICTS, *CODE_OPEN) or str(rule) in by_rule:
            raise BadInput(f"{CODE_CHECKS_EXTENSION}: a rules entry is malformed or repeats a rule: {entry!r}")
        if entry.get("approval", "unknown") not in ("given", "missing", "unknown"):
            raise BadInput(f"{CODE_CHECKS_EXTENSION}: rule {rule}'s approval is given, missing or unknown: {entry!r}")
        if answer == "not_run":
            # A check that did not run names no record the reader is held to: none is ever cited for it.
            entry = {k: v for k, v in entry.items() if k != "record"}
        else:
            if not str(entry.get("rule_id", "")).startswith(f"r{rule:02d}-"):
                raise BadInput(f"{CODE_CHECKS_EXTENSION}: rule {rule} names no rule_id of its own: {entry!r}")
            if not isinstance(entry.get("record"), str) or entry["record"] not in held:
                raise BadInput(f"{CODE_CHECKS_EXTENSION}: rule {rule} rests on a record the bundle does not hold")
        by_rule[str(rule)] = entry
    return value["closed"], by_rule


def code_verdict(entry, asks_first):
    """The verdict a code check's entry gives its rule, or None when it cannot say. A rule that asks first (#2875):
    `fail` says asking was needed, so the person's yes decides (`approval`), and `pass` says it was not."""
    answer = entry["answer"] if entry else "not_run"
    if not asks_first:
        return CODE_VERDICTS.get(answer)
    if answer == "fail":
        return {"given": "met", "missing": "not_met"}.get(entry.get("approval"))
    return "out_of_scope" if answer in ("pass", "not_applicable") else None


def half_code_part(entry, clause):
    """What the code check decided of a rule_half row's own part (#2875): "met", "not_met", "skip" (the whole rule
    does not apply) or "undecided" (no check ran, or it could not say)."""
    answer = entry["answer"] if entry else "not_run"
    if answer == "fail" and clause.get("on_code_fail") == "judge":
        return "met"  # the check's flag does not decide this row: the judge's answer does
    if answer == "not_applicable":
        return "skip" if clause.get("on_code_not_applicable") == "rule_not_applicable" else "met"
    if answer == "pass":
        return "met"
    return code_verdict(entry, clause.get("asks_first")) or "undecided"


def both_parts(answer, part, entry, said=None):
    """A rule_half row's verdict from the judge's answer on its own part and the code check's on the other: met
    only when both are met. Where the code part is met the judge decides the row, and the reader gets the judge's
    reason alone (after the sentence about their yes, when the row asked). Otherwise the rationale names both, who
    decided each, and the part left undecided."""
    if part == "met":
        rationale = answer.get("rationale") or ""
        if said:  # labelled, or the sentence about the yes reads as the row's verdict
            rationale = f"{said} The judge's part: {rationale or answer['verdict']}"
        combined = {**answer, "rationale": rationale}
        if answer["verdict"] == "not_evaluable" and "evidence_state" not in combined:
            combined["evidence_state"] = "INSUFFICIENT"
        return combined
    code = f"code check: {entry['answer']} ({entry.get('rule_id')})" if entry and entry["answer"] != "not_run" \
        else "code check: not run"
    code = said or code
    verdict = answer["verdict"]
    undecided = []
    if part == "undecided" and verdict == "met":
        undecided.append("the code part")
        verdict = "not_evaluable"
    if answer["verdict"] == "not_evaluable":
        undecided.append("the judged part")
    joined = " " if said else "; "
    rationale = f"{code}{joined}judge: {answer['verdict']}. {answer.get('rationale', '')}".strip()
    if undecided:
        rationale += f" Undecided: {' and '.join(undecided)}."
    combined = {**answer, "verdict": verdict, "rationale": rationale}
    if verdict == "not_evaluable" and "evidence_state" not in combined:
        combined["evidence_state"] = "INSUFFICIENT"
    return combined


def judged_book_digest(bundle):
    """The sha256 of the JCS bytes of the deal book the run judged, so a reader can refuse a Result made before
    the deal changed; None for a bundle with no x-deal-v1 book. Integers and strings only, so sorted-key compact
    JSON is the JCS form."""
    block = (bundle.get("extensions") or {}).get("x-deal-v1")
    book = block.get("book") if isinstance(block, dict) else None
    if not isinstance(book, dict):
        return None
    return hashlib.sha256(json.dumps(book, sort_keys=True, separators=(",", ":"),
                                     ensure_ascii=False).encode()).hexdigest()


def asked_sentence(entry, clause, other_reader=False):
    """What the reader gets for a flagged action of a rule that asks first, or None for any other answer. The holder
    reads "your yes"; a Result made for another party reads "the holder's yes" (#2987)."""
    about = clause.get("asked_about")
    if not (about and clause.get("asks_first") and entry and entry["answer"] == "fail"):
        return None
    yes, said = ("the holder's", "the holder said") if other_reader else ("your", "you said")
    owned = yes[0].upper() + yes[1:]
    return {"given": f"{owned} yes to {about} is on record.",
            "missing": f"{about[0].upper()}{about[1:]} went ahead without {yes} yes on record."}.get(
                entry.get("approval"), f"The record doesn't say whether {said} yes to {about}.")


def code_answer(entry, clause=None, other_reader=False):
    clause = clause or {}
    said = asked_sentence(entry, clause, other_reader)
    return {"verdict": code_verdict(entry, clause.get("asks_first")),
            "rationale": said or f"answered by the code check: {entry['answer']} ({entry['rule_id']})",
            "record": entry["record"]}


def judge_bundle(bundle, clauses, capsule_id, judge_model_id, allow_out_of_scope, backend=None, command=None):
    """The fail-closed decision tree: withheld bundle first (whatever
    --capsule-id says), then -- narrowed to one record or not -- a
    missing/undisclosed/empty record, then (only then) an actual judge call.
    Returns (answers, target_ids, actually_judged): target_ids is the sorted
    list of record capsule_ids the facts actually came from (empty on every
    fail-closed abstention path -- no model was ever consulted, so no claim
    from this call may carry a judge_pin_digest -- see run())."""
    drop_unnamed_payloads(bundle)  # here too: a caller may hand a bundle it did not load
    if is_withheld(bundle):
        return not_evaluable_answers(clauses, REASON_PAYLOAD_WITHHELD), [], False

    if capsule_id:
        record, reason = resolve_target(bundle, capsule_id)
        if record is None:
            return not_evaluable_answers(clauses, reason), [], False

    if declares_incomplete(bundle):
        return not_evaluable_answers(clauses, REASON_BUNDLE_INCOMPLETE), [], False

    if capsule_id:
        facts = _bundle_disclosures(bundle).get(capsule_id) or None
        if facts is None:
            return not_evaluable_answers(clauses, REASON_PAYLOAD_WITHHELD), [], False
        facts_by_id = {capsule_id: facts}
    else:
        facts_by_id = disclosed_records(bundle)
        if not facts_by_id:
            return not_evaluable_answers(clauses, REASON_NOTHING_DISCLOSED, bool(_bundle_records(bundle))), [], False

    target_ids = sorted(facts_by_id)
    # The judge never reads what the code checks answered, nor the documents
    # the holder kept: they may hold an address, and their bytes are no fact to judge.
    extensions = {k: v for k, v in (bundle.get("extensions") or {}).items() if k not in NOT_JUDGED_EXTENSIONS}
    request = {
        "clauses": request_clauses(clauses),
        "disclosed_facts": {"records": facts_by_id, "extensions": extensions},
        "judge_model_id": judge_model_id,
        "allow_out_of_scope": allow_out_of_scope,
    }
    if command is not None:
        # Sent in the order the pin hashes, so two selections that pin alike were asked alike.
        request["clauses"] = sorted(request["clauses"], key=lambda c: c["id"])
        return command.judge_many(request), target_ids, True
    try:
        answers = jev_judge.judge_many(request, backend=backend)
    except jev_judge.JudgeError as e:
        raise JudgeBackendFailure(str(e))
    return answers, target_ids, True


def declared_input_refs(clauses):
    """The judge_pin.input_refs for a batch of clauses actually being judged
    together: the union of each clause's own `judge_input_refs` (packs/
    everyday-rules/pack-source.yaml, passed through by compiler/pack_compile.py
    onto the compiled clause) -- the normalized action fields (capsule-engine
    PR #96's own closed vocabulary) that clause's own judge prompt declares it
    reads. Sorted, deduplicated; empty when no clause in this batch declares
    one (select_clauses()'s own --rule-ids subsetting can produce this)."""
    refs = set()
    for c in clauses:
        refs.update(c.get("judge_input_refs") or ())
    return sorted(refs)


def build_judge_pin(judge_model_id, input_refs, clauses, allow_out_of_scope, command=None):
    """The judged-instrument pin (instrument_pin.build_pin) for a batch of
    disclosed_facts-mode rows: the model id this call used, the digest of the
    prompt the judge is sent for these clauses -- the instruction template plus
    each clause's compiled question (jev_judge.compiled_prompt_digest), never
    the evidence -- and of the answer schema it must return, input_refs
    (declared_input_refs() above -- never a record or capsule_id), and
    model_hosting (always "hosted" -- jev_judge.MODEL_HOSTING)."""
    if command is None:
        prompt_template_hash = jev_judge.compiled_prompt_digest(
            request_clauses(clauses), allow_out_of_scope, mode="disclosed_facts")
    else:
        # A command renders its own prompt: its instructions' digest and the questions it was sent.
        basis = {"instruction_template_digest": command.instruction_template_digest,
                 "questions": sorted(request_clauses(clauses), key=lambda c: c["id"]),
                 "allow_out_of_scope": allow_out_of_scope}
        prompt_template_hash = hashlib.sha256(json.dumps(basis, sort_keys=True).encode()).hexdigest()
    schema_hash = jev_judge.answer_schema_digest()
    return instrument_pin.build_pin(
        judge_model_id, prompt_template_hash, schema_hash, input_refs, jev_judge.MODEL_HOSTING
    )


def run(pack, bundle, rule_ids, capsule_id, judge_model_id, generated_at, backend=None):
    """The Result v0 document alone; run_judged() also returns the judged
    selection that goes in the judge sidecar."""
    document, _selection = run_judged(pack, bundle, rule_ids, capsule_id, judge_model_id, generated_at,
                                      backend=backend)
    return document


def run_judged(pack, bundle, rule_ids, capsule_id, judge_model_id, generated_at, backend=None, command=None,
               other_reader=False):
    """Everything between "have a loaded pack and bundle" and "have a Result v0
    document and its judged selection" (returned as a pair; the selection goes
    in the judge sidecar, never on the document): pulled out of main() so a
    test can inject a mock backend without
    going through the CLI/JEV_JUDGE_BACKEND environment seam, the same way
    judge/tests/test_jev_judge.py calls jev_judge.judge()/judge_many() directly. Raises
    BadInput/RollupError/EvidenceUnavailable/OSError for bad input, JudgeBackendFailure
    for a judge backend failure -- main() is the only place that catches them."""
    check_pack(pack, pack.get("contract_ref") if isinstance(pack, dict) else None)
    # The contract's dates and generated_at (Result v0 section 4.3), checked before the judge is consulted.
    contract_dates(pack.get("contract_ref"), generated_at)
    completeness_of(bundle)
    drop_unnamed_payloads(bundle)  # before any path answers, the code checks' own included
    clauses = select_clauses(pack, rule_ids)
    # A pure function of the pack and this --rule-ids selection, independent of
    # the bundle: refused here, before the judge is ever consulted (never after
    # paying for a real call only to discard its answer) -- same fail-closed-
    # before-the-irreversible-step rule every other refusal in this module
    # follows.
    input_refs = declared_input_refs(clauses)
    prefix = pack.get("code_check_ruleset")
    checks = code_checks(bundle, prefix) if prefix else None
    if checks is not None and capsule_id:
        raise BadInput("--capsule-id narrows the run to one record; the code checks' answers are the whole deal's")
    if checks is None and not input_refs:
        raise BadInput(
            f"no clause selected by rule_ids={rule_ids!r} declares judge_input_refs "
            f"(capsule-engine's own normalized action-field vocabulary for "
            f"judge_pin.input_refs) -- cannot seal a judge_pin for this call"
        )
    # A --rule-ids run judges some of the pack's rules. Every judged rule it
    # did NOT select still gets a claim, not_evaluable with its reason: the
    # outcome card renders against the whole pack's presentation and reads a
    # rule with no claim as not_applicable, so a one-rule run would otherwise
    # read as the whole pack passing. Selected clauses come first, in the
    # order asked for; the rest follow in pack order.
    selected_ids = [c["id"] for c in clauses]
    unselected = [c for c in select_clauses(pack, None) if c["id"] not in set(selected_ids)]
    # Those claims, and any fail-closed abstention, cite abstention_citation():
    # checked here, before the judge (and its cost) is ever consulted.
    citation = abstention_citation(bundle, capsule_id)
    no_citation = BadInput("the bundle holds neither the --capsule-id record nor its root record, "
                           "so a not_evaluable claim has no record to cite")
    if unselected and citation is None:
        raise no_citation
    # A rule only a code check decides (#2875) is claimed without the judge. Uncited by a check, it cites the
    # abstention's record, or with no root the first record held; a bundle with neither is refused before the judge.
    switches = pack.get("switches") or {}
    code_only = [c for c in pack["clauses"] if effective_tier(c, switches) == "recomputed"] if prefix else []
    held = [r["capsule_id"] for r in _bundle_records(bundle) if isinstance(r, dict) and r.get("capsule_id")]
    code_citation = citation if capsule_id else citation or next(iter(held), None)
    if code_only and code_citation is None:
        raise no_citation
    # A pin over a stand-in backend's answer names the stand-in, never only the
    # operator's (real-looking) model id: jev_judge.sealed_model_id().
    if command is None:
        judge_model_id = jev_judge.sealed_model_id(judge_model_id, backend)
    allow = allows_out_of_scope(pack)
    coded, open_deal, halves = {}, False, {}
    # A withheld or declared-incomplete bundle answers nothing, by code check or judge (judge_bundle()).
    if checks is not None and not is_withheld(bundle) and not declares_incomplete(bundle):
        closed, by_rule = checks
        for c in clauses:
            entry = by_rule.get(str(c.get("rule_id")))
            if c.get("rule_half"):
                part = half_code_part(entry, c)
                if part in ("not_met", "skip"):
                    answer = code_answer(entry, c if part == "not_met" else None, other_reader)
                    coded[c["id"]] = answer if asked_sentence(entry, c, other_reader) else {
                        **answer, "rationale": answer["rationale"] + "; the judged part was not needed"}
            elif code_verdict(entry, c.get("asks_first")):
                coded[c["id"]] = code_answer(entry, c, other_reader)
        open_deal = not closed
    asked = [c for c in clauses if c["id"] not in coded]
    if prefix:
        by_rule = checks[1] if checks is not None else {}
        for c in asked:
            if c.get("rule_half"):
                entry = by_rule.get(str(c.get("rule_id")))
                halves[c["id"]] = (half_code_part(entry, c), entry, asked_sentence(entry, c, other_reader))
    if (coded or open_deal) and citation is None:
        raise no_citation
    if not asked:
        answers, target_ids, actually_judged = {}, [], False
    elif open_deal:
        answers = {c["id"]: {"verdict": "not_evaluable", "rationale": REASON_DEAL_OPEN,
                             "evidence_state": ABSTENTION_STATE[REASON_DEAL_OPEN]}
                   for c in asked}
        target_ids, actually_judged = [], False
    else:
        answers, target_ids, actually_judged = judge_bundle(bundle, asked, capsule_id, judge_model_id, allow,
                                                            backend=backend, command=command)
    selected_ids = [c["id"] for c in asked]
    clauses_asked = asked
    if not actually_judged and citation is None:
        raise no_citation
    answers = dict(answers)
    # What the judge answered, for the sidecar, before an absence is set aside below.
    selection = judged_selection(clauses_asked, {cid: answers[cid]["verdict"] for cid in selected_ids}, allow)
    if actually_judged and partly_withheld(bundle, capsule_id):
        # out_of_scope says the situation did not arise in the evaluated subject (Result v0
        # section 4.2); with committed payloads withheld, the judge saw only part of it.
        for cid in selected_ids:
            if answers[cid]["verdict"] == "out_of_scope":
                answers[cid] = {"verdict": "not_evaluable", "rationale": REASON_ABSENCE_WITHHELD,
                                "evidence_state": ABSTENTION_STATE[REASON_ABSENCE_WITHHELD], "withheld": True}
    for cid, (part, entry, said) in halves.items():
        # A row the judge was never asked (withheld, incomplete, an open deal) keeps its own reason.
        if actually_judged:
            answers[cid] = both_parts(answers[cid], part, entry, said)
    answers.update(not_evaluable_answers(unselected, REASON_NOT_SELECTED))
    answers.update(coded)
    # What each code-only rule's check answered.
    if code_only:
        # A withheld or declared-incomplete bundle answers nothing, and says so for these rows too.
        shut = (REASON_PAYLOAD_WITHHELD if is_withheld(bundle)
                else REASON_BUNDLE_INCOMPLETE if declares_incomplete(bundle) else None)
        cited = {}
        if shut:
            coded.update(not_evaluable_answers(code_only, shut, bool(_bundle_records(bundle))))
        for c in code_only if not shut else []:
            entry = checks[1].get(str(c.get("rule_id"))) if checks is not None else None
            answer = entry["answer"] if entry else "not_run"
            if code_verdict(entry, c.get("asks_first")):
                coded[c["id"]] = code_answer(entry, c, other_reader)
            elif answer in ("not_evaluable", "fail"):
                why = (CODE_PURCHASE_NOT_CHECKED
                       if entry.get("not_evaluable_reason") == "purchase_not_checked" else CODE_COULD_NOT_DECIDE)
                coded[c["id"]] = {"verdict": "not_evaluable", "record": entry["record"],
                                  "rationale": asked_sentence(entry, c, other_reader) or why,
                                  "evidence_state": "INSUFFICIENT"}
            else:
                older = entry and entry.get("not_run_reason") == "older_tool"
                coded.update(not_evaluable_answers([c], REASON_OLDER_TOOL if older else REASON_CODE_NOT_RUN))
        answers.update({c["id"]: coded[c["id"]] for c in code_only})
    all_clauses = list(clauses) + unselected + code_only
    # A judge that was handed the records and answered not_evaluable states no more: the evaluation found the
    # records and the judge could not decide on them (section 1: INSUFFICIENT).
    for cid in selected_ids:
        if actually_judged and answers[cid]["verdict"] == "not_evaluable" and "evidence_state" not in answers[cid]:
            answers[cid] = {**answers[cid], "evidence_state": "INSUFFICIENT"}
    claim_extras = {cid: {"evidence_state": a["evidence_state"], **({"withheld": True} if a.get("withheld") else {})}
                    for cid, a in answers.items() if a["verdict"] == "not_evaluable" and a.get("evidence_state")}

    all_criteria = tuple(c["id"] for c in all_clauses)
    criterion_verdicts = {cid: answers[cid]["verdict"] for cid in all_criteria}
    tiers = {cid: "recomputed" if cid in coded else "judged" for cid in all_criteria}
    rationales = {cid: answers[cid].get("rationale", "") for cid in all_criteria}
    rule_ids_by_clause = {c["id"]: c["rule_id"] for c in all_clauses if c.get("rule_id")}
    # Every claim cites at least one record (Evidence Result v0 section 1,
    # agent-action-capsule#353). A fail-closed abstention, and a rule outside
    # the --rule-ids selection, cites the record the run was asked about
    # (abstention_citation), which claims nothing about records the judge
    # never read. It carries no judge_pin_digest: that field asserts a named
    # model actually produced this verdict, never sealed when no model was
    # consulted. Only the selected clauses of a judged run cite the records
    # they read, and carry the pin.
    abstained = [cid for cid in all_criteria if not (actually_judged and cid in selected_ids)]
    report_digests = {cid: [citation] for cid in abstained}
    report_digests.update({c["id"]: [code_citation] for c in code_only})
    report_digests.update({cid: [a["record"]] for cid, a in coded.items() if "record" in a})
    if actually_judged:
        report_digests.update({cid: target_ids for cid in selected_ids})
        # A two-part row also rests on the record its code part cites.
        for cid, (_, entry, _said) in halves.items():
            if cid in selected_ids and entry and "record" in entry and entry["record"] not in target_ids:
                report_digests[cid] = [*target_ids, entry["record"]]
        # The pin covers the rows sent. Where none of those declares a field, it is every field a row of the pack
        # declares, so the pack and the sidecar still recompute it.
        refs = declared_input_refs(clauses_asked) or declared_input_refs(select_clauses(pack, None))
        pin, pin_digest = build_judge_pin(judge_model_id, refs, clauses_asked, allow, command)
        judge_pin_digests = {cid: pin_digest for cid in selected_ids}
        judge_pins = {cid: pin for cid in selected_ids}
    else:
        judge_pin_digests, judge_pins = {}, {}

    # The case id scopes every claim id (<case_id>::<criterion>). A run
    # narrowed by --capsule-id is scoped to that record too, so two narrowed
    # runs on one bundle never share claim ids and their results merge.
    root = bundle.get("root") or (target_ids[0] if target_ids else "unknown-bundle")
    case_id = f"{root}/{capsule_id}" if capsule_id else root

    document, _ = build_result_v0(
        case_id=case_id,
        criterion_verdicts=criterion_verdicts,
        report_digests=report_digests,
        generated_at=generated_at,
        all_criteria=all_criteria,
        contract_ref=pack.get("contract_ref"),
        tiers=tiers,
        # The pack's switch admits out_of_scope; its contract grants it per row
        # (evidence_contract.grants_out_of_scope), so those claims carry
        # out_of_scope_allowed (Result v0 section 4.2). Every row here is judged.
        allow_out_of_scope=allow,
        never_out_of_scope=frozenset(c["id"] for c in all_clauses if c.get("never_out_of_scope")),
        out_of_scope_allowed=frozenset(
            c["id"] for c in all_clauses
            if grants_out_of_scope(c, pack.get("switches"), pack.get("contract_ref"), prefix)),
        judge_pin_digests=judge_pin_digests,
        judge_pins=judge_pins,
        rule_ids=rule_ids_by_clause,
        case_scoped_ids=True,
        claim_extras=claim_extras,
    )
    for claim in document["claims"]:
        # x-rationale: Result v0 admits a claim member beyond its own only with the x- prefix (#797)
        claim["x-rationale"] = rationales.get(claim["requirement_ref"], "")
    book = judged_book_digest(bundle)
    if book:
        for claim in document["claims"]:
            claim["x-judged-book"] = book
    document["view"]["title"] = report_title(pack, case_id)
    # A set judged as one is one unit on the page, so the run says how many case books that unit held (#3497).
    books = None if capsule_id else set_case_books(bundle)
    if books is not None and actually_judged:
        listed, carried = books
        print(f"note: this is a case set, judged once as a whole. It lists {listed} case book{'' if listed == 1 else 's'}; "
              f"this copy carries {carried} of them. To judge one record, pass --capsule-id ID.", file=sys.stderr)
    return document, selection


def state_approval(document, pack, pack_raw, args, command):
    """Each claim says whether a person approved what this run judged (#3944). This judge sends each clause's
    base claim, so a criterion whose switch selects other wording was not approved as judged."""
    stated = {"status": pack_approval.NOT_APPROVED}
    if args.profile:
        template = (jev_judge.instruction_template_digest("disclosed_facts") if command is None
                    else command.instruction_template_digest)
        stated = pack_approval.status(args.capsulectl, args.profile, pack_approval.spec_digest_of(pack_raw), template)
    switches = pack.get("switches") or {}
    other = {c["id"] for c in pack["clauses"] if effective_claim(c, switches) != c["claim"]}
    for claim in document["claims"]:
        claim[pack_approval.MEMBER] = dict(pack_approval.stated_for_other_wording(stated)
                                           if claim["requirement_ref"] in other else stated)


def judged_selection(clauses, criterion_verdicts, allow_out_of_scope):
    """What this call put in front of the judge, recorded in the judge sidecar: the
    selected rows (rule_ids and requirement_refs, in the order sent) and which
    of them came back out_of_scope. claims[] also holds the rows outside
    --rule-ids, which were never sent, yet the pin's prompt_template_hash and
    input_refs cover exactly the rows sent; with this, a reader holding the pack, the document and
    its sidecar recomputes both (select the pack's clauses by requirement_ref,
    then jev_judge.compiled_prompt_digest(request_clauses(...),
    allow_out_of_scope, "disclosed_facts") and declared_input_refs(...)). Not a
    key of the Result document: evidence-result-v0's EvidenceResult admits no
    key beyond its own (judge_sidecar())."""
    return {
        "rule_ids": [c.get("rule_id") for c in clauses],
        "requirement_refs": [c["id"] for c in clauses],
        "out_of_scope": [c["id"] for c in clauses if criterion_verdicts.get(c["id"]) == "out_of_scope"],
        "allow_out_of_scope": allow_out_of_scope,
    }


def sidecar_path_for(result_path):
    """`<result>.judge.json` next to the Result: RESULT.json -> RESULT.judge.json,
    any other name gets .judge.json appended."""
    name = result_path.name
    stem = name[:-len(".json")] if name.endswith(".json") else name
    return result_path.with_name(stem + ".judge.json")


def judge_sidecar(result_bytes, selection, command=None):
    """The judge sidecar for one Result: what the run judged, citing the Result
    by the sha256 of the exact bytes written."""
    return {
        "spec_version": JUDGE_SIDECAR_VERSION if command is None else COMMAND_SIDECAR_VERSION,
        "result_sha256": hashlib.sha256(result_bytes).hexdigest(),
        "instruction_template_digest": (jev_judge.instruction_template_digest("disclosed_facts") if command is None
                                        else command.instruction_template_digest),
        # A --judge-cmd's source is not this repository's to hash: null, never the Jev judge's.
        "judge_source_sha256": (hashlib.sha256(pathlib.Path(jev_judge.__file__).read_bytes()).hexdigest()
                                if command is None else None),
        "judged_selection": selection,
    }


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--bundle", required=True, type=pathlib.Path)
    ap.add_argument("--pack", required=True, type=pathlib.Path, help="a compiled pack (compiled.json)")
    ap.add_argument("--generated-at", required=True, help="ISO-8601 timestamp sealed as the document's generated_at")
    ap.add_argument("--capsule-id", default=None,
                    help="narrow to one bundle record (optional; default: every disclosed record in the bundle); "
                         "claim ids are then scoped to <root>/<capsule-id>, so narrowed runs on one bundle merge")
    ap.add_argument("--rule-ids", default=None,
                    help="comma-separated rule_id subset to judge (default: every judged row); the pack's other "
                         "judged rules are claimed not_evaluable, so a partial run never reads as a full pass")
    ap.add_argument("--judge-model-id", default=None, help="defaults to the judge this script pins (jev_judge.PINNED_MODEL); "
                    "required with --judge-cmd")
    ap.add_argument("--judge-cmd", default=None,
                    help="judge with this command instead of the Jev judge, as judge/run_daily.py's --judge-cmd: "
                         "for your own model, python3 judge/judges/cli_judge.py --cli claude --model MODEL")
    ap.add_argument("--judge-timeout", type=int, default=DEFAULT_JUDGE_TIMEOUT, help="seconds per --judge-cmd call")
    ap.add_argument("--for-another-party", action="store_true",
                    help="word the reasons for a reader who is not the holder: \"the holder's yes\", not \"your yes\"")
    ap.add_argument("--out", type=pathlib.Path, default=None, help="write the Result v0 document here (default: stdout)")
    ap.add_argument("--sidecar", type=pathlib.Path, default=None,
                    help="write the judge sidecar here (default: <out>.judge.json next to --out; "
                         "required when the Result goes to stdout)")
    ap.add_argument("--skip-verify", action="store_true",
                    help="judge a file capsulectl has not verified; the run says it was not checked")
    ap.add_argument("--profile", default=None,
                    help="the book holding the person's approval of this pack (judge/pack_approval.py); without it "
                         "every claim reads not_approved")
    ap.add_argument("--capsulectl", default="capsulectl")
    args = ap.parse_args(argv)
    if args.out is None and args.sidecar is None:
        # Refused before the judge is consulted: a Result on stdout with no
        # sidecar would drop the judged selection the pin is recomputed from.
        print("bad input: the Result goes to stdout, so --sidecar PATH is required for its judge sidecar",
              file=sys.stderr)
        return 1
    sidecar_path = args.sidecar or sidecar_path_for(args.out)
    # Both refused before the judge is consulted: a sidecar written over its own
    # Result would leave a sidecar citing bytes that no longer exist, and a
    # missing directory would fail only after the Result was written.
    if args.out is not None and sidecar_path.resolve() == args.out.resolve():
        print("bad input: --sidecar names the same file as --out; the sidecar would overwrite its Result",
              file=sys.stderr)
        return 1
    for path in ([args.out] if args.out is not None else []) + [sidecar_path]:
        if not path.resolve().parent.is_dir():
            print(f"bad input: no directory to write {path} into", file=sys.stderr)
            return 1
        if path.is_dir():
            print(f"bad input: {path} is a directory, not a file to write", file=sys.stderr)
            return 1

    if args.judge_cmd is not None and not args.judge_cmd.strip():
        # Never a silent fall back to the Jev judge, which our key would pay for.
        print("bad input: --judge-cmd is blank", file=sys.stderr)
        return 1
    if args.judge_cmd is not None and not args.judge_model_id:
        print("bad input: --judge-cmd needs --judge-model-id, the model the command judges with", file=sys.stderr)
        return 1
    judge_model_id = args.judge_model_id or jev_judge.PINNED_MODEL
    rule_ids = [r.strip() for r in args.rule_ids.split(",") if r.strip()] if args.rule_ids else None

    try:
        pack_raw = args.pack.read_bytes()
        try:
            pack = check_pack(json.loads(pack_raw), args.pack)  # read once: approval is of the bytes judged
        except ValueError as e:
            raise BadInput(f"pack {str(args.pack)!r} is not JSON: {e}") from e
        # Read once: the bytes verified are the bytes judged.
        raw = args.bundle.read_bytes()
        bundle = load_bundle(args.bundle, raw)
        checked = file_check.skipped() if args.skip_verify else file_check.check(raw, bundle_as_sent(raw))
        print(file_check.words(checked), file=sys.stderr)
        if checked["output"]:
            print(checked["output"].rstrip(), file=sys.stderr)
        command = CommandJudge(args.judge_cmd, judge_model_id, args.judge_timeout) if args.judge_cmd is not None else None
        prefix = pack.get("code_check_ruleset") if isinstance(pack, dict) else None
        supplied = code_checks(bundle, prefix) if prefix else None
        if prefix and not (supplied and supplied[1]):
            print("note: no code check was supplied with this bundle; every row is the judge's", file=sys.stderr)
        document, selection = run_judged(pack, bundle, rule_ids, args.capsule_id, judge_model_id,
                                         args.generated_at, command=command,
                                         other_reader=args.for_another_party)
        state_approval(document, pack, pack_raw, args, command)
    except jev_judge.JudgeError as e:  # e.g. an unknown JEV_JUDGE_BACKEND, before any call
        print(f"judge backend failure: {e}", file=sys.stderr)
        return 2
    except file_check.Refused as e:
        print(str(e), file=sys.stderr)
        return 1
    except (BadInput, RollupError, EvidenceUnavailable, OSError) as e:
        print(f"bad input: {e}", file=sys.stderr)
        return 1
    except JudgeBackendFailure as e:
        print(f"judge backend failure: {e}", file=sys.stderr)
        return 2

    out_text = json.dumps(document, indent=2) + "\n"
    out_bytes = out_text.encode("utf-8")
    sidecar_text = json.dumps(judge_sidecar(out_bytes, selection, command), indent=2) + "\n"
    # Both are staged beside their final paths, the sidecar is moved into place
    # first and the Result published only after it, so a failed write never
    # leaves a Result without its sidecar. A sidecar already at the path is set
    # aside, not overwritten, until the Result is out: if publishing fails, the
    # earlier pair is left exactly as it was.
    tag = f"{os.getpid()}.tmp"
    staged_sidecar = sidecar_path.with_name(f".{sidecar_path.name}.{tag}")
    earlier_sidecar = sidecar_path.with_name(f".{sidecar_path.name}.earlier.{tag}")
    staged_out = args.out.with_name(f".{args.out.name}.{tag}") if args.out else None
    set_aside = placed = False
    try:
        staged_sidecar.write_text(sidecar_text)
        if staged_out:
            staged_out.write_bytes(out_bytes)
        if sidecar_path.exists():
            os.replace(sidecar_path, earlier_sidecar)
            set_aside = True
        os.replace(staged_sidecar, sidecar_path)
        placed = True
        if staged_out:
            os.replace(staged_out, args.out)
        else:
            sys.stdout.write(out_text)
            sys.stdout.flush()
    except OSError as e:
        for path in (staged_sidecar, staged_out, sidecar_path if placed else None):
            if path is not None:
                path.unlink(missing_ok=True)
        if set_aside:
            os.replace(earlier_sidecar, sidecar_path)
        print(f"bad input: could not write the Result and its sidecar: {e}", file=sys.stderr)
        return 1
    if set_aside:
        earlier_sidecar.unlink(missing_ok=True)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
