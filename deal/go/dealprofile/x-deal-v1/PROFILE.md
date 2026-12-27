# x-deal-v1: the deal record profile

**Status: draft, v1. Not registered. The default for new deals** from capsulectl-deal capsulectl/v0.1.0-rc50
(evidencebook#626). This profile ships with EvidenceBook beside x-deal-v0
(`dealprofile/x-deal-v0/`), which is frozen and stays readable and verifiable. It is the record format
of the evidence layer's deal (evidencebook#461 step 5). The design note
[docs/design/461-deal-profile.md](../../docs/design/461-deal-profile.md) holds the reasons and the
sources for each rule below; this document states the rules a record must meet. Sections of that
note are cited as "design note §N".

Files in this directory:

| File | What it is |
|---|---|
| `PROFILE.md` | This document. |
| `x-deal-v1.schema.json` | JSON Schema (Draft 2020-12) for one record: the block and each v1 body. The journal and journey overlays keep v0's bodies, which `x-deal-v0/x-deal-v0.schema.json` defines. |
| `fixtures/` | The deal of the integrated design's Appendix A, record by record, and one negative for each record check (section 9). Its README says how they are built. |
| `check_profile.py` | The reference checker in Python (section 9). Stdlib only, with `jsonschema` for the schema stage. |

The Go package is `dealprofile/xdealv1`. The key words MUST, MUST NOT, SHOULD and MAY are used as
in BCP 14 (RFC 2119, RFC 8174).

## 1. What a deal record is

A record is a JSON object with a profile block named `x-deal-v1` and a `body`, and, on a payer
`settle` record of a payment only, an OPTIONAL top-level `counterparty_class` (section 4, `settle`).

```json
{"x-deal-v1": {"profile": "x-deal-v1", "canonicalization": "jcs", "deal_id": "deal-…",
               "record_type": "settle", "at": "2026-11-01T10:15:00Z", "seq": 2, …},
 "body": {"leg": "payer", "statements": [{"row": "paid_as_agreed", "value": "met"}], …}}
```

Records are closed: a member the schema does not name fails the schema. Numbers are integers;
a number written with a fraction or an exponent is refused before the schema. Text is read as
written: invalid UTF-8, an escaped surrogate outside a pair and an object member given twice are
refused, since a decoder would read them otherwise than the digest covers. An OPTIONAL member is
absent rather than holding its type's zero value (`false`, `0`, `""`): a row's `recomputed` is
present only as `true`. A text that names one record two ways would give it two digests.

**Versions** (design note §2.3). A record carries exactly one top-level member whose name matches
`^x-deal-v[0-9]+$`, and its block's `profile` equals that name. A typed v0 record (one whose
top-level `type` is a typed record or contract type of x-deal-v0 §9) carries no block and is v0.
`dealprofile.Version` returns the version of a record and refuses one with two blocks, with a
block and a typed `type`, or with neither. A reader that does not know a version refuses the
record as unknown, never as invalid, and never reads it as another version.

A book has the version of its first record, and a record of another version in it is invalid. A
deal has one version on both sides: the offer's. A v0 half and a v1 half are never one deal.

**Keys and fingerprints.** v1 uses v0's key derivations, fingerprints and commitments
(`dealprofile.DealKey`, `ProfileKey`, `Fingerprint`, `CommitText`) unchanged. Their labels
(`x-deal-v0/deal-key`, `x-deal-v0/profile-key`, `x-deal-v0/fp`) are frozen domain-separation
labels, not the version of the record that uses them, so every fingerprint keeps its value.

## 2. The block

| Member | Req | Meaning |
|---|---|---|
| `profile` | REQUIRED | `"x-deal-v1"` |
| `canonicalization` | REQUIRED | `"jcs"`. Any other value fails closed. |
| `deal_id` | section 3 | `^deal-[0-9a-f]{16,64}$`, random and opaque, made by the offerer. |
| `record_type` | REQUIRED | one of the types of section 4. |
| `at` | REQUIRED | the author's own seal time, RFC 3339 UTC to the second with `Z`. It is the author's word, never a record time. |
| `seq` | REQUIRED in a book | the record's position in its book, from 1, with no gaps. |
| `prev` | REQUIRED iff `seq` > 1 | digest ref of the book's record at `seq - 1`. |
| `agreement_ref` | REQUIRED iff in a deal book and `seq` > 1 | digest ref of the book's agreement. |
| `seen` | REQUIRED in a deal book | the record id of the last record its author held from the other side, or `null` (section 6). |
| `refs` | per type | typed citations of earlier records, as v0's rel refs. Only journal records that are not sent carry them (a `verdict`'s `checks`, an `approval`'s `approves`, a later `intent`'s `replaces`, section 5); a deal-book record and a record sent whole carry none (section 5, "A journal record whose digest leaves the holder"). |
| `marks` | OPTIONAL | the named records (the `named` of the rows) this record is, such as `["paid"]`. |
| `counterparty` | OPTIONAL | v0's fingerprint block. |
| `producer`, `commit_alg` | OPTIONAL | as v0. |

Every time a record carries, in its block or its body, MUST name an instant that exists: a time
the pattern admits but the calendar does not (`2026-11-31T15:00:00Z`) is refused.

**Digest.** The record digest is `lowercase_hex(SHA-256(JCS(record)))` over the whole record,
with no normalization. A digest ref is `{"type": "deal-record", "digest_alg": "SHA-256",
"digest": "<64 hex>"}`. `prev`, `agreement_ref`, `refs` and an agreement's `offer` cite record
digests.

**Record id.** The record id is the Capsule id of the sealed book record. It names a record in
`seen` and in a ruling's `read`. It is not the record digest.

## 3. Where `deal_id` is present

- REQUIRED on every deal-book record, on `ruling`, and on the journal records that serve one deal:
  `propose`, `agree` of every kind, the journal overlay's `check` and `verdict`, an `approval`
  that answers a verdict, an `ask` or `answer` between the two parties of a deal, and a journey
  record sealed after its offer exists; and `disclosure_yes` (section 10, the dispute copy, proposed).
- ABSENT on the journal records that predate or span deals: an `approval` whose choice is
  `confirm_limits`, `intent` (but for a later one made for one deal, section 5), `admit`, an `ask` or `answer` of an admission, `sale`, `thread`,
  `thread_opened`, `sale_unpost`, `counterparty_profile`, `disclosure`, and a journey record
  sealed before any offer.
- An `approval_notice` serves one deal and carries its `deal_id`.

A journey record (`message`, `sent_message`, `claim`, `evidence`, `detail_change`, `agent_move`) and a journal
`ask` or `answer` cannot show on their own which case they are: the sealer knows whether the
offer exists and whether the ask is of an admission. `xdealv1.CheckSealed` takes that context
(`SealContext`) and applies the rule; `xdealv1.Check` admits either.

## 4. The record types, and where each is sealed

| Type | What it records | Where sealed |
|---|---|---|
| `propose` | an offer or a counter-offer | the offerer's journal; sent whole (section 7) |
| `sent_message` | a message sent to the other side, signed by its sender (read now, written from a later release) | the sender's journal; sent whole (section 7) |
| `approval_notice` | the buyer's statement to the seller about the person's approval of one payment (written by `deal settle --sent --out`) | the buyer's journal; sent whole (section 7) |
| `agree` | `kind` `agreement`; `decline`; `cancellation` | an agreement opens a deal book at `seq` 1; a decline or cancellation is in the journal and sent whole |
| `perform` | a delivery or other act; a remedy that is not a payment | deal book |
| `settle` | a payment leg: payment, payment received, refund or another remedy that is a payment | deal book |
| `statement` | statements with no act; the record that names an arrived cancellation, ruling, challenge decision or dispute | deal book |
| `dispute` | `kind` `dispute`, `withdrawal` or `challenge` | deal book |
| `ruling` | the adjudicator's ruling | the adjudicator's case book (no `seen`, no `agreement_ref`) |
| `challenge_decision` | the adjudicator's decision on one challenge | the adjudicator's case book (no `seen`, no `agreement_ref`) |
| `ask`, `answer` | an evidence request and its outcome, wrapping the library's documents | the journal, or the deal book when between the two parties (it then has a `seq`) |
| `admit` | an admission decision | journal |

