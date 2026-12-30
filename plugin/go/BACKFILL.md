# backfill: an agent host's own records, imported after the fact

Moved here from capsule-cli `docs/BACKFILL.md` with the plugin (capsule-cli#326);
`capsulectl backfill` below is the old name of `capsulectl book backfill`, kept
until that alias is removed.

`capsulectl backfill` reads what an agent host already wrote to its own store
(its tool calls, sub-tasks and spend approvals) and commits it to the
profile's evidence book. The agent does not have to call anything. It is the
**effects leg** of a trail, and only that:

| The backfill shows | It does not show |
|---|---|
| that the host recorded an action, and the status the host gave it | the amount charged: an approved ceiling is the approval limit the host stored, not the charge |
| when the host says it happened (`source_asserted_at`), and when we imported it (`imported_at`) | whether the user approved it |
| which rows each source held past the last pass, in cursor order | anything the host did not write, or expired before a pass read it |

Every backfilled Capsule's payload says this in its `scope` block, and its
`recorded` line says what the host recorded in the host's own terms, for
example *"The host recorded: spend approval, on www.stickers.example, approved
ceiling 11.00 USD (a limit, not the charge), status closed."* Render it as
that. Anything that renders it as a receipt for a payment is a defect. For
authority, pair it with the conversation's own records; for the amount, with
the merchant's own signed email.

```sh
capsulectl --profile NAME backfill run --source rows.jsonl [--promote-around 30m] [--expect-every 5m]
capsulectl --profile NAME backfill status
```

The profile must be a `jsonl` profile with an initialized book (`store init`).

## The structural limit: detectability of absence, not prevention

This importer is run by the agent it audits. The agent cannot rewrite the
host's store, but it can fail to run the importer or narrow its query. What
this provides is **detectability of absence** (an append-only book, witnessed
checkpoints, and an import record naming the window and every gap), **not
prevention**. Every import record carries that sentence in its `limits` field.

What is tamper-evident is **the book, against ourselves and the agent**,
once a pass is checkpointed: cut and witness a checkpoint after each pass
(`capsulectl checkpoint create`, then the profile's witness). A checkpoint a
third party already holds is what stops the book's history being rewritten
before anyone looks.

**The host's store is not covered.** There is no baseline of it before the
first pass, it is read-only to the importer, and rows the host reaps are
gone. The backfill records what the store held when each pass read it; it
says nothing about the store at any other time.

## A watermark poll, by monotonic cursor

Hosts commonly offer no push: only a bounded query. So each pass is a
watermark poll. The reader selects, per source, the rows whose **cursor** is
past the highest cursor already digested (`backfill status` prints them as
`cursors`). The cursor is the source's monotonic id (a sequence or bigint
key), **never a timestamp**: a `created_at` watermark skips a row that commits
late with an older time, silently, because it is below the watermark.

A new row at or below a cursor an earlier pass already passed is digested
like any other and listed under `anomalies` (it arrived late, or an earlier
query missed it), and the pass exits 3. It is never skipped silently.

## Tiers: capture broadly, disclose narrowly

The host's rows are perishable, so what a pass does not commit may be gone by
the time it matters, and which rows matter is often known only in hindsight.
So a pass commits everything cheaply and retains only some of it:

- **Tier A, every new row, by digest.** The import record lists each row's
  `source`, `cursor`, `id`, `at` and digest. No other field is copied. This
  pins what each source held, in order.
- **Tier B, allow-listed fields of rows near a consequential signal.** A row
  the reader marked with a signal (`spend_request`, `handoff`,
  `payment_navigation`, `approval_ref`), and every row within
  `--promote-around` (default 30m) of one, becomes an ordinary Capsule in
  provenance mode `backfilled` (AAC -05, "Provenance mode and backfilled
  records") whose payload retains the allow-listed fields.
- **Tier C, raw rows, is never taken here.** Each row carries `raw_digest`,
  the reader's SHA-256 of the whole row as stored, so a raw copy kept where
  raw belongs (an open deal's own store, under its rules) can be checked
  against the Tier A commitment.

Disclosure is the existing bundle verbs, unchanged: `capsulectl bundle`,
`disclose` and `permalink` with `--root` a Tier B Capsule, `--payloads
all|selected` and `--suppress agent_input`. A Tier A row has no retained
original, so it can only ever be disclosed as withheld, which is why Tier B
exists.

## Retrospective promotion: hindsight may reveal, never rewrite

A pass may also be given rows it already digested: the reader re-reads a
stretch before the watermark so that a new signal can promote the rows just
before it, while the host still has them. A re-read row is promoted to Tier B
only when its digest equals the one Tier A committed for it
(`retrospective: true`, `pinned_by` naming the pass that digested it). A
re-read row whose digest differs (the host changed or replaced it after it
was digested) is **refused**: it is listed under `refused` with both digests
and the pass exits 3. A row's later state is never presented as the state
Tier A saw.

A host column that legitimately changes (a status that moves from pending to
closed) changes the digest, so a reader should select such a row's
consequential state once it has settled, or accept that the later state is
reported as refused against the earlier digest.

## Retention sets the cadence

A watermark poll heals across downtime **only while the source still holds
the rows**. Hosts expire transient rows, so **downtime longer than the host's
retention window is permanent loss**, and the rows that went are not there
to be listed. What a pass can do is notice: the reader reports each source's
**horizon** (the oldest cursor it still holds), and when the horizon has moved
past the last watermark, the cursors in between are declared as a gap:
expired before any pass read them, or ids the host never used (the two cannot
be told apart from here).

So the schedule is not a matter of taste: run passes at a period well inside
the measured retention window, every few minutes rather than seconds against
a bounded query interface. Until that window is measured, the schedule is a
guess, and the import record's `horizons` are the evidence to measure it from.

## Input: backfill-source-record/v0

A JSONL file (or stdin with `--source -`), one object per line, blank lines
ignored, unknown fields refused. A reader for a host writes it from the
host's own tables; capsulectl has no host-specific code. Any bad line refuses
the whole file, naming the line and the field, never the value. Nothing is
committed from a refused file, and the next pass starts from the same place.

The fields it shares with `deal audit-host`'s deal-execution-record/v0
(`id`, `at`, `task`, `parent_task`, `tool`, `merchant_domain`, `currency`,
`status`) have the same names and identifier rules, so one reader can write
both formats from the same row. Two differ on purpose. `status` here is the
host's own value (for example `closed`), not that format's
`succeeded`/`failed`/`unknown`. And an approval limit is
`approved_ceiling_minor`: there is no `amount_minor` here, so a ceiling can
never be read as a charged amount.

`kind: "row"`:

| Field | Required | Meaning |
|---|---|---|
| `source` | yes | Which of the host's record streams this row is from (lowercase token). |
| `cursor` | yes | The row's monotonic id in that source (non-negative integer). Never a timestamp. |
| `id` | yes | The host's id for the row (identifier). |
| `at` | yes | When the host says it happened, RFC 3339. Becomes `source_asserted_at`. |
| `record_kind` | yes | `tool_call`, `subtask` or `spend_approval`. |
| `raw_digest` | yes | SHA-256 (64 lowercase hex) of the whole row as stored, every column. |
| `task`, `parent_task`, `tool_call_id` | no | The task that ran it, the task that started that one, the call that started it (identifiers). |
| `tool` | for `tool_call` | The host's tool name. |
| `merchant_domain` | no | The site, as a lowercase host name. |
| `line_items` | no | Up to 50 product names, 120 characters each. |
| `status` | no | The host's status for the row (lowercase token). |
| `approved_ceiling_minor`, `currency` | no, `spend_approval` only | The approval limit the host stored, in minor units, and its 3-letter code. Never the charge. |
| `signals` | no | Consequential signals the row carries: `spend_request`, `handoff`, `payment_navigation`, `approval_ref`. |

`kind: "horizon"`, one per source read: `source`, `cursor` (the oldest cursor
the source still holds), `at` (that row's time) and `limited` (true when the
reader's query hit its row limit, so more rows wait for the next pass).

`kind: "gap"`, for a source the reader could not read: `source` and `reason`
(a short plain sentence).

**Allow-list at read time.** A reader selects only ids, cursors, tool names,
times, merchant origin, line-item names, status and the ceiling, and never
message text or form values; there is no field for either. As a second line
of defence, an identifier shaped like an email address or card number, and a
line item or reason shaped like an email address, phone number or card
number, refuses the file.

## The pass and its import record

Each pass, whatever it found, commits one `backfill_import` record to the
book:

- `import_batch`, `imported_at`, `first_pass`, `previous_pass`;
- `window`: per source, `after` (the watermark before this pass) and
  `through` (the highest cursor digested now); `source_time_span`, the
  earliest and latest `at` among the new rows;
- `horizons`: per source, the oldest row still held when read;
- `tier_a`, `retained` (Tier B Capsules, with `pinned_by` and
  `retrospective`), `refused`, `anomalies`, `reread_verified`,
  `already_retained`, `rows_read`, and `newly_recorded` (the number of
  entries in `tier_a`, so it can be disclosed without them);
- `gaps`, always present: cursors the horizon passed before a pass read them,
  and every source the reader declared unread;
- `late`, when `--expect-every` is given and the pass ran more than twice that
  long after the previous one (the scheduler was gone);
- `notes` (for example a reader that hit its row limit), `scope`, `limits`
  and `cannot_see`, printed every time.

Re-running a pass over rows already read commits no second Capsule: the
importer reads the source digests from the Capsules in the book (not from
import records), so a pass interrupted before its import record is still
recognised.

The exit code is 0 for a clean pass, and 3 when the committed import record
declares a gap, a refused row or an anomaly, so a scheduler can tell the user.

## One book per source case: `--case-books`

A source whose rows belong to separate cases, such as support tickets, can
place each case in its own book (evidencebook#1209,
[docs/design/1209-case-books.md](../../docs/design/1209-case-books.md)). The
file then declares each case once, and every row names its case:

`kind: "case"`: `case` (the case id: lowercase letters, digits and
`. _ : -`, no `/`; for tau2 the conversation's ActionID) and exactly one of
`person` (the source's own id for the person the case is about, up to 128
letters, digits and `. _ : @ + -`) and `no_person` (a short plain sentence on
why the source names none). No other field.

The case id is in clear in every copy of the case's book (its log id and its
first record), while the person is only ever committed: a case id must not
be or carry the person's id, and a case line whose `case` contains its
`person` (ignoring case) is refused.

The `case` line is not yet in AAC text, and may change before it is
specified (evidencebook#1212).

A row may then carry `case`, naming a declared case. A file with case lines
or a row naming a case needs `--case-books`, and `--case-books` needs such a
file: every row names a declared case, and a case is declared once per file.
A file without either is read exactly as before.

A case book is created by a `backfill run --case-books` pass that brings the
case a row, or by `book case publish --case ID --person ID` (below).

`backfill run --case-books` writes nothing to the profile's own book. The
cases live on the profile's case shelf, `book/cases.db`, an ordinary shelf
beside its store:

- each case's book, log id `<log_id>/case/<case id>`, begins with a
  `subject_root` of kind `case` naming the case id. When the source names the
  person, that root commits it as the field `counterparty_ref`: the record
  carries a salted commitment, and the id itself stays in this holder's
  artifact store, so a copy for anyone else carries only the commitment, and
  a purge of the opening by the book's retention (`Book.SetRetention` in the
  evidencebook library; capsulectl-book has no verb for it yet) leaves the
  log unchanged. The person is fixed
  once written: a later pass naming another person, or none, for the case
  is refused;
- each case's book holds its own `backfill_import` record per pass that
  brings it something new (its rows' `tier_a`, its `window`, the gaps
  declared for its sources, a note saying whether the source names its
  person), and its own Tier B Capsules;
- the shelf's pass book, `<log_id>/case-import`, holds each pass's
  source-wide `backfill_import` record: every row's `tier_a`, the watermark,
  the horizons and their gaps, and a note per case naming its book and import
  record. The watermark is read from it alone, so a late row or a horizon
  gap is seen whichever case it belongs to. It is written last: a pass
  interrupted before it is read again in full, and a case whose book already
  pins its rows gets no second import record.

A row belongs to the first case that digested it: a later pass placing it
in another case refuses it. Every record is plain `backfill-import/v0`.

`book case list [--person ID]` lists the case books, or those whose source
names that person, from this holder's own openings. `--case ID` makes every
verb that acts on one book (`result build`, `report build --seal`, `report check`, `close`,
`backfill status`, the core's `bundle` and `disclose`, and the rest) act on
that case's book; `book case publish --case ID --request FILE` seals a
Capsule into it and `book case checkpoint --case ID [--publish]` checkpoints
it (each case keeps its own witness state). `backfill status --case-books`
reads the pass book. A Result over one case book is a Result over that
ticket; one Result over many case books is evidencebook#1210.

`book result build` and `book report derive` over a case book refuse a Result
whose `coverage_report` reads backfill-only (the page's Imported line) while
the book holds no record whose Capsule is marked `backfilled`; records not
marked so may sit beside imported ones.

### `book case publish --person`: a case book with no source rows

`book case publish --case ID --person ID --request FILE` creates the case's
book when the profile has none for `--case`, with the same first record as
backfill (the `subject_root`, committing the person) and then the Capsule.
`--person` is the source's own id for the person, never inferred or made up,
under the same rules as a case line. A case whose source names no person is
created only by backfill, whose import records say why.

- Without `--person`, a missing case book is refused and nothing is written.
- On an existing case book `--person` is optional; when given it must be the
  person that book commits. The person is fixed once written, so a later
  pass naming another person, or none, is refused too.
- The book begins at the book's clock, not at a stated time: a later pass,
  `--place-at-stated-time` included, commits into it at the book's clock.
- While no pass has brought it a source row, `book case set seal --from/--to`
  refuses a set that holds it; seal without `--from`/`--to`.
- A request whose provenance_mode is `backfilled` is refused unless its
  `import_batch` and `imported_at` are those of an import record of the case
  book that imported rows, with or without `--backfilled`; the refusal names
  the batch. That ties the claim to a batch, not to a row of it: it does not
  show this record was in the batch. Without `--backfilled` the record is
  committed at the real time.
- `--backfilled` (below) never creates a book.

### A case's records are committed at the case's stated time (`--place-at-stated-time`)

A backfilled ticket is closed by the day it happened. With
`backfill run --case-books --place-at-stated-time`, each case's records (its
root, its import record, the Capsules the pass retains) are committed at the
case's stated time: the latest `at` of the case's rows in the pass
(evidencebook#1325,
[docs/design/1325-placed-case-records.md](../../docs/design/1325-placed-case-records.md)).
Then `book close --case ID --period day --date YYYY-MM-DD --counterparty ID` of
that past day covers them; a day that has not ended is still refused. Without
the flag, `--case-books` commits everything at the time of the run, as before.

**The flag is for demo and tau2 case books until capsule-cli refuses on the Capsule's time marker (evidencebook#1330).** The marker
is in the record header, which a withheld bundle does not show without
disclosing the record's statement. The sealer now also copies it onto the
Capsule (member `evidence_time_marker`, evidencebook#1330), which a withheld
bundle always shows, but the limit stays until capsule-cli's countersign
refusal on that member is merged and proven on the fixtures in
`testdata/time-marker` (Sherlock2, #1325). Placement is reachable only on the case
shelf, from this flag and, on a case book it placed, `book case publish
--backfilled`; no other verb, profile or store sets a past time. Do not place
other sources before that refusal lands.

A time stated by the host is its own claim, so it never reads as the time
anything was observed or committed:

- each such record carries the header member `placement`
  (`clock: "stated"`, `time_rung: "self_attested"`, and `actual_commit_at`,
  the time the book really committed it), inside the record's digest. The
  import record repeats the stated time as `time_placement`;
- the Close is committed at the real time, like checkpoints and a live
  `book case publish`, and its header says how many records of its window are
  placed (`placed_records`);
- a placed record never follows a live one, and times in a case book never
  move backwards: a pass whose case states an earlier time than the book's last
  record, a case whose rows span more than one UTC day, and a stated time that is not in
  the past are refused before anything is written;
- the case shelf's live commits keep the wall clock and still refuse
  `SOURCE_DATE_EPOCH`; only this path sets a past time.

`book case publish --case ID --request FILE --backfilled` appends a Capsule
to a placed case book at the case's current time, in a separate invocation:
only for a request that is `backfilled`, `self_attested`, and names an import
batch the case book holds that imported rows, and never at a time the request
names. Without
`--backfilled` a request's own provenance never changes the time: the record is
committed at the real time. A case book begun before this existed keeps taking
its records at the real time, unmarked. Once a Close or a live record is the book's last
record, `--backfilled` refuses (publish before closing the day).

## Every backfilled Capsule

An `fyi` Capsule (it disposes nothing, so it carries no approver) with
`action_id` `<source>/<id>`, `developer` `capsulectl-backfill`, and:

```json
"provenance_mode": {
  "mode": "backfilled",
  "source_ref": {"type": "x-external-ledger-entry", "digest_alg": "SHA-256", "digest": "<Tier A digest>"},
  "source_asserted_at": "<the host's at>",
  "imported_at": "<this pass>",
  "import_batch": "<this pass>",
  "time_rung": "self_attested"
}
```

The digest is SHA-256 over the JCS form of the payload's `host_record`, so
whoever holds the payload can recompute it. `time_rung` is always
`self_attested`: nothing independent corroborates the host's time, and a
`witnessed` claim without a reference citing `corroborates_source_time` is
refused when sealing and fails Class 1 verification as
`provenance_time_rung_overclaim`.

## Run it on a schedule, not as a daemon

An agent host may replace its machine while keeping the home directory.
Run each pass from cron (or the host's scheduler), with the period as
configuration, and re-establish the schedule from something that survives a
replacement (a login hook in the home directory). That a schedule survives a
replacement is an assumption to check on each host; when it does not, the
missed passes show as a `late` pass and, past retention, as horizon gaps,
rather than as silence. An importer with silent gaps is an alibi that happens
to be empty.
