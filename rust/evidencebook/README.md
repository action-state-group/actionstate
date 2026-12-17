# evidencebook (Rust)

Evidence semantics over an embedded Checkpointed Local Log. The store is the
crate `capsule-evidence-store` in
[capsule-evidence](https://github.com/action-state-group/capsule-evidence/tree/main/rust/capsule-emit-store),
which this crate re-exports under the same paths: records, epistemic types,
typed links, retention states, disclosure records, the index classes, request
answers, reconcile/close and, with the feature `shelf`, the shelf. Its README
describes them, and store changes are made there.

**Deprecated.** This Rust crate is deprecated and gets no new features. The rest
of the EvidenceBook project is not affected. The crate still re-exports the
store, so existing code can keep using it; for new code, use
[`capsule-evidence-store`](https://crates.io/crates/capsule-evidence-store) for
the store and shelf, and
[`capsule-evidence`](https://crates.io/crates/capsule-evidence) for sealing,
signing and the local ledger. `row_status` moved to the crate `evidencebook-deal`
(`evidencebook_deal::row_status`) and is no longer in this crate. Upgrading from 0.0.26 also drops items listed in
[CHANGELOG.md](CHANGELOG.md), so read it first.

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
