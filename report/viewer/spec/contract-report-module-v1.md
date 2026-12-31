<!-- SPDX-License-Identifier: BSD-3-Clause -->

# The contract-report/v1 Module — v1

> **Moved.** This document moved here from agent-action-capsule's
> `spec/contract-report-v1.md` at `60a5b119a1a979b1970d22caec8577eac0bb59e8`
> (AAC#379). It changed only by the declared edits that `scripts/check-moved-spec.py` lists
> and checks: repository paths that now name agent-action-capsule, and citations where text
> that stays there was. It is BSD-3-Clause, as it was there (agent-action-capsule's
> `LICENSING.md` section 2; the text is `LICENSE-BSD-3-Clause`), not Apache-2.0 like the rest
> of this repository.

**Status.** Informational. It changes no Internet-Draft. It defines how a presentation module
draws the Evidence Bundle extension kind `contract-report/v1`, which agent-action-capsule's
`spec/contract-report-v1.md` §1 defines and its `spec/REGISTRY.md` §14 registers. The block
is a producer's opt-in to a **contract-report view** of a verified Evidence Result: any Evidence
Contract's Result, shown grouped by row and by status. The block's schema is
agent-action-capsule's `schemas/contract-report-v1.json`. agent-action-capsule's `spec/contract-report-v1.md` governs the block and its
schema; this document governs only how a module draws it.

## Dependency boundary

**Owns:** how a contract-report module reads the Result (§2), the wording keys the
kind defines (§3), and the manifest a contract-report module registers with (§4). The block (§1)
and the earlier kinds (§5) are agent-action-capsule's `spec/contract-report-v1.md`.

**Uses unchanged:**

| Tag | Document | What this document takes from it |
|---|---|---|
| ER | agent-action-capsule's `spec/evidence-result-v0.md` | the claim, its verdict, sufficiency, tier, grade and carrier status (§1, §2, §4, §6); the aggregate (§3, §7); the typed-claim rendering rules (§4.1); `x-` members (§8a) |
| PC | `spec/presentation-contract-v0.md` | the descriptor and resolution (§4), the chrome rule (§6), wording packs and `wording_sha256` (§7.3, §7.4), the built-in manifests (appendix A) |

**Does not define:** a renderer. The core runtime ships no contract-report module; the module is a
presentation runtime's own (§4). Nor does it define any pack, its rows, its words, or how a builder
chooses a pack for a page.

## 1. The block

The block is defined in agent-action-capsule's `spec/contract-report-v1.md` §1 (AAC#379).

## 2. How a contract-report module reads the Result

A **contract-report module** is a presentation module that draws the contract-report view. These
rules bind it:

- **Summary first.** The core strip shows the Result's sealed `aggregate` in its own region after
  the banner, below the module's one line (presentation contract §9.1); the module adds no second
  copy of it. The strip shows it as it is: coverage, then the
  buckets (ER §3), the fourth `out_of_scope` bucket included when the Result carries it (ER §4.2). Coverage counts evaluations, beside the number of distinct requirements the
  claims cite ("24 evaluations of 4 requirements"), and the buckets list claims; the strip labels
  each with its unit and never calls `unknown_count` unresolved requirements (ER §3). It never
  recomputes the aggregate. A bucket that names a claim the Result lacks, or a claim with a
  different verdict, makes the Result invalid (ER §4); the Result checks report that, and the
  module does not repair it. Showing the sealed aggregate does not mean every judgment in it
  verified: a claim whose own checks fail is shown as failed, apart from the producer's counts.
- **Rows.** A row is one (`contract_ref`, `requirement_ref`) pair. Its tally counts that row's
  claims by `verdict` (`met`, `not_met`, `not_evaluable`, and `out_of_scope` when the Result carries
  the fourth bucket), each a separate count, always shown with
  its denominator ("2 of 5 claims"). A re-judged requirement has several claims, and each counts as
  a claim, never as a requirement. There is no percentage and no single score.
- **Several contracts.** A Result that cites more than one contract shows its rows grouped by
  `contract_ref` first, in order of first appearance.
- **Requirement tier.** A page MAY be built with a compiled Evidence Contract (presentation builder
  section 1, `contract`). The module then reads each row's `tier` from it by (`contract_ref`,
  `requirement_ref`): the row's tier is the contract's when `contract_ref` is the contract's
  `<id>@<version>` and the contract lists the requirement with a `tier`; otherwise it is not stated,
  never `must_have`. A row with no claim to read `contract_ref` from takes the contract's
  `<id>@<version>` when every claim of the Result other than its calibration claims
  (`type: calibration`, which cite a contract of their own) cites it, and is otherwise not stated:
  a Result whose other claims cite two contracts that share a requirement id reads a claimless row
  as not stated, never as the other contract's tier. Rows are drawn in tier sections, in this order: must-have,
  then informational (reported, never in the answer), then rows whose tier is not stated, and a
  group heads each section it has rows in. Each row shows its tier. The module's derived lines (a
  conversation's or session's result, the headline, a group's worst line) leave out rows the
  contract marks informational; a row whose tier is not stated stays in them. A conversation or
  session with no must-have or not-stated rule that applied, and an informational rule with a
  result (a verdict other than not applicable, out of scope or no claim), is not read as one to
  which nothing applied: it has a status of its own, shown with its own words and neither
  resolved nor missed. The Outcomes (`lines`) grouping counts it on its own line, headline part
  and, on a case-set page, tile, and keeps its informational rules drawn under their tier; the EU
  AI Act (`groups`) grouping counts it on its own headline part. An informational rule with no
  result leaves it as one to which nothing applied. In the Outcomes grouping, when every rule the
  page draws is must-have under the contract, the page draws no tier chips and no tier sections,
  uses the untiered footnote, and states in L0 that every rule is must-have in place of the split
  totals below; any other mix, a contract whose drawn rules are all informational included, draws
  chips, sections and the split totals. The EU AI Act grouping always draws them. The sealed aggregate
  the core strip shows is the producer's and counts every claim, so when the Result has an
  informational row the page says, once, that the sealed result counts informational rows and
  its derived lines do not. A host page says it in the core strip's card, under the figures, as part
  of the strip the host holds a module to, in every grouping; never on the generic Result page a
  report falls back to, and not on a page redrawn after the report is refused. A module rendered
  with no core strip says it in L0. In every grouping an informational rule's Not met link on the
  first screen also carries the pack's `requirement_tier.informational` word: in the EU AI Act and
  generic groupings, a Not met link whose counted failures are all informational under their own
  claim's contract; in the Outcomes grouping, the link of a rule drawn as informational. With a contract, the module also states the must-have totals in L0: the
  Result's sealed `buckets` claim ids (calibration claims left out) counted by the contract's tier,
  as Met, Not met, Could not decide and, when the Result has that bucket, Out of scope, of the
  must-have evaluations, with the informational count apart, the contract's id and sha256, the
  number of claims whose tier the contract does not state (in neither count, never guessed to be
  must-have) and the number of must-have claims that failed verification (still counted under
  their sealed verdict). The Result's `tier` (judged or recomputed) is a different field and is not
  read. With no contract, no row shows a tier and the module says the totals count every
  requirement in force.
