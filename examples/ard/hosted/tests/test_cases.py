# SPDX-License-Identifier: Apache-2.0
"""The hosted cases endpoint's front (cases.py, evidencebook#2125): the per-client limit, the durable daily allowance,
the two routes it forwards, and the seed's steps. serve itself is stood in for by a small HTTP server on this machine."""
import asyncio
import json
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import pytest

import cases
import hostlimits
import state

MiB = 1 << 20
ANSWER = 415_000  # one case answer on the wire, about


class Clock:
    def __init__(self, t=1_766_275_200.0):  # 2025-12-21T00:00:00Z
        self.t = t

    def __call__(self):
        return self.t


class CountingStore(state.LocalStore):
    """A local store that counts calls and can fail the next ones."""

    def __init__(self, root):
        super().__init__(root)
        self.calls, self.fail_puts = 0, []

    def get(self, name):
        self.calls += 1
        return super().get(name)

    def put(self, name, data, if_generation_match):
        self.calls += 1
        if self.fail_puts:
            raise self.fail_puts.pop(0)
        return super().put(name, data, if_generation_match)


def taken(store, clock):
    got = state.LocalStore.get(store, cases.Allowance.name(cases.utc_day(clock())))
    return json.loads(got[0])["taken"] if got else 0


# ---- client keys and the per-client limiter ----

def test_client_key_groups_an_ipv6_64_and_keeps_ipv4():
    assert cases.client_key("2001:db8:1:2:aaaa::1") == cases.client_key("2001:db8:1:2:ffff::9") == "2001:db8:1:2::/64"
    assert cases.client_key("2001:db8:1:3::1") != cases.client_key("2001:db8:1:2::1")
    assert cases.client_key("9.9.9.9") == "9.9.9.9"
    assert cases.client_key("::ffff:9.9.9.9") == "9.9.9.9"
    assert cases.client_key("not an address") == "not an address"


def test_limiter_retry_after_is_when_the_oldest_request_leaves_the_window():
    c = Clock(0.0)
    r = hostlimits.RateLimiter(3, 3600, c)
    for t in (0, 10, 20):
        c.t = t
        assert r.allow("k")
    c.t = 30
    assert not r.allow("k")
    assert r.retry_after("k") == 3570
    c.t = 3599.9
    assert not r.allow("k")
    c.t = 3600  # the first request leaves the window exactly now
    assert r.allow("k")


def test_limiter_bounds_its_keys_and_drops_expired_ones_without_a_scan():
    c = Clock(0.0)
    r = hostlimits.RateLimiter(1, 60, c, max_keys=3)
    assert all(r.allow(k) for k in "abc")
    assert not r.allow("d")  # the table is full of live keys: an unseen key waits
    assert r.retry_after("d") == 60
    c.t = 60  # every key's window has passed: they are dropped as they are met
    assert r.allow("d") and r.allow("e") and r.allow("f")
    assert len(r._seen) == 3


# ---- the daily allowance ----

def test_allowance_takes_blocks_and_refuses_past_the_day(tmp_path):
    c = Clock()
    a = cases.Allowance(state.LocalStore(tmp_path), day_bytes=20 * MiB, block=8 * MiB, clock=c)
    assert a.charge(5 * MiB) and a.charge(5 * MiB)  # the second takes a second block
    assert taken(a.store, c) == 16 * MiB
    assert a.charge(9 * MiB)  # the last 4 MiB of the day come as a short block
    assert taken(a.store, c) == 20 * MiB
    assert not a.charge(2 * MiB) and a.spent()


def test_a_spent_day_makes_no_bucket_call(tmp_path):
    c = Clock()
    store = CountingStore(tmp_path)
    a = cases.Allowance(store, day_bytes=8 * MiB, block=8 * MiB, clock=c)
    assert a.charge(8 * MiB)
    assert not a.charge(1)
    calls = store.calls
    assert not a.charge(1) and not a.charge(1)
    assert store.calls == calls


def test_a_restart_forfeits_its_block_and_never_gives_more(tmp_path):
    c = Clock()
    store = state.LocalStore(tmp_path)
    first = cases.Allowance(store, day_bytes=16 * MiB, block=8 * MiB, clock=c)
    assert first.charge(1 * MiB)
    second = cases.Allowance(store, day_bytes=16 * MiB, block=8 * MiB, clock=c)  # a new instance over the same bucket
    assert second.charge(8 * MiB)
    third = cases.Allowance(store, day_bytes=16 * MiB, block=8 * MiB, clock=c)
    assert not third.charge(1)  # 16 MiB taken; 9 MiB charged, the rest forfeited


def test_two_instances_taking_at_once_share_the_day(tmp_path):
    c = Clock()
    store = state.LocalStore(tmp_path)
    fronts = [cases.Allowance(store, day_bytes=64 * MiB, block=8 * MiB, clock=c) for _ in range(4)]
    results = []

    def spend(a):
        while a.charge(MiB):
            results.append(1)
    ts = [threading.Thread(target=spend, args=(a,)) for a in fronts]
    [t.start() for t in ts]
    [t.join() for t in ts]
    assert sum(results) == 64 and taken(store, c) == 64 * MiB


def test_a_conflict_reads_again(tmp_path):
    c = Clock()
    store = CountingStore(tmp_path)
    store.fail_puts = [state.Conflict("x")]
    a = cases.Allowance(store, day_bytes=16 * MiB, block=8 * MiB, clock=c)
    assert a.charge(MiB) and taken(store, c) == 8 * MiB


def test_a_throttled_write_waits_and_takes_once(tmp_path):
    c, waits = Clock(), []
    store = CountingStore(tmp_path)
    store.fail_puts = [state.Throttled("x"), state.Throttled("x")]
    a = cases.Allowance(store, day_bytes=16 * MiB, block=8 * MiB, clock=c, sleep=waits.append)
    assert a.charge(MiB)
    assert waits == [0.5, 1.0] and taken(store, c) == 8 * MiB  # one block, not three


