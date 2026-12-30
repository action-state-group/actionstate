# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2030 part 2, scenario B on the dollar run: the seller that agrees a counter-offer issues a single-use code for the
agreed price (the seller's window and its UCP endpoint are two processes, so the codes are a file), and the buyer orders through the
seller's UCP checkout at exactly that total: any other total, a second use, another deal are refused."""
from __future__ import annotations

import types

import secrets

import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

import seller_b as sb
import seller_mcp
from ucp import catalog, checkout, demo

BUYER = Ed25519PrivateKey.from_private_bytes(bytes([7]) * 32)
BUYER_ID = BUYER.public_key().public_bytes_raw().hex()
CARD = {"form": "standard_history/6", "digest_alg": "SHA-256", "digest": "b" * 64, "expected_pin": "a" * 64,
        "uri": "https://buyer.example/evidence"}
COMMIT = {"tallbrook": b'{"seller": "tallbrook"}', "sparrow": b'{"seller": "sparrow"}'}
DEAL = "deal-0123456789abcdef"


@pytest.fixture()
def world(tmp_path):
    eps = {n: seller_mcp.SellerEndpoint(tmp_path, n, origin_get=lambda p, n=n: COMMIT[n] if p == f"/commitments/{n}.json" else None,
                                        terms_origin=f"https://{n}.example").start() for n in COMMIT}
    asked = []
    yield tmp_path, eps, asked
    for e in eps.values():
        e.close()


def _demo(eps, asked, yes=True):
    def approve(text):
        asked.append(text)
        return yes
    return demo.Demo({n: e.url for n, e in eps.items()}, BUYER, lambda: dict(CARD), approve,
                     lambda seller: demo.terms_digest_of(COMMIT[seller]))


def _code(home, seller="tallbrook", product="dock-usb4", agreed=1200, deal=DEAL, caller=BUYER_ID):
    """What the seller's window does when it agrees: the file the endpoint (another process) reads."""
    return checkout.issue_code(checkout.CodeBook(checkout.codes_path(home, seller)), catalog.demo_catalogs()[seller], caller, product, 1,
                               agreed, deal)


def test_the_agreed_price_is_ordered_at_exactly_that_total_through_a_code_issued_by_another_process(world):
    home, eps, asked = world
    code = _code(home)
    got = _demo(eps, asked).buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1200, code, DEAL)
    assert got.purchase.total_cents == 1200 and got.purchase.deal_id == DEAL and got.order.ok, got.order.problems
    assert "$12.00, the price you agreed (listed at $15.00)?" in asked[0] and "simulated" in asked[0]
    assert "at the price you agreed, $12.00 (listed at $15.00). Order " in got.lines[0] and "matches this purchase" in got.lines[1]
    order = eps["tallbrook"].checkout.get_order({"meta": {"ucp-agent": {"profile": "https://x.example/p"}}, "id": got.purchase.order_id},
                                                BUYER_ID)
    assert [t["amount"] for t in order["totals"]] == [1500, -300, 1200]


def test_the_code_works_once(world):
    home, eps, asked = world
    code = _code(home)
    d = _demo(eps, asked)
    d.buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1200, code, DEAL)
    with pytest.raises(demo.Refused):
        d.buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1200, code, DEAL)
    assert len(eps["tallbrook"].checkout._orders) == 1


@pytest.mark.parametrize("what,args", [("another total", {"agreed": 1100}), ("another price asked for", {"ask": 1500}),
                                       ("another deal", {"deal": "deal-fedcba9876543210"}), ("another seller's code", {"seller": "sparrow"})])
def test_any_other_total_or_deal_is_refused_and_nothing_is_ordered(world, what, args):
    home, eps, asked = world
    code = _code(home, agreed=1200)
    seller = args.get("seller", "tallbrook")
    with pytest.raises(demo.Refused):
        _demo(eps, asked).buy_agreed(seller, "Seller", "dock-usb4", args.get("ask", args.get("agreed", 1200)) if what != "another total"
                                     else 1100, code, args.get("deal", DEAL))
    assert not eps["tallbrook"].checkout._orders and not eps["sparrow"].checkout._orders


