### Added: x-deal-v1 row kinds and returns in the records and the status value

- `dealprofile/xdealv1`, the Rust `evidencebook_deal::v1` and the Python `evidencebook_deal.v1` read a term row's optional `kind` and a return or receipt's optional `answers`; the schema allows `answers` only on the four return acts (#1916).
- The status value carries each row's `kind` and the deal's `returns`: the buyer's returns and the seller's receipts, paired only when one names the other in `answers`, never by position. `testdata/deal-v1/status/vectors.json` adds the cases `row-kinds-and-returns` and `row-kinds-and-returns-held-by-the-seller`.
- `deal.PerformIn` gains `Answers`, sealed in the perform body; an act that is not a return or a receipt is refused with it.
