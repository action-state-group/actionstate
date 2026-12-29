# SPDX-License-Identifier: Apache-2.0
"""A constraint's method is a name agent-action-capsule builds with
(actionstate#4092): a fold id without a dot gets the ``fold:`` scheme."""
from __future__ import annotations

import pytest

from capsule_engine.folds.definition import FOLD_ID_RE, FoldDefinitionError, parse_definition
from capsule_engine.guards.capsule import ConstraintOutcome, _to_constraint_record
from capsule_engine.guards.checks import plan_containment


def built(method: str | None) -> str | None:
    return _to_constraint_record(ConstraintOutcome(id="caps", result="pass", method=method)).method


@pytest.mark.parametrize("fold_id", ["spend/1.0.0", "weekly_spend/10.2.3"])
def test_a_fold_id_without_a_dot_is_written_as_a_fold_uri(fold_id):
    assert FOLD_ID_RE.match(fold_id)
    assert built(fold_id) == f"fold:{fold_id}"


@pytest.mark.parametrize("method", [None, "spend.weekly/3.1.0", "exact_match_index_v0", "agent_action_capsule.verify",
                                    plan_containment._METHOD])
def test_a_name_the_library_takes_is_written_as_it_is(method):
    assert built(method) == method


def test_a_fold_id_with_a_trailing_newline_is_refused_at_load():
    with pytest.raises(FoldDefinitionError, match="must match"):
        parse_definition({"fold_id": "spend/1.0.0\n"})
