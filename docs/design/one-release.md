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
(recorded on [asg-agent-team-ethan#800](https://github.com/action-state-group/asg-agent-team-ethan/issues/800#issuecomment-7458522090)).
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
  `release.py plan --candidate` computes it before the release PR and fails if any `company` manifest is
  already at or above it. `V` never equals the core's `C` (the plan refuses `V == C`; today only
  `release.yml:106-129` checks that the pins are published releases).
- **Out of the sync:** the final deprecating releases of old names (`evidencebook` crate,
  `capsule-evidencebook` on PyPI, the old Go module paths). They are one-off pointer releases cut
  from a branch (module-paths.md §4) with the old name's own next version; 2.8 gives their guard.
  `capsule-countersign`
  (`actionstate-countersign`) joins when its `capsule-anchor` dependency is on PyPI
  (module-paths.md §1); until then it is listed in `releases.json` as `unpublished`.
- **Tags, all at the one release commit:** one tag per Go module prefix (`engine/go/vV`,
  `deal/go/vV`, `report/go/vV`, `report/viewer/go/vV`, `plugin/go/vV`: module-paths.md §3), the
  per-package registry tags (`engine/python/vV`, `deal/python/vV`, `crates/capsule-engine-vV`,
  `crates/actionstate-deal-vV`, `report/viewer/ts/vV`; today `python/v`, `crates/evidencebook-v`
  and the viewer's `ts/v`), and one company tag `actionstate/vV`. The per-package tags stay
  because the guards and the environment tag rules read them (`release.py check`; `crates-io`:
  `crates/*-v*`, `pypi`: `python/v*`, `RELEASING.md` "Safeguards"); the rules are re-pointed to
  the new prefixes. Each Python project is its own `releases.json` entry with its own tag prefix,
  and `publish-python.yml` builds the directory that entry names: today it checks and builds only
  `python/` (`publish-python.yml:37-46`). The npm workflow accepts only `ts/v*` and builds in `ts`
  (`report/viewer/.github/workflows/publish-ts.yml:66-87`); it moves to the root workflows with
  the prefix and the working directory of its entry, and `package.json`'s `repository` (line 76)
  names `actionstate`, which an npm trusted publisher checks. The company tag is not a Go module version
  and sits in no old prefix; the collision script of module-paths.md §3 adds it to its list.
- **Go requires among our modules.** A tag at the release commit cannot require a sibling's `vV`
  (it does not exist yet), so a module requires each sibling at a version that already resolves:
  the previous release's tag, or the merged-commit pseudo-version module-paths.md §6.2 pins (the
  first release, and `internal/plugin` always: it is never tagged, `deal/go/go.mod:12`). The plan
  (2.3) refuses a `replace`, and a sibling pin that is neither a published tag nor a pseudo-version
  of a commit on `main` named in `releases.json` (`unpublished` entries such as `internal/plugin`
  list the commits allowed). A released module's `go.mod` never changes afterwards, so a bot's
  bump to `V` (standing rule 3) lands in the next release's commit. This is a limit of Go, stated
  in the install text: a consumer of `report/go@vV` gets `deal/go` at the pin that module names.
- **The viewer's runtime and the one commit.** `go-release-check.sh:34-44` requires `ts/vV` to
  exist and the committed page runtime to record that tag's commit, so the Go module follows the
  npm tag by a refresh commit and cannot share its commit. The runtime already records the
  tree of `ts/` (`TsTree`) beside its commit, and `pageruntime.sh:191-209` already rebuilds a
  runtime whose recorded commit is no longer an ancestor, pinned to that commit
  (`CAPSULE_VIEWER_PIN_COMMIT`) when `ts/`'s tree is unchanged: the check reuses that rebuild
  (it embeds the recorded commit, `build-iife.mjs:87-106`, so equality of trees alone is not the
  test; the rebuilt bytes are), reads no `ts/v` tag, and in a dry run on a branch skips its
  `main` check (`go-release-check.sh:34-35`). This is an implementation step (section 4) in the
  viewer's scripts.

### 2.2 Orchestration: extend, do not add

The release is cut like the launchers' release today, and the packages ride the existing chain:

1. **Prepare.** `prepare-release.yml` (extended with a `company` choice and the `V`) raises every
   `company` manifest in `releases.json` to `V` in one release PR, folds the changelog fragments, and the
   usual review applies. Merging that PR must not release: `tag-release.yml` runs on every push
   to `main` and tags and dispatches each listed package whose version changed
   (`tag-release.yml:14-20,43-68`), so a package entry marked `company` is skipped there and
   tagged only by step 3, after approval. `releases.json` lists every package, with `kind` `go` (tag only), `python`,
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
| 0 plan | `release.py plan V` in four modes: `--candidate` (before the PR: computes `V`, 2.1), the default for a dry run on a prepared branch, `--release` (on the tag) and `--rehearsal` (a named subset, 2.4). It reads `releases.json`, every manifest, every `go.mod`; checks (by mode: `--candidate` that every `company` manifest is below `V`; the default and `--release` that every `company` manifest equals `V` (`--rehearsal` only the named packages) and that `unpublished` and `deprecate` entries are untouched; the plan reads every entry, the release PR changes only `company` ones, and the `unpublished` entries' listed commits are what the sibling-pin check reads) no `replace`, sibling pins as 2.1 says, every `go.mod` in the tree is released or listed unpublished, `V != C`, the commit is on `main` (`--release` only: a dry run on a branch skips the ancestor check that `release.py check` and `publish-rust.yml:75-78` make), the pins of the core and capsule-cli are published releases (`release.yml:106-129`); reads each package's registry state (2.4) and prints one table of package, registry, state | nothing written |
| 1 build | builds every artifact from the commit: `cargo package`, `python -m build`, `npm pack`, `scripts/release-build.sh`, the viewer's `go-release-check.sh`; runs each publisher's own guard and dry run (`cargo publish --dry-run`, `twine check`); stores the artifacts and their sha256 | nothing published |
| 2 owner bootstrap | only a crate not yet on crates.io (a new PyPI project needs no owner: it first publishes in phase 3 through its pending trusted publisher, 2.5): stops and prints the owner's steps (2.5); resumes when the plan sees it published from this commit | a new crate's yank |
| 3 registries | per package in dependency order (crates by `cargo metadata`), dispatch the publisher on the package tag and wait; a package already at `V` is handled by 2.4 | PyPI and crates.io versions are final; npm is deprecate-only |
| 4 launchers | the `release.yml` job: build, attest, add the core's and capsule-cli's binaries, upload to a draft GitHub release of `actionstate/vV` (`release.yml:200-224`); verify the new artifacts' attestations with the new identity before anything is published | the draft is deleted; nothing is final yet |
| 5 Go | push the Go module tags at the commit; refuse a tag that exists on another commit (`tag-release.yml:49-53`); check from an empty module cache through the proxy (module-paths.md §3's commands) | proxy keeps them; a later version supersedes |
| 6 publish | add `pairing.json` (2.6) to the draft, run the old-and-new verification (2.6), publish the one GitHub release (immutable from then on), open the release-set PR from `pairing.json` | final: a defect is fixed by `V+1` |

**Dry run.** `workflow_dispatch` with `dry_run` on a branch or the release commit runs phases 0 and
1 and the checks that need no token, writes the phase table to the run summary, and uploads and
tags nothing. It is also what a pull request that changes `releases.json`, a publisher or
`release.py` runs, so the workflow is tested by the pull request that changes it. The done-when
"the release section of #1290 holds, shown by a dry run" is this run on the release commit: every
package at `V`, every artifact built, every registry state `absent`.

### 2.4 Partial failure: resume from the same commit

A release that stops after some packages published is re-run on the same tag, never from a new
commit. (`RELEASING.md` "If a publish fails" allows a re-run only before anything was dispatched
and forbids it after a partial dispatch, because a package that already published fails its own
guard; the plan's classification replaces that rule.) Phase 0 classifies each package from its
registry; a package is skipped only when its state is "published from this commit":

| State | How known | Action |
|---|---|---|
| absent at `V` | the registry has no `V` | publish |
| published from this commit | source check below matches | skip |
| published from another commit or unverifiable | the source check differs, or its evidence cannot be read | refuse the run, name the package and the evidence; a person decides (new version `V+1` is the usual answer); never overwrite |
| partial (PyPI: some files) | PyPI lists some of the version's files | upload only files absent at `V`, each already-present file passing the source check |

The source check is per registry, and uses what the registry records and what a rebuild gives:

- **crates.io.** The API's `checksum` equals the rebuilt `.crate`'s sha256; where it differs
  (packaging is not guaranteed byte-identical), the downloaded and the rebuilt `.crate` are
  unpacked and every file's sha256 is compared, so a matching file list or a matching
  `.cargo_vcs_info.json` commit alone is never enough (cargo's own documentation says the VCS
  information is not a promise about the source). Unequal: refuse. The crates.io guard today only
  refuses an existing version (`publish-rust.yml:93-96`).
- **PyPI.** The sha256 of each file the JSON API lists against the rebuilt file's (the engine's
  verify job already does this, `engine/RELEASING.md` step 5), with the PEP 740 attestation's
  commit where PyPI serves one. `skip-existing: true` today skips a present file without checking
  its source (`publish-python.yml:60-64`); it is replaced by this check.
- **npm.** The version's `dist.integrity` equals the rebuilt `npm pack` tarball's, and its
  `gitHead` equals the release commit (the release set already reads it, `docs/RELEASE-SET.md`);
  an integrity difference is refused whatever `gitHead` says. The workflow today refuses
  any existing version (`report/viewer/.github/workflows/publish-ts.yml:93-98`).
- **GitHub release `actionstate/vV`.** A draft is finished (`release.yml:215-221`). A final
  release is accepted only if the sha256 of every reproducible asset (the launchers, the
  archives, the engine) equals the rebuild's (`release-build.sh` is built for that comparison,
  `capsulectl/RELEASING.md`), and each attestation is verified for signer, tag and commit; the
  attestation bundles themselves are not compared, since a re-run signs a new one. Otherwise
  refused.
- **Go tags.** Exists at this commit: skip; at another: refuse.

Hard refusals, with no fallback: an npm `dist.integrity` that differs from the rebuild, a crate
whose unpacked files differ, a reproducible launcher asset that differs, a Go tag on another
commit. The one fallback is for PyPI, whose sdist and wheel may not rebuild byte-identically: a
file whose sha256 differs is accepted only with a verified PEP 740 attestation naming this
repository, the release workflow and the release commit; with no attestation it is refused, so
unavailable provenance never reads as a match.

**Rehearsal.** Two runs, both before the first real release. (1) A test harness runs the phases
against fake registries (local servers speaking the three registries' read APIs) with a failure
injected after package _k_ for every _k_, a package from another commit, a partial PyPI upload, a
final release with a different asset, a crate whose unpacked files differ from the rebuild and an
unreadable provenance; each case must end in a skip or a refusal as the table says. (2) A
rehearsal on real registries over the paths that need no owner: a pre-release version of the
existing PyPI project `capsule-engine` (`rc`) and of the npm package (`next`), a failure injected
by a workflow input after the first of them, then a re-run on the same tag; its run links go in
the implementing PR. The rehearsal uses the formal, protected tag prefixes with a pre-release
version written as each registry's own form, which `release.py` validates per kind
(`release.py:46-51`): `engine/python/v<V>rc1` (PEP 440), `report/viewer/ts/v<V>-rc.1` (npm),
`actionstate/v<V>-rc1` (the shape `release.yml:104` accepts), because the publishers and environment tag rules accept only those
prefixes (`release.py:200-206`). A rehearsal plan (`release.py plan --rehearsal <packages>`) runs
the version-consistency check only over the packages it names; phase 2 and
phase 5 are disabled, so no crate bootstrap and no Go tag is reached. crates.io has no staging, so crates are
rehearsed by the harness and by `cargo publish --dry-run`; the owner's first publish (2.5) is
followed by the real resume path, which is itself the crate rehearsal. A new PyPI project
(`actionstate-deal`) publishes its first version through its pending trusted publisher in phase 3,
with no owner step, and is rehearsed in the harness only.

### 2.5 First publish of the engine and deal crates, trusted publishers

A crate's trusted publisher can be set only once the crate exists, and this repository's job gets
its token by OIDC alone (`publish-rust.yml:115-140`), so the first publish of `capsule-engine`
(`engine/rust`) and `actionstate-deal` (`deal/rust`) is a crates.io owner's. Before it, the
implementing PRs remove `publish = false`, move the `include_str!` packs inside the engine crate
(module-paths.md §1), and show each name free the same day (the plan checks it).

Sequence, once for each new crate: phase 1 passes and stores the packaged `.crate` and its sha256;
phase 2 stops. The two crates live in different workspaces (`rust/Cargo.toml`,
`engine/rust/Cargo.toml`), so each `releases.json` entry names its workspace directory and manifest;
`publish-rust.yml`, which today works only in `rust/` and publishes only `evidencebook`
(`publish-rust.yml:32-35,70-73`), and `check_crate_metadata.py` read them from the entry, and the
engine crate gains the `repository` field the metadata check requires (`check_crate_metadata.py:31`).
The owner, from a clean checkout of the release commit, runs
`cargo publish --locked --manifest-path <entry's manifest> -p <crate>` with a token scoped to publish new crates, posts the crate's checksum on #1628, sets the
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
  this reason). The install text and `capsulectl/README.md:82-111` carry both identities: the core
  and capsule-cli keep their own (`capsule-evidence` `capsulectl-release.yml`, `capsule-cli`
  `release.yml`), and an old pinned release keeps `action-state-group/evidencebook`. The manifest's
  `signer` is how a resolver picks, per release, so neither is guessed.
- **Verification, shown twice.** Before the first release the check runs on what exists: one old
  pinned `capsulectl/v0.1.x` release, verified with its own old identity by the documented
  commands (`capsulectl/README.md:107-111` for the launchers and archives) after the rename, which shows the old attestations
  still verify; there is no new-format release to download yet. In phase 4 the new artifacts are
  verified with the new identity before the release is published, and phase 6 repeats both
  checks on the exact tags: the new `actionstate/vV` and the previous release (an old one, by its
  recorded identity). This is #1628's fourth done-when and a check, not an assumption.
- **Install page.** It stays evidencebook#895's. This note supplies the data it lists: the neutral
  core `C` and the company release `V` from `pairing.json`.

### 2.7 One RELEASING.md

The root `RELEASING.md` becomes the one file. Five files carry release text today
(`git ls-files '*RELEASING.md'`). `engine/RELEASING.md` and `capsulectl/RELEASING.md` fold in as
sections (the core pin and cut steps, the Go checks, the engine's verify step) and are deleted.
`report/viewer/RELEASING.md` describes the viewer's old two-step flow and its inactive workflows:
its still-true parts fold in and it is deleted with the workflows it describes.
`capsule-cli/docs/RELEASING.md` is in the tree by the capsule-cli import (module-paths.md §1:
"mid-import by #1917") and describes capsule-cli's own releases, so it stays until that import
and capsule-cli's retirement land; this note does not change it. The references
to the deleted files are updated: `CLAUDE.md` Releases, `capsulectl/scripts`,
`docs/RELEASE-SET.md` and the release workflows' comments. The per-package safeguards stay in it
(who may push which tag, the rulesets of `capsulectl/scripts/release-settings.sh`, extended to
`actionstate/v*` and the module prefixes).

### 2.8 Deprecating final releases of the old names

The pointer releases of the old names (module-paths.md §4: the `evidencebook` crate 0.0.28,
PyPI `capsule-evidencebook` 0.1.1, the old Go prefixes in this repository) are cut from branches
that are not on `main`, which the guards refuse: `release.py check` and `publish-rust.yml:75-78`
require the commit to be an ancestor of `main`. They are outside the company release and outside
the orchestrator. The PyPI and crate branches are cut from the old tag
(`python/v0.1.0`, `crates/evidencebook-v0.0.27`); each Go branch from the per-module base that
module-paths.md §4 names, a commit that still holds every API a released consumer uses, not
simply the old tag. A branch carries the copy of `release.py` and the workflow of the commit it
is cut from, not `main`'s. The deprecation commit on `deprecate/<name>` therefore carries three
changes beside the deprecation text: the guard exception (the old `release.py check` and, for the
crate, `publish-rust.yml:75-78`, accept a commit that is on the protected `deprecate/<name>`
branch and never one on any other), and, for the old `capsulectl/v*` prefix, removal of the push
trigger of that tag's `release.yml` (`release.yml:44`), which would otherwise build and publish
binaries for a pointer tag. The normal release keeps the `main` rule unchanged.

### 2.9 The six capsule-cli plugins (#1917)

`contract`, `discover`, `judge`, `calibration`, `map` and `settlement` are still released by
capsule-cli, and #1917's done-when has them released by the one company release, so #1917 cannot
close first. Decision: **they stay pinned until their import has merged, and join in the first
company release after that.** Until then the company release does not carry them and does not wait
for them: capsule-cli keeps releasing them (the release set lists it as the `capsule-cli`
component, `docs/RELEASE-SET.md`), `pairing.json` names that release as `capsule_cli` (2.6), and
the installers that choose a capsule-cli release themselves
(`examples/quickstart/install_capsulectl.sh:229-263` picks the newest compatible one and installs
the judge and the other plugins from it) keep doing so from that pin. In the first release after
the import, all six come from the company release at `V`, `pairing.json` lists their assets, those
installers read it, and the `capsule_cli` pin shrinks to what capsule-cli still releases; the plan
(2.3) refuses a plugin released by both sources in one release. #1917 closes after that release
passes its acceptance. Reason: the import moves history and module paths, and the company release
must neither wait on it nor ship half of it.

### 2.10 Everything that looks up `capsulectl/v*` today

Releases move to the company tag `actionstate/vV`; the old `capsulectl/v0.1.x` releases stay
published and downloadable at their URLs (immutable releases, `RELEASING.md` "Safeguards"; after
the rename the old repository path redirects). Nothing deletes or re-signs them, and their
attestations keep the old signer (2.6). Each reader below finds the newest release by the
`capsulectl/` prefix or downloads one by that tag, so each is changed to read `pairing.json` of the
newest `actionstate/v*` release, or keeps its pin to an old tag:

| Place | What it does today | After |
|---|---|---|
| actionstate.ai install page and script (actionstate-site: `install/release.json`, `install/release.schema.json`, `install/install.sh.tpl:55-63`, `install/actionstate-install.SKILL.md.tpl`, `scripts/install-check-latest.sh`, `install-release-check.py`, `install-fill.sh`, `refresh-pins.sh`, `install-apply.sh`; the page text stays evidencebook#895's) | resolves the newest `capsulectl/<tag>` release and pins it in `release.json` | resolves the newest `actionstate/v*` release and its `pairing.json`; a pin to an old tag still resolves; the schema and the release check accept both the `capsulectl/<tag>` and the `actionstate/<tag>` form, so a new address passes the existing validation |
| Muse (actionstate-muse `docs/install-muse-staged.md`, `scripts/receipt-e2e.sh`) | reads the values pinned in the site's `release.json` | follows the site: an indirect consumer, since `scripts/receipt-e2e.sh` takes the binaries as arguments and no tag lookup of its own was found (its other `capsulectl/` hits are the plugin directory `$HOME/.local/lib/capsulectl/plugins`) |
| devcon-workshop | not found: `build/fetch.sh` on its main downloads other components and has no `capsulectl/` lookup (read 2026-12-22), so the #1290 consumers table's citation of it is stale; code search there returned nothing | step 5 re-reads its `Dockerfile` and `build/` before it finishes; a pinned old download keeps working |
| `examples/ard/setup.sh:351,447`, `examples/ard/hosted/install_release.sh:49` | download `releases/download/capsulectl/$V` after resolving the release set | the set's entry for the company release gives the tag and assets |
| `examples/latest_release.sh:10` (`resolve_latest_capsulectl_release`) and its caller `examples/quickstart/install_capsulectl.sh:190` | take the newest `capsulectl/vX.Y.Z` | the newest `actionstate/vX.Y.Z` |
| `capsulectl/examples/canary-watch.yml:43`, `capsulectl/examples/deal-harness-watch.yml:56`, `deal/go/internal/deal/canary.go:279` | the two examples download the `capsulectl/<version>` release; `canary.go:279` is the help text of `--expect-version`, compared with the binary's version at `canary.go:109` | the download URLs and the help text name the company release version |
| `scripts/check-release-set.sh`, `scripts/release_set_drift.py`, `release-set/` | the set's `capsulectl` component names the `capsulectl/vX.Y.Z` tag | the set names `actionstate/vV` for the company release; sets already cut keep their old tags |
| `capsulectl/README.md` install block, `examples/tau2-live`, `examples/terms-pack-report` | tell a person which tag to download | updated with the install text (2.6); `docs/GUIDE.md:123,196` only says which release first had a feature, history that stays |

Step 5 of section 4 searches again for `capsulectl/v`, `releases/download/capsulectl` and
`releases/latest` in these repositories and the organization's others before it finishes, and adds
any place found here.

**Clean-machine install.** Before the first company release is announced, a clean machine (a fresh
user with the standard system `PATH`, since the install script needs `curl` and `tar`, and no
earlier capsulectl, plugin or cache) installs it from the public install page's text as
written, and a pinned old `capsulectl/v0.1.x` release on the same kind of machine still installs
and verifies with its old identity. The run's transcript goes on #1628; the announcement waits for
it.

## 3. Gaps against #1628's done-when

| Done-when | Gap today | Closed by |
|---|---|---|
| The #1290 release section holds, shown by a dry run | no dry run; packages release on separate versions through separate triggers | 2.1 to 2.3 |
| A rehearsed mid-release failure resumes from the same commit and skips packages already published, after checking their source | a re-run after a partial dispatch is forbidden (`RELEASING.md` "If a publish fails"); PyPI skips unchecked (`publish-python.yml:63`), crates.io and npm refuse a present version | 2.4 |
| First publish of the engine and deal crates by an owner; trusted publishers moved | both crates `publish = false`; npm and PyPI publishers name old repositories | 2.5 |
| A new and an old pinned artifact verify with the documented commands | the install text names `evidencebook` as signer (`capsulectl/README.md`) | 2.6 |
| The install text and pairing manifest carry the new signer; install page lists both | no pairing manifest that ships with the release | 2.6 |
| One RELEASING.md | five files carry release text | 2.7 |

## 4. Implementation steps

These are filed as #1628's task list. Each depends on the repository rename (#1296) and the module
renames (#1294) being done, except step 1, which can start on the current tree.

1. `release.py plan` (its four modes) and the source checks per registry, with the
   fake-registry harness (2.3, 2.4); `releases.json` listing every package with workspace,
   manifest, tag prefix and the `company`, `unpublished` and `deprecate` flags (2.2, 2.8).
   Tests: each state of the table, each refusal, `V == C`.
2. The release-set files and `scripts/release_set_drift.py` migration to the new module paths,
   landing in the rename PR: the release lane's row in module-paths.md §6.3 (#1628), coordinated with
   the lane that owns #1294.
3. The viewer's release check and runtime move to content (`TsTree`) instead of a tag's commit
   (2.1), in `report/viewer/scripts/go-release-check.sh` and `ts/scripts/built-commit.mjs`.
   Crate preparation: remove `publish = false`, engine packs inside the crate, names checked free;
   PyPI and npm publisher workflows for `engine/python`, `deal/python` and the viewer in the root
   `.github/workflows/`, environments with tag rules.
4. The orchestration: `prepare-release.yml` for the company bump, `release.yml` phases and the
   dispatch-and-wait, `pairing.json`, the dry run as a PR check.
5. Resolvers and install text read `pairing.json`; signer identities and the old-artifact check; every place of 2.10 changed, and the clean-machine install of 2.10 passed before the announcement.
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
- The six capsule-cli plugins stay pinned until their import has merged, then join in the next company release (2.9).
- `release.yml` keeps its file name, so the signer text stays one workflow path.
- The pairing manifest is generated from the build and the release-set entry is generated from it.
