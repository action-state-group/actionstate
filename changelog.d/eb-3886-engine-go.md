<!-- changelog: engine/go/CHANGELOG.md -->
### Changed (capsule-engine, Go): it says which program it is, and where a Python command is

The Go program keeps the name `capsule-engine`; the Python one is now `capsule-engine-py`. `--version` prints `capsule-engine <version> (Go)`. Asked for `init`, `constraints`, `tenant`, `telemetry`, `packs`, `verify`, `bundle`, `referee`, `guard dry-run` or `guard enforce`, which only the Python program has, it names `capsule-engine-py` (exit 2, as before). ([#3886](https://github.com/action-state-group/actionstate/issues/3886))
