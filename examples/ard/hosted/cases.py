# SPDX-License-Identifier: Apache-2.0
"""The hosted cases endpoint (evidencebook#2125; DESIGN.md 10): the front that ``server.py cases`` serves in front of
``capsulectl book serve``, which answers auditors' Evidence Requests for the cases a sealed report page lists.

serve is the responder; this front only bounds what a public endpoint can cost. It forwards two routes and nothing else
(the manifest, read with GET or HEAD, and the request URL, POST), and it applies three limits before a request reaches serve:

- per client: :data:`PER_CLIENT` requests in :data:`CLIENT_WINDOW_S`, keyed on the client address Google's front end
  appended (:func:`hostlimits.client_address`), an IPv6 address on its /64 (:func:`client_key`);
- for everyone: :data:`DAY_BYTES` of reply bytes a UTC day (:class:`Allowance`), kept in the private bucket so that it
  holds across instance restarts and across instances. Each reply is read from serve in full, charged, and only then sent:
  no reply leaves uncharged;
- for the bill: about :data:`DAY_REQUESTS` requests a UTC day, refused ones included (:class:`DayRequests`). Cloud Run bills
  every request that reaches the container, so at that count the front answers 503 and asks Cloud Run to switch the service
  off (:func:`switch_off`), until it is off; a person turns it on again (DEPLOY.md 10).

A refusal of the first two is RFC 9457 problem details with status 429 and ``Retry-After``; its ``type`` tells the two limits apart. Nothing
here logs a request's body or a reply's: only statuses and sizes."""
from __future__ import annotations

import asyncio
import datetime
import http.client
import ipaddress
import json
import os
import sys
import threading
import time
import urllib.error
import urllib.request
import uuid
from pathlib import Path
from typing import Callable

if __name__ == "__main__":  # the workflows run this file by itself; server.py sets the path when it imports it
    sys.path[:0] = [str(Path(__file__).resolve().parent), str(Path(__file__).resolve().parents[1])]

import hostlimits  # noqa: E402
import state  # noqa: E402

#: Per client: two complete ``book report fetch --all`` runs of a 50-case page an hour (each is about 47 requests: the
#: manifest and one answer per case the page leaves out).
PER_CLIENT, CLIENT_WINDOW_S = 120, 3600
#: For everyone: reply bytes a UTC day. A case answer is about 415 KB (a 310 KB case bundle as base64url in JSON, with the
#: signed envelope), so about 2,500 answers; 31 GiB in a 31-day month.
DAY_BYTES = 1 << 30
#: The allowance is taken from the bucket in blocks of this size: one largest reply, so a cold instance that serves one
#: probe and stops forfeits at most this much.
BLOCK = 8 << 20
#: The largest reply serve sends (capsule-evidence go/store request_limits.go, MaxReplyBytes) and the largest request it
#: reads (interop_respond.go, DefaultMaxRequestBytes).
MAX_REPLY, MAX_REQUEST = 8 << 20, 64 << 10
MANIFEST, REQUEST = "/.well-known/evidence-manifest", "/evidence-request"
THROTTLE_TRIES, CONFLICT_TRIES = 5, 20
#: A charge starts no bucket attempt after :data:`TAKE_S` from its call (waiting for the lock included), and an attempt is
#: at most three calls with no retries of the client library's own (:func:`allowance_store`), each with the client's
#: :data:`STORE_TIMEOUT_S` connect and read timeouts, which do not cap a whole call. Cloud Run's 60 s is the client's
#: deadline only: a request cut off there has sent no reply, but a call in flight goes on and the next charges wait for it
#: (and refuse after TAKE_S).
TAKE_S, STORE_TIMEOUT_S = 10.0, 3.0
ANSWER_S = 45.0  # serve bounds one answer at 30 s (serveAnswerTimeout); the queue for its one turn comes on top
CLIENT_LIMIT = "/problems/client-limit"
DAILY_ALLOWANCE = "/problems/daily-allowance"
ALLOWANCE_UNAVAILABLE = "/problems/allowance-unavailable"
#: Requests a UTC day before the service switches itself off: an estimated 0.04 USD of request fees, and about 2,000 complete
#: ``fetch --all`` runs. ``ARD_HOSTED_DAY_REQUESTS`` may only lower it (the rehearsal and the deploy's live check).
DAY_REQUESTS = 100_000
#: The count is written to the bucket when this many requests are not yet in it, and after a failed write not before the pause.
REQUEST_BATCH, WRITE_RETRY_S = 1_000, 30.0
#: Between two attempts to switch the service off while requests still arrive: the API's answer is an accepted operation,
#: not a service that is off.
SWITCH_RETRY_S, SWITCH_TIMEOUT_S = 30.0, 5.0
DAILY_REQUESTS = "/problems/daily-requests"