def test_a_code_for_another_buyers_key_orders_nothing(world):
    home, eps, asked = world
    code = _code(home, caller="2" * 64)
    with pytest.raises(demo.Refused):
        _demo(eps, asked).buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1200, code, DEAL)
    assert not eps["tallbrook"].checkout._orders


def test_no_yes_sends_nothing_and_leaves_the_code_unspent(world):
    home, eps, asked = world
    code = _code(home)
    with pytest.raises(demo.Refused, match="Not approved"):
        _demo(eps, asked, yes=False).buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1200, code, DEAL)
    assert _demo(eps, asked).buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1200, code, DEAL).order.ok


def test_a_product_the_sellers_catalog_does_not_list_orders_nothing(world):
    home, eps, asked = world
    with pytest.raises(demo.Refused, match="does not list|could not be reached"):
        _demo(eps, asked).buy_agreed("tallbrook", "Brackwillow Desk Supply", "laptop-x1-used", 1200, "AGREED-0000000000000000", DEAL)
    assert asked == []


# -- the seller's window ------------------------------------------------------------------------------------------------------


def _seller(tmp_path, name="tallbrook"):
    s = sb.SellerB.__new__(sb.SellerB)
    s.home, s.p = tmp_path, types.SimpleNamespace(name=name)
    return s


def test_the_agreeing_seller_issues_a_code_on_the_dollar_run_only(tmp_path, monkeypatch):
    th = types.SimpleNamespace(key_id=BUYER_ID, product="dock-usb4")
    monkeypatch.delenv("ARD_RAIL", raising=False)
    assert _seller(tmp_path)._price_code(th, DEAL, 1200) is None
    assert not checkout.codes_path(tmp_path, "tallbrook").exists()
    monkeypatch.setenv("ARD_RAIL", "ucp")
    code = _seller(tmp_path)._price_code(th, DEAL, 1200)
    grant = checkout.CodeBook(checkout.codes_path(tmp_path, "tallbrook"))
    with grant.edit() as g:
        assert g[code] == {"caller": BUYER_ID, "item": "dock-usb4", "quantity": 1, "agreed": 1200, "deal_id": DEAL, "checkout": None}


