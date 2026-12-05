#!/usr/bin/env bash
# Local gate, run from anywhere in the repository before every push:
#
#   scripts/ci-local.sh          # every job ci.yml runs on a pull request,
#                                # the whole ts/ check on Node 22 and 24 included
#   scripts/ci-local.sh --full   # the same: nothing main or the nightly runs
#                                # is left out of the default
#   scripts/ci-local.sh --ack https://github.com/OWNER/REPO/pull/N
#                                # also names a downstream pull request for
#                                # the downstream wording check (repeatable;
#                                # the pull request body's links count too)
#   scripts/ci-local.sh --ack https://github.com/action-state-group/capsule-viewer/pull/N#issuecomment-ID
#                                # an audit comment of this pull request that
#                                # lists each hit as repo:path:line, for hits
#                                # that do not consume the viewer's string
#
# Under the machine gate (asg-gate) ASG_GATE_CPUS holds this run's CPU share,
# and each ts/ vitest run gets that many workers; unset, vitest keeps its
# default (the CPU count less one). Each phase starts with a "== <UTC time>"
# line, so a log breaks the wall time down (#604).
#
# Needs python3, Node and npm, Go, Docker on arm64 (ci/visual/run.sh), Google Chrome (the ts/ browser tests skip
# without one; CI fails instead, and so does this), network access to
# github.com (the agent-action-capsule comparisons fetch the revisions the
# scripts pin, as CI does) and npm's registry, to fetch Node 22 and 24 with
# `npx node@<version>`.
set -euo pipefail
cd "$(dirname "$0")/.."

acks=()
while [ $# -gt 0 ]; do
  case "$1" in
    --full) shift ;;
    --ack) acks+=(--ack "${2:?--ack needs a URL}"); shift 2 ;;
    *) echo "usage: scripts/ci-local.sh [--full] [--ack PR_URL]..." >&2; exit 2 ;;
  esac
done

tmp="$(mktemp -d)"
light_pid=
# On exit or interrupt, stop the background sections first, then remove the
# directory they write to. They run in a process group of their own (started
# under `set -m` below), so one signal reaches every process they started,
# including one forked while the signal is sent; the wait gives them 10 s to
# exit before the group is killed outright.
stop_light() {
  local _
  kill -TERM -- "-$light_pid" 2>/dev/null || true
  wait "$light_pid" 2>/dev/null || true
  for _ in $(seq 50); do
    kill -0 -- "-$light_pid" 2>/dev/null || return 0
    sleep 0.2
  done
  kill -KILL -- "-$light_pid" 2>/dev/null || true
}
cleanup() {
  local status=$?
  if [ -n "$light_pid" ]; then
    stop_light
    # A failed or interrupted run still shows what the light sections said,
    # a failure of theirs included.
    if [ "$status" -ne 0 ] && [ -s "$tmp/light.log" ]; then
      echo "== light sections (refresh test, python, js, go), stopped:" >&2
      cat "$tmp/light.log" >&2
    fi
  fi
  # Put back the runtime and record the staging step below replaced, with
  # whatever uncommitted edits they carried.
  if [ -f "$tmp/pageruntime.go" ]; then
    cp "$tmp/runtime.js" go/pageruntime/evidence-graph.iife.js
    cp "$tmp/runtime.sha256" go/pageruntime/evidence-graph.iife.js.sha256
    cp "$tmp/pageruntime.go" go/pageruntime/pageruntime.go
  fi
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 130' INT TERM
aac=https://github.com/action-state-group/agent-action-capsule.git
phase() { printf '== %s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"; }

# ts/'s `npm run check` is a chain of npm scripts (ts/package.json), so a
# --maxWorkers flag on it would reach its last script, not vitest. vitest reads
# VITEST_MAX_WORKERS into its maxWorkers instead, wherever it runs in the chain
# (vitest 4: resolveConfig). It is set on the two ts/ legs only: the root js
# suite in the background keeps its own --maxWorkers=2, which the variable
# would override. Without ASG_GATE_CPUS the legs run with the variable
# removed, so one exported by the caller does not stand in for vitest's default.
vitest_env=(-u VITEST_MAX_WORKERS)
vitest_workers="vitest default"
if [ -n "${ASG_GATE_CPUS+set}" ]; then
  cores="$(getconf _NPROCESSORS_ONLN)"
  case "$ASG_GATE_CPUS" in
    '' | *[!0-9]* | 0*) bad=true ;;
    *) [ "${#ASG_GATE_CPUS}" -le "${#cores}" ] && [ "$ASG_GATE_CPUS" -le "$cores" ] && bad=false || bad=true ;;
  esac
  if $bad; then
    echo "error: ASG_GATE_CPUS must be a whole number from 1 to this machine's $cores CPUs, not '$ASG_GATE_CPUS'" >&2
    exit 2
  fi
  vitest_env=(VITEST_MAX_WORKERS="$ASG_GATE_CPUS")
  vitest_workers="$ASG_GATE_CPUS (ASG_GATE_CPUS)"
