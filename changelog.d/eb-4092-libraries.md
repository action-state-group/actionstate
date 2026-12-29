<!-- changelog: engine/python/CHANGELOG.md -->
### Fixed (capsule-engine, Python): a record that declares SHA-384 is refused

A record that declares `digest_alg` SHA-384 with a SHA-256 id and signature was accepted; it is now refused. `capsule-engine` needs `agent-action-capsule` 0.29 or later and `capsule-evidence` 0.30 or later, which refuse it. This closes, for this package, the SHA-384 point in the actionstate 0.51.0 notes. ([#4092](https://github.com/action-state-group/actionstate/issues/4092))

`agent-action-capsule` 0.30 builds a constraint only with a snake_case, URI or dotted method name. The plan containment check now writes `plan_containment_pure` (records sealed before keep `plan_containment/pure` and still verify), and a fold id without a dot, such as `spend/1.0.0`, is written as `fold:spend/1.0.0`.
