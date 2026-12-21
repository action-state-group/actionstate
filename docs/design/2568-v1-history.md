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
   `deal_v1_witnessed.go:9-12`): a stamp proof shows the holder's shelf checkpoint and log position.
8. **One signer.** Every record a History carries is signed by the selection record's key
   (`deal_verify_history.go:214-222,231-233`). v1 deal-book records are sealed with the profile's signing
   key (`deal_v1_store.go:67`), the key `deal history` seals the selection with.

## 3. The v1 deal copy in a History

### 3.1 The options

| Option | What it is | Against the constraints |
|---|---|---|
| A. The withheld form | `v1WithheldBundle` and `withheldForm` (`deal_v1_countersign.go:76-148`): the deal book's bundle at a checkpoint with every disclosure removed, of the extensions only `producer-key/v1` (`:107`), each Capsule limited to `withheldCapsuleMembers` (`:53-57`) and checked as a reader checks it. Built for the countersigner, who also sees no payload. | Fits 3, 4, 7 and 8 as it is. Fails 5 alone: nothing in it names the deal (section 3.3). |
| B. The audit copy | `deal report --share audit` (`PROFILE.md:714-731`): the counterparty report with no witness evidence, the agreement, the records the rows rely on, and the offer when it names no `ask`. | Discloses payloads (the agreement's rows and amounts, the offer's item and price) to anyone the History is sent to, against 3 and u874's privacy blocker (ops `neutral/inbox.md`, 2026-10-12: a History is "a file a person SENDS"). Would make a v1 History show more than a v0 one. |
| C. A new `x-deal-v1` history block | A v1 counterpart of v0's `{"audience": "history", "deal_id"}`. | Against 4: changes what PROFILE.md lets travel to anyone, a public profile text change. |

**Proposed: option A.** It discloses what a v0 History copy discloses and no more (section 3.4),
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

`steps_after_checkpoint` for a v1 entry is the number of the book's records after that checkpoint
(the book's size minus the checkpoint's entries), as for v0 it is the steps after the checkpoint
(`deal_history.go:175`).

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
entry, from the file alone:

1. `book.agreement_header` is a store header (capsule-evidence `go/store/record.go:180-215`) with
   `seq` 1, `book_id` equal to `book.log_id`, and `subject_ref` equal to the entry's `deal_id`;
2. its digest is the `agent_input_digest` of the member's first record Capsule, the record at seq 1
   (`model_attestation.compute_attestation.agent_input_digest`, which the withheld form keeps,
   `deal_v1_countersign.go:125-130`);
3. the member's signed checkpoint names `book.log_id` (in place of v0's `deal/<deal id>`,
   `deal_verify_history.go:199-204`);
4. no two entries name the same `book.log_id`.

Together these tie the member to the deal id through the holder's own signed first record, so a
substituted or repeated book fails. What stays holder-stated is unchanged: the recipient and each
`steps_after_checkpoint`.

What the header shows beyond the member: its `committed_at` (the Capsule's `timestamp` already shows
it), `record_type` and `epistemic_type` (constants), `links` (empty at seq 1), and
`payload_commitments`, the SHA-256 of the agreement payload. The payload names the counterparty's key
and the deal's nonces, so the digest gives no practical way to confirm a guessed payload.
`counterparty_ref` and `principal_ref` are not set by an x-deal-v1 book entry (`name_rulings.go:30-31`).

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
settle record the leg the holder observed (`settlement`: amount, currency, payment reference, status,
observed time; `deal/go/payer.go:192-207`). The offer, the agreement's rows, every statement's value
and every name stay in the withheld payloads.

**Proposed: the producer runs the v1 share gate for the `audit` audience on each v1 member.** It is
the strictest gate a v1 copy has (`v1GateScrubbed`, `deal_v1_merchant_order.go:156-180`: the generic
gate on the copy with payment references blanked, then each reference against the deal's private
values, then the audit short-identifier check). That mirrors v0, whose member passes the gate of both
shared audiences (`deal_history.go:358-364`). A member the gate refuses fails the whole call, and no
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

