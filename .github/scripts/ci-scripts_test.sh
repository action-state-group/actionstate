#!/usr/bin/env bash
# Tests race-packages.sh against this checkout's package graph and
# paths-changed.sh against this checkout's workflows. Run from anywhere:
# bash .github/scripts/ci-scripts_test.sh (ci.yml's CI scripts job runs it on
# every pull request).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
fails=0

run() { # module paths...
  local module=$1
  shift
  printf '%s\n' "$@" | bash "$here/race-packages.sh" "$module"
}
expect() { # description, want ("" for none; space-separated, sorted), module, paths...
  local what=$1 want=$2 got
  shift 2
  if ! got=$(run "$@"); then
    printf 'FAIL %s: race-packages.sh exited nonzero\n' "$what"
    fails=$((fails + 1))
    return
  fi
  got=${got//$'\n'/ }
  if [[ "$got" != "$want" ]]; then
    printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$what" "$want" "$got"
    fails=$((fails + 1))
  else
    printf 'ok   %s\n' "$what"
  fi
}
# The raced packages; the helpers count a failure of the script itself (in
# the caller's shell, not a command substitution's).
expect_has() { # description, package, module, paths...
  local what=$1 pkg=$2 out
  shift 2
  if ! out=$(run "$@"); then
    printf 'FAIL %s: race-packages.sh exited nonzero\n' "$what"
    fails=$((fails + 1))
  elif grep -qxF "$pkg" <<<"$out"; then printf 'ok   %s\n' "$what"; else
    printf 'FAIL %s: %s not raced\n' "$what" "$pkg"
    fails=$((fails + 1))
  fi
}
expect_lacks() {
  local what=$1 pkg=$2 out
  shift 2
  if ! out=$(run "$@"); then
    printf 'FAIL %s: race-packages.sh exited nonzero\n' "$what"
    fails=$((fails + 1))
  elif grep -qxF "$pkg" <<<"$out"; then
    printf 'FAIL %s: %s raced\n' "$what" "$pkg"
    fails=$((fails + 1))
  else printf 'ok   %s\n' "$what"; fi
}

# Expectations that depend on the package graph come from go list, so a later
# change to which package imports which does not break these tests.
pkgs_of() { # module dir; prints its packages, ./x form, sorted, one line
  (cd "$here/../../$1" && go list ./... | sed "s#^$(go list -m)\$#.#; s#^$(go list -m)/#./#" | sort | paste -sd ' ' -)
}
cctl_all=$(pkgs_of plugin/go)
deal_all=$(pkgs_of deal/go | tr ' ' '\n' | grep -vx ./internal/deal | paste -sd ' ' -)
report_all=$(pkgs_of report/go | tr ' ' '\n' | grep -vx . | paste -sd ' ' -)
# capsulectl: what is left of capsulectl/, the actionstate launcher and internal/check
expect_has "capsulectl: a deal change races cmd" ./cmd capsulectl deal/go/internal/deal/deal.go
expect_has "capsulectl: a book change races cmd" ./cmd capsulectl report/go/internal/book/book.go
expect_has "capsulectl: the shared plugin helpers race cmd" ./cmd capsulectl internal/plugin/packfile/packfile.go
expect "capsulectl: docs, skills and README race nothing" "" capsulectl plugin/go/docs/a.md skills/deal/SKILL.md plugin/go/README.md
expect "capsulectl: root-module and Python changes race nothing" "" capsulectl book.go python/evidencebook/x.py
expect "capsulectl: go.mod races everything" "$cctl_all" capsulectl plugin/go/go.mod
expect "capsulectl: the workflow races everything" "$cctl_all" capsulectl .github/workflows/capsulectl.yml
expect "capsulectl: a shared fixture tree races everything" "$cctl_all" capsulectl testdata/card-registration-v0/vectors.json
expect "capsulectl: the shared presentation fixtures race everything" "$cctl_all" capsulectl plugin/go/testdata/presentation/1-x/snapshot.json
expect "capsulectl: a Go file in no known package (new or deleted) races everything" "$cctl_all" capsulectl plugin/go/internal/gone/gone.go
expect "capsulectl: the shared test queue alone races everything" "$cctl_all" capsulectl .github/scripts/go-test-queue.sh

# deal/go: the deal plugin, whose internal/deal the capsulectl plan job shards on its own
expect_has "deal/go: a deal change races cmd" ./cmd deal-go deal/go/internal/deal/deal.go
expect_lacks "deal/go: a deal change never races internal/deal" ./internal/deal deal-go deal/go/internal/deal/deal.go
expect_has "deal/go: a placeappend change races the packages that import it" ./cmd deal-go deal/go/internal/placeappend/placeappend.go
expect_has "deal/go: an xdealv1 change races xdealv1" ./dealprofile/xdealv1 deal-go deal/go/dealprofile/xdealv1/types.go
expect_has "deal/go: a nested fixture maps to its package" ./dealprofile deal-go deal/go/dealprofile/testdata/x.json
expect_has "deal/go: the shared plugin helpers race internal/deal's importers" ./cmd deal-go internal/plugin/packfile/packfile.go
expect "deal/go: Python, Rust and root-module changes race nothing" "" deal-go deal/python/x.py deal/rust/src/lib.rs python/evidencebook/x.py
expect "deal/go: the deal skill, which its tests read, races everything but internal/deal" "$deal_all" deal-go skills/deal/README.md
expect "deal/go: go.mod races everything but internal/deal" "$deal_all" deal-go deal/go/go.mod
expect "deal/go: the workflow races everything but internal/deal" "$deal_all" deal-go .github/workflows/capsulectl.yml
expect_has "deal/go: a Go file in no known package is a change to the module's root package" . deal-go deal/go/internal/gone/gone.go
expect_lacks "deal/go: internal/deal is never raced" ./internal/deal deal-go deal/go/go.mod
expect "deal/go: x-deal-v1's Markdown alone selects nothing" "" deal-go deal/go/dealprofile/x-deal-v1/PROFILE.md
expect "deal/go: the x-deal-v1 fixtures' README alone selects nothing" "" deal-go deal/go/dealprofile/x-deal-v1/fixtures/README.md
expect_has "deal/go: another Markdown file among x-deal-v1's fixtures still selects its package" ./dealprofile/x-deal-v1 deal-go deal/go/dealprofile/x-deal-v1/fixtures/NOTES.md
expect_has "deal/go: x-deal-v1's schema still selects its package" ./dealprofile/x-deal-v1 deal-go deal/go/dealprofile/x-deal-v1/x-deal-v1.schema.json
expect_has "deal/go: x-deal-v0's PROFILE.md, which a test reads, still selects dealprofile" ./dealprofile deal-go deal/go/dealprofile/x-deal-v0/PROFILE.md

# report/go: the book plugin; its root package, the report builder, is report.yml's
expect_has "report/go: a book change races book" ./internal/book report-go report/go/internal/book/book.go
expect_has "report/go: a book change races cmd" ./cmd report-go report/go/internal/book/book.go
expect_lacks "report/go: a book change does not race bookdemo, which does not import it" ./scripts/bookdemo report-go report/go/internal/book/book.go
expect_has "report/go: a nested book fixture maps to book" ./internal/book report-go report/go/internal/book/testdata/result/x.json
expect_lacks "report/go: the report package is report.yml's, never raced here" . report-go report/go/go.mod
expect "report/go: go.mod races everything but the report package" "$report_all" report-go report/go/go.mod
expect_has "report/go: a change to the report package races what imports it" ./internal/book report-go report/go/report.go
expect_lacks "report/go: ... but not the report package itself, which is report.yml's" . report-go report/go/report.go
expect_has "report/go: a plugin helper races book" ./internal/book report-go internal/plugin/currency/currency.go

# the interop module (test/interop; the root module is gone, evidencebook#1294)
root_all=$(pkgs_of test/interop)
expect "root: capsulectl, report, deal, prose and workflow changes race nothing" "" root \
  plugin/go/cmd/x.go report/go/report.go deal/go/internal/deal/deal.go internal/plugin/packfile/packfile.go docs/GUIDE.md changelog.d/x.md .github/workflows/rust.yml
expect "root: engine and engine vector changes race nothing" "" root \
  engine/go/guard/x.go engine/python/capsule_engine/x.py vectors/engine/guard/v0/a.json
expect_has "root: a goose mailbox change races goose-limit" ./goose-limit root python/examples/goose/nostr_mailbox.py
expect_lacks "root: a goose mailbox change does not race answer" ./answer root python/examples/goose/nostr_mailbox.py
expect_has "root: a rowstatus change races port-parity" ./port-parity root deal/go/rowstatus/rowstatus.go
expect_has "root: a schema change races parity" ./parity root schemas/record-header.schema.json
expect_has "root: a disclosure-pack vector races parity" ./parity root testdata/disclosure-pack/shapes.json
expect_has "root: the parity table races port-parity" ./port-parity root docs/PORT-PARITY.tsv
expect_has "root: an interop program change races that program" ./verify root test/interop/verify/main.go
expect "root: go.mod races everything" "$root_all" root test/interop/go.mod
expect "root: the personal-history corpus races everything" "$root_all" root testdata/personal-history-basic-v0/vectors.json
expect "root: the shared test queue alone races everything" "$root_all" root .github/scripts/go-test-queue.sh

# The pre-push check's selection (evidencebook#1392): only the packages the
# change touches, never their importers and no full-module fallback.
touched() { # description, want (space-separated, "" for none), module, paths...
  local what=$1 want=$2 got
  shift 2
  if ! got=$(RACE_PACKAGES_TOUCHED=1 run "$@"); then
    printf 'FAIL %s: race-packages.sh exited nonzero\n' "$what"
    fails=$((fails + 1))
    return
  fi
  got=${got//$'\n'/ }
  if [[ "$got" == "$want" ]]; then printf 'ok   %s\n' "$what"; else
    printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$what" "$want" "$got"
    fails=$((fails + 1))
  fi
}
touched "touched: a deal change is internal/deal" ./internal/deal deal-go deal/go/internal/deal/deal.go
touched "touched: a placeappend change is placeappend alone, not the deal that imports it" ./internal/placeappend deal-go deal/go/internal/placeappend/placeappend.go
touched "touched: deal testdata is internal/deal" ./internal/deal deal-go deal/go/internal/deal/testdata/x.json
touched "touched: x-deal-v1's Markdown is no package" "" deal-go deal/go/dealprofile/x-deal-v1/PROFILE.md
touched "touched: a deleted package is no package" "" deal-go deal/go/internal/gone/gone.go
touched "touched: deal/go's go.mod is its root package, the shared test queue no package" . deal-go deal/go/go.mod .github/scripts/go-test-queue.sh
touched "touched: a book change is internal/book" ./internal/book report-go report/go/internal/book/book.go
touched "touched: a report change is the report package" . report-go report/go/report.go
touched "touched: a change in another module is no package here" "" capsulectl deal/go/internal/deal/deal.go report/go/internal/book/book.go
touched "touched: capsulectl's cmd" ./cmd capsulectl plugin/go/cmd/cmd.go
touched "touched: the interop module's go.mod is no package (it has none at its root)" "" root test/interop/go.mod
touched "touched: an interop program change is that program alone" ./verify root test/interop/verify/main.go
touched "touched: rust and python run their own tests, not the interop module's" "" root rust/Cargo.toml deal/python/actionstate_deal/_data/x-deal-v1-types.json deal/rust/src/lib.rs
touched "touched: the local check's own file selects no package" "" root .asg-local-check

# ci.yml's Unit tests job leaves the packages the Race tests job runs to it on a
# pull request, which holds only while no root-module code changes under the
# race detector: no race build constraint, race.Enabled or race sampling.
race_aware=$(cd "$here/../.." && git ls-files '*.go' | grep -vE '^(plugin/go|report|deal|internal/plugin)/' |
  xargs grep -lE '^//go:build.*race|race\.Enabled|raceDetector|raceSample|raceRounds|raceSkip' 2> /dev/null || true)
if [[ -z "$race_aware" ]]; then printf 'ok   ci.yml unit/race split: no root-module code changes under the race detector\n'; else
  printf 'FAIL ci.yml unit/race split: these files change under the race detector, so Unit tests must run them too:\n%s\n' "$race_aware"
  fails=$((fails + 1))
fi
# capsulectl.yml's plain shards likewise leave the race job's packages to it:
# only deal/go's internal/deal (kept in the plain shards) may change under race.
race_aware=$(cd "$here/../.." && git ls-files 'plugin/go/*.go' 'deal/go/*.go' 'report/go/*.go' 'internal/plugin/*.go' | grep -v '^deal/go/internal/deal/' |
  xargs grep -lE '^//go:build.*race|race\.Enabled|raceDetector|raceSample|raceRounds|raceSkip' 2> /dev/null || true)
if [[ -z "$race_aware" ]]; then printf 'ok   capsulectl.yml plain/race split: only deal/go internal/deal changes under the race detector\n'; else
  printf 'FAIL capsulectl.yml plain/race split: these files change under the race detector, so the plain shards must run them too:\n%s\n' "$race_aware"
  fails=$((fails + 1))
fi

# A sharded pass takes its names from a listing built without race
# (plugin/go/scripts/test.sh), so a test compiled only under it would be in no
# shard of internal/deal's race jobs. The one race-only file may hold the
# raceDetector constant and nothing else.
race_files() { # root pattern: the Go files under the module folders that exist there whose lines match; grep's exit 1 is no match, any other failure is fatal
  local d out st=0
  local -a dirs=()
  for d in capsulectl plugin deal report internal; do [[ -d "$1/$d" ]] && dirs+=("$d"); done
  ((${#dirs[@]})) || return 0
  out=$(cd "$1" && grep -rlE "$2" --include='*.go' "${dirs[@]}") || st=$?
  ((st <= 1)) || { printf 'race_files: grep exited %d\n' "$st" >&2; return 2; }
  [[ -z "$out" ]] || printf '%s\n' "$out"
}
race_only() { # root: every line of a race-only Go file that is not that constant
  (cd "$1" && race_files "$1" '^//go:build .*race' | while read -r f; do
    grep -qxF '//go:build !race' "$f" && continue
    [[ "$f" == deal/go/internal/deal/race_on_test.go ]] || { echo "$f"; continue; }
    { grep -vE '^(//.*|package deal|const raceDetector = true)?$' "$f" || (($? == 1)); } | sed "s#^#$f: #"
  done)
}
got=$(race_only "$here/../..")
if [[ -z "$got" ]]; then printf 'ok   capsulectl shards: nothing but the raceDetector constant is compiled only under race\n'; else
  printf 'FAIL capsulectl shards: no shard lists a test compiled only under race:\n%s\n' "$got"
  fails=$((fails + 1))
fi
ro=$(mktemp -d)
mkdir -p "$ro/deal/go/internal/deal"
printf '//go:build race\n\npackage deal\n\nfunc /* c */ TestRaceOnly(t *testing.T) {}\n' > "$ro/deal/go/internal/deal/race_on_test.go"
printf '//go:build race && linux\n\npackage deal\n' > "$ro/deal/go/internal/deal/other_test.go"
got=$(race_only "$ro")
if grep -q 'race_on_test.go: func' <<<"$got" && grep -qx 'deal/go/internal/deal/other_test.go' <<<"$got"; then
  printf 'ok   capsulectl shards: a race-only test, or another race-only file, is reported\n'
else
  printf 'FAIL capsulectl shards: the race-only check missed:\n%s\n' "$got"
  fails=$((fails + 1))
fi
# A missing folder is skipped, and a grep that fails for another reason (a bad pattern) is not.
if [[ "$(race_files "$ro" '^//go:build .*race')" == deal/go/internal/deal/* ]]; then
  printf 'ok   capsulectl shards: a missing module folder is skipped by the race-only scan\n'
else printf 'FAIL capsulectl shards: the scan did not skip the folders the fixture lacks\n'; fails=$((fails + 1)); fi
if (race_files "$ro" '(' > /dev/null 2>&1); then
  printf 'FAIL capsulectl shards: the race-only scan passed over an invalid pattern\n'; fails=$((fails + 1))
else printf 'ok   capsulectl shards: an invalid pattern fails the race-only scan\n'; fi
rm -rf "$ro"

# scripts/pre-push.sh --plan: the steps each change selects (evidencebook#1392).
plan_of() { # paths...
  local ch
  ch=$(mktemp)
  printf '%s\n' "$@" > "$ch"
  PRE_PUSH_CHANGED=$ch ASG_GATE_CPUS=2 env -u LEAK_LINT_TERMS -u LEAK_LINT_TERMS_FILE -u PRE_PUSH_DEAL_SHARDS \
    bash "$here/../../scripts/pre-push.sh" --plan
  local st=$?
  rm -f "$ch"
  return "$st"
}
prepush_plan() { # description, want (step names joined by "|"), paths...
  local what=$1 want=$2 got
  shift 2
  if ! got=$(plan_of "$@"); then
    printf 'FAIL %s: pre-push.sh --plan exited nonzero\n' "$what"
    fails=$((fails + 1))
    return
  fi
  got=$(sed 's/: .*//' <<<"$got" | paste -sd '|' -)
  if [[ "$got" == "$want" ]]; then printf 'ok   %s\n' "$what"; else
    printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$what" "$want" "$got"
    fails=$((fails + 1))
  fi
}
check_plan() { # description, fixed string the plan holds, paths...
  local what=$1 want=$2 got
  shift 2
  if got=$(plan_of "$@") && grep -qF -- "$want" <<<"$got"; then printf 'ok   %s\n' "$what"; else
    printf 'FAIL %s: %s not in the plan:\n%s\n' "$what" "$want" "$got"
    fails=$((fails + 1))
  fi
}
cc='capsulectl gofmt|capsulectl go mod tidy|capsulectl go vet'
dc='deal gofmt|deal go mod tidy|deal go vet'
bc='report gofmt|report go mod tidy|report go vet'
ic='internal/plugin gofmt|internal/plugin go mod tidy|internal/plugin go vet'
rs='rust vocabulary|rust fmt|rust clippy|rust tests'
# A failed step of the first group (the checks) lets the rest of that group run and stops before the test steps
# (actionstate#4505); a failed test step stops the run and its tests are named last; --keep-going runs everything.
ff=$(mktemp -d)
mkdir -p "$ff/scripts" "$ff/.github/scripts" "$ff/changelog.d"
cp "$here/../../scripts/pre-push.sh" "$here/../../scripts/go-test-reads.py" "$ff/scripts/"
printf 'true\n' > "$ff/.github/scripts/race-packages.sh"
printf 'echo "CI tests ran"; echo "test a::b ... FAILED"; echo "not ok stub-test"; exit 1\n' > "$ff/.github/scripts/ci-scripts_test.sh"
printf 'import os, sys\nprint("antislop ran"); sys.exit(int(os.environ.get("STUB_CHECKS", "1")))\n' > "$ff/scripts/antislop.py"
printf 'echo "moved paths ran"\n' > "$ff/scripts/check-moved-paths.sh"
printf 'echo "module paths ran"\n' > "$ff/scripts/check-module-paths.sh"
printf 'import os, sys\nprint("fragments ran"); sys.exit(int(os.environ.get("STUB_CHECKS", "1")))\n' > "$ff/.github/changelog_fragments.py"
(cd "$ff" && git init -q && git config gc.auto 0 && git config maintenance.auto false && git add scripts .github &&
  git -c user.name=t -c user.email=t@t commit -qm base && git update-ref refs/remotes/origin/main HEAD &&
  echo x > changelog.d/x.md && echo 'package x' > x.go && echo >> scripts/pre-push.sh && git add scripts changelog.d x.go &&
  git -c user.name=t -c user.email=t@t commit -qm change)
prepush_stop() { # description, STUB_CHECKS, test step runs (0 or 1), lines the output must hold ("|" joined), pre-push.sh arguments...
  local what=$1 checks=$2 want=$3 lines=$4 st=0 out line missing=""
  shift 4
  out=$(cd "$ff" && env -u ASG_CHECK_BASE -u PRE_PUSH_CHANGED -u LEAK_LINT_TERMS -u LEAK_LINT_TERMS_FILE STUB_CHECKS="$checks" \
    bash scripts/pre-push.sh "$@" 2>&1) || st=$?
  while IFS= read -r line; do grep -qF -- "$line" <<< "$out" || missing+=" [$line]"; done < <(tr '|' '\n' <<< "$lines")
  if [[ $st == 1 && -z $missing && $(grep -cx 'CI tests ran' <<< "$out") == "$want" ]]; then
    printf 'ok   %s\n' "$what"
  else
    printf 'FAIL %s: exit %s, missing:%s\n%s\n' "$what" "$st" "$missing" "$out"
    fails=$((fails + 1))
  fi
}
prepush_stop "pre-push: every failed check is reported and no test step runs (actionstate#4505)" 1 0 \
  'antislop ran|moved paths ran|module paths ran|fragments ran|-- antislop:|-- changelog fragments:|not run after the first steps: CI scripts tests'
prepush_stop "pre-push: --keep-going runs the test steps after a failed check" 1 1 \
  '-- antislop:|-- changelog fragments:|-- CI scripts tests:' --keep-going
prepush_stop "pre-push: a failed test step stops the run and its tests are named last" 0 1 \
  $'-- CI scripts tests:|test a::b ... FAILED|not ok stub-test'
rm -rf "$ff"
# Within one check step, no independent command is skipped by an earlier one's failure: the step's own command, run
# with every tool replaced by one that records its call and fails.
chain_runs() { # step name, calls it must make, paths...
  local name=$1 want=$2 cmd dir got st=0
  shift 2
  cmd=$(plan_of "$@" | sed -n "s/^$name: //p")
  dir=$(mktemp -d)
  mkdir -p "$dir/bin" "$dir/examples/ard/ln-pay-local"
  for t in cargo uv python3 bash; do
    printf '#!/bin/sh\necho "%s $*" >> "%s/calls"\nexit 1\n' "$t" "$dir" > "$dir/bin/$t"
  done
  printf '#!/bin/sh\necho base\n' > "$dir/bin/git"
  chmod +x "$dir"/bin/*
  (cd "$dir" && PATH="$dir/bin:$PATH" "$BASH" -e -o pipefail -c "$cmd") > /dev/null 2>&1 || st=$?
  got=$(grep -c . "$dir/calls" 2> /dev/null || true)
  if [[ -n $cmd && $st != 0 && $got == "$want" ]]; then printf 'ok   pre-push: %s runs all %s checks after one fails\n' "$name" "$want"; else
    printf 'FAIL pre-push: %s made %s of %s calls, exit %s: %s\n' "$name" "$got" "$want" "$st" "$cmd"
    fails=$((fails + 1))
  fi
  rm -rf "$dir"
}
chain_runs antislop 3 scripts/antislop-baseline.json
chain_runs 'vector index' 2 VECTORS.md
chain_runs 'library versions agree' 2 deal/go/go.mod
chain_runs 'ln-pay-local lint' 2 examples/ard/ln-pay-local/src/main.rs
# The word check (actionstate#3872), with made-up words only: the whole script on a small repository.
wc=$(mktemp -d)
mkdir -p "$wc/repo/scripts" "$wc/repo/.github" "$wc/repo/docs"
cp "$here/../../scripts/pre-push.sh" "$here/../../scripts/go-test-reads.py" "$here/../../scripts/run-tmp.py" "$wc/repo/scripts/"
cp "$here/../leak_lint.py" "$here/../leak_lint_push.py" "$wc/repo/.github/"
mkdir -p "$wc/repo/.github/scripts"
printf 'true\n' > "$wc/repo/.github/scripts/race-packages.sh"
printf '{"made-up":["zzplanted"]}\n' > "$wc/terms.json"
wc_git() { git -C "$wc/repo" -c user.name=t -c user.email=t@t "$@"; }
(cd "$wc/repo" && git init -q && git config gc.auto 0 && git config maintenance.auto false) &&
  wc_git add . && wc_git commit -qm base && wc_git update-ref refs/remotes/origin/main HEAD
wc_case() { # description, exit status, a fixed line the output holds, environment assignments...
  local what=$1 want=$2 line=$3 st=0 out
  shift 3
  out=$(cd "$wc/repo" && env -u ASG_CHECK_BASE -u PRE_PUSH_CHANGED -u LEAK_LINT_TERMS -u LEAK_LINT_TERMS_FILE "$@" \
    bash scripts/pre-push.sh 2>&1) || st=$?
  if [[ $st == "$want" ]] && grep -qF -- "$line" <<< "$out" && ! grep -q zzplanted <<< "$out"; then
    printf 'ok   %s\n' "$what"
  else
    printf 'FAIL %s: exit %s\n%s\n' "$what" "$st" "$out"
    fails=$((fails + 1))
  fi
}
printf 'plain\n' > "$wc/repo/docs/a.md" && wc_git add . && wc_git commit -qm change
wc_case "pre-push word check: without a list it says it did not run, and passes" 0 'word check not run: no list on this machine'
wc_case "pre-push word check: a list file outside the repository, nothing found" 0 'word check' LEAK_LINT_TERMS_FILE="$wc/terms.json"
printf 'plain\nzzplanted here\n' > "$wc/repo/docs/a.md" && wc_git commit -qam change
wc_case "pre-push word check: a planted word in the tree fails, by file and line" 1 'FAIL word check: docs/a.md:2' \
  LEAK_LINT_TERMS_FILE="$wc/terms.json"
printf 'plain\n' > "$wc/repo/docs/a.md" && wc_git commit -qam 'remove zzplanted'
wc_case "pre-push word check: a word a later commit removed is still found in the pushed lines" 1 ' docs/a.md:2' \
  LEAK_LINT_TERMS="$(cat "$wc/terms.json")"
wc_case "pre-push word check: and in a commit message" 1 'message:1' LEAK_LINT_TERMS_FILE="$wc/terms.json"
wc_git update-ref refs/remotes/origin/main HEAD && echo x > "$wc/repo/docs/zzplanted.bin" && wc_git add . &&
  wc_git commit -qm change
wc_case "pre-push word check: a listed word in a file path is not printed" 1 "a changed file's path" \
  LEAK_LINT_TERMS_FILE="$wc/terms.json"
wc_git update-ref refs/remotes/origin/main HEAD && printf '*.html -diff\n' > "$wc/repo/.gitattributes" &&
  printf 'zzplanted\n' > "$wc/repo/docs/h.html" && wc_git add . && wc_git commit -qm change &&
  printf 'plain\n' > "$wc/repo/docs/h.html" && wc_git commit -qam change
wc_case "pre-push word check: a file git is told not to diff is still read" 1 ' docs/h.html:1' \
  LEAK_LINT_TERMS_FILE="$wc/terms.json"
cp "$wc/terms.json" "$wc/repo/terms.json" && wc_git add . && wc_git commit -qm change
wc_case "pre-push word check: a list file inside the repository is refused" 1 'outside the repository' \
  LEAK_LINT_TERMS_FILE="$wc/repo/terms.json"
rm -rf "$wc"
check_plan "pre-push: a Go file runs antislop (actionstate#4279)" 'antislop: st=0; base=$(git merge-base HEAD origin/main) || st=1; python3 scripts/antislop.py check --base "$base" || st=1; bash scripts/check-moved-paths.sh || st=1; bash scripts/check-module-paths.sh || st=1; exit $st' judge/go/x.go
check_plan "pre-push: a deal package file runs port parity (actionstate#4505)" 'port parity: cd test/interop && go test -count=1 ./port-parity' deal/go/dealprofile/xdealv1/check.go
check_plan "pre-push: the parity table runs port parity (actionstate#4505)" 'port parity: ' docs/PORT-PARITY.tsv
# Its own files changed, so it runs ahead of the other first-group steps (actionstate#4505).
if got=$(plan_of docs/PORT-PARITY.tsv changelog.d/x.md) && got=$(grep -m 1 -v '^word check' <<<"$got") && [[ "$got" == 'port parity: '* ]]; then
  printf 'ok   pre-push: a changed parity table runs port parity first\n'
else
  printf 'FAIL pre-push: a changed parity table does not run port parity first: %s\n' "$got"
  fails=$((fails + 1))
fi
check_plan "pre-push: antislop's baseline alone runs antislop" 'antislop: ' scripts/antislop-baseline.json
prepush_plan "pre-push: the judge module's own checks run before what its change only reaches" \
  'judge gofmt|judge go mod tidy|judge go vet|skills check|antislop|judge/go tests' judge/go/x.go
prepush_plan "pre-push: the judge schemas check, which a Go change does not make its own, stays behind the fragment" \
  'judge gofmt|judge go mod tidy|judge go vet|skills check|changelog fragments|vector index|judge schemas|antislop|judge/go tests|AAC vectors' \
  judge/go/x.go testdata/judge/x.json changelog.d/x.md
prepush_plan "pre-push: a deal change runs the module checks, internal/deal and its browser tests" \
  "$dc|antislop|deal cmd tests|internal/deal 1/1|deal browser tests" deal/go/internal/deal/deal.go
prepush_plan "pre-push: the presentation fixtures run the deal browser tests (evidencebook#1636)" \
  "$dc|$bc|report tests|internal/deal 1/1|deal browser tests|report browser tests" plugin/go/testdata/presentation/1-x/snapshot.json
prepush_plan "pre-push: a change to a package internal/deal imports runs its plain pass once, no browser or cmd step (actionstate#3262)" \
  "$dc|antislop|deal tests|internal/deal 1/1|deal-v1 differential" deal/go/internal/placeappend/placeappend.go
prepush_plan "pre-push: a schema internal/deal reaches through an imported package runs it (actionstate#3262)" \
  "$dc|deal tests|internal/deal 1/1|deal-v1 differential" deal/go/dealprofile/x-deal-v1/x-deal-v1.schema.json
check_plan "pre-push: a Go file of a shared package checks the port parity table (actionstate#4429)" 'port parity table: ' \
  deal/go/dealprofile/check.go
check_plan "pre-push: the port parity table alone is checked (actionstate#4429)" 'port parity table: ' docs/PORT-PARITY.tsv
# A test that reads another module's file by a relative path selects its package (actionstate#3933).
check_plan "pre-push: an engine golden file internal/deal reads runs it (actionstate#3933)" 'internal/deal 1/1' \
  engine/go/guard/testdata/emit/golden/booking-55880.out.json
check_plan "pre-push: a skills file internal/deal reads runs it (actionstate#3933)" 'internal/deal 1/1' skills/deal/SKILL.md
prepush_plan "pre-push: a file no Go test reads selects no Go package (actionstate#3933)" "" README.md
check_plan "pre-push: a path a test passes to a helper piece by piece runs it (actionstate#3933)" \
  'interop go test: cd test/interop && go test -count=1 ./answer ./personal-history' docs/THIRD-PARTY-VERIFIER.md
prepush_plan "pre-push: a plugin helper change runs the plugin module's own tests" \
  "$ic|antislop|internal/plugin tests" internal/plugin/packfile/packfile.go
prepush_plan "pre-push: capsulectl's go.mod runs its module checks" "$cc|library versions agree|antislop|.github helper tests|release-set drift tests" plugin/go/go.mod
prepush_plan "pre-push: deal/go's go.mod runs the module checks, its root package and the deal browser tests (the viewer pin)" \
  "$dc|library versions agree|antislop|deal tests|internal/deal 1/1|deal browser tests|deal-v1 differential|.github helper tests|release-set drift tests" deal/go/go.mod
prepush_plan "pre-push: the x-deal-v1 Rust report code runs the differential (actionstate#3903)" \
  "rust vocabulary|rust fmt|rust clippy|deal gofmt|deal go mod tidy|deal go vet|rust tests|deal tests|internal/deal 1/1|deal-v1 differential" deal/rust/src/v1/report.rs
for f in deal/go/dealprofile/xdealv1/report.go deal/go/dealprofile/report.go deal/python/actionstate_deal/v1/report.py \
  deal/python/actionstate_deal/report.py deal/python/actionstate_deal/_data/x-deal-v1-types.json \
  deal/rust/schemas/vendor/x-deal-v1/x-deal-v1.schema.json testdata/deal-v1/x.json test/interop/parallel.py \
  deal/go/standardhistory/standardhistory.go internal/plugin/currency/x.go rust/evidencebook/src/lib.rs; do
  check_plan "pre-push: $f runs the x-deal-v1 differential (actionstate#3903)" 'deal-v1 differential: ' "$f"
done
prepush_plan "pre-push: deal/go's go.sum runs the deal browser tests" "$dc|antislop|deal tests|internal/deal 1/1|deal browser tests|deal-v1 differential" deal/go/go.sum
prepush_plan "pre-push: report/go's go.mod runs the module checks and the Result vectors of its pinned AAC" "$bc|library versions agree|antislop|report tests|report browser tests|AAC Result vectors|.github helper tests|release-set drift tests" report/go/go.mod
check_plan "pre-push: the root AGENTS.md alone runs the skills check (test_skill_tree)" "skills check" AGENTS.md
check_plan "pre-push: a bare root assets entry, a link say, runs the skills check" "skills check" assets
check_plan "pre-push: a bare root references entry runs the skills check" "skills check" references
check_plan "pre-push: skills.yml alone runs the skills check, whose tests read its text" "skills check" .github/workflows/skills.yml
prepush_plan "pre-push: company-packages.json alone runs the .github helper tests (evidencebook#2614)" ".github helper tests" .github/company-packages.json
prepush_plan "pre-push: the book's own Result vector test runs the Result vectors" "$bc|antislop|report tests|report cmd tests|report browser tests|AAC Result vectors" report/go/internal/book/aac_result_vectors_test.go
prepush_plan "pre-push: a change to deal/go/cmd alone runs it once, with no extra plain step (evidencebook#1677)" \
  "$dc|antislop|deal tests" deal/go/cmd/help_groups_test.go
prepush_plan "pre-push: a deal or book change also runs each cmd's plain tests (evidencebook#1677)" \
  "$dc|$bc|antislop|report tests|deal cmd tests|report cmd tests|internal/deal 1/1|deal browser tests|report browser tests" report/go/internal/book/book.go deal/go/internal/deal/deal.go
prepush_plan "pre-push: a ci.yml change alone runs the AAC vectors, as ci.yml's aac-vectors job (evidencebook#1290), and the TS tests of company-specs (the ci.yml-only selector gap)" \
  "AAC vectors|AAC Result vectors|TS tests|.github helper tests|CI scripts tests" .github/workflows/ci.yml
prepush_plan "pre-push: the Result producer check alone runs only that step and the CI scripts tests (evidencebook#1295)" \
  "AAC Result vectors|CI scripts tests" scripts/check_aac_result_vectors.py
prepush_plan "pre-push: the referee's judge Results run the engine check and the Result producer check" \
  "engine check|AAC Result vectors" vectors/engine/referee/v0/judge-results.json
prepush_plan "pre-push: an engine Result fixture runs the Result producer check and the engine check" \
  "engine check|AAC Result vectors" engine/python/tests/fixtures/evidence-result/coverage-report-result.json
prepush_plan "pre-push: a viewer change alone runs the viewer's own light check (evidencebook#1629)" \
  "viewer check" report/viewer/ts/src/browser.ts
prepush_plan "pre-push: a receipt source runs the receipt generator's check too (actionstate#4671)" \
  "viewer check|receipt generator" report/viewer/go/receipt/receipt_core.js
check_plan "pre-push: a kit stylesheet the generator reads runs its check" \
  'receipt generator: ' report/viewer/src/capsule_viewer/static/kit.css
# A checkout without the nested module (a branch cut before it) has no such step.
nm=$(mktemp -d)
git clone -q --shared "$here/../.." "$nm/repo"
cp "$here/../../scripts/pre-push.sh" "$nm/repo/scripts/"
rm -f "$nm/repo/report/viewer/go/receipt/internal/gen/go.mod"
echo report/viewer/go/receipt/receipt_core.js > "$nm/changed"
if got=$(cd "$nm/repo" && PRE_PUSH_CHANGED=$nm/changed ASG_GATE_CPUS=2 bash scripts/pre-push.sh --plan) &&
  grep -q '^viewer check:' <<<"$got" && ! grep -q '^receipt generator:' <<<"$got"; then
  echo 'ok   pre-push: without the generator module its step is not planned (actionstate#4671)'
else
  printf 'FAIL pre-push: the plan without the generator module:\n%s\n' "${got:-}"
  fails=$((fails + 1))
fi
rm -rf "$nm"
prepush_plan "pre-push: the log library's pin alone runs the AAC vectors and the TS tests, as the capsule pin does" \
  "AAC vectors|TS tests" .github/cll-ref
prepush_plan "pre-push: a testdata change runs the AAC vectors" \
  "vector index|AAC vectors" testdata/subject/x.json
prepush_plan "pre-push: engine vectors alone run the engine check and not the AAC vectors" \
  "engine check" vectors/engine/admission/x.json
prepush_plan "pre-push: a cmd and a book change together add no second cmd step (evidencebook#1677)" \
  "$bc|antislop|report tests|report browser tests" report/go/internal/book/book.go report/go/cmd/help_groups_test.go
prepush_plan "pre-push: a change outside internal/deal and internal/book runs no cmd step" \
  "$dc|antislop|deal tests|internal/deal 1/1|deal-v1 differential" deal/go/internal/placeappend/placeappend.go
prepush_plan "pre-push: a book change runs the report browser tests and no deal one" "$bc|antislop|report tests|report cmd tests|report browser tests" report/go/internal/book/book.go
prepush_plan "pre-push: the plan needs no Chrome" "$dc|antislop|deal cmd tests|internal/deal 1/1|deal browser tests" deal/go/internal/deal/deal.go
prepush_plan "pre-push: a fixture alone runs its package and the module checks" \
  "$bc|report tests|report cmd tests|report browser tests" report/go/internal/book/testdata/x.json
# The company-specs job's seconds-fast steps (evidencebook#1988), each by its own inputs.
prepush_plan "pre-push: VECTORS.md alone runs the vector index check" "vector index" VECTORS.md
prepush_plan "pre-push: the vector index script alone runs the vector index check" "vector index|CI scripts tests" scripts/check_vector_index.py
prepush_plan "pre-push: the vector index tests alone run the vector index check" "vector index|CI scripts tests" scripts/test_check_vector_index.py
prepush_plan "pre-push: a moved set's TS test file runs the TS tests" "TS tests" ts/test/card-registration-vectors.test.ts
prepush_plan "pre-push: a moved set's corpus a TS test reads runs the TS tests and the vector index check" "$bc|vector index|report tests|AAC vectors|TS tests" testdata/card-registration-v0/vectors.json
prepush_plan "pre-push: the standard-history-v0 corpus no TS test reads does not run the TS tests (capsule-viewer's checker covers it)" "$bc|$ic|vector index|report tests|internal/plugin tests|AAC vectors" testdata/standard-history-v0/vectors-6.json
prepush_plan "pre-push: the display terms spec runs the spec terms check" "spec terms" spec/verification-display-v0.md
prepush_plan "pre-push: a judge schema fixture runs the judge schema check and the vector index check" \
  "vector index|judge schemas|AAC vectors" testdata/judge/x.json
prepush_plan "pre-push: the display terms checker runs the spec terms check" "spec terms" spec/check-verification-display-terms.py
prepush_plan "pre-push: another spec does not run the spec terms check" "" spec/contract-report-v1.md
prepush_plan "pre-push: a judge schema file runs the judge schema check" "judge schemas" schemas/judge/x.schema.json
prepush_plan "pre-push: the judge schema checker alone runs only its check" "judge schemas" schemas/check_judge_record_examples.py
prepush_plan "pre-push: the judge types alone run the judge schema check" "judge schemas" schemas/_judge_types.py
check_plan "pre-push: a vendored schema runs the judge schema check" "judge schemas" schemas/vendor/epistemic-types.json
prepush_plan "pre-push: an unrelated doc runs none of the three" "" docs/GUIDE.md
# A list longer than a pipe's buffer, the matching paths first: no step is lost.
many=()
for ((i = 0; i < 3000; i++)); do many+=("deal/rust/src/a-rather-long-file-name-$i.rs"); done
prepush_plan "pre-push: a long change list loses no step" "$rs|deal-v1 differential" "${many[@]}"
prepush_plan "pre-push: a deleted package runs the module checks and no test" "$dc|antislop" deal/go/internal/gone/gone.go
prepush_plan "pre-push: an interop program change runs the interop checks and both passes" \
  "interop gofmt|interop go mod tidy|interop go vet|antislop|interop go test|interop go test -race" test/interop/verify/verify.go
prepush_plan "pre-push: a report change" \
  "$bc|antislop|report tests|report browser tests|AAC Result vectors" report/go/report.go
prepush_plan "pre-push: a rust change runs no Go step" "$rs|deal-v1 differential" deal/rust/src/lib.rs
check_plan "pre-push: a rust crate change tests that crate" "cargo test --locked --all-features -p actionstate-deal" deal/rust/src/lib.rs
check_plan "pre-push: a rust workspace file tests the workspace" "cargo test --locked --all-features --workspace" rust/Cargo.lock
prepush_plan "pre-push: a core Python change runs the Python tests and the checkpoint reader comparison" "python tests|checkpoint readers agree" python/evidencebook/__init__.py
check_plan "pre-push: a core Python change tests the core distribution" "pytest -q python/tests --ignore-glob=\"*_vectors.py\"" python/evidencebook/__init__.py
prepush_plan "pre-push: a deal Python change runs the Python tests" "python tests|deal-v1 differential" deal/python/actionstate_deal/x.py
check_plan "pre-push: a deal Python change tests the deal distribution alone" "&& cd deal/python" deal/python/actionstate_deal/x.py
check_plan "pre-push: a standard history vector generator change runs the deal tests that regenerate it" "&& cd deal/python" python/scripts/generate_standard_history_v0_vectors.py
check_plan "pre-push: a reader vector generator change runs the deal tests that regenerate it" "&& cd deal/python" python/scripts/generate_standard_history_reader_vectors.py
prepush_plan "pre-push: the Goose loop is CI's goose job's" "" python/examples/goose/loop.py
prepush_plan "pre-push: a doc change has no local step" "" docs/GUIDE.md
prepush_plan "pre-push: a CI script change runs these tests" "CI scripts tests" scripts/ci-local.sh
prepush_plan "pre-push: a changelog fragment is checked" "changelog fragments" changelog.d/x.md
# The macOS-only test is planned for either file of the parallel runner on macOS,
# and for neither elsewhere (the plan itself must still succeed).
for f in test/interop/parallel.py test/interop/test_parallel.py; do
  if [[ "$(uname)" == Darwin ]]; then
    check_plan "pre-push: $f plans the macOS-only test" "interop pipe pressure:" "$f"
  elif got=$(plan_of "$f") && ! grep -qF "interop pipe pressure" <<<"$got"; then
    printf 'ok   pre-push: %s plans no macOS-only test off macOS\n' "$f"
  else
    printf 'FAIL pre-push: %s off macOS:\n%s\n' "$f" "$got"
    fails=$((fails + 1))
  fi
done
# A PATH whose first bash is macOS's 3.2: the check runs under a newer one.
if [[ -x /bin/bash ]] && ! /bin/bash -c '((BASH_VERSINFO[0] >= 4))' && [[ -x /opt/homebrew/bin/bash || -x /usr/local/bin/bash ]]; then
  ch=$(mktemp)
  printf 'report/go/internal/book/book.go\n' > "$ch"
  if got=$(PRE_PUSH_CHANGED=$ch PATH="/bin:$PATH" /bin/bash "$here/../../scripts/pre-push.sh" --plan) && grep -q '^report tests:' <<<"$got"; then
    printf 'ok   pre-push: started with bash 3.2, it runs under a newer one\n'
  else
    printf 'FAIL pre-push: started with bash 3.2:\n%s\n' "$got"
    fails=$((fails + 1))
  fi
  rm -f "$ch"
fi
if bash "$here/../../scripts/pre-push.sh" --bogus > /dev/null 2>&1; then
  printf 'FAIL pre-push: an unknown flag exited 0\n'
  fails=$((fails + 1))
else printf 'ok   pre-push: an unknown flag fails\n'; fi

# The deal browser tests' selector is capsulectl.yml's deal-pages "drawn text" one,
# anchored the same way, and matches real tests (evidencebook#1636).
sel=$(sed -n "s/^deal_browser_tests='\(.*\)'\$/\1/p" "$here/../../scripts/pre-push.sh")
ci_sel=$(grep -o "'^(TestV1ReportPage[^']*'" "$here/../workflows/capsulectl.yml" | tr -d "'")
if [[ -n "$sel" && "$sel" == "$ci_sel|^(TestPresentation|TestOverflowBaselineCheck)" ]]; then printf 'ok   pre-push: the deal browser selector is capsulectl.yml'"'"'s plus the presentation tests\n'; else
  printf 'FAIL pre-push: the deal browser selector differs from capsulectl.yml'"'"'s:\n  local: %s\n  ci:    %s\n' "$sel" "$ci_sel"
  fails=$((fails + 1))
fi
# Every name the selector lists selects at least one real test, so a rename cannot drop one silently.
real=$(grep -hoE '^func Test[A-Za-z0-9_]+' "$here/../../deal/go/internal/deal/"*_test.go | sed 's/^func //')
dead=""
for n in $(grep -oE 'Test[A-Za-z0-9]+' <<<"${sel%|^(TestPresentation*}" | sort -u); do
  grep -qE "$sel" <<<"$(grep -E "^$n" <<<"$real")" || dead+=" $n"
done
if [[ -z "$dead" && -n "$real" ]]; then printf 'ok   pre-push: every deal browser test name selects a real test\n'; else
  printf 'FAIL pre-push: names selecting no test:%s\n' "${dead:- (no tests read)}"; fails=$((fails + 1)); fi
# report/go's browser assertions run before a push (actionstate#3462): both packages that hold them, whole.
check_plan "pre-push: a book change runs the report package and the book with a browser (actionstate#3462)" \
  'go test -count=1 . ./internal/book' report/go/internal/book/book.go
check_plan "pre-push: a report viewer pin runs the report browser tests (actionstate#3462)" 'report browser tests' report/go/go.mod
check_plan "pre-push: with no Chrome the report browser step names what it skipped (actionstate#3462)" \
  'SKIPPED: report/go browser assertions' report/go/internal/book/book.go
# A change to the shared samples alone runs the deal/go tests that read them (actionstate#3624).
check_plan "pre-push: a shared report bundle sample runs the deal/go packages that read it (actionstate#3624)" \
  "CAPSULE_TEST_PKGS='./dealprofile/xdealv1 ./readiness'" testdata/deal-v1/report-bundle/vectors.json
check_plan "pre-push: a shared holder sample alone runs xdealv1 (actionstate#3624)" \
  "CAPSULE_TEST_PKGS='./dealprofile/xdealv1'" testdata/deal-v1/holder/transcripts.json
# scripts/find-chrome.sh: the browser the deal browser tests use.
fc=$(mktemp -d)
mkdir -p "$fc/bin"
for u in Darwin/arm64:mac-arm64 Darwin/x86_64:mac-x64; do
  plat=${u#*:}
  for v in 154.0.1.1 155.0.8059.39; do
    d="$fc/cache/chrome/$v-$plat/chrome-$plat/Google Chrome for Testing.app/Contents/MacOS"
    mkdir -p "$d"
    printf '#!/bin/sh\necho "Google Chrome for Testing %s "\n' "$v" > "$d/Google Chrome for Testing"
    chmod +x "$d/Google Chrome for Testing"
  done
done
printf '#!/bin/sh\nif [ "$1" = -s ]; then echo Darwin; else echo "$FAKE_ARCH"; fi\n' > "$fc/bin/uname"
chmod +x "$fc/bin/uname"
# A newer half-installed build (not executable) must not hide an older good one.
d="$fc/cache/chrome/199.0.0.0-mac-arm64/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS"
mkdir -p "$d"
: > "$d/Google Chrome for Testing"
find_chrome() { env -u CAPSULECTL_CHROME PATH="$fc/bin:$PATH" EB_CI_CACHE="$fc/cache" "$@" bash "$here/../../scripts/find-chrome.sh" 2> "$fc/err"; }
got=$(find_chrome FAKE_ARCH=arm64)
chmod +x "$d/Google Chrome for Testing"
gote=$(find_chrome FAKE_ARCH=arm64)
printf '#!/bin/sh\n' > "$d/Google Chrome for Testing"
gotb=$(find_chrome FAKE_ARCH=arm64)
# A version folder of its own: macOS may refuse to put anything where a program in an .app has run.
dd="$fc/cache/chrome/198.0.0.0-mac-arm64/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS"
mkdir -p "$dd/Google Chrome for Testing/x"
rm -f "$d/Google Chrome for Testing"
gotd=$(find_chrome FAKE_ARCH=arm64)
rm -rf "$fc/cache/chrome/198.0.0.0-mac-arm64"
rm -rf "$fc/cache/chrome/199.0.0.0-mac-arm64"
# A version folder holding a newline: what its path would be split into is not run. The first half is an
# executable that leaves a mark.
nl="$fc/cache/chrome/999"$'\n'"0-mac-arm64"
mkdir -p "$nl/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS"
printf '#!/bin/sh\n' > "$nl/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing"
chmod +x "$nl/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing"
printf '#!/bin/sh\n: > "%s"\necho " 999 "\n' "$fc/ran" > "$fc/cache/chrome/999"
chmod +x "$fc/cache/chrome/999"
gotn=$(find_chrome FAKE_ARCH=arm64)
rm -rf "$nl" "$fc/cache/chrome/999"
got2=$(find_chrome FAKE_ARCH=arm64)
if [[ "$got" == "$got2" ]]; then printf 'ok   find-chrome: a newer build that is not executable is skipped\n'; else
  printf 'FAIL find-chrome: a non-executable build hid the good one: %s vs %s\n' "$got" "$got2"; fails=$((fails + 1)); fi
if [[ "$gote" == "$got2" ]]; then printf 'ok   find-chrome: a newer build whose program is empty is skipped\n'; else
  printf 'FAIL find-chrome: an empty program hid the good one: %s vs %s\n' "$gote" "$got2"; fails=$((fails + 1)); fi
if [[ "$gotb" == "$got2" ]]; then printf 'ok   find-chrome: a newer build that prints no version is skipped\n'; else
  printf 'FAIL find-chrome: a broken program hid the good one: %s vs %s\n' "$gotb" "$got2"; fails=$((fails + 1)); fi
if [[ "$gotn" == "$got2" && ! -e "$fc/ran" ]]; then printf 'ok   find-chrome: a build whose path holds a newline is skipped\n'; else
  printf 'FAIL find-chrome: a newline path gave %s\n' "$gotn"; fails=$((fails + 1)); fi
if [[ "$gotd" == "$got2" ]]; then printf 'ok   find-chrome: a newer build whose program is a directory is skipped\n'; else
  printf 'FAIL find-chrome: a directory hid the good one: %s vs %s\n' "$gotd" "$got2"; fails=$((fails + 1)); fi
if [[ "$got" == "$fc/cache/chrome/155.0.8059.39-mac-arm64/"* ]]; then printf 'ok   find-chrome: the newest cached build for this platform\n'; else
  printf 'FAIL find-chrome: arm64 picked %s\n' "$got"; fails=$((fails + 1)); fi
got=$(find_chrome FAKE_ARCH=x86_64)
if [[ "$got" == "$fc/cache/chrome/155.0.8059.39-mac-x64/"* ]]; then printf 'ok   find-chrome: ... and only a build of the matching architecture\n'; else
  printf 'FAIL find-chrome: x86_64 picked %s\n' "$got"; fails=$((fails + 1)); fi
got=$(find_chrome FAKE_ARCH=arm64 CAPSULECTL_CHROME=/bin/sh)
if [[ "$got" == /bin/sh ]]; then printf 'ok   find-chrome: CAPSULECTL_CHROME wins\n'; else
  printf 'FAIL find-chrome: CAPSULECTL_CHROME gave %s\n' "$got"; fails=$((fails + 1)); fi
got=$(cd "$fc/bin" && find_chrome FAKE_ARCH=arm64 CAPSULECTL_CHROME=./uname CDPATH="$fc")
if [[ "$got" == "$fc/bin/uname" ]]; then printf 'ok   find-chrome: a relative CAPSULECTL_CHROME comes back absolute\n'; else
  printf 'FAIL find-chrome: a relative CAPSULECTL_CHROME gave %s\n' "$got"; fails=$((fails + 1)); fi
got=$(cd "$fc" && find_chrome FAKE_ARCH=arm64 EB_CI_CACHE=cache CDPATH="$fc/bin:$fc")
if [[ "$got" == "$fc/cache/chrome/155.0.8059.39-mac-arm64/"* ]]; then printf 'ok   find-chrome: a relative EB_CI_CACHE comes back absolute\n'; else
  printf 'FAIL find-chrome: a relative EB_CI_CACHE gave %s\n' "$got"; fails=$((fails + 1)); fi
if ! find_chrome FAKE_ARCH=arm64 CAPSULECTL_CHROME="$fc/nope" > /dev/null && grep -q 'is not an executable' "$fc/err"; then
  printf 'ok   find-chrome: a CAPSULECTL_CHROME that is no executable fails\n'; else
  printf 'FAIL find-chrome: a bad CAPSULECTL_CHROME\n'; fails=$((fails + 1)); fi
pin=$(awk '/chrome-version:/ { print $2; exit }' "$here/../workflows/capsulectl.yml")
if ! find_chrome FAKE_ARCH=arm64 EB_CI_CACHE="$fc/empty" > /dev/null && grep -qF "chrome.sh $pin," "$fc/err" && grep -qF "npx @puppeteer/browsers install chrome@$pin" "$fc/err"; then
  printf 'ok   find-chrome: nothing found fails and says how to get one\n'; else
  printf 'FAIL find-chrome: empty cache:\n%s\n' "$(cat "$fc/err")"; fails=$((fails + 1)); fi
rm -rf "$fc"

# A run, on a small repository of real modules: its tests log "<name> race" or
# "<name> plain" to $RAN, and the one $FAIL_TEST names fails.
pp=$(mktemp -d)
(
  set -e
  r=$pp/repo
  mkdir -p "$r/test/interop/verify" "$r/scripts" "$r/.github/scripts" "$r/plugin/go/scripts" "$r/plugin/go/cmd" "$r/deal/go/internal/deal" "$r/deal/go/cmd" "$r/report/go/internal/book" "$r/report/go/cmd"
  cp "$here/../../scripts/pre-push.sh" "$here/../../scripts/go-test-reads.py" "$r/scripts/"
  cp "$here/../../scripts/find-chrome.sh" "$r/scripts/"
  # The antislop step runs on any Go change; the real floor is antislop.yml's and scripts/test_antislop.py's to test.
  printf 'print("antislop: stub")\n' > "$r/scripts/antislop.py"
  printf 'true\n' > "$r/scripts/check-moved-paths.sh"
  printf 'true\n' > "$r/scripts/check-module-paths.sh"
  cp "$here/race-packages.sh" "$here/go-test-queue.sh" "$here/helper-tests-changed.sh" "$r/.github/scripts/"
  cp "$here/../../plugin/go/scripts/test.sh" "$r/plugin/go/scripts/"
  gov=$(awk '$1 == "go" { print $2 }' "$here/../../test/interop/go.mod")
  printf 'module example.test/root/test/interop\n\ngo %s\n' "$gov" > "$r/test/interop/go.mod"
  printf 'module example.test/root/capsulectl\n\ngo %s\n' "$gov" > "$r/plugin/go/go.mod"
  printf 'module example.test/root/deal/go\n\ngo %s\n' "$gov" > "$r/deal/go/go.mod"
  printf 'module example.test/root/report/go\n\ngo %s\n' "$gov" > "$r/report/go/go.mod"
  printf 'package verify\n' > "$r/test/interop/verify/verify.go"
  printf 'package cmd\n' > "$r/plugin/go/cmd/cmd.go"
  # dir:package:the name its tests carry; the two cmd packages are told apart by it
  for spec in deal/go/internal/deal:deal:Deal deal/go/cmd:cmd:Dcmd report/go/internal/book:book:Book report/go/cmd:cmd:Rcmd; do
    IFS=: read -r rel p P <<<"$spec"
    d=$r/$rel
    printf 'package %s\n' "$p" > "$d/$p.go"
    printf '//go:build race\n\npackage %s\n\nconst pass = "race"\n' "$p" > "$d/race_test.go"
    printf '//go:build !race\n\npackage %s\n\nconst pass = "plain"\n' "$p" > "$d/plain_test.go"
    {
      printf 'package %s\n\nimport (\n\t"os"\n\t"testing"\n)\n\n' "$p"
      cat <<'GOTEST'
func ran(t *testing.T) {
	f, err := os.OpenFile(os.Getenv("RAN"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(t.Name() + " " + pass + "\n"); err != nil {
		t.Fatal(err)
	}
	env, err := os.OpenFile(os.Getenv("RAN")+".env", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer env.Close()
	if _, err := env.WriteString("GOGC=" + os.Getenv("GOGC") + " BATCHES=" + os.Getenv("CAPSULE_TEST_BATCHES") + "\n"); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("FAIL_TEST") == t.Name() {
		t.Fatal("the injected reason")
	}
}
GOTEST
      for n in A B C D; do printf '\nfunc Test%s%s(t *testing.T) { ran(t) }\n' "$P" "$n"; done
    } > "$d/${p}_test.go"
  done
  cd "$r"
  git init -q
  git config user.name t
  git config user.email t@example.test
  # No background gc or maintenance: one still writing into .git/objects when `rm -rf "$pp"` runs fails the cleanup ("Directory not empty").
  git config gc.auto 0
  git config maintenance.auto false
  git add scripts .github plugin deal report test
  git commit -qm base
  git update-ref refs/remotes/origin/main HEAD
) || { printf 'FAIL pre-push run: could not build the fixture repository\n'; fails=$((fails + 1)); }
pp_commit() { # file, content: HEAD becomes origin/main plus this one change
  (cd "$pp/repo" && git reset -q --hard origin/main && printf '%b' "$2" > "$1" && git add "$1" && git commit -qm change)
}
# A stand-in Chrome (the deal browser tests only look at its path and version) and a
# `go` that logs what the browser tests' command sees, then runs the real one.
printf '#!/bin/sh\necho "Fake Chrome for Testing 1.0"\n' > "$pp/chrome"
chmod +x "$pp/chrome"
mkdir -p "$pp/chromego"
printf '#!/bin/sh\ncase "$1" in test) k=other; case "$*" in *TestPresentation*) k=browser ;; esac; echo "$k CHROME=$CAPSULECTL_CHROME PINNED=$CAPSULECTL_PRESENTATION_PINNED UPDATE=$CAPSULECTL_UPDATE_PRESENTATION_SNAPSHOTS$CAPSULECTL_UPDATE_PRESENTATION_PAGES$CAPSULECTL_UPDATE_PRESENTATION_PASS" >> "$RAN.chrome" ;; esac\nexec "%s" "$@"\n' "$(command -v go)" > "$pp/chromego/go"
chmod +x "$pp/chromego/go"
pp_run() { # env...: runs the fixture's check; output in $pp/out, test log in $pp/ran
  : > "$pp/ran"
  rm -f "$pp/ran.env" "$pp/ran.selector" "$pp/ran.chrome"
  (cd "$pp/repo" && env -u GITHUB_ACTIONS -u GOFLAGS -u GOGC -u CAPSULE_TEST_BATCHES -u ASG_CHECK_BASE CAPSULECTL_CHROME="$pp/chrome" EVIDENCEBOOK_CHROME="$pp/no-chrome" PATH="$pp/chromego:$PATH" RAN="$pp/ran" ASG_GATE_CPUS=2 PRE_PUSH_DEAL_SHARDS=2 "$@" bash scripts/pre-push.sh ${PP_ARGS:-}) > "$pp/out" 2>&1  # PP_ARGS: its arguments, when a check needs some
}
every_once() { # Deal or Book, and its cmd's prefix: each of its four tests ran once per pass, and the cmd's once, plain (evidencebook#1677)
  local want
  want=$(for n in A B C D; do printf 'Test%s%s plain\nTest%s%s race\nTest%s%s plain\n' "$1" "$n" "$1" "$n" "$2" "$n"; done | sort)
  [[ "$(sort "$pp/ran")" == "$want" ]]
}
every_once_plain() { # Deal and its cmd's prefix: each of its four tests ran once, without race, and the cmd's once, plain (evidencebook#1677)
  local want
  want=$(for n in A B C D; do printf 'Test%s%s plain\nTest%s%s plain\n' "$1" "$n" "$2" "$n"; done | sort)
  [[ "$(sort "$pp/ran")" == "$want" ]]
}
pp_check() { # description, command...
  local what=$1
  shift
  if "$@"; then printf 'ok   %s\n' "$what"; else
    printf 'FAIL %s\n%s\nran:\n%s\n' "$what" "$(tail -25 "$pp/out")" "$(cat "$pp/ran")"
    fails=$((fails + 1))
  fi
}
failed_with() { ! pp_run "${@:2}" && grep -qE "$1" "$pp/out"; }
pp_commit deal/go/internal/deal/deal.go 'package deal\n\n// changed\n'
pp_check "pre-push run: a deal change passes, a caller's shard and pass ignored" pp_run CAPSULE_TEST_SHARD=1/9 CAPSULE_TEST_PASS=race
pp_check "pre-push run: every internal/deal test ran once, without race" every_once_plain Deal Dcmd
pp_check "pre-push run: outside GitHub Actions the queue prints no result list" bash -c '! grep -q "^PASS: TestDealA" "$1"' _ "$pp/out"
pp_env() { [[ "$(sort -u "$pp/ran.env")" == "$1" ]]; }
# The deal browser tests (evidencebook#1636): the browser is set and no caller variable
# pins the fonts or lets a test rewrite a snapshot or page, for every step.
pp_check "pre-push run: a deal change runs the browser tests with the caller's Chrome" bash -c 'grep -qF "browser CHROME=$1 " "$2/ran.chrome"' _ "$pp/chrome" "$pp"
pp_check "pre-push run: a caller's pin and update variables are dropped" pp_run CAPSULECTL_PRESENTATION_PINNED=1 CAPSULECTL_UPDATE_PRESENTATION_SNAPSHOTS=1 CAPSULECTL_UPDATE_PRESENTATION_PAGES=1 CAPSULECTL_UPDATE_PRESENTATION_PASS=1
pp_check "pre-push run: ... the browser step saw none of them" grep -qxF "browser CHROME=$pp/chrome PINNED= UPDATE=" "$pp/ran.chrome"
pp_check "pre-push run: ... nor did the other go test steps, which did run" bash -c 'grep -q "^other " "$1/ran.chrome" && ! grep -E "PINNED=1|UPDATE=1" "$1/ran.chrome"' _ "$pp"
PP_ARGS=--keep-going pp_check "pre-push run: no Chrome found fails the browser step and says how to get one" failed_with 'no Chrome for Testing found' CAPSULECTL_CHROME= EB_CI_CACHE="$pp/nocache"
pp_check "pre-push run: ... the summary names the step" grep -qE '^deal browser tests +FAIL' "$pp/out"
pp_check "pre-push run: ... the other steps still ran" grep -q '^TestDealA ' "$pp/ran"
pp_check "pre-push run: internal/deal runs with its GOGC and batch count, deal/go/cmd without them" pp_env $'GOGC= BATCHES=\nGOGC=400 BATCHES=12'
pp_check "pre-push run: the default single shard passes" pp_run PRE_PUSH_DEAL_SHARDS= GITHUB_ACTIONS=true
pp_check "pre-push run: ... and under GitHub Actions lists each test's result" grep -qx 'PASS: TestDealA' "$pp/out"
pp_check "pre-push run: ... and runs every internal/deal test once, without race" every_once_plain Deal Dcmd
PP_ARGS=--keep-going pp_check "pre-push run: a failed test fails the check and prints why" failed_with 'the injected reason' FAIL_TEST=TestDealA
pp_check "pre-push run: the other shard still runs after a failed one" grep -q '^TestDealB ' "$pp/ran"
pp_check "pre-push run: the summary names the failed shard" grep -qE '^internal/deal 1/2 +FAIL' "$pp/out"
pp_commit report/go/internal/book/book.go 'package book\n\n// changed\n'
pp_check "pre-push run: a book change passes" pp_run
pp_check "pre-push run: a book change runs book's tests, both passes, and cmd's plain pass" every_once Book Rcmd
pp_check "pre-push run: ... without internal/deal's settings" pp_env 'GOGC= BATCHES='
pp_check "pre-push run: ... and with no Chrome the summary names the skipped browser assertions (actionstate#3462)" bash -c 'sed -n "/^== summary ==/,\$p" "$1/out" | grep -q "^SKIPPED: report/go browser assertions"' _ "$pp"
# Each launcher's cmd reads its internal package's command tree (evidencebook#1677).
pp_check "pre-push run: ... a failing report/go/cmd test fails the check and prints why" failed_with 'the injected reason' FAIL_TEST=TestRcmdA
pp_check "pre-push run: ... the summary names its step" grep -qE '^report cmd tests +FAIL' "$pp/out"
pp_commit report/go/cmd/cmd.go 'package cmd\n\n// changed\n'
pp_check "pre-push run: a cmd change passes" pp_run
pp_check "pre-push run: ... runs cmd once per pass, not a second plain pass" bash -c 'want=$(for n in A B C D; do printf "TestRcmd%s plain\nTestRcmd%s race\n" $n $n; done | sort); [[ "$(sort "$1/ran")" == "$want" ]]' _ "$pp"
# A change to cmd and to book together: cmd is selected by its own path, so its plain pass is not added a second time.
(cd "$pp/repo" && git reset -q --hard origin/main && printf 'package cmd\n\n// changed\n' > report/go/cmd/cmd.go && printf 'package book\n\n// changed\n' > report/go/internal/book/book.go && git add report && git commit -qm change)
pp_check "pre-push run: a cmd and a book change together pass" pp_run
pp_check "pre-push run: ... run cmd once per pass and book once per pass" bash -c 'want=$(for n in A B C D; do printf "TestRcmd%s plain\nTestRcmd%s race\nTestBook%s plain\nTestBook%s race\n" $n $n $n $n; done | sort); [[ "$(sort "$1/ran")" == "$want" ]]' _ "$pp"
pp_commit report/go/internal/book/book.go 'package book\n\nfunc  F() {}\n'
PP_ARGS=--keep-going pp_check "pre-push run: unformatted code fails gofmt" failed_with '^report gofmt +FAIL'
pp_check "pre-push run: the steps after a failed one still run" every_once Book Rcmd
pp_commit report/go/internal/book/book.go 'package book\n\nfunc {\n'
pp_check "pre-push run: code gofmt cannot parse fails gofmt" failed_with '^report gofmt +FAIL'
pp_commit report/go/internal/book/book.go 'package book\n\n// changed\n'
pp_check "pre-push run: PRE_PUSH_CHANGED is refused outside --plan" failed_with 'only goes with --plan' PRE_PUSH_CHANGED=/dev/null
printf 'x\n' > "$pp/repo/uncommitted.txt"
pp_check "pre-push run: a checkout with uncommitted changes is refused" failed_with 'uncommitted changes'
rm -f "$pp/repo/uncommitted.txt"
printf '#!/bin/sh\n[ "$1" != list ] || exit 1\nexec "%s" "$@"\n' "$(command -v go)" > "$pp/go"
chmod +x "$pp/go"
pp_check "pre-push run: a failed package selection stops the check" failed_with 'race-packages.sh root failed' PATH="$pp:$PATH"
pp_check "pre-push run: ... before any test runs" test ! -s "$pp/ran"
pp_commit report/go/internal/book/book.go 'package book\n\n// changed\n'
pp_check "pre-push run: a caller's test queue is not used" pp_run GO_TEST_QUEUE=/usr/bin/true
pp_check "pre-push run: ... the tests still run" every_once Book Rcmd
# ASG_CHECK_BASE: a deal commit that passed, then a book commit.
pp_commit deal/go/internal/deal/deal.go 'package deal\n\n// changed\n'
passed=$(git -C "$pp/repo" rev-parse HEAD)
(cd "$pp/repo" && printf 'package book\n\n// changed again\n' > report/go/internal/book/book.go && git commit -qam second)
both() { grep -q '^TestDealA ' "$pp/ran" && grep -q '^TestBookA ' "$pp/ran"; }
pp_check "pre-push run: without ASG_CHECK_BASE a two-commit branch passes" pp_run
pp_check "pre-push run: ... and runs what both commits touch" both
pp_check "pre-push run: with ASG_CHECK_BASE it passes" pp_run ASG_CHECK_BASE="$passed"
pp_check "pre-push run: ... and runs only what changed since it" every_once Book Rcmd
pp_check "pre-push run: an ASG_CHECK_BASE that is no ancestor is refused" failed_with 'is not a commit HEAD descends from' ASG_CHECK_BASE=0000000
pp_commit $'report/go/internal/book/testdata-\xc3\xa9.json' '{}\n'
pp_check "pre-push run: a non-ASCII path still selects its package" pp_run
pp_check "pre-push run: ... and runs its tests" every_once Book Rcmd
pp_commit $'report/go/internal/book/two\nlines.json' '{}\n'
pp_check "pre-push run: a path holding a newline is refused" failed_with 'holds a newline'
# A fake selector logs the bytes each call reads, for the two cases below.
pp_base=$(git -C "$pp/repo" rev-parse origin/main)
(
  cd "$pp/repo" && git reset -q --hard origin/main &&
    printf '#!/usr/bin/env bash\nwc -c | tr -d " " >> "$RAN.selector"\n' > .github/scripts/race-packages.sh &&
    git commit -qam 'fake selector' && git update-ref refs/remotes/origin/main HEAD
) || { printf 'FAIL pre-push run: could not commit the fake selector\n'; fails=$((fails + 1)); }
# An empty diff hands the selectors nothing, not one blank line (evidencebook#1396).
pp_check "pre-push run: an empty diff passes" pp_run
pp_check "pre-push run: ... and the selectors read zero bytes" test "$(cat "$pp/ran.selector")" = $'0\n0\n0\n0'
# A scan that fails stops the check before any selection (evidencebook#1396).
# The fake fails only the scan: the conversion's tr still works.
pp_commit report/go/internal/book/book.go 'package book\n\n// changed\n'
mkdir -p "$pp/badtr"
printf '#!/bin/sh\n[ "$1" != -cd ] || exit 1\nexec "%s" "$@"\n' "$(command -v tr)" > "$pp/badtr/tr"
chmod +x "$pp/badtr/tr"
pp_status() { # want, env...: the check exits with that status
  local want=$1 st=0
  shift
  pp_run "$@" || st=$?
  [[ $st == "$want" ]]
}
pp_check "pre-push run: a failed newline scan stops the check" pp_status 2 PATH="$pp/badtr:$PATH"
pp_check "pre-push run: ... saying why" grep -q 'could not scan the changed paths' "$pp/out"
pp_check "pre-push run: ... before any test runs" test ! -s "$pp/ran"
pp_check "pre-push run: ... and before any selector" test ! -e "$pp/ran.selector"
git -C "$pp/repo" reset -q --hard "$pp_base" && git -C "$pp/repo" update-ref refs/remotes/origin/main "$pp_base"
# A TERM to the script stops the running step and what it started.
pp_commit report/go/internal/book/book.go 'package book\n\n// changed\n'
printf '#!/bin/sh\n[ "$1" != vet ] || { echo $$ > "%s/vet.pid"; exec sleep 60; }\nexec "%s" "$@"\n' "$pp" "$(command -v go)" > "$pp/go"
(cd "$pp/repo" && exec env -u ASG_CHECK_BASE PATH="$pp:$PATH" RAN="$pp/ran" bash scripts/pre-push.sh) > "$pp/out" 2>&1 &
script=$!
for ((i = 0; i < 300; i++)); do [[ -s "$pp/vet.pid" ]] && break; sleep 0.1; done
start=$SECONDS st=0
kill -TERM "$script"
wait "$script" || st=$?
pp_check "pre-push run: a TERM stops the run at once" test "$st" = 143 -a $((SECONDS - start)) -lt 20
pp_check "pre-push run: ... and the running step" bash -c '! kill -0 "$(cat "$1")" 2> /dev/null' _ "$pp/vet.pid"
# The Rust, Python and helper steps, on fakes that log their directory and
# arguments; $FAIL_TOOL names one that fails.
mkdir -p "$pp/tools"
cat > "$pp/tools/cargo" <<'FAKE'
#!/bin/sh
echo "cargo ${PWD##*/} $*" >> "$RAN"
[ "$FAIL_TOOL" != "cargo-$1" ]
FAKE
cat > "$pp/tools/uv" <<'FAKE'
#!/bin/sh
echo "uv ${PWD##*/} $1 $2" >> "$RAN"
case "$1" in
  venv)
    for last; do :; done
    mkdir -p "$last/bin"
    printf '#!/bin/sh\necho "pytest ${PWD##*/repo} $*" >> "$RAN"\n[ "$2" != cases ] || : > "$3"\n[ "$FAIL_TOOL" != pytest ]\n' > "$last/bin/python"
    chmod +x "$last/bin/python"
    ;;
  run) [ "$FAIL_TOOL" != helper ] ;;
esac
FAKE
# The selectors run the real go; only the checkpoint reader's program is faked.
cat > "$pp/tools/go" <<FAKE
#!/bin/sh
[ "\$1" = -C ] || exec "$(command -v go)" "\$@"
echo "go \${PWD##*/} \$*" >> "\$RAN"
[ "\$FAIL_TOOL" != "go-\$1" ]
FAKE
chmod +x "$pp/tools/cargo" "$pp/tools/uv" "$pp/tools/go"
(
  set -e
  cd "$pp/repo"
  git reset -q --hard origin/main
  mkdir -p rust/evidencebook/scripts deal/python python/evidencebook .github
  printf '#!/bin/sh\n' > rust/evidencebook/scripts/check-vocabulary.sh
  chmod +x rust/evidencebook/scripts/check-vocabulary.sh
  printf 'x\n' > rust/evidencebook/lib.rs
  printf 'x\n' > deal/python/x.py
  printf 'x\n' > python/evidencebook/x.py
  printf 'x\n' > .github/release.py
  git add rust deal python .github/release.py
  git commit -qm change
) || { printf 'FAIL pre-push run: could not commit the Rust and Python change\n'; fails=$((fails + 1)); }
pp_check "pre-push run: the Rust, Python and helper steps pass" pp_run PATH="$pp/tools:$PATH" FAIL_TOOL=
for want in 'cargo rust fmt --all -- --check' 'cargo rust test --locked --all-features -p evidencebook' \
  'pytest  -m pytest -q python/tests' 'pytest /deal/python -m pytest -q' 'go repo -C test/interop run ./checkpoint-parity' \
  'checkpoint_parity.py compare' 'uv repo run -q'; do
  pp_check "pre-push run: ran $want" grep -qF -- "$want" "$pp/ran"
done
for f in cargo-clippy:'rust clippy' pytest:'python tests' go--C:'checkpoint readers agree' helper:'.github helper tests'; do
  pp_check "pre-push run: a failed ${f#*:} step fails the check" failed_with "^${f#*:} +FAIL" PATH="$pp/tools:$PATH" FAIL_TOOL="${f%%:*}"
done
rm -rf "$pp"

# A go list error fails the planner instead of yielding an empty plan.
fake=$(mktemp -d)
trap 'rm -rf "$fake"' EXIT
real_go=$(command -v go)
cat > "$fake/go" <<FAKE
#!/usr/bin/env bash
case "\$FAIL_ON \$*" in
  "all list -f"*) echo "go: injected failure" >&2; exit 1 ;;
  "deps "*-test*) echo "go: injected failure" >&2; exit 1 ;;
esac
exec "$real_go" "\$@"
FAKE
chmod +x "$fake/go"
fails_closed() { # description, FAIL_ON value
  if printf 'report/go/internal/book/book.go\n' | PATH="$fake:$PATH" FAIL_ON=$2 bash "$here/race-packages.sh" report-go > /dev/null 2>&1; then
    printf 'FAIL %s: exited 0\n' "$1"
    fails=$((fails + 1))
  else printf 'ok   %s\n' "$1"; fi
}
fails_closed "race-packages: a failed package listing fails the script" all
fails_closed "race-packages: a failed dependency listing fails the script" deps

# report-failure.sh against a fake gh that logs its calls.
cat > "$fake/gh" <<'FAKE'
#!/usr/bin/env bash
echo "$*" >> "$MOCK_LOG"
case "$1 $2" in
  "label create") exit "${LABEL_CREATE_RC:-0}" ;;
  "label list") printf '%s' "${LABELS:-}" ;;
  "issue list")
    n=$(cat "$MOCK_LOG.lists" 2>/dev/null || echo 0)
    echo $((n + 1)) > "$MOCK_LOG.lists"
    if ((n == 0)); then printf '%s' "${FIRST_LIST:-}"; else printf '%s' "${SECOND_LIST:-}"; fi
    ;;
  "issue create") echo "https://github.com/o/r/issues/${CREATED:-41}" ;;
