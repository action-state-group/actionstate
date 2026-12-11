# Contract-report layouts: one mechanism for the built-in views and a user's own (design note)

Status: design only, for capsule-viewer#1179. No code yet; the implementation
items are filed from §9 once this note merges. It changes no spec text: §7
lists the spec sections the implementation changes. Phases 1 and 2 (§9) may
be built; phase 3, where a host passes a layout of its own, waits on Steven's
ruling (§10).

A user can add a contract-report layout of their own without forking
capsule-viewer, and the three built-in layouts (Outcomes, EU AI Act and
generic) are added through the same mechanism: each is an ordinary layout
document that the viewer ships, checked and selected the same way a user's is.

## Sources

| Ref | Where | What it fixes |
| --- | --- | --- |
| [1179] | capsule-viewer#1179 body; How ack https://github.com/action-state-group/capsule-viewer/issues/1179#issuecomment-7516840861 | the problem and what is wanted |
| [ethan-yes] | Ethan 2026-12-08, "要的", quoted in the body of https://github.com/action-state-group/capsule-viewer/issues/1179 | users can design their own layout |
| [ethan-same] | Ethan 2026-12-08 on #1179 (https://github.com/action-state-group/capsule-viewer/issues/1179#issuecomment-7516753970): "EU Ai Act 和 outcome，以及 default 都应该是 built in 的 viewer 视图，但是加入的方法应该是跟自定义布局是一样的" | the built-ins stay built in, but are added through the same mechanism as a custom layout |
| [97] | the decision recorded on capsule-viewer#97, https://github.com/action-state-group/capsule-viewer/issues/97#issuecomment-7516530366, and its How ack | the wording pack the host passes selects the layout; alias-block presence only picks a default pack as a fallback; no company module or contract id enters the tree |
| [oe] | ops `company-oss` u684 and u685 (Steven 2026-12-01, one-of-everything RULES v1 and v2) | name the component a new thing extends, a new kind of component is a Steven gate; R7 one viewer, no product writes evidence HTML; R15 shared components are neutral; R16 wire formats specified before they ship; R18 Go is the reference for shared components |
| [801] | ops `neutral` u1635 (Steven 2026-12-02), capsule-viewer#801, `docs/design/report-views.md` §6; the views' order from Steven's later words on #801 (2026-12-05, https://github.com/action-state-group/capsule-viewer/issues/801#issuecomment-7433149208: "1st do overall, then by day/week, then by contact and other") | one template with four views of one Result; u1629's first-screen order (result, counts, Not met links, banner) stands |
| [cr] | `spec/contract-report-module-v1.md` §2 (how a module reads the Result), §3 (words), §4 (one contract-report module, registered in place of the built-in) | the rules every layout keeps |
| [pc] | `spec/presentation-contract-v0.md` §4.3 to §4.5 (resolution, no first-wins), §5 (trust classes), §7.4 (wording packs: closed object, string entries) | |
| [pb] | `spec/presentation-builder-v0.md` §1 (`wording`, `charts`), §1.1 (availability reasons), §2 (packagings) | how build inputs are carried and stated |
| [s2] | Sherlock2's what and door answer for this note, buzz://message?channel=0d760ea3-529d-4dec-b309-24184967f8e0&id=8ef42e61303891e4e7f2ff75101f16f4ad2c4a14f8514a248c8e2176b74afb1d&thread=888415d906c925412c9016648d553c381453d0733804249adc1fd6e93cc2d058 | phases 1 and 2 are engineering's how; a host choosing its own layout (phase 3) is Steven's what; the format and pack entries are engineering's call; a layout extends the viewer module and the wording pack (u684's C7) |
| [chart] | `docs/design/chart-spec.md`, capsule-viewer#82 | precedent: a page format that is data, checked, and drawn by viewer code; no script from its author reaches the page; a door Sherlock2 confirmed as engineering's call |
| [code] | capsule-viewer main `0faad755` (line numbers are at that commit; the note was rebased on `a02aa477`, whose changes to these files it takes into account): `ts/src/contract-report.ts:143-161, 395-751`; `ts/src/contract-report-wording.ts:316-328, 1466-1505, 1715-1755`; `ts/src/evidence-graph-view.ts:4523-4568` (`claimsFitCard`); `ts/src/outcome-report-view.ts:3489` (`drawLines`); `ts/src/compliance-view.ts:3270` (`drawGroups`); `ts/src/generic-report-view.ts:686` (`drawGeneric`) | today's three groupings |

## 1. The problem

The contract-report module has three fixed groupings, `lines` (Outcomes),
`groups` (EU AI Act) and `generic` ([code] `contract-report.ts:145-152`). A
wording pack changes words and names one of the three in `layout.grouping`,
and a host pack whose `layout.grouping` differs from the default pack's is
refused (`contract-report-wording.ts:1500-1505`). [cr] §4 lets a runtime
register its own contract-report module only in place of the built-in one,
since two would be ambiguous ([pc] §4.5). So a user who wants another layout
must replace or fork the whole module and loses the built-in ones.

Today the three are not alike inside the module either. `contract-report.ts`
draws a shared frame and then branches on the grouping name in about a dozen
places: the input union (:145), the frame and stylesheet (:161, :431), which
claims count as one contract (:367), the default pack (:425), the
must-have sentence (:477), word keys built as `${grouping}.rtier.*`
(:481-515, :613), the EU-only totals caveats (:518), the chart slot class
(:651) and the dispatch to `drawLines`, `drawGroups` or `drawGeneric`
(:672-702). Which Results a card can draw is a function of the grouping too
(`claimsFitCard`, `evidence-graph-view.ts:4537`). Any mechanism a user gets
must remove these branches, or the built-ins keep a path a user's layout
cannot take [ethan-same].

## 2. Options, simplest first

1. **Do nothing; packs change words only.** Fails [ethan-yes].
2. **Describe the layout in flat pack entries** (`layout.section.1 = "rules"`,
   ...). The pack schema stays as it is, since entries are strings ([pc]
   §7.4). But a layout is a tree (levels, views, parameters), and flat strings
   encode it badly; the words and the layout could not be reused or pinned
   apart; and every check would parse ad hoc strings. Rejected.
3. **A layout document: data, drawn by the viewer** (chosen). A JSON document
   lists the module's sections in order, each a block from a closed catalog
   that the viewer draws with its own code. It names no pointer into the
   bundle and carries no text. The pack names it and pins its bytes. This
   extends two existing components rather than adding a kind: the
   contract-report module (the catalog is its parts, made public) and the
   wording pack (which already selects the layout, [97]); and it follows the
   chart spec's precedent [chart] for a checked data format drawn by viewer
   code.
4. **A code layout**: a module-slot script ([pc] §5.1) that registers a
   layout into the module. Expressive, and the built-ins could be such
   plugins. Rejected: code in the page's realm cannot be held to "reads the
   Result and its pack only" (a pin fixes the bytes, not what they read); it
   puts evidence HTML in code that is not the viewer's [oe] R7; each layout
   adds a script and style hash to the page's CSP; and [cr] §2's rules would
   bind only by trust, never by check.
5. **A second presentation module beside the built-in.** Two modules that
   match one descriptor are an ambiguity error ([pc] §4.5), and the
   descriptor ([pc] §4.2) cannot see the host's pack, so it cannot tell two
   layouts of one Result apart. Rejected.

Why option 3 is needed rather than option 2: the built-ins must become
layouts of the same kind [ethan-same], and they are trees of about forty
parts across four levels and four views (§4). Only a structured document can
express them.

## 3. What a layout controls, and what stays fixed

The layout controls the module's own body. It does not control:

- the core's L0 strip, the verification banner and the core's verification
  section in L2 ([pc] §6, §9.1; [cr] §2, summary first);
- the as-of line and the copied-fact note beside the out-of-scope count,
  which the core strip already prints once, in a position that labels both
  copied facts (`core-strip.ts:453-492`, [cr] §2 "Copied facts"), and the
  line that the sealed figures count informational rows, which a host page
  says in the core strip's card in every grouping ([cr] §2 as amended by
  capsule-viewer#1163); a layout never draws a second copy;
- the disclosures [cr] §2 requires of every contract-report page: the
  refused-wording notice and the must-have totals note (or the note that totals
  count every requirement). What the page's check shows and does not show is not among them: the core
  says it once, under its trust statement, in fixed words no wording pack changes; a module that
  changes, moves or hides that line is discarded like one that does so to the banner (capsule-viewer#1299).
  The Result's id and judge pin line, with the producer's-statement wording the module spec asks of a pin the
  producer states, is the core's too, in Technical details rather than in the core strip (capsule-viewer#1353). These are the module's **frame**: drawn by the module in fixed
  places whatever the layout, with words from the pack. Today they are drawn
  for all three groupings (`contract-report.ts:462-517`), so moving them out
  of the layout's reach changes no built-in page;
- the view switcher of [801]: every layout has the four views, in Steven's
  order of 2026-12-05, All obligations, By day / week, By contact, By
  obligation (`report-front.ts:213-218`);
- the first screen of u1629, as [801] keeps it: the Result line, the core
  strip's counts and its Not met links come before anything a layout draws.
  `L0open`, drawn before the banner, takes at most one block, and only one
  whose catalog entry allows it there (the one-line headline), so a layout
  cannot push the counts down;
- **what the page checked and how to re-check it** (u276, company-oss,
  Steven 2026-11-27: a page says what it checked, names how to re-check
  without us, never claims an unrun check). This is held by **disclosure
  obligations**, a closed list the catalog defines. Each obligation has a
  trigger, read from the Result alone, and each block declares which
  obligations it satisfies, so any block that says the same thing counts
  (an equivalent satisfies it). A block may declare an obligation only if it
  always shows that content whenever the trigger holds, whatever its words
  and parameters; the declaration is tested (§8, case 16). What the fixed
  frame and the core strip already show for every page counts too. Catalog
  v1's list:

  | Obligation | Triggered when the Result | Satisfied today by |
  | --- | --- | --- |
  | `provenance` (who produced, judged and witnessed) | always | `trust` |
  | `judge.named` | has judged claims | `trust` (it names the judge); not `totals.caveats`, whose words count model-judged evaluations without naming the judge (`contract-report-eu-ai-act.en.json:23-25`) |
  | `judge.placeholder` (a mock or stand-in judge's verdicts are placeholders) | has claims judged by a mock or stand-in judge (`report-provenance.ts:405-439`) | the core strip's placeholder mark, drawn first on every page that has one (`core-strip.ts:654-690`), so no layout can omit it; `totals.caveats` repeats it in the EU totals line (u780) |
  | `checks.human` (who checked the judge, or that nobody did; withheld shown as withheld, one-of-everything R13) | has judged claims | `human-checks`, `judge-checked` |
  | `readiness` (the section [cr] §2 requires for rows not yet in force) | has a claim not yet in force | `not-yet-in-force` |
  | `run.what-ran` (what ran and how to re-run it) | carries the run records the proofs draw | `proofs.what-ran` |

  Labelling producer text as the producer's and showing withheld content as
  withheld are rules on every block that draws such content (§4.3), not
  obligations: they bind wherever the block is placed. A layout may place
  blocks where it likes, but the blocks active for this Result must satisfy
  every obligation the Result triggers. If they do not, the layout is
  refused for this Result and the **default pack's built-in layout** draws
  the page (§6.1, step 3), with a notice naming the missing obligation.

  **A custom layout never shows fewer disclosures than the built-in.** A
  host layout may leave out blocks that carry no disclosure (a chart, a
  view); it can never leave out a disclosure. Every way a host layout can
  fail for a Result (a refused pack or document, a missing obligation, or
  not fitting) ends at the default pack's built-in layout, never directly at
  the bare generic Result page; only when that built-in itself does not fit
  is the bare page drawn, which is exactly what the page shows today for
  that Result. The one exception is a duplicate id (§6.2): the build is
  refused and no page is made, and a page runtime given both documents shows
  only the refusal notice and no Result content (§8, case 9), so the reader
  sees no claim at all, and none without its disclosures. So no host layout
  can reach a page with fewer disclosures than the viewer draws for the same
  Result without it. The checker refuses a
  document that misses an obligation triggered for every Result
  (`layout-missing-disclosure`, today only `provenance`).

Everything else the module draws today is a block (§4.3).

## 4. The layout document

### 4.1 Shape

```json
{
  "layout_version": "contract-report-layout/v1",
  "id": "org.example.audit-report/v1",
  "blocks_api": "aac.contract-report-blocks/v1",
  "frame": "generic",
  "levels": {
    "L0open": [ { "block": "headline.counts" } ],
    "L0":     [ { "block": "meta.pack" }, { "block": "tiles.cases" } ],
    "L1":     [ { "block": "rows", "group_by": ["contract_ref", "requirement_prefix"] },
                { "block": "not-yet-in-force" },
                { "block": "human-checks" } ],
    "L2":     [ { "block": "proofs.what-ran" } ]
  },
  "views": {
    "day":        { "block": "day.calendar" },
    "contact":    { "block": "contact.counterparty" },
    "obligation": { "block": "obligation.rows" }
  }
}
```

- `layout_version` is the constant `contract-report-layout/v1`.
- `id` is `<dotted name>/v<major>`, like a module id ([pc] §4.1). The prefix
  `aac.` is reserved for layouts this repository ships; a carried document
  with an `aac.` id is refused (`layout-reserved-id`). A new major is a new
  document.
- `blocks_api` names the catalog version the document is written against
  (§4.5).
- `frame` picks one of the viewer's own page frames from a closed enum.
  Today there are three, one per grouping, and each pairs a host chrome class
  (`evidence-graph-view.ts:4620-4626`: the Outcomes chrome, or the one the EU
  and generic pages share) with a module wrapper and its scoped stylesheet
  (`LINES_FRAME`; `GROUPS_FRAME`, `.cc` with `COMPLIANCE_CSS`,
  `compliance-view.ts:3259-3264`; `GENERIC_FRAME`, `.gr` with
  `GENERIC_REPORT_CSS`, `generic-report-view.ts:61-67`): `outcomes`,
  `eu-ai-act`, `generic`. Any layout may pick any of them; they are style
  names, not layout ids. A layout carries no CSS of its own. Phase 2 (§9)
  moves each block's styles onto the block, scoped to it, so a block looks
  the same under any frame; a frame then picks only the host chrome and the
  page's tokens.
- `levels` lists, for each of `L0open`, `L0`, `L1` (the All view's panel)
  and `L2`, the blocks in drawing order. `views` may name, for each of the
  other three views of [801], the one block that supplies it; every member of
  `views` is optional, and a view with none draws its empty-state words.
- Each block entry is `{ "block": <catalog name>, "when"?: <condition>,
  ...parameters }`. `when` is optional and takes one value of a closed enum
  of Result shapes the viewer reads today (to start: `case_set`,
  `not_case_set`), so one document can say, for example, that the legend
  comes early on an ordinary report and late on a case-set page, as the
  Outcomes card does today (`outcome-report-view.ts:3538-3559, 3614-3619`).
  Parameters are closed: each is an enum, a list of enum values, a boolean or
  a small integer, as the block's catalog entry declares. No parameter is a
  JSON pointer, a path, a selector, a URL or text.
- Every object is closed: an unknown member is refused with its JSON pointer
  (`layout-unsupported-member`), as views are ([chart], report-views.md §2).
  A duplicate member name in any object is refused (`layout-duplicate-member`),
  since two parsers can keep different copies.
- The document is UTF-8 JSON; its digest is over those exact bytes (§5.1).

A layout carries no words, no styles and no data. Its words are the pack's
(§5.3); its data are what its blocks read (§4.3).

### 4.2 Checks

A document is checked, at build time and again by the page runtime, by one
checker with a Go reference and a TypeScript port that pass shared vectors
(`vectors/contract-report-layout/`, [oe] R18). Each refusal has a code and
names the JSON pointer:

| Code | When |
| --- | --- |
| `layout-not-json`, `layout-unsupported-member`, `layout-duplicate-member`, `layout-bad-id`, `layout-reserved-id` | shape |
| `layout-unknown-block`, `layout-bad-parameter` | a block or parameter the catalog of `blocks_api` lacks, or a value outside its declared type |
| `layout-blocks-api` | a `blocks_api` the runtime does not implement (never "skip what you don't know") |
| `layout-misplaced-block` | a block placed at a level or view its catalog entry does not allow |
| `layout-repeated-block` | a block its entry marks single, placed twice |
| `layout-missing-requirement` | a block whose stated dependency is absent (for example a compact-row block in the All view with no `conversation-list` in that panel to hold its cards) |
| `layout-no-home` | the All view (`L1`) places no block that gives each claim a row of its own (§6.1, step 3) |
| `layout-missing-disclosure` | no block of the document satisfies an obligation triggered for every Result (§3; today `provenance`); obligations triggered only by some Results are checked at render time (§6.1, step 3) |
| `layout-l0open` | `L0open` holds more than one block, or a block not allowed there (§3) |

A dependency is checked twice: in the document, and again at render time
against the blocks active for this Result, after `when` is applied, so a
dependency present in the document but switched off by `when` does not count.

Composition is checked against the Result at render time, not in the
document alone (§6.1).

### 4.3 Blocks

A block is a part of the module drawn by viewer code. Each catalog entry
states:

- **inputs**: which of the module's inputs the block reads, from one closed
  list: the verified Result's claims, aggregate and buckets; the page's
  contract (tiers); case days; the page's receipts and their deal ids; the
  core's chart slots; calibration claims; other sealed records of the bundle
  as [cr] §2 ("Other sealed records") allows. A block reads nothing else, in
  any layout. No block reads an `x-` member [cr] §2 does not name (today
  it names none; capsule-viewer#1193 settles which, §5.4), presentation hints
  ([pc] §6) or bundle text other than producer text that [cr] §2 lets a
  module show labelled as the producer's;
- **placement**: which levels or views it may appear in, and whether it may
  repeat;
- **fit**: which claims it places, so the module can tell whether the
  layout as a whole draws every claim (§6.1);
- **words**: its keys, its default words and its wording guards (§5.3);
- **view source**: for a view block, what it supplies to that view (today's
  `ViewSource`, `contract-report.ts:617-661`).

The block, not the layout, enforces [cr] §2. For example `rows` always
groups by `contract_ref` first when the Result cites several contracts,
whatever `group_by` says; it always draws tier sections in [cr] §2's order
when the page has a contract, except the Outcomes all-must-have case [cr] §2
names; and a `reconcile` claim's `A_ONLY` never reads as `CONFLICTING`,
wherever the block is placed.

A block draws into the core's chart slots only through the slot interface
the core already gives the groupings (`placeChartsInSlot` and
`CHARTS_PLACED_EVENT`, `contract-report.ts:646-661`); the EU calendar
decoration (`decorateCalendar`, `compliance-view.ts:3101`) becomes the
`day.calendar-decorated` block on that interface.

**Catalog v1** is today's three groupings cut into their parts (survey of
[code]). Each entry also lists the disclosure obligations the block
satisfies (§3). Names are working names; the implementation issue fixes them in
the spec.

| Block | Today drawn by | Notes |
| --- | --- | --- |
| `headline.counts` | `generic-report-view.ts:726-742`; Outcomes and EU headlines | one block with a `style` parameter (`sentence`, `counts`) if the two headlines differ only in form |
| `legend` | `outcome-report-view.ts:3545`, `compliance-view.ts:3311` | |
| `title` | generic `:722-743`, Outcomes `renderTitle` | |
| `meta.pack` | `renderMeta` (Outcomes), `renderHeader` (EU) | |
| `tiles.cases` | `renderCaseTiles` (`case-tiles.ts:33`), `renderEuTiles` | the two tile sets become one block with parameters, or two blocks |
| `pins` | `renderPins` (EU) | reads the contract and sealed records; the parts that read `x-` statements wait on #1193 |
| `reports-compared` | `renderReports` (EU) | |
| `lines.report` | `renderLines` (Outcomes) | |
| `summary.tiers` | `renderSummary` (EU) | |
| `findings` | `renderFindings` (EU) | |
| `rules` | `renderRules` (Outcomes) | |
| `rows` | `drawGeneric` rows (`generic-report-view.ts:746-790`) | parameter `group_by` (ordered list from `contract_ref`, `requirement_prefix`). Tier assignment, tier sections and their order are the block's policy ([cr] §2, "Requirement tier"), never a parameter |
| `not-yet-in-force` | all three | |
| `canvas-notes` | both cards (near copies) | |
| `human-checks` | `renderHumanChecks` (`report-calibration.ts:69`), all three | |
| `judge-checked` | `renderJudgeChecked` (EU) | reads `x-human-regrades` today: waits on #1193 |
| `producer-note` | Outcomes `renderProducerNote` (`outcome-report-view.ts:306`), generic `:789` | producer text, labelled as the producer's ([cr] §2); reads alias-block options today: waits on #97 |
| `totals.caveats` | EU only (`contract-report.ts:518-601`) | |
| `trust` | `renderTrustSection` (`report-trust.ts:245`), all three | today's `provenanceLines` scope becomes a parameter |
| `proofs.cases`, `proofs.terms`, `proofs.what-ran`, `proofs.quality`, `proofs.obligations` | `renderReportProofs` in both cards (near copies) | |
| `conversation-list` | `conversationList` (`report-view-panels.ts:261`) | the All view's card home; each other view block draws its own panel's card home (report-views.md §6) |
| `obligation.rows`, `obligation.cards` | Outcomes, EU view sources | view blocks |
| `day.calendar`, `day.calendar-decorated` | `buildDayView`; EU `decorateCalendar` (`compliance-view.ts:3101`) | view blocks |
| `contact.history`, `contact.counterparty` | Outcomes subject history (`readSubjectHistory`, `subject-history.ts:165`, gated by the stated copy); `caseContactsOf` | view blocks. `contact.history` reads the producer's `x-*` member holding `subject_history` today: waits on #1193 |

A view with no block named supplies no source and draws its empty-state
words, as the generic page's contact and obligation views do today.

### 4.4 The built-in layouts are ordinary documents

The three built-ins become three documents in `ts/src/layouts/`:
`aac.contract-report.outcomes/v1`, `aac.contract-report.eu-ai-act/v1` and
`aac.contract-report.generic/v1`. Each:

- uses only catalog blocks, through the same checker;
- is selected by its default pack through the same pack entries a host pack
  uses (§5.1);
- is pinned by SHA-256 like the default packs (`DEFAULT_PACK_SHA256`), and
  its digest is stated on the page like a carried one's (§4.5).

The only difference is the carrier: the viewer's runtime holds the built-in
documents, as it holds the default packs; a host passes its own (§5.2).
That is the same difference a default pack has from a host pack, and nothing
in the module reads which carrier a document came from.

So that "same mechanism" is shown and not only asserted, the implementation
keeps two tests (§8, cases 2 and 3): each built-in document, renamed to an
ordinary id and passed as a host document with a pack naming it, draws the
same body and view interactions as the built-in; and no code of the module,
its blocks or the core's report chrome (for example `setChromeClass`,
`evidence-graph-view.ts:4624`, which picks the frame by grouping today)
branches on a layout id, on the old grouping names or on a document's
carrier.

### 4.5 Versioning

- A layout's `id` carries its major. A changed layout under the same id has a
  new digest, and the pack pins the digest (§5.1), so a page never draws a
  layout other than the one its pack named.
- `blocks_api` versions the catalog. It is internal, and may change freely,
  until it is made public in phase 3 (§9); `blocks_api` v1 is frozen then.
  From then on, adding a block or a parameter value is a
  minor change; removing or narrowing one is a new major. A runtime that does
  not implement a document's `blocks_api`, or lacks a block or parameter
  value the document uses, refuses the document by name (§6.2); it never
  draws a layout with a block left out.
- The page records the layout's id and digest beside each pack layer's
  `wording_sha256` ([cr] §3), in the Technical details section.

## 5. Selection, carrying and words

### 5.1 The pack names the layout

The pack selects the layout [97], with two string entries (the pack schema,
[pc] §7.4, is unchanged):

| Key | Meaning |
| --- | --- |
| `layout.id` | the layout document's `id` |
| `layout.sha256` | the lowercase hex SHA-256 of the document's exact bytes as distributed, hashed as they are, never re-serialized, as `wording_sha256` is ([pc] §7.4) |

`layout.grouping` is retired. The selector is read in exactly one of
these ways, and any other mix of `layout.*` entries refuses the pack
(`layout-bad-selector`):

- `layout.id` and `layout.sha256` both present, `layout.grouping` absent: the
  named layout.
- only `layout.grouping`, one of `lines`, `groups`, `generic`: the built-in it
  names, with the built-in's digest (migration only; this mapping lives in
  pack reading, never in drawing).
- no `layout.*` entry: the pack changes words only, and the layout is the
  default pack's ([97]'s fallback); its own `page.title` and `report.*` words
  still apply.

So `layout.sha256` alone, `layout.id` alone, or `layout.grouping` beside
either refuses the pack.

This changes one behaviour on purpose, in phase 3 only: today a host pack
whose `layout.grouping` differs from the default pack's is refused
(`contract-report-wording.ts:1500-1505`); from phase 3 a host pack's selector
is honoured, which is the point of #1179. Phases 1 and 2 keep today's
refusal (§9). When the host also passes the document through
`layouts` (§5.2), the digest given there must equal the pack's
`layout.sha256`, or the pack is refused (`layout-digest-mismatch`).

### 5.2 How a host passes its layout

A new builder setting, `layouts`: a list of `{document, sha256}`, each the
document's exact text and its digest, like `wording` ([pb] §1). It is a
setting of its own, not an entry of `charts`: charts are checked against a
dataset the Result names, are hashed over their JCS and refuse the whole
build on any failure ([pb] §1), while a layout is hashed over its exact bytes,
needs no dataset and falls back like a pack (§6.2).

- `html` and `embedded` carry the documents in the page's render options; the
  page runtime checks them again. A `fragment` cannot carry one
  (`fragment-has-layout`, a new availability reason, [pb] §1.1), unless the
  pack names a built-in; the Go fragment builder, which shares
  `OfflineOptions`, refuses the same way. The Go offline builder and the
  TypeScript builder carry and check them the same way for `html` and
  `embedded`.
- `static` is TypeScript only ([pb] §2.4): it draws the layout at build time
  with the page runtime's DOM renderer and carries no document. It has no Go
  counterpart, so its acceptance is its own (§8, case 14).
- The Technical details section states each carried document's id
  and digest.

### 5.3 Words

Words come only from the pack and the core ([cr] §3); a layout adds none.
Today a host pack is checked against its grouping's default pack
(`wordingProblems`, `contract-report-wording.ts:1466`). With layouts, each
block declares its default words and which of its keys belong to which
shared word family (the verdict families of `DISTINCT`,
`contract-report-wording.ts:328`, locked lines, placeholders, no percentage
in the core strip's words). A pack is checked once, as one effective
wording: the aliases expanded first (`expandSection3`), then every guard run
over the union of the core strip's, the frame's and every placed block's
keys together, so a family spans blocks (one block's met word cannot read
like another block's not-met word) and a block the layout does not place
adds nothing to check. The default packs become the built-in layouts'
words, unchanged.

A block whose word the pack lacks shows the block's default word (the
module's own default layer, [cr] §3), never a raw key, except where [cr] §3
says a raw token or identifier is shown.

Word keys move from grouping prefixes (`lines.*`, `groups.*`, `generic.*`) to
block prefixes. The old keys stay readable as aliases until the default and
host packs have moved.

### 5.4 What a layout may read

A layout document reads nothing: it names blocks and closed parameters.
What a page shows comes from its blocks (§4.3), which read the verified
Result, its pack and the page's own build inputs (contract, receipts, case
days, chart slots), under [cr] §2, in every layout alike. Some parts of
today read more, and their blocks are listed as waiting (§4.3): the EU
card's `x-` statements and the Outcomes card's contact history, read from
the producer's `x-*` member that holds `subject_history`
(`subject-history.ts:165-172`), both capsule-viewer#1193; and the alias-block
options and texts, capsule-viewer#97. Phase 3 waits on the outcome of both,
whatever it is. If #1193 keeps the reads (its How ack proposes naming them
in [cr] §2 with display-only rules), a block may make exactly the reads
[cr] §2 then names, with their disclosure checks (a withheld or unshared
`subject_history` stays withheld), and nothing more; if it removes them, the
blocks read only the sealed members that replace them. Either way the rule
is the spec's, the same for built-in and custom layouts, and case 12 tests
it against the text [cr] §2 has when phase 3 ships.

## 6. Resolution

### 6.1 Inside the one module

The presentation registry still holds exactly one contract-report module,
with the manifest [cr] §4 gives; [pc] §4.5 and the module's `canRender` are
unchanged. Layouts resolve inside the module, in this order, once per
render:

1. **The effective pack, once per page.** The host pack's shape and digest
   are checked ([pc] §7.4); then its `layout.*` entries resolve (step 2);
   then its words are checked against the layout's blocks (§5.3). A failure
   at any step refuses the host pack as a whole. This is decided once per
   page, before any consumer reads a word: the page `<title>` the builders
   take from `page.title` (`presentation-builder.ts:579-603`,
   `go/emitter/presentation.go:413-447`), the core strip's words, the
   module's body and Technical details (which today each resolve
   wording on their own, `evidence-graph-view.ts:6625-6659, 7403-7414`) all
   read the one effective pack and layout. So a refused pack's title, strip
   labels, words and layout all drop together, the default pack picked by
   [97]'s fallback draws the page, the refused-wording notice names the
   reason, and the page states the default pack's and layout's digests. A
   builder MAY refuse to write the page instead ([cr] §3); the Go and
   TypeScript builders run this same step, so one input never gets a refused
   build from one and a fallback from the other.
