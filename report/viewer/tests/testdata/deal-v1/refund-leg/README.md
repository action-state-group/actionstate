<!-- SPDX-License-Identifier: Apache-2.0 -->
# Copies that carry refunds and remedy payments the payment check does not read

`vectors.json` holds four accepted cases of `testdata/deal-v1/report-bundle/vectors.json` as actionstate#3481 (#3473) writes it (unchanged at `7113b0da6`): each case's sealed report (decoded from hex) and its `x-deal-v1` bundle extension. A test puts the two into a bundle to draw the page. Synthetic parties and keys.

Sealed x-deal-v1 report bundles of a buyer's copy (own and shared) with a seller's refund leg, for
the "not checked" mark of actionstate#3473. `not-checked-*`: the report carries the refund only
because the payment check did not read it. `old-remedy-*` and `old-states-row-*`: the row already
relied on the refund as its remedy, or because it states the row, so it is not marked.
