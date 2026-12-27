<!-- SPDX-License-Identifier: Apache-2.0 -->
# The release set

One file names the exact versions of our shared components that belong together. A product pins that one file's version, which is
its one pin: the `capsulectl` entry is the release the product installs, and the other entries are what that release and its
checks contain. The places where a product's own files repeat a component's version are not separate choices; the check below
compares each with the set and exits 1 when one differs. A product's CI fails on drift only if it runs the check.

The set is [`release-set/release-set.json`](../release-set/release-set.json); its format is
[`release-set/schema.json`](../release-set/schema.json); the check is
[`scripts/release_set_drift.py`](../scripts/release_set_drift.py), a CI tool (not a product decision path) that needs only
Python 3. It lives in this repository; other products run the same script against their own pin file.

## What a set carries

A set has an integer version `release_set`, its `components`, and `packs`.

| Component | What it is |
|---|---|
| `capsule-cli` | capsule-cli's release (`vX.Y.Z`): in sets 1 to 5 the neutral core, from set 6 the presentation and result plugins (the core is the `capsule-evidence-capsulectl` entry, see below); no entry in a company release set (below) |
| `capsulectl` | the release this repository builds (`capsulectl/vX.Y.Z`) with the plugins, and the assets it ships (capsulectl, the book and deal plugins, from v0.1.15 the `capsulectl-actionstate` rules-check launcher, the engine, the skill and module archives), each with its sha256: the one release a product installs. The presentation plugin (`capsulectl presentation`) is not in it: a product that builds pages takes it from the set's `capsule-cli` release, by that entry's digest. In a company release set, see below |
| `capsule-engine` | the capsule-engine Go module the release's engine binaries are built from. A company set from set 13 also states `engine_version` (below) |
| `capsule-viewer-go`, `capsule-viewer-ts` | the capsule-viewer Go module and the TypeScript page runtime |
| `capsule-emit-go`, `capsule-evidence-go` (from set 5), `checkpointed-local-log-go` | the Go modules the products link |
| `gate` | the agent-action-capsule Go module that holds the one Result gate (`evidenceresult`), as a commit on its `main` |
| `packs` | the products' pack catalog, not a shared component: the commit and sha256 of its `packs/catalog.json` and each pack's `definition_digest` from that catalog. The catalog lives at `packs/catalog.json` in this repository, and the entry names this repository (from set 6; sets 1 to 5 name the archived `evidencebook-skills` repository) |

An entry is one of two things, always an exact commit and never a moving reference:

