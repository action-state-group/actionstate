# SPDX-License-Identifier: Apache-2.0
"""The demo's own logic that needs no binary: how a /3 card's dispute tally becomes the pack's inputs, the screen's
words for a card and a decision (Sherlock2's what-check on #285), the History page's rows, and the delivery record's
words. capsulectl-deal and capsule-engine are not run here (tests/test_e2e.py runs them)."""
from __future__ import annotations

from datetime import datetime, timezone

import json
import os

import subprocess
import threading
import types

import pytest

import adjudicator as adj
import buyer
import feeds
import flow
import pack as packs
import pages
import screens
import wording

RECEIVED = "Disputes received from other parties, across all counted deals: "  # the page's line (the release set's capsule-viewer)


def card(of=12, held=12, dnh=0, undecided=0, against=0, open_=0, for_=0, split=0, no_finding=0, withdrawn=0):
    by = {"against": against, "for": for_, "no_finding": no_finding, "open": open_, "split": split, "withdrawn": withdrawn}
    by["of"] = sum(by.values())
    return {"derivation": "standard_history/3", "outcomes": {"of": of, "held": held, "did_not_hold": dnh, "undecided": undecided},
            "bands": [{"currency": "BTC", "decade": -8, "held": held, "did_not_hold": dnh, "undecided": undecided, "of": of}],
            "disputes": {"received": {"by_outcome": by, "of": by["of"], "by_forum": {"auto": by["of"], "network": 0, "rail": 0,
                                                                                       "external": 0, "of": by["of"]}},
                         "raised": {"by_outcome": {k: 0 for k in by}, "of": 0}}}


def assessment(verdict, reasons=(), rulings=(), cap=None, price=1000):
    return buyer.Assessment("kestrel", price, verdict, "T0" if verdict == "LIMIT" else "T2", cap, "demo/ard_admission/2.1.0",
                            "d" * 64, list(reasons), [], "r" * 64, {}, buyer.Own(rulings=list(rulings)))


def test_decided_counts_only_decided_disputes_and_split_is_not_lost():
    d = flow.decided(card(against=1, open_=2, split=1, withdrawn=1))
    assert d == {"open": 2, "of": 5, "decided": {"against": 1, "of": 2}}


def test_the_inputs_carry_the_tally_bands_and_the_own_ruling():
    ev = buyer.Evidence("kestrel", card=card(of=13, held=12, dnh=1, against=1))
    own = buyer.Own(deals=1, settled=1, rulings=[{"deal_id": "deal-0123456789abcdef", "at": "2026-11-25T10:00:00Z",
                                                  "row": "delivered", "value": "not_met", "adverse": True}])
    got = buyer.inputs(ev, 1000, own, datetime(2026, 11, 25, tzinfo=timezone.utc))
    assert got["card"]["disputes"] == {"open": 0, "of": 1, "decided": {"against": 1, "of": 1}}
    assert got["card"]["bands"] == [{"currency": "BTC", "decade": -8, "subjects": 13, "adverse": 1}]
    assert got["own"]["verdicts"] == [{"at": "2026-11-25T10:00:00Z", "adverse": True}]
    assert got["card"]["witness"] == buyer.pt.WITNESS_KEY  # filled in by the operator: no verb gives the receipt


def test_the_card_line_says_the_tally_in_words():
    # Steven's words (#272 item 4)
    # no received dispute, no dispute sentence (the page draws none: #829)
    assert screens.card_line(card()) == "12 deals, every one went as agreed."
    assert screens.card_line(card(of=13, dnh=1, against=1)) == (f"13 deals, 1 didn't go as agreed. {RECEIVED}1 "
                                                                "(1 ruled against them).")
    assert "0 didn't go as agreed, 1 not final yet" in screens.card_line(card(of=13, undecided=1))
    assert "did not hold" not in screens.card_line(card(of=13, dnh=1)) and "failed" not in screens.card_line(card(dnh=1))


def test_a_partys_own_card_says_its_own_side():
    # the owner's counts line is the viewer's (#1783): its holder words, never the third party's
    open_ = screens.card_line(card(of=2, held=0, undecided=2), own=True)
    assert open_ == "2 deals, none final yet."
    # #715 item 3: the deal count never says "open" (the page uses it for an open deal and an open dispute); the
    # disputes sentence after it counts an open dispute as "still open"
    assert "open" not in open_.split(". Disputes")[0]
    # a ruled deal the holder owed: Kestrel's own card after the ruling
    assert screens.card_line(card(of=11, held=10, dnh=1, against=1), own=True) == (
        f"11 deals, 1 not met. {RECEIVED}1 (1 ruled against you).")
    # several buckets, in the page's order and only the nonzero ones, grouped digits (#829, Sherlock2: "you" for {name})
    many = screens.card_line(card(of=3, held=3, against=1, open_=1, for_=1, split=1, no_finding=1, withdrawn=1), own=True)
    assert many.endswith(f"{RECEIVED}6 (1 ruled against you, 1 still open, 1 ruled for you, 1 split, 1 no finding, "
                         "1 withdrawn).")
    # both: one ruled against the holder and one still open
    both = screens.card_line(card(of=3, held=1, dnh=1, undecided=1, against=1), own=True)
    assert both.startswith("3 deals, 1 not met, 1 not final yet.")
    assert screens.card_line(card(), own=True) == "12 deals, every one was met."
    for c in (card(of=2, held=0, undecided=2), card(of=3, held=1, dnh=1, undecided=1), card()):
        mine = screens.card_line(c, own=True)
        assert "went as agreed" not in mine and "about it" not in mine, mine
    assert screens.card_line(card(of=0, held=0), own=True) == "No deals in the window, and no disputes."
    five = card(of=2, held=0, undecided=2)
    five["derivation"] = "standard_history/5"
    assert screens.card_line(five, own=True) == open_
    # a card read about another party keeps the third-party words
    assert screens.card_line(card(of=2, held=0, undecided=2)).startswith("2 deals, none final yet.")


def test_a_card_with_no_deals_has_its_own_sentence():
    # Steven's 2fa6abe run (#362): never "0 deals, every one went as agreed"
    line = screens.card_line(card(of=0, held=0))
    assert line == "No deals in the window, and no disputes."
    # Sherlock2's guard: never "no disputes" when the record holds one
    assert screens.card_line(card(of=0, held=0, open_=1)) == f"No deals in the window. {RECEIVED}1 (1 still open)."
    assert "every one" not in screens.card_line(card(of=0, held=0, open_=1))
    raised = card(of=0, held=0)
    raised["disputes"]["raised"] = {"by_outcome": {"open": 1}, "of": 1}  # one the holder raised, none about it
    assert screens.card_line(raised) == "No deals in the window."  # none received: the page draws no line, and says nothing of raised ones


def test_a_name_ending_in_a_period_gets_no_second_one():
    # Steven's 2fa6abe run (#362): "Signed by Alder Print Co.." had a double period
    assert screens.stop("Alder Print Co.") == "Alder Print Co." and screens.stop("Kestrel Print") == "Kestrel Print."
    assert screens.signed_line("Alder Print Co.", "alder").startswith("Signed by Alder Print Co. These")
    for line in (screens.signed_line("Alder Print Co.", "alder", witness_checked=True),):
        assert ".." not in line, line


def test_deal_2_reads_no_from_her_own_ruling_and_the_card_is_not_a_second_strike():
    ev = buyer.Evidence("kestrel", card=card(of=13, dnh=1, against=1))
    ruled = {"deal_id": "deal-0123456789abcdef", "at": "2026-11-25T10:00:00Z", "adverse": True}
    line = screens.decision_line(assessment("NO", ["adverse-adjudication", "disputes-against"], [ruled]), ev)
    assert line.startswith("Not from this seller: you hold a ruling against it (deal 01234567, delivery not met, ruled 2026-11-25).")
    assert "Your rules block a seller you hold a ruling against for 180 days." in line
    assert line.endswith("for 180 days.")  # #1095: the card's dispute counts are on its page, not in the NO line
    assert "Its card also says" not in line and RECEIVED not in line and "does not say which deal" not in line
    assert "decided against it, of" not in line
    # no dispute received: nothing of the card's disputes is said beside the ruling
    none = screens.decision_line(assessment("NO", ["adverse-adjudication"], [ruled]), buyer.Evidence("kestrel", card=card(of=13)))
    assert "Its card also says" not in none and "does not say which deal" not in none


def test_a_second_buyer_sees_limit_from_the_card_alone():
    ev = buyer.Evidence("kestrel", card=card(of=13, dnh=1, against=1))
    line = screens.decision_line(assessment("LIMIT", ["disputes-against"], cap=10), ev)
    assert line == (f"Small orders only: a dispute about this seller was decided against them. Its card says: {RECEIVED}1 (1 ruled against "
                    "them). This pack limits any lost dispute. At this limit the pack allows deals under 10 msat only, so no deal opens at 1,000 msat.")


def test_no_line_a_person_reads_names_the_demo():
    lines = [screens.independence_line(), screens.WITNESS_LINE,
             screens.DISPUTE_RAISED, screens.signed_line("Kestrel Print", "kestrel"),
             screens.signed_line("Kestrel Print", "kestrel", True), screens.sample_note("kestrel"),
             adj.RULES_TEXT]
    assert not [s for s in lines if "demo" in s.lower()]


def test_our_own_witness_is_never_said_not_independent():
    """Steven's u120 and u655: the witness attests existence and time, not the merits; only the adjudicator (and the
    countersigner) say they are not independent of the parties."""
    assert screens.WITNESS_LINE == f"time-stamped by {screens.pt.WITNESS_NAME}."
    assert "isn't independent" in screens.independence_line()  # the viewer's words (evidencebook#1780), not a copy kept here
    for line in (screens.WITNESS_LINE,):
        assert "independent" not in line and "operator" not in line
    assert "independent" not in screens.signed_line("Kestrel Print", "kestrel", True)


def test_the_delivery_record_in_words():
    assert buyer.shipped("partial:badges_150_of_200") == "150 of 200 badges"
    assert buyer.shipped("delivered:badges_200_of_200") == "200 of 200 badges"
    assert buyer._observed({"agent_input": {"body": {"act": "delivered", "observed": "partial:badges_150_of_200"}}}) == \
        "partial:badges_150_of_200"


def test_a_history_input_carries_the_signed_card_and_no_words_of_the_demos_own():
    import hashlib
    import json
    entry = {"deal": "ab" * 32, "agreed_at": "2026-11-25T09:00:00Z", "role": "provided",
             "amount": {"value": "1", "assetCode": "BTC", "assetScale": 8}, "happened": "stamped_by_both",
             "rows": [{"owed_by": "counterparty", "status": "agreed", "value": "met"},
                      {"owed_by": "holder", "status": "ruled", "value": "not_met"}]}
    doc = {"records": [{"capsule_id": "c1"}], "disclosures": {"c1": {"agent_input": {}}},
           "extensions": {"x-standard-history/v0": {"as_of": {"anchor_time": "2026-11-25T10:00:00Z"}, "deals": [entry]}}}
    out = {"verdict": "VALID", "bundle_digest": hashlib.sha256(pages._canonical(doc).encode()).hexdigest()}
    view = pages.owner_card_input(doc, out, name="Kestrel Print", built_at="2026-11-25T10:00:00Z", witnessed=None)
    # the viewer words the status, the ruling and the term from the signed card itself: the input holds the card and no row
    assert view["reader"] == "owner" and view["page"] == "deals" and view["rows"] == [] and view["checks"] == []
    assert json.loads(view["machine"]["text"]) == doc and view["machine"]["verify"]["verdict"] == "VALID"
    member = view["deals"][entry["deal"]]
    # the only members are raw facts of the party's own book: no outcome, result or amount of the demo's own wording
    assert member == {"time_stamped": {"state": "none"}, "countersigned": {"state": "none"},
                      "other_side": {"side": "buyer", "result": "met", "record": entry["deal"][:16]}}
    assert not {"outcome", "result", "asked", "amount_is_floor", "money"} & set(view)


@pytest.mark.skipif(not os.environ.get("CAPSULE_ENGINE"), reason="CAPSULE_ENGINE names the evaluator")
def test_a_card_with_no_dispute_tally_limits_and_a_lost_dispute_limits():
    """The demo pack under capsule-engine: a verified card that carries no dispute tally is not read as clean, and
    one lost dispute limits (Steven's #280 rule); never NO from the card."""
    p = packs.starting()
    now = datetime(2026, 11, 25, tzinfo=timezone.utc)
    clean = buyer.inputs(buyer.Evidence("alder", card=card()), 1000, buyer.Own(), now)
    no_tally = buyer.inputs(buyer.Evidence("alder", card=card()), 1000, buyer.Own(), now)
    no_tally["card"]["disputes"].pop("decided")
    lost = buyer.inputs(buyer.Evidence("kestrel", card=card(of=13, dnh=1, against=1)), 1000, buyer.Own(), now)
    clean["card"].update(first_checkpoint_at="2026-11-24T00:00:00Z", latest_checkpoint_at="2026-11-24T23:00:00Z")
    for d in (no_tally, lost):
        d["card"].update(first_checkpoint_at="2026-11-24T00:00:00Z", latest_checkpoint_at="2026-11-24T23:00:00Z")
    assert buyer.pt.decide(p.path, clean)["verdict"] == "GO"
    for d in (no_tally, lost):
        got = buyer.pt.decide(p.path, d)
        assert got["verdict"] == "LIMIT", got
        row = next(r for r in got["rows"] if r["row"] == "disputes-against")
        assert row["result"] in ("fail", "not_read"), row


