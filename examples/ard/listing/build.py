#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Writes a static, read-only ARD listing of the hosted demo sellers (evidencebook#1737).

It reads each seller's own entry, signed commitment and signed disclosure policy from its public host, checks the entry's
digest and the commitment's signature, and writes a tree a static host can serve: ``.well-known/ai-catalog.json`` (and the
same bytes as ``.well-known/ard.json``), ``robots.txt``, ``commitments/<public name>.json`` and the policy files. The
commitments and policies are the sellers' own bytes; only the entry is written here, with the public names. It publishes
nothing::

    python3 build.py --origin https://demo.example.ai --publisher demo.example.ai --out tree
    python3 build.py --check tree     # does the tree still match what the sellers serve?
"""
from __future__ import annotations

import argparse
import hashlib
import json
import re
import sys
import urllib.parse
from pathlib import Path
from typing import Callable

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))

import _paths  # noqa: E402

_paths.setup()

import ard  # noqa: E402
import commitment as cm  # noqa: E402

SOURCES = {"alder": "https://alder-svc.yzhang.io", "kestrel": "https://kestrel-svc.yzhang.io"}
#: Seller -> (public name, public label). The hosted keys and host names keep the seller's own name; the public names are
#: made up, because companies of the demo's own names exist or existed (evidencebook#1737).
PUBLIC = {"alder": ("aldermoss", "Aldermoss Badge Works (fictional ARD demo seller)"),
          "kestrel": ("kestrelwick", "Kestrelwick Badge Works (fictional ARD demo seller)"),
          "tallbrook": ("brackwillow", "Brackwillow Desk Supply (fictional ARD demo seller)"),
          "sparrow": ("marlowick", "Marlowick Refurb (fictional ARD demo seller)")}
DESCRIPTION = "Fictional demo seller of conference badges; nothing is for sale. Sample history, simulated payment"
TAGS = ["evidence-request", "print", "badges"]
QUERIES = ["conference badges print", "200 conference badges delivered by Friday", "badge printing evidence request"]
#: What a seller that is not a badge seller is listed as: scenario B's two (evidencebook#1820). Added with ``--source``.
ABOUT = {
    "tallbrook": ("Fictional demo seller of laptop docks; nothing is for sale. Sample history, simulated payment",
                  ["evidence-request", "dock", "negotiation"], ["usb4 laptop dock", "laptop dock evidence request"]),
    "sparrow": ("Fictional demo seller of refurbished USB4 docks and used laptops; nothing is for sale. Sample history, "
                "simulated payment", ["evidence-request", "dock", "used-laptop", "negotiation"],
                ["refurbished usb4 dock", "used business laptop", "refurbished laptop evidence request"]),
}
#: The identifier's middle segment, which stays for good: the two badge sellers keep the one already published.
SEGMENT = {"tallbrook": "docks", "sparrow": "refurb"}
CATALOG_FILES = (".well-known/ai-catalog.json", ".well-known/ard.json")
POLICY_URI = re.compile(r"policies/[0-9a-f]{64}\.json")  # stage.POLICY_URI; importing stage starts half the demo
_DOMAIN = re.compile(r"[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z][a-z0-9-]{0,61}[a-z0-9])+")


class ListingError(RuntimeError):
    pass


#: Who the static listing says serves it.
HOST = "Action State demo sellers (fictional)"


def check_publisher(origin: str, publisher: str) -> str:
    """The origin, without a trailing slash, once it is an https host and ``publisher`` is that host or its parent domain."""
    u = urllib.parse.urlsplit(origin)
    host = u.hostname or ""
    if u.scheme != "https" or not _DOMAIN.fullmatch(host) or u.path not in ("", "/") or u.query or u.fragment or u.username or u.port:
        raise ListingError(f"--origin must be https://<host name>, not {origin!r}")
    if not _DOMAIN.fullmatch(publisher) or publisher.endswith(".test"):
        raise ListingError(f"--publisher must be a public domain name, not {publisher!r}")
    if host != publisher and not host.endswith("." + publisher):
        raise ListingError(f"the publisher {publisher} is not the domain of the origin {host}")
    return f"https://{host}"


def read_seller(name: str, source: str, fetch: Callable[[str], bytes]) -> tuple[dict, bytes, str, bytes]:
    """The seller's own entry, commitment bytes, policy uri and policy bytes, checked."""
    listed = json.loads(fetch(source + ard.WELL_KNOWN))
    try:
        own = next(e for e in listed["entries"] if e["identifier"] == ard.identifier(name))
        att = next(a for a in own["trustManifest"]["attestations"] if a["type"] == ard.PROFILE)
    except (StopIteration, KeyError, TypeError):
        raise ListingError(f"{source} does not list {name} with a signed commitment") from None
    octets = fetch(f"{source}/commitments/{name}.json")
    if att.get("digest") != "sha256:" + hashlib.sha256(octets).hexdigest():
        raise ListingError(f"{name}: the commitment served is not the one the entry's digest names")
    doc = json.loads(octets)
    try:
        cm.verify(doc)
        uri, digest = doc["lcap"]["policy_uri"], doc["lcap"]["policy_digest"]
    except Exception as exc:  # noqa: BLE001
        raise ListingError(f"{name}: the commitment does not verify ({exc})") from None
    if not POLICY_URI.fullmatch(uri):
        raise ListingError(f"{name}: unexpected policy address {uri!r}")
    policy = fetch(f"{source}/commitments/{uri}")
    if hashlib.sha256(policy).hexdigest() != digest:
        raise ListingError(f"{name}: the policy served is not the one the commitment names")
    return own, octets, uri, policy


