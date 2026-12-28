### Changed

- Python: `capsule-evidencebook`, `actionstate-deal`, `capsule-engine` and the viewer's `evidence` extra take `capsule-evidence` 0.28.0, which needs `agent-action-capsule` 0.28 and `checkpointed-local-log` 0.23. The first two also need `capsule-evidence-store` 0.0.13. A log that has a checkpoint in the draft -04 form gets its next ones in that form too.
- Rust: `actionstate-deal` and `evidencebook` take `capsule-evidence-store` 0.0.8 and `capsule-evidence-artifact` 0.0.10. A program that passes types of these to them needs the same versions. A request with an empty `profile` is refused as before, and the refusal no longer says that the request names none, as Go's does not.
