- The released `capsule-engine` carries the fixed airline fare-rule check: a basic-economy cabin-only change is no
  longer "not met". The check runs in that command, not in the launchers, so update `capsule-engine` to get it
  (#3059).
- The released Go modules use one version of `capsule-evidence/go` and `agent-action-capsule/go`, and capsulectl
  v0.1.26.
- `capsulectl-judge` takes `golang.org/x/net` 0.65.0, which fixes two vulnerabilities it could reach, GO-2026-7051
  and GO-2026-6860 (#3072).
