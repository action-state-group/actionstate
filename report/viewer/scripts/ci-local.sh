#!/usr/bin/env bash
# The light local check, run from anywhere in the repository before every push
# (.asg-local-check): lint, format, type and vet checks, the downstream wording
# check, and the python, root js, go and ts/ tests the diff against origin/main
# touches (scripts/ts-touched.sh); with ASG_CHECK_BASE set, the diff since that
# commit. The full suite runs on every pull request (ci.yml) and is the merge
# gate.
#
#   scripts/ci-local.sh
#   scripts/ci-local.sh --full   # every suite and check, as before a pull request
#                                # could be relied on; ts/ on Node 24 only; the
#                                # page screenshots need Docker (ci/visual/run.sh)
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
# Each phase starts with a "== <UTC time>" line. With a share of 4 CPUs or more,
# the other suites run on a quarter of it, beside the ts/ tests.
#
# A change to a shared module reaches most of the ts/ suite. When `vitest
# related` would run more than 100 test files, only those that changed, name a
# changed file or import one directly run here (scripts/ts-touched.sh
# ts-direct), the other suites get a third of the share, and the output counts
# the files left to CI's `ts` job (capsule-viewer#1397).
#
# Needs python3, Node and npm, Go, Google Chrome (the browser tests skip
# without one; CI fails instead, and so does this), network access to
# github.com (the agent-action-capsule comparisons fetch the revisions the
# scripts pin, as CI does) and npm's registry, to fetch Node 24.
set -euo pipefail
cd "$(dirname "$0")/.."

acks=()
full=false
while [ $# -gt 0 ]; do
  case "$1" in
    --full) full=true; shift ;;
    --ack) acks+=(--ack "${2:?--ack needs a URL}"); shift 2 ;;
    *) echo "usage: scripts/ci-local.sh [--full] [--ack PR_URL]..." >&2; exit 2 ;;
  esac
done

