- `deal settle` records a payment received in cash:
  `--payment-ref-type x-deal-v1.cash`, with no reference. The record is the
  recorder's own statement; cash is never paid under a check (#3418).
