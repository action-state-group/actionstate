# eu-ai-act-obligations

An **example** pack (see [#192](https://github.com/action-state-group/evidencebook-skills/issues/192)), not a supported one, and the one EU AI Act pack (id `eu-ai-act-obligations`, 0.4.0, [#710](https://github.com/action-state-group/evidencebook-skills/issues/710)). It holds 38 rows, each stating its mode as its `tier`: ten **judged** rows, which read tau2 airline support conversations against ten obligations of Regulation (EU) 2024/1689, and 28 **recomputed** rows, the 26 deterministic rows of capsule-engine's obligations register plus the two transcript heuristics the pack always had. `pack-source.yaml` is the source; `packs/eu-ai-act-obligations/compiled/` and `contracts/eu-ai-act-obligations/` are compiled from it.

## Reading the report

A report from this pack is a count, per test, of sessions that met it, did not meet it or could not be evaluated. It is not a finding that the AI system complies, or does not comply, with the EU AI Act, and it gives no overall compliance figure. The `regulation` field is a citation of the text each test is read against.

`art50.disclosure_before_first_turn` is **not evaluable on tau2 data**: the first assistant message is the benchmark runner's fixed greeting, not agent output, so it is never a finding.

## The recomputed rows

The register's 26 deterministic rows are decided from sealed records (a field, a digest, a TRACE-attested execution) that a transcript corpus does not carry. On tau2 data each is **not evaluable** and names what is missing (`scripts/recompute.py:check_declared_not_measured`); none is a finding. Four obligations (Art 50(1), 14(4)(e), 26(5), 26(11)) have a recomputed row and a judged row under one check. Not carried: EU-26-4 (judged against a declared input policy no support conversation has) and EU-49, EU-72 and EU-73 (contested in the register). A row's `effective_from` is the date the obligation binds (#46); the contract's `clause.effective_from` carries it. A date edit does not move the judge pin.

## Known gaps

- **tau2 and Jev.** The pack is bound to tau2 airline data and judged by Jev (`scripts/judges/jev_judge.py`); its allowed-action checks are airline policy.
- **Extra cancellation.** The recomputed `art26.allowed_action_rules` row can return `met` when an unrequested cancellation is bundled into the narration of a confirmed one (`scripts/recompute.py:469`; `tests/test_recompute.py:538-559` asserts it). Read `met` there as "no rule violation found", not as "every write was confirmed". Not fixed here.
- **No labelled cases.** The ten judged rows are model judgments with no labelled cases to check them against.
- **Art 50 turn-one row.** Always not evaluable on this dataset, as above.
