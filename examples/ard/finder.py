# SPDX-License-Identifier: Apache-2.0
"""Maya's discovery step: one call that finds the sellers the way this run can and says which way it went.

First a DNS-AID lookup (:mod:`dnsaid`). When DNS returns every seller of the demo as an MCP endpoint this stage serves,
the sellers are those endpoints, each checked through its own endpoint (:func:`ard.lookup_dns`) and Maya's deal files go
to them over MCP. Otherwise today's path: the stand-in registry (``POST /search``, :func:`ard.lookup`), with the reason
the lookup was not used. Either way Maya's link to the sellers (:mod:`link`) is set up here, on the endpoints DNS returned
or the stage's own table of them."""
from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path
from typing import Any

import ard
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


def find(home: Path, maya, text: str = stage.QUERY) -> Found:
    """Discover the sellers for ``text`` and set up Maya's link to them."""
    d = dnsaid.discover(stage.MCP_PORTS) if wire.transport() == "mcp" else dnsaid.Decision(
        "registry", reasons=["deal files go by the shared folder (ARD_TRANSPORT=wire)"])
    endpoints = d.endpoints if d.path == "dns-aid" else stage.MCP_URLS
    me = getattr(maya, "name", BUYER)
    link.use(home, me, endpoints.get, link.deal_key(maya) if wire.transport() == "mcp" else None)
    if d.path == "dns-aid":
        dom = d.finding.domain
        entries = ard.lookup_dns(d.endpoints, stage.ORIGINS, lambda seller, path: link.ard_get(me, seller, path), stage.CATALOG_ORIGIN)
        return Found(entries, "dns-aid", screens.discovery_lines("dns-aid", dom, d.finding.asked(list(d.endpoints)), [],
                                                                   stage.REGISTRY_URL, text),
                     f"dns-aid:{dom}")
    entries = ard.lookup(stage.REGISTRY_URL, stage.ORIGINS, text, stage.CATALOG_ORIGIN)
    return Found(entries, "registry", screens.discovery_lines("registry", dnsaid.domain(), [], d.reasons,
                                                               stage.REGISTRY_URL, text), stage.REGISTRY_URL)


def attach(home: Path, maya) -> None:
    """Set up Maya's link to the sellers on the stage's own endpoints, as soon as she has a window: a window opened
    again picks up what a seller sent while it was closed without a new search."""
    link.use(home, maya.name, stage.MCP_URLS.get, link.deal_key(maya) if wire.transport() == "mcp" else None)
