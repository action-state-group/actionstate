#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""The known-good ARD deal state of the recovery fixtures (evidencebook#2497), made by the product's own code path.

It runs examples/ard's `demo.Script` (what `demo.py run --auto` runs) on a home that `demo.py seed` made, offline (no
witness, the simulated rail), and stops after the stage named: `bought` is deal 1 with Kestrel (cheaper, delivers 150 of
200) paid and delivered, before Maya disputes; `disputed` also runs the dispute and the adjudicator's ruling. Nothing here
writes a deal record: every record is a capsulectl-deal verb that the demo's own steps run.

  gen.py STAGE            ARD_HOME names the seeded home; the demo's environment (README of examples/ard) is set
"""
import os
import sys
from pathlib import Path

ARD = Path(os.environ["EB_ARD_DIR"])
sys.path.insert(0, str(ARD))
os.environ.setdefault("ARD_RAIL", "ucp")
import _paths  # noqa: E402

import demo  # noqa: E402  (its module-level imports need ARD_RAIL and the demo's environment)


def offered(s, made, first):
    """A second offer to the same seller, drafted by Maya as her agent does (buyer.draft_deal) and received by the seller's
    profile, which has not admitted it: the state of a seller whose admission is not sealed yet. The offer is not sent on
    the wire, so the seller's agent loop does not take it."""
    import json
    import flow
    from cast import SELLERS

    seller = first.seller
    d2 = demo.buyer.draft_deal(s.maya, seller, s.keys[seller], made[seller], s.adjudicator.named(), s.rail.SEALED)
    agent = s.agents[seller]
    agent.party.receive(Path(d2.offer_file))
    decision = flow.seller_decision(SELLERS[seller]["price_msat"])
    out = Path(os.environ["ARD_HOME"]).parent / "admit-input.json"
    out.write_text(json.dumps(decision))
    print(f"OFFER2={d2.deal_id} DIGEST={d2.offer} ADMIT={out}")


def main(stage):
    home = Path(os.environ["ARD_HOME"])
    s = demo.Script(home, demo.pay.from_env("ucp"), True, False)
    wait = stage == "disputed"
    try:
        s.discover()
        made = s.assess("Deal 1: History cards and assessment")
        cheaper = min(made, key=lambda k: made[k].price_msat)
        deal = s.buy(made, cheaper)
        if deal is None:
            print("no deal was opened", file=sys.stderr)
            return 2
        if stage == "disputed":
            s.dispute(deal)
        print(f"DEAL_ID={deal.deal_id} SELLER={deal.seller}")
        if stage == "bought":
            offered(s, made, deal)
        return 0
    finally:
        s.close(wait=wait)


if __name__ == "__main__":
    if len(sys.argv) != 2 or sys.argv[1] not in ("bought", "disputed"):
        sys.exit(__doc__)
    sys.exit(main(sys.argv[1]))
