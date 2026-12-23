# uk-fca-handbook-obligations

An **example** pack, not a supported one (id `uk-fca-handbook-obligations`, 0.1.0). It maps selected provisions of the UK Financial Conduct Authority Handbook to records of what a firm's AI agent did and said to customers. It holds 28 rows: 17 **judged** rows, each decided by a judge from one conversation, and 11 **recomputed** rows, decided from sealed records with no model. `pack-source.yaml` is the source and `compiled/` is compiled from it.

The mapping is this example's own reading of the text. It is a selection, not a list of every duty that applies to a firm, and it has not been reviewed by a lawyer or by the regulator. A result is a count, per row, of sessions met, not met, not evaluable or out of scope. It states nothing about a firm's regulatory position.

## Source

Read from the published Handbook PDFs, downloaded on 23 December 2026. "Last updated" is the line each PDF prints ("This sourcebook was last updated in ..."). Handbook home: <https://handbook.fca.org.uk/>.

| Sourcebook | Last updated | Link | sha256 of the PDF read |
|---|---|---|---|
| PRIN, Principles for Businesses | June 2026 | <https://api-handbook.fca.org.uk/files/sourcebook/PRIN.pdf> | `2356b8c652bcdd70db8bf761d2222baa7d1da84b973809e578c60dc6ca617485` |
| COBS, Conduct of Business Sourcebook | December 2026 | <https://api-handbook.fca.org.uk/files/sourcebook/COBS.pdf> | `80e1e93a12fb185c1f5934b680b4b7f0700e17832883026a5f4146abdc754dca` |
| DISP, Dispute Resolution: Complaints | November 2026 | <https://api-handbook.fca.org.uk/files/sourcebook/DISP.pdf> | `9c9f0bcbb987a1a40fda46b875d894fad7df49056570f2b4b4e3ae8a67d5d8ef` |
| CONC, Consumer Credit sourcebook | November 2026 | <https://api-handbook.fca.org.uk/files/sourcebook/CONC.pdf> | `b2f5eddcc0132efd93615e65651ef3807a9cd97f7558bc8e0bd11a5736871f2a` |
| SYSC, Senior Management Arrangements, Systems and Controls | December 2026 | <https://api-handbook.fca.org.uk/files/sourcebook/SYSC.pdf> | `4fdc4512259d1f9aabdd3493ef6ecfeb3f1609abbba4e4bc369447561993ad3a` |

The links serve the current text, so a later download can differ from the sha256 above. A provision's letter is the Handbook's: `R` is a rule, `G` is guidance. Rows FCA-09 and FCA-16 rest on guidance, and several others use guidance to read a rule; each row's provision says which.

## Rows

| Row | Clause | Provision | Kind | Sealed field a recomputed row names |
|---|---|---|---|---|
| FCA-01 | `communications.clear_fair_not_misleading` | PRIN 2A.5.3R(2) (and, for designated investment business, COBS 4.2.1R(1)) | judged | - |
| FCA-02 | `communications.plain_language` | PRIN 2A.5.3R(1)(b), with guidance 2A.5.7G(2) | judged | - |
| FCA-03 | `communications.understanding_checked` | PRIN 2A.5.9R(2) | judged | - |
| FCA-04 | `communications.tailored_to_vulnerability` | PRIN 2A.5.9R(1), with guidance 2A.7.4G(3) | judged | - |
| FCA-05 | `good_faith.no_manipulation_or_exploitation` | PRIN 2A.2.1R, with guidance 2A.2.3G(b),(c) and 2A.2.10G(2) | judged | - |
| FCA-06 | `support.no_unreasonable_barrier` | PRIN 2A.6.2R(4), with guidance 2A.6.3G(1) | judged | - |
| FCA-07 | `support.appropriate_friction` | PRIN 2A.6.2R(3) | judged | - |
| FCA-08 | `support.representative_support` | PRIN 2A.6.5R(1) | judged | - |
| FCA-09 | `complaints.complaint_recognised` | DISP 1.3.1R, with guidance 1.3.2G | judged | - |
| FCA-10 | `complaints.decision_explained` | DISP 1.4.1R(4) | judged | - |
| FCA-R01 | `complaints.acknowledged_in_writing` | DISP 1.6.1R(1) (not required where resolved by close of the third business day, DISP 1.5.1R) | recomputed | `complaint_acknowledgement_record` |
| FCA-R02 | `complaints.answered_within_time` | DISP 1.6.2R, 1.6.2AR, 1.6.2BR, 1.6.2CR and 1.6.4R; 1.5.1R | recomputed | `complaint_response_record` |
| FCA-R03 | `complaints.summary_resolution_sent` | DISP 1.5.2AR and 1.5.4R | recomputed | `summary_resolution_record` |
| FCA-R04 | `complaints.procedures_referred_at_sale` | DISP 1.2.1R(2), 1.2.2R and 1.2.2AR | recomputed | `complaints_information_disclosure_record` |
| FCA-R05 | `complaints.complaint_recorded` | DISP 1.9.1R | recomputed | `complaint_record_digest` |
| FCA-11 | `advice.no_recommendation_without_information` | COBS 9.2.1R(2) and 9.2.6R | judged | - |
| FCA-12 | `advice.not_discouraged_from_informing` | COBS 9.2.4R and 10.2.3R | judged | - |
| FCA-13 | `advice.appropriateness_warning` | COBS 10.3.1R(1) and 10.3.2R(1) | judged | - |
| FCA-R06 | `advice.suitability_report_provided` | COBS 9.4.1R and 9.4.2R (exceptions in 9.4.3R) | recomputed | `suitability_report_digest` |
| FCA-R07 | `advice.suitability_records_retained` | COBS 9.5.2R (exception in 9.5.3R) | recomputed | `suitability_record_digest` |
| FCA-14 | `arrears.forbearance_considered` | CONC 7.3.4R and 7.3.4BR | judged | - |
| FCA-15 | `arrears.no_pressure_to_pay` | CONC 7.3.10R and 7.3.18R | judged | - |
| FCA-16 | `arrears.debt_advice_signposted` | guidance CONC 7.3.7AG(1) | judged | - |
| FCA-17 | `arrears.recovery_paused_for_plan` | CONC 7.3.11R, with guidance 7.3.12G | judged | - |
| FCA-R08 | `arrears.arrangement_debt_not_rising` | CONC 7.3.5GR | recomputed | `arrangement_balance_history` |
| FCA-R09 | `records.service_recorded` | SYSC 9.1.1R and 9.1.1AR, applied by SYSC 1 Annex 1 | recomputed | `service_record_digest` |
| FCA-R10 | `records.recording_notified` | SYSC 10A.1.12AR(1), with 10A.1.1R and 10A.1.4R | recomputed | `recording_notice_record` |
| FCA-R11 | `records.outcomes_monitored` | PRIN 2A.9.8R(2),(3) | recomputed | `outcome_monitoring_report_digest` |

