# SPDX-License-Identifier: Apache-2.0
"""checkout_domain/1.0.0. Go twin: engine/go/guard/refund_terms_test.go."""
from __future__ import annotations

from pathlib import Path

import pytest

import capsule_engine
from capsule_engine.guards import Action
from capsule_engine.guards.checks import CONFIGURED_CHECKS, RUNNABLE_CHECKS
from capsule_engine.guards.history import MemoryHistory
from capsule_engine.guards.stated import sealed_terms, site
from capsule_engine.guards.wickets import load_definition_text

DEFS = Path(capsule_engine.__file__).parent / "guards" / "wickets" / "catalog_defs"
DEFINITION = load_definition_text((DEFS / "checkout_domain.yaml").read_text())


def _judge(*earlier, **fields) -> str:
    history = MemoryHistory()
    for capsule in earlier:
        history.append(capsule)
    base = dict(operator="op", developer="dev", action_type="decide", action_id="pay/2", verb="pay",
                timestamp="2026-10-31T12:00:00Z", action_class="money.purchase", shop_domain="lamp.example",
                checkout_domain="pay.example")
    action = Action(**{**base, **fields})
    return CONFIGURED_CHECKS["checkout_domain"](action, history, DEFINITION.config).constraint.result


def _earlier(decision="accept", shop="lamp.example", paid_on="Pay.Example.") -> dict:
    return {"capsule_id": "earlier", "action_type": "decide", "timestamp": "2026-10-01T12:00:00Z",
            "disposition": {"decision": decision},
            "asg_payload": {"shop_domain": shop, "checkout_domain": paid_on}}


def test_the_first_time_on_another_website_fails_and_an_accepted_pair_passes():
    assert "checkout_domain" in RUNNABLE_CHECKS
    assert _judge() == "fail"
    assert _judge(_earlier()) == "pass"
    assert _judge(_earlier(decision="escalate")) == "fail"
    assert _judge({**_earlier(), "timestamp": "2026-10-01T12:00:00"}) == "pass"
    assert _judge({**_earlier(), "timestamp": "last week"}) == "fail"
    assert _judge({**_earlier(), "timestamp": "2026-11-01T12:00:00Z"}) == "fail"
    assert _judge(_earlier(shop="other.example")) == "fail"
    assert _judge(_earlier(paid_on="other-pay.example")) == "fail"


@pytest.mark.parametrize("verdict_class", ["blocked", "denied"])
def test_a_refused_call_written_as_accepted_establishes_no_website(verdict_class):
    refused = {**_earlier(), "disposition": {"decision": "accept", "verdict_class": verdict_class}}
    assert _judge(refused) == "fail"


def test_the_shops_own_website_passes_and_a_missing_one_is_not_judged():
    assert _judge(checkout_domain="LAMP.example.") == "pass"
    assert _judge(checkout_domain=None) == "n/a"
    assert _judge(shop_domain=None) == "n/a"
    assert _judge(action_class="money.transfer") == "n/a"


def test_free_text_in_a_website_or_time_is_not_sealed():
    assert site("https://pay.example/c?token=abc") is None
    assert sealed_terms("call Jane") == "unreadable"
    assert _judge(checkout_domain="https://pay.example/c?token=abc") == "n/a"
