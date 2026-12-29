"""Maps this contract's per-criterion clause-report/v1 records
(judge/run_daily.py, one conversation) into the Evidence Result v0 document
(evidence-result-v0) `capsulectl book result build` takes as its --result input and
validates against its vendored schema. Written to match that schema exactly.

Known, flagged gaps against the schema:
  - `proofs` is always [] here. A real inclusion proof or receipt digest comes from
    the book; this judge/rollup seam produces none.
  - `grade` is "self-attested" for our own book's judge verdicts, never
    witnessed or countersigned by any other party; only a deterministic
    evaluator that cites the counterparty's own signed record sets another
    (claim_for's `grade`).
  - `sufficiency` maps met/not_met -> SATISFIED; not_evaluable -> the evidence state the producer reached
    (INSUFFICIENT, GAP or UNKNOWN, agent-action-capsule spec/evidence-result-v0.md section 1, ruling
    2026-12-13, #756), UNKNOWN when it states none; per the
    schema's Claim.allOf rule (sufficiency SATISFIED <-> verdict in {met,
    not_met}; otherwise verdict MUST be not_evaluable).
  - `contract_ref` is the compiled contract's own `contract_ref` field when present
    (compiler/pack_compile.py writes "<pack_id>@<pack_version>"); a hand-authored
    contract without one (packs/tau2-airline-policy/compiled/compiled.json) falls back to a "@1"
    placeholder suffix on the contract id.

`out_of_scope` (AAC spec/evidence-result-v0.md section 4.2): a judged outcome, the
situation the requirement asks about did not arise. Where the Evidence Contract grants it
(`out_of_scope_allowed` on the requirement: compiler/evidence_contract.py's
grants_out_of_scope: with the pack's out_of_scope_verdict switch on, every row not marked
never_out_of_scope that can answer it, judged, answered by the pack's evaluator or gated by its
declared precondition; compiler/evidence_contract.py from_report_spec for a report spec), every claim of that requirement carries
`out_of_scope_allowed: true` whatever its verdict, an out_of_scope verdict is a claim like
any other (sufficiency SATISFIED), and `aggregate.buckets.out_of_scope` is present exactly
when a claim carries the flag. It is never folded into `met`, and never into
`not_evaluable`, which means the requirement applied and could not be determined.

An out_of_scope verdict on a requirement the contract does not grant is refused
(RollupError): a claim without the flag may not carry it. The one exception is the legacy
path: a Result citing a contract version published before its recomputed rows were granted
(LEGACY_UNGRANTED_REFS, #798: inference-deals before 0.1.4, eu-ai-act-obligations before
0.5.1, the report specs agent-activity-starter and tau2-airline-no-judge at version 1) keeps
the exclusion it always had, the verdict left out of `claims[]` and counted in
`aggregate.coverage.excluded_not_applicable`. Merging historical Results still sums their
exclusions (merge_result_v0_documents).

`applies_from` (AAC spec/evidence-result-v0.md section 4.3): every claim of a requirement whose
clause the cited Evidence Contract dates (`clause.effective_from`, read from the published
contract by contract_ref: contract_dates) copies that date, whatever its verdict, and a claim
dated after the UTC date of `generated_at` is later: it keeps its verdict and sufficiency but is
in no bucket and in neither `evaluated_population` nor `unknown_count`, and
`coverage.not_yet_in_force` counts it (aggregate_of). A Result with no dated claim is byte for
byte what it was before section 4.3; one citing a dated contract (eu-ai-act-obligations 0.4.0
on) now carries the dates, legacy versions included.

The headline re-derives from the document plus the contract's informational clause
ids (rollup.informational_from_clauses; a claim does not record its requirement
tier, and none is needed when no criterion is informational). In a day document
every claim's id is `<case_id>::<criterion_id>`; a case is resolved exactly when
every one of its claims that decides and is not out_of_scope is met, and at least one
is (headline_from_result()). That equals judge/rollup.py's all_required_met for
every case the document carries: an out_of_scope verdict is set aside there too, so it
never supplies the met and never cancels one, and a case whose deciding verdicts are all
out_of_scope is not resolved. A document needs at least one claim, so a case whose every
criterion is out_of_scope where the contract does not grant it is refused.
"""
import pathlib as _pl, sys as _sys
_sibling_dirs = ('../compiler',)  # code folders this module imports from; one flat import namespace
for _rel in _sibling_dirs:
    _p = str((_pl.Path(__file__).resolve().parent / _rel).resolve())
    if _p not in _sys.path:
        _sys.path.append(_p)

import copy
import datetime
import pathlib
import re
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from rollup import CASE_SEPARATOR, RollupError, all_required_met, refuse_unknown_verdicts  # noqa: E402
from day_record import date_time_match, merge_day_records  # noqa: E402
# resolve_contract_ref lives with the published contracts it names (compiler/published_contracts.py) and is
# re-exported here for the Result producers that import it from this module.
from published_contracts import (PublishedContractError, is_published, requirement_dates,  # noqa: E402,F401
                                 resolve_contract_ref)
from subject_history import merge_subject_history  # noqa: E402

_VERDICTS = ("met", "not_met", "not_evaluable")
_VERDICTS_WITH_OOS = _VERDICTS + ("out_of_scope",)

# The contract versions published before their recomputed rows that answer out_of_scope were
# granted it (#798), by exact contract_ref: every version each of these contracts had before
# inference-deals 0.1.4, eu-ai-act-obligations 0.5.1 and the report specs' version 2. A Result
# citing one keeps the legacy path: an ungranted out_of_scope verdict there is a NOT_APPLICABLE
# exclusion, never a claim. Every other contract_ref, these contracts' later versions and every
# other contract included, refuses an ungranted out_of_scope (_claims_of_case).
LEGACY_UNGRANTED_REFS = frozenset(
    [f"inference-deals@0.1.{n}" for n in range(4)]
    + [f"eu-ai-act-obligations@{v}" for v in ("0.2.1", "0.2.2", "0.2.3", "0.2.4", "0.3.0", "0.4.0", "0.5.0")]
    + ["agent-activity-starter@1", "tau2-airline-no-judge@1"])


