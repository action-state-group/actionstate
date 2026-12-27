# SPDX-License-Identifier: Apache-2.0
"""The responder side of the evidence interoperability profile's conformance
vectors, answered by this repository's Python package.

    python responder.py <dir> <out.json>

It makes the calls test/interop/responder/main.go makes, in the same order,
with the same keys and clock, and writes the same members of its output for
test/interop/python-profile/verify_responder.py to check. The package
answers over the native binding only, so each request Go sends over A2A or
MCP is answered natively here (the A2A and MCP handlers make that one
Respond call), the book's state stays Go's, and the output carries no
carriage, manifest, Agent Card or MCP members: the verifier skips the
carriage cases. Every reply it does write is the bytes Go's run writes.

Every request asks under evidence-interop/3: the cost-policy refusal is the
capacity-exceeded exchange and declined is a uniform-policy refusal.

The keys are test keys. Never use them for anything else.
"""
from __future__ import annotations

import hashlib
import json
import sys
from datetime import datetime, timedelta, timezone
from pathlib import Path

from _gojson import marshal_indent
import evidencebook as eb

RESPONDER_LABEL = "draft-mih-agent-evidence-request-00 conformance vectors: primary responder key"
LOG_LABEL = "evidence-interop/0 worked example: CLL log key"
LOG_ID = "evidence-stream-1"


def seeded(label: str) -> eb.Ed25519Signer:
    return eb.Ed25519Signer(hashlib.sha256(label.encode()).digest())


class _LimitNone:
    def allow(self, requester: str, now: datetime) -> bool:
        return False


def carry(m: eb.Message) -> dict:
    """Octets as the vectors write them: JSON as text, CBOR as hex."""
    if m.media_type == eb.MEDIA_TYPE_JSON:
        return {"media_type": m.media_type, "octets_text": m.octets.decode("utf-8")}
    return {"media_type": m.media_type, "octets_hex": m.octets.hex()}


