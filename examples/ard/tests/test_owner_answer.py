"""The owner's answer in a seller window comes back with the next watch, once (actionstate#3871)."""

from __future__ import annotations

import html

import pytest

pytest.importorskip("mcp")
import desktop_server as ds
import pages

APPROVED = "You approved your offer-terms file abcdef012345: your shop sealed its digest"
NOT_APPROVED = "You did not approve your offer-terms file"


class Shop:
    """A seller window's agent with a terms file its owner has not approved."""

    def __init__(self):
        self.log: list[str] = []
        self.b = type("B", (), {"p": None, "t": type("T", (), {"auto_agree": {}, "digest": "abcdef0123456789"})(),
                                "claims": lambda self: [], "owner_questions": lambda self: []})()

    def say(self, line: str) -> None:
        self.log.append(line)


@pytest.fixture
def shop(monkeypatch, tmp_path):
    agent = Shop()
    agent.home, agent.name = tmp_path, "tallbrook"
    monkeypatch.setattr(ds, "seller", lambda: agent)
    monkeypatch.setattr(ds, "_approval_asked", False)
    monkeypatch.setattr(ds, "_watched", 0)
    monkeypatch.setattr(ds, "_ucp_orders_seen", 0)
    monkeypatch.setattr(ds, "_ucp_order_lines", lambda a: [])
    monkeypatch.setattr(ds, "_approval_dialog", lambda t: ("Your offer-terms file", "Approve?"))
    monkeypatch.setattr(ds, "WATCH_S", 0.2)
    monkeypatch.setattr(ds.az, "sealed_digest", lambda p, t: None)
    monkeypatch.setattr(ds.az, "seal_terms", lambda p, t: None)
    return agent


@pytest.mark.parametrize("answer, sentence", [("yes", APPROVED), (ds.NO, NOT_APPROVED), (ds.NO_ANSWER, NOT_APPROVED)])
def test_the_next_watch_brings_the_approval_answer_once(shop, monkeypatch, answer, sentence):
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: answer)
    asked = ds.ard_seller_watch()
    assert asked.count(sentence) == 1  # the call that asked says it, and does not repeat it from the log
    assert ds.ard_seller_watch().count(sentence) == 1
    assert sentence not in ds.ard_seller_watch()


def test_a_watch_that_asked_nothing_logs_nothing(shop, monkeypatch):
    monkeypatch.setattr(ds, "_approval_asked", True)
    ds.ard_seller_watch()
    assert shop.log == []


def test_two_claim_answers_worded_the_same_both_reach_the_activity(monkeypatch, tmp_path):
    # under ARD_NARRATE the two answers read the same: each is its own deal's, so both come with a watch
    import threading

    import flow
    import seller_b as sb

    monkeypatch.setattr(sb, "NARRATE", True)
    agent = object.__new__(flow.SellerAgent)
    agent._lock, agent.log = threading.Lock(), []
    b = object.__new__(sb.SellerB)
    b.dir, b.lines, b.tell = tmp_path, [], agent.event
    b.p = type("P", (), {"log": lambda self, line: None})()
    (tmp_path / "claims").mkdir()
    for deal_id in ("deal-aaaaaaaa1111", "deal-bbbbbbbb2222"):
        (tmp_path / "claims" / f"{deal_id}.json").write_text('{"buyer": "becket"}')
        b.claim_answer(deal_id, False)
    assert len([line for line in agent.log if "I signed nothing" in line]) == 2


@pytest.mark.parametrize("answer, sentence", [("yes", APPROVED), (ds.NO, NOT_APPROVED)])
def test_the_answer_opens_as_a_page(shop, monkeypatch, answer, sentence):
    """actionstate#3871: the agent may write nothing after its tools, so the answer is a page too."""
    opened = []
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: answer)
    monkeypatch.setattr(ds.screens, "local_time", lambda iso: "2026-12-28 12:00:00 CST")
    monkeypatch.setattr(pages, "write", lambda name, kind, page: opened.append((name, kind, page)) or page)
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    ds.ard_seller_watch()
    ds.ard_seller_watch()
    (name, kind, page), = opened
    assert (name, kind) == ("tallbrook", "answer")
    assert "<title>Your answer</title>" in page and html.escape(sentence) in page and "2026-12-28 12:00:00 CST" in page
    assert "<button" not in page and "<script" not in page


