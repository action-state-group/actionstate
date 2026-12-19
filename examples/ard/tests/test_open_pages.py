# SPDX-License-Identifier: Apache-2.0
"""A card or receipt page opens in the browser only in a person's run (#465): ``pages.open_page`` runs ``open`` only on
``ARD_OPEN_PAGES=1``, which ``goose/open-windows.py`` puts only in the recipes it opens in Goose Desktop. Agent runs,
tests, the goose command line (``--print``) and scripts/skills-check.sh leave it unset, so they write the page and never call
``open``. No browser runs: ``subprocess.run`` is recorded."""
from __future__ import annotations

import base64
import importlib.util
import json
import os
import types
from pathlib import Path

import pytest

import pages
import wire
from cast import HELD_FROM

HERE = Path(__file__).resolve().parents[1]
_spec = importlib.util.spec_from_file_location("open_windows_pages", HERE / "goose" / "open-windows.py")
ow = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(ow)


@pytest.fixture
def opened(monkeypatch):
    made = []
    monkeypatch.setattr(pages.subprocess, "run",
                        lambda cmd, **kw: made.append(list(cmd)) or types.SimpleNamespace(returncode=0))
    return made


@pytest.mark.parametrize("value", [None, "0", "", "true", "yes"])
def test_a_page_is_written_but_not_opened_unless_the_run_says_1(opened, monkeypatch, tmp_path, value):
    if value is None:
        monkeypatch.delenv("ARD_OPEN_PAGES", raising=False)
    else:
        monkeypatch.setenv("ARD_OPEN_PAGES", value)
    assert pages.open_page(tmp_path / "page.html") is False
    assert opened == []


def test_a_persons_run_opens_the_page(opened, monkeypatch, tmp_path):
    monkeypatch.setenv("ARD_OPEN_PAGES", "1")
    assert pages.open_page(tmp_path / "page.html") is True
    assert opened == [["open", str(tmp_path / "page.html")]]


def test_the_tests_themselves_never_carry_it():
    # conftest drops it, so a shell that exported ARD_OPEN_PAGES=1 opens nothing from a test run
    assert "ARD_OPEN_PAGES" not in os.environ


@pytest.fixture
def env(monkeypatch):
    monkeypatch.setenv("CAPSULE_ENGINE", "/bin/true")
    monkeypatch.setenv("ARD_EVIDENCEBOOK", "/nonexistent/evidencebook")
    monkeypatch.setenv("CAPSULECTL_DEAL", "/opt/capsulectl-deal")
    monkeypatch.setattr(ow.envhelp, "message", lambda *a, **k: None)


def _server_env(link: str) -> list[str]:
    config = link.split("config=", 1)[1]
    recipe = json.loads(base64.urlsafe_b64decode(config + "=" * (-len(config) % 4)))
    return recipe["extensions"][0]["args"]


@pytest.mark.parametrize("value, opens", [(None, False), ("0", False), ("1", True)])
def test_printed_recipes_open_pages_only_when_the_shell_says_1(env, monkeypatch, capsys, value, opens):
    # --print is the goose command line's and an agent's path: its windows write pages and open none by default
    if value is not None:
        monkeypatch.setenv("ARD_OPEN_PAGES", value)
    assert ow.main(["--print"]) == 0
    links = capsys.readouterr().out.split()
    assert len(links) == 4
    for link in links:
        assert f"ARD_OPEN_PAGES={1 if opens else 0}" in _server_env(link)


@pytest.mark.parametrize("value, desktop, opens", [(None, True, True), ("1", True, True), ("0", True, False),
                                                    (None, False, False), ("0", False, False), ("1", False, True)])
def test_opens_pages(monkeypatch, value, desktop, opens):
    if value is not None:
        monkeypatch.setenv("ARD_OPEN_PAGES", value)
    assert ow.opens_pages(desktop=desktop) is opens


