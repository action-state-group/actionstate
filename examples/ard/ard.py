# SPDX-License-Identifier: Apache-2.0
"""The demo's ARD entries and the buyer's lookup through a registry (ARD v0.91).

Each seller's own ``/.well-known/ard.json`` holds one entry (§4.2: ``identifier``, ``displayName``,
``type``, ``url``) whose discovery identifier is ``urn:air:<publisher>:print:<name>`` with a ``.test``
publisher domain, and whose ``trustManifest.identity`` names that domain (§4.5.1). Its
``trustManifest.attestations`` carries the commitment pointer the carrier spec defines
(agent-action-capsule ``spec/bindings/evidence-commitment-carriers-v0.md`` §5.1: the commitment's
profile, URI, media type and digest), and the offer sits in ``x-demo-offer``, a member of this demo
only. The buyer searches a registry (§5.3.2), treats each result only as a pointer, fetches the
seller's own entry from its origin, compares the two, checks that the identity names the publisher,
and fetches and verifies the commitment itself (§4: V0 to V4)."""
from __future__ import annotations

import hashlib
import json
import urllib.request
from typing import Any, Callable

import commitment as cm
from ucp import exchange

PROFILE = "evidence-commitment/1"
WELL_KNOWN = "/.well-known/ard.json"
#: The path of a seller's UCP business profile (ucp/profile.py), read through its endpoint's ``ard_get``.
UCP_PROFILE = "/.well-known/ucp"
MEDIA = "application/json"
DESCRIPTION = "Answers evidence requests about its own records; verify the commitment, not this entry"


def publisher(name: str) -> str:
    """The seller's publisher domain: a ``.test`` name, reserved for testing (no DNS, no TLS)."""
    return f"{name}.test"


def identifier(name: str) -> str:
    return f"urn:air:{publisher(name)}:print:{name}"


def commitment_octets(doc: dict) -> bytes:
    """The commitment as served: the octets the digest is taken over (§4)."""
    return json.dumps(doc, sort_keys=True, indent=2).encode()


def listing_currency() -> str:
    """What the listing's ``price_msat`` is counted in: msat on the Lightning run (as ever), US cents' currency on the ``ucp`` rail."""
    import party

    return "msat" if party.CURRENCY == "BTC" else party.CURRENCY


#: How a hosted seller is paid, as its listing says it: a test payment of the card kind, agreed as refundable, so that a buyer whose
#: rules ask for a refundable card can deal with it (Steven on evidencebook#4161). ``conditions`` go in the offer's signed terms:
#: the buyer's card then says it is a test. ``record_rail`` is the rail each payment record names, which is what makes a receipt say
#: no real money moved.
TEST_PAYMENT = {"rail": "card", "refundable": True, "conditions": {"test_payment": "yes"}, "record_rail": "simulated",
                "note": "Test payment: no real money moves. Put these conditions in the offer's terms, agree a refundable card, call no "
                        "payment tool, and record the payment on the simulated rail under the shop's order number."}


def entry(name: str, seller: dict, doc: dict, origin: str) -> dict:
    uri = f"{origin}/commitments/{name}.json"
    return {"identifier": identifier(name), "displayName": seller["label"], "type": MEDIA, "url": uri,
            "description": f"{seller['label']}: conference badges", "tags": ["evidence-request", "print", "badges"],
            "trustManifest": {"identity": publisher(name), "attestations": [{
                "type": PROFILE, "uri": uri, "mediaType": MEDIA,
                "digest": "sha256:" + hashlib.sha256(commitment_octets(doc)).hexdigest(), "description": DESCRIPTION}]},
            "x-demo-offer": {"item": seller["item"], "price_msat": seller["price_msat"], "currency": listing_currency(),
                             # the product it offers in the catalog stand-in, and where that catalog serves it (#382)
                             **({"product": seller["product"], "catalog": seller["catalog_url"]}
                                if seller.get("catalog_url") else {}),
                             # how a hosted seller is paid (TEST_PAYMENT, evidencebook#4161)
                             **({"payment": seller["payment"]} if seller.get("payment") else {})},
            # where the seller's UCP profile is, on its own endpoint (evidencebook#2011): the buyer's agent searches the seller's
            # own catalog there and shows the seller's own price, not the one this listing states
            **({"x-demo-ucp": {"profile": UCP_PROFILE}} if seller.get("ucp") else {})}


