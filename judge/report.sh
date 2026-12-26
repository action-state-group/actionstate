#!/usr/bin/env bash
# report.sh -- ONE COMMAND: report.html from a book, --spec picks the path.
#
# A --spec that is a report-spec/v1 YAML (judge/report_spec.py,
# compiler/specs/*.yaml) goes the NO-JUDGE path: every claim is computed
# deterministically from the sealed records themselves, no rubric, no Jev.
# A --spec that is a compiled pack contract (compiler/pack_compile.py's own
# compiled.json, e.g. packs/airline-support-outcomes/compiled/compiled.json) goes the
# JUDGED path: judge/run_daily.py (one Jev call per clause per case, mock
# backend by default) then judge/rollup_day.py's all-required rollup. On a
# profile with a case shelf (one case book per ticket) the daily runs are
# followed by judge/run_case_set.py --reuse-only over --date..--to instead,
# which reuses their reports and builds and checks the page itself: a Result
# over case books cites each case through its case_bundle (evidencebook-skills
# #833). It does not take --attach-input-originals or --receipts
# (refused before the first daily run), and its Result carries no calibration
# claims. --holder-checkpoint-key defaults to the profile's one trusted
# checkpoint key; the page check says whether it is the anchor's, and a wrong
# key loses no judgment: a rerun with the right one judges nothing again. A
# profile with no case books gets no new judgment (#755): its report covers the
# clause reports its own book already holds.
# The day range is --date alone, --date to --to, or --period week|month|quarter: the
# calendar-aligned UTC period containing --date (the ISO week Monday to Sunday, the
# calendar month, the calendar quarter; never rolling). A period not yet ended covers its
# start through --date only, and its title says "open". A day in the range with no cases
# is an empty day, shown "not run" and never as zero; it does not stop the run (a day
# whose cases the rollup left out does). --period and --to are exclusive; neither applies
# to a deterministic pack (below).
# A --spec that is a compiled DETERMINISTIC pack (its compiled.json names an
# `evaluator` and has no judge, e.g. packs/inference-deals/compiled/compiled.json)
# goes the EVALUATOR path: compiler/evaluators/<evaluator>.py decides every row
# from the sealed records in process, with no model, over the pack's window of
# whole closed periods ending at the last period boundary at or before the end
# of --date (--to is refused there; --period-policy FILE replaces the pack's
# default policy with the node's own; an anchor later than now is refused, and
# --now TIME, for a test replaying recorded fixtures, sets that now). --period-policy
# is refused for any other --spec; --now on the judged path sets the clock (its UTC date) for
# the period's end and the not-ended refusal.
# All paths converge on the SAME tail: capsulectl book result build -> a fresh
# checkpoint -> disclose -> (judged path only) wire the pack's presentation.json
# (the empty contract-report/v1 opt-in, and chart views where the pack declares
# them; compiler/wire_presentation.py) onto the bundle -> book report build, with
# the pack's wording pack. The words are the producer's, carried in the page and
# pinned by their digest, never signed by a record. Verdicts and counts never
# come from them.
#
#   report.sh --spec SPEC --profile NAME --date YYYY-MM-DD [--to YYYY-MM-DD] \
#       --out report.html [--work DIR] [--capsulectl PATH] [--card CARD] \
#       [--title TITLE] [--attach-input-originals] [--seal] \
#       [--judge-cmd CMD] [--judge-model-id ID] [--judge-backend mock|live] \
#       [--period-policy FILE] [--now TIME] [--wording FILE --wording-digest SHA256]
#       [--receipts FILE]
#
# --profile names an ALREADY SET UP book (this command builds the report
# from one; it does not seal data into it -- see judge/tests/fresh_env_deals.sh
# for a producer's own sealing). Case books on a profile's shelf, the way tau2
# runs enter, are reported by judge/run_case_set.py instead. Every capsulectl call
# below runs in the CALLER's own environment (HOME/XDG_CONFIG_HOME
# unchanged). Intermediate files (never the final --out) go in a fresh,
# empty run directory: under --work when given (a new run.XXXXXX inside it,
# so a reused --work never mixes an earlier run's results into this one, and
# --work/last-run points at the newest), else a temp directory. The page is
# built in a private folder beside --out under --out's file name and reaches
# --out only once it is built (and, with --seal, checked). An --out that is a
# directory, or a link to one, is always refused. Without --seal the direct
# build refuses an existing --out and keeps the page it built in the run
# directory as report.html; a case-shelf run (judge/run_case_set.py) replaces
# it, as it always has. The run directory's calendar.json says whether the page drew
# the pack's calendar ("drawn") or why it has none; a pack that declares a
# calendar view gets it or no page (#916).
#
# --card defaults to the spec's own `presentation.card` (report-spec path)
# or, on the judged path, the card the wording pack's layout.grouping selects
# ("obligation" for groups, "outcome" for lines, "outcome" when the pack has no
# presentation.json); --judge-backend defaults
# to mock (judge/judges/jev_judge.py's mock backend, no key, no network
# call) -- pass --judge-backend live with TYPESAFE_API_KEY (or OPENROUTER_API_KEY) set in
# the environment for a real Jev run (the key is required only for the default
# judge command; a --judge-cmd of your own brings its own credentials).
# --judge-cmd defaults to judge/judges/jev_judge.py. --judge-model-id, when
# given, wins; otherwise the pack's own judge.model_id is used. A judged pack
# with no judge.model_id (packs/tau2-airline-policy) needs
# --judge-model-id: with the default judge command that is jev-1.13.0 (the only
# id it accepts on a live backend); a --judge-cmd of your own names its own
# model. Without it report.sh stops before anything is judged.
#
# --title sets the page title (default: the Result v0's own view title). It is
# written into the Result's view.title BEFORE book result build, so the title
# the page shows is the sealed one.
#
# The judged path reports exactly the days in --date..--to: rollup_day.py
# writes a result for every day in the book under the current pin, and only
# result-v0-<day>.json for each day in the range is taken. A day in the range
# with no result stops the run. --judge-backend sets JEV_JUDGE_BACKEND
# explicitly (mock or jev), so an inherited JEV_JUDGE_BACKEND=mock can never
# run the mock under a live model id.
# --attach-input-originals passes the same flag to `capsulectl disclose`, so
# each cited case record's original input -- the full conversation transcript,
# tool calls and results -- is carried in the bundle and shown on the page. It
# is off by default: it discloses the raw conversations, not just digests.
#
# --wording FILE --wording-digest SHA256 lays an aac.wording-pack/v0 wording pack
# over the page's words (capsulectl book report build --wording; the two flags
# come together, and the digest is the lowercase hex SHA-256 of the pack's exact
# bytes). capsulectl's `book report check-wording` (compiler/wording_pack.py asks it too) checks the file and the digest before anything
# is written to the book, so a bad pack stops the run with nothing sealed. The
# settlement pack is compiler/wording/inference-deals-settlement-en.json (its digest is in
# compiler/wording/inference-deals-settlement-en.sha256). On the evaluator path the pack
# also needs the page to use the contract-report view, which is what reads its
# row words: report.sh adds the closed empty contract-report/v1 opt-in to the
# disclosed bundle (wire_presentation.py opt-in), which nothing signs and which
# carries no words. Without --wording that page is unchanged. A judged pack
# passes its own wording pack (compiled/wording.en.json, pinned by
# wording.en.sha256) with no flag; --wording replaces it whole, so it must name
# a layout.grouping. The report-spec path passes the pack through as it is.
#
# The settlement page at --out embeds no record payload (actionstate#2908). For the inference-deals pack
# report.sh also writes <out>-owner.html, the node owner's own page with the full records and each
# exchange named (from the evaluator's rollup/exchanges.json). It is not sealed and nothing hands it on.
#
# --receipts FILE hands the sealed settlement report each deal's receipt, so the
# page can open it from the deal's line (capsules-plugin#336, evidencebook#764).
# FILE is what the plugin's settlement-report.sh writes: a JSON list of
# {"exchange_capsule_id", "receipt": <bundle JSON text>} or
# {"exchange_capsule_id", "held": true} or {"exchange_capsule_id", "not_closed": true} or
# {"exchange_capsule_id", "no_deal": true} (the node sealed no deal) or
# {"exchange_capsule_id", "refused": why} (it sealed one and gives no receipt; --accept-refused-receipt
# with that exchange capsule id lets the deal through). It is forwarded
# unchanged to `capsulectl book report build --receipts FILE --require-receipt-state`, which owns every
# check on the page side, among them that each deal on the page has exactly one receipt state (carried,
# held, not closed or no deal sealed), refused before anything is written or sealed (evidencebook#2440); a receipt for a
# deal outside the window is ignored. An entry is keyed by an exchange record's id or by the capsule id
# of its payload (evidencebook#2439). report.sh itself reads nothing in it.
# (Only the payload capsule id, the id a node serves a receipt by, is what the evaluator below names
# a subject_bundle by; a file keyed by record ids pairs on the page without that digest check.) A capsulectl whose `book report build --help`
# does not list --receipts is refused before anything is written to the book.
# On the evaluator path the same FILE also goes to the evaluator, which names
# each deal's receipt as its claims' `subject_bundle` (agent-action-capsule
# Evidence Result §4.5) before the Result is sealed, so the page refuses a
# receipt filed under the wrong deal (capsule-viewer#353). The evaluator refuses
# a list it cannot read or whose entries disagree, so such a run stops before
# the Result is sealed.
# Without --receipts nothing is probed or passed and the page is unchanged
# (default: not carried, capsule-viewer#228).
#
# --seal is the evidencebook-report skill's grade 2 (sealed and checked):
# `book report build --seal` writes the page's SHA-256 into the book and
# checkpoints it, then `book report check` must answer page "match" with the
# embedded evidence VALID. The page reaches --out only then; any earlier copy
# at --out is removed when the run starts, so a failed run leaves no page there. Anything else is printed verbatim and the
# page stays in the run directory as report.html: a page that does not check is
# never handed over.
#
# On the judged path the page is built with the pack's published Evidence Contract
# (compiler/contracts/<id>/<version>.json for the compiled pack's contract_ref): `book report build
# --contract <a snapshot of its bytes> --contract-digest <their SHA-256>`, so the page reads each
# rule's tier as the rollup does, an informational rule shown with its verdict and never deciding
# (capsule-viewer#1044). compiler/published_contracts.py handoff checks it before anything is judged
# or sealed and refuses a contract whose requirements or tiers differ from the compiled pack, a pack
# that marks a rule informational with none published, and a capsulectl whose build has no
# --contract when the pack marks one; with none published (tau2-airline-policy, everyday-rules), or
# such a capsulectl and no informational rule (a notice says so), the page is built untiered.
set -euo pipefail
unset CDPATH  # or a `cd` below prints the directory into the path it resolves

