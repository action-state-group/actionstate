<!-- SPDX-License-Identifier: Apache-2.0 -->
# Page design sources (capsule-viewer#917)

The design files the viewer's pages are built to, kept here byte for byte so a checkout can read
them by path. Each file has the name it was sent under, except the one Steven's ruling of the library's name renamed on import (below). The size is in bytes and the sha256 is of
the file as committed, which equals the original's. Steven agreed to their public commit on
2026-12-03 (Buzz message ea3b84df7479e8b8c01c3126a0397d9b221112c5d6bd7ae5ce78c481e847ff5e (channel 0d760ea3-529d-4dec-b309-24184967f8e0, thread acee94fd50615efaa83f10e2d6a197b3f1df51347328c953bfd50b3fcfcc6447)).

Which design is current for which page is Sherlock2's answer of 2026-12-03
(Buzz message fe8de3ded68f6b747270cc503b9b905158feb942662329ea66d902ef55b95172 (channel 0d760ea3-529d-4dec-b309-24184967f8e0),
which corrects its earlier answer on capsule-viewer#879 about the reports) and Steven's ruling of
2026-12-02 on the report layout.

These files are references: no page imports, bundles or links them.

`viewer-design-reference.html` was sent as "Evidence Layer Library.html"; "Evidence Layer Library" is no longer a named thing, so the file is renamed when the viewer moved into this repository (evidencebook#1629), its bytes unchanged. The heading "Evidence layer library · draft 0.3" inside the HTML is the design's own historical title, left as it was. Older notes in this folder and in `js-tests/` that say "Evidence Layer Library" mean this file.

## Page to source

| Page | Current source | Marked superseded in `docs/design/` |
|---|---|---|
| Receipt (x-deal-v1), look and rules | `viewer-design-reference.html`; where it and a target disagree, the design reference wins (capsule-viewer#713) | the mock halves of `receipt-v14-v11-comparison/compare-mock-v14-vs-page-ruled-*.png` and `compare-mock-v11-vs-page-clean-*.png` (Steven's v14 and v11 mocks) |
| Receipt (x-deal-v1), targets | `maya-receipt-deal-9252f308aca1a728.html` (going as agreed), `maya-receipt-deal-3a033fce66f7befa.html` (ruled not met) | the same v14 and v11 mock halves |
| Receipt, Technical details section | `technical-details-v15.html` (capsule-viewer#693; #693's section order holds where the v3 targets differ) | the Technical details part of the v14 mock |
| History page (the owner's deals) | `maya-history.html`, `kestrel-history.html` | the mock halves of the side-by-sides `history-view-v5/692-kestrel-*.png` and `pair-*.png` (Steven's History v5 mock; `history-view.md` section 13) |
| EU AI Act report | actionstate-site `demos/outcomes-report-sample.html` at 90ba4034 (live at https://actionstate.ai/demos/outcomes-report-sample.html): Steven, 2026-12-02, adopts its layout (summary and day-by-day calendar) for the EU AI Act report. Not copied here. | `contract-report-layout/eu-sketch.html`, `eu-sketch.png` |
| Outcomes report | the same actionstate-site file, the Outcomes sample by name. Not copied here. | `contract-report-layout/outcomes-sketch.html`, `outcomes-sketch.png` |
| History card (Muse) | No current mock found (actionstate-muse#207). `history-card.md` is its v0 design doc. | nothing |

The pictures of today's page in those folders (`page-paid-short-*.png`, `built-*.png` and the page
halves of the side-by-sides) are not mocks and are not marked. The older files stay where they
are; this table only marks them superseded.

`eu-ai-act-compliance-september-2026.html` (72506 bytes, sha256
`2d922c60248837378fe586dee3251033b00adde1d173af218e806437774334d8`): a reference, not the current
design; not kept in this public repository (capsule-viewer#917).

## Files

| File | Bytes | sha256 | Source |
|---|---|---|---|
| `viewer-design-reference.html` | 790598 | `872c67ff4f0bbbc69baa5416b3e0d23436e54e1adc0d51f368f736c5dbc2e739` | Buzz attachment, Steven, 2026-11-30, Buzz message 91f0c185d0e7ada43654ef786a5cfa7ed61e59060d1428fe6290003c72cea9b2 (channel ef9c2983-4bef-4df0-96a9-a34748edfe2b) |
| `maya-receipt-deal-9252f308aca1a728.html` | 596144 | `600af7c70667f84efb3b421e3926258df294e05261f1c452a2880e67cc23c5bf` | Buzz attachment, Steven, 2026-11-30, Buzz message e4d3f6b4e0194d138e9f4bf3f355cb25e60bed32b410fa102aab6e254090b8a8 (channel ef9c2983-4bef-4df0-96a9-a34748edfe2b) |
| `maya-receipt-deal-3a033fce66f7befa.html` | 598281 | `47dfba6a6b88f040102e98155cd48f509a396a591cfb877ddda5724efe5a989c` | the same message |
| `maya-history.html` | 577267 | `b171beeccbc8fab022f60a9229c86e91989f95160600a19c0fc217f2fedb37da` | the same message |
| `kestrel-history.html` | 578295 | `9f43714d9c5d210b5e2da6da50af161c7a3b758eb7ce8aa81cbeb82d5977ccb8` | the same message |
| `technical-details-v15.html` | 30140 | `fb3e74e2c22ff4d05db23710d75238ce08b443b0a045f646872e1568a9b9f993` | Steven's Gist, 2026-12-01, linked from https://github.com/action-state-group/capsule-viewer/issues/693#issuecomment-7328452335; this revision (the Gist's only one): https://gist.githubusercontent.com/StevenMih/87bb553e597f23bc6784efb4ce139b9f/raw/306f4515312ba41fe2676b4d649ee6b90ec1d117/technical-details-v15.html |

The Buzz media URLs are `https://actionstate.communities.buzz.xyz/media/<sha256>.html` and need a
signed-in Buzz client (`buzz media get`). The mapping file sent with the targets
(`7654dbcc….bin`, block to function and wording key at tree c5d7eec6) is a working note, not a
design, and is not kept here.

To check a file: `shasum -a 256 docs/design/sources/<file>`.
