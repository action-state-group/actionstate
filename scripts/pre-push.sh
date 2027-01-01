#!/usr/bin/env bash
# The light check to run before every push (evidencebook#1392,
# asg-agent-team-ethan#844): format, module files, vet and lint, and the tests
# of what the change touches. The full suite is the pull request's CI, whose
# required checks hold the merge, and the push-to-main and nightly runs.
#
#   scripts/pre-push.sh [--plan] [--keep-going]
#
# The steps follow the paths HEAD changes since its merge base with
# origin/main, or since ASG_CHECK_BASE when that is set:
#   - each touched Go module (test/interop, capsulectl, deal/go, report/go, internal/plugin, judge/go;
#     evidencebook#1293): gofmt, go mod tidy,
#     go vet; then go test and go test -race on the packages the change touches
#     (.github/scripts/race-packages.sh with RACE_PACKAGES_TOUCHED=1: not the
#     packages that only import them, which the pull request runs);
#     deal/go/internal/deal when the change touches that package or one it
#     imports (go list -deps, actionstate#3262), its plain pass alone, as one queue with more, smaller batches and GOGC=400
#     (evidencebook#1395). Its race pass is the pull request's eight
#     `capsulectl test (race i/8)` jobs (evidencebook#1404);
#     PRE_PUSH_DEAL_SHARDS splits it into that many steps run one after another
#     (default 1, evidencebook#1079);
#     a change to deal/go/internal/deal also runs deal/go/cmd's plain tests, and one to
#     report/go/internal/book report/go/cmd's, which read those packages' command
#     trees, unless the change already selects that cmd itself (evidencebook#1677);
#   - deal/go/internal/deal's browser assertions (evidencebook#1636), when the
#     change touches that package, plugin/go/testdata/presentation or the
#     module's go.mod or go.sum (the viewer pin): the tests CI runs in headless
#     Chrome without the pinned fonts (the deal-pages job's drawn-text list,
#     TestPresentation*, TestOverflowBaselineCheck) with CAPSULECTL_CHROME set to
#     $CAPSULECTL_CHROME or a Chrome for Testing in the cache
#     .github/act/chrome.sh fills, so a stale DOM snapshot fails here and not only
#     in CI. No Chrome found fails the step and says how to get one. The pinned
#     fonts run (Chrome version, overflow widths) stays CI-only;
#   - rust/ and deal/rust/: the vocabulary gate, rustfmt, Clippy, the touched crates' tests;
#   - what the x-deal-v1 report code in Go, Rust or Python reads, or its vectors: the Go, Rust and Python differential
#     (actionstate#3903);
#   - a file a Go test reads in another module by a relative path selects that test's package
#     (scripts/go-test-reads.py, actionstate#3933);
#   - every push, first: the word check of .github/leak_lint.py over the tree and the pushed commits' added lines and
#     messages, when LEAK_LINT_TERMS or LEAK_LINT_TERMS_FILE (a file outside the repository) gives the list; without
#     one the summary says it did not run (actionstate#3872);
#   - a go.mod: the library version check and the release-set drift tests (actionstate#3907);
#   - python/ and deal/python/ (not the Goose loop, which CI's goose job owns): the touched
#     distribution's tests, in a throwaway clone of HEAD so nothing is written
#     into the checkout;
#   - engine/ and vectors/engine/ (the engine imported from capsule-engine,
#     evidencebook#1291): engine/scripts/check.sh --light, which runs the engine
#     workflow's lint, vet and format and the tests of what the change touches;
#   - compiler/, judge/, packs/, skills/, examples/, vectors/skills/ and docs/skills/ (evidencebook-skills,
#     imported with its history, evidencebook#1292): scripts/skills-check.sh --light, which runs the syntax of the
#     changed files, the published contracts, and the tests the change touches (the source's own light check);
#   - the skills neutrality scanner's tests, when the scanner or its tests change;
#   - test/interop's parallel runner, on macOS: its pipe memory pressure test;
#   - the fast checks of ci.yml's company-specs job (evidencebook#1988), each in
#     seconds: the vector sets' checksums, case counts and VECTORS.md rows
#     (scripts/check_vector_index.py and its tests) when testdata/, VECTORS.md or
#     those scripts change; the verification display spec's terms when that spec
#     or its checker changes; the judge record schemas' examples when their inputs change; the TS tests of the
#     moved sets, in an agent-action-capsule clone, when those sets, ts/ or ci.yml change. That
#     job's other steps stay in CI: the installed-distribution assertion, the two
#     other schema checkers and the judge fixture generator (they read an
#     agent-action-capsule checkout) and
#     the moved sets' Python tests;
#   - CI scripts and workflows: .github/scripts/ci-scripts_test.sh;
#   - a Go or module file, or antislop's script, baseline or settings: scripts/antislop.py check against the merge
#     base with origin/main, then check-moved-paths.sh and check-module-paths.sh, as antislop.yml runs them
#     (actionstate#4279);
#   - changelog.d/: the fragment check.
# A path with no step here (docs, testdata none of the steps above reads) is checked by
# the pull request. scripts/ci-local.sh still reproduces a pull request's CI
# here when wanted.
#
# --plan prints the steps and runs nothing; only with it, PRE_PUSH_CHANGED=<file>
# reads the changed paths from that file instead of git (the CI scripts tests).
# The steps that take seconds to a few minutes (format, module files, vet and
# lint, antislop and the path checks, the vector index, changelog, skills and
# the other such checks) run before every test step (actionstate#4505); within
# each of the two groups, steps whose own files changed run first. All of the
# first group runs even after one of its steps fails, so its findings show
# together, and the test steps then do not run; a failed test step stops the run.
# A run prints each step's time, then the failing tests last, and exits nonzero.
# --keep-going runs every step even after a failure.
set -uo pipefail

# The selection needs bash 4 (associative arrays), and a macOS login shell can
# put the system's 3.2 first: run under a newer one, first on PATH so the
# scripts this one calls get it too.
if ((BASH_VERSINFO[0] < 4)); then
  for d in /opt/homebrew/bin /usr/local/bin; do
    if [[ -x $d/bash ]] && "$d/bash" -c '((BASH_VERSINFO[0] >= 4))'; then PATH=$d:$PATH exec "$d/bash" "$0" "$@"; fi
  done
  echo "scripts/pre-push.sh needs bash 4 or newer (brew install bash)" >&2
  exit 2
