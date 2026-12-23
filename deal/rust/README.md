# actionstate-deal

The x-deal-v0 and x-deal-v1 deal record profiles over the
[`capsule-evidence-store`](https://crates.io/crates/capsule-evidence-store) crate, byte for byte
with the Go packages `dealprofile` and `dealprofile/xdealv1` and the Python
distribution `actionstate-deal`. The normative texts are
`dealprofile/x-deal-v0/PROFILE.md` and `dealprofile/x-deal-v1/PROFILE.md` in
the repository; their schemas are vendored here byte for byte.

It is its own crate so the store crate carries no deal profile,
its schemas or its dependencies (evidencebook#1282). It holds no deal logic
and seals nothing: it returns bytes and plain Capsule members, and the
producer seals them with its own sealer and key. The feature `shelf` adds the
x-deal-v1 holder over the store's shelf, which does seal: in the holder's
own deal books, the statements naming an adjudicator's rulings that the
profile requires of a receiving library, when called (`v1::name_rulings`,
`v1::name_all_rulings`), and on its own when a receive with the v1 receive
profile admits a record and before each stamp of a shelf whose status is
`v1::DealStatus`.

The first publish is by a crates.io owner (evidencebook#1628). It also holds `row_status`, the term row status rule (Go's `rowstatus`),
which the `evidencebook` crate carried until evidencebook#2061.

```rust
use actionstate_deal as deal;
```

## License

Apache-2.0, except the public suffix lookup, which the crate takes from
golang.org/x/net v0.65.0:

- `src/publicsuffix.rs` (a port of `publicsuffix/list.go`) is under the Go
  authors' BSD-3-Clause license, `vendor/x-net-publicsuffix/LICENSE`.
- The tables in `vendor/x-net-publicsuffix/` (`text`, `nodes`, `children`) are
  x/net's build of the Public Suffix List, which is under MPL-2.0. The list's
  header reads:

  > This Source Code Form is subject to the terms of the Mozilla Public
  > License, v. 2.0. If a copy of the MPL was not distributed with this
  > file, You can obtain one at https://mozilla.org/MPL/2.0/.

  Its source, at the revision the tables were built from:
  https://github.com/publicsuffix/list/blob/d6c92f1bbb7433e5db7b8405c25d4035fb8ff376/public_suffix_list.dat
