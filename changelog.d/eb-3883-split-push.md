<!-- changelog: deal/python/CHANGELOG.md -->
### Added (actionstate-deal): `v1.split_push` reads the file the other side sends with a stamp proof

The file `capsulectl deal agree --out` writes holds a record and its stamp proof. `split_push` gives the two parts, by the rule of `deal receive`, for `Shelf.receive(push.record, push.stamp_proof)`. `verify_book` and `Shelf.receive` given the whole file still refuse, and now say to split it. ([#3883](https://github.com/action-state-group/actionstate/issues/3883))