fi

# The deal v1 holder suites (Python and Rust) keep about 400 descriptors open, so
# macOS's default soft limit of 256 fails them with "unable to open database file"
# and "Too many open files" (evidencebook#1337, open for the real fix). Raise the
# soft limit for this run when it is lower and the hard limit allows it.
if [ "$(ulimit -n)" != unlimited ] && [ "$(ulimit -n)" -lt 1024 ]; then ulimit -n 1024 2>/dev/null || true; fi
# The checkout has no .gitignore for Python's caches.
export PYTHONDONTWRITEBYTECODE=1
# A caller's environment must not pin the fonts or let a test rewrite a snapshot or
# page instead of comparing it (the update variables write the committed file, so
# a stale one would pass); both belong to a deliberate run, not this check.
for v in $(compgen -e | grep -E '^CAPSULECTL_(PRESENTATION_PINNED$|UPDATE_)' || true); do unset "$v"; done

root=$(git rev-parse --show-toplevel) || exit 2
cd "$root" || exit 2
plan=0 keep_going=0
for arg in "$@"; do
  case "$arg" in
    --plan) plan=1 ;;
    --keep-going) keep_going=1 ;;
    *) echo "usage: scripts/pre-push.sh [--plan] [--keep-going]" >&2; exit 2 ;;
  esac
done
if [[ -n "${PRE_PUSH_CHANGED:-}" ]] && ((!plan)); then
  echo "PRE_PUSH_CHANGED only goes with --plan: a run checks what HEAD changes" >&2
  exit 2
fi
# The tests read the working tree, so a run over uncommitted changes would not
# check HEAD (asg-local-check refuses a dirty tree too).
if ((!plan)) && [[ -n "$(git status --porcelain)" ]]; then
  echo "the checkout has uncommitted changes; this check tests HEAD, so commit them first" >&2
  exit 2
fi
deal_shards=${PRE_PUSH_DEAL_SHARDS:-1}
if [[ ! "$deal_shards" =~ ^[1-9][0-9]*$ ]]; then
  echo "PRE_PUSH_DEAL_SHARDS must be a positive number, not $deal_shards" >&2
  exit 2
fi

