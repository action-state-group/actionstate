- Everyday rules `asg/everyday/0.3.11`: an action a rule covers with a missing
  fact is "Could not tell" (`not_evaluable`), never "not applicable"
  (actionstate#2875). Missing refundability, amount, payment method, count of
  changed terms, recipient, or a cited task record that is missing or does not
  match asks the person first; the other rules only record it. A payment with
  no word on refunds says "I couldn't find out whether you can get your money
  back". capsule-engine checks deals under 0.3.11 by default; 0.3.10 stays
  embedded.
