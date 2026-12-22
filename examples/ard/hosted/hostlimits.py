# SPDX-License-Identifier: Apache-2.0
"""What bounds a stranger at a hosted seller (DESIGN.md 3, Limits): request rates, new books and the size of one request.

Pure logic with an injectable clock, so every limit is tested without a network. The ASGI layer here runs before the
signature check and any capsulectl call; the per-key and per-book limits are applied inside :mod:`books` and :mod:`endpoint`,
where the signing key is known (a limit keyed on an unverified claimed key would let anyone spend another guest's quota)."""
from __future__ import annotations

import asyncio
import contextvars
import threading
import time
from collections import OrderedDict, deque
from typing import Callable

import r1

#: DESIGN.md 3, Limits table.
IP_PER_MIN, KEY_PER_MIN = 600, 300
NEW_BOOKS_PER_IP_DAY, NEW_BOOKS_PER_SELLER_DAY = 10, 300
#: The client address of the request being served (set by :class:`IpLimits`), for the per-address new-book allowance.
ADDRESS: contextvars.ContextVar[str] = contextvars.ContextVar("hosted_client_address", default="")
MAX_BODY = 1 << 20
READ_S = 10.0  # the whole body, from the first byte read
DAY_S = 86400


def client_address(headers: dict[str, str], peer: str = "") -> str:
    """The client address Google's front end appended: the last ``X-Forwarded-For`` entry (earlier ones are the client's own
    claim and can be forged); the socket peer when there is none."""
    xff = [p.strip() for p in headers.get("x-forwarded-for", "").split(",") if p.strip()]
    return xff[-1] if xff else peer


class RateLimiter:
    """At most ``limit`` events per ``window_s`` for each key (a sliding window), over at most ``max_keys`` keys at once.

    Keys are kept in the order of their last event, so the ones whose window has passed are dropped from the front as they
    are met: each key is dropped once, and an admission does no scan. A refund (:meth:`release`) can leave a key's last
    event earlier than its place says, so when the table is full one sweep, at most once a second, drops every expired or
    empty key before an unseen key is refused. At ``max_keys`` live keys an unseen key is refused until one of them
    expires, so a flood of distinct addresses cannot grow the table, or the time an admission takes, without bound
    (evidencebook#2125)."""

    MAX_KEYS = 50_000

    def __init__(self, limit: int, window_s: float = 60.0, clock: Callable[[], float] = time.monotonic,
                 max_keys: int = MAX_KEYS):
        self.limit, self.window, self.clock, self.max_keys = limit, window_s, clock, max_keys
        self._seen: OrderedDict[str, deque] = OrderedDict()
        self._swept = float("-inf")
        self._mu = threading.Lock()

    def allow(self, key: str) -> bool:
        with self._mu:
            return self._allow(key)

    def retry_after(self, key: str) -> float:
        """Seconds until ``key`` may send again (0 when it may now): when its oldest event in the window leaves it."""
        with self._mu:
            q = self._seen.get(key)
            if q is None:  # an unseen key waits only while the table is full: until its oldest key expires
                return 0.0 if len(self._seen) < self.max_keys else self._front_expiry()
            if len(q) < self.limit:
                return 0.0
            return max(0.0, q[len(q) - self.limit] + self.window - self.clock())

    def release(self, key: str) -> None:
        """Give back the newest token of ``key`` (a reservation that was not used)."""
        with self._mu:
            if self._seen.get(key):
                self._seen[key].pop()
                if not self._seen[key]:
                    del self._seen[key]

    def _front_expiry(self) -> float:
        first = next(iter(self._seen.values()))
        return max(0.0, (first[-1] if first else self.clock()) + self.window - self.clock())

    def _allow(self, key: str) -> bool:
        now = self.clock()
        while self._seen:  # drop the keys whose last event has left the window, oldest first
            first_key, first = next(iter(self._seen.items()))
            if first and now - first[-1] < self.window:
                break
            del self._seen[first_key]
        q = self._seen.get(key)
        if q is None:
            if len(self._seen) >= self.max_keys and now - self._swept >= 1.0:
                self._swept = now
                for k in [k for k, v in self._seen.items() if not v or now - v[-1] >= self.window]:
                    del self._seen[k]
            if len(self._seen) >= self.max_keys:
                return False
            q = self._seen[key] = deque()
        while q and now - q[0] >= self.window:
            q.popleft()
        if len(q) >= self.limit:
            return False
        q.append(now)
        self._seen.move_to_end(key)
        return True