def main(directory: str, out_path: str) -> None:
    out_dir = Path(directory)
    clock = [datetime(2026, 10, 12, tzinfo=timezone.utc)]

    def now() -> datetime:
        clock[0] += timedelta(seconds=1)
        return clock[0]

    def open_book(book_id: str, policy: eb.ResponderPolicy | None = None) -> eb.Book:
        return eb.Book(book_id, f"{book_id}-operator", signer=seeded(RESPONDER_LABEL), log_id=LOG_ID,
                       log_key=seeded(LOG_LABEL), now=now,
                       responder=policy or eb.ResponderPolicy(refusal_policy=eb.REFUSAL_POLICY_SPECIFIC))

    book = open_book("responder")
    records = [book.append(eb.Entry("observation", eb.OBSERVED_EVENT, subject_ref=f"order-{i}", counterparty_ref="alice")) for i in range(3)]
    earlier = book.checkpoint()
    # The later records cite the third, so the exchange of the third is a record set.
    for i in range(3, 7):
        records.append(book.append(eb.Entry("observation", eb.OBSERVED_EVENT, subject_ref=f"order-{i}",
                                            counterparty_ref="alice", links=(eb.Link(eb.CITES, records[2].record_id),))))
    anchor = book.checkpoint()
    pin = anchor.anchor_digest
    # Every record names alice as its counterparty, the one requester answered its
    # record bodies; the "bob" members below keep their names for the comparison.
    sharing = eb.SharePolicy()
    subject = eb.Subject("record", records[2].record_id)

    def request(s: eb.Subject, pin: str, nonce: str, media_type: str, profile: str = eb.PROFILE) -> eb.Message:
        req = eb.EvidenceRequest(s, eb.Coverage(expected_pin=pin), nonce=nonce, profile=profile)
        return eb.Message(eb.encode_request(req, media_type), media_type)

    def respond(m: eb.Message, requester: str, on: eb.Book = book) -> eb.Reply:
        return on.respond(m, eb.RespondOptions(authenticated_requester=requester, policy=sharing))[0]

    out: dict = {
        "responder_key": seeded(RESPONDER_LABEL).public_key().hex(),
        "log_keys": [{"iss": cp.log_id, "kid": cp.key_id, "sub": cp.log_id}
                     for cp in book.checkpoints()],
        "exchanges": {},
        "invariance_artifacts_hex": {},
        "invariance_record_set_artifacts_hex": {},
        "other_requests": {},
    }
    exchanges = out["exchanges"]

    # Request C (JSON) and request D (CBOR, another nonce), both by alice.
    req_c = request(subject, pin, "2026-10-12T00:00:10Z/c", eb.MEDIA_TYPE_JSON)
    req_d = request(subject, pin, "2026-10-12T00:00:20Z/d", eb.MEDIA_TYPE_CBOR)
    reply_c, reply_d = respond(req_c, "alice"), respond(req_d, "alice")
    if reply_c.envelope is None or reply_d.envelope is None:
        raise SystemExit("requests C and D were refused")
    exchanges["valid-exchange"] = {"requests": [carry(req_c)], "replies": [carry(reply_c.message)]}
    exchanges["invariance-two-nonces-two-transports"] = {
        "requests": [carry(req_c), carry(req_d)], "replies": [carry(reply_c.message), carry(reply_d.message)]}
    out["invariance_artifacts_hex"]["alice-json-nonce-c"] = reply_c.envelope.artifact.hex()
    out["invariance_artifacts_hex"]["bob-cbor-nonce-d"] = reply_d.envelope.artifact.hex()
    (out_dir / "artifact-alice-json-nonce-c.bin").write_bytes(reply_c.envelope.artifact)
    (out_dir / "artifact-bob-cbor-nonce-d.bin").write_bytes(reply_d.envelope.artifact)

    # Request R, request C in CBOR: Go sends it natively, over MCP and over A2A.
    r = request(subject, pin, "2026-10-12T00:00:10Z/c", eb.MEDIA_TYPE_CBOR)
    for _ in range(3):
        if respond(r, "alice").envelope is None:
            raise SystemExit("request R was refused")

    # The same two variations for a record-set subject: an exchange.
    for name, nonce, media_type, requester in (
            ("exchange-alice-json-nonce-c", "2026-10-12T00:00:10Z/c", eb.MEDIA_TYPE_JSON, "alice"),
            ("exchange-bob-cbor-nonce-d", "2026-10-12T00:00:20Z/d", eb.MEDIA_TYPE_CBOR, "alice")):
        reply = respond(request(eb.Subject("exchange", records[2].record_id), pin, nonce, media_type),
                        requester)
        if reply.envelope is None:
            raise SystemExit(f"exchange request {name} was refused")
        out["invariance_record_set_artifacts_hex"][name] = reply.envelope.artifact.hex()

    # A record this book does not hold: no_such_subject.
    missing = request(eb.Subject("record", hashlib.sha256(b"never recorded").hexdigest()), pin,
                      "2026-10-12T00:00:10Z/c", eb.MEDIA_TYPE_JSON)
    exchanges["missing-evidence-no-such-subject"] = {"requests": [carry(missing)],
                                                     "replies": [carry(respond(missing, "alice").message)]}

    # A profile this book does not implement: request_malformed.
    v9 = request(subject, pin, "2026-10-12T00:00:40Z/v9", eb.MEDIA_TYPE_JSON, "evidence-interop/9")
    exchanges["unsupported-version-refused"] = {"requests": [carry(v9)], "replies": [carry(respond(v9, "alice").message)]}

    # A request that names no profile: request_malformed, saying so.
    none = request(subject, pin, "2026-10-12T00:00:42Z/none", eb.MEDIA_TYPE_JSON, "")
    exchanges["request-without-profile-refused"] = {"requests": [carry(none)], "replies": [carry(respond(none, "alice").message)]}

    # A request whose profile is the empty string: request_malformed, as an identifier this book does not implement.
    # request() leaves an empty profile out, so the octets are written here.
    members = {**json.loads(none.octets), "nonce": "2026-10-12T00:00:44Z/empty", "profile": ""}
    empty = eb.Message(json.dumps(members, sort_keys=True, separators=(",", ":")).encode(), eb.MEDIA_TYPE_JSON)
    exchanges["request-empty-profile-refused"] = {"requests": [carry(empty)], "replies": [carry(respond(empty, "alice").message)]}

    # The requests the envelope mutations are paired with.
    out["other_requests"]["another-record"] = carry(request(eb.Subject("record", records[1].record_id), pin,
                                                            "2026-10-12T00:00:10Z/c", eb.MEDIA_TYPE_JSON))
    out["other_requests"]["another-pin"] = carry(request(subject, earlier.anchor_digest, "2026-10-12T00:00:10Z/c",
                                                         eb.MEDIA_TYPE_JSON))

    # The same request C to a responder whose cost policy declines it.
    declining = open_book("responder", eb.ResponderPolicy(refusal_policy=eb.REFUSAL_POLICY_SPECIFIC, limiter=_LimitNone()))
    exchanges["capacity-exceeded"] = {"requests": [carry(req_c)],
                                      "replies": [carry(respond(req_c, "alice", declining).message)]}
    # A limit is capacity_exceeded; policy_declined is policy: a
    # uniform-policy book that holds no such record.
    uniform = open_book("responder", eb.ResponderPolicy(refusal_policy=eb.REFUSAL_POLICY_UNIFORM))
    exchanges["declined"] = {"requests": [carry(req_c)], "replies": [carry(respond(req_c, "alice", uniform).message)]}

    # A requester's own absence record: request C sent from another book, no reply in a one-minute window.
    requester = open_book("responder")

    def ask(nonce: str, route: str) -> eb.SentRequest:
        return requester.request(eb.EvidenceRequest(subject, eb.Coverage(expected_pin=pin), nonce=nonce, route=route),
                                 "responder")

    def absence_after_window(sent: eb.SentRequest) -> dict:
        clock[0] += timedelta(minutes=2)
        absence = requester.record_absence(sent.record_id, clock[0] - timedelta(seconds=1))
        return carry(eb.Message(absence_statement(absence), eb.MEDIA_TYPE_JSON))

    sent = ask("2026-10-12T00:00:10Z/c", "peer:example-responder")
    exchanges["missing-evidence-recorded-absence"] = {"requests": [carry(sent.message)], "replies": [],
                                                      "absence_record": absence_after_window(sent)}
    # Go sends the next two requests over MCP and A2A, then records their absences.
    via_mcp = ask("2026-10-12T00:00:30Z/m", "mcp:example-responder")
    respond(via_mcp.message, "alice")
    absence_after_window(via_mcp)
    via_a2a = ask("2026-10-12T00:00:30Z/a", "a2a:example-responder")
    respond(via_a2a.message, "alice")
    absence_after_window(via_a2a)

    out["peers_narrowing"] = peers_narrowing(open_book, request)

    # Go writes its maps in key order.
    for name in ("exchanges", "invariance_artifacts_hex", "invariance_record_set_artifacts_hex", "other_requests", "peers_narrowing"):
        out[name] = dict(sorted(out[name].items()))
    Path(out_path).write_bytes(marshal_indent(out, " "))