def test_a_retry_of_the_same_agreement_gets_the_same_unused_code_and_another_price_is_refused(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_RAIL", "ucp")
    th = types.SimpleNamespace(key_id=BUYER_ID, product="dock-usb4")
    first = _seller(tmp_path)._price_code(th, DEAL, 1200)
    assert _seller(tmp_path)._price_code(th, DEAL, 1200) == first  # an agreement that failed to go out is retried
    with pytest.raises(checkout.CheckoutError, match="already"):
        _seller(tmp_path)._price_code(th, DEAL, 1100)


def test_a_write_that_fails_leaves_the_book_whole_and_private(tmp_path, monkeypatch):
    import os
    import stat
    restore = os.umask(0o022)
    path = checkout.codes_path(tmp_path, "tallbrook")
    book = checkout.CodeBook(path)
    code = checkout.issue_code(book, catalog.demo_catalogs()["tallbrook"], BUYER_ID, "dock-usb4", 1, 1200, DEAL)
    assert stat.S_IMODE(os.stat(path).st_mode) == 0o600
    before = open(path).read()
    monkeypatch.setattr(os, "replace", lambda *a: (_ for _ in ()).throw(OSError("disk full")))
    with pytest.raises(OSError):
        with book.edit() as g:
            g[code]["checkout"] = "chk_1"
    assert open(path).read() == before  # the grants are as they were, not truncated
    os.umask(restore)


def test_only_this_runs_payments_count_against_its_limit(tmp_path, monkeypatch):
    import authorize as az
    import party as pt
    p = pt.Party(tmp_path, "becket").create("node", neutral=True, witness=False)
    monkeypatch.setattr(pt, "CURRENCY", "BTC")
    az.note_paid(p, "deal-0000000000000001", 8000)
    monkeypatch.setattr(pt, "CURRENCY", "USD")
    az.note_paid(p, "deal-0000000000000002", 500)
    assert az.committed(p) == 500
    monkeypatch.setattr(pt, "CURRENCY", "BTC")
    assert az.committed(p) == 8000


def test_a_failure_to_count_the_order_does_not_hide_it(monkeypatch, capsys):
    import threading
    import desktop_server as ds
    monkeypatch.setattr(ds.az, "note_paid", lambda *a: (_ for _ in ()).throw(OSError("disk full")))
    ds._count_order(types.SimpleNamespace(maya="m", pay_lock=threading.Lock()), DEAL, 100)
    assert "could not be counted against your 7-day limit (disk full)" in capsys.readouterr().out


def test_a_listing_is_priced_by_the_sellers_ucp_catalog_on_the_dollar_run(monkeypatch):
    monkeypatch.delenv("ARD_RAIL", raising=False)
    assert sb.listed("sparrow", "laptop-x1-used")["price_msat"] == 8490  # scenario B's own catalog, as ever
    monkeypatch.setenv("ARD_RAIL", "ucp")
    assert sb.listed("sparrow", "laptop-x1-used")["price_msat"] == catalog.demo_catalogs()["sparrow"].variant("laptop-x1-used")["price_cents"]
    assert sb.listed("tallbrook", "dock-usb4")["delivery_days"] == 3  # the other terms are still scenario B's


def test_the_code_book_keeps_one_spend_across_two_handles_on_one_file(tmp_path):
    path = checkout.codes_path(tmp_path, "tallbrook")
    a, b = checkout.CodeBook(path), checkout.CodeBook(path)
    code = checkout.issue_code(a, catalog.demo_catalogs()["tallbrook"], BUYER_ID, "dock-usb4", 1, 1200, DEAL)
    with b.edit() as g:
        g[code]["checkout"] = "chk_1"
    with a.edit() as g:
        assert g[code]["checkout"] == "chk_1"


def test_on_the_dollar_run_a_price_term_reads_in_dollars_and_a_limit_refusal_too(monkeypatch):
    import party as pt
    monkeypatch.setattr(pt, "CURRENCY", "USD")
    assert sb.term_text("price_msat", 1500) == "price $15.00" and sb.term_text("delivery_days", 3) == "delivery (days) 3"
    assert sb.terms_words({"price_msat": 820000 // 100, "delivery_days": 2}) == "price $82.00; delivery (days) 2"
    monkeypatch.setattr(pt, "CURRENCY", "BTC")
    assert sb.term_text("price_msat", 1500) == "price 1,500 msat"


def test_the_dialog_shows_the_agreed_terms_and_the_listed_price_only_when_it_differs(world):
    home, eps, asked = world
    code = _code(home, agreed=1500)
    got = _demo(eps, asked).buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1500, code, DEAL, "delivery (days) 2; returns (days) 30")
    assert "for $15.00, the price you agreed? Agreed terms: delivery (days) 2; returns (days) 30. " in asked[0] and "listed at" not in asked[0]
    assert "at the price you agreed, $15.00. Order " in got.lines[0] and "listed at" not in got.lines[0]


def test_a_second_use_says_so_in_words_and_that_an_order_may_exist(world):
    home, eps, asked = world
    code = _code(home)
    d = _demo(eps, asked)
    d.buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1200, code, DEAL)
    with pytest.raises(demo.Refused) as err:
        d.buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1200, code, DEAL)
    text = str(err.value)
    assert text.startswith("Nothing new was ordered: the code for your agreed price with Brackwillow Desk Supply was already used, so you may "
                           "already have this order. Check with Brackwillow Desk Supply before ordering again.")
    assert "{" not in text and "[" not in text and "discount_code_used" not in text


def test_a_code_the_seller_does_not_know_or_that_does_not_fit_is_said_in_words(world):
    home, eps, asked = world
    with pytest.raises(demo.Refused) as err:
        _demo(eps, asked).buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1200, "AGREED-0000000000000000", DEAL)
    assert str(err.value).startswith("Nothing was ordered: Brackwillow Desk Supply does not recognize the code for your agreed price.")
    code = _code(home, caller="2" * 64)
    with pytest.raises(demo.Refused) as err:
        _demo(eps, asked).buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1200, code, DEAL)
    assert str(err.value).startswith("Nothing was ordered: the code for your agreed price with Brackwillow Desk Supply is for another buyer")


