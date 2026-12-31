# Changelog: capsule-evidencebook-deal (Python)

The x-deal-v0 and x-deal-v1 deal record profiles, and the Goose example (`python/examples/goose`). Not on PyPI. These
entries were written before the profiles left `capsule-evidencebook`, so their names are those of that time.

## Unreleased

- The x-deal-v1 status value carries the first act (#575): `start["first_act"]` is `{"time": <status time>}` or `None`, as Go's `StatusStart.FirstAct`; every status value's commitment changes.
- The Goose reference's `loop_book_bundle` takes `disclose` (capsule-emit#407): the bundle then reveals the header of the
  record and of each record it cites, and carries their payloads under `evidencebook/payloads`, as Go's `capsulectl disclose`
  writes them. An outcome bundle of a mailbox ask holds the outcome, the request it answers and the reply bytes.
- The Goose reference answers evidence requests by polling the mailbox its commitment advertises, and asks the same
  way (step 07, capsule-emit#407): `loop_advertise` with `relays` writes `ask.nostr {mailbox_key, relays}` and refuses an
  `answers_within` shorter than the node's `poll_interval`; `loop_mailbox_poll` answers the requests addressed to the
  node's mailbox from its node book (a signed refusal for a request outside its disclosure policy, never silence);
  `loop_ask_mailbox` and `loop_ask_mailbox_poll` seal a request, publish it to the asked node's mailbox, and record
  the verified answer, an absence at the deadline, or a late reply kept beside the absence.
- The Goose reference's deal cites the admission it rests on (evidencebook#302): the first step of a deal
  cites the node book's `goose_admitted` GO record, a deal opened on a NO or no admission seals nothing, and
  the node book seals `goose_deal_opened`, its record of the deal, citing the same admission. `loop_deal_bundle`
  exports the opening and the admission as one Evidence Bundle, and a NO is cited by no record in it.
- The Goose reference exports a book bundle (evidencebook#301): `loop_book_bundle` / `Node.book_bundle` write
  an `evidence-bundle/v2` for one record of a book (its position, inclusion proof and the checkpoint covering
  it), built by agent-action-capsule's producer and checked by its strict verifier; with a witness directory
  the witness's receipt for the book's own checkpoint is on the bundle's `checkpoint.witnesses` (asked of the witness
  once per checkpoint), and a witnessed cadence tick adds the `x-cadence-witness/v0` extension. `loop_book_bundle` also writes the
  book's `checkpoint.cose`, the receipt and the directory beside the bundle. CI has Go verify the bundle, as a
  witnessed answer too (`test/interop/verify`).
- The Goose reference seals a model call (evidencebook#300): `loop_seal` / `Node.seal_model_call` commit one
  effect-boundary Capsule to the node book (`effect_attestation` `runtime_claimed`, `model_attestation` naming
  the provider and model id; the prompt is kept in the node book as the record's payload, the completion is
  committed by digest only) and write it as a verifier reads it;
  `test/interop/goose-capsule` checks it in Go.
- A receipt's referee is one both sides chose (x-deal-v0, evidencebook#277): `Report.referee`, required on
  an adjudicator's report and refused on the others; `normalize_referee`, `report_referee` and `shared_referee`
  (with `RefereeError` and its reasons), byte for byte with Go's `dealprofile` over the parity vectors.
- The Goose loop reference, `python/examples/goose/` (evidencebook#265): a Goose MCP server whose
  node keeps one book per deal of x-deal-v0 steps on a shelf, imports an existing capsule-emit
  ledger as a host log without re-signing it, runs the cadence, and answers `history_card/1` per
  book and `standard_history/1` as of a tick. CI runs a scripted two-node run over MCP stdio and
  checks each node's card with Go (`test/interop/goose-card`) and each node's deal half with the
  crates a capsules-plugin v0.1.8 Mesh node verifies halves with (`test/interop/goose-mesh-check`).
  It is an example, not part of the package.
- `counterparty_class` (evidencebook#273): the vendored x-deal-v0 schema allows the optional top-level
  member on a pay check, and `standard_history_deal` fills the entry's `counterparty_class` from the
  one record that carries it (a pay check, one of SH's three values); two carriers, a record that is
  no pay check, or another value read as absent. Eleven history and four check cases join the
  Go/Python parity vectors.
- x-deal-v0 in Python: `evidencebook.deal`, at byte parity with Go's `dealprofile`
  (evidencebook#264, design evidencebook#254 §8), so a Python shelf can derive
  `standard_history/1` from deal books.
  - Names, `normalize`, `fingerprint`, `deal_key`, `profile_key` and `commit_text`
    (fingerprints under Go's Unicode rules: `strings.ToLower`, `cases.Fold` with the Cherokee small forms folded to the capitals (evidencebook#283), the White_Space
    trim, x/net's `idna.Lookup` and its public suffix tables, vendored byte for byte), the
    record-level stages (`check`, `encode`, `digest`, `check_digest`: canonicalization,
    personal_data, wording, schema) over the profile's vendored schemas, `report_payload`,
    `report_capsule`, `step_capsule` (plain Capsule members for the producer's sealer, as the
    Rust crate's), `preimage_matches` (`body_evidence.preimage`) and
    `standard_history_deal`, the SH §5.2 deal entry that `agent_action_capsule.standard_history`
    derives a card from.
  - A record is a `dict`, not Go's typed structs. The chain stage stays the reference
    checker's (`check_profile.py`). A refusal matches Go's in its stage; its text is
    `jsonschema`'s at the schema stage. The Unicode tables are Python's (`unicodedata`, and
    `idna` for UTS 46), not Go 1.27's (Unicode 17), so a character newer than the running
    Python's tables may normalize differently.
  - Passes the profile's fixtures, `dealprofile/testdata/baseline-vectors.json` and
    `dealprofile/testdata/parity-vectors.json` (Go's answers for Unicode, number and member-type
    edges, the deal entries and the cards derived from them); the chains it builds are Go's
    byte for byte and pass `check_profile.py` (CI job `python`).
  - Domains were checked against Go's `idna.Lookup` with a differential fuzz of about 180,000
    mixed-script, multi-label domains, and every code point alone: the differences left are
    characters newer than the running Python's tables, and a ZERO WIDTH NON-JOINER between an
    Arabic letter and a digit, which Go accepts.
  - The package requires `jsonschema` 4.23 and `idna` 3.20.
  - `counterparty_class` is absent from the deal entry, as in Go; evidencebook#273 names the
    record that will carry it.
- The Goose reference's close step cites the checkpoint of the counterparty's half its node holds, and each side requests
  the other's half at the exchange's end and shares its own by default (`loop_deal_end_exchange`). `loop_deal_reconcile` now
  holds any matching half, naming its final record id and checkpoint digest; `loop_deal_close` refuses without a held half
  unless `uncited` is set; `verify_half` checks a step's `cites` links. x-deal-v0's header rule states both extra cites.
  Mesh nodes accept this form beside the current one during the overlap window (capsules-plugin#220). Step 05 maps to
  Goose's records in the example's README (evidencebook#303).
- The Goose reference gains `loop_settlement_disclosure` (the node's signed `settlement-disclosure/v1`: its own count of final settlements on a rail, for step 06's `ledger_count`) and `loop_pay_opening` (the opening of the buyer's `pay` record's payment-reference commitment, so a checker reads the reference the record commits). Neither reads a rail or moves money (capsule-emit#408).
- The Goose reference's commitment staples a `history_card/1` built as `Book.Staple` builds it, over `checkpoints` with a pinned anchor and a nonce, not over `full_history` (evidencebook#345). `evidence-commitment/1` has no member for the request, so the commitment carries the reply only.
- Every half the Goose reference node gives carries the deal book's `history_card/1` as a staple (the `history_card` member). Its shelf-level `standard_history/1` card, signed as a staple under the node's producer key (`Node.history_staple`), rides in the `history_staple` member only when the counterparty asks and the user approves: `Node.half(standard_card=True)`, `standard_card=true` on `loop_deal_push` and `loop_deal_end_exchange` ("this sends your standard card"). `verify_half` checks both under the key the half's steps are signed by (`verify_history_staple`) and refuses a staple another key presents, refuses a half without its book card, and holds the book card to the half's checkpoint and the pinned checkpoint key (evidencebook#329).
- `standard_history_deal` prices a deal whose check states currency `BTC` as `{"assetCode": "BTC", "assetScale": 11}` (`amount_minor` counts millisatoshi) instead of raising `Unpriced`; `minor_units("BTC")` stays unpriced, and other codes with no ISO 4217 minor units are still refused (evidencebook#388).
- `standard_history_deal` counts disputes as the deal plugin does: a buyer's dispute step with no ruling is `raised`/`open`, and a ruling step ends it `for` or `against` the holder (`raised` for a buyer's store, `received` for a seller's), so a seller with a ruling against it no longer shows a clean card (#457).
- `evidencebook.deal`: `sale_unpost` joins the record types (a sale's listing taken down; PROFILE.md section 6, rule 15), and the vendored schemas follow x-deal-v0 (#451).
- **TEMPORARY** `deal.TYPE_OUTCOME_NOTE`, the x-deal-v0 `outcome_note` record (evidencebook#462), counted `did_not_hold` by `standard_history_deal`.
- The Goose node takes `CADENCE_OPTIONS` (the cadence's interval) as a class attribute.
- The Goose reference's `Terms` takes `demo` (default `False`): a deal opened with `demo=True` seals `demo: true` in its
  baseline, the x-deal-v0 baseline's optional member, which a receipt viewer shows as a demonstration deal. A deal
  opened without it is sealed as before, with no `demo` member.
- The ARD two-seller demo moved to evidencebook-skills as `demo/ard` (evidencebook-skills#171; tracked in evidencebook-skills#169), with its work since the last release: its Goose Desktop windows (#483), the seller window that no longer retakes an answered request (#495), and the fee wording on a real rail (#499). It sits there beside the buyer and seller skills it runs and its admission pack. `python/examples/ard-commerce` is removed. The demo reads this repository's Goose loop reference (`python/examples/goose`) and the x-deal-v0 checker from a pinned checkout, so no code of this repository is copied.
- **Fixed (`evidencebook.deal`):** the x-deal-v0 schema stage reads each schema `pattern` as Go's validator (RE2) does, as x-deal-v1's already does (evidencebook#546). A final `$` no longer matches before a trailing newline, and `\s` no longer takes `\v` or Unicode white space, so a record that Go refuses or passes at the schema stage is refused or passed here too. The parity vectors carry both cases.
- **Added (`evidencebook.deal.v1`):** `verify_report` and `report_pair`, Go's `VerifyReport` and `ReportPair` (evidencebook#554). They check a sealed v1 deal report against its deal's first record, and read the payload against Go's `Report` type from the types table, which now holds it. The package replays Go's `testdata/deal-v1/report-verify` vectors, and the `x-deal-v1` differential compares it with Go.
- **Fixed (`evidencebook.deal.v1`):** as Go now does (evidencebook#559), `verify_sent`, `verify_book` and `verify_report` refuse a pair whose members are not exactly its own, and `verify_book` refuses a header carrying a member its type does not have exactly. `payment_check` reads a settlement member's `leg`, `sealer_role` and `terms_ref` by their exact names.
- `evidencebook.deal`: the x-deal-v0 `claim_authority` record type (`TYPE_CLAIM_AUTHORITY`), the
  seller's verdict on its agent's claim sealed apart from the claim; the reference checker
  `check_profile.py` holds section 6 rule 12 on it (evidencebook#607). What each copy carries, and
  the known limit on withheld records' places in the log, are in PROFILE.md section 6 rule 12.
- `evidencebook.deal.v1`: `verify_report_bundle` checks a sealed v1 report with the x-deal-v1
  bundle extension that carries it (`ReportBundle`, `ReportBook`), as Go's `VerifyReportBundle`
  does, replaying `testdata/deal-v1/report-bundle/vectors.json`; `StatusProvider.report_with_book`
  gives a report and its book pairs from one snapshot (evidencebook#598). The x-deal-v1
  differential check compares the verifier with Go's.
- The Goose loop reference can register its `standard_history/1` card on a transparency service its host names ([#620](https://github.com/action-state-group/evidencebook/issues/620)): `loop_register_card` and `GOOSE_CARD_SERVICE` (a service file, `card-service.example.json` names this demo's choice, capsule-anchor run by Action State Group), `scripted_run.py` registers each node's card only when a service is named, and `go run ./test/interop/goose-card` takes the statement and the relying party's own policy and reports `card_registered`. Opt-in with no default service; the card is complete without it; `anchor_inclusion` stays `NOT_CHECKED`. The registration code is the demo's own (`python/examples/goose/card_registration.py`), not part of the `evidencebook` package, and needs agent-action-capsule 0.19.0.
- `evidencebook.deal.v1` reads x-deal-v1 audit copies (evidencebook#1058): `verify_report`
  refuses an `audit` report that carries a witness, a referee or a witnessed time, and
  `verify_report_bundle` accepts audit copies and refuses one carrying an offer that names an
  `ask`; `build_report` makes one.
- `name_rulings` returns the id of a naming statement the store kept while the log was busy and committed on the retry.
- Goose loop reference node: the final review before a payment or a delivery no longer tells the user that the payee or contact changed when it did not. This includes deals agreed before this fix. The cause: the node spelled the counterparty's website differently when the deal was agreed than at the check, so every deal showed the warning (#624).
- Goose loop reference node: give its settings as `GOOSE_NAME=VALUE` arguments after `loop_server.py`, not as the extension block's `envs`. A Goose provider that starts extensions itself, such as Claude Code ACP, does not pass `envs` to the node, so the node could not find its programs and two nodes on one machine shared one home. The README now sets the node up this way; any other argument is refused at start (#624).

### Fixed: x-deal-v0 folds both cases of a Cherokee name to the capitals (evidencebook#283)

- `evidencebook.deal` no longer copies `cases.Fold`'s Cherokee case swap; it
  uses CaseFolding.txt (`str.casefold`), which Go's `dealprofile` now matches.

### Fixed: a null deal record is no step (evidencebook#298)

- `standard_history_deal` reads a deal-log record whose payload is JSON `null` as no step, as Go's
  `dealprofile` does, instead of raising (evidencebook#298). Two history cases join the Go/Python/Rust
  parity vectors, with four `xn--` domain cases that pin the label mapping (evidencebook#299).

### Changed: deal records accept rule_inputs_version 4 (#363)

- The x-deal-v0 schemas accept `rule_inputs_version` 3 or 4 (`enum [3, 4]`, was `const 3`); 4 is the rule inputs version in which a rule's `channel` comes from the latest counterparty message only. A positive fixture (`positive-rule-inputs-4`) seals a pay check under 4 (#363).

### Changed: Python package on checkpointed-local-log 0.9.0 and capsule-emit 0.17.0 (#452)

- `capsulectl`'s Go ↔ Python round trip now resolves evidencebook v0.14.2 and installs Python CLL from `python/v0.9.0` (the `python/` subdirectory), with agent-action-capsule 0.16.0 and capsule-emit 0.17.0 locked with hashes.
- `capsulectl` keeps answering refusals with the specific tokens, explicitly (`ResponderPolicy{RefusalPolicy: RefusalPolicySpecific}`), because evidencebook v0.14.0 made uniform the library default; whether capsulectl should move to uniform is left to a disclosure decision.

### Added: the shelf hooks a deal profile runs on (evidencebook#461 step 5, PR 6c-1)

The Go shelf's hooks from #484, #490, #517, #525, #526, #528 and #530, which the Rust crate gained in #536 and #539:

- **Added (`evidencebook.deal.v1`):** the x-deal-v1 deal record profile's names, a record's strict reading (`decode`, as Go's `xdealv1.Decode` reads it into its types), its checks (`check`, `check_sealed`, `check_agreement`, `check_dispute`, `check_ruling`), `encode`, `digest`, `rows_digest`, `placement_of`, and when a deal has started (`start`, `start_from_books`), byte for byte with Go (evidencebook#461). A record is read through a table of the Go types that `dealprofile/xdealv1`'s `TestTypesTable` writes by reflection, and the x-deal-v1 differential check in CI now compares Python with Go on every record it mutates.
- **Added (`evidencebook.deal.v1`):** the x-deal-v1 deal book's status value (`build_status`, `resolve_row`, `row_inputs`) and a copy of the report built from books (`build_report`, `report_payload`, `settled`), byte for byte with Go (evidencebook#461). `evidencebook.row_status.compute_late` gives a row's late statements and disputes, as Go's `rowstatus.ComputeLate` does, and passes `testdata/row-status/late.json`. The x-deal-v1 differential check now compares Python with Go on status values and reports too.
- **Added (`evidencebook.deal.v1`):** `check_authorizations`, the x-deal-v1 authorization of acts (design §3.2, invariant D): each deal-book perform or settle that cites a check is read against the holder's journal, with v0's limits in force, approvals and confirmations, as Go's `CheckAuthorizations` reads them (evidencebook#461). It passes `testdata/deal-v1/authorization/approval-migration.json`, and its refusal texts are Go's.
- **Added (`evidencebook.deal.v1`):** byte for byte with Go (evidencebook#461):
  - sent records and book pairs: `pair` and `verify_sent` for an offer, decline or cancellation sent whole, and `book_pair` and `verify_book` for a deal-book record with its header and payload;
  - `terms_leg` and `payment_rows`;
  - `payment_check`, the recomputed check of a payment row over AAC's settlement legs.

  `verify_book` reads the header as Go's `json.Unmarshal` reads `evidencebook.Header`, from the types table, which now holds it. The package passes `testdata/deal-v1/decline` and `testdata/deal-v1/payment`, including Go's `BookPair` bytes.
- **Added (`evidencebook.deal.v1`):** the x-deal-v1 holder's `ReceiveProfile` (`read`, `admit`, `answered`, `proof_sender`, `can_act`) and its act gate (`gate_act`), as Go's `ReceiveProfile` and `GateAct` (evidencebook#461), with `version`, Go's `dealprofile.Version`. Go's `TestHolderTranscripts` writes each receive and gate scenario as a transcript (`testdata/deal-v1/holder`). The Python test replays every step on Python shelves with the same keys, clock and random stream, and compares each output with Go's: the sealed pairs, record ids and stamp proofs byte for byte, and every receive outcome and profile answer.
- **Added (`evidencebook.deal.v1`):** the holder's naming of rulings, as Go's `name_rulings.go` (evidencebook#461, #527): `book_entry`, `name_rulings` and `name_all_rulings`. `ReceiveProfile.after_receive` now names each counted ruling of the deals a receive call touched before the call returns. Go's `TestHolderTranscripts` now also records six naming scenarios, and Python replays each one, comparing the naming statements it seals and the whole book byte for byte.
- **Added (`evidencebook.deal.v1`):** `StatusProvider`, Go's x-deal-v1 `StatusProvider` (evidencebook#461).
  - `book_values` gives a v1 deal book's profile, link value and status value at each stamp.
  - `before_stamp` names any ruling still unnamed.
  - `report` computes a copy of the v1 report from what the shelf holds.
  - Go's `TestHolderTranscripts` now also records the stamp and report scenarios, and Python replays them, matching each fact, opening and report byte for byte.
  - `testdata/deal-v1/forked-finals` holds a forked case book's conflicting rows.

### Fixed: the Goose reference's mailbox receives a large reply (#589)

- The Goose reference's mailbox receives a large reply (evidencebook#589): the relay connection accepts a message of the
  largest reply a book accepts (`MAX_REPLY_BYTES`) in base64, where websockets' 1 MiB default closed it with 1009 on a long
  history's `history_card/1` and the poll recorded an absence. A poll that could not read any relay returns
  `transport_error` (`loop_ask_mailbox_poll`, `loop_dispute_poll`) and records nothing, instead of reading as no reply.
  `loop_ask_mailbox` asks for `history_card/2` on `checkpoints` when the asked node's commitment offers it, else `history_card/1`.

### Changed: x-deal-v1 `admit` rows take admission pack row ids (#590)

- `evidencebook.deal.v1`: an `admit`'s `rows` take admission pack row ids, hyphens included (`^[a-z][a-z0-9_-]*$`; capsule-engine#303), as Go; the vendored x-deal-v1 schema moves with it, and `admit-rows.json` is decided the same.

### Changed: a v1 payment row relies on the settle legs (#597)

- `evidencebook.deal.v1`: a payment row's `relied_on` in the v1 report lists each settle leg the
  payment check read, as Go does (evidencebook#588); `build_report` refuses a payment result that
  does not begin with the offer's digest or names a record the books do not hold.

### Added: `evidencebook_deal.v1` reads a payer settle record's `counterparty_class` (#1349)

- The x-deal-v1 schema carries an optional top-level `counterparty_class` on a payer settle record, and `decode`, `check` and `build_status` read it as Go does: `Record.counterparty_class` holds one of the three values, refused on any other record and with any other value, and the status value's `counterparty_kind` is the class of the one record that states it, null when none does or two or more records (by record digest) do, whatever classes they state.

### Changed: `evidencebook.deal.v1.start` reads an offerer that counts no acceptor agreement as awaiting (#878)

- An offerer that holds no acceptor agreement it counts now reads as awaiting before agree_by and not started after, as an acceptor does, instead of an error. One holding an acceptor agreement on another offer or rows is still refused. The shared vectors `offerer-holds-none` cover it.

### Fixed: a Goose node's commitment no longer fails the `verify --history` anchor check (evidencebook#1462)

- The `checkpoint` of the commitment `loop_advertise` writes is now the last checkpoint of the `history_card/2` it staples (the node's newest cadence checkpoint when the commitment is built), not the node book's newest. A counterparty's `capsulectl-deal verify --history` rejected the old form with `commitment_anchor FAIL`; it now finds nothing failed and exits 3: the card checks out but answers no request of the reader's, since a commitment carries no request. Publish the commitment again to replace one already published.

### Fixed: the findings of a by-hand run of the Goose loop reference (evidencebook#1463)

- The Goose loop reference node's `loop_deal_open` and `loop_deal_respond` take `asked_item`, the item the user named, so a card no longer calls that item the agent's pick.
- Its deals now list their amount, and the payment is checked against it (the offer's payment row is `recomputed`).
- The card-service refusal names the extension's `args` entry, `loop_deal_bundle` returns the buyer's rail, and the README says that Stop does not stop a Claude Code (ACP) agent.
- The Goose loop reference's offers carry the agreed price in their terms (`terms.price_minor`), so a Goose deal counts on the node's `standard_history/3` card in its value band; before, every Goose deal counted as unpriced (evidencebook#888).

### Changed: the Goose loop reference runs on capsulectl (evidencebook#624)

- `python/examples/goose` is now a client of the `capsulectl-deal` plugin: each tool is one or two capsulectl verbs on the node's own profile (`GOOSE_HOME` is the profile's `HOME`), and the example opens no store and imports none of the `evidencebook` package. It needs `capsulectl-deal` and capsule-engine's `capsule-engine` (go/v0.6.0 or later) on `PATH` (`GOOSE_CAPSULECTL_DEAL`, `GOOSE_CAPSULE_ENGINE`).
- Its deals are x-deal-v1, not x-deal-v0: the files of the exchange (offer, agreement, payment legs, delivery, statements) replace `goose-deal-half/1`. `loop_deal_open`, `loop_deal_respond`, `loop_deal_reconcile`, `loop_settle`, `loop_deal_close` change their inputs and outputs, and `loop_deal_agree`, `loop_deal_approve`, `loop_deal_received`, `loop_deal_deliver` and `loop_deal_report` are new. A deal's admission is capsule-engine's decision sealed with `deal admit`; `loop_admit` takes only the peer's signing key. The final review of an act pauses for the user's answer.
- A node's history is not carried over: its old `shelf.db` is a read-only archive and the new profile starts empty (keep the keys with `GOOSE_SIGNING_KEY_FILE` and `GOOSE_CHECKPOINT_KEY_FILE`). The cards are now `history_card/2` and `standard_history/3`; the commitment staples `history_card/2`.
- Removed from the example: `loop_import` (a flat ledger is not imported), `loop_dispute_ask` and `loop_dispute_poll` (step 09 on x-deal-v1 is evidencebook#830), `loop_settlement_disclosure` and `loop_pay_opening` (step 06's rail-wide count needs a verb that is not built), `loop_deal_push` and `loop_deal_end_exchange`, the stand-ins `card_registration.py` and `card_service.py` (card registration is `capsulectl-book card register`), `deal_records.py`, and `test/interop/goose-card` and `test/interop/goose-mesh-check`: Go's check of a card is `capsulectl-deal verify --bundle`, and a Mesh node on capsules-plugin v0.1.8 checks x-deal-v0 halves only.

### Added: `book.opening` in the x-deal-v1 bundle extension (#1174)

- `evidencebook.deal.v1.ReportBook.opening`: a keep copy's opening member as JSON text, as Go's `ReportBook.Opening`. `verify_report_bundle` checks it as Go does (the copy is a keep copy, the agreement is the buyer's and cites the intent's digest, the seller is the agreement's counterparty, each opening hashes to its commitment) and refuses it on any other copy. Held to Go by the `report-bundle` vectors.
- `evidencebook.deal.v1.holder` follows Go's case book rules (evidencebook#615): `case_log_id` (the log id of an adjudicator's case book of a deal), `held_ruling` (a held ruling by its record digest), `admit` refusing a ruling that is not on the deal's case log, `proof_sender` binding a case book's stamp proof to the adjudicator key the agreement names (a forked first ruling refuses it), and an adjudicator that holds a deal's case book admitting both parties' deal-book records.
- `evidencebook.deal.v1` follows Go's adjudicator rules (evidencebook#779): `check_case` reads a dispute and one or both parties' adjudicator copies as a case (`Case`, `CaseCopy`), `check_case_record` takes a later withdrawal or challenge, and `seal_ruling` seals a ruling once in the deal's case book (`SealedRuling`, `RulingConflictError`). `evidencebook.cadence.verify_witness_receipt_time` (and `verify_witness_receipt_for_reader`) verify a witness receipt another party sent for its checkpoint and give its registration time, as Go's `VerifyWitnessReceiptTime` and `VerifyWitnessReceipt`.

### Changed

- `evidencebook.deal.v1.check_authorizations`: an act under a standing intent whose verdict carries no rules block needs the person's signature (`ActAuthorization.rules_not_recorded`), as Go's `xdealv1.CheckActs` does (evidencebook#983).
- The store now comes from capsule-evidence's `capsule-emit-store`, which
  `evidencebook` re-exports, module for module; `evidence` and `row_status` stay
  here. It requires `capsule-emit>=0.18,<0.20`, and its direct reference to the
  store means it cannot be uploaded to PyPI until the store is there. A range of
  checkpoints is now also answered when asked for as `checkpoint_range`
  ([capsule-evidence#537](https://github.com/action-state-group/capsule-evidence/issues/537)).
- The subject convention v0 (evidencebook#116, #1013), byte for byte with Go: `Book.seal_subject_root` and `Book.close_subject` seal `subject_root` and `subject_close` records, and the book refuses what Go refuses (a second root for one id, any second root in a per-subject `log` book, a `log` root not at seq 1, a close that is not of exactly one root of the book or not the count the book computes, a second close, a record citing a field root without its id at the pointer, a member after its close, a member of two subjects). Statements are decoded as Go's `decodeStrict` decodes them (`encoding/json/v2`, evidencebook#1072: exact member names, each once; missing and `null` members as zero values; unknown members refused; strict RFC 3339 times and padded base64 bytes). The default authenticated indexes gain `subject_id`, whose root a checkpoint commits only once it holds a leaf, so a book with no subject writes what it did. Window and `book_close` records are left out of the indexes and a book ending in `book_close` commits no further index root, as in Go. The correlation reader takes a cited root's `subject_id` first. `evidencebook.subject.subjects_of_record` reads a record's subjects from a verified bundle's headers, and `evidencebook.subject_bundle.verify_subject_bundle` verifies `subject_bundle/0` in both forms over agent-action-capsule's Evidence Bundle verifier, checked against `testdata/subject`. Subject bundles are verified, not built.

### Changed

- `evidencebook.deal.v1.check_authorizations`: an act under a standing intent whose verdict's rules did not allow the act on their own needs the person's signature (`ActAuthorization.rules_not_evaluable`, read by the new `rules_unevaluated`), as Go's `xdealv1.CheckActs` does (evidencebook#982).

### Added: an x-deal-v1 copy carries the offer it rests on (evidencebook#1065)

- `ReportBook` has `offer`, the offer's sent pair. `StatusProvider.report_with_book` adds it to a keep or counterparty copy when `offer_pair` gives one, and `verify_report_bundle` checks it as Go's `VerifyReportBundle` does.
- **Fixed.** `verify_sent` refuses at the sent stage a record its digest cannot be taken of (a float JCS refuses), as Go's `VerifySent` does, instead of raising `FloatInDigestError`.

### Added: a settle record's `rail` (#1185)

- The x-deal-v1 schema and the Go types table carry an optional `rail` on a settle record (`simulated`, or the id of the real rail the payment ran on), and `evidencebook.deal.v1.check` holds it to a token. A record without it is unchanged.

### Added: a verdict's `received_history` on x-deal-v1 (evidencebook#666)

- `evidencebook.deal.v1` reads the optional `received_history` member of a verdict body (with its `alone_deny`) beside v0's closed body, as Go does. The vendored x-deal-v1 schema and the Go types table carry it. A reader from an earlier release refuses a verdict that carries it. This is a scoped exception to the x-deal-v1 format freeze, for this member only.

### Added: an x-deal-v1 buyer's intent names the seller by commitment (evidencebook#1031)

- `evidencebook.deal.v1` reads the optional `seller` member of an intent body beside v0's closed body, as Go does. The vendored x-deal-v1 schema and the Go types table carry it. A reader from an earlier release refuses an intent that carries it. A scoped exception to the x-deal-v1 format freeze, for this member only.

### Fixed (breaking): `evidencebook.deal.v1.payment_check` runs on the payment's own legs beside a refund (evidencebook#722)

- A refund or remedy leg citing the offer's terms leg no longer stops the check with `refund_cites_offer`. That let a 1-unit refund turn a failing payment into "not checked".
- The check now runs on the payment's own legs. Those refund legs, when not superseded, are listed in the new `PaymentResult.not_checked`, and a status row counts them in `check_not_checked`. This matches Go byte for byte, on the shared vectors.
- A payment leg is now superseded only by a later payment leg answering the same terms leg that AAC's verifier reads beside the offer. Before, a refund, a leg of another terms leg, or a malformed leg carrying `supersedes` could take the payment leg out of the check, which read "not agreed" instead of failed. A refund is still superseded by any later leg of its side. `not_checked` is the dataclass's last field, so positional construction is unchanged.
- `REASON_REFUND_CITES_OFFER` is removed.
- This is a correctness fix to a function the package already has, not a new port.

- An x-deal-v1 admit's `card_digest` may be `None` when no card was received (#1715): the schema and the types table accept it, and the shared vectors `testdata/deal-v1/records/admit-no-card.json` are checked.

- The x-deal-v1 status value is version 2 (#2189): each ruling in a row's input carries `challenge_by` and `challenges` (the times of the challenges made to it), as Go's `StatusRuling`; every new status value's commitment changes.

- The package's license expression also names MPL-2.0, the license of the Public Suffix List its tables are built from.

### Fixed

- The Python and Rust status providers now read the branch the holder's own book names when the other side forked its book at its first record, and, when it names none and two first records are held, show the fork with nothing counted, as Go does (#2244).

- A record that declares `digest_alg` SHA-384 with a SHA-256 id and signature is now refused: the package needs `agent-action-capsule` 0.29, `capsule-evidence` 0.30 and `capsule-evidence-store` 0.0.15, or later. This closes, for this package, the SHA-384 point in the actionstate 0.51.0 notes; the Rust crate follows in actionstate#4102 (#4092).

### Added (actionstate-deal): `v1.split_push` reads the file the other side sends with a stamp proof

The file `capsulectl deal agree --out` writes holds a record and its stamp proof. `split_push` gives the two parts, by the rule of `deal receive`, for `Shelf.receive(push.record, push.stamp_proof)`. `verify_book` and `Shelf.receive` given the whole file still refuse, and now say to split it. ([#3883](https://github.com/action-state-group/actionstate/issues/3883))
