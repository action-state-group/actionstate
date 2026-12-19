#!/usr/bin/env bash
# The eu-ai-act-obligations report path (eu-ai-act-obligations-report/v2), end to
# end: tau2 cases imported over last month (a month that has ended), one case
# book each, then judge/run_case_set.py over that month with the pack's
# compiled contract and the mock judge. The run must cover exactly the imported
# cases, each cited through its case_bundle, and the page's finding rows are
# checked: each finding has its id and observed text, and at least one
# obligation is read not met.
#
#   judge/tests/fresh_env_obligations.sh [LOG_FILE]
#
# Environment:
#   CAPSULECTL     a capsulectl binary that loads the capsulectl-book plugin
#                  (required; CAPSULECTL_PLUGIN_ROOTS names the plugin's folder
#                  when it is not on a default root)
#   CASES          how many recorded tau2 airline runs to report on (default: 4)
#
# The judge is the mock backend (judge/judges/jev_judge.py), so no model reads a
# conversation and no key or network call is used.
set -euo pipefail

CTL=${CAPSULECTL:?set CAPSULECTL to a capsulectl that loads the capsulectl-book plugin}
CASES=${CASES:-4}
REPO=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
SPEC=$REPO/packs/eu-ai-act-obligations/compiled/compiled.json

work=$(mktemp -d "${TMPDIR:-/tmp}/fresh-env.XXXXXX")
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
log=${1:-$work/fresh-env-obligations.log}
# tee ignores INT and TERM so a signal to the process group does not close the pipe before the cleanup trap has run (a write to it would be SIGPIPE)
exec > >(trap "" INT TERM HUP; exec tee "$log") 2>&1
tee_pid=$!
step() { printf '\n== %s ==\n(%s s into the run)\n' "$*" "$SECONDS"; }
fail() { printf 'FRESH-ENV-OBLIGATIONS: FAIL -- %s\n' "$*"; exit 1; }

export HOME=$work/home XDG_CONFIG_HOME=$work/home/.config
mkdir -p "$XDG_CONFIG_HOME"
"$CTL" book report check --help >/dev/null 2>&1 || fail "$CTL has no \`book report check\` (capsulectl-book plugin missing or too old)"
"$CTL" --version

step "a book: keys, profile, store"
"$CTL" key generate --output "$work/producer.seed" >"$work/producer.json"
"$CTL" key generate --output "$work/checkpoint.seed" >"$work/checkpoint.json"
"$CTL" profile create --name eu --type jsonl --jsonl-path "$work/store" \
  --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
  --signing-key-file "$work/producer.seed" --trusted-key "$(jq -r .public_key "$work/producer.json")" \
  --checkpoint-signing-key-file "$work/checkpoint.seed" --checkpoint-trusted-key "$(jq -r .public_key "$work/checkpoint.json")" >/dev/null
"$CTL" store init --profile eu >/dev/null

# the reader needs rfc8785, the report pack_compile's pyyaml and the judge's jevals
python3 -m venv "$work/venv" >/dev/null
PIP_RETRY_PYTHON="$work/venv/bin/python" bash "$REPO/.github/scripts/pip-install-retry.sh" --quiet -r "$REPO/scripts/skills-requirements.txt"
export PATH="$work/venv/bin:$PATH"

