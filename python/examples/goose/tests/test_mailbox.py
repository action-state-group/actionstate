# SPDX-License-Identifier: Apache-2.0
"""Step 07: a Goose node answers evidence requests by polling the mailbox its commitment advertises, and asks
another node the same way (evidencebook, capsule-emit#407), on real capsulectl-deal profiles.

Two nodes share one in-memory relay. The asked node advertises ``ask.nostr``; the asker reads it from the
signed commitment, seals the request, publishes it, and records what comes back."""
from __future__ import annotations

import hashlib
import json
import time
from pathlib import Path

import pytest
from conftest import needs_binaries

import commitment as cm
import goose_node as gn
import mailbox_exchange as mx
import nostr_mailbox as mb
from ctl import Refused
from fake_relay import FakeRelay

pytestmark = needs_binaries
WSS = "wss://relay.example"


@pytest.fixture
def relay():
    r = FakeRelay()
    yield r
    r.close()


@pytest.fixture
def factory(relay):
    """Every relay the commitment names is the one in-memory relay."""
    return lambda _url: mb.Relay(relay.url)


@pytest.fixture
def nodes(tmp_path):
    asker = gn.Node.open(tmp_path / "asker", operator="goose-asker")
    asked = gn.Node.open(tmp_path / "asked", operator="goose-asked")
    for n in (asker, asked):
        n.note(gn.JOINED, {"operator": n.operator, "key_id": n.key_id}, once="key_id")
    yield asker, asked
    asker.close()
    asked.close()


def advertise(node: gn.Node, within: str = "PT1H") -> dict:
    doc, _ = cm.build(node, settings=cm.Settings(relays=(WSS,), endpoint="nostr:mailbox", answers_within=within,
                                                 poll_interval=30))
    return doc


def test_an_asked_node_answers_by_polling_and_the_answer_verifies_under_its_key(nodes, factory):
    asker, asked = nodes
    sent = mx.ask(asker, advertise(asked), "checkpoints", derivation="history_card/2", min_freshness=0,
                  relay_factory=factory)
    assert mx.poll(asker, sent["request_event_id"], factory)["status"] == "pending"
    assert mx.answer_round(asked, [WSS], factory) == [sent["request_event_id"]]
    got = mx.poll(asker, sent["request_event_id"], factory)
    assert got["status"] == "answered" and got["outcome"] == "artifact"
    [record] = [r for r in asker.notes(mx.RESPONSE) if r["record_id"] == got["record_id"]]
    assert record["statement"]["key_id"] == asked.key_id, "verified under the asked node's listed key"
    assert mx.poll(asker, sent["request_event_id"], factory)["record_id"] == got["record_id"], "recorded once"
    # answering is idempotent: a request answered is not answered again
    assert mx.answer_round(asked, [WSS], factory) == []


def test_a_request_outside_the_disclosure_policy_gets_a_signed_refusal_never_silence(nodes, factory):
    asker, asked = nodes
    first = asked.notes()[0]["record_id"]
    sent = mx.ask(asker, advertise(asked), "exchange", subject_value=first, min_freshness=0, relay_factory=factory)
    assert mx.answer_round(asked, [WSS], factory) == [sent["request_event_id"]], "a reply was published"
    got = mx.poll(asker, sent["request_event_id"], factory)
    assert got["status"] == "answered" and got["outcome"] == "refusal"
    [record] = [r for r in asker.notes(mx.RESPONSE) if r["record_id"] == got["record_id"]]
    assert record["statement"]["key_id"] == asked.key_id
    assert record["statement"]["reason"] in ("policy_declined", "not_authorized")


def _reply(node, request: dict | bytes) -> dict:
    octets = request if isinstance(request, bytes) else json.dumps(request).encode()
    reply = json.loads(mx.respond(node, octets, lambda: 1_800_000_000))
    digest = hashlib.sha256(octets).hexdigest()
    checked = node._run("node", "reply-check", "--reply", node._file("reply.json", json.dumps(reply)),
                        "--request-digest", digest, "--signer", node.key_id)
    assert (checked["signed"], checked["kind"]) == (True, "refusal")
    assert reply["request_digest"] == digest and reply["key_id"] == node.key_id
    return reply


CARD_1 = {"profile": "evidence-interop/3", "nonce": "00", "subject": {"checkpoints": None}, "derivation": "history_card/1", "coverage": {"min_freshness": 0}}


def test_a_history_card_1_ask_gets_a_signed_refusal_and_a_history_card_2_ask_is_answered(nodes, factory):
    """The node serves ``history_card/2`` only (evidencebook#996): the refusal is the node key's, recorded by the
    asker's real ``deal node request --response`` path as a refusal for this request with the registered token."""
    asker, asked = nodes
    one = mx.ask(asker, advertise(asked), "checkpoints", derivation="history_card/1", min_freshness=0,
                 relay_factory=factory)
    two = mx.ask(asker, advertise(asked), "checkpoints", derivation="history_card/2", min_freshness=0,
                 relay_factory=factory)
    assert sorted(mx.answer_round(asked, [WSS], factory)) == sorted([one["request_event_id"], two["request_event_id"]])
    refused = mx.poll(asker, one["request_event_id"], factory)
    assert refused["status"] == "answered" and refused["outcome"] == "refusal"
    [record] = [r for r in asker.notes(mx.RESPONSE) if r["record_id"] == refused["record_id"]]
    assert record["statement"]["key_id"] == asked.key_id
    assert record["statement"]["reason"] == mx.UNSUPPORTED
    answered = mx.poll(asker, two["request_event_id"], factory)
    assert answered["status"] == "answered" and answered["outcome"] == "artifact"