def legacy_ungranted(contract_ref):
    """Whether `contract_ref` is one of LEGACY_UNGRANTED_REFS: the only contracts whose Results
    keep the NOT_APPLICABLE exclusion for an ungranted out_of_scope verdict."""
    return contract_ref in LEGACY_UNGRANTED_REFS


def _digest_ref(hex_digest):
    return {"digest_alg": "SHA-256", "digest": hex_digest}


_DATE = re.compile(r"([0-9]{4})-([0-9]{2})-([0-9]{2})")


def applies_from_date(value, where="applies_from"):
    """`value`, checked as section 4.3 requires of every `applies_from`: a real calendar date,
    YYYY-MM-DD in ASCII digits, from year 0001 on (AAC's checker reads it the same way,
    schemas/check_evidence_result_examples.py `_calendar_date`). RollupError otherwise."""
    match = _DATE.fullmatch(value) if isinstance(value, str) else None
    try:
        datetime.date(*map(int, match.groups()))
    except (AttributeError, ValueError):
        raise RollupError(f"{where} {value!r} is not a calendar date YYYY-MM-DD from year 0001 on") from None
    return value


def sealed_spelling(generated_at):
    """`generated_at` as a Result carries it: section 4.3 allows `t` and `z`, but `capsulectl book result
    build` reads it with Go's time.RFC3339, which takes only the capitals (#1797, #863)."""
    return generated_at.upper() if isinstance(generated_at, str) else generated_at


def as_of_date(generated_at):
    """The UTC calendar date (YYYY-MM-DD) of `generated_at`, read by section 4.3's grammar as AAC's
    checker reads it (schemas/check_evidence_result_examples.py `_utc_date`): an RFC 3339 date-time
    with an offset (`T` and `Z` in either case), ASCII digits, a real local date and time (no leap
    second, hour and offset hours at most 23, local year from 0001), its UTC date in years 0001 to
    9999. RollupError otherwise."""
    match = date_time_match(generated_at)
    try:
        y, mo, d, h, mi, s = (int(g) for g in match.groups()[:6])
        sign, oh, om = match.group(8), int(match.group(9) or 0), int(match.group(10) or 0)
        offset = datetime.timedelta(hours=oh, minutes=om)
        return (datetime.datetime(y, mo, d, h, mi, s) - (-offset if sign == "-" else offset)).date().isoformat()
    except (AttributeError, ValueError, OverflowError):
        raise RollupError(f"generated_at {generated_at!r} is not an RFC 3339 date-time with an offset whose UTC "
                          "date falls in years 0001 to 9999 (evidence-result-v0 section 4.3)") from None


def contract_dates(contract_ref, generated_at=None):
    """The dated requirements of the published Evidence Contract `contract_ref` names
    ({requirement id: clause.effective_from}, compiler/published_contracts.py): the dates every claim of
    one of them copies as `applies_from` (section 4.3). A contract_ref with no published contract has
    no dates to copy and gets {} (a report spec, a terms pack or a test contract that is not under
    compiler/contracts/), except one whose contract id has a published dated version, which is refused: a
    published dated contract is never read as undated. With `generated_at`, also checks it against
    section 4.3's grammar when any requirement is dated, so a producer can refuse a bad one before it
    does any work. Every date is checked as a calendar date. RollupError on any refusal."""
    try:
        dates = requirement_dates(contract_ref)
    except PublishedContractError as e:
        raise RollupError(str(e)) from e
    for requirement, date in dates.items():
        applies_from_date(date, f"contract {contract_ref}: requirement {requirement!r} clause.effective_from")
    if dates and generated_at is not None:
        as_of_date(generated_at)
    return dates


#: The sufficiency values a not_evaluable claim may carry (Evidence Result v0 section 1).
EVIDENCE_STATES = frozenset({"GAP", "INSUFFICIENT", "UNKNOWN"})


#: What a withheld claim's `analysis` carrier says (Sherlock2's ruling on evidencebook#1906, 2026-12-15): the
#: carrier may explain the gap, never repair it (Result v0 section 2), so it quotes nothing.
WITHHELD_SUMMARY = "This bundle withholds content this claim needs, so the claim couldn't be judged."


def split_state(extras):
    """(evidence_state or None, the other extras): a producer's extras may carry its evidence state beside
    `grade` and the x- members; it is a claim argument, not a member. `withheld` (the producer established
    that the evidence exists but is withheld, so a GAP reads WITHHELD, not NOT_FOUND) is a claim argument too:
    use `is_withheld_extra`."""
    extras = dict(extras or {})
    extras.pop("withheld", None)
    return extras.pop("evidence_state", None), extras


def is_withheld_extra(extras):
    return bool((extras or {}).get("withheld"))


def presentation_for(verdict, sufficiency, withheld, evidence, contract_ref):
    """The claim's presentation carrier (Result v0 sections 2 and 6). A met, not_met or out_of_scope claim shows
    its evidence (`disclosure`, SATISFIED). A not_evaluable claim's status follows its evidence state:
    INSUFFICIENT and UNKNOWN as they are, GAP as WITHHELD when the producer established the evidence is
    withheld and as NOT_FOUND when no record was found. WITHHELD may not use `disclosure` (section 2's gate), so
    it takes an `analysis` carrier. A legacy contract version keeps the INSUFFICIENT every not_evaluable claim
    carried (its Results are byte-pinned)."""
    if verdict != "not_evaluable":
        return {"kind": "disclosure", "status": "SATISFIED", "evidence": evidence}
    if legacy_ungranted(contract_ref):
        return {"kind": "disclosure", "status": "INSUFFICIENT", "evidence": evidence}
    if sufficiency != "GAP":
        return {"kind": "disclosure", "status": sufficiency, "evidence": evidence}
    if withheld:
        return {"kind": "analysis", "status": "WITHHELD", "summary": WITHHELD_SUMMARY}
    return {"kind": "disclosure", "status": "NOT_FOUND", "evidence": evidence}


