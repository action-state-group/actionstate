<!-- changelog: python/countersign/CHANGELOG.md -->
### Added: the countersign package moves here from capsule-anchor (#1885)

- `capsule-countersign` (import `capsule_countersign`) in `python/countersign/`, mounted on capsule-anchor through its `capsule_anchor.extensions` hook. The engine copy, the ARD demo's countersigner and the engine and ARD CI installs use it instead of `capsule_anchor.countersign` (#1884).
