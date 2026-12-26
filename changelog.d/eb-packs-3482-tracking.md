### Changed

- A copy of an x-deal-v1 deal for someone other than the other side (`deal report --share adjudicator` or `audit`,
  and `deal respond`'s adjudicator copy) that would carry a typed tracking number is refused unless
  `--include-tracking-numbers` is given (#3482).
