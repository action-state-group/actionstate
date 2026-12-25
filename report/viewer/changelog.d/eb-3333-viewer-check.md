### Changed

- The local check no longer runs every `ts/` and root `js` test when `ts/package.json` and `ts/package-lock.json` differ only in the package's own version, as a release makes them. The `ts/` tests that name those files still run, and CI runs the whole suites as before ([actionstate#3333](https://github.com/action-state-group/actionstate/issues/3333)).
