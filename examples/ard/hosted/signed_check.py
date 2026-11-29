#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""A signed MCP check of a hosted seller, from outside (DESIGN.md 7b; smoke.sh and the redeploy workflow run it).

A throwaway Ed25519 key signs a ``deal_list`` and an ``ard_get`` exactly as a buyer does (RFC 9421, ``httpsig``). The key binds no
deal, so the seller makes no book for it: ``deal_list`` answers ``[]`` and ``ard_get`` the seller's public entry. This is the check
the first deploy lacked: every signed request to the https endpoint was refused (the signed target was ``http://``, and the
transport's host check refused the public Host) while the unsigned checks passed.

    signed_check.py <url of the endpoint, e.g. https://alder-svc.yzhang.io>
    signed_check.py http://127.0.0.1:18080 --as-host smoke.test

``--as-host H`` connects to the URL but sends ``Host: H`` and signs ``https://H/mcp``: what a TLS-terminating front end hands the
container, for a container started with ``ARD_HOSTED_ORIGIN=https://H``. Needs ``mcp``, ``cryptography`` (no demo checkout)."""
from __future__ import annotations

import argparse
import asyncio
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import httpsig  # noqa: E402  (the buyer's own signing module: one profile, not a copy)


async def call(url: str, tool: str, args: dict, key, sign_target: str | None, host: str | None) -> str:
    import httpx2
    from mcp.client import Client
    from mcp.client.streamable_http import streamable_http_client

    class SigAuth(httpx2.Auth):
        requires_request_body = True

        def auth_flow(self, request):
            request.headers.update(httpsig.sign(key, request.method, sign_target or str(request.url), request.content))
            yield request

    client = httpx2.AsyncClient(auth=SigAuth(), timeout=httpx2.Timeout(30), headers={"Host": host} if host else {})
    async with Client(streamable_http_client(url, http_client=client)) as c:
        r = await c.call_tool(tool, args)
    text = "".join(getattr(b, "text", "") for b in r.content)
    if getattr(r, "is_error", False) or getattr(r, "isError", False):
        raise RuntimeError(text or f"{tool} failed")
    return text


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("url")
    ap.add_argument("--as-host")
    a = ap.parse_args()
    base = a.url.rstrip("/")
    mcp = base + "/mcp"
    sign = f"https://{a.as_host}/mcp" if a.as_host else None
    from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

    key = Ed25519PrivateKey.generate()
    try:
        listed = asyncio.run(call(mcp, "deal_list", {"buyer": "outside-check"}, key, sign, a.as_host))
        entry = asyncio.run(call(mcp, "ard_get", {"path": "/.well-known/ard.json"}, key, sign, a.as_host))
    except Exception as exc:  # noqa: BLE001
        print(f"SIGNED CHECK FAILED at {base}: {type(exc).__name__}: {str(exc)[:300]}", file=sys.stderr)
        return 1
    if json.loads(listed) != [] or '"entries"' not in entry:
        print(f"SIGNED CHECK FAILED at {base}: deal_list {listed[:80]!r}, ard_get {entry[:80]!r}", file=sys.stderr)
        return 1
    print(f"SIGNED CHECK OK at {base}: a signed deal_list answered [] and a signed ard_get the seller's entry")
    return 0


if __name__ == "__main__":
    sys.exit(main())