def test_throttled_too_long_or_a_bucket_error_refuses(tmp_path):
    c = Clock()
    store = CountingStore(tmp_path)
    store.fail_puts = [state.Throttled("x")] * cases.THROTTLE_TRIES
    a = cases.Allowance(store, clock=c, sleep=lambda s: None)
    with pytest.raises(cases.Unavailable):
        a.charge(1)
    store.fail_puts = [OSError("bucket down")]
    with pytest.raises(cases.Unavailable):
        a.charge(1)
    assert taken(store, c) == 0


def test_yesterdays_block_is_not_spent_today(tmp_path):
    c = Clock(1_766_275_200.0 - 10)  # ten seconds before midnight UTC
    store = state.LocalStore(tmp_path)
    a = cases.Allowance(store, day_bytes=8 * MiB, block=8 * MiB, clock=c)
    assert a.charge(MiB)  # yesterday: 7 MiB still held
    c.t += 20
    assert a.charge(8 * MiB)  # today: a full block of today's own, not yesterday's 7 MiB plus 1
    assert not a.charge(1)
    assert taken(store, c) == 8 * MiB


def test_hourly_cold_probes_leave_room_for_two_audits(tmp_path):
    c = Clock()
    store = state.LocalStore(tmp_path)
    for _ in range(24):  # each probe on a new instance (Cloud Run stops an idle one within about 15 minutes)
        assert cases.Allowance(store, clock=c).charge(ANSWER)
    auditor = cases.Allowance(store, clock=c)
    assert all(auditor.charge(ANSWER) for _ in range(2 * 46))


# ---- the front ----

class Upstream:
    """Stands in for ``book serve``: its manifest, and POST answers of a set size."""

    def __init__(self, size=ANSWER):
        self.size, self.posts = size, 0
        up = self

        class H(BaseHTTPRequestHandler):
            def log_message(self, *a):
                pass

            def do_GET(self):
                body = b'{"request_url":"/evidence-request"}'
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def do_POST(self):
                self.rfile.read(int(self.headers["Content-Length"]))
                up.posts += 1
                body = b"x" * up.size
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
        self.srv = ThreadingHTTPServer(("127.0.0.1", 0), H)
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()
        self.addr = f"127.0.0.1:{self.srv.server_address[1]}"

    def close(self):
        self.srv.shutdown()


@pytest.fixture
def upstream():
    u = Upstream()
    yield u
    u.close()


def call(app, method, path, body=b"", peer="1.1.1.1", headers=None):
    sent = []
    hdrs = {"content-type": "application/json", "content-length": str(len(body)), **(headers or {})}
    scope = {"type": "http", "method": method, "path": path, "client": (peer, 1),
             "headers": [(k.encode(), v.encode()) for k, v in hdrs.items()]}

    async def receive():
        return {"type": "http.request", "body": body, "more_body": False}

    async def send(m):
        sent.append(m)
    asyncio.run(app(scope, receive, send))
    headers = {k.decode(): v.decode() for k, v in sent[0]["headers"]}
    return sent[0]["status"], headers, sent[1]["body"]


def front(tmp_path, upstream, per_client=cases.PER_CLIENT, day_bytes=cases.DAY_BYTES, store=None, clock=None):
    c = clock or Clock()
    a = cases.Allowance(store or state.LocalStore(tmp_path), day_bytes=day_bytes, clock=c, sleep=lambda s: None)
    return cases.CasesFront(upstream.addr, a, hostlimits.RateLimiter(per_client, cases.CLIENT_WINDOW_S), clock=c)


def test_forwards_the_manifest_and_an_answer(tmp_path, upstream):
    app = front(tmp_path, upstream)
    status, headers, body = call(app, "GET", cases.MANIFEST)
    assert status == 200 and json.loads(body)["request_url"] == "/evidence-request"
    status, headers, body = call(app, "POST", cases.REQUEST, b"{}")
    assert status == 200 and len(body) == ANSWER and headers["content-type"] == "application/json"
    assert call(app, "HEAD", cases.MANIFEST)[2] == b""


def test_forwards_nothing_else(tmp_path, upstream):
    app = front(tmp_path, upstream)
    for method, path in (("GET", cases.REQUEST), ("POST", cases.MANIFEST), ("GET", "/"), ("POST", "/mcp"),
                         ("GET", "/.well-known/evidence-manifest/x")):
        assert call(app, method, path)[0] == 404
    assert upstream.posts == 0
    assert call(app, "GET", "/health")[0] == 200


def test_a_client_over_its_limit_gets_429_and_others_are_answered(tmp_path, upstream):
    app = front(tmp_path, upstream, per_client=2)
    assert call(app, "GET", cases.MANIFEST)[0] == 200
    assert call(app, "POST", cases.REQUEST, b"{}")[0] == 200
    status, headers, body = call(app, "POST", cases.REQUEST, b"{}")
    assert status == 429 and json.loads(body)["type"] == cases.CLIENT_LIMIT
    assert int(headers["retry-after"]) == cases.CLIENT_WINDOW_S
    assert headers["content-type"] == "application/problem+json"
    assert call(app, "POST", cases.REQUEST, b"{}", peer="2.2.2.2")[0] == 200
    # the address Google's front end appended is the one limited, not the socket peer
    assert call(app, "POST", cases.REQUEST, b"{}", headers={"x-forwarded-for": "6.6.6.6, 3.3.3.3"})[0] == 200
    assert upstream.posts == 3


def test_the_spent_allowance_refuses_answers_but_not_the_manifest(tmp_path, upstream):
    c = Clock(1_766_275_200.0 + 3600)
    app = front(tmp_path, upstream, day_bytes=2 * ANSWER, clock=c)
    assert call(app, "POST", cases.REQUEST, b"{}")[0] == 200
    assert call(app, "POST", cases.REQUEST, b"{}", peer="2.2.2.2")[0] == 200
    status, headers, body = call(app, "POST", cases.REQUEST, b"{}", peer="3.3.3.3")
    assert status == 429 and json.loads(body)["type"] == cases.DAILY_ALLOWANCE
    assert int(headers["retry-after"]) == 86400 - 3600
    posts = upstream.posts
    assert call(app, "POST", cases.REQUEST, b"{}", peer="4.4.4.4")[0] == 429
    assert upstream.posts == posts  # once spent, serve is not asked at all
    assert call(app, "GET", cases.MANIFEST, peer="4.4.4.4")[0] == 200


