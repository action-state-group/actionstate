# SPDX-License-Identifier: Apache-2.0
"""The buyer's agent reading a seller's UCP profile and catalog.

``call(tool, arguments)`` is the transport: it returns the tool's ``structuredContent`` (what the MCP binding answers).
The agent searches by what the person asked for, and the price it shows is the seller's own variant price from the
catalog answer, never one it was told."""
from __future__ import annotations

import base64
import datetime
import datetime
import hashlib
import json
import re
import uuid
from dataclasses import dataclass
from typing import Callable
from urllib.parse import urlsplit

from agent_action_capsule.canonical import compute_capsule_id, json_digest
from agent_action_capsule.producer_envelope import AUTHORED, verify_record_signature

from ucp import ap2
from ucp.ap2 import b64u_decode
from ucp.capsules import CARD_FORM, EVIDENCE_VERSION, body, cite, typed
from ucp.catalog import VERSION
from ucp import profile as prof

AGENT_PROFILE = "https://buyer.demo.test/profiles/shopping-agent.json"  # the buyer's agent's profile, a demo address
Call = Callable[[str, dict], dict]


class CatalogRefused(Exception):
    """The seller's catalog answered something the buyer will not use."""


@dataclass(frozen=True)
class Offer:
    seller: str
    product_id: str
    variant_id: str
    title: str
    amount_cents: int  # US dollars, in cents
    currency: str


def _meta() -> dict:
    return {"ucp-agent": {"profile": AGENT_PROFILE}}


def _offers(seller: str, products) -> list[Offer]:
    if not isinstance(products, list):
        raise CatalogRefused("the answer has no products list")
    out = []
    for p in products:
        try:
            v = p["variants"][0]
            price = v["price"]
            if price["currency"] != "USD" or type(price["amount"]) is not int or price["amount"] <= 0:
                raise CatalogRefused(f"{seller}: a price that is not a positive amount in US dollars")
            out.append(Offer(seller, p["id"], v["id"], p["title"], price["amount"], "USD"))
        except (KeyError, IndexError, TypeError):
            raise CatalogRefused(f"{seller}: a product without an id, a title and a variant price") from None
    return out


MAX_PAGES = 10


def search(seller: str, call: Call, query: str) -> list[Offer]:
    """What ``seller``'s own catalog lists for ``query``, with its own prices, over all its pages (the cheapest offer may
    sit on a later one)."""
    out: list[Offer] = []
    cursor = None
    for _ in range(MAX_PAGES):
        cat = {"query": query, **({"pagination": {"cursor": cursor}} if cursor else {})}
        got = call("search_catalog", {"meta": _meta(), "catalog": cat})
        out += _offers(seller, got.get("products"))
        page = got.get("pagination") or {}
        if not page.get("has_next_page"):
            return out
        cursor = page.get("cursor")
        if not isinstance(cursor, str) or not cursor:  # the spec: a cursor MUST come with has_next_page; without it the list is cut off
            raise CatalogRefused(f"{seller}: more results but no cursor to read them")
    raise CatalogRefused(f"{seller}: more than {MAX_PAGES} pages of results")


def lookup(seller: str, call: Call, ids: list[str]) -> list[Offer]:
    return _offers(seller, call("lookup_catalog", {"meta": _meta(), "catalog": {"ids": ids}}).get("products"))


def get_product(seller: str, call: Call, ident: str) -> Offer | None:
    got = call("get_product", {"meta": _meta(), "catalog": {"id": ident}})
    return _offers(seller, [got["product"]])[0] if "product" in got else None


def find(sellers: dict[str, Call], query: str) -> list[Offer]:
    """Search every seller (``name -> call``), cheapest first. A seller whose catalog fails is left out, not guessed."""
    found: list[Offer] = []
    for name, call in sellers.items():
        try:
            found += search(name, call, query)
        except Exception:  # noqa: BLE001 - whatever this seller's failure is, it is this seller's only
            continue  # an answer it will not use, an endpoint that is down or slow: that seller only
    return sorted(found, key=lambda o: (o.amount_cents, o.seller))


def endpoint_of(profile: dict) -> str:
    """The MCP endpoint a seller's profile names, after checking it lists the catalog search capability."""
    if not prof.has_capability(profile, "dev.ucp.shopping.catalog.search"):
        raise CatalogRefused("the profile does not list catalog search")
    return prof.mcp_endpoint(profile)


# -- checkout (evidencebook#2011 part 2) ----------------------------------------------------------------------------------

EVIDENCE = "org.agentactioncapsule.shopping.evidence_link"
HANDLER_ID = "simulated"


class NotApproved(Exception):
    """The person did not approve this purchase: no mandate is signed, and the checkout is cancelled."""


class CheckoutRefused(Exception):
    """The seller's checkout is not what the buyer agreed to; nothing was paid (the checkout is cancelled when it can be)."""


class OrderUnknown(CheckoutRefused):
    """The request to place the order was sent and the answer is missing or not what was agreed: an order MAY have been placed
    (it cannot be cancelled), so the person is told to check with the seller before ordering again."""


