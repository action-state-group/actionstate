# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#454: Maya's own pick is sealed as hers, so capsulectl's card never says the agent picked what she
picked; a pick the agent made stays the agent's, and the card says so. No binary is run: Maya's party is a stand-in that
records what it seals (test_e2e's spending-limit test reads the card from the real capsulectl)."""
from __future__ import annotations

import asyncio
import json
import sqlite3

import threading
import types

import pytest

import buyer
import desktop_server as ds
from cast import SELLERS


class FakeMaya:
    """Records the notes and intents Maya's party seals."""
    name = "maya"

    def __init__(self):
        self.noted, self.intents, self.picks = [], [], []

    def notes(self, record_type=""):
        return []  # no spending limit sealed: each price is in its own unit

    def note(self, record_type, statement, **kw):
        self.noted.append((record_type, statement))
        return {"record_id": f"rec-{len(self.noted)}"}

    def offer(self, to_key, item, price_msat, pack_digest, adjudicator, conditions):
        return {"deal_id": "deal-0123456789abcdef", "offer": "o", "file": "offer.json"}

    def intent(self, deal_id, words, kind, allowed, limit_msat, who, **kw):
        self.intents.append((deal_id, words, limit_msat))
        return "intent-1"

    def picked(self, deal_id, words, item):
        self.picks.append((deal_id, words, item))
        return "intent-2"


@pytest.mark.parametrize("words,seller,named", [
    ("Pick Kestrelwick Badge Works, the cheaper one.", "kestrel", True),
    ("Pick Aldermoss Badge Works", "alder", True),
    ("aldermoss please", "alder", True),
    ("the cheaper one", "kestrel", False),  # no seller named: the agent's pick
    ("Choose between Aldermoss and Kestrelwick yourself.", "alder", False),  # two sellers named
    ("Not Aldermoss; pick Kestrelwick.", "alder", False),
    ("Pick Kestrelwick Badge Works.", "alder", False),  # another seller
    ("Badge", "kestrel", False),  # a word both labels share names neither
    # #572: one close misspelling of one seller's name word is her pick of it
    ("ok go with kestrelwik", "kestrel", True),
    ("Kestrellwick please", "kestrel", True),
    ("go with aldermos", "alder", True),
    ("go with ald", "alder", False),  # under 4 letters: too short to be close
    ("go with aldermass", "alder", True),
    ("go with oldermoss", "alder", False),  # a different first letter is another word
    ("kestrelwik and aldermoss", "kestrel", False),  # a misspelling and another seller: two sellers named
    ("go with kestrelwck", "alder", False),  # close to the other seller only
    ("keystone", "kestrel", False),  # nothing close
    ("go with kestrelwik badge", "kestrel", True),  # "Badge" is both labels' word: it names neither
    ("Pick Kestrelwick Refurb", "kestrel", False),  # another seller's name after this one's: which did she mean
    ("go with Aldermoss Desk Supply", "alder", False),
    ("Pick Aldermoss, my desk needs it", "alder", True),
    ("Pick Aldermoss. Desk delivery please.", "alder", True),  # the next sentence's word is not part of the name
    ("Aldermoss, desk delivery", "alder", True),
    ("Pick Kestrelwik Refurb.", "kestrel", False),  # a misspelled first word crosses names too
])
def test_her_words_are_her_pick_only_when_they_name_that_seller_alone(words, seller, named):
    assert buyer.names_only(words, seller) is named


def _assessment(verdict="GO"):
    return types.SimpleNamespace(price_msat=1000, verdict=verdict, record_id="assess-1", pack_digest="p", cap_msat=None)


@pytest.mark.parametrize("said,by", [("Pick Kestrelwick Badge Works, the cheaper one.", "maya"), ("", "agent")])
def test_the_sealed_pick_names_who_picked(said, by):
    maya = FakeMaya()
    buyer.seal_pick(maya, "k" * 64, _assessment(), [], said)
    (kind, st), = maya.noted
    assert kind == buyer.PICKED and st["by"] == by
    assert st.get("said") == (said or None)


@pytest.mark.parametrize("picked", ["Pick Kestrelwick Badge Works, the cheaper one.", ""])
def test_her_pick_is_sealed_after_her_ask_with_the_checks_own_item(picked):
    """purchase.md, "The user picked from options": the opening intent holds her ask and her limit; her pick follows as
    its own intent, her words and the item exactly as the check writes it. The agent's pick seals no such intent."""
    maya = FakeMaya()
    deal = buyer.draft_deal(maya, "kestrel", "k" * 64, _assessment(), {}, rail="simulated", me="maya", limit=3000,
                            request="I need 200 conference badges by Friday, under 3,000 msat.", picked=picked)
    assert maya.intents == [(deal.deal_id, "I need 200 conference badges by Friday, under 3,000 msat.", 3000)]
    assert deal.intent == "intent-1"  # the agreement cites the opening intent, as before
    assert maya.picks == ([(deal.deal_id, picked, SELLERS["kestrel"]["item"])] if picked else [])


@pytest.fixture
def session(monkeypatch):
    maya = FakeMaya()
    s = types.SimpleNamespace(maya=maya, home=None, keys={"alder": "ka", "kestrel": "kk"}, ask="200 badges by Friday",
                              assessed={"alder": _assessment(), "kestrel": _assessment()}, picked={}, declined={},
                              adjudicator=types.SimpleNamespace(named=dict), rail=None, pay_lock=threading.Lock(), pack=None,
                              deals=[], log=[])
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "_session", None)
    monkeypatch.setattr(ds, "_real", lambda: False)
    monkeypatch.setattr(ds, "gate_off", lambda: True)
    paid = []

    def open_and_pay(home, maya, seller, key, chosen, adjudicator, rail, summary, ask, say, **kw):
        paid.append((seller, kw.get("picked")))
        ask(buyer.Question("Approve this payment", "text", "Pay", "Cancel"))
        return types.SimpleNamespace(), types.SimpleNamespace(invoice_msat=1000, status="paid", fee_msat=0)

    def await_delivery(home, maya, deal):
        raise ds.pt.Refused("delivery not waited for in this test")
    monkeypatch.setattr(buyer, "open_and_pay", open_and_pay)
    monkeypatch.setattr(buyer, "await_delivery", await_delivery)
    s.paid = paid
    return s


