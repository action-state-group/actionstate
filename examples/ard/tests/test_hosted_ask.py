# SPDX-License-Identifier: Apache-2.0
"""A hosted seller's HTTP API for evidence requests (evidencebook-skills#1203, ``hosted/evidence_http.py``), driven by the real
signed ``capsulectl http ask`` and ``http poll`` (capsule-cli#843) against a local hosted seller: a book restored from a published
base, capsulectl-deal answering inside the request, the signed refusals the handler makes itself checked against capsulectl's own.

Each test names the Evidence Request -04 responder MUST it meets (agent-action-capsule ``spec/draft-mih-agent-evidence-request-04.md``
at 91c6df7f, "HTTP API" and "Requester Authentication"). The tests need capsulectl (``CAPSULECTL``), capsulectl-deal
(``CAPSULECTL_DEAL``) and the evidencebook checkout (``ARD_EVIDENCEBOOK``): without them a test fails, never skips, since a skipped
test is no check of the API. Tests stay on the folder transport (``ARD_TRANSPORT=wire``): this is a separate door."""
from __future__ import annotations

import base64
import hashlib
import http.client
import json
import uuid
import os
import subprocess
import sys
import threading
import time
from pathlib import Path
from urllib.parse import urlparse

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "hosted"))
import books as bk  # noqa: E402
import evidence_http as eh  # noqa: E402
import _ports  # noqa: E402
import httpsig  # noqa: E402
import state  # noqa: E402
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey, Ed25519PublicKey  # noqa: E402

SELLER = "alder"
CARD_REQUEST = {"coverage": {"min_freshness": 1}, "derivation": "standard_history/6", "profile": "evidence-interop/3",
                "subject": {"full_history": None}}
DEAL_REQUEST = {"coverage": {"min_freshness": "2020-01-01T00:00:00Z"}, "derivation": "deal_adjudicator_copy/1", "subject": {"correlation": "deal-none"}}
STALE_REQUEST = {**CARD_REQUEST, "coverage": {"min_freshness": "2999-01-01T00:00:00Z"}}  # asks for a freshness no card can have
HELD_REQUEST = {**CARD_REQUEST, "derivation": "something_above_the_card/1"}


def _need(name: str) -> str:
    value = os.environ.get(name)
    assert value, f"{name} is not set: these tests drive the real binaries (scripts/skills-check.sh sets it)"
    return value


class FakeAgent:
    """No seller step runs here: the API is the unit under test, not the deal flow."""

    def __init__(self, home):
        self.home = home

    def round(self):
        pass

    def close(self):
        pass


class Seller:
    """A local hosted seller: the book restored from a published base, the evidence API on a real port."""

    def __init__(self, tmp_path: Path, monkeypatch, with_deal: bool = False):
        import flow
        import party as pt
        for name in ("CAPSULECTL", "CAPSULECTL_DEAL", "ARD_EVIDENCEBOOK"):
            _need(name)
        monkeypatch.setenv("ARD_WITNESS", "off")
        self.tmp, self.monkeypatch = tmp_path, monkeypatch
        seed = tmp_path / "seed"
        party = pt.Party(seed, SELLER).create("node", neutral=True, witness=False)
        self.deal_id = self._sample_deal(seed, party) if with_deal else ""
        party.run("tick", "--now")  # a finished checkpoint, so the card request below is answered with an artifact
        # the signed commitment the API reads what it lists from, written where a seed writes it
        party.note(flow.JOINED, {"operator": party.profile, "key_id": party.key_id})
        doc, policy = flow.cm.build(party.node, settings=flow.seller_settings(SELLER))
        out = flow.stage_dir(seed) / "commitments"
        flow.wire.write_atomic(out / doc["lcap"]["policy_uri"], policy)
        flow.wire.write_atomic(out / f"{SELLER}.json", flow.ard.commitment_octets(doc))
        self.store = state.LocalStore(tmp_path / "bucket")
        state.Book(self.store, SELLER, seed).publish_base()
        self.seed_text = (seed / SELLER / "deal" / "signing.seed").read_text().strip()
        self.key_id = party.key_id
        self.port = _ports.free_port()
        self.origin = f"http://127.0.0.1:{self.port}"
        self.clock = time.time
        self.start("inst1")

    @staticmethod
    def _sample_deal(seed: Path, seller) -> str:
        import adjudicator as adj
        import party as pt
        import seed as sd
        from cast import SELLERS, sample_buyer
        named = adj.Adjudicator(seed).create().named()
        buyer = pt.Party(seed, sample_buyer(SELLER)).create("person", neutral=True, witness=False)
        return sd.sample_deal(buyer, seller, SELLERS[SELLER]["price_msat"], named, int(time.time()) + sd.MAKE_S)

    def start(self, instance: str) -> None:
        """A server instance (its own disk) over the same bucket: what a restart or a second Cloud Run instance is."""
        root = self.tmp / instance
        got = self.store.get(f"base/{SELLER}.tar")
        state.unpack(got[0], root / "base")
        self.provider = bk.BookProvider(self.store, SELLER, root, FakeAgent, mode="shared")
        self.provider.reserve = eh.reserve_for(SELLER, lambda: self.clock())  # as server.build_app wires it
        signer = eh.Signer(root / "base" / SELLER / "deal" / "signing.seed")
        # The held path needs a listed derivation that the program holds; no seller file lists one (#4047).
        real = eh.listed_derivations(root / "base" / "stage" / "commitments" / f"{SELLER}.json")
        self.commitment = real
        self.handler = eh.EvidenceHttp(self.provider, SELLER, self.origin, signer, clock=lambda: self.clock(),
                                       listed=lambda: real() | {HELD_REQUEST["derivation"]})

        async def other(scope, receive, send):  # everything outside the API (the MCP app, the public pages) is not under test
            await send({"type": "http.response.start", "status": 404, "headers": []})
            await send({"type": "http.response.body", "body": b""})
        import uvicorn
        if getattr(self, "server", None):
            self.stop()
        self.server = uvicorn.Server(uvicorn.Config(eh.EvidenceRoutes(other, self.handler), host="127.0.0.1", port=self.port, log_level="error"))
        self.thread = threading.Thread(target=self.server.run, daemon=True)
        self.thread.start()
        end = time.monotonic() + 15
        while not self.server.started:
            assert time.monotonic() < end and self.thread.is_alive(), "the local hosted seller did not start"
            time.sleep(0.02)

    def stop(self) -> None:
        self.server.should_exit = True
        self.thread.join(10)

    def http(self, method: str, path: str, body: bytes = b"", headers: dict | None = None):
        c = http.client.HTTPConnection("127.0.0.1", self.port, timeout=60)
        try:
            c.request(method, path, body=body or None, headers=headers or {})
            r = c.getresponse()
            return r.status, {k.lower(): v for k, v in r.getheaders()}, r.read()
        finally:
            c.close()

    def post(self, request, key: Ed25519PrivateKey | None, now: int | None = None, target: str | None = None, media: str = "application/json"):
        body = request if isinstance(request, bytes) else json.dumps(request).encode()
        headers = {"Content-Type": media}
        if key is not None:
            headers |= httpsig.sign(key, "POST", target or self.origin + eh.REQUEST_PATH, body, now=now)
        return self.http("POST", eh.REQUEST_PATH, body, headers)

    def get(self, location: str, key: Ed25519PrivateKey | None):
        headers = httpsig.sign_get(key, self.origin + location) if key is not None else {}
        return self.http("GET", location, headers=headers)

    def decline(self, location: str, key: Ed25519PrivateKey | None = None):
        key = key or httpsig.private_from_seed(self.seed_text)
        path = location + "/decline"
        return self.http("POST", path, b"{}", {"Content-Type": "application/json", **httpsig.sign(key, "POST", self.origin + path, b"{}")})


