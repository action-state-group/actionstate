### Changed: the `inference-service-history-v3` vectors run in Go and Rust

- The Go `inferencehistory` vector test runs `testdata/inference-service-history-v3` (19 cases) beside the earlier sets, reading `witness_receipts` into `Exchange.WitnessReceipts` and comparing `witness_named` and `no_receipt` from `inference-service-history/3`; the Rust `evidencebook-deal` tests run its 15 Standard-level History cases, the pair and the refusal. The root module moves to agent-action-capsule `go` v0.31.0 and `evidencebook-deal` to `agent-action-capsule` 0.20.0, which carry the `/3` profile (#1895).
