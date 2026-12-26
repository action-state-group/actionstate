- A holder's stand-alone keep copy of an x-deal-v1 deal carries their own words (`book.words`):
  the intent the agreement cites and their approvals, refusals included, each with the journal
  record that commits to it and that record's inclusion under a checkpoint signed by the
  agreement's `checkpoint_key`. No other copy and no settlement report carries it, and a reader
  refuses one that does. A reader of an earlier release refuses such a keep copy by name
  (actionstate#3405).
  The Go, Rust (`verify_report_bundle`, `verify_words`) and Python readers check the same vectors
  (`testdata/deal-v1/own-words/`). Rust `actionstate-deal` now depends on
  `checkpointed-local-log` 0.9.0 (the version the store resolves to; the two move together) and
  `base64`.