# The cases are put one a day through last month, which has ended (wrapping at its end), one case book each (a test
# copy of the results file, judge/tests/tau2_retime.py); the report covers that month.
read -r from to < <(python3 -c '
import datetime as d
last = d.datetime.now(d.timezone.utc).date().replace(day=1) - d.timedelta(days=1)
print(last.replace(day=1).isoformat(), last.isoformat())')
step "import $CASES recorded tau2 airline runs from $from, one case book each"
# shellcheck source=judge/tests/tau2_book.sh
source "$REPO/judge/tests/tau2_book.sh"
TAU2_REPO=$REPO
RESULTS=$REPO/examples/airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json
tasks=$(tau2_tasks "$RESULTS" "$CASES")
tau2_pass "$CTL" eu "$(tau2_retime "$RESULTS" "$tasks" "$from" 1 "$work/retimed.json" "${to##*-}")" "$work" --tasks "$tasks"
tau2_publish "$CTL" eu "$work"

step "run_case_set.py over $from to $to: the eu-ai-act-obligations pack, mock judge"
python3 "$REPO/judge/run_case_set.py" --profile eu --spec "$SPEC" --from "$from" --to "$to" \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" --holder-checkpoint-key "$(jq -r .public_key "$work/checkpoint.json")" \
  --capsulectl "$CTL" --out "$work/run" --judge-backend mock >"$work/run.json" \
  || fail "run_case_set.py did not build the report: $(jq -c '.evidence_unavailable // .' "$work/run.json" 2>/dev/null)"
[[ -s "$work/run/report.html" ]] || fail "no page handed over"
cp "$work/run/report.html" "$work/report.html"
# The population: the report covers exactly the requested period and the cases imported into it, each one cited
# through its own case_bundle by the sealed Result.
[[ $(jq -c .selection.period "$work/run.json") == "[\"$from\",\"$to\"]" ]] || fail "the run states the period $(jq -c .selection.period "$work/run.json"), not $from to $to"
[[ $(jq .cases "$work/run.json") -eq "$CASES" ]] || fail "the run covers $(jq .cases "$work/run.json") cases, not $CASES"
bundle=$work/run/work/bundle.json
jq -r --arg r "$(jq -r .root "$bundle")" '.disclosures[$r].agent_input.statement' "$bundle" >"$work/result.json"
want=$(jq -r '[.conversations[].book_id] | sort | join(",")' "$work/tau2/plan.json")
got=$(jq -r '[.disclosures[] | .agent_input? // empty | select(.record_type == "case_bundle") | .statement.case] | sort | join(",")' "$bundle")
[[ "$got" == "$want" ]] || fail "the sealed case bundles are $got, the imported cases $want"
printf '%s cases over %s to %s, each cited through its case_bundle: %s\n' "$CASES" "$from" "$to" "$got"

# The page as a person sees it: the settled page in a headless Chrome (CHROME, or the usual
# places). The viewer draws the findings in the browser, so only a look at the page's text shows
# that the finding rows (id, observed, owner and due) are there. No Chrome: NOT RUN, and the
# run fails, never passes.
CHROME=${CHROME:-}
for c in "$CHROME" "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" google-chrome chromium chrome; do
  if [[ -n "$c" ]] && command -v "$c" >/dev/null 2>&1; then CHROME=$c; break; else CHROME=; fi
done
step "the page's finding rows, as Chrome draws them"
[[ -n "$CHROME" ]] || fail "page text: NOT RUN (no Chrome; set CHROME), so this is not a pass"
# Throwaway profile and the mock keychain flags, so the run raises no Keychain prompt.
"$CHROME" --headless=new --use-mock-keychain --password-store=basic --user-data-dir="$work/chrome-profile" \
  --disable-gpu --window-size=1280,2400 --virtual-time-budget=60000 --dump-dom "file://$work/report.html" \
  >"$work/report.dom" 2>"$work/chrome.log" || true
[[ -s "$work/report.dom" ]] || fail "Chrome wrote no DOM for the page"
python3 - "$work/result.json" "$work/report.dom" "$REPO/packs/eu-ai-act-obligations/compiled/wording.en.json" <<'PYEOF' || fail "the page's finding rows are not what the sealed Result calls for"
import html, json, re, sys
result = json.load(open(sys.argv[1]))
text = open(sys.argv[2]).read()
text = re.sub(r"<(script|style)[^>]*>.*?</\1>", " ", text, flags=re.S)
text = re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", text)))
words = json.load(open(sys.argv[3]))["entries"]
rows = {k[len("row."):-len(".label")] for k in words if k.startswith("row.") and k.endswith(".label")}
not_met = {c["requirement_ref"] for c in result["claims"] if c["verdict"] == "not_met"}
if not not_met:
    sys.exit("no obligation is read not met in the sealed Result: the finding rows have nothing to show")
if "The presentation for this bundle failed" in text:
    sys.exit("the viewer refused the presentation")
problems, shown = [], []
for ref in sorted(not_met - rows):
    problems.append(f"{ref} is read not met but the wording pack has no row for it")
for ref in sorted(rows):
    finding_id = words.get(f"row.{ref}.finding_id")
    if not finding_id:
        continue
    drawn = re.search(r"Finding %s (\d+) conversations?" % re.escape(finding_id), text) is not None
    if ref in not_met:
        shown.append(finding_id)
        if not drawn:
            problems.append(f"{finding_id} ({ref}) is read not met but its finding row is not on the page")
        for key in ("finding", "finding_owner"):
            if words[f"row.{ref}.{key}"] not in text:
                problems.append(f"{finding_id}: the page does not carry its {key} text")
    elif drawn:
        problems.append(f"{finding_id} ({ref}) has no not-met claim but its finding row is on the page")
if not shown:
    problems.append("no not-met requirement has a finding row, so no finding row was checked")
# The first turn of a tau2 conversation is the runner's own message, so this rule is never evaluable
# on this data: its note, in plain words (#1172), is on the page.
ref = "art50.disclosure_before_first_turn"
if {c["verdict"] for c in result["claims"] if c["requirement_ref"] == ref} != {"not_evaluable"}:
    problems.append(f"{ref} is no longer not evaluable in every session, so its note was not checked")
elif words[f"row.{ref}.not_evaluable"] not in text:
    problems.append(f"{ref}: the page does not carry its not-evaluable note")
if problems:
    sys.exit("\n".join(problems))
print("finding rows on the page for the %d not-met requirement(s): %s" % (len(shown), ", ".join(sorted(shown))))
PYEOF
# The page quotes the pack's quality-protocol note as the producer's note; the rater is whoever the
# user designates, so the note never calls it human (#903).
python3 - "$work/report.dom" "$REPO/packs/eu-ai-act-obligations/compiled/wording.en.json" <<'PYEOF' || fail "the page does not quote the pack's quality-protocol note as compiled (#903)"
import html, json, re, sys
text = open(sys.argv[1]).read()
text = re.sub(r"<(script|style)[^>]*>.*?</\1>", " ", text, flags=re.S)
text = re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", text)))
note = json.load(open(sys.argv[2]))["entries"]["report.quality_note"]
if note not in text:
    sys.exit("the compiled quality-protocol note is not on the page")
if re.search(r"\bhuman re-grades\b", text, re.I):
    sys.exit("the page still calls the blind re-grades human")
print("the quality-protocol note is on the page as compiled")
PYEOF
printf '\nFRESH-ENV-OBLIGATIONS: PASS (log: %s; capsulectl %s)\n' "$log" "$("$CTL" --version)"
