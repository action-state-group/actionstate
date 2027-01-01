# SPDX-License-Identifier: Apache-2.0
"""The buyer's side of the sellers' MCP endpoints (:mod:`seller_mcp`): the one place Maya's code hands a seller a file or
reads one the seller sent, in place of the shared ``wire`` folder between her and the seller.

Sending is durable: each file is first written whole to Maya's own send queue (``<home>/<me>/sendq/<seller>/``), then
sent; the exact bytes are retried until the endpoint acknowledges them, never re-made, so a payment or a signature is
never repeated by a retry, and a window that closes with files still queued sends them when it next syncs. Files go
in the order they were queued (``from`` before ``offer``, ``ref`` before ``paid``). An acknowledged file leaves a receipt
(``<home>/<me>/sent/``): that, not the seller's folder, is how Maya knows a file reached the seller.

Reading is a sync: the files the seller has for Maya are fetched into Maya's own inbox ``wire/<me>/`` (never overwriting a
file already there), where the rest of her code reads them as it always has. :meth:`SellerLink.wait` syncs throughout
its deadline. Maya's code never opens a path under the seller's inbox or outbox."""
from __future__ import annotations

import asyncio
import concurrent.futures
import contextlib
import fcntl
import hashlib
import json
import time
from pathlib import Path
from typing import Callable

import httpsig
import r1
import wire
from cast import ADJUDICATOR
from party import Refused

CALL_S = 20  # one tool call to an endpoint on this computer
#: One tool call to a hosted seller (https): a request that changes state may take the server's whole deadline when its witness is
#: slow (hosted/books.py REQUEST_S, 100 s), and a call given up on is still served, holding a request slot.
HOSTED_CALL_S = 130
FLUSH_S = 8  # how long a send tries, in this call, before it leaves the file queued for the next sync


def _timeout_for(args: tuple) -> float:
    """The time one call may take: the endpoint's own (``args[0]`` is its URL) is longer for a hosted one."""
    return HOSTED_CALL_S if args and isinstance(args[0], str) and args[0].startswith("https://") else CALL_S


def _run(coro_fn: Callable, *args, timeout: float | None = None):
    """Run an async call to completion from sync code, in a thread of its own (so it also works inside a running
    event loop, as an MCP tool handler may be)."""
    timeout = _timeout_for(args) if timeout is None else timeout
    with concurrent.futures.ThreadPoolExecutor(1) as pool:
        return pool.submit(asyncio.run, asyncio.wait_for(coro_fn(*args), timeout)).result()


def _signing_client(private, timeout: float = CALL_S):
    """An HTTP client that signs every request it sends with the buyer's deal key (:mod:`httpsig`)."""
    import httpx2

    class SigAuth(httpx2.Auth):
        requires_request_body = True

        def auth_flow(self, request):
            request.headers.update(httpsig.sign(private, request.method, str(request.url), request.content))
            yield request

    return httpx2.AsyncClient(auth=SigAuth(), timeout=httpx2.Timeout(timeout, read=timeout))


async def _call(url: str, tool: str, args: dict, private=None) -> str:
    from mcp.client import Client
    from mcp.client.streamable_http import streamable_http_client

    server = streamable_http_client(url, http_client=_signing_client(private, _timeout_for((url,)))) if private is not None else url
    async with Client(server) as c:
        r = await c.call_tool(tool, args)
    # raised after the client has closed: an exception inside its task group would reach the caller as a group
    text = "".join(getattr(b, "text", "") for b in r.content)
    # a seller's failure object (evidencebook#2469): only whether to retry is read from it, never its words
    said = r1.read(getattr(r, "structured_content", None) or getattr(r, "structuredContent", None))
    if getattr(r, "is_error", False) or getattr(r, "isError", False):
        raise RuntimeError(text or f"{tool} failed")  # the endpoint broke: not a refusal, so retried
    if said is not None:
        if said["retryable"]:
            raise RuntimeError(BUSY)
        raise Refused(text.removeprefix("REFUSED:").strip() or "the seller refused the request")
    # a seller from before the object: a hosted one serving another request or at its allowance is retried like an
    # endpoint that is down, not a refusal
    if text.startswith(BUSY):
        raise RuntimeError(text)
    if text.startswith("REFUSED:"):
        raise Refused(text[len("REFUSED:"):].strip())
    return text


