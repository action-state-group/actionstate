<!-- changelog: deal/python/CHANGELOG.md -->
- A record that declares `digest_alg` SHA-384 with a SHA-256 id and signature is now refused: the package needs `agent-action-capsule` 0.29, `capsule-evidence` 0.30 and `capsule-evidence-store` 0.0.15, or later. This closes, for this package, the SHA-384 point in the actionstate 0.51.0 notes; the Rust crate follows in actionstate#4102 (#4092).