@pytest.mark.parametrize("opened", [True, False])
def test_a_page_that_was_not_opened_is_said_with_its_path(shop, monkeypatch, opened):
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    monkeypatch.setattr(ds.screens, "local_time", lambda iso: iso)
    monkeypatch.setattr(pages, "write", lambda name, kind, page: "/pages/answer.html")
    monkeypatch.setattr(pages, "open_page", lambda path: opened)
    out = ds.ard_seller_watch()
    assert ("/pages/answer.html" in out) is not opened


def test_a_page_that_cannot_be_written_stops_nothing(shop, monkeypatch):
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    monkeypatch.setattr(ds.screens, "local_time", lambda iso: iso)

    def full(*a):
        raise OSError("disk full")

    monkeypatch.setattr(pages, "write", full)
    assert APPROVED in ds.ard_seller_watch()


@pytest.mark.parametrize("failing", ["seal_terms", "claim_answer", "owner_answer"])
def test_an_answer_that_fails_part_way_still_opens_a_page(shop, monkeypatch, failing):
    def broken(*a):
        raise RuntimeError("the file could not be handed over")

    monkeypatch.setattr(shop.b, "claims", lambda: [{"deal_id": "deal-0123456789", "buyer": ds.BUYER}], raising=False)
    monkeypatch.setattr(shop.b, "owner_questions", lambda: [{"counter": "c1"}], raising=False)
    monkeypatch.setattr(shop.b, "claim_answer", lambda *a: None, raising=False)
    monkeypatch.setattr(ds.az, "seal_terms", broken) if failing == "seal_terms" else \
        monkeypatch.setattr(shop.b, failing, broken, raising=False)
    monkeypatch.setattr(ds, "_approval_asked", failing != "seal_terms")
    if failing == "claim_answer":
        monkeypatch.setattr(shop.b, "owner_questions", lambda: [], raising=False)
    elif failing == "owner_answer":
        monkeypatch.setattr(shop.b, "claims", lambda: [], raising=False)
    monkeypatch.setattr(ds, "_claim_dialog", lambda c: ("Warranty claim", "Accept?"))
    monkeypatch.setattr(ds, "_owner_dialog", lambda q: ("A counter", "Yes?"))
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    shown = []
    monkeypatch.setattr(ds, "_answer_page", lambda agent, said: shown.append(said))
    out = ds.ard_seller_watch()  # the tool answers with the failure, not with a success sentence
    assert "could not be handed over" in out, out
    assert shown == [ds.ANSWER_NOT_FINISHED]


@pytest.mark.parametrize("answer", ["yes", ds.NO])
def test_a_claim_and_a_counter_answer_each_open_their_page(shop, monkeypatch, answer):
    claims = [{"deal_id": "deal-0123456789", "buyer": ds.BUYER}]
    counters = [{"counter": "c1"}]
    monkeypatch.setattr(shop.b, "claims", lambda: list(claims), raising=False)
    monkeypatch.setattr(shop.b, "claim_answer", lambda deal_id, yes: claims.clear(), raising=False)
    monkeypatch.setattr(shop.b, "owner_questions", lambda: list(counters), raising=False)
    monkeypatch.setattr(shop.b, "owner_answer",
                        lambda c, yes: counters.clear() or ("countered" if yes else "declined"), raising=False)
    monkeypatch.setattr(ds, "_approval_asked", True)
    monkeypatch.setattr(ds, "_claim_dialog", lambda c: ("Warranty claim", "Accept?"))
    monkeypatch.setattr(ds, "_owner_dialog", lambda q: ("A counter", "Yes?"))
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: answer)
    shown = []
    monkeypatch.setattr(ds, "_answer_page", lambda agent, said: shown.append(said))
    out = ds.ard_seller_watch()
    assert len(shown) == 2 and all(said in out for said in shown), (shown, out)
    assert shown[0].startswith("You accepted" if answer == "yes" else "You did not accept") and "warranty claim" in shown[0]
    assert ("signed counter" if answer == "yes" else "declined the counter") in shown[1]