@dataclass(frozen=True)
class Purchase:
    seller: str
    checkout_id: str
    order_id: str
    total_cents: int
    deal_id: str
    terms_digest: str
    #: the digests of the checkout mandate and the payment mandate the order was placed on (None: placed without mandates)
    mandates: tuple[str, str] | None = None
    #: the id of the one line of the completed checkout: the order's line and its delivery event must name this one
    line_id: str = ""
    #: the JSON digest of the completed checkout as answered: what the seller's deal capsule must commit to
    completed_digest: str = ""
    #: the JSON digest of the checkout mandate the order was placed on (None: placed without one)
    mandate_reference: str | None = None
    #: the record keys (hex) the seller's profile named when the order was placed
    record_keys: frozenset = frozenset()
    #: the public origin its records are named under
    origin: str = ""


#: Why a record or a profile of another shape is refused, however valid another reader may find it (actionstate#2175).
KIT = "this demo buys only from sellers made with this kit"
TIME = "%Y-%m-%dT%H:%M:%SZ"
HOST = re.compile(r"[a-z0-9-]+(\.[a-z0-9-]+)*")
#: The top-level members of a checkout answer as this kit writes it.
CHECKOUT_MEMBERS = {"ucp", "id", "status", "currency", "line_items", "totals", "links", "discounts", "order", "messages", "ap2"}


def _strict(text: str):
    """``text`` as JSON, refusing a member named twice: the reader refuses it, and ``json.loads`` would keep the last."""
    def members(pairs):
        if len({k for k, _ in pairs}) != len(pairs):
            raise ValueError("a JSON object names a member twice")
        return dict(pairs)

    def constant(name):
        raise ValueError(f"{name} is not JSON")
    value = json.loads(text, object_pairs_hook=members, parse_constant=constant)
    json.dumps(value, ensure_ascii=False).encode("utf-8")  # a lone surrogate is no Unicode text: UnicodeEncodeError
    return value


def _record_jwk(k: dict) -> str:
    """The key in hex, when ``k`` is member for member what :meth:`ucp.capsules.Signer.jwk` writes for a 32-byte key."""
    raw = b64u_decode(k["x"])
    x = base64.urlsafe_b64encode(raw).rstrip(b"=").decode("ascii")
    if len(raw) != 32 or k != {"kid": k["kid"], "kty": "OKP", "crv": "Ed25519", "x": x, "use": "sig", "alg": "EdDSA"}:
        raise ValueError(f"record_kids does not name an Ed25519 record key: {KIT}")
    return raw.hex()


def _profile_of(read: Callable[[str], str]) -> tuple[dict, str, str, list[dict]]:
    """``(sealed_terms, record key in hex, public origin, AP2 keys: none or one)`` from one read of the seller's UCP profile, held to the one shape a
    seller made with this kit serves: one evidence link entry whose ``config`` is exactly ``record_kids`` (one name),
    ``card_forms`` and ``sealed_terms``; ``keys`` are that record key and at most the AP2 key, each written as this kit
    writes it; the public origin is ``https`` on the host of the profile's own endpoint."""
    doc = _strict(read(prof.WELL_KNOWN))
    entries = doc["ucp"]["capabilities"][EVIDENCE]
    config = entries[0].get("config") if isinstance(entries, list) and len(entries) == 1 else None
    kids = config.get("record_kids") if isinstance(config, dict) else None
    if not (isinstance(config, dict) and set(config) == {"record_kids", "card_forms", "sealed_terms"} and config["card_forms"] == [CARD_FORM]
            and isinstance(kids, list) and len(kids) == 1 and isinstance(kids[0], str) and kids[0]):
        raise ValueError(f"the seller's profile config is not one record key, the card form and the standing terms: {KIT}")
    keys = doc["keys"]
    if not (isinstance(keys, list) and all(isinstance(k, dict) and isinstance(k.get("kid"), str) for k in keys)
            and 1 <= len(keys) <= 2 and len({k["kid"] for k in keys}) == len(keys)):
        raise ValueError(f"the seller's profile keys are not the record key and at most the AP2 key: {KIT}")
    record = [k for k in keys if k["kid"] == kids[0]]
    if len(record) != 1:
        raise ValueError(f"record_kids does not name exactly one key: {KIT}")
    if any(k != ap2.jwk(ap2.public_of(k), k["kid"]) for k in keys if k["kid"] != kids[0]):
        raise ValueError(f"the seller's other key is not an AP2 key as this kit writes it: {KIT}")
    u = urlsplit(endpoint_of(doc))
    host = u.netloc
    if not HOST.fullmatch(u.hostname or "") or host != u.hostname + (f":{u.port}" if u.port else ""):
        raise ValueError(f"the seller's endpoint does not name a plain host: {KIT}")
    return config["sealed_terms"], _record_jwk(record[0]), f"https://{host}", [k for k in keys if k["kid"] != kids[0]]


def _link(ref, origin: str, name: str) -> bool:
    """Whether ``ref`` is exactly the link to the record ``name`` under ``origin``. Its digest is not trusted: the record
    served must recompute to it."""
    return (isinstance(ref, dict) and isinstance(ref.get("digest"), str) and bool(HEX64.fullmatch(ref["digest"]))
            and ref == {"type": "agent-action-capsule", "digest_alg": "SHA-256", "digest": ref["digest"],
                        "uri": f"{origin}/records/{name}.json"})