@pytest.mark.parametrize("said", ["Pick Kestrelwick Badge Works, the cheaper one.", ""])
def test_the_pick_travels_from_ard_pick_to_the_payment(session, said):
    """The words ard_pick takes reach the payment, on every ard_pay for that pick (a retry after a no included); with
    none, the payment carries none, so the card says the agent picked."""
    out = ds.ard_pick("kestrel", said)
    assert "REFUSED" not in out and "Going with Kestrelwick Badge Works" in out, out
    assert session.picked == {"kestrel": said}
    assert session.maya.noted[-1][1]["by"] == ("maya" if said else "agent")
    assert session.paid == [("kestrel", said)]  # ard_pick alone asks the payment (#1133)
    ds.ard_pay("kestrel")
    assert session.paid == [("kestrel", said), ("kestrel", said)]


def test_words_that_do_not_name_the_seller_alone_are_refused_and_seal_nothing(session):
    out = ds.ard_pick("alder", "Choose between Aldermoss and Kestrelwick yourself.")
    assert out.startswith("REFUSED") and "Those words don't match one seller, so no seller was picked." in out, out
    assert session.maya.noted == [] and session.picked == {}


def test_a_misspelled_name_is_taken_and_the_full_name_said_back(session):
    out = ds.ard_pick("kestrel", "ok go with kestrelwik")
    assert "REFUSED" not in out and "Going with Kestrelwick Badge Works at " in out, out
    assert out.count("Going with") == 1, out  # #584: the misspelling's line and the pick line are one (Sherlock2)
    assert session.picked == {"kestrel": "ok go with kestrelwik"}  # her own words are what is sealed
    assert session.maya.noted[-1][1]["by"] == "maya"
    right = ds.ard_pick("kestrel", "Pick Kestrelwick Badge Works.")  # spelled right: the same one line, no second echo
    assert right.count("Going with") == 1 and "?" not in right, right


def test_a_refused_pick_lists_the_sellers(session):
    out = ds.ard_pick("kestrel", "keystone please")
    assert out.startswith("REFUSED") and "The sellers are Aldermoss Badge Works and Kestrelwick Badge Works." in out, out
    assert session.maya.noted == []


