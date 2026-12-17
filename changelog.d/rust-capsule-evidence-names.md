<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Changed

- The store dependency is `capsule-evidence-store` (renamed from `capsule-emit-store`) and the shelf's artifact store is `capsule-evidence-artifact` (from `capsule-emit-artifact`; import `capsule_evidence_artifact`), published as `capsule-evidence-store` 0.0.2 and `capsule-evidence-artifact` 0.0.6 on crates.io. A shelf caller takes the artifact store from `capsule-evidence-artifact` 0.0.6. The crate's re-exports keep their paths. agent-action-capsule moves to 0.17 and checkpointed-local-log to 0.8 (evidencebook#1624).
- A responder whose `history_segments` is `peers` now answers only a counterparty of the book and only for records that name the requester as their counterparty, as the Go store has read it (evidencebook#1532); before, an authenticated non-counterparty could read those records.
- A Bundle's checkpoint that earlier checkpointed-local-log releases signed in a non-deterministic CBOR order, or in a longer header encoding, is refused by checkpointed-local-log 0.8 and reads `checkpoint_signature_malformed`: its signature holds, this is the encoding, not tampering. See agent-action-capsule 0.17.0's changelog for the other verdict changes.
- The store's `Responder` has a new field `card_derivation`, which the crate's own responders set to `None`.
