<!-- SPDX-License-Identifier: Apache-2.0 -->
# Golden pages and images

The PNGs here are review images of the viewer's pages at a phone width (390px) and a desktop width (1280px). Fonts differ between machines, so no test compares their pixels; each suite checks in a real browser what its images are meant to show and that one is committed for every page and width. The tests named below draw every file here, and `UPDATE_GOLDENS=1` rewrites the files of the tests it runs:

```sh
UPDATE_GOLDENS=1 npx vitest run js-tests/goldens.test.js js-tests/adjudications_card.test.js \
  js-tests/standard_history_card.test.js js-tests/receipt_deal_v1_surface.test.js
(cd ts && npm run goldens:pages)
```

The last command redraws the files of `ts/test/deal-failure-goldens.test.ts`, `ts/test/report-page-goldens.test.ts` and `ts/test/receipt-both-sides-goldens.test.ts`; it fails without a Chrome or Chromium.

`js-tests/goldens.test.js` draws the Rules page, the unilateral and bilateral receipts and the provider's own receipt (`rules-*`, `receipt-keep-*`, `receipt-counterparty-*`, `receipt-bilateral-*`, `receipt-provider-*`); `js-tests/adjudications_card.test.js` and `js-tests/standard_history_card.test.js` draw the `adjudications-page-*` and `standard-history-*` images. `standard-history-deal-store-v5-own-{390,1280}.png` is the `standard_history/5` card a real capsulectl deal store builds (`tests/testdata/standard-history/README.md`, capsule-viewer#372), with a shop purchase counted.

## Review pictures and the pixel goldens (#879)

Every PNG in this folder, and the PNGs under `ts/test/goldens/receipt/`, `ts/test/goldens/evidence-graph/` and the other `ts/test/goldens/` folders except `visual/`, stays a review picture: drawn by the Chrome of whoever ran `UPDATE_GOLDENS=1`, checked for presence and width only, never compared pixel by pixel. The pages CI compares pixel by pixel are the nine page kinds under `ts/test/goldens/visual/`, drawn in one pinned Linux image; how to run, redraw and review them is in [docs/visual-goldens.md](../../docs/visual-goldens.md).

## The x-deal-v1 receipt

`js-tests/receipt_deal_v1_surface.test.js` draws these x-deal-v1 receipt pages with the deal module (`go/receipt/receipt_deal.js`), from the copies in [`../testdata/deal-v1/`](../testdata/deal-v1/README.md) and the capsulectl verify answer the test states for each copy (`envOf` and `GOLDEN_PAGES` in the test; not a capsulectl run). Each page is checked in as HTML, and each PNG is a screenshot of that same page.

