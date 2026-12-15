# Summit: offer terms

Summit's owner approves this file once, and its digest is sealed in Summit's records before the first deal. Inside the
standing approval below, Summit's agent agrees with no person asked, and each agreement cites this file's digest.
Outside it, Summit's agent declines, and its offer stands. Summit never asks its owner mid-deal.

Summit reads two counts from a buyer's History card: purchases on record and disputes the buyer lost. It learns only
whether an order is within a mandate the buyer's person sealed, never the buyer's amounts. Returns stay free.

```yaml
seller: summit
reads_from_buyer_card: [deals, bought, disputes_lost]
per_buyer:
  no_record: {return_days: 14}
  clean_record: {return_days: 30}
  any_dispute_lost: {return_days: 14, restocking_fee_pct: 15}
bounds:
  dock-usb4: {delivery_days: 2, price_msat: 1500}
max_rounds: 2
auto_agree: {bought_min: 5, disputes_lost_max: 0}
confirm_with_owner: never
beyond_bounds: decline
never_changes: [currency, rail, adjudicator]
```
