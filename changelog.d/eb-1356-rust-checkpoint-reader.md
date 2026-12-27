<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Changed (breaking)

- The Rust crates verify signed checkpoints in the current Checkpointed Local Log claims form
  as well as draft -01
  ([capsule-evidence#1356](https://github.com/action-state-group/capsule-evidence/issues/1356)):
  `actionstate-deal` and `evidencebook` move to `checkpointed-local-log` 0.13.0,
  `capsule-evidence-store` 0.0.6, `capsule-evidence-artifact` 0.0.8, `agent-action-capsule`
  0.22.0 and `evidence-request` 0.12.0. Newer releases speak only `evidence-interop/3`, so they
  are left for that move. A `history_card/2` still carries draft -01 checkpoints only.
- `evidencebook` re-exports the store, so its breaks are this crate's: the `history_card/1` and
  `standard_history/1` staple builders are gone (staple with `staple_history_card_2`),
  `ShelfConfig` gains `trusted_checkpoint_keys` and `Coverage` gains `checkpoint_keys`,
  `Signer::sign` returns `Vec<u8>`, `AskError` and `OutcomeSeal` are non-exhaustive, and a shelf
  keeps each of two checkpoints of one root and size. See the store's changelog, 0.0.5 and 0.0.6.
