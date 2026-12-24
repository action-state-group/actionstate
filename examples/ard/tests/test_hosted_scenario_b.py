# SPDX-License-Identifier: Apache-2.0
"""A hosted scenario B seller (evidencebook#1820): the hosted loop takes asks and counters, it needs no adjudicator key,
and Sparrow negotiates under standing approval only, with no owner to ask."""
from __future__ import annotations

import os
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "hosted"))

import adjudicator as adj  # noqa: E402
import flow  # noqa: E402
import offer_terms as ot  # noqa: E402
import party as pt  # noqa: E402
import seller_b as sb  # noqa: E402
import server  # noqa: E402

needs_capsulectl = pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal")


def test_the_hosted_sparrow_asks_no_owner_and_keeps_the_shops_bounds():
    hosted = ot.load(server.offer_terms_file("sparrow"))
    local = ot.load(sb.TERMS_DIR / "sparrow.md")
    assert server.offer_terms_file("sparrow").parent == server.HOSTED_TERMS
    assert not hosted.confirm_with_owner and hosted.auto_agree is not None and hosted.beyond_bounds == "decline"
    assert local.confirm_with_owner and local.auto_agree is None  # the run on your own computer is unchanged
    assert (hosted.bounds, hosted.per_buyer, hosted.max_rounds) == (local.bounds, local.per_buyer, local.max_rounds)
    assert hosted.digest != local.digest


def test_tallbrook_hosts_under_the_file_its_owner_already_approves_once():
    assert server.offer_terms_file("tallbrook") == sb.TERMS_DIR / "tallbrook.md"


@pytest.mark.parametrize("negotiates", [True, False])
def test_the_hosted_round_takes_asks_first_and_only_for_a_negotiating_seller(negotiates):
    calls = []
    step = lambda name: (lambda: calls.append(name))

    class Agent:
        pass

    a = Agent()
    for name in ("_offers", "_agreements", "_payments", "_statements", "_disputes", "_requests", "_rulings", "_named"):
        setattr(a, name, step(name))
    a.republish = lambda now=False: None
    a.failed = lambda what, exc: pytest.fail(f"{what}: {exc!r}")
    if negotiates:
        a.b = type("B", (), {"step": staticmethod(step("negotiation"))})
    h = server.HostedAgent.__new__(server.HostedAgent)
    h.agent, h.refused, h.card_now, h.last_card, h.last_stamp, h.deadline = a, False, False, 1e18, 1e18, float("inf")
    h.round()
    assert (calls[0] == "negotiation") is negotiates and ("negotiation" in calls) is negotiates and "_offers" in calls


@needs_capsulectl
def test_a_restored_hosted_seller_negotiates_with_no_adjudicator_key(tmp_path, monkeypatch):
    """The seller's folder holds the adjudicator's public naming; no adjudicator profile exists where it is restored."""
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setattr(flow, "SCENARIO", "b")
    monkeypatch.setitem(flow.SELLERS, "sparrow", {**flow.SELLERS["alder"]})
    party = pt.Party(tmp_path, "sparrow").create("node", neutral=True, witness=False)
    named = {"key_id": "ab" * 32, "rules_digest": adj.rules_digest(), "rules_url": adj.rules_url()}
    (tmp_path / "sparrow" / server.ADJUDICATOR_FILE).write_text(__import__("json").dumps(named))
    agent_class = server.seller_agent_class()
    agent = agent_class.__new__(agent_class)
    agent.home, agent.name, agent.party, agent.event = tmp_path, "sparrow", party, lambda line: None
    b = agent.negotiation()
    assert b.adjudicator == named and b.t.digest == ot.load(server.offer_terms_file("sparrow")).digest
    assert not (tmp_path / "adjudicator").exists()
