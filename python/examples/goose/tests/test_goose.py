# SPDX-License-Identifier: Apache-2.0
"""The Goose loop reference on capsulectl: one scripted run of two nodes over MCP stdio (each a real
``capsulectl-deal`` profile), whose files are then checked by Go (``capsulectl-deal verify``, ``goose-capsule``)
and by the loop's own commitment checker; and the refusals a tool makes before it seals anything.

``GOOSE_CAPSULECTL_DEAL`` and ``GOOSE_CAPSULE_ENGINE`` name the binaries (every test skips without them);
``GOOSE_GO_CHECK=1`` runs Go's check of the model-call Capsule (``go -C test/interop run ./goose-capsule``) and
``GOOSE_LOOP_SCRIPTS`` is the loop checkout's ``scripts/`` (the commitment checker); each skips when unset."""
from __future__ import annotations

import asyncio
import base64
import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest
from conftest import needs_binaries
from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

import commitment as cm
import goose_node as gn
from ctl import Ctl, Refused

pytestmark = needs_binaries
HERE = Path(__file__).resolve().parents[1]
ROOT = HERE.parents[2]
LOOP = os.environ.get("GOOSE_LOOP_SCRIPTS")
GO = os.environ.get("GOOSE_GO_CHECK")


@pytest.fixture(scope="module")
def run(tmp_path_factory):
    """The scripted run (about six minutes: the cards rest on a cadence tick, due every five)."""
    out = tmp_path_factory.mktemp("goose-run")
    done = subprocess.run([sys.executable, str(HERE / "scripted_run.py"), str(out)], capture_output=True, text=True,
                          timeout=1500)
    assert done.returncode == 0, done.stdout[-3000:] + done.stderr[-3000:]
    return out


def verify_bundle(file: Path) -> dict:
    """Go's offline check of an Evidence Bundle (``capsulectl-deal verify --bundle``), from the file alone: it
    names no profile, so it reads none."""
    done = subprocess.run([os.environ.get("GOOSE_CAPSULECTL_DEAL", "capsulectl-deal"), "verify", "--bundle", str(file)],
                          capture_output=True, text=True)
    assert done.returncode == 0, done.stdout + done.stderr
    return json.loads(done.stdout)


@pytest.mark.parametrize("name", ["buyer-card.json", "seller-card.json", "buyer-report.json", "seller-report.json",
                                  "buyer-opening-bundle.json", "buyer-model-call-bundle.json"])
def test_go_verifies_each_bundle_the_run_wrote(run, name):
    assert verify_bundle(run / name)["verdict"] == "VALID"


def test_the_run_wrote_the_files_of_the_exchange(run):
    for name in ("offer", "seller-agreement", "buyer-agreement", "buyer-leg", "seller-leg", "seller-delivery",
                 "buyer-statement", "seller-statement", "buyer-history-card", "seller-history-card"):
        assert (run / f"{name}.json").stat().st_size > 0, name
    assert json.loads((run / "buyer-history-card.json").read_text())["reply"]["anchor"]["digest"]


def _cards(value):
    """Every standard_history card object in a bundle, whether inline, as JSON text or as base64url JSON."""
    import base64
    if isinstance(value, dict):
        if str(value.get("derivation", "")).startswith("standard_history/") and "bands" in value:
            yield value
        for v in value.values():
            yield from _cards(v)
    elif isinstance(value, list):
        for v in value:
            yield from _cards(v)
    elif isinstance(value, str) and len(value) > 20:
        for decode in (lambda t: t, lambda t: base64.urlsafe_b64decode(t + "=" * (-len(t) % 4)).decode()):
            try:
                yield from _cards(json.loads(decode(value)))
                return
            except Exception:
                continue


@pytest.mark.parametrize("node", ["buyer", "seller"])
def test_a_goose_deal_counts_with_a_value_band_on_the_card(run, node):
    """The offer carries the agreed price in its terms, which the card's value band reads (evidencebook#888): the
    run's deal of 50 USD minor units is in a band, not counted as unpriced."""
    cards = list(_cards(json.loads((run / f"{node}-card.json").read_text())))
    assert cards, "the bundle carries the card"
    assert any(card["bands"] for card in cards), cards
    assert json.loads((run / "offer.json").read_text())["agent_input"]["body"]["terms"]["price_minor"] == 50


@pytest.mark.parametrize("node", ["buyer", "seller"])
def test_a_finished_deal_read_by_a_new_process_has_its_amount_and_a_passed_payment_check(run, node):
    """What ``loop_probe`` shows after a restart (evidencebook#1463). The deal is ``open``, not settled: both sides
    said each row was met, and a row stays ``agreed_so_far`` until its contest window (SETTLE_WITHIN) ends."""
    ctl = Ctl(run / node, f"goose-{node}")  # the node's own home, as its tools read it
    deal = ctl.run
    listed = deal("list", "--json")
    entry, = listed if isinstance(listed, list) else listed["deals"]
    assert entry["summary"]["amount"] == {"amount_minor": 50, "currency": "USD", "basis": "offer_terms"}
    assert "payment_rows" not in entry, "listed only for an offer without exactly one payment row"
    assert "$0.50 in the offer" in entry["summary"]["text"]
    assert entry["state"] == "open"
    paid = next(r for r in entry["open_rows"] if r["id"] == "paid_as_agreed")
    assert (entry["open_start"], paid["status"]) == ("started", "agreed_so_far") and paid["window_end"]
    report = deal("report", "--deal", entry["deal_id"], "--read-only")["report"]
    row = next(r for r in report["rows"] if r["id"] == "paid_as_agreed")
    assert (row["check"], row["status"], row["value"]) == ("passed", "agreed_so_far", "met")


