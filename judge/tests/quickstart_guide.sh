#!/usr/bin/env bash
# demo/quickstart/RUNBOOK.md, run as it is written, for both packs (evidencebook-skills#748): a book and its
# one-book store (no window, #842), the 50 tau2 conversations spread over an ended month with a fixed seed and backfilled
# into one case book each, the airline pack compiled from its source, then scripts/run_case_set.py over the case
# shelf for the airline outcomes pack (all 50) and the EU AI Act obligations pack (one person's five, until
# evidencebook#1216), mock judge. Each page must verify (VALID, 0 unsupported claims) and is read in a headless
# Chrome for its case lines and its could-not-decide / could-not-be-checked wording.
#
#   tests/quickstart_guide.sh [LOG_FILE]
#
# Environment:
#   CAPSULECTL   a capsulectl binary that loads the capsulectl-book plugin (required; CAPSULECTL_PLUGIN_ROOTS names the
#                plugin's folder when it is not on a default root). The book plugin must carry case sets (evidencebook#1210).
#   CHROME       a Chrome to draw the pages (default: the usual places); none is NOT RUN and fails the run
#
# The judge is the mock backend, so no model reads a conversation and no key or network call is used.
set -euo pipefail

CTL=${CAPSULECTL:?set CAPSULECTL to a capsulectl that loads the capsulectl-book plugin}
REPO=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
RESULTS=$REPO/airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json
PERSON=sophia_silva_7557

work=$(mktemp -d "${TMPDIR:-/tmp}/fresh-env.XXXXXX")
# BEGIN work-dir cleanup (checked by tests/test_fresh_env_cleanup.sh)
# This run's own folder, the default log inside it included, is removed on every exit path (success, failure, INT, TERM, HUP).
# Signal the process group, as Ctrl-C does: bash runs a trap only when its current foreground command ends, so a signal to the shell alone waits for it.
# KEEP_WORK=1 keeps it and prints its path; pass LOG_FILE to keep the log without the folder.
exec 3>&2
cleanup_work() {
  local rc=$?
  trap - EXIT INT TERM HUP
  if [[ "${KEEP_WORK:-}" == 1 ]]; then
    printf 'KEEP_WORK=1: kept %s\n' "$work" >&3 || true
  else
    chmod -R u+w "$work" 2>/dev/null || true # the Go module cache is read-only
    rm -rf "$work" || printf 'cleanup: could not remove %s\n' "$work" >&3 || true
  fi
  exit "$rc"
}
trap cleanup_work EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP
# END work-dir cleanup
log=${1:-$work/quickstart-guide.log}
# tee ignores INT and TERM so a signal to the process group does not close the pipe before the cleanup trap has run (a write to it would be SIGPIPE)
exec > >(trap "" INT TERM HUP; exec tee "$log") 2>&1
step() { printf '\n== %s ==\n' "$*"; }
fail() { printf 'QUICKSTART-GUIDE: FAIL -- %s\n' "$*"; exit 1; }

export HOME=$work/home XDG_CONFIG_HOME=$work/home/.config
mkdir -p "$XDG_CONFIG_HOME"
"$CTL" book case --help >/dev/null 2>&1 || fail "$CTL has no \`book case\` (capsulectl-book plugin missing or without case books)"
"$CTL" book case set seal --help >/dev/null 2>&1 || fail "$CTL has no \`book case set seal\` (the plugin predates case sets, evidencebook#1210)"
"$CTL" --version

step "step 2: the checkout's own virtualenv (the guide runs from inside the checkout; so do the profile paths)"
python3 -m venv "$work/venv" >/dev/null
"$work/venv/bin/pip" install --quiet pyyaml rfc8785 jsonschema jevals==0.1.4
export PATH="$work/venv/bin:$PATH"
mkdir -p "$work/w"
cd "$work/w"

step "step 3: compile the airline pack; the committed compiled/ files must not change"
# --out must be inside the repo, so this compiles in place, as the guide does, and git says whether anything changed
python3 "$REPO/scripts/pack_compile.py" compile "$REPO/packs/airline-support-outcomes/pack-source.yaml" \
  --out "$REPO/packs/airline-support-outcomes/compiled" >/dev/null
git -C "$REPO" diff --exit-code --stat -- packs/airline-support-outcomes/compiled \
  || fail "compiling the unmodified airline pack source changed its committed compiled/ files"
echo "compiled files unchanged"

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

step "step 7: backfill the 50 conversations over 2025-11 (seed 1), one case book each"
python3 "$REPO/demo/quickstart/tau2_reader.py" rows --results "$RESULTS" \
  --no-handoff --spread-month 2025-11 --seed 1 --out ./tau2 >/dev/null
"$CTL" book backfill run --profile tau2 --case-books --source ./tau2/rows.jsonl >./tau2/pass.json
n=$("$CTL" book case list --profile tau2 | jq '.cases | length')
[[ "$n" -eq 50 ]] || fail "book case list shows $n case books, not 50"
python3 "$REPO/demo/quickstart/tau2_reader.py" cases --plan ./tau2 --pass ./tau2/pass.json >/dev/null
jq -r '.conversations[] | "\(.task_id) \(.book_id)"' ./tau2/plan.json | while read -r task case; do
  "$CTL" book case publish --profile tau2 --case "$case" --request "./tau2/requests/task-$task.json" >/dev/null
