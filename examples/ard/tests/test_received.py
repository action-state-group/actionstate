# SPDX-License-Identifier: Apache-2.0
"""Run finding F10 (evidencebook-skills#304): Maya's statement that she received what she paid for is sealed only after
her own yes. A delivery's arrival, in the payment tool or when her agent picks it up later, says nothing in her name.
No binary is run: Maya's party is a stand-in that records every statement and note."""
from __future__ import annotations

import pytest

import buyer
import desktop_server as ds
import flow


class FakeMaya:
    name = "maya"

    def __init__(self):
        self.statements, self._notes = [], []

    def statement(self, deal_id, rows):
        self.statements.append((deal_id, rows))
        return "statement.json"

    def note(self, record_type, statement, **kw):
        self._notes.append({"type": record_type, "statement": statement})

    def notes(self, record_type=""):
        return [n for n in self._notes if not record_type or n["type"] == record_type]

    def report(self, deal_id):  # both rows met so far, as her statement leaves them (#457)
        return {"report": {"rows": [{"id": buyer.pt.PAID, "status": "agreed_so_far", "value": "met"},
                                    {"id": buyer.pt.DELIVERED, "status": "agreed_so_far", "value": "met"}]}}

    def log(self, line):
        pass

    def stamp(self):  # the checkpoint her statement's report rests on
        self.stamped = getattr(self, "stamped", 0) + 1
        return {}


DEAL = buyer.Deal(deal_id="deal-0123456789abcdef", seller="alder", seller_key="k" * 64, price_msat=2000, offer="o",
                  rail="simulated", me="maya")


@pytest.fixture
def sent(monkeypatch):
    out = []
    monkeypatch.setattr(buyer.wire, "send", lambda home, to, deal_id, kind, f: out.append((to, deal_id, kind)))
    return out


def test_a_full_delivery_picked_up_seals_nothing_in_mayas_name(tmp_path, monkeypatch, sent):
    maya = FakeMaya()
    monkeypatch.setattr(buyer, "deals_from_notes", lambda m: [DEAL])
    monkeypatch.setattr(buyer, "paid", lambda home, deal: True)
    monkeypatch.setattr(buyer, "take_delivery", lambda home, m, deal: "delivered:badges_200_of_200")
    said = []
    assert buyer.pick_up_deliveries(tmp_path, maya, said.append) == [DEAL.deal_id]
    assert maya.statements == [] and sent == []
    assert "Nothing has been sent in your name" in said[-1]


@pytest.fixture
def session(tmp_path, monkeypatch):
    maya = FakeMaya()
    maya.dir = tmp_path / "maya"  # where her own records are read from (flow.delivery_record)
    import threading
    s = type("S", (), {})()
    s.home, s.maya, s.deals, s.pay_lock = tmp_path, maya, [DEAL], threading.Lock()  # as Session: never taken twice
    s.ask = "200 badges by Friday"  # her ask, as ard_find_sellers keeps it
    s.latest = lambda key=None: s.deals[-1]
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "take_delivery", lambda home, m, deal: "delivered:badges_200_of_200")
    monkeypatch.delenv("ARD_APPROVAL", raising=False)
    return s


@pytest.mark.parametrize("how,words", [(ds.NO, "You chose Cancel"), (ds.NO_ANSWER, "You didn't answer in time"),
                                       (ds.NOT_SHOWN, "the dialog could not be shown")])
def test_no_yes_seals_no_received_statement(session, monkeypatch, sent, how, words):
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: how)
    out = ds.ard_confirm_received("alder")
    assert f"REFUSED: {words}, so nothing was sent in your name" in out and "presenter" not in out, out
    # #642: the refusal ends at the fact; "do not retry on your own" is the tool's description
    assert "Do not retry" not in out and "ask Maya" not in out and "do not retry on your own" in " ".join(ds.ard_confirm_received.__doc__.split())
    assert session.maya.statements == [] and sent == []


def test_her_yes_seals_it_once(session, monkeypatch, sent):
    asked = []
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, yes, no="Cancel": asked.append(text) or "yes")
    out = ds.ard_confirm_received("alder")
    assert "Your statement sent to Alder Print Co.: you received what you paid for." in out
    # the deal's state in her receipt's words, never "complete" (#457 F10)
    assert ("Your receipt for deal 01234567 now says: payment: met so far, as both sides said; either side can raise a problem; "
            "delivery: met so far, as both sides said; either side can raise a problem.") in out
    assert session.maya.stamped == 1  # a checkpoint first: her statement came after the last one
    again = ds.ard_confirm_received("alder")
    assert "already said you received it" in again and "either side can raise a problem" in again  # a second ask seals nothing more
    assert session.maya.statements == [(DEAL.deal_id, {buyer.pt.PAID: "met", buyer.pt.DELIVERED: "met"})]
    assert sent == [("alder", DEAL.deal_id, "statement")] and len(asked) == 1
    assert asked[0] == ("Did you receive what you paid for from Alder Print Co.? Its delivery record says 200 of 200 badges "
                        "were shipped. Choosing Received sends Alder Print Co. your statement that you received it.")