@pytest.mark.skipif(not GO, reason="GOOSE_GO_CHECK is not set")
def test_go_accepts_the_model_call_capsule(run):
    done = subprocess.run(["go", "-C", "test/interop", "run", "./goose-capsule", str(run / "buyer-model-call.json")],
                          cwd=ROOT, capture_output=True, text=True)
    assert done.returncode == 0, done.stderr
    assert json.loads(done.stdout)["effect_attestation"] == "runtime_claimed"


@pytest.mark.skipif(not LOOP, reason="GOOSE_LOOP_SCRIPTS (the loop's scripts/) is not set")
def test_the_loops_checker_accepts_each_nodes_commitment(run):
    done = subprocess.run([sys.executable, str(Path(LOOP) / "check_commitment.py"), str(run / "commitments")],
                          capture_output=True, text=True, env={**os.environ, "PYTHONPATH": LOOP})
    assert done.returncode == 0, done.stdout + done.stderr
    assert "2 commitments ok" in done.stdout


@pytest.mark.skipif(not LOOP, reason="GOOSE_LOOP_SCRIPTS (the loop's scripts/) is not set")
@pytest.mark.parametrize("name, expected", [("extra", "count"), ("tampered", "signature")])
def test_the_loops_checker_refuses_an_extra_member_and_a_tampered_commitment(run, tmp_path, name, expected):
    """Each case is a complete commitment and policy that differs in one thing, so only that can be what refuses it."""
    key = (run / "buyer.key").read_text()
    doc = json.loads((run / "commitments" / f"{key}.json").read_text())
    n = gn.Node.open(run / "buyer", operator="goose-buyer")
    try:
        if name == "extra":
            doc["count"] = 3
            doc = cm._signed(n, doc)  # signed by the node's own key: only the extra member is wrong
        else:
            doc["answers_within"] = "PT1H"  # changed after it was signed
    finally:
        n.close()
    out = tmp_path / name
    (out / "policies").mkdir(parents=True)
    (out / f"{key}.json").write_text(json.dumps(doc))
    (out / "policies" / f"{key}.json").write_bytes((run / "commitments" / "policies" / f"{key}.json").read_bytes())
    done = subprocess.run([sys.executable, str(Path(LOOP) / "check_commitment.py"), str(out)],
                          capture_output=True, text=True, env={**os.environ, "PYTHONPATH": LOOP})
    assert done.returncode != 0 and expected in done.stdout + done.stderr, done.stdout + done.stderr


# -- refusals: a tool that refuses seals nothing -----------------------------------------------


@pytest.fixture
def node(tmp_path):
    n = gn.Node.open(tmp_path / "node", operator="goose-test")
    n.note(gn.JOINED, {"operator": n.operator, "key_id": n.key_id}, once="key_id")
    yield n
    n.close()


def test_two_tool_calls_never_share_a_scratch_file_and_none_is_left(node):
    first = node.note(gn.ADMITTED, {"peer": "c" * 64, "decision": "GO"}, once="peer")
    second = node.note(gn.ADMITTED, {"peer": "d" * 64, "decision": "NO"}, once="peer")
    assert first["record_id"] != second["record_id"]
    assert node._file("a", "x") != node._file("a", "x")
    node.seal_model_call("rehearsal", "m", "one", "one")
    node.seal_model_call("rehearsal", "m", "two", "two")  # the second call's output file is its own
    assert not list(node._tmp.glob("out-*")), "a verb's output is read and removed"


def test_a_note_with_the_same_identifying_member_is_found_not_sealed_again(node):
    first = node.note(gn.ADMITTED, {"peer": "a" * 64, "decision": "GO"}, once="peer")
    again = node.note(gn.ADMITTED, {"peer": "a" * 64, "decision": "GO"}, once="peer")
    assert again["record_id"] == first["record_id"]
    assert [r["record_id"] for r in node.notes(gn.ADMITTED)] == [first["record_id"]]


def test_a_deal_needs_a_sealed_go_on_the_peer(node, tmp_path):
    with pytest.raises(Refused, match="loop_admit first"):
        node.open_deal("b" * 64, "item", 50, "USD", "lightning", "buy", False, str(tmp_path / "offer.json"))
    node.note(gn.ADMITTED, {"peer": "b" * 64, "decision": "NO", "reason": "no"}, once="peer")
    with pytest.raises(Refused, match="is NO: no deal"):
        node.open_deal("b" * 64, "item", 50, "USD", "lightning", "buy", False, str(tmp_path / "offer.json"))
    assert not (tmp_path / "offer.json").exists()
    assert node.notes(gn.DEAL_CONTEXT) == [], "nothing was sealed"


def test_an_offer_carries_its_price_in_its_terms_and_a_mismatched_one_is_refused(pair):
    """The card's value band reads terms.price_minor (evidencebook#888): the node's offer carries it, equal to the
    payment row's amount, and the seller refuses an offer whose two differ before it keeps or seals anything."""
    buyer, seller, deal, offer, tmp = pair
    sent = json.loads(offer.read_text())
    body = sent["agent_input"]["body"]
    assert body["terms"]["price_minor"] == body["terms_rows"]["rows"][0]["owed"]["amount_minor"] == 50
    body["terms"]["price_minor"] = 49
    altered = tmp / "altered.json"
    altered.write_text(json.dumps(sent))
    with pytest.raises(Refused, match="price_minor"):
        seller.respond(str(altered), "sell tokens", str(tmp / "s.json"))
    assert not (tmp / "s.json").exists()


def test_a_price_the_pack_does_not_admit_is_refused_with_the_engines_verdict(node, tmp_path):
    node.note(gn.ADMITTED, {"peer": "b" * 64, "decision": "GO"}, once="peer")
    with pytest.raises(Refused, match="no deal"):
        node.open_deal("b" * 64, "item", 50000, "USD", "lightning", "buy", False, str(tmp_path / "offer.json"))