# Every failed run ends its stdout with one failure object (capsule-cli-result/v1, evidencebook#2430), the messages
# staying on stderr and the exit status unchanged. A capsulectl step's own object is passed on (CHILD_OUT);
# otherwise the cause is CAUSE, or follows the status: 2 is a refused request.
SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
PAGE_DIR= CHILD= CAUSE= DONE=
finish() {
  local status=$?
  [[ -z "$PAGE_DIR" ]] || rm -rf "$PAGE_DIR"
  if [[ "$status" -eq 0 ]]; then
    [[ -z "$DONE" ]] || return 0
    status=1  # macOS's bash 3.2 reports 0 here for an unbound variable: not a finished run
  fi
  [[ -n "$CAUSE" ]] || { if [[ "$status" -eq 2 ]]; then CAUSE=input; else CAUSE=other; fi; }
  python3 -I -c '
import json, sys
sys.path.insert(0, sys.argv[1])
import failure_exit
try:
    printed = json.loads(sys.argv[3])
except ValueError:
    printed = None
if not (isinstance(printed, dict) and printed.get("spec_version") == "capsule-cli-result/v1"):
    printed = failure_exit.failure(sys.argv[2])
print(json.dumps(printed))
' "$SCRIPT_DIR/../compiler" "$CAUSE" "$CHILD" 2>/dev/null \
    || echo "report.sh: the failure object could not be printed (python3, or python/evidencebook/failure.py, is missing)" >&2
  exit "$status"
}
trap finish EXIT
# FILE CMD...: a capsulectl step whose stdout is kept in FILE and printed; a failed one's goes to stderr, so the
# object it printed is not on stdout twice.
core() {
  local out=$1; shift
  "$@" >"$out" || { local rc=$?; CHILD=$(cat "$out"); cat "$out" >&2; return "$rc"; }
  cat "$out"
}

usage() {
  cat >&2 <<'EOF'
usage: report.sh --spec SPEC --profile NAME --date YYYY-MM-DD [--to YYYY-MM-DD | --period week|month|quarter] --out report.html
                  [--work DIR] [--capsulectl PATH] [--card CARD]
                  [--title TITLE] [--attach-input-originals] [--seal]
                  [--judge-cmd CMD] [--judge-model-id ID] [--judge-backend mock|live]
                  [--period-policy FILE] [--now TIME] [--wording FILE --wording-digest SHA256]
                  [--receipts FILE [--accept-refused-receipt EXCHANGE_CAPSULE_ID]...] [--holder-checkpoint-key HEX]
                  [--subject-tier operator|shared --subject-salt-file FILE [--subject-share-id ID]]
On a judged pack, --judge-model-id defaults to the pack's own judge.model_id; a pack with none needs it.
EOF
  exit 2
}

SPEC= PROFILE= DATE= TO= PERIOD= OUT= WORK= CAPSULECTL=capsulectl CARD= JUDGE_CMD= JUDGE_MODEL_ID= JUDGE_BACKEND=mock
TITLE_OVERRIDE= ATTACH_ORIGINALS=0 SEAL=0 PERIOD_POLICY= NOW= WORDING= WORDING_DIGEST= RECEIPTS= RECEIPTS_GIVEN=0
HOLDER_KEY= JUDGE_CMD_GIVEN=0 CONTRACT_ARGS=() ACCEPT_REFUSED=()
SUBJECT_TIER= SUBJECT_SALT_FILE= SUBJECT_SHARE_ID= SUBJECT_SHARE_GIVEN=0
while [[ $# -gt 0 ]]; do
  case "$1" in --spec|--profile|--date|--to|--period|--out|--work|--capsulectl|--card|--title|--judge-cmd|--holder-checkpoint-key|--judge-model-id|--judge-backend|--period-policy|--now|--wording|--wording-digest|--receipts|--accept-refused-receipt|--subject-tier|--subject-salt-file|--subject-share-id)
    [[ $# -ge 2 ]] || { echo "report.sh: $1 needs a value" >&2; CAUSE=input; exit 1; } ;;
  esac
  case "$1" in
    --spec) SPEC=$2; shift 2 ;;
    --profile) PROFILE=$2; shift 2 ;;
    --date) DATE=$2; shift 2 ;;
    --to) TO=$2; shift 2 ;;
    --period) PERIOD=$2; shift 2 ;;
    --out) OUT=$2; shift 2 ;;
    --work) WORK=$2; shift 2 ;;
    --capsulectl) CAPSULECTL=$2; shift 2 ;;
    --card) CARD=$2; shift 2 ;;
    --title) TITLE_OVERRIDE=$2; shift 2 ;;
    --attach-input-originals) ATTACH_ORIGINALS=1; shift ;;
    --seal) SEAL=1; shift ;;
    --judge-cmd) JUDGE_CMD=$2; JUDGE_CMD_GIVEN=1; shift 2 ;;
    --holder-checkpoint-key) HOLDER_KEY=$2; shift 2 ;;
    --judge-model-id) JUDGE_MODEL_ID=$2; shift 2 ;;
    --judge-backend) JUDGE_BACKEND=$2; shift 2 ;;
    --period-policy) PERIOD_POLICY=$2; shift 2 ;;
    --now) NOW=$2; shift 2 ;;
    --wording) WORDING=$2; shift 2 ;;
    --wording-digest) WORDING_DIGEST=$2; shift 2 ;;
    --receipts) RECEIPTS=$2; RECEIPTS_GIVEN=1; shift 2 ;;
    --accept-refused-receipt) ACCEPT_REFUSED+=(--accept-refused-receipt "$2"); shift 2 ;;
    --subject-tier) SUBJECT_TIER=$2; shift 2 ;;
    --subject-salt-file) SUBJECT_SALT_FILE=$2; shift 2 ;;
    --subject-share-id) SUBJECT_SHARE_ID=$2; SUBJECT_SHARE_GIVEN=1; shift 2 ;;
    *) usage ;;
  esac
done
[[ -n "$SPEC" && -n "$PROFILE" && -n "$DATE" && -n "$OUT" ]] || usage
[[ -f "$SPEC" ]] || { echo "report.sh: no such spec file: $SPEC" >&2; exit 2; }
[[ "$JUDGE_BACKEND" == "mock" || "$JUDGE_BACKEND" == "live" ]] || usage
[[ -z "$PERIOD" || "$PERIOD" == "week" || "$PERIOD" == "month" || "$PERIOD" == "quarter" ]] \
  || { echo "report.sh: --period is week, month or quarter, not '$PERIOD'" >&2; exit 2; }
[[ -z "$PERIOD" || -z "$TO" ]] || { echo "report.sh: --period and --to both set the window; give one" >&2; exit 2; }
[[ -n "$WORDING" && -n "$WORDING_DIGEST" || -z "$WORDING" && -z "$WORDING_DIGEST" ]] \
  || { echo "report.sh: --wording and --wording-digest come together" >&2; exit 2; }
