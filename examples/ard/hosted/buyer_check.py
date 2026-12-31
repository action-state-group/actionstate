#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Whether a new buyer's retail rules admit a hosted seller, from outside (actionstate#4161; the redeploy workflow runs it).

For each seller it does what the deal skill has a buyer's agent do, in a new throwaway profile: it asks the seller for its History card,
fetches the witness receipt beside it, writes an offer to the seller's key (never sent) and has the released ``deal admit`` decide it
under the retail pack, at $9.99 and at $200.00, paid the way the seller's own listing says. The rules read the shop's key file on its own website and the
card's age themselves. No deal is made with the seller, and nothing is paid.

    buyer_check.py https://alder-svc.yzhang.io https://kestrel-svc.yzhang.io

It needs ``capsulectl`` with the deal plugin, as the seller image has them; ``--pack`` is the release's retail pack. Exit 0: every order was
admitted; 1: one was not, and its line says why; 2: a seller or a tool could not be asked."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import secrets
import subprocess
import sys
import tempfile
import urllib.request
from datetime import datetime, timedelta, timezone
from pathlib import Path
from urllib.parse import urlsplit

AMOUNTS = (999, 20000)
UNLISTED = {"rail": "simulated", "refundable": False}  # how a demo seller is paid when its listing says nothing
PACK = Path(os.environ.get("ARD_EVIDENCEBOOK", Path(__file__).resolve().parents[3])) / "packs/admission-retail/compiled/pack-definition.json"


class Broken(Exception):
    """A seller or a tool could not be asked: no answer about the rules."""


def get(url: str) -> bytes:
    try:
        with urllib.request.urlopen(url, timeout=30) as r:
            return r.read(1 << 20)
    except OSError as exc:
        raise Broken(f"{url}: {exc}") from None


