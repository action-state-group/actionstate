# SPDX-License-Identifier: Apache-2.0
"""The evidence request before buying (actionstate#2036), over real books: what Maya asks, what a seller's ``deal
respond`` says, and what she accepts."""
import json
import threading
from datetime import datetime, timedelta, timezone
from pathlib import Path
from types import SimpleNamespace

import pytest

import flow
import limits
import party as pt
import wire

pytestmark = pytest.mark.usefixtures("schedule_due")  # real books (tests/conftest.py)


@pytest.fixture
def pair(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    seller = pt.Party(tmp_path, "alder").create("node", neutral=True, witness=False)
    maya = pt.Party(tmp_path, "maya").create("node", neutral=True, witness=False)
    seller.stamp()  # a card is built only as of a checkpoint that follows its declaration
    return maya, seller


def respond(seller, maya, request: Path) -> Path:
    out = Path(seller.tmp("card-answer.json"))
    seller.run("respond", "--request", str(request), "--requester", maya.key_id, "--output", str(out))
    return out


def test_a_card_stamped_after_she_asked_is_taken(pair):
    maya, seller = pair
    asked = datetime.now(timezone.utc) - timedelta(minutes=5)
    request, record = flow.ask_for_card(maya, "alder", asked)
    assert flow.card_ready(seller.card_bundle(shared=True), json.loads(request.read_text()))
    card = flow.card_answer(maya, "alder", record, respond(seller, maya, request), seller.key_id)
    assert card["derivation"] == pt.CARD_DERIVATION


def test_a_card_stamped_before_she_asked_is_not_ready_and_a_refusal_buys_nothing(pair):
    maya, seller = pair
    asked = datetime.now(timezone.utc) + timedelta(minutes=5)
    request, record = flow.ask_for_card(maya, "alder", asked)
    assert not flow.card_ready(seller.card_bundle(shared=True), json.loads(request.read_text()))
    with pytest.raises(pt.Refused, match="coverage_unsatisfiable.*nothing was bought"):
        flow.card_answer(maya, "alder", record, respond(seller, maya, request), seller.key_id)


def test_an_answer_under_another_key_buys_nothing(pair):
    maya, seller = pair
    request, record = flow.ask_for_card(maya, "alder", datetime.now(timezone.utc) - timedelta(minutes=5))
    with pytest.raises(pt.Refused, match="does not verify, so nothing was bought"):
        flow.card_answer(maya, "alder", record, respond(seller, maya, request), maya.key_id)


@pytest.mark.parametrize("ago, answered", [(timedelta(minutes=5), True), (-timedelta(minutes=5), False)])
def test_the_sellers_loop_answers_only_once_its_published_card_is_new_enough(tmp_path, monkeypatch, ago, answered):
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setenv(wire.TRANSPORT_ENV, "wire")
    pt.Party(tmp_path, "alder").create("node", neutral=True, witness=False)
    maya = pt.Party(tmp_path, "maya").create("node", neutral=True, witness=False)
    agent = flow.SellerAgent(tmp_path, "alder", start=False)
    agent.party.stamp()
    agent.republish()
    request, record = flow.ask_for_card(maya, "alder", datetime.now(timezone.utc) - ago)
    wire.send_json(tmp_path, "alder", "deal-0000000000000001", flow.CARD_REQUEST,
                   {"buyer": "maya", "key_id": maya.key_id, "request": request.read_text()})
    agent._card_requests()
    reply = wire.path(tmp_path, "maya", "deal-0000000000000001", flow.CARD_ANSWER)
    assert reply.is_file() is answered
    if answered:
        assert flow.card_answer(maya, "alder", record, reply, agent.party.key_id)["derivation"] == pt.CARD_DERIVATION


@pytest.mark.parametrize("change", [
    {"derivation": "standard_history/1"},
    {"subject": {"correlation": "deal-0000000000000001"}},
    {"derivation": "deal_adjudicator_copy/1", "subject": {"correlation": "deal-0000000000000001"}},
    {"coverage": {"min_freshness": "2020-01-01T00:00:00Z", "expected_pin": "0" * 64}},
    {"deadline": "2030-01-01T00:00:00Z"},
])
def test_the_seller_answers_no_other_request_on_this_wire_kind(change):
    good = flow.card_request(datetime.now(timezone.utc))
    bytes_of = lambda doc: json.dumps(doc, sort_keys=True, separators=(",", ":"))
    assert flow.read_card_request(bytes_of(good)) == good
    with pytest.raises(ValueError):
        flow.read_card_request(bytes_of({**good, **change}))


def test_a_request_with_a_repeated_member_is_not_answered():
    good = json.dumps(flow.card_request(datetime.now(timezone.utc)), sort_keys=True, separators=(",", ":"))
    twice = good.replace('"derivation":', '"derivation":"deal_adjudicator_copy/1","derivation":', 1)
    with pytest.raises(ValueError):
        flow.read_card_request(twice)


@pytest.mark.parametrize("change", [{"nonce": "x"}, {"coverage": {"min_freshness": "2020-01-01T00:00:00+00:00"}},
                                    {"coverage": {"min_freshness": "yesterday"}}])
def test_a_request_the_builder_would_not_write_is_not_answered(change):
    doc = {**flow.card_request(datetime.now(timezone.utc)), **change}
    with pytest.raises(ValueError):
        flow.read_card_request(json.dumps(doc, sort_keys=True, separators=(",", ":")))


@pytest.mark.parametrize("asked, ready", [("2026-12-25T12:33:59Z", True), ("2026-12-25T12:34:00Z", False),
                                          ("2026-12-25T12:34:01Z", False)])
def test_only_a_stamp_of_a_later_minute_is_after_she_asked(monkeypatch, asked, ready):
    monkeypatch.setattr(flow, "read_card", lambda b: ({}, {"anchor_time": "2026-12-25T12:34:00Z"}, ""))
    assert flow.card_ready(Path("x"), {"coverage": {"min_freshness": asked}}) is ready


def test_the_card_read_is_the_one_verified_even_if_the_wire_file_is_replaced(pair, monkeypatch):
    maya, seller = pair
    request, record = flow.ask_for_card(maya, "alder", datetime.now(timezone.utc) - timedelta(minutes=5))
    reply = respond(seller, maya, request)
    real = maya.run

    def run_then_replace(*args):
        got = real(*args)
        reply.write_text('{"artifact": "e30"}')
        return got

    monkeypatch.setattr(maya, "run", run_then_replace)
    assert flow.card_answer(maya, "alder", record, reply, seller.key_id)["derivation"] == pt.CARD_DERIVATION


@pytest.mark.parametrize("ago, mark", [(timedelta(hours=1), "expired"), (-timedelta(hours=1), "rejected")])
def test_a_request_is_not_kept_waiting_for_good(tmp_path, monkeypatch, ago, mark):
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setenv(wire.TRANSPORT_ENV, "wire")
    pt.Party(tmp_path, "alder").create("node", neutral=True, witness=False)
    agent = flow.SellerAgent(tmp_path, "alder", start=False)
    monkeypatch.setattr(flow, "card_ready", lambda *a: False)
    sent = json.dumps(flow.card_request(datetime.now(timezone.utc) - ago), sort_keys=True, separators=(",", ":"))
    wire.send_json(tmp_path, "alder", "deal-0000000000000001", flow.CARD_REQUEST,
                   {"buyer": "maya", "key_id": "0" * 64, "request": sent})
    agent._card_requests()
    assert (agent.party.dir / "handled" / "deal-0000000000000001.cardrequest").read_text() == mark


def test_over_mcp_the_reply_goes_into_the_sellers_outbox(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    pt.Party(tmp_path, "alder").create("node", neutral=True, witness=False)
    maya = pt.Party(tmp_path, "maya").create("node", neutral=True, witness=False)
    monkeypatch.setenv(wire.TRANSPORT_ENV, "wire")
    agent = flow.SellerAgent(tmp_path, "alder", start=False)
    agent.party.stamp()
    agent.republish()
    request, _ = flow.ask_for_card(maya, "alder", datetime.now(timezone.utc) - timedelta(minutes=5))
    wire.send_json(tmp_path, "alder", "deal-0000000000000001", flow.CARD_REQUEST,
                   {"buyer": "maya", "key_id": maya.key_id, "request": request.read_text()})
    monkeypatch.setenv(wire.TRANSPORT_ENV, "mcp")
    agent._card_requests()
    assert wire.outbox_path(tmp_path, "alder", "maya", "deal-0000000000000001", flow.CARD_ANSWER).is_file()


def test_a_hosted_seller_takes_no_card_request_on_this_wire_kind(monkeypatch):
    monkeypatch.syspath_prepend(str(Path(__file__).resolve().parents[1] / "hosted"))
    monkeypatch.syspath_prepend(str(Path(__file__).resolve().parents[1] / "listing"))
    import endpoint as ep

    with pytest.raises(ep.Refused, match="does not take a card request"):
        ep.HostedEndpoint.put(None, "deal-0000000000000001", flow.CARD_REQUEST, "{}")


@pytest.mark.parametrize("envelope", [{"buyer": None}, {"key_id": "nobody"}, {"request": "[" * 100000},
                                      {"request": "overflow"}])
def test_a_malformed_file_is_dropped_once(tmp_path, monkeypatch, envelope):
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setenv(wire.TRANSPORT_ENV, "wire")
    pt.Party(tmp_path, "alder").create("node", neutral=True, witness=False)
    agent = flow.SellerAgent(tmp_path, "alder", start=False)
    doc = flow.card_request(datetime.now(timezone.utc))
    if envelope.get("request") == "overflow":
        doc["coverage"]["min_freshness"] = "9999-12-31T23:59:59-01:00"
        envelope = {}
    sent = json.dumps(doc, sort_keys=True, separators=(",", ":"))
    wire.send_json(tmp_path, "alder", "deal-0000000000000001", flow.CARD_REQUEST,
                   {"buyer": "maya", "key_id": "0" * 64, "request": sent, **envelope})
    agent._card_requests()
    assert (agent.party.dir / "handled" / "deal-0000000000000001.cardrequest").read_text() == "rejected"


def test_a_deeply_nested_file_is_dropped_once(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setenv(wire.TRANSPORT_ENV, "wire")
    pt.Party(tmp_path, "alder").create("node", neutral=True, witness=False)
    agent = flow.SellerAgent(tmp_path, "alder", start=False)
    wire.write_atomic(wire.path(tmp_path, "alder", "deal-0000000000000001", flow.CARD_REQUEST), b"[" * 100000)
    agent._card_requests()
    assert (agent.party.dir / "handled" / "deal-0000000000000001.cardrequest").read_text() == "rejected"


def seller_on_the_wire(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setenv(wire.TRANSPORT_ENV, "wire")
    pt.Party(tmp_path, "alder").create("node", neutral=True, witness=False)
    maya = pt.Party(tmp_path, "maya").create("node", neutral=True, witness=False)
    agent = flow.SellerAgent(tmp_path, "alder", start=False)
    agent.party.stamp()
    agent.republish()
    return maya, agent


def witnessed_at(when):
    return flow.CardRead({}, "", "", "", "VALID", "pass" if when else "", Path("x"), witnessed_at=when)


@pytest.mark.parametrize("after", [None, 0, -60])
def test_a_stamp_not_checked_as_after_she_asked_buys_nothing(tmp_path, monkeypatch, after):
    maya, agent = seller_on_the_wire(tmp_path, monkeypatch)
    real = flow.link.send_json
    monkeypatch.setattr(flow.link, "send_json", lambda *a: (real(*a), agent._card_requests()))
    asked = datetime.now(timezone.utc) - timedelta(minutes=5)
    stamp = None if after is None else int(asked.timestamp()) + after
    monkeypatch.setattr(flow, "fetch_card", lambda *a, **k: witnessed_at(stamp))
    with pytest.raises(pt.Refused, match="could be checked as after you asked to buy, so nothing was bought"):
        flow.fetch_fresh_card(tmp_path, maya, "alder", agent.party.key_id, "deal-0000000000000001", asked, print, wait_s=5)


def test_she_gets_the_card_the_sellers_loop_sends(tmp_path, monkeypatch):
    maya, agent = seller_on_the_wire(tmp_path, monkeypatch)
    real = flow.link.send_json

    def send_then_answer(*args):
        real(*args)
        agent._card_requests()

    monkeypatch.setattr(flow.link, "send_json", send_then_answer)
    said = []
    asked = datetime.now(timezone.utc) - timedelta(minutes=5)
    monkeypatch.setattr(flow, "fetch_card", lambda *a, **k: witnessed_at(int(asked.timestamp()) + 60))
    flow.fetch_fresh_card(tmp_path, maya, "alder", agent.party.key_id, "deal-0000000000000001", asked, said.append, wait_s=5)
    assert said == ["Waiting for Aldermoss Badge Works's next scheduled time-stamp, up to 0.1 minutes."]


def test_a_seller_that_does_not_answer_buys_nothing(tmp_path, monkeypatch):
    maya, agent = seller_on_the_wire(tmp_path, monkeypatch)
    with pytest.raises(pt.Refused, match="did not answer your request for a History card, so nothing was bought"):
        flow.fetch_fresh_card(tmp_path, maya, "alder", agent.party.key_id, "deal-0000000000000001",
                              datetime.now(timezone.utc), lambda line: None, wait_s=0.2)


def test_the_strict_rule_is_her_last_answer(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    maya = pt.Party(tmp_path, "maya").create("node", neutral=True, witness=False)
    assert limits.card_rule(maya) is False
    limits.seal_card_rule(maya, True, "Require a new card? Yes")
    assert limits.card_rule(maya) is True
    limits.seal_card_rule(maya, False, "Require a new card? No")
    assert limits.card_rule(maya) is False
    with pytest.raises(limits.LimitError):
        limits.seal_card_rule(maya, True, " ")


@pytest.mark.parametrize("answer, on", [("yes", True), ("no", False)])
def test_only_her_yes_in_the_dialog_sets_the_strict_rule(tmp_path, monkeypatch, answer, on):
    import threading

    import desktop_server as ds

    monkeypatch.setenv("ARD_WITNESS", "off")
    maya = pt.Party(tmp_path, "maya").create("node", neutral=True, witness=False)
    session = type("S", (), {"maya": maya, "pay_lock": threading.Lock()})()
    monkeypatch.setattr(ds, "session", lambda: session)
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: answer)
    out = ds.ard_set_card_rule(True)
    assert limits.card_rule(maya) is on
    assert ("is on" in out) is on and not session.pay_lock.locked()


def test_a_hosted_seller_cannot_be_asked_yet_so_nothing_is_bought(monkeypatch):
    import desktop_server as ds

    monkeypatch.setattr(ds.link, "hosted", lambda *a: True)
    with pytest.raises(pt.Refused, match="cannot be asked for a new History card yet, so nothing was bought"):
        ds._fresh_card(type("S", (), {"maya": type("M", (), {"name": "maya"})()})(), "alder", "0" * 64, datetime.now(timezone.utc))


@pytest.mark.parametrize("tool", ["ard_ucp_buy", "ard_acp_buy"])
def test_a_way_of_buying_that_cannot_ask_buys_nothing_under_the_strict_rule(monkeypatch, tool):
    import desktop_server as ds

    monkeypatch.setattr(ds, "session", lambda: type("S", (), {"maya": None})())
    monkeypatch.setattr(ds.limits, "card_rule", lambda buyer: True)
    assert "nothing was ordered" in getattr(ds, tool)("alder")


def report(status, *receipts):
    return {"verdict": "VALID", "reader_witnesses": {"status": status, "receipts": list(receipts)}}


@pytest.mark.parametrize("out, at", [
    (report("pass", {"status": "pass", "registration_time": 1700000007}, {"status": "pass", "registration_time": 1700000005}), 1700000005),
    (report("pass", {"status": "pass", "registration_time": None}), None),
    (report("withheld", {"status": "pass", "registration_time": 1700000005}), None),
    (report("pass", {"status": "withheld", "registration_time": 1700000005}), None),
    ({"verdict": "VALID"}, None)])
def test_the_stamp_time_is_the_witnesss_only_when_its_receipt_checks(tmp_path, monkeypatch, out, at):
    monkeypatch.setattr(flow, "read_card", lambda b: ({"derivation": pt.CARD_DERIVATION},
                                                      {"anchor": "a", "anchor_time": "2020-01-01T00:00:00Z"}, "k"))
    reader = type("R", (), {"tmp": lambda self, n: str(tmp_path / n), "verify": lambda self, *a, **k: out})()
    assert flow.fetch_card(tmp_path, reader, "alder", "k", remote=lambda: b"{}").witnessed_at == at


def test_the_rule_cannot_be_set_where_the_payment_would_not_ask(monkeypatch):
    import desktop_server as ds

    monkeypatch.setattr(ds, "SCENARIO", "b")
    assert "nothing was changed" in ds.ard_set_card_rule(True)


@pytest.mark.parametrize("answer, asked", [("yes", True), ("no", False), ("no_answer", False)])
def test_the_wait_is_said_before_it_starts(monkeypatch, answer, asked):
    import desktop_server as ds

    seen = []
    monkeypatch.setattr(ds.link, "hosted", lambda *a: False)
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, yes: seen.append(text) or
                        {"yes": "yes", "no": ds.NO, "no_answer": ds.NO_ANSWER}[answer])
    monkeypatch.setattr(ds.flow, "fetch_fresh_card", lambda *a, **k: seen.append("asked the seller"))
    s = type("S", (), {"maya": type("M", (), {"name": "maya"})(), "home": None})()
    if asked:
        ds._fresh_card(s, "alder", "0" * 64, datetime.now(timezone.utc))
    else:
        with pytest.raises(ds.Said, match="nothing was bought"):
            ds._fresh_card(s, "alder", "0" * 64, datetime.now(timezone.utc))
    assert seen[0].startswith("Your strict rule asks for a History card") and "up to 2.5 minutes" in seen[0]
    assert ("asked the seller" in seen) is asked


@pytest.mark.parametrize("lock", ["_ucp_lock", "_acp_lock"])
def test_the_rule_is_not_changed_while_a_product_list_purchase_runs(tmp_path, monkeypatch, lock):
    import desktop_server as ds

    maya = pt.Party(tmp_path, "maya").create("node", neutral=True, witness=False)
    monkeypatch.setattr(ds, "session", lambda: SimpleNamespace(maya=maya, pay_lock=threading.Lock()))
    monkeypatch.setattr(ds, "LIMIT_LOCK_WAIT_S", 0.05)
    monkeypatch.setattr(ds, "gate_off", lambda: True)
    with getattr(ds, lock):
        assert "your rule was not changed" in ds.ard_set_card_rule(True)
    assert limits.card_rule(maya) is False
    ds.ard_set_card_rule(True)
    assert limits.card_rule(maya) is True


@pytest.mark.parametrize("buy, lock", [("ard_ucp_buy", "_ucp_lock"), ("ard_acp_buy", "_acp_lock")])
def test_a_purchase_that_waited_sees_the_rule_set_meanwhile(monkeypatch, buy, lock):
    import desktop_server as ds

    seen = []

    def refuse(note):
        seen.append(getattr(ds, lock).locked())
        raise ds.Said("refused under the rule")

    monkeypatch.setattr(ds, "_refuse_under_card_rule", refuse)
    monkeypatch.setattr(ds, "session", lambda: SimpleNamespace(maya=None))
    assert "refused under the rule" in getattr(ds, buy)("alder")
    assert seen == [True]
