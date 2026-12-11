### Changed

- When a change reaches more than 100 `ts/` test files, `scripts/ci-local.sh` runs only those that changed, name a changed file or import one directly, and leaves the rest to CI's `ts` job (#1397).
