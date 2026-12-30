# SPDX-License-Identifier: Apache-2.0
"""The buyer's agent's HTTP signatures, kept with an order and checked again later without the network (actionstate#4313).

One file per order in the seller's home: the last ``create_checkout`` or ``update_checkout`` request of its checkout and the
``complete_checkout`` request that placed it, each as what :mod:`httpsig` signed (method, target, content digest, the two
signature headers) with the key the request named. No other header is kept. ``complete_checkout``'s body is never kept (it
holds the payment credential). Another body is kept only when every member is one a checkout request is known to have and no
string holds "bearer" or a "?", "#" or "@" (a URL, of any form, with a query, fragment or user). A request to a URL with a query is not kept at all
(the signature covers the URL, and a query may hold a token).

A good signature shows that the holder of the named key sent that request. It does not show that a person approved the order.
With no body kept, nothing here ties the content digest to the order: the seller's own record does.

``python -m ucp.signed FILE`` checks a file.
"""
from __future__ import annotations

import json
import re
import sys
from pathlib import Path

import httpsig

#: The request's headers that are kept, by their lower-case names.
HEADERS = ("content-digest", "signature-input", "signature")
NONE = "none"
KEY_SOURCE = "the keyid of the request's own Signature-Input header; not looked up anywhere"
NOT_KEPT = "not kept"
#: The member names of a ``create_checkout`` or ``update_checkout`` request as MCP sends it: a body with any other is left out.
_MEMBERS = frozenset((
    "jsonrpc", "id", "method", "params", "_meta", "progressToken", "name", "arguments",
    "version", "io.modelcontextprotocol/protocolVersion", "io.modelcontextprotocol/clientInfo",
    "io.modelcontextprotocol/clientCapabilities",
    "meta", "ucp-agent", "profile", "capabilities", "keys", "kty", "crv", "x", "y", "kid", "alg", "use", "idempotency-key",
    "checkout", "currency", "line_items", "item", "quantity", "discounts", "codes",
    "org.agentactioncapsule.shopping.evidence_link", "buyer_card", "form", "digest_alg", "digest", "expected_pin", "uri"))
_SECRET_LOOKING = re.compile(r"bearer\s|[?#@]", re.IGNORECASE)  # "?", "#", "@": a URL of any form that carries more than a path


def _may_hold_a_secret(body: bytes) -> bool:
    """Whether ``body``, repeated members included, has a member or a string that is not known to be safe to keep; raises
    ValueError for no JSON."""
    found = []

    def strings(value):
        if isinstance(value, str) and _SECRET_LOOKING.search(value):
            found.append(value)
        elif isinstance(value, list):
            for v in value:
                strings(v)

    def members(pairs):
        for k, v in pairs:
            if k not in _MEMBERS:
                found.append(k)
            strings(v)
        return dict(pairs)

    strings(json.loads(body.decode("utf-8"), object_pairs_hook=members))
    return bool(found)


def kept(tool: str, request: dict | None) -> dict:
    """What is kept of one request: ``request`` is ``{method, target, headers, body}`` as verified, or None for an unsigned one."""
    if request is None:
        return {"tool": tool, "signature": NONE}
    if "?" in request["target"]:
        return {"tool": tool, "signature": NOT_KEPT, "reason": "the request's URL has a query, which may hold a token"}
    headers = {h: request["headers"][h] for h in HEADERS}
    out = {"tool": tool, "method": request["method"], "target": request["target"], "headers": headers,
           "key": {"ed25519_public_key": httpsig.verify_digest(request["method"], request["target"], headers),
                   "source": KEY_SOURCE}}
    if tool == "complete_checkout":
        out["body_left_out"] = "it holds the payment credential"
        return out
    try:
        if _may_hold_a_secret(request["body"]):
            out["body_left_out"] = "it has a member or a string that may be a payment credential or a token"
        else:
            out["body"] = request["body"].decode("utf-8")
    except (ValueError, RecursionError):
        out["body_left_out"] = "it could not be read as JSON"
    return out


def check(entry: dict) -> str:
    """``good``, ``none`` (the request was not signed), ``not kept`` or ``bad: <why>`` for one kept request. No time window: it is
    kept evidence."""
    if "signature" in entry:  # no signature kept: an entry that says so and also carries one contradicts itself
        said = {NONE: {"tool", "signature"}, NOT_KEPT: {"tool", "signature", "reason"}}
        value = entry["signature"]
        if isinstance(value, str) and set(entry) == said.get(value):
            return value
        return "bad: the entry is not readable"
    try:
        body = entry["body"].encode("utf-8") if "body" in entry else None
        key = httpsig.verify_digest(entry["method"], entry["target"], entry["headers"], body)
        if key != entry["key"]["ed25519_public_key"]:
            return "bad: the key kept is not the one the signature names"
    except httpsig.BadSignature as exc:
        return f"bad: {exc}"
    except (KeyError, TypeError, AttributeError, UnicodeError):
        return "bad: the entry is not readable"
    return "good"


def main(argv: list[str]) -> int:
    if len(argv) != 1:
        print("usage: python -m ucp.signed FILE", file=sys.stderr)
        return 2
    try:
        doc = json.loads(Path(argv[0]).read_text())
        results = [(e["tool"], check(e)) for e in doc["requests"]]
        order = doc["order_id"]
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        print("not a kept-signature file", file=sys.stderr)
        return 2
    for tool, result in results:
        print(f"{order} {tool}: {result}")
    print("A signature is the buyer's agent's. It does not show that a person approved the order.")
    return 1 if not results or any(r.startswith("bad") for _, r in results) else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