@pytest.mark.skipif(not os.environ.get("CAPSULE_ENGINE"), reason="CAPSULE_ENGINE names the evaluator")
def test_the_band_row_gates_t1_one_decade_at_a_time():
    """#401 (Steven's ruling): the band row is the baseline's, from T1. With every other row passing, a deal of 10 msat
    or more needs one band at or above the deal's with at least 10 decided deals, at most 100 per thousand not held;
    a deal under 10 msat (T0) needs none. A failing row limits to T0 unless a lower band earns a higher tier."""
    p = packs.starting()
    now = datetime(2026, 11, 25, tzinfo=timezone.utc)

    def decide(price, bands):
        c = card()
        c["bands"] = [{"currency": "BTC", "decade": dec - 8, "held": of - dnh, "did_not_hold": dnh, "undecided": 0, "of": of}
                      for dec, of, dnh in bands]  # dec is the sat decade: 1 sat = 10^-8 BTC
        d = buyer.inputs(buyer.Evidence("alder", card=c), price, buyer.Own(), now)
        d["card"].update(first_checkpoint_at="2026-11-24T00:00:00Z", latest_checkpoint_at="2026-11-24T23:00:00Z")
        got = buyer.pt.decide(p.path, d)
        assert not got.get("asks"), got
        row = next((r for r in got["rows"] if r["row"] == "band-history"), {})  # a T0 deal does not reach it
        return got["verdict"], got.get("tier"), row.get("result")

    thin = [(0, 9, 0)]  # nine decided deals in the 1 sat band: one short of k
    assert decide(9, thin)[:2] == ("GO", "T0")
    for price in (10, 999, 1000):
        assert decide(price, thin) == ("LIMIT", "T0", "fail"), price
    assert decide(500, [(0, 10, 0)]) == ("GO", "T1", "pass")       # a band above the deal's earns it
    assert decide(500, [(-1, 10, 1)])[::2] == ("GO", "pass")      # 100 per thousand not held still holds
    assert decide(500, [(-1, 10, 2)]) == ("LIMIT", "T0", "fail")  # 200 per thousand does not
    assert decide(500, [(-1, 6, 0), (0, 6, 0)]) == ("LIMIT", "T0", "fail")  # bands are not added across decades
    assert decide(1000, [(0, 10, 0)])[0] == "GO"
    assert decide(1000, [(-1, 10, 0)])[:2] == ("LIMIT", "T1")      # a lower band earns T1, not the deal's T2


def test_the_adjudicators_request_is_the_wire_form(monkeypatch):
    # min_freshness is a bare time on the wire (AAC's evidence request); an object there is refused as request_malformed
    r = adj.request_for("deal-0123456789abcdef")
    assert r["derivation"] == "deal_adjudicator_copy/1" and r["subject"] == {"correlation": "deal-0123456789abcdef"}
    assert r["coverage"] == {"min_freshness": "2020-01-01T00:00:00Z"} and len(r["nonce"]) == 32


def _answer(tmp_path, side, own, held):
    import json
    f = tmp_path / f"answer-{side}.json"
    book = {"records": {str(i): r for i, r in enumerate(own)}, "received": {"records": {str(i): r for i, r in enumerate(held)}}}
    f.write_text(json.dumps({"request": {}, "bundle": {"extensions": {"x-deal-v1": {"book": book}}}, "facts": {}}))
    return f


def test_a_case_reads_the_silent_sellers_own_record_from_the_buyers_held_copy(tmp_path):
    import json
    perform = {"payload": {"body": {"act": "delivered", "observed": "partial:badges_150_of_200"}}}
    stmt = {"payload": {"body": {"statements": [{"row": "delivered", "value": "not_met"}]}}}
    dispute = tmp_path / "d.json"
    dispute.write_text(json.dumps({"record": {"payload": {"body": {"row": "delivered"}}}}))
    case = {"deal_id": "deal-0123456789abcdef", "dispute": dispute, "asked_at": "2026-11-25T10:00:00Z", "ruling": None,
            "parties": {"buyer": "maya", "seller": "kestrel"},
            "answers": {"buyer": {"file": _answer(tmp_path, "buyer", [stmt], [perform]), "at": "2026-11-25T10:00:05Z"}}}
    names = flow.case_names(case)
    c = flow.case_view(case, names)
    assert c.row == "delivered" and c.answered == {"buyer": "2026-11-25T10:00:05Z"}
    assert c.deciding == ["Maya's statement on the delivery: not met",
                          "Kestrel Print's own signed delivery record: 150 of 200 badges"]
    lines = flow.case_lines(c, names)
    assert ("  Kestrel Print: no answer yet (the records shown here come from "
            "Maya's copy)") in lines
    c.signed.discard("seller")
    assert "  Kestrel Print: no answer yet" in flow.case_lines(c, names)
    assert not [x for x in lines if "demo" in x.lower()]
    # #1146: the silent seller's own statement, held by the buyer, stays the seller's and says whose copy it comes from
    case["answers"] = {"buyer": {"file": _answer(tmp_path, "buyer", [], [stmt]), "at": "2026-11-25T10:00:05Z"}}
    held = flow.case_view(case, names)
    assert held.deciding == ["Kestrel Print's statement on the delivery (signed, from Maya's copy): not met"]
    assert any("Kestrel Print: no answer yet" in x for x in flow.case_lines(held, names))
    c.ruling = {"against": "seller", "value": "not_met", "ruling": "ab" * 32}
    assert flow.case_lines(c, names)[1] == "  ruling recorded: not met, against Kestrel Print (ruling abababab…)"


def _pay_world(monkeypatch, check):
    """open_and_pay with every party and rail step recorded in ``calls``; the check returns ``check``."""
    calls, sealed = [], []
    monkeypatch.setattr(buyer.limits, "unpin", lambda maya: calls.append("unpin"))
    monkeypatch.setattr(buyer, "draft_deal", lambda *a, **k: calls.append("draft") or buyer.Deal("deal-01", "alder", "k", 1000, "o", Rail.SEALED))
    monkeypatch.setattr(buyer, "send_deal", lambda *a, **k: calls.append("send"))
    monkeypatch.setattr(buyer, "cancel_draft", lambda *a, **k: calls.append("cancel"))
    monkeypatch.setattr(buyer, "check_payment", lambda *a: calls.append("check") or check)
    monkeypatch.setattr(buyer, "pay", lambda *a, **k: calls.append("pay"))

    class Rail:
        SEALED = "simulated"
        checked_invoice = staticmethod(lambda msat: calls.append("invoice") or type("I", (), {"payment_hash": "h"})())
        pay_invoice = staticmethod(lambda inv: calls.append("paid") or type("P", (), {"reference": "r", "status": "succeeded"})())

    class Who:
        name = "maya"

        def sending(self, deal_id, check_id, rail=""):
            pass

        def notes(self, record_type=""):  # no spending limit confirmed (limits.sealed)
            return []

        def approve(self, deal_id, check, choice, said, shown=None):
            sealed.append((choice, said))
    return calls, sealed, Rail, Who()


class _Reports:
    """A stand-in capsulectl-deal for ``deal rules-result``: records each call, and optionally waits or fails."""
    binary = ""

    def __init__(self, calls, error=None, wait=None):
        self.calls, self.error, self.wait, self.asked, self.logged = calls, error, wait, [], []

    def run(self, *args):
        self.asked.append(args)
        if self.wait:
            assert self.wait.wait(timeout=30)
        self.calls.append("report")
        if self.error:
            raise self.error
        return {"status": "sealed"}


def _reporting(monkeypatch, check, **kw):
    calls, sealed, Rail, who = _pay_world(monkeypatch, check)
    ctl = _Reports(calls, **kw)
    who.ctl, who.log = ctl, ctl.logged.append
    monkeypatch.setattr(buyer, "cancel_takes_unsent", lambda binary: True)
    return calls, Rail, who, ctl


def _reported() -> None:
    for t in threading.enumerate():
        if t.name == buyer.RULES_REPORT:
            t.join(timeout=30)
            assert not t.is_alive()


def _buys(who, Rail, answer):
    return buyer.open_and_pay(None, who, "alder", "k", assessment("GO"), {}, Rail, "Pay?", answer, print, simulated=True)


@pytest.mark.parametrize("answer,last", [("yes", "pay"), ("no", "cancel"), ("no_answer", "cancel")])
@pytest.mark.parametrize("proceed", [True, False])
def test_the_rules_are_reported_once_after_the_payment_or_the_cancellation(monkeypatch, answer, last, proceed):
    # evidencebook-skills#971: every check, paused or not
    calls, Rail, who, ctl = _reporting(monkeypatch, {"proceed": proceed, "check_id": "c", "card": "C"})
    _buys(who, Rail, lambda q: answer)
    _reported()
    assert calls[-2:] == [last, "report"] and ctl.asked == [("rules-result", "--deal", "deal-01", "--check", "c")]


def test_the_rules_are_reported_after_a_refusal_and_a_failed_payment_and_not_before_a_check(monkeypatch):
    import pay
    deny = {"verdict": "deny", "proceed": False, "check_id": "c", "rules": {"status": "evaluated", "findings": []}}
    calls, Rail, who, ctl = _reporting(monkeypatch, deny)
    monkeypatch.setattr(buyer.limits, "refusal", lambda check: ["never"])
    with pytest.raises(buyer.pt.Refused):
        _buys(who, Rail, lambda q: "yes")
    _reported()
    assert calls[-2:] == ["cancel", "report"]

    calls, Rail, who, ctl = _reporting(monkeypatch, {"proceed": True, "check_id": "c"})
    who.payment_failed = lambda *a, **k: calls.append("failed")

    def boom(inv):
        raise pay.PaymentFailed("status failed")
    monkeypatch.setattr(Rail, "pay_invoice", staticmethod(boom))
    with pytest.raises(pay.PaymentFailed):
        _buys(who, Rail, lambda q: "yes")
    _reported()
    assert calls[-2:] == ["failed", "report"]

    # nothing completed: a check that never returned, an offer that could not be sent, a cancellation that failed
    for name, patch in (("invoice", lambda: monkeypatch.setattr(Rail, "checked_invoice", staticmethod(boom))),
                        ("send", lambda: monkeypatch.setattr(buyer, "send_deal", lambda *a: (_ for _ in ()).throw(OSError("down")))),
                        ("cancel", lambda: monkeypatch.setattr(buyer, "cancel_draft",
                                                               lambda *a: (_ for _ in ()).throw(OSError("down"))))):
        calls, Rail, who, ctl = _reporting(monkeypatch, {"proceed": True, "check_id": "c"})
        patch()
        with pytest.raises((OSError, pay.PaymentFailed)):
            _buys(who, Rail, lambda q: "no" if name == "cancel" else "yes")
        _reported()
        assert ctl.asked == [], name


def test_a_report_that_fails_or_blocks_changes_nothing_the_person_gets(monkeypatch):
    calls, Rail, who, ctl = _reporting(monkeypatch, {"proceed": True, "check_id": "c"}, error=buyer.pt.Refused("no verb"))
    assert _buys(who, Rail, lambda q: "yes")
    _reported()
    assert "failed" in ctl.logged[-1] and "no verb" in ctl.logged[-1]

    release = threading.Event()
    for answer in ("yes", "no"):
        calls, Rail, who, ctl = _reporting(monkeypatch, {"proceed": True, "check_id": "c"}, wait=release)
        made = _buys(who, Rail, lambda q, answer=answer: answer)  # returns while the report is still held
        assert (made is not None) is (answer == "yes") and "report" not in calls
    release.set()
    _reported()


def test_the_report_outlives_a_daemon_tool_thread_and_a_thread_that_will_not_start_changes_nothing(monkeypatch):
    calls, Rail, who, ctl = _reporting(monkeypatch, {"proceed": True, "check_id": "c"})
    release, made = threading.Event(), []
    ctl.wait = release
    tool = threading.Thread(target=lambda: made.append(_buys(who, Rail, lambda q: "yes")), daemon=True)
    tool.start()
    tool.join(timeout=30)
    assert made and [t.daemon for t in threading.enumerate() if t.name == buyer.RULES_REPORT] == [False]
    release.set()
    _reported()

    def no_thread(self):
        raise RuntimeError("can't start new thread")
    monkeypatch.setattr(buyer.threading.Thread, "start", no_thread)
    for answer, last in (("yes", "pay"), ("no", "cancel")):
        calls, Rail, who, ctl = _reporting(monkeypatch, {"proceed": True, "check_id": "c"})
        assert (_buys(who, Rail, lambda q, answer=answer: answer) is not None) is (answer == "yes")
        assert calls[-1] == last and "not started" in ctl.logged[-1]


def test_nothing_reaches_the_seller_before_the_persons_yes(monkeypatch):
    # evidencebook-skills#289: the payment is checked on the unsent offer and the dialog comes first; a no sends nothing
    # (the unsent offer is cancelled), and a yes sends the offer only then
    calls, sealed, Rail, who = _pay_world(monkeypatch, {"proceed": True, "check_id": "c"})
    a = assessment("GO")
    shown = []

    def ask(answer):
        return lambda q: calls.append("ask") or shown.append(q) or answer
    assert buyer.open_and_pay(None, who, "alder", "k", a, {}, Rail, "Pay?", ask(False), print, simulated=True) is None
    assert calls == ["unpin", "draft", "invoice", "check", "ask", "cancel"]
    assert (shown[0].title, shown[0].text, shown[0].yes) == ("Approve this payment", "Pay?", "Pay")  # no card: a pass
    calls.clear()
    assert buyer.open_and_pay(None, who, "alder", "k", a, {}, Rail, "Pay?", ask(True), print, simulated=True)
    assert calls == ["unpin", "draft", "invoice", "check", "ask", "send", "paid", "pay"]
    assert sealed == []  # a check that passed needs no answer sealed


def test_a_deal_software_without_unsent_stops_before_a_draft(monkeypatch, tmp_path):
    # evidencebook-skills#935: an order it could not cancel as unsent is never drafted; a set-up run again replaces the
    # binary at the same path, and the next order goes on
    calls, sealed, Rail, who = _pay_world(monkeypatch, {"proceed": True, "check_id": "c"})
    binary = tmp_path / "capsulectl-deal"
    ctl = _Reports([])  # the payment that goes through reports its rules on it
    ctl.binary = str(binary)
    who.ctl, who.log = ctl, ctl.logged.append

    def pays():
        return buyer.open_and_pay(None, who, "alder", "k", assessment("GO"), {}, Rail, "Pay?", lambda q: "yes", print,
                                  simulated=True)

    def write(body):
        binary.write_text(f"#!/bin/sh\n{body}\n")
        binary.chmod(0o755)
    for body in (None, "echo '--out string'", "echo '--unsent'; exit 1"):  # no binary, v0.1.5, a help that fails
        if body is not None:
            write(body)
        with pytest.raises(buyer.pt.Refused) as refused:
            pays()
        assert str(refused.value) == buyer.OLD_DEAL_SOFTWARE
        assert calls == [] and sealed == []
        calls.clear()
    def hangs(*a, **k):
        raise subprocess.TimeoutExpired("capsulectl-deal", 30)
    with monkeypatch.context() as mp:
        mp.setattr(buyer.subprocess, "run", hangs)
        with pytest.raises(buyer.pt.Refused):
            pays()
    assert calls == []
    write("echo '--unsent'")
    assert pays()
    assert "draft" in calls and "paid" in calls


