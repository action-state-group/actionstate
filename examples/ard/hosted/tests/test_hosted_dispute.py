# SPDX-License-Identifier: Apache-2.0
"""A dispute with a seller on another host (evidencebook#1744): off unless ARD_ADJUDICATOR_URL is set, and then only for
a deal whose signed agreement names the adjudicator at that address."""
import json
import os
import time

import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

pytest.importorskip("mcp")
if not os.environ.get("ARD_EVIDENCEBOOK"):
    pytest.skip("ARD_EVIDENCEBOOK names the evidencebook checkout the demo imports", allow_module_level=True)

import adjudicator as adj  # noqa: E402
import buyer  # noqa: E402
import flow  # noqa: E402
import httpsig  # noqa: E402
import link  # noqa: E402
import seller_mcp  # noqa: E402
import server  # noqa: E402
import wire  # noqa: E402
from party import Refused  # noqa: E402
from test_endpoint import FROM, home_of, make  # noqa: E402
from test_books import K1  # noqa: E402

URL = "https://judge.example/mcp"
DEAL = "deal-" + "ab" * 8
KEYS = {n: Ed25519PrivateKey.from_private_bytes(bytes([i]) * 32) for i, n in enumerate(["maya", "kestrel", "eve"], 1)}
IDS = {n: httpsig.key_id_of(k) for n, k in KEYS.items()}
NAMED = {"key_id": "a" * 64, "rules_url": "https://judge.example/adjudicator/rules"}


@pytest.fixture(autouse=True)
def _env(monkeypatch):
    monkeypatch.delenv(adj.ENV_URL, raising=False)
    monkeypatch.setattr(adj, "ENABLED", True)  # as demo.py run --hosted and server.py serve do
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")


def test_the_address_is_unset_by_default(monkeypatch):
    assert adj.public_url() is None and adj.agreed_here(NAMED) == ""
    assert adj.rules_url().startswith("http://127.0.0.1:")


@pytest.mark.parametrize("url", ["http://judge.example/mcp", "https://judge.example:8443/mcp", "https://judge.example/",
                                 "https://a@judge.example/mcp", "judge.example"])
def test_a_malformed_address_is_refused(monkeypatch, url):
    monkeypatch.setenv(adj.ENV_URL, url)
    with pytest.raises(ValueError):
        adj.public_url()


def test_only_an_agreement_naming_the_configured_address_counts(monkeypatch):
    monkeypatch.setenv(adj.ENV_URL, URL)
    assert adj.rules_url() == NAMED["rules_url"]
    assert adj.agreed_here(NAMED) == NAMED["key_id"]
    for other in ("https://other.example/adjudicator/rules", "https://judge.example/rules", ""):
        assert adj.agreed_here({**NAMED, "rules_url": other}) == ""
    assert adj.agreed_here(None) == ""


def test_a_hosted_seller_refuses_a_dispute_with_no_address(tmp_path):
    e, _ = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    with pytest.raises(Refused, match="does not include disputes"):
        e.put("deal-00000001", "dispute", "{}", K1)


def test_a_hosted_seller_takes_a_dispute_only_of_a_deal_it_marked(tmp_path, monkeypatch):
    monkeypatch.setenv(adj.ENV_URL, URL)
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    with pytest.raises(Refused, match="does not include disputes"):  # its agreement names another adjudicator
        e.put("deal-00000001", "dispute", "{}", K1)
    e.files("maya", K1)  # the book is loaded again: a refused request drops it
    handled = home_of(p) / "alder" / "handled"
    handled.mkdir(parents=True, exist_ok=True)
    (handled / "deal-00000001.disputable").write_text(adj.mark_for(NAMED))
    monkeypatch.setenv(adj.ENV_URL, "https://other.example/mcp")  # the seller's address changed since the agreement
    with pytest.raises(Refused, match="does not include disputes"):
        e.put("deal-00000001", "dispute", "{}", K1)
    monkeypatch.setenv(adj.ENV_URL, URL)
    e.files("maya", K1)
    (home_of(p) / "alder" / "handled").mkdir(parents=True, exist_ok=True)
    (home_of(p) / "alder" / "handled" / "deal-00000001.disputable").write_text(adj.mark_for(NAMED))
    assert e.put("deal-00000001", "dispute", "{}", K1) == "stored"


def test_a_hosted_seller_still_refuses_a_claim_with_an_address(tmp_path, monkeypatch):
    monkeypatch.setenv(adj.ENV_URL, URL)
    e, _ = make(tmp_path)
    with pytest.raises(Refused):
        e.put("deal-00000001", "claim", "{}", K1)


