# SPDX-License-Identifier: Apache-2.0
"""The evidence request before buying (actionstate#2036), over real books: what Maya asks, what a seller's ``deal
respond`` says, and what she accepts."""
import json
from datetime import datetime, timedelta, timezone
from pathlib import Path

import pytest

import flow
import party as pt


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