def claim_for(criterion_id, verdict, contract_ref, tier, report_digest=None, claim_id=None,
             judge_pin_digest=None, judge_pin=None, rule_id=None, source_capsule_id=None,
             grade="self-attested", extensions=None, out_of_scope_allowed=False, applies_from=None,
             evidence_state=None, withheld=False):
    """One requirement-type claim (PR #19's ClaimType default: absent == requirement)
    for one criterion. `tier` is that criterion's own tier ("judged" or
    "recomputed") from the compiled contract's clause -- required, never
    hardcoded or defaulted, so a criterion later flipped to tier: recomputed
    (compiler/pack_compile.py) is reported as what it actually is, not silently
    relabelled "judged".

    `report_digest` is the sealed clause-report/v1 capsule's digest for this
    criterion, when known -- cited in evidence[] but never inline. A claim with
    neither it nor `source_capsule_id` has nothing to cite and is refused with
    RollupError: Evidence Result v0 requires every claim to cite at least one
    record (agent-action-capsule#353). Either one
    digest (a string, every existing caller's shape) or several (a list/tuple --
    judge/judge_bundle.py's whole-bundle mode, which judges every disclosed
    record in one request and cites every one it actually used, not just one;
    and judge/report_spec.py's deterministic (tier: recomputed) claims over a
    GROUP of records, which cite every contributing capsule). A set is accepted
    too (ordered as given by iteration).

    `judge_pin_digest`/`judge_pin` are the model identity a judged claim carries
    (a `judged` claim needs a code/model identity, not only the policy digest a
    `recomputed` one has) -- sealed only when `tier == "judged"`, same
    rule judge/run_daily.py's build_report() follows for its own
    clause-report/v1 record: a recomputed clause was never judged, and citing
    a judge's identity on it would misstate what produced the verdict. `rule_id`,
    `judge_pin_digest`, and `judge_pin` are written as one `x-judge-pin` object,
    `{"rule_id", "pin_digest", "pin"}` (each present only when known): evidence-result-v0
    section 8a admits a claim member only if its name begins with `x-`, and leaves the
    member's content to its producer. A bare `rule_id` or `judge_pin*` key makes the
    Result invalid (agent-action-capsule's neg-unprefixed-claim-member vector).

    `rule_id` is the bare source-rule number (packs/everyday-rules/pack-source.yaml's
    `rule_id`), when the compiled contract's clause carries one -- `requirement_ref`
    stays the compound `<check_id>.<criterion_id>` clause id; this is the separate,
    human-facing rule number a reader of the rule doc would recognize.

    `source_capsule_id` is that report's own citation of the case record it
    judged (clause-report/v1's `source_capsule_id`, always a book capsule's
    own content-addressed id, which doubles as its digest in this system) --
    appended to evidence[] after `report_digest`'s own entry (or entries), when
    both are known (in practice a report always carries both or neither), and
    not repeated when it is already one of those digests. Never fabricated:
    omitted when the report didn't carry one, and -- pathological, never the
    real shape -- it is evidence[]'s only entry if `report_digest` is absent
    while this is given. A Result is sealed only over evidence the book holds
    (capsule-cli's `book result build`), so citing the case record here is what lets
    `capsulectl disclose --attach-input-originals` later find and attach that
    case's transcript (the case capsule's own agent_input original) with no
    further, by-hand step.

    `claim_id` overrides the claim's own `id` (default: `criterion_id`) -- the
    day-level merge needs `<case_id>::<criterion_id>` so many cases' claims can
    live in one document (see build_result_v0_for_day); the per-case document
    this function was originally written for has no case collision to
    disambiguate, so its id stays the bare criterion_id, unchanged, for every
    existing caller/test.

    `grade` is the claim's evidence strength (Evidence Result v0 `Grade`):
    "self-attested" unless a caller that can show more says so, as
    compiler/evaluators/inference_deals.py does for a payment the counterparty's
    own signed leg also records ("countersigned"). `extensions` are further
    `x-` members for the claim (section 8a), and the registered `reason` member (section 4.4),
    each name checked here.

    `evidence_state` is the sufficiency a `not_evaluable` claim carries (spec section 1, ruling 2026-12-13,
    agent-action-capsule#756): INSUFFICIENT when the evaluation found the records the requirement needs but its rule
    or judge could not decide on them, GAP when it established that no such record was found, UNKNOWN when it could
    not establish whether such records exist. The producer states it; None reads UNKNOWN, since nothing else is
    stated. It is refused on a claim that is not `not_evaluable` (its sufficiency is SATISFIED).

    `withheld` (a GAP claim only): the evaluation established that the evidence exists but the bundle withholds it,
    so the claim's presentation status is WITHHELD (an `analysis` carrier, section 2's gate) and not NOT_FOUND.

    `verdict` is one of Evidence Result v0's four: `met`/`not_met`/`not_evaluable`, or
    `out_of_scope` only when `out_of_scope_allowed` (section 4.2), the contract's switch
    for this requirement, which the claim then carries as `out_of_scope_allowed: true`
    whatever its verdict (this module's docstring).

    `applies_from` is the requirement's `clause.effective_from` from the Evidence Contract the
    Result cites (section 4.3, contract_dates), copied as given; None for an undated requirement,
    whose claim carries no member."""
    if verdict not in _VERDICTS_WITH_OOS:
        raise RollupError(f"not a verdict: {verdict!r}")
    if verdict == "out_of_scope" and not out_of_scope_allowed:
        raise RollupError(f"criterion {criterion_id!r}: out_of_scope, but its requirement does not allow it")
    if evidence_state is not None and not (isinstance(evidence_state, str) and evidence_state in EVIDENCE_STATES):
        raise RollupError(f"criterion {criterion_id!r}: evidence_state {evidence_state!r} is not one of "
                          f"{sorted(EVIDENCE_STATES)}")
    if evidence_state is not None and verdict != "not_evaluable":
        raise RollupError(f"criterion {criterion_id!r}: evidence_state {evidence_state!r} on a {verdict} claim; "
                          "only a not_evaluable claim has one")
    if withheld and evidence_state != "GAP":
        raise RollupError(f"criterion {criterion_id!r}: withheld on a claim whose evidence state is {evidence_state!r}; "
                          "only a GAP claim can be withheld")
    sufficiency = (evidence_state or "UNKNOWN") if verdict == "not_evaluable" else "SATISFIED"
    if not report_digest:
        digests = []
    elif isinstance(report_digest, (list, tuple, set)):
        digests = list(report_digest)
    else:
        digests = [report_digest]
    evidence = [_digest_ref(d) for d in digests if d]
    if source_capsule_id and source_capsule_id not in digests:
        evidence.append(_digest_ref(source_capsule_id))
    if not evidence:
        # Evidence Result v0 section 1: every claim cites at least one record
        # (agent-action-capsule#353), and `book result build` refuses one
        # that cites none. Refused here, where the missing digest is named.
        raise RollupError(f"criterion {criterion_id!r}: no report digest or case record to cite; "
                          "a claim cites at least one record")
    claim = {
        "id": claim_id if claim_id is not None else criterion_id,
        "contract_ref": contract_ref,
        "requirement_ref": criterion_id,
        "tier": tier,
        "grade": grade,
        "sufficiency": sufficiency,
        "verdict": verdict,
        "evidence": evidence,
        "proofs": [],
        "presentation": presentation_for(verdict, sufficiency, withheld, evidence, contract_ref),
    }
    if out_of_scope_allowed:
        claim["out_of_scope_allowed"] = True
    if applies_from is not None:
        claim["applies_from"] = applies_from_date(applies_from, f"criterion {criterion_id!r}: applies_from")
    ext = {}
    if rule_id is not None:
        ext["rule_id"] = rule_id
    if tier == "judged" and judge_pin_digest is not None:
        ext["pin_digest"] = judge_pin_digest
        if judge_pin is not None:
            ext["pin"] = dict(judge_pin)
    if ext:
        claim["x-judge-pin"] = ext
    for name, value in (extensions or {}).items():
        # `reason` is the one defined member admitted here (evidence-result-v0 section 4.4,
        # display-only); the schema, not this function, checks where it may appear.
        if not (name.startswith("x-") or name == "reason") or name in claim:
            raise RollupError(f"criterion {criterion_id!r}: {name!r} is neither a free x- member nor an unused `reason`")
        claim[name] = value
    return claim