def host(display_name: str) -> dict:
    """The catalog's ``host`` object: who serves it. No ``identifier``: a ``did:web`` would name a document nothing serves."""
    return {"displayName": display_name}


def manifest(name: str, seller: dict, doc: dict, origin: str) -> dict:
    """One seller's own ``/.well-known/ard.json`` (§5.1)."""
    return {"host": host(seller["label"]), "entries": [entry(name, seller, doc, origin)]}


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    """The demo's servers never redirect, and a redirect would take a fetch of a seller's own address to another one."""

    def redirect_request(self, *a, **k):
        return None


_OPENER = urllib.request.build_opener(_NoRedirect)


def _fetch(url: str, body: bytes | None = None) -> bytes:
    req = urllib.request.Request(url, data=body, headers={"Content-Type": "application/json"} if body else {})
    try:
        with _OPENER.open(req, timeout=10) as r:  # demo-local servers; a redirect is an error, not followed
            got = r.read()
    except Exception as exc:
        exchange.fetched(url, body, None, exc)
        raise
    exchange.fetched(url, body, got, None)  # as received
    return got


def search(registry_url: str, text: str) -> dict:
    """``POST /search`` with the item query only: the person's budget and deadline stay with the agent."""
    body = json.dumps({"query": {"text": text}, "federation": "none", "pageSize": 10}).encode()
    return json.loads(_fetch(registry_url, body))


def _publisher_of(ident: str) -> str:
    parts = ident.split(":")
    return parts[2] if len(parts) >= 4 and parts[:2] == ["urn", "air"] else ""


#: Why a seller's listing was refused, one plain sentence each for the person (evidencebook-skills#345, Sherlock2 on
#: #352 and in buzz 9a59de7c): no file names, digests or error text, and "signed terms", not "commitment" (#332). The technical detail goes to the item's ``detail`` and the buyer's own
#: records, never to her chat.
UNREACHABLE = "the seller's site could not be reached"
NOT_LISTED = "the seller's site does not list this seller"
UNREADABLE = "the seller's own listing could not be read"
DIFFERS = "the registry's copy of the listing differs from the seller's own"
WRONG_SITE = "the listing does not name the site it was published on"
NO_COMMITMENT = "the listing does not say how to ask this seller for evidence"
NOT_NAMED = "the seller's signed terms are not the ones its listing names"
NOT_VERIFIED = "the seller's signature on its terms does not check out"
COMMITMENT_UNREADABLE = "the seller's listing or its signed terms could not be read"
CATALOG_DIFFERS = "the listing's offer is not the one the catalog lists for this seller"
#: A hosted seller's listing links its catalog entry at the DEFAULT stage's origin: the listing was signed once and cannot know a guest's
#: ``ARD_STAGE_PORT``. The buyer reads that entry from its OWN stage whichever of the two origins a listing names (:func:`_catalog_check`).
DEFAULT_STAGE_PORT = 47481
DEFAULT_CATALOG_ORIGIN = f"http://127.0.0.1:{DEFAULT_STAGE_PORT}"
CATALOG_UNREADABLE = "the catalog could not be read"
CATALOG_UNLINKED = "the listing links no catalog entry for this seller"
OFF_SITE = "the listing names its signed terms at an address that is not the seller's own site"


def _refuse(item: dict, reason: str, detail: str = "") -> None:
    item["problem"] = reason
    if detail:
        item["detail"] = detail


