# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#582: ``ard_show_receipt`` takes an optional deal number (the 8 characters a receipt prints) so
Maya reads an earlier deal's receipt fresh after a second purchase; with none it reads the latest deal as before. An
unknown or ambiguous number shows no receipt and names the deals there are. ``receipt.receipt_text`` is a stand-in."""
from __future__ import annotations

import types

import pytest

import desktop_server as ds
import receipt

FIRST = types.SimpleNamespace(deal_id="deal-71ccc09d00000001", seller="alder")
SECOND = types.SimpleNamespace(deal_id="deal-71ccc0ff00000002", seller="kestrel")
THIRD = types.SimpleNamespace(deal_id="deal-c139be6c00000003", seller="alder")


@pytest.fixture
def window(monkeypatch):
    deals = [FIRST, SECOND, THIRD]
    p = types.SimpleNamespace()
    shown = []
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Maya", deals[-1].deal_id))
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(latest=lambda key=None: deals[-1], deals=deals))
    monkeypatch.setattr(ds, "_real", lambda: False)
    monkeypatch.setitem(ds.SELLERS, "alder", {**ds.SELLERS.get("alder", {}), "label": "Alder Print Co."})
    monkeypatch.setitem(ds.SELLERS, "kestrel", {**ds.SELLERS.get("kestrel", {}), "label": "Kestrel Print"})
    monkeypatch.setattr(receipt, "receipt_text", lambda p, name, deal_id, **kw: (
        shown.append((deal_id, kw["counterparty"])) or f"receipt {deal_id[5:13]}"))
    return shown


def test_no_number_reads_the_latest_deal(window):
    assert ds.ard_show_receipt() == "receipt c139be6c"
    assert window == [(THIRD.deal_id, "Alder Print Co.")]


def test_a_number_reads_that_deal_and_its_seller(window):
    assert ds.ard_show_receipt("71ccc0ff") == "receipt 71ccc0ff"
    assert window == [(SECOND.deal_id, "Kestrel Print")]


def test_a_number_carries_that_deals_own_guest_flag_not_the_latest_deals(window, monkeypatch):  # #990
    guests = []
    monkeypatch.setattr(ds.link, "hosted", lambda me, seller: seller == "kestrel")  # SECOND's; the latest deal is Alder's
    monkeypatch.setattr(receipt, "receipt_text", lambda p, name, deal_id, **kw: guests.append(kw["guest"]) or "receipt")
    ds.ard_show_receipt("71ccc0ff")
    ds.ard_show_receipt()
    assert guests == [True, False]


def test_the_receipt_page_carries_the_shown_deals_own_guest_flag(window, monkeypatch):  # #990
    import pages
    guests = []
    def report(deal_id):
        raise ds.pt.Refused("no report here: only the page is under test")
    ds._own_deal()[0].log, ds._own_deal()[0].report = (lambda *_: None), report
    monkeypatch.setattr(ds.link, "hosted", lambda me, seller: seller == "kestrel")  # SECOND's; the latest deal is Alder's
    monkeypatch.setattr(receipt, "receipt_page", lambda p, name, deal_id, **kw: guests.append((deal_id, kw["guest"])) or "page")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    monkeypatch.setattr(ds, "_rail_name", lambda: "fake")
    for said in ("", "71ccc0ff"):
        assert ds.ard_open_receipt_page(said) == "Your receipt page opened in the browser."
    assert guests == [(THIRD.deal_id, False), (SECOND.deal_id, True)]


def test_a_number_may_be_shorter_or_carry_the_deal_prefix_and_capitals(window):
    assert ds.ard_show_receipt(" DEAL-C139 ") == "receipt c139be6c"


def test_an_unknown_number_shows_no_receipt_and_names_the_deals(window):
    out = ds.ard_show_receipt("deadbeef")
    assert out == ("No deal is numbered deadbeef, so no receipt is shown; your deals are 71ccc09d (Alder Print Co.), "
                   "71ccc0ff (Kestrel Print), c139be6c (Alder Print Co.).")
    assert window == []


def test_an_ambiguous_number_shows_no_receipt_and_names_the_deals(window):
    out = ds.ard_show_receipt("71ccc0")
    assert out.startswith("More than one deal's number starts with 71ccc0, so no receipt is shown; your deals are 71ccc09d (Alder Print Co.)")
    assert window == []


def test_a_blank_number_is_no_number(window):
    assert ds.ard_show_receipt("  ") == "receipt c139be6c"


@pytest.mark.parametrize("number", ["deal-", "71ccc09d please", "the 71ccc09d deal", "zz"])
def test_an_empty_or_wordy_number_names_no_deal_and_never_falls_back_to_another(window, number):
    out = ds.ard_show_receipt(number)
    assert out.endswith("so no receipt is shown; your deals are 71ccc09d (Alder Print Co.), 71ccc0ff (Kestrel Print), c139be6c (Alder Print Co.)."), out
    assert window == []


def test_the_full_id_names_a_deal_too(window):
    assert ds.ard_show_receipt("deal-71ccc0ff00000002") == "receipt 71ccc0ff"


def test_a_window_with_no_deal_says_so_for_a_number_and_for_none(window, monkeypatch):
    monkeypatch.setattr(ds, "_own_deal", lambda: (types.SimpleNamespace(), "Maya", None))
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(latest=lambda key=None: None, deals=[]))
    assert ds.ard_show_receipt() == "No deal yet, so no receipt."
    assert ds.ard_show_receipt("71ccc09d") == "No deal yet, so no receipt."


def test_a_seller_window_matches_only_its_live_deals(tmp_path, monkeypatch):
    live, sample = "deal-aaaa111100000001", "deal-aaaa222200000002"
    (tmp_path / "handled").mkdir()
    (tmp_path / "handled" / f"{live}.offer").write_text("")
    p = types.SimpleNamespace(dir=tmp_path, deals=lambda: [{"deal_id": live, "version": "x-deal-v1"},
                                                           {"deal_id": sample, "version": "x-deal-v1"}])
    shown = []
    monkeypatch.setattr(ds, "ROLE", "alder")
    monkeypatch.setattr(ds, "_own", lambda: (p, "Alder Print Co."))
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Alder Print Co.", live))
    monkeypatch.setattr(ds, "_real", lambda: False)
    monkeypatch.setattr(receipt, "receipt_text", lambda p, name, deal_id, **kw: shown.append(deal_id) or "receipt")
    assert ds.ard_show_receipt("aaaa1111") == "receipt" and shown == [live]
    out = ds.ard_show_receipt("aaaa2222")  # a deal in its records that it did not take part in: not its receipt
    assert out == "Alder Print Co.: no deal is numbered aaaa2222, so no receipt is shown; your deals are aaaa1111."
    assert shown == [live]


def test_the_page_line_speaks_to_the_buyer_as_your_and_a_seller_adds_the_shop_name(tmp_path, monkeypatch):
    import pages
    page = tmp_path / "receipt.html"
    p = types.SimpleNamespace(log=lambda *_: None, report=lambda d: {"report": {}})
    monkeypatch.setattr(receipt, "receipt_page", lambda *a, **k: page)
    monkeypatch.setattr(pages, "open_page", lambda path: False)
    monkeypatch.setattr(ds, "_rail_name", lambda: "fake")
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Maya", FIRST.deal_id))
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(latest=lambda key=None: FIRST, deals=[]))
    monkeypatch.setitem(ds.SELLERS, "alder", {**ds.SELLERS.get("alder", {}), "label": "Alder Print Co."})
    assert ds.ard_open_receipt_page().startswith("Your receipt page was written (not opened): ")
    monkeypatch.setattr(ds, "ROLE", "alder")
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Alder Print Co.", FIRST.deal_id))
    assert ds.ard_open_receipt_page().startswith("Alder Print Co.: your receipt page was written (not opened): ")


def test_a_long_wordy_number_is_cut_in_the_refusal(window):
    out = ds.ard_show_receipt("the deal with the seller I bought from first please")
    assert "numbered the deal with the seller..., so no receipt" in out and "please" not in out, out


def test_the_receipt_page_tool_names_no_one_in_mayas_window_and_keeps_a_sellers_label_671(monkeypatch):
    import pages
    monkeypatch.setattr(ds, "_rail_name", lambda: "simulated")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    monkeypatch.setattr(receipt, "receipt_page", lambda *a, **k: "page.html")
    monkeypatch.setattr(ds, "_real", lambda: False)
    p = types.SimpleNamespace(log=lambda *a: None, report=lambda d: {})
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(latest=lambda key=None: None, deals=[]))
    monkeypatch.setattr(ds.screens, "ruled_for_buyer", lambda *a: [])
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Maya", None))
    assert ds.ard_open_receipt_page() == "No deal yet, so no receipt page."
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Maya", "deal-71ccc09d00000001"))
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(latest=lambda key=None: FIRST, deals=[FIRST]))
    monkeypatch.setitem(ds.SELLERS, "alder", {**ds.SELLERS.get("alder", {}), "label": "Alder Print Co."})
    assert ds.ard_open_receipt_page().startswith("Your receipt page opened")
    def boom(*a, **k):
        raise receipt.ReceiptError("x")
    monkeypatch.setattr(pages, "open_page", lambda path: False)
    monkeypatch.setattr(receipt, "receipt_page", lambda *a, **k: "page.html")
    assert ds.ard_open_receipt_page().startswith("Your receipt page was written (not opened): page.html")
    monkeypatch.setattr(receipt, "receipt_page", boom)
    monkeypatch.setattr(receipt, "unreadable", lambda exc, who: "why")
    assert ds.ard_open_receipt_page() == "No receipt page was written: why."
    monkeypatch.setattr(ds, "ROLE", "alder")
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Alder Print Co.", None))
    assert ds.ard_open_receipt_page() == "Alder Print Co.: no deal yet, so no receipt page"
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Alder Print Co.", "deal-aaaa111100000001"))
    assert ds.ard_open_receipt_page() == "Alder Print Co.: no receipt page was written: why."


@pytest.mark.parametrize("said", ["99", "deal 99", "deal-99"])
def test_a_wrong_deal_number_is_answered_by_the_tool_in_the_tools_words(window, said):
    # #674 (Steven's run: "deal 99" was answered without a tool call, so the wording was untested): the tool itself, called
    # directly, says no deal has that number and names the deals, and never labels the line "Maya:" in her own window (#671)
    out = ds.ard_show_receipt(said)
    assert out == (f"No deal is numbered {said.strip()}, so no receipt is shown; your deals are 71ccc09d (Alder Print Co.), "
                   "71ccc0ff (Kestrel Print), c139be6c (Alder Print Co.).")
    assert not out.startswith("Maya") and window == []


@pytest.fixture
def page_window(window, monkeypatch):
    """The window above with the page tool's collaborators stood in for: the deal each page was written for, in order."""
    import pages
    written = []
    monkeypatch.setattr(ds, "_rail_name", lambda: "fake")
    monkeypatch.setattr(ds, "_own_deal", lambda: (types.SimpleNamespace(log=lambda *a: None, report=lambda d: {}), "Maya", THIRD.deal_id))
    monkeypatch.setattr(receipt, "receipt_page", lambda p, name, deal_id, **kw: written.append(deal_id) or "page.html")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    monkeypatch.setattr(ds.screens, "ruled_for_buyer", lambda *a: [])
    monkeypatch.setattr(ds.flow, "delivery_record", lambda *a: None)  # the fake party has no folder to read it from
    return written


