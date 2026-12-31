# Changelog: capsule-evidencebook (Python)

## Unreleased

capsule-evidencebook-deal: the personal-data scan no longer refuses a record for digits inside a prefixed digest: `sha256-` or `sha256:` and 64 lowercase hex digits, as in `local-gguf/sha256-<hex>`, are not read as a raw phone number. A phone number beside such a digest is still refused (evidencebook#1515).

capsule-evidencebook-deal: the personal-data scan no longer refuses a model reference such as `name@9217f5db/model.gguf` as an email address or its digits (a commit hash) as a phone number; the `@revision/path/file.ext` run, with a dot-free revision and a path that ends in a file name, is not read by the email or phone scan. A real address beside it or an address-like run that is not a model reference (`a@gmail.com/x.y`, `m@rev/f.ext/sub`) is still refused, and so is a phone number that starts before the `@` or runs past the token (evidencebook#1674).

- `evidencebook.StandardHistorySource` no longer subclasses the store's class of that name, and `evidencebook.__all__` lists it and `derive_standard_history` itself, so `import evidencebook` and `from evidencebook import *` work against a store release that drops its own Standard History derivation ([#2079](https://github.com/action-state-group/evidencebook/issues/2079), capsule-evidence#848 part 2). Register the card with `Book(..., card_derivations=source.card_derivations())`; the older `Book(..., standard_history=...)` registration is the store's and goes with its release.

- `capsule-evidencebook` requires capsule-evidence-store 0.0.7 or later, capsule-evidence 0.25, agent-action-capsule 0.25 and checkpointed-local-log 0.18: the store now reads a checkpoint's unprotected header as sent, as the Go reader does (evidencebook#2102, capsule-evidence#1005).

`history_segments: peers` is read as `counterparties`, as the Go store has since [#1532](https://github.com/action-state-group/evidencebook/pull/1532): a record, exchange or correlation subject is answered only to a counterparty named on every servable record the subject names; a requester that is not one, an unauthenticated one or an empty-string one is refused `not_authorized` (`policy_declined` under the uniform refusal policy). Recipient-specific grants keep their own authorization. The gate change is in capsule-evidence ([#858](https://github.com/action-state-group/capsule-evidence/pull/858)) and is taken with the pins since [#1976](https://github.com/action-state-group/evidencebook/pull/1976). CI's responder comparison now checks that Go, Rust and Python agree byte for byte on the cases above. ([#1671](https://github.com/action-state-group/evidencebook/issues/1671))

- `evidencebook.check_staple`, `evidencebook.staple.check_staple` and `evidence.history` check a stapled `standard_history/1` or `/3` card with `evidencebook.standard_history` through the store's card-checker seam; a `FAIL` property is refused as `CardRefusedError` (an `InvalidError`) with its rows, and `check_staple(..., None)` (no checker) never succeeds. `evidencebook.staple` is now this package's own module (the store's names, one checker); the other store modules stay the store's ([#1623](https://github.com/action-state-group/evidencebook/issues/1623), part 2).
- `evidencebook.StandardHistorySource` and `evidencebook.derive_standard_history` come from this package: `Book(..., card_derivations=StandardHistorySource("person", inputs).card_derivations())` registers the derivation, and `inputs(anchor, records)` keeps its two arguments, `anchor` being the store's `DeriveInput` (anchor digest and times) in place of the older `Checkpoint`.

`evidencebook.standard_history` holds the Standard History derivation and checker, received from agent-action-capsule's `agent_action_capsule.standard_history` with no change of format or API (evidencebook#1623, step 2 of #1503). `evidencebook.evidence` uses it, and the deal package's tests check its entries with it.

- **Breaking:** `capsule-evidencebook` and `actionstate-deal` require `capsule-evidence-store` 0.0.11, `agent-action-capsule` 0.27 and `checkpointed-local-log` 0.21 ([#3712](https://github.com/action-state-group/actionstate/issues/3712), [#3668](https://github.com/action-state-group/actionstate/issues/3668)).
  - Some checkpoints another program wrote, accepted before, are now refused, and the error names the fault: claims that are not deterministically encoded, a map key that is neither an integer nor a text string, and the others the store's README lists under "Checkpoints the store refuses". Ed25519-signed checkpoints written by these packages and by `capsulectl` still read.
  - `agent_action_capsule.standard_history` is gone from `agent-action-capsule` 0.27; its `derive_card` and `check_card` are in `actionstate_deal.standard_history_card`, in the package `actionstate-deal`.
  - If a MySQL or PostgreSQL log is shared, upgrade every program that reads or writes it together: `checkpointed-local-log` 0.21 can give a log there a state that earlier releases cannot load.

- **deal** (#4283): `actionstate_deal.v1` reads an approval notice as Go does: the record, its sent pair, its admission and `match_notice`.

## 0.1.0 (2026-12-10)

The first release on PyPI. 0.1.0 requires `agent-action-capsule` 0.20, `checkpointed-local-log` 0.10, `capsule-emit`
0.21 and `capsule-emit-store` 0.0.2 or a later 0.0 release, and its books answer `standard_history/1` when opened with
a `StandardHistorySource`. The entries below record the development before this release: a version range or a "not yet"
in one of them describes that point in time.

- The `evidencebook.evidence` facade, first part (evidencebook#332): `seal`, `ask` and `history` over
  `Book.append`, the request interaction (`Book.request`, `record_response`, `record_absence`) and
  `check_staple`. `ask` reads an outcome as a state, never a score: the evidence request's artifact, refusal (conforming or not),
  recorded absence and a failed artifact check, plus `status_unknown` for `capacity_exceeded` and `request_unauthenticated`.
  `serve`, `find` and `evaluate` raise `NotYetAvailable` naming the work they wait on (agent-action-capsule#554,
  capsule-emit-mesh#237, capsule-cli#523, capsule-engine#276 and #278).
- A History card stapled to the holder's own message (evidencebook#275): `staple(book, derivation)` builds the
  holder's own request (pinned to its newest checkpoint, with a fresh nonce) and the envelope its book answers,
  for `history_card/1` or `standard_history/1` only, so a staple never carries more than the standard card.
  `check_staple(staple, holder)` checks it as Go's `CheckStaple` does, against the vectors Go writes
  (`testdata/staple/staples.json`). The checker refuses a card with members beyond the card's own. The holder's own staple is not counted by
  the book's limiter. The Python
  responder does not answer `standard_history/1` yet (evidencebook#328), so only `history_card/1` is stapled
  from a Python book; a staple of either from another implementation is checked.
- `Header.reproduction` reads and writes the reproduced-scratch-book marker (evidencebook#232),
  so a marked header keeps its identity in Python. Writing a reproduction book is not implemented here.
- Records whose Capsule their caller seals, and field commitments, as Go's book makes them
  (evidencebook#265, the deal books the Goose reference keeps):
  - `Book.append_capsule(entry, originals, seal)` (Go `Book.AppendCapsule`): the book takes the
    next position and builds the header, the caller's sealer returns a Capsule carrying it in
    `evidence_record_header`, and the book accepts it only if it verifies as that record and is
    signed by the book's signer.
  - `Entry.fields`: salted `sha256-jcs-nonce256` commitments in the header's `field_commitments`,
    each opening kept as an original `opening.<field>`; `Book.opening` reads one back, checked
    against its commitment (`Opening`, `new_opening`, `verify_opening`), and raises the new
    `UnavailableError` for a withheld or deleted record, as Go does.
  - A book reopens records whose Capsule carries its header, as Go's does, and checks every stored
    Capsule as Go's `emit.VerifyCapsule` does (AAC format 4 under JCS, Class 1, its id). Before
    this, a Python book refused a deal book a Go writer left on a shared shelf.
  - `evidencebook.deal.emit_input` (now in `capsule-evidencebook-deal`, not in this package): a step's or report's Capsule members as
    `capsule_emit.produce.Input`, for the producer's own `produce.seal`.
  - A Go writer and a Python continuer of one deal book (and the reverse) read the same steps and
    openings (`test/interop/caller-sealed`, CI job `shelf-interlock`).
- The shelf: one subject key's books in one SQLite file, the file Go's shelf writes
  (evidencebook#263, design evidencebook#254).
  - `Shelf.open_sqlite` takes an exclusive `flock` on `<file>.lock` or a lock the host holds,
    creates or checks the shelf's tables (`shelf_meta`, `shelf_logs`), and opens one book per
    log id: `SqliteStore` keeps its records and checkpoints, `SqliteSubstrate` its Checkpointed
    Local Log over CLL's SQLite backend and checkpoint runner, and its payloads go to the
    shelf's `capsule_emit.artifact` store. A book's open appends a record stored but not yet in
    its log, at its `committed_at`; a log entry with no stored record is corrupt.
  - `Shelf.host_log` and `Shelf.legacy` open logs whose records the host seals itself;
    `Shelf.records` lists committed records without opening a book.
  - `Cadence` (`Shelf.cadence`) cuts ticks on time alone, verifies witness receipts with AAC's
    verifier (`witnessed`), and gives `chain`, `standard_history_anchor` and `import_legacy`.
    Every salt, position, nonce and jitter comes from one random source.
  - The scripted shelf of `testdata/shelf` reproduces Go's dumps byte for byte, and Go and
    Python write and continue each other's files (CI job `shelf-interlock`).
  - `Book` takes a `substrate`, `originals` and `indexes`; a record whose log append fails
    keeps its seq and is appended first. `Header` keeps `field_commitments` and `commit_alg`.
    `UnsupportedError` is new.
  - The package requires `checkpointed-local-log` 0.8 and `capsule-emit` 0.14.
- `Book.respond` answers `evidence-interop/1` requests (evidencebook#248).
  - A request naming `/1` gets the same artifact as under `/0`, in an envelope naming
    `/1`; a request naming `/0` or no profile is answered as before. An unknown profile
    is refused `request_malformed` with the detail `profiles supported:
    evidence-interop/0, evidence-interop/1`. `PROFILE_V1` names the identifier.
  - A `/1` request refused for a limit of the book's own, its size, the rate limiter or
    the answer item cap, is refused `capacity_exceeded`, under either refusal policy
    (ER -02 §11). A `/0` request keeps `policy_declined`.
  - `refusal_conforming` takes the profile the request asked for, `PROFILE` by default:
    the two reasons ER -02 adds conform only under `/1`. The book still asks under `/0`.
  - The package requires `agent-action-capsule` 0.14, which reads `/1`.
- `Book.request_sent` records a request that another tool composed and sent, exactly as given,
  as Go's `Book.RequestSent` does (evidencebook#247).
  - Every member is kept, including those the request draft does not define (the capsules
    plugin's `audience`, `requester_id` and `requester_auth`), and no nonce or profile is
    added. The octets must be a well-formed request in JCS, so the recorded digest is the one
    the responder signed its reply over. A nonce the book already used is refused; a request
    without one is recorded every time. The record marks the request `composed_elsewhere`, so the
    book is not read as vouching for members it keeps but never checks, such as `requester_auth`.
  - A record-set entry's body may be the capsule as the capsules plugin's ledger holds it,
    bound by its `capsule_id`. The live-16 replies (`testdata/live16-ask/`) verify as
    artifacts.
- `Book.record_response` applies the requester's limits as Go's `RecordResponse` does
  (evidencebook#209).
  - The constants are `MAX_REPLY_BYTES` (8 MiB), `MAX_REPLY_DEPTH` (32),
    `MAX_REPLY_ITEMS` (10,000) and `MAX_REPLY_RECEIPTS` (64).
  - A reply over a limit on its unauthenticated octets is refused, naming the limit, and is
    not recorded.
  - A signed envelope over a count or artifact-depth limit is received and failed, naming
    the limit.
- The response statement gains `witness`, which is `witnessed` or `unwitnessed`. Receipts
  are read from the reply's `witness_receipts` member and checked under the new
  `ResponderKeys.witnesses`, a tuple of `WitnessRow`. It is the requester's reading under its own directory
  when it recorded the answer; the carried receipts stay in the record's original, so
  anyone holding it can check them again.
- `parse_reply` and `strict_json` refuse JSON nested deeper than 32. Before this, on
  Python 3.13 and earlier, `strict_json` raised an uncaught `RecursionError` on deeply
  nested JSON. `record_response` reaches it through a signed envelope whose artifact
  nests deep.
- `Book.respond` answers an underived `correlation` subject under the rule of
  `record` and `exchange`, as Go's `Respond` does (evidencebook#114): under
  `counterparties`, only to a counterparty every record held under the key
  names; under `peers`, to any authenticated peer; never to a stranger.
- **The package** (evidencebook#131), imported as `evidencebook`: a book over
  an in-memory Checkpointed Local Log, with `MemoryStore` and the JSONL
  `FileStore`, and the evidence request interaction on both sides. As a
  requester, `Book.request` seals `evidence_request` before sending,
  `Book.record_response` verifies a reply under the pinned responder keys and
  seals `evidence_response`, and `Book.record_absence` seals
  `recorded_absence`. As a responder, `Book.respond` answers with a signed
  envelope or refusal and seals `evidence_request_answered` for an
  authenticated requester, with `Book.register_derivation` and
  `Book.commit_retention`. It passes the corpora the Go module passes:
  `testdata/evidence-request/` (33 request, 18 resolution and 21 refusal
  cases), 20 of the 53 interop profile cases (the 8 A2A and MCP carriage
  cases are not in this package), and the Personal-Agent History responder
  run, which it reproduces byte for byte. Not yet published.
- `Cadence.history_card(n=0)` returns the profile's `history_card/1` over the cadence log as a `Staple`, as Go's
  `Cadence.HistoryCard` does (evidencebook#341); `check_staple` accepts it for `key_id` of the shelf signer.
- `Cadence.history_card` raises the new `OverLimitError` when the card would list more than `DEFAULT_MAX_ANSWER_ITEMS` (10,000) ticks, as Go's `Cadence.HistoryCard` does (evidencebook#354).
- `evidence.evaluate(pack, inputs)` decides admission by running capsule-engine's `admission evaluate` command
  (go/v0.3.0; `$CAPSULE_ENGINE` or `capsule-engine` on `PATH`) and returns a `Decision`; `EvaluateError` when the
  engine makes none (evidencebook#332). This replaces the earlier line saying `evaluate` raises `NotYetAvailable`;
  `find` and `serve` still do.
- `Book.respond` answers from a snapshot of the log and holds the book's lock only to read the clock, call the limiter, issue an anchor a freshness floor needs and seal `evidence_request_answered`, so a flood of requests no longer blocks appends and checkpoints, as Go's `Book.Respond` does (evidencebook#217).
- `Book` answers `standard_history/1` over `full_history` when given a `StandardHistorySource(holder_kind, inputs)`
  (`Book(..., standard_history=...)`), byte for byte with Go's `StandardHistorySource` (evidencebook#328): to any
  authenticated requester and never a stranger, without a source it is `derivation_unsupported`. `staple` builds a
  `standard_history/1` staple from such a book. `derive_standard_history` is Go's `DeriveStandardHistory`.
- `check_staple` refuses a `history_card/1` staple whose checkpoints are not one chain (signature under the first's key,
  one log, signed `prev_size`/`prev_root`, consistency proofs), as Go's `CheckStaple` does (evidencebook#344).
- The checkpoint reader accepts the CWT `sub` as the log id (Checkpointed Local Log -02) as well as the pre-02 `<log id>#<log size>`; any other subject is still refused (#449).
- `evidencebook.row_status` (new): the Go package `rowstatus`'s term row status, result for result over `testdata/row-status/vectors.json` (evidencebook#461, acceptance 6).
- `evidencebook.shelf_facts` (new): the Go package's shelf log entry documents, commitments, openings and audiences, byte for byte over `testdata/shelf/facts/vectors.json` (#461).
- `Cadence.handover` and `shelf_handover.verify_handover`: Go's whole-shelf handover and its replay (#461 §2.7), member for member. A Python shelf hands over to `testdata/shelf/handover.json`, and Python replays any language's handover to `handover-result.json`: every entry up to the anchor, each document as its canonical JSON, each book fact's status opening, its checkpoint and the consistency proofs between a book's facts, the coverage start, whether a receipt verifies against the witness directory, and each book's latest fact.
- `Cadence.migrate`, `Cadence.stamp` and `Shelf.openings`: Go's shelf log of book facts (#461), byte for byte. A Python shelf migrates a shelf Go or Rust wrote, and the reverse, to `testdata/shelf/after-migrate.json`. Shelf file versions 1 and 2 are opened.
- `Shelf.journal` and `JOURNAL_LOG_ID`: Go's shelf journal (#461 §3), byte for byte. The journal is a book of kind journal, opened only on a migrated shelf. Each stamp after it grows writes a journal fact whose size and checkpoint only its status opening holds. It is left out of `Shelf.books`, the cards' extents and the handover's latest facts. A `shelf_logs` table from before the journal's kind is rebuilt with the same rows when the journal is first opened. A Python shelf migrates a shelf Go wrote to the regenerated `testdata/shelf/after-migrate.json`.
- `Shelf.receive`, `Shelf.forget`, `Shelf.counted_prefix`, `Shelf.received_record_of` and `Shelf.evidence`: Go's store of what the other side pushes (#461 §3), with its `ReceiveProfile` protocol (`read`, `admit`, `answered`, `proof_sender`), `ReceiveConfig` and `ReceiveBounds` (the `receive` argument of `Shelf.open_sqlite`), and the new `RefusedError`, `DeletedError` and `BusyError`. `Cadence.stamp_proof` builds a `StampProof` for an audience, and `verify_stamp_proof` checks one; a `StampProof` reads and writes Go's JSON form. A refused part is returned in its outcome and in `ReceiveResult.refusals`, not raised. A store or profile error in the proof part carries the record part's result as its `receive_result` attribute. The readers open their own connection to the file, so a status provider may call them during a stamp, and a profile during `receive`. Python runs `testdata/shelf/receive/script.json` to every step's expected outcome and to `after.json` byte for byte.
- `Shelf.record_time(book_id, position, witnesses)`: Go's record time (#461 §2.6). It returns, in Unix seconds (a registration time may lie past `datetime`'s year 9999), the earliest registration time among the receipts held from the named witnesses (their receipt URLs) for a shelf checkpoint that covers the first fact of the book whose size covers the position. It returns `None` when there is none. A position that is not an integer from 1 to 2^64 - 1 raises `InvalidError`. Like the received-store readers, it takes no lock of the shelf's and reads in one transaction. `Cadence.witnessed` keeps every verified receipt in the new `shelf_receipts` table: one row per witness, with the directory key id the receipt verified under and its registration time, and the earliest time is kept. A witnessed tick that has no row there gets one when the cadence next opens, and after `import_legacy`. `Cadence.handover` carries every receipt held for its anchor, in witness URL order. `verify_handover` reports `witnessed` only for a receipt that gives a registration time. Python runs `testdata/shelf/record-time.json` after the migrate phase, gets every step's expected outcome, and its dump matches `after-record-time.json` byte for byte.
- `Handover.witnessed` and `verify_handover_times`: a handover carries the earlier witnessed shelf
  checkpoints and their receipts, `verify_handover` checks them, and a reader resolves record times from
  them as Go does (evidencebook#461, invariant C; `testdata/shelf/handover/earliest-receipt-not-anchor.json`).
- `shelf_receipts` is keyed by checkpoint, witness URL and directory key id, as Go's
  (evidencebook#492): a witness whose directory row lists two keys keeps a receipt under each.
  Opening a shelf with the old table rebuilds it in place, keeping every row; the shelf version is
  unchanged. The handover orders receipts by URL and then key.
- The whole-shelf handover ties each genesis fact to the old witnessed tree when the holder can (#461 §2.7), as Go does. `Handover.ties` holds one `HandoverTie` per book, in book id order. Each tie carries the old witnessed tick's leaf and path, its root's position in the shelf log, the cadence checkpoint and its receipts, the old book checkpoint, and a consistency proof to the genesis checkpoint. `Cadence.handover` builds each tie from the witnessed tree tick with the log's largest size not past the genesis size. A log with no such tick, or a leaf that kept no checkpoint statement, gives no tie. `verify_handover` checks each tie and raises `InvalidError` on one that does not verify, on two ties of one book, and on a tie whose book has no genesis fact. A genesis fact without a tie is still reported in `untied`. Python's handover of the migrated vector shelf equals `testdata/shelf/handover.json`, and its replay equals `handover-result.json`.
- `history_card/2` (Evidence Request -03 §8.1.2, evidencebook#507), as Go's: `history_card_positions`
  (P(n, W)), the answer a `Book` builds over `checkpoints` or `full_history`
  (`ResponderPolicy.history_window`, 1 to 64, default 16, not capped by `max_answer_items`),
  `check_history_card_2` (the spec's seven ordered checks, also run on a requester's verification) and
  `staple(book, DERIVATION_HISTORY_CARD_2)`; `check_staple` accepts the card. A `checkpoints` subject
  with a range is answered with the entries and a `consistency_to_anchor` proof, without a card, and verified by a requester. It reads the shared
  vectors in `testdata/history-card-2`. Needs agent-action-capsule 0.17.0.
- **Added (`evidencebook`):** `Entry.members`, Go's `Entry.Members`: further top-level members of a record's Capsule (a settlement leg's, for one), which its id and signature cover.
- **Fixed (shelf):** `Shelf.counted_prefix` now reads a sender's records and recorded forks in one read transaction, as Go does (evidencebook#543).
- A history_card/1 or unranged checkpoints answer whose stated `anchor.freshness` is not what the anchor checkpoint commits is now refused, as for the other answer forms, including a stapled history_card/1 (#521).
- The shelf prunes the cadence store as Go does (#1356, #1359): the checkpoint statement copy a tree tick keeps in each live log's leaf is removed from the ticks older than the one `cadence_witnessed` names for that checkpoint, in the transaction that records the receipt (the tree root, the stored checkpoints and the receipts do not change; the named tick, newer ticks and a checkpoint no receipt has verified keep theirs; a removal that fails never fails the write, and a receipt after a long run of ticks walks back at most 256 older ticks at once, the backlog pass finishing the rest), and a file written by a build that does not prune is drained 64 ticks per tick, stamp, receipt and `import_legacy`. Stamps are never pruned, and a log that left the live set and came back with the same checkpoint before any receipt named it can keep the copies from before its absence, as in Go (they take space only; no proof reads them). The shelf reads and keeps the `shelf_prune` marker Go writes, and `Shelf.pruning_in_effect()` reports whether the shelf is pruned, as Go's `PruningInEffect` does. A shelf Go pruned and Python continues stays pruned.

A date inside a check's text ("2 nights from 2026-12-10") is no longer refused as a raw phone number: a phone-shaped run that is only ISO dates set apart by white space passes the personal-data scan, and a real number beside a date, or a date glued to digits or phone punctuation, is still refused (evidencebook#791).
- `capsule-evidencebook` depends only on PyPI releases (#1437): `capsule-emit-store` 0.0.2 in place of the commit pin,
  `agent-action-capsule` 0.20, `checkpointed-local-log` 0.10 and `capsule-emit` 0.21.
- A request for a range of checkpoints under the old `{"checkpoints": [a, b]}` form is now refused `request_malformed`;
  the range's form is `checkpoint_range` (evidence request -03 §3.1).
- The store now writes the link types `amends`, `disputes` and `resolves` when a caller asks for them. The Go and Rust
  stores this repository pins do not read them yet.
- The x-deal-v0 and x-deal-v1 profiles left `capsule-evidencebook` for the new distribution `capsule-evidencebook-deal` in `python/deal/` (import `evidencebook_deal`, `evidencebook_deal.v1`) (evidencebook#1282). The core wheel ships no `evidencebook.deal` and needs neither `jsonschema` nor `idna`. Callers change `evidencebook.deal` to `evidencebook_deal` and install `capsule-evidencebook-deal`.

### Changed: depend on agent-action-capsule 0.16 and capsule-emit 0.15 (#436)

- `agent-action-capsule>=0.16.0,<0.17` and `capsule-emit>=0.15.0,<0.16`. The library's `PROFILES` now names `evidence-interop/2`, which the book does not implement; a request naming it is refused like any unknown profile, with the detail `profiles supported: evidence-interop/0, evidence-interop/1`.

### Changed (breaking): `uniform` is the default refusal policy (#225, #206 row 8)

- `ResponderPolicy().refusal_policy` is now `REFUSAL_POLICY_UNIFORM` (an empty string reads as uniform too): a responder answers `policy_declined` wherever a more specific token would tell a counterparty whether the holder has a record for a key it does not hold. `REFUSAL_POLICY_SPECIFIC` is an explicit operator opt-in; pass `ResponderPolicy(refusal_policy=REFUSAL_POLICY_SPECIFIC)` to keep the old answers.

### Changed: Python package on checkpointed-local-log 0.9.0 and capsule-emit 0.17.0 (#452)

- `python/` requires checkpointed-local-log `>=0.9.0,<0.10` and capsule-emit `>=0.17.0,<0.18` (were `>=0.8.0,<0.9` and `>=0.15.0,<0.16`). Its checkpoint writer now signs the CLL -02 CWT `sub`, the bare log id, instead of `<log id>#<size>`; the reader still accepts both. The interop twins (`responder.py`, `personal_history.py`) write the bare log id in their log keys, and the checkpoint-parity cases keep the signed `sub` when they change a claim.

### Added: the shelf hooks a deal profile runs on (evidencebook#461 step 5, PR 6c-1)

The Go shelf's hooks from #484, #490, #517, #525, #526, #528 and #530, which the Rust crate gained in #536 and #539:

- **Held readers:** `Shelf.held_first`, `held_by_deal` and `held_proofs` (`HeldProof`).
- **Record times:**
  - `Shelf.record_time_by_key`, `received_record_time` and `received_record_time_by_key`;
  - `Shelf.record_stamp` and `received_record_stamp`.
- **Book writes:**
  - `Book.append_at` appends only the next record; any other position is `BusyError`.
  - `Book.resolve_payload` reads a payload as the record's retention state allows.
- **`Shelf.seal_sent`** (`SealedSent`, `SentCapsule`): a journal record and its standalone Capsule. The Capsule is byte for byte Go's `emit.Seal` output, and a test pins the same values the Rust test pins.
- **Book status:**
  - It may be an object with `book_values(StatusInput)`, handed the stamp's tick, the book and the existing journal, and `before_stamp(at)`, run before each stamp under the receive lock.
  - A book whose status raises keeps its last fact and is listed in `TickResult.unstated`; `TickResult.before_stamp` reports a `before_stamp` error.
  - `Shelf.existing_journal` returns the journal without creating it.
- **Receive:** a receive profile may define `after_receive(result, at)`, which runs on every receive. `RecordOutcome.deal_id` names the record's deal.
- **Fixed:** a lifecycle record's statement is read as Go reads it. `retention_state` matches in any case, and a state that is not a string is corrupt.

### Added: the MCP and A2A entries of `Shelf.receive` (evidencebook#577)

- `evidencebook.push` (`PushMCPServer`, `PushA2AServer`, `a2a_push_extension`) carries a record push and a stamp proof over MCP (the tool `record_push`) and A2A (one Agent Card extension, one `data` part) to `Shelf.receive`, as `spec/bindings/record-push-v0.md` of agent-action-capsule specifies and Go's `Shelf.PushMCP` and `PushA2A` do, on the shared carriage vectors (`testdata/shelf/receive-carriage`). A part's refusal is an answer; a malformed push is an invalid-params error and a receiver fault an internal error, never an answer.

### Added: `check_staple` reads a `standard_history/3` staple (#579)

- `DERIVATION_STANDARD_HISTORY_3` names `standard_history/3`, and `check_staple` accepts a staple of it over `full_history`, checking the card with `agent_action_capsule.standard_history.check_card(..., derivation=...)`. A book still builds no /3 card, so `staple` refuses the token. `standard_history/1` is unchanged.

### Changed: `MAX_BUNDLE_BYTES` (64 MiB) bounds `read_bundle`; `MAX_REPLY_BYTES` stays 8 MiB (#1224)

- Go's `MaxBundleBytes`, so a bundle the Go reader verifies is read here too. `MAX_BUNDLE_VALUES` (5,000,000) is checked before decoding.
