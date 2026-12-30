# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#457: each fact an agent said with no tool line behind it is now in a tool's own output. The
dispute keeps her statement apart from the seller's count; the History cards say they say nothing of her limit; a
reopened seller window shows the lines it kept; the delivered count comes from each side's own records.
No binary is run."""
from __future__ import annotations

import json
import os

import pytest

import buyer
import desktop_server as ds
import flow
import screens
import wire

from test_roles import KESTREL, Seller, maya  # noqa: F401  (maya is a fixture)
from test_received import sent  # noqa: F401  (sent is a fixture)


def test_her_dispute_says_not_met_and_the_count_is_the_sellers_record(maya, monkeypatch, sent):  # noqa: F811
    monkeypatch.setattr(buyer, "take_delivery", lambda home, m, deal: "partial:badges_150_of_200")
    monkeypatch.setattr(buyer, "dispute", lambda *a: None)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    out = ds.ard_dispute("kestrel")
    assert ("Your signed statement says the delivery was not met; it gives no count. The count, 150 of 200 badges "
            "shipped, is Kestrelwick Badge Works's own delivery record.") in out, out


def test_a_record_that_arrives_while_the_dialog_waits_is_named(maya, monkeypatch, sent):  # noqa: F811
    """Codex on #464: the count is read again after her answer, not from before the dialog."""
    records = iter([None, "partial:badges_150_of_200"])
    monkeypatch.setattr(buyer, "take_delivery", lambda home, m, deal: next(records))
    monkeypatch.setattr(buyer, "dispute", lambda *a: None)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    out = ds.ard_dispute("kestrel")
    assert "The count, 150 of 200 badges shipped, is Kestrelwick Badge Works's own delivery record." in out, out


def test_a_dispute_with_no_delivery_record_names_no_count(maya, monkeypatch, sent):  # noqa: F811
    """Codex's plan review: a dispute before any delivery record is allowed, and its answer invents no count."""
    monkeypatch.setattr(buyer, "take_delivery", lambda home, m, deal: None)
    monkeypatch.setattr(buyer, "dispute", lambda *a: None)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: "yes")
    out = ds.ard_dispute("kestrel")
    assert ("Your signed statement says the delivery was not met; it gives no count. Kestrelwick Badge Works has sent no "
            "delivery record yet.") in out, out
    assert "of 200" not in out


def test_the_cards_say_they_say_nothing_of_her_limit(tmp_path, monkeypatch):
    """F13: "Both prices are within your 3,000 msat limit", said beside the cards from no tool line."""
    s = type("S", (), {})()
    s.home, s.maya, s.evidence, s.assessed, s.picked = tmp_path, object(), {}, {}, {}
    s.entries, s.deals = [{"id": "kestrel", "name": "Kestrelwick Badge Works"}], []
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "gather", lambda home, m, e, deals=(): buyer.Evidence("kestrel"))
    monkeypatch.setattr(screens, "check_lines", lambda ev: ["no card"])
    monkeypatch.setattr(ds.limits, "sealed", lambda m: 3000)
    out = ds.ard_show_history()
    assert ds.CARDS_NO_LIMIT in out and "the assessment says whether each price fits it" in out
    assert "Never add up" not in out  # #642: the instruction is in the tool's description, not its result
    assert "Never add up prices or payments against the limit yourself" in ds.ard_show_history.__doc__
    monkeypatch.setattr(ds.limits, "sealed", lambda m: None)  # no limit yet: nothing about one
    assert ds.CARDS_NO_LIMIT not in ds.ard_show_history()


# -- the delivered count from each party's own records, and a reopened seller window ---------------------

ACT = {"record": {"payload": {"body": {"act": "delivered", "observed": "partial:badges_150_of_200",
                                       "statements": [{"row": "delivered", "value": "not_met"}]}}}}


class Party:
    """A seller's party with its own folder and no binary."""

    def __init__(self, d):
        self.dir, self._notes = d, []

    def notes(self, kind=""):
        return [n for n in self._notes if not kind or n["type"] == kind]

    def log(self, line):
        pass


def _mark(party, deal_id, kind, at, value=""):
    f = party.dir / "handled" / f"{deal_id}.{kind}"
    f.parent.mkdir(parents=True, exist_ok=True)
    f.write_text(value)
    os.utime(f, (at, at))


