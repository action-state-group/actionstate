# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2011 part 3b, a negotiated price on the UCP checkout (design note 3.1): the seller issues a single-use code when
it agrees to a counter-offer, the buyer's checkout carries it, and the total must be the agreed total: any other total is refused,
by the seller's code rules and again by the buyer's check of the seller's answer."""
from __future__ import annotations

import copy
import json
import uuid

import pytest

import threading

from ucp import ap2, catalog, checkout, profile, shopper
from test_ucp_checkout import CARD, COMMITMENT, ME, META, OTHER, PAY, TERMS, _complete, _direct, _offer, _on, _profile, _read

DEAL = "deal-0123456789abcdef"
AGREED = 20000  # a counter-offer on the list price of 24000


@pytest.fixture()
def store():
    return checkout.Store(catalog.catalogs()["alder"], COMMITMENT)


def _agreement(store, agreed=AGREED, qty=1, deal=DEAL, caller=ME):
    return shopper.Agreement(store.issue_code(caller, "badges-200", qty, agreed, deal), deal)


def _buy(store, ag, qty=1, agreed=AGREED, call=None, caller=ME):
    return shopper.buy(call or _direct(store, caller=caller), _offer(store), qty, CARD, agreed, TERMS["digest"], agreement=ag,
                       merchant_keys=[store.records.jwk()], read=_read(store))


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
    got = shopper.check_order(call, _read(store), p, _offer(store), 1, CARD, [store.records.jwk()], ag)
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
    first = _agreement(store)
    assert _agreement(store).code == first.code  # the same agreement again: the same unused code
    with pytest.raises(checkout.CheckoutError, match="already"):
        _agreement(store, agreed=AGREED - 1)
    _buy(store, first)
    with pytest.raises(checkout.CheckoutError, match="already"):
        _agreement(store)  # once spent, the deal has its checkout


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
        shopper.buy(_direct(store, _on("create_checkout", lambda a: {**a, "totals": _totals()})), _offer(store), 1, CARD, 24000, TERMS["digest"], merchant_keys=[store.records.jwk()], read=_read(store))
    assert store._codes._mem[ag.code]["checkout"] is None  # the refused request spent nothing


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


# -- review findings (Codex on d29e1f91) -------------------------------------------------------------------------------------------

def _req(code, key=None, platform_keys=None):
    m = {**META, "idempotency-key": key or str(uuid.uuid4())}
    if platform_keys:
        m = {"ucp-agent": {**m["ucp-agent"], "keys": platform_keys}, "idempotency-key": m["idempotency-key"]}
    return {"meta": m, "checkout": {"currency": "USD", "line_items": [{"item": {"id": "badges-200"}, "quantity": 1}],
                                    checkout.CAP_EVIDENCE: {"buyer_card": copy.deepcopy(CARD)}, "discounts": {"codes": [code]}}}


def test_one_key_sent_at_the_same_moment_opens_one_checkout(store):
    ag = _agreement(store)
    req = _req(ag.code)
    got, gate = [], threading.Barrier(8)

    def go():
        gate.wait()
        got.append(store.create_checkout(copy.deepcopy(req), ME))
    ts = [threading.Thread(target=go) for _ in range(8)]
    [t.start() for t in ts]
    [t.join() for t in ts]
    assert len({c["id"] for c in got}) == 1 and all(c["totals"][-1]["amount"] == AGREED for c in got) and len(store._checkouts) == 1


def test_the_idempotency_key_is_held_to_the_platform_keys_of_the_request(store):
    ag = _agreement(store)
    key = str(uuid.uuid4())
    ja, jb = shopper.Platform(ap2.new_key(), "a").jwk, shopper.Platform(ap2.new_key(), "b").jwk
    store.create_checkout(_req(ag.code, key, [ja]), ME)
    got = store.create_checkout(_req(ag.code, key, [jb]), ME)
    assert got["messages"][0]["code"] == "idempotency_conflict"


def test_the_applied_discount_states_its_amount_as_the_extension_requires(store):
    ag = _agreement(store)
    c = store.create_checkout(_req(ag.code), ME)
    assert c["discounts"]["applied"] == [{"code": ag.code, "title": "Agreed price", "amount": 4000}]


