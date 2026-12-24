# SPDX-License-Identifier: Apache-2.0
"""Maya's discovery step: one call that finds the sellers the way this run can and says which way it went.

On your own Mac (the default) no lookup is made; with ``ARD_SELLERS=hosted`` a DNS-AID lookup (:mod:`dnsaid`) runs. When DNS returns every seller of the demo as an MCP endpoint this stage serves,
the sellers are those endpoints, each checked through its own endpoint (:func:`ard.lookup_dns`) and Maya's deal files go
to them over MCP. Otherwise, with ``ARD_SELLERS=hosted``, :class:`NoHostedSellers` is raised and nothing else is searched;
on your own Mac it is the stand-in registry (``POST /search``, :func:`ard.lookup`). On either of those paths Maya's link
to the sellers (:mod:`link`) is set up here, on the endpoints DNS returned or the stage's own table of them."""
from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path
from typing import Any, Callable

import ard
import adjudicator as adj
import dnsaid
import link
import screens
import stage
import wire
from cast import BUYER


@dataclass
class Found:
    entries: list[dict[str, Any]]
    path: str  # "dns-aid" or "registry"
    lines: list[str]  # what the person is told about the way discovery went
    registry: str  # what the buyer's record names as the place it searched
    hosted: tuple[str, ...] = ()  # the sellers found at a hosted endpoint (https, under the zone's domain)
    # nothing of a search is used until its caller has kept it (#937): ``keep`` writes the endpoints to Maya's records,
    # then ``use`` (which cannot fail) points her link at them
    keep: Callable[[], None] = lambda: None
    use: Callable[[], None] = lambda: None


class NoHostedSellers(RuntimeError):
    """The person chose the hosted sellers and DNS found none: the message is the sentence they are told."""


def hosted_build_problem(d: dnsaid.Decision | None = None) -> str | None:
    """On the hosted path, before anything starts (``demo.py seed --hosted``, ``demo.py run --hosted``, ``open-windows.py --hosted``):
    the sentence that stops it when a hosted seller was built from another evidencebook commit than this computer's capsulectl-deal,
    whose payment records that seller would refuse (evidencebook-skills#566); None when the builds agree or either is unknown, or
    when DNS names no hosted sellers (discovery then stops the run with its own reason). The payment's own check stays
    (buyer.hosted_problem): a seller may be redeployed between this check and the payment. ``d`` is the run's own DNS decision
    when it already has one."""
    import buyer
    d = d or dnsaid.discover(stage.MCP_PORTS)
    if d.path != "dns-aid":
        return None
    for name in sorted(d.hosted):
        if (differ := buyer.build_difference(d.endpoints[name].removesuffix("/mcp"))):
            return screens.hosted_build_mismatch(*differ)
    return None


def _refuse_unshowable_names(entries: list) -> None:
    """A seller controls its own listing: one whose name cannot be shown (:func:`pages.usable_name`) is refused and listed
    under its id, before anything records or prints the name, and the other sellers are listed as usual (#967)."""
    import pages
    for e in (x for x in entries if isinstance(x, dict)):
        copies = [d for d in (e.get("entry"), e.get("registry")) if isinstance(d, dict)]
        # an entry that was read must give the name itself: a DNS-AID seller that leaves it out is listed by its id
        names = [e.get("name"), *(d.get("displayName") for d in copies)]
        if all(pages.usable_name(n) for n in names):
            continue
        sid = str(e.get("id", ""))
        e["name"] = sid if pages.usable_name(sid) and sid.isprintable() else "a seller"
        for k in ("offer", "commitment", "identity"):
            e.pop(k, None)
        e["problem"] = screens.UNSHOWABLE_NAME


def decide() -> dnsaid.Decision:
    """Which way discovery goes: the DNS-AID decision, or the registry when deal files go by the shared folder."""
    if wire.transport() != "mcp":
        return dnsaid.Decision("registry", reasons=["deal files go by the shared folder (ARD_TRANSPORT=wire)"])
    return dnsaid.discover(stage.MCP_PORTS)


def no_hosted_sellers(d: dnsaid.Decision) -> str | None:
    """The refusal when the person chose the hosted sellers and ``d`` has none; else None."""
    if d.path != "registry" or dnsaid.sellers() != "hosted":
        return None
    return (f"--hosted, but no hosted sellers were found: {'; '.join(d.reasons)}. Nothing was searched on this "
            "computer; open the windows without --hosted for the run on your own Mac.")