@pytest.fixture
def seller(tmp_path, monkeypatch):
    s = Seller(tmp_path, monkeypatch)
    yield s
    s.stop()


def requester(tmp_path: Path, name: str = "r1"):
    """A requester key: its seed file (as capsulectl takes it) and the key."""
    seed = os.urandom(32).hex()
    f = tmp_path / f"{name}.seed"
    f.write_text(seed)
    f.chmod(0o600)
    return f, httpsig.private_from_seed(seed)


def req(base: dict, **extra) -> dict:
    return {**base, "nonce": os.urandom(8).hex(), **extra}


def ctl(*args: str, timeout: int = 90) -> tuple[int, dict]:
    done = subprocess.run([_need("CAPSULECTL"), *args], capture_output=True, text=True, timeout=timeout, stdin=subprocess.DEVNULL, check=False)
    try:
        report = json.loads(done.stdout)
    except ValueError:
        report = {"raw": done.stdout, "err": done.stderr}
    return done.returncode, report


def ask(seller: Seller, tmp_path: Path, request: dict, seedfile: Path | None, name: str = "a", via: str = "origin"):
    """The real ``capsulectl http ask`` of the request: (exit code, its report, the reply bytes it wrote or None)."""
    rf, out = tmp_path / f"{name}.req", tmp_path / f"{name}.reply"
    rf.write_text(json.dumps(request))
    where = ["--origin", seller.origin] if via == "origin" else ["--request-url", seller.origin + eh.REQUEST_PATH]
    code, report = ctl("http", "ask", "--request", str(rf), *where, "--output", str(out), "--allow-private-network",
                       *(["--signing-key-file", str(seedfile)] if seedfile else []))
    return code, report, (out.read_bytes() if out.exists() else None), rf


def verify_refusal(reply: bytes, request: bytes, key_id: str, reason: str) -> dict:
    """A signed refusal checked as a requester does ("The Signed Refusal Members"): members, request digest, signature under the
    seller's key, one registered token."""
    doc = json.loads(reply)
    assert set(doc) == {"issued_at", "key_id", "reason", "request_digest", "sig"}, doc
    assert doc["request_digest"] == hashlib.sha256(request).hexdigest() and doc["key_id"] == key_id and doc["reason"] == reason
    Ed25519PublicKey.from_public_bytes(bytes.fromhex(key_id)).verify(
        bytes.fromhex(doc["sig"]), eh.jcs({"issued_at": doc["issued_at"], "reason": reason, "request_digest": doc["request_digest"]}))
    return doc


def no_store(headers: dict) -> None:
    assert headers.get("cache-control") == "no-store", headers


# -- what the commitment lists (#4047) ------------------------------------------------------------------------------------------------


def test_a_key_never_met_gets_each_derivation_the_commitment_lists(seller, tmp_path):
    seller.handler.listed = seller.commitment
    _, key = requester(tmp_path)
    assert seller.commitment()
    for derivation in seller.commitment():
        status, _, reply = seller.post(json.dumps(req(CARD_REQUEST, derivation=derivation)).encode(), key)
        assert status == 200 and "artifact_digest" in json.loads(reply), (derivation, status, reply)


def test_a_derivation_the_commitment_does_not_list_is_refused_and_not_held(seller, tmp_path):
    seller.handler.listed = seller.commitment
    _, key = requester(tmp_path)
    body = json.dumps(req(CARD_REQUEST, derivation="history_card/2")).encode()
    status, _, reply = seller.post(body, key)
    assert status == 200
    verify_refusal(reply, body, seller.key_id, "derivation_unsupported")


def test_a_listed_history_card_2_is_answered_with_the_staples_card_and_the_buyers_book_takes_it(seller, tmp_path):
    """``deal respond`` answers ``history_card/2`` once a commitment lists it (no seller file does): the store's own reader, in the
    buyer's book, checks the answer and records it, and the card is the one the seller's staple carries."""
    import flow
    import party as pt
    seller.handler.listed = lambda: seller.commitment() | {"history_card/2"}
    _, key = requester(tmp_path)
    buyer = pt.Party(tmp_path / "buyer", "maya").create("person", neutral=True, witness=False)
    source, sent, answer = (tmp_path / f"hc2.{n}" for n in ("source", "request", "reply"))
    source.write_text(json.dumps(req({"coverage": {"min_freshness": 1}, "derivation": "history_card/2", "subject": {"full_history": None}})))
    asked = buyer.run("node", "request", "--book", flow.ASK_BOOK, "--request", str(source), "--responder", seller.key_id, "--output", str(sent))
    status, _, reply = seller.post(sent.read_bytes(), key)
    assert status == 200 and "artifact_digest" in json.loads(reply), reply
    answer.write_bytes(reply)
    shop = pt.Party(seller.tmp / "seed", SELLER)
    got = buyer.run("node", "request", "--book", flow.ASK_BOOK, "--response", str(answer), "--for", asked["record_id"],
                    "--responder-key", seller.key_id, "--responder-checkpoint-key", shop.checkpoint_key_id)
    assert got["outcome"] == "artifact", got
    staple = shop.run("standard-history", "staple")["staple"]["reply"]
    card, stapled = (json.loads(base64.urlsafe_b64decode(a + "=" * (-len(a) % 4))) for a in (json.loads(reply)["artifact"], staple["artifact"]))
    assert card.pop("subject") == {"full_history": None} and stapled.pop("subject") == {"checkpoints": None}
    assert card["history"] and card == stapled


def test_only_the_subject_forms_the_manifest_lists_are_answered(tmp_path, monkeypatch):
    s = Seller(tmp_path, monkeypatch, with_deal=True)
    try:
        _, key = requester(tmp_path)
        said = []
        for deal_id in (s.deal_id, "deal-0000000000000000"):
            body = json.dumps(req({"coverage": {"min_freshness": {"size": 1}}, "subject": {"correlation": deal_id}})).encode()
            status, _, reply = s.post(body, key)
            assert status == 200
            doc = verify_refusal(reply, body, s.key_id, "no_such_subject")
            said.append({k: v for k, v in doc.items() if k not in ("issued_at", "request_digest", "sig")})
        assert said[0] == said[1]
        status, _, reply = s.post(req(CARD_REQUEST), key)
        assert status == 200 and "artifact_digest" in json.loads(reply)
    finally:
        s.stop()


# -- the manifest ------------------------------------------------------------------------------------------------------------------------


