# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2011: the buyer's UCP purchase end to end through the injected callables the demo tools use, over real signed
endpoints on 127.0.0.1: find, approve, buy, check the order; no yes, no mandate and no order; every line says demo and simulated."""
from __future__ import annotations

import hashlib
import json

import pytest

import feeds
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

import seller_mcp
from ucp import checkout, demo, signed

BUYER = Ed25519PrivateKey.from_private_bytes(bytes([5]) * 32)
CARD = {"form": "standard_history/6", "digest_alg": "SHA-256", "digest": "b" * 64, "expected_pin": "a" * 64,
        "uri": "https://buyer.example/evidence"}
COMMIT = {"alder": b'{"seller": "alder"}', "kestrel": b'{"seller": "kestrel"}'}


@pytest.fixture()
def world(tmp_path):
    eps = {n: seller_mcp.SellerEndpoint(tmp_path, n, origin_get=lambda p, n=n: COMMIT[n] if p == f"/commitments/{n}.json" else None,
                                        terms_origin=f"https://{n}.example").start() for n in COMMIT}
    asked = []
    yield eps, asked
    for e in eps.values():
        e.close()


def _demo(eps, asked, yes=True, terms=True):
    def approve(text):
        asked.append(text)
        return yes
    return demo.Demo({n: e.url for n, e in eps.items()}, BUYER, lambda: dict(CARD), approve,
                     lambda seller: demo.terms_digest_of(COMMIT[seller]) if terms else None)


def test_find_lists_each_sellers_own_price_cheapest_first(world):
    eps, asked = world
    got = _demo(eps, asked).find("badges", {"alder": "Aldermoss Badge Works", "kestrel": "Kestrelwick Badge Works"})
    assert [(f.offer.seller, f.offer.amount_cents, f.label) for f in got] == [
        ("kestrel", 20000, "Kestrelwick Badge Works"), ("alder", 24000, "Aldermoss Badge Works")]


def test_a_yes_buys_and_the_order_and_its_record_match(world):
    eps, asked = world
    d = _demo(eps, asked)
    f = d.find("badges")[0]
    got = d.buy(f, 2)
    assert got.purchase.total_cents == 40000 and got.order.ok
    assert len(asked) == 1 and "$400.00" in asked[0] and "simulated" in asked[0]
    assert "$400.00" in got.lines[0] and "matches this purchase" in got.lines[1]
    assert all("demo sellers" in x and "simulated" in x for x in got.lines[1:])


def test_no_yes_means_no_mandate_and_no_order(world):
    eps, asked = world
    d = _demo(eps, asked, yes=False)
    with pytest.raises(demo.Refused, match="Not approved"):
        d.buy(d.find("badges")[0], 1)
    assert not eps["kestrel"].checkout._orders and not eps["alder"].checkout._orders


@pytest.mark.parametrize("answer", [None, "yes", 1, "True"])
def test_only_a_true_answer_approves(world, answer):
    eps, asked = world
    d = demo.Demo({n: e.url for n, e in eps.items()}, BUYER, lambda: dict(CARD), lambda t: answer,
                  lambda s: demo.terms_digest_of(COMMIT[s]))
    with pytest.raises(demo.Refused):
        d.buy(d.find("badges")[0], 1)
    assert not eps["kestrel"].checkout._orders


def test_terms_not_read_through_ard_refuse_before_asking(world):
    eps, asked = world
    d = _demo(eps, asked, terms=False)
    with pytest.raises(demo.Refused, match="signed terms"):
        d.buy(d.find("badges")[0], 1)
    assert asked == []


def test_terms_that_are_not_the_ones_read_refuse_the_checkout(world):
    eps, asked = world
    d = demo.Demo({n: e.url for n, e in eps.items()}, BUYER, lambda: dict(CARD), lambda t: True,
                  lambda s: hashlib.sha256(b"other").hexdigest())
    with pytest.raises(demo.Refused, match="not what you agreed"):
        d.buy(d.find("badges")[0], 1)
    assert not eps["kestrel"].checkout._orders


@pytest.mark.parametrize("q", [0, -1, 1001, True, "2", 2.0])
def test_a_quantity_is_a_whole_number_in_range(world, q):
    eps, asked = world
    d = _demo(eps, asked)
    with pytest.raises(demo.Refused, match="quantity|Quantity"):
        d.buy(d.find("badges")[0], q)
    assert asked == []


def test_a_seller_without_a_ucp_profile_is_left_out(world, tmp_path):
    eps, asked = world
    plain = seller_mcp.SellerEndpoint(tmp_path / "p", "nobody", ucp=None).start()
    try:
        d = demo.Demo({**{n: e.url for n, e in eps.items()}, "nobody": plain.url}, BUYER, lambda: dict(CARD), lambda t: True,
                      lambda s: None)
        assert d.sellers() == ["alder", "kestrel"]
    finally:
        plain.close()


def test_money_is_written_in_dollars_and_cents():
    assert [feeds.dollars(c) for c in (5, 100, 24000, 123456)] == ["$0.05", "$1.00", "$240.00", "$1,234.56"]


def test_a_seller_with_a_profile_but_no_keys_or_no_ap2_is_left_out(world):
    eps, asked = world
    d = _demo(eps, asked)
    full = d._profile("kestrel")
    d._profiles["alder"] = {k: v for k, v in d._profile("alder").items() if k != "keys"}
    assert d.sellers() == ["kestrel"]
    no_ap2 = {**full, "ucp": {**full["ucp"], "capabilities": {k: v for k, v in full["ucp"]["capabilities"].items()
                                                              if k != "dev.ucp.common.payment.ap2_mandate"}}}
    d._profiles["kestrel"] = no_ap2
    assert d.sellers() == []


def test_the_card_pointer_is_read_once_per_purchase(world):
    eps, asked = world
    reads = []
    d = demo.Demo({n: e.url for n, e in eps.items()}, BUYER, lambda: reads.append(1) or dict(CARD), lambda t: True,
                  lambda s: demo.terms_digest_of(COMMIT[s]))
    d.buy(d.find("badges")[0], 1)
    assert len(reads) == 1


def test_a_card_with_no_public_address_is_not_pointed_to_and_the_answer_says_so(world):
    eps, asked = world
    urn = {**CARD, "uri": "urn:ard:maya:history-card"}
    d = demo.Demo({n: e.url for n, e in eps.items()}, BUYER, lambda: dict(urn), lambda t: True,
                  lambda s: demo.terms_digest_of(COMMIT[s]))
    got = d.buy(d.find("badges")[0], 1)
    assert got.order.ok, got.order.problems
    assert "no public https address" in got.lines[1]
    held = d.endpoints and eps[got.purchase.seller].checkout
    assert "buyer_card" not in held._completed[got.purchase.checkout_id][demo.shopper.EVIDENCE]


def test_a_card_with_an_https_address_is_pointed_to(world):
    eps, asked = world
    got = _demo(eps, asked).buy(_demo(eps, asked).find("badges")[0], 1)
    held = eps[got.purchase.seller].checkout._completed[got.purchase.checkout_id][demo.shopper.EVIDENCE]
    assert held["buyer_card"] == CARD and "no public https address" not in got.lines[1]


@pytest.mark.parametrize("how", ["finding", "raises"])
def test_a_failed_order_check_does_not_claim_the_link_is_right(world, monkeypatch, how):
    eps, asked = world
    d = _demo(eps, asked)
    f = d.find("badges")[0]
    if how == "finding":
        monkeypatch.setattr(demo.shopper, "check_order", lambda call, ard, p, *a: demo.shopper.OrderCheck(p.order_id, ("the record's total is not this purchase's",)))
    else:
        def boom(*a):
            raise RuntimeError("down")
        monkeypatch.setattr(demo.shopper, "check_order", boom)
    got = d.buy(f, 1)
    assert not got.order.ok and "demo sellers" in got.lines[1]
    # a finding accuses the record; a check that could not be made (the seller did not answer) accuses no one
    assert ("does NOT match" in got.lines[1]) == (how == "finding")
    assert ("could not be checked (RuntimeError: down)" in got.lines[1]) == (how == "raises")
    assert "matches this purchase" not in " ".join(got.lines)


def test_an_endpoint_that_fails_before_an_order_says_nothing_was_ordered(world):
    eps, asked = world
    d = _demo(eps, asked)
    f = d.find("badges")[0]
    eps[f.offer.seller].close()
    with pytest.raises(demo.Refused, match="nothing was ordered"):
        d.buy(f, 1)


def test_an_answer_lost_after_the_order_was_asked_for_says_it_may_exist(world, monkeypatch):
    eps, asked = world
    d = _demo(eps, asked)
    f = d.find("badges")[0]
    from ucp import client

    real = client.signed_caller

    def flaky(url, private):
        call = real(url, private)

        def go(tool, args):
            if tool == "complete_checkout":
                raise ConnectionError("lost")
            return call(tool, args)
        return go
    monkeypatch.setattr(client, "signed_caller", flaky)
    with pytest.raises(demo.Refused, match="may have been placed") as caught:
        d.buy(f, 1)
    assert caught.value.order_unknown is True


def test_a_seller_closed_while_the_dialog_was_open_is_not_ordered_from(world):
    eps, asked = world
    state = {"open": True}

    def approve(text):
        asked.append(text)
        state["open"] = False  # the seller's window closes while the person decides
        return True
    d = demo.Demo({n: e.url for n, e in eps.items()}, BUYER, lambda: dict(CARD), approve,
                  lambda s: demo.terms_digest_of(COMMIT[s]), reachable=lambda seller: state["open"])
    with pytest.raises(demo.Refused, match="window is not running"):
        d.buy(d.find("badges")[0], 1)
    assert asked and not eps["kestrel"].checkout._orders


def test_the_approval_names_the_item_and_the_amount_that_are_then_ordered(world):
    """evidencebook#2011 group 2: the checkout total, the signed commitment the order links and Maya's approval show the same item and amount."""
    eps, asked = world
    d = _demo(eps, asked)
    f = d.find("badges")[0]
    got = d.buy(f, 2)
    done = next(c for c in eps["kestrel"].checkout._checkouts.values() if c["status"] == "completed")
    total = next(t["amount"] for t in done["totals"] if t["type"] == "total")
    assert f.offer.title in asked[0] and feeds.dollars(total) in asked[0] and total == got.purchase.total_cents == 40000
    assert done["line_items"][0]["item"]["title"] == f.offer.title


