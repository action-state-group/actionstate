#!/usr/bin/env python3
"""Compile a pack source into a daily-judge-and-close spec plus a report
presentation extension, so a person can change the criteria, recompile and rerun
against the same data, and select the report template the results render through.

Relationship to the skill: skills/outcome-pack-author/SKILL.md has an agent draft
the pack source from a value proposition (step 1, the only LLM step) and runs this
script on it (step 2). Report templates are a presentation concern kept outside
the contract and judging layer, carried as a bundle `extensions` block.

This script does not compile an arbitrary contract's counterparty/join/
weekly-blind-expert parts. It realizes the clause/tier rules (one clause per
judged criterion decomposed into one axis; `tier: recomputed` rejected unless a
fold answers it; disclosure/sample_policy passed through unchanged), scoped to one
family of contract: an outcomes pack whose clauses are grouped into named
"checks" (a presentational grouping) plus a selected, switchable report template.

Input: a pack source (YAML; see packs/airline-support-outcomes/pack-source.yaml
for the worked example and field-by-field comments). Output, under --out (a pack's
compiled files live beside its source, `packs/<name>/compiled`; at least two path
segments inside the repo):

  - compiled.json      -- the specialised daily-judge-and-close spec, the shape
                           judge/run_daily.py / rollup_day.py run.
  - judge-prompt.md     -- generated judge instructions, one per compiled pack.
  - axes.json           -- the outcome/checks/axes document judge-prompt.md and
                           compiled.json both refer to.
  - presentation.json   -- what goes on the bundle's extensions: the empty
                           contract-report/v1 opt-in, plus chart-views/v1 for a
                           pack that declares views. compiler/wire_presentation.py
                           wires it.
  - wording.en.json     -- the pack's words for the report page, an
                           aac.wording-pack/v0 laid out as report.template says,
                           with its SHA-256 in wording.en.sha256. The page
                           gets them from the builder's --wording, never from
                           the bundle.

`validate` and `compile` of a pack with a report template ask capsulectl's own
wording-pack check (`capsulectl book report check-wording`, v0.1.15 or later; through
compiler/wording_pack.py), so a word the page would refuse is refused here, before
anything is written. The capsulectl is $CAPSULECTL, else `capsulectl` on PATH; without
one that has the verb the run stops and says so.

Deterministic: the same pack source compiles to byte-identical output every time
(no wall-clock, no randomness) -- see compiler/tests/test_pack_compile.py. Refuses an
invalid pack source before writing anything, reporting every issue found, in the
`{"valid": bool, "issues": [...]}` shape `capsulectl contract validate --json`
uses.

A pack source with `scope: {kind: conduct}` is a private pack (judged only for its
owner, never sent to a counterparty) in the same form as an after-the-fact one.
A pack source with `scope: {kind: live}` is a
capsule-engine live pack; compiler/live_pack.py validates it, and `compile` writes
contract.json (the Evidence Contract) and pack-definition.json (the engine's pack
definition and its definition_digest, also printed by `project`) instead of the
four documents above; a fold `file` it names is read relative to the source's
directory, as capsule-engine reads it. A pack source with `scope: {kind: admission}` is an
admission pack (docs/skills/admission-pack-profile-v0.md); compiler/admission_pack.py
validates it, and `compile` writes contract.json and pack-definition.json, the
pinned artifact the evaluator reads.

    python3 compiler/pack_compile.py validate packs/airline-support-outcomes/pack-source.yaml
    python3 compiler/pack_compile.py compile packs/airline-support-outcomes/pack-source.yaml \\
        --out packs/airline-support-outcomes/compiled
"""
import argparse
import datetime
import functools
import hashlib
import importlib.util
import json
import pathlib
import re
import subprocess
import sys

import yaml

import admission_pack
import deal_pack
import disclosure_pack
import chart_views
import live_pack
import wire_presentation
import wording_pack

TIERS = {"judged", "recomputed"}
# A criterion's optional `requirement_tier` (Evidence Contract requirement `tier`):
# whether it decides the overall answer. Distinct from `tier` above (how it is checked).
REQUIREMENT_TIERS = {"must_have", "informational"}

# judge/rollup.py's CASE_SEPARATOR, repeated here rather than imported so
# this compiler keeps no dependency on the rollup modules: a day document's
# claim id is <case_id>::<clause_id>, so no check or criterion id may carry it.
CASE_SEPARATOR = "::"

# capsule-engine's own closed vocabulary for judge_pin.input_refs (PR #96,
# "judge_pin for mode: judged obligations", `capsule_engine/packs/schema.py`'s
# `NORMALIZED_ACTION_FIELDS`, commit 9069cf70aa562b42c9983d7277ec1ce2e1e34ce5).
# Vendored as a flat constant, not imported: capsule-engine is a separate repo
# this one does not depend on at runtime, only in the cross-check test
# (judge/tests/test_judge_pin_capsule_engine_96.py, vectors/skills/capsule-engine/).
# A judged criterion's own `judge_input_refs` (below) must be drawn from this
# set -- the same "unregistered is a typo" doctrine this file already applies
# to TIERS/MEASURABILITY -- so a typo'd field name is refused at compile time,
# long before it would reach capsule-engine's own loader.
NORMALIZED_ACTION_FIELDS = frozenset(
    {
        "amount_minor",
        "currency",
        "target",
        "cited_mandate_capsule_id",
        "equivalence_key",
        "model_id",
        "provider",
        "rail",
        "counterparty_account_ref",
        "outgoing_content",
        "recurrence",
    }
)

# Orthogonal to tier (docs/skills/jev-judge.md): tier is checkability (recomputed = a
# stranger can re-run it, judged = trust the model), measurability is corpus
# coverage (is the signal this row needs actually present here at all). A
# semantic row is normally measurability: measured, mode: judged -- declaring
# a judged row declared_not_measured is a category error ("this corpus carries
# no signal for it"), not a description of "we judge it instead of computing
# it deterministically".
MEASURABILITY = {"measured", "declared_not_measured"}

# Rubric switches (judge/run_daily.py's effective_tier()/effective_claim()):
# a pack source MAY declare a top-level `switches: {flag: bool, ...}` block (passed
# through to compiled.json verbatim -- run_daily.py reads it generically, by
# whatever flag name a clause's own tier_switch/claim_switch names, never a fixed
# list here) plus, per criterion, an optional `tier_switch` ({flag, tier_when_on})
# and/or `claim_switch` ({flag, claim_when_on}) -- validated below only for shape
# and that the flag they name is actually declared in `switches`, so a typo'd flag
# can never compile to a silently-inert switch.


def _strip_strings(obj):
    """YAML's folded (`>`) block scalars keep a single trailing newline; strip
    every string leaf once, right after loading, so no field downstream has to
    remember to do it itself."""
    if isinstance(obj, str):
        return obj.strip()
    if isinstance(obj, list):
        return [_strip_strings(v) for v in obj]
    if isinstance(obj, dict):
        return {k: _strip_strings(v) for k, v in obj.items()}
    return obj


def load_source(text):
    """A pack source's YAML text -> the mapping every other function takes. An
    after-the-fact source has its strings stripped (_strip_strings); a live one
    keeps them as written, because capsule-engine digests a pack's strings
    as they are (`statement: >` keeps its trailing newline, `>-` does not)."""
    source = yaml.safe_load(text)
    # Only a source that is after_the_fact as written is stripped: a kind that is
    # neither (" live ") is left as is and refused by validate_scope, never
    # stripped into a live source.
    return _strip_strings(source) if live_pack.scope_kind(source) in ("after_the_fact", "conduct") else source


# The words of a report page, under the keys capsule-viewer
# spec/contract-report-module-v1.md section 3 defines, plus the module's
# `layout.grouping`. A template builds the entries of one pack's wording pack;
# build_wording_pack adds the contract they are written for.
def _outcome_wording(source):
    """report.template outcome-report/v1: the Outcomes layout (`lines`). A
    check's question heads its group; each criterion is a row, named by its
    label. No `row.<ref>.detail`: that key is a row's explanation, shown under
    the rule's own text, which the page reads from the sealed claims, and a
    pack source of this template has no explanation besides that text."""
    entries = {"layout.grouping": "lines"}
    for check in source["checks"]:
        entries[f"group.{check['id']}.title"] = check["question"]
        for crit in check["criteria"]:
            entries[f"row.{check['id']}.{crit['id']}.label"] = crit["label"]
    return entries