esac
FAKE
chmod +x "$fake/gh"
reports() { # description, wanted issue calls ("verb number", ;-separated), env...
  local what=$1 want=$2 got
  shift 2
  rm -f "$fake/log" "$fake/log.lists"
  if ! env PATH="$fake:$PATH" MOCK_LOG="$fake/log" GITHUB_REPOSITORY=o/r TITLE=T RUN=R REPORT_SETTLE_SECONDS=0 \
    "$@" bash "$here/report-failure.sh" > /dev/null 2>&1; then
    printf 'FAIL %s: exited nonzero\n' "$what"
    fails=$((fails + 1))
    return
  fi
  got=$(grep -E '^issue (comment|edit|close|create)' "$fake/log" | awk '{n = ""; for (i = 3; i <= NF; i++) if ($i ~ /^[0-9]+$/) { n = " " $i; break }; print $2 n}' | paste -sd ';' -)
  if [[ "$got" == "$want" ]]; then printf 'ok   %s\n' "$what"; else
    printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$what" "$want" "$got"
    fails=$((fails + 1))
  fi
}
reports "report: an open issue gets the run, then the label" "comment 7;edit 7" FIRST_LIST=7 LABELS=ci-red
reports "report: a label that cannot be created does not stop the report" "comment 7" FIRST_LIST=7 LABEL_CREATE_RC=1 LABELS=
reports "report: a newer duplicate leaves ours open" "create;edit 41" CREATED=41 SECOND_LIST=42 LABELS=ci-red
reports "report: an older duplicate takes our run and ours closes" \
  "create;edit 42;comment 41;edit 41;close 42" \
  CREATED=42 SECOND_LIST=$'41\n42' LABELS=ci-red