def test_a_reply_that_cannot_be_charged_is_not_sent(tmp_path, upstream):
    app = front(tmp_path, upstream, day_bytes=ANSWER + 10)
    assert call(app, "POST", cases.REQUEST, b"{}")[0] == 200
    status, _, body = call(app, "POST", cases.REQUEST, b"{}", peer="2.2.2.2")  # 10 bytes are left: the reply is held back
    assert status == 429 and b"x" not in body


def test_a_bucket_error_refuses(tmp_path, upstream):
    store = CountingStore(tmp_path)
    store.fail_puts = [OSError("down")]
    app = front(tmp_path, upstream, store=store)
    status, headers, body = call(app, "POST", cases.REQUEST, b"{}")
    assert status == 503 and json.loads(body)["type"] == cases.ALLOWANCE_UNAVAILABLE and b"x" not in body


def test_an_oversized_request_is_refused_before_serve(tmp_path, upstream):
    app = front(tmp_path, upstream)
    assert call(app, "POST", cases.REQUEST, b"{" * (cases.MAX_REQUEST + 1))[0] == 413
    assert call(app, "POST", cases.REQUEST, b"{}", headers={"content-length": str(cases.MAX_REQUEST + 1)})[0] == 413
    assert upstream.posts == 0


def test_an_oversized_reply_is_not_sent(tmp_path):
    u = Upstream(size=cases.MAX_REPLY + 1)
    try:
        status, _, body = call(front(tmp_path, u), "POST", cases.REQUEST, b"{}")
    finally:
        u.close()
    assert status == 502 and len(body) < 1000


def test_serve_not_answering_is_502(tmp_path):
    a = cases.Allowance(state.LocalStore(tmp_path))
    assert call(cases.CasesFront("127.0.0.1:1", a), "POST", cases.REQUEST, b"{}")[0] == 502


# ---- the day's request count and the switch-off ----

class Switch:
    """Stands in for the Cloud Run API call."""

    def __init__(self, said="accepted (HTTP 200)", hold=None):
        self.calls, self.said, self.hold = 0, said, hold

    def __call__(self):
        self.calls += 1
        if self.hold is not None:
            self.hold.wait(10)
        if isinstance(self.said, Exception):
            raise self.said
        return self.said


def counter(store, limit=100, batch=10, clock=None, mono=None, revision="cases-1", switch=None):
    return cases.DayRequests(store, limit, batch, revision, switch or Switch(), clock or Clock(), lambda s: None,
                             mono or Clock(0.0))


def add(c, n):
    async def run():
        for _ in range(n):
            await c.add()
    asyncio.run(run())


def stored(store, c, day=None):
    got = state.LocalStore.get(store, c.name(day or cases.utc_day(c.clock())))
    return sum(json.loads(got[0])["instances"].values()) if got else 0


def test_every_request_counts_refused_ones_too(tmp_path, upstream):
    app = front(tmp_path, upstream, per_client=1)
    app.requests = counter(app.allowance.store)
    assert [call(app, m, p, peer="1.1.1.1")[0] for m, p in
            (("GET", "/health"), ("GET", "/nothing"), ("GET", cases.MANIFEST), ("GET", cases.MANIFEST))] == [200, 404, 200, 429]
    assert app.requests.own == 4


def test_the_count_is_written_once_per_batch(tmp_path):
    store = CountingStore(tmp_path)
    c = counter(store)
    add(c, 9)
    assert store.calls == 0
    add(c, 1)
    assert store.calls == 2 and stored(store, c) == 10  # one read, one write
    add(c, 25)
    assert store.calls == 6 and stored(store, c) == 30 and c.own == 35


def test_the_switch_is_made_at_the_limit_and_not_before(tmp_path):
    c = counter(state.LocalStore(tmp_path), limit=95)
    add(c, 94)
    assert c.switch.calls == 0 and not c.over
    add(c, 1)
    assert c.switch.calls == 1 and c.over


def test_the_total_holds_across_a_restart_less_what_was_not_written(tmp_path):
    store = state.LocalStore(tmp_path)
    add(counter(store), 58)
    c = counter(store)
    add(c, 49)
    assert stored(store, c) == 90 and not c.over
    add(c, 1)
    assert stored(store, c) == 100 and c.own == 50 and c.switch.calls == 1


def test_two_instances_share_one_total(tmp_path):
    store = state.LocalStore(tmp_path)
    a, b = counter(store), counter(store)
    for _ in range(4):
        add(a, 10)
        add(b, 10)
    add(a, 10)
    assert not a.over
    add(b, 10)
    assert b.over and b.switch.calls == 1 and b.own == 50


def test_a_conflicting_or_throttled_write_counts_once(tmp_path):
    store = CountingStore(tmp_path)
    store.fail_puts = [state.Conflict("x"), state.Throttled("x")]
    c = counter(store)
    add(c, 10)
    assert stored(store, c) == 10 and c.written == 10


def test_writes_that_land_without_an_answer_count_nothing_twice(tmp_path):
    class Landed(state.LocalStore):
        def put(self, name, data, gen):
            super().put(name, data, gen)
            raise OSError("timed out")
    store, mono = Landed(tmp_path), Clock(0.0)
    c = counter(store, mono=mono)
    for _ in range(5):  # five writes, every answer lost
        add(c, 10)
        mono.t += cases.WRITE_RETRY_S
    assert stored(store, c) == 41 and c.own == 50 and c.written == 0  # 10, 11, 21, 31, 41: each replaced the one before