def _adjudicator(tmp_path):
    for name in ("maya", "eve"):
        link.register(tmp_path, name, IDS[name])
    adj.name_parties(tmp_path, DEAL, "maya", "kestrel", IDS["maya"], IDS["kestrel"])
    return seller_mcp.AdjudicatorEndpoint(tmp_path, lambda: link.registered(tmp_path), public_hosts=("judge.example",)).start()


def test_the_public_adjudicator_judges_each_call_by_the_deals_two_keys(tmp_path):
    e = _adjudicator(tmp_path)
    try:
        def client(name):
            return link.SellerLink(tmp_path / name, name, lambda s: e.url, private=KEYS[name])

        maya, kestrel, eve = client("maya"), client("kestrel"), client("eve")
        put = lambda c, kind: c.put("adjudicator", DEAL, kind, b"{}")  # noqa: E731
        assert put(maya, "dispute") and put(kestrel, "answer-seller")
        with pytest.raises(Refused):  # not over the network, even from the buyer
            put(maya, "parties")
        with pytest.raises(Refused):
            put(eve, "answer-seller")
        with pytest.raises(Refused, match="only the deal's buyer"):  # the seller cannot replace the dispute
            kestrel.put("adjudicator", DEAL, "dispute", b'{"x": 1}')
        with pytest.raises(Refused, match="only the deal's buyer"):  # nor the buyer, once
            maya.put("adjudicator", DEAL, "dispute", b'{"x": 1}')
        wire.hand_json(tmp_path, "adjudicator", "kestrel", DEAL, "basis", {"row": "delivered"})
        assert [f["deal_id"] for f in json.loads(e.files("kestrel", IDS["kestrel"]))] == [DEAL]
        # the same name under another key (a re-registration) reads nothing of this deal
        link.register(tmp_path, "kestrel", "f" * 64)
        assert json.loads(e.files("kestrel", "f" * 64)) == []
        with pytest.raises(Refused):
            e.get(DEAL, "basis", "kestrel", "f" * 64)
    finally:
        e.close()


class Party:
    def __init__(self, tmp_path):
        self.dir = tmp_path / "kestrel"
        self.calls = []

    def run(self, *args):
        self.calls.append(args)
        return {"outcome": "refused"}


@pytest.mark.parametrize("key, correlation", [("", DEAL), ("a" * 64, "deal-" + "cd" * 8)])
def test_a_hosted_seller_answers_no_foreign_request(tmp_path, monkeypatch, key, correlation):
    monkeypatch.setattr(link, "from_adjudicator", lambda me: None)
    wire.send_json(tmp_path, "kestrel", DEAL, "adjrequest", {"subject": {"correlation": correlation}})
    p = Party(tmp_path)
    assert adj.answer_requests(tmp_path, p, "kestrel", "seller", lambda line: None, lambda d: key) == []
    assert not p.calls and not p.dir.exists()


def test_the_buyer_refuses_a_hosted_dispute_with_no_address(tmp_path, monkeypatch):
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    deal = buyer.Deal(DEAL, "kestrel", IDS["kestrel"], 1000, "offer")
    with pytest.raises(Refused):
        buyer.dispute(tmp_path, None, deal)


def test_the_buyer_names_the_parties_itself_and_sends_only_the_dispute(tmp_path, monkeypatch):
    monkeypatch.setenv(adj.ENV_URL, URL)
    sent = []
    monkeypatch.setattr(link, "batch_to_adjudicator", lambda home, me, deal, files: sent.extend(k for k, _ in files) or True)
    f = tmp_path / "dispute.json"
    f.write_text("{}")
    adj.name_parties(tmp_path, DEAL, "maya", "kestrel", IDS["maya"], IDS["kestrel"])
    adj.send_dispute(tmp_path, f, DEAL, "maya", "kestrel")
    assert sent == ["dispute"]
    assert link.registered(tmp_path)["kestrel"] == IDS["kestrel"]


@pytest.mark.parametrize("marked, shipped", [(False, "200 of 200 badges"), (True, "150 of 200 badges")])
def test_a_hosted_seller_ships_short_only_on_a_disputable_deal(tmp_path, monkeypatch, marked, shipped):
    agent = object.__new__(flow.SellerAgent)
    agent.hosted, agent.name, agent.b, agent.party = True, "kestrel", None, Party(tmp_path)
    if marked:
        (agent.party.dir / "handled").mkdir(parents=True)
        monkeypatch.setenv(adj.ENV_URL, URL)
        (agent.party.dir / "handled" / f"{DEAL}.disputable").write_text(adj.mark_for(NAMED))
    assert agent.delivery(DEAL)["shipped"] == shipped