# A parent of the checks' own (skills-check.sh uses it too), so the sweep below reads only check folders, not the
# whole temp folder every process of the user shares (evidencebook#2866).
scratch=$(mktemp -du) || exit 2
parent=${scratch%/*}/ebck-$(id -u)
# A run that ends removes the parent when it is empty, so another run can meet it gone between these two steps: again.
tmp=""
for _ in 1 2 3; do
  mkdir -m 700 "$parent" 2>/dev/null || true
  # A link, a file or another user's folder is refused; one gone again (another run removed it) is for the next attempt.
  if [[ -L "$parent" || ! -d "$parent" || ! -O "$parent" ]]; then
    [[ -L "$parent" || -e "$parent" ]] || continue
    echo "$parent is not a folder of this user" >&2; exit 2
  fi
  tmp=$(mktemp -d "$parent/r.XXXXXX") && break
done
[[ -n "$tmp" ]] || exit 2
changed=$tmp/changed changed_z=$tmp/changed.z
# Each step runs in the background in its own process group and the script waits
# for it with `wait`, which a signal interrupts; a stopped run stops the step and
# everything it started before the script exits (evidencebook#1198).
pid=""
# shellcheck disable=SC2329 # runs from the EXIT trap
cleanup() {
  if [[ -n "$pid" ]]; then
    kill -TERM -- "-$pid" 2> /dev/null
    wait "$pid" 2> /dev/null
  fi
  rm -rf "$tmp"
  rmdir "$parent" 2> /dev/null || true
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
# Selection errors stop the script: a check that silently skipped a step would
# pass without running what the change needs.
if [[ -n "${PRE_PUSH_CHANGED:-}" ]]; then
  cp "$PRE_PUSH_CHANGED" "$changed" || exit 2
else
  base=$(git merge-base HEAD origin/main) || { echo "no merge base with origin/main; fetch it" >&2; exit 2; }
  # asg-local-check sets ASG_CHECK_BASE to the last commit of the branch that
  # passed: only what changed since then selects steps (asg-agent-team-ethan#1183).
  if [[ -n "${ASG_CHECK_BASE:-}" ]]; then
    git merge-base --is-ancestor "$ASG_CHECK_BASE" HEAD || { echo "ASG_CHECK_BASE $ASG_CHECK_BASE is not a commit HEAD descends from" >&2; exit 2; }
    base=$ASG_CHECK_BASE
    echo "selecting steps by what changed since $base"
  fi
  # -z: git would otherwise quote a non-ASCII path, and no pattern here would
  # match it.
  git diff --no-renames --name-only -z "$base" HEAD > "$changed_z" || { echo "git diff failed" >&2; exit 2; }
  # The selection reads one path per line. An empty diff stays empty: no blank
  # path for an inverted selector to match (evidencebook#1396).
  newlines=$(set -o pipefail; LC_ALL=C tr -cd '\n' < "$changed_z" | wc -c) || { echo "could not scan the changed paths" >&2; exit 2; }
  if ((newlines != 0)); then echo "a changed path holds a newline; rename it" >&2; exit 2; fi
  LC_ALL=C tr '\0' '\n' < "$changed_z" > "$changed" || exit 2
fi

# The CPU bound: the gate's, else half the CPUs.
cpus=${ASG_GATE_CPUS:-$(($(getconf _NPROCESSORS_ONLN) / 2))}
((cpus >= 1)) || cpus=1

names=() cmds=()
step() { names+=("$1"); cmds+=("$2"); } # name, command (run from the root with bash -e -o pipefail)
# Whether a changed path matches the first extended regex and not the second.
# One process reads the whole list: a pipeline into `grep -q` fails under
# pipefail when the first command is stopped by SIGPIPE, which would skip a step.
touches() {
  INC=$1 EXC=${2:-} awk '$0 ~ ENVIRON["INC"] && (ENVIRON["EXC"] == "" || $0 !~ ENVIRON["EXC"]) { found = 1 } END { exit !found }' "$changed"
}

# Go. A module's format, module files and vet follow its Go and module files.
go_checks() { # module dir
  local dir=$1 label=$1
  [[ "$dir" == test/interop ]] || label=${dir%/go} # deal/go -> deal, report/go -> report
  [[ "$dir" == plugin/go ]] && label=capsulectl # the launcher module keeps the name of its steps and CI jobs
  [[ "$dir" == test/interop ]] && label=interop
  step "$label gofmt" "cd $dir && out=\$(gofmt -l .) && [ -z \"\$out\" ] || { echo \"gofmt: \$out\"; exit 1; }"
  step "$label go mod tidy" "cd $dir && go mod tidy -diff"
  step "$label go vet" "cd $dir && go vet ./..."
}
touched() { # module: its touched packages, space separated
  local out
  out=$(RACE_PACKAGES_TOUCHED=1 bash .github/scripts/race-packages.sh "$1" < "$changed") || return 1
  printf '%s' "${out//$'\n'/ }"
}
root_pkgs=$(touched root) || { echo "race-packages.sh root failed" >&2; exit 2; }
capsulectl_pkgs=$(touched capsulectl) || { echo "race-packages.sh capsulectl failed" >&2; exit 2; }
deal_pkgs=$(touched deal-go) || { echo "race-packages.sh deal-go failed" >&2; exit 2; }
report_pkgs=$(touched report-go) || { echo "race-packages.sh report-go failed" >&2; exit 2; }
gomod='(\.go|(^|/)go\.(mod|sum))$'
# A test that reads another module's file by a relative path is not in the import graph (actionstate#3933).
reads=$(python3 scripts/go-test-reads.py < "$changed") || { echo "go-test-reads.py failed" >&2; exit 2; }
also_read() { # module, its packages so far
  { printf '%s\n' $2; awk -v m="$1" '$1 == m { print $2 }' <<<"$reads"; } | awk 'NF && !seen[$0]++' | paste -sd ' ' -
}
root_pkgs=$(also_read test/interop "$root_pkgs")
capsulectl_pkgs=$(also_read plugin/go "$capsulectl_pkgs")
deal_pkgs=$(also_read deal/go "$deal_pkgs")
report_pkgs=$(also_read report/go "$report_pkgs")
plugin_read=$(also_read internal/plugin "") judge_read=$(also_read judge/go "")
# A module's checks also run for a change that only selects its tests (a fixture).
if touches '^test/interop/(.*\.go|(.*/)?go\.(mod|sum))$' || [[ -n "$root_pkgs" ]]; then go_checks test/interop; fi
if touches '^plugin/go/(.*\.go|(.*/)?go\.(mod|sum))$' || [[ -n "$capsulectl_pkgs" ]]; then go_checks plugin/go; fi
if touches '^deal/go/(.*\.go|(.*/)?go\.(mod|sum))$' || [[ -n "$deal_pkgs" ]]; then go_checks deal/go; fi
if touches '^report/go/(.*\.go|(.*/)?go\.(mod|sum))$' || [[ -n "$report_pkgs" ]]; then go_checks report/go; fi
if touches '^internal/plugin/' || [[ -n "$plugin_read" ]]; then go_checks internal/plugin; fi
if touches '^judge/go/' || [[ -n "$judge_read" ]]; then go_checks judge/go; fi
# A package docs/PORT-PARITY.tsv covers can gain or lose an exported name, which only port-parity reads against the
# table; the import graph does not select it for most of them (actionstate#4505). The folders are
# port_parity_test.go's portParitySources.
if touches '^(deal/go/(agentact|dealprofile|dealprofile/xdealv1|rowstatus)|internal/plugin/standardhistoryhost)/[^/]*\.go$' '_test\.go$' ||
  touches '^(docs/PORT-PARITY\.tsv$|test/interop/port-parity/)'; then
  step "port parity" "cd test/interop && go test -count=1 ./port-parity"
fi
if [[ -n "$root_pkgs" ]]; then
  step "interop go test" "cd test/interop && go test -count=1 $root_pkgs"
  step "interop go test -race" "cd test/interop && bash ../../.github/scripts/go-test-queue.sh --label race --timeout 10m --flag -race --jobs $cpus -- $root_pkgs"
fi
# The launcher modules' tests through plugin/go/scripts/test.sh, which runs both
# passes (race and plain) as CI's jobs do. Every variable it reads is set here, so
# a caller's shard or pass cannot narrow the run.
module_test() { # module dir, packages, shard i/n, pass (default all)
  printf '%s' "CAPSULE_TEST_MODULE=$1 CAPSULE_TEST_PASS=${4:-all} CAPSULE_TEST_SHARD=$3 CAPSULE_TEST_JOBS=$cpus CAPSULE_TEST_PKGS='$2' CAPSULE_TEST_RACE_TIMEOUT=60m CAPSULE_TEST_RACE_FULL= GO_TEST_QUEUE= bash plugin/go/scripts/test.sh"
}
# internal/deal's own settings (evidencebook#1395): shards run one after another
# and each waits for its slowest batch, so one queue per pass with 12 batches per
# process idles less; GOGC=400 spends less CPU collecting. Neither changes which
# tests run.
deal_env="export GOGC=400 CAPSULE_TEST_BATCHES=12; "
others="" deal=0
for p in $capsulectl_pkgs; do others+="${others:+ }$p"; done
[[ -z "$others" ]] || step "capsulectl tests" "$(module_test plugin/go "$others" 1/1)"
dothers=""
for p in $deal_pkgs; do
  if [[ "$p" == ./internal/deal ]]; then deal=1; else dothers+="${dothers:+ }$p"; fi
