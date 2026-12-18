# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2011 part 3b, a negotiated price on the UCP checkout (design note 3.1): the seller issues a single-use code when
it agrees to a counter-offer, the buyer's checkout carries it, and the total must be the agreed total: any other total is refused,
by the seller's code rules and again by the buyer's check of the seller's answer."""
from __future__ import annotations

import copy
import uuid

import pytest

from ucp import catalog, checkout, shopper
from test_ucp_checkout import CARD, ME, META, OTHER, PAY, TERMS, _complete, _direct, _offer, _on

DEAL = "deal-0123456789abcdef"
AGREED = 20000  # a counter-offer on the list price of 24000


@pytest.fixture()
def store():
    return checkout.Store(catalog.catalogs()["alder"], TERMS)


def _agreement(store, agreed=AGREED, qty=1, deal=DEAL, caller=ME):
    return shopper.Agreement(store.issue_code(caller, "badges-200", qty, agreed, deal), deal)


def _buy(store, ag, qty=1, agreed=AGREED, call=None, caller=ME):
    return shopper.buy(call or _direct(store, caller=caller), _offer(store), qty, CARD, agreed, TERMS["digest"], agreement=ag)


def test_the_order_is_placed_at_the_agreed_total_under_the_agreed_deal(store):
    ag = _agreement(store)
    p = _buy(store, ag)
    assert p.total_cents == AGREED and p.deal_id == DEAL
    order = store.get_order({"meta": META, "id": p.order_id}, ME)
    assert order["totals"] == [{"type": "subtotal", "amount": 24000},
                               {"type": "discount", "display_text": "Agreed price", "amount": -4000}, {"type": "total", "amount": AGREED}]
    assert order[checkout.CAP_EVIDENCE]["deal_id"] == DEAL
    assert store.record_text(DEAL, ME) is not None and store.record_text(DEAL, OTHER) is None


def test_the_buyer_checks_the_order_and_its_record_after_an_agreed_price(store):
    ag = _agreement(store)
    p = _buy(store, ag)
    call = _direct(store)
    got = shopper.check_order(call, lambda uri: store.record_text(uri.split("/")[-1][:-5], ME), p, _offer(store), 1, CARD, [], ag)
    assert [x for x in got.problems if "signed by the seller" not in x] == []  # this store has no key to sign with


def test_an_agreed_total_equal_to_the_list_price_needs_no_discount_line(store):
    ag = _agreement(store, agreed=24000)
    assert _buy(store, ag, agreed=24000).total_cents == 24000


def test_a_code_works_for_one_checkout_only(store):
    ag = _agreement(store)
    _buy(store, ag)
    with pytest.raises(shopper.CheckoutRefused):  # the second use: the seller prices at the list and says the code is used
        _buy(store, ag)
    c = store.create_checkout({"meta": META, "checkout": {"currency": "USD", "line_items": [{"item": {"id": "badges-200"}, "quantity": 1}],
                                                           checkout.CAP_EVIDENCE: {"buyer_card": copy.deepcopy(CARD)},
                                                           "discounts": {"codes": [ag.code]}}}, ME)
    assert c["totals"][-1]["amount"] == 24000 and c["messages"][0]["code"] == "discount_code_used"


def test_a_retry_of_the_same_create_gets_the_same_checkout_and_does_not_spend_another_code(store):
    ag = _agreement(store)
    req = {"meta": {**META, "idempotency-key": str(uuid.uuid4())},
           "checkout": {"currency": "USD", "line_items": [{"item": {"id": "badges-200"}, "quantity": 1}],
                        checkout.CAP_EVIDENCE: {"buyer_card": copy.deepcopy(CARD)}, "discounts": {"codes": [ag.code]}}}
    first, again = store.create_checkout(req, ME), store.create_checkout(copy.deepcopy(req), ME)
    assert first == again and first["totals"][-1]["amount"] == AGREED and "messages" not in first


@pytest.mark.parametrize("what,kw", [("another key", {"caller": OTHER}), ("another quantity", {"qty": 2})])
def test_a_code_is_bound_to_its_buyer_key_and_quantity(store, what, kw):
    ag = _agreement(store)
    with pytest.raises(shopper.CheckoutRefused):
        _buy(store, ag, **kw, agreed=AGREED * kw.get("qty", 1))


def test_a_code_the_seller_never_issued_is_refused(store):
    with pytest.raises(shopper.CheckoutRefused):
        _buy(store, shopper.Agreement("AGREED-0000000000000000", DEAL))


def test_a_code_without_the_evidence_link_is_not_applied(store):
    ag = _agreement(store)
    c = store.create_checkout({"meta": META, "checkout": {"currency": "USD", "line_items": [{"item": {"id": "badges-200"}, "quantity": 1}],
                                                           "discounts": {"codes": [ag.code]}}}, ME)
    assert c["totals"][-1]["amount"] == 24000 and c["messages"][0]["code"] == "discount_code_not_applicable"


@pytest.mark.parametrize("args,why", [
    (("badges-200", 1, 0, DEAL), "above 0"), (("badges-200", 1, 24001, DEAL), "at most the list total"),
    (("badges-200", 1, True, DEAL), "above 0"), (("nope", 1, 100, DEAL), "no item"), (("badges-200", 0, 100, DEAL), "quantity"),
    (("badges-200", 1, 100, "deal-xyz"), "deal id")])