def test_the_timer_runs_a_round_only_while_a_dispute_is_recent(tmp_path):
    handled = tmp_path / "books" / "shared" / "alder" / "handled"
    handled.mkdir(parents=True)
    served, ticks = [], iter(range(2))

    class Provider:
        def serve(self, key, binding, work):
            served.append(binding)

    def wait(seconds):
        n = next(ticks, None)
        if n is None:
            raise KeyboardInterrupt
        if n == 1:
            (handled / f"{DEAL}.dispute").write_text(repr(time.time()))

    with pytest.raises(KeyboardInterrupt):
        server.dispute_timer(Provider(), tmp_path, wait)
    assert served == [False, False]  # the round at start, then the one for the open dispute
    assert not server.open_dispute(tmp_path, time.time() + 10_000)


def test_the_first_screen_says_where_the_adjudicator_is(monkeypatch):
    import screens

    def text():
        return " ".join(screens.discovery_lines("dns-aid", "kit.test", ["TXT _index._agents.kit.test"], [], "", "", hosted=["kestrel"]))

    assert "There is no adjudicator in this run" in text()
    monkeypatch.setenv(adj.ENV_URL, URL)
    assert "reached at judge.example" in text() and "no adjudicator" not in text()


def test_only_an_enabled_process_reads_the_address(monkeypatch):
    monkeypatch.setenv(adj.ENV_URL, URL)
    monkeypatch.setattr(adj, "ENABLED", False)  # the local demo and the desktop window
    assert adj.public_url() is None and adj.rules_url().startswith("http://127.0.0.1:")


@pytest.mark.parametrize("kept, expect", [(False, ""), (True, NAMED["key_id"])])
def test_a_hosted_sellers_books_move_only_once_the_dispute_is_kept(tmp_path, monkeypatch, kept, expect):
    monkeypatch.setenv(adj.ENV_URL, URL)
    agent = object.__new__(flow.SellerAgent)
    agent.hosted, agent.party = True, Party(tmp_path)
    handled = agent.party.dir / "handled"
    handled.mkdir(parents=True)
    (handled / f"{DEAL}.disputable").write_text(adj.mark_for(NAMED))
    assert not agent._awaiting()  # no dispute: the adjudicator is not asked at all
    if kept:
        (handled / f"{DEAL}.dispute").write_text(repr(time.time()))
    assert agent.disputed(DEAL) == expect and agent._awaiting() is kept


def test_a_record_file_states_its_type_and_deal_before_it_is_kept(tmp_path):
    f = tmp_path / "r.json"
    block = {"record_type": "ruling", "deal_id": DEAL}
    for member in ("payload", "agent_input"):
        f.write_text(json.dumps({"record": {member: {"x-deal-v1": block, "body": {}}}}))
        assert adj.record_of(f) == ("ruling", DEAL)
    f.write_text("[]")
    assert adj.record_of(f) == ("", "")


def test_what_was_queued_for_another_address_is_dropped(tmp_path):
    lk = link.SellerLink(tmp_path, "kestrel", lambda s: None)
    lk.forget_other_address("adjudicator", URL)
    queued = lk._queue("adjudicator") / "0.deal.answer-seller.json"
    queued.parent.mkdir(parents=True)
    queued.write_text("{}")
    lk.forget_other_address("adjudicator", URL)
    assert queued.exists()
    lk.forget_other_address("adjudicator", "https://other.example/mcp")
    assert not queued.exists()


def test_a_spent_share_of_time_calls_nothing_more(tmp_path, monkeypatch):
    monkeypatch.setattr(link, "_run", lambda *a, **k: pytest.fail("called"))
    lk = link.SellerLink(tmp_path, "kestrel", lambda s: URL)
    lk.until = time.monotonic() - 1
    assert lk.sync("adjudicator") == 0


def test_the_demo_reads_a_cards_count_and_time(tmp_path, monkeypatch):
    import demo

    card = {"disputes": {"received": {"by_outcome": {"against": 2}}}}
    bundle = {"records": [{"capsule_id": "c", "key_id": "k"}], "disclosures": {"c": {"agent_input": card}},
              "extensions": {"x-standard-history/v0": {"as_of": {"anchor": "a", "anchor_time": "2026-12-24T19:24:00Z"}}}}
    monkeypatch.setattr(demo.link, "ard_get", lambda me, seller, path: json.dumps(bundle).encode())

    class Maya:
        def write(self, name, content):
            (tmp_path / name).write_text(json.dumps(content))
            return tmp_path / name

    script = type("S", (), {"maya": Maya()})()
    assert demo.Script.card_counts(script, "kestrel") == (2, adj.epoch("2026-12-24T19:24:00Z"))