#: What a hosted seller answers when it cannot take a call now (hosted/endpoint.py): retried, never a refusal of the file.
BUSY = "REFUSED: busy"
ARD_GET_TRIES, ARD_GET_PAUSE_S = 4, 3.0  # a page read waits out a busy answer for up to about 18 s in all
#: :meth:`SellerLink.allowance` for a seller with no ``deal_allowance`` tool (a hosted seller not yet redeployed with it).
UNSUPPORTED = "unsupported"
ALLOWANCE_TOOL = "deal_allowance"
ALLOWANCE_TRIES, ALLOWANCE_PAUSE_S = 2, 3.0


def _allowance_ok(doc: object) -> bool:
    """Whether ``doc`` is a seller's allowance answer: ``{}`` (no per-key limit), or all three of ``remaining`` (a count), ``refusal``
    (a sentence or null) and ``oldest_leaves_at`` (a time or null), consistent with each other (no deal left means a refusal)."""
    if doc == {}:
        return True
    if not (isinstance(doc, dict) and {"remaining", "refusal", "oldest_leaves_at"} <= doc.keys()):
        return False
    remaining, refusal, leaves = doc["remaining"], doc["refusal"], doc["oldest_leaves_at"]
    return (isinstance(remaining, int) and not isinstance(remaining, bool) and remaining >= 0
            and (refusal is None or (isinstance(refusal, str) and refusal.strip() != ""))
            and (leaves is None or (isinstance(leaves, (int, float)) and not isinstance(leaves, bool)))
            and (remaining > 0 or refusal is not None))