def client_key(address: str) -> str:
    """The key a client is limited by: its address, or for IPv6 its /64 (one host is given a whole /64 and can move
    inside it at will)."""
    try:
        ip = ipaddress.ip_address(address)
    except ValueError:
        return address
    if ip.version == 6:
        if ip.ipv4_mapped is not None:
            return str(ip.ipv4_mapped)
        return str(ipaddress.ip_network(f"{ip}/64", strict=False))
    return str(ip)


def utc_day(now: float) -> str:
    return datetime.datetime.fromtimestamp(now, datetime.timezone.utc).strftime("%Y-%m-%d")


def seconds_to_midnight(now: float) -> int:
    return 86400 - int(now) % 86400


class Unavailable(Exception):
    """The allowance could not be read or written: the front refuses rather than serve uncounted (it fails closed)."""


class Allowance:
    """The day's reply bytes, shared by every instance through ``cases/allowance/<UTC day>.json`` in the bucket.

    An instance takes the allowance in blocks of :data:`BLOCK` with one generation-matched write each (a conflict re-reads
    and takes again; a throttled write waits and tries again, :data:`THROTTLE_TRIES` times), then charges each reply
    against the block it holds. A block counts only from the write that succeeded, so a retry never takes twice. A block
    belongs to the day it was taken: after midnight it is dropped unused. What an instance holds when it stops is
    forfeited: the day then serves less, never more. Once the day is spent the allowance makes no bucket call until the
    next UTC day."""

    def __init__(self, store: state.ObjectStore, day_bytes: int = DAY_BYTES, block: int = BLOCK,
                 clock: Callable[[], float] = time.time, sleep: Callable[[float], None] = time.sleep,
                 monotonic: Callable[[], float] = time.monotonic):
        self.store, self.day_bytes, self.block, self.clock, self.sleep = store, day_bytes, block, clock, sleep
        self.monotonic = monotonic
        self.day, self.held, self.spent_day = "", 0, ""
        self._mu = threading.Lock()

    @staticmethod
    def name(day: str) -> str:
        return f"cases/allowance/{day}.json"

    def spent(self) -> bool:
        """Whether this instance already knows today's allowance is spent (no bucket call)."""
        return self.spent_day == utc_day(self.clock())

    def charge(self, n: int) -> bool:
        """Charge ``n`` bytes to today's allowance; False when they do not fit. Raises :class:`Unavailable`."""
        deadline = self.monotonic() + TAKE_S  # from the call, so a charge queued behind a slow one is bounded too
        if not self._mu.acquire(timeout=TAKE_S):
            raise Unavailable(f"the allowance was busy for {TAKE_S:.0f} s")
        try:
            while True:
                day = utc_day(self.clock())
                if day != self.day:
                    self.day, self.held = day, 0  # yesterday's block is not spent today
                if self.held >= n:
                    self.held -= n
                    return True
                if self.spent_day == day:
                    return False
                got = self._take(day, deadline)
                if utc_day(self.clock()) == day:  # a block taken as midnight passed was yesterday's: it is dropped
                    self.held += got
        finally:
            self._mu.release()

    def _take(self, day: str, deadline: float) -> int:
        """One block (or what is left of the day, if less) from the bucket; 0 and the day marked spent when none is left.
        Gives up (:class:`Unavailable`) past ``deadline``, so a slow bucket never holds a request past its own time."""
        take = 0

        def more(doc: dict | None) -> dict | None:
            nonlocal take
            taken = 0 if doc is None else doc["taken"]  # an object without its count is refused, never read as zero
            take = min(self.block, self.day_bytes - taken)
            return {"day": day, "taken": taken + take} if take > 0 else None

        if update(self.store, self.name(day), more, deadline, self.sleep, self.monotonic) is None:
            self.spent_day = day
            return 0
        return take


