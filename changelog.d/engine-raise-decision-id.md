<!-- changelog: engine/go/CHANGELOG.md -->
- Raised to agent-action-capsule v0.39.0, capsule-evidence v0.19.0 and checkpointed-local-log v0.18.0. The referee now refuses some input it accepted before. A half or a Result capsule is refused when:
  - its `decision_id` is not a string (#3892);
  - it carries a `digest_alg` member at all, `SHA-256` included: omit it, and the record is verified as SHA-256 (#3517);
  - the digest of an `agent-action-capsule` or `agent-action-capsule-reanchor` reference, `source_ref` included, under `SHA-256` or `SHA-384` is not of the stated algorithm's length;
  - a provenance time is not RFC 3339 (`source_asserted_at` may still omit the time zone), or a backfilled record claims a time rung its reference does not support;
  - its verdict is `errored` with a planned or confirmed effect.
  A Result document is also refused when it asserts a reconcile sufficiency its tallies do not give.
