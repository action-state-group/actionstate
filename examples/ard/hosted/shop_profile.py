#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""The file ``https://yzhang.io/.well-known/ucp`` serves, so that a buyer's retail rules can tie a hosted seller's History card to
its shop (#4161). ``deal admit --card`` reduces the shop's name to its registrable domain and reads the record keys there, so a file on
``SELLER-svc.yzhang.io`` is never read, and one file names every seller under the domain.

It is written from the sellers' live signed commitments, each checked first: public keys only, none typed. A reseed that makes new
keys needs a new file (DEPLOY.md section 12). ``--check`` says whether the published file still names each seller's live key: 0 yes,
1 no, 2 could not be read.

    shop_profile.py https://alder-svc.yzhang.io https://kestrel-svc.yzhang.io > ucp
    shop_profile.py --check https://yzhang.io https://alder-svc.yzhang.io https://kestrel-svc.yzhang.io"""
from __future__ import annotations

import base64
import json
import re
import sys
import urllib.error
import urllib.request
from pathlib import Path
from urllib.parse import urlparse

HERE = Path(__file__).resolve().parent
sys.path[:0] = [str(HERE.parent)]

import party  # noqa: E402,F401 -- puts the commitment module on the path
import commitment as cm  # noqa: E402
from ucp.checkout import CAP_EVIDENCE, EVIDENCE_VERSION  # noqa: E402
from ucp.catalog import VERSION  # noqa: E402

SPEC = "https://github.com/action-state-group/agent-action-capsule/blob/main/docs/interop/ucp-extension.md"
WELL_KNOWN = "/.well-known/ucp"
MAX = 1 << 20


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    """The buyer's check follows none, so neither does this one."""

    def redirect_request(self, *a, **k):
        return None


def fetch(url: str) -> bytes:
    with urllib.request.build_opener(_NoRedirect).open(url, timeout=15) as r:
        body = r.read(MAX + 1)
    if len(body) > MAX:  # the buyer's check reads no larger file either
        raise ValueError(f"{url} serves more than {MAX} bytes")
    return body


def seller_key(origin: str, fetch=fetch) -> tuple[str, str]:
    """The seller's name (its host's first label, less ``-svc``) and record key (hex), from the commitment it serves, once that
    verifies."""
    name = (urlparse(origin).hostname or "").split(".")[0].removesuffix("-svc")
    doc = json.loads(fetch(f"{origin.rstrip('/')}/commitments/{name}.json"))
    cm.verify(doc)
    if not re.fullmatch(r"[0-9a-f]{64}", doc["key_id"]):
        raise ValueError(f"{name}'s commitment names no Ed25519 key")
    return name, doc["key_id"]


def profile(sellers: dict[str, str]) -> dict:
    """The profile that names each seller's record key (name to hex). A key's ``kid`` is the seller and the key's first
    16 digits, so a new key never takes an old one's name."""
    keys = [{"kid": f"{name}-{key[:16]}", "kty": "OKP", "crv": "Ed25519", "use": "sig", "alg": "EdDSA",
             "x": base64.urlsafe_b64encode(bytes.fromhex(key)).rstrip(b"=").decode()} for name, key in sorted(sellers.items())]
    return {"ucp": {"version": VERSION, "services": {}, "payment_handlers": {}, "capabilities": {CAP_EVIDENCE: [
        {"version": EVIDENCE_VERSION, "spec": SPEC, "config": {"record_kids": [k["kid"] for k in keys]}}]}}, "keys": keys}


def named_keys(doc: dict) -> set[str]:
    """The record keys (hex) a published profile names, selected as the buyer's check does (``shopRecordKeys``,
    deal/go/internal/deal/deal_verify_card_witness.go)."""
    kids = {k for e in doc["ucp"]["capabilities"].get(CAP_EVIDENCE, []) for k in e["config"]["record_kids"]}
    keys = set()
    for k in doc["keys"]:
        if (k.get("kid") in kids and k.get("kty") == "OKP" and k.get("crv") == "Ed25519" and k.get("use") in (None, "", "sig")
                and (k.get("key_ops") is None or isinstance(k["key_ops"], list) and "verify" in k["key_ops"]
                                                    and all(isinstance(o, str) for o in k["key_ops"])) and re.fullmatch(r"[A-Za-z0-9_-]{43}", k.get("x", ""))):
            keys.add(base64.urlsafe_b64decode(k["x"] + "=").hex())
    return keys


def published_keys(site: str, fetch=fetch) -> set[str]:
    try:
        return named_keys(json.loads(fetch(site.rstrip("/") + WELL_KNOWN)))
    except urllib.error.HTTPError as exc:
        if exc.code == 404:  # no file there: no key is published
            return set()
        raise


def main(argv: list[str], fetch=fetch) -> int:
    check = argv[0] if argv[:1] == ["--check"] else ""
    site, origins = (argv[1], argv[2:]) if check and len(argv) > 1 else ("", argv)
    if not origins:
        print(__doc__, file=sys.stderr)
        return 2
    try:
        sellers = dict(seller_key(o, fetch) for o in origins)
        if not check:
            print(json.dumps(profile(sellers), indent=2))
            return 0
        published = published_keys(site, fetch)
    except Exception as exc:  # noqa: BLE001
        print(f"could not read a seller or the file: {type(exc).__name__}: {exc}", file=sys.stderr)
        return 2
    missing = [n for n, k in sellers.items() if k not in published]
    print("\n".join(f"{n}: {'MISSING: publish the file again' if n in missing else 'its live key is published'}" for n in sellers))
    return 1 if missing else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