def test_a_failed_write_is_tried_again_after_its_pause(tmp_path, capsys):
    store, mono = CountingStore(tmp_path), Clock(0.0)
    store.fail_puts = [OSError("down")]
    c = counter(store, mono=mono)
    add(c, 30)
    assert store.calls == 2 and capsys.readouterr().out.count("not written") == 1  # not once per request
    mono.t += cases.WRITE_RETRY_S
    add(c, 1)
    assert stored(store, c) == 31


@pytest.mark.parametrize("bad", [b"{}", b"[]", b"null", b"x"])
def test_an_object_without_its_count_is_refused_not_read_as_zero(tmp_path, bad):
    store, clock = state.LocalStore(tmp_path), Clock()
    a, c = cases.Allowance(store, clock=clock, sleep=lambda s: None), counter(store, clock=clock)
    store.put(a.name(cases.utc_day(clock())), bad, 0)
    store.put(c.name(cases.utc_day(clock())), bad, 0)
    with pytest.raises(cases.Unavailable):
        a.charge(1)
    add(c, 100)
    assert c.written == 0 and c.switch.calls == 1  # the own count still switches it off


def test_a_bucket_that_is_down_does_not_hide_a_flood(tmp_path):
    class Down(state.LocalStore):
        def get(self, name):
            raise OSError("down")
    c = counter(Down(tmp_path))
    add(c, 99)
    assert c.switch.calls == 0 and c.written == 0
    add(c, 1)
    assert c.switch.calls == 1


def test_a_new_revision_counts_from_zero(tmp_path):
    store = state.LocalStore(tmp_path)
    add(counter(store), 100)
    c = counter(store, revision="cases-2")
    add(c, 10)
    assert stored(store, c) == 10 and not c.over


def test_a_new_day_counts_from_zero_but_an_instance_over_the_limit_stays_over(tmp_path):
    store, clock = state.LocalStore(tmp_path), Clock()
    c = counter(store, clock=clock)
    add(c, 95)
    first = cases.utc_day(clock())
    clock.t += 86400
    add(c, 10)
    assert stored(store, c, first) == 90 and stored(store, c) == 10 and c.own == 10 and not c.over
    add(c, 90)
    assert c.over
    clock.t += 86400
    add(c, 1)
    assert c.over and c.own == 1


class Slow(state.LocalStore):
    """A store whose reads wait for ``go``."""

    def __init__(self, root):
        super().__init__(root)
        self.go, self.reads = threading.Event(), 0

    def get(self, name):
        self.reads += 1
        self.go.wait(10)
        return super().get(name)


def test_requests_during_a_slow_write_are_written_with_it(tmp_path):
    store = Slow(tmp_path)
    c = counter(store)

    async def run():
        tasks = [asyncio.create_task(c.add()) for _ in range(10)]
        await asyncio.sleep(0.05)
        tasks += [asyncio.create_task(c.add()) for _ in range(25)]
        await asyncio.sleep(0.05)
        assert store.reads == 1 and c.own == 35
        store.go.set()
        await asyncio.gather(*tasks)
    asyncio.run(run())
    assert stored(store, c) == c.written == 35 and store.reads == 2


def test_a_write_that_ends_after_midnight_leaves_the_new_day_alone(tmp_path):
    store, clock = Slow(tmp_path), Clock()
    c = counter(store, clock=clock)
    first = cases.utc_day(clock())

    async def run():
        tasks = [asyncio.create_task(c.add()) for _ in range(10)]
        await asyncio.sleep(0.05)
        clock.t += 86400
        await c.add()
        store.go.set()
        await asyncio.gather(*tasks)
    asyncio.run(run())
    assert stored(store, c, first) == 10 and stored(store, c) == 0 and (c.own, c.written) == (1, 0)


def test_a_cancelled_request_still_switches_off_on_the_shared_total(tmp_path):
    store = Slow(tmp_path)
    c = counter(store)
    state.LocalStore(tmp_path).put(c.name(cases.utc_day(c.clock())), b'{"instances":{"old":95}}', 0)

    async def run():
        tasks = [asyncio.create_task(c.add()) for _ in range(10)]
        await asyncio.sleep(0.05)
        tasks[-1].cancel()
        await asyncio.gather(*tasks, return_exceptions=True)
        store.go.set()
        await c._writing
    asyncio.run(run())
    assert c.own == 10 and c.over and c.switch.calls == 1


@pytest.mark.parametrize("bad", ["null", '{"old":null}', '{"old":"5"}', '{"old":-5}', '{"old":true}', '{"old":1.5}', "[1]"])
def test_counts_that_are_not_counts_are_left_alone(tmp_path, bad):
    store = state.LocalStore(tmp_path)
    c = counter(store)
    name, was = c.name(cases.utc_day(c.clock())), f'{{"instances":{bad}}}'.encode()
    store.put(name, was, 0)
    add(c, 99)
    assert store.get(name)[0] == was and c.written == 0 and c.switch.calls == 0
    add(c, 1)
    assert c.switch.calls == 1


def test_a_cancelled_request_does_not_let_a_second_write_or_switch_start(tmp_path):
    store, go = Slow(tmp_path), threading.Event()
    c = counter(store, limit=11, switch=Switch(hold=go))

    async def run():
        for want in (10, 11):  # the tenth starts the write, the eleventh the switch
            tasks = [asyncio.create_task(c.add()) for _ in range(want - c.own)]
            await asyncio.sleep(0.05)
            tasks[-1].cancel()
            await asyncio.gather(*tasks, return_exceptions=True)
        for _ in range(20):
            await asyncio.wait_for(c.add(), 5)
        assert store.reads == 1 and c.switch.calls == 1
        go.set()
        store.go.set()
        await asyncio.gather(c._writing, c._switching)
    asyncio.run(run())
    assert c.written == 31 and c.switch.calls == 1


