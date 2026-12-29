<!-- changelog: engine/python/CHANGELOG.md -->
### Changed (capsule-engine, Python): the command is `capsule-engine-py`

The Go program keeps the name `capsule-engine`. The Python package installs `capsule-engine-py`, with the same commands, and `capsule-engine` still works and says on stderr that it will go: it is removed no sooner than **actionstate 0.54.0**. `--version` now prints `capsule-engine-py <version> (Python)`. Asked for `admission`, `pack`, `outcomes`, `negotiation` or `guard check`, which only the Go program has, it says where that is. ([#3886](https://github.com/action-state-group/actionstate/issues/3886))

This repository's own CI, scripts and help texts use `capsule-engine-py`, and the pack compiler reads a loader's refusal also when the old name's notice comes before it.