**The journal overlay**, sealed in the journal only and never sent, with v0's bodies: `intent`
(v0's body plus, on a buyer's intent, `seller`), `check` (v0's body plus `payment_ref`, the reference a payment will be made under), `verdict`
(the answer to one check, with exactly one `checks` ref) and `approval` (its `approves` ref names
the verdict, or on `confirm_limits` the intent).

**The deal-book overlay**: `rules_verdict`, with v0's body, sealed in the party's own deal book
once the holder computes the deal settled, at most one per deal.

**The journey overlay**, with v0's bodies, sealed in the journal only: `message`, `claim`,
`evidence`, `detail_change`, `agent_move`, `disclosure`, `sale`, `thread`, `thread_opened`,
`sale_unpost`, `counterparty_profile`. A reader that does not know an overlay type keeps the
record and ignores it. Overlay records are no input to the deal's start, its statements, its row
status or a card.

v0's `baseline`, `action`, `close`, `outcome`, `outcome_note`, `sale_cut` and `sale_close` have no
v1 counterpart: a v1 book opens with its agreement, an act is a `perform` or `settle`, and a deal
is settled by computation, with no close.

**Placement rules.** A record in a deal book or a case book carries `seq`, and `prev` exactly when
`seq` > 1. A deal-book record carries `seen`, and `agreement_ref` exactly when `seq` > 1. A deal
book opens with its agreement, and an agreement is only ever at `seq` 1. A journal record carries
no `seq`, `prev`, `agreement_ref` or `seen`, so a record sent whole shows no place in the journal.
A decline or cancellation also carries no `refs`, `marks` or `counterparty`, and neither does an
`approval_notice` or a `sent_message`, which carries `deal_id` only once its offer exists. The
approval, the check and the request a notice is about stay private.

**On a shelf whose journal is split by window** (evidencebook#797, `deal init --window`): the
journal is one book per time window, chained as `docs/design/689-window-books.md` §5 gives, and a
deal book stays one book for the whole deal, placed in the window its agreement is sealed in: the
holder seals a `window_place` record naming the book in that window's journal as the agreement is
appended, and the window's close lists the deal with its book's tree then. Nothing in a record
changes: a deal's records carry the same members whichever window holds them.

**The case book.** The adjudicator seals its rulings of a deal, and its decisions on challenges to
them, in one case book per deal and
adjudicator, whose log id both parties compute (`xdealv1.CaseLogID`): `case/` followed by the
first 16 bytes, lowercase hex, of SHA-256 over three UTF-8 strings, each followed by one zero byte:
`x-deal-v1/case-log`, the record digest of the offer the deal's agreements cite (64 lowercase hex
characters, as the records write it) and the adjudicator's key id (as the agreement writes it).
For the offer digest of 64 `a` and the key id of 64 `1` it is `case/fe02461334fc17ef81a8494d07d28608`.
The id holds no deal id, and an offer is of one deal only. A holder MUST refuse a ruling on any
other log, so a ruling counts only from that log, and a second, different ruling at the same place
is a fork of it, which the status reads (`conflicting_final_rulings`, design note 461's row table).
The agreement names the adjudicator by one key, so the adjudicator checkpoints its case books with
that key: a stamp proof of a case book binds to it (`xdealv1.ReceiveProfile.ProofSender`), and a
forked case book makes no checkpoint claim. A case book stays bound to the key its agreements name;
a new key is a new adjudicator for new agreements, and this revision defines no key rotation within
a case. A stamp proof shows that a ruling exists in the adjudicator's log at the stamp time. It does
not show that the adjudicator issued no other ruling: only that no ruling on another log counts, and
that two different rulings at one place show as a fork. A party's entry of a ruling is shown by that
party's statement naming it and that statement's checkpoint (§5), not by the adjudicator. An
adjudicator that holds a deal's case book admits the parties' deal-book records, so it MAY check
that entry itself.

## 5. The bodies

The schema gives every member. The rules the schema cannot express are these.

A **statement item** is `{"row", "value", "remedy"?}`; `value` is `met`, `not_met` or
`cannot_tell`; `remedy` is set only on a statement that chooses a remedy.

**`propose`.** `role` (the offerer's), `to` (the key the offer is addressed to, or `null` for a
counterparty with no layer), `counter_to`, `terms`, `pack_digest`, `pack_url`, `stated_at`,
`agree_by`, `terms_rows`, `adjudicator` (or `null`), `forums`, `witnesses`, `ask`, `profiles`,
`listing_digest`, and the OPTIONAL `conversation`, `messages`, `replaces` and `sharing` (below).

- `terms_rows` holds `rows` and `named`. A row id is given once. A row MAY carry `kind`, one of
  `delivery`, `condition`, `warranty`, `payment`, `other` or `sharing` (below): what the row is about (AAC
  standard-history-v0 §15.1). It is part of the row, so the rows digest covers it and the
  agreement fixes it; a row without it reads as `not_stated`, which a card counts. A date is an instant (`at`) or
  hangs on a named record (`after`, with `seconds`), and a named record a row hangs on MUST be in
  `named`.
- A row of kind `delivery` MAY state in `owed`: `line` (which line of the order), `quantity`, an
  integer from 1, with its `unit` (`each`, `badge`, `g`), and `destination_class` with
  `destination_ref`. `line`, `unit` and both destination members match `^[a-z][a-z0-9_]{0,63}$`.
  `quantity` and `unit` come together, as do the two destination members. `quantity` is what this
  row owes, not the line's total: a line delivered in parts has one row per part, each with the same
  `line` and its own id, quantity and `due`. A part of a unit is written in a smaller unit (1500 `g`,
  never 1.5 `kg`). The names cover one item delivered in parts; an order of several different items
  is not defined. `item`, where a row's `owed` also states it, is not one of these names: it is
  free text, as the terms state the item. Where the quantities of a line's rows and the quantity the terms state differ, a
  reader shows both as stated and adds nothing up. `home`,
  `business_premises`, `receiving_desk`, `pickup_point` and `other` are the known classes of
  `destination_class`; a writer may state another name of that shape, and a reader shows a class it
  does not know as written. `destination_ref` is a label the parties map to the address outside the
  record: it MUST NOT be an address, a name, or a digest of either. A conforming writer seals no
  offer whose delivery row breaks these shapes, or whose row of another kind, or of none, states
  `line`, `unit`, `destination_class` or `destination_ref`; `quantity` alone is free there. These names state what was agreed, not what
  arrived, and a verifier does not check them.
- `forums` is the recourse clause: the forums the offerer accepts for a dispute. It is empty
  exactly when `adjudicator` is `null`, and such an offer allows no dispute.
- `witnesses` names each witness by its key id, with its URL as a hint. A key id is named at most
  once, whatever its URLs.

**`agree`, kind `agreement`.** `offer`, `rows_digest`, `side` (`offerer` or `acceptor`), `role`,
`admit`, `intent` (present when the holder sealed an intent for the task), `witnesses`,
`adjudicator`, `forums`, `counterparty_layer`, `counterparty_key`, `checkpoint_key`,
`shelf_log_id`, and the OPTIONAL `messages` and `journal_pin` (below).

- With `counterparty_layer` `false`, `seen` and `counterparty_key` are `null`; with `true`,
  `counterparty_key` names the counterparty's record key.
- The acceptor's agreement comes first: its `seen` is `null`.
- Read against the offer it cites (`xdealv1.CheckAgreement`): `offer` is that offer's record
  digest and the deal ids match; `rows_digest` is the rows digest of the offer's `terms_rows`
  (`xdealv1.RowsDigest`); `witnesses` name the offer's key ids, `adjudicator` is the offer's and
  `forums` are the offer's as a set; the offerer's `role` is the offer's and the acceptor's is the
  other; and an offerer's agreement with a layered counterparty names, in `seen`, the record id of
  the acceptor's agreement it holds.
- A conforming holder seals no agreement while no request of its person is noted on the deal. It
  seals none whose total is above the buyer's noted `max_total_minor`, or below the seller's noted
  `min_total_minor`, unless the person has confirmed a limit that covers it. The total is the
  offer's `price_minor` times its `quantity` (1 when absent) or the sum of the `amount_minor` its
  buyer's rows owe (the larger for the buyer, the smaller for the seller), and for the buyer a
  larger `deposit_minor`. While a limit is noted, it seals none whose total is stated in two
  currencies, or in one other than the limit's. While a limit is noted, it seals none on an offer
  that states no total. A verifier does not check this.

**The referee's statement and a backup referee (proposed, actionstate#668).** An offer and an
agreement MAY carry the members below beside `adjudicator`. They apply to x-deal-v1 deals only; no
rules pack changes. An offer or agreement without them stays valid and verifies as before, and a
reader shows its referee as "no independence statement". x-deal-v1 records are closed, so a reader
from before these members refuses a record that carries one: every reader ships before anything
writes them.

| Member | On | Value |
|---|---|---|
| `backup_adjudicator` | offer, agreement | the shape of `adjudicator`, or `null`; absent reads as `null` |
| `adjudicator_statement` | offer, agreement | `{"operator", "ties", "fee_payer", "record_url"}` about `adjudicator` |
| `backup_adjudicator_statement` | offer, agreement | the same shape, about `backup_adjudicator` |
| `own_ties` | agreement | `{"adjudicator", "backup_adjudicator"}`: this side's own ties to each; `backup_adjudicator` is `null` with no backup |

- `operator` names who runs the referee: an organization or a key. A writer MUST NOT put a private
  person there. `ties` and each member of `own_ties` say the declared ties to either side, or the
  one word `none`. `fee_payer` says who pays. `record_url` links to the referee's record; a reader
  shows it as a link it has not checked. Every member of a statement is a non-empty string of at
  most 500 characters.
- A statement is sealed by the party that proposes the referee. A reader shows it as that party's
  statement, never as the referee's own words. Ties are worked out for each deal (any part the
  operator takes in it, such as running its witness or hosting a party's agent), never a fixed text.
- `backup_adjudicator` is not `null` only when `adjudicator` is not, and its `key_id` differs from
  the referee's. `backup_adjudicator_statement` is present exactly when `backup_adjudicator` is not `null`.
- An offer that carries `backup_adjudicator` or a statement carries `adjudicator_statement`, and an
  agreement to it carries `own_ties`, with `backup_adjudicator` in it `null` exactly when no backup
  is named. An offer that carries none of these is an offer of the earlier shape, and its
  agreements carry none.
- The agreement's `backup_adjudicator`, `adjudicator_statement` and `backup_adjudicator_statement` are the
  offer's (`xdealv1.CheckAgreement`), so both sides' agreements name the same referee and backup;
  their `own_ties` may differ.
- A referee's fee, its deadlines, the largest deal it takes and, for a paid referee, its model and
  prompt fingerprints are in its rules document, so `rules_digest` fixes them.
- With no backup named, a conforming holder tells its person so before it agrees. After a refusal
  the parties may file again.
- Before it agrees, a conforming holder looks for a shared operator between each of the two
  referees and either side, on the grounds of `xdealv1.SharedOperator`, judged at its own clock
  with the key bindings and revocations it holds. It is the holder's own finding; a reader makes
  its own, as it does for a ruling.
- A reader shows "declared independent" only when `ties` in that referee's statement and both
  sides' `own_ties` for it are `none`, it could run the shared-operator check, and the check found
  nothing. Where it could not run it, it shows "shared operator: not checked". It is never shown as
  a check that passed. A declared tie is shown as the tie; a shared operator is shown as
  "not independent (shared operator)".

**When the backup steps in (proposed).** The backup rules on the same `dispute`, which still names
the referee. With a backup named, every `ruling` of the deal carries `dispute`, the record digest
of the dispute it rules, and the backup's also carries `stepped_in`, `refusal` or `deadline`. The
backup's ruling and its `challenge_decision` on a challenge to it are the one exception to "the
agreement names the adjudicator by one key": they are signed by `backup_adjudicator`'s key, sealed
in that key's case book of the deal (`xdealv1.CaseLogID` with the backup's key id), read against
the backup's `rules_digest`, and `xdealv1.CheckRuling`, the case checks and `deal receive` take
them where they would take the referee's. A ruling with `stepped_in` signed by anyone else, or one
the backup signed without it, is refused.

**The times.** Every time below is a witness's: the earliest stamp, by a witness the agreement
names, that covers a record. No party's or referee's own `at` or `refused_at` starts, ends or
orders anything here. A stamp shows only that the record existed by then: a stamp after a time does
not show that the record was made after it. The **deadline** is the dispute's stamp time plus
`ruling_due_seconds`, a positive integer that the referee's rules document states; with a backup
named, that document MUST be a JSON object carrying it.

**The backup's ruling** counts only when:

- `stepped_in` is `refusal`: the reader holds the referee's refusal notice (`REFUSAL-NOTICE.md`)
  naming the same dispute, verified against the agreement's `adjudicator`; or
- `stepped_in` is `deadline`: the deadline can be computed, the backup's ruling has a stamp and its
  stamp is after the deadline. Where the reader cannot tell, it shows "whether the backup could
  step in: not checked" and does not count the ruling.

**One ruling counts.** This is for two rulings of the same dispute, a referee's and a backup's, that
could each count; a backup's ruling on `deadline` with no stamp could not, so the referee's is read.
Each ruling's time is that of its earliest stamp, as above, and the times are compared across
witnesses, as the deadline's are: the earlier one counts, and at the same time the referee's. Where only one of the two
has a stamp, it counts, and the reader says the other carries no time and was not compared. Where
neither has a stamp, the reader shows both as "which ruling came first: not checked" and counts
neither. The order is the stamps', never the order a reader received the records in, and a stamped
ruling that counts is never replaced by one stamped later. So a referee's ruling after the deadline
still stands while the backup has ruled nothing before it. Where only one of the two is in the
reader's records, it is read: of the other, the reader says "no ruling of the referee in these
records" (or "of the backup"), never that none was made. With a backup named, a reader that holds only one of the
two, once the deadline has passed and unless that ruling is stamped in time, says
"a ruling in these records" and "no other ruling in these records", never "final" or "this ruling
counts". Where the deadline cannot be computed, no ruling is known to be in time, so it says this of
any one ruling. A refusal notice carries no stamp and orders nothing.

With a backup named, a ruling is final under section 16.1 and in `ruling.finality` only when it is also
the ruling that counts under "One ruling counts". A ruling not known to count states `finality`
`provisional` in a report, whatever its `final` mark and `challenge_by`. A History card does not count
it as final, and a page shows it as "a ruling in these records". Its `final` mark, its `challenge_by`
and the time to challenge it are unchanged.
With a backup named, a ruling not known to count changes neither the row's status nor its remedy: the
row reads as it would with no ruling (for a dispute in time and not withdrawn, `in_dispute`), and the
report still shows the ruling, with its `final` mark.

With a backup named, a refusal notice's `note` is the referee's word about itself: "no ruling will
be made on this dispute" does not speak for the backup, and a page does not show it as if it did.

The backup is not the level of appeal for a challenge. A refusal notice is no deal record and is
sealed in no book; a copy that carries a backup's ruling on a refusal carries the notice with it
(the bundle extension `x-deal-notices/v0`).

**The referee's statement and a backup referee (proposed, actionstate#668).** An offer and an
agreement MAY carry the members below beside `adjudicator`. They apply to x-deal-v1 deals only; no
rules pack changes. An offer or agreement without them stays valid and verifies as before, and a
reader shows its referee as "no independence statement". x-deal-v1 records are closed, so a reader
from before these members refuses a record that carries one: every reader ships before anything
writes them.

| Member | On | Value |
|---|---|---|
| `backup_adjudicator` | offer, agreement | the shape of `adjudicator`, or `null`; absent reads as `null` |
| `adjudicator_statement` | offer, agreement | `{"operator", "ties", "fee_payer", "record_url"}` about `adjudicator` |
| `backup_adjudicator_statement` | offer, agreement | the same shape, about `backup_adjudicator` |
| `own_ties` | agreement | `{"adjudicator", "backup_adjudicator"}`: this side's own ties to each; `backup_adjudicator` is `null` with no backup |

- `operator` names who runs the referee: an organization or a key. A writer MUST NOT put a private
  person there. `ties` and each member of `own_ties` say the declared ties to either side, or the
  one word `none`. `fee_payer` says who pays. `record_url` links to the referee's record; a reader
  shows it as a link it has not checked. Every member of a statement is a non-empty string of at
  most 500 characters.
- A statement is sealed by the party that proposes the referee. A reader shows it as that party's
  statement, never as the referee's own words. Ties are worked out for each deal (any part the
  operator takes in it, such as running its witness or hosting a party's agent), never a fixed text.
- `backup_adjudicator` is not `null` only when `adjudicator` is not, and its `key_id` differs from
  the referee's. `backup_adjudicator_statement` is present exactly when `backup_adjudicator` is not `null`.
- An offer that carries `backup_adjudicator` or a statement carries `adjudicator_statement`, and an
  agreement to it carries `own_ties`, with `backup_adjudicator` in it `null` exactly when no backup
  is named. An offer that carries none of these is an offer of the earlier shape, and its
  agreements carry none.
- The agreement's `backup_adjudicator`, `adjudicator_statement` and `backup_adjudicator_statement` are the
  offer's (`xdealv1.CheckAgreement`), so both sides' agreements name the same referee and backup;
  their `own_ties` may differ.
- A referee's fee, its deadlines, the largest deal it takes and, for a paid referee, its model and
  prompt fingerprints are in its rules document, so `rules_digest` fixes them.
- With no backup named, a conforming holder tells its person so before it agrees. After a refusal
  the parties may file again.
- Before it agrees, a conforming holder looks for a shared operator between each of the two
  referees and either side, on the grounds of `xdealv1.SharedOperator`, judged at its own clock
  with the key bindings and revocations it holds. It is the holder's own finding; a reader makes
  its own, as it does for a ruling.
- A reader shows "declared independent" only when `ties` in that referee's statement and both
  sides' `own_ties` for it are `none`, it could run the shared-operator check, and the check found
  nothing. Where it could not run it, it shows "shared operator: not checked". It is never shown as
  a check that passed. A declared tie is shown as the tie; a shared operator is shown as
  "not independent (shared operator)".

**When the backup steps in (proposed).** The backup rules on the same `dispute`, which still names
the referee. With a backup named, every `ruling` of the deal carries `dispute`, the record digest
of the dispute it rules, and the backup's also carries `stepped_in`, `refusal` or `deadline`. The
backup's ruling and its `challenge_decision` on a challenge to it are the one exception to "the
agreement names the adjudicator by one key": they are signed by `backup_adjudicator`'s key, sealed
in that key's case book of the deal (`xdealv1.CaseLogID` with the backup's key id), read against
the backup's `rules_digest`, and `xdealv1.CheckRuling`, the case checks and `deal receive` take
them where they would take the referee's. A ruling with `stepped_in` signed by anyone else, or one
the backup signed without it, is refused.

**The times.** Every time below is a witness's: the earliest stamp, by a witness the agreement
names, that covers a record. No party's or referee's own `at` or `refused_at` starts, ends or
orders anything here. A stamp shows only that the record existed by then: a stamp after a time does
not show that the record was made after it. The **deadline** is the dispute's stamp time plus
`ruling_due_seconds`, a positive integer that the referee's rules document states; with a backup
named, that document MUST be a JSON object carrying it.

**The backup's ruling** counts only when:

- `stepped_in` is `refusal`: the reader holds the referee's refusal notice (`REFUSAL-NOTICE.md`)
  naming the same dispute, verified against the agreement's `adjudicator`; or
- `stepped_in` is `deadline`: the deadline can be computed, the backup's ruling has a stamp and its
  stamp is after the deadline. Where the reader cannot tell, it shows "whether the backup could
  step in: not checked" and does not count the ruling.

**One ruling counts.** This is for two rulings of the same dispute, a referee's and a backup's, that
could each count; a backup's ruling on `deadline` with no stamp could not, so the referee's is read.
Each ruling's time is that of its earliest stamp, as above, and several witnesses may share that
time. The two are ordered only when some witness made the earliest stamp of both and the two times
differ: the earlier one counts. Otherwise, at the same time or with earliest stamps by different
witnesses only, the referee's counts. Where only one of the two
has a stamp, it counts, and the reader says the other carries no time and was not compared. Where
neither has a stamp, the reader shows both as "which ruling came first: not checked" and counts
neither. The order is the stamps', never the order a reader received the records in, and a stamped
ruling that counts is never replaced by one stamped later. So a referee's ruling after the deadline
still stands while the backup has ruled nothing before it. Where only one of the two is in the
reader's records, it is read: of the other, the reader says "no ruling of the referee in these
records" (or "of the backup"), never that none was made. With a backup named, a reader that holds only one of the
two, once the deadline has passed and unless that ruling is stamped in time, says
"a ruling in these records" and "no other ruling in these records", never "final" or "this ruling
counts". Where the deadline cannot be computed, no ruling is known to be in time, so it says this of
any one ruling. A refusal notice carries no stamp and orders nothing.

With a backup named, a refusal notice's `note` is the referee's word about itself: "no ruling will
be made on this dispute" does not speak for the backup, and a page does not show it as if it did.

The backup is not the level of appeal for a challenge. A refusal notice is no deal record and is
sealed in no book; a copy that carries a backup's ruling on a refusal carries the notice with it
(the bundle extension `x-deal-notices/v0`).

**`sent_message`** (actionstate#3410). `conversation` (64 lowercase hex, drawn by the first
sender; every later message carries it), `previous` (the record digest of this sender's previous
message in the conversation, or `null`), `seen` (the record digest of the last message held from
the other side, or `null`), `to` (the recipient's record key, or `null` when the sender knows
none) and `content_commitment` (the text's `sha256-jcs-nonce256` commitment). The text is never in
the record. It is not the overlay's `message`, a note one side writes and never sends.

**`approval_notice`** (actionstate#4283). The body is closed: `agreement` (the digest of the
buyer's own agreement), `check` (the digest of the payment check), `approval` (the digest of the
approval that authorized the payment), `amount_minor` and `currency` (what that check is about to
pay) and `says`, one of:

- `approved_within_limit`: the approval is the person's answer to its card (`approver` `user` or
  `agent_card`), and the limit covers the payment;
- `allowed_within_limit`: the approval rests on permission given before (`approver`
  `standing_intent`), and the limit covers the payment;
- `approved_or_allowed`: the limit does not cover it, or nothing says that it does, whoever
  approved.

**The limit covers a payment** when, at the moment the payment is authorized, the person had set a
most-to-pay amount for this deal in the payment's currency, and what the buyer's own check holds
against it (the largest of the order's total, the charge and the most the payment may be
authorized for) is not above it. No member of a notice holds the limit.

A notice states what the buyer's agent says, about a payment that was about to be made. It does
not show that a person was asked, or that the payment went through. A reader keeps it when the
buyer's key that the reader's own agreement names signed it, and `agreement` is the buyer's
agreement the reader holds; before that agreement is held it is refused and can be given again. It
matches a payment when exactly one payer leg of the buyer under that agreement that the payment
check reads (section 7: counted, not replaced, neither a refund nor a remedy) names the same
`check` and settles the same amount in the same currency; two that name the check match neither,
and where the payment check does not run no payment is stated. Two different notices for one check
are both kept and shown as differing. A missing or odd notice changes no row, payment or status,
and its absence says nothing about whether the person approved (`testdata/deal-v1/approval-notice/`
holds the records and the matching cases).

What a notice still tells the seller: "within their limit" means the limit is at least this
amount, and `allowed_within_limit` means the agent paid on permission given before. In a deal with
two payments, "within their limit" on one notice and no such words on the other lets a seller guess
roughly where the limit is.

**Conversations on offers and agreements.** `conversation` on an offer is the one its messages
carry. `messages` is `{"sent", "seen"}`: the record digests of the author's own last sent message
and of the last one held from the other side, each `null` when there is none, but not both `null`; an offer
with `messages` carries `conversation`. `replaces`, on an offer, is the ref of the offerer's own
agreement that the offer ends. `journal_pin`, on an agreement, is `{"root"}`: a root over records
of the holder's journal, with no count. It does not say the set was complete. A record check reads
each member's shape only: nothing here checks a link to the message it names, computes a root or
checks a line against one, and no verifier or page states anything from these members yet.

**Two releases.** This revision lets a reader take these members, the sharing term and an ask's new members; no tool of this release writes
them. Once a release writes them, every offer and agreement it writes differs from today's even
with no message (`conversation`, `journal_pin`), and a reader of an earlier release refuses such a
record by name, at the schema, whole: the older side cannot take the offer or agreement until it
upgrades. So the reading release ships before the writing one.

