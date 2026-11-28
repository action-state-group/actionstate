<!-- SPDX-License-Identifier: Apache-2.0 -->
# x-deal-v1 audit copies

Written for capsule-viewer#539 (evidencebook#1058 items 2 and 3) by a throwaway test in evidencebook at `8c2a51c8` (main with #1113 and #1115), kept here as `generator.go.txt` (`CV539_OUT=<dir> go test ./internal/deal/ -run TestCV539` in `capsulectl/internal/deal`). Each `*.bundle.json` is what `capsulectl deal report --share audit --to <reader> --bundle FILE` wrote for the buyer's deal; each `*.verify.json` is what `capsulectl verify --bundle` printed for it (VALID). Synthetic parties, generated keys, so record ids and keys differ between files.

| File | What it is |
|---|---|
| `clean.*` | A deal both sides said met, settled (4500 USD minor, "Oak desk lamp", quantity 1). The offer names no `ask`, so the copy carries the offer (item and quantity). |
| `ask.*` | The same deal whose offer names an `ask` (a way to contact whoever made the offer): the audit copy leaves `book.offer` out. |
| `ruled.*` | A disputed deal with the adjudicator's final ruling against the seller (`paid_as_agreed` not met). |

No fixture has a payment leg: a first attempt whose deal paid through a pay check and a settle record was refused by `--share audit` ("a record it must carry holds a personal detail you keep"); the cause was not traced. The ARD run's own store is not available, so the ruled dispute is capsulectl's own, not the ARD bundle.
