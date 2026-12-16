### Changed

- The `evidence` and `dev` extras require `capsule-evidence==0.23.0`, the renamed `capsule-emit`, and the evidence report and ledger pages import `capsule_evidence` (#1574). The `dev` extra no longer pins a git revision of the old repository.
- `examples/receipt/build_bilateral_fixtures.sh` builds its settled-path helper as its own Go module against `github.com/action-state-group/capsule-evidence/go` v0.8.0, because capsule-cli 7a6b1014's `go.mod` still pins the old module (#1574).
