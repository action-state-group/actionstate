# SPDX-License-Identifier: Apache-2.0
"""The buyer's agent's HTTP signatures, kept with an order and checked again later without the network (actionstate#4313).

One file per order in the seller's home: the last ``create_checkout`` or ``update_checkout`` request of its checkout and the
``complete_checkout`` request that placed it, each as what :mod:`httpsig` signed (method, target, content digest, the two
signature headers) with the key the request named. No other header is kept. ``complete_checkout``'s body is never kept (it
holds the payment credential), nor is any body with a payment, credential, token, secret or password member.

A good signature shows that the holder of the named key sent that request. It does not show that a person approved the order.
With no body kept, nothing here ties the content digest to the order: the seller's own record does.

``python -m ucp.signed FILE`` checks a file.
"""
from __future__ import annotations

import json
import sys
from pathlib import Path

import httpsig

#: The request's headers that are kept, by their lower-case names.
HEADERS = ("content-digest", "signature-input", "signature")
NONE = "none"
KEY_SOURCE = "the keyid of the request's own Signature-Input header; not looked up anywhere"
_SECRET = ("payment", "credential", "token", "secret", "password")


def _holds_a_secret(body: bytes) -> bool:
    """Whether any member of ``body``, a repeated one included, is named like a payment or a secret; raises ValueError for no JSON."""
    found = []

    def members(pairs):
        found.extend(k for k, _ in pairs if any(w in k.lower() for w in _SECRET))
        return dict(pairs)

    json.loads(body.decode("utf-8"), object_pairs_hook=members)
    return bool(found)


def kept(tool: str, request: dict | None) -> dict:
    """What is kept of one request: ``request`` is ``{method, target, headers, body}`` as verified, or None for an unsigned one."""
    if request is None:
        return {"tool": tool, "signature": NONE}
    headers = {h: request["headers"][h] for h in HEADERS}
    out = {"tool": tool, "method": request["method"], "target": request["target"], "headers": headers,
           "key": {"ed25519_public_key": httpsig.verify_digest(request["method"], request["target"], headers),
                   "source": KEY_SOURCE}}
    if tool == "complete_checkout":
        out["body_left_out"] = "it holds the payment credential"
        return out
    try:
        if _holds_a_secret(request["body"]):
            out["body_left_out"] = "it holds a payment, credential, token, secret or password member"
        else:
            out["body"] = request["body"].decode("utf-8")
    except (ValueError, RecursionError):
        out["body_left_out"] = "it could not be read as JSON"
    return out


def check(entry: dict) -> str:
    """``good``, ``none`` (the request was not signed) or ``bad: <why>`` for one kept request. No time window: it is kept evidence."""
    if entry.get("signature") == NONE:
        return NONE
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