def test_a_hosted_guest_is_offered_no_dispute_in_the_received_replies_or_the_text_receipt(session, monkeypatch, sent):  # #990
    import receipt
    end = "2026-12-14T18:00:00Z"
    rows = [{"id": buyer.pt.PAID, "status": "agreed_so_far", "value": "met", "window_end": end},
            {"id": buyer.pt.DELIVERED, "status": "agreed_so_far", "value": "not_met", "window_end": end}]
    session.maya.report = lambda deal_id: {"report": {"as_of": end, "rows": rows}}
    monkeypatch.setattr(ds.link, "hosted", lambda me, seller: (me, seller) == ("maya", "alder"))
    monkeypatch.setattr(ds.link, "send", lambda *a: None)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    once = "You cannot dispute a deal in the guest run."
    said = ("Your receipt for deal 01234567 now says: payment: met so far, as both sides said; "
            f"delivery: both sides said it was not met. {once}")
    first, again = ds.ard_confirm_received("alder"), ds.ard_confirm_received("alder")
    assert said in first and "already said you received it" in again and said in again, (first, again)
    assert first.count(once) == 1 and again.count(once) == 1, (first, again)
    # a delivery an earlier build sealed short, not yet answered: no offer, no date
    short = {"rows": [{"id": buyer.pt.DELIVERED, "status": "waiting", "value": "not_met", "window_end": end}]}
    assert receipt.row_lines(short, buyer_said=False, record=type("R", (), {"shipped": "150 of 200 badges"})(),
                             guest=True) == ["delivery: the seller said it was not met (150 of 200 badges delivered)"]

    monkeypatch.setattr(ds, "_own_deal", lambda: (session.maya, "Maya", DEAL.deal_id))
    monkeypatch.setattr(receipt, "_proof", lambda *a: ([], ""))
    monkeypatch.setattr(receipt, "_countersigned", lambda *a: None)
    monkeypatch.setattr(receipt.flow, "delivery_record", lambda *a: None)
    text = ds.ard_show_receipt()
    assert (f"  payment: met so far, as both sides said\n  delivery: both sides said it was not met\n  {once}\n"
            in text), text
    assert "raise a problem" not in text and " until " not in text and text.count(once) == 1, text

    monkeypatch.setattr(ds.link, "hosted", lambda me, seller: False)  # the local demo keeps the clause and the date
    local = ds.ard_show_receipt()
    until = f"either side can raise a problem until {receipt.screens.local_time(end, date=True)}"
    assert local.count(until) == 2 and once not in local, local


def test_the_received_reply_keeps_the_delivered_count_of_a_not_met_row(session, monkeypatch, capsys):  # #990
    session.maya.report = lambda deal_id: {"report": {"rows": [
        {"id": buyer.pt.DELIVERED, "status": "waiting", "value": "not_met", "relied_on": [{"side": "seller"}]}]}}
    monkeypatch.setattr(ds.flow, "delivery_record", lambda p, d: type("R", (), {"shipped": "150 of 200 badges"})())
    monkeypatch.setattr(ds.link, "hosted", lambda me, seller: True)
    ds._deal_state(session.maya, DEAL.deal_id)
    assert "the seller said it was not met (150 of 200 badges delivered)." in capsys.readouterr().out


def test_a_disputed_delivery_cannot_be_confirmed(session, monkeypatch, sent):
    session.maya.note(buyer.flow.CASE, {"deal_id": DEAL.deal_id})
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    out = ds.ard_confirm_received("alder")
    assert "REFUSED:" in out and "your dispute stands" in out, out
    assert session.maya.statements == [] and sent == []
    with pytest.raises(buyer.pt.Refused, match="dispute stands"):
        buyer.close_received(session.home, session.maya, DEAL)


def test_two_deals_to_confirm_ask_which(session, monkeypatch, sent):
    import dataclasses
    second = dataclasses.replace(DEAL, deal_id="deal-fedcba9876543210")
    session.deals.append(second)
    asked = []
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: asked.append(a) or "yes")
    out = ds.ard_confirm_received("alder")
    assert "REFUSED:" in out and "01234567" in out and "fedcba98" in out and asked == [], out
    assert "statement sent" in ds.ard_confirm_received("alder", "deal-0123")
    assert session.maya.statements == [(DEAL.deal_id, {buyer.pt.PAID: "met", buyer.pt.DELIVERED: "met"})]


def test_the_payment_tool_seals_nothing_after_a_full_delivery(session, monkeypatch, sent):
    import types
    a = types.SimpleNamespace(price_msat=2000)
    session.picked, session.assessed, session.keys = {"alder": ""}, {"alder": a}, {"alder": "k"}
    session.rail = None
    session.adjudicator = types.SimpleNamespace(named=lambda: {})
    monkeypatch.setenv("ARD_APPROVAL", "none")
    monkeypatch.setattr(ds, "_real", lambda: False)
    pay = types.SimpleNamespace(invoice_msat=2000, status="succeeded", fee_msat=0)
    monkeypatch.setattr(buyer, "open_and_pay", lambda *a, **k: (DEAL, pay))
    monkeypatch.setattr(buyer, "await_delivery", lambda *a, **k: "delivered:badges_200_of_200")
    out = ds.ard_pay("alder")
    assert "REFUSED" not in out and "Nothing has been sent in your name" in out, out
    assert session.maya.statements == [] and sent == []