def test_the_manifest_is_one_static_jcs_object_for_every_caller(seller, tmp_path):
    """MUST serve a manifest at /.well-known/evidence-manifest with request_url, drafts, subject_forms, bindings; the same one to every
    requester; JCS; no-store."""
    a = seller.http("GET", eh.MANIFEST_PATH)
    _, key = requester(tmp_path)
    b = seller.http("GET", eh.MANIFEST_PATH, headers=httpsig.sign_get(key, seller.origin + eh.MANIFEST_PATH))
    assert a[0] == b[0] == 200 and a[2] == b[2] == eh.manifest_bytes(seller.origin)
    assert a[1]["content-type"] == "application/json"
    no_store(a[1])
    doc = json.loads(a[2])
    assert doc == {"bindings": ["http"], "drafts": ["draft-mih-agent-evidence-request-04"], "request_url": seller.origin + "/evidence/request",
                   "requester_auth": "required", "subject_forms": ["full_history"]}
    assert a[2] == eh.jcs(doc)  # byte-equal under JCS, no number or nested map


def test_the_api_is_absent_while_the_switch_is_off(tmp_path, monkeypatch):
    """Default off (Steven's door A is the new surface; deploying is separate): no path answers, the app behind is reached."""
    import server
    monkeypatch.delenv(eh.SWITCH, raising=False)
    assert not eh.enabled({}) and not eh.enabled({eh.SWITCH: "0"}) and eh.enabled({eh.SWITCH: "1"})
    s = Seller(tmp_path, monkeypatch)
    try:
        monkeypatch.setattr(server, "HostedAgent", lambda home, seller: FakeAgent(home))
        app = server.build_app(SELLER, s.store, tmp_path / "inst-off", "http://127.0.0.1:1")
        assert not _wrapped(app), "the evidence routes are in the app with the switch off"
        monkeypatch.setenv(eh.SWITCH, "1")
        assert _wrapped(server.build_app(SELLER, s.store, tmp_path / "inst-on", "http://127.0.0.1:1"))
    finally:
        s.stop()


def _wrapped(app) -> bool:
    seen = set()
    while app is not None and id(app) not in seen:
        seen.add(id(app))
        if isinstance(app, eh.EvidenceRoutes):
            return True
        app = getattr(app, "app", None)
    return False


# -- the request URL: replies --------------------------------------------------------------------------------------------------------------


def test_a_signed_ask_is_answered_200_with_an_artifact_the_client_classifies_as_one(seller, tmp_path):
    """MUST answer a 200 with the request's media type carrying the reply bytes (an artifact response), found through the manifest."""
    seedfile, _ = requester(tmp_path)
    code, report, reply, _ = ask(seller, tmp_path, req(CARD_REQUEST), seedfile)
    assert code == 0 and report["status"] == "answered" and report["outcome"] == "envelope", report
    assert report["request_url"] == seller.origin + eh.REQUEST_PATH and report["manifest_drafts"] == [eh.DRAFT]
    doc = json.loads(reply)
    assert doc["responder"] == seller.key_id and doc["artifact_digest"] and "refusal" not in doc


def test_the_reply_of_a_signed_ask_verifies_offline_under_the_sellers_key(seller, tmp_path):
    """The runbook's check: the request and the reply stapled into one file, verified by capsulectl from the file alone under the
    seller's key (obtained another way), with no network and no profile."""
    seedfile, _ = requester(tmp_path)
    request = req(CARD_REQUEST)
    code, report, reply, rf = ask(seller, tmp_path, request, seedfile)
    assert report["outcome"] == "envelope", report
    staple = tmp_path / "staple.json"
    wrap = lambda octets: {"media_type": "application/json", "octets_text": octets.decode()}  # the bytes sent and received, as they are
    staple.write_text(json.dumps({"history": "standard_history/6", "request": wrap(rf.read_bytes()), "reply": wrap(reply)}))
    code, verified = ctl("verify", "--history", str(staple), "--holder-key", seller.key_id)
    if code != 0:  # the whole report: a pytest assertion message is cut in the CI log (evidencebook#2088)
        pytest.fail("capsulectl verify --history exited %d:\n%s" % (code, json.dumps(verified, indent=2, sort_keys=True)))
    code, wrong = ctl("verify", "--history", str(staple), "--holder-key", "ab" * 32)
    assert code != 0, wrong  # another key's word is not the seller's


def test_a_refusal_is_a_signed_200_at_the_top_level(seller, tmp_path):
    """MUST send a signed refusal for a refusal (a 200, never problem details), as a top-level object ``http ask`` classifies."""
    seedfile, _ = requester(tmp_path)
    request = req(STALE_REQUEST)
    code, report, reply, rf = ask(seller, tmp_path, request, seedfile)
    assert code == 0 and report["status"] == "answered" and report["outcome"] == "refusal", report
    doc = json.loads(reply)
    assert doc["reason"] == "coverage_unsatisfiable" and doc["key_id"] == seller.key_id and "refusal" not in doc
    assert doc["request_digest"] == hashlib.sha256(rf.read_bytes()).hexdigest()
    Ed25519PublicKey.from_public_bytes(bytes.fromhex(seller.key_id)).verify(
        bytes.fromhex(doc["sig"]), eh.jcs({"issued_at": doc["issued_at"], "reason": doc["reason"], "request_digest": doc["request_digest"]}))


def test_the_unwrapping_of_a_deal_shaped_answer_keeps_the_signed_object_and_leaves_a_flat_reply_alone():
    flat = b'{"artifact_digest":"x","sig":"y"}'
    assert eh.top_level(flat) == flat
    assert json.loads(eh.top_level(b'{"refusal":{"reason":"policy_declined","sig":"y"}}')) == {"reason": "policy_declined", "sig": "y"}
    assert json.loads(eh.top_level(b'{"artifact":{"artifact_digest":"d"}}')) == {"artifact_digest": "d"}
    assert eh.top_level(b"not json") == b"not json"


def test_an_unsupported_media_type_is_415_problem_details(seller, tmp_path):
    """MUST answer a request under an unsupported media type 415, as problem details (a transport error, never a refusal)."""
    _, key = requester(tmp_path)
    status, headers, body = seller.post(req(CARD_REQUEST), key, media="text/plain")
    assert status == 415 and headers["content-type"] == "application/problem+json" and json.loads(body)["status"] == 415
    no_store(headers)


# -- requester authentication --------------------------------------------------------------------------------------------------------------


def test_an_unsigned_or_badly_signed_request_gets_a_signed_request_unauthenticated(seller, tmp_path):
    """MUST refuse a signature that does not verify with request_unauthenticated: signed, 200, never the plain-text 401 the client
    would leave pending."""
    request = json.dumps(req(CARD_REQUEST)).encode()
    code, report, reply, rf = ask(seller, tmp_path, req(CARD_REQUEST), None)  # the real client, unsigned
    assert code == 0 and report["outcome"] == "refusal"
    verify_refusal(reply, rf.read_bytes(), seller.key_id, "request_unauthenticated")
    _, key = requester(tmp_path)
    headers = httpsig.sign(key, "POST", seller.origin + eh.REQUEST_PATH, request)
    headers["Content-Digest"] = httpsig.digest_of(b"another body")
    for h in (headers, {**httpsig.sign(key, "POST", seller.origin + eh.REQUEST_PATH, request), "Signature": "sig1=:AAAA:"}):
        status, rh, body = seller.http("POST", eh.REQUEST_PATH, request, {"Content-Type": "application/json", **h})
        assert status == 200
        verify_refusal(body, request, seller.key_id, "request_unauthenticated")
        no_store(rh)


