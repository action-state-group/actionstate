# Sparrow Refurb, hosted: offer terms

The hosted Sparrow Refurb has no owner to ask: nobody is at a window while a guest's agent calls it. So this file, which
only the hosted server loads, is a standing approval and nothing else (evidencebook#1820). The shop's owner approves it
once, and its digest is sealed in the shop's records when the seller is seeded. Inside it, the agent agrees with no
person asked and cites the digest. Outside it, the agent declines, and its offer stands. The run on your own computer
keeps `scenario_b/terms/sparrow.md`, where the owner is asked.

In the guest run these terms are recorded only: the hosted seller takes no return or warranty claim.

It agrees for a buyer whose History card checks out and shows no dispute lost, a first-time buyer included.

```yaml
seller: sparrow
reads_from_buyer_card: [deals, bought, disputes_lost]
per_buyer:
  no_record: {return_days: 14, restocking_fee_pct: 10}
  clean_record: {return_days: 30}
  any_dispute_lost: {return_days: 14, restocking_fee_pct: 10}
bounds:
  laptop-x1-used: {price_msat: 8000, warranty_days: 90, battery_min_pct: 88}
max_rounds: 3
auto_agree: {bought_min: 0, disputes_lost_max: 0}
confirm_with_owner: never
beyond_bounds: decline
never_changes: [currency, rail, adjudicator]
```
