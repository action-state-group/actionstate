# actionstate-deal

The x-deal-v0 and x-deal-v1 deal record profiles over the
[`evidencebook`](https://crates.io/crates/evidencebook) crate, byte for byte
with the Go packages `dealprofile` and `dealprofile/xdealv1` and the Python
distribution `actionstate-deal`. The normative texts are
`dealprofile/x-deal-v0/PROFILE.md` and `dealprofile/x-deal-v1/PROFILE.md` in
the repository; their schemas are vendored here byte for byte.

It is its own crate so the core `evidencebook` crate carries no deal profile,
its schemas or its dependencies (evidencebook#1282). It holds no deal logic
and seals nothing: it returns bytes and plain Capsule members, and the
producer seals them with its own sealer and key. The feature `shelf` adds the
x-deal-v1 holder over the core crate's shelf, which does seal: in the holder's
own deal books, the statements naming an adjudicator's rulings that the
profile requires of a receiving library, when called (`v1::name_rulings`,
`v1::name_all_rulings`), and on its own when a receive with the v1 receive
profile admits a record and before each stamp of a shelf whose status is
`v1::DealStatus`.

The crate is not published yet (`publish = false`): docs/design/module-paths.md
renames its library to `actionstate_deal` and replaces its `evidencebook`
dependency with the capsule-evidence crate first. It also holds `row_status`, the term row status rule (Go's `rowstatus`),
which the `evidencebook` crate carried until evidencebook#2061.

```rust
use evidencebook_deal as deal;
```