def test_the_engine_asks_for_one_history_card_2_where_the_pack_needs_a_card(node):
    """Five dollars is T1, where the pack needs the peer's card and nothing was read: the engine's one ask is
    ``history_card/2`` (evidencebook#996: the pack asked ``history_card/1`` before)."""
    node.note(gn.ADMITTED, {"peer": "b" * 64, "decision": "GO"}, once="peer")
    decision = node._decision("b" * 64, {"price_minor": 500, "currency": "USD"})
    assert decision["verdict"] == "ASK"
    assert [(a["row"], a["derivation"]) for a in decision["asks"]] == [("card-verified", "history_card/2")]


def test_a_file_that_is_not_an_offer_is_refused_on_receive(node, tmp_path):
    bad = tmp_path / "bad.json"
    bad.write_text('{"not": "an offer"}')
    with pytest.raises(Refused):
        node.respond(str(bad), "sell", str(tmp_path / "agreement.json"))


def test_a_model_call_is_sealed_with_its_provider_and_its_capsule_is_signed_by_the_node(node):
    record, capsule = node.seal_model_call("rehearsal", "m", "the prompt", "the completion")
    assert capsule["key_id"] == node.key_id and capsule["model_attestation"]["model_id"] == "m"
    assert [r["record_id"] for r in node.notes(gn.MODEL_CALL)] == [record["record_id"]]


def test_the_commitment_staples_the_profiles_card_and_carries_no_count(node):
    doc, _ = cm.build(node, "")
    assert doc["history_cards"][0]["derivation"] == "history_card/2"
    assert not any("count" in k for k in doc)


def test_what_the_checker_would_refuse_is_refused_before_signing(node):
    for node_id, settings in (("nothex", cm.Settings()), (node.key_id, cm.Settings(answers_within="24h")),
                              (node.key_id, cm.Settings(bindings=("Bad Name",)))):
        with pytest.raises(Refused):
            cm.build(node, node_id, settings)


def test_registering_a_card_without_a_service_sends_nothing(node, monkeypatch, tmp_path):
    import loop_server as ls
    monkeypatch.delenv("GOOSE_CARD_SERVICE", raising=False)
    monkeypatch.setattr(ls, "_node", node)
    out = json.loads(ls.loop_register_card(str(tmp_path / "statement.json")))
    assert out["ok"] is False and "opt-in" in out["error"]
    assert "GOOSE_CARD_SERVICE=<path to a service file> to this extension's args" in out["error"]
    # evidencebook#2430: the refusal is also the R1 object
    assert out["spec_version"] == "capsule-cli-result/v1" and out["error_class"] == "refused" and out["retryable"] is False
    assert not (tmp_path / "statement.json").exists()


@pytest.fixture
def pair(tmp_path):
    buyer, seller = (gn.Node.open(tmp_path / n, operator=f"goose-{n}") for n in ("buyer", "seller"))
    buyer.note(gn.ADMITTED, {"peer": seller.key_id, "decision": "GO"}, once="peer")
    seller.note(gn.ADMITTED, {"peer": buyer.key_id, "decision": "GO"}, once="peer")
    offer = tmp_path / "offer.json"
    opened = buyer.open_deal(seller.key_id, "tokens", 50, "USD", "lightning", "buy tokens", False, str(offer))
    yield buyer, seller, opened["deal_id"], offer, tmp_path
    buyer.close()
    seller.close()


def test_a_retried_agree_reuses_the_decision_and_the_intent_it_sealed(pair):
    buyer, seller, deal, offer, tmp = pair
    seller.respond(str(offer), "sell tokens", str(tmp / "s.json"))
    with pytest.raises(Refused):  # the seller's agreement is not kept yet: nothing may be stuck by this
        buyer.agree(deal, str(tmp / "b.json"))
    buyer.receive(str(tmp / "s.json"))
    assert buyer.agree(deal, str(tmp / "b.json"))["agreement"]
    assert len(buyer.notes(gn.DEAL_INTENT)) == 1, "the intent was sealed once"
    assert buyer.agree(deal, str(tmp / "b2.json"))["agreement"], "agreeing again rewrites the same agreement"
    seller.respond(str(offer), "sell tokens", str(tmp / "s2.json"))  # a retry of the seller's answer


def test_the_users_words_are_in_no_record_the_deal_bundle_discloses(pair):
    buyer, seller, deal, offer, tmp = pair
    bundle = tmp / "bundle.json"
    buyer.bundle(gn.NODE_BOOK, buyer.context(deal)["record_id"], str(bundle), disclose=True)
    assert "buy tokens" not in bundle.read_text()
    assert json.loads(bundle.read_text())["disclosures"], "the context and the decision it cites are disclosed"


DEAL_NOTES = (gn.DEAL_WORDS, gn.DEAL_CONTEXT, gn.DEAL_ADMIT, gn.DEAL_INTENT)


def test_no_note_about_a_deal_names_it_in_a_correlation_member(pair):
    """A request for ``{"correlation": <deal id>}`` resolves by a record's ``subject_ref`` and ``correlation``, so the
    sealed header of a note about a deal carries the id in neither (evidencebook#1546)."""
    buyer, seller, deal, offer, tmp = pair
    seller.respond(str(offer), "sell tokens", str(tmp / "s.json"))
    buyer.receive(str(tmp / "s.json"))
    buyer.agree(deal, str(tmp / "b.json"))
    records = buyer.notes()
    assert {r["record_type"] for r in records} >= set(DEAL_NOTES)
    for i, record in enumerate(records):
        out = tmp / f"note-{i}.json"
        buyer.bundle(gn.NODE_BOOK, record["record_id"], str(out), disclose=True)
        # the header as sealed: `node records` does not print `correlation`
        header = json.loads(out.read_text())["disclosures"][record["record_id"]]["agent_input"]
        assert header["record_type"] == record["record_type"]
        assert deal not in json.dumps([header.get("subject_ref"), header.get("correlation")]), record["record_type"]
    for kind in DEAL_NOTES:
        first, = buyer.notes(kind)
        assert first["statement"]["deal_id"] == deal
        assert buyer.note(kind, first["statement"], once="deal_id")["record_id"] == first["record_id"]


