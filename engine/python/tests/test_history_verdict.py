# SPDX-License-Identifier: Apache-2.0
"""A record saying decision ``accept`` beside verdict_class ``blocked`` or
``denied`` was a refused call (actionstate#4624)."""
from __future__ import annotations

import pytest

from capsule_engine.folds.engine import evaluate_one
from capsule_engine.folds.loader import load_definition_file
from capsule_engine.guards.capsule import outcome_from_disposition
from capsule_engine.guards.history import MemoryHistory
from capsule_engine.report.live_history import history_ledger

from test_caps_money_classes import CATALOG_DIR, _action, _caps, _caps_v2_config, _engine

LIMIT_MINOR = 1_000_000
REFUSED = ("blocked", "denied")


def _fold_executed():
    """The spend fold that reads linked refunds."""
    return load_definition_file(CATALOG_DIR / "spend.weekly.v3.yaml")


def _record(signer, disposition: dict) -> dict:
    """The record of an accepted purchase of 500, with ``disposition``."""
    store = MemoryHistory()
    caps_minor = dict.fromkeys(_caps_v2_config()["caps_minor"], LIMIT_MINOR)
    _engine(store, signer, caps_minor).check(_action(1, "money.purchase", 500))
    capsule = dict(store.find()[-1].capsule)
    del capsule["capsule_id"]
    assert capsule["disposition"]["decision"] == "accept"
    capsule["disposition"] = {**capsule["disposition"], **disposition}
    return capsule


def _spent(signer, capsule: dict) -> int:
    store = MemoryHistory()
    store.append(capsule)
    caps_minor = dict.fromkeys(_caps_v2_config()["caps_minor"], LIMIT_MINOR)
    decision = _engine(store, signer, caps_minor).check(_action(2, "money.purchase", 200))
    return _caps(decision).evidence["weekly_spend_minor"]


def test_an_executed_purchase_is_in_the_window(signer):
    assert _spent(signer, _record(signer, {"verdict_class": "executed"})) == 500


@pytest.mark.parametrize("verdict_class", REFUSED)
def test_a_refused_call_adds_nothing_to_the_spend_window(signer, verdict_class):
    assert _spent(signer, _record(signer, {"verdict_class": verdict_class})) == 0


@pytest.mark.parametrize("verdict_class", REFUSED)
def test_the_history_reader_refuses_a_refused_call_written_as_accepted(signer, verdict_class):
    entry = _record(signer, {"verdict_class": verdict_class})
    envelope = {"history": [entry], "history_scope": {"complete": True}}
    with pytest.raises(ValueError, match=r"disposition\.decision.*disposition\.verdict_class"):
        history_ledger(envelope, MemoryHistory())


@pytest.mark.parametrize(("verdict_class", "freed"), [("executed", True), *((c, False) for c in REFUSED)])
def test_a_refused_refund_frees_nothing(signer, verdict_class, freed):
    charge = _record(signer, {"verdict_class": "executed"})
    charge["capsule_id"] = "c"
    refund = {
        **_record(signer, {"verdict_class": verdict_class}),
        "capsule_id": "r",
        "action_id": "book/9",
        "chain": {"parent_capsule_id": "c", "relation": "supersedes"},
        "asg_payload": {"amount_minor": 500, "action_class": "money.refund"},
    }
    store = MemoryHistory()
    store.append(charge)
    store.append(refund)
    caps_minor = dict.fromkeys(_caps_v2_config()["caps_minor"], LIMIT_MINOR)
    decision = _engine(store, signer, caps_minor, _fold_executed()).check(_action(2, "money.purchase", 200))
    assert _caps(decision).evidence["weekly_spend_minor"] == (0 if freed else 500)


@pytest.mark.parametrize("verdict_class", REFUSED)
def test_no_fold_reads_a_refused_call_as_accepted(signer, verdict_class):
    capsule = {**_record(signer, {"verdict_class": verdict_class}), "capsule_id": "r"}
    trace = evaluate_one(_fold_executed(), [capsule], key_value=capsule["operator"], as_of="2026-10-02T00:00:00Z")
    assert (trace.result or 0) == 0


@pytest.mark.parametrize("verdict_class", REFUSED)
def test_a_refused_call_written_as_accepted_reads_as_deny(verdict_class):
    assert outcome_from_disposition({"decision": "accept", "verdict_class": verdict_class}) == "deny"
    assert outcome_from_disposition({"decision": "accept", "verdict_class": "executed"}) == "allow"


def test_a_refused_record_without_an_id_keeps_its_own_identity(signer):
    capsule = _record(signer, {"verdict_class": "blocked"})
    last = load_definition_file(CATALOG_DIR / "actions.last_decision.yaml")
    trace = evaluate_one(last, [capsule], key_value=capsule["developer"], as_of="2026-10-02T00:00:00Z")
    assert trace.matched_capsule_ids
    assert set(trace.matched_capsule_ids) <= set(trace.input_capsule_ids)
