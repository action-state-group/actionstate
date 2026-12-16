### Added

- The History view reads a `standard_history/6` card (evidencebook spec/standard-history-v0.md section 15), on the TypeScript page and in the module script `standard_history_card.js`: it checks the new `returns`, `condition_claims`, `deliveries` and `kind_not_stated` tallies, the deal entry's `returns` and each row's `kind` and `stated_by`, and draws each tally beside its total, as a whole sentence that names the holder (or you, on the owner's copy). Earlier tokens are unchanged (#1561).