def _catalog_check(item: dict, offer: dict, catalog: str) -> bool:
    """The listing's offer against the catalog stand-in at ``catalog`` (its origin, which the buyer knows as it knows
    the registry's; #382): the listing must link this seller's product there, and the catalog must list that product for
    this seller at the same title and price. False, with ``problem`` set, otherwise."""
    link = offer.get("catalog") if isinstance(offer, dict) else None
    if not link:
        _refuse(item, CATALOG_UNLINKED)
        return False
    want = f"{catalog}/catalog/{item['id']}/"
    # a hosted seller's listing was signed with the default stage's origin (it cannot know a guest's ARD_STAGE_PORT): that form is
    # read from this buyer's own stage; any other address is still refused, and nothing is ever fetched from an address a listing names
    default = f"{DEFAULT_CATALOG_ORIGIN}/catalog/{item['id']}/"
    if isinstance(link, str) and link.startswith(default) and not link.startswith(want):
        link = want + link[len(default):]
    if not (isinstance(link, str) and link.startswith(want)):
        _refuse(item, CATALOG_UNLINKED, f"the listing links {link!r}, not this seller's entry under {want}")
        return False
    try:
        listed = json.loads(_fetch(link))
    except Exception as exc:  # noqa: BLE001
        _refuse(item, CATALOG_UNREADABLE, f"{link}: {exc!r}")
        return False
    if (listed.get("seller"), listed.get("product"), listed.get("title"), listed.get("price_msat")) != (
            item["id"], offer.get("product"), offer.get("item"), offer.get("price_msat")):
        _refuse(item, CATALOG_DIFFERS, f"the catalog lists {listed!r}")
        return False
    item["checks"].append("the offer is the product the catalog (a stand-in) lists for this seller, at the same price")
    return True


def _check_entry(item: dict, own: dict, result: dict | None, domain: str, catalog: str | None = None,
                 fetch: Callable[[str], bytes] | None = None, origin: str | None = None) -> None:
    """The checks on one seller's own entry, recorded on ``item``: its copy matches the registry's (when a registry
    named it: ``result``), its identity names its publisher, and the commitment it names, at the seller's own site
    (``origin``, when known), is the one served and verifies. ``fetch`` reads that commitment (the seller's own origin
    by default; its MCP endpoint on the DNS-AID path). A failed check sets ``problem``."""
    fetch = fetch or _fetch
    if result is not None:
        if own.get("url") != result.get("url") or own.get("displayName") != result.get("displayName"):
            return _refuse(item, DIFFERS)
        item["checks"].append("the registry's copy matches the seller's own")
    tm = own.get("trustManifest") or {}
    if tm.get("identity") != domain:
        return _refuse(item, WRONG_SITE, f"the entry's identity {tm.get('identity')!r} does not name its publisher {domain}")
    item["checks"].append("the listing names the site it was published on" if result is not None else
                          "the listing's identity names the publisher in its own identifier (not tied to the DNS name)")
    att = next((a for a in tm.get("attestations") or [] if isinstance(a, dict) and a.get("type") == PROFILE), None)
    if att is None:
        return _refuse(item, NO_COMMITMENT, f"no {PROFILE} attestation in the entry's trustManifest")
    item["offer"] = own["x-demo-offer"]
    ucp = own.get("x-demo-ucp")
    # a UCP pointer is read only in its one form: the profile's fixed path on the seller's own endpoint, never an address the listing names
    item["ucp_profile"] = UCP_PROFILE if isinstance(ucp, dict) and ucp.get("profile") == UCP_PROFILE else None
    if catalog and not _catalog_check(item, item["offer"], catalog):
        return None
    if origin is not None and not (isinstance(att.get("uri"), str) and att["uri"].startswith(origin + "/")):
        return _refuse(item, OFF_SITE, f"{att.get('uri')!r} is not under {origin}")
    item["uri"] = att["uri"]
    octets = fetch(att["uri"])
    item["digest_matches"] = att["digest"] == "sha256:" + hashlib.sha256(octets).hexdigest()
    if not item["digest_matches"]:  # the entry points at another document than the one served
        return _refuse(item, NOT_NAMED, f"the digest of {att['uri']} differs from the entry's {att['digest']}")
    # the next check line says both: the terms are the ones named, and the signature checks out
    try:
        doc_c = json.loads(octets)
    except ValueError as exc:  # the terms are the ones named but are not JSON: unreadable, not a failed signature
        return _refuse(item, COMMITMENT_UNREADABLE, repr(exc))
    try:
        cm.verify(doc_c)
    except Exception as exc:  # noqa: BLE001
        return _refuse(item, NOT_VERIFIED, repr(exc))
    item["identity"] = doc_c["key_id"]
    item["commitment"] = doc_c
    item["checks"].append("the seller's signed terms are the ones the listing names, and the signature checks out")


