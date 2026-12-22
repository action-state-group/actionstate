# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2053: a seller's ACP checkout sessions with the evidence_link extension (acp/session.py, acp/evidence.py): negotiation,
the member's fixed values, the evidence profile and the discovery document, the card offered on update, idempotent completion, the
embedded order, the signed record and who may read it."""
from __future__ import annotations

import json

import pytest

from _acp_world import BUYER, CARD, TERMS, World
from acp import evidence, session

OTHER = "9" * 64


def test_the_extension_is_declared_only_when_the_request_lists_its_versioned_name():
    w = World()
    s = w.create()
    (decl,) = s["capabilities"]["extensions"]
    assert decl == evidence.declaration() and decl["name"] == "org.agentactioncapsule.evidence_link@2026-12-22"
    assert decl["extends"] == ["$.CheckoutSessionCreateRequest.evidence_link", "$.CheckoutSessionUpdateRequest.evidence_link",
                               "$.CheckoutSession.evidence_link", "$.Order.evidence_link"]
    assert set(s["evidence_link"]) == {"profile", "deal_id", "terms"} and s["status"] == "ready_for_payment"
    assert w.create(extension=False)["id"] and "evidence_link" not in w.create(extension=False)
    bare = w.call("acp_create_checkout_session", {"checkout_session": {
        "line_items": [{"id": "badges-200"}], "currency": "usd", "capabilities": {"extensions": [evidence.UNVERSIONED]}}})
    assert "evidence_link" not in bare and bare["capabilities"] == {}  # "latest stable" would let the sides read different versions


def test_profile_deal_and_terms_stay_the_same_once_the_session_can_be_completed():
    w = World()
    s = w.create()
    first = {k: s["evidence_link"][k] for k in ("profile", "deal_id", "terms")}
    u = w.call("acp_update_checkout_session", {"id": s["id"], "update": {"evidence_link": {"buyer_card": CARD}}})
    assert {k: u["evidence_link"][k] for k in first} == first and u["evidence_link"]["buyer_card"] == CARD
    done = w.complete(s["id"])
    assert done["evidence_link"] == u["evidence_link"]  # the completed session carries the member the buyer presented
    assert done["order"]["evidence_link"] == {"deal_id": first["deal_id"]}  # the embedded order's member holds the deal id only
    assert done["order"]["checkout_session_id"] == s["id"] and done["status"] == "completed"


def test_a_session_that_lists_the_extension_with_no_signed_terms_is_refused():
    w = World(terms=None)
    with pytest.raises(session.SessionError, match="no signed terms"):
        w.create()
    assert "evidence_link" not in w.create(extension=False)  # a plain ACP session still works


def test_the_profile_holds_only_record_keys_and_config_at_an_unguessable_address():
    w = World()
    doc = evidence.check_profile(json.loads(w.store.profile_text()), w.store.profile_url())
    assert set(doc) == {"type", "keys", "config"} and doc["config"]["record_kids"] == [k["kid"] for k in doc["keys"]]
    assert all(k["kty"] == "OKP" and k["crv"] == "Ed25519" and "d" not in k for k in doc["keys"])
    assert doc["config"]["sealed_terms"] == TERMS and doc["config"]["card_forms"] == ["standard_history/6"]
    assert evidence.PROFILE_PATH.fullmatch(w.store.profile_path)  # 128 random bits, nothing of the seller in it
    assert "alder" not in w.store.profile_url() and World().store.profile_path != w.store.profile_path
    assert World(terms=None).store.profile_text() is None  # no signed terms yet: nothing to serve


@pytest.mark.parametrize("mutate", [
    lambda d: d.update(extra=1),
    lambda d: d["config"].update(record_kids=["nope"]),
    lambda d: d["config"].update(other=1),
    lambda d: d["keys"][0].update(d="secret"),
    lambda d: d["config"].pop("sealed_terms"),
    lambda d: d.update(type="evidence-profile/2"),
])
def test_a_profile_that_is_not_the_extensions_does_not_check(mutate):
    doc = json.loads(World().store.profile_text())
    mutate(doc)
    with pytest.raises(evidence.ProfileError):
        evidence.check_profile(doc)


def test_an_address_without_the_random_token_does_not_check():
    doc = json.loads(World().store.profile_text())
    with pytest.raises(evidence.ProfileError, match="128-bit"):
        evidence.check_profile(doc, "http://127.0.0.1:9/acp/evidence-profiles/alder.json")


@pytest.mark.parametrize("url", ["https://[", "https://:443/x", "https://h/%ZZ", "https://h/a b", "https://h/a\x7fb", "https://h/a|b", "https://h/a\\b"])
def test_an_address_that_is_not_one_is_a_profile_error_not_a_crash(url):
    with pytest.raises(evidence.ProfileError):
        evidence.check_profile(json.loads(World().store.profile_text()), url)


def test_the_discovery_document_names_the_extension_and_nothing_of_the_merchant():
    doc = evidence.discovery_document("http://127.0.0.1:9")
    assert doc["capabilities"]["extensions"] == [{"name": evidence.NAME, "spec": evidence.SPEC, "schema": evidence.SCHEMA}]
    text = json.dumps({k: v for k, v in doc.items() if k != "api_base_url"})  # where the API is is the one address it holds
    for forbidden in ("keys", "profile", "alder", "kestrel", "terms", "127.0.0.1", "digest"):
        assert forbidden not in text


def test_a_card_whose_form_the_profile_does_not_list_is_ignored_and_the_purchase_goes_on():
    w = World()
    s = w.create()
    odd = {**CARD, "form": "standard_history/99"}
    u = w.call("acp_update_checkout_session", {"id": s["id"], "update": {"evidence_link": {"buyer_card": odd}}})
    assert "buyer_card" not in u["evidence_link"]
    done = w.complete(s["id"])
    assert done["status"] == "completed"
    record = json.loads(w.store.record_text(done["evidence_link"]["deal_id"], BUYER))["record"]
    assert "buyer_card_digest" not in record


def test_a_malformed_card_pointer_is_a_bad_request():
    w = World()
    s = w.create()
    for bad in ({"buyer_card": {**CARD, "digest": "short"}}, {"buyer_card": CARD, "x": 1}, {"buyer_card": {"form": "x"}}):
        with pytest.raises(session.SessionError):
            w.call("acp_update_checkout_session", {"id": s["id"], "update": {"evidence_link": bad}})


def test_the_record_is_signed_by_the_profiles_key_and_only_its_session_key_reads_it():
    w = World()
    s = w.create()
    w.call("acp_update_checkout_session", {"id": s["id"], "update": {"evidence_link": {"buyer_card": CARD}}})
    done = w.complete(s["id"])
    deal = done["evidence_link"]["deal_id"]
    doc = json.loads(w.ard_get(f"/records/{deal}.json"))
    profile = json.loads(w.store.profile_text())
    assert evidence.verify(doc["record"], doc["signature"], profile) == evidence.KID
    assert doc["record"]["type"] == "demo-order-record" and doc["record"]["buyer_card_digest"] == CARD["digest"]
    assert doc["record"]["terms_digest"] == TERMS["digest"] and doc["record"]["total"] == 24000
    with pytest.raises(RuntimeError):
        w.ard_get(f"/records/{deal}.json", caller=OTHER)  # another key is told there is no such page
    tampered = {**doc["record"], "total": 1}
    with pytest.raises(evidence.BadSignature):
        evidence.verify(tampered, doc["signature"], profile)


def test_a_record_signed_by_a_key_the_profile_does_not_list_is_unattributed_not_forged():
    w = World()
    s = w.create()
    doc = json.loads(w.store.record_text(w.complete(s["id"])["evidence_link"]["deal_id"], BUYER))
    other = json.loads(World().store.profile_text())  # another seller's profile: a different key under the same kid
    other["keys"][0]["kid"] = other["config"]["record_kids"][0] = "records-other"
    with pytest.raises(evidence.KeyNotListed):
        evidence.verify(doc["record"], doc["signature"], other)


def test_completion_is_idempotent_per_key_and_places_one_order():
    w = World()
    s = w.create(2)
    a, b = w.complete(s["id"], "key-aaaaaaaa"), w.complete(s["id"], "key-aaaaaaaa")
    assert a == b and len(w.notes) == 1
    assert w.notes[0]["protocol"] == "acp" and w.notes[0]["order_id"] == a["order"]["id"] and w.notes[0]["total"] == 48000
    again = w.complete(s["id"], "key-bbbbbbbb")  # another key on a placed order places nothing
    assert again["code"] == "invalid_state" and len(w.notes) == 1
    pay = {"payment_data": {"handler_id": "simulated", "instrument": {"type": "simulated", "credential": {"type": "simulated", "token": "t"}}}}
    clash = w.call("acp_complete_checkout_session", {"id": s["id"], "complete": pay, "idempotency_key": "key-aaaaaaaa"})
    assert clash["code"] == "idempotency_conflict"


def test_completion_needs_the_simulated_handler_and_an_idempotency_key():
    w = World()
    s = w.create()
    bad = {"payment_data": {"handler_id": "stripe", "instrument": {"type": "card"}}}
    assert w.call("acp_complete_checkout_session", {"id": s["id"], "complete": bad, "idempotency_key": "key-aaaaaaaa"})["code"] == "payment_required"
    assert not w.notes
    with pytest.raises(session.SessionError, match="idempotency_key"):
        w.call("acp_complete_checkout_session", {"id": s["id"], "complete": {"payment_data": {}}})


def test_another_key_is_told_there_is_no_such_session():
    w = World()
    s = w.create()
    for tool, args in (("acp_get_checkout_session", {"id": s["id"]}), ("acp_complete_checkout_session", None),
                       ("acp_cancel_checkout_session", {"id": s["id"], "idempotency_key": "key-aaaaaaaa"})):
        got = w.complete(s["id"], caller=OTHER) if args is None else w.call(tool, args, OTHER)
        assert got["code"] == "not_found"
    assert w.call("acp_get_checkout_session", {"id": s["id"]})["status"] == "ready_for_payment"


def test_a_cancelled_session_is_not_completed_and_a_completed_one_is_not_cancelled():
    w = World()
    s = w.create()
    assert w.call("acp_cancel_checkout_session", {"id": s["id"], "idempotency_key": "key-aaaaaaaa"})["status"] == "canceled"
    assert w.complete(s["id"])["code"] == "invalid_state" and not w.notes
    t = w.create()
    w.complete(t["id"])
    assert w.call("acp_cancel_checkout_session", {"id": t["id"], "idempotency_key": "key-bbbbbbbb"})["code"] == "invalid_state"
    assert w.call("acp_update_checkout_session", {"id": t["id"], "update": {}})["code"] == "invalid_state"


@pytest.mark.parametrize("req", [
    {"line_items": [{"id": "nope"}], "currency": "usd"},
    {"line_items": [{"id": "badges-200", "quantity": 2}], "currency": "usd"},  # ACP's item has no quantity member
    {"line_items": [{"id": "badges-200"}] * 1001, "currency": "usd"},
    {"line_items": [], "currency": "usd"},
    {"line_items": [{"id": "badges-200"}], "currency": "eur"},
])
def test_a_request_the_binding_cannot_take_is_refused(req):
    with pytest.raises(session.SessionError):
        World().call("acp_create_checkout_session", {"checkout_session": req})


def test_the_seller_delivering_is_one_delivered_event_in_the_order_when_the_session_is_read_again():
    w = World()
    s = w.create()
    oid = w.complete(s["id"])["order"]["id"]
    assert "fulfillments" not in w.call("acp_get_checkout_session", {"id": s["id"]})["order"]
    assert w.store.deliver(oid) is True and w.store.deliver(oid) is False and w.store.deliver("ord_acp_nope") is False
    (ful,) = w.call("acp_get_checkout_session", {"id": s["id"]})["order"]["fulfillments"]
    assert [e["type"] for e in ful["events"]] == ["delivered"] and "simulated" in ful["events"][0]["description"]
