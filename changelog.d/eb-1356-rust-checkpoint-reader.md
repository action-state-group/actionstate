<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Changed (breaking)

- The Rust crates verify signed checkpoints in the current Checkpointed Local Log claims form
  as well as draft -01
  ([capsule-evidence#1356](https://github.com/action-state-group/capsule-evidence/issues/1356)):
  `actionstate-deal` and `evidencebook` move to `checkpointed-local-log` 0.14.1,
  `capsule-evidence-store` 0.0.7, `capsule-evidence-artifact` 0.0.9, `agent-action-capsule`
  0.23.0 and `evidence-request` 0.13.0, which speak only `evidence-interop/3`
  ([capsule-evidence#1167](https://github.com/action-state-group/capsule-evidence/issues/1167)).
  A `history_card/2` is accepted with checkpoints in the current form only; one with draft -01
  checkpoints is refused as `checkpoint_invalid`.
- `evidencebook` re-exports the store, so its breaks are this crate's: the `history_card/1` and
  `standard_history/1` staple builders are gone (staple with `staple_history_card_2`),
  `ShelfConfig` gains `trusted_checkpoint_keys` and `Coverage` gains `checkpoint_keys`,
  `Signer::sign` returns `Vec<u8>`, `AskError` and `OutcomeSeal` are non-exhaustive, and a shelf
  keeps each of two checkpoints of one root and size. See the store's changelog, 0.0.5 to 0.0.7.
