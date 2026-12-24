#!/usr/bin/env python3
"""A `scope.kind: disclosure` pack source: validation and what it compiles to.

A disclosure pack says what a holder answers, to whom, and how often
(evidencebook-skills#949). It compiles to one document: the `policy` member of a
signed `disclosure-policy/0` file under evidencebook's disclosure pack profile v0
(evidencebook docs/disclosure-pack-profile-v0.md, `disclosure-pack/0`). The
profile, its schema, vectors and `policy_mismatch` check are evidencebook's; this
file only turns a source into the member. The source:

    scope: {kind: disclosure}
    pack_id, pack_version, title, statement
    tiers:
      stranger, identified, counterparty
        answers   what the tier is answered, by wire name (a registered token)
        budget    {asks, per}: at most `asks` requests in any `per`; asks null is
                  no limit
    max_request_bytes
    private_extra   optional: further private classes, added to the baseline's
                    seven (profile section 2). It can only add.

The compiler adds what the profile fixes: the profile name, the baseline's seven
private classes, an empty `under_contract` tier, no judged rows, and
`placeholder: true` on every budget. It emits no free-form `settings`, so every
key is a fixed ASCII name and every number a small integer, which is what the
demo's signer canonicalizes correctly. Its `definition_digest` is the profile's
policy digest: SHA-256 over the member's JCS bytes.
"""
import hashlib
import json
import re

import rfc8785

SCOPE_KIND = "disclosure"
PROFILE = "disclosure-pack/0"
BASELINE = "disclosure-baseline@1"
PRIVATE = ("payload_content", "amounts", "counterparty_identities", "free_text", "reasoning", "other_customers",
           "exact_timestamps")
# The profile's ceiling of each tier (section 3), registered tokens only: a
# definition digest is refused because this compiler holds no definition document.
_STRANGER = ("checkpoints", "checkpoint_range", "history_card/1", "history_card/2")
_IDENTIFIED = _STRANGER + ("standard_history/5", "standard_history/6")
CEILING = {
    "stranger": _STRANGER,
    "identified": _IDENTIFIED,
    "counterparty": _IDENTIFIED + ("record", "exchange", "correlation", "deal_half", "adjudication"),
}
TOP_KEYS = {"scope", "pack_id", "pack_version", "title", "statement", "tiers", "max_request_bytes", "private_extra"}
TIER_KEYS = {"answers", "budget"}
BUDGET_KEYS = {"asks", "per"}
MAX_INT = 2 ** 53 - 1
_ID = re.compile(r"\A[a-z][a-z0-9_-]*\Z")
_VERSION = re.compile(r"\A[0-9]+\.[0-9]+\.[0-9]+\Z")
_CLASS = re.compile(r"\A[a-z][a-z0-9_]*\Z")  # as schemas/disclosure-pack.schema.json names a class
_DURATION = re.compile(r"\AP(?=[0-9]|T[0-9])(?:[0-9]+D)?(?:T(?=[0-9])(?:[0-9]+H)?(?:[0-9]+M)?(?:[0-9]+S)?)?\Z")


def is_disclosure(source):
    scope = source.get("scope") if isinstance(source, dict) else None
    return isinstance(scope, dict) and scope.get("kind") == SCOPE_KIND


def _nonempty(v):
    return isinstance(v, str) and bool(v.strip())


def _positive(v):
    return type(v) is int and 0 < v <= MAX_INT


def _tier_issues(name, tier):
    where = f"tiers.{name}"
    if not isinstance(tier, dict):
        return [f"{where} must be a mapping"]
    issues = [f"{where}.{k} is not a tier member (only {sorted(TIER_KEYS)})" for k in sorted(set(tier) - TIER_KEYS, key=str)]
    answers = tier.get("answers")
    if not isinstance(answers, list) or not all(isinstance(a, str) for a in answers):
        issues.append(f"{where}.answers must be a list of names")
    else:
        issues += [f"{where}.answers: {a!r} is above this tier's ceiling" for a in answers if a not in CEILING[name]]
        if len(set(answers)) != len(answers):
            issues.append(f"{where}.answers lists a name twice")
    budget = tier.get("budget")
    if not isinstance(budget, dict) or set(budget) != BUDGET_KEYS:
        return issues + [f"{where}.budget must have exactly asks and per"]
    asks, per = budget["asks"], budget["per"]
    if asks is not None and not _positive(asks):
        issues.append(f"{where}.budget.asks must be a whole number above 0, or null for no limit")
    if not isinstance(per, str) or not _DURATION.match(per) or not re.search(r"[1-9]", per):
        issues.append(f"{where}.budget.per must be a nonzero ISO 8601 duration in days, hours, minutes or seconds")
    return issues


def validate_disclosure(source):
    """Every issue found, as pack_compile.validate_source returns them."""
    issues = [f"{k} is not a disclosure pack member" for k in sorted(set(source) - TOP_KEYS, key=str)]
    for key in ("pack_id", "pack_version", "title", "statement"):
        if not _nonempty(source.get(key)):
            issues.append(f"{key} must be a non-empty string")
    if _nonempty(source.get("pack_id")) and not _ID.match(source["pack_id"]):
        issues.append("pack_id must be lowercase letters, digits, - and _")
    if _nonempty(source.get("pack_version")) and not _VERSION.match(source["pack_version"]):
        issues.append("pack_version must look like 0.1.0")
    if not _positive(source.get("max_request_bytes")):
        issues.append("max_request_bytes must be a whole number above 0")
    extra = source.get("private_extra", [])
    if not isinstance(extra, list) or not all(isinstance(e, str) and _CLASS.match(e) for e in extra):
        issues.append("private_extra must be a list of class names: lowercase letters, digits and _")
    elif len(set(extra)) != len(extra) or set(extra) & set(PRIVATE):
        issues.append("private_extra names each further class once, and none of the baseline's")
    tiers = source.get("tiers")
    if not isinstance(tiers, dict) or set(tiers) != set(CEILING):
        return issues + [f"tiers must have exactly {list(CEILING)} (under_contract stays empty until contracts name it)"]
    for name in CEILING:
        issues += _tier_issues(name, tiers[name])
    return issues


def member(source):
    """The `disclosure-pack/0` policy member of a validated source."""
    tiers = {}
    for name in CEILING:
        budget = dict(source["tiers"][name]["budget"], placeholder=True)
        if name == "stranger" and budget["asks"] is not None:
            budget["shared"] = True  # strangers have no identity: a finite budget is one bucket (profile section 4)
        tiers[name] = {"answers": list(source["tiers"][name]["answers"]), "budget": budget}
    tiers["under_contract"] = {"answers": []}
    return {"profile": PROFILE, "baseline": BASELINE, "private": list(PRIVATE) + list(source.get("private_extra", [])), "tiers": tiers, "judged": [],
            "max_request_bytes": source["max_request_bytes"]}


def compiled_bytes(source):
    """compiled/compiled.json of a validated source, byte for byte."""
    return (json.dumps(member(source), indent=2) + "\n").encode()


def policy_digest(source):
    return hashlib.sha256(rfc8785.dumps(member(source))).hexdigest()
