# Changelog

## Unreleased

### Added: the countersign package moves here from capsule-anchor (#1885)

- `actionstate-countersign` (import `actionstate_countersign`) in `python/countersign/`, mounted on capsule-anchor through its `capsule_anchor.extensions` hook. The engine copy imports it instead of `capsule_anchor.countersign` (#1884), and the engine and ARD demo CI installs add it.