# skills-result.sh, the decision of skills.yml's `skills result` (evidencebook#1939), against a fake gh that
# answers the jobs API from a file: macos-bash3 cancelled with no runner and no step passes; everything else it
# cannot establish fails closed.
sr=$(mktemp -d)
mkdir "$sr/bin"
cat > "$sr/bin/gh" <<'FAKE'
#!/usr/bin/env bash
[[ "${SR_GH_RC:-0}" == 0 ]] || { echo "gh: HTTP 500" >&2; exit "$SR_GH_RC"; }
jq -c '.jobs[]' "$SR_JOBS"
FAKE
chmod +x "$sr/bin/gh"
sr_needs() { # macos result [other-job result]
  jq -nc --arg m "$1" --arg o "${2:-success}" '{changes: {result: "success"}, unit: {result: $o}, "macos-bash3": {result: $m}, "add-only": {result: "skipped"}}'
}
sr_jobs() { # name status conclusion runner_id(json) steps(json)
  jq -nc --arg n "$1" --arg s "$2" --arg c "$3" --argjson r "$4" --argjson st "$5" \
    '{jobs: [{name: $n, status: $s, conclusion: $c, runner_id: $r, runner_name: null, steps: $st}]}' > "$sr/jobs.json"
}
sr_expect() { # description, want exit (0 or 1), needs json, [env...]
  local what=$1 want=$2 needs=$3 rc=0
  shift 3
  env NEEDS_JSON="$needs" SR_JOBS="$sr/jobs.json" PATH="$sr/bin:$PATH" GH_REPO=o/r RUN_ID=1 RUN_ATTEMPT=1 "$@" \
    bash "$here/skills-result.sh" > "$sr/out" 2>&1 || rc=$?
  if [[ "$rc" == "$want" ]]; then printf 'ok   %s\n' "$what"; else
    printf 'FAIL %s: want exit %s, got %s\n' "$what" "$want" "$rc"; sed 's/^/  /' "$sr/out"
    fails=$((fails + 1))
  fi
}
sr_jobs macos-bash3 completed cancelled null '[]'
sr_expect "skills-result: every job passed or skipped" 0 "$(sr_needs success)"
sr_expect "skills-result: a cancelled macos-bash3 with no runner and no step passes" 0 "$(sr_needs cancelled)"
sr_expect "skills-result: the same with another job red fails" 1 "$(sr_needs cancelled failure)"
sr_expect "skills-result: another job cancelled fails" 1 "$(sr_needs success cancelled)"
sr_expect "skills-result: macos-bash3 failed fails" 1 "$(sr_needs failure)"
# the shape GitHub really gave (run 50068423062): needs says abandoned, the record has runner_id 0 and an empty runner_name
jq -nc '{jobs: [{name: "macos-bash3", status: "completed", conclusion: "cancelled", runner_id: 0, runner_name: "", steps: []}]}' > "$sr/jobs.json"
sr_expect "skills-result: an abandoned macos-bash3 with runner_id 0 passes" 0 "$(sr_needs abandoned)"
sr_expect "skills-result: abandoned with another job red fails" 1 "$(sr_needs abandoned failure)"
sr_expect "skills-result: another job abandoned fails" 1 "$(sr_needs success abandoned)"
jq -nc '{jobs: [{name: "macos-bash3", status: "completed", conclusion: "cancelled", runner_id: 0, runner_name: "GitHub Actions 7", steps: []}]}' > "$sr/jobs.json"
sr_expect "skills-result: abandoned with a runner name fails" 1 "$(sr_needs abandoned)"
jq -nc '{jobs: [{name: "macos-bash3", status: "completed", conclusion: "cancelled", runner_id: 0, steps: []}]}' > "$sr/jobs.json"
sr_expect "skills-result: a record with no runner_name field fails" 1 "$(sr_needs abandoned)"
sr_jobs macos-bash3 completed cancelled 7 '[]'
sr_expect "skills-result: cancelled with a runner assigned fails" 1 "$(sr_needs cancelled)"
sr_jobs macos-bash3 completed cancelled null '[{"name":"Set up job","status":"completed","conclusion":"success"}]'
sr_expect "skills-result: cancelled after a step ran fails" 1 "$(sr_needs cancelled)"
sr_jobs macos-bash3 completed failure null '[]'
sr_expect "skills-result: a record that is not cancelled fails" 1 "$(sr_needs cancelled)"
sr_jobs macos-bash3 queued null null '[]'
sr_expect "skills-result: a job still queued fails" 1 "$(sr_needs cancelled)"
jq -nc '{jobs: [{name: "macos-bash3", status: "completed", conclusion: "cancelled", steps: []}]}' > "$sr/jobs.json"
sr_expect "skills-result: a record with no runner_id field fails" 1 "$(sr_needs cancelled)"
jq -nc '{jobs: [{name: "macos-bash3", status: "completed", conclusion: "cancelled", runner_id: null}]}' > "$sr/jobs.json"
sr_expect "skills-result: a record with no steps field fails" 1 "$(sr_needs cancelled)"
jq -nc '{jobs: [{name: "other", status: "completed", conclusion: "cancelled", runner_id: null, steps: []}]}' > "$sr/jobs.json"
sr_expect "skills-result: no record for macos-bash3 fails" 1 "$(sr_needs cancelled)"
jq -nc '{jobs: [{name: "macos-bash3", status: "completed", conclusion: "cancelled", runner_id: null, steps: []}, {name: "macos-bash3", status: "completed", conclusion: "cancelled", runner_id: null, steps: []}]}' > "$sr/jobs.json"
sr_expect "skills-result: two records for macos-bash3 fail" 1 "$(sr_needs cancelled)"
sr_jobs macos-bash3 completed cancelled null '[]'
sr_expect "skills-result: a jobs API error fails" 1 "$(sr_needs cancelled)" SR_GH_RC=1
sr_expect "skills-result: needs that is not JSON fails" 1 "not json"
sr_expect "skills-result: changes not successful fails" 1 "$(sr_needs success | jq -c '.changes.result = "failure"')"
sr_expect "skills-result: a job entry that is not an object fails, with another job red too" 1 "$(sr_needs success | jq -c '.unit = 42 | .other = {result: "failure"}')"
sr_expect "skills-result: a job entry that is not an object fails" 1 "$(sr_needs success | jq -c '.unit = "str"')"
sr_expect "skills-result: a job with no result fails" 1 "$(sr_needs success | jq -c 'del(.unit.result)')"
rm -rf "$sr"
# The workflow wires it so: result keeps always(), a cancelled run never passes, and a red aggregate on main still
# reaches the reporter, which a cancelled run does not.
file="$here/../workflows/skills.yml"
job_of() { awk -v job="  $1:" '$0 == job {f=1; print; next} f && /^  [a-z0-9-]+:$/ {f=0} f' "$file"; }
wired() { # description, job, regex
  # not a pipe: grep -q stops at its match, and under pipefail the writer's broken pipe would fail the check
  if grep -qE -- "$3" <<<"$(job_of "$2")"; then printf 'ok   skills.yml: %s\n' "$1"; else
    printf 'FAIL skills.yml: %s\n' "$1"; fails=$((fails + 1))
  fi
}
wired "result runs always()" result '^    if: always\(\)$'
wired "result fails a cancelled run in its own step" result '^        if: cancelled\(\)$'
wired "result runs skills-result.sh, with the needs, only when not cancelled" result 'run: bash \.github/scripts/skills-result\.sh'
wired "result reads the jobs API and the checkout (actions: read, contents: read)" result '^      actions: read$'
wired "result checks out the scripts" result 'actions/checkout@'
wired "result passes the needs by name" result 'NEEDS_JSON: \$\{\{ toJSON\(needs\) \}\}'
wired "report-failure needs result" report-failure '^    needs: \[.*, result\]$'
wired "report-failure skips a cancelled run" report-failure '^    if: always\(\) && !cancelled\(\) && \(failure\(\) \|\| needs\.result\.result == .cancelled.\) && '
# The fresh-env scripts, which skills.yml runs, build their own venv from the same requirements file: each installs it
# through the helper with the venv's interpreter, never a bare venv pip.
for fe in fresh_env fresh_env_report fresh_env_outcomes fresh_env_obligations; do
  feq="$here/../../judge/tests/$fe.sh"
  if grep -qxF 'PIP_RETRY_PYTHON="$work/venv/bin/python" bash "$REPO/.github/scripts/pip-install-retry.sh" --quiet -r "$REPO/scripts/skills-requirements.txt"' "$feq" &&
    ! grep -qF 'bin/pip" install' "$feq"; then
    printf 'ok   %s.sh: installs skills-requirements.txt through pip-install-retry.sh with its venv interpreter\n' "$fe"
  else
    printf 'FAIL %s.sh: its skills-requirements.txt install bypasses pip-install-retry.sh or the venv interpreter\n' "$fe"; fails=$((fails + 1))
  fi