def test_the_unsent_drafts_cancel_says_unsent():
    ran = []
    who = type("Who", (), {"run": lambda self, *a: ran.append(a), "tmp": lambda self, n: n})()
    buyer.cancel_draft(who, buyer.Deal("deal-01", "alder", "k", 1000, "offer-digest"))
    assert ran == [("offer", "cancel", "offer-digest", "--unsent", "--out", "cancel.json")]


def test_a_paused_payment_shows_and_seals_the_card(monkeypatch):
    # Sherlock2's ruling on evidencebook#890 (Option A): the card the answer is sealed with is on the screen, in full
    card = "PAUSED FOR YOU\nPay 1,000 msat to Alder?"
    calls, sealed, Rail, who = _pay_world(monkeypatch, {"proceed": False, "check_id": "c", "card": card})
    shown = []
    assert buyer.open_and_pay(None, who, "alder", "k", assessment("GO"), {}, Rail, "Pay?",
                              lambda q: shown.append(q) or "yes", print, simulated=True)
    assert shown[0].text == f"Pay?\n\n{screens.CARD_HEAD}\n{card}"
    assert sealed == [("proceed", f"Approve this payment\n{shown[0].text}\nAnswer: Pay")]


def test_only_a_no_to_a_paused_payment_is_sealed(monkeypatch):
    # #239 finding 11: no answer is never sealed as a decline; a no is the person's hold
    for how, want in (("no", [("hold", "Answer: Cancel")]), ("no_answer", []), ("not_shown", []), (False, [])):
        calls, sealed, Rail, who = _pay_world(monkeypatch, {"proceed": False, "check_id": "c", "card": "C"})
        assert buyer.open_and_pay(None, who, "alder", "k", assessment("GO"), {}, Rail, "Pay?", lambda q: how, print,
                                  simulated=True) is None
        assert calls[-1] == "cancel" and "send" not in calls and "paid" not in calls
        assert [(c, s.rsplit("\n", 1)[1]) for c, s in sealed] == want


def test_a_payment_the_rules_refuse_is_not_put_to_the_person(monkeypatch):
    # a failing NEVER rule (23 to 25) denies: no dialog, nothing sealed as an answer, the unsent offer cancelled
    # each reason in capsulectl's words for the finding (evidencebook#1241), never the demo's own
    never = {"id": "r23-secrets-and-authentication", "check": "credential_pattern/1.0.0", "verdict": "fail",
             "disposition": "deny", "reason": "the act carries a credential (pattern: token)",
             "words": "the act carries a credential (pattern: token)"}
    deny = lambda *findings: {"verdict": "deny", "proceed": False, "check_id": "c",
                              "rules": {"status": "evaluated", "verdict": "deny", "findings": list(findings)}}
    calls, sealed, Rail, who = _pay_world(monkeypatch, deny(never))
    with pytest.raises(buyer.pt.Refused, match=r"refused by your rules, not put to you: the act carries a credential \(pattern: token\);"):
        buyer.open_and_pay(None, who, "alder", "k", assessment("GO"), {}, Rail, "Pay?",
                           lambda q: pytest.fail("asked"), print, simulated=True)
    assert calls == ["unpin", "draft", "invoice", "check", "cancel"] and sealed == []
    # a capsulectl that does not word its findings: the refusal is not worded by the demo either, and nothing is paid
    calls, sealed, Rail, who = _pay_world(monkeypatch, deny({k: v for k, v in never.items() if k != "words"}))
    with pytest.raises(buyer.limits.LimitError, match="gave no words for rule r23-secrets-and-authentication"):
        buyer.open_and_pay(None, who, "alder", "k", assessment("GO"), {}, Rail, "Pay?",
                           lambda q: pytest.fail("asked"), print, simulated=True)
    assert calls == ["unpin", "draft", "invoice", "check", "cancel"] and sealed == []


def test_a_failure_after_the_check_cancels_the_unsent_offer(monkeypatch):
    calls, sealed, Rail, who = _pay_world(monkeypatch, {"proceed": False, "check_id": "c", "card": "C"})

    def broken(q):
        raise RuntimeError("the dialog crashed")
    with pytest.raises(RuntimeError):
        buyer.open_and_pay(None, who, "alder", "k", assessment("GO"), {}, Rail, "Pay?", broken, print, simulated=True)
    assert calls[-1] == "cancel" and "send" not in calls


def test_the_payment_is_counted_as_sent_before_money_moves(monkeypatch):
    # capsulectl checks the rules again at `settle --sent`: a refusal there must come before the rail pays
    calls, sealed, Rail, who = _pay_world(monkeypatch, {"proceed": True, "check_id": "c"})
    who.sending = lambda deal_id, check_id, rail="": calls.append(f"sending {rail}")
    buyer.open_and_pay(None, who, "alder", "k", assessment("GO"), {}, Rail, "Pay?", lambda q: "yes", print, simulated=True)
    assert calls.index("sending simulated") < calls.index("paid")  # the deal's rail, before money moves


def test_a_failed_payment_is_closed_and_an_unknown_one_stays_in_flight(monkeypatch):
    # the payment is counted as sent before the rail pays: a payment the rail says failed is closed as failed, so it no
    # longer counts against the limit; any other error leaves its outcome unknown, and it stays counted
    import pay
    for error, closed in ((pay.PaymentFailed("status failed"), True), (pay.RailError("exit 1: timeout"), False)):
        calls, sealed, Rail, who = _pay_world(monkeypatch, {"proceed": True, "check_id": "c"})
        who.payment_failed = lambda deal_id, check_id, rail="": calls.append("failed")

        def boom(inv, error=error):
            raise error
        monkeypatch.setattr(Rail, "pay_invoice", staticmethod(boom))
        with pytest.raises(pay.RailError):
            buyer.open_and_pay(None, who, "alder", "k", assessment("GO"), {}, Rail, "Pay?", lambda q: "yes", print,
                               simulated=True)
        assert ("failed" in calls) is closed and "cancel" not in calls  # the offer was sent: it is not withdrawn


def test_unsetting_the_limit_removes_the_demos_checker(tmp_path):
    import limits
    ran = []
    maya = type("M", (), {"dir": tmp_path, "run": lambda self, *a: ran.append(a)})()
    limits.unpin(maya)
    assert ran == []  # no limits file of the demo's: the profile is left as it is
    (tmp_path / "spending-limit.json").write_text("{}")
    limits.unpin(maya)
    assert ran == [("profile", "update", "--rules-checker", "")] and not (tmp_path / "spending-limit.json").exists()


def test_the_terminal_shows_the_question_and_returns_its_answer(monkeypatch, capsys):
    import demo
    q = buyer.Question("This order goes over your 7-day limit", "line\n\nSaved with your answer:\nCARD", "Buy anyway",
                       "Don't buy")
    run = type("R", (), {"auto": False})()
    for typed, want in (("y", "yes"), ("", "no"), ("n", "no")):
        monkeypatch.setattr("builtins.input", lambda prompt: typed)
        assert demo.Script.answer(run, q) == want
    out = capsys.readouterr().out
    assert "This order goes over your 7-day limit\nline\n\nSaved with your answer:\nCARD" in out


def _cap(period, limit, value, verdict="pass"):
    """A caps finding as capsulectl's ``deal check`` prints it: capsule-engine's finding (with its disposition when it
    fails, capsule-engine#347) and capsulectl's ``words`` (evidencebook#1241: the card's phrase for a limit it is over,
    else the finding's id)."""
    fid = f"r05-spending-limits#{period}"
    f = {"id": fid, "check": "caps/5.1.0", "verdict": verdict, "limit": limit, "value": value, "words": fid}
    if verdict == "fail":
        f["disposition"] = "ask"
        f["words"] = (f"over your {limit:,} msat 7-day limit: {value:,} msat in 7 days with this order" if period == "7d"
                      else f"over your {limit:,} msat per-order limit")
    return f


def _rules(*findings, verdict="escalate", limit=2000, weekly=None):
    caps = [_cap("per_purchase", limit, 1000), _cap("7d", weekly or limit, 1000)]
    over = {f["id"]: f for f in findings}
    return {"status": "evaluated", "verdict": verdict, "findings": [over.pop(c["id"], c) for c in caps] + list(over.values())}


WEEKLY_OVER = {**_cap("7d", 2000, 3000, "fail"), "reason": "the 7-day total with this purchase is over the 7-day limit you set"}
ORDER_OVER = _cap("per_purchase", 2000, 3000, "fail")
NEW_MERCHANT = {"id": "r06-new-merchant", "check": "counterparty_seen_before/4.0.0", "verdict": "fail", "disposition": "ask",
                "reason": "no earlier payment to this merchant from this profile",
                "words": "no earlier payment to this merchant from this profile"}
#: a DO rule failing beside r06 on the same check: capsule-engine says what it does (ask), and capsulectl words it the same
ORDINARY = {**NEW_MERCHANT, "id": "r02-ordinary-purchase"}


def test_the_held_order_question_has_a_layout_for_each_hold():
    import limits
    cases = {
        "weekly only": ([WEEKLY_OVER], "This order goes over your 7-day limit",
                        ["Spent in the last 7 days: 2 sat", "With this order: 3 sat", "Your 7-day limit: 2 sat"]),
        "per-order only": ([ORDER_OVER], "This order goes over your per-order limit",
                           ["This order: 3 sat", "Your per-order limit: 2 sat"]),
        "both limits": ([WEEKLY_OVER, ORDER_OVER], screens.HELD_TITLE,
                        ["Over your 2,000 msat per-order limit",
                         "Over your 2,000 msat 7-day limit: 3,000 msat in 7 days with this order"]),
        "another rule only": ([NEW_MERCHANT, ORDINARY], screens.HELD_TITLE,
                              ["No earlier payment to this merchant from this profile"]),
        "a limit and another rule": ([WEEKLY_OVER, NEW_MERCHANT], screens.HELD_TITLE,
                                     ["Over your 2,000 msat 7-day limit: 3,000 msat in 7 days with this order",
                                      "No earlier payment to this merchant from this profile"]),
    }
    for name, (findings, title, lines) in cases.items():
        held = limits.read({"verdict": "pause", "rules": _rules(*findings)}, limits.Limits(2000, 2000))
        got_title, text = screens.hold_question("badges", 1000, held.limits, held.reasons, held.over_limit, "Alder")
        assert got_title == title, name
        body = text.split("\n")
        assert body[0] == "badges from Alder for 1 sat. Nothing has been paid yet.", name
        assert body[1:-1] == lines, name  # every reason, each once, in capsulectl's words
        assert body[-1] == screens.HELD_FOOT == "Your answer is saved in your own records of this deal.", name


@pytest.mark.parametrize("over", ["per-order", "7-day", "both"])
def test_the_reasons_layouts_first_price_takes_the_unit_of_the_figures_it_stands_beside(over):
    """What the flow puts up when another rule holds the order too: the findings, limits.read, then the question (#1783)."""
    import limits
    set_ = limits.Limits(1500 if over != "7-day" else 20000, 1500 if over != "per-order" else 20000)
    caps = [_cap("per_purchase", set_.per_order, 2000, "fail" if over != "7-day" else "pass"),
            _cap("7d", set_.weekly, 2000, "fail" if over != "per-order" else "pass")]
    held = limits.read({"verdict": "pause", "rules": _rules(*caps, NEW_MERCHANT, limit=set_.per_order, weekly=set_.weekly)}, set_)
    _, text = screens.hold_question("badges", 2000, held.limits, held.reasons, held.over_limit, "Alder", None, held.compared)
    assert text.startswith("badges from Alder for 2,000 msat. ")


@pytest.mark.parametrize("limit, said, within", [(3000, "2 sat", "3 sat"), (2500, "2,000 msat", "2,500 msat")],
                         ids=["a limit in sat", "a limit in msat"])
def test_the_list_and_the_assessment_take_the_unit_of_her_limit(limit, said, within):
    """#1783 (Sherlock a56238a7): the list's price and the assessment's amounts are in the unit her limit is set in."""
    import limits
    set_ = limits.Limits(limit, limit)
    assert screens.search_price(2000, set_) == said
    assert f"Within your limit of {within} for one order" in screens.within_limit(2000, set_)
    a = types.SimpleNamespace(verdict="GO", price_msat=2000)
    assert screens.decision_line(a, None, 10000, set_.per_order, set_).startswith(f"Good to buy: {said} is within")
    assert screens.paid_line(2000, None, "paid", False, limits=set_).startswith(f"invoice {said}")
    import feeds
    feeds.count_in(limit)  # the purchase in hand: every later amount takes its unit
    assert screens.limit_question("weekly", 3000)[1].startswith(
        "Set your 7-day limit to 3 sat?" if limit == 3000 else "Set your 7-day limit to 3,000 msat?")
    under = limits.Limits(per_order=1500)
    assert "but 2,000 msat is over your limit of 1,500 msat" in screens.over_limit_line(a, under)


def test_a_fee_and_a_one_limit_hold_take_the_unit_of_both_limits():
    """#1783: a zero fee beside the invoice, and a hold over one limit of two, stay in the limits' unit."""
    import limits
    said = screens.paid_line(2000, 0, "paid", False, limits=limits.Limits(per_order=2500))
    assert said.startswith("invoice 2,000 msat") and "(fee 0 msat)" in said
    _, text = screens.hold_question("badges", 2000, {"per_order": (1000, 2000)}, [], True, compared=(1000, 4500, 1000, 2000))
    assert "for 2,000 msat" in text and "This order: 2,000 msat" in text