# --seal's own contract (#69): a run that fails leaves no page at --out, so an earlier page there, sealed or
# not, is never read as this run's. Without --seal an earlier page stays until a run hands over its own
# (publish_page says which runs may replace it).
# --out names a page: a directory, or a link to one, is refused here, before the removal below could unlink it.
[[ ! -d "$OUT" ]] || { echo "report.sh: --out $OUT is a directory; give the page's file path" >&2; exit 2; }
# A page without .html or .htm opens in a browser as source, so --out must name one that does.
case "$OUT" in *.html|*.htm|/dev/null) ;; *) echo "report.sh: --out $OUT is not named like a page; end it in .html, e.g. report.html" >&2; exit 2 ;; esac
# An older capsulectl puts every deal's records into the inference-deals page that is handed over
# (actionstate#2908): refused here, before --seal removes an earlier page or anything is written. (The
# subcommand is in an array so compiler/tests/test_presentation_digest.py still sees one real build call.)
if [[ "$(jq -r '.evaluator? // empty' "$SPEC" 2>/dev/null)" == "inference_deals" ]]; then
  HELP_CMD=(book report build --help)
  { { OWNER_HELP=$("$CAPSULECTL" "${HELP_CMD[@]}" 2>/dev/null) || { CHILD=$OWNER_HELP; false; }; } && grep -q -e '--owner-page' <<<"$OWNER_HELP"; } \
    || { echo "report.sh: this capsulectl ($CAPSULECTL) would put the deals' full records into the settlement page, or did not answer; update it (nothing was written)" >&2; exit 2; }
fi
if [[ "$SEAL" -eq 1 ]]; then rm -f "$OUT"; fi
# Subject history (evidencebook-skills#950): a copy handed to someone else is built with --subject-tier shared,
# the producer's salt and a share id picked fresh for that share, so a contact's handle never carries from one
# share to another; your own copy uses --subject-tier operator. Checked here, after --seal has cleared --out and
# before the first judgment, seal or write: a shared build with no salt or share id, or with a flag that puts a customer's own id in the copy
# (--attach-input-originals carries each conversation's text), delivers nothing. The salt is read from its
# file by the scripts below only; its bytes and path appear in no output.
SUBJECT_ARGS=()
if [[ -n "$SUBJECT_TIER" || -n "$SUBJECT_SALT_FILE" || "$SUBJECT_SHARE_GIVEN" -eq 1 ]]; then
  CHECK_ARGS=(check)
  if [[ -n "$SUBJECT_TIER" ]]; then CHECK_ARGS+=(--tier "$SUBJECT_TIER"); fi
  if [[ -n "$SUBJECT_SALT_FILE" ]]; then CHECK_ARGS+=(--salt-file "$SUBJECT_SALT_FILE"); fi
  if [[ "$SUBJECT_SHARE_GIVEN" -eq 1 ]]; then CHECK_ARGS+=(--share-id "$SUBJECT_SHARE_ID"); fi
  python3 "$(dirname "${BASH_SOURCE[0]}")/subject_history.py" "${CHECK_ARGS[@]}" || exit 2
  if [[ "$SUBJECT_TIER" == "shared" && "$ATTACH_ORIGINALS" -eq 1 ]]; then
    echo "report.sh: --subject-tier shared does not take --attach-input-originals: a conversation's text carries the customer's own id" >&2
    exit 2
  fi
  SUBJECT_ARGS=(--subject-tier "$SUBJECT_TIER" --subject-salt-file "$SUBJECT_SALT_FILE")
  if [[ "$SUBJECT_SHARE_GIVEN" -eq 1 ]]; then SUBJECT_ARGS+=(--subject-share-id "$SUBJECT_SHARE_ID"); fi