done
# The countersigner's capsule-anchor clone goes through the helper too, into its own venv.
if grep -qF 'PIP_RETRY_PYTHON="$RUNNER_TEMP/countersigner/bin/python" bash .github/scripts/pip-install-retry.sh' "$file" &&
  ! grep -qF '"$RUNNER_TEMP/countersigner/bin/python" -m pip install' "$file"; then
  printf 'ok   skills.yml: the countersigner installs capsule-anchor through pip-install-retry.sh with its venv interpreter\n'
else
  printf 'FAIL skills.yml: the countersigner install bypasses pip-install-retry.sh or its venv interpreter\n'; fails=$((fails + 1))
fi
# A change to the deal's page runs the two demos' end-to-end steps on the pull request (actionstate#3298): the job's own pattern.
deal_page_re=$(job_of changes | sed -n "s/^ *deal_page_re='\\(.*\\)'\$/\\1/p")
deal_page() { # want, paths...
  local want=$1 path got
  shift
  for path in "$@"; do
    got=false
    if [[ -n "$deal_page_re" ]] && grep -qE "$deal_page_re" <<<"$path"; then got=true; fi
    if [[ "$got" == "$want" ]]; then printf 'ok   skills.yml: deal_page is %s for %s\n' "$want" "$path"; else
      printf 'FAIL skills.yml: deal_page: want %s, got %s for %s\n' "$want" "$got" "$path"; fails=$((fails + 1))
    fi
  done
}
deal_page true deal/go/internal/deal/deal_v1_page.go deal/go/internal/deal/deal_report_judged_test.go deal/go/go.mod \
  examples/tau2-live/report.py examples/ard/tests/test_e2e.py examples/ard/tests/test_e2e_b.py examples/deal_page.py \
  .github/workflows/skills.yml \
  report/viewer/go/receipt/receipt.go report/viewer/ts/src/receipt.ts deal/go/internal/deal/deal_v1_agree.go \
  deal/go/internal/deal/deal_v1_agree_limit.go deal/go/internal/deal/deal_v1_events.go deal/go/internal/deal/deal.go \
  deal/go/internal/deal/deal_rules.go
deal_page false deal/go/internal/deal/deal_tick.go deal/go/go.sum deal/go/internal/pages/x.go examples/ard/pages.py report/go/go.mod README.md \
  report/viewer/ts/test/receipt.test.ts report/viewer/docs/design/receipt.md