def test_an_unknown_message_code_falls_back_to_the_sellers_own_text():
    from ucp import shopper
    assert str(shopper._said({"messages": [{"code": "odd", "content": "try later"}]})) == "the seller said: try later"
    assert str(shopper._said({"messages": [{"code": "odd"}]})) == "the seller said: odd"
    assert str(shopper._said({})) == "the seller's answer was not a success"


def test_an_order_that_may_exist_still_counts_against_the_7_day_limit(monkeypatch, tmp_path):
    import threading
    import types
    from ucp import demo as d
    noted = []
    agreed = types.SimpleNamespace(code="AGREED-0", deal_id=DEAL, terms={"price_msat": 8000})

    def lost(*a):
        raise d.Refused("An order may have been placed", order_unknown=True)
    import desktop_server as ds
    monkeypatch.setattr(ds, "_ucp", lambda: types.SimpleNamespace(buy_agreed=lost))
    monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)
    monkeypatch.setattr(ds, "_b_product", lambda key: "laptop-x1-used")
    monkeypatch.setattr(ds.az, "note_paid", lambda p, deal_id, cents: noted.append((deal_id, cents)))
    with pytest.raises(ds.Said):
        ds._pay_b_ucp(types.SimpleNamespace(maya="m", pay_lock=threading.Lock(), home=tmp_path, keys={"sparrow": "k"}, deals=[], rail=types.SimpleNamespace(SEALED="simulated")), "sparrow", "Marlowick Refurb", agreed)
    assert noted == [(DEAL, 8000)]


def test_a_limit_refusal_reads_in_dollars_on_the_dollar_run(monkeypatch):
    import buyer_b as bb
    import party as pt
    monkeypatch.setattr(pt, "CURRENCY", "USD")
    monkeypatch.setattr(bb.limits, "sealed", lambda p: types.SimpleNamespace(per_order=1000, weekly=None))
    assert str(bb._not_covered(None, 1500)) .startswith("$15.00 is outside the limit you set")


def test_a_placed_order_is_held_as_the_paid_deal_so_the_claim_and_return_find_it(monkeypatch, capsys, tmp_path):
    import threading
    import types
    import buyer
    import desktop_server as ds
    notes, counted = [], []
    s = types.SimpleNamespace(maya=types.SimpleNamespace(note=lambda kind, st: notes.append((kind, st))), pay_lock=threading.Lock(),
                              keys={"sparrow": "k-sparrow"}, rail=types.SimpleNamespace(SEALED="simulated"), deals=[], home=tmp_path)
    agreed = types.SimpleNamespace(code="AGREED-0", deal_id=DEAL, terms={"price_msat": 8000, "warranty_days": 30})
    got = types.SimpleNamespace(lines=["ordered"], purchase=types.SimpleNamespace(total_cents=8000, order_id="order-1"))
    monkeypatch.setattr(ds, "_ucp", lambda: types.SimpleNamespace(buy_agreed=lambda *a: got))
    monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)
    monkeypatch.setattr(ds, "_b_product", lambda key: "laptop-x1-used")
    monkeypatch.setattr(ds.az, "note_paid", lambda p, deal_id, cents: counted.append((deal_id, cents)))
    ds._pay_b_ucp(s, "sparrow", "Marlowick Refurb", agreed)
    assert [d.deal_id for d in s.deals] == [DEAL] and s.deals[0].seller_key == "k-sparrow" and s.deals[0].price_msat == 8000
    assert notes[0][0] == buyer.DEAL_OPENED and notes[0][1]["deal_id"] == DEAL and notes[0][1]["seller_name"] == "sparrow"
    assert counted == [(DEAL, 8000)]


def test_an_order_that_did_not_happen_opens_no_deal(monkeypatch, tmp_path):
    import threading
    import types
    from ucp import demo as d
    import desktop_server as ds
    s = types.SimpleNamespace(maya="m", pay_lock=threading.Lock(), home=tmp_path, deals=[], keys={"sparrow": "k"}, rail=types.SimpleNamespace(SEALED="simulated"))
    agreed = types.SimpleNamespace(code="AGREED-0", deal_id=DEAL, terms={"price_msat": 8000})

    def refused(*a):
        raise d.Refused("Not approved")
    monkeypatch.setattr(ds, "_ucp", lambda: types.SimpleNamespace(buy_agreed=refused))
    monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)
    monkeypatch.setattr(ds, "_b_product", lambda key: "laptop-x1-used")
    with pytest.raises(ds.Said):
        ds._pay_b_ucp(s, "sparrow", "Marlowick Refurb", agreed)
    assert s.deals == []