def test_the_delivery_record_from_the_sellers_own_file_or_her_copy(tmp_path):
    p = Party(tmp_path / "kestrel")
    assert flow.delivery_record(p, KESTREL.deal_id) is None  # none held: no count, no ground
    act = tmp_path / "act.json"
    act.write_text(json.dumps(ACT))
    _mark(p, KESTREL.deal_id, "act", 1, str(act))
    assert flow.delivery_record(p, KESTREL.deal_id) == flow.DeliveryRecord("150 of 200 badges", True)
    her = Party(tmp_path / "maya")
    # her kept note alone gives the count, never a statement
    her._notes.append({"type": flow.DELIVERED_SEEN,
                       "statement": {"deal_id": KESTREL.deal_id, "observed": "partial:badges_150_of_200"}})
    assert flow.delivery_record(her, KESTREL.deal_id) == flow.DeliveryRecord("150 of 200 badges", False)
    # the record itself, as it reached her: what it states too
    wire.write_atomic(wire.path(tmp_path, "maya", KESTREL.deal_id, "act"), json.dumps(ACT).encode())
    assert flow.delivery_record(her, KESTREL.deal_id) == flow.DeliveryRecord("150 of 200 badges", True)
    full = {"record": {"payload": {"body": {"act": "delivered", "observed": "delivered:badges_200_of_200",
                                            "statements": []}}}}
    wire.write_atomic(wire.path(tmp_path, "maya", "deal-1111111111111111", "act"), json.dumps(full).encode())
    assert flow.delivery_record(her, "deal-1111111111111111") == flow.DeliveryRecord("200 of 200 badges", False)
    assert flow.delivery_record(her, "deal-2222222222222222") is None


def _window(tmp_path, monkeypatch) -> flow.SellerAgent:
    """A Kestrelwick window opened on ``tmp_path``, with nothing published and no loop."""
    for step in ("advertise", "wait_sample_held", "republish"):
        monkeypatch.setattr(flow.SellerAgent, step, lambda self, *a, **k: None)
    (tmp_path / "kestrel").mkdir(exist_ok=True)
    monkeypatch.setattr(Party, "exists", True, raising=False)
    monkeypatch.setattr(flow.pt, "Party", lambda home, name: Party(tmp_path / "kestrel"))
    return flow.SellerAgent(tmp_path, "kestrel", start=False)


def _words(log: list[str]) -> list[str]:
    return [line.partition("  ")[2] for line in log]


def test_a_reopened_seller_window_shows_every_line_it_showed_before(tmp_path, monkeypatch):
    """#1194: the lines about a kept statement, a ruling entered and a book sent were gone after a reopen. Two reopens
    show the same lines, each once, with one mark of where this window's own start."""
    first = _window(tmp_path, monkeypatch)
    assert first.log == []  # a first window: no mark
    lines = ["deal agreed: 1,000 msat for 200 conference badges, now signed by both: the buyer's agreement has arrived (deal fedcba98)",
             "the buyer's statement on deal fedcba98 kept",
             "the adjudicator's ruling on deal fedcba98 entered in your records",
             "your book, with the ruling entered, sent to the adjudicator"]
    for line in lines:
        first.say(line)
    second = _window(tmp_path, monkeypatch)
    assert second.log[:-1] == first.log  # the same lines at the same times
    assert _words(second.log) == lines + [flow.REOPENED]
    second.say("a line of the second window")
    assert _words(_window(tmp_path, monkeypatch).log) == lines + ["a line of the second window", flow.REOPENED]


def test_a_rejected_dispute_is_not_shown_as_received_after_a_reopen(tmp_path, monkeypatch):
    """#835: the reopened window read the dispute's mark, which a rejected dispute has too."""
    first = _window(tmp_path, monkeypatch)
    with first._guard("keeping the dispute", KESTREL.deal_id, "dispute"):
        raise ValueError("not JSON")
    words = _words(_window(tmp_path, monkeypatch).log)
    assert words[0] == "the buyer's dispute for deal fedcba98 could not be read: not taken"
    assert not any(w.startswith("dispute received") for w in words), words


