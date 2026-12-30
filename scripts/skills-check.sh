#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# The local check before a push (asg-agent-team-ethan#409): every job of the
# two CI workflows, with the commands and flags CI runs, on this machine.
#
#   scripts/skills-check.sh          every job but the three skills.yml runs after merge
#                             (ard-demo, tau2-live): the pull
#                             request set (skills.yml, all but its `report`
#                             job; hosted-image only for a change CI's own
#                             rule would check, hosted_changed below), the
#                             checks of skills.yml and neutrality-skills.yml, and
#                             the unit tests skills.yml's ard-demo and tau2-live
#                             jobs run (ard-demo-unit, tau2-live-unit)
#   scripts/skills-check.sh --light  the documented check before a push (.asg-local-check; evidencebook-skills#1032): syntax of
#                             the changed .py and .sh files, contracts, neutrality, and the tests the change touches
#                             (light_select below). The rest of the default set is the pull request's CI.
#   scripts/skills-check.sh --full   every job, ard-demo and tau2-live
#                             (skills.yml) included
#   scripts/skills-check.sh --plan   print which jobs a run would take and run none
#                             (with --full or --light: that set)
#
# ard-demo and tau2-live, the
# end-to-end runs of skills.yml's two jobs, do: ard-demo takes about 8 minutes on its own (tau2-live under
# a minute since #431), and the check before every push stays well under 10
# (evidencebook-skills#425). CI's skills.yml runs both nightly and on every push
# to main that changes their inputs. The exit status is non-zero when any job
# that ran failed.
#
# The jobs see none of this shell's ARD_* variables, and each runs with fresh,
# empty demo folders of its own (ARD_HOME and the rest, demo_homes below),
# removed when the run ends: a laptop's seeded ~/.config/ard-commerce-demo is
# never read or written, so the check tests what CI's clean runner tests
# (evidencebook-skills#357).
#
# The run leaves nothing in the caller's TMPDIR (evidencebook-skills#610): its own steps write temporary files under
# $tmp/tmp and each job under $tmp/jobtmp/JOB, all removed when the run ends. A job that leaves anything in its own
# TMPDIR, other than what tools keep there by design (leaks below), fails, naming what it left.
#
# evidencebook (with capsule-engine and capsule-viewer, its engine/ and report/viewer: this checkout's HEAD),
# agent-action-capsule and capsule-anchor are taken at their current main, resolved by each job when it starts (main_sha,
# which prints each commit) and cached by that commit (evidencebook-skills#513,
# #892); the judge pin in scripts/skills-requirements.txt stays. ard-demo's end-to-end test stamps on a witness started on
# this machine, as CI's local leg does (local_witness below, evidencebook-skills#371,
# #378); CI's hosted leg, nightly only, is not run here. Pinned checkouts,
# built binaries and Python environments are kept in
# ~/.cache/evidencebook-skills-check (CHECK_DEPS) and reused. A short path: pip and uv write a console script's
# shebang only when its interpreter path is short, and the live-engine test
# reads that shebang.
#
# At its end a run removes the cache's src/ checkouts and bin/ binaries that no run has used for 3 days
# (cache_days, prune_cache below; evidencebook-skills#988), and its modfile/ entries, each with a worktree of the viewer,
# that no run has used for 6 hours (evidencebook#2925). venv/ and viewer-main/ stay.
# Under the gate the removal runs after the run's own end, in a process group of its own (prune.log in the cache).
#
# Needs: git, gh (signed in: the checkouts are action-state-group's), Go, uv (it provides Python 3.12), python3 and Google
# Chrome (the report pages' check), openssl, Docker with its daemon running when hosted-image runs (a change under
# examples/ard; without it the job fails), and network: ard-demo's end-to-end
# test stamps on a capsule-anchor witness it starts on this machine (never the
# hosted one, evidencebook-skills#371); release-set reads the pinned release
# set's manifest. No secret: nothing here calls a model.
set -euo pipefail
if ((BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1] < 404)); then
  echo "check.sh: needs bash 4.4 or later (macOS: brew install bash)" >&2
  exit 2
fi
# A failure inside $(...) fails the job too.
shopt -s inherit_errexit

full=0 plan=0 light=0
usage="usage: scripts/skills-check.sh [--full|--light] [--plan] [--keep-going]"
# --light stops every job at the first that fails, unless --keep-going; a full run finishes them all.
keep_going=0
for arg in "$@"; do
  case "$arg" in
    --full) full=1 ;;
    --light) light=1 ;;
    --plan) plan=1 ;;
    --keep-going) keep_going=1 ;;
    *) echo "$usage" >&2; exit 2 ;;
  esac
done
((!full || !light)) || { echo "$usage" >&2; exit 2; }
# Every setting is checked before the run does any work (evidencebook#2866).
cache_cap_mb=${CHECK_CACHE_MB:-15360}
[[ "$cache_cap_mb" =~ ^[0-9]+$ ]] || { echo "check.sh: CHECK_CACHE_MB must be a number of megabytes, not $cache_cap_mb" >&2; exit 2; }

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
# the unittest ids name test modules by their file name: both test folders are on the import path
export PYTHONPATH="$root/compiler/tests:$root/judge/tests${PYTHONPATH:+:$PYTHONPATH}"

# workers: pytest-xdist processes for the unit and demo suites. CI's runner has 4 cores and uses 4; here the suites run beside
# four other jobs and take about half the cores, at most 8 (SKILLS_CHECK_WORKERS overrides; evidencebook#2073).
workers=${SKILLS_CHECK_WORKERS:-${ASG_GATE_CPUS:-$(python3 -c 'import os; print(max(4, min(8, (os.cpu_count() or 8) // 2)))')}}
[[ "$workers" =~ ^[1-9][0-9]*$ ]] || { echo "check.sh: SKILLS_CHECK_WORKERS (or ASG_GATE_CPUS without it) must be a positive number, not $workers" >&2; exit 2; }

# The demo's settings come from the jobs alone, as on CI's clean runner (evidencebook-skills#357): a variable this
# shell exported (ARD_HOME, ARD_RAIL, ARD_WITNESS ...) is dropped, and each job gets fresh, empty demo folders of its own
# (demo_homes below).
while read -r var; do unset "$var"; done < <(compgen -e | grep '^ARD_' || true)

jobs=(unit hosted-unit hosted-image admission-engine live-engine report-grades obligations-report obligations-outcomes
  obligations-guide obligations-guide-eu terms-studio-v1 contracts neutrality release-set
  ard-demo-unit tau2-live-unit ard-demo tau2-live)

# The jobs skills.yml runs after merge (the two end-to-end runs, #500), run only with --full.
e2e=(ard-demo tau2-live)

# hosted_changed: whether this tree changes what skills.yml's hosted-image job checks, by CI's own rule (its "Did this
# change touch examples/ard/hosted?" step): a path under examples/ard outside examples/ard/tests, compiler, packs, examples/release-set.pin or skills.yml differs from
# the merge base with origin/main. Committed, uncommitted and untracked (not ignored) changes all count, so an edit
# not yet committed is checked too. A base or diff that cannot be read counts as a change, as in CI.
hosted_changed() {
  local base changed paths=(examples/ard ':!examples/ard/tests' examples/release-set.pin compiler packs .github/workflows/skills.yml)
  base=$(git merge-base HEAD "${CHECK_BASE:-origin/main}" 2>/dev/null) || return 0
  changed=$(git diff --name-only "$base" -- "${paths[@]}" 2>/dev/null) || return 0
  [[ -z "$changed" ]] || return 0
  changed=$(git ls-files --others --exclude-standard -- "${paths[@]}" 2>/dev/null) || return 0
  [[ -n "$changed" ]]
}

