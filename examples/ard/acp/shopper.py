# SPDX-License-Identifier: Apache-2.0
"""The buyer's side of an ACP purchase: what the note's section 5 and 4 ask the buyer's agent to check, with the seller's
endpoint reached through two injected calls (``call(tool, args)`` for the session tools and ``ard_get(path)`` for the seller's pages,
both signed under the buyer's deal key). Nothing here asks the person: :mod:`acp.demo` does, between :func:`open_session` and
:func:`complete`."""
from __future__ import annotations

import hashlib
import json
import re
import uuid
from dataclasses import dataclass
from typing import Callable

from acp import evidence
from ucp import shopper as ucp_shopper

Call = Callable[[str, dict], dict]
FIXED = ("profile", "deal_id", "terms")  # fixed from the first response the session can be completed from (note section 5)


class Refused(Exception):
    """The seller's answer is not one the buyer will buy on; nothing was ordered."""


class OrderUnknown(Refused):
    """The request to complete was sent and its answer was lost or not what was agreed: an order may exist."""


@dataclass(frozen=True)
class Opened:
    session: dict  # the first response the session can be completed from, as the buyer will present it
    profile_url: str
    profile: dict | None  # the profile as fetched when the session named it; None when it could not be fetched or did not check
    profile_problem: str | None  # why there is none
    card: dict | None  # the buyer's card pointer, when the seller echoed it
    terms_text: str  # the terms file as checked


@dataclass(frozen=True)
class Purchase:
    session_id: str
    order_id: str
    deal_id: str
    total_cents: int


@dataclass(frozen=True)
class OrderCheck:
    problems: tuple[str, ...] = ()
    unattributed: str | None = None  # the record's key is not attributed to the seller (profile unreadable, key not listed)
    unchecked: str | None = None  # the check could not be made: nothing is found wrong
    delivered: bool = False

    @property
    def ok(self) -> bool:
        return not self.problems and self.unchecked is None


def _said(got) -> Refused | None:
    if isinstance(got, dict) and "id" not in got and isinstance(got.get("message"), str):
        return Refused(got["message"])
    return None


def _check_declaration(s: dict) -> None:
    exts = (s.get("capabilities") or {}).get("extensions")
    if not isinstance(exts, list) or evidence.declaration() not in exts:
        raise Refused("the session does not declare the evidence extension with its four extends paths")


def _check_member(s: dict) -> dict:
    link = s.get("evidence_link")
    if not isinstance(link, dict):
        raise Refused("the session carries no evidence_link")
    try:
        evidence.check_member(link)  # the extension's own schema: the profile, the deal id, the terms reference, a card echo
    except evidence.ProfileError as exc:
        raise Refused(f"the session's {exc}") from None
    if "deal_id" not in link or "terms" not in link:  # the schema lets a session that cannot be completed yet omit them; this one is ready
        raise Refused("the evidence_link of a session ready for payment names no deal id or no terms reference")
    return link


def _check_session(s, offer, quantity: int) -> dict:
    if not isinstance(s, dict) or not isinstance(s.get("id"), str) or not s["id"]:
        raise Refused("the answer is not a checkout session")
    if s.get("status") != "ready_for_payment":
        raise Refused(f"the session is {s.get('status')!r}, not ready for payment")
    lines = s.get("line_items")
    if (str(s.get("currency")).lower() != "usd" or not isinstance(lines, list) or len(lines) != 1
            or (lines[0].get("item") or {}).get("id") != offer.variant_id or lines[0].get("quantity") != quantity):
        raise Refused("the session's line is not what was asked for")
    total = next((t.get("amount") for t in s.get("totals", []) if t.get("type") == "total"), None)
    if total != offer.amount_cents * quantity:
        raise Refused(f"the session totals {total} cents, not the listed price")
    _check_declaration(s)
    return _check_member(s)