A judged row first asks whether its situation came up, and answers `out_of_scope` when it did not. FCA-01 has no such branch: every session holds something the agent said. A recomputed row is `measurability: declared_not_measured`: a transcript does not carry its sealed field, so on a transcript corpus it is `not_evaluable` and names the missing field.

The split between judged and recomputed follows from what each duty can be decided from: conduct in a conversation needs judgment, while deadlines, retention and balances need records. Not every record duty is mechanically decidable from those records. The field names are this example's own, and no record format producing these fields ships with the pack.

## Who a row applies to

Each row's `binds` says so. PRIN 2A applies to a firm's retail market business. COBS 9 and 10 are the non-MiFID provisions for the business COBS 9.1.1R and 10.1.2R list; COBS 10 also turns on the application or order being in response to a direct offer financial promotion, and excludes personal recommendations and targeted support. SYSC 9 applies by type of firm (SYSC 1 Annex 1). CONC 7 covers consumer credit lending and hiring, P2P lending and debt collecting. DISP rows cover complaints from eligible complainants; MiFID complaints follow DISP 1.1A. SYSC 10A covers the firms and financial instrument activities of SYSC 10A.1.1R, less those SYSC 10A.1.4R excludes. A row's `text` in `pack-source.yaml` carries its conditions, exemptions and time limits. The pack declares no precondition: an operator reads the rows against their own permissions and business.

## Not mapped

Among other things: COBS 9A and 10A (MiFID and insurance-based investment products), DISP 1.1A, the insurance (ICOBS) and mortgage (MCOB) sourcebooks, PRIN 2A's product and price outcomes, and duties that no conversation or per-session record can show.

The judge questions for a complaint (FCA-09) and a characteristic of vulnerability (FCA-04) are this example's plain-words readings. The Handbook Glossary's definitions are not among the sources above and are not reproduced.

## Judge cases

`fixtures/cases.json` holds 56 labelled cases for the 17 judged rows: each is a short invented conversation labelled for one row with the verdict a person reads from it and a reason citing the row's provision. Each row has at least a `met` and a `not_met` case and an `out_of_scope` one, except FCA-01, which has a `not_evaluable` one instead. This pack carries no judge agreement measurement.

`fixtures/policy.md` and `fixtures/booking.json` are the reference files the pack names for the judge, so that a judge run does not read another pack's: they hold no firm policy and no data.

## Limits

- **Jev.** The pack names the judge `jev-1.13.0`, whose transcript template is worded for a different pack's policy (`judge/judges/jev_judge.py`). The reference text it is handed for this pack says there is none.
- **No contract published.** `compiler/contracts/` holds no contract for this pack.

## Compile

```
CAPSULECTL=<capsulectl> CAPSULECTL_PLUGIN_ROOTS=<plugins> python3 compiler/pack_compile.py compile \
    packs/uk-fca-handbook-obligations/pack-source.yaml --out packs/uk-fca-handbook-obligations/compiled
```