def test_a_history_card_1_ask_is_refused_whatever_its_spelling_and_the_library_keeps_its_own_refusals(nodes):
    """The request is not read here, so no spelling of it (a JSON escape, a long integer in an extension member,
    a duplicate-looking extension key) gets a ``history_card/1`` answer; a request the library refuses
    keeps its token; each reply is signed over the request sent."""
    _, node = nodes
    advertise(node)  # cuts the checkpoint the library answers a card from
    assert _reply(node, CARD_1)["reason"] == mx.UNSUPPORTED
    escaped = json.dumps(CARD_1).replace("history_card/1", "history_card\\u002f1").encode()
    assert b"u002f" in escaped and _reply(node, escaped)["reason"] == mx.UNSUPPORTED
    digits = b"9" * 5000  # past Python's 4300-digit int limit, within the request size limit
    big = json.dumps(CARD_1)[:-1].encode() + b',"extension":' + digits + b"}"
    assert _reply(node, big)["reason"] == mx.UNSUPPORTED
    twin = {**CARD_1, "extension": {"history_card/1": 1, "history_card/0": 2}}
    assert _reply(node, twin)["reason"] == mx.UNSUPPORTED
    assert _reply(node, {**CARD_1, "subject": {"checkpoints": True}})["reason"] == "request_malformed"
    assert _reply(node, {**CARD_1, "deadline": "2020-01-01T00:00:00Z"})["reason"] == "deadline_unmet"
    deep = b"[" * 100_000 + b"]" * 100_000
    assert "reason" in json.loads(mx.respond(node, deep)), "the library's own refusal, not an exception"


def test_the_sample_pack_asks_history_card_2_only():
    pack = json.loads((Path(__file__).resolve().parents[1] / "admission-pack.json").read_text())
    asked = {row["ask"]["derivation"] for row in pack["rows"] if "ask" in row}
    assert asked == {"history_card/2"}


def test_a_commitment_that_does_not_verify_is_not_asked_through(nodes, factory):
    asker, asked = nodes
    doc = advertise(asked)
    doc["answers_within"] = "PT2H"  # altered after signing
    with pytest.raises(Refused, match="signature does not verify"):
        mx.ask(asker, doc, "checkpoints", min_freshness=0, relay_factory=factory)


def test_an_answers_within_too_short_for_an_absence_is_refused(nodes, factory):
    asker, asked = nodes
    with pytest.raises(Refused, match="shortest waiting window"):
        mx.ask(asker, advertise(asked, "PT1M"), "checkpoints", min_freshness=0, relay_factory=factory)


def test_the_commitment_names_the_mailbox_and_the_poll_interval_bounds_answers_within(nodes):
    _, asked = nodes
    assert advertise(asked)["ask"]["nostr"] == {"mailbox_key": asked.mailbox_key, "relays": [WSS]}
    with pytest.raises(Refused, match="shorter than the poll interval"):
        cm.build(asked, settings=cm.Settings(relays=(WSS,), endpoint="nostr:mailbox", answers_within="PT10S",
                                             poll_interval=60))


def test_no_answer_by_the_deadline_is_an_absence_and_a_late_answer_never_rewrites_it(nodes, factory):
    """The one test that waits: a book records no absence window shorter than a minute, and ``ask`` adds 30 seconds
    for sealing the request, so 90 seconds is the shortest it accepts. A second request gets only a reply that does
    not verify, and is not reported as unanswered."""
    asker, asked = nodes
    junk = mx.ask(asker, advertise(asked, "PT90S"), "checkpoints", derivation="history_card/2", min_freshness=0,
                  relay_factory=factory)
    assert mb.serve_round([factory(WSS)], asked.mailbox_secret, lambda _octets, _media: b'{"reason":"no_records"}',
                          set(), time.time, with_media=True) == [junk["request_event_id"]]
    assert mx.poll(asker, junk["request_event_id"], factory)["status"] == "pending", "noted, and still open"
    sent = mx.ask(asker, advertise(asked, "PT90S"), "checkpoints", derivation="history_card/2", min_freshness=0,
                  relay_factory=factory)
    pending = mx.poll(asker, sent["request_event_id"], factory)
    assert pending["status"] == "pending"
    time.sleep(max(0, pending["deadline"] + 1 - time.time()))  # past the deadline the node itself reports
    absent = mx.poll(asker, sent["request_event_id"], factory)
    assert absent["status"] == "absent" and absent["late"] is False
    [record] = [r for r in asker.notes(mx.ABSENCE) if r["record_id"] == absent["record_id"]]
    written = record["statement"]
    assert written["route"].startswith("nostr:nprofile")
    mx.answer_round(asked, [WSS], factory)  # the answer comes after the absence
    late = mx.poll(asker, sent["request_event_id"], factory)
    assert late["status"] == "absent" and late["late"] is True and late["record_id"] == absent["record_id"]
    [kept] = asker.notes(mx.LATE)
    assert kept["record_id"] == late["late_record_id"]
    [again] = [r for r in asker.notes(mx.ABSENCE) if r["record_id"] == absent["record_id"]]
    assert again["statement"] == written, "the absence stays as written"
    assert len(asker.notes(mx.LATE)) == 1, "kept once"

    failed = mx.poll(asker, junk["request_event_id"], factory)
    assert failed["status"] == "reply_failed_verification"
    assert failed["late"] is True, "the answer round above also answered this request, too late"
    [record] = asker.notes(mx.FAILED)
    assert record["record_id"] == failed["record_id"] and record["statement"]["outcome"] == failed["status"]
    again = mx.poll(asker, junk["request_event_id"], factory)
    assert (again["status"], again["record_id"]) == (failed["status"], failed["record_id"]), "closed once"
    assert asker.notes(mx.FAILED) == [record], "the late answer does not rewrite it"
