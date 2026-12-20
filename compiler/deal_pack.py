#!/usr/bin/env python3
"""A `scope.kind: deal` pack source: validation and what it compiles to.

A deal terms pack is a seller's terms for a sale, one row each, all recomputed
from the sale's own records by the evaluator it names (Terms Pack Studio first
demo, evidencebook-skills#117; first-demo scope section 3). The source:

    scope: {kind: deal}
    pack_id, pack_version, title, statement
    evaluator: transaction          compiler/evaluators/<evaluator>.py
    rows:
      - id            the row's name in reports
        statement     the term in the seller's words
        tier          recomputed (decided by `check`, no model) or judged (decided by the
                      pack's pinned judge, which reads only the sale fields `proves` names)
        check         a recomputed row's check of the evaluator, with its number inside the
                      row where it takes one: delivered_within_days(2); a judged row has none
        proves        the sale fields the row reads
        ask           a judged row only: {derivation: <name>}, the Evidence Request a sale the
                      judge could not decide asks for (the counterparty answers it)

    judge           {model_id, min_confidence?}: required when a row is judged, and only then
    sample_policy   {sales, seed}: how many sales a rehearsal sends the judge (default: see terms.py)

No other member is accepted, so there is no pack-level knob a number could hide
in. Compiled, the pack is `compiled.json`; its `definition_digest` is the
SHA-256 over the JCS bytes of {pack_id, pack_version, rows}, so changing any
row's words or check changes the digest and a title does not. Each row also
has a `row_digest` (JCS of the row), which `terms compare` uses to say which
rows changed between two runs.
"""
import pathlib as _pl, sys as _sys
_sibling_dirs = ('evaluators',)  # code folders this module imports from; one flat import namespace
for _rel in _sibling_dirs:
    _p = str((_pl.Path(__file__).resolve().parent / _rel).resolve())
    if _p not in _sys.path:
        _sys.path.append(_p)

import hashlib
import json
import pathlib
import re
import sys

import rfc8785

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent / "evaluators"))
import transaction  # noqa: E402

SCOPE_KIND = "deal"
EVALUATORS = {"transaction": transaction}
TOP_KEYS = {"scope", "pack_id", "pack_version", "title", "statement", "evaluator", "rows", "judge", "sample_policy"}
ROW_KEYS = {"id", "statement", "tier", "check", "proves", "ask"}
TIERS = ("recomputed", "judged")
JUDGE_KEYS = {"model_id", "min_confidence"}
SAMPLE_KEYS = {"sales", "seed"}
FIELDS = ("offered_price", "accepted_price", "paid_at", "delivered_at")
_ID = re.compile(r"\A[a-z][a-z0-9_]*\Z")
_VERSION = re.compile(r"\A\d+\.\d+\.\d+\Z")


def is_deal(source):
    scope = source.get("scope") if isinstance(source, dict) else None
    return isinstance(scope, dict) and scope.get("kind") == SCOPE_KIND


def _nonempty(v):
    return isinstance(v, str) and bool(v.strip())


def validate_deal(source):
    """Every issue found, as pack_compile.validate_source returns them."""
    issues = [f"{k} is not a deal pack member" for k in sorted(set(source) - TOP_KEYS, key=str)]
    for key in ("pack_id", "pack_version", "title", "statement", "evaluator"):
        if not _nonempty(source.get(key)):
            issues.append(f"{key} must be a non-empty string")
    if _nonempty(source.get("pack_id")) and not _ID.match(source["pack_id"].replace("-", "_")):
        issues.append("pack_id must be lowercase letters, digits, - and _")
    if _nonempty(source.get("pack_version")) and not _VERSION.match(source["pack_version"]):
        issues.append("pack_version must look like 0.1.0")
    if _nonempty(source.get("evaluator")) and source["evaluator"] not in EVALUATORS:
        issues.append(f"evaluator must be one of {sorted(EVALUATORS)}, got {source['evaluator']!r}")
    rows = source.get("rows")
    if not isinstance(rows, list) or not rows:
        return issues + ["rows must be a non-empty list"]
    seen = set()
    for i, row in enumerate(rows):
        where = f"rows[{i}]"
        if not isinstance(row, dict):
            issues.append(f"{where} must be a mapping")
            continue
        if _nonempty(row.get("id")):
            where += f" ({row['id']!r})"
        issues += [f"{where}.{k} is not a row member (only {sorted(ROW_KEYS)})" for k in sorted(set(row) - ROW_KEYS, key=str)]
        if not _nonempty(row.get("id")) or not _ID.match(row["id"]):
            issues.append(f"{where}.id must be lowercase letters, digits and _")
        elif row["id"] in seen:
            issues.append(f"{where}.id is used twice")
        else:
            seen.add(row["id"])
        if not _nonempty(row.get("statement")):
            issues.append(f"{where}.statement must be the term in words")
        tier = row.get("tier")
        if tier not in TIERS:
            issues.append(f"{where}.tier must be one of {list(TIERS)}")
        if tier == "judged":
            issues += _judged_row_issues(where, row)
            continue
        if row.get("ask") is not None:
            issues.append(f"{where}.ask is for a judged row; a recomputed row is decided from the records")
        if not _nonempty(row.get("check")):
            issues.append(f"{where} has no check: every row needs one of {sorted(transaction.CHECKS)}")
        else:
            try:
                transaction.row_check(row)
            except ValueError as e:
                issues.append(str(e))
        proves = row.get("proves")
        if not isinstance(proves, list) or not proves or any(p not in FIELDS for p in proves):
            issues.append(f"{where}.proves must list fields from {list(FIELDS)}")
        elif _nonempty(row.get("check")):
            parsed = transaction.parse_check(row["check"])
            reads = transaction.READS.get(parsed[0]) if parsed else None
            if parsed and parsed[1] is not None and not re.search(rf"(?<!\d){parsed[1]}(?!\d)", str(row.get("statement"))):
                issues.append(f"{where}.statement must say {parsed[1]}, the number in its check {row['check']!r}")
            if reads and sorted(proves) != sorted(reads):
                issues.append(f"{where}.proves must be {list(reads)}, the fields {parsed[0]} reads")
    issues += _judge_issues(source, any(isinstance(r, dict) and r.get("tier") == "judged" for r in rows))
    if not issues:
        issues += _frame_issues(source)
    return issues


