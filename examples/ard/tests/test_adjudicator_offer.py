# SPDX-License-Identifier: Apache-2.0
"""The adjudicator is sent the deal's signed offer and passes it to ``deal ruling`` (evidencebook#1386,
evidencebook-skills#1003). capsulectl is faked here; the end-to-end test runs the real one."""
from __future__ import annotations

import json
import subprocess
import time
from pathlib import Path

import pytest

import adjudicator as adj
import flow
import party as pt
import wire
from cast import ADJUDICATOR
from test_unattended import DEAL, DECISIVE, NEEDS, FakeParty, setup_case

OFFER = {"record": {"payload": {"body": {"rows": "the deal's"}}}}


@pytest.fixture
def home(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    return tmp_path


def adjudicator(home: Path, monkeypatch, check: dict, flag: bool = True, bad: tuple = ()):
    """The adjudicator over a fake capsulectl that refuses an offer file whose text names another deal."""
    p = FakeParty(home, check)
    run = p.run

    def checked(*args):
        if "--offer" in args:
            offer = args[args.index("--offer") + 1]
            if "another deal" in Path(offer).read_text():
                p.calls.append(args)
                raise pt.Refused(f"--offer {offer} is not the offer this case's agreement cites")
        return run(*args)
    p.run = checked
    monkeypatch.setattr(adj.Adjudicator, "party", property(lambda self: p))
    monkeypatch.setattr(adj.Adjudicator, "_takes_offer", lambda self: flag)
    return adj.Adjudicator(home), p


def send_offer(home: Path, side: str, doc: dict | None = None) -> str:
    return str(wire.send_json(home, ADJUDICATOR, DEAL, f"offer-{side}", OFFER if doc is None else doc))


def offer_of(call: tuple) -> str:
    return call[call.index("--offer") + 1]


def test_the_check_and_the_ruling_are_given_the_offer(home, monkeypatch):
    setup_case(home)
    offer = send_offer(home, "buyer")
    a, p = adjudicator(home, monkeypatch, DECISIVE)
    assert a.rule_decided() == [DEAL]
    assert p.calls and all(offer_of(c) == offer for c in p.calls)
    assert a.resume() == []


def test_a_resend_of_a_ruling_is_given_the_offer_too(home, monkeypatch):
    setup_case(home)
    offer = send_offer(home, "seller")
    a, p = adjudicator(home, monkeypatch, DECISIVE)
    assert a.rule_decided() == [DEAL]
    wire.path(home, ADJUDICATOR, DEAL, "ruling-sent").unlink()
    p.calls.clear()
    assert a.resume() == [DEAL]
    assert [offer_of(c) for c in p.rulings()] == [offer]


def test_one_answer_needs_a_person_and_the_neutral_ruling_is_given_the_offer(home, monkeypatch):
    setup_case(home, answers=("buyer",))
    offer = send_offer(home, "buyer")
    a, p = adjudicator(home, monkeypatch, NEEDS)
    assert a.rule_decided(now=time.time() + adj.RULE_AFTER_S) == [] and not p.rulings()
    assert a.cases()[0]["decision"]["needs_person"] == NEEDS["needs_person"]
    a.rule(a.cases()[0], "delivered", "met", "none")
    assert offer_of(p.rulings()[0]) == offer


@pytest.mark.parametrize("first", [None, {"offer": "another deal"}])
def test_a_missing_or_wrong_offer_seals_nothing_until_the_right_one_arrives(home, monkeypatch, first):
    setup_case(home)
    if first:
        send_offer(home, "buyer", first)
    a, p = adjudicator(home, monkeypatch, DECISIVE)
    assert a.rule_decided() == [] and a.rule_decided() == []
    assert a.cases()[0]["ruling"] is None and not p.rulings()
    assert not wire.path(home, "maya", DEAL, "ruling").is_file()
    case = a.cases()[0]
    assert flow.ruling_lines(flow.Case(DEAL, "delivered", decision=case["decision"]), flow.case_names(case)) == [
        "Not ruled yet: the adjudicator does not rule without the deal's signed offer, and has none from either side "
        "that it can use. It waits for one."]
    right = send_offer(home, "buyer")
    assert a.rule_decided() == [DEAL]
    assert offer_of(p.rulings()[0]) == right


def test_a_home_with_older_rules_says_so_even_with_no_offer(home, monkeypatch):
    setup_case(home, digest="0" * 64)
    a, p = adjudicator(home, monkeypatch, DECISIVE)
    assert a.rule_decided() == [] and not p.calls
    assert "reset this home" in a.cases()[0]["decision"]["needs_person"]


def test_the_case_lines_say_which_side_sent_the_offer(home, monkeypatch):
    setup_case(home)
    for side in ("buyer", "seller"):
        wire.send_json(home, ADJUDICATOR, DEAL, f"answer-{side}", {"bundle": {}})
    send_offer(home, "seller")
    a, _ = adjudicator(home, monkeypatch, NEEDS)
    case = a.cases()[0]
    names = flow.case_names(case)
    lines = [x for x in flow.case_lines(flow.case_view(case, names), names) if " answered at " in x]
    assert lines[0].endswith(f"own records and a copy of {names['seller']}'s records")
    assert lines[1].endswith(f"own records, a copy of {names['buyer']}'s records, and the deal's signed offer")


def test_one_sides_wrong_offer_does_not_stall_the_case(home, monkeypatch):
    setup_case(home)
    send_offer(home, "buyer", {"offer": "another deal"})
    right = send_offer(home, "seller")
    a, p = adjudicator(home, monkeypatch, DECISIVE)
    assert a.rule_decided() == [DEAL]
    assert offer_of(p.rulings()[-1]) == right


def test_a_capsulectl_without_the_flag_rules_without_it(home, monkeypatch):
    setup_case(home)
    send_offer(home, "buyer")
    a, p = adjudicator(home, monkeypatch, DECISIVE, flag=False)
    assert a.rule_decided() == [DEAL]
    assert p.calls and not any("--offer" in c for c in p.calls)


@pytest.mark.parametrize("help_text,takes", [("      --offer string   The signed offer", True),
                                             ("      --row string   as the offer names it", False)])
def test_the_flag_is_read_from_the_binarys_help(monkeypatch, help_text, takes):
    asked = []

    def run(args, **kw):
        asked.append(args)
        return subprocess.CompletedProcess(args, 0, help_text, "")
    monkeypatch.setattr(adj.subprocess, "run", run)
    monkeypatch.setattr(adj, "_TAKES_OFFER", {})
    assert adj.takes_offer("deal-bin") is takes and adj.takes_offer("deal-bin") is takes
    assert asked == [["deal-bin", "ruling", "check", "--help"]]


# -- the party's side --------------------------------------------------------------------------------

class Answering:
    """A party's profile: ``deal respond`` and its own copy of the deal."""

    name = "maya"

    def __init__(self, tmp: Path, outcome: str = "artifact"):
        self.dir = tmp / "maya"
        self.dir.mkdir()
        self.outcome = outcome
        self.copy_refused = False
        self.steps: list[str] = []

    def wait_checkpoint(self, seconds, witness=True, until=None):
        return {"state": "ticked"}

    def tmp(self, name: str) -> str:
        return str(self.dir / name)

    def write(self, name: str, content) -> str:
        Path(self.tmp(name)).write_text(json.dumps(content))
        return self.tmp(name)

    def bundle(self, deal_id, share="keep", wait=0):
        assert share == "keep"
        self.steps.append("copy")
        if self.copy_refused:
            raise pt.Refused("a record after its last checkpoint")
        return Path(self.write("keep-copy.json", {"extensions": {"x-deal-v1": {"book": {"offer": OFFER}}}}))

    def run(self, *args):
        self.steps.append(args[0])
        Path(args[args.index("--output") + 1]).write_text("{}")
        return {"outcome": self.outcome}

    def log(self, line):
        pass


def ask(home: Path, correlation: str = DEAL) -> None:
    wire.send_json(home, "maya", DEAL, "adjrequest", {"subject": {"correlation": correlation}})


@pytest.fixture
def sent(monkeypatch):
    kinds: list[str] = []
    real = wire.send

    def send(home, to, deal_id, kind, f):
        kinds.append(kind)
        return real(home, to, deal_id, kind, f)
    monkeypatch.setattr(wire, "send", send)
    monkeypatch.setattr(adj, "named_key", lambda home: "k")
    return kinds


def answer(home, p, said) -> list[str]:
    return adj.answer_requests(home, p, "maya", "buyer", said.append)


def test_the_offer_from_the_partys_own_copy_goes_before_its_answer(home, sent):
    ask(home)
    p, said = Answering(home), []
    assert answer(home, p, said) == [DEAL]
    assert sent == ["offer-buyer", "answer-buyer"] and p.steps == ["copy", "respond"]
    assert json.loads(wire.path(home, ADJUDICATOR, DEAL, "offer-buyer").read_text()) == OFFER
    assert said == [adj.books_sent_line(DEAL)] and "and the deal's signed offer" in said[0]
    assert answer(home, p, said) == [] and len(sent) == 2


def test_an_answer_without_its_offer_gets_it_sent_once_later(home, sent):
    """Also a request answered before the offer was sent at all: the same ``.adjanswer`` mark and answer."""
    ask(home)
    p, said = Answering(home), []
    p.copy_refused = True
    assert answer(home, p, said) == [DEAL] and sent == ["answer-buyer"]
    assert "signed offer" not in said[0]
    assert answer(home, p, said) == [] and sent == ["answer-buyer"]
    p.copy_refused = False
    assert answer(home, p, said) == [] and answer(home, p, said) == []
    assert sent == ["answer-buyer", "offer-buyer"] and p.steps.count("respond") == 1
    assert said[1:] == [f"the signed offer of deal {DEAL[5:13]} sent to the adjudicator"]


def test_a_refused_request_gets_nothing_new(home, sent):
    ask(home)
    p, said = Answering(home, outcome="refusal"), []
    assert answer(home, p, said) == [] and answer(home, p, said) == []
    assert sent == [] and p.steps.count("respond") == 1 and p.steps.count("copy") == 1


@pytest.mark.parametrize("request_doc", [{"subject": {"correlation": "deal-fedcba9876543210"}}, {"subject": None}])
def test_a_request_not_about_its_own_deal_gets_no_offer(home, sent, request_doc):
    wire.send_json(home, "maya", DEAL, "adjrequest", request_doc)
    p = Answering(home)
    assert answer(home, p, []) == [DEAL] and answer(home, p, []) == []
    assert sent == ["answer-buyer"] and "copy" not in p.steps


def test_a_side_that_answers_again_with_other_records_is_checked_again(tmp_path):
    # #1818 Act 2: the seller's book answered before its owner accepted the warranty claim, then again with its signed
    # statement: the case that needed a person is checked on the new answer
    needs = {"needs_person": "no record of the owing side decides the row"}
    buyer, seller = tmp_path / "b.json", tmp_path / "s.json"
    buyer.write_text("b")
    seller.write_text("before")
    answers = {"buyer": str(buyer), "seller": str(seller)}
    d = {**needs, "answers": answers, "digests": adj.answer_digests(answers)}
    assert adj.needs_person(d, answers)
    assert adj.needs_person(d, {"buyer": {"file": str(buyer)}, "seller": {"file": str(seller)}})  # a case's answers
    seller.write_text("with the statement")
    assert not adj.needs_person(d, answers)
    assert adj.needs_person({**needs, "answers": answers}, answers)  # a decision kept before digests: as before


def test_a_request_asked_again_during_an_answer_is_answered_again(home, sent, monkeypatch):
    # Codex on #1920: the owner accepts the claim while an answer is under way; that answer's mark must not keep the new
    # book from being sent
    ask(home)
    p, said = Answering(home), []
    real = p.run

    def run(*args):  # the owner's yes lands while this answer is made, from the book as it was
        if args[0] == "respond" and p.steps.count("respond") == 0:
            adj.answer_again(p, DEAL)
        return real(*args)
    monkeypatch.setattr(p, "run", run)
    assert answer(home, p, said) == [DEAL]
    assert answer(home, p, said) == [DEAL] and p.steps.count("respond") == 2  # answered again with the new book
    assert answer(home, p, said) == [] and p.steps.count("respond") == 2  # and then not again


def test_an_answer_again_that_fails_is_tried_again_later(home, sent, monkeypatch):
    # Codex on #1920: the second answer refused for a record after its checkpoint must not leave the request skipped
    ask(home)
    p, said = Answering(home), []
    assert answer(home, p, said) == [DEAL]
    adj.answer_again(p, DEAL)
    real, fail = p.run, [True]

    def run(*args):
        if args[0] == "respond" and fail:
            fail.clear()
            raise pt.Refused("a record after its last checkpoint")
        return real(*args)
    monkeypatch.setattr(p, "run", run)
    assert answer(home, p, said) == []  # the try failed: retried, not marked
    assert answer(home, p, said) == [DEAL] and p.steps.count("respond") == 2
