### Fixed: capsulectl install and release-build steps found by the release hand run

- `capsulectl/README.md` install steps now say to run `capsulectl actionstate presentation install` after installing `capsulectl-actionstate`, which writes the page module's folder no archive carries (without it `capsulectl plugin ls` refuses the module), and explain that the first History card needs `deal standard-history declare --holder-kind` and a wait for the next checkpoint plus `deal tick`.
- `capsulectl/scripts/release-build.sh` refuses a VERSION that cannot name the release assets (such as the tag form `capsulectl/v0.1.18`, which has a slash) at the start, with the version to pass, instead of failing after the launchers are built.

### Changed: the capsulectl release notes say what is new since the last release

- The notes text of the capsulectl release carries a paragraph "New since v0.1.17" (the capsule-viewer v0.43.0 pages, the History card page opening standard_history/6 cards, "Dispute a term" on receipts, a deal report that names a second agreement of the other side, a deal report produced when the offer's terms pack name cannot be read, and the core and capsule-cli versions for someone coming from v0.1.16). `capsulectl/RELEASING.md` has a step to replace it on each release.