def test_a_failure_to_save_the_deal_does_not_hide_the_order_and_a_missing_key_orders_nothing(monkeypatch, capsys, tmp_path):
    import threading
    import types
    import desktop_server as ds

    def broken(kind, st):
        raise OSError("disk full")
    agreed = types.SimpleNamespace(code="AGREED-0", deal_id=DEAL, terms={"price_msat": 8000})
    got = types.SimpleNamespace(lines=["ordered"], purchase=types.SimpleNamespace(total_cents=8000, order_id="order-1"))
    ordered = []
    monkeypatch.setattr(ds, "_ucp", lambda: types.SimpleNamespace(buy_agreed=lambda *a: ordered.append(a) or got))
    monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)
    monkeypatch.setattr(ds, "_b_product", lambda key: "laptop-x1-used")
    monkeypatch.setattr(ds.az, "note_paid", lambda *a: None)
    s = types.SimpleNamespace(maya=types.SimpleNamespace(note=broken), pay_lock=threading.Lock(), home=tmp_path, keys={"sparrow": "k"},
                              rail=types.SimpleNamespace(SEALED="simulated"), deals=[])
    ds._pay_b_ucp(s, "sparrow", "Marlowick Refurb", agreed)
    out = capsys.readouterr().out
    assert "ordered" in out and "could not be saved" in out and s.deals == []
    s2 = types.SimpleNamespace(maya=None, pay_lock=threading.Lock(), home=tmp_path, keys={}, rail=s.rail, deals=[])
    ordered.clear()
    with pytest.raises(KeyError):
        ds._pay_b_ucp(s2, "sparrow", "Marlowick Refurb", agreed)
    assert ordered == [] and s2.deals == []


def test_the_deal_notes_the_product_it_was_ordered_for_even_if_another_item_is_asked_about_meanwhile(monkeypatch, tmp_path):
    import threading
    import types
    import desktop_server as ds
    notes, asked = [], []
    agreed = types.SimpleNamespace(code="AGREED-0", deal_id=DEAL, terms={"price_msat": 8000})
    got = types.SimpleNamespace(lines=["ordered"], purchase=types.SimpleNamespace(total_cents=8000, order_id="order-1"))
    monkeypatch.setattr(ds, "_b_products", {"sparrow": "laptop-x1-used"})
    monkeypatch.setitem(ds.SELLERS, "sparrow", {"product": "dock-usb4"})  # _b_product's default is read even when a choice exists

    def buy(key, name, product, *a):
        asked.append(product)
        ds._b_products["sparrow"] = "dock-usb4"  # another ask rewrites the choice while the order is placed
        return got
    monkeypatch.setattr(ds, "_ucp", lambda: types.SimpleNamespace(buy_agreed=buy))
    monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)
    monkeypatch.setattr(ds.az, "note_paid", lambda *a: None)
    s = types.SimpleNamespace(maya=types.SimpleNamespace(note=lambda kind, st: notes.append(st)), pay_lock=threading.Lock(),
                              keys={"sparrow": "k"}, rail=types.SimpleNamespace(SEALED="simulated"), deals=[], home=tmp_path)
    ds._pay_b_ucp(s, "sparrow", "Marlowick Refurb", agreed)
    assert asked == ["laptop-x1-used"] and notes[0]["product"] == "laptop-x1-used"


def test_a_return_names_the_deals_own_item_not_the_one_asked_about_since(monkeypatch):
    import types
    import desktop_server as ds
    seen = []
    deal = types.SimpleNamespace(deal_id=DEAL, product="laptop-x1-used")
    s = types.SimpleNamespace(home="h", maya="m", deals=[], latest=lambda key: deal)
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "_seller_key", lambda name: "sparrow")
    monkeypatch.setattr(ds, "_b_products", {"sparrow": "dock-usb4"})
    monkeypatch.setitem(ds.SELLERS, "sparrow", {"product": "dock-usb4", "label": "Marlowick Refurb"})
    monkeypatch.setattr(ds.seller_b, "catalog", lambda: {"sparrow": {"laptop-x1-used": {"title": "Used laptop"}, "dock-usb4": {"title": "Dock"}}})
    monkeypatch.setattr(ds.buyer_b, "return_item", lambda home, maya, d, item, who, cond, say, payee=None, said="": seen.append(item) or "r")
    ds.ard_return_item.__wrapped__("Marlowick", "used", "used") if hasattr(ds.ard_return_item, "__wrapped__") else ds.ard_return_item("Marlowick", "used", "used")
    assert seen == ["Used laptop"]


