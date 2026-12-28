# SPDX-License-Identifier: Apache-2.0
import asyncio

import hostlimits as limits


class Clock:
    def __init__(self):
        self.t = 0.0

    def __call__(self):
        return self.t


def test_rate_limiter_window():
    c = Clock()
    r = limits.RateLimiter(3, 60, c)
    assert [r.allow("k") for _ in range(4)] == [True, True, True, False]
    assert r.allow("other")
    c.t = 61
    assert r.allow("k")


def test_client_address_is_the_last_forwarded_entry():
    assert limits.client_address({"x-forwarded-for": "6.6.6.6, 9.9.9.9"}, "10.0.0.1") == "9.9.9.9"
    assert limits.client_address({}, "10.0.0.1") == "10.0.0.1"


def test_new_books_per_address_and_per_seller():
    c = Clock()
    n = limits.NewBooks(per_ip=2, per_seller=3, clock=c)
    assert n.allow("a") and n.allow("a") and not n.allow("a")
    assert n.allow("b")  # the third seller slot: a's refused attempt did not spend one
    assert not n.allow("c")
    c.t = limits.DAY_S + 1
    assert n.allow("a")


def _call(app, path="/mcp", headers=None, peer="1.1.1.1"):
    sent = []
    scope = {"type": "http", "path": path, "client": (peer, 1), "method": "POST",
             "headers": [(k.encode(), v.encode()) for k, v in (headers or {}).items()]}

    async def receive():
        return {"type": "http.request", "body": b""}

    async def send(m):
        sent.append(m)
    asyncio.run(app(scope, receive, send))
    return sent[0]["status"]


def test_ip_limits_429_413_and_health_exempt():
    async def ok(scope, receive, send):
        await send({"type": "http.response.start", "status": 200, "headers": []})
    app = limits.IpLimits(ok, limits.RateLimiter(2))
    assert [_call(app) for _ in range(3)] == [200, 200, 429]
    assert _call(app, "/health") == 200
    assert _call(app, headers={"content-length": str(limits.MAX_BODY + 1)}, peer="2.2.2.2") == 413
    assert _call(app, headers={"x-forwarded-for": "7.7.7.7"}) == 200  # another address has its own allowance


def test_a_chunked_body_is_counted_as_it_is_read():
    chunks = [{"type": "http.request", "body": b"x" * (limits.MAX_BODY // 2 + 1), "more_body": True}] * 2

    async def reader(scope, receive, send):
        while True:
            m = await receive()
            if not m.get("more_body"):
                break
        await send({"type": "http.response.start", "status": 200, "headers": []})
    sent, it = [], iter(chunks)

    async def receive():
        return next(it)

    async def send(m):
        sent.append(m)
    scope = {"type": "http", "path": "/mcp", "client": ("1.1.1.1", 1), "method": "POST", "headers": []}  # no content-length
    asyncio.run(limits.IpLimits(reader)(scope, receive, send))
    assert sent[0]["status"] == 413


def test_a_body_that_stops_arriving_is_cut_off(monkeypatch):
    monkeypatch.setattr(limits, "READ_S", 0.2)

    async def reader(scope, receive, send):
        await receive()
    sent = []

    async def receive():
        await asyncio.sleep(30)  # a client that sent its headers and then nothing

    async def send(m):
        sent.append(m)
    scope = {"type": "http", "path": "/mcp", "client": ("1.1.1.1", 1), "method": "POST", "headers": []}
    asyncio.run(limits.IpLimits(reader)(scope, receive, send))
    assert sent[0]["status"] == 413


def test_new_books_refund_returns_both_allowances():
    n = limits.NewBooks(per_ip=1, per_seller=1, clock=Clock())
    assert n.allow("a") and not n.allow("a")
    n.refund("a")
    assert n.allow("a")


def test_waiting_for_the_client_to_disconnect_after_the_body_is_not_a_slow_body(monkeypatch):
    """The MCP transport calls receive() again after the body to see the client leave: a slow answer must not trip the body limit."""
    monkeypatch.setattr(limits, "READ_S", 0.2)
    sent = []
    msgs = iter([{"type": "http.request", "body": b"{}", "more_body": False}])

    async def receive():
        try:
            return next(msgs)
        except StopIteration:
            await asyncio.sleep(0.6)  # longer than READ_S: the client has not left yet
            return {"type": "http.disconnect"}

    async def app(scope, receive, send):
        await receive()  # the body
        assert (await receive())["type"] == "http.disconnect"  # the transport's disconnect watch, after READ_S has passed
        await send({"type": "http.response.start", "status": 200, "headers": []})

    async def send(m):
        sent.append(m)
    scope = {"type": "http", "path": "/mcp", "client": ("1.1.1.1", 1), "method": "POST", "headers": []}
    asyncio.run(limits.IpLimits(app)(scope, receive, send))
    assert sent[0]["status"] == 200


def test_limiter_bounds_its_keys_and_drops_expired_ones():
    c = Clock()
    r = limits.RateLimiter(1, 60, c, max_keys=3)
    assert all(r.allow(k) for k in "abc")
    assert not r.allow("d")  # the table is full of live keys: an unseen key waits
    c.t = 60  # every key's window has passed: they are dropped as they are met
    assert r.allow("d") and r.allow("e") and r.allow("f")
    assert len(r._seen) == 3


def test_a_refund_frees_its_slot_in_a_full_table():
    c = Clock()
    r = limits.RateLimiter(2, 60, c, max_keys=2)
    assert r.allow("a") and r.allow("b")
    r.release("b")  # b's only event is given back: b holds no slot
    assert r.allow("c")


def test_a_partial_refund_that_leaves_an_older_key_behind_a_live_one_is_swept_when_full():
    c = Clock()
    r = limits.RateLimiter(2, 60, c, max_keys=2)
    assert r.allow("a")
    c.t = 30
    assert r.allow("b") and r.allow("a")  # a moves to the end with an event at 30
    r.release("a")  # a's last event is 0 again, but it stays behind b
    c.t = 61  # a has expired; b (at 30) has not, and stands in front of it
    assert r.allow("c")
