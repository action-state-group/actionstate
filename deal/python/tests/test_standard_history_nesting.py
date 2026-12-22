# SPDX-License-Identifier: BSD-3-Clause
"""A card nested past the shared JSON limit is read without a RecursionError (agent-action-capsule's
python/tests/test_json_nesting_vectors.py, its Standard History case, received with the module)."""
from __future__ import annotations

from agent_action_capsule.canonical import MAX_NESTING_DEPTH

from actionstate_deal import standard_history_card as sh


def _arrays(depth: int):
    value: object = 0
    for _ in range(depth):
        value = [value]
    return value


def test_a_standard_history_card_past_the_limit_is_read_without_recursion_error() -> None:
    # Go's CheckAs fails card_form and counts_integral for a card it cannot parse.
    for depth in (MAX_NESTING_DEPTH + 1, 100_000):
        result = sh.check_card(_arrays(depth))
        assert result["card_form"] == "FAIL" and result["counts_integral"] == "FAIL"
        assert result == sh.check_card(_arrays(MAX_NESTING_DEPTH + 1))
