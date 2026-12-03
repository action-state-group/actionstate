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
# directory they write to.
killtree() {
  local child
  for child in $(pgrep -P "$1"); do killtree "$child"; done
  kill -TERM "$1" 2>/dev/null || true
}
cleanup() {
  local status=$?
  if [ -n "$light_pid" ]; then
    killtree "$light_pid"
    wait "$light_pid" 2>/dev/null || true
    # A failed or interrupted run still shows what the light sections said,
    # a failure of theirs included.
    if [ "$status" -ne 0 ] && [ -s "$tmp/light.log" ]; then
      echo "== light sections (python, js, go), stopped:" >&2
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

# ci.yml: pageruntime. It checks the committed runtime, so it runs before the
# next step replaces that file; as on a pull request, the check applies only
# when the diff against origin/main changes the runtime.
git fetch -q origin main
scripts/pageruntime.sh --pr
# AGENTS.md "Changing shipped wording": a removed or changed wording string
# that a downstream repository uses needs that repository's pull request named.
scripts/tests/downstream-wording-check-test.sh
scripts/downstream-wording-check.sh "${acks[@]+"${acks[@]}"}"
scripts/pageruntime-squash-test.sh
scripts/pageruntime-refresh-test.sh

# ci.yml: go's formatting and module-file check, before the staging below
# changes go/pageruntime.
(cd go && test -z "$(gofmt -l .)" && go mod tidy && test -z "$(git status --porcelain -- .)")

# Page-code pull requests do not commit go/pageruntime's runtime (#623): the
# go and ts jobs test one built from this tree, unless the committed one is
# fresh. cleanup puts the files it changes back.
cp go/pageruntime/evidence-graph.iife.js "$tmp/runtime.js"
cp go/pageruntime/evidence-graph.iife.js.sha256 "$tmp/runtime.sha256"
cp go/pageruntime/pageruntime.go "$tmp/pageruntime.go"
scripts/pageruntime.sh --stage

# The light sections (ci.yml's python, js and go jobs) run one
# after another in the background, beside the ts/ legs in the foreground: they
# share no files with ts/ (python uses .venv, js the root node_modules, go its
# module). They run one at a time, and the
# root js suite gets two vitest workers, so the machine carries the ts/ vitest
# pool (its CPU count less one) plus at most two more workers (#466).
light() {
  set -euo pipefail
  # ci.yml: python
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
  npm install --no-audit --no-fund
  version="$(node -p 'require("./ts/package.json").dependencies["@action-state-group/agent-action-capsule"]')"
  git init -q "$tmp/aac-ts"
  git -C "$tmp/aac-ts" fetch -q --depth 1 "$aac" "refs/tags/ts/v$version"
  git -C "$tmp/aac-ts" checkout -q FETCH_HEAD
  AAC_TS_SRC="$tmp/aac-ts/ts/src" npm test -- --minWorkers=1 --maxWorkers=2

  # ci.yml: go
  (cd go && go vet ./... && go test -race ./...)

}
light > "$tmp/light.log" 2>&1 &
light_pid=$!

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
  echo "== ts/ npm run check on Node $v"
  (cd ts && npx -y -p "node@$v" -- npm ci --no-audit --no-fund \
    && npx -y -p "node@$v" -- npm run check)
done

# ci.yml: visual, the pixel goldens of the nine page kinds in the pinned
# Playwright image (capsule-viewer#879, docs/visual-goldens.md). It needs
# Docker on an arm64 machine (Apple silicon: Docker Desktop or Colima) and
# fails without it; it never falls back to this machine's Chrome.
echo "== ci/visual/run.sh (pixel goldens)"
scripts/tests/visual-run-memory-test.sh
ci/visual/run.sh

# The light sections' result, and their log either way.
light_status=0
wait "$light_pid" || light_status=$?
light_pid=
cat "$tmp/light.log"
if [ "$light_status" -ne 0 ]; then
  echo "error: a light section (python, js or go) failed; its output is above" >&2
  exit "$light_status"
fi
echo "ci-local: every check passed"
