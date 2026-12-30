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
    # The seller's request, noted as its own loop notes it (flow.py): `deal agree` refuses a deal without one (#3499),
    # before it looks for the admission decision this seed is about.
    item = json.loads(Path(d2.offer_file).read_text())["agent_input"]["body"]["terms"]["item"]
    agent.party.intent(d2.deal_id, f"sell {item} at the listed price", "service", ["commit"], None, "the buyer")
    decision = flow.seller_decision(SELLERS[seller]["price_msat"])
    out = Path(os.environ["ARD_HOME"]).parent / "admit-input.json"
    out.write_text(json.dumps(decision))
    # A buyer's own admission decision for her side of this offer: capsule-engine's output is drawn for one deal only (the
    # assessment's was sealed for the first deal), so this is a fresh run of the engine, as the demo's sample buyers make.
    (out.parent / "maya-admit-input.json").write_text(json.dumps(flow.sample_buyer_decision(SELLERS[seller]["price_msat"])))
    print(f"OFFER2={d2.deal_id} DIGEST={d2.offer} ADMIT={out}")


class PendingRail(demo.pay.FakeRail):
    """The payment rail's mock for a payment the rail has not settled: its answer is `pending`, which the product's own rails
    raise as a RailError (pay.LocalRail: "did not pay: status pending"), so the buyer's side leaves the payment in flight."""

    def pay_invoice(self, inv):
        raise demo.pay.RailError("the buyer's wallet did not pay: status pending")


def paying(s, made):
    """A third deal, with the other seller, whose payment the rail has not settled: counted in flight, no payer leg."""
    other = next(k for k, a in made.items() if a.verdict == "GO" and k != "kestrel")
    s.rail = PendingRail()
    checks = []
    real = demo.pt.Party.check

    def check(self, *a, **k):  # the pay check's id: the later steps of the deal (`deal settle`) name it
        out = real(self, *a, **k)
        checks.append(out["check_id"])
        return out

    demo.pt.Party.check = check
    try:
        s.buy(made, other)
    except demo.pay.RailError as exc:
        print(f"PENDING: {exc}")
    deal = next(d for d in reversed(demo.buyer.deals_from_notes(s.maya)) if d.seller == other)
    print(f"DEAL3={deal.deal_id} SELLER3={other} CHECK3={checks[-1]}")


def main(stage):
    home = Path(os.environ["ARD_HOME"])
    s = demo.Script(home, demo.pay.from_env("ucp"), True, False)
    wait = stage == "disputed"
    if stage == "paying":
        try:
            s.discover()
            paying(s, s.assess("Deal 3: History cards and assessment"))
            return 0
        finally:
            s.close(wait=False)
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
    if len(sys.argv) != 2 or sys.argv[1] not in ("bought", "disputed", "paying"):
        sys.exit(__doc__)
    sys.exit(main(sys.argv[1]))