- a released `tag` and the full `commit` it names. `"release": true` says the tag must also be a published, non-draft GitHub
  release, and `assets` lists its files with their sha256; `npm` lists files of a published npm package version, whose
  `gitHead` must be the commit (the viewer's page script is checked this way); or
- no tag, for a component that has none: the full `commit` and `"branch": "main"`, which only names where the commit must be
  reachable from (it must be the head of that repository's `main` or an ancestor of it); the manifest never follows the branch.

Entries that a Go binary links name `go_module` and `go_version`, so the binary's own build information can be compared with
them. The version is bound to the source: a tag entry's is its tag's version (`go/v0.9.0` carries `v0.9.0`), and a no-tag
entry's is a pseudo-version ending in its commit. Third-party tools (Goose, the ACP adapter) are not in the set; each product
pins them separately.

The pack digests come from the one existing catalog; the set records them only so the check can compare, and the catalog stays
the single source.

A set must carry what each check needs, so a manifest cannot pass by leaving one out: every component a Go binary links names its
exact `go_module` and `go_version`; `capsule-cli`, `capsulectl` and `capsule-evidence-capsulectl` are `release: true`; in a set without `capsule-evidence-capsulectl` (sets 1 to 5) `capsule-cli` and `capsulectl` carry one version number, in a set with it each has its own (evidencebook#1950, Steven's ruling u1669) and the core pin below is the check; an asset two entries both list has one digest; `capsulectl` lists the core (sets 1 to 5), book, deal and engine binaries (and, from v0.1.15, the `capsulectl-actionstate` launcher) for
linux-amd64, linux-arm64 and darwin-arm64, and `capsule-cli` lists the presentation plugin's for the same; `capsule-viewer-ts` names its npm package and the page script's digest
(`dist/history-view.iife.js`). The committed manifest never has a `resolved` member; only a resolution writes one.

`capsule-engine.engine_version` is the version of `github.com/action-state-group/actionstate/engine/go` that the release's
binaries are built with (actionstate#3698). `go_version` stays the old repository's tag, and the release's own version does
not say which engine was built: v0.47.0 built v0.46.0. A company set states it from set 13; no other entry carries it.

- `release_set_cut.py` writes it from the `engine/go` pin of `plugin/go/go.mod` at the release commit. It refuses when
  `engine/go` at that commit differs from the tag `engine/go/<pin>` in any file but its `CHANGELOG.md`: release the engine,
  move the pin and cut the release again.
- `manifest --online` requires every released binary that links the engine (capsule-engine and the actionstate, book and deal
  plugins, on every platform) to link exactly that version, and each of this machine's own binaries to print the version
  stated for it with `--version` (the engine's for capsule-engine, the release's for a plugin). A download whose sha256 is
  not the set's is never run.
- `artifacts` requires the same engine of what is installed; a component's build may link a newer one.

The set's **digest** is the sha256 of its canonical JSON (sorted keys, no spacing, without `resolved`), the same for the file in
the repository, the copy a release carries and a resolved copy.

## Cutting a set

A release-set pull request in this repository edits `release-set.json` to released tags (and the commits of components with no
tag), and the check below passes in its CI. The tag `release-set/vN` and its GitHub release (carrying `release-set.json`) are
cut once per batch, after the combined flow passes from the set and the change has been reviewed. The release is created with
`--latest=false`, so the repository's Latest stays the binaries. A set already cut is never edited: the next version is the next number.

A published release here is immutable, so the release is never made by hand. Push the annotated tag at the reviewed commit,
then run `scripts/release-set-publish.sh COMMIT NOTES_FILE`: it creates the release as a draft, downloads the asset back,
compares its name, bytes and `release_set` with the manifest at that commit, publishes only then, and checks that
`resolve --release` returns the set.

The pull request that makes a set runs the ARD demo's tests with the new set's History script before the tag: the chat's
words and the page's must say the same (`skills.yml`'s `ard-demo` job takes the script from `release-set/release-set.json`;
by hand, `examples/ard/release_set.sh viewer release-set/release-set.json DIR` and `ARD_VIEWER_SET=DIR` for pytest).

## The check

`python3 scripts/release_set_drift.py <command>`. Exit 0: everything compared is equal. Exit 1: something differs or the file is
invalid. Exit 2: something could not be read, so a check never passes without comparing.

| Command | Does |
|---|---|
| `manifest [FILE]` | validates against the schema and its rules; `--online` also reads every entry live: the tag exists and names the commit; a `release` entry is a published release whose assets are present with the sha256 GitHub computed from their bytes (downloaded and hashed where GitHub gives none); an npm file equals the published package's; a no-tag commit is on `main`; the `go.mod` at the `capsule-cli` commit requires the set's Go modules at the set's versions; and the packs equal the catalog at the set's commit (its sha256 and every listed `id` to `definition_digest`) |
| `resolve --release OUT` | reads the numerically greatest published `release-set/vN` (across every page of releases) once, refuses a manifest that does not say that number or is invalid, and writes it to `OUT` with the tag's commit and the manifest's sha256 |
| `resolve --main SET OUT` | reads each repository's `main` once (two components of one repository get one commit) and writes the same shape: each entry a full commit on `main`, `go_module` kept, the packs read from the catalog at the new commit |
| `pins SET PINS [--root DIR]` | compares a product's own files with the set (see below) |
| `artifacts SET FILE... [--pins PINS]` | compares installed assets and npm files by sha256, and Go binaries by their module versions (`go version -m`): a binary must link at least one module the set names and every one it links must match (a resolved `main` set accepts any pseudo-version of the commit); a replaced module fails; a file that is neither a listed asset nor a Go binary exits 2. With `--pins` the product's set pin is checked too, and a component's binaries may link newer modules (below) |
| `pack SET PRINTED.json` | compares a compiled pack, as `capsule-engine pack compile SOURCE --out DIR` (engine/go) prints it (`pack_id`, `definition_digest`; an after-the-fact summary carries `pack_source_digest` instead and exits 2), with the set's packs |

### The two ways a run resolves

Our own CI runs follow `main` (a product never builds our components from checkouts; it installs a release); installs for people
outside follow the latest published release; published artifacts keep exact pins. Each way resolves the set **once**, writes the result to one file, and
every later step (checkout, build, install, verify) reads that file, so the parts cannot drift apart inside a run:

- outside installs: `resolve --release`, then fetch assets and sources at the commits and digests in that file;
- our own CI runs: `resolve --main` before any matrix job expands, with its output passed to every job.

A `--main` resolution is a test run's reading, never a pin: its output is not committed, not published, and not a set.

Then `artifacts` and `pins` run on the resolved file, comparing what was actually built or installed, not what was asked for.
Committed pins (release workflows, `go.mod`) are compared with the tagged set.

### A product's pin file

A product keeps one JSON file for `pins`:

- `set_pin`: the one file that names the set version and the set's digest, with the patterns that read both (`pattern`, and
  `digest_pattern`, which is required);
- `pins`: each place a component's version lives, read from a `go.mod` (`kind: gomod`, `module`; a `replace` of that module fails)
  or by a regex in any file (`kind: regex`, `pattern` with one group), each equal to the set's entry (`field` defaults to the Go
  version or the tag). A floating value (`latest`, `main`, a branch name) is not equal to a tag, so it fails; a moving reference
  is named as such. A pin file with no `set_pin` or no `pins` exits 2: it would compare nothing. What the build actually selected
  is read by `artifacts` on the built binaries, not by `go.mod`;
- `install_globs` and `component_names`: every file matching a glob that mentions one of our components must be read by a pin or
  listed in `ignore` with a reason, so an install entry nobody declared fails instead of being skipped; and no install file,
  whatever it pins and whether or not it is ignored, may carry a moving reference on a line that is not a comment (`releases/latest`, `@main`, `refs/heads/`,
  `/archive/main`; and `latest` on a line that names one of our components, or a `git checkout`/`switch` of `main`, or a `git clone -b`/`--branch main`, anywhere in a file that names one; plus the
  product's own `moving_patterns`). These patterns are a
  best-effort scan of lines no pin reads; the pins themselves are the positive check. A file that cannot be read exits 2;
- `vendored`: name globs and package markers, plus the sha256 of every file the set itself ships (assets and npm files, any file
  name); a file matching any of them is a vendored copy of a component and fails, unless it is listed in `allowed_copies` with
  its `source_commit` and its `sha256` (a spec or fixture copy, such as capsule-cli's contract cases) and still has that
  content. A copy that is renamed, edited and carries no marker is not found by this check.

### A component's own pin file

capsule-cli is itself in the set, and this repository builds `capsulectl`, which is too. Both are built from the set's Go
modules, so their main moves to a newer module before any set can carry it. Their pin file says `"component": "capsule-cli"`
or `"component": "capsulectl"`, and then each `gomod` pin passes when it equals the set, or when it is newer by semantic
version, `go list` accepts it from the source repository (which checks a pseudo-version's base and timestamp) and its
commit is on that repository's `main`, or is the one that repository's own tag of a plain `vX.Y.Z` names (a patch release
tagged beside `main`; not for a module on its renamed path, which is not compared with the set's version). No other
component name is accepted. A version behind the set, a replaced module, one module required at two versions, a branch
name, a missing or different tag, or a pseudo-version or prerelease whose commit is off `main` exits 1; a lookup that
cannot be read exits 2.
Each `gomod` pin names its own component's `go_module`, with no `field`, and the set is the manifest file as a release
publishes it (a `resolve` output is refused). `artifacts --pins` applies the same rule to the modules a built binary links;
where the set states `capsule-engine.engine_version`, the engine a binary links must be that version or, in this mode, a
newer one on `main` (or a tagged release); a listed asset still needs its sha256. Regex pins and the other products stay strict. This mode needs `go` and `git` as well
as Python.

Because a component may run ahead of a set, the cut holds it: `manifest --online` fails unless the `go.mod` at the set's
`capsule-cli` commit requires each Go module it builds with (viewer, emit, checkpointed-local-log, the gate) at the set's
version, and `plugin/go/go.mod` at the set's `capsulectl` commit requires the set's capsule-cli, capsule-engine, viewer, emit,
checkpointed-local-log and gate modules at their versions (the Collector's module is not one capsulectl builds with). In a set that carries `capsule-evidence-capsulectl` (below), `capsule-emit-go` is compared only where a builder's `go.mod` still names it, since both builders moved to `capsule-evidence/go`; the cut also requires `plugin/go/go.mod` to name the core. The engine and the viewer on their paths in this repository (`actionstate/engine/go`, `actionstate/report/viewer/go`) are not compared by version: the required commit must be on this repository's `main`.

### This repository's own pins

[`release-set.pin`](../release-set.pin) and [`release-set-pins.json`](../release-set-pins.json) hold `plugin/go/go.mod` and
`report/go.mod` against the set. [`scripts/check-release-set.sh`](../scripts/check-release-set.sh) reads the manifest from the
pinned set's release and runs `pins`, or with `--artifacts FILE...` runs `artifacts`: the Release set workflow runs the pins on every pull request,
and the capsulectl release dry run and the release run both, over the built binaries and the core copied from the release `plugin/go/go.mod` requires (capsule-evidence's core from set 6; capsule-cli's before).

## Set 6

Set 6 is set 5 with two changes, both made before it is cut or published, so it was completed in place
(evidencebook#1928, #1987):

- The `packs` entry moved from the archived `evidencebook-skills` repository to this one: repo `action-state-group/evidencebook`,
  commit `62cddff06fd9`, a commit on `main` whose `packs/catalog.json` is byte-identical to set 5's `catalog_sha256`, so the 17
  pack ids and digests are unchanged. `scripts/release_set_drift.py` reads the packs from the repository the entry names, so
  from this set `resolve --main` and the drift check see a pack change made here.
- The components are the released graph of `capsulectl/v0.1.16` (evidencebook#1950): `capsulectl` at `capsulectl/v0.1.16`
  (`3596e74f91`), the core as its own entry `capsule-evidence-capsulectl` at `capsulectl/v0.1.18` (`9550e589d7`, capsule-evidence's
  release, with the three core binaries), `capsule-cli` at `v0.1.17` (the presentation and result plugins, no longer the core),
  `capsule-viewer` Go and TypeScript at `v0.41.0`, `capsule-evidence/go` at `go/v0.8.1`, `capsule-emit/go` at `go/v0.7.1`,
  `checkpointed-local-log/go` at `go/v0.9.0`, the gate at `go/v0.31.0` and the engine at `0d2596332441`. Each is what
  `capsulectl/v0.1.16`'s `go.mod` requires, and `manifest --online` reads every entry live.

An installer (`examples/ard/setup.sh`) takes the core from the set's `capsule-evidence-capsulectl` entry and checks its digest
against the set; the plugins, views and engine come from the `capsulectl` entry at its own version. A set without that entry (sets
1 to 5) still takes the core from `capsule-cli`'s release. `examples/release-set.pin` names the checker's commit
(`tool_commit`, which must accept a set that carries the core entry) and, once set 6 is published, its number and digest.

## Set 7

Set 7 is the released graph of `capsulectl/v0.1.19` (evidencebook#2184), so the viewer it pins reads `standard_history/6` cards
(a History card page opens on the release set-up) and carries the named-UTC ruling. Set 6's viewer, `v0.41.0`, reads only
`standard_history/1` to `/5`. `capsulectl` is at `capsulectl/v0.1.19` (`dd08d8595729`), the core `capsule-evidence-capsulectl` at
`capsulectl/v0.1.21` (`76ae741ee494`), `capsule-cli` at `v0.1.20` (`3f427830de7e`), `capsule-viewer` Go and TypeScript at `v0.43.0`
(the latest published), `capsule-evidence/go` at `go/v0.10.0`, `checkpointed-local-log/go` at `go/v0.10.0`, the gate at `go/v0.32.0`
and the engine at its tag `go/v0.10.0` (set 6 named a commit on `main`). `capsule-emit/go` stays at `go/v0.7.1`, the Collector at its
set 6 commit, and `packs` is set 6's entry unchanged. Each version is what the `go.mod` files of `capsulectl/v0.1.19` require.
`examples/release-set.pin` moves to set 7 (its number and digest) in a later pull request, once `release-set/v7` is published.

## Set 8

Set 8 is set 7 with one change: `capsule-viewer-ts` is `0.43.1`, the first npm release from this repository
(`report/viewer/ts/v0.43.1`, `0ed94052d102`), whose `capsule-viewer-words amount` takes the two amounts the ARD demo compares
(evidencebook#2709). Every other entry and `packs` are set 7's; `capsule-viewer-go` stays at `v0.43.0`, which `capsulectl/v0.1.19`
links.

## Sets 9 and 10

Set 9 was never usable: its release went out with the asset misnamed and was removed at once, and on this repository a
published release's tag name cannot be used again, so `release-set/v9` is a tag with no release. Set 10 carries the same
manifest under the next number.

## Running a set before it is published

A set is cut after the combined flow passes from it. To run the ARD set-up from a set that is not published yet, name the file:
`ARD_RELEASE_SET_FILE="$HOME/next-release-set.json" ~/ard-demo/evidencebook-skills/examples/ard/setup.sh`
(release path only; the set-up says which file it used). Keep the file outside `~/ard-demo`: the set-up moves its checkouts
to `main` before it reads the file.

## A company release set

From the first company release (`actionstate/vX.Y.Z`, [one-release.md](design/one-release.md) section 2.6), a set differs:

- `capsulectl` is `action-state-group/actionstate` at the tag `actionstate/vX.Y.Z`, and lists all eleven launchers
  (`book`, `deal`, `actionstate`, `contract`, `discover`, `map`, `settlement`, `judge`, `calibration`, `presentation`,
  `result`) and the engine, for every platform;
- there is no `capsule-cli` entry: the company release builds its launchers itself;
- `capsule-evidence-capsulectl` is required, and is the core.

`manifest --online` also reads the release's `pairing.json` and fails when its tag, commit, core or any asset's sha256
differs from the set. Sets already cut keep their tags and the rules above.

The next set is written from that file, once its signature is verified:

```bash
gh attestation verify pairing.json --bundle pairing.json.sigstore.json --repo action-state-group/actionstate \
  --signer-workflow action-state-group/actionstate/.github/workflows/release.yml --source-ref refs/tags/actionstate/vX.Y.Z
python3 scripts/release_set_cut.py pairing.json release-set/release-set.json --out next.json
python3 scripts/release_set_drift.py manifest next.json --online
```

The script takes `capsulectl` and the core from `pairing.json` and copies every other entry and the packs from the
previous set, so move by hand those the release moved; the exception is `capsule-engine.engine_version`, which it writes
(above). It cuts and publishes nothing.

## The core pin (from set 6)

A set that carries `capsule-evidence-capsulectl` (the module `github.com/action-state-group/capsule-evidence/capsulectl`, tag
`capsulectl/vX.Y.Z`, release assets the core binaries `capsulectl-vX.Y.Z-OS-ARCH`) is a set whose capsulectl core is capsule-evidence's own
release. The capsulectl release then has its own version number, which no longer matches capsule-cli's or the core's. What is checked
in its place is the core pin: capsulectl's `go.mod` at the commit the set names must require `capsule-evidence/capsulectl` at the set's
version (the cut requires equality, as it does for every other set module; a build between sets may run ahead of the set, as every component's pin may), the pin file's `capsule-evidence-capsulectl` pin is held to the
set once the set that carries it is pinned (equal, or, for a build between sets, newer, as for every component pin; until then it is skipped, `optional`), and `capsulectl` no longer lists the core binary while
`capsule-cli` also lists `capsulectl-result`. The release workflow and `release-core-assets.sh` check each launcher's handshake
`core_version` against that version.

## Set 5

Set 5 is set 4 plus `capsule-evidence-go`: the module `github.com/action-state-group/capsule-evidence/go` at `go/v0.8.0`
(`c4eb14788f32`), the path `capsule-emit/go` moved to (evidencebook#1940). It is a transition set: capsule-cli and capsulectl at
v0.1.15 still require and link `capsule-emit-go`, so that entry stays and keeps being compared (`capsule-emit-go` stays required
in every set until the builders stop linking it). `capsule-evidence-go` is optional for the builders: the cut does not require
their `go.mod` to name it, and one that does must require the set's version. capsule-cli and capsulectl move their pins to it
(capsule-cli#859, evidencebook#1950) once set 5 is published.

## Set 4

Set 4 is capsule-cli v0.1.15 and capsulectl/v0.1.15 on capsule-viewer `go/v0.40.0` and `ts/v0.40.0`, capsule-emit commit
`a5112f014c33`, checkpointed-local-log `go/v0.6.0` and agent-action-capsule `go/v0.28.0`: the modules capsule-cli v0.1.15 and
capsulectl/v0.1.15 require, which the manifest check compares. capsulectl/v0.1.15 is the first release that carries the
`capsulectl-actionstate` launcher, so from that version the check requires its three platform assets, and a set on an earlier
capsulectl version needs none. capsule-engine and the packs are set 3's. `capsule-collector-go` is set 3's entry too, and a later
set carries a Collector commit that moves its pins to set 4.

## Set 3

Set 3 is capsule-cli v0.1.11 and capsulectl/v0.1.11 on capsule-emit `go/v0.7.0`, checkpointed-local-log `go/v0.5.0` and the
agent-action-capsule commit `c37f241b9d8c` for the gate. capsule-viewer, capsule-engine and the packs are those of set 2.
`capsule-collector-go` is set 2's entry too: its commit still requires set 2's emit and gate modules, and the Collector can
only move its pins to set 3 once set 3 is published, so a later set carries that commit.
Until then, the Collector at the commit this set names passes `pins` against set 2 only; to check the Collector against set 3, use
the capsule-evidence commit that moves its modules to set 3.

## Set 2

Set 2 is capsule-cli v0.1.10 and capsulectl/v0.1.10 on capsule-viewer 0.35.0 (`go/v0.35.0` linked by the book, deal and presentation binaries,
`ts/v0.35.0` on npm), with the same capsule-engine, capsule-emit, checkpointed-local-log and gate as set 1. It adds
`capsule-collector-go`, the OpenTelemetry Collector component (`go/otelcollector` in capsule-evidence), as a commit on
`main`: its only tag, `go/otelcollector/v0.1.0`, predates the modules the set names.

## Set 1

Set 1 is the aligned release: capsule-cli v0.1.8 and capsulectl/v0.1.8, whose binaries (core, book, deal, engine, presentation)
link one agent-action-capsule gate (`go/v0.27.0`) and one version each of capsule-emit, checkpointed-local-log and, where
linked, capsule-viewer (`go/v0.33.0`) and capsule-engine. The engine, capsule-emit and checkpointed-local-log are linked at
commits on `main` that have no tag.

The viewer's two entries differ: Go is `go/v0.33.0`, TypeScript is `ts/v0.33.1`. `ts/v0.33.0` never reached npm
([its publish run failed](https://github.com/action-state-group/capsule-viewer/actions/runs/48115512181)), and the page script
the set records, `dist/history-view.iife.js`, is byte-identical in the published 0.32.0 and 0.33.1. The page runtime the
released binaries embed (`evidence-graph.iife.js`) is part of the Go module, so the binaries' build information pins it.
Pages those binaries build run the `go/v0.33.0` runtime, which does not have the changes of 0.33.1 (among them "as the
producer states" on report pins and the notice that a receipt cannot be checked as a deal); the npm `ts/v0.33.1` package does.
A later set picks up `go/v0.33.1` or newer with the release that links it.

The `go version -m` fixtures under `release-set/fixtures` are those of set 1's darwin-arm64 binaries and of
`capsulectl/v0.1.5`, which linked two gate versions in one release; the tests use the older ones to show that `artifacts`
fails on such a release.