def test_the_seller_issues_no_code_for_a_total_it_would_not_honour(store, args, why):
    with pytest.raises(checkout.CheckoutError, match=why):
        store.issue_code(ME, *args)


def test_a_deal_has_one_code(store):
    _agreement(store)
    with pytest.raises(checkout.CheckoutError, match="already"):
        _agreement(store)


@pytest.mark.parametrize("disc", [{"codes": []}, {"codes": ["a", "b"]}, {"codes": [3]}, {"codes": ["a"], "x": 1}, "AGREED-1"])
def test_a_malformed_discounts_object_is_refused(store, disc):
    with pytest.raises(checkout.CheckoutError):
        store.create_checkout({"meta": META, "checkout": {"currency": "USD", "line_items": [{"item": {"id": "badges-200"}, "quantity": 1}],
                                                           checkout.CAP_EVIDENCE: {"buyer_card": copy.deepcopy(CARD)}, "discounts": disc}}, ME)


# -- a seller that answers another total than the agreed one: the buyer refuses before it pays ----------------------------------

def _totals(subtotal=24000, discount=-4000, total=AGREED):
    t = [{"type": "subtotal", "amount": subtotal}]
    if discount is not None:
        t.append({"type": "discount", "display_text": "Agreed price", "amount": discount})
    return t + [{"type": "total", "amount": total}]


DEVIATIONS = [
    ("a higher total", _on("create_checkout", lambda a: {**a, "totals": _totals(discount=-3000, total=21000)})),
    ("a lower total", _on("create_checkout", lambda a: {**a, "totals": _totals(discount=-5000, total=19000)})),
    ("the list price, the code ignored", _on("create_checkout", lambda a: {**a, "totals": _totals(discount=None, total=24000)})),
    ("a total that does not add up", _on("create_checkout", lambda a: {**a, "totals": _totals(total=20001)})),
    ("a positive discount", _on("create_checkout", lambda a: {**a, "totals": _totals(discount=4000, total=28000)})),
    ("a fee on top", _on("create_checkout", lambda a: {**a, "totals": _totals() + [{"type": "fee", "amount": 100}]})),
    ("another deal id", _on("create_checkout", lambda a: {**a, checkout.CAP_EVIDENCE: {**a[checkout.CAP_EVIDENCE],
                                                                                        "deal_id": "deal-ffffffffffffffff"}})),
    ("the code not shown as applied", _on("create_checkout", lambda a: {**a, "discounts": {"codes": [a["discounts"]["codes"][0]]}})),
    ("another code applied", _on("create_checkout", lambda a: {**a, "discounts": {"codes": [a["discounts"]["codes"][0]],
                                                                                  "applied": [{"code": "OTHER"}]}})),
    ("a different total on completion", _on("complete_checkout", lambda a: {**a, "totals": _totals(discount=-3000, total=21000)})),
]


@pytest.mark.parametrize("name,tamper", DEVIATIONS, ids=[d[0] for d in DEVIATIONS])
def test_the_buyer_refuses_any_total_but_the_agreed_one(store, name, tamper):
    ag = _agreement(store)
    with pytest.raises((shopper.CheckoutRefused, shopper.OrderUnknown)):
        _buy(store, ag, call=_direct(store, tamper))


def test_the_buyer_refuses_a_checkout_at_the_list_price_when_a_price_was_agreed(store):
    """The seller prices the checkout at the list (no code applied): the buyer holds it to the agreed total and places no order."""
    ag = shopper.Agreement("AGREED-0000000000000000", DEAL)
    with pytest.raises(shopper.CheckoutRefused):
        _buy(store, ag)
    assert not store._orders


def test_without_an_agreement_a_discounted_checkout_is_refused(store):
    """A listed-price purchase accepts no discount line: a seller that cuts the price on its own is not what the buyer agreed."""
    ag = _agreement(store)
    with pytest.raises(shopper.CheckoutRefused):
        shopper.buy(_direct(store, _on("create_checkout", lambda a: {**a, "totals": _totals()})), _offer(store), 1, CARD, 24000, TERMS["digest"])
    assert ag.code in store._codes


def test_the_profile_advertises_the_discount_extension_a_code_needs():
    caps = checkout.capabilities()
    assert checkout.CAP_DISCOUNT in caps and caps[checkout.CAP_DISCOUNT][0]["extends"] == checkout.CAP_CHECKOUT


from ucp import ucp_validate  # noqa: E402


@pytest.mark.skipif(ucp_validate.available() is not None, reason=str(ucp_validate.available()))
def test_the_checkout_with_an_agreed_price_is_valid_under_the_release_schema(store):
    ag = _agreement(store)
    c = store.create_checkout({"meta": META, "checkout": {"currency": "USD", "line_items": [{"item": {"id": "badges-200"}, "quantity": 1}],
                                                           checkout.CAP_EVIDENCE: {"buyer_card": copy.deepcopy(CARD)},
                                                           "discounts": {"codes": [ag.code]}}}, ME)
    ok, said = ucp_validate.validate_response(c)
    assert ok, said
