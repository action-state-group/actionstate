# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2053: Maya's ACP purchase through the desktop tools, over the real stage (as test_ucp_tools.py does for UCP): ard_acp_find
lists the sellers that offer the evidence extension with their own catalog prices, ard_acp_buy completes the session only on the
person's yes and says what ACP does not carry, ard_acp_order reads the order again; the seller's owner is told of the order, in words of
the ACP checkout; and the UCP purchase beside it is untouched."""
from __future__ import annotations

import json

import pytest

from _acp_world import signed_commitment
from test_ucp_tools import _ep, desk  # noqa: F401 - the fixture


@pytest.fixture()
def acp_desk(desk, monkeypatch):  # noqa: F811
    monkeypatch.setattr(desk, "_acp_demo", None)
    monkeypatch.setattr(desk, "_acp_found", [])
    monkeypatch.setattr(desk, "_acp_found_no", 0)
    for e in desk.st.endpoints:  # the sellers' terms are signed commitments, as a seeded stage serves them (the UCP fixture's are stubs)
        doc = signed_commitment(e.seller)
        e.origin_get = lambda path, n=e.seller, doc=doc: doc if path == f"/commitments/{n}.json" else None
    return desk


def test_find_then_buy_places_a_simulated_acp_order_after_a_yes(acp_desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    shown = acp_desk.ard_acp_find("badges")
    assert "Kestrelwick" in shown and "Aldermoss" in shown and "$200.00" in shown and "simulated" in shown
    out = acp_desk.ard_acp_buy("kestrel", 2)
    assert "Ordered 2" in out and "matches this purchase" in out and "demo sellers" in out and "simulated" in out
    assert "ACP carries no signed approval" in out and "You approved this purchase here" in out
    assert len(_ep(acp_desk, "kestrel").acp._orders) == 1 and not _ep(acp_desk, "kestrel").checkout._orders  # not a UCP order


def test_the_dialog_shows_the_sellers_checked_terms(acp_desk, monkeypatch):
    shown = []
    monkeypatch.delenv("ARD_APPROVAL", raising=False)
    monkeypatch.setattr(acp_desk, "ask_person", lambda title, text, *a, **k: shown.append(text) or True)
    acp_desk.ard_acp_find("badges")
    acp_desk.ard_acp_buy("kestrel", 1)
    (text,) = shown
    assert "Kestrelwick" in text and "$200.00" in text and "signed terms (SHA-256" in text and "signature checks out" in text and "Kestrelwick Badge Works (signing key" in text and "history_card/2" in text


def test_no_yes_completes_nothing(acp_desk, monkeypatch):
    monkeypatch.delenv("ARD_APPROVAL", raising=False)
    monkeypatch.setattr(acp_desk, "ask_person", lambda *a, **k: False)
    acp_desk.ard_acp_find("badges")
    out = acp_desk.ard_acp_buy("alder", 1)
    assert out.startswith("REFUSED:") and "Not approved" in out
    assert not _ep(acp_desk, "alder").acp._orders


def test_buy_before_find_names_the_step(acp_desk):
    out = acp_desk.ard_acp_buy("alder", 1)
    assert out.startswith("REFUSED:") and "Search first" in out and "ard_acp_find" not in out


def test_one_search_orders_an_offer_once(acp_desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    acp_desk.ard_acp_find("badges")
    assert "Ordered 1" in acp_desk.ard_acp_buy("kestrel", 1)
    assert "Search first" in acp_desk.ard_acp_buy("kestrel", 1)
    assert len(_ep(acp_desk, "kestrel").acp._orders) == 1


def test_a_missing_history_card_does_not_stop_the_order(acp_desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")

    def broken(shared):
        raise RuntimeError("the History card was not built")
    acp_desk.session().maya.card_bundle = broken
    acp_desk.ard_acp_find("badges")
    out = acp_desk.ard_acp_buy("kestrel", 1)
    assert "Ordered 1" in out and "matches this purchase" in out


def test_the_sellers_owner_is_told_of_an_acp_order_in_its_own_words_and_the_order_is_then_delivered(acp_desk, monkeypatch, tmp_path):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    import types
    acp_desk.ard_acp_find("badges")
    acp_desk.ard_acp_buy("kestrel", 1)
    ep = _ep(acp_desk, "kestrel")
    lines = acp_desk._ucp_order_lines(types.SimpleNamespace(home=ep.home, name="kestrel"))
    (line,) = lines
    assert line.startswith("Order placed through your ACP checkout:") and "payment is simulated" in line
    assert "does not count this order" in line and "UCP" not in line
    out = acp_desk.ard_acp_order("kestrel")  # the window shipped it (simulated) when it told its owner
    assert "marked order" in out and "delivered. The delivery is simulated" in out and "still match" in out


def test_order_status_before_a_purchase_says_none_and_a_closed_window_is_said(acp_desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    assert "This window has no order with kestrel" in acp_desk.ard_acp_order("kestrel")
    acp_desk.ard_acp_find("badges")
    acp_desk.ard_acp_buy("kestrel", 1)
    assert "has not marked order" in acp_desk.ard_acp_order("kestrel")
    monkeypatch.setattr(acp_desk, "_window_running", lambda entry, strict=False: False)
    assert "could not be checked just now (its window is not running)" in acp_desk.ard_acp_order("kestrel")


def test_a_closed_seller_is_left_out_of_the_search(acp_desk, monkeypatch):
    monkeypatch.setattr(acp_desk, "_window_running", lambda entry, strict=False: entry["id"] != "kestrel")
    out = acp_desk.ard_acp_find("badges")
    assert "Kestrelwick Badge Works: the seller's window is not running, so it is left out" in out and "Aldermoss" in out
    out = acp_desk.ard_acp_buy("kestrel", 1)  # #2648: the closed window is what is said, not a tool to call
    assert out.startswith("REFUSED:") and "window is not running" in out and "ard_" not in out


def test_the_evidence_pages_are_served_through_ard_get_and_the_profile_only_at_its_exact_address(acp_desk):
    from ucp import client
    import link

    ep = _ep(acp_desk, "alder")
    get = client.signed_ard(ep.url, link.deal_key(None))
    assert "org.agentactioncapsule.evidence_link@2026-12-22" in get("/.well-known/acp.json")
    assert json.loads(get(ep.acp.profile_path))["type"] == "evidence-profile/1"
    with pytest.raises(Exception, match="no such page"):
        get("/acp/evidence-profiles/ep_" + "0" * 32 + ".json")  # no list of profiles, no guessing


def test_the_ucp_purchase_beside_it_is_unchanged(acp_desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    acp_desk.ard_ucp_find("badges")
    out = acp_desk.ard_ucp_buy("kestrel", 1)
    assert "Ordered 1" in out and "mandate" in out
    assert len(_ep(acp_desk, "kestrel").checkout._orders) == 1 and not _ep(acp_desk, "kestrel").acp._orders


def test_acp_show_prints_what_the_seller_serves_after_a_purchase(acp_desk, monkeypatch):
    import re

    from acp import show
    from test_ucp_tools import KEY
    from acp import exchange
    from ucp import show as ucp_show

    monkeypatch.setenv("ARD_APPROVAL", "none")
    acp_desk.ard_acp_find("badges")
    out = acp_desk.ard_acp_buy("kestrel", 1)
    deal = re.search(r"deal (deal-[0-9a-f]{12,32})", out).group(1)
    ep = _ep(acp_desk, "kestrel")
    monkeypatch.setattr(ucp_show, "url_of", lambda seller: ep.url)
    monkeypatch.setattr(ucp_show, "key", lambda: KEY)
    assert json.loads(show.show("discovery", "kestrel"))["capabilities"]["extensions"][0]["name"].endswith("@2026-12-22")
    assert json.loads(show.show("record", "kestrel", deal))["record"]["deal_id"] == deal
    sess = json.loads(show.show("session", "kestrel", deal))
    assert sess["status"] == "completed" and sess["order"]["evidence_link"] == {"deal_id": deal}
    assert exchange.read("A4")  # the purchase logged its exchanges for `steps`
    assert json.loads(show.show("profile", "kestrel"))["type"] == "evidence-profile/1"
    assert "acp_complete_checkout_session" in show.steps("A4", full=True)