def _granted(out_of_scope_allowed, all_criteria, allow_out_of_scope, never_out_of_scope):
    """`out_of_scope_allowed`, checked: the criteria whose contract grants out_of_scope, each one
    the contract defines and one the out_of_scope switch admits (on, and not never_out_of_scope)."""
    granted = frozenset(out_of_scope_allowed)
    bad = sorted(c for c in granted
                 if c not in all_criteria or not allow_out_of_scope or c in never_out_of_scope)
    if bad:
        raise RollupError(f"out_of_scope_allowed names criteria the out_of_scope switch does not admit: {bad!r}")
    return granted


def _claims_of_case(criterion_verdicts, all_criteria, granted, make_claim, contract_ref):
    """(claims, exclusions) for one case: a claim per criterion. An out_of_scope verdict the
    contract does not grant is refused, except under a legacy contract version
    (legacy_ungranted), where it is the exclusion it was before section 4.2 (this module's
    docstring)."""
    claims, excluded = [], 0
    for cid in all_criteria:
        if criterion_verdicts[cid] == "out_of_scope" and cid not in granted:
            if not legacy_ungranted(contract_ref):
                raise RollupError(f"criterion {cid!r}: out_of_scope, but contract {contract_ref!r} does not "
                                  "grant it (out_of_scope_allowed)")
            excluded += 1
            continue
        claims.append(make_claim(cid, cid in granted))
    return claims, excluded


def _refuse_no_claims(claims, what):
    if not claims:
        # Evidence Result v0 needs at least one claim.
        raise RollupError(f"{what}: no claim to make (every criterion is out_of_scope where the "
                          "contract does not grant it, or there is no criterion)")


def aggregate_of(claims, excluded_not_applicable, generated_at):
    """`aggregate` over `claims` as of `generated_at`: coverage, and one bucket per verdict.
    `out_of_scope` is a bucket exactly when a claim carries out_of_scope_allowed (section 4.2), so a
    Result whose contract does not switch it on keeps the three buckets it always had.

    Applicability (section 4.3) is derived here, never carried: when any claim carries
    `applies_from`, generated_at must meet section 4.3's grammar and a claim whose date is after
    its UTC date is later. A later claim keeps its verdict and sufficiency but is in no bucket and in
    neither evaluated_population nor unknown_count; `not_yet_in_force` counts the later claims and
    is written only when one is. `unknown_count` counts the in-force claims whose sufficiency is
    UNKNOWN (section 3)."""
    dated = [c for c in claims if "applies_from" in c]
    as_of = as_of_date(generated_at) if dated else None
    later = {c["id"] for c in dated
             if applies_from_date(c["applies_from"], f"claim {c['id']!r}: applies_from") > as_of}
    in_force = [c for c in claims if c["id"] not in later]
    buckets = {"met": [], "not_met": [], "not_evaluable": []}
    if any(c.get("out_of_scope_allowed") for c in claims):
        buckets["out_of_scope"] = []
    for c in in_force:
        buckets[c["verdict"]].append(c["id"])
    coverage = {
        "evaluated_population": len(in_force),
        "excluded_not_applicable": excluded_not_applicable,
        "unknown_count": sum(1 for c in in_force if c.get("sufficiency") == "UNKNOWN"),
    }
    if later:
        coverage["not_yet_in_force"] = len(later)
    return {"coverage": coverage, "buckets": buckets}