fi
[[ "$RECEIPTS_GIVEN" -eq 0 || -f "$RECEIPTS" ]] || { echo "report.sh: no such receipts file: $RECEIPTS" >&2; exit 2; }
[[ ${#ACCEPT_REFUSED[@]} -eq 0 || "$RECEIPTS_GIVEN" -eq 1 ]] \
  || { echo "report.sh: --accept-refused-receipt needs --receipts" >&2; exit 2; }
if [[ "$RECEIPTS_GIVEN" -eq 1 ]]; then
  # Before the first write to the book: an older capsulectl would seal a Result for a page it cannot build.
  # Captured first: `grep -q` closing the pipe early would fail a pipefail pipeline.
  # (The subcommand is in an array so compiler/tests/test_presentation_digest.py still sees one real build call.)
  HELP_CMD=(book report build --help)
  BUILD_HELP=$("$CAPSULECTL" "${HELP_CMD[@]}") || CHILD=$BUILD_HELP  # help is on stdout; a failure's object too
  grep -q -e '--receipts' <<<"$BUILD_HELP" \
    || { echo "report.sh: --receipts needs a capsulectl whose 'book report build' takes --receipts (this one, $CAPSULECTL, does not)" >&2; exit 2; }
  # A deal with no receipt state must stop the run before any page is written or sealed (evidencebook#2440), so
  # an older build, which would read it as "not carried", is refused too.
  grep -q -e '--require-receipt-state' <<<"$BUILD_HELP" \
    || { echo "report.sh: --receipts needs a capsulectl whose 'book report build' takes --require-receipt-state, which refuses a deal with no receipt state before the page is sealed (this one, $CAPSULECTL, does not)" >&2; exit 2; }
  # A node's no_deal and refused entries (evidencebook#2481): an older build refuses the file only after the
  # Result is sealed. A file that does not read here is refused by the build and the evaluator, which name why.
  if jq -e 'any(.[]; has("no_deal") or has("refused"))' "$RECEIPTS" >/dev/null 2>&1; then
    grep -q -e 'no_deal' <<<"$BUILD_HELP" \
      || { echo "report.sh: the receipts file has no_deal or refused entries, which this capsulectl's 'book report build' does not take ($CAPSULECTL)" >&2; exit 2; }
  fi
  if [[ ${#ACCEPT_REFUSED[@]} -gt 0 ]]; then
    grep -q -e '--accept-refused-receipt' <<<"$BUILD_HELP" \
      || { echo "report.sh: this capsulectl's 'book report build' does not take --accept-refused-receipt ($CAPSULECTL)" >&2; exit 2; }
  fi
fi
if [[ -n "$WORDING" ]]; then
  # capsulectl's own check of the pack and its digest (the one `report build --wording` runs), before anything is written to the book. A
  # capsulectl without the verb may print its parent's help and exit 0, so the answer must name the digest. Only stdout is the
  # answer: the core's warnings (a plugin built for another release) go to stderr, which the person sees and jq never reads.
  WORDING_CHECK=$("$CAPSULECTL" book report check-wording --wording "$WORDING" --wording-digest "$WORDING_DIGEST" </dev/null) \
    || { CHILD=$WORDING_CHECK; printf '%s\n' "$WORDING_CHECK" >&2; echo "report.sh: capsulectl ($CAPSULECTL) refused the wording pack; nothing was written" >&2; exit 2; }
  jq -e --arg d "$WORDING_DIGEST" '.wording_sha256 == $d' <<<"$WORDING_CHECK" >/dev/null 2>&1 \
    || { echo "report.sh: --wording needs a capsulectl that has 'book report check-wording' (this one, $CAPSULECTL, does not)" >&2; exit 2; }
  # The four user words are the shared base layer's (wording/en.json): a pack's wording cannot override them (evidencebook#1725).
  WORDING_BASE_CHECK=$(python3 "$(dirname "${BASH_SOURCE[0]}")/../compiler/wording_base.py" check "$WORDING" "$WORDING_DIGEST" 2>&1 </dev/null) \
    || { printf '%s\n' "$WORDING_BASE_CHECK" >&2; echo "report.sh: the wording pack overrides the shared wording; nothing was written" >&2; exit 2; }
fi
# The wording pack a judged pack carries beside its compiled.json (wire_presentation.py check hands it to the page build later,
# after the run directory exists): the same check, now, so an older capsulectl stops the run before it writes anything, the
# run directory and its last-run link included.
if [[ -z "$WORDING" ]]; then
  candidate="${SPEC/compiled.json/presentation.json}"
  if [[ "$candidate" != "$SPEC" && -f "$candidate" && -f "$(dirname "$candidate")/wording.en.json" && -f "$(dirname "$candidate")/wording.en.sha256" ]]; then
    read -r DEFAULT_WORDING_DIGEST _ <"$(dirname "$candidate")/wording.en.sha256" || true  # a last line with no newline still sets it
    if [[ -n "$DEFAULT_WORDING_DIGEST" ]]; then
      WORDING_CHECK=$("$CAPSULECTL" book report check-wording --wording "$(dirname "$candidate")/wording.en.json" --wording-digest "$DEFAULT_WORDING_DIGEST" </dev/null) \
        || { CHILD=$WORDING_CHECK; printf '%s\n' "$WORDING_CHECK" >&2; echo "report.sh: capsulectl ($CAPSULECTL) refused the pack's own wording; nothing was written" >&2; exit 2; }
      jq -e --arg d "$DEFAULT_WORDING_DIGEST" '.wording_sha256 == $d' <<<"$WORDING_CHECK" >/dev/null 2>&1 \
        || { echo "report.sh: the pack's wording needs a capsulectl that has 'book report check-wording' (this one, $CAPSULECTL, does not)" >&2; exit 2; }
    fi
  fi
fi
if [[ "$JUDGE_BACKEND" == "live" && -z "$JUDGE_CMD" ]]; then
  [[ -n "${TYPESAFE_API_KEY:-}" || -n "${OPENROUTER_API_KEY:-}" ]] || { echo "report.sh: --judge-backend live needs TYPESAFE_API_KEY (or OPENROUTER_API_KEY) set" >&2; exit 2; }
fi

REPO=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
if [[ -n "$WORK" ]]; then
  mkdir -p "$WORK"
  WORK_BASE=$WORK
  WORK=$(mktemp -d "$WORK_BASE/run.XXXXXX")
  ln -sfn "$(basename "$WORK")" "$WORK_BASE/last-run"
else
  WORK=$(mktemp -d)
fi
step() { printf '\n== %s ==\n' "$*"; }
printf 'report.sh: run directory %s\n' "$WORK"
fail() { printf 'report.sh: FAIL -- %s\n' "$*" >&2; exit 1; }
# The run's own record of the pack's calendar, in the run directory: "drawn", or why the page has none
# ("none: ..."; for a pack that declares a calendar view, the run then built no page).
CALENDAR_RECORD="$WORK/calendar.json" CALENDAR_PACK=false
write_calendar_record() {
  jq -n --arg calendar "$1" --argjson declared "$CALENDAR_PACK" '{calendar: $calendar, calendar_view_declared: $declared}' \
    >"$CALENDAR_RECORD"
}
# The page is built under its final file name (the page names it in its own `capsulectl verify --bundle` line,
# evidencebook report/go/internal/book/report.go) in a private folder beside --out, and reaches --out only by
# publish_page on that exact path (never into a directory --out names): a run that stops, a refused calendar
# build included, never writes a page to --out (#916). The direct build without --seal refuses an existing
# --out, as `book report build --out` refuses it, and keeps the page it built in the run directory; --seal and
# the case-shelf path replace it, as they did.
stage_page() {
  mkdir -p "$(dirname "$OUT")"
  PAGE_DIR=$(mktemp -d "$(dirname "$OUT")/.report-build.XXXXXX")
  PAGE="$PAGE_DIR/$(basename "$OUT")"
}
publish_page() {  # $1: replace, or new (an existing --out of any kind is refused); a directory never
  python3 -c '
import os, sys
page, out, mode = sys.argv[1:]
try:
    if os.path.isdir(out):  # a directory, or a link to one: never written into, never replaced
        raise IsADirectoryError(21, "Is a directory")
    os.replace(page, out) if mode == "replace" else os.link(page, out)
except OSError as e:
    sys.exit(f"--out {out}: {e.strerror}; nothing was overwritten")
' "$PAGE" "$OUT" "$1"
}

# resolve_holder_key: the profile's one trusted checkpoint key, from its configuration, when --holder-checkpoint-key was
# not given. Whether it is the key the page's case set is anchored to is the page check's to say (evidencebook
# report/caseset.go); a refusal there loses no judgment.
resolve_holder_key() {
  [[ -n "$HOLDER_KEY" ]] && return 0
  local shown rc
  shown=$("$CAPSULECTL" profile show "$PROFILE") || { rc=$?; CHILD=$shown; printf '%s\n' "$shown" >&2; exit "$rc"; }
  HOLDER_KEY=$(printf '%s\n' "$shown" | jq -r '.Checkpoint.TrustedKeys // [] | if length == 1 then .[0] else empty end')
  [[ -n "$HOLDER_KEY" ]] || fail "profile $PROFILE does not trust exactly one checkpoint key: give --holder-checkpoint-key; nothing was reported"
}
# count_case_books: sets CASE_BOOKS to how many case books the profile's shelf holds (a store that cannot be read
# stops the run, never read as no shelf).
count_case_books() {
  local listed
  listed=$("$CAPSULECTL" book case list --profile "$PROFILE") \
    || { CHILD=$listed; printf '%s\n' "$listed" >&2; fail "capsulectl book case list failed for profile $PROFILE (its output above says why); nothing was reported"; }
  CASE_BOOKS=$(printf '%s\n' "$listed" | jq -e '.cases | if type == "array" then length else error("no cases array") end') \
    || fail "capsulectl book case list failed for profile $PROFILE (it gave no case list); nothing was reported"
}
# case_set_report ARGS...: a profile with a case shelf (one case book per ticket, evidencebook#1209) is reported over
# the range by judge/run_case_set.py, which cites each case through its case_bundle; ARGS are the arguments beside the
# common ones. It builds the page, hands it to --out and exits.
case_set_report() {
  step "run_case_set.py: the case books of ${DATES[0]} to $LAST_DATE, one Result citing each case_bundle"
  python3 "$REPO/judge/run_case_set.py" --profile "$PROFILE" --spec "$SPEC" --capsulectl "$CAPSULECTL" \
    --from "${DATES[0]}" --to "$LAST_DATE" --date "$LAST_DATE" --generated-at "$GENERATED_AT" \
    --holder-checkpoint-key "$HOLDER_KEY" --out "$WORK/case-set" "$@" >"$WORK/case-set.json" \
    || { cat "$WORK/case-set.json" >&2
         write_calendar_record "none: run_case_set.py built no page (its run.json in $WORK/case-set says why)"
         # capsulectl's refusal of the set under the holder checkpoint key it was given: the key is not the
         # bundle's anchor, or a case bundle is under another key (evidencebook report/caseset.go). Either way
         # nothing judged is lost.
         if grep -qE "not anchored under the|not the holder's" "$WORK/case-set.json"; then
           fail "the page was not built: capsulectl refused the set under --holder-checkpoint-key $HOLDER_KEY (its message above says which key or case). The daily runs' judgments and Closes are kept in the case books; once the key or the case is right, a rerun judges nothing again"
         fi
         fail "run_case_set.py built no report (its output above says why)"; }
  cat "$WORK/case-set.json"
  [[ -s "$WORK/case-set/report.html" ]] || fail "run_case_set.py handed over no page"
  stage_page
  cp "$WORK/case-set/report.html" "$PAGE"
  publish_page replace || {
    write_calendar_record "none: the page was built but not handed over (--out was refused); it stays in $WORK/case-set/report.html"
    fail "the page was not handed over (above); it stays in $WORK/case-set/report.html"; }
  write_calendar_record "$(jq -r '.calendar // "none: run_case_set.py recorded no calendar"' "$WORK/case-set/run.json")"
  if [[ "$SEAL" -eq 1 ]]; then printf 'sealed and checked: run_case_set.py checked the page against the book\n'; fi
  printf '\nreport complete -- %s (%s bytes)\n' "$OUT" "$(stat -c%s "$OUT" 2>/dev/null || stat -f%z "$OUT")"
  DONE=1
  exit 0
}

# the day range this report covers. A plain command-substitution assignment
# (not `mapfile < <(...)`, whose own exit status -- not the process
# substitution's -- is what `set -e` would see, silently losing a failure
# from the Python below) so a bad --date/--to actually stops the script here.
# --now as a UTC date: a time with an offset is converted, one with none is read as UTC.
NOW_DAY=
CAUSE=input  # until the dates and the spec are read, a failure is the request's
if [[ -n "$NOW" ]]; then
  NOW_DAY=$(python3 -c "
import datetime as d, sys
try:
    t = d.datetime.fromisoformat(sys.argv[1].replace('Z', '+00:00'))
except ValueError:
    sys.exit('report.sh: --now ' + sys.argv[1] + ' is not an RFC 3339 time')
print((t.astimezone(d.timezone.utc) if t.tzinfo else t).date().isoformat())
" "$NOW") || exit 2
fi
DATES_RAW=$(python3 -c "
import datetime as d, sys
a = d.date.fromisoformat(sys.argv[1])
b = d.date.fromisoformat(sys.argv[2]) if len(sys.argv) > 2 and sys.argv[2] else a
period = sys.argv[3] if len(sys.argv) > 3 else ''
if period:
    # Whole calendar periods in UTC, never rolling (Sherlock2, evidencebook-skills#747): the ISO
    # week Monday to Sunday, the calendar month, the calendar quarter, each containing --date.
    # A period that has ended (its last day is before today, UTC) is reported whole, whatever --date
    # inside it; one that has not is reported from its start through --date only.
    if period == 'week':
        a = a - d.timedelta(days=a.weekday())
        end = a + d.timedelta(days=6)
    else:
        first = a.month if period == 'month' else 3 * ((a.month - 1) // 3) + 1
        span = 1 if period == 'month' else 3
        a = a.replace(month=first, day=1)
        nxt = a.replace(year=a.year + (first + span > 12), month=(first + span - 1) % 12 + 1)
        end = nxt - d.timedelta(days=1)
    today = d.date.fromisoformat(sys.argv[4]) if len(sys.argv) > 4 and sys.argv[4] else d.datetime.now(d.timezone.utc).date()
    b = end if end < today else min(end, d.date.fromisoformat(sys.argv[1]))
    print('period-open' if b < end else 'period-closed')
if b < a:
    sys.exit('report.sh: --to is before --date')
cur = a
while cur <= b:
    print(cur.isoformat())
    cur += d.timedelta(days=1)
" "$DATE" "${TO:-}" "${PERIOD:-}" "$NOW_DAY")
PERIOD_STATE=
if [[ -n "$PERIOD" ]]; then
  PERIOD_STATE=${DATES_RAW%%$'\n'*}
  DATES_RAW=${DATES_RAW#*$'\n'}
fi
# A read loop, not mapfile, and LAST_DATE, not a negative index: both need bash 4,
# and macOS still ships bash 3.2 as /bin/bash.
DATES=()
while IFS= read -r day; do DATES+=("$day"); done <<< "$DATES_RAW"
[[ ${#DATES[@]} -ge 1 ]] || fail "empty date range"
LAST_DATE=${DATES[${#DATES[@]}-1]}
GENERATED_AT="${LAST_DATE}T23:59:59Z"
# The label states the window; a named period says which and, when it has not ended, that it is
# open and covers only the days through --date, never the days after it.
PERIOD_LABEL="${DATES[0]} to $LAST_DATE"
if [[ -n "$PERIOD" ]]; then
  if [[ "$PERIOD_STATE" == "period-open" ]]; then PERIOD_LABEL="$PERIOD_LABEL ($PERIOD, through $LAST_DATE, period open)"
  else PERIOD_LABEL="$PERIOD_LABEL ($PERIOD)"; fi
fi

# --spec's own kind: report-spec/v1 (no judge), a compiled deterministic pack
# (evaluator), or a compiled pack contract (judged).
MODE=$(python3 -c "
import json, sys
import yaml
spec = yaml.safe_load(open(sys.argv[1]))
if isinstance(spec, dict) and spec.get('spec_version') == 'report-spec/v1':
    print('no-judge')
elif isinstance(spec, dict) and 'clauses' in spec and 'evaluator' in spec and 'judge' not in spec:
    print('evaluator')
elif isinstance(spec, dict) and 'clauses' in spec and 'judge' in spec:
    print('judged')
else:
    sys.exit('report.sh: ' + sys.argv[1] + ' is neither a report-spec/v1 YAML nor a compiled pack contract (no clauses+judge or evaluator)')
" "$SPEC")
step "spec kind: $MODE ($SPEC)"
CAUSE=
[[ ${#SUBJECT_ARGS[@]} -eq 0 || "$MODE" == "judged" ]] \
  || { echo "report.sh: --subject-tier applies to a judged pack: this --spec ($MODE) has no row per conversation to group by contact; nothing was judged" >&2; exit 2; }
{ [[ "$MODE" == "evaluator" || -z "$PERIOD_POLICY" ]] && [[ "$MODE" != "no-judge" || -z "$NOW" ]]; } \
  || fail "--period-policy and --now apply only to a deterministic pack's window (--now also sets a judged report's clock)"

mkdir -p "$WORK/rollup"
# Set on the judged path only: the pack's presentation.json and the card its wording pack selects.
PRESENTATION_JSON= PACK_CARD=
if [[ "$MODE" == "no-judge" ]]; then
  # A profile with a case shelf keeps its conversations in case books, which report_spec.py's book reader does not
  # see: judge/run_case_set.py reads them (check_spec_reads_a_case_set) and builds the same page, as for a judged pack.
  # A profile without one keeps the legacy log path below.
  count_case_books
  if [[ "$CASE_BOOKS" -gt 0 ]]; then
    [[ "$ATTACH_ORIGINALS" -eq 0 && "$RECEIPTS_GIVEN" -eq 0 ]] \
      || fail "--attach-input-originals and --receipts do not apply to a report over case books (judge/run_case_set.py builds it); nothing was reported"
    resolve_holder_key
    CASE_SET_ARGS=(--period-label "$PERIOD_LABEL")
    if [[ -n "$CARD" ]]; then CASE_SET_ARGS+=(--card "$CARD"); fi
    if [[ -n "$WORDING" ]]; then CASE_SET_ARGS+=(--wording "$WORDING" --wording-digest "$WORDING_DIGEST"); fi
    if [[ -n "$TITLE_OVERRIDE" ]]; then CASE_SET_ARGS+=(--title "$TITLE_OVERRIDE"); fi
    if [[ "$SEAL" -eq 1 ]]; then CASE_SET_ARGS+=(--seal); fi
    case_set_report "${CASE_SET_ARGS[@]}"
  fi
  step "report_spec.py: deterministic claims from the sealed records, no judge"
  python3 "$REPO/judge/report_spec.py" --profile "$PROFILE" --spec "$SPEC" --capsulectl "$CAPSULECTL" \
    --generated-at "$GENERATED_AT" --out "$WORK/rollup" --date-from "${DATES[0]}" --date-to "$LAST_DATE"
  DEFAULT_CARD=$(python3 -c "import yaml,sys; print((yaml.safe_load(open(sys.argv[1])).get('presentation') or {}).get('card', 'outcome'))" "$SPEC")
elif [[ "$MODE" == "evaluator" ]]; then
  # This path draws no calendar: a deterministic pack that declared one would lose it, so it is refused (#916).
  python3 -c "import sys; sys.path.insert(0, sys.argv[1]); import calendar_rows; sys.exit(calendar_rows.calendar_decl(sys.argv[2]) is not None)" \
    "$REPO/judge" "$SPEC" \
    || fail "the pack declares a calendar view, which the deterministic (evaluator) path does not draw; nothing was evaluated"
  [[ -z "$TO" ]] || fail "--to does not apply to a deterministic pack: its window is whole closed periods ending at --date"
  [[ -z "$PERIOD" ]] || fail "--period does not apply to a deterministic pack: its window is set by its own period policy"
  EVALUATOR=$(python3 -c "import json,sys; print(json.load(open(sys.argv[1]))['evaluator'])" "$SPEC")
  [[ "$EVALUATOR" =~ ^[a-z_]+$ && -f "$REPO/compiler/evaluators/$EVALUATOR.py" ]] \
    || fail "the pack names evaluator '$EVALUATOR', which compiler/evaluators/ does not have"
  step "evaluators/$EVALUATOR.py: every row from the sealed records, no model"
  POLICY_ARGS=()
  if [[ -n "$PERIOD_POLICY" ]]; then POLICY_ARGS+=(--period-policy "$PERIOD_POLICY"); fi
  if [[ -n "$NOW" ]]; then POLICY_ARGS+=(--now "$NOW"); fi
  # The same receipts the page will carry: the evaluator names each deal's as
  # its claims' subject_bundle before the Result is sealed (capsule-viewer#353).
  if [[ "$RECEIPTS_GIVEN" -eq 1 ]]; then POLICY_ARGS+=(--receipts "$RECEIPTS"); fi
  python3 "$REPO/compiler/evaluators/$EVALUATOR.py" --profile "$PROFILE" --spec "$SPEC" --capsulectl "$CAPSULECTL" \
    --date "$LAST_DATE" --generated-at "$GENERATED_AT" --out "$WORK/rollup" ${POLICY_ARGS[@]+"${POLICY_ARGS[@]}"} \
    || fail "evaluators/$EVALUATOR.py wrote no Result (its output above says why)"
  DEFAULT_CARD=$(python3 -c "import json,sys; print((json.load(open(sys.argv[1])).get('presentation') or {}).get('card', 'outcome'))" "$SPEC")
else
  # `book close` refuses a day that has not ended, and run_daily.py reaches it only after judging and
  # sealing the day's clauses, so refuse here, before anything is judged or sealed.
  python3 -c "
import datetime as d, sys
now = d.date.fromisoformat(sys.argv[1]) if sys.argv[1] else d.datetime.now(d.timezone.utc).date()
open_days = [x for x in sys.argv[2:] if d.date.fromisoformat(x) >= now]
if open_days:
    sys.exit('report.sh: the day has not ended yet (UTC): ' + ', '.join(open_days) + '; nothing was judged. Give a --date or --to through yesterday')
" "$NOW_DAY" "${DATES[@]}" || exit 2
  if [[ -z "$JUDGE_MODEL_ID" ]]; then
    JUDGE_MODEL_ID=$(python3 -c "import json,sys; print((json.load(open(sys.argv[1])).get('judge') or {}).get('model_id') or '')" "$SPEC")
    [[ -n "$JUDGE_MODEL_ID" ]] \
      || fail "$SPEC carries no judge.model_id; pass --judge-model-id ID to name the judge model (jev-1.13.0 for the default judge command); nothing was judged"
  fi
  JUDGE_CMD=${JUDGE_CMD:-"python3 $REPO/judge/judges/jev_judge.py"}
  # Set in BOTH branches, never inherited: a caller's JEV_JUDGE_BACKEND=mock
  # must not run the mock while the report records a live model id.
  if [[ "$JUDGE_BACKEND" == "mock" ]]; then
    export JEV_JUDGE_BACKEND=mock
    EFFECTIVE_MODEL_ID="$JUDGE_MODEL_ID (mock backend, no model read the conversation)"
  else
    export JEV_JUDGE_BACKEND=jev
    EFFECTIVE_MODEL_ID="$JUDGE_MODEL_ID"
    # The default judge command answers on the route its keys select; on OpenRouter the
    # pin must name that route (a patch build nothing pins), so seal the backend-stamped id
    # jev_judge.sealed_model_id() returns, which jev_judge.py's pin check accepts.
    if [[ "$JUDGE_CMD" == "python3 $REPO/judge/judges/jev_judge.py" ]]; then
      EFFECTIVE_MODEL_ID=$(python3 -c "
import sys
sys.path.insert(0, sys.argv[1])
import jev_judge
try:
    print(jev_judge.sealed_model_id(sys.argv[2], jev_judge.resolve_backend()))
except jev_judge.JudgeError as e:
    sys.exit(f\"report.sh: {e}\")" "$REPO/judge/judges" "$JUDGE_MODEL_ID") \
        || fail "could not resolve the judge route for the sealed model id (its output above says why)"
    fi
  fi
  # The pack's published contract (compiler/contracts/<id>/<version>.json for its contract_ref) goes to the page build
  # with the SHA-256 of its bytes, so the page reads each rule's tier as the rollup does: an informational rule
  # is shown with its verdict and never decides (capsule-viewer#1044). Checked here, before anything is judged
  # or sealed: a contract that disagrees with the compiled pack, a pack that marks a rule informational with no
  # contract published, or a capsulectl whose build has no --contract when the pack marks one, is refused. A
  # pack with none published (tau2-airline-policy, everyday-rules) builds untiered, as before. A case shelf's
  # page is built by run_case_set.py, which checks the same again before it reads the shelf.
  CONTRACT_JSON=$(python3 "$REPO/compiler/published_contracts.py" handoff --spec "$SPEC" --capsulectl "$CAPSULECTL" \
    --snapshot-dir "$WORK") \
    || { echo "report.sh: the page cannot be built with the pack's contract (above); nothing was judged" >&2; exit 2; }
  # Each value read on its own, as a whole (a path may hold any character), and a failed read stops the run.
  CONTRACT_FILE=$(jq -er 'if (.args | length) == 0 then "" else .args[1] end' <<<"$CONTRACT_JSON") \
    || fail "could not read the contract handoff (above); nothing was judged"
  CONTRACT_DIGEST=$(jq -er '.sha256 // ""' <<<"$CONTRACT_JSON") || fail "could not read the contract handoff; nothing was judged"
  CONTRACT_NOTICE=$(jq -er '.notice // ""' <<<"$CONTRACT_JSON") || fail "could not read the contract handoff; nothing was judged"
  if [[ -n "$CONTRACT_FILE" ]]; then CONTRACT_ARGS=(--contract "$CONTRACT_FILE" --contract-digest "$CONTRACT_DIGEST"); fi
  if [[ -n "$CONTRACT_NOTICE" ]]; then echo "report.sh: $CONTRACT_NOTICE" >&2; fi
  # The pack's page: its presentation block and the wording pack the page is built with (its own unless
  # --wording was given), checked before anything is judged. The pack-compiler convention
  # (compiler/pack_compile.py): a compiled.json has a presentation.json beside it.
  # `${SPEC/compiled.json/presentation.json}` is a no-op for a --spec not named compiled.json, so that is
  # guarded rather than reading a contract as its own presentation file.
  candidate="${SPEC/compiled.json/presentation.json}"
  if [[ "$candidate" != "$SPEC" && -f "$candidate" ]]; then
    PRESENTATION_JSON="$candidate"
    WORDING_CHECK_ARGS=()
    if [[ -n "$WORDING" ]]; then WORDING_CHECK_ARGS=(--wording "$WORDING" --wording-digest "$WORDING_DIGEST"); fi
    PAGE_JSON=$(python3 "$REPO/compiler/wire_presentation.py" check --presentation "$PRESENTATION_JSON" --capsulectl "$CAPSULECTL" \
      ${WORDING_CHECK_ARGS[@]+"${WORDING_CHECK_ARGS[@]}"}) \
      || { echo "report.sh: the pack's page cannot be built (above); nothing was judged" >&2; exit 2; }
    PACK_CARD=$(jq -er '.card' <<<"$PAGE_JSON") || fail "could not read the page check; nothing was judged"
    WORDING=$(jq -er '.wording' <<<"$PAGE_JSON") || fail "could not read the page check; nothing was judged"
    WORDING_DIGEST=$(jq -er '.wording_digest' <<<"$PAGE_JSON") || fail "could not read the page check; nothing was judged"
  fi
  # A pack that declares a calendar view gets its calendar or no page (Sherlock2, evidencebook-skills#916): a
  # capsulectl that cannot append its rows or pass the views to the build is refused here, before a judge is
  # paid or anything is sealed. Its record says which way the page went (write_calendar_record).
  set +e
  CALENDAR_JSON=$(python3 "$REPO/judge/calendar_rows.py" preflight --spec "$SPEC" --capsulectl "$CAPSULECTL")
  calendar_rc=$?
  set -e
  if [[ "$calendar_rc" -eq 4 ]]; then
    CALENDAR_PACK=true
    write_calendar_record "none: this capsulectl cannot draw the pack's calendar (above); nothing was judged and no page was written"
    exit 2
  fi
  [[ "$calendar_rc" -eq 0 ]] || fail "the calendar preflight failed (above); nothing was judged"
  # (Not `jq -e`: it fails on the answer false.)
  CALENDAR_PACK=$(jq -r '.calendar' <<<"$CALENDAR_JSON") && [[ "$CALENDAR_PACK" == true || "$CALENDAR_PACK" == false ]] \
    || fail "could not read the calendar preflight; nothing was judged"
  # Which way the range is reported, settled before anything is judged or sealed, so a report that cannot be
  # built is refused before a judge is paid. A store that cannot be read stops here, never read as no shelf.
  count_case_books
  if [[ "$CASE_BOOKS" -gt 0 ]]; then
    [[ "$ATTACH_ORIGINALS" -eq 0 && "$RECEIPTS_GIVEN" -eq 0 ]] \
      || fail "--attach-input-originals and --receipts do not apply to a report over case books (judge/run_case_set.py builds it); nothing was judged"
    resolve_holder_key
    # Every case book of the range is read once, strictly, before anything is judged or sealed: the daily runs
    # below read a book only when their day needs it, so a book that cannot be read stops the report here.
    step "run_daily.py --check-shelf: the case books of ${DATES[0]} to $LAST_DATE, read once before any judging"
    python3 "$REPO/judge/run_daily.py" --check-shelf --profile "$PROFILE" --capsulectl "$CAPSULECTL" \
      --from "${DATES[0]}" --to "$LAST_DATE" \
      || fail "a case book of ${DATES[0]} to $LAST_DATE cannot be read (above); nothing was judged"
  else
    [[ "$SUBJECT_TIER" != "shared" ]] \
      || fail "--subject-tier shared applies to a report over case books: this profile has none, and the rollup's bundle would carry each conversation's text with the customer's own id; nothing was judged"
    # Since #755 every backfill writes case books and the daily run judges only those: a profile with none
    # gets no new judgment, and the rollup below reports the clause reports its own book already holds.
    printf 'note: profile %s has no case books; the daily runs judge nothing, and the report covers only the clause reports its own book already holds\n' "$PROFILE" >&2
  fi
  # One process for the whole range (DATES is one day after another): it resolves the judge pin once and runs each
  # day as a run of that day alone does, so a month is not thirty-one interpreter starts and judge descriptions.
  step "daily-judge-and-close: ${DATES[0]} to $LAST_DATE (JEV_JUDGE_BACKEND=$JEV_JUDGE_BACKEND)"
  python3 "$REPO/judge/run_daily.py" --profile "$PROFILE" --spec "$SPEC" --capsulectl "$CAPSULECTL" \
    --judge-cmd "$JUDGE_CMD" --judge-model-id "$EFFECTIVE_MODEL_ID" --date "${DATES[0]}" --through "$LAST_DATE" \
    --out "$WORK/runs" \
    || fail "daily judge-and-close failed (its output above says which day and why); nothing was reported"
  # A profile with a case shelf (one case book per ticket, evidencebook#1209): a Result over case books cites
  # each case through its case_bundle, which only judge/run_case_set.py builds, so it reports the range. It
  # judges nothing (--reuse-only: a case the daily runs above did not judge, such as one imported while they
  # ran, is refused, naming its day), under the same pin (the same judge command, backend and model id, its
  # mock note added by run_case_set.py's effective_model_id as above), and builds and checks the page
  # (evidencebook-skills#833).
  if [[ "$CASE_BOOKS" -gt 0 ]]; then
    # One unnamed day reads "<day> (UTC)", run_case_set.py's own default form (#1216), not "<day> to <day>"; a
    # named period keeps its label, which states the window on purpose.
    CASE_SET_LABEL=$PERIOD_LABEL
    if [[ -z "$PERIOD" && ${#DATES[@]} -eq 1 ]]; then CASE_SET_LABEL="${DATES[0]} (UTC)"; fi
    CASE_SET_ARGS=(--judge-backend "$JUDGE_BACKEND" --judge-model-id "$JUDGE_MODEL_ID" --period-label "$CASE_SET_LABEL")
    if [[ "$JUDGE_CMD_GIVEN" -eq 1 ]]; then CASE_SET_ARGS+=(--judge-cmd "$JUDGE_CMD"); fi
    if [[ -n "$CARD" ]]; then CASE_SET_ARGS+=(--card "$CARD"); fi
    if [[ -n "$WORDING" ]]; then CASE_SET_ARGS+=(--wording "$WORDING" --wording-digest "$WORDING_DIGEST"); fi
    if [[ -n "$TITLE_OVERRIDE" ]]; then CASE_SET_ARGS+=(--title "$TITLE_OVERRIDE"); fi
    if [[ "$SEAL" -eq 1 ]]; then CASE_SET_ARGS+=(--seal); fi
    CASE_SET_ARGS+=(${SUBJECT_ARGS[@]+"${SUBJECT_ARGS[@]}"})
    case_set_report --reuse-only "${CASE_SET_ARGS[@]}"
  fi
  step "rollup_day.py: the all-required rollup, pin-scoped to the current compiled pack"
  # rollup_day.py recomputes the judge pin to scope the rollup to it, and the pin
  # covers the instruction template the judge command reports: it needs the same
  # --judge-cmd run_daily.py was given (without it, it stops with evidence unavailable).
  python3 "$REPO/judge/rollup_day.py" --profile "$PROFILE" --spec "$SPEC" --capsulectl "$CAPSULECTL" \
    --generated-at "$GENERATED_AT" --judge-cmd "$JUDGE_CMD" --judge-model-id "$EFFECTIVE_MODEL_ID" \
    ${SUBJECT_ARGS[@]+"${SUBJECT_ARGS[@]}"} --out "$WORK/rollup"
  DEFAULT_CARD=${PACK_CARD:-outcome}
fi

# The results this run reports on; merge if more than one. $WORK is this
# run's own fresh directory, so nothing from an earlier run is in it.
if [[ "$MODE" == "judged" ]]; then
  # rollup_day.py writes every day in the book under this pin (and an
  # unknown-period file): take the days in the range that have one. A day with no
  # records has no result: it is an empty day, shown "not run" and never as zero
  # (capsule-viewer docs/design/report-views.md; Sherlock2's ruling on #747), and
  # it does not stop the run. A range with no result at all still does, below.
  DAY_RESULTS=() EMPTY_DAYS=()
  for day in "${DATES[@]}"; do
    f="$WORK/rollup/result-v0-$day.json"
    if [[ -f "$f" ]]; then DAY_RESULTS+=("$f"); continue; fi
    # No result is an empty day only when run_daily.py read no case that day: a day whose
    # cases were all kept out of the rollup (conflicting verdicts, a missing clause) is
    # not "not run", and still stops the run.
    cases=$(jq -r '.cases // empty' "$WORK/runs/day-$day/run.json" 2>/dev/null || true)
    [[ "$cases" == "0" ]] \
      || fail "no judged result for $day (rollup_day.py wrote none, and the day's run does not say it had no cases) -- not reporting a range with a day left out of the rollup"
    EMPTY_DAYS+=("$day")
  done
  if [[ ${#EMPTY_DAYS[@]} -gt 0 ]]; then
    printf '%s\n' "${EMPTY_DAYS[@]}" > "$WORK/empty-days.txt"
    step "empty days, shown as not run (no records, so no judged result): ${EMPTY_DAYS[*]}"
  fi
else
  # report_spec.py already kept only --date-from..--date-to; an evaluator wrote one window.
  shopt -s nullglob
  DAY_RESULTS=("$WORK"/rollup/result-v0-*.json)
  shopt -u nullglob
fi
[[ ${#DAY_RESULTS[@]} -ge 1 ]] || fail "no result-v0-*.json written for ${DATES[0]}..$LAST_DATE -- nothing to report on"
# The week's calibration summaries and ratings (rollup_day.py's calibration-records.json, judged path
# only) are cited in the Result as calibration claims, which only the merge adds: so a Result that has
# any goes through merge_results.py even for one day.
CALIBRATION_ARGS=()
if [[ "$MODE" == "judged" && -f "$WORK/rollup/calibration-records.json" && "$(jq '.summaries | length' "$WORK/rollup/calibration-records.json")" -gt 0 ]]; then
  CALIBRATION_ARGS=(--calibration-records "$WORK/rollup/calibration-records.json" --window-from "${DATES[0]}" --window-to "$LAST_DATE")
fi
if [[ ${#DAY_RESULTS[@]} -eq 1 && ${#DATES[@]} -eq 1 && ${#CALIBRATION_ARGS[@]} -eq 0 && -z "$PERIOD" ]]; then
  RESULT_V0="${DAY_RESULTS[0]}"
else
  step "merge_results.py: combine ${#DAY_RESULTS[@]} days into one Result v0"
  RESULT_V0="$WORK/result-v0-merged.json"
  # merge_results.py composes the title from the spec's own name (result_v0.report_title),
  # so only ASCII crosses the shell here.
  python3 "$REPO/judge/merge_results.py" --spec "$SPEC" --period "$PERIOD_LABEL" \
    --generated-at "$GENERATED_AT" --out "$RESULT_V0" ${CALIBRATION_ARGS[@]+"${CALIBRATION_ARGS[@]}"} "${DAY_RESULTS[@]}"
fi

# --title goes into the Result's own view.title before it is sealed, so the
# page's title is the signed one, never a post-seal replacement.
if [[ -n "$TITLE_OVERRIDE" ]]; then
  step "set the Result v0's view.title before sealing"
  TITLED_RESULT_V0="$WORK/result-v0-titled.json"
  python3 -c "
import json, sys
doc = json.load(open(sys.argv[1]))
doc.setdefault('view', {})['title'] = sys.argv[3]
json.dump(doc, open(sys.argv[2], 'w'), indent=2)
" "$RESULT_V0" "$TITLED_RESULT_V0" "$TITLE_OVERRIDE"
  RESULT_V0="$TITLED_RESULT_V0"
fi

# The calendar's rows: a pack that declares a calendar view has its days' daily_run and case rows
# appended to the book, and the Result is built over the dataset plan that selects them, so the
# viewer's calendar draws (evidencebook-skills#747). Any other pack builds the Result as before. A pack
# that declares one gets it or no page (#916): the preflight above refused a capsulectl that cannot draw it,
# and any failure here stops the run.
PLAN_ARGS=()
if [[ "$MODE" == "judged" && "$CALENDAR_PACK" == "true" ]]; then
  DAY_ARGS=()
  for f in "${DAY_RESULTS[@]}"; do
    base=$(basename "$f" .json)
    DAY_ARGS+=(--day-result "${base#result-v0-}=$f")
  done
  step "calendar rows: append the days' daily_run and case rows, plan the dataset"
  set +e
  python3 "$REPO/judge/calendar_rows.py" --profile "$PROFILE" --spec "$SPEC" --capsulectl "$CAPSULECTL" \
    --first "${DATES[0]}" --last "$LAST_DATE" --plan-out "$WORK/calendar-plan.json" "${DAY_ARGS[@]}"
  rows_rc=$?
  set -e
  if [[ "$rows_rc" -ne 0 ]]; then
    write_calendar_record "none: the calendar rows could not be appended or planned (calendar_rows.py exit $rows_rc); no page was written"
    fail "calendar rows: could not append the rows or plan the dataset (its output above says why); no page was written"
  fi
  PLAN_ARGS=(--plan "$WORK/calendar-plan.json")
fi

step "capsulectl book result build: seal the Result v0 into the book"
core "$WORK/result-build.json" "$CAPSULECTL" book result build --profile "$PROFILE" --result "$RESULT_V0" \
  --out "$WORK/result-sealed.json" ${PLAN_ARGS[@]+"${PLAN_ARGS[@]}"}
RESULT_CAPSULE=$(jq -r '.record_id' "$WORK/result-build.json")
[[ -n "$RESULT_CAPSULE" && "$RESULT_CAPSULE" != "null" ]] || fail "book result build printed no .record_id"

step "cll checkpoint create: a fresh checkpoint covering the just-sealed Result v0"
core "$WORK/checkpoint-create.json" "$CAPSULECTL" cll checkpoint create --profile "$PROFILE"

step "capsulectl disclose: assemble the Evidence Bundle rooted at the sealed Result v0"
DISCLOSE_EXTRA=()
if [[ "$ATTACH_ORIGINALS" -eq 1 ]]; then DISCLOSE_EXTRA+=(--attach-input-originals); fi
core "$WORK/disclose.out" "$CAPSULECTL" disclose --profile "$PROFILE" --root "$RESULT_CAPSULE" --closure-depth 2 \
  ${DISCLOSE_EXTRA[@]+"${DISCLOSE_EXTRA[@]}"} --out "$WORK/bundle.json"
uncheckpointed=$(python3 -c "import json,sys; d=json.load(open(sys.argv[1])); print(len(d['records']) - len(d.get('completeness_certificate',{}).get('memberships',{})))" "$WORK/bundle.json")
[[ "$uncheckpointed" -eq 0 ]] || fail "$uncheckpointed records in the disclosed bundle have no membership entry"
BUNDLE="$WORK/bundle.json"

if [[ -n "$WORDING" && "$MODE" == "evaluator" ]]; then
  step "select the contract-report view: the wording pack's row words are read by it"
  python3 "$REPO/compiler/wire_presentation.py" opt-in --bundle "$BUNDLE" --out "$WORK/bundle-contract-report.json" \
    || fail "could not add the contract-report/v1 opt-in to the bundle"
  BUNDLE="$WORK/bundle-contract-report.json"
fi

if [[ -n "$PRESENTATION_JSON" ]]; then
  step "wire the pack's presentation block into the bundle"
  BUNDLE="$WORK/bundle-wired.json"
  python3 "$REPO/compiler/wire_presentation.py" --bundle "$WORK/bundle.json" \
    --presentation "$PRESENTATION_JSON" --out "$BUNDLE" \
    || fail "could not wire $PRESENTATION_JSON into the bundle"
fi
CARD=${CARD:-$DEFAULT_CARD}

PRESENTATION_FILE="$WORK/presentation.json"
# The title the page shows is the sealed Result's own (--title, if given, was
# written into it before sealing).
python3 -c "
import json, sys
json.dump({'title': json.load(open(sys.argv[1]))['view']['title']}, open(sys.argv[2], 'w'))
" "$RESULT_V0" "$PRESENTATION_FILE"

# The page is built beside --out and reaches it only once it is built (and, with --seal, checked): stage_page.
stage_page
REPORT_EXTRA=() WORDING_ARGS=() RECEIPTS_ARGS=() CHARTS_ARGS=()
if [[ "$RECEIPTS_GIVEN" -eq 1 ]]; then RECEIPTS_ARGS=(--receipts "$RECEIPTS" --require-receipt-state ${ACCEPT_REFUSED[@]+"${ACCEPT_REFUSED[@]}"}); fi
if [[ -n "$WORDING" ]]; then WORDING_ARGS=(--wording "$WORDING" --wording-digest "$WORDING_DIGEST"); fi
if [[ "$SEAL" -eq 1 ]]; then REPORT_EXTRA+=(--seal); fi
# The pack's chart views (compiler/chart_views.py, the declarations its presentation.json carries) are
# drawn only when the build is given them with --charts, over the sealed dataset the calendar rows' plan
# selected (evidencebook-skills#747); a pack with a calendar view always has that plan here (#916).
if [[ ${#PLAN_ARGS[@]} -gt 0 ]]; then
  python3 "$REPO/judge/calendar_rows.py" charts --spec "$SPEC" --out "$WORK/charts.json" || {
    write_calendar_record "none: the pack's chart views could not be written; no page was written"
    fail "could not write the pack's chart views (above); no page was written"; }
  CHARTS_ARGS=(--charts "$WORK/charts.json")
fi
step "capsulectl book report build: render $PAGE (--card $CARD${REPORT_EXTRA[@]+ ${REPORT_EXTRA[*]}}${CHARTS_ARGS[@]+ ${CHARTS_ARGS[*]}})"
build_page() {
  "$CAPSULECTL" book report build --profile "$PROFILE" --bundle "$BUNDLE" --card "$CARD" \
    --presentation "$PRESENTATION_FILE" --out "$PAGE" ${REPORT_EXTRA[@]+"${REPORT_EXTRA[@]}"} \
    ${WORDING_ARGS[@]+"${WORDING_ARGS[@]}"} ${RECEIPTS_ARGS[@]+"${RECEIPTS_ARGS[@]}"} \
    ${CONTRACT_ARGS[@]+"${CONTRACT_ARGS[@]}"} "$@"
}
# The build's answer names the page by the path it was built at, which is removed on exit: it is printed (and
# kept as report-build.json) naming where the page is once this run is done with it (build_record).
build_record() {
  jq --arg page "$1" 'if type == "object" and has("report") then .report = $page else . end' "$WORK/report-build.json" \
    >"$WORK/report-build.json.tmp" 2>/dev/null && mv "$WORK/report-build.json.tmp" "$WORK/report-build.json" \
    || rm -f "$WORK/report-build.json.tmp"  # not one JSON document: kept as it was printed
  cat "$WORK/report-build.json"
}
if ! build_page ${CHARTS_ARGS[@]+"${CHARTS_ARGS[@]}"} 2>"$WORK/report-build.err" >"$WORK/report-build.json"; then
  # A build that wrote the page and then failed (sealing it, say) leaves it in the run directory, never handed over.
  NOT_HANDED="no page was handed over to --out"
  if [[ -f "$PAGE" ]]; then
    mv "$PAGE" "$WORK/report.html"; build_record "$WORK/report.html" >&2
    NOT_HANDED="$NOT_HANDED (the page the build wrote stays in $WORK/report.html)"
  else
    cat "$WORK/report-build.json" >&2
  fi
  [[ ! -s "$WORK/report-build.json" ]] || CHILD=$(cat "$WORK/report-build.json")
  cat "$WORK/report-build.err" >&2
  # A viewer older than capsule-viewer#819 refuses a week or an open month, and a capsulectl from before
  # evidencebook#1226 refuses a calendar lane with no rows: the run stops (calendar_rows.py refusal names the
  # release that draws it), and is never rebuilt without the calendar (#916). Any other refusal stops it too.
  if [[ ${#CHARTS_ARGS[@]} -gt 0 ]] && ! python3 "$REPO/judge/calendar_rows.py" refusal <"$WORK/report-build.err"; then
    write_calendar_record "none: this capsulectl's viewer refused to draw the calendar over ${DATES[0]} to $LAST_DATE; $NOT_HANDED"
    fail "the calendar over ${DATES[0]} to $LAST_DATE was refused (above); $NOT_HANDED"
  fi
  write_calendar_record "none: book report build failed; $NOT_HANDED"
  fail "book report build failed; $NOT_HANDED"
else
  cat "$WORK/report-build.err" >&2
fi
[[ -f "$PAGE" ]] || fail "report.html was not written"

if [[ "$SEAL" -eq 1 ]]; then
  step "capsulectl book report check: the page must be the one the book sealed"
  set +e
  "$CAPSULECTL" book report check --profile "$PROFILE" --page "$PAGE" >"$WORK/report-check.json" 2>"$WORK/report-check.err"
  checked=$?
  set -e
  # The check's answer is stdout's; a failed command's own object is left for finish to print once.
  if grep -q capsule-cli-result/v1 "$WORK/report-check.json"; then
    CHILD=$(cat "$WORK/report-check.json"); cat "$WORK/report-check.json" >&2
  else
    cat "$WORK/report-check.json"
  fi
  verdict=$(jq -r '"\(.page) \(.bundle_verification // .verification)"' "$WORK/report-check.json" 2>/dev/null || true)
  if [[ "$checked" -ne 0 || "$verdict" != "match VALID" ]]; then
    cat "$WORK/report-check.err" >&2
    mv "$PAGE" "$WORK/report.html"
    build_record "$WORK/report.html" >&2
    write_calendar_record "none: report check did not match; no page was handed over"
    fail "report check did not match (exit $checked, page and verification: ${verdict:-none}); the page is not handed over, it stays in $WORK/report.html"
  fi
fi
if [[ "$SEAL" -eq 1 ]]; then publish_mode=replace; else publish_mode=new; fi
if ! publish_page "$publish_mode"; then
  mv "$PAGE" "$WORK/report.html"
  build_record "$WORK/report.html"
  write_calendar_record "none: the page was built but not handed over (--out was refused)"
  fail "the page was not handed over (above); it stays in $WORK/report.html"
fi
build_record "$OUT"
# A settlement page holds no record payload (actionstate#2908). The node owner also gets a second page that
# keeps them and names each exchange; it is never sealed, never --out, and nothing hands it on.
if [[ "${EVALUATOR:-}" == "inference_deals" ]]; then
  OWNER_OUT="${OUT%.html}-owner.html"
  REPORT_EXTRA=(--owner-page --exchanges "$WORK/rollup/exchanges.json")
  # Built under its own name, which the page's check line states. It replaces only an earlier page of its own:
  # anything else at that name may be a file the person hands on.
  mkdir "$PAGE_DIR/mine"
  PAGE="$PAGE_DIR/mine/$(basename "$OWNER_OUT")"
  if [[ -e "$OWNER_OUT" || -L "$OWNER_OUT" ]] && ! grep -qF '<div class="aac-banner" data-settlement-owner role="status"' "$OWNER_OUT" 2>/dev/null; then
    echo "report.sh: $OWNER_OUT exists and is not your own page, so it was left as it is and no own page was written" >&2
  elif build_page ${CHARTS_ARGS[@]+"${CHARTS_ARGS[@]}"} >"$WORK/owner-build.json" 2>"$WORK/owner-build.err" && mv -f "$PAGE" "$OWNER_OUT"; then
    echo "your own page, with the full records (do not forward it): $OWNER_OUT"
  else
    cat "$WORK/owner-build.err" >&2
    echo "report.sh: your own page was not written; the report at $OUT is complete" >&2
  fi
fi
if [[ ${#CHARTS_ARGS[@]} -gt 0 ]]; then write_calendar_record "drawn"
elif [[ "$MODE" == "no-judge" ]]; then write_calendar_record "none: a report spec declares no calendar view"
else write_calendar_record "none: the pack declares no calendar view"; fi
if [[ "$SEAL" -eq 1 ]]; then
  printf 'sealed and checked: report check says match, embedded evidence VALID; bundle %s\n' "$BUNDLE"
fi

printf '\nreport complete -- %s (%s bytes)\n' "$OUT" "$(stat -c%s "$OUT" 2>/dev/null || stat -f%z "$OUT")"
DONE=1