class SellerLink:
    def __init__(self, home: Path, me: str, endpoint: Callable[[str], str | None], private=None):
        """``endpoint(seller)`` is the URL of the seller's MCP endpoint (what DNS returned, or the stage's own table);
        ``private`` is the buyer's deal key (an Ed25519 private key) that signs every request."""
        wire.check_names("deal-00000000", name=me)
        self.home, self.me, self.endpoint, self.private = Path(home).expanduser(), me, endpoint, private
        self.dir = self.home / me
        #: One call's time limit, None for the endpoint's own (:func:`_timeout_for`); ``until`` (``time.monotonic``) is when
        #: a request's share of time for this endpoint ends, past which nothing more is called.
        self.call_s: float | None = None
        self.until: float | None = None

    def _limit(self) -> float | None:
        if self.until is None:
            return self.call_s
        left = self.until - time.monotonic()
        return left if self.call_s is None else min(self.call_s, left)

    def _bounded(self) -> dict:
        """``_run``'s time limit, said only when this link has one of its own."""
        limit = self._limit()
        return {} if limit is None else {"timeout": limit}

    def _spent(self) -> bool:
        return self.until is not None and self.until <= time.monotonic()

    def forget_other_address(self, seller: str, url: str) -> None:
        """Drop what is queued for ``seller`` when it was queued under another address: a file goes only where its deal
        named."""
        kept = self.dir / "sendq" / f"{seller}.url"
        if kept.is_file() and kept.read_text() != url:
            for f in self._queue(seller).glob("*.json"):
                f.unlink(missing_ok=True)
        kept.parent.mkdir(parents=True, exist_ok=True)
        wire.write_atomic(kept, url.encode())

    # -- what Maya has queued and what reached the seller -------------------------------------------------------

    def _queue(self, seller: str) -> Path:
        return self.dir / "sendq" / seller

    def queued(self, seller: str) -> bool:
        """Whether a file for ``seller`` is still waiting to be sent (a send that found the endpoint down)."""
        return any(self._queue(seller).glob("*.json"))

    def _receipt(self, seller: str, deal_id: str, kind: str) -> Path:
        return self.dir / "sent" / f"{seller}.{deal_id}.{kind}"

    def sent(self, seller: str, deal_id: str, kind: str) -> bool:
        """Whether the seller's endpoint acknowledged this file (the sender's own record of it)."""
        return self._receipt(seller, deal_id, kind).is_file()

    def queued(self, seller: str | None = None) -> int:
        roots = [self._queue(seller)] if seller else list((self.dir / "sendq").glob("*"))
        return sum(len(list(r.glob("*.json"))) for r in roots if r.is_dir())

    def hosted(self, seller: str) -> bool:
        """Whether ``seller``'s endpoint is a hosted one: reached over HTTPS, under the zone's own domain (dnsaid.decide)."""
        return (self.endpoint(seller) or "").startswith("https://")

    def _url(self, seller: str) -> str:
        url = self.endpoint(seller)
        wire.check_names("deal-00000000", name=seller)
        if not url:
            raise Refused(f"no MCP endpoint is known for {seller}")
        return url

    # -- sending ----------------------------------------------------------------------------------------------

    def put(self, seller: str, deal_id: str, kind: str, data: bytes) -> bool:
        """Queue ``data`` for ``seller`` and try to send what is queued. True when this file was acknowledged; False
        when it stays queued (the endpoint is down or slow): it is sent, as it is, by the next :meth:`flush`. Raises
        :class:`party.Refused`, with the endpoint's reason, when the endpoint answered that it will never take it."""
        return self.put_batch(seller, deal_id, [(kind, data)])

    def put_batch(self, seller: str, deal_id: str, files: list[tuple[str, bytes]]) -> bool:
        """Queue every file of ``files`` (in that order) before any is sent, then send what is queued: a window that
        closes in the middle still holds the whole handoff (a payment's ``ref`` and ``paid``), and what is sent is
        never made again. True when all were acknowledged; Refused when the endpoint refused one."""
        wire.check_names(deal_id, name=seller)
        for kind, _data in files:
            wire.check_names(deal_id, kind)
            if kind not in (wire.TO_ADJUDICATOR if seller == ADJUDICATOR else wire.TO_SELLER):
                raise Refused(f"a buyer does not hand a seller a {kind!r} file")
        names = []
        with self._flushing(seller):  # the whole batch becomes visible at once: no flusher sends part of it
            for kind, data in files:
                name = f"{time.time_ns():020d}.{deal_id}.{kind}.json"
                wire.write_atomic(self._queue(seller) / name, data)
                names.append(name)
        self.flush(seller, FLUSH_S)
        with self._flushing(seller):  # nobody refuses or sends between these looks
            for name in names:  # refused by this flush or by another one that got there first
                rejected = (self._queue(seller) / name).with_suffix(".rejected")
                if rejected.exists():
                    reason = rejected.read_text().removeprefix("REFUSED: ").strip()
                    if self.hosted(seller) and reason:  # a hosted seller's refusal is already a plain sentence: say it as it is
                        raise Refused(reason)
                    raise Refused(f"{seller} did not take the {name.split('.')[2]}: {rejected.read_text()}")
            return not any((self._queue(seller) / n).exists() for n in names)

    def put_file(self, seller: str, deal_id: str, kind: str, file: str | Path) -> bool:
        return self.put(seller, deal_id, kind, Path(file).read_bytes())

    @contextlib.contextmanager
    def _flushing(self, seller: str):
        """One flusher of ``seller``'s queue at a time, across threads and processes that share the home."""
        d = self._queue(seller)
        d.mkdir(parents=True, exist_ok=True)
        with open(d / ".lock", "a") as f:
            fcntl.flock(f, fcntl.LOCK_EX)
            try:
                yield
            finally:
                fcntl.flock(f, fcntl.LOCK_UN)

    def flush(self, seller: str | None = None, seconds: float = 0) -> list[tuple[str, str]]:
        """Send what is queued for ``seller`` (every seller when None), oldest first; a file the endpoint did not
        take stops that seller's queue, so the order holds. Retries for up to ``seconds``. Returns the files the endpoint
        refused for good, each with its reason (kept beside the queue as ``<name>.rejected``)."""
        sellers = [seller] if seller else [p.name for p in (self.dir / "sendq").glob("*") if p.is_dir()]
        stop = time.monotonic() + seconds
        refused: list[tuple[str, str]] = []
        for s in sellers:
            with self._flushing(s):
                while True:
                    files = sorted(self._queue(s).glob("*.json"))
                    if not files or self._spent():
                        break
                    f = files[0]
                    _seq, deal_id, kind, _ = f.name.split(".", 3)
                    try:
                        url = self._url(s)
                    except Refused:  # no endpoint known yet: the file waits
                        break
                    try:
                        _run(_call, url, "deal_put", {"deal_id": deal_id, "kind": kind, "content": f.read_text()}, self.private, **self._bounded())
                    except Refused as exc:  # the endpoint answered and will never take this file: not retried
                        f.with_suffix(".rejected").write_text(str(exc))
                        f.unlink(missing_ok=True)
                        refused.append((f.name, str(exc)))
                        continue
                    except Exception:  # noqa: BLE001 -- down, slow or reset: keep the bytes and retry
                        if time.monotonic() >= stop:
                            break
                        time.sleep(0.5)
                        continue
                    r = self._receipt(s, deal_id, kind)
                    r.parent.mkdir(parents=True, exist_ok=True)
                    r.touch()
                    f.unlink(missing_ok=True)
        return refused

    def ard_get(self, seller: str, path: str) -> bytes:
        """A page of the seller's own ARD origin, fetched from its MCP endpoint (its entry and its signed terms)."""
        for attempt in range(ARD_GET_TRIES):  # a hosted seller that is busy with another request answers busy: try again, a few times
            try:
                return _run(_call, self._url(seller), "ard_get", {"path": path}, self.private).encode()
            except RuntimeError as exc:
                if not str(exc).startswith(BUSY) or attempt == ARD_GET_TRIES - 1:
                    raise
                time.sleep(ARD_GET_PAUSE_S * (attempt + 1))
        raise AssertionError("unreachable")

    def allowance(self, seller: str) -> dict | str | None:
        """How many more deals ``seller`` takes from Maya's key now, as the seller counts them (hosted/endpoint.py ``allowance``):
        its answer; :data:`UNSUPPORTED` when the seller has no such tool (it is answered from Maya's own records instead); None when it
        could not be read (down, slow, or an answer that is not one): never read as a limit reached. Only a busy answer, which comes at
        once, is asked again: a call that timed out is not repeated, so the person waits at most one call for the question."""
        for attempt in range(ALLOWANCE_TRIES):
            try:
                doc = json.loads(_run(_call, self._url(seller), ALLOWANCE_TOOL, {}, self.private))
            except RuntimeError as exc:
                if str(exc).startswith("Unknown tool"):  # the MCP server's answer for a tool it does not have
                    return UNSUPPORTED
                if str(exc).startswith(BUSY) and attempt + 1 < ALLOWANCE_TRIES:
                    time.sleep(ALLOWANCE_PAUSE_S)
                    continue
                return None
            except Exception:  # noqa: BLE001 -- a refusal, a timeout or a malformed answer: not an answer
                return None
            return doc if _allowance_ok(doc) else None
        return None

    def withdraw(self, seller: str, deal_id: str) -> str:
        """Take back an offer (and its ``from``): ``withdrawn``, ``already_accepted`` or ``unknown``; ``uncertain``
        when the endpoint could not be asked (the offer may stand). A file still queued for it is dropped first."""
        for f in self._queue(seller).glob(f"*.{deal_id}.*.json"):
            f.unlink(missing_ok=True)
        try:
            return _run(_call, self._url(seller), "deal_withdraw", {"deal_id": deal_id}, self.private)
        except Exception:  # noqa: BLE001
            return "uncertain"

    # -- reading ----------------------------------------------------------------------------------------------

    def sync(self, seller: str) -> int:
        """Send what is queued, then fetch the files ``seller`` has for Maya into her inbox. Returns how many
        arrived. An endpoint that does not answer leaves the inbox as it was."""
        self.flush(seller)
        url = self._url(seller)
        try:
            if self._spent():
                return 0
            listed = json.loads(_run(_call, url, "deal_list", {"buyer": self.me}, self.private, **self._bounded()))
        except Exception:  # noqa: BLE001
            return 0
        got = 0
        for item in listed:
            dest = wire.path(self.home, self.me, item["deal_id"], item["kind"])
            if dest.is_file() and hashlib.sha256(dest.read_bytes()).hexdigest() == item.get("sha256"):
                continue  # already here, as the seller has it (a replaced file has another digest and is fetched again)
            if self._spent():
                break
            try:
                body = _run(_call, url, "deal_get", {"deal_id": item["deal_id"], "kind": item["kind"], "buyer": self.me}, self.private,
                            **self._bounded())
            except Exception:  # noqa: BLE001
                if seller == ADJUDICATOR:
                    break  # in order: a ruling never arrives without the basis listed before it
                continue
            data = body.encode()
            if dest.is_file() and dest.read_bytes() == data:
                continue  # an overlapping sync wrote it while this one waited: its first arrival time stays (#1092 reads it)
            wire.write_atomic(dest, data)
            got += 1
        return got

    def wait(self, seller: str, deal_id: str, kind: str, seconds: float) -> Path:
        """The file of ``kind`` for this deal, once the seller has it for Maya (synced throughout the wait)."""
        f = wire.path(self.home, self.me, deal_id, kind)
        stop = time.monotonic() + seconds
        while True:
            if f.is_file():
                return f
            wire.raise_if_not_taken(self.home, self.me, deal_id, kind)  # already here: nothing more is asked of the seller
            self.sync(seller)
            if f.is_file():
                return f
            wire.raise_if_not_taken(self.home, self.me, deal_id, kind)
            if time.monotonic() >= stop:
                raise Refused(f"no {kind} from the other side in {int(seconds)} s")
            time.sleep(0.3)


