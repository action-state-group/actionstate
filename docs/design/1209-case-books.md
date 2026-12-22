# evidencebook#1209: one book per source case, with the person it is about

Status: built after the plan review's round 0 (Codex; Kimi out of quota) and the non-stop
decision on the person field (below). Written 2026-12-01 CST at main `83cecad3`.

## Problem

The tau2 import for evidencebook-skills#707 (EU AI Act spike S1,
asg-agent-team-ethan#705) needs each support ticket in its own book. capsulectl-book keeps one
book per profile (`book/log.jsonl`) or one per time window (`book/shelf.db`, #689). Ethan,
2026-12-01: "each support ticket would be a book but there can be same person books on the
shelf", and "ok with same approach as goose deal if that is simpler".

**The rule this shelf follows** is the case-per-book rule, not the report-side window rule of
#689 (Ethan 2026-11-22): a book is one case, never split by time; records never move between
books. A window profile keeps its windows; its case books sit beside them.

| # | Requirement (#1209) | Where |
|---|---|---|
| R1 | `backfill run` places each source case in its own book, with its own import record (window, gaps) | §2, §3 |
| R2 | each case book names the person it is about, in a field the shelf can list by | §2, §4 |
| R3 | the shelf lists one person's books | §4 |
| R4 | a Result over a case book reads backfill-only and its page draws the Imported stamp | §5 |
| R5 | single-book and windowed profiles behave as before | §1, §6 |

## 1. The case shelf: the deal plugin's one book per unit

Case books live in `book/cases.db`, an ordinary SQLite shelf (no window policy, no new shelf
form or file version), the form capsulectl-deal keeps one book per deal in (`Shelf.Open` per
book, `plugin/go/internal/deal/deal_shelf.go:65`). It sits beside the profile's own store, which
the case shelf never writes, so R5 holds by construction: no existing path opens `cases.db`.

Reused from the deal shelf: one book per unit opened by `Shelf.Open`; the `case/<id>` naming of
the adjudicator's case books; `--deal` on the core's bundle verbs (`cli.ExtendBundle`) as
`--case`. Not reused: `Shelf.Place` and `window_place` (they place a book in a window of a
journal-windowed shelf, 797 §3; cases are not windowed), the shelf journal and its facts
(`Journal` needs `Migrate`; capsulectl-book runs no cadence), and `xdealv1.StatusProvider.Report`
(x-deal-v1 books only).

Log ids: a case book is `<log_id>/case/<case id>`; the shelf's pass book (§3) is
`<log_id>/case-import`. A case id is the core's log-name alphabet without `/`
(`^[a-z0-9][a-z0-9._:-]*$`; tau2's ActionID `urn:tau2:airline:<model>:task-N:trial-T` fits), so a
log id parses back to its case. A profile whose own log id holds `/case/` or ends in
`/case-import` is refused case books. `OwnsLogID` declares both forms while `cases.db` exists, so
the core accepts their checkpoints under the profile's keys.

A verb reaches a case book through a view of the profile whose `LogID` is the case's log id
(as `windowProfile` views a window book); `openBookKeyedAt` sends such a view to the case shelf
before any other store. A view is told from a profile by how it was made (`caseProfile` records
it), never by the shape of its log id: the core allows a profile's own log id to hold `/case/`,
and that profile keeps its own book (review round 1). `openedBook.caseShelf` is its own field: `openedBook.shelf` keeps
meaning a windowed store, so no window branch sees a case book (plan review P1).

## 2. A case book

- **Seq 1** is the subject convention's `subject_root` (`subject.go`, ruling D-28):
  `{"subject_kind": "case", "subject_id": <case id>, "membership": "log"}`, so every later record
  is the case's member and `SubjectsOfRecord` reads that from a bundle.
- **The person** is the field `counterparty_ref` of that root, committed through `Entry.Fields`
  (`record.go:215-218`): the header carries a salted commitment, the opening stays in the
  holder's artifact store. No new record kind and no new name: the support ticket's customer is
  the agent's counterparty, the concept the header already names (Sherlock2, R16).
- **Decision** (Steven's door, taken under Non-stop decisions with Sherlock2's recommendation;
  recorded on [#1209](https://github.com/action-state-group/evidencebook/issues/1209#issuecomment-7330029499)):
  the id only as a committed field; a copy for any other reader carries the commitment only
  (book bundles carry field commitments and never openings); the opening is purgeable by
  retention without touching the log; the id comes from the source only, never inferred or
  edited, and a case whose source names none says why in each of its import records; Result
  wording "tickets whose source names this person", never "this person's tickets".
- **Fixed once written.** A later pass whose case line names another person, adds one or drops
  one is refused. A purged opening cannot be checked, so such a case takes no further rows.

## 3. `backfill run --case-books`

**Input** (backfill-source-record/v0, `plugin/go/BACKFILL.md`): a `case` line, `{"kind":
"case", "case", "person" | "no_person"}`, exactly one of the two; a row's `case`. The case id is
in clear in every copy (the log id, the root's `subject_id`) while the person is only committed,
so a case line whose `case` contains its `person`, ignoring case, is refused (Sherlock2's PR
review). The line is not yet in AAC text (#1212). A file with
either needs `--case-books`, and the flag needs such a file; each case is declared once; every
row names a declared case. A file with neither reads as before.

**Records.** Every record is plain `backfill-import/v0`: capsule-viewer's backfill timeline
refuses unknown members (`ts/src/backfill-timeline.ts:89-112`), so nothing is added to it.

- Each case's book gets its own import record per pass that brings it something new: its rows'
  Tier A, its window (its rows' cursor range), the gaps declared for its rows' sources, and a note
  on its person. Its Tier B Capsules go to it too, chosen around its own signals.
- The pass book gets the pass's source-wide record: every row's Tier A, the watermark, the
  horizons and their gaps, refused and late rows, and a note per case naming its book and import
  record. The watermark is read from the pass book alone, so it never depends on the profile's
  store (on a windowed profile the current window's book cannot see earlier passes; plan review
  P1).

**Order and recovery** (plan review P1). Everything runs under the case shelf's one writer lock;
the profile's own store lock is never taken. For each case: its root (first time), its Tier B
Capsules, its import record; then the pass record, last. The watermark moves only with the pass
record, so a pass interrupted before it is read again in full: the case book already pins those
rows (re-read, not digested twice; its Capsules are found by the existing scan), and a case
with nothing new keeps its latest import record, which the pass record names.

A Tier B Capsule a pass sealed before it stopped, which no import record lists, is listed by the
next pass's record rather than counted as already retained, under the batch the Capsule names,
with a note that the batch stopped before its record (review rounds 1 and 2; this holds in
single-book mode too). A case with nothing new carries its earlier record, batch and all (the
batch a conversation Capsule names), and what this pass found as `this_pass`, which alone decides
the exit status: a clean read after a partial pass exits clean.

**A row belongs to one case** (plan review P1): the first case book whose import record
digested a (source, id) keeps it; a later pass, or a later line of the same file, placing it
elsewhere refuses it. Ownership is read from the case books' own import records, so there is no
second copy of it; a record a crash left stored but not yet in its book's log is recovered first,
by opening its book (review round 1). The row digest is unchanged from single-book mode.

## 4. Listing by person

`book case list [--person ID]` reads `Shelf.Records` (no book opened), keeps each case book's
root, and opens its `counterparty_ref` from the holder's own artifact store. It is the holder's
listing: nobody without the openings can list by person. No index table, so the person has one
source, the signed root. Many books of one person list together.

## 5. One-book verbs and the Result

Every verb that opens one book takes `--case ID` (one resolver, `selectedProfile`; a test pins
the set): `close`, `acknowledge`, `rebut`, `reconcile`, `request`, `respond`, `result build`,
`result derived-inputs`, `report derive` (one answer; `--chain` is refused with `--case`),
`report build --seal`, `report check`, `holder-page`, `backfill status`, `policy`,
`card register`; the core's `bundle` and `disclose` through `cli.ExtendBundle`. `request` and
`respond` view the profile the core hands their callbacks.
`book case publish` and `book case checkpoint [--publish]` stand in for the core's `publish` and
`cll checkpoint`, which have no extension point; a case book keeps its own witness state
(`book/witness/cases/<digest of log id>.json`), since the core keys delivery state by (witness,
size) alone (plan review P1). Store-wide verbs (`window`, `migrate`, `doctor`) and verbs that
read no profile take no `--case`. A read never creates a case book.

**Publish creates a book too** (evidencebook#1514; Sherlock2 on the issue's what).
`book case publish --case ID --person ID` writes the §2 root through the same code as backfill
(`placeCase`, never placed) when the profile holds no book for the case, then publishes, all under
the shelf's writer lock; on an existing book `--person` is checked against its root
(`checkCaseRoot`). The request is sealed and its bindings checked before anything is written, since
a root is fixed. No `--no-person`: §2 has a case with no person say why in its import records, and
a publish writes none, so such a case is created only by backfill.

A `book case publish` of a `backfilled` request must name the batch and time of an import
record of the case book that imported rows (evidencebook#1517). Before sealing a Result over one
case book that reads backfill-only, `result build` and `report derive` require the book to hold a
record whose Capsule is marked `backfilled`, the case set's rule (evidencebook#1227, #1519).

A Result over one case book is built, sealed, disclosed and rendered with these verbs; when its
`coverage_report` counts only backfilled records, the page draws "Imported: the records behind
this result were all backfilled" (`TestCaseBookResultReadsBackfillOnly`, headless Chrome). One
Result over many case books needs a bundle across books, which no verb has
(`resultbuild.go:712`, `booklog.go:1099`): evidencebook#1210.

## 6. Tests

`plugin/go/internal/book/casebook_test.go`: placement and the pass record; many books of one
person; repeat after an interruption and a horizon gap seen through the pass book; a row staying
in its case; the person fixed; the source format; reads never creating; a windowed profile
untouched; per-case witness state; the `--case` verb set; the one-case Result and its stamp. The
existing backfill tests cover the single-book path unchanged.

## Open items

- AAC spec text for the `case` line before it ships outside the spike (Sherlock2, R16): a door
  for Steven after the spike, not built here: evidencebook#1212.
- Found while building, pre-existing: the first core-target write on a fresh windowed store
  fails before `artifacts.jsonl` exists: evidencebook#1211.
- One Result over many case books: evidencebook#1210.