def test_a_change_to_the_amount_the_commitment_or_the_approval_stops_the_payment(world):
    eps, asked = world
    # the seller's price moved after the person was shown the listing: the checkout total is not the approved amount
    d = _demo(eps, asked)
    f = d.find("badges")[0]
    product = next(p for p in eps["kestrel"].checkout.catalog._products if p["id"] == f.offer.product_id)
    product["price_cents"] += 100
    with pytest.raises(demo.Refused):
        d.buy(f, 2)
    assert not eps["kestrel"].checkout._orders
    product["price_cents"] -= 100
    # the signed commitment the buyer read is not the one the seller's checkout links
    d2 = demo.Demo({n: e.url for n, e in eps.items()}, BUYER, lambda: dict(CARD), lambda t: True, lambda s: "0" * 64)
    with pytest.raises(demo.Refused):
        d2.buy(f, 2)
    assert not eps["kestrel"].checkout._orders
    # no yes, no payment
    d3 = _demo(eps, asked, yes=False)
    with pytest.raises(demo.Refused):
        d3.buy(f, 2)
    assert not eps["kestrel"].checkout._orders


def test_the_seller_keeps_the_signatures_of_the_requests_that_placed_the_order(world, tmp_path):
    eps, asked = world
    d = _demo(eps, asked)
    f = d.find("badges")[0]
    got = d.buy(f, 1)
    kept = checkout.signatures_path(tmp_path, f.offer.seller) / f"{got.purchase.order_id}.json"
    requests = json.loads(kept.read_text())["requests"]
    assert [r["tool"] for r in requests] == ["create_checkout", "complete_checkout"]
    assert [signed.check(r) for r in requests] == ["good", "good"]
    assert "body" in requests[0] and "body" not in requests[1]