fi

# ci.yml: pageruntime. It checks the committed runtime, so it runs before the
# next step replaces that file; as on a pull request, the check applies only
# when the diff against origin/main changes the runtime.
phase "git fetch origin main"
git fetch -q origin main
phase "pageruntime.sh --pr"
scripts/pageruntime.sh --pr
# AGENTS.md "Changing shipped wording": a removed or changed wording string
# that a downstream repository uses needs that repository's pull request named.
phase "downstream-wording-check-test.sh"
scripts/tests/downstream-wording-check-test.sh
phase "downstream-wording-check.sh"
scripts/downstream-wording-check.sh "${acks[@]+"${acks[@]}"}"
phase "pageruntime-squash-test.sh"
scripts/pageruntime-squash-test.sh

# ci.yml: go's formatting and module-file check, before the staging below
# changes go/pageruntime.
phase "go fmt and go mod tidy"
(cd go && test -z "$(gofmt -l .)" && go mod tidy && test -z "$(git status --porcelain -- .)")

# Page-code pull requests do not commit go/pageruntime's runtime (#623): the
# go and ts jobs test one built from this tree, unless the committed one is
# fresh. cleanup puts the files it changes back.
cp go/pageruntime/evidence-graph.iife.js "$tmp/runtime.js"
cp go/pageruntime/evidence-graph.iife.js.sha256 "$tmp/runtime.sha256"
cp go/pageruntime/pageruntime.go "$tmp/pageruntime.go"
phase "pageruntime.sh --stage"
scripts/pageruntime.sh --stage