def fetch_profile(ard_get: Callable[[str], str], url: str, origin: str) -> dict:
    """The profile at ``url``, which must be on the seller's own origin (the session named it: note section 4), or ProfileError."""
    try:
        parts = evidence._parse(url)
    except ValueError:
        raise evidence.ProfileError("the session's profile address is not an address") from None
    if parts.netloc != origin:
        raise evidence.ProfileError(f"the profile is at {parts.netloc}, not on the seller's origin {origin}")
    try:
        doc = json.loads(ard_get(parts.path))
    except Exception as exc:  # noqa: BLE001 - not fetched or not JSON: the records stay unattributed
        raise evidence.ProfileError(f"the profile could not be fetched ({type(exc).__name__})") from None
    return evidence.check_profile(doc, url)


def open_session(call: Call, ard_get: Callable[[str], str], origin: str, offer, quantity: int, card: dict | None,
                 terms_doc: bytes | None) -> Opened:
    """Create the session, check what the seller answers, read the profile it names and offer the card (note sections 4, 5)."""
    got = call("acp_create_checkout_session", {"checkout_session": {
        "line_items": [{"id": offer.variant_id} for _ in range(quantity)], "currency": "usd",  # ACP's item has no quantity: repeat it
        "capabilities": {"extensions": [evidence.NAME]}}})
    if (said := _said(got)) is not None:
        raise said
    s = got
    link = _check_session(s, offer, quantity)
    first = {k: link[k] for k in FIXED}
    try:
        profile = fetch_profile(ard_get, link["profile"], origin)
        problem = None
        if profile["config"]["sealed_terms"] != link["terms"]:
            raise Refused("the session's terms are not the seller's sealed terms in its evidence profile")
    except evidence.ProfileError as exc:
        profile, problem = None, str(exc)  # unattributed, and the standing terms not checked against sealed_terms
    if terms_doc is None:
        raise Refused("the seller's signed terms were not read through ARD, so there is nothing to show you or to check")
    if hashlib.sha256(terms_doc).hexdigest() != link["terms"]["digest"]:
        raise Refused("the seller's terms file is not the one the session's terms reference names")
    used = None
    if card is not None and profile is not None and card["form"] in profile["config"].get("card_forms", []):
        got = call("acp_update_checkout_session", {"id": s["id"], "update": {"evidence_link": {"buyer_card": card}}})
        if (said := _said(got)) is not None:
            raise said
        if got.get("id") != s["id"]:
            raise Refused("the update answered another session")
        s = got
        link = _check_session(s, offer, quantity)
        if {k: link[k] for k in FIXED} != first:
            raise Refused("the session changed its profile, deal id or terms after it could be completed")
        if "buyer_card" in link:
            if link["buyer_card"] != card:
                raise Refused("the seller echoed another buyer card than the one offered")
            used = card
    return Opened(s, link["profile"], profile, problem, used, terms_doc.decode("utf-8", "replace"))


def complete(call: Call, opened: Opened, offer, quantity: int) -> Purchase:
    """Complete the session (payment simulated) and check the completed session carries what was presented (note section 5)."""
    s, link = opened.session, opened.session["evidence_link"]
    args = {"id": s["id"], "complete": {"payment_data": {"handler_id": "simulated", "instrument": {
        "type": "simulated", "credential": {"type": "simulated", "token": "simulated-" + uuid.uuid4().hex}}}},
            "idempotency_key": str(uuid.uuid4())}
    try:
        got = call("acp_complete_checkout_session", args)
    except Exception as exc:  # noqa: BLE001 - the request went out and its answer did not come back
        raise OrderUnknown(f"the answer to completing the session was lost ({type(exc).__name__})") from None
    if (said := _said(got)) is not None:
        raise said
    try:
        done = _check_completed(got, opened.session)
    except Refused as exc:
        raise OrderUnknown(f"the completed session is not what was presented: {exc}") from None
    return Purchase(s["id"], done["order"]["id"], link["deal_id"], offer.amount_cents * quantity)


