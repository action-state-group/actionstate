# SPDX-License-Identifier: Apache-2.0
import asyncio
import json

import pytest

import server


def call(app, path, method="GET"):
    sent = []

    async def receive():
        return {"type": "http.request", "body": b""}

    async def send(m):
        sent.append(m)
    asyncio.run(app({"type": "http", "path": path, "method": method, "headers": [], "client": ("1.1.1.1", 1)}, receive, send))
    return sent[0]["status"], (sent[1]["body"] if len(sent) > 1 else b"")


def test_public_pages_are_unsigned_and_the_rest_goes_to_the_signed_app(tmp_path, monkeypatch):
    f = tmp_path / "build"
    f.write_text("capsulectl: v0.1.3\nevidencebook: abc\n")
    monkeypatch.setattr(server, "BUILD_FILE", f)
    reached = []

    async def mcp(scope, receive, send):
        reached.append(scope["path"])
        await send({"type": "http.response.start", "status": 401, "headers": []})
    pages = {"/.well-known/ard.json": b'{"entries": []}', "/commitments/alder.json": b"{}"}
    app = server.PublicPages(mcp, pages.get)
    assert call(app, "/health") == (200, b"ok")
    status, body = call(app, "/build.json")
    assert status == 200 and json.loads(body)["build"][0] == "capsulectl: v0.1.3"
    assert call(app, "/.well-known/ard.json") == (200, b'{"entries": []}')
    assert call(app, "/commitments/alder.json")[0] == 200
    assert call(app, "/commitments/missing.json")[0] == 401 and reached == ["/commitments/missing.json"]  # not a page: signed app
    assert call(app, "/mcp", "POST")[0] == 401 and reached[-1] == "/mcp"


def test_a_missing_build_file_reports_an_empty_build(tmp_path, monkeypatch):
    monkeypatch.setattr(server, "BUILD_FILE", tmp_path / "none")
    assert json.loads(server.build_info()) == {"build": []}


def test_the_store_is_the_bucket_unless_a_directory_stands_in(tmp_path, monkeypatch):
    import state
    monkeypatch.setenv("ARD_HOSTED_STORE_DIR", str(tmp_path / "b"))
    assert isinstance(server.store_from_env(), state.LocalStore)


def test_usage_is_refused():
    import pytest
    with pytest.raises(SystemExit):
        server.main(["server.py", "frobnicate", "alder"])


def test_a_card_read_stamps_at_most_once_in_the_interval(monkeypatch):
    """A reader polling the card must not starve the guests who are dealing: the stamp holds the seller's one lock."""
    import time
    from types import SimpleNamespace
    stamps = []
    agent = SimpleNamespace(republish=lambda now=False: stamps.append(now), failed=lambda *a: None, party=SimpleNamespace())
    for step in ("_offers", "_agreements", "_payments", "_statements", "_disputes", "_requests", "_rulings", "_named"):
        setattr(agent, step, lambda: None)
    h = object.__new__(server.HostedAgent)
    h.agent, h.seller, h.last_card, h.card_now, h.last_stamp, h.deadline = agent, "alder", time.monotonic(), True, 0.0, float("inf")
    h.round()
    assert stamps == [True]  # the first card read stamps
    h.card_now = True
    h.round()
    assert stamps == [True]  # a second one inside STAMP_EVERY_S reads the current card
    h.card_now, h.last_stamp = True, time.monotonic() - server.STAMP_EVERY_S - 1
    h.round()
    assert stamps == [True, True]


def test_an_offer_is_not_taken_past_the_guest_deal_limit_even_when_it_was_stored_earlier(tmp_path, monkeypatch):
    """The limit is enforced where a deal is accepted: offers stored while the seller could not take them must not all be taken later."""
    import endpoint as ep
    import flow
    taken = []

    class Agent:
        failed = staticmethod(lambda what, exc: None)

        def __init__(self, home, seller, start=False):
            self.party = type("P", (), {"tick": lambda s, *a, **k: {}, "stamp": lambda s, *a, **k: {}})()

        def _take_offer(self, deal_id, f, p, listed):
            taken.append(deal_id)
    monkeypatch.setattr(flow, "SellerAgent", Agent)
    monkeypatch.setattr(ep, "MAX_GUEST_DEALS", 1)
    h = server.HostedAgent(tmp_path, "alder")
    (tmp_path / "alder" / "handled").mkdir(parents=True)
    h.agent._take_offer("deal-00000001", None, None, 1)  # below the limit: taken
    (tmp_path / "alder" / "handled" / "deal-00000001.agreed").write_text("")
    with pytest.raises(ValueError):
        h.agent._take_offer("deal-00000002", None, None, 1)  # at the limit: the agent rejects it
    assert taken == ["deal-00000001"]