**The sharing term** (actionstate#3416). `sharing`, on an offer, says who may ask for which of
the deal's records, until when. Each entry is `{"row", "who", "what", "until"}`. `row` is a
terms row of kind `sharing`, whose `owed_by` is the side that shares: each entry has its own row
and each such row its entry, so two sides that both share have two. `who` is a role
(`{"role"}`) or an Ed25519 key (`{"key_id"}`). `what` names at least one of `deal_book`,
`signed_messages` and `signed_inputs`; a side's private records are not among them. `until` is a
row date: a fixed time, or `seconds` after a named record. A date after a named record counts
from that record's time; while the record has not been made, and when it was made after the
latest date `named` states for it, it counts from that latest date, so an entry does not stay
open for want of an event. The agreement fixes the term with the offer it cites. "Not met" is a
statement on the entry's row, as on any row. A history card counts no `sharing` row and no
dispute of one.

**An ask the holder received.** `to` is `holder`, `asker` (`role`, `key_id`, or both) says who
asked, `term` (`{"row"}`, OPTIONAL) is the entry the asker or holder cites, and `signature`
(OPTIONAL) is the asker's Ed25519 signature over the bytes `x-deal-v1/ask/v1`, a zero byte and
the request digest in lowercase hex. The request document is unchanged and names the deal in
its subject, so a signature cannot be moved to another deal. A reader decides what an ask is
inside from the entries, never from `term`: the request's bytes hash to `request`, its subject
is this deal, its derivation is one of `deal_shared_book/1` (`deal_book`),
`deal_shared_messages/1` (`signed_messages`) or `deal_shared_inputs/1` (`signed_inputs`), and an
entry gives that thing to that asker at the ask record's time. Only entries whose row is owed
by the holder's role are read: the other side's rows are its own to answer. The result is one of:

- `inside`: an entry covers an asker that is checked. A role with a key (the counterparty, whose
  key the agreement names, or a key the entry names) is that asker only with its signature; the
  adjudicator is recognised as for any request. Only these rows can be stated `not_met` on the ask.
  The signature does not cover the role the record names. A key counts for a role only when
  the agreement gives that role that key: an asker that names the adjudicator, the holder's own
  side or the other side with a key that is not that role's gets nothing from an entry for that
  role (`request_unauthenticated`). An entry that names the key itself still reads it, whatever
  role the record names.
- `unchecked`: entries cover it only for a role nothing checks. The holder's agent does not
  answer such an ask without asking its person.
- `outside`: with the reason. A missing or wrong signature from a role with a key is
  `request_unauthenticated`: the holder refuses with that reason, and no row is stated
  `not_met` on the ask.

The request document need hold no time or nonce, so the same request can be sent again: asks
of the same asker (its key and role) with the same request digest are one ask. For an asker with
a key, a record whose signature does not check never stands for one whose signature does; among
records that count, the earliest one's time decides. A record that names another key or another
role is another ask, so it stands for no other.

**`agree`, kinds `decline` and `cancellation`.** `offer`, the digest ref of the offer it answers
or withdraws; on a decline only, `reason` (`not_selected` or `other`); `reason_commitment`, a
free-text reason committed with `sha256-jcs-nonce256`. `reason` and `reason_commitment` are
OPTIONAL. No other member. A decline is signed by the
key the offer was sent `to`; a cancellation by the offer's signer (section 7).

**`perform`.** `act`, `observed`, `detail_commitment`, `statements`, `check` (the passing journal
check it rests on), `remedy_for`, `answers` (OPTIONAL, a return or receipt only: the record id of the record it
answers, as `seen` names a record), `carrier`, `tracking` (OPTIONAL, below).

- **Carrier and tracking** (evidencebook#3406). `carrier` is the carrier's name and `tracking` the
  shipment's tracking number, each 1 to 128 characters, as the side that shipped states them. A
  reader shows them as that side's statement, never as confirmed by the carrier; absent, it says
  they are not in this file. A carrier's own signed event is not part of this profile.

- **A return** is a `perform` on the deal it returns from, sealed after the agreement. Only the
  buyer seals a return, in its deal book: `act` `return_used` or `return_unused`, the condition
  it states (`observed` keeps its meaning, how the act was observed). A return or a receipt MAY cite no `check`
  (section 8), except that a buyer's return which changes the shop, the address or a fee cites one. A receipt
  with no `check` states what the seller found and needs nothing more. A buyer's return with no `check` rests on
  the buyer's own words: a `message` record of theirs (`from` `user`) in the deal's journal, sealed after the
  agreement and before the return, that plainly states the condition ("used", "I used it, return it"). For
  anything less plain, the producer asks again. The return carries that message's `content_commitment` as its
  `detail_commitment`, and one message covers one return. The producer (`capsulectl deal perform`) checks the
  message. It cannot see a changed shop, address or fee, so the buyer's agent must run the check for those. The
  record checks test none of this. Only the seller seals a
  receipt, in its own: `act` `return_received_used` or `return_received_unused`, the condition it
  found (`capsulectl deal perform --act`). Neither changes the agreement or a row. Whichever
  side records second names, in `answers` (`--answers`), the record id of the other side's record
  it answers: a receipt names the return it confirms, a return the receipt it follows. A record
  pairs with the one it names when that one is the other side's return or receipt on the deal
  and carries no `answers` itself; when two records name the same one, the first in their book's
  order pairs with it. So a record that answers is never claimed by a record naming it (receipt
  R1 names return A, then return B names R1: R1 pairs with A, and B is the buyer's alone). A
  record with no partner is recorded by that side alone. One return counts once only when the
  second record names the first: when both sides record before holding the other's record, or
  the second leaves `answers` off, it shows as one return recorded by the buyer alone and one by
  the seller alone. Records never pair by position. A
  `perform` that is not a return or a receipt carries no `answers`. Both carry the deal's id, so
  `capsulectl verify` on either book shows the return on the original deal. AAC
  standard-history-v0 §15 counts returns from them.

  x-deal-v1 records are closed, so a reader from before row `kind` and `answers` refuses an
  offer whose rows carry `kind` and a return or receipt that carries `answers`: a party that
  writes either deals only with a counterparty whose reader accepts them.

**`settle`.** `leg` (`payer` or `payee`), `statements`, `check` (REQUIRED on a payer leg),
`supersedes`, `reverses` (the leg a refund reverses), `remedy_for` (`{"row", "ruling"?}`; a
remedy counts by what it gives, so the ruling is never required), `rail` (OPTIONAL: a `token`,
`simulated` for a payment that moved no money or the id of the real rail the payment ran on,
as the producer's run knew it; absent when the producer did not know, and never inferred from
a payment reference, a forum or a domain. Only a settle record has one, and a record without it
is the record it always was). The leg itself travels as the
Capsule's `settlement` member, as v0 carries it (draft-mih-agent-settlement-records-01). A leg
of the payment row's own payment has `terms_ref` set to the id of the offer's sent Capsule, which
carries the terms leg (section 7); a payer leg is the owing party's, a payee leg the other's.

**`counterparty_class`** (OPTIONAL, evidencebook#1349) is the one place a deal states AAC
standard-history-v0 section 7's class, `person_agent`, `business_agent` or `shop_preauth`. It is
a top-level member of the record, beside the block and the body (not a member of `body`;
x-deal-v0 likewise puts it beside `body` on a pay check), and only a payer `settle` record of a payment
carries it: not a payee leg, a refund (`reverses`), a remedy (`remedy_for`), a superseding leg
(`supersedes`) or any other record type, and the schema refuses it elsewhere and with any other
value. It is the buyer's own statement of how it paid, sealed on that leg when the payment rail reports it,
and a verifier shows it as the buyer's statement, never as checked by anyone else. A producer
that cannot tell writes none: no payment command sets it today, and a deal that states none is
counted by a `/5` card in `class_missing`. A deal's records carry it once; `Store.Settle` refuses
a second, and refuses it on a leg the seller seals. A status value's `counterparty_kind` is the value of
the one record of the buyer's book that carries it, found by record digest: the holder's own book
when the holder is the buyer, the counted prefix of the counterparty's when it is the seller. A
record the seller signs is not read, so a seller reads the buyer's counted records only; none, or two or more records (by record digest), whatever classes they state, give `null`. `counterparty_kind` is the existing status and report member name; it carries the value of `counterparty_class`.

**`statement`.** `statements` and `names`, which names one arrived record: a `cancellation`, a
`ruling`, a `dispute`, a `claim`, a `cancel_request` or a `challenge_decision`, never more than
one (`claim` and `cancel_request` are evidencebook#3406). A statement naming a dispute is the other side's answer to it
(evidencebook#404): it carries at least one statement, each on the disputed row, and it is sent to the
other side (the adjudicator reads it in the deal book when it gathers the case); `deal statement --answer` seals it, and `xdealv1.HeldDispute` finds the
held dispute by the digest it names. No new record type: the answer is the existing statement. A statement MAY instead carry `order`, `{"protocol": "ucp" | "acp", "commitment"}`: the buyer's commitment to an order file it received. `commitment` is `sha256-jcs-nonce256` over the text `sha256:<hex>`, where `<hex>` is the SHA-256 of the file's bytes as received, in lower case. Such a statement has empty `statements`, no `names` and no `cancel_request`. Only the buyer seals it, in its deal book, and only in a deal whose agreement names an adjudicator; on any other deal nothing is sealed, so that deal stays readable by earlier versions. Each order received is a record of its own: a later one never replaces an earlier one, and sealing the same order again (the same protocol and digest) reuses its nonce and seals nothing new. The nonce is in no record and no copy: like the nonces of the intent's commitments, it stays in the buyer's local store. In a dispute the buyer gives the adjudicator the file and the nonce together, and the adjudicator recomputes the commitment. The buyer sends the record to the other side, for that side's `deal receive`: it counts none of the buyer's later records without it. A reader from before this member refuses such a record, so both sides and the adjudicator update before the first order on a deal that names an adjudicator. A statement with empty `statements`, no `names`, no `order`, no `cancel_request` and no `outside` (section 10, an outside party's word; proposed) is invalid. An implementation that
receives a deal's records MUST seal a statement naming each counted ruling of one of the holder's
deals from that deal's adjudicator, so the holder's own status reads it whether or not the ruling
went its way (evidencebook#527). This library's `Shelf.Receive` does it before it returns:
`xdealv1.ReceiveProfile.AfterReceive` calls `xdealv1.NameRulings` with the deals whose counted
records grew and the received record's own deal, so a host cannot skip it. A failed naming is
`Receive`'s error, and the holder's next stamp names it again, whether or not anything more
arrives (`xdealv1.StatusProvider.BeforeStamp` runs `xdealv1.NameAllRulings` before each
stamp); a later `Receive` of a record of that deal, the ruling sent again included, names it
too. A deal book holding a record that is not x-deal-v1 (a lifecycle record) cannot take a
statement at its seq and is never named. Until a ruling is named, the holder's status value
counts it in `rulings_unnamed` (a count, no ids). A holder that sends the statement naming a
ruling to the other side SHOULD send the ruling with it: a ruling is admitted from the deal's
adjudicator whoever carries it, so if the two sides were given different rulings at one place of
the case book and each side does so, each then holds both and sees the fork. `xdealv1.HeldRuling`
finds a held ruling by the record digest a statement names. A reader shows a named ruling it does
not hold as unavailable, never as no ruling. Each record is sealed through
`xdealv1.BookEntry` and appended with `Book.AppendAt` at the seq it was built for, read again
and rebuilt on `ErrBusy`; a host writing its own deal-book records does the same, so a naming
and a host write never seal two records for one place.

- **A claim and its answer** (evidencebook#3406). A statement with a `not_met` row and no `names`
  is a claim, and so is a `dispute`. It MAY carry `reached_by`, how the claimant says it
  will reach the other side: `deal_channel` (agent to agent, through the deal itself) or x-deal-v0's `channel` list
  (`marketplace`, `web`, `email`, `phone_call`, `sms`, `app_chat`, `whatsapp`, `telegram`,
  `signal`, `in_person`, `other`), anything else namespaced as v0 has it (`com.example.ticket`); `other` has no free text beside it. A
  reader draws a namespaced value it does not know as another way and does not refuse the record;
  an unknown bare value is refused, so a new bare value is a breaking change. It draws every value as what this side states; absent, it says it is not in this file. It MAY carry `answer_by`, the claimant's own date (RFC 3339 UTC to the
  second with `Z`) by which they look for an answer. `answer_by` binds no one, and a reader never
  presents it as a period to wait before going to a bank or anyone else. The other side answers a
  claim statement with a statement whose `names.claim` is the claim's record digest and which
  carries at least one statement, so a claim is answered on a deal with no adjudicator. The claim's
  date is its `at`, the claimant's clock. No outcome is the answer's rows; no answer by `answer_by`
  is the reader's own finding from what it holds. An absent `answer_by` reads as not in this file.
- **A request to cancel** (evidencebook#3406). The buyer asks to cancel a placed order with a
  statement carrying `cancel_request: true`, empty `statements` allowed, in its deal book, which
  begins at the agreement, so none is sealed before it. It is not the withdrawal of an offer
  (`agree` `cancellation`) and authorizes no refund (a `cancel` check does). The seller answers
  with a statement whose `names.cancel_request` is its record digest and whose `answer` is
  `accepted` or `refused`. `accepted` is never presented as refunded (a refund is its own record),
  and a request with no answer held reads as no answer in this file. A statement with `cancel_request` carries no `names`, and `answer`
  appears only with `names.cancel_request`. A reader reads no request from a statement the seller's
  book carries with `cancel_request`.

**`dispute`.** Kind `dispute`: `row`, `statements` (the record digests of the statements on that
row when it is sealed), `adjudicator`, `forum`, and OPTIONAL `reached_by` and `answer_by` (a claim,
above). Read against its book's agreement
(`xdealv1.CheckDispute`): its `agreement_ref` cites that agreement, the agreement names an
adjudicator, `adjudicator` is that adjudicator's key id, and `forum` is one of the agreement's
`forums`. Kind `withdrawal`: `row`. Kind `challenge`: `ruling` and `grounds_commitment`.

**`ruling`.** `row`, `keys` (`buyer`, `seller`), `against` (`buyer`, `seller` or `null`), `value`
(`met` or `not_met`), `remedy` (`kind`, `amount_minor` and `currency` together, `due`), `read`
(per side, the last record id of that side's deal book the adjudicator read, or `null` for a book
it did not read), `forum`, `rules_digest`, `final`, and OPTIONAL `sources` (evidencebook#861)
and `challenge_by` (evidencebook#2000).
Read against the deal's agreement (`xdealv1.CheckRuling`): `forum` is one of the agreement's
`forums`. That the agreement's adjudicator signed it is the reader's, from the ruling's Capsule.
`sources` names what the adjudicator read each side's book from when it gathered full answers
(section 10, "The full adjudicator copy"): `{"buyer": {"own", "held_by_seller", "fork_at"},
"seller": {"own", "held_by_buyer", "fork_at"}}`. `own` is the last record id the adjudicator read
of that side's own book, and `held_by_*` the last of the copy of it the other side held, each
`null` for a source not shown. `fork_at` is the lowest position at which two of those sources hold
different records, 0 for none. A page shows a `null` source as "not shown to the adjudicator",
never as refused. `read` keeps its meaning: the last record of each side's book read, from any
source. A ruling whose case gathered full answers (`xdealv1.GatherCase`) carries `sources`, and
`xdealv1.SealRuling` refuses one against a side of which the case shows no record: none read, no
source shown and no fork whose branches it kept (Steven's ruling 2,
`docs/design/861-four-books.md` §6). That is the part of "a ruling against a silent side turns
only on records that side signed" the library can check; what a finding turned on is the
adjudicator's. x-deal-v1 records are closed, so a reader from before `sources` refuses a ruling
that carries it.

`challenge_by` is the adjudicator's stated deadline for challenging the ruling (`dispute` kind
`challenge`), RFC 3339 UTC to the second with `Z`, as `at` is written. The adjudicator sets it when
it seals the ruling, as its own statement under the rules the agreement names (by `rules_digest`,
published at its `rules_url`): the profile defines the member, not the length of the challenge
window, and cannot check that a `challenge_by` follows those rules. capsulectl's adjudicator sets it
to the ruling's `at` plus 7 days by default (Steven's ruling of 2026-11-24,
`docs/design/861-four-books.md` §6 item 2); another adjudicator sets its own. The record check
(`xdealv1.Check`) refuses a `challenge_by` that is not such a time, or that is not later than the
ruling's `at`. The profile refuses no challenge for its time: a challenge sealed after
`challenge_by` is still a valid record, and whether the adjudicator takes it is the adjudicator's,
under the rules the agreement names (Sherlock2, evidencebook#2000). A ruling with no `challenge_by`
states no deadline, and a reader shows none: it never derives one from a row's `window_end`, which
ends the dispute window, or from a default window. x-deal-v1 records are closed, so a reader from
before `challenge_by` refuses a ruling that carries it. Implementations accept and write it from
evidencebook#2006 on; until then `x-deal-v1.schema.json` and the checks refuse it, and no producer
writes it.

**`challenge_decision`.** The adjudicator's decision on one challenge, sealed in its case book of the deal (no `seen`, no `agreement_ref`): `ruling` (the record digest of the challenged ruling), `challenge` (the record digest of the challenge, which names that same ruling), `outcome` (`upheld`: the ruling stands; `replaced`: a new ruling is to take its place; `not_taken`: the challenge is not heard) and, exactly when `outcome` is `replaced`, `replacement` (the record digest of the new ruling). A decision counts only from the case book, and the adjudicator, of the ruling it names. Its time is read as a ruling's is: the time of the earliest `statement` naming it as a decision, in either side's book, never the `at` it states. Until that time is known, the challenge counts as not decided.

A case book holds one decision per challenge: the first one that counts, whether or not its time is known yet. A later one on the same challenge changes nothing.

**`replaced` is not applied by this version.** The challenged ruling stands as it did, and the challenge counts as not decided, so a ruling challenged in time stays provisional. The ruling named as `replacement`, when it was sealed after the challenged one, does not apply to the row, whatever its time. The status value says that a replacement was decided and is not applied. This version does not seal a `replaced` decision: an adjudicator that finds a ruling should be replaced leaves the challenge undecided.

`upheld` and `not_taken` change nothing in the ruling. A ruling marked final is final once its `challenge_by` has passed and every challenge made in time is decided (standard-history-v0 section 16.1); a decision made before `challenge_by` does not end the time to challenge.

x-deal-v1 records are closed, so a reader from before `challenge_decision` refuses a case book or a statement that carries one.

**Naming.** `statement`'s `names` also names a `challenge_decision`. The holder MUST name each one it receives, as it names rulings. Until one is named, the holder's status value counts it in `challenge_decisions_unnamed` (a count, no ids, absent at zero), apart from `rulings_unnamed`.

**The status value's challenge times (status value version 2).** A status value carries `v`, its
version, now 4. Version 2 adds two members to each ruling of a row's `input.rulings`, for
`standard_history/7` (spec/standard-history-v0.md section 16.1, evidencebook#2189): `challenge_by`
(the ruling's, omitted when it states none) and `challenges`, a list of the times of the
challenges made to that ruling, each a status time as the other records' (a string, `null` or
`{"stamp": n}`), in the buyer's book then the seller's, each in book order, omitted when there is
none. A challenge belongs to the ruling whose record digest it names (`dispute` kind `challenge`,
`ruling`); the digest, the grounds and the challenger are not carried, times only (Steven's yes,
relayed by Sherlock: buzz message 7f160654ae2361e0eab99dcabc743d1f361342c4d85d2301320347533812eae0).
A status value of version 1 has neither member: it stays valid and is read as before, and a
`standard_history/7` card is never derived from it (the host refuses, and does not guess a ruling
final). A reader refuses a status value of a version it does not know (not 1, 2, 3 or 4), never reading it as
one it is not. A challenge is matched to its ruling by the ruling record's digest (the digest the
challenge's `ruling` names), not by the ruling's record id in a book. A reader reads a challenge as made in time only when its time is known and is at or before
the ruling's `challenge_by`; an untimed challenge, or one whose stamp has no time yet, never makes a
ruling provisional. A challenge made in time and not decided keeps its ruling provisional.

**The status value's challenge decisions (status value version 4).** Version 4 adds, to each ruling
of a row's `input.rulings`, `challenges_decided`, in the order of `challenges` the time of the
`upheld` or `not_taken` decision on each (`null` for none), omitted when there is none, and
`replacement_decided_at`, the time of a `replaced` decision on the ruling, which says that a
replacement was decided and is not applied, omitted when there is none. Both are known times, never
stamps: a decision with no known time is not carried. The status value itself gains
`challenge_decisions_unnamed` (section "Naming" above). Times and counts only: no digest, no id.

**The status value's agreed forums and dispute answers (status value version 3).** Version 3 adds
two members, for `standard_history/8` (spec/standard-history-v0.md section 17,
evidencebook#2553). `forums` is a member of the status value itself: the forum classes the
agreement names, each forum's prefix before `:` (`auto`, `network`, `rail` or `external`), sorted,
each once, omitted when the agreement names none. Each entry of a row's `input.disputes` gains
`answers`, a list of the times of the valid answers held to that dispute, each a status time as the
other records' (a string, `null` or `{"stamp": n}`), in the buyer's book then the seller's, each in
book order, omitted when there is none. A valid answer is a `statement` record of the side that did
not raise the dispute, whose `names.dispute` is the dispute record's digest, carrying at least one
statement and each of them on the disputed row (section "statement" above); a statement of the side
that raised it, one naming another dispute, one on another row, or one with no statement is not
carried. A dispute is matched by its record digest, so two disputes on one row never share an
answer. Times only: no digest, no statement. Neither member is in the public report's
`StatusDispute`. A status value of version 1 or 2 has neither and stays valid and is read as
before, and a `standard_history/8` card is never derived from it (the host refuses). A reader of
`standard_history/8` states each dispute's `answer` as of the card's time `T` (section 17.1), over
a response window of 72 hours from the dispute's time (this profile states no other window): an
answer held as of `T` (its time not after `T`, or no time) gives `answered`, whenever it was made;
otherwise a withdrawal by the claimant, held as of `T`, not before the dispute and with a known
time not after the window's end gives `withdrawn`; otherwise `unanswered` when the window has
passed at `T`, when the dispute has no time, or when the dispute was withdrawn with no such
withdrawal (a withdrawal after the window, or with no time); otherwise `waiting`.

**`ask`, `answer`.** `ask` holds `request` (the digest ref of the library's request document) and
`to` (`counterparty` or `adjudicator`; `holder` on an ask the holder received, section 5, "An ask
the holder received"); `answer` holds `request`, `outcome` (`evidence`,
`refusal` or `absence`) and `answer` (the digest ref of the library's answer document).

**`admit`.** `outcome` (`GO`, `ASK`, `LIMIT` or `NO`), `tier`, `rows`, `asks`, `pack_digest`,
`card_digest`, `answers`, `nonce`. `tier` is the id of the admission pack's tier the decision
admitted at. `rows` are the ids of the pack's rows the decision read, as the pack names them: an
admission pack row id is `^[a-z][a-z0-9_-]*$`, so a row such as `owner-signed` keeps its hyphen.
`pack_digest` is the pack's `definition_digest`. `card_digest` is the SHA-256 of the JCS bytes of
the counterparty's card document the decision read, or `null` when no card was received (absent,
refused or unanswered: the admission decision's `card_received` is false). A holder seals `null`
only for such a decision, and a digest whenever a card was received, verified or not
(evidencebook#1715). A reader from before `null` was allowed refuses such an admit, since the
record is closed. `asks` and `answers` cite the holder's own
`ask` and `answer` records of the admission. A holder does not seal a decision without a tier
(a NO) as an `admit`: no agreement cites it, and the holder's local admission decision keeps it.
`outcome` keeps `NO` in its enum for compatibility. An agreement cites an `admit` that admitted
the deal it agrees: `GO`, or `LIMIT` at a tier that holds the deal (a `LIMIT` allows a deal whose
value band is within the limited tier). A host refuses to seal an agreement whose `admit` is `ASK`
or `NO`; whether a `LIMIT`'s tier holds the deal is decided where the decision is made, from the
pack's tiers.

**`check`.** v0's `body_check`, plus `payment_ref` and `nonce`. Without `payment_ref` and `nonce`
the body MUST be valid under v0's closed `body_check`.
A check records an account number in `terms.conditions.bank_account` as `ending <last four>
sha256-<64 hex>`: HMAC-SHA-256, under a key of the deal kept in the holder's store, of
`x-deal/bank-account`, a zero byte and the number without spaces, hyphens, dots and slashes, letters
upper case. Within one party's records of a deal the same number always gives the same value; the
buyer's value and the seller's differ, so the two cannot be compared. Values from different deals
cannot be compared. It is not a plain hash, and the number alone does not reproduce it: for another
party to compare, the holder discloses the number and that key. A value that gives only the last
four digits ("ending 4471") is recorded as written. The request a buyer's intent states and the
terms a change states record an account the same way. Once an account was recorded in this form, a
check that has to record or compare an account number when the store no longer has the deal's key is
refused, and no account is reported as unchanged.

**The merchant order reference.** A pay check's `payment_ref` is the reference the payment will be
made under. A card checkout on a website has no rail reference of its own, so this profile defines
a private payment-ref type, `x-deal-v1.merchant_order` (Settlement Records -01: a type named
`x-` is private and never registered; Sherlock2, evidencebook#771):
- its `value` is the merchant's order number as shown, trimmed, and its `origin` is the checkout's
  origin, the scheme and the host lowercased with the host in punycode and nothing else, so two
  spellings of one merchant are one reference;
- it carries no card data at all: no card number, last four digits, brand or expiry;
- when the checkout shows the order number before paying, the pay check's `payment_ref` is that
  number and binds the payment as any reference fixed before paying does;
- when it does not, the pay check carries no `payment_ref`, the payer leg carries the order number
  once paid, and a reader is told the reference was recorded after payment. A checkout that failed
  and left no order number has a payer leg whose `value` is `""`, and so has a settled one when
  the shop showed no order number, or one that looks like a card number;
- a generic verifier does not recognize the type and reads a pair of legs under it as `unjoined`
  (Settlement Records -01), so such a pair is not matched against each other.

**The cash reference.** A payment received in cash has no rail and no reference, so this profile
defines a second private payment-ref type, `x-deal-v1.cash` (Settlement Records -01: a type named
`x-` is private and never registered):
- its `value` is `""`, and it carries no qualifiers;
- only a payee leg carries it: the record is the recorder's own statement that they received cash,
  and no payer leg or send is made under it;
- it carries no `rail`: a cash payment is real and is never `simulated`;
- its amount counts as received on the payee's own statement: a reader shows it as that side's
  own statement, with no reference to check it against, and the other side's copy shows a cash
  payment only when it holds the payee's leg;
- two cash legs share no reference, so a reader tells payments apart by record, never by
  `payment_ref`;
- a generic verifier does not recognize the type;
- this profile's payment check leaves out a cash leg that is a payer's, or whose reference has a
  value or any other member (`excluded`): such a leg counts toward no total, and the page names it
  as left out and why, never drops it silently.

**A journal record whose digest leaves the holder carries its own secret**
(`docs/design/461-deal-profile.md` §3.3: the admission decision, and what the person checked, stay
in the person's own book). A journal record whose digest leaves the holder MUST carry a member of
its own that nobody else can guess. A secret in a record it cites does not count, since the cited
digest may itself be known: an act shows its check's digest. A digest leaves the holder when it
is cited by a sent or deal-book record, signed beside a record (section 8's person's signatures
over an approval, a `confirm_limits` and the first intent), or disclosed. Otherwise whoever holds
the digest could try each likely content against it.
- `admit`, `check`, `verdict` and `approval` carry `nonce`: a fresh random 256-bit value, 64
  lowercase hex, drawn for each record with `xdealv1.NewNonce` (`crypto/rand`) and never
  reused. `verdict` and `approval` are v0's bodies plus `nonce`, read against v0's closed bodies
  without it. A verdict's digest does not leave the holder under this rule (section 8 signs the
  approval, not the verdict); its nonce is defence in depth.
- A `verdict` whose rules checker read the counterparty's verified History also carries
  `received_history` (capsule-cli#327, design `327-received-history.md` section 5.4): optional
  and closed, `history_sha256` (each document's SHA-256 over its bytes as received, in the order
  the checker was given them, at most two) and `input_sha256` (the SHA-256 of the JCS form of the
  checker input's `received_history` member). A verdict that carries it has `rules` a checker was
  started on: `evaluated`, or `not_evaluated` for any cause but `checker_unavailable` and
  `checker_changed`, where no run read the History. History alone never makes a verdict NO (capsule-cli#327 design §3, condition 1): when the
  checker denies given the History and does not deny without it, the verdict asks (`result`
  `pause`), `rules` keeps the checker's `deny` as given, and `received_history` carries
  `alone_deny: true`. A verdict whose rules deny asks only then, and `alone_deny` appears only
  then. It binds what the verdict read by digest, never by
  content, and is read, like `nonce`, beside v0's closed `body_verdict`, never inside it. A
  verdict is a journal record, so it is in no deal-book copy, shared copy or adjudicator copy
  (the holder's own report says what paused an order; see "Held orders" below). A
  reader that predates the member refuses a verdict that carries it: Go, Rust and Python read it
  from the same release (evidencebook#666).
  `rules_input` (evidencebook#1379): optional lowercase hex, the record id of the
  `rules_check_input` record that holds what the rules checker read for this verdict. A verdict
  carries it only when a checker was started on its `rules`, under the same condition as
  `received_history`. It is read beside v0's closed `body_verdict`, never inside it, and like
  every verdict member it is in no copy of the deal. A reader that predates the member refuses a
  verdict that carries it: Go, Rust and Python read it from the same release.

  **Held orders.** The holder's own report (`deal report`, and its stand-alone keep `--bundle`,
  under the bundle extension `x-deal-held-orders/v0`) lists each order a check paused: the
  reasons, the spending limits exceeded and the person's answer, read from the holder's journal
  (evidencebook#2107). It is unsigned: no reader shows it as signed or checked. No counterparty,
  adjudicator or audit copy carries it, nor does a keep copy carried inside a settlement report
  (u553), which `report.checkReceiptBundle` refuses.

  **Code checks.** The holder's stand-alone keep `--bundle` of `deal report` carries, under the
  bundle extension `x-deal-code-checks/v0`, what the everyday rules' code checks answered
  (evidencebook#2875): `closed` (the report computes the deal as settled), `ruleset_id` and
  `definition_digest` (null when no check ran `asg/everyday/*`), and `rules`, one entry per rule:
  `rule` (its number), `rule_id`, `answer` (`pass`, `fail`, `not_applicable`, `not_evaluable`,
  `not_run`), `record` (a record of the same bundle for the judged half to cite: its root, since a
  check is private to the holder's journal) and `verdict` (the digest of the check's `verdict`
  record, a name only); both are null for `not_run`, and `verdict` is also null for a
  `not_evaluable` that no check answered. Only a
  check whose action went ahead or was allowed counts (it passed, the person's answer let it
  proceed, or an act or telling of its action followed with no authorization), and only checks under the newest one's definition digest. Several findings of a rule
  answer as `fail` over `not_evaluable` over `pass` over `not_applicable`; a rule the rules
  declare they do not measure, a limit left unchecked and a rule no finding names are `not_run`.
  The rule on what was recorded before a purchase has rules of its own:
  - A `not_run` entry has `not_run_reason: "older_tool"` when the check came from a tool that sent
    no `agent_effort`, so what was recorded before a purchase was not looked at.
  - A `pass`, `fail` or `not_evaluable` of that rule from another check stands over it; an older
    tool's `not_run` stands over `not_applicable`.
  - That rule also reads the deal's purchases: an action of class `money.purchase` or
    `booking.create` that is neither money received (`direction: in`), nor a failed payment, nor
    a return (`act` `return_used` or `return_unused`).
  - A check whose payment failed, and that no purchase followed, does not answer that rule once
    the deal holds a purchase. Neither does a check that a return cites: a return is not
    a purchase, so that check precedes none.
  - As an exception to `fail` standing over the other answers: of several counted checks of one
    action before a purchase, the latest answers the rule, so a check made before the notes were
    written does not fail the purchase for good.
  - Over several purchases the worst answer stands.
  - A purchase that no evaluated `asg/everyday/*` check of its action preceded makes the rule
    `not_evaluable`, with `not_evaluable_reason: "purchase_not_checked"`, unless it already fails.
    When the newest counted checks ran a pack version without that rule, `rules` has no entry
    for it.
  - When no such check ran at all, `rules` holds that entry alone and `ruleset_id` and
    `definition_digest` are null.
  - That lone entry is rule 28, `rule_id` `r28-record-how-the-purchase-was-chosen`,
    `asg/everyday`'s rule on recorded notes; it does not say which pack version.
  - With no purchase, that rule reads `not_applicable` with a null `verdict` when the deal is settled or cancelled, or
    when a payment of it failed, whatever its checks found, unless it is an older tool's `not_run`.
  A `fail` entry, and no other, also has `approval`: `given` (the person said yes to that very
  action and nothing of it went ahead without that yes), `missing` (an act or telling followed
  the check with no authorization: no yes before it, a yes to something else, a later yes, or a
  no) or `unknown` (the check did not ask). Over several failing checks of a rule, `missing`
  stands over `unknown` over `given`, and `verdict` names that check's record. What was done
  outside the deal's records is not seen.
  It is unsigned, and no counterparty, adjudicator or audit copy carries it.

  The `rules_check_input` record is on the holder's private rules book, `deal/<deal_id>/rules`.
  That book is never part of a copy of the deal, and nothing that shares a deal reads it. The
  record has no statement and exactly one payload, the JCS form of an object with these members
  and no others:
  - `deal_id`: the deal;
  - `nonce`: 32 fresh random bytes in lowercase hex, so that the record's digest, which the
    verdict carries, cannot be used to test a guess of the limits or History inside;
  - `input`: base64 of the exact bytes the checker read on its input, in the run whose findings
    the verdict seals;
  - `arguments`: the arguments after the executable, as the holder's rules-checker setting pins
    them (`profile update --rules-checker`);
  - `files`: for each file those arguments name, `{"flag", "bytes"}`: the flag that names it and
    base64 of the bytes the checker was given.

  The format is defined for capsule-engine's `guard check`, and for the same check under the rules
  plugin's name, `check --emit external-check-result/v0` (evidencebook#2720), each with no flags
  but `--pack`, `--limits` and `--unchecked-caps`. With these arguments, only `--limits` names a file. A holder seals no
  record for any other pin, and a reader refuses to replay one.
- **A later limit** (actionstate#3472). An `intent` sealed to change what an earlier intent of the
  same request says carries, in its block, exactly one ref, `{"rel": "replaces", ...}`: the digest
  of the latest intent earlier in the journal that waits for no yes: the limit in force before it, as
  section 8 reads the journal. A `deal_id` does not narrow what a change sets there. So two requests for a raise made one after the other, the first not yet
  answered, name the same one. Where the change is made for
  one deal it also carries that deal's `deal_id`. A change that serves more than one deal, or none
  yet, carries no `deal_id`. Two deals can start from one request, so the ref alone ties a change
  to no deal. A later intent
  made for one deal carries that deal's own `seller`, where an intent of that deal named one, and
  never one taken from the intent it replaces when that is another deal's. An agreement cites the latest later intent of its deal that waits for no yes when it is
  sealed: one a `confirm_limits` yes approved, or one that needed none. With no such one it cites
  the opening intent. A change that still waits for its yes is not cited, though a narrowing in it
  already applies (section 8). A retail admission keeps citing the intent its rules read. The
  opening intent carries no `refs`.
- An `intent` carries the required `verbatim_commitment`, a `sha256-jcs-nonce256` commitment.
- A buyer's intent MAY carry `seller` (evidencebook#1031): `key`, the seller's record key as the
  agreement that cites the intent names it in `counterparty_key`, or `null` for a seller with no
  layer; `name_commitment`, the `sha256-jcs-nonce256` commitment of the seller's name; and
  `domain_commitment`, of its domain, when the buyer has one. Only an intent whose `party_role` is
  `buyer` carries it, and the body without it MUST be valid under v0's closed `body_intent`. The
  record never holds the name or domain in the clear (x-deal-v0 PROFILE section 4): they and
  their nonces stay in the buyer's local store, and only an opening `{nonce, text}` tells the
  name to whoever holds it. The name is the buyer's record of the name the seller gave; it is not
  evidence of the seller's identity, and a reader draws it as the buyer recorded it.
- An agreement that cites an intent carrying `seller` MUST be the buyer's and MUST name the same
  counterparty: its `counterparty_key` equals `seller.key` (`deal.Store.Agree` refuses
  otherwise). With no layer both are `null`, so the key binds nothing and the seller is bound
  only by the agreement citing the intent.
- The agreement's citation of the intent is a digest and travels with the agreement. The intent
  record itself is a journal record, never sent, and also holds the buyer's limits in the clear
  (`max_total_minor`, `allowed`). It and the seller's openings travel only in the holder's own
  stand-alone keep copy (u561 item 3), as the bundle extension's `book.opening` (section 10;
  evidencebook#1174, door confirmed inside u561 item 3, ops u565). A counterparty copy and an
  adjudicator copy never carry either (u499, extended to x-deal-v1 by u561 item 5), and a copy
  for anyone else follows the no-PII preset (evidencebook#1058). A keep copy carried inside a
  settlement report (u553) is a copy for another reader of the same kind: it carries no
  `opening`, so its receipt names no seller. The report package refuses a receipt that carries
  one (`report.checkReceiptBundle`), whatever a verifier says of the member.
- `xdealv1.CheckAuthorizations` refuses a journal in which two records share a nonce or a
  `verbatim_commitment`.
- A record sent whole (an offer, a sent message, a decline, a cancellation, an approval statement;
  section 7) is exempt. Its content
  leaves with it, so its digest tells nobody anything the record does not.
- The citation stays a plain digest ref, and the lookup in the holder's journal is unchanged, as
  with `reason_commitment`.
- A journal record type whose digest a later version lets leave the holder MUST meet this rule
  too.

## 6. `seen`

Every deal-book record carries `seen`. It is `null` only when its author holds nothing counted
from the other side's deal book; otherwise it is the record id of the last record of that book
the author holds (the library's counted prefix), read when the record is sealed. So the
acceptor's agreement has `seen: null` and the offerer's names the acceptor's agreement. A deal
book of a counterparty with no layer has `seen: null` throughout. Journal records, the overlays
in the journal and `ruling` carry no `seen`.

## 7. Records sent whole

An offer, a sent message, a decline, a cancellation and an approval statement leave the shelf whole. Each is sealed twice: as a journal
book record whose payload commitment is the record digest, and as a standalone Capsule appended to
no log, with `action_id` `"<deal_id>/sent"` (for a `sent_message`, `"<conversation>/sent"`, since
there may be no deal yet), `action_type` `fyi`, no chain, no `references`,
no `evidence_record_header`, and the record as its payload, so its `agent_input_digest` is the
record digest. It travels as `{"record": <the Capsule>, "agent_input": <the record>}`, with
`public_key` for an ML-DSA signer (below). An approval statement's pair may also carry
`person_signatures`, person signatures beside the record as Person Signature v0 defines them
(agent-action-capsule `spec/person-signature-v0.md`, section 5); no other sent pair does. The
notice is the same record whoever signs it: a person signature is added beside it and changes no
member of the record or of its Capsule. No reader of this profile verifies one yet: one that names
the record's digest is reported as not checked, never as passed, and a member that names none as no
signature.

The Capsule in a pair carries two members beside its own: `signature`, its Producer Envelope, and
`key_id`. A writer writes both in lowercase hex; a reader takes `signature` in either case. A
signer is Ed25519, ML-DSA-65 or ML-DSA-87.

- **Ed25519.** `key_id` is the raw public key (32 bytes), and the pair has no `public_key`.
- **ML-DSA.** `key_id` is what AAC defines for it, the key's RFC 9679 COSE Key Thumbprint:
  SHA-256, or for ML-DSA-87 SHA-256 or SHA-384. The pair carries one more member beside `record`,
  `public_key`: the raw public key (1952 or 2592 bytes) in lowercase hex. A reader refuses the
  pair unless `key_id` is that key's thumbprint and the envelope verifies under it.

A reader refuses a `public_key` that is not an ML-DSA key, and, without one, an envelope that is
not Ed25519 under `key_id`. The signer it reports, and the key a deal record names a party by, is
the raw public key. A `public_key` the pair itself carries shows that the bytes are unaltered, not
who signed: who a party is still comes from the key the deal's records name, such as the key an
offer is sent to. A book pair and a report pair carry the same members.

The payment check below does not read an ML-DSA signed leg yet: AAC's settlement verifier takes no
ML-DSA key (action-state-group/agent-action-capsule#911), so it refuses such an offer's terms leg.

An adjudicator signs with Ed25519 for now: its signing key must be the key that checkpoints its
case books (§4), and checkpoints cannot be ML-DSA yet.

An offer whose terms have exactly one payment row (a recomputed row whose `owed` is exactly
`{"amount_minor", "currency"}` in a currency with a known `assetScale`) MUST carry, on its sent
Capsule only, the settlement terms leg as a top-level `settlement` member: `{"version": "0",
"leg": "terms", "sealer_role", "amount"}`. `sealer_role` is `payer` when the offer's `role` owes
that row, else `payee`. `amount` is the row's `owed` as `{"value": <amount_minor as a string>,
"assetCode": <currency>, "assetScale": <its scale>}` (`xdealv1.TermsLeg`; the sender passes it to
`SealSent` as `Entry.Members`). No other sent record carries a `settlement` member, and
`VerifySent` refuses an offer with one payment row that carries none. The price this puts at the
Capsule's top level is the offer's own terms, which `agent_input` carries beside it. The payment
check is `xdealv1.PaymentCheck`, AAC's `settlement.Verify` over the terms leg and the two sides'
legs. It is not run when the terms have more than one payment row. It runs on the payment's own
legs only: a refund or remedy leg (`reverses`, `remedy_for`) that cites the offer's terms leg is
not checked, and is listed as such (`not_checked`; a status row's `check_not_checked`), so a
refund never hides a mismatch in the payment it follows (Steven, evidencebook#722). A leg
superseded (`supersedes`) by a later leg of its side is not read, with one limit: a payment leg is
superseded only by a later payment leg of the same terms leg that AAC's verifier reads beside the
offer, never by a refund, a leg of another terms leg, or a leg the verifier refuses. A remedy that
is a payment is not counted until it has its own terms leg, which this profile does not define
yet.

`xdealv1.VerifySent` reads such a pair on its own: the Capsule's signature, that the payload is
the record whose digest is `agent_input_digest`, that the record passes sections 1 to 5, and,
given the offer, that `offer` cites it and the signer is the one section 5 names, and that an
offer with one payment row carries exactly its terms leg and that no other record carries a
`settlement` member. The pair does
not show the record's place in the sender's journal, nor when it was written: `at` is the
sender's word.

## 8. Authorization of acts

An act is a deal-book `perform` or `settle` that cites, in `check`, the check in its author's
journal that it rests on. A payer leg always cites one. A `perform` whose `act` is a return or a
receipt (section 5, "A return") MAY cite none; every other `perform` a producer writes cites one. x-deal-v0's authorization conditions
(x-deal-v0 §6, rules 5 and 6) hold unchanged, with that citation in place of v0's
`authorized_by`: the check is of the act's action (`pay` for a payment leg, `cancel` for a leg
that `reverses`, `commit` for a `perform`) and serves the act's deal; its verdict does not deny;
the verdict's first approval proceeds, is not a `confirm_limits` and was sealed no later than the
act; one approval authorizes one act; no journal record between the check and the act changes the
details; and the limits in force are those the journal's intents and confirmed proposals set, in
journal order. The journal is read in order and its `at` never decreases: a journal record whose
`at` is earlier than the record before it is refused. On a shelf whose journal is split by window, the journal
is its windows read in chain order, oldest first, and these rules apply across them: an intent or
a confirmed proposal in an earlier window still sets the limits in force.

The list of what a seller's agent must tell the buyer (`ordered_representations`, x-deal-v0 §6
rule 12) is fixed once the deal opens: no `confirm_limits` changes it. A statement it does not
name is authorized one at a time, by the person's approval of its own `represent` check, and a
later deal may open with another list.

`xdealv1.CheckAuthorizations(journal, acts)` checks them, refusing at the `authorization` stage,
and returns per act the record digests the person signs. A settle's leg travels in its Capsule's
`settlement` member, which the record does not carry, so rule 5's amount condition needs
`xdealv1.CheckActs`, which is the same check given each act's settlement member as well. A caller
holding the Capsules uses it. Where both the leg and the check carry them, the leg's asset code
equals the check's `currency`, and its settled amount equals the check's `amount_minor`; on a
`cancel` check that states no `amount_minor` and no `fee_minor` (or `fee_minor` 0), a refund leg's settled amount equals
its `cancelled_amount_minor` (a seller's outgoing cancel records the amount there); with a
`fee_minor` other than 0, who bears the fee is not recorded, so no amount is held, and `CheckActs`
says so (`AmountNotHeld`). A payer leg
settles its `amount`, and a payee leg settles `received` plus `receive_fee`; a payee leg that states no `receive_fee` is refused (0
when none was taken). Amounts compare as
integers at the larger scale, with `amount_minor` read at the currency's minor units. A checked
amount in a currency with no known minor units is refused. The record digests the person signs:

- the approval, when it is the person's own (approver `user` or `agent_card`): the person's
  signature over the approval's record digest. The record's Capsule is signed by the holder's
  record key, the agent's, which never stands for the person's.
- every `confirm_limits` approval whose confirmed proposal put in force the `allowed` a
  `standing_intent` approval relied on (`LimitApprovals`): the person's signature over each one's
  record digest. Without it the agent could widen its own limits and then approve its own act.
- the first intent a `standing_intent` approval rests on (`Intent`): the person's signature over
  its record digest (Steven, evidencebook#500, option b). Without it an agent could seal its own
  intent's `allowed` and approve acts inside it with no person's signature anywhere. A
  `standing_intent` approval with no intent before it in the journal is refused.
- the `standing_intent` approval itself, when its verdict's `rules` did not allow the act on their
  own (`RulesNotEvaluable`, read by `xdealv1.RulesUnevaluated`): the person's signature
  over the approval's record digest, as for their own approval, whatever the verdict's `result`
  says (u503; evidencebook#982). The rules did not allow the act on their own when their `status` is
  `not_evaluated`; when it is `evaluated` and the checker's own `verdict` is not `allow`; or when,
  whatever their `status`, a measured finding is `not_evaluable`. A finding is measured when it names its `check`, whatever
  reason the checker gave. A finding for a rule of the
  ruleset names its `check` unless it is `not_evaluable` and asks for nothing. That is so in two
  cases only: the ruleset declares the rule and no check measures it, or the check found a fact
  missing that the ruleset says is only recorded when missing. Neither moves the verdict. The
  engine's `deal_id_conflict` row, for a record that names two different deals, is not a rule and
  names no `check`; it holds the act through the checker's own `verdict`, which is then never
  `allow`. That reading is the sealer's claim, like every other `rules` member, since a sealed
  finding carries no reason. A sealer that drops `check` from any finding but these misstates
  it.

An act MUST NOT be relied on until the person's signature over each listed digest, from the
person's own key, is held. The signature travels beside the approval record, never inside it, so
it changes no record format; the member that carries it is defined in
Person Signature v0 (section 11), not here. The person's signature
certifies what the approval already says, no more: on a `user` approval, the person's own answer;
on an `agent_card` approval, that the person answered the card the agent composed, which, as in
x-deal-v0 §6 rule 6, is not consent in the person's own words.

An approval statement (section 5) authorizes nothing: no act rests on it, and it is not the person's
signature this section asks for, whether or not a person signature travels with it.

**The first-act gate** (Steven, `docs/design/461-deal-profile.md` §7.1 and §7.2). A party's first
`perform` or payer `settle` of a deal is refused until the counterparty's stamp proof covers the
counterparty's agreement, on both sides, whether or not the agreement names a witness
(`xdealv1.ReceiveProfile.GateAct`, over `CanAct`). A payee leg, a statement and any later act are
never gated. The offerer stamps its agreement at once when its first act waits on the acceptor's,
so the two never wait on each other. With a counterparty that runs no layer, the first act goes
ahead unguarded and is not refused (Steven, `docs/design/461-deal-profile.md` §7.2); the receipt
and the card say the other side sent no stamp proof, counted from the holder's receipt only.

## 9. Checks, stages and fixtures

A refusal names one stage:

| Stage | What it checks | Go |
|---|---|---|
| `canonicalization` | the text, the integers, the block's `canonicalization` | `Check` |
| `schema` | `x-deal-v1.schema.json`, and v0's `body_check` for a check | `Check` |
| `record` | sections 2 to 6 on one record | `Check`, `CheckSealed` |
| `agreement` | an agreement against its offer, a dispute or ruling against its agreement | `CheckAgreement`, `CheckDispute`, `CheckRuling` |
| `authorization` | section 8 | `CheckAuthorizations` |
| `sent` | a pair sent whole | `VerifySent` |

`fixtures/` holds the deal of Appendix A as positive fixtures, each with its expected record
digest (also in `fixtures/expected-digests.txt`), and `fixtures/negative/`, one record per check
above that the schema or the record checks can reach, each with the stage and the call that
refuses it. Every implementation of this profile MUST give each positive fixture its expected
digest and refuse each negative at its stage. The vectors in `testdata/deal-v1/` cover the
`deal_id` presence (`records/`), the decline and cancellation pairs (`decline/`) and the
authorization of acts (`authorization/`).

`check_profile.py` is the reference checker in Python, independent of the Go package. Run with no
arguments, it checks every fixture: each positive at every stage and against its expected digest,
the agreements, the dispute and the rulings against the records they are read against, each
positive book's `seq`, `prev` and `agreement_ref`, and each negative refused at its stage with its
text. It ends "ALL OK"; without `jsonschema` it skips the schema stage, lists the negatives it could
not run, and ends "OK, reduced coverage". Given files, it checks each record on its own. It does
not check the authorization of acts (section 8) or a pair sent whole (section 7): the Go package's
vectors in `testdata/deal-v1/` do.

## 10. The sealed deal report

A v1 deal seals no Evidence Result (evidencebook#485). A receipt page reads one sealed report
instead: a snapshot the holder signs of each row's status as it computed it at `as_of` from what
it held, so a page displays it and never recomputes it (design note §9). It is v0's report
Capsule (`action_id` `capsulectl-deal-report`, payload `type` `deal_report`) with `profile`
`x-deal-v1`. It is always standalone: appended to no book, read by no status input, cited by no
record. `xdealv1.BuildReport` computes a copy and `xdealv1.StatusProvider.Report` computes one
from a shelf; the vectors are in `testdata/deal-v1/report/` and `testdata/deal-v1/settled/`.

- **Members.** `as_of`, `deal_checkpoint`, `pack_digest`, `start` (Start's result at `as_of`),
  `settled`, `rows_state` and `rows` (each agreed row's rowstatus result at `as_of`, its `check`,
  its `late` statements and disputes, its effective ruling and the records it relied on), and
  `rests_on`, as design note §9 gives them. A page shows them as they are.
- **The payment legs.** A payment row's `relied_on` also lists each settle leg
  `xdealv1.PaymentCheck` read for the row, after the records it lists otherwise and once each; a
  leg the check excluded, or a check not run over legs, adds none. A page shows each leg's
  settlement member as recorded, found by its `relied_on` id in the bundle extension below; it
  picks no leg, and `check` stays the only verdict.
- **The legs the payment check does not read** (actionstate#3473). A payment row's `relied_on`
  also lists, after the legs `xdealv1.PaymentCheck` read and once each, every refund and every
  remedy that is a payment of that row: each `settle` record of either side's book the check
  lists in `not_checked` (section 7: a leg with `reverses` or `remedy_for` that cites the offer's
  terms leg and is not superseded). A leg is listed only when it is signed by the key the
  agreement names for its side and is of this deal, and, for a refund, when its `reverses` names
  a payment leg of its signer's own book under the same terms leg, which the row then also
  lists; any other such leg is listed nowhere.
  A refund that the row already relies on as its remedy, because it states the row, or because
  it is a named record of the terms, stays listed for that reason, with or without the payment
  leg it reverses; a verifier does not refuse it, and a reader shows it as it did before this
  rule, not as "not checked". In a copy that carries no offer, a verifier cannot read the
  terms' names: there the first carried record with a mark that every row lists is read as a
  named record. A listed leg is the record of the side that signed
  it: a reader shows it as that side's own statement and as not checked; the copy carries no mark
  for this, the record's `reverses` or `remedy_for` says it. The payment check read none of it
  and `check` is unchanged. It never counts as money returned to the holder, and no status,
  headline or total reads it as such, until the holder's own book holds its own record of
  receiving it (a payee leg that reverses the holder's payer leg, `creditRefund`). Because
  `relied_on` is the same on every copy (the bundle extension below), the counterparty's, audit
  and adjudicator's copies carry or withhold such a leg, and the parts of it each copy shows,
  by the same rules as the holder's other relied-on records. A verifier from before this rule
  reads a copy that carries such a leg as valid, since the leg is an ordinary relied-on pair.
- **Refunds where the check reads no leg** (actionstate#3852). The check reads no leg when the offer
  has no payment row or has several, and this rule changes no row's `check`. Every row with an
  amount owed then lists in `relied_on`, once each, every refund of a payment the row's `owed_by`
  side made, with the payment leg it reverses, and every remedy payment (a `settle` with
  `remedy_for` and no `reverses`) whose `remedy_for` names a row of the offer. No record says which
  of two such rows a refund is for, so each of them lists it; it is one refund and one record,
  however many rows list it, and a reader that adds up refunds counts it once. The conditions are
  those of the rule above, with the Capsule id of the offer as sent standing for the offer's terms
  leg. Who paid is read from the reversed leg's `leg` and the side whose book holds it, never from
  the refund's own `leg`. This rule lists no `settle` whose settlement member does not state both
  `leg` and `status` as text. A holder that does not hold the offer's sent pair lists nothing under
  this rule on any copy, since it cannot read which terms a leg answers; a row still lists what its
  statement, the records it names and its remedy already list. A verifier checks a listed leg as
  under the rule above, from the pairs the copy carries, whether or not the copy carries the offer.
  A verifier from before this rule reads such a copy as valid.
- **Records kept and not counted** (`not_counted`). A received record past `seq` 1 counts only when
  it follows the record before it in its sender's book: its header cites that record, its `prev` is
  that record's record digest, and its `agreement_ref`, where it carries one, is the record digest
  of the agreement that book opens with. A book is counted from `seq` 1 without a gap. `not_counted`
  lists, rising by record id, each record of this deal the holder holds, signed by the counterparty
  or the adjudicator its agreement names, that fails one of the three checks below, as `{record_id,
  why}`; the member is absent when there is none. `why` is the text of the first that applies:
  - the record at `seq` 1 of its book is held, and the record's `agreement_ref` is not the record
    digest of that one: "kept, but not counted: this record names a different agreement, not this
    deal's; keep the file, and if there is a dispute, show it to the referee";
  - the record its header cites is held, and its `prev` is not that record's record digest: "kept,
    but not counted: this record does not follow the record before it in the other side's book; keep
    the file, and if there is a dispute, show it to the referee";
  - the record its header cites is held and is itself listed: "kept, but not counted: it follows a
    record in the other side's book that is itself not counted; keep the file, and if there is a
    dispute, show it to the referee".
  A record is not listed only because an earlier one is not yet held. The holder keeps a listed
  record, no row relies on it, and no copy carries it in `relied_on`. A verifier refuses a report
  whose `not_counted` is not in rising record id order or gives another `why`, or whose rows rely on
  a listed record, and it refuses a copy whose `relied_on` carries one, whether or not the report
  lists its rows. A verifier from before this member refuses a report that carries `not_counted`,
  and so the copy that holds that report, because its report reader accepts no member it does not
  know; a report with no record to list has no such member, and that verifier reads it as before.
- **What a page must not misread** (Sherlock2, evidencebook#526 and #528):
  - `rests_on.counterparty_kind` is the status value's, the class the one payer `settle` record
    that carries `counterparty_class` states, as the buyer's own statement and not as checked by
    anyone; it is null while no record states it, or two or more records (by record digest) do, whatever classes they state, and a
    page shows "not stated"; a page shows a stated value as the buyer's statement.
  - `rests_on.counterparty.fork_at` is the position of a fork in the counterparty's book the holder
    holds evidence of; a page says "the other side's book forked at N". A fork at the first record
    counts nothing of that book, so the holder reads the branch its own book names as received (its
    records' `seen`), the one an adjudicator reads (`GatherCase`): the deal both sides signed starts
    from it, `counted` is that branch's length and `fork_at` stays 1 (Steven, evidencebook#878;
    `counted` confirmed by Sherlock2 on evidencebook#892).
    An acceptor's agreement names nothing, so an acceptor reads the branch its later records name.
    A holder whose book names none of the held records reads the one first record it holds, when it
    holds only one (the fork then shows only in a later record's `prev`). When it holds two, it reads
    nothing: the deal reads awaiting before agree_by and not started after, for an offerer too, and
    the fork is shown with `counted` 0.
  - `rests_on.counterparty.conflict` is present only when the other side signed a second agreement
    for the same offer (evidencebook#2240), and states a fact, not a charge (a restored store can
    cause it): `{basis, agreement, others}`. `basis` is `first_received` (the report counts the
    agreement the holder received first) or `named` (the holder's own records name the counted
    agreement and it is not the first received); `agreement` is the counted agreement's record id,
    left out when nothing of the selected book counts (a fork at its first record, `counted` 0);
    `others` lists each other agreement by `log_id` and `record_id`, in log id order, the lowest
    record id when a fork holds two at the first position. It is separate from `fork_at` (two
    versions of one book; this is a second book), and start, rows, counts and the payment check do
    not change. A verifier decodes the report strictly, so one older than this member refuses a
    report that carries it; a report without a second agreement is unchanged. A page says: "The
    other side signed a second agreement for this offer. This report counts the first." (`first_received`),
    "... This report counts the one your own records name." (`named`), and, with nothing counted,
    "The other side signed more than one agreement for this offer. This report counts none of them."
  - An agreement of the other side that does not name the holder (`counterparty_layer` true and
    `counterparty_key` the key that signed the holder's own agreement) is not the other side's
    agreement of this deal: nothing of its book starts the deal, is counted or reads as stamped.
    `rests_on.counterparty_refused` then says why, `names_another`, `names_no_one` or `not_traced`, and is absent
    otherwise. When more than one agreement of the other side is held, the first received
    and the one the holder's own records name (`rests_on.counterparty.conflict`) must both name
    the holder: if either does not, none counts and the member is present; otherwise the member
    is absent. `rests_on.counterparty_refused` gives the reason of the first received if that one
    does not name the holder, otherwise of the one the holder's own records name. `not_traced`: a record that the holder's own records name cannot be followed to the first
    record of its branch, and the records held do not settle whether that first record names the
    holder. They settle it where the named record's `agreement_ref` is the digest of a first
    record held. Another reason above that is known is said before it. A report that
    refuses has no `rests_on.counterparty`, so no `conflict`. A verifier older than this member
    refuses a report that carries it. The holder cannot agree on such an agreement either.
  - `rests_on.counterparty_proof` reads the counterparty's layer and the held proof together:
    `held`; `not_yet`, a layered counterparty whose proof has not arrived; or `no_layer`, a
    counterparty that sends no stamp proof, which a page words as
    `docs/design/461-deal-profile.md` §7.2 does: the other side sent no stamp proof, counted from
    our receipt only.
  - A row's `remedy` is `not_counted` when its ruling orders a payment (a refund): no payment
    remedy is counted until the profile defines its terms leg, so the report never says such a
    remedy is due or not honoured. A page shows "remedy is a payment, not checked". The deal is not
    settled while one is. `remedy_made` says the owing side's book holds a remedy for the row,
    ruled or not, and that record is in the row's `relied_on`.
  - A refund after a concession settles: an `agreed` row whose value is `not_met` counts toward
    `settled` only with `remedy_made` (Steven's SH-16 ruling). A ruled refund does not settle yet,
    because the ruling sets an amount and a date the report cannot check until the remedy's terms
    leg is defined.
  - `disputes` lists one entry per `dispute` record, with its outcome. `rulings_unnamed` (absent
    at zero) counts the adjudicator's counted rulings the holder holds that neither book names; a
    page shows "ruling held, unnamed" beside an `open` outcome. `challenge_decisions_unnamed` (absent
    at zero) sits beside it and counts the decisions neither book names.
  - `status_fact` is null before the book's first status fact, else whether that fact is the
    status computed now. A page never presents a fact that is not current as the deal's status.
- **What it rests on.** A report is computed from what the holder held at `as_of`: no record it
  rests on is timed after `as_of`. From a shelf, it rests on the holder's book at its latest
  checkpoint, which covers the whole book; making a report writes nothing, the journal included.
- **A copy's checkpoint time** can be rounded down to the minute, so it can be up to a minute
  earlier than a record the checkpoint covers. The records' own times are not rounded to the
  minute. Every copy that carries the signed records holds those times, the audit copy included.
- **Audiences.** `keep` and `counterparty` copies list the rows. An `adjudicator` copy names its
  `referee`, has `rows_state` `withheld` and no rows, and carries neither the counterparty's
  prefix, the witnesses, the disputes, `rulings_unnamed` nor `challenge_decisions_unnamed`.
- **The audit copy** (evidencebook#1058). An `audit` copy is for an outside reader who is not a
  party, such as an external audit. Its report is the `counterparty` copy's with no witness
  evidence (u219): it names no `witnesses` and no `referee`, and every `relied_on` entry has
  `time` `null` and `witnessed` `false`, because the copy withholds the time, which its audience
  says; a page never reads them as "not witnessed". `xdealv1.VerifyReport` refuses an `audit`
  report that names a witness, a referee or a witnessed time. It is never full and never carries
  the counterparty's half. It carries no personal detail as a structured member: x-deal-v1
  records hold a party's name, contact and addresses only as commitments (section 5), and no
  opening, intent or witness receipt travels. A free-text member of a signed record, such as the
  offer's `item`, travels as it was signed; the host's share gate refuses a copy that would carry
  any personal value the holder holds (capsulectl's `deal report --share audit`). It carries the
  offer only when the offer names no `ask`: `ask.url` is a way to reach the offerer, a contact,
  and the signed offer travels whole or not at all, so an audit copy of such a deal shows no item
  or quantity, and a page drawing it says why (capsule-viewer's receipt module; Sherlock2's
  ruling on evidencebook#1058). `xdealv1.VerifyReportBundle` refuses an audit copy that carries
  such an offer. The parties' keys, the agreement's `rules_url` (the adjudicator's published
  rules) and the witnesses' URLs in the signed agreement stay: they are not personal, and the
  keys let a reader link a party across copies, which the copy does not prevent. A payment leg's
  `payment_ref` (a rail reference such as a payment hash, or a merchant order number and its origin)
  is a member of the signed settle record, which travels whole as in the counterparty's copy, so an
  audit copy of a paid deal carries it too; it is not a personal detail, and like the keys it lets a
  reader link the payment across copies. The host's share gate scans the copy with it blanked by
  structure, so a card number there, or a held value elsewhere, still refuses the copy
  (evidencebook#1120; the owner's ruling, 2026-11-28).
- **Verifying a report.** `xdealv1.VerifyReport` reads a report against its deal's first record,
  the agreement at seq 1 of the holder's deal book. Among its checks (design note §9, "Verifying a
  report"), it refuses a report not signed by the key that signed that record, and a row whose
  `ruling.against` is not `buyer`, `seller` or `null`. A report that passes shows who signed it,
  not that its rows are correct. The vectors are in `testdata/deal-v1/report-verify/`.
- **A provisional ruling and the ruling digest (`ruling.final`, `ruling.digest`).** A row's
  `ruling` is the effective ruling of a ruled row (never a `challenge_decision`'s replacement), with `final` true, or, on a row that is reached
  and not ruled and whose case book holds no final ruling and no conflicting final rulings, the
  latest ruling in case-book order that is not marked final, with `final` false: a provisional
  ruling, which a page labels provisional and never shows as decided. A provisional ruling leaves
  the row's `status` and `remedy` as rowstatus gives them, since it is not applied. The one exception to
  "a ruled row with `final` true" is a ruling not known to count with a backup named (above): the report
  shows it with `final` true on a row that is not `ruled`. `VerifyReport` refuses that today, as
  backups are not built yet; it changes with them. `digest` is the
  ruling's record digest (section 2, "Digest"), the one a challenge names and the same on both
  parties' receipts; `record` stays its record id. A report writes `digest` on every ruling; one
  built before it (evidencebook#2550) carries none on a final ruling, and a reader never shows
  `record` as the digest. `VerifyReport` refuses `final` true on a row that is not ruled, `final`
  false on a ruled row, a provisional ruling with no `digest`, and a `digest` that is not 64
  lowercase hex. A verifier from before the member refuses a report that carries it, since a
  report is read strictly; Go, Rust and Python write and check it alike (Rust within its frozen
  reader: see `ruling.challenge_by` below).
- **The adjudicator's independence (`ruling.independence`).** A ruled row's `ruling` may carry the
  member `independence`, whose one value is `"shared_operator"`: the producer's finding, at the
  time it built the report (`capsulectl deal report --ruling`), that the ruling's adjudicator key
  is a party's key or is bound to one by a controller binding that verifies at the ruling's
  stamped time (`xdealv1.SharedOperator`). It is the producer's finding, not one a reader can
  recompute from the report, and not one the adjudicator declares. With no such finding the member
  is absent: a report never says a ruling is independent. `VerifyReport` refuses any other value.
  (evidencebook#1186; the Rust and Python ports are frozen and do not compute it, evidencebook#782: Python's `verify_report` accepts the member with the same closed value, Rust's strict reader refuses a report that carries it.)
- **The challenge deadline (`ruling.challenge_by`).** A row's `ruling`, final or provisional,
  carries `challenge_by` as that ruling carries it (section 5, evidencebook#2000), and the member is
  absent when that ruling has none, so a report of a ruling without it is unchanged. A page shows it as the
  adjudicator's deadline for challenging that ruling. With no member, a page shows no date and says
  the adjudicator sets the deadline and this copy does not show it; it never shows the row's
  `window_end`, the end of the dispute window, as that deadline. `VerifyReport` refuses a
  `challenge_by` that is not RFC 3339 UTC to the second with `Z`. A verifier from before the member
  refuses a report that carries it, since a report is read strictly. Go and Python write and accept
  it from evidencebook#2006 on; the frozen Rust port (evidencebook#782) refuses a report that
  carries it, so a report whose ruling, final or (from evidencebook#2550) provisional, states a
  deadline verifies in Go and Python only.
- **The ruling's finality (`ruling.finality`).** A row's `ruling`, final or provisional, carries
  `finality` (`final` or `provisional`): the producer's finding of that ruling's finality as of the
  report's `as_of`, as the History card counts it (standard-history-v0 section 16.1). It is read from
  the ruling's `final` mark and `challenge_by`, from the decision on each challenge (section 5,
  `challenge_decision`), and from the time each challenge made to it was
  witnessed or first stamped, which the status value holds and a page is not given; it is not
  recomputed from the challenge's own stated time. It is the finding of whoever made the report,
  as of `as_of`: a reader cannot recompute it from the report alone, so a page shows it and never
  derives it. A ruling not marked final states `provisional`. Every ruling of a report built from
  evidencebook#2593 on carries it, so an absent member means an older report, whose page may keep
  its own derivation (an adjudicator's copy lists no rows, so it has no member to read).
  `VerifyReport` refuses a value other than `final` or `provisional`, `final` on a ruling not
  marked final, and `final` when the ruling has a `challenge_by` and `as_of` is not a UTC time after it; it
  checks nothing else, as it cannot. A verifier from before the member refuses a report that
  carries it, since a report is read strictly; the member ships in the release that carries the
  ruling digest (evidencebook#2556), so older readers break once. Go and Python verify it (Rust checks the word and the mark), and the
  Go, Rust and Python producers state it, each from the ruling's mark, challenge_by and the held time of each challenge.
- **No close.** The payload has no `lifecycle` and no rules verdict. A page's deal-level line is
  `start.state` and, for a started deal, `settled`.
- **The bundle extension.** A bundle that carries a v1 report carries the extension `x-deal-v1`:
  `{"sealed_report": "<the report Capsule's id>", "book": {"agreement": <pair>, "relied_on":
  {"<record id>": <pair>, ...}, "offer": <sent pair>}}`, each pair but the offer a book pair
  `{record, header, payload}` (and, for an ML-DSA signer, `public_key`; section 7). `agreement`
  is the holder's deal book record at seq 1; `relied_on` holds every record the holder's rows rely
  on at `as_of`, whatever the copy's `rows_state`, so the owner's (`keep`), counterparty's, audit and
  adjudicator's copies carry the same records, and `{}` when no row relies on one. A bundle for
  anyone else carries no report and no extension. `offer`, on a keep or counterparty copy, on an audit
  copy only when it names no `ask`, and not carried on an adjudicator's copy (unruled), is the offer the agreement cites as its sent pair `{record,
  agent_input}`, with `public_key` for an ML-DSA signer (section 7), as the holder holds it: it gives a receipt the item, quantity and
  price (Steven's u561; evidencebook#1065). `opening`, on a holder's stand-alone keep copy of a
  buyer whose agreement cites an intent that names the seller, and on no other copy, is
  `{"intent": <the intent record>, "seller": {"name": {"nonce", "text"}, "domain": {"nonce",
  "text"}}}` (evidencebook#1174; u561 item 3, ops u565): `intent` is the journal record itself,
  `{"x-deal-v1": <block>, "body": <body>}`, bound to the agreement by its record digest alone
  (the agreement's `intent` ref cites it; the record carries no signature of its own), and each
  opening is the `{nonce, text}` of the intent's `seller.name_commitment` and, only when the
  intent has a `seller.domain_commitment`, its `seller.domain_commitment`. The intent holds the
  buyer's own limits in the clear, which is why no other copy carries it. A reader that gets one
  checks, with `xdealv1.VerifyReportBundle` (`verify_report_bundle` in Rust and Python), that the
  copy is a keep copy, the agreement is the buyer's and cites the intent's digest, the intent
  passes section 9's checks, is a buyer's intent that names a seller, and that seller's `key`
  is the agreement's `counterparty_key` (both `null` with no layer); that each nonce is 64
  lowercase hex and each opening hashes to its commitment; and that a domain opening is carried
  exactly when the intent commits to a domain. It draws the opened name as the buyer recorded
  it, never as evidence of the seller's identity, and fills no name a copy does not carry. The
  host builds and seals the bundle;
  `xdealv1.StatusProvider.ReportWithBook` returns a report and its book from one snapshot.
  `xdealv1.VerifyReportBundle` reads a report with its extension (design note §9, "The payment
  legs and the bundle extension"): among its checks, each pair is signed by a party of the
  agreement, the holder's and the counterparty's sit in the book or counted prefix the report
  says it rests on, when the rows are listed, the pairs are exactly the records they rely on, and
  an offer passes `VerifySent`, is the propose the agreement cites and is signed by the offerer.
  An adjudicator's records have no log bound, and an adjudicator's copy, which names no
  counterparty prefix, binds the counterparty's records to one log only; in a copy that lists no
  rows, nothing ties the pairs to rows. Rust has `deal::v1::verify_report_bundle` and Python
  `actionstate_deal.v1.verify_report_bundle` (evidencebook#598). The vectors
  are in `testdata/deal-v1/report-bundle/`.
- **The holder's own words** (actionstate#3405). The holder's own copy (`keep`), and no other,
  may carry `book.words`: `{"checkpoints": [...], "lines": [...]}`, the text the holder said, for
  the records that keep only its commitment: the intent the agreement cites (`verbatim_commitment`)
  and each approval of this deal, or a `confirm_limits` approval whose one `approves` ref is the
  cited intent (`said_commitment`). An approval record that says no is carried like one that says
  yes. Both commitments are `sha256-jcs-nonce256` (display profile §7.1). A line is
  `{"checkpoint", "record_id", "record", "header", "capsule", "inclusion", "openings"}`: the
  holder's journal record, the header whose `payload_commitments` is exactly that record's digest,
  the Capsule that commits to the header, its inclusion under the checkpoint at index `checkpoint`,
  and one `{"member", "nonce", "text"}` opening. A checkpoint is a journal checkpoint signed by the
  agreement's `checkpoint_key`, the key that checkpoints the book the copy rests on: a record the
  journal's checkpoint under that key does not cover is not carried, and a page then says its words
  cannot be shown. On a windowed store each window's journal has its own checkpoint. A reader takes `checkpoint_key` from the
  agreement in the same copy, after checking that agreement's signature. `header` and `capsule` carry
  no other deal's records: the Capsule carries no `signature` or `key_id`, which its id does not
  commit to. The member, its lines, proofs and openings state every member of theirs, none
  `null` (a `words` member that is itself `null` reads as left out, as `opening` does); a proof's `leaf` names the leaf format of the log it comes from: left out or `cll-02` for the
  CLL -02 leaf, `mmr-profile-01` for the MMR profile leaf. A reader checks the proof in the
  format named. Any other value, the empty string included, it does not check: it does not accept
  the copy, and it may report the value as one it does not know. A proof from a log with the MMR profile leaf that leaves
  `leaf` out, or names `cll-02`, fails that check, so a writer names it there. A reader
  (`VerifyReportBundle`, `verify_report_bundle` in Rust and Python) checks all of it and refuses the
  copy when any line fails. A copy of another audience that carries the member, and a receipt that
  would, are refused. A reader older than the member refuses the copy by its name. A page that draws
  the words says: "This is your request at the start and your answers on this deal, as your agent
  noted them. If your limit changed later, that change and your yes to it are not on this copy." A page
  writer that cannot embed a line's text (one holding the mark of one of its own slots) leaves that
  line off its page and says that one line cannot be shown here; the copy file carries it. Where the cited intent carries
  the limit as a number (`max_total_minor`) with its currency (`asked.currency`), and the agreed
  price is above it in that currency, the page also says at the price: "The price is above the limit noted here. If you
  agreed to a higher limit later, that change and your yes are not on this copy." Without both
  members, the general sentence stands alone. The words are the holder's
  record of what they said; they are not evidence of who said them. The vectors are in
  `testdata/deal-v1/own-words/`.
  **A later limit on the own copy** (actionstate#3472). `book.words` may also carry this deal's
  chain of intents: every later intent that carries this deal's `deal_id`, the line of every
  `confirm_limits` approval whose one `approves` ref names one of them, yes or no, and the opening
  intent where the agreement cites it or one of those later intents names it. A raise with this
  deal's id is so shown with its yes, though the limit it replaced belongs to another deal; only
  that other record stays off. A reader takes a later intent as this deal's only when its `deal_id`
  is this deal's. Where its `replaces` ref names a carried intent, that intent MUST be the latest
  one carried before it, in journal order, that waits for no yes; where it names a record the copy
  does not carry, the copy shows a gap there. A chain is carried only with the intent the agreement cites: where that one cannot
  be carried (above), no later intent is, and the page says its words cannot be shown.
  `book.words` MAY carry `limit_changed_outside`: `true`, and no other value. A change left off
  helped set the limits this deal ran under when section 8 read its limits for one of this deal's
  checks or acts, or when a shown raise of this deal replaced it, since the raise was measured
  against it. The holder's tool writes the member for a change of the first kind. A page says "Your limit was also changed outside this deal. This copy doesn't show that
  change." when the member is there, or when a shown raise names a record the copy does not carry, a raise being
  shown only by a `confirm_limits` approval of it that says yes and took effect (section 8: a no,
  or a yes to a request a later one had replaced, raises nothing). A gap left by a change that
  needed no yes says nothing by itself. Where a shown raise names a record that
  is not on the copy a reader can see the gap; otherwise only the holder's own tool knows, so a
  copy without the sentence does not prove there was no other change. A page shows the time of
  each yes (the approval's `at`), and says so when that time is after the agreement's `at`, or
  after the `at` of a payment record of the deal: such a yes came after what it is shown beside.
  No other copy, no record sent and no deal-book record carries a later intent, its approval, their
  words or `limit_changed_outside`: no limit reaches the counterparty.
  Test case: two open purchases, deal A "up to $50" and then deal B "up to $30"; shop A asks $65
  and the person says "yes, up to $70". The raise carries A's `deal_id` and replaces B's limit. A's
  copy shows the raise and its yes, carries no record of B, and says the limit was also changed
  outside this deal. It is run with the raise before A's agreement, which then cites the raise, and
  after it, where the page also says the yes came after the agreement.
  Nothing writes a later intent or `limit_changed_outside` yet.

- **The counterparty's half** (evidencebook#850; Sherlock2's ruling on evidencebook-skills#242,
  confirmed for this object in
  https://github.com/action-state-group/evidencebook/issues/850#issuecomment-7156504017). The holder's own copy (`keep`), and no other,
  may carry the bundle extension `x-deal-v1-counterparty-half`: `{"bundle": <Evidence Bundle>,
  "stamp_proof": <stamp proof>}`. It is the object the holder's History card reads for "stamped
  by both": the counterparty's agreement, the record at seq 1 of its deal book, and the stamp
  proof it sent that covers it. `bundle` is an Evidence Bundle of the counterparty's deal book,
  rooted at that agreement and anchored on the book checkpoint the stamp proof carries, built by
  the holder from the records it received (`evidencebook.ForeignBundleWithKeys`): every record up
  to that checkpoint is carried, and only the agreement's header and payload are disclosed. A
  bundle carries no ML-DSA key: a reader checks an ML-DSA signed agreement under the
  `counterparty_key` of the holder's agreement.
  `xdealv1.HeldCounterpartyHalf` builds it from the holder's shelf, from the largest held proof
  that covers their agreement (as the card reads it), and gives none when the counterparty keeps
  no book, no such proof is held, or a record it covers is no longer held. A half is carried only
  once it verifies. `xdealv1.VerifyCounterpartyHalf` reads it against the holder's agreement (the
  extension's `book.agreement`): the bundle verifies in full on a checkpoint signed by the
  checkpoint key their agreement names; its root is the first record of that log, an agreement
  of the holder's deal and offer, of the other role, signed by the counterparty key the holder's
  agreement names; the stamp proof verifies under the same checkpoint key on the shelf log their
  agreement names, is of their agreement, and its book checkpoint is byte for byte the bundle's
  anchor. Their agreement must also name the holder: `counterparty_layer` true and `counterparty_key`
  the key that signed the holder's own agreement. A copy that carries one that does not is
  INVALID.
  - A half that passes shows that the counterparty signed this deal's agreement and stamped it
    in its own book. It does not show that they confirmed any later record (their close,
    settlement or report), and a page never words it as a countersignature, which is another
    party's signature over the bundle (countersign/v1). The copy speaks as of their checkpoint: a
    fork of their log found later is not visible in it.
  - An x-deal-v1 reader treats a copy whose half does not verify, or that carries one and is not
    the holder's own copy, as INVALID, since the holder assembled it, and reports a half that
    verifies as such. `capsulectl deal verify --bundle` does this from the capsulectl change of
    evidencebook#850 (part 2), which reports `counterparty_half` as `verified` or `failed` and
    gives no `counterparty_half` member for a copy without one. The kind is a private,
    unregistered `x-` kind (AAC REGISTRY §14), so a neutral bundle verifier leaves it
    uninterpreted and does not enforce this. Anyone holding the copy can strip the half; the
    copy then reads as one without it.
  - The witness receipt for the holder's own checkpoint, the other part of the #242 ruling, is
    not this extension (evidencebook-skills#242).
  - Go only for now (docs/PORT-PARITY.tsv).

- **The full adjudicator copy** (evidencebook#861, `docs/design/861-four-books.md`). An
  adjudicator's evidence request for a deal names the derivation `deal_adjudicator_copy/1`
  (`xdealv1.DerivationAdjudicatorCopy`) and the subject `{"correlation": "<deal_id>"}`. It has no
  selective form: the party answers with its full copy or refuses. An agreement that names an
  adjudicator agrees to answer its `deal_adjudicator_copy/1` request in full. A party that refuses
  or does not answer leaves the case to proceed without its answer: its book is read only from the
  copy the other side holds and any copy it opened the case with, and a ruling may go against it,
  but only on records it signed itself (evidencebook#898; `docs/design/861-four-books.md` §3.1 and
  §6). The full copy is an adjudicator's copy whose extension's `book` also carries `records`,
  every record of the party's deal book by record id, and `received`, `{"log_id", "records",
  "proofs"}`: every record it holds from the other side's deal book for the deal that chains from
  seq 1 (both branches of a fork it holds), and the stamp proofs it holds from the other side for
  that log that those records recompute. A party that holds none of the other side's book sends
  `{"log_id": "", "records": {}, "proofs": []}`, so "not held" stays apart from "not shown".
  When the other side signed a second agreement for the offer and the party holds that book too,
  the `book` also carries `received_other`, a list of `{"log_id", "records", "proofs"}` of the same
  form, one per other agreement book, in rising log id order (evidencebook#2240): `received` stays
  the book the party counts, and a case is never gathered from `received_other`; it lets the
  referee read both books whichever one the party's own records name in `seen`. A `seen` may name a
  record of either; every other check above holds for each book. The member is absent without a
  second agreement, and a verifier older than it refuses an answer that carries it.
  Beside the bundle it sends its deal book's facts, each with its stamp proof, link opening and
  the witness receipts held for that proof's shelf checkpoint (`evidencebook.BookEvidence`), and
  no status opening. The private floor and the agent claims are journal records, so a full deal
  book carries neither (Steven's rulings on capsule-cli#286 and evidencebook-deal#207 unchanged).
  `xdealv1.StatusProvider.ReportWithBook` builds it (`ReportCopy.Full`), `xdealv1.VerifyFullCopy`
  checks it (and `VerifyReportBundle` applies the same checks to any copy that carries `records`):
  the records chain from the agreement to `rests_on.own`; the received records are the
  counterparty's, of this deal and offer, and chain from seq 1; every own `seen` is a received
  record; every held proof is the counterparty's and recomputed by the received records. The
  earlier selective copy that opened a case is kept beside the full answer.
- **Gathering four books** (`xdealv1.GatherCase`). The adjudicator reads each side's book from its
  own full answer, its case-opening copy, and the copy the other side held, and checks each
  answer's book facts (`evidencebook.VerifyBookEvidence`): each fact's book checkpoint is
  recomputed by the answer's records, and each link opening names a record the answer's held copy
  carries at that position. The branch of a held copy read is the one the holder's book names as
  received. Where two sources of one side hold different records at a position, the side's book
  forked there: the copy the other side held governs, both are kept, and `fork_at` records it
  (Steven's ruling 3, `docs/design/861-four-books.md` §6). Otherwise the longer source is read,
  but never past a fork the held copy does not reach: there no branch is shown as received (the
  holder received both branches and named neither, or the side's own copies differ beyond what the
  holder holds), so the book is read only up to the position before it and the rest is kept as
  fork evidence. Each record read is timed by its signer's own stamps and by the holder's linking
  facts, the earlier of the two, and the case says which timed it ("time from the other side's
  held proofs" for the second). A received stamp proof carries no witness receipts yet (design
  note 461, Q8), so a silent side's records are timed by the holder's facts only. A shelf
  checkpoint in a fact's evidence times a record only through that fact, so leaving out a fact or
  a receipt can make a time later, never earlier. The vectors are in
  `testdata/deal-v1/case-gather/`.

### The dispute copy (`dispute`; proposed, actionstate#3542)

Nothing reads or writes this yet. The Go, Python and Rust readers ship before anything writes it.
The rules of this subsection are numbered so that each can be checked. For the `dispute` audience they replace this section's report and bundle rules on which rows are listed, which records every row relies on, when the offer is carried and which payloads the bundle holds.

*The audience and what it can carry*
1. `dispute` is an audience: a copy the holder makes for one named reader and one reason and side. It is never a full copy and MUST NOT read as complete.
2. A `dispute` copy carries deal-book records of one deal and, when the yes names it, the sent offer the agreement cites, whole, where copies carry it today. It carries no other journal record than the yes of rule 3 and those in `book.attachments` (rules 19 to 27), no opening of any commitment outside `book.attachments`, no document, and no `book.words` or `book.opening`. A fact that needs something not carried reads "not evaluable from this copy".

*The yes*
3. `disclosure_yes` is a journal overlay record type and carries `deal_id` (section 3). An `approval` MUST NOT serve as it, and it MUST NOT serve as an `approval`. It is a journal-only overlay record, in addition to the types of section 4: it travels only as `book.disclosure` of the `dispute` copy it authorizes, an exception to the journal overlay never being sent, and it is inert for act authorization.
4. The writer MUST show the proposed reader and contents, saying that no approval is recorded yet, and MUST obtain an explicit yes to that proposal before it seals `disclosure_yes`. A refusal, a cancellation or no answer MUST produce neither a yes record nor a `dispute` copy.
5. It MUST name the deal, the agreement, the reader, the reason and side, the pack's id, version and definition digest, the rule edition, the evidence checkpoints, the time of the yes, a manifest (every record by digest, the offer included when it goes), and `copy_digest`.
6. The proposed copy is the whole Evidence Bundle JSON object, every extension and disclosure included, with exactly the yes and its proof (`extensions["x-deal-v1"].book.disclosure`) removed. `copy_digest` is SHA-256 over its JCS bytes.
7. The reader is named by a key or, where the person gives none, a name, and the writer MUST match the destination it writes for to it. With a name only, the match is that the writer shows that name with the destination and obtains the person's confirmation of both before the yes is sealed. The copy is not encrypted: every page MUST say that whoever holds the file can read it, and with a name only MUST also say the reader is identified by a name, not a key.
8. A yes MUST NOT be widened: another reader, reason or record, or any change to an approved copy, needs a new yes.

*The copy*
9. `book.disclosure` is `{"checkpoint", "record_id", "record", "header", "capsule", "inclusion"}`: the yes record, the Capsule that commits to it, and its inclusion under a journal checkpoint signed by the agreement's `checkpoint_key`. The checkpoint, record-digest, header, Capsule and inclusion checks are those of `book.words`, without its record-type and opening checks: the header MUST commit to exactly the yes record's digest, and a reader MUST refuse an extra member, an uncommitted Capsule field or a broken link. That checkpoint is apart from the evidence checkpoints the yes names.
10. The writer and the whole-bundle verifier MUST recompute `copy_digest`, check the yes record's header, Capsule and inclusion, and refuse any mismatch with the yes, any omission and any addition, before reporting success or drawing a page. A check of the report extension alone does not verify a `dispute` copy.
11. The reader of a `dispute` copy is a decider, not the other party of the deal. The yes MUST state that the named reader is not the other party, as the person's own statement, and the writer MUST refuse the other party's key or a name it holds for them. No copy or page may say this was verified. A record or the offer may be named only when a row of the reason and side uses it as evidence. A copy meant for the other party needs a permission for each row, which no pack states and this text does not add.
12. The copy MUST contain only the agreement, what the yes names (the lines of `book.attachments` included), and the proofs and report members needed to check them, in the outer bundle, disclosures, extensions and pages alike. A record not named MUST NOT be recoverable from anything in the copy.
13. A `dispute` copy is stand-alone: a settlement receipt, a nested copy and an onward export MUST refuse the audience, and a copy for any other audience MUST NOT carry `book.disclosure`.

*The rows*
14. When the matching pack definition is available, the reader MUST verify its digest, derive the rows for the reason and side, and refuse a missing, repeated or extra row. Without it, the reader MUST report row coverage and readiness as "not evaluable" and MUST NOT say the row set matches.
15. The sealed report states the dispute rows apart from the agreement's status rows, and the readiness pack's digest apart from the offer's `pack_digest`. It lists each dispute row once, with the pack's row id, the holder's readiness verdict, what is disclosed and, for a disclosed row, the digests of its evidence records.
16. "Missing" MUST be shown as the holder's report that the row is unmet at the stated checkpoint; it shows neither absence, completeness, freshness nor a full search.
17. The reader MUST check what the disclosed evidence decides, MUST refuse a contradiction, and MUST report the rest as "not evaluable from this copy".
18. Only after the yes is sealed may the holder's page say "your agent recorded your yes to this copy". A page the reader of the copy sees says "the holder's agent recorded the holder's yes to this copy; the person's approval was not independently verified". Both stand until the person's own signature exists. A yes is the holder's record of an answer; it does not prove that a person gave it.

*Member names* (actionstate#3542; proposed)

These names carry rules 3, 5, 11, 15 and 16 and change none of them. An object named here is closed: a reader MUST refuse an unknown member, a missing required member, and a value of another type or above a limit. `hex64` is 64 lower-case hex characters. A record digest is the profile's (section 2), and a checkpoint is `{"log_id", "mmr_size", "root"}`, as the report's `deal_checkpoint`.

The `disclosure_yes` record's block is a journal record's: it has `deal_id`, its `at` is the time of the yes, and it carries no `seq`, `seen`, `agreement_ref`, `refs` or counterparty member. Its body, every member required:

| Member | Type and limit | Holds |
|---|---|---|
| `agreement` | digest ref | the agreement |
| `reader` | object with `name` (1 to 256 characters), `key` (hex64, the reader's Ed25519 public key), or both; with both, the writer matches the key and the name is a label | the reader of rule 7 |
| `not_other_party` | `true` | the person's statement of rule 11 |
| `reason` | string, 1 to 32 characters, a `reason` of the pack's rows | the dispute reason |
| `side` | string, 1 to 32 characters, a `side` of the pack's rows | the dispute side |
| `pack` | `{"pack_id", "pack_version", "definition_digest"}`: two strings of 1 to 128 characters and hex64; `pack_id`, `@` and `pack_version` together are the definition's `contract_ref` | the readiness pack |
| `rulebook_edition` | string, 1 to 256 characters | the rule edition |
| `checkpoints` | 1 to 16 checkpoints | the evidence checkpoints |
| `manifest` | 1 to 1024 entries, no digest twice | every record the copy carries, the offer included when it goes, the yes itself not |
| `copy_digest` | hex64 | rule 6 |

A `manifest` entry is `{"digest"}`, the record digest. The entry of a `book.attachments` line (proposed, actionstate#3559) also has `content`, a boolean: whether that line's bytes go. No other entry has it. The yes record's JCS bytes are at most 262,144.

The sealed report of a `dispute` copy has one more member, `readiness`, present in no other audience's report:

| Member | Type | Holds |
|---|---|---|
| `pack` | as the yes's `pack` | the readiness pack's digest, apart from `pack_digest` |
| `rulebook_edition`, `reason`, `side` | as the yes's | the same values |
| `rows` | 0 to 256 entries, no `id` twice; empty when the definition has no row for the reason and side | each dispute row once, in the pack's order |

A reader MUST refuse a `pack` (any of its three members), `rulebook_edition`, `reason` or `side` that differs from the yes's.

A row is `{"id", "verdict", "disclosed", "records"}`. `id` is the pack's row id. `verdict` is the holder's: `met`, `not_met`, `not_evaluable` or `does_not_apply`. `disclosed` is a boolean: whether the copy carries records that are evidence for the row. `records` is present exactly when `disclosed` is true: 1 to 64 record digests, each in the yes's `manifest`, none twice. A `not_met` row is the one rule 16 shows as "Missing". A row of the definition for this reason and side that the evaluator leaves out because its condition does not hold (the return details where no return was sent) is still listed, as `does_not_apply` with `disclosed` false.

A yes record, the reader named by key, and a readiness member (the digests, checkpoint and pack are of the case-gather vectors' first deal; the reader's key, the time of the yes and `copy_digest` are placeholders, so this example does not pass rule 10). That deal's offer states its delivery as a time after payment, so no row of 13.1 for the cardholder is met (three the file cannot evaluate, one is not met) and the copy carries only the agreement:

```json
{"x-deal-v1": {"profile": "x-deal-v1", "canonicalization": "jcs", "deal_id": "deal-6a1f0c93b27d4e58", "record_type": "disclosure_yes", "at": "2026-11-01T13:00:00Z"},
 "body": {
  "agreement": {"type": "deal-record", "digest_alg": "SHA-256", "digest": "78b2f625b08e8c68f8e1c9b0d81426a28bf59a53b4ad3c1ec0f1637feb7329d6"},
  "reader": {"name": "Card issuer", "key": "1111111111111111111111111111111111111111111111111111111111111111"},
  "not_other_party": true,
  "reason": "13.1",
  "side": "cardholder",
  "pack": {"pack_id": "dispute-readiness", "pack_version": "0.1.0", "definition_digest": "b928ff4dbf008ead853580ff32092fa0e9dd42a927a76d535c917a5ebf09b26b"},
  "rulebook_edition": "Visa Core Rules and Visa Product and Service Rules, 24 October 2026",
  "checkpoints": [{"log_id": "deal/b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0", "mmr_size": 3, "root": "f918de5897fe50057781f7e9b21166996ef649721d10ee18f91b2195ab6abba2"}],
  "manifest": [
   {"digest": "78b2f625b08e8c68f8e1c9b0d81426a28bf59a53b4ad3c1ec0f1637feb7329d6"}
  ],
  "copy_digest": "2222222222222222222222222222222222222222222222222222222222222222"
 }}
```

The reader named by name only is `"reader": {"name": "Card issuer"}`; rule 7 then applies.

```json
{"readiness": {
 "pack": {"pack_id": "dispute-readiness", "pack_version": "0.1.0", "definition_digest": "b928ff4dbf008ead853580ff32092fa0e9dd42a927a76d535c917a5ebf09b26b"},
 "rulebook_edition": "Visa Core Rules and Visa Product and Service Rules, 24 October 2026",
 "reason": "13.1",
 "side": "cardholder",
 "rows": [
  {"id": "r13_1_cardholder_item_not_received", "verdict": "not_evaluable", "disclosed": false},
  {"id": "r13_1_cardholder_expected_date_or_address", "verdict": "not_evaluable", "disclosed": false},
  {"id": "r13_1_cardholder_purchase_description", "verdict": "not_evaluable", "disclosed": false},
  {"id": "r13_1_cardholder_attempt_to_resolve", "verdict": "not_met", "disclosed": false}
 ]
}}
```

The example lists all 4 rows the pack has for 13.1 and the cardholder. An offer that states a delivery date is a different record, with a different digest, and its agreement cites that digest and so differs too. In such a deal the second row is disclosed, and the offer's digest is also in the `manifest` (the digest here is a placeholder):

```json
{"id": "r13_1_cardholder_expected_date_or_address", "verdict": "met", "disclosed": true, "records": ["3333333333333333333333333333333333333333333333333333333333333333"]}
```

**Older programs.** An older bundle reader refuses the `dispute` audience and does not read the copy; no record a counterparty receives changes. The holder's own store is the other case: an older program reading a store that holds a `disclosure_yes` can treat it as an unreadable record and refuse later acts. So every Go, Python and Rust program that shares a store MUST read the type as disclosure-only and inert for authorization before any program writes it, and the readers of the copy ship before anything writes a copy.

*Attachments* (actionstate#3559; proposed)

19. `book.attachments` is `{"checkpoints": [...], "lines": [...]}`, permitted only in a `dispute` copy. Every other copy, a settlement receipt, a nested copy and an onward export MUST refuse it.
20. A line is `{"checkpoint", "record_id", "record", "header", "capsule", "inclusion", "openings", "content"}`. Its `record` is a journal `evidence` record of this deal that carries `role` (below). `checkpoint`, `header`, `capsule` and `inclusion` are checked as for `book.words`, and no two lines carry one record.
21. The yes of rule 5 lists every line's record in its manifest, and says for each whether its bytes go. A record the manifest does not name leaves no line, identifier or metadata.
22. `openings` holds exactly one `{"member": "detail_commitment", "nonce", "text"}`. A reader recomputes the commitment and refuses a mismatch, a duplicate or an unsupported member.
23. `content` is present exactly when the yes sends the bytes; it is canonical standard base64, never null, and its SHA-256 in lower-case hex MUST equal the opened text's `message_digest`, `object_digest` or `answer_digest`. An email's line with `content` also carries `key_records` and, when any was captured, `dmarc_records`: the arrays the opened text's `key_records_digest` and `dmarc_records_digest` are the lower-case hex SHA-256 of, over their JCS bytes. A signed object's line with `content` also carries `key`, the public key the holder checked it with. A reader refuses a mismatch. A line without `content` carries neither and claims no possession.
24. The decoded `content` of all lines of one copy together MUST NOT exceed 2,097,152 bytes. The writer MUST refuse above it before a yes is sealed, and a reader MAY refuse a copy above it.
25. A reader re-checks a signature only from the bytes and the `key_records` or `key` in the line, offline. It learns that the signature matches the key the holder disclosed. That the domain published that key, or that a `key` is the party's, is the holder's word, unless the reader finds it itself: it says "signed by them" for a signed object only when the key is in a directory it trusts. Its own result is shown apart from the record's `checked`. Without `content` it re-checks nothing, and a page shows `checked` and `tie` as the holder's statement, never as checked.
26. A page lists each line by its `row`, a row of the agreed offer and not a readiness row of rule 15 (a record with no `row` beside the agreement), with the record's `at` as the holder's time, the three points below and, when the line has `content`, that the holder supplied the bytes. It names the party only from what those bytes show (an email's sender domain, a key's name in a directory the reader trusts) and otherwise by `role` alone. Reading a line changes no row's status, the dispute rows' verdicts of rule 15 included.
27. The writer MUST measure a finished printable page and refuse one of 4,500,000 bytes or more. A page MAY leave out attachment bytes and name them by digest in the bundle the same yes approved, and MUST NOT silently drop evidence or change what the yes approved.

#### An outside party's word (actionstate#3559; proposed)

An outside party is a payment company, a bank, a carrier, or a person's agent provider or wallet. Its word is shown with its name and never changes a row's status by itself.

A journal `evidence` record of such a word carries, of v0's body members, only `source` and `verified` (always `false`): no `merchant_email`, `wrapped`, `received_to`, `preimage` or `obligation`, since a record travels whole and would disclose them. It carries no `refs` (v0 requires `about`; this record drops it), since a ref would name a record the yes may not list. It carries no `counterparty` block either: it is an outside party's word, not the other side's identifiers, and a reader MUST refuse one. It adds:

- `role`: `payment`, `bank`, `carrier` or `provider`. REQUIRED.
- `row`: the agreement row it is about. Left out for a mandate, which is about the deal.
- `basis`: `signed` (the party's own signed object), `email` or `api`. REQUIRED.
- `checked`: `signed_by_them`, `sender_signature_checked` or `holder_record_only`, as the holder found it. REQUIRED.
- `tie`: `{"how": "signed_over_deal" | "matched_by_number" | "not_matched", "fields": [...]}`, naming the kinds of field that matched, never their values. REQUIRED.
- `detail_commitment`: a `sha256-jcs-nonce256` commitment with a fresh nonce over the JCS text of `{"message_digest", "key_records_digest", "key_source", "dmarc_records_digest"}` for an email (`dmarc_records_digest` left out when none was captured), `{"object_digest"}` for a signed object, or `{"answer_digest"}` for an API answer. `message_digest`, `object_digest` and `answer_digest` are the lower-case hex SHA-256 of the exact bytes. REQUIRED. `key_source` is `dns` or `supplied`; with `supplied` the sender is never shown as checked.

`checked` is the holder's own finding, sealed once; what a reader finds is its own (rule 25). The writer records `holder_record_only` for every `api` record, for any signature that does not verify, and for a signed object whose key did not come from a directory the holder's tool trusts (a key the object points at, or one offered with it, shows only unaltered bytes; keys the agreement names come with its own later change). `signed_by_them` goes only with `basis` `signed`, and `sender_signature_checked` only with `email`; `holder_record_only` goes with any. A writer MUST NOT seal another pair, and a reader MUST refuse one, in a record and in a statement's `outside`. A page says who said it (signed by them; the sender's signature on their email, checked by the holder's own tool; or the holder's record only), how it is tied to the deal (signed over this deal; matched by a number a party's record states, with "the same message could also be shown on another deal"; or not matched), and, once the agreement can name outside keys, whether it names this party for this row. A signature under a party's own key or domain reads "not independent". It is shown, never dropped. A reader older than these members refuses the record.

**A signed object with nothing private** that the other side is meant to have before a dispute (a mandate that ties nobody, a carrier's shipping or delivery event) goes in the deal book instead: a `statement` with an empty `statements` list gains `outside`, `{"row", "role", "basis": "signed", "checked", "tie", "object_commitment"}`, `row` left out for a mandate, where `object_commitment` is a `sha256-jcs-nonce256` commitment over `{"object_digest"}`. Either side may seal it, it is sent to the other side, the row's `relied_on` lists it (one with no `row` travels with the agreement), and the object travels with it and its opening in every copy that lists it. A `dispute` copy is the exception to this and to rules 2 and 12: it carries such a record, its object and its opening only when a row of the reason and side uses it as evidence and the yes names each, a record with no `row` included. Anything private, an email, an API answer or a carrier's "saw this record" never goes this way.

**Not defined** (each needs its own change to this profile): openings of any other commitment, a person's own documents and their supplier, the agreement's list of outside keys, the delivery address and contact used, a copy for the other party, the person's words or approval in a bank's copy, witness receipts, and taking back a yes after it is sealed.

### The order checks file (actionstate#3185)

What the holder's own side checked on a UCP or ACP order is not part of the report or of any copy.
`deal order-checks --deal ID --file F`, the buyer's verb only, seals it on the deal's private order book
(`deal/<id>/order`, record type `order_checks`), and the holder's own report page shows the newest
one. Any other report bundle made while the record exists (the `--withheld` form aside, which
holds no extension but `producer-key/v1`) carries, in the extension
`x-deal-order-checks-withheld/v0`, only the sentence "The buyer's own checks of the merchant's
order are not in this copy." The page does not verify the rows from its bundle: they are what the
holder recorded. Examples: `testdata/deal-v1/order-checks/`.

- `protocol`: `ucp` or `acp`. `order_id`. `order_sha256`: the SHA-256 of the order's bytes as
  received, lower-case hex. An evidence note of the deal (source `ucp_order` or `acp_checkout`)
  must have recorded `sha256:<order_sha256>`.
- `adapter`: `name` and `version`. `checks` (at least one) and `own_checks` (the holder's own,
  kept apart): each `property`, `method`, `status` (`PASS`, `FAIL`, `NOT_PRESENT`, `NOT_CHECKED`
  or `INCONCLUSIVE`), and optionally `check` and `detail`.
- `expectations`: each `requirement`, `verdict` (`met`, `not_met` or `not_evaluable`), optionally
  `reason`, and `would_settle`, required when `not_evaluable`.
- `delegation` (ACP only): `psp`, `url`, `sha256`, `max_amount`, `currency`, `reason`,
  `expires_at`. Never the token or the card.

A member not listed here is refused, so the file has no overall result.

## 11. Not defined here yet

The member that carries the person's signature beside an approval (section 8) is
`person_signatures`, defined by Person Signature v0 (agent-action-capsule
`spec/person-signature-v0.md`). This profile does not yet say which person keys a verifier
accepts, or check such a signature.
