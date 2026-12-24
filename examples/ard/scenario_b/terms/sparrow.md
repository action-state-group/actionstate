# Sparrow Refurb: offer terms

Sparrow Refurb is a two-person shop. Its agent may agree to terms other than its listing only within this file, and
only after its owner says yes in a dialog that shows the buyer's History card rows it relies on. A no, or no answer,
sends no counter or agreement: the agent declines the buyer's counter, signed, and says which offer still
stands. When a buyer asks for more than this file allows, the agent asks its owner whether to counter at the term
this file sets for counters (`counter_at`), never at the bound; where it sets none, the agent declines.

Sparrow reads three counts from a buyer's History card: deals on record, purchases, and disputes the buyer lost. A
buyer with no record is "no record", never clean. It learns only whether an order is within a mandate the buyer's
person sealed, never the buyer's amounts.

```yaml
seller: sparrow
reads_from_buyer_card: [deals, bought, disputes_lost]
per_buyer:
  no_record: {return_days: 14, restocking_fee_pct: 10}
  clean_record: {return_days: 30}
  any_dispute_lost: {return_days: 14, restocking_fee_pct: 10}
bounds:
  laptop-x1-used: {price_msat: 8000, warranty_days: 90, battery_min_pct: 89}
counter_at:
  laptop-x1-used: {battery_min_pct: 88}
max_rounds: 3
confirm_with_owner: always
beyond_bounds: counter
never_changes: [currency, rail, adjudicator]
```