done
# A change to a package internal/deal imports can break its tests without
# touching it, so that runs its plain pass too (actionstate#3262). deal_pkgs has
# already mapped embedded files and testdata to their packages.
if ((!deal)) && [[ -n "$dothers" ]]; then
  deps=$(cd deal/go && go list -deps -f '{{.ImportPath}}' ./internal/deal) || { echo "go list -deps ./internal/deal failed" >&2; exit 2; }
  mod=$(awk '$1 == "module" { print $2; exit }' deal/go/go.mod)
  for p in $dothers; do
    q=$mod${p#.}
    if grep -qxF -- "${q%/}" <<<"$deps"; then deal=1; fi
  done
fi
[[ -z "$dothers" ]] || step "deal tests" "$(module_test deal/go "$dothers" 1/1)"
rothers=""
for p in $report_pkgs; do rothers+="${rothers:+ }$p"; done
[[ -z "$rothers" ]] || step "report tests" "$(module_test report/go "$rothers" 1/1)"
# deal/go/cmd imports internal/deal and its tests read its command tree (the help
# groups), so a change confined to internal/deal can break it without touching the
# package; likewise report/go/cmd and internal/book. Run its plain pass, not its
# importers' (evidencebook#1677). A change that selects ./cmd itself already ran it
# above, both passes.
if touches '^deal/go/internal/deal/' && [[ " $deal_pkgs " != *" ./cmd "* ]]; then
  step "deal cmd tests" "$(module_test deal/go ./cmd 1/1 plain)"
fi
if touches '^report/go/internal/book/' && [[ " $report_pkgs " != *" ./cmd "* ]]; then
  step "report cmd tests" "$(module_test report/go ./cmd 1/1 plain)"
fi
if touches '^internal/plugin/' || [[ -n "$plugin_read" ]]; then
  step "internal/plugin tests" "$(module_test internal/plugin ./... 1/1)"
fi
if touches '^judge/go/' || [[ -n "$judge_read" ]]; then
  step "judge/go tests" "$(module_test judge/go ./... 1/1)"
fi
if ((deal)); then
  for ((i = 1; i <= deal_shards; i++)); do
    step "internal/deal $i/$deal_shards" "$deal_env$(module_test deal/go ./internal/deal "$i/$deal_shards" plain)"
  done
fi
# The tests the deal-pages job runs without the pinned fonts. Keep it equal to
# the names in .github/workflows/capsulectl.yml, with the same anchoring: the
# first two are prefixes (TestV1ReportPage names three tests), the rest exact
# (ci-scripts_test.sh checks both).
deal_browser_tests='^(TestV1ReportPage|TestSentCopyPagePrintsTheSendersTimes|(TestDealHistoryHtmlHasForCheckers|TestDrawnPagesNameTheReCheckCommand|TestTheJourneyWordsAnOtherReasonByItsDetail|TestTheUsersAnswerIsTheirMove|TestV0PageAdjudicatorCopyNamesTheReferee|TestV0PageDrawsCapsulectlsCountersignatures|TestV0PageDrawsTheHoldersLines|TestV0PageDrawsTheHoldersWitnessTime|TestV0PageOfAChainedCopyDrawsNoWitnessTimeOfItsOwn|TestV0PageStatesALightningSettlementAndItsBand|TestV0PageWithNoActDrawsNoAfterYesLine)$)|^(TestPresentation|TestOverflowBaselineCheck)'
if touches '^(deal/go/(internal/deal/|go\.(mod|sum)$)|plugin/go/testdata/presentation/)'; then
  step "deal browser tests" "CAPSULECTL_CHROME=\$(bash scripts/find-chrome.sh) || exit 1; export CAPSULECTL_CHROME; echo \"Chrome: \$CAPSULECTL_CHROME (\$(\"\$CAPSULECTL_CHROME\" --version 2> /dev/null))\" && cd deal/go && go test -count=1 -p 1 -run '$deal_browser_tests' ./internal/deal"
fi
# report/go's tests skip what only a browser shows when EVIDENCEBOOK_CHROME is unset (actionstate#3462), so the report
# package and the book run whole with one, and no list of test names can drift. EVIDENCEBOOK_CHROME may be a name on
# PATH (report.yml's google-chrome). With no Chrome the step says what it did not check, and the summary repeats it.
if touches '^(report/go/(.*\.go|go\.(mod|sum)|.*/testdata/.*)|plugin/go/testdata/presentation/.*)$'; then
  step "report browser tests" "e=\${EVIDENCEBOOK_CHROME:-\${CAPSULECTL_CHROME:-}}; [[ -z \$e ]] || e=\$(command -v \"\$e\" || printf %s \"\$e\"); if ! c=\$(CAPSULECTL_CHROME=\$e bash scripts/find-chrome.sh 2> /dev/null); then echo 'SKIPPED: report/go browser assertions (the report package and internal/book): no Chrome for Testing found (scripts/find-chrome.sh)'; exit 0; fi; export EVIDENCEBOOK_CHROME=\$c; echo \"Chrome: \$c\"; cd report/go && GOFLAGS=' ' go test -count=1 . ./internal/book"
fi

# Rust: the workspace's lint and format, and the touched crates' tests (the
# whole workspace when a workspace file changed).
if touches '^(rust|deal/rust)/' '\.md$'; then
  step "rust vocabulary" "cd rust && evidencebook/scripts/check-vocabulary.sh"
  step "rust fmt" "cd rust && cargo fmt --all -- --check"
  step "rust clippy" "cd rust && cargo clippy --locked --all-targets --all-features -- -D warnings"
  crates=""
  if touches '^(rust|deal/rust)/' '\.md$|^(rust/(evidencebook|interop)|deal/rust)/'; then
    crates=" --workspace"
  else
    touches '^rust/evidencebook/' && crates+=" -p evidencebook"
    touches '^deal/rust/' && crates+=" -p actionstate-deal"
    touches '^rust/interop/' && crates+=" -p evidencebook-interop"
  fi
  step "rust tests" "cd rust && cargo test --locked --all-features$crates"
fi

# The demo's two-wallet program is a crate of its own, outside the workspaces.
if touches '^examples/ard/ln-pay-local/' '\.md$'; then
  step "ln-pay-local lint" "cd examples/ard/ln-pay-local; st=0; cargo fmt --all -- --check || st=1; cargo clippy --locked --all-targets -- -D warnings || st=1; exit \$st"
  step "ln-pay-local" "cd examples/ard/ln-pay-local && cargo test --locked && cargo build --locked --release"
fi

# Python: the two distributions are independent (actionstate-deal stands on capsule-evidence's store
# package alone, evidencebook#2611), so each runs its own tests when its folder changes. Both install the
# releases CI does.
core_py=$(grep -E '^python/' "$changed" | grep -vE '^python/examples/goose/|\.md$' || true)
# The Standard History vector generators stay in python/scripts; their regeneration tests moved with the
# derivation into deal/python/tests.
deal_py=$(grep -E '^(deal/python/|python/scripts/generate_standard_history_(v0|reader)_vectors\.py$)' "$changed" | grep -vE '\.md$' || true)
# the versions .github/workflows/ci.yml installs
pins=" agent-action-capsule==0.30.0 checkpointed-local-log==0.24.0 capsule-evidence==0.31.0 capsule-evidence-store==0.0.16 cbor2==6.1.5"
if [[ -n "$core_py" || -n "$deal_py" ]]; then
  installs=""
  tests=""
  if [[ -n "$core_py" ]]; then
    installs+=" -e './python[test]'"
    tests+=' && "$t/venv/bin/python" -m pytest -q python/tests --ignore-glob="*_vectors.py"'
  fi
  if [[ -n "$deal_py" ]]; then
    installs+=" -e './deal/python[test]' 'jsonschema==4.23.0'"
    tests+=' && cd deal/python && "$t/venv/bin/python" -m pytest -q'
  fi
  step "python tests" "t=\$(mktemp -d \"\${EB_RUN_TMP:-\${TMPDIR:-/tmp}}/step.XXXXXX\") && trap 'rm -rf \"\$t\"' EXIT && git clone -q --shared . \"\$t/repo\" && cd \"\$t/repo\" && uv venv -q -p 3.12 \"\$t/venv\" && VIRTUAL_ENV=\"\$t/venv\" uv pip install -q$installs$pins$tests"
fi
# The checkpoint reader comparison of ci.yml's Python job: the Python package, on the releases CI installs, against Go's
# reader. It runs when either side, its library versions or the comparison changes.
if [[ -n "$core_py" ]] || touches '^test/interop/(go\.(mod|sum)$|checkpoint-parity/|python-evidencebook/checkpoint_parity\.py$)'; then
  step "checkpoint readers agree" "t=\$(mktemp -d \"\${EB_RUN_TMP:-\${TMPDIR:-/tmp}}/step.XXXXXX\") && trap 'rm -rf \"\$t\"' EXIT && uv venv -q -p 3.12 \"\$t/venv\" && VIRTUAL_ENV=\"\$t/venv\" uv pip install -q ./python$pins && p=test/interop/python-evidencebook/checkpoint_parity.py && \"\$t/venv/bin/python\" \$p cases \"\$t/cases.json\" && go -C test/interop run ./checkpoint-parity < \"\$t/cases.json\" > \"\$t/go.json\" && \"\$t/venv/bin/python\" \$p compare \"\$t/cases.json\" \"\$t/go.json\""
fi
# Every exported Go name of the shared packages has a row in docs/PORT-PARITY.tsv: ci.yml's "Race tests" job
# (race-packages.sh, root) checks it, and a missing row showed only there (actionstate#4429).
if touches '^docs/PORT-PARITY\.|^(deal/go/(agentact|dealprofile|rowstatus)|internal/plugin/standardhistoryhost|test/interop/port-parity)/.*\.go$'; then
  step "port parity table" "go -C test/interop test -count=1 ./port-parity"
fi
# The x-deal-v1 differential (ci.yml's deal-v1-diff job, its seeds and inputs): Go, Rust and Python on the same
# random records and reports. A change to the report code in one language passes that language's own tests and
# fails only here (actionstate#3903).
# What the three programs and diff.py read, broadly: the profile and report code of each language with its schemas
# and tables, the shared parts they import, the vectors and the runner.
deal_v1='^(deal/go/(dealprofile|rowstatus|standardhistory|internal/placeappend|test/interop/deal-v1)/|deal/go/go\.(mod|sum)$'
deal_v1+='|internal/plugin/(standardhistory|currency)/|rust/evidencebook/'
deal_v1+='|deal/rust/(src|schemas|vendor)/|deal/rust/Cargo\.toml$|rust/interop/src/bin/deal-v1\.rs$|rust/Cargo\.(toml|lock)$'
deal_v1+='|deal/python/(actionstate_deal/|pyproject\.toml$)|testdata/(deal-v1|x-deal-v1-mldsa)/|test/interop/(parallel|readers)\.py$)'
if touches "$deal_v1" '\.md$|_test\.go$'; then
  step "deal-v1 differential" "t=\$(mktemp -d \"\${EB_RUN_TMP:-\${TMPDIR:-/tmp}}/step.XXXXXX\") && trap 'rm -rf \"\$t\"' EXIT && git clone -q --shared . \"\$t/repo\" && uv venv -q -p 3.12 \"\$t/venv\" && (cd \"\$t/repo\" && VIRTUAL_ENV=\"\$t/venv\" uv pip install -q ./python ./deal/python$pins) && go -C deal/go build -o \"\$t/deal-v1-go\" ./test/interop/deal-v1 && cargo build --locked --manifest-path rust/Cargo.toml -p evidencebook-interop --bin deal-v1 && for seed in 1 2 3 4 5; do \"\$t/venv/bin/python\" deal/go/test/interop/deal-v1/diff.py \"\$t/deal-v1-go\" rust/target/debug/deal-v1 --python \"\$t/venv/bin/python\" --n 4000 --seed \$seed --jobs $cpus || exit 1; done"
fi
# The engine's own light check, which reads the changed paths itself against the
# same base.
# compiler/ is read by the engine's pack-sources step (engine.yml pack-sources), which compiles every pack source
# with it (evidencebook#1290).
# So do the engine's six packs under packs/, which it embeds copies of (actionstate#1659).
if touches '^(engine|vectors/engine|compiler)/|^packs/(airline-engagement|everyday|inference|payments-safety|seller|standard-vendor)/'; then
  step "engine check" "CHECK_BASE=${base:-origin/main} bash engine/scripts/check.sh --light"
fi
# The skills tree's own light check, which reads the changed paths itself against the same base.
if touches '^(compiler|judge|packs|skills|examples|vectors/skills|docs/skills|assets|references)/|^(AGENTS\.md|SKILL\.md|assets|references)$|^scripts/(skills-|run-tmp\.py$)|^\.github/workflows/skills\.yml$'; then
  step "skills check" "CHECK_BASE=${base:-origin/main} bash scripts/skills-check.sh --light --keep-going"
fi
# The viewer (report/viewer, evidencebook#1629): its own light check, which reads the changed paths itself against the same base
# (ASG_CHECK_BASE, as asg-local-check sets it; none means the merge base with origin/main).
if touches '^report/viewer/'; then
  step "viewer check" "ASG_CHECK_BASE=\"${base:-}\" bash report/viewer/scripts/ci-local.sh"
fi
# The receipt generator is a module of its own (actionstate#4671), so the viewer's ./... does not reach it. It runs on
# what the generator reads or writes; count=1, as its test reads files outside its module.
if [[ -f report/viewer/go/receipt/internal/gen/go.mod ]] &&
  touches '^report/viewer/(go/receipt/|src/capsule_viewer/static/kit(-dark)?\.css$|ts/src/(wording/dealing\.en\.json|page-skeleton\.json|receipt-core(-words)?\.generated\.ts|seal-shapes\.ts|amount-format\.generated\.ts)$)'; then
  step "receipt generator" "cd report/viewer/go && go -C receipt/internal/gen vet ./... && go -C receipt/internal/gen test -count=1 ./..."
fi
if touches '^\.github/(neutrality_scan_skills|test_neutrality_scan_skills)\.py$'; then
  step "skills neutrality scanner tests" "python3 .github/neutrality_scan_skills.py --self-test && uv run -q --with pyyaml python .github/test_neutrality_scan_skills.py"
fi
# agent-action-capsule's own vectors with its own runner, as ci.yml's aac-vectors job runs them: AAC's default branch head
# (the commit is printed), Go, built against checkpointed-local-log at .github/cll-ref (printed) through AAC's scripts/cll_source.py as AAC's conformance does (evidencebook#2052). Run when the root module's vector sets (testdata/) or ci.yml change, the paths that select
# that job's workflow on a pull request (vectors/engine/ alone selects no root job). Each run clones into its own
# temporary directory, so two pushes at once never share a checkout.
if touches '^(testdata/|\.github/aac-ref$|\.github/cll-ref$|\.github/workflows/ci\.yml$)'; then
  step "AAC vectors" "eb=\$PWD && d=\$(mktemp -d \"\${EB_RUN_TMP:-\${TMPDIR:-/tmp}}/step.XXXXXX\") && trap 'rm -rf \"\$d\"' EXIT && git init -q \"\$d/aac\" && git -C \"\$d/aac\" fetch -q --depth 1 https://github.com/action-state-group/agent-action-capsule.git \"\$(grep -v '^#' .github/aac-ref)\" && git -C \"\$d/aac\" checkout -q FETCH_HEAD && echo \"agent-action-capsule at \$(git -C \"\$d/aac\" rev-parse HEAD)\" && cll=\"\$d/aac/scripts/cll_source.py\" && sha=\$(grep -v '^#' \"\$eb/.github/cll-ref\") && { [[ \"\$sha\" =~ ^[0-9a-f]{40}\$ ]] || { echo '.github/cll-ref holds no commit' >&2; exit 1; }; } && python3 \"\$cll\" --ref \"\$sha\" fetch \"\$d/cll\" && python3 \"\$cll\" go \"\$d/cll\" \"\$d/cll-go\" >/dev/null && cp \"\$d/cll-go/go.mod\" \"\$d/cll-go/go.sum\" \"\$d/aac/go/\" && (cd \"\$d/aac/go\" && GOWORK=off go mod vendor) && python3 \"\$d/aac/scripts/run_vectors.py\" go"
fi
# The same job's Result producers: the engine's and the judge's validators and committed Results against AAC's Result
# vectors, and report/'s pinned evidenceresult over them (evidencebook#1295). Run when the check, the vendored schema
# copies or the Results it reads, report/ or ci.yml change.
if touches '^(scripts/check_aac_result_vectors\.py$|report/go/([^/]+|testdata/.*|internal/book/aac_result_vectors_test\.go)$|engine/python/(capsule_engine/(schemas|report)/|tests/fixtures/evidence-result/)|vectors/skills/(evidence-result-v0\.json|subject-history/|inference-deals/)|vectors/engine/referee/v0/judge-results\.json$|\.github/aac-ref$|\.github/workflows/ci\.yml$)'; then
  step "AAC Result vectors" "d=\$(mktemp -d \"\${EB_RUN_TMP:-\${TMPDIR:-/tmp}}/step.XXXXXX\") && trap 'rm -rf \"\$d\"' EXIT && git init -q \"\$d/aac\" && git -C \"\$d/aac\" fetch -q --depth 1 https://github.com/action-state-group/agent-action-capsule.git \"\$(grep -v '^#' .github/aac-ref)\" && git -C \"\$d/aac\" checkout -q FETCH_HEAD && echo \"agent-action-capsule at \$(git -C \"\$d/aac\" rev-parse HEAD)\" && uv run -q --no-project --with jsonschema --with ./engine/python python scripts/check_aac_result_vectors.py \"\$d/aac\" && (cd report/go && AAC_DIR=\"\$d/aac\" go test -count=1 -run TestAACHeadResultVectors -v . | tee \"\$d/report.txt\" && grep -q -- '--- PASS: TestAACHeadResultVectors' \"\$d/report.txt\") && (cd report/go && AAC_DIR=\"\$d/aac\" go test -count=1 -run TestAACHeadResultVectors -v ./internal/book | tee \"\$d/book.txt\" && grep -q -- '--- PASS: TestAACHeadResultVectors' \"\$d/book.txt\")"
fi
# The company-specs job's seconds-fast steps (evidencebook#1988); stdlib or one
# uv-provided package, no checkout of another repository.
if touches '^(testdata/|VECTORS\.md$|scripts/(check_vector_index|test_check_vector_index)\.py$)'; then
  step "vector index" "st=0; python3 scripts/check_vector_index.py || st=1; uv run -q --no-project --with pytest python -m pytest -q -p no:cacheprovider scripts/test_check_vector_index.py || st=1; exit \$st"
fi
# The job's TS tests: this repository's four corpora and ts/test copied into a fresh
# agent-action-capsule clone (AAC's default branch head, printed), with the TS package of checkpointed-local-log at .github/cll-ref installed
# by AAC's scripts/cll_source.py (its commit is printed), as ci.yml does;
# about 3 s with npm's cache warm.
if touches '^(testdata/(card-registration-v0|viewer-core-text)/|ts/|\.github/aac-ref$|\.github/cll-ref$|\.github/workflows/ci\.yml$)'; then
  step "TS tests" "eb=\$PWD && d=\$(mktemp -d \"\${EB_RUN_TMP:-\${TMPDIR:-/tmp}}/step.XXXXXX\") && trap 'rm -rf \"\$d\"' EXIT && git init -q \"\$d/aac\" && git -C \"\$d/aac\" fetch -q --depth 1 https://github.com/action-state-group/agent-action-capsule.git \"\$(grep -v '^#' .github/aac-ref)\" && git -C \"\$d/aac\" checkout -q FETCH_HEAD && echo \"agent-action-capsule at \$(git -C \"\$d/aac\" rev-parse HEAD)\" && for s in card-registration-v0 viewer-core-text; do rm -rf \"\$d/aac/vectors/\$s\" && cp -R \"testdata/\$s\" \"\$d/aac/vectors/\$s\" || exit 1; done && mkdir -p \"\$d/aac/ts/test/helpers\" && cp ts/test/*.test.ts \"\$d/aac/ts/test/\" && cp ts/test/helpers/viewer-core-text-vectors.ts \"\$d/aac/ts/test/helpers/\" && cd \"\$d/aac/ts\" && npm ci --silent --ignore-scripts && cll=\"\$d/aac/scripts/cll_source.py\" && sha=\$(grep -v '^#' \"\$eb/.github/cll-ref\") && { [[ \"\$sha\" =~ ^[0-9a-f]{40}\$ ]] || { echo '.github/cll-ref holds no commit' >&2; exit 1; }; } && python3 \"\$cll\" --ref \"\$sha\" fetch \"\$d/cll\" && tgz=\$(python3 \"\$cll\" ts-pack \"\$d/cll\" \"\$d/cll-ts\") && python3 \"\$cll\" ts-install \"\$tgz\" && npx vitest run --maxWorkers=$cpus test/card-registration-vectors.test.ts test/verification-states.test.ts"
fi
if touches '^spec/(verification-display-v0\.md|check-verification-display-terms\.py)$'; then
  step "spec terms" "python3 spec/check-verification-display-terms.py"
fi
if touches '^(schemas/(check_judge_record_examples|_judge_types)\.py$|schemas/(judge|vendor)/|testdata/judge/)'; then
  step "judge schemas" "uv run -q --no-project --with jsonschema python schemas/check_judge_record_examples.py"
fi
# The differentials' side of the `readers` marker (docs/PORT-PARITY.md).
if touches '^test/interop/(test_)?readers\.py$'; then
  step "interop readers tests" "python3 test/interop/test_readers.py"
fi
# The interop runner's macOS-only class, which CI (Linux) skips
# (evidencebook#1431).
if [[ "$(uname)" == Darwin ]] && touches '^test/interop/(test_)?parallel\.py$'; then
  step "interop pipe pressure" "python3 test/interop/test_parallel.py -v UnderPipeMemoryPressure"
fi
if touches '^\.github/[^/]*\.py$|^\.github/company-packages\.json$|(^|/)go\.mod$|^\.github/workflows/[^/]*\.yml$|^plugin/go/scripts/release-build\.sh$|^report/viewer/ts/package\.json$'; then
  step ".github helper tests" "uv run -q --no-project --with pytest python -m pytest -q -p no:cacheprovider .github/test_release.py .github/test_release_wiring.py .github/test_watch_run.py .github/test_release_plan.py .github/scripts/test_check_crate_names.py .github/test_leak_lint.py .github/test_changelog_fragments.py"
fi

# A go.mod pin that moves can leave the README's or a document's version behind (actionstate#3907): the release-set
# drift tests (release-set.yml) and the library version check (ci.yml's CI scripts job).
if touches '(^|/)go\.mod$'; then
  step "library versions agree" "st=0; python3 .github/scripts/check-library-pins_test.py || st=1; python3 .github/scripts/check-library-pins.py || st=1; exit \$st"
  step "release-set drift tests" "uv run -q --no-project --with pytest python -m pytest -q -p no:cacheprovider scripts/test_release_set_drift.py"
fi

if touches '^(\.github/(scripts|workflows|act)/|scripts/|plugin/go/scripts/[^/]*\.sh$)'; then
  step "CI scripts tests" "bash .github/scripts/ci-scripts_test.sh"
fi
# The antislop floor, as antislop.yml runs it (actionstate#4279), when the change touches a file it reads. The base is the
# merge base: against a main that has moved, main's own findings would show as new. Its first run builds the linter.
# The job's two path checks (about a second) run in the same step.
if touches '\.go$|(^|/)go\.(mod|sum)$|^scripts/antislop(\.py|-baseline\.json)$|^\.(golangci-antislop|custom-gcl)\.yml$'; then
  step "antislop" "st=0; base=\$(git merge-base HEAD origin/main) || st=1; python3 scripts/antislop.py check --base \"\$base\" || st=1; bash scripts/check-moved-paths.sh || st=1; bash scripts/check-module-paths.sh || st=1; exit \$st"
fi
touches '^changelog\.d/' && step "changelog fragments" "python3 .github/changelog_fragments.py check"

# The files that are a step's own: a step one of them changed runs before the
# steps a change only reaches (a shared helper, a vector, a workflow).
area() {
  case $1 in
    capsulectl*) echo '^plugin/go/' ;;
    deal* | internal/deal*) echo '^deal/go/' ;;
    report*) echo '^report/go/' ;;
    internal/plugin*) echo '^internal/plugin/' ;;
    'judge gofmt' | 'judge go mod tidy' | 'judge go vet' | judge/go*) echo '^judge/go/' ;;
    'CI scripts tests') echo '^(\.github|scripts|plugin/go/scripts)/.*\.sh$' ;;
    'changelog fragments') echo '^changelog\.d/' ;;
    interop*) echo '^test/interop/' ;;
    rust*) echo '^(rust|deal/rust)/' ;;
    python*) echo '^(python|deal/python)/' ;;
    engine*) echo '^(engine|vectors/engine)/' ;;
    'skills check') echo '^(compiler|judge|packs|skills|examples)/|^scripts/(skills-|run-tmp\.py$)|^\.github/workflows/skills\.yml$' ;;
    viewer*) echo '^report/viewer/' ;;
    'port parity') echo '^docs/PORT-PARITY\.tsv$|^test/interop/port-parity/' ;;
  esac
}
# Whether a step is one of the first group: a check, not a test run (actionstate#4505).
fast() {
  case $1 in
    *' gofmt' | *' go mod tidy' | *' go vet' | 'rust vocabulary' | 'rust fmt' | 'rust clippy' | 'ln-pay-local lint' | 'port parity') return 0 ;;
    antislop | 'vector index' | 'changelog fragments' | 'skills check' | 'spec terms' | 'judge schemas' | 'library versions agree') return 0 ;;
  esac
  return 1
}
# The order: the first group, then the rest; in each, a step's own change first.
fast_own=() fast_other=() slow_own=() slow_other=()
for ((i = 0; i < ${#names[@]}; i++)); do
  own=$(area "${names[i]}")
  first=0 mine=0
  if fast "${names[i]}"; then first=1; fi
  if [[ -n "$own" ]] && touches "$own"; then mine=1; fi
  case $first$mine in
    11) fast_own+=("$i") ;;
    10) fast_other+=("$i") ;;
    01) slow_own+=("$i") ;;
    00) slow_other+=("$i") ;;
  esac