def test_the_limit_is_read_from_the_sealed_check():
    import limits
    assert limits.read({"verdict": "pass", "rules": _rules(verdict="allow")}, limits.Limits(2000, 2000)) is None  # within the limit
    # a deny the counterparty's History alone caused: capsulectl asks (pause), so it is a hold
    alone = {**_rules({**NEW_MERCHANT, "disposition": "deny"}, verdict="deny"), "received_history": {"alone_deny": True}}
    assert limits.read({"verdict": "pause", "rules": alone}, limits.Limits(2000, 2000)).reasons == [
        "no earlier payment to this merchant from this profile"]
    assert limits.read({"rules": {"status": "not_configured"}}, limits.Limits()) is None  # no limit set
    with pytest.raises(limits.LimitError, match="was not checked"):
        limits.read({"rules": {"status": "not_evaluated", "reason": "the rules checker refused the record"}}, limits.Limits(2000, 2000))
    with pytest.raises(limits.LimitError, match="the rules checker refused the record; nothing was paid"):
        limits.read({"rules": {"status": "not_evaluated", "reason": "the rules checker refused the record"}}, limits.Limits(2000))
    with pytest.raises(limits.LimitError, match="did not apply your spending limit"):
        limits.read({"verdict": "pass", "rules": _rules(verdict="allow", limit=50000)}, limits.Limits(2000, 2000))  # the pack's own figure: the file was not read


def test_the_limits_profile_carries_each_limit_in_its_own_parameter():
    import limits
    profile = lambda caps: {"format": "policy-profile/v0", "packs": [{"pack": "asg/everyday", "parameters": {"caps": caps}}]}
    # the most for one order is per_action_minor, the most over 7 days is caps_minor (#562): two different figures
    assert limits.limits_profile(limits.Limits(2000, 3000)) == profile(
        {"caps_minor": {"money.purchase": 3000}, "per_action_minor": {"money.purchase": 2000}})
    # a limit not set is not copied from the other (how the engine leaves it unchecked: capsule-engine#340)
    assert limits.limits_profile(limits.Limits(per_order=2000)) == profile({"per_action_minor": {"money.purchase": 2000}})
    assert limits.limits_profile(limits.Limits(weekly=3000)) == profile({"caps_minor": {"money.purchase": 3000}})
    # the checker is told which period to leave unchecked, only for a period her sealed limits leave unset (#340)
    assert limits.unchecked_args(limits.Limits(per_order=2000)) == ["--unchecked-caps", "window"]
    assert limits.unchecked_args(limits.Limits(weekly=3000)) == ["--unchecked-caps", "per_action"]
    assert limits.unchecked_args(limits.Limits(2000, 3000)) == []
    with pytest.raises(limits.LimitError):
        limits.limits_profile(limits.Limits())


def test_a_held_order_names_the_limit_it_is_over_with_that_limits_own_figure():
    """#562: an order over the per-order limit only, over the weekly limit only and over both, with two different
    figures (2,000 per order and 5,000 over 7 days), and a limit not set (the pack's default is never "your" limit)."""
    import limits
    both = limits.Limits(2000, 5000)
    order = _cap("per_purchase", 2000, 3000, "fail")
    week = _cap("7d", 5000, 6000, "fail")

    def hold(*findings, set_=both):
        held = limits.read({"verdict": "pause", "rules": _rules(*findings, limit=2000, weekly=5000)}, set_)
        return held, screens.hold_question("badges", 3000, held.limits, held.reasons, held.over_limit, "Alder")
    held, (title, text) = hold(order)
    assert held.limits == {"per_order": (2000, 3000)} and title == "This order goes over your per-order limit"
    assert "Your per-order limit: 2 sat" in text and "5 sat" not in text
    held, (title, text) = hold(week)
    assert held.limits == {"weekly": (5000, 6000)} and title == "This order goes over your 7-day limit"
    assert "Your 7-day limit: 5 sat" in text and "2 sat" not in text
    held, (title, text) = hold(order, week)
    assert title == screens.HELD_TITLE and held.limits == {"per_order": (2000, 3000), "weekly": (5000, 6000)}
    assert "over your 2,000 msat per-order limit" in text.lower() and "over your 5,000 msat 7-day limit" in text.lower()
    # one limit set: the engine leaves the other period unchecked (capsule-engine#340) and prints no finding for it, so the
    # set period's finding is the only caps finding: held to her figure, pass or hold, and required
    only = lambda f, **kw: {**_rules(**kw), "findings": [f]}
    per_pass = _cap("per_purchase", 2000, 1000)
    week_pass = _cap("7d", 5000, 1000)
    assert limits.read({"verdict": "pass", "rules": only(per_pass, verdict="allow")}, limits.Limits(per_order=2000)) is None
    assert limits.read({"verdict": "pass", "rules": only(week_pass, verdict="allow")}, limits.Limits(weekly=5000)) is None
    held = limits.read({"verdict": "pause", "rules": only(order)}, limits.Limits(per_order=2000))
    assert held.limits == {"per_order": (2000, 3000)}
    held = limits.read({"verdict": "pause", "rules": only(week)}, limits.Limits(weekly=5000))
    assert held.limits == {"weekly": (5000, 6000)}
    for set_, finding in ((limits.Limits(per_order=2000), week_pass), (limits.Limits(weekly=5000), per_pass),  # missing
                          (limits.Limits(per_order=2000), {**per_pass, "limit": 9000})):  # another figure
        with pytest.raises(limits.LimitError, match="did not apply your spending limit"):
            limits.read({"verdict": "pass", "rules": only(finding, verdict="allow")}, set_)
    # a set limit whose caps finding carries another figure is refused, whichever period it is
    for bad in (_rules(limit=9000, weekly=5000), _rules(limit=2000, weekly=9000)):
        with pytest.raises(limits.LimitError, match="did not apply your spending limit"):
            limits.read({"verdict": "pass", "rules": bad}, both)
    # a book from before #562: one figure, both limits
    old = Book_()
    old.note(limits.LIMIT_SET, {"limit_msat": 2000, "said": "x\nAnswer: Set limit"})
    assert limits.sealed(old) == limits.Limits(2000, 2000)


class Book_:
    def __init__(self):
        self.records = []

    def note(self, record_type, statement, **kw):
        self.records.append({"type": record_type, "statement": statement})

    def notes(self, record_type=""):
        return [n for n in self.records if not record_type or n["type"] == record_type]


class _MayaOffering:
    name = "maya"

    def __init__(self, tmp_path):
        self.tmp_path = tmp_path

    def offer(self, *a, **k):
        f = self.tmp_path / "offer.json"
        f.write_text("{}")
        return {"deal_id": "deal-0123456789abcdef", "offer": "o" * 64, "file": str(f)}

    def note(self, *a, **k):
        return {"record_id": "r"}

    def intent(self, *a, **k):
        return "i" * 64


def test_an_offer_the_seller_did_not_answer_is_withdrawn(monkeypatch, tmp_path):
    # a seller window opened later must not agree to a deal nobody pays (its card would count it undecided)
    import wire
    monkeypatch.setattr(flow, "WAIT_S", 0)
    with pytest.raises(buyer.NoAgreement) as exc:
        buyer.open_deal(tmp_path, _MayaOffering(tmp_path), "alder", "k", assessment("GO"), {}, lambda *_: None, me="maya")
    # #1064: a seller that refused the offer sends nothing, so the buyer names no cause (not "did not answer", not "window closed")
    assert str(exc.value) == (f"No agreement from {buyer.label('alder')} arrived in 0 s: the offer is withdrawn, "
                              "nothing was paid")
    assert wire.pending(tmp_path, "alder", "offer") == [] and wire.pending(tmp_path, "alder", "from") == []


@pytest.mark.parametrize("outcome, tail", [
    ("already_accepted", ", and the offer could not be withdrawn because {seller} had already picked it up: it may still "
                         "be agreed. Nothing was paid"),
    ("uncertain", ", and the withdrawal of the offer could not be confirmed: the offer may stand. Nothing was paid")])
def test_an_offer_that_may_stand_names_no_cause_either(monkeypatch, tmp_path, outcome, tail):
    monkeypatch.setattr(flow, "WAIT_S", 0)
    monkeypatch.setattr(buyer.link, "withdraw", lambda *a, **k: outcome)
    with pytest.raises(buyer.pt.Refused) as exc:
        buyer.open_deal(tmp_path, _MayaOffering(tmp_path), "alder", "k", assessment("GO"), {}, lambda *_: None, me="maya")
    seller = buyer.label("alder")
    assert isinstance(exc.value, buyer.NoAgreement)
    assert str(exc.value) == f"No agreement from {seller} arrived in 0 s" + tail.format(seller=seller)


# -- stamps on demand (#297) -------------------------------------------------------------------------------------------

def test_add_witness_names_the_hosted_witness_once(tmp_path, monkeypatch):
    import party as pt

    monkeypatch.setenv("ARD_WITNESS", "public")
    p = pt.Party(tmp_path, "seller")
    prof = p.dir / ".config" / "capsule" / "profiles" / f"{p.profile}.yaml"
    prof.parent.mkdir(parents=True)
    prof.write_text("name: x\ncheckpoint:\n    signing:\n        file: k\ncadence:\n  interval: 1m\n")
    p.add_witness()
    p.add_witness()
    text = prof.read_text()
    assert text.count(f"endpoint: {pt.WITNESS_URL}") == 1 and text.count(f"public_key: {pt.WITNESS_KEY}") == 1
    assert text.index("checkpoint:") < text.index("endpoint:") < text.index("signing:")
    prof.write_text("name: x\n")
    with pytest.raises(pt.Refused):
        p.add_witness()


def test_the_witness_directory_marks_the_runs_witness_as_its_own(monkeypatch):
    """#479, Steven's u655: the directory every page and verify takes marks the run's witness ``own_witness``, so a
    receipt page draws no "not listed as independent" line for it; ``independent_of`` stays unset. The hosted witness
    and the local test witness alike, since the operator reads the page in both."""
    import party as pt

    for url, key, name in ((pt.HOSTED_WITNESS_URL, pt.HOSTED_WITNESS_KEY, "Action State's witness"),
                           ("https://localhost:8443", "ab" * 32, "the local test witness")):
        monkeypatch.setattr(pt, "WITNESS_URL", url)
        monkeypatch.setattr(pt, "WITNESS_KEY", key)
        monkeypatch.setattr(pt, "WITNESS_NAME", name)
        assert pt.witness_directory() == {"witnesses": [
            {"name": name, "endpoint": url, "key_ids": [key], "own_witness": True}]}


def test_the_e2e_names_a_local_witness_only_where_a_party_asked_for_one(tmp_path, monkeypatch):
    """#371: with ARD_E2E_WITNESS_URL and _KEY, test_e2e names that witness, and the demo's own code (#382) makes a
    witnessed profile with --no-witness and then names it; one made without a witness (seed's sellers and sample
    buyers) stays without; one variable alone is refused."""
    import party as pt
    from test_e2e import _local_witness

    monkeypatch.setenv("ARD_WITNESS", "public")
    calls = []

    def ctl_run(self, *args):  # what deal init writes, without the witness lines
        calls.append(args)
        prof = self.dir / ".config" / "capsule" / "profiles" / f"{self.profile}.yaml"
        prof.parent.mkdir(parents=True, exist_ok=True)
        prof.write_text("name: x\ncheckpoint:\n    signing:\n        file: k\n")
        return {}
    monkeypatch.setattr(pt.Party, "run", ctl_run)
    monkeypatch.setenv("ARD_E2E_WITNESS_URL", "https://localhost:8443")
    with pytest.MonkeyPatch.context() as m:
        with pytest.raises(pytest.UsageError):
            _local_witness(m)
    monkeypatch.setenv("ARD_E2E_WITNESS_KEY", "ab" * 32)
    with pytest.MonkeyPatch.context() as m:
        _local_witness(m)
        assert buyer.OPERATOR_FACTS["witness"] == "ab" * 32
        for name, witnessed in (("seller", True), ("sample", False)):
            p = pt.Party(tmp_path, name)
            p.create("node", witness=witnessed)
            init = next(c for c in reversed(calls) if c[0] == "init")
            assert init.count("--no-witness") == 1
            text = (p.dir / ".config" / "capsule" / "profiles" / f"{p.profile}.yaml").read_text()
            assert ("endpoint: https://localhost:8443" in text) is witnessed
    assert buyer.OPERATOR_FACTS["witness"] == pt.WITNESS_KEY != "ab" * 32  # undone with the context


def test_a_seller_agent_waits_for_the_minute_its_sample_deals_count_held(tmp_path, monkeypatch):
    import time
    from types import SimpleNamespace

    from cast import HELD_FROM

    slept = []
    # flow's own clock only: a log line's time runs the words command, and waiting for a process sleeps too
    monkeypatch.setattr(flow, "time", SimpleNamespace(time=time.time, sleep=slept.append))
    agent = flow.SellerAgent.__new__(flow.SellerAgent)
    agent.home, agent.label, agent.log = tmp_path, "Kestrel Print", []
    agent._lock = __import__("threading").Lock()
    agent.wait_sample_held()  # no seed file: no wait
    (tmp_path / HELD_FROM).write_text(str(int(time.time()) - 5))
    agent.wait_sample_held()  # past: no wait
    assert slept == []
    (tmp_path / HELD_FROM).write_text(str(int(time.time()) + 30))
    agent.wait_sample_held()
    assert len(slept) == 1 and 25 < slept[0] <= 31


