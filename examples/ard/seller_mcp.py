# SPDX-License-Identifier: Apache-2.0
"""A seller's MCP endpoint: the door through which a buyer hands the seller its deal files and fetches the seller's.

Streamable-HTTP MCP on 127.0.0.1 (the demo's sellers run on this computer; :data:`stage.MCP_PORTS`), served by the stage
beside the seller's ``ard.json`` origin. The tools only carry files: each is a capsulectl file (an offer, an agreement, a
leg, a statement, a dispute) or a small sidecar (``from``, ``ref``), whole and unread. The receiver checks them as it
always has (``deal receive``); nothing here looks inside a signed file.

``deal_put``       buyer to seller: the file goes into the seller's inbox ``wire/<seller>/``, which its loop reads.
``deal_list``      the seller's outbox for one buyer: the (deal id, kind) of each file it has for that buyer.
``deal_get``       one file of that outbox.
``deal_withdraw``  the buyer takes an offer back, unless the seller has claimed it (:func:`wire.withdraw`).
``deal_allowance`` how many more deals this seller takes from the signing key now: ``{}`` here, where there is no such limit; a
                   hosted seller answers its per-key limit (``hosted/endpoint.py``, DESIGN.md 3d).
``ard_get``        a page of the seller's own ARD origin (its ``/.well-known/ard.json`` entry and its signed commitment
                   under ``/commitments/``), so a buyer that found this endpoint through DNS reads the seller's own entry
                   from the endpoint DNS returned.

Who may call (Ethan's decision of 2026-11-29: the buyer signs each HTTP request with its own deal key, the seller verifies
it with the ``key_id`` in the offer and binds it to the deal): every HTTP request carries an Ed25519 message signature
(:mod:`httpsig`) and a request without a valid one is answered 401 before any tool runs. The signing key is then bound to
a deal id by the first call that names it, and every later call for that deal must come from the same key:

- ``from`` (the sidecar naming where the seller answers) binds the deal to the caller's key and the buyer name it states;
- ``offer`` must carry, as its own ``key_id``, the key that signed the request (the buyer's offer is signed under its deal
  key, so the file proves which key made it), and binds the deal if ``from`` did not;
- any other file, ``deal_get`` and ``deal_withdraw`` need the caller's key to be the deal's bound key;
- ``deal_list(buyer)`` answers only the deals bound to the caller's key under that buyer name;
- scenario B (:mod:`seller_b`): ``ask`` binds like ``from`` and must name the caller's key as the one the seller's
  offer goes to; ``counter`` and ``accept`` carry the caller's own file and need the deal's bound key, which the seller
  binds to its own offers and the counters it answers (:meth:`SellerEndpoint.bind`).

``from`` and ``ref`` stay unsigned claims; this binds them to the deal's key, not to anything a capsule proves."""
from __future__ import annotations

import contextvars
import functools
import hashlib
import json
import os
import re
import socket
import sys
import threading
import time
from pathlib import Path
from typing import Callable
from urllib.parse import urlsplit

import httpsig
import r1
import wire
from cast import ADJUDICATOR
from party import Refused
from acp import evidence as acp_evidence
from acp import session as acp_session
from ucp import ap2 as ucp_ap2
from ucp import catalog as ucp_catalog
from ucp import checkout as ucp_checkout
from ucp import profile as ucp_profile
from ucp import seller as ucp_seller

#: The most a file may be: capsulectl's files are a few kilobytes.
MAX_BYTES = 1 << 20
#: The most an HTTP request may be: a file, its JSON and MCP envelope, and room for the tool call's other members.
MAX_REQUEST = 2 * MAX_BYTES + (1 << 16)
#: What a refused call answers with, ahead of the reason.
REFUSED = "REFUSED:"

#: The key_id (64 hex) that signed the HTTP request being served, set by :class:`_Signed` for the length of the request.
CALLER: contextvars.ContextVar[str | None] = contextvars.ContextVar("seller_mcp_caller", default=None)
#: What :class:`_Signed` verified of that request: ``{method, target, headers, body}``, kept with an order (:mod:`ucp.signed`).
SIGNED: contextvars.ContextVar[dict | None] = contextvars.ContextVar("seller_mcp_signed", default=None)
KEY_ID = re.compile(r"[0-9a-f]{64}")
RECORD_PATH = re.compile(re.escape(ucp_checkout.RECORDS) + r"/(" + ucp_checkout.TERMS_NAME + "|" + ucp_checkout.DEAL_ID.pattern
                         + r"(?:-evt_[0-9a-f]{12}|-ids)?)\.json")


