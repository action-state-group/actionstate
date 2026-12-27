# SPDX-License-Identifier: Apache-2.0
"""The buyer's agent's ACP purchase, end to end, for the demo's tools (evidencebook#2053): find the sellers that offer the evidence
extension through their ACP discovery document, search their catalogs, and, once the person approves what the session showed, complete
the session (payment simulated) and check the order and the record it links.

Everything outside this module is injected, as in :mod:`ucp.demo`: ``endpoints`` (seller name to its MCP URL), the buyer's deal
``private`` key, ``card`` (the buyer's card pointer, or None when it cannot be built yet: the purchase then goes on with no card, note
section 5), ``approve`` (asks the person, True only for a yes) and ``terms`` (the seller's signed terms file as read through ARD).
Every sentence it returns says the sellers are demo sellers and the payment is simulated."""
from __future__ import annotations

import json
from dataclasses import dataclass
from typing import Callable
from urllib.parse import urlsplit

import feeds
import wording
from acp import evidence, shopper
from acp import exchange
from ucp import client
from ucp.demo import NOTE

NO_APPROVAL = "You approved this purchase here. ACP carries no signed approval, so the record does not show one."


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
    """A purchase that did not happen, with a plain sentence for the person (``order_unknown``: an order may exist)."""

    def __init__(self, message: str, order_unknown: bool = False):
        super().__init__(message)
        self.order_unknown = order_unknown


class BadTerms(ValueError):
    """The seller's terms file is not a commitment its own key signed."""


def commitment_words(octets: bytes, label: str = "the seller") -> str:
    """The seller's signed commitment (``evidence-commitment/1``, what the demo's evidence link names as its terms) in plain words,
    after its signature is checked as :mod:`ard` checks a listing's: how the seller can be asked for evidence and what it answers. The
    file is long (a stapled checkpoint and History card); these are the members a person can read. ``BadTerms`` when it does not verify."""
    import commitment
    try:
        doc = json.loads(octets)
        commitment.verify(doc)
        answers = doc["answers"]
        items = [*answers.get("subjects", []), *answers.get("derivations", [])]
        what = ", ".join(items) or "nothing"
        gated = "a person approves each answer" if doc.get("human_gated") else "no person approves its answers"
        return (f"{label} (signing key {doc['key_id'][:12]}...), whose signature checks out, answers evidence requests about "
                f"{what} within {wording.commitment_within(doc['answers_within'])} ({wording.COMMITMENT_PROMISE}); {gated}. "
                f"{wording.commitment_signed(doc['issued_at'])}{wording.commitment_items(items)}")
    except Exception as exc:  # noqa: BLE001 - not JSON, not a commitment, or not signed by the key it names
        raise BadTerms(f"the seller's signed terms do not verify ({type(exc).__name__})") from None