#: Each buyer's link, by the buyer's name (a second buyer signs with its own deal key, so it has its own), set by
#: :func:`use`. Empty on the shared-folder transport.
links: dict[str, SellerLink] = {}


def make(home: Path, me: str, endpoint: Callable[[str], str | None], private=None) -> SellerLink | None:
    """A link to the sellers that nothing uses yet (:func:`install`): None on the ``wire`` transport."""
    return None if wire.transport() == "wire" else SellerLink(home, me, endpoint, private)


def install(me: str, link: SellerLink | None) -> None:
    """Make ``me``'s code hand sellers files by ``link`` (None: by the shared folder)."""
    if link is None:
        links.pop(me, None)
    else:
        links[me] = link


def use(home: Path, me: str, endpoint: Callable[[str], str | None], private=None) -> SellerLink | None:
    """Make ``me``'s code hand sellers files by MCP (or, on the ``wire`` transport, by the shared folder)."""
    made = make(home, me, endpoint, private)
    install(me, made)
    return made


# -- what a buyer's code calls: the same on both transports ----------------------------------------------------------

def send(home: Path, me: str, seller: str, deal_id: str, kind: str, file: str | Path) -> bool:
    """Hand ``seller`` a file. True when it reached the seller; False when it stays queued (MCP only)."""
    if me not in links:
        wire.send(home, seller, deal_id, kind, file)
        return True
    return links[me].put_file(seller, deal_id, kind, file)


