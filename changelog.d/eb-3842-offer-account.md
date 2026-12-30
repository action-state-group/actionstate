- `deal offer` no longer signs a bank account number: `terms.conditions.bank_account` is recorded as a keyed
  digest and the last four, and the number travels in the offer's file beside the signed record, for the other side
  only. `deal receive` refuses a file whose number is not the one signed, and a check that gives another number
  pauses (actionstate#3842). Both sides update: v0.51.0 and earlier refuse the new offer file, naming
  `update_capsulectl_to_read_the_account`. Offers already signed stay as they are.