done
days=$(jq -r '.conversations[].host_time[:10]' ./tau2/plan.json | sort | uniq -c | awk '{print $1}' | sort -n | tail -1)
[[ "$days" -le 3 ]] || fail "a day holds $days conversations, more than 3"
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
  python3 "$REPO/scripts/run_case_set.py" --profile tau2 --spec "$spec" \
    --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
    --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" --from "$from" --to "$to" --payloads "$payloads" --seal --capsulectl "$CTL" --out "./$name" \
    >"$work/$name.out" || { tail -n 20 "$work/$name.out"; fail "$name: run_case_set.py did not build the report"; }
  jq -e '.report_build.verdict == "VALID" and .report_build.unsupported_claims == 0 and .report_build.verification == "pass"' \
    "./$name/run.json" >/dev/null || fail "$name: the page did not verify (VALID, 0 unsupported claims)"
  [[ "$(jq '.cases' "./$name/run.json")" -eq "$count" ]] || fail "$name: the run covers $(jq '.cases' "./$name/run.json") cases, not $count"
  [[ "$(jq '.judge_backend' "./$name/run.json")" == '"mock"' ]] || fail "$name: not the mock judge"
  [[ -s "./$name/report.html" ]] || fail "$name: no page handed over"
  # the page is the sealed one (--seal checked it); a changed copy must not match the seal
  "$CTL" book report check --profile tau2 --page "./$name/report.html" >"$work/$name.check" || fail "$name: report check: $(cat "$work/$name.check")"
  jq -e '.page == "match" and .verification == "VALID"' "$work/$name.check" >/dev/null || fail "$name: report check: $(cat "$work/$name.check")"
  python3 - "./$name/report.html" "$work/$name.tampered.html" <<'PYEOF'
import sys
b = open(sys.argv[1], "rb").read()
open(sys.argv[2], "wb").write(b + b"\n<!-- edited -->")
PYEOF
  rc=0
  "$CTL" book report check --profile tau2 --page "$work/$name.tampered.html" >"$work/$name.check2" 2>/dev/null || rc=$?
  [[ "$rc" -ne 0 ]] || fail "$name: report check exited 0 on an edited copy of the page"
  jq -e '.page == "mismatch"' "$work/$name.check2" >/dev/null || fail "$name: report check on an edited copy did not say mismatch: $(cat "$work/$name.check2")"
  "$CHROME" --headless=new --use-mock-keychain --password-store=basic --user-data-dir="$work/chrome-$name" \
    --disable-gpu --window-size=1280,2400 --virtual-time-budget=60000 --dump-dom "file://$work/w/$name/report.html" \
    >"$work/$name.dom" 2>"$work/chrome-$name.log" || true
  [[ -s "$work/$name.dom" ]] || fail "$name: Chrome wrote no DOM for the page"
  page_text "$work/$name.dom" >"$work/$name.txt"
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
    n=$({ grep -o "case urn:tau2:airline:[^ ]*: [0-9]* records" "$work/$name.txt" || true; } | wc -l | tr -d ' ')
    [[ "$n" -eq "$count" ]] || fail "$name: the page lists $n case lines, not $count"
  fi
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

# page_text DOMFILE: the page's visible text
page_text() {
  python3 - "$1" <<'PYEOF'
import html, re, sys
t = open(sys.argv[1]).read()
t = re.sub(r"<(script|style)[^>]*>.*?</\1>", " ", t, flags=re.S)
print(re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", t))))
PYEOF
}

# the first full Monday-to-Sunday week of the backfilled month: 2025-11-03 to 2025-11-09
WEEK_FROM=2025-11-03 WEEK_TO=2025-11-09
week=$(jq -r --arg a "$WEEK_FROM" --arg b "$WEEK_TO" '[.conversations[] | select(.host_time[:10] >= $a and .host_time[:10] <= $b)] | length' ./tau2/plan.json)
[[ "$week" -gt 0 ]] || fail "no conversation falls in the week $WEEK_FROM to $WEEK_TO: the seed's spread changed"

AIRLINE=$REPO/packs/airline-support-outcomes/compiled/compiled.json
EU=$REPO/packs/eu-ai-act-obligations/compiled/compiled.json
run_pack airline-month "$AIRLINE" 2025-11-01 2025-11-30 50 selected
grep -q "Could not decide" "$work/airline-month.txt" || fail "airline month: the page has no could-not-decide tally"
grep -q "0 evaluations with an unknown result" "$work/airline-month.txt" || fail "airline month: the page does not say how many evaluations are unknown"
grep -q "of 50" "$work/airline-month.txt" || fail "airline month: the page does not count its 50 conversations"
echo "airline month page: 50 case lines, tallies drawn"

run_pack airline-week "$AIRLINE" "$WEEK_FROM" "$WEEK_TO" "$week" selected
echo "airline week page: $week case lines"

run_pack eu-month "$EU" 2025-11-01 2025-11-30 50 none
run_pack eu-week "$EU" "$WEEK_FROM" "$WEEK_TO" "$week" none
grep -q "Could not be checked Not evaluable against the agent on tau2 data" "$work/eu-week.txt" \
  || fail "eu week: the recomputed requirements do not read could-not-be-checked"
n=$(jq '.clauses | length' "$EU")
grep -q "checked against $n requirements" "$work/eu-week.txt" || fail "eu week: the page does not state the pack's $n requirements"
echo "eu week page: $week case lines, could-not-be-checked rows drawn"

printf '\nQUICKSTART-GUIDE: PASS (log: %s; capsulectl %s)\n' "$log" "$("$CTL" --version)"
