# SPDX-License-Identifier: Apache-2.0
"""EXPERIMENTAL wake spike (#1199): the window's MCP server offers the MCP Events extension
(``io.modelcontextprotocol/events``, SEP-3415) with one event, ``evidence_request.arrived``, so a client that
supports Events can learn that a request is waiting without polling a tool. Off by default: ``ARD_EVENTS_WAKE=1``
turns it on.

Only poll delivery is served (``events/list``, ``events/poll``); no Goose build subscribes to it yet (goose#13930
waits on rust-sdk#1489), so today the party's own background loop (``desktop_server.Session._rulings``) is what
answers, and this only shows what a wake would carry. The event is a pointer and nothing else: ``kind`` and
``request_digest`` (Steven, 2026-12-01: no subject or deal reference in the wake payload, ops u663). A request is
"arrived" while its file sits in the party's wire folder, so the event is stable across polls and restarts."""
from __future__ import annotations

import hashlib
import os
import re
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from mcp.server.extension import Extension, MethodBinding
from mcp.shared.exceptions import MCPError
from mcp_types import INVALID_PARAMS, RequestParams


FLAG = "ARD_EVENTS_WAKE"
IDENTIFIER = "io.modelcontextprotocol/events"
EVENT = "evidence_request.arrived"
#: The request kinds a party's folder holds for it (wire.py): today only the adjudicator's.
KINDS = ("adjrequest",)

DESCRIPTOR = {
    "name": EVENT,
    "description": "EXPERIMENTAL. An evidence request is waiting for this party. Carries a pointer only.",
    "delivery": ["poll"],
    "inputSchema": {"type": "object", "properties": {}},
    "payloadSchema": {"type": "object", "required": ["kind", "request_digest"], "additionalProperties": False,
                      "properties": {"kind": {"type": "string"}, "request_digest": {"type": "string"}}},
}
#: SEP-3415's provisional NotFound code (unknown event name); a bad argument is the standard Invalid params.
NOT_FOUND = -32023
MAX_EVENTS = 50


def enabled() -> bool:
    return os.environ.get(FLAG) == "1"


def arrived(home: Path, me: str) -> list[tuple[int, str, dict]]:
    """Each request waiting in ``me``'s folder as (arrival ns, digest, EventOccurrence), in that order. A file that goes
    away or is replaced while listed is skipped or read whole: its bytes and time come from one open file."""
    import wire  # the demo's own folders; imported here so this module loads with the MCP SDK alone
    out = []
    for kind in KINDS:
        for f in wire._dir(home, me).glob(f"*.{kind}.json"):
            try:
                with open(f, "rb") as fh:
                    data, ns = fh.read(), os.fstat(fh.fileno()).st_mtime_ns
            except FileNotFoundError:
                continue
            digest = "sha256:" + hashlib.sha256(data).hexdigest()
            when = datetime.fromtimestamp(ns / 1e9, timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
            out.append((ns, digest, {"eventId": digest, "name": EVENT, "timestamp": when,
                                     "data": {"kind": "evidence_request", "request_digest": digest}}))
    return sorted(out, key=lambda e: e[:2])


def _bad(what: str) -> MCPError:
    return MCPError(INVALID_PARAMS, f"Invalid params: {what}")


_CURSOR = re.compile(r"([0-9]{1,19}):((?:[0-9a-f]{16}(?:,[0-9a-f]{16})*)?)")


def _short(digest: str) -> str:
    return digest[len("sha256:"):][:16]


def _position(cursor: str) -> tuple[int, set[str]]:
    """The opaque cursor this server issues: the arrival time of the last event given and the (shortened) digests already
    given at exactly that time, so requests that share a timestamp never straddle a page and a late one with the same
    timestamp is still delivered."""
    m = _CURSOR.fullmatch(cursor)
    if not m:
        raise _bad("cursor")
    return int(m[1]), {d for d in m[2].split(",") if d}


def _cursor(ns: int, seen: set[str]) -> str:
    return f"{ns}:" + ",".join(sorted(seen))


def poll(home: Path, me: str, cursor: str | None, max_events: int | None = None,
         max_age_ms: int | None = None, now_ns: int | None = None) -> dict[str, Any]:
    """``events/poll``: a ``null`` cursor starts from now (no events, a fresh cursor); otherwise the events that arrived
    after the cursor, at most ``max_events``, none older than ``max_age_ms`` (``truncated`` says some were left out)."""
    if max_events is not None and max_events < 1:
        raise _bad("maxEvents")
    if max_age_ms is not None and max_age_ms < 0:
        raise _bad("maxAgeMs")
    after = _position(cursor) if cursor is not None else None
    found = arrived(home, me)
    base = {"resultType": "complete", "nextPollMs": 5000}
    if after is None:
        if not found:
            return {**base, "events": [], "cursor": "0:", "truncated": False, "hasMore": False}
        ns = found[-1][0]
        return {**base, "events": [], "cursor": _cursor(ns, {_short(e[1]) for e in found if e[0] == ns}),
                "truncated": False, "hasMore": False}
    cur_ns, seen = after
    new = [e for e in found if e[0] > cur_ns or (e[0] == cur_ns and _short(e[1]) not in seen)]
    truncated, floor = False, None
    if max_age_ms is not None:
        floor = (time.time_ns() if now_ns is None else now_ns) - max_age_ms * 1_000_000
        fresh = [e for e in new if e[0] >= floor]
        truncated, new = len(fresh) < len(new), fresh
    batch = new[:max_events or MAX_EVENTS]
    if batch:
        ns = batch[-1][0]
        out = _cursor(ns, {_short(e[1]) for e in batch if e[0] == ns} | (seen if ns == cur_ns else set()))
    else:  # nothing to give: after a truncation the cursor moves past the gap, so it is not reported again
        out = _cursor(max(cur_ns, floor), set()) if truncated else cursor
    return {**base, "events": [e[2] for e in batch], "cursor": out, "truncated": truncated,
            "hasMore": len(new) > len(batch)}


class _ListParams(RequestParams):
    cursor: str | None = None


class _PollParams(RequestParams):
    name: str
    arguments: dict[str, Any] | None = None
    cursor: str | None = None
    maxEvents: int | None = None
    maxAgeMs: int | None = None


class EventsWake(Extension):
    identifier = IDENTIFIER

    def __init__(self, home_of: Any, me: str) -> None:
        self._home_of, self._me = home_of, me

    def methods(self):
        async def list_(_ctx, _params):
            return {"resultType": "complete", "events": [DESCRIPTOR]}

        async def poll_(_ctx, params):
            if params.name != EVENT:
                raise MCPError(NOT_FOUND, f"no event named {params.name!r}")
            return poll(self._home_of(), self._me, params.cursor, params.maxEvents, params.maxAgeMs)

        return (MethodBinding("events/list", _ListParams, list_), MethodBinding("events/poll", _PollParams, poll_))


def extensions(home_of: Any, me: str) -> list[Extension]:
    """The extensions a window's server is built with: none unless the flag is set."""
    return [EventsWake(home_of, me)] if enabled() else []