2. **The layout.** The registry is the built-in documents plus the page's
   carried ones. Two documents with one `id` refuse the build, naming both
   (`layout-duplicate-id`); a runtime that meets one shows the refusal and
   draws no layout of either, never first-wins ([pc] §4.3). The pack's
   `layout.id` must name a registered document whose bytes hash to
   `layout.sha256` and that passes the checker; otherwise step 1's refusal
   applies (`layout-unknown`, `layout-digest-mismatch`, or the checker's
   code).
3. **Fit.** Each block states which claims it places (§4.3). The All view
   (`L1`) must give every claim of the Result a home of its own: a row the
   core's Not met links can target (`evidence-graph-view.ts:2888-2955` reads
   the rows that carry `NOT_MET_ROW_ATTRIBUTE`). A claim placed only in
   another view does not count. A block states a dependency only where it
   needs another block in the same panel (for example compact rows in the
   All view need that panel's `conversation-list`), and the checker holds
   that (`layout-missing-requirement`), against the blocks active for this
   Result; a view block that supplies its own panel's cards and links has no
   dependency on the All view. Every view keeps the contract `docs/design/report-views.md`
   §6 already sets for the four views, which this note does not restate or
   relax: each view the Result can populate holds every claim and every
   conversation's card in its own panel ("One card home per view": the card
   at most once per view, in that panel's conversation list), a compact row
   links to the card in its own panel, never to another panel's, and every
   view counts the same claims. A view block therefore supplies its own
   panel's card home (the conversation list is drawn per panel, as today),
   and the fit check runs this contract per populated view.

   **Disclosures first.** Before fit, the active blocks must satisfy every
   disclosure obligation this Result triggers (§3). If they do not, the
   layout is refused for this Result, as a step 1 refusal: the host pack
   drops as a whole and the default pack and its built-in layout draw the
   page, with a notice naming the missing obligation, and Technical details names the refused layout. Phase 1 checks
   each built-in against its fixtures (§8, case 16), so a built-in meets
   every obligation its Results trigger; a built-in found missing one there
   is a pre-existing gap, filed and fixed in phase 1, and until then it draws
   with that notice, never silently.

   When the All view's blocks do not place every claim, or a populated view
   breaks that contract, a host layout is refused for this Result in the
   same way (the default pack and its built-in layout draw the page, which
   then goes through these checks itself), and a built-in is drawn as
   today's unfit card is: the
   core's generic Result page with the card-unfit notice
   (`evidence-graph-view.ts:4611-4617`). This is today's `claimsFitCard`
   rule (`evidence-graph-view.ts:4537`) made a property of blocks instead of
   a branch on the grouping, and it applies to the built-ins and to custom
   layouts alike: a card never merges a claim into another or leaves one out
   ([cr] §2). The built-in generic layout places every claim, so it always
   fits.

   Fit is decided in this same once-per-page step, before any consumer
   reads a word or a digest. A host layout that does not fit is a step 1
   refusal: the host pack drops as a whole, the default pack and its
   built-in layout draw the page and go through these checks themselves,
   and Technical details states the host layout's id and digest, that it did
   not fit this Result, and the built-in that drew the page. A built-in that
   does not fit is not a pack refusal: the effective pack (the default pack,
   or a host pack that changes words only) stays, so the page `<title>` is
   still its `page.title`; the core strip uses the core's own words with that
   pack's strip entries; and Technical details states the pack's digest, the
   built-in layout's id and digest, and that the core's generic Result page
   drew the page. Nothing on the page names a layout as having drawn it when
   it did not.

### 6.2 Refusals

Every refusal names the layout id, the code and, for a checker refusal, the
JSON pointer. Three outcomes exist, each fixed by the rules above and none
first-wins: a duplicate id draws no layout at all, only the refusal (step 2);
any other refusal of the host pack or its layout, a missing disclosure
obligation or a host layout that does not fit included, draws the default
pack's built-in layout (step 1); only a built-in that does not fit draws the
core's generic Result page (step 3), as today.

## 7. Spec changes (made by the implementation, not by this note)

- `spec/contract-report-module-v1.md` §3: `layout.id` and `layout.sha256`
  replace `layout.grouping` (kept readable for migration); the block word
  prefixes.
- `spec/contract-report-module-v1.md`, a new section "Layouts": the document
  (§4.1), the checker and its codes (§4.2), the block contract and catalog
  (§4.3), the frame (§3), the built-in documents (§4.4), versioning (§4.5),
  words (§5.3) and resolution (§6). Being a moved spec, its amendment is
  declared in `scripts/check-moved-spec.py`, as #1044's was.
- `spec/contract-report-module-v1.md` §2: every rule keyed to a grouping
  name is restated as a property or parameter of the block that draws it, so
  no block branches on a name (case 3). Today's are: the Outcomes rule that
  an all-must-have page draws no tier chips or sections and states that every
  rule is must-have, while "the EU AI Act grouping always draws them"
  (§2, "Requirement tier", lines 83-87), which becomes a `rules`/`summary.tiers`
  parameter (for example `tiers: always | unless_all_must_have`) with each
  built-in document choosing today's value; where the informational line and
  its Not met link words are said, per grouping; and "only the generic
  grouping draws a claim's row" (receipts, line 137; reasons: "the cards that
  draw no claim row (Outcomes, EU) do not show reasons"), which becomes a
  property of the blocks that draw claim rows. The frame's L0 sentence
  (the all-must-have statement or the split totals,
  `contract-report.ts:471-485`) is derived from the active blocks: it states
  that every rule is must-have only when every active block that draws rules
  uses `unless_all_must_have` and every drawn rule is must-have; otherwise it
  states the split totals. A document whose blocks mix the two values is
  refused (`layout-bad-parameter`), so the sentence and the tier sections
  never disagree.
- `spec/contract-report-module-v1.md` §4: one sentence that layouts resolve
  inside the module and never register with the presentation registry.
- `spec/presentation-builder-v0.md` §1 (`layouts`), §1.1
  (`fragment-has-layout`), §2 (what each packaging carries and states).
- `spec/presentation-contract-v0.md`: no change (§4.5, §5, §7.4 stay as
  they are).
- A JSON schema for the document beside `schemas/presentation-manifest-v0.json`,
  with negative examples.

## 8. Acceptance cases

Each case is a test in the implementation issue that owns it. "Today" means
capsule-viewer main before the change.

1. **Built-ins unchanged.** Each built-in, built with its default pack over
   the Results its card draws today, renders the same body as today: an
   ordinary report and a case-set page for Outcomes and for EU (the legend's
   two places, `outcome-report-view.ts:3538-3559, 3614-3619`), a charted page
   for each (the chart slots and the EU calendar decoration,
   `compliance-view.ts:3338-3346`), and a Result citing two contracts for
   generic. The existing pixel goldens (`ci/visual`) and DOM snapshots pass
   unchanged; only the new layout id and digest lines in Technical details differ, asserted on their own.
2. **Same mechanism, by behaviour.** Each built-in document, renamed to an
   ordinary id (`org.example.copy-of-outcomes/v1`) and passed through
   `layouts` with a copy of its default pack naming it, renders the same body
   and the same view interactions as the built-in, over the fixtures of
   case 1.
3. **No special path, by code.** A test fails if code of the module, its
   blocks or the core's report chrome compares a layout id, a grouping name
   (`lines`, `groups`, `generic`) or a document's carrier.
4. **A custom layout.** The Outcomes demo Result with a host pack naming a
   document that reorders blocks and uses `rows` grouped by
   `requirement_prefix` draws those blocks in that order, with the frame
   (§3) and the core strip's single as-of line in place.
5. **Tiers and contracts.** `rows` over: a contract with must-have and
   informational rows (tier sections drawn, in [cr] §2's order); no contract
   (no tier drawn, the "every requirement" note); and a Result whose claims
   cite two contracts sharing a `requirement_ref`, with `group_by:
   ["requirement_prefix"]` (rows still grouped by `contract_ref` first, every
   claim under its own contract).
6. **Fit.** A built-in over today's unfit cases (a re-judged requirement, a
   claim of an unknown type, a second contract,
   `ts/test/contract-report.test.ts:1795-1853`) draws the core's generic
   Result page with the card-unfit notice, as today; the page `<title>`, the
   core strip, the notice and Technical details are asserted together (the
   effective pack's title and digest, the built-in's id and digest, and that
   the generic Result page drew the page). A host layout whose All view
   places every claim but one (the claim placed only in By obligation), or
   whose By obligation block drops a claim or links to a card that exists
   only in All obligations and not in its own panel, draws the default
   pack's built-in layout instead, with the same four asserted for that
   outcome (the default pack's title, the host layout named as not fitting,
   the built-in named as drawing). A
   layout whose All view places compact rows without a `conversation-list`
   in that panel is refused (`layout-missing-requirement`), and so is one
   whose `conversation-list` is switched off by `when` for this Result.
7. **Wrong digest.** `layout.sha256` not matching the document, or a
   `layouts` digest differing from the pack's pin: the host pack is refused
   as a whole, and the page `<title>`, the core strip's words, the body and
   Technical details all show the default pack's and layout's;
   the notice names `layout-digest-mismatch`; a strict builder writes no
   page, in Go and TypeScript alike.
8. **Unknown id and bad selectors.** The pack names an id no document has
   (`layout-unknown`); `layout.sha256` alone, `layout.id` alone, or
   `layout.grouping` beside either (`layout-bad-selector`): each as case 7.
9. **Duplicate id.** Two carried documents with one id: the build is refused
   naming both; the page runtime given both shows the refusal and no layout.
10. **Reserved id.** A carried document with an `aac.` id is refused.
11. **Closed format.** A document with an unknown member, a duplicate
    member, an unknown block, a misplaced or repeated block, a parameter
    outside its type, a parameter holding a JSON pointer or text, an unknown
    `when` value or an unknown `blocks_api` is refused with its code and
    pointer, in Go and TypeScript alike (shared vectors, which also fix the
    digest over UTF-8 bytes).
12. **Read limit.** For every block in the catalog, a test renders it, with
    every parameter and `when` value, over a Result whose document carries
    `x-` members [cr] §2 does not name and a bundle carrying presentation
    hints and producer text in other members: none of them appears on the
    page, except producer text a block is declared to show, labelled as the
    producer's. Where [cr] §2 names an `x-` read (#1193), the block shows it
    only under its stated rules: a `subject_history` slice in a private copy
    renders, and in a shared or withheld copy stays as [cr] §2 and the stated
    copy gate say.
13. **Legacy packs.** A host pack with no `layout.*` entry keeps today's
    layout and its own title and summary words (the "My Rules" case,
    `ts/test/helpers/contract-report-cases.ts:221-232`); a pack with only
    `layout.grouping` maps to the matching built-in.
14. **Packagings.** A custom layout in `fragment` is unavailable with
    `fragment-has-layout` from both the Go and TypeScript builders, which
    never emit a token whose pack names a layout the fragment cannot carry;
    a fragment whose pack names a built-in round-trips to the same page.
    `static` (TypeScript only) draws a custom layout with no document carried
    and the same body as `html`. The Go and TypeScript builders write the
    same `html` and the same `embedded` snippet bytes, and return the same
    `scriptSources` and `styleSources` (the snippet carries no CSP; these
    hash lists are what a host allows, [pb] §2.3,
    `go/emitter/embedded.go:27-53`); a carried layout renders under a host
    policy built from those lists alone, with no `'unsafe-inline'`, so a
    block stylesheet missing from them fails the case.
15. **Words.** A host pack for a custom layout is refused when it rewords a
    locked line, or when a verdict word of one placed block reads like
    another verdict's word in a different placed block or in the core strip;
    words of blocks the layout does not place are not checked.
16. **Disclosures.** Each built-in, over the fixtures of case 1 (the judged
    Outcomes fixture, `ts/test/testdata/outcome-report-bundle.json`, among
    them, and a generic Result carrying run records), satisfies every
    obligation its Result triggers, or the gap is filed and fixed in phase 1.
    A custom layout without `trust` is refused (`layout-missing-disclosure`).
    Over a Result with judged claims, a custom layout with neither
    `human-checks` nor `judge-checked` draws the default pack's built-in
    layout, and the test asserts that the reader sees the human-check
    section and the notice naming `checks.human`; likewise for
    `run.what-ran` over a Result carrying run records. A custom layout
    without `totals.caveats` over a mock-judged Result, and over one judged
    by a stand-in, draws itself, and the reader sees the core strip's
    placeholder mark: no layout can miss `judge.placeholder`. An equivalent block
    satisfies an obligation (the Outcomes `trust` section naming the judge
    meets `judge.named`); a block whose declared obligation is not shown
    for some parameter or word fails its declaration test (the EU totals
    line does not name the judge, so it does not declare `judge.named`); a
    mock-judged Result shows the core strip's mock-judge mark under every
    layout. A custom layout that places `human-checks` but leaves a claim
    without a row draws the default pack's built-in layout, not the bare
    page, and the reader sees the human-check section; when that built-in
    does not fit either (an EU default over a Result citing two contracts),
    the bare page is drawn as it is today for that Result. A layout with two blocks in `L0open`, or a block
    other than the headline there, is refused (`layout-l0open`), and the core
    strip's counts and Not met links come first on every page.

## 9. Phasing and implementation items

1. **Mechanism inside the viewer.** The document format, the checker (Go
   reference, TS port, shared vectors), the frame split out of the
   groupings, the chart-slot interface for blocks, and the three built-ins
   as documents selected by the default packs. A block may be coarse (a
   whole body of today, such as the EU summary, as one block) where splitting
   it is not needed to remove the grouping branches. The catalog and the
   `layout.id` and `layout.sha256` entries stay internal in this phase: a
   host pack may carry only what it may today (no `layout.*` entry, or
   `layout.grouping` equal to the default pack's, `contract-report-wording.ts:1500-1505`),
   so nothing public ships before its spec. Cases 1, 2 (with the documents
   handed to the module's internal registry), 3, 6, 11, 13 and 16 (for the built-ins) pass.
   capsule-viewer.
2. **Finer blocks.** The coarse blocks split into the catalog of §4.3, each
   split golden-identical (case 1). Still internal. capsule-viewer.
3. **Public layouts.** The spec text of §7, the schema, and the catalog
   made public together with `blocks_api` v1 frozen; the `layouts` builder
   setting in TS and Go, `fragment-has-layout`, the selector entries open to
   host packs; cases 4, 5, 7 to 10, 12, 14, 15 and 16, and case 2 through
   `layouts`. It depends on capsule-viewer#97 (alias data moved out of the
   alias blocks) and capsule-viewer#1193 (the `x-` reads, contact history
   included), so that case 12 holds for every block before any host document
   is accepted. capsule-viewer.
   Phase 3 starts only after Steven's ruling that a host may choose its own
   layout ([s2], §10). Every new reader-facing line (the refusal notices, the
   "did not fit" statement, the layout id and digest in Technical details)
   goes to Sherlock2 for a wording check, as [s2] asks.
4. **Retire the aliases** (one-of-everything R12, retire when you replace,
   [oe]). Once the default packs and the known host packs carry `layout.id`
   and the block word keys, remove the `layout.grouping` mapping (§5.1) and
   the old `lines.*`, `groups.*`, `generic.*` word-key aliases (§5.3), with a
   check that reads the parsed `entries` of every shipped pack and of the
   packs in the repositories the downstream wording check clones
   (AGENTS.md) and finds none of the retired keys. The downstream wording
   check itself does not do this: it compares words, not JSON member names
   (`scripts/downstream-wording-check.sh:108-113`). capsule-viewer, after
   phase 3.
5. **Builders pass a host's layout.** evidencebook's report builder and
   capsulectl take a layout file beside `--wording`. One issue each, in their
   own repositories, after phase 3 merges.

Each item is filed as an issue in its owning repository with its acceptance
cases from §8 and its dependencies, linked from #1179.

## 10. One-way doors

- The layout document (`contract-report-layout/v1`) is a public format, and
  the catalog's block and parameter names are a public contract: adding is
  additive, removing or narrowing is a break (§4.5).
- `layout.id` and `layout.sha256` are new public pack vocabulary in
  capsule-viewer's spec; `layout.grouping` is retired.
- None is AAC or Internet-Draft text. Sherlock2 confirmed [s2]: the format,
  the catalog and the pack entries are engineering's call, like the chart
  spec, provided a layout can never hide what the page checked (§3); a layout
  is an extension of the viewer module and the wording pack, not a new kind
  of component.
- **The new user capability goes to Steven.** A host choosing its own
  layout is a new user-facing capability on a public surface, so it is
  Steven's "what" beyond Ethan's order [s2]. It holds only phase 3; phases 1
  and 2 re-express the built-ins and are engineering's how. The ruling
  request is linked on #1179.

## 11. Review

Recorded on the pull request: the plan review (Codex, round 0), the peer
rounds, Sherlock2's what and door confirmation, and the closing `review:`
line.
