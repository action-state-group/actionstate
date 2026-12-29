# SPDX-License-Identifier: Apache-2.0
"""The hosted seller's HTTP API for evidence requests (Evidence Request -04, "HTTP API" and "Requester Authentication"; the
agent-action-capsule draft at commit 91c6df7f): a static manifest, one request URL, and the status resources of requests it holds.

Off unless ``ARD_HOSTED_EVIDENCE_HTTP`` is ``1`` (:func:`enabled`): a seller without it serves none of these paths. The client side is
capsulectl's ``http ask`` and ``http poll`` (capsule-cli#843). Deploying the switch on a live seller is a separate decision.

What a request goes through (DESIGN.md 3: all work happens inside the request):

* The POST must carry an RFC 9421 signature (:mod:`httpsig`) under the requester's key. A request that does not verify, or whose
  ``created`` is outside the window and is not a retry, gets a signed ``request_unauthenticated`` refusal; one that is too large, or
  that would take the book past its bounds, a signed ``capacity_exceeded``. Those are answered with no book work: the seller's key
  is the base's (the shared book is forked from it), read once.
* Everything else runs under the book's lock through :meth:`books.BookProvider.serve`: the stored reply of an identical request (a
  retry, whatever the clock says), the replay check on the ``nonce``, the bounds, then capsulectl's ``deal respond``. Its answer
  (an artifact or a refusal) is a 200; a held request ("ask me", which only the holder's own decision completes) is a 202 with an
  opaque ``Location``. The state of every request lives in ``<seller>/http-ask`` of the snapshotted book, so it commits with the
  answer and an answer never leaves before it does.
* The status resource answers only the key that asked (a GET signed over ``@method`` and ``@target-uri``): 204 while pending, the
  reply once there is one, 404 for any other key and for an unknown or expired token alike.
* A History card's age is read from a second file, which the answer never carries (interop-profile-v3 6.2.2): the signed checkpoint
  the card is as of and its witness receipt. ``deal respond`` writes it beside the answer; it is kept as an object of its own and
  served to anyone at ``/evidence/anchors/<the answer's anchor digest>.json`` (#4161), which the answer's ``Link`` header names. It
  holds hashes, a size and times.
* A held request is completed by its holder: a POST to ``<Location>/decline`` signed by the seller's own key runs ``deal decline``
  in the book and stores the signed refusal at the same ``Location``.

Every response, the manifest included, carries ``Cache-Control: no-store``."""
from __future__ import annotations

import asyncio
import hashlib
import json
import os
import re
import secrets
import threading
import time
import uuid
from datetime import datetime, timezone
from pathlib import Path
from typing import Callable, NamedTuple

import httpsig

SWITCH = "ARD_HOSTED_EVIDENCE_HTTP"
MANIFEST_PATH = "/.well-known/evidence-manifest"
REQUEST_PATH = "/evidence/request"
STATUS_PATH = "/evidence/status/"
ANCHOR_PATH = "/evidence/anchors/"
MEDIA = "application/json"
DRAFT = "draft-mih-agent-evidence-request-04"
#: The subject forms answered over HTTP: the standard History card. An adjudicator's copy of a deal stays on the wire (its answer is no
#: signed envelope the draft's HTTP API can carry), and is refused ``derivation_unsupported`` here.
ADJUDICATOR_COPY = "deal_adjudicator_copy/1"
SUBJECT_FORMS = ["full_history"]  #: the manifest's list; any other subject is refused ``no_such_subject``
STATE_DIR = "http-ask"

MAX_BODY = 64 << 10  #: a request larger than this is refused ``capacity_exceeded`` (read no further than MAX_READ)
MAX_READ = 1 << 20
ANCHOR_WAIT_S = 5  #: how long an answer waits for the file beside its card to reach the bucket
MAX_ANCHOR = 64 << 10  #: a larger anchor file is not kept: the card is then answered without one
MAX_REPLY = 1 << 20  #: a reply larger than this is replaced, in the store and on the wire, by a signed ``capacity_exceeded``
RETENTION_S = 24 * 3600  #: a stored reply is kept until this long after the later of when it was stored and the request's deadline
PENDING_NO_DEADLINE_S = 7 * 24 * 3600  #: a held request that names no deadline is kept this long from the request
RETRY_AFTER_S = 5
MAX_KEPT_REFUSALS = 200  #: refusals this API made itself and keeps for a retry (a flood past it is refused unkept, never allowed to grow the book)
MAX_NONCE = 256  #: a longer nonce is ``request_malformed``, unkept: it bounds every record, so kept refusals cannot fill the store
MAX_DEADLINE_S = 7 * 86400  #: a request naming a deadline further off is refused (its reply would be kept 24 h past it)
PENDING_RESERVE = 64 << 10  #: room each held request keeps in the book's size limit for its final reply
STAMP_ROOM = 256 << 10  #: room kept besides, while a request is held, for the stamps instances make when they start (a few KiB each)
#: Bounds on the book's growth from this API (each answer is a record in capsulectl's journal, each request a few files here)
MAX_NEW_PER_REQUESTER_DAY = 20
MAX_NEW_PER_DAY = 200
MAX_STORED_BYTES = 8 << 20
LOCK_S = 60  #: a capsulectl verb is killed after this long