def test_pay_b_reads_the_product_with_the_agreement_before_any_wait(monkeypatch):
    import types
    import desktop_server as ds
    got = {}
    agreed = types.SimpleNamespace(kind="agree", mine=True, deal_id=DEAL, terms={"price_msat": 8000}, code="C")
    monkeypatch.setattr(ds, "_b_negotiation", lambda key: ("t", agreed))
    monkeypatch.setattr(ds, "_b_products", {"sparrow": "laptop-x1-used"})
    monkeypatch.setitem(ds.SELLERS, "sparrow", {"product": "dock-usb4", "label": "Marlowick Refurb"})

    def wait(*a):
        ds._b_products["sparrow"] = "dock-usb4"  # another ask lands while the payment waits for the seller to have the agreement
        return False
    monkeypatch.setattr(ds.link, "still_queued", wait)
    monkeypatch.setenv("ARD_RAIL", "ucp")
    monkeypatch.setattr(ds, "_pay_b_ucp", lambda s, key, name, agreed, product=None: got.setdefault("product", product))
    ds._pay_b(types.SimpleNamespace(home="h"), "sparrow")
    assert got["product"] == "laptop-x1-used"


def test_the_agreement_the_ucp_total_and_the_approval_name_one_item_and_amount_and_changing_each_stops_the_payment(world):
    """#2011 group 2, box 1, on scenario B: the agreement is the seller's code (item, total, deal id), the checkout is the UCP total,
    the approval is the person's dialog. The agreed order shows the same item and amount in all three; changing the total, the deal
    or the approval in turn orders nothing."""
    home, eps, asked = world
    reasons = {}
    for what, total, deal_asked, yes in (("the total", 1100, None, True), ("the deal", 1200, "deal-fedcba9876543210", True),
                                         ("the approval", 1200, None, False)):
        deal = "deal-" + secrets.token_hex(8)  # the code is bound to this deal: only the one thing named above differs from it
        with pytest.raises(demo.Refused) as exc:
            _demo(eps, [], yes=yes).buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", total, _code(home, deal=deal, agreed=1200),
                                               deal_asked or deal)
        reasons[what] = str(exc.value)
        assert not eps["tallbrook"].checkout._orders, what  # nothing was ordered
    assert "Not approved" in reasons["the approval"] and "Not approved" not in reasons["the total"] + reasons["the deal"]
    assert len(set(reasons.values())) == 3, reasons  # three different reasons, not one check stopping all three
    got = _demo(eps, asked).buy_agreed("tallbrook", "Brackwillow Desk Supply", "dock-usb4", 1200, _code(home, deal=DEAL, agreed=1200), DEAL)
    assert got.order.ok and got.purchase.total_cents == 1200 and got.purchase.deal_id == DEAL
    title = eps["tallbrook"].checkout.catalog.variant("dock-usb4")["title"]
    assert title in asked[0] and "$12.00, the price you agreed" in asked[0], asked[0]  # the approval names the agreed item and amount
    order = eps["tallbrook"].checkout.get_order({"meta": {"ucp-agent": {"profile": "https://x.example/p"}}, "id": got.purchase.order_id},
                                                BUYER_ID)
    assert order["totals"][-1]["amount"] == 1200 and len(eps["tallbrook"].checkout._orders) == 1


