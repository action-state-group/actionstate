# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2011: Maya's UCP purchase through the desktop tools, over the real stage: ard_ucp_find lists each demo seller's own
catalog price, ard_ucp_buy places the simulated order only on the person's yes (ARD_APPROVAL=none stands for the yes here, the
simulated rail only) and says the sellers are demo sellers; a no signs no mandate and orders nothing."""
from __future__ import annotations

import json
import types

import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

KEY = Ed25519PrivateKey.from_private_bytes(bytes([6]) * 32)


@pytest.fixture()
def desk(tmp_path, monkeypatch):
    """The real stage (its sellers' MCP endpoints, terms served at their origins) and the desktop tools over it; Maya's book is a
    stub that holds one card bundle, since the purchase only reads her shared History card."""
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    import _ports
    import desktop_server as ds
    import link
    import pay
    import stage
    from ucp import client

    # never the demo's own ports, nor those of another test's stage still in this process; held from here until the
    # stage binds them, so no other test worker or outgoing connection takes one in between
    monkeypatch.setattr(stage, "MCP_PORTS", {n: _ports.free_port() for n in stage.MCP_PORTS})
    monkeypatch.setattr(stage, "SELLER_PORTS", {n: _ports.free_port() for n in stage.SELLER_PORTS})
    monkeypatch.setattr(stage, "HTTP_PORT", _ports.free_base())

    bundle = tmp_path / "card.json"
    bundle.write_text(json.dumps({"records": [{"capsule_id": "c1", "key_id": "k"}], "disclosures": {"c1": {"agent_input": {"deals": 1}}},
                                  "extensions": {"x-standard-history/v0": {"as_of": {"anchor": "a" * 64, "anchor_time": "2026-12-17T00:00:00Z"}}}}))
    maya = types.SimpleNamespace(name="maya", card_bundle=lambda shared: bundle, notes=lambda kind: [])  # no strict card rule
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(maya=maya, home=tmp_path, rail=pay.FakeRail()))
    monkeypatch.setattr(ds, "_ucp_demo", None)
    monkeypatch.setattr(ds, "_ucp_found", [])
    monkeypatch.setattr(ds, "_ucp_found_no", 0)
    monkeypatch.setattr(ds, "_window_running", lambda entry, strict=False: True)  # the sellers' windows run unless a test closes one
    monkeypatch.setattr(link, "deal_key", lambda party: KEY)
    mcp_urls = {}

    st = stage.Stage(tmp_path)
    try:
        for e in st.endpoints:  # a seeded stage serves each seller's signed commitment; here a fixed document stands in
            e.origin_get = lambda path, n=e.seller: json.dumps({"seller": n}).encode() if path == f"/commitments/{n}.json" else None
        mcp_urls.update({e.seller: e.url for e in st.endpoints})
        monkeypatch.setattr(stage, "MCP_URLS", mcp_urls)
        monkeypatch.setattr(link, "ard_get", lambda me, seller, path: client.signed_ard(mcp_urls[seller], KEY)(path).encode())
        ds.st = st
        yield ds
    finally:
        st.close()


def _ep(ds, name):
    return next(e for e in ds.st.endpoints if e.seller == name)


def test_find_then_buy_places_a_simulated_order_after_a_yes(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    monkeypatch.setenv("ARD_RAIL", "ucp")
    shown = desk.ard_ucp_find("badges")
    assert "Kestrelwick" in shown and "Aldermoss" in shown and "simulated" in shown
    out = desk.ard_ucp_buy("kestrel", 2)
    assert "Ordered 2" in out and "matches this purchase" in out and "demo sellers" in out and "simulated" in out
    assert len(_ep(desk, "kestrel").checkout._orders) == 1
    # evidencebook#1747: the payment rail's screen shows the order's simulated payment
    home = desk.session().home
    (paid,) = [json.loads(x) for x in desk.feeds.path(home, "rail").read_text().splitlines()]
    assert (paid["kind"], paid["payee"], paid["rail"]) == ("paid", "kestrel", "simulated") and paid["amount_msat"] > 0


def test_no_yes_orders_nothing(desk, monkeypatch):
    monkeypatch.delenv("ARD_APPROVAL", raising=False)
    monkeypatch.setattr(desk, "ask_person", lambda *a, **k: False)
    desk.ard_ucp_find("badges")
    out = desk.ard_ucp_buy("alder", 1)
    assert out.startswith("REFUSED:") and "Not approved" in out
    assert not _ep(desk, "alder").checkout._orders


def test_buy_before_find_names_the_step(desk):
    out = desk.ard_ucp_buy("alder", 1)
    assert out.startswith("REFUSED:") and "Search first" in out


def test_several_products_of_one_seller_need_the_person_to_choose(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    shown = desk.ard_ucp_find("lanyard")
    assert "badges-200" in shown and "lanyards-100" in shown
    out = desk.ard_ucp_buy("alder", 1)
    assert out.startswith("REFUSED:") and "which one" in out and "lanyards-100" in out and "simulated" in out
    assert not _ep(desk, "alder").checkout._orders
    out = desk.ard_ucp_buy("alder", 1, "lanyards-100")
    assert "Ordered 1 x 100 lanyards" in out and "$95.00" in out
    assert len(_ep(desk, "alder").checkout._orders) == 1


def test_a_product_the_search_did_not_list_is_refused(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    desk.ard_ucp_find("badges")
    out = desk.ard_ucp_buy("alder", 1, "lanyards-100")
    assert out.startswith("REFUSED:") and "did not list" in out
    assert not _ep(desk, "alder").checkout._orders


def test_one_search_orders_an_offer_once(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    desk.ard_ucp_find("badges")
    assert "Ordered 1" in desk.ard_ucp_buy("kestrel", 1)
    again = desk.ard_ucp_buy("kestrel", 1)
    assert again.startswith("REFUSED:") and "Search first" in again
    assert len(_ep(desk, "kestrel").checkout._orders) == 1


def test_a_search_with_no_result_says_demo_and_simulated(desk):
    out = desk.ard_ucp_find("zeppelin")
    assert "No demo seller" in out and "simulated" in out


def test_the_card_pointer_names_the_cards_anchor(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    desk.ard_ucp_find("badges")
    out = desk.ard_ucp_buy("kestrel", 1)
    (checkout,) = _ep(desk, "kestrel").checkout._checkouts.values()
    from ucp import checkout as ck

    card = desk._ucp()._card()
    assert card["expected_pin"] == "a" * 64 and card["form"] == "standard_history/6"
    # her card has no public address, so the order carries no pointer to it, and the answer says so
    assert "buyer_card" not in checkout[ck.CAP_EVIDENCE] and "no public https address" in out


def test_an_order_of_unknown_state_keeps_its_whole_warning(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    desk.ard_ucp_find("badges")
    from ucp import demo

    def lost(*a, **k):
        raise demo.Refused(order_unknown=True, message="An order with Kestrelwick Badge Works may have been placed, and it cannot be taken back here: " + "x" * 500
                           + " {detail}. Check with Kestrelwick Badge Works before ordering again.")
    monkeypatch.setattr(desk._ucp(), "buy", lost)
    out = desk.ard_ucp_buy("kestrel", 1)
    assert "may have been placed" in out and "Check with Kestrelwick Badge Works" in out
    again = desk.ard_ucp_buy("kestrel", 1)
    assert again.startswith("REFUSED:") and "Search first" in again  # not bought twice from this search


def test_a_slow_earlier_search_never_replaces_a_later_one(desk, monkeypatch):
    import threading

    d = desk._ucp()
    real = d.find
    gate = threading.Event()

    def slow(query, labels=None):
        if query == "badges":
            gate.wait(10)
        return real(query, labels)
    monkeypatch.setattr(d, "find", slow)
    first = threading.Thread(target=lambda: desk.ard_ucp_find("badges"))
    first.start()
    import time
    time.sleep(0.3)
    desk.ard_ucp_find("lanyard")  # starts later, finishes first
    gate.set()
    first.join(10)
    assert {f.offer.product_id for f in desk._ucp_found} == {"badges-200", "lanyards-100"} and any(
        f.offer.product_id == "lanyards-100" for f in desk._ucp_found)


def test_a_seller_whose_window_is_closed_is_left_out_and_never_ordered_from(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    monkeypatch.setattr(desk, "_window_running", lambda entry, strict=False: entry["id"] != "kestrel")
    shown = desk.ard_ucp_find("badges")
    assert "Kestrelwick Badge Works: the seller's window is not running" in shown and "Aldermoss" in shown and "simulated" in shown
    out = desk.ard_ucp_buy("kestrel", 2)  # #2648: the closed window is what is said, not a tool to call
    assert out.startswith("REFUSED:") and "window is not running" in out and "ard_" not in out
    assert not _ep(desk, "kestrel").checkout._orders


def test_a_window_closed_after_the_search_is_refused_at_buy_time(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    desk.ard_ucp_find("badges")
    monkeypatch.setattr(desk, "_window_running", lambda entry, strict=False: entry["id"] != "kestrel")
    out = desk.ard_ucp_buy("kestrel", 2)
    assert out.startswith("REFUSED:") and "window is not running" in out and "nothing new was ordered" in out and "simulated" in out
    assert not _ep(desk, "kestrel").checkout._orders


def test_the_result_says_where_the_record_lives(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    desk.ard_ucp_find("badges")
    out = desk.ard_ucp_buy("kestrel", 1)
    assert "/records/deal-" in out and "your key" in out


def test_a_window_that_cannot_be_checked_is_not_ordered_from(tmp_path, monkeypatch):
    import desktop_server as ds
    import reset

    def broken(path):
        raise reset.ResetRefused("lsof unavailable")
    monkeypatch.setattr(reset, "_lsof", broken)
    monkeypatch.setattr(ds, "_home", lambda: tmp_path)
    assert ds._window_running({"id": "kestrel"}) is False  # no lock file at all
    (tmp_path / ".desktop-kestrel.lock").write_text("")
    assert ds._window_running({"id": "kestrel"}) is True  # the ARD search keeps a seller it cannot check
    assert ds._window_running({"id": "kestrel"}, strict=True) is False  # a purchase does not


def test_an_msat_runs_rail_screen_is_not_given_a_dollar_order(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    monkeypatch.setenv("ARD_RAIL", "fake")
    desk.ard_ucp_find("badges")
    assert "Ordered 1" in desk.ard_ucp_buy("kestrel", 1)
    assert not desk.feeds.path(desk.session().home, "rail").exists()
