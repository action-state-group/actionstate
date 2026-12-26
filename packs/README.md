# Packs

One directory per pack. `catalog.json` lists every one with its scope, pinned `definition_digest` and label;
`compiler/check_catalog.py` holds it to the packs themselves.

The six engine packs (`airline-engagement`, `everyday`, `inference`, `payments-safety`, `seller`,
`standard-vendor`; scope `live`) are authored here. `engine/go/packs` and
`engine/python/capsule_engine/packs/catalog` hold generated copies, written and checked by
`engine/scripts/generate_go_packs.py`.

Two pairs have alike names:

- `asg/everyday` (`everyday/`) is the live rules the guard runs before a payment acts; `asg/everyday-rules`
  (`everyday-rules/`) is an after-the-fact report over what was done.
- `asg/inference` (`inference/`) is the live rules at a model call; `inference-deals` (`inference-deals/`)
  is an after-the-fact report over inference deals.

`dispute-readiness` (`scope: deal`, `evaluator: dispute_readiness`) is read by `deal/go/readiness`; its scripted deals
are `testdata/dispute-readiness/cases.json`.