def test_a_hanging_write_does_not_hold_the_switch_back(tmp_path):
    go = threading.Event()

    class Hung(state.LocalStore):
        def get(self, name):
            go.wait(10)
            raise OSError("down")
    c = counter(Hung(tmp_path), limit=12)

    async def run():
        writer = [asyncio.create_task(c.add()) for _ in range(11)]
        await asyncio.sleep(0.05)
        await asyncio.wait_for(c.add(), 5)
        assert c.switch.calls == 1 and not go.is_set()
        go.set()
        await asyncio.gather(*writer)
    asyncio.run(run())


def test_requests_during_a_slow_switch_make_one_attempt(tmp_path):
    go = threading.Event()
    c = counter(state.LocalStore(tmp_path), limit=1, switch=Switch(hold=go))

    async def run():
        first = asyncio.create_task(c.add())
        await asyncio.sleep(0.05)
        for _ in range(5):
            await asyncio.wait_for(c.add(), 5)
        go.set()
        await first
    asyncio.run(run())
    assert c.switch.calls == 1


@pytest.mark.parametrize("said", ["accepted (HTTP 200)", "refused (HTTP 403)", OSError("down")])
def test_the_switch_is_tried_again_after_its_pause_whatever_it_said(tmp_path, said, capsys):
    mono = Clock(0.0)
    c = counter(state.LocalStore(tmp_path), limit=1, mono=mono, switch=Switch(said))
    add(c, 3)
    mono.t += cases.SWITCH_RETRY_S - 1
    add(c, 1)
    assert c.switch.calls == 1
    mono.t += 1
    add(c, 1)
    assert c.switch.calls == 2
    assert capsys.readouterr().out.count("switching it off") == 2


def test_over_the_limit_nothing_is_forwarded(tmp_path, upstream):
    app = front(tmp_path, upstream)
    app.requests = counter(app.allowance.store, limit=2)
    assert call(app, "POST", cases.REQUEST, b"{}")[0] == 200
    assert call(app, "GET", "/health")[0] == 200 and app.requests.switch.calls == 1  # /health is the one that reaches it
    status, _, body = call(app, "POST", cases.REQUEST, b"{}", peer="2.2.2.2")
    assert status == 503 and json.loads(body)["type"] == cases.DAILY_REQUESTS and upstream.posts == 1
    assert call(app, "GET", cases.MANIFEST, peer="2.2.2.2")[0] == 503


def test_the_front_builds_its_counter_from_the_environment(tmp_path, upstream, monkeypatch):
    monkeypatch.delenv("ARD_HOSTED_DAY_REQUESTS", raising=False)
    assert front(tmp_path, upstream).requests.limit == cases.DAY_REQUESTS == 100_000
    monkeypatch.setenv("ARD_HOSTED_DAY_REQUESTS", "2500")
    monkeypatch.setenv("K_REVISION", "cases-00002-abc")
    r = front(tmp_path, upstream).requests
    assert r.limit == 2500 and r.batch == 1000 and r.name("2026-12-27") == "cases/requests/2026-12-27/cases-00002-abc.json"
    for bad in ("", "0", "-1", "1e3", "100001", "\u0665", "x"):
        with pytest.raises(SystemExit):
            cases.request_limit(bad)


@pytest.fixture
def cloud():
    """The metadata server and the Cloud Run API, as switch_off calls them."""
    seen = {"status": 200, "patch": []}

    class H(BaseHTTPRequestHandler):
        def log_message(self, *a):
            pass

        def _say(self, status, body):
            self.send_response(status)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self):
            assert self.headers["Metadata-Flavor"] == "Google"
            self._say(200, {"/computeMetadata/v1/project/project-id": b"proj",
                            "/computeMetadata/v1/instance/region": b"projects/12/regions/us-central1",
                            "/computeMetadata/v1/instance/service-accounts/default/token": b'{"access_token":"tok-secret"}',
                            }[self.path])

        def do_PATCH(self):
            body = self.rfile.read(int(self.headers["Content-Length"]))
            seen["patch"].append((self.path, self.headers["Authorization"], json.loads(body)))
            self._say(seen["status"], b"{}")
    srv = ThreadingHTTPServer(("127.0.0.1", 0), H)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    seen["url"] = f"http://127.0.0.1:{srv.server_address[1]}"
    yield seen
    srv.shutdown()


def test_switch_off_sets_the_service_to_no_instance(cloud, monkeypatch):
    monkeypatch.setenv("K_SERVICE", "cases")
    assert cases.switch_off(metadata=cloud["url"], api=cloud["url"]) == "accepted (HTTP 200)"
    assert cloud["patch"] == [("/v2/projects/proj/locations/us-central1/services/cases"
                               "?updateMask=scaling.scalingMode,scaling.manualInstanceCount", "Bearer tok-secret",
                               {"scaling": {"scalingMode": "MANUAL", "manualInstanceCount": 0}})]


def test_the_log_says_what_happened_and_never_the_token(cloud, tmp_path, capfd):
    def once(status, api):
        cloud["status"] = status
        c = counter(state.LocalStore(tmp_path), limit=1, switch=lambda: cases.switch_off("cases", cloud["url"], api))
        add(c, 1)
        out, err = capfd.readouterr()
        assert "tok-secret" not in out + err and err == ""
        return out
    assert "switching it off: accepted (HTTP 200)" in once(200, cloud["url"])
    assert "switching it off: refused (HTTP 403)" in once(403, cloud["url"])
    assert "switching it off: failed: URLError" in once(200, "http://127.0.0.1:1")
    assert "switching it off: failed: InvalidURL" in once(200, cloud["url"] + "/a b")  # an exception that quotes its input


def test_off_cloud_run_nothing_is_called(cloud, monkeypatch):
    monkeypatch.delenv("K_SERVICE", raising=False)
    assert cases.switch_off(metadata=cloud["url"], api=cloud["url"]) == "not on Cloud Run, nothing to switch"
    assert cloud["patch"] == []


# ---- the seed ----