def test_a_sample_deals_window_ends_at_the_seeds_whole_second():
    """seed.sample_deal hands offer ``window_end - int(now)`` seconds; offer writes now plus that, cut to the second:
    the deal's window ends exactly at window_end (or a second later), never before the seed's own check."""
    from datetime import timedelta

    import party as pt

    window_end = 1_795_620_090
    for frac in (0.0, 0.2, 0.7, 0.999):
        now = datetime.fromtimestamp(1_795_620_010 + frac, tz=timezone.utc)
        left = window_end - int(now.timestamp())
        end = datetime.strptime(pt._iso(now + timedelta(seconds=left)), "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=timezone.utc)
        assert end.timestamp() == window_end, frac


def test_a_stamp_is_tried_again_only_with_time_left(monkeypatch):
    import party as pt

    monkeypatch.setenv("ARD_WITNESS", "public")
    clock = [0.0]
    monkeypatch.setattr(pt.time, "monotonic", lambda: clock[0])
    monkeypatch.setattr(pt.time, "sleep", lambda s: clock.__setitem__(0, clock[0] + s))
    p = pt.Party.__new__(pt.Party)
    p.name, tries = "x", []

    def slow_refused(*_):
        tries.append(clock[0])
        clock[0] += 5  # each try takes 5 s and the witness does not take it
        return {"state": "ticked", "checkpoint": 1, "delivered": []}
    p.stamp = slow_refused
    with pytest.raises(pt.Refused):
        p.wait_checkpoint(12)
    assert tries == [0.0, 6.0] and clock[0] == 12.0  # a third try (at 12 s) would not end by the bound
    clock[0], tries[:] = 0.0, []

    def slower(*_):
        tries.append(clock[0])
        clock[0] += 6
        return {"state": "ticked", "checkpoint": 1, "delivered": []}
    p.stamp = slower
    with pytest.raises(pt.Refused):
        p.wait_checkpoint(12)
    assert tries == [0.0]  # after a 6 s try and the pause, 5 s are left: no second try


@pytest.mark.filterwarnings("ignore::pytest.PytestUnhandledThreadExceptionWarning")
def test_a_seed_whose_seller_worker_dies_says_so_and_writes_no_held_file(tmp_path, monkeypatch):
    """A seller is done only when its worker says so: a stream thread that fails to start (any way out but success)
    stops the seed, with no HELD_FROM file and no 'made' line (Codex on #301, 43a34ef)."""
    import threading

    import party as pt
    import seed
    from cast import HELD_FROM, SELLERS

    class Fake:
        def __init__(self, name):
            self.name = name

        def card_bundle(self, shared):
            raise pt.Refused("no card yet")

        def deals(self):
            return []

        def add_witness(self):
            pass

        def stamp(self):
            return {"state": "ticked", "checkpoint": 1, "delivered": [1], "pending": []}

        def close(self):
            pass

    monkeypatch.setattr(seed, "parties", lambda home: {n: Fake(n) for n in (*SELLERS, "maya", *(f"sample-buyer-{s}" for s in SELLERS))})
    monkeypatch.setattr(seed.adj.Adjudicator, "named", lambda self: {})
    monkeypatch.setattr(seed, "sample_deal", lambda *a: "deal")
    real_start, failed = threading.Thread.start, []

    def start(self):
        # Only a deal stream's start fails, the first one whichever seller's it is: the seed's own threads start.
        if getattr(self, "_target", None) is not None and self._target.__name__ == "stream" and not failed:
            failed.append(self)
            raise RuntimeError("can't start new thread")
        return real_start(self)
    monkeypatch.setattr(threading.Thread, "start", start)
    said = []
    with pytest.raises(SystemExit, match="did not finish"):
        seed.seed(tmp_path, say=said.append)
    assert failed and not (tmp_path / HELD_FROM).exists() and not any(s.startswith("Sample history made") for s in said)


def test_a_sellers_card_says_its_first_deals_are_sample_history():
    from cast import SAMPLE_DEALS
    for seller, label in (("alder", "Alder Print Co."), ("kestrel", "Kestrel Print")):
        for line in (screens.signed_line(label, seller), screens.signed_line(label, seller, True)):
            assert line.endswith(f"Its first {SAMPLE_DEALS[seller]} deals are sample history the operator made before "
                                 "this run.")
        # the seller's own chat line (#456): "your" first deals, and the deals made in this run
        assert "the only deal made in this run" in screens.own_sample_note(seller, 1, False)


@pytest.mark.parametrize("made,real,tail", [
    (0, False, "; no deal has been made in this run yet."),
    (1, False, "; after them came the only deal made in this run (simulated payment, no money moved)."),
    (2, False, "; after them came 2 deals made in this run (simulated payment, no money moved)."),
    # Codex's PR review: a real rail is no proof the deal was paid, so the note names the rail only
    (1, True, "; after them came the only deal made in this run (on the real Lightning rail)."),
])
def test_a_sellers_own_note_names_the_deals_made_in_this_run(made, real, tail):
    # Sherlock2 on #456: "the only deal made in this run (simulated payment, no money moved)", never "real deal"
    from cast import SAMPLE_DEALS
    n = SAMPLE_DEALS["kestrel"]
    assert screens.own_sample_note("kestrel", made, real) == (
        f"Your first {n} deals are sample history the operator made before this run{tail}")


def test_the_sellers_sample_histories_differ_and_neither_falls_below_the_packs_band_minimum():
    """#317 (Steven's ruling): the two cards give a choice, a deeper history against a lower price; Kestrel keeps at
    least the band-history row's k, so its 1,000 msat deal is not limited before deal 1."""
    import yaml

    from cast import SAMPLE_DEALS
    rows = yaml.safe_load((packs.source_path()).read_text())["rows"]
    k = next(r for r in rows if r["id"] == "band-history")["params"]["k"]
    assert SAMPLE_DEALS["alder"] > SAMPLE_DEALS["kestrel"] >= k


def test_the_published_rules_keep_the_challenge_window():
    import adjudicator as adj
    assert f"within {adj.CHALLENGE_DAYS} days" in " ".join(adj.RULES_TEXT.split())


def test_the_receipt_page_is_capsulectls_own(monkeypatch, tmp_path):
    import json
    # #242: the receipt page is `capsulectl deal report --html` (evidencebook#935), with the hosted witness's directory so
    # it says the witness time capsulectl verified; a deal's newest records wait for the checkpoint that covers them
    import receipt
    monkeypatch.setattr(receipt.pages, "home", lambda: tmp_path)
    from pathlib import Path

    class P:
        name = "maya"

        def __init__(self, refusals):
            self.refusals, self.calls, self.waits = list(refusals), [], 0

        def write(self, name, content):
            path = tmp_path / name
            path.write_text(json.dumps(content))
            return str(path)

        def ruling_args(self, deal_id):
            return []

        def run(self, *args):
            self.calls.append(args)
            if self.refusals:
                raise buyer.pt.Refused(self.refusals.pop(0))
            Path(args[args.index("--html") + 1]).write_text("<html>page</html>")
            return {}

        def wait_checkpoint(self, seconds, say=None):
            self.waits += 1
            return {}
    p = P([])
    page = receipt.receipt_page(p, "Maya", "deal-0123456789abcdef", rail="simulated", seller=False)
    assert page.read_text() == "<html>page</html>"
    assert p.waits == 1, "it stamps and waits for the witness before drawing"
    args = p.calls[0]
    assert args[:4] == ("report", "--deal", "deal-0123456789abcdef", "--html")
    directory = json.loads(Path(args[args.index("--witness-directory") + 1]).read_text())
    assert directory == buyer.pt.witness_directory()

    assert "--guest-run" not in args
    hosted = P([])
    receipt.receipt_page(hosted, "Maya", "deal-0123456789abcdef", rail="simulated", seller=False, guest=True)
    assert "--guest-run" in hosted.calls[0]
    # a capsulectl that refuses the flag gives no page, and is never asked again without it (#990)
    old = P(["unknown flag: --guest-run"])
    with pytest.raises(receipt.ReceiptError, match="guest-run"):
        receipt.receipt_page(old, "Maya", "deal-0123456789abcdef", rail="simulated", seller=False, guest=True)
    assert len(old.calls) == 1

    with pytest.raises(receipt.ReceiptError, match="disk full"):
        receipt.receipt_page(P(["disk full"]), "Maya", "deal-0123456789abcdef", rail="simulated", seller=False)

    class NoWitness(P):
        def wait_checkpoint(self, seconds, say=None):
            raise buyer.pt.Refused("no checkpoint the witness took in time")
    # the witness not taking the stamp in time still draws the page, which then has no witness line
    late = NoWitness([])
    assert receipt.receipt_page(late, "Maya", "deal-0123456789abcdef", rail="simulated", seller=False).exists()
    # and a refusal after that is the receipt's own error
    with pytest.raises(receipt.ReceiptError, match="records after its last checkpoint"):
        receipt.receipt_page(NoWitness(["your deal book of deal-0123456789abcdef has records after its last checkpoint"]),
                             "Maya", "deal-0123456789abcdef", rail="simulated", seller=False)


def test_the_history_page_is_written(monkeypatch, tmp_path):
    # PR #325 review: card_page writes its page through pages.write; a party's own card, verified with its witness
    import json
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setitem(pages.SAMPLE_DEALS, "alder", 0)
    (tmp_path / "sample-held-from").write_text("1795000000")  # before the card's one deal: it is of this run
    card = {"outcomes": {"of": 1, "held": 1, "did_not_hold": 0, "undecided": 0}}
    doc = {"records": [{"capsule_id": "c1"}], "disclosures": {"c1": {"agent_input": card}},
           "extensions": {"x-standard-history/v0": {"as_of": {"anchor_time": "2026-11-25T18:00:00Z"}, "deals": [
               {"deal": "deal-0123456789abcdef", "role": "provided", "agreed_at": "2026-11-25T17:00:00Z",
                "amount": {"value": "10.00", "currency": "USD"}, "rows": [], "happened": "stamped_by_both"}]}}}

    class P:
        name = "alder"
        dir = tmp_path / "alder"  # its folder: no deal made in this run (flow.deals_made)

        def wait_checkpoint(self, seconds=0, say=None):
            pass

        def deals(self):
            return []

        def card_bundle(self, shared):
            assert shared is False
            path = tmp_path / "card.json"
            path.write_text(json.dumps(doc))
            return path

        def verify(self, bundle, report_on_fail=False):
            import hashlib
            digest = hashlib.sha256(pages._canonical(doc).encode()).hexdigest()
            return {"verdict": "VALID", "witnesses": {"status": "withheld"}, "reader_witnesses": {"status": "pass"},
                    "bundle_digest": digest}
    page = pages.card_page(P(), "Alder Print Co.", rail="simulated", seller=True)
    assert page.parent == tmp_path / "pages" and page.name.startswith("alder-history-")
    assert "History · Alder Print Co." in page.read_text()


def test_the_demo_imports_no_python_receipt_module():
    # evidencebook-skills#270 item 1, capsule-viewer#383: the receipt page is capsulectl's, drawn with capsule-viewer's Go
    # receipt package; no demo file (the windows' scripts and the tests included) names the Python package, so neither a
    # plain nor a dynamic import of it is left
    from pathlib import Path
    here, me = Path(__file__).resolve().parents[1], Path(__file__).resolve()
    files = [f for f in here.rglob("*.py") if "vendor" not in f.relative_to(here).parts and f != me]
    assert here / "receipt.py" in files and here / "goose" / "open-windows.py" in files
    assert [f.name for f in files if "capsule_viewer" in f.read_text()] == []


def _words_stand_in(monkeypatch, tmp_path, say: str) -> Path:
    """A stand-in words command that records each call's arguments and prints ``say``; returns the record."""
    calls = tmp_path / "calls"
    words = tmp_path / "words"
    words.write_text(f"#!/bin/sh\necho \"$*\" >>'{calls}'\necho '{say}'\n")
    words.chmod(0o755)
    monkeypatch.setenv("ARD_VIEWER_WORDS", str(words))
    monkeypatch.setattr(feeds, "_VIEWER_SAID", {})
    return calls


def test_times_are_the_viewers_words_in_this_macs_zone_asked_once(monkeypatch, tmp_path):
    # run finding F7 (2026-11-25): a person reads local time; the records keep UTC. The form is the viewer's (#1783)
    calls = _words_stand_in(monkeypatch, tmp_path, "2026-11-25 12:16:32 CST")
    monkeypatch.setenv("TZ", "America/Chicago")
    assert screens.local_time("2026-11-25T18:16:32Z") == "2026-11-25 12:16:32 CST"
    assert screens.local_time("2026-11-25T18:16:32Z", date=True) == "2026-11-25 12:16:32 CST"
    assert calls.read_text().splitlines() == ["time --zone America/Chicago --ms 1795630592000"]
    assert screens.local_time("not a time") == "not a time"
    assert screens.local_time("2026-11-25T18:16:32") == "2026-11-25T18:16:32"  # no offset: in no zone
    assert len(calls.read_text().splitlines()) == 1


def test_a_bitcoin_amount_and_a_dollar_amount_are_the_viewers_words(monkeypatch, tmp_path):
    calls = _words_stand_in(monkeypatch, tmp_path, "1 sat")
    monkeypatch.setattr(screens.pt, "CURRENCY", "BTC")
    assert screens.msat(1000) == "1 sat" and screens.fee_note(1000, False) == " (fee 1 sat)"
    assert calls.read_text().splitlines() == ["amount --msat 1000"]
    monkeypatch.setattr(screens.pt, "CURRENCY", "USD")
    monkeypatch.setattr(feeds, "_VIEWER_SAID", {})
    screens.msat(20000)  # the stand-in prints its one line, whatever it is asked
    assert calls.read_text().splitlines()[-1] == "amount --value 20000 --code USD --scale 2"


def test_a_missing_words_command_shows_in_place_of_a_time_and_an_amount(monkeypatch, tmp_path):
    monkeypatch.setenv("ARD_VIEWER_WORDS", str(tmp_path / "missing"))
    monkeypatch.setattr(feeds, "_VIEWER_SAID", {})
    monkeypatch.setattr(screens.pt, "CURRENCY", "BTC")
    assert "so the time cannot be shown" in screens.local_time("2026-11-25T18:16:32Z")
    assert "so the amount of 1,000 msat cannot be shown" in screens.msat(1000)


def test_the_tool_timeout_covers_the_longest_call():
    # the stand-in on #305: ard_pay waits for the dialog, the seller's agree, the payment and the delivery; Goose must
    # not cut it off after the money has moved
    import importlib.util
    import desktop_server as ds
    import pay
    spec = importlib.util.spec_from_file_location("open_windows", __import__("pathlib").Path(__file__).parent.parent / "goose" / "open-windows.py")
    ow = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(ow)
    assert ow.TOOL_TIMEOUT_S > ds.DIALOG_GIVE_UP_S + 20 + 2 * flow.WAIT_S + pay.INVOICE_WAIT_S + pay.PAY_WAIT_S


def test_a_ruling_stamp_the_witness_took_late_is_sent_again(monkeypatch):
    """#307: a stamp the witness did not take within the foreground bound goes on in the background, and the ruling is
    sent to both parties again once it is taken; a stamp taken in time is sent once."""
    import party as pt

    monkeypatch.setenv("ARD_WITNESS", "public")
    tries = []

    class P:
        def wait_checkpoint(self, seconds):
            tries.append(seconds)
            if len(tries) == 1:
                raise pt.Refused("no checkpoint in 12 s")
            return {"state": "ticked"}
    sent = []
    monkeypatch.setattr(adj.Adjudicator, "party", property(lambda self: P()))
    monkeypatch.setattr(adj.Adjudicator, "_send_ruling", lambda self, case, stamped: sent.append((case["deal_id"], stamped)))
    case = {"deal_id": "deal-0123456789abcdef", "ruling": {}, "parties": {}}
    assert adj.Adjudicator("home").stamp(case, seconds=12, later=60) is False
    adj.LATER[-1].join(5)
    assert tries == [12, 60] and sent == [(case["deal_id"], False), (case["deal_id"], True)]  # marked once stamped
    tries[:] = [0]  # the next wait succeeds at once
    sent.clear()
    assert adj.Adjudicator("home").stamp(case) is True and sent == [(case["deal_id"], True)]


def test_ruling_resends_never_overlap(monkeypatch):
    """#308 review: a background resend and a ruling made in the window write the same wire files; _send_ruling runs
    them one at a time under the adjudicator party's lock."""
    import threading
    import time

    lock, inside, most = threading.RLock(), [0], [0]

    class P:
        _lock = lock
    monkeypatch.setattr(adj.Adjudicator, "party", property(lambda self: P()))

    def rule(self, case, row, value, against, decided_by="", answers=None, ordered=None):
        inside[0] += 1
        most[0] = max(most[0], inside[0])
        time.sleep(0.05)
        inside[0] -= 1
        return {"file": "ruling.json"}
    monkeypatch.setattr(adj.Adjudicator, "rule", rule)
    monkeypatch.setattr(adj.wire, "send", lambda *a: None)
    monkeypatch.setattr(adj.wire, "send_json", lambda *a: None)  # the sent mark: nothing written under the test's cwd
    case = {"deal_id": "deal-0123456789abcdef", "ruling": {"row": "r", "value": "v", "against": "a"},
            "parties": {"buyer": "maya", "seller": "kestrel"}}
    a = adj.Adjudicator("home")
    threads = [threading.Thread(target=a._send_ruling, args=(case, False)) for _ in range(4)]
    for t in threads:
        t.start()
    for t in threads:
        t.join(5)
    assert most[0] == 1


@pytest.mark.parametrize("wait", [True, False])
def test_a_closing_run_lets_both_sides_take_a_stamped_ruling(monkeypatch, wait):
    """#308 review: a ruling sent again with its stamp, while the run went on or as it closes, is taken by Maya and by
    each seller before the run stops; an interrupted run (wait=False) skips that and still stops everything."""
    import demo

    took, stopped = [], []

    class Agent:
        def stop(self, take_rulings=False):
            if take_rulings:
                took.append("seller")
            stopped.append("seller")
    s = demo.Script.__new__(demo.Script)
    s.home, s.maya, s.agents = "home", object(), {"kestrel": Agent(), "alder": Agent()}
    s.stage = type("St", (), {"close": lambda self: stopped.append("stage")})()
    monkeypatch.setattr(demo.adj, "LATER", [])  # the background stamp already finished
    monkeypatch.setattr(demo.buyer, "deals_from_notes", lambda m: [type("D", (), {"seller": "kestrel"})()])
    monkeypatch.setattr(demo.flow, "enter_rulings", lambda home, p, side, other, say: took.append(f"maya:{other}"))
    s.close(wait=wait)
    assert took == (["maya:kestrel", "seller", "seller"] if wait else [])
    assert stopped == ["seller", "seller", "stage"]


def test_a_stopping_seller_takes_its_rulings_only_after_its_loop_ends(monkeypatch):
    """#308 review: the closing run's last ruling step never runs alongside the agent's own loop."""
    import threading
    import time

    events = []
    agent = flow.SellerAgent.__new__(flow.SellerAgent)
    agent._stop, agent.log, agent._lock = threading.Event(), [], threading.Lock()
    agent.party = type("P", (), {"close": lambda self: events.append("close")})()

    def loop():
        while not agent._stop.is_set():
            time.sleep(0.01)
        time.sleep(0.05)
        events.append("loop ended")
    agent.threads = [threading.Thread(target=loop)]
    agent.threads[0].start()
    monkeypatch.setattr(flow.SellerAgent, "_rulings", lambda self: events.append("rulings"))
    agent.stop(take_rulings=True)
    assert events == ["loop ended", "rulings", "close"]

def test_the_go_line_names_the_amount_not_the_tier_id():
    # PM, 2026-11-25 (#293): a person cannot act on "T2"; the amount comes from the pack's ceiling for the tier
    line = screens.decision_line(assessment("GO", price=2000), None, 10_000)  # T2: under 10,000 msat (pack-source.yaml)
    assert line == "Good to buy: 2 sat is within this pack's limit for it (allows deals under 10 sat)"
    assert "T2" not in line


def test_the_operator_note_names_each_unchecked_input_and_no_demo():
    # PM's words, settled against #176 (Ethan, 2026-11-18: no "demo" a person sees or an agent can repeat)
    assert screens.OPERATOR_NOTE == (
        "Some inputs were set by the operator and not checked: which marketplace the seller is on, the list of sellers "
        "this pack accepts, who time-stamps the seller's card, and who controls the seller's key.")
    assert "demo" not in screens.OPERATOR_NOTE.lower() and not hasattr(screens, "CLAIMS_NOTE")  # the pack has no such row


def test_the_buyer_skill_carries_pms_lines_on_counts_recommendations_and_limits():
    from pathlib import Path

    text = (Path(__file__).resolve().parents[3] / "skills" / "buy-with-evidence" / "SKILL.md").read_text()
    flat = " ".join(text.split())
    for line in ("never guess a higher or lower number, and never call them failures",
                 "Recommend a seller only after you have assessed every seller that passed its checks",
                 "Nothing in the assessment checks quantity or delivery date: never offer to check them before the payment",
                 "Call the card time-stamped only when the screen says its receipt verifies; otherwise say its time-stamp is "
                 "not checked here.",
                 'Repeat a limit as the tool gives it, never shortened ("at or over", "under")',
                 "The person's budget stays with you: use it only in the assessment and at the pick; the deadline is "
                 "theirs to judge."):
        assert line in flat, line


def test_the_buyer_skill_asks_nothing_before_the_payment_s_own_question():
    """#584: one payment, one confirmation: the host's dialog (or the question the step hands the agent) is it, so the
    skill tells the agent to ask nothing of its own first, nor an order-again question after a no (Sherlock2's words)."""
    from pathlib import Path

    from pathlib import Path

    root = Path(__file__).resolve().parents[3] / "skills" / "buy-with-evidence"
    for name in ("SKILL.md", "AGENTS.md"):
        flat = " ".join((root / name).read_text().split())
        for line in ("Ask no question of your own before it, and never ask the person to say yes in chat first",
                     "Ask them nothing first: the host's payment question is the one confirmation",
                     "Say the pick line word for word, then show the question's words when the answer hands you one",
                     "If the person asks for the order again, call the payment step: its dialog is the one question",
                     "`ard_pick` seals the pick and asks the payment question itself, in the same call: call no `ard_pay` after it"):
            assert line in flat, (name, line)
        for gone in ("ask the person to confirm in one sentence", "Want me to order again", "one question per order, never a second",
                     "Pay only after their yes in their next message"):
            assert gone not in flat, (name, gone)


def test_a_stamp_wait_counts_only_a_checkpoint_it_cut(monkeypatch):
    """main's red ard-demo (16636e5): any checkpoint this wait cut that the witness took covers the records sealed before
    the wait; a checkpoint taken before the wait (an older number) never counts, and one left pending is no failure."""
    import party as pt

    monkeypatch.setenv("ARD_WITNESS", "public")
    w = pt.StampWait()
    assert not w.add({"state": "ticked", "checkpoint": 109, "delivered": [100], "pending": [{"checkpoint": 109}]})
    assert w.first == 109  # 100 was cut before this wait: it covers none of the new records
    assert not w.add({"error": "refused"})
    assert w.add({"state": "ticked", "checkpoint": 110, "delivered": [109], "pending": [{"checkpoint": 110}]})
    w2 = pt.StampWait()
    assert not w2.add({"state": "not_due", "delivered": [109]})  # cut nothing: nothing of this wait was taken
    assert w2.first is None
    monkeypatch.setenv("ARD_WITNESS", "off")
    assert pt.StampWait().add({"state": "ticked", "checkpoint": 3})


def _adj_request(tmp_path):
    import json
    f = tmp_path / "req.json"
    f.write_text(json.dumps({"subject": {"correlation": "deal-0123456789abcdef"}}))
    return f


def _keep_copy(tmp_path):
    import json
    f = tmp_path / "keep-copy.json"
    f.write_text(json.dumps({"extensions": {"x-deal-v1": {"book": {"offer": {"record": {}}}}}}))
    return f


def test_an_answer_waits_for_a_taken_stamp_then_goes_without_one(tmp_path, monkeypatch):
    """An answer waits for a stamp the witness took, so the records it carries are timed (main's ard-demo after #315:
    the silent-seller e2e read untimed records); past ANSWER_WAIT_S it goes without one, so a failing witness never
    leaves the adjudicator without an answer (#308's CI: 'no 2 answers' after 300 s)."""
    import party as pt

    sent = []

    class P:
        name = "maya"
        dir = tmp_path

        def wait_checkpoint(self, seconds):
            raise pt.Refused("no checkpoint in 12 s")

        def tmp(self, name):
            return str(tmp_path / name)

        def run(self, *args):
            assert args[0] == "respond"
            return {"outcome": "artifact"}

        def bundle(self, deal_id, share, wait=0):
            return _keep_copy(tmp_path)

        def write(self, name, content):
            return str(tmp_path / name)
    monkeypatch.setattr(adj.wire, "pending", lambda home, me, kind: [("deal-0123456789abcdef", _adj_request(tmp_path))])
    monkeypatch.setattr(adj, "named_key", lambda home: "k")
    monkeypatch.setattr(adj.wire, "send", lambda home, to, deal_id, kind, f: sent.append(kind))
    clock = [1000.0]
    monkeypatch.setattr(adj.time, "time", lambda: clock[0])
    # within ANSWER_WAIT_S of the request: no answer yet, so the records it would carry get their time first
    assert adj.answer_requests(tmp_path, P(), "maya", "buyer", lambda *_: None) == [] and sent == []
    clock[0] += adj.ANSWER_WAIT_S + 1  # past it: answered without a stamp, never left unanswered
    said = []
    assert adj.answer_requests(tmp_path, P(), "maya", "buyer", said.append) == ["deal-0123456789abcdef"]
    assert sent == ["offer-buyer", "answer-buyer"] and any("answered without one" in x for x in said)


def test_an_answer_goes_at_once_when_its_stamp_is_taken_and_once_only(tmp_path, monkeypatch):
    """The normal path, and recovery inside ANSWER_WAIT_S: a stamp the witness took lets the answer go that round,
    with no 'without one' line; a round that failed first, then one that succeeded, answers once."""
    import party as pt

    sent, ok = [], [False]

    class P:
        name = "maya"
        dir = tmp_path

        def wait_checkpoint(self, seconds):
            if not ok[0]:
                raise pt.Refused("no checkpoint in 12 s")
            return {"state": "ticked"}

        def tmp(self, name):
            return str(tmp_path / name)

        def run(self, *args):
            return {"outcome": "artifact"}

        def bundle(self, deal_id, share, wait=0):
            return _keep_copy(tmp_path)

        def write(self, name, content):
            return str(tmp_path / name)
    pending = [("deal-0123456789abcdef", _adj_request(tmp_path))]
    monkeypatch.setattr(adj.wire, "pending", lambda home, me, kind: pending)
    monkeypatch.setattr(adj, "named_key", lambda home: "k")
    monkeypatch.setattr(adj.wire, "send", lambda home, to, deal_id, kind, f: sent.append(kind))
    clock = [1000.0]
    monkeypatch.setattr(adj.time, "time", lambda: clock[0])
    said = []
    assert adj.answer_requests(tmp_path, P(), "maya", "buyer", said.append) == []  # the witness failed: not yet
    first = (tmp_path / "handled" / "deal-0123456789abcdef.adjrequest-seen").read_text()
    clock[0] += 10
    ok[0] = True
    assert adj.answer_requests(tmp_path, P(), "maya", "buyer", said.append) == ["deal-0123456789abcdef"]
    assert (tmp_path / "handled" / "deal-0123456789abcdef.adjrequest-seen").read_text() == first  # kept from round 1
    assert adj.answer_requests(tmp_path, P(), "maya", "buyer", said.append) == []  # answered once only
    assert sent == ["offer-buyer", "answer-buyer"] and not any("without one" in x for x in said)


@pytest.mark.parametrize("counts,refused", [({"alder": 15, "kestrel": 10}, False), ({"alder": 16, "kestrel": 10}, True),
                                            ({"alder": 15, "kestrel": 11}, True)])
def test_a_seeded_home_is_refused_only_past_each_sellers_own_count(tmp_path, monkeypatch, counts, refused):
    """#319 review: a home whose cards count each seller's own sample deals is left as it is; one deal more on either
    (a run's deal) is refused with the reset message."""
    import seed
    from cast import HELD_FROM

    class Fake:
        def __init__(self, name):
            self.name = name

        def card_bundle(self, shared):
            return self.name

        def close(self):
            pass
    monkeypatch.setattr(seed, "parties", lambda home: {n: Fake(n) for n in ("maya", "alder", "kestrel")})
    monkeypatch.setattr(seed.adj.Adjudicator, "named", lambda self: {})
    monkeypatch.setattr(seed.flow, "read_card", lambda name: (card(of=counts[name], held=counts[name]), {}, None))
    (tmp_path / HELD_FROM).write_text("0")
    said = []
    if refused:
        with pytest.raises(SystemExit, match="already counts deals of a run"):
            seed.seed(tmp_path, say=said.append)
    else:
        seed.seed(tmp_path, say=said.append)
        assert said == ["already seeded: the sample history is made and stamped"]



def _main_script(folder, body=b"/* capsule-viewer main */ var HistoryView={};"):
    import hashlib
    folder.mkdir(parents=True, exist_ok=True)
    (folder / "history-view.iife.js").write_bytes(body)
    (folder / "history-view.iife.js.sha256").write_text(hashlib.sha256(body).hexdigest() + "  history-view.iife.js\n")


def test_the_history_page_draws_with_capsule_viewer_main_in_main_mode_and_with_the_release_set_otherwise(monkeypatch, tmp_path):
    """evidencebook-skills#525: ARD_VIEWER_MAIN (or ~/ard-demo/viewer-main, which setup.sh --main builds) is the switch.
    Without it the script is the release set's (ARD_VIEWER_SET, or viewer-set under the demo's folder, #1150)."""
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)  # CI's main run sets it for the whole job
    monkeypatch.delenv("ARD_VIEWER_SET", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path))
    _main_script(tmp_path / "viewer-set")
    assert pages.viewer_script().startswith("/* capsule-viewer main */")  # no main build: the set's copy under the demo
    _main_script(tmp_path / "viewer-main", b"/* built */")  # found beside the set-up's other builds ...
    assert pages.viewer_script().startswith("/* built */")
    assert "built" in pages.history_page({}, "t")
    monkeypatch.delenv("ARD_DEMO_DIR")
    monkeypatch.setenv("ARD_VIEWER_MAIN", str(tmp_path / "viewer-main"))  # ... or named, as CI does
    assert pages.viewer_script().startswith("/* built */")


