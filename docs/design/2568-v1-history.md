# evidencebook#2568: x-deal-v1 deals in a History, checkpoint status and the staple

Design note for [evidencebook#2568](https://github.com/action-state-group/evidencebook/issues/2568)
(`deal history`, `deal checkpoint status` and `deal standard-history staple` on x-deal-v1 deals)
and [evidencebook#2256](https://github.com/action-state-group/evidencebook/issues/2256) (what the
History check reads from a v1 deal copy). It is step 1 of 2: step 2 builds it. Written 2026-12-21
CST at main `61ff5498e`. Every `file:line` is at that commit unless it names another repository.
Paths under `deal/go/internal/deal/` are written without that prefix.

Each rule is one of two kinds:

- **Decided**: taken from a ruling, a spec, merged code or the issue, with its source.
- **Proposed**: this note's choice where the sources are silent. A reviewer accepts or rejects it.

Section 9 lists the questions for Sherlock and, through him, Steven.

## 1. What this is for

Muse's History verb, `actionstate history`, runs `capsulectl deal history --to <who> --deal <id>...`
(actionstate-muse `internal/plugin/history.go:382` at `7a5169e`), then `capsulectl presentation
build` with the History module and `capsulectl verify --bundle` on the file. Its receipt reads
`capsulectl deal checkpoint status --deal` (actionstate-muse `internal/plugin/receipt.go:80-120`),
and its offer staple runs `deal standard-history staple` (`history_staple.go:108`). On capsulectl-deal
`capsulectl/v0.1.16`, with x-deal-v1 the default for new deals (`deal_v1.go:36-56`, the `dealVersionSetting` default), none of them
serve a v1 deal (#2568's reproduction). Muse cannot ship x-deal-v1
([actionstate-muse#423](https://github.com/action-state-group/actionstate-muse/issues/423)) until
they do.

**Decided: the History stays.** Steven's u631 and u632 (ops `company-oss/inbox.md`, 2026-11-25, on
asg-agent-team-ethan#391 Q5 and Q2) froze `personal_history_basic/1` and moved Muse's History to the
commerce card (`standard_history/5` then, the one commerce card) plus the continuity proof
(`history_card/2`), with per-deal copies for a named recipient (`deal history --to`), as #391's
approved proposal reads. That superseded u544, so capsule-cli#264's plan to emit
`personal_history_basic/1` envelopes no longer applies. `x-history-selection/v0` stays the one
History file form (u876, ops `neutral/inbox.md`, 2026-10-12: "ONE History shape"; u1708, 2026-12-09:
one history spec, current versions only). So #2568 is answered by serving v1 deals in `deal history`,
not by moving History to another verb.

## 2. Fixed constraints

1. **v0 Histories are unchanged.** Their bytes, their verdicts in every reader, and the v0 member's
   `x-deal-v0` `{"audience": "history", "deal_id"}` block (`deal_history.go:351`). A History that
   holds only v0 deals is the same file as today.
2. **The History shape** (u876): an `evidence-bundle/v2` of the holder's own log `deal-history/<nonce>`
   whose root is the sealed selection record, with `x-history-selection/v0` =
   `{selection_record, selection: [{deal_id, bundle_digest, steps_after_checkpoint}], deals}`
   (`deal_history.go:180-182,192-251`).
3. **What a History copy shows** (`deal_verify_history.go:53-60`): every record's payload is
   withheld, so a record shows only what its Capsule states. A History does not prove a deal's
   outcome or an act's action class (`not_proven`, `deal_verify_history.go:66-68`).
4. **A v1 copy for anyone else carries no report and no extension** (x-deal-v1 `PROFILE.md:785`).
   The v1 report audiences are `keep`, `counterparty`, `adjudicator` and `audit`
   (`PROFILE.md:711-728`); there is no `history` audience.
5. **A v1 deal book's log id is random:** `deal/` and 32 random hex digits, never derived from the
   deal id (`deal/go/store.go:381-385`). A v0 deal's log is `deal/<deal id>` (`core_names.go:12`),
   and the History verifier requires that of every member today (`deal_verify_history.go:199-204`).
6. **The deal id of a v1 record is in its payload** (`PROFILE.md` section 2, the `x-deal-v1` block)
   and in its store header's `subject_ref` (`deal/go/dealprofile/xdealv1/name_rulings.go:30-31`;
   capsule-evidence `go/store/book.go:649-655` at v0.10.0). The header is the record Capsule's
   `agent_input` (capsule-evidence `go/store/bundle.go:38`, `book.go:845-855`): the Capsule commits
   its digest, not its text.
7. **No witness evidence in any v1 copy** (Sherlock2, 2026-11-25, recorded at
   `deal_v1_witnessed.go:18-21`): a stamp proof shows the holder's shelf checkpoint and log position.
8. **One signer.** Every record a History carries is signed by the selection record's key
   (`deal_verify_history.go:214-222,231-233`). The selection and the v1 deal-book records are both
   sealed by the shelf's record identity: the profile's Ed25519 signing key, or, on a shelf with an
   ML-DSA record identity, that key (`deal_shelf.go:89-98,118-147`). An ML-DSA History verifies only
   with that key among the candidate keys (`--trusted-cose-key` or the profile's `trusted_cose_keys`,
   capsule-evidence capsulectl v0.1.18 `cli/verify_bundle.go:78-81`), and its page is refused
   (`refuseMLDSAPage`, `deal_verify_reader.go:197-222`, called at `deal_history_page.go:32`); both stay
   as they are for v1 members.

## 3. The v1 deal copy in a History

### 3.1 The options

| Option | What it is | Against the constraints |
|---|---|---|
| A. The withheld form | `v1WithheldBundle` and `withheldForm` (`deal_v1_countersign.go:76-148`): the deal book's bundle at a checkpoint with every disclosure removed, of the extensions only `producer-key/v1` (`:107`), each Capsule limited to `withheldCapsuleMembers` (`:53-57`) and checked as a reader checks it. Built for the countersigner, who also sees no payload. | Fits 3, 4, 7 and 8 as it is. Fails 5 alone: nothing in it names the deal (section 3.3). |
| B. The audit copy | `deal report --share audit` (`PROFILE.md:714-731`): the counterparty report with no witness evidence, the agreement, the records the rows rely on, and the offer when it names no `ask`. | Discloses payloads (the agreement's rows and amounts, the offer's item and price) to anyone the History is sent to, against 3 and u874's privacy blocker (ops `neutral/inbox.md`, 2026-10-12: a History is "a file a person SENDS"). Would make a v1 History show more than a v0 one. |
| C. A new `x-deal-v1` history block | A v1 counterpart of v0's `{"audience": "history", "deal_id"}`. | Against 4: changes what PROFILE.md lets travel to anyone, a public profile text change. |

**Proposed: option A.** It discloses the kinds of member a v0 History copy discloses (section 3.4),
it already exists and is already checked as a reader checks it, and it needs no change to
PROFILE.md. The deal-to-book binding moves into the selection entry (section 3.3).

### 3.2 The member

**Proposed.** A v1 deal's member in a History for the audience `history` is exactly the withheld
form of the holder's deal book at the book's latest checkpoint:

- built by `v1WithheldBundle(ctx, p, d.OwnLogID, <latest checkpoint>)`; its records are every
  record of the book up to that checkpoint (`v1BookBundle`, `deal_v1_report.go:805-850`), each
  Capsule carrying only the members `withheldCapsuleMembers` lists;
- no `disclosures`, so `PayloadDisclosed` (`deal_verify_history.go:281-290`) and the readers'
  twins stay false and unchanged;
- extensions: `producer-key/v1` only. No `x-deal-v0`, no `x-deal-v1`, no report.

**Proposed: the readers check the withheld form on read.** Today only the producer checks it
(`withheldForm`, `deal_v1_countersign.go:91-136`). A holder could seal a member by other means: with an
`effect.status` of `confirmed` that the L0 count would read (`recompute.py:83-89`), or with a witness
receipt left in its checkpoint, which `withheldForm` copies whole (`:96-101`) and which constraint 7
forbids. Step 2 moves the checks into one function that `withheldForm` and `deal verify --bundle`
both call on a v1 member, and the twins apply the same structural checks:

- the bundle's top-level members are exactly `withheldBundleMembers` plus `extensions`
  (`deal_v1_countersign.go:37`);
- `extensions` holds `producer-key/v1` only (`:102-107`);
- the checkpoint carries no `witnesses` (no witness material, constraint 7);
- `completeness.payloads_mode` is `selected` (`:136`);
- each Capsule carries only `withheldCapsuleMembers` (`:53-57`), its `model_attestation` only the
  header's digest, and a `settlement` only as a payer or payee leg (`:109-131`).

A v1 member that fails them fails the History with `deal_not_withheld_form:<id>`.

### 3.3 Binding the copy to its deal

A withheld copy carries no header and no payload, so neither its records nor its checkpoint name the
deal id (constraint 5 and 6). A reader cannot tell which deal a v1 member is, and a holder could put
one book under two deal ids and count it twice.

**Proposed: the selection entry carries the agreement's header.** A v1 deal's selection entry is

```json
{"deal_id": "deal-…", "bundle_digest": "<64 hex>", "steps_after_checkpoint": 0,
 "profile": "x-deal-v1",
 "book": {"log_id": "deal/<32 hex>", "agreement_header": { …the store header of the book's record at seq 1… }}}
```

A v0 entry is unchanged and has neither `profile` nor `book`. Being in the selection, the members are
sealed by the selection record and covered by `selection_sealed` like the rest. A reader checks a v1
entry from the file:

1. the member covers its book from the start: its `completeness_certificate` states `first_seq` 1
   (agent-action-capsule v0.32.0 `bundle/producer.go:472,517-518`);
2. the seq-1 record is found by its locator, the Capsule whose `action_id` is `<book.log_id>#1`
   (capsule-evidence `go/store/close.go:235-237`, `book.go:845`), and its membership coordinates say
   seq 1 of `book.log_id`; never by its place in `records`, whose order the bundle verifier does not
   bind;
3. `book.agreement_header` is a store header (capsule-evidence `go/store/record.go:180-215`) with
   `seq` 1, `book_id` equal to `book.log_id`, and `subject_ref` equal to the entry's `deal_id`;
4. the lowercase hex SHA-256 of the RFC 8785 (JCS) form of the whole header, every member it holds
   included (`retention_state` and any optional member present), equals that Capsule's
   `model_attestation.compute_attestation.agent_input_digest` (the store commits the header so,
   capsule-evidence `go/store/canonical.go:19-29`, `book.go:843-855`; the withheld form keeps the
   digest, `deal_v1_countersign.go:125-130`);
5. the member's checkpoint names `book.log_id` (in place of v0's `deal/<deal id>`,
   `deal_verify_history.go:199-204`);
6. no two entries name the same `book.log_id`.

Together these tie the member to the deal id through the holder's own signed first record, so a
substituted or repeated book fails. A member whose records are reordered still binds (checks 2 to 5
read no array order); it fails only if the selection's `bundle_digest` was not sealed over it
(`deal_bundle_not_the_selected_one`, `deal_verify_history.go:197-199`). What stays holder-stated is unchanged: the recipient
and each `steps_after_checkpoint`.

**The trust boundary is v0's.** `capsulectl deal verify --bundle` authenticates check 5 on the signed
checkpoint statement, as it does for v0 today. The twins read the file alone and do not verify
signatures, checkpoints or log membership (`recompute.py:48-55`; `history-card.md:299-306`): they
run checks 1 to 4 and 6 structurally, compare the log id they decode from the carried checkpoint
statement with `book.log_id` without authenticating it, and keep `member_logs` and
`member_signatures` `NOT_CHECKED` (`recompute.py:504-516`; `history_card.js:780-791`).

What the header shows beyond the member: its `committed_at` (the Capsule's `timestamp` already shows
it), `record_type` and `epistemic_type` (constants), `links` (empty at seq 1), `book_id` (already in
every Capsule's `action_id`), and `payload_commitments`, the SHA-256 of the agreement payload. That
payload cites the holder's admission record by its digest, and the admission carries a fresh 256-bit
nonce (x-deal-v1 `PROFILE.md:189-195,396-400`), so the digest gives no practical way to confirm a
guessed agreement, even for a one-sided deal whose `counterparty_key` is `null`. `counterparty_ref`
and `principal_ref` are not set by an x-deal-v1 book entry (`name_rulings.go:30-31`).

Rejected: disclosing the seq-1 header inside the member (its `disclosures`). It would make every
reader's "no disclosure" rule (`PayloadDisclosed`, `recompute.py` `payload_disclosed`, and
`history-selection-module.ts` `payloadDisclosed`) depend on the member's version.

Rejected: the deal id as a holder-stated label with no binding. It is the smaller build, but a
reader could not catch one book counted under two deals.

### 3.4 What a v1 member discloses, and the share gate

**Decided: a v0 History copy already carries each step's `settlement` leg in its Capsule.** A v0 step
Capsule carries its evidence's settlement as the `settlement` extension (`dealprofile/step.go:103-105`,
set at `deal.go:608-611`), and the History copy keeps Capsules whole while withholding payloads.

**Proposed: a v1 member discloses the same kinds of member.** Its Capsules show, per record: the
time, the record's position (`action_id`, the record locator), the signer, the time marker, and on a
settle record the leg the holder observed (`settlement`). A payer leg carries the amount, currency,
payment reference, status, observed time and any routing fee (`deal/go/payer.go:192-207`); a payee
leg the amount received and its fees (`deal/go/settle.go:597-598`). A payment reference may be a
merchant order (`deal_v1_merchant_order.go`): its `origin`, the merchant's own domain, and its order
number travel as sealed, and the share gate reads the origin for card data only (`:194-204`). The
offer, the agreement's rows, every statement's value and every name stay in the withheld payloads.

The file and the page differ here. The sent-History page states "no items, names, addresses or
prices in this copy" and "Items, categories, names, addresses and prices are not in this copy"
(`report/viewer/ts/src/wording/history-selection.en.json:20,35`), and it draws each deal's earliest
record date and a steps-recorded mark, not the legs (`history-selection-module.ts:257-285`). A paid
deal's file carries the amount in its settle legs, for v0 as for v1, so the page's "no prices" is not
true of the file for a paid deal today. That is a pre-existing wording defect of the page; W1 and W4
(section 9) ask Sherlock how the file and the page should state it, and step 2 changes the wording
only as he answers.

**Proposed: the producer runs the v1 share gate for the `audit` audience on each v1 member.** It is
the strictest gate a v1 copy has (`v1GateScrubbed`, `deal_v1_merchant_order.go:156-180`: the generic
gate on the copy with payment references blanked, then each reference against the deal's private
values, then the audit short-identifier check). That mirrors v0, whose member passes the gate of both
shared audiences (`deal_history.go:358-364`). The private values the gate compares come from the
deal's whole local step list, read with `s.v1StoredEvents(ctx, dealID)` (`deal_v1_events.go:92`),
records after the copy's checkpoint included, never from the member (which holds none) and never
through the countersign path's `v1Events`, which can append pending journal records
(`deal_v1_countersign.go:161-173`); an unreadable local step list fails the pick. The gate's own ids
are `v1OwnIDs` (`deal_v1_report.go:852`). A member the gate refuses fails the whole call, and no
file is written (the History is built at `deal_history.go:82-85`, before the first write at `:98`).

### 3.5 What a v1 member does not prove

Unchanged from v0 (constraint 3): `not_proven` stays `["outcome", "action_class"]`. A v1 Capsule
states no `effect` (`withheldCapsuleMembers`, `deal_v1_countersign.go:53-57`), so a v1 deal counts
toward neither L0 count, deals with a `confirmed` or a `failed` step (`recompute.py:83-89`). v0 deals
count toward neither in practice either: capsulectl writes only `dispatched` for a deal's act
(`recompute.py:86-87`; `dealprofile/step.go:114-117`). A v1 deal's rows, start state and settlement
are in its report, which a History copy does not carry. Showing them would take option B or C,
outside this step.

## 4. `deal history`

**Proposed.**

- **Picking a v1 deal.** A pick is known when it is in the v0 step index (today's check,
  `deal_history.go:140-156`, which answers `unknown deal` for a v1 deal) or `isV1Deal` names it
  (`deal_v1.go:69-86`, a read of the local version table). Only the picked v1 deals are loaded: not
  `v1Listings` (`deal_v1_list.go:58-80`), which opens every book and computes every report, so an
  unpicked v1 deal whose report cannot be computed would fail a History that does not hold it. A History may hold v0
  and v1 deals together. Its selection stays in deal id order (`deal_history.go:148-149`).
- **A v1 pick is refused**, naming the deal and writing nothing, when:
  - the profile's store is in the old layout (`errNotMigrated`, `deal_v1.go:103-106`);
  - the deal has no agreement of the holder's yet: "deal X has no deal book of yours yet: it opens at
    your agreement (`deal agree`)", as `deal report` says it (`deal_v1_report.go:183-185`);
  - the book has no checkpoint: "deal X has no checkpoint yet, so no copy can prove its records; the
    next cadence tick covers it (`deal tick`)", in `deal list`'s words for `not_checkpointed`
    (`deal_v1_list.go:337-345`);
  - the withheld form refuses the book (`deal_v1_countersign.go:110-131`), or the share gate refuses
    the member (section 3.4).
- **A record after the checkpoint** is not shown and is counted in `steps_after_checkpoint`, as for
  v0. Unlike a v0 deal whose reports are off its log (`deal_history.go:321-327`), a v1 book with
  records past its checkpoint is not refused: a v1 book is checkpointed by the cadence, not at each
  record, so records past the checkpoint are the normal state between ticks.
- **The summary line** per deal is `{"deal_id", "steps_shown", "steps_after_checkpoint"}` as for v0
  (`deal_history.go:176`); for a v1 deal `steps_shown` counts the book's records the copy carries.
- **`--audience keep`** (the holder's own History file, never sent): a v1 pick is refused with "deal X
  is an x-deal-v1 deal: your own copy of it is `deal report --deal X --bundle FILE`". The viewer
  already refuses a keep History (`report/viewer/docs/design/history-card.md:112-128`;
  `recompute.py:446-450`). A keep member would need the keep report bundle and a reader that reads
  its audience from the v1 report, and nothing asks for it: Muse writes only `history` Histories
  (`history.go:51,382`).
- **`--html`** draws the same page from the same file (`deal_history_page.go:39`), so it follows the
  page reader (section 7).

## 5. `deal checkpoint status --deal` on a v1 deal

Today it refuses (`deal_checkpoint_status.go:81`). Muse reads the result by name: `spec_version`
`capsule-cli-result/v1`, `deal_id`, `log_entries`, `checkpoint.{id, at, entries}` and
`witness.{state, extent, witnessed_mmr_size}` (actionstate-muse `receipt.go:96-120`).

**Proposed.** The command opens the store once, with `openDealStoreRead`
(`deal_checkpoint_status.go:151-216`, which provisions nothing, never migrates, and takes the shelf's
lock), and asks `isV1Deal` on that session. A v0 deal goes on in the same session: step 2 splits the
deal-log opening out of `openDealSessionRead` (`:85-102`) so status does not open and lock the shelf
a second time (capsule-evidence `go/store/shelf_lock_unix.go:16-31`). A v1 deal is read with plain
reads of its `deal_versions` row (`own_log_id`, `deal/go/store.go:424`) and its `deal_v1` row
(`own_agreement_id`, set only once the agreement is sealed, `deal/go/book.go:204-209`); `own_log_id`
is written before the agreement exists (`book.go:94-108`), so a deal with no `own_agreement_id` is
refused as having no book yet, even if an interrupted agreement left its log. It does not call
`v1DealOf`, whose `dealapi.Open` creates tables and adds missing columns (`deal_v1_store.go:44-76`;
`deal/go/store.go:146-182`). `openDealSessionRead` and `runDealRead` keep their v1 refusals (`:81`,
`:128`), since `deal disclosures` and the other read verbs share them (`deal_disclosures.go:34`). The
v1 path prints the same shape as v0's (`deal_checkpoint_status.go:221-249`):

| Case | `log_id` | `log_entries` | `checkpoint` | `witness` |
|---|---|---|---|---|
| no agreement of the holder's yet (offered, agreeing, declined, cancelled) | refused: "deal X has no deal book of yours yet: it opens at your agreement" | | | |
| book, no checkpoint | the book's | its size | `null` | `null` |
| book with a checkpoint | the book's | its size | the latest: `id` (SHA-256 of the statement), `at`, `mmr_size`, `entries`, `root` | as below |

**The witness state comes from the cadence's stamps.** A v1 deal needs a migrated store, and on a
migrated store every tick is a stamp (capsule-evidence `go/store/cadence.go:614-623`). A stamp's
receipt is kept on its own tick and bypasses the index `Cadence.Chain` reads (`cadence.go:861-870`),
so v0's path (`dealWitnessState`, `deal_cadence.go:415`) does not see it. A stamp holds a fact only
for a book that changed since its last fact (`go/store/shelf_stamp.go:705-709`), so a later stamp can
cover an unchanged book without naming it; the stamp proof finds the book's latest fact at or before a
stamp (`Cadence.StampProof`, `go/store/shelf_stamp_proof.go`). The v1 path therefore walks the
finished stamps from the newest, as `bestStampProof` does for `deal checkpoint proof`
(`deal_v1_proof.go:243-289`): for each, the stamp proof for the holder's agreement record id
(`own_agreement_id`), checked with `VerifyStampProof` (the book and shelf checkpoints signed by one
key, `shelf_stamp_proof.go:56-70`), whose book checkpoint is of the book's log; and the stamp's
receipts (`Cadence.Receipts`), verified under the profile's pinned witness. Unlike `bestStampProof`
it does not stop at an older checkpoint.

| What the stamps hold for the book | `witness` |
|---|---|
| a stamp proof binding the latest checkpoint (same digest), with a receipt that verifies | `witnessed`, `extent` `all`, `witnessed_mmr_size` that checkpoint's, `tick` and `tick_at` that stamp's |
| none, but a stamp proof binding an earlier checkpoint of the book, with a receipt that verifies, and the book's consistency proof from that checkpoint to the latest verifying | `witnessed`, `extent` `part`, `witnessed_mmr_size` the earlier checkpoint's, and `current` the state of the latest checkpoint by the rows below |
| a stamp proof binding the latest checkpoint, no receipt held yet | `pending`, with its `tick` |
| no stamp proof binds it yet | `scheduled` |
| receipts held for the stamp that binds it, none verifying under the pinned witness (a changed pin, a tampered receipt) | `unverified` |
| no witness configured | `not_configured` |

The words are v0's (`witnessStatus`, `deal_checkpoint_status.go:255-273`), which carries no step
counts. The path reads only the local store: it seals nothing, cuts no checkpoint and contacts no
witness, as the command's help says (`deal_checkpoint_status.go:29`).

## 6. `deal standard-history staple`

**Decided: no change.** The staple is `history_card/2` only (`deal_standard_history_staple.go:36-41`):
the profile's cadence chain as of the newest finished tick, with no deal counts, built by
`cadence.HistoryCard2` (`:75-88`). It reads no deal, so it serves a profile whose deals are x-deal-v1
as it serves one whose deals are v0. Staples always carry `history_card/2` (Steven's u539, 2026-11-22,
cited in asg-agent-team-ethan#391), and `history_card/1` is no longer an asked form (u632 Q3).

What #2568 saw is Muse's side: Muse asks `--derivation history_card/1`, and with `--standard-asked`
also `standard_history/1 --deal` (actionstate-muse `history_staple.go:32-33,82-91,108`). The staple
refuses both by design (`deal_standard_history_staple.go:92-101`). Muse's change under
actionstate-muse#423 is to staple `history_card/2`, and to get the standard card by a signed ask
(`deal respond`) rather than a staple.

Step 2 adds a regression test: a staple on an x-deal-v1 profile with one v1 deal after a tick.

## 7. The readers

Four readers check a History. Each reads a v1 member the same way and leaves v0 members as they are.

| Reader | Where | v0 member today | v1 member (proposed) |
|---|---|---|---|
| `capsulectl deal verify --bundle`, the plugin's reader verb | `deal_verify_history.go:85-250`, registered at `deal_verify_reader.go:151-152,237-244` | log `deal/<deal id>` (`:199-204`); audience from `x-deal-v0` (`:205-209`) | the entry's `profile` is `x-deal-v1`: the withheld-form check (section 3.2) and checks 1 to 6 of section 3.3 in place of the log check; the member's audience is the selection's (`history`) when it passes them; a v1 entry in a `keep` History fails `deal_audience_not_selected` |
| The History check, Python | `report/viewer/src/capsule_viewer/history/recompute.py:156-165,486-495` | `sealed_or_inline_report` reads `x-deal-v0` | the same rules, structurally and from the file alone (section 3.3, the trust boundary); never reads `x-deal-v0` for a v1 member (#2256) |
| The History check, JS | `report/viewer/src/capsule_viewer/static/history_card.js` (`check`) | the twin of the Python | the twin of the Python, kept equal |
| The sent-History page | `deal_history_page.go:39` loading `report/viewer/ts/src/history-selection-module.ts:228-268`, the viewer pinned at `deal/go/go.mod:10` | refuses a member with any disclosure; reads record times | passes a v1 member unchanged (no disclosure, Capsule times). Step 2 renders a v1 and a mixed History and changes the module only if that shows a gap |

Every finding a reader adds names the deal, as today's do: `deal_not_withheld_form:<id>`
(section 3.2), `deal_book_not_from_start:<id>` (check 1), `deal_book_header_mismatch:<id>` (checks 2
to 4), `deal_not_of_its_log:<id>` (check 5) and `deal_book_repeated:<id>` (check 6).

**Muse does not reach these readers today.** Muse checks a History with the core's
`capsulectl verify --bundle` and requires it to read the History extension
(actionstate-muse `history.go:581-629`). The core's verb passes no extension reader
(capsule-evidence capsulectl v0.1.18 `cli/verify_bundle.go:72-74`) and reports an extension it does
not read as `uninterpreted` (`:368-370`). So on capsulectl v0.1.18 Muse finds the History extension
with a status that is not `pass` and refuses every History, v0 or v1, with "reads the History as ...
not a pass for history; nothing is attached" (`history.go:621-622`). The History check is the
plugin's `capsulectl deal verify --bundle` (`deal_verify_reader.go:237-244`). Muse's change under
actionstate-muse#423 is to call that verb; it is outside this repository and is handed to Muse's lane
with this note.

## 8. Step 2: files and tests

**Files** (evidencebook, one PR, or one per reader if review asks):

- `deal/go/internal/deal/deal_history.go` and `deal_history_test.go`: v1 picks (section 4), the v1
  member and entry (section 3), the gate (section 3.4).
- `deal/go/internal/deal/deal_v1_countersign.go`: the withheld-form check as one function the producer
  and the reader call (section 3.2).
- `deal/go/internal/deal/deal_verify_history.go` and its tests: the v1 entry checks (sections 3.2, 3.3, 7).
- `deal/go/internal/deal/deal_checkpoint_status.go` and `deal_checkpoint_status_test.go`: the v1
  dispatch and the stamp walk (section 5).
- `deal/go/internal/deal/deal_standard_history_staple_test.go`: the v1 regression test.
- `deal/go/internal/deal/deal_history_page_test.go`: the page over a v1 and a mixed History.
- `report/viewer/src/capsule_viewer/history/recompute.py`, `report/viewer/src/capsule_viewer/static/history_card.js`
  and their tests (`report/viewer/tests/test_history_card_design.py`, `report/viewer/js-tests/history_card.test.js`,
  `report/viewer/tests/testdata/history/`).
- `report/viewer/ts/src/history-selection-module.ts`, `report/viewer/ts/src/wording/history-selection.en.json`
  and `report/viewer/ts/test/history-selection-module.test.ts`, as Sherlock answers W4 and where the
  render shows a gap; the `go.mod` pin of the viewer follows its release.
- `skills/deal/README.md:121` (the `deal history` row) and `deal history --help` for v1 picks; a
  `changelog.d/` fragment.

**Tests**, in four groups:

1. **Produced output.** A v1-only History and a mixed v0/v1 one whose v1 book has records after its
   checkpoint, each `capsulectl deal verify --bundle` VALID with the History claim passing and each
   nested verdict VALID, both counts in the summary and the later records absent from the member;
   accepted by both twins and rendered by the page. A member whose records are reordered and whose
   digest is sealed over that order, which passes. A paid v1 deal with a payer leg, a payee leg with
   fees, and a merchant-order reference. A History written before the change, kept as a fixture,
   verifying the same in every reader; v0 members built under a fixed clock and keys equal before and
   after (a History file is never byte-equal across runs: its nonce, log, times and signature differ,
   `deal_history.go:192-245`). An ML-DSA History verifying with its key among the candidates and
   failing without it, and its page refused as today.
2. **Malformed files given to verify and the twins.** A v1 entry whose header has another
   `subject_ref`, another `book_id` or another digest; a member whose records are reordered with the selection's digest left as sealed (fails
   `deal_bundle_not_the_selected_one`); a member
   that starts after seq 1; two entries with one `book.log_id`; two books of one holder swapped
   between entries; a member re-sealed with an `effect`, an unlisted Capsule member, a settlement that
   is not a payer or payee leg, a valid witness receipt in its checkpoint, another extension, or
   another bundle member; a v1 member with a disclosure; a member whose
   shown log id disagrees with its signed checkpoint; a v1 entry in a `keep` History; a tampered
   member. Each fails with its named finding in verify, and in both twins where section 3.3 says they
   check it.
3. **Producer refusals, which write no file.** No agreement yet; no checkpoint; an old-layout store; a
   payment reference holding a private value recorded after the checkpoint; a mixed selection with one
   refused v1 member; `--audience keep` with a v1 pick; and a pending journal record that stays pending
   after the call. A v0-only pick beside an unpicked v1 deal whose report cannot be computed is not
   refused.
4. **Standalone verbs.** `deal checkpoint status` on a v1 deal in each row of section 5's two tables,
   an unchanged book witnessed by a later stamp that holds no fact for it, a changed witness pin, an
   interrupted agreement (log id set, no agreement), ordinary v0 status in the same session, an
   earlier store schema and a read-only profile, asserting
   the store and the book's checkpoints are unchanged and no witness is called; `deal disclosures` and
   the other `openDealSessionRead` verbs still refusing a v1 deal; the staple on a v1 profile.

## 9. Questions for Sherlock

Sherlock answered on 2026-12-21 at 08a41a03 (recorded on #2568,
https://github.com/action-state-group/evidencebook/issues/2568#issuecomment-7931889165):
D1, W2 and W3 confirmed; W1 not confirmed and sent to Steven; W4 held on W1. The build may start on
everything except paid deals in Histories, which wait for Steven's answer (see the end of this
section).

Door confirmation (no product meaning, inside the neutrality boundary), each engineering's call if he
agrees:

- **D1.** The v1 History member is the existing withheld form (section 3.2), and the selection entry
  gains `profile` and `book` for a v1 deal (section 3.3) in the private kind `x-history-selection/v0`.

What confirmation on user-visible behavior:

- **W1.** The file: a History over v1 deals carries what one over v0 deals carries. For each deal:
  its record times and how many records it holds, and on a settle record the leg the holder observed,
  with its amount, any fee, and its payment reference (a merchant order's domain and order number
  included) (section 3.4). It does not carry a v1 deal's rows, start or settlement, so the History
  card says nothing about whether a v1 deal went as agreed (section 3.5).
- **W2.** The refusals of section 4, including `--audience keep` for v1 picks, and their words.
- **W3.** `deal checkpoint status` on a v1 deal reads the deal book and its stamps (section 5), and
  refuses before the holder's agreement.
- **W4.** The page: it says "no items, names, addresses or prices in this copy" and "Items,
  categories, names, addresses and prices are not in this copy" (`history-selection.en.json:20,35`),
  but a paid deal's file, v0 or v1, carries the amount in its settle legs. Either the page's words
  change, saying what the file carries, or a paid deal's legs must not travel in a History (which
  would refuse every paid deal, since a Capsule cannot drop its signed `settlement`). This note
  proposes changing the words.

**Open for Steven: may a History sent to someone else include paid deals?** Sherlock: matching v0 is
not enough, because v0 already goes past the Muse personal-evidence PRD. Its FR-6 keeps only each
record's `timestamp` and `effect.status`, and its FR-10 rules out any price of a former counterparty
(action-state-ops `_work/history-interop/prd/PRD_MUSE_PERSONAL_EVIDENCE_V0_1.md:118,122`). A settle
leg carries the amount. A merchant order carries the shop's domain and order number, which the share
gate lets through by design (section 3.4). Sherlock recommends:

- yes, if the page says the file carries each payment's amount and reference, and the holder is told
  before the file is written;
- a deal whose payment reference names a shop is refused for now, so card checkouts recorded with a
  shop domain stay out of Histories.

Step 2 builds everything else now. Paid deals in Histories, the W4 wording and any added W2 refusal
wait for Steven's answer, and no release carries paid deals in Histories before it. The same answer
settles evidencebook#2569 for v0.

**Answered (2026-12-22, Steven through Sherlock):** yes, on Sherlock's terms, for v0 and v1 deals,
overriding FR-6 and FR-10 for this case only. evidencebook#2569 builds it: `deal history` refuses a
deal whose copy carries a payment, writing no file, unless the holder passes `--with-payments`; it
refuses a deal whose payment reference is a merchant order even then; and the History page, for a
file with a paid deal, says "Items, categories, names and addresses are not in this copy. It does
carry each payment's amount and payment reference." in place of the "no prices" lines.

For Steven, through Sherlock only if Sherlock routes it: whether a History should ever show a v1
deal's report (option B or C of section 3.1). This note does not propose it.

## 10. Where the sources disagree

- #2256 says the carrier "is open in capsule-cli#264". u631 superseded that plan (section 1);
  corrected on #2256 (issuecomment-7930170353).