class NewBooks:
    """The day's new-book allowance: per client address and per seller (a book costs a snapshot and a day of storage)."""

    def __init__(self, per_ip: int = NEW_BOOKS_PER_IP_DAY, per_seller: int = NEW_BOOKS_PER_SELLER_DAY,
                 clock: Callable[[], float] = time.time):
        self.per_ip = RateLimiter(per_ip, DAY_S, clock)
        self.per_seller = RateLimiter(per_seller, DAY_S, clock)

    def refund(self, address: str) -> None:
        """Give back the allowance of a book that was charged but never stored."""
        self.per_seller.release("seller")
        self.per_ip.release(address)

    def allow(self, address: str) -> bool:
        if not self.per_seller.allow("seller"):
            return False
        if not self.per_ip.allow(address):
            self.per_seller.release("seller")  # the seller's allowance is not spent by a refused address
            return False
        return True


class BodyRefused(Exception):
    pass


class IpLimits:
    """ASGI middleware: refuses a request body over :data:`MAX_BODY` (413, by its declared length) and a client address over
    its rate (429 with ``Retry-After``), before anything else reads the request. ``/health`` is never limited."""

    def __init__(self, app, limiter: RateLimiter | None = None):
        self.app, self.limiter = app, limiter or RateLimiter(IP_PER_MIN)

    async def __call__(self, scope, receive, send):
        if scope["type"] != "http" or scope["path"] == "/health":
            return await self.app(scope, receive, send)
        headers = {k.decode().lower(): v.decode() for k, v in scope["headers"]}
        peer = (scope.get("client") or ("",))[0]
        if not headers.get("content-length", "0").isdigit() or int(headers.get("content-length", "0")) > MAX_BODY:
            return await _failed(send, 413, r1.failure("input", error="the request is too large"))
        address = client_address(headers, peer)
        if not self.limiter.allow(address):
            return await _failed(send, 429, r1.failure("refused", retryable=True, retry_after="30s", error="too many requests; retry later"),
                                 [(b"retry-after", b"30")])
        token = ADDRESS.set(address)
        started, total, complete = time.monotonic(), 0, False

        async def bounded_receive():
            """Count what is actually read (a chunked body declares no length) and stop a slow one: both before the signature
            check buffers it. Once the whole body is in, the limit has done its work: the MCP transport then keeps calling
            receive() to wait for the client to disconnect for as long as the answer takes, and that wait is not a slow body
            (a card read that makes the seller stamp outlived the limit and failed with an ExceptionGroup)."""
            nonlocal total, complete
            if complete:
                return await receive()
            try:
                msg = await asyncio.wait_for(receive(), max(0.1, READ_S - (time.monotonic() - started)))
            except asyncio.TimeoutError:
                raise BodyRefused() from None
            total += len(msg.get("body", b""))
            if total > MAX_BODY or time.monotonic() - started > READ_S:
                raise BodyRefused()
            complete = msg.get("type") != "http.request" or not msg.get("more_body")
            return msg
        try:
            await self.app(scope, bounded_receive, send)
        except BodyRefused:
            await _failed(send, 413, r1.failure("input", error="the request body is too large or too slow"))
        finally:
            ADDRESS.reset(token)


async def _failed(send, status: int, obj: dict, extra=()):
    """A refusal as the R1 object (evidencebook#2469)."""
    await _plain(send, status, r1.text(obj).encode(), extra, kind=b"application/json")


async def _plain(send, status: int, body: bytes, extra=(), kind: bytes = b"text/plain"):
    await send({"type": "http.response.start", "status": status,
                "headers": [(b"content-type", kind), (b"content-length", str(len(body)).encode()),
                            (b"cache-control", b"no-store"), *extra]})  # a refusal is never cached (the evidence API's too)
    await send({"type": "http.response.body", "body": body})