# The light sections (ci.yml's python, js and go jobs, and the refresh
# script's test) run one after another in the background, beside the ts/ legs
# in the foreground: they share no files with ts/ (python uses .venv, js the
# root node_modules, go its module, and the refresh test clones HEAD into
# temporary trees with their own ts/node_modules, which its own EXIT trap
# removes when cleanup stops it). They run one at a time, and the
# root js suite gets two vitest workers, so the machine carries the ts/ vitest
# pool (ASG_GATE_CPUS workers under the gate, else its CPU count less one) plus
# at most two more workers (#466, #604).
light() {
  set -euo pipefail
  phase "light: pageruntime-refresh-test.sh"
  scripts/pageruntime-refresh-test.sh

  # ci.yml: python
  phase "light: python"
  python3 -m venv .venv >/dev/null 2>&1 || true
  .venv/bin/pip install -q -e ".[dev]"
  .venv/bin/ruff check src tests
  .venv/bin/pytest -q
  .venv/bin/python schemas/check_presentation_manifest_examples.py
  .venv/bin/python schemas/check_contract_report_examples.py
  rev="$(.venv/bin/python scripts/check-moved-spec.py --rev)"
  vendored="$(.venv/bin/python scripts/check-vendored-aac.py --print-rev)"
  git init -q "$tmp/aac"
  git -C "$tmp/aac" fetch -q --depth 1 "$aac" "$rev" "$vendored"
  .venv/bin/python scripts/check-moved-spec.py --aac "$tmp/aac"
  .venv/bin/python scripts/check-vendored-aac.py --aac "$tmp/aac" --rev "$vendored"
  rev="$(.venv/bin/python scripts/check-chart-golden.py --rev)"
  git init -q "$tmp/aac-charts"
  git -C "$tmp/aac-charts" fetch -q --depth 1 "$aac" "$rev"
  .venv/bin/python scripts/check-chart-golden.py --aac "$tmp/aac-charts"
  # Warns, never fails, as in CI: a failed clone or comparison only warns.
  if ! { git clone -q --depth 1 "$aac" "$tmp/aac-main" \
    && .venv/bin/python scripts/check-vendored-aac.py --aac "$tmp/aac-main"; }; then
    echo "warning: vendored agent-action-capsule files differ from its main, or its main could not be fetched; re-vendor them with the next AAC pin bump" >&2
  fi
  .venv/bin/pytest -q .github/test_release.py
  .venv/bin/pytest -q .github/test_leak_lint.py

  # ci.yml: js, with AAC's source at the tag of the version ts/package.json
  # depends on, for the vendored AAC shape comparisons
  phase "light: js"
  npm install --no-audit --no-fund
  version="$(node -p 'require("./ts/package.json").dependencies["@action-state-group/agent-action-capsule"]')"
  git init -q "$tmp/aac-ts"
  git -C "$tmp/aac-ts" fetch -q --depth 1 "$aac" "refs/tags/ts/v$version"
  git -C "$tmp/aac-ts" checkout -q FETCH_HEAD
  AAC_TS_SRC="$tmp/aac-ts/ts/src" npm test -- --minWorkers=1 --maxWorkers=2

  # ci.yml: go
  phase "light: go"
  (cd go && go vet ./... && go test -race ./...)
  phase "light: done"
}
set -m
light > "$tmp/light.log" 2>&1 &
light_pid=$!
set +m

# ci.yml: ts, as pull requests and ts-full.yml run it: the whole `npm run
# check` on Node 22 and 24, one after the other, since both use ts/node_modules
# and ts/dist. `npx -p node@<v>` puts that Node first on PATH, so npm and the
# scripts it runs use it. The Chrome candidates are
# test/chart-browser.test.ts's, without Playwright's own Chromium.
chrome=false
for c in "${AAC_CHROMIUM_PATH:-}" /usr/bin/google-chrome /usr/bin/google-chrome-stable \
  /usr/bin/chromium /usr/bin/chromium-browser \
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"; do
  [ -n "$c" ] && [ -x "$c" ] && chrome=true
done
$chrome || { echo "error: no Chrome or Chromium; the ts/ browser tests would skip" >&2; exit 1; }
for v in 22 24; do
  phase "ts/ npm ci on Node $v"
  (cd ts && npx -y -p "node@$v" -- npm ci --no-audit --no-fund)
  phase "ts/ npm run check on Node $v, vitest maxWorkers: $vitest_workers"
  (cd ts && env "${vitest_env[@]}" npx -y -p "node@$v" -- npm run check)
done

# ci.yml: visual, the pixel goldens of the nine page kinds in the pinned
# Playwright image (capsule-viewer#879, docs/visual-goldens.md). It needs
# Docker on an arm64 machine (Apple silicon: Docker Desktop or Colima) and
# fails without it; it never falls back to this machine's Chrome.
phase "visual-run-memory-test.sh"
scripts/tests/visual-run-memory-test.sh
phase "ci/visual/run.sh (pixel goldens)"
ci/visual/run.sh

# The light sections' result, and their log either way.
phase "waiting for the light sections"
light_status=0
wait "$light_pid" || light_status=$?
light_pid=
cat "$tmp/light.log"
if [ "$light_status" -ne 0 ]; then
  echo "error: a light section (refresh test, python, js or go) failed; its last \"== ... light:\" line above names it" >&2
  exit "$light_status"
fi
phase "done"
echo "ci-local: every check passed"
