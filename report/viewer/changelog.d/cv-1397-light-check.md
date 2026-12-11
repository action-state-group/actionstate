### Changed

- When `vitest related` would run more than 100 `ts/` test files, `scripts/ci-local.sh` runs only those that changed, name a changed file or import one directly, and leaves the rest to CI's `ts` job (#1397). A dependency or config change still runs them all.