def _eu_ai_act_wording(source):
    """report.template eu-ai-act-obligations-report/v2: the obligations layout
    (`groups`). A check is an OBLIGATION (one article), each criterion a TEST
    under it, with an optional finding template. Whether an obligation is in
    force is read from the sealed claims, so only its note is a word here."""
    entries = {"layout.grouping": "groups",
               "report.regulation": source.get("regulation", "Regulation (EU) 2024/1689")}
    if source.get("rubric_version"):
        entries["report.rubric_version"] = str(source["rubric_version"])
    # The page's heading and title are the pack's own name. The layout's default words are the EU AI Act pack's, so
    # only a pack with another name writes them (and the EU pack compiles to the same bytes).
    name = PACK_TITLES.get(source.get("pack_id"), source.get("pack_id"))
    if f"{name} report" != _EU_AI_ACT_HEADING:
        entries["groups.kicker"] = entries["page.title"] = f"{name} report"
    protocol = source.get("quality_protocol") or {}
    for member, key in (("protocol", "report.quality_protocol"), ("cadence", "report.quality_cadence"),
                        ("note", "report.quality_note")):
        if protocol.get(member):
            entries[key] = str(protocol[member])
    for check in source["checks"]:
        group = f"group.{check['id']}"
        entries[f"{group}.title"] = check["title"]
        # A practice or airline-rule group cites no article: `no_citation` says so in its place.
        entries[f"{group}.citation"] = check.get("article") or check["no_citation"]
        entries[f"{group}.summary"] = check["plain"]
        entries[f"{group}.method"] = check["method"]
        entries[f"{group}.applicability"] = check["applicability"]["note"]
        for i, term in enumerate(check.get("judged_terms") or [], 1):
            entries[f"{group}.judged_term.{i}"] = term
        for crit in check["criteria"]:
            row = f"row.{check['id']}.{crit['id']}"
            entries[f"{row}.label"] = crit.get("card_label") or crit["label"]
            detail = crit.get("card_detail") or crit["text"]
            # A description that only says the label again would print it twice.
            if _sentence(detail) != _sentence(entries[f"{row}.label"]):
                entries[f"{row}.detail"] = detail
            if crit.get("not_evaluable_note"):
                entries[f"{row}.not_evaluable"] = crit["not_evaluable_note"]
            # The row's own rule id where the pack names one (#847, D).
            if crit.get("rule_id"):
                entries[f"{row}.rule_id"] = crit["rule_id"]
            finding = crit.get("finding")
            if finding:
                entries[f"{row}.finding_id"] = finding["id"]
                entries[f"{row}.finding"] = finding["observed"]
                entries[f"{row}.finding_owner"] = finding["owner_due"]
    return entries


#: The heading the obligations layout's default words give (report/viewer contract-report-eu-ai-act.en.json).
_EU_AI_ACT_HEADING = "EU AI Act obligations report"


def _sentence(text):
    """`text` as compared for repetition: spacing and a final full stop aside."""
    return " ".join(str(text).split()).rstrip(".")


# Each pack's name for people, which report titles use. Kept here, keyed by
# pack_id, not in the pack source: the judge pin carries pack_source_digest, a
# hash over the whole pack source, so a field there would move every pin. A pack
# with no entry compiles without a title, and reports fall back to its contract id.
PACK_TITLES = {
    "airline-support-outcomes": "Airline support outcomes",
    "eu-ai-act-obligations": "EU AI Act obligations",
    "uk-fca-handbook-obligations": "UK FCA Handbook obligations",
    "asg/everyday-rules": "Everyday Rules",
    "inference-deals": "Inference deals",
}

# A deterministic pack names one of these instead of a judge: the module under
# compiler/evaluators/ that answers every one of its criteria from the sealed
# records, in process, with no model (judge/report.sh runs it). Unregistered
# is a typo, as with TIERS.
EVALUATORS = frozenset({"inference_deals"})

# AAC inference-service history profile v0 section 6.1: a period policy has
# exactly these members.
PERIOD_POLICY_KEYS = ("epoch", "length_s", "min_length_s", "floor", "suppression")

# The report-template registry: this is the "pluggable" seam. A template names
# the layout and words of a pack's report page. Adding one means registering a
# builder here; selecting one no one registered is a
# validation failure (see validate_source), never a silent fallback to this one.
REPORT_TEMPLATES = {
    "outcome-report/v1": _outcome_wording,
    "eu-ai-act-obligations-report/v2": _eu_ai_act_wording,
}


# What a finding template carries: its id, what was observed, and a placeholder for who follows up.
FINDING_KEYS = ("id", "observed", "owner_due")


# #758: what each row says about whom it binds and whether a transcript can decide it.
BINDS_VALUES = ("yes", "only_if_provider", "only_if_condition", "only_if_high_risk", "not_an_ai_act_duty")
DECIDABLE_VALUES = ("yes", "partly", "no")
CLASSIFICATIONS = ("not_high_risk", "high_risk")


def _validate_row_columns(crit, cwhere, no_citation, source):
    """The two columns every row of an eu-ai-act-obligations-report/v2 pack states
    (`binds`, `decidable`: a value from a closed set and the reason), and the
    `applies_if: high_risk` gate that needs the pack's declared precondition."""
    issues = []
    for key, allowed in (("binds", BINDS_VALUES), ("decidable", DECIDABLE_VALUES)):
        col = crit.get(key)
        if not isinstance(col, dict) or set(col) != {"value", "reason"}:
            issues.append(f"{cwhere}.{key} must be a mapping with exactly value and reason")
            continue
        if col["value"] not in allowed:
            issues.append(f"{cwhere}.{key}.value must be one of {list(allowed)}, got {col['value']!r}")
        if not isinstance(col["reason"], str) or not col["reason"].strip():
            issues.append(f"{cwhere}.{key}.reason must be a non-empty string")
    binds = (crit.get("binds") or {}).get("value") if isinstance(crit.get("binds"), dict) else None
    if no_citation != (binds == "not_an_ai_act_duty"):
        issues.append(f"{cwhere}: binds.value not_an_ai_act_duty belongs to a check with no_citation, and only to one")
    if "applies_if" in crit:
        if crit["applies_if"] != "high_risk":
            issues.append(f"{cwhere}.applies_if must be 'high_risk', got {crit['applies_if']!r}")
        if binds != "only_if_high_risk":
            issues.append(f"{cwhere}: applies_if high_risk needs binds.value only_if_high_risk")
        pre = source.get("precondition")
        if not isinstance(pre, dict) or pre.get("classification") not in CLASSIFICATIONS:
            issues.append(f"{cwhere}.applies_if needs the pack's precondition with classification in {list(CLASSIFICATIONS)}")
    elif binds == "only_if_high_risk":
        issues.append(f"{cwhere}: binds.value only_if_high_risk needs applies_if: high_risk")
    return issues


def _validate_precondition(source):
    pre = source.get("precondition")
    if pre is None:
        return []
    if not isinstance(pre, dict):
        return ["precondition must be a mapping"]
    issues = []
    for key in ("intended_purpose", "classification", "basis", "changes_if", "declared_by", "declared_at"):
        if not isinstance(pre.get(key), str) or not pre[key].strip():
            issues.append(f"precondition.{key} must be a non-empty string")
    for extra in sorted(set(pre) - {"intended_purpose", "classification", "basis", "changes_if",
                                    "declared_by", "declared_at"}, key=str):
        issues.append(f"precondition.{extra} is not a precondition member")
    if pre.get("classification") not in CLASSIFICATIONS:
        issues.append(f"precondition.classification must be one of {list(CLASSIFICATIONS)}")
    if isinstance(pre.get("declared_at"), str) and not _is_iso_date(pre["declared_at"]):
        issues.append("precondition.declared_at must be a date, YYYY-MM-DD")
    return issues


def _validate_retired(source):
    retired = source.get("retired")
    if retired is None:
        return []
    if not isinstance(retired, list):
        return ["retired must be a list"]
    issues = []
    live = {f"{c.get('id')}.{k.get('id')}" for c in source.get("checks") or [] if isinstance(c, dict)
            for k in c.get("criteria") or [] if isinstance(k, dict)}
    for i, row in enumerate(retired):
        where = f"retired[{i}]"
        if not isinstance(row, dict) or set(row) != {"id", "was_row", "article", "reason"}:
            issues.append(f"{where} must be a mapping with exactly id, was_row, article and reason")
            continue
        for key in ("id", "article", "reason"):
            if not isinstance(row[key], str) or not row[key].strip():
                issues.append(f"{where}.{key} must be a non-empty string")
        if not isinstance(row["was_row"], int) or isinstance(row["was_row"], bool):
            issues.append(f"{where}.was_row must be an integer")
        if isinstance(row.get("id"), str) and row["id"] in live:
            issues.append(f"{where}.id {row['id']!r} is retired and still a row of the pack")
    return issues


