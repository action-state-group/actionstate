### Fixed: the release set check no longer times out reading a Go module's source ([#3417](https://github.com/action-state-group/actionstate/issues/3417))

`scripts/release_set_drift.py` gave every module version it asked about a new, empty Go module cache, so each one cloned the whole repository again. One run now shares one cache, empty when it starts and removed when it ends.
