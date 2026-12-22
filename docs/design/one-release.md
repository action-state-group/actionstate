<!-- SPDX-License-Identifier: Apache-2.0 -->
# One release for every company package (evidencebook#1628, step 1)

Step 1 of [#1628](https://github.com/action-state-group/evidencebook/issues/1628): the design
of the one release workflow, before any workflow code. It edits no workflow, manifest or tag and
publishes nothing. The plan it implements is the "One release" section of
[#1290](https://github.com/action-state-group/evidencebook/issues/1290); the module and package
names it releases are [module-paths.md](module-paths.md)'s.

State read 2026-12-21 from `origin/main` 4bce80771 (the workflows and files cited by path and line
below), and from #1628 and #1290 as they stand.

## 1. The requirement, and what exists

Steven's install-shape ruling (Q14 and Q17a, asg-agent-team-ethan#800): "a neutral 4-verb
`capsulectl` plus one company release that pins it. One install page lists both."
([ruling thread](buzz://message?channel=0d760ea3-529d-4dec-b309-24184967f8e0&id=f4638737985495ab474c8a53da496dc50b0a831afc5d13d2b4289dc5d85b0fad)).
Here `capsulectl` is the neutral core, capsule-evidence's `capsulectl/vC` release (its version
`C`); the company release has its own version `V` and never shares `C`.

What publishes today, each on its own version:

| Package | Release path today | Version today |
|---|---|---|
| Go modules (`deal/go`, `report/go`, `engine/go`, `report/viewer/go`, the launcher module) | a pushed tag by hand; no workflow (`RELEASING.md` "Go"; `engine/RELEASING.md` "The Go module"); the viewer's `report/viewer/.github/workflows/release-go.yml` is inactive until #1628 | no tag cut for the new paths (module-paths.md §6.2: no new `deal/go`, `report/go` or `plugin/go` tag before the renames) |
| The launchers (`capsulectl-book`, `-deal`, `-actionstate`) with the core's and capsule-cli's binaries | `release.yml` on a pushed `capsulectl/v*` tag, approved in environment `capsulectl-release` | `capsulectl/v0.1.x`, its own number, one `core_version` pin (`capsulectl/RELEASING.md` "One release, its own version, one core pin") |
| PyPI `capsule-evidencebook` | `releases.json` + `prepare-release.yml` + `tag-release.yml` + `publish-python.yml` | `python/pyproject.toml` |
| crates.io `evidencebook` | the same chain, `publish-rust.yml` | `rust/evidencebook/Cargo.toml` |
| PyPI `capsule-engine` | its old repository's `publish-python.yml`; nothing here (`engine/RELEASING.md` still names the old repository) | 0.4.1 on PyPI, `engine/python` says 0.4.0 (module-paths.md §1) |
| npm `@action-state-group/capsule-viewer` | `report/viewer/.github/workflows/{prepare-release,tag-release,publish-ts,release-go}.yml`, inactive here | 0.43.x |
| crates `capsule-engine`, `actionstate-deal` (today `evidencebook-deal`) | not published: `publish = false` in `engine/rust/capsule-engine/Cargo.toml:6` and `deal/rust/Cargo.toml:16` | none |
| The release set | `release-set.yml` validates `release-set/release-set.json` and the drift check; a set is a PR plus a `release-set/vN` tag cut after a release (`docs/RELEASE-SET.md` "Cutting a set"); it publishes nothing | set 7 |

`tag-release.yml` already loops over every package in `.github/releases.json` whose manifest
version changed in a push, tags each at the pushed commit, creates its GitHub release and
dispatches its publisher (`tag-release.yml:43-68`). That is the mechanism for "one commit, several
packages". What it does not do is the gap list of section 3.

**Ownership.** `release-set.yml` stays validation only. The new work extends `release.py`,
`releases.json`, `tag-release.yml`, `release.yml` and the three publisher workflows; it adds no
second release mechanism. Doing nothing leaves one release per package, against the ruling.

## 2. Design

### 2.1 One version, one commit, tags

- **One version `V`** for every package that carries the company's name: the Go modules, the
  launchers and their archives, the Python and Rust packages of `engine/` and `deal/`, and the
  viewer's Go module and npm package. Every one is released at `V` at every release, changed or
  not, so "company release V" names one thing. The first `V` is above every current version of a
  package that keeps its registry name (the viewer's npm 0.43.x, `capsule-engine` on PyPI 0.4.1):
  the dry run (2.3) computes it and fails if any manifest is not below it.
- **Out of the sync:** the final deprecating releases of old names (`evidencebook` crate,
  `capsule-evidencebook` on PyPI, the old Go module paths). They are one-off pointer releases cut
  from a branch (module-paths.md §4) with the old name's own next version. `capsule-countersign`
  (`actionstate-countersign`) joins when its `capsule-anchor` dependency is on PyPI
  (module-paths.md §1); until then it is listed in `releases.json` as `unpublished`.
- **Tags, all at the one release commit:** one tag per Go module prefix (`engine/go/vV`,
  `deal/go/vV`, `report/go/vV`, `report/viewer/go/vV`, `plugin/go/vV`: module-paths.md §3), the
  existing per-package registry tags (`python/vV`, `crates/<crate>-vV`, `report/viewer/ts/vV`),
  and one company tag `actionstate/vV`. The per-package tags stay because the guards and the
  environment tag rules (`crates-io`: `crates/*-v*`; `pypi`: `python/v*`) read them
  (`release.py check`, `RELEASING.md` "Safeguards"). The company tag is not a Go module version
  and sits in no old prefix; the collision script of module-paths.md §3 adds it to its list.
- **Go requires among our modules.** A tag at the release commit cannot require a sibling's `vV`
  (it does not exist yet), so a module requires the sibling at a published version: the previous
  release's, or for the first release the merged commits module-paths.md §6.2 pins. The plan
  (2.3) refuses a `replace` and any sibling pin that is not a published tag or a recorded first-
  release commit. A bot then moves the pins to `V` in the next change (standing rule 3). This is a
  limit of Go, stated in the install text: a consumer of `report/go@vV` gets `deal/go` at the pin
  that module names, until the bump.

### 2.2 Orchestration: extend, do not add

The release is cut like the launchers' release today, and the packages ride the existing chain:

1. **Prepare.** `prepare-release.yml` (extended with a `company` choice and the `V`) raises every
   manifest in `releases.json` to `V` in one release PR, folds the changelog fragments, and the
   usual review applies. `releases.json` lists every package, with `kind` `go` (tag only), `python`,
   `cargo`, `npm` or `release` (the launchers), and each entry's publisher workflow.
2. **Approve.** After the PR merges, a maintainer pushes the company tag `actionstate/vV` at the
   merge commit. `release.yml` (same file name: the attestation signer identity and the verify
   text name it, `release.yml:19-20`) runs on it, in an environment whose reviewers approve the
   run, as `capsulectl-release` does today. Environments `crates-io`, `pypi` and `npm` keep their
   per-package tag rules.
3. **Run.** The workflow runs the phases of 2.3 in order. Registry publishers stay their own
   workflows (`publish-rust.yml`, `publish-python.yml`, `publish-ts.yml`, the last moved from
   `report/viewer/.github/workflows/`), because a trusted publisher names the workflow file that
   holds the OIDC job (`publish-rust.yml:9-14`, `CLAUDE.md` Releases): the orchestrator dispatches
   them on the package's tag, as `tag-release.yml` does, and waits for each run's conclusion
   instead of dispatching and leaving (`tag-release.yml:68`), so a failed publisher stops the
   phases after it.

### 2.3 Phases, dry run and the order of irreversible steps

The order puts what cannot be undone last: a crates.io or PyPI version cannot be republished, but a
Go tag, once the proxy has fetched it, is kept for good (module-paths.md §4), so Go tags follow
every registry publish.

| Phase | What it does | Undone by |
|---|---|---|
| 0 plan | `release.py plan V`: reads `releases.json`, every manifest, every `go.mod`; checks all manifests equal `V`, no `replace`, sibling pins as 2.1 says, every `go.mod` in the tree is released or listed unpublished, the pins of the core and capsule-cli are published releases (`release.yml:106-129`); reads each package's registry state (2.4) and prints one table of package, registry, state | nothing written |
| 1 build | builds every artifact from the commit: `cargo package`, `python -m build`, `npm pack`, `scripts/release-build.sh`, the viewer's `go-release-check.sh`; runs each publisher's own guard and dry run (`cargo publish --dry-run`, `twine check`); stores the artifacts and their sha256 | nothing published |
| 2 owner bootstrap | only a crate or project not yet on its registry: stops and prints the owner's steps (2.5); resumes when the plan sees it published from this commit | a new crate's yank |
| 3 registries | per package in dependency order (crates by `cargo metadata`), dispatch the publisher on the package tag and wait; a package already at `V` is handled by 2.4 | PyPI and crates.io versions are final; npm is deprecate-only |
| 4 launchers | the `release.yml` job: build, attest, add the core's and capsule-cli's binaries, publish the GitHub release (`release.yml:200-224`), with the pairing (2.6) | draft until the last upload; final after (immutable releases) |
| 5 Go | push the Go module tags at the commit; refuse a tag that exists on another commit (`tag-release.yml:49-53`); check from an empty module cache through the proxy (module-paths.md §3's commands) | proxy keeps them; a later version supersedes |
| 6 publish | the GitHub release for `actionstate/vV` carrying the pairing manifest, and the release-set PR opened from it (2.6) | |

**Dry run.** `workflow_dispatch` with `dry_run` on a branch or the release commit runs phases 0 and
1 and the checks that need no token, writes the phase table to the run summary, and uploads and
tags nothing. It is also what a pull request that changes `releases.json`, a publisher or
`release.py` runs, so the workflow is tested by the pull request that changes it. The done-when
"the release section of #1290 holds, shown by a dry run" is this run on the release commit: every
package at `V`, every artifact built, every registry state `absent`.

### 2.4 Partial failure: resume from the same commit

A release that stops after some packages published is re-run on the same tag, never from a new
commit. Phase 0 classifies each package from its registry, and only the first state skips:

| State | How known | Action |
|---|---|---|
| absent at `V` | the registry has no `V` | publish |
| published from this commit | source check below matches | skip |
| published from another commit or unverifiable | the source check differs, or its evidence cannot be read | refuse the run, name the package and the evidence; a person decides (new version `V+1` is the usual answer); never overwrite |
| partial (PyPI: some files) | PyPI lists some of the version's files | upload only files absent at `V`, each already-present file passing the source check |

The source check is per registry, and uses what the registry records and what a rebuild gives:

- **crates.io.** The API's `checksum` against `cargo package`'s `.crate` sha256; where that
  differs (packaging is not guaranteed byte-identical), the downloaded `.crate`'s
  `.cargo_vcs_info.json` commit equals the release commit and the file list is equal. The crates.io
  guard today only refuses an existing version (`publish-rust.yml:93-96`).
- **PyPI.** The sha256 of each file the JSON API lists against the rebuilt file's (the engine's
  verify job already does this, `engine/RELEASING.md` step 5), with the PEP 740 attestation's
  commit where PyPI serves one. `skip-existing: true` today skips a present file without checking
  its source (`publish-python.yml:60-64`); it is replaced by this check.
- **npm.** `gitHead` of the version equals the release commit (the release set already reads it,
  `docs/RELEASE-SET.md`), and the tarball integrity against `npm pack`. The workflow today refuses
  any existing version (`report/viewer/.github/workflows/publish-ts.yml:93-98`).
- **GitHub release of the launchers.** A draft is finished (`release.yml:215-221`); a final
  release is accepted only if its `SHA256SUMS` equals the rebuilt one (`release-build.sh` is
  built for that comparison, `capsulectl/RELEASING.md`), otherwise refused.
- **Go tags.** Exists at this commit: skip; at another: refuse.

Where a rebuild is not byte-identical, only the commit-binding evidence counts, and a package
with neither is refused, so unavailable provenance never reads as a match.

**Rehearsal.** Two runs, both before the first real release. (1) A test harness runs the phases
against fake registries (local servers speaking the three registries' read APIs) with a failure
injected after package _k_ for every _k_, a package from another commit, a partial PyPI upload, a
final launcher release and an unreadable provenance; each case must end in a skip or a refusal as
the table says. (2) A rehearsal on real registries with a pre-release version (`V-rc` forms:
PyPI `rc`, npm `next`), a failure injected by a workflow input after the second registry, then a
re-run on the same tag; its run links go in the implementing PR. crates.io has no staging, so a
crate is rehearsed by the harness and by `cargo publish --dry-run`.

### 2.5 First publish of the engine and deal crates, trusted publishers

A crate's trusted publisher can be set only once the crate exists, and this repository's job gets
its token by OIDC alone (`publish-rust.yml:115-140`), so the first publish of `capsule-engine`
(`engine/rust`) and `actionstate-deal` (`deal/rust`) is a crates.io owner's. Before it, the
implementing PRs remove `publish = false`, move the `include_str!` packs inside the engine crate
(module-paths.md §1), and show each name free the same day (the plan checks it).

Sequence, once for each new crate: phase 1 passes and stores the packaged `.crate` and its sha256;
phase 2 stops. The owner, from a clean checkout of the release commit, runs `cargo publish --locked
-p <crate>` with a token scoped to publish new crates, posts the crate's checksum on #1628, sets the
crate's trusted publisher (repository `action-state-group/actionstate`, workflow `publish-rust.yml`,
environment `crates-io`), and revokes the token. The re-run's source check (2.4) matches the
published crate to the release commit and skips it, so the owner path uses the same resume path as
a failure. The engine crate publishes before the deal crate if one depends on the other.

Trusted-publisher moves, one row each, done by the named registry administrators before the first
release from `actionstate` and recorded on #1628 with who did it and when:

| Registry package | Today's publisher | Becomes | Note |
|---|---|---|---|
| crates.io `capsule-engine`, `actionstate-deal` | none (new) | `actionstate`, `publish-rust.yml`, `crates-io` | set after the owner's first publish |
| PyPI `capsule-engine` | the old repository's `publish-python.yml`, environment `pypi` | `actionstate`, `publish-python.yml`, `pypi` | name kept |
| PyPI `actionstate-deal` | none (new) | the same | a pending publisher, created before the first run |
| npm `@action-state-group/capsule-viewer` | the old repository's `publish-ts.yml`, environment `npm` (`publish-ts.yml:5`) | `actionstate`, `publish-ts.yml`, `npm` | the workflow moves from `report/viewer/.github/workflows/` to the root `.github/workflows/`; inactive until then |
| PyPI `capsule-evidencebook`, crates.io `evidencebook` | this repository's current publishers | unchanged for their one final release, then retired | the repository rename changes the repository claim: the implementing step confirms each registry still accepts the renamed repository, or updates it first |

Each registry's own limits on how many publishers a project may hold decide whether the new
identity is added before the rename or swapped at it; the implementing step records which, per
registry, from the registry's page, not from this note. The workflow files keep their names
(`CLAUDE.md` Releases: renaming `publish-rust.yml` breaks crates.io until it is updated first), and
the `crates-io`, `pypi` and `npm` environments are created with their tag rules before the first
run, since a first run would otherwise create one unprotected (`RELEASING.md` "Safeguards").

### 2.6 Pairing with the released capsulectl, and the signer identity

The pairing already exists in pieces: every launcher's handshake reports the core's version as
`core_version` and `release.yml` refuses a mismatch (`release.yml:106-129,153-160`); the release
set carries the core as its own component with its own digest, and `examples/ard/setup.sh:172-202`
resolves the set and refuses a missing asset. What is missing is a machine-readable statement
that ships with the release itself, and the signer identity in it.

- **`pairing.json`, an asset of the `actionstate/vV` release**, written by phase 4 from the build,
  not by hand: `company_version` `V`; `core` (version, repository, signer repository and workflow,
  bundle name); `capsule_cli` likewise; `assets` (name, sha256); `signer` (repository `owner/name`
  and workflow path of the workflow that built the release's own assets). One source: the
  release-set entry for the company release is generated from it by the set-cut script, and the
  drift check compares them, so no value is written twice.
- **Mismatch is refused** by every resolver: the install text and `setup.sh` read `pairing.json`
  and stop when the core they installed is not `core.version`, when an asset's sha256 differs, or
  when the verify identity they hold is not `signer`.
- **Signer identity.** After the rename, new artifacts are attested as
  `action-state-group/actionstate` with `.github/workflows/release.yml` (the file name is kept for
  this reason). The install text and `capsulectl/README.md:82-106` carry both identities: the core
  and capsule-cli keep their own (`capsule-evidence` `capsulectl-release.yml`, `capsule-cli`
  `release.yml`), and an old pinned release keeps `action-state-group/evidencebook`. The manifest's
  `signer` is how a resolver picks, per release, so neither is guessed.
- **Verification, shown twice.** The dry run's install check downloads the newest company release
  and one old pinned `capsulectl/v0.1.x` release and runs the documented `gh attestation verify`
  commands for each with its own identity, after the rename. This is #1628's fourth done-when and
  a check, not an assumption that the old attestations still verify.
- **Install page.** It stays evidencebook#895's. This note supplies the data it lists: the neutral
  core `C` and the company release `V` from `pairing.json`.

### 2.7 One RELEASING.md

The root `RELEASING.md` becomes the one file. `engine/RELEASING.md` and `capsulectl/RELEASING.md`
fold in as sections (the core pin and cut steps, the Go checks, the engine's verify step) and are
deleted, with the references to them updated: `CLAUDE.md` Releases, `capsulectl/scripts`,
`docs/RELEASE-SET.md` and the release workflows' comments. The per-package safeguards stay in it
(who may push which tag, the rulesets of `capsulectl/scripts/release-settings.sh`, extended to
`actionstate/v*` and the module prefixes).

## 3. Gaps against #1628's done-when

| Done-when | Gap today | Closed by |
|---|---|---|
| The #1290 release section holds, shown by a dry run | no dry run; packages release on separate versions through separate triggers | 2.1 to 2.3 |
| A rehearsed mid-release failure resumes from the same commit and skips packages already published, after checking their source | `tag-release.yml` is documented as not re-runnable (`RELEASING.md` "If a publish fails"); PyPI skips unchecked (`publish-python.yml:63`), crates.io and npm refuse a present version | 2.4 |
| First publish of the engine and deal crates by an owner; trusted publishers moved | both crates `publish = false`; npm and PyPI publishers name old repositories | 2.5 |
| A new and an old pinned artifact verify with the documented commands | the install text names `evidencebook` as signer (`capsulectl/README.md`) | 2.6 |
| The install text and pairing manifest carry the new signer; install page lists both | no pairing manifest that ships with the release | 2.6 |
| One RELEASING.md | three | 2.7 |

## 4. Implementation steps

These are filed as #1628's task list. Each depends on the repository rename (#1296) and the module
renames (#1294) being done, except step 1, which can start on the current tree.

1. `release.py plan` and the source checks per registry, with the fake-registry harness (2.3,
   2.4); `releases.json` listing every package. Tests: each state of the table, each refusal.
2. The release-set files and `scripts/release_set_drift.py` migration to the new module paths,
   landing in the rename PR: the release lane's row in module-paths.md §6.3 (#1628), coordinated with
   the lane that owns #1294.
3. Crate preparation: remove `publish = false`, engine packs inside the crate, names checked free;
   PyPI and npm publisher workflows for `engine/python`, `deal/python` and the viewer in the root
   `.github/workflows/`, environments with tag rules.
4. The orchestration: `prepare-release.yml` for the company bump, `release.yml` phases and the
   dispatch-and-wait, `pairing.json`, the dry run as a PR check.
5. Resolvers and install text read `pairing.json`; signer identities and the old-artifact check.
6. One RELEASING.md and the reference updates; `release-settings.sh` for the new tag prefixes.
7. The rehearsal on real registries and the owner's first publishes, in that order; the first
   release only after both, with `V` computed by the dry run.

Tags, owner publishes and trusted-publisher moves in these steps are a maintainer's, a crates.io
owner's and Ethan's, never an agent's alone.

## 5. Decisions this note makes

- One company tag `actionstate/vV` beside the per-prefix and per-package tags (not a bare `v*`,
  reserved by module-paths.md §3).
- Every package releases at `V` whether it changed or not.
- Go tags last; registries first.
- `release.yml` keeps its file name, so the signer text stays one workflow path.
- The pairing manifest is generated from the build and the release-set entry is generated from it.