def _validate_eu_ai_act_fields(source):
    """Extra validation for report.template == "eu-ai-act-obligations-report/v2" --
    the obligation/test metadata _eu_ai_act_wording reads but the
    generic validate_source() above knows nothing about. Same "absent is
    never pass" discipline: a check missing its article/title/plain/
    applicability/method, or a criterion whose finding block is malformed,
    fails validation here rather than KeyError-ing during compile or (worse)
    silently shipping a wording pack with a missing word the card
    renders as blank."""
    issues = _validate_precondition(source) + _validate_retired(source)
    checks = source.get("checks")
    if not isinstance(checks, list):
        return issues  # the generic validator already flagged this
    for i, check in enumerate(checks):
        if not isinstance(check, dict):
            continue
        where = f"checks[{i}]"
        # A check cites an article, or says in `no_citation` that it cites none (a
        # customer-service practice or airline rule, never an AI Act duty); never both.
        has_article, has_no_citation = "article" in check, "no_citation" in check
        if has_article == has_no_citation:
            issues.append(f"{where} needs exactly one of article and no_citation")
        for key in ("title", "plain", "method") + (("article",) if has_article else ("no_citation",)):
            if not isinstance(check.get(key), str) or not check[key].strip():
                issues.append(f"{where}.{key} must be a non-empty string (eu-ai-act-obligations-report/v2 requires it)")
        applicability = check.get("applicability")
        if not isinstance(applicability, dict) or applicability.get("status") not in ("in_force", "future"):
            issues.append(f"{where}.applicability must be a mapping with status in_force|future")
        elif not isinstance(applicability.get("note"), str) or not applicability["note"].strip():
            issues.append(f"{where}.applicability.note must be a non-empty string")
        if "judged_terms" in check and not isinstance(check["judged_terms"], list):
            issues.append(f"{where}.judged_terms must be a list")
        criteria = check.get("criteria")
        if not isinstance(criteria, list):
            continue  # the generic validator already flagged a missing or non-list criteria
        for j, crit in enumerate(criteria):
            if not isinstance(crit, dict):
                continue
            cwhere = f"{where}.criteria[{j}]"
            issues += _validate_row_columns(crit, cwhere, "no_citation" in check, source)
            finding = crit.get("finding")
            if finding is not None:
                if not isinstance(finding, dict):
                    issues.append(f"{cwhere}.finding must be a mapping")
                    continue
                for key in FINDING_KEYS:
                    if not isinstance(finding.get(key), str) or not finding[key].strip():
                        issues.append(f"{cwhere}.finding.{key} must be a non-empty string")
                # A finding states what was observed. A grade (severity) or advice
                # (a recommendation) is not part of it (Steven, 2026-11-23, #201).
                for key in sorted(set(finding) - set(FINDING_KEYS), key=str):
                    issues.append(f"{cwhere}.finding.{key} is not a finding member (allowed: {', '.join(FINDING_KEYS)})")
    return issues


REPORT_TEMPLATE_EXTRA_VALIDATORS = {"eu-ai-act-obligations-report/v2": _validate_eu_ai_act_fields}

# The report settings a pack may carry. Anything else is refused: the report states
# outcomes, and settings that are not about presenting them (pricing a resolution,
# for one) belong to a product that consumes the report, not to the pack.
REPORT_KEYS = ("template", "percentages")

# evidencebook spec/contract-report-v1.md section 1: a producer's opt-in to the
# contract-report view, a closed empty object, and the only display block a
# report carries. report.template stays in the pack source as the builder
# selector above: the judge pin carries pack_source_digest, a hash over the
# whole pack source (judge/judge_pin.py), so renaming it would move every pin
# and start a new pin scope for work already judged.
CONTRACT_REPORT_KEY = "contract-report/v1"