def update(store: state.ObjectStore, obj: str, change: Callable[[dict | None], dict | None], deadline: float,
           sleep: Callable[[float], None], monotonic: Callable[[], float]) -> dict | None:
    """Change the JSON object ``obj`` (None when there is none) with one generation-matched write, and return what was
    written; None when ``change`` returns None (nothing is written). A conflict reads again, a throttled call waits and tries
    again, each a bounded number of times, and no attempt starts past ``deadline``: :class:`Unavailable` then, and on any
    other bucket error."""
    throttled, conflicts = 0, 0
    while True:
        if monotonic() >= deadline:
            raise Unavailable(f"{obj}: no answer within {TAKE_S:.0f} s")
        try:
            got = store.get(obj)
            doc, gen = (json.loads(got[0]), got[1]) if got is not None else (None, 0)
            if got is not None and not isinstance(doc, dict):
                raise ValueError("not a JSON object")
            new = change(doc)
            if new is not None:
                store.put(obj, json.dumps(new).encode(), gen)
            return new
        except state.Conflict:  # another instance wrote first: read again
            conflicts += 1
            if conflicts >= CONFLICT_TRIES:
                raise Unavailable(f"{obj}: {conflicts} conflicting writes") from None
        except state.Throttled:
            throttled += 1
            if throttled >= THROTTLE_TRIES:
                raise Unavailable(f"{obj}: throttled {throttled} times") from None
            sleep(min(0.5 * 2 ** (throttled - 1), max(0.0, deadline - monotonic())))  # 0.5, 1, 2, 4 s
        except Exception as exc:  # noqa: BLE001  a bucket error of any other kind
            raise Unavailable(f"{obj}: {type(exc).__name__}") from None


def request_limit(value: str | None) -> int:
    """The day's request limit from ``ARD_HOSTED_DAY_REQUESTS``: :data:`DAY_REQUESTS`, or a smaller positive number."""
    if value is None:
        return DAY_REQUESTS
    if not (value.isascii() and value.isdigit() and 0 < int(value) <= DAY_REQUESTS):
        raise SystemExit(f"ARD_HOSTED_DAY_REQUESTS is a number from 1 to {DAY_REQUESTS}, not {value!r}")
    return int(value)


class DayRequests:
    """The day's requests, and the switch that turns the service off when they reach ``limit``.

    A brake on the bill, not an exact quota. ``cases/requests/<UTC day>/<revision>.json`` holds each instance's own count for
    the day, written whenever ``batch`` requests are not yet in it; a write replaces the instance's earlier number, so one
    repeated after a lost answer counts nothing twice. An instance that stops loses what it had not written. The day is over
    the limit when the sum of the object or this instance's own count reaches it: a bucket that is down cannot hide a flood
    one instance sees. One object per revision: turning the service on makes a new revision (DEPLOY.md 10), which counts from
    zero and which no late write of an old instance can reach.

    An instance over the limit stays over, past midnight too, until it stops. Its state changes only on the event loop; the
    bucket and the switch run in threads, each at most one at a time, and go on when the request that started them is
    cancelled."""

    def __init__(self, store: state.ObjectStore, limit: int = DAY_REQUESTS, batch: int = REQUEST_BATCH,
                 revision: str = "local", switch: Callable[[], str] | None = None, clock: Callable[[], float] = time.time,
                 sleep: Callable[[float], None] = time.sleep, monotonic: Callable[[], float] = time.monotonic):
        self.store, self.limit, self.batch, self.revision = store, limit, batch, revision
        self.switch, self.clock, self.sleep, self.monotonic = switch or switch_off, clock, sleep, monotonic
        self.instance = uuid.uuid4().hex
        self.day, self.own, self.written, self.over = "", 0, 0, False
        self._writing: asyncio.Task | None = None
        self._switching: asyncio.Task | None = None
        self._next_write = self._next_switch = float("-inf")

    def name(self, day: str) -> str:
        return f"cases/requests/{day}/{self.revision}.json"

    async def add(self) -> None:
        """Count one request; switch the service off when the day is over, then write the count when it is due. The switch
        comes first and does not wait for another request's write."""
        day = utc_day(self.clock())
        if day != self.day:
            self.day, self.own, self.written = day, 0, 0
        self.own += 1
        self.over = self.over or self.own >= self.limit
        await self._switch_if_over()
        if self._due() and (self._writing is None or self._writing.done()):
            self._writing = asyncio.create_task(self._write())
            await asyncio.shield(self._writing)

    def _due(self) -> bool:
        return self.own - self.written >= self.batch and self.monotonic() >= self._next_write

    async def _write(self) -> None:
        """Write this instance's count, and again while requests that came meanwhile make it due, for :data:`TAKE_S` at most;
        switch the service off when the stored total is over (here, so that a cancelled request does not skip it)."""
        deadline = self.monotonic() + TAKE_S
        while self._due() and self.monotonic() < deadline:
            day, own = self.day, self.own

            def put_own(doc: dict | None) -> dict:
                counts = {} if doc is None else doc["instances"]
                if not all(type(n) is int and n >= 0 for n in counts.values()):
                    raise ValueError("not request counts")
                return {"day": day, "instances": {**counts, self.instance: own}}
            try:
                new = await asyncio.to_thread(update, self.store, self.name(day), put_own, deadline, self.sleep, self.monotonic)
            except Unavailable as exc:
                self._next_write = self.monotonic() + WRITE_RETRY_S
                print(f"cases request count not written: {exc}", flush=True)
                return
            if self.day == day:
                self.written = own
            self.over = self.over or sum(new["instances"].values()) >= self.limit
            await self._switch_if_over()

    async def _switch_if_over(self) -> None:
        if (self.over and (self._switching is None or self._switching.done())
                and self.monotonic() >= self._next_switch):
            self._switching = asyncio.create_task(self._switch())
            await asyncio.shield(self._switching)

    async def _switch(self) -> None:
        try:
            said = await asyncio.to_thread(self.switch)
        except Exception as exc:  # noqa: BLE001  a request after SWITCH_RETRY_S tries again
            said = f"failed: {type(exc).__name__}"
        self._next_switch = self.monotonic() + SWITCH_RETRY_S
        print(f"cases is over {self.limit} requests today; switching it off: {said}", flush=True)