def _record(read: Callable[[str], str], ref: dict, record_keys: frozenset, seller: str, what: str, action_id: str, effect: dict,
            references: list[dict] | None = None) -> dict:
    """The capsule ``ref`` names, read by the path of its ``https`` URI: its id recomputes to the reference's digest, a
    record key the profile named signed it, and it is member for member the record this purchase makes (only the time is the
    seller's own, written as this kit writes it). ``what`` says what a different record fails to be."""
    capsule = _strict(read(urlsplit(ref["uri"]).path))
    if not isinstance(capsule, dict) or compute_capsule_id(capsule) != ref["digest"] or capsule.get("capsule_id") != ref["digest"]:
        raise ValueError("the record served is not the one the reference names")
    if verify_record_signature(capsule)[0] != AUTHORED or capsule.get("key_id") not in record_keys:
        raise ValueError("the record is not signed by a record key the seller publishes")
    at = capsule.get("timestamp")
    want = body(seller, action_id, effect, references, at)
    got = {k: v for k, v in capsule.items() if k not in ("capsule_id", "signature", "key_id")}
    try:
        timed = datetime.datetime.strptime(at, TIME).strftime(TIME) == at
    except (TypeError, ValueError):
        timed = False
    if not timed or json_digest(got) != json_digest(want):  # by digest: true is not 1
        differs = sorted(k for k in {*got, *want} if got.get(k) != want.get(k))
        raise ValueError(f"{what} (differs in {', '.join(differs) or 'the time'}): {KIT}")
    return capsule


def _standing_terms(c, terms_digest: str, seller: str, read: Callable[[str], str]) -> tuple[str, frozenset, str, list[dict]]:
    """``(terms capsule id, record keys, public origin, AP2 keys)``, once the checkout ``c`` links exactly the terms capsule the seller's
    profile names as its standing terms and that capsule commits to the signed commitment the buyer read (``terms_digest``,
    the SHA-256 of its octets); :class:`CheckoutRefused` otherwise. The purchase's records are held to these keys and this
    origin, whatever the profile says later."""
    link = c.get(EVIDENCE) if isinstance(c, dict) else None
    terms = link.get("terms") if isinstance(link, dict) else None
    if not isinstance(terms, dict):
        raise CheckoutRefused("the evidence link names no terms capsule")
    try:
        sealed, key, origin, ap2_keys = _profile_of(read)
        path = f"/commitments/{seller}.json"
        digest = terms.get("digest")
        if not (sealed == terms == {"type": "agent-action-capsule", "digest_alg": "SHA-256", "digest": digest,
                                    "uri": f"{origin}/records/terms-standing.json", "document_uri": origin + path}
                and isinstance(digest, str) and HEX64.fullmatch(digest)):
            raise CheckoutRefused(f"the terms the checkout links are not the standing terms the seller's profile names: {KIT}")
        octets = read(path)
        if hashlib.sha256(octets.encode()).hexdigest() != terms_digest:
            raise CheckoutRefused("the terms the checkout links are not the signed terms the buyer read")
        keys = frozenset({key})
        _record(read, terms, keys, seller, "the standing terms capsule does not commit to the signed terms the buyer read",
                "terms-standing", {"type": "commerce.terms", "response_digest": json_digest(_strict(octets))})
    except CheckoutRefused:
        raise
    except Exception as exc:  # noqa: BLE001 - unreadable or not the record: nothing is paid on it
        raise CheckoutRefused(f"the checkout's terms record could not be checked: {exc}") from None
    return digest, keys, origin, ap2_keys


def _total(c: dict, agreed_price: bool = False) -> int:
    """The checkout's total in cents: exactly one ``subtotal`` and one ``total``, integers, and equal (the demo has no tax or fees).
    With an agreed price (``agreed_price``) the one other entry allowed is a ``discount`` of the difference, a negative amount."""
    totals = c.get("totals")
    if not isinstance(totals, list) or not all(isinstance(t, dict) for t in totals):
        raise CheckoutRefused("the checkout states no totals")
    kinds = [t.get("type") for t in totals]
    if sorted(kinds) not in (["subtotal", "total"], ["discount", "subtotal", "total"] if agreed_price else None):
        raise CheckoutRefused("the checkout's totals are not exactly one subtotal and one total")
    amounts = {t["type"]: t.get("amount") for t in totals}
    if any(type(a) is not int for a in amounts.values()) or any(a <= 0 for k, a in amounts.items() if k != "discount") \
            or amounts.get("discount", -1) >= 0:
        raise CheckoutRefused("the checkout's totals are not whole cents (positive, and a discount below zero)")
    if amounts["subtotal"] + amounts.get("discount", 0) != amounts["total"]:
        raise CheckoutRefused("the checkout's total differs from its subtotal less its discount (no tax or fee was agreed)")
    return amounts["total"]


HEX64 = re.compile(r"[0-9a-f]{64}")


#: What the seller's refusal of the price code says to the person, whole sentences (Sherlock on #2030 part 2, Buzz b4d17fcf): the
#: code was refused and the checkout did not change; a used code may mean the first use placed an order.
CODE_WORDS = {"discount_code_used": "Nothing new was ordered: the code for your agreed price with {seller} was already used, so you may "
                                    "already have this order. Check with {seller} before ordering again.",
              "discount_code_invalid": "Nothing was ordered: {seller} does not recognize the code for your agreed price.",
              "discount_code_not_applicable": "Nothing was ordered: the code for your agreed price with {seller} is for another buyer, "
                                              "item or quantity."}