def offer_signer(doc: dict) -> str | None:
    """The key an offer file says it is signed under: the ``key_id`` of its ``record`` (evidencebook
    ``xdealv1.Pair``: ``{"record": {..., "signature", "key_id"}, "agent_input": ...}``, the key ``deal receive`` has the
    Capsule verified under). It is the full Ed25519 public key in hex. A stamped file (``deal agree --out``, scenario
    B's acceptance: ``{"record": {"header", "payload", "record": {..., "key_id"}}, "stamp_proof"}``) carries the signed
    record one level down."""
    record = doc.get("record")
    if isinstance(record, dict) and isinstance(record.get("record"), dict) and "key_id" not in record:
        record = record["record"]
    key = record.get("key_id") if isinstance(record, dict) else None
    return key if isinstance(key, str) else None


#: Building an endpoint's app and config sets up logging, which is not safe in two threads at once: one setup flushes
#: a handler the other has not finished making ("'StreamHandler' object has no attribute 'stream'").
_LOGGING_SETUP = threading.Lock()


class SellerEndpoint:
    """One seller's endpoint over ``home``. The tool bodies are methods so a test can call them without HTTP; each takes
    the ``caller`` key_id the signed request names (the tools pass :data:`CALLER`). ``require_signature=False`` is for
    tests of the file mechanics alone: it skips the signature and the key binding together."""

    #: The file kinds a caller hands this endpoint, and those it hands a caller.
    takes, gives = wire.TO_SELLER, wire.TO_BUYER

    def __init__(self, home: Path, seller: str, port: int = 0, require_signature: bool = True,
                 origin_get: Callable[[str], bytes | None] | None = None, public_hosts: tuple[str, ...] = (),
                 ucp: ucp_catalog.Catalog | None | str = "demo", ucp_url: str | None = None, terms_origin: str | None = None):
        """``origin_get(path)`` is the seller's own ARD origin (:meth:`discovery.SellerOrigin.get`): what ``ard_get``
        serves. ``public_hosts`` are the host names this endpoint is reached at over HTTPS behind a TLS-terminating front
        end (the hosted sellers: Cloud Run; exact names, a service has more than one ``run.app`` name and the deploy lists them
        all). When any is given this endpoint judges the Host itself (this computer's names and these names; any other Host is
        refused 421 before the transport), and for a public Host the signed target is ``https://<Host>``; with none, every request is judged as on this computer, ``http://<Host>``, by the transport."""
        wire.check_names("deal-00000000", name=seller)
        self.home, self.seller, self.require = Path(home).expanduser(), seller, require_signature
        self.public_hosts = tuple(h.lower() for h in public_hosts)
        self.origin_get = origin_get
        #: The seller's own UCP catalog (``ucp/products.yaml``, evidencebook#2011): the UCP catalog tools are served from this
        #: endpoint, and its business profile at ``/.well-known/ucp``. "demo" takes the demo seller of this name, if it has one;
        #: ``None`` turns UCP off (a seller of the Lightning run keeps only its deal tools). ``ucp_url`` is where the profile says
        #: the MCP tools are (a hosted seller's public address); by default this endpoint's own address.
        self.ucp_error = None
        if ucp == "demo":
            try:
                ucp = ucp_catalog.demo_catalogs().get(seller)
            except Exception as exc:  # noqa: BLE001 - a broken catalog file must not stop a seller that never serves UCP (the Lightning run)
                ucp, self.ucp_error = None, f"the UCP catalog file cannot be read: {exc!r}"
        self.ucp = ucp
        # a seller behind a public name says its MCP tools are there (the front end ends TLS), never at this computer's address
        self.ucp_url = ucp_url or (f"https://{self.public_hosts[0]}/mcp" if self.public_hosts else None)
        #: The seller's UCP checkout, in memory for this endpoint's life; its evidence link points at the seller's signed terms,
        #: read from its own origin when a checkout asks (``terms_origin`` is the address those terms are served at).
        self.terms_origin = terms_origin
        # the seller's AP2 key lives as long as this endpoint (a demo seller restarts clean): its authorisation on every checkout answer, and its
        # public key in the profile; an order is placed only on a mandate the buyer's platform signed over the checkout as presented
        self.checkout = (ucp_checkout.Store(self.ucp, self._commitment, origin=self._public_origin, signing=(ucp_ap2.new_key(), f"{seller}-ap2"), require_mandate=True,
                                            on_order=self._note_order,
                                            codes=ucp_checkout.CodeBook(ucp_checkout.codes_path(self.home, seller)),
                                            deliveries=ucp_checkout.deliveries_path(self.home, seller),
                                            signed=SIGNED.get, signatures=ucp_checkout.signatures_path(self.home, seller))
                         if self.ucp is not None else None)
        #: The seller's ACP checkout sessions beside its UCP checkout (evidencebook#2053): the same catalog, the same signed terms, the
        #: same owner notices and deliveries files; its evidence profile and discovery document are served through ``ard_get``.
        self.acp = (acp_session.Store(self.ucp, self._terms, self._origin, on_order=self._note_order,
                                      deliveries=ucp_checkout.deliveries_path(self.home, seller))
                    if self.ucp is not None else None)
        self.port, self._server, self._thread, self._socket = port, None, None, None

    def _origin(self) -> str:
        """The scheme and host the seller's own pages are named at: where the profile says its tools are, else this endpoint."""
        u = urlsplit(self.ucp_url or self.url)
        return f"{u.scheme}://{u.netloc}"

    def _public_origin(self) -> str:
        """The ``https`` origin the UCP records are named under: a hosted seller's public address, else this endpoint's own
        name (the buyer fetches a record by its path through ``ard_get``, never by opening the URI)."""
        return f"https://{urlsplit(self.ucp_url or self.url).netloc}"

    def _commitment(self) -> bytes | None:
        """The seller's signed commitment document, as its own origin serves it."""
        return self.origin_get(f"/commitments/{self.seller}.json") if self.origin_get is not None else None

    def _note_order(self, note: dict) -> None:
        """Tell the seller's window (another process) that an order was placed (evidencebook#2108). The order stands if this
        cannot be written: the owner then misses the line, and the stage log says why."""
        try:
            ucp_checkout.note_order(ucp_checkout.orders_path(self.home, self.seller), note)
        except OSError as exc:
            print(f"{self.seller}: could not note order {note.get('order_id')} for the owner: {exc!r}", file=sys.stderr)

    # -- who is calling: the key a deal is bound to --------------------------------------------------------------

    def _binding_file(self, deal_id: str) -> Path:
        return wire.path(self.home, self.seller, deal_id, "key").with_suffix(".bound")

    def _binding(self, deal_id: str) -> dict | None:
        f = self._binding_file(deal_id)
        return json.loads(f.read_text()) if f.is_file() else None

    def _bind(self, deal_id: str, caller: str, buyer: str | None) -> dict:
        """The deal's binding, made now if the deal has none (the first call that names it wins, under the deal's lock)."""
        with wire.slot(self.home, self.seller, deal_id):
            b = self._binding(deal_id)
            if b is None:
                b = {"key": caller, "buyer": buyer}
            elif b["key"] == caller and b.get("buyer") is None and buyer is not None:
                b["buyer"] = buyer  # the offer bound the deal before its ``from`` came
            else:
                return b
            wire.write_atomic(self._binding_file(deal_id), json.dumps(b).encode())
            return b

    def _caller(self, caller: str | None) -> str | None:
        if not self.require:
            return None
        if not caller or not KEY_ID.fullmatch(caller):
            raise Refused("the request is not signed")
        return caller

    def _owner(self, deal_id: str, caller: str | None, buyer: str | None = None) -> None:
        """Refuse unless ``caller`` is the key this deal is bound to (and, when given, under that buyer name)."""
        if caller is None:
            return
        b = self._binding(deal_id)
        if b is None or b["key"] != caller or (buyer is not None and b.get("buyer") != buyer):
            raise Refused("this deal is not bound to the key that signed the request")

    def bind(self, deal_id: str, key: str, buyer: str) -> None:
        """The seller binds a deal id it made or answers (scenario B: its own offers and the buyer's counters) to the
        key and buyer name of the negotiation, so only that buyer fetches its answer and counters it; a deal already
        bound to another key or name is refused."""
        b = self._bind(deal_id, key, buyer)
        if b["key"] != key or b.get("buyer") != buyer:
            raise Refused("this deal is bound to another key or buyer name")

    # -- the tools ---------------------------------------------------------------------------------------------

    def put(self, deal_id: str, kind: str, content: str, caller: str | None = None) -> str:
        wire.check_names(deal_id, kind)
        if kind not in self.takes:
            raise Refused(f"a buyer does not hand a seller a {kind!r} file")
        caller = self._caller(caller)
        data = content.encode() if isinstance(content, str) else b""
        if not data or len(data) > MAX_BYTES:
            raise Refused(f"a file is 1 to {MAX_BYTES} bytes, not {len(data)}")
        try:
            doc = json.loads(data)
        except ValueError:
            raise Refused("a file is JSON") from None
        if not isinstance(doc, dict):
            raise Refused("a file is a JSON object")
        buyer = None
        if kind in ("from", "ask", "cardrequest"):  # an unsigned claim of where the seller answers: only a party name can name a folder
            if not isinstance(doc.get("buyer"), str):
                raise Refused(f"a {kind} file names its buyer")
            wire.check_names(deal_id, name=doc["buyer"])
            buyer = doc["buyer"]
        if caller is not None:
            if kind == "offer" and offer_signer(doc) != caller:
                raise Refused("the offer is not signed under the key that signed the request")
            # scenario B (seller_b): the ask names the key the seller's offer goes to, and a counter or an acceptance
            # is the buyer's own file, under that key
            if kind in ("ask", "cardrequest") and doc.get("key_id") != caller:
                raise Refused("the ask names another key than the one that signed the request")
            if kind in ("counter", "accept") and offer_signer(doc.get("file") or {}) != caller:
                raise Refused(f"the {kind} is not signed under the key that signed the request")
            if kind in ("from", "offer", "ask", "cardrequest"):
                b = self._bind(deal_id, caller, buyer)
                if b["key"] != caller or (buyer is not None and b.get("buyer") != buyer):
                    raise Refused("this deal is bound to another key or buyer name")
            else:
                self._owner(deal_id, caller)
        if not wire.store(self.home, self.seller, deal_id, kind, data):  # create or replace, whole
            raise Refused("this deal's offer was withdrawn")
        return "stored"

    def files(self, buyer: str, caller: str | None = None) -> str:
        wire.check_names("deal-00000000", name=buyer)
        caller = self._caller(caller)
        out = []
        for f in sorted(wire.outbox_dir(self.home, self.seller, buyer).glob("deal-*.json"),
                        key=lambda p: p.stat().st_mtime):
            deal_id, _, rest = f.name[: -len(".json")].partition(".")
            if not (wire.DEAL.fullmatch(deal_id) and rest in self.gives):
                continue
            b = self._binding(deal_id)
            if caller is None or (b is not None and b["key"] == caller and b.get("buyer") == buyer):
                out.append({"deal_id": deal_id, "kind": rest, "sha256": hashlib.sha256(f.read_bytes()).hexdigest()})
        return json.dumps(out)

    def get(self, deal_id: str, kind: str, buyer: str, caller: str | None = None) -> str:
        wire.check_names(deal_id, kind, buyer)
        if kind not in self.gives:
            raise Refused(f"a seller does not hand a buyer a {kind!r} file")
        self._owner(deal_id, self._caller(caller), buyer)
        f = wire.outbox_path(self.home, self.seller, buyer, deal_id, kind)
        if not f.is_file():
            raise Refused("no such file")
        return f.read_text()

    def _terms(self) -> dict | None:
        """The seller's signed standing terms as an evidence link points to them: the digest of the commitment as served, and
        where it is served (``terms_origin``); None until the seller has signed and said where."""
        path = f"/commitments/{self.seller}.json"
        body = self.origin_get(path) if self.origin_get is not None else None
        if body is None:
            return None
        if not self.terms_origin:  # the commitment is served by the seller's own ARD origin, a different port from this endpoint's:
            return None            # no address is guessed; whoever starts the seller says where its terms are (terms_origin)
        base = self.terms_origin
        uri = f"{base.rstrip('/')}{path}"
        return {"type": "agent-action-capsule", "digest_alg": "SHA-256", "digest": hashlib.sha256(body).hexdigest(),
                "uri": uri, "document_uri": uri}

    def ard(self, path: str, caller: str | None = None) -> str:
        """A page of the seller's own origin. Any signed caller may read it: it is the seller's public listing."""
        caller = self._caller(caller)
        m = RECORD_PATH.fullmatch(path) if isinstance(path, str) else None
        if m is not None and self.checkout is not None:  # the order record of a deal: the key that opened the checkout reads it
            text = self.checkout.record_text(m.group(1), caller) or self.acp.record_text(m.group(1), caller)
            if text is None:
                raise Refused("no such page")
            return text
        if self.acp is not None and path == acp_evidence.WELL_KNOWN:  # the ACP discovery document: public, names nothing of the seller
            return json.dumps(acp_evidence.discovery_document(self.ucp_url or self.url), indent=2)
        if self.acp is not None and path == self.acp.profile_path:  # the evidence profile: public, but only at this exact address
            text = self.acp.profile_text()
            if text is None:
                raise Refused("no such page")
            return text
        if path == ucp_profile.WELL_KNOWN and self.ucp is None and self.ucp_error:
            raise Refused(self.ucp_error)  # said, not read as "this seller has no UCP"
        if path == ucp_profile.WELL_KNOWN and self.ucp is not None:  # the seller's UCP business profile: public, like its listing
            prof = ucp_profile.business_profile(self.ucp_url or self.url,
                                                ucp_checkout.capabilities(with_ap2=True, config=self.checkout.profile_config()))
            return json.dumps({**prof, "keys": [self.checkout.merchant_jwk, self.checkout.records.jwk()]}, indent=2)
        if self.origin_get is None or not isinstance(path, str) or not path.startswith("/") or ".." in path \
                or not (path == "/.well-known/ard.json" or path.startswith("/commitments/")):
            raise Refused("no such page")
        body = self.origin_get(path)
        if body is None:
            raise Refused("no such page")
        return body.decode()

    def withdraw(self, deal_id: str, caller: str | None = None) -> str:
        wire.check_names(deal_id)
        caller = self._caller(caller)

        def mine() -> None:  # inside the deal's lock: a deal bound to another key is not this caller's to withdraw
            b = self._binding(deal_id)
            if caller is not None and b is not None and b["key"] != caller:
                raise Refused("this deal is not bound to the key that signed the request")
        return wire.withdraw(self.home, self.seller, deal_id, mine)

    def allowance(self, caller: str | None = None) -> str:
        """The signing key's allowance of new deals: none is limited here (a hosted seller answers its own, :mod:`endpoint`)."""
        self._caller(caller)
        return json.dumps({})

    # -- serving -----------------------------------------------------------------------------------------------

    def app(self):
        from mcp.server import MCPServer
        from mcp.types import CallToolResult, TextContent

        # WARNING: the server's logging setup is the process's, and at INFO it prints a line for every HTTP request, on the
        # screen of whoever runs the demo
        server = MCPServer(f"ard_{self.seller}_endpoint", log_level="WARNING",
                           instructions=f"{self.seller}'s deal files: put, list, get, withdraw, allowance (demo stand-in, local).")

        def refusing(fn):
            """A refusal is an answer (``REFUSED: <why>``), not a server error: the caller tells it from an endpoint
            that is down, and a refused file is not retried."""
            @functools.wraps(fn)
            def run(*args, **kw):
                try:
                    return fn(*args, **kw)
                except Refused as exc:
                    said = f"{REFUSED} {exc}"  # first and as before: an older buyer reads only this
                    busy = str(exc).startswith("busy")  # a hosted seller that cannot take the call now (hosted/endpoint.py)
                    obj = r1.failure("refused", retryable=True) if busy else r1.of(exc)
                    # one text block as before (an older buyer joins every block into the reason it shows), and the object
                    # in the structured result, where a buyer that knows it looks
                    return CallToolResult(content=[TextContent(type="text", text=said)],
                                          structured_content={"result": said, "failure": obj})
            return run

        @server.tool()
        @refusing
        def deal_put(deal_id: str, kind: str, content: str) -> str:
            """Hand the seller one deal file (JSON text). ``kind`` is from, offer, agree, ref, paid, statement,
            dispute or named."""
            return self.put(deal_id, kind, content, CALLER.get())

        @server.tool()
        @refusing
        def deal_list(buyer: str) -> str:
            """The files the seller has for ``buyer``, as JSON: [{deal_id, kind}]."""
            return self.files(buyer, CALLER.get())

        @server.tool()
        @refusing
        def deal_get(deal_id: str, kind: str, buyer: str) -> str:
            """One file the seller has for ``buyer`` (JSON text)."""
            return self.get(deal_id, kind, buyer, CALLER.get())

        @server.tool()
        @refusing
        def ard_get(path: str) -> str:
            """A page of the seller's own ARD origin: /.well-known/ard.json, a file under /commitments/, its UCP profile
            /.well-known/ucp, its ACP discovery document /.well-known/acp.json and evidence profile, or an order record under /records/."""
            return self.ard(path, CALLER.get())

        @server.tool()
        @refusing
        def deal_withdraw(deal_id: str) -> str:
            """Take an offer back: withdrawn, already_accepted or unknown."""
            return self.withdraw(deal_id, CALLER.get())

        @server.tool()
        @refusing
        def deal_allowance() -> str:
            """How many more deals this seller takes from the key that signed the request, as JSON ({} when it has no such limit)."""
            return self.allowance(CALLER.get())

        if self.ucp is not None:
            ucp_seller.register_tools(server, self.ucp)  # search_catalog, lookup_catalog, get_product (signed like every call here)
            ucp_checkout.register_tools(server, self.checkout, CALLER.get)  # create/get/update/complete/cancel_checkout, payment simulated
            acp_session.register_tools(server, self.acp, CALLER.get)  # the ACP checkout session tools, payment simulated

        # stateless: each request is served on its own, so the key that signed it is the key it is judged under (a
        # session opened under one key could otherwise carry requests signed by another)
        security = None
        if self.public_hosts:
            # The transport keeps its Host and Origin checks, now with the exact public names added to this computer's (a request
            # with another Host or an Origin that is not ours is refused); :class:`_Signed` refuses an unlisted Host first
            from mcp.server.transport_security import TransportSecuritySettings
            security = TransportSecuritySettings(
                enable_dns_rebinding_protection=True,
                allowed_hosts=["127.0.0.1:*", "localhost:*", "[::1]:*", *self.public_hosts],
                allowed_origins=["http://127.0.0.1:*", "http://localhost:*", "http://[::1]:*",
                                 *(f"https://{h}" for h in self.public_hosts)])
        app = server.streamable_http_app(host="127.0.0.1", stateless_http=True, transport_security=security)
        return _Signed(app, self.public_hosts) if self.require else app

    def start(self) -> "SellerEndpoint":
        import uvicorn

        try:
            sockets = None
            if self.port == 0:  # a free port, for a test: the server is handed the bound socket, so no other can take it
                self._socket = socket.socket()
                self._socket.bind(("127.0.0.1", 0))
                self.port, sockets = self._socket.getsockname()[1], [self._socket]
            with _LOGGING_SETUP:
                self._server = uvicorn.Server(uvicorn.Config(self.app(), host="127.0.0.1", port=self.port, log_level="error"))
            self._thread = threading.Thread(target=self._server.run, kwargs={"sockets": sockets}, daemon=True)
            self._thread.start()
            stop = time.monotonic() + 15
            while not self._server.started:
                if not self._thread.is_alive() or time.monotonic() > stop:
                    raise RuntimeError(f"{self.seller}'s MCP endpoint did not start on port {self.port}")
                time.sleep(0.02)
        except BaseException:
            self.close()  # nothing holds the port after a start that failed
            raise
        return self

    @property
    def url(self) -> str:
        return f"http://127.0.0.1:{self.port}/mcp"

    def close(self) -> None:
        if self._server is not None:
            self._server.should_exit = True
            if self._thread is not None and self._thread.ident is not None:  # a thread that never started cannot be joined
                self._thread.join(5)
        if self._socket is not None:
            self._socket.close()


