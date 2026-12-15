# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#783: a held order's reasons are capsulectl's words for each finding (``deal check``'s ``words``,
evidencebook#1241) and which findings hold it is capsule-engine's to say (each finding's ``disposition``,
capsule-engine#347); the demo keeps no wording or rule list of its own (Sherlock2's ruling (A) on #783). A check whose
output lacks either is refused before the question and before any payment, never shown as an ordinary payment."""
from __future__ import annotations

import threading
import types

import pytest

import buyer
import desktop_server as ds
import limits
import screens

NEW_MERCHANT = {"id": "r06-new-merchant", "check": "counterparty_seen_before/4.0.0", "verdict": "fail", "disposition": "ask",
                "reason": "no earlier payment to this merchant from this profile",
                "words": "no earlier payment to this merchant from this profile"}
WEEK_OVER = {"id": "r05-spending-limits#7d", "check": "caps/5.1.0", "verdict": "fail", "disposition": "ask", "limit": 2000,
             "value": 3000, "words": "over your 2,000 msat 7-day limit: 3,000 msat in 7 days with this order"}
ORDER_PASS = {"id": "r05-spending-limits#per_purchase", "check": "caps/5.1.0", "verdict": "pass", "limit": 2000, "value": 1000,
              "words": "r05-spending-limits#per_purchase"}
WEEK_PASS = {**ORDER_PASS, "id": "r05-spending-limits#7d", "words": "r05-spending-limits#7d"}
#: a rule capsule-engine could not evaluate and that did not move the decision: no disposition, still a reason
UNCHECKED = {"id": "r09-refund-window", "check": "refund_window/1.0.0", "verdict": "not_evaluable",
             "reason": "the deal states no refund window", "words": "the deal states no refund window (could not be checked)"}
#: a counterparty History finding that would refuse, which capsulectl turns into a question (alone_deny)
HISTORY_DENY = {"id": "r22-unusual-counterparty-behaviour", "check": "counterparty_history/1.0.0", "verdict": "fail",
                "disposition": "deny", "reason": "the seller's History shows disputes it lost",
                "words": "the seller's History shows disputes it lost"}
BOTH = limits.Limits(2000, 2000)


def check(*findings, verdict="escalate", alone=False):
    # both caps findings are always printed (each held to her figure, limits.read): a failing one replaces the pass
    caps = [c for c in (ORDER_PASS, WEEK_PASS) if c["id"] not in {f.get("id") for f in findings}]
    rules = {"status": "evaluated", "verdict": verdict, "findings": [*caps, *findings]}
    if alone:
        rules["received_history"] = {"history_sha256": ["h" * 64], "input_sha256": "i" * 64, "alone_deny": True}
    return {"check_id": "c", "verdict": "pause", "proceed": False, "card": "PAUSED FOR YOU\nCARD", "rules": rules}


def without(finding, key):
    return {k: v for k, v in finding.items() if k != key}


# -- reading the check ---------------------------------------------------------------------------------------------------

def test_the_reasons_are_capsulectls_words_in_the_checks_order():
    held = limits.read(check(WEEK_OVER, NEW_MERCHANT, UNCHECKED), BOTH)
    assert held.reasons == [WEEK_OVER["words"], NEW_MERCHANT["words"], UNCHECKED["words"]]
    assert held.limits == {"weekly": (2000, 3000)} and not held.over_limit  # other rules hold it too: the reasons layout


def test_a_limit_alone_keeps_the_figures_layout_from_the_sealed_finding():
    held = limits.read(check(WEEK_OVER), BOTH)
    assert held.over_limit and held.limits == {"weekly": (2000, 3000)}
    title, text = screens.hold_question("badges", 1000, held.limits, held.reasons, held.over_limit, "Alder")
    assert title == "This order goes over your 7-day limit"
    assert text.split("\n")[1:4] == ["Spent in the last 7 days: 2,000 msat", "With this order: 3,000 msat",
                                     "Your 7-day limit: 2,000 msat"]


def test_a_finding_that_could_not_be_checked_stays_a_reason_shown_as_not_checked():
    # Sherlock2 on #783: never dropped and never read as passed, in capsulectl's words
    held = limits.read(check(UNCHECKED), BOTH)
    assert held.reasons == ["the deal states no refund window (could not be checked)"] and not held.over_limit
    # beside a limit it keeps the hold out of the figures layout, so it is listed
    held = limits.read(check(WEEK_OVER, UNCHECKED), BOTH)
    assert not held.over_limit and UNCHECKED["words"] in held.reasons
    # a rule the ruleset declares and the checker does not measure is not a reason
    declared = {"id": "r27-declared", "verdict": "not_evaluable", "reason": limits.DECLARED, "words": "r27-declared"}
    assert limits.read(check(NEW_MERCHANT, declared), BOTH).reasons == [NEW_MERCHANT["words"]]


def test_a_history_only_deny_is_a_pause_with_capsulectls_words():
    # capsulectl turns a deny the counterparty's History alone caused into a question (effectiveRulesVerdict) and prints
    # the original findings, which carry deny and no ask: still a hold, never refused, never an ordinary payment
    held = limits.read(check(HISTORY_DENY, verdict="deny", alone=True), BOTH)
    assert held.reasons == [HISTORY_DENY["words"]] and not held.over_limit and held.limits == {}
    # the same deny without alone_deny is not a pause the demo shows: refused, nothing paid, never the payment question
    for bad in (check(HISTORY_DENY, verdict="escalate"), check(HISTORY_DENY, verdict="deny"), check(verdict="deny")):
        with pytest.raises(limits.LimitError, match="refuse(s)? this order, yet the check asked for your OK"):
            limits.read(bad, BOTH)


def test_two_findings_that_could_not_be_checked_each_keep_a_line_even_with_the_same_words():
    # an incomplete history leaves the 7-day total and the first-payment check unmade: two checks, one engine sentence
    total = {"id": "r05-spending-limits#7d", "check": "caps/5.1.0", "verdict": "not_evaluable", "limit": 2000,
             "reason": "the history of earlier purchases supplied is incomplete",
             "words": "the history of earlier purchases supplied is incomplete (could not be checked)"}
    seen = {**UNCHECKED, "id": "r06-new-merchant", "check": "counterparty_seen_before/4.0.0", "reason": total["reason"],
            "words": total["words"]}
    held = limits.read(check(NEW_MERCHANT, total, seen), BOTH)
    assert held.reasons == [NEW_MERCHANT["words"], total["words"], total["words"]] and not held.over_limit


@pytest.mark.parametrize("name, bad", [
    ("a held finding without words", check(without(NEW_MERCHANT, "words"))),
    ("a could-not-be-checked finding without words", check(without(UNCHECKED, "words"))),
    ("a failing finding without a disposition", check(without(NEW_MERCHANT, "disposition"))),
    ("a failing finding with another disposition", check({**NEW_MERCHANT, "disposition": "maybe"})),
    ("an unknown disposition on an unchecked finding", check({**UNCHECKED, "disposition": "later"})),
    ("a deny on a pause that is not History alone", check({**NEW_MERCHANT, "disposition": "deny"})),
    ("an unchecked finding that denies on a pause that is not History alone",
     check(NEW_MERCHANT, {**UNCHECKED, "disposition": "deny"})),
    ("the mixed pause: one ask, a failing limit with words and no disposition",
     check(NEW_MERCHANT, without(WEEK_OVER, "disposition"))),
    ("a pause that names no rule", check()),
    ("a deny under a rules allow", {**check({"id": "r10-single-commitment", "check": "single_commitment/1.0.0",
                                             "verdict": "not_applicable", "disposition": "deny", "words": "x"}),
                                    "rules": {**check()["rules"], "verdict": "allow", "findings": [
                                        ORDER_PASS, WEEK_PASS, {"id": "r10-single-commitment", "verdict": "not_applicable",
                                                                "disposition": "deny", "words": "x"}]}}),
    ("a check that failed closed (not_applicable, deny) beside an ask",
     check(NEW_MERCHANT, {"id": "r10-single-commitment", "check": "single_commitment/1.0.0", "verdict": "not_applicable",
                          "disposition": "deny", "words": "r10-single-commitment"})),
])
def test_malformed_output_is_refused_and_says_nothing_was_paid(name, bad):
    with pytest.raises(limits.LimitError) as got:
        limits.read(bad, BOTH)
    assert str(got.value).startswith(limits.UNUSABLE) and "nothing was paid;" not in str(got.value), name


# -- the payment: malformed output stops before the question and before any payment ---------------------------------------

def _pay(monkeypatch, result):
    calls, sealed = [], []
    monkeypatch.setattr(buyer.limits, "pin", lambda maya, limit: calls.append("pin"))
    monkeypatch.setattr(buyer, "draft_deal", lambda *a, **k: calls.append("draft") or buyer.Deal("deal-01", "alder", "k", 1000, "o"))
    monkeypatch.setattr(buyer, "send_deal", lambda *a, **k: calls.append("send"))
    monkeypatch.setattr(buyer, "cancel_draft", lambda *a, **k: calls.append("cancel"))
    monkeypatch.setattr(buyer, "check_payment", lambda *a: calls.append("check") or result)
    monkeypatch.setattr(buyer, "pay", lambda *a, **k: calls.append("pay"))
    monkeypatch.setattr(buyer, "hosted_problem", lambda *a: None)

    class Rail:
        SEALED = "simulated"
        checked_invoice = staticmethod(lambda msat: calls.append("invoice") or types.SimpleNamespace(payment_hash="h"))
        pay_invoice = staticmethod(lambda inv: calls.append("paid") or types.SimpleNamespace(
            reference="r", status="succeeded", invoice_msat=1000, fee_msat=0))

    class Maya:
        name = "maya"

        def notes(self, record_type=""):  # her confirmed limits, both at 2,000 msat
            if record_type != limits.LIMIT_SET:
                return []
            return [{"statement": {"period": p, "limit_msat": 2000, "said": "x\nAnswer: Set limit"}} for p in limits.PERIODS]

        def approve(self, deal_id, check, choice, said, shown=None):
            sealed.append((choice, said))

        def sending(self, deal_id, check_id, rail=""):
            calls.append("sending")
    chosen = types.SimpleNamespace(price_msat=1000)
    _pay.maya, _pay.rail = Maya(), Rail
    return calls, sealed, lambda ask: buyer.open_and_pay(None, Maya(), "alder", "k", chosen, {}, Rail, "Pay?", ask, print,
                                                         simulated=True)


@pytest.mark.parametrize("bad", [check(without(NEW_MERCHANT, "words")), check(without(WEEK_OVER, "disposition")),
                                 check(NEW_MERCHANT, without(WEEK_OVER, "disposition")),
                                 check(NEW_MERCHANT, {**UNCHECKED, "disposition": "deny"})],
                         ids=["no words", "a failing limit with no disposition", "the mixed pause", "an unchecked deny"])
def test_malformed_output_stops_before_the_question_and_any_payment(monkeypatch, bad):
    questions = []
    monkeypatch.setattr(buyer, "question", lambda *a, **k: questions.append(a) or pytest.fail("the question was built"))
    calls, sealed, pay = _pay(monkeypatch, bad)
    with pytest.raises(limits.LimitError, match="^Nothing was paid: "):
        pay(lambda q: pytest.fail("the person was asked"))
    assert calls == ["pin", "draft", "invoice", "check", "cancel"] and sealed == [] and questions == []


def test_the_approval_note_seals_the_dialog_with_capsulectls_words(monkeypatch):
    # Sherlock2's ruling (A) on #783: the host's approval note seals the dialog as the person saw it (#890 Option A),
    # so it carries capsulectl's words for each reason; nothing else of words is sealed by the demo
    calls, sealed, pay = _pay(monkeypatch, check(NEW_MERCHANT, UNCHECKED))
    shown = []
    assert pay(lambda q: shown.append(q) or "no") is None
    q = shown[0]
    assert q.held is not None and (q.title, q.yes, q.no) == (screens.HELD_TITLE, "Buy anyway", "Don't buy")
    assert "No earlier payment to this merchant from this profile" in q.text
    assert "The deal states no refund window (could not be checked)" in q.text
    assert f"{screens.CARD_HEAD}\nPAUSED FOR YOU\nCARD" in q.text
    assert sealed == [("hold", f"{q.title}\n{q.text}\nAnswer: Don't buy")] and "paid" not in calls and "send" not in calls


# -- the window's tool: the History-only pause through the real payment path, in the dialog and the chat lines after it ------

def _held_pay(monkeypatch, how):
    """ard_pay on the History-only pause, through buyer.open_and_pay itself (only the check, the rail, the seller and the
    books are stubbed), its question answered ``how``."""
    result = check(HISTORY_DENY, UNCHECKED, verdict="deny", alone=True)
    calls, sealed, _ = _pay(monkeypatch, result)
    monkeypatch.setattr(buyer.feeds, "payment", lambda *a, **k: calls.append("feed"))
    maya = _pay.maya
    s = types.SimpleNamespace(maya=maya, home=None, keys={"alder": "k"}, adjudicator=types.SimpleNamespace(named=dict),
                              rail=_pay.rail, ask="", picked={"alder": ""}, pay_lock=threading.Lock(), log=[], deals=[],
                              assessed={"alder": types.SimpleNamespace(price_msat=1000)}, asked=[])
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "_session", None)
    monkeypatch.setattr(ds, "_real", lambda: False)
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, *a: s.asked.append((title, text)) or how)

    def await_delivery(*a):
        raise ds.pt.Refused("no delivery in this test")
    monkeypatch.setattr(buyer, "await_delivery", await_delivery)
    return ds.ard_pay("alder"), s.asked, calls, sealed


def test_a_history_only_pause_shows_capsulectls_words_in_the_dialog_and_after_dont_buy(monkeypatch):
    out, asked, calls, sealed = _held_pay(monkeypatch, ds.NO)
    (title, text), = asked
    assert title == screens.HELD_TITLE
    assert text.split("\n")[1:3] == ["The seller's History shows disputes it lost",
                                     "The deal states no refund window (could not be checked)"]
    assert out.startswith(screens.HELD_NOT_APPROVED + " You chose Don't buy")
    assert "; " not in out.split("\n")[0]  # #1081: no inline list of reasons; each is on its own line below, once
    assert out.lower().count(UNCHECKED["words"].lower()) == 1 and out.lower().count(HISTORY_DENY["words"].lower()) == 1
    assert ("\n" + ds.HELD_REASONS + "\nThe seller's History shows disputes it lost\n"
            "The deal states no refund window (could not be checked)\n") in out
    # her no is sealed with the dialog as shown, the unsent offer cancelled, nothing sent or paid
    assert [c for c, _ in sealed] == ["hold"] and calls[-1] == "cancel"
    assert "send" not in calls and "paid" not in calls and "sending" not in calls


def test_a_history_only_pause_shows_capsulectls_words_after_buy_anyway(monkeypatch):
    out, asked, calls, sealed = _held_pay(monkeypatch, "yes")
    assert len(asked) == 1
    assert [c for c, _ in sealed] == ["proceed"] and "The seller's History shows disputes it lost" in sealed[0][1]
    assert calls.index("send") < calls.index("sending") < calls.index("paid")  # sent and paid only after her yes
    assert "REFUSED" not in out and "invoice 1,000 msat; the simulated rail paid it (no money moved): succeeded" in out
    assert "You approved this held order. Paying now." in out
    assert out.lower().count(UNCHECKED["words"].lower()) == 1 and out.lower().count(HISTORY_DENY["words"].lower()) == 1
    assert (ds.HELD_REASONS + "\nThe seller's History shows disputes it lost\n"
            "The deal states no refund window (could not be checked)") in out and "Tell the person" not in out


# -- a pause only because a rule could not be checked (evidencebook-skills#904) -------------------------------------------

DECLARED_ONLY = {"id": "r27-declared", "verdict": "not_evaluable", "reason": limits.DECLARED, "words": "r27-declared"}


def asked_through_open_and_pay(monkeypatch, checked) -> buyer.Question:
    """The question buyer.open_and_pay puts to her for the check ``checked``; she answers no, so nothing is sent."""
    asked = []
    monkeypatch.setattr(buyer, "hosted_problem", lambda *a: None)
    monkeypatch.setattr(limits, "sealed", lambda maya: BOTH)
    monkeypatch.setattr(limits, "pin", lambda maya, limit: None)
    monkeypatch.setattr(buyer, "draft_deal", lambda *a, **k: types.SimpleNamespace(deal_id="d", seller="alder",
                                                                                   price_msat=1000))
    monkeypatch.setattr(buyer.feeds, "payment", lambda *a: None)
    monkeypatch.setattr(buyer, "check_payment", lambda *a: checked)
    monkeypatch.setattr(buyer, "cancel_draft", lambda *a: None)
    monkeypatch.setattr(buyer, "report_rules", lambda *a: None)
    maya = types.SimpleNamespace(name="maya", approve=lambda *a, **k: None)
    rail = types.SimpleNamespace(SEALED="simulated", checked_invoice=lambda msat: types.SimpleNamespace(payment_hash="h"))
    assert buyer.open_and_pay(None, maya, "alder", "k" * 64, types.SimpleNamespace(price_msat=1000), {}, rail, "Pay Alder.",
                              lambda q: asked.append(q) or "no", lambda *a: None, simulated=True) is None
    return asked[0]


@pytest.mark.parametrize("verdict", ["allow", "not_evaluable"])
def test_a_pause_only_for_an_unchecked_rule_is_a_held_order_with_buy_and_dont_buy(monkeypatch, verdict):
    q = asked_through_open_and_pay(monkeypatch, check(UNCHECKED, DECLARED_ONLY, verdict=verdict))
    assert q.title == screens.HELD_TITLE and (q.yes, q.no) == ("Buy", "Don't buy")
    assert "The deal states no refund window (could not be checked)" in q.text.split("\n")
    assert "r27-declared" not in q.text  # a rule only declared is no reason


def test_a_held_order_with_a_rule_that_failed_keeps_buy_anyway(monkeypatch):
    q = asked_through_open_and_pay(monkeypatch, check(NEW_MERCHANT, UNCHECKED))
    assert (q.yes, q.no) == ("Buy anyway", "Don't buy")


@pytest.mark.parametrize("findings", [(DECLARED_ONLY,), ()], ids=["only declared rules", "paused for another reason"])
def test_a_pause_with_no_unchecked_rule_keeps_the_payment_question(monkeypatch, findings):
    q = asked_through_open_and_pay(monkeypatch, check(*findings, verdict="allow"))
    assert (q.title, q.yes, q.no) == ("Approve this payment", "Pay", "Cancel")


def test_buy_is_a_payment_answer():
    assert "Buy" in ds.PAYMENT_YES  # its silence is told as "nothing will be paid", with the time