class CodeRefused(CheckoutRefused):
    """The seller refused the code for the agreed price (``code`` is its message code, a key of ``CODE_WORDS``)."""

    def __init__(self, code: str):
        super().__init__(code)
        self.code = code


def _said(c: dict) -> CheckoutRefused:
    """The seller's refusal or message as an exception: a refused price code is a ``CodeRefused``, any other message says the seller's
    own text."""
    codes = [m.get("code") for m in c.get("messages") or [] if isinstance(m, dict)]
    if len(codes) == 1 and codes[0] in CODE_WORDS:
        return CodeRefused(codes[0])
    said = [str(m.get("content") or m.get("code") or "a message with no text") for m in c.get("messages") or [] if isinstance(m, dict)]
    return CheckoutRefused("the seller said: " + "; ".join(said) if said else "the seller's answer was not a success")


def _verify(c, offer: Offer, quantity: int, card: dict, agreed_total_cents: int, terms_digest: str,
            agreement: "Agreement | None" = None) -> tuple[int, dict]:
    """What the buyer holds a checkout answer to, both when it opens and when it completes: it is a success, in US dollars, one
    line of the agreed item, quantity and unit price, the agreed total, and our card echoed as sent with the terms the buyer read.
    With an ``agreement`` (a price negotiated before the checkout) the line is still the list price, the total is the agreed total
    through exactly the code the seller issued, and the deal id is the agreement's."""
    if not isinstance(c, dict):
        raise CheckoutRefused("the seller's answer is not a checkout")
    if type(agreed_total_cents) is not int or agreed_total_cents <= 0:
        raise CheckoutRefused("the agreed total is not a whole number of cents above 0")
    if (c.get("ucp") or {}).get("status") != "success" or c.get("messages"):
        raise _said(c)
    if "expires_at" in c and _past(c["expires_at"]):
        raise CheckoutRefused("the checkout has expired, so nothing is paid on it")
    if set(c) - CHECKOUT_MEMBERS - {EVIDENCE}:  # a reader tells a checkout from an order by members it has
        raise CheckoutRefused(f"the checkout has a member this kit does not write: {KIT}")
    if c.get("currency") != "USD":
        raise CheckoutRefused(f"the checkout is in {c.get('currency')!r}, not US dollars")
    lines = c.get("line_items")
    if not (isinstance(lines, list) and len(lines) == 1 and isinstance(lines[0], dict) and isinstance(lines[0].get("item"), dict)):
        raise CheckoutRefused("the checkout does not have exactly one line")
    li = lines[0]
    if (li["item"].get("id") not in (offer.product_id, offer.variant_id) or type(li.get("quantity")) is not int
            or li["quantity"] != quantity or type(li["item"].get("price")) is not int or li["item"]["price"] != offer.amount_cents):
        raise CheckoutRefused("the checkout's line is not the item, quantity and unit price agreed")
    want = offer.amount_cents * quantity
    lt = li.get("totals")
    if not (isinstance(lt, list) and len(lt) == 2 and all(isinstance(t, dict) for t in lt)
            and [(t.get("type"), type(t.get("amount")) is int and t.get("amount")) for t in lt]
            == [("subtotal", want), ("total", want)]):
        raise CheckoutRefused("the line's own totals are not unit price times quantity, in whole cents")
    total = _total(c, agreement is not None)
    if total != agreed_total_cents or (agreement is None and total != offer.amount_cents * quantity):
        raise CheckoutRefused(f"the checkout total {total} differs from the agreed {agreed_total_cents} cents")
    if agreement is not None:
        sub = next(t["amount"] for t in c["totals"] if t["type"] == "subtotal")
        if sub != want:
            raise CheckoutRefused("the checkout's subtotal is not the list price times the quantity")
        cut = want - agreed_total_cents
        if not _discount_applied(c, agreement.code, cut):
            raise CheckoutRefused("the checkout does not show exactly the agreed-price code applied, for the agreed difference")
        shown = [t["amount"] for t in c["totals"] if t["type"] == "discount"]
        if shown != ([-cut] if cut else []):
            raise CheckoutRefused("the checkout's discount line is not the agreed difference")
    # what the seller declares it did: exactly the capabilities this purchase used (a reader holds the records to them)
    capabilities = {"dev.ucp.shopping.checkout": [{"version": VERSION}], EVIDENCE: [{"version": EVIDENCE_VERSION}]}
    if "discounts" in c:
        capabilities["dev.ucp.shopping.discount"] = [{"version": VERSION, "extends": "dev.ucp.shopping.checkout"}]
    if "ap2" in c:
        capabilities["dev.ucp.common.payment.ap2_mandate"] = [{"version": VERSION}]
    if c["ucp"].get("capabilities") != capabilities:
        raise CheckoutRefused(f"the checkout does not declare exactly the capabilities it used: {KIT}")
    link = c.get(EVIDENCE)
    if isinstance(link, dict) and set(link) - {"deal_id", "terms", "buyer_card"}:
        raise CheckoutRefused(f"the evidence link has a member this kit does not write: {KIT}")
    if not isinstance(link, dict) or ("buyer_card" in link) != (card is not None) or link.get("buyer_card") != card:
        raise CheckoutRefused("the seller did not echo our evidence card as sent")
    terms = link.get("terms")
    deal = link.get("deal_id")
    if not isinstance(deal, str) or not 0 < len(deal) <= 128 or not isinstance(terms, dict) or terms.get("digest_alg") != "SHA-256" \
            or not isinstance(terms.get("digest"), str) or not HEX64.fullmatch(terms["digest"]):
        raise CheckoutRefused("the evidence link names no deal id, or no SHA-256 terms digest")
    if terms["digest"] != terms_digest:
        raise CheckoutRefused("the terms the checkout links are not the signed terms the buyer read")
    if agreement is not None and deal != agreement.deal_id:
        raise CheckoutRefused("the checkout's deal id is not the agreement's")
    if agreement is None and deal != "deal-" + str(c.get("id"))[4:]:
        raise CheckoutRefused(f"the checkout's deal id is not this checkout's: {KIT}")
    return total, link