def _check_completed(got: dict, presented: dict) -> dict:
    if not isinstance(got, dict) or got.get("id") != presented["id"] or got.get("status") != "completed":
        raise Refused("it is not the completed session")
    if got.get("evidence_link") != presented["evidence_link"]:
        raise Refused("its evidence_link is not the one presented")
    if str(got.get("currency")).lower() != "usd" or got.get("capabilities") != presented.get("capabilities"):
        raise Refused("its currency or its declared capabilities are not the ones presented")
    order = got.get("order")
    if (not isinstance(order, dict) or order.get("checkout_session_id") != presented["id"]
            or order.get("evidence_link") != {"deal_id": presented["evidence_link"]["deal_id"]}
            or not isinstance(order.get("id"), str)):
        raise Refused("its order does not name this session and deal")
    if got.get("totals") != presented.get("totals") or got.get("line_items") != presented.get("line_items"):
        raise Refused("its lines or totals changed")
    return got


def check_order(call: Call, ard_get: Callable[[str], str], origin: str, opened: Opened, purchase: Purchase) -> OrderCheck:
    """Read the session again (ACP has no read-order API: the demo-only read of RUNBOOK-ACP.md), then the seller's record, and hold both
    to what was presented. The profile is fetched again from the same URL when the record is read (note section 4)."""
    problems: list[str] = []
    try:
        got = call("acp_get_checkout_session", {"id": purchase.session_id})
        done = _check_completed(got, opened.session)
    except Refused as exc:
        return OrderCheck((f"the session read again: {exc}",))
    except Exception as exc:  # noqa: BLE001 - could not be read
        return OrderCheck(unchecked=f"{type(exc).__name__}: {exc}"[:200])
    if done["order"]["id"] != purchase.order_id:
        problems.append("the order is not the one placed")
    events = [e for f in done["order"].get("fulfillments", []) for e in f.get("events", [])]
    delivered = any(e.get("type") == "delivered" for e in events)
    try:
        text = ard_get(f"/records/{purchase.deal_id}.json")
    except Exception as exc:  # noqa: BLE001 - the record could not be read
        return OrderCheck(tuple(problems), unchecked=f"{type(exc).__name__}: {exc}"[:200], delivered=delivered)
    try:
        doc = json.loads(text)
        record = doc["record"]
        if not isinstance(record, dict):
            raise TypeError
    except (ValueError, KeyError, TypeError):
        return OrderCheck((*problems, "the record is not a signed record"), delivered=delivered)
    link, card = opened.session["evidence_link"], opened.card
    sess = opened.session
    want = {"type": "demo-order-record", "deal_id": purchase.deal_id, "order_id": purchase.order_id, "checkout_id": sess["id"],
            "currency": "USD", "total": purchase.total_cents,
            "line_items": [{"item": li["item"]["id"], "quantity": li["quantity"], "unit_price": li["item"]["unit_amount"]}
                           for li in sess["line_items"]],
            "terms_digest": link["terms"]["digest"]}
    if card is not None:
        want["buyer_card_digest"] = card["digest"]
    if record != want:
        diff = sorted(k for k in set(record) | set(want) if record.get(k) != want.get(k))
        problems.append("the record differs from this purchase in " + ", ".join(diff))
    unattributed = None
    try:
        fresh = fetch_profile(ard_get, opened.profile_url, origin)  # again, from the same URL, whatever the first copy held
        evidence.verify(record, doc.get("signature"), fresh)
    except evidence.KeyNotListed as exc:
        unattributed = str(exc)
    except evidence.BadSignature as exc:
        problems.append(str(exc))
    except evidence.ProfileError as exc:
        unattributed = str(exc)
    return OrderCheck(tuple(problems), unattributed=unattributed, delivered=delivered)


# the catalog side is the UCP shopper's: ACP has no catalog search, so the demo reads the catalog tools the endpoint also serves
search = ucp_shopper.search
Offer = ucp_shopper.Offer
find = ucp_shopper.find
