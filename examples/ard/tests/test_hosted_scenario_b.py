# SPDX-License-Identifier: Apache-2.0
"""A hosted scenario B seller (evidencebook#1820): the hosted loop takes asks and counters, it needs no adjudicator key,
and Marlowick negotiates under standing approval only, with no owner to ask."""
from __future__ import annotations

import hashlib
import json
import os
import subprocess
import sys
import time
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "hosted"))
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "listing"))

import adjudicator as adj  # noqa: E402
import authorize as az  # noqa: E402
import books as bk  # noqa: E402
import build as listing  # noqa: E402
import cast  # noqa: E402
import endpoint as ep  # noqa: E402
import state  # noqa: E402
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
    (tmp_path / "sparrow" / server.ADJUDICATOR_FILE).write_text(json.dumps(named))
    agent_class = server.seller_agent_class()
    agent = agent_class.__new__(agent_class)
    agent.home, agent.name, agent.party, agent.event = tmp_path, "sparrow", party, lambda line: None
    with pytest.raises(RuntimeError):  # nothing sealed yet (or the file was edited since)
        agent.negotiation()
    az.seal_terms(party, ot.load(server.offer_terms_file("sparrow")))
    b = agent.negotiation()
    assert b.adjudicator == named and b.t.digest == ot.load(server.offer_terms_file("sparrow")).digest
    assert not (tmp_path / "adjudicator").exists()


def _book(tmp_path, seller="sparrow"):
    """A book as the endpoint sees it: ``bind(id, *kinds)`` makes a binding and its wire files, ``thread(...)`` the
    seller's negotiation record."""
    wire_dir, threads = tmp_path / "stage" / "wire" / seller, tmp_path / seller / "b"
    wire_dir.mkdir(parents=True)
    threads.mkdir(parents=True)

    def bind(deal_id, *kinds, key="k1", age=0):
        f = wire_dir / f"{deal_id}.key.bound"
        f.write_text(json.dumps({"key": key}))
        for k in kinds:
            (wire_dir / f"{deal_id}.{k}.json").write_text("{}")
        os.utime(f, (time.time() - age,) * 2)

    def thread(thread_id, offers=(), agreed=""):
        (threads / f"{thread_id}.json").write_text(json.dumps({"thread": thread_id, "offers": {o: {} for o in offers}, "agreed": agreed}))

    return bind, thread


def test_a_negotiation_is_one_deal_for_the_limits_and_an_agreed_one_counts(tmp_path, monkeypatch):
    monkeypatch.setattr(cast, "SCENARIO", "b")
    bind, thread = _book(tmp_path)
    for n in (1, 2):
        bind(f"deal-ask{n}", "ask")
        bind(f"deal-offer{n}")
        bind(f"deal-counter{n}")
        thread(f"deal-ask{n}", offers=[f"deal-offer{n}"], agreed=f"deal-counter{n}" if n == 1 else "")
    now = time.time()
    assert ep.allowance(tmp_path, "sparrow", "k1", now)["remaining"] == ep.MAX_DEALS_PER_KEY_DAY - 2
    assert ep._handled(tmp_path, "sparrow", "deal-counter1") and not ep._handled(tmp_path, "sparrow", "deal-offer2")
    monkeypatch.setattr(ep, "MAX_GUEST_DEALS", 1)
    with pytest.raises(ep.Refused):
        ep._caps(tmp_path, "sparrow", "ask", "deal-ask3", "k2", now)
    ep._caps(tmp_path, "sparrow", "accept", "deal-offer1", "k1", now)  # the accepted deal goes on to its end


def test_an_unanswered_ask_is_dropped_and_an_agreed_or_answered_deal_is_not(tmp_path, monkeypatch):
    monkeypatch.setattr(cast, "SCENARIO", "b")
    bind, thread = _book(tmp_path)
    for name in ("junk", "open", "done"):
        bind(f"deal-{name}", "ask", age=ep.BARE_BINDING_S + 60)
    thread("deal-open", offers=["deal-o1"])
    thread("deal-done", offers=["deal-o2"], agreed="deal-o2")
    ep._prune_bare_bindings(tmp_path, "sparrow", time.time())
    assert set(ep._bindings(tmp_path, "sparrow")) == {"deal-open", "deal-done"}