- **Picking a v1 deal.** The known set is `deal list`'s: v0 listings plus `v1Listings`
  (`deal_v1_list.go:58`), not only the v0 step index (`deal_history.go:140-156`, today's
  `unknown deal`). Each pick is dispatched on `isV1Deal` (`deal_v1.go:69-86`). A History may hold v0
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
  page reader (section 6).

## 5. `deal checkpoint status --deal` on a v1 deal

Today it refuses (`deal_checkpoint_status.go:81`). Muse reads the result by name: `spec_version`
`capsule-cli-result/v1`, `deal_id`, `log_entries`, `checkpoint.{id, at, entries}` and
`witness.{state, extent, witnessed_mmr_size}` (actionstate-muse `receipt.go:96-120`).

**Proposed.** For a v1 deal the command reads the holder's deal book (`d.OwnLogID`) in the same
read-only session (`openDealSessionRead`, `deal_checkpoint_status.go:55-84`; the `runDealRead`
refusal at `:128` is another verb's path) and prints the same shape as v0's
(`deal_checkpoint_status.go:221-249`):

| Case | `log_id` | `log_entries` | `checkpoint` | `witness` |
|---|---|---|---|---|
| no agreement of the holder's yet (offered, agreeing, declined, cancelled) | refused: "deal X has no deal book of yours yet: it opens at your agreement" | | | |
| book, no checkpoint | the book's | its size | `null` | `null` |
| book with a checkpoint | the book's | its size | the latest: `id` (SHA-256 of the statement), `at`, `mmr_size`, `entries`, `root` | as below |

The witness state is the cadence's chain for that checkpoint, read as v0 reads it
(`dealWitnessState`, `deal_cadence.go:415-465`, then `witnessStatus`, `deal_checkpoint_status.go:255-274`):
`witnessed` with `extent` `all` or `part` and `witnessed_mmr_size`, `unverified`, `pending`,
`scheduled` or `not_configured`. `Cadence.Chain` takes any log's checkpoint statement
(capsule-evidence `go/store/cadence_chain.go:20-35`). Step 2 checks first that the cadence's ticks
carry a v1 book's checkpoints as leaves, so `Chain` finds them. If they carry the book only through
its shelf facts, which the stamp proof binds (`bestStampProof`, `deal_v1_proof.go:243-300`), the state
is read from the newest finished stamp that covers the checkpoint and its receipts, verified under the
profile's pinned witness. That path also reads only the local store. Either way the command seals
nothing, cuts no checkpoint and contacts no witness, as its help says (`deal_checkpoint_status.go:29`).
`steps_witnessed` and `steps` count the book's records.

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
| `capsulectl deal verify --bundle` (also behind `presentation build`'s verdict) | `deal_verify_history.go:85-250`, registered at `deal_verify_reader.go:151-152,237-244` | log `deal/<deal id>` (`:199-204`); audience from `x-deal-v0` (`:205-209`) | the entry's `profile` is `x-deal-v1`: checks 1 to 4 of section 3.3 in place of the log check, and the member's audience is the selection's (`history`) when it carries no extension but `producer-key/v1` and no disclosure; a v1 entry in a `keep` History fails `deal_audience_not_selected` |
| The History check, Python | `report/viewer/src/capsule_viewer/history/recompute.py:156-165,486-495` | `sealed_or_inline_report` reads `x-deal-v0` | the same rule as verify, from the file alone; never reads `x-deal-v0` for a v1 member (#2256) |
| The History check, JS | `report/viewer/src/capsule_viewer/static/history_card.js` (`check`) | the twin of the Python | the twin of the Python, kept equal |
| The sent-History page | `deal_history_page.go:39` loading `report/viewer/ts/src/history-selection-module.ts:228-268`, the viewer pinned at `deal/go/go.mod:10` | refuses a member with any disclosure; reads record times | passes a v1 member unchanged (no disclosure, Capsule times). Step 2 renders a v1 and a mixed History and changes the module only if that shows a gap |

Every finding a reader adds names the deal, as today's do: `deal_book_header_mismatch:<id>` (check 1
or 2), `deal_not_of_its_log:<id>` (check 3) and `deal_book_repeated:<id>` (check 4).

## 8. Step 2: files and tests

**Files** (evidencebook, one PR, or one per reader if review asks):

- `deal/go/internal/deal/deal_history.go`: v1 picks (section 4), the v1 member and entry (section 3).
- `deal/go/internal/deal/deal_verify_history.go`: the v1 entry checks (section 3.3, section 7).
- `deal/go/internal/deal/deal_checkpoint_status.go`: the v1 path (section 5), and
  `deal_cadence.go` if the stamp path is needed.
- `deal/go/internal/deal/deal_standard_history_staple_test.go`: the v1 regression test.
- `report/viewer/src/capsule_viewer/history/recompute.py`, `report/viewer/src/capsule_viewer/static/history_card.js`
  and their tests (`report/viewer/tests/test_history_card_design.py`, `report/viewer/js-tests/history_card.test.js`,
  `report/viewer/tests/testdata/history/`); `report/viewer/ts/src/history-selection-module.ts` only if
  section 7's render shows a gap, then the viewer release the `go.mod` pin follows.
- `capsulectl/skills/deal` references and `deal history --help` text for v1 picks; a `changelog.d/` fragment.

**Tests**, in four groups:

1. **Produced output.** A v1-only and a mixed v0/v1 History, each `capsulectl deal verify --bundle`
   VALID with the History claim passing and each nested verdict VALID, accepted by both twins and
   rendered by the page. A v0-only History byte-identical to one written before the change.
2. **Malformed files given to verify and the twins.** A v1 entry whose header has another `subject_ref`,
   another `book_id` or another digest; two entries with one `book.log_id`; two books of one holder
   swapped between entries; a v1 member with a disclosure; a v1 entry in a `keep` History; a tampered
   member. Each fails with its named finding in verify and both twins.
3. **Producer refusals, which write no file.** No agreement yet; no checkpoint; an old-layout store;
   a member the share gate refuses (a private value typed as a payment reference); a mixed selection
   with one refused v1 member; `--audience keep` with a v1 pick.
4. **Standalone verbs.** `deal checkpoint status` on a v1 deal in each row of section 5's table,
   asserting the store and the book's checkpoints are unchanged and no witness is called (the
   witness client stubbed to fail); the staple on a v1 profile.

## 9. Questions for Sherlock

Door confirmation (no product meaning, inside the neutrality boundary), each engineering's call if he
agrees:

- **D1.** The v1 History member is the existing withheld form (section 3.2), and the selection entry
  gains `profile` and `book` for a v1 deal (section 3.3) in the private kind `x-history-selection/v0`.

What confirmation on user-visible behavior:

- **W1.** A History over v1 deals shows what one over v0 deals shows: each deal's record times and how
  many records it holds, and on a settle record the leg the holder observed (section 3.4). It does not
  show a v1 deal's rows, start or settlement, so the History card says nothing about whether a v1 deal
  went as agreed (section 3.5).
- **W2.** The refusals of section 4, including `--audience keep` for v1 picks, and their words.
- **W3.** `deal checkpoint status` on a v1 deal reads the deal book (section 5), and refuses before
  the holder's agreement.

For Steven, through Sherlock only if Sherlock routes it: whether a History should ever show a v1
deal's report (option B or C of section 3.1). This note does not propose it.

## 10. Where the sources disagree

- #2256 says the carrier "is open in capsule-cli#264". u631 superseded that plan (section 1);
  corrected on #2256 (issuecomment-7930170353).