def still_queued(home: Path, me: str, seller: str, deal_id: str, kind: str) -> bool:
    """Whether a file of ``kind`` for ``deal_id`` still waits in ``me``'s queue for ``seller`` after one more try to send
    it: the seller does not hold it yet. Always False on the file transport, which hands files over at once."""
    if me not in links:
        return False
    link = links[me]
    link.flush(seller, FLUSH_S)
    return any(link._queue(seller).glob(f"*.{deal_id}.{kind}.json"))


def send_json(home: Path, me: str, seller: str, deal_id: str, kind: str, doc: dict) -> bool:
    if me not in links:
        wire.send_json(home, seller, deal_id, kind, doc)
        return True
    return links[me].put(seller, deal_id, kind, json.dumps(doc).encode())


def send_batch(home: Path, me: str, seller: str, deal_id: str, files: list[tuple[str, bytes]]) -> bool:
    """Hand ``seller`` several files that belong together, in order, all queued before any is sent."""
    if me not in links:
        for kind, data in files:
            wire.write_atomic(wire.path(home, seller, deal_id, kind), data)
        return True
    return links[me].put_batch(seller, deal_id, files)


def sent(home: Path, me: str, seller: str, deal_id: str, kind: str) -> bool:
    """Whether this file reached the seller: the buyer's own record of it, never a look into the seller's folder."""
    return wire.path(home, seller, deal_id, kind).is_file() if me not in links else links[me].sent(seller, deal_id, kind)