def switch_off(service: str | None = None, metadata: str = "http://metadata.google.internal",
               api: str = "https://run.googleapis.com") -> str:
    """Set this Cloud Run service to manual scaling with no instance (DEPLOY.md 10's kill switch), as the service's own account.
    Returns what happened in one line, never the token. Off Cloud Run (no ``K_SERVICE``) it calls nothing."""
    service = service or os.environ.get("K_SERVICE")
    if not service:
        return "not on Cloud Run, nothing to switch"

    def meta(path: str) -> str:
        req = urllib.request.Request(f"{metadata}/computeMetadata/v1/{path}", headers={"Metadata-Flavor": "Google"})
        with urllib.request.urlopen(req, timeout=SWITCH_TIMEOUT_S) as resp:
            return resp.read().decode()

    try:
        project = meta("project/project-id")
        region = meta("instance/region").rsplit("/", 1)[-1]  # projects/<number>/regions/<region>
        token = json.loads(meta("instance/service-accounts/default/token"))["access_token"]
        req = urllib.request.Request(
            f"{api}/v2/projects/{project}/locations/{region}/services/{service}"
            "?updateMask=scaling.scalingMode,scaling.manualInstanceCount", method="PATCH",
            data=json.dumps({"scaling": {"scalingMode": "MANUAL", "manualInstanceCount": 0}}).encode(),
            headers={"Authorization": f"Bearer {token}", "Content-Type": "application/json"})
        with urllib.request.urlopen(req, timeout=SWITCH_TIMEOUT_S) as resp:
            return f"accepted (HTTP {resp.status})"
    except urllib.error.HTTPError as exc:
        return f"refused (HTTP {exc.code})"
    except Exception as exc:  # noqa: BLE001  said, and tried again
        return f"failed: {type(exc).__name__}"


def allowance_store(bucket: str) -> state.ObjectStore:
    """The bucket as the allowance uses it: short calls and no retries of the client library's own."""
    return state.GcsStore(bucket, timeout=STORE_TIMEOUT_S, retries=False)


def problem(status: int, kind: str, detail: str, retry_after: int | None = None) -> tuple[int, list, bytes]:
    body = json.dumps({"type": kind, "status": status, "title": "Too Many Requests" if status == 429 else "Error",
                       "detail": detail}).encode()
    headers = [(b"content-type", b"application/problem+json"), (b"cache-control", b"no-store")]
    if retry_after is not None:
        headers.append((b"retry-after", str(max(1, int(retry_after + 0.999))).encode()))
    return status, headers, body


