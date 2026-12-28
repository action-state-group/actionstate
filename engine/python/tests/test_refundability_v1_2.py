# SPDX-License-Identifier: Apache-2.0
"""refundability/1.2.0 reads the stated refund terms and the purchase size.
Go twin: engine/go/guard/refund_terms_test.go."""
from __future__ import annotations

from pathlib import Path

import pytest

import capsule_engine
from capsule_engine.guards import Action
from capsule_engine.guards.checks import CONFIGURED_CHECKS
from capsule_engine.guards.checks.refundability import check_refundability
from capsule_engine.guards.history import MemoryHistory
from capsule_engine.guards.stated import sealed_terms
from capsule_engine.guards.wickets import load_definition_text

DEFS = Path(capsule_engine.__file__).parent / "guards" / "wickets" / "catalog_defs"
NEW = load_definition_text((DEFS / "refundability.v1.2.yaml").read_text()).config


def _judge(config=NEW, **fields) -> str:
    base = dict(operator="op", developer="dev", action_type="decide", action_id="pay/1", verb="pay",
                timestamp="2026-10-31T12:00:00Z", action_class="money.purchase", amount_minor=1000,
                currency="USD", refundable=True)
    return check_refundability(Action(**{**base, **fields}), **config).constraint.result


def _term(until="2026-12-01T00:00:00Z", cost=0, by="seller"):
    return {"until": until, "cost_minor": cost, "granted_by": by}


@pytest.mark.parametrize("fields,want", [
    ({}, "pass"),
    ({"refund_terms": []}, "pass"),
    ({"refund_terms": [_term()]}, "pass"),
    ({"refund_terms": [_term(cost=500)]}, "fail"),
    ({"refund_terms": [_term("2026-11-01T11:59:59Z")]}, "fail"),
    ({"refund_terms": [_term("2026-11-01T12:00:00Z")]}, "pass"),
    ({"refund_terms": [_term("2026-10-30T00:00:00Z")]}, "fail"),
    # The applying term is the earliest still open: free now, dearer later.
    ({"refund_terms": [_term(), _term("2027-01-01T00:00:00Z", 900)]}, "pass"),
    ({"refund_terms": [_term("2026-10-30T00:00:00Z"), _term(cost=900)]}, "fail"),
    ({"refund_terms": [_term(), _term(cost=900)]}, "fail"),
    # A law term never turns another owner's ask into a pass.
    ({"refund_terms": [_term(cost=900), _term(by="law_as_stated")]}, "fail"),
    ({"refund_terms": [_term(), _term(by="law_as_stated", cost=1)]}, "fail"),
    ({"refund_terms": "14 days"}, "fail"),
    ({"refund_terms": [_term("next week")]}, "fail"),
    ({"refund_terms": [_term("2026-11-04T12:00:00+24:00")]}, "fail"),
    ({"refund_terms": [_term("2026-12-02 12:00:00+00:00")]}, "fail"),
    ({"refund_terms": [_term(cost=1.0)]}, "fail"),
    ({"refund_terms": [_term(cost=-1)]}, "fail"),
    ({"refund_terms": [_term(cost=-0)]}, "pass"),
    ({"refund_terms": [_term("2026-11-01T11:59:59.999999999Z")]}, "fail"),
    ({"timestamp": "2026-10-31T12:00:00.000000001Z", "refund_terms": [_term("2026-11-01T12:00:00Z")]}, "fail"),
    ({"refund_terms": [_term("2026-12-01T00:00:00.0000000000Z")]}, "pass"),
    ({"refund_terms": [_term(by="the agent")]}, "fail"),
    ({"refund_terms": [{**_term(), "note": "call Jane"}]}, "fail"),
    ({"amount_minor": 19999}, "pass"),
    ({"amount_minor": 20000}, "fail"),
    ({"spend_authorized_minor": 25000}, "fail"),
    ({"amount_minor": 90000, "currency": "EUR"}, "pass"),
    ({"amount_minor": 90000, "action_class": "money.transfer"}, "pass"),
    ({"refundable": None, "refund_terms": [_term(cost=500)]}, "fail"),
    ({"refundable": None, "amount_minor": 20000}, "fail"),
    ({"refundable": None}, "n/a"),
    ({"refundable": None, "refund_terms": []}, "n/a"),
])
def test_the_new_terms(fields, want):
    assert _judge(**fields) == want


def test_the_earlier_version_reads_none_of_them():
    old = load_definition_text((DEFS / "refundability.v1.1.yaml").read_text()).config
    assert _judge(old, refund_terms="14 days", amount_minor=90000) == "pass"


def test_the_dispatcher_passes_the_new_settings_to_the_check():
    action = Action(operator="op", developer="dev", action_type="decide", action_id="pay/1", verb="pay",
                    timestamp="2026-10-31T12:00:00Z", action_class="money.purchase", amount_minor=20000,
                    currency="USD", refundable=True)
    assert CONFIGURED_CHECKS["refundability"](action, MemoryHistory(), NEW).constraint.result == "fail"


@pytest.mark.parametrize("at", ["2026-10-31T12:00:00Z.123", "2026-10-31T12:00:00.123.456Z"])
def test_a_malformed_action_time_reads_no_term(at):
    assert _judge(timestamp=at, refund_terms=[_term()]) == "fail"


def test_only_readable_terms_are_kept_and_none_is_recorded():
    base = dict(operator="op", developer="dev", action_type="decide", action_id="pay/1", verb="pay",
                timestamp="2026-10-31T12:00:00Z", action_class="money.purchase", refundable=True)
    for stated, kept in (([], "none_stated"), ("call Jane", "unreadable"), ([_term()], [_term()])):
        evidence = check_refundability(Action(**base, refund_terms=stated), **NEW).constraint.evidence
        assert evidence["refund_terms"] == kept
    assert sealed_terms([{**_term(), "note": "call Jane"}]) == "unreadable"