def public_entry(name: str, own: dict, octets: bytes, origin: str, publisher: str) -> dict:
    public, label = PUBLIC[name]
    uri = f"{origin}/commitments/{public}.json"
    offer = own.get("x-demo-offer") or {}
    description, tags, queries = ABOUT.get(name, (DESCRIPTION, TAGS, QUERIES))
    return {"identifier": f"urn:air:{publisher}:{SEGMENT.get(name, 'print')}:{public}",
            "displayName": label, "type": ard.MEDIA, "url": uri,
            "description": description, "tags": tags, "representativeQueries": queries,
            "trustManifest": {"identity": publisher, "attestations": [{
                "type": ard.PROFILE, "uri": uri, "mediaType": ard.MEDIA,
                "digest": "sha256:" + hashlib.sha256(octets).hexdigest(), "description": ard.DESCRIPTION}]},
            # the seller's own offer without its catalog link: that names the demo stage on the buyer's own computer
            "x-demo-offer": {k: offer[k] for k in ("item", "price_msat", "currency", "payment") if k in offer}}


def build(origin: str, publisher: str, sources: dict[str, str] = SOURCES,
          fetch: Callable[[str], bytes] = ard._fetch) -> dict[str, bytes]:
    """The tree as ``{path: bytes}``. Raises before returning anything when one seller fails a check."""
    origin = check_publisher(origin, publisher)
    files: dict[str, bytes] = {}
    entries = []
    for name, source in sources.items():
        own, octets, uri, policy = read_seller(name, source.rstrip("/"), fetch)
        public = PUBLIC[name][0]
        files[f"commitments/{public}.json"] = octets
        if files.setdefault(f"commitments/{uri}", policy) != policy:
            raise ListingError(f"{name}: another seller names a different policy at {uri}, so one commitment's would not check")
        entries.append(public_entry(name, own, octets, origin, publisher))
    host = ard.host(HOST)
    catalog = json.dumps({"specVersion": "1.0", "host": host, "entries": entries}, sort_keys=True, indent=2).encode() + b"\n"
    for path in CATALOG_FILES:
        files[path] = catalog
    files["robots.txt"] = f"User-agent: *\nAllow: /\nAgentmap: {origin}/{CATALOG_FILES[0]}\n".encode()
    return files


def write(files: dict[str, bytes], out: Path) -> None:
    if out.exists() and any(out.iterdir()):
        raise ListingError(f"{out} is not empty: name a new directory")
    for path, data in files.items():
        f = out / path
        f.parent.mkdir(parents=True, exist_ok=True)
        f.write_bytes(data)


def stale(tree: Path, sources: dict[str, str] = SOURCES, fetch: Callable[[str], bytes] = ard._fetch) -> list[str]:
    """The files of ``tree`` that differ from what the sellers serve now (a seller republished since the tree was built)."""
    out = []
    for name, source in sources.items():
        _, octets, uri, policy = read_seller(name, source.rstrip("/"), fetch)
        for path, data in ((f"commitments/{PUBLIC[name][0]}.json", octets), (f"commitments/{uri}", policy)):
            f = tree / path
            if not f.is_file() or f.read_bytes() != data:
                out.append(path)
    return out


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(description="Write a static ARD listing of the hosted demo sellers; publishes nothing.")
    p.add_argument("--origin", help="the public https:// address the tree will be served at")
    p.add_argument("--publisher", help="the domain in each identifier: the origin's host or its parent")
    p.add_argument("--out", type=Path, help="a new or empty directory to write the tree in")
    p.add_argument("--source", action="append", default=[], metavar="SELLER=URL",
                   help="list another seller too, read at URL (tallbrook or sparrow)")
    p.add_argument("--check", type=Path, metavar="TREE", help="compare a built tree with what the sellers serve")
    a = p.parse_args(argv)
    try:
        sources = dict(SOURCES)
        for s in a.source:
            name, _, url = s.partition("=")
            if name not in PUBLIC or not url:
                p.error(f"--source takes SELLER=URL with a seller of {', '.join(PUBLIC)}, not {s!r}")
            sources[name] = url
        if a.check:
            differ = stale(a.check, sources)
            for path in differ:
                print(f"stale: {path}")
            print("rebuild the listing" if differ else "the listing matches the sellers")
            return 1 if differ else 0
        if not (a.origin and a.publisher and a.out):
            p.error("give --origin, --publisher and --out, or --check TREE")
        write(build(a.origin, a.publisher, sources), a.out)
    except (ListingError, OSError, ValueError) as exc:
        print(f"listing: {exc}", file=sys.stderr)
        return 1
    print(f"wrote {a.out}: nothing is published")
    return 0


if __name__ == "__main__":
    sys.exit(main())
