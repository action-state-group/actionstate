# SPDX-License-Identifier: Apache-2.0
"""evidencebook#332: the evidence facade over the book, the request interaction and the staple."""
from __future__ import annotations

import base64
import hashlib
import json
import os
from pathlib import Path
from datetime import timedelta

import pytest
from agent_action_capsule.evidence_request import sign_refusal

import capsule_evidence_store as eb
from actionstate_deal import evidence

from capsule_evidence_store.signer import EvidenceSigner
from book_support import Clock, PEERS, book, key, keys_of, resign


@pytest.fixture
def responder() -> eb.Book:
    clock = Clock()
    b = book(clock, "responder")
    b.append(eb.Entry("observation", eb.OBSERVED_EVENT))
    b.checkpoint()
    return b


def request_for(r: eb.Book) -> eb.EvidenceRequest:
    return eb.EvidenceRequest(eb.Subject("checkpoints"), eb.Coverage(expected_pin=r.checkpoints()[-1].anchor_digest))


def test_seal_commits_a_record() -> None:
    b = book(Clock())
    record = evidence.seal(b, "observation", {"k": "v"}, subject_ref="s")
    assert b.get(record.record_id).header.statement == {"k": "v"} and b.size() == 1
    assert record.header.epistemic_type == eb.OBSERVED_EVENT


def test_ask_an_artifact_is_verified(responder: eb.Book) -> None:
    q = book(Clock(), "requester")
    out = evidence.ask(q, request_for(responder), "r", keys_of(responder), lambda m: responder.respond(m, PEERS)[0].message)
    assert out.state == evidence.ARTIFACT and out.artifact and out.record is not None


def test_ask_a_refusal_is_a_refusal(responder: eb.Book) -> None:
    q = book(Clock(), "requester")
    req = eb.EvidenceRequest(eb.Subject("record", "c" * 64), eb.Coverage(expected_pin=responder.checkpoints()[-1].anchor_digest))
    out = evidence.ask(q, req, "r", keys_of(responder), lambda m: responder.respond(m, PEERS)[0].message)
    # PEERS reads as counterparties (store 0.0.3, evidencebook#1532): a record subject is
    # answered only to a counterparty it names, so an unnamed requester is refused
    # as unauthorized whether or not the record exists.
    assert (out.state, out.reason) == (evidence.REFUSAL, "not_authorized")


@pytest.mark.parametrize("reason", ["capacity_exceeded", "request_unauthenticated"])
def test_ask_capacity_and_unauthenticated_are_status_unknown(reason: str, responder: eb.Book) -> None:
    q = book(Clock(), "requester")

    def refuse(m: eb.Message) -> eb.Message:
        digest = hashlib.sha256(m.octets).hexdigest()
        refusal = sign_refusal(digest, reason, signer=EvidenceSigner(responder._signer), issued_at="2026-10-31T12:00:00Z")
        return eb.request.encode_refusal(refusal, eb.MEDIA_TYPE_JSON).message

    out = evidence.ask(q, request_for(responder), "r", keys_of(responder), refuse)
    assert (out.state, out.reason) == (evidence.STATUS_UNKNOWN, reason) and out.record is not None


def test_ask_a_failed_artifact_check_is_its_own_state(responder: eb.Book) -> None:
    q = book(Clock(), "requester")

    def tamper(m: eb.Message) -> eb.Message:
        envelope = json.loads(responder.respond(m, PEERS)[0].message.octets)
        artifact = base64.urlsafe_b64decode(envelope["artifact"] + "==") + b" "
        envelope["artifact"] = base64.urlsafe_b64encode(artifact).rstrip(b"=").decode()
        return eb.Message(resign(envelope, key("responder signer")))

    out = evidence.ask(q, request_for(responder), "r", keys_of(responder), tamper)
    assert out.state == evidence.ARTIFACT_FAILED and out.reason.startswith("artifact_digest") and not out.artifact


def test_ask_a_nonconformant_refusal_is_its_own_state(responder: eb.Book) -> None:
    q = book(Clock(), "requester")

    def refuse(m: eb.Message) -> eb.Message:  # signed, but issued_at is not the profile's seconds form
        refusal = sign_refusal(hashlib.sha256(m.octets).hexdigest(), "policy_declined",
                               signer=EvidenceSigner(responder._signer), issued_at="2026-10-31T12:00:00.5Z")
        return eb.request.encode_refusal(refusal, eb.MEDIA_TYPE_JSON).message

    out = evidence.ask(q, request_for(responder), "r", keys_of(responder), refuse)
    assert (out.state, out.reason) == (evidence.REFUSAL_NONCONFORMANT, "policy_declined")