@pytest.mark.parametrize("yes", [False, True])
def test_the_run_scripts_receipt_question(tmp_path, sent, yes):
    maya, said = FakeMaya(), []
    assert buyer.confirm_by_question(tmp_path, maya, DEAL, "Alder Print Co.", lambda q: yes, said.append) is yes
    assert len(maya.statements) == (1 if yes else 0) and len(sent) == (1 if yes else 0)
    assert said == (["Your statement sent: you received what you paid for."] if yes else ["Nothing was sent in your name."])


@pytest.mark.parametrize("named", ["", "deal-0123456789abcdef", "0123"])
def test_a_disputed_deal_named_or_not_is_reported_as_disputed(session, monkeypatch, sent, named):
    session.maya.note(buyer.flow.CASE, {"deal_id": DEAL.deal_id})
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    out = ds.ard_confirm_received("alder", named)
    assert "REFUSED:" in out and "your dispute stands" in out and "already said" not in out, out
    assert session.maya.statements == [] and sent == []


@pytest.mark.parametrize("named", ["deal-ffff", "nope"])
def test_an_unknown_deal_is_refused_not_reported_confirmed(session, monkeypatch, sent, named):
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    out = ds.ard_confirm_received("alder", named)
    assert "REFUSED:" in out and "no deal with Alder Print Co. matches" in out and "already said" not in out, out
    assert session.maya.statements == [] and sent == []


def test_the_pick_result_names_no_tool(monkeypatch):
    # Steven's 2fa6abe run (#362): the pick said "Call ard_pay" and the agent repeated the tool name to the person
    import types
    s = types.SimpleNamespace(assessed={"alder": types.SimpleNamespace(price_msat=2000, verdict="GO")}, keys={"alder": "k"},
                              maya=FakeMaya(), picked={}, home=None)
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "seal_pick", lambda *a, **k: None)
    out = ds.ard_pick("alder")
    assert "REFUSED" not in out and s.picked == {"alder": ""}, out
    assert "ard_" not in out and "Going with Alder Print Co. at 2,000 msat. The payment question comes next." in out, out
    assert "?" not in out and "Ask Maya" not in out, out  # #584: the dialog is the one confirmation, no chat question


def test_a_hosted_refusal_replaces_the_pick_line_and_drops_an_earlier_pick(monkeypatch):
    # #701 (UX tester's hand run of #700 at ed180c9): "The payment question comes next." was printed, then the hosted
    # seller's refusal came at once and no question ever did. The refusal now stands in place of the pick line.
    import types
    s = types.SimpleNamespace(assessed={"kestrel": types.SimpleNamespace(price_msat=1000, verdict="GO")},
                              keys={"kestrel": "k"}, maya=FakeMaya(), picked={}, home=None)
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "seal_pick", lambda *a, **k: None)
    refusal = "This demo seller takes 3 deals in 24 hours from one buyer"
    problem = {"now": None}
    asked = []

    def hosted_problem(home, maya, seller, seller_key=""):
        asked.append((seller, seller_key))
        return problem["now"]
    monkeypatch.setattr(buyer, "hosted_problem", hosted_problem)
    assert "The payment question comes next." in ds.ard_pick("kestrel") and s.picked == {"kestrel": ""}
    problem["now"] = refusal  # the same pick again, once the seller's allowance is used up
    out = ds.ard_pick("kestrel", said="Pick Kestrel Print.")
    assert "REFUSED: " + refusal in out and "payment question" not in out and "Going with" not in out, out
    assert s.picked == {}, s.picked  # the earlier pick is gone, so a payment cannot follow it
    assert asked == [("kestrel", "k"), ("kestrel", "k")]
    paid = ds.ard_pay("kestrel")
    assert "REFUSED: " in paid and "Pick a seller first." in paid and "ard_" not in paid, paid


def test_a_receipt_not_ready_after_her_statement_says_so(session, monkeypatch, sent):
    """The hand run of #457 at 6741ce2: the report refused a book with her statement after its last checkpoint, and
    the answer said nothing of the deal's state, so her agent called the deal done."""
    def refused(deal_id):
        raise buyer.pt.Refused("your deal book has records after its last checkpoint")
    monkeypatch.setattr(session.maya, "report", refused)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    out = ds.ard_confirm_received("alder")
    assert ("Your receipt for deal 01234567 could not be read, so its state is not shown here: it has records newer than "
            "its last stamp, and a new stamp could not be made.") in out, out


def test_another_report_failure_after_her_statement_names_your_log_not_hers_665(session, monkeypatch, sent):
    def refused(deal_id):
        raise buyer.pt.Refused("deal book not found")
    monkeypatch.setattr(session.maya, "report", refused)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    out = ds.ard_confirm_received("alder")
    assert ("Your receipt for deal 01234567 could not be read, so its state is not shown here: the full reason is in "
            "your agent log.") in out and "Maya" not in out, out
