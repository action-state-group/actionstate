# SPDX-License-Identifier: Apache-2.0
"""dedupe/1.1.0: a repeated payment asks. Go twin:
engine/go/guard/repeat_payment_test.go."""
from __future__ import annotations

from pathlib import Path
from types import SimpleNamespace

import pytest

import capsule_engine
from capsule_engine.guards import Action
from capsule_engine.guards.checks.dedupe import check_dedupe
from capsule_engine.guards.history import MemoryHistory
from capsule_engine.guards.wickets import load_definition_text
from capsule_engine.packs.install import repeat_rule

DEFS = Path(capsule_engine.__file__).parent / "guards" / "wickets" / "catalog_defs"
REPEATS = load_definition_text((DEFS / "dedupe.v1.1.yaml").read_text()).config["repeats"]
NOW = "2026-10-31T12:00:00Z"
SINCE = "2026-10-01T12:00:00Z"


def _action(**fields) -> Action:
    base = dict(operator="op", developer="dev", action_type="decide", action_id="pay/2", timestamp=NOW, verb="pay",
                action_class="money.transfer", target="utility/acct-1", amount_minor=4200, currency="USD")
    return Action(**{**base, **fields})


def _earlier(days_ago: int, **payload) -> dict:
    day = 31 - days_ago
    return {"capsule_id": f"earlier-{days_ago}", "operator": "op", "developer": "dev", "action_type": "decide",
            "action_id": "pay/1", "timestamp": f"2026-10-{day:02d}T12:00:00Z",
            "disposition": {"decision": "accept"},
            "asg_payload": {"action_class": "money.transfer", "target": "utility/acct-1", "amount_minor": 4200,
                            "currency": "USD", **payload}}


def _judge(action, *earlier, repeats=REPEATS):
    history = MemoryHistory()
    for capsule in earlier:
        history.append(capsule)
    out = check_dedupe(action, history, since=SINCE, repeats=repeats)
    return out.constraint.result, out.asks_approver


@pytest.mark.parametrize("change", [{"amount_minor": 4300}, {"target": "utility/acct-2"}, {"currency": "EUR"},
                                    {"action_class": "money.purchase"}, {"developer": "other"}])
def test_a_payment_that_differs_is_not_a_repeat(change):
    assert _judge(_action(**change), _earlier(3)) == ("pass", False)


def test_the_same_payment_asks_and_a_new_key_does_not_clear_it():
    assert _judge(_action(), _earlier(3)) == ("fail", True)
    assert _judge(_action(equivalence_key="new"), _earlier(3)) == ("fail", True)


def test_the_same_key_again_is_refused():
    action = _action(equivalence_key="k1")
    assert _judge(action, _earlier(3, equivalence_key_digest=action.sealed_equivalence_key)) == ("fail", False)


@pytest.mark.parametrize("recurrence,days_ago,want", [
    ("weekly", 4, ("pass", False)), ("weekly", 3, ("fail", True)),
    ("monthly", 25, ("pass", False)), ("monthly", 24, ("fail", True)),
    ("yearly", 29, ("fail", True)), ("one_time", 29, ("fail", True)),
])
def test_a_declared_repeat_is_not_asked_about_when_due(recurrence, days_ago, want):
    assert _judge(_action(), _earlier(days_ago, recurrence=recurrence)) == want


def test_a_repeat_declared_only_on_the_new_payment_does_not_count():
    assert _judge(_action(recurrence="monthly"), _earlier(28)) == ("fail", True)


def test_only_the_latest_earlier_payment_covers():
    assert _judge(_action(), _earlier(29, recurrence="monthly"), _earlier(2)) == ("fail", True)


def test_without_the_repeat_rule_a_new_key_still_clears_it():
    assert _judge(_action(equivalence_key="new"), _earlier(3), repeats=None) == ("pass", False)


def test_a_later_record_and_the_same_key_of_another_type_are_not_read():
    later = {**_earlier(3), "capsule_id": "later", "timestamp": "2026-11-02T12:00:00Z"}
    assert _judge(_action(), later) == ("pass", False)
    keyed = _action(equivalence_key="k1", amount_minor=999)
    other_type = {**_earlier(3, equivalence_key_digest=keyed.sealed_equivalence_key), "action_type": "commit"}
    assert _judge(keyed, other_type) == ("pass", False)


@pytest.mark.parametrize("version,want", [("dedupe.v1.1.yaml", True), ("dedupe.yaml", False)])
def test_every_engine_of_a_pack_takes_its_repeat_rule(version, want):
    pack = SimpleNamespace(constraints=(load_definition_text((DEFS / version).read_text()),))
    assert (repeat_rule(pack) is not None) is want
