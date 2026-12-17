# evidencebook (Rust)

Evidence semantics over an embedded Checkpointed Local Log. The store is the
crate `capsule-evidence-store` in
[capsule-evidence](https://github.com/action-state-group/capsule-evidence/tree/main/rust/capsule-emit-store),
which this crate re-exports under the same paths: records, epistemic types,
typed links, retention states, disclosure records, the index classes, request
answers, reconcile/close and, with the feature `shelf`, the shelf. Its README
describes them, and store changes are made there. This crate adds
`row_status`.

**Deprecated.** The last release of this crate (0.0.27) only points users to the
crates that replace it: depend on
[`capsule-evidence-store`](https://crates.io/crates/capsule-evidence-store) for
the store and shelf, and on
[`capsule-evidence`](https://crates.io/crates/capsule-evidence) for sealing,
signing and the local ledger. The only item left here is `row_status`; it has
no replacement crate yet and is not developed further. This crate gets no more
releases.

The crate carries no deployment vocabulary. Record kinds, correlation key
names and content comparators come from the calling profile.
`scripts/check-vocabulary.sh` enforces this in CI.

## Shared with the other implementations

`../interop` (the workspace member `evidencebook-interop`, not published) runs
the store through this crate against the Go book: the Personal-Agent History
run, the interop-profile vectors, the scripted shelf of `testdata/shelf` and
the other differential checks. CI runs them.

## Changes

See [CHANGELOG.md](CHANGELOG.md).

## Test

```
cargo test --all-features
./scripts/check-vocabulary.sh
```
