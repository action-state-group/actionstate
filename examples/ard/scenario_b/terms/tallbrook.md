# Tallbrook: offer terms

Tallbrook's owner approves this file once, and its digest is sealed in Tallbrook's records before the first deal. Inside the
standing approval below, Tallbrook's agent agrees with no person asked, and each agreement cites this file's digest.
Outside it, Tallbrook's agent declines, and its offer stands. Tallbrook never asks its owner mid-deal.

Tallbrook reads three counts from a buyer's History card: purchases on record, disputes the buyer lost, and used returns
(returns both sides recorded as used). It learns only whether an order is within a mandate the buyer's person sealed,
never the buyer's amounts. Returns stay free. A buyer whose card shows 2 or more used returns in the last 3 months is
offered the 14-day return, refunded after Tallbrook inspects the item; a return recorded by one side only is not counted.

```yaml
seller: tallbrook
reads_from_buyer_card: [deals, bought, disputes_lost, used_returns]
per_buyer:
  no_record: {return_days: 14}
  clean_record: {return_days: 30}
  any_dispute_lost: {return_days: 14}
bounds:
  dock-usb4: {delivery_days: 2, price_msat: 1500}
max_rounds: 2
auto_agree: {bought_min: 5, disputes_lost_max: 0}
used_returns_rule: {min: 2, months: 3, return_days: 14}
confirm_with_owner: never
beyond_bounds: decline
never_changes: [currency, rail, adjudicator]
```