def _authorised(c: dict, profile_keys: list[dict], merchant_keys: list[dict] | None) -> None:
    """A checkout that carries an authorisation, or is to be signed for, carries exactly the one this kit writes, under the AP2
    key of the profile the records are held to (and one the caller trusts, when it names keys)."""
    keys = [k for k in profile_keys if merchant_keys is None or k in merchant_keys]
    a = c.get("ap2")
    if not (len(keys) == 1 and isinstance(a, dict) and set(a) == {"merchant_authorization"} and isinstance(a["merchant_authorization"], str)
            and a["merchant_authorization"].startswith(ap2._header(kid=keys[0]["kid"]) + "..")):  # one member, under the one header
        raise CheckoutRefused(f"the seller's authorisation of this checkout is not the one its profile's key writes: {KIT}")
    try:
        ap2.verify_merchant_authorization(c, keys)
    except ap2.Ap2Error as exc:
        raise CheckoutRefused(f"the seller's authorisation of this checkout does not verify: {exc}") from None


def _past(at) -> bool:
    """Whether ``at`` is no later than now; a value that is no time counts as past."""
    try:
        when = datetime.datetime.fromisoformat(at)
        return when <= datetime.datetime.now(datetime.timezone.utc)
    except (TypeError, ValueError):  # not a string, not a time, or a time with no zone
        return True


def _discount_applied(c: dict, code: str, cut: int) -> bool:
    """Whether ``c.discounts`` is exactly the agreed code, applied once, for ``cut`` cents (a whole number, title a string)."""
    d = c.get("discounts") if isinstance(c, dict) else None
    ap = d.get("applied") if isinstance(d, dict) else None
    return (isinstance(d, dict) and d.get("codes") == [code] and isinstance(ap, list) and len(ap) == 1 and isinstance(ap[0], dict)
            and ap[0].get("code") == code and type(ap[0].get("amount")) is int and ap[0]["amount"] == cut
            and isinstance(ap[0].get("title"), str))


@dataclass(frozen=True)
class Agreement:
    """A price agreed in a negotiation before the checkout (design note 3.1): the seller's single-use ``code`` and the agreed deal's
    id. The checkout is accepted only at the agreed total, through this code, under this deal id."""
    code: str
    deal_id: str


@dataclass(frozen=True)
class Platform:
    """The buyer's agent platform signing key for AP2 mandates (demo: made per run; its public key rides in ``meta``)."""
    key: object
    kid: str

    @property
    def jwk(self) -> dict:
        return ap2.jwk(self.key.public_key(), self.kid)


