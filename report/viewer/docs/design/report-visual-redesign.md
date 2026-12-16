# Case-set report pages: visual redesign (design note)

Status: step 1 of 2 of capsule-viewer#963, for Steven's approval through Sherlock2. Step 2 builds it in the page
runtime after approval. Nothing here changes code: the mockups are today's pages with one stylesheet added.

The four pages are the outcome report quickstart's (evidencebook-skills#754, `demo/quickstart/RUNBOOK.md`): the airline
support outcomes report and the EU AI Act obligations report, each for the week of 3 to 9 November 2025 and for the
whole month.

## Sources

- **The bar.** Ethan, 2026-12-04, on the airline week and month pages built from evidencebook c4de0c80 with
  capsule-viewer at ed9b0902: "现在这个排版难看透了，像 90 年代的网页" (the layout looks terrible, like a 1990s web page),
  then "go" to this redesign (#963 body). Earlier: "这个看起来排版很成问题啊" (#942), and "report 的 ui 记得 fix，尤其 EU ai
  act" (evidencebook-skills#754).
- **Structure, kept as ruled.** One column, the duplicated block removed, one calendar whose whole day tiles open the
  day (#942, as built in `contract-report-layout.md`); the EU AI Act page's six blocks (#943, Steven's 2026-11-22
  design; the page as built approved, ops company-oss u710, 2026-12-03).
- **Look inputs.** The design target `docs/design-targets/outcomes-report-sample.html` (the current target, ops
  company-oss u691 and u697); Steven's EU AI Act design (private: never copied into a public repository, ops
  company-oss u697 and u698; read as input only); no web fonts or fetched assets (the brief's kept line for #963); no compliance verdict and
  no percentage (ops company-oss u687).
- **The asg-tester's hand look** of the four pages, 2026-12-04, NOT PASS: #963 comment 7405881234
  (https://github.com/action-state-group/capsule-viewer/issues/963#issuecomment-7405881234). Its look findings
  (P2 3 to 9, P3 10 to 14) are design input here; its two structural findings (P1 1 and P1 2) are drawn both ways;
  Ethan chose B-lite, which this note proposes (section 6).
- **Plan review.** Codex, round 0 (session 01a24025-31d0-7312-9327-e5824a37d857): eight findings, all taken (the frame
  guard, painted contrast, real Tab order, token consumers, render readiness, day sections in the comparison, the
  committed files, the target side-by-side).

## 1. The mockups

`report-visual-redesign/` holds:

- `report-redesign.css`, the proposed look, and `report-redesign-moved.css`, B-lite of section 6 (only the case-set notice moves);
- `build-mockups.py`, which writes each mockup from its baseline page;
- `png/<page>-{baseline,mockup,moved}-{393,1280}-first.png`, the first screen (900 px tall) of each page today, with
  option A and with B-lite; `png/<page>-mockup-{393,1280}-day.png`, the first day opened from the calendar;
  `png/outcomes-target-{393,1280}-first.png`, the design target's first screen for the side by side. 1440 px is left
  out: the column is 1080 px wide, so 1440 draws the 1280 layout with wider margins (every mockup is the same height at both widths, section 5). The PNGs are quantized to 128
  colours;
- `shoot.mjs`, `compare.mjs` and `target.mjs`, the scripts that took the screenshots and ran the checks of section 5,
  with their outputs (`checks/*.json`, `compare/*.json`).

The eight mockup pages themselves (four pages, option A and B-lite) are not committed. Each is 5 to 15 MB because it
carries its bundle, and they can be regenerated: `build-mockups.py BASELINE OUT` writes option A and
`build-mockups.py BASELINE OUT --variant moved` writes B-lite, from baselines built by the recipe below. On
2026-12-04 a rebuild of all eight matched the pages screenshotted here byte for byte. Each mockup is a single
self-contained page that opens offline and verifies as the real page does.

How they are made (`report-visual-redesign/build-mockups.py`): the baseline page gets a "Design mockup" label as the first element of `<body>`, the stylesheet `report-redesign.css` (plus
`report-redesign-moved.css` for B-lite) as one `<style>` at the end of `<head>`, and that style's sha256 in the
page's CSP `style-src`. Nothing else changes: the bundle, the runtime and every script are byte for byte the
baseline's (the script refuses to write otherwise), so the mockup checks its own records exactly as the page does.

The stylesheet sits in `<head>` on purpose. The runtime compares the core's frame (the seal bar, its witness line,
the aggregate strip, the check counts and the core identity) as drawn before and after the report module renders,
and discards the module ("The presentation for this bundle failed") when their look changed in between
(`ts/src/evidence-graph-view.ts`, `looks` and `sameLook`). A style placed at the end of `<body>` is parsed after the
runtime's script has taken its first look, so every page fell back; in `<head>` it applies to both looks. Step 2
changes these parts' own stylesheets (`core-strip.ts`, the shell), which the guard reads the same way.

The baselines were built for this note at evidencebook c4de0c80 (capsulectl-book, capsule-viewer/go pinned at
ed9b0902), capsule-cli 83a2b0b (capsulectl) and evidencebook-skills f9428b5, mock judge, by evidencebook-skills
`tests/quickstart_guide.sh`, the RUNBOOK's commands (`QUICKSTART-GUIDE: PASS`): airline with `--payloads selected`, EU
with `--payloads none`; all four VALID. The baseline pages are not committed either; their first screens are.

Screenshots and checks ran in `ci/visual/run.sh`'s render environment (the pinned Playwright 1.64.0 image, its
Chromium, `ci/visual/fonts.conf`), offline, at a 900 px tall viewport, scale 1, reduced motion, after the seal bar left
"checking", `document.fonts.ready` and two frames. That font configuration draws every system face in Liberation
Sans or Serif, so a Mac shows the same layout in San Francisco with slightly different line breaks.

## 2. The look

The redesign follows the design target's look in full (Ethan, 2026-12-04, "补上看看", relayed by the coordinator:
the outcomes target, `docs/design-targets/outcomes-report-sample.html`, the current design under ops company-oss u691
and u697). It keeps the target's palette, bands, type and cards, and changes what made the pages look dated: raw
browser controls, default blue underlined links, boxes inside boxes, ten different greys, and every day of the month
printed open.

- **Title band.** A full-width navy band (`#232F42`) holds the page title in 34 px Georgia, white (27 px on a phone),
  with a 13 px uppercase label above it in the band's light grey (`#C9CED6`), as the target's header has. The label
  is new words, "Case-set report" (section 7). The target's band also holds its sample pill; on a mock-judge page
  the matching mark is the core's mock-judge line, which stays first in the core strip, at the top of the cream band
  directly under the title band. The mockup leaves it there. One try, which positioned the mark absolutely into the band from
  CSS, made the runtime's frame check refuse every page (the check compares the protected parts' look before and
  after the module renders); that is one observation, not a proof that no CSS could. Drawing it in the band as a
  design is a core change and a 9.1 change, and AAC 6.2 groups a notice that qualifies the aggregate with the
  aggregate, so section 7 asks whether the mark may stand apart from it.
- **Headline band.** A full-width cream band (`#F6F2EA`) behind the core's opening: the strip of counts as a white
  card, the check counts and not-met chips, and the headline sentence in 26 px Georgia, navy (21 px on a phone), its
  numbers coloured by what they count (met or resolved green, missed red, undecided brown), as the target colours
  its headline's numbers. The words are the runtime's; only their colour is new.
- **Type.** Georgia (`Georgia, "Iowan Old Style", Cambria, serif`) for the title, every heading, the calendar's title
  and the headline sentence, as the target and today's pages have it; the system sans stack (`system-ui,
  -apple-system, "Segoe UI", Roboto, ...`) for everything else, counts included (30 px bold tabular figures, as the
  target's tiles). No web font: both stacks are fonts the reader's system has. A small scale for the sans text: 15 px
  body (1.55 line height), 13.5 and 12.5 px secondary text, 11.5 px uppercase labels with 0.06 em tracking.
- **Page.** A white page, as the target's, with every block a white card (14 px radius, 1 px `#E3DED3` border, no
  shadow), 24 px apart (16 px before capsule-viewer#1078), on the #942 column (1080 px, one left edge). Inside a card 28 px of padding (18 px on a
  phone).
- **Colour.** Status colours only where a status is: met green, not met red, could not decide a neutral grey-brown,
  judged violet, recomputed blue. Every text pair is at least WCAG AA (section 3).
- **Calendar.** Day tiles 92 px tall with the day number, the count large, the judged line and a bar; the scale shown
  by a tinted tile with a 3 px top edge in the status colour; hover and focus outline the tile. A Week column at the
  right holds the week's blind check: the sealed rater's reference, or "none sealed" (tester P2 4; words ruled by Sherlock2, section 7).
- **Day sections** (tester P2 3, #948). Closed until a tile opens one, as in the target: a day's section shows only
  when it is the page's target (the tile's link). Opened, it is a panel with the day's heading, its conversations as
  chips, its counts in the page's type (no 16 px monospace), "Show evidence" as small pill buttons and the record
  digests in a quiet 11.5 px monospace table.
- **Not-met rows.** The core's list of failed rows becomes a row of red chips, each still the link it was.
- **Tables.** Uppercase 11.5 px headers over a single rule, 12 to 14 px row padding, light row rules, the counts in
  status colour, row hover.
- **Producer's words** (tester P3 10). Roman, not italic (Steven's EU design is roman); a producer block keeps its
  mark as a 2 px rule in `--rpt-accent-ink` (the producer's note's brown, not the judged violet) at its left edge
  instead of italics. This changes how the legend's "producer" mark looks
  (section 7).
- **Cards of the EU page.** Header card with pins as bordered chips; the two-report framing with the recomputed box in
  blue and the judged box in violet; four tiles with sans counts; obligation cards with a monospace article badge,
  the method box dashed, each test row its own bordered row with a left edge in its method's colour, "Drill into
  the sealed sessions" as a pill button.