@pytest.mark.skipif(not os.environ.get("ARD_VIEWER_MAIN"), reason="only the CI main run builds the script (ARD_VIEWER_MAIN)")
def test_the_ci_main_run_draws_its_pages_with_the_script_it_built(monkeypatch):
    from pathlib import Path
    folder = Path(os.environ["ARD_VIEWER_MAIN"])
    # the set's script is out of reach, so a page drawn at all was drawn with the built one (the two may be the same bytes)
    monkeypatch.setenv("ARD_VIEWER_SET", "/nonexistent")
    assert pages.viewer_script().encode() == (folder / "history-view.iife.js").read_bytes()


@pytest.mark.parametrize("fault", ["no script", "no checksum", "wrong checksum"])
@pytest.mark.parametrize("var, again", [("ARD_VIEWER_MAIN", "setup.sh --main --update"), ("ARD_VIEWER_SET", "setup.sh again")])
def test_neither_mode_draws_with_a_script_it_cannot_check(monkeypatch, tmp_path, fault, var, again):
    folder = tmp_path / "script"
    _main_script(folder)
    {"no script": lambda: (folder / "history-view.iife.js").unlink(),
     "no checksum": lambda: (folder / "history-view.iife.js.sha256").unlink(),
     "wrong checksum": lambda: (folder / "history-view.iife.js").write_bytes(b"truncated")}[fault]()
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    monkeypatch.setenv(var, str(folder))
    with pytest.raises(pages.PageError, match=again):
        pages.viewer_script()


