<!-- SPDX-License-Identifier: Apache-2.0 -->
# Failed x-deal-v1 copies

Four edits of [`../buyer-paid/keep-copy.bundle.json`](../buyer-paid/keep-copy.bundle.json), written by [`make_failures.py`](make_failures.py) (deterministic: `python3 make_failures.py <dir>` rewrites the four bundles byte for byte) for capsule-viewer#557. Each `<name>.verify.json` is what `capsulectl deal verify --bundle <name>.bundle.json` printed (capsulectl v0.1.1, commit 129a80f3; exit status 1, verdict INVALID). Synthetic parties and generated test keys, as in `buyer-paid`.

| Copy | The edit | What capsulectl reported |
|---|---|---|
| `tampered` | The payment record's amount changed from 4500 to 450 minor units after sealing. | `producer_signatures`, `graph_closure` and `per_record_membership` fail; `checkpoint` passes. |
| `missing-step` | The payment record (step 2 of 3) dropped and its digest removed from the completeness certificate. | `interval_coverage`, `graph_closure` and `per_record_membership` fail. |
| `dropped-step` | The same record dropped, the certificate left as it was. | `graph_closure` and `per_record_membership` fail; `interval_coverage` passes, so no cause is named. |
| `failed-countersign` | One hex digit of the counterparty half's first record signature changed. | The x-deal-v1 entry fails with `counterparty_half` failed; the bundle's own checks pass. |

The goldens (`tests/goldens/receipt-deal-v1-{tampered,missing-step,failed-countersign}.*`) are the page the real runtime draws for these copies, with the verify answer beside each bundle, through `ts/test/deal-failure-goldens.test.ts`. The fourth failure golden, `receipt-deal-v1-bad-witness`, is the unedited buyer-paid copy with the witness answer **stated by hand** (`book_witnessed: failed`, in `GOLDEN_PAGES` of `js-tests/receipt_deal_v1_surface.test.js`), like the own page's verified one: a standalone keep copy carries no witness receipt for capsulectl to fail, so there is no capsulectl answer to keep.
