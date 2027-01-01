"""The dispute copy (actionstate#3542): Go's vectors, replayed."""

import json
from pathlib import Path

import pytest

from actionstate_deal.check import StageError
from actionstate_deal.v1.check import check
from actionstate_deal.v1.dispute_copy import verify_dispute_copy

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
DEFINITION = (Path(__file__).parents[3] / "testdata/deal-v1/dispute-copy/definition.json").read_bytes()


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


# The copy Go's writer (`deal report --share dispute`) wrote, actionstate#4114.
def test_written_copy():
    got = verify_dispute_copy((VECTORS / "written.json").read_bytes(), None)
    assert got.row_set == "not_evaluable"
