"""The shared nesting vectors (testdata/x-deal-v1-nesting), as Go and Rust read
them: 128 levels pass, 129 are refused (actionstate#4303)."""

import json
from pathlib import Path

import pytest

from actionstate_deal.v1 import StageError, check

VECTORS = Path(__file__).resolve().parents[3] / "testdata" / "x-deal-v1-nesting"


def _record_text(depth: int) -> bytes:
    return json.loads((VECTORS / f"nesting-{depth}.json").read_text())["record_text"].encode()


def test_128_levels_pass_and_129_are_refused() -> None:
    check(_record_text(128))
    with pytest.raises(StageError) as refused:
        check(_record_text(129))
    assert refused.value.stage == "canonicalization"
