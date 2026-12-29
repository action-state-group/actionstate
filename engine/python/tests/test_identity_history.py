# SPDX-License-Identifier: Apache-2.0
"""What a live history gives counterparty_identity_change and the other reads of earlier acts.

No act read from a live history brings a ``counterparty_account_ref``: the deal bridge does not build one, so the
identity rule has nothing to compare there, whether or not the act seals a disposition. An act that seals none is
also not counted by checkout_domain or counterparty_seen_before, which read accepted (or carried out) records. These
pin what is, so a change to any of it is made on purpose."""
from __future__ import annotations

import json
from pathlib import Path

import pytest

import capsule_engine
from capsule_engine.guards import Action
from capsule_engine.guards.checks import CONFIGURED_CHECKS
from capsule_engine.guards.history import MemoryHistory, Query
from capsule_engine.guards.history_state import DISPOSITION, LIVE_HISTORY, NO_DISPOSITION
from capsule_engine.guards.wickets import load_definition_text
from capsule_engine.report.live_history import history_ledger
from capsule_engine.report.replay import action_for_check_input, action_for_history_entry

FIXTURE = Path(__file__).parent / "fixtures" / "live-history" / "check-inputs"
DEFS = Path(capsule_engine.__file__).parent / "guards" / "wickets" / "catalog_defs"


def _envelope() -> dict:
    return json.loads((FIXTURE / "a-commit-again-1900.json").read_text())


def _definition(name: str):
    return load_definition_text((DEFS / name).read_text())


def _run(check: str, definition: str, ledger: MemoryHistory, **fields) -> str:
    base = dict(operator="op", developer="dev", action_type="decide", action_id="pay/2", verb="pay",
                timestamp="2026-10-31T12:00:00Z", action_class="money.purchase", target="shop/a")
    loaded = _definition(definition)
    return CONFIGURED_CHECKS[check](Action(**{**base, **fields}), ledger, loaded.config).constraint.result


def _accepted(envelope: dict) -> dict:
    """The envelope with every entry's capsule sealing an accepted disposition: what counterparty_identity_change reads."""
    return {**envelope, "history": [{**e, "disposition": {"decision": "accept"}} for e in envelope["history"]]}


@pytest.mark.parametrize("accepted", [False, True], ids=["as sealed", "accepted"])
def test_no_act_or_checked_record_of_a_live_history_brings_an_account(accepted):
    envelope = _accepted(_envelope()) if accepted else _envelope()
    assert envelope["history"]
    for entry in envelope["history"]:
        action = action_for_history_entry(entry)
        assert action is None or action.counterparty_account_ref is None
    assert action_for_check_input(envelope).counterparty_account_ref is None
    ledger = MemoryHistory()
    history_ledger(envelope, ledger)
    states = []
    for record in ledger.find(Query()):
        payload = record.capsule.get("asg_payload") or {}
        assert "counterparty_account_ref" not in payload
        states.append(payload.get(LIVE_HISTORY))
    assert (DISPOSITION if accepted else NO_DISPOSITION) in states, states


def test_an_act_with_no_disposition_is_not_an_earlier_acceptance_to_checkout_domain():
    ledger = MemoryHistory()
    ledger.append({"capsule_id": "earlier", "operator": "op", "action_type": "decide", "timestamp": "2026-10-01T12:00:00Z",
                   "asg_payload": {"shop_domain": "lamp.example", "checkout_domain": "pay.example",
                                   LIVE_HISTORY: NO_DISPOSITION}})
    # the same pair, accepted, passes (test_checkout_domain.py): skipped here, so the check flags rather than passes
    assert _run("checkout_domain", "checkout_domain.yaml", ledger, shop_domain="lamp.example",
                checkout_domain="pay.example") == "fail"


def test_counterparty_seen_before_does_not_count_an_act_with_no_disposition():
    for disposition, want in (({}, "fail"), ({"disposition": {"decision": "accept"}}, "pass")):
        ledger = MemoryHistory()
        ledger.append({"capsule_id": "earlier", "operator": "op", "action_type": "decide",
                       "timestamp": "2026-10-01T12:00:00Z", **disposition,
                       "asg_payload": {"target": "shop/a", LIVE_HISTORY: NO_DISPOSITION}})
        assert _run("counterparty_seen_before", "counterparty_seen_before.v5.yaml", ledger) == want
