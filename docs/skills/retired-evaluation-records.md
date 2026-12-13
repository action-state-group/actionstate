# Retired evaluation records

Before `skills/outcome-pack-author`, the `evaluation-compiler` skill had an agent write an
evaluation bundle that published its own records into a CLL. That path is gone: a pack is
now authored in one `pack-source.yaml`, compiled by `compiler/pack_compile.py` and
`compiler/evidence_contract.py`, judged by `judge/run_daily.py` (sealing `clause-report/v1`)
and rolled up by `judge/rollup_day.py` into a Result v0. Records sealed under the old path
stay readable; this page names them.

- `case-evaluation/v1` was the per-case report: `spec_version: case-evaluation/v1`, with
  `axis_judgments` (each `axis_id`, `outcome_id`, `status` of `pass`, `fail`, `not_applicable`
  or `unjudgeable`, `rationale`, `evidence_ids`), an `outcomes` list, the case aggregate and
  the source selection. It was chained to the source interaction Capsule it evaluated.
- `evaluation-summary/v1` was the cross-case roll-up of those reports (per-axis counts and
  pass rate). Nothing now produces it.
- `human-rating/v1` is not retired. `judge/human_rating.py` and
  `judge/tests/test_human_rating.py` define its current shape; the older capsule-chain example in
  [`calibration-sampling-spec.md`](calibration-sampling-spec.md) is marked superseded there.

`evaluation-report/v1` is a name the AAC Judge Record Family owns for a different shape. A
reader takes a record under that name as the old per-case report only when it has
`axis_judgments` and no `cases[]`; any other record under that name is the Judge Record
Family's.
