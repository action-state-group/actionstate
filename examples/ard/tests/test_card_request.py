# SPDX-License-Identifier: Apache-2.0
"""The evidence request before buying (actionstate#2036), over real books: what Maya asks, what a seller's ``deal
respond`` says, and what she accepts."""
import json
from datetime import datetime, timedelta, timezone
from pathlib import Path

import pytest

import flow
import party as pt
import wire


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
