# SPDX-License-Identifier: Apache-2.0
"""The adjudicator's case page (#1768) over a real ruled case: the books, the ruling and the page are capsulectl's."""
from __future__ import annotations

import json
import os
import shutil
import threading
import time
import types

import pytest

import adjudicator as adj
import authorize as az
import buyer_b as bb
import case_page as cp
import desktop_server as ds
import flow
import pages
import offer_terms as ot
import party as pt
import seller_b as sb
import wire
from test_buyer_b import _claim_seen, _limit, _paid_laptop

pytestmark = pytest.mark.usefixtures("schedule_due")


needs_binary = pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal")


@pytest.fixture
def stops():
    """What stops the world's seller loop: a test that removes a party's folder calls it first (actionstate#3236)."""
    return []


@pytest.fixture
def world(tmp_path, monkeypatch, stops):
    """test_buyer_b's world, with the adjudicator made as its window makes it: it can seal a ruling."""
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setenv(wire.TRANSPORT_ENV, "wire")
    mk = lambda n: pt.Party(tmp_path, n).create("node", neutral=True, witness=False)
    judge = adj.Adjudicator(tmp_path).create()
    becket, tallbrook, sparrow = mk("becket"), mk("tallbrook"), mk("sparrow")
    pack = flow.SELLERS["alder"]["terms_pack"]
    sellers = {p.name: sb.SellerB(tmp_path, p, ot.load(sb.TERMS_DIR / f"{p.name}.md"), judge.named(), pack)
               for p in (tallbrook, sparrow)}
    az.seal_terms(tallbrook, sellers["tallbrook"].t)
    stop = threading.Event()

    def loop():
        while not stop.is_set():
            for s in sellers.values():
                s.step()
            stop.wait(0.2)

    t = threading.Thread(target=loop, daemon=True)
    t.start()

    def halt():
        stop.set()
        t.join(60)  # a step in flight may be running capsulectl
        assert not t.is_alive(), "the seller loop did not stop"

    stops.append(halt)
    yield tmp_path, becket, sellers, judge
    halt()


@needs_binary
def test_the_page_is_drawn_from_the_adjudicators_copy_and_shows_the_ruling(world, stops, monkeypatch, tmp_path):
    home, becket, sellers, a = world
    _limit(becket, 10_000)
    deal, _ = _paid_laptop(home, becket, sellers)
    sparrow = sellers["sparrow"]
    bb.claim_warranty(home, becket, deal, 70, lambda line: None)
    _claim_seen(sparrow)
    sparrow.claim_answer(deal.deal_id, True)
    a.ask()
    for q in (sparrow.p, becket):
        q.stamp()
    adj.answer_requests(home, sparrow.p, "sparrow", "seller", lambda line: None)
    adj.answer_requests(home, becket, "becket", "buyer", lambda line: None)
    [case] = a.cases()
    with pytest.raises(pt.Refused, match="no ruling on this case yet"):
        cp.case_page(a, case)
    assert a.rule_decided() == [deal.deal_id], a.cases()[0]["decision"]
    [case] = a.cases()
    with pytest.raises(pt.Refused, match="neither side has sent back records"):
        cp.case_page(a, case)
    decided = case["ruling"]["decided_by"]  # the seller's own statement
    _entered(home, deal.deal_id, becket, "buyer", "sparrow")
    _entered(home, deal.deal_id, sparrow.p, "seller", "becket")  # the world's seller loop may have sent it already
    assert decided in cp.books_of(home, deal.deal_id, case["ruling"]["ruling"], tmp_path, decided)[0].read_text()
    stops[0]()  # the seller loop writes into Marlowick's folder while it runs
    for q in (becket, sparrow.p):
        shutil.rmtree(q.dir)  # the page needs nothing of a party's own folder
    page = cp.case_page(a, case)
    assert page.lines[2] == cp.REASON and "Ruled without a person" in page.lines[3]
    html = page.path.read_text()
    assert case["ruling"]["ruling"] in html and decided in html  # the ruling and what it rests on
    assert "Ruled without a person" not in html  # the reason is chat's, not signed
    opened = []
    monkeypatch.setattr(ds, "_adjudicator", lambda: a)
    monkeypatch.setattr(pages, "open_page", lambda path: opened.append(path) or True)
    out = ds.ard_open_case_page()
    assert out.startswith("The case page opened in the browser.") and cp.REASON in out and len(opened) == 1, out
    assert ds.ard_open_case_page("ffffffff").strip() == ds.NO_CASE_LINE