class Demo:
    def __init__(self, endpoints: dict[str, str], private, card: Callable[[], dict | None], approve: Callable[[str], bool],
                 terms: Callable[[str], bytes | None], reachable: Callable[[str], bool] = lambda seller: True,
                 read_terms: Callable[[bytes, str], str] = commitment_words):
        self.endpoints, self.private, self._card, self.approve, self._terms = endpoints, private, card, approve, terms
        self._read_terms = read_terms  # the terms file as words, after checking it is signed by the key it names
        self._reachable = reachable  # asked again after the person approves: the seller may have closed while the dialog was open
        self._unknown: set[str] = set()
        self._bought: dict[str, tuple] = {}  # seller -> the last order placed with it, to read again (order_status)

    def _logged(self, step: str, seller: str):
        return exchange.calls(step, seller, client.signed_caller(self.endpoints[seller], self.private),
                              client.signed_ard(self.endpoints[seller], self.private))

    def _origin(self, seller: str) -> str:
        return urlsplit(self.endpoints[seller]).netloc

    # -- reading ------------------------------------------------------------------------------------------------------------

    def sellers(self) -> list[str]:
        """The sellers whose ACP discovery document lists the evidence extension (the others are left out)."""
        out = []
        for name in sorted(self.endpoints):
            try:
                doc = json.loads(self._logged("A2", name)[1](evidence.WELL_KNOWN))
                if any(e.get("name") == evidence.NAME for e in doc["capabilities"]["extensions"]):
                    out.append(name)
            except Exception:  # noqa: BLE001 - a seller with no ACP document, or one that is down, is only left out
                continue
        return out

    def find(self, query: str, labels: dict[str, str] | None = None) -> list[Found]:
        """What each ACP seller's catalog lists for ``query``, cheapest first. ACP has no catalog search of its own: the demo reads the
        catalog tools the seller's endpoint also serves, as the stand-in for a product feed."""
        exchange.new_run("A2")
        calls = {n: self._logged("A2", n)[0] for n in self.sellers()}
        return [Found(o, (labels or {}).get(o.seller, o.seller)) for o in shopper.find(calls, query)]

    # -- buying -------------------------------------------------------------------------------------------------------------

    def _unreachable(self, label: str, exc: BaseException) -> Refused:
        return Refused(f"{label} could not be reached or did not answer ({exc!r}), so nothing was ordered. {NOTE}")

    def buy(self, found: Found, quantity: int) -> Bought:
        """The purchase of ``quantity`` of ``found``: the session is opened and checked first, the person sees the checked terms and
        approves, and only then is it completed. Nothing is completed without a yes."""
        o, seller, label = found.offer, found.offer.seller, found.label
        if not isinstance(quantity, int) or isinstance(quantity, bool) or not 1 <= quantity <= 1000:
            raise Refused("A quantity is a whole number from 1 to 1000.")
        exchange.new_run("A4")
        call, ard_get = self._logged("A4", seller)
        try:
            card = self._card()  # read once: the offer, the session and the record check all hold the same pointer
            opened = shopper.open_session(call, ard_get, self._origin(seller), o, quantity, card, self._terms(seller))
        except shopper.Refused as exc:
            raise Refused(f"{label}'s checkout session is not what you asked for, so nothing was ordered: {exc}. {NOTE}") from None
        except Exception as exc:  # noqa: BLE001 - the seller's endpoint failed before an order was asked for
            raise self._unreachable(label, exc) from None
        s = opened.session
        try:
            words = self._read_terms(opened.terms_text.encode(), label)  # the file the digest named, checked, and what the person is shown
        except BadTerms as exc:
            raise Refused(f"{label}'s terms are not what the session says, so nothing was ordered: {exc}. {NOTE}") from None
        total = o.amount_cents * quantity
        links = "; ".join(l.get("url", "") for l in s.get("links", []) if isinstance(l, dict))
        notes = " ".join(m.get("content", "") for m in s.get("messages", []) if isinstance(m, dict))
        extra = ("" if opened.profile is not None else f" Its evidence profile could not be read ({opened.profile_problem}), so the record "
                 "will not be tied to the seller.")
        if self.approve(f"Buy {quantity} x {o.title} from {label} for {feeds.dollars(total)}? Its signed terms (SHA-256 "
                        f"{s['evidence_link']['terms']['digest'][:12]}...) say: {words}"
                        f"{' (links: ' + links + ')' if links else ''}.{' ' + notes if notes else ''}{extra} {NOTE}") is not True:
            raise Refused("Not approved, so the session was not completed and nothing was ordered.")
        if not self._reachable(seller):
            raise Refused(f"{label}'s window is not running, so nothing was ordered. Start it, search again, then order. {NOTE}")
        try:
            p = shopper.complete(call, opened, o, quantity)
        except shopper.OrderUnknown as exc:
            self._unknown.add(seller)
            raise Refused(f"An order with {label} may have been placed, and it cannot be taken back here: {exc}. Check with {label} "
                          f"before ordering again. {NOTE}", order_unknown=True) from None
        except shopper.Refused as exc:
            raise Refused(f"{label}'s checkout session is not what you approved, so nothing was ordered: {exc}. {NOTE}") from None
        except Exception as exc:  # noqa: BLE001
            raise self._unreachable(label, exc) from None
        try:
            check = shopper.check_order(call, ard_get, self._origin(seller), opened, p)
        except Exception as exc:  # noqa: BLE001 - the order exists; its check could not be made
            check = shopper.OrderCheck(unchecked=f"{type(exc).__name__}: {exc}"[:200])
        head = f"Ordered {quantity} x {o.title} from {label} for {feeds.dollars(p.total_cents)} (order {p.order_id})."
        if check.ok:
            tie = (f" The seller's signing key is in its evidence profile." if check.unattributed is None else
                   f" The record could not be tied to the seller ({check.unattributed}).")
            lines = (head, f"The session and the order carry our evidence link (deal {p.deal_id}), and the signed record it links "
                           f"matches this purchase.{tie} The seller's endpoint keeps that record at /records/{p.deal_id}.json, readable "
                           f"only with your key; the seller's window tells its owner that the order was placed. {NO_APPROVAL} {NOTE}")
        elif check.unchecked:
            lines = (head, f"The order was placed, but its linked record could not be checked ({check.unchecked}). Ask about the order "
                           f"again in a moment. {NO_APPROVAL} {NOTE}")
        else:
            lines = (head, "The order or the record it links does NOT match this purchase: " + "; ".join(check.problems)
                     + f". {NO_APPROVAL} {NOTE}")
        self._bought[seller] = (opened, p, label)
        return Bought(p, check, lines)

    def order_status(self, seller: str) -> tuple[str, ...]:
        """The last order placed with ``seller``, read again: ACP has no API for reading an order, so this re-reads the checkout session
        (a demo-only read; a real seller sends order events), and the record, and says whether the seller delivered (simulated)."""
        lost = (f"An order with {seller} may have been placed: its answer was lost, so I cannot read it. Check with {seller} "
                f"before ordering again. {NOTE}",) if seller in self._unknown else ()
        if seller not in self._bought and lost:
            raise Refused(lost[0])
        if seller not in self._bought:
            raise Refused(f"This window has no order with {seller} since it was opened. An order placed before a restart cannot "
                          f"be read here. {NOTE}")
        opened, p, label = self._bought[seller]
        if not self._reachable(seller):
            return (*lost, self._unchecked(label, p.order_id, "its window is not running"))
        exchange.new_run("A5")
        call, ard_get = self._logged("A5", seller)
        try:
            check = shopper.check_order(call, ard_get, self._origin(seller), opened, p)
        except Exception as exc:  # noqa: BLE001
            check = shopper.OrderCheck(unchecked=f"{type(exc).__name__}: {exc}"[:200])
        if check.unchecked:
            return (*lost, self._unchecked(label, p.order_id, check.unchecked))
        if not check.ok:
            return (*lost, f"Order {p.order_id} from {label} does NOT match this purchase: " + "; ".join(check.problems)
                    + f". Check with {label} before ordering again. {NOTE}")
        state = (f"{label} marked order {p.order_id} as delivered. The delivery is simulated: nothing was shipped." if check.delivered
                 else f"{label} has not marked order {p.order_id} as delivered yet.")
        tie = f" The record could not be tied to the seller ({check.unattributed})." if check.unattributed else ""
        return (*lost, f"{state} The session and the signed record it links still match this purchase (deal {p.deal_id}).{tie} {NOTE}")

    @staticmethod
    def _unchecked(label: str, order_id: str, why: str) -> str:
        return (f"Order {order_id} from {label} could not be checked just now ({why}), so I can't say whether it was delivered or still "
                f"matches. Try again when {label}'s window is open. {NOTE}")