def test_the_signature_must_cover_the_target_uri_the_client_used(seller, tmp_path):
    """The @target-uri is the URL the client signed (a rewritten one, as behind a proxy, does not verify)."""
    _, key = requester(tmp_path)
    request = json.dumps(req(CARD_REQUEST)).encode()
    status, _, body = seller.post(request, key, target="https://other.example/evidence/request")
    assert status == 200
    verify_refusal(body, request, seller.key_id, "request_unauthenticated")


def test_a_signature_outside_the_window_is_refused_but_a_retry_of_an_answered_request_gets_its_reply(seller, tmp_path):
    """MUST judge a request whose bytes were already answered by its digest (the stored reply, byte for byte, without checking the
    time window again); a new request whose `created` is outside the window is request_unauthenticated."""
    _, key = requester(tmp_path)
    request = json.dumps(req(CARD_REQUEST)).encode()
    first = seller.post(request, key)
    assert first[0] == 200
    again = seller.post(request, key, now=int(time.time()) - 3600)  # a retry through a slow intermediary
    assert again[0] == 200 and again[2] == first[2]
    stale = json.dumps(req(CARD_REQUEST)).encode()
    status, _, body = seller.post(stale, key, now=int(time.time()) - 3600)
    verify_refusal(body, stale, seller.key_id, "request_unauthenticated")


def test_the_same_nonce_with_other_bytes_is_a_replay_and_identical_bytes_are_a_retry(seller, tmp_path):
    """MUST NOT treat identical bytes as a replay; different bytes reusing a nonce from the same requester are refused
    request_unauthenticated."""
    _, key = requester(tmp_path)
    one = req(CARD_REQUEST)
    sent = json.dumps(one).encode()
    first, retry = seller.post(sent, key), seller.post(sent, key)
    assert first[2] == retry[2] and json.loads(first[2]).get("artifact_digest")
    other = json.dumps({**one, "coverage": {"min_freshness": 2}}).encode()  # same nonce, different bytes
    status, _, body = seller.post(other, key)
    assert status == 200
    verify_refusal(body, other, seller.key_id, "request_unauthenticated")
    _, other_key = requester(tmp_path, "r2")  # another requester may use that nonce
    assert json.loads(seller.post(other, other_key)[2]).get("artifact_digest")


def test_an_authenticated_request_without_a_nonce_is_request_malformed(seller, tmp_path):
    """MUST refuse an authenticated request without a nonce request_malformed (signed)."""
    _, key = requester(tmp_path)
    request = json.dumps(CARD_REQUEST).encode()
    status, _, body = seller.post(request, key)
    assert status == 200
    verify_refusal(body, request, seller.key_id, "request_malformed")
    junk = b"not json at all"
    verify_refusal(seller.post(junk, key)[2], junk, seller.key_id, "request_malformed")


# -- held requests, 202 and the status resource -----------------------------------------------------------------------------------------


def test_a_held_request_is_202_then_the_status_is_204_until_its_holder_declines(seller, tmp_path):
    """MAY defer: 202 with an opaque Location (not derivable from the request), a retry of the same bytes gets the same Location; the GET
    is signed under the same key (@method, @target-uri), 204 while pending, the reply once there is one (completed through the
    holder's own path); the reply is no-store everywhere. Driven by the real `http ask`, `http poll` and `http poll --wait`."""
    seedfile, key = requester(tmp_path)
    request = req(HELD_REQUEST, deadline=time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + 6)))
    code, report, reply, rf = ask(seller, tmp_path, request, seedfile)
    assert code != 0 and report["status"] == "pending" and report["http_status"] == 202 and reply is None, report
    location = urlparse(report["location"]).path
    token = location.rsplit("/", 1)[1]
    assert location.startswith(eh.STATUS_PATH) and len(token) == 32
    assert token not in hashlib.sha256(rf.read_bytes()).hexdigest() and hashlib.sha256(rf.read_bytes()).hexdigest() not in location
    assert report["retry_after"]
    code2, report2, _, _ = ask(seller, tmp_path, request, seedfile, name="b")  # the same bytes again: the same Location
    assert report2["location"] == report["location"]
    status, headers, _ = seller.get(location, key)
    assert status == 204
    no_store(headers)
    out1 = tmp_path / "poll1.reply"
    code, polled = ctl("http", "poll", "--location", report["location"], "--request", str(rf), "--output", str(out1),
                       "--allow-private-network", "--signing-key-file", str(seedfile))
    assert code != 0 and polled["status"] == "pending" and polled["http_status"] == 204

    def decide():
        time.sleep(1.5)
        assert seller.decline(location)[0] == 200
    t = threading.Thread(target=decide)
    t.start()
    out2 = tmp_path / "poll2.reply"
    code, done = ctl("http", "poll", "--location", report["location"], "--request", str(rf), "--output", str(out2), "--wait",
                     "--allow-private-network", "--signing-key-file", str(seedfile), timeout=120)
    t.join()
    assert code == 0 and done["status"] == "answered" and done["outcome"] == "refusal", done
    doc = verify_refusal(out2.read_bytes(), rf.read_bytes(), seller.key_id, "policy_declined")
    status, headers, body = seller.get(location, key)  # the reply stays at the Location, byte for byte
    assert status == 200 and body == out2.read_bytes() and doc["reason"] == "policy_declined"
    no_store(headers)
    assert seller.post(rf.read_bytes(), key)[2] == body  # and a retry of the POST gets it too


def test_a_status_resource_answers_only_the_key_that_asked(seller, tmp_path):
    """The Location is no control by itself: another key, an unsigned GET and a POST-form signature learn nothing. An unknown token is
    the same 404 as another requester's."""
    seedfile, key = requester(tmp_path)
    code, report, _, rf = ask(seller, tmp_path, req(HELD_REQUEST), seedfile)
    location = urlparse(report["location"]).path
    _, other = requester(tmp_path, "r2")
    unknown = seller.get(eh.STATUS_PATH + "A" * 32, other)
    assert unknown[0] == 404
    foreign = seller.get(location, other)
    assert foreign[0] == 404 and foreign[2] == unknown[2] and foreign[1]["content-type"] == unknown[1]["content-type"]
    assert seller.get(location, None)[0] == 401  # no signature: not answered
    post_form = httpsig.sign(key, "POST", seller.origin + location, b"")
    assert seller.http("GET", location, headers=post_form)[0] == 401  # a signature over a body is not a signature over a GET
    for r in (unknown, foreign):
        no_store(r[1])


