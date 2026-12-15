# Working in capsule-viewer

## Before adding something new

Before adding a new component, page, pack, format or pin, name the existing one it extends. If none fits, say why in the PR; a new kind of thing needs the product owner's approval.

## Before you push

Before every push: `scripts/ci-local.sh`, the light check. It runs the lint,
format, type and vet checks, the downstream wording check, and the python, root
js, go and `ts/` tests the diff against origin/main touches
(`scripts/ts-touched.sh`). Run it as `asg-local-check scripts/ci-local.sh`
where that tool is installed: it records each pass and sets `ASG_CHECK_BASE` to
the branch's last one on the same merge base with origin/main, so only what
changed since then selects tests (without one, the whole branch does). The
downstream wording check and `pageruntime.sh --pr` still judge the whole
branch. When `vitest related` would run more than 100 `ts/`
test files, it runs only those that changed, name a changed file or import one
directly, and says how many it left to the `ts` job (a dependency or config
change still runs them all). It needs Google Chrome or
Chromium, network access to github.com and npm's registry for Node 24. `scripts/ci-local.sh --full` runs
every suite locally, the
pixel goldens included (they need Docker, `ci/visual/run.sh`). The full suite is `.github/workflows/ci.yml` on the pull
request (`python`, `js`, `ts` on Node 22 and 24, `visual`, `go`,
`pageruntime`), and it is the merge gate. The nightly
`.github/workflows/ts-full.yml` runs the `ts/` check again against the hosted
runner's current Chrome.

## Rebasing over another pull request's generated files

A rebase that conflicts in a generated file (`ts/test/goldens/contract-report/*.html`,
`go/emitter/testdata/*`, the
`DEFAULT_PACK_SHA256` table in `ts/src/contract-report-wording.ts`) takes no
hand edit (capsule-viewer#1294): take either side of each generated file
(`git checkout --ours -- <file>`; leave the markers in the digest table), run
`scripts/regen-goldens.sh` (it needs `npm ci` in `ts/`; `--pages` also redraws
the page PNGs and the page HTML goldens beside them, and needs Chrome), `git add` what it wrote, and
`git rebase --continue`. A conflict in a source file is resolved by hand first.

The receipt's generated files (`go/receipt/receipt_*.js` but not `receipt_core.js`,
`go/receipt/manifest-*.json`, `go/receipt/kit*.css`, `ts/src/receipt-core.generated.ts`,
`ts/src/receipt-core-words.generated.ts`, `ts/src/seal-shapes.ts`,
`ts/src/amount-format.generated.ts`) are the
outputs of `go generate` in `go/receipt`, and two pull requests that change
its inputs (`receipt_core.js`, `amount-format.js`, `wording-en.json`, `receipt.css`, the kit
stylesheets) can conflict in them (capsule-viewer#1308). They stay committed
(`go/receipt` embeds them for `go get`) and CI still fails when one disagrees with
its inputs. After such a conflict, run `scripts/regen-receipt.sh` (Go and python3
only; `scripts/regen-goldens.sh` runs it first): it merges each conflicted manifest
three ways with its `executable` digests blanked, runs `go generate` (which
overwrites every generated file whole, so no side of one needs taking), and lists
what to `git add` before `git rebase --continue`. It refuses, before writing anything, while an input of the
generator is still conflicted (resolve that by hand and `git add` it first) or
while two hand-edited fields of a manifest conflict (resolve that manifest by
hand, leave `executable` alone, `git add` it, run again).
A receipt change that alters a rendered page also needs `scripts/regen-goldens.sh --pages`, which redraws the receipt page goldens (it needs Chrome).

## Changing shipped wording

A pull request that removes or changes a wording string the pages ship
(`go/receipt/*.js` and `*.json`, `ts/src/*.ts` and `*.json`) breaks any
downstream repository whose tests or pages assert the old words
(capsule-viewer#796 turned red evidencebook-skills' e2e, #729, #732).
`scripts/downstream-wording-check.sh`, which `scripts/ci-local.sh` runs, lists
each removed or changed string, searches shallow clones of evidencebook-skills,
evidencebook, capsule-cli, actionstate-site and Mesh-LLM/capsules-plugin at
their main, and prints each hit as `repo:path:line`. For every hit repository,
open its pull request at the same time and name it in this pull request's body
(or pass `scripts/ci-local.sh --ack <url>`); the check fails until each hit
repository has one. A hit that is plainly not a consumer of the viewer's string (a comment, a
CHANGELOG, another tool's own text that shares the phrase) is acknowledged instead by a comment on
this pull request that lists each hit of that repository as `repo:path:line` with the reason, passed
as `--ack <comment URL>` (`.../pull/N#issuecomment-ID`); it must name every hit of the repository. Before the first push there is no pull request to comment on, so the same audit may be a comment on the wording change's issue in this repository, passed as `--ack .../issues/N#issuecomment-ID`; that audit must give each hit on a line of its own exactly as the check prints it, `repo:path:line: [string]`. Since `.asg-local-check` records a pass only for `scripts/ci-local.sh` with no arguments, give that ack as `DOWNSTREAM_WORDING_ACK=<url> scripts/ci-local.sh` (space-separated URLs, each read exactly like `--ack`) and name the value in the review record beside the `local:` line. It does not search a built viewer page in a downstream repository (an HTML file holding the viewer's own CSP, such as the `testdata/presentation/*/page.html` golden pages: their words are the pinned runtime's and refresh with that repository's viewer pin bump, so no pull request can change them), and a code-string piece beside a placeholder needs 12 characters and a space (JSON pack pieces keep 3). A piece that a string the changed wording files still say contains ("passed", "not checked here" beside a mark that went) counts as kept, not removed (#830); an assertion on one element's exact text can still break then, so check such assertions by hand. A repository it cannot reach is reported as SKIPPED, not
searched: run again with network access before the push (`--strict` fails on a
skip).

## The built page runtime

`go/pageruntime/evidence-graph.iife.js`, its `.sha256`, `pageruntime.go`'s
`Commit` and `TsTree` lines and `go/emitter/runtime-style-hashes.txt` (the CSP
hashes of the styles the runtime inserts, #946) are generated, and a pull request does not commit
them (capsule-viewer#623): CI builds a runtime from your tree for the Go and
`ts/` tests (`scripts/pageruntime.sh --stage`), and after a merge that changed
`ts/` the refresh is a pull request opened by `scripts/pageruntime-refresh.sh`, run
from a person's `gh` login (it needs a `PAGERUNTIME_REFRESH_BEFORE_PUSH` that
writes the review record; see the script's header), or by hand
(`scripts/pageruntime.sh --write` on a clean main). It is not a workflow: GitHub
rejects a push to main past the required checks, a dispatched run's checks do
not count as required, and a pull request opened with `GITHUB_TOKEN` waits for a
person to approve its runs (#623, #637). If your branch still carries them and a rebase conflicts
there, run `scripts/pageruntime.sh --reset`, `git add go/pageruntime go/emitter/runtime-style-hashes.txt`, and
continue the rebase. Run `scripts/pageruntime.sh --stage` only to test locally,
and never commit what it writes. Only a refresh pull request, one that
changes nothing but `go/pageruntime/` and `go/emitter/runtime-style-hashes.txt` (the by-hand refresh above, or the release
refresh in `RELEASING.md`), commits the runtime; a page-code pull request never
does.