def refresh(me: str, sellers: list[str] | tuple[str, ...]) -> None:
    """Bring ``me``'s inbox up to date with what each seller has for it (and send what is still queued)."""
    if me in links:
        for seller in sellers:
            links[me].sync(seller)


def wait(home: Path, me: str, seller: str, deal_id: str, kind: str, seconds: float) -> Path:
    return wire.wait(home, me, deal_id, kind, seconds) if me not in links else links[me].wait(seller, deal_id, kind, seconds)


def queued(me: str, seller: str) -> bool:
    return me in links and links[me].queued(seller)


def hosted(me: str, seller: str) -> bool:
    """Whether ``me``'s link to ``seller`` is a hosted endpoint (False on the shared-folder transport)."""
    return me in links and links[me].hosted(seller)


def ard_get(me: str, seller: str, path: str) -> bytes:
    """A page of the seller's own ARD origin through its MCP endpoint (the DNS path's way to the seller's entry)."""
    if me not in links:
        raise Refused("no MCP link is set up")
    return links[me].ard_get(seller, path)


def allowance(me: str, seller: str) -> dict | str | None:
    """:meth:`SellerLink.allowance`; :data:`UNSUPPORTED` with no MCP link (the shared-folder transport has no such limit)."""
    return links[me].allowance(seller) if me in links else UNSUPPORTED


def withdraw(home: Path, me: str, seller: str, deal_id: str) -> str:
    """Take an offer back: ``withdrawn``, ``already_accepted``, ``unknown`` or ``uncertain``."""
    if me in links:
        return links[me].withdraw(seller, deal_id)
    for kind in ("offer", "from"):
        wire.path(home, seller, deal_id, kind).unlink(missing_ok=True)
    return "withdrawn"


def deal_key(party):
    """The buyer's deal key, the Ed25519 key its capsulectl records are signed under (its seed is the party's own
    ``deal/signing.seed``). Checked against the party's ``key_id``: a seed that is not that key signs nothing."""
    private = httpsig.private_from_seed(party.seed_file.read_text())
    if httpsig.key_id_of(private) != party.key_id:
        raise Refused("the buyer's signing seed is not the key its records are signed under")
    return private


# -- a dispute's files, between a party and the adjudicator (evidencebook#1770) -------------------------------------

