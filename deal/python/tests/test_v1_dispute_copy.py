"""The dispute copy (actionstate#3542): Go's vectors, replayed."""

import json
from pathlib import Path

import pytest

from actionstate_deal import row_status
from actionstate_deal.check import StageError
from actionstate_deal.v1 import status
from actionstate_deal.v1.check import check, check_ruling, decode
from actionstate_deal.v1.dispute_copy import _verdicts, dispute_facts, verify_dispute_copy

VECTORS = Path(__file__).parents[3] / "testdata/deal-v1/dispute-copy"
CASES = json.loads((VECTORS / "disclosure-yes.json").read_text())


@pytest.mark.parametrize("case", CASES, ids=[c["name"] for c in CASES])
def test_disclosure_yes_record(case):
    text = json.dumps(case["record"])
    if case["valid"]:
        check(text)
        return
    with pytest.raises(StageError) as err:
        check(text)
    assert err.value.stage == case["stage"], str(err.value)

COPIES = json.loads((VECTORS / "copies.json").read_text())
DEFINITION = (Path(__file__).parents[2] / "go/readiness/pack.json").read_bytes()


@pytest.mark.parametrize("case", COPIES, ids=[c["name"] for c in COPIES])
def test_dispute_copy(case):
    bundle = json.dumps(case["bundle"]).encode()
    if "want" not in case:
        assert verify_dispute_copy(bundle, DEFINITION).row_set == "matched"
        assert verify_dispute_copy(bundle).row_set == "not_evaluable"
        return
    with pytest.raises(StageError) as err:
        verify_dispute_copy(bundle, DEFINITION)
    assert case["want"] in str(err.value)


SHARED = sorted((VECTORS / "cases").glob("*.json"))


def test_shared_cases_are_all_kinds():
    assert {json.loads(p.read_text())["kind"] for p in SHARED} == {"copy", "facts", "ruling", "status", "verdicts"}


@pytest.mark.parametrize("path", SHARED, ids=[p.stem for p in SHARED])
def test_shared_case(path):
    """The cases of rule 17 and the referee's ruling, which Go writes."""
    case = json.loads(path.read_text())
    kind, want = case["kind"], case.get("want")

    def judged(call):
        if not want:
            return call()
        with pytest.raises(StageError) as err:
            call()
        assert want in str(err.value)
        return None

    if kind == "copy":
        definition = json.dumps(case["definition"]).encode() if "definition" in case else DEFINITION
        got = judged(lambda: verify_dispute_copy(json.dumps(case["bundle"]).encode(), definition))
        if not want:
            assert list(got.checked) == case.get("checked", [])
            assert list(got.stated) == case.get("stated", [])
    elif kind == "verdicts":
        rows = [(r["id"], r["check"]) for r in case.get("definition_rows", [])]
        checked, stated, why = _verdicts(case["verdicts"], rows, set(case.get("held", [])))
        if want:
            assert why and want in why
        else:
            assert why is None
            assert (list(checked), list(stated)) == (case.get("checked", []), case.get("stated", []))
    elif kind == "facts":
        records = [(r["role"], decode(json.dumps(r["record"]))) for r in case.get("records", [])]
        assert sorted(dispute_facts(case.get("reason", ""), case.get("offered", []), records)) == case.get("facts", [])
    elif kind == "ruling":
        judged(lambda: check_ruling(json.dumps(case["ruling"]), json.dumps(case["agreement"])))
    else:
        value = status.build_status(case["books"])
        stamps = {int(k): t for k, t in (case.get("stamps") or {}).items()}
        rows = {row["id"]: row_status.compute(status.resolve_row(row, case["at"], stamps)).status
                for row in value["rows"]}
        assert rows == case["rows"]
