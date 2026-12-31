# SPDX-License-Identifier: Apache-2.0
"""The demo's two wallets: Shockley's (the seller side) issues an invoice for the picked price and
Brattain's (the buyer side) pays it, both through ``mesh-llm plugins call pay-lightning control`` on
the two nodes over ``gcloud compute ssh``.

Only the control calls ``balance``, ``fund`` and ``send`` are made here; pricing, wallet policy and
config are never touched. The amount of the invoice is the picked price and is what every screen shows
(never a balance difference). A preimage is never printed or kept: output is scrubbed before it is
returned. :class:`FakeRail` is the same interface with no money, for the tests and a dry run."""
from __future__ import annotations

import hashlib
import json
import os
import re
import subprocess
from dataclasses import dataclass
from typing import Any

import folders

PROJECT, ZONE = "fluxxom", "us-east1-b"
BIN = "/home/intangible/ml-b0a8538-cap81bdcc6/mesh-llm"
MAX_FEE_MSAT = 1000
#: The units an amount may take: msat only.
_INVOICE = re.compile(r"\bln(?:bc|tb|bcrt)[0-9a-z]+\b")


#: How long the real rail waits for the seller's invoice, and for a payment to finish.
INVOICE_WAIT_S = 150
PAY_WAIT_S = 180

class RailError(RuntimeError):
    pass


class PaymentFailed(RailError):
    """The rail answered that the payment failed: no money moved, so the payment counted as sent is closed as failed.
    Any other error after the payment started leaves its outcome unknown, and it stays in flight."""


class NotSent(RailError):
    """The payment failed before the buyer's send started (making or checking the invoice), so no money moved
    (evidencebook-skills#289). A failure during or after the send is a plain :class:`RailError`, since money may have
    moved."""


def _before_send(make):
    """Run ``make`` (the invoice step) and turn any failure into :class:`NotSent`."""
    try:
        return make()
    except NotSent:
        raise
    except (RailError, OSError, subprocess.SubprocessError, ValueError) as exc:
        raise NotSent(f"{type(exc).__name__}: {exc}" if not isinstance(exc, RailError) else str(exc)) from exc


_HEX64 = re.compile(r"[0-9a-fA-F]{64}")
_MULT_MSAT = {"": 10**11, "m": 10**8, "u": 10**5, "n": 10**2}  # msat per unit of the amount's multiplier; p is 0.1 msat
_HRP = re.compile(r"^ln(?:bc|tb|bcrt)(\d+)([munp]?)1")


def invoice_msat(invoice: str) -> int | None:
    """The amount a BOLT11 invoice states, in msat, read from its human-readable part ("lnbc20n1…" is 2,000 msat);
    ``None`` for an invoice with no amount or one that is not a whole number of msat."""
    m = _HRP.match(invoice.lower())
    if not m:
        return None
    n, unit = int(m.group(1)), m.group(2)
    if unit == "p":
        return n // 10 if n % 10 == 0 else None
    return n * _MULT_MSAT[unit]


_BECH32 = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"


def invoice_hash(invoice: str) -> str | None:
    """The payment hash a BOLT11 invoice carries (its ``p`` tagged field, 32 bytes), as hex; ``None`` when the
    invoice does not decode. This is what the buyer's deal check binds before anything is paid: the hash, never the
    preimage."""
    inv = invoice.lower()
    sep = inv.rfind("1")
    if sep < 0:
        return None
    try:
        data = [_BECH32.index(c) for c in inv[sep + 1:]]
    except ValueError:
        return None
    words = data[7:-6 - 104]  # after the 35-bit timestamp, before the 520-bit signature and the 6-word checksum
    i = 0
    while i + 3 <= len(words):
        tag, length = words[i], words[i + 1] * 32 + words[i + 2]
        field = words[i + 3:i + 3 + length]
        if tag == 1 and length == 52:  # "p": the payment hash
            bits = "".join(f"{w:05b}" for w in field)[:256]
            return f"{int(bits, 2):064x}"
        i += 3 + length
    return None


@dataclass
class Invoice:
    text: str
    amount_msat: int
    payment_hash: str
    raw: dict


def redact(text: str) -> str:
    """``text`` with every 64-hex string (a preimage, a hash or a key) replaced, cut to 200 characters."""
    return _HEX64.sub("<hex>", text)[-200:]


def scrub(value: Any) -> Any:
    """``value`` without any member whose name says preimage (secret material is never kept)."""
    if isinstance(value, dict):
        return {k: scrub(v) for k, v in value.items() if "preimage" not in k.lower()}
    if isinstance(value, list):
        return [scrub(v) for v in value]
    return value