class CasesFront:
    """ASGI: the day's request count, the per-client limit, then the day's allowance, in front of serve at ``upstream``
    (``host:port``)."""

    def __init__(self, upstream: str, allowance: Allowance, limiter: hostlimits.RateLimiter | None = None,
                 clock: Callable[[], float] = time.time, requests: DayRequests | None = None):
        self.upstream, self.allowance, self.clock = upstream, allowance, clock
        self.limiter = limiter or hostlimits.RateLimiter(PER_CLIENT, CLIENT_WINDOW_S)
        self.requests = requests or DayRequests(
            allowance.store, request_limit(os.environ.get("ARD_HOSTED_DAY_REQUESTS")),
            revision=os.environ.get("K_REVISION", "local"), clock=clock)

    async def __call__(self, scope, receive, send):
        if scope["type"] == "lifespan":
            return
        await self.requests.add()  # everything that reaches the container is billed, so everything counts
        if scope["type"] != "http":
            return
        out = await self._answer(scope, receive)
        status, headers, body = out
        headers = [*headers, (b"content-length", str(len(body)).encode())]
        await send({"type": "http.response.start", "status": status, "headers": headers})
        await send({"type": "http.response.body", "body": b"" if scope["method"] == "HEAD" else body})

    async def _answer(self, scope, receive):
        path, method = scope["path"], scope["method"]
        if path == "/health" and method in ("GET", "HEAD"):
            return 200, [(b"content-type", b"text/plain")], b"ok"
        if self.requests.over:
            return problem(503, DAILY_REQUESTS, "this endpoint had more requests today than it serves in a day and is switching "
                           "itself off; it stays off until its operator turns it on")
        if (path, method) not in ((MANIFEST, "GET"), (MANIFEST, "HEAD"), (REQUEST, "POST")):
            return problem(404, "about:blank", f"this endpoint serves GET {MANIFEST} and POST {REQUEST}")
        headers = {k.decode().lower(): v.decode() for k, v in scope["headers"]}
        key = client_key(hostlimits.client_address(headers, (scope.get("client") or ("",))[0]))
        if not self.limiter.allow(key):
            wait = self.limiter.retry_after(key)
            return problem(429, CLIENT_LIMIT, f"this address may send {PER_CLIENT} requests an hour; try again in "
                           f"{int(wait + 0.999)} seconds", wait)
        if path == MANIFEST:
            return await asyncio.to_thread(self._forward, "GET", path, b"", "")
        if self.allowance.spent():
            return self._spent()
        body = await _read_body(receive, headers)
        if body is None:
            return problem(413, "about:blank", f"a request is at most {MAX_REQUEST} bytes, sent within "
                           f"{hostlimits.READ_S:.0f} seconds")
        status, out_headers, reply = await asyncio.to_thread(self._forward, "POST", path, body,
                                                             headers.get("content-type", ""))
        if status != 200:
            return status, out_headers, reply  # serve's own transport errors are small and are not charged
        try:
            fits = await asyncio.to_thread(self.allowance.charge, len(reply))
        except Unavailable as exc:
            print(f"cases allowance unavailable: {exc}", flush=True)
            return problem(503, ALLOWANCE_UNAVAILABLE, "the endpoint could not check its daily allowance; try again later",
                           60)
        return (status, out_headers, reply) if fits else self._spent()

    def _spent(self):
        wait = seconds_to_midnight(self.clock())
        return problem(429, DAILY_ALLOWANCE, "this endpoint's daily allowance is spent for everyone; it renews at 00:00 "
                       f"UTC, in {wait} seconds", wait)

    def _forward(self, method: str, path: str, body: bytes, content_type: str):
        """One exchange with serve on this machine; its reply read in full, at most :data:`MAX_REPLY` bytes."""
        host, port = self.upstream.rsplit(":", 1)
        conn = http.client.HTTPConnection(host, int(port), timeout=ANSWER_S)
        try:
            conn.request(method, path, body=body or None,
                         headers={"Content-Type": content_type} if method == "POST" else {})
            resp = conn.getresponse()
            reply = resp.read(MAX_REPLY + 1)
        except OSError as exc:
            print(f"cases upstream failed: {method} {path}: {type(exc).__name__}", flush=True)
            return problem(502, "about:blank", "the holder's responder did not answer")
        finally:
            conn.close()
        if len(reply) > MAX_REPLY:
            return problem(502, "about:blank", "the holder's reply was over the reply limit")
        keep = [(b"content-type", (resp.getheader("Content-Type") or "application/octet-stream").encode()),
                (b"cache-control", b"no-store")]
        if resp.getheader("Allow"):
            keep.append((b"allow", resp.getheader("Allow").encode()))
        return resp.status, keep, reply


async def _read_body(receive, headers: dict) -> bytes | None:
    """The request body, or None when it is over :data:`MAX_REQUEST` (by its declared length or by what arrives) or slower
    than :data:`hostlimits.READ_S`."""
    declared = headers.get("content-length", "0")
    if not declared.isdigit() or int(declared) > MAX_REQUEST:
        return None
    started, chunks, total = time.monotonic(), [], 0
    while True:
        left = hostlimits.READ_S - (time.monotonic() - started)
        if left <= 0:
            return None
        try:
            msg = await asyncio.wait_for(receive(), left)
        except asyncio.TimeoutError:
            return None
        if msg.get("type") == "http.disconnect":  # the client went away: nothing is forwarded
            return None
        chunk = msg.get("body", b"")
        total += len(chunk)
        if total > MAX_REQUEST:
            return None
        chunks.append(chunk)
        if msg.get("type") != "http.request" or not msg.get("more_body"):
            return b"".join(chunks)