class AdjudicatorEndpoint(SellerEndpoint):
    """The adjudicator's endpoint (evidencebook#1770): a dispute's parties put their files into its inbox
    ``wire/adjudicator/`` and fetch what it has for them from ``stage/outbox/adjudicator/<party>/``. A party is known by
    the key that signs its request, from ``parties`` (name to key_id), which the stage fills before any request: so a
    caller reads only its own outbox, and writes only as itself (its side as the deal's ``parties`` file names it)."""

    takes, gives = wire.TO_ADJUDICATOR, wire.FROM_ADJUDICATOR

    def __init__(self, home: Path, parties: Callable[[], dict[str, str]], port: int = 0, public_hosts: tuple[str, ...] = ()):
        """With ``public_hosts`` (parties on other hosts, evidencebook#1744) a deal's parties are named only by the
        buyer's own process (:func:`adjudicator.name_parties`), and every call about a deal is judged by its two keys."""
        super().__init__(home, ADJUDICATOR, port, ucp=None, public_hosts=public_hosts)
        self.parties = parties

    def _of_deal(self, deal_id: str, caller: str | None) -> bool:
        if not self.public_hosts:
            return True
        f = wire.path(self.home, ADJUDICATOR, deal_id, "keys")
        return f.is_file() and self._caller(caller) in json.loads(f.read_text()).values()

    def _name(self, caller: str | None) -> str:
        caller = self._caller(caller)
        for name, key in self.parties().items():
            if key == caller:
                return name
        raise Refused("this key is no party of this stage")

    def _sides(self, deal_id: str) -> dict:
        f = wire.path(self.home, ADJUDICATOR, deal_id, "parties")
        return json.loads(f.read_text()) if f.is_file() else {}

    def put(self, deal_id: str, kind: str, content: str, caller: str | None = None) -> str:
        wire.check_names(deal_id, kind)
        if kind not in self.takes:
            raise Refused(f"the adjudicator takes no {kind!r} file")
        name = self._name(caller)
        if not self._of_deal(deal_id, caller) or (self.public_hosts and kind == "parties"):
            raise Refused("the caller is no party of this deal")
        data = content.encode() if isinstance(content, str) else b""
        if not data or len(data) > MAX_BYTES:
            raise Refused(f"a file is 1 to {MAX_BYTES} bytes, not {len(data)}")
        try:
            doc = json.loads(data)
        except ValueError:
            raise Refused("a file is JSON") from None
        with wire.slot(self.home, ADJUDICATOR, deal_id):
            sides = self._sides(deal_id)
            if kind == "parties":
                named = doc if isinstance(doc, dict) else {}
                if set(named) != set(wire.SIDES) or name not in named.values() or (sides and sides != named):
                    raise Refused("the deal's parties are its buyer and seller, the caller among them, and do not change")
            elif not sides or name not in sides.values():
                raise Refused("the caller is no party of this deal")
            elif kind == "dispute" and self.public_hosts:
                f = wire.path(self.home, ADJUDICATOR, deal_id, kind)
                if sides["buyer"] != name or (f.is_file() and f.read_bytes() != data):
                    raise Refused("only the deal's buyer disputes it, once")
            elif kind != "dispute" and sides[kind.rsplit("-", 1)[1]] != name:
                raise Refused(f"only the deal's {kind.rsplit('-', 1)[1]} hands the adjudicator this file")
            wire.write_atomic(wire.path(self.home, ADJUDICATOR, deal_id, kind), data)
        return "stored"

    def files(self, buyer: str, caller: str | None = None) -> str:
        if buyer != self._name(caller):
            raise Refused("a party lists only its own files")
        out = []

        def order(f: Path) -> tuple:  # by kind as FROM_ADJUDICATOR lists them (a basis before its ruling), then by age
            kind = f.name[: -len(".json")].partition(".")[2]
            return (self.gives.index(kind) if kind in self.gives else len(self.gives), f.stat().st_mtime)
        for f in sorted(wire.outbox_dir(self.home, ADJUDICATOR, buyer).glob("deal-*.json"), key=order):
            deal_id, _, kind = f.name[: -len(".json")].partition(".")
            if wire.DEAL.fullmatch(deal_id) and kind in self.gives and self._of_deal(deal_id, caller):
                out.append({"deal_id": deal_id, "kind": kind, "sha256": hashlib.sha256(f.read_bytes()).hexdigest()})
        return json.dumps(out)

    def get(self, deal_id: str, kind: str, buyer: str, caller: str | None = None) -> str:
        wire.check_names(deal_id, kind, buyer)
        if buyer != self._name(caller) or kind not in self.gives or not self._of_deal(deal_id, caller):
            raise Refused("a party fetches only what the adjudicator has for it")
        f = wire.outbox_path(self.home, ADJUDICATOR, buyer, deal_id, kind)
        if not f.is_file():
            raise Refused("no such file")
        return f.read_text()

    def withdraw(self, deal_id: str, caller: str | None = None) -> str:
        raise Refused("a dispute is not withdrawn here")