def test_a_book_whose_deal_notes_name_the_deal_in_subject_ref_is_still_read(tmp_path):
    """Notes sealed before evidencebook#1546 keep the deal id in ``subject_ref``: the node finds them by their
    statement, and a retry seals no second one."""
    deal, peer = "deal-0123456789abcdef", "a" * 64
    terms = {"item": "tokens", "price_minor": 50, "currency": "USD", "refundable": False}
    old = {gn.DEAL_WORDS: {"deal_id": deal, "asked": "buy tokens"},
           gn.DEAL_CONTEXT: {"deal_id": deal, "role": "buyer", "peer": peer, **terms, "rail": "lightning",
                             "offer": "b" * 64},
           gn.DEAL_ADMIT: {"deal_id": deal, "admit": "c" * 64},
           gn.DEAL_INTENT: {"deal_id": deal, "intent": "d" * 64}}
    with gn.Node.open(tmp_path / "node", operator="goose-test") as before:
        admission = before.note(gn.ADMITTED, {"peer": peer, "decision": "GO"}, once="peer")["record_id"]
        sealed = {kind: before.note(kind, statement, once="deal_id", subject_ref=deal)
                  for kind, statement in old.items()}
    assert [r["subject_ref"] for r in sealed.values()] == [deal] * len(DEAL_NOTES)
    with gn.Node.open(tmp_path / "node", operator="goose-test") as node:
        count = len(node.notes())
        context = node.context(deal)
        assert (context["record_id"], context["asked"]) == (sealed[gn.DEAL_CONTEXT]["record_id"], "buy tokens")
        assert node._admit(deal, peer, terms) == "c" * 64
        assert node._intent(deal, "buy tokens", "lightning", "the seller", "purchase", ["pay"], 50) == "d" * 64
        again = node._remember(deal, "buyer", peer, terms, "buy tokens", "lightning", admission, "b" * 64)
        assert again["record_id"] == sealed[gn.DEAL_CONTEXT]["record_id"]
        assert len(node.notes()) == count, "nothing more was sealed"


def test_settings_given_as_arguments_reach_the_node_when_the_provider_passes_no_envs(tmp_path):
    """Claude Code ACP starts the extension without the config block's ``envs``: the node's settings are the
    server's arguments, and two nodes keep two homes (evidencebook#624). Neither program is on the child's
    ``PATH``, so joining and opening a deal run the ones the arguments name."""
    clean = {k: v for k, v in os.environ.items() if not k.startswith("GOOSE_")}
    clean["PATH"] = "/usr/bin:/bin"
    programs = [f"{var}={shutil.which(os.environ.get(var, default))}" for var, default in
                (("GOOSE_CAPSULECTL_DEAL", "capsulectl-deal"), ("GOOSE_CAPSULE_ENGINE", "capsule-engine"))]

    async def calls(name: str, *tools: tuple[str, dict]) -> list[dict]:
        args = [str(HERE / "loop_server.py"), f"GOOSE_HOME={tmp_path / name}", f"GOOSE_OPERATOR=goose-{name}",
                "GOOSE_NO_WITNESS=1", *programs]
        async with stdio_client(StdioServerParameters(command=sys.executable, args=args, env=clean)) as (r, w):
            async with ClientSession(r, w) as session:
                await session.initialize()
                return [json.loads((await session.call_tool(tool, given)).content[0].text) for tool, given in tools]

    seller, = asyncio.run(calls("seller", ("loop_join", {})))
    assert seller["ok"], seller
    buyer, admitted, opened = asyncio.run(calls(
        "buyer", ("loop_join", {}),
        ("loop_admit", {"peer_key_id": seller["key_id"], "decision": "GO"}),
        ("loop_deal_open", {"peer_key_id": seller["key_id"], "item": "tokens", "price_minor": 50, "currency": "USD",
                            "rail": "lightning", "asked": "buy tokens", "out_path": str(tmp_path / "offer.json")})))
    assert buyer["ok"] and admitted["ok"] and opened["ok"], (buyer, admitted, opened)
    assert buyer["key_id"] != seller["key_id"]
    assert Path(buyer["home"]).is_relative_to(tmp_path / "buyer")
    assert Path(seller["home"]).is_relative_to(tmp_path / "seller")


@pytest.mark.parametrize("arg", ["--home=x", "PATH=/tmp", "GOOSE_HOME"])
def test_an_argument_that_is_not_a_goose_setting_is_refused(arg):
    done = subprocess.run([sys.executable, str(HERE / "loop_server.py"), arg], capture_output=True, text=True,
                          stdin=subprocess.DEVNULL, timeout=60)
    assert done.returncode != 0 and "GOOSE_NAME=VALUE" in done.stderr


def _agreed(pair, asked="sell tokens", asked_item=""):
    buyer, seller, deal, offer, tmp = pair
    seller.respond(str(offer), asked, str(tmp / "s.json"), asked_item)
    buyer.receive(str(tmp / "s.json"))
    buyer.agree(deal, str(tmp / "b.json"))
    seller.receive(str(tmp / "b.json"))


