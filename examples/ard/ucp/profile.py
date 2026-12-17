# SPDX-License-Identifier: Apache-2.0
"""A seller's UCP business profile, served at ``/.well-known/ucp`` (UCP 2026-08-25, MCP transport).

The profile names the catalog tools and, from the checkout part on, checkout, order, AP2 and our evidence-link extension.
The ARD listing points here instead of carrying a product and a price (evidencebook#2011)."""
from __future__ import annotations

import copy

from ucp.catalog import CAP_LOOKUP, CAP_SEARCH, VERSION

WELL_KNOWN = "/.well-known/ucp"
SERVICE = "dev.ucp.shopping"
SPEC = f"https://ucp.dev/{VERSION}/specification"


def business_profile(mcp_url: str, extra_capabilities: dict | None = None) -> dict:
    """The profile of the seller whose UCP MCP endpoint is ``mcp_url``. ``extra_capabilities`` (checkout, order, the AP2
    mandate and the evidence link, added by the PRs that build them) are merged under ``ucp.capabilities``."""
    caps = {
        CAP_SEARCH: [{"version": VERSION, "spec": f"{SPEC}/shopping/catalog/search",
                      "schema": f"https://ucp.dev/{VERSION}/schemas/shopping/catalog_search.json"}],
        CAP_LOOKUP: [{"version": VERSION, "spec": f"{SPEC}/shopping/catalog/lookup",
                      "schema": f"https://ucp.dev/{VERSION}/schemas/shopping/catalog_lookup.json"}],
    }
    caps.update(copy.deepcopy(extra_capabilities or {}))
    return {"ucp": {"version": VERSION,
                    "services": {SERVICE: [{"version": VERSION, "spec": f"{SPEC}/overview", "transport": "mcp",
                                            "schema": f"https://ucp.dev/{VERSION}/services/shopping/mcp.openrpc.json",
                                            "endpoint": mcp_url}]},
                    "capabilities": caps, "payment_handlers": {}}}


def mcp_endpoint(profile: dict) -> str:
    """Where the profile says the shopping service's MCP tools are, or ``ValueError``."""
    try:
        for s in profile["ucp"]["services"][SERVICE]:
            if s.get("transport") == "mcp" and isinstance(s.get("endpoint"), str):
                return s["endpoint"]
    except (KeyError, TypeError, AttributeError):
        pass
    raise ValueError("the profile names no MCP endpoint for dev.ucp.shopping")


def has_capability(profile: dict, name: str) -> bool:
    try:
        return bool(profile["ucp"]["capabilities"][name])
    except (KeyError, TypeError):
        return False
