"""The two-case fixtures `terms test` runs: for every row of a pack, one case where
the row is met and one where it is not met (Terms Pack Studio PRD v5 section 15
item 1).

A deal pack needs no file: its evaluator (compiler/evaluators/transaction.py) builds
the two cases of each check itself, the one kind `terms test` can run. Any other kind has `fixtures/two-case.json`
next to its pack-source.yaml:

    {"pack": <pack_id>,
     "cases": [{"row": <row id>, "case": "met" | "not_met", "input": {...}}, ...]}

`input` is what that kind's evaluator reads for the row (an admission pack's
evaluator input, an evaluator pack's `records` and `date`, a report or conduct
pack's disclosed facts). The test checks the
file against the pack: every row has exactly one case of each name, and no case
names a row the pack does not have. It evaluates a case through compiler/studio/case_eval.py: an admission pack's by a
capsule-engine binary, a live pack's by the Python capsule-engine CLI
(`packs evaluate`, capsule-engine#286), an evaluator pack's by that evaluator over the
records the case's `input` carries. A judged row's cases are decided by its pinned judge only
with `--judge live` and a key (each case is one paid call); otherwise they are reported
`evaluated: false`, and a case that cannot run is never reported passed.
The two cases of a row must differ, or the pair says nothing.
"""
import pathlib as _pl, sys as _sys
_sibling_dirs = ('..',)  # code folders this module imports from; one flat import namespace
for _rel in _sibling_dirs:
    _p = str((_pl.Path(__file__).resolve().parent / _rel).resolve())
    if _p not in _sys.path:
        _sys.path.append(_p)

import json
import pathlib

import pack_schema

CASES = ("met", "not_met")
FILE = pathlib.Path("fixtures") / "two-case.json"

FILE_SCHEMA = {
    "type": "object",
    "properties": {
        "pack": {"type": "string", "minLength": 1},
        "cases": {"type": "array", "minItems": 1, "items": {
            "type": "object",
            "properties": {"row": {"type": "string", "minLength": 1}, "case": {"enum": list(CASES)},
                           "input": {"type": "object", "minProperties": 1}},
            "required": ["row", "case", "input"], "additionalProperties": False}},
    },
    "required": ["pack", "cases"], "additionalProperties": False,
}


def row_ids(source):
    """The ids a pack's cases may name, by kind. A report or conduct row is
    `<check id>.<criterion id>`, the id its clause has in the compiled pack."""
    kind = pack_schema.kind_of(source)
    if kind in ("deal", "admission"):
        return [r["id"] for r in source["rows"]]
    if kind == "live":
        return [o["id"] for o in (source.get("obligations") or []) + (source.get("outcomes") or [])]
    return [f"{c['id']}.{cr['id']}" for c in source["checks"] for cr in c["criteria"]]


def pack_id_of(source):
    return source["pack_id"]


def read_cases(src, source):
    """(cases, issues): the cases of the pack's fixture file, and what is wrong with it."""
    path = pathlib.Path(src).parent / FILE
    try:
        doc = json.loads(path.read_text())
    except OSError:
        return [], [f"{path} is missing: every row needs a met and a not_met case"]
    except ValueError as e:
        return [], [f"{path} is not JSON: {e}"]
    import jsonschema  # not at import: the other terms verbs need no schema library
    issues = [f"{path}: {'.'.join(str(p) for p in e.absolute_path) or 'file'}: {e.message}"
              for e in jsonschema.Draft202012Validator(FILE_SCHEMA).iter_errors(doc)]
    if issues:
        return [], issues
    if doc["pack"] != pack_id_of(source):
        issues.append(f"{path}: pack {doc['pack']!r} is not this pack, {pack_id_of(source)!r}")
    rows = row_ids(source)
    seen = {}
    for c in doc["cases"]:
        if c["row"] not in rows:
            issues.append(f"{path}: case for {c['row']!r}, which is not a row of this pack")
        elif (c["row"], c["case"]) in seen:
            issues.append(f"{path}: row {c['row']!r} has two {c['case']} cases")
        seen[(c["row"], c["case"])] = c
    for r in rows:
        if (r, "met") in seen and (r, "not_met") in seen and seen[(r, "met")]["input"] == seen[(r, "not_met")]["input"]:
            issues.append(f"{path}: row {r!r} has the same input in its met and not_met cases")
        for name in CASES:
            if (r, name) not in seen:
                issues.append(f"{path}: row {r!r} has no {name} case")
    return ([] if issues else doc["cases"]), issues


# --- labelled sales of a deal pack's judged rows (evidencebook#1724) --------------------------------------------
# A judged row cannot build its own cases the way a recomputed check does, so its fixtures are the seller's
# labelled sales (PRD section 6, "four labelled rows per judged term"), in the labels.json beside the pack that
# readiness already counts: {row id: [{"deal_id": ..., "met": true|false, "input": {the sale fields}}]}. `input` is
# what makes a label a fixture: the fields the judge may read. labels.json is a local workspace file that
# `terms publish` never ships.

LABELS_FILE = "labels.json"
LABELS_NEEDED = 4


def read_labeled(src, source):
    """(cases, issues): each judged row's labelled sales as cases {row, id, expect, input}, and what is wrong with
    them: fewer than LABELS_NEEDED distinct sales for a row, a label with no `input`, a row that is not a judged
    row of the pack. Repeated verdicts are fine: the cases are told apart by sale, not by verdict."""
    proves = {r["id"]: r["proves"] for r in source["rows"] if r["tier"] == "judged"}
    judged = list(proves)
    if not judged:
        return [], []
    path = pathlib.Path(src).parent / LABELS_FILE
    try:
        doc = json.loads(path.read_text())
    except OSError:
        return [], [f"{path} is missing: every judged row needs {LABELS_NEEDED} labelled sales"]
    except ValueError as e:
        return [], [f"{path} is not JSON: {e}"]
    if not isinstance(doc, dict):
        return [], [f"{path} is not a map of row id to labelled sales"]
    issues, cases = [], []
    for row in doc:
        if row not in judged:
            issues.append(f"{path}: {row!r} is not a judged row of this pack")
    for row in judged:
        got, problems = row_labels(row, proves[row], doc.get(row))
        cases += got
        issues += [f"{path}: {p}" for p in problems]
    return ([] if issues else cases), issues


def row_labels(row, proves, entries):
    """(cases, problems) of one judged row's labelled sales. The one rule `terms test` and the readiness table
    share: a row is runnable only with no problem, that is LABELS_NEEDED distinct sales, each a
    {deal_id, met, input} whose input holds a field the row reads."""
    seen, cases, problems = set(), [], []
    for i, e in enumerate(entries if isinstance(entries, list) else []):
        where = f"row {row!r}, label {i}"
        if not isinstance(e, dict) or not isinstance(e.get("deal_id"), str) or not isinstance(e.get("met"), bool):
            problems.append(f"{where} must be {{deal_id, met: true|false, input}}")
        elif not isinstance(e.get("input"), dict) or not set(e["input"]) & set(proves):
            problems.append(f"{where} ({e['deal_id']!r}) has no input holding a field the row reads ({', '.join(proves)})")
        elif e["deal_id"] in seen:
            problems.append(f"{where} labels sale {e['deal_id']!r} twice")
        else:
            seen.add(e["deal_id"])
            cases.append({"row": row, "id": e["deal_id"], "expect": "met" if e["met"] else "not_met", "input": e["input"]})
    if len(seen) < LABELS_NEEDED:
        problems.append(f"row {row!r} has {len(seen)} labelled sales, {LABELS_NEEDED} are needed")
    return cases, problems