@pytest.mark.parametrize("kind", ["dispute", "claim", "return"])
def test_what_needs_an_adjudicator_is_refused(monkeypatch, kind):
    monkeypatch.setattr(cast, "SCENARIO", "b")
    with pytest.raises(ep.Refused, match="does not include disputes, warranty claims or returns"):
        ep.HostedEndpoint.put(None, "deal-x", kind, "{}")


@pytest.mark.parametrize("scenario,product_thread,shipped", [("b", "laptop-x1-used", "1 used laptop, battery at 91%"),
                                                             ("b", "dock-usb4", "1 of 1 dock"), ("a", None, flow.FULL_SHIP[1])])
def test_a_hosted_seller_records_the_delivery_of_what_was_sold(monkeypatch, scenario, product_thread, shipped):
    monkeypatch.setattr(flow, "SCENARIO", scenario)
    monkeypatch.setitem(flow.SHIPS_B_PRODUCT, ("sparrow", "laptop-x1-used"), ("delivered:laptop_1_of_1_battery_91", "1 used laptop, battery at 91%"))
    agent = flow.SellerAgent.__new__(flow.SellerAgent)
    agent.hosted, agent.name = True, "sparrow"
    agent.party = type("P", (), {"dir": Path("/nonexistent")})()  # no deal here is marked disputable (#1744)
    agent.b = type("B", (), {"thread_of": staticmethod(lambda d: type("T", (), {"product": product_thread}))})() if product_thread else None
    assert agent.delivery("deal-1")["shipped"] == shipped


def test_the_asks_window_shows_times_and_fingerprints_and_nothing_asked(tmp_path, monkeypatch):
    import server
    bind, _ = _book(tmp_path)
    bind("deal-secretid", "ask", key="key-one")
    bind("deal-offer1", key="key-one")
    (tmp_path / "stage" / "wire" / "sparrow" / "deal-secretid.ask.json").write_text('{"product": "PRIVATE"}')

    store = state.LocalStore(tmp_path / "store")
    store.put("live/sparrow.tar", state.pack(tmp_path, ["stage/wire/sparrow"]), 0)
    before = store.generation("live/sparrow.tar")
    page = server.asks_window("sparrow", store)().decode()
    assert page.count("<td><code>") == 1 and hashlib.sha256(b"key-one").hexdigest()[:16] in page
    assert "PRIVATE" not in page and "secretid" not in page and "key-one" not in page
    assert store.generation("live/sparrow.tar") == before


def test_the_asks_window_of_a_seller_nobody_wrote_to_is_empty(tmp_path, monkeypatch):
    import server
    assert b"No asks yet" in server.asks_window("tallbrook", state.LocalStore(tmp_path / "store"))()


def test_the_asks_window_renders_for_both_shops_with_scenario_bs_real_entries(tmp_path):
    hosted = Path(server.__file__).parent
    code = ("import sys, server, state\n"
            "for s in ('tallbrook', 'sparrow'):\n"
            "    print(server.asks_window(s, state.LocalStore(__import__('pathlib').Path(sys.argv[1])))().decode())\n")
    env = {**os.environ, "ARD_SCENARIO": "b", "PYTHONPATH": os.pathsep.join([str(hosted), str(hosted.parent)])}
    done = subprocess.run([sys.executable, "-c", code, str(tmp_path)], env=env, capture_output=True, text=True, timeout=120)
    assert done.returncode == 0, done.stderr
    assert "Brackwillow Desk Supply" in done.stdout and "Marlowick Refurb" in done.stdout
    names = {s: listing.PUBLIC[s][1].removesuffix(" (fictional ARD demo seller)") for s in server.PUBLIC_NAMES}
    assert names == server.PUBLIC_NAMES