def buy(call: Call, offer: Offer, quantity: int, card: dict | None, agreed_total_cents: int, terms_digest: str,
        platform: Platform | None = None, merchant_keys: list[dict] | None = None, approved: bool = False,
        agreement: Agreement | None = None, read: Callable[[str], str] | None = None) -> Purchase:
    """Create the seller's checkout for ``quantity`` of ``offer`` carrying our evidence link (``card``: the buyer's card
    pointer, or None for a card with no public address), check what the seller answers against what was agreed (:func:`_verify`), and only then place the order (payment is
    simulated). ``terms_digest`` is the digest of the signed terms the buyer read through ARD.

    Refused, with the checkout cancelled when it can be, whenever the seller's answer differs from the agreement, before the order
    and again on the completed checkout (its id, order and total)."""
    if platform is not None and not merchant_keys:
        raise CheckoutRefused("an AP2 purchase needs the seller's published keys")
    if type(agreed_total_cents) is not int or agreed_total_cents <= 0:  # before anything is sent: a single-use code is not spent on it
        raise CheckoutRefused("the agreed total is not a whole number of cents above 0")
    if card is not None and not (set(card) == {"form", "digest_alg", "digest", "expected_pin", "uri"} and card["form"] == CARD_FORM
                                 and card["digest_alg"] == "SHA-256" and HEX64.fullmatch(str(card["digest"]))
                                 and HEX64.fullmatch(str(card["expected_pin"])) and str(card["uri"]).startswith("https://")
                                 and HOST.fullmatch(urlsplit(card["uri"]).hostname or "")):
        raise CheckoutRefused(f"our History card pointer is not a {CARD_FORM} at a public https address: nothing is sent")
    meta = _meta()
    if platform is not None:
        meta["ucp-agent"]["keys"] = [platform.jwk]
    if card is None:  # no member to send: the records are asked for by the capability alone
        meta["ucp-agent"]["capabilities"] = [EVIDENCE]
    co = {"currency": "USD", "line_items": [{"item": {"id": offer.product_id}, "quantity": quantity}], **({} if card is None else {EVIDENCE: {"buyer_card": dict(card)}})}
    if agreement is not None:
        co["discounts"] = {"codes": [agreement.code]}
        meta["idempotency-key"] = str(uuid.uuid4())  # a retry of this request spends the code once
    c = call("create_checkout", {"meta": meta, "checkout": co})
    meta.pop("idempotency-key", None)
    cid = c.get("id") if isinstance(c, dict) else None
    try:
        if not cid or not isinstance(cid, str) or c.get("status") != "ready_for_complete":
            raise CheckoutRefused(f"{offer.seller} did not open a checkout ready to complete")
        terms_id, record_keys, origin, ap2_keys = _standing_terms(c, terms_digest, offer.seller, read)
        total, link = _verify(c, offer, quantity, card, agreed_total_cents, terms_id, agreement)
        pay = {"payment": {"instruments": [{"id": "instr_1", "handler_id": HANDLER_ID, "type": "simulated", "selected": True}]}}
        mandates = None
        if platform is not None or "ap2" in c:
            _authorised(c, ap2_keys, merchant_keys)
        if platform is not None:
            if approved is not True:  # a mandate is the person's approval in a signature: none is made without it
                raise NotApproved("the purchase was not approved")
            checkout_mandate = ap2.sign_mandate(c, platform.key, platform.kid)
            payment_mandate = ap2.sign_payment_mandate(c, checkout_mandate, "instr_1", platform.key, platform.kid)
            pay["ap2"] = {"checkout_mandate": checkout_mandate}
            pay["payment"]["instruments"][0]["credential"] = {"type": "token", "token": payment_mandate}
            mandates = (ap2.digest(checkout_mandate), ap2.digest(payment_mandate))
        try:
            done = call("complete_checkout", {"meta": {**meta, "idempotency-key": str(uuid.uuid4())}, "id": cid, "checkout": pay})
        except Exception as exc:  # noqa: BLE001 - sent, no answer: the order may exist
            raise OrderUnknown(f"the request to place the order got no usable answer ({exc!r})") from None
        try:
            order = done.get("order") if isinstance(done, dict) else None
            if not isinstance(done, dict) or done.get("id") != cid or done.get("status") != "completed" or not isinstance(order, dict) \
                    or not isinstance(order.get("id"), str) or not order["id"] or order.get("checkout_id") != cid:
                raise CheckoutRefused("the order was not placed for this checkout")
            done_total, done_link = _verify(done, offer, quantity, card, agreed_total_cents, terms_id, agreement)
            if platform is not None or "ap2" in done:
                _authorised(done, ap2_keys, merchant_keys)
            if done_link != link:
                raise CheckoutRefused("the completed checkout's evidence link is not the one the buyer checked")
            completed_digest = json_digest(done)  # an order exists: a digest that cannot be computed is an unknown order
            mandate_reference = None if mandates is None else json_digest(pay["ap2"]["checkout_mandate"])
        except OrderUnknown:
            raise
        except (CheckoutRefused, KeyError, TypeError, AttributeError, ValueError) as exc:
            raise OrderUnknown(f"the seller's answer to placing the order is not what was agreed ({exc})") from None
        return Purchase(offer.seller, cid, order["id"], done_total, link["deal_id"], link["terms"]["digest"], mandates,
                        done["line_items"][0].get("id", ""), completed_digest,
                        mandate_reference, record_keys, origin)
    except (CheckoutRefused, NotApproved, KeyError, TypeError, AttributeError, ValueError) as exc:
        if isinstance(cid, str):
            try:
                call("cancel_checkout", {"meta": {**meta, "idempotency-key": str(uuid.uuid4())}, "id": cid})
            except Exception:  # noqa: BLE001 - the refusal is what is reported; a cancel that fails changes nothing paid
                pass
        if isinstance(exc, (CheckoutRefused, NotApproved)):
            raise
        raise CheckoutRefused(f"the seller's answer is not a checkout the buyer can read: {exc!r}") from None


# -- the order and its linked record (evidencebook#2011 part 4) ----------------------------------------------------------------


@dataclass(frozen=True)
class OrderCheck:
    """What the buyer found when it read the order and the record the order links: ``problems`` is empty only when the order is
    the purchase, and the record it links is the one the seller signed for this deal, order, total, terms and card."""
    order_id: str
    problems: tuple[str, ...]
    #: the order shows the seller's delivery event (simulated), and it is for the bought line and quantity
    delivered: bool = False
    #: why the order could not be checked at all (a call to the seller failed or was answered with an error that says nothing about the order): nobody is accused
    unchecked: str = ""

    @property
    def ok(self) -> bool:
        return not self.problems


_RFC3339 = re.compile(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)")


