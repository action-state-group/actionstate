#!/usr/bin/env bash
# examples/quickstart/RUNBOOK.md, run as it is written, for both packs (evidencebook-skills#748): a book and its
# one-book store (no window, #842), the 50 tau2 conversations on the day they were recorded, backfilled
# into one case book each, the airline pack compiled from its source, then judge/run_case_set.py over the case
# shelf for the airline outcomes pack (all 50) and the EU AI Act obligations pack (one person's five, until
# evidencebook#1216), mock judge. Each page must verify (VALID, 0 unsupported claims) and is read in a headless
# Chrome for its case lines and its could-not-decide / could-not-be-checked wording.
#
#   judge/tests/quickstart_guide.sh [LOG_FILE]
#   judge/tests/quickstart_guide.sh --main [LOG_FILE]
#   either form, then --part airline|eu (before LOG_FILE): the set-up and backfill, then the airline pack alone (with step 3's
#   compile) or the EU pack alone (its report, the weekly check, the rated report). CI and scripts/skills-check.sh run the
#   two parts as two jobs, so neither takes 10 minutes (actionstate#2710); with no --part, both run.
#
# --main (evidencebook-skills#1007) first sets up from the runbook's own set-up, `setup.sh --main`, in this run's HOME,
# then runs the guide from the checkout it made, with the capsulectl and plugin it built from current main (no CAPSULECTL
# is taken). It also reads each page for the current design: Technical details' three sections, the case-set notice, and
# on the airline pages each conversation drawn once. It needs Go, Node, npm and gh signed in. QUICKSTART_SETUP (the
# first-stage setup.sh), QUICKSTART_REPO_URL and QUICKSTART_REF default to this checkout and its HEAD commit.
# With CI set (CI, and scripts/skills-check.sh's two calls) evidencebook is built from that HEAD too; a hand run without
# CI builds it from the latest main, which is how to test main (actionstate#3317).
#
# Environment:
#   CAPSULECTL   a capsulectl binary that loads the capsulectl-book plugin (required; CAPSULECTL_PLUGIN_ROOTS names the
#                plugin's folder when it is not on a default root). The book plugin must carry case sets (evidencebook#1210).
#   CHROME       a Chrome to draw the pages (default: the usual places); none is NOT RUN and fails the run
#
# The judge is the mock backend, so no model reads a conversation and no key or network call is used.
set -euo pipefail

MAIN=0
if [[ "${1:-}" == --main ]]; then MAIN=1; shift; fi
PART=all
if [[ "${1:-}" == --part ]]; then
  PART=${2:-}
  [[ "$PART" == airline || "$PART" == eu ]] || { echo "--part takes airline or eu" >&2; exit 2; }
  shift 2
fi
CTL=${CAPSULECTL:-}
[[ "$MAIN" == 1 || -n "$CTL" ]] || { echo "set CAPSULECTL to a capsulectl that loads the capsulectl-book plugin" >&2; exit 1; }
REPO=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
RESULTS=$REPO/examples/airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json
PERSON=sophia_silva_7557