def test_only_the_sellers_own_key_decides_a_held_request(seller, tmp_path):
    """Completing a held request is the holder's: a requester's signature (or none) on the decline path is refused."""
    seedfile, key = requester(tmp_path)
    code, report, _, rf = ask(seller, tmp_path, req(HELD_REQUEST), seedfile)
    location = urlparse(report["location"]).path
    assert seller.decline(location, key)[0] == 404
    assert seller.http("POST", location + "/decline", b"{}", {"Content-Type": "application/json"})[0] == 401
    assert seller.get(location, key)[0] == 204  # still pending
    assert seller.decline(location)[0] == 200
    assert seller.decline(location)[0] == 200  # deciding a decided request changes nothing
    assert json.loads(seller.get(location, key)[2])["reason"] == "policy_declined"


def test_a_held_request_survives_a_restart_and_is_read_only_by_its_requester(seller, tmp_path):
    """The status state is in the snapshotted book: a new instance over the same bucket (a restart, a second Cloud Run instance) still
    answers the original requester at the same Location with the same signed bytes."""
    seedfile, key = requester(tmp_path)
    code, report, _, rf = ask(seller, tmp_path, req(HELD_REQUEST), seedfile)
    location = urlparse(report["location"]).path
    assert seller.decline(location)[0] == 200
    before = seller.get(location, key)
    seller.start("inst2")  # a new instance restores the book from the bucket
    after = seller.get(location, key)
    assert after[0] == 200 and after[2] == before[2]
    _, other = requester(tmp_path, "r2")
    assert seller.get(location, other)[0] == 404


# -- size and growth -------------------------------------------------------------------------------------------------------------------


def test_a_request_or_reply_too_large_is_a_signed_capacity_exceeded(seller, tmp_path, monkeypatch):
    """MUST refuse an answer of a size it will not serve with capacity_exceeded (signed), kept for the requester to narrow the range; a
    request over the limit likewise."""
    seedfile, key = requester(tmp_path)
    big = json.dumps({**req(CARD_REQUEST), "pad": "x" * (eh.MAX_BODY + 1)}).encode()
    verify_refusal(seller.post(big, key)[2], big, seller.key_id, "capacity_exceeded")
    monkeypatch.setattr(eh, "MAX_REPLY", 100)  # the artifact is larger than the seller will serve
    request = req(CARD_REQUEST)
    code, report, reply, rf = ask(seller, tmp_path, request, seedfile)
    assert code == 0 and report["outcome"] == "refusal", report
    verify_refusal(reply, rf.read_bytes(), seller.key_id, "capacity_exceeded")
    again = seller.post(rf.read_bytes(), key)  # the stored reply is the refusal: the retry is byte-equal
    assert again[2] == reply


def test_a_book_past_its_size_limit_answers_a_retryable_503_and_stores_nothing(seller, tmp_path, monkeypatch):
    """The snapshot would pass the book's size limit: nothing is stored, so no refusal can be kept for a retry to get again; the
    answer is a transport error to retry (problem details with Retry-After), never a refusal a retry may contradict."""
    _, key = requester(tmp_path)
    body = json.dumps(req(CARD_REQUEST)).encode()
    with monkeypatch.context() as m:
        m.setattr(bk, "MAX_BOOK_BYTES", 1)
        status, headers, _ = seller.post(body, key)
    assert status == 503 and headers["content-type"] == "application/problem+json" and headers.get("retry-after")
    no_store(headers)
    assert json.loads(seller.post(body, key)[2]).get("artifact_digest")  # the same bytes, room again: answered


def test_growth_from_requests_is_bounded_per_requester_and_in_total(seller, tmp_path, monkeypatch):
    """Each new request is a record in the book: past the per-requester and total daily bounds, a signed capacity_exceeded
    (a retry of an answered request is still served from its stored reply)."""
    monkeypatch.setattr(eh, "MAX_NEW_PER_REQUESTER_DAY", 2)
    _, key = requester(tmp_path)
    sent = [json.dumps(req(CARD_REQUEST)).encode() for _ in range(3)]
    answers = [seller.post(b, key)[2] for b in sent]
    assert json.loads(answers[0]).get("artifact_digest") and json.loads(answers[1]).get("artifact_digest")
    verify_refusal(answers[2], sent[2], seller.key_id, "capacity_exceeded")
    assert seller.post(sent[0], key)[2] == answers[0]
    _, other = requester(tmp_path, "r2")  # the bound is per requester
    assert json.loads(seller.post(json.dumps(req(CARD_REQUEST)).encode(), other)[2]).get("artifact_digest")
    monkeypatch.setattr(eh, "MAX_NEW_PER_DAY", 3)
    last = json.dumps(req(CARD_REQUEST)).encode()
    verify_refusal(seller.post(last, other)[2], last, seller.key_id, "capacity_exceeded")


def test_a_stored_reply_is_kept_24_hours_after_the_later_of_its_storing_and_the_deadline_then_dropped(seller, tmp_path):
    """MUST return the reply byte for byte until at least 24 hours after the later of when it was stored and the request's deadline;
    afterwards the files go (the snapshot does not grow for ever) and a GET is 404."""
    seedfile, key = requester(tmp_path)
    deadline = time.time() + 3600
    request = req(HELD_REQUEST, deadline=time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(deadline)))
    code, report, _, rf = ask(seller, tmp_path, request, seedfile)
    location = urlparse(report["location"]).path
    assert seller.decline(location)[0] == 200
    real = seller.clock
    seller.clock = lambda: deadline + 23 * 3600  # inside the retention
    assert seller.get(location, key)[0] == 200
    seller.clock = lambda: deadline + 25 * 3600
    assert seller.get(location, key)[0] == 404
    left = list((seller.provider.root / "books" / "shared" / SELLER / eh.STATE_DIR).iterdir())
    assert left == [], left
    seller.clock = real


def test_a_held_request_without_a_deadline_is_kept_24_hours_from_when_its_reply_was_stored(seller, tmp_path):
    """MUST keep the reply until 24 h after the later of its storing and the deadline: a request with no deadline, declined two days
    after it was asked, is still readable the day after the decline."""
    seedfile, key = requester(tmp_path)
    code, report, _, _ = ask(seller, tmp_path, req(HELD_REQUEST), seedfile)
    location = urlparse(report["location"]).path
    real, start = seller.clock, time.time()
    seller.clock = lambda: start + 2 * 86400
    assert seller.decline(location)[0] == 200
    seller.clock = lambda: start + 2 * 86400 + 23 * 3600
    assert seller.get(location, key)[0] == 200
    seller.clock = lambda: start + 2 * 86400 + 25 * 3600
    assert seller.get(location, key)[0] == 404
    seller.clock = real