#: Each party's link to the adjudicator's endpoint, by the party's name, set by :func:`use_adjudicator`. Empty on the
#: shared-folder transport.
adjudicators: dict[str, SellerLink] = {}


def _registry(home: Path) -> Path:
    return Path(home).expanduser() / "stage" / "parties"


def registered(home: Path) -> dict[str, str]:
    """Each party's public key id by name, as the adjudicator's endpoint knows its callers."""
    return {f.name: f.read_text() for f in _registry(home).glob("*") if wire.NAME.fullmatch(f.name)}


def register(home: Path, name: str, key_id: str) -> None:
    """Name a party's key to the adjudicator's endpoint, replacing what that name held (a party on another host)."""
    wire.check_names("deal-00000000", name=name)
    (_registry(home) / name).parent.mkdir(parents=True, exist_ok=True)
    wire.write_atomic(_registry(home) / name, key_id.encode())


def use_adjudicator(home: Path, me: str, url: str | None, private=None, call_s: float | None = None) -> None:
    """Make ``me``'s code hand the adjudicator files by MCP, signed with ``private``, and name ``me``'s public key to
    the endpoint before the first request (the first name kept: a key does not change within a demo's home). Nothing on
    the ``wire`` transport, or with no ``url`` (a hosted run has no adjudicator endpoint and no disputes)."""
    if wire.transport() == "wire" or url is None:
        adjudicators.pop(me, None)
        return
    wire.check_names("deal-00000000", name=me)
    named = _registry(home) / me
    if private is not None and not named.exists():
        named.parent.mkdir(parents=True, exist_ok=True)
        wire.write_atomic(named, httpsig.key_id_of(private).encode())
    adjudicators[me] = SellerLink(home, me, lambda _name: url, private)
    adjudicators[me].call_s = call_s
    if call_s is not None:
        adjudicators[me].forget_other_address(ADJUDICATOR, url)


def _link_to_adjudicator(me: str) -> SellerLink | None:
    """``me``'s link to the adjudicator; None only on the ``wire`` transport. On MCP a party with no link is refused:
    nothing falls back to the adjudicator's folder."""
    if wire.transport() == "wire":
        return None
    if me not in adjudicators:
        raise Refused(f"{me} has no link to the adjudicator's endpoint")
    return adjudicators[me]


def to_adjudicator(home: Path, me: str, deal_id: str, kind: str, file: str | Path) -> bool:
    """Hand the adjudicator a file. True when it has it; False when it stays queued (MCP only)."""
    routes = _link_to_adjudicator(me)
    if routes is None:
        wire.send(home, ADJUDICATOR, deal_id, kind, file)
        return True
    return routes.put_file(ADJUDICATOR, deal_id, kind, file)


def batch_to_adjudicator(home: Path, me: str, deal_id: str, files: list[tuple[str, bytes]]) -> bool:
    """:func:`to_adjudicator` for files that belong together, in order, all queued before any is sent."""
    routes = _link_to_adjudicator(me)
    if routes is None:
        for kind, data in files:
            wire.write_atomic(wire.path(home, ADJUDICATOR, deal_id, kind), data)
        return True
    return routes.put_batch(ADJUDICATOR, deal_id, files)


def adjudicator_has(home: Path, me: str, deal_id: str, kind: str) -> bool:
    """Whether the adjudicator has this file of ``me``'s: the party's own receipt, never a look into its folder."""
    routes = _link_to_adjudicator(me)
    if routes is None:
        return wire.path(home, ADJUDICATOR, deal_id, kind).is_file()
    return routes.sent(ADJUDICATOR, deal_id, kind)


def from_adjudicator(me: str) -> None:
    """Fetch what the adjudicator has for ``me`` into its inbox. Nothing to do on the shared folder, nor for a party
    that takes no disputes and so has no link (a hosted seller)."""
    if me in adjudicators:
        adjudicators[me].sync(ADJUDICATOR)