def test_a_stop_between_a_steps_line_and_its_mark_loses_nothing_and_repeats_nothing(tmp_path, monkeypatch):
    first = _window(tmp_path, monkeypatch)
    monkeypatch.setattr(first, "_mark", lambda *a, **k: (_ for _ in ()).throw(KeyboardInterrupt()))
    with pytest.raises(KeyboardInterrupt):
        with first._guard("keeping the dispute", KESTREL.deal_id, "dispute"):
            raise ValueError("not JSON")
    second = _window(tmp_path, monkeypatch)
    with second._guard("keeping the dispute", KESTREL.deal_id, "dispute"):  # the step tried again
        raise ValueError("not JSON")
    assert sum("could not be read" in w for w in _words(second.log)) == 1, second.log


def test_a_line_cut_short_by_a_stop_is_left_out(tmp_path, monkeypatch):
    first = _window(tmp_path, monkeypatch)
    first.say("kept whole")
    with open(first.activity, "a") as f:
        f.write('["10:00:00 CST  cut sho')
    assert _words(_window(tmp_path, monkeypatch).log) == ["kept whole", flow.REOPENED]


def test_the_ruling_line_in_the_sellers_window_names_its_own_count(tmp_path, monkeypatch):
    """Sherlock2 on #457: "The adjudicator ruled against you: delivery not met (150 of 200 badges delivered). Action
    State's witness time-stamped it at …"; Kestrelwick's agent had said the witness ruled, for not delivering."""
    from test_roles import AGAINST_SELLER, STAMPED

    class P(Party):
        def report(self, deal_id):
            return {"report": AGAINST_SELLER}

        def wait_checkpoint(self, seconds=0, say=None, witness=True, until=None):
            return {}

        def card_bundle(self, shared):
            return "card.json"
    s = Seller(tmp_path).agent
    s.party = P(tmp_path / "kestrel")
    s.party._notes.append({"type": flow.RULING_ENTERED, "statement": {"deal_id": KESTREL.deal_id, "stamped_at": STAMPED}})
    act = tmp_path / "act.json"
    act.write_text(json.dumps(ACT))
    _mark(s.party, KESTREL.deal_id, "act", 1, str(act))
    monkeypatch.setattr(ds, "seller", lambda: s)
    monkeypatch.setattr(flow, "read_card", lambda f: ({"outcomes": {"of": 11, "did_not_hold": 1}}, None, None))
    out = ds.ard_seller_activity()
    assert (f"ruling on deal fedcba98: The adjudicator ruled against you on your own signed statement that the delivery "
            f"was not met (150 of 200 badges shipped). It was time-stamped by Action State's witness at "
            f"{screens.local_time(STAMPED, date=True)}.") in out



