<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Changed

- The Rust crates read checkpoints in the current Checkpointed Local Log form as well as
  draft -01 ([capsule-evidence#1356](https://github.com/action-state-group/capsule-evidence/issues/1356)):
  `actionstate-deal` and `evidencebook` move to `checkpointed-local-log` 0.13.0,
  `capsule-evidence-store` 0.0.6, `capsule-evidence-artifact` 0.0.8, `agent-action-capsule`
  0.22.0 and `evidence-request` 0.12.0. `ShelfConfig` gains `trusted_checkpoint_keys`
  (empty keeps the shelf's own checkpoint key only).
