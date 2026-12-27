"""An outside party's word (actionstate#3559): Go's vectors, replayed."""

import json
from pathlib import Path

import pytest

from actionstate_deal.check import StageError
from actionstate_deal.v1.check import check, decode

CASES = json.loads(
    (Path(__file__).parents[3] / "testdata/deal-v1/outside-word/records.json").read_text()
)


@pytest.mark.parametrize("case", CASES, ids=[c["name"] for c in CASES])
def test_outside_word_record(case):
    text = json.dumps(case["record"])
    try:
        decode(text)
        decodes = True
    except ValueError:
        decodes = False
    assert decodes == case["decodes"]
    if case["valid"]:
        check(text)
        assert decode(text).body["role"] == case["record"]["body"]["role"]
        return
    with pytest.raises(StageError) as err:
        check(text)
    assert err.value.stage == case["stage"], str(err.value)