# ---- The cases book: made once inside GCP (``server.py seed-cases``), restored by each instance (``server.py cases``). ----

PROFILE = "tau2"
BOOK_OBJ = "cases/book.tar"
PUBLIC_PAGE, PUBLIC_KEYS = "cases/public/eu-report.html", "cases/public/keys.json"
WORK = "work"  # the book's folder under the home: the runbook's checkout-relative files (keys, store, rows, the page)
PAGE = f"{WORK}/eu-report/report.html"
#: The runbook's source (examples/quickstart/RUNBOOK.md, steps 6, 7 and 9): the 50 tau2 airline conversations, recorded
#: on one day, judged against the EU AI Act example pack by the mock judge.
TAU2_RESULTS = "examples/airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json"
EU_SPEC = "packs/eu-ai-act-obligations/compiled/compiled.json"
ORIGIN = "origin.txt"  # under WORK
SOURCE_DAY = "2025-06-05"


def book_paths() -> list[str]:
    """What the cases snapshot holds, relative to the home: the capsulectl profile and the book's folder."""
    return [".config/capsule", WORK]


def seed_env(home) -> dict:
    """The book's own profile folder; HOME stays the image user's, where capsulectl finds its plugins
    (``~/.local/lib/capsulectl/plugins``, capsulectl cli/plugin.go trustedPluginRoots)."""
    import os

    return {**os.environ, "XDG_CONFIG_HOME": str(home / ".config")}


def seed(store: state.ObjectStore, home, repo, origin: str, capsulectl: str = "capsulectl", python: str | None = None,
         run=None, say=print, now: Callable[[], float] = time.time) -> None:
    """Make the demo cases book in ``home`` and publish it (create-only), as examples/quickstart/RUNBOOK.md steps 6, 7 and
    9 do by hand, with the page's fetch line naming ``origin``. The keys are made here and never printed: only the public
    keys, which an auditor needs, and the page's digest. The book adopts no disclosure policy, so the store applies no
    unsigned-ask limit of its own (capsule-evidence go/store interop_respond.go, effectivePolicy): the front's limits
    are the ones that apply, and two ``fetch --all`` runs in a row are both answered."""
    import subprocess

    home, repo = Path(home), Path(repo)
    python = python or sys.executable
    run = run or (lambda cmd, **kw: subprocess.run(cmd, check=True, **kw))
    if store.get(BOOK_OBJ) is not None:  # a seed that stopped after the book: finish its publication, never make a new book
        publish_public(store, home / "published", origin, say)
        return
    work = home / WORK
    if work.exists():
        raise SystemExit(f"{work} holds a seed that did not finish: delete it, then run the seed again")
    work.mkdir(parents=True, mode=0o700)
    env = seed_env(home)

    def sh(*cmd: str, out: Path | None = None) -> None:
        if out is None:
            run(list(cmd), cwd=work, env=env, stdout=subprocess.DEVNULL)
            return
        with open(out, "wb") as fh:
            run(list(cmd), cwd=work, env=env, stdout=fh)

    c = capsulectl
    sh(c, "key", "generate", "--output", "producer.seed", out=work / "producer.json")
    sh(c, "key", "generate", "--output", "checkpoint.seed", out=work / "checkpoint.json")
    producer = json.loads((work / "producer.json").read_text())["public_key"]
    checkpoint = json.loads((work / "checkpoint.json").read_text())["public_key"]
    sh(c, "profile", "create", "--name", PROFILE, "--type", "jsonl", "--jsonl-path", "./store", "--namespace", PROFILE,
       "--log-id", "tau2-airline", "--log", "book", "--operator", "tau2-demo", "--signing-key-file", "producer.seed",
       "--trusted-key", producer, "--checkpoint-signing-key-file", "checkpoint.seed", "--checkpoint-trusted-key", checkpoint)
    sh(c, "book", "window", "init", "--profile", PROFILE, "--period", "none")
    sh(c, "store", "init", "--profile", PROFILE)
    reader = str(repo / "examples/quickstart/tau2_reader.py")
    sh(python, reader, "rows", "--results", str(repo / TAU2_RESULTS), "--no-handoff", "--out", "./tau2")
    sh(c, "book", "backfill", "run", "--profile", PROFILE, "--case-books", "--source", "./tau2/rows.jsonl",
       out=work / "tau2" / "pass.json")
    sh(python, reader, "cases", "--plan", "./tau2", "--pass", "./tau2/pass.json")
    for conv in json.loads((work / "tau2" / "plan.json").read_text())["conversations"]:
        sh(c, "book", "case", "publish", "--profile", PROFILE, "--case", conv["book_id"], "--request",
           f"./tau2/requests/task-{conv['task_id']}.json")
    t = now()
    sh(python, str(repo / "judge/run_case_set.py"), "--profile", PROFILE, "--spec", str(repo / EU_SPEC),
       "--date", utc_day(t), "--generated-at", datetime.datetime.fromtimestamp(t, datetime.timezone.utc).strftime(
           "%Y-%m-%dT%H:%M:%SZ"), "--holder-checkpoint-key", checkpoint, "--from", SOURCE_DAY, "--to", SOURCE_DAY,
       "--seal", "--out", "./eu-report", "--jobs", "8", "--capsulectl", c, "--carry", "examples",
       "--fetch-endpoint", origin)
    # Checked before the book is stored: once it is, the seed only finishes that book's publication.
    if not left_out(home / PAGE, checkpoint, producer, c, env):
        raise SystemExit("the page leaves no case out, so the endpoint would have nothing to answer: nothing was published")
    (work / ORIGIN).write_text(origin)  # the book keeps the origin its page names, for a resumed publication
    store.put(BOOK_OBJ, state.pack(home, book_paths()), 0)  # create-only: a second seed never replaces the book's keys
    publish_public(store, home / "published", origin, say)