def test_a_go_names_the_seller_s_open_disputes_from_its_card():
    # Sherlock2 on #418 (2026-11-27): right after Maya disputed Kestrel, a bare GO read as if the dispute changed
    # nothing; the line under it says the card's open count and that the pack only records it
    assert screens.open_disputes_line("Kestrel Print", card(open_=1)) == (
        f"Kestrel Print's card says: {RECEIVED}1 (1 still open). This pack records open disputes but does not hold for "
        "them, since anyone can open one. A dispute decided against them would lower their limit, and a ruling "
        "against them that you hold would block buying from them for 180 days.")
    assert screens.open_disputes_line("Kestrel Print", card(open_=2, against=1)).startswith(
        f"Kestrel Print's card says: {RECEIVED}3 (1 ruled against them, 2 still open). ")
    # a tally the page refuses is not counted here either; and a card with no dispute open has no line
    bad = card(open_=1)
    bad["disputes"]["received"].pop("by_forum")
    assert screens.open_disputes_line("Kestrel Print", bad) == "" and screens.open_disputes_line("Kestrel Print", card(against=1)) == ""
    assert screens.decision_line(assessment("LIMIT", ["disputes-against"], cap=10), buyer.Evidence("kestrel", card=card(against=1))
                                 ).startswith("Small orders only: a dispute about this seller was decided against them. Its card says: ")
    nocount = card(against=1)
    nocount["disputes"]["received"].pop("by_forum")
    assert screens.decision_line(assessment("LIMIT", ["disputes-against"]), buyer.Evidence("kestrel", card=nocount)).startswith(
        "Small orders only: a dispute about this seller was decided against them; this pack limits any lost dispute.")
    assert screens.open_disputes_line("Alder Print Co.", card()) == ""


def test_the_pack_only_records_an_open_dispute():
    # the line above says "only records": the pack's own row, which the words rest on
    import yaml
    src = yaml.safe_load((packs.source_path()).read_text())
    rows = {r["id"]: r for r in src["rows"]}
    assert rows["open-disputes"]["on_fail"] == "record" and rows["disputes-against"]["on_fail"] == "LIMIT"
    assert rows["adverse-adjudication"]["on_fail"] == "NO" and rows["adverse-adjudication"]["params"]["window_days"] == 180


# -- a seller's server answers Goose's connect before its start-up wait (evidencebook-skills#469) ---------------------

def _seller_server(monkeypatch, tmp_path):
    import desktop_server as ds

    monkeypatch.setattr(ds, "ROLE", "alder")
    monkeypatch.setattr(ds, "_seller", None)
    monkeypatch.setattr(ds, "_seller_lock", None)
    monkeypatch.setattr(ds, "_home", lambda: tmp_path)
    monkeypatch.setattr(ds.packs, "engine", lambda: None)
    monkeypatch.setattr(ds, "_seeded", lambda: None)
    monkeypatch.setattr(ds.stage, "ensure_stage", lambda home: None)
    return ds


def test_a_sellers_server_runs_before_its_agent_is_built(monkeypatch, tmp_path):
    """The old order built the agent (which waits up to two minutes for the sample deals to count as held) first, so
    the server could not answer Goose's connect, which gives up at 30 s, and the session never recovered."""
    import threading

    ds = _seller_server(monkeypatch, tmp_path)
    built, release, running = threading.Event(), threading.Event(), threading.Event()

    def slow_agent(home, role):
        built.set()
        release.wait(10)
        return object()
    monkeypatch.setattr(ds.flow, "SellerAgent", slow_agent)
    monkeypatch.setattr(ds.server, "run", running.set)
    try:
        ds.main()
        assert running.is_set(), "main() returned without running the server"
        assert ds._seller is None  # the build is still waiting behind the server
        assert built.wait(5)
    finally:
        release.set()
        for t in threading.enumerate():  # finish the build before the patches are undone, or it would set globals later
            if t.name == "seller-start":
                t.join(10)


def test_calls_during_the_start_up_wait_share_one_build_and_a_failed_build_can_be_tried_again(monkeypatch, tmp_path):
    import threading

    ds = _seller_server(monkeypatch, tmp_path)
    release, made, got = threading.Event(), [], []

    def agent(home, role):
        made.append(1)
        release.wait(10)
        return object()
    monkeypatch.setattr(ds.flow, "SellerAgent", agent)
    ts = [threading.Thread(target=lambda: got.append(ds.seller())) for _ in range(3)]
    for t in ts:
        t.start()
    release.set()
    for t in ts:
        t.join(10)
    assert len(made) == 1 and len(got) == 3 and got[0] is got[1] is got[2]

    ds._seller_lock.close()  # the first build's hold on the store, as a window's end releases it
    monkeypatch.setattr(ds, "_seller", None)
    monkeypatch.setattr(ds, "_seller_lock", None)
    boom = {"on": True}

    def flaky(home, role):
        if boom["on"]:
            raise RuntimeError("no sample history yet")
        return object()
    monkeypatch.setattr(ds.flow, "SellerAgent", flaky)
    with pytest.raises(RuntimeError, match="no sample history"):  # its own reason, not "another Goose chat"
        ds.seller()
    boom["on"] = False
    assert ds.seller() is not None  # the store lock was given back, so this one can take it


def test_the_held_wait_prints_nothing_to_the_servers_stdout(monkeypatch, tmp_path, capsys):
    import time
    from types import SimpleNamespace

    from cast import HELD_FROM

    monkeypatch.setattr(time, "sleep", lambda s: None)
    (tmp_path / HELD_FROM).write_text(str(int(time.time()) + 30))
    agent = flow.SellerAgent.__new__(flow.SellerAgent)
    agent.home, agent.label, agent.log = tmp_path, "Alder Print", []
    agent._lock = __import__("threading").Lock()
    agent.wait_sample_held()
    assert capsys.readouterr().out == ""  # a Goose window's server speaks MCP on stdout
    assert any("waiting" in line for line in agent.log)


def test_a_failing_start_up_build_still_leaves_the_server_running(monkeypatch, tmp_path):
    import threading

    ds = _seller_server(monkeypatch, tmp_path)
    running = threading.Event()

    def refuses(home, role):
        raise RuntimeError("no sample history yet")
    monkeypatch.setattr(ds.flow, "SellerAgent", refuses)
    monkeypatch.setattr(ds.server, "run", running.set)
    ds.main()
    assert running.is_set()
    for t in threading.enumerate():
        if t.name == "seller-start":
            t.join(10)
    assert "seller start-up failed" in (tmp_path / "alder" / "agent.log").read_text()
    assert ds._seller_lock is None  # given back, so the first tool call can try again and say why


def test_the_sample_made_line_names_no_windows_and_says_a_seller_waits(monkeypatch):
    """#518: "the first stamp after the windows end" read as the Goose windows, and the time, ahead of the clock, came
    with no hint that anything waits for it."""
    import seed
    import time
    try:
        with monkeypatch.context() as m:
            m.setenv("TZ", "America/Chicago")
            time.tzset()
            line = seed.sample_made_line(28.4, 1795000000)
    finally:
        time.tzset()  # after the context put TZ back, so later tests see the restored zone
    # Sherlock2's words (buzz thread 900f3ea2…, #518): "window" means only the Goose window, the minute is stated
    assert line == ("Sample history made in 28 s. Each seller's card counts it from 2026-11-18 05:06:40 CST; a seller window "
                    "opened before then waits until 2026-11-18 05:06:40 CST to publish its card.")
    assert "windows end" not in line and "stamp" not in line


def test_the_pinned_limits_file_and_the_sealed_intent_carry_the_two_different_figures(tmp_path, monkeypatch):
    """Codex's round 1 on #562: not fabricated findings: what pin writes for the engine and what the intent seals."""
    import json
    import types

    import limits
    import party as pt
    launcher = tmp_path / "capsulectl-actionstate"
    launcher.write_text("#!/bin/sh\n")
    monkeypatch.setenv("CAPSULECTL_ACTIONSTATE", str(launcher))
    ran, wrote = [], {}

    def write(name, obj):
        wrote[name] = obj
        return str(tmp_path / name)
    maya = types.SimpleNamespace(dir=tmp_path, write=write, run=lambda *a, **k: ran.append(a) or {}, log=lambda line: None)
    limits.pin(maya, limits.Limits(per_order=2000, weekly=5000))
    caps = json.loads((tmp_path / "spending-limit.json").read_text())["packs"][0]["parameters"]["caps"]
    assert caps == {"caps_minor": {"money.purchase": 5000}, "per_action_minor": {"money.purchase": 2000}}
    assert ran == [("profile", "update", "--rules-checker", str(tmp_path / "rules-checker.json"))]
    command = wrote["rules-checker.json"]["command"]
    # the public launcher, its pack explicit (it defaults a buyer to a newer one) and its definition digest pinned; both set: no flag
    import pathlib
    assert pathlib.Path(command[0]).name == "capsulectl-actionstate" and pathlib.Path(command[0]).parent == tmp_path / ".local/lib/capsulectl/plugins"
    assert command[1:] == ["guard", "check", "--pack", "asg/everyday/0.3.8", "--limits", str(tmp_path / "spending-limit.json")]
    assert wrote["rules-checker.json"]["definition_digest"] == limits.DEFINITION_DIGEST
    # one sealed per-order limit leads to the 7-day period being left unchecked; one sealed 7-day limit, the per-order one
    limits.pin(maya, limits.Limits(per_order=2000))
    assert wrote["rules-checker.json"]["command"][-2:] == ["--unchecked-caps", "window"]
    assert json.loads((tmp_path / "spending-limit.json").read_text())["packs"][0]["parameters"]["caps"] == {
        "per_action_minor": {"money.purchase": 2000}}
    limits.pin(maya, limits.Limits(weekly=5000))
    assert wrote["rules-checker.json"]["command"][-2:] == ["--unchecked-caps", "per_action"]
    # the intent: the per-order figure is the deal's most; the weekly figure never goes into it
    said = {}
    p = object.__new__(pt.Party)
    p.run = lambda *a, **k: {"intent": "i"}
    p.write = lambda name, obj: said.update({name: obj}) or name
    p.intent("deal-1", "words", "purchase", ["pay"], limits.Limits(per_order=2000, weekly=5000).per_order, "Seller")
    assert said["intent.json"]["max_total_minor"] == 2000 and "5000" not in json.dumps(said)


