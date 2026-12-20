<!-- SPDX-License-Identifier: Apache-2.0 -->
# x-deal-v1 test data

| File | What it is |
|---|---|
| `report-vectors.json`, `report-verify-vectors.json`, `report-bundle-vectors.json` | evidencebook's x-deal-v1 report vectors, which the v1 receipt module is held to. |
| `keep-copy.bundle.json` | An x-deal-v1 keep copy as `capsulectl deal report --bundle` cuts it: a settled sample deal, its report standalone in `x-deal-report/v0`, with no counterparty half. Written by the tests of evidencebook PR #886 at `679d1c90` (lane eb-850). `capsulectl-deal verify --bundle` (built from evidencebook `c4da77ab`) reads it VALID, x-deal-v1 `pass`, report `standalone`. A page cannot check its report itself (capsule-viewer#405): with no report from capsulectl the receipt module draws only the can't-check line; with `keep-copy.verify.json` as `verifierReport` it draws the receipt as capsulectl reported it. Synthetic parties, generated keys. It is kept apart from `../receipt/`, whose bundles the frozen Python oracle reads. |
| `keep-copy.verify.json` | What `capsulectl-deal verify --bundle keep-copy.bundle.json` printed (capsulectl-deal built from evidencebook `c4da77ab`): `capsule-cli-result/v1`, verdict VALID, x-deal-v1 `pass`, report `standalone`. A page carries it as `verifierReport` to draw the v1 receipt as capsulectl reported it (#405 route 1). |

`counterparty-copy.bundle.json` is a counterparty's copy (`--share counterparty`) of the ARD demo's deal-fe219bb1ab3d4dec (Alder's side, test data and keys, 2026-11-25), and `counterparty-copy.verify.json` is `capsulectl deal verify --bundle` on it (VALID). The receipt tests use them to check that a shared copy never shows the holder's witness time.

`ruled-dispute.bundle.json` is the holder's keep copy (Maya's, the buyer) of the ARD demo's deal-a34da1fe7277a53b after the adjudicator's ruling, test data and keys, 2026-11-27: the bundle the receipt page carried that Maya's tool opened in the ARD hand run at evidencebook-skills `502bbc4`, byte for byte (its SHA-256 is the report's `bundle_digest`). The ruling (`e6abc639…`, seq 1 of the adjudicator's book) is carried only in the book's `relied_on`, the dispute at seq 4 of the holder's book, and the holder's last statement (seq 5) names the ruling. `ruled-dispute.verify.json` is capsulectl's verify report the same page carried (VALID, x-deal-v1 `pass`, report `standalone`). The receipt tests use them for the view-model fixes of capsule-viewer#476.

`buyer-paid/` is a buyer's keep copy of a deal paid in full and settled, with the buyer's sealed offer, written by the `view-model/` generator ([`buyer-paid/README.md`](buyer-paid/README.md), #512). The receipt tests draw it as the paid buyer's golden page.

`failures/` is four copies of `buyer-paid/keep-copy.bundle.json` with one edit each, for the failure goldens (#557; [`failures/README.md`](failures/README.md)).