def publish_public(store: state.ObjectStore, home, origin: str, say=print) -> None:
    """Write the page and the public keys of the stored book to ``cases/public/``, each create-only, from the book itself,
    so a seed that stopped after the book finishes here with the same page and keys. One that exists already must be
    what the book holds."""
    import hashlib

    restore(store, home)
    home = Path(home)
    seeded = (home / WORK / ORIGIN).read_text()
    if seeded != origin:
        raise SystemExit(f"{BOOK_OBJ} was seeded for {seeded}, not {origin}: run the seed with that origin")
    page = (home / PAGE).read_bytes()
    checkpoint = json.loads((home / WORK / "checkpoint.json").read_text())["public_key"]
    producer = json.loads((home / WORK / "producer.json").read_text())["public_key"]
    keys = json.dumps({"checkpoint_key": checkpoint, "responder_key": producer, "endpoint": origin,
                       "page_sha256": hashlib.sha256(page).hexdigest()}, sort_keys=True).encode()
    for obj, data in ((PUBLIC_PAGE, page), (PUBLIC_KEYS, keys)):
        got = store.get(obj)
        if got is None:
            store.put(obj, data, 0)
        elif got[0] != data:
            raise SystemExit(f"{obj} is not what {BOOK_OBJ} holds: delete it and run the seed again to rewrite it")
    say(f"cases book published; page {PUBLIC_PAGE} sha256 {hashlib.sha256(page).hexdigest()}; "
        f"checkpoint key {checkpoint}; responder key {producer}")


def restore(store: state.ObjectStore, home) -> None:
    """Load the cases book into ``home`` (an instance's own copy: the answers it records are not written back)."""
    got = store.get(BOOK_OBJ)
    if got is None:
        raise SystemExit(f"no {BOOK_OBJ}: run `server.py seed-cases` first")
    state.wipe(Path(home), book_paths())
    state.unpack(got[0], Path(home))


def start_serve(home, port: int, endpoint: str, capsulectl: str = "capsulectl", wait_s: float = 120.0):
    """Start ``capsulectl book serve`` on 127.0.0.1:``port`` over the restored book and wait for its manifest,
    which names ``endpoint``, the public origin requests are sent to."""
    import subprocess

    home = Path(home)
    child = subprocess.Popen([capsulectl, "book", "serve", "--profile", PROFILE, "--page", str(home / PAGE),
                              "--listen", f"127.0.0.1:{port}", "--endpoint", endpoint], cwd=home / WORK, env=seed_env(home),
                             stdin=subprocess.DEVNULL)
    deadline = time.monotonic() + wait_s
    while time.monotonic() < deadline:
        if child.poll() is not None:
            raise SystemExit(f"book serve stopped at start (exit {child.returncode})")
        try:
            conn = http.client.HTTPConnection("127.0.0.1", port, timeout=2)
            conn.request("GET", MANIFEST)
            if conn.getresponse().status == 200:
                return child
        except OSError:
            pass
        finally:
            conn.close()
        time.sleep(0.5)
    child.kill()
    raise SystemExit(f"book serve did not answer its manifest within {wait_s:.0f} s")


# ---- The check: one verified fetch of a case the page leaves out, as an auditor runs it (the deploy and the hourly probe). ----

