# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2011 part 2, the seller's UCP checkout: totals in USD cents from the catalog, the evidence link echoed with the
seller's terms, simulated payment, a checkout that belongs to its creator, idempotent complete and cancel, every request the
binding cannot take refused, and the buyer's agent holding the seller's answers to what it agreed."""
from __future__ import annotations

import copy
import hashlib
import json
import threading
import uuid

import pytest

from ucp import catalog, checkout, shopper, profile

META = {"ucp-agent": {"profile": "https://buyer.example/profile.json"}}
CARD = {"form": "standard_history/6", "digest_alg": "SHA-256", "digest": "b" * 64, "expected_pin": "a" * 64,
        "uri": "https://buyer.example/evidence"}
COMMITMENT = b'{"seller":"alder","terms":"standing"}'  # the signed commitment document as the seller serves it
TERMS = {"digest": hashlib.sha256(COMMITMENT).hexdigest()}  # what the buyer read through ARD
PAY = {"payment": {"instruments": [{"id": "i1", "handler_id": checkout.HANDLER_ID, "type": "simulated", "selected": True}]}}
ME, OTHER = "1" * 64, "2" * 64


def meta(**more):
    return {**META, **more}


def idem():
    return meta(**{"idempotency-key": str(uuid.uuid4())})


@pytest.fixture()
def store():
    return checkout.Store(catalog.catalogs()["alder"], COMMITMENT)


def _create(store, qty=1, link=True, item="badges-200", caller=ME):
    co = {"line_items": [{"item": {"id": item}, "quantity": qty}], "currency": "USD"}
    if link:
        co[checkout.CAP_EVIDENCE] = {"buyer_card": copy.deepcopy(CARD)}
    return store.create_checkout({"meta": META, "checkout": co}, caller)


def _complete(store, c, pay=PAY, caller=ME, m=None):
    return store.complete_checkout({"meta": m or idem(), "id": c["id"], "checkout": pay}, caller)


def test_create_prices_from_the_catalog_in_usd_cents(store):
    c = _create(store, qty=2)
    assert c["status"] == "ready_for_complete" and c["currency"] == "USD"
    assert c["line_items"][0]["item"] == {"id": "badges-200", "title": "200 conference badges, delivered by Friday", "price": 24000}
    assert c["totals"] == [{"type": "subtotal", "amount": 48000}, {"type": "total", "amount": 48000}]
    assert c["ucp"]["status"] == "success" and checkout.CAP_CHECKOUT in c["ucp"]["capabilities"]


def test_the_evidence_link_echoes_the_buyers_card_and_the_sellers_terms(store):
    c = _create(store)
    link = c[checkout.CAP_EVIDENCE]
    assert link["buyer_card"] == CARD and link["terms"]["uri"] == "https://demo-seller.invalid/records/terms-standing.json" and link["deal_id"].startswith("deal-")
    assert checkout.CAP_EVIDENCE in c["ucp"]["capabilities"]
    assert checkout.CAP_EVIDENCE not in _create(store, link=False)


def test_a_variant_id_is_an_item_id_too(store):
    assert _create(store, item="badges-200-default")["totals"][-1]["amount"] == 24000


LINE = {"line_items": [{"item": {"id": "badges-200"}, "quantity": 1}], "currency": "USD"}


@pytest.mark.parametrize("bad", [
    {"line_items": [], "currency": "USD"},
    {"line_items": [{"item": {"id": "badges-200"}, "quantity": 0}], "currency": "USD"},
    {"line_items": [{"item": {"id": "badges-200"}, "quantity": True}], "currency": "USD"},
    {"line_items": [{"item": {"id": "badges-200"}, "quantity": 1001}], "currency": "USD"},
    {"line_items": [{"item": {"id": "nope"}, "quantity": 1}], "currency": "USD"},
    {**LINE, "currency": "BTC"},
    {**LINE, "id": "chk_x"},
    {**LINE, checkout.CAP_EVIDENCE: {"buyer_card": {**CARD, "digest": "short"}}},
    {**LINE, checkout.CAP_EVIDENCE: {"buyer_card": {**CARD, "extra": 1}}},
    {**LINE, checkout.CAP_EVIDENCE: {"buyer_card": CARD, "deal_id": "mine"}},
    {**LINE, checkout.CAP_EVIDENCE: {}},
])
def test_a_request_the_binding_cannot_take_is_refused(store, bad):
    with pytest.raises(checkout.CheckoutError):
        store.create_checkout({"meta": META, "checkout": bad}, ME)


def test_meta_with_a_profile_is_required(store):
    with pytest.raises(checkout.CheckoutError):
        store.create_checkout({"checkout": {}}, ME)


def test_a_seller_without_terms_refuses_an_evidence_link():
    with pytest.raises(checkout.CheckoutError, match="no signed terms"):
        _create(checkout.Store(catalog.catalogs()["alder"], None))


def test_a_terms_function_is_read_when_a_checkout_asks():
    st = checkout.Store(catalog.catalogs()["alder"], lambda: COMMITMENT)
    assert _create(st)[checkout.CAP_EVIDENCE]["terms"]["document_uri"].endswith("/commitments/alder.json")


def test_complete_places_one_order_and_a_retry_with_the_same_key_gets_the_same_answer(store):
    c = _create(store)
    m = idem()
    done = _complete(store, c, m=m)
    assert done["status"] == "completed" and done["order"]["checkout_id"] == c["id"] and done["order"]["permalink_url"]
    assert _complete(store, c, m=m) == done and len(store._orders) == 1
    # a new key on a completed checkout still places no second order
    assert _complete(store, c)["order"] == done["order"] and len(store._orders) == 1


def test_one_key_for_a_different_request_is_refused(store):
    c = _create(store)
    m = idem()
    _complete(store, c, pay={"payment": {"instruments": []}}, m=m)
    got = _complete(store, c, m=m)
    assert got["messages"][0]["code"] == "idempotency_conflict" and not store._orders


@pytest.mark.parametrize("m", [META, {**META, "idempotency-key": "not-a-uuid"}, {**META, "idempotency-key": 7}])
def test_complete_and_cancel_need_an_idempotency_key(store, m):
    c = _create(store)
    with pytest.raises(checkout.CheckoutError, match="idempotency-key"):
        store.complete_checkout({"meta": m, "id": c["id"], "checkout": PAY}, ME)
    with pytest.raises(checkout.CheckoutError, match="idempotency-key"):
        store.cancel_checkout({"meta": m, "id": c["id"]}, ME)


@pytest.mark.parametrize("pay", [
    {"payment": {"instruments": []}},
    {"payment": {"instruments": [{"id": "x", "handler_id": "other", "type": "simulated", "selected": True}]}},
    {"payment": {"instruments": [{"id": "x", "handler_id": checkout.HANDLER_ID, "type": "simulated", "selected": False}]}},
    {"payment": {"instruments": [{"id": "x", "handler_id": checkout.HANDLER_ID, "type": "card", "selected": True}]}},
])
def test_complete_without_a_selected_simulated_instrument_stays_ready(store, pay):
    c = _create(store)
    got = _complete(store, c, pay=pay)
    assert got["status"] == "ready_for_complete" and got["messages"][0]["code"] == "payment_required"
    assert not store._orders


def test_the_payment_belongs_inside_the_checkout_object(store):
    c = _create(store)
    with pytest.raises(checkout.CheckoutError):
        store.complete_checkout({"meta": idem(), "id": c["id"]}, ME)
    with pytest.raises(checkout.CheckoutError):
        store.complete_checkout({"meta": idem(), "id": c["id"], "checkout": {"id": c["id"], **PAY}}, ME)


def test_update_changes_the_lines_of_an_unlinked_checkout_and_never_the_evidence_link(store):
    c = _create(store, link=False)
    got = store.update_checkout({"meta": META, "id": c["id"], "checkout": {
        "line_items": [{"id": "li_1", "item": {"id": "badges-200"}, "quantity": 3}]}}, ME)
    assert got["totals"][-1]["amount"] == 72000
    with pytest.raises(checkout.CheckoutError):
        store.update_checkout({"meta": META, "id": c["id"], "checkout": {checkout.CAP_EVIDENCE: {"buyer_card": CARD}}}, ME)


def test_a_checkout_linked_to_a_deal_is_fixed(store):
    """What the buyer checked before paying cannot be changed under it: the lines of a linked checkout are not updated."""
    c = _create(store)
    got = store.update_checkout({"meta": META, "id": c["id"], "checkout": {
        "line_items": [{"item": {"id": "badges-200"}, "quantity": 3}]}}, ME)
    assert got["messages"][0]["code"] == "invalid_state"
    assert store.get_checkout({"meta": META, "id": c["id"]}, ME)["totals"][-1]["amount"] == 24000


@pytest.mark.parametrize("co", [{}, {"currency": "USD"}, {"buyer": {"email": "x@y.z"}}, {"line_items": []}])
def test_an_update_that_changes_nothing_known_is_refused(store, co):
    c = _create(store, link=False)
    with pytest.raises(checkout.CheckoutError):
        store.update_checkout({"meta": META, "id": c["id"], "checkout": co}, ME)


def test_one_malformed_instrument_refuses_the_whole_request_and_places_no_order(store):
    c = _create(store)
    good = PAY["payment"]["instruments"][0]
    for bad in ({"id": "z", "handler_id": "h", "type": "t", "selected": "true"}, "x", {"selected": True}, None):
        with pytest.raises(checkout.CheckoutError):
            _complete(store, c, pay={"payment": {"instruments": [good, bad]}})
    with pytest.raises(checkout.CheckoutError):
        _complete(store, c, pay={"payment": {"instruments": [good], "extra": 1}})
    with pytest.raises(checkout.CheckoutError):
        _complete(store, c, pay={**PAY, "buyer": {}})
    for none in ({}, {"payment": None}, {"payment": "card"}):  # the payment is required, also on a retry of a placed order
        with pytest.raises(checkout.CheckoutError):
            _complete(store, c, pay=none)
    assert not store._orders
    _complete(store, c)
    with pytest.raises(checkout.CheckoutError):
        _complete(store, c, pay={})


def test_unknown_and_wrong_state_checkouts_are_ucp_error_messages(store):
    assert store.get_checkout({"meta": META, "id": "chk_none"}, ME)["messages"][0]["code"] == "not_found"
    c = _create(store)
    assert store.cancel_checkout({"meta": idem(), "id": c["id"]}, ME)["status"] == "canceled"
    assert _complete(store, c)["messages"][0]["code"] == "invalid_state"
    d = _create(store)
    _complete(store, d)
    assert store.cancel_checkout({"meta": idem(), "id": d["id"]}, ME)["messages"][0]["code"] == "invalid_state"
    assert store.update_checkout({"meta": META, "id": d["id"], "checkout": {"line_items": [{"item": {"id": "badges-200"}, "quantity": 1}]}}, ME)["messages"][0]["code"] == "invalid_state"


def test_a_checkout_belongs_to_the_key_that_created_it(store):
    c = _create(store)
    for call, args in ((store.get_checkout, {"meta": META, "id": c["id"]}),
                       (store.update_checkout, {"meta": META, "id": c["id"], "checkout": {"line_items": [{"item": {"id": "badges-200"}, "quantity": 1}]}}),
                       (store.complete_checkout, {"meta": idem(), "id": c["id"], "checkout": PAY}),
                       (store.cancel_checkout, {"meta": idem(), "id": c["id"]})):
        assert call(args, OTHER)["messages"][0]["code"] == "not_found"
    assert not store._orders and store._checkouts[c["id"]]["status"] == "ready_for_complete"


def test_an_answer_is_a_copy_not_the_stored_checkout(store):
    c = _create(store)
    c["line_items"][0]["quantity"] = 99
    assert store.get_checkout({"meta": META, "id": c["id"]}, ME)["line_items"][0]["quantity"] == 1


def test_updates_and_reads_in_parallel_never_show_a_mixed_state(store):
    c = _create(store, link=False)
    stop = threading.Event()

    def update():
        n = 1
        while not stop.is_set():
            store.update_checkout({"meta": META, "id": c["id"], "checkout": {
                "line_items": [{"item": {"id": "badges-200"}, "quantity": 1 + n % 5}]}}, ME)
            n += 1
    t = threading.Thread(target=update)
    t.start()
    try:
        for _ in range(300):
            got = store.get_checkout({"meta": META, "id": c["id"]}, ME)
            assert got["totals"][-1]["amount"] == got["line_items"][0]["quantity"] * 24000
    finally:
        stop.set()
        t.join()


def test_the_profile_capabilities_name_checkout_the_evidence_link_and_the_discount_a_code_needs():
    caps = checkout.capabilities()
    assert set(caps) == {checkout.CAP_CHECKOUT, checkout.CAP_ORDER, checkout.CAP_EVIDENCE, checkout.CAP_DISCOUNT}
    assert caps[checkout.CAP_EVIDENCE][0]["extends"] == [checkout.CAP_CHECKOUT, checkout.CAP_ORDER]


# -- UCP's own validator over the answers (skipped where ucp-schema or the schemas are not found) ---------------------------

from ucp import ucp_validate  # noqa: E402

needs_validator = pytest.mark.skipif(ucp_validate.available() is not None, reason=str(ucp_validate.available()))


@needs_validator
def test_the_checkout_answers_are_valid_under_the_release_schema(store):
    c = _create(store, qty=2)
    ok, said = ucp_validate.validate_response(c)
    assert ok, said
    ok, said = ucp_validate.validate_response(_complete(store, c), op="complete")
    assert ok, said


@needs_validator
def test_the_validator_refuses_a_checkout_whose_total_is_not_a_number(store):
    c = _create(store)
    c["totals"][-1]["amount"] = "240.00"
    assert ucp_validate.validate_response(c)[0] is False


# -- the buyer's side: buy() checks the seller's answer against what was agreed ---------------------------------------------


def _profile(store):
    """The seller's UCP profile as served: the capabilities and the evidence link's config."""
    keys = [*([store.merchant_jwk] if store.signing else []), store.records.jwk()]
    return json.dumps({**profile.business_profile("https://demo-seller.invalid/mcp",
                                                  checkout.capabilities(config=store.profile_config())), "keys": keys})


def _read(store, caller=ME):
    """The seller's ``ard_get`` over ``store``."""
    def read(path):
        if path.startswith("/commitments/"):
            return COMMITMENT.decode()
        if path == profile.WELL_KNOWN:
            return _profile(store)
        text = store.record_text(path[len("/records/"):-len(".json")], caller)
        if text is None:
            raise RuntimeError("no such page")
        return text
    return read