def test_a_dispute_kept_after_the_cards_time_is_named_and_a_rejected_one_is_not(tmp_path):
    """#871: the card said "0 open" beside a dispute that arrived after its checkpoint."""
    p = Party(tmp_path / "kestrel")
    at = 1_796_000_000
    # each mark holds when its dispute arrived; the mark itself is written later, after it is sealed
    _mark(p, "deal-1111111111111111", "dispute", at + 5, repr(float(at - 60)))  # arrived before the card's time
    _mark(p, "deal-2222222222222222", "dispute", at + 13, repr(float(at + 13)))
    _mark(p, "deal-3333333333333333", "dispute", at + 20, "rejected")
    card_time = ds.datetime.fromtimestamp(at, ds.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    assert [d for d, _ in ds._disputes_after(p.dir, card_time)] == ["deal-2222222222222222"]
    assert ds._disputes_after(p.dir, None) == []


def test_two_deals_at_one_price_read_as_two_lines():
    # evidencebook#1833: the payment and delivery lines name their deal, as the agreement line does
    ref = {"amount_msat": 1000, "simulated": True}
    one, two = flow.paid_line(ref, "deal-1111111111111111"), flow.paid_line(ref, "deal-2222222222222222")
    assert one != two and one.endswith("(deal 11111111)")
    assert flow.delivered_line("200 badges", False, "deal-2222222222222222") == (
        "shipped to the buyer: 200 badges (your delivery record says so) (deal 22222222)")


def test_two_deals_that_read_the_same_line_each_keep_it(tmp_path, monkeypatch):
    """A line that reads the same for two deals (here one payment line kept under two deals' marks): a second deal
    keeps its own, and a step tried again adds none."""
    first = _window(tmp_path, monkeypatch)
    paid = flow.paid_line({"amount_msat": 1000, "simulated": True}, "deal-1111111111111111")
    for deal_id in ("deal-1111111111111111", "deal-2222222222222222", "deal-2222222222222222"):
        first.event(paid, once=f"{deal_id}.paid-kept")
    assert _words(first.log) == [paid, paid]
    second = _window(tmp_path, monkeypatch)
    second.event(paid, once="deal-1111111111111111.paid-kept")
    assert _words(second.log) == [paid, paid, flow.REOPENED]


def test_a_line_added_after_one_cut_short_is_kept(tmp_path, monkeypatch):
    first = _window(tmp_path, monkeypatch)
    first.say("kept whole")
    with open(first.activity, "a") as f:
        f.write('["10:00:00 CST  cut sho')
    _window(tmp_path, monkeypatch).say("added after")
    assert _words(_window(tmp_path, monkeypatch).log) == ["kept whole", "added after", flow.REOPENED]


def test_a_line_that_cannot_be_written_is_still_shown_in_this_window(tmp_path, monkeypatch):
    first = _window(tmp_path, monkeypatch)

    def full(*a):
        raise OSError("disk full")
    monkeypatch.setattr(flow, "_append_line", full)
    first.say("the buyer's statement on deal fedcba98 kept", once="d.statement")
    assert _words(first.log) == ["the buyer's statement on deal fedcba98 kept"]


def test_a_whole_line_that_lacks_only_its_newline_is_not_said_again(tmp_path, monkeypatch):
    first = _window(tmp_path, monkeypatch)
    first.say("kept", once="d.statement")
    first.activity.write_text(first.activity.read_text().rstrip("\n"))
    second = _window(tmp_path, monkeypatch)
    second.say("kept", once="d.statement")
    assert _words(_window(tmp_path, monkeypatch).log) == ["kept", flow.REOPENED]


def test_a_dispute_that_arrived_while_the_window_was_closed_is_dated_when_it_is_sealed(tmp_path, monkeypatch):
    """#871's own case: the file came before the reopened window's card, and was sealed after it."""
    agent = _window(tmp_path, monkeypatch)
    f = wire.path(tmp_path, "kestrel", KESTREL.deal_id, "dispute")
    wire.write_atomic(f, b"{}")
    os.utime(f, (1_000, 1_000))
    agent.party.receive = lambda file: None
    clock = [5_000.0]
    monkeypatch.setattr(flow.time, "time", lambda: clock[0])
    agent._disputes()
    mark = agent.party.dir / "handled" / f"{KESTREL.deal_id}.dispute"
    assert float(mark.read_text()) == 5_000.0


def test_a_dispute_a_failed_try_left_unsealed_is_dated_by_the_try_that_sealed_it(tmp_path, monkeypatch):
    """evidencebook#1832: a try that failed before the book kept the dispute leaves no time behind it, so a card cut
    before the try that sealed it does not count it, and its line names it."""
    agent = _window(tmp_path, monkeypatch)
    f = wire.path(tmp_path, "kestrel", KESTREL.deal_id, "dispute")
    wire.write_atomic(f, b"{}")
    tries = []

    def receive(file):
        tries.append(clock[0])
        if len(tries) == 1:
            raise OSError("cut short")
        return {"record": "kept"}

    agent.party.receive = receive
    clock = [5_000.0]
    monkeypatch.setattr(flow.time, "time", lambda: clock[0])
    for at in (5_000.0, 6_000.0):
        clock[0] = at
        agent._disputes()
    assert tries == [5_000.0, 6_000.0]
    assert float((agent.party.dir / "handled" / f"{KESTREL.deal_id}.dispute").read_text()) == 6_000.0


def test_a_dispute_an_earlier_try_kept_keeps_that_tries_time(tmp_path, monkeypatch):
    """A try that failed after the book kept it (the mark was not written): the book says already kept, so the first
    try's time stands, and a card that counts it is never said to leave it out."""
    agent = _window(tmp_path, monkeypatch)
    f = wire.path(tmp_path, "kestrel", KESTREL.deal_id, "dispute")
    wire.write_atomic(f, b"{}")
    answers = iter([OSError("cut short after keeping it"), {"record": "already kept"}])

    def receive(file):
        a = next(answers)
        if isinstance(a, Exception):
            raise a
        return a

    agent.party.receive = receive
    clock = [5_000.0]
    monkeypatch.setattr(flow.time, "time", lambda: clock[0])
    for at in (5_000.0, 6_000.0):
        clock[0] = at
        agent._disputes()
    assert float((agent.party.dir / "handled" / f"{KESTREL.deal_id}.dispute").read_text()) == 5_000.0


def test_a_sellers_dispute_line_names_the_row_disputed(tmp_path):
    # scenario B's warranty claim is a dispute on the battery warranty row, never "the delivery" (#1818 end-to-end run)
    f = tmp_path / "d.json"
    f.write_text(json.dumps({"record": {"payload": {"body": {"row": "warranty_battery"}}}}))
    assert flow._dispute_row(f) == "warranty_battery"
    assert "disputed the battery warranty of deal 01234567;" in flow.dispute_line("deal-0123456789abcdef", "warranty_battery")
    assert "disputed the delivery of deal 01234567;" in flow.dispute_line("deal-0123456789abcdef")
    f.write_text("{}")
    assert flow._dispute_row(f) == flow.pt.DELIVERED  # a file that does not say: the delivery row, as before
    assert screens.ROW_WORDS["warranty_battery"] == "battery warranty"


def test_scenario_b_reads_a_delivery_token_as_its_cast_says_it(monkeypatch):
    monkeypatch.setattr(flow, "SCENARIO", "b")
    monkeypatch.setattr(flow, "SELLERS", {"sparrow": {"observed": "delivered:laptop_1_of_1_battery_91",
                                                      "shipped": "1 used laptop, battery at 91%"}})
    assert flow.buyer_words("delivered:laptop_1_of_1_battery_91") == "1 used laptop, battery at 91%"
    monkeypatch.setattr(flow, "SCENARIO", "a")
    assert flow.buyer_words("partial:badges_150_of_200") == "150 of 200 badges"  # scenario A unchanged


def test_a_warranty_ruling_against_the_seller_orders_a_repair_and_says_so():
    # script v6 run 11 (#1818): inside the battery warranty the ruling orders a repair, and Marlowick reads its duty
    import adjudicator as adj

    r = adj.remedy("warranty_battery", "not_met", "seller", 0)
    assert r == {"kind": "repair", "due": "1970-01-15T00:00:00Z"}  # REMEDY_DAYS after the ruling
    assert adj.remedy("warranty_battery", "met", "seller", 0) is None
    assert adj.remedy("warranty_battery", "not_met", "buyer", 0) is None
    assert adj.remedy(flow.pt.DELIVERED, "not_met", "seller", 0) is None  # scenario A's delivery ruling orders none
    report = {"rows": [{"id": "warranty_battery", "status": "ruled",
                        "ruling": {"value": "not_met", "against": "seller", "remedy_due": "2026-12-30T12:00:00Z"}}]}
    line = screens.ruled_for_seller(report, "")[0]
    assert "battery warranty not met" in line and "It orders you to make a repair by " in line
    assert screens.NO_REFUND not in line
    report["rows"][0] = {**report["rows"][0], "id": flow.pt.DELIVERED}
    report["rows"][0]["ruling"] = {"value": "not_met", "against": "seller", "remedy_due": None}
    assert screens.ruled_for_seller(report, "")[0].endswith(screens.NO_REFUND)  # scenario A unchanged
    assert screens.remedy_words("warranty_battery", None, "you") == ""


def test_scenario_b_rules_name_the_repair_the_warranty_ruling_orders():
    # Sherlock2 on #1920 (Buzz a40f1faf): the repair is in the rules whose digest the agreement cites; A's are unchanged
    import subprocess
    import sys

    code = "import adjudicator as a; print(' '.join(a.RULES_TEXT.split()))"
    run = lambda env: subprocess.run([sys.executable, "-c", code], capture_output=True, text=True, check=True,
                                     cwd=os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                                     env={**os.environ, **env}).stdout
    b = run({"ARD_SCENARIO": "b"})
    assert ("4. It orders no payment and moves no money. When it rules that a seller did not meet a battery warranty, "
            "it orders the seller to make a repair within 14 days of its decision.") in b
    assert "repair" not in run({"ARD_SCENARIO": ""})
