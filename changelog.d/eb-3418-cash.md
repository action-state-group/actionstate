- `deal settle` records a payment received in cash:
  `--payment-ref-type x-deal-v1.cash`, with no reference. The record is the
  recorder's own statement; cash is never paid under a check, and names no
  rail. The payment check leaves out a cash leg that is a payer's or whose
  reference holds anything else. An older reader still admits a correct cash
  leg and counts it without saying it is the seller's own statement (#3418).