# The job's own script, run as each event: its deal_page output, and the mapping that hands it to the other jobs.
wired "changes publishes deal_page" changes '^      deal_page: \$\{\{ steps\.changes\.outputs\.deal_page \}\}$'
dp=$(mktemp -d)
job_of changes | sed -n '/^        run: |$/,$p' | sed -n 's/^          //p' >"$dp/step.sh"
git init -q "$dp/repo" && mkdir -p "$dp/repo/.github/workflows" "$dp/repo/deal/go"
cp -R "$here" "$dp/repo/.github/scripts" && cp "$file" "$dp/repo/.github/workflows/skills.yml"
dp_commit() { git -C "$dp/repo" add . && git -C "$dp/repo" -c user.name=t -c user.email=t@example.org -c commit.gpgsign=false commit -q -m t; }
dp_commit
dp_expect() { # event, want, path the pull request changes
  local got
  if [[ -n "${3:-}" ]]; then mkdir -p "$dp/repo/$(dirname "$3")" && printf 'x\n' >>"$dp/repo/$3" && dp_commit; fi
  : >"$dp/out"
  got=$(cd "$dp/repo" && EVENT=$1 RUNNER_TEMP=$dp GITHUB_OUTPUT=$dp/out GITHUB_STEP_SUMMARY=/dev/null bash -e "$dp/step.sh" >/dev/null 2>&1 && grep '^deal_page=' "$dp/out")
  if [[ "$got" == "deal_page=$2" ]]; then printf 'ok   skills.yml: %s %s gives deal_page=%s\n' "$1" "${3:-}" "$2"; else
    printf 'FAIL skills.yml: %s %s: want deal_page=%s, got %s\n' "$1" "${3:-}" "$2" "$got"; fails=$((fails + 1))
  fi
}
dp_expect pull_request true deal/go/go.mod
dp_expect pull_request false deal/go/go.sum
for event in push schedule workflow_dispatch; do dp_expect "$event" true; done
rm -rf "$dp"
e2e_steps=$(job_of ard-demo | grep -c "^        if: matrix.witness == 'local' && needs.changes.outputs.deal_page == 'true'\$" || true)
tau2_steps=$(job_of tau2-live | grep -c "^        if: needs.changes.outputs.deal_page == 'true'\$" || true)
if ((e2e_steps == 3 && tau2_steps == 4)) && ! grep -q "event_name != 'pull_request'" <<<"$(job_of ard-demo; job_of tau2-live)"; then
  printf 'ok   skills.yml: the end-to-end steps of ard-demo and tau2-live follow deal_page\n'
else
  printf 'FAIL skills.yml: %s ard-demo and %s tau2-live steps follow deal_page, not 3 and 4\n' "$e2e_steps" "$tau2_steps"; fails=$((fails + 1))
fi
# Every install of scripts/skills-requirements.txt, which holds a git requirement, goes through the retry helper (evidencebook#2141).
# macos-bash3 installs a copy without capsule-engine, through the helper too.
if ! grep -qE 'pip install .*-r [^ ]*requirements\.txt' "$file" &&
  (($(grep -cE 'pip-install-retry.sh -r scripts/skills-requirements.txt' "$file") == 5)) &&
  (($(grep -cF 'pip-install-retry.sh -r "$RUNNER_TEMP/requirements.txt"' "$file") == 1)); then
  printf 'ok   skills.yml: every install of skills-requirements.txt goes through pip-install-retry.sh\n'
else
  printf 'FAIL skills.yml: an install of skills-requirements.txt bypasses pip-install-retry.sh\n'; fails=$((fails + 1))
fi
if grep -qF '".github/scripts/skills-result.sh"' "$file"; then printf 'ok   skills.yml: its push paths name skills-result.sh\n'; else
  printf 'FAIL skills.yml: its push paths do not name skills-result.sh\n'; fails=$((fails + 1))
fi

# helper-tests-changed.sh (evidencebook#2614): a company go.mod or company-packages.json alone runs the .github helper tests
helpers() { # description, want, paths...
  local what=$1 want=$2 got
  shift 2
  got=$(printf '%s\n' "$@" | bash "$here/helper-tests-changed.sh")
  if [[ "$got" == "$want" ]]; then printf 'ok   %s\n' "$what"; else
    printf 'FAIL %s: want %s, got %s\n' "$what" "$want" "$got"
    fails=$((fails + 1))
  fi
}
helpers "helpers: a company module's go.mod alone runs them" true deal/go/go.mod
helpers "helpers: a nested module's go.mod runs them" true report/viewer/go/go.mod
helpers "helpers: company-packages.json alone runs them" true .github/company-packages.json
helpers "helpers: the release workflow alone runs them" true .github/workflows/release.yml
helpers "helpers: the release build script alone runs them" true plugin/go/scripts/release-build.sh
helpers "helpers: the npm package manifest alone runs them" true report/viewer/ts/package.json
helpers "helpers: a helper's Python file runs them" true .github/release_plan.py
helpers "helpers: go.sum alone and Go sources do not" false deal/go/go.sum deal/go/agentact/agentact.go
helpers "helpers: a file named like go.mod does not" false deal/go/ago.mod
grep -q 'helper-tests-changed.sh' "$here/../workflows/ci.yml" && grep -q "outputs.helpers == 'true'" "$here/../workflows/ci.yml" \
  && printf 'ok   helpers: ci.yml gives the helper job the helpers trigger\n' || { printf 'FAIL helpers: ci.yml does not use helper-tests-changed.sh\n'; fails=$((fails + 1)); }

# paths-changed.sh
paths() { # description, want, workflow, paths...
  local what=$1 want=$2 wf=$3 got
  shift 3
  got=$(printf '%s\n' "$@" | bash "$here/paths-changed.sh" "$here/../workflows/$wf.yml")
  if [[ "$got" == "$want" ]]; then printf 'ok   %s\n' "$what"; else
    printf 'FAIL %s: want %s, got %s\n' "$what" "$want" "$got"
    fails=$((fails + 1))
  fi
}
paths "paths: an interop Go file reaches Rust CI" true rust test/interop/verify/main.go
paths "paths: the interop go.mod reaches Rust CI" true rust test/interop/go.mod
paths "paths: a deal Go file does not reach Rust CI" false rust deal/go/agentact/agentact.go
paths "paths: a shelf fixture reaches Rust CI" true rust testdata/shelf/after-continue.json
paths "paths: docs reach no module workflow" false rust docs/GUIDE.md
paths "paths: report/go reaches report" true report report/go/report.go
paths "paths: capsulectl/ does not reach report" false report plugin/go/go.mod
paths "paths: skills-result.sh reaches skills" true skills .github/scripts/skills-result.sh

# Every place that gets the core for a -modfile build names the package it builds: `go get <module>@REF` names a module with
# no package at its root, so go.sum gets nothing of what cmd/capsulectl imports and the build fails (capsule-evidence#1173).
for f in examples/ard/setup.sh examples/quickstart/install_capsulectl.sh scripts/build-core-main.sh scripts/skills-check.sh; do
  if grep -qv '/cmd/capsulectl@' < <(grep -E 'go get -modfile=' "$here/../../$f"); then
    printf 'FAIL %s: go get names the capsulectl module, not the cmd/capsulectl package\n' "$f"; fails=$((fails + 1))
  elif grep -q 'go get -modfile=' "$here/../../$f"; then printf 'ok   %s: go get names the package it builds\n' "$f"
  else printf 'FAIL %s: no go get -modfile to check\n' "$f"; fails=$((fails + 1)); fi
done

# The third-party verifier's preflight asks for the go line of the modules it builds, not any 1.27.
gate=$(sed -n '/^go_new_enough() {/,/^}/p' "$here/../../test/cleanroom/run.sh")
got=$(for v in 1.26.9 1.27 1.27.4 1.27rc1 1.27.5 1.27.10 1.28rc1 2.0; do bash -c "$gate"$'\n''go_new_enough "$1"' _ "$v" && printf '%s ' "$v"; done)
if [[ "$got" == "1.27.5 1.27.10 1.28rc1 2.0 " ]]; then printf 'ok   cleanroom: the preflight needs Go 1.27.5 or newer\n'; else
  printf 'FAIL cleanroom: the preflight accepts: %s\n' "$got"; fails=$((fails + 1)); fi

# And none asks go for `@main`: the module proxy caches what a branch names, so main is read with git ls-remote (actionstate#3068).
for f in examples/ard/setup.sh examples/quickstart/install_capsulectl.sh scripts/build-core-main.sh scripts/skills-check.sh; do
  if grep -E '^[^#]*go get -modfile=.*capsulectl@main' "$here/../../$f" >/dev/null; then
    printf 'FAIL %s: go get asks the module proxy for main\n' "$f"; fails=$((fails + 1))
  else printf 'ok   %s: go get is given a commit\n' "$f"; fi
done

# build-core-main.sh run with a stand-in git and go: go is asked for the commit git ls-remote gave, and another one builds nothing.
core_run() {  # core_run <commit go says it took>: prints "<exit> <what go get asked for> <built|not-built>"
  local d rc=0
  d=$(mktemp -d)
  printf '#!/bin/sh\nprintf "%%s\\trefs/heads/main\\n" %040d\n' 1 >"$d/git"
  printf '#!/bin/sh\ncase "$1" in env) echo corp.example ;; get) echo "$GONOPROXY $GONOSUMDB" >"%s/direct"; echo "${3##*@}" >"%s/asked" ;; list) echo v0.0.0 ;; mod) echo "{\\"Origin\\":{\\"Hash\\":\\"%s\\"}}" ;; build) : >"%s/built" ;; esac\n' "$d" "$d" "$1" "$d" >"$d/go"
  chmod +x "$d/git" "$d/go"
  PATH="$d:$PATH" bash "$here/../../scripts/build-core-main.sh" "$d/out" >/dev/null 2>&1 || rc=$?
  [[ -z "${2:-}" ]] || cp "$d/direct" "$2"
  printf '%s %s %s\n' "$rc" "$(cat "$d/asked" 2>/dev/null)" "$([[ -e "$d/built" ]] && echo built || echo not-built)"
  rm -rf "${d:?}"
}
head=$(printf '%040d' 1)
got=$(core_run "$head")
if [[ "$got" == "0 $head built" ]]; then printf 'ok   build-core-main: go is asked for the commit main is at\n'; else
  printf 'FAIL build-core-main: main at %s gave: %s\n' "$head" "$got"; fails=$((fails + 1)); fi
# our own repository skips the module proxy and the checksum database, and what go already skips is kept (actionstate#3874)
kept=$(mktemp)
core_run "$head" "$kept" >/dev/null
own=github.com/action-state-group/capsule-evidence
if [[ "$(cat "$kept")" == "$own,corp.example $own,corp.example" ]]; then printf 'ok   build-core-main: our own repository is fetched directly\n'; else
  printf 'FAIL build-core-main: go get ran with GONOPROXY and GONOSUMDB: %s\n' "$(cat "$kept")"; fails=$((fails + 1)); fi
rm -f "$kept"
got=$(core_run "$(printf '%040d' 2)")
if [[ "$got" == "1 $head not-built" ]]; then printf 'ok   build-core-main: another commit than main builds nothing\n'; else
  printf 'FAIL build-core-main: another commit gave: %s\n' "$got"; fails=$((fails + 1)); fi

# Every capsulectl build of skills.yml follows capsule-evidence's main through scripts/build-core-main.sh, which resolves it first
# (go get, the selected version, the download, its 40-hex check; evidencebook#2002), and none builds capsulectl from capsule-cli.
resolved=$(awk '
  /bash scripts\/build-core-main\.sh "\$RUNNER_TEMP\/bin\/capsulectl"/ { ok++ }
  /\.\/cmd\/capsulectl\)/ { print "a capsulectl build of the capsule-cli cmd at line " NR; bad++ }
  END { printf "%d/%d\n", ok, ok - bad }' "$here/../workflows/skills.yml")
# every `| tee` of a core build has pipefail on, or a failed resolve would only show later (the default run shell is bash -e)
if [[ $(grep -c 'set -o pipefail' "$here/../workflows/skills.yml") -lt 6 ]]; then resolved="a core build step lacks set -o pipefail"; fi
if ! grep -q 'go get -modfile="\$work/ctl.mod" "\$ce/cmd/capsulectl@\$want"' "$here/../../scripts/build-core-main.sh" \
  || ! grep -q 'Origin.Hash' "$here/../../scripts/build-core-main.sh"; then resolved="build-core-main.sh does not resolve main"; fi
# The core built from main carries a version that is no release's: main can sit on a release tag, whose core warns about, and
# refuses to install, the plugins built from this tree.
for f in build-core-main.sh skills-check.sh; do
  grep -q 'cli\.CLIVersion=main-' "$here/../../scripts/$f" || resolved="$f builds capsulectl under the module's version"
done
# The step's lines all sit inside its run block: a line at the wrong indent breaks the whole workflow file.
if command -v ruby >/dev/null 2>&1; then
  if ruby -ryaml -e 'YAML.safe_load(File.read(ARGV[0]))' "$here/../workflows/skills.yml" 2>/dev/null; then
    printf 'ok   skills.yml: it parses as YAML\n'
  else printf 'FAIL skills.yml: it does not parse as YAML\n'; fails=$((fails + 1)); fi
fi
if [[ "$resolved" == "6/6" ]]; then printf 'ok   skills.yml: each of the 6 capsulectl builds resolves capsule-evidence main first\n'; else
  printf 'FAIL skills.yml: capsulectl builds that resolve capsule-evidence main first: %s (want 6/6)\n' "$resolved"; fails=$((fails + 1))
fi
paths "paths: engine/ reaches report (evidencebook#1295)" true report engine/go/go.mod
paths "paths: vectors/ reaches report (evidencebook#1295)" true report vectors/engine/README.md
paths "paths: packs/ reaches report (it reads packs/*/compiled)" true report packs/admission-baseline/compiled/contract.json
paths "paths: docs/ still reaches no report job" false report docs/skills/README.md
paths "paths: a capsulectl fixture tree reaches capsulectl" true capsulectl testdata/live16-ask/a.json
paths "paths: the root module does not reach capsulectl" false capsulectl book.go
paths "paths: the shared test queue reaches capsulectl" true capsulectl .github/scripts/go-test-queue.sh
paths "paths: deal/go reaches capsulectl (evidencebook#1293)" true capsulectl deal/go/go.mod
paths "paths: report/go reaches capsulectl (evidencebook#1293)" true capsulectl report/go/internal/book/book.go
paths "paths: the shared plugin helpers reach capsulectl" true capsulectl internal/plugin/packfile/packfile.go
paths "paths: the deal skill reaches capsulectl" true capsulectl skills/deal/SKILL.md
paths "paths: a root deal-v1 vector reaches capsulectl (deal/go reads it)" true capsulectl testdata/deal-v1/pair-names/vectors.json
paths "paths: deal/rust does not reach capsulectl" false capsulectl deal/rust/src/lib.rs
paths "paths: the shared plugin helpers reach report" true report internal/plugin/currency/currency.go
paths "paths: deal/go does not reach report" false report deal/go/go.mod
paths "paths: deal/rust reaches rust" true rust deal/rust/src/lib.rs
paths "paths: the moved dealprofile reaches rust" true rust deal/go/dealprofile/testdata/parity-vectors.json
paths "paths: the moved rowstatus reaches rust" true rust deal/go/rowstatus/rowstatus.go
for f in release-set.pin release-set-pins.json release-set/schema.json scripts/release_set_drift.py scripts/check-release-set.sh; do
  paths "paths: $f reaches capsulectl's release dry run" true capsulectl "$f"
done
if printf 'a\n' | bash "$here/paths-changed.sh" "$here/../workflows/ci.yml" > /dev/null 2>&1; then
  printf 'FAIL paths: a workflow without a one-line push paths list exited 0\n'
  fails=$((fails + 1))
else printf 'ok   paths: a workflow without a one-line push paths list fails\n'; fi

# The listing step of each gated workflow, run as written over real commits
# (evidencebook#1393): git quotes a non-ASCII path unless asked for -z, and a
# quoted path matches no job selector. A one-path case isolates a selector; the
# two-path case checks the conversion keeps every record.
lp=$(mktemp -d)
trap 'rm -rf "$fake" "$lp"' EXIT
mkdir -p "$lp/repo" "$lp/tmp"
(cd "$here/../.." && git ls-files -z | tar --null -T - -cf -) | tar -xf - -C "$lp/repo"
(cd "$lp/repo" && git init -q && git config gc.auto 0 && git config maintenance.auto false &&  # as for $pp above
  git ls-files -z --others | xargs -0 git add -- &&
  git -c user.name=t -c user.email=t@t commit -qm base && git tag base)
step() { # workflow, step id: the step's run block
  awk -v id="$2" '$0 == "        id: " id {f=1} f && /^        run: \|$/ {r=1; next}
    r && /^          / {print substr($0, 11); next} r && /^$/ {print; next} r {exit}' "$here/../workflows/$1.yml"
}
listing() { # description, workflow, step id, want exit, text in the outputs (or in the log of a failure), changed paths...
  local what=$1 wf=$2 id=$3 want=$4 line=$5 change st=0
  shift 5
  (cd "$lp/repo" && git checkout -q -B t base &&
    for change; do mkdir -p "$(dirname "./$change")" && echo "${APPEND:-x}" >> "./$change" && git add -- "./$change" || exit 1; done &&
    git -c user.name=t -c user.email=t@t commit -q --allow-empty -m change)
  step "$wf" "$id" > "$lp/step.sh"
  : > "$lp/output"
  # -buildvcs=false: a selector needs no VCS stamp, and a failed `git status`
  # behind it (exit 128, seen intermittently on macOS, evidencebook#1436) would
  # fail the case with a stamping error that says nothing about the selector.
  (cd "$lp/repo" && GOFLAGS="${GOFLAGS:+$GOFLAGS }-buildvcs=false" EVENT=pull_request RUNNER_TEMP="$lp/tmp" GITHUB_OUTPUT="$lp/output" GITHUB_STEP_SUMMARY="$lp/summary" \
    bash -e "$lp/step.sh") > "$lp/log" 2>&1 || st=$?
  if [[ -s "$lp/step.sh" ]] && ((st == want)) &&
    if ((want)); then grep -qF -- "$line" "$lp/log"; else grep -qF -- "$line" "$lp/output"; fi; then
    printf 'ok   %s\n' "$what"
  else
    printf 'FAIL %s: exit %d, want %d and %s\n%s\n' "$what" "$st" "$want" "$line" "$(cat "$lp/output"; tail -5 "$lp/log")"
    fails=$((fails + 1))
  fi
}
for name in 'é.json' 'é"q.json' 'é\b.json'; do
  listing "listing: ci root jobs for $name" ci changes 0 root=true "docs/$name"
  listing "listing: ci skips root jobs for capsulectl/$name" ci changes 0 root=false "plugin/go/$name"
  listing "listing: ci Goose loop for $name" ci changes 0 goose=true "python/examples/goose/$name"
  listing "listing: capsulectl runs for $name" capsulectl plan 0 run=true "deal/go/internal/deal/testdata/$name"
  listing "listing: capsulectl skips docs/$name" capsulectl plan 0 run=false "docs/$name"
  listing "listing: rust runs for $name" rust changes 0 run=true "testdata/shelf/$name"
  listing "listing: rust skips docs/$name" rust changes 0 run=false "docs/$name"
  listing "listing: report runs for $name" report changes 0 run=true "report/go/testdata/$name"
  listing "listing: report skips docs/$name" report changes 0 run=false "docs/$name"
done
# A `git status` that fails (exit 128) does not fail a listing case (evidencebook#1436).
mkdir -p "$lp/fakegit"
printf '#!/usr/bin/env bash\n[[ "$1" == status ]] && { echo "fatal: injected" >&2; exit 128; }\nexec %q "$@"\n' "$(command -v git)" > "$lp/fakegit/git"
chmod +x "$lp/fakegit/git"
PATH="$lp/fakegit:$PATH" listing "listing: ci Goose loop with a failing git status" ci changes 0 goose=true "python/examples/goose/a.json"
listing "listing: ci Goose loop for the card's wording" ci changes 0 goose=true deal/go/internal/deal/assets/wording/capsulectl-deal-en.json
listing "listing: ci Goose loop for the card's code" ci changes 0 goose=true deal/go/internal/deal/deal_card.go
listing "listing: ci Goose loop for the card's rules" ci changes 0 goose=true deal/go/internal/deal/deal_rules.go
listing "listing: ci Goose loop for the check itself" ci changes 0 goose=true deal/go/internal/deal/deal.go
listing "listing: ci no Goose loop for a deal golden" ci changes 0 goose=false deal/go/internal/deal/testdata/card-golden/a.txt
listing "listing: ci skips root jobs for design notes" ci changes 0 root=false docs/design.md docs/design/é.md plugin/go/a.go
listing "listing: ci root jobs for a document a test reads" ci changes 0 root=true docs/design.md docs/THIRD-PARTY-VERIFIER.md
listing "listing: ci root jobs for a non-Markdown file beside the design notes" ci changes 0 root=true docs/design/a.json
listing "listing: ci races the package of a non-ASCII path" ci changes 0 ./verify "test/interop/verify/testdata/é.json"
# The aac-vectors job (evidencebook#1295) also runs for the folders whose Result producers it checks, which `root` skips.
listing "listing: ci runs the AAC Result vectors for a report change" ci changes 0 aac=true report/go/report.go
listing "listing: ci runs the AAC Result vectors for an engine change" ci changes 0 aac=true engine/go/go.mod
listing "listing: ci runs the AAC Result vectors for a capsulectl book change" ci changes 0 aac=true report/go/internal/book/book.go
listing "listing: ci runs the AAC Result vectors for a capsulectl deal change" ci changes 0 aac=true deal/go/internal/deal/deal.go
listing "listing: ci runs the AAC Result vectors for the check itself" ci changes 0 aac=true scripts/check_aac_result_vectors.py
listing "listing: ci skips the AAC Result vectors for the design notes" ci changes 0 aac=false docs/design.md
listing "listing: ci skips the AAC Result vectors for another capsulectl file" ci changes 0 aac=false plugin/go/internal/check/check.go
listing "listing: capsulectl plans for a non-ASCII deal fixture" capsulectl plan 0 run=true "deal/go/internal/deal/testdata/é.json"
if sed -n 's/^matrix=//p' "$lp/output" | jq -e 'any(.[]; .pass == "race" and (.pkgs | split(" ") | index("./cmd")))' > /dev/null; then
  printf 'ok   listing: capsulectl races cmd for a non-ASCII deal fixture\n'
else
  printf 'FAIL listing: capsulectl races cmd for a non-ASCII deal fixture\n%s\n' "$(cat "$lp/output")"
  fails=$((fails + 1))
