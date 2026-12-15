#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""AAC's Evidence Result vectors against the company's Result producers (evidencebook#1295).

    python3 scripts/check_aac_result_vectors.py AAC_DIR

AAC_DIR is a checkout of agent-action-capsule (its default branch head in CI). Two checks per
producer, both against AAC's own schema at that head (`schemas/evidence-result-v0.json`):

1. Every Result the producer commits as its own output validates under AAC's schema (PRODUCED).
2. The producer's own Result validator agrees with AAC's schema on every
   `vectors/evidence-result/*.json` Result document (not the `*.records.json` sidecars): a
   document AAC's schema accepts, the validator accepts, and one AAC's schema rejects, it
   rejects. A `neg-` vector that AAC's schema accepts is rejected by AAC's checker (records
   walk, dates), which a producer's schema need not repeat, so it is not compared.

Producers checked here, each with the validator it carries:

  engine  capsule_engine.report.result's vendored schema
  judge   vectors/skills/evidence-result-v0.json, the schema judge/result_v0.py builds against

A disagreement that exists today is listed in KNOWN_DRIFT with the issue that removes it; the
run fails on any disagreement not listed and on a listed one that no longer disagrees, so the
list only shrinks. A vector set that is empty, a producer that cannot be loaded or a listed
output that is missing also fails; nothing is skipped. The Go producers (report, deal) are
checked by their own tests, run by the same CI job.
"""
import json
import pathlib
import sys

import jsonschema

ROOT = pathlib.Path(__file__).resolve().parent.parent

# Results each producer commits as its own output (built by its tests, then compared with these).
PRODUCED = {
    "engine": [
        "engine/python/tests/fixtures/evidence-result/coverage-report-result.json",
        "engine/python/tests/fixtures/evidence-result/example-claims-result.json",
        "engine/python/tests/fixtures/evidence-result/unknown-claim-result.json",
        "engine/python/tests/fixtures/evidence-result/unknown-count-aggregate-result.json",
        # One JSON object per line, each {"name": ..., "doc": a Result}.
        "vectors/engine/referee/v0/judge-results.json",
    ],
    "judge": [
        "vectors/skills/subject-history/result-v0-operator.json",
        "vectors/skills/subject-history/result-v0-shared.json",
        "vectors/skills/inference-deals/golden-payer.json",
        "vectors/skills/inference-deals/golden-provider.json",
        "vectors/skills/inference-deals/vector-provider-countersigned.json",
    ],
}

# Committed outputs AAC's head refuses today, owned by ISSUE: the engine writes a claim with an
# empty `evidence` list, which AAC's head schema rejects (neg-claim-evidence-empty).
KNOWN_PRODUCED_DRIFT = {
    "engine": {
        "engine/python/tests/fixtures/evidence-result/unknown-claim-result.json",
        "engine/python/tests/fixtures/evidence-result/unknown-count-aggregate-result.json",
    },
    "judge": set(),
}

# Disagreements between a producer's vendored schema and AAC's head, removed by refreshing the
# vendored copy (ISSUE below). Keys are producer names; values are vector file names.
ISSUE = "https://github.com/action-state-group/evidencebook/issues/1944"
KNOWN_DRIFT = {
    "engine": {
        "neg-claim-evidence-empty.json",
        "pos-example-org-applicability-as-of-boundary-result.json",
        "pos-example-org-applicability-as-of-result.json",
        "pos-example-org-applicability-as-of-undated-result.json",
        "pos-example-org-applicability-boundary-result.json",
        "pos-example-org-applicability-in-force-result.json",
        "pos-example-org-applicability-result.json",
        "pos-example-org-calibration-result.json",
        "pos-example-org-close-switched-on-result.json",
        "pos-example-org-coverage-declaration-result.json",
        "pos-example-org-dataset-result.json",
        "pos-example-org-out-of-scope-empty-result.json",
        "pos-example-org-out-of-scope-result.json",
        "pos-example-org-reason-result.json",
        "pos-example-org-reason-unregistered-result.json",
        "pos-example-org-reconcile-later-result.json",
        "pos-example-org-requirements-covered-result.json",
        "pos-example-org-subject-bundle-result.json",
    },
    "judge": {
        "pos-example-org-applicability-as-of-boundary-result.json",
        "pos-example-org-applicability-as-of-result.json",
        "pos-example-org-applicability-as-of-undated-result.json",
    },
}


def validator(schema_path):
    schema = json.loads(pathlib.Path(schema_path).read_text(encoding="utf-8"))
    if "EvidenceResult" in schema.get("$defs", {}) and "properties" not in schema:
        schema = {**schema, "$ref": "#/$defs/EvidenceResult"}
    return jsonschema.Draft202012Validator(schema)


def documents(path):
    """The Result documents of a committed output: one JSON document, or one per line as {"doc": ...}."""
    text = path.read_text(encoding="utf-8")
    try:
        return [json.loads(text)]
    except json.JSONDecodeError:
        docs = [json.loads(line)["doc"] for line in text.splitlines() if line.strip()]
        if not docs:
            raise
        return docs


def producers():
    sys.path[:0] = [str(ROOT / "engine" / "python")]
    from capsule_engine.report import result as engine_result

    return {
        "engine": validator(engine_result.SCHEMA_PATH),
        "judge": validator(ROOT / "vectors" / "skills" / "evidence-result-v0.json"),
    }


def main(argv):
    if len(argv) != 2:
        print(__doc__, file=sys.stderr)
        return 2
    aac = pathlib.Path(argv[1])
    head = validator(aac / "schemas" / "evidence-result-v0.json")
    vectors = sorted(p for p in (aac / "vectors" / "evidence-result").glob("*.json")
                     if not p.name.endswith(".records.json"))
    if not vectors:
        print(f"no Result vectors under {aac}/vectors/evidence-result", file=sys.stderr)
        return 1
    failed = 0
    for name, own in producers().items():
        print(f"{name}:")
        for rel in PRODUCED[name]:
            found = [e for doc in documents(ROOT / rel) for e in head.iter_errors(doc)]
            known = rel in KNOWN_PRODUCED_DRIFT[name]
            # A listed output may fail only the one rule it is listed for: an empty `evidence` list.
            expected = [e for e in found if known and e.validator == "minItems" and list(e.absolute_path)[-1:] == ["evidence"]]
            other = [e for e in found if e not in expected]
            if other:
                state = "INVALID: " + other[0].message[:120]
            elif expected:
                state = f"known: an empty `evidence` list, owned by {ISSUE}"
            elif known:
                state = "STALE: valid under AAC head now, remove it from KNOWN_PRODUCED_DRIFT"
            else:
                state = "valid under AAC head"
            print(f"  produced {rel}: {state}")
            failed += bool(other) or (known and not expected)
        disagree = set()
        for path in vectors:
            doc = json.loads(path.read_text(encoding="utf-8"))
            want = not list(head.iter_errors(doc))
            got = not list(own.iter_errors(doc))
            checker_only = want and not got and path.name.startswith("neg-")
            if want != got and not checker_only:
                disagree.add(path.name)
        new = sorted(disagree - KNOWN_DRIFT[name])
        gone = sorted(KNOWN_DRIFT[name] - disagree)
        print(f"  vectors: {len(vectors)}, {len(disagree)} disagree with AAC's schema "
              f"({len(disagree) - len(new)} known, owned by {ISSUE}; {len(new)} new)")
        for n in new:
            print(f"    NEW   {n}")
        for n in gone:
            print(f"    STALE {n} no longer disagrees: remove it from KNOWN_DRIFT")
        failed += len(new) + len(gone)
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