t=${TMPDIR:-/tmp}
work=$(mktemp -d "${t%/}/fresh-env.XXXXXX")  # no "//": capsulectl names a plugin's path cleaned, and --main compares it
# BEGIN work-dir cleanup (checked by judge/tests/test_fresh_env_cleanup.sh)
# This run's own folder, the default log inside it included, is removed on every exit path (success, failure, INT, TERM, HUP).
# Signal the process group, as Ctrl-C does: bash runs a trap only when its current foreground command ends, so a signal to the shell alone waits for it.
# KEEP_WORK=1 keeps it and prints its path; pass LOG_FILE to keep the log without the folder.
# Before it removes the folder it closes stdout and stderr and waits (at most TEE_WAIT_TENTHS tenths of a second, default 100) for the tee
# that holds the log, so a caller reading the log after the script returns sees all of it (#2148); a tee still running then is reported and a
# would-be success becomes exit 1.
exec 3>&2
cleanup_work() { # [STATUS], default the status the shell is exiting with
  local rc=${1:-$?}
  trap '' INT TERM HUP # ignored, not reset: a signal landing now must not kill the cleanup (#1022)
  trap - EXIT
  if [[ -n "${tee_pid:-}" ]]; then
    exec >&- 2>&- # tee sees end of input; this function's own messages go to fd 3
    local waited=0 limit=${TEE_WAIT_TENTHS:-100}
    if [[ $limit =~ ^[0-9]+$ ]]; then limit=$((10#$limit)); else limit=100; fi # a bad value must not abort the cleanup under set -e; 08 is decimal
    while kill -0 "$tee_pid" 2>/dev/null && ((waited < limit)); do
      sleep 0.1 || break # a failing sleep must not abort the cleanup either: the timeout check below still runs
      waited=$((waited + 1))
    done
    if kill -0 "$tee_pid" 2>/dev/null; then
      printf 'cleanup: the log is incomplete, tee still running\n' >&3 || true
      ((rc != 0)) || rc=1
    fi
  fi
  if [[ "${KEEP_WORK:-}" == 1 ]]; then
    printf 'KEEP_WORK=1: kept %s\n' "$work" >&3 || true
  else
    chmod -R u+w "$work" 2>/dev/null || true # the Go module cache is read-only
    rm -rf "$work" || printf 'cleanup: could not remove %s\n' "$work" >&3 || true
  fi
  exit "$rc"
}
trap cleanup_work EXIT
trap 'cleanup_work 130' INT
trap 'cleanup_work 143' TERM
trap 'cleanup_work 129' HUP
# END work-dir cleanup
log=${1:-$work/quickstart-guide.log}
# tee ignores INT and TERM so a signal to the process group does not close the pipe before the cleanup trap has run (a write to it would be SIGPIPE)
exec > >(trap "" INT TERM HUP; exec tee "$log") 2>&1
tee_pid=$!
step() { printf '\n== %s ==\n(%s s into the run)\n' "$*" "$SECONDS"; }
fail() { printf 'QUICKSTART-GUIDE: FAIL -- %s\n' "$*"; exit 1; }

if [[ "$MAIN" == 1 ]]; then
  # taken while HOME is still the caller's: the sign-in gh checks, and Go's caches, so the build downloads nothing twice
  GH_TOKEN=${GH_TOKEN:-$(gh auth token)} || fail "gh is not signed in (setup.sh --main needs it)"
  export GH_TOKEN
  GOMODCACHE=$(go env GOMODCACHE) GOCACHE=$(go env GOCACHE)
  export GOMODCACHE GOCACHE
fi
umask 022  # capsulectl refuses a plugin installed under a folder the group can write, this run's HOME included
export HOME=$work/home XDG_CONFIG_HOME=$work/home/.config
mkdir -p "$XDG_CONFIG_HOME"
# BEGIN CI main source (checked by judge/tests/test_quickstart_guide_source.py)
# In CI the pages are drawn by the commit under test (actionstate#3246): setup.sh --main builds evidencebook from
# QUICKSTART_ORG_URL's main, so give it a repository whose main is the checked-out HEAD. Otherwise a pull request is
# checked with its own script against the latest main's viewer, and a sentence changed on main fails it.
if [[ "$MAIN" == 1 && -n "${CI:-}" && -z "${QUICKSTART_ORG_URL:-}" ]]; then
  export QUICKSTART_ORG_URL=$work/org
  git init -q --bare "$work/org/evidencebook"
  git -C "$work/org/evidencebook" symbolic-ref HEAD refs/heads/main
  git -C "$work/org/evidencebook" config receive.shallowUpdate true  # CI's checkout is shallow
  git -C "$REPO" push -q "$work/org/evidencebook" HEAD:refs/heads/main
fi
# END CI main source
if [[ "$MAIN" == 1 ]]; then
  step "step 1: setup.sh --main"
  unset CAPSULECTL CAPSULECTL_PLUGIN_ROOTS
  TMPDIR=$work QUICKSTART_DIR=$HOME/outcome-report QUICKSTART_REPO_URL=${QUICKSTART_REPO_URL:-$REPO} QUICKSTART_REF=${QUICKSTART_REF:-$(git -C "$REPO" rev-parse HEAD)} \
    /bin/bash "${QUICKSTART_SETUP:-$REPO/examples/quickstart/setup.sh}" --main </dev/null 2>&1 | tee "$work/setup.out" \
    | while IFS= read -r line; do printf '[%4ss] %s\n' "$SECONDS" "$line"; done >"$work/setup.timed" \
    || { cat "$work/setup.timed"; fail "setup.sh --main stopped"; }
  cat "$work/setup.timed"  # each line with the second it came, so the set-up's slow step shows in the log (actionstate#2710)
  # the set-up's own lines are not buried in the builds' output, and the development-build line says what it did not check (#1220)
  ! grep -q '^go: downloading ' "$work/setup.out" || fail "setup.sh --main printed go's download lines among its own"
  compgen -G "$work/evidencebook-setup.*/build.log" >/dev/null || fail "the set-up wrote no build log"  # download lines appear in it only on a cold cache
  [[ $(grep -c "development build (main-.*); the capsulectl version this plugin was built for was not compared with this capsulectl's" "$work/setup.out") == 1 ]] \
    || fail "setup.sh --main did not print the development-build line, once, saying what was not checked"
  unset GH_TOKEN
  cat "$HOME/outcome-report/resolved.txt" || fail "setup.sh --main recorded no commits"
  # the rest of the guide runs from the checkout the set-up made, as a person's does
  REPO=$HOME/outcome-report/evidencebook-skills
  RESULTS=$REPO/examples/airline-data/$(basename "$RESULTS")
  CTL=$HOME/.local/bin/capsulectl
fi
"$CTL" book case --help >/dev/null 2>&1 || fail "$CTL has no \`book case\` (capsulectl-book plugin missing or without case books)"
"$CTL" book case set seal --help >/dev/null 2>&1 || fail "$CTL has no \`book case set seal\` (the plugin predates case sets, evidencebook#1210)"
"$CTL" --version

step "step 2: the checkout's own virtualenv (the guide runs from inside the checkout; so do the profile paths)"
if [[ "$MAIN" == 1 ]]; then
  venv=$REPO/.venv  # the one the set-up made, so a package it missed shows here
else
  venv=$work/venv
  python3 -m venv "$venv" >/dev/null
  "$venv/bin/pip" install --quiet pyyaml rfc8785 jsonschema jevals==0.1.4
fi
export PATH="$venv/bin:$HOME/.local/bin:$PATH"  # as the guide has a person type it: capsule-engine is there
unset CAPSULE_ENGINE  # a person has none set: the run must find the engine the set-up installed
mkdir -p "$work/w"
cd "$work/w"

if [[ "$PART" != eu ]]; then  # part airline
step "step 3: compile the airline pack; the committed compiled/ files must not change"
# --out must be inside the current directory, so this compiles in place from the repository root, as the guide does, and git says whether anything changed
(cd "$REPO" && "$CTL" book pack compile packs/airline-support-outcomes/pack-source.yaml \
  --out packs/airline-support-outcomes/compiled >/dev/null)
git -C "$REPO" diff --exit-code --stat -- packs/airline-support-outcomes/compiled \
  || fail "compiling the unmodified airline pack source changed its committed compiled/ files"
echo "compiled files unchanged"
fi

step "step 6: keys, profile, a store with one book and no window"
"$CTL" key generate --output producer.seed >producer.json
"$CTL" key generate --output checkpoint.seed >checkpoint.json
"$CTL" profile create --name tau2 --type jsonl --jsonl-path ./store \
  --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
  --signing-key-file producer.seed --trusted-key "$(jq -r .public_key producer.json)" \
  --checkpoint-signing-key-file checkpoint.seed --checkpoint-trusted-key "$(jq -r .public_key checkpoint.json)" >/dev/null
"$CTL" book window init --profile tau2 --period none >"$work/window-init.json"
jq -e '.period == "none"' "$work/window-init.json" >/dev/null || fail "book window init did not fix one book with no window: $(cat "$work/window-init.json")"
"$CTL" store init --profile tau2 2>"$work/store-init.err" >/dev/null
if grep -q "window:" "$work/store-init.err"; then fail "store init split the store into windows: $(cat "$work/store-init.err")"; fi

step "step 7: backfill the 50 conversations at their recorded day, one case book each"
python3 "$REPO/examples/quickstart/tau2_reader.py" rows --results "$RESULTS" \
  --no-handoff --out ./tau2 >/dev/null
"$CTL" book backfill run --profile tau2 --case-books --source ./tau2/rows.jsonl >./tau2/pass.json
n=$("$CTL" book case list --profile tau2 | jq '.cases | length')
[[ "$n" -eq 50 ]] || fail "book case list shows $n case books, not 50"
python3 "$REPO/examples/quickstart/tau2_reader.py" cases --plan ./tau2 --pass ./tau2/pass.json >/dev/null
jq -r '.conversations[] | "\(.task_id) \(.book_id)"' ./tau2/plan.json | while read -r task case; do
  "$CTL" book case publish --profile tau2 --case "$case" --request "./tau2/requests/task-$task.json" >/dev/null
done
days=$(jq -r '.conversations[].host_time[:10]' ./tau2/plan.json | sort -u | tr '\n' ' ')
[[ "$days" == "2025-06-05 " ]] || fail "the conversations are on $days, not on the one day the results file records"
n=$("$CTL" book case list --profile tau2 --person "$PERSON" | jq '.cases | length')
[[ "$n" -eq 5 ]] || fail "$PERSON has $n case books, not 5"

CHROME=${CHROME:-}
for c in "$CHROME" "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" google-chrome chromium chrome; do
  if [[ -n "$c" ]] && command -v "$c" >/dev/null 2>&1; then CHROME=$c; break; else CHROME=; fi
done
[[ -n "$CHROME" ]] || fail "page text: NOT RUN (no Chrome; set CHROME), so this is not a pass"

# run_pack NAME SPEC FROM TO COUNT PAYLOADS: the guide's run_case_set.py command (--seal issues the page and checks it), then the
# page as Chrome draws it. FROM and TO are the UTC period; both empty is the whole shelf.
run_pack() {
  local name=$1 spec=$2 from=$3 to=$4 count=$5 payloads=$6
  step "$name: run_case_set.py over $count cases ($from to $to), mock judge, sealed page"
  # The first report of each pack judges and seals eight cases at once and the second EU report one at a time, as the runbook's commands do, so both paths
  # run here. The job's time is mostly one `capsulectl book case publish`
  # process per clause report (#1080, #817, #830).
  local jobs=1; [[ "$name" == *-report ]] && jobs=8
  RUN_CASE_SET_JOBS=$jobs python3 "$REPO/judge/run_case_set.py" --profile tau2 --spec "$spec" \
    --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
    --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" --from "$from" --to "$to" --payloads "$payloads" --seal --capsulectl "$CTL" --out "./$name" \
    >"$work/$name.out" || { tail -n 20 "$work/$name.out"; fail "$name: run_case_set.py did not build the report"; }
  printf '(%s s: run_case_set.py done)\n' "$SECONDS"
  jq -e '.report_build.verdict == "VALID" and .report_build.unsupported_claims == 0 and .report_build.verification == "pass"' \
    "./$name/run.json" >/dev/null || fail "$name: the page did not verify (VALID, 0 unsupported claims)"
  [[ "$(jq '.cases' "./$name/run.json")" -eq "$count" ]] || fail "$name: the run covers $(jq '.cases' "./$name/run.json") cases, not $count"
  [[ "$(jq '.judge_backend' "./$name/run.json")" == '"mock"' ]] || fail "$name: not the mock judge"
  [[ -s "./$name/report.html" ]] || fail "$name: no page handed over"
  # the page is the sealed one (--seal checked it); a changed copy must not match the seal
  "$CTL" book report check --profile tau2 --page "./$name/report.html" >"$work/$name.check" || fail "$name: report check: $(cat "$work/$name.check")"
  jq -e '.page == "match" and (.bundle_verification // .verification) == "VALID"' "$work/$name.check" >/dev/null || fail "$name: report check: $(cat "$work/$name.check")"
  python3 - "./$name/report.html" "$work/$name.tampered.html" <<'PYEOF'
import sys
b = open(sys.argv[1], "rb").read()
open(sys.argv[2], "wb").write(b + b"\n<!-- edited -->")
PYEOF
  rc=0
  "$CTL" book report check --profile tau2 --page "$work/$name.tampered.html" >"$work/$name.check2" 2>/dev/null || rc=$?
  [[ "$rc" -ne 0 ]] || fail "$name: report check exited 0 on an edited copy of the page"
  jq -e '.page == "mismatch"' "$work/$name.check2" >/dev/null || fail "$name: report check on an edited copy did not say mismatch: $(cat "$work/$name.check2")"
  printf '(%s s: page checks done, Chrome dump next)\n' "$SECONDS"
  python3 "$REPO/judge/tests/dump_dom.py" "$CHROME" "file://$work/w/$name/report.html" "$work/chrome-$name" \
    >"$work/$name.dom" 2>"$work/chrome-$name.log" || { tail -n 20 "$work/chrome-$name.log"; fail "$name: Chrome gave no DOM for the page"; }
  [[ -s "$work/$name.dom" ]] || fail "$name: Chrome wrote no DOM for the page"
  printf '(%s s: Chrome dump done)\n' "$SECONDS"
  page_text "$work/$name.dom" >"$work/$name.txt"
  # the calendar draws one day, the one the results file records, with every case on it (#1167)
  dated=$(calendar_days "$work/$name.dom") || fail "$name: the calendar could not be read"
  [[ "$dated" == "$DAY Thursday, June 5 · $count" ]] || fail "$name: the calendar's days and their counts are: ${dated:-none}"
  read -r nb nc < <(carried "./$name/work/bundle.json" "$payloads") || fail "$name: the bundle's case bundles"
  [[ "$nb" -eq "$count" ]] || fail "$name: the bundle holds $nb case bundles, not $count"
  if [[ "$payloads" == none ]]; then
    [[ "$nc" -eq 0 ]] || fail "$name: $nc case bundles carry the conversation text, sealed with --payloads none"
  else
    [[ "$nc" -eq "$count" ]] || fail "$name: the conversation text is in $nc of $count case bundles"
  fi
  c=$({ grep -o "its conversation text is not in this copy" "$work/$name.txt" || true; } | wc -l | tr -d ' ')
  if [[ "$payloads" == none ]]; then
    [[ "$c" -eq "$count" ]] || fail "$name: the page lists $c withheld case lines, not $count"
  else
    [[ "$c" -eq 0 ]] || fail "$name: $c case lines still say the conversation text is not in this copy (payloads $payloads)"
    n=$({ grep -o "case urn:tau2:airline:[^ ]*: its own book, the records of this one conversation, holds [0-9]*" "$work/$name.txt" || true; } | wc -l | tr -d ' ')
    [[ "$n" -eq "$count" ]] || fail "$name: the page lists $n case lines, not $count"
  fi
  [[ "$MAIN" == 0 ]] || page_design "$name" "$count" "$payloads"
}

# page_design NAME COUNT PAYLOADS (--main only): the page as a reader opens it, every toggle open, carries the current
# design: Technical details' three sections for a bundle (capsule-viewer docs/design/sources/technical-details-v15.html;
# its section 3, Terms, is a deal's), the case-set notice, and in each of the COUNT case cards the conversation once
# (capsule-viewer#1081), or with PAYLOADS none its withheld-text line once. Chrome is driven over its debugging pipe,
# since a card's body is built only when it is opened, which --dump-dom cannot do. A read has four outcomes besides a pass:
# a page that was drawn without a case card (status 3), a pipe that failed (4: Chrome closed it or stopped answering, #1227),
# a read with nothing drawn at all (5: Chrome failed or the machine was too loaded, which the read cannot tell) and a drawn
# page with the wrong design. Only the last, and the first when the Chrome logs show no crash, says the page does not carry
# the current design. A 4, a 5 and a card-less page whose logs say Chrome crashed are read again with a fresh profile, up to
# three reads; the verdict then rests on the last read's own evidence, never on an earlier read's log (#1176, #1227).
CHROME_CRASH='Network service crashed or was terminated'
page_design() {
  local dump=$work/chrome-$1.log profile=$work/chrome-design-$1 rc=0 attempt=1 suffix='' crashed=0 logs
  while :; do
    rc=0
    design_read "$@" "$profile$suffix" || rc=$?
    [[ "$rc" -eq 3 || "$rc" -eq 4 || "$rc" -eq 5 ]] || break  # a pass, or a drawn page with the wrong design: no new read helps
    logs=("$profile$suffix.log"); [[ "$attempt" -gt 1 ]] || logs+=("$dump")  # the dump's log belongs to the first read only
    if [[ "$attempt" -eq 1 ]]; then
      chrome_log "$1: the dump's Chrome log" "$dump"
      chrome_log "$1: the design read's Chrome log" "$profile.log"
    else
      chrome_log "$1: the retry's Chrome log (read $attempt)" "$profile$suffix.log"
    fi
    crashed=0; ! grep -qF "$CHROME_CRASH" "${logs[@]}" || crashed=1
    [[ "$rc" -ge 4 || "$crashed" -eq 1 ]] || break  # a page drawn with no card, and no crash: the page's own failing
    [[ "$attempt" -lt 3 ]] || break
    echo "$1: Chrome gave no usable read (or reported a crash), so the page is read again with a fresh profile (read $((attempt + 1)) of 3)"
    attempt=$((attempt + 1)); suffix=-retry; [[ "$attempt" -eq 2 ]] || suffix=-retry2
  done
  if [[ "$rc" -eq 4 || ( "$rc" -ge 3 && "$crashed" -eq 1 ) ]]; then
    fail "$1: Chrome gave no usable read of the page in $attempt reads (the Chrome logs are above); this is a Chrome failure, not a finding about the page"
  fi
  if [[ "$rc" -eq 5 ]]; then
    fail "$1: Chrome's last read (of $attempt) drew nothing and its log shows no crash (the logs are above); the cause is undecided, and it is not a finding about the page"
  fi
  [[ "$rc" -eq 0 ]] || fail "$1: the page does not carry the current design"
  echo "$1 page: current design ($2 case cards, each conversation once)"
}

# chrome_log WHAT FILE: the log's crash lines and its end, printed because the file goes with the run's folder
chrome_log() {
  printf -- '--- %s (%s): crash lines, then its end\n' "$1" "${2##*/}"
  grep -F "$CHROME_CRASH" "$2" || echo "(no crash line)"
  tail -c 2000 "$2"
  printf '\n--- end of %s\n' "$1"
}

# design_read NAME COUNT PAYLOADS PROFILE: one read of the page in a Chrome of its own; status 3 when the page was drawn
# (its Technical details sections are there) with no case card, 4 when Chrome's pipe failed (closed, no answer in time), 5 when
# the read came back with nothing drawn at all
design_read() {
  python3 - "$CHROME" "file://$work/w/$1/report.html" "$4" "$2" "$3" <<'PYEOF'
import json, os, select, subprocess, sys, time

chrome, page, profile, count, payloads = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4]), sys.argv[5]
READ = r"""new Promise(done => {
  const started = Date.now();
  const read = () => {
    for (let pass = 0; pass < 4; pass++)
      for (const d of document.querySelectorAll('#app details'))
        if (!d.open) { d.open = true; d.dispatchEvent(new Event('toggle')); }
    const cards = [...document.querySelectorAll('details[data-case-card]')];
    const heads = document.querySelectorAll('[data-technical-details] h3.td-h');  // drawn after the checks run
    if ((cards.length < COUNT || heads.length < 3 || cards.some(c => !c.querySelector('[data-transcript]'))) && Date.now() - started < 90000)
      return setTimeout(read, 500);
    done({
      cards: cards.length,
      sections: [...heads].map(h => h.textContent.replace(/^\d+/, '')),
      notices: document.querySelectorAll('body > .aac-banner[data-case-set]').length,
      perCard: [...new Set(cards.map(c => [
        c.querySelectorAll('[data-transcript]').length,
        c.querySelectorAll('[data-turn="0"]').length,
        c.querySelectorAll('[data-section="conversation"]').length,
        c.querySelectorAll('[data-case-text-withheld="conversation"]').length].join(' ')))],
    });
  };
  read();
})""".replace("COUNT", str(count))
to_r, to_w = os.pipe()
from_r, from_w = os.pipe()


def wire():  # Chrome reads the pipe on fd 3 and writes on fd 4
    a, b = os.dup(to_r), os.dup(from_w)
    os.dup2(a, 3)
    os.dup2(b, 4)


log = open(profile + ".log", "wb")
deadline = time.monotonic() + 240  # for the whole page: a Chrome that stops answering fails the run, never hangs it


def no_read(why):  # status 4: Chrome's failure, not a finding about the page
    print(why, file=sys.stderr)
    sys.exit(4)


def out_of_time(what):  # the log goes with the run's folder, so its end is printed by the caller
    no_read(f"Chrome did not {what} in time")


proc = subprocess.Popen([chrome, "--headless=new", "--use-mock-keychain", "--password-store=basic", f"--user-data-dir={profile}",
                         "--disable-gpu", "--window-size=1280,2400", "--remote-debugging-pipe"],
                        preexec_fn=wire, close_fds=False, stdout=subprocess.DEVNULL, stderr=log)
os.close(to_r)
os.close(from_w)
buf, sent = b"", 0


def call(method, params, session=None):
    global buf, sent
    sent += 1
    message = {"id": sent, "method": method, "params": params, **({"sessionId": session} if session else {})}
    try:
        os.write(to_w, json.dumps(message).encode() + b"\0")
    except OSError:  # Chrome is gone before it reads the command
        no_read("Chrome closed its debugging pipe before the command")
    while True:
        while b"\0" not in buf:
            left = deadline - time.monotonic()
            if left <= 0 or not select.select([from_r], [], [], left)[0]:
                out_of_time(f"answer {method}")
            chunk = os.read(from_r, 1 << 16)
            if not chunk:
                no_read("Chrome closed its debugging pipe")
            buf += chunk
        raw, buf = buf.split(b"\0", 1)
        got = json.loads(raw)
        if time.monotonic() > deadline:  # events that never stop are no answer either
            out_of_time(f"answer {method}")
        if got.get("id") == sent:
            return got


try:
    target = call("Target.createTarget", {"url": page})["result"]["targetId"]
    session = call("Target.attachToTarget", {"targetId": target, "flatten": True})["result"]["sessionId"]
    while True:  # an evaluation sent while the page is still loading loses its context: ask again
        time.sleep(2)
        got = call("Runtime.evaluate", {"expression": READ, "awaitPromise": True, "returnByValue": True}, session)
        seen = got.get("result", {}).get("result", {}).get("value")
        if seen and seen["cards"]:
            break
        if time.monotonic() > deadline - 100:
            if seen and seen.get("sections"):  # the page was drawn, so a card-less read is a finding about it
                print(f"the page drew no case card: {json.dumps(got)[:500]}", file=sys.stderr)
                sys.exit(3)
            print(f"Chrome drew nothing (no case card and no Technical details section): {json.dumps(got)[:500]}", file=sys.stderr)
            sys.exit(5)
finally:
    proc.kill()
    proc.wait()
# per card: conversation blocks, first turns, separate conversation sections, withheld-text lines
want = {"cards": count, "sections": ["How it was checked", "Every sealed record", "About this file"], "notices": 1,
        "perCard": ["1 0 0 1" if payloads == "none" else "1 1 0 0"]}
if seen != want:
    sys.exit(f"drawn {json.dumps(seen)}, wanted {json.dumps(want)}")
PYEOF
}