fi
# ci.yml's private chat link scan, run as written: it passes on no match and
# fails on a link and on a git grep error.
awk '$0 == "      - name: No private chat links in tracked files" {f=1; next} f && /^        run: \|$/ {r=1; next}
  r && /^          / {print substr($0, 11); next} r {exit}' "$here/../workflows/ci.yml" > "$lp/scan.sh"
scan() { # description, want (pass or fail), directory
  local got=pass
  (cd "$3" && GIT_CEILING_DIRECTORIES="$lp" bash -e "$lp/scan.sh") > "$lp/log" 2>&1 || got=fail
  if [[ -s "$lp/scan.sh" && "$got" == "$2" ]]; then printf 'ok   %s\n' "$1"; else
    printf 'FAIL %s: want %s, got %s\n%s\n' "$1" "$2" "$got" "$(tail -5 "$lp/log")"
    fails=$((fails + 1))
  fi
}
(cd "$lp/repo" && git checkout -q -B t base)
scan "chat link scan: a clean tree passes" pass "$lp/repo"
(cd "$lp/repo" && printf 'see buzz:/%s\n' /x > link.md && git add link.md)
scan "chat link scan: a link fails" fail "$lp/repo"
if grep -qF -- 'see buzz' "$lp/log"; then
  printf 'FAIL chat link scan: the log prints the link\n'
  fails=$((fails + 1))
else printf 'ok   chat link scan: the log does not print the link\n'; fi
(cd "$lp/repo" && git rm -qf link.md)
scan "chat link scan: a git grep error fails" fail "$lp/tmp"
# ci.yml's Goose test step, run as written with a stand-in python: either of its
# two processes failing fails it.
awk '$0 == "      - name: Test the reference, run it, and have Go and the loop\047s checker check what it wrote" {f=1; next}
  f && /^        run: \|$/ {r=1; next} r && /^          / {print substr($0, 11); next} r {exit}' "$here/../workflows/ci.yml" > "$lp/goose.sh"
mkdir -p "$lp/py"
printf '#!/usr/bin/env bash\ncase "$*" in *--ignore=*) exit "$REST" ;; *) exit "$MAILBOX" ;; esac\n' > "$lp/py/python"
chmod +x "$lp/py/python"
goose() { # description, want (pass or fail), mailbox exit, rest exit
  local got=pass
  PATH="$lp/py:$PATH" MAILBOX=$3 REST=$4 RUNNER_TEMP="$lp/tmp" bash -e "$lp/goose.sh" > "$lp/log" 2>&1 || got=fail
  if [[ -s "$lp/goose.sh" && "$got" == "$2" ]]; then printf 'ok   %s\n' "$1"; else
    printf 'FAIL %s: want %s, got %s\n%s\n' "$1" "$2" "$got" "$(tail -5 "$lp/log")"
    fails=$((fails + 1))
  fi
}
goose "goose step: both processes pass" pass 0 0
goose "goose step: the mailbox tests failing fails it" fail 1 0
goose "goose step: the other tests failing fails it" fail 0 1
# capsulectl.yml's plan step for internal/deal's race shards (evidencebook#1404):
# scripts/pre-push.sh no longer races the package, so a change that touches it
# must yield all eight, each over it alone, with it still in the plain shards.
deal_shards() { # description, want (0 or 8 race jobs over internal/deal), changed paths...
  local what=$1 want=$2
  shift 2
  listing "$what: plans" capsulectl plan 0 run=true "$@"
  if sed -n 's/^matrix=//p' "$lp/output" | jq -e --argjson n "$want" '
      def deal: .pkgs | split(" ") | index("./internal/deal");
      ([.[] | select(.module == "deal/go" and .pass == "race" and deal)] as $d
        | ($d | length) == $n
        and ($d | all(.pkgs == "./internal/deal"))
        and ($d | map(.shard)) == [range(1; $n + 1) | "\(.)/\($n)"])
      and ([.[] | select(.module == "deal/go" and .pass == "plain")] | length == 3 and all(.pkgs == "./..." or (deal != null)))' > /dev/null; then
    printf 'ok   %s\n' "$what"
  else
    printf 'FAIL %s\n%s\n' "$what" "$(cat "$lp/output")"
    fails=$((fails + 1))
  fi
}
deal_shards "plan: a deal change races it in eight shards" 8 deal/go/internal/deal/deal.go
deal_shards "plan: a deal fixture races it too" 8 deal/go/internal/deal/testdata/x.json
deal_shards "plan: a change that only reaches it does not" 0 deal/go/internal/placeappend/placeappend.go
deal_shards "plan: a book change does not" 0 report/go/internal/book/report.go
for f in .github/workflows/capsulectl.yml .github/scripts/go-test-queue.sh .github/scripts/race-packages.sh \
  .github/scripts/paths-changed.sh plugin/go/scripts/test.sh; do
  # A comment, not a command: the step runs the scripts it changes.
  APPEND='# x' deal_shards "plan: $f alone races it" 8 "$f"
done
# A dependency pin bump alone (evidencebook#1614): go.mod and go.sum race it too,
# each edited so the file still parses; a nested testdata go.mod does not; the
# root go.mod is not a capsulectl input, so the path gate skips the run.
APPEND='// x' deal_shards "plan: deal/go/go.mod alone races it" 8 deal/go/go.mod
APPEND=' ' deal_shards "plan: deal/go/go.sum alone races it" 8 deal/go/go.sum
deal_shards "plan: a nested go.mod does not" 0 report/go/internal/book/testdata/go.mod
APPEND='// x' deal_shards "plan: another launcher module's go.mod does not" 0 plugin/go/go.mod
APPEND='// x' listing "plan: the root go.mod is not a capsulectl input" capsulectl plan 0 run=false go.mod
# A selector that fails fails the plan, never drops the shards. The fake fails
# only the call that selects what the change touches.
(cd "$lp/repo" && git checkout -q -B t base &&
  printf '#!/usr/bin/env bash\n[[ -z "${RACE_PACKAGES_TOUCHED:-}" ]] || { echo "touched selector failed" >&2; exit 3; }\n' > .github/scripts/race-packages.sh &&
  git -c user.name=t -c user.email=t@t commit -qam 'failing selector' && git tag -f broken > /dev/null && git tag -f good base > /dev/null && git tag -f base broken > /dev/null)
listing "plan: a failing touched selector fails the plan" capsulectl plan 3 'touched selector failed' deal/go/internal/deal/deal.go
(cd "$lp/repo" && git tag -f base good > /dev/null)

# Two paths, each deciding its own output: the conversion keeps every record.
for want in goose=true ./verify; do
  listing "listing: ci reads both of two paths ($want)" ci changes 0 "$want" "python/examples/goose/é.json" "test/interop/verify/testdata/é.json"
done
listing "listing: ci selects no root job for an empty change" ci changes 0 root=false
for w in "ci changes" "capsulectl plan" "rust changes" "report changes"; do
  read -r wf id <<< "$w"
  listing "listing: $wf fails on a newline in a path" "$wf" "$id" 1 "holds a newline" $'docs/a\nb'
done
rm -rf "$lp"

# Every job of a gated workflow is in its aggregate's and its reporter's needs,
# so a job added later is neither ungated nor unreported on main. The reporter also needs the aggregate,
# which can pass its own time limit.
for wf in ci capsulectl rust report engine; do
  file="$here/../workflows/$wf.yml"
  jobs=$(awk '/^jobs:/{j=1; next} j && /^  [a-z0-9-]+:$/{sub(/:$/,""); sub(/^  /,""); print}' "$file" |
    grep -vxE 'result|report-failure' | sort)
  for agg in result report-failure; do
    needs=$(awk -v job="  $agg:" '$0 == job {f=1; next} f && /^  [a-z0-9-]+:$/ {f=0} f && /^    needs:/ {print; exit}' "$file" |
      sed -E 's/^    needs: \[(.*)\]$/\1/' | tr -d ' ' | tr ',' '\n' | sort)
    expected=$jobs
    [[ $agg == report-failure ]] && expected=$(printf '%s\nresult\n' "$jobs" | sort)
    if [[ "$needs" == "$expected" ]]; then printf 'ok   %s.yml: %s needs every job\n' "$wf" "$agg"; else
      printf 'FAIL %s.yml: %s needs differ from the jobs:\n%s\n' "$wf" "$agg" "$(diff <(echo "$expected") <(echo "$needs"))"
      fails=$((fails + 1))
    fi
  done
done

# skills.yml is gated the same way, with one exception on purpose: obligations-report-part is not in `result`'s
# needs, because obligations-report (always(), needs it) is the one job that turns red for a failed or skipped part
# (evidencebook#1290, skills.yml: obligations-report). Every other job is in `result`'s needs, and a job that
# is neither fails here, so a job added later is not left ungated.
file="$here/../workflows/skills.yml"
jobs=$(awk '/^jobs:/{j=1; next} j && /^  [a-z0-9-]+:$/{sub(/:$/,""); sub(/^  /,""); print}' "$file" |
  grep -vxE 'result|report-failure|obligations-report-part' | sort)
needs=$(awk '$0 == "  result:" {f=1; next} f && /^  [a-z0-9-]+:$/ {f=0} f && /^    needs:/ {print; exit}' "$file" |
  sed -E 's/^    needs: \[(.*)\]$/\1/' | tr -d ' ' | tr ',' '\n' | sort)
if [[ "$needs" == "$jobs" ]]; then printf 'ok   skills.yml: result needs every job but obligations-report-part\n'; else
  printf 'FAIL skills.yml: result needs differ from the jobs:\n%s\n' "$(diff <(echo "$jobs") <(echo "$needs"))"
  fails=$((fails + 1))
fi
# obligations-report's own header: its needs line and an active job-level `if:` holding always() (not a comment).
obligations_stands_in() {
  awk '$0 == "  obligations-report:" {f=1; next} f && /^  [a-z0-9-]+:$/ {f=0}
    f && /^    needs: \[changes, obligations-report-part\]$/ {n=1}
    f && /^    if: .*always\(\)/ {a=1}
    END {exit !(n && a)}' "$1"
}
if obligations_stands_in "$file"; then
  printf 'ok   skills.yml: obligations-report needs obligations-report-part and runs always()\n'
else
  printf 'FAIL skills.yml: obligations-report must need obligations-report-part and run always() (it stands in for the part in result)\n'
  fails=$((fails + 1))
fi
mut=$(mktemp)
sed 's/^    if: \${{ always() && needs.changes.outputs.run/    if: ${{ needs.changes.outputs.run/' "$file" > "$mut"
if obligations_stands_in "$mut"; then
  printf 'FAIL skills.yml: dropping always() from obligations-report was not noticed (the comment above it still says always())\n'
  fails=$((fails + 1))
else
  printf 'ok   skills.yml: obligations-report without an active always() fails the check\n'
fi
rm -f "$mut"

# Every Python test beside the helpers in .github runs on pull_request: an
# active run step (not a YAML comment) of a workflow triggered by pull_request
# (never pull_request_target, which holds secrets) names it as a file or a
# unittest module (evidencebook#1192). pr_workflow prints the first such
# workflow in a directory.
pr_workflow() { # test name (no .py), workflows directory
  local wf
  for wf in "$2"/*.yml; do
    grep -qE '^  pull_request:' "$wf" || continue
    if grep -qE "^ *(- )?run: (.*[ /])?$1(\.py)?( |\$)" "$wf"; then basename "$wf"; return; fi
  done
}
for t in "$here"/../test_*.py; do
  name=$(basename "$t" .py)
  found=$(pr_workflow "$name" "$here/../workflows")
  if [[ -n "$found" ]]; then printf 'ok   %s.py runs on pull_request in %s\n' "$name" "$found"; else
    printf 'FAIL %s.py runs in no pull_request workflow\n' "$name"
    fails=$((fails + 1))
  fi
done
prw=$(mktemp -d)
printf 'on:\n  pull_request:\njobs:\n  t:\n    steps:\n      # - run: python -m pytest -q .github/test_x.py\n      - run: python -m pytest -q .github/test_xy.py\n' > "$prw/a.yml"
printf 'on:\n  pull_request_target:\njobs:\n  t:\n    steps:\n      - run: python -m pytest -q .github/test_x.py\n' > "$prw/b.yml"
if [[ -z "$(pr_workflow test_x "$prw")" ]]; then
  printf 'ok   pr_workflow: a commented-out step, a longer name and pull_request_target do not count\n'
else printf 'FAIL pr_workflow: counted a commented-out step, a longer name or pull_request_target\n'; fails=$((fails + 1)); fi
printf 'on:\n  pull_request:\njobs:\n  t:\n    steps:\n      - name: t\n        run: python -m pytest -q .github/test_x.py\n' > "$prw/c.yml"
if [[ "$(pr_workflow test_x "$prw")" == c.yml ]]; then printf 'ok   pr_workflow: an active pull_request run step counts\n'
else printf 'FAIL pr_workflow: missed an active pull_request run step\n'; fails=$((fails + 1)); fi
rm -rf "$prw"

# plugin/go/scripts/test.sh's queued mode (CAPSULE_TEST_JOBS, evidencebook#1038),
# which runs .github/scripts/go-test-queue.sh (evidencebook#1079), on a fixture
# module that holds its own copy of test.sh: two packages share
# a test name, one has an Example, one has no tests, and FAIL_TEST names a
# test that fails. Every test must run exactly once, in its package's directory.
# test.sh sits two folders below the repository root, as in plugin/go/scripts
qroot=$(mktemp -d)
qmod="$qroot/plugin/go"
mkdir -p "$qmod/scripts" "$qmod/a" "$qmod/b" "$qmod/c"
cp "$here/../../plugin/go/scripts/test.sh" "$qmod/scripts/test.sh"
printf 'module example.com/q\n\ngo 1.21\n' > "$qmod/go.mod"
qtest() { # package, test names...
  local pkg=$1 name
  shift
  printf 'package %s\n\nimport (\n\t"fmt"\n\t"os"\n\t"path/filepath"\n\t"testing"\n)\n\n' "$pkg"
  printf 'func record(t *testing.T) {\n\twd, _ := os.Getwd()\n\tf, err := os.OpenFile(os.Getenv("RECORD"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)\n'
  printf '\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tdefer f.Close()\n\tfmt.Fprintf(f, "%%s %%s\\n", filepath.Base(wd), t.Name())\n'
  printf '\tif os.Getenv("FAIL_TEST") == filepath.Base(wd)+"."+t.Name() {\n\t\tt.Fatal("asked to fail")\n\t}\n}\n\n'
  for name in "$@"; do printf 'func %s(t *testing.T) { record(t) }\n' "$name"; done
}
qtest a TestShared TestA1 TestA2 TestA3 TestA4 TestA5 > "$qmod/a/a_test.go"
qtest b TestShared TestB1 TestB2 > "$qmod/b/b_test.go"
printf 'package b\n\nimport "fmt"\n\nfunc ExampleHello() {\n\tfmt.Println("hello")\n\t// Output: hello\n}\n' > "$qmod/b/example_test.go"
printf 'package a\n' > "$qmod/a/a.go"
printf 'package b\n\nfunc Hello() {}\n' > "$qmod/b/b.go"
printf 'package c\n\nfunc C() {}\n' > "$qmod/c/c.go"
mkdir -p "$qmod/cmdx"
printf 'package main\n\nfunc main() {}\n' > "$qmod/cmdx/main.go"
want_q=$(printf '%s\n' "a TestA1" "a TestA2" "a TestA3" "a TestA4" "a TestA5" "a TestShared" "b TestB1" "b TestB2" "b TestShared" | sort)
queued_run() { # description, want exit (0|1), record file, env...
  local what=$1 want=$2 rec=$3 st=0
  shift 3
  (cd "$qmod" && env RECORD="$rec" CAPSULE_TEST_MODULE=plugin/go CAPSULE_TEST_PASS=plain GO_TEST_QUEUE="$here/go-test-queue.sh" "$@" bash scripts/test.sh > "$rec.out" 2>&1) || st=1
  if ((st != want)); then
    printf 'FAIL %s: exit %d, want %d\n%s\n' "$what" "$st" "$want" "$(tail -20 "$rec.out")"
    fails=$((fails + 1))
    return 1
  fi
}
rec="$qmod/rec1"
if queued_run "queued: every test once" 0 "$rec" CAPSULE_TEST_JOBS=3; then
  if [[ "$(sort "$rec")" == "$want_q" ]] && grep -q '10 of 10 tests reported a result' "$rec.out"; then
    printf 'ok   queued: every test and example runs once, in its package directory\n'
  else
    printf 'FAIL queued: tests run:\n%s\n' "$(diff <(echo "$want_q") <(sort "$rec"))"
    fails=$((fails + 1))
  fi
fi
rec="$qmod/rec2"
if queued_run "queued: one failing test fails the pass" 1 "$rec" CAPSULE_TEST_JOBS=2 FAIL_TEST=b.TestShared; then
  if grep -q -- '--- FAIL: TestShared' "$rec.out" && grep -q 'asked to fail' "$rec.out" && [[ "$(sort "$rec")" == "$want_q" ]]; then
    printf 'ok   queued: a failing test fails the pass, prints its output, and every other test still runs\n'
  else
    printf 'FAIL queued: the failure is not reported, or tests were skipped\n%s\n' "$(tail -20 "$rec.out")"
    fails=$((fails + 1))
  fi
fi
# Every batch process is given the same folder to share the programs its tests build (actionstate#2699).
{
  printf 'package a\n\nimport (\n\t"fmt"\n\t"os"\n\t"testing"\n)\n\nfunc sharedBin(t *testing.T) {\n'
  printf '\tif st, err := os.Stat(os.Getenv("CAPSULE_TEST_BIN_CACHE")); err != nil || !st.IsDir() {\n\t\tt.Fatal("no shared folder for built programs")\n\t}\n'
  printf '\tf, err := os.OpenFile(os.Getenv("BINREC"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tdefer f.Close()\n'
  printf '\tfmt.Fprintf(f, "%%d %%s\\n", os.Getpid(), os.Getenv("CAPSULE_TEST_BIN_CACHE"))\n}\n'
  printf '\nfunc TestSharedBin%s(t *testing.T) { sharedBin(t) }\n' 1 2 3 4
} > "$qmod/a/bin_test.go"
if queued_run "queued: the batch processes share a folder for built programs" 0 "$qmod/rec-bin" CAPSULE_TEST_JOBS=2 CAPSULE_TEST_PKGS=./a BINREC="$qmod/rec-binfolders"; then
  if (($(cut -d' ' -f1 "$qmod/rec-binfolders" | sort -u | wc -l) > 1)) && (($(cut -d' ' -f2- "$qmod/rec-binfolders" | sort -u | wc -l) == 1)); then
    printf 'ok   queued: the batch processes share a folder for built programs\n'
  else
    printf 'FAIL queued: the batch processes do not share one folder:\n%s\n' "$(cat "$qmod/rec-binfolders")"
    fails=$((fails + 1))
  fi
fi
rm "$qmod/a/bin_test.go"
rec="$qmod/rec3"
for shard in 1/2 2/2; do
  queued_run "queued: shard $shard" 0 "$rec" CAPSULE_TEST_JOBS=2 CAPSULE_TEST_SHARD=$shard || true
done
if [[ "$(sort "$rec")" == "$want_q" ]]; then printf 'ok   queued: two shards together run every test once\n'; else
  printf 'FAIL queued: shards ran:\n%s\n' "$(diff <(echo "$want_q") <(sort "$rec"))"
  fails=$((fails + 1))
fi
# The slow list's tests are dealt first, to the shards 1..n and back, and every test still runs once
# (actionstate#4505). An added unlisted test moves no listed one; a list that cannot be read fails the pass.
printf '# comment\n\nTestA1\nTestA2\nTestGone\nTestA3\nTestA4\n' > "$qmod/rec-slow.txt"
slow_run() { # record suffix, shard, extra env...
  local sfx=$1 shard=$2
  shift 2
  queued_run "queued: slow list $sfx, shard $shard" 0 "$qmod/rec-slow$sfx$shard" CAPSULE_TEST_JOBS=2 \
    CAPSULE_TEST_SHARD=$shard/2 CAPSULE_TEST_SLOW="$qmod/rec-slow.txt" "$@" || true
}
dealt() { grep -xE 'a TestA[1-4]' "$qmod/rec-slow$1" | sort | paste -sd ' ' -; }
slow_run a 1
slow_run a 2
# TestGone takes no place: TestA1 and TestA4 go to shard 1, TestA2 and TestA3 to shard 2.
if [[ "$(cat "$qmod/rec-slowa1" "$qmod/rec-slowa2" | sort)" == "$want_q" && "$(dealt a1)" == "a TestA1 a TestA4" &&
  "$(dealt a2)" == "a TestA2 a TestA3" ]]; then
  printf 'ok   queued: the slow tests are dealt 1..n and back, and every test runs once\n'
else
  printf 'FAIL queued: slow list, shards ran:\n%s\n---\n%s\n' "$(cat "$qmod/rec-slowa1")" "$(cat "$qmod/rec-slowa2")"
  fails=$((fails + 1))
fi
printf 'package a\n\nimport "testing"\n\nfunc TestA0(t *testing.T) {}\n' > "$qmod/a/added_test.go"
slow_run b 1
slow_run b 2
rm "$qmod/a/added_test.go"
if [[ "$(dealt b1)" == "$(dealt a1)" && "$(dealt b2)" == "$(dealt a2)" ]]; then
  printf 'ok   queued: an added test moves no slow one\n'
else
  printf 'FAIL queued: an added test moved a slow one: %s / %s\n' "$(dealt b1)" "$(dealt b2)"
  fails=$((fails + 1))
fi
# The ordinary tests start after the slots the listed ones took, so one listed test leaves no shard empty.
printf 'TestA1\n' > "$qmod/rec-slow.txt"
slow_run d 1
slow_run d 2
if grep -qx 'a TestA1' "$qmod/rec-slowd1" && grep -qx 'a TestA3' "$qmod/rec-slowd2"; then
  printf 'ok   queued: the other tests are dealt from the slot after the slow ones\n'
else
  printf 'FAIL queued: one slow test, shards ran:\n%s\n---\n%s\n' "$(cat "$qmod/rec-slowd1")" "$(cat "$qmod/rec-slowd2")"
  fails=$((fails + 1))
fi
chmod 000 "$qmod/rec-slow.txt"
# Root reads it whatever its mode.
if [[ ! -r "$qmod/rec-slow.txt" ]]; then
  queued_run "queued: an unreadable slow list fails the pass" 1 "$qmod/rec-slowc" CAPSULE_TEST_JOBS=2 \
    CAPSULE_TEST_SHARD=1/2 CAPSULE_TEST_SLOW="$qmod/rec-slow.txt" && printf 'ok   queued: an unreadable slow list fails the pass\n'
fi
chmod 644 "$qmod/rec-slow.txt"
before=$(cd "$qmod" && find . -path ./rec\* -prune -o -print | sort)
queued_run "queued: a lone command package" 0 "$qmod/rec5" CAPSULE_TEST_JOBS=1 CAPSULE_TEST_PKGS=./cmdx || true
if [[ "$(cd "$qmod" && find . -path ./rec\* -prune -o -print | sort)" == "$before" ]]; then
  printf 'ok   queued: building a lone command package leaves no binary in the module\n'
else
  printf 'FAIL queued: the run left files in the module: %s\n' "$(diff <(echo "$before") <(cd "$qmod" && find . -path ./rec\* -prune -o -print | sort) | grep '^>')"
  fails=$((fails + 1))
fi
# A go whose test-package listing fails: the pass fails rather than running nothing.
qgo=$(mktemp -d)
real_go_q=$(command -v go)
cat > "$qgo/go" <<FAKE
#!/usr/bin/env bash
[[ "\$1 \$2" == "list -f" && "\$3" == *TestGoFiles* ]] && { echo "go: injected failure" >&2; exit 1; }
exec "$real_go_q" "\$@"
FAKE
chmod +x "$qgo/go"
if queued_run "queued: a failed package listing fails the pass" 1 "$qmod/rec6" CAPSULE_TEST_JOBS=2 PATH="$qgo:$PATH"; then
  printf 'ok   queued: a failed package listing fails the pass\n'
fi
rm -rf "$qgo"
# The race pass leaves only SQLite's translated C code uninstrumented: a race
# planted in the module's own code still fails it, queued and as one go test run.
cat > "$qmod/a/race_test.go" <<'GO'
package a

import "testing"

func TestPlantedRace(t *testing.T) {
	n := 0
	done := make(chan bool)
	go func() { n++; done <- true }()
	n++
	<-done
	_ = n
}
GO
for jobs in 2 ""; do
  if queued_run "race pass with CAPSULE_TEST_JOBS=${jobs:-unset}" 1 "$qmod/rec-race" CAPSULE_TEST_PASS=race CAPSULE_TEST_JOBS="$jobs" \
    CAPSULE_TEST_PKGS=./a; then
    if grep -q 'WARNING: DATA RACE' "$qmod/rec-race.out"; then
      printf 'ok   race pass (CAPSULE_TEST_JOBS=%s): a race in the module'"'"'s own code is reported\n' "${jobs:-unset}"
    else
      printf 'FAIL race pass (CAPSULE_TEST_JOBS=%s): failed without a DATA RACE report\n' "${jobs:-unset}"
      fails=$((fails + 1))
    fi
  fi
done
rm "$qmod/a/race_test.go"
# The same race in stand-ins for the SQLite packages: the driver
# (modernc.org/sqlite, which uses sync.Map) is instrumented, so it is reported;
# the translated C code (modernc.org/sqlite/lib, modernc.org/libc) is not.
# An uninstrumented driver makes the detector report races that are not there
# (capsule-evidence#1534).
cp "$qmod/go.mod" "$qroot/go.mod.kept"
mkdir -p "$qmod/sq" "$qmod/modernc/sqlite/lib" "$qmod/modernc/libc"
for m in sqlite libc; do
  printf 'module modernc.org/%s\n\ngo 1.21\n' "$m" > "$qmod/modernc/$m/go.mod"
  printf '\nrequire modernc.org/%s v1.0.0\n\nreplace modernc.org/%s => ./modernc/%s\n' "$m" "$m" "$m" >> "$qmod/go.mod"
done
for p in sqlite sqlite/lib libc; do
  printf 'package %s\n\nfunc Race() int {\n\tn := 0\n\tdone := make(chan bool)\n\tgo func() { n++; done <- true }()\n\tn++\n\t<-done\n\treturn n\n}\n' \
    "${p##*/}" > "$qmod/modernc/$p/race.go"