@pytest.mark.parametrize("bad", [True, 1.0, 0, -5])
def test_the_agreed_total_is_a_whole_number_of_cents(store, bad):
    ag = shopper.Agreement("AGREED-0000000000000000", DEAL)
    with pytest.raises(shopper.CheckoutRefused, match="whole number"):
        _buy(store, ag, agreed=bad)


APPLIED = [
    ("a stray member", lambda a: [*a, "x"]), ("a second discount", lambda a: [*a, {"code": "Y", "title": "t", "amount": 1}]),
    ("another amount", lambda a: [{**a[0], "amount": 4001}]), ("a bool amount", lambda a: [{**a[0], "amount": True}]),
    ("no title", lambda a: [{k: v for k, v in a[0].items() if k != "title"}]), ("none applied", lambda a: [])]


@pytest.mark.parametrize("name,fix", APPLIED, ids=[x[0] for x in APPLIED])
def test_the_buyer_refuses_an_applied_list_that_is_not_exactly_the_agreed_code_and_difference(store, name, fix):
    ag = _agreement(store)
    tamper = _on("create_checkout", lambda a: {**a, "discounts": {**a["discounts"], "applied": fix(a["discounts"]["applied"])}})
    with pytest.raises(shopper.CheckoutRefused):
        _buy(store, ag, call=_direct(store, tamper))


def test_the_buyer_refuses_a_discount_line_that_is_not_the_applied_amount(store):
    ag = _agreement(store)
    tamper = _on("create_checkout", lambda a: {**a, "totals": [{"type": "subtotal", "amount": 24000},
                                                              {"type": "discount", "amount": -3000}, {"type": "discount", "amount": -1000},
                                                              {"type": "total", "amount": AGREED}]})
    with pytest.raises(shopper.CheckoutRefused):
        _buy(store, ag, call=_direct(store, tamper))


def _alter(st, name):
    """The record served under ``name`` is changed after the order named it."""
    deal_id, text = st._served[name]
    st._served[name] = (deal_id, json.dumps({**json.loads(text), "timestamp": "2000-01-01T00:00:00Z"}))


def _signed_world(agreed=AGREED):
    key, kid = ap2.new_key(), "alder-ap2"
    st = checkout.Store(catalog.catalogs()["alder"], COMMITMENT, signing=(key, kid), require_mandate=True)
    ag = _agreement(st, agreed=agreed)
    plat = shopper.Platform(ap2.new_key(), "buyer-platform")
    p = shopper.buy(_direct(st), _offer(st), 1, CARD, agreed, TERMS["digest"], plat, [st.merchant_jwk, st.records.jwk()], approved=True, agreement=ag, read=_read(st))

    def ard_get(path):
        if path == profile.WELL_KNOWN:
            return _profile(st)
        text = st.record_text(path[len("/records/"):-len(".json")], ME)
        if text is None:
            raise RuntimeError("no such page")
        return text
    return st, ag, p, ard_get


def test_the_order_and_its_signed_record_match_an_agreed_price():
    st, ag, p, ard_get = _signed_world()
    got = shopper.check_order(_direct(st), ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert got.ok, got.problems


def test_check_order_reports_an_agreement_that_is_not_the_one_the_order_was_placed_under():
    st, ag, p, ard_get = _signed_world()
    other = shopper.Agreement(ag.code, "deal-fedcba9876543210")
    got = shopper.check_order(_direct(st), ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], other)
    assert any("agreed price" in x for x in got.problems)


def test_check_order_reports_an_order_whose_discount_or_subtotal_was_changed():
    st, ag, p, ard_get = _signed_world()

    def fix(a):
        a["totals"] = [{"type": "subtotal", "amount": 25000}, {"type": "discount", "amount": -5000}, {"type": "total", "amount": AGREED}]
        return a
    got = shopper.check_order(_direct(st, _on("get_order", fix)), ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert any("agreed price" in x for x in got.problems)


def test_check_order_reports_an_order_placed_under_another_code():
    st, ag, p, ard_get = _signed_world()
    other = shopper.Agreement("AGREED-FFFFFFFFFFFFFFFF", ag.deal_id)
    got = shopper.check_order(_direct(st), ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], other)
    assert any("code" in x for x in got.problems)


