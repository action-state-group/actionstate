# Contract-report pages: information hierarchy and layout (design note)

Status: phase 1 is built in capsule-viewer#66 (see "As built" under
Phase 1); phases 2 and 3 are design only. The shared page layout against the
design target is built in capsule-viewer#942 (its "As built" closes §6).
This note fixes the information hierarchy and visual clarity of the two
contract-report pages, Outcomes and EU AI Act. It maps every page element to
the evidencebook record it comes from, ranks the elements into the three
levels the presentation contract defines, and phases the work. Its three
decisions were made on 2026-10-23 (§5). Code waits on capsule-viewer#58.

Ethan's direction: separate primary from secondary information, and make the
visual design clear. The earlier invoice-style statement mocks predate
evidencebook and deal, so this note does not copy them; it adapts to what the
records hold. It starts from Sherlock2's v2 mocks, which Steven has seen.

## Sources

| Ref      | Repository @ commit                                                                                  | Path                                                                                                                                                                                                                                                                                                                              |
| -------- | ---------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [pc]     | agent-action-capsule @ `17f0c9f7e56a6d019c6bb50b0cbfc9da9d57b6e5`                                    | `spec/presentation-contract-v0.md`: §6 (hints never supply data; producer annotations "never in L0"), §6.1 ("Modules MUST NOT restate verification"), §9.1 (L0, L1, L2; the core's part of L2 comes first; depth only from `host.depth`)                                                                                          |
| [cr]     | agent-action-capsule @ `17f0c9f`                                                                     | `spec/contract-report-v1.md`: §2 (summary first, rows, groups, per-claim tier, grade and status, applicability section, other sealed records, `x-` members never read), §3 (wording keys; a missing `report.title` shows no title)                                                                                                |
| [er]     | agent-action-capsule @ `17f0c9f`                                                                     | `spec/evidence-result-v0.md`: §3 (Steven's ruling of 2026-09-22: coverage first, then the buckets; "Nothing above the fold summarizes assurance"), §4.3 (`applies_from`, copied from the contract's `clause.effective_from`; absent means in force), §8 (`presentation/v1` header fields: producer name, logo, title; never data) |
| [m58]    | capsule-viewer @ `99007797b3714d95d3969f165613ff0ebda18fd7` (PR #58 head)                            | `ts/src/contract-report.ts` (line 123, one wrapper with its own two levels), `ts/src/report-levels.ts`, `ts/src/outcome-report-view.ts` (`conversationStatus`, `renderProducerNote` line 209), `ts/src/wording/contract-report-eu-ai-act.en.json` (no `report.*`, `group.*` or `row.*` entries)                                   |
| [shell]  | capsule-viewer @ `c48de50` (main, #61)                                                               | the core's folded "How this page was checked" section in `ts/src/evidence-graph-view.ts`. #58's head doesn't include it.                                                                                                                                                                                                          |
| [ebs]    | evidencebook-skills @ `757abc33b65d22e462d7ffc0b0c7aa2d4048570d`                                     | `demo/eu-ai-act-obligations/presentation.json`, `contracts/eu-ai-act-obligations/0.2.1.json` (no `clause.effective_from`)                                                                                                                                                                                                         |
| [book]   | capsule-cli @ main                                                                                   | `plugins/internal/plugin/book.go` (an evidencebook Close carries a `counterparty` book id)                                                                                                                                                                                                                                        |
| [bundle] | the tau2 demo bundles (30 sessions, 2026-10-01..03, mock judge)                                      | observed fields, listed in §2                                                                                                                                                                                                                                                                                                     |
| [v2]     | Sherlock2's v2 mocks, Buzz `46aa2888`, screenshots `48c3b67e…png` (EU) and `73ff64fe…png` (Outcomes) | the layout this note starts from                                                                                                                                                                                                                                                                                                  |

## 1. What the pages do today

Rendered from the demo bundles with #58's module ([m58]). Top to bottom:

| Order | Outcomes page                                        | EU AI Act page                                                                                          |
| ----- | ---------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| 1     | Producer note, "Added by this report's producer"     | Regulation title as the page heading                                                                    |
| 2     | "Outcome report" header with the conversation counts | "What was checked and what we found": one table per obligation, each with a "Show the N sessions" drill |
| 3     | "Results rule by rule": 9 rows, each with a drill    | Proofs (method, test wording, what ran)                                                                 |
| 4     | Day by day, Human spot checks, Proofs                | Verification: receipts, a 745-record list, the ten checks, extensions                                   |
| 5     | Verification: the same raw dump, 707 records         |                                                                                                         |

Neither page shows the sealed aggregate (coverage, then buckets) that [cr] §2
and [er] §3 put first. The answer sits in the rule tables, and both pages end
in the full core verification section, unfolded, because #58 predates #61.
The producer note opens the Outcomes page, although [pc] §6 keeps producer
annotations out of L0. On Outcomes, the day view shows one tile dated
2025-06-05, because it groups by the case records' own dates; the judgments'
`period` says 1, 2 and 3 Oct.

## 2. Where each element comes from

**Exists**: a sealed record, the sealed Result, or the verifier's own result
holds it. **Gap**: nothing sealed holds it today; a producer change fills it.
**Door**: filling it needs an AAC spec change (§5).

| Element                                       | Source                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | State                                                |
| --------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------- |
| Report name                                   | wording pack `report.title`, chosen by the claims' `contract_ref` ([cr] §3). No fallback: a missing `report.title` shows no title. Neither default pack has a `report.*` entry yet; Outcomes has only `lines.title` ([m58])                                                                                                                                                                                                                                                                                                                                      | Gap in both packs (phase 1 wording migration)        |
| Contract id and version                       | every claim's `contract_ref` (`eu-ai-act-obligations@0.2.1`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | Exists                                               |
| Period                                        | the judgment records' `period` (`day:2026-10-02`), first to last; the Result's `generated_at` as the as-of date                                                                                                                                                                                                                                                                                                                                                                                                                                                  | Exists                                               |
| Population                                    | the case records the claims' evidence cites. Claim ids aren't used: [er] §4 defines `id` only as unique                                                                                                                                                                                                                                                                                                                                                                                                                                                          | Exists                                               |
| Issuer                                        | each record's `operator` (`tau2-demo`) and `producer-key/v1`. `presentation/v1` defines `producer_name` ([er] §8), but evidencebook-skills doesn't emit it                                                                                                                                                                                                                                                                                                                                                                                                       | Exists (operator); Gap (`producer_name`)             |
| Subject line ("Airline support agent")        | nothing sealed. Words describing a contract belong in the wording pack (`report.summary`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | Gap (pack wording, no door)                          |
| "Prepared for"                                | an evidencebook Close names a `counterparty` book id ([book]). The AAC `close/v1` schema has no counterparty field. In this bundle the value is a placeholder and the Close isn't disclosed                                                                                                                                                                                                                                                                                                                                                                      | Gap (§5, D1)                                         |
| Statement number                              | nothing sealed                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | Gap (§5, D1)                                         |
| Sealed aggregate                              | the Result's `aggregate`: coverage, then the met, not met and not evaluable buckets                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | Exists                                               |
| Requirement count                             | distinct `requirement_ref` in the claims                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | Exists                                               |
| Per-case status (resolved, missed, undecided) | claims grouped per case, with `conversationStatus` ([m58]), which also has `unverified` and `nothing-applied`                                                                                                                                                                                                                                                                                                                                                                                                                                                    | Exists (derived)                                     |
| Rows and groups                               | one row per (`contract_ref`, `requirement_ref`), grouped by the part before the first `.` ([cr] §2)                                                                                                                                                                                                                                                                                                                                                                                                                                                              | Exists                                               |
| Row and group wording                         | wording pack `row.<ref>.*` and `group.*`. The EU default pack has none yet; the module still takes test names from the presentation block ([m58])                                                                                                                                                                                                                                                                                                                                                                                                                | Gap in the EU pack                                   |
| Per-claim tier, grade, status                 | each claim's `tier`, `grade` and carrier `status`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Exists                                               |
| Judge: live or mock                           | the judgment record's `judge_pin` model id, a free string ("(mock backend …)"). evidencebook-skills#26 asks for a recorded judge mode                                                                                                                                                                                                                                                                                                                                                                                                                            | Partial                                              |
| Witness receipts                              | checkpoint receipts. None in this bundle                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | Exists (as absence)                                  |
| Human re-grade records                        | `calibration-summary/v1`. None in this bundle (capsule-viewer#62)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Exists (as absence)                                  |
| EU in force vs binding later                  | each claim's `applies_from` ([er] §4.3), copied from the contract's `clause.effective_from`. Neither the claims nor contract 0.2.1 carry one. The only source today is the presentation block's `applicability`, a hint                                                                                                                                                                                                                                                                                                                                          | Gap (§5, D3)                                         |
| EU findings: severity, recommendation         | the presentation block's per-row `finding`. That's a producer annotation. Its digest sits in the Result's `x-presentation-digest`, but a page reads only the five `x-` members the module spec's §2 lists (capsule-viewer#1193) and this is not one, so the page can't claim the binding                                                                                                                                                                                                                                                                         | Exists (producer annotation)                         |
| Finding owner and due date                    | `finding.owner_due` holds "Sample placeholder" only                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | Gap                                                  |
| Judge's reasoning                             | the judgment record's `rationale`. With the mock judge it is a probability sentence                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | Exists (thin on mock)                                |
| Conversation turns                            | the case capsule's input original in `capsulectl/agent-input-originals/v1`, keyed by the case capsule id (`agent_interaction.messages`). Only when the bundle was built with `--attach-input-originals`. The EU demo bundle carries all 30; the Outcomes demo bundle carries none. #58 draws it with `renderChat` ([m58] `report-levels.ts`), or says it isn't in this bundle                                                                                                                                                                                    | Exists when attached                                 |
| Capsules behind a case                        | each judgment record's `source_capsule_id` names the case capsule, and every claim's `evidence` cites it too (since evidencebook-skills#11; all 216 Outcomes claims do); the bundle's record for it is the book entry whose `subject_ref` names that capsule; the completeness certificate gives that entry's leaf under the bundle checkpoint. The case capsule itself isn't a bundle record. The core's record list marks each record with a `data-capsule-id` attribute only, no element id, inside a section the core folds, so nothing can link into it yet | Exists (data); Gap (link targets, phase 2 core item) |
| Verification anchors                          | bundle `checkpoint` (`log_id`, `root`, `mmr_size`), `producer-key/v1`, record count                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | Exists                                               |

## 3. The hierarchy

The three tiers are [pc] §9.1's three levels. The host creates the regions and
sets the depth. The core's strip (the mock-judge mark, the imported
line when the Result rests on backfill alone, then the sealed aggregate; capsule-viewer#81) follows the banner, below the module's one line (#1282); the module fills the rest of L0 and L1
and appends to L2 after the core.

**L0, what matters.** One screen. Every figure traces to L1.

Page order (capsule-viewer#1282, ruled on #1298 from Steven's 8 Dec readability
review; it replaces #605, Steven's ruling u1629, which put the strip first):
header chrome, L0 (the module's one line, the answer), the core's verification
banner with its details line and witness notice, the core strip, then the
core's check counts, then the module's items below. A phone's first screen
(393 px) holds the answer and the banner; the sealed aggregate and the counts
follow. The counts are one
line, "Checks: N passed · N failed · N not checked" (wording-pack entries `front.counts.*`, locked), read from the same count as the
folded "How this page was checked" summary, and under it, when the module
drew any, the Not met label and one link to each requirement row with Not met
results (a module marks such a row with `markNotMetRow`; Sherlock2 ruled that
"failed rows" means these rows, not failed checks). A link opens the toggles
around its row. A refused or failed bundle has no strip and no L0, so its
banner stays first. The V1 check (`ts/test/helpers/layout-modes.ts`) requires
the answer and the banner on the first phone screen of every report mode.

1. The sealed aggregate, as is, in the core's strip, first in its region after the banner
   (capsule-viewer#81, #1282): "216 evaluations of 9 requirements · 54
   excluded as not applicable · 0 evaluations with an unknown result", then
   the met, not met and not evaluable buckets, each labelled with its unit
   (evaluations). Never recomputed, except that calibration claims
   (`type: "calibration"`, weekly checks of the judge that the sealed
   aggregate counts like requirements) are taken out of the figures and drawn
   on their own line, "N calibration checks of the judge, not counted as evaluations", so the strip plus that line is
   the sealed coverage; the count-mismatch marker fires for any other gap.
   `unknown_count` is never called "unresolved" ([cr] §2, [er] §3). Each bucket's count sits beside its
   denominator, the evaluated population ("of 216").
2. Statement header, the module's first: report name (wording pack),
   contract id and version, period, population, requirement count, and the
   issuer (`operator` and the producer key's short id).
3. One derived line, with its own unit: Outcomes "30 conversations: 0
   resolved · 29 missed · 1 undecided", where each count opens its list in L1
   (#58 already draws those lists); EU "29 / 30 sessions with at least one
   test not met", from phase 2, when the session grid exists to trace it to.

Per D5 (b), one more L0 line, drawn only when a judge is a mock or another
stand-in no model read (capsule-viewer#1150): "Verdicts are from a mock judge
and are placeholders.", its stand-in form, or one naming both; each starts
"Some verdicts" unless every counted judged evaluation is a placeholder. Since
capsule-viewer#81 it is the first line of the core's strip, before any
figure (it was a mark in the report's header from 2026-10-23), and for a mock the
folded assurance line in L1 then leaves the judge out, so the page says it
once.

No assurance strip in L0. [er] §3 is Steven's ruling: "Nothing above the fold
summarizes assurance". No "Verified" pill: the core's banner and #61's
"Contents checked" pill already state it, and [pc] §6.1 says modules don't
restate verification. Decision D5 asks Steven whether he wants the v2 strip
anyway.

**L1, why.**

4. An assurance line at the top of L1, scoped to what the bundle holds:
   judge mock or live (rule D4), "Witness receipts: none in this bundle",
   "Human re-grade records: none in this bundle". Each claim's own tier,
   grade and status stay in its row and drill-down.
5. The rule table (Outcomes) or test table (EU): one row per requirement,
   grouped. EU groups are obligations (article and title), and each test is
   its own row. Every row's tally counts that row's claims by verdict, each
   with its denominator ("4 / 24 claims"), and a bar over those claims. The
   cases where the rule is not applicable aren't claims: they show beside the
   tally as a count of conversations or sessions, never inside it. When the
   Result carries an `out_of_scope` bucket, it is its own count. No pass rate,
   no percentage ([cr] §2).
6. EU only: the producer's findings, as text under a fixed label, "Producer's
   findings, presentation text, not evidence". No tally, no severity column in
   the test table, no owner or due column.
7. Phase 2: the case grid, cases by rules, grouped by day, on both pages.
   Opening one case answers "can I see the chat and the capsules behind it?":
   - **Conversation:** the turns from the case capsule's input original,
     when the bundle carries it. Otherwise the page says the conversation
     isn't in this bundle and shows nothing else (the case capsule's digest
     is still sealed).
   - **Capsules behind it:** the case capsule; its book record; every
     judgment record for this case, one per rule; and the checkpoint, as the
     book record's leaf under the bundle checkpoint's root and size. The book
     and judgment records link to their entries in the core's record list
     once the core provides targets (phase 2 core item); until then, and
     always for the case capsule, which isn't a record of its own, the ids
     show as text. The case capsule is reached through the book record that
     names it.
   - **Per rule:** verdict, tier, grade, the carrier status labelled as the
     record's evidence status (not the verdict, so a SATISFIED status beside
     not_met doesn't read as a contradiction), and the judge's note as the
     record holds it.

**L2, verify.**

8. The core's verification section, first and unchanged ([pc] §9.1). The
   module never touches its open state. The core sets it: #61 opens it when
   verification fails, but [pc] §9.1 also says that at depth L2 "everything
   is open", and #61 keeps it folded on a verified bundle even then. That
   gap is the core's to fix (the shell, not this module), listed in phase 1.
   The module's own disclosures take their open state from `host.depth`.
9. Then module detail: "Check this report yourself", four anchor cells
   (producer key, log, checkpoint root and size, record count) and the steps.
   With a witness receipt, a step compares the root with the receipted
   checkpoint. Without one, the step says only that the bundle carries no
   witness receipt, and that a reader who gets the log's checkpoint for this
   size can compare roots. It never says no outside checkpoint exists.
10. Day by day and human re-grades (phase 3), the producer note under its
    label, and the proofs.

## 4. Where this differs from the v2 mocks

The v2 mocks set the direction: header, KPI band, register or scorecard, case
grid, folded proofs. This note keeps that and changes these, so the page
draws only what the records hold and keeps the specs:

1. **The sealed aggregate leads L0.** v2's tiles are derived figures. [cr] §2
   and [er] §3 put coverage and buckets first.
2. **No assurance strip in L0** ([er] §3). It becomes the L1 assurance line,
   unless Steven says otherwise (D5).
3. **No pass rate** ([cr] §2).
4. **No findings tile, no severity column.** Findings are producer
   annotations: text under their label in L1 ([pc] §6). v2's "Act now / Gaps /
   Clear" status is dropped: nothing defines it.
5. **One row per test.** v2 and the live module merge Art 50(1)'s and
   Art 26(1)'s two tests into one row. [cr] §2 makes each requirement a row.
6. **No in-force split yet** (D3). v2's "In force / Binding from 2 Dec 2027"
   sections read the presentation block, a hint.
7. **No "Test not checkable" tile.** Its only sources are producer text or a
   roll-up of one requirement into a status. The row's own not-evaluable
   count, with `row.<ref>.not_evaluable` from the pack, says it.
8. **Absences are scoped to the bundle.** "No re-grade records in this
   bundle", not "no person re-graded".

Rules come before the case grid, as in v2.

## 5. Decisions and one-way doors

D1, D3 and D5 were decided by Ethan on 2026-10-23, as recommended, in the
ruling thread (Buzz message 27b243c318d98b7ddb138fee10dc16713fd420ccb7df3f44eae7a7695d6cef7c (channel 0d760ea3-529d-4dec-b309-24184967f8e0, thread 187508cba40e3e501dd41d3d09568ab6c4bc3d5a3ab64ca34c5a50684a8070ad)). D5 touches Steven's 2026-09-22 ruling, and he may still
object there.

- **D1, statement header fields. Decided: keep closed.** The header shows
  the issuer and the contract, and nothing for "prepared for" or a statement
  number.
  - "Prepared for" has a two-way route. An evidencebook Close names a
    counterparty book ([book]). [cr] §2 already lets a module "show other
    sealed records of the bundle", so showing a disclosed Close's
    counterparty is a view rule, not a spec change. What it needs is
    producer-side: disclose the Close in the report's closure, and label its
    counterparty as the producer's statement (a Close is a `producer_claim`).
    It gives a book id, not a display name.
  - A statement number, or a display name for the counterparty, has no
    sealed source today. That is a data gap. Another sealed record could
    carry it, which would again be a view rule. Only if it goes into
    `presentation/v1` as a new header field is it a door: an [er] §8 change,
    and a header field can't be withdrawn once published.
- **D2: issuer name.** evidencebook-skills could emit `presentation/v1`
  `producer_name` ([er] §8). No door. Small follow-up.
- **D3: applicability, a hard gate for the EU in-force split.** Until the
  claims carry `applies_from`, the EU page draws every test as in force, as
  the sealed Result says ([er] §4.3: absent means in force), with no split
  and no in-force figures. The work is in evidencebook-skills: the contract
  gains `clause.effective_from`, which is a new contract version after
  0.2.1, and the claims copy it into `applies_from`. **Decided:** the date
  goes in the contract clause (pinned), and every condition that narrows
  when or to whom an obligation binds is drawn beside it: "Annex III
  high-risk systems only", and "contested" for Art 86. The date is never
  drawn alone. A single date can't carry those conditions, so they live in
  the pack's `row.<ref>.detail`.
  When D3 lands, the split ships as [cr] §2 defines it: its own section,
  readiness labels on every tally, nothing in the buckets, the as-of date and
  the copied-fact note.
- **D4: the judge line fails closed.** "Mock" may be drawn from the model-id
  string, because it weakens the claim. "Live" is never drawn from that
  string. Until evidencebook-skills#26 records the judge mode, the page shows
  the model id under "producer-stated".
- **D5, the v2 assurance strip. Decided: (b).** v2, which Steven saw, puts
  "Mock judge · No witness · No human review" above the fold. His
  2026-09-22 ruling ([er] §3) says nothing above the fold summarizes
  assurance. But with a mock judge, L0 says "0 resolved · 29 missed" and
  only L1 says those verdicts are placeholders. Two options:
  - (a) Keep the ruling as written. The strip is the first line of L1.
  - (b) Keep the ruling, plus one L0 line drawn only when the judge is mock:
    "Verdicts are from a mock judge and are placeholders." It fails closed
    as D4 does: a mock judge isn't an assurance summary, it means the
    verdicts aren't real.

  Decided (b), as Sherlock2 also recommended. The sketches draw it.

## 6. Phases

Each phase is its own PR in capsule-viewer after #58 merges. New wording keys
go to Sherlock2 for copy review.

**Phase 1, level structure and order.** This is not only a visual reorder.
#58 fills one wrapper with its own two toggle levels ([m58]). Phase 1:

- Moves the module onto the host's L0, L1 and L2 regions, takes open state
  from `host.depth`, and appends its L2 detail after the core's section
  ([pc] §9.1). Rebased on #61.
- L0: header with the D5 (b) mock-judge mark under its title, sealed
  aggregate, the Outcomes per-case line.
- L1: the assurance line as the first row of the card that holds the rule
  or test table, the tables with per-row claim tallies, the EU findings
  under the producer label.
- L2: anchors and steps (step 3 conditional), the producer note, the proofs.
- Wording migration: both packs gain `report.*` entries (Outcomes has only
  `lines.title`, and with no fallback the title would vanish), and the EU
  pack gains `group.*` and `row.*`, so test names stop coming from the
  presentation block. Plus the new keys for the aggregate line, the
  assurance line, the D5 (b) line and the steps.
- The Outcomes title names the month (`lines.title.month`, `{month}` and
  `{year}`) when every dated conversation falls in one calendar month; each
  pack words the whole title, so a pack that sets `lines.title` also sets
  `lines.title.month`. A section 3 `report.title` override is drawn
  as given, with no month.
  An Outcomes case-set page whose presentation header has a title draws
  neither: the header title is its heading (#868).
- Goldens for both pages change.
- In the shell, not the module: the core's verification section opens at
  depth L2, as [pc] §9.1 requires.

As built (#66), after Ethan's review of the first render ("too much text";
replace the stamp with a callout):

- The module draws no "Verified" stamp ([pc] §6.1). The core banner carries
  the verification section's counts and a link to it, and on a report frame
  is a full-width callout.
- The aggregate is a compact box: the sealed coverage line and bucket
  counts, with a marker where the claims give another number. This is
  the reverse of the generic Result page, which leads with the
  recomputed number and keeps the stated one on its marker. Both show the
  disagreement ([pc] §3); here [cr] §2 has the sealed number lead. Keep
  it that way.
- The assurance line is one folded line opening L1; the full Judged,
  Witnessed and Verified lines are inside.
- Rule and test rows open in place through a button in the row. Outcomes
  leads with not met and puts "not applicable" in the expansion; an EU
  obligation heading opens to its plain-language text with its
  applicability. Notes that explain a figure sit in a footnote block.
- D3 in the session detail: a date not yet in force carries the pack's
  `row.<ref>.detail` beside it, never the presentation block's hint, and
  a locked line saying the conditions are not stated when the pack sets
  none.
- Not yet built, still phase 1: the `report.*`, `group.*` and `row.*`
  wording migration, and per-row claim tallies ("n of m claims").
- Dropped: headline numbers in conversations or obligations, with the
  aggregate moved to L1. Ethan agreed on 2026-10-23 with Steven's ruling
  that coverage leads and the claim buckets follow ([er] §3), so the order
  stays as built: the compact aggregate (coverage line, then the buckets),
  then the Outcomes per-case lines or the EU test table.
- Undecided by Ethan: one row per EU obligation with a worst result. It
  conflicts with [cr] §2 (one row per requirement, no single score).

**Phase 2, case-first rows.**

- The case grid in L1 on both pages, cases by rules, grouped by day.
- The drill-down per case (§3, item 7): conversation turns when attached,
  the capsules behind the case, and the per-rule detail.
- In the core, not the module: each record in the core's list gets a stable
  element id, and the core opens its section when the page is navigated to
  one of its records. The module never opens the core's section itself.
  Until this lands, the drill-down shows record ids as text.
- With the mock judge, the judge's note is a probability, shown as the
  record holds it.
- For the Outcomes demo to show conversations, its bundle must be built
  with `--attach-input-originals` (the EU demo already is). That discloses
  the raw conversations, which is the producer's choice; the page only shows
  what the bundle carries.
- The EU per-session line in L0, now traceable to the grid.

**Phase 3, day and re-grades.**

- Day by day from the judgments' `period`.
- Human re-grades from `calibration-summary/v1`, with #62's wording.

**Gated separately:** the EU in-force split, on D3's contract change.

As built (capsule-viewer#942), the page layout against Steven's design target
`docs/design-targets/outcomes-report-sample.html` (Ethan: "这个看起来排版很成问题啊",
"calendar 怎么有两个，而且每天的都不能 click"). Both packs, and the generic
report, take one shared layout; the EU pages keep their content and counts
(their own redesign is capsule-viewer#943).

- One column: the target's `.wrap`, 1080 px with its 28 px gutters inside, at
  every width (`--aac-report-width` and `--aac-report-gutter` in the shell,
  on `#app.cv-shell-chrome`). Every block, the core's (strip, counts,
  opening line, banner, witness notice, identity, charts, the folded check
  section) and the module's, starts at the column's left edge and ends at its
  right one; a box, the core's, a chart's or a report card, pads its content
  by 18 px (`--aac-report-box`, which the report cards' `--inset` now reads),
  so text inside every box starts at one edge too, the strip and banner
  included (the core's grey square mark was dropped, #1420). The page
  is white, as the target's. The direct-child order the frame guard checks
  is unchanged and no wrapper is added.
- Tiles are as tall as their counts (`align-items:start`); the out-of-scope
  note sits right under its tile, in the same grid cell, beside its count
  (module spec section 2, "Copied facts"), not inside it.
- On a case set the conversation tiles state each status's count once: the
  Result table keeps its rows, help sentences and drills, and only rows no
  tile counts (held, added) keep a count; the tiles take the percentage
  option the table's column had. A single Result has no tiles and keeps the
  table as it was.
- One calendar: the producer's checked calendar, which the core draws, is
  the page's, styled as the target's s-month (equal day tiles, the day's
  count, its judged line and a bar; seven columns at 393 px with the number
  and the bar alone). The Outcomes report draws no Day by day beside it. A
  whole day tile opens its day's section, by mouse and by keyboard; the
  section lists the day's conversations, each opening its card (on a page
  with no producer calendar, the module's Day by day tiles do the same). A
  day with no data links nowhere; No cases, Not run and outside-period days keep their
  states. The dating ("source says", the time zone caveat, the sealed span)
  is said once under the grid, and the cases outside the window are counted
  there, of how many (Sherlock2's rulings in the #942 thread,
  buzz event b0d5d9e7). report-views.md has the rules.
- Kept as they are: the core's strip and counts above the module's tiles,
  and the banner between the opening line and the tiles (presentation
  contract 9.1); the target's navy header band and numbered steps are the
  module's content, outside this change. The grey square, the core's mark
  on the strip and banner, was dropped with its legend line on Steven's
  answer (#1420).

As built (capsule-viewer#943), the EU AI Act page over a case set or a
single Result (`groups` pages) draws six blocks, each from a sealed field and
"not stated" where the bundle carries none:

- Header: the period, the date the obligations are stated as in effect on
  (the Result's `generated_at`), and one pin each for the deployer (not
  carried: "not stated"), the evaluation (`x-evaluation-suite`, one suite with
  every case stating it), the agent under test (not stated), the judge (the
  judged claims' one `x-judge-pin` model), the rubric (the block's
  `rubric_version`) and the adjudication protocol.
- Two reports: the recomputed and judged split, and one sentence from
  `x-case-set-comparison` (`same_members` and the member counts; never a
  shared seal).
- Three tiles: sessions, human agreement from `x-human-regrades` (k of n,
  never a percentage), sealed records. The count of requirement evaluations
  is a figure of the requirements, so it is one line under the By obligation
  head ("360 requirement evaluations sealed", #1282), shown even when no
  obligation has a card.
- One card per in-force obligation with a decided session, one row per test
  and tier with its own counts, a calibration line, and a link to the
  obligation's tests below.
- The judge checked by people: the `x-human-regrades` pairs as a judge by
  person matrix, or the producer's state note with no number.
- The calendar: the core's charts move after the module's L1 on a `groups`
  page only (non-EU pages unchanged), and each in-window day lists every card
  obligation's met, not met and not evaluable sessions, from the calendar's
  cited case records; the weekly human check reads "not stated".

No compliance verdict and no percentage (Steven, ops u687).

## 7. Sketches

Both sketches are static pages drawn from the demo bundles' sealed Results:
the aggregate, rows and per-case states are read from the Result, and the
verdicts are placeholders because the judge was a mock. The purple level tags
mark this note's levels and aren't part of the design. Group and row names in
the EU sketch come from the presentation block only because the EU pack has no
`row.*` words yet; the build takes them from the pack.

Each sketch opens one case. The EU bundle carries the conversations, so its
sketch shows the first turns; the Outcomes bundle doesn't, so its sketch shows
the "not in this bundle" state. Both list the capsules behind the case.

**Outcomes** (`contract-report-layout/outcomes-sketch.html`):

![Outcomes layout sketch](contract-report-layout/outcomes-sketch.png)

**EU AI Act** (`contract-report-layout/eu-sketch.html`):

![EU AI Act layout sketch](contract-report-layout/eu-sketch.png)

## 8. Rules the build must keep

- L0 starts with the sealed aggregate, as is. Every figure traces to L1.
- Every count traces to the Result or a sealed record; none comes from a
  presentation block ([pc] §6).
- Wording only from the wording pack; depth only from `host.depth`.
- The core's verification section is first in L2 and untouched.
- Producer annotations only under their fixed label, never in L0, and
  without claiming a binding the page didn't check.
- No percentage, no single score, a denominator on every count; a row's
  denominator is its claims.
  One ruled exception: the Outcomes report's exceptions table shows each missed
  rule's share "Of all conversations" beside its count (Steven, 2026-12-20,
  Bots Buzz 5f9415d4, approved in ad5591b1, thread cbb21a3b).
- Each claim keeps its tier, grade and status.
- An absence is stated and scoped to the bundle, never hidden.

## Where the obligation texts come from (capsule-viewer#97)

The viewer's default packs carry no contract's text (Sherlock2, amending the
issue's condition 1). A producer's pack carries it and names its contract in
`report.contract_ref`. A host pack takes over from an earlier kind's block only
when it names a contract or the bundle has no such block, so a pack of page
words only (our consumer, operator and EU deployer packs) leaves an alias-era
page's texts as they are until the readers are removed. The rule is in
`spec/contract-report-module-v1.md` §3. The built-in layouts name
`layout.grouping` as any host pack does.