def test_ask_no_answer_is_pending_then_a_recorded_absence() -> None:
    clock = Clock()
    q = book(clock, "requester")
    r = book(clock, "r")
    r.append(eb.Entry("observation", eb.OBSERVED_EVENT))
    r.checkpoint()
    def silent(m):
        raise OSError("down")
    assert evidence.ask(q, request_for(r), "r", keys_of(r), silent).state == evidence.PENDING
    def slow(m):
        clock.at += timedelta(minutes=5)  # the waiting window runs out while the transport waits
    out = evidence.ask(q, request_for(r), "r", keys_of(r), slow, window_end=clock.at + timedelta(minutes=3))
    assert out.state == evidence.ABSENCE and out.record.header.record_type == eb.RECORD_TYPE_ABSENCE


def test_a_pending_outcome_is_closed_without_asking_again() -> None:
    clock = Clock()
    q = book(clock, "requester")
    r = book(clock, "r")
    r.append(eb.Entry("observation", eb.OBSERVED_EVENT))
    r.checkpoint()
    pending = evidence.ask(q, request_for(r), "r", keys_of(r), lambda m: None)
    assert pending.state == evidence.PENDING and pending.request_id
    size = q.size()
    clock.at += timedelta(minutes=5)
    closed = evidence.ask(q, pending, "r", keys_of(r), lambda m: pytest.fail("sent again"), window_end=clock.at)
    assert closed.state == evidence.ABSENCE and closed.request_id == pending.request_id and q.size() == size + 1
    with pytest.raises(eb.InvalidError):
        evidence.ask(q, pending, "r", keys_of(r), lambda m: None)  # no window_end


def test_a_window_that_is_still_open_stays_pending_and_resumes() -> None:
    clock = Clock()
    q = book(clock, "requester")
    r = book(clock, "r")
    r.append(eb.Entry("observation", eb.OBSERVED_EVENT))
    r.checkpoint()
    pending = evidence.ask(q, request_for(r), "r", keys_of(r), lambda m: None, window_end=clock.at)  # under the minimum
    assert pending.state == evidence.PENDING and pending.request_id
    clock.at += timedelta(minutes=5)
    assert evidence.ask(q, pending, "r", keys_of(r), lambda m: None, window_end=clock.at).state == evidence.ABSENCE


def test_a_refused_reply_keeps_the_open_requests_id(responder: eb.Book) -> None:
    q = book(Clock(), "requester")
    other = book(Clock(), "other")  # signs under a key the requester did not pin
    other.append(eb.Entry("observation", eb.OBSERVED_EVENT))
    other.checkpoint()
    with pytest.raises(eb.InvalidError) as caught:
        evidence.ask(q, request_for(responder), "r", keys_of(responder), lambda m: other.respond(m, PEERS)[0].message)
    assert q.get(caught.value.request_id).header.record_type == eb.RECORD_TYPE_REQUEST


def _staple_vector(name: str) -> tuple[eb.Staple, str]:
    vectors = json.loads((Path(__file__).resolve().parents[3] / "testdata" / "staple" / "staples.json").read_text())
    v = next(v for v in vectors if v["name"] == name)
    return eb.Staple(eb.Message(v["request"].encode()), eb.Reply(eb.Message(v["reply"].encode()))), v["holder"]


def test_history_reads_a_history_card_from_the_vectors() -> None:
    staple, holder = _staple_vector("history_card/1")
    h = evidence.history(staple, holder)
    assert h.derivation == eb.DERIVATION_HISTORY_CARD and h.properties is None
    with pytest.raises(eb.InvalidError):
        evidence.history(staple, "00" * 32)


def test_history_reads_a_standard_card_from_the_vectors() -> None:
    h = evidence.history(*_staple_vector("standard_history/1"))
    assert h.derivation == eb.DERIVATION_STANDARD_HISTORY and h.properties["card_form"] == "PASS"
    assert "FAIL" not in h.properties.values()


@pytest.mark.parametrize("call", [lambda: evidence.serve(None, None), lambda: evidence.find("u")])
def test_unavailable_calls_name_what_they_wait_on(call) -> None:
    with pytest.raises(evidence.NotYetAvailable, match="#"):
        call()


