# Importing capsule-viewer into `report/viewer/` with its history (#1629)

Status: design note, step 1 of 2. Step 2 is the import PR. Nothing here changes code.

## Ruling and scope

Steven ruled that the viewer is company open source and lives in actionstate
`report/` ([ruling](https://github.com/action-state-group/evidencebook/issues/1629), which links the message),
and that "Evidence Layer Library" stops being a named thing: its design content
stays as the viewer's design reference and the file named for it is renamed in
the move ([ruling](https://github.com/action-state-group/evidencebook/issues/1629), which links the message).

In scope: the pinned source, the path map, the history method, the CI plan, the
issue and pull request transfer, and who owns what after the move. Out of scope:
the Go module path change (#1294), the unified release and the npm trusted
publisher (#1628), archiving capsule-viewer (the project lead's decision), and
any viewer code change.

## Facts this note rests on

| Fact | Source |
|---|---|
| capsule-viewer `main` is `10e03803c9fd5d4ba24df2c1b54bc2f1b47f8242`: 2297 commits, 1918 tracked files, first commit `191327d5` ("Initial commit", `LICENSE` and `README.md`) | `git clone` of the repository on 2026-12-20, `git rev-parse HEAD`, `git log --oneline \| wc -l` |
| The tree has 28 top-level entries (`.github`, `changelog.d`, `ci`, `docs`, `examples`, `go`, `js-tests`, `schemas`, `scripts`, `spec`, `src`, `tests`, `tokens`, `ts`, `vectors`, `AGENTS.md`, `CHANGELOG.md`, `README.md`, `RELEASING.md`, `LICENSE`, `LICENSE-BSD-3-Clause`, `package.json`, `package-lock.json`, `pyproject.toml`, `vitest.config.js`, `.asg-local-check`, `.gitattributes`, `.gitignore`) | `git ls-tree --name-only 10e03803` |
| Sixteen top-level names exist in both trees, so a root-level import would overwrite or interleave them: `.asg-local-check`, `.github`, `.gitignore`, `CHANGELOG.md`, `LICENSE`, `LICENSE-BSD-3-Clause`, `README.md`, `RELEASING.md`, `changelog.d`, `docs`, `examples`, `schemas`, `scripts`, `spec`, `ts`, `vectors` | `comm -12` of `git ls-tree --name-only` at `10649c2e5` and `10e03803` |
| `report/` holds only `report/go`, the module `github.com/action-state-group/actionstate/report/go`; the viewer's `go/go.mod` declares `github.com/action-state-group/capsule-viewer/go`, a different module | `report/go/go.mod:1`, `go/go.mod:1` at `10e03803` |
| The viewer has 7 workflows: `ci.yml` (jobs `python`, `js`, `ts`, `visual`, `go`, `pageruntime`, `report-failure`), `leak-lint.yml`, `ts-full.yml` (nightly), `publish-ts.yml`, `release-go.yml` (tags `go/v*`), `tag-release.yml`, `prepare-release.yml` | `.github/workflows/` at `10e03803` |
| Evidencebook allows squash and rebase merges, **not merge commits** (`allow_merge_commit: false`) | `gh api repos/action-state-group/evidencebook`, 2026-12-20 |
| capsule-viewer has 163 open issues and 11 open pull requests (4 are Dependabot) | `gh api search/issues`, `gh pr list`, 2026-12-20 |
| The viewer Go module is required by `report/go/go.mod:11` and `deal/go/go.mod:11` and `internal/plugin/go.mod:9` (v0.41.0) and `capsule-cli/go.mod:9` (v0.42.0); the npm package `@action-state-group/capsule-viewer` is required at 0.42.0 by Mesh-LLM/capsules-plugin `web-ui/package.json:21` | grep of this worktree; the plugin file read through `gh api` |
| The page-runtime refresh PR is opened by `scripts/pageruntime-refresh.sh` from a person's `gh` login, not from a workflow, because a workflow's token cannot make the `pageruntime` check count | `ci.yml` comment above the `pageruntime` job |

## Target layout: one prefix

Every source path goes under `report/viewer/`, keeping its relative layout.
The viewer's Go tests, scripts and TypeScript build read each other by relative
path (`../scripts/...`, `../spec`, `../schemas`), and one prefix keeps all of
those valid. The prefix also touches no path under `report/go`, which
eb-2102-report-size and eb-2125-er-responder hold, and none of the root names
listed above.

### Path map (applied by `git filter-repo`, source `10e03803`)

| Source path | Imported path | Note |
|---|---|---|
| everything not listed below, including `go/`, `ts/`, `src/`, `tests/`, `js-tests/`, `schemas/`, `spec/`, `scripts/`, `ci/`, `tokens/`, `vectors/`, `examples/`, `docs/`, `changelog.d/`, `.github/`, and every root file | `report/viewer/<same path>` | history follows each file |
| `docs/design/sources/Evidence Layer Library.html` | `report/viewer/docs/design/sources/viewer-design-reference.html` | the renamed design file; content unchanged, so its sha256 stays what `js-tests/seal-design-markup.json` cites |
| `.github/workflows/*.yml` | `report/viewer/.github/workflows/*.yml` in history; the import PR then adds the root workflows described under CI and removes only `ci.yml`, `ts-full.yml` and `leak-lint.yml` of this copy in its own commit; the four release workflows (`publish-ts.yml`, `release-go.yml`, `tag-release.yml`, `prepare-release.yml`) stayed, inert, until #1628 moved `publish-ts.yml` to the root and removed the others | GitHub runs only root workflows |

The rename is part of the filter so `git log --follow` and the commit map see one
path. After the filter, one ordinary commit updates the references to the old
name: `docs/design/sources/README.md` and the comments in
`js-tests/seal_shapes.test.js` and `js-tests/seal-design-markup.json`. The HTML itself
contains the phrase once (`git cat-file -p` at `10e03803`, grep count 1); step 2
looks at where. Sherlock confirmed the rename and unchanged bytes ([review record](https://github.com/action-state-group/evidencebook/pull/2204#issuecomment-7882519660)) and asked for three follow-ups in step 2: in `docs/design/sources/README.md` add the exception to "Each file has the name it was sent under" and change line 20's "the library wins" to "the design reference wins"; leave the HTML's visible heading "Evidence layer library · draft 0.3" (line 389) and add a README line saying it is historical. The bytes stay as they are, and the check asserts the renamed file's blob id equals the source's.

The import PR checks the map with a script, not a plain tree diff (the source
tree has no prefix): it lists every source path with its file mode and blob id
(`git ls-tree -r`), applies the map, and compares with `git ls-tree -r` of the
merged head under `report/viewer/`. The only expected differences are the
reference commit, the root workflows the PR adds and the three workflow copies it removes.
No imported path may already exist on `main`. The renamed file keeps its bytes
so the sha256 that `docs/design/sources/README.md` and
`js-tests/seal-design-markup.json` cite stays true; a byte change would need those
digests updated in the same commit, and is not planned.

## History method

1. A fresh clone of capsule-viewer at the pinned SHA, in a scratch directory.
2. `git filter-repo --to-subdirectory-filter report/viewer` plus the one rename
   above (`--path-rename`). **Tags are not imported** (the source has 105): `go/v*` and `ts/v*` stay in
   capsule-viewer, so old releases stay resolvable at the old path. Release tags
   at the new location are #1628's.
3. Commit messages: a bare `#N` in the source history means a capsule-viewer
   issue. Once the commits are in evidencebook, GitHub links it to an
   evidencebook issue of the same number, which is wrong. `filter-repo
   --message-callback` rewrites each `#N` that is not already qualified to
   `action-state-group/capsule-viewer#N`, and the commit map records old and new
   SHAs. (Subjects already written as `capsule-viewer#N` are left alone.)
4. The rewritten head is fetched into an evidencebook checkout and merged there,
   on a branch cut from `main`, with `git merge --allow-unrelated-histories` (the
   two histories share no ancestor, so GitHub cannot compare a pure viewer branch
   with `main`; `git merge-base 10649c2e5 10e03803` fails). That branch is the PR
   and lands with a **merge commit**; capsule-viewer has 411 merge
   commits of 2297 at the pinned SHA (`git rev-list --merges --count`), which a
   rebase merge would drop. The PR records the `commit-map` file in its description or as an
   attachment named in it.
5. The DCO check walks every commit the PR adds, and the viewer history has 3
   non-merge commits without `Signed-off-by` (`git log --no-merges
   --invert-grep --grep=Signed-off-by` at `10e03803`), so the PR records the
   one-time exemption for the imported range, as #1290 requires; new commits stay
   checked.
6. The merge needs "Allow merge commits" turned on in evidencebook for that one
   merge, which today is off. That is a repository setting only an admin
   changes, so it goes to the coordinator now (see Decisions), and is turned
   off again right after. A rebase merge or squash cannot satisfy "the rewritten
   head is an ancestor of `main`": both write new commits.

Verification of Done when, run in step 2 and quoted in the PR:

- `git merge-base --is-ancestor <rewritten head> origin/main` exits 0 after the merge.
- `git log --follow --oneline -- report/viewer/LICENSE | tail -1` shows
  `Initial commit`, the source's first commit (`LICENSE` is in it; a file such
  as `go/go.mod` first appears later, at `9858ab6c`).
- `git log --follow` over the renamed design file reaches the history of
  `Evidence Layer Library.html`.

## CI plan

All jobs move to evidencebook, as new root workflows `viewer.yml` (the former
`ci.yml`) and `viewer-nightly.yml` (the former `ts-full.yml`). Job names get a
`viewer-` prefix so they do not collide with `ci.yml`'s `python`, `go` and so
on, and the workflow runs on every pull request, with a `plan` job that skips the
rest when the change touches no `report/viewer/**` path, the way `capsulectl.yml`
does (a `paths:` filter on the workflow would leave the required `viewer result`
pending on unrelated pull requests; its own file changes also count as touching
the viewer). Jobs set `working-directory` for `run` steps, and the setup actions'
inputs (`go-version-file`, `cache-dependency-path`, the node cache path, the
artifact paths at `ci.yml` lines 125, 145, 175 and 190) are repointed at the prefix
by hand.

| Source job | New job | Required |
|---|---|---|
| `python` | `viewer-python` | yes |
| `js` | `viewer-js` | yes |
| `ts` (Node 22 and 24) | `viewer-ts` | yes |
| `visual` (pixel goldens, `ci/visual/run.sh`) | `viewer-visual` | yes |
| `go` (`gofmt`, `go mod tidy`, `go vet`, `go test -race`) | `viewer-go` | yes |
| `pageruntime` (`scripts/pageruntime.sh`, the squash and refresh tests) | `viewer-pageruntime` | yes |
| `report-failure` | folded into evidencebook's existing red-run reporting (`.github/scripts/report-failure.sh`) | no |
| nightly `ts-full` | `viewer-nightly` | no |
| (new) | `viewer result`, one aggregate job that runs `if: always()`, needs `plan` and every `viewer-*` job, fails when `plan` did not succeed, and otherwise passes when every other job passed or was skipped (as `capsulectl result` does) | **the one check to require**, like `capsulectl result` |
| `leak-lint` | folded into evidencebook's `leak-lint.yml`; the viewer's `leak_lint_allowlist.txt` lines are matched as whole lines by `leak_lint.py`, so they are merged into evidencebook's `.github/leak_lint_allowlist.txt` as they are, and the Dependabot exception in `leak-lint.yml` is extended to the new manifests under the prefix (the check reads the base's allowlist, so this lands in the import PR's base first or in the PR itself with the exemption noted) | existing required check |

"Page-runtime refresh runs here as a required job" means the `pageruntime`
check is required. The refresh itself is the watchdog's: `scripts/pageruntime-refresh.sh`
runs from a person's login and opens the PR whose checks must pass. The list of scripts is not the method, since each review round found more of
the same class: step 2 runs `git grep -nE '(^|[^/.a-z])(go|ts|ci|scripts|spec|schemas|vectors)/'` and `git rev-parse --show-toplevel` over `scripts/`, `ci/`,
`.github/` and the tests that shell out, fixes every hit, and the proof is that
every `viewer-*` job runs green on the import PR's head (opened as a draft first,
since the workflow triggers on `pull_request`; the merge waits for green).
Known hits at `10e03803` so far: `scripts/pageruntime.sh`, `pageruntime-refresh.sh` (lines 179, 229, 270 read the root's `ts`), its test `pageruntime-refresh-test.sh` (lines 55, 210-212 hard-code the old paths), `ts-touched.sh` (lines 22, 35-40), `pageruntime-squash-test.sh` (lines 26-50), `scripts/tests/visual-run-memory-test.sh` (line 11), `ci-local.sh` and `go-release-check.sh`
prefix-aware: they find `go/pageruntime`, `HEAD:ts` and the temporary worktree's
`ts/` from the git root, which would read the wrong tree once the viewer is a
subdirectory (`pageruntime.sh:50-55,192-221`, `ci-local.sh:112-120` at
`10e03803`), and `scripts/pageruntime-refresh.sh` is pointed at `action-state-group/evidencebook` and `report/viewer/go/pageruntime`
(it references `go/pageruntime`, `go/emitter/runtime-style-hashes.txt` and
`origin/main`, found by `git grep` over `scripts/` and `.github/`), and the
watchdog change is the coordinator's, in asg-agent-team-ethan. Until it is
switched, the old repository's watchdog would open refresh PRs against a
frozen tree, so the switch is part of the same day as the merge.

Other CI-side changes in step 2:

- Evidencebook's `scripts/pre-push.sh` gains a viewer step (viewer paths run the
  viewer's own light check, `report/viewer/scripts/ci-local.sh`), so a viewer
  change is checked the same way capsulectl and the engine are.
- `.github/dependabot.yml` of the viewer merges into evidencebook's with
  directories under the prefix.
- The viewer's release workflows (`publish-ts.yml`, `release-go.yml`,
  `tag-release.yml`, `prepare-release.yml`) are **not** activated by the import.
  They stayed under `report/viewer/.github/` inert until #1628 moved
  `publish-ts.yml` to the root and removed the others. #1628 owns the unified
  release and moves the npm trusted publisher to the new repository and
  workflow; a Go release at the new path also needs #1294's module path, since
  a module in `report/viewer/go` is tagged `report/viewer/go/v*`. Until both
  land, the viewer is built and tested from `report/viewer/` but still released
  from capsule-viewer. The issue's Done when has a release-dependent clause (every consumer builds
  against the new path or release), which waits for #1294 and #1628; the README
  pointer and the issue transfer with the old-to-new list are step 2's. The issue
  stays open until all of them hold.
- The viewer's `AGENTS.md` and `.asg-local-check` stay under the prefix. The
  root `CLAUDE.md` layout table gets one row for `report/viewer/`, and a
  `changelog.d/` fragment is added at the root. The viewer's own `changelog.d`
  and `CHANGELOG.md` move under the prefix unchanged and keep serving its
  releases until #1628.

## In-flight viewer lanes

The source SHA is pinned at the start of step 2, not now: `10e03803` is
the SHA this note was written against. The import must not strand a lane's open work.

- **cv-0421-utc-release** releases 0.43.0 (ts and go tags, the refresh PR and
  PR [#1641](https://github.com/action-state-group/capsule-viewer/pull/1641)
  and release PR [#1639](https://github.com/action-state-group/capsule-viewer/pull/1639)
  are open now). Its tags and refresh PR land first: after the 0.43.0 release the
  runtime refresh PR is the last commit before the freeze. Pinned SHA = main
  after that PR merges.
- **cv-1609-receipt-timeline** is parked on its first PR
  ([capsule-viewer#1633](https://github.com/action-state-group/capsule-viewer/pull/1633),
  a ruling's one line, issue #1632) and then on evidencebook#2107 for #1609. #1633
  lands before the freeze if it converges in time. Work still open at the freeze is
  re-applied in evidencebook: the branch is exported with `git format-patch` and
  applied with `git am --directory=report/viewer`, which keeps authorship and
  messages. No lane's commits are lost; each lane's brief gets the new
  `Files:` (`report/viewer/...`) from the coordinator at that point.
- From the freeze, capsule-viewer takes no new merges. The coordinator posts the
  date on the epic [#1290](https://github.com/action-state-group/evidencebook/issues/1290)
  and tells the live viewer lanes; capsule-viewer's `main` gets a branch rule or a
  README banner only at step 2's end.

## Consumers

Each consumer builds against the new path or release only when #1294 renames the
module and a release from `report/viewer/` exists. Until then they keep working
against the old module path and its tags, unchanged. Two kinds of consumer differ. Checks that follow `main` at run time (`skills.yml`
and `scripts/skills-check.sh:742-745,981-985` clone capsule-viewer's `main`) are
switched to `report/viewer/` **in the import PR**, since the frozen old `main`
would otherwise go stale on the day of the freeze. Pinned consumers switch at
the rename and the release. The issue closes only when
that build is shown for each row, as a command and its output, so the switch is
an acceptance item, not left to the release. Step 2 re-checks the list, the
indirect users included (`plugin/go/go.mod:18,65` reaches the viewer through
capsule-cli, and `.github/workflows/skills.yml:374-376,654-656,692-706` builds
from the old repository's `main`), with `rg capsule-viewer --glob 'go.mod' --glob
'go.sum' --glob 'package.json' --glob '*.yml'`:

| Consumer | Pin now | Owner of the switch |
|---|---|---|
| `report/go`, `deal/go`, `internal/plugin` (evidencebook) | `capsule-viewer/go v0.41.0` | #1294's rename PR |
| `capsule-cli` (evidencebook) | `capsule-viewer/go v0.42.0` | #1294's rename PR |
| `capsulectl` (evidencebook) | indirect through capsule-cli | #1294's rename PR |
| `skills.yml`, `scripts/skills-check.sh` | clone the old `main` | the import PR |
| Mesh-LLM/capsules-plugin `web-ui/package.json` | `@action-state-group/capsule-viewer` 0.42.0 | the first release from `report/viewer/` (#1628); the npm package keeps its name |

## Issues and pull requests

- GitHub transfers an issue within one owner, and both repositories are in
  `action-state-group`, so the 163 open issues move with `gh issue transfer`, in
  order of number, from a script that appends `old-url -> new-url` to a list. The
  list goes in a tracking issue in evidencebook, linked from the import PR.
  GitHub redirects the old issue URL, so existing links still open. Labels and
  milestones that do not exist in evidencebook are dropped by the transfer; step 2
  first creates the viewer's labels in evidencebook (`gh label list` on both).
  Titles and bodies keep their old numbers; those refer to capsule-viewer and
  the list resolves them.
- Issue bodies carry `#N` links too, which the commit-message rewrite does not reach. Step 2 transfers one issue first and checks where its `#N` links land before moving the other 162 (Sherlock's review).
- Closed issues stay in capsule-viewer, where the history links to them.
- A pull request cannot be transferred. Of the 11 open: #1641, #1639 and
  #1633 land or move as the lane section says; the Dependabot PRs (#1426, #1425,
  #1379, #627) are closed unmerged because Dependabot reopens them at the new path
  from the merged dependabot config; the old PRs #479, #29, #3 and #2 are listed
  for the coordinator to close or move. The numbers are as of 2026-12-20 and
  step 2 re-lists.
- capsule-viewer's README gets one paragraph pointing to `report/viewer/` in
  evidencebook and to the transfer list. Archiving the repository is the project
  lead's call, not step 2's.

## Decisions for the coordinator

1. **Allow merge commits on evidencebook for one merge.** The repository forbids
   them; without one the history cannot arrive intact (no other method keeps the
   imported SHAs). The setting is an admin change, reversible, turned on only for
   the merge and off again after. Needed before step 2's merge, not before the PR.
2. **Step 2's Files** (for the brief): `report/viewer/**` (new), `.github/workflows/viewer.yml`,
   `.github/workflows/viewer-nightly.yml`, `.github/workflows/leak-lint.yml`, `.github/leak_lint_allowlist.txt`,
   `.github/dependabot.yml`, `scripts/pre-push.sh`, `.github/workflows/skills.yml`, `scripts/skills-check.sh`, `CLAUDE.md` (layout row),
   `changelog.d/viewer-import.md`, `docs/design/viewer-import.md`. It touches
   nothing under `report/go`, so it can run beside eb-2102-report-size and
   eb-2125-er-responder.
3. **Required checks.** After the first green run, `viewer result` is added to the
   required checks (branch protection, an admin step).
4. **The watchdog switch** for the page-runtime refresh (coordinator, asg-agent-team-ethan).

None of these is a one-way door: the import adds a subtree and workflows, the
merge setting is flipped back, and the source repository stays intact until
someone archives it.