done
for c in "sqlite 1" "sqlite/lib 0" "libc 0"; do
  p=${c% *} want_race=${c#* }
  printf 'package sq\n\nimport (\n\t"testing"\n\n\tdep "modernc.org/%s"\n)\n\nfunc TestDep(t *testing.T) { dep.Race() }\n' "$p" > "$qmod/sq/sq_test.go"
  if queued_run "race pass: modernc.org/$p" "$want_race" "$qmod/rec-dep" CAPSULE_TEST_PASS=race CAPSULE_TEST_JOBS=1 CAPSULE_TEST_PKGS=./sq; then
    if (($(grep -c 'WARNING: DATA RACE' "$qmod/rec-dep.out") == want_race)) && grep -q '1 of 1 tests reported a result' "$qmod/rec-dep.out"; then
      printf 'ok   race pass: a race in modernc.org/%s is %s\n' "$p" "$( ((want_race)) && echo reported || echo 'left out')"
    else
      printf 'FAIL race pass: modernc.org/%s, want %s race reports\n%s\n' "$p" "$want_race" "$(tail -20 "$qmod/rec-dep.out")"
      fails=$((fails + 1))
    fi
  fi
done
rm -r "$qmod/sq" "$qmod/modernc"
mv "$qroot/go.mod.kept" "$qmod/go.mod"
qtmp=$(mktemp -d)
printf 'package c\n\nfunc C() { undefined() }\n' > "$qmod/c/c.go"
if queued_run "queued: a package without tests still builds" 1 "$qmod/rec4" CAPSULE_TEST_JOBS=2 TMPDIR="$qtmp"; then
  printf 'ok   queued: a package without tests that does not build fails the pass\n'
fi
if [[ -z "$(find "$qtmp" -mindepth 1 -maxdepth 1)" ]]; then printf 'ok   queued: a failed build leaves no temporary files\n'; else
  printf 'FAIL queued: a failed build left %s\n' "$(find "$qtmp" -mindepth 1 -maxdepth 1 | head -3 | tr '\n' ' ')"
  fails=$((fails + 1))
fi
rm -rf "$qtmp"
printf 'package c\n\nfunc C() {}\n' > "$qmod/c/c.go"

# go-test-queue.sh as the root module's Race tests job calls it (plain -race,
# a 10-minute timeout per batch; evidencebook#1079), on the same fixture.
qrun() { # description, want exit (0|1), record file, env..., then -- queue arguments
  local what=$1 want=$2 rec=$3 st=0 envs=()
  shift 3
  while [[ "$1" != -- ]]; do envs+=("$1"); shift; done
  shift
  (cd "$qmod" && env RECORD="$rec" ${envs[@]+"${envs[@]}"} bash "$here/go-test-queue.sh" "$@" > "$rec.out" 2>&1) || st=1
  if ((st != want)); then
    printf 'FAIL %s: exit %d, want %d\n%s\n' "$what" "$st" "$want" "$(tail -20 "$rec.out")"
    fails=$((fails + 1))
    return 1
  fi
}
rec="$qmod/rec-q1"
if qrun "queue: every test once" 0 "$rec" -- --label race --timeout 10m --flag -race --jobs 3 -- ./...; then
  if [[ "$(sort "$rec")" == "$want_q" ]] && grep -q '10 of 10 tests reported a result' "$rec.out" &&
    grep -q 'build and listing included' "$rec.out"; then
    printf 'ok   queue: every test runs once under -race, and the time printed includes the build\n'
  else
    printf 'FAIL queue: tests run:\n%s\n' "$(diff <(echo "$want_q") <(sort "$rec"))"
    fails=$((fails + 1))
  fi
fi
# A package's TestMain runs in every batch process (each batch is a fresh
# process), and once more for the binary's -test.list listing.
cat > "$qmod/a/main_test.go" <<'GO'
package a

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	f, err := os.OpenFile(os.Getenv("RECORD")+".main", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		_, _ = f.WriteString("main\n")
		_ = f.Close()
	}
	os.Exit(m.Run())
}
GO
rec="$qmod/rec-q2"
if qrun "queue: TestMain per batch" 0 "$rec" -- --jobs 2 --batches 2 -- ./a; then
  batches=$(sed -n 's/.* tests in \([0-9]*\) batches.*/\1/p' "$rec.out")
  if [[ -n "$batches" ]] && (($(wc -l < "$rec.main") == batches + 1)) && ((batches > 1)); then
    printf 'ok   queue: TestMain runs once in each of the %s batches and once for the listing\n' "$batches"
  else
    printf 'FAIL queue: TestMain ran %s times over %s batches\n' "$(wc -l < "$rec.main" 2>/dev/null)" "${batches:-?}"
    fails=$((fails + 1))
  fi
fi
rm "$qmod/a/main_test.go"
# A test that outlives the timeout fails the pass, and its batch's output says why.
printf 'package a\n\nimport (\n\t"testing"\n\t"time"\n)\n\nfunc TestHangs(t *testing.T) { time.Sleep(time.Minute) }\n' > "$qmod/a/hang_test.go"
rec="$qmod/rec-q3"
if qrun "queue: a test past the timeout fails the pass" 1 "$rec" -- --timeout 2s --jobs 2 -- ./a; then
  if grep -q 'panic: test timed out after 2s' "$rec.out" && grep -q 'TestHangs' "$rec.out"; then
    printf 'ok   queue: a test past the timeout fails the pass and prints its batch\n'
  else
    printf 'FAIL queue: the timeout is not reported\n%s\n' "$(tail -20 "$rec.out")"
    fails=$((fails + 1))
  fi
fi
rm "$qmod/a/hang_test.go"
# A batch over --budget seconds gets a warning naming it; one under it, none.
printf 'package a\n\nimport (\n\t"testing"\n\t"time"\n)\n\nfunc TestSlow(t *testing.T) { time.Sleep(2 * time.Second) }\n' > "$qmod/a/slow_test.go"
rec="$qmod/rec-q6"
if qrun "queue: a batch over the budget" 0 "$rec" -- --budget 1 --jobs 1 --batches 1 -- ./a; then
  if grep -q '^::warning::batch-0-0 (.*) took [0-9]*s, over the 1s budget$' "$rec.out"; then
    printf 'ok   queue: a batch over the budget is warned about\n'
  else
    printf 'FAIL queue: no budget warning\n%s\n' "$(tail -20 "$rec.out")"
    fails=$((fails + 1))
  fi
fi
rec="$qmod/rec-q7"
if qrun "queue: a batch under the budget" 0 "$rec" -- --budget 600 --jobs 1 --batches 1 -- ./a; then
  if grep -q '::warning::' "$rec.out"; then
    printf 'FAIL queue: a batch under the budget was warned about\n'
    fails=$((fails + 1))
  else printf 'ok   queue: a batch under the budget is not warned about\n'; fi
fi
rm "$qmod/a/slow_test.go"
# Under GitHub Actions a one-package pass lists every result, subtests by their
# full name; with several packages it lists none, as a name would not say whose
# it is (evidencebook#1404).
printf 'package a\n\nimport "testing"\n\nfunc TestSub(t *testing.T) { t.Run("case", func(t *testing.T) { t.Skip("x") }) }\n' > "$qmod/a/sub_test.go"
rec="$qmod/rec-q8"
if qrun "queue: results of one package" 0 "$rec" GITHUB_ACTIONS=true -- --jobs 2 -- ./a; then
  if grep -qx 'SKIP: TestSub/case' "$rec.out" && grep -qx 'PASS: TestSub' "$rec.out"; then
    printf 'ok   queue: a one-package pass lists each result, a skipped subtest too\n'
  else
    printf 'FAIL queue: results not listed\n%s\n' "$(tail -20 "$rec.out")"
    fails=$((fails + 1))
  fi
fi
rm "$qmod/a/sub_test.go"
rec="$qmod/rec-q9"
if qrun "queue: results of two packages" 0 "$rec" GITHUB_ACTIONS=true -- --jobs 2 -- ./a ./b; then
  if grep -qE 'every result|^PASS: Test' "$rec.out"; then
    printf 'FAIL queue: a two-package pass listed results\n'
    fails=$((fails + 1))
  else printf 'ok   queue: a two-package pass lists no result\n'; fi
fi
# A shard's names file that is missing or empty fails the pass instead of
# selecting nothing.
if qrun "queue: a missing names file" 1 "$qmod/rec-q9" -- --names "$qmod/no-such-names" --jobs 2 -- ./a; then
  printf 'ok   queue: a names file that is missing fails the pass\n'
fi
: > "$qmod/empty-names"
if qrun "queue: an empty names file" 1 "$qmod/rec-q10" -- --names "$qmod/empty-names" --jobs 2 -- ./a; then
  printf 'ok   queue: a names file that is empty fails the pass\n'
fi
printf 'TestA1\nTestNotThere\n' > "$qmod/some-names"
rec="$qmod/rec-q11"
if qrun "queue: a names file" 0 "$rec" -- --names "$qmod/some-names" --jobs 2 -- ./...; then
  if [[ "$(sort "$rec")" == "a TestA1" ]]; then printf 'ok   queue: a names file selects only its tests\n'; else
    printf 'FAIL queue: a names file ran:\n%s\n' "$(sort "$rec")"
    fails=$((fails + 1))
  fi
fi
if qrun "queue: a bad budget" 1 "$qmod/rec-q8" -- --budget 5m -- ./a; then printf 'ok   queue: a budget that is not seconds is an error\n'; fi
if qrun "queue: no package" 1 "$qmod/rec-q4" -- --jobs 2 --; then printf 'ok   queue: no package named is an error\n'; fi
if qrun "queue: a bad job count" 1 "$qmod/rec-q5" -- --jobs 0 -- ./a; then printf 'ok   queue: a job count of 0 is an error\n'; fi
rm -rf "$qroot"

# scripts/ci-local.sh (evidencebook#1038) against a fake act, in a fixture
# repository with its own origin: two synthetic workflows, one with a
# pull_request paths list, a Linux-only step and a windows job.
cl=$(mktemp -d)
mkdir -p "$cl/bin"
git init -q --bare "$cl/origin.git"
git clone -q "$cl/origin.git" "$cl/repo" 2> /dev/null
mkdir -p "$cl/repo/.github/workflows" "$cl/repo/scripts" "$cl/repo/docs"
cp "$here/../../scripts/ci-local.sh" "$cl/repo/scripts/"
cp -R "$here/../act" "$cl/repo/.github/act"
cp "$here/../leak_lint.py" "$here/../leak_lint_allowlist.txt" "$cl/repo/.github/"
cat > "$cl/repo/.github/workflows/always.yml" <<'WF'
on:
  pull_request:
  push:
jobs:
  build:
    runs-on: ubuntu-latest
    strategy:
      max-parallel: ${{ github.event_name == 'pull_request' && 16 || 4 }}
      matrix: {n: [1]}
    steps:
      - name: Everywhere
        run: true
      - uses: actions/setup-go@0000000000000000000000000000000000000000
      - name: Linux only
        if: env.ACT != 'true'
        run: true
  win:
    runs-on: windows-latest
    steps:
      - run: true
WF
cat > "$cl/repo/.github/workflows/leak-lint.yml" <<'WF'
on:
  pull_request:
jobs:
  leak-lint:
    runs-on: ubuntu-latest
    steps:
      - run: exit 1
WF
cat > "$cl/repo/.github/workflows/docs.yml" <<'WF'
on:
  pull_request:
    paths:
      - "docs/**"
jobs:
  docs:
    runs-on: ubuntu-latest
    steps:
      - run: true
WF
cat > "$cl/repo/.github/workflows/flow.yml" <<'WF'
on:
  pull_request:
    paths: ['docs/**', "nowhere/**", 'odd/a,b.md']
jobs:
  flow:
    runs-on: ubuntu-latest
    steps:
      - run: true
WF
# A remote action (evidencebook#1061), served from a local repository through
# EB_ACT_ACTION_URL: ci-local fetches it into EB_CI_CACHE before act starts.
mkdir -p "$cl/actions/example/act"
(cd "$cl/actions/example/act" && git init -q &&
  printf 'name: act\nruns:\n  using: node20\n  main: index.js\n' > action.yml && echo 'console.log(1)' > index.js &&
  git add action.yml index.js && git -c user.name=t -c user.email=t@t commit -qm one)
act_sha=$(git -C "$cl/actions/example/act" rev-parse HEAD)
printf '      - uses: example/act@%s\n' "$act_sha" >> "$cl/repo/.github/workflows/always.yml"
# A second commit: a composite action that uses a remote action itself.
(cd "$cl/actions/example/act" &&
  printf 'name: act\nruns:\n  using: composite\n  steps:\n    - uses: other/thing@%s\n' "$act_sha" > action.yml &&
  git add action.yml && git -c user.name=t -c user.email=t@t commit -qm composite)
composite_sha=$(git -C "$cl/actions/example/act" rev-parse HEAD)
printf 'leak me\n' > "$cl/repo/docs/a.md"
printf 'readme\n' > "$cl/repo/README.md"
(cd "$cl/repo" && git add .github scripts docs README.md && git -c user.name=t -c user.email=t@t commit -qm base &&
  git push -q origin HEAD:main 2> /dev/null && git fetch -q origin)