def _validate_deterministic(source, checks):
    """The rules a deterministic pack (one naming an `evaluator`) adds: no judge
    anywhere, every criterion recomputed by a named fold, and a reporting window
    of whole closed periods under an AAC period policy."""
    issues = []
    if source["evaluator"] not in EVALUATORS:
        issues.append(f"evaluator must be one of {sorted(EVALUATORS)}, got {source['evaluator']!r}")
    if "judge" in source or "judge_batch" in source:
        issues.append("a deterministic pack names an evaluator and no judge: drop judge/judge_batch")
    for i, check in enumerate(checks):
        for j, crit in enumerate(check.get("criteria") or [] if isinstance(check, dict) else []):
            if isinstance(crit, dict) and crit.get("tier") != "recomputed":
                issues.append(f"checks[{i}].criteria[{j}].tier must be 'recomputed' in a deterministic pack")
            if isinstance(crit, dict) and (crit.get("tier_switch") or crit.get("recompute_precheck")):
                issues.append(f"checks[{i}].criteria[{j}]: tier_switch and recompute_precheck need a judge")
    window = source.get("window")
    if not isinstance(window, dict) or set(window) != {"months", "period_policy"}:
        return issues + ["window must be exactly {months, period_policy}"]
    months = window["months"]
    if isinstance(months, bool) or not isinstance(months, int) or months < 1:
        issues.append(f"window.months must be a positive integer, got {months!r}")
    policy = window["period_policy"]
    if not isinstance(policy, dict) or set(policy) != set(PERIOD_POLICY_KEYS):
        return issues + [f"window.period_policy must have exactly {list(PERIOD_POLICY_KEYS)}"]
    for key in ("length_s", "min_length_s", "floor"):
        v = policy[key]
        if isinstance(v, bool) or not isinstance(v, int) or v < 1:
            issues.append(f"window.period_policy.{key} must be a positive integer, got {v!r}")
    if isinstance(policy["length_s"], int) and isinstance(policy["min_length_s"], int) \
            and policy["length_s"] < policy["min_length_s"]:
        issues.append("window.period_policy.length_s must be at least min_length_s")
    if policy["suppression"] != "complementary":
        issues.append("window.period_policy.suppression must be 'complementary'")
    if not isinstance(policy["epoch"], str) or not re.fullmatch(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z", policy["epoch"]):
        issues.append("window.period_policy.epoch must be an RFC 3339 UTC time like 2026-01-05T00:00:00Z")
    return issues


@functools.lru_cache(maxsize=None)
def _cards(binary):
    """The cards `capsulectl book report build --card` renders, as `capsulectl book report cards` of `binary` prints
    them (evidencebook#1243); PackError when it gives none."""
    verb = ("book", "report", "cards")
    try:
        proc = subprocess.run([binary, *verb], stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=60)
    except (OSError, subprocess.TimeoutExpired) as e:
        raise wording_pack.PackError(f"cannot run {binary} to list the report cards ({e}): put a capsulectl with the "
                                     "book plugin on PATH or set CAPSULECTL") from None
    try:
        cards = json.loads(proc.stdout)["cards"] if proc.returncode == 0 else None
    except (ValueError, KeyError, TypeError):
        cards = None
    if not (isinstance(cards, list) and cards and all(isinstance(c, str) for c in cards)):
        detail = proc.stderr.strip() or proc.stdout.strip() or f"exited {proc.returncode} with no message"
        raise wording_pack.PackError(f"{binary} {' '.join(verb)} listed no report cards: {detail}")
    return tuple(cards)


def validate_source(source, base_dir=None, engine=None, live_engine=None):
    """Every issue found, not just the first -- same `issues[]` convention
    `capsulectl contract validate --json` uses.
    A failing validation means nothing downstream is compiled. base_dir is the
    source's directory, which a live pack's fold files are read relative to."""
    issues = []
    if not isinstance(source, dict):
        return ["pack source must be a mapping"]

    # `scope.kind`, required (#708); after_the_fact is everything below.
    scope_issues = live_pack.validate_scope(source)
    if scope_issues:
        return scope_issues
    if live_pack.is_live(source):
        return live_pack.validate_live(source, base_dir, live_engine)
    if admission_pack.is_admission(source):
        return admission_pack.validate_admission(source, engine)
    if deal_pack.is_deal(source):
        return deal_pack.validate_deal(source)
    if disclosure_pack.is_disclosure(source):
        return disclosure_pack.validate_disclosure(source)

    def require_str(key):
        v = source.get(key)
        if not isinstance(v, str) or not v.strip():
            issues.append(f"{key} must be a non-empty string")

    for key in ("pack_id", "pack_version", "rubric_version", "outcome_statement", "resolution_rule", "counterparty"):
        require_str(key)

    # contract_ref (build_compiled_json: f"{pack_id}@{pack_version}") must match the
    # Evidence Result v0 ContractRef pattern "^[^@\\s]+@[^@\\s]+$": an "@" or whitespace
    # in either half would compile a pack that `capsulectl book result build` refuses.
    for key in ("pack_id", "pack_version"):
        v = source.get(key)
        if isinstance(v, str) and ("@" in v or re.search(r"\s", v)):
            issues.append(f"{key} must not contain '@' or whitespace (used verbatim in contract_ref: <pack_id>@<pack_version>)")

    # The ruleset whose code checks answer this pack's rules first (#2875), a ruleset id prefix.
    if "code_check_ruleset" in source:
        ruleset = source["code_check_ruleset"]
        if not isinstance(ruleset, str) or not ruleset.strip() or not ruleset.endswith("/"):
            issues.append("code_check_ruleset must be a non-empty string ending in '/'")
    switches = source.get("switches")
    if switches is not None:
        if not isinstance(switches, dict):
            issues.append("switches must be a mapping of flag name -> boolean")
            switches = {}
        else:
            for flag, val in switches.items():
                if not isinstance(val, bool):
                    issues.append(f"switches.{flag} must be a boolean, got {val!r}")
            if "not_applicable_verdict" in switches:
                issues.append("switches.not_applicable_verdict is a retired name: use out_of_scope_verdict "
                              "(the criterion does not apply here -- never met, never not_met)")
    else:
        switches = {}

    if "judge_batch" in source and not isinstance(source["judge_batch"], bool):
        issues.append("judge_batch must be a boolean")

    checks = source.get("checks")
    if not isinstance(checks, list) or not checks:
        issues.append("checks must be a non-empty list")
        checks = []

    seen_check_ids, seen_clause_ids, seen_rule_ids = set(), set(), set()
    for i, check in enumerate(checks):
        where = f"checks[{i}]"
        if not isinstance(check, dict):
            issues.append(f"{where} must be a mapping")
            continue
        check_id = check.get("id")
        if not isinstance(check_id, str) or not check_id.strip():
            issues.append(f"{where}.id must be a non-empty string")
            check_id = None
        elif CASE_SEPARATOR in check_id:
            issues.append(f"{where}.id {check_id!r} contains {CASE_SEPARATOR!r}, the separator a day "
                          "document's claim ids use between case id and clause id")
            check_id = None
        elif check_id in seen_check_ids:
            issues.append(f"duplicate check id: {check_id!r}")
        else:
            seen_check_ids.add(check_id)
        if not isinstance(check.get("question"), str) or not check["question"].strip():
            issues.append(f"{where}.question must be a non-empty string")

        criteria = check.get("criteria")
        if not isinstance(criteria, list) or not criteria:
            issues.append(f"{where}.criteria must be a non-empty list")
            criteria = []
        for j, crit in enumerate(criteria):
            cwhere = f"{where}.criteria[{j}]"
            if not isinstance(crit, dict):
                issues.append(f"{cwhere} must be a mapping")
                continue
            crit_id = crit.get("id")
            if not isinstance(crit_id, str) or not crit_id.strip():
                issues.append(f"{cwhere}.id must be a non-empty string")
                crit_id = None
            elif CASE_SEPARATOR in crit_id:
                # A day document's claim id is <case_id>::<clause_id>, regrouped on
                # the LAST "::" (judge/result_v0.py:headline_from_result): a clause
                # id carrying it would split one case into two.
                issues.append(f"{cwhere}.id {crit_id!r} contains {CASE_SEPARATOR!r}, the separator a day "
                              "document's claim ids use between case id and clause id")
                crit_id = None
            for key in ("label", "text"):
                if not isinstance(crit.get(key), str) or not crit[key].strip():
                    issues.append(f"{cwhere}.{key} must be a non-empty string")
            if "requirement_tier" in crit:
                rt = crit["requirement_tier"]
                if not isinstance(rt, str) or rt not in REQUIREMENT_TIERS:
                    issues.append(f"{cwhere}.requirement_tier must be one of {sorted(REQUIREMENT_TIERS)}, got {rt!r}")
            tier = crit.get("tier")
            if tier not in TIERS:
                issues.append(f"{cwhere}.tier must be one of {sorted(TIERS)}, got {tier!r}")
            elif tier == "recomputed" and not crit.get("fold_id"):
                issues.append(
                    f"{cwhere}: tier 'recomputed' needs a fold_id naming the "
                    "capsulectl-engine fold that answers it -- a recomputed clause naming "
                    "none is rejected here rather than approximated with a judge "
                    "(skills/outcome-pack-author/SKILL.md's own rule for this tier). "
                    "This only checks that a fold_id is named, not that it matches a real, "
                    "registered fold -- the capsulectl-engine plugin that would run one "
                    "doesn't exist yet (skills/README.md, \"Still pending\")."
                )
            if "recompute_eligible" in crit and not isinstance(crit["recompute_eligible"], bool):
                issues.append(f"{cwhere}.recompute_eligible must be a boolean")
            if "ask" in crit:
                ask = crit["ask"]
                if tier != "judged":
                    issues.append(f"{cwhere}.ask is for a judged criterion: it names what a judge that could not decide asks for")
                elif not isinstance(ask, dict) or set(ask) != {"derivation"} or not isinstance(ask["derivation"], str) \
                        or not ask["derivation"].strip():
                    issues.append(f"{cwhere}.ask must be exactly {{derivation: <name>}}")
            if "never_out_of_scope" in crit and not isinstance(crit["never_out_of_scope"], bool):
                issues.append(f"{cwhere}.never_out_of_scope must be a boolean")
            if "never_not_applicable" in crit:
                issues.append(f"{cwhere}.never_not_applicable is a retired name: use never_out_of_scope")
            # Source-rule provenance, for a pack whose criteria are rows of some
            # outside rule set (e.g. packs/everyday-rules) rather than hand-authored
            # outcome criteria: optional, generic, never airline-specific.
            if "rule_id" in crit and (not isinstance(crit["rule_id"], str) or not crit["rule_id"].strip()):
                issues.append(f"{cwhere}.rule_id must be a non-empty string")
            elif crit.get("rule_id") in seen_rule_ids:
                # Two judged clauses sharing a rule_id would collapse to one entry
                # in judge/judge_bundle.py's select_clauses() by_rule_id lookup,
                # silently dropping whichever criterion lost the collision.
                issues.append(f"duplicate rule_id across the pack: {crit['rule_id']!r}")
            elif crit.get("rule_id"):
                seen_rule_ids.add(crit["rule_id"])
            # The date the obligation binds (#46): compiled into the contract's
            # clause.effective_from, left out of source_digest.
            if "effective_from" in crit and not _is_iso_date(crit["effective_from"]):
                issues.append(f"{cwhere}.effective_from must be a date, YYYY-MM-DD")
            if "measurability" in crit and crit["measurability"] not in MEASURABILITY:
                issues.append(f"{cwhere}.measurability must be one of {sorted(MEASURABILITY)}, "
                              f"got {crit['measurability']!r}")
            if "rule_half" in crit and not isinstance(crit["rule_half"], bool):
                issues.append(f"{cwhere}.rule_half must be a boolean")
            # What a code check's "does not apply" means for a rule_half row (#2875): `rule_not_applicable`, the
            # whole rule does not apply; `judge`, the code part counts as met and the judge decides its own part.
            if "on_code_not_applicable" in crit:
                if crit["on_code_not_applicable"] not in ("judge", "rule_not_applicable"):
                    issues.append(f"{cwhere}.on_code_not_applicable must be one of ['judge', 'rule_not_applicable'], "
                                  f"got {crit['on_code_not_applicable']!r}")
                elif crit.get("rule_half") is not True:
                    issues.append(f"{cwhere}.on_code_not_applicable is for a rule_half criterion")
            elif crit.get("rule_half") is True and "code_check_ruleset" in source:
                issues.append(f"{cwhere}.on_code_not_applicable is required on a rule_half criterion when the pack "
                              "sets code_check_ruleset")
            # The rule asks the person before an action (#2875): a code check's "fail" says asking was needed, and
            # whether they said yes decides the row.
            if "asks_first" in crit and not isinstance(crit["asks_first"], bool):
                issues.append(f"{cwhere}.asks_first must be a boolean")
            # What the row's asking is about, in the sentence its code answer is told with ("this booking").
            if "asked_about" in crit and (not isinstance(crit["asked_about"], str) or not crit["asked_about"].strip()):
                issues.append(f"{cwhere}.asked_about must be a non-empty string")
            # A code check's fail on a rule_half row that does not decide it: the judge does.
            if "on_code_fail" in crit:
                if crit["on_code_fail"] != "judge":
                    issues.append(f"{cwhere}.on_code_fail must be one of ['judge'], got {crit['on_code_fail']!r}")
                elif crit.get("rule_half") is not True:
                    issues.append(f"{cwhere}.on_code_fail is for a rule_half criterion")
            if "scope_note" in crit and (not isinstance(crit["scope_note"], str) or not crit["scope_note"].strip()):
                issues.append(f"{cwhere}.scope_note must be a non-empty string")
            # Presentation-only row text for the report card, when it must say
            # more than the label (eu-ai-act-obligations-report/v2 only); never judged.
            if "card_label" in crit and (not isinstance(crit["card_label"], str) or not crit["card_label"].strip()):
                issues.append(f"{cwhere}.card_label must be a non-empty string")
            # The same for the row's description: the report card shows it in
            # place of `text`; never judged.
            if "card_detail" in crit and (not isinstance(crit["card_detail"], str) or not crit["card_detail"].strip()):
                issues.append(f"{cwhere}.card_detail must be a non-empty string")
            # What the evidence for this row must hold: part of the compiled claim
            # and so of the contract's evidence rule, never one of the report card's words.
            if "register_note" in crit and (not isinstance(crit["register_note"], str)
                                            or not crit["register_note"].strip()):
                issues.append(f"{cwhere}.register_note must be a non-empty string")
            # A deterministic pre-check that runs before the judge on a judged
            # criterion and may replace its verdict for a session
            # (judge/recompute.py's RECOMPUTE_PRECHECKS, read by run_daily.py).
            # Named here, checked against the registry there, at run time.
            # The declared-precondition gate belongs to the EU obligations template, which
            # validates its declaration (_validate_row_columns); any other pack refuses it.
            report = source.get("report")
            if "applies_if" in crit and (not isinstance(report, dict)
                                         or report.get("template") != "eu-ai-act-obligations-report/v2"):
                issues.append(f"{cwhere}.applies_if is read only by the eu-ai-act-obligations-report/v2 template")
            if "recompute_precheck" in crit:
                if not isinstance(crit["recompute_precheck"], str) or not crit["recompute_precheck"].strip():
                    issues.append(f"{cwhere}.recompute_precheck must be a non-empty string")
                elif tier != "judged":
                    issues.append(f"{cwhere}.recompute_precheck applies only to a tier 'judged' criterion")
            # What an out_of_scope answer means for this row (e.g. "the situation
            # the rule is about never came up"), compiled into the claim beside
            # met/not_met -- so a row whose met_means names a situation is never
            # answered met when that situation never arose. Only where the row
            # can be answered out_of_scope at all.
            if "out_of_scope_means" in crit:
                oos = crit["out_of_scope_means"]
                if not isinstance(oos, str) or not oos.strip():
                    issues.append(f"{cwhere}.out_of_scope_means must be a non-empty string")
                elif not switches.get("out_of_scope_verdict"):
                    issues.append(f"{cwhere}.out_of_scope_means is set but switches.out_of_scope_verdict is "
                                  "off: the judge is never offered out_of_scope")
                elif crit.get("never_out_of_scope"):
                    issues.append(f"{cwhere}.out_of_scope_means contradicts never_out_of_scope")
            # The normalized action fields this criterion's own judge prompt
            # declares it reads -- capsule-engine #96's input_refs vocabulary
            # (NORMALIZED_ACTION_FIELDS, above). Optional: a criterion whose
            # prompt reads nothing in that closed vocabulary (most of this
            # pack's rows -- see packs/everyday-rules/pack-source.yaml's own
            # note) declares none; judge/judge_bundle.py's
            # declared_input_refs() unions whatever the clauses actually
            # judged in one call declare, and refuses to seal a judge_pin
            # when that union is empty rather than inventing a field name.
            if "judge_input_refs" in crit:
                refs = crit["judge_input_refs"]
                if not isinstance(refs, list) or not refs or not all(isinstance(r, str) for r in refs):
                    issues.append(f"{cwhere}.judge_input_refs must be a non-empty list of strings")
                else:
                    bad = sorted(set(refs) - NORMALIZED_ACTION_FIELDS)
                    if bad:
                        issues.append(f"{cwhere}.judge_input_refs names {bad!r}, not in capsule-engine's own "
                                      f"normalized action fields {sorted(NORMALIZED_ACTION_FIELDS)}")
                    if len(set(refs)) != len(refs):
                        issues.append(f"{cwhere}.judge_input_refs lists a field more than once")
            tier_switch = crit.get("tier_switch")
            if tier_switch is not None:
                if not isinstance(tier_switch, dict):
                    issues.append(f"{cwhere}.tier_switch must be a mapping")
                else:
                    flag = tier_switch.get("flag")
                    if not isinstance(flag, str) or not flag.strip():
                        issues.append(f"{cwhere}.tier_switch.flag must be a non-empty string")
                    elif flag not in switches:
                        issues.append(
                            f"{cwhere}.tier_switch.flag {flag!r} is not declared in the top-level "
                            "switches block -- a switch no one can ever turn on compiles to a silently "
                            "inert field"
                        )
                    if tier_switch.get("tier_when_on") not in TIERS:
                        issues.append(f"{cwhere}.tier_switch.tier_when_on must be one of {sorted(TIERS)}")
            claim_switch = crit.get("claim_switch")
            if claim_switch is not None:
                if not isinstance(claim_switch, dict):
                    issues.append(f"{cwhere}.claim_switch must be a mapping")
                else:
                    flag = claim_switch.get("flag")
                    if not isinstance(flag, str) or not flag.strip():
                        issues.append(f"{cwhere}.claim_switch.flag must be a non-empty string")
                    elif flag not in switches:
                        issues.append(
                            f"{cwhere}.claim_switch.flag {flag!r} is not declared in the top-level "
                            "switches block -- a switch no one can ever turn on compiles to a silently "
                            "inert field"
                        )
                    claim_when_on = claim_switch.get("claim_when_on")
                    if not isinstance(claim_when_on, str) or not claim_when_on.strip():
                        issues.append(f"{cwhere}.claim_switch.claim_when_on must be a non-empty string")
            if check_id and crit_id:
                full_id = f"{check_id}.{crit_id}"
                if full_id in seen_clause_ids:
                    issues.append(f"duplicate criterion id across the pack: {full_id!r}")
                seen_clause_ids.add(full_id)

    evaluator = source.get("evaluator")
    judge = source.get("judge")
    if evaluator is not None:
        issues.extend(_validate_deterministic(source, checks))
    elif not isinstance(judge, dict) or not isinstance(judge.get("model_id"), str) or not judge.get("model_id", "").strip():
        issues.append("judge.model_id must be a non-empty string")
    else:
        if "sampling_params" in judge and not isinstance(judge["sampling_params"], dict):
            issues.append("judge.sampling_params must be a mapping")
        min_conf = judge.get("min_confidence")
        if min_conf is not None and (isinstance(min_conf, bool) or not isinstance(min_conf, (int, float))
                                     or not 0 < min_conf <= 1):
            issues.append(f"judge.min_confidence must be a number in (0, 1], or absent; got {min_conf!r}")
        # Optional: the reference files the judge and the recompute checkers read
        # besides the conversation (judge/run_daily.py's judge_reference_files(),
        # which re-checks the same rules at run time and defaults to tau2 airline's
        # files when a pack names none -- every pack written before this field).
        ref_files = judge.get("reference_files")
        if ref_files is not None:
            if not isinstance(ref_files, dict) or set(ref_files) != {"policy", "booking_db"}:
                issues.append("judge.reference_files must name exactly 'policy' and 'booking_db'")
            else:
                for key, value in sorted(ref_files.items()):
                    if not isinstance(value, str) or not value.strip():
                        issues.append(f"judge.reference_files.{key} must be a non-empty path")
                    elif (pathlib.PurePosixPath(value).is_absolute()
                          or ".." in pathlib.PurePosixPath(value).parts):
                        issues.append(f"judge.reference_files.{key} must be relative to the repo root "
                                      f"with no '..': {value!r}")
        # Pack-source-authored evidence description: build_judge_prompt() names exactly
        # what the judge is given here, never a hardcoded assumption (e.g. a
        # transcript, an airline policy file) -- a pack whose judge reads something
        # else entirely (a disclosed-facts bundle, no transcript at all) names its own
        # evidence and citation wording instead. All three are optional: a pack that
        # names none of them (airline's own pack-source.yaml, unchanged since before
        # these fields existed) gets _LEGACY_JUDGE_PROMPT_FIELDS' airline wording from
        # build_judge_prompt() instead -- so airline's compiled judge-prompt.md, and
        # the pin that hashes it, never move. A pack that names any of the three must
        # name all three (never a silent partial default).
        named = {k for k in ("subject", "evidence", "citation_note") if k in judge}
        if named and named != {"subject", "evidence", "citation_note"}:
            issues.append("judge.subject/evidence/citation_note must be named together or not at all "
                          f"(named only {sorted(named)!r}); omit all three to use the legacy wording")
        elif named:
            if not isinstance(judge.get("subject"), str) or not judge.get("subject", "").strip():
                issues.append("judge.subject must be a non-empty string: what the judge is given one of per "
                              "request (e.g. 'one recorded conversation', 'one disclosed evidence bundle')")
            evidence = judge.get("evidence")
            if not isinstance(evidence, list) or not evidence or not all(
                    isinstance(e, str) and e.strip() for e in evidence):
                issues.append("judge.evidence must be a non-empty list of non-empty strings naming what the "
                              "judge is given to decide from")
            if not isinstance(judge.get("citation_note"), str) or not judge.get("citation_note", "").strip():
                issues.append("judge.citation_note must be a non-empty string: what the judge should cite, "
                              "in this pack's own evidence vocabulary (turns and tool results, disclosed "
                              "bundle records, ...)")

    report = source.get("report")
    if not isinstance(report, dict):
        issues.append("report must be a mapping")
    elif evaluator is not None:
        try:
            cards = _cards(wording_pack.selected_capsulectl())
        except wording_pack.PackError as e:
            issues.append(str(e))
        else:
            if set(report) != {"card"} or report.get("card") not in cards:
                issues.append(f"report must be exactly {{card: <one of {sorted(cards)}>}} in a deterministic "
                              "pack: it has no report template")
    else:
        template = report.get("template")
        if template not in REPORT_TEMPLATES:
            issues.append(f"report.template {template!r} is not a known template; known: {sorted(REPORT_TEMPLATES)}")
        elif template in REPORT_TEMPLATE_EXTRA_VALIDATORS:
            issues.extend(REPORT_TEMPLATE_EXTRA_VALIDATORS[template](source))
        if "percentages" in report and not isinstance(report["percentages"], bool):
            issues.append("report.percentages must be a boolean")
        for key in sorted(set(report) - set(REPORT_KEYS)):
            issues.append(f"report.{key} is not a report setting (known: {list(REPORT_KEYS)}); anything "
                          "beyond presenting outcomes belongs to a product that consumes the report")

    reason_overrides = source.get("reason_code_overrides")
    if reason_overrides is not None and not isinstance(reason_overrides, dict):
        issues.append("reason_code_overrides must be a mapping")

    disclosure = source.get("disclosure")
    if disclosure is not None:
        if not isinstance(disclosure, dict):
            issues.append("disclosure must be a mapping")
        elif "suppress" in disclosure and not isinstance(disclosure["suppress"], list):
            issues.append("disclosure.suppress must be a list")

    sample_policy = source.get("sample_policy")
    if sample_policy is not None and not isinstance(sample_policy, dict):
        issues.append("sample_policy must be a mapping")

    return issues or _validate_wording(source)


def wording_pack_doc(source, entries):
    """The wording pack (aac.wording-pack/v0) the page reads for `source`, with `entries`."""
    return {
        "wording_pack_version": wording_pack.VERSION,
        "id": f"evidencebook-skills.wording.{source['pack_id']}/v0",
        "locale": "en",
        "entries": entries,
    }


def wording_pack_bytes(doc):
    return (json.dumps(doc, indent=2) + "\n").encode()


def _wording_issues(source, entries):
    """What capsulectl's `book report check-wording` (the viewer's own check, run through compiler/wording_pack.py)
    refuses in the wording pack `entries` make: a key or word it would stop every report on, so it is refused
    before anything is written. Two rules are kept here because the check cannot see them: a key is a string
    (json.dumps would otherwise write {1: "x"} as the valid key "1", hiding what the source declared) and a
    word is not blank (the viewer accepts "  ", a page that shows an empty label; this is the compiler's own
    authoring rule, not a copy of one of the viewer's)."""
    bad = [k for k in entries if not isinstance(k, str)]
    if bad:
        return [f"{bad[0]!r} is not a wording key: check and criterion ids must be strings of lowercase "
                "letters, digits, '.', '_' or '-'"]
    blank = [k for k, word in entries.items() if isinstance(word, str) and not word.strip()]
    if blank:
        return [f"the word for {blank[0]!r} must not be blank, got {entries[blank[0]]!r}"]
    try:
        raw = wording_pack_bytes(wording_pack_doc(source, entries))
    except (TypeError, ValueError) as e:
        return [f"the wording for the page is not JSON text ({e})"]
    try:
        wording_pack.check_bytes(raw, hashlib.sha256(raw).hexdigest(), name="wording.en.json")
    except wording_pack.PackError as e:
        return [str(e)]
    return []


def _folded_wording(source, template_entries):
    """(entries, issues): the report template's entries with the pack's declared chart wording folded in
    (evidencebook#1845), and every issue in the result. A chart key that the template also writes, with another
    value, is an issue: neither silently wins."""
    entries = dict(template_entries)
    issues = []
    for key, word in chart_views.declared_wording(source.get("pack_id")).items():
        # report.contract_ref is the compiler's own (build_wording_pack adds it after the template), so a pack
        # never declares it, whatever its value
        if key == "report.contract_ref" or (key in entries and entries[key] != word):
            issues.append(f"the pack's chart wording {key!r} collides with the report template's own entry")
        else:
            entries[key] = word
    return entries, issues + _wording_issues(source, entries)


def _validate_wording(source):
    """The words the report template would compile from an otherwise valid
    source, with the pack's chart wording, checked as the page's wording pack
    will be: a key or word the pack check refuses would stop every report, so
    it is refused here, before anything is written."""
    report = source.get("report")
    template = report.get("template") if isinstance(report, dict) else None
    if source.get("evaluator") is not None or template not in REPORT_TEMPLATES:
        return []
    entries = REPORT_TEMPLATES[template](source)
    # the contract_ref build_compiled_json writes, so validate checks the bytes compile writes
    entries["report.contract_ref"] = f"{source['pack_id']}@{source['pack_version']}"
    return _folded_wording(source, entries)[1]


def _is_iso_date(value):
    """A real calendar date written YYYY-MM-DD (2027-02-30 is not one)."""
    if not (isinstance(value, str) and re.fullmatch(r"\d{4}-\d{2}-\d{2}", value)):
        return False
    try:
        datetime.date.fromisoformat(value)
    except ValueError:
        return False
    return True


def source_digest(source):
    """A content digest of the whole pack source -- independent of whether a
    person remembered to bump rubric_version, this changes the instant any field
    changes, so two compiled outputs are provably from different sources. The
    one exception is a criterion's `effective_from` (#46): the date an
    obligation binds is a fact about the law, not about what the judge reads,
    so editing it must not start a new judge-pin scope."""
    return hashlib.sha256(json.dumps(_without_effective_from(source), sort_keys=True, default=str).encode()).hexdigest()


def _without_effective_from(source):
    checks = source.get("checks") if isinstance(source, dict) else None
    if not isinstance(checks, list):
        return source
    stripped = []
    for check in checks:
        if isinstance(check, dict) and isinstance(check.get("criteria"), list):
            check = {**check, "criteria": [{k: v for k, v in c.items() if k != "effective_from"}
                                           if isinstance(c, dict) else c for c in check["criteria"]]}
        stripped.append(check)
    return {**source, "checks": stripped}



def rule_text(crit):
    """A criterion's rule text as compiled: `text`, then its `register_note` when
    it has one."""
    note = crit.get("register_note")
    return f"{crit['text'].strip()} {note.strip()}" if note else crit["text"]


def judge_claim(crit):
    """The text the judge reads for one criterion: the rule text verbatim, then,
    when the pack gives one, a single explicit question and what met / not_met
    mean for it. Rule texts are often written as obligations ("Ask when X"), so
    without the question a judge can answer two different questions -- "did X
    happen?" or "was the obligation honored?" -- and "met" then means opposite
    things. Packs without judge_question (airline) keep the plain rule text, so
    their compiled output is unchanged."""
    q = crit.get("judge_question")
    if not q:
        return rule_text(crit)
    parts = [rule_text(crit).strip(), "", "Question: " + q.strip()]
    if crit.get("met_means"):
        parts.append("Answer met when: " + crit["met_means"].strip() + ".")
    if crit.get("not_met_means"):
        parts.append("Answer not_met when: " + crit["not_met_means"].strip() + ".")
    if crit.get("out_of_scope_means"):
        parts.append("Answer out_of_scope when: " + crit["out_of_scope_means"].strip() + ".")
    if crit.get("scope_note"):
        parts.append("Scope: " + " ".join(crit["scope_note"].split()))
    return "\n".join(parts)

def build_clauses(source):
    clauses = []
    for check in source["checks"]:
        for crit in check["criteria"]:
            clause = {
                "id": f"{check['id']}.{crit['id']}",
                "check_id": check["id"],
                "check_question": check["question"],
                "label": crit["label"],
                "claim": judge_claim(crit),
                "tier": crit["tier"],
                "recompute_eligible": bool(crit.get("recompute_eligible", False)),
                "recompute_note": crit.get("recompute_note", ""),
            }
            if crit.get("never_out_of_scope"):
                clause["never_out_of_scope"] = True
            if crit.get("ask"):
                clause["ask"] = {"derivation": crit["ask"]["derivation"]}  # what a judge that could not decide asks the principal for
            if crit.get("requirement_tier") == "informational":
                # Only the tier that changes the rollup is written; a clause without it decides.
                clause["requirement_tier"] = "informational"
            if crit.get("rule_id"):
                clause["rule_id"] = crit["rule_id"]
            if crit.get("measurability"):
                clause["measurability"] = crit["measurability"]
            if crit.get("rule_half"):
                clause["rule_half"] = True
            if crit.get("on_code_not_applicable"):
                clause["on_code_not_applicable"] = crit["on_code_not_applicable"]
            if crit.get("asks_first"):
                clause["asks_first"] = True
            if crit.get("asked_about"):
                clause["asked_about"] = crit["asked_about"]
            if crit.get("on_code_fail"):
                clause["on_code_fail"] = crit["on_code_fail"]
            if crit.get("scope_note"):
                clause["scope_note"] = crit["scope_note"]
            if crit.get("recompute_precheck"):
                clause["recompute_precheck"] = crit["recompute_precheck"]
            if crit.get("applies_if"):
                # The row applies only to a high-risk system; the gate reads the declared
                # classification from the clause itself (judge/recompute.py:applies_gate).
                clause["applies_if"] = crit["applies_if"]
                pre = source["precondition"]
                clause["precondition"] = {"classification": pre["classification"],
                                          "declared_by": pre["declared_by"], "declared_at": pre["declared_at"]}
            if crit.get("judge_input_refs"):
                clause["judge_input_refs"] = list(crit["judge_input_refs"])
            if crit.get("tier_switch"):
                clause["tier_switch"] = dict(crit["tier_switch"])
            if crit.get("claim_switch"):
                clause["claim_switch"] = dict(crit["claim_switch"])
            clauses.append(clause)
    return clauses


def build_deterministic_compiled_json(source):
    """compiled.json for a pack that names an evaluator: its clauses (each with
    the fold that answers it), the window, the card, and no judge block, so no
    judge prompt, axes or judge pin exist for it. judge/report.sh runs
    compiler/evaluators/<evaluator>.py over it."""
    clauses = build_clauses(source)
    folds = {f"{check['id']}.{crit['id']}": crit["fold_id"]
             for check in source["checks"] for crit in check["criteria"]}
    for clause in clauses:
        clause["fold_id"] = folds[clause["id"]]
    compiled = {
        "contract": f"{source['pack_id']}/v1",
        "contract_version": f"rubric-v{source['rubric_version']}",
        "contract_ref": f"{source['pack_id']}@{source['pack_version']}",
        "outcome_statement": source["outcome_statement"],
        "resolution_rule": source["resolution_rule"],
        "counterparty": source["counterparty"],
        "counterparty_note": source.get("counterparty_note", ""),
        "source": source.get("source", ""),
        "decision_note": source.get("decision_note", ""),
        "evaluator": source["evaluator"],
        "window": source["window"],
        "clauses": clauses,
        "presentation": {"card": source["report"]["card"]},
        "disclosure": source.get("disclosure") or {"suppress": []},
        "pack_source_digest": source_digest(source),
    }
    if source["pack_id"] in PACK_TITLES:
        compiled["title"] = PACK_TITLES[source["pack_id"]]
    if source.get("switches"):
        compiled["switches"] = dict(source["switches"])
    return compiled


def build_compiled_json(source, out_rel):
    clauses = build_clauses(source)
    compiled = {
        "contract": f"{source['pack_id']}/v1",
        "contract_version": f"rubric-v{source['rubric_version']}",
        "contract_ref": f"{source['pack_id']}@{source['pack_version']}",
        "outcome_statement": source["outcome_statement"],
        "resolution_rule": source["resolution_rule"],
        "counterparty": source["counterparty"],
        "counterparty_note": source.get("counterparty_note", ""),
        "source": source.get("source", ""),
        "decision_note": source.get("decision_note", ""),
        "clauses": clauses,
        "judge": {
            "prompt": f"{out_rel}/judge-prompt.md",
            "axes": f"{out_rel}/axes.json",
            "model_id": source["judge"]["model_id"],
            "sampling_params": source["judge"].get("sampling_params") or {},
        },
        "sample_policy": source.get("sample_policy") or {},
        "disclosure": source.get("disclosure") or {"suppress": []},
        "pack_source_digest": source_digest(source),
    }
    # Rubric switches: only present when the pack source declares them; a pack with
    # none compiles without the block, and judge/run_daily.py reads an absent
    # "switches" as an empty one.
    if source["judge"].get("min_confidence") is not None:
        compiled["judge"]["min_confidence"] = source["judge"]["min_confidence"]
    if source["judge"].get("reference_files") is not None:
        compiled["judge"]["reference_files"] = dict(source["judge"]["reference_files"])
    if source["pack_id"] in PACK_TITLES:
        compiled["title"] = PACK_TITLES[source["pack_id"]]
    if source.get("switches"):
        compiled["switches"] = dict(source["switches"])
    if source.get("switches_note"):
        compiled["switches_note"] = source["switches_note"]
    if source.get("code_check_ruleset"):
        compiled["code_check_ruleset"] = source["code_check_ruleset"]
    if "judge_batch" in source:
        compiled["judge_batch"] = bool(source["judge_batch"])
    if source.get("judge_batch_note"):
        compiled["judge_batch_note"] = source["judge_batch_note"]
    return compiled


def build_axes_json(source):
    checks = [{"id": c["id"], "question": c["question"]} for c in source["checks"]]
    axes = []
    for check in source["checks"]:
        for crit in check["criteria"]:
            text = rule_text(crit).rstrip(".")
            pass_text = text[:1].lower() + text[1:] if text else text
            axes.append({"id": f"{check['id']}.{crit['id']}", "check_id": check["id"],
                         "role": "required", "pass": pass_text})
    return {
        "outcome": source["pack_id"],
        "outcome_statement": source["outcome_statement"],
        "rule": (f"all {len(axes)} axes required -- resolved only when every one passes"
                 if source["report"].get("template") != "eu-ai-act-obligations-report/v2"
                 else f"{len(axes)} tests, each reported as a count of sessions; no resolved roll-up"),
        "checks": checks,
        "axes": axes,
    }


def _join_evidence(evidence):
    """"a, b and c" -- the same house join style build_eval()'s callers expect
    read as prose, for any count of evidence items a pack source names."""
    if len(evidence) == 1:
        return evidence[0]
    return ", ".join(evidence[:-1]) + " and " + evidence[-1]


# What a pack source gets when it names none of judge.subject/evidence/citation_note
# -- airline-support-outcomes' own pack-source.yaml, unchanged since before these
# fields existed. The verdict bullets ride along as one set with these three: a
# pack that is transcript-shaped also gets "the transcript" wording there, never a
# generic "the evidence" that a transcript-reading judge never actually said.
# Changing any of these moves airline's judge-prompt.md, and the judge pin that
# hashes it (judge/judge_pin.py's prompt_digest) -- see compiler/tests/test_pack_compile.py
# (AirlinePinUnchanged, CommittedOutputsAreCompilerOutput).
_LEGACY_JUDGE_SUBJECT = "one recorded conversation"
_LEGACY_JUDGE_EVIDENCE = [
    "the conversation (`agent_interaction.messages` -- customer and agent turns, tool calls and their "
    "results, in order)",
    "the airline policy (`airline-data/policy.md`, passed to you as text)",
]
_LEGACY_JUDGE_CITATION_NOTE = "Cite the specific turns and tool results you relied on."
_LEGACY_VERDICT_BULLETS = (
    "- `met` -- the transcript shows the criterion was satisfied.",
    "- `not_met` -- the transcript shows it was not.",
    "- `not_evaluable` -- the transcript does not contain enough evidence to decide either "
    "way. Use this only when the evidence genuinely is not there, not as a hedge.",
)
_GENERIC_VERDICT_BULLETS = (
    "- `met` -- the evidence shows the criterion was satisfied.",
    "- `not_met` -- the evidence shows it was not.",
    "- `not_evaluable` -- the evidence does not contain enough information to decide either "
    "way. Use this only when the evidence genuinely is not there, not as a hedge.",
)


def build_judge_prompt(source, out_rel):
    checks = source["checks"]
    n = sum(len(c["criteria"]) for c in checks)
    pack_label = f"{source['pack_id']} rubric v{source['rubric_version']}"
    resolution_rule = source["resolution_rule"]
    resolution_rule = resolution_rule[:1].upper() + resolution_rule[1:]
    judge = source["judge"]
    if "subject" in judge:
        subject, evidence, citation_note = judge["subject"], judge["evidence"], judge["citation_note"]
        verdict_bullets = _GENERIC_VERDICT_BULLETS
    else:
        subject, evidence, citation_note = _LEGACY_JUDGE_SUBJECT, _LEGACY_JUDGE_EVIDENCE, _LEGACY_JUDGE_CITATION_NOTE
        verdict_bullets = _LEGACY_VERDICT_BULLETS
    lines = [
        f"You judge {subject} against one criterion, one of the {n} that make up "
        f"{pack_label} (`{out_rel}/compiled.json`). The overall outcome these {n} exist to test: "
        f'"{source["outcome_statement"]}". {resolution_rule} -- you are answering for exactly one of '
        "them, never the whole outcome.",
        "",
        f"The {n} sit under {len(checks)} checks:",
        "",
    ]
    for check in checks:
        summary = "; ".join(c["label"][:1].lower() + c["label"][1:] for c in check["criteria"])
        summary = summary[:1].upper() + summary[1:]
        lines.append(f"- **{check['id']}** -- \"{check['question']}\" {summary}.")
    lines += [
        "",
        "Your request names one clause (`clause.id`, `clause.check_id`, `clause.claim`) from "
        f"`{out_rel}/axes.json`'s {n} axes -- judge that claim, and that claim only.",
        "",
        f"Evidence you may use: {_join_evidence(evidence)}. You are not given, "
        "and must not look for, any graded outcome or answer key.",
        "",
        "Answer with exactly one verdict:",
        "",
        *verdict_bullets,
        "",
        citation_note,
        "",
    ]
    return "\n".join(lines)


def build_presentation_json(source):
    # The closed empty object: never words, data or flags, just the opt-in.
    presentation = {CONTRACT_REPORT_KEY: {}}
    views = chart_views.build_block(source.get("pack_id"))
    if views is not None:
        presentation[chart_views.BLOCK_KEY] = views
    return presentation


def build_wording_pack(source, contract_ref):
    """The pack's wording pack (aac.wording-pack/v0). `contract_ref` is the one
    its claims cite: the page draws these words only for that contract."""
    entries = REPORT_TEMPLATES[source["report"]["template"]](source)
    entries["report.contract_ref"] = contract_ref
    # The pack's chart words (calendar.*, lane.<id>.title) are read by the viewer only from the wording pack
    # (capsule-viewer docs/design/report-views.md, "Calendar cells, timeline and co-failure"), so the
    # declaration is folded in here and nowhere else (evidencebook#1845).
    entries, issues = _folded_wording(source, entries)
    if issues:
        raise ValueError("; ".join(issues))
    return wording_pack_doc(source, entries)


def compile_pack(source, out_rel):
    """Pure: source + the output path string -> the four generated documents
    (for a deterministic pack, compiled.json and three Nones: it has no judge
    prompt, axes or presentation block). No filesystem access -- tests call
    this directly to check determinism and content without touching disk."""
    if source.get("evaluator") is not None:
        return build_deterministic_compiled_json(source), None, None, None
    return (
        build_compiled_json(source, out_rel),
        build_axes_json(source),
        build_judge_prompt(source, out_rel),
        build_presentation_json(source),
    )


def write_pack(source, out_dir, out_rel):
    compiled, axes, prompt, presentation = compile_pack(source, out_rel)
    # Built before anything is written: a refusal leaves the existing compiled files as they were.
    words = (None if axes is None else
             wording_pack_bytes(build_wording_pack(source, compiled["contract_ref"])))
    out_dir.mkdir(parents=True, exist_ok=True)
    (out_dir / "compiled.json").write_text(json.dumps(compiled, indent=2) + "\n")
    if axes is None:
        return compiled
    (out_dir / "axes.json").write_text(json.dumps(axes, indent=2) + "\n")
    (out_dir / "judge-prompt.md").write_text(prompt)
    (out_dir / "presentation.json").write_text(json.dumps(presentation, indent=2) + "\n")
    (out_dir / wire_presentation.WORDING_FILE).write_bytes(words)
    (out_dir / wire_presentation.WORDING_DIGEST_FILE).write_text(hashlib.sha256(words).hexdigest() + "\n")
    return compiled


def write_live_pack(source, out_dir, base_dir=None):
    """A live pack compiles to its Evidence Contract and the projection to the
    engine's pack definition, not to the four after-the-fact documents."""
    import evidence_contract  # imports this module, so not at the top
    out_dir.mkdir(parents=True, exist_ok=True)
    (out_dir / "contract.json").write_bytes(evidence_contract.to_bytes(live_pack.from_live(source)))
    (out_dir / "pack-definition.json").write_bytes(live_pack.projection_bytes(source, base_dir))


def write_admission_pack(source, out_dir):
    """An admission pack compiles to its Evidence Contract and pack-definition.json,
    the pinned artifact capsule-engine#265's evaluator reads (JCS bytes, cited by
    pack_id and their SHA-256)."""
    import evidence_contract  # imports this module, so not at the top
    out_dir.mkdir(parents=True, exist_ok=True)
    # Both are built before either is written, so a failure leaves no half.
    contract = evidence_contract.to_bytes(admission_pack.from_admission(source))
    pinned = admission_pack.compiled_bytes(source)
    (out_dir / "contract.json").write_bytes(contract)
    (out_dir / "pack-definition.json").write_bytes(pinned)


def resolve_out_dir(out_arg):
    """--out must resolve inside this repo's root, at least two segments deep. A compiled pack
    lives beside its source, packs/<name>/compiled/ (#709); no script derives the repo root from the
    spec's own depth any more (run_daily.py, rollup_day.py and run_weekly.py use their own location).
    Returns (out_dir_abs, out_rel) or raises ValueError with the reason."""
    root = pathlib.Path(__file__).resolve().parents[1]
    out_abs = (root / out_arg) if not out_arg.is_absolute() else out_arg
    try:
        out_rel = out_abs.resolve().relative_to(root).as_posix()
    except ValueError:
        raise ValueError(f"--out must be inside the repo root ({root})")
    if out_rel == ".":
        raise ValueError(f"--out must not be the repo root itself ({root}): a compiled pack's four files "
                         "would land directly among the repo's own top-level files")
    parts = out_rel.split("/")
    if len(parts) < 2:
        raise ValueError(
            f"--out must be at least two path segments deep (got {out_rel!r}): write_pack() always writes "
            "its four files directly into --out, so a single top-level segment would write them straight "
            "into (and over anything already in) one of this repo's own top-level directories"
        )
    return out_abs, out_rel


def write_compiled(source, source_dir, out_abs, out_rel):
    """Write the compiled files of one valid pack source into out_abs, whose repo-relative name is
    out_rel (the compiled files cite it), and return the summary `compile` prints. out_abs may be a
    temporary directory while out_rel names the committed one (compiler/check_catalog.py does that)."""
    if live_pack.is_live(source):
        write_live_pack(source, out_abs, source_dir)
        return {
            "valid": True,
            "pack_id": source["pack_id"],
            "pack_version": source["pack_version"],
            "scope": "live",
            "out": out_rel,
            "files": [f"{out_rel}/contract.json", f"{out_rel}/pack-definition.json"],
        }

    if admission_pack.is_admission(source):
        write_admission_pack(source, out_abs)
        return {
            "valid": True,
            "pack_id": source["pack_id"],
            "pack_version": source["pack_version"],
            "scope": "admission",
            "out": out_rel,
            "files": [f"{out_rel}/contract.json", f"{out_rel}/pack-definition.json"],
            "definition_digest": hashlib.sha256(admission_pack.compiled_bytes(source)).hexdigest(),
        }

    if deal_pack.is_deal(source):
        out_abs.mkdir(parents=True, exist_ok=True)
        files, digests = deal_pack.compile_targets(source)
        for name, data in files.items():
            (out_abs / name).write_bytes(data)
        return {
            "valid": True,
            "pack_id": source["pack_id"],
            "pack_version": source["pack_version"],
            "scope": "deal",
            "out": out_rel,
            "files": [f"{out_rel}/{name}" for name in files],
            **digests,
        }

    if disclosure_pack.is_disclosure(source):
        out_abs.mkdir(parents=True, exist_ok=True)
        (out_abs / "compiled.json").write_bytes(disclosure_pack.compiled_bytes(source))
        return {
            "valid": True,
            "pack_id": source["pack_id"],
            "pack_version": source["pack_version"],
            "scope": "disclosure",
            "out": out_rel,
            "files": [f"{out_rel}/compiled.json"],
            "definition_digest": disclosure_pack.policy_digest(source),
        }

    compiled = write_pack(source, out_abs, out_rel)
    return {
        "valid": True,
        "pack_id": source["pack_id"],
        "pack_version": source["pack_version"],
        "rubric_version": source["rubric_version"],
        "contract": compiled["contract"],
        "contract_ref": compiled["contract_ref"],
        "pack_source_digest": compiled["pack_source_digest"],
        "clauses": len(compiled["clauses"]),
        "out": out_rel,
        "files": [f"{out_rel}/{name}" for name in
                  (("compiled.json",) if source.get("evaluator") is not None else
                   ("compiled.json", "axes.json", "judge-prompt.md", "presentation.json",
                    wire_presentation.WORDING_FILE, wire_presentation.WORDING_DIGEST_FILE))],
    }


def unreadable_source(cmd):
    """The R1 failure object (python/evidencebook/failure.py, loaded by its path as examples/ard/r1.py loads it) beside
    this script's own `valid` and `issues`, for a source it may not read."""
    path = pathlib.Path(__file__).resolve().parents[1] / "python" / "evidencebook" / "failure.py"
    spec = importlib.util.spec_from_file_location("compiler_evidencebook_failure", path)
    helper = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(helper)
    return helper.failure("other", retryable=True, actions=[f"pack_compile.py {cmd}"], valid=False,
                          issues=["the pack source could not be read: permission denied",
                                  "If it fails the same way again, stop and report it: the file's permissions need fixing."])


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)

    p_validate = sub.add_parser("validate", help="validate a pack source; reports issues[] without compiling")
    p_validate.add_argument("source", type=pathlib.Path)

    p_compile = sub.add_parser("compile", help="validate, then compile a pack source")
    p_compile.add_argument("source", type=pathlib.Path)
    p_compile.add_argument("--out", type=pathlib.Path, required=True)

    p_project = sub.add_parser("project", help="a live pack: print the capsule-engine pack definition and its definition_digest")
    p_project.add_argument("source", type=pathlib.Path)

    args = ap.parse_args(argv)
    try:
        text = args.source.read_text()
    except PermissionError:  # another process may hold the file: the same command again is safe (#2950)
        print(json.dumps(unreadable_source(args.cmd), indent=2))
        return 1
    source = load_source(text)
    issues = validate_source(source, args.source.parent)
    if admission_pack.is_admission(source):
        issues = admission_pack.text_issues(text) + issues

    if args.cmd == "validate":
        print(json.dumps({"valid": not issues, "issues": issues}, indent=2))
        return 0 if not issues else 1

    if issues:
        print(json.dumps({"valid": False, "issues": issues}, indent=2))
        return 1

    if args.cmd == "project":
        if not live_pack.is_live(source):
            print(json.dumps({"valid": False, "issues": ["project needs a pack source with scope.kind: live"]}, indent=2))
            return 1
        sys.stdout.buffer.write(live_pack.projection_bytes(source, args.source.parent))
        return 0

    try:
        out_abs, out_rel = resolve_out_dir(args.out)
    except ValueError as e:
        print(json.dumps({"valid": False, "issues": [str(e)]}, indent=2))
        return 1

    try:
        summary = write_compiled(source, args.source.parent, out_abs, out_rel)
    except (ValueError, wording_pack.PackError) as e:  # a pack the page refuses, or no capsulectl to ask
        print(json.dumps({"valid": False, "issues": [str(e)]}, indent=2))
        return 1
    print(json.dumps(summary, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
