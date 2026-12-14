# SPDX-License-Identifier: Apache-2.0
"""The experimental MCP Events wake (events_wake.py, #1199): off unless ARD_EVENTS_WAKE=1; when on, a client lists the one
event and polls it; the event is a pointer only (no deal or subject, ops u663); a request arrives once."""
from __future__ import annotations

import asyncio
import hashlib
import os
from pathlib import Path

import pytest

pytest.importorskip("mcp")
import mcp_types as t  # noqa: E402
from mcp.client import Client  # noqa: E402
from mcp.server.mcpserver import MCPServer  # noqa: E402
from mcp.shared.exceptions import MCPError  # noqa: E402
from pydantic import BaseModel, ConfigDict  # noqa: E402

import events_wake  # noqa: E402
import wire  # noqa: E402

DEAL = "deal-" + "ab" * 8


class _Any(BaseModel):
    model_config = ConfigDict(extra="allow")


class _P(t.RequestParams):
    name: str | None = None
    cursor: str | None = None
    maxEvents: int | None = None
    maxAgeMs: int | None = None


def _ask(server, method, **params):
    async def go():
        async with Client(server) as c:
            return await c.session.send_request(t.Request(method=method, params=_P(**params)), _Any), c.server_capabilities
    try:
        return asyncio.run(go())
    except BaseExceptionGroup as group:  # the in-memory client's task group wraps the error the server answered with
        err = group
        while isinstance(err, BaseExceptionGroup):
            err = err.exceptions[0]
        raise err from None


def _server(tmp_path, monkeypatch, on=True):
    if on:
        monkeypatch.setenv(events_wake.FLAG, "1")
    else:
        monkeypatch.delenv(events_wake.FLAG, raising=False)
    return MCPServer("t", extensions=events_wake.extensions(lambda: tmp_path, "maya"))


def test_off_by_default_advertises_nothing_and_refuses_events(tmp_path, monkeypatch):
    s = _server(tmp_path, monkeypatch, on=False)
    assert events_wake.extensions(lambda: tmp_path, "maya") == []
    with pytest.raises(Exception):  # method not found
        _ask(s, "events/list")


def test_on_it_lists_the_one_event_with_poll_delivery(tmp_path, monkeypatch):
    s = _server(tmp_path, monkeypatch)
    out, caps = _ask(s, "events/list")
    assert events_wake.IDENTIFIER in caps.extensions
    [ev] = out.model_dump()["events"]
    assert ev["name"] == events_wake.EVENT and ev["delivery"] == ["poll"]
    assert "EXPERIMENTAL" in ev["description"]


def test_a_request_arrives_once_as_a_pointer_with_no_deal_or_subject(tmp_path, monkeypatch):
    s = _server(tmp_path, monkeypatch)
    first = events_wake.poll(tmp_path, "maya", None)
    assert first["events"] == [] and first["cursor"] == "0:"
    dest = wire.send_json(tmp_path, "maya", DEAL, "adjrequest", {"subject": {"correlation": DEAL}, "nonce": "n"})
    got = events_wake.poll(tmp_path, "maya", first["cursor"])
    [ev] = got["events"]
    digest = "sha256:" + hashlib.sha256(dest.read_bytes()).hexdigest()
    assert ev["eventId"] == digest and ev["data"] == {"kind": "evidence_request", "request_digest": digest}
    assert DEAL not in repr(got)
    assert events_wake.poll(tmp_path, "maya", got["cursor"])["events"] == []  # not delivered again
    out, _ = _ask(s, "events/poll", name=events_wake.EVENT, cursor=first["cursor"])  # the same through the protocol
    assert [e["eventId"] for e in out.model_dump()["events"]] == [digest]


def _same_second(tmp_path, n):
    paths = [wire.send_json(tmp_path, "maya", f"deal-{i:016x}", "adjrequest", {"nonce": str(i)}) for i in range(n)]
    for p in paths:  # one arrival time for all of them
        os.utime(p, ns=(10**18, 10**18))
    return paths


def test_a_page_never_splits_requests_with_one_arrival_time(tmp_path):
    _same_second(tmp_path, 3)
    seen, cursor = [], "0:"
    for _ in range(5):
        got = events_wake.poll(tmp_path, "maya", cursor, max_events=1)
        seen += [e["eventId"] for e in got["events"]]
        cursor = got["cursor"]
        if not got["hasMore"]:
            break
    assert len(seen) == 3 and len(set(seen)) == 3


def test_a_file_that_goes_away_is_skipped_not_fatal(tmp_path, monkeypatch):
    a, b = _same_second(tmp_path, 2)
    real = open

    def flaky(f, *args, **kw):
        if str(f) == str(a):
            raise FileNotFoundError(f)
        return real(f, *args, **kw)
    monkeypatch.setattr("builtins.open", flaky)
    got = events_wake.poll(tmp_path, "maya", "0:")
    assert len(got["events"]) == 1