_FAKE_ENGINE = """#!/usr/bin/env python3
import json, sys
a = sys.argv[1:]
if "--fail" in open(a[a.index("--pack") + 1]).read():
    sys.stderr.write("capsule-engine: pack refused\\n"); sys.exit(2)
stdin = json.load(sys.stdin)
print(json.dumps({"verdict": "GO", "source": "rows", "tier": None, "band": None, "rows": [], "asks": [],
                  "pack": {"id": "p", "digest": "d"}, "block": "{}", "block_sha256": "00", "args": a, "stdin": stdin}))
"""


@pytest.fixture
def fake_engine(tmp_path) -> str:
    p = tmp_path / "capsule-engine"
    p.write_text(_FAKE_ENGINE)
    p.chmod(0o755)
    return str(p)


def test_evaluate_runs_the_engine_and_reads_its_decision(fake_engine) -> None:
    d = evidence.evaluate({"pack": 1}, {"now": "x"}, pack_id="p", digest="d", engine=fake_engine)
    assert (d.verdict, d.source, d.tier, d.pack) == ("GO", "rows", None, {"id": "p", "digest": "d"})
    assert d.raw["stdin"] == {"now": "x"}
    args = d.raw["args"]
    assert args[:2] == ["admission", "evaluate"] and args[args.index("--pack-id") + 1] == "p"
    assert args[args.index("--digest") + 1] == "d"


def test_evaluate_without_a_pin_passes_no_pin(fake_engine) -> None:
    d = evidence.evaluate(b'{"pack": 1}', b'{"now": "x"}', engine=fake_engine)
    assert "--pack-id" not in d.raw["args"]


def test_evaluate_uses_the_engine_env(fake_engine, monkeypatch) -> None:
    monkeypatch.setenv(evidence.ENGINE_ENV, fake_engine)
    assert evidence.evaluate({}, {}).verdict == "GO"


def test_evaluate_refused_pack_raises_with_the_engines_reason(fake_engine) -> None:
    with pytest.raises(evidence.EvaluateError, match="pack refused"):
        evidence.evaluate({"x": "--fail"}, {}, engine=fake_engine)


def test_evaluate_missing_engine_raises(tmp_path) -> None:
    with pytest.raises(evidence.EvaluateError, match="cannot run"):
        evidence.evaluate({}, {}, engine=str(tmp_path / "nope"))


def test_evaluate_unreadable_output_raises(tmp_path) -> None:
    p = tmp_path / "e"
    p.write_text("#!/bin/sh\necho '{\"verdict\": 1}'\n")
    p.chmod(0o755)
    with pytest.raises(evidence.EvaluateError, match="unreadable"):
        evidence.evaluate({}, {}, engine=str(p))


def test_evaluate_decides_every_shared_vector_with_the_released_engine() -> None:
    """capsule-engine's admission vectors, through the real go/v0.3.0 command.
    CI sets CAPSULE_ENGINE and CAPSULE_ENGINE_VECTORS; elsewhere it skips."""
    exe, vec = os.environ.get(evidence.ENGINE_ENV), os.environ.get("CAPSULE_ENGINE_VECTORS")
    if not exe or not vec:
        pytest.skip("CAPSULE_ENGINE and CAPSULE_ENGINE_VECTORS are not set")
    cases = json.loads((Path(vec) / "cases.json").read_text())["cases"]
    assert cases
    for c in cases:
        d = evidence.evaluate(Path(vec) / c["pack"], c["input"])
        want = c["expected"]
        assert (d.verdict, d.source, d.tier, d.block_sha256) == (want["verdict"], want["source"], want["tier"], want["block_sha256"]), c["case"]


def test_evaluate_unserializable_input_raises_evaluate_error(fake_engine) -> None:
    with pytest.raises(evidence.EvaluateError, match="unusable"):
        evidence.evaluate({}, {"now": object()}, engine=fake_engine)
    assert evidence.evaluate({}, bytearray(b"{}"), engine=fake_engine).verdict == "GO"


def _many() -> eb.Book:
    b = book(Clock(), "responder")
    for _ in range(3):
        b.append(eb.Entry("observation", eb.OBSERVED_EVENT))
        b.checkpoint()
    return b


def test_a_checkpoint_range_this_package_asks_for_is_answered() -> None:
    responder, requester = _many(), book(Clock(), "requester")
    request = eb.EvidenceRequest(eb.checkpoint_range_subject(1, 2),
                                 eb.Coverage(expected_pin=responder.checkpoints()[-1].anchor_digest))
    out = evidence.ask(requester, request, "r", keys_of(responder),
                       lambda m: responder.respond(m, PEERS)[0].message)
    assert out.state == evidence.ARTIFACT and out.artifact, out.reason