def test_a_bad_agreed_total_is_refused_before_the_code_is_spent(store):
    ag = _agreement(store)
    with pytest.raises(shopper.CheckoutRefused):
        _buy(store, ag, agreed=True)
    assert _buy(store, ag).total_cents == AGREED  # the same code still works


def test_the_sellers_record_route_serves_an_offer_stage_deal_id():
    import seller_mcp
    assert seller_mcp.RECORD_PATH.fullmatch("/records/deal-0123456789abcdef.json")
    assert seller_mcp.RECORD_PATH.fullmatch("/records/deal-8040eb0a9674.json")
    assert not seller_mcp.RECORD_PATH.fullmatch("/records/deal-xyz.json")


def test_check_order_reports_a_checkout_of_another_deal_returned_for_this_one():
    st, ag, p, ard_get = _signed_world()

    def other(a):
        a[checkout.CAP_EVIDENCE] = {**a[checkout.CAP_EVIDENCE], "deal_id": "deal-ffffffffffffffff"}
        return a
    got = shopper.check_order(_direct(st, _on("get_checkout", other)), ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert any("agreed price's code" in x for x in got.problems)


@pytest.mark.parametrize("name,fix", APPLIED, ids=[x[0] for x in APPLIED])
def test_check_order_holds_the_checkout_to_the_exact_applied_discount(name, fix):
    st, ag, p, ard_get = _signed_world()
    tamper = _on("get_checkout", lambda a: {**a, "discounts": {**a["discounts"], "applied": fix(a["discounts"]["applied"])}})
    got = shopper.check_order(_direct(st, tamper), ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert any("agreed price's code" in x for x in got.problems)


CHECKOUT_TAMPERS = [
    ("the checkout id", lambda a: {**a, "id": "chk_ffffffffffff"}),
    ("not completed", lambda a: {**a, "status": "ready_for_complete"}),
    ("another order id", lambda a: {**a, "order": {**a["order"], "id": "ord_ffffffffffff"}}),
    ("another order checkout", lambda a: {**a, "order": {**a["order"], "checkout_id": "chk_ffffffffffff"}}),
    ("no order", lambda a: {k: v for k, v in a.items() if k != "order"}),
    ("another currency", lambda a: {**a, "currency": "EUR"}),
    ("another total", lambda a: {**a, "totals": [{"type": "subtotal", "amount": 24000}, {"type": "discount", "amount": -3000},
                                                {"type": "total", "amount": 21000}]}),
    ("another deal id", lambda a: {**a, checkout.CAP_EVIDENCE: {**a[checkout.CAP_EVIDENCE], "deal_id": "deal-ffffffffffffffff"}}),
    ("another submitted code", lambda a: {**a, "discounts": {**a["discounts"], "codes": ["AGREED-FFFFFFFFFFFFFFFF"]}}),
    ("another applied code", lambda a: {**a, "discounts": {**a["discounts"], "applied": [{**a["discounts"]["applied"][0], "code": "X"}]}}),
    ("another line quantity", lambda a: {**a, "line_items": [{**a["line_items"][0], "quantity": 2}]}),
]


@pytest.mark.parametrize("name,fix", CHECKOUT_TAMPERS, ids=[x[0] for x in CHECKOUT_TAMPERS])
def test_check_order_holds_the_returned_checkout_to_each_comparison_alone(name, fix):
    st, ag, p, ard_get = _signed_world()
    got = shopper.check_order(_direct(st, _on("get_checkout", fix)), ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert any("agreed price's code" in x for x in got.problems), name


def test_an_agreed_order_whose_checkout_the_seller_cannot_answer_is_no_answer_and_keeps_findings():
    st, ag, p, ard_get = _signed_world()

    def unavailable(out):
        return {"ucp": {"version": out["ucp"]["version"], "status": "error"}, "messages": [{"type": "error", "code": "unavailable"}]}
    got = shopper.check_order(_direct(st, _on("get_checkout", unavailable)), ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert got.unchecked and "agreed price's code" not in " ".join(got.problems)


def test_an_unavailable_checkout_does_not_stop_the_other_checks_and_a_swapped_record_is_still_found():
    st, ag, p, ard_get = _signed_world()
    _alter(st, p.deal_id)

    def unavailable(out):
        return {"ucp": {"version": out["ucp"]["version"], "status": "error"}, "messages": [{"type": "error", "code": "unavailable"}]}
    got = shopper.check_order(_direct(st, _on("get_checkout", unavailable)), ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert not got.ok and not got.unchecked and any("record" in x for x in got.problems)


def test_contradictory_totals_are_a_finding_not_a_failure_to_read():
    st, ag, p, ard_get = _signed_world()

    def fix(o):
        return {**o, "totals": [*o["totals"][:-1], {**o["totals"][-1], "amount": o["totals"][-1]["amount"] + 1}]}
    got = shopper.check_order(_direct(st, _on("get_order", fix)), ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert not got.ok and not got.unchecked


@pytest.mark.parametrize("line", ["li_other", None])
def test_the_reread_checkout_must_keep_the_line_of_the_one_completed(line):
    st, ag, p, ard_get = _signed_world()

    def fix(c):
        li = {k: v for k, v in c["line_items"][0].items() if k != "id"}
        return {**c, "line_items": [{**li, "id": line} if line else li]}
    got = shopper.check_order(_direct(st, _on("get_checkout", fix)), ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert not got.ok and not got.unchecked and any("line is not the one" in x for x in got.problems)


def test_a_checkout_that_times_out_skips_only_that_check_and_the_swapped_record_is_found():
    st, ag, p, ard_get = _signed_world()
    _alter(st, p.deal_id)
    direct = _direct(st)

    def flaky(tool, args):
        if tool == "get_checkout":
            raise TimeoutError("timed out")
        return direct(tool, args)
    got = shopper.check_order(flaky, ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert not got.ok and not got.unchecked and any("record" in x for x in got.problems)


def test_an_answer_with_no_status_and_an_events_member_that_is_null_are_findings():
    st, ag, p, ard_get = _signed_world()
    nostatus = shopper.check_order(lambda t, a: {"id": "x"}, ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert not nostatus.ok and not nostatus.unchecked
    st.deliver(p.order_id)
    direct = _direct(st)

    def null_events(tool, args):
        out = direct(tool, args)
        return {**out, "fulfillment": {"events": None}} if tool == "get_order" else out
    got = shopper.check_order(null_events, ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert not got.ok and any("delivery" in x for x in got.problems)


@pytest.mark.parametrize("messages,finding", [([{"code": "not_found"}, {"code": "info"}], True), ([{"code": "not_found"}] * 2, True),
                                              (1, False), ([{"code": "unavailable"}], False)])
def test_only_a_not_found_among_the_error_messages_is_the_seller_saying_it_has_no_order(messages, finding):
    st, ag, p, ard_get = _signed_world()
    err = {"ucp": {"version": "2026-08-25", "status": "error"}, "messages": messages}
    got = shopper.check_order(lambda t, a: err, ard_get, p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()], ag)
    assert (not got.unchecked) == finding and not got.ok


def test_a_checkout_error_with_malformed_messages_skips_only_its_check():
    st, ag, p, ard_get = _signed_world()
    direct = _direct(st)
    _alter(st, p.deal_id)
    err = {"ucp": {"version": "2026-08-25", "status": "error"}, "messages": 1}
    got = shopper.check_order(lambda t, a: err if t == "get_checkout" else direct(t, a), ard_get, p, _offer(st), 1, CARD,
                              [st.merchant_jwk, st.records.jwk()], ag)
    assert not got.ok and not got.unchecked and any("record" in x for x in got.problems)


def test_a_checkout_read_again_that_is_not_the_one_completed_is_reported(store):
    ag = _agreement(store)
    p = _buy(store, ag)
    call = _direct(store)

    def altered(tool, args):
        out = call(tool, args)
        if tool == "get_checkout":
            out["links"] = [{"type": "terms_of_service", "url": "https://elsewhere.invalid"}]
        return out
    got = shopper.check_order(altered, _read(store), p, _offer(store), 1, CARD, [store.records.jwk()], ag)
    assert any("placed with" in x for x in got.problems)