- **Unchanged on purpose.** The grey square mark of the core was dropped later (#1420, Steven's ruling); at the
  time of this design only its grey, under 4.5:1, became the muted text colour. The seal bar's and the
  witness line's layout (the core's frame); every word, element and order (checked, section 5).

## 3. Tokens

Step 2 adds a `report` group to `tokens/tokens.json`. `scripts/gen-tokens.py` writes it as one generated constant
(`REPORT_TOKENS_CSS` in a new `ts/src/report-tokens.generated.ts`) that declares the `--rpt-*` properties on the
case-set scope, and the report stylesheets read only those. The values, exactly as the mockups use them
(`report-redesign.css`, first block):

| Token | Value | Use |
| --- | --- | --- |
| `--rpt-page` | `#ffffff` | the page behind the cards |
| `--rpt-cream` | `#f6f2ea` | the headline band |
| `--rpt-band-ink` | `#c9ced6` | the title band's label |
| `--rpt-surface` | `#ffffff` | cards, tiles |
| `--rpt-sunken` | `#f8f7f4` | panels inside a card (an open day, the method box, chips) |
| `--rpt-line`, `--rpt-line-strong` | `#e3ded3`, `#cfcac0` | card borders; table head rules |
| `--rpt-ink`, `--rpt-ink-2`, `--rpt-muted` | `#1f2733`, `#3f4856`, `#5f6877` | text, secondary text, labels |
| `--rpt-brand` | `#232f42` | headings, the article badge |
| `--rpt-accent`, `--rpt-accent-bg`, `--rpt-accent-ink` | `#e8a33d`, `#fdf4e3`, `#855408` | gold edges (never text); the mock mark; the producer's note, and its ink the rule beside the producer's words |
| `--rpt-link` | `#24548a` | links, toggles, the focus ring |
| `--rpt-ok`, `--rpt-ok-bg` | `#2a7453`, `#e8f3ed` | met |
| `--rpt-bad`, `--rpt-bad-bg` | `#b0412b`, `#fbece8` | not met |
| `--rpt-open`, `--rpt-open-bg` | `#6b5a2e`, `#f6f1e4` | could not decide, reported but not checked |
| `--rpt-rater`, `--rpt-rater-bg` | `#5b4ba0`, `#efecf8` | judged, a blind check (whoever the sealed `rater_ref` names) |
| `--rpt-recomputed`, `--rpt-recomputed-bg` | `#2b5a85`, `#e8eff6` | recomputed |
| `--rpt-core` | `#1f5c99` | the core's own words (legend mark, unchanged) |
| `--rpt-font`, `--rpt-mono` | the kit's system stacks | all text but headings; digests |
| `--rpt-font-head` | `Georgia, "Iowan Old Style", Cambria, serif` | the title, headings, the headline sentence |
| `--rpt-fs-2xs` ... `--rpt-fs-num` | 11.5, 12.5, 13.5, 15, 17, 20, 26, 30 px | the type scale |
| `--rpt-lh` | 1.55 | body line height |
| `--rpt-radius-card`, `--rpt-radius-tile`, `--rpt-radius-chip` | 14 px, 10 px, 999px | cards, tiles, chips |
| `--rpt-shadow` | none | cards (the target draws none) |
| `--rpt-gap`, `--rpt-gap-sm`, `--rpt-pad` | 24 px, 12 px, 28 px (18 px under 640 px) | between blocks (cards, bands, the notice), between the lines of one group, inside a card (capsule-viewer#1078 raised the first from 16 px and added the second) |

The frames' own palette variables keep their names; on a case-set page `--slate` and `--ink` read `--rpt-muted` and
`--rpt-ink`, so the older rules that say `var(--slate)` paint in an AA colour too.

Contrast of the pairs the design sets (WCAG relative luminance; 4.5:1 is AA for text under 24 px):

| Text | On | Ratio |
| --- | --- | --- |
| `--rpt-ink` #1f2733 | surface #ffffff | 15.04:1 |
| `--rpt-ink-2` #3f4856 | surface | 9.24:1 |
| `--rpt-muted` #5f6877 | surface / sunken / page / bad-bg | 5.63 / 5.25 / 5.16 / 4.89:1 |
| `--rpt-link` #24548a | surface / sunken | 7.75 / 7.23:1 |
| `--rpt-ok` #2a7453 | ok-bg / the seal bar's green #e3f1ea | 4.96 / 4.85:1 |
| `--rpt-bad` #b0412b, chip ink #8f3422 | bad-bg | 5.02, 6.81:1 |
| `--rpt-open` #6b5a2e | open-bg | 5.95:1 |
| `--rpt-rater` #5b4ba0 | rater-bg | 6.09:1 |
| `--rpt-recomputed` #2b5a85 | recomputed-bg | 6.24:1 |
| `--rpt-accent-ink` #855408 | accent-bg | 5.88:1 |

Today's pages fail some pairs: the calendar's day numbers and many labels are slate #6b7482 on red, gold and green
panels (3.91:1 on #f8e6e1), and the seal bar's "Unchanged since it was sealed" is #2e7d5b on #e3f1ea (4.29:1). The
checks in section 5 measure the colours the browser actually paints, inherited and composited, on every visible
text run.

### Every consumer of a touched token

The `report` group is new, so no existing consumer reads it. What step 2 touches, and why each other consumer stays
as it is:

| Token source | Consumers today | In step 2 |
| --- | --- | --- |
| `tokens.json` `report` (new) → `report-tokens.generated.ts` | none yet | read by the case-set scope only: `outcome-report-styles.ts` (`.oi`), `compliance-styles.ts` (`.cc`), `chart-view.ts` (`.cv-charts`), `core-strip.ts` (`.cv-strip`, `.cv-counts`, `.cv-core-id`), `report-front-styles.ts`, `report-levels.ts`, `report-legend.ts`, `case-tiles.ts`, and the shell rules for the case-set notice and the seal bar |
| `palette` → `frame-tokens.generated.ts` (`OUTCOME_FRAME_VARS`, `COMPLIANCE_FRAME_VARS`) | `.oi`, `.cv-strip`, `.cv-charts` (outcome vars); `.cc`, `.gr` the generic contract report (compliance vars) | values unchanged. On the case-set scope `--slate` and `--ink` are overridden to the report tokens; `.gr`, the single-Result report and every page without the scope keep today's values |
| `shell` → `--aac-*` in `go/emitter/shell.html` and `ts/src/emitter-shell.html` (`--aac-report-width`, `-gutter`, `-box`, `--aac-ok`, `--aac-ok-bg`, `--aac-page-bg`, ...) | every page the emitter writes: the seal bar, the Checked fold, the case-set notice (`.aac-banner`), the report column, `report-page-styles.ts`'s hints, legend and row details, the generic report's `--inset` | values unchanged. The notice's and the seal bar's case-set look is added as rules under the case-set scope, so receipts, the single-Result report and the generic contract report keep theirs |
| `kit` / `kit-dark` → `kit.css`, `kit-dark.css`, `tokens.py` | the receipt modules (`go/receipt`), and the Python module slots that inline `static/kit.css`: the receipt slot (`src/capsule_viewer/receipt_slot/__init__.py`), Adjudications (`src/capsule_viewer/adjudications/module_slot.py`) and the standard History card (`src/capsule_viewer/standard_history/module_slot.py`) | untouched |
| `kit` → `history-view-tokens.generated.ts` | the History page | untouched |
| none (literal colours in `studio-view.ts`) | the studio home | untouched |

The case-set scope is the case-set notice itself: every rule is written under
`body:has(> .aac-banner[data-case-set])`. The notice is not the viewer's: evidencebook adds it after the viewer's
emitter returns the page (`markCaseSet`, called from `report/report.go` after `emitter.BuildOfflineHTML`, at
evidencebook c4de0c80), so the emitter cannot set a class on the same condition, and the runtime's own test
(`isCaseSet`, `ts/src/case-day.ts`) runs after the frame guard's first look. The notice is in the page from the first
byte, so a selector on it gives the frame guard the same look before and after the module renders; the mockups use
exactly this selector, and `build-mockups.py` adds no class. A page the runtime draws as a case set that carries no
notice (a case-set page built by another tool than evidencebook) keeps today's look; whether it should change too is
a question for step 2 (section 7). The single-Result report and the generic contract report, which share the #942
layout, keep today's look in step 2 on purpose: their bundles and goldens are other pages, and moving them is a
separate change if Steven wants one look everywhere (section 7).
(Since capsule-viewer#846 the emitter can also draw the notice, from `OfflineOptions.Notices`; its place and look are the same.)

## 4. Per component, for step 2

Each line is a change to the named stylesheet, read from `report-redesign.css` (the mockup), with its literal colours
replaced by `--rpt-*` tokens.

| Component | File | Change |
| --- | --- | --- |
| Case-set notice | shell (`emitter-shell.html`, Go `shell.html`) | in the column, white card, green left edge, lead sentence 15 px bold, the rest 13.5 px secondary |
| Title | `report-view-render.ts` header rule (shell) | full-width navy band; 13 px uppercase label (a new wording-pack string); 34 px Georgia title in white (27 px on a phone) |
| Aggregate strip, check counts, not-met rows, core identity | `core-strip.ts` | white card; tiles with a 3 px status top edge and 30 px sans counts; not-met rows as red chips; identity 11.5 px |
| Core opening (L0) and headline sentence | `report-front-styles.ts`, `core-strip.ts` | full-width cream band behind L0; headline 26 px Georgia navy (21 px on a phone), its counted numbers green, red or brown |
| Seal bar, witness line | shell | 14 px radius, no shadow; verified text `--rpt-ok` (AA) |
| Outcomes card (case tiles, title, what was checked, result lines, footnotes) | `outcome-report-styles.ts`, `case-tiles.ts` | Georgia headings; labels 11.5 px uppercase; meta rows ruled; footnotes 12.5 px |
| Calendar card and tiles | `chart-view.ts` | caption as the card title; tiles 92 px, tinted with a status top edge; day number bold; count 20 px; the Week column |
| Day sections | `chart-view.ts` | hidden unless targeted (shown in print); sunken panel; chips; lanes in sans; evidence pills; digest table |
| Rules and tests tables | `outcome-report-styles.ts`, `compliance-styles.ts` | header and group rules; padding; status-coloured counts; row hover |
| Spot checks, trust card, check yourself | `report-front-styles.ts`, `report-levels.ts` | card padding; tinted trust pills; plain row list |
| Producer's note | `outcome-report-styles.ts` | a quiet gold card |
| Proofs fold, legend, closing line | `report-levels.ts`, `report-legend.ts` | card summary; legend left-aligned; producer mark roman with a left rule |
| EU header, two reports, tiles, obligation cards, judge matrix, findings, calendar marks | `compliance-styles.ts` | as section 2; calendar marks 11.5 px, wrapping, never clipped |

Tests step 2 updates or adds: the pixel goldens of the report pages (`ts/test/visual/`), the frame-guard browser test
on a case-set page with the new core styles, a token-only check for the report stylesheets like
`ts/test/token-only-styles.test.ts` (today it covers receipt and History only), and the hand look at Steven's bar.

## 5. Checks and the block-by-block comparison

<!-- BEGIN GENERATED CHECKS -->
Run by `report-visual-redesign/shoot.mjs` and `compare.mjs` in the render environment of section 1, 2026-12-04, on
the baseline pages and on the mockups as committed (option A) and with B-lite. To run them again, put the pages in
`<dir>/pages/{baseline,mockup,moved}/`, `report-visual-redesign/*.mjs` in `<dir>/shoot/` and `ci/visual/fonts.conf` in
`<dir>/`, then run `node shoot.mjs /w/pages/mockup /w/shots/mockup airline-week airline-month eu-week eu-month` (and
the same for `baseline` and `moved`, then `compare.mjs BASE MOCK OUT WIDTH`) in `$VISUAL_IMAGE` from `ci/visual/env`,
with `<dir>` mounted at `/w` and `FONTCONFIG_FILE=/w/fonts.conf`. The raw results are `checks/*.json` (each failure
count in full, with up to 20 failures listed per page and width) and `compare/*.json`.

- **Opens offline.** Each page is loaded twice, each time in a fresh browser context that is offline and has no
  fragment: once for the screenshot and the mouse check, once for the keyboard check. Over both loads no request was
  made for anything but the page's own file (another local file would count), no CSP violation was reported, no
  console error was logged, the seal bar reached "verified" (the bundle's own check ran), no presentation-failed
  refusal appeared and the report root was drawn.
- **One calendar, mouse and keyboard.** Each page has one calendar. Mouse: a click on the lower part of the first
  linked day tile (not its number) sets the day's fragment, shows that day's section and brings its heading into
  view. Keyboard: the second load is checked like the first (verified, the report root drawn, no refusal, one calendar),
  then Tab from its top until a day tile has focus, checking that the tile shows a
  focus outline, then Enter, with the same three checks. The open day is screenshotted (`-day.png`), then every fold
  in it is opened ("Show evidence" and the record lists) and the page is checked again for sideways overflow and
  contrast.
- **Contrast.** Every visible text run, and every `::before` and `::after` with text content (the toggle glyphs, the
  core's square mark, the mockup's Week column), has its colour composited over the first opaque background behind
  it (the worst stop of a gradient) and is measured against 4.5:1 (3:1 for 24 px, or 18.66 px bold, and up). The
  open day with all its folds open is included. Each segment of a day tile's bar, the only judgment breakdown a phone
  shows (the judged line is hidden under 600 px), is measured as a graphic against its tile at 3:1 (WCAG 1.4.11).

In short: every page, in both options and at every width, opened offline and verified, with no request, CSP
violation, console error, refusal or sideways overflow, and mouse and keyboard each opened a day from the one
calendar. No text run measured under AA and no bar segment under 3:1 in option A or B-lite. Today's pages have 52 to 1,318 text runs under AA per page and width,
more than half of them (2,486 of 4,538) in the slate grey #6b7482, and 18 undecided bar segments at 1.71 to 1.75:1.

**Baseline (today's page)**

| Page | Width | Seal bar | Refusal | Requests | CSP violations | Sideways overflow, page / open day (px) | Height (px) | Day sections shown on load | Mouse opens a day | Keyboard opens a day | Text runs / under AA | Bar segments / under 3:1 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| airline-week | 393 | verified | none | 0 | 0 | 0 / 0 | 10657 | 6 of 6 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 1022 / 52 | 6 / 1 |
| airline-week | 1280 | verified | none | 0 | 0 | 0 / 0 | 6973 | 6 of 6 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 1048 / 52 | 6 / 1 |
| airline-week | 1440 | verified | none | 0 | 0 | 0 / 0 | 6949 | 6 of 6 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 1048 / 52 | 6 / 1 |
| airline-month | 393 | verified | none | 0 | 0 | 0 / 0 | 20370 | 28 of 28 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 1904 / 96 | 29 / 2 |
| airline-month | 1280 | verified | none | 0 | 0 | 0 / 0 | 14999 | 28 of 28 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 2020 / 96 | 29 / 2 |
| airline-month | 1440 | verified | none | 0 | 0 | 0 / 0 | 14975 | 28 of 28 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 2020 / 96 | 29 / 2 |
| eu-week | 393 | verified | none | 0 | 0 | 0 / 0 | 31005 | 6 of 6 | yes | yes (157 Tabs, ring shown; second load verified, root, no refusal) | 2930 / 248 | 6 / 1 |
| eu-week | 1280 | verified | none | 0 | 0 | 0 / 0 | 19346 | 6 of 6 | yes | yes (157 Tabs, ring shown; second load verified, root, no refusal) | 3166 / 456 | 6 / 1 |
| eu-week | 1440 | verified | none | 0 | 0 | 0 / 0 | 19322 | 6 of 6 | yes | yes (157 Tabs, ring shown; second load verified, root, no refusal) | 3166 / 456 | 6 / 1 |
| eu-month | 393 | verified | none | 0 | 0 | 0 / 0 | 48382 | 28 of 28 | yes | yes (258 Tabs, ring shown; second load verified, root, no refusal) | 5858 / 298 | 29 / 2 |
| eu-month | 1280 | verified | none | 0 | 0 | 0 / 0 | 31955 | 28 of 28 | yes | yes (258 Tabs, ring shown; second load verified, root, no refusal) | 7000 / 1318 | 29 / 2 |
| eu-month | 1440 | verified | none | 0 | 0 | 0 / 0 | 31931 | 28 of 28 | yes | yes (258 Tabs, ring shown; second load verified, root, no refusal) | 7000 / 1318 | 29 / 2 |

**Mockup, option A**

| Page | Width | Seal bar | Refusal | Requests | CSP violations | Sideways overflow, page / open day (px) | Height (px) | Day sections shown on load | Mouse opens a day | Keyboard opens a day | Text runs / under AA | Bar segments / under 3:1 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| airline-week | 393 | verified | none | 0 | 0 | 0 / 0 | 8256 | 0 of 6 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 840 / 0 | 6 / 0 |
| airline-week | 1280 | verified | none | 0 | 0 | 0 / 0 | 5205 | 0 of 6 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 866 / 0 | 6 / 0 |
| airline-week | 1440 | verified | none | 0 | 0 | 0 / 0 | 5205 | 0 of 6 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 866 / 0 | 6 / 0 |
| airline-month | 393 | verified | none | 0 | 0 | 0 / 0 | 8556 | 0 of 28 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 950 / 0 | 29 / 0 |
| airline-month | 1280 | verified | none | 0 | 0 | 0 / 0 | 5718 | 0 of 28 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 1066 / 0 | 29 / 0 |
| airline-month | 1440 | verified | none | 0 | 0 | 0 / 0 | 5718 | 0 of 28 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 1066 / 0 | 29 / 0 |
| eu-week | 393 | verified | none | 0 | 0 | 0 / 0 | 25820 | 0 of 6 | yes | yes (157 Tabs, ring shown; second load verified, root, no refusal) | 2442 / 0 | 6 / 0 |
| eu-week | 1280 | verified | none | 0 | 0 | 0 / 0 | 17564 | 0 of 6 | yes | yes (157 Tabs, ring shown; second load verified, root, no refusal) | 2678 / 0 | 6 / 0 |
| eu-week | 1440 | verified | none | 0 | 0 | 0 / 0 | 17564 | 0 of 6 | yes | yes (157 Tabs, ring shown; second load verified, root, no refusal) | 2678 / 0 | 6 / 0 |
| eu-month | 393 | verified | none | 0 | 0 | 0 / 0 | 27779 | 0 of 28 | yes | yes (258 Tabs, ring shown; second load verified, root, no refusal) | 3191 / 0 | 29 / 0 |
| eu-month | 1280 | verified | none | 0 | 0 | 0 / 0 | 19273 | 0 of 28 | yes | yes (258 Tabs, ring shown; second load verified, root, no refusal) | 4333 / 0 | 29 / 0 |
| eu-month | 1440 | verified | none | 0 | 0 | 0 / 0 | 19273 | 0 of 28 | yes | yes (258 Tabs, ring shown; second load verified, root, no refusal) | 4333 / 0 | 29 / 0 |

**Mockup, B-lite (moved)**

| Page | Width | Seal bar | Refusal | Requests | CSP violations | Sideways overflow, page / open day (px) | Height (px) | Day sections shown on load | Mouse opens a day | Keyboard opens a day | Text runs / under AA | Bar segments / under 3:1 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| airline-week | 393 | verified | none | 0 | 0 | 0 / 0 | 8272 | 0 of 6 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 840 / 0 | 6 / 0 |
| airline-week | 1280 | verified | none | 0 | 0 | 0 / 0 | 5221 | 0 of 6 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 866 / 0 | 6 / 0 |
| airline-week | 1440 | verified | none | 0 | 0 | 0 / 0 | 5221 | 0 of 6 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 866 / 0 | 6 / 0 |
| airline-month | 393 | verified | none | 0 | 0 | 0 / 0 | 8572 | 0 of 28 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 950 / 0 | 29 / 0 |
| airline-month | 1280 | verified | none | 0 | 0 | 0 / 0 | 5734 | 0 of 28 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 1066 / 0 | 29 / 0 |
| airline-month | 1440 | verified | none | 0 | 0 | 0 / 0 | 5734 | 0 of 28 | yes | yes (14 Tabs, ring shown; second load verified, root, no refusal) | 1066 / 0 | 29 / 0 |
| eu-week | 393 | verified | none | 0 | 0 | 0 / 0 | 25836 | 0 of 6 | yes | yes (157 Tabs, ring shown; second load verified, root, no refusal) | 2442 / 0 | 6 / 0 |
| eu-week | 1280 | verified | none | 0 | 0 | 0 / 0 | 17580 | 0 of 6 | yes | yes (157 Tabs, ring shown; second load verified, root, no refusal) | 2678 / 0 | 6 / 0 |
| eu-week | 1440 | verified | none | 0 | 0 | 0 / 0 | 17580 | 0 of 6 | yes | yes (157 Tabs, ring shown; second load verified, root, no refusal) | 2678 / 0 | 6 / 0 |
| eu-month | 393 | verified | none | 0 | 0 | 0 / 0 | 27795 | 0 of 28 | yes | yes (258 Tabs, ring shown; second load verified, root, no refusal) | 3191 / 0 | 29 / 0 |
| eu-month | 1280 | verified | none | 0 | 0 | 0 / 0 | 19289 | 0 of 28 | yes | yes (258 Tabs, ring shown; second load verified, root, no refusal) | 4333 / 0 | 29 / 0 |
| eu-month | 1440 | verified | none | 0 | 0 | 0 / 0 | 19289 | 0 of 28 | yes | yes (258 Tabs, ring shown; second load verified, root, no refusal) | 4333 / 0 | 29 / 0 |

### Block by block, baseline against mockup

For every block the tables give whether its words and element tree are the same (a nested signature: each element,
its attributes and its children), where it sits and how tall it is at 1280 px, and the look the browser computed for
the block and its first heading. The same measurements at 393 and 1440 px are in `compare/*.json`, and the words and
elements are identical at every width. A day section reads `0, 0` in the mockups because it is closed until a tile
opens it (tester P2 3); opened, it is the `-day.png` screenshot. Font names are as the page asks: `ci/visual/fonts.conf`
draws every one in Liberation.

#### Option A

**airline-week** (words and element tree of `#app` and the notice identical to the baseline at 393, 1280 and 1440: yes; page height 10657 → 8256 px at 393, 6973 → 5205 px at 1280, 6949 → 5205 px at 1440)

| Block | Same words / elements | Top, height at 1280 (px) | Baseline look | Mockup look |
| --- | --- | --- | --- | --- |
| case-set notice | yes | 0, 218 → 55, 245 | bg #e3f1ea, border 1px #e3ded3, radius 10px, shadow none; head system-ui 16px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #1f2733 |
| title | yes | 234, 24 → 300, 131 | bg none, border none, radius 0px, shadow none; head system-ui 16px 700 normal #1f2733 | bg #232f42, border none, radius 0px, shadow yes; head Georgia 34px 700 normal #ffffff |
| aggregate strip | yes | 258, 304 → 457, 307 | bg #faf8f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 28px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 30px 700 normal #2a7453 |
| check counts and not-met rows | yes | 574, 268 → 780, 161 | bg none, border none, radius 0px, shadow none; head system-ui 14px 700 normal #1b2430 | bg none, border none, radius 0px, shadow none; head system-ui 13.5px 700 normal #3f4856 |
| opening line | yes | 859, 56 → 957, 70 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| seal bar | yes | 931, 52 → 1089, 52 | bg #e3f1ea, border 1px #2e7d5b, radius 10px, shadow none; head system-ui 16px 400 normal #1f2733 | bg #e3f1ea, border 1px #2e7d5b, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| witness notice | yes | 988, 39 → 1149, 39 | bg none, border none, radius 0px, shadow none; head system-ui 13px 400 normal #8a6a2f | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #8a6a2f |
| core identity | yes | 1027, 42 → 1192, 40 | bg none, border none, radius 0px, shadow none; head system-ui 16px 400 normal #1f5c99 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f5c99 |
| tier note(s) | yes | 1085, 20 → 1247, 19 | bg none, border none, radius 0px, shadow none; head -apple-system 13px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| outcomes card: case tiles | yes | 1161, 84 → 1308, 89 | bg none, border none, radius 0px, shadow none; head Georgia 32px 700 normal #2e7d5b | bg none, border none, radius 0px, shadow none; head system-ui 32px 700 normal #2e7d5b |
| outcomes card: title | yes | 1273, 42 → 1424, 40 | bg none, border none, radius 0px, shadow none; head Georgia 28px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head Georgia 26px 700 normal #232f42 |
| outcomes card: what was checked | yes | 1339, 240 → 1492, 212 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| outcomes card: result lines | yes | 1627, 317 → 1733, 314 | bg none, border none, radius 0px, shadow none; head -apple-system 14.5px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 |
| outcomes card: footnotes | yes | 1966, 222 → 2071, 177 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| calendar card | yes | 2245, 2457 → 2292, 460 | bg #ffffff, border 1px #e3ded3, radius 10px, shadow none; head system-ui 13px 400 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| calendar grid | yes | 2392, 184 → 2414, 199 | bg none, border none, radius 0px, shadow none; head system-ui 12px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 20px 700 normal #1f2733 |
| day sections | yes (shown 6 → 0 of 6) | 2689, 1910 → 0, 0 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 | bg #f8f7f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 15px 700 normal #232f42 |
| rules / tests table | yes | 4718, 1142 → 2768, 1272 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 22px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| human spot checks | yes | 5876, 185 → 4056, 186 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 22px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| trust card | yes | 6077, 293 → 4258, 317 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 19px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| how this page was checked | yes | 6386, 59 → 4591, 60 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 |
| producer's note | yes | 6461, 271 → 4667, 253 | bg #fbefd9, border 1px #e8a33d, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 | bg #fffaf0, border 1px #f0dcb4, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| proofs | yes | 6748, 54 → 4936, 55 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| legend | yes | 6818, 84 → 5007, 82 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 11.5px 400 normal #5f6877 |
| closing line | yes | 6918, 55 → 5105, 52 | bg none, border 1px #e3ded3, radius 0px, shadow none; head -apple-system 14px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |

**airline-month** (words and element tree of `#app` and the notice identical to the baseline at 393, 1280 and 1440: yes; page height 20370 → 8556 px at 393, 14999 → 5718 px at 1280, 14975 → 5718 px at 1440)

| Block | Same words / elements | Top, height at 1280 (px) | Baseline look | Mockup look |
| --- | --- | --- | --- | --- |
| case-set notice | yes | 0, 218 → 55, 245 | bg #e3f1ea, border 1px #e3ded3, radius 10px, shadow none; head system-ui 16px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #1f2733 |
| title | yes | 234, 24 → 300, 131 | bg none, border none, radius 0px, shadow none; head system-ui 16px 700 normal #1f2733 | bg #232f42, border none, radius 0px, shadow yes; head Georgia 34px 700 normal #ffffff |
| aggregate strip | yes | 258, 304 → 457, 307 | bg #faf8f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 28px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 30px 700 normal #2a7453 |
| check counts and not-met rows | yes | 574, 268 → 780, 161 | bg none, border none, radius 0px, shadow none; head system-ui 14px 700 normal #1b2430 | bg none, border none, radius 0px, shadow none; head system-ui 13.5px 700 normal #3f4856 |
| opening line | yes | 859, 56 → 957, 70 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| seal bar | yes | 931, 52 → 1089, 52 | bg #e3f1ea, border 1px #2e7d5b, radius 10px, shadow none; head system-ui 16px 400 normal #1f2733 | bg #e3f1ea, border 1px #2e7d5b, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| witness notice | yes | 988, 39 → 1149, 39 | bg none, border none, radius 0px, shadow none; head system-ui 13px 400 normal #8a6a2f | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #8a6a2f |
| core identity | yes | 1027, 42 → 1192, 40 | bg none, border none, radius 0px, shadow none; head system-ui 16px 400 normal #1f5c99 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f5c99 |
| tier note(s) | yes | 1085, 20 → 1247, 19 | bg none, border none, radius 0px, shadow none; head -apple-system 13px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| outcomes card: case tiles | yes | 1161, 84 → 1308, 89 | bg none, border none, radius 0px, shadow none; head Georgia 32px 700 normal #2e7d5b | bg none, border none, radius 0px, shadow none; head system-ui 32px 700 normal #2e7d5b |
| outcomes card: title | yes | 1273, 42 → 1424, 40 | bg none, border none, radius 0px, shadow none; head Georgia 28px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head Georgia 26px 700 normal #232f42 |
| outcomes card: what was checked | yes | 1339, 240 → 1492, 212 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| outcomes card: result lines | yes | 1627, 317 → 1733, 314 | bg none, border none, radius 0px, shadow none; head -apple-system 14.5px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 |
| outcomes card: footnotes | yes | 1966, 222 → 2071, 177 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| calendar card | yes | 2245, 10483 → 2292, 973 | bg #ffffff, border 1px #e3ded3, radius 10px, shadow none; head system-ui 13px 400 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| calendar grid | yes | 2392, 650 → 2414, 712 | bg none, border none, radius 0px, shadow none; head system-ui 12px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 20px 700 normal #1f2733 |
| day sections | yes (shown 28 → 0 of 28) | 3155, 9118 → 0, 0 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 | bg #f8f7f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 15px 700 normal #232f42 |
| rules / tests table | yes | 12744, 1142 → 3281, 1272 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 22px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| human spot checks | yes | 13902, 185 → 4569, 186 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 22px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| trust card | yes | 14103, 293 → 4772, 317 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 19px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| how this page was checked | yes | 14412, 59 → 5105, 60 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 |
| producer's note | yes | 14487, 271 → 5180, 253 | bg #fbefd9, border 1px #e8a33d, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 | bg #fffaf0, border 1px #f0dcb4, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| proofs | yes | 14774, 54 → 5449, 55 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| legend | yes | 14844, 84 → 5520, 82 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 11.5px 400 normal #5f6877 |
| closing line | yes | 14944, 55 → 5618, 52 | bg none, border 1px #e3ded3, radius 0px, shadow none; head -apple-system 14px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |

**eu-week** (words and element tree of `#app` and the notice identical to the baseline at 393, 1280 and 1440: yes; page height 31005 → 25820 px at 393, 19346 → 17564 px at 1280, 19322 → 17564 px at 1440)

| Block | Same words / elements | Top, height at 1280 (px) | Baseline look | Mockup look |
| --- | --- | --- | --- | --- |
| case-set notice | yes | 0, 242 → 55, 267 | bg #e3f1ea, border 1px #e3ded3, radius 10px, shadow none; head system-ui 16px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #1f2733 |
| title | yes | 258, 24 → 322, 131 | bg none, border none, radius 0px, shadow none; head system-ui 16px 700 normal #1f2733 | bg #232f42, border none, radius 0px, shadow yes; head Georgia 34px 700 normal #ffffff |
| aggregate strip | yes | 282, 348 → 478, 348 | bg #faf8f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 28px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 30px 700 normal #2a7453 |
| check counts and not-met rows | yes | 642, 244 → 842, 198 | bg none, border none, radius 0px, shadow none; head system-ui 14px 700 normal #1b2430 | bg none, border none, radius 0px, shadow none; head system-ui 13.5px 700 normal #3f4856 |
| opening line | yes | 902, 56 → 1057, 70 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| seal bar | yes | 974, 52 → 1173, 52 | bg #e3f1ea, border 1px #2e7d5b, radius 10px, shadow none; head system-ui 16px 400 normal #1f2733 | bg #e3f1ea, border 1px #2e7d5b, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| witness notice | yes | 1031, 39 → 1232, 39 | bg none, border none, radius 0px, shadow none; head system-ui 13px 400 normal #8a6a2f | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #8a6a2f |
| core identity | yes | 1070, 42 → 1275, 40 | bg none, border none, radius 0px, shadow none; head system-ui 16px 400 normal #1f5c99 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f5c99 |
| tier note(s) | yes | 1128, 137 → 1331, 136 | bg none, border none, radius 0px, shadow none; head -apple-system 13px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| EU header card | yes | 1304, 279 → 1502, 253 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 30px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 26px 700 normal #232f42 |
| EU two reports | yes | 1599, 328 → 1771, 325 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 16px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #232f42 |
| EU four tiles | yes | 1943, 90 → 2112, 126 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| EU obligation cards | yes | 2057, 3730 → 2279, 3987 | bg none, border none, radius 0px, shadow none; head Georgia 21px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head Georgia 20px 700 normal #232f42 |
| EU judge checked by people | yes | 14158, 215 → 15182, 205 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| calendar card | yes | 14389, 4323 → 15403, 1451 | bg #ffffff, border 1px #e3ded3, radius 10px, shadow none; head system-ui 13px 400 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| calendar grid | yes | 14536, 262 → 15525, 326 | bg none, border none, radius 0px, shadow none; head system-ui 12px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 20px 700 normal #1f2733 |
| day sections | yes (shown 6 → 0 of 6) | 14911, 2821 → 0, 0 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 | bg #f8f7f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 15px 700 normal #232f42 |
| rules / tests table | yes | 5803, 7160 → 6282, 7738 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| findings | yes | 12979, 980 → 14036, 997 | bg #fffbf2, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| human spot checks | yes | 14158, 215 → 15182, 205 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| trust card | yes | 18744, 287 → 16886, 317 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| how this page was checked | yes | 19047, 59 → 17219, 60 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 |
| proofs | yes | 19122, 53 → 17295, 55 | bg #ffffff, border none, radius 14px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| legend | yes | 19191, 84 → 17366, 82 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 11.5px 400 normal #5f6877 |
| closing line | yes | 19291, 55 → 17464, 52 | bg none, border 1px #e3ded3, radius 0px, shadow none; head -apple-system 14px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |

**eu-month** (words and element tree of `#app` and the notice identical to the baseline at 393, 1280 and 1440: yes; page height 48382 → 27779 px at 393, 31955 → 19273 px at 1280, 31931 → 19273 px at 1440)

| Block | Same words / elements | Top, height at 1280 (px) | Baseline look | Mockup look |
| --- | --- | --- | --- | --- |
| case-set notice | yes | 0, 242 → 55, 267 | bg #e3f1ea, border 1px #e3ded3, radius 10px, shadow none; head system-ui 16px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #1f2733 |
| title | yes | 258, 24 → 322, 131 | bg none, border none, radius 0px, shadow none; head system-ui 16px 700 normal #1f2733 | bg #232f42, border none, radius 0px, shadow yes; head Georgia 34px 700 normal #ffffff |
| aggregate strip | yes | 282, 348 → 478, 348 | bg #faf8f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 28px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 30px 700 normal #2a7453 |
| check counts and not-met rows | yes | 642, 268 → 842, 236 | bg none, border none, radius 0px, shadow none; head system-ui 14px 700 normal #1b2430 | bg none, border none, radius 0px, shadow none; head system-ui 13.5px 700 normal #3f4856 |
| opening line | yes | 926, 56 → 1094, 70 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| seal bar | yes | 998, 52 → 1210, 52 | bg #e3f1ea, border 1px #2e7d5b, radius 10px, shadow none; head system-ui 16px 400 normal #1f2733 | bg #e3f1ea, border 1px #2e7d5b, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| witness notice | yes | 1056, 39 → 1270, 39 | bg none, border none, radius 0px, shadow none; head system-ui 13px 400 normal #8a6a2f | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #8a6a2f |
| core identity | yes | 1095, 42 → 1312, 40 | bg none, border none, radius 0px, shadow none; head system-ui 16px 400 normal #1f5c99 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f5c99 |
| tier note(s) | yes | 1152, 137 → 1368, 136 | bg none, border none, radius 0px, shadow none; head -apple-system 13px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| EU header card | yes | 1329, 279 → 1540, 253 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 30px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 26px 700 normal #232f42 |
| EU two reports | yes | 1623, 328 → 1809, 325 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 16px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #232f42 |
| EU four tiles | yes | 1968, 90 → 2150, 126 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| EU obligation cards | yes | 2081, 3854 → 2316, 4119 | bg none, border none, radius 0px, shadow none; head Georgia 21px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head Georgia 20px 700 normal #232f42 |
| EU judge checked by people | yes | 14920, 215 → 15847, 205 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| calendar card | yes | 15151, 16170 → 16068, 2496 | bg #ffffff, border 1px #e3ded3, radius 10px, shadow none; head system-ui 13px 400 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| calendar grid | yes | 15297, 1040 → 16190, 1371 | bg none, border none, radius 0px, shadow none; head system-ui 12px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 20px 700 normal #1f2733 |
| day sections | yes (shown 28 → 0 of 28) | 16451, 13538 → 0, 0 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 | bg #f8f7f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 15px 700 normal #232f42 |
| rules / tests table | yes | 5951, 7679 → 6451, 8137 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| findings | yes | 13646, 1075 → 14604, 1093 | bg #fffbf2, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| human spot checks | yes | 14920, 215 → 15847, 205 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| trust card | yes | 31353, 287 → 18595, 317 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| how this page was checked | yes | 31656, 59 → 18928, 60 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 |
| proofs | yes | 31731, 53 → 19004, 55 | bg #ffffff, border none, radius 14px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| legend | yes | 31800, 84 → 19075, 82 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 11.5px 400 normal #5f6877 |
| closing line | yes | 31900, 55 → 19173, 52 | bg none, border 1px #e3ded3, radius 0px, shadow none; head -apple-system 14px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |

#### B-lite (moved)

The tops differ from option A because the case-set notice moves below the report (section 6).

**airline-week** (words and element tree of `#app` and the notice identical to the baseline at 393, 1280 and 1440: yes; page height 10657 → 8272 px at 393, 6973 → 5221 px at 1280, 6949 → 5221 px at 1440)

| Block | Same words / elements | Top, height at 1280 (px) | Baseline look | Mockup look |
| --- | --- | --- | --- | --- |
| case-set notice | yes | 0, 218 → 4944, 245 | bg #e3f1ea, border 1px #e3ded3, radius 10px, shadow none; head system-ui 16px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #1f2733 |
| title | yes | 234, 24 → 39, 131 | bg none, border none, radius 0px, shadow none; head system-ui 16px 700 normal #1f2733 | bg #232f42, border none, radius 0px, shadow yes; head Georgia 34px 700 normal #ffffff |
| aggregate strip | yes | 258, 304 → 196, 307 | bg #faf8f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 28px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 30px 700 normal #2a7453 |
| check counts and not-met rows | yes | 574, 268 → 519, 161 | bg none, border none, radius 0px, shadow none; head system-ui 14px 700 normal #1b2430 | bg none, border none, radius 0px, shadow none; head system-ui 13.5px 700 normal #3f4856 |
| opening line | yes | 859, 56 → 696, 70 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| seal bar | yes | 931, 52 → 828, 52 | bg #e3f1ea, border 1px #2e7d5b, radius 10px, shadow none; head system-ui 16px 400 normal #1f2733 | bg #e3f1ea, border 1px #2e7d5b, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| witness notice | yes | 988, 39 → 888, 39 | bg none, border none, radius 0px, shadow none; head system-ui 13px 400 normal #8a6a2f | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #8a6a2f |
| core identity | yes | 1027, 42 → 930, 40 | bg none, border none, radius 0px, shadow none; head system-ui 16px 400 normal #1f5c99 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f5c99 |
| tier note(s) | yes | 1085, 20 → 986, 19 | bg none, border none, radius 0px, shadow none; head -apple-system 13px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| outcomes card: case tiles | yes | 1161, 84 → 1046, 89 | bg none, border none, radius 0px, shadow none; head Georgia 32px 700 normal #2e7d5b | bg none, border none, radius 0px, shadow none; head system-ui 32px 700 normal #2e7d5b |
| outcomes card: title | yes | 1273, 42 → 1163, 40 | bg none, border none, radius 0px, shadow none; head Georgia 28px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head Georgia 26px 700 normal #232f42 |
| outcomes card: what was checked | yes | 1339, 240 → 1231, 212 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| outcomes card: result lines | yes | 1627, 317 → 1472, 314 | bg none, border none, radius 0px, shadow none; head -apple-system 14.5px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 |
| outcomes card: footnotes | yes | 1966, 222 → 1810, 177 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| calendar card | yes | 2245, 2457 → 2031, 460 | bg #ffffff, border 1px #e3ded3, radius 10px, shadow none; head system-ui 13px 400 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| calendar grid | yes | 2392, 184 → 2153, 199 | bg none, border none, radius 0px, shadow none; head system-ui 12px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 20px 700 normal #1f2733 |
| day sections | yes (shown 6 → 0 of 6) | 2689, 1910 → 0, 0 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 | bg #f8f7f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 15px 700 normal #232f42 |
| rules / tests table | yes | 4718, 1142 → 2507, 1272 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 22px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| human spot checks | yes | 5876, 185 → 3795, 186 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 22px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| trust card | yes | 6077, 293 → 3997, 317 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 19px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| how this page was checked | yes | 6386, 59 → 4330, 60 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 |
| producer's note | yes | 6461, 271 → 4406, 253 | bg #fbefd9, border 1px #e8a33d, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 | bg #fffaf0, border 1px #f0dcb4, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| proofs | yes | 6748, 54 → 4675, 55 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| legend | yes | 6818, 84 → 4746, 82 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 11.5px 400 normal #5f6877 |
| closing line | yes | 6918, 55 → 4844, 52 | bg none, border 1px #e3ded3, radius 0px, shadow none; head -apple-system 14px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |

**airline-month** (words and element tree of `#app` and the notice identical to the baseline at 393, 1280 and 1440: yes; page height 20370 → 8572 px at 393, 14999 → 5734 px at 1280, 14975 → 5734 px at 1440)

| Block | Same words / elements | Top, height at 1280 (px) | Baseline look | Mockup look |
| --- | --- | --- | --- | --- |
| case-set notice | yes | 0, 218 → 5457, 245 | bg #e3f1ea, border 1px #e3ded3, radius 10px, shadow none; head system-ui 16px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #1f2733 |
| title | yes | 234, 24 → 39, 131 | bg none, border none, radius 0px, shadow none; head system-ui 16px 700 normal #1f2733 | bg #232f42, border none, radius 0px, shadow yes; head Georgia 34px 700 normal #ffffff |
| aggregate strip | yes | 258, 304 → 196, 307 | bg #faf8f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 28px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 30px 700 normal #2a7453 |
| check counts and not-met rows | yes | 574, 268 → 519, 161 | bg none, border none, radius 0px, shadow none; head system-ui 14px 700 normal #1b2430 | bg none, border none, radius 0px, shadow none; head system-ui 13.5px 700 normal #3f4856 |
| opening line | yes | 859, 56 → 696, 70 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| seal bar | yes | 931, 52 → 828, 52 | bg #e3f1ea, border 1px #2e7d5b, radius 10px, shadow none; head system-ui 16px 400 normal #1f2733 | bg #e3f1ea, border 1px #2e7d5b, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| witness notice | yes | 988, 39 → 888, 39 | bg none, border none, radius 0px, shadow none; head system-ui 13px 400 normal #8a6a2f | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #8a6a2f |
| core identity | yes | 1027, 42 → 930, 40 | bg none, border none, radius 0px, shadow none; head system-ui 16px 400 normal #1f5c99 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f5c99 |
| tier note(s) | yes | 1085, 20 → 986, 19 | bg none, border none, radius 0px, shadow none; head -apple-system 13px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| outcomes card: case tiles | yes | 1161, 84 → 1046, 89 | bg none, border none, radius 0px, shadow none; head Georgia 32px 700 normal #2e7d5b | bg none, border none, radius 0px, shadow none; head system-ui 32px 700 normal #2e7d5b |
| outcomes card: title | yes | 1273, 42 → 1163, 40 | bg none, border none, radius 0px, shadow none; head Georgia 28px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head Georgia 26px 700 normal #232f42 |
| outcomes card: what was checked | yes | 1339, 240 → 1231, 212 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| outcomes card: result lines | yes | 1627, 317 → 1472, 314 | bg none, border none, radius 0px, shadow none; head -apple-system 14.5px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 |
| outcomes card: footnotes | yes | 1966, 222 → 1810, 177 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| calendar card | yes | 2245, 10483 → 2031, 973 | bg #ffffff, border 1px #e3ded3, radius 10px, shadow none; head system-ui 13px 400 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| calendar grid | yes | 2392, 650 → 2153, 712 | bg none, border none, radius 0px, shadow none; head system-ui 12px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 20px 700 normal #1f2733 |
| day sections | yes (shown 28 → 0 of 28) | 3155, 9118 → 0, 0 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 | bg #f8f7f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 15px 700 normal #232f42 |
| rules / tests table | yes | 12744, 1142 → 3020, 1272 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 22px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| human spot checks | yes | 13902, 185 → 4308, 186 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 22px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| trust card | yes | 14103, 293 → 4510, 317 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 19px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| how this page was checked | yes | 14412, 59 → 4843, 60 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 |
| producer's note | yes | 14487, 271 → 4919, 253 | bg #fbefd9, border 1px #e8a33d, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 | bg #fffaf0, border 1px #f0dcb4, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| proofs | yes | 14774, 54 → 5188, 55 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| legend | yes | 14844, 84 → 5259, 82 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 11.5px 400 normal #5f6877 |
| closing line | yes | 14944, 55 → 5357, 52 | bg none, border 1px #e3ded3, radius 0px, shadow none; head -apple-system 14px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |

**eu-week** (words and element tree of `#app` and the notice identical to the baseline at 393, 1280 and 1440: yes; page height 31005 → 25836 px at 393, 19346 → 17580 px at 1280, 19322 → 17580 px at 1440)

| Block | Same words / elements | Top, height at 1280 (px) | Baseline look | Mockup look |
| --- | --- | --- | --- | --- |
| case-set notice | yes | 0, 242 → 17281, 267 | bg #e3f1ea, border 1px #e3ded3, radius 10px, shadow none; head system-ui 16px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #1f2733 |
| title | yes | 258, 24 → 39, 131 | bg none, border none, radius 0px, shadow none; head system-ui 16px 700 normal #1f2733 | bg #232f42, border none, radius 0px, shadow yes; head Georgia 34px 700 normal #ffffff |
| aggregate strip | yes | 282, 348 → 196, 348 | bg #faf8f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 28px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 30px 700 normal #2a7453 |
| check counts and not-met rows | yes | 642, 244 → 560, 198 | bg none, border none, radius 0px, shadow none; head system-ui 14px 700 normal #1b2430 | bg none, border none, radius 0px, shadow none; head system-ui 13.5px 700 normal #3f4856 |
| opening line | yes | 902, 56 → 774, 70 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| seal bar | yes | 974, 52 → 890, 52 | bg #e3f1ea, border 1px #2e7d5b, radius 10px, shadow none; head system-ui 16px 400 normal #1f2733 | bg #e3f1ea, border 1px #2e7d5b, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| witness notice | yes | 1031, 39 → 950, 39 | bg none, border none, radius 0px, shadow none; head system-ui 13px 400 normal #8a6a2f | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #8a6a2f |
| core identity | yes | 1070, 42 → 992, 40 | bg none, border none, radius 0px, shadow none; head system-ui 16px 400 normal #1f5c99 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f5c99 |
| tier note(s) | yes | 1128, 137 → 1048, 136 | bg none, border none, radius 0px, shadow none; head -apple-system 13px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| EU header card | yes | 1304, 279 → 1220, 253 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 30px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 26px 700 normal #232f42 |
| EU two reports | yes | 1599, 328 → 1488, 325 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 16px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #232f42 |
| EU four tiles | yes | 1943, 90 → 1830, 126 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| EU obligation cards | yes | 2057, 3730 → 1996, 3987 | bg none, border none, radius 0px, shadow none; head Georgia 21px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head Georgia 20px 700 normal #232f42 |
| EU judge checked by people | yes | 14158, 215 → 14900, 205 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| calendar card | yes | 14389, 4323 → 15121, 1451 | bg #ffffff, border 1px #e3ded3, radius 10px, shadow none; head system-ui 13px 400 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| calendar grid | yes | 14536, 262 → 15243, 326 | bg none, border none, radius 0px, shadow none; head system-ui 12px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 20px 700 normal #1f2733 |
| day sections | yes (shown 6 → 0 of 6) | 14911, 2821 → 0, 0 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 | bg #f8f7f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 15px 700 normal #232f42 |
| rules / tests table | yes | 5803, 7160 → 5999, 7738 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| findings | yes | 12979, 980 → 13753, 997 | bg #fffbf2, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| human spot checks | yes | 14158, 215 → 14900, 205 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| trust card | yes | 18744, 287 → 16603, 317 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| how this page was checked | yes | 19047, 59 → 16936, 60 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 |
| proofs | yes | 19122, 53 → 17012, 55 | bg #ffffff, border none, radius 14px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| legend | yes | 19191, 84 → 17083, 82 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 11.5px 400 normal #5f6877 |
| closing line | yes | 19291, 55 → 17181, 52 | bg none, border 1px #e3ded3, radius 0px, shadow none; head -apple-system 14px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |

**eu-month** (words and element tree of `#app` and the notice identical to the baseline at 393, 1280 and 1440: yes; page height 48382 → 27795 px at 393, 31955 → 19289 px at 1280, 31931 → 19289 px at 1440)

| Block | Same words / elements | Top, height at 1280 (px) | Baseline look | Mockup look |
| --- | --- | --- | --- | --- |
| case-set notice | yes | 0, 242 → 18990, 267 | bg #e3f1ea, border 1px #e3ded3, radius 10px, shadow none; head system-ui 16px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #1f2733 |
| title | yes | 258, 24 → 39, 131 | bg none, border none, radius 0px, shadow none; head system-ui 16px 700 normal #1f2733 | bg #232f42, border none, radius 0px, shadow yes; head Georgia 34px 700 normal #ffffff |
| aggregate strip | yes | 282, 348 → 196, 348 | bg #faf8f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 28px 700 normal #2e7d5b | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 30px 700 normal #2a7453 |
| check counts and not-met rows | yes | 642, 268 → 560, 236 | bg none, border none, radius 0px, shadow none; head system-ui 14px 700 normal #1b2430 | bg none, border none, radius 0px, shadow none; head system-ui 13.5px 700 normal #3f4856 |
| opening line | yes | 926, 56 → 811, 70 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| seal bar | yes | 998, 52 → 927, 52 | bg #e3f1ea, border 1px #2e7d5b, radius 10px, shadow none; head system-ui 16px 400 normal #1f2733 | bg #e3f1ea, border 1px #2e7d5b, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| witness notice | yes | 1056, 39 → 987, 39 | bg none, border none, radius 0px, shadow none; head system-ui 13px 400 normal #8a6a2f | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #8a6a2f |
| core identity | yes | 1095, 42 → 1030, 40 | bg none, border none, radius 0px, shadow none; head system-ui 16px 400 normal #1f5c99 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f5c99 |
| tier note(s) | yes | 1152, 137 → 1085, 136 | bg none, border none, radius 0px, shadow none; head -apple-system 13px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |
| EU header card | yes | 1329, 279 → 1257, 253 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 30px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 26px 700 normal #232f42 |
| EU two reports | yes | 1623, 328 → 1526, 325 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 16px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 700 normal #232f42 |
| EU four tiles | yes | 1968, 90 → 1867, 126 | bg none, border none, radius 0px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 15px 400 normal #1f2733 |
| EU obligation cards | yes | 2081, 3854 → 2033, 4119 | bg none, border none, radius 0px, shadow none; head Georgia 21px 700 normal #232f42 | bg none, border none, radius 0px, shadow none; head Georgia 20px 700 normal #232f42 |
| EU judge checked by people | yes | 14920, 215 → 15564, 205 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| calendar card | yes | 15151, 16170 → 15785, 2496 | bg #ffffff, border 1px #e3ded3, radius 10px, shadow none; head system-ui 13px 400 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 17px 700 normal #232f42 |
| calendar grid | yes | 15297, 1040 → 15907, 1371 | bg none, border none, radius 0px, shadow none; head system-ui 12px 400 normal #1f2733 | bg none, border none, radius 0px, shadow none; head system-ui 20px 700 normal #1f2733 |
| day sections | yes (shown 28 → 0 of 28) | 16451, 13538 → 0, 0 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 15px 700 normal #1f2733 | bg #f8f7f4, border 1px #e3ded3, radius 10px, shadow none; head Georgia 15px 700 normal #232f42 |
| rules / tests table | yes | 5951, 7679 → 6169, 8137 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| findings | yes | 13646, 1075 → 14321, 1093 | bg #fffbf2, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| human spot checks | yes | 14920, 215 → 15564, 205 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| trust card | yes | 31353, 287 → 18312, 317 | bg #ffffff, border none, radius 14px, shadow none; head Georgia 21px 700 normal #232f42 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head Georgia 20px 700 normal #232f42 |
| how this page was checked | yes | 31656, 59 → 18646, 60 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 14px 700 normal #6b7482 |
| proofs | yes | 31731, 53 → 18721, 55 | bg #ffffff, border none, radius 14px, shadow none; head -apple-system 16px 400 normal #1f2733 | bg #ffffff, border 1px #e3ded3, radius 14px, shadow none; head system-ui 15px 400 normal #1f2733 |
| legend | yes | 31800, 84 → 18792, 82 | bg none, border none, radius 0px, shadow none; head -apple-system 12.5px 400 normal #6b7482 | bg none, border none, radius 0px, shadow none; head system-ui 11.5px 400 normal #5f6877 |
| closing line | yes | 31900, 55 → 18890, 52 | bg none, border 1px #e3ded3, radius 0px, shadow none; head -apple-system 14px 400 normal #6b7482 | bg none, border 1px #e3ded3, radius 0px, shadow none; head system-ui 12.5px 400 normal #5f6877 |

<!-- END GENERATED CHECKS -->

## 6. The two structural findings: B-lite proposed, option A drawn as the alternative

The tester's P1 1 (the case-set notice, an eight-line paragraph across the full width above everything) and P1 2 (the
core's older stack, about 1,300 px at 1280 px wide, before the report's own card) change what comes first on the page,
which is structure. Ethan chose B-lite (2026-12-04, "行吧赶紧的", relayed by the coordinator), so #963 stays a change
of look that needs no spec change.

- **B-lite, proposed** (`--variant moved`; `png/<page>-moved-*`). Everything the specs and the frame guard place stays
  where it is: the header, the core's opening (the strip with its mock-judge mark, the check counts, the module's one
  line), the seal bar with its witness notice, the core identity line, then the report's own card and the rest of the
  report. Only evidencebook's case-set notice moves, from above everything to after the report, so the title band
  comes first. At 1280 px the title and the core's opening then fill the first screen. On a 393 px phone the
  first 900 px screen holds the title band, the whole strip (221 to 762 px on airline-week) and the start of the
  check counts; the headline sentence starts at 1141 px, below it (`compare/moved-airline-week-393.json`). The
  mockup draws the move with CSS `order` on `<body>`'s children; step 2 moves the element itself in evidencebook's
  `markCaseSet` (evidencebook's `report/report.go`, which adds the notice after `BuildOfflineHTML`). No spec, no frame
  guard and no viewer element changes. P1 2 is answered by the look (the older stack is restyled and the cream band
  ties it to the headline), not by moving it.
- **Option A, kept in place, the alternative** (`build-mockups.py`; `png/<page>-mockup-*`). The notice moves into the
  column as a card and stays above the title; the older stack is restyled where it is today.

**Full B, a possible later change for Steven, not part of #963.** Ethan first chose B: the report's own card first
under the title, the core's older stack after it, the notice last. Step 2 could not ship that as CSS order (the
visual order would differ from the reading and Tab order); it would move the elements, which today three rules
forbid, in this order of authority:

1. agent-action-capsule's `spec/verification-display-v0.md` section 6.2 (main 65bba817), normative for every runtime:
   on a verified or incomplete Result page only the Result's aggregate with any notice that qualifies it, the check
   counts with their not-met links, and one line from the module come before the banner, "and nothing else before
   the banner";
2. this repository's presentation contract, `spec/presentation-contract-v0.md` section 9.1, which restates it ("Nothing
   a module, a section or a composed layout supplies goes above it [the strip]");
3. the runtime's frame guard (`stripIntact` and the part-order checks in `ts/src/evidence-graph-view.ts`: L0 directly
   after the header, the strip first in L0, the rest of L0 after the banner's parts, the identity line first in it).

Full B would need an amendment to 6.2 in generic words through that repository's spec gate with Steven's approval of
the exact head, then 9.1, then the guard, then `markCaseSet`. Its costs: the guard checks structure, not numbers, so
a module's figures would be the first a reader sees, before the core's figures from the checked Result, which is what
today's rule prevents; and the mock-judge mark would come after the report's results unless the amendment also
moved it. It is recorded here for Steven to raise later if he wants it; it is not in this note's ruling request.

- **Folding instead of moving** (either option): the notice could show its lead sentence with the rest behind a
  disclosure, and the older stack's tiles could be dropped where the report's tiles state the same counts (the
  tester's "counts repeat" note; Sherlock2 allows the headline and the first tile to both state the counts, a third
  statement not). Folding needs elements CSS cannot add, so it is described here, not drawn.

## 6a. Each case card folds on its own (added by Ethan, 2026-12-04)

Ethan added this to #963 for Sherlock2 to confirm: every case card on the outcome and EU AI Act pages gets its own
fold. Today a card (`article.conv`, built by `renderConversation` in `ts/src/outcome-report-view.ts` and
`renderSession` in `ts/src/compliance-view.ts`) opens in place inside the toggle that lists it, and never folds by itself; only
that toggle folds. The code says so on purpose: "a conversation is never a toggle of its own" (`report-levels.ts`,
the level description, from #41) and "a conversation's body inside an open level-1 toggle, in place (never a
toggle)" (`lazyBody`).

**What it looks like.** The card's header row stays visible (`.conv-h`: the case id, the result pill, the line
naming the rules it missed or could not decide, the model and date, and the withheld-text note when there is one),
with the toggle glyph first, as every other toggle on the page has it. The body (`.conv-slot`: each rule's result,
the conversation, its proofs) folds under it. A list of cases then reads as a list of one-line rows, which is what
the tester's "every day open" finding (P2 3) asked of the days, applied to the cases inside a day.

**The nesting rule it meets.** One rule holds on every report page, SEAMS ruling 11 (`nestingProblems`,
`ts/src/report-levels.ts:206`; README "One nesting rule"): a level-2 toggle may sit inside a level-1 toggle and
nothing goes deeper. A card sits inside a level-1 toggle (for example a result line's "Show the 9 conversations"), and its body already holds level-2 toggles: "The conversation"
(`report-levels.ts:917`), the spot check (`spotCheckToggle`, `ts/src/spot-check.ts:235`), and a number's "Show
evidence" list wherever one is drawn in the body (`details.cv-ev`, level 2, `report-levels.ts:809`). A card fold
between them would put each of those three toggles deep. So the fold
needs one of two changes:

- **Option 1, the card is the level-2 toggle (recommended).** The card's fold becomes the level-2 toggle, and every
  level-2 toggle its body holds today (the conversation, the spot check, a "Show evidence" list) is shown in place
  when the card is open, no longer behind its own toggle. The rule stays as it is (two levels), the depth a reader
  clicks through stays two, and what changes is the meaning of level 2: one case, opened, instead of one part of a
  case. `report-levels.ts`'s level description (which says level 2 is "the proofs for one conversation") and
  `lazyBody` change with it; the presentation contract's 9.1 already says each L1 item is "a `details` disclosure",
  so it needs no change. Step 2's check is `nestingProblems` over all four pages with every toggle open.
- **Option 2, a third toggle level.** The card folds and "The conversation" stays a toggle inside it. That breaks
  SEAMS ruling 11 and needs Steven to change the ruling, then `nestingProblems` and `capsule_viewer.kit.check_nesting`.

**Default open state and lifecycle (proposed).** Each of these is a change step 2 makes and tests; today's code
does none of them for a card, because a card has never folded.

- Opening the list: when the toggle that lists the cards opens, every card in it is closed (header rows only); a
  list of exactly one card opens that card.
- The view's depth: `applyDepth` (`ts/src/report-front.ts:179`) opens the cards with the other `details.lv` toggles of
  the regions it opens; where it opens level 2, every card is open, the one-card rule included.
- A link to a card: `caseHref` is followed by `revealCase` (`ts/src/report-levels.ts:1008`), which today opens each
  toggle around the card starting at the card's parent. With the case's address on the card's own `<details>`, it
  must open that toggle too.
- A not-met link: the core's link to a row's not-met claims (`ts/src/evidence-graph-view.ts`, near line 2250) today
  opens the row, reveals the first claim's case and focuses that claim. 9.1 requires every one of those claims shown,
  so it must open every card that holds one of them, not only the first, and focus the first.
- Print: `beforeprint` (`watchPrint`, `report-levels.ts:324`) today only builds pending bodies; it must also open
  every card in an open list for the print, and close again those it opened after printing. Cards have never
  folded, so a printed list has always shown every card's body; a folded card on paper would lose its evidence. The
  other toggles print as the reader left them, as today.
- No script: a page built for no script writes every body (`fillForNoScript`) and leaves each card open or closed as
  the depth left it, as it does the other toggles.
- The offline file's conversation links: today each conversation is kept once, in the core's records section, and
  `linkConversations` (`report-levels.ts:1130`) replaces a card's `details[data-section="conversation"]` with a link
  to it. In option 1 the conversation is no longer a toggle, so step 2 moves that `data-section` and `data-record`
  to the in-place conversation block and `linkConversations` replaces that block.

**Not drawn.** The mockups cannot show it: a fold needs a `<details>` element (or a script), and the mockups add no
element. The open-day screenshots show the cards as they are today, open. Step 2 draws it.

## 7. For Sherlock2: labels and marks the layout adds

- "Week" (the calendar's eighth column head; "Wk" under 760 px) and "Blind check" (each week's cell), "blind check"
  being the design target's word (`docs/design-targets/outcomes-report-sample.html`, its calendar lede and legend).
  Sherlock2 ruled the words (buzz://message?channel=0d760ea3-529d-4dec-b309-24184967f8e0&id=0e1b3d963fa8d76ff03afde8168399270f85c7b9f1511997248b8d80fa2573c0&thread=fda52578b291b46d5de129f293081fded583574dcb6646ddb4f0f1515bb0378a):
  "Case-set report", "Week", "Wk" and "Blind check" stand; the rater is whoever the user chose (in the demo a model
  session), so a week's cell shows the sealed `rater_ref`, never "a person", and the colour token is `--rpt-rater`;
  a week with no blind check reads "none sealed" (not "not stated", which would suggest a check that happened but
  was not written down). The mockup writes "none sealed" in every week as a placeholder, from CSS, only to show the
  column. In step 2 the column is a real header cell and one cell per week, filled from the report's own data for
  that week (the blind checks the Result's calibration claims cite, placed in the Monday-to-Sunday UTC week their
  calibration summary was computed, `blindChecksOf` in `ts/src/report-view-render.ts`; capsule-viewer#1004), and "none sealed"
  appears only for a week that has none, drawn plainly so it does not read as a failure; the words come from the
  wording pack.
- The producer mark: roman text with a 2 px brown (`--rpt-accent-ink`) left rule instead of italics. Violet is the
  page's colour for judged results, so the rule does not use it. The legend's "producer" chip is unchanged.
- The title band's label, "Case-set report" (new words, uppercase in the band, as the target's "Monthly outcome
  report" label). The mockup draws it from CSS; step 2 takes it from the wording pack.
- The mock-judge line in the title band, as the target's sample pill: today 9.1 puts it in the core strip, with the
  aggregate it qualifies, and the mockup leaves it there, first in the strip, at the top of the cream band (one CSS
  try at the band was refused by the frame check, section 2). Drawing it in the band means the core draws it in the
  header chrome: a change to 9.1, and a question under AAC 6.2, which places a notice that qualifies the aggregate
  with the aggregate. May the mark stand apart from the aggregate, in the band, or does it stay in the strip?
- The case card fold (section 6a): option 1 (the card is the level-2 toggle, the conversation shown in place when
  the card is open) or option 2 (a third toggle level, which changes SEAMS ruling 11), and the default open state.
- No other word changes. A "Day by day" heading over the calendar (tester P3 12) would be a new label; not drawn,
  listed as optional.
- Should a case-set page that carries no case-set notice (built by another tool) take the new look too? Step 2 as
  proposed keys the look to the notice.
- Should the single-Result report and the generic contract report take the same look later? This note keeps them
  unchanged.

## 8. Tester findings not covered by a look change

These are wording, data or behaviour, outside this step (#963: wording only where the layout needs a label). Each is
for the coordinator to route:

- P2 5, the same 50 case books with different seal lines (airline "Sealed 2025-11-01 – 2025-11-30", EU "Sealed
  2026-12-04").
- P2 6, the EU strip's 950 evaluations beside 1,800 sealed requirement evaluations, unexplained.
- P2 7, the EU strip's out-of-scope note printed twice.
- P2 8, the EU reader text items (pack dashes, a recomputed row described as judged, "TIER DIFFERS ACROSS REPORTS",
  "Rule not stated", the sample owner placeholder).
- P3 10's raw `not_met` and `not_evaluable` in the day sections, P3 11 (the week's title without its period), P3 12's
  "No cases" against the RUNBOOK's "Not run".
- Known open: #940 (the unstated conversation note, lane cv-940-withheld-reasons) and #944 (`deal.sep.comma`, lane
  cv-944-duplicate-wording-key).

## 9. Not changed, and limits

- Dark (capsule-viewer#1275): a report page follows the reader's colour scheme on screen. The shell declares
  `color-scheme: light dark` on `html` for a page that carries the report chrome (`#app.cv-shell-chrome`) or the style element the report/v1 rules page
  and the evaluation summary carry (`style[data-report-page-css]`), at `:where()`
  specificity so a scheme the host declares wins; a receipt and the other pages declare none. The `--rpt-*` tokens, the
  `.cc` and `.oi` frame variables and the literals the report styles paint with read `--aac-rpt-*`, `--aac-pal-*` and
  `--aac-lit-*` `light-dark()` pairs the shell generates from `tokens/tokens.json` (`report-dark`, `palette-dark`,
  `literal`); a browser without `light-dark()` keeps the light values. The navy bands stay navy in dark. Print is light
  whatever the host declares (`html:root:root`). The dark pixel goldens and V11 cover every report page kind.
- Print: the page white, every day section printed open.
- The screenshots use Liberation faces (section 1); a hand look on a Mac is step 2's.
- Steven's EU design is not side by side here: it is private (ops company-oss u697). The outcomes target's first
  screen is (`png/outcomes-target-{393,1280}-first.png` beside `png/airline-month-mockup-{393,1280}-first.png`). The
  target is a hand-written sample page with other blocks and data, so there is no block-by-block table against it;
  the block-by-block record is against the baselines, which is what the brief asks for. What the first screens show
  for the blocks both have, as a picture comparison (the whole target page is for the hand look at acceptance):

  | Block | Target | Mockup (option A) |
  | --- | --- | --- |
  | Title | a full-width navy band (#232F42) with a 13 px uppercase label above a 34 px Georgia title in white, and the sample mark as a gold pill in the band | the same band, label ("Case-set report") and title; the mock-judge mark stays first in the core strip, at the top of the cream band below (section 2); the case-set notice card above the band (option A) or below the report (B-lite) |
  | Headline | a 26 px Georgia sentence on a cream (#F6F2EA) band, its numbers in green and violet, the most common miss highlighted gold | the runtime's headline sentence in 26 px Georgia on a full-width cream band, its numbers green, red and brown by what they count; no gold highlight (the runtime names no most common miss in that sentence) |
  | Count tiles | three white cards (radius 14 px, 1 px border, no shadow) on the cream band: a 30 px bold navy sans number with a 16 px "of N" beside it, a two-line label | white tiles (radius 10 px) on the cream band with a 3 px status-coloured top edge, a 30 px bold sans number in the status colour, the label and "of N" on one line below |
  | Section heads | a numbered 30 px navy disc beside a 26 px Georgia head and a 16 px slate lead | Georgia heads in a white card, no number (the sections are the runtime's and carry no number) |
  | Cards | white, 1 px warm border (#E3DED3), radius 14 px, no shadow, on a white page | the same |

  What still departs from the target: the sample mark sits under the band, not in it (section 7 asks to move it);
  no numbered discs; no gold highlight in the headline; count numbers in the status colour where the target's are navy.

