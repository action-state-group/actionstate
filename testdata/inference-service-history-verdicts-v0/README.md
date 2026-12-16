# Inference-Service History v0: verdict counts vectors

These vectors exercise the optional `verdict_counts` member of
`spec/inference-service-history-profile-v0.md` (§4.3, §5.3, with the period rules of §6) on the
Standard History of `vectors/inference-service-history-v0/`: the same node stream, card and period
policy (floor 5, complementary suppression), with a third member counting the referee verdicts the
node holds about itself.

## The member (a format fixed for these vectors, SH-12)

`{"check": "referee_verdict", "signed_by": "checker", "policy": <policy digest>, "periods": [...]}`.
Each period (the same closed periods as `period_counts`) lists, for each result in the order
`corroborated`, `contradicted`, `inconclusive`, `not_comparable`, one cell per model hash in hash
order and then the result's total, `{"dimension": {"model_hash": ..., "result": ...}}` or
`{"dimension": {"result": ...}}`, in the unit `referee_verdicts`, labelled `self_reported`. Each
result is a table of its own, with the floor and complementary suppression of §6.2; no total across
results is listed (§5.1). Whether the node or the other party asked the referee is not in the
artifact.

A shape other than this one is another format, not a violation of the profile: `artifact_form` failing
here means this set's fixed format, which §4.3 leaves to the host (SH-12; the shape is listed in §9). §5.3's rules that the result being counted is signed by the checker, that a count is of one kind of check and that the four results stay separate counts have no History property in §8.3, so three cases (`mutant-verdict-counts-signed-by-the-node`, `mutant-verdict-counts-of-another-check`, `mutant-verdict-results-added-together`) pin them through the shape only (SH-16). Two choices are this format's, not the profile's: the cells are keyed by the model
identity hash a verdict states (a claim of the provider, declared in `claims`), and a count of who asked the referee,
the node or the other party, is not in the artifact; a split by asker would be a new shape, not an extension of this one.

## Cases

One positive (`verdict-counts-held`: all four results; a cell under the floor and its total withheld;
a withheld model beside a published total with another cell withheld with it) and fourteen negatives,
each failing one History property (`artifact_form` failures report no property after it, §8.3): a published value under the floor, a missing complementary
suppression, a result's table dropped, another unit, a label stronger than the evidence, a count
signed by the node or of another kind of check, a withheld cell that states a value or an unknown reason, the results added together, models out of order,
another period policy, a period left out, and a member the artifact does not declare.

## Receipt audit counts (`receipt-audit-vectors.json`, `inference-service-history/4`)

A second file of this directory exercises the optional member `receipt_audit_counts` of
`spec/inference-service-history-profile-v0.md` §5.4, which `inference-service-history/4` adds beside
`verdict_counts`. `vectors.json` above is unchanged (its SHA-256 is pinned by the test), and so is every
definition digest in it: a definition that carries only `verdict_counts` keeps its digest.

The member (a format fixed for these vectors, SH-12): `{"check": "receipt_audit", "signed_by":
"requesting_node", "policy": <policy digest>, "periods": [...]}`. Each period lists two cells, `passed` then
`failed`, `{"dimension": {"result": ...}}` in the unit `receipt_audits`, labelled `self_reported`; each result is
a table of one cell, so the floor of §6.2 item 1 is the only suppression that acts. The two kinds of check are
two members and are never added to each other (§5.3, §5.4).

Two kinds of case, 36 in all:

- **Counting** (18, `kind: counting`): the audit records a node's log holds, `{attempt, exchange, signer, trusted,
  result, committed_at, sealed_at?}`, and the counts per closed period that §5.4 gives. They cover what a History alone cannot show
  (SH-17): each attempt counts once, by its first `passed` or `failed` record, in the period the node's log
  committed it (a record sealed before a boundary and committed after it counts after it); an `unverified`
  record never counts, and one before a result does not stop the result counting; a later record of a counted
  attempt, repeating or contradicting it, does not count; the same attempt identifier on another exchange is
  another attempt; two attempts of one exchange are two attempts; and an audit signed by a party other than the one that made the request (the audited node itself included), signed under a key the policy does not accept, stating no attempt or no exchange, or whose status is not `passed` or `failed` (`unverified`, `not_drawn`, `not_audited`) never counts, and does not stop a later record that does.
- **History** (18, `kind: history`): Standard Histories under `/4`, one with audit counts alone, one with the referee counts alone (the member is unchanged by `/4`), one with both
  member kinds, and fifteen negatives, each failing one History property: a cell under the floor, a withheld cell
  stating a value, a count signed by the node or by a referee's `checker`, one naming the referee check or a kind
  outside the closed list, a cell in `referee_verdicts`, a label stronger than the evidence, an `unverified` cell,
  the two results added together or a referee cell inside the audit counts, the results out of order, another
  period policy, a period left out and a member the artifact does not declare. As for the referee set, `artifact_form`
  failing here is relative to this shape (SH-12, SH-16).

`python/tests/test_inference_service_history_verdicts_v0_vectors.py` recounts every counting case and evaluates every
History from its inputs alone. The generator needs agent-action-capsule's `generate_interop_profile_v0_vectors`
on its path, like the other Inference-Service History sets.

## Not covered

- That a published total equals its published cells (the checkers refuse a mismatch; the profile text does not fix the property it fails, so no case states it).
- The rule for two or more models withheld under the floor beside a published total (SH-8 stays open). The Rust
  library withholds the total there only when every withheld model is under the floor and the rest
  of the total is nothing, one each or the most a withheld cell can hold; these cases do not state it.
- Delivery of a verdict to a node, and the ask by digest that checks omission (SH-15): the host's.
- The envelope, the card and the other History properties: `vectors/inference-service-history-v0/`.
- Go, the capsule-engine admission evaluator and the Python library do not read this member yet.

## Derivation

`python/scripts/generate_inference_service_history_verdicts_v0_vectors.py` writes every file except
this README, on the generator of the base set. It states every expected status by hand from the
profile text. `python/tests/test_inference_service_history_verdicts_v0_vectors.py` evaluates every
case from its inputs alone with its own code, requires the result to equal the case's `expected`
block, and regenerates the directory byte for byte. The Rust test
`rust/agent-action-capsule/tests/inference_history_verdicts_vectors.rs` checks every case with
`agent_action_capsule::inference_history`.