# light_select: for --light, what the change touches. The changed files are those that differ from the merge base with
# origin/main, uncommitted and untracked (not ignored) ones included; without a base nothing can be selected, so the run
# stops. A test is touched when it changed, or, for a changed <name>.<ext> ('-' read as '_'), when it is test_<name>.py
# (<name> as written or lowercased) or test_<name>_<ext>.py (as written only). A test's name matches case included,
# also on a file system that ignores case (#1042). The hosted, tau2-live and backfill suites are small and run
# whole for any change under them.
# reads_select FILE: the tests that read FILE without carrying its name (evidencebook#2015): every test file on disk whose
# text names FILE by its repo path or its file name, or, for a .py module, imports it (`import STEM`, `from STEM`), names it
# STEM.py or quotes STEM. A bare substring never counts, so a short stem such as ard selects nothing by being a word in a
# test. A change under skills/ also takes judge/tests/test_skill_tree.py and the demo tests that read skill text: the
# one test that walks the tree for SKILL.md and its byte-identical AGENTS.md copy names no file. Fills unit_tests and
# ard_tests; test_e2e.py and test_e2e_b.py are never taken here (CI's ard-demo job runs them).
reads_select() {
  local f=$1 name=${1##*/} re t pats=() esc
  esc() { printf '%s' "$1" | sed 's/[][\\.^$*+?(){}|]/\\&/g'; }
  # A name is taken only as a whole path component: neither side may continue it as part of another name.
  pats+=("(^|[^A-Za-z0-9_./-])($(esc "$f")|$(esc "$name"))($|[^A-Za-z0-9_.-]|\\.([^A-Za-z0-9_-]|$))")
  if [[ "$name" == *.py ]]; then
    local stem=${name%.py}
    pats+=("(^|[^A-Za-z0-9_])(import|from)[[:space:]]+$(esc "$stem")([^A-Za-z0-9_]|$)" "[\"']$(esc "$stem")[\"']")
  fi
  re=$(IFS='|'; printf '%s' "${pats[*]}")
  while IFS= read -r t; do
    [[ -n "${on_disk[$t]-}" ]] || continue
    case $t in
      "$d/test_e2e.py" | "$d/test_e2e_b.py") ;;
      examples/ard/tests/*) ard_tests[$t]=1 ;;
      *) t=${t##*/}; unit_tests[${t%.py}]=1 ;;
    esac
  done < <(grep -lE -- "$re" "${!on_disk[@]}" 2>/dev/null || true)
  if [[ "$f" == skills/* ]]; then
    [[ -z "${on_disk[judge/tests/test_skill_tree.py]-}" ]] || unit_tests[test_skill_tree]=1
    while IFS= read -r t; do
      [[ -z "${on_disk[$t]-}" || "$t" == "$d/test_e2e.py" || "$t" == "$d/test_e2e_b.py" ]] || ard_tests[$t]=1
    done < <(grep -lE -- 'SKILL\.md|skills/' "$d"/test_*.py 2>/dev/null || true)
  fi
}

light_select() {
  # The demo's tests' directory as a variable, for the same reason as in job_tau2_live.
  local base list f name stem t d=examples/ard/tests
  # CHECK_BASE (pre-push.sh passes the last passing commit) narrows the diff; alone it is origin/main
  base=$(git merge-base HEAD "${CHECK_BASE:-origin/main}" 2>/dev/null) ||
    { echo "check.sh: --light needs a merge base with ${CHECK_BASE:-origin/main} (git fetch origin)" >&2; exit 2; }
  # quotepath off: a non-ASCII name is read as it is, not quoted and then taken for a deleted file.
  list=$(git -c core.quotepath=off diff --name-only --no-renames "$base" -- &&
    git -c core.quotepath=off ls-files --others --exclude-standard) ||
    { echo "check.sh: --light could not read the changed files" >&2; exit 2; }
  mapfile -t changed < <(printf '%s' "$list" | sort -u)
  # The test files by the names their directories hold: -f on a candidate would accept test_RUNBOOK.py for
  # test_runbook.py on macOS, and pytest would then collect nothing.
  local -A on_disk=()
  for t in compiler/tests/test_*.py judge/tests/test_*.py "$d"/test_*.py; do
    [[ ! -f "$t" ]] || on_disk[$t]=1
  done
  for f in "${changed[@]}"; do
    name=${f##*/}
    stem=${name%.*}
    stem=${stem//-/_}
    case $f in
      examples/ard/hosted/*) hosted_touched=1 ;;
      examples/tau2-live/*) tau2_touched=1 ;;
      examples/backfill/*) backfill_touched=1 ;;
      "$d/test_e2e.py" | "$d/test_e2e_b.py") ;;
      examples/ard/*)
        for t in "examples/ard/tests/$name" "examples/ard/tests/test_$stem.py" "examples/ard/tests/test_${stem,,}.py" \
          "examples/ard/tests/test_${stem}_${name##*.}.py"; do
          [[ -z "${on_disk[$t]-}" ]] || ard_tests[$t]=1
        done ;;
      *)
        for t in {compiler,judge}/tests/{"$name","test_$stem.py","test_${stem,,}.py","test_${stem}_${name##*.}.py"}; do
          [[ -z "${on_disk[$t]-}" ]] || { t=${t##*/}; unit_tests[${t%.py}]=1; }
        done ;;
    esac
    # a test module another test imports (a shared fake) takes that test too
    reads_select "$f"
    case $f in
      # the root entries test_skill_tree refuses or reads (its root AGENTS.md is no skill text)
      AGENTS.md | SKILL.md | assets | assets/* | references | references/*) unit_tests[test_skill_tree]=1 ;;
      # No CI runner has Goose.app, so its four-process test (test_testbed.py) stays here.
      examples/ard/goose/open-windows.py | "$d/test_testbed.py") ard_tests[$d/test_testbed.py]=1 need_goose=1 ;;
      scripts/skills-requirements.txt) all_unit=1 report_touched=1 obligations_touched=1 outcomes_touched=1 guide_touched=1 ;;
      judge/tests/fresh_env_report.sh | judge/tests/fresh_env_deals.sh) report_touched=1 ;;
      # the airline skills' capsulectl commands are checked there, against a built binary (actionstate#3183)
      skills/airline-support/* | skills/tau2-live/* | judge/tests/test_skill_tree.py) report_touched=1 ;;
      judge/tests/fresh_env_obligations.sh | judge/tests/fresh_env.sh) obligations_touched=1 ;;
      judge/tests/fresh_env_outcomes.sh) outcomes_touched=1 ;;
      judge/tests/quickstart_guide.sh) guide_touched=1 ;;
      # the plugins that were capsule-cli's (#1218), and the core's main build: report-grades and the two book_tools jobs install them through the helper, the guide's set-up through the install script
      judge/install-capsulectl-plugins.sh|scripts/build-core-main.sh) report_touched=1 obligations_touched=1 outcomes_touched=1 guide_touched=1 ;;
      examples/quickstart/install_capsulectl.sh) guide_touched=1 ;;
      judge/tests/stub_judge.py) obligations_touched=1 ;;
      judge/tests/stub_rater.py) obligations_touched=1 guide_touched=1 ;;
      judge/tests/tau2_book.sh) report_touched=1 obligations_touched=1 outcomes_touched=1 ;;
    esac
  done
}

changed=()
declare -A unit_tests=() ard_tests=()
all_unit=0 hosted_touched=0 backfill_touched=0 tau2_touched=0 report_touched=0 obligations_touched=0 outcomes_touched=0 guide_touched=0 need_goose=0
if ((light)); then
  jobs=(syntax contracts neutrality unit-touched backfill-unit hosted-unit ard-touched tau2-live-unit report-grades obligations-report
    obligations-outcomes obligations-guide obligations-guide-eu)
  light_select
fi

# touched JOB: whether --light takes JOB.
touched() {
  case $1 in
    unit-touched) ((all_unit || ${#unit_tests[@]})) ;;
    backfill-unit) ((backfill_touched)) ;;
    hosted-unit) ((hosted_touched)) ;;
    ard-touched) ((${#ard_tests[@]})) ;;
    tau2-live-unit) ((tau2_touched)) ;;
    report-grades) ((report_touched)) ;;
    obligations-report) ((obligations_touched)) ;;
    obligations-outcomes) ((outcomes_touched)) ;;
    obligations-guide | obligations-guide-eu) ((guide_touched)) ;;
  esac
}

# selected JOB: the tests --light gives JOB, for --plan.
selected() {
  case $1 in
    unit-touched) if ((all_unit)); then echo "every module"; else printf '%s\n' "${!unit_tests[@]}" | sort | paste -sd ' ' -; fi ;;
    ard-touched) printf '%s\n' "${!ard_tests[@]}" | sort | paste -sd ' ' - ;;
  esac
}

# skip JOB: why this run does not take JOB; prints nothing when it does.
skip() {
  if ((light)); then
    touched "$1" || echo "no test the change touches; the pull request's CI runs it"
  elif ((!full)) && [[ " ${e2e[*]} " == *" $1 "* ]]; then
    echo "scripts/skills-check.sh --full runs it"
  elif [[ "$1" == hosted-image ]] && ! hosted_changed; then
    echo "no change under examples/ard outside its tests, as in CI"
  fi
}

if ((plan)); then
  for job in "${jobs[@]}"; do
    why=$(skip "$job")
    if [[ -z "$why" ]]; then
      list=""
      ((!light)) || list=$(selected "$job")
      printf '%s: runs%s\n' "$job" "${list:+ ($list)}"
    else printf '%s: skipped (%s)\n' "$job" "$why"; fi
  done
  exit 0
fi
deps=${CHECK_DEPS:-${XDG_CACHE_HOME:-$HOME/.cache}/evidencebook-skills-check}
# Without a trailing / or /., so that a symlinked root is seen as the symlink it is (prune_cache).
while [[ "$deps" == */ || "$deps" == */. ]]; do deps=${deps%/*}; done
[[ -z "$deps" ]] || mkdir -p "$deps"
# By what it names, not by its spelling (/.. is / too): the prune would take /bin for its own.
[[ -n "$deps" && ! "$deps" -ef / ]] || { echo "check.sh: the cache cannot be / (CHECK_DEPS)" >&2; exit 2; }
# The work folders have a parent of their own, so the sweep below reads only check folders: the temp folder itself is
# shared by every process of the user and can hold hundreds of thousands of entries (evidencebook#2866). The names are
# short because the run's Unix sockets are under them.
base=$(mktemp -du)
parent=${base%/*}/ebck-$(id -u)
# A run that ends removes the parent when it is empty, so another run can meet it gone between these two steps: again.
tmp=""
for _ in 1 2 3; do
  mkdir -m 700 "$parent" 2>/dev/null || true
  # A link, a file or another user's folder is refused; one gone again (another run removed it) is for the next attempt.
  if [[ -L "$parent" || ! -d "$parent" || ! -O "$parent" ]]; then
    [[ -L "$parent" || -e "$parent" ]] || continue
    echo "check.sh: $parent is not a folder of this user" >&2; exit 2
  fi
  tmp=$(mktemp -d "$parent/r.XXXXXX") && break
done
[[ -n "$tmp" ]] || exit 2
trap 'rm -rf "$tmp"; rmdir "$parent" 2>/dev/null || true' EXIT
mkdir "$tmp/tmp" "$tmp/jobtmp"
for tool in git gh go uv python3; do
  command -v "$tool" >/dev/null || { echo "check.sh: $tool is not on PATH" >&2; exit 2; }
done
# A killed run skips the trap: mark this run's folder, and remove the marked folders of runs that are gone (#2724).
printf 'a check run holds this folder\n' >"$tmp/.lease.new"
exec {tmp_fd}<"$tmp/.lease.new"
{ python3 "$root/scripts/run-tmp.py" mark "$tmp" "$tmp_fd" && python3 "$root/scripts/run-tmp.py" sweep "${tmp%/*}"; } ||
  echo "check.sh: left-over work folders were not swept" >&2
export TMPDIR=$tmp/tmp/

# deps_lock / deps_unlock: hold the cache's lock while filling an entry, so two runs at the same time (two lanes'
# checks under asg-gate's --heavy class, say) never build or delete the same entry at once. Each entry is keyed by
# what it holds and marked complete last, so a complete entry is never rebuilt and is read without the lock. The
# lock is an flock held by a python3 child that exits when its stdin closes: when this shell ends, crashed or not,
# the lock goes with it. Nested calls (engine's checkout) take it once.
deps_lock_depth=0
deps_lock() {
  if ((deps_lock_depth++ == 0)); then
    coproc DEPS_LOCK { python3 -c 'import fcntl, sys
f = open(sys.argv[1], "a")
fcntl.flock(f, fcntl.LOCK_EX)
print("locked", flush=True)
sys.stdin.read()' "$deps/.lock"; }
    local ack
    read -r ack <&"${DEPS_LOCK[0]}"
    [[ "$ack" == locked ]] || { echo "check.sh: could not lock $deps" >&2; return 1; }
  fi
}
deps_unlock() {
  if ((--deps_lock_depth == 0)); then
    local pid=$DEPS_LOCK_PID
    exec {DEPS_LOCK[1]}>&-
    wait "$pid"
  fi
}

# The cache's pruning (evidencebook-skills#988). Each run holds an flock on a lease file of its own under runs/ for as
# long as it, or any process it started, lives, and writes there each src/ and bin/ entry it takes, before it looks
# whether the entry is there (use_entry). An entry's mtime is its last use. prune_cache removes nothing a live lease
# names. The lock .use (shared to record an entry, exclusive to prune) keeps a prune from running between a run's
# record and its look; deps_lock keeps it from running while an entry is filled. A lease file is never removed by its
# own run, whose processes may outlive it: a later prune removes it, once unlocked and cache_days old.
cache_days=3
mkdir -p "$deps/runs"
lease=$(mktemp "$deps/runs/run.XXXXXXXX")
exec {lease_fd}<"$lease"
python3 -c 'import fcntl, sys; fcntl.flock(int(sys.argv[1]), fcntl.LOCK_EX)' "$lease_fd"

# use_entry ENTRY: record that this run takes ENTRY (src/NAME, bin/NAME or modfile/NAME), and set its last use to now.
use_entry() {
  python3 - "$deps" "$1" "$lease" <<'PY'
import fcntl, os, sys
deps, entry, lease = sys.argv[1:]
with open(os.path.join(deps, ".use"), "a") as lock:
    fcntl.flock(lock, fcntl.LOCK_SH)
    with open(lease, "a") as f:
        f.write(entry + "\n")
    path = os.path.join(deps, entry)
    if not any(map(os.path.islink, (deps, os.path.dirname(path), path))):
        try:
            os.utime(path)
        except FileNotFoundError:
            pass  # filled next, with a new mtime
PY
}

# prune_cache: remove each src/ directory and bin/ file unused for cache_days that no live run has taken, naming it;
# then, while the cache holds more than cache_cap_mb, more of them, the oldest last use first (evidencebook#2724). A
# modfile/NAME goes with its NAME.viewer worktree and NAME.viewer.commit, unused for 6 hours: one is made for every
# commit tested, and the binary built from it is cached in bin/ (evidencebook#2925).
# A symlink is never followed or removed, nor anything under a symlinked cache root, runs/, src/ or bin/. A lease that
# cannot be read stops the whole prune; an entry that cannot be removed is named and the rest go on. Never fails the
# check: the subshell takes a failure to lock too, and its end releases the lock.
prune_cache() {
  local p
  for p in "$deps" "$deps/runs" "$deps/.lock" "$deps/.use"; do [[ ! -L "$p" ]] || return 0; done
  (deps_lock && python3 - "$deps" "$cache_days" "$cache_cap_mb" <<'PY'
import fcntl, os, shutil, stat, sys, time
deps, days, cap = sys.argv[1], int(sys.argv[2]), int(sys.argv[3]) << 20
cutoff = time.time() - days * 86400
with open(os.path.join(deps, ".use"), "a") as lock:
    fcntl.flock(lock, fcntl.LOCK_EX)
    used = set()
    runs = os.path.join(deps, "runs")
    for name in os.listdir(runs):
        path = os.path.join(runs, name)
        if not stat.S_ISREG(os.lstat(path).st_mode):
            raise OSError(f"{path} is no lease file")
        with open(path) as f:
            try:
                fcntl.flock(f, fcntl.LOCK_SH | fcntl.LOCK_NB)
            except BlockingIOError:  # its run is live
                used.update(f.read().splitlines())
                continue
            if os.fstat(f.fileno()).st_mtime < cutoff:
                os.unlink(path)
    def remove(path, sub, why):
        try:
            if sub == "src":
                # First, so that a checkout half removed is fetched again, never reused.
                if os.path.lexists(os.path.join(path, ".pinned")):
                    os.unlink(os.path.join(path, ".pinned"))
                shutil.rmtree(path)
            elif sub == "modfile":
                drop_modfile(path)
            else:
                os.unlink(path)
            print(f"check.sh: pruned {path} ({why})", flush=True)
            return True
        except OSError as e:
            print(f"check.sh: could not prune {path}: {e}", file=sys.stderr)
            return False

    def members(path):  # a modfile entry and what belongs to it, in the order it goes: the entry, the finished stamp, the
        base, key = os.path.split(path)  # tree. Stopped midway, the next run finds no stamp and makes the tree again.
        parts = [os.path.join(base, n) for n in os.listdir(base) if n.split(".", 1)[0] == key]
        return sorted(parts, key=lambda p: (p != path, os.path.isdir(p), p))

    def drop_modfile(path):
        for part in members(path):
            if os.path.islink(part):
                continue
            if not os.path.isdir(part):
                os.unlink(part)
                continue
            # The viewer's worktree: its registration goes too, only one under this cache's own src/.
            admin, pointer = "", os.path.join(part, ".git")
            if os.path.isfile(pointer) and not os.path.islink(pointer):
                with open(pointer) as f:
                    admin = os.path.realpath(f.read().partition("gitdir:")[2].strip())
            shutil.rmtree(part)
            # A linked src/ is someone else's, and so is a registration that does not point back at this tree.
            src = os.path.join(deps, "src")
            own = os.path.join(os.path.realpath(deps), "src") + os.sep
            if os.path.islink(src) or not admin.startswith(own) or os.path.basename(os.path.dirname(admin)) != "worktrees":
                continue
            try:
                with open(os.path.join(admin, "gitdir")) as f:
                    back = os.path.realpath(f.read().strip())
            except OSError:
                continue
            if back == os.path.join(os.path.realpath(os.path.dirname(part)), os.path.basename(part), ".git"):
                shutil.rmtree(admin, ignore_errors=True)

    def size(path):  # bytes on disk, following no link
        try:
            st = os.lstat(path)
            inside = [size(os.path.join(path, n)) for n in os.listdir(path)] if stat.S_ISDIR(st.st_mode) else []
        except OSError:
            return 0
        return st.st_blocks * 512 + sum(inside)

    kept = []  # (last use, path, sub) of what may go for the cap
    for sub, is_kind in (("src", stat.S_ISDIR), ("bin", stat.S_ISREG)):
        base = os.path.join(deps, sub)
        if os.path.islink(base) or not os.path.isdir(base):
            continue
        for name in sorted(os.listdir(base)):
            path = os.path.join(base, name)
            try:
                st = os.lstat(path)
            except OSError as e:
                print(f"check.sh: could not prune {path}: {e}", file=sys.stderr)
                continue
            if not is_kind(st.st_mode) or f"{sub}/{name}" in used:
                continue
            if st.st_mtime < cutoff:
                remove(path, sub, f"unused for {days} days")
            else:
                kept.append((st.st_mtime, path, sub))
    base = os.path.join(deps, "modfile")
    if not os.path.islink(base) and os.path.isdir(base):
        for key in sorted({n.split(".", 1)[0] for n in os.listdir(base)}):
            path = os.path.join(base, key)
            if not key or f"modfile/{key}" in used or os.path.islink(path):
                continue
            last = max(os.lstat(part).st_mtime for part in members(path))
            if last < time.time() - 6 * 3600:
                remove(path, "modfile", "unused for 6 hours")
            else:
                kept.append((last, path, "modfile"))
    total = size(deps)
    for _, path, sub in sorted(kept):
        if total <= cap:
            break
        freed = sum(map(size, members(path))) if sub == "modfile" else size(path)
        if remove(path, sub, f"the cache was over {cap >> 20} MB"):
            total -= freed
    if total > cap:
        print(f"check.sh: the cache holds {total >> 20} MB, over {cap >> 20} MB: the rest is in use or not pruned", flush=True)
PY
  ) || echo "check.sh: the cache was not pruned" >&2
}

# checkout REPO REF: a checkout of action-state-group/REPO at REF under .deps; prints its path. evidencebook and
# capsule-engine are this repository now (capsulectl/ and engine/ at the commit under test), so they are not fetched.
checkout() {
  case "$1" in evidencebook | capsule-engine) printf '%s\n' "$root"; return 0 ;; esac
  local dir="$deps/src/$1@${2//\//_}"
  use_entry "src/${dir##*/}"
  if [[ "$(cat "$dir/.pinned" 2>/dev/null)" != "$2" ]]; then
    deps_lock
    if [[ "$(cat "$dir/.pinned" 2>/dev/null)" != "$2" ]]; then
      rm -rf "$dir"
      if [[ $1 == capsule-viewer ]]; then
        # the viewer is this repository's report/viewer since evidencebook#1629: a copy of it at the commit (main_sha
        # gives HEAD), so no build writes into the working tree
        mkdir -p "$dir"
        git -C "$root" archive "$2" report/viewer | tar -x -C "$dir" --strip-components=2
        # the viewer's build reads `git rev-parse HEAD` (ts/scripts/built-commit.mjs): a one-commit repository of the copy
        git init -q "$dir"
        git -C "$dir" add -A
        git -C "$dir" -c user.name=skills-check -c user.email=skills-check@example.invalid commit -q --no-gpg-sign -m "report/viewer at $2"
      else
        git init -q "$dir"
        git -C "$dir" fetch -q --depth 1 "https://github.com/action-state-group/$1.git" "$2"
        git -C "$dir" checkout -q --detach FETCH_HEAD
      fi
      printf '%s\n' "$2" >"$dir/.pinned"
    fi
    deps_unlock
  fi
  printf '%s\n' "$dir"
}