@pytest.mark.parametrize("said", ["99", "deal 99", "deal-99"])
def test_a_page_request_with_a_wrong_number_is_refused_and_opens_no_page_715(page_window, said):
    # #715 item 1 (Steven's 12-01c re-check 3): "Open the receipt for deal 99 as a page" went to the text tool. The page
    # tool takes the number itself, so the request stays on the page path and a wrong number opens nothing.
    out = ds.ard_open_receipt_page(said)
    assert out == (f"No deal is numbered {said.strip()}, so no receipt is shown; your deals are 71ccc09d (Alder Print Co.), "
                   "71ccc0ff (Kestrel Print), c139be6c (Alder Print Co.).")
    assert page_window == []


def test_a_page_request_with_a_number_opens_that_deals_page_and_none_the_latest_715(page_window):
    assert ds.ard_open_receipt_page("71ccc0ff") == "Your receipt page opened in the browser."
    assert ds.ard_open_receipt_page() == "Your receipt page opened in the browser."
    assert ds.ard_open_receipt_page("  ") == "Your receipt page opened in the browser."
    assert page_window == [SECOND.deal_id, THIRD.deal_id, THIRD.deal_id]


def test_a_page_request_for_an_earlier_deal_names_that_deals_seller_and_an_ambiguous_number_opens_nothing_715(page_window, monkeypatch):
    labels = []
    monkeypatch.setattr(ds.screens, "ruled_for_buyer", lambda rep, label, rec: labels.append(label) or [])
    monkeypatch.setattr(ds.flow, "delivery_record", lambda *a: None)
    ds.ard_open_receipt_page("71ccc0ff")  # SECOND is Kestrel's; the latest deal is Alder's
    ds.ard_open_receipt_page()
    assert labels == ["Kestrel Print", "Alder Print Co."]
    out = ds.ard_open_receipt_page("71ccc0")
    assert out.startswith("More than one deal's number starts with 71ccc0, so no receipt is shown")
    assert page_window == [SECOND.deal_id, THIRD.deal_id]


def test_the_two_receipt_tools_point_each_other_to_the_right_one_715():
    assert "ard_open_receipt_page" in ds.ard_show_receipt.__doc__ and "names a page" in ds.ard_show_receipt.__doc__
    assert "never ard_show_receipt" in ds.ard_open_receipt_page.__doc__