@needs_capsulectl
def test_every_offer_of_a_hosted_seller_says_its_returns_and_warranty_are_recorded_only(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setattr(flow, "SCENARIO", "b")
    monkeypatch.setitem(flow.SELLERS, "sparrow", {**flow.SELLERS["alder"]})
    said = []
    monkeypatch.setattr(sb.SellerB, "_answer", lambda self, th, thread, doc: said.append(doc))
    party = pt.Party(tmp_path, "sparrow").create("node", neutral=True, witness=False)
    (tmp_path / "sparrow" / server.ADJUDICATOR_FILE).write_text(json.dumps(
        {"key_id": "ab" * 32, "rules_digest": adj.rules_digest(), "rules_url": adj.rules_url()}))
    az.seal_terms(party, ot.load(server.offer_terms_file("sparrow")))
    agent_class = server.seller_agent_class()
    agent = agent_class.__new__(agent_class)
    agent.home, agent.name, agent.party, agent.event = tmp_path, "sparrow", party, lambda line: None
    b = agent.negotiation()
    for doc in ({"kind": "offer", "why": {"rows": "r"}}, {"kind": "offer", "why": {"rule": "Returns are free."}},
                {"kind": "decline", "why": {"reason": "price"}}):
        b._answer(None, "t", doc)
    assert said[0]["why"] == {"rows": "r", "rule": server.RECORDED_ONLY}
    assert said[1]["why"]["rule"] == "Returns are free. " + server.RECORDED_ONLY
    assert said[2]["why"] == {"reason": "price"}


def test_a_negotiation_id_takes_no_second_ask(tmp_path, monkeypatch):
    monkeypatch.setattr(cast, "SCENARIO", "b")
    bind, thread = _book(tmp_path)
    bind("deal-ask1", "ask")
    bind("deal-offer1")  # the seller binds each id it makes
    ep._ask_again(tmp_path, "sparrow", "deal-ask1", "{}")  # the same ask again is a retry
    ep._ask_again(tmp_path, "sparrow", "deal-new", "{}")
    for deal_id, content in (("deal-ask1", '{"product": "dock-usb4"}'), ("deal-offer1", "{}")):
        with pytest.raises(ep.Refused):
            ep._ask_again(tmp_path, "sparrow", deal_id, content)


@pytest.mark.parametrize("kind", ["from", "offer"])
def test_a_scenario_b_seller_takes_no_direct_offer(monkeypatch, kind):
    monkeypatch.setattr(cast, "SCENARIO", "b")
    with pytest.raises(ep.Refused):
        ep.HostedEndpoint.put(None, "deal-x", kind, "{}")


def test_an_id_a_counter_holds_takes_no_ask(tmp_path):
    bind, _ = _book(tmp_path)
    bind("deal-counter1", "counter")
    with pytest.raises(ep.Refused):
        ep._ask_again(tmp_path, "sparrow", "deal-counter1", "{}")


def test_no_ask_is_taken_that_could_agree_past_the_books_limit(tmp_path, monkeypatch):
    monkeypatch.setattr(cast, "SCENARIO", "b")
    monkeypatch.setattr(ep, "MAX_GUEST_DEALS", 2)
    bind, thread = _book(tmp_path)
    bind("deal-signed", "ask", age=ep.DAY_S + 60)
    thread("deal-signed", offers=["deal-o1"], agreed="deal-o1")
    bind("deal-open", "ask", age=ep.BARE_BINDING_S + 60)
    thread("deal-open", offers=["deal-o2"])
    now = time.time()
    with pytest.raises(ep.Refused):  # one signed and one still open: a third could be agreed past the limit
        ep._caps(tmp_path, "sparrow", "ask", "deal-new", "k2", now)
    for kind in ("counter", "accept"):  # what was counted at its ask goes on to its end
        ep._caps(tmp_path, "sparrow", kind, "deal-o2", "k1", now)
    assert ep.allowance(tmp_path, "sparrow", "k2", now)["refusal"]
    later = now + ep.DAY_S  # the open one expires and leaves room; the signed one never does
    ep._caps(tmp_path, "sparrow", "ask", "deal-new", "k2", later)
    assert set(ep._bindings(tmp_path, "sparrow")) == {"deal-signed"}


def test_a_declined_counter_keeps_its_answer_as_long_as_its_negotiation(tmp_path, monkeypatch):
    monkeypatch.setattr(cast, "SCENARIO", "b")
    bind, thread = _book(tmp_path)
    bind("deal-ask1", "ask", age=ep.BARE_BINDING_S + 60)
    bind("deal-o1", age=ep.BARE_BINDING_S + 60)
    bind("deal-counter1", age=ep.BARE_BINDING_S + 60)
    thread("deal-ask1", offers=["deal-o1"])
    out = tmp_path / "stage" / "outbox" / "sparrow" / "guest"
    out.mkdir(parents=True)
    (out / "deal-counter1.answer.json").write_text(json.dumps({"kind": "decline", "stands": {"deal_id": "deal-o1"}}))
    ep._prune_bare_bindings(tmp_path, "sparrow", time.time())
    assert set(ep._bindings(tmp_path, "sparrow")) == {"deal-ask1", "deal-o1", "deal-counter1"}
    ep._prune_bare_bindings(tmp_path, "sparrow", time.time() + ep.DAY_S)  # and none of it for longer
    ep._prune_bare_bindings(tmp_path, "sparrow", time.time() + ep.DAY_S)
    assert not ep._bindings(tmp_path, "sparrow") and not list(out.iterdir())


def test_an_expired_negotiation_leaves_nothing_that_stops_the_same_ask(tmp_path, monkeypatch):
    monkeypatch.setattr(cast, "SCENARIO", "b")
    bind, thread = _book(tmp_path)
    bind("deal-old", "ask", age=ep.DAY_S + 60)
    thread("deal-old", offers=["deal-o1"])
    for d in ("deal", "handled"):
        (tmp_path / "sparrow" / "b" / d).mkdir()
    (tmp_path / "sparrow" / "b" / "handled" / "deal-old.ask.abc").touch()
    out = tmp_path / "stage" / "outbox" / "sparrow" / "guest"
    out.mkdir(parents=True)
    (out / "deal-old.answer.json").write_text("{}")
    ep._prune_bare_bindings(tmp_path, "sparrow", time.time())
    assert not list((tmp_path / "sparrow" / "b").glob("*.json")) and not list((tmp_path / "sparrow" / "b" / "handled").iterdir())
    assert not list(out.iterdir()) and not ep._bindings(tmp_path, "sparrow")
    ep._ask_again(tmp_path, "sparrow", "deal-old", "{}")


def test_the_scenario_b_sellers_are_listed_under_their_public_names():
    import build
    own = {"x-demo-offer": {"item": "Used business laptop", "price_msat": 8490, "currency": "msat"}}
    e = build.public_entry("sparrow", own, b"{}", "https://demo.example.ai", "demo.example.ai")
    assert e["identifier"] == "urn:air:demo.example.ai:refurb:marlowick" and "used laptops" in e["description"]
    assert "sparrow" not in json.dumps(e).lower() and "badge" not in json.dumps(e).lower()


@pytest.mark.parametrize("scenario,currency", [("b", "USD"), ("a", "BTC")])
def test_the_hosted_scenario_b_sellers_count_in_dollars(scenario, currency):
    env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"} | {"ARD_SCENARIO": scenario}
    root = Path(__file__).resolve().parents[1]
    out = subprocess.run([sys.executable, "-c", "import sys; sys.path.insert(0, 'hosted'); import server, party; print(party.CURRENCY)"],
                         cwd=root, env=env, capture_output=True, text=True, check=True)
    assert out.stdout.strip() == currency


@pytest.mark.parametrize("scenario,rail,want", [("a", None, "USD"), ("a", "ucp", "USD"), ("b", None, "USD"),
                                                ("a", "fake", "the hosted sellers take US dollars only"),
                                                ("a", "lightning", "the hosted sellers take US dollars only")])
def test_the_hosted_program_counts_in_dollars_and_refuses_another_rail(scenario, rail, want):
    """evidencebook#2133: started as the image starts it (``python hosted/server.py``), with no variable to set for a seed or a serve."""
    env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"} | {"ARD_SCENARIO": scenario} | ({"ARD_RAIL": rail} if rail else {})
    probe = ("import runpy, sys; sys.argv = ['hosted/server.py']\n"
             "try:\n    runpy.run_path('hosted/server.py', run_name='__main__')\nexcept SystemExit as e:\n    print(e)\n"
             "if 'state' in sys.modules:\n    import party\n    print(party.CURRENCY)")  # the program got past its rail check
    out = subprocess.run([sys.executable, "-c", probe], cwd=Path(__file__).resolve().parents[1], env=env, capture_output=True,
                         text=True, check=True, timeout=120)
    assert want in out.stdout.splitlines()[-1], out.stdout
