<!-- SPDX-License-Identifier: Apache-2.0 -->
# Releasing

This repository makes **one company release** for every package it publishes: one version `V`, one
commit, one tag `actionstate/vV`. It pins a released, neutral `capsulectl` core `C` and never shares
that core's version (`V` is never `C`; Steven's ruling u1669). The design and its reasons are in
[docs/design/one-release.md](docs/design/one-release.md) (evidencebook#1628); this file is the
procedure.

A company release publishes, all at `V`:

| Package | Registry | Per-package tag | Publisher workflow, environment |
|---|---|---|---|
| `capsule-engine` (`engine/python`) | PyPI | `engine/python/v<V>` | `publish-python.yml`, `pypi` |
| `actionstate-deal` (`deal/python`) | PyPI | `deal/python/v<V>` | `publish-python.yml`, `pypi` |
| crate `capsule-engine` (`engine/rust`) | crates.io | `crates/capsule-engine-v<V>` | `publish-rust.yml`, `crates-io` |
| crate `actionstate-deal` (`deal/rust`) | crates.io | `crates/actionstate-deal-v<V>` | `publish-rust.yml`, `crates-io` |
| `@action-state-group/capsule-viewer` (`report/viewer/ts`) | npm | `report/viewer/ts/v<V>` | `publish-ts.yml`, `npm` |
| the launchers, the engine command, the archives, `pairing.json` | the GitHub release | `actionstate/v<V>` | `release.yml`, `capsulectl-release` |
| Go modules `engine/go`, `deal/go`, `report/go`, `report/viewer/go`, `plugin/go` | Go proxy | `<module dir>/v<V>` | the tag itself, pushed by `release.yml` (`engine/go` alone: also `release-engine.yml`) |

The authority for what is a company package is [`.github/company-packages.json`](.github/company-packages.json);
[`.github/release_plan.py`](.github/release_plan.py) reads it (and every manifest, every `go.mod`, every
registry). The old names get a final pointer release each (see "Final releases of the old names").

## Cutting a company release

1. **Prepare.** Run [Release · Prepare](https://github.com/action-state-group/actionstate/actions/workflows/prepare-release.yml)
   on `main`, choosing `company` (and a `version` if you do not want the computed one). `V` is
   `release_plan.py plan --candidate`: above every company manifest. `prepare` refuses a version equal to the core's,
   and only `plan` (phase 0 of the dry run and of the tag run) checks that it is above the latest version a registry
   holds for each package that is not yet published at `V` (a version already there with the same files is resumed,
   not refused), so run the dry run with that `V` before pushing the tag, which cannot be moved.
   It raises every company manifest and lockfile to `V` (`release_plan.py prepare`), folds the pending
   `changelog.d/` fragments, moves the install lines (README.md, docs/GUIDE.md, plugin/go/README.md), commits with a sign-off and pushes `release/company-v<V>`. It tags and
   publishes nothing.
2. **The viewer, once per release.** The same `company` run also moves the viewer's own version stamp
   (`viewerVersion` in `report/viewer/ts/src/viewer-build.ts`, read back by phase 0) and redraws the receipt
   goldens that embed it (`report/viewer/scripts/regen-goldens.sh`), so the release commit needs no hand edits.
   Refreshing the viewer page runtime from the branch's own `ts/` (`CAPSULE_VIEWER_RELEASE=<V>
   scripts/pageruntime.sh --write` from `report/viewer`, which needs a clean committed tree) is not yet part of
   that run: until it is, a release that publishes the Go viewer module does it by hand on the release branch
   (open item on #1628). The page-runtime rules, `go-release-check.sh` and `--print-pin` are in
   [The viewer's packages](#the-viewers-packages).
3. **Review and merge.** Open the pull request from the run summary yourself (a pull request opened by the
   workflow would not start CI). Its dry run (below) runs on it when it touches the release machinery. The
   merge commit is the release commit, unless the viewer hold below puts pin pull requests after it; merging
   tags and publishes nothing, because no company package is in
   `.github/releases.json`, which `tag-release.yml` reads.

   **The viewer hold.** A release that publishes the viewer is three pull requests, with a module tag between them
   ([Module tags ahead of a release](#module-tags-ahead-of-a-release)): the prep pull request; a pin pull request
   that moves `deal/go` to `report/viewer/go v<V>`; a pin pull request that moves `report/go` to `deal/go v<V>` and
   `report/viewer/go v<V>`. Whoever merges the prep pull request opens the hold and says so to everyone with viewer
   work: until the last pin pull request merges, no pull request that changes `report/viewer/ts`,
   `report/viewer/go` or, once it is tagged, `deal/go` merges. The company tag goes on the last merge commit.

   The dry run of step 4 runs on that commit, with `version` set to `V` (left empty it plans the release after
   `V`), and **tag only if it passes**. It refuses a `ts/` that changed since the runtime was built, a `go.mod`
   that still takes a published module by commit, and a module tag whose module has changed since, all before any
   company tag exists.

   **Check what the launchers actually ship.** A pin PR can leave a module on an old viewer, and a new module with
   an old committed runtime draws nothing new. On the last pin PR's head, with no `replace` and `GOWORK=off`:
   `go list -m github.com/action-state-group/actionstate/report/viewer/go` in every launcher module that links the
   viewer (`deal/go`, `report/go`) names the new version; and a page each launcher builds from that head (`capsulectl deal report --html`,
   `capsulectl book report build`) shows something this release added. Put both outputs in the PR.
4. **Dry run.** `release.yml` run by hand (Actions, Run workflow, `version` = `V`) on the release branch or
   commit runs phases 0 and 1 only, with a read-only token and no environment: the plan prints every
   package's registry state, and the launchers are built and checked. Nothing is tagged or uploaded.
5. **Tag.** A maintainer pushes `actionstate/v<V>` at the merge commit (`git tag -a actionstate/v<V> <commit>
   -m "actionstate v<V>" && git push origin actionstate/v<V>`). Only maintain and admin roles can create one,
   and nobody can move or delete it (see "Repository settings"). A pre-release tag (with a hyphen) is for
   the rehearsal, which this workflow does not run yet.
6. **Approve.** A release reviewer (one of `capsulectl-release`'s reviewers, the tag's pusher included, since
   evidencebook#1049) approves the run after checking that the tag is the version intended. A re-run of a full
   release is started by the pusher.
7. **A crate's first publish.** While a crate is not on crates.io at all, the approved run stops in phase 2 and
   names it: its owner publishes the first version (see "First publish of a crate"), then the failed jobs are re-run.
   Publishing before the tag skips that stop.
8. **Move the install page.** Open the website's pull request that moves actionstate.ai/install to the
    release (`scripts/install-fill.sh`; the Mac block's values by hand, until the script fills them) and deploy it.
    The release is not done while that repository's `install-latest` check is red (actionstate#4066).
9. **Confirm.** Read the run summary (each package's tag and publisher run), install from a clean machine
   from the install page's text, and check that `pairing.json` names the core you meant. Post the transcript
   on evidencebook#1628 before the release is announced.
10. **Write what changed.** The run's release body holds only what is true for every release: the introduction and
   the install steps. Edit the published release and add its own sections above them (what to do first, what is new,
   what is fixed, known limits).

### What the run does

`release.yml` runs these phases in order; what cannot be undone comes last.

| Phase | Job | What it does |
|---|---|---|
| 0 plan | `plan` | `release_plan.py plan --release --state`: every manifest equals `V`, no `replace`, the pin of the core is a published release, the commit is on `main`, no Go tag on another commit, no program pinning an engine that differs from `engine/go` at the commit, crate names free or ours, each registry's state read |
| 1 build | `build` | vet, `scripts/release-build.sh`, the archive and engine checks and the handshake versions of the launchers |
| approval | `approve` | the release environment's reviewers approve; nothing before it holds a write or OIDC token |
| 2 owner bootstrap | `registries` | stops while a crate is not on crates.io at all (`release_plan.py bootstrap`) |
| 3 registries | `registries` | for each non-Go package in the order of the packages file: refuse a tag on another commit (all of them first, before any write), push the tag, dispatch its publisher with the REST API and wait for that run; a failed publisher stops the phases after it |
| 4 launchers | `launchers` | attest the launchers, add the core's published binaries, compare the whole set with an existing release, write and attest `pairing.json`, verify the new attestations, upload a draft release |
| 5 Go | `go-tags` | push each Go module tag at the commit (refusing one on another commit), then `go get` every package of each from an empty module cache with Go's default proxy and checksum database |
| 6 publish | `publish` | every package tag is on the commit; the draft holds exactly what `SHA256SUMS` lists (the manifest checked against phase 4's digest); each attested file verifies for this tag and commit; `capsulectl/v0.1.19` verifies with the old repository name and the newest earlier release with the current one; then the draft is published, and immutable from then on |

Each publisher also checks its own package: it compares the version with its registry before the upload (a PyPI
file only completes a partial upload when its source check passes), and `publish-python.yml`'s `verify` job reads the
version back from PyPI after the upload and fails unless every file PyPI serves has the sha256 of the file the run built or,
for a file that does not rebuild byte for byte, a verified PEP 740 attestation naming this repository, the workflow and the commit.

On the tag, phase 0 also refuses a commit whose own `macos-bash3` job (skills.yml, a push, nightly or dispatched run on
main, or on the commit's release branch) has not finished green: a pull request runs that job only for some changes. Check it before you push the tag. If
its run was cancelled or failed, re-run that run (`gh run rerun RUN`, which keeps its commit even after `main` moved). If
it has no run, start one while the commit is main's head (`gh workflow run skills.yml --ref main`; on a release branch,
`--ref release/v<V>`). A commit can have
no macOS run at all once `main` has moved on; then it can't be released, and the next commit is tagged instead.

### If a run stops

Re-run the failed jobs **on the same tag**, never from a new commit. Phase 0 reads each package's registry
state and the publishers repeat it for their package:

A publisher's own run is re-run whole (`gh run rerun RUN`), never only its failed jobs: its check job's answer,
"publish" or "skip", is asked again that way.

| State of a package at `V` | Action |
|---|---|
| absent | publish |
| published from this commit (the source check matches) | skip |
| published from another commit, or not comparable | refuse: a person decides; the usual answer is `V+1` |
| PyPI: some files present | upload only the missing ones, each present file passing the source check |

The source check is per registry: crates.io's checksum or every unpacked file; PyPI's sha256 of each file (a
differing file is accepted only with a verified attestation naming this repository, the workflow and the commit);
npm's `dist.integrity` and `gitHead`; the GitHub release's reproducible assets and attestations. A defect in the
code or the workflow is fixed in a new version, never by moving a tag. A leftover draft is replaced.

A phase-0 dry run does not build the registry packages: each publisher builds and compares its own package
before it uploads, so a package that conflicts is found when its publisher runs (evidencebook#1628 tracks
moving that check ahead of the approval).

## A release cut on a release branch (actionstate#4485)

Not in use yet: the branch protection below has to exist first, and the first use is a dry run from a test branch.
No release is cut from a branch before that protection is set.

The workflow that runs the check is read from the pull request itself, so the check alone does not hold an edit
under `.github/`.

A company release may be cut on a protected `release/v<V>` branch, cut from a green commit of `main`, so that `main`
stays open. The preparation and pin pull requests target it, the module tags and the company tag are on it, and one
pull request merges it back. The checks that require `main` also take such a branch, when every commit since the cut
is one of (`release_plan.py`, `release-pr` for a pull request into the branch, `on-main` for a commit):

- **A fix of `main`, unchanged.** One per pull request. Its change is compared with the commits of `main` since the
  cut; a fix that had to be adapted is refused. `git cherry-pick -x` keeps the source in the message for readers.
- **The release's own preparation or pins,** compared with what the tooling writes from the commit's parent. A
  `go.mod` or `go.sum` moves only this repository's modules; goldens, report pages and the viewer page runtime are
  built files. A `CHANGELOG.md` may take added lines by hand (a version heading, a note), since the pull request is
  reviewed. **No line may be removed or reworded there:** change it in its fragment on `main` before the cut. The
  0.52.2 preparation (#4431) took "built with the viewer of this release" lines out by hand and would be refused.

`plan` also refuses the next release while the previous one, cut on a branch, is not merged back to `main`.

## First publish of a crate

crates.io has no pending trusted publisher, so a crate not yet on crates.io is published once by its owner.
The plan needs the owner's crates.io login listed as `owners` in the crate's entry of
`company-packages.json` before the release commit (it refuses a name taken by another owner).

1. From a clean checkout of the release commit: `cargo publish --locked --dry-run -p <crate>` in the crate's
   workspace (`engine/rust` for `capsule-engine`, `rust` for `actionstate-deal`), then the same without
   `--dry-run`, with a crates.io token that may publish new crates.
2. Post the `.crate` checksum on evidencebook#1628, then revoke the token.
3. On crates.io, set the crate's trusted publisher: repository `action-state-group/actionstate`, workflow
   `publish-rust.yml`, environment `crates-io`.
4. Re-run the release workflow's failed jobs on the same tag. Phase 2 passes, and phase 3 sees the crate published
   from this commit and skips it.

## Registry configuration

No registry token is stored in this repository. Trusted publishers name the workflow file and the environment, so
**renaming a publisher workflow breaks publishing until the registry is updated first** (`publish-rust.yml`, for
one, is named by crates.io; `release.yml` is named by the attestation identity).

| Registry | Package | Publisher entry |
|---|---|---|
| crates.io | `capsule-engine`, `actionstate-deal` (and the old `evidencebook`) | `action-state-group/actionstate`, `publish-rust.yml`, `crates-io` |
| PyPI | `capsule-engine`, `actionstate-deal` (and the old `capsule-evidencebook`) | `action-state-group/actionstate`, `publish-python.yml`, `pypi`; `actionstate-deal` starts from a pending publisher |
| npm | `@action-state-group/capsule-viewer` | `action-state-group/actionstate`, `publish-ts.yml`, `npm` |

## The launchers' release

The launchers' part of the company release is the one capsulectl release a person installs
(evidencebook#895 item 4): the `capsulectl` core and the launchers `capsulectl-book`, `capsulectl-deal` and
`capsulectl-actionstate` at the release's own version, the eight that were capsule-cli's (`capsulectl-contract`,
`-discover`, `-map`, `-settlement`, `-judge`, `-calibration`, `-presentation`, `-result`), the engine command and the
archives, in one `SHA256SUMS`. The core is capsule-evidence's published build, carried unchanged; all eleven
launchers are built here. The launchers stay plugins, which the core installs; nothing is compiled into the core. It is built by
[`scripts/release-build.sh`](plugin/go/scripts/release-build.sh), so a tag can be rebuilt with the same Go version
and compared against `SHA256SUMS`. A pushed tag or a published release never changes.

### Two versions, one core pin

- `vX.Y.Z`, the company release: the tag `actionstate/vX.Y.Z`, the version of the eleven launchers built here and of
  the archives and the engine command;
- the core's version `$CORE`, capsule-evidence's published `capsulectl/$CORE` release that `plugin/go/go.mod`
  requires.

What must match is the core pin: the plugin embeds the core it builds against, and the core compares the plugin's
`core_version` with its own version (capsule-cli#326). Every launcher in the release reports exactly `$CORE`. The
workflow refuses a `go.mod` that requires the core at anything but a published release tag (and a `replace`), and [`scripts/release-core-assets.sh`](plugin/go/scripts/release-core-assets.sh) refuses a launcher whose
handshake reports anything else and installs each launcher with the core. That script also checks each binary
against its release's `SHA256SUMS` and attestation (capsule-evidence's `capsulectl-release.yml`), then copies the
core and `capsulectl-$CORE.sigstore.json` into the release. The release set holds the same
pin ([docs/RELEASE-SET.md](docs/RELEASE-SET.md)).

The order is: capsule-evidence `capsulectl/$CORE` published, then the `go.mod` bump merged,
then `actionstate/vV` tagged at the merge commit that carries the bump. A tag at a commit whose `go.mod` requires a
pseudo-version is refused on every run and cannot be moved.

The pins move in one pull request: the requirement of `capsule-evidence/capsulectl` to `$CORE` in `plugin/go/go.mod`,
`deal/go/go.mod`, `report/go/go.mod`, `internal/plugin/go.mod` and `judge/go/go.mod`. [`scripts/check-core-pins.sh`](plugin/go/scripts/check-core-pins.sh) checks that the
modules agree on `$CORE`. The viewer's pin (the pages, `github.com/action-state-group/actionstate/report/viewer/go`)
is in `deal/go/go.mod` and `report/go/go.mod` (this check does not read it) and also in `internal/plugin/go.mod`, at
its own, older pseudo-version. The History card module is the vendored copy in `report/go/internal/book/assets/standard-history`, which
`release-build.sh` copies as it is, so when the viewer pin is bumped rebuild the module from the pinned commit
(`PYTHONPATH=src python3 -m capsule_viewer.standard_history.module_slot --bundle FILE` in `report/viewer`) and refresh
the files, and `SOURCE.txt` there, if any of the six files in the bundle differs byte for byte from the vendored copy.

A release's sealed deal records name it as their producer, `capsulectl-deal <version> (<commit>)`, and a shared copy
keeps a producer only in a fixed shape, so the workflow refuses any other version: `v<n>.<n>.<n>` with at most four
digits each, optionally followed by `-rc`, `-alpha`, `-beta` or `-dev` and up to three digits.

### Release notes

The release's notes text is the `notes` string in [`release.yml`](.github/workflows/release.yml) (the step "Upload the
draft GitHub release"). It says what the release carries (the core and the eleven plugins), which core they need, and
how to install and verify; what changed is read in `CHANGELOG.md` and the per-package changelogs. A paragraph on what a
reader of this release gains, in plain words (written with Sherlock), goes before "Install the core" in the pull
request that cuts the release, and the next release removes it. `notes` is a double-quoted shell string: use single
quotes inside it and no backticks or double quotes.

### What the release carries

Besides the binaries: `standard-history-vX.Y.Z.tar.gz` (the History card module's files, capsule-viewer's release
bundle vendored in `report/go`), unpacked beside the launcher so the core can read the files the handshake names;
`deal-view-vX.Y.Z.tar.gz` (the presentation modules `capsulectl-deal` offers, written by `deal/go/scripts/dealviewfiles`),
unpacked beside `capsulectl-deal`; `actionstate-view-vX.Y.Z.tar.gz` (the page module `capsulectl-actionstate` offers,
written by the launcher's own `presentation install`), unpacked beside `capsulectl-actionstate`; `deal-skill-vX.Y.Z.tar.gz` (the `skills/deal` tree); `admission-packs-vX.Y.Z.tar.gz` (the
compiled `asg/` admission packs with their catalog entries, each labelled `example`; no `demo/` pack); `capsule-engine-vX.Y.Z-{os-arch}`
(capsule-engine's command, built from the `capsule-engine/go` version `go.mod` pins; the name carries this release's
version, and `go version -m FILE` prints the engine's); and `pairing.json` with `pairing.json.sigstore.json`. The
workflow checks each archive against its handshake and the engine command with
[`scripts/check-engine-assets.sh`](plugin/go/scripts/check-engine-assets.sh) before it publishes.

### `pairing.json`

`pairing.json` (schema `actionstate-pairing/1`, written by [`.github/release_pairing.py`](.github/release_pairing.py)
from the build's own `SHA256SUMS` and the asset bytes) states, for a resolver, the company version, the tag and
commit, the signer identity of the release's own assets, the neutral core it carries (version, repository, signer,
bundle), and every asset with its sha256 and origin. The resolvers
(the install page, `examples/ard/setup.sh`, the release set) move to reading it in evidencebook#1628 step 5
(evidencebook#1297); until then none of them checks it. It has its own bundle and is not listed in itself.

### Verifying a release

From the downloaded assets: `sha256sum -c SHA256SUMS`, then the identities, each with no GitHub account:

- the core, built by capsule-evidence: `gh attestation verify capsulectl-$CORE-OS-ARCH --bundle
  capsulectl-$CORE.sigstore.json --repo action-state-group/capsule-evidence --signer-workflow
  action-state-group/capsule-evidence/.github/workflows/capsulectl-release.yml`;
- the eleven launchers, the engine command and the archives, built here (every launcher's `.sigstore.json` is the same bundle): `--bundle capsulectl-book-vX.Y.Z.sigstore.json
  --repo action-state-group/actionstate --signer-workflow action-state-group/actionstate/.github/workflows/release.yml`
  (the same bundle is also published as `capsulectl-deal-vX.Y.Z.sigstore.json` and
  `capsulectl-actionstate-vX.Y.Z.sigstore.json`; the deal one keeps the name evidencebook-deal's releases used);
- `pairing.json`, signed on its own: the same command with `--bundle pairing.json.sigstore.json`;
- **an old release**, `capsulectl/v0.1.19` and earlier, keeps the identity it was signed with: `--repo
  action-state-group/evidencebook --signer-workflow action-state-group/evidencebook/.github/workflows/release.yml`
  (`v0.1.20` and later were built after the rename and name `actionstate`). Every `release.yml` run verifies `v0.1.19`
  this way before it publishes, so a rename never silently breaks the old attestations.

Every launcher's `cli-plugin-metadata` reports exactly `$CORE` as `core_version` (install the core and each
launcher from the downloaded assets, with no mismatch override).

## The Go modules

A Go release is the pushed tag itself; `release.yml` pushes it in phase 5, after every registry publish, because the
Go proxy keeps a tag for good. It refuses a tag that exists on another commit. When every tag is in place, it runs
`go get <module>/...@v<V>` for each module in a new module with an empty module cache and Go's default proxy and
checksum database, so that what a module requires is fetched too (actionstate#3577), and the release is not published
if one fails. To check by hand, from an empty directory and module cache, through
proxy.golang.org only, with every setting that would skip it or sum.golang.org cleared:

```bash
cd "$(mktemp -d)" && go mod init probe && GOENV=off GOFLAGS=-modcacherw GOPROXY=https://proxy.golang.org,direct GOSUMDB=sum.golang.org GOPRIVATE= GONOPROXY= GONOSUMDB= GOMODCACHE="$PWD/mod" go get github.com/action-state-group/actionstate/report/go/...@vX.Y.Z
GOENV=off GOFLAGS=-modcacherw GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org GOPRIVATE= GONOPROXY= GONOSUMDB= GOMODCACHE="$PWD/proxy-only" go mod download -json github.com/action-state-group/actionstate/report/go@vX.Y.Z
```

The first command is what a consumer does, and may fall back to the repository itself. The second asks the proxy alone,
from a second empty cache. Run both for each module, each module in its own directory. Both must succeed, verified
against sum.golang.org, and the second's `Origin.Hash` must equal
`git rev-parse report/go/vX.Y.Z^{commit}` (for an annotated tag, `git ls-remote` shows the tag object first).
A bad Go release is withdrawn only with a `retract` directive in a later version.

### The engine module alone

Between company releases, [Release · engine](https://github.com/action-state-group/actionstate/actions/workflows/release-engine.yml)
creates one `engine/go/vX.Y.Z` tag and publishes nothing else (actionstate#3199). Add the version's
`engine/go/CHANGELOG.md` entry, merge it, wait for `engine result` on main, then run the workflow from `main` with the
tag and that commit's full SHA; a reviewer of the `engine-go-release` environment approves it. It refuses a commit that
is not on main or has no successful `engine.yml` run on main of its own (re-run a cancelled one), a version not above the newest engine tag or
already held by a company tag, and a major version of 2 or more (a new module path). It then fetches the module through
the proxy and the checksum database. An engine-only tag uses up that version for the company release: the next one takes a
version above it, since a company release refuses an engine/go tag that already sits on another commit. A company tag push shares its concurrency group, so the two never run at once. It also refuses to run while the
`engine-go-release` environment is missing or lacks its reviewers: GitHub would create the environment unprotected.

`engine/go/CHANGELOG.md` has the version's entry (its pack and definition lists come from the diff of
`engine/go/packs/*/PROVENANCE.json` and `portedDefinitions` since the last tag). Before the tag, `engine go` is
green on the commit, and the Python side of the shared vectors (`engine vectors`, nightly and on a push to main when its
inputs change) has a green run at or before it. While on v0: a new pack version, a new ported definition or an API
change is a minor bump; a fix that brings Go into agreement with the Python reference at the same (id, digest), or any
other fix that leaves the vectors' expected results unchanged, is a patch; a change in what an already-ported
(id, digest) means needs a new definition version with a new digest, or a retirement in
`engine/python/capsule_engine/guards/wickets/retired.py` on both sides.

## The viewer's packages

The viewer is released with the rest of the company packages by the one company release above (evidencebook#1628): Release ·
Prepare with `company`, merge, and a maintainer pushes `actionstate/v<V>`. This section keeps what is specific to the
viewer's two packages; their paths are under `report/viewer/`, and commands run from there:

- the TypeScript package `@action-state-group/capsule-viewer` (`ts/`), tagged `report/viewer/ts/v<V>` and published by
  [`publish-ts.yml`](.github/workflows/publish-ts.yml) (environment `npm`);
- the Go module `github.com/action-state-group/actionstate/report/viewer/go` (`go/`), tagged
  `report/viewer/go/v<V>` by the company release's phase 5.

A viewer release `V` is both, on the commit that ships the page runtime built from the same `ts/`. The runtime states `V`
as its viewer version, so the version a report page names is the release's. The design is that the Go module's runtime is the same
bytes as the npm package's (publish-ts builds with the recorded commit as its pin). The old standalone flow (Release · Prepare, Release · Tag, Release · Go in the
capsule-viewer repository, and the `ts/v*` and `go/v*` tags) is closed, and its workflows are not in this repository.

### What a viewer release needs

1. **The version stamp.** `viewerVersion` in [`ts/src/viewer-build.ts`](report/viewer/ts/src/viewer-build.ts) equals
   `ts/package.json`'s version (`npm run check`, in `ts/`, fails until it does), and the receipt goldens that embed it are
   regenerated (in `ts/`: `npm run goldens:pages`, and `UPDATE_GOLDENS=1 npx vitest run test/receipt-deal-v1-text.test.ts`). A
   dependency bump of `@action-state-group/agent-action-capsule` or `@action-state-group/cll` sets `verifierVersion` or
   `cllVersion` there the same way. The [CHANGELOG](report/viewer/CHANGELOG.md) entry comes from a fragment in the repository's `changelog.d/` that starts
   with `<!-- changelog: report/viewer/CHANGELOG.md -->`.
2. **The page runtime, once per release.** On a clean checkout, from `report/viewer`, run
   `CAPSULE_VIEWER_RELEASE=<version> scripts/pageruntime.sh --write` and commit the refreshed `go/pageruntime` and
   `go/emitter/runtime-style-hashes.txt`. The build refuses a value that is not `ts/package.json`'s version, and this is
   the only refresh of the release: nothing refreshes after other merges. If the refresh ships a name listed in
   `NOT_YET_SHIPPED` in `ts/test/emitter-iife.test.ts`, drop it there in the same pull request (the runtime's contract
   test fails until you do), and commit that edit before the refresh: it changes the `ts/` tree the runtime records.
3. **The check.** [`scripts/go-release-check.sh`](report/viewer/scripts/go-release-check.sh) `<version>` on the commit to tag
   (`--dry-run` on a release branch before it is on `main`). The company release's phase 1 (`viewer-check`) runs it,
   with `--dry-run` for a manual or pull-request run, and approval waits for it.
4. **Publish.** `publish-ts.yml` builds the package with a page runtime staged from the tag's own `ts/`
   (`pageruntime.sh --stage`), states the release to the build (`CAPSULE_VIEWER_RELEASE` from `package.json`'s
   version), compares a version npm already has with the rebuild (the same files skip the upload, different files are
   refused), runs the same `npm run check` as CI including a packed-consumer
   import, and uploads through OIDC trusted publishing. It builds with the page runtime's recorded commit as its pin
   (`go-release-check.sh --print-pin`, as `CAPSULE_VIEWER_PIN_COMMIT`), so the npm bundle and the Go module carry the
   same runtime bytes, and it refuses a `ts/` tree the record was not built from. The Go module is a tag: the company release pushes it in phase 5 and
   fetches it through the proxy.

If a publish fails after the tag exists, [If a run stops](#if-a-run-stops) says what to re-run. While a company
release waits on a publisher that failed or was cut off, `gh run rerun RUN` on that run (the whole run, not `--failed`,
which keeps the old decision to upload) within 30 minutes is enough: the release follows the new attempt. All publishers of a release share that job's time limit (360
minutes), which can end the wait sooner; after it, re-run the release's failed job ([If a run stops](#if-a-run-stops)). A
defect in the code or the workflow needs a new version: a re-run uses the tagged commit again.

### Module tags ahead of a release

A released `go.mod` takes this repository's published modules by tag: `plan` refuses a commit version, because
proxy.golang.org gives up fetching a commit of this repository (actionstate#3491). A module that needs a new
sibling is therefore tagged ahead, with `release-engine.yml` (run on `main`; a reviewer of `engine-go-release`
approves), in the dependency's order, at the version the prep pull request set:

1. Merge the prep pull request, then tag `report/viewer/go/v<V>` at its merge (refresh the page runtime in the prep
   pull request: the tag runs `go-release-check.sh`).
2. Merge the pin pull request for `deal/go`, then tag `deal/go/v<V>` at its merge.
3. Merge the pin pull request for `report/go`, then tag `actionstate/v<V>` there.

For each module tag, whoever merged the commit to tag runs the workflow and sends the run's link to the
coordinator, a reviewer of `engine-go-release`, who checks the tag name and commit and approves it.

The release accepts an earlier module tag only when the module (and the root `LICENSE` it carries) is byte for byte
the same at the release commit (`release_plan.py tag-accepts`); a change to it after its tag needs the next version.

### The viewer's Go module

`report/viewer/go/v<version>` is pushed on a `main` commit whose CI passed, by `release-engine.yml` ahead of the company
release or else by the company release itself, after
[`scripts/go-release-check.sh`](report/viewer/scripts/go-release-check.sh) `<version>` passes on it (phase 1's `viewer-check` runs it; on a
dry run `--dry-run` skips the check that the commit is on `main`). The version is fetchable as soon
as the tag exists, so a bad release can only be withdrawn with a `retract` directive in a later version. The check
(content, not a tag: no `ts/v<version>` tag is read) refuses the commit unless it is on
`origin/main` (`--dry-run` skips this on a prepared branch), `pageruntime.TsTree` is
HEAD's `ts/` tree, `pageruntime.Release` and the runtime's `viewerVersion` are
`<version>`, `scripts/pageruntime.sh --release` rebuilds the runtime from HEAD's `ts/`
byte for byte, and the module's vet and tests pass.

The company release attests its downloadable assets and `pairing.json`, not the page runtime, whose bytes the Go
module's checksum fixes.

If the check or the release refuses a Go tag after it exists, the module version still exists. Release the next
version as a full viewer release, with a `retract` of the refused version in `go/go.mod`.

The module ships the page runtime as built (`go/pageruntime`). Pull requests
do not commit it (#623): CI builds one from a pull request's tree for its
tests (`scripts/pageruntime.sh --stage`), so parallel `ts/` pull requests do not
conflict on it. `main` is not refreshed after a merge: the committed runtime is
refreshed once per release, by the release flow (asg-agent-team-ethan#1553), and
between releases it is older than `ts/`. `scripts/pageruntime.sh` (the plain check
CI runs on `main`) still passes then: when `pageruntime.Commit` is no longer an
ancestor (a squash dropped it), it rebuilds at the newest commit whose `ts/` tree
is `pageruntime.TsTree` and compares byte for byte. `scripts/pageruntime.sh
--release` is the release check (`scripts/go-release-check.sh` runs it): the
record must be for HEAD's `ts/` and the runtime must be the build of HEAD stating
the recorded `Commit`. `scripts/go-release-check.sh --print-pin` prints that
`Commit` for the npm build (`CAPSULE_VIEWER_PIN_COMMIT`). The page says "plus unreleased
changes" unless the release flow states the release: it builds with
`CAPSULE_VIEWER_RELEASE=<version>` (refused when it is not `ts/package.json`'s
version; `pageruntime.go`'s `Release` records it, every later rebuild reuses it,
and `go-release-check.sh` requires it to be the released version). The build reads no
`report/viewer/ts/v<version>` tag: only the old `ts/v<version>` tag states a release by itself, for builds already
published under it.

### Pinning a viewer release

Go consumers pin `report/viewer/go v<version>` (the module
`github.com/action-state-group/actionstate/report/viewer/go`); npm consumers pin `<version>` of
`@action-state-group/capsule-viewer`. Both carry the same page runtime. capsulectl embeds the runtime through
`report/go`, which is part of the same company release, so the viewer's version is whatever the company release's
commit holds. The Go checksum database fixes the module's hash for the tag, and passing `pageruntime.IIFE` with
`pageruntime.SHA256` as the emitter's `CoreRuntimeSHA256` makes the emitter re-check the runtime against its digest on
every page it builds.

## Final releases of the old names

The old names (the crate `evidencebook`, PyPI `capsule-evidencebook`, the old Go prefixes and the `capsulectl/v*`
releases) each get one pointer release naming their successor. They are outside the company release and outside
`release.yml`: they are cut from a protected `deprecate/<name>` branch that is not on `main`, which the normal guards
refuse (`release.py check` and `publish-rust.yml` require the commit to be an ancestor of `main`). The PyPI and crate
branches are cut from the old tag (`python/v0.1.0`, `crates/evidencebook-v0.0.27`), each Go branch from the base
`docs/design/module-paths.md` section 4 names; a branch carries the copy of `release.py` and the workflow of the commit
it is cut from, so its deprecation commit also adds the guard exception (a commit on the protected `deprecate/<name>`
branch is accepted, any other not on `main` is not) and, for the old `capsulectl/v*` prefix, removes the push trigger
of that tag's workflow. The per-branch tasks are listed on evidencebook#1628. `main`'s rule never changes. While those
branches do not exist, the crate `evidencebook` and the Python package are still released the old way, by Release ·
Prepare and Release · Tag (which read [`.github/releases.json`](.github/releases.json)). That path does not fold the
changelog fragments: run `python3 .github/changelog_fragments.py fold` yourself on the release branch and commit its
result before opening the pull request.

### After the first `actionstate/v*` release

Once that release exists and its phases are green, a maintainer does these, in this window (each is a separate
repository, so none is part of `release.yml`):

1. **capsule-cli#900** (README only, head `aee850f05d102d1f790f911e3b5f6ca2985b3a0d` when reviewed; record
   <https://github.com/action-state-group/capsule-cli/pull/900#issuecomment-7977021120>): merge it with the guarded
   squash command naming `-R action-state-group/capsule-cli` and `--match-head-commit` with the head at merge time.
   Its text sends readers to this repository's releases for all eight plugins: the company release builds, attests and
   lists all eleven launchers, so open the published release and check the eight are in it before merging.
2. **capsule-engine**: its corrected deprecating Go tag `go/v0.10.1`, naming `actionstate/engine/go`, and the README
   line that still says evidencebook, through the approved brief unarchive of the repository (unarchive, push the
   commits and the tag, archive again).
3. **Deprecating Go finals** still owed for capsule-viewer `go/v0.43.x` and capsule-cli `v0.1.21`
   (the `deprecate/<name>` branches above); the archive table is on evidencebook#1290.

The release set, one manifest of the versions that belong together, is described in
[docs/RELEASE-SET.md](docs/RELEASE-SET.md); its tag `release-set/vN` starts no workflow.

## Safeguards

- **Guard.** `release.py check` (the old names) and `release_plan.py entry` (company packages, run by every
  publisher) refuse a tag from another package, a version that differs from the manifest, and a commit that is not on
  `main`.
- **Environments.** `crates-io`, `pypi` and `npm` accept deployments only from their per-package tag prefixes, so a job
  started from a branch or another tag cannot upload. `capsulectl-release` and `capsulectl-release-candidate` accept only
  `actionstate/v*` and `actionstate/v*-*`, and approve the whole run.
- **Tags.** Only maintain and admin roles can create `actionstate/v*`. Nobody can move, update or delete a company tag, a
  package or Go module tag or an old `capsulectl/v*` tag. The release workflow pushes the per-package tags itself.
- **Immutable releases.** Once published, a release's assets, the crate's and the launchers' included, cannot be
  replaced or removed.
- **Withdrawal.** A PyPI version can be yanked but never re-uploaded, crates.io likewise, npm is deprecate-only: a fix is
  a new version.

## Repository settings

The `engine-go-release` environment (deployments from `main`, the same reviewers) must exist before the first engine
tag; `plugin/go/scripts/release-settings.sh --apply` makes it.

[`plugin/go/scripts/release-settings.sh`](plugin/go/scripts/release-settings.sh) applies the two release environments, the
two tag rulesets and immutable releases. A repository admin runs it with `--apply`; without an argument it prints what it
would set, and `--show` prints what GitHub holds. It derives every tag prefix from `company-packages.json` and
`releases.json`, so a new package is covered by listing it there. Rulesets created for the old `capsulectl/v*` tags stay
as they are.
