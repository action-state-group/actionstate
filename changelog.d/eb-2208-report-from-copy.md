- `capsulectl deal report --html FILE --copy BUNDLE` draws the receipt page of a copy made for someone else
  (`--share counterparty`, `adjudicator` or `audit` with `--bundle`), for a reader who is no party to the
  deal (#2208). The page says whose copy it is and whom it was made for. The copy is verified first; a copy that does not verify, and a party's own copy, are refused.
