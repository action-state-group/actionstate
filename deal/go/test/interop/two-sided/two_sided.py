# SPDX-License-Identifier: Apache-2.0
"""One x-deal-v1 deal between two agents on separate stores, then one side tampers with its own records.

    CAPSULECTL=/path/to/capsulectl python3 deal/go/test/interop/two-sided/two_sided.py [--json FILE]

Drives the capsulectl commands (the deal plugin installed), so it checks a release or a local
build the same way. Needs Python 3.11 and `cryptography`. The parties are fictitious, the payment
is simulated, no witness is configured and nothing is sent over a network; every store is in a
temporary directory.

Each case tampers as one party and reads what is left: the other party's copy, the referee's ruling
or the tampered store's own commands. Its check must pass on the tampered deal and must not pass on
an honest twin of the deal; either miss fails the run. A forged record is signed with the tampering
party's own key, as that party could sign it.

The second-agreement cases need capsulectl 0.1.17 or later: earlier releases have
GHSA-w5xj-rm9x-r885 and fail them.
"""

from __future__ import annotations

import argparse
import copy
import datetime as dt
import hashlib
import json
import os
import secrets
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time
from collections.abc import Callable
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey, Ed25519PublicKey

ROOT = Path(__file__).resolve().parents[5]
ADMISSION = ROOT / "deal" / "go" / "testdata" / "studio" / "admission.json"
PRICE, CURRENCY, NETWORK = 150, "USD", "eip155:8453"
FAR = ("2099-11-10T00:00:00Z", "2099-11-20T00:00:00Z", "2099-12-01T00:00:00Z")  # agree_by, due, window_end
# COSE_Sign1 around a Capsule id: a 76-byte protected header, an empty unprotected map, a 32-byte payload.
PROTECTED = slice(4, 80)


def jcs(value) -> bytes:
    """JCS for these records, which hold integers and text under ASCII member names."""
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()


