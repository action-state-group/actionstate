- The airline fare-rule checks (Python and Go) no longer fail a basic-economy reservation whose flights stay the
  same and only the cabin changes, which the policy allows. Where the records do not show the flights before the
  change, or whether any has been flown, the check is `not_evaluable`; a cabin change after a flown flight stays
  `not_met` (#3059).
