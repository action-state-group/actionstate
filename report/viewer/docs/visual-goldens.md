<!-- SPDX-License-Identifier: Apache-2.0 -->
# Page screenshots

CI draws screenshots of the twenty-one page kinds the viewer ships at the base
commit and at the head of a pull request and compares them pixel by pixel, so a
layout change nobody declared fails (capsule-viewer#879, actionstate#3086). No
screenshot is committed.

## Declaring a change

A pull request that means to change a page adds one file
`ci/visual/changes/<issue-or-change-name>.txt` naming each changed page, one per
line (`receipt-deal-393-dark`; `#` starts a comment). A new or removed page is a
change too. Only files the pull request adds count. A changed page that is not
named fails, and so does a named page that did not change.

The `viewer visual` job uploads the `viewer-visual-diff` artifact: open its
`index.html` for the before, after and difference picture of every changed page.
The reviewer checks that page list against the declaration.

The nightly compares its drawing with the previous nightly's: two pull requests
that each passed can combine into a layout neither showed. A difference no pull
request merged in between declared fails it.

| Page | Fixture | Host page | Must have drawn | Schemes |
|---|---|---|---|---|
| receipt-deal | `tests/testdata/deal-v1/keep-copy.{bundle,verify}.json` | emitted page, depth left to the runtime (L0) | `[data-receipt-module="capsuleviewer.receipt.deal/v1"]` | light, dark |
| receipt-seller | `tests/testdata/receipt/seller-keep.{bundle,verify}.json` | same | `...receipt.seller/v0` | light, dark |
| receipt-provider | `tests/testdata/receipt/mesh-provider-selected.{bundle,verify}.json`, audience keep | same | `...receipt.provider/v0` | light, dark |
| receipt-bilateral | `tests/testdata/receipt/bilateral-keep.{bundle,verify}.json` | same | `...receipt.bilateral/v0` | light, dark |
| receipt-unilateral | `tests/testdata/receipt/keep.{bundle,verify}.json` | same | `...receipt.unilateral/v0` | light, dark |
| history-owner | `vectors/history-view/cases.json` `owner-deals-v5` | `historyViewDocument` | `[data-history="view"][data-layout="deals"]` | light, dark |
| history-card | `vectors/history-view/cases.json` `card-yours` | `historyViewDocument` | `[data-history="view"][data-layout="card"]` | light, dark |
| report-eu | `vectors/contract-report-page/cases.json` `eu-groups` | emitted page, no module, depth L0 | `[data-page="compliance"][data-level="L0"]` | light, dark |
| report-generic | `vectors/contract-report-page/cases.json` `result-generic` | emitted page, no module, depth L0 | `[data-page="contract-report"][data-level="L0"]` | light, dark |
| report-rows | `ts/test/testdata/report-rows-bundle.json`, sealed unsigned: the `report/v1` rules page | emitted page, no module, depth L0 | `[data-page="report-rows"]` | light, dark |
| report-evaluation-summary | `ts/test/testdata/week-bundle.json`, sealed unsigned: the `evaluation-summary/v1` graph page | emitted page, no module, depth L0 | `[data-report-date]` | light, dark |
| report-outcomes | `ts/test/testdata/outcome-report-bundle.json`, sealed unsigned | emitted page, no module, depth L0 | `[data-page="outcome-report"][data-level="L0"]` | light, dark |
| report-airline-week | `ts/test/testdata/airline-case-set-week.{bundle,options}.json`: the quickstart airline-week page (evidencebook-skills `tests/quickstart_guide.sh`, book plugin from evidencebook main), its bundle and its `caseDays` and `charts` options | emitted page, no module, depth L0 | `[data-page="outcome-report"][data-level="L0"]` and the drawn calendar `figure[data-view="calendar"] table.cv-cal` (a refused calendar never becomes a golden) | light, dark |
| report-airline-week-case-set | the same quickstart week with evidencebook's case-set notice (`div.aac-banner[data-case-set]`) after `#app`, which scopes the case-set report look (capsule-viewer#963) | emitted page, no module, depth L0 | as report-airline-week | light, dark |
| report-airline-week-all | the case-set page with All obligations picked, where the case cards live once (capsule-viewer#1281) | the report-airline-week-case-set page | as report-airline-week | light |
| report-eu-week | `ts/test/testdata/eu-case-set-week.{bundle,options}.json`: the quickstart EU AI Act week page, its bundle and its `caseDays` and `charts` options, with evidencebook's case-set notice after `#app` (capsule-viewer#956) | emitted page, no module, depth L0 | `[data-page="compliance"][data-level="L0"]`, the drawn calendar `figure[data-view="calendar"] table.cv-cal` and its legend `figure[data-view="calendar"] .cv-legend` | light, dark |
| report-airline-week-notice-first | the same quickstart week with the case-set notice before `#app`, the layout of the #963 mockup, where the notice sits directly above the title band (capsule-viewer#1078) | the report-airline-week page with `div.aac-banner[data-case-set]` before `#app` | `[data-page="outcome-report"][data-level="L0"]` | light, dark |
| report-outcomes-witnessed | `ts/test/testdata/outcome-report-bundle.json` sealed with a signed checkpoint and no witness receipt, with the case-set notice after `#app`: the seal bar draws its detail line and the not-witnessed notice (capsule-viewer#1078) | emitted page, no module, depth L0 | `[data-page="outcome-report"][data-level="L0"]` | light, dark |
| history-card-standalone | `tests/testdata/standard-history/person-shared.{bundle,verify}.json` | the standalone `standard_history_card.js` module on a bare kit page, the host of `js-tests/standard_history_card.test.js` | `[data-level="L0"] .cv-sh` | light |
| history-card-v6 | `vectors/history-view/cases.json` `card-theirs-v6`: a `standard_history/6` card someone was sent (the sealed bundle of evidencebook's vector `counts-by-kind`, capsule-viewer#1561, #1569) | `historyViewDocument` | `[data-history="view"][data-layout="card"]` | light, dark |
| history-card-standalone-v6 | the same `/6` card in the sealed bundle `tests/testdata/standard-history/v6-counts-by-kind-shared.{bundle,verify}.json` (a real capsulectl cut) | the standalone `standard_history_card.js` module on a bare kit page, the host of `js-tests/standard_history_6_card.test.js` | `[data-level="L0"] .cv-sh` | light |

Each is drawn at 393 and 1280 px, and a report at 1440 px too, the design
target's wide screen (capsule-viewer#942), full page, every toggle closed, to
`ts/test/visual/drawn/<page>-<width>-<scheme>.png`. A page's
widths are one list (`widths` in `ts/test/helpers/visual-pages.ts`) for its
goldens and its geometry rules alike. A receipt follows the reader's
scheme, or the one its host declares; its dark page is the emitted page with a
host theme declaring `color-scheme: light dark` (the Mesh saved page does)
(`LIGHT_DARK_HOST` in `ts/test/helpers/visual-pages.ts`); History and the
reports follow the reader's scheme themselves (`report-airline-week-all` is
drawn light only). Before each screenshot the suite checks that the page's
module drew and, for a dark receipt or History page, that the scheme really
switched.

## The block-gap guard

Each page also lists its adjacent top-level blocks (`gaps` in
`ts/test/helpers/visual-pages.ts`), and the same test that compares its pixels
first measures them (`measureGaps` and `gapViolations` in
`ts/test/helpers/layout-checks.ts`, capsule-viewer#1078): the case-set report
look keeps blocks at least 24 px apart (`--rpt-gap`) and the lines of one group
12 px (`--rpt-gap-sm`); every other page keeps the kit's 12 px block step. A
pair is the last visible match of its first selector and the first of its
second, so a margin that collapses through a wrapper cannot hide a touch; a
listed selector that is not on the page fails, so a renamed block cannot slip
past; `each` checks every consecutive card of a stack; `axis: "x"` checks a
label against its number on a phone. A violation names the page, width,
scheme and the two elements. Rows of one list, tiles of one grid and sections of
one card are not blocks and are not listed. The report-generic, report-rows and
report-evaluation-summary pages list no pairs, so the guard does not cover
them.

## Running them

Everything runs in one pinned environment, `ci/visual/env`: the linux/arm64
image of `mcr.microsoft.com/playwright:v1.64.0-noble`, pinned by digest (Node
24.21.0, Ubuntu 24.04, the Chromium headless shell build 1248 that
playwright-core 1.64.0 pins, launched by its path). Fonts are fixed by
`ci/visual/fonts.conf`: sans-serif and the system UI names map to Liberation
Sans, serif to Liberation Serif, monospace to Liberation Mono, with FreeSerif
and Noto Color Emoji as the only fallbacks; the suite fails if any text on a
page is drawn in another face. In the page the clock is fixed
(2026-11-27T12:00:00Z), the zone is America/Chicago, the locale en-US, and
Math.random is seeded.

```sh
ci/visual/run.sh                     # draw every page into ts/test/visual/drawn/
ci/visual/run.sh -t "receipt-deal"   # arguments go to vitest
ci/visual/draw.sh <checkout>/report/viewer <out>   # a checkout's drawing, with its own harness
node ci/visual/compare.mjs --base <dir> --head <dir> --out <dir> [ci/visual/changes/x.txt]
```

`run.sh` starts the image with Docker and runs itself inside it; ts/'s
dependencies are installed into a container volume, so the host's
`node_modules` never enter. The suite refuses to run outside the image
(`CV_VISUAL_ENV` must name its digest), and refuses another architecture than
arm64: it fails, never skips. CI runs it in the
viewer visual jobs of viewer.yml and viewer-nightly.yml (on `ubuntu-24.04-arm`) and
in publish-ts.yml.

### On a Mac

An Apple-silicon Mac runs the image natively. Install Docker Desktop or Colima
(`brew install colima docker`, then `colima start --memory 4`); the first run
pulls about 2 GB. The Docker VM needs at least 3.5 GiB of memory, and
`ci/visual/run.sh` refuses to start below that: in Colima's default 2 GiB VM
the kernel killed Chrome mid-run in 11 of 20 runs, while a 4 GiB VM passed 10
of 10 with the container peaking at 1.28 GiB (capsule-viewer#951). An existing
2 GiB Colima VM is resized with `colima stop` and `colima start --memory 4`
(for a named profile, `colima stop <profile>` and `colima start <profile>
--memory 4`). To leave the default VM alone, start a second profile without
making it the current Docker context (`colima start visual --memory 4
--activate=false`) and run `DOCKER_CONTEXT=colima-visual ci/visual/run.sh`;
the context must be a local VM that mounts this checkout at the same path, as
Colima and Docker Desktop do for your home directory.
An Intel Mac would need emulation and is refused by the architecture check.

## When a page differs

The compare step lists every changed page and fails on one that is not declared,
or a declared one that did not change. Its artifact, `viewer-visual-diff`, holds
`index.html` and, for each changed page:

- `<page>-<width>-<scheme>.before.png` and `.after.png`,
- `<page>-<width>-<scheme>.diff.png`, the base image dimmed, each differing pixel
  red, and area only one of the two images covers magenta.

If the change is intended, declare the page (above). The drawings themselves are
the `viewer-visual-drawn-base` and `-head` artifacts, uploaded when a drawing
failed too (a block-gap violation, a page that did not draw).

## Tolerance

A pixel counts as changed when any of its channels differs from the base drawing by
more than 4 levels (`CHANNEL_DELTA`); one changed pixel fails, and so does any
size change (`MAX_DIFFERING = 0`).

Measured on capsule-viewer main c8fc838a, Apple-silicon Mac, Colima 2 CPUs and
2 GiB, the pinned image: after drawing the 32 goldens, 5 compare runs of all 32
found differences only on antialiased pixels at rounded card corners, at most
40 pixels in one image (receipt-bilateral 393 light) with a largest channel
difference of 2; most images were identical. One raster thread
(`--num-raster-threads=1`) reduces it; the threshold is twice the largest
difference measured. A 1 CSS px move of a receipt fails by far more, as the
suite's self-tests show, and so does a page 1 px taller. The CI end (an
`ubuntu-24.04-arm` runner) compared with goldens drawn on a Mac is recorded on
the pull request that added the suite (#879).

## Geometry rules

`ts/test/layout-checks-browser.test.ts` also opens the pages at their widths
in each scheme they have (in the `ts` job's Chrome; geometry needs no pinned
pixels) and checks: no sideways scroll, closed and with every toggle open and
every lazy body built (V3); a receipt's header text and card text start at one
left edge (V9); one page background behind the header and the cards (V10); in
dark, every visible text reaches 4.5:1 against the background it is drawn on
(V11), measured as the page opens and again with every toggle open. Colours
are read back through the browser, so any CSS colour syntax counts the same;
a header, card or text on a background image or gradient fails as unmeasured
rather than passing unseen. A violation a page has today is a
`GEOMETRY_KNOWN` entry naming its issue, keyed by the colour it found (V10,
V11) so an entry never covers another colour; an entry a page no longer has
fails the stale-entry check.

On a report page it also checks the one column of capsule-viewer#942: the
column is 1080 px with its 28 px gutters inside, as the design target's
`.wrap`, and every block of the frame, the core's and the module's, boxed or
bare, starts at its left edge and ends at its right one; a tile is as tall as
its count (the out-of-scope note sits under its tile). On the airline week it
checks one calendar, no Day by day beside it, and that a click on a whole day
tile or Enter on its number opens that day's section, whose cases open their
cards.