PROBLEM = "application/problem+json"
_TOKEN = re.compile(r"[A-Za-z0-9_-]{32}")
_DIGEST = re.compile(r"[0-9a-f]{64}")


def enabled(env=os.environ) -> bool:
    return env.get(SWITCH) == "1"


class Reply(NamedTuple):
    status: int
    headers: dict[str, str]
    body: bytes
    anchor: bytes | None = None  #: the file beside a card, for :meth:`EvidenceHttp._published`; never sent with the reply


def _reply(status: int, body: bytes = b"", ctype: str | None = None, **headers: str) -> Reply:
    h = {"Cache-Control": "no-store", **{k.replace("_", "-"): v for k, v in headers.items()}}
    if body:
        h["Content-Type"] = ctype or MEDIA
    return Reply(status, h, body)


def problem(status: int, title: str, **headers: str) -> Reply:
    """A transport error as RFC 9457 problem details. Never a refusal: a requester must not depend on it."""
    return _reply(status, json.dumps({"title": title, "status": status}).encode(), PROBLEM, **headers)


def jcs(obj) -> bytes:
    import rfc8785
    return rfc8785.dumps(obj)


def manifest_bytes(origin: str) -> bytes:
    """The manifest: the same bytes for every caller (it depends on the configured origin and nothing else), JCS."""
    return jcs({"bindings": ["http"], "drafts": [DRAFT], "request_url": origin.rstrip("/") + REQUEST_PATH,
                "requester_auth": "required", "subject_forms": SUBJECT_FORMS})


def anchor_of(reply: bytes) -> str:
    """The digest of the checkpoint an answer's card is as of, "" for a refusal or an answer that names none."""
    try:
        digest = json.loads(reply)["anchor"]["digest"]
    except (ValueError, KeyError, TypeError):
        return ""
    return digest if isinstance(digest, str) and _DIGEST.fullmatch(digest) else ""


def _receipted(anchor: bytes) -> bool:
    """Whether an anchor file carries a witness receipt, not the checkpoint alone."""
    import party as pt
    try:
        doc = json.loads(anchor)
        return pt.CARD_ANCHOR_WITNESS in doc or bool(doc["x-standard-history/v0"]["as_of"].get("receipts"))
    except (ValueError, KeyError, TypeError, AttributeError):
        return False


def request_digest(octets: bytes) -> str:
    return hashlib.sha256(octets).hexdigest()