| Page | Images | What it is |
|---|---|---|
| `receipt-deal-v1-own.html` | `receipt-deal-v1-own-{390,1280}.png` | The holder's own copy, as the holder's private page shows it: the seller's copy of the ARD demo's deal-fe219bb1ab3d4dec (`counterparty-copy.bundle.json`, read as the seller's keep copy), settled and paid, with a verified witness time stamp on the seller's book. A "Sale receipt". |
| `receipt-deal-v1-shared.html` | `receipt-deal-v1-shared-{390,1280}.png` | The same seller copy as shared with the other side (`--share counterparty`): no "your", no time on its steps, no holder's witness time. |
| `receipt-deal-v1-item.html` | `receipt-deal-v1-item-{390,1280}.png` | The buyer's own keep copy with the buyer's sealed offer (`offer/keep-copy.bundle.json`, `offer/offer.json`): an "Order receipt" with the item, quantity and total in the Item tile, nothing due yet and no payment record. |
| `receipt-deal-v1-buyer-paid.html` | `receipt-deal-v1-buyer-paid-{390,1280}.png` | A buyer's own keep copy of a deal paid in full and settled, with the buyer's sealed offer (`buyer-paid/keep-copy.bundle.json`, `buyer-paid/keep-copy.offer.json`): an "Order receipt" naming what was bought (item, quantity, total in the Item tile), the amount paid (the Paid tile, "45.00 USD, recorded as settled") and the other side (the party line says the seller is not named in this copy and identifies them by the agreement's key, until a sealed record names them). |
| `receipt-deal-v1-seller-named.html` | `receipt-deal-v1-seller-named-{390,1280}.png` | A buyer's own keep copy that names the seller from its sealed opening (`seller-named/keep-copy.bundle.json`, with the offer of `offer/`; synthetic, see its README): "Seller: Alder Goods (alder.example), as you recorded them" and the 200 conference badges both on the first screen. |
| `receipt-deal-v1-seller-named-long.html` | `receipt-deal-v1-seller-named-long-{390,1280}.png` | The same with the longest name and domain the test holds the line to. The test measures the seller line in Chromium at each width: its whole text, inside the page's width, ending inside the 900 px first screen, on the first screen however the machine's font wraps it. |
| `receipt-deal-v1-ard-ruled.html` | `receipt-deal-v1-ard-ruled-{390,1280}.png` | Maya's keep copy of the ARD run's Kestrel deal after the adjudicator's ruling (`tests/testdata/ard-run/kestrel-ruled`, capsule-viewer#691): the page Steven's v14 mock is drawn from. Its trust rows each say their own line, the rows the mock has are on it, and no "test money" or adjudicator disclosure shows because the copy carries no sealed rail and no independence finding (evidencebook#1185, #1186). |
| `receipt-deal-v1-ard-clean.html` | `receipt-deal-v1-ard-clean-{390,1280}.png` | Maya's keep copy of the ARD run's Alder deal, the seller's statements in and the holder's not yet (`tests/testdata/ard-run/alder-clean`): the page Steven's v11 mock is drawn from. |
| `receipt-deal-v1-ard-going.html` | `receipt-deal-v1-ard-going-{390,1280}.png` | The Alder deal once the holder has also said both terms met (both rows agreed so far): the "Going as agreed so far" page, seal and no "Waiting" label (#829). The report's two rows are edited in the test; no other golden shows that state. The history under "What happened" is the seller's only: the fixture edits no record, so it holds no statement of the holder's (#1588). |

Since #556 step 2 each page is the R1 template (docs/design/receipt-presentation.md): the same layout in every mode, its own words and withheld fields; a shared copy and the adjudicator's copy say their times in UTC. The HTML pages are what a reader outside these tests opens to see a current deal receipt. Each is self-contained: its styles are inlined, and it carries no script and loads nothing over the network, so it opens from `file://`. It holds only the surface (L0) with every toggle closed: the "For checkers" and "Technical details" layers are not on it, and since it has no script, its "Download proof file" buttons do nothing. Judge the page's words and layout, not those buttons.

The test fails when a checked-in page is missing or differs from what the deal module draws now; comparing the pages needs no browser. A change to what the deal receipt draws regenerates the pages and images with `UPDATE_GOLDENS=1 npx vitest run js-tests/receipt_deal_v1_surface.test.js`, in the same pull request. Drawing the images needs Google Chrome or Chromium (`CHROME_PATH` names one elsewhere), so with `UPDATE_GOLDENS=1` and no browser the test fails rather than leave the images stale.

## The Mesh exchange receipt (R2) and the History pages (#556)

`js-tests/receipt_mesh_surface.test.js` draws the two Mesh exchange receipts with the `go/receipt` scripts, as the x-deal-v1 pages above are drawn (surface only, styles inlined, no script, no network), and checks the facts of each fixture first. Its PNGs are at 393 and 1440 px, the widths #556 checks. They record what the scripts draw now, not the redesign.

| Page | Images | What it is |
|---|---|---|
| `receipt-mesh-provider.html` | `receipt-mesh-provider-{393,1440}.png` | The provider's own receipt (module `provider`, `tests/testdata/receipt/mesh-provider-selected`): the exchange it served and its two received payments of 995 msat, 5 msat fee each. |
| `receipt-mesh-payer.html` | `receipt-mesh-payer-{393,1440}.png` | The payer's own receipt of a paid exchange (module `unilateral`, `mesh-payer-selected`): producer-selected, so the headline is Incomplete. |

The adjudicator page of the x-deal-v1 receipt is `receipt-deal-v1-adjudicator.html`, with `receipt-deal-v1-adjudicator-{393,1440}.png` (`js-tests/receipt_deal_v1_surface.test.js`, from `tests/testdata/deal-v1/view-model/adjudicator-copy.bundle.json`, rows withheld). The mesh node's empty History, "No checkpoints yet.", is the case `mesh-no-checkpoints` in `vectors/history-view/cases.json`; its page is `ts/test/goldens/history-view/mesh-no-checkpoints.html`.

```sh
UPDATE_GOLDENS=1 npx vitest run js-tests/receipt_mesh_surface.test.js js-tests/receipt_deal_v1_surface.test.js
(cd ts && UPDATE_GOLDENS=1 npx vitest run test/history-view.test.ts)
```

### Failed deal receipts (#557)

Four pages show what a buyer gets when a deal receipt does not verify. All four open with "This record can't be trusted", one sentence for the cause and "Ask for the file again and open it here."; none has a seal, a "Settled" or a verified stamp, which the tests assert. Three of them are the refusal page, because the page refuses a copy whose checks or other-side agreement fail (no receipt is drawn); they are drawn by the real runtime from the copies in [`../testdata/deal-v1/failures/`](../testdata/deal-v1/failures/README.md) by `ts/test/deal-failure-goldens.test.ts`, which also draws their PNGs.

| Page | Images | The copy |
|---|---|---|
| `receipt-deal-v1-tampered.html` | `receipt-deal-v1-tampered-{390,1280}.png` | One sealed step edited after sealing: "A step was changed after it was sealed." |
| `receipt-deal-v1-missing-step.html` | `receipt-deal-v1-missing-step-{390,1280}.png` | A step dropped from the log: "A step is missing from the log." |
| `receipt-deal-v1-failed-countersign.html` | `receipt-deal-v1-failed-countersign-{390,1280}.png` | The other side's signed agreement does not verify: "The seller's signed agreement didn't verify." |
| `receipt-deal-v1-bad-witness.html` | `receipt-deal-v1-bad-witness-{390,1280}.png` | The buyer-paid receipt with a witness time stamp that does not verify, the one failure that reaches the receipt: "The witness time stamp didn't verify." Drawn with the other deal pages above. |