def test_a_recipe_says_1_only_when_asked_and_0_otherwise(env):
    # 0 is written, not left out: env(1) adds to the environment it inherits, so a window Goose starts from a process
    # that carries ARD_OPEN_PAGES=1 still opens nothing unless its recipe says 1
    for role in ("alder", "kestrel", "adjudicator", "maya"):
        on = [a for a in ow.recipe(role, "fake", open_pages=True)["extensions"][0]["args"] if a.startswith("ARD_OPEN_PAGES")]
        off = [a for a in ow.recipe(role, "fake")["extensions"][0]["args"] if a.startswith("ARD_OPEN_PAGES")]
        assert on == ["ARD_OPEN_PAGES=1"] and off == ["ARD_OPEN_PAGES=0"]


def test_a_window_started_from_a_process_with_1_still_opens_nothing_when_its_recipe_says_0(env, tmp_path):
    # the window's server runs as the recipe says: /usr/bin/env <assignments> python desktop_server.py
    import subprocess
    import sys
    args = ow.recipe("maya", "fake")["extensions"][0]["args"]
    assignments = [a for a in args if "=" in a and not a.startswith("/")]
    probe = "import os; print(os.environ.get('ARD_OPEN_PAGES'))"
    run = subprocess.run(["/usr/bin/env", *assignments, sys.executable, "-c", probe], capture_output=True, text=True,
                         env={**os.environ, "ARD_OPEN_PAGES": "1"}, stdin=subprocess.DEVNULL, timeout=30)
    assert run.stdout.strip() == "0"


@pytest.mark.parametrize("value, opens", [(None, False), ("1", True)])
def test_the_card_page_tool_gives_its_path_only_when_not_opened(opened, monkeypatch, tmp_path, value, opens):
    import desktop_server as ds
    if value is not None:
        monkeypatch.setenv("ARD_OPEN_PAGES", value)
    page = tmp_path / "history.html"
    monkeypatch.setattr(ds, "ROLE", "alder")
    monkeypatch.setattr(ds, "_own", lambda: (types.SimpleNamespace(), "Alder Print Co."))
    monkeypatch.setattr(pages, "card_page", lambda *a, **k: page)
    out = ds.ard_open_card_page()
    # #642: opened, the person-facing line names no path and carries no instruction for the agent; the path stays only
    # when nothing opened (the person needs it then)
    assert (str(page) in out) is not opens and ("written (not opened)" in out) is not opens
    assert "do not copy" not in out.lower() and "nothing else is needed" not in out
    assert "never copy or link the file" in ds.ard_open_card_page.__doc__
    assert opened == ([["open", str(page)]] if opens else [])


def test_in_marys_window_a_seller_named_opens_that_sellers_fetched_card_as_a_page(monkeypatch, tmp_path):
    import desktop_server as ds
    page = tmp_path / "alder-card.html"
    read = types.SimpleNamespace(signer="ab" * 32, file=tmp_path / "c.json")
    deal = types.SimpleNamespace(seller="alder", seller_key="ab" * 32)
    s = types.SimpleNamespace(home=tmp_path, maya=object(), evidence={"alder": types.SimpleNamespace(read=read, listing=("Alder Print Co.", "ab" * 32))}, deals=[deal])
    made = []
    monkeypatch.setattr("buyer.agreed_deals", lambda maya, deals: list(deals))  # Alder agreed that deal
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    (tmp_path / HELD_FROM).write_text("0")  # a seed that finished
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(pages, "received_card_page", lambda *a, **k: made.append((a, k)) or page)
    out = ds.ard_open_card_page("Alder")
    # the card she fetched and checked, her own deals for the name, and the seed's sample count of a seller seeded here
    # and the listing she fetched it by (#813); not a hosted seller, so its held-from record still splits the counts
    assert [(a, {k: v for k, v in kw.items() if k != "on_drawn"}) for a, kw in made] == [
        ((s.maya, read, "alder", [deal], 15, ("Alder Print Co.", "ab" * 32)), {"hosted": False})]
    assert out.startswith("Alder Print Co.'s History card page") and out.endswith(f": {page}")


