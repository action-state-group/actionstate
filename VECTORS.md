# Vectors

The canonical index of the published vector corpus, by SDK verb, is
[agent-action-capsule's `VECTORS.md`](https://github.com/action-state-group/agent-action-capsule/blob/main/VECTORS.md).
This file lists only the sets this repository holds.

Vendored sets are byte for byte their upstream files; where a set carries a
`SHA256SUMS`, a test fails if a copy drifts from it. A commit names the
repository the set was taken from or written in.

The store's Go code and its tests live in capsule-evidence
([`go/store`](https://github.com/action-state-group/capsule-evidence/blob/85ee209df92fe596dbe6a251f4bd056dc1f121a7/go/store)). A Go test named below that is not in this
repository runs there, over its own copy of the set.

## Root module (`testdata/`)

| Path | What it is | Owning spec | Pinned commit | Read by |
|---|---|---|---|---|
| `testdata/evidence-request/` | the request draft's request, resolution and refusal vectors, spec-derived: `request.json` 33 cases in both bindings, `resolution.json` 19 (18 run; the one with no positional ordering is skipped), `refusal.json` 21; `unavailable-window.json` 35 (draft -02, read by Go only); `SHA256SUMS` is upstream's lines for these files | `draft-mih-agent-evidence-request-00` (agent-action-capsule `spec/`) | agent-action-capsule `vectors/evidence-request/`, last changed at `ee83efa5d0bc2096fc084ea232dfb62fc5cb03ee`, read at main `6cae247f0d9a82ee88a53d02022ed04a55aaabfa` (`unavailable-window.json` last changed at `d3bd61b`) | Go: `interop_vectors_test.go`, `interop_resolution_test.go`, `Example_joinTheLoop`, `ExampleBook_Respond`, `unavailable_window_test.go`; Rust: capsule-evidence `rust/capsule-emit-store/src/respond.rs` (`respond::vectors`); Python: capsule-evidence `python-store/tests/test_vectors.py` |
| `testdata/disclosure-pack/` | disclosure pack profile v0: valid and refused `policy` members, signed files with both digests, each earlier `policy` shape with its reading, and `policy_mismatch` cases; see its README | `docs/disclosure-pack-profile-v0.md` | this repository, written by its `generate.py`; expected results by hand | `python/tests/test_disclosure_pack_vectors.py` |
| `testdata/derivation/` | definition-digest derivations: identifiers and reply octets from a Go book | agent-action-capsule `spec/interop-profile-v0.md` (derivations, P-14) | capsule-evidence `eb3cc558581f242768a1aabc84fe2de5df0ca9f7` (`go/store/testdata/derivation/`), written by `TestDerivationVectors` | `interop_derivation_vectors_test.go`, `ExampleBook_Respond` |
| `testdata/refusal-interop/` | a refusal first signed by capsule-emit's Python `capsule_emit.evidence_request`, now removed; `generate.py` signs with agent-action-capsule's `agent_action_capsule.evidence_request.sign_refusal` (same body) | `draft-mih-agent-evidence-request-00` (refusals) | this repository at `2d50ccc2462649e308fd4e45b33617f8d5652665`; `generate.py` now signs with agent-action-capsule 0.13.0; the committed `refusal.json` is still the original capsule-emit-signed file (same -00 refusal shape, verified by `request_test.go`) | `request_test.go` |
| `testdata/shelf/cadence/` | the cadence tree and a witnessed chain written by capsule-cli's code (moved from `testdata/cadence` unchanged) | evidencebook#36 §2 (the cadence tree) | capsule-cli `7a6b1014afb559eeff799c29c2743da22f320334` (`internal/cli/deal_cadence.go`) | `cadence_tree_test.go`, `cadence_chain_test.go` |
| `testdata/shelf/` (`tree.json`, `script.json`, `after-write.json`, `after-continue.json`) | the shelf contract's byte vectors: the cadence's constructions and random draws, and a scripted shelf's dumps; see its README | evidencebook#254 §5 (`docs/design/254-shelf.md`) | this repository, written by `internal/shelfscript` (`EB_WRITE_SHELF_VECTORS=1`); `tree.json` by capsule-evidence's `go/store/shelf_vectors_test.go` | `TestShelfVectors`; the `shelf-interlock` CI job |
| `testdata/shelf/correlation.json` | records carrying each correlation member, both or none, and the records each identifier answers with | `draft-mih-agent-evidence-request-01` section 3.1.1 | capsule-evidence `9f5cd6ce9748426d310aab2b22fb92a858a3921f` (`go/store/testdata/shelf/correlation.json`), written by `TestShelfCorrelationVectors` | `rust/interop/tests/shelf_vectors.rs`, `rust/interop/tests/membook_correlation.rs` |
| `testdata/row-status/` | term row status cases: each input (a row, its dates, both sides' statements, disputes, rulings, remedies) with the status written by hand from the rule, and inputs every reader refuses | evidencebook#461 acceptance 6 (the rule is stated in `deal/go/rowstatus/rowstatus.go`) | this repository; the expected results are written by hand, never computed | `deal/go/rowstatus` (`rowstatus_test.go`); the Rust crate `actionstate-deal`'s `tests/row_status_vectors.rs`; `deal/python/tests/test_row_status.py` |
| `testdata/shelf/facts/` | the entry documents of a shelf log of book facts (a book fact, a journal fact, a stamp entry, the format-switch marker), their entry ids and openings, which audience may have which opening, and openings that must be refused | evidencebook#461 (`docs/design/461-shelf-facts.md` section 2) | this repository, written by `shelf_facts_vectors_test.go` (`EB_WRITE_SHELF_VECTORS=1`) | `TestShelfFactVectors`; capsule-evidence's `rust/capsule-emit-store/tests/shelf_facts_vectors.rs` and `python-store/tests/test_shelf_facts.py`, over its own copies |
| `testdata/legacy-citation-purpose/` | a book and a bundle written by the previous record writer, which put link types in `references[].citation_purpose` | agent-action-capsule registry conformance (agent-action-capsule#241, merged at `7fabe9a5c3fe2efbeb45ac4b222f0021455acf7f`) | this repository at `281d7b052bf772c9e3d4ce71be7ceff983532979`, written by `test/interop/capsules` against `book.go` at `db4e312` | `citation_purpose_test.go` |
| `testdata/admission-baseline/` | `admission-baseline@1`'s compiled pack (`pack-definition.json`) and its 30 cases (`cases.json`): an evaluator input and the decision expected for each, written by hand; `PROVENANCE.json` holds the SHA-256 of both files | admission pack profile v0 (evidencebook-skills#51) | capsule-engine `conformance-vectors/admission/v0/admission-baseline-1.0.0/`, taken at main `ebc0e4949e35a89ede9c0116411ff355103b65e6` (from evidencebook-skills `a24b28f5b77212c77cdc92f8c394ca8df47bef55`), byte for byte | `Example_admitAPeer` (`deal/go/agentact/example_admit_test.go`) |
| `testdata/admission-node-baseline/` | `admission-node-baseline@1`'s compiled pack (`pack-definition.json`); `PROVENANCE.json` holds its SHA-256 | admission pack profile v0 (capsule-engine#276) | capsule-engine `conformance-vectors/admission/v0/admission-node-baseline-1.0.0/`, taken at main `ebc0e4949e35a89ede9c0116411ff355103b65e6` (from evidencebook-skills `9195d9e37bac117af048fae45a9e465c1b8db5d4`), byte for byte; the node baseline's cases are not copied (capsule-engine `conformance-vectors/admission/v0/cases.json`, `node-baseline-*`) | `admitMeshNode` in `Example_staple` (`deal/go/agentactexample/example_mesh_history_test.go`) |
| `testdata/asker-limits/` | requester answer size, depth, item, receipt and witness limits (`limits.json`, `witness.json`) | evidencebook#209 (`docs/design/206-evidence-request-attacks.md`) | this repository | capsule-evidence `go/store` (over its own copy) |
| `testdata/deal-v1/` | `x-deal-v1` deal profile vectors (authorization, agreed-at, case-gather, decline, forked-finals, holder, own-words, pair-names, payment, rawjson, report, report-bundle, sharing, etc.) | `deal/go/dealprofile/x-deal-v1/PROFILE.md` | this repository | `deal/go/dealprofile/xdealv1/*_test.go`, `deal/rust/tests/deal_v1_*.rs`, `deal/python/tests/test_deal_v1*.py` |
| `testdata/dispute-readiness/` | card-network dispute readiness evaluation cases (`cases.json`) | Visa Core Rules (24 October 2026) | this repository | `deal/go/readiness/cases_test.go` |
| `testdata/history-card-2/` | `history_card/2` sampled cadence staple vectors (`staples.json`) | `draft-mih-agent-evidence-request-03` (`history_card/2`) | this repository | `deal/go/internal/deal/rules_received_history_test.go`, `deal/rust/tests/standard_history.rs` |
| `testdata/live16-ask/` | sealed requests and replies from `evidence-network/loop` (`live-16 07-ask`) | `testdata/live16-ask/README.md` | `evidence-network/loop` (`2c9365b5a756315348c3eb5abd608881ec0229de`) | `report/go/internal/book/evidence_request_test.go` |
| `testdata/mesh-history/` | Mesh node `service_history/1` (`inference-service-history/0`) definition (`service-history-1.json`) | `testdata/mesh-history/README.md` | `Mesh-LLM/capsules-plugin` (`derivations/service-history-1.json`, SHA-256 `cbc96d80...`) | `deal/go/agentactexample/example_mesh_history_test.go`, `rust/interop/tests/mesh_history.rs` |
| `testdata/placement/` | `placement` and `placed_records` header validation vectors (`headers.json`) | evidencebook#1325 (`docs/design/1325-placed-case-records.md`) | this repository | capsule-evidence `go/store` (over its own copy) |
| `testdata/standard-history-card/` | `counts-by-kind-card.json` byte copy from `agent-action-capsule` `go/v0.36.0` | `testdata/standard-history-card/SOURCE.md` | agent-action-capsule `go/v0.36.0` | `internal/plugin/standardhistoryhost/host_test.go` (`TestCountsByKindCardCopy`) |
| `testdata/standard-history-respond/` | `standard_history/1` responder reply-octet vectors (`vectors.json`) | `spec/standard-history-v0.md` | capsule-evidence `go/store/interop_standard_history_vectors_test.go` (`TestStandardHistoryRespondVectors`) | `rust/interop/tests/standard_history.rs`, `deal/python/tests/test_standard_history_host.py` |
| `testdata/staple/` | `standard_history/1` and `/3` card-check verdicts and staple fixtures (`card-check.json`, `staple-3.json`, `staples.json`) | `spec/standard-history-v0.md` | this repository (`EB_WRITE_CARD_CHECK_VECTORS=1`) | `internal/plugin/standardhistory/card_check_vectors_test.go`, `internal/plugin/standardhistoryhost/host_test.go`, `deal/go/agentact/example_admit_test.go`, `report/go/internal/book/history_check_test.go`, `deal/rust/tests/standard_history.rs`, `deal/python/tests/test_standard_history_card_check_vectors.py`, `deal/python/tests/test_standard_history_host.py`, `deal/python/tests/test_evidence.py` |
| `testdata/subject/` | subject convention v0 bundle and admission vectors (`admission.json`, `*.json`) | `docs/PRD-EVIDENCE-INTEROP.md` (evidencebook#1012) | capsule-evidence `go/store` (`TestSubjectVectors`, `TestSubjectAdmissionVectors`) | `test/interop/subject/diff.py`, `rust/interop/src/bin/subject.rs` |
| `testdata/time-marker/` | record `evidence_time_marker` vectors (`index.json`, `*.json`) | evidencebook#1325 (`docs/design/1325-placed-case-records.md`) | this repository | capsule-evidence `go/store` (over its own copy) |
| `testdata/x-deal-v1-mldsa/` | `x-deal-v1` ML-DSA signature and payment vectors (`vectors.json`, `payment.json`) | `deal/go/dealprofile/x-deal-v1/PROFILE.md` | this repository | `deal/go/dealprofile/xdealv1/{mldsa,payment_mldsa}_test.go`, `deal/go/test/interop/deal-v1/diff.py`, `deal/rust/tests/deal_v1_vectors.rs`, `deal/python/tests/test_deal_v1_mldsa.py` |

## Report module (`report/go/testdata/`)

| Path | What it is | Owning spec | Pinned commit | Read by |
|---|---|---|---|---|
| `report/go/testdata/presentation/` | report pages `capsulectl book report build` writes, with their bundles | presentation contract v0 | capsule-cli `cli/testdata/presentation/`, last changed at `62d569d79b23b56a874c8db9ad8f9c1e159095de` | `report/example_test.go` (`ExampleBuild`), `report/report_test.go` |
| `deal/go/checkplugin/check-plugin-vectors/` | check-plugin inputs, results and invalid results | `check-plugin/v0` (capsule-evidence's `CHECK-PLUGIN.md`) | moved from `capsule-cli/schemas/` (#3310) | `check_plugin_test.go`, `answer_test.go` |
| `report/go/testdata/book-form-bundle.json` | a book-form Result-root bundle as `disclose` writes it | Evidence Bundle v2; Evidence Result v0 | this repository's `report/go/scripts/bookdemo/testdata/own-capsule-bundle.json`, byte for byte | `ExampleSealPage` |
| `report/go/testdata/incomplete-payload-bundle.json` | a payload-form bundle with no checkpoint or producer signatures | Evidence Bundle v2 | this repository's `report/go/internal/book/testdata/result/result-root-bundle.sealed.json`, byte for byte | `report/report_test.go` (`TestBuildRendersNothingForAnIncompleteBundle`) |

## Sets held in capsule-evidence

| Path | What it is | Owning spec | Pinned commit | Read by |
|---|---|---|---|---|
| capsule-evidence `go/store/testdata/doctor/` | doctor cases: a book as a scenario and the findings both implementations give, plus probe cases for the two checkpoint ask forms; only Go has disclosure-pack rows, `off` probe states, `setting_*` rows and the `standard_history/1` compare summary; only Rust has host-verified controller binding and commitment results and facts that were not supplied; see its README | Go `Book.Doctor`; Controller Binding v0; `draft-mih-agent-evidence-request-05` (history card) | capsule-evidence `2ef62bc740237eb0aecbf31deb8ca82faede2258`, findings written by `TestDoctorSharedCases` | `go/store/doctor_test.go`; `rust/capsule-emit-store/src/doctor/tests.rs` |

## Checked in CI from other repositories

CI also runs sets it does not vendor, from agent-action-capsule's default branch
head at run time (each job records the commit): the interop profile's conformance
vectors and registry conformance.

The interop profile's vectors, counted at agent-action-capsule `f01e887eb20c`: 85
under `evidence-interop/3`. A responder's replies are run or mutated against them;
the rest are skipped, and none fail.

| Responder | Passed, skipped | Run by |
|---|---|---|
| Go | 36, 49 | `ci.yml` job `interop-profile`, `test/interop/responder` |
| Python | 28, 57 | `ci.yml` job `python`, `test/interop/python-evidencebook/responder.py` |
| Rust | 28, 57 | `rust.yml` job `interop`, `rust/interop/src/bin/responder.rs` |

Python and Rust also skip the 8 A2A and MCP carriage cases: they answer over the
native binding only.

## Company-side sets (`testdata/`, moved from agent-action-capsule)

The company's specs (`spec/`) and their vector sets, moved here from agent-action-capsule
([agent-action-capsule#853](https://github.com/action-state-group/agent-action-capsule/issues/853)): byte for byte agent-action-capsule `vectors/<set>/` at
`8fc903a2719bd2ef2c39d7690021994dd8d38040` (for `judge` the JSON; its README is rewritten for this repository; `personal-history-basic-v0` at `c37f241b`; `viewer-core-text` has since dropped its `failed` banner case, evidencebook#1554), each with its own `SHA256SUMS`. `scripts/check_vector_index.py` checks every set's
checksums and case count (17 sets, 606 cases) and that this table lists it; the `company-specs` job of `ci.yml` runs it with the tests. The verifier libraries (`go/`, `python/agent_action_capsule`, `rust/agent-action-capsule`, `ts/src`) stay in agent-action-capsule; the tests and generators here import them.

| Path | What it is (cases) | Owning spec | Read by |
|---|---|---|---|
| `testdata/judge/` | judge record family fixtures, 29 | `spec/judge-record-family-v1.md` | `schemas/check_judge_record_examples.py`, `schemas/generate_judge_examples.py` |
| `testdata/judgment/` | `x-judgment-v1` extension, 5 | `spec/judgment-extension-v1.md` | `schemas/check_judgment_extension_examples.py`, `python/tests/test_judgment_extension_vectors.py` |
| `testdata/deal-reconcile-v0/` | Deal Reconcile Contract (`ec:deal-reconcile@1`), 14 | `spec/deal-reconcile-contract-v0.md` | `python/tests/test_deal_reconcile_v0_vectors.py`, `docs/GUIDE.md` |
| `testdata/evidence-dataset/` | dataset plans and datasets, 32 | `spec/evidence-plan-ir-v0.md` §5.1, §6.2 | `go/vectors/evidenceplan/` in capsule-evidence, `schemas/check_evidence_dataset_examples.py` |
| `testdata/viewer-core-text/` | the verification display's fixed text, 24 | `spec/verification-display-v0.md` §6.1, §6.2 | `ts/test/verification-states.test.ts` |
| `testdata/history-frame-v0/` | history frame counting tables and wording packs, 21 | `spec/history-frame-v0.md` | `python/tests/test_history_frame_v0_vectors.py` |
| `testdata/standard-history-v0/` | `standard_history/1` to `/9` cards, 182 | `spec/standard-history-v0.md` | `internal/plugin/standardhistory/`, `deal/python/tests/test_standard_history_v0_vectors.py` |
| `testdata/standard-history-reader/` | the reference checks' input handling, 31 | `spec/standard-history-v0.md` §6 | `internal/plugin/standardhistory/`, `deal/python/tests/test_standard_history_reader_vectors.py` |
| `testdata/card-registration-v0/` | card registration, 49 | `spec/standard-history-v0.md` §13 | `python/tests/test_card_registration_v0_vectors.py`, `ts/test/card-registration-vectors.test.ts`, `report/go/internal/book/card_test.go`, `go/vectors/witness/card_vectors_test.go` in capsule-evidence, `deal/rust/tests/card_registration_vectors.rs` |
| `testdata/personal-history-basic-v0/` | Personal Agent History, Basic, 23 | `spec/personal-agent-history-profile-v0.md` | `go/vectors/personalhistorybasic/` in capsule-evidence, `test/interop/personal-history/` (the published `producer/main.go` is frozen and still imports the retired root module; the live program must reproduce `responder-run.json` byte for byte; `test/interop/python-evidencebook/personal_history.py` and `rust/interop/src/bin/personal-history.rs` reproduce it too), `python/tests/test_personal_history_basic_v0_vectors.py`, `python/tests/test_personal_history_outcome_v0_vectors.py` |
| `testdata/personal-history-outcome-v0/` | Personal Agent History, Outcome, 29 | `spec/personal-agent-history-outcome-v0.md` | `go/vectors/personalhistoryoutcome/` in capsule-evidence, `python/tests/test_personal_history_outcome_v0_vectors.py` |
| `testdata/inference-service-history-v0/` | inference-service history profile, 28 | `spec/inference-service-history-profile-v0.md` | `go/vectors/inferencehistory/` in capsule-evidence, `deal/rust/tests/inference_history_*.rs`, `python/tests/test_inference_service_history_v0_vectors.py` |
| `testdata/inference-service-history-verdicts-v0/` | the `verdict_counts` member, 15, and the `/4` `receipt_audit_counts` member, 36 (`receipt-audit-vectors.json`), 51 | `spec/inference-service-history-profile-v0.md` §5.3, §5.4 | `go/vectors/inferencehistory/` in capsule-evidence, `deal/rust/tests/inference_history_*.rs`, `python/tests/test_inference_service_history_verdicts_v0_vectors.py` |
| `testdata/inference-service-history-v1/` | `inference-service-history/1`, 13 | `spec/inference-service-history-profile-v0.md` §6.2 | `go/vectors/inferencehistory/` in capsule-evidence, `deal/rust/tests/inference_history_*.rs`, `python/tests/test_inference_service_history_v1_vectors.py` |
| `testdata/inference-service-history-v2/` | `inference-service-history/2`, 28 | `spec/inference-service-history-profile-v0.md` §6.2 | `go/vectors/inferencehistory/` in capsule-evidence, `deal/rust/tests/inference_history_*.rs`, `python/tests/test_inference_service_history_v2_vectors.py` |
| `testdata/inference-service-history-v2-base/` | the base cases under `/2`, 28 | `spec/inference-service-history-profile-v0.md` §9.6 | `go/vectors/inferencehistory/` in capsule-evidence, `deal/rust` |
| `testdata/inference-service-history-v3/` | `inference-service-history/3`, 19 | `spec/inference-service-history-profile-v0.md` §5.2, §8.2, §9.7 | `python/tests/test_inference_service_history_v3_vectors.py` |
| `testdata/adapters-x402/` | the x402 adapter corpus the Outcome test reads, a byte copy of agent-action-capsule `vectors/adapters/x402/` (which stays there); not one of the moved sets | `spec/personal-agent-history-outcome-v0.md` | `go/vectors/personalhistoryoutcome/` in capsule-evidence |
