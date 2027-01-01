# Judge Record Family — v1

**Status.** Design specification, pre-Internet-Draft, alongside agent-action-capsule's
`spec/evidence-result-v0.md`. This
document defines the **judge record family**: the record shapes a compile-time contract check, a
semantic evaluation, a period close, a sampling manifest, a human rating, a twin adjudication and
its responses, and a calibration summary all use to report what was judged and on what basis. It
exists because two families currently encode the same two capsules for the same purpose —
`evaluation-compiler` fixtures and an earlier internal harness's `judge_judgment`/`judge_adjudication` — and
the planned book-verb and skills tooling that consumes these records
needs exactly one.

**Companion schemas.** `schemas/judge/*.json` — eight JSON Schemas (2020-12), one per record shape
below. Each describes the semantics fixed here or, for `close/v1` and `calibration-summary/v1`,
those fixed in [agent-action-capsule `spec/evidence-result-v0.md` section 4.6](https://github.com/action-state-group/agent-action-capsule/blob/a5c3e7746fd055e3daed0d968190cb8908093b7e/spec/evidence-result-v0.md#46-records-a-claim-cites-closev1-calibration-summaryv1-and-x-evidence-links); where they conflict, the defining text governs and the schema is corrected to match.

## Dependency boundary

**Owns:** six of the eight record shapes below (not `close/v1` or `calibration-summary/v1`), the shared `Citation` and `Basis` building blocks, and the
old-field → new-field mapping in §9.

**Depends on, and mirrors by reference rather than redefines** (`evidence-result-v0.md`,
`evidence-result-v0.json` and `REGISTRY.md`, wherever named here, are agent-action-capsule's):

- The Evidence Layer's (`draft-mih-agent-evidence-layer-00.md`) closed eight-value `epistemic_type`
  set (section "Epistemic Type") and its `principal_ref` convention. Vendored machine-readably at
  `schemas/vendor/epistemic-types.json`, in upper case, for this family's own parity check (§0).
- The Evidence Layer's six-state reconcile vocabulary and Close model (section "Reconcile and
  Close"), which `close/v1` (§3) encodes.
- The Evidence Contract's `Verdict` (`met | not_met | not_evaluable | out_of_scope`), mirrored by
  `evaluation-report/v1`'s `cases[].verdict`, the same vocabulary as `evidence-result-v0.json`'s
  `Claim.verdict` (Result v0 §4.2).
- `evidence-result-v0.json`'s and `evidence-plan-ir-v0.json`'s `<contract_id>@<version>`
  `contract_ref` convention.

**Explicitly out of scope (never defined here):** a judging engine, a sampler, or a calibration
computation. This document names what a conforming judge record looks like on the wire — the same
boundary `evidence-result-v0.md`'s Dependency boundary draws. It also never names
`score`/`scoring` or `reputation`; every synthetic fixture's placeholder is `EXAMPLE-ORG`, never a
company name.

## 0. The family-wide citation convention

Every record in this family cites what it read by digest, with a `citation_purpose` stating why —
never a bare digest and never inline bytes:

```
citation:
  type: string               # the cited artifact/record type, open token
  digest_alg: "SHA-256"
  digest: <64-hex>
  citation_purpose: string    # open token stating why this record cites the target
```

Each schema below fixes `citation_purpose` to a specific constant per field (`compiles_contract`,
`grounds`, `method`, `approves`, ...) rather than leaving it free at each call
site — a reader can tell what a citation is for from the field's own schema, not from trusting the
string a producer happened to write.

Every schema also fixes `epistemic_type` to exactly one value (a `const`, never an `enum`) — the
epistemic type is a property of the *record shape*, not a per-instance choice. §0's own check,
`schemas/check_judge_record_examples.py`, applies an epistemic-type parity check to this
family: every schema's `epistemic_type` const, a python-side table
(`SCHEMA_EPISTEMIC_TYPES`), and `schemas/vendor/epistemic-types.json`'s vendored copy of the
Evidence Layer's set must agree, with its own mutant check.

## 0a. Evidence Layer links on a judge record — `x-evidence-links`

The `x-evidence-links` member is defined in [agent-action-capsule `spec/evidence-result-v0.md` section 4.6](https://github.com/action-state-group/agent-action-capsule/blob/a5c3e7746fd055e3daed0d968190cb8908093b7e/spec/evidence-result-v0.md#46-records-a-claim-cites-closev1-calibration-summaryv1-and-x-evidence-links); this document does not define it. It is not a
§0 citation.

## 1. Contract Compile — `contract-compile/v1`

`epistemic_type: producer_claim` — the compiler's own claim that it compiled a given contract into
a given skill, with a human approval record on file. Unverified by any store until something else
cites it.

```
contract-compile:
  record_version: "contract-compile/v1"
  record_id: string
  epistemic_type: "producer_claim"
  compiled_at: date-time
  contract_ref: <contract_id>@<version>
  contract: citation                # citation_purpose: compiles_contract
  compiled_skill: [citation, ...]   # citation_purpose: compiled_skill, >=1
  human_approval: citation          # citation_purpose: approves — REQUIRED, not optional
```

A Contract Compile with no `human_approval` citation is not a legal record in this family — the
compile step never self-certifies; a human approval is always a separately committed fact this
record cites, never a boolean this record sets on itself.

## 2. Evaluation Report — `evaluation-report/v1`

`epistemic_type: semantic_judgment` — a judgment reached by interpretation, not direct observation.
Unifies an earlier internal harness's `judge_judgment`/`judge_adjudication` and its
`judge_judgment_adapter` row convention into one schema: a per-case verdict in the Evidence Contract's vocabulary,
each case citing the acts it grounds on and the method it was judged against, all cases sharing one
judge pin.

```
evaluation-report:
  record_version: "evaluation-report/v1"
  record_id: string
  epistemic_type: "semantic_judgment"
  generated_at: date-time
  contract_ref: <contract_id>@<version>
  judge_pin: basis                  # §6: model_id, prompt_digest, axes_digest?, weights_digest?, sampling
  cases:
    - case_id: string
      verdict: met | not_met | not_evaluable | out_of_scope   # owned by the Evidence Contract
      acts: [citation, ...]         # citation_purpose: grounds, >=1
      method: citation              # citation_purpose: method — REQUIRED
      clause_ref?: string           # the clause id, in the pinned contract_ref, this case answers
```

**`clause_ref` (optional).** A grouping key: the id of the clause, within the Evidence Contract
`contract_ref` pins, that the case answers. It is a non-empty string, never free text, and never carries the
judge's or an adjudicator's words: words can quote conversation content, so any such record is a
separate cited record under the share gate, not a member of the `Case`. Absent, the case names no
clause. A verifier on a schema that predates this member refuses a report that carries it, since
`Case` is closed to unknown members. **Normative, not schema-enforced in v1:** that the id exists
in the pinned contract needs the contract, which JSON Schema cannot see; a conforming verifier that holds the contract MUST
reject a report whose `clause_ref` is not a clause of it, in addition to schema validation. A
verifier without the contract cannot check it and MUST NOT treat the value as verified.

**`out_of_scope` (Result v0 §4.2).** A case is `out_of_scope` when the judge found that the situation
its criterion describes did not arise. A judge answers it only for a requirement whose contract
carries `out_of_scope_allowed`, and a producer MUST NOT map such an answer to any other verdict: where
the requirement has no switch, the case is malformed and backs no counting claim. A case names a
`case_id`, not its requirement, so the record alone cannot show the switch; the claim that cites the
case is held to Result v0 §4.2, and a third party that needs more re-evaluates. A reader that counts
case verdicts counts `out_of_scope` on its own: never as `met` or `not_evaluable`, and never as the
not-applicable exclusion (Result v0 §3). (No reader
in this repository counts case verdicts today: the presentation views take verdicts from claims.)

**This is the single-party case of `adjudication/v1`'s shape, not a parallel family.** The report's
`judge_pin` has the same fields as `adjudication/v1`'s `basis` (§6), stated once for all cases, and
each `Case` carries its own `verdict` and `method`. A single-party evaluation is an adjudication
where the rubric stands in for a second party, not a structurally different act of judgment. The two
schemas differ in verdict vocabulary (the Evidence Contract's
`met`/`not_met`/`not_evaluable`/`out_of_scope` vs. `corroborated`/`inconclusive`/`contradicted`,
mesh's twin-comparison vocabulary) and in what is judged (the acts a `Case` cites, against the rubric
its `method` cites, vs. one or two `parties` citations).

## 3. Close — `close/v1`

`close/v1` is defined in [agent-action-capsule `spec/evidence-result-v0.md` section 4.6](https://github.com/action-state-group/agent-action-capsule/blob/a5c3e7746fd055e3daed0d968190cb8908093b7e/spec/evidence-result-v0.md#46-records-a-claim-cites-closev1-calibration-summaryv1-and-x-evidence-links); this document does not define it. Its companion schema is
`schemas/judge/close-v1.json`.

The notes below are informative.

**One schema serves both the single-store period Close and capsule-emit-mesh's two-party Close** —
no mesh-specific record kind exists for the latter; mesh's own repo has no formal schema for it
today (searched: no `peer_reconciliation`/`seal_close` match). Section 4.6 rules that the two-party
link's type is `cites`; the reason is that its definition is the relationship: the reconcile tallies (`a_only`, `b_only`,
`conflicting`, ...) are "intelligible only with reference to" the peer's Close, and a `cites` link
"lifts nothing about the target beyond the target's own committed claim". It is deliberately not
`acknowledges` — a counterparty `acknowledges` link is what makes the *peer's* Close AGREED, and this
link is present under every status, UNILATERAL included — and not `closes`, which names the range or
set of records a Close binds as reconciled; a Close does not bind the peer store's Close.

The link was earlier carried as `reconcile.peer_close`, a §0 citation with `citation_purpose:
reconciles_with`. That token is not registered (agent-action-capsule `spec/REGISTRY.md` §11) and the
relationship is an Evidence Layer link, not a Capsule citation, so it moved to `x-evidence-links`
(ruled 2026-10-04). The released vector in the old shape is frozen byte-for-byte at
`testdata/judge/close/pos-example-org-close.json` and is rejected by the current schema; its successor
is `pos-example-org-close-linked.json`.

## 4. Sample Manifest — `sample-manifest/v1`

`epistemic_type: producer_claim` — the sampler's own statement of what it selected.

```
sample-manifest:
  record_version: "sample-manifest/v1"
  record_id: string
  epistemic_type: "producer_claim"
  generated_at: date-time
  policy: citation                  # citation_purpose: sampling_policy
  stratification: { <stratum>: integer, ... }
  cases: [string, ...]              # case ids, >=1
```

### 4.1 `sample-manifest/v2`: a draw neither party chose

For a sample drawn between two parties, so that neither chose which cases are in it. `/1` is
unchanged; a sampler that draws by its own policy keeps writing it.

```
sample-manifest:
  record_version: "sample-manifest/v2"
  record_id: string
  epistemic_type: "producer_claim"
  generated_at: date-time
  policy: citation                  # citation_purpose: sampling_policy
  stratification: { <stratum>: integer, ... }
  draw_rule:
    witness: string                 # the witness's address
    operator: string                # who operates it: neither party
    key_id: string                  # its receipt key, Ed25519
    period: {from: date-time, until: date-time}   # UTC; from included, until excluded
    sample_size: integer            # n, >=1
    subjects: {buyer: string, seller: string}   # naming the deal or holder, the period and the side
  attempt: integer                  # >=1
  lists: { buyer|seller: {digest: hex64, count: integer}, ... }   # each side that committed
  outcome: "drawn" | "no_draw"
  seed: hex64                       # drawn only
  cases: [string, ...]              # drawn: >=1; no_draw: absent
  one_sided: [{reference: string, listed_by: string, backed: boolean}, ...]  # the lists' differences
  candidate_count: integer          # the deals the sample is taken from
  unbacked_shared_count: integer    # deals both lists name and neither backs
                                    # these three: present exactly when lists has both sides
  no_draw_reason: string            # no_draw only
```

- **The rule is fixed by both sides.** `draw_rule` is named before the period, and each side's
  commitment carries its digest; two commitments with different rules give `no_draw`.
- **Which deals are in the period.** A deal's reference is its `deal_id`. It belongs to the period
  that contains the `at` of its **offer record**, the `propose` record both sides' agreements cite
  by digest, read as a UTC instant against `from` (included) and `until` (excluded). Neither side's
  own book time decides it, so two honest sides never put one deal in two periods.
- **A commitment** is a statement signed by a side's own key that names the deal or holder, the
  period, both sides' roles, its attempt, its subject and the rule's digest, and fixes its side's
  list: the SHA-256 of the JCS form of the array of one `{"agreement", "offer", "reference"}` per
  deal of the period, sorted by `reference`, each reference once, and its count. `offer` is the
  record digest of the deal's offer and `agreement` that of the agreement citing it that carries
  the signature the offer does not; both are `null` when the side does not hold records carrying
  both sides' signatures. Its subject is the rule's subject for its side, then `/` and the attempt
  number. The side registers the
  commitment with the witness as the **payload** of a statement under its subject, so that the
  witness's entry hash covers the side's signature. The statement's subject equals the
  commitment's. A list supplied that does not match the digest and count is not the side's list.
- **Which counts.** For each side, the earliest entry under its subject whose payload is a valid
  commitment of that side for that period. Entries differ by entry hash; a repeat of one entry
  returns one Receipt.
- **The seed** is the lowercase hex of the SHA-256 of the signature of the Receipt the witness
  issued when the later of the two counting commitments was registered, under `key_id`. In it
  `leaf_index` is `tree_size - 1`, and the other side's counting Receipt has a smaller
  `leaf_index`. A Receipt issued again under another key or algorithm never counts.
- **One candidate set.** A deal is **backed** when either side's list carries its `offer` and
  `agreement` digests, and the records supplied under them carry both sides' signatures, that
  `deal_id` and an offer `at` in the period. The candidates are the backed deals, whichever lists
  name them. A deal no list backs is not a candidate, even when both name it, so an invented
  reference costs a check and no review. Which deals are backed is fixed by the commitments: a
  record named by a digest and not supplied makes the draw `NOT_CHECKED`, naming the side.
- **Findings.** A deal only one side lists is named in `one_sided`, "listed only by the buyer" or
  "listed only by the seller", with whether it is `backed`: shown, never dropped, and alone not
  showing who is wrong. Anyone may also review a deal named in `one_sided`; that result is shown
  apart from the sample and never counted in its rate.
- **Whenever both lists are available**, whatever the outcome, the record names every one-sided
  deal and carries `candidate_count` and `unbacked_shared_count`. So a `no_draw` (different rules,
  a closed attempt) hides no difference between the lists. With one side uncommitted there is
  nothing to compare. A `NOT_CHECKED` result over two available lists (a record not supplied, an
  unexplained earlier entry) still shows every one-sided deal of the lists claimed, with no
  `backed` and no counts, which what is missing would decide.
- **The cases** number the smaller of `sample_size` and `candidate_count`: the first of the
  candidates ascending by the hex of
  `SHA-256( u32be(len(utf8(seed))) || utf8(seed) || utf8(reference) )`, ties by reference. A side
  that leaves a deal off its list, when the other side lists it with its records, changes no
  candidate and so no deal's chance; it adds a finding. (A different list is a different
  commitment and may give a different seed, which no side can predict or try twice.) For an agreed
  deal each side holds records carrying both signatures; a deal whose records only one side still
  holds is a candidate only if that side lists it.
- **A verifier asks the witness** for everything registered under both subjects, never a list a
  party hands over, and checks each statement supplied against its entry hash. If any entry at or
  before a side's claimed commitment cannot be obtained, or a side's list is not supplied, the
  draw is `NOT_CHECKED`: never verified, and never read as not registered. A missing claimed
  statement or list names its side; an entry nobody claims is "an earlier entry under this
  subject is unexplained", and blames nobody.
- **A new attempt closes the old one.** To leave a subject that is not clean, both sides sign one
  move statement naming the attempt they leave, and it is registered under **both** of that
  attempt's subjects. It **counts** when both registrations exist and, at the `leaf_index` of the
  later one, at least one of the two subjects held no entry but the move, so no seed existed. Once
  it counts, the abandoned attempt has no draw: nothing registered under it, earlier or later, can
  produce one. A move registered under one subject only does not count. A manifest for attempt
  `k` above 1 rests on counting moves from each earlier attempt, and shows `attempt`.
- **`no_draw`**, with its reason: an attempt a counting move has closed, a missing commitment,
  commitments with different rules, no such Receipt, two different signatures seen for it, or no
  candidate (two empty lists among them). No other seed is chosen afterwards.
- **What it shows.** A page says the sample was drawn using the named witness, never that it is
  random or independent. The rule trusts that witness, which could sign twice and publish one, or
  publish nothing; two sides acting together choose their own lists; a side that wants no sample
  can refuse to commit, post an entry it never claims, or withhold its statement or list, and so
  gets no verified draw, never a chosen one. The witness must keep the Receipts and list them by
  subject for as long as the draw can be reviewed.

## 5. Human Rating — `human-rating/v1`

`epistemic_type: human_report` — asserted by a human, not machine-observed.

```
human-rating:
  record_version: "human-rating/v1"
  record_id: string
  epistemic_type: "human_report"
  rated_at: date-time
  blind: true                       # fixed const — a non-blind rating is not this schema
  rater_ref: principal_ref          # opaque; never a name in this schema
  case: citation                    # citation_purpose: rated_case
  label: string
  rater?:                           # absent by default; stated, never verified
    role: string
    qualification: string
    stated_by: rater | designator
```

`blind` is a `const true`, not a boolean a producer can set `false` — a rating that is not blind
uses a different record shape; it never sets this field to `false` to say so. `rater_ref` follows
the Evidence Layer's own `principal_ref` convention: an opaque identifier whose scheme is
host-defined. A rater's real-world identity binding is out of scope here, exactly as the owning
document states for `principal_ref` generally — this record never carries a display name, email, or
other directly identifying string.

`rater`, when present, carries the role and the qualification of the rater that `rater_ref` names
in the same record, for example `role: "airline support lead"` or `qualification: "EU AI Act
counsel"`. Both are non-empty strings; a producer that cannot give both omits `rater` entirely.
Both are statements: neither the producer, the store nor a reader verifies them. A reader that
shows them to a person MUST show them as stated, naming who stated them (as stated by the rater, or
as stated by the person who designated this rater), and MUST NOT show them as verified.
`stated_by` names who made the statement:

- `rater`: the rater is a person and states their own role and qualification;
- `designator`: the person who designated the rater states them. When the designated rater is not
  a person, `stated_by` MUST be `designator`: that person is the human who asserts this
  `human_report`.

`role` and `qualification` follow the rule above: never a name, email, licence or registration
number, or other directly identifying string. `rater` carries no identifier of the rater; `rater_ref`
stays the record's only reference to the rater. `rater` is optional and absent by default: a rating
without it is valid, and a reader treats its absence as no statement, never as a missing or failed
qualification. Every rating sealed before `rater` was added stays valid unchanged, so this member
is an additive amendment of `human-rating/v1`, not a new version.

Reader rollout. A reader that accepts exactly the members above without `rater` reads a rating
that carries `rater` as not matching the schema. A producer writes `rater` only after the readers
that read its ratings accept it.

## 6. Adjudication — `adjudication/v1`

`epistemic_type: adjudication` — a ruling on a matter that was disputed or required judgment.
Schemas capsule-emit-mesh's twin adjudication (`twin_adjudicator.py`: cites two halves,
`chain.relation: adjudicates`) and supplies the `Basis` shape `evaluation-report/v1`'s report-level
`judge_pin` reuses verbatim (§2).

```
adjudication:
  record_version: "adjudication/v1"
  record_id: string
  epistemic_type: "adjudication"
  adjudicated_at: date-time
  verdict: corroborated | inconclusive | contradicted
  contradicted_party?: string       # REQUIRED iff verdict == contradicted
  margin?: string                   # exact decimal string, never a float
  margin_tau?: string
  divergence_index?: string
  basis:
    model_id: string
    prompt_digest: digest-ref
    axes_digest?: digest-ref
    weights_digest?: digest-ref
    sampling: { <param>: int | string | bool, ... }   # never a float
  parties: [citation, ...]          # citation_purpose: adjudicated_party, 1-2 items
  referee?: citation                # citation_purpose: referee
```

`verdict: contradicted` is a fixed token; the *which party* half of mesh's own
`"contradicted:<owner_id>"` string is split out into `contradicted_party` rather than colon-encoded
inside what would otherwise need to be an open string this schema cannot close. `basis.sampling`
carries only `int`/`string`/`bool` values, mirroring an earlier internal harness's `JudgePin.sampling_params`
discipline: a judge pin's reproducible call shape must not drift from float serialization.

## 7. Adjudication Response — `adjudication-response/v1`

`epistemic_type: producer_claim` — each is the responder's own claim about an adjudication it read,
never itself a ruling. Unifies capsule-emit-mesh's `adjudication_delivery_receipt`, `ack`, and
`rebuttal` (`adjudication_delivery.py`, `twin_adjudicator.py`) as one schema with a `kind`
discriminator, rather than three parallel record shapes.

```
adjudication-response:
  record_version: "adjudication-response/v1"
  record_id: string
  epistemic_type: "producer_claim"
  responded_at: date-time
  kind: delivery_receipt | ack | rebuttal
  adjudication: citation            # citation_purpose: responds_to
  verdict?: corroborated | inconclusive | contradicted   # REQUIRED for ack/rebuttal, PROHIBITED for delivery_receipt
  basis?: string                    # REQUIRED non-empty for rebuttal, PROHIBITED otherwise
```

`kind: delivery_receipt` carries neither `verdict` nor `basis` — it is sealed unconditionally at
delivery time, before any ack or rebuttal decision exists. This is mesh's own distinction between
"delivered" and "authored" provenance, made structural rather than left to call-site discipline.
`kind: rebuttal`'s `basis` is prose, never a numeric or ordinal field — mesh's own rule (a rebuttal
must never carry an empty `basis`) is enforced by this schema's `minLength: 1` plus the
kind-conditional `required`, not only at the python call site that built it before.

## 8. Calibration Summary — `calibration-summary/v1`

`calibration-summary/v1`, including the constraints a verifier checks beyond its schema, is defined in
[agent-action-capsule `spec/evidence-result-v0.md` section 4.6](https://github.com/action-state-group/agent-action-capsule/blob/a5c3e7746fd055e3daed0d968190cb8908093b7e/spec/evidence-result-v0.md#46-records-a-claim-cites-closev1-calibration-summaryv1-and-x-evidence-links); this document does not define it. Its companion schema is
`schemas/judge/calibration-summary-v1.json`.

## 9. Field mapping — old families → this family

This table maps every field an earlier internal harness and capsule-emit-mesh's existing judge/adjudication
record builders carry today onto this family, so that harness's pin/drift port is mechanical.
Where two systems already agreed on a name (that harness's `EVENT_JUDGMENT = "judge_judgment"` and
its judge agent sealing under the same event name and
`judge_pin_digest` computation — the runtime convergence already happened before this document), this
table is the schema-level unification that convergence did not itself produce.

| Old field (source) | New field (this family) | Note |
|---|---|---|
| earlier harness `judge_judgment.detail.prompt_digest`, `.model_id` | `evaluation-report/v1 judge_pin.prompt_digest`, `.model_id` | same names; `prompt_digest` becomes a `digest-ref` object, was a bare digest string |
| earlier harness `judge_judgment.detail.label` | `evaluation-report/v1 cases[].verdict` | renamed and revocabularied: `label` was an open string; `verdict` is the closed set owned by the Evidence Contract (`met`/`not_met`/`not_evaluable`, and `out_of_scope` where the requirement allows it) |
| earlier harness `judge_judgment.detail.confidence_micros` | *(no counterpart)* | a confidence figure has no field in this family — the same "never a score above the fold" discipline `evidence-result-v0.md` §3 rules; `calibration-summary/v1` reports k-of-n counts, never a confidence value |
| earlier harness `judge_judgment.detail.evidence.turn_capsule_ids[]` | `evaluation-report/v1 cases[].acts[]` | renamed and typed: bare ids become `citation` objects (`citation_purpose: grounds`), by digest only — the identical `evidenceIds` → digest-ref rename `evidence-result-v0.md` §9 already made for its own family |
| earlier harness `judge_judgment.detail.judge_pin.judge_pin_digest` | *(no counterpart — recomputed, not carried)* | this family cites the judge pin's own fields directly; a reader who wants the digest computes it over the same canonicalization, same discipline as every other digest here |
| earlier harness `judge_judgment.detail.judge_pin.sampling_params` | `evaluation-report/v1 judge_pin.sampling` / `adjudication/v1 basis.sampling` | same name, same int/string/bool-only discipline |
| earlier harness `judge_judgment.detail.judge_pin.adjudication_sampling_rate_micros` | `sample-manifest/v1` (policy-level) | a sampling rate is a manifest-level policy fact, not a per-judgment field — moved out of the judgment record entirely |
| earlier harness `judge_judgment.detail.judge_pin.measured_agreement_rate_micros` | `calibration-summary/v1 clauses[].agreement {k, n}` | a stored micros-scaled rate becomes a k-of-n count pair — never a rate; computed at read time |
| earlier harness `judge_adjudication.detail.judgment_capsule_id` + `chain.relation: confirms` | folded into `evaluation-report/v1`'s single-party `Case` | the earlier harness's two-capsule pattern (judgment, then a separate confirming capsule) collapses to one record for the single-party case; the two-party case is `adjudication/v1` |
| earlier harness `judge_adjudication.detail.agrees_with_judge` (bool) | `evaluation-report/v1 cases[].verdict` (direct) | no separate agree/disagree field — a case's `verdict` IS the adjudicated outcome |
| earlier harness `JudgeCalibrationStats.{judgment,adjudicated,agreement,drift_check,drift}_count` | `calibration-summary/v1 clauses[].agreement{k,n}` / `.drift{k,n}` | same never-store-a-rate discipline, now per-clause rather than judge-pin-global, cited to a `judge_pin` by digest rather than an embedded `judge_pin_digest` string |
| mesh `adjudication.detail.half_a_capsule_id` / `half_b_capsule_id` | `adjudication/v1 parties[]` (`citation_purpose: adjudicated_party`) | unified into one order-independent array of `citation` |
| mesh `adjudication.detail.referee_capsule_id` / `referee_id` | `adjudication/v1 referee` | unified into one citation; a referee's model identity belongs in `basis.model_id`, not a second bare id |
| mesh `adjudication.detail.verdict` (`"corroborated"`\|`"inconclusive"`\|`"contradicted:<owner_id>"`) | `adjudication/v1 verdict` + `contradicted_party` | split: a fixed three-value enum plus a separate field for the dynamic owner id |
| mesh `adjudication.detail.margin` / `margin_tau` / `divergence_index` / `weights_digest` | `adjudication/v1` top-level `margin`/`margin_tau`/`divergence_index` (exact decimal strings) / `basis.weights_digest` | same values, relocated and typed |
| mesh `adjudication.detail.prefix_digest` / `twin_owner_distinct` / `schema` / `source` / `capture_method` / `status` / `references` / `tau` / `referee_logprobs_absent` | *(no counterpart)* | mesh-internal pipeline bookkeeping, out of scope for the wire shape this family defines; capsule-emit-mesh MAY continue to carry these in its own capsule detail alongside a `citation` into `adjudication/v1` — the same "profile MAY add further header fields" allowance the Evidence Layer itself states |
| mesh `adjudication_delivery_receipt.detail.adjudication_capsule_id` | `adjudication-response/v1 adjudication` (`kind: delivery_receipt`) | renamed, typed as `citation` |
| mesh `ack.detail.adjudication_capsule_id` / `verdict` | `adjudication-response/v1 adjudication` / `verdict` (`kind: ack`) | same fields, unified schema |
| mesh `rebuttal.detail.adjudication_capsule_id` / `verdict` / `basis` | `adjudication-response/v1 adjudication` / `verdict` / `basis` (`kind: rebuttal`) | same fields, unified schema; `basis`'s non-empty requirement is now structural (schema `minLength: 1` + kind-conditional `required`), not only a python call-site check |

**On "tau2 fixtures".** No judge-shaped tau2 fixture exists anywhere today
to validate against directly — the existing tau2 airline data holds raw
conversation transcripts and a separate `hand_labels.json` (`{sim_id, hand_label, predicted}`), not
`judge_judgment`-shaped records, in `engine/python/capsule_engine/examples/data/tau2_airline/`. `evaluation-report/v1`'s
positive fixture (`testdata/judge/evaluation-report/pos-example-org-evaluation-report.json`) is instead built
from content shaped like that conversation family, with `hand_label: true` rewritten onto
`verdict: "met"` — the one-line rewrite this family's schema requires — documented in
`testdata/judge/README.md`. Wiring the actual tau2 fixtures through this schema is
follow-up work for whichever task ports the earlier internal harness onto this family; it is not
schema-blocking.

## 10. Capsule record kinds this family reads

Some records this family's shapes read are ordinary Agent Action Capsules rather than judge record
shapes. They are defined by the Agent Action Capsule profile (`draft-mih-scitt-agent-action-capsule`,
`spec/REGISTRY.md`), not here: this section names them so a reader of a two-party Close (§3) or an
evidence bundle knows which Capsule to look for. Each kind is identified by its `references[]`
entry's `citation_purpose`, **never** by the `chain.relation` string, and none is a ninth record
shape of this family (no schema, no `record_version`).

| Kind | Identified by | Record | Read by |
|---|---|---|---|
| Counterparty-half custody record | a `references[]` entry with `citation_purpose: counterparty_half` (AAC `citation_purpose` registry, `REGISTRY.md` §11) | The producer's own Capsule, chained to its own head via `chain.relation: follows`, whose `references[]` entry cites the counterparty's already-sealed half by digest; the received half's bytes stay a held artifact, never an entry in this producer's chain | a two-sided (closed) exchange state, which reads this record as the committed fact that the counterparty's half is held; an evidence bundle carries it alongside the producer's own half |

A counterparty-half custody record produced by migrating previously received halves (rather than at
receipt time) is a backfilled Capsule: it carries `provenance_mode.mode = "backfilled"` as the AAC
profile already defines it (Provenance mode section; `REGISTRY.md` §12). This family does not
redefine that mode.

## 11. Open follow-ups

- **`x-evidence-links` carriage.** `draft-mih-agent-evidence-layer-01` needs a line on how links are
  carried on a record that does not use the draft's header (section 0a).
- **`capsule-registry` Home-2 registration.** The item header notes profile ids for this family are
  registered in `capsule-registry` Home-2. Filing it is follow-up work once these eight
  `record_version` strings are reviewed.
- **Earlier internal harness port.** §9's table is the mechanical map; the port itself
  (that harness emitting `evaluation-report/v1`/`adjudication/v1` instead of its own
  `judge_judgment`/`judge_adjudication` shapes) is a separate implementation task outside this repository.