def test_a_card_page_on_a_home_whose_seed_did_not_finish_is_given_no_sample_count(monkeypatch, tmp_path):
    import desktop_server as ds
    read = types.SimpleNamespace(signer="ab" * 32, file=tmp_path / "c.json")
    s = types.SimpleNamespace(home=tmp_path, maya=object(), evidence={"alder": types.SimpleNamespace(read=read, listing=None)}, deals=[])
    made = []
    monkeypatch.setenv("ARD_HOME", str(tmp_path))  # no sample-held-from: the seed stopped before every sample was made
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(pages, "received_card_page", lambda *a, **k: made.append((a, k)) or tmp_path / "p.html")
    ds.ard_open_card_page("alder")
    assert [(a, {k: v for k, v in kw.items() if k != "on_drawn"}) for a, kw in made] == [
        ((s.maya, read, "alder", [], None, None), {"hosted": False})]


@pytest.mark.parametrize("zone, hosted_link, want", [(None, True, 15), ("YZhang.io.", True, 15), ("example.org", True, None),
                                                     (None, False, None)],
                         ids=["the demo's own zone", "the same zone written another way", "another zone", "not a hosted link"])
def test_only_the_demos_own_hosted_sellers_card_page_is_given_their_sample_count(monkeypatch, tmp_path, zone, hosted_link, want):
    import desktop_server as ds
    import dnsaid
    import link
    read = types.SimpleNamespace(signer="ab" * 32, file=tmp_path / "c.json")
    maya = types.SimpleNamespace(name="maya")
    s = types.SimpleNamespace(home=tmp_path, maya=maya, evidence={"alder": types.SimpleNamespace(read=read, listing=None)}, deals=[])
    made = []
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv(dnsaid.ENV_SELLERS, "hosted")
    monkeypatch.delenv(dnsaid.ENV_DOMAIN, raising=False)
    if zone:
        monkeypatch.setenv(dnsaid.ENV_DOMAIN, zone)
    monkeypatch.setattr(link, "hosted", lambda me, seller: hosted_link and (me, seller) == ("maya", "alder"))
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(pages, "received_card_page", lambda *a, **k: made.append((a, k)) or tmp_path / "p.html")
    ds.ard_open_card_page("alder")
    assert [(a, {k: v for k, v in kw.items() if k != "on_drawn"}) for a, kw in made] == [
        ((maya, read, "alder", [], want, None), {"hosted": want is not None})]


def test_a_seller_not_yet_fetched_or_not_known_is_refused_with_the_next_step(monkeypatch):
    import desktop_server as ds
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(evidence={}, entries=[{"id": "alder"}], deals=[]))
    assert "has not been fetched and checked yet" in ds.ard_open_card_page("alder") and ds.ard_open_card_page("alder").startswith("REFUSED")
    assert "unknown seller" in ds.ard_open_card_page("nobody")


@pytest.mark.parametrize("value, opens", [(None, False), ("1", True)])
def test_the_receipt_page_tool_gives_its_path_only_when_not_opened(opened, monkeypatch, tmp_path, value, opens):
    import desktop_server as ds
    import receipt
    if value is not None:
        monkeypatch.setenv("ARD_OPEN_PAGES", value)
    page = tmp_path / "receipt.html"
    monkeypatch.setattr(ds, "ROLE", "alder")  # a seller: the page line alone, no ruling lines after it
    monkeypatch.setattr(ds, "_own_deal", lambda: (types.SimpleNamespace(log=lambda line: None), "Alder Print Co.",
                                                  "deal-0123456789abcdef"))
    monkeypatch.setattr(receipt, "receipt_page", lambda *a, **k: page)
    out = ds.ard_open_receipt_page()
    assert (str(page) in out) is not opens and ("written (not opened)" in out) is not opens  # #642: see the card page's
    assert "do not copy" not in out.lower() and "nothing else is needed" not in out
    assert "never copy or link the file" in ds.ard_open_receipt_page.__doc__
    assert opened == ([["open", str(page)]] if opens else [])