def _direct(store, tamper=None, caller=ME):
    """A ``call`` straight over the store, with ``tamper(tool, answer)`` to play a seller that answers something else."""
    def call(tool, args):
        got = getattr(store, tool)(args, caller)
        return tamper(tool, got) if tamper else got
    return call


def _offer(store):
    v = store.catalog.variant("badges-200")
    return shopper.Offer("alder", "badges-200", "badges-200-default", v["title"], v["price_cents"], "USD")


def test_buy_of_a_one_cent_item_is_not_fooled_by_true(store):
    store.catalog._products[0]["price_cents"] = 1
    o = _offer(store)
    assert o.amount_cents == 1
    with pytest.raises(shopper.CheckoutRefused):
        shopper.buy(_direct(store, _on("create_checkout", lambda a: {**a, "totals": [
            {"type": "subtotal", "amount": True}, {"type": "total", "amount": True}]})), o, 1, CARD, 1, TERMS["digest"], merchant_keys=[store.records.jwk()], read=_read(store))


def test_buy_places_the_order_once_everything_matches(store):
    p = shopper.buy(_direct(store), _offer(store), 2, CARD, 48000, TERMS["digest"], merchant_keys=[store.records.jwk()], read=_read(store))
    assert p.total_cents == 48000 and p.order_id in store._orders
    assert p.terms_digest == store.profile_config()["sealed_terms"]["digest"]


