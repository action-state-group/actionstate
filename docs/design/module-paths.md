<!-- SPDX-License-Identifier: Apache-2.0 -->
# Module paths and package names (evidencebook#1294, step 1)

Step 1 of [#1294](https://github.com/action-state-group/evidencebook/issues/1294): the
inventory, the tag-prefix collision plan, the deprecation plan and the proof commands.
It edits no `go.mod`, `package.json`, `Cargo.toml` or `pyproject.toml`. Step 2 (the
rename PR and the one release) starts from this note. The method and rulings behind it are in
the epic [#1290](https://github.com/action-state-group/evidencebook/issues/1290), section
"Package and module names".

State read 2026-12-20 from `origin/main` 10649c2e5, the Go proxy, crates.io, PyPI and npm
public APIs. The earlier table (How ack, #1294 comments of 2026-12-15) is superseded by this one;
Sherlock2's door confirmations of 2026-12-15 and 2026-12-20 (names add no product meaning) cover every row marked
"confirmed"; "proposal" rows are engineering's decisions that need no confirmation (private or unpublished names). Her answers of 2026-12-20 settled the rows that were new or open.

## 1. Current manifests

| Today (file) | After | Status | Old name's end |
|---|---|---|---|
| Go `github.com/action-state-group/evidencebook` (`go.mod`, bare `v*`, latest v0.27.0) | no module; the root package moves to capsule-evidence (#537), this repository keeps no root `go.mod` | ruled | final deprecating release, bare tag (see 4) |
| Go packages of that root module: `agentact`, `rowstatus`, `standardhistory` | `github.com/action-state-group/actionstate/deal/go/agentact`, `.../rowstatus`, `.../standardhistory` (confirmed by Sherlock2, #1294 comment 2026-12-15); current importers include `deal/go/internal/deal/rules_checker.go:28`, `deal/go/dealprofile/xdealv1/report.go:18`, `deal/go/dealprofile/standard_history.go:15`, so step 2 changes those imports | confirmed | covered by the root module's deprecation |
| Go package `adapter` (`acp`, `ucp`, `x402`) of the root module | capsule-evidence; the code is already there (`go/store/adapter`) and evidencebook's copies only re-export it, so step 2 deletes them and moves the imports, including those in `deal/go`'s tests; #537's text names `adapter/`, which this note corrects | confirmed by Sherlock2 (2026-12-20, https://github.com/action-state-group/evidencebook/issues/1294#issuecomment-7882969102) | covered by the root module's deprecation |
| Command `cmd/evidencebook` of the root module | moves to capsule-evidence under a new name that contains neither `evidencebook` nor `capsulectl` and is not a fifth `capsulectl` verb (proposal: `capsule-adapt`; step 2 shows the name free and fixes capsule-evidence's `docs/store/ADAPTERS.md:3`, which says the command stays here) | confirmed in principle, name is engineering's | covered by the root module's deprecation |
| Go packages `evidenceplan`, `inferencehistory`, `personalhistorybasic`, `personalhistoryoutcome`, `witness` (test files only) | tests move with #537; no package to rename | confirmed (2026-12-15) | none |
| Go `.../evidencebook/capsulectl` (`capsulectl/go.mod`, `capsulectl/v*`, latest v0.1.16): holds `cmd/capsulectl-actionstate`, `internal/check`, `internal/actionstate`, release scripts, `testdata/presentation` | deal code is already in `deal/go`, report entries in `report/go`; the launcher, `internal/check` and `internal/actionstate` go to `github.com/action-state-group/actionstate/plugin/go`, tags `plugin/go/v*` (new top-level folder `plugin/`, to be added to the #1290 folder table); the command stays `capsulectl-actionstate`; the release scripts belong to the repository (#1628), not to a module | confirmed by Sherlock2 (2026-12-20), who rejected `capsulectl/go` because capsule-evidence already has a `capsulectl/` module | final deprecating release `capsulectl/v*` |
| Go `.../evidencebook/deal/go` (`deal/go/go.mod`, unpublished: proxy shows only pseudo-versions) | `github.com/action-state-group/actionstate/deal/go`, tags `deal/go/v*` | ruled | none (no tag was ever cut) |
| Go `.../evidencebook/report/go` (`report/go/go.mod`, unpublished: pseudo-versions only) | `github.com/action-state-group/actionstate/report/go`, tags `report/go/v*` | ruled | none |
| Go `.../evidencebook/report` (module of the tags `report/v0.1.0` to `report/v0.9.0`, no longer in the tree) | same module as the row above is its successor | ruled | final deprecating release `report/v*` (see 3) |
| Go `.../evidencebook/internal/plugin` (`internal/plugin/go.mod`, pseudo-versions only, private) | `.../actionstate/internal/plugin` | proposal: follows the repository path; never tagged | none |
| Go `github.com/action-state-group/capsule-engine/go` (`engine/go/go.mod`; proxy latest v0.10.0; tags `go/v*` in that repository) | `github.com/action-state-group/actionstate/engine/go`, tags `engine/go/v*` | ruled | final deprecating release in the capsule-engine repository |
| Go `github.com/action-state-group/capsule-viewer/go` (proxy latest v0.42.0; pinned at v0.41.0 by `deal/go`, `report/go` and `internal/plugin` `go.mod`, v0.42.0 by `capsule-cli/go.mod`) and npm `@action-state-group/capsule-viewer` (0.42.0) | npm name kept; Go `github.com/action-state-group/actionstate/report/viewer/go`, tags `report/viewer/go/v*`; the npm package's git tag becomes `report/viewer/ts/v*` | confirmed (Go path and, 2026-12-20, the npm tag prefix; step 2 also updates `repository.url` and `directory` in the npm `package.json`); import is #1629, outside this step | final deprecating release of the old Go path in the capsule-viewer repository |
| Go `github.com/action-state-group/capsule-cli` (`capsule-cli/go.mod` in this tree, mid-import by #1917; proxy latest v0.1.19) | no module path of its own: packages land in the existing `deal/go` and `report/go` modules (#1917 approach) | ruled by #1917 | final deprecating release in the capsule-cli repository, then archive (#1917) |
| Go test module `github.com/action-state-group/evidencebook-skills/tests/aacverify` (`judge/tests/aacverify/go.mod`) | `github.com/action-state-group/actionstate/judge/tests/aacverify` | confirmed by Sherlock2 (2026-12-20), unpublished test module | none |
| Rust `evidencebook` 0.0.27 (`rust/evidencebook`, crates.io, tags `crates/evidencebook-v*`) | goes to capsule-evidence with the root package (#537) | ruled | final release naming capsule-evidence (#1294 comment 2026-12-13) |
| Rust `evidencebook-deal` (`deal/rust`, `publish = false`, 0.0.1) | `actionstate-deal`, still under `deal/rust` | confirmed, free on crates.io. Step 2 also removes `publish = false` (`deal/rust/Cargo.toml:16`), renames the library (`evidencebook_deal` to `actionstate_deal` as the import name) and replaces its dependency on the old `evidencebook` crate (`:27`, `=0.0.27`) with the capsule-evidence crate | none (never published) |
| Rust `capsule-engine` (`engine/rust/capsule-engine`, `publish = false`) | name kept, first publish from actionstate | confirmed, free on crates.io. Not packable today: `Cargo.toml:6-9` sets `publish = false` and `src/guard/pack.rs:31-47` includes files from outside the crate (`include_str!`); step 2 moves those packs inside the crate (#1290 already lists this) and shows `cargo publish --dry-run` passes | none |
| Rust `evidencebook-interop` (`rust/interop`, `publish = false`) | stays unpublished; name changes only if its folder moves | proposal | none |
| Python `capsule-evidencebook` (`python/`, PyPI 0.1.0 exists) | final release pointing store users to capsule-evidence's store package and `row_status` users to `actionstate-deal` | confirmed (a pointer release, not a yank). Note `deal/python/pyproject.toml:22` pins `capsule-evidencebook==0.1.0` and `evidencebook_deal/v1/status.py:18` imports `row_status` from it; step 2 moves `row_status` and the `standard_history` derivation into `actionstate-deal`, moves every other `evidencebook` import of `deal/python` (for example `errors` and `record` in `v1/holder.py:21` and `v1/naming.py:21-22`) to capsule-evidence's store package and declares that dependency, drops the `capsule-evidencebook` pin, and installs the built wheel in a clean venv to run `import actionstate_deal.v1` and call both functions | the pointer release |
| Python `capsule-evidencebook-deal` (`deal/python`, 0.1.0.dev0, not on PyPI) | `actionstate-deal` (import `actionstate_deal`), free on PyPI | confirmed | none |
| Python `capsule-countersign` (`python/countersign`, not on PyPI) | `actionstate-countersign` (import `actionstate_countersign`), free on PyPI | confirmed by Sherlock2 (2026-12-20); step 2 changes the plugin entry point and the README install line, and before the first publish checks that its `capsule-anchor` dependency is on PyPI (404 on 2026-12-20, so the install fails today) | none |
| Python `capsule-engine` (`engine/python` says 0.4.0, PyPI has 0.4.1) | name kept, trusted publisher moved | ruled; the version drift is for #1628 to settle | none |
| Python `tau2-live-demo` (`examples/tau2-live/pyproject.toml`) | not a package (demo, never published); renamed with its folder only | n/a | none |
| Launchers `capsulectl-book`, `capsulectl-deal` | command names unchanged | ruled | none |
| Tags `release-set/v*`, GitHub release names | unchanged here; the one release workflow is #1628 | out of this issue | none |

The unpublished intermediate paths (`.../evidencebook/deal/go`, `.../evidencebook/report/go`,
`.../evidencebook/internal/plugin`) were never tagged, so they need no deprecating release.
`RELEASING.md` withholds a `report/go/v*` tag for this reason.

## 2. Historical released module paths and tag prefixes

Read from `git tag` here and the proxy; this is the set no new prefix may equal or sit under.

| Old module path | Tag prefix | Versions | Where its tags live |
|---|---|---|---|
| `.../evidencebook` | bare `v*` | v0.1.0 to v0.27.0 (62 tags) | this repository |
| `.../evidencebook/report` | `report/v*` | v0.1.0 to v0.9.0 | this repository |
| `.../evidencebook/capsulectl` | `capsulectl/v*` | v0.1.0-rc23 to v0.1.16 | this repository |
| `.../capsule-engine/go` | `go/v*` | to v0.10.0 | capsule-engine repository |
| `.../capsule-viewer/go` | `go/v*` | to v0.42.0 | capsule-viewer repository |
| `.../capsule-cli` | `v*` | to v0.1.19 | capsule-cli repository |

Non-module tags in this repository that are also reserved: `python/v*`, `crates/evidencebook-v*`,
`release-set/v*`.

The new repository path `github.com/action-state-group/actionstate` returns "not found" from
the proxy today (the rename, #1296, has not happened). After it, every old
`github.com/action-state-group/evidencebook/<sub>` path resolves to the same repository, so the
three old prefixes in this repository (`v*`, `report/v*`, `capsulectl/v*`) are still offered to
the old paths.

## 3. Tag-prefix collision plan

New prefixes: `engine/go/v*`, `deal/go/v*`, `report/go/v*`, `report/viewer/go/v*`, `report/viewer/ts/v*` (npm) and `plugin/go/v*`.

Before step 2 cuts anything, a script lists every existing tag and asserts:

1. no new prefix equals one of `v`, `report/v`, `capsulectl/v`, `python/v`, `crates/`,
   `release-set/v`;
2. no new tag, read as a version of any old module (strip that module's prefix), is valid
   semver. `report/go/v0.1.0` stripped of `report/` is `go/v0.1.0`, which Go ignores as a
   version of `.../report`; the script checks this for every pair rather than relying on the
   reading. Plain `report/v0.10.0` would be a valid version of the old module, so no `report/vX`
   tag is cut for a new module;
3. bare `v*` stays reserved for the old root module and is never cut again after its deprecating
   release.

After the rename (step 2 evidence, each from an empty `GOMODCACHE` and `GOFLAGS=-mod=mod`,
`GOPROXY=https://proxy.golang.org`, `GONOSUMDB` unset):

- an old pinned version installs: for a command module,
  `go install github.com/action-state-group/evidencebook/capsulectl/cmd/capsulectl-actionstate@v0.1.16`
  (a command that exists in that module today); for a library module (root, `report`,
  `capsule-engine/go`, `capsule-viewer/go`), a throwaway consumer module outside any `go.work`
  imports one package of the old pinned version and `go build ./...` passes. Versions are
  written `vX.Y.Z`, never with the tag's directory prefix;
- each old path's `@latest` resolves to its deprecating release and declares the old module path:
  `go list -m -u -json <old>@latest` shows `Version` equal to the deprecating tag and
  `Deprecated` set (the `Deprecated` field loads only with `-u`);
- each new path installs with no `replace`: `go install <new>/cmd/<launcher>@<tag>` for the
  launchers, and a throwaway consumer that imports the new library paths builds (`GOWORK=off`);
- the module path declared in the `go.mod` actually downloaded for each new tag equals the path it
  was fetched by.

The assertions of item 2 and the post-rename list are plan, not yet run: the repository is not
renamed and no new tag exists.

## 4. Deprecation release plan

A deprecating final release is a tag on a commit whose tree still has that module's old
`go.mod` (the module is gone from `main`), with the line
`// Deprecated: moved to <new path>` above `module`. Each is cut from a short-lived branch, not from `main`, so `main` never regains an old module. The base is the last commit that still holds the old module's `go.mod` and every API a released consumer uses, never simply the old module's last tag: `capsulectl/v0.1.16`'s `go.mod` requires `.../evidencebook v0.27.1-0.20261216175113-322e5742885e` and `.../evidencebook/report v0.9.1-0.20261216103100-40925ac0a05b`, and `internal/book/caseset.go:31` uses `report.CasePeriod`, which `report/v0.9.0` lacks. A `report/v0.9.1` cut from `report/v0.9.0` would outrank that pseudo-version under minimal version selection and break the build. So the bases are: report, `a92fc5915^` (the commit before `report/` moved into `report/go/`, #1293); root, a commit at or after `322e5742885e`; and each tag must exceed the highest pseudo-version any released consumer requires. Step 2 proves it by building the old `capsulectl/v0.1.16` against each deprecating tag.

| Old path | Tag | Branch base | Content change |
|---|---|---|---|
| `.../evidencebook` | next bare `v0.27.x` | a commit at or after `322e5742885e` with the root `go.mod` | deprecation comment only |
| `.../evidencebook/report` | next `report/v0.9.x` | `a92fc5915^` (see above) | deprecation comment only |
| `.../evidencebook/capsulectl` | next `capsulectl/v0.1.x` | `capsulectl/v0.1.16` or later, with its `go.mod` | deprecation comment only |
| `.../capsule-engine/go`, `.../capsule-viewer/go`, `.../capsule-cli` | in their own repositories | their last tag | deprecation comment only; archive stays the project lead's call |
| crates.io `evidencebook` | 0.0.28 (or the next) | `crates/evidencebook-v0.0.27` | README and crate docs name capsule-evidence; `cargo publish --dry-run` before the tag |
| PyPI `capsule-evidencebook` | 0.1.1 | `python/v0.1.0` | README names capsule-evidence's store package and `actionstate-deal` |

Each new crate or package name is shown free by the public API at the moment of the step 2
check (today: crates.io `actionstate-deal`, `capsule-engine` free; PyPI `actionstate-deal`,
`actionstate-countersign` free), and its packaged form builds: `cargo publish --dry-run -p
actionstate-deal` and `python -m build` on `deal/python`.

## 5. Gates carried to step 2

- No open naming row remains: Sherlock2 answered all five on 2026-12-20 and needs no further
  round before step 2. Step 2 picks and checks the new name of `cmd/evidencebook`, and adds
  `plugin/` to the #1290 folder table.
- #1296, the repository rename preparation, and the rename itself.
- capsule-evidence's one release (#537, #538, #539). Its own closure is not awaited: #537's
  done-when includes the `evidencebook` crate's final release, which is this step's.
- The Python and Rust `history_segments=peers` fix of #1671 in a released capsule-evidence, and
  the install pins in `ci.yml` and `python/pyproject.toml` moved with it
  (#1294 comment 2026-12-13).
- Files: `eb-1917-capsule-cli-import`, `eb-2125-er-responder`, `eb-2154-capsulectl-release`
  and others hold `go.mod` files now; the coordinator gives step 2 its Files.

## 6. Findings from the first run of the rename script

The script is on branch `claude/eb-1294-script` of this repository (`scripts/rename-module-paths.py`,
`check-module-paths.sh`, `test-rename-module-paths.sh`), run on a throwaway copy of main 1126b46a3. It
renames and checks the six modules of the table that carry code (root, `engine/go`, `internal/plugin`,
`deal/go`, `report/go`, `plugin/go`); `capsule-cli/go.mod` is eb-1917's and `judge/tests/aacverify/go.mod`
is a test module the same script renames. Builds and `go vet` pass in the six through a temporary
`-modfile` per module that `replace`s the repository's own modules with local directories.

### 6.1 Go's internal rule and `internal/detrand`, `internal/shelfscript`

`deal/go` was `github.com/action-state-group/evidencebook/deal/go`, under the root module's path
prefix, so its five importers of the root's `internal/detrand` and `internal/shelfscript`
(`deal/go/deal_test.go`, `dealprofile/xdealv1/{case_gather,entry,receive}_test.go`,
`test/interop/caller-sealed/main.go`) were allowed. Under `.../actionstate/deal/go` they are not. The
only other consumer is `test/interop/shelf/main.go` in the root module.

| Option | Cost | Verdict |
|---|---|---|
| A. Public packages `detrand/` and `shelfscript/` of the root module (the script) | two directories move, one import rewrite, and `shelfscript`'s relative `../../testdata/shelf` becomes `../testdata/shelf` (the script rewrites it; `TestShelfVectors` and `TestEarliestReceiptVectorReplays` failed without it). The renamed `deal/go` then needs a root revision that holds the public packages, so the root change merges first and `deal/go` pins that merged commit | smallest in code; recommended |
| B. Move both into `deal/go/internal/` and move `test/interop/shelf` into `deal/go/test/interop/shelf` | one copy, no public API, no root revision to stage. The program reads `testdata/shelf` relative to the working directory, so each of the 15 command lines in CLAUDE.md, ci.yml and docs becomes build-then-run from the repository root instead of `go run`; the vectors test path changes | larger; the choice if Sherlock2 objects to A |
| C. Copy into `deal/go/internal/` | a second copy of the shelf contract script, two sources of truth | rejected |

Why A opens no released door: the root module gets its final deprecating tag from a commit before the
rename (section 4) and the repository keeps no root module afterwards, so no tag carries these two
packages as public API; they leave with the root package to capsule-evidence (#537). Sherlock2's door
confirmation is asked in the Buzz thread of this note's pull request.

### 6.2 Intra-repository pins cannot resolve before the repository is renamed

The requires among the repository's own modules at 1126b46a3 (read from the `go.mod` files):

| Module | Requires (own modules) |
|---|---|
| root `evidencebook` | `engine/go` |
| `engine/go` | none |
| `internal/plugin` | root |
| `deal/go` | root, `internal/plugin` |
| `report/go` | root, `internal/plugin` |
| `capsulectl` (becomes `plugin/go`) | root, `internal/plugin` |

All by pseudo-version through the proxy (no `go.work`; `release.yml` refuses `replace`). A pseudo-version
of `.../actionstate/<module>` names a commit that holds the new path, and the proxy cannot serve
`github.com/action-state-group/actionstate/...` until the repository is renamed (read 2026-12-20:
"not found"). The rename commit cannot pin its own new paths, so the script writes the placeholder
`v0.0.0-00010101000000-000000000000`. The repository allows only squash and rebase merges and deletes
the branch after a merge, and both give the merged commits new SHAs, so a commit pinned from inside the
pull request would be unreachable after the merge. The pins therefore follow merged commits, leaves first:

1. The repository rename (#1290 item 1). Before the module rename `main` still builds: the old paths
   resolve through GitHub's redirect and each commit's `go.mod` declares the old path.
2. PR 1: `engine/go` renamed, and the root pinned to it (the root imports it). The merged commit is E.
3. PR 2 (option A only): the root's `detrand/` and `shelfscript/`, plus the `internal/plugin` rename
   pinned to the root. The merged commit is P.
4. PR 3: `deal/go`, `report/go` and `plugin/go` renamed (with the folder move and the script's other
   rewrites), pinned to E, P and the root. Merged commit D.
5. Release tags and the deprecating releases follow (section 4).

Each PR builds at its own head against merged commits, so `main` builds at every tip. The script
renames everything at once for the proof; applying it by stage (`--modules`, `--pin <path>=<sha>`) is not
written yet and is step 2's first task. The one assumption to rehearse after the rename: Go resolves a
module whose own `go.mod` still holds a placeholder (PR 1's root requires `internal/plugin` only after
PR 2) without fetching the placeholder; if it does not, the stages are ordered so that no placeholder is
left in a merged commit.

### 6.3 What the script does not do

- Moving `capsulectl/` to `plugin/go` also changes CI plumbing that names the folder as a bare word
  (`race-packages.sh` keys, `ci-scripts_test.sh`, `release.yml`, `skills-check.sh`: about 200
  lines). The script rewrites path-shaped references; with the bare-word uses left, `ci-scripts_test.sh`
  fails on the renamed tree (run on the throwaway copy). That wiring needs its own pass; the coordinator
  decides who.
- The release-set files and `scripts/release_set_drift.py` pin the old paths by `go_module`;
  `scripts/check-release-set.sh` fails on the renamed tree ("a component's go.mod pin names that entry's
  go_module"). They belong to the release lane (#1628); the script and the check exclude `release-set/`.
- The moves of `agentact`, `rowstatus` and `standardhistory` into `deal/go`, the removal of the root
  module, and `adapter` and `cmd/evidencebook` to capsule-evidence wait on capsule-evidence#537: the root
  package still holds deal code (`standard_history_host.go` imports `standardhistory`).
- Tests that build a sibling module from inside a test (`report/go/internal/book/helpers_test.go:166`
  builds `deal/go`) cannot be proven before the repository rename, because they run `go build` in the
  sibling's directory, where its own `go.mod` still holds placeholders; the throwaway proof lists them.