def test_a_reopened_window_does_not_count_an_offer_withdrawn_unanswered(monkeypatch, tmp_path):
    """A reopened window loads every offer Maya sent (deals_from_notes). One withdrawn unanswered has no agreement from the
    seller, so it names no one: the card page is given no deal, and keeps saying the name is only the listing's."""
    import buyer
    import desktop_server as ds
    note = {"statement": {"deal_id": "deal-1", "seller_name": "alder", "seller": "ab" * 32, "price_msat": 1, "offer": "o",
                          "rail": "lightning", "me": "maya"}}
    maya = types.SimpleNamespace(notes=lambda kind: [note] if kind == buyer.DEAL_OPENED else [],
                                 deals=lambda: [{"deal_id": "deal-1", "state": "cancelled", "log_id": ""}])  # no book
    deals = buyer.deals_from_notes(maya)
    assert [d.seller for d in deals] == ["alder"]
    read = types.SimpleNamespace(signer="ab" * 32, file=tmp_path / "c.json")
    s = types.SimpleNamespace(home=tmp_path, maya=maya, deals=deals,
                              evidence={"alder": types.SimpleNamespace(read=read, listing=("Alder Print Co.", "ab" * 32))})
    made = []
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(pages, "received_card_page", lambda *a, **k: made.append(a) or tmp_path / "p.html")
    ds.ard_open_card_page("alder")
    assert made[0][3] == []


@pytest.mark.parametrize("seller_deals, opened, says", [
    ([("alder", "d1")], "2026-12-03T01:46:00Z", True),
    ([("alder", "d1")], "2026-12-03T01:40:00Z", False),
    ([("alder", "d2")], "2026-12-03T01:46:00Z", False),
    ([("kestrel", "d1")], "2026-12-03T01:46:00Z", False)],
    ids=["older card", "later card", "no agreement file", "a deal with another seller"])
def test_the_tool_says_when_the_card_was_signed_before_her_deal_with_that_seller(monkeypatch, tmp_path, capsys,
                                                                                 seller_deals, opened, says):
    import desktop_server as ds
    doc = json.loads((Path(__file__).parent / "fixtures" / "kestrel-card-11-deals.json").read_text())
    key = doc["records"][0]["key_id"]
    mine = [types.SimpleNamespace(seller=seller, seller_key=key, deal_id=i, me="maya") for seller, i in seller_deals]
    arrived = wire.path(tmp_path, "maya", "d1", "agree")  # the seller's agreement, at the time it reached her
    wire.write_atomic(arrived, b"{}")
    os.utime(arrived, (pages._epoch(opened),) * 2)
    s = types.SimpleNamespace(home=tmp_path, maya=object(), deals=mine,
                              evidence={"alder": types.SimpleNamespace(read=object(), listing=None)})
    monkeypatch.setattr("buyer.agreed_deals", lambda maya, deals: list(deals))
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(pages, "open_page", lambda p: True)
    monkeypatch.setattr(pages, "received_card_page", lambda *a, on_drawn, **k: on_drawn(doc) or tmp_path / "p.html")
    ds._open_card_page("alder")
    out = capsys.readouterr().out
    assert ("This page is from before your latest deal with Alder Print Co., so that deal may not be on it yet." in out) is says