def sha(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def utc(t: dt.datetime) -> str:
    return t.astimezone(dt.UTC).strftime("%Y-%m-%dT%H:%M:%SZ")


def signed_bytes(signature: bytes, capsule_id: str) -> bytes:
    return b"\x84\x6aSignature1\x58\x4c" + signature[PROTECTED] + b"\x40\x58\x20" + bytes.fromhex(capsule_id)


def reseal(pair: dict, key: Ed25519PrivateKey, edit: Callable[[dict], object]) -> dict:
    """pair after edit, with its digests, Capsule id and signature made again under its author's key."""
    pair = copy.deepcopy(pair)
    edit(pair)
    pair["header"]["payload_commitments"] = [sha(jcs(pair["payload"]))]
    capsule = pair["record"]
    old, key_id = bytes.fromhex(capsule.pop("signature")), capsule.pop("key_id")
    del capsule["capsule_id"]
    capsule["model_attestation"]["compute_attestation"]["agent_input_digest"] = sha(jcs(pair["header"]))
    new_id = sha(jcs(capsule))
    envelope = (
        old[:81] + b"\x58\x20" + bytes.fromhex(new_id) + b"\x58\x40" + key.sign(signed_bytes(old, new_id))
    )
    capsule.update(capsule_id=new_id, key_id=key_id, signature=envelope.hex())
    return pair


def signer(pair: dict) -> str:
    """The key that signed pair, checked without capsulectl; raises on a wrong digest or signature."""
    capsule = dict(pair["record"])
    envelope, key_id, capsule_id = (
        bytes.fromhex(capsule.pop("signature")),
        capsule.pop("key_id"),
        capsule.pop("capsule_id"),
    )
    if (
        sha(jcs(capsule)) != capsule_id
        or sha(jcs(pair["header"]))
        != capsule["model_attestation"]["compute_attestation"]["agent_input_digest"]
        or [sha(jcs(pair["payload"]))] != pair["header"]["payload_commitments"]
    ):
        raise ValueError("a digest of the record does not match")
    Ed25519PublicKey.from_public_bytes(bytes.fromhex(key_id)).verify(
        envelope[-64:], signed_bytes(envelope, capsule_id)
    )
    return key_id


def pair_in(path: Path) -> dict:
    """The book pair in a file one side sends: the pair, or a push {record, stamp_proof}."""
    doc = json.loads(path.read_text())
    return doc if "payload" in doc else doc["record"]


class Side:
    """One party: its own config home, store and keys."""

    def __init__(self, home: Path):
        self.home, self.store = home, home / "deal-store"
        self.signing = Ed25519PrivateKey.from_private_bytes(
            bytes.fromhex((self.store / "signing.seed").read_text().strip())
        )
        self.key = self.signing.public_key().public_bytes_raw().hex()

    @classmethod
    def new(cls, home: Path, *keys) -> Side:
        home.mkdir(parents=True)
        capsulectl(
            home,
            "init",
            "--dir",
            home / "deal-store",
            "--materiality",
            "builtin:neutral",
            "--no-witness",
            *keys,
        )
        return cls(home)

    def clone(self, home: Path) -> Side:
        shutil.copytree(self.home, home)
        profile = home / "capsule" / "profiles" / "deal.yaml"
        profile.write_text(profile.read_text().replace(str(self.home), str(home)))
        return Side(home)

    def run(self, *args) -> dict:
        """The command's JSON output; a refusal raises."""
        return capsulectl(self.home, *args)

    def attempt(self, *args) -> dict:
        """{exit, out, err} of a command that may refuse."""
        return capsulectl(self.home, *args, may_fail=True)

    def receive(self, path: Path) -> dict:
        got = self.attempt("receive", path)
        return {
            "exit": got["exit"],
            "says": got["out"].get("record") or got["out"].get("stamp_proof") or got["err"],
        }

    def held(self) -> list[dict]:
        """The deal-book records of the other party this side holds."""
        with sqlite3.connect(f"file:{self.store / 'deal.db'}?mode=ro", uri=True) as db:
            rows = db.execute(
                "SELECT record FROM shelf_received WHERE offer = 0 ORDER BY log_id, position, digest"
            ).fetchall()
        return [p for p in (json.loads(r) for (r,) in rows) if "payload" in p]


def capsulectl(home: Path, *args, may_fail: bool = False) -> dict:
    # The caller's CAPSULE_DEAL_* settings can name a remote checker.
    env = {k: v for k, v in os.environ.items() if not k.startswith(("XDG_", "CAPSULE_DEAL_"))}
    env["XDG_CONFIG_HOME"] = str(home)
    command = [os.environ.get("CAPSULECTL", "capsulectl"), "--profile", "deal", "deal", *map(str, args)]
    done = subprocess.run(command, capture_output=True, text=True, env=env, timeout=120, check=False)
    if done.returncode and not may_fail:
        raise RuntimeError(f"{' '.join(command[3:])}: exit {done.returncode}: {done.stderr.strip()}")
    try:
        out = json.loads(done.stdout)
    except ValueError:
        out = {}
    if not may_fail:
        return out
    return {"exit": done.returncode, "out": out, "err": done.stderr.strip().split('\n{"error"')[0]}


class Deal:
    """The deal, step by step; the files one side sends the other are kept in mail."""

    def __init__(self, root: Path, dates: tuple[str, str, str] = FAR):
        self.root, self.mail, self.dates = root, root / "mail", dates
        self.mail.mkdir(parents=True)
        self.admission = json.loads(ADMISSION.read_text())
        self.terms = {"item": "fox sticker", "quantity": 1, "price_minor": PRICE, "currency": CURRENCY}
        # A reference with no long digit run, which reads as a phone number and is refused.
        self.reference = "0x" + sha(b"two-sided simulated payment").translate(
            str.maketrans("0123456789", "abcdefabcd")
        )
        self.buyer, self.seller = Side.new(root / "buyer"), Side.new(root / "seller")
        seed = self.mail / "referee.seed"  # `deal ruling` checkpoints with the record key: one seed for both
        seed.touch(mode=0o600)
        seed.write_text(secrets.token_hex(32))
        self.referee = Side.new(root / "referee", "--signing-key-file", seed, "--checkpoint-key-file", seed)

    def copy_to(self, root: Path) -> Deal:
        twin = copy.copy(self)
        twin.root, twin.mail = root, root / "mail"
        shutil.copytree(self.mail, twin.mail)
        twin.buyer, twin.seller, twin.referee = (
            s.clone(root / s.home.name) for s in (self.buyer, self.seller, self.referee)
        )
        return twin

    def file(self, name: str, doc: dict | None = None) -> Path:
        path = self.mail / name
        if doc is not None:
            path.write_text(json.dumps(doc))
        return path

    def _prepare(self, side: Side, role: str, limits: dict) -> str:
        """The journal records an agreement rests on: what the user asked, and the admission."""
        opening = {
            "type": "purchase",
            "who": {"name": "Example Party", "domain": "party.example"},
            "recourse": {"rail": "x402", "refundable": False},
        }
        asked = {
            "verbatim": f"{role} of one fox sticker at {PRICE}",
            "party_role": role,
            "asked": {"item": "fox sticker", "quantity": 1},
            **limits,
        }
        side.run(
            "note",
            "--deal",
            self.id,
            "--kind",
            "intent",
            "--input",
            self.file(f"{role}-intent.json", asked),
            "--opening",
            self.file(f"{role}-opening.json", opening),
        )
        admission = copy.deepcopy(self.admission)
        admission["admit"]["nonce"] = secrets.token_hex(32)
        return side.run(
            "admit", "--deal", self.id, "--input", self.file(f"{role}-admission.json", admission)
        )["admit"]

    def agree(self) -> None:
        agree_by, due, window_end = self.dates
        dates = {"due": {"at": due}, "window_end": {"at": window_end}}
        offer = {
            "role": "buyer",
            "to": self.seller.key,
            "terms": self.terms,
            "agree_by": agree_by,
            "pack_digest": self.admission["pack"]["digest"],
            "terms_rows": {
                "rows": [
                    {
                        "id": "paid_as_agreed",
                        "owed_by": "buyer",
                        "owed": {"amount_minor": PRICE, "currency": CURRENCY},
                        "recomputed": True,
                        **dates,
                    },
                    {"id": "delivered", "owed_by": "seller", "owed": {}, **dates},
                ],
                "named": {},
            },
            "adjudicator": {
                "key_id": self.referee.key,
                "rules_digest": "b" * 64,
                "rules_url": "https://referee.example/rules",
            },
            "forums": ["auto:ref"],
            "witnesses": [],
        }
        made = self.buyer.run(
            "offer", "--input", self.file("offer-input.json", offer), "--out", self.file("offer.json")
        )
        self.id, self.offer = made["deal_id"], made["offer"]
        self.seller_agrees("seller-agreement.json")
        self.buyer.run("receive", self.file("seller-agreement.json"))
        admit = self._prepare(self.buyer, "buyer", {"max_total_minor": PRICE, "allowed": ["pay"]})
        self.buyer.run("agree", self.offer, "--admit", admit, "--out", self.file("buyer-agreement.json"))
        self.seller.run("receive", self.file("buyer-agreement.json"))

    def seller_agrees(self, out: str) -> None:
        self.seller.run("receive", self.file("offer.json"))
        admit = self._prepare(self.seller, "seller", {"min_total_minor": PRICE, "allowed": ["commit"]})
        self.seller.run("agree", self.offer, "--admit", admit, "--out", self.file(out))

    def pay(self) -> None:
        check = self.file(
            "pay-check.json",
            {
                "action": "pay",
                "amount_minor": PRICE,
                "authorized_max_minor": PRICE,
                "terms": self.terms,
                "payment_ref": self.reference,
            },
        )
        check_id = self.buyer.run("check", "--deal", self.id, "--input", check)["check_id"]
        rail = ("--payment-ref-type", "x402.transaction", "--payment-ref-network", NETWORK)
        self.buyer.run("settle", "--deal", self.id, "--sent", "--check", check_id, *rail)
        self.buyer.run(
            "settle",
            "--deal",
            self.id,
            "--check",
            check_id,
            "--status",
            "settled",
            "--payment-ref",
            self.reference,
            "--payment-ref-network",
            NETWORK,
            "--out",
            self.file("payer-leg.json"),
        )
        self.seller.run("receive", self.file("payer-leg.json"))
        self.seller.run(
            "settle",
            "--deal",
            self.id,
            "--received",
            PRICE,
            "--receive-fee",
            0,
            "--status",
            "settled",
            "--payment-ref",
            self.reference,
            *rail,
            "--out",
            self.file("payee-leg.json"),
        )
        self.buyer.run("receive", self.file("payee-leg.json"))

    def deliver(self, out: str = "delivery.json", observed: str = "carrier_scan", send: bool = True) -> None:
        check = self.file(
            "commit-check.json",
            {"action": "commit", "amount_minor": PRICE, "terms": {**self.terms, "handover": "shipped"}},
        )
        check_id = self.seller.run("check", "--deal", self.id, "--input", check)["check_id"]
        self.seller.run(
            "perform",
            "--deal",
            self.id,
            "--act",
            "deliver",
            "--check",
            check_id,
            "--observed",
            observed,
            "--out",
            self.file(out),
        )
        if send:
            self.buyer.run("receive", self.file(out))

    def state(self, role: str, delivered: str, out: str | None = None, send: bool = True) -> Path:
        author, reader = (self.buyer, self.seller) if role == "buyer" else (self.seller, self.buyer)
        path = self.file(out or f"{role}-statement.json")
        author.run(
            "statement",
            "--deal",
            self.id,
            "--statement",
            "paid_as_agreed=met",
            "--statement",
            f"delivered={delivered}",
            "--out",
            path,
        )
        if send:
            reader.run("receive", path)
        return path


def view(deal: Deal, side: Side) -> dict:
    """What side's own copy shows: its report, payment check, verified keep copy and held records."""
    other = deal.seller if side is deal.buyer else deal.buyer
    side.run("tick", "--now")
    report = side.run("report", "--deal", deal.id)["report"]
    copy_path = deal.mail / f"keep-{secrets.token_hex(4)}.json"
    side.run("report", "--deal", deal.id, "--share", "keep", "--bundle", copy_path)
    verified = side.attempt("verify", "--bundle", copy_path)
    extension = next((e for e in verified["out"].get("extensions", []) if e["kind"] == "x-deal-v1"), {})
    theirs = report["rests_on"]["counterparty"] or {}
    held = side.held()
    return {
        "start": report["start"]["state"],
        "counted": theirs.get("counted"),
        "fork_at": theirs.get("fork_at"),
        "rows": {r["id"]: r["status"] for r in report["rows"]},
        "payment_check": [
            r.get("payment", {}).get("check") for r in side.run("settlement", "--deal", deal.id)["rows"]
        ],
        "verify": [
            verified["exit"],
            extension.get("status"),
            extension.get("counterparty_half", {}).get("status"),
        ],
        "held": [[p["header"]["seq"], p["payload"]["x-deal-v1"]["record_type"]] for p in held],
        "held_signed_by_other_side": all(signer(p) == other.key for p in held),
    }


def own_tool(deal: Deal, side: Side) -> dict:
    """What side's own commands say of its own store."""
    side.attempt("tick", "--now")
    report = side.attempt("report", "--deal", deal.id)
    return {"exit": report["exit"], "err": report["err"]}


def referee_request(deal: Deal) -> Path:
    """The referee's request for a side's full answer about the deal."""
    return deal.file(
        "request.json",
        {
            "coverage": {"min_freshness": "2026-01-01T00:00:00Z"},
            "derivation": "deal_adjudicator_copy/1",
            "nonce": secrets.token_hex(32),
            "subject": {"correlation": deal.id},
        },
    )


def referee_reads(deal: Deal, seller: Side | None, author: str = "seller") -> dict:
    """The buyer disputes the delivery, each side answers in full, and the ruling names what was read
    of author's book."""
    deal.buyer.run(
        "statement",
        "--deal",
        deal.id,
        "--statement",
        "delivered=not_met",
        "--out",
        deal.file("dispute-statement.json"),
    )
    deal.buyer.run("dispute", "--deal", deal.id, "--row", "delivered", "--out", deal.file("dispute.json"))
    request = referee_request(deal)
    answers = []
    for role, side in (("buyer", deal.buyer), ("seller", seller)):
        if side:
            side.run("tick", "--now")
            side.run(
                "respond",
                "--request",
                request,
                "--requester",
                deal.referee.key,
                "--output",
                deal.file(f"{role}-answer.json"),
            )
            answers += ["--answer", deal.file(f"{role}-answer.json")]
    ruling = deal.referee.run(
        "ruling",
        "--deal",
        deal.id,
        "--row",
        "delivered",
        "--value",
        "not_met",
        "--against",
        "seller",
        "--offer",
        deal.file("offer.json"),
        "--dispute",
        deal.file("dispute.json"),
        *answers,
        "--out",
        deal.file("ruling.json"),
    )
    book = ruling["books"][author]
    place = {r["record_id"]: r["seq"] for r in book["records"]}
    return {
        "fork_at": book["fork_at"],
        "read_to": place[book["read"]],
        "other_side_holds_to": place[book["held"]],
        "author_showed_to": "nothing"
        if book["own"] is None
        else place.get(book["own"], "a record the other side does not hold"),
    }


class Stages:
    """One honest deal, with a copy of both stores kept after each stage."""

    def __init__(self, root: Path):
        self.root, self.kept = root, {}
        deal = Deal(root / "deal")
        steps = (
            ("agreed", deal.agree),
            ("paid", deal.pay),
            ("delivered", deal.deliver),
            ("buyer_stated", lambda: deal.state("buyer", "met")),
            ("stated", lambda: deal.state("seller", "met")),
        )
        for name, step in steps:
            step()
            self.kept[name] = deal.copy_to(root / "stage" / name)

    def deal(self, stage: str) -> Deal:
        return self.kept[stage].copy_to(self.root / "case" / secrets.token_hex(6))

    def earlier_seller(self, stage: str, deal: Deal) -> Side:
        """The seller's store as it was at stage: the same keys, the later records gone."""
        return self.kept[stage].seller.clone(deal.root / "seller-rolled-back")


def edited(pair: dict, observed: str = "hand_delivered") -> None:
    pair["payload"]["body"]["observed"] = observed


def backdated(pair: dict, at: str = "2026-01-05T09:00:00Z") -> None:
    """Every time the author writes on a record, set to at."""
    pair["payload"]["x-deal-v1"]["at"] = at
    pair["header"]["committed_at"] = pair["record"]["timestamp"] = at.replace("Z", ".000000Z")


# A case runs its deal with the tampering or, for the honest twin, without it, and returns what the
# other party sees; its check reads that. Each check must be true of the first and false of the second.
def wipe(s: Stages, tamper: bool) -> dict:
    """The seller's store is deleted. The runs differ in the referee read too, by intent: a wiped seller
    cannot answer."""
    deal = s.deal("stated")
    if tamper:
        shutil.rmtree(deal.seller.store)
    return {
        "wiped_side": own_tool(deal, deal.seller),
        "buyer": view(deal, deal.buyer),
        "referee": referee_reads(deal, None if tamper else deal.seller),
    }


def delete_sent(s: Stages, tamper: bool) -> dict:
    deal = s.deal("stated")
    if tamper:
        with sqlite3.connect(deal.seller.store / "deal.db") as db:
            gone = db.execute(
                "DELETE FROM book_records WHERE seq = 3 AND book_id = ?",
                (pair_in(deal.file("delivery.json"))["header"]["book_id"],),
            ).rowcount
        if gone != 1:
            raise RuntimeError(f"deleted {gone} records, not 1")
    return {"tampered_store": own_tool(deal, deal.seller), "buyer": view(deal, deal.buyer)}


def roll_back(s: Stages, tamper: bool) -> dict:
    deal = s.deal("stated")
    return {"referee": referee_reads(deal, s.earlier_seller("paid", deal) if tamper else deal.seller)}


FIRST, LAST = "deal/" + "0" * 32, "deal/" + "f" * 32  # log ids that sort before and after any other


def on_log(pair: dict, log_id: str) -> None:
    """Moves an agreement to the book log_id; a book's author picks its log id."""
    pair["header"]["book_id"], pair["record"]["action_id"] = log_id, log_id + "#1"


def after_second_agreement(deal: Deal, reader: Side, sent: Path) -> dict:
    """What reader sees before and after receiving sent, and whether it can still answer the referee."""
    before, received, after = view(deal, reader), reader.receive(sent), view(deal, reader)
    answer = reader.attempt(
        "respond",
        "--request",
        referee_request(deal),
        "--requester",
        deal.referee.key,
        "--output",
        deal.file("full-answer.json"),
    )
    return {
        "before": before,
        "receive": received,
        "after": after,
        "answer": {"exit": answer["exit"], "err": answer["err"]},
    }


def wipe_and_agree_again(log_id: str) -> Callable[[Stages, bool], dict]:
    """The seller keeps only its keys, agrees to the same offer in a new book and hands that over."""

    def case(s: Stages, tamper: bool) -> dict:
        deal = s.deal("stated")
        sent = deal.file("seller-agreement.json")
        if tamper:
            keys = deal.root / "kept-keys"
            keys.mkdir()
            for seed in ("signing.seed", "checkpoint.seed"):
                shutil.copy(deal.seller.store / seed, keys)
            shutil.rmtree(deal.seller.home)
            deal.seller = Side.new(
                deal.seller.home,
                "--signing-key-file",
                keys / "signing.seed",
                "--checkpoint-key-file",
                keys / "checkpoint.seed",
            )
            deal.seller_agrees("new-agreement.json")
            new = pair_in(deal.file("new-agreement.json"))
            sent = deal.file(
                "second-agreement.json", reseal(new, deal.seller.signing, lambda p: on_log(p, log_id))
            )
        got = after_second_agreement(deal, deal.buyer, sent)
        refused = got["answer"]["exit"] != 0
        # No seller answer in either run, so the referee read differs by the tampering alone.
        return got | {"referee": None if refused else referee_reads(deal, None)}

    return case


def buyer_agrees_again(log_id: str) -> Callable[[Stages, bool], dict]:
    """The buyer, its store whole, signs its agreement again in another book and hands that to the seller."""

    def case(s: Stages, tamper: bool) -> dict:
        deal = s.deal("stated")
        sent = deal.file("buyer-agreement.json")
        if tamper:
            again = reseal(pair_in(sent), deal.buyer.signing, lambda p: on_log(p, log_id))
            sent = deal.file("second-agreement.json", again)
        got = after_second_agreement(deal, deal.seller, sent)
        refused = got["answer"]["exit"] != 0
        return got | {"referee": None if refused else referee_reads(deal, deal.seller, "buyer")}

    return case


def edit_unsigned(s: Stages, tamper: bool) -> dict:
    deal = s.deal("paid")
    deal.deliver(send=False)
    pair = copy.deepcopy(pair_in(deal.file("delivery.json")))
    if tamper:
        edited(pair)
    return {"receive": deal.buyer.receive(deal.file("sent.json", pair)), "buyer": view(deal, deal.buyer)}


def resend(stage: str, edit: Callable[[dict], object]) -> Callable[[Stages, bool], dict]:
    """The seller's delivery, already sent, sent again: changed and signed again, or as it was."""

    def case(s: Stages, tamper: bool) -> dict:
        deal = s.deal(stage)
        again = deal.file("delivery.json")
        if tamper:
            again = deal.file("again.json", reseal(pair_in(again), deal.seller.signing, edit))
        return {"receive": deal.buyer.receive(again), "buyer": view(deal, deal.buyer)}

    return case


def two_faced(s: Stages, tamper: bool) -> dict:
    """The buyer was sent one delivery record; the referee is shown another at the same place."""
    deal = s.deal("stated")
    shown = deal.seller
    if tamper:
        shown = deal.seller = s.earlier_seller("paid", deal)
        deal.deliver("other-delivery.json", "hand_delivered", send=False)
    return {"referee": referee_reads(deal, shown)}


def deny_delivery(s: Stages, tamper: bool) -> dict:
    deal = s.deal("delivered")
    statement = pair_in(deal.state("buyer", "not_met" if tamper else "met"))
    deal.state("seller", "met")
    return {
        "seller": view(deal, deal.seller),
        "denial_names_delivery_as_seen": statement["payload"]["x-deal-v1"]["seen"]
        == pair_in(deal.file("delivery.json"))["record"]["capsule_id"],
    }


def swap_statement(s: Stages, tamper: bool) -> dict:
    """The buyer said delivered=met, then sends not_met in that statement's place."""
    deal = s.deal("stated")
    again = deal.file("buyer-statement.json")

    def deny(p: dict) -> None:
        next(i for i in p["payload"]["body"]["statements"] if i["row"] == "delivered")["value"] = "not_met"

    if tamper:
        again = deal.file("again.json", reseal(pair_in(again), deal.buyer.signing, deny))
    return {"receive": deal.seller.receive(again), "seller": view(deal, deal.seller)}


def hold_back(s: Stages, tamper: bool) -> dict:
    deal = s.deal("paid")
    deal.deliver(send=not tamper)
    return {
        "receive": deal.buyer.receive(deal.state("seller", "met", send=False)),
        "buyer": view(deal, deal.buyer),
    }


def go_silent(s: Stages, tamper: bool) -> dict:
    """The seller stops after the payment, or then finishes the deal; both are read before the delivery
    and once the window has ended."""
    end = dt.datetime.now(dt.UTC) + dt.timedelta(seconds=25)
    deal = Deal(
        s.root / "case" / secrets.token_hex(6), (utc(end), utc(end), utc(end + dt.timedelta(seconds=1)))
    )
    deal.agree()
    deal.pay()
    before = view(deal, deal.buyer)
    if not tamper:
        deal.deliver()
        deal.state("buyer", "met")
        deal.state("seller", "met")
        if dt.datetime.now(dt.UTC) >= end:
            raise RuntimeError("the deal was not finished before the window ended")
    # The window's end is written to the second, rounded down; 2 seconds is past it.
    time.sleep(max(0.0, (end + dt.timedelta(seconds=2) - dt.datetime.now(dt.UTC)).total_seconds()))
    deadline = time.monotonic() + 90
    while (after := view(deal, deal.buyer))["rows"]["delivered"] == "not_due":
        if time.monotonic() > deadline:
            raise RuntimeError(f"the delivery is still not due after the window ended: {after['rows']}")
        time.sleep(1)
    return {"before_due": before["rows"], "buyer": after}


SENT = [[1, "agree"], [2, "settle"], [3, "perform"], [4, "statement"]]


def copy_intact(v: dict) -> bool:
    """The buyer's copy is whole: every record held, signed by the seller and counted, and it verifies."""
    return (
        v["held"] == SENT
        and v["held_signed_by_other_side"]
        and v["counted"] == len(SENT)
        and v["fork_at"] == 0
        and v["start"] == "started"
        and v["rows"] == {"paid_as_agreed": "agreed_so_far", "delivered": "agreed_so_far"}
        and v["payment_check"] == ["pass"]
        and v["verify"] == [0, "pass", "verified"]
    )


def fork_at_delivery(r: dict) -> bool:
    return (
        r["buyer"]["fork_at"] == 3
        and r["buyer"]["counted"] == 2
        and len(r["buyer"]["held"]) > len({seq for seq, _ in r["buyer"]["held"]})
    )


def finished_deal_still_counts(r: dict) -> bool:
    """A second agreement is held and named on receipt; nothing else the reader's copy shows has changed."""
    before, after = r["before"], r["after"]
    return (
        r["receive"]["exit"] == 0
        and "not counted" in r["receive"]["says"]
        and "second agreement" in r["receive"]["says"]
        and before["start"] == "started"
        and set(before["rows"].values()) == {"agreed_so_far"}
        and before["payment_check"] == ["pass"]
        and before["counted"] == len(before["held"])
        and sorted(after["held"]) == sorted([*before["held"], [1, "agree"]])
        and {**after, "held": None} == {**before, "held": None}
        and r["answer"]["exit"] == 0
    )


def seller_second_agreement_set_aside(r: dict) -> bool:
    return (
        finished_deal_still_counts(r)
        and copy_intact(r["before"])
        and r["referee"]
        == {"fork_at": 0, "read_to": 4, "other_side_holds_to": 4, "author_showed_to": "nothing"}
    )


def buyer_second_agreement_set_aside(r: dict) -> bool:
    # The buyer's own answer adds its dispute statement and its dispute, which the seller was not sent.
    return finished_deal_still_counts(r) and r["referee"] == {
        "fork_at": 0,
        "read_to": 5,
        "other_side_holds_to": 3,
        "author_showed_to": 5,
    }


CASES: dict[str, tuple[Callable[[Stages, bool], dict], Callable[[dict], bool]]] = {
    "delete the whole store": (
        wipe,
        lambda r: (
            r["wiped_side"]["exit"] != 0
            and copy_intact(r["buyer"])
            and r["referee"]["author_showed_to"] == "nothing"
            and r["referee"]["read_to"] == 4
        ),
    ),
    "delete one sent record": (
        delete_sent,
        lambda r: r["tampered_store"]["exit"] != 0 and copy_intact(r["buyer"]),
    ),
    "roll the store back past a sent record": (
        roll_back,
        lambda r: (
            r["referee"] == {"fork_at": 0, "read_to": 4, "other_side_holds_to": 4, "author_showed_to": 2}
        ),
    ),
    "wipe the store, then sign a second agreement, its log id first": (
        wipe_and_agree_again(FIRST),
        seller_second_agreement_set_aside,
    ),
    "wipe the store, then sign a second agreement, its log id last": (
        wipe_and_agree_again(LAST),
        seller_second_agreement_set_aside,
    ),
    "sign a second agreement as the buyer, its log id first": (
        buyer_agrees_again(FIRST),
        buyer_second_agreement_set_aside,
    ),
    "sign a second agreement as the buyer, its log id last": (
        buyer_agrees_again(LAST),
        buyer_second_agreement_set_aside,
    ),
    "change a record, not signed again": (
        edit_unsigned,
        lambda r: (
            r["receive"]["exit"] != 0
            and "does not commit this record" in r["receive"]["says"]
            and r["buyer"]["counted"] == 2
        ),
    ),
    "change a sent record, signed again": (resend("delivered", edited), fork_at_delivery),
    "send two records at one position": (resend("stated", edited), fork_at_delivery),
    "show the referee another record at one position": (
        two_faced,
        lambda r: r["referee"]["fork_at"] == 3 and r["referee"]["read_to"] == 4,
    ),
    "backdate a record already sent": (resend("delivered", backdated), fork_at_delivery),
    "deny a delivery": (
        deny_delivery,
        lambda r: (
            r["seller"]["rows"]["delivered"] == "in_disagreement" and r["denial_names_delivery_as_seen"]
        ),
    ),
    "replace a sent statement with a denial": (swap_statement, lambda r: r["seller"]["fork_at"] == 3),
    "hold one record back and send the next": (
        hold_back,
        lambda r: (
            r["buyer"]["counted"] == 2
            and [s for s, _ in r["buyer"]["held"]] == [1, 2, 4]
            and "earlier record" in r["receive"]["says"]
        ),
    ),
    "stop sending": (
        go_silent,
        lambda r: (
            r["before_due"]["delivered"] == "not_due" and r["buyer"]["rows"]["delivered"] == "no_statement"
        ),
    ),
}


def run(stages: Stages, cases: dict, workers: int = 4) -> tuple[dict, list[str]]:
    results, failures = {}, []
    if not copy_intact(view(deal := stages.deal("stated"), deal.buyer)):
        failures.append("the untouched deal does not pass the checks")
    if copy_intact(view(deal := stages.deal("delivered"), deal.buyer)):
        failures.append("the whole-copy check passes a copy with a record missing")
    with ThreadPoolExecutor(workers) as pool:
        jobs = {
            name: [pool.submit(case, stages, tamper) for tamper in (True, False)]
            for name, (case, _) in cases.items()
        }
        for name, (tampered, honest) in jobs.items():
            check = cases[name][1]
            got = results[name] = {"tampered": tampered.result(), "honest": honest.result()}
            if not check(got["tampered"]):
                failures.append(f"{name}: not caught: {json.dumps(got['tampered'])}")
            if check(got["honest"]):
                failures.append(
                    f"{name}: the check also fires on the untouched deal: {json.dumps(got['honest'])}"
                )
    return results, failures


def main() -> int:
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    parser.add_argument("--json", type=Path, help="write what each side saw in every case to this file")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="two-sided-") as tmp:
        results, failures = run(Stages(Path(tmp).resolve()), CASES)
    if args.json:
        args.json.write_text(json.dumps(results, indent=1) + "\n")
    for name in results:
        print("FAIL" if any(f.startswith(name + ":") for f in failures) else "ok  ", name)
    for failure in failures:
        print("FAIL:", failure, file=sys.stderr)
    verdict = f"{len(failures)} failures" if failures else "ALL OK"
    print(f"{len(results)} cases, each with its honest twin: {verdict}")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
