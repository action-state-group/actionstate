#!/usr/bin/env bash
# The light local check, run from anywhere in the repository before every push
# (.asg-local-check): lint, format, type and vet checks, the whole python, root
# js and go suites (a few minutes), and the ts/ tests the diff against
# origin/main touches (scripts/ts-touched.sh). The full suite, the ts/ check on
# Node 22 and 24 and the visual goldens included, runs on every pull request
# (ci.yml) and is the merge gate.
#
#   scripts/ci-local.sh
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
# and each vitest run gets that many workers; unset, vitest keeps its default.
# Each phase starts with a "== <UTC time>" line.
#
# Needs python3, Node and npm, Go, Google Chrome (the browser tests skip
# without one; CI fails instead, and so does this), network access to
# github.com (the agent-action-capsule comparisons fetch the revisions the
# scripts pin, as CI does) and npm's registry, to fetch Node 24.
set -euo pipefail
cd "$(dirname "$0")/.."

acks=()
while [ $# -gt 0 ]; do
  case "$1" in
    --ack) acks+=(--ack "${2:?--ack needs a URL}"); shift 2 ;;
    *) echo "usage: scripts/ci-local.sh [--ack PR_URL]..." >&2; exit 2 ;;
  esac
done

tmp="$(mktemp -d)"
cleanup() {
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

root_workers=()
if [ -n "${ASG_GATE_CPUS+set}" ]; then
  case "$ASG_GATE_CPUS" in
    '' | *[!0-9]* | 0*)
      echo "error: ASG_GATE_CPUS must be a whole number above 0, not '$ASG_GATE_CPUS'" >&2
      exit 2 ;;
  esac
  root_workers=(--minWorkers=1 "--maxWorkers=$ASG_GATE_CPUS")
fi

chrome=false
for c in "${AAC_CHROMIUM_PATH:-}" /usr/bin/google-chrome /usr/bin/google-chrome-stable \
  /usr/bin/chromium /usr/bin/chromium-browser \
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"; do
  [ -n "$c" ] && [ -x "$c" ] && chrome=true
done
$chrome || { echo "error: no Chrome or Chromium; the browser tests would skip" >&2; exit 1; }

phase "git fetch origin main"
git fetch -q origin main
base="$(git merge-base HEAD origin/main)"
# What this change touches, uncommitted and new files included; read before the
# runtime staging below rewrites go/pageruntime.
{ git -c core.quotePath=false diff --name-only --no-renames "$base"
  git -c core.quotePath=false ls-files --others --exclude-standard; } | sort -u > "$tmp/changed"
touched() { grep -qE "$1" "$tmp/changed"; }

# ci.yml: pageruntime. It checks the committed runtime, so it runs before the
# staging below replaces that file; as on a pull request, the check applies only
# when the diff against origin/main changes the runtime.
phase "pageruntime.sh --pr"
scripts/pageruntime.sh --pr
# AGENTS.md "Changing shipped wording": a removed or changed wording string
# that a downstream repository uses needs that repository's pull request named.
# No pull request job runs this check.
phase "downstream-wording-check.sh"
scripts/downstream-wording-check.sh "${acks[@]+"${acks[@]}"}"

# The scripts' own tests, when the change touches them.
if touched '^scripts/(tests/)?downstream-wording'; then
  phase "downstream-wording-check-test.sh"
  scripts/tests/downstream-wording-check-test.sh
fi
if touched '^scripts/(tests/)?ts-touched'; then
  phase "ts-touched-test.sh"
  scripts/tests/ts-touched-test.sh
fi
if touched '^scripts/pageruntime'; then
  phase "pageruntime-squash-test.sh"
  scripts/pageruntime-squash-test.sh
  phase "pageruntime-refresh-test.sh"
  scripts/pageruntime-refresh-test.sh
fi
if touched '^(ci/visual/|scripts/tests/visual)'; then
  phase "visual-run-memory-test.sh"
  scripts/tests/visual-run-memory-test.sh
fi

# ci.yml: python
phase "python"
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
phase "js"
npm install --no-audit --no-fund
version="$(node -p 'require("./ts/package.json").dependencies["@action-state-group/agent-action-capsule"]')"
git init -q "$tmp/aac-ts"
git -C "$tmp/aac-ts" fetch -q --depth 1 "$aac" "refs/tags/ts/v$version"
git -C "$tmp/aac-ts" checkout -q FETCH_HEAD
AAC_TS_SRC="$tmp/aac-ts/ts/src" npm test -- "${root_workers[@]+"${root_workers[@]}"}"

# ci.yml: go's formatting and module-file check, before the staging below
# changes go/pageruntime.
phase "go fmt and go mod tidy"
(cd go && test -z "$(gofmt -l .)" && go mod tidy && test -z "$(git status --porcelain -- .)")

# ci.yml: ts, on one Node version
phase "ts/ npm ci"
(cd ts && npx -y -p node@24 -- npm ci --no-audit --no-fund)
phase "ts/ format:check and typecheck"
(cd ts && npx -y -p node@24 -- npm run format:check && npx -y -p node@24 -- npm run typecheck)

# Page-code pull requests do not commit go/pageruntime's runtime (#623): the
# go and ts tests read one built from this tree, unless the committed one is
# fresh. cleanup puts the files it changes back.
cp go/pageruntime/evidence-graph.iife.js "$tmp/runtime.js"
cp go/pageruntime/evidence-graph.iife.js.sha256 "$tmp/runtime.sha256"
cp go/pageruntime/pageruntime.go "$tmp/pageruntime.go"
phase "pageruntime.sh --stage"
scripts/pageruntime.sh --stage

# ci.yml: go
phase "go"
(cd go && go vet ./... && go test ./... && go test -race ./...)

# The ts/ tests the change touches.
scripts/ts-touched.sh < "$tmp/changed" > "$tmp/ts-tests"
vitest_env=(-u VITEST_MAX_WORKERS)
[ -z "${ASG_GATE_CPUS+set}" ] || vitest_env=(VITEST_MAX_WORKERS="$ASG_GATE_CPUS")
if [ ! -s "$tmp/ts-tests" ]; then
  phase "ts/ tests: the change touches none"
elif [ "$(cat "$tmp/ts-tests")" = ALL ]; then
  phase "ts/ tests: all (a dependency or test configuration changed)"
  (cd ts && env "${vitest_env[@]}" npx -y -p node@24 -- npx vitest run)
else
  files=()
  while IFS= read -r f; do files+=("$f"); done < "$tmp/ts-tests"
  phase "ts/ tests related to: ${files[*]}"
  (cd ts && env "${vitest_env[@]}" npx -y -p node@24 -- npx vitest related --run --passWithNoTests "${files[@]}")
fi

phase "done"
echo "ci-local: the light check passed; the full suite runs on the pull request"