def _frame_issues(source):
    """A row statement is a wording-pack string of the pack's history frame, and a pack string is never one the
    counting table carries (HF 5.3): a statement equal to such a word (`met`, a row id, ...) is refused here, so
    the compile target can always be built."""
    table = _counting_table(source, "")
    carried = {w for w in _strings({k: v for k, v in table.items() if k not in ("document", "frame", "instance")})}
    return [f"rows[{i}].statement is {r['statement']!r}, a word the history frame's counting table carries; say it in other words"
            for i, r in enumerate(source["rows"]) if r["statement"] in carried]


def _strings(value):
    if isinstance(value, str):
        return {value}
    if isinstance(value, dict):
        return set(value) | {w for v in value.values() for w in _strings(v)}
    if isinstance(value, list):
        return {w for v in value for w in _strings(v)}
    return set()


def _judged_row_issues(where, row):
    """A judged row says what it needs and what to ask for, never how it is checked: the pinned judge reads
    the sale fields `proves` names and nothing else."""
    issues = []
    if "check" in row:
        issues.append(f"{where}.check is for a recomputed row; a judged row is decided by the pack's judge")
    proves = row.get("proves")
    if not isinstance(proves, list) or not proves or any(not isinstance(p, str) or not _ID.match(p) for p in proves):
        issues.append(f"{where}.proves must list the sale fields the judge reads (lowercase letters, digits and _)")
    ask = row.get("ask")
    if ask is not None and (not isinstance(ask, dict) or set(ask) != {"derivation"} or not _nonempty(ask.get("derivation"))):
        issues.append(f"{where}.ask must be exactly {{derivation: <name>}}")
    return issues


def _judge_issues(source, any_judged):
    issues = []
    judge, policy = source.get("judge"), source.get("sample_policy")
    if not any_judged:
        issues += [f"{k} is for a pack with a judged row" for k in ("judge", "sample_policy") if k in source]
        return issues
    if not isinstance(judge, dict) or not _nonempty(judge.get("model_id")) or set(judge) - JUDGE_KEYS:
        issues.append(f"judge must be {{model_id, min_confidence?}} when a row is judged")
    elif "min_confidence" in judge and not (isinstance(judge["min_confidence"], (int, float)) and not isinstance(judge["min_confidence"], bool)
                                           and 0 < judge["min_confidence"] <= 1):
        issues.append("judge.min_confidence must be a number above 0 and at most 1")
    if policy is not None:
        if not isinstance(policy, dict) or set(policy) != SAMPLE_KEYS or not _nonempty(policy.get("seed")) \
                or not isinstance(policy.get("sales"), int) or isinstance(policy.get("sales"), bool) or policy["sales"] < 1:
            issues.append("sample_policy must be {sales: a whole number of at least 1, seed: text}")
    return issues


def row_digest(row):
    return hashlib.sha256(rfc8785.dumps({k: row[k] for k in sorted(ROW_KEYS) if k in row})).hexdigest()


def definition_digest(source):
    body = {"pack_id": source["pack_id"], "pack_version": source["pack_version"], "rows": source["rows"]}
    for key in ("judge", "sample_policy"):
        if source.get(key):
            body[key] = source[key]  # the model that judges and the sample it is shown are part of what the pack says
    return hashlib.sha256(rfc8785.dumps(body)).hexdigest()