# venv NAME PIP-ARGS...: a Python 3.12 environment with PIP-ARGS installed; prints its path. Its directory is keyed
# by PIP-ARGS too, so a branch that changes them builds its own and never replaces one another run is using.
venv() {
  local name=$1 dir want
  shift
  want="pip: $*"
  dir="$deps/venv/$name-$(printf '%s' "$want" | shasum -a 256 | cut -c1-8)"
  if [[ "$(cat "$dir/.installed" 2>/dev/null)" != "$want" ]]; then
    deps_lock
    if [[ "$(cat "$dir/.installed" 2>/dev/null)" != "$want" ]]; then
      rm -rf "$dir"
      uv venv -q --python 3.12 "$dir" >&2
      (($# == 0)) || uv pip install -q --python "$dir/bin/python" "$@" >&2
      printf '%s\n' "$want" >"$dir/.installed"
    fi
    deps_unlock
  fi
  printf '%s\n' "$dir"
}

# req_venv: the name of the scripts/skills-requirements.txt environment, keyed by the file's content so an edit rebuilds it.
req_venv() {
  local h
  h=$(shasum -a 256 scripts/skills-requirements.txt | cut -c1-12)
  printf 'requirements-%s\n' "$h"
}

# engine REF: the in-tree engine/go built for commit REF; prints the binary's path.
engine() {
  gobuild "$root/engine/go" capsule-engine "$1" ./cmd/capsule-engine
}

# gobuild DIR NAME REF PKG: NAME built from package PKG in DIR, a checkout at REF, kept in the cache by NAME and REF;
# prints the binary's path.
gobuild() {
  local out="$deps/bin/$2@${3//\//_}"
  use_entry "bin/${out##*/}"
  if [[ ! -x "$out" ]]; then
    deps_lock
    if [[ ! -x "$out" ]]; then
      mkdir -p "$deps/bin"
      (cd "$1" && go build ${5:+-ldflags "$5"} -o "$out.partial" "$4")
      mv "$out.partial" "$out"
    fi
    deps_unlock
  fi
  printf '%s\n' "$out"
}

# take_lock FILE: makes FILE, or fails when it is there, in one step (noclobber opens it with O_EXCL). Not mkdir: on
# ubuntu-26.04 two concurrent mkdirs of one folder can both succeed (uutils coreutils 0.10.0, evidencebook#3734).
take_lock() { (set -C; : >"$1") 2>/dev/null; }

# ce_main: capsule-evidence's capsulectl module at its main, resolved the way scripts/build-core-main.sh does (this
# repository's capsulectl module pins a release; asg-rules standing rule 3, evidencebook#2072): in a copy of capsulectl's module
# files, never in the checkout. Prints "<full commit> <modfile>" and, to stderr, the commit. One run resolves it once
# ($tmp/ce-main, the folder lock main_sha uses), so every job builds the same capsulectl. Any failure fails the call.
ce_main() {
  local ce=github.com/action-state-group/capsule-evidence/capsulectl dir="$tmp/ce-main" version json commit head waited=0 work direct
  mkdir -p "$dir"
  until take_lock "$dir/lock"; do
    sleep 0.1
    ((++waited < 3000)) || { echo "check.sh: waited 300 s for another job to resolve capsule-evidence's main" >&2; return 1; }
  done
  # shellcheck disable=SC2064  # the folder is the one just taken
  trap "rm -f '$dir/lock'" EXIT
  if [[ ! -f "$dir/commit" ]]; then
    # Resolved in a folder of this call's own and published by renames, the commit last: whatever the lock does, no job reads
    # (or copies over) a half-written $dir/cli.mod (evidencebook#2613: `cp: cannot create regular file .../cli.mod: File exists`).
    work=$(mktemp -d "$tmp/ce-work.XXXXXX") || { echo "check.sh: could not make a folder to resolve capsule-evidence's main in" >&2; return 1; }
    cp "$root/plugin/go/go.mod" "$work/cli.mod" && cp "$root/plugin/go/go.sum" "$work/cli.sum" || { echo "check.sh: could not copy capsulectl's module files" >&2; return 1; }
    # main by git ls-remote (main_sha): go's own `@main` goes through the module proxy, which caches it (actionstate#3068)
    head=$(main_sha capsule-evidence) || return 1
    # our own repository past the module proxy, as scripts/build-core-main.sh fetches it (actionstate#3874)
    direct=$(bash "$root/scripts/build-core-main.sh" --direct-env) && eval "$direct" || { echo "check.sh: could not read go's proxy settings" >&2; return 1; }
    (cd "$root/plugin/go" && go get -modfile="$work/cli.mod" "$ce/cmd/capsulectl@$head") >&2 || { echo "check.sh: could not resolve capsule-evidence's capsulectl module at main" >&2; return 1; }
    version=$(cd "$root/plugin/go" && go list -modfile="$work/cli.mod" -m -f '{{.Version}}' "$ce") || { echo "check.sh: could not read the capsule-evidence version it resolved" >&2; return 1; }
    json=$(cd "$root/plugin/go" && go mod download -modfile="$work/cli.mod" -json "$ce@$version") || { echo "check.sh: could not download capsule-evidence $version" >&2; return 1; }
    commit=$(python3 -c 'import json, sys; print(json.load(sys.stdin)["Origin"]["Hash"])' <<<"$json") || commit=
    [[ "$commit" == "$head" ]] || { echo "check.sh: capsule-evidence main is $head and go took no full commit of it ($commit)" >&2; return 1; }
    echo "check.sh: capsule-evidence main at $commit (capsulectl $version)" >&2
    printf '%s\n' "$commit" >"$work/commit"
    mv -f "$work/cli.sum" "$dir/cli.sum" && mv -f "$work/cli.mod" "$dir/cli.mod" && mv -f "$work/commit" "$dir/commit" && rmdir "$work" \
      || { echo "check.sh: could not publish the resolved capsule-evidence main" >&2; return 1; }
  fi
  printf '%s %s\n' "$(<"$dir/commit")" "$dir/cli.mod"
}

# ctl_build: capsule-evidence's main capsulectl (ce_main), as skills.yml builds it with scripts/build-core-main.sh; kept in the
# cache by its commit; prints the binary's path. Its version is no release's, as build-core-main.sh sets it and for its reason.
ctl_build() {
  local commit mod
  read -r commit mod < <(ce_main)
  # keyed by the module files too: the core's dependencies come from them, not only from the core's commit
  GOFLAGS="${GOFLAGS:+$GOFLAGS }-modfile=$mod" gobuild "$root/plugin/go" capsulectl "$commit-$(cat "${mod%.mod}.mod" "${mod%.mod}.sum" | shasum -a 256 | cut -c1-12)-main" github.com/action-state-group/capsule-evidence/capsulectl/cmd/capsulectl \
    "-X github.com/action-state-group/capsule-evidence/capsulectl/cli.CLIVersion=main-${commit:0:7} -X github.com/action-state-group/capsule-evidence/capsulectl/cli.CLICommit=$commit"
}

# viewer_build REF: capsule-viewer's ts/ built at REF; prints its path. A copy of the checkout under src/, so that no
# other job's `npm ci` in the checkout (ard_setup) changes it under a running test. It is built beside its final path
# and moved in with its .pinned, so a copy or build stopped midway is never taken for a build. `npm ci` runs the build
# (the package's prepare script).
viewer_build() {
  local src dir="$deps/src/capsule-viewer-built@$1"
  src=$(checkout capsule-viewer "$1")
  use_entry "src/${dir##*/}"
  if [[ "$(cat "$dir/.pinned" 2>/dev/null)" != "$1" ]]; then
    deps_lock
    if [[ "$(cat "$dir/.pinned" 2>/dev/null)" != "$1" ]]; then
      rm -rf "$dir" "$dir.partial"
      cp -R "$src" "$dir.partial"
      rm -f "$dir.partial/.pinned"
      (cd "$dir.partial/ts" && npm ci --no-audit --no-fund && test -f dist/index.js) >&2
      printf '%s\n' "$1" >"$dir.partial/.pinned"
      mv "$dir.partial" "$dir"
    fi
    deps_unlock
  fi
  printf '%s\n' "$dir/ts"
}

# plugin_root NAME=PATH...: a plugin root holding a copy of each PATH as NAME, as CI installs them; prints its path.
plugin_root() {
  local d
  d=$(mktemp -d "$tmp/plugins.XXXX")
  chmod 755 "$d"
  for p in "$@"; do install -m 755 "${p#*=}" "$d/${p%%=*}"; done
  printf '%s\n' "$d"
}

# plugins NAME=PATH...: plugin_root, plus the plugins that were capsule-cli's, built here from this checkout; the jobs that run judge/install-capsulectl-plugins.sh
# take plugin_root instead, so that helper builds and checks them once.
plugins() {
  local d
  d=$(plugin_root "$@")
  # the base capsulectl does not carry these verbs: they are plugins (capsule-cli#837), built from this checkout
  bash judge/install-capsulectl-plugins.sh build "$root" "$d" >&2
  printf '%s\n' "$d"
}

# engine_venv NAME PIP_ARGS...: venv's environment with this checkout's engine/python over the capsule-engine the
# requirements pin, as skills.yml's unit job installs it second: one resolve refuses the two as conflicting URLs. Its own
# environment, so the other jobs keep the pin.
engine_venv() {
  local name=$1 py
  shift
  py=$(venv "$name-engine-${root//\//_}" "$@")
  uv pip install -q --python "$py/bin/python" -e "$root/engine/python" >&2
  printf '%s\n' "$py"
}

job_unit() {
  local aac py req ctl roots cli all=$((!$#))
  req=$(req_venv)
  aac=$(checkout agent-action-capsule "$(main_sha agent-action-capsule)")
  read -r ctl roots cli < <(build_capsulectl)  # the pack check is capsulectl's (evidencebook#1786), as skills.yml's unit job builds it
  bash judge/install-capsulectl-plugins.sh root "$cli" "$ctl" "$roots" >&2  # with CAPSULECTL set, the tests that need these plugins run
  export CAPSULECTL=$ctl CAPSULECTL_PLUGIN_ROOTS=$roots
  # a live or admission pack is checked by its evaluator's own loader (evidencebook#1790), as skills.yml's unit job sets up
  CAPSULE_ENGINE=$(engine "$(main_sha capsule-engine)")
  export CAPSULE_ENGINE
  # tests/ on the path, as discover has it: modules import each other by bare name (--light names them so too).
  if ((all)); then # the whole suite on four processes, as skills.yml's unit job runs it (#1072)
    py=$(engine_venv "$req" -r scripts/skills-requirements.txt pytest pytest-xdist)
    AAC_CHECKOUT=$aac PYTHONPATH=compiler/tests:judge/tests PATH="$py/bin:$PATH" env -u PYTEST_ADDOPTS python -m pytest -q -rs -p no:cacheprovider -n "$workers" --dist loadscope compiler/tests judge/tests
  else # the modules --light selected, spread over the workers test by test: one unittest process ran them in turn (#2873)
    local m f files=()
    for m in "$@"; do for f in {compiler,judge}/tests/"$m".py; do [[ ! -f "$f" ]] || files+=("$f"); done; done
    ((${#files[@]} == $#)) || { echo "check.sh: a selected test module is not one file: $*" >&2; return 1; }
    py=$(engine_venv "$req" -r scripts/skills-requirements.txt pytest pytest-xdist)
    AAC_CHECKOUT=$aac PYTHONPATH=compiler/tests:judge/tests PATH="$py/bin:$PATH" env -u PYTEST_ADDOPTS python -m pytest -q -rs -p no:cacheprovider -n "$workers" --dist worksteal "${files[@]}"
  fi
  # The full run also takes the backfill demo's tests, as skills.yml's unit job does; --light has backfill-unit for them.
  ((!all || light)) || PATH="$py/bin:$PATH" job_backfill_unit
}

# The backfill demo's tests: standard library only, outside tests/, so discover does not reach them.
job_backfill_unit() {
  python3 examples/backfill/test_provenance_builder.py
}

# --light's jobs (light_select).
job_unit_touched() {
  if ((all_unit)); then job_unit; else job_unit "${!unit_tests[@]}"; fi
}

job_ard_touched() {
  if ((need_goose)) && [[ ! -x /Applications/Goose.app/Contents/Resources/bin/goose ]]; then
    echo "ard-touched: this change needs the real Goose test, which no CI runs: install Goose.app" >&2
    return 1
  fi
  job_ard_demo_unit "${!ard_tests[@]}"
}

job_syntax() {
  local f
  for f in "${changed[@]}"; do
    [[ -f "$f" ]] || continue
    case $f in
      *.py) python3 -c 'import sys; compile(open(sys.argv[1], "rb").read(), sys.argv[1], "exec")' "$f" ;;
      *.sh) bash -n "$f" ;;
    esac
  done
}

# skills.yml's hosted-unit: the hosted sellers' own tests, with ARD_EVIDENCEBOOK at evidencebook's current main.
job_hosted_unit() {
  local eb py
  eb=$(checkout evidencebook "$(main_sha evidencebook)")
  py=$(venv hosted pytest cryptography pyyaml rfc8785 "mcp==2.3.0" "agent-action-capsule==0.27.0" "scitt-cose==0.8.0")
  ARD_EVIDENCEBOOK="$eb" PATH="$py/bin:$PATH" python -m pytest -q examples/ard/hosted/tests
}

# skills.yml's hosted-image: the hosted sellers' image built with --no-cache (it resolves the latest releases) and
# smoke-checked by examples/ard/hosted/smoke.sh, on a free port. It builds for this machine's architecture (arm64 on a
# Mac; install_release.sh takes either), where CI builds amd64. Taken only when hosted_changed says CI would (skip).
# Its image, the containers smoke.sh ran from it and smoke.sh's volume are removed when the job ends, a stopped run's
# too; nothing else in Docker is touched.
job_hosted_image() {
  local sha tag py
  command -v docker >/dev/null || { echo "hosted-image: docker is not on PATH; this change touches examples/ard, so the image must be checked" >&2; return 1; }
  docker info >/dev/null 2>&1 || { echo "hosted-image: the Docker daemon does not answer (docker info failed)" >&2; return 1; }
  sha=$(git rev-parse HEAD)
  tag=ard-hosted-check-$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')
  py=$(venv hosted-smoke cryptography "mcp==2.3.0" "agent-action-capsule==0.27.0" "scitt-cose==0.8.0")
  # The job runs in its own subshell, so this trap fires when the job ends, a TERM from the runner included; the
  # names are written into it now. A cleanup that leaves any of it fails the job.
  trap "hosted_image_cleanup '$tag' '$TMPDIR' || exit 1" EXIT
  # The build's log is kept for the cleanup: it names the image of each step, the first stage's last one included.
  # --force-rm: a failed step's container goes too, which no image tag would lead the cleanup to.
  docker build --no-cache --force-rm --build-arg "DEMO_SHA=$sha" -f examples/ard/hosted/Dockerfile -t "$tag" . | tee "$TMPDIR/build.log"
  # smoke.sh names its volume after its own process id: kept for the cleanup.
  PATH="$py/bin:$PATH" examples/ard/hosted/smoke.sh "$tag" "$sha" &
  echo $! >"$TMPDIR/smoke.pid"
  wait $!
}

# hosted_image_cleanup TAG DIR: remove what job_hosted_image made, by what it left in DIR: the containers run from image
# TAG, smoke.sh's volume (named by the process id in DIR/smoke.pid), the image, and the untagged image the build's first
# stage left (Docker's classic builder keeps it; it is any image DIR/build.log names that is untagged now, so a base
# image such as golang:1.27 stays). Then the two files, so the job leaves its TMPDIR empty. Fails, naming it, when any
# of these is still there.
hosted_image_cleanup() {
  local c pid vol="" id dangling stage=() left=()
  c=$(docker container ls -aq --filter "ancestor=$1" 2>/dev/null || true)
  [[ -z "$c" ]] || docker rm -f $c >/dev/null 2>&1 || true
  [[ -z "$(docker container ls -aq --filter "ancestor=$1" 2>/dev/null)" ]] || left+=("the containers of $1")
  if pid=$(cat "$2/smoke.pid" 2>/dev/null); then
    vol=ard-hosted-smoke-vol-$pid
    docker volume rm "$vol" >/dev/null 2>&1 || true
    ! docker volume inspect "$vol" >/dev/null 2>&1 || left+=("volume $vol")
  fi
  docker image rm -f "$1" >/dev/null 2>&1 || true
  ! docker image inspect "$1" >/dev/null 2>&1 || left+=("image $1")
  dangling=" $(docker images -q --filter dangling=true 2>/dev/null | tr '\n' ' ') "
  for id in $(sed -n 's/^ ---> \([0-9a-f]\{12\}\)$/\1/p' "$2/build.log" 2>/dev/null | sort -u); do
    [[ "$dangling" == *" $id "* ]] || continue
    docker image rm "$id" >/dev/null 2>&1 || true
    ! docker image inspect "$id" >/dev/null 2>&1 || left+=("image $id")
  done
  rm -f "$2/smoke.pid" "$2/build.log"
  ((${#left[@]} == 0)) || { echo "hosted-image: could not remove ${left[*]}" >&2; return 1; }
}

# The witness ard-demo's end-to-end test stamps on, here as in CI's local leg (evidencebook-skills#371, #378):
# capsule-anchor at the run's commit of its main (#892), started by that commit's own ci/local-witness/start.sh (#118)
# on https://localhost:<free port> with a throwaway key, an in-memory store and a self-signed certificate that
# capsulectl trusts through SSL_CERT_FILE. CI's hosted leg (nightly and by hand) keeps the hosted witness's path
# covered; the local check never loads it.

# local_witness DIR SHA: start that witness from capsule-anchor at SHA with its files under DIR; prints the url=,
# public-key=, ca-bundle= and log= lines start.sh writes, and leaves its process id in DIR/local-witness/pid.
local_witness() {
  local src out="$1/outputs"
  src=$(checkout capsule-anchor "$2")
  # start.sh pip-installs SRC, and setuptools writes build/ into the source it builds: a copy of this run's own, so two
  # runs never write into the shared cached checkout at once (evidencebook-skills#372).
  cp -R "$src" "$1/capsule-anchor"
  src=$1/capsule-anchor
  : >"$out"
  # BLOCK=false: blocking the hosted witness's names in /etc/hosts needs sudo; the end-to-end step routes every
  # other host to a closed port instead (job_ard_demo). start.sh installs into a new venv under DIR, and
  # PIP_NO_CACHE_DIR keeps pip's cache from standing in for what the index serves today (#892).
  # start.sh checks the witness on localhost with curl and urllib: an inherited proxy must not take those calls, while
  # it may still be what pip needs to install capsule-anchor.
  NO_PROXY="localhost,127.0.0.1${NO_PROXY:+,$NO_PROXY}" no_proxy="localhost,127.0.0.1${no_proxy:+,$no_proxy}" \
    RUNNER_TEMP="$1" SRC="$src" BLOCK=false GITHUB_OUTPUT="$out" PYTHON="$(uv python find 3.12)" PIP_NO_CACHE_DIR=1 \
    bash "$src/ci/local-witness/start.sh" >&2
  cat "$out"
}

# main_sha REPO: the commit action-state-group/REPO's main was at when this run first asked (so the checkout and build
# caches below, keyed by this commit, never serve an older main), printed to stderr as well.
main_sha() {
  local sha
  case "$1" in evidencebook | capsule-engine | capsule-viewer)
    # built and cached by HEAD, so changes of engine/ or capsulectl/ not yet committed would be neither built nor keyed;
    # capsule-viewer is this repository's report/viewer (evidencebook#1629)
    local dirty
    dirty=$(git -C "$root" status --porcelain --untracked-files=all -- engine capsulectl plugin/go deal/go judge/go report/go report/viewer internal/plugin) \
      || { echo "check.sh: git status failed in $root" >&2; return 1; }
    if [[ -n "$dirty" ]]; then
      echo "check.sh: engine/, capsulectl/, deal/go, judge/go, report/go, report/viewer or internal/plugin has uncommitted changes; the check builds them from HEAD, so commit them first" >&2
      return 1
    fi
    sha=$(git -C "$root" rev-parse HEAD)
    [[ $1 != capsule-viewer ]] || echo "check.sh: capsule-viewer is action-state-group/evidencebook report/viewer at $sha" >&2
    printf '%s\n' "$sha"; return 0 ;;
  agent-action-capsule)
    # .github/aac-ref (the release go.mod requires), not its main (capsule-evidence#1167)
    sha=$(grep -v '^#' "$root/.github/aac-ref") || return 1
    echo "check.sh: agent-action-capsule at $sha (.github/aac-ref)" >&2
    printf '%s\n' "$sha"; return 0 ;;
  esac
  # One run resolves each main once (evidencebook-skills#1150): the first job to ask keeps its answer ($tmp/main-sha)
  # while every other job asking for it waits on the folder lock, then reads it.
  mkdir -p "$tmp/main-sha"
  local waited=0
  until take_lock "$tmp/main-sha/$1.lock"; do
    sleep 0.1
    ((++waited < 1200)) || { echo "check.sh: waited 120 s for another job to resolve $1's main" >&2; return 1; }
  done
  # released however this call ends (it runs in a command substitution, so the trap is its own)
  # shellcheck disable=SC2064  # the folder is the one just taken
  trap "rm -f '$tmp/main-sha/$1.lock'" EXIT
  if [[ ! -f "$tmp/main-sha/$1" ]]; then
    # `|| sha=`: a failed ls-remote reaches the message below instead of ending the job at once (errexit, pipefail).
    sha=$(git -c http.lowSpeedLimit=1 -c http.lowSpeedTime=30 ls-remote "https://github.com/action-state-group/$1.git" refs/heads/main | cut -f1) || sha=
    if [[ "$sha" =~ ^[0-9a-f]{40}$ ]]; then printf '%s\n' "$sha" >"$tmp/main-sha/$1"; fi
  fi
  sha=
  [[ ! -f "$tmp/main-sha/$1" ]] || sha=$(<"$tmp/main-sha/$1")
  [[ -n "$sha" ]] || { echo "check.sh: could not resolve $1's main (git ls-remote)" >&2; return 1; }
  echo "check.sh: $1 main at $sha" >&2
  printf '%s\n' "$sha"
}

# ard_setup: evidencebook, capsule-engine and capsule-viewer at their current main (and capsule-evidence's capsulectl) (evidencebook-skills#513,
# #525: the commits are printed), and the binaries and Python environments ard-demo's two jobs use, in the caller's locals
# eb, ce, deal, core, py and vm (each is fetched or built once per commit and kept in the cache; vm is the folder
# of capsule-viewer main's History script, which the demo's tests read as ARD_VIEWER_MAIN). A main that does not build
# fails the job; there is no pin to fall back to.
ard_setup() {
  local eb_sha ce_sha viewer_sha vw mods helper
  eb_sha=$(main_sha evidencebook)
  ce_sha=$(main_sha capsule-engine)
  viewer_sha=$(main_sha capsule-viewer)
  eb=$(checkout evidencebook "$eb_sha")
  ce=$(engine "$ce_sha")
  vw=$(checkout capsule-viewer "$viewer_sha")
  # capsulectl-deal and capsulectl itself (the countersign upgrade's `countersign request`, #383), built from main as
  # skills.yml's ard-demo job builds them: the deal plugin with capsule-viewer/go replaced by the capsule-viewer checkout,
  # and the History script built from it, through the helper setup.sh --main uses too (examples/ard/main_viewer.sh).
  # keyed by the helper too: a modfile a different helper wrote (before it resolved the viewer's requirements, #1120) is never reused
  helper=$(shasum -a 256 examples/ard/main_viewer.sh | cut -c1-12)
  mods="$deps/modfile/${eb_sha:0:12}-${viewer_sha:0:12}-$helper"
  use_entry "modfile/${mods##*/}"
  deal=$(. examples/ard/main_viewer.sh
    if [[ ! -f "$mods/go.mod" ]]; then deps_lock; [[ -f "$mods/go.mod" ]] || viewer_modfile "$eb/deal/go" "$vw" "$mods" >&2; deps_unlock; fi
    GOFLAGS="-modfile=$mods/go.mod" gobuild "$eb/deal/go" capsulectl-deal "$eb_sha-$viewer_sha-$helper" ./cmd/capsulectl-deal)
  vm="$deps/viewer-main/$viewer_sha"
  if [[ ! -f "$vm/history-view.iife.js.sha256" ]]; then
    deps_lock
    if [[ ! -f "$vm/history-view.iife.js.sha256" ]]; then
      (. examples/ard/main_viewer.sh && rm -rf "$vm.partial" && viewer_history_bundle "$vw" "$vm.partial" >&2 && rm -rf "$vm" && mv "$vm.partial" "$vm")
    fi
    deps_unlock
  fi
  core=$(ctl_build)
  # the viewer's words command, the real one from the commit under test (evidencebook#1783); the demo tests run it
  words="$(viewer_build "$viewer_sha")/dist/words-cli.js"
  # the public rules-check launcher a buyer's spending limit runs through (evidencebook#1816), from the evidencebook checkout
  act=$(gobuild "$([[ -f "$eb/plugin/go/go.mod" ]] && echo "$eb/plugin/go" || echo "$eb/capsulectl")" capsulectl-actionstate "$eb_sha" ./cmd/capsulectl-actionstate)
  # capsule-evidence#963 moved the standard_history card check out of capsulectl: `verify --history` finds it only in a
  # capsulectl-book launcher under a trusted root, ~/.local/lib/capsulectl/plugins, never CAPSULECTL_PLUGIN_ROOTS. The tests
  # run with a HOME of their own, like CI's clean runner, holding the launcher built from this commit.
  # Two launchers declaring the token make it unusable (capsule-evidence's discoverHistoryCheckers), and the system root
  # cannot be given another HOME: a capsulectl-book there fails the job here, naming it, instead of NOT_ACCEPTED in a test.
  [[ ! -e /usr/local/lib/capsulectl/plugins/capsulectl-book ]] ||
    { echo "check.sh: /usr/local/lib/capsulectl/plugins/capsulectl-book is installed beside the one this run builds; two launchers that declare the history check make it unusable. Remove it for this run." >&2; return 1; }
  home=$(mktemp -d "$tmp/ard-home.XXXX")
  mkdir -p "$home/.local/lib/capsulectl/plugins"
  # the trust walk refuses a group- or other-writable directory (skills.yml's ard-demo job does the same, evidencebook#2094)
  chmod 755 "$home/.local" "$home/.local/lib" "$home/.local/lib/capsulectl" "$home/.local/lib/capsulectl/plugins"
  install -m 755 "$(gobuild "$eb/report/go" capsulectl-book "$eb_sha" ./cmd/capsulectl-book)" "$home/.local/lib/capsulectl/plugins/capsulectl-book"
  py=$(venv ard cryptography pyyaml rfc8785 "mcp==2.3.0" "dns-aid==0.28.1" "agent-action-capsule==0.27.0" "scitt-cose==0.8.0" pytest pytest-xdist)
}

# ard-demo's tests but the end-to-end one, as skills.yml's ard-demo job runs them first.
# worksteal, not loadfile: by file, test_setup.py and the other long files each ran on one worker while the rest idled
# (actionstate#3850).
job_ard_demo_unit() {
  # The tests' directory as a variable, for the same reason as in job_tau2_live.
  local eb ce deal core act home py vm words t=examples/ard/tests
  ard_setup
  (($#)) || set -- "$t" --ignore "$t/test_e2e.py" --ignore "$t/test_e2e_b.py"
  # capsule-evidence's UCP reader at this checkout's test/interop pin, as skills.yml's ard-demo job builds it (actionstate#2175)
  (cd test/interop && go build -o "$home/ucp-link" ./ucp-link)
  UCP_LINK_READER="$home/ucp-link" HOME="$home" ARD_VIEWER_MAIN="$vm" ARD_TEST_VIEWER_WORDS="$words" ARD_EVIDENCEBOOK="$eb" CAPSULE_ENGINE="$ce" CAPSULECTL_ACTIONSTATE="$act" CAPSULECTL_DEAL="$deal" CAPSULECTL="$core" PATH="$py/bin:$PATH" \
    python -m pytest -q --durations=20 -n "$workers" --dist worksteal "$@"
}

job_ard_demo() {
  local eb ce deal core act home cpy py vm words t=examples/ard/tests wdir outs url key ca log anchor_sha got
  ard_setup
  # capsule-anchor main, resolved once for this run (#892): the witness and the countersigner both run this commit.
  anchor_sha=$(main_sha capsule-anchor)
  # Both deals end to end, on a witness this run starts (local_witness), as CI's local leg does. Every
  # host but this machine goes through a proxy on a closed port, so a call that still reaches for the hosted
  # witness fails the run instead of loading it.
  wdir=$(mktemp -d "$tmp/witness.XXXX")
  # The job runs in its own subshell, so this trap fires when the job ends, after its locals are gone: the path is
  # written into it now.
  trap "kill \"\$(cat '$wdir/local-witness/pid' 2>/dev/null)\" 2>/dev/null || true" EXIT
  outs=$(local_witness "$wdir" "$anchor_sha")
  echo "ard-demo: local witness at capsule-anchor $anchor_sha answered /health" >&2
  # The demo's countersigner (examples/ard/countersigner.py), installed here because the end-to-end step below reaches no
  # host but this machine: a new environment in this run's folder, from the same commit and with no uv cache, so
  # nothing an earlier run built or resolved stands in for today's install.
  cpy=$wdir/countersigner
  uv venv -q --python 3.12 "$cpy" >&2
  uv pip install -q --no-cache --python "$cpy/bin/python" \
    "capsule-anchor @ git+https://github.com/action-state-group/capsule-anchor@$anchor_sha" "$eb/python/countersign" >&2
  got=$("$cpy/bin/python" -c 'import json, importlib.metadata as m
print(json.loads(m.distribution("capsule-anchor").read_text("direct_url.json"))["vcs_info"]["commit_id"])')
  [[ "$got" == "$anchor_sha" ]] || { echo "ard-demo: the countersigner installed capsule-anchor $got, not $anchor_sha" >&2; return 1; }
  echo "ard-demo: countersigner at capsule-anchor $got" >&2
  url=$(sed -n 's/^url=//p' <<<"$outs")
  key=$(sed -n 's/^public-key=//p' <<<"$outs")
  ca=$(sed -n 's/^ca-bundle=//p' <<<"$outs")
  log=$(sed -n 's/^log=//p' <<<"$outs")
  HOME="$home" ARD_E2E=1 ARD_VIEWER_MAIN="$vm" ARD_TEST_VIEWER_WORDS="$words" ARD_EVIDENCEBOOK="$eb" CAPSULE_ENGINE="$ce" CAPSULECTL_ACTIONSTATE="$act" CAPSULECTL_DEAL="$deal" PATH="$py/bin:$PATH" \
    CAPSULECTL="$core" ARD_COUNTERSIGN_PYTHON="$cpy/bin/python" \
    ARD_E2E_WITNESS_URL="$url" ARD_E2E_WITNESS_KEY="$key" SSL_CERT_FILE="$ca" \
    HTTPS_PROXY=http://127.0.0.1:9 HTTP_PROXY=http://127.0.0.1:9 https_proxy=http://127.0.0.1:9 http_proxy=http://127.0.0.1:9 \
    NO_PROXY=localhost,127.0.0.1 no_proxy=localhost,127.0.0.1 \
    python -m pytest -v -n 2 --dist loadfile "$t/test_e2e.py" "$t/test_e2e_b.py"
  # the hosted seller's restore between its two stamp phases, on the same witness (evidencebook#1765)
  HOME="$home" ARD_EVIDENCEBOOK="$eb" CAPSULE_ENGINE="$ce" CAPSULECTL_DEAL="$deal" PATH="$py/bin:$PATH" \
    ARD_E2E_WITNESS_URL="$url" ARD_E2E_WITNESS_KEY="$key" SSL_CERT_FILE="$ca" \
    python -m pytest -v -rs "$t/../hosted/tests/test_two_phase.py"
  # The run stamped on this witness, not on none (capsule-anchor's ci/local-witness/check does the same in CI).
  grep -qE '"POST /checkpoints HTTP/[0-9.]+" 2[0-9][0-9]' "$log" || { cat "$log" >&2; echo "ard-demo: the local witness took no stamp" >&2; return 1; }
  # How many checkpoints the run sent, all to this witness (evidencebook-skills#453): the hosted one gets none.
  echo "ard-demo: the local witness answered $(grep -cE '"POST /checkpoints HTTP/' "$log") POST /checkpoints"
}

# skills.yml's add-only rule on what a push sends: the commits since the merge base with origin/main (a pull
# request's base), as CI compares its base with the pull request's head. A published contract
# (compiler/contracts/<id>/<version>.json) is never modified, deleted or renamed.
job_contracts() {
  local base diff changed
  base=$(git merge-base HEAD origin/main) || { echo "contracts: no merge base with origin/main" >&2; return 1; }
  diff=$(git diff --name-status --no-renames "$base" HEAD -- compiler/contracts/)
  changed=$(grep -v '^A' <<<"$diff" || true)
  if [[ -n "$changed" ]]; then
    echo "A published contract is immutable; publish a new version instead:"
    echo "$changed"
    return 1
  fi
  echo "compiler/contracts/: additions only"
}

# neutrality-skills.yml: the scan with the scanner origin/main holds (CI runs the base branch's scanner on a pull request's
# files as data, so a branch's own edit to the scanner never judges itself), after that scanner's self-test. The term
# list is the repository secret NEUTRALITY_TERMS, which this public repository does not hold: it is read from the
# file $NEUTRALITY_TERMS_FILE (default ~/.config/evidencebook-skills/neutrality-terms.json, the secret's JSON) and
# given to the scanner process alone. Without that file the scan is reported NOT RUN in the summary, never a pass.
job_neutrality() {
  local py scanner trusted terms=${NEUTRALITY_TERMS_FILE:-$HOME/.config/evidencebook-skills/neutrality-terms.json}
  py=$(venv bare)
  scanner=$tmp/neutrality_scan_skills.py
  # the base's scanner; until the first change that adds it is on main, this tree's own runs its self-test only (it is never
  # given a term list: a scanner nobody has reviewed does not read the real terms)
  trusted=1
  git show origin/main:.github/neutrality_scan_skills.py >"$scanner" 2>/dev/null || { trusted=0; cp .github/neutrality_scan_skills.py "$scanner"; }
  env -u NEUTRALITY_TERMS "$py/bin/python" "$scanner" --self-test  # never with a term list from the caller's environment
  if [[ "$trusted" = 0 ]]; then
    echo "the scan NOT RUN: origin/main holds no scanner yet (only the self-test ran)" | tee "$tmp/neutrality.note"
    return 0
  fi
  if [[ ! -f "$terms" ]]; then
    # The summary line carries it too (a job's note file), so the run's last lines say the scan did not run.
    echo "the scan NOT RUN: no term list at $terms (to run it, ask a maintainer of this repository for the list as JSON and save it there; the Actions secret cannot be read back)" | tee "$tmp/neutrality.note"
    return 0
  fi
  NEUTRALITY_TERMS=$(<"$terms") NEUTRALITY_REVEAL=true "$py/bin/python" "$scanner" .
}

job_release_set() {  # skills.yml's release-set job: this repository against the release set it pins (evidencebook-skills#1150)
  bash examples/ard/release_set.sh pins
}

job_admission_engine() {
  local ref ce py req
  ref=$(main_sha capsule-engine)
  ce=$(engine "$ref")
  req=$(req_venv)
  py=$(venv "$req" -r scripts/skills-requirements.txt)
  CAPSULE_ENGINE="$ce" CAPSULE_ENGINE_REF="$ref" PATH="$py/bin:$PATH" python -m unittest test_pack_schema.RealAdmissionEngine -v
}

job_live_engine() {
  local ref eng py req
  ref=$(main_sha capsule-engine)
  eng=$(venv "engine-py-${ref:0:12}" "git+file://$root@${ref}#subdirectory=engine/python")
  req=$(req_venv)
  py=$(venv "$req" -r scripts/skills-requirements.txt)
  CAPSULE_LIVE_ENGINE="$eng/bin/capsule-engine-py" CAPSULE_ENGINE_PY_REF="$ref" PATH="$py/bin:$PATH" python -m unittest test_pack_schema.RealLiveEngine -v
}

# capsule-evidence's capsulectl and evidencebook's capsulectl-book, built as skills.yml's jobs build them: prints
# "<ctl> <plugin roots> <this checkout>". The pack compiler and report.sh ask its `book report check-wording`
# (evidencebook#1786), so the unit tests need it too.
build_capsulectl() {
  local eb_ref eb ctl book roots
  eb_ref=$(main_sha evidencebook)
  eb=$(checkout evidencebook "$eb_ref")
  ctl=$(ctl_build)
  book=$(gobuild "$eb/report/go" capsulectl-book "$eb_ref" ./cmd/capsulectl-book)
  roots=$(plugin_root "capsulectl-book=$book")
  printf '%s %s %s\n' "$ctl" "$roots" "$root"
}

job_report_grades() {
  local cli ctl roots py
  read -r ctl roots cli < <(build_capsulectl)
  bash judge/install-capsulectl-plugins.sh root "$cli" "$ctl" "$roots" >&2  # the plugins that were capsule-cli's, as skills.yml's job installs them (#1218)
  local eb_ref deal
  eb_ref=$(main_sha evidencebook)
  deal=$(gobuild "$(checkout evidencebook "$eb_ref")/deal/go" capsulectl-deal "$eb_ref" ./cmd/capsulectl-deal)
  cp "$deal" "$roots/capsulectl-deal"  # the airline skills name its commands (actionstate#3183)
  py=$(venv report pyyaml rfc8785)
  CAPSULECTL="$ctl" CAPSULECTL_PLUGIN_ROOTS="$roots" PATH="$py/bin:$PATH" bash judge/tests/fresh_env_report.sh
  CAPSULECTL="$ctl" CAPSULECTL_PLUGIN_ROOTS="$roots" PATH="$py/bin:$PATH" bash judge/tests/fresh_env_deals.sh
  # the sealed Result tests and the contract-validate tests (the unit job has no capsulectl, #1032), a skip failing the job (#851), in a scripts/skills-requirements.txt environment (the full unit job's adds pytest)
  py=$(engine_venv "$(req_venv)" -r scripts/skills-requirements.txt)
  local engine
  engine=$(engine "$(main_sha capsule-engine)")
  CAPSULECTL="$ctl" CAPSULECTL_PLUGIN_ROOTS="$roots" CAPSULE_ENGINE="$engine" PATH="$py/bin:$PATH" SKILL_COMMANDS_CAPSULECTL="$ctl" \
    python judge/tests/run_no_skip.py test_skill_tree.AirlineSkillCapsulectl test_result_v0.SealedByCapsulectl test_run_case_set_sealed.RegradesSealed \
    test_run_case_set_sealed.InformationalPackSealed test_run_case_set_sealed.InformationalPageStepB \
    test_skill_action.AgainstCapsulectl test_report_wording.RealCapsulectlWording \
    test_report_wording.CommittedSettlementPack.test_capsulectl_accepts_it \
    test_evidence_contract.SchemaValid.test_capsulectl_contract_validate_accepts_every_compiled_contract \
    test_evidence_contract.SchemaValid.test_capsulectl_refuses_a_contract_with_a_status \
    test_live_pack.LiveFixtures.test_capsulectl_contract_validate_accepts_the_compiled_contracts
}

# The obligations report's four jobs, one per part of skills.yml's obligations-report-part (#817, #830): their four
# scripts in series took longer than 10 minutes. Each script's own time is printed, so a slow job names it (#817).
timed() { local from=$SECONDS rc=0; "$@" || rc=$?; echo "$2 took $((SECONDS - from)) s"; return "$rc"; }

# book_tools: sets ctl, roots and py, the capsulectl and book plugin built from current main and a bare venv.
book_tools() {
  local eb_ref book
  eb_ref=$(main_sha evidencebook)
  ctl=$(ctl_build)
  book=$(gobuild "$(checkout evidencebook "$eb_ref")/report/go" capsulectl-book "$eb_ref" ./cmd/capsulectl-book)
  roots=$(plugin_root "capsulectl-book=$book")
  bash judge/install-capsulectl-plugins.sh root "$root" "$ctl" "$roots" >&2  # the plugins that were capsule-cli's (#1218)
  py=$(venv bare)
}

job_obligations_report() {
  local ctl roots py
  book_tools
  CAPSULECTL="$ctl" CAPSULECTL_PLUGIN_ROOTS="$roots" PATH="$py/bin:$PATH" timed bash judge/tests/fresh_env_obligations.sh
  # both cron skills end to end on case books, and report.sh's judged path over what they sealed (#833)
  CAPSULECTL="$ctl" CAPSULECTL_PLUGIN_ROOTS="$roots" PATH="$py/bin:$PATH" timed bash judge/tests/fresh_env.sh
}

job_obligations_outcomes() {
  local ctl roots py
  book_tools
  CAPSULECTL="$ctl" CAPSULECTL_PLUGIN_ROOTS="$roots" PATH="$py/bin:$PATH" timed bash judge/tests/fresh_env_outcomes.sh
}

job_obligations_guide() {
  local py
  py=$(venv bare)
  # examples/quickstart/RUNBOOK.md as written, both packs (#748), on a setup.sh --main set-up of its own (#1007): it
  # resolves and prints the mains itself, and takes the commit of this checkout's HEAD, so uncommitted files do not count
  CI=1 PATH="$py/bin:$PATH" timed bash judge/tests/quickstart_guide.sh --main --part airline
}

job_obligations_guide_eu() {
  local py
  py=$(venv bare)
  CI=1 PATH="$py/bin:$PATH" timed bash judge/tests/quickstart_guide.sh --main --part eu
}

job_terms_studio_v1() {
  local eb_ref eb ctl deal roots py
  eb_ref=$(main_sha evidencebook)
  eb=$(checkout evidencebook "$eb_ref")
  ctl=$(ctl_build)
  deal=$(gobuild "$eb/deal/go" capsulectl-deal "$eb_ref" ./cmd/capsulectl-deal)
  roots=$(plugins "capsulectl-deal=$deal")
  py=$(venv "$(req_venv)" -r scripts/skills-requirements.txt)
  # the Studio on a real x-deal-v1 replay store (#958); a skip fails the job
  STUDIO_V1_EVIDENCEBOOK="$eb" CAPSULECTL="$ctl" CAPSULECTL_PLUGIN_ROOTS="$roots" PATH="$py/bin:$PATH" \
    python judge/tests/run_no_skip.py test_terms_studio.V1ReplayStore
  # the backfill-only vectors copy equals capsule-viewer main's, a skip failing the job (evidencebook-skills#1235)
  BACKFILL_VECTORS_VIEWER_ROOT="$(checkout capsule-viewer "$(main_sha capsule-viewer)")" PATH="$py/bin:$PATH" \
    python judge/tests/run_no_skip.py test_terms_studio.BackfillOnlyVectors.test_the_copy_is_the_owners_current_file
  # the Studio page drawn by capsule-viewer's main, as CI builds it (#1038)
  CAPSULE_VIEWER="$(viewer_build "$(main_sha capsule-viewer)")" PATH="$py/bin:$PATH" \
    python judge/tests/run_no_skip.py test_terms_studio_page.Page
}

# tau2_setup: the binaries tau2-live's two jobs use, built from capsule-evidence's, evidencebook's and capsule-engine's main
# (evidencebook-skills#513; the commits are printed), capsulectl and capsule-engine on PATH and the plugin root in the
# caller's local roots.
tau2_setup() {
  local ce ctl deal book bin eb_sha
  eb_sha=$(main_sha evidencebook)
  ce=$(engine "$(main_sha capsule-engine)")
  ctl=$(ctl_build)
  deal=$(gobuild "$(checkout evidencebook "$eb_sha")/deal/go" capsulectl-deal "$eb_sha" ./cmd/capsulectl-deal)
  book=$(gobuild "$(checkout evidencebook "$eb_sha")/report/go" capsulectl-book "$eb_sha" ./cmd/capsulectl-book)
  roots=$(plugins "capsulectl-deal=$deal" "capsulectl-book=$book")
  bin=$(mktemp -d "$tmp/tau2-bin.XXXX")
  ln -sf "$ctl" "$bin/capsulectl"
  ln -sf "$ce" "$bin/capsule-engine"
  PATH="$bin:$PATH"
}

# tau2-live's unit tests, as skills.yml's tau2-live job runs them first.
job_tau2_live_unit() {
  local roots
  tau2_setup
  (cd examples/tau2-live && uv run --group dev pytest -q tests)
}

job_tau2_live() {
  # The tests' directory as a variable: judge/tests/test_scripts.py takes a literal
  # path under tests/ in scripts/ for a citation of this repository's tests/.
  local roots t=examples/tau2-live/tests
  tau2_setup
  (
    cd examples/tau2-live
    CAPSULECTL_PLUGIN_ROOTS="$roots" uv run python "$root/$t/e2e_scripted.py" "$tmp/tau2-live"
    CAPSULECTL_PLUGIN_ROOTS="$roots" python3 "$root/$t/e2e_range.py" "$tmp/tau2-range"
  )
}

# demo_homes JOB: export the demo's folders (DEMO_HOMES in the demo tests' conftest), each a fresh, empty one under
# $tmp/homes/JOB, which the EXIT trap removes with the rest of $tmp. The person's own (~/.config/ard-commerce-demo, a
# seeded one on a laptop, never on CI; ~/ard-demo) are never read or written by a job (evidencebook-skills#357).
demo_homes() {
  local var d
  for var in ARD_HOME ARD_GOOSE_ROOT ARD_TESTBED ARD_ACP_PREFIX ARD_CAPSULE_ANCHOR ARD_DEMO_DIR ARD_GOOSE_USERDATA; do
    d=$tmp/homes/$1/$var
    mkdir -p "$d"
    export "$var=$d"
  done
}

# leaks DIR: the names a job left in its own TMPDIR (evidencebook-skills#610), on one line, but what tools keep there by
# design and the removal of $tmp takes with the rest: pytest's base temp folder (pytest-of-USER, its last 3 runs), uv's
# lock (uv-HASH.lock) and Node's compile cache (node-compile-cache).
leaks() {
  local e names=()
  for e in "$1"/* "$1"/.[!.]* "$1"/..?*; do
    [[ -e "$e" || -L "$e" ]] || continue
    case ${e##*/} in
      pytest-of-* | uv-*.lock | node-compile-cache) ;;
      *) names+=("${e##*/}") ;;
    esac
  done
  ((${#names[@]} == 0)) || echo "${names[*]}"
}

# Every job starts at once, so the check takes as long as its slowest job, not the sum of all
# (evidencebook-skills#419). Each runs in its own process group (set -m), writing its own log; a job's log is
# printed whole when it ends, with its pass or FAIL line, so two jobs' output never interleave. Ending the script
# (a failure of its own, Ctrl-C, a kill) stops every job's group, the processes a job started included.
failed=()
declare -A pid_of=() start_of=() result=()
# stop_jobs: TERM to each running job's process group (ard-demo's witness, started with nohup, is in its group too),
# up to 10 seconds for the groups to go, then KILL to what is left; only then is $tmp, which the jobs read, removed.
stop_jobs() {
  local p i alive
  ((${#pid_of[@]})) || return 0
  for p in "${pid_of[@]}"; do kill -TERM -- "-$p" 2>/dev/null || true; done
  for ((i = 0; i < 100; i++)); do
    alive=0
    for p in "${pid_of[@]}"; do kill -0 -- "-$p" 2>/dev/null && alive=1; done
    ((alive)) || return 0
    sleep 0.1
  done
  for p in "${pid_of[@]}"; do kill -KILL -- "-$p" 2>/dev/null || true; done
}
trap 'stop_jobs; rm -rf "$tmp"; rmdir "$parent" 2>/dev/null || true' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
set -m
for job in "${jobs[@]}"; do
  why=$(skip "$job")
  if [[ -n "$why" ]]; then
    result[$job]="skipped ($why)"
    continue
  fi
  start_of[$job]=$SECONDS
  # errexit inside the job: a job is a function run with `set -e`, as when the jobs ran one by one.
  mkdir "$tmp/jobtmp/$job"
  (set -e; demo_homes "$job"; export TMPDIR="$tmp/jobtmp/$job/"; "job_${job//-/_}") </dev/null >"$tmp/$job.log" 2>&1 &
  pid_of[$job]=$!
done
set +m
printf 'check.sh: running %s at once\n' "${!pid_of[*]}"
while ((${#pid_of[@]})); do
  ended=()
  for job in "${!pid_of[@]}"; do
    kill -0 "${pid_of[$job]}" 2>/dev/null || ended+=("$job")
  done
  if ((${#ended[@]} == 0)); then
    # The next job to end, whichever it is (bash 4.4's wait -n takes no job list; this script starts no others).
    wait -n || true
    continue
  fi
  for job in "${ended[@]}"; do
    set +e
    wait "${pid_of[$job]}"
    rc=$?
    set -e
    unset "pid_of[$job]"
    left=$(leaks "$tmp/jobtmp/$job")
    if ((rc == 0)) && [[ -z "$left" ]]; then status=pass; else status=FAIL; failed+=("$job"); fi
    result[$job]=$(printf '%s  %ds' "$status" $((SECONDS - start_of[$job])))
    [[ ! -s "$tmp/$job.note" ]] || result[$job]+=" ($(<"$tmp/$job.note"))"
    [[ -z "$left" ]] || result[$job]+=" (left in its TMPDIR: $left)"
    printf '\n=== %s\n' "$job"
    cat "$tmp/$job.log"
    printf '=== %s: %s\n' "$job" "${result[$job]}"
  done
  if ((light && !keep_going && ${#failed[@]} && ${#pid_of[@]})); then
    stop_jobs
    for job in "${!pid_of[@]}"; do
      wait "${pid_of[$job]}" 2>/dev/null || true
      result[$job]="stopped (${failed[0]} failed; --keep-going runs them all)"
    done
    pid_of=()
  fi
done
# The gate (bin/asg-gate) counts a run until its process group ends. A gated run's prune therefore goes to a group of
# its own, so the run's place is free while files are deleted (actionstate#3811). The prune keeps this run's lease
# locked, and writes to prune.log in the cache: nothing of it holds the run's output open.
prune_log=$deps/prune.log
if [[ -n "${ASG_GATE_TICKET:-}" && ! -L "$deps" && ! -L "$prune_log" ]]; then
  set -m
  (unset TMPDIR; prune_cache) </dev/null >>"$prune_log" 2>&1 &
  set +m
  disown
  echo "check.sh: the cache is pruned after this run (log: $prune_log)"
else
  prune_cache
fi
printf '\n'
for job in "${jobs[@]}"; do printf '%-22s %s\n' "$job" "${result[$job]}"; done
left=$(leaks "$tmp/tmp")
if [[ -n "$left" ]]; then
  printf 'check.sh: its steps outside the jobs left in TMPDIR: %s\n' "$left" >&2
  failed+=("(outside the jobs)")
fi
if ((${#failed[@]})); then
  # the failing tests last, where the reader looks
  ((!light)) || for job in "${failed[@]}"; do
    [[ -f "$tmp/$job.log" ]] || continue
    grep -E '^(--- FAIL|FAIL|FAILED|ERROR)|^not ok|\.py::[^ ]+ FAILED|\.\.\. FAIL(ED)?$' "$tmp/$job.log" | tail -n 40 | sed "s/^/$job: /" >&2 || true
  done
  printf 'check.sh: FAILED: %s\n' "${failed[*]}" >&2
  exit 1
fi
if [[ -s "$tmp/neutrality.note" ]]; then
  echo "check.sh: all jobs passed; NOT RUN: neutrality's scan ($(<"$tmp/neutrality.note"))"
else
  echo "check.sh: all jobs passed"
fi