class NoResult(Exception):
    """``capsulectl book report fetch`` printed no result: it says nothing about the page's cases."""


def fetch(page, checkpoint_key: str, responder_key: str, capsulectl: str, *args: str, env: dict | None = None) -> dict:
    """``capsulectl book report fetch``'s result for ``page``. Its exit code is not read: it is nonzero for a case that got
    no answer. Raises :class:`NoResult` when it printed no result at all."""
    import subprocess

    out = subprocess.run([capsulectl, "book", "report", "fetch", "--page", str(page), "--checkpoint-key", checkpoint_key,
                          "--responder-key", responder_key, *args], capture_output=True, stdin=subprocess.DEVNULL,
                         timeout=300, env=env)
    try:
        return json.loads(out.stdout)
    except ValueError:
        raise NoResult(f"fetch printed no result (exit {out.returncode}): "
                       f"{out.stderr.decode(errors='replace')[-500:]}") from None


def left_out(page, checkpoint_key: str, responder_key: str, capsulectl: str, env: dict | None = None) -> list[dict]:
    """The cases ``page`` names and does not carry, with nothing sent: against an address no one listens on, a case not
    carried shows "no answer" and a carried one "carried, checked here"."""
    result = fetch(page, checkpoint_key, responder_key, capsulectl, "--endpoint", "http://127.0.0.1:9",
                   "--allow-private-network", "--all", env=env)
    return [c for c in result.get("cases", []) if c.get("line") == "no answer"]


#: Exit codes of ``cases.py check``: the endpoint answered and the case checked; it refused with 429 (the per-client limit
#: or the day's allowance: the reply does not say which, so the probe does not guess); anything else.
CHECK_OK, CHECK_THROTTLED, CHECK_FAILED = 0, 4, 1


def check(endpoint: str, page_url: str, page_sha256: str, checkpoint_key: str, responder_key: str,
          capsulectl: str = "capsulectl", say=print) -> int:
    """Fetch the published page, check its digest, and fetch one case it leaves out with ``capsulectl book report fetch``,
    which verifies the reply and checks the case against the page. The manifest's request URL must be on ``endpoint``.
    HTTP 200 alone would pass a signed refusal (serve answers refusals with 200 too); only "fetched, checked" passes."""
    import hashlib
    import tempfile

    with tempfile.TemporaryDirectory() as d:
        page = Path(d) / "page.html"
        with urllib.request.urlopen(page_url, timeout=60) as resp:  # noqa: S310  a fixed https URL from the deploy's settings
            page.write_bytes(resp.read())
        got = hashlib.sha256(page.read_bytes()).hexdigest()
        if got != page_sha256:
            say(f"FAIL: the page at {page_url} has sha256 {got}, not {page_sha256}")
            return CHECK_FAILED
        try:
            absent = left_out(page, checkpoint_key, responder_key, capsulectl)
            if not absent:
                say("FAIL: the page leaves no case out, so there is nothing to fetch")
                return CHECK_FAILED
            case = absent[0]["record"]
            result = fetch(page, checkpoint_key, responder_key, capsulectl, "--endpoint", endpoint, "--page-case", case)
        except NoResult as exc:
            say(f"FAIL: {exc}")
            return CHECK_FAILED
        line = next((c for c in result.get("cases", []) if c.get("record") == case), {})
        asked = str(result.get("request_url", ""))
        if line.get("line") == "fetched, checked" and not asked.startswith(endpoint.rstrip("/") + "/"):
            say(f"FAIL: the manifest's request URL is {asked or 'not given'}, not on {endpoint}")
            return CHECK_FAILED
        if line.get("line") == "fetched, checked":
            say(f"OK: {endpoint} answered case {case} and it checked against the page")
            return CHECK_OK
        detail = str(line.get("detail", ""))
        say(f"{'THROTTLED' if '429' in detail else 'FAIL'}: case {case}: {line.get('line', 'no line')}: {detail}")
        return CHECK_THROTTLED if "429" in detail else CHECK_FAILED


if __name__ == "__main__":
    import argparse

    ap = argparse.ArgumentParser(description="One verified fetch from the hosted cases endpoint (DEPLOY.md 10).")
    ap.add_argument("command", choices=["check"])
    for flag in ("--endpoint", "--page-url", "--page-sha256", "--checkpoint-key", "--responder-key"):
        ap.add_argument(flag, required=True)
    ap.add_argument("--capsulectl", default="capsulectl")
    a = ap.parse_args()
    sys.exit(check(a.endpoint, a.page_url, a.page_sha256, a.checkpoint_key, a.responder_key, a.capsulectl))