def test_max_age_leaves_out_older_requests_and_says_so(tmp_path):
    [p] = _same_second(tmp_path, 1)
    got = events_wake.poll(tmp_path, "maya", "0:", max_age_ms=1000, now_ns=10**18 + 5 * 10**9)
    assert got["events"] == [] and got["truncated"] is True
    got = events_wake.poll(tmp_path, "maya", "0:", max_age_ms=10_000, now_ns=10**18 + 5 * 10**9)
    assert len(got["events"]) == 1 and got["truncated"] is False


def test_poll_caps_the_batch_and_says_more_remain(tmp_path):
    _same_second(tmp_path, 3)
    got = events_wake.poll(tmp_path, "maya", "0:", max_events=2)
    assert len(got["events"]) == 2 and got["hasMore"] is True
    rest = events_wake.poll(tmp_path, "maya", got["cursor"], max_events=2)
    assert len(rest["events"]) == 1 and rest["hasMore"] is False


@pytest.mark.parametrize("bad", [dict(cursor="x"), dict(cursor="0:", maxEvents=0), dict(cursor="0:", maxEvents=-1),
                                 dict(cursor="0:", maxAgeMs=-5)])
def test_a_bad_argument_is_invalid_params(tmp_path, monkeypatch, bad):
    s = _server(tmp_path, monkeypatch)
    with pytest.raises(MCPError) as e:
        _ask(s, "events/poll", name=events_wake.EVENT, **bad)
    assert e.value.code == t.INVALID_PARAMS


def test_an_unknown_event_name_is_not_found(tmp_path, monkeypatch):
    s = _server(tmp_path, monkeypatch)
    with pytest.raises(MCPError) as e:
        _ask(s, "events/poll", name="no.such.event", cursor=None)
    assert e.value.code == events_wake.NOT_FOUND


def test_the_payload_schema_promises_the_two_members_only():
    schema = events_wake.DESCRIPTOR["payloadSchema"]
    assert set(schema["properties"]) == {"kind", "request_digest"} and schema["additionalProperties"] is False


def test_the_windows_recipes_carry_the_flag_only_when_set(monkeypatch):
    import importlib.util
    spec = importlib.util.spec_from_file_location("open_windows", Path(__file__).resolve().parents[1] / "goose" / "open-windows.py")
    ow = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(ow)
    env = {"CAPSULE_ENGINE": "e", "ARD_EVIDENCEBOOK": "b", "CAPSULECTL_DEAL": "d"}
    args = lambda e: ow.recipe("alder", "fake", environ=e)["extensions"][0]["args"]  # noqa: E731
    assert "ARD_EVENTS_WAKE=1" in args(env | {"ARD_EVENTS_WAKE": "1"})
    assert not any(a.startswith("ARD_EVENTS_WAKE") for a in args(env))


def test_a_late_request_with_the_same_arrival_time_is_still_delivered(tmp_path):
    _same_second(tmp_path, 2)
    first = events_wake.poll(tmp_path, "maya", "0:", max_events=1)
    [done] = first["events"]
    assert first["hasMore"] is True
    rest = events_wake.poll(tmp_path, "maya", first["cursor"])
    assert len(rest["events"]) == 1 and rest["events"][0]["eventId"] != done["eventId"]
    c = wire.send_json(tmp_path, "maya", "deal-" + "cd" * 8, "adjrequest", {"nonce": "late"})
    os.utime(c, ns=(10**18, 10**18))  # the same arrival time, after both were given
    later = events_wake.poll(tmp_path, "maya", rest["cursor"])
    assert len(later["events"]) == 1 and later["events"][0]["eventId"] not in {done["eventId"], rest["events"][0]["eventId"]}
    assert events_wake.poll(tmp_path, "maya", later["cursor"])["events"] == []


def test_a_truncated_empty_page_moves_the_cursor_past_the_gap(tmp_path):
    _same_second(tmp_path, 1)
    now = 10**18 + 5 * 10**9
    got = events_wake.poll(tmp_path, "maya", "0:", max_age_ms=1000, now_ns=now)
    assert got["truncated"] is True and got["cursor"] != "0:"
    again = events_wake.poll(tmp_path, "maya", got["cursor"], max_age_ms=1000, now_ns=now)
    assert again["truncated"] is False and again["events"] == []
    wider = events_wake.poll(tmp_path, "maya", got["cursor"], max_age_ms=60_000, now_ns=now)
    assert wider["events"] == []  # the skipped request is not replayed


@pytest.mark.parametrize("cursor", ["123:garbage", "\u00b2:", "", "1:" + "a" * 17, "-1:", "12", "1:ab,", "1:,0123456789abcdef", "1:ab,0123456789abcdef", "1:0123456789abcdef,"])
def test_a_malformed_cursor_is_invalid_params(tmp_path, monkeypatch, cursor):
    s = _server(tmp_path, monkeypatch)
    with pytest.raises(MCPError) as e:
        _ask(s, "events/poll", name=events_wake.EVENT, cursor=cursor)
    assert e.value.code == t.INVALID_PARAMS
