# SPDX-License-Identifier: Apache-2.0
"""Print the ACP payloads of the demo, read only (``RUNBOOK-ACP.md``, "See the ACP payloads").

    python -m acp.show discovery <seller>        the seller's ACP discovery document (/.well-known/acp.json)
    python -m acp.show profile <seller>          the seller's evidence profile, at the address its last session named
    python -m acp.show session <seller> <deal>   the checkout session the seller holds for a deal, with its order
    python -m acp.show record <seller> <deal>    the seller's signed order record of a deal
    python -m acp.show steps [A2|A4|A5] [--full] what Maya's agent sent and received in its last A2 (find), A4 (buy) or A5 (order
                                                 status); long strings are cut to 60 characters unless --full

Run from ``examples/ard``. Each call is a signed read under Maya's deal key, the same public calls her agent makes: it orders nothing and
changes nothing. ``<deal>`` is ``deal-<12 to 32 hex>``, the id Maya's reply and the seller's order line name; a session and its record
are readable only by the key that opened the session. The profile has no fixed address (it is at 128 random bits, so it cannot be
guessed or listed): ``profile`` reads it from what the last A4 exchange logged."""
from __future__ import annotations

import json
import sys
from pathlib import Path
from urllib.parse import urlsplit

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
from acp import evidence  # noqa: E402
from acp import exchange  # noqa: E402
from ucp import client  # noqa: E402
from ucp import show as ucp_show  # noqa: E402

USAGE = __doc__.split("Run from")[0].split("\n", 2)[2].rstrip()
STEPS = ("A2", "A4", "A5")


def _profile_url() -> str:
    """The evidence profile address the last A4 run's session named (the create response)."""
    for r in exchange.read("A4"):
        link = (r.get("response") or {}).get("evidence_link") if isinstance(r.get("response"), dict) else None
        if isinstance(link, dict) and isinstance(link.get("profile"), str):
            return link["profile"]
    raise SystemExit(f"no session logged yet at {exchange.path()}: run the purchase (A4) in Maya's window first")


def show(what: str, seller: str, arg: str | None = None) -> str:
    if what in ("record", "session") and not (arg and ucp_show.DEAL.fullmatch(arg)):
        raise SystemExit(f"{what} needs a deal id, deal-<12 to 32 hex>, as Maya's reply names it")
    url, private = ucp_show.url_of(seller), ucp_show.key()
    get = client.signed_ard(url, private)
    if what == "discovery":
        return get(evidence.WELL_KNOWN)
    if what == "profile":
        return get(urlsplit(_profile_url()).path)
    if what == "record":
        return get(f"/records/{arg}.json")
    if what == "session":
        rec = json.loads(get(f"/records/{arg}.json"))["record"]
        if rec["deal_id"] != arg:
            raise SystemExit(f"the record served for {arg} is for {rec['deal_id']}: not showing its session")
        got = client.signed_caller(url, private)("acp_get_checkout_session", {"id": rec["checkout_id"]})
        if got.get("id") != rec["checkout_id"] or (got.get("evidence_link") or {}).get("deal_id") != arg:
            raise SystemExit(f"the session the seller returned is not {arg}'s: not showing it")
        return json.dumps(got, indent=2)
    raise SystemExit(USAGE)


def steps(step: str | None, full: bool = False) -> str:
    """Each logged exchange of Maya's agent, as sent and answered (:mod:`ucp.exchange`): the latest ``step``, or all."""
    if step is not None and step not in STEPS:
        raise SystemExit("steps takes A2 (find), A4 (buy) or A5 (order status), or nothing for every ACP exchange")
    rows = exchange.read(step)
    if not rows:
        raise SystemExit(f"nothing logged yet at {exchange.path()}: run the step in Maya's window first")
    import screens  # the viewer's time form (#3162); imported here, as it loads the demo's paths

    cut = (lambda v: v) if full else ucp_show.shorten
    return "\n\n".join(f"=== {r['step']} {r['seller']} {r['tool']} ({screens.local_time(r['at'])})\n--- sent\n{json.dumps(cut(r['request']), indent=2, ensure_ascii=False)}\n--- received\n"
                       f"{json.dumps(cut(r['response']), indent=2, ensure_ascii=False) if not isinstance(r['response'], str) else cut(r['response'])}" for r in rows)


def main(argv: list[str]) -> int:
    if argv[:1] == ["steps"]:
        rest = [a for a in argv[1:] if a != "--full"]
        if len(rest) <= 1:
            print(steps(rest[0] if rest else None, full=len(rest) != len(argv) - 1))
            return 0
    if len(argv) < 2 or argv[0] not in ("discovery", "profile", "session", "record"):
        print(USAGE, file=sys.stderr)
        return 2
    text = show(argv[0], argv[1], argv[2] if len(argv) > 2 else None)
    sys.stdout.write(text if argv[0] != "record" or not sys.stdout.isatty() else text + "\n")
    if argv[0] != "record":
        sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