def test_a_spent_agreement_is_refused_before_the_person_is_asked(monkeypatch):
    """#2448: the deal already has its order, so no approval is asked for a code that is spent."""
    import threading
    import types
    import desktop_server as ds
    s = types.SimpleNamespace(maya="m", pay_lock=threading.Lock(), keys={"sparrow": "k"}, rail=types.SimpleNamespace(SEALED="simulated"),
                              deals=[types.SimpleNamespace(deal_id=DEAL)])
    agreed = types.SimpleNamespace(code="AGREED-0", deal_id=DEAL, terms={"price_msat": 8000})
    monkeypatch.setattr(ds, "_ucp", lambda: pytest.fail("nothing is asked or sent"))
    monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)
    monkeypatch.setattr(ds, "_b_product", lambda key: "laptop-x1-used")
    with pytest.raises(ds.Said, match="already used"):
        ds._pay_b_ucp(s, "sparrow", "Marlowick Refurb", agreed)


@pytest.mark.parametrize("outcome", ["placed, not saved", "answer lost"])
def test_a_code_that_may_be_spent_is_not_asked_about_again(monkeypatch, tmp_path, outcome):
    """#2448: an order that may exist, or one this window could not save, is not put to the person a second time."""
    import threading
    import types
    from ucp import demo as d
    import desktop_server as ds
    calls = []

    def buy(*a):
        calls.append(a)
        if outcome == "answer lost":
            raise d.Refused("The answer was lost.", order_unknown=True)
        return types.SimpleNamespace(lines=["ordered"], purchase=types.SimpleNamespace(total_cents=8000))

    def broken(*a):
        raise OSError("disk full")
    s = types.SimpleNamespace(home=tmp_path, maya=types.SimpleNamespace(note=broken), pay_lock=threading.Lock(), deals=[], keys={"sparrow": "k"},
                              rail=types.SimpleNamespace(SEALED="simulated"))
    agreed = types.SimpleNamespace(code="AGREED-0", deal_id=DEAL, terms={"price_msat": 8000})
    monkeypatch.setattr(ds, "_ucp", lambda: types.SimpleNamespace(buy_agreed=buy))
    monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)
    monkeypatch.setattr(ds, "_b_product", lambda key: "laptop-x1-used")
    monkeypatch.setattr(ds, "_count_order", lambda *a: None)
    if outcome == "answer lost":
        with pytest.raises(ds.Said):
            ds._pay_b_ucp(s, "sparrow", "Marlowick Refurb", agreed)
    else:
        ds._pay_b_ucp(s, "sparrow", "Marlowick Refurb", agreed)
    assert s.deals == []
    with pytest.raises(ds.Said, match="already used"):
        ds._pay_b_ucp(s, "sparrow", "Marlowick Refurb", agreed)
    assert len(calls) == 1


def test_two_payments_of_one_agreement_at_once_put_it_to_the_person_once(monkeypatch, tmp_path):
    """#2448: the second call waits for the order lock, then finds the code spent; it is never put to the person."""
    import threading
    import types
    import desktop_server as ds
    asked, entered, release, refused = [], threading.Event(), threading.Event(), []

    def buy(*a):
        asked.append(a)
        entered.set()
        assert release.wait(10)
        return types.SimpleNamespace(lines=["ordered"], purchase=types.SimpleNamespace(total_cents=8000))

    s = types.SimpleNamespace(home=tmp_path, maya=types.SimpleNamespace(note=lambda *a: None), pay_lock=threading.Lock(), deals=[],
                              keys={"sparrow": "k"}, rail=types.SimpleNamespace(SEALED="simulated"))
    agreed = types.SimpleNamespace(code="AGREED-0", deal_id=DEAL, terms={"price_msat": 8000})
    monkeypatch.setattr(ds, "_ucp", lambda: types.SimpleNamespace(buy_agreed=buy))
    monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)
    monkeypatch.setattr(ds, "_b_product", lambda key: "laptop-x1-used")
    monkeypatch.setattr(ds, "_count_order", lambda *a: None)

    def pay():
        try:
            ds._pay_b_ucp(s, "sparrow", "Marlowick Refurb", agreed)
        except ds.Said as exc:
            refused.append(str(exc))
    first, second = threading.Thread(target=pay), threading.Thread(target=pay)
    first.start()
    assert entered.wait(10)
    second.start()
    second.join(0.2)
    assert second.is_alive() and not refused  # it waits for the first's outcome
    release.set()
    first.join(10)
    second.join(10)
    assert len(asked) == 1 and len(refused) == 1 and "already used" in refused[0]