@pytest.mark.parametrize("refusal, verbs, logged_verb", [
    (None, ["profile"], "profile update"),  # the published release: ``profile update`` takes the pin
    ("--rules-checker needs protocol check-plugin/v0: a rules checker without a protocol is pinned by the deal plugin",
     ["profile", "pin"], "pin"),  # a build from main: the deal plugin's own ``pin``
    ("this profile is locked", ["profile"], None),  # any other refusal stops the order, and logs no pin
])
def test_the_limits_checker_is_pinned_by_the_verb_the_build_takes_1221(tmp_path, monkeypatch, refusal, verbs, logged_verb):
    import types

    import limits
    import party as pt
    launcher = tmp_path / "capsulectl-actionstate"
    launcher.write_text("#!/bin/sh\n")
    monkeypatch.setenv("CAPSULECTL_ACTIONSTATE", str(launcher))
    ran = []

    def run(*args):
        ran.append(args)
        if args[0] == "profile" and refusal:
            raise pt.Refused(refusal)
    logged = []
    maya = types.SimpleNamespace(dir=tmp_path, write=lambda name, obj: str(tmp_path / name), run=run, log=logged.append)
    if refusal and len(verbs) == 1:
        with pytest.raises(pt.Refused, match=refusal):
            limits.pin(maya, limits.Limits(per_order=2000))
    else:
        limits.pin(maya, limits.Limits(per_order=2000))
    assert [a[0] for a in ran] == verbs
    assert all(a[-2:] == ("--rules-checker", str(tmp_path / "rules-checker.json")) for a in ran)
    # agent.log names the verb that pinned the checker (action-state-group/evidencebook#1843); nothing is logged when the pin was refused
    assert logged == ([f"rules checker pinned with `{logged_verb}`"] if logged_verb else [])


def test_the_launcher_is_named_by_its_variable_and_a_limit_without_it_is_refused(monkeypatch, tmp_path):
    """evidencebook#1816: the limits run through the public launcher, which CAPSULECTL_ACTIONSTATE names (setup.sh installs it)."""
    import limits
    monkeypatch.delenv("CAPSULECTL_ACTIONSTATE", raising=False)
    with pytest.raises(limits.LimitError, match="set CAPSULECTL_ACTIONSTATE to the capsulectl-actionstate launcher"):
        limits.launcher()
    exe = tmp_path / "capsulectl-actionstate"
    exe.write_text("#!/bin/sh\n")
    monkeypatch.setenv("CAPSULECTL_ACTIONSTATE", str(exe))
    assert limits.launcher() == str(exe.resolve())


def test_a_received_tally_the_page_refuses_is_not_counted_in_the_chat_829():
    """The page refuses a card whose received disputes are not a tally (readReceivedDisputes), so the chat states no count
    of one either: buckets that do not add up to ``of``, no forum split, a bucket the page does not know, a total that is
    not a whole count (``True`` equals 1 in Python), and members of another shape."""
    good = card(of=3, held=3, against=2, open_=1)
    assert wording.received_disputes(good, "Kestrel Print") == f"{RECEIVED}3 (2 ruled against Kestrel Print, 1 still open)."
    one = dict(of=1, held=1, against=1)
    for kw, broken in ((dict(of=3, held=3, against=2, open_=1), lambda c: c["disputes"]["received"].pop("by_forum")),
                       (dict(of=3, held=3, against=2, open_=1), lambda c: c["disputes"]["received"]["by_outcome"].update({"against": 1})),
                       (dict(of=3, held=3, against=2, open_=1), lambda c: c["disputes"]["received"]["by_outcome"].update({"mystery": 0})),
                       (dict(of=3, held=3, against=2, open_=1), lambda c: c["disputes"]["received"].update({"of": 4})),
                       (one, lambda c: c["disputes"]["received"]["by_outcome"].update({"of": True})),
                       (one, lambda c: c["disputes"]["received"]["by_forum"].update({"of": True})),
                       (one, lambda c: c["disputes"].update({"received": [1]})),
                       (one, lambda c: c.update({"disputes": 5}))):
        bad = card(**kw)
        broken(bad)
        assert wording.received_disputes(bad, None) == "" and "Disputes" not in screens.card_line(bad), bad
    assert wording.received_disputes(card(), None) == "" and wording.received_disputes({}, None) == ""
    zero = card(of=0, held=0)
    zero["disputes"]["received"] = [1]  # no deals counted and a received member of another shape: no crash, no count
    assert screens.card_line(zero) == "No deals in the window, and no disputes."


def test_the_limit_line_names_the_seller_as_the_card_line_does_where_she_dealt_with_it_and_the_no_line_has_no_counts():
    ruled = {"deal_id": "deal-0123456789abcdef", "adverse": True, "at": "2026-11-29T09:00:00Z"}
    ev = buyer.Evidence("kestrel", card=card(against=1), dealt=True)
    assert "(1 ruled against Kestrel Print)" in screens.decision_line(assessment("LIMIT", ["disputes-against"], cap=10), ev)
    assert "ruled against Kestrel Print" not in screens.decision_line(
        assessment("NO", ["adverse-adjudication", "disputes-against"], [ruled]), ev)  # #1095: the counts are on the card page


def test_the_go_caution_words_the_card_as_its_history_line_does():
    """#936: the same holder's name, and the same counts on a card that may hold sample deals."""
    named = screens.open_disputes_line("Kestrel Print", card(open_=1), "Kestrel Print")
    assert wording.received_disputes(card(open_=1), "Kestrel Print") in named
    assert wording.received_disputes(card(open_=1), "Kestrel Print") in screens.card_line(card(open_=1), holder="Kestrel Print")
    assert wording.received_disputes(card(open_=1), None) in screens.card_line(card(open_=1), samples=(10, None))


def test_the_skills_say_a_limit_as_the_tool_gives_it_and_the_registry_and_card_as_sherlock_worded():
    # Sherlock's wording for evidencebook#1743 (Buzz 071eea77); AGENTS.md is the same text as SKILL.md
    from pathlib import Path

    root = Path(__file__).resolve().parents[3] / "skills"
    for name in ("SKILL.md", "AGENTS.md"):
        buy = (root / "buy-with-evidence" / name).read_text()
        sell = (root / "sell-with-evidence" / name).read_text()
        assert ("Tell the person this seller's limit exactly as the tool gives it (for example \"deals under 10 sat\"), "
                "and offer a smaller order within it or another seller.") in buy
        assert "the most it admits" not in buy
        assert ("The registry is a local stand-in, run by the operator, and the sellers' domains are local stand-ins; "
                "the recipe gives its search URL.") in buy
        assert "Call the card time-stamped only when a tool's line says it is. The time-stamp comes from Action State's witness" in sell


def test_a_seed_that_stopped_says_the_witness_in_one_line_and_gives_the_runbooks_commands():
    """F4 of the 2026-12-17 hand run: no raw cut-off JSON, and the RUNBOOK's step 3 and 4 commands as written there."""
    import seed
    raw = {"error": "witness answered 503: busy\n" + "x" * 500, "extra": {"deep": [1, 2, 3]}}
    assert seed._why(raw) == "witness answered 503: busy" and seed._why({}) == "it took no stamp"
    assert len(seed._why({"error": "y" * 900})) == 160
    runbook = (__import__("pathlib").Path(__file__).resolve().parents[1] / "RUNBOOK.md").read_text()
    assert seed.RESET_COMMAND in runbook and seed.SEED_COMMAND in runbook


def test_a_failing_words_command_shows_its_failure_and_the_line_is_never_left_out(monkeypatch, tmp_path):
    bad = tmp_path / "words"
    bad.write_text("#!/bin/sh\necho 'no such key' >&2\nexit 3\n")
    bad.chmod(0o755)
    monkeypatch.setenv("ARD_VIEWER_WORDS", str(bad))
    line = screens.independence_line()
    assert "failed (no such key)" in line and "independence line cannot be shown" in line
    monkeypatch.setenv("ARD_VIEWER_WORDS", str(tmp_path / "missing"))
    assert "could not run" in screens.independence_line()


def test_the_words_command_is_looked_for_in_the_demo_folder_the_set_up_installs_into(monkeypatch, tmp_path):
    monkeypatch.delenv("ARD_VIEWER_WORDS")
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "demo"))
    assert screens.viewer_words() == tmp_path / "demo" / "viewer-words" / "node_modules" / ".bin" / "capsule-viewer-words"


def test_a_words_command_that_prints_bytes_that_are_not_utf8_still_shows_its_failure(monkeypatch, tmp_path):
    bad = tmp_path / "words"
    bad.write_text("#!/bin/sh\nprintf 'bad \\377 bytes' >&2\nexit 3\n")
    bad.chmod(0o755)
    monkeypatch.setenv("ARD_VIEWER_WORDS", str(bad))
    assert "failed (bad" in screens.independence_line()


def test_the_owners_history_row_opens_a_receipt_page_that_is_written_and_no_other(monkeypatch, tmp_path):
    """#2115: the viewer draws "Open this deal's receipt" only for a row naming its receipt page; a deal without a written
    page, and every row of a card made to send, names none."""
    from test_history_page import card_doc, deal, verified
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    (tmp_path / "pages").mkdir()
    for stamp in ("20261222T000000000000Z", "20261222T000000000001Z"):
        (tmp_path / "pages" / f"maya-receipt-deal-aaaa-{stamp}.html").write_text("x")
    cards = [deal(1), deal(2)]
    joined = {cards[0]["deal"]: {"deal_id": "deal-aaaa"}, cards[1]["deal"]: {"deal_id": "deal-bbbb"}}
    receipts = pages._receipt_files("maya", joined)
    assert receipts == {cards[0]["deal"]: "maya-receipt-deal-aaaa-20261222T000000000001Z.html"}

    doc = card_doc(cards)
    got = pages.owner_card_input(doc, verified(doc), name="Maya", built_at="2026-11-29T11:00:00Z", witnessed=None,
                                 receipts=receipts)
    assert got["deals"][cards[0]["deal"]]["receipt"] == "maya-receipt-deal-aaaa-20261222T000000000001Z.html"
    assert "receipt" not in got["deals"][cards[1]["deal"]]
    assert "receipt" not in json.dumps(pages.owner_card_input(doc, verified(doc), name="Maya",
                                                             built_at="2026-11-29T11:00:00Z", witnessed=None)["deals"])


def test_a_ruling_date_keeps_the_words_commands_failure_whole(monkeypatch, tmp_path):
    monkeypatch.setenv("ARD_VIEWER_WORDS", str(tmp_path / "missing"))
    line = screens.decision_line(assessment("NO", price=2000, rulings=[{"deal_id": "deal-1234567890abcdef",
                                                                        "at": "2026-11-25T18:16:32Z", "adverse": True}]), buyer.Evidence("kestrel"), 10_000)
    assert "so the time cannot be shown" in line and "ruled The viewer's words command could not run" in line, line


@pytest.mark.parametrize("minors, want", [
    ((3000, 4000), ["3 sat", "4 sat"]),
    ((3000, 3500), ["3,000 msat", "3,500 msat"]),
    ((10000, 0), ["10 sat", "0 sat"]),
])
def test_compared_amounts_are_in_one_unit(monkeypatch, minors, want):
    """A line that compares amounts says them all in one unit, whole sats only when every one is a whole sat (#1783)."""
    monkeypatch.setattr(screens.pt, "CURRENCY", "BTC")
    assert screens.amounts(*minors) == want


def test_a_short_answer_of_the_words_command_is_not_kept(monkeypatch):
    """One line for two amounts is a failure shown in each place, and the next ask runs the command again (#1783)."""
    answers = ["2 sat", "2,000 msat\n1,500 msat"]
    monkeypatch.setattr(feeds, "_VIEWER_SAID", {})
    monkeypatch.setattr(feeds.subprocess, "run", lambda *a, **k: feeds.subprocess.CompletedProcess(a, 0, answers.pop(0), ""))
    monkeypatch.delenv("ARD_RAIL", raising=False)
    assert all("printed 1 lines" in said for said in feeds.amounts(2000, 1500))
    assert feeds.amounts(2000, 1500) == ["2,000 msat", "1,500 msat"]


def test_the_held_order_questions_first_price_takes_the_figures_unit():
    """A 2,000 msat order over a 1,500 msat limit reads in msat throughout, the first line too (#1783)."""
    _, text = screens.hold_question("badges", 2000, {"per_order": (1500, 2000)}, [], True, "Alder")
    assert "for 2,000 msat" in text and "This order: 2,000 msat" in text and "1,500 msat" in text and " sat" not in text
    _, text = screens.hold_question("badges", 2000, {"weekly": (1500, 2000)}, [], True, "Alder")
    assert "for 2,000 msat" in text and "With this order: 2,000 msat" in text and " sat" not in text


@pytest.mark.parametrize("have,main,says", [("0.44.0", False, True), ("0.45.0", False, False), ("0.44.0", True, False),
                                             ("0.45.0-rc.1", False, True)],
                         ids=["older release", "new enough", "a build from a checkout", "a pre-release"])
def test_an_older_viewer_is_named_when_its_words_command_fails(monkeypatch, tmp_path, have, main, says):
    """evidencebook#1783: the demo calls words 0.45.0 added, so an older install is told to run setup.sh again."""
    import receipt
    package = tmp_path / "node_modules/@action-state-group/capsule-viewer"
    command = tmp_path / "node_modules/.bin/capsule-viewer-words"
    package.mkdir(parents=True)
    command.parent.mkdir(parents=True)
    (package / "package.json").write_text(json.dumps({"version": have}))
    command.write_text("#!/bin/sh\necho 'unknown command' >&2\nexit 2\n")
    command.chmod(0o755)
    if main:
        (tmp_path / "built-from").write_text("abc1234\n")
    monkeypatch.setenv("ARD_VIEWER_WORDS", str(command))
    said = feeds.viewer_says("the amount", "amount", "--value", str(tmp_path), keep=False)
    hint = f"needs capsule-viewer 0.45.0 or later and {have} is installed"
    assert (hint in said) is says, said
    assert "cannot be shown" in said
    # the receipt, which keeps refusals in the log, still tells the person this one
    assert (hint in receipt.unreadable(receipt.ReceiptError(said), "your")) is says
    # a refusal the viewer had no part in keeps its own words, whatever is installed
    assert "newer than its last stamp" in receipt.unreadable(receipt.pt.Refused(receipt.NEEDS_CHECKPOINT), "your")


def test_an_activity_lines_time_is_the_viewers_form():
    import flow
    import screens
    assert flow._clock(1795000000) == screens.local_time("2026-11-18T11:06:40+00:00")