def peers_narrowing(open_book, request) -> dict:
    """The history_segments "peers" case Go's run writes (peers_narrowing in
    test/interop/responder/main.go): "peers" is read as "counterparties", so a
    record, exchange or correlation subject is answered only to a requester
    every record it names names as its counterparty. For an exchange and for
    a correlation subject: a named counterparty (answered); an authenticated
    outsider, an unauthenticated requester and an empty-string requester
    (refused; Go's requester is a string, so its last two are one request);
    a counterparty of only some of the records (refused)."""
    book = open_book("responder")

    def add(ref: str, counterparty: str, *cites: str) -> str:
        return book.append(eb.Entry("observation", eb.OBSERVED_EVENT, subject_ref=ref, counterparty_ref=counterparty,
                                    links=tuple(eb.Link(eb.CITES, c) for c in cites))).record_id

    # p0 is cited by alice's records only; q0 by alice's and bob's.
    p0 = add("deal-alice", "alice")
    add("p1", "alice", p0)
    q0 = add("q0", "alice")
    add("deal-mixed", "alice", q0)
    add("deal-mixed", "bob", q0)
    pin = book.checkpoint().anchor_digest
    sharing = eb.SharePolicy(history_segments="peers")
    subjects = {"exchange": (eb.Subject("exchange", p0), eb.Subject("exchange", q0)),
                "correlation": (eb.Subject("correlation", "deal-alice"), eb.Subject("correlation", "deal-mixed"))}
    out: dict = {}
    for kind, (own, mixed) in subjects.items():
        for name, requester, subject in (("counterparty", "alice", own), ("outsider", "carol", own),
                                         ("unauthenticated", None, own), ("empty-requester", "", own),
                                         ("mixed", "alice", mixed)):
            m = request(subject, pin, "2026-10-12T00:00:10Z/c", eb.MEDIA_TYPE_JSON)
            reply = book.respond(m, eb.RespondOptions(authenticated_requester=requester, policy=sharing))[0]
            if (reply.envelope is not None) != (name == "counterparty"):
                raise SystemExit(f"peers {kind} {name}: answered={reply.envelope is not None}")
            if reply.envelope is None and json.loads(reply.message.octets)["reason"] != "not_authorized":
                raise SystemExit(f"peers {kind} {name}: refusal is not not_authorized")
            out[f"{kind}-{name}"] = {"requests": [carry(m)], "replies": [carry(reply.message)]}
    return dict(sorted(out.items()))


def absence_statement(record: eb.Record) -> bytes:
    from agent_action_capsule.canonical import jcs

    return jcs(record.header.statement)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        raise SystemExit("usage: responder.py <dir> <out.json>")
    main(sys.argv[1], sys.argv[2])