def test_a_new_search_clears_the_pick_and_its_words(session, monkeypatch):
    ds.ard_pick("kestrel", "Pick Kestrelwick Badge Works.")
    # finder.find reads DNS and the wire: stub it, or another test's env on the same worker can fail the search (#1767)
    monkeypatch.setattr(ds.finder, "find", lambda *a, **k: ds.finder.Found([], "registry", [], "registry"))
    monkeypatch.setattr(buyer, "record_search", lambda *a: None)
    out = ds.ard_find_sellers("30 lanyards by Monday")
    assert session.picked == {}, out


def test_ard_pay_without_a_seller_is_a_plain_line(session):
    """evidencebook-skills#1136: through the registered tool, not the Python function."""
    out = asyncio.run(ds.server.call_tool("ard_pay", {}))
    assert "Say which seller to pay, Aldermoss or Kestrelwick. Nothing was paid." in str(out), out
    assert session.paid == []


def test_a_typed_pick_the_agent_left_out_of_said_is_sealed_as_hers(session, monkeypatch):
    """evidencebook-skills#1134."""
    monkeypatch.setattr(ds, "typed_pick", lambda meta, key: "Pick Kestrelwick Badge Works, the cheaper one.")
    ds.ard_pick("kestrel")
    assert session.maya.noted[-1][1]["by"] == "maya"
    assert session.paid == [("kestrel", "Pick Kestrelwick Badge Works, the cheaper one.")]


@pytest.mark.parametrize("typed,key,hers", [
    ("Pick Kestrelwick Badge Works, the cheaper one.", "kestrel", True),
    ("Pick Aldermoss Badge Works", "alder", True),
    ("ok go with kestrelwik", "kestrel", True),
    ("Pick Aldermoss Badge Works", "kestrel", False),
    ("Don't pick Kestrelwick", "kestrel", False),
    ("Which is cheaper, Kestrelwick?", "kestrel", False),
    ("Pick whichever of Aldermoss or Kestrelwick is cheaper", "kestrel", False),
    ("Pick whichever seller you recommend. How much is Kestrelwick?", "kestrel", False),
    ("Pick a seller like Kestrelwick.", "kestrel", False),
    ("Pick Kestrelwick's closest competitor.", "kestrel", False),
    ("Pick Kestrelwick-like sellers.", "kestrel", False),
    ("Pick Kestrelwick or tell me about Aldermoss.", "kestrel", False),
    ("Pick Kestrelwick, if I approve it later.", "kestrel", False),
    ("Pick Kestrelwick, or choose whichever seller you recommend.", "kestrel", False),
    ("Okay, pick Kestrelwick Badge Works.", "kestrel", True),
    ("Pick Kestrelwick Refurb.", "kestrel", False),  # another seller's second word: no seller's name
    ("Pick Aldermoss Desk Supply", "alder", False),
])
def test_only_a_pick_naming_that_seller_alone_is_taken_from_the_chat(tmp_path, monkeypatch, typed, key, hers):
    """The latest typed message of the chat the assessment ran in; another chat's and an older message never count."""
    db = tmp_path / "data" / "sessions" / "sessions.db"
    db.parent.mkdir(parents=True)
    con = sqlite3.connect(db)
    con.execute("CREATE TABLE messages (id INTEGER PRIMARY KEY, session_id TEXT, role TEXT, content_json TEXT)")
    rows = [("mine", "user", [{"type": "text", "text": "Pick Kestrelwick Badge Works."}]),
            ("mine", "assistant", [{"type": "toolRequest", "id": "assess-1"}]),
            ("mine", "user", [{"type": "text", "text": typed}]),
            ("mine", "user", [{"type": "toolResponse", "id": "x"}]),
            ("mine", "user", [{"type": "text", "text": "<turn-context>now</turn-context>"}]),
            ("other", "user", [{"type": "text", "text": "Pick Kestrelwick Badge Works."}])]
    con.executemany("INSERT INTO messages (session_id, role, content_json) VALUES (?, ?, ?)",
                    [(a, b, json.dumps(c)) for a, b, c in rows])
    con.commit()
    con.close()
    monkeypatch.setenv("GOOSE_PATH_ROOT", str(tmp_path))
    got = ds.typed_pick({"claudecode/toolUseId": "assess-1"}, key)
    assert got == (typed if hers else ""), got

