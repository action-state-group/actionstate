# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#582: ``ard_open_receipt_page`` takes an optional deal number (the 8 characters a receipt prints) so
Maya opens an earlier deal's receipt after a second purchase; with none it opens the latest deal's. An
unknown or ambiguous number opens no page and names the deals there are. ``receipt.receipt_page`` is a stand-in."""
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
    """The buyer's window with the page's collaborators stood in for: the deal of each page written."""
    import pages
    deals = [FIRST, SECOND, THIRD]
    p = types.SimpleNamespace(log=lambda *a: None, report=lambda d: {})
    shown = []
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Maya", deals[-1].deal_id))
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(latest=lambda key=None: deals[-1], deals=deals))
    monkeypatch.setattr(ds, "_rail_name", lambda: "fake")
    monkeypatch.setitem(ds.SELLERS, "alder", {**ds.SELLERS.get("alder", {}), "label": "Aldermoss Badge Works"})
    monkeypatch.setitem(ds.SELLERS, "kestrel", {**ds.SELLERS.get("kestrel", {}), "label": "Kestrelwick Badge Works"})
    monkeypatch.setattr(receipt, "receipt_page", lambda p, name, deal_id, **kw: shown.append(deal_id) or "page.html")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    return shown


def test_the_receipt_page_carries_the_shown_deals_own_guest_flag(window, monkeypatch):  # #990
    import pages
    guests = []
    def report(deal_id):
        raise ds.pt.Refused("no report here: only the page is under test")
    ds._own_deal()[0].log, ds._own_deal()[0].report = (lambda *_: None), report
    monkeypatch.setattr(ds.link, "hosted", lambda me, seller: seller == "kestrel")  # SECOND's; the latest deal is Aldermoss's
    monkeypatch.setattr(receipt, "receipt_page", lambda p, name, deal_id, **kw: guests.append((deal_id, kw["guest"])) or "page")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    monkeypatch.setattr(ds, "_rail_name", lambda: "fake")
    for said in ("", "71ccc0ff"):
        assert ds.ard_open_receipt_page(said) == "Your receipt page opened in the browser."
    assert guests == [(THIRD.deal_id, False), (SECOND.deal_id, True)]


def test_no_number_opens_the_latest_deals_page_and_a_number_that_deals(window):
    for said in ("", "  ", "71ccc0ff", " DEAL-C139 ", "deal-71ccc0ff00000002"):
        assert ds.ard_open_receipt_page(said) == "Your receipt page opened in the browser."
    assert window == [THIRD.deal_id] * 2 + [SECOND.deal_id, THIRD.deal_id, SECOND.deal_id]


@pytest.mark.parametrize("said", ["deadbeef", "99", "deal 99", "deal-99", "deal-", "71ccc09d please", "zz"])
def test_a_wrong_number_opens_no_page_and_names_the_deals(window, said):  # #674, #715
    out = ds.ard_open_receipt_page(said)
    assert out == (f"No deal is numbered {said}, so no receipt is shown; your deals are 71ccc09d (Aldermoss Badge Works), "
                   "71ccc0ff (Kestrelwick Badge Works), c139be6c (Aldermoss Badge Works).")
    assert window == []


def test_an_ambiguous_number_opens_no_page_and_names_the_deals(window):
    out = ds.ard_open_receipt_page("71ccc0")
    assert out.startswith("More than one deal's number starts with 71ccc0, so no receipt is shown; your deals are 71ccc09d (Aldermoss Badge Works)")
    assert window == []


def test_a_long_wordy_number_is_cut_in_the_refusal(window):
    out = ds.ard_open_receipt_page("the deal with the seller I bought from first please")
    assert "numbered the deal with the seller..., so no receipt" in out and "please" not in out, out


def test_a_window_with_no_deal_says_so_for_a_number_and_for_none(window, monkeypatch):
    monkeypatch.setattr(ds, "_own_deal", lambda: (types.SimpleNamespace(), "Maya", None))
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(latest=lambda key=None: None, deals=[]))
    assert ds.ard_open_receipt_page() == "No deal yet, so no receipt page."
    assert ds.ard_open_receipt_page("71ccc09d") == "No deal yet, so no receipt."


@pytest.mark.parametrize("role,label", [("alder", "Aldermoss Badge Works"), ("kestrel", "Kestrelwick Badge Works")])
def test_a_seller_window_opens_an_earlier_live_deal_and_never_a_sample(tmp_path, monkeypatch, role, label):
    import pages
    old, new, sample = "deal-aaaa111100000001", "deal-bbbb111100000003", "deal-aaaa222200000002"
    (tmp_path / "handled").mkdir()
    for live in (old, new):
        (tmp_path / "handled" / f"{live}.offer").write_text("")
    p = types.SimpleNamespace(dir=tmp_path, deals=lambda: [{"deal_id": d, "version": "x-deal-v1"} for d in (sample, old, new)])
    shown = []
    monkeypatch.setattr(ds, "ROLE", role)
    monkeypatch.setattr(ds, "_own", lambda: (p, label))
    monkeypatch.setattr(ds, "seller", lambda: types.SimpleNamespace(party=p, label=label))
    monkeypatch.setattr(ds, "_rail_name", lambda: "fake")
    monkeypatch.setattr(receipt, "receipt_page", lambda p, name, deal_id, **kw: shown.append(deal_id) or "page.html")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    opened = f"{label}: your receipt page opened in the browser."
    assert ds.ard_open_receipt_page("aaaa1111") == opened and ds.ard_open_receipt_page() == opened
    out = ds.ard_open_receipt_page("aaaa2222")  # a deal in its records that it did not take part in: not its receipt
    assert out == f"{label}: no deal is numbered aaaa2222, so no receipt is shown; your deals are aaaa1111, bbbb1111."
    assert shown == [old, new]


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
    monkeypatch.setitem(ds.SELLERS, "alder", {**ds.SELLERS.get("alder", {}), "label": "Aldermoss Badge Works"})
    assert ds.ard_open_receipt_page().startswith("Your receipt page was written (not opened): ")
    monkeypatch.setattr(ds, "ROLE", "alder")
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Aldermoss Badge Works", FIRST.deal_id))
    assert ds.ard_open_receipt_page().startswith("Aldermoss Badge Works: your receipt page was written (not opened): ")


def test_the_receipt_page_tool_names_no_one_in_mayas_window_and_keeps_a_sellers_label_671(monkeypatch):
    import pages
    monkeypatch.setattr(ds, "_rail_name", lambda: "simulated")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    monkeypatch.setattr(receipt, "receipt_page", lambda *a, **k: "page.html")
    monkeypatch.setattr(ds, "_real", lambda: False)
    p = types.SimpleNamespace(log=lambda *a: None, report=lambda d: {})
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(latest=lambda key=None: None, deals=[]))
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Maya", None))
    assert ds.ard_open_receipt_page() == "No deal yet, so no receipt page."
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Maya", "deal-71ccc09d00000001"))
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(latest=lambda key=None: FIRST, deals=[FIRST]))
    monkeypatch.setitem(ds.SELLERS, "alder", {**ds.SELLERS.get("alder", {}), "label": "Aldermoss Badge Works"})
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
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Aldermoss Badge Works", None))
    assert ds.ard_open_receipt_page() == "Aldermoss Badge Works: no deal yet, so no receipt page"
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Aldermoss Badge Works", "deal-aaaa111100000001"))
    assert ds.ard_open_receipt_page() == "Aldermoss Badge Works: no receipt page was written: why."


def test_a_seller_named_by_the_buyer_opens_that_sellers_deal_never_the_latest_anothers(window, monkeypatch):
    deals = [FIRST, SECOND, THIRD]  # the latest is Aldermoss's
    latest = lambda key=None: next((d for d in reversed(deals) if key in (None, d.seller)), None)
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(latest=latest, deals=deals))
    assert ds.ard_open_receipt_page(seller="kestrel") == "Your receipt page opened in the browser."
    assert window == [SECOND.deal_id]
    deals.remove(SECOND)
    assert ds.ard_open_receipt_page(seller="kestrel") == "No deal with Kestrelwick Badge Works yet, so no receipt page."
    assert len(window) == 1


def test_an_earlier_deal_with_no_number_is_asked_for_never_guessed(window):
    out = ds.ard_open_receipt_page(earlier=True)
    assert "say which deal by its number" in out.lower() and window == []
    assert all(d.deal_id[5:13] in out for d in (FIRST, SECOND, THIRD)), out
    assert ds.ard_open_receipt_page(seller="kestrel", earlier=True) == "There is no earlier deal, so no receipt page."
    assert window == []


def test_a_seller_is_told_to_call_the_page_tool_first_and_say_its_line_only():
    """Hand runs of 58c1361 and fcb4b59: the seller's agent narrated how the tool treats a name, and repeated the card's
    summary after the page line. Its first message gives the rule and nothing about names to narrate."""
    import runpy
    from pathlib import Path

    prompt = runpy.run_path(str(Path(ds.__file__).parent / "goose" / "open-windows.py"))["SELLER_PROMPT"]
    assert "not my History card, call the page tool before writing anything, then say only its line" in prompt
    assert "that one line still comes once, before the first call" in prompt
    assert "no card summary and no counts" in prompt
    # the one line written first, for the person's own History card only, is the same everywhere it is told (#2838)
    wait = "Making your History card. This can take up to a minute, so it includes your latest deals."
    skills = Path(ds.__file__).parents[2] / "skills"
    for text in (prompt, Path(ds.__file__).read_text(), *((skills / s / n).read_text() for s in (
            "sell-with-evidence", "buy-with-evidence") for n in ("SKILL.md", "AGENTS.md"))):
        assert wait in text
    assert wait in runpy.run_path(str(Path(ds.__file__).parent / "goose" / "open-windows.py"))["PARTIES"]["maya"]["prompt"]
    # the receipt's line (#2033) is the buyer's alone: every place the buyer is told it has it, no seller's does
    receipt = "Opening your receipt. This can take up to a minute, because it waits for the witness's time."
    maya = runpy.run_path(str(Path(ds.__file__).parent / "goose" / "open-windows.py"))["PARTIES"]["maya"]["prompt"]
    for text in (maya, Path(ds.__file__).read_text(), (skills / "buy-with-evidence" / "SKILL.md").read_text(),
                 (skills / "buy-with-evidence" / "AGENTS.md").read_text()):
        assert receipt in text.replace("\n    ", " ")
    assert receipt not in prompt and receipt not in (skills / "sell-with-evidence" / "SKILL.md").read_text()
    assert "so call no page tool in this first reply" in prompt  # its first turn opens no page (hand run of 81ae007)
    skill = (Path(ds.__file__).parents[2] / "skills" / "sell-with-evidence" / "SKILL.md").read_text()
    assert "remark on the name" not in skill and "name changes nothing" not in skill