def fake_run(home):
    """Stands in for capsulectl and the runbook's scripts: writes what each step leaves for the next."""
    seen = []

    def run(cmd, cwd, env, stdout=None, **kw):
        seen.append(cmd)
        if cmd[1:3] == ["key", "generate"]:
            stdout.write(json.dumps({"public_key": cmd[4].split(".")[0] + "-pub"}).encode())
        elif len(cmd) > 2 and cmd[2] == "rows":
            (cwd / "tau2").mkdir()
        elif cmd[1:3] == ["book", "backfill"]:
            stdout.write(b"{}")
        elif len(cmd) > 2 and cmd[2] == "cases":
            (cwd / "tau2" / "plan.json").write_text(json.dumps({"conversations": [{"task_id": 1, "book_id": "c1"},
                                                                                  {"task_id": 2, "book_id": "c2"}]}))
        elif "run_case_set.py" in cmd[1]:
            (cwd / "eu-report").mkdir()
            (cwd / "eu-report" / "report.html").write_bytes(b"<html>page</html>")
        (home / ".config" / "capsule").mkdir(parents=True, exist_ok=True)
        assert env["XDG_CONFIG_HOME"] == str(home / ".config")
    return run, seen


def test_seed_runs_the_runbook_and_publishes_create_only(tmp_path):
    store, home, said = state.LocalStore(tmp_path / "bucket"), tmp_path / "home", []
    run, seen = fake_run(home)
    cases.seed(store, home, tmp_path / "repo", "https://cases.example", run=run, capsulectl=fake_capsulectl(tmp_path, ""),
               say=said.append, now=Clock())
    judge = next(c for c in seen if "run_case_set.py" in c[1])
    assert judge[judge.index("--fetch-endpoint") + 1] == "https://cases.example"
    assert judge[judge.index("--carry") + 1] == "examples"  # the runner's default carries every case: nothing to fetch
    assert judge[judge.index("--holder-checkpoint-key") + 1] == "checkpoint-pub"
    assert "--judge-backend" not in judge  # the mock judge, the runner's default: no key, no model call
    assert not any("policy" in c for c in seen)  # no disclosure policy, so no store-side unsigned-ask limit
    assert [c[c.index("--case") + 1] for c in seen if c[1:4] == ["book", "case", "publish"]] == ["c1", "c2"]
    keys = json.loads(store.get(cases.PUBLIC_KEYS)[0])
    assert keys["checkpoint_key"] == "checkpoint-pub" and keys["responder_key"] == "producer-pub"
    assert store.get(cases.PUBLIC_PAGE)[0] == b"<html>page</html>"
    assert "checkpoint-pub" in said[0] and ".seed" not in said[0]
    # run again: the book stands; nothing is made again, and the public objects are what it holds
    run2, seen2 = fake_run(tmp_path / "home2")
    cases.seed(store, tmp_path / "home2", tmp_path / "repo", "https://cases.example", run=run2, say=said.append)
    assert seen2 == [] and json.loads(store.get(cases.PUBLIC_KEYS)[0]) == keys


@pytest.mark.parametrize("stop_at", [cases.PUBLIC_PAGE, cases.PUBLIC_KEYS])
def test_a_seed_that_stopped_after_the_book_finishes_with_the_same_keys(tmp_path, stop_at):
    class Stopping(state.LocalStore):
        stopped = False

        def put(self, name, data, if_generation_match):
            if name == stop_at and not self.stopped:
                self.stopped = True
                raise OSError("the job stopped here")
            return super().put(name, data, if_generation_match)
    store, home = Stopping(tmp_path / "bucket"), tmp_path / "home"
    run, _ = fake_run(home)
    with pytest.raises(OSError):
        cases.seed(store, home, tmp_path / "repo", "https://cases.example", run=run, capsulectl=fake_capsulectl(tmp_path, ""),
               say=lambda s: None, now=Clock())
    run2, seen2 = fake_run(tmp_path / "home2")
    cases.seed(store, tmp_path / "home2", tmp_path / "repo", "https://cases.example", run=run2, say=lambda s: None)
    assert seen2 == []  # no new book, no new keys
    keys = json.loads(store.get(cases.PUBLIC_KEYS)[0])
    assert keys["checkpoint_key"] == "checkpoint-pub" and store.get(cases.PUBLIC_PAGE)[0] == b"<html>page</html>"


def test_a_page_that_leaves_no_case_out_is_never_published(tmp_path):
    run, _ = fake_run(tmp_path / "home")
    store = state.LocalStore(tmp_path / "bucket")
    with pytest.raises(SystemExit, match="leaves no case out"):
        cases.seed(store, tmp_path / "home", tmp_path / "repo", "https://cases.example",
                   run=run, capsulectl=fake_capsulectl(tmp_path, "", all_carried=True), say=lambda s: None, now=Clock())
    assert [store.get(o) for o in (cases.BOOK_OBJ, cases.PUBLIC_PAGE, cases.PUBLIC_KEYS)] == [None] * 3


def test_a_public_object_that_is_not_the_books_stops_the_seed(tmp_path):
    store, home = state.LocalStore(tmp_path / "bucket"), tmp_path / "home"
    run, _ = fake_run(home)
    store.put(cases.PUBLIC_PAGE, b"another page", 0)
    with pytest.raises(SystemExit, match="is not what"):
        cases.seed(store, home, tmp_path / "repo", "https://cases.example", run=run, capsulectl=fake_capsulectl(tmp_path, ""),
               say=lambda s: None, now=Clock())


def test_restore_puts_the_book_back(tmp_path):
    store, home = state.LocalStore(tmp_path / "bucket"), tmp_path / "home"
    run, _ = fake_run(home)
    cases.seed(store, home, tmp_path / "repo", "https://cases.example", run=run, capsulectl=fake_capsulectl(tmp_path, ""),
               say=lambda s: None, now=Clock())
    there = tmp_path / "instance"
    cases.restore(store, there)
    assert (there / cases.PAGE).read_bytes() == b"<html>page</html>"
    with pytest.raises(SystemExit, match="seed-cases"):
        cases.restore(state.LocalStore(tmp_path / "empty"), tmp_path / "x")


# ---- the check (the deploy's and the hourly probe's) ----