- **Groups.** A row's group is the part of its `requirement_ref` before the first `.`. It is read
  from the claims; the producer never supplies it. Groups and rows keep the order of their first
  claim. A `requirement_ref` with no `.` is in a final group with no title. There is one level of
  grouping: a group is a heading, a row is level 1 and its claims are level 2. How groups and rows
  are laid out (lines or cards) is the module's chrome.
- **Assurance stays on the claim.** Each claim shows its `tier`, its `grade` and its carrier
  `status` (for example `WITHHELD` or `NOT_COMMITTED`). `analysis` and `story` text is never shown
  as evidence.
- **Typed claims** follow ER §4.1's rendering rules: a `reconcile` claim's `A_ONLY` and `B_ONLY`
  never read as `CONFLICTING`, and a claim of an unrecognized `type` is shown as unrecognized, never
  dropped.
- **`x-` members** (ER §8a). A contract-report page reads exactly the five `x-` members below and
  no other (capsule-viewer#1193). Each is display-only: none changes a claim's verdict, tier, grade
  or support, the aggregate or its buckets, a row's tally or a count of evaluations, or a check.
  Each value drawn from one is either checked against the sealed records or worded as the
  producer's statement, never as a fact. A member absent, or in a shape other than the one named,
  is not read, and what it would feed reads "not stated" or is not drawn. Reading any other `x-`
  member is a change to this list.
  - `x-evaluation-suite` (document): the EU header's evaluation pin. It is drawn only when the member
    is an object whose `suites` is a list of exactly one object with a string `name` and a
    non-negative whole-number `cases`, and whose `cases_not_stating` is 0; a string `revision` is
    drawn beside the name, any other `revision` is left out. No sealed record checks it: it is worded
    as the producer's statement.
  - `x-deployment` (document): the EU header's Deployer and Agent under test lines
    (capsule-viewer#1464, evidencebook#1681; Sherlock2's ruling). It is an object whose `deployer`
    and `agent_under_test` are each read on their own: only a non-empty string is drawn, and a line
    whose key is absent, blank or not a string reads "Not stated by the producer" while the other
    still shows. Apart from `entries` below, other keys are ignored. It is the only source of either line: they are never read
    from a file name, a host or a signer key (a signer says who sealed, not who deployed). No sealed
    record checks it: it is worded as the producer's statement.
    `entries` is read on a rule report's first screen only: a string of decimal digits, the number of
    entries of the agent's tool-call log the report covers. It is drawn as the log owner's statement.
    Absent or in another shape, nothing is drawn. Nor is it drawn when the file has a declaration that
    cannot be read: that screen then draws no note.
  - `x-case-set-comparison` (document): the EU sentence on this report beside its companion report.
    It is read only when `companion_pack` is a string. When `result` is a string, `same_members` a
    boolean and `members.here`, `members.there` and `members.in_both` non-negative whole numbers, the
    sentence says the members are the same only when `same_members` is true and the three counts are
    equal, and otherwise gives the three counts and the lengths of the lists `only_here`,
    `only_there` and `conversation_differs` ("not stated" for a list that is absent); either way it
    is worded as the producer's comparison, never as a shared seal. Otherwise only the companion pack
    and the producer's string `note` ("not stated" when absent) are drawn, worded as the producer's
    statement. No sealed record checks it.
  - `x-human-regrades` (document): the EU judge-by-person comparison, its agreement count (k of n,
    never a percentage) and each obligation card's calibration line. It is read only when `state`
    is a string; otherwise the EU page reads the calibration summaries the Result's calibration
    claims cite, as it does with no member. Each `pairs` entry is checked against the sealed records
    in order: its `claim` is a judged claim the card counts; its `rating`, not already taken by an
    earlier pair that passed, is cited by its `calibration_claim`, a calibration claim of this
    Result; and it links to its `report`. Where the claim's first citation is a report the page
    opened from a case, that report's own id must be `report`; else the claim must cite `report`;
    else, on a case set whose claim cites a case bundle the page does not open, the link is the
    producer's statement. A disclosed `human-rating/v1` rating must have rated `report`. A pair
    that fails is not drawn and is counted as refused. A withheld rating, or a disclosed one that is
    not a readable `human-rating/v1` record, is drawn with no person's verdict. A count that rests on
    a pair whose link is the producer's is worded as the producer's statement. An obligation card
    with no comparable pair says first that a stated pair cannot be compared, then that one was
    refused, and only then the line `state` picks (none in the window, awaiting a summary, no pair);
    that line and the tile's value with no pair are worded as what this Result or the producer
    states, with no number. The producer's `note` for a state other than `rated` is drawn marked as
    the producer's. The host also reads `state`: `rated_awaiting_summary` keeps it from drawing an
    empty calibration section. The calendar's weekly blind-check column is drawn only when every
    calibration claim can be read and placed in a week: a week with a sealed rater still names it, a
    week without one is left empty, and a calendar with no rater in any drawn week has no column.
    Only a drawn column with an empty week adds one line, once under that grid, that re-grades await a summary.
    Neither the section nor the column contradicts the statement.
  - `x-judge-pin` (claim): the judge provenance. Its `pin_digest` must be a string; a `pin` object
    is read as the pin's components. It is used only for a claim whose tier is not `recomputed` and
    whose cited record names no pin the page can read: a report withheld or not carried, a cited
    record that is not a report, or a disclosed report with no `judge_pin_digest`, never a
    `recomputed_determination` report. Its digest is counted with the pins the reports state, and
    the count of pins the producer states is drawn with it. A model is named only when every
    use of that digest gives components, they are the same, and they recompute to it. The core strip's judge pin
    line, a case's judge pin, and the EU header's judge model, when they rest on it in any part, are
    worded as the producer's statement. The mock and stand-in judge lines read a model id from
    components that recompute to the pin, the producer's included: a producer's statement that its
    judge was a placeholder only lowers what a reader may take from the verdicts, so it is drawn as
    the caution it is (capsule-viewer#828).
- **Reasons** (ER §4.4). A claim's `reason` is the producer's token for why the claim is unavailable
  or why its grade stopped short of `countersigned`. A module that draws a claim's row (the generic
  grouping) shows it beside the claim's verdict, and on a decided claim beside its grade, labelled as
  the producer's statement; a claim not yet in force shows it under its readiness label. The words are
  the pack's (`row.<requirement_ref>.reason.<code>`, §3, in a Result citing one contract), else the
  core's for the four tokens ER §4.4 registers, else the raw token. A `finding` token is drawn as a
  warning; a `setting` token and an unregistered token are drawn neutrally, an unregistered one always
  as its raw value, never as a pack sentence. A row's summary says that some claim of the row gives a
  reason. A claim that failed verification shows none. The cards that draw no claim row (Outcomes,
  EU) do not show reasons. Reasons are display-only: the module reads `reason` to draw it and to
  nothing else, so no verdict, grade, tally, bucket, count or check changes with it. The module reads
  the claim's `reason` member only, never an `x-` member (ER §8a), so a reason a producer keeps under
  an `x-` name is not shown.
- **Deal receipts** (capsule-viewer#228). A page may carry, beside the bundle, the receipt of each deal
  a report's claims are about: the page's `receipts` setting maps a deal id to that deal's receipt
  bundle, as the JSON text the node served. A claim's deal id is the entry for its `id` in the page's
  `receiptDeals` setting when the page carries one, and a claim with no entry has none. The page's
  builder sets it: evidencebook's report takes a claim's deal from the subject of the records the claim
  cites (evidencebook#116). Without that setting, a claim's deal id is its `id` before the first `::`,
  as the inference-deals Result writes it, and a claim with no `::` has none. Only a page that carries
  the `receipts` setting (possibly empty) draws anything for it, and only the generic grouping draws a
  claim's row.
  Under each claim of a deal whose receipt is carried, the module draws an "Open receipt" control
  (`generic.receipt.open`, closed again by `generic.receipt.close`); under a claim of a deal whose
  receipt is not carried it says `generic.receipt.not_carried`, with no control, and never "no
  record": the page lists the deal, so a missing receipt is a fault of how the page was built. A deal
  whose entry is `null` is a receipt the holder's disclosure policy keeps off the page on purpose; it says
  `generic.receipt.withheld` instead, with no control, and is not a fault. A deal whose entry is
  `{"state": "not-closed"}` had no settlement or delivery recorded when the page was built, so it has no
  receipt yet; it says `generic.receipt.not_closed` ("No receipt: this deal had not closed when this page
  was built."), with no control, and is not a fault (capsule-viewer#358). A deal whose entry is
  `{"state": "unsealed"}` is a deal the node sealed no deal for, so no receipt can exist for it; it says
  `generic.receipt.unsealed` ("No receipt: this node sealed no deal for this exchange."), with no control
  (evidencebook#2481). The entry may add `"reason"`: `paid` reads the same; `served`, `no_invoice` and
  `missed` (paid, on a version that should have sealed one) say `generic.receipt.unsealed_served`,
  `unsealed_no_invoice` and `unsealed_missed`, which add to that sentence; `records_only` says
  `generic.receipt.unsealed_records_only` (the report read the terms or payment, not the exchange). An
  unknown reason reads as none. Only `missed` is a fault. The module also draws the claims of those deals
  apart from the others, after the sealed deals' in-force rows (before the not-yet-in-force section), in up
  to three groups, each under a heading that counts its deals, each once whatever its claim count: the
  missed (`generic.receipt.unsealed_group_missed`), the paid (`unsealed_group_paid`), then the rest
  (`unsealed_group`); after another group the paid and the rest take `unsealed_group_paid_other` and
  `unsealed_group_other`. Any other object entry reads as
  not carried. Opening
  verifies the carried bundle with the runtime's verifier and draws it, under the claim, with the
  receipt module the page also carries (`capsulectl.deal-view/v0` or `capsulectl.deal-view-composed/v0`):
  the receipt's own cases and words are that module's, and this module adds none. A bundle that is not
  JSON says `generic.receipt.unreadable`, one that does not pass its checks says
  `generic.receipt.unverified` (a failed check is never worded as a load error), and a verified one no
  receipt module takes says `generic.receipt.no_module`; none draws a fallback page, and the report is
  unchanged. The module pairs a claim with a receipt by the deal id key. When the claim carries
  `subject_bundle` (ER §4.5), the module also computes the carried bundle's bundle digest and compares
  it with the member's digest before it draws anything for the claim: a different bundle says
  `generic.receipt.different`, with no control, and is never worded as a load error or a failed check;
  an equal one draws the control as above, and opening still shows the receipt's own checks, since a
  match is not a pass. A text that is not JSON is not compared and opens as unreadable; JSON with no JCS
  form has no bundle digest, so it cannot be the named bundle and reads as a different one. A claim with no
  `subject_bundle` is paired by the key alone, a filing that is the page builder's and that the module
  trusts (capsule-viewer#353). The comparison is display-only: no verdict, grade, tally, bucket or count
  changes with it. The page
  reaches nothing outside itself. These strings are locked entries (§3): a pack cannot reword them.
- **Other sealed records.** A module MAY also show other sealed records of the bundle (for example
  per-case reports) under the same rules: every number traces to sealed records, withheld stays
  explicit, and producer text is labelled as the producer's.
- **Applicability** (ER §4.3). A row whose claims are later is shown in its own section, after the
  in-force rows and never merged with them, titled `applicability.not_yet_in_force.title` with the
  note `applicability.not_yet_in_force.note`. Every tally in it carries the readiness label, so a
  later `not_met` never reads as a violation, and none of it counts in the summary's buckets.
  Whenever any claim carries `applies_from`, later or not, or the Result carries
  `applicability_as_of`, the summary shows the as-of date. A Result that carries the member shows it
  through `applicability.as_of.stated`, labelled as stated by the producer, and shows the
  UTC date of `generated_at` beside it through `applicability.generated_on`, never one
  in place of the other; without the member the as-of date is the UTC date of `generated_at`, through
  `applicability.as_of`. The date is written as "Nov 28, 2026", with English month names, never the
  reader's locale.
- **Requirements not covered** (ER §3, `requirements_covered`). When the Result lists what it covered
  and a cited contract record names other requirements, a module that draws the rules (the Outcomes
  card) MAY show each of those in a group of its own as a row marked not covered. Such a row has no
  claims and no tally, and counts in no conversation, bucket, summary or sentence: the run never
  judged it. The word is the pack's own key (§3), not a core one.
- **Copied facts are labelled as copied.** A claim's `applies_from` and `out_of_scope_allowed` are
  the producer's copy of the contract, and nothing here checks them against it (ER §4.2). The module
  shows `contract_fact.note` with the as-of date and beside the `out_of_scope` count, and never
  presents either fact as verified. Where the two places are adjacent (the out-of-scope count is
  the last tile and the as-of line follows the tiles), one note labels both and is printed once,
  in the as-of line.
- **Verdicts.** The kind shows the verdict values ER defines, and no others: `out_of_scope`, where
  present, is its own count, never part of `met`.

## 3. Words

Words come only from the module's wording pack and the core's fixed text (PC §6, §7.4), never from
the bundle. Which pack a page uses is an input to the builder or host, like the theme and the
locale: a builder may, for example, choose the pack for the Result's contract, or take it as a
command-line option. Delivering the pack to the module is the presentation runtime's.

A module MAY layer its own default pack beneath the host's pack, entry by entry. Each layer is
bound by its own `wording_sha256`, and the page records each layer's `wording_sha256`. A builder
MAY refuse to write a page whose pack is refused (PC §7.4) instead of falling back.

**Keys this kind defines.** Each is a full `WordingKey` once assembled. An enum value is
lowercased:

| Key | Meaning |
|---|---|
| `report.title`, `report.summary` | The report's heading and its one-line summary. |
| `group.<segment>.title` | A group's heading. |
| `row.<requirement_ref>.label`, `.detail`, `.not_evaluable` | A row's name, its explanation, and the note shown when its claims are not evaluable. |
| `row.<requirement_ref>.reason.<code>` | The pack's sentence for a claim's `reason` token `<code>` (§2). `<code>` is a token ER §4.4 registers, other than `label`, `detail` and `not_evaluable`, which would name another row key. With no sentence for a token, the module shows the core's words for a registered token and the raw token for any other, never nothing. |
| `verdict.<value>` | `met`, `not_met`, `not_evaluable`, `out_of_scope`. |
| `applicability.not_yet_in_force.title`, `.note` | The heading and note of the section for rows not yet in force (§2). |
| `applicability.as_of` | The as-of phrase, with exactly one `{date}` slot that the module fills with the UTC date of `generated_at` written as "Nov 28, 2026", with no locale formatting. A word without exactly one `{date}` is treated as missing. When it is missing, the module shows the bare date, never nothing. |
| `applicability.as_of.stated`, `applicability.generated_on` | The as-of phrase for a stated `applicability_as_of` (labelled as the producer's) and the phrase for the UTC date of `generated_at` beside it; each with exactly one `{date}` slot, else the bare date. |
| `contract_fact.note` | The label that says the dates and the `out_of_scope` switch are copied from the contract, not re-checked here. |
| `sufficiency.<value>` | `satisfied`, `gap`, `insufficient`, `unknown`. |
| `tier.<value>` | `recomputed`, `judged`. |
| `grade.<value>` | `self-attested`, `witnessed`, `countersigned`. |
| `status.<value>` | The lowercased EvidenceStatus, for example `withheld`. |
| `requirement_tier.<value>` | A row's requirement tier (§2): `must_have`, `informational`, `unstated`. |
| `report.contract_ref` | The one `contract_ref` the pack's contract texts are written for. |
| `report.regulation`, `.rubric_version`, `.quality_protocol`, `.quality_cadence`, `.quality_note` | The regulation the report is about, the rubric's version, and the quality protocol, how often it runs and its note. |
| `group.<segment>.citation`, `.summary`, `.method`, `.applicability`, `.judged_term.<n>` | A group's citation, plain-language summary, method, applicability note and judged terms, numbered from 1. |
| `row.<requirement_ref>.rule_id`, `.finding_id`, `.finding_owner`, `.finding`, `.finding_severity`, `.finding_recommendation` | A row's rule identifier and finding template: its id and owner, with either what was observed or a severity and a recommendation. |

`row.*` and `group.*` keys apply only when every claim cites the same `contract_ref`: a pack is
written for one contract, and two contracts can use one `requirement_ref` for different
requirements (ER §1). In a Result that cites several contracts, rows and groups show their raw
identifiers.

**Contract texts** (capsule-viewer#97). The `group.*` keys other than `.title`, the `row.*.rule_id`
and `row.*.finding*` keys and the `report.*` keys other than `.title` and `.summary` are read only
when `report.contract_ref` equals the one `contract_ref` the Result cites. A pack that takes over
the page (below) and names another contract contributes no `row.*` or `group.*` words either, and the
page says which contract it names. A grouping that draws obligations and has no text for the cited
contract says so and names it, and every requirement still shows its ref and verdict. Both sentences
are locked entries. The module's default packs carry no contract's text. Whether an obligation is in
force is read from the sealed claims (§2), never from a pack.

**Layout and the earlier kinds.** A host pack names its layout in `layout.grouping`; the built-in
default packs name theirs the same way. A pack takes over the page, selecting the layout and
supplying every word. The earlier kinds' blocks (`outcome-report/v1`, `eu-ai-act-compliance/v1` and
`eu-ai-act-obligations-report/v2`) are no longer read: such a block never selects a layout and the
verification page lists it as not interpreted. A Result that carries one and no pack-laid-out
`contract-report/v1` block draws the generic report. A pack that names `lines` or `groups` over a
Result whose claims do not all fit one card (they cite several contracts, other than the paired
calibration claims of the one contract, or a claim is not a requirement claim the card can place) draws the built-in Result page, which lists every claim by
verdict, instead: a card never merges a claim into another or leaves one out.

**Missing words.** Each layer is checked on its own (PC §7.4), and a refused layer contributes no
words. When every layer is refused, the core's own fallback labels are shown, and a word with none
is shown as its raw token or identifier. Otherwise, after layering, a word whose entry is missing
or whose assembled key is not a valid `WordingKey` is shown as its raw token or identifier. A
missing `report.title` shows no title. Nothing is guessed. Other keys a pack carries are the
module's own.

**A record's own output (capsule-viewer#1322).** A producer's pack may describe the disclosed
`agent_output` of a record it sealed, so the record page reads as labelled lines instead of raw
JSON: `record.payload.<member>.label` names a member of that payload, and `record.payload.<member>.format` is
`text` (the default), `amount` (a decimal string shown exactly as sealed, never parsed or rounded) or
`list` (an array shown comma-separated). The page draws the lines only when the pack names at least
one member and the payload is a verified object. Each label is drawn as the producer's words, never
as something the page checked, and apart from the integrity ladder, which is unchanged. A member the
pack does not name is drawn raw and marked as not described by the producer; nothing is guessed. The
whole payload stays one click away. These keys are not `report.`, `group.` or `row.` words and apply
whatever the grouping or the number of contracts.

`schemas/examples/presentation-manifest-v0/example-wording-pack-contract-report.json` is an example
pack for this kind; `schemas/check_contract_report_examples.py` checks it.

## 4. Resolution

**In the core runtime.** The built-in manifest `aac.builtin.result-contract-report/v0` (PC appendix
A) requires `result_version:evidence-result-v0` and `contract-report/v1` and forbids
`spec_version:report/v1`. It draws the generic Result page: the core runtime has no
contract-report module. The built-in Result page forbids
`contract-report/v1`, so a Result root that opts in resolves to this manifest, whether or not it
also carries an earlier kind (agent-action-capsule's `spec/REGISTRY.md` §14). The verification page lists the
engaged block as not interpreted, because the core applies no report view.

**A runtime with a contract-report module** registers that module **in place of**
`aac.builtin.result-contract-report/v0`, never beside it: the two match the same descriptors, so
registering both is an ambiguity error (PC §4.5). The module's manifest has the same match:

| Member | Value |
|---|---|
| `requires.bundle_kind` | `evidence-bundle/v2` |
| `requires.profiles` | `["result_version:evidence-result-v0"]` |
| `requires.extensions.required` | `["contract-report/v1"]` |
| `forbids.profiles` | `["spec_version:report/v1"]` |
| `audiences` | `["*"]` |
| `formats` | `["html", "fragment", "embedded"]` |
| `fallback`, `priority` | `false`, `1` |

It carries no `executable.wording_sha256`: the pack is a builder input, recorded as provenance (PC
§7.3). Its `canRender` is true whenever the generic Result page's would be, whatever the pack or
the number of contracts, so every Result root that opts in reaches it. A runtime MAY list the block
as interpreted by the module that resolved on it. `vectors/presentation-resolution/registration.json`
pins both registrations (`contract-report-module-beside-builtin`,
`contract-report-module-in-place-of-builtin`).

## 5. Earlier kinds

The earlier kinds are in agent-action-capsule's `spec/contract-report-v1.md` §5, and their
deprecation in agent-action-capsule's `spec/REGISTRY.md` §14.
