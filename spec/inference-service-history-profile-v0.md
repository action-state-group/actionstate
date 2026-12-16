# Inference-Service History Profile — v0

**Status.** Informational host profile, pre-Internet-Draft, kept in this repository. It changes no
Internet-Draft and no part of the Minimum Evidence Interoperability Profile
(`spec/interop-profile-v1.md`, cited here as IP). It is written against IP's request, envelope,
recipient-specific disclosure, coverage declaration, per-property status and result-mapping rules,
and uses them unchanged. Where it needs a rule IP does not state, it states the rule as its own and
lists it under [Open points](#13-open-points) (SH-1, SH-2, …).

A History under this profile shows what one node or service recorded about the exchanges it took
part in: how many it served and how many it requested, over which checkpoints, with which witness
receipts and referee verdicts, and which exchanges the other party's own signed half confirms. It
establishes nothing about the correctness of any answer, and it ranks no one.

This revision defines two History levels:

- the **Standard level**: the same bytes for every requester at one anchor. It embeds the
  `history_card/1` answer unchanged and carries counts per closed period, under the
  anti-differencing rules of §6;
- the **Detailed level**: a recipient-specific projection [IP §6.5] that carries the exchanges the
  node had with one recipient, each with the node's signed half and, where held, the other party's.

**Revisions.** This document defines five revisions of the profile, named by a definition's
`profile` (§4.1). `inference-service-history/0`, `/1`, `/2` and `/3` are frozen: their rules, counting tables,
wording packs and vectors keep their bytes. `inference-service-history/1` is `/0` with §6.1 item 9 (no `/0`
Standard History under the same key, beside or before it) and §6.2 item 5: a cell is
listed only for a value the period counted, and a total that pins two or more cells withheld under
the floor is withheld `complementary`, in `period_counts` and in each verdict result's table alike,
since verdict counts are period counts (§5.3) (SH-8); everything else is the same.
`inference-service-history/2` is `/1` with §6.1 item 10 (no `/0` or `/1` Standard History under
the same key, beside or before it) and §6.2 item 6: where a table's total stands beside one cell
withheld `below_floor` and its `complementary` partner, and the bounds those cells must keep leave
one value for the withheld cell, the total is withheld `complementary` too, and a total with no
dimension cell beside it is not summed (SH-8).
`inference-service-history/3` is `/2` with the artifact member `witness_named` (§8.2): the node's
signed statement of whether it names a witness for its checkpoints, so that a verifier shows
"witness named, no receipt yet" rather than "no witness named" before the first receipt (§5.2,
§8.5). Its counting table and wording pack add that member and that string; every rule of `/2`
applies to it.
`inference-service-history/4` is `/3` with the optional counts member `receipt_audit_counts` and the
unit `receipt_audits` (§4.3, §5.1, §5.4): the counts of receipt audits that a requesting node sealed
about the exchanges the node served, kept apart from the referee verdict counts, which are unchanged.
Its counting table adds that unit and the list `receipt_audit_counts`; its wording pack is `/3`'s;
every rule of `/3` applies to it: wherever this document ties a rule to `inference-service-history/3` by name (the
artifact member `witness_named`, receipts carried beside the reply, the refusal where the node does not hold the
anchor's witness state and the line "witness named, no receipt yet", §5.2, §8.2, §8.4, §8.5), it ties it to `/4`
as well; §9.7's cases are `/3`'s. A verifier checks a History under the revision its definition names.

The personal-agent History profile (`spec/personal-agent-history-profile-v0.md`) is a sibling host
profile. The two families are separate subjects. They compose only by an explicit, evidence-backed
link between their keys, never by being shown together (`spec/history-frame-v0.md` §4.7).

The Standard History derivation `standard_history/1`, and its revision `standard_history/2`
(`spec/standard-history-v0.md`), is a separate
derivation with its own purpose: one card that counts a holder's deals over a window ending at any
anchor, with no period floor. It is not this profile's Standard level. Both are instances of the
History frame (`spec/history-frame-v0.md`), which unifies their frame and keeps this profile's
period rules (§6) as its own; it does not reconcile their counts. A node that serves this profile's Standard Histories serves no
`standard_history/1` or `standard_history/2` card under the same key (§6.1 item 8). Their labels do not map onto each
other: `stamped_by_both` there is not `peer_confirmed` here. The two documents number their open
points (SH-n) independently.

## Dependency boundary

**Owns:** the frame of a definition document under this profile (§4.1), how its coverage
declaration is carried (§4.2), the members of each level (§4.3, §4.4), the units and labels a
History is counted and shown in (§5, §7), the period rules (§6), the artifact form (§8.2), the
History properties (§8.3) and what a verifier shows (§8.5).

**Uses unchanged:**

| Tag | Document | What this profile takes from it |
|---|---|---|
| IP | `spec/interop-profile-v1.md` (`evidence-interop/1`) | the request (§6.1), the envelope and its signing input (§6.2), signed refusals (§6.3), recipient-specific disclosures as definition-digest derivations (§6.5), the coverage declaration, its properties and issuer independence (§6.7), the per-property statuses (§7), the result mapping (§8), the acceptance record and its session scope (§11.1), lifecycle statements (§11.2), carriage and discovery (§11.4) |
| ER | `draft-mih-agent-evidence-request` -02 | the `full_history` and `range` subject forms [ER §3.1], what a record carries [ER §3.1.1], derivation by definition digest [ER §3.3], the signed refusal [ER §4.2], caller invariance [ER §5], derivation-scoped disclosure [ER §8], the history card `history_card/1` [ER §8.1] |
| RES | `spec/evidence-result-v0.md` | claim, sufficiency and verdict |
| HF | `spec/history-frame-v0.md` | the History frame: its rules (§4), its parameters (§3), and this profile's counting table and wording pack (§5, §6.1) |

Section numbers for ER are those of the rendered `.txt` of the -02 revision, which IP also pins.
A requirement
written `[IP §6.5]` is taken from IP; `[SH-n]` marks one this profile adds.

**Interop profile revision.** This profile is written against `evidence-interop/1`
(`spec/interop-profile-v1.md`, ER -02), and a node serves a History under it or under
`evidence-interop/0` (`spec/interop-profile-v0.md` as of commit
`1456285979bd759b7828fd3ccc4a24296074e552`, frozen), whichever the request names, negotiated per
request [IP §3.3]. A request with no `profile` asks for `evidence-interop/0`. The two differ for
this profile only in the refusal reasons (IP §9.1) and their mapping (IP §8.1): under
`evidence-interop/1` a node that sheds load, or declines for any other limit of its own, refuses
`capacity_exceeded`, which maps to `UNKNOWN`; under `evidence-interop/0` it refuses
`policy_declined`, which a /0 verifier reads as `WITHHELD`. The refusals this profile itself
requires (§6.1, §8.4) are statements about policy and are `policy_declined` under either. The
definitions, the History and its members do not depend on the identifier, and neither do theirs:
`inference-service-history/0`, `history_card/1` and every definition digest are the same under both.
Only the `profile` of a request and of an envelope differs. The vectors hold one set per identifier
(§9.4). `inference-service-history/1`, `/2`, `/3` and `/4` are served under `evidence-interop/1` only.

**Does not define:** any record format, any identity scheme, any trust policy, who may receive a
History, or what a recipient should conclude. It defines no figure that combines units, labels or
nodes, and no score, rank or ordering of nodes, providers or exchanges, and a verifier that follows
this profile outputs none. A requester MAY read a History or a history card as an input to its own
admission policy. That policy filters: it decides for each candidate node on its own whether, and
on what terms, to admit it, and never ranks candidate nodes or compares them with each other. The
History stays the node's statement, not the requester's conclusion.

## Instance of the History frame

This profile, in each of its revisions `inference-service-history/0` to `/4`, is an instance of the History frame (HF), with its
two levels as the two ISH columns of HF §6.1. This section names its values; it changes no
member, value, identifier, digest or vector of this profile, and neither of the example
definitions' digests (§9).

- **Parameters** (HF §3), Standard level: `identification` `definition_digest` (§4.1); `level`
  `recipient_free` (§3); `subject_form` `full_history` (§2); `coverage_kind` `stream_interval`,
  rule `all_records`, carried as `definition_and_artifact` (§4.2); `aggregation` `periods` (§6);
  `answer_anchor` `period_boundary` (§6.1 item 2); `streams` `one`; `embeds` `history_card/1`
  (§5.2); `stated_by` `responder` (§7.1); `claims` `none` (§8.1); `interop_pin`
  `evidence-interop/1`, with `evidence-interop/0` per request; `non_recipient_refusal` `none`;
  `policy_digest` `period_policy_jcs` (§6.1 item 7); `container` `none`. Detailed level: the same,
  except `level` `recipient_specific`, `coverage_kind` `holder_selected` carried in the
  `definition`, `aggregation` `per_exchange` (§7.2), `answer_anchor` `any_checkpoint`,
  `stated_by` `verifier` (§7.2), `non_recipient_refusal` `policy_declined` (§8.4) and
  `policy_digest` `none`.
- **Counting table:** `spec/history-frame/inference-service-history-0-table.json`, digest
  `3307e6f1e58759aea656b3e84afa8e21b00a14a260e5cc11513c379eb92c7057`, and for `/1`
  `spec/history-frame/inference-service-history-1-table.json`, digest
  `591090aab054e05bec51d823c2d36645c637cd09baf81366af9bdb02ea9f5e7f`, and for `/2`
  `spec/history-frame/inference-service-history-2-table.json`, digest
  `ed9d7e391d6b4a6118e4f6416b117bd1eb86250fb03a6ac8d0beee5503ca3ea6`, and for `/3`
  `spec/history-frame/inference-service-history-3-table.json`, digest
  `7ef77065c13b95ab9ae69092042be8001fcea06265554407fefdc5f957566b17`, and for `/4`
  `spec/history-frame/inference-service-history-4-table.json`, digest
  `811bcc541ed83d178cb0e6222f49dbd0b62c9374c9ddfa520fe2bc5659f7fa88`. Those of `/1` and `/2` differ
  from `/0`'s only in their `instance` and fixed `profile`, and `/3`'s from `/2`'s only in those and
  `witness_named` among the artifact members (§8.2), and `/4`'s from `/3`'s only in those and the unit
  `receipt_audits` in `units` and the list `receipt_audit_counts` (§5.4). Each lists: the definition frame and its
  fixed values (§4.1), the member entry, the units (§5.1), the labels from weakest to strongest
  (§7.1), the verdict counts (§5.3), the receipt audit counts (§5.4), the period policy's members and the suppression reasons (§6),
  the artifact and exchange-entry members (§8.2, §7.2), and the History properties of each level
  (§8.3), none of which may be `NOT_CHECKED`. A host's own definition still carries its members'
  `reads`, `units` and `claims`, as §4.1 says.
- **Wording pack:** `spec/history-frame/inference-service-history-0-pack.json`, digest
  `693ae7f8f259ec37bf9b177f6373c295d6a851abf359859e8e5a3e627d08ed82`, and for `/1`
  `spec/history-frame/inference-service-history-1-pack.json`, digest
  `d5f5c2f807335fdc8d003ae04fecc87bcdcbaad1ed54cb30f1c496901826718b`, and for `/2`
  `spec/history-frame/inference-service-history-2-pack.json`, digest
  `3c45ea22064380e4b8e67a52375fdaa68edfe4e7722f4f6e0ba68485295a8c79`, and for `/3`
  `spec/history-frame/inference-service-history-3-pack.json`, digest
  `9e9158817caffb4a2edf6581493b94c2141a5254dc34a12ee5bebc8afdf8b8f2`, and for `/4`
  `spec/history-frame/inference-service-history-4-pack.json`, digest
  `ae1a6cd8348b94a088c8252eda688ac1621458c7f91abe5b1b1b2fbc3392fa39` (`/3`'s strings): how each exchange is shown
  (§7.2), "no witness named" (§5.2) and "agreement present; ordering not established" (§10), and in
  `/3` also "witness named, no receipt yet" (§5.2). The
  labels `self_reported`, `peer_confirmed` and `corroborated` are checked by `labels` (§7.3), so
  they are counting-table strings, never pack strings (HF §5.3). A `claims.label` is a host
  definition's member, not this profile's wording.
- **Pinning.** The definitions' `profile` pins its revision's two documents' bytes (HF §5.4):
  `inference-service-history/0` the `-0` files, `/1` the `-1` files, `/2` the `-2` files, `/3` the `-3` files and `/4` the `-4` files. Any change to either is a
  new revision. Neither digest is a
  member of a definition, so no definition digest moves. Where a document and this text
  disagree, HF §6.3 applies.
- **Frame rules.** One node key (HF §4.1), one anchor (HF §4.2), envelope acceptance (HF §4.3,
  §8.1 here), History properties outside the IP §8 mapping (HF §4.4), acceptance (HF §4.5), units
  and no ordering (HF §4.6), composition by key link (HF §4.7), differencing (HF §4.8, which
  restates §6.1 item 8), the non-recipient refusal (HF §4.9), discovery (HF §4.10), labels
  (HF §4.11) and coverage (HF §4.12) are the frame's. This profile states each again where it
  applies them.

## 1. Conventions

The key words "MUST", "MUST NOT", "REQUIRED", "SHALL", "SHALL NOT", "SHOULD", "SHOULD NOT",
"RECOMMENDED", "NOT RECOMMENDED", "MAY", and "OPTIONAL" in this document are to be interpreted as
described in BCP 14 (RFC 2119, RFC 8174) when, and only when, they appear in all capitals.

Terms from IP §1 and ER §2 are used unchanged. This profile adds:

- **Node:** the service whose evidence stream a History reads.
- **Node key:** the key that signs every envelope of a History (§2).
- **Exchange:** one request and its answer between the node and another party.
- **Half:** one party's own signed record of an exchange. The node's half is in the node's
  stream; the other party's half is in that party's stream.
- **Peer:** the other party of an exchange, when it records a half of its own.
- **Period:** a closed, aligned time interval fixed by a period policy (§6.1).
- **Cell:** one count, in one unit, for one period, optionally for one value of a stated dimension.
- **Recipient:** at the Detailed level, the principal the definition names; the only requester
  answered under it.

## 2. Subject

The subject of a History is the **node key**: the `responder` key of every envelope in it
[IP §6.2]. It is not an operator, a person, a model or a machine. A label attached to the key is
the node's own statement and is never checked by this profile.

- Every envelope of one History MUST name the same `responder` [SH-1]. Records signed under two
  keys, including one node's keys before and after a rotation, are two Histories.
- Every request names the subject `{"full_history": null}` [ER §3.1]: a History reads the node's
  evidence stream up to the anchor. A request under a History definition with any other subject
  form is refused (§8.4).
- A History is answered at one anchor, a checkpoint of the node's stream, named in the request's
  `expected_pin` and the envelope's `anchor.digest` [IP §6.1, §6.2].
- Checkpoint continuity, a witness receipt or a valid signature never shows that the node ran a
  model, ran it correctly, or ran the model it names. A verifier MUST NOT present any of them as
  such.

## 3. Levels

| Level | Who may ask | Bytes | Carries |
|---|---|---|---|
| Standard | any requester the node's policy admits; every admitted requester gets the same bytes | the same for every requester at one (subject, anchor, derivation) [ER §5] | the history card; counts per closed period; optionally verdict counts |
| Detailed | only the recipient its definition names [IP §6.5 item 4] | the same for every request under its definition [IP §6.5 item 2] | the history card; the exchanges with the recipient, each with the node's half and the peer's half where held, and the session agreement each cites |

A Standard History has no member whose content depends on who asks. Peer halves, record bodies and
anything released to one counterparty belong to a Detailed History, which is a different
derivation with a different identifier, and is never presented as the Standard one [IP §6.5
item 3].

## 4. Disclosure identification

### 4.1 The definition document

A History is a derivation identified by the digest of its definition document: the 64-hex SHA-256
of UTF-8 of JCS of the document [ER §3.3; IP §6.5 item 1]. The request's `derivation` is that
digest. The definition's `name` is what people read, never what the wire carries, and is not sent
as a registered token.

IP leaves the member names of a definition document open (IP P-14). This profile does not fix one
definition. It fixes the **frame** every definition under it carries, so that a host's own
definition conforms to this profile by its digest [SH-2]:

| Member | Value |
|---|---|
| `profile` | `"inference-service-history/0"`, `"inference-service-history/1"`, `"inference-service-history/2"`, `"inference-service-history/3"` or `"inference-service-history/4"` (the five revisions; **Revisions** at the top) |
| `name` | a text string of lowercase ASCII letters, digits and `_`, then `/` and a version number |
| `kind` | `"projection"` |
| `level` | `"standard"` or `"detailed"` |
| `embeds` | `["history_card/1"]` |
| `subjects` | `["full_history"]` |
| `members` | the closed list of members this definition may carry (below) |
| `reads` | the union of every member's `reads`, in member order, without duplicates, and under `inference-service-history/3` and `/4` then `"node: witness configuration when each checkpoint was cut"`, what `witness_named` reads (§8.2): the declared field set [ER §8] |
| `excludes` | what the definition never reads, stated so a reviewer can check it. At the Standard level it MUST include `"requester identity"` |
| `coverage_declaration` | the coverage declaration (§4.2) |
| `period_policy` | Standard level only, REQUIRED: the period policy (§6.1) |
| `recipient` | Detailed level only, REQUIRED: the recipient's principal reference [ER §3.7; IP §6.5 item 1] |
| `spec` | the location of the host's human-readable account of this definition |

No other member is allowed. Each `members` entry is an object with:

- `name`: unique in the list, and under `inference-service-history/3` and `/4` never `witness_named`, which
  is the artifact's own member (§8.2), and under `/4` a member named `receipt_audit_counts` is §5.4's member and carries §5.4's content, no other; a `/3`
  definition that has its own member of that name keeps it under `/3` and renames it to move to `/4`;
- `required`: a boolean. `history_card` is present at both levels and is required;
- `derivation`: for an embedded derivation, its identifier. For `history_card` it is
  `"history_card/1"`;
- `reads`: the fields the member reads;
- `units`: a non-empty array of `{"where", "unit"}`, one entry per count the member carries,
  naming its unit from §5.1. No count is in two units;
- `claims`: OPTIONAL. Where the member carries a statement made by the node about something the
  node's log does not show, such as a model, hardware or an execution environment, it is
  `{"asserted_by", "label", "where"}`, `where` an array of locations, and a verifier shows each
  value at those locations under that label
  (§8.5).

Any change to a member, to `reads`, to the period policy or to the coverage declaration is a new
version, with a new definition and a new digest. Nothing is extended in place. A host's definition
whose digest is fixed before it carries `profile`, `coverage_declaration` and, at the Standard
level, `period_policy` does not conform to this profile, and conforms only as a new version that
carries them [SH-13].

### 4.2 Coverage declaration

Every definition carries `coverage_declaration` [IP §6.7]:

- **Standard:** `{"kind": "stream_interval", "rule": "all_records"}`. A Standard History is every
  record of the node's stream up to the anchor.
- **Detailed:** `{"kind": "holder_selected"}`. The node lists the exchanges it chose to show the
  recipient; completeness is not asserted [SH-9].

A Standard definition is answered at every anchor, so it cannot name one. IP §6.7 places the
whole declaration in the definition [IP P-58], and lets a host profile name another member *of
the definition* as the declaration; it does not provide for part of a declaration to be carried
in the artifact. This profile does that, as its own rule, and asks IP for it [SH-3]: a Standard
declaration is the definition's `coverage_declaration` together with the artifact's
`coverage_declaration` (§8.2), which repeats `kind` and `rule` and adds the members that depend on
the anchor. Each answer is its own set, read against its own artifact's members:

- `interval`: `{"from": null, "to": <the anchor digest>}`. A Standard History always starts at
  the beginning of the stream; an interval starting later is not provided for in this revision;
- `live_set`: one entry, `{"stream", "checkpoint", "start", "count"}`, where `stream` is the
  artifact's `evidence_stream`, `checkpoint` is the anchor digest, `start` is 0 and `count` is the
  log size at the anchor.

The coverage properties are IP §6.7.2's, read over that pair:

| Property | Standard | Detailed |
|---|---|---|
| `coverage_declaration_form` | the definition's member is exactly the value above, and the artifact's carries exactly `kind`, `rule`, `interval` and `live_set` in their forms, with `kind` and `rule` equal to the definition's | the definition's member is exactly `{"kind": "holder_selected"}` |
| `coverage_declaration_anchor` | `interval.to` equals the envelope's `anchor.digest`, and `interval.from` differs from it | not reported |
| `coverage_declaration_population` | `NOT_CHECKED`: a count carries no records to compare with `count` [SH-4] | not reported |
| `coverage_declaration_commitment` | `NOT_CHECKED`, as in IP §6.7.2 | not reported |

IP §6.7.2's population check compares the records carried with `count`. A counts member carries
no records, so read literally that check could only fail; this profile reports it `NOT_CHECKED`
instead, as its own rule [SH-4]. A verifier therefore never reports a Standard History as complete.
It reports the declared kind `stream_interval` over the node's stream at the anchor, and states
that completeness is not established because the counts were not checked against records. By IP
§6.7.3 item 4, no requirement whose condition needs completeness is `SATISFIED` from it.

### 4.3 The Standard level

| Member | Required | Content |
|---|---|---|
| `history_card` | yes | the `history_card/1` artifact for the same subject and anchor (§5.2) |
| counts | at least one | one or more members of period counts (§6), each declaring its units |
| verdict counts | no | referee verdicts about the node's own exchanges, whoever asked, under §5.3 |
| receipt audit counts | no, `inference-service-history/4` only | receipt audits that a requesting node sealed about exchanges the node served, under §5.4; a counts member (§6, §8.3) that is never added to the verdict counts |

The counts members' shapes are the host's. Their rules are §5 to §7, §10 and §5.3. The vectors fix
one shape for themselves only (§9).

### 4.4 The Detailed level

| Member | Required | Content |
|---|---|---|
| `history_card` | yes | as at the Standard level |
| `exchanges` | yes | one entry per exchange the node shows the recipient (§7.2) |

Every entry is an exchange between the node and the recipient: a node MUST NOT include an
exchange with any other party, or another party's half. A verifier cannot check this from the
artifact alone; the relying party's policy binds the recipient's principal reference to the keys
whose halves may appear.

The definition names its recipient, so a host does not write it into the node's evidence stream,
where other requesters could be served it. A request under it from any other requester is refused
(§8.4). Possessing the definition grants nothing.

## 5. Units and sources

### 5.1 Units

Every count states its unit, from this closed list [SH-5]:

| Unit | Counts |
|---|---|
| `exchanges_served` | exchanges in which the node's half records that it served |
| `exchanges_requested` | exchanges in which the node's half records that it requested |
| `exchanges_unattributed` | exchanges whose half records neither role, or both |
| `checkpoints` | checkpoints of the node's stream |
| `witness_receipts` | witness receipts over those checkpoints |
| `referee_verdicts` | referee verdicts, under §5.3 |
| `receipt_audits` | receipt audits, under §5.4; `inference-service-history/4` only |
| `records` | records of the node's stream |

- A served exchange and a requested exchange are never counted together. No count is in two
  units, and no figure adds counts of different units, labels, nodes or periods.
- A count in `exchanges_served` reads no requester-identity field.
- There is no total across units, no rate, no ratio and no score.

### 5.2 Checkpoints and witness receipts

`checkpoints` and `witness_receipts` are not stated by the node. A verifier counts them in the
embedded history card, and under `inference-service-history/3` and `/4` also beside it:

- The embedded `history_card` MUST be byte-identical to the `history_card/1` artifact the node
  serves for the same subject and anchor. Because JCS is compositional, UTF-8 of JCS of the
  member equals that artifact's octets, and its SHA-256 equals the artifact's
  `history_card_digest` (§8.2). A requester that needs the card as a standalone artifact under its
  own envelope sends the direct `history_card/1` request at the same anchor and compares digests.
- The card's checkpoints run from the stream's first checkpoint to the anchor [ER §8.1]. A card
  that does not verify (a checkpoint not signed by the stream's log key, a consistency proof that
  does not chain, a receipt that does not cover its checkpoint) fails `history_card_content`.
- A receipt counts only after the verifier checks it, offline, under a witness key the relying
  party's policy configures. A receipt under a key the policy does not configure is shown and not counted,
  with that reason. A key accepted on first contact is labelled as such, apart from a configured
  key.
- Under `inference-service-history/3`, a reply MAY carry witness receipts for the card's
  checkpoints beside the envelope rather than in the card, in the reply's `witness_receipts`
  member, as a reply carries them for a direct `history_card/1` answer. That member is outside the
  envelope and unsigned: each receipt verifies only under its witness key, so a party on the path
  can remove receipts, and the History then reads as carrying none, or add receipts, which count
  only where they verify. The card is signed when its checkpoints are cut, so a receipt a witness
  returns later can reach a requester only this way. A verifier checks and counts such a receipt as
  it does one in the card, but one that does not verify, covers no checkpoint of the card, or is
  under a key the policy does not configure is shown not counted, with that reason, and fails
  nothing: the node did not sign it. `history_card_content` fails only for what the card holds. Under `/3` and `/4` a receipt that verifies is taken once per checkpoint and
  witness key, however often and wherever it is carried, whatever else is carried beside it. A History carries a receipt when its card, or under `/3` and `/4` its reply,
  carries one for any of its checkpoints, whether or not the verifier counts it.
- Under `inference-service-history/0` to `/2`, the count is of receipts as the card carries them,
  copies included. It is not a number of distinct receipts or witnesses: the node signs its own card,
  so it can repeat one receipt and raise the count. These revisions are frozen; `/3`'s and `/4`'s
  once-per-checkpoint-and-key rule is the fix, and a verifier MAY apply it to `/0` to `/2` Histories
  it shows, saying so. A History the verifier rejects (§8.5), `history_card_content` failing or any
  other property, counts no receipt, whatever figure an evaluator returns for it: a receipt counts
  only after the verifier checks it.
- A History that carries no receipt is shown as "no witness named", not as a failure. Under
  `inference-service-history/3` and `/4`, one whose `witness_named` is `true` (§8.2) is shown instead as
  "witness named, no receipt yet", also not as a failure. `witness_named` is the node's own
  statement: it never counts as a receipt, and it shows nothing a witness did. A History that
  carries a receipt shows the receipts counted and not counted, and neither line.
- A witness receipt shows that a later rewrite of the checkpoint is detectable. It shows nothing
  about the records' content.

### 5.3 Referee verdicts

These are rules for the responder, applied under the node's own policy when it counts; a verdict
count is the node's statement and is labelled `self_reported`. Where the verdicts themselves are
carried, a verifier applies the same rules under the relying party's policy. A referee verdict
about one of the node's exchanges counts only when [SH-10]:

1. it is signed by the referee under a key the policy accepts;
2. it cites a request made of that referee by the node or by the other party to the exchange, and
   the exact pair of halves it compares; and
3. the referee was eligible: the referee's own signed statement in the verdict names how it was
   selected, the referee is party to neither half, and it served the model and weights the two
   halves state.

The node counts every verdict that qualifies and that its own log holds, in the period that
committed it (§6.1). It does not count from a list it keeps apart from its log, and a verdict it
received is counted whether the node or the other party to the exchange asked for it [SH-15].
A host definition fixed before this rule conforms as that definition, by its digest (§4.1,
SH-13); the rule binds a definition fixed after it.

Verdict counts stay four separate counts, `corroborated`, `contradicted`, `inconclusive` and
`not_comparable`, each in the unit `referee_verdicts`, with "not adjudicated" and its reason shown
apart and counted against no one. A verdict in a History is the node's held record, labelled with
whose ask it was: the node's own, or the other party's. A History carries no verdict about another
node's exchanges. A verdict says nothing about the node's other or later answers. Verdict counts
at the Standard level are period counts (§6), floor included. The floor limits small counts; it
does not hide who asked when one party's own asks make up a count (§12).

A verdict a node holds can be named by the digest of the referee's signed delivery, in the form the
host's definition states. A host's derivation can ask the node to confirm or deny holding a
verdict so named, so that a verdict the node confirms holding but left out of its counts can be
found by whoever holds the delivery. The ask carries digests and no record body. What follows from
a denial is the host's [SH-15].

A verdict count is the count of one kind of check, a referee verdict, whose result is signed by
the checker and never by the node it concerns. The kinds of check a History counts are a closed
list: `referee_verdict` (this section, the member `verdict_counts`, signed by `checker`) and, under
`inference-service-history/4`, `receipt_audit` (§5.4, the member `receipt_audit_counts`, signed by
`requesting_node`). Each kind has its own member, unit and cells, is counted separately and is
never added to the other. A History MUST NOT carry a count of any other kind of check. `verdict_counts`
is unchanged by `/4`, so a definition that carries only it keeps its digest [SH-16].

### 5.4 Receipt audits

Under `inference-service-history/4` the node MAY declare the member `receipt_audit_counts`. A receipt
audit is the record a node (the **requesting node**) seals when it checks the receipt of an exchange
in which it asked another node (the **audited node**) to serve. It states a status: `passed` and
`failed` are results; any other status the requesting node seals, such as `unverified`, `not_drawn` or
`not_audited`, is not a result. The requesting node made the request, so it is a party to the
exchange and not an independent referee: this is not a referee verdict (§5.3) and is never counted as
one. The record cites the exchange by digest and states an **attempt**, one check of that exchange's
receipt, by an attempt identifier unique among the requesting node's audits of that exchange. A later
record of the same attempt MAY follow an earlier one, for example a result after an `unverified`.
These are rules for the audited node, applied under its own policy when it counts; the count is its
statement and is labelled `self_reported`. A receipt audit counts only when [SH-17]:

1. it is signed, under a key the policy accepts, by the party that made the request, as the exchange's
   own record shows, and that party is not the audited node;
2. it cites the exchange and states its attempt; and
3. its status is `passed` or `failed`.

The node counts each attempt once: the first record of the attempt, in the order its own log holds the
records (the order it committed them), that meets items 1 to 3, in the period that committed it (§6.1: a record is in a period by
the time the node's stream committed it, and a record committed later is never counted in an earlier
period). A record that does not meet them never counts and does not stop a later one that does, such
as a result that follows an `unverified`. Every later record of an attempt that has already counted,
whether it repeats or contradicts the result, is not counted, and is not shown apart or in any other
figure. The node counts from its log, never from a list it keeps apart from it, and a host's
derivation can ask the node to confirm or deny holding a receipt audit named by its digest, as §5.3
says of verdicts, so that an audit the node confirms holding but left out of its counts can be found
by whoever holds it; what follows from a denial is the host's [SH-15].

The audited node states the counts. They are two, `passed` then `failed`, each in the unit
`receipt_audits`, labelled `self_reported`, with no dimension but the status and no total across the
two (§5.1). They are period counts (§6), floor included: a result's table has one cell, so §6.2 items
3, 5 and 6 have nothing to act on. The audits counted are signed by the requesting node, and the count is of the one kind of check
`receipt_audit`, whatever shape the host gives the member and its period policy's digest (§6.1 item 7)
(§4.3). The vectors fix one shape, in which the member names them as `check` `"receipt_audit"` and
`signed_by` `"requesting_node"` (§9; no History property checks them, SH-16). These counts are never added to the referee
verdict counts, to each other or to any other unit. A count of audits is not a count of independent
checks.

## 6. Period counts

A count over a node's stream discloses cadence, volume and use. Two counts over overlapping
intervals can be subtracted, and the difference can be one exchange. So every count of exchanges,
verdicts, receipt audits or sessions a Standard History carries is a **period count**, under these rules, which
are REQUIRED of the responder [SH-7]. The history card's checkpoints and receipts are not period
counts: the card discloses each checkpoint's log size exactly (§12).

### 6.1 Periods

The definition's `period_policy` is a JSON object with exactly:

| Member | Value |
|---|---|
| `epoch` | a time |
| `length_s` | the period length in seconds, a positive integer, at least `min_length_s` |
| `min_length_s` | the minimum period length the policy allows, a positive integer |
| `floor` | the per-cell floor, a positive integer |
| `suppression` | `"complementary"` (§6.2) |

Period *k*, for any integer *k*, is the half-open interval [`epoch` + *k* · `length_s`,
`epoch` + (*k* + 1) · `length_s`).
A record is in a period by the time the node's stream committed it.

1. **Aligned.** A period count names a period of the policy, by its `from` and `to`, and no other
   interval.
2. **Closed.** A period is counted only when the anchor's checkpoint time is at or after its end.
   The period the anchor falls in is never counted. A Standard History is answered only at an
   anchor whose checkpoint time is a period boundary, `epoch` + *k* · `length_s` for an integer
   *k*; such a checkpoint commits only records of the periods before it. A request naming any other
   anchor is refused `policy_declined`, the same for every requester. A node serving Standard
   Histories therefore checkpoints its stream at the boundaries it answers at. The answer keeps the
   anchor's exact log size (§4.2, §12).
3. **Non-overlapping and complete.** A counts member lists its periods sorted by `from`, each
   once. It lists every closed period from the stream's first period to the anchor and leaves none
   out: the first is the period that holds the stream's first record, each later one starts where
   the one before it ends, and the last ends at the anchor. A period in which the node recorded
   nothing is listed too, its cells suppressed below the floor like any other (§6.2).
4. **Fixed once produced.** A period's cells are fixed when first produced. Every later answer, at
   any later anchor, carries that period with the same cells; it never drops it. A record
   committed later is never counted in an earlier period.
5. **No other interval.** A request for counts over any interval that is not a run of whole closed
   periods, such as a `range` subject [ER §3.1], is refused `policy_declined`, the same for every
   requester. This is IP §6.3's exception: the more specific `no_such_subject` would tell the
   requester which intervals the policy protects.
6. **One policy per node.** Every Standard definition a node serves uses the same `epoch` and
   `length_s`. Two definitions with offset or different periods could be subtracted from each
   other.
7. Each counts member names its policy by the digest of `period_policy` (SHA-256 of UTF-8 of JCS).
   A verifier shows the policy's `length_s` and `floor` beside the counts. This profile sets no
   minimum for either; whether a policy is strong enough is the relying party's judgement (SH-7).
8. **No `standard_history/1` or `/2` beside it.** A node that serves Standard Histories under this profile
   MUST NOT serve a `standard_history/1` or `standard_history/2` card (`spec/standard-history-v0.md`)
   under the same node key. That card counts over a window that ends at any anchor, with no floor, so two of its cards
   at consecutive checkpoints could be subtracted to isolate one exchange that these periods
   protect (§12).
9. **No `/0` beside `/1`** (`inference-service-history/1` only). A node that serves Standard
   Histories under `inference-service-history/1` MUST NOT serve Standard Histories under
   `inference-service-history/0` under the same node key, and MUST NOT serve `/1` ones under a
   key that has served `/0` ones: a `/0` answer publishes the totals §6.2 item 5 withholds, over
   the same periods (item 6), and a period's cells are fixed once produced (item 4).
10. **No `/0` or `/1` beside `/2`, `/3` or `/4`** (`inference-service-history/2`, `/3` and `/4`). A node that
   serves Standard Histories under `inference-service-history/2`, `/3` or `/4` MUST NOT serve Standard
   Histories under `inference-service-history/0` or `/1` under the same node key, and MUST NOT
   serve `/2`, `/3` or `/4` ones under a key that has served `/0` or `/1` ones: those answers publish totals §6.2 item 6
   withholds, over the same periods (§6.1 item 6), and a period's cells are fixed once produced
   (§6.1 item 4). A node moving to `/2`, `/3` or `/4` from `/0` or `/1` therefore starts a new History
   under a new key (SH-1); what the old key served stays as served. `/2`, `/3` and `/4` withhold the same
   cells, so one key MAY serve them together, and a node MAY move from `/2` to `/3` or from `/3` to `/4` under its key:
   `/4` adds the member `receipt_audit_counts` and no cell of an earlier revision's member changes.

### 6.2 Floor and complementary suppression

1. A cell whose value is below `floor` is **suppressed**: it is published with no value and the
   reason `below_floor`. A suppressed cell is never published with a value.
2. The floor applies per period and per cell, never only to the whole answer.
3. **Complementary suppression.** A cell whose value could be derived from published cells and
   totals is suppressed with them, with the reason `complementary`. At the least: where a unit's
   total for a period is published and exactly one of its dimension cells is suppressed, the
   smallest other dimension cell is suppressed too [SH-8].
4. A dimension value that names a model or other claim is the node's statement, declared in the
   member's `claims` (§4.1).
5. **A total that pins withheld cells** (`inference-service-history/1` only). A table is one
   unit's cells for a period in a counts member, or one result's cells for a period in verdict
   counts (§5.3), each with its total. Under `/1`:
   - a dimension cell is listed only for a dimension value the period counted at least once, so a
     withheld cell holds at least 1, and one withheld `below_floor` at most `floor` − 1 (so no
     dimension cell is withheld `below_floor` under a floor of 1); a
     published total is at least its published cells plus one for each withheld cell, at most its
     published cells plus `floor` − 1 for each where every withheld cell is `below_floor`, and
     equals its published cells when none is withheld;
   - where two or more of a table's dimension cells are withheld, every one of them `below_floor`,
     and the total less its published cells is the number of those cells or that number times
     (`floor` − 1), that sum fixes each of them (all 1, or all `floor` − 1), so the total is
     withheld too, with the reason `complementary`, even when it is also below the floor. A
     pinning total of `n` (all 1) can be below the floor where one of `n` · (`floor` − 1) is not,
     so `below_floor` on the first would tell a reader which sum a `complementary` total holds
     [SH-8];
   - a total is withheld `complementary` only by the rule above.

   Floor 5: two models of 4 each withhold their total of 8, and five models of 1 each their total
   of 5; models of 3 and 4 leave their total of 7 published. A `/0` History is checked under
   item 3 alone.
6. **A total that leaves one value** (`inference-service-history/2`, `/3` and `/4`). Under `/2`, `/3` and `/4`, item 5
   applies, and a total is withheld `complementary` by its rule or by this item. Item 5's sums
   apply to a table that lists a dimension cell; a total with none beside it is not summed. Take a table
   (item 5) with exactly two dimension cells withheld: one `below_floor`, holding `x`, and item
   3's `complementary` partner, holding `p`, chosen as if the total were published. Let `r` be the
   total less its published cells, and `m` the smallest published dimension cell. A reader of the
   table knows that 1 ≤ `x` ≤ `floor` − 1 (item 5), that `floor` ≤ `p`, that `p` ≤ `m` where a
   dimension cell is still published (item 3 takes the smallest), and that `x` + `p` = `r`. So

       max(1, r − m) ≤ x ≤ min(floor − 1, r − floor)

   with no `r` − `m` term where no dimension cell is published. Where this range holds one value,
   it fixes both cells, so the total is withheld too, with the reason `complementary`, and the
   partner stays withheld. Where it holds two or more values, the total is published. Where it
   holds none, the counts cannot be right, and a published total in that shape fails
   `period_floor`. A table of any other shape, such as one `below_floor` cell with two
   `complementary` cells, is checked under item 5 alone.

   Floor 5: models 1, 5 and 9 (`r` = 6) and models 4, 6 and 6 (`r` = 10, `m` = 6) fix the pair,
   at the least and at the most the two cells can hold, and models 3, 5 and 5 (`r` = 8) fix it
   because `m` is the floor; each withholds its total. Models 3, 6 and 6 (`r` = 9, `m` = 6) leave
   3 or 4, and their total of 15 is published.

### 6.3 Period properties

Each is reported in the IP §7.1 vocabulary:

| Property | Check |
|---|---|
| `period_alignment` | every period of every counts member is aligned to the policy's epoch, has exactly the policy's length, is closed at the anchor, and starts at the end of the period before it; where a checkpoint of the card commits a record, the first starts before the time of the first such checkpoint, and the last ends at the latest period boundary at or before the anchor; where none does, the member lists no period (§6.1 item 3); the member names the policy's digest |
| `period_anchor` | the anchor's checkpoint time is a period boundary (§6.1 item 2) |
| `period_floor` | no published cell is below the floor, every suppressed cell has no value and the reason `below_floor` or `complementary`, and §6.2 item 3 holds, and under `inference-service-history/1` item 5 too, and under `/2`, `/3` and `/4` items 5 and 6, over every table of the counts members, of verdict counts and of receipt audit counts |
| `period_fixed` | over two or more Histories under one definition held by one verifier, every period of a History is carried, with the same cells, by every History at the same or a later anchor |

`period_fixed` is reported only by a verifier that holds two or more such Histories. A verifier
that holds one states that it was not checked.

## 7. Exchanges and labels

### 7.1 The three labels

Every count and every exchange entry carries a label. From weakest to strongest [SH-6]:

| Label | Means | Reached when |
|---|---|---|
| `self_reported` | the node's own log says so | always: every count, and every exchange without a confirming peer half |
| `peer_confirmed` | the other party's own signed half is held, verified under that party's key, and joined to the node's (what it does not show: §7.2) | §7.2 holds |
| `corroborated` | the two halves come from distinct controllers | `issuer_independence` is `PASS` [IP §6.7.4], which no verifier built from this revision reports |

A Standard History's counts are always `self_reported`. A count of exchanges with a peer half
held, stated by the node, is still the node's statement. An exchange is `peer_confirmed` only
where the halves themselves are carried, which is at the Detailed level, or where the requester
holds its own half of the exchange and checks it against the node's half by §7.2, outside this
profile's answers.

### 7.2 Peer confirmation

An `exchanges` entry carries:

| Member | Value |
|---|---|
| `client_nonce` | the reference that joins the two halves, bound into both |
| `half` | the node's half, as signed, `{"media_type", "octets_text"}` or `{"media_type", "octets_hex"}` |
| `peer_half` | OPTIONAL: the peer's half, as signed, in the same form |
| `unit` | `exchanges_served` or `exchanges_requested`, by the role the node's half records |
| `label` | the label the node claims for the entry |

The node's half MUST verify under the node key. An exchange is `peer_confirmed` only when:

1. `peer_half` is present and verifies under its producer's key;
2. that key is not the node key. Two halves under one key are "redundant, not corroborating", and
   `issuer_independence` is `FAIL` [IP §6.7.4];
3. the relying party's policy accepts that key as the peer's;
4. both halves carry the same `client_nonce`, the node's half cites the peer's half by its digest
   in the member ER §3.1.1 designates for the half's format (for the vectors' format, a
   `references` entry with `citation_purpose` `counterparty_half`), and the two halves record
   opposite roles. The digest is SHA-256 of the peer half's octets as carried. Halves joined by a
   time window, or by an identifier each side minted on its own, are not joined.

Otherwise the exchange is `self_reported`, shown as "one-sided" (no peer half), "redundant, not
corroborating" (item 2), "peer half not verified under a trusted key" (item 1 or 3) or "not
joinable" (item 4). None of these is a failure of the History. A one-sided exchange is shown as
one-sided, never as a failure.

A `peer_confirmed` pair has `issuer_independence` `NOT_CHECKED` and is shown as "peer-confirmed;
not corroborating (independence not established)" [IP §6.7.4]. Two keys never show two parties.

`peer_confirmed` shows that the peer signed its own half with the same client nonce, and that the
node's half cites it. The citation is one-way: the peer's half need not cite the node's, so a
`peer_confirmed` served exchange shows that the peer signed its request, not that it received or
recorded the answer [SH-6].

### 7.3 Never stronger than the evidence

A label MUST NOT be stronger than what §7.1 and §7.2 derive [SH-6]. The History property `labels`
is `FAIL` when any count is labelled other than `self_reported`, or when any exchange entry's label
is stronger than the label its halves support. A valid envelope signature never makes a label
[HF §4.11].

## 8. Answers and acceptance

A History is accepted when IP's verifier accepts its envelope (§8.1), every History property
passes (§8.3), and no coverage property (§4.2) is `FAIL`.

### 8.1 Interop properties

Each exchange is verified exactly as IP §7.3 describes, with the requester's own retained request
octets. An envelope answering under this profile is accepted when `profile_version`,
`envelope_signature`, `responder_trust`, `issued_at_form`, `request_binding`, `subject_binding`,
`artifact_digest` and `anchor_match` are `PASS`, and `anchor_inclusion` is `NOT_CHECKED`: IP
registers no verification-material kind for a derivation's artifact (IP §6.2, P-13), so a History
answer carries no `verification` member, and `verification_binding` is not required [IP §7.2].

The IP §8 mapping applies unchanged, and IP §6.7.3 item 4 after it. With `anchor_inclusion`
`NOT_CHECKED`, a requirement a History answer is the only evidence for maps to row 4: status
`UNKNOWN`, sufficiency `UNKNOWN`, verdict `not_evaluable` [IP §8.1; RES]. A History never yields
`met` or `not_met` in this revision.

### 8.2 The artifact

The artifact is UTF-8 of JCS of one JSON object:

| Member | Value |
|---|---|
| `anchor` | the resolved anchor digest, equal to the envelope's `anchor.digest` |
| `derivation` | the definition digest, equal to the envelope's `derivation` |
| `subject` | `{"full_history": null}`, equal to the envelope's `subject` |
| `evidence_stream` | the node's stream |
| `declared` | the names of the members this artifact carries, sorted, without duplicates: every required member, and only members the definition lists |
| `history_card` | the embedded card (§5.2) |
| `history_card_digest` | SHA-256 of UTF-8 of JCS of `history_card` |
| `coverage_declaration` | Standard level only: the anchor-dependent declaration of §4.2 |
| `witness_named` | `inference-service-history/3` and `/4` only, at both levels: `true` when the node's witness configuration in effect when it cut the anchor's checkpoint named at least one witness it offers its checkpoints to, a witness it uses by default included; otherwise `false`. Never in `declared` |
| each declared member | its content |

A member the definition lists is present if and only if `declared` names it. No other member is
allowed. `witness_named` is the node's statement about its own configuration, signed with the
artifact (§8.1); it is not a receipt and is never counted as one (§5.2). The node keeps the value
it held when it cut each checkpoint, so a History at one anchor carries the same value whenever it
is answered, and a change of configuration shows only at later anchors. Which members
are declared depends only on (subject, anchor, definition), never on who asks or when. When a
required member cannot be served under the node's current policy, the History is refused whole,
never served with the member dropped.

### 8.3 History properties

Each is reported in the IP §7.1 vocabulary [SH-11 for the list]:

| Property | Levels | Check |
|---|---|---|
| `definition_form` | both | the definition carries exactly the members of §4.1 for its level, with the values §4.1 fixes, its `coverage_declaration` is §4.2's for its level, and `reads` is §4.1's for its revision |
| `definition_binding` | both | the envelope's `derivation` equals the SHA-256 of UTF-8 of JCS of the definition the requester holds |
| `artifact_form` | both | the artifact is §8.2's object for the definition's level and revision, under `inference-service-history/3` and `/4` with `witness_named` a boolean outside `declared`; at the Detailed level every entry's `half` verifies under the node key, names the entry's `client_nonce` and records a role |
| `history_card_content` | both | §5.2: the card's digest, its anchor, its checkpoints' signatures and order, and every receipt's coverage of its checkpoint |
| `units` | both | every count's unit is in §5.1 and is a unit its member declares; at the Detailed level each entry's unit is the one its half's role gives |
| `labels` | both | §7.3 |
| `period_alignment` | Standard | §6.3 |
| `period_anchor` | Standard | §6.3 |
| `period_floor` | Standard | §6.3 |

`period_fixed` (§6.3) is a property of two or more Histories, not of one. The History properties
are checked only over an envelope accepted under §8.1. When `definition_form` is `FAIL` only
`definition_binding` is reported beside it, and when `artifact_form` is `FAIL` none after it is. A History
property that is not `PASS` means the History is not accepted, whatever the envelope's statuses
are. A History property never changes an envelope property or an IP §8 status.

### 8.4 Refusals

The node refuses with a signed refusal [IP §6.3]:

- a request under a Standard definition naming any subject other than `full_history`, or any
  interval that is not a run of whole closed periods: `policy_declined`, the same for every
  requester (§6.1 item 5);
- a request under a Standard definition at an anchor whose checkpoint time is not a period
  boundary: `policy_declined`, the same for every requester (§6.1 item 2);
- a request under a Detailed definition with any subject other than `full_history`:
  `policy_declined`;
- a request under a Detailed definition from a requester other than its `recipient`, after
  authenticating it: `policy_declined` [IP §6.3, §6.5 item 4]. A Detailed definition is a template
  plus a recipient, so anyone can compute the digest for a candidate recipient; `not_authorized`
  would tell them the node holds a Detailed History for that party. The node gives the same token
  for a digest it does not hold, where it would otherwise answer `derivation_unsupported`
  [HF §4.9];
- a History whose required member cannot be served: the refusal the member's own derivation
  would give, and never a History with the member dropped;
- a request under an `inference-service-history/3` or `/4` definition at an anchor for which the node
  does not hold the `witness_named` value it had when it cut that checkpoint, such as one cut
  before it kept that value: `policy_declined`, the same for every requester. It never guesses the
  value from its configuration now.

### 8.5 What a verifier shows

A verifier showing an accepted History shows, in this order:

1. that every count is the node's own statement unless labelled otherwise, that continuity,
   receipts and signatures never show execution (§2), the coverage kind and what completeness is
   relative to (§4.2), before any count;
2. each count with its unit, its label and its period, each in its own row; each suppressed cell
   with its reason; each `claims` value under its member's `label`, as the node's statement;
   the policy's `length_s` and `floor`;
3. the checkpoints and the witness receipts counted, and each receipt not counted with its reason,
   or, where the History carries no receipt, "no witness named", or under
   `inference-service-history/3` and `/4` "witness named, no receipt yet" where `witness_named` is `true`
   (§5.2);
4. at the Detailed level, per exchange: the label derived, how it is shown (§7.2) and
   `issuer_independence` where reported, beside the label the node claimed;
5. which checks ran and which did not, including `anchor_inclusion`,
   `coverage_declaration_population` and `coverage_declaration_commitment` `NOT_CHECKED`, and
   `period_fixed` where it held one History;
6. the limits of §12.

It shows no figure that combines units, labels or periods, and no ordering of nodes.

## 9. Acceptance vectors (informative)

The vectors are under `testdata/`. The frozen example definitions' `spec` members still name `vectors/inference-service-history-v*/README.md`, where agent-action-capsule kept these sets before they moved here; a definition's `spec` is inside its digest, so it is not changed. They are in `testdata/inference-service-history-v0/` (`evidence-interop/0`, frozen) and
`testdata/inference-service-history-v0-interop-v1/` (`evidence-interop/1`: the same cases, and
`refused-capacity-exceeded`). `python/scripts/generate_inference_service_history_v0_vectors.py`
generates them (`--profile 1` for the second set), and
`python/tests/test_inference_service_history_v0_vectors.py` and its `_interop_v1` twin check them: every request and reply
through IP's reference verifier, and the History properties with an evaluator of its own. They pin
trust, verification policy, contract and evaluation time as IP §11.5 does. The optional verdict counts
member (§4.3, §5.3) has its own set, `testdata/inference-service-history-verdicts-v0/`, generated by
`python/scripts/generate_inference_service_history_verdicts_v0_vectors.py` and checked by
`python/tests/test_inference_service_history_verdicts_v0_vectors.py`; it uses the formats below, including the verdict counts member.
The receipt audit counts of `inference-service-history/4` (§5.4) have a second file in that directory, `receipt-audit-vectors.json`, from the same generator and test: record-level cases that state which audit records a node counts, in which period, and Histories whose `receipt_audit_counts` member is accepted or fails `artifact_form`.
`inference-service-history/1` (§6.2 item 5) has its own set, `testdata/inference-service-history-v1/`
(`evidence-interop/1`), generated by `python/scripts/generate_inference_service_history_v1_vectors.py`
and checked by `python/tests/test_inference_service_history_v1_vectors.py` (§9.5); the `/0` sets are
unchanged. `inference-service-history/2` (§6.2 item 6) has two sets, both under `evidence-interop/1`
and both generated by `python/scripts/generate_inference_service_history_v2_vectors.py` (`--base`
for the second) and checked by `python/tests/test_inference_service_history_v2_vectors.py` (§9.6):
`testdata/inference-service-history-v2/`, and `testdata/inference-service-history-v2-base/`, the
cases of `testdata/inference-service-history-v0-interop-v1/` with `/2` definitions; the `/0` and
`/1` sets are unchanged. `inference-service-history/3` (§5.2, §8.2) has its own set,
`testdata/inference-service-history-v3/` (`evidence-interop/1`), generated by
`python/scripts/generate_inference_service_history_v3_vectors.py` and checked by
`python/tests/test_inference_service_history_v3_vectors.py` (§9.7); the earlier sets are unchanged.

These formats are fixed for the vectors only and are not registered [SH-12]:

- the definitions `service_history_example/0` (Standard) and `service_history_detail_example/0`
  (Detailed);
- a history card `{anchor, derivation, evidence_stream, history, subject}`, whose `history`
  entries are `{checkpoint, receipts}`, whose checkpoints are `{key_id, log_size, root, timestamp, sig}` and whose
  receipts are `{checkpoint, witness, sig}`, each `sig` Ed25519 over UTF-8 of JCS of the other
  members. Roots are label digests and no consistency proof is carried, so the vectors do not
  check the card's consistency;
- a period counts member `period_counts`: `{"policy", "periods": [{"from", "to", "cells":
  [{"unit", "label", "dimension", "value", "suppressed"?}]}]}`, with `dimension` null on a unit's
  total;
- a half: `{client_nonce, committed_at, producer, role, references?, sig}`;
- a verdict counts member `verdict_counts`, used only by the verdict counts set, in the definition
  `service_history_verdicts_example/0`: `{"check": "referee_verdict", "signed_by": "checker", "policy",
  "periods": [{"from", "to", "cells": [...]}]}`, whose cells are `period_counts` cells in the unit
  `referee_verdicts` with `dimension` `{"model_hash", "result"}`, or `{"result"}` on a result's total, listed for
  each result of §5.3 in its order, models in hash order and then the total. Where a rule of §5.3 has no History
  property in §8.3, such as the result being signed by the checker, the one kind of check or the four results staying
  separate counts, the set pins it through this shape only, and `artifact_form` failing there is relative to this shape [SH-16];
- a receipt audit counts member `receipt_audit_counts`, used only by the receipt audit set, in the definition
  `service_history_receipt_audits_example/4`: `{"check": "receipt_audit", "signed_by": "requesting_node", "policy",
  "periods": [{"from", "to", "cells": [...]}]}`, whose cells are `period_counts` cells in the unit `receipt_audits`
  with `dimension` `{"result"}`, `passed` and then `failed`, one cell each; and, for the record-level cases, an audit
  record of the audited node's log `{attempt, exchange, signer, trusted, result, committed_at, sealed_at?}`: `attempt` and
  `exchange` the identifiers §5.4 item 2 asks for, either null where the record states none; `signer` `requester`,
  `audited_node` or `other` (item 1), and `trusted` false where the audit is signed under a key the policy does not
  accept (item 1); `result` the record's status (item 3); `committed_at` the time the node's stream committed the record (§6.1) and `sealed_at`,
  when given, the time the requesting node sealed it, which no rule reads. The records carry no signature in the
  vectors [SH-12, SH-17].

### 9.1 Standard level

One node checkpoints its stream at noon each day and at each midnight it answers at. Answered at
the checkpoint of midnight on 4 October, it served 19, 12 and 11 exchanges on three closed days, over two models it states, and
requested 4, 2 and 1. The served-only History counts the served ones, per model and in total; the
requested ones are in no cell. On the second day one model's 3 is below the floor of 5, so it is
suppressed, and the other model's cell with it, because the total is published.

### 9.2 Two anchors

The same definition answered at the next boundary, midnight on 5 October, carries the same three
earlier periods byte for byte, and 4 October now closed. A later answer that changes or drops an
earlier period fails `period_fixed`. The checkpoint at noon on 4 October lies
inside the open day: a Standard History is refused there, and one answered there fails
`period_anchor`.

### 9.3 Detailed level

The node shows one recipient five exchanges. Only the first is `peer_confirmed`. The others are one
exchange with no peer half, one whose "peer" half the node key signed, one whose halves carry
different client nonces, and one whose half cites no counterparty half. Each is honestly labelled
`self_reported`, and the History is accepted.

### 9.4 The cases

| Case | Expected |
|---|---|
| `standard-served-only` | accepted; every History property `PASS`; population and commitment `NOT_CHECKED`, completeness not established; 2 receipts counted, 1 not counted (witness key not configured) |
| `mutant-count-mixes-units` | `units` `FAIL`: a cell counting served and requested together, in the unregistered unit `exchanges` |
| `mutant-standard-count-labelled-peer-confirmed` | `labels` `FAIL` |
| `mutant-overlapping-period` | `period_alignment` `FAIL` |
| `mutant-duplicate-period` | `period_alignment` `FAIL`: one aligned period listed twice |
| `mutant-open-period` | `period_alignment` `FAIL`: the day the anchor falls in is counted |
| `mutant-answered-at-open-anchor` | `period_anchor` `FAIL`: answered at the checkpoint of noon on 4 October |
| `mutant-short-period` | `period_alignment` `FAIL` |
| `mutant-omitted-first-period` | `period_alignment` `FAIL`: 1 October, the stream's first period, left out |
| `mutant-omitted-period` | `period_alignment` `FAIL`: 2 October left out between 1 and 3 October |
| `mutant-omitted-last-period` | `period_alignment` `FAIL`: 3 October, the last closed period, left out |
| `mutant-cell-below-floor` | `period_floor` `FAIL` |
| `mutant-complementary-not-suppressed` | `period_floor` `FAIL` |
| `periods-fixed-across-anchors` | `period_fixed` `PASS` |
| `mutant-period-changed-across-anchors` | `period_fixed` `FAIL` |
| `mutant-period-dropped-across-anchors` | `period_fixed` `FAIL`: the later History drops 2 October |
| `refused-range-interval` | signed refusal `policy_declined` |
| `refused-range-interval-other-requester` | the same token, for a second requester |
| `refused-open-period-anchor` | signed refusal `policy_declined`: asked at the checkpoint of noon on 4 October |
| `refused-detailed-other-requester` | signed refusal `policy_declined` |
| `refused-capacity-exceeded` | `evidence-interop/1` only: signed refusal `capacity_exceeded`, the node declines for its own load; `UNKNOWN` (IP §8.1) |
| `detailed-peer-confirmed` | accepted; one exchange `peer_confirmed` with `issuer_independence` `NOT_CHECKED`, four `self_reported` (one-sided, redundant, two not joinable) |
| `mutant-labelled-corroborated` | `labels` `FAIL`: two keys, no evidence about their controllers |
| `mutant-same-key-halves-labelled-peer-confirmed` | `labels` `FAIL`; the pair is redundant |
| `mutant-unjoined-halves-labelled-peer-confirmed` | `labels` `FAIL` |
| `mutant-uncited-halves-labelled-peer-confirmed` | `labels` `FAIL` |
| `mutant-one-sided-labelled-peer-confirmed` | `labels` `FAIL` |
| `mutant-untrusted-peer-labelled-peer-confirmed` | `labels` `FAIL` |

In every case whose envelope is answered, the IP §8 mapping of the recipient's requirement is
`UNKNOWN`/`not_evaluable` (§8.1).

### 9.5 The `/1` cases

The definitions `service_history_example/1` and `service_history_verdicts_example/1` are the
`/0` examples naming `inference-service-history/1`. Each case is the Standard History of §9.1 with
2 October's cells replaced by the table it is about (floor 5); a count carries no records (§4.2),
so the table need not match the card. The last two add the verdict counts member.

| Case | Expected |
|---|---|
| `v1-standard-served` | accepted: one model withheld and its partner, as under `/0` |
| `v1-total-withheld-two-under-floor` | accepted: models 4 and 4, total withheld `complementary` |
| `v1-total-withheld-five-ones` | accepted: five models of 1, total withheld `complementary` |
| `v1-total-under-floor-withheld-complementary` | accepted: models 1 and 1, total 2 withheld `complementary`, not `below_floor` |
| `v1-total-pins-nothing-published` | accepted: models 3 and 4 withheld, total 7 published |
| `mutant-v1-total-pins-two-under-floor` | `period_floor` `FAIL`: models 4 and 4 withheld beside a published 8 |
| `mutant-v1-total-pins-five-ones` | `period_floor` `FAIL`: five models of 1 withheld beside a published 5 |
| `mutant-v1-total-pins-beside-published` | `period_floor` `FAIL`: 10 published, 4 and 4 withheld, total 18 published |
| `mutant-v1-total-short-of-withheld` | `period_floor` `FAIL`: 10 published and three models withheld beside a published 12, short of one per withheld model |
| `mutant-v1-total-over-withheld` | `period_floor` `FAIL`: 10 published and two models withheld under the floor beside a published 19, more than two cells under the floor hold |
| `mutant-v1-total-withheld-beside-one-model` | `period_floor` `FAIL`: a total withheld `complementary` beside one model withheld under the floor |
| `v1-verdict-total-withheld` | accepted: a verdict result's table of 4 and 4, its total withheld `complementary` |
| `mutant-v1-verdict-total-pins` | `period_floor` `FAIL`: the same table with its total of 8 published |

### 9.6 The `/2` cases

The definitions `service_history_example/2`, `service_history_detail_example/2` and
`service_history_verdicts_example/2` are the `/0` examples naming `inference-service-history/2`.

`testdata/inference-service-history-v2-base/` holds every case of §9.4 under `evidence-interop/1`,
with these definitions. No table in them has a shape that §6.2 items 5 or 6 change, so each case
expects what it expects under `/0`.

`testdata/inference-service-history-v2/` holds the cases below. Each is the Standard History of
§9.1 with 2 October's cells replaced by the table it is about (floor 5). The last four add the
verdict counts member.

| Case | Expected |
|---|---|
| `v2-standard-served` | accepted: one model withheld and its partner, the bounds leaving 1 to 4, total 12 published |
| `v2-total-withheld-two-under-floor` | accepted: models 4 and 4, total withheld `complementary` (item 5) |
| `v2-total-withheld-five-ones` | accepted: five models of 1, total withheld `complementary` (item 5) |
| `v2-total-under-floor-withheld-complementary` | accepted: models 1 and 1, total 2 withheld `complementary` (item 5) |
| `v2-total-pins-nothing-published` | accepted: models 3 and 4 withheld, total 7 published |
| `v2-one-value-least` | accepted: models 1, 5 and 9, total withheld `complementary` |
| `v2-one-value-most` | accepted: models 4, 6 and 6, total withheld `complementary` |
| `v2-one-value-partner-at-floor` | accepted: models 3, 5 and 5, total withheld `complementary` |
| `v2-two-values-published` | accepted: models 3, 6 and 6, total 15 published (3 or 4) |
| `v2-one-value-nothing-published` | accepted: models 1 and 5 with nothing published, total withheld `complementary` |
| `v2-two-values-nothing-published` | accepted: models 3 and 7 with nothing published, total 10 published (1 to 4) |
| `v2-total-withheld-beside-one-model` | accepted: one model withheld, its partner and the total withheld, where the bounds leave 1 to 4; a verifier sees the shape only (SH-14) |
| `mutant-v2-total-pins-two-under-floor` | `period_floor` `FAIL`: models 4 and 4 withheld beside a published 8 |
| `mutant-v2-total-pins-five-ones` | `period_floor` `FAIL`: five models of 1 withheld beside a published 5 |
| `mutant-v2-total-pins-beside-published` | `period_floor` `FAIL`: 10 published, 4 and 4 withheld, total 18 published |
| `mutant-v2-total-short-of-withheld` | `period_floor` `FAIL`: 10 published and three models withheld beside a published 12 |
| `mutant-v2-total-over-withheld` | `period_floor` `FAIL`: 10 published and two models withheld under the floor beside a published 19 |
| `mutant-v2-one-value-least` | `period_floor` `FAIL`: models 1, 5 and 9 with the total of 15 published |
| `mutant-v2-one-value-most` | `period_floor` `FAIL`: models 4, 6 and 6 with the total of 16 published |
| `mutant-v2-one-value-partner-at-floor` | `period_floor` `FAIL`: models 3, 5 and 5 with the total of 13 published |
| `mutant-v2-one-value-nothing-published` | `period_floor` `FAIL`: models 1 and 5 with the total of 6 published |
| `mutant-v2-no-value-low` | `period_floor` `FAIL`: models 1 and 5 withheld beside a published 9 and total 14, leaving no value |
| `mutant-v2-no-value-high` | `period_floor` `FAIL`: models 1 and 5 withheld beside a published 9 and total 23, leaving no value |
| `mutant-v2-total-withheld-without-partner` | `period_floor` `FAIL`: a total withheld `complementary` beside one model withheld under the floor and no partner |
| `v2-verdict-total-withheld` | accepted: a verdict result's table of 4 and 4, its total withheld `complementary` |
| `mutant-v2-verdict-total-withheld` | `period_floor` `FAIL`: the same table with its total of 8 published |
| `v2-verdict-one-value` | accepted: a verdict result's table of 1 and 5, its total withheld `complementary` |
| `mutant-v2-verdict-one-value` | `period_floor` `FAIL`: the same table with its total of 6 published |

### 9.7 The `/3` cases

The definitions `service_history_example/3` and `service_history_detail_example/3` are the `/0`
examples naming `inference-service-history/3`. Each History is §9.1's at 4 October's anchor,
with `witness_named` (§8.2) and the receipts the case names. Receipts a reply carries beside the
envelope are in the case's `inputs.witness_receipts`, in the card's receipt shape. What a verifier
shows of the witness (§8.5 item 3) adds `witness_named` and `no_receipt`: the pack key of the line
shown where the History carries no receipt, or none.

| Case | Expected |
|---|---|
| `v3-standard-served` | accepted: witness named; 2 receipts counted, 1 not counted (witness key not configured); no line |
| `v3-witness-named-no-receipt` | accepted: witness named, no receipt; shows "witness named, no receipt yet" |
| `v3-no-witness` | accepted: no witness named, no receipt; shows "no witness named" |
| `v3-receipt-not-counted` | accepted: witness named; one receipt, not counted (witness key not configured); no line |
| `v3-receipt-beside` | accepted: the reply of `v3-witness-named-no-receipt` with one receipt beside it; 1 counted; no line |
| `v3-receipt-beside-not-covering` | accepted: a receipt beside the envelope over a checkpoint the card does not hold, shown not counted; the History carries none, so "witness named, no receipt yet" shows |
| `v3-receipt-beside-bad-signature` | accepted: a receipt beside the envelope whose signature does not verify, shown not counted |
| `v3-receipts-repeated` | accepted: one receipt beside the envelope twice and a card receipt again beside it; each counts once, 3 counted, 1 not counted |
| `v3-detailed-witness-named` | accepted: a Detailed History, witness named, no receipt; shows "witness named, no receipt yet" |
| `v3-one-value` | accepted: models 1, 5 and 9, total withheld `complementary` (§6.2 item 6 under `/3`) |
| `mutant-v3-one-value` | `period_floor` `FAIL`: the same table with its total of 15 published |
| `mutant-v3-witness-named-missing` | `artifact_form` `FAIL`: no `witness_named` |
| `mutant-v3-witness-named-not-boolean` | `artifact_form` `FAIL`: `witness_named` is the text `"yes"` |
| `mutant-v3-witness-named-declared` | `artifact_form` `FAIL`: `declared` lists `witness_named` |
| `mutant-v2-witness-named` | `artifact_form` `FAIL`: a `/2` artifact carrying `witness_named` its definition does not list |
| `v2-host-member-witness-named` | accepted: a `/2` definition's own member named `witness_named`, declared, which `/2` allows |
| `mutant-v3-member-named-witness-named` | `definition_form` `FAIL`: a definition member named `witness_named` (§4.1) |
| `refused-v3-witness-state-unknown` | refused `policy_declined`: the node does not hold the anchor's `witness_named` value (§8.4) |
| `v3-two-anchors` | accepted, `period_fixed` `PASS`: `false` at 4 October's anchor, the same artifact when asked again after the next boundary, and `true` at that boundary |

## 10. Session agreements

One accepted record MAY cover a bounded session of exchanges, so that each exchange cites the
agreement instead of negotiating again. This profile uses IP §11.1 unchanged for it:

- the agreement is an IP acceptance record whose `transaction` names the session and whose
  `session` carries its window and the digests of its policy and terms [IP §11.1.3];
- an exchange is covered by the agreement only when its execution records, the node's half
  among them, cite the acceptance's record digest and every time held for it lies within the
  session window [IP §11.1.3];
- "accepted before the action" is shown only with ordering evidence [IP §11.1.5]. Without it a
  verifier shows "agreement present; ordering not established";
- acceptance is not authority to spend or to bind a principal [IP §11.1.6].

An agreement has one counterparty, so counts per agreement would publish per-counterparty data
to every requester. A Standard History therefore carries no session counts. A Detailed History
shows, per exchange, the agreement its node's half cites and whether the exchange is covered; an
exchange outside the session's window or bound is shown as not covered. These are rules for the
responder; a verifier applies them where the acceptance record is carried.

## 11. Carriage

Requests and replies are carried by any IP carriage (the native stream, HTTP, A2A or MCP), with
IP's rules unchanged [IP §11.4]. The canonical artifact for one (subject, anchor, derivation) is
the same octets whatever the requester, nonce or carriage [ER §5]; each envelope binds one request
[IP §6.2].

- A node advertises that it answers History requests only if its operator chooses to. A discovery
  manifest MAY list a Standard definition's identifier. It never lists a Detailed definition, its
  identifier or its recipient, and never per-exchange identifiers [IP §11.4.3].
- Whether a Standard History is answered to requesters with no prior exchange with the node is
  the node's policy. When the policy declines, the refusal is `policy_declined`, the same for
  every such requester.

## 12. Security and privacy considerations

- **Cadence and volume.** A history card discloses a stream's cadence and volume [ER §12]. Counts
  disclose use. §6 bounds what a sequence of this profile's answers reveals; it does not make one
  answer reveal nothing.
- **Differencing.** Aligned, closed, non-overlapping, fixed periods, one policy per node and the
  per-cell floor with complementary suppression stop two period counts being subtracted to isolate
  one exchange. They do not cover the history card: every checkpoint's log size is exact, with no
  floor. Answering only at period boundaries (§6.1 item 2) stops an answer showing the stream's
  size inside a period that is still open. It delays, and does not remove, the card's disclosure:
  a later answer's card carries every earlier checkpoint, including those inside a period, each
  with its exact log size. A requester who already knows all but one
  exchange of a cell can still learn the last; the floor limits, and does not remove, what such a
  requester learns. Complementary suppression covers what §6.2 items 3, 5 and 6 name, not every
  derivation. Under `/0` and `/1`, one cell withheld `below_floor` and its `complementary`
  partner beside a published total can be fixed when the bounds of §6.2 item 6 leave one value:
  when the rest is the least the two can hold (1 + `floor`), when it is the most (`floor` − 1
  plus the smallest published cell), or when the smallest published cell is the floor itself.
  Floor 5: models 1, 5 and 9 publish the 9 and a total of 15, and a rest of 6 can only be 1 and
  5; models 3, 5 and 5 publish a 5 and a total of 13, and a rest of 8 can only be 3 and 5, since
  the partner lies between 5 and 5. (Before `/2`, this text gave the second example as the most
  the two can hold; that end is 4 + 5 = 9, and the rest is 8.) At a floor of 2 every listed
  `below_floor` cell is 1, whatever is published.
- **The floor's promise** (`inference-service-history/2`, `/3` and `/4`). Within one table, the floor hides the
  exact value of a cell withheld `below_floor`; it does not hide every bound on it. Floor 5:
  models 3, 6 and 6 publish a 6 and a total of 15, and a reader learns that the withheld model is
  3 or 4. A `complementary` total beside one `below_floor` cell tells a reader that §6.2 item 6
  found one value, which narrows the cell to 1 or `floor` − 1 where the smallest published cell
  is above the floor. Two exceptions remain, where withholding the total does not hide the cell: at a
  floor of 2 every listed `below_floor` cell is 1, and in a table where no dimension cell is left
  published (one `below_floor` cell and its partner only), item 6 finds one value only at a rest
  of 1 + `floor`, so withholding the total there tells a reader the cell is 1, as publishing it
  would. The promise is per table: a cell one definition withholds can be published by another
  definition of the same node with a lower floor, or derived from another counts member of the
  same unit and period, under every revision (agent-action-capsule#720). A key's earlier `/0` or
  `/1` answers keep the disclosure they had when served; moving to `/2`, `/3` or `/4` under a new key
  (§6.1 item 10) withdraws nothing already served (SH-8).
- **Verdicts and audits held.** The ask by digest (§5.3, §5.4) is answered per verdict or per receipt audit,
  outside the period counts and with no floor, so a count under the floor does not hide whether one is held. It
  tells a requester that knows the digest whether the node holds that verdict or audit, and no body; who may ask is the host's. Where one
  party's own asks make up a verdict count, that party can infer from the published count that
  the count is of its asks (and, for audits, of its own audits).
- **Another derivation of the same stream.** §6 bounds only this profile's answers. A
  `standard_history/1` or `standard_history/2` card counts the holder's deals over a window ending
  at any anchor, with no floor: two such cards under the node key, at consecutive checkpoints, differ by what was
  committed between them, which can be one exchange. §6.1 item 8 therefore forbids a node that
  serves this profile's Standard level to serve that card under the same key. A verifier sees a
  breach only when it holds both answers.
- **Self-reported counts.** Every count is the node's statement over its own stream. The History
  artifact is not itself logged or inclusion-checked: a changed or dropped closed period is caught
  only by `period_fixed`, by a verifier that holds two answers. The population check is
  `NOT_CHECKED` for counts (§4.2). `period_alignment` checks where the periods start only to the
  resolution of the card's checkpoints: a first record is placed only before the first checkpoint
  that commits a record, so periods left out before the one that checkpoint falls in, or before
  the one it ends, are not detected, in one answer or across answers.
- **What one key proves.** Every envelope verifies under the node key. That shows the key signed
  the answer, not who operates it, and not that the node is independent of any peer.
- **Peer halves.** A peer half shows that the peer's key signed its record. It does not show the
  peer is independent of the node (§7.2). A Detailed History reveals the peer's half to the
  recipient; the node releases it only under the peer's and its own policy.
- **Claims stay claims.** A model name, weights digest, hardware or execution-environment claim is
  the node's statement, shown as such, and never "ran" or "verified".
- **Receipt audits are a party's.** A receipt audit counted under §5.4 is signed by the requesting node, a party to the exchange (never by the audited node), so the count is the audited node's statement of the party's own checks and not of independent ones; it is labelled `self_reported`, shows only `passed` and `failed`, shows no more than the counts (one requesting node can make several attempts on one exchange, so they say nothing of how many nodes or exchanges are behind them), and is never added to the referee verdict counts, whose underlying verdicts a referee that is party to neither half signs (§5.3). The audited node counts it from its own log, so an audit sealed but not yet delivered to it is counted when its log commits it, in that later period (§6.1 item 4).
- **A witness named.** Under `inference-service-history/3` and `/4`, `witness_named` is the node's statement
  about its configuration. It shows neither that a witness received a checkpoint nor that one will
  sign; only a receipt the verifier checks shows that a rewrite is detectable (§5.2). A node that
  names a witness and never obtains a receipt reads "witness named, no receipt yet" at every anchor.
  The member says whether a witness is named, not which one, so it discloses no witness endpoint.
  Receipts carried beside the envelope are unsigned carriage (§5.2): a party on the path that
  removes them makes such a History read "witness named, no receipt yet", never counted, and one
  that adds a receipt that does not verify or covers no checkpoint has it shown not counted; the
  History still passes, as the node signed none of it.
- **No ordering.** This profile defines no score, rank or ordering of nodes, providers or
  exchanges, and a verifier that follows it shows none and outputs none. A requester's own
  admission policy may read a History to decide on one candidate node on its own ([Dependency
  boundary](#dependency-boundary)); it never ranks candidate nodes, and its decision is the
  requester's conclusion, not the node's statement.

## 13. Open points

| # | Point |
|---|---|
| SH-1 | One node key per History. Composing Histories across a key rotation needs a signed link between the two keys. |
| SH-2 | The definition frame (§4.1), which IP leaves open as P-14. If IP fixes common member names, a later version adopts them. |
| SH-3 | A Standard declaration split between the definition (`kind`, `rule`) and the artifact (`interval`, `live_set`), because one Standard definition is answered at every anchor (§4.2). |
| SH-4 | `coverage_declaration_population` `NOT_CHECKED` for counts, which carry no records (§4.2). IP §7.1 could also be read to give `NOT_PRESENT`, which IP §6.7.3 item 4 maps to `INSUFFICIENT`; either way no completeness requirement is `SATISFIED`. A count checkable against records needs a disclosure of the records, or a verification-material kind for counts. Relatedly, ER §3.3 asks that a derivation result come with what the requester needs to check its binding; a count has nothing of the kind in this revision. |
| SH-5 | The closed list of units (§5.1). The requirements' roles `conflict` and `unknown` are both counted in `exchanges_unattributed`; a later revision may split them. |
| SH-6 | The labels and the peer-confirmation join (§7). The join's citation member is ER §3.1.1's. The citation is one-way; a two-way join (the peer's half citing the node's) would let `peer_confirmed` show receipt of the answer. `corroborated` needs evidence of distinct controllers in a form IP does not register (IP P-60). |
| SH-7 | The period rules (§6.1): time-aligned periods, answers only at period boundaries, the refusal token, fixed cells, one policy per node, no `standard_history/1` or `/2` card under the same key, no earlier revision of this profile under the key of a later one (§6.1 items 9 and 10). No profile minimum for `length_s` or `floor` is set. The history card's exact log sizes are outside the period rules (§12). |
| SH-8 | Complementary suppression. `inference-service-history/0` (§6.2 item 3) checks only one suppressed cell beside a published total; `/1` (§6.2 item 5) also withholds a total that pins two or more cells withheld under the floor, and stops there, as ruled (https://github.com/action-state-group/agent-action-capsule/issues/616#issuecomment-7090061796). Still open under `/0` and `/1`: a withheld cell and its `complementary` partner fixed when the bounds of §6.2 item 6 leave one value (the rest is 1 + `floor`, or `floor` − 1 plus the smallest published cell, or the smallest published cell is the floor) (§12). `/2` (§6.2 item 6) withholds that total too, and stops there, as ruled (https://github.com/action-state-group/agent-action-capsule/issues/672#issuecomment-7232742799): narrower bounds remain, and so do a floor of 2 and a table with no dimension cell left published (§12). Open under every revision: a cell derived across definitions or counts members (agent-action-capsule#720). |
| SH-9 | The Detailed level declares `holder_selected`. A Detailed History complete relative to the node's exchanges with the recipient needs the records in a form whose population can be checked. |
| SH-10 | Referee verdict eligibility (§5.3): the form of the referee's selection statement is not fixed here. |
| SH-11 | The History properties (§8.3, §6.3) as properties in IP's vocabulary that are not IP §7.2 envelope properties and never enter the IP §8 mapping. |
| SH-12 | The vector-only formats of §9. |
| SH-13 | A host's definition conforms by its digest (§4.1). A host definition fixed before it carries `profile`, `coverage_declaration` and `period_policy` conforms only as a new version. |
| SH-14 | No vectors in this revision for: session coverage (§10); `definition_form`, `definition_binding`, `history_card_content`, `coverage_declaration_form` or `coverage_declaration_anchor` failing; a key accepted on first contact; a count that mixes units under a registered unit, which needs the records to detect; a node that also serves `standard_history/1` or `/2` under its key (§6.1 item 8), or `/0` Standard Histories beside or before `/1` ones under one key (§6.1 item 9), or `/0` or `/1` ones beside or before `/2` ones (§6.1 item 10), which a verifier sees only when it holds answers of both; a pinning total under the floor withheld `below_floor` rather than `complementary` (§6.2 item 5), which no verifier can see, since a withheld total has no value: the reason is the producer's; under `/2`, a total withheld `complementary` beside one `below_floor` cell and its partner when §6.2 item 6 leaves two or more values, which no verifier can see either: a verifier checks only that the table has item 6's shape; a floor other than 5, so none for a floor of 2; a stream whose card commits no record. The verdict counts member has its own set, `testdata/inference-service-history-verdicts-v0/`, whose shape is fixed for it alone (§9, SH-12, SH-16); it has cases for `artifact_form` failing, and none for a published total that differs from its published cells, two or more models withheld under the floor beside a published total under `/0` (SH-8; `/1`'s are in `testdata/inference-service-history-v1/`), or the delivery of a verdict and the ask by digest (SH-15). |
| SH-15 | Verdicts the node received without asking (§5.3), and receipt audits the requesting node delivered (§5.4): the delivery that puts such a verdict or audit in the node's log, and the ask by digest, are the host's; this profile fixes only what counts and that the count is over the node's own log. Because the ask is the host's, one implementation cannot yet check another's omissions; interoperable omission checking is open. |
| SH-16 | §5.3's rules that the result being counted is signed by the checker and never by the node it concerns, that a verdict count is the count of one kind of check, a referee verdict, and that the four results stay separate counts, have no History property in §8.3. The verdict counts vectors pin them through their vector-only shape (§9, SH-12), so a host that uses another shape can break them and pass every property. The same holds for §5.4's rules that the audits a count holds are signed by the requesting node, that it is a count of the one kind of check `receipt_audit`, and is never added to the referee counts: the receipt audit vectors pin them through their vector-only shape. |
| SH-17 | Receipt audits (§5.4). The attempt identifier and the form of the requesting node's signature are the host's; a verifier sees only the counts, so which records a node counted, and that a later record of a counted attempt was not, is the producer's and is pinned by the record-level vectors only. A later record of a counted attempt, whether it repeats or contradicts the result, is absent from every figure and is not shown apart; whether it should be shown apart, as §5.3 shows a verdict not adjudicated, is open. The labels `check` and `signed_by` of the member are vector-only (SH-12, SH-16), as `verdict_counts`'s are: no History property in §8.3 checks them, and §5.3's closed list of kinds is a rule for the producer. The names `receipt_audit_counts`, `receipt_audits` and `requesting_node` are this revision's own (§5.4); `passed` before `failed` follows the order in which a host lists the results, where the referee cells are alphabetical, and is pinned by `/4`'s counting table. |
