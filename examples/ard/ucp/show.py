# SPDX-License-Identifier: Apache-2.0
"""Print the UCP payloads of the demo, read only (``RUNBOOK-UCP.md``, "See the UCP payloads").

    python -m ucp.show profile <seller>            the seller's UCP business profile (its capabilities)
    python -m ucp.show search <seller> [query]     the seller's catalog answer to a search
    python -m ucp.show checkout <seller> <deal>    the checkout the seller holds for a deal (its evidence link, its totals)
    python -m ucp.show record <seller> <deal>      the seller's signed order record of a deal
    python -m ucp.show order <seller> <deal>       the order the seller placed for a deal

Run from ``examples/ard``. Each call is a signed read under Maya's deal key (``<ARD_HOME>/maya/deal/signing.seed``), the same
public calls her agent makes: it orders nothing and changes nothing. ``<deal>`` is ``deal-<12 hex>``, the id Maya's reply and
the seller's order line name; a checkout and its order record are readable only by the key that opened the checkout.
"""
from __future__ import annotations

import json
import os
import re
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
import httpsig  # noqa: E402
import reset  # noqa: E402
from ucp import client, profile, shopper  # noqa: E402

DEAL = re.compile(r"deal-[0-9a-f]{12}")
USAGE = __doc__.split("Run from")[0].split("\n", 2)[2].rstrip()


def home() -> Path:
    return Path(os.environ.get("ARD_HOME") or "~/.config/ard-commerce-demo").expanduser()


def url_of(seller: str) -> str:
    """The seller's MCP endpoint: the stage's port plus the seller's offset (the same arithmetic as ``stage.MCP_URLS``)."""
    offsets = reset.MCP_PORT_OFFSETS
    if seller not in offsets:
        raise SystemExit(f"no such seller {seller!r}: {', '.join(offsets)}")
    return f"http://127.0.0.1:{int(os.environ.get('ARD_STAGE_PORT', '47481')) + offsets[seller]}/mcp"


def key():
    seed = home() / "maya" / "deal" / "signing.seed"
    if not seed.is_file():
        raise SystemExit(f"no deal key at {seed}: set ARD_HOME to the demo's home")
    return httpsig.private_from_seed(seed.read_text())


def show(what: str, seller: str, arg: str | None = None) -> str:
    if what in ("record", "checkout", "order") and not (arg and DEAL.fullmatch(arg)):
        raise SystemExit(f"{what} needs a deal id, deal-<12 hex>, as Maya's reply names it")
    url, private = url_of(seller), key()
    meta = {"ucp-agent": {"profile": shopper.AGENT_PROFILE}}
    if what == "profile":
        return client.signed_ard(url, private)(profile.WELL_KNOWN)
    if what == "search":
        got = client.signed_caller(url, private)("search_catalog", {"meta": meta, "catalog": {"query": arg or "badges"}})
        return json.dumps(got, indent=2)
    if what == "record":
        return client.signed_ard(url, private)(f"/records/{arg}.json")
    call = client.signed_caller(url, private)
    if what == "checkout":
        return json.dumps(call("get_checkout", {"meta": meta, "id": "chk_" + arg[len("deal-"):]}), indent=2)
    if what == "order":
        record = json.loads(client.signed_ard(url, private)(f"/records/{arg}.json"))["record"]
        return json.dumps(call("get_order", {"meta": meta, "id": record["order_id"]}), indent=2)
    raise SystemExit(USAGE)


def main(argv: list[str]) -> int:
    if len(argv) < 2 or argv[0] not in ("profile", "search", "checkout", "record", "order"):
        print(USAGE, file=sys.stderr)
        return 2
    text = show(argv[0], argv[1], argv[2] if len(argv) > 2 else None)
    # the record is printed exactly as the seller holds it, so its SHA-256 is the digest the order names; a terminal gets its newline
    sys.stdout.write(text if argv[0] != "record" or not sys.stdout.isatty() else text + "\n")
    if argv[0] != "record":
        sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
