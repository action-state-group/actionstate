"""The dispute copy (actionstate#3542): Go's vectors, replayed."""

import json
from pathlib import Path

import pytest

from actionstate_deal.check import StageError
from actionstate_deal.v1.check import check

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
