# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2053: Maya's ACP purchase in words (acp/demo.py): the dialog shows the checked terms before anything is completed, a no
orders nothing, a yes orders once, a missing History card does not stop it, and every line says the sellers are demo sellers, the
payment is simulated and that ACP carries no signed approval. The seller is in process (_acp_world.World)."""
from __future__ import annotations

import hashlib
import json

import pytest

from _acp_world import BUYER, CARD, ORIGIN, TERMS, TERMS_DOC, World
from acp import demo as acp_demo
from acp import evidence, shopper


def _demo(w, approve=lambda text: True, card=lambda: CARD, terms=lambda seller: TERMS_DOC, reachable=lambda seller: True, seen=None):
    d = acp_demo.Demo({"alder": f"http://{ORIGIN}/mcp"}, None, card, approve, terms, reachable)

    def logged(step, seller):
        return w.call, w.ard_get
    d._logged = logged
    return d


def _found(w):
    return acp_demo.Found(w.offer(), "Aldermoss Badge Works")


def test_the_dialog_shows_the_checked_terms_and_the_total_before_anything_is_completed():
    w, shown = World(), []

    def approve(text):
        shown.append(text)
        assert not w.notes  # nothing is completed while the person is asked
        return True
    got = _demo(w, approve).buy(_found(w), 2)
    (text,) = shown
    assert "Buy 2 x" in text and "$480.00" in text and TERMS["digest"][:12] in text
    assert "signature checks out" in text and "answers evidence requests about standard_history/6, history_card/2 within 1 hour" in text and "Aldermoss Badge Works (signing key" in text
    assert "terms" in text and "These are demo sellers" in text
    assert len(w.notes) == 1 and got.order.ok


def test_a_no_completes_nothing():
    w = World()
    with pytest.raises(acp_demo.Refused, match="Not approved"):
        _demo(w, lambda text: False).buy(_found(w), 1)
    assert not w.notes
    (s,) = w.store._sessions.values()
    assert s["status"] == "ready_for_payment"  # the session was opened to be shown, and is never completed


def test_the_lines_say_demo_simulated_and_that_acp_carries_no_signed_approval():
    w = World()
    d = _demo(w)
    got = d.buy(_found(w), 2)
    text = " ".join(got.lines)
    assert got.lines[0].startswith("Ordered 2 x") and "$480.00" in got.lines[0] and got.purchase.order_id in got.lines[0]
    assert "matches this purchase" in text and got.purchase.deal_id in text
    assert "You approved this purchase here. ACP carries no signed approval, so the record does not show one." in text
    assert "These are demo sellers, and the payment is simulated: no money moves." in text
    assert "mandate" not in text.lower()  # ACP has none: nothing is said to be signed that was not


def test_a_missing_history_card_does_not_stop_the_purchase():
    w = World()
    got = _demo(w, card=lambda: None).buy(_found(w), 1)
    assert got.order.ok and len(w.notes) == 1
    assert "buyer_card_digest" not in json.loads(w.ard_get(f"/records/{got.purchase.deal_id}.json"))["record"]


def test_terms_not_read_through_ard_refuse_before_asking():
    w, asked = World(), []
    with pytest.raises(acp_demo.Refused, match="not read through ARD"):
        _demo(w, lambda t: asked.append(t) or True, terms=lambda seller: None).buy(_found(w), 1)
    assert not asked and not w.notes


def test_a_seller_whose_window_closed_while_the_dialog_was_open_is_not_ordered_from():
    w = World()
    with pytest.raises(acp_demo.Refused, match="window is not running"):
        _demo(w, reachable=lambda seller: False).buy(_found(w), 1)
    assert not w.notes


def test_a_quantity_outside_one_to_a_thousand_is_refused():
    w = World()
    for q in (0, 1001, True, "2"):
        with pytest.raises(acp_demo.Refused, match="whole number"):
            _demo(w).buy(_found(w), q)


def test_a_record_that_does_not_match_is_said_not_hidden():
    w = World()
    real = w.ard_get

    def forged(path, caller=BUYER):
        text = real(path, caller)
        if path.startswith("/records/"):
            doc = json.loads(text)
            doc["record"]["total"] = 5
            return json.dumps(doc)
        return text
    d = _demo(w)
    d._logged = lambda step, seller: (w.call, forged)
    got = d.buy(_found(w), 1)
    assert not got.order.ok and "does NOT match this purchase" in got.lines[1] and "total" in got.lines[1]
    assert "You approved this purchase here" in got.lines[1]


def test_an_unattributed_record_is_said_not_to_be_tied_to_the_seller():
    w = World()
    real = w.ard_get
    calls = {"n": 0}

    def flaky(path, caller=BUYER):
        if path == w.store.profile_path:
            calls["n"] += 1
            if calls["n"] > 1:  # the first read (when the session named it) works; the read with the record fails
                raise RuntimeError("down")
        return real(path, caller)
    d = _demo(w)
    d._logged = lambda step, seller: (w.call, flaky)
    got = d.buy(_found(w), 1)
    assert got.order.ok and "could not be tied to the seller" in got.lines[1]


def test_order_status_reads_the_session_again_and_says_when_the_seller_delivered_it():
    w = World()
    d = _demo(w)
    with pytest.raises(acp_demo.Refused, match="This window has no order with .* since it was opened. An order placed before a restart cannot be read here"):
        d.order_status("alder")
    got = d.buy(_found(w), 1)
    (line,) = d.order_status("alder")
    assert "has not marked order" in line and "still match this purchase" in line and "no money moves" in line
    w.store.deliver(got.purchase.order_id)
    (line,) = d.order_status("alder")
    assert "marked order" in line and "delivered. The delivery is simulated: nothing was shipped." in line
    d._reachable = lambda seller: False
    assert "could not be checked just now (its window is not running)" in d.order_status("alder")[0]


def test_an_order_whose_answer_was_lost_is_never_read_as_none():
    w = World()
    d = _demo(w)

    def lost(tool, args):
        if tool == "acp_complete_checkout_session":
            raise TimeoutError
        return w.call(tool, args)
    d._logged = lambda step, seller: (lost, w.ard_get)
    with pytest.raises(acp_demo.Refused, match="may have been placed") as exc:
        d.buy(_found(w), 1)
    assert exc.value.order_unknown
    with pytest.raises(acp_demo.Refused, match="may have been placed"):
        d.order_status("alder")


def test_sellers_are_those_whose_acp_document_lists_the_extension():
    w = World()
    d = _demo(w)
    assert d.sellers() == ["alder"]
    d._logged = lambda step, seller: (w.call, lambda path: json.dumps({"capabilities": {"extensions": []}}))
    assert d.sellers() == []
    d._logged = lambda step, seller: (w.call, lambda path: (_ for _ in ()).throw(RuntimeError("no page")))
    assert d.sellers() == []


def test_terms_the_sellers_key_did_not_sign_are_refused_before_the_person_is_asked():
    from _acp_world import signed_commitment
    forged = json.loads(signed_commitment())
    forged["answers_within"] = "PT1S"  # changed after signing
    text = json.dumps(forged).encode()
    w = World(terms={**TERMS, "digest": hashlib.sha256(text).hexdigest()})
    asked = []
    with pytest.raises(acp_demo.Refused, match="terms are not what the session says"):
        _demo(w, lambda t: asked.append(t) or True, terms=lambda seller: text).buy(_found(w), 1)
    assert not asked and not w.notes


def test_order_status_says_when_the_record_can_no_longer_be_tied_to_the_seller():
    w = World()
    d = _demo(w)
    d.buy(_found(w), 1)
    served = w.ard_get
    d._logged = lambda step, seller: (w.call, lambda path: _without_keys(served(path)) if path == w.store.profile_path else served(path))
    (line,) = d.order_status("alder")
    assert "could not be tied to the seller" in line


def _without_keys(text):
    doc = json.loads(text)
    doc["keys"] = [{**doc["keys"][0], "kid": "another-key"}]
    doc["config"]["record_kids"] = ["another-key"]
    return json.dumps(doc)