# The fake act logs whether it saw LEAK_LINT_TERMS, the workflows it was given
# and the checkout's workflow files, then reports each given workflow's job.
cat > "$cl/bin/act" <<'FAKE'
#!/usr/bin/env bash
dir=""
locals=""
while (($#)); do
  [[ "$1" == -W ]] && dir=$2
  [[ "$1" == --local-repository ]] && locals+="$2 "
  shift
done
{
  echo "locals=$locals"
  echo "branch=$(git symbolic-ref --short HEAD 2> /dev/null)"
  echo "max-parallel=$(grep -h 'max-parallel:' "$dir"/always.yml | sed 's/^ *//')"
  echo "xdg=${XDG_CACHE_HOME:-unset}"
  echo "terms=${LEAK_LINT_TERMS:+seen}"
  echo "given=$(cd "$dir" && ls | sort | paste -sd ' ' -)"
  echo "checkout=$(ls .github/workflows | sort | paste -sd ' ' -)"
} >> "$ACT_LOG"
[[ -z "${FAKE_ACT_PIDFILE:-}" ]] || echo $$ > "$FAKE_ACT_PIDFILE"
[[ -z "${FAKE_ACT_SLEEP:-}" ]] || sleep "$FAKE_ACT_SLEEP"
for f in "$dir"/*.yml; do
  if [[ -n "${FAKE_ACT_FAIL:-}" ]]; then echo "[${f##*/}/build]   ❌  Failure - Main step"; echo "[${f##*/}/build] 🏁  Job failed"; exit 1; fi
  echo "[${f##*/}/build]   ✅  Success - Main step [1m2.5s]"
  echo "[${f##*/}/build]   ✅  Success - Post step [500ms]"
  echo "[${f##*/}/build] 🏁  Job succeeded"
done
FAKE
chmod +x "$cl/bin/act"
cl_run() { # description, want exit, changed file on the branch, env...
  local what=$1 want=$2 change=$3 st=0
  shift 3
  (cd "$cl/repo" && git checkout -q -B t origin/main && mkdir -p "$(dirname "$change")" && echo x >> "$change" && git add "$change" &&
    git -c user.name=t -c user.email=t@t commit -qm change)
  : > "$cl/act.log"
  (cd "$cl/repo" && env PATH="$cl/bin:$PATH" ACT_LOG="$cl/act.log" EB_CI_CACHE="$cl/cache" EB_ACT_ACTION_URL="file://$cl/actions" \
    "$@" bash scripts/ci-local.sh) > "$cl/out" 2>&1 || st=$?
  if ((st != want)); then
    printf 'FAIL %s: exit %d, want %d\n%s\n' "$what" "$st" "$want" "$(tail -15 "$cl/out")"
    fails=$((fails + 1))
    return 1
  fi
}
check() { # description, command...
  local what=$1
  shift
  if "$@"; then printf 'ok   %s\n' "$what"; else
    printf 'FAIL %s\n%s\n' "$what" "$(tail -15 "$cl/out")"
    fails=$((fails + 1))
  fi
}
standins_from_clone() {
  local l
  l=$(grep '^locals=' "$cl/act.log")
  [[ "$l" == *"actions/setup-go@0000000000000000000000000000000000000000="*"/.github/act/setup-go "* && "$l" != *"=$cl/repo/"* ]]
}
if cl_run "ci-local: a change outside docs/" 0 README.md CI_LOCAL_JOBS=3 LEAK_LINT_TERMS='{"x":["never-present-term"]}'; then
  check "ci-local: a paths-filtered workflow does not run for a change outside its paths" grep -qx 'given=always.yml' "$cl/act.log"
  check "ci-local: the leak-lint term list never reaches act" grep -qx 'terms=' "$cl/act.log"
  check "ci-local: the checkout act runs in keeps every workflow file" grep -qx 'checkout=always.yml docs.yml flow.yml leak-lint.yml' "$cl/act.log"
  check "ci-local: the summary names the Linux-only step" grep -q 'step always.yml/build: Linux only' "$cl/out"
  check "ci-local: the summary names the job on another runner" grep -q 'runner always.yml/win (windows-latest)' "$cl/out"
  check "ci-local: the base revision's scanner ran with the given terms" grep -qx 'leak-lint: ok' "$cl/out"
  check "ci-local: the summary gives each job's time, the sum of its steps" grep -qE '^ok +63s  always\.yml/build$' "$cl/out"
  check "ci-local: the stand-ins come from the merged tree, not the checkout" standins_from_clone
  check "ci-local: act runs on a branch, so the checkout it copies keeps a refs/ directory" grep -qx 'branch=ci-local' "$cl/act.log"
  check "ci-local: a max-parallel expression (act runs it as 1) becomes the local job bound" grep -qx 'max-parallel=max-parallel: 3' "$cl/act.log"
  check "ci-local: act keeps its per-job copies in the run's own directory" grep -qE '^xdg=/.+/xdg$' "$cl/act.log"
  check "ci-local: a remote action reaches act as a directory fetched before it starts" \
    grep -qF "example/act@$act_sha=$cl/cache/actions/example/act@$act_sha " "$cl/act.log"
  check "ci-local: the fetched directory holds the action at that sha" test -f "$cl/cache/actions/example/act@$act_sha/index.js"
fi
# A non-ASCII path reaches a paths list unquoted (evidencebook#1393).
for name in 'é.md' 'é"q.md' 'é\b.md'; do
  if cl_run "ci-local: docs/$name" 0 "docs/$name"; then
    check "ci-local: docs/$name triggers the docs paths lists" grep -qx 'given=always.yml docs.yml flow.yml' "$cl/act.log"
  fi
  if cl_run "ci-local: $name outside docs/" 0 "$name"; then
    check "ci-local: $name triggers no docs paths list" grep -qx 'given=always.yml' "$cl/act.log"
  fi
done
if cl_run "ci-local: a newline in a changed path" 2 $'docs/a\nb'; then
  check "ci-local: the newline is named" grep -q 'holds a newline' "$cl/out"
fi
# A signal stops ci-local at once, with act, which runs under timeout in a
# process group of its own (evidencebook#1198).
(cd "$cl/repo" && git checkout -q -B t origin/main && echo x >> README.md && git add README.md &&
  git -c user.name=t -c user.email=t@t commit -qm change)
rm -f "$cl/act.pid"
set -m
(cd "$cl/repo" && exec env PATH="$cl/bin:$PATH" ACT_LOG="$cl/act.log" EB_CI_CACHE="$cl/cache" EB_ACT_ACTION_URL="file://$cl/actions" \
  FAKE_ACT_SLEEP=60 FAKE_ACT_PIDFILE="$cl/act.pid" bash scripts/ci-local.sh) > "$cl/out" 2>&1 &
cl_pid=$!
set +m
# Its own process group, so a stop of this script has to reach it too.
trap 'kill -TERM -- "-$cl_pid" 2> /dev/null; wait "$cl_pid" 2> /dev/null; exit 143' INT TERM
for _ in $(seq 300); do [[ -s "$cl/act.pid" ]] && break; sleep 0.1; done
act_bin=$(cat "$cl/act.pid" 2> /dev/null || true)
t0=$SECONDS st=0
kill -TERM "$cl_pid"
wait "$cl_pid" || st=$?
took=$((SECONDS - t0))
trap - INT TERM
if [[ -z "$act_bin" ]]; then
  printf 'FAIL ci-local: act never started\n'
  fails=$((fails + 1))
elif ((st == 0 || took > 15)) || kill -0 "$act_bin" 2> /dev/null; then
  printf 'FAIL ci-local: a stopped ci-local (exit %s after %ss) left act (%s) running\n' "$st" "$took" "$act_bin"
  kill "$act_bin" 2> /dev/null
  fails=$((fails + 1))
else printf 'ok   ci-local: a signal stops it at once, act with it\n'; fi
# A cached action needs no fetch: the next run works with no source at all.
cl_run "ci-local: a second run uses the cached action" 0 README.md EB_ACT_ACTION_URL="file://$cl/nowhere" &&
  check "ci-local: the cached action reaches act" grep -qF "example/act@$act_sha=" "$cl/act.log"
# Workflows whose action act would fetch itself, into its shared cache, stop
# the run before act starts.
cl_refused() { # description, message, a workflow step (YAML at step indent), [a local composite's steps]
  local what=$1 msg=$2 step=$3 composite=${4:-} st=0
  (cd "$cl/repo" && git checkout -q -B t origin/main &&
    printf 'on:\n  pull_request:\njobs:\n  r:\n    runs-on: ubuntu-latest\n    steps:\n      %s\n' "$step" > .github/workflows/remote.yml &&
    git add .github/workflows/remote.yml &&
    if [[ -n "$composite" ]]; then
      mkdir -p .github/actions/loc &&
        printf 'name: loc\nruns:\n  using: composite\n  steps:\n    %s\n' "$composite" > .github/actions/loc/action.yml &&
        git add .github/actions/loc/action.yml
    fi &&
    git -c user.name=t -c user.email=t@t commit -qm remote)
  : > "$cl/act.log"
  (cd "$cl/repo" && env PATH="$cl/bin:$PATH" ACT_LOG="$cl/act.log" EB_CI_CACHE="$cl/cache" EB_ACT_ACTION_URL="file://$cl/actions" \
    bash scripts/ci-local.sh) > "$cl/out" 2>&1 || st=$?
  if ((st == 2)) && grep -q "$msg" "$cl/out" && ! [[ -s "$cl/act.log" ]]; then printf 'ok   %s\n' "$what"; else
    printf 'FAIL %s: exit %d (want 2), act ran: %s\n%s\n' "$what" "$st" "$([[ -s "$cl/act.log" ]] && echo yes || echo no)" "$(tail -5 "$cl/out")"
    fails=$((fails + 1))
  fi
}
cl_refused "ci-local: an action pinned by tag stops the run" 'pin a full commit sha' '- uses: "example/act@v1"'
cl_refused "ci-local: a stand-in pinned by tag stops the run" 'pin a full commit sha' "- uses: 'actions/setup-go@v7'"
cl_refused "ci-local: a fetched composite action that uses a remote action stops the run" \
  'composite action that uses the remote action other/thing' "- uses: example/act@$composite_sha"
cl_refused "ci-local: a local composite action that uses a remote action stops the run" \
  'composite action that uses the remote action example/act' '- uses: ./.github/actions/loc' "- uses: example/act@$act_sha"
cl_refused "ci-local: a flow-mapping uses, which the scan cannot read, stops the run" \
  'flow-mapping uses' "- {uses: example/act@$act_sha}"
cl_refused "ci-local: an action that cannot be fetched stops the run" "could not fetch example/missing" "- uses: example/missing@$act_sha"

# .github/act/fetch-action.sh on its own.
fa="$cl/repo/.github/act/fetch-action.sh"
fc=$(mktemp -d)
if EB_ACT_ACTION_URL="file://$cl/actions" bash "$fa" example/act 0123456789012345678901234567890123456789 "$fc" > /dev/null 2>&1; then
  printf 'FAIL fetch-action.sh: fetched a sha its source lacks\n'
  fails=$((fails + 1))
elif [[ -n "$(ls -A "$fc/example" 2> /dev/null)" ]]; then
  printf 'FAIL fetch-action.sh: a failed fetch left %s\n' "$(ls -A "$fc/example")"
  fails=$((fails + 1))
else printf 'ok   fetch-action.sh: a sha its source lacks fails and leaves nothing\n'; fi
st=0
bash "$fa" example/act v1 "$fc" > /dev/null 2>&1 || st=$?
if ((st == 2)); then printf 'ok   fetch-action.sh: a ref that is not a full sha is a usage error\n'; else
  printf 'FAIL fetch-action.sh: a tag ref exited %d, want 2\n' "$st"
  fails=$((fails + 1))
fi
# Two runs fetching the same action at once both get the one complete entry.
EB_ACT_ACTION_URL="file://$cl/actions" bash "$fa" example/act "$act_sha" "$fc" > "$fc/1.out" 2>&1 &
p1=$!
EB_ACT_ACTION_URL="file://$cl/actions" bash "$fa" example/act "$act_sha" "$fc" > "$fc/2.out" 2>&1 &
p2=$!
s1=0 s2=0
wait "$p1" || s1=$?
wait "$p2" || s2=$?
if ((s1 == 0 && s2 == 0)) && [[ "$(cat "$fc/1.out")" == "$fc/example/act@$act_sha" && "$(cat "$fc/2.out")" == "$fc/example/act@$act_sha" ]] &&
  [[ "$(ls -A "$fc/example")" == "act@$act_sha" ]] && [[ -f "$fc/example/act@$act_sha/index.js" ]]; then
  printf 'ok   fetch-action.sh: two concurrent fetches share one complete entry\n'
else
  printf 'FAIL fetch-action.sh: concurrent fetches: exits %d %d; entries: %s\n' "$s1" "$s2" "$(ls -A "$fc/example")"
  fails=$((fails + 1))
fi
# A fetch that stalls is stopped at EB_ACT_FETCH_TIMEOUT and leaves nothing.
mkdir -p "$fc/bin"
printf '#!/usr/bin/env bash\n[[ " $* " == *" fetch "* ]] && exec sleep 60\nexec %q "$@"\n' "$(command -v git)" > "$fc/bin/git"
chmod +x "$fc/bin/git"
st=0
SECONDS=0
PATH="$fc/bin:$PATH" EB_ACT_FETCH_TIMEOUT=1 EB_ACT_ACTION_URL="file://$cl/actions" bash "$fa" example/act "$act_sha" "$fc/stall" > /dev/null 2>&1 || st=$?
if ((st == 1 && SECONDS < 20)) && [[ -z "$(ls -A "$fc/stall/example" 2> /dev/null)" ]]; then
  printf 'ok   fetch-action.sh: a stalled fetch stops at EB_ACT_FETCH_TIMEOUT and leaves nothing\n'
else
  printf 'FAIL fetch-action.sh: a stalled fetch: exit %d after %ds; left: %s\n' "$st" "$SECONDS" "$(ls -A "$fc/stall/example" 2> /dev/null)"
  fails=$((fails + 1))
fi
rm -rf "$fc"
if cl_run "ci-local: a docs/ change" 0 docs/a.md; then
  check "ci-local: a docs/ change runs the block-list and the quoted flow-list workflows too" \
    grep -qx 'given=always.yml docs.yml flow.yml' "$cl/act.log"
  check "ci-local: without a term list, leak-lint is reported skipped" grep -q '^leak-lint: skipped: no local term list' "$cl/out"
fi
cl_run "ci-local: a change to a quoted path holding a comma" 0 'odd/a,b.md' &&
  check "ci-local: a quoted flow-list path holding a comma matches whole" grep -qx 'given=always.yml flow.yml' "$cl/act.log"
cl_run "ci-local: leak-lint finds a term in a tracked file" 1 README.md LEAK_LINT_TERMS='{"x":["leak me"]}' &&
  check "ci-local: leak-lint finds a term in a tracked file and fails" grep -qx 'leak-lint: FAIL' "$cl/out"
cl_run "ci-local: a failing job fails the run" 1 README.md FAKE_ACT_FAIL=1 &&
  check "ci-local: a failing job's step is printed" grep -q 'Failure - Main step' "$cl/out"
kept=$(sed -n 's/^the whole act log: //p' "$cl/out")
check "ci-local: a failed run keeps the whole act log and names it" test -s "$kept"
[[ -n "$kept" ]] && rm -f "$kept"
check "ci-local: a failed job with no step time still has its summary line" grep -qE '^FAIL +0s  always\.yml/build$' "$cl/out"
cl_run "ci-local: a hung act run is stopped at CI_LOCAL_TIMEOUT" 1 README.md FAKE_ACT_SLEEP=30 CI_LOCAL_TIMEOUT=2s &&
  check "ci-local: the timeout is reported" grep -q 'passed CI_LOCAL_TIMEOUT' "$cl/out"
kept=$(sed -n 's/^the whole act log: //p' "$cl/out")
[[ -z "$kept" ]] || rm -f "$kept"
# A workflow main gained after the branch left it runs: the merged tree's
# workflows are the ones GitHub would run.
(cd "$cl/repo" && git checkout -q -B late origin/main && sed 's/docs:/late:/' .github/workflows/docs.yml |
  sed 's/"docs\/\*\*"/"README.md"/' > .github/workflows/late.yml && git add .github/workflows/late.yml &&
  git -c user.name=t -c user.email=t@t commit -qm late && git push -q origin HEAD:main 2> /dev/null && git fetch -q origin &&
  git checkout -q -B t origin/main~1 && echo x >> README.md && git add README.md &&
  git -c user.name=t -c user.email=t@t commit -qm change)
: > "$cl/act.log"
if (cd "$cl/repo" && env PATH="$cl/bin:$PATH" ACT_LOG="$cl/act.log" EB_CI_CACHE="$cl/cache" EB_ACT_ACTION_URL="file://$cl/actions" \
  bash scripts/ci-local.sh) > "$cl/out" 2>&1; then
  check "ci-local: a workflow main gained after the branch diverged runs" grep -qx 'given=always.yml late.yml' "$cl/act.log"
else
  printf 'FAIL ci-local: the run with a late base workflow exited nonzero\n%s\n' "$(tail -15 "$cl/out")"
  fails=$((fails + 1))
fi
# chrome.sh leaves a lock another install holds, and its install, alone.
if [[ "$(uname -s)" == Darwin ]]; then
  mkdir -p "$cl/cache/chrome/0.0.0-mac-$(uname -m | sed 's/x86_64/x64/').lock"
  if EB_CI_CACHE="$cl/cache" CHROME_LOCK_WAIT=1 bash "$cl/repo/.github/act/chrome.sh" 0.0.0 > /dev/null 2>&1; then
    printf 'FAIL chrome.sh: ran while another install held the lock\n'
    fails=$((fails + 1))
  elif [[ -d "$cl/cache/chrome/0.0.0-mac-$(uname -m | sed 's/x86_64/x64/').lock" ]]; then
    printf 'ok   chrome.sh: a held lock makes it stop and stays in place\n'
  else
    printf 'FAIL chrome.sh: removed a lock it did not take\n'
    fails=$((fails + 1))
  fi
fi
# chrome.sh replaces a cached program that prints no version, an empty file say,
# and refuses a download that prints none. No network and no Mac needed: uname, curl and ditto are fakes.
{
  cp=mac-arm64
  app="chrome-$cp/Google Chrome for Testing.app/Contents/MacOS"
  mkdir -p "$cl/fake" "$cl/emptied/chrome/1.2.3.4-$cp/$app"
  printf '#!/bin/sh\nif [ "$1" = -s ]; then echo Darwin; else echo arm64; fi\n' > "$cl/fake/uname"
  printf '#!/bin/sh\necho curl >> "$FAKE_LOG"\n' > "$cl/fake/curl"
  cat > "$cl/fake/ditto" <<'FAKE'
#!/bin/sh
for to; do :; done
mkdir -p "$to/$FAKE_APP"
printf '%s' "$FAKE_PROGRAM" > "$to/$FAKE_APP/Google Chrome for Testing"
chmod +x "$to/$FAKE_APP/Google Chrome for Testing"
FAKE
  chmod +x "$cl/fake/uname" "$cl/fake/curl" "$cl/fake/ditto"
  prog="$cl/emptied/chrome/1.2.3.4-$cp/$app/Google Chrome for Testing"
  : > "$prog"
  chmod +x "$prog"
  good=$'#!/bin/sh\necho "Google Chrome for Testing 1.2.3.4 "\n'
  : > "$cl/curl.log"
  chrome_sh() { env PATH="$cl/fake:$PATH" EB_CI_CACHE="$cl/emptied" FAKE_LOG="$cl/curl.log" FAKE_APP="$app" "$@" bash "$here/../act/chrome.sh" 1.2.3.4 2> /dev/null; }
  check "chrome.sh: a download that prints no version is refused" bash -c '! "$@"' _ env PATH="$cl/fake:$PATH" EB_CI_CACHE="$cl/emptied" FAKE_LOG="$cl/curl.log" FAKE_APP="$app" FAKE_PROGRAM="" bash "$here/../act/chrome.sh" 1.2.3.4
  check "chrome.sh: ... and the cached copy is left as it was" test -f "$prog" -a ! -s "$prog"
  bad=$'#!/bin/sh\necho "Google Chrome for Testing 1.2.3.4 "\nexit 1\n'
  check "chrome.sh: a download that names the version but fails is refused" bash -c '! "$@"' _ env PATH="$cl/fake:$PATH" EB_CI_CACHE="$cl/emptied" FAKE_LOG="$cl/curl.log" FAKE_APP="$app" FAKE_PROGRAM="$bad" bash "$here/../act/chrome.sh" 1.2.3.4
  other=$'#!/bin/sh\necho "Google Chrome for Testing 1.2.3.40 "\n'
  check "chrome.sh: a download of another version is refused" bash -c '! "$@"' _ env PATH="$cl/fake:$PATH" EB_CI_CACHE="$cl/emptied" FAKE_LOG="$cl/curl.log" FAKE_APP="$app" FAKE_PROGRAM="$other" bash "$here/../act/chrome.sh" 1.2.3.4
  rm -f "$prog"
  printf '%s' "$other" > "$prog"
  chmod +x "$prog"
  got=$(chrome_sh FAKE_PROGRAM="$good")
  check "chrome.sh: a cached program of another version is replaced" grep -qF "1.2.3.4 " "$prog"
  chrome_sh FAKE_PROGRAM="$good" > /dev/null
  check "chrome.sh: a good one is not fetched again" test "$(grep -c curl "$cl/curl.log")" = 4
  rm -f "$prog"
  : > "$prog"
  chmod +x "$prog"
  chrome_sh FAKE_PROGRAM="$good" > /dev/null
  check "chrome.sh: an empty cached program is replaced" test -s "$prog"
}
if (cd "$cl/repo" && bash scripts/ci-local.sh --list) > "$cl/out" 2>&1; then
  check "ci-local --list: names what does not run here" grep -q 'runner always.yml/win (windows-latest)' "$cl/out"
  check "ci-local --list: leak-lint.yml (it needs the term list) is not handed to act" bash -c '! grep -q "^workflows:.*leak-lint" "$1"' _ "$cl/out"
else
  printf 'FAIL ci-local --list exited nonzero\n'
  fails=$((fails + 1))
fi
if (cd "$cl/repo" && bash scripts/ci-local.sh --list ./.github/workflows/LEAK-LINT.yml always.yml) > "$cl/out" 2>&1; then
  check "ci-local --list: leak-lint.yml named on the command line, even as a path, is not handed to act either" bash -c '! grep -q "^workflows:.*leak-lint" "$1"' _ "$cl/out"
else
  printf 'FAIL ci-local --list with leak-lint.yml named exited nonzero\n'
  fails=$((fails + 1))
fi
rm -rf "$cl"

# pip-install-retry.sh (evidencebook#2141): a stub interpreter stands in for python; its status list is
# read one entry per attempt, and the argument list it was called with is recorded.
pr=$(mktemp -d)
cat > "$pr/stub" <<'STUB'
#!/usr/bin/env bash
n=$(($(cat "$PR_DIR/n" 2> /dev/null || echo 0) + 1))
echo "$n" > "$PR_DIR/n"
{ printf '%s' "$0"; printf ' [%s]' "$@"; echo " low=$GIT_HTTP_LOW_SPEED_LIMIT/$GIT_HTTP_LOW_SPEED_TIME"; } >> "$PR_DIR/calls"
read -r -a st <<<"$PR_STATUSES"
exit "${st[n - 1]:-0}"
STUB
chmod +x "$pr/stub"
mkdir "$pr/bin"
printf '#!/bin/sh\necho "$1" >> "$PR_DIR/sleeps"\n' > "$pr/bin/sleep"
chmod +x "$pr/bin/sleep"
pip_retry() { # statuses -> runs the helper with the stub; prints its exit status
  rm -f "$pr/n" "$pr/calls" "$pr/sleeps"
  env -u GIT_HTTP_LOW_SPEED_LIMIT -u GIT_HTTP_LOW_SPEED_TIME -u PIP_RETRY_SLEEPS PATH="$pr/bin:$PATH" PR_DIR="$pr" PR_STATUSES="$1" PIP_RETRY_PYTHON="$pr/stub" bash "$here/pip-install-retry.sh" -r a.txt "capsule-engine @ git+https://example.test/x.git@abc" 2> "$pr/err" > /dev/null
  echo $?
}
pr_n() { cat "$pr/n"; }
got=$(pip_retry "1 0"); n=$(pr_n)
if [[ "$got" == 0 && "$n" == 2 ]]; then printf 'ok   pip-install-retry: first attempt fails, second passes (exit 0, 2 attempts)\n'; else
  printf 'FAIL pip-install-retry: fail-then-pass gave exit %s after %s attempts\n' "$got" "$n"
  fails=$((fails + 1))
fi
got=$(pip_retry "0"); n=$(pr_n)
if [[ "$got" == 0 && "$n" == 1 ]]; then printf 'ok   pip-install-retry: a first-time pass runs once\n'; else
  printf 'FAIL pip-install-retry: first-time pass gave exit %s after %s attempts\n' "$got" "$n"
  fails=$((fails + 1))
fi
got=$(pip_retry "1 2 3"); n=$(pr_n)
if [[ "$got" == 3 && "$n" == 3 ]]; then printf 'ok   pip-install-retry: three failures stop after 3 attempts with the last status\n'; else
  printf 'FAIL pip-install-retry: always-fail gave exit %s after %s attempts (want 3 after 3)\n' "$got" "$n"
  fails=$((fails + 1))
fi
pip_retry "1 0" > /dev/null
want="$pr/stub [-m] [pip] [install] [-r] [a.txt] [capsule-engine @ git+https://example.test/x.git@abc] low=1000/60"
if (($(grep -cxF "$want" "$pr/calls") == 2)) && (($(wc -l < "$pr/calls") == 2)); then
  printf 'ok   pip-install-retry: PIP_RETRY_PYTHON runs -m pip install, each argument (one with spaces) stays whole, the low-speed cutoff is 1000 B/s for 60 s, every attempt\n'
else
  printf 'FAIL pip-install-retry: calls were:\n%s\n' "$(cat "$pr/calls")"
  fails=$((fails + 1))
fi
pip_retry "1 2 3" > /dev/null || true
if [[ "$(paste -sd ' ' "$pr/sleeps")" == "15 45" ]]; then printf 'ok   pip-install-retry: the default waits between attempts are 15 s then 45 s\n'; else
  printf 'FAIL pip-install-retry: waits were: %s\n' "$(paste -sd ' ' "$pr/sleeps")"
  fails=$((fails + 1))
fi
rm -rf "$pr"

# Main keeps only the newest waiting skills and engine run, so neither may select main's tests from a push's diff: a
# dropped run's changes would go unchecked (evidencebook#2505).
for wf in skills engine; do
  file=$here/../workflows/$wf.yml
  if grep -qF "group: $wf-\${{ (github.event_name == 'pull_request' || github.event_name == 'push') && github.ref || github.run_id }}" "$file" \
    && ! grep -q 'github\.event\.before' <(grep -v '^ *#' "$file"); then
    printf 'ok   main queue: %s.yml queues main by ref and selects nothing by a push diff\n' "$wf"
  else
    printf 'FAIL main queue: %s.yml\n' "$wf"; fails=$((fails + 1))
  fi
done

# The check scripts sweep left-over work folders only in a parent of their own, never the shared temp folder (#2866).
for f in pre-push skills-check; do
  if grep -q '^parent=\${[a-z]*%/\*}/ebck-\$(id -u)$' "$here/../../scripts/$f.sh" && grep -q 'tmp=$(mktemp -d "$parent/r\.XXXXXX")' "$here/../../scripts/$f.sh"; then
    printf 'ok   work folders: %s.sh keeps them in the checks own parent\n' "$f"
  else
    printf 'FAIL work folders: %s.sh\n' "$f"; fails=$((fails + 1))
  fi
done

if ((fails)); then
  printf '%d failed\n' "$fails"
  exit 1
fi
