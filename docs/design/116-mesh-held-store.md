# evidencebook#116 item 8: Mesh's held store

Design note for [evidencebook#116](https://github.com/action-state-group/evidencebook/issues/116),
section 7 item 8 of its [design note](https://github.com/action-state-group/evidencebook/issues/116#issuecomment-7202305315)
(the custody and record-kind profile v0): "Mesh's held files onto the shelf". Written 2026-11-29
CST. Code references are to Mesh-LLM/capsules-plugin `419128a2` (`mesh:`, under
`crates/evidence-plugin/src/` unless the path starts with `docs/`, `web-ui/`, `vectors/` or is
`INSTALL.md`), evidencebook `4b215ae` (bare paths), capsule-emit 0.0.15 and capsule-emit-artifact
0.0.4 (the versions the plugin pins, capsules-plugin `crates/evidence-plugin/Cargo.toml:156-164`), and
evidence-network/loop `1d0f2b1` (`loop:`). The references to the `checkpoint_equivocation` record
(section 4) are to capsules-plugin `3d83b041`, the merge commit that holds it (`mesh3:`, under the
same `crates/evidence-plugin/src/`). This note builds nothing; section 9 lists the follow-up PRs.

## 1. Resolution: the files are not moved

**Item 8 is resolved as "not moved".** Mesh's held files stay where they are, beside the chain in
`ledger/`, and are the Mesh profile's one held store. This note adds what the contract (#116
section 2) found missing, a retention rule, and states the mapping, citing records, crash and
replay behaviour that the contract asks every implementation to state. No migration runs, no
sealed record changes and peers see no change. The reasons, each checked in code:

1. **The shelf's received store cannot take Mesh's records without inventing positions.** It
   takes a record whose own bytes give, through the profile's `Read`, an authenticated log id,
   position and predecessor, and counts a prefix per sender log (`shelf_receive.go:89-110`; Rust
   `rust/evidencebook/src/shelf/receive.rs:95`). A Mesh half is one sparse leaf of its sender's
   whole chain. A bare push carries no position at all; a bundle's `leaf_index` comes from a CLL
   proof carried beside the record, not from the record (`mesh:record_push_receive.rs:388-412`,
   `:735-808`), and `Read` sees only the record.
2. **The citing record's originals cannot take the items already held.** A Mesh record is a
   capsule-emit `Record` in the shelf's artifact store (`docs/design/254-shelf.md` §2.5), appended
   with its signed statement as its only artifact (capsule-emit `src/ledger.rs:381-386`), and a
   stored record is immutable (capsule-emit-artifact `src/store.rs:15-16`). The citing records a
   running node has already sealed cannot gain an original. Holding only new items as originals
   would need a new capsule-emit append call and would still leave every existing item in the
   files, so readers would look in two places for one kind of item, for no custody gain.
3. **A third store on the shelf (a host table in `ledger/shelf.db`) is not needed for custody and
   costs a risky migration.** The plan review (round 0, section 10) showed what that move must
   keep: every file's exact lines and their order, duplicates and unparseable lines included,
   because four files are checkpointed line by line; lookups by the digests citing records
   commit, which are not line digests; a cutover in which no write is lost; and a reader change
   in the plugin and in loop before any file is archived (section 8 lists them). Item 24 asks
   for one store per profile keyed by digest, which the files already are (reason 4). The move
   is kept as a later option tied to a named need (section 8).
4. **The files already meet "keyed by digest", and "cited by a record the holder signed" for
   every item except the three section 4 lists.** A
   record (a pushed half, a Goose step, a stage record, a delivered verdict) is held only after
   its `capsule_id` recomputes from its bytes (`mesh:record_push_receive.rs:620-631`), so the
   `capsule_id` is a SHA-256 content digest; it is also the record's leaf in its sender's chain
   (`mesh:record_push_receive.rs:776-779` verifies the inclusion proof with the `capsule_id` as
   the leaf body digest), which is what the received store means by a record's digest
   (`shelf_receive.go:90-93`). Every other cited item is stored with, or named by, the SHA-256
   digest its citing record commits (section 3). Three items have no citing record of their own
   (section 4). Sherlock2 answered that D-27's test is reliance, not holding: those three need
   none, and the equivocation evidence got one citing record, a capsules-plugin change of its own
   (sections 4 and 9; merged). Moving the files would not change this either way.

What the move would have fixed besides custody is cost, not correctness: each receive scans the
whole provenance file for a duplicate (`mesh:record_push_receive.rs:577-581`), and a crash can
leave a torn fragment (section 7). The first is the named need section 8 ties the later option
to. Section 7 also lists three crash gaps in today's writers, found in this review; they are fixes
inside the files' writers, not reasons to move the files, and are filed as
[capsules-plugin#432](https://github.com/Mesh-LLM/capsules-plugin/issues/432) (section 9).

## 2. The bar and the rulings

- **The bar.** Roadmap 3.7: "Custody and record-kind profile v0 (pre-I-D): the held store, the
  citing purposes, the decision record kinds; one table for all three implementations"
  (company-internal-all `architecture/Action_State_Evidence_Roadmap_2026-10-25.md:76`).
- **The rulings.** D-27, the custody invariant: "nothing in a chain is anyone else's word; foreign
  evidence is held by digest and cited by a record the holder signed". Item 24: "One held store
  per profile, keyed by digest; peer bundles held in full when a reconcile relied on them, by
  digest otherwise" (company-internal-all `architecture/ARCHITECTURE.md` §13, Steven's commit
  `a8180c9`; confirmed by Sherlock2 on
  [#116](https://github.com/action-state-group/evidencebook/issues/116#issuecomment-6491944115)).
  The later #116 rulings (DECISION u647, u661, u662, u663 and u666, action-state-ops
  ops record) settle subjects and disclosure, not held storage. No ruling on how Mesh
  stores held items was found (searched the eight ops lanes for "held store",
  "received-capsules", "ask-replies", "retention" and "#116").
- **Status when this note is accepted:** the custody profile's held store has an accepted design
  for all three implementations; the #116 section 2 table's "Mesh: none defined" retention cell
  is filled (section 5). The one build step left is the capsules-plugin docs PR (section 9).
- **What it supersedes.** #116 section 7 item 8 ("Maps each of Mesh's held files and
  `ask-replies/` onto the received store and originals ... then the Mesh PR") is replaced by this
  note. `docs/design/254-shelf.md` §7.1 ("the plugin's own files ... stay where they are") stands.

## 3. The mapping: what is held, under which digest

The node's chain is one host log on its shelf, `ledger/shelf.db` (`mesh:chain_store.rs:1-38`;
`docs/design/254-shelf.md` §7.1), opened with no receive profile: "This node receives nothing
into its host log" (`mesh:chain_store.rs:596-597`). Foreign evidence is held beside it:

| Held item | Where | Its digest, as the citing record commits it | How it is found by that digest |
|---|---|---|---|
| A received record: a pushed half (`via` `push` or `ask`), a Goose deal step (`via` `operator`), a record a referee pushed | one line of `received-capsules.jsonl`, the record re-serialized from the parsed body (`mesh:record_push_receive.rs:419-420`) | its `capsule_id` (`counterparty_half`'s reference, `mesh:producer/capsule.rs:937-942`) | the line's own `capsule_id` (`mesh:evidence_panes.rs:425-445`) |
| Its receipt facts: sender, carrier, time, signature verdict | one line of `received-provenance.jsonl`, `{capsule_id, received_from, via, received_at, signature_ok}` (`mesh:record_push_receive.rs:421-431`) | Mesh bookkeeping, not foreign evidence. The citing record's `received_half` block seals its own receipt facts, taken when the citing record is sealed: sender and carrier from that call, and a fresh time floored to the minute (`mesh:record_push_bridge.rs:596-618`, `mesh:producer/capsule.rs:883-892`). After a failed seal and a later replay they can differ from the provenance line, which records the first receive | the line's `capsule_id` |
| A bundle's inclusion proof and the sender's signed checkpoint for a held half | one line of `received-inclusion.jsonl` per distinct pair of half and checkpoint, holding both objects and `half_capsule_id` (`mesh:record_push_receive.rs:442-453`; the duplicate test, `:843-861`) | `inclusion_proof_digest`, the SHA-256 of the proof's RFC 8785 form, and `checkpoint_digest`, the checkpoint's signing digest (`mesh:record_push_receive.rs:790-805`), both stored on the line | the line's two digest members, as `received_reply` reads them (`mesh:record_push_receive.rs:471-484`) |
| A split's stage record | one line of `received-split-stage-records.jsonl`, `{main_capsule_id, received_at, capsule}` (`mesh:record_push_receive.rs:432-438`) | its `capsule_id`, which the main record's coordinator receipt names (`mesh:record_push_receive.rs:1061-1080`) | the nested record's `capsule_id` |
| A Goose half's checkpoint statement | one line of `received-deal-halves.jsonl` per distinct statement, with the deal, keys and step ids (`mesh:deal_half_receive.rs:665-705`) | no citing record commits it; each step is a received record above | the line's `statement` and `step_capsule_ids` |
| A referee's delivered verdict | one line of `received-adjudications.jsonl`, the verdict's facts, `hold_key`, sender, time and the verdict record (`mesh:referee/hold.rs:296-308`) | the verdict's `capsule_id` (`adjudication_received`'s reference, `mesh:producer/capsule.rs:1693-1696`) | the line's `verdict_capsule_id` (`mesh:adjudication_records.rs:103-122`) |
| A reply to this node's own ask | the file `ask-replies/<sha256>`, the bytes as read (`mesh:ask_book.rs:398-399`, `:426-450`) | the SHA-256 of those bytes, sealed as `response_digest` (`mesh:ask_book.rs:398`, `:411`) | the file name, read back checked against the digest (`mesh:ask_book.rs:480-526`) |

So the **key change from `capsule_id` to digest** is none in value: for a record the `capsule_id`
is the digest, and for every other cited item the line already holds the digest its citing record
commits. Nothing is re-keyed. The exceptions are section 4's uncited items: a Goose checkpoint
statement is found by the statement itself and no record commits a digest of it, and later
inclusion proofs are held with no record committing them; section 10's question 3 covers them.
The two checkpoints of an equivocation pair are cited by their signing digests (section 4).

Two more files hold foreign material and are not in the item's six: `checkpoint-equivocations.jsonl`
keeps two checkpoints whose signatures verify under one signing key and whose roots differ at
one size, as evidence
(`mesh:record_push_receive.rs:397-408`, `:870-884`), and `rejected-record-pushes.jsonl` keeps
this node's own refusals, capped at 4 MiB (`:150-160`). The first is held under the same
retention rule (section 5) and is cited by section 4's `checkpoint_equivocation` record; the
second is this node's own record. `issued-adjudications.jsonl` and
`requested-adjudications.jsonl` hold this node's own verdicts and asks, not foreign evidence.

## 4. The citing records Mesh keeps

The first four are unchanged. Each is sealed on the chain through the one writer path after the
held write; for an inbound push or delivery, before the sender is acknowledged (seal before ack,
`mesh:record_push_bridge.rs:545-548`). The fifth is new in capsules-plugin
[#438](https://github.com/Mesh-LLM/capsules-plugin/pull/438), and its references are to `mesh3:`
(`3d83b041`):

| Citing record (profile purpose) | Cites | Sealed by | At most |
|---|---|---|---|
| `counterparty_half` | a received record, by `capsule_id` | `mesh:capsule_emit.rs:1897-1980` | one per foreign `capsule_id`, whichever sender or carrier (`Ledger::cites_counterparty_half`) |
| `counterparty_inclusion` | a held proof and checkpoint, by their two digests | `mesh:capsule_emit.rs:1981-2019`, `mesh:producer/capsule.rs:1203-1275` | one per held half (`cites_counterparty_inclusion`) |
| `adjudication_received` | a delivered verdict, by `capsule_id` | `mesh:record_push_bridge.rs:402-450` (`seal_received_verdict`) | one per verdict |
| `evidence_response` | a reply, by `response_digest` | `mesh:ask_book.rs:357-416` | one per request (the crate refuses a second outcome) |
| `checkpoint_equivocation` | the two checkpoints, by signing digest, one `references[]` entry each, with the key, log and size and which digest was held first | `mesh3:equivocation_citation.rs:25-76` (`seal_uncited`), `mesh3:producer/capsule.rs:1310-1357`; run in the receive step after the evidence line is kept and the refusal is made (`mesh3:record_push_bridge.rs:538-540`, `:548-560`) and at start (`mesh3:main.rs:2112-2124`) | one per unordered pair of digests for a key and log, whichever sender (`mesh3:producer/index.rs:62-65`) |

Three held items have no citing record of their own today, and this note keeps that:

- a stage record: no record of this node commits it; the foreign main record's coordinator
  receipt names it, and this node's `counterparty_half` cites that main record;
- a Goose half's checkpoint statement: no record commits it; its steps are cited one by one.
  Nothing reads it as a checkpoint claim today: its only reader is the writer's own duplicate
  test (`mesh:deal_half_receive.rs:680-684`; no other plugin code, loop or web UI reads
  `received-deal-halves.jsonl`). A reader that relies on it as a checkpoint claim needs a citing
  record first;
- a second or later inclusion proof for a half already covered: held on its line; the first
  proof's `counterparty_inclusion` is the half's only one.

Sherlock2's answer (section 10): D-27's test is reliance, not holding. The stage record, the
Goose checkpoint statement (on the condition above) and the later inclusion proof need no citing
record. The equivocation checkpoints did, and now have one: when the receiver keeps a pair of
checkpoints with different roots, the node seals one `checkpoint_equivocation` record citing both checkpoints by signing digest
(section 9). The record states what the holder holds: two checkpoints whose signatures verify
under one signing key, for one log, with different roots at one size (found either at the
checkpoints' own size or through a checkpoint's link to its predecessor), held by the node, and the
transport sender of the later one at first detection. The
checkpoints stay in `checkpoint-equivocations.jsonl`. The registry row is
[agent-action-capsule#732](https://github.com/action-state-group/agent-action-capsule/pull/732),
`spec/REGISTRY.md:333` at `2a07d209`.

## 5. Retention

**One rule for every held item: it is kept for the life of the node history that received it.**
Nothing in `received-*.jsonl`, `checkpoint-equivocations.jsonl` or `ask-replies/` is deleted or
rewritten by the plugin (the writers only append, `mesh:record_push_receive.rs:583-606`,
`mesh:referee/hold.rs:414-430`, `mesh:ask_book.rs:426-450`). Starting a new history moves the
whole `ledger/` directory, these files with it, to `archive/<n>/`, where they are kept whole
(`mesh:owner_maintenance.rs:16-20`, `:325-337`), under their old log ids. Only the chain's fetch
path answers "archived" for a record of an old history (`is_archived` searches chain records,
`:263-275`); no reader resolves a held item from the archive, so an archived held item is kept on
disk, not served. This is what the
plugin does today, written down as the profile's rule; it matches the received store's default,
"the life of the shelf, so nothing is ever deleted" (`shelf_receive.go:116-121`).

No deletion path is built. Deleting a counterparty's data before its history ends would be a
retention question for Steven, as the #116
[correction](https://github.com/action-state-group/evidencebook/issues/116#issuecomment-7203858786)
says of evidencebook's peer bundles.

## 6. Migration of existing node files

None. The files stay, in their format, under their names; the retention rule describes what every
node already does, so it applies to existing files unchanged.

## 7. Crash and replay

As the plugin behaves today, stated here so the contract has it for Mesh:

- **One receive at a time.** The receiver holds a process mutex (`mesh:record_push_receive.rs:133`,
  `:229`) under the data directory's writer lock; each line is appended and `fsync`ed
  (`:583-606`).
- **Replay.** A record already held is not written again, whichever sender id it comes under
  (`:415-420`, `already_held` over the provenance file, `:577-581`); a proof already held for the
  same half and checkpoint is answered from its line (`:393-396`); a checkpoint that contradicts a held one
  is refused and its evidence kept (`:397-408`), and the pair is cited by one
  `checkpoint_equivocation` record, which a replay of the same pair does not repeat
  (`mesh3:producer/index.rs:62-65`). A delivered verdict already held is answered from
  its line (`mesh:referee/hold.rs:236-242`), and a Goose statement already held adds no line
  (`mesh:deal_half_receive.rs:680-684`). Each citing record dedups on what it cites (section 4),
  so a replay seals nothing new.
- **A crash between the held write and the citing seal** leaves the item held and uncited, and
  the sender unacknowledged, so the sender pushes again and the replay seals it
  (`mesh:record_push_bridge.rs:545-548`, `:258-268`); a verdict whose record fails to seal is
  refused instead of acknowledged (`:338-350`). If the sender's retry queue expires first, the
  item stays held and uncited; a payer's terms legs are pushed again at the next start
  (`mesh:leg_catch_up.rs:1-40`), other halves are not. Replay retries the citation; it does not
  restore every held part (the second gap below). A contradicting pair kept as evidence whose
  citing record was not sealed, because of a crash or a failed seal, is cited at the next replay of
  the pair or at the next start, which sweeps the evidence file for pairs not yet cited
  (`mesh3:record_push_bridge.rs:548-560`, `mesh3:main.rs:2112-2124`).
- **A torn line** (a crash mid-append) in the files `record_push_receive` writes is skipped and
  counted by their readers, and the next append starts on its own line
  (`mesh:record_push_receive.rs:550-576`, `:583-606`); a fragment is a checkpoint leaf only once a
  newline ends it (`mesh:ledger_checkpoints.rs:12-17`).
- **An ask reply** is written to a temporary file and hard-linked into place before its digest
  is sealed (`mesh:ask_book.rs:420-450`), so a sealed `response_digest` always has its bytes. At
  the next start, a request whose window has closed with no outcome gets its `recorded_absence`,
  and one whose window is still open gets a timer that closes it (`mesh:ask_book.rs:546-592`,
  `mesh:main.rs:2115-2126`).

**Three gaps in today's writers**, found in this review, pre-existing and not changed by this
note (filed as [capsules-plugin#432](https://github.com/Mesh-LLM/capsules-plugin/issues/432), section 9):

1. **A torn verdict line swallows the next one.** `received-adjudications.jsonl`'s writer appends
   without first ending a torn fragment (`mesh:referee/hold.rs:414-422`), unlike
   `record_push_receive`'s; the next delivery's line then joins the fragment into one unparseable
   line, which the reader drops without counting (`mesh:referee/hold.rs:148-156`). That verdict can
   be cited by `adjudication_received` while its held line is unreadable.
2. **Replay can leave a split's stage records missing.** The receiver writes the half, then its
   provenance, then each stage record, and writes none of them for a half whose provenance is held
   (`mesh:record_push_receive.rs:419-438`, `:577-581`). A crash after the provenance line, or
   between stage records, leaves those stage records missing for good; a replay finds the
   provenance and writes none. A crash between the half's line and its provenance line has the
   opposite effect: a replay appends the half again, and the file keeps both lines, since its
   checkpoints count every line.
3. **A reply can be kept and never recorded.** A crash after the reply's bytes are linked into
   `ask-replies/` and before the `evidence_response` record is sealed leaves the bytes with no
   record (`mesh:ask_book.rs:398-425`); the next start does not look for them, and the request's
   window closes as a `recorded_absence`.

## 8. The later option: a held store in `shelf.db`

Moving the files into a host table on the node's shelf is worth its migration only for a named
need: the duplicate scan on each receive (`mesh:record_push_receive.rs:577-581`) measured as a
cost on a real node, or a reader that must find held items through the shelf. A lane that takes it
up starts from these requirements, from the plan review of this item (section 10):

1. **Keep the cited digests as lookup keys.** Citing records commit `capsule_id`s, the proof's
   RFC 8785 digest and the checkpoint's signing digest, and the verdict and stage records sit
   inside wrapper lines. The store indexes those, not only line digests, and no citation is
   rewritten.
2. **Keep each stream's lines exactly.** Four files are checkpointed line by line, every complete
   line a leaf, duplicates and unparseable lines included (`mesh:ledger_checkpoints.rs:12-17`,
   `mesh:docs/LEDGER-CHECKPOINTS.md`). The store keeps file identity, line order and exact bytes
   apart from digest lookup, keeps historical duplicates, and leaves an unterminated tail out of
   the stream.
3. **Recover only what can be rebuilt.** A citing record needs facts the receiving call had
   (the key acceptance, a controller binding, the request a reply answers;
   `mesh:record_push_bridge.rs:603-647`, `mesh:ask_book.rs:398-425`). A start-time repair of an
   uncited item seals only from context committed with the held write, recovers replies before
   `resume_asks` can seal an absence, and never rebuilds admission facts from current settings.
4. **Validate every stream before archiving it.** Two of the files and `ask-replies/` have no
   checkpoint; a checkpointed file may have an uncheckpointed suffix. Validation covers both
   (prefix against the newest cut, suffix kept, file names against reply digests), and the cutover
   fixes where writes go while an import runs, so no append between the last copied line and the
   archive is lost.
5. **Convert every reader first.** The plugin's readers treat a missing file as no evidence
   (`mesh:evidence_panes.rs:425-445`, `mesh:adjudication_records.rs:103-122`,
   `mesh:ask_book.rs:480-526`, `mesh:leg_catch_up.rs:425-450`,
   `mesh:evidence_key_acceptance.rs:149`, `mesh:referee/live.rs:112`, `:186`), the parity harness
   compares appended lines with the Python reference (`mesh:record_push_parity.rs:62-100`), and
   loop reads the files by name (`loop:lab/lab.sh:330`, `:1529`, `:1562`;
   `loop:steps/05-deal:988-990`, `:1148`; `loop:steps/07-ask:1114-1127`;
   `loop:steps/09-dispute:127-128`). A read path that serves today's line format (as `capsules
   chain-lines` does for the chain) and every one of those readers land before any file moves.

Its tests, from the same review: lookup of every mapped item by every digest a citing record
commits; duplicate and concurrent pushes; a crash between each held write and its seal, and
between each pair of held writes; a crash in each import and cutover phase, and a restart after
a seal but before the recovery's own bookkeeping; unparseable lines and an unterminated tail; a
file with no checkpoint, and a checkpointed file with an uncheckpointed suffix, each checked and
then extended by a new cut that verifies against the old one; a recovered reply against a
`recorded_absence` for the same request; readers on the flat, mixed and moved layouts; the parity
corpus on both layouts; refusal of an unknown stream name or a path in the new read command; and
hand runs of loop's steps 05, 07 and 09 and the plugin's evidence and ask pages.

## 9. Implementation PRs

| Order | Repository | Change | Owner |
|---|---|---|---|
| 1 | Mesh-LLM/capsules-plugin | Docs only: state the retention rule (section 5) and the mapping (section 3) where an operator reads about the ledger files (`INSTALL.md`, `docs/LEDGER-CHECKPOINTS.md`), linking this note | a lane the coordinator starts; merged under asg-rules review.md (Non-author approvals) |
| any | Mesh-LLM/capsules-plugin | The three writer gaps of section 7, [capsules-plugin#432](https://github.com/Mesh-LLM/capsules-plugin/issues/432); independent of this item and of PR 1 | the coordinator routes it |
| any | Mesh-LLM/capsules-plugin | Seal one citing record of each contradicting checkpoint pair when it is detected and kept in `checkpoint-equivocations.jsonl` (section 4; Sherlock2's answer to question 3). **Done:** [capsules-plugin#438](https://github.com/Mesh-LLM/capsules-plugin/pull/438), merged as `3d83b041`, with the registry row [agent-action-capsule#732](https://github.com/action-state-group/agent-action-capsule/pull/732), merged as `2a07d209` | a lane the coordinator started |
| after the row above | action-state-group/evidencebook | List `checkpoint_equivocation` in this note's section 4 and in the profile's purpose table ([#116](https://github.com/action-state-group/evidencebook/issues/116)). **Done:** this change, with a new dated comment on #116 that amends the table | a lane the coordinator started |

mesh-llm needs no change: it reads none of these files (searched Mesh-LLM/mesh-llm for
`received-capsules`, no hit). evidencebook needs no change beyond this note: Mesh does not call
`Shelf.Held` or `HeldBy`, so [#1007](https://github.com/action-state-group/evidencebook/issues/1007)
(their Rust port) does not block it. loop needs no change while the files stay.

When this note merges, a comment on #116 records that item 8 is resolved as "not moved" and fills
the section 2 table's Mesh retention cell with section 5's rule.

## 10. Review and questions

**Plan review, round 0** (Codex `gpt-6-astra`, session `01a225d0-29e0-7f51-8e27-b8701f51c798`)
reviewed the How ack's first plan, a move into a host table on the shelf: five P1 and two P2,
all accepted. The P1s are section 8's five requirements. The P2s asked for a test matrix for the
move (section 8 keeps it with the option, since nothing is built now) and for this note to justify a
move over a retention rule alone; that justification failed, which is section 1. The coordinator
accepted the change of approach on 2026-11-29.

**Sherlock2 accepted this note at `08e6249b`** (recorded on [#1147](https://github.com/action-state-group/evidencebook/pull/1147#issuecomment-7251871601)), and none of it needs Steven: 1 (a), item 8
closes as "not moved", with section 8's option tied to the duplicate scan; 2, writing the
retention rule down is engineering's, and any deletion path is Steven's; 3, the equivocation
checkpoints get a citing record and the other three items need none (section 4). The Sherlock2
twin (twin-e5) gave the same three answers.

**The questions as asked** (the twin first, as asg-rules steven.md says):

1. Does item 8 close as "not moved": Mesh's files as the Mesh profile's one held store, keyed by
   digest as section 3 shows, with section 5's retention rule? If this reading of item 24 ("one
   held store per profile, keyed by digest") needs Steven, say so.
2. Section 5's rule keeps what a counterparty's data gets today and adds no deletion path. Is that
   engineering's to write down, or a retention ruling for Steven?
3. Section 4's four items with no citing record of their own (a stage record, a Goose checkpoint
   statement, a later inclusion proof for a covered half, the equivocation evidence): does D-27
   ("cited by a record the holder signed") need one for any of them? The custody conclusion of
   section 1 holds only as far as this answer; a citing record, where needed, is a capsules-plugin
   change of its own (section 9), and the files stay either way.