@dataclass
class Payment:
    invoice_msat: int
    reference: str          # the payment hash or id the send returned (never a preimage)
    status: str
    fee_msat: int | None
    raw: dict


class Rail:
    #: The rail token a deal paid on this rail seals as ``recourse.rail`` (an x-deal-v0 ns_token).
    SEALED = "lightning"

    def balances(self) -> dict[str, dict]:
        raise NotImplementedError

    def invoice(self, amount_msat: int) -> Invoice:
        """The seller side's invoice for exactly ``amount_msat``: its hash is what the buyer's deal check binds. A
        failure here is before any send: callers wrap it with :meth:`checked_invoice`."""
        raise NotImplementedError

    def checked_invoice(self, amount_msat: int) -> Invoice:
        """:meth:`invoice`, any failure raised as :class:`NotSent` (no money moved)."""
        return _before_send(lambda: self.invoice(amount_msat))

    def pay_invoice(self, inv: Invoice) -> Payment:
        """Pay an invoice from :meth:`invoice` from the buyer's wallet, once the person approved it."""
        raise NotImplementedError

    def pay(self, amount_msat: int) -> Payment:
        """Issue an invoice for exactly ``amount_msat`` on the seller's wallet and pay it from the buyer's."""
        return self.pay_invoice(self.checked_invoice(amount_msat))


class LightningRail(Rail):
    SELLER, BUYER = "mc53-u755-provider", "mc53-u755-payer"  # Shockley, Brattain

    def _control(self, host: str, payload: dict, timeout: int = 90) -> dict:
        remote = (f"sudo -u intangible {BIN} plugins call pay-lightning control --port 3131 "
                  f"--input '{json.dumps(payload, separators=(',', ':'))}'")
        run = subprocess.run(["gcloud", "compute", "ssh", host, "--zone", ZONE, "--project", PROJECT, "--command", remote],
                             capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=timeout)
        out = run.stdout.strip()
        if run.returncode != 0 or not out:
            raise RailError(f"{host} {payload['command']}: exit {run.returncode}: {redact((run.stderr or 'no output').strip())}")
        try:
            return scrub(json.loads(out))
        except ValueError:
            raise RailError(f"{host} {payload['command']}: unreadable answer") from None

    def balances(self) -> dict[str, dict]:
        return {"shockley": self._control(self.SELLER, {"command": "balance"}),
                "brattain": self._control(self.BUYER, {"command": "balance"})}

    def invoice(self, amount_msat: int) -> Invoice:
        made = self._control(self.SELLER, {"command": "fund", "amount_msat": amount_msat})
        invoice = _find_invoice(made)
        if invoice is None:
            raise RailError("Shockley's fund call returned no invoice")
        return _checked(invoice, amount_msat, made)

    def pay_invoice(self, inv: Invoice) -> Payment:
        invoice, amount_msat, made = inv.text, inv.amount_msat, inv.raw
        sent = self._control(self.BUYER, {"command": "send", "invoice": invoice, "max_fee_msat": MAX_FEE_MSAT})
        status = str(sent.get("status", ""))
        if status == "failed":
            raise PaymentFailed(f"Brattain's send did not succeed: status failed")
        if status != "succeeded":
            raise RailError(f"Brattain's send did not succeed: status {status or 'unknown'}")
        if sent.get("amount_msat") is not None and int(sent["amount_msat"]) != amount_msat:
            raise RailError(f"Brattain sent {sent['amount_msat']} msat, not {amount_msat}")
        return Payment(amount_msat, inv.payment_hash, status, sent.get("fee_msat"), {"fund": made, "send": sent})