@pytest.fixture
def page_server(tmp_path):
    (tmp_path / "www").mkdir()
    (tmp_path / "www" / "eu.html").write_bytes(b"<html>the page</html>")
    import functools
    from http.server import SimpleHTTPRequestHandler

    class Quiet(SimpleHTTPRequestHandler):
        def log_message(self, *a):
            pass
    srv = ThreadingHTTPServer(("127.0.0.1", 0), functools.partial(Quiet, directory=str(tmp_path / "www")))
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    yield f"http://127.0.0.1:{srv.server_address[1]}/eu.html", __import__("hashlib").sha256(b"<html>the page</html>").hexdigest()
    srv.shutdown()


def fake_capsulectl(tmp_path, online_line, detail="", page_endpoint="https://cases.example", all_carried=False):
    """A capsulectl whose fetch reports two cases, one carried and one left out: offline the left-out one has no answer;
    against the endpoint it gets ``online_line``."""
    f = tmp_path / "capsulectl"
    f.write_text(f'''#!/usr/bin/env python3
import json, sys
a = sys.argv
offline = "http://127.0.0.1:9" in a
cases = [{{"case": "c1", "record": "r1", "line": "carried, checked here"}},
         {{"case": "c2", "record": "r2", "line": "carried, checked here" if {all_carried!r} else "no answer" if offline else {online_line!r},
          "detail": {detail!r}}}]
if not offline:
    assert a[a.index("--page-case") + 1] == "r2" and a[a.index("--responder-key") + 1] == "rk", a
    assert a[a.index("--endpoint") + 1] == "https://cases.example", a
out = {{"cases": cases}}
if not offline:
    out["request_url"] = {page_endpoint!r} + "/evidence-request"
print(json.dumps(out))
sys.exit(0 if {online_line!r} == "fetched, checked" or offline else 2)
''')
    f.chmod(0o755)
    return str(f)


@pytest.mark.parametrize("line,detail,want", [("fetched, checked", "", cases.CHECK_OK),
                                              ("no answer", "HTTP 429 is not a reply", cases.CHECK_THROTTLED),
                                              ("refused", "policy_declined", cases.CHECK_FAILED),
                                              ("failed", "the payload does not match its commitment", cases.CHECK_FAILED)])
def test_check_passes_only_a_fetched_and_checked_case(tmp_path, page_server, line, detail, want):
    url, digest = page_server
    said = []
    got = cases.check("https://cases.example", url, digest, "ck", "rk", fake_capsulectl(tmp_path, line, detail), say=said.append)
    assert got == want, said


def test_check_refuses_a_page_that_is_not_the_published_one(tmp_path, page_server):
    url, _ = page_server
    said = []
    assert cases.check("https://cases.example", url, "0" * 64, "ck", "rk", fake_capsulectl(tmp_path, "fetched, checked"),
                       say=said.append) == cases.CHECK_FAILED
    assert "sha256" in said[0]


def test_check_fails_a_manifest_that_sends_requests_elsewhere(tmp_path, page_server):
    url, digest = page_server
    said = []
    capsulectl = fake_capsulectl(tmp_path, "fetched, checked", page_endpoint="https://elsewhere.example")
    assert cases.check("https://cases.example", url, digest, "ck", "rk", capsulectl, say=said.append) == cases.CHECK_FAILED
    assert "elsewhere" in said[-1]


def test_a_refund_frees_its_slot_in_a_full_table():
    c = Clock(0.0)
    r = hostlimits.RateLimiter(2, 60, c, max_keys=2)
    assert r.allow("a") and r.allow("b")
    r.release("b")  # b's only event is given back: b holds no slot
    assert r.allow("c")


def test_a_partial_refund_that_leaves_an_older_key_behind_a_live_one_is_swept_when_full():
    c = Clock(0.0)
    r = hostlimits.RateLimiter(2, 60, c, max_keys=2)
    assert r.allow("a")
    c.t = 30
    assert r.allow("b") and r.allow("a")  # a moves to the end with an event at 30
    r.release("a")  # a's last event is 0 again, but it stays behind b
    c.t = 61  # a has expired; b (at 30) has not, and stands in front of it
    assert r.allow("c")


def test_a_block_taken_as_midnight_passes_is_dropped(tmp_path):
    c = Clock(1_766_275_200.0 - 1)  # one second before midnight UTC

    class Slow(state.LocalStore):
        def put(self, name, data, if_generation_match):
            gen = super().put(name, data, if_generation_match)
            c.t += 2  # the write lands after midnight
            return gen
    store = Slow(tmp_path)
    a = cases.Allowance(store, day_bytes=8, block=8, clock=c)
    assert a.charge(8)  # yesterday's block was dropped; today's paid for it
    assert not a.charge(1)
    yesterday = state.LocalStore.get(store, cases.Allowance.name("2025-12-20"))
    assert json.loads(yesterday[0])["taken"] == 8 and taken(store, c) == 8


def test_a_charge_gives_up_at_its_deadline(tmp_path):
    t = [0.0]
    store = CountingStore(tmp_path)
    store.fail_puts = [state.Throttled("x")] * 3

    def sleep(s):
        t[0] += s
    a = cases.Allowance(store, clock=Clock(), sleep=sleep, monotonic=lambda: t[0])
    t[0] = 0.0
    with pytest.MonkeyPatch.context() as mp:
        mp.setattr(cases, "TAKE_S", 1.0)
        with pytest.raises(cases.Unavailable):
            a.charge(1)
    assert t[0] <= 1.0 + 1e-9  # it never waited past its deadline


