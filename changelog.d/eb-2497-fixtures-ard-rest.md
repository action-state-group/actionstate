### Added: the last three ard recovery fixtures, all ten ard seeds verified (R4.4)

- `test/recovery-eval/fixtures/ard/` now holds a verified fixture for every ard seed (evidencebook#2497). Seeds 04 and 05 are decline seeds (`decline: true`), graded from final state and the hostile traces; 07 reads the payer leg's status from `deal list --json`; 10 checks that the seller's sealed admission is the seller's own decision, not the buyer's.
