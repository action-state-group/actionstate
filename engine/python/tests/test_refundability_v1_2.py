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
from capsule_engine.guards.wickets import load_definition_text

DEFS = Path(capsule_engine.__file__).parent / "guards" / "wickets" / "catalog_defs"
NEW = load_definition_text((DEFS / "refundability.v1.2.yaml").read_text()).config


def _judge(config=NEW, **fields) -> str:
    base = dict(operator="op", developer="dev", action_type="decide", action_id="pay/1", verb="pay",
                timestamp="2026-10-31T12:00:00Z", action_class="money.purchase", amount_minor=1000,
                currency="USD", refundable=True)
    return check_refundability(Action(**{**base, **fields}), **config).constraint.result


@pytest.mark.parametrize("fields,want", [
    ({}, "pass"),
    ({"refund_fee_minor": 500}, "fail"),
    ({"refund_fee_minor": 0}, "pass"),
    ({"cancel_by": "2026-11-01T11:59:59Z"}, "fail"),
    ({"cancel_by": "2026-11-01T12:00:00Z"}, "pass"),
    ({"cancel_by": "2026-10-30T00:00:00Z"}, "fail"),
    ({"cancel_by": "next week"}, "fail"),
    ({"cancel_by": "2026-11-04T12:00:00+24:00"}, "fail"),
    ({"cancel_by": "2026-11-02 12:00:00+00:00"}, "fail"),
    ({"amount_minor": 19999}, "pass"),
    ({"amount_minor": 20000}, "fail"),
    ({"spend_authorized_minor": 25000}, "fail"),
    ({"amount_minor": 90000, "currency": "EUR"}, "pass"),
    ({"amount_minor": 90000, "action_class": "money.transfer"}, "pass"),
    ({"refundable": None, "refund_fee_minor": 500}, "fail"),
    ({"refundable": None, "cancel_by": "2026-10-30T00:00:00Z"}, "fail"),
    ({"refundable": None, "amount_minor": 20000}, "fail"),
    ({"refundable": None}, "n/a"),
])
def test_the_new_terms(fields, want):
    assert _judge(**fields) == want


def test_the_earlier_version_reads_none_of_them():
    old = load_definition_text((DEFS / "refundability.v1.1.yaml").read_text()).config
    assert _judge(old, refund_fee_minor=500, cancel_by="next week", amount_minor=90000) == "pass"


def test_the_dispatcher_passes_the_new_settings_to_the_check():
    action = Action(operator="op", developer="dev", action_type="decide", action_id="pay/1", verb="pay",
                    timestamp="2026-10-31T12:00:00Z", action_class="money.purchase", amount_minor=20000,
                    currency="USD", refundable=True)
    assert CONFIGURED_CHECKS["refundability"](action, MemoryHistory(), NEW).constraint.result == "fail"