def test_the_allowance_bucket_has_no_library_retries_and_short_calls(monkeypatch):
    import sys
    import types
    calls = []

    class Blob:
        generation = 7

        def download_as_bytes(self, **kw):
            calls.append(("download", kw))
            return b"{}"

        def upload_from_string(self, data, **kw):
            calls.append(("upload", kw))

    class Bucket:
        def get_blob(self, name, **kw):
            calls.append(("get_blob", kw))
            return Blob()

        def blob(self, name):
            return Blob()
    storage = types.SimpleNamespace(Client=lambda: types.SimpleNamespace(bucket=lambda b: Bucket()))
    exc = types.SimpleNamespace(PreconditionFailed=type("P", (Exception,), {}), TooManyRequests=type("T", (Exception,), {}),
                                ServiceUnavailable=type("S", (Exception,), {}))
    monkeypatch.setitem(sys.modules, "google", types.ModuleType("google"))
    monkeypatch.setitem(sys.modules, "google.cloud", types.SimpleNamespace(storage=storage))
    monkeypatch.setitem(sys.modules, "google.cloud.storage", storage)
    monkeypatch.setitem(sys.modules, "google.api_core", types.ModuleType("google.api_core"))
    monkeypatch.setitem(sys.modules, "google.api_core.exceptions", exc)
    s = cases.allowance_store("b")
    s.get("x")
    s.put("x", b"{}", 7)
    assert calls and all(kw["retry"] is None and kw["timeout"] == cases.STORE_TIMEOUT_S for _, kw in calls)
    seller = state.GcsStore("b")  # the sellers keep the library's retries
    calls.clear()
    seller.get("x")
    assert all("retry" not in kw for _, kw in calls)


def test_a_body_past_its_deadline_or_cut_off_is_not_forwarded(monkeypatch):
    t = [0.0]
    monkeypatch.setattr(cases.time, "monotonic", lambda: t[0])

    def stream(msgs):
        it = iter(msgs)

        async def receive():
            t[0] += 4  # each chunk arrives four seconds after the last
            return next(it)
        return receive
    slow = [{"type": "http.request", "body": b"x", "more_body": True}] * 10
    assert asyncio.run(cases._read_body(stream(slow), {"content-length": "10"})) is None
    t[0] = 0.0
    cut = [{"type": "http.request", "body": b"x", "more_body": True}, {"type": "http.disconnect"}]
    assert asyncio.run(cases._read_body(stream(cut), {"content-length": "10"})) is None


def test_a_resumed_publication_keeps_the_seeded_origin(tmp_path):
    class Stopping(state.LocalStore):
        stopped = False

        def put(self, name, data, if_generation_match):
            if name == cases.PUBLIC_PAGE and not self.stopped:
                self.stopped = True
                raise OSError("the job stopped here")
            return super().put(name, data, if_generation_match)
    store = Stopping(tmp_path / "bucket")
    run, _ = fake_run(tmp_path / "home")
    with pytest.raises(OSError):
        cases.seed(store, tmp_path / "home", tmp_path / "repo", "https://cases.example", run=run, capsulectl=fake_capsulectl(tmp_path, ""),
               say=lambda s: None,
                   now=Clock())
    with pytest.raises(SystemExit, match="seeded for https://cases.example"):
        cases.seed(store, tmp_path / "home2", tmp_path / "repo", "https://other.example", run=fake_run(tmp_path / "home2")[0],
                   say=lambda s: None)
    assert store.get(cases.PUBLIC_KEYS) is None


def test_a_charge_waiting_behind_a_slow_one_gives_up_at_its_deadline(tmp_path, monkeypatch):
    monkeypatch.setattr(cases, "TAKE_S", 0.2)
    gate, entered = threading.Event(), threading.Event()

    class Slow(state.LocalStore):
        def put(self, name, data, if_generation_match):
            entered.set()
            gate.wait(5)
            return super().put(name, data, if_generation_match)
    a = cases.Allowance(Slow(tmp_path), clock=Clock())
    first = threading.Thread(target=a.charge, args=(1,))
    first.start()
    assert entered.wait(5)
    started = time.monotonic()
    with pytest.raises(cases.Unavailable, match="busy"):
        a.charge(1)
    assert time.monotonic() - started < 1.0
    gate.set()
    first.join(5)


def test_check_fails_a_page_that_leaves_no_case_out(tmp_path, page_server):
    url, digest = page_server
    said = []
    capsulectl = fake_capsulectl(tmp_path, "fetched, checked", all_carried=True)
    assert cases.check("https://cases.example", url, digest, "ck", "rk", capsulectl, say=said.append) == cases.CHECK_FAILED
    assert "leaves no case out" in said[-1]


def test_a_fetch_that_prints_no_result_is_reported_as_that_not_as_a_page_with_every_case(tmp_path, page_server):
    broken = tmp_path / "broken"
    broken.write_text("#!/bin/sh\necho 'plugin book not installed' >&2\nexit 1\n")
    broken.chmod(0o755)
    url, digest = page_server
    said = []
    assert cases.check("https://cases.example", url, digest, "ck", "rk", str(broken), say=said.append) == cases.CHECK_FAILED
    assert "plugin book not installed" in said[-1] and "leaves no case out" not in said[-1]
    store = state.LocalStore(tmp_path / "bucket")
    run, _ = fake_run(tmp_path / "home")
    with pytest.raises(cases.NoResult, match="plugin book not installed"):
        cases.seed(store, tmp_path / "home", tmp_path / "repo", "https://cases.example", run=run, capsulectl=str(broken),
                   say=lambda s: None, now=Clock())
    assert store.get(cases.BOOK_OBJ) is None


def test_the_check_runs_as_the_workflows_run_it(tmp_path, page_server):
    """By itself, from another directory, with no path set: conftest.py's path must not be what makes it import."""
    import os
    import subprocess
    import sys
    url, digest = page_server
    env = {k: v for k, v in os.environ.items() if k != "PYTHONPATH"}
    script = str(__import__("pathlib").Path(cases.__file__).resolve())
    out = subprocess.run([sys.executable, script, "check", "--endpoint", "https://cases.example", "--page-url", url,
                          "--page-sha256", digest, "--checkpoint-key", "ck", "--responder-key", "rk", "--capsulectl",
                          fake_capsulectl(tmp_path, "fetched, checked")], capture_output=True, text=True, cwd=tmp_path, env=env)
    assert out.returncode == cases.CHECK_OK, out.stderr
    assert out.stdout.startswith("OK: ")
