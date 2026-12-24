# SPDX-License-Identifier: Apache-2.0
"""Print the UCP payloads of the demo, read only (``RUNBOOK-UCP.md``, "See the UCP payloads").

    python -m ucp.show profile <seller>            the seller's UCP business profile (its capabilities)
    python -m ucp.show search <seller> [query]     the seller's catalog answer to a search
    python -m ucp.show checkout <seller> <deal>    the checkout the seller holds for a deal (its evidence link, its totals)
    python -m ucp.show record <seller> <deal>      the seller's signed order record of a deal
    python -m ucp.show order <seller> <deal>       the order the seller placed for a deal
    python -m ucp.show steps [U1|U2|U4] [--full]  what Maya's agent sent and received in its last U1 (ARD search), U2 (find) or U4 (buy);
                                                   long strings are cut to 60 characters unless --full

Run from ``examples/ard``. Each call is a signed read under Maya's deal key (``<ARD_HOME>/maya/deal/signing.seed``), the same
public calls her agent makes: it orders nothing and changes nothing. ``<deal>`` is ``deal-<12 to 32 hex>``, the id Maya's reply and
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
from ucp import client, exchange, profile, shopper  # noqa: E402

EVIDENCE = shopper.EVIDENCE

DEAL = re.compile(r"deal-[0-9a-f]{12,32}")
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
        raise SystemExit(f"{what} needs a deal id, deal-<12 to 32 hex>, as Maya's reply names it")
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
        try:  # the checkout the deal's record names (a negotiated deal keeps the offer stage's id, not the checkout's)
            rec = json.loads(client.signed_ard(url, private)(f"/records/{arg}-ids.json"))
            if rec["deal_id"] != arg:
                raise SystemExit(f"the record served for {arg} is for {rec['deal_id']}: not showing its checkout")
            cid = rec["checkout_id"]
        except SystemExit:
            raise
        except Exception:  # noqa: BLE001 - no record yet (nothing ordered): a checkout's own deal id derives from its id
            cid = "chk_" + arg[len("deal-"):]
        got = call("get_checkout", {"meta": meta, "id": cid})
        if (got.get("ucp") or {}).get("status") != "error" and (got.get("id") != cid or (got.get(EVIDENCE) or {}).get("deal_id") != arg):
            raise SystemExit(f"the checkout the seller returned is not {arg}'s: not showing it")
        return json.dumps(got, indent=2)
    if what == "order":
        record = json.loads(client.signed_ard(url, private)(f"/records/{arg}-ids.json"))
        if record["deal_id"] != arg:
            raise SystemExit(f"the record served for {arg} is for {record['deal_id']}: not showing its order")
        got = call("get_order", {"meta": meta, "id": record["order_id"]})
        if (got.get("ucp") or {}).get("status") != "error" and (
                got.get("id") != record["order_id"] or (got.get(EVIDENCE) or {}).get("deal_id") != arg):
            raise SystemExit(f"the order the seller returned is not {arg}'s: not showing it")
        return json.dumps(got, indent=2)
    raise SystemExit(USAGE)


LONG, KEEP = 80, 60  # a string over LONG characters is shown as its first KEEP and its length, unless --full


def shorten(value):
    """``value`` with each long string (a signed checkpoint, a digest list, a token) cut to its start and its length, so a step's
    JSON fits a screen; keys, numbers and short strings are as they were."""
    if isinstance(value, str):
        return value if len(value) <= LONG else f"{value[:KEEP]}…({len(value)} chars)"
    if isinstance(value, list):
        return [shorten(v) for v in value]
    if isinstance(value, dict):
        return {k: shorten(v) for k, v in value.items()}
    return value


def steps(step: str | None, full: bool = False) -> str:
    """Each logged exchange of Maya's agent, as it was sent and answered (:mod:`ucp.exchange`): the latest ``step``, or all.
    Long strings are cut (:func:`shorten`) unless ``full``."""
    if step is not None and step not in ("U1", "U2", "U4"):
        raise SystemExit("steps takes U1 (ARD search), U2 (find) or U4 (buy), or nothing for every exchange")
    rows = exchange.read(step)
    if not rows:
        raise SystemExit(f"nothing logged yet at {exchange.path()}: run the step in Maya's window first")
    import screens  # the viewer's time form (#3162); imported here, as it loads the demo's paths

    cut = (lambda v: v) if full else shorten
    return "\n\n".join(f"=== {r['step']} {r['seller']} {r['tool']} ({screens.local_time(r['at'])})\n--- sent\n{json.dumps(cut(r['request']), indent=2, ensure_ascii=False)}\n--- received\n"
                        f"{json.dumps(cut(r['response']), indent=2, ensure_ascii=False) if not isinstance(r['response'], str) else cut(r['response'])}" for r in rows)


def main(argv: list[str]) -> int:
    if argv[:1] == ["steps"]:
        rest = [a for a in argv[1:] if a != "--full"]
        if len(rest) <= 1:
            print(steps(rest[0] if rest else None, full=len(rest) != len(argv) - 1))
            return 0
    if len(argv) < 2 or argv[0] not in ("profile", "search", "checkout", "record", "order"):
        print(USAGE, file=sys.stderr)
        return 2
    text = show(argv[0], argv[1], argv[2] if len(argv) > 2 else None)
    # the record is printed exactly as the seller holds it (the order names its capsule_id); a terminal gets its newline
    sys.stdout.write(text if argv[0] != "record" or not sys.stdout.isatty() else text + "\n")
    if argv[0] != "record":
        sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    import r1  # noqa: E402

    sys.exit(r1.guard(lambda: main(sys.argv[1:]), "refused"))