def compiled(source):
    return {
        "contract": f"{source['pack_id']}/v1",
        "contract_ref": f"{source['pack_id']}@{source['pack_version']}",
        "scope": SCOPE_KIND,
        "title": source["title"],
        "statement": source["statement"],
        "evaluator": source["evaluator"],
        "rows": [dict(row, row_digest=row_digest(row)) for row in source["rows"]],
        "definition_digest": definition_digest(source),
        **{k: source[k] for k in ("judge", "sample_policy") if source.get(k)},
    }


def from_deal(source):
    """The Evidence Contract v0 requirements of a validated deal pack: one per
    row, its statement and how it is recomputed, in words."""
    requirements = []
    for r in source["rows"]:
        if r["tier"] == "judged":
            requirements.append({
                "id": r["id"], "profile": "outcome", "statement": r["statement"], "tier": "must_have",
                "evidence_rule": f"Judged by {source['judge']['model_id']} from the sale's own records ({', '.join(r['proves'])}).",
                "forward_verdict": "UNAVAILABLE-MODEL-REQUIRED", "backward_verdict": "MODEL-ASSISTED"})
            continue
        name, arg = transaction.parse_check(r["check"])
        reads = ", ".join(r["proves"])
        rule = f"Recomputed with no model from the sale's own records ({reads}) by {name}" + \
               (f" with {arg} day(s)" if arg is not None else "") + "."
        requirements.append({
            "id": r["id"], "profile": "outcome", "statement": r["statement"], "tier": "must_have",
            "evidence_rule": rule, "forward_verdict": "DETERMINISTIC", "backward_verdict": "DETERMINISTIC",
        })
    return {"id": source["pack_id"], "version": source["pack_version"], "requirements": requirements}


RECEIPT_OBLIGATIONS = "receipt-obligations/v0"
HISTORY_FRAME = "history-frame-instance/v0"
# What a card cell counts a row as, in the words the wording layer maps (the three the page shows for a row).
CELL_OUTCOMES = ("met", "missed", "could_not_decide")


def receipt_obligations(source):
    """What a receipt must show for this pack: the contract's own requirements (from_deal), one per row, no second
    list, under the pack's definition digest. A receipt built from it cites that digest."""
    contract = from_deal(source)
    return {"kind": RECEIPT_OBLIGATIONS, "pack_id": source["pack_id"], "pack_version": source["pack_version"],
            "definition_digest": definition_digest(source), "obligations": contract["requirements"]}


def history_frame(source):
    """The History frame documents of this pack (spec/history-frame-v0.md §5): a counting table with one cell per
    row, each counting a sale as met, missed or could not decide, and the wording pack that words them, both with
    §5.1's header and the digests §5.4 pins them by, under the pack's definition digest. `deal` stays the kind: the
    frame is a compile target of it. The instance identifier is this pack's own (it is not one of the instances
    §6.1 lists; listing it there is a revision of the spec, not done here)."""
    digest = definition_digest(source)
    instance = f"deal-terms/{source['pack_id']}@{digest[:12]}"
    header = {"frame": "history-frame/0", "instance": instance}
    table = _counting_table(source, instance)
    # a pack string is never one the table carries (§5.3): the outcome labels differ from the table's values
    pack = {"document": "wording_pack", **header, "language": "en",
            "strings": {"outcome_met": "Came through", "outcome_missed": "Did not come through",
                        "outcome_could_not_decide": "Could not decide",
                        **{f"row_{r['id']}": r["statement"] for r in source["rows"]}}}
    return {"kind": HISTORY_FRAME, "instance": instance, "pack_id": source["pack_id"],
            "pack_version": source["pack_version"], "definition_digest": digest,
            "counting_table": table, "wording_pack": pack,
            "digests": {"counting_table": _jcs_digest(table), "wording_pack": _jcs_digest(pack)}}


def _counting_table(source, instance):
    return {"document": "counting_table", "frame": "history-frame/0", "instance": instance, "may_be_not_checked": [],
            "cells": [{"row": r["id"], "counts": list(CELL_OUTCOMES)} for r in source["rows"]]}


def _jcs_digest(doc):
    return hashlib.sha256(rfc8785.dumps(doc)).hexdigest()


def compile_targets(source):
    """{file name: bytes} of every compile target of a deal pack, and the digests that bind them: compiled.json,
    contract.json (the Evidence Contract, which allows no extra root member, so it is bound by its own
    contract_digest recorded in the compile result next to definition_digest), receipt-obligations.json and
    history-frame.json."""
    import evidence_contract
    contract = from_deal(source)
    compiled_doc = compiled(source)
    files = {
        "compiled.json": (json.dumps(compiled_doc, indent=2) + "\n").encode(),
        "contract.json": evidence_contract.to_bytes(contract),
        "receipt-obligations.json": (json.dumps(receipt_obligations(source), indent=2) + "\n").encode(),
        "history-frame.json": (json.dumps(history_frame(source), indent=2) + "\n").encode(),
    }
    return files, {"definition_digest": compiled_doc["definition_digest"],
                   "contract_digest": evidence_contract.contract_digest(contract)}