tmp="$(mktemp -d)"
# The other suites, when they run beside the ts/ tests (below). They
# stay in this script's process group, so a signal to the group (the gate's,
# a terminal's) reaches them; the script only ever waits for them.
side_pid=
cleanup() {
  # A second signal must not cut the wait or the restore below short.
  trap '' HUP INT TERM
  # An early exit lets them finish before anything they read is removed.
  # A bare wait: a signal can arrive before its pid is stored.
  wait
  [ -z "$side_pid" ] || cat "$tmp/side.log" || true
  # Put back the runtime and record the staging step below replaced, with
  # whatever uncommitted edits they carried.
  if [ -f "$tmp/pageruntime.go" ]; then
    cp "$tmp/runtime.js" go/pageruntime/evidence-graph.iife.js
    cp "$tmp/runtime.sha256" go/pageruntime/evidence-graph.iife.js.sha256
    cp "$tmp/pageruntime.go" go/pageruntime/pageruntime.go
    cp "$tmp/runtime-style-hashes.txt" go/emitter/runtime-style-hashes.txt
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
# asg-local-check sets ASG_CHECK_BASE to the last commit of this branch that
# passed: only what changed since then selects tests (asg-agent-team-ethan#1183).
# The checks that judge the whole branch (pageruntime.sh --pr, the downstream
# wording check) find their own base.
if [ -n "${ASG_CHECK_BASE:-}" ]; then
  if ! base="$(git rev-parse --verify -q "$ASG_CHECK_BASE^{commit}")" ||
    ! git merge-base --is-ancestor "$base" HEAD; then
    echo "error: ASG_CHECK_BASE '$ASG_CHECK_BASE' is not a commit HEAD descends from" >&2
    exit 2
  fi
  phase "selecting tests by what changed since $base"
fi
# What this change touches, uncommitted and new files included; read before the
# runtime staging below rewrites go/pageruntime.
# $tmp/changed holds paths from the git root, as scripts/ts-touched.sh reads them
# (the viewer is report/viewer/ in evidencebook, the repository root standalone);
# $tmp/changed.rel the same under the viewer, which the patterns below match.
prefix="$(git rev-parse --show-prefix)"
{ git -c core.quotePath=false diff --name-only --no-renames "$base" -- .
  git -c core.quotePath=false ls-files --others --exclude-standard | sed "s#^#$prefix#"; } | sort -u > "$tmp/changed"
sed "s#^$prefix##" "$tmp/changed" > "$tmp/changed.rel"
touched() { $full || grep -qE "$1" "$tmp/changed.rel"; }
# What a suite runs (ALL, a list, or nothing), into $tmp/<suite>-tests.
select_tests() {
  if $full; then echo ALL > "$tmp/$1-tests"
  else scripts/ts-touched.sh "$1" < "$tmp/changed" > "$tmp/$1-tests"; fi
}
for suite in py js go ts; do select_tests "$suite"; done
selected() { # suite: fills the files array
  files=()
  while IFS= read -r f; do files+=("$f"); done < "$tmp/$1-tests"
}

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
if touched '^scripts/(ci-local|(tests/)?ts-touched)'; then
  phase "ts-touched-test.sh"
  scripts/tests/ts-touched-test.sh
fi
if touched '^scripts/pageruntime'; then
  phase "pageruntime-squash-test.sh"
  scripts/pageruntime-squash-test.sh
  phase "pageruntime-test.sh"
  scripts/pageruntime-test.sh
fi
if touched '^(ci/visual/|scripts/tests/visual)'; then
  phase "visual-run-memory-test.sh"
  scripts/tests/visual-run-memory-test.sh
fi

# ci.yml: ts, on one Node version. Installed and checked ahead of the other
# suites, whose regen test reads this install.
phase "ts/ npm ci"
(cd ts && npx -y -p node@24 -- npm ci --no-audit --no-fund)
# vitest starts its longest files first, by the times its last run recorded
# under node_modules, which `npm ci` has just removed (capsule-viewer#1368).
# They are kept in the clone, shared by its worktrees. Losing them only changes
# the order the files run in, so no error here fails the check.
timings="$(git rev-parse --git-common-dir)/ci-local/vitest"
vitest_cache=ts/node_modules/.vite/vitest
copy_timings() { # from to: each results.json, replaced whole
  local f dest
  for f in "$1"/*/results.json; do
    [ -f "$f" ] || continue
    dest="$2/$(basename "$(dirname "$f")")"
    mkdir -p "$dest" && cp "$f" "$dest/results.json.$$" \
      && mv "$dest/results.json.$$" "$dest/results.json" \
      || echo "warning: could not copy vitest's file times to $dest" >&2
  done
}
phase "ts/ format:check and typecheck"
(cd ts && npx -y -p node@24 -- npm run format:check && npx -y -p node@24 -- npm run typecheck)

# ci.yml: python
phase "python: ruff"
python3 -m venv .venv >/dev/null 2>&1 || true
.venv/bin/pip install -q -e ".[dev]"
.venv/bin/ruff check src tests

# ci.yml: go's formatting and module-file check, before the staging below
# changes go/pageruntime.
phase "go fmt and go mod tidy"
(cd go && test -z "$(gofmt -l .)" && go mod tidy && test -z "$(git status --porcelain -- .)")

# Page-code pull requests do not commit go/pageruntime's runtime (#623): the
# go and ts tests read one built from this tree, unless the committed one is
# fresh. cleanup puts the files it changes back.
cp go/pageruntime/evidence-graph.iife.js "$tmp/runtime.js"
cp go/pageruntime/evidence-graph.iife.js.sha256 "$tmp/runtime.sha256"
cp go/pageruntime/pageruntime.go "$tmp/pageruntime.go"
cp go/emitter/runtime-style-hashes.txt "$tmp/runtime-style-hashes.txt"
phase "pageruntime.sh --stage"
scripts/pageruntime.sh --stage

# How many ts/ test files `vitest related` would run, asked of vitest itself.
ts_limit=100
ts_capped=false
ts_left=0
if [ -s "$tmp/ts-tests" ] && [ "$(cat "$tmp/ts-tests")" != ALL ]; then
  selected ts
  phase "ts/ tests: listing the files vitest relates to the change"
  (cd ts && npx -y -p node@24 -- node --input-type=module - "$tmp/ts-related" "${files[@]}" <<'EOF'
import { writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { relative, resolve } from "node:path";
import { pathToFileURL } from "node:url";
const [out, ...changed] = process.argv.slice(2);
const require = createRequire(resolve("package.json"));
const { createVitest } = await import(pathToFileURL(require.resolve("vitest/node")));
const vitest = await createVitest("test", {
  watch: false,
  related: changed.map((file) => resolve(file)),
});
try {
  const specs = await vitest.getRelevantTestSpecifications();
  const files = new Set(specs.map((s) => relative(process.cwd(), s.moduleId)));
  writeFileSync(out, [...files].map((file) => `${file}\n`).join(""));
} finally {
  await vitest.close();
}
EOF
  )
  ts_related="$(($(wc -l < "$tmp/ts-related")))"
  if [ "$ts_related" -gt "$ts_limit" ]; then
    ts_capped=true
    scripts/ts-touched.sh ts-direct < "$tmp/changed" > "$tmp/ts-direct-tests"
    # vitest runs every file whose path contains a name it is given, in either
    # case: the files left are the related ones that contain none.
    ts_left="$(grep -civF -f "$tmp/ts-direct-tests" "$tmp/ts-related" || true)"
  fi
fi

# Every suite but ts/'s, in turn. With a CPU share of 4 or more and ts/ tests
# to run, they run beside the ts/ tests on a quarter of the share (a third when
# ts/ tests are left to CI), and ts/ gets the rest; otherwise here, ahead of
# them. Nothing above this line may move below it: they read the install and the
# staged runtime.
other_suites() {
  if [ ! -s "$tmp/py-tests" ]; then
    phase "python tests: the change touches none"
  elif [ "$(cat "$tmp/py-tests")" = ALL ]; then
    phase "python tests: all"
    .venv/bin/pytest -q
    .venv/bin/pytest -q .github/test_release.py
    .venv/bin/pytest -q .github/test_leak_lint.py
  else
    selected py
    phase "python tests: ${files[*]}"
    .venv/bin/pytest -q "${files[@]}"
  fi

  # The pinned comparisons with agent-action-capsule, when the change touches what
  # they compare.
  if touched '^(schemas/|spec/|scripts/check-|ts/test/testdata/(aac-vectors|charts)/)'; then
    phase "schema and agent-action-capsule checks"
    .venv/bin/python schemas/check_presentation_manifest_examples.py
    .venv/bin/python schemas/check_contract_report_examples.py
    rev="$(.venv/bin/python scripts/check-moved-spec.py --rev)"
    vendored="$(.venv/bin/python scripts/check-vendored-aac.py --print-rev)"
    git init -q "$tmp/aac"
    git -C "$tmp/aac" fetch -q --depth 1 "$aac" "$rev" "$vendored"
    .venv/bin/python scripts/check-moved-spec.py --aac "$tmp/aac"
    cases="$(.venv/bin/python scripts/check-vendored-aac.py --print-evidencebook-rev)"
    git init -q "$tmp/evidencebook"
    git -C "$tmp/evidencebook" fetch -q --depth 1 https://github.com/action-state-group/evidencebook.git "$cases"
    .venv/bin/python scripts/check-vendored-aac.py --aac "$tmp/aac" --rev "$vendored" --evidencebook "$tmp/evidencebook"
    rev="$(.venv/bin/python scripts/check-chart-golden.py --rev)"
    git init -q "$tmp/aac-charts"
    git -C "$tmp/aac-charts" fetch -q --depth 1 "$aac" "$rev"
    .venv/bin/python scripts/check-chart-golden.py --aac "$tmp/aac-charts"
    # Warns, never fails, as in CI: a failed fetch or comparison only warns.
    if ! { git init -q "$tmp/aac-main" \
      && git -C "$tmp/aac-main" fetch -q --depth 1 "$aac" "$(grep -v '^#' ../../.github/aac-ref)" \
      && git -C "$tmp/aac-main" checkout -q FETCH_HEAD \
      && .venv/bin/python scripts/check-vendored-aac.py --aac "$tmp/aac-main"; }; then
      echo "warning: vendored agent-action-capsule files differ from .github/aac-ref, or it could not be fetched; re-vendor them with the next AAC pin bump" >&2
    fi
  fi

  # ci.yml: js, with AAC's source at the tag of the version ts/package.json
  # depends on, for the vendored AAC shape comparisons
  if [ ! -s "$tmp/js-tests" ]; then
    phase "js tests: the change touches none"
  else
    npm install --no-audit --no-fund
    version="$(node -p 'require("./ts/package.json").dependencies["@action-state-group/agent-action-capsule"]')"
    git init -q "$tmp/aac-ts"
    git -C "$tmp/aac-ts" fetch -q --depth 1 "$aac" "refs/tags/ts/v$version"
    git -C "$tmp/aac-ts" checkout -q FETCH_HEAD
    export AAC_TS_SRC="$tmp/aac-ts/ts/src"
    if [ "$(cat "$tmp/js-tests")" = ALL ]; then
      phase "js tests: all"
      npm test -- "${root_workers[@]+"${root_workers[@]}"}"
    else
      selected js
      phase "js tests related to: ${files[*]}"
      npx vitest related --run --passWithNoTests "${root_workers[@]+"${root_workers[@]}"}" "${files[@]}"
    fi
  fi

  # ci.yml: go, the receipt regen script's own test (a clone, Go and python3 only)
  if touched '^(scripts/(tests/)?regen-receipt|scripts/regen-goldens|go/receipt/)'; then
    phase "regen-receipt-test.sh"
    scripts/tests/regen-receipt-test.sh
  fi

  # ci.yml: go
  phase "go vet"
  (cd go && go vet ./...)
  if [ ! -s "$tmp/go-tests" ]; then
    phase "go tests: the change touches none"
  else
    if [ "$(cat "$tmp/go-tests")" = ALL ]; then files=(./...); else selected go; fi
    phase "go tests: ${files[*]}"
    (cd go && go test "${files[@]}" && go test -race "${files[@]}")
  fi

  # The regen script's own test runs on the ts/ install above (a clone linked
  # to it).
  if touched '^(scripts/(tests/)?regen-(goldens|receipt)|ts/scripts/write-pack-digests|ts/test/emitter-csp)'; then
    phase "regen-goldens-test.sh"
    (cd ts && npx -y -p node@24 -- ../scripts/tests/regen-goldens-test.sh)
  fi
}

side_cpus=0
ts_runs=false
[ ! -s "$tmp/ts-tests" ] || ts_runs=true
if $ts_capped && [ ! -s "$tmp/ts-direct-tests" ]; then ts_runs=false; fi
if $ts_runs && [ "${ASG_GATE_CPUS:-0}" -ge 4 ]; then
  if $ts_capped; then side_cpus=$((ASG_GATE_CPUS / 3)); else side_cpus=$((ASG_GATE_CPUS / 4)); fi
else
  other_suites
fi
# Restored here, in place of whatever a regen test that ran first recorded.
rm -rf "$vitest_cache"
copy_timings "$timings" "$vitest_cache"
if [ "$side_cpus" -gt 0 ]; then
  phase "the other suites, beside the ts/ tests (output after them)"
  # shellcheck disable=SC2030 # the subshell's own share
  (
    export VITEST_MAX_WORKERS="$side_cpus" GOMAXPROCS="$side_cpus"
    export GOFLAGS="${GOFLAGS:-} -p=$side_cpus"
    root_workers=(--minWorkers=1 "--maxWorkers=$side_cpus")
    other_suites
  ) > "$tmp/side.log" 2>&1 < /dev/null &
  side_pid=$!
  # The ts/ tests start Go commands too: they get the rest of the share.
  # shellcheck disable=SC2031 # this shell never saw the subshell's values
  export GOMAXPROCS="$((ASG_GATE_CPUS - side_cpus))"
  # shellcheck disable=SC2031
  export GOFLAGS="${GOFLAGS:-} -p=$GOMAXPROCS"
fi

# ci.yml: ts, on one Node version
vitest_env=(-u VITEST_MAX_WORKERS)
[ -z "${ASG_GATE_CPUS+set}" ] || vitest_env=(VITEST_MAX_WORKERS="$((ASG_GATE_CPUS - side_cpus))")
ts_status=0
if [ ! -s "$tmp/ts-tests" ]; then
  phase "ts/ tests: the change touches none"
elif [ "$(cat "$tmp/ts-tests")" = ALL ]; then
  phase "ts/ tests: all"
  (cd ts && env "${vitest_env[@]}" npx -y -p node@24 -- npx vitest run) || ts_status=$?
elif $ts_capped; then
  selected ts-direct
  phase "ts/ tests: the change reaches $ts_related test files, over $ts_limit: giving vitest the ${#files[@]} that changed, name a changed file or import one; leaving $ts_left to CI's ts job (.github/workflows/ci.yml)"
  # With no file named, vitest would run them all.
  if [ ${#files[@]} -gt 0 ]; then
    (cd ts && env "${vitest_env[@]}" npx -y -p node@24 -- npx vitest run "${files[@]}") || ts_status=$?
  fi
else
  selected ts
  phase "ts/ tests related to: ${files[*]}"
  (cd ts && env "${vitest_env[@]}" npx -y -p node@24 -- npx vitest related --run --passWithNoTests "${files[@]}") || ts_status=$?
fi
[ ! -s "$tmp/ts-tests" ] || copy_timings "$vitest_cache" "$timings"
side_status=0
if [ -n "$side_pid" ]; then
  wait "$side_pid" || side_status=$?
  side_pid=
  phase "the other suites' output (exit $side_status)"
  cat "$tmp/side.log"
fi
[ "$ts_status" -eq 0 ] || exit "$ts_status"
[ "$side_status" -eq 0 ] || exit "$side_status"
if $full; then
  phase "ts/ build and check:package"
  (cd ts && npx -y -p node@24 -- npm run build && npx -y -p node@24 -- npm run check:package)
fi

# ci.yml: visual. Needs Docker; run --full under the machine gate with containers.
if $full; then
  phase "ci/visual: draw the base and this checkout, compare"
  mkdir -p "$HOME/.cache"
  visual=$(mktemp -d "$HOME/.cache/cv-visual.XXXXXX") # under HOME: Colima mounts nothing else
  repo_root=$(git rev-parse --show-toplevel)
  base=$(git merge-base HEAD origin/main)
  git -C "$repo_root" worktree add -q --detach "$visual/tree" "$base"
  ci/visual/draw.sh "$visual/tree/report/viewer" "$visual/base"
  git -C "$repo_root" worktree remove --force "$visual/tree"
  ci/visual/draw.sh "$PWD" "$visual/head"
  added=$(git -C "$repo_root" diff --no-renames --diff-filter=A --name-only "$base" HEAD -- 'report/viewer/ci/visual/changes/*.txt')
  declared=()
  while IFS= read -r f; do [[ -z "$f" ]] || declared+=("$repo_root/$f"); done <<<"$added"
  node ci/visual/compare.mjs --base "$visual/base" --head "$visual/head" --out "$visual/diff" ${declared[@]+"${declared[@]}"}
fi

phase "done"
if $full; then echo "ci-local: the full check passed"
else
  [ "$ts_left" -eq 0 ] || echo "ci-local: $ts_left ts/ test files this change reaches did not run here; CI's ts job (.github/workflows/ci.yml) runs them"
  echo "ci-local: the light check passed; the full suite runs on the pull request"
fi
