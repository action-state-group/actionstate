<!-- SPDX-License-Identifier: Apache-2.0 -->
# A buyer's x-deal-v1 keep copy that names the seller

Two buyer's keep copies whose agreement cites an opening intent and which carry `book.opening` with the seller's name and domain openings, the shape of evidencebook's `keep-copy-opening` vector (evidencebook#1174, written by capsulectl since #1176). They are **synthetic**, not a capsulectl run: evidencebook's vector holds only the report member, not a whole bundle, and no capsulectl-written copy with an opening is checked in. [`generator.mjs.txt`](generator.mjs.txt) builds both from [`../offer/keep-copy.bundle.json`](../offer/README.md) (synthetic parties, generated keys): it re-seals the agreement to cite the intent, with the hash chain redone, and computes each commitment and digest with the receipt module's own `recordDigest`. The buyer's sealed offer a page is given with them is `../offer/offer.json`.

| File | The seller it names |
|---|---|
| `keep-copy.bundle.json` | `Alder Goods`, `alder.example`. The page says "Seller: Alder Goods (alder.example), as you recorded them". |
| `keep-copy-long.bundle.json` | A 56-character name and a 52-character domain, the longest line the golden holds the page to. |

`js-tests/receipt_deal_v1_surface.test.js` draws them as the golden pages `tests/goldens/receipt-deal-v1-seller-named.html` and `-seller-named-long.html` ([`../../../goldens/README.md`](../../../goldens/README.md)) and measures the seller line at 390 px and 1280 px (#461).
