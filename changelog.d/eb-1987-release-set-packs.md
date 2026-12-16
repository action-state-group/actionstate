### Changed: the release set's packs entry names this repository (#1987)

- `release-set/release-set.json` is set 6 (committed, not cut): its `packs` entry reads `packs/catalog.json` from `action-state-group/evidencebook` instead of the archived `evidencebook-skills` repository, at the last `main` commit that carries the same catalog, so the 17 pack ids and digests are unchanged. `scripts/release_set_drift.py resolve --main` and the drift check now see a pack change made in this repository.