def test_two_requesters_may_each_ask_the_same_public_request_bytes(seller, tmp_path):
    """A second requester signing the same bytes is not a replay: each is authenticated on its own, gets its own reply and its own
    status resource (a nonce reused for other bytes by one requester is the replay, tested above)."""
    body = json.dumps(req(CARD_REQUEST)).encode()
    _, k1 = requester(tmp_path, "a")
    _, k2 = requester(tmp_path, "b")
    first, second = seller.post(body, k1), seller.post(body, k2)
    assert first[0] == second[0] == 200
    assert json.loads(first[2]).get("artifact_digest") and json.loads(second[2]).get("artifact_digest")
    held = json.dumps(req(HELD_REQUEST)).encode()
    a, b = seller.post(held, k1), seller.post(held, k2)
    assert a[0] == b[0] == 202 and a[1]["location"] != b[1]["location"]
    assert seller.get(b[1]["location"], k1)[0] == 404  # and the status resources stay with their own key
    assert seller.decline(a[1]["location"])[0] == 200  # deciding A's request decides only A's: B waits for its own decision
    assert seller.get(a[1]["location"], k1)[0] == 200 and seller.get(b[1]["location"], k2)[0] == 204
    _, k3 = requester(tmp_path, "c")
    third = seller.post(held, k3)  # a third key asking the same decided bytes holds its own request
    assert third[0] == 202 and third[1]["location"] not in (a[1]["location"], b[1]["location"])
    assert seller.decline(b[1]["location"])[0] == 200 and seller.get(b[1]["location"], k2)[0] == 200
    assert seller.get(third[1]["location"], k3)[0] == 204 and seller.decline(third[1]["location"])[0] == 200
    assert json.loads(seller.get(third[1]["location"], k3)[2])["reason"] == "policy_declined"
    again = seller.post(held, k1)  # the same signer, nonce and bytes: its stored reply
    assert again[0] == 200 and again[2] == seller.get(a[1]["location"], k1)[2]


def test_a_capacity_refusal_is_kept_so_a_retry_never_turns_into_an_artifact(seller, tmp_path, monkeypatch):
    """MUST answer an identical retry with the same bytes: a request refused for the day's limit gets that refusal again after room
    is freed."""
    monkeypatch.setattr(eh, "MAX_NEW_PER_REQUESTER_DAY", 1)
    _, key = requester(tmp_path)
    ok = json.dumps(req(CARD_REQUEST)).encode()
    refused = json.dumps(req(CARD_REQUEST)).encode()
    assert json.loads(seller.post(ok, key)[2]).get("artifact_digest")
    first = seller.post(refused, key)[2]
    verify_refusal(first, refused, seller.key_id, "capacity_exceeded")
    monkeypatch.setattr(eh, "MAX_NEW_PER_REQUESTER_DAY", 50)
    assert seller.post(refused, key)[2] == first


def test_a_deal_adjudicators_copy_and_a_far_off_deadline_are_refused_here(seller, tmp_path):
    """The adjudicator's copy of a deal is no envelope this API carries: derivation_unsupported, signed. A deadline past the horizon
    would pin the book for good: capacity_exceeded, signed."""
    _, key = requester(tmp_path)
    deal = json.dumps(req(DEAL_REQUEST)).encode()
    verify_refusal(seller.post(deal, key)[2], deal, seller.key_id, "derivation_unsupported")
    far = json.dumps(req(CARD_REQUEST, deadline="9999-12-31T23:59:59Z")).encode()
    verify_refusal(seller.post(far, key)[2], far, seller.key_id, "capacity_exceeded")
    real, start = seller.clock, time.time()
    seller.clock = lambda: start + 25 * 3600  # the refusal ages out 24 h after it was made, not at the year 9999
    seller.post(json.dumps(req(CARD_REQUEST)).encode(), key)
    kept = [json.loads(f.read_text())["digest"] for f in (seller.provider.root / "books" / "shared" / SELLER / eh.STATE_DIR).glob("r-*.json")]
    assert eh.request_digest(far) not in kept
    seller.clock = real


def test_a_media_type_with_parameters_is_415_and_a_204_has_no_content_length(seller, tmp_path):
    """The media type is compared exactly (no parameters); a 204 carries no Content-Length (RFC 9110 8.6)."""
    seedfile, key = requester(tmp_path)
    for media in ("application/json; charset=utf-8", "Application/JSON"):
        assert seller.post(req(CARD_REQUEST), key, media=media)[0] == 415
    code, report, _, _ = ask(seller, tmp_path, req(HELD_REQUEST), seedfile)
    status, headers, body = seller.get(urlparse(report["location"]).path, key)
    assert status == 204 and body == b"" and "content-length" not in headers


def test_an_early_refusal_by_the_ip_limits_is_no_store_too():
    """The limits in front of the API answer 413 before it sees a request: that answer is no-store as well."""
    import asyncio
    import hostlimits
    sent = []

    async def send(msg):
        sent.append(msg)

    async def app(scope, receive, send):  # never reached
        raise AssertionError("the limits must answer first")
    scope = {"type": "http", "path": eh.REQUEST_PATH, "method": "POST", "client": ("203.0.113.9", 1),
             "headers": [(b"content-length", str(hostlimits.MAX_BODY + 1).encode())]}
    asyncio.run(hostlimits.IpLimits(app)(scope, None, send))
    start = sent[0]
    assert start["status"] == 413 and (b"cache-control", b"no-store") in start["headers"]