def find(home: Path, maya, text: str = stage.QUERY, d: dnsaid.Decision | None = None) -> Found:
    """Discover the sellers for ``text``, over a link of its own: Maya's link changes only when the caller calls
    :attr:`Found.use`, so a search that fails changes nothing. ``d`` is the run's own DNS decision when it already
    has one (``demo.py run --hosted``); without it one is taken here."""
    d = d or decide()
    if refusal := no_hosted_sellers(d):  # the person chose the hosted path: never the local sellers instead
        raise NoHostedSellers(refusal)
    endpoints = d.endpoints if d.path == "dns-aid" else stage.MCP_URLS
    me = getattr(maya, "name", BUYER)
    key = link.deal_key(maya) if wire.transport() == "mcp" else None
    routes = link.make(home, me, endpoints.get, key)

    def use() -> None:
        link.install(me, routes)
        link.use_adjudicator(home, me, adjudicator_url(), key)

    def ard_get(seller: str, path: str) -> bytes:
        if routes is None:
            raise link.Refused("no MCP link is set up")
        return routes.ard_get(seller, path)
    if d.path == "dns-aid":
        dom = d.finding.domain
        # a hosted seller's own site is the host its record names; a local one's is this stage's table
        origins = {**stage.ORIGINS, **{ard.publisher(n): d.endpoints[n].removesuffix("/mcp") for n in d.hosted}}
        entries = ard.lookup_dns(d.endpoints, origins, ard_get, stage.CATALOG_ORIGIN)
        _refuse_unshowable_names(entries)
        for e in entries:
            if isinstance(e, dict):
                e["hosted"] = e.get("id") in d.hosted
        return Found(entries, "dns-aid", screens.discovery_lines("dns-aid", dom, d.finding.asked(list(d.endpoints)), [],
                                                                   stage.REGISTRY_URL, text, sorted(d.hosted)),
                     f"dns-aid:{dom}", tuple(sorted(d.hosted)), keep=lambda: _remember(maya, d), use=use)
    entries = ard.lookup(stage.REGISTRY_URL, stage.ORIGINS, text, stage.CATALOG_ORIGIN)
    _refuse_unshowable_names(entries)
    return Found(entries, "registry", screens.discovery_lines("registry", dnsaid.domain(), [], d.reasons,
                                                               stage.REGISTRY_URL, text), stage.REGISTRY_URL, use=use)


#: Maya's own note of the endpoints her last discovery verified (a window opened again uses them, not the stage's table).
ENDPOINTS_NOTE = "ard_seller_endpoints"


def _remember(maya, d: dnsaid.Decision) -> None:
    """Keep the endpoints DNS returned, so a hosted seller is still a hosted seller after the window is closed and opened again
    (its deals are restored from Maya's records; their files must go to the hosted endpoint, and a dispute must still be refused)."""
    note = getattr(maya, "note", None)
    if note is not None:
        note(ENDPOINTS_NOTE, {"endpoints": dict(d.endpoints), "hosted": sorted(d.hosted)})


def _remembered(maya) -> dict[str, str]:
    notes = getattr(maya, "notes", None)
    found = notes(ENDPOINTS_NOTE) if notes is not None else []
    return dict(found[-1]["statement"]["endpoints"]) if found else {}


def adjudicator_url() -> str | None:
    """Where a dispute's files go; None on the hosted path with no public adjudicator address
    (:data:`adjudicator.ENV_URL`), which starts no adjudicator endpoint and takes no disputes."""
    return None if dnsaid.sellers() == "hosted" and not adj.public_url() else stage.adjudicator_url()


def attach(home: Path, maya) -> None:
    """Set up Maya's link to the sellers, as soon as she has a window: on the endpoints her last discovery verified, else on the
    stage's own. A window opened again picks up what a seller sent while it was closed without a new search."""
    endpoints = {**stage.MCP_URLS, **(_remembered(maya) if dnsaid.sellers() == "hosted" else {})}
    key = link.deal_key(maya) if wire.transport() == "mcp" else None
    link.use(home, maya.name, endpoints.get, key)
    link.use_adjudicator(home, maya.name, adjudicator_url(), key)