class _Signed:
    """ASGI middleware: no request reaches a tool unless it carries a valid :mod:`httpsig` signature; the signer's
    key_id is :data:`CALLER` while the request is served."""

    def __init__(self, app, public_hosts: tuple[str, ...] = ()):
        self.app, self.public_hosts = app, tuple(public_hosts)

    def public(self, host: str) -> bool:
        """Whether ``host`` is one of the configured public names (exact: no pattern, no port)."""
        return host.lower() in self.public_hosts

    @staticmethod
    def local(host: str) -> bool:
        """This computer's names, with any port (what the transport's check allowed)."""
        h = host.lower()
        return h in ("127.0.0.1", "localhost", "[::1]") or h.startswith(("127.0.0.1:", "localhost:", "[::1]:"))

    @staticmethod
    async def _refuse(send, status: int, why: str, cause: str = "input") -> None:
        payload = r1.text(r1.failure(cause, error=why)).encode()  # the R1 object; ``why`` is fixed words, never the request's
        await send({"type": "http.response.start", "status": status,
                    "headers": [(b"content-type", b"application/json"), (b"content-length", str(len(payload)).encode())]})
        await send({"type": "http.response.body", "body": payload})

    async def __call__(self, scope, receive, send):
        if scope["type"] != "http":
            return await self.app(scope, receive, send)
        headers = {k.decode().lower(): v.decode() for k, v in scope["headers"]}
        declared = headers.get("content-length", "")
        if declared.isdigit() and int(declared) > MAX_REQUEST:
            return await self._refuse(send, 413, "the request is too large")
        parts, size, more = [], 0, True
        while more:  # read no more than the limit, before anything is judged
            msg = await receive()
            chunk = msg.get("body", b"")
            size += len(chunk)
            if size > MAX_REQUEST:
                return await self._refuse(send, 413, "the request is too large")
            parts.append(chunk)
            more = msg.get("more_body", False)
        body = b"".join(parts)
        query = scope.get("query_string", b"").decode()
        host = headers.get("host", "")
        public = self.public(host)
        if self.public_hosts and not (public or self.local(host)):
            return await self._refuse(send, 421, "Invalid Host header")
        scheme = "https" if public else "http"  # a public host is reached over TLS, ended in front
        target = f"{scheme}://{host}{scope['path']}" + (f"?{query}" if query else "")
        try:
            key = httpsig.verify(scope["method"], target, body, headers)
        except httpsig.BadSignature as exc:
            return await self._refuse(send, 401, "not signed", "refused")
        sent = False

        async def replay():
            nonlocal sent
            if not sent:
                sent = True
                return {"type": "http.request", "body": body, "more_body": False}
            return await receive()

        token = CALLER.set(key)
        request = SIGNED.set({"method": scope["method"], "target": target, "headers": headers, "body": body})
        try:
            await self.app(scope, replay, send)
        finally:
            CALLER.reset(token)
            SIGNED.reset(request)