def _message_codes(answer: dict) -> list:
    """The codes of an answer's messages, whatever shape the messages have (a seller's malformed ``messages`` yields none)."""
    msgs = answer.get("messages")
    return [m.get("code") for m in msgs if isinstance(m, dict)] if isinstance(msgs, list) else []


def _real_time(text: str) -> bool:
    """An RFC 3339 date-time that is a real moment (a calendar date that exists)."""
    if not _RFC3339.fullmatch(text):
        return False
    try:
        datetime.datetime.fromisoformat(text.replace("Z", "+00:00"))
    except ValueError:
        return False
    return True


def _delivery_event_ok(events, line: dict, quantity: int) -> bool:
    """One ``delivered`` fulfillment event (UCP's append-only log) that names the bought line and its whole quantity."""
    if not (isinstance(events, list) and len(events) == 1 and isinstance(events[0], dict)):
        return False
    e = events[0]
    return (set(e) == {"id", "occurred_at", "type", "line_items", "tracking_number", "carrier", "description"} and e["type"] == "delivered"
            and isinstance(e["id"], str) and e["id"] and isinstance(e["occurred_at"], str) and _real_time(e["occurred_at"])
            and e["line_items"] == [{"id": line.get("id"), "quantity": quantity}] and type(e["line_items"][0]["quantity"]) is int
            and all(isinstance(e[k], str) and e[k] for k in ("tracking_number", "carrier", "description")))


def _strict_eq(a, b) -> bool:
    """Equal, and for an integer, an int (not a bool or a float that equals it)."""
    return a == b and type(a) is type(b)


class Unreadable(Exception):
    """The seller could not be reached or answered with an error that says nothing about the order."""


class _Skipped(Exception):
    """A check that could not be made because the seller did not answer it: the other checks go on."""