def build_result_v0(case_id, criterion_verdicts, report_digests, generated_at, all_criteria, contract_ref, tiers,
                     allow_out_of_scope=False, never_out_of_scope=frozenset(), judge_pin_digests=None,
                     judge_pins=None, rule_ids=None, source_capsule_ids=None, case_scoped_ids=False,
                     informational=frozenset(), out_of_scope_allowed=frozenset(), claim_extras=None):
    """criterion_verdicts: dict[criterion_id -> verdict]. report_digests: dict
    [criterion_id -> sealed clause-report capsule digest]. An evaluated
    criterion with neither a report digest nor a source capsule id is refused
    (claim_for): every claim cites at least one record.
    `source_capsule_ids`: optional dict[criterion_id -> the case record capsule
    id that criterion's report named], may omit entries -- cited as each
    claim's second evidence[] entry (see claim_for's own docstring); never
    fabricated for a criterion this dict doesn't name.
    `all_criteria`: tuple of every criterion id the compiled contract defines
    (judge/rollup.py:all_criteria_from_clauses) -- pack-driven, not a fixed nine.
    `contract_ref` is the compiled contract's own contract_ref, passed straight
    through to every claim. `tiers`: dict[criterion_id -> tier], each
    criterion's own tier from the compiled contract's clause -- required for
    every id in all_criteria; a missing entry is a caller bug (KeyError), not a
    defaulted-to-"judged" guess. Delegates its shape check to
    rollup.all_required_met -- exactly that contract's known criteria, nothing
    missing, nothing unrecognized -- so a malformed call fails closed here too,
    not just in the rollup.

    `judge_pin_digests`/`judge_pins`/`rule_ids`: optional dict[criterion_id -> ...],
    threaded straight to claim_for() for each evaluated criterion -- see its own
    docstring. All three default to omitted so an existing caller (nothing in this
    module's own tests, or judge/rollup_day.py) that never names them gets
    exactly the claims it always has.

    allow_out_of_scope: the out_of_scope_verdict switch (off by default, so the
    document's shape is unchanged unless a caller opts in). When on, an
    out_of_scope verdict is admitted and set aside in `resolved` (all_required_met's
    own rule: it never counts toward satisfaction).

    out_of_scope_allowed: the criteria whose contract requirement grants out_of_scope
    (evidence_contract.grants_out_of_scope), each admitted by the switch. Their claims
    carry the flag and an out_of_scope verdict there is a claim; an out_of_scope verdict
    elsewhere is refused, or under a legacy contract version an exclusion (this module's
    docstring).

    claim_extras: optional dict[criterion_id -> {"x-...": ...}], further x- members for that
    criterion's claim (claim_for's `extensions`).

    Every claim of a requirement the published contract `contract_ref` dates carries that date as
    `applies_from` (contract_dates, section 4.3); a claim later than generated_at's UTC date is in
    no bucket (aggregate_of).

    case_scoped_ids: off by default (claim id = criterion id). On, each claim id is
    `<case_id>::<criterion_id>`, the scheme build_result_v0_for_day uses, so documents
    for different cases merge (merge_result_v0_documents refuses shared claim ids).

    `informational`: criterion ids that report a verdict but do not decide
    `resolved` (all_required_met's own rule). They keep their claims and buckets.

    Returns (document, resolved) -- resolved is the same all_required_met() boolean
    that produced the buckets, so a caller never has to re-derive it from the
    document to know whether this conversation resolved.

    A case whose every claim would be excluded is refused with RollupError (a
    document needs a claim), for the caller to report.
    """
    if case_scoped_ids and CASE_SEPARATOR in str(case_id):
        # The same refusal build_result_v0_for_day makes: the root becomes part
        # of every claim id, and readers split it back out at CASE_SEPARATOR
        # (headline_from_result at the last, the card's parseClaimGrouping at
        # the first), so a case id holding one would be grouped two ways.
        raise RollupError(f"case id {case_id!r} contains {CASE_SEPARATOR!r}; claim ids could not be regrouped")
    resolved = all_required_met(criterion_verdicts, all_criteria, allow_out_of_scope, never_out_of_scope, informational)
    report_digests = report_digests or {}
    source_capsule_ids = source_capsule_ids or {}
    granted = _granted(out_of_scope_allowed, all_criteria, allow_out_of_scope, never_out_of_scope)
    applies_from = contract_dates(contract_ref)
    judge_pin_digests, judge_pins, rule_ids = judge_pin_digests or {}, judge_pins or {}, rule_ids or {}
    claims, excluded = _claims_of_case(criterion_verdicts, all_criteria, granted, lambda cid, allowed: claim_for(
        cid, criterion_verdicts[cid], contract_ref, tiers[cid], report_digests.get(cid),
        judge_pin_digest=judge_pin_digests.get(cid), judge_pin=judge_pins.get(cid),
        rule_id=rule_ids.get(cid), source_capsule_id=source_capsule_ids.get(cid),
        claim_id=f"{case_id}{CASE_SEPARATOR}{cid}" if case_scoped_ids else None,
        extensions=split_state((claim_extras or {}).get(cid))[1] or None, out_of_scope_allowed=allowed,
        evidence_state=split_state((claim_extras or {}).get(cid))[0],
        withheld=is_withheld_extra((claim_extras or {}).get(cid)),
        applies_from=applies_from.get(cid)), contract_ref)
    _refuse_no_claims(claims, f"case {case_id!r}")
    document = {
        "result_version": "evidence-result-v0",
        "generated_at": sealed_spelling(generated_at),
        "claims": claims,
        "aggregate": aggregate_of(claims, excluded, generated_at),
        "view": {
            "spec_version": "presentation/v1",
            "title": f"Outcome result -- {case_id}",
        },
    }
    return document, resolved