def _card(node, paused) -> str:
    return (node.home / "cards" / f"{paused['check_id']}.txt").read_text() + paused["say"]


@pytest.mark.parametrize("recorded", ["{}.invalid", None], ids=["recorded-with-a-space", "as-named-now"])
def test_a_deal_with_the_same_counterparty_throughout_shows_no_payee_change(pair, monkeypatch, recorded):
    """Neither the buyer's payment card nor the seller's delivery card says the payee or contact changed, also on a
    deal whose intent recorded the website as ``the seller.invalid``, as earlier nodes did (evidencebook#624)."""
    buyer, seller, deal, offer, tmp = pair
    if recorded:
        monkeypatch.setattr(gn, "_counterparty", lambda name: {"name": name, "domain": recorded.format(name)})
    _agreed(pair)
    monkeypatch.undo()
    for node, paused in ((buyer, buyer.pay(deal, "reference-a", str(tmp / "leg.json"))),
                         (seller, seller.deliver(deal, str(tmp / "delivery.json")))):
        assert "payee or contact changed" not in _card(node, paused)


def test_a_new_deals_cards_name_no_placeholder_website(pair):
    """No website was given, so neither card names one (evidencebook#1470)."""
    buyer, seller, deal, offer, tmp = pair
    _agreed(pair)
    for node, paused in ((buyer, buyer.pay(deal, "reference-a", str(tmp / "leg.json"))),
                         (seller, seller.deliver(deal, str(tmp / "delivery.json")))):
        assert ".invalid" not in _card(node, paused)


def test_a_recorded_change_of_the_counterpartys_website_still_shows_on_the_card(pair, monkeypatch):
    """The deal's intent records a website (as a real one would be); a change of it is warned of."""
    buyer, seller, deal, offer, tmp = pair
    monkeypatch.setattr(gn, "_counterparty", lambda name: {"name": name, "domain": "seller.example"})
    _agreed(pair)
    monkeypatch.undo()
    change = {"source": "the seller's message", "who": {"domain": "elsewhere.invalid"}}
    buyer._run("note", "--deal", deal, "--kind", "change", "--input", buyer._file("change.json", change))
    card = _card(buyer, buyer.pay(deal, "reference-a", str(tmp / "leg.json")))
    # A moved website is said with both websites, in place of the plain payee-or-contact line (#2690).
    assert "at seller.example. This checkout is at elsewhere.invalid" in card


def test_a_website_first_recorded_later_is_shown_and_is_not_a_change(pair):
    """With no website at the intent there is nothing it changed from; the card names the new one."""
    buyer, seller, deal, offer, tmp = pair
    _agreed(pair)
    first = {"source": "the seller's message", "who": {"domain": "shop.example"}}
    buyer._run("note", "--deal", deal, "--kind", "change", "--input", buyer._file("change.json", first))
    card = _card(buyer, buyer.pay(deal, "reference-a", str(tmp / "leg.json")))
    assert "(shop.example)" in card and "payee or contact changed" not in card


def test_a_payment_resumed_with_another_reference_is_refused(pair):
    buyer, seller, deal, offer, tmp = pair
    seller.respond(str(offer), "sell tokens", str(tmp / "s.json"))
    buyer.receive(str(tmp / "s.json"))
    buyer.agree(deal, str(tmp / "b.json"))
    seller.receive(str(tmp / "b.json"))
    paused = buyer.pay(deal, "reference-a", str(tmp / "leg.json"))
    assert paused["paused"]
    buyer.approve(deal, paused["check_id"], "proceed", "yes")
    with pytest.raises(Refused, match="not the reference"):
        buyer.pay(deal, "reference-b", str(tmp / "leg.json"), paused["check_id"])
    paid = buyer.pay(deal, "reference-a", str(tmp / "leg.json"), paused["check_id"])
    assert paid["leg"] == "payer"
    assert paid["person_signature"] == "missing", "the leg says the person's signatures are still to come, and the tool says so"
    # a call that stopped after the leg was sealed (its file never written) is called again and writes it again
    (tmp / "leg.json").unlink()
    again = buyer.pay(deal, "reference-a", str(tmp / "leg.json"), paused["check_id"])
    assert again["digest"] == paid["digest"] and (tmp / "leg.json").exists()


def test_an_intent_sealed_before_its_index_was_noted_is_not_a_dead_end(pair):
    """A call that stopped after sealing the deal's first intent (the one that opens it) and before noting it."""
    buyer, seller, deal, offer, tmp = pair
    said = buyer._file("intent.json", {"verbatim": "buy tokens", "allowed": ["pay"]})
    opening = buyer._file("opening.json", {"type": "purchase", "who": {"name": "the seller", "domain": "the seller.invalid"},
                                           "recourse": {"rail": "lightning", "refundable": False}})
    buyer._run("note", "--deal", deal, "--kind", "intent", "--input", said, "--opening", opening)
    assert not buyer.notes(gn.DEAL_INTENT)
    assert buyer._intent(deal, "buy tokens", "lightning", "the seller", "purchase", ["pay"], 50) == "", \
        "the intent is sealed and its digest is not printed again: the agreement goes without citing it"
    assert not buyer.notes(gn.DEAL_INTENT)


# -- step 06: the settlement disclosure ---------------------------------------------------------