class Signer:
    """The seller's record key, for the refusals this API makes itself (no capsulectl verb signs ``request_unauthenticated`` or
    ``capacity_exceeded`` for a request it never ran). The format is the signed refusal of the draft: ``issued_at``, ``reason`` and
    ``request_digest`` are signed (JCS, Ed25519, hex), ``key_id`` and ``sig`` are not."""

    def __init__(self, seed_file: Path):
        from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
        self.key = Ed25519PrivateKey.from_private_bytes(bytes.fromhex(Path(seed_file).read_text().strip()))
        self.key_id = httpsig.key_id_of(self.key)

    def refusal(self, octets: bytes, reason: str, now: float | None = None) -> bytes:
        return self.refusal_of(request_digest(octets), reason, now)

    def refusal_of(self, digest: str, reason: str, now: float | None = None) -> bytes:
        at = datetime.fromtimestamp(time.time() if now is None else now, timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
        sig = self.key.sign(jcs({"issued_at": at, "reason": reason, "request_digest": digest})).hex()
        return jcs({"issued_at": at, "key_id": self.key_id, "reason": reason, "request_digest": digest, "sig": sig})


def top_level(reply: bytes) -> bytes:
    """A reply in the reply position of the draft: ``artifact_digest`` or ``reason`` at the top level. ``deal respond`` writes a deal-
    shaped answer nested one level down (``{"refusal": {...}}``, ``{"artifact": {...}}``), which ``http ask`` does not classify as a
    reply; the member inside is the reply (the signed object itself, unchanged), so it is what is stored and sent."""
    try:
        doc = json.loads(reply)
    except ValueError:
        return reply
    if isinstance(doc, dict) and len(doc) == 1:
        (name, inner), = doc.items()
        if name in ("refusal", "artifact") and isinstance(inner, dict):
            return json.dumps(inner, separators=(",", ":"), sort_keys=True).encode()
    return reply


class Store:
    """The API's state in the book's ``<seller>/http-ask`` (so it is snapshotted and committed with each answer).

    A request is kept per requester: ``r-<id>.json`` (``id`` is the hash of the requester and the request digest: another key asking
    the same bytes is another request) holds its requester, nonce, token, time, deadline, and state ``pending`` or ``done``;
    ``r-<id>.reply``: its reply bytes; ``r-<id>.anchor``: the file beside its card; ``t-<token>``: the id a status URL names; ``n-<hash>``: a nonce seen from a requester, with the
    digest of the request that used it."""

    def __init__(self, home: Path, seller: str, clock: Callable[[], float] = time.time):
        self.dir, self.clock = Path(home) / seller / STATE_DIR, clock

    def _write(self, name: str, data: bytes) -> None:
        self.dir.mkdir(parents=True, exist_ok=True)
        tmp = self.dir / f".{name}.{uuid.uuid4().hex}"
        tmp.write_bytes(data)
        tmp.replace(self.dir / name)

    def _json(self, name: str) -> dict | None:
        try:
            return json.loads((self.dir / name).read_text())
        except (OSError, ValueError):
            return None

    @staticmethod
    def rid(requester: str, digest: str) -> str:
        return hashlib.sha256(f"{requester}\0{digest}".encode()).hexdigest()

    def request(self, rid: str) -> dict | None:
        return self._json(f"r-{rid}.json")

    def save(self, rec: dict) -> None:
        self._write(f"r-{rec['id']}.json", json.dumps(rec, sort_keys=True).encode())

    def reply(self, rid: str) -> bytes | None:
        try:
            return (self.dir / f"r-{rid}.reply").read_bytes()
        except OSError:
            return None

    def hold_anchor(self, rid: str, anchor: bytes) -> None:
        self._write(f"r-{rid}.anchor", anchor)

    def anchor(self, rid: str) -> bytes | None:
        """The file beside the reply's card, if there is one."""
        try:
            return (self.dir / f"r-{rid}.anchor").read_bytes()
        except OSError:
            return None

    def finish(self, rec: dict, reply: bytes) -> None:
        """Store the reply, then mark the request done (a stop in between leaves it pending, never done without its reply)."""
        self._write(f"r-{rec['id']}.reply", reply)
        rec.update(state="done", stored_at=self.clock())
        self.save(rec)

    def token_id(self, token: str) -> str | None:
        try:
            rid = (self.dir / f"t-{token}").read_text()
        except OSError:
            return None
        return rid if _DIGEST.fullmatch(rid) else None

    def add(self, rec: dict) -> None:
        self._write(f"t-{rec['token']}", rec["id"].encode())
        self.save(rec)

    @staticmethod
    def _nonce_name(requester: str, nonce: str) -> str:
        return "n-" + hashlib.sha256(f"{requester}\0{nonce}".encode()).hexdigest()[:40]

    def nonce_digest(self, requester: str, nonce: str) -> str | None:
        n = self._json(self._nonce_name(requester, nonce))
        return n.get("digest") if n else None

    def add_nonce(self, requester: str, nonce: str, digest: str) -> None:
        self._write(self._nonce_name(requester, nonce), json.dumps({"digest": digest}).encode())

    def expires_at(self, rec: dict) -> float:
        """A reply is kept until RETENTION_S after the later of its storing and the request's deadline; a request still pending is kept
        until RETENTION_S after its deadline, or PENDING_NO_DEADLINE_S after the request when it names none."""
        if rec.get("state") == "done":
            return max(rec.get("stored_at") or rec["at"], rec.get("deadline") or 0) + RETENTION_S
        return rec["deadline"] + RETENTION_S if rec.get("deadline") else rec["at"] + PENDING_NO_DEADLINE_S

    def records(self) -> list[dict]:
        out = []
        for f in sorted(self.dir.glob("r-*.json")) if self.dir.is_dir() else []:
            rec = self._json(f.name)
            if rec and _DIGEST.fullmatch(str(rec.get("id", ""))):
                out.append(rec)
        return out

    def prune(self) -> None:
        """Delete what the retention rule no longer requires (a reply the server MUST keep is never deleted here), the nonces of
        the requests deleted with them, and any file no record names."""
        now = self.clock()
        keep_digests, keep_tokens, keep_nonces = set(), set(), set()
        for rec in self.records():
            if self.expires_at(rec) > now:
                keep_digests.add(rec["id"])
                keep_tokens.add(rec["token"])
                keep_nonces.add(self._nonce_name(rec["requester"], rec["nonce"]))
        for f in list(self.dir.iterdir()) if self.dir.is_dir() else []:
            n = f.name
            if n.startswith("."):  # a write that stopped part way
                f.unlink(missing_ok=True)
            elif (m := re.fullmatch(r"r-([0-9a-f]{64})\.(json|reply|anchor)", n)) and m.group(1) not in keep_digests:
                f.unlink(missing_ok=True)
            elif n.startswith("t-") and n[2:] not in keep_tokens:
                f.unlink(missing_ok=True)
            elif n.startswith("n-") and n not in keep_nonces:
                f.unlink(missing_ok=True)

    def used(self) -> int:
        return sum(f.stat().st_size for f in self.dir.iterdir() if f.is_file()) if self.dir.is_dir() else 0

    def over_bounds(self, requester: str) -> bool:
        """Whether one more new request would take this API past its bounds on the book's growth."""
        since = self.clock() - 86400
        recent = [r for r in self.records() if r["at"] > since and not r.get("refused")]
        return (len(recent) >= MAX_NEW_PER_DAY or sum(1 for r in recent if r["requester"] == requester) >= MAX_NEW_PER_REQUESTER_DAY
                or self.used() + MAX_REPLY + MAX_ANCHOR > MAX_STORED_BYTES)

    def pending(self) -> int:
        return sum(1 for r in self.records() if r["state"] == "pending")

    def refusals_kept(self) -> int:
        return sum(1 for r in self.records() if r.get("refused"))


def listed_derivations(commitment: Path) -> Callable[[], frozenset[str]]:
    """The derivations the commitment at ``commitment`` lists; none when the file is missing."""
    def read() -> frozenset[str]:
        if not commitment.is_file():
            return frozenset()
        return frozenset(json.loads(commitment.read_bytes())["answers"]["derivations"])
    return read


class EvidenceHttp:
    """The handler: :meth:`post`, :meth:`status` and :meth:`decide` are synchronous (a request's work holds the book's lock for its
    length, DESIGN.md 3); :class:`EvidenceRoutes` runs them in a thread."""

    def __init__(self, provider, seller: str, origin: str, signer: Signer, clock: Callable[[], float] = time.time,
                 key_limiter=None, *, listed: Callable[[], frozenset[str]]):
        import hostlimits as limits
        self.listed = listed  # the derivations the seller's signed commitment lists
        self.provider, self.seller, self.origin, self.signer, self.clock = provider, seller, origin.rstrip("/"), signer, clock
        self.key_limiter = key_limiter or limits.RateLimiter(limits.KEY_PER_MIN)
        self.manifest = manifest_bytes(origin)

    # -- the manifest -------------------------------------------------------------------------------

    def get_manifest(self) -> Reply:
        return _reply(200, self.manifest, MEDIA)

    # -- the request URL ----------------------------------------------------------------------------

    def _refused(self, octets: bytes, reason: str) -> Reply:
        return _reply(200, self.signer.refusal(octets, reason, self.clock()), MEDIA)

    def post(self, target: str, headers: dict[str, str], body: bytes) -> Reply:
        if headers.get("content-type", "") != MEDIA:  # the request's media type exactly, no parameters
            return problem(415, "unsupported media type")
        if len(body) > MAX_BODY:
            return self._refused(body, "capacity_exceeded")
        try:
            requester = httpsig.verify("POST", target, body, headers, skew=None)  # a retry is judged by its digest, below
            created = httpsig.created_of(headers)
        except httpsig.BadSignature:
            return self._refused(body, "request_unauthenticated")
        try:
            doc = json.loads(body)
        except ValueError:
            doc = None
        nonce = doc.get("nonce") if isinstance(doc, dict) else None
        if not isinstance(nonce, str) or not 0 < len(nonce) <= MAX_NONCE:  # an authenticated request MUST carry a nonce
            return self._refused(body, "request_malformed")
        digest = request_digest(body)
        subject = doc.get("subject")
        derivation = doc.get("derivation")
        # Only what is published is answered, decided from the request alone and before the book is touched: the subject forms
        # the manifest lists, and the derivations the seller's commitment lists. The adjudicator's copy of a deal is on the wire
        # only (its answer is no envelope this API carries), so no commitment lists it here.
        if isinstance(derivation, str) and derivation and derivation not in self.listed():
            return self._refused(body, "derivation_unsupported")
        if not (isinstance(subject, dict) and len(subject) == 1 and next(iter(subject)) in SUBJECT_FORMS):
            return self._refused(body, "no_such_subject")

        def work(home: Path) -> Reply:
            store = Store(home, self.seller, self.clock)
            store.prune()
            rec = store.request(Store.rid(requester, digest))
            if rec is not None:  # a retry: the stored reply, or the same Location, whatever the clock says
                return self._answer(store, rec)
            if abs(self.clock() - created) > httpsig.SKEW_S:
                return self._refused(body, "request_unauthenticated")
            seen = store.nonce_digest(requester, nonce)
            if seen is not None and seen != digest:  # a nonce this requester used for other bytes: a replay
                return self._refused(body, "request_unauthenticated")
            deadline = _epoch(doc.get("deadline"))
            if deadline is not None and deadline > self.clock() + MAX_DEADLINE_S:  # keeping its reply would pin the store for good
                return self._keep_refusal(store, requester, nonce, digest, doc, body, "capacity_exceeded")
            if store.over_bounds(requester) or _headroom(home, self.seller) < MAX_REPLY + MAX_ANCHOR + _reserved(store.pending() + 1):
                return self._keep_refusal(store, requester, nonce, digest, doc, body, "capacity_exceeded")
            return self._run(home, store, requester, nonce, digest, doc, body)
        return self._published(self._serve(requester, work, body))

    def _serve(self, requester: str, work, octets: bytes | None, completes_hold=None) -> Reply:
        import books as bk
        import state
        if not self.key_limiter.allow(requester):
            return problem(429, "too many requests", Retry_After=str(RETRY_AFTER_S))
        try:
            return self.provider.serve(requester, False, work, completes_hold=completes_hold)
        except bk.Busy:
            return problem(503, "busy, retry later", Retry_After=str(RETRY_AFTER_S))
        except state.TooLarge:  # the book would pass its size limit: nothing was stored, so no refusal can be kept for a retry (the book is reloaded)
            return problem(503, "the book is full", Retry_After=str(RETRY_AFTER_S))
        except bk.NoBook:
            return problem(404, "no such request")
        except bk.Unavailable:
            return problem(503, "unavailable, retry", Retry_After=str(RETRY_AFTER_S))

    def _party(self, home: Path):
        import party as pt
        return pt.Party(home, self.seller)

    # -- the file beside a card -----------------------------------------------------------------------

    def _anchor_object(self, digest: str) -> str:
        return f"anchors/{self.seller}/{digest}.json"

    def _keep_anchor(self, reply: bytes, anchor: bytes) -> bool:
        """Keep the file ``deal respond`` wrote beside a card; whether it is kept. A checkpoint first answered before its witness did
        gets its receipt with a later answer; one that has a receipt is left as it is. A failure never costs the asker the answer."""
        import state
        name = self._anchor_object(anchor_of(reply))
        try:
            for _ in range(3):
                had = self.provider.store.get(name)
                if had is not None and (_receipted(had[0]) or not _receipted(anchor)):
                    return True
                try:
                    self.provider.store.put(name, anchor, had[1] if had else 0)
                    return True
                except state.Conflict:  # another instance wrote it meanwhile: read again whether that one has the receipt
                    continue
            print("anchor not kept: Conflict", flush=True)
        except Exception as exc:  # noqa: BLE001 -- the class only: a message can name a path
            print(f"anchor not kept: {type(exc).__name__}", flush=True)
        return False

    def anchor(self, name: str) -> Reply:
        """The kept file for ``<digest>.json``, to anyone: no book is touched."""
        digest = name.removesuffix(".json")
        if name == digest or not _DIGEST.fullmatch(digest):
            return problem(404, "no such file")
        try:
            got = self.provider.store.get(self._anchor_object(digest))
        except Exception:  # noqa: BLE001
            return problem(503, "unavailable, retry", Retry_After=str(RETRY_AFTER_S))
        return _reply(200, got[0], MEDIA) if got else problem(404, "no such file")

    def _published(self, reply: Reply) -> Reply:
        """A reply once the book is committed and its lock released: the file beside its card is put in the bucket, and the reply says
        where it is only when it is there. A bucket that does not take it is tried again when the reply is asked for again."""
        if reply.anchor is None:
            return reply
        kept: list[bool] = []
        t = threading.Thread(target=lambda: kept.append(self._keep_anchor(reply.body, reply.anchor)), daemon=True)
        t.start()
        t.join(ANCHOR_WAIT_S)  # the committed answer goes out in time whatever the bucket does; the write goes on
        link = {"Link": f'<{self.origin}{ANCHOR_PATH}{anchor_of(reply.body)}.json>; rel="related"'} if kept == [True] else {}
        return Reply(reply.status, {**reply.headers, **link}, reply.body)

    def _respond(self, home: Path, request: bytes, requester: str) -> tuple[dict, bytes | None, bytes | None]:
        """``deal respond`` on the request: its outcome record, the reply it wrote (None for a held request) and the file beside a
        History card (None when there is none)."""
        party = self._party(home)
        d = Path(home) / self.seller / STATE_DIR
        d.mkdir(parents=True, exist_ok=True)
        f, out = d / f".req-{uuid.uuid4().hex}", d / f".out-{uuid.uuid4().hex}"
        beside = out.with_name(out.name + ".anchor.json")
        f.write_bytes(request)
        try:
            got = party.run_by(time.monotonic() + LOCK_S, "respond", "--request", str(f), "--requester", requester, "--output", str(out))
            return got, *(p.read_bytes() if p.is_file() else None for p in (out, beside))
        finally:
            f.unlink(missing_ok=True)
            out.unlink(missing_ok=True)
            beside.unlink(missing_ok=True)

    def _new(self, store: Store, requester: str, nonce: str, digest: str, doc: dict, **more) -> dict:
        if more.get("refused"):  # a refusal ages out 24 h after it was made, whatever deadline the request named
            doc = {k: v for k, v in doc.items() if k != "deadline"}
        rec = {"id": Store.rid(requester, digest), "digest": digest, "requester": requester, "nonce": nonce,
               "token": secrets.token_urlsafe(24), "at": self.clock(), "deadline": _epoch(doc.get("deadline")), "state": "pending", **more}
        store.add_nonce(requester, nonce, digest)
        store.add(rec)
        return rec

    def _keep_refusal(self, store: Store, requester: str, nonce: str, digest: str, doc: dict, body: bytes, reason: str) -> Reply:
        """A refusal this API makes for an authenticated request, kept like any reply so that a retry gets the same bytes (a refusal
        never turns into an artifact because room was freed meanwhile); past :data:`MAX_KEPT_REFUSALS` it is sent and not kept."""
        if store.refusals_kept() >= MAX_KEPT_REFUSALS:  # none can be kept: a retryable error, never a refusal that a retry may contradict
            return problem(503, "busy, retry later", Retry_After=str(RETRY_AFTER_S))
        rec = self._new(store, requester, nonce, digest, doc, refused=True)
        store.finish(rec, self.signer.refusal(body, reason, self.clock()))
        return self._answer(store, rec)

    def _decline(self, home: Path, digest: str, requester: str) -> bytes:
        """``deal decline`` of the request ``requester`` holds under ``digest`` (a hold is per requester key and digest): the signed
        refusal it writes."""
        party = self._party(home)
        d = Path(home) / self.seller / STATE_DIR
        d.mkdir(parents=True, exist_ok=True)
        out = d / f".out-{uuid.uuid4().hex}"
        try:
            party.run_by(time.monotonic() + LOCK_S, "decline", "--request-digest", digest, "--requester", requester, "--output", str(out))
            return out.read_bytes()
        finally:
            out.unlink(missing_ok=True)

    def _run(self, home: Path, store: Store, requester: str, nonce: str, digest: str, doc: dict, body: bytes) -> Reply:
        got, reply, anchor = self._respond(home, body, requester)
        if reply is None or got.get("outcome") not in ("artifact", "refusal"):  # held: only its holder's decision completes it
            return self._answer(store, self._new(store, requester, nonce, digest, doc))
        reply = top_level(reply)
        if not _is_reply(reply):  # an answer the draft's HTTP API cannot carry as a reply: refused, not left to look pending
            return self._keep_refusal(store, requester, nonce, digest, doc, body, "derivation_unsupported")
        if len(reply) > MAX_REPLY:  # past the size this seller serves: its own signed capacity_exceeded
            return self._keep_refusal(store, requester, nonce, digest, doc, body, "capacity_exceeded")
        rec = self._new(store, requester, nonce, digest, doc)
        if anchor is not None and anchor_of(reply) and len(anchor) <= MAX_ANCHOR:
            store.hold_anchor(rec["id"], anchor)  # with the reply, for as long as it is kept (_published)
        store.finish(rec, reply)
        return self._answer(store, rec)

    def _answer(self, store: Store, rec: dict) -> Reply:
        if rec["state"] == "done":
            stored = store.reply(rec["id"])
            if stored is not None:
                return _reply(200, stored, MEDIA)._replace(anchor=store.anchor(rec["id"]))
        return _reply(202, b"", Location=STATUS_PATH + rec["token"], Retry_After=str(RETRY_AFTER_S))

    # -- the status resource ------------------------------------------------------------------------

    def status(self, token: str, target: str, headers: dict[str, str]) -> Reply:
        try:
            requester = httpsig.verify_get(target, headers)
        except httpsig.BadSignature:
            return problem(401, "a signed GET is required")
        if not _TOKEN.fullmatch(token):
            return problem(404, "no such status resource")

        def work(home: Path) -> Reply:
            store = Store(home, self.seller, self.clock)
            store.prune()
            rid = store.token_id(token)
            rec = store.request(rid) if rid else None
            if rec is None or rec["requester"] != requester or rec["token"] != token:  # no other key learns anything of it
                return problem(404, "no such status resource")
            if rec["state"] == "done" and store.reply(rid) is not None:
                return self._answer(store, rec)
            return _reply(204, b"", Retry_After=str(RETRY_AFTER_S))
        return self._published(self._serve(requester, work, None))

    # -- the holder's decision ----------------------------------------------------------------------

    def decide(self, token: str, target: str, headers: dict[str, str], body: bytes) -> Reply:
        """``POST <Location>/decline``, signed by the seller's own key: ``deal decline`` the held request and store its signed
        refusal at the same ``Location``."""
        try:
            holder = httpsig.verify("POST", target, body, headers)
        except httpsig.BadSignature:
            return problem(401, "a signed POST is required")
        if holder != self.signer.key_id or not _TOKEN.fullmatch(token):
            return problem(404, "no such status resource")
        completed = False  # whether this request finished a hold: only then may its commit go without the stamp room

        def work(home: Path) -> Reply:
            nonlocal completed
            store = Store(home, self.seller, self.clock)
            store.prune()
            rid = store.token_id(token)
            rec = store.request(rid) if rid else None
            if rec is None:
                return problem(404, "no such status resource")
            if rec["state"] == "pending":
                reply = self._decline(home, rec["digest"], rec["requester"])
                reply = top_level(reply)
                store.finish(rec, reply if _is_reply(reply) and len(reply) <= MAX_REPLY else
                             self.signer.refusal_of(rec["digest"], "policy_declined", self.clock()))
                completed = True
            return _reply(200, b"{}", MEDIA)
        return self._serve(holder, work, None, completes_hold=lambda: completed)


def reserve_for(seller: str, clock: Callable[[], float] = time.time) -> Callable[[Path], int]:
    """The book's reserve (``BookProvider.reserve``): PENDING_RESERVE for each held request still waiting for its holder, so that no
    other write can take the room a decline needs."""
    return Reserve(seller, clock)


def _is_reply(octets: bytes) -> bool:
    """Whether the bytes carry a top-level ``artifact_digest`` (an artifact response) or ``reason`` (a signed refusal): what ``http ask``
    takes for a reply."""
    try:
        doc = json.loads(octets)
    except ValueError:
        return False
    return isinstance(doc, dict) and ("artifact_digest" in doc) != ("reason" in doc)


def _reserved(pending: int, stamps: bool = True) -> int:
    """What the book keeps free for ``pending`` held requests: PENDING_RESERVE each, and STAMP_ROOM more while any waits, for the stamps
    restarted instances make when they build their agent (that commit runs under the whole limit, so only this extra room keeps the
    replies' room). The commit that completes a hold passes ``stamps=False``: the stamps already took their room, and its own reserve,
    which the decision releases, is what holds the reply."""
    return PENDING_RESERVE * pending + (STAMP_ROOM if stamps and pending else 0)


class Reserve:
    """``BookProvider.reserve`` for one seller; ``completes_hold`` is the one commit of a holder's decision (``serve(completes_hold=True)``)."""

    def __init__(self, seller: str, clock: Callable[[], float]):
        self.seller, self.clock = seller, clock

    def __call__(self, home: Path, completes_hold: bool = False) -> int:
        return _reserved(Store(home, self.seller, self.clock).pending(), stamps=not completes_hold)


def _headroom(home: Path, seller: str) -> int:
    """Bytes the book may still grow by before its snapshot passes its limit (the files' sizes stand for the tar's): a new request is
    admitted only with room left for its reply, so a held request's final answer is never the one that does not fit."""
    import books as bk
    import state
    total = 0
    for rel in state.seller_paths(seller):
        root = Path(home) / rel
        total += sum(f.stat().st_size for f in ([root] if root.is_file() else root.rglob("*") if root.is_dir() else []) if f.is_file())
    return bk.MAX_BOOK_BYTES - total


def _epoch(text) -> float | None:
    if not isinstance(text, str):
        return None
    try:
        return datetime.fromisoformat(text.replace("Z", "+00:00")).timestamp()
    except ValueError:
        return None


class EvidenceRoutes:
    """ASGI: the evidence API's paths go to the handler; everything else to the app behind it. The target URI a signature is
    checked over is the URL the requester used: ``https`` for a configured public host, else ``http`` (the same rule as
    :class:`seller_mcp._Signed`, since TLS ends in front of the container)."""

    def __init__(self, app, handler: EvidenceHttp, public_hosts: tuple[str, ...] = ()):
        self.app, self.handler, self.public_hosts = app, handler, tuple(public_hosts)

    async def __call__(self, scope, receive, send):
        path = scope.get("path", "")
        if scope["type"] != "http" or not (path in (MANIFEST_PATH, REQUEST_PATH) or path.startswith((STATUS_PATH, ANCHOR_PATH))):
            return await self.app(scope, receive, send)
        method = scope["method"]
        headers = {k.decode().lower(): v.decode() for k, v in scope["headers"]}
        host = headers.get("host", "")
        if self.public_hosts and host.lower() not in self.public_hosts and not _local(host):
            return await _send(send, problem(421, "invalid Host header"))
        scheme = "https" if host.lower() in self.public_hosts else "http"
        query = scope.get("query_string", b"").decode()
        target = f"{scheme}://{host}{path}" + (f"?{query}" if query else "")
        if path == MANIFEST_PATH:
            reply = self.handler.get_manifest() if method == "GET" else problem(405, "method not allowed", Allow="GET")
        elif path == REQUEST_PATH:
            reply = await self._post(receive, headers, target) if method == "POST" else problem(405, "method not allowed", Allow="POST")
        elif path.startswith(ANCHOR_PATH):
            reply = await asyncio.to_thread(self.handler.anchor, path[len(ANCHOR_PATH):]) if method == "GET" else problem(
                405, "method not allowed", Allow="GET")
        else:
            rest = path[len(STATUS_PATH):]
            if method == "GET" and "/" not in rest:
                reply = await asyncio.to_thread(self.handler.status, rest, target, headers)
            elif method == "POST" and rest.endswith("/decline") and rest.count("/") == 1:
                body = await _body(receive)
                reply = problem(413, "too large") if body is None else await asyncio.to_thread(
                    self.handler.decide, rest.split("/")[0], target, headers, body)
            else:
                reply = problem(405, "method not allowed")
        await _send(send, reply)

    async def _post(self, receive, headers, target) -> Reply:
        body = await _body(receive)
        if body is None:
            return problem(413, "the request is too large")
        return await asyncio.to_thread(self.handler.post, target, headers, body)


def _local(host: str) -> bool:
    h = host.lower()
    return h in ("127.0.0.1", "localhost", "[::1]") or h.startswith(("127.0.0.1:", "localhost:", "[::1]:"))


async def _body(receive) -> bytes | None:
    parts, size, more = [], 0, True
    while more:  # no more than MAX_READ is read, before anything is judged
        msg = await receive()
        chunk = msg.get("body", b"")
        size += len(chunk)
        if size > MAX_READ:
            return None
        parts.append(chunk)
        more = msg.get("more_body", False)
    return b"".join(parts)


async def _send(send, reply: Reply) -> None:
    headers = [(k.lower().encode(), v.encode()) for k, v in reply.headers.items()]
    if reply.status != 204:  # a 204 carries no Content-Length (RFC 9110 8.6)
        headers.append((b"content-length", str(len(reply.body)).encode()))
    await send({"type": "http.response.start", "status": reply.status, "headers": headers})
    await send({"type": "http.response.body", "body": reply.body})
