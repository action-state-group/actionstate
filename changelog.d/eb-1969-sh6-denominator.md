### Fixed: a `standard_history/6` card without `disputes.raised.of` fails `denominator`

- The Python `evidencebook.standard_history` check raised `KeyError` and the Go `standardhistory` check panicked on a `/6` card whose `disputes.raised` has no `of`; both now report `denominator: FAIL`, as the capsule-viewer readers do (#1969). The new vector is `raised-disputes-without-of` in `testdata/standard-history-v0/vectors-6.json`.