@pytest.mark.parametrize("asked, asked_item, picked", [
    ("buy 1k tokens of inference from the seller", "inference: 1k tokens", False),
    ("buy 1k tokens of inference from the seller", "", True),
    ("don't buy inference, 1k tokens or any other: choose yourself", "", True),
    # the user's phrase for the offer's item, with an article or in another order (the tester's F1)
    ("buy an inference: 1k tokens", "an inference: 1k tokens", False),
    ("buy 1k tokens of inference from the seller", "1k tokens of inference", False),
], ids=["named", "left-to-the-agent", "words-alone-name-nothing", "with-an-article", "in-another-order"])
def test_a_card_calls_the_item_the_agents_pick_only_when_the_user_did_not_name_it(tmp_path, asked, asked_item, picked):
    """The buyer's payment card and the seller's delivery card (evidencebook#1463)."""
    buyer, seller = (gn.Node.open(tmp_path / n, operator=f"goose-{n}") for n in ("buyer", "seller"))
    try:
        buyer.note(gn.ADMITTED, {"peer": seller.key_id, "decision": "GO"}, once="peer")
        seller.note(gn.ADMITTED, {"peer": buyer.key_id, "decision": "GO"}, once="peer")
        deal = buyer.open_deal(seller.key_id, "inference: 1k tokens", 50, "USD", "lightning", asked, False,
                               str(tmp_path / "offer.json"), asked_item)["deal_id"]
        _agreed((buyer, seller, deal, tmp_path / "offer.json", tmp_path), asked.replace("buy", "sell"), asked_item)
        for node, paused in ((buyer, buyer.pay(deal, "reference-a", str(tmp_path / "leg.json"))),
                             (seller, seller.deliver(deal, str(tmp_path / "delivery.json")))):
            # a delivery whose item the user named has nothing to ask about, so it may not pause at all
            card = _card(node, paused) if paused.get("paused") else ""
            # nothing records an asked item, so the card asks to check it and claims nothing about who
            # named or chose it (#2837)
            assert ("Check the item: inference: 1k tokens." in card) is picked
            assert "I have no record" not in card and "I picked" not in card and "I chose" not in card
            assert "not what you asked" not in card.lower() and "Not what you asked" not in card
            if node is buyer:
                assert paused["paused"], "money on this rail can't be pulled back: the payment still asks"
    finally:
        buyer.close()
        seller.close()


def test_an_asked_item_the_user_never_said_is_refused_before_anything_is_sealed(pair, tmp_path):
    buyer, seller, deal, offer, tmp = pair
    with pytest.raises(Refused, match="not in the user's words"):
        buyer.open_deal(seller.key_id, "desk lamp", 50, "USD", "lightning", "buy me a lamp", False,
                        str(tmp_path / "second.json"), "desk lamp")
    assert not (tmp_path / "second.json").exists()
    with pytest.raises(Refused, match="not in the user's words"):
        seller.respond(str(offer), "sell it", str(tmp / "s.json"), "tokens")
    assert not (tmp / "s.json").exists() and not seller.notes(gn.DEAL_CONTEXT)


def test_an_asked_item_that_is_not_the_offers_item_still_shows_on_the_card(tmp_path):
    buyer, seller = (gn.Node.open(tmp_path / n, operator=f"goose-{n}") for n in ("buyer", "seller"))
    try:
        buyer.note(gn.ADMITTED, {"peer": seller.key_id, "decision": "GO"}, once="peer")
        seller.note(gn.ADMITTED, {"peer": buyer.key_id, "decision": "GO"}, once="peer")
        deal = buyer.open_deal(seller.key_id, "floor lamp", 50, "USD", "lightning", "buy a desk lamp", False,
                               str(tmp_path / "offer.json"), "desk lamp")["deal_id"]
        _agreed((buyer, seller, deal, tmp_path / "offer.json", tmp_path), "sell a floor lamp")
        assert "not what you asked" in _card(buyer, buyer.pay(deal, "reference-a", str(tmp_path / "leg.json")))
    finally:
        buyer.close()
        seller.close()


@pytest.mark.parametrize("a, b, same", [
    ("a sticker pack", "sticker pack", True), ("1k tokens of inference", "inference: 1k tokens", True),
    ("desk lamp", "floor lamp", False), ("sticker packs", "sticker pack", False),
    ("flight from SJC to HOU", "flight from HOU to SJC", False),
    ("USD for EUR", "EUR for USD", False), ("mug, not cup", "cup, not mug", False),
])
def test_two_phrases_name_one_item_only_with_the_same_words(a, b, same):
    assert gn._same_item(a, b) is same


def test_a_retried_answer_seals_the_intent_it_first_kept(pair, monkeypatch):
    """An answer cut short before its intent is sealed, then retried without ``asked_item``, still seals the item
    the user named (evidencebook#1463)."""
    buyer, seller, deal, offer, tmp = pair
    def cut(*args, **kwargs):
        raise Refused("cut short")
    monkeypatch.setattr(seller, "_intent", cut)
    with pytest.raises(Refused, match="cut short"):
        seller.respond(str(offer), "sell tokens", str(tmp / "s.json"), "tokens")
    monkeypatch.undo()
    _agreed(pair)
    paused = seller.deliver(deal, str(tmp / "delivery.json"))
    assert "I picked" not in (_card(seller, paused) if paused.get("paused") else "")


