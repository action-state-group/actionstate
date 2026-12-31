<!-- SPDX-License-Identifier: Apache-2.0 -->

# Changelog

All notable changes to capsule-viewer's published packages, the npm package
`@action-state-group/capsule-viewer` (`ts/`) and the Go module
`github.com/action-state-group/capsule-viewer/go` (`go/`), are documented
here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); this project uses
[Semantic Versioning](https://semver.org/) once it reaches 1.0.

## Unreleased

### Fixed

- Receipt pages print commands that run as written: the deal commands name a profile, an ML-DSA receipt says which public key the check needs and that it is incomplete without it, and the check ladder and Countersigned row name the file the page saves. The verifier line says when the witness check was not run, and the ML-DSA note and dated approval lines keep their layout.
- The Evidence result's claims table no longer scrolls a wide screen sideways for an identifier no line can break (#3104).
- A deal copy signed with an ML-DSA key draws its receipt; it showed the status and record list only, with no receipt (#3306).
- On a phone, an opened conversation's rules stack instead of scrolling sideways, and the conversation counts stay inside the page.
- A report's section links are spaced apart, a Checkup's sections are no longer boxed against their own text, and a settlement report's notice sits in the report's column; the Evidence-status line's labels and a conversation's counts are spaced apart.
- A module stylesheet keyed to a state the core writes after the frame's last check (the counts' fill, the evidence-status line's fold, an opened record, a relabelled row) can no longer hide the verification bar, strip, counts or evidence-status line. After the last core write the page compares those parts with the module's own stylesheets (in the page, in `<head>` or adopted) on and off, and refuses the page as the frame check does: no module content, the verification checks below, a receipt that cannot be checked still reads incomplete (#2450).

- The line of an unsealed deal that should have been sealed reads "It was paid, on a version that should have sealed one." (evidencebook#2481)

### Changed: a deal the node sealed no deal for says so, with why where the records show it

- A claim of an unsealed deal says "No receipt: this node sealed no deal for this exchange." This replaces "No receipt: this deal was read from exchange records made before deals were sealed.", which was not true of those deals; it shipped in viewer npm 0.43.1 and in the page code of capsulectl v0.1.20 and v0.1.21, where no capsulectl report set the state.
- `receiptsUnsealed` (Go `OfflineOptions.ReceiptsUnsealed`) is now deal id to reason, not a list: `""`, `paid`, `missed`, `served`, `no_invoice` or `records_only`. `served`, `no_invoice`, `missed` and `records_only` add to or replace the sentence.
- The unsealed deals are listed apart in up to three counted groups: paid deals this version should have sealed (marked as a problem), paid deals, and the rest. A sealed deal with no entry still says "Receipt not carried with this page" (a build fault). The report builder sets the state in a later change (#2481).

### Changed
- The README names the Go module as `github.com/action-state-group/actionstate/report/viewer/go`, and RELEASING.md describes the viewer's release as part of the company release (`report/viewer/ts/v<V>` and `report/viewer/go/v<V>`), no longer the closed capsule-viewer workflows (#1628).

### Changed

- ts 0.43.1, the first npm release published from this repository (`publish-ts.yml`, trusted publisher `action-state-group/actionstate`, tag `report/viewer/ts/v0.43.1`; #1628). Its `viewerVersion` and the receipt goldens that embed it move from 0.43.0 to 0.43.1. It carries what merged to `report/viewer/ts` after 0.43.0: the deal terms pack line on the receipt (#1647), the Outcomes report opening on its outcome and its compact evidence-status line (#2423, #2446), the History card's file totals, tallies and status line (#2451, #2483), the unsealed receipt state (#2488), Status and Group controls inside Conversations (#2490), the case-set notice naming the rules no carried case shows (#2491), the deflate-packed embedded bundle for the Go page emitter (#2495), the sealed page opening on Summary (#2532), the closure-depth wording (#2504, #2546, #2579), the provisional ruling with its record digest and its finality (#2556, #2604), the receipt saying final only when the History card would (#2590), and the page-clock and viewer-CI test changes (#2500, #2514, #2620).

- The Outcomes and EU AI Act report pages say what their counts, labels and rules mean: each "Could not decide" count names its unit, each rule's label says whether a judge, a code check or a placeholder decided it, a test no session decided says why, and a mixed tier label and a "reported, not checked here" row say whose statement it is, the page defines requirement and rule, and it says who produced the report (#2995).

### Added

- The presentation PRD (`docs/PRD_PRESENTATION.md`) and the tests of the conversation exchange card, both by Steven Mih, ported from the archived capsule-viewer repository (#2412).

- Go emitter: `OfflineOptions.Demo` passes the publisher's sample-data mark to the page, so an Outcomes page can say "Data: Sample data (marked by the publisher)"; a fragment permalink refuses it (#2420).

### Changed

- A page whose holder withheld the conversation text now says so ("The holder withheld the conversation text …, so it is not in this copy."), so it reads differently from a case left out to keep the page small (#2535).

- History page: a host may pass, per own witness, the name the reader's directory gives it (`own_witness_name`) and its domain, so two of the directory's own witnesses are told apart: "a witness your directory lists as its own (“NAME”)". The node's name is never used, and with no name the line is unchanged. No host supplies names yet (#2555).

- The viewer's page screenshots are no longer committed: CI compares each pull request's drawing with its base's, and a changed page is declared in `ci/visual/changes/` (#3086).

- On a phone: a report's opened receipt no longer cuts off its composition tables or splits words in the assurance line (#2802); the deal receipt's three stamps keep their second lines level (#2909).

- Report page: a case judged twice shows the reason of the judgment its result rests on, not none (#3220).
- Report page: when a judge's reason is not shown it says why (withheld with the conversation, not in the report, or not tellable which), and a Jev summary is labelled "The judge's confidence" (#3220).

- The History page keeps the "sample · not counted" pill on one line at a phone's width (#3230).

### Fixed

- A case-set report page no longer draws the reason of a case's only disclosed report when that report says another verdict or was reached the other way (judged or recomputed) than the Result's claim; the page says why (actionstate#3264).

- A countersignature that is not independent is now said to be by a key that signs a record in the Bundle, or by one named as its producer's, everywhere the report and receipt pages say so, not as the producer's or this node's own (#1936).

- A report page reads the judge pin `judge/judge_bundle.py` writes, so a mock or stand-in judge's verdicts read as placeholders and a model is named, instead of "model not stated" (#3088).

- A conversation's rule rows on the Outcomes and EU AI Act report pages mark a claim the holder withheld, as its proof block already did (#1918).

- The viewer's Go module is on agent-action-capsule/go v0.37.0, which reads both log entry hashes (agent-action-capsule#1113).

- Report pages, from the UX run (#3441, #3442, #3443, #3444): the legend drops its
  note on toggle glyphs and names its sources in plain words; the evidence report
  counts its checks (passed, not shown, failed) above the rows and moves the root
  record, now in full, to "About this file"; and the EU report no longer says it
  does not state when a rule counts as met beside the sentence that states it.

- The deal page could show "Both sides signed" before the other side had signed. It now says when no signed agreement
  has arrived from the other side. Pages saved earlier keep the old line: make them again before you rely on them (#4394).

### Changed

- The History view design note names the demo's sellers by their coined names (Aldermoss Badge Works, Kestrelwick Badge Works).

### Fixed

- A page whose file carries only a record's content digests now says so beside the count of disclosed
  members, and a plain record's page names the `capsulectl disclose` command that writes a page
  showing the content (actionstate#4105).

- On a phone, the line under a conversation in the Outcomes report, which says which rules were not met, is shown whole.

## ts 0.43.1 (2026-12-22)

The first npm release from `action-state-group/actionstate`, tagged `report/viewer/ts/v0.43.1`. Changes to the viewer since 0.43.0:

- A History file's delivery lines hold whether the holder was the buyer or the seller: "Deliveries with no buyer's confirmation" (#2715).
- The deal receipt takes `approvalNotes`, whole sentences from the producer, drawn as text under its heading (#2711).
- "You said no" on a declined deal, the holder's own witness by name, words for a failed payment, and "none final yet" where no deal is final (#2695).
- A receipt whose shop signed nothing reads "Signed by your agent only", waits for no answer from it and names no dispute window (#2666, #2678).
- The words command says compared amounts in one unit (#2709).
- A receipt says a ruling is final only when the History card would (#2590), shows a provisional ruling with its record digest (#2556) and names a second agreement of the other side (#2243).
- A receipt has an unsealed state for deals read before deals were sealed (#2488) and one line for the deal terms pack (action-state-group/capsule-viewer#1647).
- At `closure_depth` 0 the page says linked records were not followed, and unchecked rungs say what was not checked (#2504, #2546, #2579).
- History pages: totals, file tallies and status line on the card (#2451, #2483), section numbering and own-witness wording (#2508), x-deal-v1 deals and paid deals on request (#2571, #2577).
- The Outcomes report opens on its outcome with one evidence-status line (#2423, #2446); Status and Group controls inside Conversations (#2490).
- The sealed page opens on Summary and a not-carried case says so (#2532); the case-set notice lists the rules no carried case shows failed, and those none shows met (#2491).
- The Go page emitter embeds a deflate-packed bundle (#2495); a late stylesheet cannot hide the frame (#2476).

## ts 0.43.0 and go 0.43.0 (2026-12-20)

Both state viewer 0.43.0: `ts/v0.43.0`, then `go/v0.43.0` on the commit that ships its page runtime. Everything merged to main after ts 0.42.0. A shared copy of a report page says its times in named UTC again, as 0.41.0 did, and its "The checks ran on" line is named UTC too (#1630, #1640); a History deal row's host-formatted money string is refused by name (#1618, breaking, hence the minor version). The pull requests in this release:

- #1616 build(pageruntime): ship the page runtime built at ts/v0.42.0
- #1618 feat(history-view)!: refuse a deal row's host-formatted money string by name (#925)
- #1619 build(pageruntime): refresh the shipped runtime at 495de886
- #1624 fix(receipt): a ✓ says who ran the check, not a bare passed (#1623)
- #1626 build(pageruntime): refresh the shipped runtime at 8fe7986f
- #1628 feat(notices): state case-set cases whose book is not carried in the copy
- #1629 build(pageruntime): refresh the shipped runtime at cabc32a2
- #1631 fix(report): a shared report says its times in named UTC again (#1630)
- #1638 build(pageruntime): refresh the shipped runtime at fa1ba448
- #1641 fix(report): a shared copy says the time of its checks in named UTC (#1640)
- #1633 feat(receipt): a ruling's one line: forum, record digest and recourse agreed (#1632)

## ts 0.42.0 and go 0.42.0 (2026-12-18)

Both state viewer 0.42.0: `ts/v0.42.0`, then `go/v0.42.0` on the commit that ships its page runtime. Everything merged to main after ts 0.41.0. The pull requests in this release:

- #1554 build(pageruntime): ship the page runtime built at ts/v0.41.0
- #1553 build(pageruntime): refresh the shipped runtime at 89eb92cc
- #1538 fix(pages): #1428 receipt unchecked sentence, #1488/#1420 owner Checks card (draft, batch)
- #1556 build(pageruntime): refresh the shipped runtime at 92f91273
- #1555 fix(pages): report trust chips name their unit; receipt step chevrons line up (#1420, #1488 V5)
- #1557 fix(receipt): the "Problems spotted" row says none reported, a count, or not shown (#1488)
- #1558 build(pageruntime): refresh the shipped runtime at 4904d06e
- #1559 fix(pages): one name per state, true trust statements, carried copies read Incomplete (#1543 #1545 #1551 #1552)
- #1563 build(pageruntime): refresh the shipped runtime at 24b09b20
- #1562 build(deps): agent-action-capsule 0.21.0, cll 0.9.0; a claims-order refusal is named on the receipt (#1534)
- #1564 build(pageruntime): refresh the shipped runtime at 0331b20d
- #1565 fix(pages): drop the grey square from report pages (#1420)
- #1566 build(pageruntime): refresh the shipped runtime at 322a709c
- #1567 feat(report): contract-report layouts phase 1, the layout mechanism (#1231)
- #1571 build(pageruntime): refresh the shipped runtime at d989d3c9
- #1570 feat(history): the History view reads a standard_history/6 card
- #1573 build(pageruntime): refresh the shipped runtime at 598465b9
- #1576 build: move the evidence extra and the receipt fixture script to capsule-evidence
- #1577 fix(pages): name the capsule-evidence commands on the evidence report and ledger pages
- #1578 test(standard-history): cut a real sealed standard_history/6 fixture for the History tests
- #1579 build(pageruntime): refresh the shipped runtime at d587dbad
- #1572 fix(report): one name per state, local times, one word for met, phone and tile layout (#1568)
- #1580 test(fixtures): take the engine's regenerated UNKNOWN example fixtures (#1560)
- #1582 build(pageruntime): refresh the shipped runtime at 592b9bb5
- #1583 fix(receipt): ARD receipt P3 wording and layout (#367, #443, #780, #829, #869, #877, #989)
- #1584 build(pageruntime): refresh the shipped runtime at 8aa58334
- #1587 fix(receipt): the ruling tint sits evenly in its card; a golden for the going page (#829, #989)
- #1589 build(pageruntime): refresh the shipped runtime at 7ce9929f
- #1590 fix(report): the phone header and view buttons read right in dark mode
- #1593 build(pageruntime): refresh the shipped runtime at ccb7780a
- #1591 feat(receipt): challenge deadline, seller money statement and two small receipt fixes
- #1594 build(pageruntime): refresh the shipped runtime at b29799d0
- #1592 feat(receipt): a Mesh payer's receipt shows the provider's billed token count (#1475)
- #1595 build(pageruntime): refresh the shipped runtime at 30ba7ddb
- #1596 fix(report): ruled wording, trust-row counts, blind-check table and phone layout (#1457, #1454, #1472, #1471)
- #1598 build(pageruntime): refresh the shipped runtime at 80ae3826
- #1599 refactor(report): the generic body is cut into catalog blocks, golden-identical (#1232)
- #1600 build(pageruntime): refresh the shipped runtime at 4ef9a3f3
- #1601 refactor(report): the Outcomes body is cut into catalog blocks, golden-identical (#1232)
- #1603 build(pageruntime): refresh the shipped runtime at 44db8665
- #1604 refactor(report): the EU AI Act body is cut into catalog blocks, golden-identical (#1232)
- #1606 build(pageruntime): refresh the shipped runtime at f9a9b4b5
- #1607 fix(report): Outcomes judge line counts later claims; EU readiness says a later calibration claim (#1602 #1605)
- #1608 fix(report): the evidence list's uncited count carries a source mark (#1597)
- #1611 fix(report): the not-yet-in-force list's conversation id carries a source mark (#1610)
- #1612 build(pageruntime): refresh the shipped runtime at 44077126
- #1614 build(pageruntime): refresh the shipped runtime at e734680d

## ts 0.41.0 and go 0.41.0 (2026-12-15)

Both state viewer 0.41.0: `ts/v0.41.0`, then `go/v0.41.0` on the commit that ships its page runtime. Everything merged to main after ts 0.40.0. The pull requests in this release:

- #1532 build(pageruntime): ship the page runtime built at ts/v0.40.0
- #1535 refactor(receipt): one source-mark scheme, the History nonce (#853)
- #1537 build(pageruntime): refresh the shipped runtime at 856cd148
- #1542 feat(words): print the independence sentence and amounts
- #1544 build(pageruntime): refresh the shipped runtime at 15cd5261
- #1547 test(deal-v0-report): countersign fixtures from capsulectl v0.1.15
- #1548 build(pageruntime): refresh the shipped runtime at 24e3088e

## ts 0.40.0 and go 0.40.0 (2026-12-14)

Both state viewer 0.40.0: `ts/v0.40.0`, then `go/v0.40.0` on the commit that ships its page runtime. Everything merged to main after ts 0.39.0. The pull requests in this release:

- #1516 build(pageruntime): refresh the shipped runtime at 1257156e
- #1515 feat(history-view): the owner's deals page drawn from the signed card (#843)
- #1518 fix(history-view): a row's line gives the reason for the result above it (#843)
- #1519 build(pageruntime): refresh the shipped runtime at 0d7b15e6
- #1520 refactor(ts): one amount formatter and one value-band formatter on the TypeScript side (#844)
- #1522 build(pageruntime): refresh the shipped runtime at 531c14e8
- #1521 refactor(receipt): the receipt says amounts and value bands with the one formatter, generated from amount-format.js (#844)
- #1523 feat(ts): words a host can print: capsule-viewer-words, the counts line by reader, a fixed time with its zone, and the settled-payment status rule (#845)
- #1528 build(pageruntime): refresh the shipped runtime at 6aa4abff
- #1529 fix: pages batch 1215 (#1524 #1525 #1526 #1527, #1424, #1428 item 1)
- #1531 build(pageruntime): refresh the shipped runtime at 746eb0ef

## ts 0.39.0 and go 0.39.0 (2026-12-14)

Both state viewer 0.39.0: `ts/v0.39.0`, then `go/v0.39.0` on the commit that ships its page runtime. Everything merged to main after ts 0.38.0. The pull requests in this release:

- #1487 build(pageruntime): ship the page runtime built at ts/v0.38.0
- #1489 test(studio-view): refuse an unknown member inside a packs[] entry
- #1490 fix(pages): an unmatched countersigner never reads as another party
- #1491 build(pageruntime): refresh the shipped runtime
- #1493 fix(notices): write page-notice counts with thousands separators (#1492)
- #1496 fix(report): name the summary line's not-applicable count in its own words (#1494)
- #1498 fix(receipt): label a time that was asked for, readable technical-details headings, no doubled or empty lines (#1495)
- #1501 fix(report): word the not-applicable status as "not applicable" (#1497)
- #1503 feat(emitter): name wording-pack calendar and lane keys the report views do not read (#1499)
- #1506 fix(card): accept a Result v0 out_of_scope claim, worded "out of scope" (#1502) (#1500)
- #1509 build(pageruntime): refresh the shipped runtime at ea295428
- #1508 fix(card): refuse a Result v0 claim whose reason breaks spec 4.4 (#1505)
- #1511 fix(report): one meaning for "not applicable", "both conversations", countersign stamp wording, chip and tile layout (#1468)
- #1512 fix(leak-lint): report a malformed registry URL as a text-free finding
- #1514 build(pageruntime): refresh the shipped runtime at 5132d62a

## ts 0.38.0 and go 0.38.0 (2026-12-14)

Both state viewer 0.38.0: `ts/v0.38.0`, then `go/v0.38.0` on the commit that ships its page runtime. Everything merged to main after ts 0.37.0. The pull requests in this release:

- #1480 build(pageruntime): refresh the shipped runtime at aecb1247
- #1479 feat: OfflineOptions notices, verify command and report, and the TS builder's host options (#846)
- #1483 feat(ts): the Studio switch names an unsealed rehearsal's hash as the result's SHA-256 (#852)
- #1481 build(pageruntime): ship the page runtime built at ts/v0.37.0

## ts 0.37.0 and go 0.37.0 (2026-12-13)

Both state viewer 0.37.0: `ts/v0.37.0`, then `go/v0.37.0` on the commit that ships its page runtime. Everything merged to main after ts 0.36.0. The pull requests in this release:

- #1448 build(pageruntime): ship the page runtime built at ts/v0.36.0
- #1451 fix(pageruntime-refresh): stop when the pull request is no longer open
- #1453 feat: the viewer reads one report format: EU alias removed; decision lines on the record page (#1322, #1449, #97, #55)
- #1458 refactor: the viewer reads one report format: outcome-report/v1 alias removed (#97, #55)
- #1461 build(pageruntime): refresh the shipped runtime at 666223b2
- #1465 fix: receipt and report page fixes from the 2026-12-12/13 hand runs (#1442, #1445, #1454, #1459, #1460, #1462, #1463, #1464)
- #1467 build(pageruntime): refresh the shipped runtime at a93f61b7
- #1470 fix: batch after the PR 1465 runtime refresh (x-deployment, payer receipt wording, EU and Outcomes findings, browser-test stalls)

## ts 0.36.0 and go 0.36.0 (2026-12-12)

Both state viewer 0.36.0: `ts/v0.36.0`, then `go/v0.36.0` on the commit that ships its page runtime. Everything merged to main after ts 0.35.0. The pull requests in this release:

- #1366 build(pageruntime): refresh the shipped runtime
- #1367 fix: page truth, wording, layout and trust-statement defects across the report, receipt and History pages
- #1376 fix: one word per thing, payment wording, witness scope and large-font History pages
- #1377 ci(deps): no cooldown for the ASG libraries
- #1385 build(pageruntime): refresh the shipped runtime
- #1388 fix: History view and History card wording and layout (#1381, #1382, #1380, #693)
- #1389 ci: cut the light local check's time (#1368)
- #1394 fix: one wording pass on reports and receipts, mesh payment receipt, ML-DSA not-checked state and wording-pack checks
- #1401 ci: keep the light check under 10 minutes when a change reaches most ts/ tests
- #1404 fix(pageruntime): the refresh waits for every required check and no longer rebuilds on a refused merge
- #1405 fix(history): true sharing lines, the reader's own checks, rows that open, plain About this file (#1391, #685, #872, #1393, #1352)
- #1408 fix: never read an unchecked checkpoint or signature as verified (#1398, #1390)
- #1409 build(pageruntime): refresh the shipped runtime
- #1412 fix(history): same not-counted reasons on both pages, time-stamp spelling, missing countersignature words (#1378, #1403)
- #1413 fix(ci-local): select tests by what changed since the last pass
- #1414 build(pageruntime): refresh the shipped runtime
- #1419 fix: pages say what was and was not checked, once, in plain words (receipt, report, History batch)
- #1423 build(pageruntime): refresh the shipped runtime
- #1427 fix: the last batch before the release: raise to agent-action-capsule 0.19.0 and take what it brings (#1417, #1399, #1406, #1418, #1066, #1396, #1420, #1421, #1422)
- #1429 build(pageruntime): refresh the shipped runtime
- #1437 fix: the pages state each trust fact and count once (0.36.0 hand run, #1434)
- #1444 fix: report page counts and the witness line say only what the page checked (0.36.0 hand run, #1443)

- The dealing pack has neutral entries for the Mesh row's model check, true of a paid and a free request (#1419, #1411).
- Reports and receipts get one wording pass, including the mesh payment receipt's `noun.payment` keys, the ML-DSA not-checked state and wording-pack checks (#1394).
- A checkpoint or signature that was not checked is never read as verified (#1408, #1398, #1390).
- History pages say the same not-counted reasons on both sides and give true sharing lines (#1412, #1405).
- The viewer raises to agent-action-capsule 0.19.0 and takes what it brings (#1427).
- The 0.36.0 hand-run page defects are fixed: the deal receipt's Checks no longer repeat what the trust strip says, the History card draws no as-offered warning under a headline that already counts the deals that did not go as agreed, and the receipt's closing line follows its rows instead of saying the verifier checked records the rows call not checked here (#1437, #1434, #1439).
- A report's first-screen counts line also counts the trust rows that are not checked here, so the page states one count; a holder's receipt whose verifier report gives no answer for the witness check says the page did not check whether a witness vouched, instead of saying only its producer vouches (#1444, #1443).

## ts 0.35.0 and go 0.35.0 (2026-12-10)

Both state viewer 0.35.0: `ts/v0.35.0`, then `go/v0.35.0` on the commit that ships its page runtime. Everything merged to main after ts 0.34.0. The pull requests in this release:

- #1351 fix(viewer): the ux-eyes batch: wording, 393 px layout, mock-judge mark, History About
- #1354 build(pageruntime): refresh the shipped runtime

- Each Not met link that counts a mock or stand-in judge's verdicts says so, and a summary tile names the judge where every judged verdict is a mock or stand-in judge's; with a model's verdicts mixed in, the front notice says some are placeholders (#1346, evidencebook-skills#965).
- A count line with a failed or unchecked check carries no pass mark.
- The deal receipt's circles keep their captions whole at large root fonts and at 320 px (#1314).
- History "About this file" carries v15's seven labels, each filled in or saying it is not stated or does not apply (#1347).

## ts 0.34.0 and go 0.34.0 (2026-12-09)

Both state viewer 0.34.0: `ts/v0.34.0`, then `go/v0.34.0` on the commit that ships its page runtime. Everything merged to main after ts 0.33.1. The pull requests in this release:

- #1194 feat(report): draw a contract report's obligation texts from the host's pack
- #1206 fix(report): say the Proofs block's repeated lines once (#1092)
- #1208 build(pageruntime): refresh the shipped runtime
- #1209 feat(history): shaped-input History ends on Technical details (#693)
- #1212 fix(report): separate the banner's texts and give the totals line a singular (#1201)
- #1240 fix(report): name no host command on the core's rung rows (#1218)
- #1242 fix(history): name who reported a sent card's witness check
- #1244 fix(receipt): a page that can't check its file reads incomplete, not unable (#1214)
- #1258 fix(receipt): break a record name only before its short id at 393 px (#1229)
- #1273 build(pageruntime): ship the runtime built at ts/v0.33.1
- #1274 test(receipt): a settled carried record that has a role keeps its name on a bilateral receipt (#1252)
- #1277 fix(report): name what P is in the Proofs table head
- #1279 fix(report): say what the Proofs block's assurance line labels (#1262)
- #1280 fix(report): say "not stated" under a record's seal time
- #1291 docs(readme): state what the Quickstart page shows
- #1307 perf(pageruntime): minify the page runtime, 2.6 MB to 1.6 MB (#1284)
- #1310 feat(report): Result and receipt pages share one skeleton, answer first (Fixes #1282)
- #1311 fix(receipt): About this file draws v15's Your book and Words as rows
- #1312 fix(emitter): the runtime build writes the CSP style hash list, so main's Go CSP matches the committed runtime (#946)
- #1317 build: one command clears a rebase conflict in the receipt's generated files (#1308)
- #1318 feat(report): the Action State ball as the trust glyph (sealed, incomplete, conflicting)
- #1319 fix(report): pages say each thing once (#1281)
- #1324 fix: one combined batch of the open single-fix viewer pull requests (20 PRs, #1316, #1237)
- #1325 build(pageruntime): refresh the shipped runtime
- #1327 build(ts): pin AAC 0.18.0 so the reader accepts human-rating rater and the witness is stated once (#1320)
- #1328 feat(report): a Summary / Review / Audit depth control and toggles that name what they open (#1283)
- #1329 fix(receipt): a step whose sealed line is only a kind name is said in words
- #1335 build(pageruntime): refresh the shipped runtime
- #1337 build(pageruntime): refresh the shipped runtime
- #1340 build(pageruntime): refresh the shipped runtime
- #1344 build(pageruntime): refresh the shipped runtime
- #1348 build(pageruntime): refresh the shipped runtime

#1324 is one combined pull request; it carries:

- #1199 fix(report): an EU card requirement row takes a tier only when all its claims agree
- #1207 fix(receipt): name USDC on Base in the settlement size band (#1198)
- #1213 fix(receipt): even space and alignment around dividers, rows and buttons (#1196)
- #1217 fix(receipt): end Technical details as v15 does and level an About value with its label (#1210)
- #1236 fix(report): print the EU Result capsule id once, under What ran (#1219)
- #1239 fix(report): EU Proofs rows break between words, not inside them (#1221)
- #1243 fix(report): stack the airline Proofs per-case table on a phone (#1222)
- #1245 fix(report): show the opened record's scroll shade at every width
- #1246 fix(report): list the Proofs block's cases by case number (#1223)
- #1253 fix(report): state the judged claims' pin and say the withheld wording once (#1220)
- #1257 fix(receipt): keep the plugin name unbroken in the can't-check notice
- #1278 fix(history): drop the second colon in the signed row's mixed-copy reason
- #1286 fix(report): show the seal status under a record's title at phone width (part of #1259)
- #1287 fix(report): break a Week cell rater name only after hyphens
- #1288 fix(receipt): name the offer's pack digest as the pack the offer cites
- #1295 test(ts): fail a case that runs no assertion and fix the 52 that did
- #1304 fix(report): report pages follow the reader's dark colour scheme (#1275)
- #1306 fix(report): move the EU agreement tile's producer attribution to its label (#1267)
- #1309 fix: three page-text and layout findings from the 0.33.1 hand run (#1269)
- #1313 fix(receipt): keep 'countersignature' whole in the Countersigned fact line (#1292)

- A Result page opens with its answer, and the deal receipt and History draw one page skeleton (#1282).
- Verified report and deal receipt pages have a Summary / Review / Audit depth control, kept in the URL (#1283).
- A receipt page that can't check its file reads incomplete (#1214).
- Report pages follow the reader's dark colour scheme (#1275).
- The page runtime is minified, 2.6 MB to 1.6 MB (#1284).
- ts: pins agent-action-capsule 0.18.0 (#1320).
- go: `deal.pack_digest` reads "The pack the offer cites, by digest:" (#1288).
- go: the Go emitter's CSP no longer refuses the committed runtime's stylesheets between a style change and the runtime refresh. The runtime build writes `go/emitter/runtime-style-hashes.txt` with the runtime (`ts/src/core-runtime-styles.ts` holds the stylesheet list), `scripts/pageruntime.sh` stages, resets and checks it with the runtime, and only a refresh commits it, so the committed list always belongs to the committed runtime (#946).
- ts: pins `@action-state-group/agent-action-capsule` 0.18.0 (with `@action-state-group/cll` 0.4.0 beside it) and `go.mod` `agent-action-capsule/go` v0.27.0, so the page reads a `human-rating/v1` rating with or without `rater` (a report holding both recounts both), and states the witness once. Visible change, from the AAC spec rule (verification-display-v0.md 6.2) and not a regression: a log whose checks all pass but that no witness receipt covers now reads `incomplete` with "No outside witness has vouched for this log", never `verified`. This includes every deal and provider receipt page and History card that no witness covers, where capsulectl's report still turns the file and deal rows green but cannot make the banner verified; the "None of the bundle's checks failed, but some were not run" line no longer sits beside "10 of 10 checks passed" on those pages. An x-deal-v1 page therefore draws the log line, which replaces the earlier rule that it never does (Sherlock2, #1320).
- ts: the page runtime (`dist/evidence-graph.iife.js`, which `go/pageruntime` ships and every report page embeds) is minified: 2,645,776 to 1,633,030 bytes on this tree. Swapping each into the saved 4 Dec airline-week and EU month pages left the same element counts, closed and with every top-level section opened, and no console errors. A trailing `/* bundled-packages: ... */` comment names the bundled npm packages, which `go/pageruntime`'s notices test reads once minifying drops the per-module markers, and `scripts/go-release-check.sh` matches `viewerVersion` in the minified form (#1284).
- ts: a contract report draws the obligation texts from the host's wording pack (new module section 3 keys), with applicability read from the sealed claims and no earlier block read, when the pack names its contract (`report.contract_ref`) or the bundle has no earlier block (#97). A pack for another contract is not drawn as this one's, and the page says so. Pages with no pack, or with a pack of page words only, are drawn as before.

## ts 0.33.1 and go 0.33.1 (2026-12-08)

Both state viewer 0.33.1: `ts/v0.33.1`, then `go/v0.33.1` on the commit that ships its page runtime. Everything merged to main after ts 0.33.0. The pull requests in this release:

- #1162 fix(report): "Disclosed body", one form of header rows and a scroll cue in an opened record
- #1185 fix(receipt): a bilateral receipt reads a carried seller copy's settled leg
- #1195 fix(receipt): name a carried seller copy's records by role
- #1203 fix(receipt): a deal receipt with no verifier report ends on Technical details
- #1204 docs(design): contract-report layouts, one mechanism for the built-ins and a user's own
- #1205 fix(report): name the four x- members a contract-report page reads, each display-only
- #1224 fix(report): keep sealed blind checks in the calendar while re-grades await a summary
- #1226 fix(receipt): scope the deal can't-check notice to the deal
- #1230 docs(changelog): list #1189 and #1202 in ts 0.33.0
- #1241 build(pageruntime): ship the runtime built at ts/v0.33.0
- #1254 fix(report): 'not stated' action time and one seal status colour
- #1256 fix(report): say why a Week cell is blank while re-grades await a summary
- #1264 ci: balance vitest shards by time, run go tests once, cancel superseded leak-lint runs
- #1265 ci(publish-ts): stage the page runtime before npm run check

## ts 0.33.0 and go 0.33.0 (2026-12-08)

Both state viewer 0.33.0: `ts/v0.33.0`, then `go/v0.33.0` on the commit that ships its page runtime. Everything merged to main after ts 0.32.0. The pull requests in this release:

- #1121 fix(receipt): give the delivery count on a guest run's not-met line
- #1124 build(pageruntime): ship the runtime built at ts/v0.32.0
- #1125 fix(receipt): say "1 record" for a log holding one record
- #1126 test(visual): bound each case and name the step that stalled
- #1127 fix(history-card): say what each card a user sends carries
- #1129 ci(ts-full): stage the page runtime before the nightly ts check
- #1132 test(ts): move the golden update guard out of the test cases (#1131)
- #1136 ci: run only the tests the change touches before a push
- #1140 fix(report): one-column record fields on a phone; sans record headings
- #1142 fix(receipt): no passing claim on a receipt the page refuses (#1135)
- #1144 ci: run the ts tests in five shards per Node version
- #1145 fix(report): no did-not-apply note at zero; singular reads "counts"
- #1148 fix(report): v15 headings and Provenance list in an opened record in Technical details
- #1151 feat(page): core, History selection and History card pages end on Technical details (#693)
- #1153 fix(report): a mock judge's evaluations are not "judged by a model"
- #1154 test(js): check for a Chromium before a golden redraw outside the cases
- #1158 fix(report): a window height change no longer refuses the case-set report
- #1159 fix(report): a stand-in judge's verdicts are not "judged by a model"
- #1160 feat(receipt): the v0 receipts end on the shared Technical details section (#693)
- #1164 fix(outcomes): say on the first screen which Not met rules are informational (#1044)
- #1169 fix(receipt): two receipts in one document keep their own record anchors
- #1174 fix(receipt): two receipts in one document keep their own check-section and rung ids
- #1181 fix(report): a case-set page takes its title from the presentation header
- #1182 fix(report): say on the EU and generic first screens which Not met rules are informational (#1163)
- #1184 fix(receipt): two embedded receipts keep their own record fold groups
- #1189 fix(report): an Outcomes rule takes a tier only when all its claims read it
- #1186 fix(page): wording and format nits in the shared Technical details section (#1171)
- #1190 fix(page): two embedded core pages keep their own record fold groups
- #1178 fix(receipt): v0 Technical details: record roles, expected fingerprint and layout nits
- #1192 fix(report): restore the build after #1181 on top of #1182 (#868)
- #1202 fix(receipt): two receipts in one document keep their own tip and half-page ids

- ts: on a narrow screen an opened record's capsule field list is one column,
  and its headings no longer take a report's serif font (#1106).
- A receipt page that refuses a receipt makes no passing claim (#1135): no "Unchanged since it was sealed" chip and no count of passed checks. A carried check report that names a different file refuses the copy and says so.
- The unilateral, seller, bilateral and provider v0 receipts end on the same Technical details section as the deal receipt (#693).
- A bilateral receipt names a carried seller copy's records by role, as the seller receipt does; "Payment" is not among them yet (#1177, #1180).

## ts 0.32.0 and go 0.32.0 (2026-12-07)

Both state viewer 0.32.0: `ts/v0.32.0`, then `go/v0.32.0` on the commit that ships its page runtime. Everything merged to main after ts 0.31.0. The pull requests in this release:

- #1041 fix(receipt): the Countersigned circle states an absent countersignature as a fact (#1034)
- #1051 feat(receipt): the deal receipt is one narrow centred card; step drawers hold at 393 px (#814, #826)
- #1050 feat(history-view): Backed-by tiles and Checks rows open in place; msat-first amounts; no stray stamp ring
- #1049 feat(report): one view switcher, All obligations, By day / week, By contact, By obligation (#801)
- #1058 feat(report): informational-only conversations read Informational only; single-tier pages draw no tier (#1044)
- #1065 feat(standard-history): draw and check a standard_history/5 card
- #1062 fix(report): an informational-only EU session card reads "only informational requirements applied", as the headline does (#1059)
- #1071 feat(history-view): read a standard_history/5 card and show its shop_preauth figure (#1063)
- #1072 feat(report): Outcomes and EU pages end with the v15 Technical details section
- #1082 fix(spacing): no stacked blocks touch on any page, and a visual-harness guard keeps it so
- #1089 fix(history-view): show "What this does not show" above the card's not-shown paragraph
- #1081 fix(report): draw each case card's conversation once on case-set pages
- #1096 ci(ts): time out stalled ts jobs and log each test file's progress
- #1095 feat(receipt): the deal receipt's Technical details is the shared v15 section
- #1108 fix(report): keep the report's styles out of Technical details; drop the record banner
- #1112 feat(history-view): a received card's key line can say it is the key the listing named
- #1115 feat(receipt): a guestRun option for a run that takes no dispute

Notes:

- fix(report): a case card on a case-set Outcomes or EU AI Act page shows its conversation (or the notice that its text is withheld) once, in the spot check, instead of again under "The conversation" (#1079)
- feat(receipt): a deal receipt's Technical details is the shared section the report pages draw: how it was checked, every sealed record in one table with its checkpoint coverage and one record opened at a time, the terms, with each term's backing records and payment record behind its row, and about this file. Each check row on the page links to its rung. The second set of check lists, "Where it stands", the payment-records note and the "For checkers" heading are gone. Both the full page and `renderReceipt()` draw it (#693)
- fix(spacing): stacked blocks on the viewer's pages no longer touch. The case-set report look stacks its blocks 24 px apart (`--rpt-gap`, was 16 px) and the lines of one group 12 px apart (`--rpt-gap-sm`, new): the notice, the summary card and the check counts, the seal bar and its notes, the CORE and Result lines, the legend. A phone's summary tile keeps its number off its caption, and the contract note sits under the whole tile row (in the older report look too). The case-set notice under the report sits one block step (24 px, was 87 px) below its last line and keeps page-end space under it. The case list no longer touches the trust card (in the older report look too), and its cards are 12 px apart. The bilateral receipt's two halves sit 12 px apart, and so do the History page's seller line and its outcome card, and its deal rows and sample fold-out. A browser check in the visual harness lists the adjacent blocks of each of its fifteen page kinds (the receipts, the History page and card, the standalone History card, the report pages) and fails when two are closer than the page's scale allows, or a listed gap is oversized (#1078)

## ts 0.31.0 and go 0.31.0 (2026-12-05)

Both state viewer 0.31.0: `ts/v0.31.0`, then `go/v0.31.0` on the commit that ships its page runtime. Everything merged to main after ts 0.30.1 that changes either package. No `go/v0.30.1` was tagged, so the Go module also carries the changes in [ts 0.30.1](#ts-0301-2026-12-03) (#859, #867, #875, #876; #860 only reverted #856, which `go/v0.30.0` never had), which are new to Go users of `go/v0.30.0`. #1013 and #1014 change only the Go module. The pull requests in this release:

- #886 test(core-counts): a row link whose claims span several case cards shows every claim (#880)
- #914 fix(shell): reduced motion starts no transition, so the frame check reads the settled look (#894)
- #921 feat(case-set): conversation tiles, legend last, out-of-scope fold and one word for Not met (#887, #888, #891, #892)
- #920 feat(history-view): a sent card says what it states about received disputes (#900, #910, #911, #912)
- #908 test(visual): pixel goldens of the nine page kinds in one pinned image, and geometry rules (#879)
- #926 feat(history): a deal row's raw amount is drawn with amountText; a money-only row still draws its string (#841)
- #932 feat(history-view): head a received card with its listing's name; sample tile without counts above (#923, #901)
- #934 fix(receipt): one edge, one background, no sideways scroll and readable dark text on the receipt pages (#895, #896, #897, #898, #899)
- #938 feat(history-view): a card someone was sent says its counts in Steven's words (#937)
- #931 fix(case-set): none-page case record and sealed day, No cases and day-only rows, record count (#889, #905, #906, #909)
- #947 fix(report): one column, one calendar and tiles sized to their counts on the report pages (#942)
- #953 feat(compliance): the EU AI Act page's six blocks (#943)
- #958 fix(wording): plain words for a received card's trust row and signature row (#913)
- #961 fix(wording): no emoji in the receipt and History words; the trust line counts (#959)
- #964 fix(receipt): refuse a duplicate key in the generator's JSON inputs; drop the second deal.sep.comma (#944)
- #965 fix(case-set): one withheld reason on --payloads none pages (#940)
- #967 fix(wording): the chat.absent note says the report ties no conversation (#962)
- #970 fix(test): build every case body before counting spot checks (#968)
- #976 feat(report): the case-set report's look and a fold per case (#963)
- #988 fix(receipt): inset an opened deal step's boxes and keep its record line on one line (#986)
- #992 fix(report): say the blind check once and "could not decide" on the case-set pages (#987)
- #1006 fix(report): tables and case cards fit a 393 px phone; EU case-set pixel goldens (#994, #956, #977)
- #1010 fix(report): blind-check words, kept-apart re-grade counts and dated seals on the EU week page
- #1013 feat(chartspec): Fill completes a chart's statement from the dataset (#850)
- #1014 feat(receipt): export the report line's receipt module set (#848)
- #1024 fix(report): a rated week's unpaired rows say no paired re-grade, not none in the window (#1011)
- #1029 fix(report): an empty calendar day says "No cases" on a phone (#969)
- #1031 test(case-set-browser): wait on the page's state, not fixed sleeps (#972)
- #1025 feat(receipt): a trust section on the provider receipt (#832)
- #1021 test(ts): empty the jsdom body after every test (#971, #973)
- #1033 fix(report): the EU intro names every result a requirement opens to; the calibration line states its three counts apart (#990, #1020)
- #1035 fix(receipt): one count of checks on the provider and deal receipts; no countersignature as a fact line (#1027)

## ts 0.30.1 (2026-12-03)

Everything merged to main after ts 0.30.0 that changes the package. The pull requests in this release:

- #856 feat(history)!: a deal row takes the raw amount, drawn with amountText; the host money string is refused (#841), reverted by #860 in this release
- #859 feat(views): a page over a case set draws each case's day, its period and its mock judge
- #860 revert: a deal row takes the raw amount (#856); it re-lands later with evidencebook-skills#772 (#841), so this release keeps the host money string
- #867 feat(views): a page over a case set reads each cited case's nested bundle; the page follows the site sample's order, with Day by day after the result and its notes (#862)
- #875 feat(history-view): the owner page says its sample deals under the headline and totals only the real ones (#871)
- #876 fix(receipt): the header block sits on the page's own background, inset like the card (#873)

## ts 0.30.0 (2026-12-02)

Everything merged to main after ts 0.29.0. The pull requests in this release; the seven commits with no pull request number are listed by commit:

- #674 feat(report): a contract report's first screen holds the result before the checks (#605)
- #697 feat(history-view): the owner's History page draws the rest of the v5 mock (#692)
- #699 feat(receipt): the deal receipt follows the v14 and v11 mocks in content; circle labels never break mid-word (#689, #691)
- #703 feat(receipt): Both sides signed is drawn checked where the page checked the other side's agreement (#701)
- #709 feat(seal): every receipt and owner History page draws the mood its own facts support (#690, #705)
- #711 feat(history-view): the owner page has one list and one count, sample rows marked and uncounted (#706)
- #712 feat(receipt): the other side's half opens as a page of its own from the receipt (#708)
- #715 feat(history-view): a received History card opens as a page headed 'History card' with its signing key, made for the reader (#707)
- #717 feat(history-view): the input path draws a received card with no holder name under 'History card' with its signing key (#707)
- #718 feat(restyle): v3 tokens and CSS, step 1 of 8 (#713)
- #720 feat(restyle): one opens-here signal, step 2 of 8 (#713)
- #721 feat(restyle): stamps on a line, step 3 of 8 (#713)
- #723 feat(restyle): a timeline rail through the who-marks, step 4 of 8 (#713)
- #724 feat(restyle): the checks fold, step 5 of 8 (#713)
- #728 feat(restyle): Next, grey lines in their rows, the half page in the receipt's frame, step 6 of 8 (#713)
- #729 feat(restyle): the reported checks fold, the disclaimer once, n steps for the lede, the payment sentence in the closing, step 6b of #713
- #731 feat(restyle): the seal re-inked to the library's slate and amber, no emoji in the step marks or the private tag, step 7 of #713
- #734 feat(restyle): History's header on one line, the outcome as a centred card with a 96 px seal, stamps as circles, a card per deal with a 44 px seal, the samples as one chevron card, no lock, step 8a of #713
- #735 fix(receipt): the fingerprint claim, the countersigner wording, the other side's half stays its own row (#733)
- #737 fix(restyle): who-marks carry a letter, a star or the joint arrow, the Witnessed stamp draws ◐, step 7 regressions of #713
- #739 feat(restyle): the proof ladder holds its column widths, the share command names who the copy is for, the face word count pinned, step 8 of #713
- #746 fix(leak-lint): sync verdict text from checkpointed-local-log
- #750 feat(contract-report): the report's words carry their pack key; the anti-hardcode check runs (#533, 3a)
- #751 fix(receipt,history): the Done line says the outcome is reported (#742), a shared History copy says This copy (#745)
- #752 test(receipt): the ARD demo's paid, ruled deal as an audit-copy fixture (evidencebook#1058)
- #766 feat(contract-report): a claim pointer registry; the generic page's values carry their sources (#533, 3b-1)
- #767 fix(history): the card page's styles read tokens; the owner page's KNOWN time entries follow its header (#713 step 8b)
- #770 feat(report-page): the Evidence Bundle report page explains its checks, statuses and records (#756-#762)
- #773 feat(report-page): the evidence report explains a failing file; one rule box width (#505, #603)
- #776 feat(history): say "not checked here" once, what a log entry is, and why a copy shows no agreement (#713 step 9, PR C)
- #777 feat(contract-report): a model pointer registry; the EU page's values carry their sources (#533, 3b-2)
- #779 fix(receipt): the deal receipt says who the seller is by key, what a History card is, and who can dispute until when (#741, #743, #744)
- #783 feat(contract-report): the Outcomes page's values carry their sources, picked phrases name their state; the contract report row runs the anti-hardcode check (#533, 3b-3)
- #784 fix(receipt): the History card gloss says what a card and a checkpoint are and how to get one (#743)
- #786 fix(runtime): the shipped runtime and embedded receipt CSS carry no company name or licence header (#782)
- #789 feat(report-page): a Result page draws only section 6.2's items before the banner (#769)
- #792 fix(history): an owner page counts what the holder's own capsulectl checked; none is not a check (#790)
- #796 feat(receipt): Technical details drop the repeated trust blocks and say the witness once (#693 step 5)
- #797 fix(history): a failed owner page still says who ran each passed check (#793)
- #799 feat(receipt): the owner's receipt says its own verifier checked, not reported (#794)
- #802 test(receipt): pin the simulated-rail marker and the header and row agreement on the ARD run receipt (#764, #765)
- #803 feat(history): a deal row's three stamps are small marks with the name beside them (#713 step 8b)
- #805 feat(history): the owner deals page is a 600 px column with a header that wraps by width and mono headings (#713 step 8b)
- #810 feat(report-page): say on judged rows when the conversation text is not in this copy (#791)
- #811 fix(receipt): the seal's waiting head reads "Waiting" alone (#806)
- #813 ci: search downstream repositories for removed wording strings before merge (#808)
- #821 fix(ci): downstream wording check skips built viewer pages and short placeholder fragments (#820)
- #822 feat(views): a calendar takes any whole-day window and draws the days outside it as outside the report (#819)
- #835 fix(ci): downstream wording check skips a phrase the changed wording still says (#830)
- #837 fix(receipt,history): stamped witness row body matches its check; Checks strip is one tally with no tick on a zero (#823, #825)
- #838 ci: downstream wording check accepts an audit comment of the pull request for hits that do not consume the viewer string (#837)
- #840 ci: an audit comment URL in the pull request body acknowledges hits like --ack (#837)
- commit 2e021547 feat(restyle): the History card page on the v3 target's structure: 600 px column, mono headings and numbers, one header row, label-over-value tiles, the Checks card with one closing paragraph and the Technical details row
- commit 2fa6236b fix(restyle): the card header is one wrapping row at a desktop width; the stamp test reads each glyph, the joining line and a failed card's empty stamps (review round 1)
- commit 595fa81e feat(restyle): the History card page in step 8a's look: paper, one column, the outcome as one card, stamps as circles, a small SHARED chip, the owner's card sealed by its counts, step 8b of #713
- commit 8dd333c1 feat(restyle): the History card and owner pages in the v3 look: Backed by stamps with counts, one Checks card with the strip, legend, rows, closing and Technical details, step 8b of #713
- commit c577b84e test(restyle): the stamp test reads the drawn joining line, not only its class (review round 2, P2)
- commit dafc867b fix(restyle): the card's sample line sits on the card's white, aligned with the tiles
- commit ee4fe27b feat(history): the card page closes on the v3 target: hero seal on every card, short stamp words, row form, one closing paragraph

### Changed

- History rows say their amount in the view's own words (#841, Rules v2.2 R7 "One viewer; products write no evidence HTML"; Sherlock confirmed the door and ruled the words): a deal row takes the raw `amount` (`{value, assetCode, assetScale}`, the shape the card path's `deals[].amount` has) and the view says it with `amountText`, the one formatter. An optional `amount_is_floor: true` beside `amount` draws "{amount} or more" for a value band's floor (so "1,500 msat or more", "1 sat or more"); an exact amount reads as `amountText` gives it. A row that carries only the host's `money` string still draws that string, and a row that carries both draws `amount`, so a host that sends `money` today keeps working; `money` is refused in a later release, after evidencebook-skills#772 sends `amount`. The History vectors and the design note move to `amount`; a `$1.90` vector reads "1.90 USD" and a bare "2 sats" reads "2 sat".
- A contract report's first phone screen holds the result before the checks (#605, Steven's ruling u1629; Sherlock2 for the order and the words): on a page whose root is an Evidence Result in the verified or incomplete state the core draws the header chrome, then the sealed aggregate, then one line "Checks: N passed · N failed · N not checked" (the words are wording-pack entries, locked against an audience pack) with a link to each requirement row that has Not met results (the report views mark those rows with `markNotMetRow`), then the module's headline, and only then the verification banner, L1 and L2; "How this page was checked" stays folded below. Every other page keeps the banner first: while the checks run (checking), a refused, failed or unable-to-verify bundle, and any page with no Result strip; receipt and History pages are unchanged. Presentation contract 9.1 states the order (agent-action-capsule#735 amends verification-display 6.2 to match), the layout check (V1) requires the aggregate, the counts and the first link on every report mode's first screen, and the strip's position guard measures the strip against L0. The check counts read the same count as the folded section's summary line.

## ts 0.29.0 (2026-11-30)

Everything merged to main after ts 0.28.1. The pull requests in this release:

- ci: internal-leak lint, canonical copy (term list from a secret, fail-closed), 99c6fc0b
- #569 feat(history-selection): the sent-History page as a module over x-history-selection/v0 (#524 row 8)
- #575 fix(receipt): the dispute window reads ended after it closes; a deadline prints its time once (#564)
- #577 fix(receipt): a ruled deal's Status card says the ruling, not "Agreement: started"
- #578 fix(history-view): a static page no longer says its checks ran in this browser (#530)
- #579 test(receipt): fixtures and goldens for the #556 templates
- #580 feat(receipt): a deal receipt that does not verify says the record can't be trusted, with four failure goldens (#557)
- #581 feat(receipt,history): round stamps, filled only for a passed check (#481)
- #582 feat(go): carry capsuleviewer.history-selection/v0 for Go consumers (#576)
- #583 feat(receipt): the x-deal-v0 and provider receipts name a re-check command; a host's verifierHint always shows (#531, #532)
- #586 feat(go/emitter): OfflineOptions carries verifierHint (#584)
- #587 test(pages): V2, V5, V6, V7, V9, V10, V11, V12 structure, word and data checks (#556)
- #588 test(layout): V1/V3/V4/V8 per-mode layout checks at 393 and 1440 px (#556)
- #589 test(receipt): anti-hardcode test for the x-deal-v0 and provider receipts (#533, 1 of 3)
- #590 feat(history-view): H1 deal-row History as one template with owner and shareable-card modes (#556)
- #591 feat(contract-report): the trust section and a calibration section under every mode (#556 step C)
- #596 test(layout): the H1 card pages' KNOWN entries match what #590 left (#556)
- #598 feat(receipt): the x-deal-v1 receipt is one template with modes (#556)
- #599 fix(receipt): the legs-why line speaks for its section, not the page (evidencebook-skills#507)
- #606 fix(receipt): the verified witness line no longer says the file carries no witness receipt (evidencebook-skills#505)
- #608 feat(history-view): H2 checkpoint and exchange History as one template (#556)
- #609 fix(history-view): H1 follow-ups: term label, owner sample fixtures, met/not met headline (#597)
- #612 fix(report): no token, digest or bare time above a report's trust section; closing line last; For checkers (#593 #594 #595 #600)
- #613 test(history): card fixture and golden for a partial stamp (#610)
- #617 fix(pageruntime): the check survives a squash merge (#611)
- #620 ci(deps): Dependabot version updates for pinned ASG libraries
- #624 fix(receipt): a shared copy's receipt times read in UTC; OfflineOptions carries trust.copy (#618)
- #625 feat(receipt): name the witness once per page, then 'the witness' (#607)
- #626 build(pageruntime): pull requests stop committing the built runtime (#623)
- #628 docs(readme): who it is for, install and a runnable quickstart first; drop internal planning and ops wording
- #629 fix(pageruntime): a pull request that changes ts/ is not checked against main's runtime record (#623)
- #632 fix(pageruntime): the refresh test starts without the refresh branch (#623)
- #635 ci(pageruntime): switch the push-to-main refresh job off (#623)
- #636 fix(history): H2 headline and closing claim only what their rows say; card Countersigned and Checks list (#619 #631)
- #642 ci(pageruntime): refresh the runtime through a pull request run from a person's gh login (#637)
- #644 feat(history-view): the History drawer's pack words carry their key (#533, 2a of 4)
- #646 feat(outcomes): the report says what its record count is and what it covers; V2 and V5 run on it (#633 #640)
- #648 fix(receipt): the witness note says none is attached and what a History card and a checkpoint are (#639)
- #651 fix(receipt): a ruled term in Problems spotted says its outcome and side (#621, #622)
- #652 fix(outcomes): the record-count sentence stays in the Verify layer, off the first screen (#650)
- #655 fix(receipt): "Where it stands" says "Agreement: in place", not "started", beside a ruling (#654)
- #658 feat(history-view): one History template, the checkpoint rows retired (#657)
- #660 fix(history-view): a card's badge and its check row read one of the four states (#631)
- #664 fix(pageruntime): refresh test's bare clone uses --no-local so a shared repository's multi-pack-index is not copied (#663)
- #665 feat(receipt): a check that did not run reads "not checked here" with a reason (#661)
- #666 feat(history-view): the History view's anti-hardcode check, first words tagged (#533, 2b of 4)
- #669 feat(receipt): a buyer's keep copy names the seller from its sealed opening (#461)
- #670 fix(history-view): quote an unmarked witness name unless it is a URL or hostname (#659)
- #675 test(receipt): a buyer's keep copy that names the seller, measured at 390 and 1280 px (#461)
- #676 docs(one-viewer): state the ruling without the quote (fixes the red leak lint on main)
- #678 feat(history-view): draw the seal's moods from one shape list shared with the receipt (#677)
- #683 feat(history-view): the owner's History page in Steven's v5 layout (#681)
- #684 fix(receipt): the headline agrees with the rows, and the page follows the v14 and v11 mocks (#680, #682)

### Changed

- The owner's History page draws Steven's v5 mock (#681, Sherlock2's gate for the ARD rerun): when a row says what happened (`sample`, `result`, whose values include `ruled_for_holder`, drawn "Ruled for you" with no frown: two optional members of `history-view/v0`, owner page only, refused on a node page, a picked selection or a copy made to send), the page opens with the run's real result ("1 deal this run: ruled against you", "Plus 10 sample deals the operator made, all met"), the tiles, the ruled deal first and marked, the sample deals folded into one row, and a trust checklist that lists each check the input gives once, in its order, says who ran it, and counts it once ("✓ N of this page's checks passed · ○ N not checked here · N failed") and never ticks a check the builder ran; a slot that covers part of a deal or failed is said row by row. Every time, the sentences' included, prints in the reader's own zone, named (D1); the stamp names no longer break mid-word ("Countersign ed"). Rows that say neither draw the plain list as before. What the mock shows that no record carries (the "Disputes open" tile, the seller's domain line) is not drawn. The side-by-side screenshots, mock beside page at 1280 and 393 px, are in `docs/design/history-view-v5/`; the demo half is evidencebook-skills#575.
- The deal receipt's headline agrees with the rows below it, and the page follows Steven's v14 and v11 mocks (#680, #682; times keep D1, Sherlock2's ruling on the zone; words from Sherlock2). Steven's ARD run showed "Waiting for the seller to say it too" beside a seller who had said, a Due tile after the payment and a tally for a headline; the cause was the state the headline is built from. The headline is now one sentence built from who has said what per term and whether the payment is recorded settled (`go/receipt/receipt_core.js`: `spoken`, `settledTerms`, `dealVerdict`); a term whose payment the copy records as settled, matched by exact amount, unit and scale and only when no other term could be the one, reads "Payment recorded" and never "Not due", a term the other side has said reads "Waiting for you", and the Due tile skips both. The page is one card (the seller, the verdict, the tiles, three status circles with tips), one "What happened" timeline across both books naming who did each step, and a check list with counts whose rows open; under a not-met ruling on a buyer's own copy it says what the seller's own record says, with its count. A deal receipt's first screen draws no witness notice above the headline and no "top-level records" in the banner (`ts/src/evidence-graph-view.ts`, receipt-only; the report pages are unchanged). The page check `headlineContradictions` fails a receipt whose headline contradicts a row. The run's three receipts are test fixtures (`tests/testdata/ard-run`); the pictures beside the mocks and the differences left are in `docs/design/receipt-v14-v11-comparison`.
- The harbour seal is drawn from one shape list (#677, Ethan: "严格按照design 做就好"): `go/receipt/seal-shapes.json` holds the design's three moods (Done, Waiting for you, Didn't hold up) shape for shape, `go generate` in `go/receipt` injects it into the receipt scripts and writes `ts/src/seal-shapes.ts`, and the History page draws that list, so the receipt and History cannot drift. History draws Done on an owner's row whose terms are all agreed and met and whose input carries the new optional per-deal `settle` member (`{record, digest}`: the holder's settle record by capsule id and SHA-256; additive, supplied by Muse; a sent card has none), and a page with no mood draws no seal in its hero (as the receipt does). The frown stays on a final ruled not-met term only, and no page draws Waiting for you (Sherlock2).
- A buyer's own keep copy names the seller above the fold (#461, evidencebook#1174, Sherlock2's wording): when the copy carries the buyer's sealed opening (`book.opening`: the opening intent and the seller's name and domain openings), the party line reads "Seller: {name} (as you recorded it)", or "Seller: {name} ({domain}), as you recorded them". The page draws a name only after it checked the intent against the digest the holder's own agreement cites and each opening against the commitment the intent seals; any other copy, a shared copy, a copy carried in a settlement report and a seller's own copy keep "not named in this copy".
- The History page quotes a witness name the node supplied when no key marks it (#659, Sherlock2's page-text nit on #658): the settings line, a row's stamp and the chain row print it in curly quotes, “Action State's witness” included, so a reader can tell the node wrote it; a name that is a URL or a bare hostname stays bare, and only the key mark still says a witness is Action State's.
- The receipt pages say a check that did not run the way the History card does (#661, Sherlock2's ruling on #631): "Is this record intact?" rows, the witness time stamp line and the verifier-reported lines read "not checked here" with a reason true of the copy ("the verifier did not run this test on this copy", "this copy carries no witness time-stamp"), the ledes say ○ and not –, and "not in this copy" and "not run on this copy" are no longer check states (`deal.proof.status.absent` is removed). A row that gives its reason drops its hidden state word. The `deal.stamp.time_stamped.*` badge words are unchanged, and a test fails when the receipt and the card use different state words.
- The History view has one template (#657, Steven's ruling on #556: one History template, the H2 checkpoint page retired). A row is always a deal or a mesh exchange and draws the same three badges, Both sides signed, Witnessed and Countersigned; the page badges, the row stamps and the trust rows read one state. A node's checkpoint chain is one row in "How you can trust this history" ("127 entries, last sealed <time> by the witness", through the new optional `chain` member), not rows. A node page's first line is this run's count, outcomes and last sealed time, and its empty states are "No deals yet · n entries sealed" (rows shown, none) and "No deals shown · n entries sealed" (a public summary that shows no exchange, `rows_shared: false`). The directory key mark alone decides "Action State's witness", for a row, the chain and the settings list (#638). Input change for callers: `kind` is `deal` only (a `checkpoint` kind or row and `holder.stream` are refused, naming `chain`), a row may carry a `both_sides_signed` slot with the new `both_sides_signed` check, and the witness check no longer takes `values`. The Goose stream mode is gone.
- The Outcomes report says what its record count is and what it covers (#640): the summary reads "N records in this file: the report itself and the evidence records its claims cite. The conversations listed below are not counted separately." (new pack keys `lines.summary.records.*`), and "What was checked" adds "This report covers the K conversations listed here and the rules named above. Results rule by rule shows where a rule did not apply, was not yet in force, or was not covered by this run." (`lines.meta.covers*`; its transcript sentence, "It does not include the conversations' transcripts.", is added only when no listed conversation shows its transcript). The other pages keep the generic "N top-level records". The page header puts a " · " between the producer's name and the report title. The Outcomes pages are now in the structure checks with V2, V5 and V13 required (#633: the ids above the trust section had already moved in #594). The default Outcomes wording pack's digest changes. The wording is Sherlock's (capsule-viewer#640).
- The Outcomes report's record-count sentence moves out of the first screen (#650): the verify banner keeps the check counts and what was not checked, and the sentence from #640 stays word for word in the Verify layer's "How this page was checked" heading. No wording or pack change. Product ruling: Steven, on #640 / PR #646.
- A copy its builder made to send (`trust.copy: "shared"`) says every receipt time in UTC, named, so the recipient reads the times the sender saw, in the receipt modules, the receipt's "Times are in UTC." footer, the countersigned-copy and witness lines the core draws on a receipt page, and a receipt carried in a shared report; an own copy still prints the reader's zone (#618, evidencebook#1156). `emitter.OfflineOptions.TrustCopy` ("shared" or "private") reaches the page as `trust.copy` in `renderOptions` and carries nothing else of `trust`; an unset value adds no `trust` member, so such a page is byte-for-byte what it was.
- The H2 History page (checkpoint and exchange rows) says no more than its rows (#619; #556 V6, V12): its headline says "every checkpoint signature checks", and its closing line and "Locked as it happened" line say the records were kept, only when the page ran those checks itself (their rows read `✓ passed`); a page whose checks the builder ran says "signatures not checked here" and the closing line's "could not check" variant. The headline and closing line carry `data-claims` (the checks each says hold) and the V12 page check holds each claim to a passed row. A page for anyone who asks wears the tag "Copy made for anyone who asks" above its subtitle, its as-of bar reads "Your copy as of", the tile reads "Witnessed" like its badge, a refusal's raw reason moves from the hero into the trust section (V5), and the witness is named once per page as the node reported it, then "the witness" (#607; the page never calls a witness Action State's own, since the name is a string the node supplies and that label needs a directory key mark). New pack keys `card.tag.anyone`, `witness.short`, `card.proof.status.reported_copy`.
- The History card's badge and its check row read one of the four states (#631, Sherlock2's post-merge finding on #636): a copy that does not carry the countersignature, the other side's signature or the witness time-stamp reads `○ not checked here` on the badge and on its row, the row adding the reason after it ("this copy carries no countersignature", "this copy carries no signature from the other side", "this copy carries no witness time-stamp", "the verifier did not run this test on this copy"; a mixed copy says "N of M deals in this copy carry no signature from the other side", and a carried countersignature that was not checked says so). `–` is no longer drawn as a check mark and "not in this copy" and "not run on this copy" no longer appear on a card. Pack keys `card.proof.status.absent`, `card.proof.status.withheld`, `card.proof.witness.open` and `card.proof.lede.partial` change and `card.proof.reason.*` are new; the receipt's own words are unchanged.
- The History card (#631): its Checks list draws the verifier's passes as `◐ reported by the verifier, not checked here` (the page re-checks none of them), and a copy that carries a countersignature reads `◐ reported, not checked here` on the Countersigned badge, its check row (source: this copy) and the deal rows, never `– not in this copy`.
- The contract report (Outcomes, EU AI Act, generic and My Rules, one template with the mode as its wording pack) closes with one section, "How you can trust this report" (#556, step C): summary pills, then one row per check (records and signatures, the witness, the judge, check it yourself), each in exactly one of `✓ passed`, `◐ reported, not checked here`, `○ not checked here` and `✗ failed`, the pills and the rows read from one list, and a closing line that says what the report proves and what it does not. The records row is passed only when this page's strict verifier ran and passed it. The closing line claims a check only when the host gives `trust.checkedAt` (a page drawn without a script claims none); a private copy prints the reader's zone, a shared copy UTC (`trust.copy`). Replaces the folded "Judged by / Witnessed by / Verified by" block that opened L1 and the L2 "Check this report yourself" card. The core strip stays first and untouched. The closing line and the "Records and signatures" row words are for Sherlock2's review.
- The contract report follows the structure checks of #556 (V2, V5): a withheld claim's row says only "Withheld by the holder" and the digests it cites move to the trust section's "Check it yourself" row, the one place a hash is printed; the generic report's claims no longer open a second toggle inside their row (a row opens one level). The trust rows carry the markup the checks read (`data-trust-row`, `data-state`, `data-by`).
- No report page draws a verifier token, a digest or a bare time above its trust section, and its closing line is the last text on the page (#593, #594, #595, #600; #556 V5, D1, presentation contract 9.1). The core strip's time prints in the copy's zone, named (a private copy the reader's zone, a shared copy UTC), never the bundle's ISO text; the banner's details line on an Evidence Result page reads in plain words, its tokens staying in the verification section's check lists; the closing line moves out of the trust section to the end of L2, after the core's verification section and the module's detail (`renderClosingLine`). In the EU AI Act and Outcomes reports a cited record is named by its session or case ("task 1, trial 0", else "record 2") and links to its entry, a session's or conversation's record ids and digests move from the row's card into the report's Proofs, "The conversation is not in this bundle" no longer prints the case record's digest, the spot check card no longer prints the judge pin's digest and the totals line no longer prints the contract's sha256 (the verification page states it). The three default wording packs gain `evidence.record`, drop `(sha256 {digest})` from the totals line, and their digests change.
- On a page that is not a receipt, the host's `verifierHint` sits under a "For checkers" heading with the one line that names the tool before the command (#600, `docs/design/one-viewer.md` section 2.2 point 1). On a contract report that block is in the trust section's "Check it yourself" row (`trust.verifierHint`), followed by the line that names the code and verifier that ran the checks, which no longer sits in the records row; any other page draws it in the core's verification section. A receipt page keeps its module's own section. When the reports do not state a case record, the absent-conversation note says so (`chat.absent.unstated`).
- The page runtime stamps `trust.checkedAt` with the time it ran its checks when the host gives none (a page drawn from a string or object bundle; a host's own `Date` is kept), so a report whose records check passed says "Checked by this page <time>" (#595). A host that builds a shared copy sets `trust.copy: "shared"`; two shared report copies (EU and generic, scoped to the root's disclosures) are in the structure checks with a withheld string. The witness stamp line is still not drawn: a witness receipt entry carries no time in the bundle shape the module reads.
- Judge calibration is a section of the report under every mode, above the trust section (it was the Outcomes report's L2 "Human spot checks"). Its words move from `lines.hc.*` to the shared `front.cal.*`. The three default wording packs' digests change.
- The deal receipt's witness note says plainly that no History card is attached to this copy ("No History card of yours is attached to this copy"; "from the holder", "from the buyer" or "from the seller" on copies shown to others), what a History card is, and that its checkpoint (a signed summary of the log its deals are kept in) may hold a witness's time stamp (#639; what the seller's record shows is #643).

### Added

- Go: `go/historyselection` carries the sent-History page (`capsuleviewer.history-selection/v0`) with `Module()` and `Styles()`, as `go/receipt` does for receipts, so a Go program draws the page for an `x-history-selection/v0` bundle with no second copy of its script or words. `go/pageruntime` is rebuilt to include the module. (#576; `docs/design/one-viewer.md` section 3, row 9b)
- H2 History (checkpoint and exchange rows) as one template with the node, Goose stream and saved mesh Evidence page modes, and the empty and refused states, in #556's layout (step 5): header with the private or shared tag, an as-of bar, one headline with the seal, four tiles (Checkpoints, Entries in the log, Last checkpoint, Time-stamped), at most one amber callout, the three badges (Both sides signed, Witnessed, Countersigned) and `How you can trust this history` with summary pills, one row per check and the records (node key, checkpoint anchors, record ids), which no longer appear above it (V5). Badges and trust rows are read from one list (V6); a check the builder ran reads `◐ reported, not checked here` and only a check the page ran in the reader's browser reads `✓ passed` (V12). "Both sides signed" on a node or exchange page is always `○ not checked here`, since the page holds no agreement. "Second signature" is gone: the row stamp reads COUNTERSIGNED and the seal row is the Countersigned badge. Goldens, the vector overlay (no "second signature") and the pinned stylesheet hash follow; the H2 and SECOND_SIGNATURE known-gap entries are deleted.
- Go: `emitter.OfflineOptions.VerifierHint` lets a Go host pass its own re-check command (for example `capsulectl verify --bundle <file>`) to an offline or embedded page, as the page runtime's `verifierHint` option, so the page shows it in its "For checkers" section (#584, the Go host path of #532). The viewer core still names no command: a page built without a hint shows none. A fragment permalink does not carry it, as it does not carry `Charts` or `Receipts`.

### Changed

- Pull requests no longer commit the built page runtime (`go/pageruntime/evidence-graph.iife.js`, its `.sha256`, `pageruntime.Commit` and `pageruntime.TsTree`), which put every other open pull request in conflict at each merge (#623). CI builds a runtime from the pull request's tree for the Go and `ts/` tests (`scripts/pageruntime.sh --stage`); `main`'s runtime is refreshed by a by-hand pull request (`scripts/pageruntime.sh --write`); ci.yml's `pageruntime-refresh` job, which would push the refresh to `main` after the four required checks pass on it, is off (variable `PAGERUNTIME_REFRESH`), because GitHub rejects that push. `scripts/pageruntime.sh --main` checks `main`'s runtime is the one for its `ts/`, `--reset` drops the runtime from a branch's diff, and the release path (`scripts/go-release-check.sh`, `release-go.yml`) refuses what it refused before.
- The x-deal-v1 receipt is one template with modes (#556, step 2): an "Order receipt" and a "Sale receipt" on the holder's private copy, a counterparty copy and an adjudicator's copy. Every mode is drawn in the issue's order: header and tag, as-of bar, party line, verdict with the seal, four tiles, at most one amber callout, three badges (Both sides signed, Witnessed, Countersigned), a full-width "Save proof", the steps, "How you can trust this receipt" and a closing line. One checks list feeds the badges, the pills and the rows. The old four-question trust line, the cards and the stamps are replaced by it, and "As offered" is no longer a separate answer.
- Times on a copy made to send (a counterparty, adjudicator or audit copy, or the holder's copy in a report or page) are said in UTC with the zone named; only the holder's own private page says them in the reader's zone (D1, ruled u660). Amounts say the recorded unit first and the other unit beside it in grey, "1,000 msat · 1 sat" (D2). Copy by Sherlock2; the closing line does not claim a check time while the page has no time of its own to source.
- The page's markup follows the page-structure checks' contract (`data-section="trust"`, `data-badge`, `data-trust-row`, `data-state`, `data-by`, `data-headline`).
- A receipt page names the witness once, then says "the witness": the first mention (the banner line, the Witnessed stamp, the proof row or the core's check-list row, whichever comes first on the page) is the name the verifier reported, with `(witness.agentactioncapsule.org)` after it only when the reader's directory marks that witness as its own (`own_witness`); every later mention reads "the witness" ("The witness" where it opens a line). Two different witnesses on one page are never shortened. `RECEIPT_CORE.nameWitnesses` decides it once, after the page is assembled; x-deal-v0 receipts are unchanged (#607).

### Fixed

- The `pageruntime` check no longer fails on `main` after a squash merge (#611, again as #250). `scripts/pageruntime.sh --write` records the commit it built at, and a squash merge drops that branch commit, so the check's ancestor test failed on `main` and on every rebased pull request. `go/pageruntime` now also records `TsTree`, the tree id of `ts/` at that commit; when the commit is not an ancestor, the check accepts the record if HEAD's `ts/` is that tree and rebuilds from HEAD, stating the recorded commit as the original build did (`CAPSULE_VIEWER_PIN_COMMIT` in `ts/scripts/build-iife.mjs`). A `ts/` that changed since fails closed. `scripts/pageruntime-squash-test.sh` simulates the squash. The runtime is rebuilt; only the stated commit changes.
- On the holder's own x-deal-v1 page, the witness line for a verified time-stamp reads "Time-stamped by <witness> at <local time> (<UTC time>), as the verifier reported on your own book. The witness's receipt is in your book, not in this file, so this page did not check it itself." It no longer adds "This file carries no witness receipt, so", which a reader took as contradicting the stamp just before it (evidencebook-skills#505). Failed, withheld and slow-witness wording is unchanged.
- History H1 follow-ups from Sherlock2's acceptance of #590 (#597, #556 step H1). A term row's waiting clause carries its own label (`Their side's term: one side says not met; the other side hasn't answered yet`), so it no longer reads as part of the term before it. The owner headline says `met` and `not met` like the tiles under it (`8 deals, 3 not met, 4 not final yet`) instead of "went as agreed" and "didn't go as agreed". A deal row that is still open names why (`Waiting for the other side`, `Still open to dispute`, `Waiting for a statement`, `Some terms are not due yet`, `Some terms never came due`), and "Not final yet" stays a count label. Deal rows say `Met` / `Not met` instead of "Went as agreed" / "Didn't go as agreed", and every term clause is labelled `Your side's term` / `Their side's term` (numbered `Their side's term 2` when a side has several). Two owner fixtures with sample deals, `card-yours-sample` (with `sample_outcomes`) and `card-yours-sample-unsplit`, have goldens and a 393 px browser test of V1 and V9; the layout check's sample-tile selector pointed at an element the page does not draw and now reads the tile it does.
- The deal receipt's Technical details no longer put "Agreement: started" beside a ruling (#654). "Where it stands" reads "Agreement: in place" (or "not in place yet", "not started"), which says the agreement exists and cannot read as the deal's outcome, and its Terms tally lists a ruled status first: "Agreement: in place · Terms: Ruled (1 of 2); Waiting for the other side (1 of 2)". Wording by Sherlock2. The deal-state word "Started" elsewhere is unchanged.
- The deal receipt's Status card says the ruling for a deal with a ruled term ("Ruled not met", "Ruled met", or "Ruled" when the ruling is neither), no longer the agreement's start state ("Agreement: started") beside "Ruled: Delivery not met" (#538). The start state stays in the checkers' line.
- A static History page no longer says its checks ran in the reader's browser (#530). `historyViewHtml` and `historyViewDocument` run no script, so for an input whose `checked.where` is `page` they now draw the existing "These checks cover the records as of {at} ({by})." sentence, naming `checked.by` as who ran them; `renderHistoryView` still draws "These checks ran in this browser when the page opened ({by})." The input is accepted as before and no wording pack line changed. The mesh History goldens and the acceptance test's known-violation list follow.
- A History row for a term with one statement inside the contest window no longer says "Their side: waiting for the other side", which on the seller's own page read as the buyer's side waiting after her own not-met statement was in the book (X1). It says `One side says not met. The other side hasn't answered yet.` (or `met`), naming neither side because the card does not say whose statement it is (#556).

### Added

- Structure, word and data checks over complete emitted pages (#556, step 8; test code only, no page changes): V2 (`details` depth), V5 (nothing above the trust section a reader should not see), V6 (each badge equals its trust row), V7 (the "never" words), V9 (sample rows out of the headline count), V10 (withheld strings absent from a shared copy's bytes, raw and decoded), V11 (opens from `file://`, no request, no remote reference) and V12 (a passed row was run by the page or answered `pass` by its named verifier), in `ts/test/helpers/page-structure-checks.ts` and `ts/test/page-structure-checks-browser.test.ts`. Today's pages break two: the History pages' "Second signature" label and the contract report's claims nested in request rows; both are listed in the test's known gaps, which the template PRs delete as they fix them.
- Fixtures for the receipt and History templates (#556, step 1): checked-in HTML and 393/1440 px screenshots of the Mesh provider receipt and the Mesh payer receipt as the scripts draw them today, an x-deal-v1 adjudicator-copy page, and a mesh node "No checkpoints yet." History case. No page changes.
- A deal receipt that does not verify says so first, in plain words (#557). A copy whose checks fail, or whose other side's signed agreement does not verify, is refused as before (no receipt is drawn); the page now opens with "This record can't be trusted", one sentence for the cause ("A step was changed after it was sealed.", "A step is missing from the log.", "The steps don't line up: one may be missing or changed.", "The seller's signed agreement didn't verify.") and "Ask for the file again and open it here.", above AAC's refusal banner and its checks. A failed witness time stamp, the one failure that reaches the receipt, draws the same first screen with no seal, no "Settled" and no answer in a met state, and the trust line says "A step is missing" rather than "Changed after sealing" for a missing step. Four failure goldens (tampered, missing-step, bad-witness, failed-countersign) with 390 and 1280 px screenshots, from edited copies of the buyer-paid fixture (`tests/testdata/deal-v1/failures/`).

### Added

- The three x-deal-v0 receipts and the provider receipt name a command that re-checks the receipt file, as the x-deal-v1 receipt does (#531, `docs/design/one-viewer.md` section 2.2 point 2): the "Check it yourself" block gives capsulectl's command on the proof file, named by the deal or exchange id, with the download. The provider names `capsulectl verify --bundle`, not the deal verb. The wording pack gains `provider.check.download.command` and `provider.check.no_command`.
- A host's `verifierHint` now shows on every verification page, not only under a non-empty not-checked list, so a page that checked everything can still name its re-check command (#532). The neutral core names no command itself (Sherlock2, 2026-11-28); a host such as capsulectl passes it.

### Changed

- README: who it is for, an install for the npm package and the Go module, and a quickstart that renders a bundle to a page (run in a fresh `node:22` container) now come first; the module-ownership note no longer carries product planning, and the hosted-verifier note no longer names who deploys (capsule-viewer#615).
- The deal-row History (the card page, owner and shareable card) follows the layout of #556 H1: the header reads `History · <name>` with `🔒 Your private copy` (the shareable card: `Copy made for you`); an as-of bar sits under it (`Your copy as of <time> · A newer copy may show more.`); four tiles (Deals counted, Met, Not met, Not final yet) and the three badges (Both sides signed, Witnessed, Countersigned, each `◐ reported, not checked here` when capsulectl reported it and this page did not check it) follow the headline; the trust line sits under `How you can trust this history`. The shareable card prints UTC in every zone (D1); only the owner's own copy is put in the reader's zone. Sample deals have a tile of their own and are in none of the counts (V9): a card page takes an optional `sample_outcomes` (`held`, `did_not_hold`, `undecided`, adding up to `sample`) so the headline counts real deals alone; a card with sample deals and no split shows `Outcome counts not shown: this history includes sample deals.` (Sherlock2's ruling, Buzz 4bd11183). New member `sample_outcomes` of the card page input. A deal the card does not count (outside its window, left out) says `Not counted.` on its row. The card page carries the page-check markup contract of #587: `data-section="trust"`, `data-badge` and `data-trust-row` with `data-state` and `data-by`, `data-headline` with its outcome and count, `data-row` and `data-sample`. (#556)
- The x-deal-v0 receipts (unilateral, seller, bilateral) and the provider's receipt mark where each word and value they draw comes from (`data-src`, `data-key`, `data-ptr`, `data-fmt`, `data-derive`, `data-when`, as the x-deal-v1 receipt does), so the anti-hardcode test of the view-model note's section 5 runs on them (#533, point 3 of `docs/design/one-viewer.md` section 2.2): every visible text node is a wording-pack word or a value its source holds, and a phrase the drawer picks by a check's result (the page's own check ran here, the sealed report's check, the witness check, a provider's effect) must name that state. No text, order or layout changes; the marks add wrapper spans and attributes only.

## ts 0.28.1 (2026-11-28)

Everything below was merged to main after ts 0.28.0. The report-page fixes are the reason for this release; the rest is listed as merged.

### Report-page fixes

- A report page no longer reads a check that was not run, or that holds only against a checkpoint the page could not authenticate, as passed (#554, #541, #542). The core's Interval coverage and Per-record membership checks, when the core reports `checkpoint_unverified`, are listed as holding only against a checkpoint this page could not authenticate and are not counted in "N of M checks passed"; the summary names them. The EU AI Act Results page says beside its sealed totals how many counted evaluations are for obligations that apply later, that an unknown result means evidence sufficiency unknown, how many Met are recomputed rule results, and that quality sampling is stated only in the producer's words. Each session card is drawn once and later mentions link to it. Sealed numbers are unchanged.
- The deal receipt says what its As of time, History pointer and technical words mean (#553, #543).

### Added

- The sent-History page as a presentation module over the `x-history-selection/v0` bundle, `capsuleviewer.history-selection/v0` (row 8 of `docs/design/one-viewer.md` section 3, #524), beside the module for `x-standard-history/v0`. It keeps the reader rule the Action State plugin's `actionstate.history/v0` module has had: the holder's pick is the root record's disclosed `agent_input`, each picked deal is carried with the digest the pick sealed as a payload-free `evidence-bundle/v2` copy, no other deal is carried, and a keep or counterparty copy is refused; a file that fails it draws only the refusal, and a bundle that did not verify, or whose root record's signature did not check in this browser, draws a separate "could not confirm this file" line and no rows (the page says "sealed", meaning signed when it was made). A row is a date and "steps recorded", never a completed sale. The module claims no check of its own and names no tool: the core draws the verification section and "For checkers". Its words are `ts/src/wording/history-selection.en.json`, carried over from the plugin's History pack with these changes: the refusal no longer says "Check it with capsulectl verify" (nothing above "For checkers" names a tool); the "no countersignature" line is gone (the module reads no countersignature); the lines that said each receipt has its own sealed record now say each is carried as the signed pick sealed it; each row's date says UTC; "Sealed: signed when it was made." is said once; and the new `unverified.*` keys say why no receipts are shown from a file that did not check (Sherlock2's wording check, Buzz 9f0948db). Exported from `browser.ts` and the package root as `historySelectionModule`, `buildHistorySelectionModel`, `historySelectionModelJson` and registered by the host; the one acceptance test of section 2.2 and its anti-hardcode test cover it. The Go page that draws it (`deal history --html`) is row 9b.
- One layer order and one set of status words for every surface that shows a deal (#448, docs/design/dealing-order.md). The package publishes the wording pack `capsuleviewer.dealing.wording/v0` as `@action-state-group/capsule-viewer/dealing-wording` (`DEALING_WORDING`, `dealingSay`) and as the raw `/wording/dealing.en.json`: the four layers (verdict, facts, trust, Technical details), the four trust questions with their met, not-met and neutral answers, and the shared words (Sealed, Confirmed by them, Time-stamped, Countersigned, Deal, What this does not show). The x-deal-v1 receipt and the History card page and module follow it: the counts or the sentence with the amount first, one trust line, one "What this does not show" panel, and one collapsed "Technical details" disclosure holding the rest (the L1 slot is empty). A failed trust answer warns in the verdict layer only. `go generate` composes the receipt pack and the shared pack and refuses a key in both. The receipt's "What this does not prove" is now "What this does not show"; the Mesh Evidence rows are tracked in Mesh-LLM/capsules-plugin#423.
- The x-deal-v1 receipt draws an audit copy (`audience: audit`, evidencebook#1058 items 2 and 3, #539). The L0 panel says "Copy made for an outside reader: personal details removed", names each party as its role word and its key shortened as `record.short` does ("Seller · 243caaa6…8384", the full key under L2), says what the copy leaves out (and, when the copy carries no `book.offer`, that the item and quantity were left out because the signed offer carries a way to contact whoever made it), and states the limit: the parties' keys stay in the signed records, so a reader can link the same party across copies. The time stamp reads "Left out of this copy", never "not witnessed", and the page core treats an audit copy as a shared one (no record times). New pack keys: `deal.surface.tag.audit`, `deal.footer.audit`, `deal.audit.*`, `deal.party.*`, `deal.section.parties`, `deal.stamp.time_stamped.audit`, `deal.local.audit`, `deal.rung.unwitnessed.audit`. Three fixtures made by `capsulectl deal report --share audit --bundle` are in `tests/testdata/deal-v1/audit`.
- A report page compares each carried deal receipt with the receipt its claim names (#353). When a claim carries agent-action-capsule's `subject_bundle` (Evidence Result §4.5, agent-action-capsule#674), the generic grouping computes the carried receipt's bundle digest before it draws the claim's receipt line. A different receipt is not shown and gets no "Open receipt" control. It reads with the new locked entry `generic.receipt.different` ("This receipt is not the one this report names for this deal, so it is not shown. The rest of the report is unchanged."), never as a load or check failure. An equal one opens as before and still shows the receipt's own checks. A claim with no `subject_bundle` is paired by its deal key alone, as before. `spec/contract-report-module-v1.md` §2 "Deal receipts" states the comparison. The pin moves to `@action-state-group/agent-action-capsule` 0.17.0, which carries `subject_bundle` and `subjectBundleBinding`; the stated verifier version and the goldens that print it changed with it.

### Changed

- The x-deal-v1 receipt's dispute window card reads "Dispute window ended" when the window's end is at or before the time the status was worked out (it always said "ends"), and a deadline prints its time once where only one zone shows (#564, Sherlock2's wording check). A page with no script shows every time in UTC, so a deadline there is one UTC time and the footer says "Times are in UTC." (new keys `deal.card.window.ended`, `deal.footer.times.utc`); on the live page a reader whose zone is UTC sees the time once, and any other zone still sees the local time with the UTC time in brackets (#423).
- The x-deal-v1 receipt shows each mode's must-see fields on the first phone screen (#551, Steven's first-screen rule #556 V1, Sherlock2's ruling ops 3406a89c): the other party's tile now follows the payment tile (it sat last, below the fold on a ruled dispute at 393 px), and a shared copy says so and what it leaves out right under the header (the line was only in Technical details, and read "Left out of this copy: ." when the report lists nothing; it now reads "The file lists nothing as left out." in that case). The receipt page checks (#546) replace the stamps and trust line first-screen items with per-mode V1 checks (keep copy: title, outcome, other party; counterparty copy: outcome, amount and the "leaves out" line; ruled dispute: outcome, amount, other party; audit copy: item and the "personal details removed" line); the four-question trust line need not fit on the first screen.
- The deal receipt and the History card name no tool above "For checkers" (#549, Sherlock2's ruling, ops evidence-network u299). Where they said "capsulectl verify" (the proof summary, the TIME-STAMPED stamp and witness row, the other side's agreement, the page core's reported rows) they say "the verifier"; "For checkers" now holds the one line that names the tool ("The verifier is capsulectl.", `deal.check.tool`) before the command that re-checks the copy, and the "Check it yourself" commands moved there from the proof panel. The page core's "How this page was checked" card (its ladder, digests and the commands in them) moves into Technical details, after "For checkers", as a section of that one disclosure (it keeps its id; the banner link and the receipt's links open the disclosure first), so nothing above "For checkers" names a tool or shows a digest (Sherlock2, ops c2c39641). The reported rows, the witness line and the countersignature lines say "the verifier" wherever they appear. The one-viewer note's section 2.2 point 1 says so, and the acceptance test and the #461 test read "the verifier" above and capsulectl once under it. Existing x-deal-v0 words are unchanged, so the Python twin's pack still only gains a key.
- The deal receipt nests toggles two deep at most and keeps a long id under "For checkers" (#548, #550). The page core's "Records in this bundle" is a titled list inside the folded "How this page was checked" card, not a toggle of its own, so a record is the second level; the receipt's step drawer names a record by its short id and kind, with no toggle of its own, and the full 64-hex id is listed once, in the "For checkers" record table.
- Ladder rung 11 (a countersigner's signature over this file) on a receipt page reads the same countersigned-copy check as the COUNTERSIGNED stamp (#559, Sherlock2 ops 743011d0): PASS for each record the checked copy covers, FAIL when the file's own countersignature failed, NOT_PRESENT only when neither form is there. The proof fingerprint's gloss now reads "a code that changes if anything in the proof changes except its countersignatures" (#553 review). The trust line's gloss on Sealed and Checkpointed (#558) is #555's.
- The receipt's witness lines (the x-deal-v1 TIME-STAMPED stamp and "Witness time stamp" row, the page core's witness check and banner line, and the x-deal-v0 witness line) read the witness's directory entry when capsulectl's `witnessed` member carries it as `independent_of` (#508, the reading contract of ops u652): unless that list names both parties' keys, the line adds "Its directory entry does not list it as independent of the parties.", as the countersigned copy's does (#457). With no list, or a list the page cannot judge, nothing is said about independence, and nothing is said for a witness the reader's directory marks as its own (`own_witness: true`, carried by capsulectl; ops u655). A failed or withheld time stamp names its witness where capsulectl names it, and says the same of that witness's entry.

### Removed

- The page runtime's `readerCadenceWitness` global and `ts/src/cadence-witness.ts` (#237, J.8): the viewer no longer walks a deal bundle's witness chain or checks its receipts itself. A chain carried as `parent-log-witness/v1` is agent-action-capsule's to check, and the verification page draws its result (`parentWitness`) as before; a copy that carries the chain under an older name (`x-cadence-witness/v0`) gets no parent-log line. A presentation module that called the global (evidencebook's deal page, `dealWitnessOf`) falls back to its "not checked" branch from its next viewer pin.

### Fixed

- An x-deal-v0 deal copy that carries no witness evidence (none has since u225) draws the banner notice "This file carries no witness receipt, so this page could not check a time-stamp itself." as an x-deal-v1 copy does, in place of the line that said it "could be a private copy of the log" (#527, Sherlock2 u286). The key is what the copy carries, not its profile: a copy with a checkpoint witness entry, a witness chain under any name it has been carried under (`parent-log-witness/v1`, `x-cadence-witness/v0`, `cadence-witness/v0`, `x-deal-cadence-v0`), or either in a `composed/v1` member keeps its notice as before.
- The provider's own receipt (`capsuleviewer.receipt.provider/v0`) fixes four lines from the hand run of Mesh-LLM/capsules-plugin#398, in Sherlock2's words (ops 8fdfbac7 and 1af9bb82):
  - Each payment row leads with its Lightning payment hash, in full, under "Payment hash", with its record id beside it under "Payment record" (#520). The hash is the leg's `settlement.payment_ref` of type `ln.payment_hash` (64 lowercase hex digits), the hash the wallet shows; any other reference shows "not shown". The model's payments gain `payment_hash`.
  - "The exchange and each payment are records of their own, listed below." now comes before what it lists: "Exchange record" with the exchange's id, then the Received table (#521). Before, it came last, followed by a bare id.
  - The served or recorded time follows receipt-presentation.md R6 and never shows seconds (#522): the reader's zone, named, on a page with a script, and "Nov 28, 2026, 02:21 UTC" on a shared copy (carrier `page` or `report`) and the script-free Python page. One line says "Records keep the time to the minute." The model's `served_at` is now the instant in UTC (`2026-11-28T02:21:00Z`), not display text.
  - The wording pack gains `provider.payment_hash`, `provider.exchange_record` and `provider.minute_note`. Its digest changes, and with it every `go/receipt` script's and manifest's `script_sha256` and `ts/src/receipt-core.generated.ts`. The frozen Python twin draws the same, and the oracle golden is regenerated.
- `checkReceipt`'s `runtimeLine` says which check was not run when the runtime's verdict is incomplete and it draws no "Not checked on this page" list (#523). Before, the row and the saved page said only "None of the bundle's checks failed, but some were not run". A producer selection, such as a Mesh node's receipt, whose only unchecked claim is that nothing was left out now reads "None of the bundle's checks failed, but one can't be run on this file: whether anything was left out, because the producer chose which records it holds." (pack key `row.page.not_run.selection`). Any other such verdict adds the runtime's own detail sentence, as the full page's banner does. `receiptPageLines` carries the line unchanged, so a consumer needs no change.
- A row-input History page draws its "How this was checked" items as in 0.27.2 again (#516). 0.28.0's rule for the card page's "Check it yourself" box (`.cvh-check`, #384) was not scoped to the card page, so it also gave each of those items a cream box, padding and margin; it is now `.cvh-card .cvh-check`. Text and markup are unchanged.
- A receipt page's Technical details no longer contradict its top (#518). Where the page checked a countersigned copy itself and the COUNTERSIGNED stamp fills from it, the Countersignatures list draws that same line, in the stamp's words and time ("Countersigned by ... through record k of n"), in place of "Countersigned: none"; any countersignature the shown file carries itself is still listed. A receipt page no longer says "Receipts: no receipts disclosed", which "What this copy carries" already says (Sherlock2's ruling on #518); a receipt the file does disclose is still listed, and other pages are unchanged. The core now carries the receipt pack's `deal.stamp.countersigned.filled_copy*` lines, so `ts/src/receipt-core-words.generated.ts` and the page runtime change.

## ts 0.28.0 and go 0.28.0 (2026-11-27)

Both state viewer 0.28.0: `ts/v0.28.0`, then `go/v0.28.0` on the commit that ships its page runtime. Pull requests: #415, #417, #419, #420, #421, #422, #426, #427, #428, #435, #436, #437, #438, #441, #442, #444, #449, #451, #453, #455, #457, #458, #459, #462, #464, #467, #468, #469, #472, #474, #475, #483, #484, #485, #486, #493, #495, #499, #501, #502, #503, #510. The Go module drops `go/historyview` (#486), a breaking change, so `go/v0.28.0` is a minor release, not a patch. Mesh-LLM/capsules-plugin#398 updates to this release.

### Removed

- The Go module drops `go/historyview`, the Go twin of the History view (#477, receipt view-model note `docs/design/receipt-view-model.md` row 11). No repository imported it: Muse's `history page`, its intended caller, draws with its own template. The TypeScript `history-view` and the `vectors/history-view/` vectors stay. Removing an exported package breaks the module's API, so the next `go/` tag is a minor bump (go/v0.28.0).

### Changed

- The provider's own receipt (`capsuleviewer.receipt.provider/v0`) no longer says the other party "has not countersigned" it (#460): in these records a countersignature is a third party re-checking a bundle, not the other party signing. `provider.own_half` now reads "This is this node's own record of its half of the exchange. It is not a joint record: the other party keeps its own." (Sherlock2's wording), and the frozen Python twin's `OWN_HALF` carries the same words. The wording pack keeps its id, so its digest changes, and with it every `go/receipt` script's and manifest's `script_sha256` and `ts/src/receipt-core.generated.ts`; no other receipt draws differently.
- The x-deal-v1 receipt reads the offer a copy carries (`extensions/x-deal-v1/book/offer`) as the offer's sent pair `{record, agent_input}`, the file `capsulectl deal offer --out` writes and the form evidencebook#1065 carries (#498). It is read only when the record's `agent_input_digest` is SHA-256 over the JCS bytes of `agent_input`, `agent_input` is an x-deal-v1 propose, and that digest is the offer the copy's sealed agreement cites; anything else there, the `{record, header, payload}` form no producer wrote included, is refused. The item, quantity and price take their source from `/agent_input/body/terms/...` of that record. The page's words are unchanged; the `deal_offer` side input stays. The change is in `receipt_core.js`, so every `go/receipt` script's and manifest's `script_sha256` and `ts/src/receipt-core.generated.ts` change.
- The x-deal-v1 receipt draws the offer's quantity and total price under its item ("Quantity: 200 · Total: 60.00 USD", #487; Steven's u561 items 2 and 5): each from the holder's own offer, wherever the page draws the item, in the offer's own currency and never converted, and only when the offer states it. A dispute step's drawer shows each statement the dispute cites as the record it names, or says it is not in this copy, where it showed a blank field with "-" (#491; PRD C16). The witness check has one name, "Witness time stamp", in the deal page's proof rows and unwitnessed line and the History card's proof rows, as in the core's check list (#494, Sherlock2 on #493); the deal page's "Not countersigned in this copy" no longer says the other party may have countersigned (the v0 pages keep the frozen Python pack's words for both lines), and the receipt page's ladder says "each record's place in the log" for its inclusion rung.
- The provider's own receipt (`capsuleviewer.receipt.provider/v0`) also draws an exchange whose record says it failed or was sent on with no response (#465; Steven's u1578 E and F, evidencebook#205). A failed record's page says "This node's record says the exchange failed: <reason>. It was not served. Any payment this node received for it is listed below.", with the reason only when the record names one of the classes payment required, refused, upstream error, timed out or dropped (never its code); a failed exchange with no payment is drawn too. A dispatched record's page says "This node's record says the request was sent on, but the host reported no response. It does not show that the exchange was served." Both label the model "Model asked for" and the time "Recorded at", and the owner's page is titled "Your record of an exchange you were asked to serve" (Sherlock2's words); the confirmed page is unchanged. A record summarising failures not sealed one by one is not drawn. `checkReceipt` now answers `checked` for such a bundle at the owner's audience, where it answered `no_module`. The model gains `effect` and `reason`. The wording pack gains the words as `provider.*` keys and keeps its id, so its digest changes, and with it every receipt script's and manifest's `script_sha256` and `ts/src/receipt-core.generated.ts`. The frozen Python twin draws the same, and the oracle golden is regenerated with the new cases.
- The provider's own receipt for a failed exchange with no payment says so and draws no Received section (#470; Sherlock2's words). Its status line ends "It was not served. This node received no payment for it.", its no-content and records lines read "It names the model. It holds no request or response text." and "The exchange is a record of its own:" with the exchange id, and the page draws no "Received in total", no "Received (0)" and no empty table. A failed exchange with a payment, a dispatched one and a confirmed one are drawn as before. The pack gains four `provider.*_unpaid` keys, so `go/receipt`'s scripts and manifests and `ts/src/receipt-core.generated.ts` change their hashes.
- A History deal page's row no longer fills RECORDED from the `deal_report` check (#384): RECORDED means checkpointed (Steven), and that check says only that each deal was read with its own report.
- The x-deal-v1 receipt says capsulectl once above the fold, in the "Is this record intact?" summary (#461, from Steven's 11-26 hand run). The other side's card, the TIME-STAMPED stamp, the outside time stamp row and "The other side's agreement" tile say what was checked; the proof panel gains a row for the other side's signed agreement as capsulectl verify reported it (a failed one makes the summary say no), and the summary names capsulectl as the source of the rows it shows when it was not given an answer for each test. "Check it yourself" keeps both verify commands. On the holder's own page, the hero names the deal's item when the page is given the holder's own sealed offer: `renderEvidenceGraph` takes `dealOffer` (the offer record, `{"x-deal-v1", "body"}`) beside capsulectl's report, and the receipt module draws its `terms.item` only when the offer's SHA-256 over its JCS bytes is the digest the copy's own sealed agreement cites. The seller is not named: no record the agreement cites seals the seller's name yet (evidencebook#1031), and a key id is never drawn as one. New words are new keys in the wording pack; `go/pageruntime` is rebuilt with `dealOffer`.
- A contract report page takes each claim's deal from its builder (evidencebook#116, subject convention v0). Before, the page read a claim's deal from its id's part before `::`. Now `renderEvidenceGraph` takes `receiptDeals`, a map from claim id to deal id, beside `receipts`, and the Go emitter takes it as `OfflineOptions.ReceiptDeals`. evidencebook's report owns the rule: a claim's deal is the subject of the records it cites, else its id's part before `::`. A claim the map leaves out gets no receipt line. A page built without the map reads the prefix, as before. The emitter refuses the map on a page that carries no receipts, and refuses a claim id or deal id that is empty or `__proto__`. It now accepts a deal id containing `::`, since a subject id may contain it. A card's rows stay one per conversation, the claim id's part before `::` (`claimsFitCard` is unchanged). `go/pageruntime` is rebuilt with it.
- The x-deal-v1 receipt (`capsuleviewer.receipt.deal/v1`), the page capsulectl draws for a deal, takes Steven's receipt design as its top surface (#382): a header naming the receipt by the holder's own sealed role ("Order receipt", "Sale receipt") with a private or shared tag and "Download proof file"; a top line with the harbour seal (Done only when the deal is settled, every term has both sides saying the same and met, and the holder's payment record is in the copy; "Didn't go as agreed" only on a final ruling of not met; no seal otherwise; Sherlock2's table and words, the seal's meaning awaiting Steven's ruling); cards for the amount (sats and msat, said as recorded: the page checks no payment proof, u203), the status and the other side's half; the RECORDED, TIME-STAMPED and COUNTERSIGNED stamps, each from its own evidence; "What happened, step by step", one row per record the copy carries, each opening to what it records; "Is this record intact?", capsulectl verify's answer per check, never the page's own; "Check it yourself" with capsulectl's command and the fingerprint to expect; "What this does not prove"; "What else is in this receipt"; and a footer. It draws only what the copy holds: the item, the seller's name and a simulated rail are not in a v1 copy, so they are left out (Sherlock2 ranked them as fields for evidencebook). The ladder of rungs, the records each term rests on, what the report rests on and the checks stay, under "For checkers: every sealed record" (L1, with a table of every sealed record) and "Technical details" (L2). One column under 720px. A shared copy, or the holder's copy shown to others, says the holder's words and shows no record time (u239). The page runtime now carries capsulectl's own result for each bundle check, its verdict, the page's `verifyCommand` and the page's own classification of each countersignature to the receipt, in the x-deal-v1 entry it adds (`withVerifierReport`); `go/pageruntime` is rebuilt with it. A payment record not settled says its status; the amount and the seal use the holder's payment only when exactly one applies.
- The receipt modules' wording pack in `go/receipt` is `capsuleviewer.receipt.wording.en/v1`, with the same words: a person's receipt page no longer names a pack called "example" (Sherlock2 on evidencebook#956, ops a3c37efc). The pack's digest changes with its id (the id is part of the pack), and `go/receipt`'s scripts and manifests and `ts/src/receipt-core.generated.ts` change their hashes with it. The frozen Python twin's pack takes the same id with its own 0.25.0 words (#439), so its `static/receipt_*.js` scripts, `receipt_slot/manifest-*.json` and the oracle golden change their hashes with it; the parity tests read its pages with the current pack's digest. Pages written before keep their own scripts and pack, and still open.

### Added

- The History view is a presentation module over the `x-standard-history/v0` bundle (#478; the receipt view-model note's section 7 row 8): `historyViewModule` (`capsuleviewer.history-view/v0`, the same `requires` and `forbids` as the Python module-slot History card) reads the verified bundle itself, so no caller shapes a `history-view/v0` object for it. Its `buildModel` (`buildHistoryViewModel`) reads the card with the Python module's rules, ported to `ts/src/standard-history-card.ts` (`readStandardHistory`, `checkCard`: AAC's SH 4 to 6, 11 and 12, held to the Python module and to AAC's /1, /3 and /4 vectors by a parity test), then checks the card's signature, the snapshot's witness and the card statements' registration under the reader's own list, in the Python module's order. The model is plain JSON with every value as `{value, src}` (`src` a pointer into the root record or its disclosed card, a pointer into the bundle, or a check this page ran), the shape of the receipt view model, and `historyViewModelJson` gives the JSON a page writer saves beside the page (PRD v1.3 section 3, H3). `render` draws the History view's card anatomy into the host's regions: L0 the counts and the holder's rows, L1 who signed it and what this does not prove, L2 the card's own check list. A card whose signature does not check, that fails its check, or whose block can't be read draws no counts. The module is exported from the package and the browser runtime (`EvidenceGraph.historyViewModule`) and is not registered by default: it reads the same bundles as the module-slot `capsuleviewer.standard-history/v0`, so a page registers one of them. `historyViewHtml` and `renderHistoryView` over a `history-view/v0` object are unchanged. The History wording pack gains the module page's lines as `card.module.*` keys and nameless variants of the lines that name the holder (no sealed record names one, evidencebook#1031), keeping its id, so its digest changes. Its manifest pins the stylesheet it inserts (`executable.style_sha256`), which a page that registers it adds to its `style-src`.
- The History view draws a card page (#384, `docs/design/history-view.md` section 11): a deal page that carries its signed card bundle (`machine`: the bundle's canonical JSON and capsulectl verify's answer, bound by its `bundle_digest`) is drawn from that bundle in the x-deal-v1 receipt's look, as "Your History" (the holder's own copy, one row per deal entry, newest first, with the stamp row, the harbour seal on a deal ruled not met, and a link to its receipt) or as "<name>'s History" (a card someone was sent: counts only). It offers the bundle's exact bytes as "Download card" with the `capsulectl verify --bundle` line, and a scripted page shows times in the reader's zone. New optional `history-view/v0` members: `machine`, `deals`, `sample`. A static attribute may now hold a validated file name, time or percent-encoded download (no `<`, `>`, `"`; `&` written `&amp;`).
- A Mesh provider's own receipt, `capsuleviewer.receipt.provider/v0`, is in `go/receipt` (`receipt.Provider`, `receipt_provider.js`, `manifest-provider.json`) and the npm `./receipt` export (`RECEIPT_KINDS` gains `provider`) (#390). It is the frozen Python module's page, words unchanged: the node's own record of an exchange it served and the payments it received, the model, each amount with its unit and the time served in UTC. `checkReceipt` now answers `checked` with that module for a provider's receipt bundle at the owner's audience, where it answered `no_module`; at any other audience it is still `no_module`. The wording pack gains the page's words as `provider.*` keys and keeps its id, so its digest changes, and with it every receipt script's and manifest's `script_sha256` and `ts/src/receipt-core.generated.ts`; no other receipt draws differently.
- The x-deal-v1 receipt fills COUNTERSIGNED from its own check of a countersigned copy the page carries (#456, evidencebook#1015): `renderEvidenceGraph` takes `countersignedCopy: {bundle, countersigners}` beside capsulectl's report. On a copy capsulectl passed, the page verifies that bundle, classifies its countersignatures with AAC's classifier over its own digest under the rows given (a key either bundle declares as its producer's is the holder's own), and checks that its records 1 to k carry the capsule ids of the shown copy's records 1 to k. Only then does the stamp read "Countersigned by <name> at <time>, through record <k> of <n>." (Sherlock2's line, from u523 and u638), followed by "Its directory entry does not list it as independent of the parties." unless the signer's row lists both parties' keys (the holder's producer key and the counterparty key its sealed agreement names) in `independent_of` (u649, Sherlock2 on #457); otherwise it reads as without the copy. The runtime carries the result to the receipt as `countersigned_copy` in the x-deal-v1 entry it adds; `go/pageruntime` is rebuilt with it.
- `go/receipt` returns each receipt module's stylesheets: `Styles(kind)` gives copies of the kit stylesheet, the receipt's dark overrides and the receipt's own rules, in the order of the manifest's `style_sha256`, each with the SHA-256 the manifest pins at that index (#383). A page builder that loads modules from files, such as `capsulectl presentation build`, needs these beside `Module`'s script (evidencebook#869). `go generate` writes byte-identical copies of `kit.css` and `kit-dark.css` into `go/receipt` from `src/capsule_viewer/static`, which stays the one source.
- A page or the receipt API can carry capsulectl's own verify report for an x-deal-v0 copy too (#383, CV3b), bringing the two deal-view lines only capsulectl can check: the holder's own book's witness time (u219) and the countersign rung it resolved (line 9 of Sherlock2's ruling on the deal-view lines). The report is read only when it is this bundle's (format, `bundle_digest`, record identities) and has exactly one `x-deal-v0` entry, in any report form (a Mesh copy seals its report in the log). Its field contract and fixtures are in `tests/testdata/deal-v0-report/` (README):
  - `witnessed` (`{status, witness, at}`, as for x-deal-v1): drawn only on the holder's own keep copy drawn for the holder, in the u219 words, in place of the header's witness notice; never on a shared copy or a page or report shown to others.
  - `countersign` (`{directory, countersignatures_sha256, entries}`, each entry capsule-cli's `CountersignatureReport`): bound to the copy by the SHA-256 of the JCS of its `countersignatures` array, one entry each with its signer's key id, in order. Each countersignature gets its own line in capsulectl's voice, naming the directory: a resolved signer and its results, not independent for the producer's own key, an unknown signer by its key, or a type capsulectl does not check. An unbound member, or one with any malformed member, is ignored, and the page keeps its own countersign line.
  - A failing `x-deal-v0` entry refuses the copy with "Didn't verify: capsulectl deal verify reported that this deal's records did not pass."; a bound entry in state `invalid` with "Didn't verify: capsulectl deal verify reported a countersignature on this file that does not verify." A verdict other than VALID (or INCOMPLETE only as a producer selection) refuses it as for x-deal-v1.
  - The page's own check of a standalone report (#397) stays the page's: the receipt module receives capsulectl's members in an `x-deal-v0` entry marked `reported_by: "capsulectl"`, with no status. `verifierReportReading` is now async (it hashes the countersignatures). `go/pageruntime` is rebuilt with it.
- The x-deal-v0 seller copy draws the settlement line too, with its proof checked as on the buyer receipt (in the page and in the npm `./receipt` export), and its own payment lines follow it (#383): with a settled leg, the headline's payment no longer says "Not recorded in this copy" but follows the line's state (for example "Settled on Lightning; this page checked its proof against its invoice" or "Recorded as settled on Lightning; this copy does not show its proof", in the settlement line's words), the Payment section says the copy carries a payment record, and the legs table says the payment leg is recorded. With no settled leg they read as before.
- An x-deal-v0 receipt (the buyer receipt and the seller copy) names its deal after its title ("Deal report · deal-…", from the sealed report's `deal_id`; none when the report names none, as a Mesh payer's does), and an adjudicator's copy names the referee its sealed report states, saying the page does not check that the other side named the same one, as capsulectl's deal view did (#383, line 8). No fixture's adjudicator copy seals a referee yet.
- An x-deal-v0 receipt (the buyer receipt and the seller copy) shows its sealed report's authority blocks in its detail, as capsulectl's deal view did (#383, line 5): for each act, the layers it relied on in the report's order, each with its time and step, and an act they did not cover flagged. They are the holder's computation, shown as sealed text that the page says it does not check. capsulectl writes them on the holder's own copy of a deal sealed in typed records only, so among the fixtures only the seller's own copies show them.
- An x-deal-v0 receipt (the buyer receipt and the seller copy) says whether each act came after the holder's yes, recomputed in the page from the order of the copy's deal log as capsulectl's deal view recomputed it (#383, line 4): an act's approval must proceed and come before it, answering its check's verdict first; standing intent approves only a passing verdict; on typed records an evaluation must say DO, or the user's own approval answer an ASK; and the check must be about that act. The line says passed, failed (naming the act, by its sealed line or its action), missing (an approval's record withheld) or not checked (a step withheld, or steps with no place in a book's log, as in every fixture but the main-standalone copies), then how each act was approved, as recorded. Another's copy, or a page for others, names the holder instead of "your".
- An x-deal-v0 receipt (the buyer receipt and the seller copy) names who the deal was with and quotes their words accepting the offer, when its sealed report opens them, as capsulectl's deal view did (#383, line 3 of Sherlock2's ruling on the deal-view lines). The page recomputes each itself, with no value from capsulectl's page: a name, site, phone or email against the keyed fingerprint its step sealed (HMAC-SHA256 over the value normalized as evidencebook's `dealprofile` normalizes it), the words against the acceptance's sealed commitment. Only what recomputes is shown; anything else is said not to be shown. A site's registrable domain is matched without the public suffix list (any suffix of two or more labels), and a site name in another script or in punycode reads as not checked, since the page does not follow IDNA. The line is drawn whenever the copy opens them; capsulectl's counterparty copies carry neither (u499, enforced where capsulectl writes the copy), and draw none.
- An x-deal-v0 buyer receipt says how its payment settled, a line capsulectl's own deal view drew and the viewer now draws instead (#383, Sherlock2's ruling on the deal-view lines). From the copy's settled payee-observed legs: on Lightning, the page checks each leg's proof against its invoice (`paymentPreimageCheck`) and says only what it checked: "settled" in the page's own voice only when it checked every proof ("this page checked its proof against its invoice"); otherwise "recorded as settled" with what the page could not check (the proof did not match, is sealed and can't be checked here, is not in this copy, or is carried for only some payments so none was checked), or "the payee's wallet reported it final" when no leg carries a proof (u203, u94; Sherlock2's wording); the npm `./receipt` export checks the proof too; x402 and other rails are "recorded as settled" with what the page does not check. With no leg, an action naming a rail says no settlement record is in the file; the simulated rail draws nothing, since test money is said once at the top. The exchange's size follows ruling u94: one band for the exchange, never per leg, and none for a zero or absent amount. The seller copy draws it too (see below); the two-sided receipt does not.
- A page or the receipt API can carry capsulectl's own verify report for an x-deal-v1 copy, so its receipt draws (#405 route 1). A page cannot run the x-deal-v1 report rule itself. With `verifierReport` (the output of `capsulectl deal verify --bundle`, `capsule-cli-result/v1`) given to `renderEvidenceGraph`, `checkReceipt` or `renderReceipt`, the report is read only when it is this bundle's: its format, its `bundle_digest` and its record identities, as the Python twin checks them.
  - When it passed, the v1 receipt draws, and its line says so in `summary.standalone`'s words: "capsulectl verify reported its signature check as: pass. This page did not check the signature itself."
  - When it failed, the copy is refused (Sherlock2):
    - when its x-deal-v1 entry did not pass: "Didn't verify: capsulectl deal verify reported that the deal report carried outside the log did not pass.";
    - when the entry passed but the verdict is not VALID: "Didn't verify: capsulectl deal verify reported this bundle as <verdict>.", never that the report failed. A producer selection (INCOMPLETE only because the interval coverage is withheld as `selection_not_checkable`) is not refused: its receipt draws, as the Python twin reads it.
  - A missing report, or another bundle's, keeps the can't-check line (#407). A report is read only for a bundle that is an x-deal-v1 copy with a standalone report. Capsulectl's passing entry reaches the receipt module only, never the page's own checks or extension rows.
- An x-deal-v1 receipt drawn from capsulectl's report says when the copy carries the other party's half and capsulectl reported it verified (`counterparty_half` in its x-deal-v1 entry, evidencebook#886): "Signed by both sides: this copy carries the other party's signed agreement, recorded in their own book. capsulectl verify reported it as verified; this page did not check it itself. It covers their agreement only, not anything after it." On such a copy the countersign line no longer reads as unsigned: "No countersignature in this copy (a separate signature over the whole copy). The other party's own signed agreement is the line above." A half with any other status, or none reported, draws no line, and the countersign line is unchanged.

### Fixed

- The banner frame check after a module renders no longer misses what the module draws on its next frame when a busy page draws that frame more than 100 ms late (#500, #492). The check waited for the first of the next frame and a 100 ms timer; now a shown page waits for its next frame however late it comes, and the timer stands in only while the page is hidden. A page shown again before that timer fires waits for its frame after all. `go/pageruntime` is rebuilt with it.

- A downgraded x-deal-v0 copy, whose `x-deal-v0` block names no sealed report and carries the report's text inline (a page from before reports were sealed, or a hand-edited one), no longer draws as a plain page of records with nothing saying a receipt was left out (#452). The buyer receipt and seller copy modules draw two lines in its place, in one block marked `data-cannot-check-reason="downgraded"`: "⚠️ The receipt's text is not shown: this copy names no sealed report, so its text could not be checked." and "`capsulectl deal verify --bundle <file>` reports this copy as INVALID (sealed_report_not_named)." Nothing from the inline text is shown. The npm `./receipt` export returns `{kind: "cannot_check", reason: "downgraded"}` for it, with both lines in `receiptPageLines` and "receipt text not checked" as its row label. The wording pack gains the three keys, so `go/receipt`'s scripts and manifests and `ts/src/receipt-core.generated.ts` change their hashes.
- The receipt's can't-check lines that name a command (the downgraded copy's verdict line and the x-deal-v1 "To check it, run ..." pointer) no longer show the wording's Markdown backticks as characters (#454). The receipt modules draw the command as inline code (`<code class="cv-mono">`) in the same line, words unchanged, and the npm `./receipt` export's `receiptPageLines` returns the same words without the backticks, since its callers draw them as text. `go/receipt`'s scripts and manifests and `ts/src/receipt-core.generated.ts` change their hashes.
- The x-deal-v1 receipt page, as Steven's ARD hand run of 2026-11-25 read it (#424, #429, #430, #431, #432; words by Sherlock2 where she gave them):
  - Terms are named in words, "Payment as agreed", "Delivery" and "Item as described", not by id (#429). The id stays on the element (`data-row-id`, `title`); a term id the wording pack does not word is shown as it is. The viewer's names are a stand-in until a deal terms pack carries term text; then the pack's name wins (Sherlock2). A side or a term name in a table breaks between words, never inside one ("buye / r"): `go/receipt/receipt.css`, the receipt's own rules, scoped to a receipt, which the receipt modules insert as a third stylesheet. Each receipt module's `style_sha256` gains a third pin, for `receipt.css`, and its script pin changes; `kit.css`, `kit-dark.css`, their pins and the Python receipt modules do not change.
  - "Where it stands" on a started deal that is not settled also says where its terms stand, as the rows give them: "Started · Terms: Both say the same so far (2 of 2)", so it no longer reads "Started" beside two terms met (#430). It counts the statuses shown, beside the deal-level line (`data-deal-terms`, outside `data-deal-state`): it is not a deal state and claims no close.
  - The table of the records each term's status rests on says each time in the reader's own zone, as the header does, instead of raw UTC (#431). Only the holder's own page shows a record's time (u239, below).
  - Where no payment record is among the records the terms rest on, one line says why, of those records together: they are the sides' own statements, statements and other deal records, or other deal records, or no term rests on any record yet (#432).
  - "Time from a named witness" on the holder's own page says "yes, as your report states it", not a bare "yes", so the page never asserts a witness it did not check (#424). A record's time and named-witness flag are the holder's own report's, so a counterparty's or adjudicator's copy, or the holder's copy carried in a page or report for others, lists the records each term rests on with no record time and no named-witness column (Sherlock2, u239; the producer side is evidencebook#963).
- A receipt's "Deal" line words `service` and `rental` as "Service" and "Rental" (#391, Sherlock2), so a Mesh exchange reads "Deal: Service" instead of the raw value. These are the two `deal_type` values the x-deal profile allows that the wording pack did not word.
- A receipt follows its page's colour scheme (#391). On a page that declares a dark scheme (`color-scheme: light dark` in dark mode, as the Mesh saved page does), the receipt is drawn dark instead of as a white block. A page that declares none, such as the emitter's shell and the report pages, keeps a light receipt. The dark colours are `tokens/tokens.json`'s new `kit-dark`, generated into `kit-dark.css`, which the receipt modules insert as a second stylesheet that applies inside a receipt only. A browser without CSS `light-dark()` keeps the light colours. Each receipt module's `style_sha256` gains a second pin, for `kit-dark.css`, and its script pin changes; its `kit.css` pin, `kit.css` itself, the kit's other modules and the Python receipt modules do not change.
- An x-deal-v1 receipt shows its times in the reader's own zone, as the page is viewed. The data keeps UTC (#423, Sherlock2):
  - "As the holder computed it at …", due times, the contest window's end and payment times are local, with the zone;
  - a deadline (due, window end) says its UTC time beside the local one, for example "Dec 2, 2026, 12:56 PM CST (18:56 UTC)";
  - a value that is not a full UTC timestamp is shown as stored.
- On the holder's own x-deal-v1 page, when capsulectl verify reported the book's witness time verified, the receipt says it in one line: "Time-stamped by <witness> at <local time> (<UTC time>), as capsulectl verify reported on your own book. This file carries no witness receipt, so this page did not check it itself." The page's header line "This file carries no witness receipt, so this page could not check a time-stamp itself." is left out on that page only, so a reader who stops at the header no longer takes it as "not stamped" (#424, Sherlock2). Shared copies, and failed, withheld or not-reported pages, keep the header line.
- An x-deal-v1 keep page says your own book's witness time as capsulectl reported it, and only as reported (Sherlock2, u219); a shared copy, or a receipt shown as a shared page or report, never does. `capsulectl deal report --html --witness-directory W` runs verify with the stamp proof beside the copy, and the page carries only verify's `witnessed` (evidencebook#935). The receipt's witness line then reads one of:
  - "Time-stamped by <witness> at <time>, as capsulectl verify reported on your own book. This page did not check it itself.";
  - "capsulectl verify reported that your own book's witness time-stamp did not verify, so no time-stamp is shown. This page did not check it itself.";
  - "capsulectl verify found no time-stamp for your own book from the witnesses it was given. That does not mean there is none. This page did not check it itself."
  With nothing reported, the line is unchanged.
- Every x-deal-v1 page this runtime draws (`renderEvidenceGraph` and the receipt API), keep and shared, says "This file carries no witness receipt, so this page could not check a time-stamp itself." in place of "No witness this verifier trusts has vouched for this log…", which invited a reader to take the holder's book as never witnessed. No x-deal-v1 copy carries witness evidence (u219). Other profiles' pages are unchanged.
- On a receipt page refused because of capsulectl's report (#417), capsulectl's line sits under its own heading, "Reported by capsulectl verify". It is no longer under "Failed on this page", which now names only failures the page found itself and is left out when capsulectl is the only reason. The folded summary no longer counts capsulectl's reading as "a check on this page failed" (Sherlock2: a heading names only what the page itself checked).
- A receipt page (the receipt modules in its registry, as go/emitter's module slot puts them) refuses a deal copy whose standalone report fails the page's own check, as a report and the receipt API already do since 0.27.2 (#412, Sherlock2). Before, it drew the copy under "✓ Unchanged since it was sealed" with the built-in fallback page, because the bundle's own checks pass. Now it gets agent-action-capsule's refused banner ("✗ This bundle did not verify: do not rely on it"), no module and no fallback page. Its records and payloads are not shown, and its banner reads as invalid, as for any bundle that did not verify. "Failed on this page" names each condition that failed, for example "Didn't verify: the deal report carried outside the log was not signed by the deal's last step."; the others are "does not match its Capsule", "was not made at this deal's checkpoint", "is not a report of this deal", and "this deal's log has more than one report record, so the page can't tell which report counts". The bundle checks that passed stay beside them. `dealStandaloneReportFailures` gives those conditions, and the report path and the receipt API use the same module.

## ts 0.27.2 and go 0.27.2 (2026-11-25)

Both state viewer 0.27.2: `ts/v0.27.2`, then `go/v0.27.2` on the commit that ships its page runtime. A standalone report the page checked itself says so, and a failing one reads as not verified (#411); an x-deal-v1 receipt a page cannot check says so and how to check it (#407); the History card fixes from the ARD hand run (#403); a test that waited a fixed delay (#409). evidencebook#880's settlement report takes this release.

### Fixed

- A deal copy whose standalone report this page checked itself (#398, #410) no longer says "capsulectl verify reported its signature check as: pass. This page did not check the signature itself." It says what the page checked: "This report's text is carried in the file outside the log. This page checked it itself: signed by the deal's last step, matching its Capsule, and made at this deal's checkpoint." (`summary.standalone.here`; Sherlock2). A copy drawn from capsulectl's report keeps `summary.standalone`. A copy whose standalone report fails the page's check now reads as a receipt that did not pass its checks: `did_not_verify` from `checkReceipt`/`renderReceipt`, and "This receipt did not pass its checks" in a report. Before, it read as having no module, as if it were not there (Sherlock2). An emitted receipt page's own top level still draws such a copy as a verified bundle; that predates #398 and is #412.
- The History card no longer repeats a card-level fact on every row, and no longer names a label its rows may not carry (Sherlock2, from the ARD hand run). A deal row draws its RECORDED stamp only when the deal report check passed. When the check did not run, the rows carry no stamp, and "How this was checked" says "Not checked here" once for the card. A deal page that does not list the check is read as not having run it, so that line is never missing. A failed check already drew no rows. "What this does not show" now reads "Each deal's outcome here is what this side recorded, not a confirmed outcome." (`callout.deals`; `callout.deals.picked` likewise), which holds whatever the rows' outcome labels are. A card titled with its holder's name ("History · {name}") names the holder there too: "what {name} recorded" (`callout.deals.named`). A failed card draws no callout. A picked card's summary line says "this side's record, not confirmed outcomes" in place of "steps recorded, not outcomes" (`hero.deals.picked.*`). The Go twin (`go/historyview`) changes the same way.
- A page that carries an x-deal-v1 receipt says it can't check it, instead of "This page has no viewer for this kind of receipt" (a report) or nothing at all (a receipt page). A v1 copy's report passes only under its profile's own rule (evidencebook `xdealv1.VerifyReportBundle`), which no page runs yet (#405 has the measured route). So on a page whose verifier reports no check of that report, the v1 module draws no receipt, only Sherlock2's line: "This page can't check this receipt, so it shows nothing from it and no verdict. To check it, run `capsulectl deal verify --bundle <file>` on the receipt file. It needs the capsulectl-deal plugin." (`row.cannot_check.report_rule`, `row.cannot_check.report_rule_pointer`). Its row label is "can't be checked here". A report draws the line in the receipt's panel. `checkReceipt` and `renderReceipt` give `{kind: "cannot_check", reason: "report_rule"}`; `renderReceipt` then draws nothing, as for any result that is not `checked`, and `receiptPageLines` carries the line, so a saved receipt page says it once. A v1 copy that does not verify still says so, and a kind with no module still has none. Given a verifier's report (capsulectl's), the v1 receipt is drawn as before.

The four receipt scripts change, so each receipt manifest's `script_sha256` changes, and the wording pack gains three keys. A consumer that pins the receipt modules takes the new manifests.

## ts 0.27.1 and go 0.27.1 (2026-11-25)

Both state viewer 0.27.1: `ts/v0.27.1`, then `go/v0.27.1` on the commit that ships its page runtime. The page's check of a deal copy's standalone report, which evidencebook#880's settlement report needs to draw capsulectl-deal's own receipts: #398.

### Fixed

- A receipt page draws capsulectl-deal's own receipts again (#397). Their report rides standalone in `x-deal-report/v0`, which the page's verifier does not interpret, so every receipt module declined them ("This page has no viewer for this kind of receipt"; `checkReceipt` gave `no_module`). The page's runtime now checks that report as `capsulectl deal verify --bundle` does for x-deal-v0 (evidencebook `standaloneReportEntry`): the record is the pointer's deal report; it is signed by the deal's last step's key; its payload is the one its Capsule commits; it is this deal's report for a copy audience; it binds this bundle's checkpoint and its time; and no report record is beside it. The receipt module reads the report only when that check passes. The check is the runtime's `dealStandaloneReport`, which the npm `./receipt` export also uses. An x-deal-v1 copy gets no answer until the profile's own report rule is checked here, so its receipt still declines. A composed receipt whose carried copies keep their report standalone also still declines: their reports are not asked about yet (#401).

The four receipt scripts change, so each receipt manifest's `script_sha256` changes. A consumer that pins the receipt modules takes the new manifests.

## ts 0.27.0 and go 0.27.0 (2026-11-25)

Both state viewer 0.27.0: `ts/v0.27.0`, then `go/v0.27.0` on the commit that ships its page runtime. The receipt carrier the Mesh plugin's saved receipt page needs (Mesh-LLM/capsules-plugin#378, Sherlock2): #396.

### Added

- A third receipt carrier, `"page"`, for a receipt page saved for anyone to check, such as a Mesh node's saved receipt page (#395, Sherlock2). `renderReceipt(…, { carrier: "page" })` draws the report's shared copy: no PRIVATE banner, no "you", and no prompts for the owner's agent. Two lines differ from the report's. The banner reads "This node's own record of this exchange, saved as a page for anyone to check. It is not the other side's copy." (`banner.page.text`), and the owner's half reads "This node's side · in its book" (`sides.ours.page`). The label stays "Shared copy".
- `receiptPageLines(result, { carrier: "page" })`: on a page for anyone, one side's own receipt is labeled "Receipt: this node's receipt only" (`row.one_sided.page`), not "your receipt only".

The four receipt scripts change, so each receipt manifest's `script_sha256` changes, and the wording pack gains three keys. A consumer that pins the receipt modules takes the new manifests.

## ts 0.26.1 and go 0.26.1 (2026-11-25)

Both state viewer 0.26.1: `ts/v0.26.1`, then `go/v0.26.1` on the commit that ships its page runtime. The receipt fixes Sherlock2 set as a condition on the Mesh plugin release counted toward #383 (#391): #392.
The four receipt scripts change, so each receipt manifest's `script_sha256` changes, and the wording pack gains `verify.tested_here`: a consumer that pins the receipt modules takes the new manifests.

### Fixed

- The receipt's top line no longer says the page "did not re-check anything itself" when the page's own verifier (agent-action-capsule in the browser) ran the checks. It reads "Checked in this browser by {verifier}: {checks}." (new key `verify.tested_here`). An outside verifier's report, such as capsulectl's, keeps "did not re-check anything itself" (#391, Sherlock2).
- A receipt page whose own check cannot run in this browser (no Ed25519, so no strict result) draws no receipt. It shows only "this browser can't check the receipt. Open the bundle in the offline viewer (capsule-viewer) to check it; this page shows no verdict for it." (`row.cannot_check`, `row.cannot_check_pointer`; #392, Sherlock2).
- The buyer's receipt has no Amount card when no signed field carries an amount, so "not present" never sits beside a paid deal that records its payment only in the producer's words, such as a Mesh node's (#391, Sherlock2). A copy whose acted step seals an amount keeps the card. The seller's receipt is unchanged.

## ts 0.26.0 and go 0.26.0 (2026-11-24)

Both state viewer 0.26.0: `ts/v0.26.0`, then `go/v0.26.0` on the commit that ships its page runtime. capsule-viewer becomes the one receipt renderer (#383): #385, #386, #387.

### Added

- Go: package `receipt` (`go/receipt`), the receipt modules for Go page builders (#383): `capsuleviewer.receipt.unilateral/v0`, `.seller/v0`, `.bilateral/v0` and `.deal/v1` as module-slot scripts, each with the manifest that pins it, through `receipt.Module(kind)` (a `go/emitter` module) and `receipt.ID(kind)`. The scripts started as the ones 0.25.0 ships; Changed below says what differs. The receipt source `receipt_core.js` and its writer now live in `go/receipt` (`go generate`); the Python package's copies stay frozen at 0.25.0.

- npm: export `@action-state-group/capsule-viewer/receipt` (#383), the same receipt modules for a page that bundles them itself: `receiptModules()` (the four modules with go/receipt's manifests), `checkReceipt(bundle)` and `renderReceipt(bundle, host, { audience, depth, carrier })`, which verify with agent-action-capsule's runtime and draw only a verified receipt, `receiptLabel(result)`, an exchanges row's one-line label, and `receiptPageLines(result)`, the lines a saved receipt page shows above it, both in the receipt modules' words (the owner's own row and page, not for a report; new pack keys `row.both`, `row.one_sided`, `row.none`, `row.cannot_check`, `row.did_not_verify`, `row.cannot_check_pointer`, `row.page.receipt`, `row.page.records_tied`). A checked result carries the runtime's banner line and how many of its records are tied to a signed checkpoint; a two-sided receipt whose composition or a carried copy failed did not verify, as does one whose banner failed. `go generate` in go/receipt writes its source, `ts/src/receipt-core.generated.ts`, from the same receipt script.

### Changed

- A deal receipt carried in a report opens with capsule-viewer's own receipt modules (#383): the page runtime's receipt list adds `capsuleviewer.receipt.unilateral/v0`, `.seller/v0`, `.bilateral/v0` and `.deal/v1` beside evidencebook's deal view, which stays until evidencebook's pages move. The runtime marks a carried receipt's panel `data-receipt-carrier="report"`, and the owner's own copy there carries the badge "Shared copy" and the line "The report owner's own record of this deal, included in this report because their "Receipts in the settlement report" setting is on. It is not the counterparty's copy." in place of the PRIVATE banner (Sherlock2's ruling; wording keys `banner.shared.label` and `banner.shared.text`). In a report the page's own words never say "you" or "your": each such key has a `<key>.report` form in the pack ("the owner", "the owner's", "the buyer" on a counterparty's lines), the owner's half of a two-sided receipt reads "The report owner's side · in their book" (`sides.ours.shared`), "Your receipt only" takes its existing `.shared` form, and the prompts for the owner's own agent ("Tell your agent:") are left out. Words the producer sealed are shown as recorded. Standing alone, every copy keeps its lines, its PRIVATE banner and its prompts. Each receipt manifest also lists `"*"`, which matches every audience, including the one a report opens a receipt for; so `presentation build` at its default audience resolves a receipt too.
- The receipt modules accept a producer-selected bundle (interval coverage withheld as `selection_not_checkable`, as a Mesh node's receipt is) on its other checks, as agent-action-capsule's page verdict does; before, the page verified such a receipt and the module declined it.

## ts 0.25.0 and go 0.25.0 (2026-11-24)

Both state viewer 0.25.0: `ts/v0.25.0`, then `go/v0.25.0` on the commit that ships its page runtime.

### Changed

- The receipt page's presentation rules R1 to R8 (#374, #373): the top line states the verifier's outcome with the checks it ran, test money is said once, sealed tokens read as words, one "Problems spotted" section, and layout fixes (the "Step" table header no longer breaks). `kit.css` changed, so every kit module's `style_sha256` pin moves; consumers that pin a module script or the three ledger page goldens see new pins.
- The words "all" and the per-check form of the verification line are wording-pack keys, `verify.checks_all` and `verify.check_one`, in both twins (#377, #375). The words on the page do not change.

## ts 0.24.0 and go 0.24.0 (2026-11-24)

Both state viewer 0.24.0: `ts/v0.24.0`, then `go/v0.24.0` on the commit that ships its page runtime.

### Added

- The History view's `witness` check takes optional `values` `{ n, at }` when its status is `not_run` (#368; capsules-plugin#358, Sherlock2's rulings): `n` is the 1-based place of the checkpoint row the witness has not registered yet and `at` that row's own `cut_at`. The "How this was checked" line then reads "Not checked here: A witness time-stamped these records. Checkpoint {n} (cut {at}) is not registered with the witness yet.", so the line and the chip's "Time-stamped: N-1 of N" name the same checkpoint. The view refuses `values` unless the page is a checkpoint page, `n` is one of its rows, that row's time-stamp slot has not passed and `at` is its cut time; `values` on any other check, or on a witness check that passed or failed, is still refused. The TypeScript `values` type is now `{ n: number; at: string }`; an empty `values` object on that check still means no values. New wording key `check.line.unregistered` (Go and TypeScript packs), the whole line, so a language pack or overlay sets its own sentence break.

## ts 0.23.1 and go 0.23.1 (2026-11-23)

Both state viewer 0.23.1: `ts/v0.23.1`, then `go/v0.23.1` on the commit that ships its page runtime.

### Fixed

- `readerCadenceWitness` reads `parent-log-witness/v1` (Evidence Bundle -03), so the deal page's witness stamp line reads "recorded by <witness> at <time>" for a witnessed v1 bundle instead of "not checked" (#362; evidencebook#826, Sherlock2's ruling on capsule-cli#428). It reads the block as agent-action-capsule's `verifyParentLogWitness` does: the log member is `parent`, a block that is present is the claim (no `state`), coverage is `earlier` when that member is present and never a stated `extent`, and a path holds 0 to 32 lowercase hashes with `index` below `2**path.length`. A v1 block wins over a v0 chain beside it, and a block that is not an object fails as `parent_witness_malformed`. The v0 names still work, the result type and the page's wording are unchanged.

## ts 0.23.0 and go 0.23.0 (2026-11-23)

Both state viewer 0.23.0: `ts/v0.23.0`, then `go/v0.23.0` on the commit that ships its page runtime.

### Added

- A deal with no receipt yet reads "No receipt: this deal had not closed when this page was built." on a contract report page (#358, Sherlock2's what: keep the deal in the Result, never "never closed"). The page's `receipts` setting takes `{ "state": "not-closed" }` for such a deal (`DealReceiptEntry`, `ReceiptNotClosed`), and the Go emitter takes `OfflineOptions.ReceiptsNotClosed`, apart from `null` (the holder's policy keeps the receipt off) and a missing deal (still "Receipt not carried with this page", a page built wrong). An object entry the page does not know reads as not carried. The Go option reaches a page only from the release that refreshes the embedded page runtime. The evidencebook builder's matching `--receipts` value is a separate task.

## ts 0.22.0 and go 0.22.0 (2026-11-23)

Both state viewer 0.22.0: `ts/v0.22.0`, then `go/v0.22.0` on the commit that ships its page runtime.

### Added

- A contract report whose claims are deals opens the 9b receipt module from each deal line (#228, capsules-plugin#96 button 2, Steven's ruling that current strength counts): the page's new `receipts` setting (a deal id to that deal's receipt bundle as the node served it, or `null` for a receipt the holder's disclosure policy keeps off the page, which says so apart from one not carried) gives each claim of a carried deal an "Open receipt" control that draws the receipt under the claim with the receipt module the page carries, and says "Receipt not carried with this page" for a deal whose receipt is missing. A receipt that is not JSON says it could not be read, one that does not pass its checks says so, and a verified one no receipt module takes says the page has no viewer for that kind of receipt; the page pairs a claim with a receipt by the deal id key alone and trusts the builder's filing. The generic pack gains `generic.receipt.*` words (locked), so its `wording_sha256` changes. The Go emitter takes it as `OfflineOptions.Receipts` (deal id to receipt JSON text) and `OfflineOptions.ReceiptsWithheld` (deal ids sent as `null`), and refuses a receipt that is not JSON, a deal id that is empty, `__proto__` or contains `::`, and a deal both carried and withheld.

### Fixed

- The generic contract-report view's stylesheet is listed in the offline page's content security policy (`runtime-style-hashes.txt`, `CORE_RUNTIME_STYLES`); it was inserted at render time but not listed, so a browser blocked it.
- A report page's "How this page was checked" link opens its own verification section when another render sits inside it.

## ts 0.21.0 and go 0.21.0 (2026-11-22)

Both state viewer 0.21.0: `ts/v0.21.0`, then `go/v0.21.0` on the commit that ships its page runtime.

### Added

- The EU AI Act card reads the renamed template `eu-ai-act-obligations-report/v2` (#349, evidencebook-skills#201, Steven's ruling of 2026-11-23: drop severity and retrain advice, keep the report layout): the same grouped obligation layout, with each finding `{id, observed, owner_due}` drawn as what was observed and its owner, no severity pill and no advice line (a `severity` or `recommendation` a producer still writes on a v2 finding is not read). A report sealed with `eu-ai-act-compliance/v1` reads and draws unchanged. The card is drawn through `contract-report/v1`, which the pack's compiler writes beside the template block; a v2 block with no `contract-report/v1` is drawn by the generic Result page. The v2 row on the verification page reads as interpreted by the card (the v1 row only when no v2 block is accepted). The page's basis footnote for a v2 report names the producer's finding ids, what each finding observed, its owner and due date instead of severities and recommendations (two new locked entries in the EU AI Act wording pack, so its digest and the four EU goldens' printed digest change). The card reads the v2 block first, then the v1 block; each key's own reader decides whether that block is engaged. No built-in manifest, Go, Python or vector change.

## ts 0.20.0 and go 0.20.0 (2026-11-22)

Both state viewer 0.20.0: `ts/v0.20.0`, then `go/v0.20.0` on the commit that ships its page runtime.

### Added

- The contract-report module shows a claim's `reason` beside its verdict and grade (agent-action-capsule `spec/evidence-result-v0.md` section 4.4, AAC#658, @action-state-group/agent-action-capsule 0.16.0; #344, the sentences adapted from Sherlock2's wording on evidencebook-skills#207): the pack's sentence for the token under the new key `row.<requirement_ref>.reason.<code>` (`spec/contract-report-module-v1.md` sections 2 and 3), else the core's own words for the four registered tokens, else the raw token (an unregistered token is always raw), labelled as the producer's statement; a `finding` token in the warning tone, a `setting` or an unregistered token neutrally; a not-yet-in-force claim's reason under its readiness label; a count in the row's summary; nothing on a claim that failed verification. The pack's key applies only to a Result citing one contract; the reason itself shows on any Result. The Outcomes and EU cards draw no claim row and show no reason. It is display-only: no verdict, grade, tally, bucket or count changes, and it reads no `x-` member. The generic pack gains `generic.reason.*` words, so its `wording_sha256` changes; the example pack carries the four registered tokens' sentences. The ts package now pins agent-action-capsule 0.16.0.

- The History card page shows a card statement's Receipt and the `card_registered` result (agent-action-capsule `spec/standard-history-v0.md` section 13, AAC#641; #342, evidencebook#616, Steven u618, u620 and u621): the `x-standard-history/v0` block takes an optional `card_statements` member (hex card statements beside the card), the runtime's new `readerCardRegistered` runs agent-action-capsule's `checkCardRegistered` under the reader's own list for the key the card is signed with, and the page draws "Registered with <service> at <time> by the key this card is signed with" for a pass on a standard card, or says a statement came and did not pass or was not checked. It shows existence at a time and nothing else: no claim that the service checked the counts, the deals or the anchor, or that it is the key's only card; `anchor_inclusion` stays not checked and the level reached is unchanged. A block member older module copies do not know makes them refuse the bundle. Vectors: `vectors/card-registration-v0` (a copy of agent-action-capsule's at 3072014e). The ts package now pins `@action-state-group/agent-action-capsule` 0.15.0, which carries `checkCardRegistered`.

- The v1 deal receipt page shows the payment records an adjudicator copy carries (#340, Steven's ruling u532 part 3, Sherlock2's discussion round): a copy that withholds the rows has no term to tie a record to, so the page draws the settle legs of the extension's `book.relied_on` in the book's order, without the Term column, with the side column showing the settlement's own `sealer_role` ("Sealer, as recorded"), and a note that the terms are withheld, that the page does not check who signed the records and does not judge the payment, and its own none line when the book holds no settle leg. It draws no "payment check above" wording in that copy. The wording pack gains three words, so its digest, the manifests, the scripts and the frozen golden's digest change; the Python twins are unchanged.

- The v1 deal receipt page shows the payment legs a payment row relied on (#330, evidencebook#588 and #597 in v0.22.0, Steven's ruling u532): it reads the `x-deal-v1` extension's `book.relied_on` (each record the rows rely on, keyed by record id) and, for each row's `relied_on` record that carries a `settlement` member, draws that member as recorded (the leg, status, the money members `amount`, `received` and `receive_fee`, `observed_at`, `payment_ref`, the record id), so a seller's copy shows the payment its own received leg records. It picks no leg and derives no verdict: `check` stays the only verdict, and the page says it does not check who signed a record (the side is the report's own). Like evidencebook's `VerifyReportBundle`, it declines a bundle whose extension has no `book`, has a member beyond `sealed_report` and `book` (or `agreement` and `relied_on` in the book), holds a pair not keyed by its Capsule id, lacks a record a row relies on or holds one no row relies on. A money member it cannot write as a decimal is shown as recorded. A v1 bundle carrying only `sealed_report` (no `book`) now declines; none is known to have been handed out, since evidencebook-deal's v1 deals serve no report command yet (its `x-deal-v1` commands answer "not served for x-deal-v1 deals yet", evidencebook-deal#212 open at origin/main), and evidencebook#597 is the first producer of the extension's book. The report vectors are refreshed to evidencebook v0.22.0 and `tests/testdata/deal-v1/report-bundle-vectors.json` holds its bundle vectors; `js-tests/receipt_deal_v1_legs.test.js` draws each accepted case and declines the shape refusals. The wording pack gains the payment-records words, so its digest, the manifests, the scripts and the frozen golden's digest change; the Python twins are unchanged.

- The History card page reads and draws a `standard_history/4` card (agent-action-capsule `spec/standard-history-v0.md` section 12; #337, Steven u616): a deal with no witnessed time is counted and shown in the local results, never left out; its entry carries `no_witness_time` and the card has no `not_counted` tally. `/3` is read as before and refuses `no_witness_time`. Reads `/4` as agent-action-capsule#636 (python/v0.18.0) published it.
- The History card page (`capsuleviewer.standard-history/v0`) reads and draws a `standard_history/3` card (agent-action-capsule `spec/standard-history-v0.md` section 11; #324, evidencebook#461): the check is AAC's reference `check_card` (every case of `vectors-3.json`, 27, runs in `js-tests/standard_history_3_card.test.js`), the check recounts from the deal entries' term rows by the section 11.3 outcome order, but the page has no shelf handover, so a `/3` card's `counts_recompute` stays NOT_CHECKED (section 11.7) and the page only says the entries in a holder's own copy add up to the card, and the page draws remedied, not honoured, why deals are not counted, the coverage start and the local results (section 11.8). The block's `as_of` may carry `coverage_start_time`, which a `/3` card needs. `/1` is unchanged; a `/2` card is still not a standard card on this page. The manifest's `script_sha256` and `wording_sha256` change.

- The v1 deal receipt page refuses a report member spelled otherwise than a field name at any level it reads (evidencebook#559, #562): another case (`Status`, `AGAINST`), U+017F long s (`ſtatus`) or U+212A Kelvin sign, beside the real name or in its place. The reader reads exact names only; it now declines the report instead of ignoring the second spelling. The report's own text and a term's `owed` are free-form and left alone. Held in `js-tests/receipt_deal_v1_names.test.js` on real reports; evidencebook's `pair-names` vectors are sent and book pairs, which this page does not read.

- The v1 deal receipt page refuses what evidencebook's VerifyReport refuses since #558 (the vectors file has 36 cases; the 29 that read the report's own payload or its pair are run in `js-tests/receipt_deal_v1_verify.test.js`, and the 7 that need signatures or the deal's first record are `capsulectl verify`'s): a report pair whose members are not exactly `record` and `agent_input` (no `Record`, no second `Agent_Input`), a present `rulings_unnamed` that is not a positive count, a present `disputes` that is not a non-empty list, and a `rests_on.witnesses` that is not a list. The first was already the reader's rule for the pair; the vectors now hold it.

- A v1 deal receipt module-slot script, `static/receipt_deal.js` (`capsuleviewer.receipt.deal/v1`, manifest `receipt_slot/manifest-deal.json`; #322, evidencebook#461): it reads the `x-deal-v1` sealed report (evidencebook `docs/design/461-deal-profile.md` section 9) and shows each term row's computed status as the report gives it, the deal-level line as the start state and "settled" or nothing, and an adjudicator's copy as "withheld" rather than "no rows". It never computes a status and declines a word outside the report's closed sets. The three `x-deal-v0` receipt modules are unchanged and still read a v0 deal's close. The wording pack gains the `deal.*` entries (Sherlock2 reviews them); the oracle golden is regenerated for the new pack digest only. `manifest-provider.json` now also forbids `x-deal-v1`. The page is held to evidencebook's real output: the 16 report vectors (`testdata/deal-v1/report/vectors.json`, evidencebook main 3c5cb7e) all draw, a ruled payment's remedy reads `not_counted` ("a payment, ordered by the ruling; not checked yet"), and the VerifyReport vectors (`report-verify/vectors.json`, evidencebook#555, #556 and #558) are applied for what the report's own payload holds: a ruling's `against` is `buyer`, `seller` or null and always present, a row's `owed`, `relied_on` and `late` lists and the `report` text are not null or mistyped, `rulings_unnamed` is a positive count, a `relied_on` entry's `witnessed` matches whether it has a time, a top-level member outside §9 or a v0 profile declines the report (a deeper extra member is `capsulectl verify`'s check, as it reads the report as Go does). The signature and its binding to the deal's first record are `capsulectl verify`'s check, which the page shows and does not repeat; the page says a report that passes it shows who signed it and which deal it covers, not that each term's status is correct; a ruled payment's remedy shows whether the owing side recorded making it, as unchecked.

### Changed

- The module-slot writer for the receipt scripts moved out of the deprecated Python `capsule_viewer.receipt` package (#71): `python -m capsule_viewer.receipt_slot --write` (and `--check`) replaces `python -m capsule_viewer.receipt.module_slot`. The example wording pack (`wording-en.json`) and the three module-slot manifests (`manifest-<kind>.json`) moved with it to `capsule_viewer/receipt_slot/`; the writer reads each manifest and replaces only its `executable` block. The shipped scripts change only in three comment lines that name the new command, so each manifest's `script_sha256` changes (the wording pack's bytes and digest do not); a plugin that pins the old digests takes the new manifests. The scripts' behaviour is held to a frozen golden of the Python modules' output (`tests/testdata/receipt/oracle-golden.json.gz`). This meets one of the removal conditions in the 0.19.0 notes (the writer has moved out); the others stand.

## ts 0.19.2 and go 0.19.2 (2026-11-17)

Both state viewer 0.19.2: `ts/v0.19.2`, then `go/v0.19.2` on the commit that ships its page runtime. This release carries #328.

### Changed

- The x-deal-v0 receipt pages no longer say capsulectl wrote text it did not (#328). The sentences that named capsulectl as the writer of the sealed summary (`summary.sealed`, `summary.lines`) and of the amounts read from a merchant email (`merchant.intro`) now take the producer from the records: the name the one producer every disclosed step records (version and commit stay in the provenance line), else "the producer"; a report carried outside the log is always "the producer", since no record of the log says who wrote it. A receipt sealed by another producer, such as the Goose reference, which records none, no longer reads as capsulectl's. `provenance.unrecorded` says "a producer that did not record its version", and a producer record with a version but no name is shown as "an unnamed producer", not "capsulectl". `summary.lines` no longer says "on this device", and `merchant.intro` says the seal shows the bytes were kept unchanged and is "the sealer's own record" instead of "our own record". The wording pack (`wording-en.json`) and the three module-slot scripts change, so each manifest's `script_sha256` and the pack digest change: a plugin that pins them takes the new manifests. The Python oracle and its frozen golden change with them, and the golden gains a case with no producer recorded.

## ts 0.19.1 and go 0.19.1 (2026-11-17)

Both state viewer 0.19.1: `ts/v0.19.1`, then `go/v0.19.1` on the commit that ships its page runtime. This release carries #325.

### Changed

- The bundled `@action-state-group/cll` is 0.4.0 (was 0.3.0, #325). The page runtime's checkpoint verifier now accepts the bare log id as the COSE subject that checkpointed-local-log go v0.4.0 writes (the -02 checkpoint subject); with 0.3.0 such a checkpoint was refused as `checkpoint_authentication_invalid`. The contract-report goldens change only in the viewer and cll version strings they name. The published `@action-state-group/agent-action-capsule` 0.14.0 declares an optional peer `cll` 0.3.0, which npm refuses (`ERESOLVE`) next to the direct `cll` 0.4.0, so `ts/package.json` overrides that peer to the direct dependency's version; agent-action-capsule's `main` already pins 0.4.0 but is not yet released, and a later viewer release drops the override once an AAC release accepts cll 0.4.0.

## ts 0.19.0 and go 0.19.0 (2026-11-16)

Both state viewer 0.19.0: `ts/v0.19.0`, then `go/v0.19.0` on the commit that ships its page runtime. This release carries #291 (the Studio home, with #305 and evidencebook-skills#146), #302 (the backfill timeline), #303 (the imported headline), #87 (a wording pack with a `core.` key is refused at load), #310 (PR #312, dark History view), #68 (PR #313, the not-yet-in-force section), #71 (PR #314, the Python receipt deprecation), the agent-action-capsule/go v0.21.0 pin (PR #309) and the test change in PR #315 (#99). The Python `capsule_viewer.receipt` package is deprecated in this release (in the repository source at this tag; the Python package is not published): it emits a `DeprecationWarning` on import and is planned for removal in a later release, under the conditions listed under Deprecated below.

### Added

- Page vectors for `contract-report/v1` (#99, `vectors/contract-report-page/`): Result-rooted bundles with a view, and the page sections drawn from them as structured data, the core strip (banner, identity, coverage, the three tiles) asserted apart from the module's rows, with negative cases (a claim the bundle does not carry never appears; a not-evaluable claim stays not evaluable). Generated by the TypeScript renderer and checked in CI against the committed files and `SHA256SUMS`; made-up fixtures only. Listing in agent-action-capsule's vector index (agent-action-capsule#420) follows.
- The Studio home (#291, design note `docs/design/studio-page.md`), in `ts/src/studio-view.ts`: `studioViewHtml` and `studioViewDocument` draw the loop diagram ("switched on" only from a history line that says `in_force`, never from a publish), the readiness table, a term map of the active pack on request, and the switch between packs' report pages, from a viewer-owned `studio-view/v0` input built from the `terms` workspace files. The page is static and labels its embedded snapshot as workspace data, not sealed evidence, with the snapshot's SHA-256; rebuilt from that JSON it is byte-identical. `static` report pages are refused in the switch. `ts/src/studio-card.ts` reads a `standard_history/1` or `/2` card from its bytes once and draws the card view and the stapled form from the same facts and digest. The card reader is run against agent-action-capsule's `vectors/standard-history-v0` (vendored in `vectors/standard-history-v0/`). New tests hold that a report page carries its bundle, is rebuilt byte-identically from it and calls no network, storage or worker API while drawing. Pages for two packs over the same data cite the same dataset digest (and plan digest); each carries its own bundle (`packCitation`, `ts/src/studio-pack.ts`, reads them from the bundle).
- The core strip says "imported" for a Result that rests on backfill alone (#303). When the Result's own `coverage_report` lists at least one source and every source in `requirements[].sources[]` has `contemporaneous_count` 0 and `backfilled_count` equal to its `record_count` (a declared source with no records is 0 of 0 and counts for nothing against it) and the sources hold at least one record between them, the strip draws, after the mock-judge mark and before the identity line, the line "Imported: the records behind this result were all backfilled after the fact; none was recorded at the time." One contemporaneous source, a missing report or counts that do not add up draw nothing. The strip draws the same for a rehearsal and for a Result on the record. No schema member is added: `coverage_report` is read from the Result document (`backfillOnly`, `ts/src/core-strip.ts`), because agent-action-capsule 0.14.0's `ResultRoot` does not carry it. The three default contract-report wording packs gain `front.agg.imported` (a locked entry) and change digests, so the report goldens move; the Go page runtime picks the change up at the next `go/` release.
- A timeline per backfill import (#302, `ts/src/backfill-timeline.ts`): `backfillTimelineHtml` draws one `backfill-import/v0` record (evidencebook `capsulectl/BACKFILL.md`) with each row's `at` (source says) against the pass's `imported_at`, the declared gaps (named, and never blocking the page), a late pass, anomalies, refused rows and the checkpoints that cover the pass (caller input `{digest, size, at}`), labelled as imported in both forms (rehearsal and on the record). `studio-view/v0` takes an optional `backfill` list drawn with it; unknown members and bad times are refused. Wording is the neutral pack `ts/src/wording/backfill-timeline.en.json`.
- A not-yet-in-force section on both contract-report layouts (#68). The Outcomes card draws every conversation's later criteria (`Conversation.notYetInForce` and the all-later `notYetInForce` conversations of agent-action-capsule's outcome model) in a section after the rules, never merged with them and counted in no tally; an all-later conversation is never "could not decide". The EU card moves tests whose every claim is later out of the obligation table into their own section after the in-force tests. Both are titled and noted by `applicability.not_yet_in_force.title` / `.note`, and every result in them carries the readiness label. The core strip reads `applicability.as_of` (the bare date when the word lacks exactly one `{date}`) and `contract_fact.note` (also beside the out-of-scope count); `front.agg.as-of` and `front.agg.copied.*` are replaced by the locked `applicability.as_of` and `contract_fact.note` (and `applicability.not_yet_in_force.note` is locked). A pack that still carries the old `front.agg.as-of` or `front.agg.copied.*` keys now carries unknown, unlocked entries; the three default packs change digests, so anything that pins the old digests (and the report goldens) moves. A rule whose every claim is later has no row in the Outcomes rules table.

### Deprecated

- The Python `capsule_viewer.receipt` package (the unilateral, seller and bilateral receipt modules, their provider page and `python -m capsule_viewer.receipt`) emits a `DeprecationWarning` on import (#71). No other Action State repository calls it at runtime; it is the test oracle for the JS module-slot scripts, and it also holds the module-slot writer (`python -m capsule_viewer.receipt.module_slot --write`) that generates the shipped `static/receipt_*.js` scripts and their manifests, which now emits the warning too (Python hides it by default under `python -m`; add `-W default` to see it). It will be removed in a later release, once the static golden covers L0/L1/L2, the module-slot writer has moved out of the package and a release has carried this warning. For new work, build receipt pages with the TypeScript `buildPresentation` (`format: "static"`); its golden coverage of every page the Python modules draw is part of the removal condition above. `capsule_viewer.ledger` and `capsule_viewer.evidence_report` are not deprecated.

### Fixed

- The History view is readable under `prefers-color-scheme: dark` (#310): `historyViewStyles` (TS and Go) gains a dark palette and sets its own dark background, so the view no longer draws 1.2:1 dark-on-dark text on a dark host page. The light palette is unchanged; a page with a strict CSP lists the new stylesheet hash.

### Changed

- A wording pack with a `core.` key is refused when it loads, not only by its schema (#87). The TypeScript `readWordingPack`/`checkWordingPackInput`, the Go `CheckWordingPack` and the Python `load_wording_pack` all refuse it, with the right `wording_sha256` as without, and the page then shows the core's own fallback labels, as it does for a digest mismatch. Presentation contract §7.4 gains the sentence that says so. The three loaders run the shared `wording-pack-core-key-cases.json`.

## ts 0.18.3 and go 0.18.3 (2026-11-05)

Both state viewer 0.18.3: `ts/v0.18.3`, then `go/v0.18.3` on the commit that ships its page runtime. This release carries #294 (PR #295), #296 (PR #297) and #298 (PR #299), and the agent-action-capsule 0.14.0 pin.

### Changed

- Same customer tiles (#294, PR #295): under a contract that states a tier, the tiles read "every must-have met" and "one or more required terms not met", and the gap line drops the must-have and informational clause. Without a contract, or with one that states no tier, nothing changes.
- Same customer note (#296, PR #297): under a contract it says informational-only, and says no counted term applied when the contract keeps the rules out; the row word says must-have.
- History card layout (#298): the PRIVATE notice is a rounded, bordered box like the card's other boxes (a refusal lead gets the same corner and padding), and the "Which checks ran" fold-out has the same gap (`--cv-space-3`) under the "How this page was checked" line as the other sections; it sat 1px under it. CSS only.
- The pin moves to `@action-state-group/agent-action-capsule` 0.14.0, which carries `parentWitness` (agent-action-capsule#572). The verification page draws a checkpoint witnessed through a parent log (parent-log-witness/v1) in the core's Verification section, below the receipts: "witnessed through a parent log: all 3 entries", or "entries 1–2 of 3; entry 3 is not covered by this witness" for a part, and one line per verified receipt with the witness and "recorded 2026-11-04 23:22:21 UTC" (UTC; "time not stated" when the receipt has none). Such a bundle gets no "self-witnessed" line. The viewer computes nothing: it draws AAC's result (J.8), and a page shows it only for a context built with a witness directory (`witnessDirectory` of `buildVerifiedBundleContext`). The wording is Sherlock2's (capsule-viewer#237). `readerCadenceWitness` stays until capsulectl writes `parent-log-witness/v1` (action-state-group/evidencebook#401). The stated verifier version and the goldens that print it changed with the pin.

## ts 0.18.2 and go 0.18.2 (2026-11-04)

Both state viewer 0.18.2: `ts/v0.18.2`, then `go/v0.18.2` on the commit that ships its page runtime. This release carries #281 (PR #282) and #283 (PR #284).

### Changed

- History card layout (#283): the "Everything on the card" fold-out has the same gap (`--cv-space-3`) under the card as the other sections; it sat about 2px under the card's border. CSS only, no wording or contract change; the module's `style_sha256` and the goldens are regenerated.
- History view wording (#281, from Sherlock2's review of Mesh-LLM/capsules-plugin#263): a checkpoint row's "Cut" time shows to the minute ("Nov 3, 2026, 18:07 UTC"), no longer to the second or with a fraction; the fraction shown when two rows shared a second is gone. The "What this does not show" block on a checkpoint page adds "The exact time of each exchange. Checkpoint times are rounded to the minute, and each side of an exchange gets its own checkpoint, so two can share a time." (`callout.checkpoints.time`). No input or contract change; the goldens are regenerated.

## ts 0.18.1 and go 0.18.1 (2026-11-03)

Both state viewer 0.18.1: `ts/v0.18.1`, then `go/v0.18.1` on the commit that ships its page runtime. This release carries #274 (PR #275) and #276 (PR #277).

### Changed

- Receipt amounts (#276, evidencebook-deal#133): for currency BTC, `amount_minor` counts millisatoshi (1e-11 BTC), so the receipt shows `500 msat`, never `5.00 BTC`, in `format_amount` and in the unilateral, seller and bilateral receipt scripts. Fiat amounts are unchanged.
- Verification summary wording (#274, from Sherlock2's review of actionstate-muse#337): the record count reads "1 top-level record" / "5 top-level records" instead of "1 record". The count is the file's own records; capsules a record carries inside it (a History's picked deals) are not counted, so the line no longer reads as a contradiction beside a module's own count of them. No input or contract change.

## ts 0.18.0 and go 0.18.0 (2026-11-03)

Both state viewer 0.18.0: `ts/v0.18.0`, then `go/v0.18.0` on the commit that ships its page runtime. This release carries #266 (PR #268) and #271 (PR #272).

### Changed

- History view wording (#266, #268, from Sherlock2's review of loop#362): the sharing block no longer draws one "this node's settings don't say" line per unstated setting (eight on a Goose page). It draws one closing sentence, "This node's settings don't say: <a>; <b>; ...", naming only the settings the node does not state (one missing setting reads without the colon), and nothing when all are stated. The pack's eight `shares.*.unstated` keys become `shares.unstated`, `shares.unstated.one` and `shares.unstated.*`. No input or contract change; the goldens are regenerated.
- History view wording (#271, #272, Sherlock2's point on the #266 sentence): when a node states `stranger_safe` (an empty list included), the closing "this node's settings don't say" sentence no longer lists whether a record goes to someone who doesn't prove who they are, since the stranger line already says what a stranger gets; no "Never" line is drawn in its place. No input or contract change.

## ts 0.17.0 and go 0.17.0 (2026-11-03)

Both state viewer 0.17.0: `ts/v0.17.0`, then `go/v0.17.0` on the commit that ships its page runtime. This release carries #260 and #261.

### Added

- The History view draws a Goose node's `share_deal_half` and `stranger_safe` (#259, #260), in `ts/src/history-view.ts` and `go/historyview`: `share_deal_half` (`counterparty`, the only value) says the other side of an exchange can ask for that exchange's half of the record; `stranger_safe` lists what goes to anyone who asks, drawn right after the first sharing line, with the known token `history_card/1` named "the History Card", an empty list reading "Nothing else goes to a stranger.", and an absent member drawing no line. A present member of the wrong type or outside its list is refused. Vector `goose-policy-share-deal-half-only`.

### Changed

- History view wording (#261, Sherlock2's ruling in the Buzz thread on the loop#361 review): the "These checks ..." sentence under "How this was checked" is drawn only when at least one check passed or failed, and reads "These checks cover the records as of {at} ({by})." on a builder page; "This page did not check how these records were locked." is gone, since the Second signature box says it; "Built {at}" is now "As of {at}. It is a snapshot, not a page that updates itself." and the sharing note reads "Set by this node as of {at}." No input or contract change. `built.owner` is no longer a copy of Muse's words.

## ts 0.16.0 and go 0.16.0 (2026-11-03)

Both state viewer 0.16.0: `ts/v0.16.0`, then `go/v0.16.0` on the commit that ships its page runtime. `ts/v0.15.0` was tagged but never published: its `npm run check` failed because the release pull request did not regenerate the contract-report goldens, which name the viewer version. This release carries what 0.15.0 was to carry (#254 and #255, #257 and #258, #253 and #256) with the goldens regenerated.

### Added

- The History view's Go twin, `go/historyview` (#253, design note `docs/design/history-view.md` section 2): `Render(input, overlay)` writes the same bytes as the TypeScript `historyViewHtml` for every vector in `vectors/history-view/`, `Document` writes the whole static page the goldens hold, and `Styles` is the stylesheet. It refuses the same inputs with the same reasons, in the same order, as a `*Refused` error, and writes the page with its own serializer, not `html/template`. The wording pack is a byte copy of `ts/src/wording/history-view.en.json`, held by a test, and `vectors/history-view/refusals.json` holds both views to the same refusal reasons in the same order. It is for Muse's static `history page`.

- Every member of the History view's `sharing` is optional (#257, #258): a Goose node's advertised policy states none of the five that mesh nodes advertise, so its page drew nothing. A member the node does not state draws "this node's settings don't say" and never a default, and the "Never: a record to anyone who doesn't prove who they are" line is drawn only when the policy states `history_segments`. Vector `goose-policy-share-deal-half-only`.

### Changed

- The History view's wording (#254, #255): the witnesses line with an empty list says the settings name no witness now and that a row's time-stamp may come from an earlier setting, and the seal's second-signature slot reads "<k> of <n> didn't verify; see each row" when only some of the countersigned rows failed. The goldens are regenerated.

### Fixed

- `historyViewHtml` and `renderHistoryView` refuse an overlay entry named like an `Object.prototype` member (`toString`, `constructor`) as an unknown key; they threw a `TypeError` instead.

## ts 0.14.0 and go 0.14.0 (2026-11-03)

Both state viewer 0.14.0: `ts/v0.14.0`, then `go/v0.14.0` on the commit that
ships its page runtime. This release carries the changes merged since 0.13.0:
#244 (issue #243), #246 (issue #245), #248 and #249 (issue #247), and #250.

### Added

- The History view (#247, design note `docs/design/history-view.md`): one History page for Muse's private History, the mesh-llm console's saved History page and the Goose History card, on the actionstate-muse#203 anatomy (header, one-line headline, chips, rows, "What this does not show", "What this node shares", the seal and "How this was checked"). It draws a `history-view/v0` object its caller builds from what it checked, and never verifies or fetches. `historyViewHtml` and `historyViewDocument` write a static page, and `renderHistoryView` draws the same page as DOM; all three are exported from the package root and from `@action-state-group/capsule-viewer/history-view`, and the page runtime carries `renderHistoryView` and `historyViewHtml`. `dist/history-view.iife.js` (global `HistoryView`, with its `.sha256`) ships the view alone. Its words are `src/wording/history-view.en.json`, neutral only; a product caller passes an overlay pack. The vectors are `vectors/history-view/`. The Go twin follows in a later release.

- A case's card has a page address, `#case-<case id>` (#243): the Outcomes page's per-conversation card and the EU AI Act page's per-session card carry `data-case`, and a page opened at the address opens that card and every toggle that shows it, as `#record-` does. It is meant for the Terms Pack day table's card column, which is not drawn yet (#172). It is a page address, not a permalink, and is matched on the whole case id. `caseAddress`, `caseHref`, `revealCase` and `anchorCases` are in `report-levels.ts`.

### Fixed

- `go/pageruntime` again states a commit on `main` (#250): it named a commit of #246's branch that the squash merge left off `main`, so the `pageruntime` CI job failed on `main` and on every pull request. It is rebuilt at a `main` commit, and only the stated commit changes.
- A page that runs no script shows a case card that sits in an expandable row's detail row when opened at its `#case-<case id>` address (#245, follow-up of #244): on the static page only (scoped to a page that carries the static notice), `tr.x-detail:has(:target)` shows the detail row that holds the target; the scripted page's rows still follow their toggles. The report-front stylesheet changes, so `go/emitter/runtime-style-hashes.txt`, the contract-report goldens, the Go goldens and the page runtime are regenerated.

## ts 0.13.0 and go 0.13.0 (2026-11-02)

Both state viewer 0.13.0: `ts/v0.13.0`, then `go/v0.13.0` on the commit that
ships its page runtime. This release carries the changes merged since 0.12.0:
#220, #218, #225 (issue #123), #226 (issue #172), #230, #235 (issue #171),
#236 (issue #56), #238 and #240 (issue #239).

### Added

- A generic `contract-report/v1` view (#56): a Result that opts in with the empty block and carries neither Outcomes nor EU AI Act data now draws rows from its claims (grouped by `requirement_ref` prefix, each tally with its denominator, tier sections when a contract is given, claims not yet in force apart) instead of the plain Result page. It has its own default wording pack, `capsule-viewer/contract-report/generic@1`, beneath a host pack's `report.*`, `row.*` and `group.*` words. A Result whose claims do not fit its card still draws the plain Result page.
- The EU AI Act page has two new locked notes, `groups.summary.basis.pack-titles` and `groups.od.mapped.pack-titles` (#123). The page draws them instead of `groups.summary.basis` and `groups.od.mapped` only when the host's wording pack words every obligation title on the page (`eu-deployer/en` does); they say the titles are the Act's article headings from the pack and the rest stays the producer's mapping. If even one title falls back to the producer's, the base notes stand. The default EU pack's digest changes with the two keys.
- A signed `policy_declined` refusal reads as the other party's limit, never a no (#220, closes #209): a bundle whose only cause for an incomplete verdict is a verified `policy_declined` refusal now draws a neutral "limit" receipt beside a "Not shared" half, where it drew the generic "did not verify" page. Anything else stays failed.
- The Outcomes page draws the canvas's footnotes 1 to 3 (#226, part of #172): what a record and a conversation are, what "resolved" means, and that the page is read-only. Footnote 4 is not drawn.

### Changed

- The pin moves to `@action-state-group/agent-action-capsule` 0.13.1 (#239), whose TypeScript reader recognizes `type: "calibration"` claims (agent-action-capsule#575). The stated verifier version and the goldens that print it changed with it.
- The core strip counts requirement claims only and gives calibration claims their own line. A weekly calibration claim (`type: "calibration"`) is a check of the judge, not an evaluation of a requirement, but capsulectl and evidence-result-v0 section 4.1 count it in the sealed aggregate, so a monthly compliance report that cites weekly calibration overstated its evaluations ("19 evaluations of 5 requirements … Could not decide 7"). The strip now draws the sealed figure minus its calibration claims ("16 evaluations of 4 requirements … Could not decide 4", the same for the buckets and `unknown_count`) and a line "N calibration checks of the judge, not counted as evaluations", so the strip plus that line is the sealed coverage. The `count mismatch` marker is suppressed only when the sealed figure minus the calibration claims equals the claims' figure minus theirs, and still fires for any other gap. Both default wording packs gain `front.agg.calibration.one|other` and change digests, and the strip's stylesheet changes, so the goldens, `go/emitter/runtime-style-hashes.txt` and the Go goldens move. Origin: evidencebook-skills#73 (Sherlock2).
- The History card's "Which side" rows read "in 3 of 5" instead of "3 of 5" (#171): the role count no longer looks like the outcome count it can coincide with ("3 of 5 … went as agreed"). The wording pack gains `role.count`, so `wording_sha256` and the script's `script_sha256` move; consumers that pin them re-pin on the next release.
- The History card says disputes are not recorded yet instead of "You raised 0 / Raised with you 0" (#218, closes #212): the `standard_history/1` profile seals no statement that disputes were recorded, so an all-zero tally is the producer's silence, not a count of none. A tally that counts something is drawn as before.
- The History card says plainly that a card from a default deal profile is signed by its holder and that no outside witness recorded its snapshot (the repository's prose lint bans a bare "witnessed"). Its "What it doesn't" list, when no witness line is drawn, now reads that no outside witness recorded the snapshot, that the holder has to choose a witness, and that none is set by default (Steven's 2026-11-01 ruling on capsule-cli#519, wording by Sherlock2). A card that carries a Receipt a reader's witness accepts still reads "Snapshot recorded … by …". Wording only: no check changes.

## ts 0.12.0 and go 0.12.0 (2026-11-01)

Both state viewer 0.12.0: `ts/v0.12.0`, then `go/v0.12.0` on the commit that
ships its page runtime. This release carries the changes merged since 0.11.0:
#232 (issue #156), #231 (issue #222), #223 (issue #171) and #227 (issue #122).
The Go module now accepts `view` entries in `charts` (#156), which evidencebook's
report builder needs to draw a Terms Pack or EU AI Act page from a Go build.

### Added

- Go twin of the view checks (#156): `go/chartspec` has `CheckView` and `IsView`, the Go port of `ts/src/report-view.ts` for the calendar, by-period, timeline and co-failure views, and `Chart.Units` (the temporal chart's every unit and whether it was not run). `go/emitter` routes a `view` entry in `charts` to it, so a Go-built page (and `capsulectl`'s build) carries a checked view and the page runtime draws it, where the build refused it before. The refusals are pinned by new shared vectors, `vectors/view-spec/`, which the TypeScript and Go checkers both run.
- The History card's stamped note no longer says the other side's record points at yours as if the card had checked it (#222, F4.15b): it reads "your agent’s receipt checks whether their record points at yours", because the card carries a count, not the other half. The check itself runs on the receipt (action-state-group/evidencebook-deal#117), per Sherlock2's ruling (Buzz 3224c6af).
- Same customer in this report on a shared page (#122): when the producer salts the customer handle per share (`handle_scope` `{tier: "shared", salting: "per-share"}`, evidencebook-skills#93, #96), a shared Outcomes page draws the customer grouping the operator page draws (the customer line, tiles with their denominators, the timeline with the follow-up link and the table), in the third person, with two new words, `lines.subject.slice.per-share` and `lines.subject.explain.per-share`. A shared member salted any other way, or with no `handle_scope`, is drawn as before: the handle and `follow_up_of` are ignored and no conversations are grouped. The Outcomes default pack's digest changes, so the contract-report goldens are regenerated.
- The History card's headline is one sentence, as Steven's 9b frame 1 draws it: "44 of 46 deals where you had to come through went as agreed. **1 didn't.** **1 we couldn't tell.**", and "What it proves" is a fold-out in the first level (#171). The wording pack gains `sentence.did_not_hold` and `sentence.undecided`, so its digest and the manifest pins change.

## ts 0.11.0 and go 0.11.0 (2026-11-01)

Both state viewer 0.11.0: `ts/v0.11.0`, then `go/v0.11.0` on the commit that
ships its page runtime. This release carries the changes merged since 0.10.0:
#221 (issue #211).

### Added

- The History card checks its signature, as frame 4 of Steven's 9b canvas says it is "signed" (rule F4.7, #211). The runtime has a new global, `readerCardSignature(context)`, which reads the context's own strict verdict for the card's record (`spec/presentation-contract-v0.md` §3). On a pass, the card says "Signed with key <first 12 hex>…; this page checked the signature", and "What it doesn't" says the page cannot tell who holds that key. A card whose signature fails draws none of its counts: "This History card's signature does not check". A card that claims no signature says no one signed it. A runtime that cannot check it keeps today's "This page does not check the signature". "Which checks ran" gains the row "The card's signature checks under the key it names". The goldens are rebuilt for that row, and new ones cover pass, fail and not checked. `go/pageruntime` ships the global from 0.11.0.

## ts 0.10.0 and go 0.10.0 (2026-11-01)

Both state viewer 0.10.0: `ts/v0.10.0`, then `go/v0.10.0` on the commit that
ships its page runtime. This release carries the changes merged since 0.9.0:
#215 (the viewer half of evidencebook-deal#94, issue #214).

### Added

- Two runtime checks for the deal receipt, which a presentation module cannot run itself (`spec/presentation-contract-v0.md` §3): the runtime's new globals `paymentPreimageCheck` and `readerCadenceWitness` (#214, #215). `paymentPreimageCheck(paymentRef, preimage)` is lightning-v0's preimage check: `PASS` when `paymentRef` is `ln.payment_hash` and the SHA-256 of the preimage's 32 octets is its value, `FAIL` when the preimage is not 32 bytes of hex or hashes to something else, `NOT_PRESENT` with no preimage or hash, and `NOT_CHECKED` for another rail. It returns a status only, never the preimage. `readerCadenceWitness(context)` walks a deal bundle's `x-cadence-witness/v0` chain from the context's own authenticated checkpoint, as capsule-cli does, and checks the cadence checkpoint's receipts under the reader's own witness list (never the bundle's). `PASS` names the witness and, when the receipt carries one, its registration time. A page whose runtime predates this release has neither global, so a module that asks for them must fall back to its lines without a check.

## ts 0.9.0 and go 0.9.0 (2026-10-31)

Both state viewer 0.9.0: `ts/v0.9.0`, then `go/v0.9.0` on the commit that
ships its page runtime. This release carries the changes merged since 0.8.0:
#205, #206, #207.

### Added

- The red mark on a claim sealed `WITHHELD`, as Steven's Terms Pack canvas draws it in Outcomes frame 6 (#198): "Withheld by the holder", with the digests the claim cites ("cites <digests>"), in the outcome table's assurance cell and the compliance proofs. It is drawn for `WITHHELD` only, never for an absent or mismatched carrier, and a claim that failed verification is not marked (its sealed status no longer stands). It names no level or tier: nothing in the Result carries one, and a holder's uniform refusal exists so as not to characterize what it withholds. The two words are locked (`card.mark.withheld`, `card.mark.withheld.cited`), so a pack cannot reword them. The default packs gain the two keys, so the `wording_sha256` of both built-in packs moves (a host that pins either digest re-pins it); the content of every other word is unchanged.
- The History card says a witness recorded the snapshot, as Steven's History card canvas draws frame 1 (#183, #206). When the block's `as_of` carries `receipts` (1 to 64 lowercase hex strings, each one witness Receipt for the card's anchor) and the reader's own witness list accepts one that checks, the card shows "Snapshot recorded <time> by <witness>", and "What it doesn't" says the witness recorded the snapshot and did not check the counts. The line draws only when agent-action-capsule's `checkAnchorWitnessed` returns PASS and the card's own `as_of` check passes. A Receipt that fails reads "failed" in the checks and says nothing in the card; a Receipt the page cannot check says only that one came with the card, not checked. `as_of` may also carry `checkpoint` (hex): one whose SHA-256 is not the anchor makes the block unreadable. The witness list is the reader's: empty by default, shown and editable in the card's checks, held in the page's memory only, and never read from the bundle. The module verifies nothing itself: it asks the runtime's new global `readerAnchorWitness` (with `readerWitnessPolicy` and `setReaderWitnessPolicy`), and `spec/presentation-contract-v0.md` §3 names this shape. The line says "recorded", not "witnessed" (#206). Producers write the new `as_of` members only for a viewer at or after this release (evidencebook#237, evidencebook-deal#85).

### Changed

- The calibration readers read `calibration-summary/v1` per clause, as agent-action-capsule 0.13.0 defines it (#204, #205), and the pin moves to `@action-state-group/agent-action-capsule` 0.13.0. The Outcomes "Human spot checks" section now has one row per clause of the cited summary: Clause, Agreed (k of n), Drift (k of n) and a recount from the cited ratings (matches, does not match, not checked here), with no weeks, no held and added split and no rate. A summary that does not match the schema, or is cited twice, draws no figures. The generic "Human check" section shows the same per-clause figures, and its confusion matrix, corrected rate and period window are gone, since the schema carries none. The `lines.hc.*` words changed, so the Outcomes pack's digest did.

## ts 0.8.0 and go 0.8.0 (2026-10-31)

Both state viewer 0.8.0: `ts/v0.8.0`, then `go/v0.8.0` on the commit that
ships its page runtime. This release carries the changes merged since 0.7.0:
#196, #197, #200, #201.

### Added

- The compiled Evidence Contract as a builder setting, and rows drawn by requirement tier, as Steven's Terms Pack canvas draws Outcomes frame 1 and EU AI Act frame 9 (#199, the viewer half of evidencebook#204). `buildPresentation` takes `contract` (the contract's exact text and its `contract_sha256`; Go: `OfflineOptions.Contract`, checked with the exported `CheckContract`), checks its bytes and shape the same way in both (`go/emitter/testdata/contract-vectors.json`), and carries it in every packaging, the fragment payload's new optional `contract` member included. The contract-report module reads each row's `tier` by (`contract_ref`, `requirement_ref`): rows are drawn in must-have, informational ("reported, never in the answer") and tier-not-stated sections, each with its chip; the derived lines (a conversation's or session's result, the headline, an obligation's worst line) leave out informational rows and keep rows whose tier is not stated; when the Result has an informational row, L0 says the sealed result counts it and the derived lines do not; the verification page states the contract's `id@version` and digest. Without a contract no row shows a tier and every page draws what it drew before; its bytes change only where the default packs' digests and the card stylesheets (which now carry the tier rules) do. New section 3 key family `requirement_tier.*` (locked) and `lines.rtier.*` / `groups.rtier.*` words in the default packs; both packs and both card stylesheets change, so the contract-report goldens, `go/emitter/runtime-style-hashes.txt` and the Go goldens are regenerated. Spec text: `spec/presentation-builder-v0.md` sections 1, 2.1 and 2.2; `spec/contract-report-module-v1.md` sections 2 and 3.
- Same customer in this report, as Steven's Terms Pack canvas draws Outcomes frame 5 (#122, #196): when the day Result carries the producer's `x-<pack>.subject_history` member (evidencebook-skills#89, #92; no new AAC vocabulary), the Outcomes page adds a section with, per customer handle that has two or more conversations, the CORE customer line, four tiles (conversations of the report's total, resolved, missed, could not decide, each "k of n"), a timeline with the dashed follow-up link and its days, and "Each conversation, each term": request, term squares, USD band as a range (`$10-99`, never `e+1`), halves present and outcome, each row opening a three-column card (what happened, the terms not met, the verdict and why). At the operator tier (`handle_scope.tier`) the page speaks to "you" and draws the handle and `follow_up_of`; at any other tier, or with no `handle_scope`, the viewer ignores both fields whatever the document says and draws only request, band, halves and terms, with no customer grouping, until per-share salting exists (evidencebook-skills#93). What the bundle does not carry (must-have versus informational terms, when a term is met, the adjudication) is a locked line, not drawn. 44 new `lines.subject.*` words in the Outcomes default pack (one locked); its digest changes, so the contract-report goldens, `go/emitter/runtime-style-hashes.txt` and the Go goldens are regenerated.

### Changed

- Outcomes frames 6 and 7, finished as Steven's Terms Pack canvas draws them (#123, #197): the regions the core always draws, with no toggle (the verification banner and its notices, the core strip, the refused-wording notice), carry the ■ at their left edge. The L0 legend now names all five word sources (core, wording pack, capsule field, payload, producer); the core strip's identity lines, its tile captions and the spot check's labels are marked core or wording pack, and the spot check's judge pin digest is drawn as a capsule field with its path (`judge_pin_digest: …`), so "judge pin" changes; the confidence, parsed from the judge's words, stays the pack's. Both default wording packs gain the `legend.src.core|pack|field` entries and change digests, and three stylesheets change, so the goldens, `go/emitter/runtime-style-hashes.txt` and the Go goldens move. Not drawn: depth `L3` (a change to the public depth set, left out with Sherlock2's agreement) and the red tier-gated mark, because a bundle carries no signal for which tier withheld a record's content.

## ts 0.7.0 and go 0.7.0 (2026-10-31)

Both state viewer 0.7.0: `ts/v0.7.0`, then `go/v0.7.0` on the commit that
ships its page runtime. This release carries the frames merged since 0.6.0, as
Steven's canvases draw them: #186, #187, #188, #189, #190, #192, #193.

### Added

- The lowest level, as Steven's Terms Pack canvas draws Outcomes frame 8 (#191): every record in a bundle has a page at its entry in "Records in this bundle" (where each Proofs link already lands). It draws the record's producer envelope read from its own COSE_Sign1 bytes (protected header, unprotected header, payload, signature), its capsule JSON member by member in clear or by digest, the eleven-rung ladder of what each proof proves and does not with its status on the page (PASS, FAIL, NOT_PRESENT, NOT_CHECKED), how to check each yourself, and the canvas's three-column footer. Each status comes from what the verified bundle holds; rung 6 (checkpoint consistency) and rung 8 (controller binding) read NOT_CHECKED because the bundle carries no retained head and no binding (agent-action-capsule#513, #514). `renderEvidenceGraph`'s new `voice` option (`own` or `shared`, default `shared`) writes the page to the holder in their own preview or about the holder once shared. About 100 new `record.*` words in both default wording packs (the lines that say what a proof does not prove are locked); both packs change their digests, so the contract-report goldens are regenerated. A new stylesheet adds one CSP hash (`go/emitter/runtime-style-hashes.txt`), and the Go goldens move with it.
- Spot check, side by side (#184), as Steven's Terms Pack canvas draws it (Outcomes frame 3, EU AI Act frame 10): each conversation or session opens a "Spot check, side by side" toggle with one card, in three columns: what happened (the conversation, drawn once, who said what and each tool call), and, one row per rule that has a claim, the criterion (the rule as the judge was given it, from the sealed report) and the verdict with the judge's words, judge pin and confidence. On a page that runs no script the conversation is a link to its record, so the page still keeps each conversation once. What the bundle does not carry is said in locked lines, not drawn: who produced each message, when a rule is met and when it cannot be decided, and the blind adjudication. Both default wording packs gain the `spot.*` entries, so their digests change; both card stylesheets changed, so `go/emitter/runtime-style-hashes.txt` and the Go goldens carry the new CSP hashes.
- Calendar cells as Steven's Terms Pack canvas draws them (frame 2 and EU frame 11, #172): a calendar lane may carry a `role` (`activity`, `judgment`, `adjudication`) and `classes` for its values, and the cell then shows the day's count, `judged · 8 resolved · 1 missed`, a bar of those shares, a green, amber or red colour (one judged case that was not met is red, never green), a diamond chip for the day's adjudications ("all concur" or "1 differs"), a legend, and a link to the day's section (heading, counts with Show evidence, the day's records). A calendar with no `role` is drawn as before. A new refusal, `view-lane-role`, names a role on two lanes, classes on a lane with no key channel, or a value with no class.
- A `timeline` view ("What happened across the month"): one row per lane, a tick or diamond on each day with a count, coloured by the value's class, days that did not run hatched, and a list of each lane's days with Show evidence as its text alternative.
- A `co-failure` view ("Which fail together"): a matrix of the sessions failing both of two requirements, recomputed from the rows of a not-met chart and the field that names their session.
- Wording: 23 locked words (long weekday and month names, the day section's labels) and 17 pack words (the cell's nouns and verbs, the legend and the co-failure total) in both default packs; their digests change. Spans with a duration and the per-case columns of the day section need records no producer writes yet.
- The Adjudications page (`capsuleviewer.adjudications/v0`, a module-slot script), Outcomes frame 4 of Steven's Terms Pack canvas: the strip of four tiles, By term, By adjudicator and rows that open the judge's and the adjudicator's sides side by side, drawn from `calibration-summary/v1`, `human-rating/v1` and `evaluation-report/v1` records. The only percentage is derived from the k and n beside it; what the records do not carry (either side's words, a case's term, the adjudicator's book) is named on the page, not drawn (#121). Design: `docs/design/adjudications.md`.
- The report front opens with the CORE identity line the Terms Pack canvas draws: the pack and version, the Result's generation time, the Result capsule's id and the judge pin, each stated only when the Result and its cited reports carry it. The rest of the canvas's line (coverage window, closed time, countersign state, pack digest, skills, book, agent key, controller, developer, epoch, model) is not in any bundle and is not drawn; evidencebook#238 tracks it (#172).
- The EU AI Act page opens with one sentence of whole-number session counts, and each obligation's heading carries a derived "worst" line (the test with the most not-met sessions, else the most that could not be verified or decided), as the canvas draws them (#172).

### Changed

- Release · Go attaches `adjudications-module-v<version>.tar.gz` and its `.sha256`, the Adjudications module's bundle, beside the History card module's.
- The report levels' third-level bar is lifted for that page only: it sits in no level-1 or level-2 toggle and holds no toggle (`nestingProblems` checks both).
- `emitter-csp-browser.test.ts` asserts that every stylesheet the shipped `go/pageruntime` inserts is listed in `runtime-style-hashes.txt` (it asserted equality; the runtime is rebuilt only at a release, so a new stylesheet is listed before it ships).
- The Outcomes and EU AI Act report pages draw Steven's two design-system frames, "One glyph says what opens; its colour says who opens it" and "Five sources of text" (#123). Every toggle opens with a triangle drawn by the stylesheet (closed, open), in the reader's colour, or the view's when the depth opened it (`data-opened-by="view"`). L0 leads with a legend of the three glyphs (open by the view's depth, closed for the reader, no toggle for the core) and a one-line strip of the sources the page marks (payload and producer, each chip in the source's style; "Unmarked text is the viewer's or the report's own words"), with the payload (a conversation's turns, a tool call's arguments) and producer text (the judge's sealed rule wording, the producer's note) drawn in their source's style. Both default wording packs gain the `legend.*` keys and change their digests (`DEFAULT_PACK_SHA256`); the contract-report goldens, `go/emitter/runtime-style-hashes.txt` and the Go emitter's pinned pages are regenerated. The core, wording-pack and capsule-field sources are styled in the stylesheet but not yet tagged node by node, so the legend leaves their chips out until they are; the depth `L3` the canvas draws is not added: it is a presentation-contract change.
- The report front's tiles read "Met · of N evaluations", on one line, as the canvas draws them. The packs' digests change (`DEFAULT_PACK_SHA256`) and the contract-report goldens are regenerated (#172).

## ts 0.6.0 and go 0.6.0 (2026-10-31)

Both state viewer 0.6.0: `ts/v0.6.0`, then `go/v0.6.0` on the commit that
ships its page runtime. This release carries the History card and Outcomes
pages as Steven's canvases draw them: #173, #174, #176, #177, #178, #179, #180.

### Changed

- The History card (`capsuleviewer.standard-history/v0`) draws the window with the snapshot's time ("as of Oct 28 12:00 UTC"), the title as one row ("History card" and "Standard · last 3 months"), on the holder's own copy the "Level they see" line and the green lead box, and under the headline how many deals in the window are not counted (#173). "What it proves" no longer says the log's snapshot covers the card; it says the card names its snapshot and the page checked it against the one carried beside it, only when that check passed (#173).
- The History card draws the outcomes tally as one bar of its three counts, as the 9b canvas does and as the History frame now allows (agent-action-capsule#506): the bar's widths are the counts, it states no figure, and it is drawn for a card with a counted deal only (#180). USD, EUR and GBP size rows read "under $10", "$10 – $99", each with the canvas's chip ("27 · 26 as agreed · 1 unsure"); other currencies keep their decade in their own units (#180).
- The report front's third tile reads "Could not decide (evaluations)" in both default wording packs, as Steven's Terms Pack canvas draws it and as the results table's column already says; it read "Not evaluable". The packs keep their ids and change their digests (`DEFAULT_PACK_SHA256`), so the contract-report goldens are regenerated (#172).

### Added

- The outcome report's report lines open with one sentence of the same counts, as Steven's Terms Pack canvas opens: "188 of 244 conversations resolved: every rule that applied was met. 49 missed at least one. 7 could not be decided." Whole numbers, never a share, whether or not the presentation asks for percentages in the table below; the first count carries the total the others are of, and a report with no conversation draws no sentence (#172). A conversation no rule applied to is counted on its own ("had no rule that applied"), not as one the judge could not decide. Six new words in `contract-report-outcomes.en.json`; its digest changes.
- Each Go release carries `standard-history-module-v<version>.tar.gz` and its `.sha256` as release assets (attested like the page runtime): the History card module `capsuleviewer.standard-history/v0` in the form a plugin carries, with its manifest, script, stylesheets and wording pack, and `presentation.json`, the `cli-plugin/v1` presentations entry for them. The bundle's files and tar members carry nothing of the run (sorted, no owner, no time); the bytes are the same on every run in one build environment, and the release states the sha256 (#171).

### Fixed

- The kit's `.cv-pill` rules apply only inside `.cv-kit`. The page shell's verification banner is a `.cv-pill` outside it, and a module that inserted `kit.css` restyled the banner, so the page's frame check refused the module: capsulectl's page builder showed "The presentation for this bundle failed" for the History card (#179). The scripts that embed `kit.css` change: `receipt_unilateral.js`, `receipt_seller.js`, `receipt_bilateral.js` and `standard_history_card.js`, and their manifests' digests with them; anything that pins one of them re-pins. `history_card.js` is unchanged.

## ts 0.5.0 and go 0.5.0 (2026-10-31)

Both state viewer 0.5.0: `ts/v0.5.0`, then `go/v0.5.0` on the commit that
ships its page runtime.

### Added

- The page runtime's global carries `buildVerifiedBundleContext`,
  agent-action-capsule's bundle verifier, beside the other verifier functions
  a presentation module may call (`ts/src/browser.ts`). A module that draws a
  bundle carried inside the one the page verified, such as each member of a
  `composed/v1` bundle, verifies it with the page's own verifier. capsulectl's
  own runtime build had it until capsule-cli v0.1.0-rc24, which embeds this
  runtime instead, and such modules then refused: this repository's own
  `receipt_bilateral.js` (`src/capsule_viewer/static/receipt_bilateral.js:356`)
  among them (capsule-viewer#167).
- Calendar and by-period views over a monthly Result's daily runs
  (capsule-viewer#120; `docs/design/report-views.md`). A `charts` entry with a
  `view` member (`"calendar"` or `"by-period"`) lays several chart specs out
  in a grid, and the viewer checks each against the sealed dataset exactly as
  it checks a chart. The calendar is a Monday-first month table, a cell per
  day with the pack's lanes (each a chart spec with its own id); a day with no
  daily run reads "Not run", never 0, in every lane. The by-period table
  counts the rows of one chart by requirement and Monday-start UTC week, with
  the `out_of_scope` and `not_yet_in_force` rows in columns of their own and
  no "met" column; a row counted by two of its charts is refused
  (`view-overlap`). Every count carries Show evidence. Refusals add the
  `view-*` reasons beside the chart's. The run record type is `daily_run`; the
  viewer never names it, since a view reads it from the spec's `runs` filter.
  Words: `calendar.weekday.1` to `.7`, `period.week`, `period.not_run_days.*`
  and `view.unplaced.*`, locked like the `chart.*` words. Both default wording
  packs change, so their digests do, and the chart stylesheet's CSP hash does.
  `go/chartspec` refuses a view entry as an unsupported member, so a page the
  Go builder writes never draws one unchecked until its twin lands.

- Python receipt modules: `capsuleviewer.receipt.provider/v0`, a Mesh node's
  own receipt for an exchange it served and the payments it received
  (`receipt/provider.py`, `manifest-provider.json`, audience `keep`;
  capsule-viewer#161). It is not a deal receipt, and it holds no request or
  response text. The receipt modules also draw a bundle whose only gap is
  that its producer chose the records (interval coverage `withheld` /
  `selection_not_checkable`, every other check `pass`). It reads
  "Incomplete", with a notice that the verifier cannot check that nothing was
  left out (capsule-viewer#159).

### Fixed

- A verified or incomplete banner over a signed checkpoint no longer reads as
  checked when no witness receipt was (capsule-viewer#162, from
  evidencebook#209). A notice under the bar (`data-witness-notice`) says the
  file checks only against its holder's own signatures: `not-witnessed` when
  AAC's strict witness status is `withheld` or the bundle carries no receipt,
  `witness-unreported` when this runtime reached no strict result. A passed
  receipt draws no notice, and a failed one already fails the banner. The
  words are the Python pages' own, and the status is the one the "Witnessed
  by" line reads (`witnessStatus`), so the two never disagree. The notice is
  part of the banner's frame: a module that changes, hides or moves it is
  discarded like one that alters the banner.

- The Python evidence report and Ledger page no longer show a file as
  checking in full when its checkpoint carries no witness receipt the
  verifier checked: an amber banner or notice says it checks only against
  its holder's own signatures (capsule-viewer#163, the Python half of #162).

## ts 0.4.0 and go 0.4.0 (2026-10-29)

Both state viewer 0.4.0: `ts/v0.4.0`, then `go/v0.4.0` on the commit that
ships its page runtime.

### Breaking

- The offline page carries the bundle in a `<script type="application/json">`
  element, and a fixed inline script sets `window.__BUNDLE__` from it with
  `JSON.parse` (the emitter shell and the Go emitter's `shell.html`;
  capsule-viewer#109). The page used to write the bundle as a JavaScript
  object literal, where a `"__proto__"` member became the object's prototype:
  the page verified the bundle without that member, yet could show the
  member's fields as if the record carried them. It now verifies and shows
  what any JSON reader sees. `window.__BUNDLE__` is still set before the
  bootstrap runs, so bootstraps that pass it keep working. Code that extracts
  the bundle from a page by the text `window.__BUNDLE__ = …;` must read the
  JSON element instead.
- The core strip (capsule-viewer#81). On a verified bundle whose root is an
  Evidence Result, the core draws the strip as the first thing in L0, before
  anything a module, a section or a composed layout writes. The strip holds
  the mock-judge mark when a cited report names a mock judge, then the
  Result's sealed coverage, then each bucket's count beside its denominator
  ("of N", the evaluated population). It shows no percentage. The outcome
  and EU cards no longer draw the aggregate or the mock-judge mark
  themselves, and the generic Result page drops its own coverage line. A
  bundle whose root is no Result draws no strip.
- A module is discarded for the "presentation failed" refusal if it puts
  anything before the strip or between the banner and L0, or if it changes,
  moves or hides the strip. On a page with no Result, a module that draws
  the Result's count marks is discarded the same way. Those marks are the
  strip, `data-bucket`, `data-bucket-count` and `data-count-mismatch`.
  Presentation contract §9.1 and contract-report module §2 say so.
- The strip's stylesheet (`CORE_STRIP_CSS`) joins `CORE_RUNTIME_STYLES`.
  The emitters' CSP, `go/emitter/runtime-style-hashes.txt` and the embedded
  snippet's `styleSources` list one more hash; a host page that pins the
  embedded snippet's style hashes must add it.
- Both default contract-report wording packs gain `front.agg.of`
  ("of {n}"), so their digests change. A page built with this version
  records the new digests; a supplied pack layered over a default needs no
  change. A supplied pack is refused if it puts a percentage in any
  `front.agg.*` word the strip draws.
- The outcome and EU frame stylesheets drop their aggregate and mock-mark
  rules, so their CSP hashes change.

### Added

- Show evidence on the contract report (capsule-viewer#83). Every count in
  L1 of both layouts (the Outcomes rules table; the EU summary's "Checked
  in" count and each verdict count its result states) carries a "Show
  evidence" toggle. It lists the records the counted claims cite, each a
  link to its entry in the records section, then any cited digest not
  disclosed in this bundle, how many were counted from a claim that cites
  no evidence, and how many were counted with no claim. The list is in the
  page's HTML, so the static package shows it with no script. A count whose
  claims cite no record in the bundle reads "Unsupported" instead, and one
  that no claim stands behind reads "Interpretation". Clicking inside the
  list leaves the row's own drill-down as it was. Where a host loaded the Show-evidence component
  (`static/show_evidence.js`), opening the toggle also draws each claim side
  by side. Each record's entry in the records section lists the counts that
  cite it, as "Cited by" links back. The default wording packs gain the
  `evidence.*` entries; the ones that say what a page does not show are
  locked.
- The deal receipt modules (Python and the module-slot scripts) draw three
  cases, read from the verifier's composed result and never from a
  producer's label (capsule-viewer#124, #137): stamped by both (two carried
  copies whose joins all derive `agree`, each agreement corroborating, one
  deal; ours in blue, theirs in
  amber and labelled "as received"), your receipt only (one carried copy,
  the other party's member a carried `absence`, every join deriving
  `one_sided`; the missing member is drawn grey and dashed, saying when it
  was asked) and no record (the holder's own copy alone, as the unilateral
  and seller keep pages). A `refusal` member makes no receipt, so the page
  declines the bundle. Two copies that miss the first case read "not
  stamped by both", never drawn like an agreement, and no side takes the
  negative tone. Only the holder's page says "your" and lists the sentences
  for their agent; a page cut for someone else names each side by its role,
  and a single copy cut for someone else draws no sides.
  "Your receipt only" rests on the recorded ask: when agent-action-capsule's
  `receipt_document` record kind lands it adds a line to this case without
  changing it.
- History card module (`capsuleviewer.standard-history/v0`) draws a
  standard_history/1 card as the 9b History card, with the consumer/en
  wording pack (capsule-viewer#134, #149). It reads an evidence-bundle/v2
  whose root record's `agent_input` is the card, with an
  `x-standard-history/v0` block carrying what a receiver holds beside it.
  A shared card (no `deals` in the block) shows its counts as the holder's
  statement, with `counts_recompute` not checked. A block that carries
  `deals` is the holder's own copy: it is drawn under the PRIVATE banner,
  with the sentences for their agent. Its counts are recounted from the
  deal entries only when the block also carries `policy` and `as_of`;
  without one, that check reads not checked and the counts stay the
  holder's statement. The six checks of the standard-history spec §6 run, and a
  card that fails them draws none of its counts. `anchor_inclusion` is
  always shown as not checked, the page never says a signature or a witness
  was checked, and no ratio or percentage is drawn. The rules module
  (`capsuleviewer.rules/v0`) now forbids `x-standard-history/v0`, as it
  already forbids `x-history-selection/v0`, so no bundle selects both the
  rules module and the History card.
- Charts from a checked spec (capsule-viewer#82;
  `docs/design/chart-spec.md`). The builder's new `charts` setting takes
  Vega-Lite v5 specs in a closed subset. Each spec is checked against the
  dataset the Result names (`plan_ref`, `dataset_ref`) and drawn in L1 as
  SVG by the viewer's own code: a caption with the population and window,
  a "derived" label, and a table of every value, each with Show evidence or
  a label. A unit with no run record reads "Not run", never 0, and only on a
  plan with exactly one window node. A spec that does not match refuses the
  build, and a page that carries one anyway shows the core's notice instead
  of the chart. The page's "How this page was checked" section states each
  spec's SHA-256. `fragment` with charts is unavailable
  (`fragment-has-charts`). Go: `go/chartspec` checks the same shared vectors
  (`vectors/chart-spec/`), and `OfflineOptions.Charts` carries specs in the
  Go offline and embedded pages. `render-report.mjs` gains `--charts` and
  `--format static`, and the page shell gains a `<noscript>` line pointing
  to that scripts-off copy. The page runtime and the npm package depend on
  `@action-state-group/agent-action-capsule` 0.10.0, whose
  Result reader accepts `plan_ref` and `dataset_ref`
  (agent-action-capsule#443); the "Verified by" line names it.

### Changed

- The Show-evidence component's `side.unsupported` reads "not all disclosed
  in this bundle" rather than "not all in this bundle": a capsule carried
  by a record whose disclosure is withheld reads unsupported, though the
  bundle carries it.
- The page runtime and the npm package depend on
  `@action-state-group/agent-action-capsule` 0.10.0 and
  `@action-state-group/cll` 0.3.0 (were 0.8.0 and 0.2.1), and `go/pageruntime`
  ships a runtime built on them (capsule-viewer#115, with 0.10.0 from #82
  above). AAC's strict verifier (from 0.9.0) now checks a signed checkpoint
  in the browser, so a page whose records and checkpoint verify reads verified where it read incomplete ("checkpoint
  signature not checked here", `checkpoint_verifier_unavailable`), and a
  forged checkpoint reads failed. In a page with no SubtleCrypto the
  checkpoint signature is checked too (a forged one reads failed), but strict
  verification does not run there, so the producer signatures stay unchecked
  and the page reads incomplete. The runtime now also bundles `@noble/curves`
  and `@noble/hashes` 2.4.0 (MIT), which cll 0.3.0 uses for the Ed25519
  check; `go/pageruntime/THIRD_PARTY_NOTICES.md` reproduces their license.

## ts 0.3.0 and go 0.3.0 (2026-10-28)

The first release under RELEASING.md's pairing rule: `ts/v0.3.0` is tagged on
this merge, and `go/v0.3.0` follows on the commit that ships its page runtime.
Both state viewer 0.3.0. There was no ts 0.2.0, because the Go module had
already used 0.2.0. Go entries below include changes first tagged in
`go/v0.1.1` and `go/v0.2.0`. `go/v0.1.1` has its own section further down;
`go/v0.2.0` has none.

### Breaking

- The page shell (`renderEvidenceGraph`, the emitter shell and the Go
  emitter's `shell.html`; capsule-viewer#60):
  - Every page has a width and padding: the theme's `--aac-page-width` and
    `--aac-gutter` now default to 60rem and 1rem (they were `none` and `0`),
    and `--aac-page-pad-block` is new. A module's own `.cv-page` drops its
    width and padding inside it. The outcome and compliance cards keep their
    own frame (`#app.cv-shell-chrome`).
  - The verdict is a pill at the top of the page, after the presentation
    header, in the words of agent-action-capsule's presentation contract
    section 6.2 (capsule-viewer#79): one of its five states, drawn from
    AAC's `verificationBanner`, with each line exactly
    `vectors/viewer-core-text/core-text.json`. `data-verify` is `checking`
    while the checks run, then `verified` only for a `valid` verdict,
    `incomplete` when no check failed but some were not run (a bundle with
    unsigned records or an unsigned checkpoint, which earlier read as
    verified), `failed`, or `unable`; the pill also carries `data-verdict`
    and `data-checkpoint`, and a `[data-banner-detail]` line under the bar
    names the verifier's findings. The words "Contents checked" and "Check
    failed" are gone, as are the pill's `role="img"` and `aria-label`: its
    visible line is the whole verdict. A module that changes, moves, hides
    or restyles the banner or its details line while it renders, by its
    nodes or by a stylesheet, is discarded for the `presentation-failed`
    refusal, on the live page and when the static page is built. The static builder's `verification`
    is the same state (`"verified" | "incomplete" | "failed"`, type
    `StaticVerification`), as is its notice's `data-built-verification`.
    An embedded mount (`mountPresentation`) draws the same elements
    (`.cv-shell-bar`, `.cv-pill`, `details.cv-checked`) and leaves their
    styling to its host page: the viewer sets no page-level style on a page
    it does not own.
  - The verification page is folded into one `<details data-checked>`
    section, "How this page was checked", closed when the bundle verified.
    It is now the rendering's last element, with the
    `[data-page="verification"]` section inside it.

- Python `capsule_viewer.ledger`: the page is drawn over an evidence file the
  ledger's producer wrote, such as `capsule-emit bundle LEDGER --all`; the
  viewer no longer builds one. `ledger_bundle()` is removed,
  `check_and_render(bundle, *, source, depth)` takes that bundle instead of
  the ledger's records, and `python -m capsule_viewer.ledger BUNDLE.json`
  reads a bundle file instead of a JSONL ledger. Requires capsule-emit 0.12
  (`capsule-emit>=0.12,<0.13` in the `evidence` and `dev` extras), which
  removes the `permalink.build_bundle` this used (capsule-emit#338).
- The contract-report module's own words moved off the `report.*` prefix
  onto `card.*`: `report.*` is reserved by agent-action-capsule
  spec/contract-report-v1.md section 3 (`report.title`, `report.summary`),
  and the module's own words must stay off every section 3 prefix. A pack
  carrying the old `report.*` keys for the module's own concepts no longer
  reaches them.
- Both default wording packs bump to `@2`
  (`capsule-viewer/contract-report/outcomes@2`,
  `capsule-viewer/contract-report/eu-ai-act@2`); their `wording_sha256`
  changes (#52 adds section 3 enum defaults and the resolved-conversation
  out-of-scope header split). A pinned `@1` digest no longer matches.

### Added

- `go/pageruntime` ships the page runtime (capsule-viewer#111): the
  `evidence-graph.iife.js` that `ts/scripts/build-iife.mjs` builds, committed
  as built at the commit `pageruntime.Commit` names, as `IIFE` with its
  `SHA256` pin, beside its NOTICE and THIRD_PARTY_NOTICES.
  `scripts/pageruntime.sh` rebuilds it there and compares it byte for byte
  (CI), or refreshes it with `--write`.
- The runtime's global `EvidenceGraph` carries the verifier functions a
  presentation module may call, beside `registerPresentation`:
  `buildResultRoot`, `disclosureOf`, `ed25519Available`, `verifiedPayload`,
  `verifyDisclosureEnvelope` and `verifyProducerEnvelope`,
  agent-action-capsule's own functions re-exported from `ts/src/browser.ts`.
- `go/presentation` declares the report page's block names:
  `CardExtension` (`report-card/v1`), `PresentationExtension`
  (`presentation/v1`) and `ContractReportExtension` (`contract-report/v1`).
- The embedded packaging writes a snippet a host page inlines
  (action-state-group/capsule-cli#254). Given the core runtime,
  `buildPresentation(..., {format: "embedded"})` also returns `html`, the
  snippet `emitEmbeddedHtml` writes. It makes `mount`'s
  `renderEvidenceGraph` call, with the bundle in a JSON data element. It
  also returns `scriptSources` and `styleSources`, the hash sources a strict
  host CSP must allow.
- The Go emitter writes the fragment and embedded packagings
  (action-state-group/capsule-cli#254). `BuildPresentationFragment` and
  `EncodePresentationFragment` write the `aac.presentation-fragment/v0`
  token and refuse an over-long token or URL with `*FragmentTooLargeError`.
  `BuildEmbeddedHTML` writes the embedded snippet. Both match the
  TypeScript builder byte for byte on seeded vectors that the TypeScript
  tests generate (`go/emitter/testdata/fragment-vectors.json`,
  `embedded-vectors.json`).
- The deal receipt modules (unilateral and seller; Python and the module-slot
  scripts) show the errand's journey under "How it went" (capsule-viewer#53):
  one row per move in the sealed report's `journey`, in order, as who moved
  ("You", "Your agent", "The other side") and what, opening to the step it was
  read from. A switch of merchant is the user's move. The words are the
  receipt pack's `journey.*` keys, mirrored from capsulectl's by test, and
  match capsulectl's own deal page for the same bundle. A shared copy and a
  report with no journey show no section.

- The Outcomes rule table draws each requirement of the cited contract that the
  Result's `requirements_covered` leaves out as a "not covered" row, in a group of
  its own (capsule-viewer#96; agent-action-capsule#355). It is in no
  conversation, count, column or sentence on the page, and a card without
  `requirements_covered` is unchanged. New wording keys
  `lines.rules.not-run` and `lines.rules.not-run.h` in the Outcomes pack
  (`@2`, still unreleased). `spec/contract-report-module-v1.md` §2 gains a bullet for it.
- The presentation contract's text, schema, examples and checkers, moved from
  agent-action-capsule at `60a5b11` (agent-action-capsule#379), with every
  public name unchanged: `spec/presentation-contract-v0.md` (without the
  parts that stay in agent-action-capsule, which it cites there: the
  "Verified" gate, the check lists and banner words, the refusal sentence,
  evidentiary words and `sha256-jcs-nonce256`, and I3, in
  agent-action-capsule's `spec/verification-display-v0.md`, and the
  deprecation table, in its `spec/REGISTRY.md` section 14),
  `spec/contract-report-module-v1.md` (sections 2 to 4 of
  agent-action-capsule's `spec/contract-report-v1.md`, which keeps the block),
  `spec/presentation-builder-v0.md`, `schemas/presentation-manifest-v0.json`
  and its examples, `schemas/check_presentation_manifest_examples.py`, and the
  wording-pack half of `schemas/check_contract_report_examples.py`, which
  reads byte copies of agent-action-capsule's Result schema and rendering
  cases pinned by SHA-256 (`schemas/README.md`). The moved text keeps its
  BSD-3-Clause licence (`LICENSE-BSD-3-Clause`). `scripts/check-moved-spec.py`
  checks that the text changed only by its declared edits, and CI runs it and
  both checkers on every pull request.
- A wording pack may not carry a key that begins `core.`: the prefix is
  reserved for the core's own text (presentation contract section 7.4), and
  `$defs/WordingPack` rejects such a pack (`neg-wording-pack-core-key.json`,
  with its mutant, and `wording-pack-core-key-cases.json`). Carried from
  Steven Mih's agent-action-capsule#356, with thanks.
- capsule-viewer now carries the presentation registry runtime, moved from
  agent-action-capsule at `60a5b11` unchanged, names included
  (agent-action-capsule#379): in TypeScript the registry
  (`ts/src/presentation-registry.ts`), the built-in manifests
  (`ts/src/builtin-manifests.ts`) and the fragment packaging
  (`ts/src/presentation-fragment.ts`), exported from the package and used by the
  viewer in place of agent-action-capsule's; in Go the package
  `github.com/action-state-group/capsule-viewer/go/presentation`. The
  presentation-resolution corpus moves with them to
  `vectors/presentation-resolution/`, regenerated byte for byte by
  its generator in `npm test` and run in full by both languages, with the
  agent-action-capsule bundle vectors and manifest examples it reads
  vendored under `ts/test/testdata/aac-vectors/`. The Go module now
  requires agent-action-capsule Go v0.14.0.
- The verification page's extension rows carry `data-interpreter`, the id of
  the interpreter that showed the block, when one did, as
  agent-action-capsule's renderer wrote it (agent-action-capsule#379).
- The contract-report module (`ts/src/contract-report.ts`): one view for the
  Outcomes report and the EU AI Act Results, with the module's own words
  taken from a wording pack (`aac.wording-pack/v0`). Not in the pack: what
  the bundle itself states (the producer's obligation titles and test
  names, in italics; sealed rule wording) and two lines
  agent-action-capsule's outcome model writes (the outcome statement and
  the resolution rule); the module never takes its own words from a bundle
  (presentation contract section 6). Two default packs ship
  with the viewer, never in a bundle: `ts/src/wording/contract-report-outcomes.en.json`
  and `ts/src/wording/contract-report-eu-ai-act.en.json`. A host passes its
  own pack as the page's `wording` (bound by `wording_sha256`, the pack the
  presentation builder already carries); its entries replace the default
  pack's. A pack changes words only: every entry it replaces must keep the
  same `{placeholders}`, two verdicts may not share a word or take another
  verdict's default word, and the grouping is fixed, or the pack is refused and no card is drawn. The lines that say what the page checked
  or didn't, what the bundle withholds or doesn't state, and which text is
  the producer's rather than evidence are locked (`LOCKED_ENTRIES`): a pack
  that rewords one is refused. The presentation builder refuses a pack that
  doesn't fit the selected report, naming every problem, as
  `ts/scripts/render-report.mjs` does; `render-report.mjs`
  draws a page from a bundle with a pack. The grade-ladder word set the cards
  kept behind a code flag (`LADDER_WORDS`, removed) is now just a pack.
- One nesting rule for every report page (SEAMS ruling 11): a level-2 toggle
  inside a level-1 toggle, never deeper (and, in `nestingProblems`, never
  inside another level 2). `nestingProblems` in
  `ts/src/report-levels.ts` and `capsule_viewer.kit.check_nesting` check it;
  both cards pass with every toggle open. The receipts adopt it in #47.
- Golden pages for both cards, closed and fully open
  (`ts/test/goldens/contract-report/`).
- The outcome report and EU AI Act obligations cards carry a short block on
  their front, outside every toggle, that says who judged, who witnessed and
  what verified:
  - **Judged by:** each distinct judge pin the cited reports state, with its
    count (never one picked for all); the model only where every report with
    that pin states the same components and they recompute to it, else why
    no model is shown. Withheld reports read "withheld" with their count,
    reports the bundle does not carry are counted with their judge "not
    stated", and results recomputed by a checker are named as such.
  - **Witnessed by:** the witness receipts in `checkpoint.witnesses` as the
    bundle states them (this page does not check them), else "not stated".
    Placeholder entries and entries that cannot be read are counted, never
    named as witnesses. Then the checkpoint's log id, size and root, and
    whether this page could check its signature.
  - **Verified by:** this page's code, by package name and version, at the
    commit the build was made from (the first 12 hex characters), or
    "commit not stated" when the build didn't supply one, with the
    verifier and its version (`ts/src/viewer-build.ts`, held to the
    installed packages by a test and by the page runtime build), and the
    tool that built the bundle as the bundle's own report names it, which
    this page does not check, with its version or "version not stated".

  Every value comes from the verified bundle or the viewer's build constants
  and is set as text only. Strings from the bundle (model ids, checker refs,
  witness addresses, log id, producer and version) are quoted and capped at
  120 characters, so they never read as the page's own words. New runtime
  style hashes in `go/emitter/runtime-style-hashes.txt` and the Go goldens.

- The contract-report module resolves on `contract-report/v1`
  (agent-action-capsule#352), registered in place of
  `aac.builtin.result-contract-report/v0`, never beside it
  (spec/contract-report-v1.md section 4). It reads section 3's keys
  (`report.title`, `report.summary`, `group.<segment>.title`,
  `row.<requirement_ref>.label`/`.detail`/`.not_evaluable`,
  `verdict.<value>`, `sufficiency.<value>`, `tier.<value>`,
  `grade.<value>`, `status.<value>`), layered over the module's own
  default pack entry by entry: a host layer that does not check (digest,
  shape or fit) is refused and contributes no words, and the card draws
  with the default layer and a visible notice. A `verdict.*` or `tier.*`
  word is read through the layout's own key and checked as it is, and may
  not differ from that key in the same pack; the claims' assurance words
  (`status.*`, `grade.*`, `sufficiency.*`) are locked. A Result whose
  claims the card cannot place one by one (claims under more than one
  `contract_ref`, a requirement judged more than once in one conversation,
  claims of another type or id shape) is drawn as the generic Result page
  with a note, so no claim is merged or left out. Tuning details in
  `ts/README.md`. By Jody Edmondson (#58), completed by Ethan Zhang.
- Requires `@action-state-group/agent-action-capsule` 0.8.0 (it was
  0.5.0; 0.6.1 adds the `contract-report` interpreter id, #72, 0.7.0
  exports `verificationBanner`, capsule-viewer#79, and 0.8.0 removes the
  presentation registry and the page renderers that moved here,
  agent-action-capsule#379), which
  carries the `contract-report/v1`
  registration (#352), `out_of_scope`/`applies_from` (#368, #363, 8732264) this release also ports onto `compliance.ts`,
  `compliance-view.ts`, `outcome-report-view.ts` and the generic Result
  page: a judged-out-of-scope claim is its own count, in the population,
  never "met" and never "not applicable"; a claim not yet in force is
  readiness only, outside the population, unless it failed verification.

- One record view in the core (capsule-viewer#76): the check section's
  "Records in this bundle" lists every record once, each with its own
  address `#record-<capsule id>`, its times, seal status and disclosed
  content. Content modules (`ts/src/record-content.ts`) draw content they
  recognise; the conversation module draws chats, and content no module
  recognises is shown as recorded, indented.

### Changed

- One token source (capsule-viewer#71, part 1): `tokens/tokens.json` now
  generates the kit's `TOKENS` and `--cv-*` stylesheet block, the emitter
  shell's `--aac-*` block (Go and TypeScript copies) and the outcome and
  compliance frames' variables, and `tests/test_tokens_sync.py` fails when a
  generated file differs. Emitted pages are byte-identical.

- Go: `presentation` takes the page's verification gate and its reading of
  a producer selection from agent-action-capsule's `go/bundle`
  (`bundle.Verified`, `bundle.VerifyBundleForPage`, in AAC Go v0.14.0)
  instead of carrying copies, so AAC owns the one verification reading
  (agent-action-capsule#379). `presentation.Verified` is removed; use
  `bundle.Verified`. `DescribeBundle` is unchanged.
- With agent-action-capsule 0.8.0 (agent-action-capsule#379), with no
  change on the page:
  - The verification gate is AAC's own `bundleVerified`, which
    `ts/src/presentation-registry.ts` re-exports in place of its copy.
  - AAC's verification page model no longer carries presentation refusals.
    The registry lays them over it: `presentationExtensionRows` replaces the
    row of an extension a refused module requires with its refusal row,
    taking the integrity words from the row's own `integrity`, and
    `presentationRefusalNotices` gives the line for each refused module with
    no row. `PresentationExtensionRow` and `PresentationRefusalNotice` are
    capsule-viewer's own types for them.
  - The deprecated aliases `outcome-report/v1` and `eu-ai-act-compliance/v1`
    keep their reader and their rows: `ts/src/outcome-report-presentation.ts`
    is AAC 0.7.0's reader, and `ts/src/alias-interpreters.ts` defines the
    `outcome-report-card` and `compliance-card` interpreters AAC removed,
    until the alias path is removed here.
  - The page runtime (`dist/evidence-graph.iife.js`) bundles AAC through
    its own browser entry, so the esbuild plugin `ts/scripts/aac-browser.mjs`
    is removed.
- AAC 0.8.0's outcome-report model reads a criterion with no claim as not
  applicable only when the Result's `excluded_not_applicable` accounts for
  every missing claim, and otherwise as the new verdict `no_claim`, a gap
  (agent-action-capsule#355). The outcome card draws a `no_claim` criterion
  in the words of one no judge decided ("could not decide"), counts it with
  the rule's undecided conversations, and names it in the conversation's
  sentence without a judge: "this bundle holds no rule result for {names}"
  (new keys `lines.sentence.undecided.gaps`,
  `lines.sentence.undecided.gap-note` and `lines.pf.verdict.no_claim`, "no
  claim", in the proofs). Such a Result's page changes: those criteria no
  longer read as not applicable.
- The moved spec text cites agent-action-capsule's
  `spec/verification-display-v0.md` and `spec/REGISTRY.md` section 14, now
  that they exist (agent-action-capsule#400), in place of the presentation
  contract sections they came from. The vendored agent-action-capsule files
  are re-copied at `b646f94`, and `scripts/check-vendored-aac.py` pins that
  revision itself (`--print-rev`), apart from the revision the spec text
  moved from.

- "Witnessed by" on the front of both cards says the witnesses are "stated by
  the bundle, not checked here" (SEAMS ruling 12), in place of "as the bundle
  states; this page does not check witness receipts".
- "Witnessed by" on the front of both cards follows agent-action-capsule's
  strict witness status alone, as the banner already did (capsule-viewer#46,
  from evidencebook#115). The contract-report modules now get AAC's strict
  result as `verification.strict`. A receipt AAC passed reads "receipt
  checked here, and it verifies". One AAC could not check keeps "stated by
  the bundle, not checked here". When AAC fails any entry, nothing on the
  line reads as witnessed: it says "not witnessed", and names each failing
  receipt with AAC's reason and counts the entries it cannot read (or, for
  any other failure, quotes AAC's findings). The folded line reads "witness
  receipts partly checked here" when only some receipts passed. A page's
  context has no witness directory, so on today's pages a well-formed
  receipt reads as not checked. The line carries the state in
  `data-witness` (`verified`, `not-checked`, `invalid` or `absent`). New
  locked keys in both default packs: `prov.witness.verified`,
  `prov.witness.invalid`, `prov.witness.failed`, `prov.witness.failed-entry`,
  `prov.witness.invalid.unreadable.one` and `.other`,
  `prov.witness.invalid.findings`, `prov.brief.witness.verified`,
  `prov.brief.witness.partly-checked` and `prov.brief.witness.invalid`. Both packs'
  digests change.
- The report proofs name the wording pack that drew the card ("Words"), and
  now every wording layer applied, by digest -- the built-in default's too,
  even on a default-only page. A few default words moved with the rewrite:
  `judge.note.sure`, `lines.hc.lede`, `lines.line.added.help` and
  `lines.line.undecided`; no style changed, so no CSP hash moves.
- The outcome report and EU AI Act obligations cards have two levels and no
  more. The summary states what was checked and the result per line in plain
  words. A first toggle on a line lists the conversations behind it in place,
  each one readable as it stands: the result, rule by rule or test by test
  with the test names, and the conversation as a chat (User, Agent, tool calls
  and tool results). A conversation is never a toggle of its own. The second
  toggle is that conversation's proofs: record ids, digests, the judge pin and
  how to recompute. One more second-level toggle at the foot of the page holds
  the proofs for the whole report. No `<details>` sits inside more than one
  other, and a first-level toggle never holds another. Toggle bodies are built
  when first opened, and each conversation's body when it scrolls near the
  view. Shared code is in `report-levels.ts`.
- The missed line still says why conversations missed: the producer's sealed
  reason code by its label in the terms, else the first rule not met, then
  the missed conversations under each reason, inside the same toggle.
- Tool results are shown exactly as sealed. JSON is indented only when that
  changes nothing but whitespace; a number JSON cannot hold exactly, a
  duplicate key or a differently written escape keeps the original text.
  Tool arguments are shown as the outcome report model hands them over, and
  the page says so: at agent-action-capsule 0.5.0 `transcriptTurns`
  re-serialises them, so a number JSON cannot hold exactly may already be
  rounded. They are never called verbatim.
- A conversation that could not be decided, or where no rule applied, is no
  longer counted as missed. One with no rule result at all reads "could not
  decide", never "no rule applied".
- Results are worded met, not met, did not apply and could not decide. No
  bundle setting chooses the words (presentation contract section 6): the
  grade-ladder set (established, failed, not present, inconclusive, not
  checked) is the module's own vocabulary in `report-levels.ts`, off, for a
  viewer-side wording pack to select once packs reach the modules. A failed
  or unsupported claim reads "failed verification" or "evidence missing", in
  a neutral tone. An undecided rule whose report is withheld reads "could
  not decide" with the note that the report is withheld; one whose report is
  in the bundle but cannot be read says that instead. Neither reads "not
  checked". The ladder never says "established in every session".
- A claim that failed verification, or whose cited evidence is not in the
  bundle, is its own state, never counted as "not met": the outcome card
  shows a "Could not verify" line and, when a bundle has any, its own column
  in the rule table; the EU card counts such sessions apart from the
  exceptions and draws no finding for them.
- An undecided conversation says no rule result was "not met", never "no
  rule was broken": the records do not show that an undecided rule was met.
- An EU obligation reads "No exceptions", in the ok tone, only when every
  one of its tests was met by at least one session. When none of its tests
  could be checked it reads "Could not be checked"; when some could not, the
  pill is neutral and says how many. A test with no result never reads as a
  pass.
- The EU card's obligation pill speaks only for the sealed counts. Whether
  an obligation is in force is the producer's `applicability`, shown in the
  producer's italic line beside the title, never in the pill. The regulation
  named in the heading, finding ids and severities are set as the
  producer's too; an unknown severity gets no colour of its own.
- The proofs say the judge's note is derived from its probabilities only
  when every rationale is the judge's probability line.
- A conversation body built lazily holds no print listener of its own: one
  `beforeprint` listener per page builds the bodies still in it, so a host
  that re-renders the card keeps no old model alive.
- Pages built from bundles that withhold the reports read the period, the
  case record and the EU tiers from what the bundle does carry, and say the
  judge pin is withheld rather than "not stated". Only withheld reports are
  called withheld; a report that does not match what was sealed, cannot be
  read, or whose capsule is missing or does not check out, is named as such.
  A case taken from the claims (every report withheld) shows its conversation
  as the case every claim cites, never as the conversation the judge read. "Terms locked" and "Agreed with the counterparty"
  are drawn only when a bundle states them.
- Both card stylesheets changed, so `go/emitter/runtime-style-hashes.txt`
  and the Go goldens carry the new CSP hashes.
- Requires `@action-state-group/agent-action-capsule` 0.5.0 (ts), which
  carries the outcome report model change (model-named case ids,
  `reportState` and the withheld-report helpers, the `cited` transcript
  state). `ts/src/record-dating.ts` repeats three of its unexported
  functions until a release exports them.

- The contract-report page layout (capsule-viewer#75): the mock-judge line
  is a mark under the report title; the provenance line opens the L1 card
  and no longer names the mock judge; every panel starts at one inset
  (`--aac-inset`); count headers stay on one line on wide screens; the EU
  report has the same white header as the outcome report.
- A conversation opens in place inside its card, with close controls at
  both ends and a link to its record (capsule-viewer#76). On a static page
  the card links to the record instead, so each conversation is in the page
  once.

### Fixed

- The verification section's summary line names the signature checks that
  were not run, each by its own words (for example "checkpoint signature not
  checked here"), instead of the fixed "signatures not checked here". Under
  AAC's strict verdict in a browser, where only the checkpoint signature
  cannot be checked, the line no longer says the producer signatures, listed
  as checked beneath it, were not (capsule-viewer#118).
- A report page's "Verified by" line says "plus unreleased changes" after the
  viewer version when the page runtime was built from a commit that no tag
  `ts/v<version>` points at, so a page drawn by code newer than `0.1.0` no
  longer reads as the `0.1.0` release (capsule-viewer#118). A build from the
  tagged release reads as before.
- The banner frame check discards a module that covers the banner with a
  layer the browser hit-tests, or clips it (capsule-viewer#125). After
  comparing computed properties, it hit-tests the centre of every character
  of the bar and the details line that is in view where the reader is. A
  layer of the module's, or a module rule laying out `<head>` or `<style>`,
  found over a character discards the module, unless it paints nothing there
  (a faded-out dialog, an empty container for toasts). The host's own
  elements are passed over. An overlay with `pointer-events: none` is found
  too. Every box that clips the banner, from `<html>` to the banner's own
  elements, may not shrink by more than a scrollbar, wherever the reader has
  scrolled. The bar's place now maps each scroll offset into viewport px
  through the transforms above it, which are compared exactly, instead of
  through the container's size ratio. Nothing is scrolled to measure, so a
  reader's scroll, smooth or not, is left as it was. The whole check runs
  again once the page settles (after the next frame and the timers then
  due), so a toolbar or modal a module opens just after its render returns is
  caught too. The routes capsule-viewer#117 left open are closed:
  - an opaque layer drawn by `head`, `style` or the module's own content;
  - a scrolling host shrunk to zero height;
  - a fractional host height skewing the place bound.

  An honest module now renders while the reader scrolls inside a rotated
  host. Not found:
  - paint the browser does not hit-test (an outline, a shadow, a reflection);
  - a layer whose `pointer-events: none` is set important inline or in the
    module's own cascade layer;
  - a layer over words out of view when the check runs;
  - anything a module draws after the settle.

  The check targets a module's mistakes, not trusted code written to hide the
  banner, which the builder's pin governs (see capsule-viewer#125). The Go
  module ships the runtime built with this fix (`go/pageruntime`).

- The banner frame check discards a module whose stylesheet scales, moves,
  clips or hides the banner by styling `html`, `body` or another ancestor of
  the page root, or pushes the banner's words out of view with padding or a
  border (capsule-viewer#117). Earlier it read only the root, the bar and the
  details line, and not their paddings or border widths, so `transform`,
  `scale`, `translate`, `opacity`, `filter`, `clip-path`, `mask-image`,
  `contain`, margins, paddings, borders or `position` kept the render while
  the banner shrank, left the page or was clipped. It now compares the same
  computed properties on every ancestor up to `<html>`, before and after the
  module renders, and adds `mask-image`, `contain`, the paddings and the
  border widths to what it compares on the banner and the root. On an
  ancestor, `top`, `left`, the vertical margins, paddings, border widths and a
  transform's translation are compared to within the same 9px as the side
  margins, since an embedded host that places its widget with percentages
  moves them when the page grows a scrollbar; `right` and `bottom` are not
  compared there. Because those shifts add up across ancestors, the bar's
  place in the document is bounded too: it may rise by at most 9px and move
  sideways by at most 18px, wherever the reader has scrolled. A host that
  centres a growing widget vertically lifts the banner by itself, and an
  honest module there is discarded (it fails closed). A module that restyles
  `html` or `body` in any other compared property is discarded. The routes it
  left open are closed by capsule-viewer#125 (above).

  The Go module ships the runtime built with this fix (`go/pageruntime`).

- The banner frame check no longer discards a module render when the page
  grows a classic scrollbar (capsule-viewer#113). A computed `auto` side margin
  is its used width, so the shell's centred page root and bar changed by half
  the scrollbar width; the side margins are now compared to within 9px
  instead of exactly. This assumes a classic scrollbar of up to about 18 CSS px;
  at a very low page zoom a module that makes the page scroll can still be
  discarded (it fails closed).

- The deal receipt modules (Python and the module-slot scripts) read a copy
  whose report capsulectl seals as a standalone record in `x-deal-report/v0`,
  on no log (capsule-cli#294; capsule-viewer#104). Earlier they matched no
  module for any copy capsulectl cut since that change. The signature of that
  record is checked by capsulectl verify, not by the module: the module reads
  the report only when the verifier reported its check as passed, and says
  only that reported status.

- The composition section (`composed/v1`) fits the page at 1280px and in
  print (capsule-viewer#57). Its tables were wider than the page because the
  ten-column members table, and the joins and agreement tables, carry
  unbroken 64-hex ids. A value cell may now break anywhere, with the full id
  still the cell's text, and on screen each table sits in a container that
  scrolls sideways instead of widening the page. The section inserts its own
  scoped stylesheet (`COMPOSED_CSS`), so the emitters' CSP lists one more
  core runtime style hash (`go/emitter/runtime-style-hashes.txt`).
- A static page shows every toggle's content when a reader opens it
  (capsule-viewer#67). The builder builds every body still pending before
  it writes the page (rule rows, test rows and their sessions, proofs),
  with the toggles' own builders, keeping each toggle open or closed as
  the depth left it; before, only the records section was built and a
  closed toggle at L0 or L1 opened empty. The static result now returns
  the page's size (`bytes`) and its budget (`limit`): 16 MiB by default
  (`STATIC_PAGE_DEFAULT_BUDGET`), changed with `maxStaticBytes`. A page
  over it is refused as `static-too-large`, and a body the builder cannot
  build as `static-body-unbuilt`; `availablePackagings` reports both.
- The two report notes on tampering (`groups.vd.note`, `lines.rp.tamper`) say
  what a bundle that did not verify now gets: no report, the red "Check
  failed" callout, the checks that failed and each record's id and status,
  with no record content. They said
  the whole page was replaced by a banner, which stopped being true with
  capsule-viewer#74 and #76.
- A capsule id the bundle lists more than once has one entry in "Records in
  this bundle", with one address and a note of how many times it is listed,
  and the summary counts ids, naming listings when they differ; it had an
  entry per listing and only one address.

- The verification page lists `contract-report/v1` as interpreted, shown by
  the page's module, when the contract-report module drew the page; the
  earlier `outcome-report/v1` or `eu-ai-act-compliance/v1` block it drew its
  card from is still listed as interpreted beside it. It read "not
  interpreted" before. Takes agent-action-capsule 0.6.1, which adds the
  `contract-report` interpreter id (agent-action-capsule#377). (#72)

- The outcome report counts the criteria each conversation was judged on
  instead of always saying "nine", and fits a 390px viewport: the header
  stacks at narrow widths, and the day calendar keeps each date on one line.
  Ported from agent-action-capsule#323. The Go emitter's CSP hash for
  `OUTCOME_REPORT_CSS` (`go/emitter/runtime-style-hashes.txt`) follows, so a
  page whose runtime carries the new stylesheet is not blocked.
- The EU AI Act obligations card dates each session by its cited case record,
  as the outcome card does, instead of by the day its reports were sealed: a
  backfilled record by its `source_asserted_at` ("source says",
  self-attested), with the import time and sealed day in the session's proofs;
  a plain record by its own timestamp; otherwise the sealed day. The header
  says "judged" only for sealed days, and What ran shows the period, the
  sealed days and the outcome card's dating note. Ported from
  agent-action-capsule#193. No style changes, so no CSP hash moves.

## go 0.1.1 (2026-10-20)

Go module only (tag `go/v0.1.1`); there was no ts release. The same entry is
also listed under ts 0.3.0 above, the first ts release to carry the change. In
the Go module this release changed only the CSP hash for `OUTCOME_REPORT_CSS`
in `go/emitter/runtime-style-hashes.txt`: the criteria count and the phone
layout are in the TypeScript runtime. The new hash replaced the old one, so
a page whose runtime carries the ts 0.1.0 outcome stylesheet has it blocked by
this emitter.

### Fixed

- The outcome report counts the criteria each conversation was judged on
  instead of always saying "nine", and fits a 390px viewport: the header
  stacks at narrow widths, and the day calendar keeps each date on one line.
  Ported from agent-action-capsule#323. The Go emitter's CSP hash for
  `OUTCOME_REPORT_CSS` (`go/emitter/runtime-style-hashes.txt`) follows, so a
  page whose runtime carries the new stylesheet is not blocked.

## ts 0.1.0 and go 0.1.0 (2026-10-16)

The first release of the npm package and of the Go module (tag `go/v0.1.0`).

### Added

- The page emitter and presentation builder, moved from agent-action-capsule
  (agent-action-capsule#281) and still pinned to the same Go/TypeScript
  byte-parity goldens and CSP hashes:
  - Go: package `github.com/action-state-group/capsule-viewer/go/emitter`,
    the former `github.com/action-state-group/agent-action-capsule/go/emitter`,
    with the same API. It depends on agent-action-capsule's Go module v0.8.0.
  - TypeScript: `emitEvidenceGraphHtml`, `buildPresentation`,
    `offlineHtmlFromFragment` and the rest of agent-action-capsule's
    `emitter.ts` and `presentation-builder.ts` exports, from the package
    root. The in-browser renderer (`renderEvidenceGraph`) ships bundled as
    `dist/evidence-graph.iife.js`. Bundle verification comes from
    `@action-state-group/agent-action-capsule` 0.1.1, now a dependency, along
    with `@action-state-group/cll`, which that version needs to load.
- The moved files keep their BSD-3-Clause license (`ts/LICENSE-BSD-3-Clause`,
  `go/emitter/LICENSE`).

## ts 0.0.0

A placeholder, published by hand so npm could take a trusted publisher. It
holds no code; see RELEASING.md, "Registry configuration".
