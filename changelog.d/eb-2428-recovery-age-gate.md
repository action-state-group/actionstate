- Recovery eval (#2428): a release rests, per product, on the newest complete run that scored it: at most 14 days old, no
  regression, and nothing changed since in the eval's code, its runner or what the agent sees of the product. The check
  prints each product's run date, commit and result.
