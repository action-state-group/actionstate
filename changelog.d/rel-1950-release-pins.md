### Changed (capsulectl): require the released capsule-evidence core v0.1.18 and go v0.8.1, agent-action-capsule go v0.31.0 and checkpointed-local-log go v0.9.0

`capsulectl/go.mod` requires `capsule-evidence/capsulectl` v0.1.18 (the core this capsulectl release carries), `capsule-evidence/go` v0.8.1, `agent-action-capsule/go` v0.31.0 (alg -19 receipts) and `checkpointed-local-log/go` v0.9.0, and `capsule-cli` at the commit of its v0.1.17 release. The launchers' handshake `core_version` is therefore v0.1.18. ([#1950](https://github.com/action-state-group/evidencebook/issues/1950))