CONVERSATION_SOURCE = "tau2-conversations"
PROVENANCE_MODES = ("backfilled", "contemporaneous")


def coverage_report_for_cases(claims, contract_ref, case_provenance):
    """The Result's `coverage_report` (coverage-report/v0) for a day of conversations: per
    requirement, one source of conversation records whose backfilled_count and
    contemporaneous_count come from each case record's own `provenance_mode.mode`, so a Result
    over backfilled records alone reads as imported (capsule-viewer's backfillOnly: every
    source has contemporaneous_count 0 and backfilled_count equal to record_count).

    `case_provenance`: case_id -> (mode, evidence digest), for every case the claims name.
    Returns None, never a guess, when a case states neither mode: the spec needs
    contemporaneous + backfilled == record_count, so a case with no stated provenance has no
    place in the counts."""
    by_requirement = {}
    for claim in claims:
        case_id = claim["id"].split(CASE_SEPARATOR)[0]
        by_requirement.setdefault(claim["requirement_ref"], {}).setdefault(case_id, []).append(claim["id"])
    cases = {c for per in by_requirement.values() for c in per}
    if not cases or any((case_provenance.get(c) or (None,))[0] not in PROVENANCE_MODES for c in cases):
        return None
    return coverage_report_from_records(contract_ref, {
        requirement: ([i for c in sorted(per) for i in per[c]], [case_provenance[c] for c in sorted(per)])
        for requirement, per in by_requirement.items()})


def coverage_report_from_records(contract_ref, records_by_requirement):
    """The coverage_report body both builders share. `records_by_requirement`: requirement_ref ->
    (claim ids, [(mode, evidence digest), ...]), one pair per record behind that requirement.
    Conversation records name no independent producer, so a row's status is UNKNOWN and its
    independence unmet, as compiler/studio/terms.py's coverage_report has it."""
    requirements = []
    for requirement, (claim_ids, records) in records_by_requirement.items():
        modes = [mode for mode, _ in records]
        requirements.append({
            "requirement_ref": requirement, "obligation_refs": [], "status": "UNKNOWN", "sufficiency": "UNKNOWN",
            "claim_ids": list(claim_ids),
            "sources": [{
                "source": CONVERSATION_SOURCE, "status": "SATISFIED", "record_count": len(modes),
                "contemporaneous_count": modes.count("contemporaneous"), "backfilled_count": modes.count("backfilled"),
                "duplicates_collapsed": 0, "producer_count": 0,
                "evidence": [_digest_ref(digest) for _, digest in records]}],
            "independence": {"required_producers": 1, "independent_producers": 0, "correlated_records": 0,
                             "unattributed_records": len(modes), "producer_basis": "none", "met": False},
            "gaps": []})
    return {"spec_version": "coverage-report/v0", "contract_ref": contract_ref, "requirements": requirements,
            "summary": {"requirements": len(requirements), "satisfied": 0, "with_gaps": 0, "gaps": 0,
                        "gaps_without_remedy": 0}}


def merge_coverage_reports(reports):
    """One coverage_report over several days', summed per requirement: counts add, claim ids and
    evidence concatenate. None when any day has none: a day that states no provenance leaves the
    merged Result unable to claim anything about it."""
    reports = list(reports)
    if not reports or any(r is None for r in reports):
        return None
    if len({r["contract_ref"] for r in reports}) > 1:
        raise RollupError("coverage reports carry more than one contract_ref")
    merged = {}
    for report in reports:
        for row in report["requirements"]:
            into = merged.get(row["requirement_ref"])
            if into is None:
                merged[row["requirement_ref"]] = copy.deepcopy(row)
                continue
            # days are disjoint (merge_result_v0_documents refuses a shared claim id), so rows add up
            into["claim_ids"].extend(row["claim_ids"])
            src, add = into["sources"][0], row["sources"][0]
            for key in ("record_count", "contemporaneous_count", "backfilled_count"):
                src[key] += add[key]
            src["evidence"].extend(add["evidence"])
            into["independence"]["unattributed_records"] += row["independence"]["unattributed_records"]
    rows = list(merged.values())
    return {"spec_version": "coverage-report/v0", "contract_ref": reports[0]["contract_ref"], "requirements": rows,
            "summary": {"requirements": len(rows), "satisfied": 0, "with_gaps": 0, "gaps": 0,
                        "gaps_without_remedy": 0}}