# carried BUNDLE PAYLOADS: "<case bundles> <cases whose own first customer message is in the bundle's payload for it>";
# fails if any case bundle was sealed with other payloads than PAYLOADS
carried() {
  python3 - "$1" "$RESULTS" "$2" <<'PYEOF'
import base64, json, re, sys
bundle, results, want = sys.argv[1], sys.argv[2], sys.argv[3]
b = json.load(open(bundle))
payloads = b.get("extensions", {}).get("evidencebook/payloads", {})
sims = {(str(s["task_id"]), int(s.get("trial", 0))): s for s in json.load(open(results))["simulations"]}
cases = [v["agent_input"]["statement"] for v in b["disclosures"].values()
         if isinstance(v, dict) and v.get("agent_input", {}).get("record_type") == "case_bundle"]
carried = 0
for st in cases:
    if st.get("payloads") != want:
        sys.exit(f"{st['case']}: sealed with payloads {st.get('payloads')}, not {want}")
    body = payloads.get(st["bundle_digest"])
    pad = "=" * (-len(body or "") % 4)
    text = (base64.urlsafe_b64decode(body + pad) if "-" in body or "_" in body else base64.b64decode(body + pad)).decode("utf-8", "replace") if body else ""
    task, trial = re.fullmatch(r"urn:tau2:airline:task-(\d+):trial-(\d+)", st["case"]).groups()
    first = next(m["content"] for m in sims[(task, int(trial))]["messages"] if m["role"] == "user" and m.get("content"))[:40]
    if first in text or json.dumps(first)[1:-1] in text:
        carried += 1
print(len(cases), carried)
PYEOF
}