done
nfast=$((${#fast_own[@]} + ${#fast_other[@]}))
ordered_names=() ordered_cmds=()
for i in ${fast_own[@]+"${fast_own[@]}"} ${fast_other[@]+"${fast_other[@]}"} ${slow_own[@]+"${slow_own[@]}"} ${slow_other[@]+"${slow_other[@]}"}; do
  ordered_names+=("${names[i]}") ordered_cmds+=("${cmds[i]}")
done
names=(${ordered_names[@]+"${ordered_names[@]}"})
cmds=(${ordered_cmds[@]+"${ordered_cmds[@]}"})

# The word check (actionstate#3872) runs on every push, first: a listed word is public once pushed. The list never
# comes from the repository; a machine without one says so instead of reporting a result.
words=0
[[ -z "${LEAK_LINT_TERMS:-}" && -z "${LEAK_LINT_TERMS_FILE:-}" ]] || words=1
if ((words)); then
  names=("word check" ${names[@]+"${names[@]}"})
  cmds=("python3 .github/leak_lint_push.py origin/main" ${cmds[@]+"${cmds[@]}"})
  nfast=$((nfast + 1))
fi

if ((plan)); then
  for ((i = 0; i < ${#names[@]}; i++)); do printf '%s: %s\n' "${names[i]}" "${cmds[i]}"; done
  exit 0
fi

# A killed run skips the trap: mark this run's folder, where the steps make theirs too, and remove the marked folders
# of runs that are gone (evidencebook#2724). fd 9 stays open in every step, so the lease lasts as long as they do.
export EB_RUN_TMP=$tmp
printf 'a check run holds this folder\n' > "$tmp/.lease.new"
exec 9< "$tmp/.lease.new"
{ python3 scripts/run-tmp.py mark "$tmp" 9 && python3 scripts/run-tmp.py sweep "${tmp%/*}"; } ||
  echo "left-over work folders were not swept" >&2

results=() failing=() skipped=() status=0 start_all=$SECONDS
for ((i = 0; i < ${#names[@]}; i++)); do
  printf '\n== %s ==\n' "${names[i]}"
  start=$SECONDS st=0
  set -m
  bash -o pipefail -c 'bash -e -o pipefail -c "$1" 2>&1 | tee "$2"' _ "${cmds[i]}" "$tmp/step.log" < /dev/null &
  pid=$!
  set +m
  wait "$pid" || st=$?
  pid=""
  results+=("$(printf '%-24s %-4s %5ss' "${names[i]}" "$([[ $st == 0 ]] && echo ok || echo FAIL)" $((SECONDS - start)))")
  while IFS= read -r line; do skipped+=("$line"); done < <(grep '^SKIPPED: ' "$tmp/step.log")
  if ((st != 0)); then
    status=1
    failing+=("-- ${names[i]}:")
    while IFS= read -r line; do failing+=("$line"); done < <(grep -E '^(--- FAIL|FAIL|FAILED|ERROR)|^not ok|: FAILED|\.py::[^ ]+ FAILED|\.\.\. FAIL(ED)?$' "$tmp/step.log" | tail -n 40)
    if ((!keep_going && i >= nfast)); then
      ((i + 1 == ${#names[@]})) || results+=("not run after it: ${names[*]:i+1}  (--keep-going runs them)")
      break
    fi
  fi
  # A failure in the first group ends the run here, with all of its findings.
  if ((status && !keep_going && i + 1 == nfast)); then
    ((nfast == ${#names[@]})) || results+=("not run after the first steps: ${names[*]:nfast}  (--keep-going runs them)")
    break
  fi
done
printf '\n== summary ==\n'
if ((${#results[@]})); then printf '%s\n' "${results[@]}"; else echo "no local step for these changes; the pull request's CI checks them"; fi
((words)) || echo "word check not run: no list on this machine"
((${#skipped[@]} == 0)) || printf '%s\n' "${skipped[@]}"
printf '%-24s %9ss\n' total $((SECONDS - start_all))
if ((${#failing[@]})); then
  printf '\n== failing ==\n'
  printf '%s\n' "${failing[@]}"
fi
exit "$status"