def build_result_v0_for_day(period, case_rollups, generated_at, all_criteria, contract_ref,
                             allow_out_of_scope=False, never_out_of_scope=frozenset(),
                             source_capsule_ids=None, claim_extras=None, informational=frozenset(),
                             case_provenance=None, out_of_scope_allowed=frozenset(), judge_pin_digest=None,
                             judge_pin=None):
    """One Result v0 document spanning every complete case judged for one day/
    period: an outcome report renders from a single Result root, so a
    conversation's criteria live beside every other conversation's in one document
    rather than in one Result per case.

    `case_rollups`: iterable of (case_id, criterion_verdicts, report_digests, tiers)
    -- already-grouped, already-complete cases against `all_criteria`; a caller
    that hands in an incomplete case gets RollupError, same fail-closed rule as
    every other rollup here. `all_criteria`/`contract_ref` are the same pack-driven
    values judge/rollup_day.py derives from --spec once, never a fixed nine or a
    hardcoded ref. Each claim's `id` is `<case_id>::<criterion_id>` so one document
    can hold every case's claims without collision, and so headline_from_result()
    can regroup them; `requirement_ref` stays the bare criterion_id.

    `source_capsule_ids`: optional dict[case_id -> dict[criterion_id -> source
    capsule id]] -- the per-case, per-criterion case-record citation
    build_result_v0() takes per claim, keyed by case_id here because one day
    document spans many cases. A missing case or criterion entry just means no
    case-record citation for that claim; never fabricated. Kept as its own
    top-level parameter rather than a 5th case_rollups element so every
    existing caller/test keeps working unchanged.

    `claim_extras`: optional dict[case_id -> dict[criterion_id -> {"grade": ...,
    "x-...": ...}]], passed to claim_for() as that claim's grade and x- members.

    `case_provenance`: optional dict[case_id -> (provenance mode, digest of the case record)].
    When every case in the document states a mode, the document carries a coverage_report
    (coverage_report_for_cases) counting them, so a day of backfilled cases reads as imported.

    `allow_out_of_scope`/`never_out_of_scope`/`out_of_scope_allowed`: the same switch, set and
    grant build_result_v0() takes; the claims are dated from the contract as there.
    `judge_pin_digest`/`judge_pin`: the one judge pin every judged report of the period was
    scoped by (judge/rollup_day.py resolve_pin()), stated on each judged claim as claim_for()
    states it; a recomputed claim states none. Every case must pass all_required_met
    (never_out_of_scope included) and leave at least one claim, or the whole call is
    refused: the caller filters cases first and reports the ones it filtered.
    """
    claims = []
    excluded_not_applicable = 0
    granted = _granted(out_of_scope_allowed, all_criteria, allow_out_of_scope, never_out_of_scope)
    applies_from = contract_dates(contract_ref)
    source_capsule_ids = source_capsule_ids or {}
    claim_extras = claim_extras or {}
    for case_id, criterion_verdicts, report_digests, tiers in case_rollups:
        missing = [c for c in all_criteria if c not in criterion_verdicts]
        if missing:
            raise RollupError(f"case {case_id!r} missing criteria: {missing!r}")
        try:
            refuse_unknown_verdicts([criterion_verdicts[c] for c in all_criteria],
                                    _VERDICTS_WITH_OOS if allow_out_of_scope else _VERDICTS)
        except RollupError as e:
            raise RollupError(f"case {case_id!r} carries unrecognized verdicts: {e}") from e
        if CASE_SEPARATOR in case_id:
            raise RollupError(f"case id {case_id!r} contains {CASE_SEPARATOR!r}; claim ids could not be regrouped")
        all_required_met(criterion_verdicts, all_criteria, allow_out_of_scope, never_out_of_scope, informational)
        report_digests = report_digests or {}
        case_sources = source_capsule_ids.get(case_id) or {}
        case_extras = claim_extras.get(case_id) or {}

        def make_claim(cid, allowed):
            state, extras = split_state(case_extras.get(cid))
            grade = extras.pop("grade", "self-attested")
            return claim_for(cid, criterion_verdicts[cid], contract_ref, tiers[cid], report_digests.get(cid),
                             claim_id=f"{case_id}{CASE_SEPARATOR}{cid}",
                             source_capsule_id=case_sources.get(cid), grade=grade, extensions=extras,
                             out_of_scope_allowed=allowed, applies_from=applies_from.get(cid), evidence_state=state,
                             withheld=is_withheld_extra(case_extras.get(cid)),
                             judge_pin_digest=judge_pin_digest, judge_pin=judge_pin)
        case_claims, excluded = _claims_of_case(criterion_verdicts, all_criteria, granted, make_claim, contract_ref)
        _refuse_no_claims(case_claims, f"case {case_id!r}")
        claims.extend(case_claims)
        excluded_not_applicable += excluded
    _refuse_no_claims(claims, f"period {period!r}")
    document = {
        "result_version": "evidence-result-v0",
        "generated_at": sealed_spelling(generated_at),
        "claims": claims,
        "aggregate": aggregate_of(claims, excluded_not_applicable, generated_at),
        "view": {
            "spec_version": "presentation/v1",
            "title": f"Outcome result -- {period}",
        },
    }
    if case_provenance and claims:
        report = coverage_report_for_cases(claims, claims[0]["contract_ref"], case_provenance)
        if report:
            document["coverage_report"] = report
    return document


TITLE_SEPARATOR = " \u2014 "


def report_title(spec, label):
    """A Result's title: the spec's own name, then what the Result covers (a
    day, a range, or a bundle's root). A compiled pack's name is its title
    (compiler/pack_compile.py's PACK_TITLES), else its contract id; a
    report-spec/v1 spec's is its title, else its id. The one place report
    titles are composed, so every report path uses the same separator."""
    name = spec.get("title") or spec.get("contract") or spec.get("id") or spec.get("contract_ref")
    return f"{name}{TITLE_SEPARATOR}{label}"


def headline_from_result(document, informational=frozenset()):
    """The headline, from a day document and the informational set: {"cases", "resolved"}. Claims are
    regrouped by the `<case_id>::` prefix of their id; a case is resolved exactly
    when every one of its claims that decides is met and at least one is.
    `informational` names the requirement_refs that report but never decide, and an
    out_of_scope claim never decides either (all_required_met sets it aside): it
    neither supplies the met nor cancels one. A case still counts in "cases" when
    nothing that decides remains (only informational or out_of_scope claims)."""
    by_case = {}
    for claim in document["claims"]:
        if claim.get("type") == "calibration":
            continue  # reports a judge's calibration, not a case's verdict (judge/calibration_claims.py)
        case_id, sep, _ = claim["id"].rpartition(CASE_SEPARATOR)
        if not sep:
            raise RollupError(f"claim id {claim['id']!r} names no case (expected <case_id>{CASE_SEPARATOR}<criterion>)")
        by_case.setdefault(case_id, [])
        if claim["requirement_ref"] not in informational and claim["verdict"] != "out_of_scope":
            by_case[case_id].append(claim["verdict"])
    return {"cases": len(by_case),
            "resolved": sum(1 for verdicts in by_case.values() if verdicts and all(v == "met" for v in verdicts))}