def _entered(home, deal_id, party, side, other):
    """``party`` enters the ruling and its book reaches the adjudicator."""
    deadline = time.monotonic() + 60
    while not wire.path(home, adj.ADJUDICATOR, deal_id, f"book-{side}").is_file() and time.monotonic() < deadline:
        flow.enter_rulings(home, party, side, other, lambda line: None)
        time.sleep(1)


def _copy(path, own=(), ruling="digest-1", deal_id="deal-0123456789abcdef", audience="adjudicator"):
    """A copy shaped as capsulectl's: its own records by Capsule id, the ruling under relied_on by its payload digest."""
    path.parent.mkdir(parents=True, exist_ok=True)
    sealed = {"agent_input": {"audience": audience, "deal_id": deal_id}}
    relied = {"ruling-record": {"header": {"payload_commitments": [ruling]}, "payload": {"read": "bb22"}}}
    path.write_text(json.dumps({"records": [{"capsule_id": r, "references": ["bb22"]} for r in own],
                                "extensions": {"x-deal-report/v0": sealed, "x-deal-v1": {"book": {"relied_on": relied}}}}))


def test_only_a_copy_holding_the_ruling_and_its_record_is_drawn(tmp_path):
    deal = "deal-0123456789abcdef"
    buyers, sellers = (wire.path(tmp_path, adj.ADJUDICATOR, deal, f"book-{s}") for s in ("buyer", "seller"))
    into = tmp_path / "snapshots"
    into.mkdir()

    def of(ruling, record=""):
        return [p.stem for p in cp.books_of(tmp_path, deal, ruling, into, record)]
    _copy(buyers, ["aa11"])  # names bb22 in its records, does not hold it
    assert of("digest-1", "bb22") == []
    assert of("digest-2") == []  # another ruling
    assert of("digest-1") == ["book-buyer"]  # a ruling resting on no one record
    _copy(sellers, ["bb22"])
    assert of("digest-1", "bb22") == ["book-seller"]
    for wrong in ({"deal_id": "deal-ffffffffffffffff"}, {"audience": "counterparty"}, {"ruling": "digest-2"}):
        _copy(sellers, ["bb22"], **wrong)
        assert of("digest-1", "bb22") == []


def test_a_copy_that_does_not_verify_gives_way_to_the_other_sides(tmp_path, monkeypatch):
    deal = "deal-0123456789abcdef"
    for side in ("buyer", "seller"):
        _copy(wire.path(tmp_path, adj.ADJUDICATOR, deal, f"book-{side}"), ["bb22"])
    monkeypatch.setattr(flow, "case_view", lambda raw, names: flow.Case(deal, "delivered"))
    monkeypatch.setattr(flow, "case_names", lambda raw: {"buyer": "Maya", "seller": "Kestrelwick Badge Works"})
    monkeypatch.setattr(flow, "ruling_lines", lambda view, names: ["ruled"])
    monkeypatch.setattr(cp.screens, "independence_line", lambda: "not independent")
    tried = []

    def run(*args):
        tried.append(args[2].rsplit("book-", 1)[1])
        if "book-buyer" in args[2]:
            raise pt.Refused("this copy does not verify")
    a = types.SimpleNamespace(home=tmp_path, party=types.SimpleNamespace(run=run, log=lambda line: None,
                                                             tmp=lambda name: str(tmp_path / name)))
    case = {"deal_id": deal, "ruling": {"ruling": "digest-1", "decided_by": "bb22"}, "answers": {}, "decision": None}
    assert cp.case_page(a, case).lines[-1] == "  ruled"
    assert [t.split(".")[0] for t in tried] == ["buyer", "seller"]


@pytest.mark.parametrize("answers, decision, said", [
    (2, {"needs_person": "neither side states the row"}, cp.NOT_RULED),
    (1, {"needs_person": "neither side states the row"}, cp.NOT_RULED),  # a second answer may still decide it
    (2, {"needs_person": "capsulectl could not check the case", "retry": True}, cp.NOT_RULED),
    (2, {"needs_person": "neither side states the row", "digests": {"buyer": "of an older answer"}}, cp.NOT_RULED),
    (0, None, cp.NOT_RULED)])
def test_a_case_with_no_ruling_says_there_is_no_ruling_yet(tmp_path, answers, decision, said):
    sides = ("buyer", "seller")[:answers]
    if decision:
        decision = {**decision, "answers": dict.fromkeys(sides, "")}
    case = {"ruling": None, "decision": decision, "answers": {s: {"file": tmp_path / s} for s in sides}}
    with pytest.raises(pt.Refused) as exc:
        cp.case_page(None, case)
    assert str(exc.value) == said