def _adjudicator_window(monkeypatch, cases, page):
    """The adjudicator's window with ``cases`` and a receipt_page that returns ``page`` (#1768)."""
    import desktop_server as ds
    import receipt

    drawn = []
    a = types.SimpleNamespace(party=types.SimpleNamespace(log=lambda line: None), cases=lambda: cases)
    monkeypatch.setattr(ds, "ROLE", "adjudicator")
    monkeypatch.setattr(ds, "_adjudicator", lambda: a)
    monkeypatch.setattr(ds, "_settle", lambda adjudicator, got: got)
    monkeypatch.setattr(receipt, "receipt_page", lambda *args, **kw: drawn.append((args, kw)) or page)
    return ds, drawn


@pytest.mark.parametrize("value, opens", [(None, False), ("1", True)])
def test_the_adjudicators_case_page_is_the_latest_cases_deal_page_and_gives_its_path_only_when_not_opened(
        opened, monkeypatch, tmp_path, value, opens):
    """#1768: ``ard_open_case_page`` draws capsulectl's page of the adjudicator's copy of the latest disputed deal."""
    if value is not None:
        monkeypatch.setenv("ARD_OPEN_PAGES", value)
    page = tmp_path / "case.html"
    page.write_text("<html></html>")
    ds, drawn = _adjudicator_window(monkeypatch, [{"deal_id": "deal-aaaaaaaa11"}, {"deal_id": "deal-bbbbbbbb22"}], page)
    out = ds.ard_open_case_page()
    assert drawn[0][0][2] == "deal-bbbbbbbb22" and drawn[0][1]["seller"] is False
    assert out.strip() == ("The case page opened in the browser." if opens else f"The case page was written (not opened): {page}")
    assert opened == ([["open", str(page)]] if opens else [])


def test_the_case_page_takes_a_deal_number_and_names_the_cases_when_it_matches_none_or_two(monkeypatch, tmp_path):
    page = tmp_path / "case.html"
    page.write_text("<html></html>")
    ds, drawn = _adjudicator_window(monkeypatch, [{"deal_id": "deal-aaaaaaaa11"}, {"deal_id": "deal-aaaaaaaa22"}], page)
    ds.ard_open_case_page("aaaaaaaa22")
    assert drawn[0][0][2] == "deal-aaaaaaaa22"
    assert "No case matches 'zzzz'. Cases in this window: aaaaaaaa, aaaaaaaa." in ds.ard_open_case_page("zzzz")
    assert "More than one case matches 'aaaaaaaa'. Cases in this window: aaaaaaaa, aaaaaaaa." in ds.ard_open_case_page("aaaaaaaa")
    assert len(drawn) == 1


def test_the_case_page_says_so_when_there_is_no_case_and_when_capsulectl_refuses(monkeypatch, tmp_path):
    import receipt

    ds, _ = _adjudicator_window(monkeypatch, [], tmp_path / "x.html")
    assert ds.ard_open_case_page().strip() == ds.NO_CASE_LINE
    ds, _ = _adjudicator_window(monkeypatch, [{"deal_id": "deal-aaaaaaaa11"}], tmp_path / "x.html")

    def refuse(*args, **kw):
        raise receipt.ReceiptError("raw refusal with /secret/path")
    monkeypatch.setattr(receipt, "receipt_page", refuse)
    out = ds.ard_open_case_page()
    assert out.startswith("No case page was written") and "/secret/path" not in out


def test_the_case_page_names_the_adjudicators_book_when_a_stamp_could_not_be_made(monkeypatch, tmp_path):
    """Sherlock2 on #1768: the stamp refusal reads "the adjudicator's book has records newer than its last stamp", not "it"."""
    import receipt

    ds, _ = _adjudicator_window(monkeypatch, [{"deal_id": "deal-aaaaaaaa11"}], tmp_path / "x.html")

    def refuse(*args, **kw):
        raise receipt.ReceiptError("report refused: records after its last checkpoint")
    monkeypatch.setattr(receipt, "receipt_page", refuse)
    assert ds.ard_open_case_page().strip() == ("No case page was written: the adjudicator's book has records newer than its "
                                               "last stamp, and a new stamp could not be made.")
