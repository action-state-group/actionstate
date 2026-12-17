# SPDX-License-Identifier: Apache-2.0
"""The buyer's transport to a seller's UCP MCP endpoint: :data:`shopper.Call` over MCP streamable HTTP."""
from __future__ import annotations

import asyncio
import json
import urllib.request

CALL_S = 20.0


def read_profile(origin: str) -> dict:
    """``/.well-known/ucp`` of ``origin`` (``http://host:port``), read as JSON."""
    with urllib.request.urlopen(origin.rstrip("/") + "/.well-known/ucp", timeout=CALL_S) as r:
        return json.loads(r.read())


def _first(e: BaseException, kind: type) -> BaseException | None:
    """The first ``kind`` among ``e`` and, recursively, the members of an exception group."""
    if isinstance(e, kind):
        return e
    for sub in getattr(e, "exceptions", ()):
        got = _first(sub, kind)
        if got is not None:
            return got
    return None


async def _call(url: str, tool: str, args: dict) -> dict:
    from mcp.client import Client

    try:
        async with Client(url) as c:
            r = await c.call_tool(tool, args)
    except BaseExceptionGroup as group:  # the client's task groups wrap an error answer: hand the caller the error itself
        from mcp.shared.exceptions import MCPError

        found = _first(group, MCPError)
        if found is not None:
            raise found from None
        raise
    if getattr(r, "is_error", False) or getattr(r, "isError", False):
        raise RuntimeError("".join(getattr(b, "text", "") for b in r.content) or f"{tool} failed")
    got = getattr(r, "structured_content", None)
    if not isinstance(got, dict):  # an endpoint that answers the JSON as text only
        try:
            got = json.loads("".join(getattr(b, "text", "") for b in r.content))
        except ValueError:
            got = None
    if not isinstance(got, dict):
        raise RuntimeError(f"{tool} answered no JSON object")
    return got


def caller(url: str):
    """``call(tool, arguments)`` against the MCP endpoint ``url``."""
    return lambda tool, args: asyncio.run(asyncio.wait_for(_call(url, tool, args), CALL_S))


def signed_caller(url: str, private):
    """``call(tool, arguments)`` against a seller's deal endpoint, which also serves the UCP tools: signed under the buyer's
    deal key (:mod:`link`), and its answer read as the JSON the tool returned."""
    import link

    def call(tool: str, args: dict) -> dict:
        try:
            got = json.loads(link._run(link._call, url, tool, args, private))
        except BaseException as exc:  # noqa: BLE001 - the transport nests an MCP error in exception groups
            from mcp.shared.exceptions import MCPError

            found = _first(exc, MCPError)
            if found is not None:
                raise found from None
            raise
        if not isinstance(got, dict):
            raise RuntimeError(f"{tool} answered no JSON object")
        return got
    return call


def signed_ard(url: str, private):
    """``ard_get(path)`` against a seller's deal endpoint, signed under the buyer's deal key: the page as text."""
    import link

    def get(path: str) -> str:
        got = link._run(link._call, url, "ard_get", {"path": path}, private)
        if not isinstance(got, str):
            raise RuntimeError("ard_get answered no text")
        return got
    return get