def test_other_writes_cannot_take_the_room_a_held_requests_decline_needs(seller, tmp_path, monkeypatch):
    """After a 202 the book fills up (another requester's writes): the commit layer keeps the held request's reserve free, so the
    other writes are refused (a retryable 503) and the holder's decline is still written and read back at the same Location."""
    seedfile, key = requester(tmp_path)
    code, report, _, rf = ask(seller, tmp_path, req(HELD_REQUEST), seedfile)
    location = urlparse(report["location"]).path
    home = seller.provider.root / "books" / "shared"
    used = len(state.pack(home, state.seller_paths(SELLER)))
    monkeypatch.setattr(bk, "MAX_BOOK_BYTES", used + eh.PENDING_RESERVE // 2)  # room for a reply, not for the reserve and more
    _, other = requester(tmp_path, "r2")
    status, headers, _ = seller.post(req(CARD_REQUEST), other)
    assert status == 503 and headers.get("retry-after")
    assert seller.get(location, key)[0] == 204
    assert seller.decline(location)[0] == 200
    status, _, body = seller.get(location, key)
    assert status == 200 and json.loads(body)["reason"] == "policy_declined"


def test_a_restarted_instances_startup_stamp_is_kept_and_leaves_the_declines_room(seller, tmp_path, monkeypatch):
    """A new instance restores the book and its agent stamps at startup (the card is published again). That commit runs under the whole
    limit (the witness already took the stamp, so it is never refused), and the extra stamp room the reserve keeps beside each pending
    request means the holder's decline is still written afterwards."""
    seedfile, key = requester(tmp_path)
    code, report, _, rf = ask(seller, tmp_path, req(HELD_REQUEST), seedfile)
    location = urlparse(report["location"]).path
    used = len(state.pack(seller.provider.root / "books" / "shared", state.seller_paths(SELLER)))
    monkeypatch.setattr(bk, "MAX_BOOK_BYTES", used + eh.PENDING_RESERVE // 2)

    class Stamping(FakeAgent):  # what the seller's agent does on startup: a stamp that fits the limit, not the limit less the reserve
        def __init__(self, home):
            super().__init__(home)
            (Path(home) / SELLER / "startup-stamp").write_bytes(b"x" * (eh.PENDING_RESERVE // 4))
    seller.start("inst2")
    seller.provider.make_agent = Stamping
    assert seller.get(location, key)[0] == 204  # the stamp is committed, not refused
    seller.provider.make_agent = FakeAgent
    assert seller.decline(location)[0] == 200
    assert json.loads(seller.get(location, key)[2])["reason"] == "policy_declined"


def test_the_reserve_keeps_one_stamps_room_beside_each_pending_request():
    assert eh._reserved(0) == 0
    assert eh._reserved(1) == eh.PENDING_RESERVE + eh.STAMP_ROOM and eh._reserved(3) == 3 * eh.PENDING_RESERVE + eh.STAMP_ROOM
    assert eh._reserved(2, stamps=False) == 2 * eh.PENDING_RESERVE  # the commit that completes a hold: the stamps already took their room


def test_an_answer_leaves_no_file_in_the_sellers_snapshot(tmp_path):
    class Party:
        def run_by(self, _until, *args):
            out = Path(args[args.index("--output") + 1])
            out.write_bytes(b"answer")
            Path(f"{out}.anchor.json").write_bytes(b"{}")  # `deal respond` writes it beside a History card
            return {}

    api = eh.EvidenceHttp.__new__(eh.EvidenceHttp)
    api.seller, api._party = SELLER, lambda _home: Party()
    for _ in range(2):
        assert api._respond(tmp_path, b"{}", "r1") == ({}, b"answer", b"{}")
    assert [f for f in tmp_path.rglob("*") if f.is_file()] == []


def test_two_holds_and_two_restarts_still_leave_each_decline_its_room(seller, tmp_path, monkeypatch):
    """Each restart's stamp is committed under the whole limit and eats the stamp room; completing a hold must not need that room back,
    or the first decline of two would be refused and the hold stuck."""
    a_seed, a_key = requester(tmp_path)
    _, report_a, _, _ = ask(seller, tmp_path, req(HELD_REQUEST), a_seed)
    b_dir = tmp_path / "b"
    b_dir.mkdir()
    b_seed, b_key = requester(b_dir)
    _, report_b, _, _ = ask(seller, b_dir, req(HELD_REQUEST), b_seed)
    loc_a, loc_b = urlparse(report_a["location"]).path, urlparse(report_b["location"]).path
    used = len(state.pack(seller.provider.root / "books" / "shared", state.seller_paths(SELLER)))
    monkeypatch.setattr(bk, "MAX_BOOK_BYTES", used + 2 * eh.PENDING_RESERVE + eh.STAMP_ROOM)

    class Stamping(FakeAgent):
        def __init__(self, home):
            super().__init__(home)
            Path(home, SELLER, f"stamp-{uuid.uuid4().hex}").write_bytes(b"x" * (eh.PENDING_RESERVE // 2))
    for name in ("inst2", "inst3"):
        seller.start(name)
        seller.provider.make_agent = Stamping
        assert seller.get(loc_a, a_key)[0] == 204
    seller.provider.make_agent = FakeAgent
    assert seller.decline(loc_a)[0] == 200
    with pytest.raises(state.TooLarge):  # an ordinary write after the first decision may not take the stamp room back
        seller.provider.serve("x", False, lambda home: Path(home, SELLER, "other").write_bytes(b"x" * (eh.STAMP_ROOM // 2 + eh.PENDING_RESERVE)))
    class Writing(FakeAgent):  # the seller's own step in a retried decision, which finished no hold: it may not use the stamp room either
        def round(self):
            Path(self.home, SELLER, "late").write_bytes(b"x" * (eh.STAMP_ROOM // 2 + eh.PENDING_RESERVE))
    seller.start("inst4")
    seller.provider.make_agent = Writing
    assert seller.decline(loc_a)[0] == 503
    seller.start("inst5")
    seller.provider.make_agent = FakeAgent
    assert seller.decline(loc_b)[0] == 200
    assert json.loads(seller.get(loc_a, a_key)[2])["reason"] == "policy_declined"
    assert json.loads(seller.get(loc_b, b_key)[2])["reason"] == "policy_declined"


# -- the pieces --------------------------------------------------------------------------------------------------------------------------


def test_the_handlers_refusal_is_the_one_capsulectl_signs(seller, tmp_path):
    """The Python signer and capsulectl sign the same input: a refusal capsulectl wrote verifies under the handler's rule, and the
    handler's under capsulectl's (the real client's `request --response` check is the runbook's)."""
    seedfile, key = requester(tmp_path)
    code, report, reply, rf = ask(seller, tmp_path, req(CARD_REQUEST, subject={"checkpoints": None}), seedfile)
    assert report["outcome"] == "refusal"
    theirs = verify_refusal(reply, rf.read_bytes(), seller.key_id, json.loads(reply)["reason"])
    mine = json.loads(eh.Signer(seller.provider.root / "base" / SELLER / "deal" / "signing.seed").refusal(rf.read_bytes(), theirs["reason"], 0))
    assert set(mine) == set(theirs) and mine["key_id"] == theirs["key_id"] and mine["request_digest"] == theirs["request_digest"]


def test_the_status_path_takes_only_its_own_forms(seller, tmp_path):
    _, key = requester(tmp_path)
    assert seller.http("POST", eh.STATUS_PATH + "A" * 32)[0] == 405
    assert seller.http("GET", eh.REQUEST_PATH)[0] == 405 and seller.http("POST", eh.MANIFEST_PATH)[0] == 405
    assert seller.get(eh.STATUS_PATH + "short", key)[0] == 404
    assert seller.get(eh.STATUS_PATH + "A" * 32 + "/x", key)[0] == 405


def test_a_409_in_the_pending_rows_status_field_marks_the_agent_refused_never_its_words(capsys):
    """#1788: ``HostedAgent._watched`` reads the pending row's ``http_status``, not the witness's words in its text."""
    import server
    agent = object.__new__(server.HostedAgent)  # as the class default says: built without __init__
    agent.seller = "alder"
    row = {"checkpoint": 3, "reason": "witness_error"}
    watched = agent._watched("tick", lambda **kw: {"pending": [{**row, "http_status": 409, "text": "x"}]})
    watched()
    assert agent.refused is True
    agent.refused = False
    for pending in ({**row, "http_status": 502, "text": "(HTTP 409)"}, {**row, "reason": "witness_timeout", "text": "x"}):
        agent._watched("tick", lambda p=pending, **kw: {"pending": [p]})()
        assert agent.refused is False, pending  # another status (whatever the words), or another reason: no refusal
    # a witness_error row with no status field is from a capsulectl-deal older than v0.1.15: taken for a 409, so the book
    # is not committed
    agent._watched("tick", lambda **kw: {"pending": [{**row, "text": "the witness answered (HTTP 502)"}]})()
    assert agent.refused is True
    assert "witness pending: alder: tick: checkpoint 3: witness_error" in capsys.readouterr().out


def test_a_nonce_over_the_limit_is_refused_and_nothing_is_kept_for_it(seller, tmp_path):
    """#3229: a kept record holds the nonce, so an unbounded one let refusals fill the store."""
    _, key = requester(tmp_path)
    over = json.dumps(req(CARD_REQUEST, nonce="n" * (eh.MAX_NONCE + 1))).encode()
    verify_refusal(seller.post(over, key)[2], over, seller.key_id, "request_malformed")
    at = json.dumps(req(CARD_REQUEST, nonce="n" * eh.MAX_NONCE)).encode()
    assert json.loads(seller.post(at, key)[2]).get("artifact_digest")


def test_the_full_set_of_kept_refusals_leaves_the_store_room_for_asks(tmp_path):
    """The worst the API keeps for refusals (every record at the longest nonce, all escapes) is a small part of its size bound."""
    store = eh.Store(tmp_path, "alder", time.time)
    signer_reply = b"r" * 512  # a signed refusal is five short members
    for i in range(eh.MAX_KEPT_REFUSALS):
        nonce = "\U0001F600" * eh.MAX_NONCE
        rec = {"id": eh.Store.rid("k" * 64, str(i)), "digest": "d" * 64, "requester": "k" * 64, "nonce": nonce,
               "token": f"{i:032}", "at": time.time(), "deadline": None, "state": "pending", "refused": True}
        store.add_nonce("k" * 64, nonce + str(i), "d" * 64)
        store.add(rec)
        store.finish(rec, signer_reply)
    assert store.used() < (eh.MAX_STORED_BYTES - eh.MAX_REPLY) // 4


def _get(port: int, path: str, method: str = "GET"):
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=30)
    try:
        conn.request(method, path)
        r = conn.getresponse()
        return r.status, dict(r.getheaders()), r.read()
    finally:
        conn.close()


def test_the_file_beside_a_card_is_served_to_anyone(seller, tmp_path):
    """`deal admit --card` reads a card's age from the file `deal respond` writes beside it, which the answer never carries (#4161)."""
    seedfile, _ = requester(tmp_path)
    code, report, reply, _ = ask(seller, tmp_path, req(CARD_REQUEST), seedfile)
    assert code == 0 and report["outcome"] == "envelope", report
    digest = eh.anchor_of(reply)
    status, _, body = _get(seller.port, f"{eh.ANCHOR_PATH}{digest}.json")
    assert status == 200
    checkpoint = json.loads(body)["x-standard-history/v0"]["as_of"]["checkpoint"]
    assert hashlib.sha256(bytes.fromhex(checkpoint)).hexdigest() == digest  # the checkpoint the card is as of
    seller.start("inst2")  # another instance has it too
    assert _get(seller.port, f"{eh.ANCHOR_PATH}{digest}.json")[2] == body
    for path in (f"{digest}", f"{'0' * 64}.json", "../base/kestrel.tar", f"{digest}.json/x"):
        assert _get(seller.port, eh.ANCHOR_PATH + path)[0] == 404, path
    assert _get(seller.port, f"{eh.ANCHOR_PATH}{digest}.json", "POST")[0] == 405


def _anchor_api(store):
    api = eh.EvidenceHttp.__new__(eh.EvidenceHttp)
    api.seller, api.origin, api.provider = SELLER, "https://s.example", type("P", (), {"store": store})()
    return api


DIGEST = "a" * 64
ANCHORED = json.dumps({"anchor": {"digest": DIGEST}}).encode()
BARE = json.dumps({"x-standard-history/v0": {"as_of": {}}}).encode()
STAMPED = json.dumps({"x-standard-history-anchor-witness/v0": {}}).encode()


def test_a_receipt_that_comes_later_replaces_the_bare_checkpoint_and_nothing_replaces_a_receipt(tmp_path):
    api = _anchor_api(state.LocalStore(tmp_path))
    seen = []
    for anchor in (BARE, STAMPED, BARE, json.dumps({"x-standard-history-anchor-witness/v0": {"b": 1}}).encode()):
        assert api._keep_anchor(ANCHORED, anchor)
        seen.append(api.anchor(f"{DIGEST}.json").body)
    assert seen == [BARE, STAMPED, STAMPED, STAMPED]


def test_a_receipt_is_not_lost_to_an_instance_that_wrote_the_bare_checkpoint_first(tmp_path):
    class Raced(state.LocalStore):
        def put(self, name, data, if_generation_match):
            if data == STAMPED and self.generation(name) == 0:  # the other instance is in between the read and this write
                super().put(name, BARE, 0)
            return super().put(name, data, if_generation_match)

    api = _anchor_api(Raced(tmp_path))
    assert api._keep_anchor(ANCHORED, STAMPED)
    assert api.anchor(f"{DIGEST}.json").body == STAMPED


def test_a_file_the_bucket_did_not_take_is_tried_again_with_the_stored_reply(tmp_path, capsys):
    class Flaky(state.LocalStore):
        down = True

        def get(self, name):
            if self.down:
                raise RuntimeError("bucket down at /secret/path")
            return super().get(name)

    bucket = Flaky(tmp_path)
    api = _anchor_api(bucket)
    stored = eh._reply(200, ANCHORED)._replace(anchor=STAMPED)
    first = api._published(stored)
    assert (first.status, first.body) == (200, ANCHORED) and "Link" not in first.headers  # no address that serves nothing
    assert api.anchor(f"{DIGEST}.json").status == 503
    assert capsys.readouterr().out == "anchor not kept: RuntimeError\n"
    bucket.down = False
    again = api._published(stored)
    assert again.headers["Link"] == f'<https://s.example/evidence/anchors/{DIGEST}.json>; rel="related"'
    assert api.anchor(f"{DIGEST}.json").body == STAMPED
    assert "Link" not in api._published(eh._reply(200, ANCHORED)).headers  # a card with no file beside it


def test_a_slow_bucket_does_not_hold_the_answer_back(monkeypatch):
    go = threading.Event()
    api = _anchor_api(None)
    api._keep_anchor = lambda _reply, _anchor: go.wait(20)
    monkeypatch.setattr(eh, "ANCHOR_WAIT_S", 0.05)
    out = api._published(eh._reply(200, ANCHORED)._replace(anchor=STAMPED))
    go.set()
    assert out.body == ANCHORED and "Link" not in out.headers


def test_the_file_is_put_in_the_bucket_after_the_book_is_let_go(seller, tmp_path):
    """A slow bucket never holds the book: other requests are answered meanwhile."""
    held = []
    keep = seller.handler._keep_anchor

    def look(reply, anchor):
        held.extend(e.lock.locked() for e in seller.provider._loaded.values())
        return keep(reply, anchor)

    seller.handler._keep_anchor = look
    seedfile, _ = requester(tmp_path)
    request = req(CARD_REQUEST)
    code, _, reply, _ = ask(seller, tmp_path, request, seedfile)
    assert code == 0 and held == [False]
    (Path(seller.store.root) / f"anchors__{SELLER}__{eh.anchor_of(reply)}.json").unlink()
    code, _, again, _ = ask(seller, tmp_path, request, seedfile, name="b")  # the stored reply, asked for again, puts it back
    assert code == 0 and again == reply
