# SPDX-License-Identifier: Apache-2.0
"""The buyer's agent's UCP purchase, end to end, for the demo's tools (evidencebook#2011): read each demo seller's UCP profile
through its signed endpoint, search every seller's own catalog, and, once the person approves, open the seller's checkout with our
evidence link, sign the AP2 mandate, place the order (payment simulated) and check the order and the record it links.

Everything outside this module is injected, so the held shared files need only a few lines: ``endpoints`` (seller name to its MCP
URL), the buyer's deal ``private`` key (signs each request), ``card`` (the buyer's card pointer), ``approve`` (asks the person, answers
True only for a yes) and ``terms_digest`` (the digest of a seller's signed commitment as the buyer read it through ARD). Every
sentence it returns says the sellers are demo sellers and the payment is simulated."""
from __future__ import annotations

import hashlib
import json
from dataclasses import dataclass
from typing import Callable

import feeds
from ucp import ap2, client, exchange, profile, shopper

NOTE = "These are demo sellers, and the payment is simulated: no money moves."


def terms_digest_of(octets: bytes) -> str:
    """What the buyer holds the seller's linked terms to: the SHA-256 of its signed commitment as the seller serves it."""
    return hashlib.sha256(octets).hexdigest()


@dataclass(frozen=True)
class Found:
    offer: shopper.Offer
    label: str


@dataclass(frozen=True)
class Bought:
    purchase: shopper.Purchase
    order: shopper.OrderCheck
    lines: tuple[str, ...]


class Refused(Exception):
    """A purchase that did not happen, with a plain sentence for the person. ``order_unknown``: the request to place the order
    was sent and its answer was lost or not what was agreed, so an order may exist and the offer must not be bought again."""

    def __init__(self, message: str, order_unknown: bool = False):
        super().__init__(message)
        self.order_unknown = order_unknown