def _on(tool, fn):
    return lambda t, a: fn(a) if t == tool else a


def _link(**more):
    return lambda a: {**a, checkout.CAP_EVIDENCE: {**a[checkout.CAP_EVIDENCE], **more}}


TOTAL_ONLY = [{"type": "total", "amount": 48000}]
CASES = [
    ("agreed total differs", None, 47999, TERMS["digest"], True),
    ("seller total differs", _on("create_checkout", lambda a: {**a, "totals": [{"type": "subtotal", "amount": 50000}, {"type": "total", "amount": 50000}]}), 48000, TERMS["digest"], True),
    ("two totals", _on("create_checkout", lambda a: {**a, "totals": [*a["totals"], {"type": "total", "amount": 1}]}), 48000, TERMS["digest"], True),
    ("no subtotal", _on("create_checkout", lambda a: {**a, "totals": TOTAL_ONLY}), 48000, TERMS["digest"], True),
    ("a fee", _on("create_checkout", lambda a: {**a, "totals": [{"type": "subtotal", "amount": 48000}, {"type": "fee", "amount": 5}, {"type": "total", "amount": 48005}]}), 48000, TERMS["digest"], True),
    ("currency differs", _on("create_checkout", lambda a: {**a, "currency": "EUR"}), 48000, TERMS["digest"], True),
    ("an error status", _on("create_checkout", lambda a: {**a, "ucp": {**a["ucp"], "status": "error"}}), 48000, TERMS["digest"], True),
    ("a message", _on("create_checkout", lambda a: {**a, "messages": [{"type": "warning", "code": "x", "content": "y"}]}), 48000, TERMS["digest"], True),
    ("card not echoed", _on("create_checkout", _link(buyer_card={**CARD, "digest": "c" * 64})), 48000, TERMS["digest"], True),
    ("terms are not the read ones", None, 48000, "e" * 64, True),
    ("no evidence link", _on("create_checkout", lambda a: {k: v for k, v in a.items() if k != checkout.CAP_EVIDENCE}), 48000, TERMS["digest"], True),
    ("empty deal id", _on("create_checkout", _link(deal_id="")), 48000, TERMS["digest"], True),
    ("terms digest algorithm", _on("create_checkout", _link(terms={"type": "agent-action-capsule", "digest_alg": "MD5", "digest": "d" * 64})), 48000, TERMS["digest"], True),
    ("line total differs", _on("create_checkout", lambda a: {**a, "line_items": [{**a["line_items"][0], "totals": [
        {"type": "subtotal", "amount": 72000}, {"type": "total", "amount": 72000}]}]}), 48000, TERMS["digest"], True),
    ("line total is a boolean", _on("create_checkout", lambda a: {**a, "line_items": [{**a["line_items"][0], "totals": [
        {"type": "subtotal", "amount": True}, {"type": "total", "amount": True}]}]}), 1, TERMS["digest"], True),
    ("line total is a float", _on("create_checkout", lambda a: {**a, "line_items": [{**a["line_items"][0], "totals": [
        {"type": "subtotal", "amount": 48000.0}, {"type": "total", "amount": 48000.0}]}]}), 48000, TERMS["digest"], True),
    ("unit price differs", _on("create_checkout", lambda a: {**a, "line_items": [{**a["line_items"][0], "item": {**a["line_items"][0]["item"], "price": 1}}]}), 48000, TERMS["digest"], True),
    ("a boolean quantity", _on("create_checkout", lambda a: {**a, "line_items": [{**a["line_items"][0], "quantity": True}]}), 48000, TERMS["digest"], True),
    ("a null line", _on("create_checkout", lambda a: {**a, "line_items": [None]}), 48000, TERMS["digest"], True),
    ("completed total changes", _on("complete_checkout", lambda a: {**a, "totals": [{"type": "subtotal", "amount": 1}, {"type": "total", "amount": 1}]}), 48000, TERMS["digest"], False),
    ("completed for another checkout", _on("complete_checkout", lambda a: {**a, "id": "chk_other"}), 48000, TERMS["digest"], False),
    ("completed in another currency", _on("complete_checkout", lambda a: {**a, "currency": "EUR"}), 48000, TERMS["digest"], False),
    ("completed with no lines", _on("complete_checkout", lambda a: {**a, "line_items": []}), 48000, TERMS["digest"], False),
    ("order of another checkout", _on("complete_checkout", lambda a: {**a, "order": {**a["order"], "checkout_id": "chk_other"}}), 48000, TERMS["digest"], False),
    ("order not placed", _on("complete_checkout", lambda a: {k: v for k, v in a.items() if k != "order"}), 48000, TERMS["digest"], False),
    ("completed link changed", _on("complete_checkout", _link(deal_id="deal-other")), 48000, TERMS["digest"], False),
]


@pytest.mark.parametrize("name,tamper,agreed,digest,before_payment", CASES, ids=[c[0] for c in CASES])
def test_buy_refuses_what_differs_from_the_agreement(store, name, tamper, agreed, digest, before_payment):
    with pytest.raises(shopper.CheckoutRefused):
        shopper.buy(_direct(store, tamper), _offer(store), 2, CARD, agreed, digest, merchant_keys=[store.records.jwk()], read=_read(store))
    if before_payment:  # found before the order: no order, and the checkout is cancelled
        assert not store._orders
        assert all(c["status"] == "canceled" for c in store._checkouts.values())