def check_order(call: Call, ard_get: Callable[[str], str], purchase: Purchase, offer: Offer, quantity: int, card: dict,
                merchant_keys: list[dict], agreement: Agreement | None = None) -> OrderCheck:
    """``get_order`` for ``purchase``, then the record it links (read through ``ard_get`` at the path the order names), each held to
    what was bought. Findings are returned, never raised: a swapped or altered record or an answer that is no order is a finding. A
    call that gets no answer (the seller cannot be reached, or answers with an error that is not "not found") is not: nothing is known
    then, so ``OrderCheck.unchecked`` says why, and what was already found wrong stands."""
    found: list[str] = []
    delivered, unavailable = False, ""

    def reach(fn, *args):
        """A call to the seller: when it cannot be made or is answered with an error that is not the seller saying "not found", nothing
        is known about the order (:class:`Unreadable`); what the seller answers is read afterwards, and a wrong answer is a finding."""
        try:
            return fn(*args)
        except Exception as exc:  # noqa: BLE001 - the transport, the endpoint or the page failed: no answer
            raise Unreadable(f"{type(exc).__name__}: {exc}"[:200]) from None
    try:
        order = reach(call, "get_order", {"meta": _meta(), "id": purchase.order_id})
        if (order.get("ucp") or {}).get("status") not in ("success", "error"):
            return OrderCheck(purchase.order_id, ("the seller's answer is neither a success nor an error",))
        if (order.get("ucp") or {}).get("status") != "success":
            codes = _message_codes(order)
            if "not_found" in codes:  # only the seller saying it has no such order is a finding; any other error is no answer
                return OrderCheck(purchase.order_id, ("the seller has no such order",))
            raise Unreadable(f"the seller answered with an error ({codes or order.get('ucp')})")
        if not purchase.line_id or not any(isinstance(x, dict) and x.get("id") == purchase.line_id for x in order.get("line_items") or []):
            found.append("the order's line is not the one of the checkout that was completed")
        if order.get("id") != purchase.order_id or order.get("checkout_id") != purchase.checkout_id:
            found.append("the order is not the one placed for this checkout")
        if not isinstance(order.get("permalink_url"), str) or not order["permalink_url"] or not isinstance(order.get("fulfillment"), dict):
            found.append("the order lacks its permalink_url or fulfillment")
        if order.get("currency") != "USD" or _total(order, agreement is not None) != purchase.total_cents:
            found.append("the order's currency or total differs from the purchase")
        if agreement is not None:
            cut = offer.amount_cents * quantity - purchase.total_cents
            try:
                co = reach(call, "get_checkout", {"meta": _meta(), "id": purchase.checkout_id})
            except Unreadable as exc:  # no answer to this one: the other checks go on
                unavailable, co = str(exc), None
            if isinstance(co, dict) and (co.get("ucp") or {}).get("status") == "error":  # no answer: the other checks go on
                unavailable = f"the seller answered the checkout with an error ({_message_codes(co)})"
                co = None
            try:
                if co is None:
                    raise _Skipped()  # the checkout is held to what buy() held it to (item, quantity, totals, the code and its discount, the deal), completed
                _verify(co, offer, quantity, card, purchase.total_cents, purchase.terms_digest, agreement)
                done = co.get("order")
                if co.get("id") != purchase.checkout_id or co.get("status") != "completed" or not isinstance(done, dict) \
                        or done.get("id") != purchase.order_id or done.get("checkout_id") != purchase.checkout_id:
                    raise CheckoutRefused("it is not the completed checkout of this order")
                if purchase.line_id and [x.get("id") for x in co.get("line_items") or [] if isinstance(x, dict)] != [purchase.line_id]:
                    raise CheckoutRefused("its line is not the one of the checkout that was completed")
                if json_digest(co) != purchase.completed_digest:
                    raise CheckoutRefused("it is not the answer the order was placed with, which the deal record commits to")
            except _Skipped:
                pass
            except (CheckoutRefused, KeyError, TypeError, AttributeError, ValueError) as exc:
                found.append(f"the checkout was not placed under the agreed price's code, for the agreed difference, under this deal: {exc}")
            shown = {t.get("type"): t.get("amount") for t in order.get("totals", []) if isinstance(t, dict)}
            if purchase.deal_id != agreement.deal_id or shown.get("subtotal") != offer.amount_cents * quantity \
                    or shown.get("discount", 0) != -cut or type(shown.get("total")) is not int:
                found.append("the order's totals or deal are not the agreed price's")
        lines = order.get("line_items")
        li = lines[0] if isinstance(lines, list) and len(lines) == 1 and isinstance(lines[0], dict) else {}
        q, item = li.get("quantity"), li.get("item")
        line_total = offer.amount_cents * quantity if agreement is not None else purchase.total_cents  # a line keeps its list price
        ful = order.get("fulfillment")
        events = ful.get("events") if isinstance(ful, dict) else None
        delivered = isinstance(ful, dict) and "events" in ful  # not delivered yet: no fulfilled quantity, no event; delivered: both, and they agree
        if isinstance(ful, dict) and (set(ful) - {"events"} or (delivered and not _delivery_event_ok(events, li, quantity))):
            found.append("the order's delivery is not one delivered event for the line and quantity bought")
            delivered = False
        if not (isinstance(q, dict) and isinstance(item, dict) and item.get("id") in (offer.product_id, offer.variant_id)
                and isinstance(li.get("id"), str) and li["id"] and li.get("status") == ("fulfilled" if delivered else "processing")
                and set(q) == {"original", "total", "fulfilled"} and _strict_eq(q["original"], quantity)
                and _strict_eq(q["total"], quantity) and _strict_eq(q["fulfilled"], quantity if delivered else 0)
                and _strict_eq(item.get("price"), offer.amount_cents)
                and li.get("totals") == [{"type": "subtotal", "amount": line_total}, {"type": "total", "amount": line_total}]
                and all(type(t.get("amount")) is int for t in li.get("totals", []))):
            found.append("the order's lines are not the item, quantity, unit price and total bought")
        link = order.get(EVIDENCE)
        deal_id = purchase.deal_id
        shown = events if delivered else []
        if not isinstance(link, dict) or set(link) != ({"deal_id", "deal", "records"} if shown else {"deal_id", "deal"}) \
                or link["deal_id"] != deal_id:
            return OrderCheck(purchase.order_id, (*found, "the order links no record of this deal and delivery"))
        if not _link(link["deal"], purchase.origin, deal_id):
            return OrderCheck(purchase.order_id, (*found, "the order's deal reference is not a capsule link to this deal's record"))
        try:
            refs = [("agent-action-capsule", purchase.terms_digest), ("ucp.checkout", purchase.completed_digest)]
            if purchase.mandate_reference is not None:
                refs.append(("ap2.checkout_mandate", purchase.mandate_reference))
            deal = _record(lambda path: reach(ard_get, path), link["deal"], purchase.record_keys, purchase.seller,
                           "the deal capsule does not commit to this purchase's checkout, terms and mandate", deal_id,
                           {"type": "commerce.deal", "external_ref": deal_id, "response_digest": purchase.completed_digest},
                           [typed(kind, digest) for kind, digest in refs])
            if shown:
                name, event = f"{deal_id}-{shown[0]['id']}", shown[0]
                records = link["records"]
                if not (isinstance(records, list) and len(records) == 1 and set(records[0]) == {"target", "record"}
                        and records[0]["target"] == {"kind": "fulfillment_event", "id": event["id"]}
                        and _link(records[0]["record"], purchase.origin, name)):
                    raise ValueError("the order does not link one record of its delivery")
                _record(lambda path: reach(ard_get, path), records[0]["record"], purchase.record_keys, purchase.seller,
                        "the delivery record is not this order's delivery", name,
                        {"type": "commerce.order_entry", "external_ref": deal_id, "response_digest": json_digest(event)},
                        [cite(deal)])
        except (ValueError, KeyError, TypeError) as exc:
            found.append(str(exc))
    except Unreadable as exc:  # no answer: nobody is accused, and what was already found wrong stands
        if found:
            return OrderCheck(purchase.order_id, tuple(found))
        return OrderCheck(purchase.order_id, (f"the seller's answer could not be read: {exc}",), unchecked=str(exc))
    except Exception as exc:  # noqa: BLE001 - the seller answered something that is no order or record: that is a finding
        found.append(f"the seller's answer cannot be read as an order and record: {exc!r}")
        return OrderCheck(purchase.order_id, tuple(found))
    if unavailable and not found:
        return OrderCheck(purchase.order_id, (unavailable,), unchecked=unavailable)
    return OrderCheck(purchase.order_id, tuple(found), delivered and not found)
