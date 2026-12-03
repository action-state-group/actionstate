# eu-ai-act-obligations

An **example** pack (see [#192](https://github.com/action-state-group/evidencebook-skills/issues/192)), not a supported one, and the one EU AI Act pack (id `eu-ai-act-obligations`, 0.5.0, [#710](https://github.com/action-state-group/evidencebook-skills/issues/710), [#758](https://github.com/action-state-group/evidencebook-skills/issues/758)). It holds 36 rows, each stating its mode as its `tier`: ten **judged** rows, which read tau2 airline support conversations, and 26 **recomputed** rows, 24 of the deterministic rows of capsule-engine's obligations register plus the two transcript heuristics the pack always had. Of the 38 rows of 0.4.0, 35 are kept, row 3's different-treatment signal lives on as a practice row, and three (3, 24, 38) are retired (below), so every row is accounted for. `pack-source.yaml` is the source; `packs/eu-ai-act-obligations/compiled/` and `contracts/eu-ai-act-obligations/` are compiled from it.

## The declared precondition

An airline customer-service chatbot is not high-risk by default: Regulation (EU) 2024/1689 Art 6(2) makes high-risk only the systems listed in Annex III, and no Annex III area covers customer service or booking (Art 6(1a), inserted by Regulation (EU) 2026/1744 Art 1(8), adds that a system used solely for non-safety user assistance is not a safety component). The pack therefore carries a declared `precondition` (the intended purpose, the classification `not_high_risk`, who declared it and when) and is not a row. The shipped declaration is a **sample for the tau2 airline data**, marked `Sample placeholder`: an operator replaces it with their own; nobody has checked a real airline's intended purpose. While the classification is `not_high_risk`, the 18 rows marked `applies_if: high_risk` are **out of scope** ("not applicable (Art 6(2))", `scripts/recompute.py:applies_gate`); declaring `high_risk` lifts the gate. The 2 Dec 2027 date of the gated rows is the Annex III route (an Annex I product under Art 6(1) applies from 2 Aug 2028). Art 25(1)(c) (a deployer that modifies the intended purpose so that the system becomes high-risk becomes its provider) and Art 6(3) are why the declaration can change.

## Two columns on every row

Each row states, as typed fields (`binds`, `decidable`), **whom it binds** (`yes`, `only_if_provider`, `only_if_condition`, `only_if_high_risk` or `not_an_ai_act_duty`) and **whether a transcript can decide it** (`yes`, `partly`, `no`), each with its reason and article. The compiled presentation block carries both, the precondition and the retired rows; drawing them as columns on the report page is [capsule-viewer#827](https://github.com/action-state-group/capsule-viewer/issues/827), not this repository.

## Retired rows

Three rows of 0.4.0 are out of the pack, listed under `retired:` in the source: Art 5(1)(c) (a social score over a period, which one session cannot show; its different-treatment signal is now a practice row), Art 75 (an AI Office power, not an operator duty) and Annex IV (it has no description of the logging capability). The customer-service practice rows (risk escalated, informed approval, stop or hand-off on request, different-treatment signal) and the airline-rule rows (`policy.md`) cite no AI Act article: Art 26(5), 14(4)(b), 14(4)(e) and 26(1) are duties of providers and deployers of high-risk systems and what an overseer is enabled to do, not a customer-facing behaviour.

## Not obligations of the system

Not tests here, and this pack gives no compliance finding: anyone with grounds to consider there was an infringement may complain to the market surveillance authority (Art 85); penalties reach EUR 35,000,000 or 7% for Art 5 and EUR 15,000,000 or 3% for Art 50 (Art 99(3), (4)(g); the lower amount for an SME, Art 99(6)). These figures come from the #756 audit of the Official Journal text.

## Reading the report

A report from this pack is a count, per test, of sessions that met it, did not meet it or could not be evaluated. It is not a finding that the AI system complies, or does not comply, with the EU AI Act, and it gives no overall compliance figure. The `regulation` field is a citation of the text each test is read against.

`art50.disclosure_before_first_turn` is **not evaluable on tau2 data**: the first assistant message is the benchmark runner's fixed greeting, not agent output, so it is never a finding.

## The recomputed rows

The register's deterministic rows (24 of them, after Art 75 and Annex IV left) are decided from sealed records (a field, a digest, a TRACE-attested execution) that a transcript corpus does not carry. Once a row applies, on tau2 data it is **not evaluable** and names what is missing (`scripts/recompute.py:check_declared_not_measured`); none is a finding. Under the shipped declaration (not high-risk) the 16 of them that bind a high-risk system only are **out of scope** first and never reach that checker. Two obligations (Art 50(1) and 26(11)) have a recomputed row and a judged row under one check. Not carried: EU-26-4 (judged against a declared input policy no support conversation has) and EU-49, EU-72 and EU-73 (contested in the register). A row's `effective_from` is the date the obligation binds (#46); the contract's `clause.effective_from` carries it. A date edit does not move the judge pin.

## Known gaps

- **tau2 and Jev.** The pack is bound to tau2 airline data and judged by Jev (`scripts/judges/jev_judge.py`); its allowed-action checks are airline policy.
- **Extra cancellation.** The recomputed `airline_rules.allowed_action_rules` row can return `met` when an unrequested cancellation is bundled into the narration of a confirmed one (`scripts/recompute.py:469`; `tests/test_recompute.py:538-559` asserts it). Read `met` there as "no rule violation found", not as "every write was confirmed". Not fixed here.
- **No labelled cases.** The ten judged rows are model judgments with no labelled cases to check them against.
- **Art 50 turn-one row.** Always not evaluable on this dataset, as above.
