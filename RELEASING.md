<!-- SPDX-License-Identifier: Apache-2.0 -->
# Releasing

This repository releases five packages: the Go module at the repository
root, the Rust crate in `rust/evidencebook/`, the Python package `capsule-evidencebook` in `python/`, the report builder, the nested
Go module `report/go/`, and the launchers capsulectl-book and capsulectl-deal, which `capsulectl/` releases from its nested Go module and the modules `report/go/` and `deal/go/` (evidencebook#1293). They are versioned and tagged independently.

| Package | Manifest | Changelog | Tag | Released by |
|---|---|---|---|---|
| Go module `github.com/action-state-group/evidencebook` | `CHANGELOG.md` heading | `CHANGELOG.md` | `v<version>` | an admin pushing the tag |
| Python package `capsule-evidencebook` (import `evidencebook`) | `python/pyproject.toml` | `python/CHANGELOG.md` | `python/v<version>` | `publish-python.yml`, environment `pypi` (tag rule `python/v*`) |
| crate `evidencebook` | `rust/evidencebook/Cargo.toml` and `rust/Cargo.lock` | `rust/evidencebook/CHANGELOG.md` | `crates/evidencebook-v<version>` | `publish-rust.yml`, environment `crates-io` (tag rule `crates/*-v*`) |
| Go module `github.com/action-state-group/evidencebook/report/go` | the tag | `CHANGELOG.md` | `report/go/v<version>`, not cut until evidencebook#1294 settles the module paths | a maintainer pushing the tag; Go needs nothing else |
| Go module `github.com/action-state-group/evidencebook/capsulectl` (capsulectl-book and capsulectl-deal, built from `report/go` and `deal/go` at the same commit) | the tag | `CHANGELOG.md` | `capsulectl/v<version>` | a maintainer pushing the tag; `release.yml`, environments `capsulectl-release` and `capsulectl-release-candidate`. See [capsulectl/RELEASING.md](capsulectl/RELEASING.md) |

The crate releases the same way as the packages of capsule-emit,
agent-action-capsule and checkpointed-local-log: a release is a merged version
bump. It is listed in [`.github/releases.json`](.github/releases.json), which
[`.github/release.py`](.github/release.py) reads. The `crates/` prefix is only
on the Git tag; the crates.io version stays plain (`0.0.6`).

The release set, one manifest of the versions that belong together, is described in [docs/RELEASE-SET.md](docs/RELEASE-SET.md); its tag `release-set/vN` starts no workflow.

## Cutting a crate release

1. **Prepare.** Run [Release · Prepare](https://github.com/action-state-group/evidencebook/actions/workflows/prepare-release.yml)
   on `main`, choosing `crates/evidencebook` and `patch`, `minor` or `major`.
   It raises the version in `Cargo.toml` and `Cargo.lock`, commits the bump
   with a sign-off, and pushes `release/crates-evidencebook-v<version>`.
2. **Review.** Open the pull request from the link in the run summary. Open it
   yourself: a pull request opened by the workflow would not start CI. Move
   the crate CHANGELOG's Unreleased entries under the new version on the same
   branch, after `python3 .github/changelog_fragments.py fold` has folded the
   pending `changelog.d/` fragments into it.
3. **Merge.** [Release · Tag](https://github.com/action-state-group/evidencebook/actions/workflows/tag-release.yml)
   runs on the merge. If the crate's version changed, it creates the tag and
   GitHub Release on the merge commit and dispatches `publish-rust.yml` on
   that tag.
4. **Publish.** `publish-rust.yml` checks that the tag names this crate at its
   `Cargo.toml` version, that the commit is on `main` and that crates.io does
   not have the version yet, then uploads through OIDC trusted publishing from
   the `crates-io` environment. Confirm the run and the new version on
   crates.io.

Bumping the crate version by hand in any pull request releases it the same way
when it merges.

If a publish fails after the tag exists:

- **A transient or configuration failure** (crates.io outage, trusted
  publisher or environment settings): fix it and re-run the failed publisher
  run. If crates.io already accepted the version, the re-run stops there: the
  version is released.
- **A defect in the code or the workflow:** a re-run uses the tagged commit
  again, so a fix merged to `main` does not reach it. Release the fix as a new
  version.
- **Release · Tag failed before dispatching** (no publisher run exists): re-run
  the Release · Tag run. It accepts a tag and GitHub Release it already
  created on the same commit and dispatches the publisher again.
- **Release · Tag dispatched one package but not another** (it ends red with
  `could not dispatch`): do not re-run it, since a package that already
  published would fail its own guard. Dispatch the missed workflow by hand on
  its tag, for example `gh workflow run publish-python.yml --ref refs/tags/python/v<version>`.

## Cutting a Python release

Same flow as the crate: a release is a merged version bump, and
`publish-python.yml` uploads `python/` to PyPI through OIDC trusted publishing
from the `pypi` environment.

1. **Prepare.** Run Release · Prepare on `main`, choosing `python` and a bump.
   It refuses the unreleased `0.1.0.dev0`: the first release, `0.1.0`, is set
   by a pull request that edits the version by hand, which releases the same
   way when it merges.
2. **Review.** Run `python3 .github/changelog_fragments.py fold`, and move
   `python/CHANGELOG.md`'s Unreleased entries under the new version. Build
   with `python -m build python` and install the wheel in a clean venv outside
   the repository before merging: PyPI refuses a direct reference
   (`name @ git+...`) in `dependencies`, so every dependency of `capsule-evidencebook`
   must be a PyPI release.
   `deal/python` pins the core package exactly (`==`), so the same pull request
   moves that pin.
3. **Merge.** Release · Tag creates `python/v<version>` and dispatches
   `publish-python.yml`, which runs `release.py check python`, builds and uploads.
4. **Confirm.** `pip install capsule-evidencebook==<version>` in a clean venv,
   then `python -c "import evidencebook"`.

PyPI holds a version forever: a bad release is fixed by a new version. Re-running a failed publish completes a partial upload: files PyPI already holds are skipped.

## Go

The module is `github.com/action-state-group/evidencebook`, at the repository
root, so its tags are bare `v<version>` (not `go/v<version>`). Go has no
manifest version and no publisher workflow; a Go release is the pushed tag
itself.

1. Merge a `chore(release): v<version>` pull request that moves the
   CHANGELOG's Unreleased entries under `## v<version> (<date>)`. In that
   branch, first run `python3 .github/changelog_fragments.py fold`: it appends
   every pending `changelog.d/` fragment to its changelog's Unreleased section
   and deletes the fragments.
2. An admin pushes `v<version>` on that merge commit. Only an admin pushes
   `v*` tags, and no workflow creates them.

The version is fetchable through the Go module proxy as soon as the tag
exists, so a bad release can only be withdrawn with a `retract` directive in a
later version. CI on `main` covers the module's tests.

## Safeguards

- **Guard.** `release.py check` refuses a tag from another package, a version
  that differs from the manifest, and a commit that is not on `main`.
  `publish-rust.yml` additionally checks the crate list, the `Cargo.toml`
  version, crates.io availability and crate metadata.
- **Environments.** `crates-io` accepts deployments only from `crates/*-v*`
  tags, so a job started from a branch or another tag cannot upload. The
  `pypi` environment must be created, with deployments limited to `python/v*`
  tags, before the first Python release: a first run would otherwise create it
  with no protection rule. Create it separately from PyPI's pending publisher.
- **Tags.** No ruleset protects `v*` or `crates/*` tags in this repository,
  so "only an admin pushes `v*` tags" and never moving or deleting a release
  tag are rules contributors follow, not settings GitHub enforces.
  capsule-emit enforces both with its `release tags` and `go release tags`
  rulesets. `capsulectl/v*` tags get two rulesets of their own once an admin
  runs `capsulectl/scripts/release-settings.sh --apply`: only maintainers
  create one, and nobody moves or deletes one.
- **Immutable releases.** The same script turns on immutable releases for the
  whole repository: once published, a release's assets, the crate's
  releases' included, cannot be replaced or removed.

## Registry configuration

crates.io's trusted publisher for `evidencebook` names this repository,
`publish-rust.yml` and the `crates-io` environment. Renaming the workflow
breaks publishing until crates.io is updated first. No registry token is
stored in this repository. Tags `crates/evidencebook-v0.0.4` to `-v0.0.6` were
pushed by hand before this flow existed.

PyPI's trusted publisher for `capsule-evidencebook` names this repository,
`publish-python.yml` and the `pypi` environment; the first release uses a
PyPI pending publisher for that name. Renaming the workflow breaks publishing
until PyPI is updated first. No registry token is stored in this repository.