def merge_result_v0_documents(docs, title, generated_at):
    """Combine several already-built Result v0 documents (e.g. one per day
    over a --date/--to range, from either judge/rollup_day.py's judged path
    or judge/report_spec.py's no-judge path -- this function does not care
    which) into ONE Result v0 document spanning all of them: `book report build`
    takes exactly one sealed Result as its bundle's root, so a multi-day
    report needs its days combined before `book result build` ever sees them, not
    multiple separate bundles.

    Concatenates every document's claims[] (fails closed -- RollupError -- if
    two documents share a claim id, which would mean two different inputs
    both computed a verdict for what the schema's own closed id space treats
    as the same claim, or if they don't all share one contract_ref, which
    would mean mixing results from two different compiler/contracts/specs into one
    document) and recomputes aggregate.buckets and
    aggregate.coverage.evaluated_population from the merged claims list
    directly, never by trusting the inputs' own buckets/evaluated_population
    verbatim -- a bug in how an input computed those can't survive into the
    merge undetected. aggregate.coverage.excluded_not_applicable is summed from
    the inputs' own values: an exclusion has no claim to recompute it from (this
    module's docstring), so a bad count in one input survives into the merge.
    Refuses claims of one requirement that disagree on out_of_scope_allowed
    (section 4.2: every claim of one requirement carries the same value), which a
    Result built before this module copied the flag would bring: rebuild it. Likewise
    refuses claims of one requirement that disagree on applies_from, a date against its
    absence included (section 4.3). Applicability, not_yet_in_force and unknown_count are
    derived again at the merged `generated_at` (aggregate_of), so a claim later on its own
    day may be in force in the merge."""
    docs = list(docs)
    if not docs:
        raise RollupError("merge_result_v0_documents needs at least one document")
    contract_refs = {c["contract_ref"] for d in docs for c in d["claims"]}
    if len(contract_refs) > 1:
        raise RollupError(f"documents carry more than one contract_ref: {sorted(contract_refs)!r}")
    claims = [c for d in docs for c in d["claims"]]
    seen = set()
    dupes = sorted({c["id"] for c in claims if c["id"] in seen or seen.add(c["id"])})
    if dupes:
        raise RollupError(f"documents share claim id(s): {dupes!r}")
    flags = {}
    for c in claims:
        flags.setdefault((c["contract_ref"], c["requirement_ref"]), set()).add(bool(c.get("out_of_scope_allowed")))
    mixed = sorted(ref for (_, ref), seen in flags.items() if len(seen) > 1)
    if mixed:
        raise RollupError(f"documents disagree on out_of_scope_allowed for requirement(s) {mixed!r}: "
                          "rebuild the older document(s) from their reports")
    dates = {}
    for c in claims:
        if "applies_from" in c:
            applies_from_date(c["applies_from"], f"claim {c['id']!r}: applies_from")
        dates.setdefault((c["contract_ref"], c["requirement_ref"]), set()).add(c.get("applies_from"))
    mixed = sorted(ref for (_, ref), seen in dates.items() if len(seen) > 1)
    if mixed:
        raise RollupError(f"documents disagree on applies_from for requirement(s) {mixed!r}: "
                          "rebuild the older document(s) from their reports")
    # Where the contract is published here, every claim carries exactly the date it gives the
    # requirement, or none where it gives none: a Result built before its claims copied the date
    # would count a requirement not yet in force as in force, and an invented date the reverse.
    # contract_dates refuses a malformed ref, and any unpublished version of a dated contract, for
    # every ref before the fallback for an unpublished one applies.
    published = {ref: contract_dates(ref) for ref in contract_refs}
    stale = sorted(req for (ref, req), seen in dates.items()
                   if is_published(ref) and seen != {published[ref].get(req)})
    if stale:
        raise RollupError(f"claims of requirement(s) {stale!r} do not carry the date the published contract gives "
                          "them (applies_from): rebuild the older document(s) from their reports")
    excluded_not_applicable = sum(d["aggregate"]["coverage"]["excluded_not_applicable"] for d in docs)
    merged = {
        "result_version": "evidence-result-v0",
        "generated_at": sealed_spelling(generated_at),
        "claims": claims,
        "aggregate": aggregate_of(claims, excluded_not_applicable, generated_at),
        "view": {
            "spec_version": "presentation/v1",
            "title": title,
        },
    }
    coverage = merge_coverage_reports(d.get("coverage_report") for d in docs)
    if coverage:
        merged["coverage_report"] = coverage
    # A pack's subject-history and day-record sections (judge/subject_history.py, judge/day_record.py)
    # are combined across the days and must be on every day or none; any other document-level x- member
    # is per-document and not carried.
    sections = ("subject_history", "day_record")
    names = {n for d in docs for n, v in d.items() if n.startswith("x-") and isinstance(v, dict)
             and any(key in v for key in sections)}
    for name in sorted(names):
        merged[name] = {}
        for key in sections:
            absent = [d["view"]["title"] for d in docs if key not in (d.get(name) or {})]
            if len(absent) == len(docs):
                continue
            if absent:
                raise RollupError(f"{name} {key} is missing from some documents: {absent!r}")
            if key == "subject_history":
                merged[name].update(merge_subject_history([d[name] for d in docs]))
            else:
                merged[name][key] = merge_day_records([d[name][key] for d in docs])
    return merged
