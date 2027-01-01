<!-- SPDX-License-Identifier: Apache-2.0 -->
# Real copies for each reader's page (actionstate#4599, #4572)

Written by the deal commands themselves, run by the throwaway test kept here as [`generator.go.txt`](generator.go.txt)
(`deal/go/internal/deal`, run with `RL_OUT=<dir> go test -p 1 -run TestRLGenerate ./internal/deal/`, at the base of
the pull request that adds this folder). Synthetic parties, generated keys, the test clock. Each `*.verify.json` is what
`capsulectl-deal verify --bundle` built from the same tree printed for its bundle: every one VALID.

One deal both sides signed: the buyer offered 50 laptops, 14 inch, 16 GB at $800.00 each ($40,000.00, owed by the
buyer), with an adjudicator named; the shop agreed, then the buyer; the buyer noted its request and kept the shop's
terms page (`deal note --kind evidence --object`).

| File | The copy |
|---|---|
| `own-both-signed.*` | The buyer's own copy (`deal report --bundle`). |
| `shop-own.*` | The shop's own copy of the same deal. |
| `for-seller.*` | The buyer's copy made for the seller (`--share counterparty`). |
| `for-adjudicator.*` | The buyer's copy made for the adjudicator (`--share adjudicator`). |
| `for-audit.*` | The buyer's copy made for an outside reader (`--share audit`). |
| `own-one-signed.*` | A buyer's own copy of a deal at the test web shop, which signs nothing. |

`js-tests/receipt_deal_v1_reader_pages.test.js` draws them: the first line of each page, and findings 1 to 5 of
actionstate#4572 on the copy for the seller.