def lookup(registry_url: str, origins: dict[str, str], text: str, catalog: str | None = None) -> list[dict]:
    """Search the registry, then check each result against the seller's own entry and commitment, and, with
    ``catalog`` (the catalog stand-in's origin), its offer against the catalog (:func:`_catalog_check`). Each
    item says what was checked (``checks``); an item that fails a check has ``problem`` set (a plain reason above),
    ``detail`` when there is more to keep, and no ``commitment``. ``origins`` maps a publisher domain to the address it
    is served at."""
    found = []
    exchange.new_run("U1")
    for result in search(registry_url, text).get("results", []):
        ident = result.get("identifier", "")
        domain = _publisher_of(ident)
        item: dict[str, Any] = {"identifier": ident, "id": ident.rsplit(":", 1)[-1], "name": result.get("displayName", ident),
                                "publisher": domain, "score": result.get("score"),
                                "checks": []}
        found.append(item)
        origin = origins.get(domain)
        if not origin:
            _refuse(item, UNREACHABLE, f"publisher {domain or '?'} is not one the buyer can reach")
            continue
        item["fetched_from"] = origin + WELL_KNOWN  # the address tried, kept in the buyer's records even on a failure
        try:
            own = next(e for e in json.loads(_fetch(origin + WELL_KNOWN))["entries"] if e["identifier"] == ident)
        except StopIteration:
            _refuse(item, NOT_LISTED, f"{origin}{WELL_KNOWN} has no entry {ident}")
            continue
        except Exception as exc:  # noqa: BLE001
            _refuse(item, UNREADABLE, f"{origin}{WELL_KNOWN}: {exc!r}")
            continue
        item["entry"], item["registry"] = own, result  # for the listing tool
        item["checks"].append("found in the registry, then read from the seller's own site")
        try:  # any malformed field or fetch fails this seller only; the entry fetched stays for the listing
            _check_entry(item, own, result, domain, catalog, origin=origin)
        except Exception as exc:  # noqa: BLE001
            for k in ("offer", "commitment", "identity"):
                item.pop(k, None)
            _refuse(item, COMMITMENT_UNREADABLE, repr(exc))
    return found


def lookup_dns(endpoints: dict[str, str], origins: dict[str, str], ard_get: Callable[[str, str], bytes],
               catalog: str | None = None) -> list[dict]:
    """The sellers a DNS-AID lookup found (``endpoints``: seller name -> its MCP endpoint, as DNS returned it), each
    checked as :func:`lookup` checks a registry's: the seller's own entry (read through its endpoint, ``ard_get(name,
    path)``), its identity, the catalog and the signed terms it names. There is no registry copy to compare, so that
    check is not made and not claimed. ``origins`` maps a publisher domain to the seller's own site, which the signed
    terms' address must be under."""
    found = []
    for name, endpoint in endpoints.items():
        ident, domain = identifier(name), publisher(name)
        item: dict[str, Any] = {"identifier": ident, "id": name, "name": name, "publisher": domain, "score": None,
                                "registry": None, "via": "dns-aid", "checks": [],
                                "fetched_from": f"{endpoint} ard_get {WELL_KNOWN}"}
        found.append(item)
        origin = origins.get(domain)
        if not origin:
            _refuse(item, UNREACHABLE, f"publisher {domain} is not one the buyer can reach")
            continue

        def read(url: str, name: str = name, origin: str = origin) -> bytes:
            if not url.startswith(origin + "/"):
                raise ValueError(f"{url!r} is not under {origin}")
            return ard_get(name, url[len(origin):])
        try:
            own = next(e for e in json.loads(ard_get(name, WELL_KNOWN))["entries"] if e["identifier"] == ident)
        except StopIteration:
            _refuse(item, NOT_LISTED, f"{endpoint} ard_get {WELL_KNOWN} has no entry {ident}")
            continue
        except Exception as exc:  # noqa: BLE001
            _refuse(item, UNREADABLE, f"{endpoint} ard_get {WELL_KNOWN}: {exc!r}")
            continue
        item["entry"], item["name"] = own, own.get("displayName", name)
        item["checks"].append("found by a DNS-AID lookup, then read from the seller's own entry at the endpoint DNS returned")
        try:
            _check_entry(item, own, None, domain, catalog, fetch=read, origin=origin)
        except Exception as exc:  # noqa: BLE001
            for k in ("offer", "commitment", "identity"):
                item.pop(k, None)
            _refuse(item, COMMITMENT_UNREADABLE, repr(exc))
    return found
