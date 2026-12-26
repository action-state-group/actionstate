- `capsulectl deal report --deal ID --dispute-readiness REASON` (actionstate#3420): says which records an x-deal-v1
  deal's file holds of what the card rules ask in one kind of dispute (a code or a word, such as `13.1` or
  `not-received`), for your side, and what to get for each one missing. It writes nothing. The deal skill records a
  card checkout with `--rail card` and runs the check after payment, after delivery and when a claim is opened.
  A row no deal can hold yet reads not evaluable and names what to keep outside the record; a settled refund counts
  only with its payment reference; each row names whose record it is.