# calendar_days DOMFILE: each day section the calendar draws, as "<ISO date> <date its heading shows> · <its count>",
# "?" for a heading with no count. capsule-viewer's releases count "cases", its main "conversations" (#1174), and a pack's own wording says its noun (the EU pack's "sessions", #1233).
calendar_days() {
  python3 - "$1" <<'PYEOF'
import re, sys
t = re.sub(r"<!--.*?-->|<(script|style)\b[^>]*>.*?</\1>", " ", open(sys.argv[1]).read(), flags=re.S)
days = set()
for day, heading in re.findall(r'<section\b[^>]*\sdata-day-section="([^"]*)"[^>]*>(?:\s*<h3\b[^>]*>(.*?)</h3>)?', t, flags=re.S):
    n = re.search(r"· (\d+) (?:cases?|conversations?|sessions?)\b", heading)
    days.add(f"{day} {heading.split(' · ')[0]} · {n.group(1) if n else '?'}")
print("\n".join(sorted(days)))
PYEOF
}

# page_text DOMFILE: the page's visible text
page_text() {
  python3 - "$1" <<'PYEOF'
import html, re, sys
t = open(sys.argv[1]).read()
t = re.sub(r"<(script|style)[^>]*>.*?</\1>", " ", t, flags=re.S)
print(re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", t))))
PYEOF
}

# every conversation is on the one day the results file records
DAY=2025-06-05

AIRLINE=$REPO/packs/airline-support-outcomes/compiled/compiled.json
EU=$REPO/packs/eu-ai-act-obligations/compiled/compiled.json
if [[ "$PART" != eu ]]; then  # part airline
run_pack airline-report "$AIRLINE" "$DAY" "$DAY" 50 selected
grep -q "Could not decide" "$work/airline-report.txt" || fail "airline report: the page has no could-not-decide tally"
grep -qE "(^|[^0-9])0 (evaluations|rule checks) with an unknown result" "$work/airline-report.txt" || fail "airline report: the page does not say how many evaluations are unknown"
grep -q "of 50" "$work/airline-report.txt" || fail "airline report: the page does not count its 50 conversations"
echo "airline report page: 50 case lines, tallies drawn"

step "step 8c (optional): the page where the holder withheld content"
PATH="$(dirname "$CTL"):$PATH" bash "$REPO/examples/quickstart/withheld_page.sh" ./airline-report ./withheld-report \
  >"$work/withheld.out" 2>&1 || { tail -n 20 "$work/withheld.out"; fail "withheld_page.sh did not build the page"; }
python3 "$REPO/judge/tests/dump_dom.py" "$CHROME" "file://$work/w/withheld-report/report.html" "$work/chrome-withheld" \
  >"$work/withheld.dom" 2>"$work/chrome-withheld.log" || { tail -n 20 "$work/chrome-withheld.log"; fail "withheld page: Chrome gave no DOM"; }
# listed_as_withheld DOM RESULT [COUNT]: every claim the Result marks WITHHELD has its own line on the page, in the
# trust section, and there are exactly COUNT of them when COUNT is given
listed_as_withheld() {
  python3 - "$1" "$2" "${3:-}" <<'PYEOF'
import json, re, sys
def claims(x):
    if isinstance(x, dict):
        if (x.get("presentation") or {}).get("status") == "WITHHELD":
            yield x["id"]
        x = list(x.values())
    if isinstance(x, list):
        for v in x:
            yield from claims(v)
ids = set(claims(json.load(open(sys.argv[2]))))
items = re.findall(r'<li\b[^>]*data-cites="([^"]*)"[^>]*>(.*?)</li>', open(sys.argv[1]).read(), flags=re.S)
listed = {i for i, item in items if "Withheld by the holder" in re.sub(r"<[^>]+>", "", item)}
sys.exit(0 if ids <= listed and sys.argv[3] in ("", str(len(ids))) else f"WITHHELD claims {sorted(ids)}, listed as withheld {sorted(listed)}")
PYEOF
}
# The mock judge can draw no withheld claim on a book (actionstate#3287), so the documented page is held to its
# listing only; the one-record page below always has the same withheld claims, one per judged rule of the pack, and is held to both.
listed_as_withheld "$work/withheld.dom" ./withheld-report/result.json || fail "withheld page: a WITHHELD claim is not listed as withheld"
echo "withheld page: every WITHHELD claim is listed as Withheld by the holder"
PATH="$(dirname "$CTL"):$PATH" bash "$REPO/examples/quickstart/withheld_page.sh" ./airline-report ./withheld-one one-record \
  >"$work/withheld-one.out" 2>&1 || { tail -n 20 "$work/withheld-one.out"; fail "withheld_page.sh one-record did not build the page"; }
python3 "$REPO/judge/tests/dump_dom.py" "$CHROME" "file://$work/w/withheld-one/report.html" "$work/chrome-withheld-one" \
  >"$work/withheld-one.dom" 2>"$work/chrome-withheld-one.log" || { tail -n 20 "$work/chrome-withheld-one.log"; fail "one-record withheld page: Chrome gave no DOM"; }
judged=$(jq '[.clauses[] | select(.tier != "recomputed")] | length' "$REPO/packs/everyday-rules/compiled/compiled.json")
listed_as_withheld "$work/withheld-one.dom" ./withheld-one/result.json "$judged" || fail "one-record withheld page: its WITHHELD claims are missing or not listed"
echo "one-record withheld page: its WITHHELD claims are listed"

step "WRITE-A-RULE.md: the page's own command blocks, as written (evidencebook#3572)"
# The blocks name judge/ from the checkout and checkpoint.json from the folder step 6 ran in: here, with judge linked in.
ln -sfn "$REPO/judge" ./judge
awk '/^```bash$/{f=1;next} /^```$/{f=0} f' "$REPO/examples/quickstart/WRITE-A-RULE.md" >"$work/write-a-rule.sh"
PATH="$(dirname "$CTL"):$PATH" bash -euo pipefail "$work/write-a-rule.sh" >"$work/write-a-rule.out" 2>&1 \
  || { tail -n 20 "$work/write-a-rule.out"; fail "a command of WRITE-A-RULE.md failed"; }
tail -n 1 "$work/write-a-rule.out" | jq -e '.page == "match" and .bundle_verification == "VALID"' >/dev/null \
  || fail "WRITE-A-RULE.md: report check did not print the match the page promises: $(tail -n 1 "$work/write-a-rule.out")"
jq -e '[.claims[].verdict] == ["not_met"]' ./my-report/work/result-v0.json >/dev/null \
  || fail "WRITE-A-RULE.md: the page says one rule check, Not met"
printf '(%s s: WRITE-A-RULE.md done)\n' "$SECONDS"
fi

if [[ "$PART" != airline ]]; then  # part eu
run_pack eu-report "$EU" "$DAY" "$DAY" 50 none
# regrades DIR: the sealed Result's x-human-regrades as "<state> <pairs>"
regrades() { jq -r '."x-human-regrades" | "\(.state) \(.pairs | length)"' "$1/work/result-sealed.json"; }
[[ "$(regrades ./eu-report)" == "none 0" ]] || fail "eu report, sealed before any rating: x-human-regrades is $(regrades ./eu-report), not none"

step "step 9: the weekly blind check on the EU report's week: the sample, then the pause for the person"
rc=0
python3 "$REPO/judge/run_weekly.py" --profile tau2 --spec "$EU" --capsulectl "$CTL" \
  --date 2025-06-05 --out ./eu-weekly >"$work/weekly-sample.json" || rc=$?
[[ "$rc" -eq 3 ]] || { cat "$work/weekly-sample.json"; fail "the weekly sample exited $rc, not 3 (awaiting the person's ratings)"; }
PACKETS=./eu-weekly/week-2025-W23-blind-packets
drawn=$(jq '.drawn' "$work/weekly-sample.json")
n=$(find "$PACKETS" -maxdepth 1 -name '*.json' | wc -l | tr -d ' ')
[[ "$drawn" -gt 0 && "$n" -eq "$drawn" ]] || fail "the sample drew $drawn reports, and $PACKETS holds $n packets"
# Each packet: exactly the fields a reviewer is given (no verdict, rationale, report id or judge pin), each material
# it names a non-empty file inside the packets folder.
python3 - "$PACKETS" "$REPO/judge" <<'PYEOF2' || fail "the blind packets are not what the reviewer is to be given"
import json, pathlib, sys
sys.path.insert(0, sys.argv[2])
from run_weekly import PACKET_FIELDS
folder = pathlib.Path(sys.argv[1]).resolve()
for path in sorted(folder.glob("*.json")):
    packet = json.loads(path.read_text())
    if sorted(packet) != sorted(PACKET_FIELDS):
        sys.exit(f"{path.name}: fields {sorted(packet)}, not {sorted(PACKET_FIELDS)}")
    for key in ("rubric", "policy", "booking_db"):
        material = (folder / packet[key]).resolve()
        if not material.is_relative_to(folder) or not material.is_file() or material.stat().st_size == 0:
            sys.exit(f"{path.name}: {key} {packet[key]!r} is not a non-empty file in the packets folder")
if not (folder / "materials" / "README.md").stat().st_size:
    sys.exit("materials/README.md is empty")
PYEOF2
# The same command again draws nothing: it reads the sealed sample and writes the same packets (the guide says so).
before=$(cd "$PACKETS" && find . -type f | sort | xargs shasum -a 256)
rc=0
python3 "$REPO/judge/run_weekly.py" --profile tau2 --spec "$EU" --capsulectl "$CTL" \
  --date 2025-06-05 --out ./eu-weekly >"$work/weekly-again.json" || rc=$?
[[ "$rc" -eq 3 ]] || { cat "$work/weekly-again.json"; fail "the weekly sample run again exited $rc, not 3"; }
jq -e --slurpfile a "$work/weekly-sample.json" '.sample_manifest == $a[0].sample_manifest and .sample_manifest_reused' \
  "$work/weekly-again.json" >/dev/null || fail "the weekly sample run again did not reuse the sealed sample"
[[ "$(cd "$PACKETS" && find . -type f | sort | xargs shasum -a 256)" == "$before" ]] || fail "the weekly sample run again changed the packets"
# The person's ratings: judge/tests/stub_rater.py stands in for them here, as in judge/tests/fresh_env.sh; the guide has a person rate.
python3 "$REPO/judge/tests/stub_rater.py" "$PACKETS" >./eu-ratings.json
[[ "$(jq length ./eu-ratings.json)" -eq "$drawn" ]] || fail "the ratings file rates $(jq length ./eu-ratings.json) packets, not $drawn"
python3 "$REPO/judge/run_weekly.py" --profile tau2 --spec "$EU" --capsulectl "$CTL" \
  --date 2025-06-05 --out ./eu-weekly --ratings ./eu-ratings.json --rater-ref demo-model-session \
  --rater-role "demo rater (a model session)" \
  --rater-qualification "none: a model session given the blind packets alone" --stated-by designator >"$work/weekly-rated.json" \
  || { cat "$work/weekly-rated.json"; fail "the weekly run given the ratings did not seal them"; }
rated=$(jq '.rated' "$work/weekly-rated.json")
[[ "$rated" -eq "$drawn" ]] || fail "the weekly run sealed $rated ratings of $drawn drawn"

run_pack eu-rated "$EU" "$DAY" "$DAY" 50 none
[[ "$(regrades ./eu-rated)" == "rated $rated" ]] \
  || fail "eu rated report: x-human-regrades is $(regrades ./eu-rated), not rated with the $rated ratings sealed in this run"
# One pair per sealed rating: no rating unpaired, each pair a different rating and a different sampled report.
jq -e --argjson n "$rated" '."x-human-regrades" | .unpaired_ratings == 0
  and ([.pairs[].rating] | unique | length) == $n and ([.pairs[].report] | unique | length) == $n' \
  ./eu-rated/work/result-sealed.json >/dev/null || fail "eu rated report: the pairs are not one per sealed rating and sampled report"
python3 - "$CTL" "$(jq -r .sample_manifest "$work/weekly-sample.json")" "$REPO/judge" <<'PYEOF2' \
  || fail "eu rated report: the pairs are not the sealed sample's reports, each with its own sealed rating"
import json, sys
sys.path.insert(0, sys.argv[3])
from capsulectl_calls import payload
selected = set(payload(sys.argv[1], "tau2", sys.argv[2])["selected"])
pairs = json.load(open("eu-rated/work/result-sealed.json"))["x-human-regrades"]["pairs"]
paired = {p["report"] for p in pairs}
if paired != selected:
    sys.exit(f"paired {sorted(paired)}; selected {sorted(selected)}")
# Each pair's rating is the sealed human-rating/v1 of that pair's report, not another one's.
for p in pairs:
    rating = payload(sys.argv[1], "tau2", p["rating"])
    if rating.get("record_version") != "human-rating/v1" or rating["case"]["digest"] != p["report"]:
        sys.exit(f"pair {p}: its rating capsule rates {rating.get('case')}")
    # The demo's rater is a model session, and its sealed rating says so.
    if rating.get("rater_ref") != "demo-model-session":
        sys.exit(f"pair {p}: its rating's rater_ref is {rating.get('rater_ref')!r}, not demo-model-session")
PYEOF2
echo "eu rated report: x-human-regrades rated, $rated pairs"
grep -q "Could not be checked The first message in these conversations is a fixed greeting" "$work/eu-rated.txt" \
  || fail "eu rated report: the recomputed requirements do not read could-not-be-checked"
n=$(jq '.clauses | length' "$EU")
grep -q "checked against $n requirements" "$work/eu-rated.txt" || fail "eu rated report: the page does not state the pack's $n requirements"
echo "eu rated report page: 50 case lines, could-not-be-checked rows drawn"
fi

printf '\nQUICKSTART-GUIDE: PASS (part: %s; log: %s; capsulectl %s)\n' "$PART" "$log" "$("$CTL" --version)"
