# One Result and one bundle over many case books (evidencebook#1210)

Status: draft for plan review. Stacked on #1209 (case books: one book per support ticket on the
profile's case shelf `book/cases.db`, each rooted at a `subject_root` that carries the person the
case is about as a salted field commitment, `field_commitments["counterparty_ref"]`, opening held
by the holder; a case whose source names no person has none).

## 1. Problem

The EU AI Act report (evidencebook-skills#712) is one Result, one bundle that `capsulectl verify
--bundle` checks, and one page, over every support ticket. #1209 puts each ticket in its own
book. Today a Result and its bundle are one book's:

- `book result build` resolves every citation in the profile's one book
  (`capsulectl/internal/book/resultbuild.go:251`, `resolveResultCitations`) and feeds the core's
  Result gate only that book's records (`resultrecords.go:83`, `bookGateRecords`).
- An Evidence Bundle v2 is one log: one anchor checkpoint, one interval (`bundle.go:131-185`).
- The page resolves every claim's evidence digest against the bundle's own records: AAC's
  `buildResultRoot` (agent-action-capsule `ts/src/result-root.ts:1938-1951`, used by
  capsule-viewer `ts/src/evidence-graph-view.ts:3451`) marks a claim whose digest is not a record
  of the bundle "unsupported: cited evidence not in this bundle" (`evidence-graph-view.ts:2997`).

So a Result whose claims cite records of N other logs has no book that holds it, no bundle that
carries it, and no page that would show it as supported.

## 2. The shape: #689's report over windows, with case books for windows

#689 §5 already reports over many books: the requester's book holds one record per member book
(a response, carrying that book's proofs at its tree) and one record that states the set (the
`window_chain`); the Result cites them, all in the requester's book; `VerifyReportCoverage`
checks from the bundle alone that every member has exactly one answer at its tree
(`window_report.go:47`, `:172`, `:484`). The case set is the same with:

| #689 | case set |
|---|---|
| a window book | a case book on the profile's case shelf |
| `response` record, payload: the holder's reply with inclusion proofs at the window's final tree | `case_bundle` record, payload: an Evidence Bundle v2 of the case book at a checkpoint (as `held_bundle` holds a peer bundle, `held_bundle.go:18`) |
| `window_chain` record: the range and its windows | `case_set` record: the selection and its cases, each `{case, log_id, entries, root, record}` (the `window_close/v2` `placed` shape, `docs/design/797-deal-window.md` §3, plus the case id and its `case_bundle` record) |
| `ReportFromWindows`: each claim cites ≥1 answer, nothing but answers and the chain | `result build`: a Result citing a `case_set` cites its `case_bundle` records, the set, and optionally the profile book's own records |
| `VerifyReportCoverage`: `window W has no answer`, `... not its final tree` | `VerifyCaseSet`: `case <id> is not cited`, `case <id>'s bundle is anchored at n records, not the n' the set lists` |
| `ReportLimit` (`window_report.go:91`) | restated for a case set (§5) |

Every record a claim cites is a record of the profile's book, so the outer bundle is an ordinary
one-log book bundle: `verify --bundle` checks it as today, and the viewer resolves every citation
(no capsule-viewer or AAC change). The case records travel inside each `case_bundle`'s payload,
verified by `VerifyCaseSet` and listed on the page by the report module.

Not reused: the evidence request round trip itself (ask, respond, `book request --response`,
`report derive`). There each window is a holder answering a pack by derivation; here one holder
owns every case book on its own shelf and #712's evaluator reads the case records itself. A
case bundle carries the same proof (the records, at a signed checkpoint of their log) without a
compiled derivation, a pack registration or 2N request/response records.

## 3. Records

**`case_bundle`** (`case_bundle/v1`), one per case, in the profile's own book (`book/log.jsonl`
or its current window):

```json
{"record_version": "case_bundle/v1", "case": "<case id>",
 "log_id": "<profile log_id>/case/<case id>", "entries": 7, "root": "<hex>",
 "payloads": "none" | "selected", "bundle_digest": "sha256:<hex>"}
```

Its one payload is the case bundle: an Evidence Bundle v2 of the case book anchored at a
checkpoint of `entries`/`root` (signed by the shelf's key, which is the profile's), rooted at the
case's `subject_root` (seq 1) with `Include` = every record seq 1..`entries`, built with
`DisclosureRecordedElsewhere` (`bundle.go:85-94`) so the case book gains only the checkpoint.
Every record's Capsule and header travel; `payloads` says whether the records' payloads (the
conversation text, the imported rows) travel too (`selected`) or are withheld with their digests
(`none`, the default, §4). Two digests are kept apart, as `held_bundle` keeps them
(`held_bundle.go:25-29`): `bundle_digest` is the bundle's own digest (`VerifyBundle(...).Digest`),
and the record's payload commitment is the SHA-256 of the bytes held.

**`case_set`** (`case_set/v1`), one per seal:

```json
{"record_version": "case_set/v1", "base": "<profile log_id>",
 "selection": {"kind": "all" | "person"},
 "cases": [{"case": "<case id>", "log_id": "<base>/case/<case id>", "entries": 7,
            "root": "<hex>", "record": "<case_bundle record id>"}, ...]}
```

`cases` sorted by `log_id`, case ids unique; its links cite every listed `case_bundle` record.
`selection` is an object so a later kind needs no new version. Sherlock2 ruled that a person's
set must never carry the person's id in clear text
([answer](https://github.com/action-state-group/evidencebook/issues/1210#issuecomment-7329479669)),
and #1209 commits a case's person with a fresh nonce per record, so no single value names one
person across case books (that is the point: two copies cannot be linked without an opening). So
`{"kind": "person"}` is sealed with the person as the `case_set` record's own salted field
commitment, `field_commitments["counterparty_ref"]` (the same construction, `CommitAlgNonce256`,
`commitment.go:8-21`), opening held by the holder. At seal time the holder checks, with its
openings, that every listed case's opening is that person, and that every case book of that
person is listed; a reader without openings sees that the set and each case commit to a person
and takes their equality as the holder's word (the case lines say so).

## 4. Verbs

- `capsulectl book case set seal [--cases all|person=<id>] [--payloads none|selected] [--out FILE]`
  (new; beside #1209's `book case list`): lists every case book of the shelf, or those whose
  opening names `<id>` (`book case list --person`; a person's set is refused when any case's
  opening was removed by retention, since it could then not be shown complete), bundles each
  at a checkpoint covering it under the holder's key (the latest one when it does, else a new
  one), with the profile's conduct packs kept out as every disclosure keeps them, checks each case bundle by
  `VerifyCaseSet`'s per-case rules (§5), seals one `case_bundle` per case and the `case_set`, and
  prints the set's record id and each case's `{case, record}` for the evaluator. Before
  appending anything it prechecks size: the case bundles as they will sit inside the outer bundle
  (base64) must leave room under `MaxBundleBytes` (64 MiB since #1224, `request_limits.go`, which every
  reader's `VerifyBundle` enforces; it was `MaxReplyBytes`, 8 MiB, when this was written); over it, it refuses and names the size
  in MiB and the narrower set (`--cases person=<id>`, or `--payloads none` when `selected` was
  asked). This is a precheck only: the
  Result and the profile book's interval up to the bundle's anchor (`bundle.go:260-292`) are not
  known yet. The authoritative check is where the bytes exist: the book plugin's bundle path
  (`bookBundle`) refuses to write a bundle whose root cites a `case_set` when it is over
  `MaxBundleBytes`, naming its size, so no unverifiable bundle is ever written (its disclosure
  record is already sealed by then: the bundle is built, then measured). Measured on the
  tau2 airline results (evidencebook-skills `airline-data/`, gpt-4.1-mini, 200 simulations), the
  conversations alone are about 5.2 MB, so `selected` over all 200 does not fit one bundle; `none`
  carries Capsules and headers only. A repeat over an unchanged shelf finds the records it sealed
  (a `case_bundle` is reused only for the same `{log_id, entries, root, payloads}`, and only
  while it still carries its bundle, so neither a `--payloads` change nor retention ever lists a
  bundle a reader cannot open); a case book that grew gets a new
  `case_bundle` and the set a new `case_set`.
- `capsulectl book result build` (changed): a citation of a case book's own record (found in a
  case book, not in the profile's) is refused with the hint naming that case's `case_bundle`
  record to cite, every such record named at once (a Result built in one case book, `--case`,
  resolves in that book as #1209 has it). A Result that cites a `case_bundle` or `case_set` is
  checked by `VerifyCaseSet`'s set rules (`report.CheckCaseSet`) before anything is sealed, its
  plan run included, and the core gate (capsule-cli#473) runs over the
  profile book's records as today, which include the `case_bundle` and `case_set` records the
  claims cite: the cross-book citation passes through the one gate.
- `capsulectl book bundle` / the core's `bundle --disclose` rooted on the Result, unchanged:
  closure reaches every `case_bundle` and the `case_set`, payloads all.
- `capsulectl book report build --holder-checkpoint-key` and `book report coverage`: §5.

## 5. Reading it: `VerifyCaseSet`

`VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey})`, with the holder's checkpoint key obtained
independently (never read from the bundle, as `CoverageOptions` requires), checks from the outer
bundle alone:

- **The outer bundle** passes the one Result gate (capsule-cli#473) over the records it discloses, and `FullyVerified` (not only `VerifyBundle`, which refuses only a
  `fail`; `FullyVerified`, `bundle.go:724`), is anchored under the holder's key (case bundles
  copied into a bundle another key signs are not the holder's set) and rooted at its one Result,
  which cites exactly one `case_set`, and every `case_bundle` it cites is listed there. The
  citations are read from the document's shape, not through the record-dependent gate, so a
  Result with close or calibration claims is read too.
- **Each listed case**: its `case_bundle` record is carried with its payload; the payload's
  `VerifyBundle(...).Digest` is `bundle_digest`; the case bundle passes `FullyVerified`, is
  anchored under the key at exactly the listed `{log_id, entries, root}`, carries exactly seq
  1..`entries` with every record's header verified (checked before any record is read, so a
  stated tree never sets the work), and is rooted at seq 1, a `subject_root` of kind `case`,
  membership `log`, whose `subject_id` is the case; `log_id` is `<base>/case/<case>`; seq 2 is
  with `payloads: selected` no payload is missing, and with
  `payloads: none` nothing but headers travels: no payload, and no disclosed member but a
  wrapper record's header (an `own_capsule`'s `agent_input` is its text).
- **The set**: `selection.kind` is `all` or `person`; under `person` the `case_set` record and
  every listed case's root commit a `counterparty_ref` (a case naming no person cannot be in a
  person's set); case ids and log ids unique; every listed case is cited by at least one claim.
- **Imported**: what counts is the case's published Capsules, by capsulectl's own rule for a
  record that publishes one (`capsuleIDOf`, `booklog.go:53-62`): an `own_capsule` (the Capsule
  is the record itself and travels in `records[]`), a `published_capsule`, and a
  `backfilled_entry` that publishes one (its payloads commit it, or its statement's `capsule` is
  true; `backfilledCapsule`, `booklog.go:103-110`); a `backfilled_entry` of a disclosure digest
  publishes none. Every other record is the book's bookkeeping and is not counted: the
  `subject_root`, the `backfill_import` records, and the `index_root`
  records checkpoints write on a shelf with authenticated indexes (`subject.go:70-78`). Per case
  `backfill_only` is true when the case has at least one published Capsule and every one was
  imported: an `own_capsule` whose Capsule's `provenance_mode.mode` is `backfilled` (a Capsule member,
  read with payloads withheld too), a `published_capsule` whose wrapped Capsule, its first
  payload (`booklog.go:261-276`), says so and recomputes to its id (withheld, it cannot be read:
  a case holding a wrapper is sealed with `payloads: selected`, and the finding says so), or a `backfilled_entry`,
  whose own statement's `provenance_mode.mode` is `backfilled` (`booklog.go:421-446`). A
  published Capsule whose mode cannot be read is a finding, never skipped. The set's `backfill_only` is every case's. Each case line also
  counts `imported` (the published Capsules marked backfilled) and `own` (the others, "not marked as
  imported" on the page; the records alone do not tell a judgment from a conversation published
  live, so the page never calls them either, nor "the holder's own": every record of a case book is
  the holder's). The set's
  `source_backfill_only` is true when every case has at least one imported Capsule
  (evidencebook#1227). A Result whose `coverage_report` reads backfill-only by the viewer's rule
  (capsule-viewer `ts/src/core-strip.ts:528-555`) is a finding unless `source_backfill_only` holds,
  so a case with no imported record cannot stand behind it; one that does not read backfill-only
  is a finding only when every published Capsule of the set was imported (`backfill_only`). Beside
  the holder's own records the Imported stamp therefore stays, and the banner says (evidencebook#1227,
  worded for a reader who does not know "imported" by evidencebook#1274): "Every case holds records
  the holder marks as added later from older logs, not recorded as they happened. The K other
  published Capsules are not marked that way; this page does not check what they are." The case line
  reads "I marked as added later from older logs, O not marked that way" (no imported record: "none
  marked as added later from older logs"), and the limit adds "The 'added later' mark is the holder's own word;
  this page does not check it." With no other record the earlier sentence stays. The viewer's "backfilled
  after the fact" stamp sits with the banner, since a stamp alone above unmarked records would
  read as covering them (capsule-viewer#828).
- **Each case's day** (`CaseLine.FirstSource`, the earliest `source_time_span.earliest` of the
  case's import records): `report.CaseDays` maps each case_bundle record id the claims cite to
  that time's UTC day, a case with no timed row left out; `Build` puts it in `Page.CaseDays` and hands it to the viewer as the page setting `caseDays`
  (`emitter.OfflineOptions.CaseDays`, capsule-viewer#828), which draws each conversation under its
  case's day. No sealed field carries it.

Each failure is a named finding; a set with any finding never passes. The limit, stated beside it
on every page: *Each case is the holder's signed snapshot of its book at the tree listed: it does
not show that the holder never signed another tree for the same case, nor that this is the
case's latest state. The records' field values are the holder's word. The set lists the case books
the shelf held when it was sealed; no proof shows that none was left out.* (the equivocation
limit #689 states for an unwitnessed chain, `docs/design/689-window-books.md:165-170`).

Readers:
- `report` module: `View.CaseSet{HolderCheckpointKey}`, beside `View.Coverage` and exclusive with
  it. `report.Build` refuses a Result that cites a `case_set` or `case_bundle` without it ("a
  report over case books needs the holder's checkpoint key"), and a book-form Result citing a
  record whose header the bundle withholds (it could be one), refuses it on any other Result, and
  with it runs `VerifyCaseSet`: the viewer's case-set notice (`emitter.Notices`, after the
  report) states the case count, each case's line and the limit, or no
  page is written and every finding is named. When any case was sealed with `payloads: none`, the
  banner and that case's line say that the conversation text the cases were judged on is not in
  this copy, naming how many cases when only some withhold it (Sherlock2's condition on the headers-only default, rule R13, same answer as above).
  Sherlock2 asked for that statement on the judged rows themselves: the claim rows are drawn by
  capsule-viewer's runtime from the Result, so a per-row note is a capsule-viewer change, named to
  the coordinator for its own lane; this item puts it in the banner and the case lines.
- capsulectl: `book report build --holder-checkpoint-key` sets `View.CaseSet` when the root cites
  a `case_set` and `View.Coverage` when it cites a `window_chain`; `book report coverage` prints
  the case lines.
- capsule-viewer: no change needed to read the bundle; every citation is a record of the outer bundle (AAC
  `ts/src/result-root.ts:1938-1951` resolves them) and the Imported stamp reads the Result's
  `coverage_report` as today. A headless-Chrome page test (as capsulectl's deal page tests run)
  checks the drawn `data-imported` line on a real built bundle.
- A third-party verifier runs `capsulectl book report coverage --bundle --holder-checkpoint-key`
  (no profile needed), which prints the set's selection, the period the set states beside it
  (`period`, the object `case set seal --from/--to` prints: `from` and `to`, UTC days, both
  included; no `period` field for a set sealed without one, or when the stated period cannot be
  read, which is then a finding; evidencebook#1268), each case's line, `backfill_only`,
  whether the text is withheld, and every finding.

Owner: the `report` module (`report/caseset.go`): the record types, their statements and
`VerifyCaseSet`, which `report.Build` and capsulectl-book both call. It needs nothing new from
the root package (it reads bundles with `evidencebook.VerifyBundle`), so the root's graph and its
Rust and Python ports are unchanged; the seal verb and the `result build` check are
capsulectl-book's.

## 6. Doors

- New record types `case_bundle` (`case_bundle/v1`) and `case_set` (`case_set/v1`); a bundle as
  a record payload (precedent: `held_bundle`). What the outer bundle discloses of each case is at
  most what a one-case bundle (`--case ID`, #1209) discloses: Capsules and headers by default,
  payloads only with `--payloads selected`. Sherlock2: engineering's, inside the neutrality
  boundary, nothing for Steven; a person selection only as a commitment, never clear text; the
  headers-only default fine if the page says the text is not in the copy ([answer](https://github.com/action-state-group/evidencebook/issues/1210#issuecomment-7329479669)).
- No AAC wire change, no Result member, no capsule-cli or capsule-viewer change.

## 7. PRs and later

If the size limit keeps biting, the How to look at (Sherlock2, same answer) is carrying each case
bundle once by digest rather than nested inside the outer bundle; not in this item.



`report` is a nested module that capsulectl pins by commit, so capsulectl uses a `report` change
only after it merges (as #1203 then #1207): (1) `report`: the records, `VerifyCaseSet`,
`View.CaseSet` and their tests; (2) capsulectl: the seal verb, the `result build` check, the
report flags and the page test, pinning (1), stacked on #1209's PR.

## 8. Tests

- report: three case books on a default shelf (authenticated indexes on, real checkpoints) with
  the full import structure (`subject_root` with and without a person, `backfill_import`, imported Capsules,
  conversation Capsule), sealed into a set from real built bundles; `VerifyCaseSet`
  passes; each mutation is its named finding: an uncited case; a `case_bundle` cited outside the
  set; a Result citing case bundles but no `case_set`; a payload swapped for another case's; a
  `bundle_digest` that is the byte digest; a bundle anchored at another tree, truncated before
  `entries`, or under another key; a withheld header; a root that is not the case's
  `subject_root`; a duplicate case id; an unknown selection kind; a person set without a
  commitment, or listing a case with no person; a missing payload under `selected`; a carried payload under `none`; a `coverage_report` backfill-only reading the records
  contradict; a case whose Capsules are `backfilled_entry` records (one publishing a Capsule,
  one a disclosure digest). `View.CaseSet` and `View.Coverage` each refused on the other's Result.
- capsulectl: `case set seal`, `--cases person=<id>` (only that person's cases, the set's own
  commitment opening to `<id>`, a person with no case refused), `--payloads`; the seal precheck refusing before
  anything is appended; a set that passes the precheck whose final bundle is over
  `MaxBundleBytes` refused by the bundle path with its size; repeat reuses, and `selected` then
  `none` (and back) on one snapshot seals a new `case_bundle` each; a grown case gets a
  new `case_bundle`; `result build` refuses a raw case-record citation with the hint, an uncited
  case and a missing set; the bundle passes `verify --bundle`.
- Page (headless Chrome): a Result over tau2-shaped case books (imported records only) draws the
  Imported line (`data-imported`); a case holding only records not marked as imported is refused beside a
  backfill-only `coverage_report`, while a case holding imported records beside other published
  records passes and the banner says what is not marked (evidencebook#1227).
- Existing one-book `result build`, `report build` and window reports unchanged.