class Demo:
    def __init__(self, endpoints: dict[str, str], private, card: Callable[[], dict], approve: Callable[[str], bool],
                 terms_digest: Callable[[str], str | None], reachable: Callable[[str], bool] = lambda seller: True):
        self.endpoints, self.private, self._card, self.approve, self._terms = endpoints, private, card, approve, terms_digest
        self._reachable = reachable  # asked again after the person approves: the seller may have closed while the dialog was open
        self._platform = shopper.Platform(ap2.new_key(), "buyer-platform")  # this window's platform key, never stored
        self._profiles: dict[str, dict] = {}
        self._unknown: set[str] = set()  # sellers with whom an order may have been placed whose answer was lost
        self._bought: dict[str, tuple] = {}  # seller -> the last order placed with it, to read again (order_status)

    # -- reading ------------------------------------------------------------------------------------------------------------

    def _logged(self, step: str, seller: str):
        """The seller's ``call`` and ``ard_get``, signed under the buyer's deal key, each exchange logged (:mod:`ucp.exchange`)."""
        return exchange.calls(step, seller, client.signed_caller(self.endpoints[seller], self.private),
                              client.signed_ard(self.endpoints[seller], self.private))

    def _profile(self, seller: str) -> dict:
        if seller not in self._profiles:
            text = self._logged("U2", seller)[1](profile.WELL_KNOWN)
            self._profiles[seller] = json.loads(text)
        return self._profiles[seller]

    def sellers(self) -> list[str]:
        """The sellers whose UCP profile lists catalog search and the AP2 keys a purchase needs (the others are left out)."""
        out = []
        for name in sorted(self.endpoints):
            try:
                p = self._profile(name)
                shopper.endpoint_of(p)
                if p.get("keys") and profile.has_capability(p, "dev.ucp.common.payment.ap2_mandate"):
                    out.append(name)
            except Exception:  # noqa: BLE001 - a seller with no UCP profile, or one that is down, is only left out
                continue
        return out

    def find(self, query: str, labels: dict[str, str] | None = None) -> list[Found]:
        """What each UCP seller's own catalog lists for ``query``, cheapest first, with the seller's own prices."""
        exchange.new_run("U2")
        calls = {n: self._logged("U2", n)[0] for n in self.sellers()}
        return [Found(o, (labels or {}).get(o.seller, o.seller)) for o in shopper.find(calls, query)]

    # -- buying -------------------------------------------------------------------------------------------------------------

    def buy_agreed(self, seller: str, label: str, product_id: str, agreed_cents: int, code: str, deal_id: str,
                   terms: str = "") -> Bought:
        """One unit of ``product_id`` at the price the person's negotiation with ``seller`` agreed (``agreed_cents``, under ``deal_id``),
        ordered through the seller's checkout with the seller's single-use ``code`` (design note 3.1): the order is placed only at
        exactly that total. ``terms`` is the other agreed terms in words, shown to the person with the price. The offer's list price is read from the seller's own catalog, never taken from the negotiation."""
        try:
            exchange.new_run("U2")
            call = self._logged("U2", seller)[0]
            listed = shopper.lookup(seller, call, [product_id])
        except Exception as exc:  # noqa: BLE001 - the seller's endpoint failed before an order was asked for
            raise Refused(f"{label} could not be reached or did not answer ({exc!r}), so nothing was ordered. {NOTE}") from None
        if len(listed) != 1 or listed[0].product_id != product_id:
            raise Refused(f"{label}'s catalog does not list {product_id!r}, so nothing was ordered. {NOTE}")
        return self.buy(Found(listed[0], label), 1, shopper.Agreement(code, deal_id), agreed_cents, terms)

    def buy(self, found: Found, quantity: int, agreement: shopper.Agreement | None = None, agreed_cents: int | None = None,
            terms: str = "") -> Bought:
        """The purchase of ``quantity`` of ``found`` after the person approves it. Nothing is signed or placed without a yes. With an
        ``agreement`` (a price negotiated first) the total is ``agreed_cents`` and no other."""
        o, seller = found.offer, found.offer.seller
        if not isinstance(quantity, int) or isinstance(quantity, bool) or not 1 <= quantity <= 1000:
            raise Refused("A quantity is a whole number from 1 to 1000.")
        digest = self._terms(seller)
        if digest is None:
            raise Refused(f"{found.label}'s signed terms were not read through ARD, so there is nothing to link this order to.")
        total = o.amount_cents * quantity if agreement is None else agreed_cents
        listed = o.amount_cents * quantity
        cost = feeds.dollars(total) if agreement is None else (f"{feeds.dollars(total)}, the price you agreed" + (f" (listed at {feeds.dollars(listed)})" if total != listed else ""))
        agreed_terms = f" Agreed terms: {terms}." if terms else ""
        if self.approve(f"Buy {quantity} x {o.title} from {found.label} for {cost}?{agreed_terms} {NOTE}") is not True:
            raise Refused("Not approved, so no mandate was signed and nothing was ordered.")
        if not self._reachable(seller):
            raise Refused(f"{found.label}'s window is not running, so nothing was ordered. Start it, search again, then order. {NOTE}")
        exchange.new_run("U4")
        call, ard_get = self._logged("U4", seller)
        keys = self._profile(seller)["keys"]
        card = self._card()  # read once: the checkout, the mandate and the order check all hold the same pointer
        unaddressed = ""
        if not str(card.get("uri", "")).startswith("https://"):  # no public address: no pointer, never a made-up one
            card, unaddressed = None, " Your History card has no public https address, so the order carries no pointer to it."
        try:
            p = shopper.buy(call, o, quantity, card, total, digest, self._platform, keys, approved=True, agreement=agreement,
                             read=ard_get)
        except shopper.OrderUnknown as exc:
            self._unknown.add(seller)  # an order may exist with this seller: a later question is answered with that, not "none"
            raise Refused(f"An order with {found.label} may have been placed, and it cannot be taken back here: {exc}. Check with "
                          f"{found.label} before ordering again. {NOTE}", order_unknown=True) from None
        except shopper.CodeRefused as exc:
            raise Refused(f"{shopper.CODE_WORDS[exc.code].format(seller=found.label)} {NOTE}") from None
        except shopper.CheckoutRefused as exc:
            raise Refused(f"{found.label}'s checkout is not what you agreed to, so nothing was ordered: {exc}. {NOTE}") from None
        except Exception as exc:  # noqa: BLE001 - the seller's endpoint failed before an order was asked for
            raise Refused(f"{found.label} could not be reached or did not answer ({exc!r}), so nothing was ordered. {NOTE}") from None
        try:
            check = shopper.check_order(call, ard_get, p, o, quantity, card, keys, agreement)
        except Exception as exc:  # noqa: BLE001 - the order exists; its check could not be made
            check = shopper.OrderCheck(p.order_id, (f"the order could not be checked ({exc!r})",), unchecked=f"{type(exc).__name__}: {exc}"[:200])
        head = (f"Ordered {quantity} x {o.title} from {found.label} for {feeds.dollars(p.total_cents)} (order {p.order_id})." if agreement is None else
                f"Ordered {quantity} x {o.title} from {found.label} at the price you agreed, {feeds.dollars(p.total_cents)}"
                + (f" (listed at {feeds.dollars(listed)})" if p.total_cents != listed else "") + f". Order {p.order_id}.")
        if check.ok:
            both = " and names the checkout mandate your agent signed after you approved" if p.mandates else ""
            lines = (head, f"The order carries our evidence link (deal {p.deal_id}), and the signed record it links matches this "
                           f"purchase{both}. The seller's endpoint keeps that record at /records/{p.deal_id}.json, readable only with "
                           f"your key; the seller's window normally tells its owner that the order was placed.{unaddressed} {NOTE}")
        elif check.unchecked:  # nothing was found wrong: the check could not be made, so the seller is not accused
            lines = (head, f"The order was placed, but its linked record could not be checked ({check.unchecked}). Ask about the order "
                           f"again in a moment. {NOTE}")
        else:
            lines = (head, "The order or the record it links does NOT match this purchase: " + "; ".join(check.problems) + f". {NOTE}")
        self._bought[seller] = (p, o, quantity, card, keys, agreement, found.label)  # the order the person may ask about again
        return Bought(p, check, lines)

    def order_status(self, seller: str) -> tuple[str, ...]:
        """The last order placed with ``seller`` read again through ``get_order`` and held to what was bought, said in plain words: not
        delivered yet, or delivered by the seller (simulated), and whether the order and the record it links still match."""
        lost = (f"An order with {seller} may have been placed: its answer was lost, so I cannot read it. Check with {seller} "
                f"before ordering again. {NOTE}",) if seller in self._unknown else ()
        if seller not in self._bought and lost:
            raise Refused(lost[0])
        if seller not in self._bought:
            raise Refused(f"This window has no order with {seller} since it was opened. An order placed before a restart cannot "
                          f"be read here. {NOTE}")
        p, o, quantity, card, keys, agreement, label = self._bought[seller]
        if not self._reachable(seller):
            return (*lost, self._unchecked(label, p.order_id, "its window is not running"))
        exchange.new_run("U5")
        call, ard_get = self._logged("U5", seller)
        try:
            check = shopper.check_order(call, ard_get, p, o, quantity, card, keys, agreement)
        except Exception as exc:  # noqa: BLE001 - whatever the seller does, the order could not be read
            check = shopper.OrderCheck(p.order_id, (str(exc),), unchecked=f"{type(exc).__name__}: {exc}"[:200])
        if check.unchecked:
            return (*lost, self._unchecked(label, p.order_id, check.unchecked))
        if not check.ok:
            return (*lost, f"Order {p.order_id} from {label} does NOT match this purchase: " + "; ".join(check.problems)
                    + f". Check with {label} before ordering again. {NOTE}")
        state = (f"{label} marked order {p.order_id} as delivered. The delivery is simulated: nothing was shipped." if check.delivered
                 else f"{label} has not marked order {p.order_id} as delivered yet.")
        return (*lost, f"{state} The order and the signed record it links still match this purchase (deal {p.deal_id}). {NOTE}")

    @staticmethod
    def _unchecked(label: str, order_id: str, why: str) -> str:
        return (f"Order {order_id} from {label} could not be checked just now ({why}), so I can't say whether it was delivered or still "
                f"matches. Try again when {label}'s window is open. {NOTE}")
