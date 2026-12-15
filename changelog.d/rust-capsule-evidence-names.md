<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Changed

- The store dependency is `capsule-evidence-store` (renamed from `capsule-emit-store`), with `capsule-evidence-artifact`, agent-action-capsule 0.17 and checkpointed-local-log 0.8, all pinned at capsule-evidence `6475700`. The crate's re-exports keep their paths; the store's `Responder` gains a `card_derivation` field (evidencebook#1624).
