# SPDX-License-Identifier: Apache-2.0
"""Scenario B's two authorizations (evidencebook#1818; design note §3.2 step 5a, §3.3 step 3a), each a record of a party's
own node book:

- the seller's owner seals the offer-terms file's digest before the first deal under it (:func:`seal_terms`); standing
  approval and per-buyer terms count only under that digest (:func:`sealed_digest`);
- the buyer signs a yes that the order is within the mandate its person sealed, for one amount it asks for or is ready to
  accept, never a no (Sherlock2, 2026-12-15, evidencebook#1818 issuecomment-7739995283). It travels to the seller as an
  Evidence Bundle of that one record, disclosed (:func:`mandate_yes`), and the seller checks the bundle, the buyer's key,
  the order and the amount (:func:`check_mandate`). The seller learns that yes, never the buyer's amounts."""
from __future__ import annotations

import json
from pathlib import Path

import goose_node as gn
import offer_terms as ot
import party as pt

TERMS_SEALED = "ard.offer_terms_sealed"
MANDATE_YES = "ard.mandate_yes"
#: A payment the buyer sent, in its own node book: what its 7-day limit has left (:func:`committed`).
PAID = "ard.paid"


def seal_terms(seller: pt.Party, terms: ot.OfferTerms) -> dict:
    """Seal the terms file's digest in the seller's node book, once per digest (a second call finds the record)."""
    return seller.note(TERMS_SEALED, {"seller": terms.seller, "digest": terms.digest}, once="digest")


def sealed_digest(seller: pt.Party, terms: ot.OfferTerms) -> str | None:
    """``terms.digest`` when the seller's book holds its seal, else None: a file edited since it was sealed approves
    nothing (its bytes, so its digest, changed)."""
    found = any(r["statement"].get("digest") == terms.digest for r in seller.notes(TERMS_SEALED))
    return terms.digest if found else None


#: The window of the person's 7-day limit, in seconds.
WEEK_S = 7 * 86400


def mandate_covers(per_order_msat: int | None, amount_msat: int, weekly_msat: int | None = None,
                   committed_msat: int = 0) -> bool:
    """Whether the person's sealed limits cover ``amount_msat``: the per-order limit, and, when they set one, what is
    left of the 7-day limit after ``committed_msat`` (:func:`committed`). No per-order limit set covers nothing: the
    buyer then asks for nothing off the listing."""
    if per_order_msat is None or not 0 < amount_msat <= per_order_msat:
        return False
    return weekly_msat is None or committed_msat + amount_msat <= weekly_msat


def committed(buyer: pt.Party, now: float | None = None) -> int:
    """What the buyer paid in the last 7 days: each payment it sent, noted in its own node book when it sent it
    (:func:`note_paid`). A yes then covers only what is left of the person's 7-day limit (Sherlock2 on #1920, Buzz
    a40f1faf). An offer asked for and never paid commits
    nothing. A payment whose time cannot be read counts."""
    import calendar
    import time

    now = time.time() if now is None else now
    total = 0
    for n in buyer.notes(PAID):
        at = n.get("committed_at", "")
        try:
            if at and now - calendar.timegm(time.strptime(at[:19], "%Y-%m-%dT%H:%M:%S")) > WEEK_S:
                continue
        except ValueError:
            pass
        if n.get("statement", {}).get("currency", "msat") != ("msat" if pt.CURRENCY == "BTC" else "USD"):
            continue  # the other run's payments are in another unit
        amount = n.get("statement", {}).get("amount_msat")
        total += amount if isinstance(amount, int) else 0
    return total


def note_paid(buyer: pt.Party, deal_id: str, amount_msat: int) -> None:
    """Note in the buyer's node book that it sent ``amount_msat`` for ``deal_id``, once per deal (:func:`committed`)."""
    buyer.note(PAID, {"deal_id": deal_id, "amount_msat": amount_msat, **({"currency": "USD"} if pt.CURRENCY != "BTC" else {})},
               once="deal_id")


def mandate_yes(buyer: pt.Party, order: str, seller_key: str, amount_msat: int, per_order_msat: int | None,
                out: Path, weekly_msat: int | None = None) -> Path | None:
    """The buyer's signed yes for ``order`` at ``amount_msat`` to ``seller_key``, as a disclosed Evidence Bundle at
    ``out``; None when the mandate does not cover the amount, per order or, with ``weekly_msat``, over 7 days with what
    the buyer already paid in them. No "no" is ever signed or sent: the caller then counters lower or declines without
    naming the mandate."""
    if not mandate_covers(per_order_msat, amount_msat, weekly_msat,
                          committed(buyer) if weekly_msat is not None else 0):
        return None
    record = buyer.note(MANDATE_YES, {"order": order, "to": seller_key, "amount_msat": amount_msat})
    buyer.node.bundle(gn.NODE_BOOK, record["record_id"], str(out), disclose=True)
    return out


def check_mandate(seller: pt.Party, bundle: Path, buyer_key: str, order: str, amount_msat: int) -> str:
    """Check a buyer's mandate yes; returns "" when it covers this order at this amount, else why not. It must verify,
    prove exactly one disclosed ``ard.mandate_yes`` record, signed by ``buyer_key``, for ``order``, addressed to this
    seller, at exactly ``amount_msat``."""
    report = seller.verify(bundle, report_on_fail=True)
    if report.get("verdict") != "VALID":
        return "the buyer's mandate yes did not verify"
    data = json.loads(Path(bundle).read_text())
    shown = [(cid, d["agent_input"]) for cid, d in data.get("disclosures", {}).items()
             if d.get("agent_input", {}).get("record_type") == MANDATE_YES]
    if len(shown) != 1:
        return "the bundle does not show exactly one mandate yes"
    cid, record = shown[0]
    signer = next((r.get("key_id") for r in data.get("records", []) if r.get("capsule_id") == cid), None)
    if signer != buyer_key:
        return "the mandate yes is not signed by the buyer's key"
    said = record.get("statement", {})
    if said.get("order") != order or said.get("to") != seller.key_id:
        return "the mandate yes is for another order or seller"
    if said.get("amount_msat") != amount_msat:
        return "the mandate yes is for another amount"
    return ""
