# CLAUDE.md

Guidance for coding agents working on this repository.

## Commands

**Before every push, run `scripts/pre-push.sh`** (evidencebook#1392,
asg-agent-team-ethan#844), through `asg-local-check --heavy` where that gate is
installed (it sets `ASG_CHECK_BASE` to the branch's last pass, and only what
changed since then is checked). It is the light check: for what HEAD changes against `origin/main`,
format, module files, vet and lint, and the tests of what the change touches
(for Go, `go test` and `go test -race` on the touched packages, not on the
packages that import them, except that a change to `deal/go/internal/deal` or
`report/go/internal/book` also runs the plain tests of that launcher's `cmd`, which read their command
trees, evidencebook#1677). `deal/go/internal/deal` runs only when the change
touches it, its plain pass alone as one queue (`PRE_PUSH_DEAL_SHARDS`, default 1,
evidencebook#1079 and #1395); its race pass is the pull request's eight
`capsulectl test (race i/8)` jobs (evidencebook#1404).
When the change touches `deal/go/internal/deal`, `plugin/go/testdata/presentation` or
`deal/go/go.mod` or `go.sum` (the viewer pin), it also runs that package's browser tests
(the DOM snapshots, `TestPresentation*`) in headless Chrome for Testing, found by
`scripts/find-chrome.sh` (`$CAPSULECTL_CHROME`, else the cache `.github/act/chrome.sh`
fills; none found fails the step and says how to get one; evidencebook#1636). A pass
covers the DOM assertions; CI's pinned-fonts overflow run stays CI-only.
`--plan` prints the steps. It prints each step's time and exits nonzero if any
failed; push only when it passes. Do not run the full suite before a push: the
pull request's CI runs it and its required checks hold the merge. A check that
applies to your change but whose job is missing or skipped on the final head is
run locally before merge.

**`scripts/ci-local.sh` reproduces a pull request's CI on this machine**
(evidencebook#1038), when you need to; it is not part of the pre-push check. It
runs every job of every workflow a pull request triggers, read from the workflow
files of HEAD merged into `origin/main`, with [act](https://nektosact.com)
(`brew install act`) on the host and the setup actions replaced by the stand-ins
in `.github/act/`. `--list` names what it cannot run here.

The commands below are what CI runs, by part, for running one by hand:

```bash
# Go: the repository has no root module (evidencebook#1294). test/interop is the module
# github.com/action-state-group/actionstate/test/interop (Go 1.27, unpublished): the interop programs
# and the checks that read other trees; the store core and capsule-adapt are capsule-evidence's.
(cd test/interop && test -z "$(gofmt -l .)" && go mod tidy && git diff --exit-code -- go.mod go.sum)
(cd test/interop && go vet ./... && go test ./... && go test -race ./...)

# The launcher modules (CI: .github/workflows/capsulectl.yml; the report package alone: report.yml):
# capsulectl/ (capsulectl-actionstate, internal/check), deal/go (capsulectl-deal, the deal packages),
# report/go (capsulectl-book, the report package) and internal/plugin (their shared helpers).
# One release embeds one core version, so their capsule-evidence/capsulectl and capsule-cli pins
# agree (plugin/go/scripts/check-core-pins.sh).
for m in plugin/go deal/go report/go internal/plugin; do
  (cd $m && test -z "$(gofmt -l .)" && go mod tidy && git diff --exit-code -- go.mod go.sum)
  (cd $m && go vet ./... && go test ./...)
done
(cd report/go && go test -race .)   # the report package, report.yml

# Rust (rust/, a workspace: the crates evidencebook and actionstate-deal and the
# unpublished interop programs evidencebook-interop; CI: .github/workflows/rust.yml)
(cd rust && evidencebook/scripts/check-vocabulary.sh)   # the crate carries no deployment vocabulary
(cd rust && cargo fmt --all -- --check)
(cd rust && cargo clippy --locked --all-targets --all-features -- -D warnings)
(cd rust && cargo test --locked --all-features)
(cd rust && RUSTDOCFLAGS="-D warnings" cargo doc --locked --no-deps --all-features)
(cd rust && cargo package --locked --list -p evidencebook)
# `cargo publish --locked --dry-run -p evidencebook --all-features` runs only once capsule-evidence-store is on
# crates.io (rust.yml's DEPS_ON_CRATES_IO)
(cd rust && cargo build --locked -p evidencebook-interop)   # the runs the rust.yml interop job checks

# The engine (engine/, vectors/engine/; CI: engine.yml): its own check script, as the workflow runs it
engine/scripts/check.sh            # the full check; --light before a push (scripts/pre-push.sh runs it)

# The skills tree (compiler/, judge/, packs/, skills/, examples/, vectors/skills/; CI: .github/workflows/skills.yml):
# its own check script, as the workflow runs it; --light before a push (scripts/pre-push.sh runs it)
scripts/skills-check.sh
python3 .github/test_neutrality_scan_skills.py   # the neutrality scanner's tests, the one scan of the whole tree (needs PyYAML)

# Python (python/, the package capsule-evidencebook, imported as evidencebook;
# CI: the python job in ci.yml)
(cd python && python -m venv .venv && .venv/bin/pip install -e ".[test]" && .venv/bin/python -m pytest -q)
# The deal record profiles (deal/python/, the distribution actionstate-deal, imported as
# actionstate_deal; evidencebook#1282), in the same venv
(cd python && .venv/bin/pip install -e "../deal/python[test]") && (cd deal/python && ../../python/.venv/bin/python -m pytest -q)

# Third-party verifier guide: every command and value of docs/THIRD-PARTY-VERIFIER.md
# (CI: the verifier-pack job in ci.yml; needs network access)
WORK=$(mktemp -d) EB_DIR=$PWD test/cleanroom/run.sh

# Shelf vectors (testdata/shelf) and the storage interlock (CI: shelf-interlock in ci.yml);
# regenerate the vectors only for an intended change
# The vectors are written by capsule-evidence's go/store tests; copy them from there.
# The Go side is capsule-evidence's go/store/interop/shelf, built from test/interop's requirement. It reads
# go/store/testdata/shelf under its working directory, so run it where that is this testdata (CI: shelf-interlock).
go -C test/interop build -o /tmp/shelf-go-bin github.com/action-state-group/capsule-evidence/go/store/interop/shelf
mkdir -p /tmp/shelf-cwd/go/store && ln -sfn "$PWD/testdata" /tmp/shelf-cwd/go/store/testdata
printf '#!/bin/sh\ncd /tmp/shelf-cwd && exec /tmp/shelf-go-bin "$@"\n' > /tmp/shelf-go && chmod +x /tmp/shelf-go
(cd rust && cargo build --locked -p evidencebook-interop --bin shelf) && dir=$(mktemp -d) && /tmp/shelf-go write "$dir/s" && /tmp/shelf-go continue "$dir/s" \
  && /tmp/shelf-go dump "$dir/s" | cmp testdata/shelf/after-continue.json -
# The migrate phase (evidencebook#461): any language migrates a shelf another wrote
/tmp/shelf-go migrate "$dir/s" && /tmp/shelf-go dump "$dir/s" | cmp testdata/shelf/after-migrate.json -
# The record time phase (evidencebook#461 §2.6) on the migrated shelf, any language, from the repository root
/tmp/shelf-go record-time "$dir/s" && /tmp/shelf-go dump "$dir/s" | cmp testdata/shelf/after-record-time.json -
# The Rust side (feature `shelf`): Go writes, Rust continues; the interlock job runs every pair of Go, Python and Rust
(cd rust && cargo build --locked -p evidencebook-interop --bin shelf)
dir=$(mktemp -d) && /tmp/shelf-go write "$dir/s" && rust/target/debug/shelf continue "$dir/s" \
  && /tmp/shelf-go dump "$dir/s" | cmp testdata/shelf/after-continue.json -

# Row status (deal/go/rowstatus/, rust row_status, python row_status): the shared vectors, then Go, Rust
# and Python on the same random inputs (CI: row-status-diff in ci.yml)
python3 testdata/row-status/generate.py testdata/row-status/vectors.json && git diff --exit-code testdata/row-status
go -C deal/go build -o /tmp/rs-go ./test/interop/row-status && (cd rust && cargo build --locked -p evidencebook-interop --bin row-status) \
  && python/.venv/bin/python deal/go/test/interop/row-status/diff.py /tmp/rs-go rust/target/debug/row-status

# x-deal-v1 in Go, Rust and Python (deal/go/dealprofile/xdealv1, rust actionstate_deal::v1, python actionstate_deal.v1):
# records mutated from the fixtures and books from the vectors, on random inputs; Python on the
# kinds it implements (CI: deal-v1-diff in ci.yml)
go -C deal/go build -o /tmp/dv1-go ./test/interop/deal-v1 && (cd rust && cargo build --locked -p evidencebook-interop --bin deal-v1) \
  && python3 deal/go/test/interop/deal-v1/diff.py /tmp/dv1-go rust/target/debug/deal-v1 --python python/.venv/bin/python --n 4000 --seed 1
# The Go types Python reads x-deal-v1 records into; regenerate only for an intended change
EB_WRITE_TYPES_TABLE=1 go -C deal/go test -run TestTypesTable ./dealprofile/xdealv1

# The subject convention v0 (capsule-evidence go/store/subject.go, re-exported here; rust subject
# and subject_bundle; evidencebook#1012):
# Go, Rust and Python verify the bundles of testdata/subject, unchanged and mutated, the same way
# (CI: subject-diff in ci.yml), and the subject phase of the shelf script on a shelf
# another language wrote (CI: shelf-interlock). The vectors are written by capsule-evidence's go/store
# tests (TestSubjectVectors, TestSubjectAdmissionVectors); copy them from there.
go -C test/interop build -o /tmp/subject-go ./subject && (cd rust && cargo build --locked -p evidencebook-interop --bin subject) \
  && python3 test/interop/subject/diff.py /tmp/subject-go --rust rust/target/debug/subject --python python/.venv/bin/python --n 4000 --seed 1
(cd rust && cargo build --locked -p evidencebook-interop --bin shelf) && dir=$(mktemp -d) && /tmp/shelf-go write "$dir/s" && /tmp/shelf-go continue "$dir/s" \
  && rust/target/debug/shelf subject "$dir/s" && /tmp/shelf-go dump "$dir/s" | cmp testdata/shelf/after-subject.json -

# The Goose loop reference (python/examples/goose; CI: the goose job in ci.yml): its node is a
# capsulectl-deal profile. Needs the plugin built from this checkout and capsule-engine's `capsule-engine`
# command (built from `engine/go` of this checkout, as CI does), the scripted two-node run over MCP stdio (about six minutes:
# reports rest on cadence ticks), Go's check of every bundle and of the model-call Capsule, and the
# loop's commitment checker (each check skips when its variable is unset)
(cd python && python -m venv .venv && .venv/bin/pip install pytest cryptography "mcp==2.3.0" "websockets==17.4")
go -C deal/go build -o /tmp/goose-bin/capsulectl-deal ./cmd/capsulectl-deal
go -C engine/go build -o /tmp/goose-bin/capsule-engine ./cmd/capsule-engine
GOOSE_CAPSULECTL_DEAL=/tmp/goose-bin/capsulectl-deal GOOSE_CAPSULE_ENGINE=/tmp/goose-bin/capsule-engine GOOSE_GO_CHECK=1 \
  python/.venv/bin/python -m pytest -q python/examples/goose/tests

# Release helper
python -m pytest -q .github/test_release.py

# Interoperability (test/interop/): Go programs that write or read files, and
# Python checks from the other implementations. Each needs a sibling checkout
# or package: ci.yml checks the sibling repositories out at their default branch head and
# pins the PyPI packages; for example, with `agent-action-capsule`,
# `checkpointed-local-log` and `capsule-emit` installed at their pinned versions:
dir=$(mktemp -d)
go -C test/interop run ./bundle "$dir/book" "$dir/bundle.json" "$dir/refusal.json"
python test/interop/python-aac/verify_bundle.py "$dir/bundle.json"
python test/interop/python-cll/verify_bundle.py "$dir/bundle.json"
```

CI (`ci.yml`) also runs the evidence interop profile, personal-history and
registry conformance jobs against the agent-action-capsule commit `.github/aac-ref` names (not its main until the consumers speak evidence-interop/3, capsule-evidence#1167),
checked out at run time with the resolved commit printed in the job log and step
summary (the released PyPI packages stay at their pinned versions); read the job
for the exact steps before changing what they cover.
`rust.yml`'s jobs run only when a path in its `on.push.paths` list changes
(`rust/`, the shared vectors under `testdata/`, `deal/go/rowstatus/`, `deal/go/dealprofile/`,
the Go and Python interop programs it compares with, and the root Go package's
`*.go`, `go.mod` and `go.sum`); `capsulectl.yml` and `report.yml` likewise.

**What a pull request runs in CI (evidencebook#925).** The full suite, except
the heavy race passes: the `ci`, `capsulectl`, `rust` and `report` workflows run on every pull request and skip the jobs
their changes do not reach (the `CI scripts` job runs on every pull request), and each ends in one aggregate job that passes when every job passed or was skipped:
`CI result`, `capsulectl result`, `Rust result` and `report result`. Those four,
`leak-lint` and `fragments` are the checks to require. On a pull request the race detector runs only over the packages
the change reaches (`.github/scripts/race-packages.sh`);
`deal/go/internal/deal` is raced, in eight shards, only when the change touches
it, what shards it, or the module's `go.mod` or `go.sum` (evidencebook#1404, #1614); the Goose loop runs only when its own
files, or `deal/go/internal/deal`'s Go files or wording, change. Push to main and the nightly (ci.yml and capsulectl.yml) run
everything, and a red run there opens or comments on one `ci-red` issue per
workflow (`.github/scripts/report-failure.sh`), which the coordinator's
watchdog routes the same day. `bash .github/scripts/ci-scripts_test.sh` tests
the planning scripts.
`leak-lint.yml` scans public material for internal workflow
text.

## Layout

| Path | Contents |
|---|---|
| `test/interop/` | the unpublished Go module `github.com/action-state-group/actionstate/test/interop` (evidencebook#1294): the interop programs, plus the checks that read other trees (`goose-limit`, `port-parity`); it requires capsule-evidence's store and imports no capsule-engine or deal package (evidencebook#1282, checked in CI). There is no root module: the store core, `capsule-adapt` and the vector packages are capsule-evidence's (capsule-evidence#537) |
| `deal/go/agentact/` | Go package `agentact` (under `deal/go`, evidencebook#1294): `RecordAct` and `EvaluatePack`, the book owner's agent acts and a capsule-engine rules pack over them (the front door), and the Examples that run capsule-engine |
| `engine/`, `vectors/engine/` | the engine imported from capsule-engine with its history (evidencebook#1291): `engine/go`, `engine/python`, `engine/rust`, with its own README, AGENTS.md and RELEASING.md (not yet reconciled with this repository's); its conformance vectors are `vectors/engine/`; its checks are `.github/workflows/engine.yml` (`engine result`) and `engine/scripts/check.sh`, which `scripts/pre-push.sh` runs with `--light` |
| `compiler/`, `judge/`, `packs/`, `skills/`, `examples/`, `vectors/skills/`, `docs/skills/` | evidencebook-skills, imported with its history (evidencebook#1292): `compiler/` is its pack tooling (compiler, evaluators, specs, terms studio, contracts, wording, vocabulary, the pack schema), `judge/` its judged-row, daily and weekly runs, calibration and report scripts (`judge/judges/` the judge backends), `compiler/tests` and `judge/tests` its tests (fixtures in `vectors/skills/`), `examples/` its demos (`demo/` there), `docs/skills/` its docs and README; its checks are `.github/workflows/skills.yml` (`skills result`), `neutrality-skills.yml` and `scripts/skills-check.sh`, which `scripts/pre-push.sh` runs with `--light`; the hosted sellers' deploy is `hosted-sellers-deploy.yml` (see `examples/ard/hosted/DEPLOY.md`) |
| `deal/go/` | the nested module `github.com/action-state-group/actionstate/deal/go` (evidencebook#1293): the Go package `deal` (the calls that seal an x-deal-v1 deal's records on an evidence-book shelf and keep local deal state), `dealprofile` (the x-deal-v0 profile: names, fingerprints, record payload and checks, report payload, step Capsule members; `x-deal-v0/` holds PROFILE.md, the schemas, fixtures and `check_profile.py`; `x-deal-v1/` and `xdealv1/` are the v1 profile), the launcher `capsulectl-deal` (`cmd/capsulectl-deal`, `internal/deal`; moved from evidencebook-deal with its history, evidencebook#610), `agentactexample` (the examples that run capsule-engine), its scripts, `third_party/unicode`, `testdata/` and the deal interop programs under `test/interop/` |
| `deal/rust/`, `deal/python/` | the Rust crate and the Python distribution of the deal record profiles (rows below and above) |
| `report/viewer/` | the capsule-viewer, imported with its history (evidencebook#1629, `docs/design/viewer-import.md`): its Python package (`src/`, `tests/`), JavaScript tests (`js-tests/`), the npm package `@action-state-group/capsule-viewer` (`ts/`), the Go module `github.com/action-state-group/actionstate/report/viewer/go` (`go/`, renamed by #1294) and the page runtime it ships (`go/pageruntime`, refreshed once per release by the release flow, `scripts/pageruntime.sh --write`); its checks are `.github/workflows/viewer.yml` (`viewer result`) and `viewer-nightly.yml`; run its own scripts from `report/viewer/`; its release workflows under `report/viewer/.github/workflows/` are inactive until #1628 |
| `report/go/` | the nested module `github.com/action-state-group/actionstate/report/go`: package `report`, which renders a verified Result-rooted bundle into an offline page and seals the page's digest (what `capsulectl book report` runs), and the launcher `capsulectl-book` (`cmd/capsulectl-book`, `internal/book`, over books, with `scripts/bookdemo`); its own module so the root's graph gains no CLI |
| `internal/plugin/` | the private module of the helpers the three launcher modules share (evidencebook#1293); not tagged, required at a pseudo-version |
| `capsulectl/` | the nested module `github.com/action-state-group/actionstate/plugin/go`: the `capsulectl-actionstate` launcher and `internal/check`, the release scripts (`scripts/release-build.sh` builds all three launchers) and `testdata/presentation`, which deal/go and report/go also read; `skills/deal` (at the repository root) is the one agent skill for both launchers (evidencebook#995); one company release `actionstate/v*` carries capsulectl-book, capsulectl-deal and capsulectl-actionstate, and the three modules resolve the same core |
| `capsulectl/` | the nested module `github.com/action-state-group/actionstate/plugin/go`: two capsulectl plugins, the launchers `capsulectl-book` (`cmd/capsulectl-book`, `internal/book`, over books) and `capsulectl-deal` (`cmd/capsulectl-deal`, `internal/deal`, over deals; moved from evidencebook-deal with its history, evidencebook#610); neither links the other's package; `skills/deal` is the one agent skill for both (evidencebook#995); its own CI workflow and one company release `actionstate/v*` for both |
| `rust/evidencebook/` | crate `evidencebook`: a re-export of capsule-evidence's Rust store (`rust/capsule-emit-store`, package `capsule-evidence-store`), where store changes are made (deprecated; `row_status` moved to `actionstate-deal`, evidencebook#2061); move the pin in the three `Cargo.toml` files together (capsule-evidence-artifact comes from the same commit) |
| `deal/rust/` | crate `actionstate-deal` (lib `actionstate_deal`): the x-deal-v0 and x-deal-v1 deal record profiles over capsule-evidence's store crate, feature `shelf` for the holder (evidencebook#1282); `row_status` (Go's `rowstatus`, moved here from `evidencebook`, evidencebook#2061); the `standard_history/1` derivation and the `/1` and `/3` card checks (evidencebook#1624), whose shared verdicts are `testdata/staple/card-check.json` (`EB_WRITE_CARD_CHECK_VECTORS=1 go -C internal/plugin test -run TestCardCheckVectors ./standardhistory` rewrites it) |
| `rust/interop/` | `evidencebook-interop` (not published): the crate's Personal-Agent History and interop-profile runs, which the Rust CI `interop` job checks against the vectors and the Go runs, and the Rust side of the shelf storage interlock (bin `shelf`, `shelf-interlock` in ci.yml) |
| `python/` | the Python package `capsule-evidencebook` (import `evidencebook`): a re-export of capsule-evidence's Python store (`python-store`, pinned in `python/pyproject.toml`), where store changes are made, plus `failure`; `deal/python/` is the distribution `actionstate-deal` (import `actionstate_deal`): the x-deal-v0 and x-deal-v1 profiles, `row_status`, the Standard History derivation and the `evidence` facade (moved from `python/`, evidencebook#2611); `python/countersign/` is the distribution `capsule-countersign` (import `capsule_countersign`): the countersign extension mounted on capsule-anchor through its `capsule_anchor.extensions` hook (moved from capsule-anchor, evidencebook#1885); the core package is on PyPI, `actionstate-deal` and `capsule-countersign` are not published |
| `test/interop/` | cross-implementation programs and checks that CI runs |
| `testdata/` | vectors and fixtures the Go, Rust and Python tests read |
| `schemas/`, `docs/` | the record header schema and vendored schemas; design notes, the interop PRD and the adapter and verifier guides |

The Go module stays at the repository root. Moving it into `go/` would change
its module path for every consumer.

The implementations follow the Agent Action Capsule specification and the
evidence request draft in `action-state-group/agent-action-capsule`, and embed
the Checkpointed Local Log from `action-state-group/checkpointed-local-log`.
Use their canonicalization and verification rather than reimplementing them.

## Rules

- Before adding a new component, page, pack, format or pin, name the existing one it extends. If none fits, say why in the PR; a new kind of thing needs the product owner's approval.
- Commits use conventional commit messages and a DCO sign-off
  (`git commit -s`). Do not add AI attribution trailers.
- New behavior needs tests in the same change, including error paths.
- A user-visible change adds a fragment `changelog.d/<short-name>.md`, not an edit to a
  changelog, so parallel pull requests never conflict there. It holds the entry for
  `CHANGELOG.md` (Go); start it with `<!-- changelog: rust/evidencebook/CHANGELOG.md -->` (Rust) or
  `<!-- changelog: python/CHANGELOG.md -->` (Python) for those. See
  [changelog.d/README.md](changelog.d/README.md).

## Releases

Follow [RELEASING.md](RELEASING.md). In short: one company release, `actionstate/v<V>`, publishes every company
package (`.github/company-packages.json`) and pairs with a released capsulectl core without sharing its version.
Run **Release · Prepare** with `company`, merge its pull request, and a maintainer pushes `actionstate/v<V>` at
the merge commit; `release.yml` runs the phases, and an environment reviewer approves it. The final pointer releases of the old names are cut from protected
`deprecate/<name>` branches (RELEASING.md, Final releases of the old names). Never create release tags by hand: `actionstate/v*` and
`report/v*` are pushed by a maintainer, the per-package and Go module tags by `release.yml`. Do not rename `publish-rust.yml`,
`publish-python.yml`, `publish-ts.yml` or `release.yml`: a trusted publisher or the attestation identity names each,
so publishing breaks until the registry is updated first.
`.github/release.py` and `.github/test_release.py` are copies shared with the other
action-state-group repositories (capsule-evidence's copy also handles `dependents`);
change them in all of them together.