def _verifies(doc: dict) -> bool:
    """Step 06's signature check, done independently: Ed25519 by ``key_id`` over the JCS form without ``sig``."""
    from cryptography.exceptions import InvalidSignature
    from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey

    body = {k: v for k, v in doc.items() if k != "sig"}
    raw = json.dumps(body, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()
    sig = doc["sig"]
    assert (sig["alg"], sig["canon"]) == ("Ed25519", "jcs")
    try:
        Ed25519PublicKey.from_public_bytes(bytes.fromhex(doc["key_id"])).verify(
            base64.urlsafe_b64decode(sig["value"] + "=" * (-len(sig["value"]) % 4)), raw)
        return True
    except InvalidSignature:
        return False


def test_each_node_discloses_its_one_settlement_signed_by_its_own_key(run):
    for name in ("buyer", "seller"):
        doc = json.loads((run / f"{name}-settlement-disclosure.json").read_text())
        assert set(doc) == {"type", "node", "key_id", "rail", "through_sequence", "settlements", "sig"}, \
            "a count only: no amount, counterparty or payment reference"
        assert (doc["type"], doc["rail"], doc["through_sequence"], doc["settlements"]) == \
            ("settlement-disclosure/v1", "lightning", 1, 1)
        assert doc["key_id"] == (run / f"{name}.key").read_text().strip()
        assert _verifies(doc)


@pytest.mark.skipif(not LOOP, reason="GOOSE_LOOP_SCRIPTS (the loop's scripts/) is not set")
def test_the_loops_signature_check_accepts_each_disclosure_and_refuses_a_changed_count(run):
    sys.path.insert(0, LOOP)
    import check_commitment as cc

    for name in ("buyer", "seller"):
        doc = json.loads((run / f"{name}-settlement-disclosure.json").read_text())
        spki = cc.ED25519_SPKI + bytes.fromhex(doc["key_id"])
        assert cc.verify_sig(doc, spki)
        assert not cc.verify_sig({**doc, "settlements": 2}, spki)


def _settled(pair):
    """The pair's deal through both payment legs: the buyer's payer leg, then the seller's payee leg."""
    buyer, seller, deal, offer, tmp = pair
    seller.respond(str(offer), "sell tokens", str(tmp / "s.json"))
    buyer.receive(str(tmp / "s.json"))
    buyer.agree(deal, str(tmp / "b.json"))
    seller.receive(str(tmp / "b.json"))
    paused = buyer.pay(deal, "reference-a", str(tmp / "leg.json"))
    buyer.approve(deal, paused["check_id"], "proceed", "yes")
    buyer.pay(deal, "reference-a", str(tmp / "leg.json"), paused["check_id"])
    return paused["check_id"]


def test_a_node_counts_its_latest_settled_leg_once_and_only_on_its_rail(pair, monkeypatch):
    import settlement as st

    buyer, seller, deal, offer, tmp = pair
    assert st.disclosure(buyer, "lightning", 0)["settlements"] == 0, "an offer is not a settlement"
    check_id = _settled(pair)
    # paid: the buyer's payer leg is its settlement; the seller has sealed nothing yet
    assert [st.disclosure(n, "lightning", 1)["settlements"] for n in (buyer, seller)] == [1, 0]
    seller.receive(str(tmp / "leg.json"))
    seller.received(deal, 50, "reference-a", str(tmp / "payee.json"))
    assert st.disclosure(seller, "lightning", 1)["settlements"] == 1
    # a call written again (its file lost) finds the sealed leg: still one settlement each
    buyer.pay(deal, "reference-a", str(tmp / "leg2.json"), check_id)
    seller.received(deal, 50, "reference-a", str(tmp / "payee2.json"))
    assert [st.disclosure(n, "lightning", 1)["settlements"] for n in (buyer, seller)] == [1, 1]
    # the rail is the reference type's, through the table: a type mapped elsewhere leaves this rail's count, and a
    # type the table does not know counts on no rail (Sherlock2's conditions on #921 and capsule-emit#408)
    monkeypatch.setattr(st, "RAILS", {"ln.payment_hash": "mock"})
    assert [st.disclosure(buyer, r, 1)["settlements"] for r in ("lightning", "mock")] == [0, 1]
    monkeypatch.setattr(st, "RAILS", {})
    assert [st.disclosure(buyer, r, 1)["settlements"] for r in ("lightning", "mock")] == [0, 0]
    monkeypatch.undo()
    # an unaccepted offer beside the paid deal stops nothing
    buyer.open_deal(seller.key_id, "more tokens", 50, "USD", "lightning", "buy more", False, str(tmp / "offer2.json"))
    assert st.disclosure(buyer, "lightning", 1)["settlements"] == 1
    # each disclosure is sealed in the node book
    sealed = [r["statement"] for r in buyer.notes(gn.SETTLEMENT_DISCLOSURE)]
    assert sealed[-1] == {k: v for k, v in st.disclosure(buyer, "lightning", 1).items() if k != "sig"}


@pytest.mark.parametrize("rail, through", [("", 0), (" lightning", 0), ("lightning", -1), ("lightning", True),
                                           ("lightning", 2 ** 53), ("lightning", "1"), (None, 0)])
def test_a_disclosure_that_is_not_well_formed_is_refused_before_anything_is_sealed(node, rail, through):
    import settlement as st

    with pytest.raises(Refused):
        st.disclosure(node, rail, through)
    assert not node.notes(gn.SETTLEMENT_DISCLOSURE)


def test_the_tool_writes_the_signed_disclosure(node, tmp_path, monkeypatch):
    import loop_server

    monkeypatch.setattr(loop_server, "_node", node)
    out = json.loads(loop_server.loop_settlement_disclosure("lightning", 0, str(tmp_path / "d.json")))
    doc = json.loads((tmp_path / "d.json").read_text())
    assert out["ok"] and out["settlements"] == doc["settlements"] == 0 and _verifies(doc)
    assert json.loads(loop_server.loop_settlement_disclosure("lightning", -1, str(tmp_path / "e.json")))["ok"] is False
    assert not (tmp_path / "e.json").exists()


def test_a_deal_opened_on_another_rail_enters_neither_sides_count(pair, tmp_path):
    """An x-deal-v1 offer names no rail: a deal counts on the rail its legs' reference is on, never the deal's context."""
    import settlement as st

    buyer, seller, deal, offer, tmp = pair
    _settled(pair)
    seller.receive(str(tmp / "leg.json"))
    seller.received(deal, 50, "reference-a", str(tmp / "payee.json"))
    other = buyer.open_deal(seller.key_id, "tokens", 50, "USD", "mock", "buy on mock", False, str(tmp / "offer-mock.json"))
    seller.respond(str(tmp / "offer-mock.json"), "sell tokens", str(tmp / "s-mock.json"))
    buyer.receive(str(tmp / "s-mock.json"))
    buyer.agree(other["deal_id"], str(tmp / "b-mock.json"))
    with pytest.raises(Refused, match="lightning only"):
        buyer.pay(other["deal_id"], "reference-m", str(tmp / "leg-mock.json"))
    for n in (buyer, seller):
        assert [st.disclosure(n, r, 1)["settlements"] for r in ("lightning", "mock")] == [1, 0]


def test_a_leg_sealed_before_the_disclosure_existed_is_counted(pair):
    """A profile that settled on an earlier Goose node (d3ad8fa2, before this tool): its legs are in its deal book, so
    the count reads them with nothing to replay. Here the leg is sealed through the verbs alone, as that node did."""
    import settlement as st

    buyer, seller, deal, offer, tmp = pair
    seller.respond(str(offer), "sell tokens", str(tmp / "s.json"))
    buyer.receive(str(tmp / "s.json"))
    buyer.agree(deal, str(tmp / "b.json"))
    seller.receive(str(tmp / "b.json"))
    paused = buyer.pay(deal, "reference-a", str(tmp / "leg.json"))
    buyer.approve(deal, paused["check_id"], "proceed", "yes")
    buyer._run("settle", "--deal", deal, "--sent", "--check", paused["check_id"], "--payment-ref-type", gn.PAYMENT_REF_TYPE)
    buyer._run("settle", "--deal", deal, "--check", paused["check_id"], "--status", "settled", "--out", str(tmp / "leg.json"))
    assert st.disclosure(buyer, "lightning", 1)["settlements"] == 1


def test_the_count_reads_each_legs_reference_type_through_the_table(node, monkeypatch):
    """Deals whose latest own legs name different reference types: only the type the table maps to the asked rail
    counts, an unknown type counts on no rail, and a leg not settled (pending, failed) counts nowhere."""
    import settlement as st

    def leg(status, ref_type):
        return {"leg": "payer", "status": status, "payment_ref_type": ref_type}
    listing = [
        {"deal_id": "deal-0000000000000001", "version": "x-deal-v1", "log_id": "deal/1", "own_legs": [leg("settled", "ln.payment_hash")]},
        {"deal_id": "deal-0000000000000002", "version": "x-deal-v1", "log_id": "deal/2", "own_legs": [leg("settled", "x402.transaction")]},
        {"deal_id": "deal-0000000000000003", "version": "x-deal-v1", "log_id": "deal/3", "own_legs": [leg("pending", "ln.payment_hash")]},
        {"deal_id": "deal-0000000000000004", "version": "x-deal-v1", "log_id": "deal/4", "own_legs": [leg("failed", "ln.payment_hash")]},
        {"deal_id": "deal-0000000000000005", "version": "x-deal-v1", "log_id": "deal/5", "own_legs": []},
        {"deal_id": "deal-0000000000000006", "version": "x-deal-v1", "log_id": ""},
        {"deal_id": "deal-0000000000000007", "kind": "deal", "log_id": "deal/7"},
    ]
    real = node._run
    monkeypatch.setattr(node, "_run", lambda *a: listing if a == ("list", "--json") else real(*a))
    assert st.settled_deals(node, "lightning") == ["deal-0000000000000001"]
    assert [st.disclosure(node, r, 1)["settlements"] for r in ("lightning", "base", "x402")] == [1, 0, 0]
    monkeypatch.setattr(st, "RAILS", {**st.RAILS, "x402.transaction": "base"})
    assert st.settled_deals(node, "base") == ["deal-0000000000000002"]


def test_a_listing_without_own_legs_is_refused_never_signed_as_zero(node, monkeypatch):
    """A capsulectl-deal from before own_legs lists a deal with a book but no member: the tool refuses and seals
    nothing, rather than signing a count that misses that deal's payment."""
    import settlement as st

    old = [{"deal_id": "deal-0000000000000001", "version": "x-deal-v1", "log_id": "deal/1", "state": "settled"}]
    real = node._run
    monkeypatch.setattr(node, "_run", lambda *a: old if a == ("list", "--json") else real(*a))
    with pytest.raises(Refused, match="own_legs"):
        st.disclosure(node, "lightning", 1)
    assert not node.notes(gn.SETTLEMENT_DISCLOSURE)


@pytest.mark.parametrize("wait, polls, want", [
    (0, [Refused("the store is busy")], {"tick": "failed", "tick_error": "the store is busy"}),
    (0, [{"state": "waiting"}], {"tick": "waiting"}),
    (60, [Refused("the store is busy"), {"state": "waiting"}, {"state": "ticked"}], {"tick": "ticked"})])
def test_a_written_report_is_returned_whatever_the_tick_after_it_says(monkeypatch, wait, polls, want):
    """The file is there once the report ran, and its path can't be written again, so a failed poll is not a failed
    report (actionstate#4585)."""
    ran, left = [], list(polls)

    def tick(self):
        answer = left.pop(0)
        if isinstance(answer, Exception):
            raise answer
        return answer

    monkeypatch.setattr(gn.Node, "_run", lambda self, *args: ran.append(args[0]) or {})
    monkeypatch.setattr(gn.Node, "tick", tick)
    monkeypatch.setattr(gn.time, "sleep", lambda s: None)
    done = object.__new__(gn.Node).report("deal-1", "r.json", wait)
    assert done == {"deal_id": "deal-1", "file": "r.json", **want}
    assert ran == ["report"] and not left