class Buyer:
    def __init__(self, home: Path, pack: Path):
        self.home, self.pack, self.work = home, pack, home / "work"
        self.work.mkdir()
        self.env = {**{k: v for k, v in os.environ.items() if k in ("PATH", "LANG", "TMPDIR", "CAPSULECTL_PLUGIN_ROOTS")}, "HOME": str(home)}
        if "CAPSULECTL_PLUGIN_ROOTS" not in self.env:  # the plugins are in the caller's own home, not in this new one
            self.env["CAPSULECTL_PLUGIN_ROOTS"] = str(Path.home() / ".local/lib/capsulectl/plugins")
        self.must("deal", "init", "--profile", "deal", "--dir", str(home / "deal"))
        self.must("--profile", "deal", "deal", "pack", "approve", "--pack", str(pack), "--chat-yes", "yes (an automatic check, no person)")
        self.must("key", "generate", "-o", "ask.seed")

    def run(self, *args: str) -> subprocess.CompletedProcess:
        try:
            return subprocess.run(["capsulectl", *args], cwd=self.work, env=self.env, stdin=subprocess.DEVNULL, capture_output=True,
                                  text=True, timeout=120)
        except (OSError, subprocess.SubprocessError) as exc:
            raise Broken(f"capsulectl {' '.join(args[:4])}: {exc}") from None

    def must(self, *args: str) -> dict:
        done = self.run(*args)
        if done.returncode:
            raise Broken(f"capsulectl {' '.join(args[:4])} exit {done.returncode}: {(done.stderr or done.stdout).strip()[-400:]}")
        try:
            return json.loads(done.stdout)
        except ValueError:
            return {}

    def file(self, name: str, doc: dict) -> str:
        (self.work / name).write_text(json.dumps(doc))
        return name

    def card(self, origin: str) -> bool:
        """Ask the seller for its History card (``card.json``) and fetch the receipt beside it; whether there was one."""
        self.file("ask.json", {"profile": "evidence-interop/3", "derivation": "standard_history/6", "subject": {"full_history": None},
                               "coverage": {"min_freshness": 1}, "nonce": secrets.token_hex(16)})
        for old in ("card.json", "card.json.anchor.json"):
            (self.work / old).unlink(missing_ok=True)
        self.must("http", "ask", "--request", "ask.json", "--origin", origin, "--output", "card.json", "--signing-key-file", "ask.seed")
        try:
            card = json.loads((self.work / "card.json").read_text())
            digest, self.signer = card["anchor"]["digest"], card["responder"]
        except (OSError, ValueError, KeyError, TypeError) as exc:
            raise Broken(f"{origin} answered no History card with a checkpoint: {exc!r}") from None
        if not isinstance(digest, str) or not re.fullmatch(r"[0-9a-f]{64}", digest):
            raise Broken(f"{origin}'s History card names no checkpoint digest")
        try:
            (self.work / "card.json.anchor.json").write_bytes(get(f"{origin}/evidence/anchors/{digest}.json"))
        except Broken:
            return False  # the rules then say what is missing, as they tell a buyer
        return True

    def admitted(self, origin: str, seller: str, amount: int, anchor: bool) -> str:
        """"" when the rules admit an order of ``amount`` cents from the seller, else what they say."""
        doc = json.loads(get(f"{origin}/commitments/{seller}.json"))
        key = next((k for k in _values(doc, "key_id") if isinstance(k, str) and re.fullmatch(r"[0-9a-f]{64}", k)), None)
        if key is None:
            raise Broken(f"{origin} names no signing key")
        if key != self.signer:
            return "its History card is not signed by the key its commitment names"
        offers = _values(json.loads(get(f"{origin}/.well-known/ard.json")), "x-demo-offer")
        listed = next((o["payment"] for o in offers if isinstance(o, dict) and o.get("payment")), UNLISTED)
        now = datetime.now(timezone.utc).replace(microsecond=0)
        at = lambda days: {"at": (now + timedelta(days=days)).strftime("%Y-%m-%dT%H:%M:%SZ")}  # noqa: E731
        item = "200 conference badges, delivered by Friday"
        offer = {"role": "buyer", "to": key, "terms": {"item": item, "price_minor": amount, "currency": "USD",
                                                          **({"conditions": listed["conditions"]} if listed.get("conditions") else {})},
                 "pack_digest": hashlib.sha256(self.pack.read_bytes()).hexdigest(), "agree_by": at(1)["at"],
                 "terms_rows": {"rows": [
                     {"id": "paid_as_agreed", "owed_by": "buyer", "owed": {"amount_minor": amount, "currency": "USD"}, "recomputed": True, "due": at(1), "window_end": at(7)},
                     {"id": "delivered", "owed_by": "seller", "owed": {"item": item}, "due": at(3), "window_end": at(7)}], "named": {}},
                 "adjudicator": None, "forums": [], "witnesses": []}
        deal = self.must("--profile", "deal", "deal", "offer", "--input", self.file("offer.json", offer), "--out", f"sent-{secrets.token_hex(4)}.json")["deal_id"]
        self.must("--profile", "deal", "deal", "note", "--deal", deal, "--kind", "intent",
                  "--input", self.file("intent.json", {"verbatim": f"Buy {item}", "allowed": ["pay"], "max_total_minor": 22000}),
                  "--opening", self.file("opening.json", {"type": "purchase", "who": {"name": seller, "domain": urlsplit(origin).hostname},
                                                          "recourse": {k: listed[k] for k in ("rail", "refundable")}}))
        done = self.run("--profile", "deal", "deal", "admit", "--deal", deal, "--pack", str(self.pack), "--card", "card.json",
                        *(["--card-anchor", "card.json.anchor.json"] if anchor else []))
        try:
            verdict = json.loads(done.stdout).get("verdict")
        except ValueError:
            verdict = None
        if done.returncode == 0 and verdict == "GO":
            return ""
        return ((done.stderr or done.stdout).strip().splitlines() or [f"exit {done.returncode}"])[-1][:600]


def _values(doc, name: str):
    """Every value of member ``name`` in ``doc``, outermost first."""
    if isinstance(doc, dict):
        if name in doc:
            yield doc[name]
        doc = list(doc.values())
    if isinstance(doc, list):
        for v in doc:
            yield from _values(v, name)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("origin", nargs="+", help="a seller's https origin, SELLER-svc.DOMAIN")
    ap.add_argument("--pack", type=Path, default=PACK)
    a = ap.parse_args(argv)
    refused = False
    try:
        with tempfile.TemporaryDirectory() as tmp:
            buyer = Buyer(Path(tmp), a.pack.resolve())
            for origin in (o.rstrip("/") for o in a.origin):
                seller = (urlsplit(origin).hostname or "").split(".")[0].removesuffix("-svc")
                anchor = buyer.card(origin)
                for amount in AMOUNTS:
                    why = buyer.admitted(origin, seller, amount, anchor)
                    refused = refused or bool(why)
                    print(f"{seller}, ${amount / 100:.2f} as its listing says: " + (f"REFUSED: {why}" if why else "admitted"), flush=True)
    except Broken as exc:
        print(f"could not check: {exc}", file=sys.stderr)
        return 2
    return 1 if refused else 0


if __name__ == "__main__":
    sys.exit(main())