class LocalRail(Rail):
    """Two local Lexe wallets and the ``ln-pay-local`` program (``ln-pay-local/`` in this folder): the seller's wallet makes the invoice for
    the picked price and the buyer's wallet pays it. No gcloud and no mesh-llm; mainnet, real money.

    ``program`` is the built binary; each wallet is a directory the Lexe SDK keeps (with its ``seedphrase.txt``). The
    program is given only the directory: this module never reads a wallet's files."""

    def __init__(self, program: str, buyer_wallet: str, seller_wallet: str, max_fee_msat: int = MAX_FEE_MSAT):
        self.program, self.buyer, self.seller, self.max_fee_msat = program, buyer_wallet, seller_wallet, max_fee_msat

    def _run(self, *args: str, timeout: int = 150) -> dict:
        run = subprocess.run([self.program, *args], capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=timeout)
        out = run.stdout.strip()
        if run.returncode != 0 or not out:
            raise RailError(f"{args[0]}: exit {run.returncode}: {redact((run.stderr or 'no output').strip())}")
        try:
            return scrub(json.loads(out))
        except ValueError:
            raise RailError(f"{args[0]}: unreadable answer") from None

    def balances(self) -> dict[str, dict]:
        return {"seller": self._run("balance", "--wallet", self.seller), "buyer": self._run("balance", "--wallet", self.buyer)}

    def invoice(self, amount_msat: int) -> Invoice:
        made = self._run("invoice", str(amount_msat), "--wallet", self.seller, timeout=INVOICE_WAIT_S)
        invoice = made.get("invoice")
        if not isinstance(invoice, str):
            raise RailError("the seller's wallet returned no invoice")
        return _checked(invoice, amount_msat, made)

    def pay_invoice(self, inv: Invoice) -> Payment:
        invoice, amount_msat = inv.text, inv.amount_msat
        sent = self._run("pay", invoice, "--wallet", self.buyer, "--max-fee-msat", str(self.max_fee_msat), timeout=PAY_WAIT_S)
        status = str(sent.get("status", ""))
        if status == "failed":
            raise PaymentFailed(f"the buyer's wallet did not pay: status failed")
        if status != "succeeded":
            raise RailError(f"the buyer's wallet did not pay: status {status or 'unknown'}")
        if int(sent.get("amount_msat", amount_msat)) != amount_msat:
            raise RailError(f"the wallet paid {sent['amount_msat']} msat, not {amount_msat}")
        return Payment(amount_msat, inv.payment_hash, status, sent.get("fee_msat"), {"local": True})


def from_env(name: str) -> Rail:
    """The rail ``name`` names (``fake``, ``ucp``, ``lightning`` or ``local``). ``local`` reads ``ARD_WALLET_BUYER`` and
    ``ARD_WALLET_SELLER`` (wallet directories) and ``ARD_PAY_LOCAL`` (the program; default ``ln-pay-local`` on the PATH)."""
    if name in ("fake", "ucp"):  # the ucp rail is the dollar run's simulated payment: nothing is paid on either
        return FakeRail()
    if name == "lightning":
        return LightningRail()
    if name == "local":
        import os
        import shutil

        wallets = {k: os.environ.get(k) for k in ("ARD_WALLET_BUYER", "ARD_WALLET_SELLER")}
        missing = [k for k, v in wallets.items() if not v]
        if missing:
            raise RailError("the local rail needs " + ", ".join(missing))
        program = os.environ.get("ARD_PAY_LOCAL") or shutil.which("ln-pay-local")
        if not program:
            from envhelp import LN_PAY_LOCAL_INSTALL, LN_PAY_LOCAL_PATH

            raise RailError(f"the local rail needs the ln-pay-local program: install it from the demo's folder "
                            f"({folders.shown(LN_PAY_LOCAL_INSTALL)}), "
                            f"and if it is installed already, run {LN_PAY_LOCAL_PATH}; or set ARD_PAY_LOCAL")
        return LocalRail(program, wallets["ARD_WALLET_BUYER"], wallets["ARD_WALLET_SELLER"])  # type: ignore[arg-type]
    raise RailError(f"unknown rail {name!r}")


def _checked(invoice: str, amount_msat: int, raw: dict) -> Invoice:
    stated = invoice_msat(invoice)  # the invoice itself, not the wallet's account of it
    if stated != amount_msat:
        raise RailError(f"the invoice is for {stated} msat, not {amount_msat}: not paying it")
    payment_hash = invoice_hash(invoice)
    if payment_hash is None:
        raise RailError("the invoice's payment hash does not decode: not paying it")
    return Invoice(invoice, amount_msat, payment_hash, raw)


def _find_invoice(doc: Any) -> str | None:
    found = _INVOICE.search(json.dumps(doc))
    return found.group(0) if found else None


class FakeRail(Rail):
    """No money: an invoice of the right amount and a payment that always settles."""

    #: Nothing moves, so no record says Lightning.
    SEALED = "simulated"

    def __init__(self) -> None:
        self.paid: list[int] = []

    def balances(self) -> dict[str, dict]:
        return {"shockley": {"spendable_msat": 0, "fake": True}, "brattain": {"spendable_msat": 0, "fake": True}}

    def invoice(self, amount_msat: int) -> Invoice:
        # a fresh hash each time: capsulectl refuses a payment reference a deal already used
        ref = hashlib.sha256(f"fake:{amount_msat}:".encode() + os.urandom(16)).hexdigest()
        return Invoice(f"fake-invoice:{amount_msat}", amount_msat, ref, {"fake": True})

    def pay_invoice(self, inv: Invoice) -> Payment:
        self.paid.append(inv.amount_msat)
        return Payment(inv.amount_msat, inv.payment_hash, "succeeded", 0, {"fake": True})
