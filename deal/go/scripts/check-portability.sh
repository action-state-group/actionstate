#!/usr/bin/env bash
# check-portability.sh -- a deal's shared copy and its exported records stand
# on their own (capsule-cli#243, Buyer Completion Part E):
#   1. run the deal plugin's flow on a deal store on an evidence-book shelf:
#      init and open (typed records) with capsulectl-deal v0.1.4, the last
#      release that opens an x-deal-v0 deal (evidencebook#1279), then check
#      and act with this build;
#   2. share it (`deal report --share counterparty --html`) and export its
#      records (`deal export`);
#   3. delete the session: the profile, its keys, the deal store and the
#      plugins;
#   4. with capsulectl alone (no plugin, no profile, no network), check both
#      layers. What `capsulectl verify --bundle` says of the deal's copy
#      depends on the core: one before capsule-evidence#1599 says VALID, a
#      later one says INCOMPLETE (exit 11) and names the deal parts it did not
#      read. With the deal plugin, both say VALID.
#        the page: opened offline in headless Chrome it renders the deal,
#          says none of its bundle's checks failed and its text is sealed, and
#          `capsulectl verify --bundle` answers as above;
#        the records: each exported typed record is the exact payload a
#          bundle record commits to, the chain links, and the facts they
#          carry (what was authorized, checked and done, for how much) are
#          the ones the page shows.
#   5. prove the check catches a broken copy: an edited bundle, a bundle
#      with a record dropped and an edited exported record each fail it.
#
#   scripts/check-portability.sh            # uses CAPSULECTL if set, else builds
#
# Needs bash, awk, jq, perl, python3, shasum or sha256sum, and Chrome or Chromium
# (CHROME, or google-chrome, chromium, chromium-browser, or macOS's Google
# Chrome). Touches nothing outside its own temp directory.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# The x-deal-v0 profile's example materiality predicate: this module's own
# dealprofile/x-deal-v0 (it was the root module's before evidencebook#1293).
neutral="$root/dealprofile/x-deal-v0/materiality-predicate/neutral.json"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
# shellcheck source=/dev/null
source "$root/scripts/lib/page-checks.sh"
find_chrome || { echo "check-portability: no Chrome or Chromium found (set CHROME)" >&2; exit 2; }
# render PAGE, in place of page-checks.sh's: a packed page (evidencebook#2102) draws after it has loaded, so a
# --dump-dom under a time budget can come before it is drawn. judge/tests/dump_dom.py waits for the page's own
# ready state (#2988); the wrapper keeps the same flags, so the page still resolves no host name.
dumper="$root/../../judge/tests"
cat >"$work/dump.py" <<'PY'
import sys

sys.path.insert(0, sys.argv.pop(1))
import dump_dom

# A refused page draws no Technical details, so dump_dom alone waits 90 s for them: its failed pill is ready too.
ready = "document.querySelectorAll('[data-technical-details] h3.td-h').length >= 3"
assert ready in dump_dom.READ, "dump_dom.py's ready condition changed"
dump_dom.READ = dump_dom.READ.replace(ready, ready + """ || document.querySelector('.cv-pill[data-verify="failed"]')""")
print(dump_dom.dump(*sys.argv[1:4]))
PY
printf '#!/usr/bin/env bash\nexec %q --no-sandbox --no-first-run %q "$@"\n' "$chrome" '--host-resolver-rules=MAP * ~NOTFOUND' >"$work/chrome"
chmod +x "$work/chrome"
render() {
  local page
  page="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
  # shellcheck disable=SC2154 # hook is page-checks.sh's
  awk -v hook="$hook" '!done && (i = index($0, "<head>")) {$0 = substr($0, 1, i + 5) hook substr($0, i + 6); done = 1} {print}' "$page" >"$page.probe.html"
  python3 -B "$work/dump.py" "$dumper" "$work/chrome" "file://$page.probe.html" "$page.profile" >"$page.dom" 2>"$page.chrome.log" ||
    tail -n 3 "$page.chrome.log" >&2
  rm -rf "$page.profile"
}
if command -v sha256sum >/dev/null 2>&1; then sha256() { sha256sum | cut -c1-64; }; else sha256() { shasum -a 256 | cut -c1-64; }; fi

mkdir -p "$work/bin"
if [[ -n "${CAPSULECTL:-}" ]]; then
  ln -s "$CAPSULECTL" "$work/bin/capsulectl"
else
  (cd "$root" && go build -o "$work/bin/capsulectl" github.com/action-state-group/capsule-evidence/capsulectl/cmd/capsulectl)
fi
export PATH="$work/bin:$PATH"

# core_is_new VERSION: the capsulectl module at VERSION has capsule-evidence#1599, whose verify --bundle answers
# for the whole file. A pseudo-version has it from that commit's time on; a release version above v0.1.33, the
# last tagged without it.
core_is_new() {
  local at
  at=$(printf '%s' "$1" | sed -nE 's/^.*[-.]([0-9]{14})-[0-9a-f]{12}$/\1/p')
  if [[ -n "$at" ]]; then
    [[ "$at" -ge 20261231092932 ]]
  else
    [[ "$(printf '%s\n' "$1" v0.1.33 | sort -V | tail -n 1)" != v0.1.33 ]]
  fi
}
core_is_old() { ! core_is_new "$1"; }
check "a core before capsule-evidence#1599 is told from one after it" core_is_old v0.1.33
check "and by a pseudo-version's time: before" core_is_old v0.1.34-0.20261231063735-2162c8bf46c4
check "and after" core_is_new v0.1.34-0.20261231092932-e3a59d66440d
check "and a release after v0.1.33" core_is_new v0.1.34
core_version=$(go version -m "$work/bin/capsulectl" |
  awk '($1 == "mod" || $1 == "dep") && $2 == "github.com/action-state-group/capsule-evidence/capsulectl" { print $3; exit }')
[[ "$core_version" == v[0-9]* ]] || { echo "check-portability: cannot read the capsulectl module version of the core (${core_version:-none})" >&2; exit 2; }
if core_is_new "$core_version"; then new_core=true; else new_core=false; fi
echo "     the core is capsulectl $core_version (answers for the whole file: $new_core)"

# The session: its own home, config, plugin root and deal store.
session="$work/session"
mkdir -p "$session/home" "$session/config"
mkdir -m 0700 "$session/plugins"
(cd "$root" && go build -o "$session/plugins/capsulectl-deal" ./cmd/capsulectl-deal)
# presentation build is a plugin since capsule-cli#719.
(cd "$root" && go build -o "$session/plugins/capsulectl-presentation" github.com/action-state-group/actionstate/internal/plugin/cmd/capsulectl-presentation)
# This build opens no x-deal-v0 deal (evidencebook#1279): v0.1.4, in a plugin
# root of its own, makes the store and opens the deal, as a deal made before
# the removal was.
mkdir -m 0700 "$session/plugins-v014"
(cd "$root" && GOBIN="$session/plugins-v014" go install github.com/action-state-group/evidencebook/capsulectl/cmd/capsulectl-deal@v0.1.4)
mkdir "$work/out"

# 1-2. The synthetic retail-checkout demo, sealed in typed records, shared
# with the counterparty and exported.
demo="$root/../../skills/deal/demo/retail-checkout"
(
  cd "$session"
  export HOME="$session/home" XDG_CONFIG_HOME="$session/config" CAPSULECTL_PLUGIN_ROOTS="$session/plugins" CAPSULE_DEAL_CHECK_URL=
  v014() { CAPSULECTL_PLUGIN_ROOTS="$session/plugins-v014" capsulectl "$@"; }
  v014 deal init --profile deal --dir ./deal --no-witness --materiality "$neutral" >/dev/null
  # x-deal-v1 is the default; this script walks an x-deal-v0 deal (evidencebook#626, #656).
  v014 --profile deal deal set-version x-deal-v0 >/dev/null
  # A buyer's typed deal that allows pay opens on the user's yes to the rendered line.
  jq '.intent.confirmed = "yes"' "$demo/open.json" >open.json
  line=$(v014 --profile deal deal open --records typed --authority-line --input open.json | jq -er .authority_line)
  jq --arg line "$line" '.intent.rendered = $line' open.json >open-shown.json && mv open-shown.json open.json
  id=$(v014 --profile deal deal open --records typed --input open.json | jq -er .deal_id)
  verdict=$(capsulectl --profile deal deal check --deal "$id" --input "$demo/check-pay.json" | jq -r .verdict)
  [[ "$verdict" == pass ]] || { echo "the demo's check did not pass: $verdict" >&2; exit 1; }
  capsulectl --profile deal deal note --deal "$id" --kind act --input "$demo/act-pay.json" >/dev/null
  capsulectl --profile deal deal report --deal "$id" --html "$work/out/recipient.html" --share counterparty --to "Example Stickers" >/dev/null
  capsulectl --profile deal deal export --deal "$id" --output "$work/out/records.json" >/dev/null
  echo "$id" >"$work/out/deal-id"
) >"$work/session.log" 2>&1 || { echo "FAIL the deal flow ran" >&2; cat "$work/session.log" >&2; exit 1; }
echo "ok   the deal flow ran: open (v0.1.4), check, act, share, export"
deal_id=$(cat "$work/out/deal-id")

# The deal and presentation plugins, kept apart for the one check of step 4 that has them.
mkdir -m 0700 "$work/reader-plugins"
cp "$session/plugins/capsulectl-deal" "$session/plugins/capsulectl-presentation" "$work/reader-plugins/"

# 3. Delete the session.
rm -rf "$session"
check "the session is deleted (profile, keys, deal store, plugins)" test ! -e "$session"

# 4. From here on capsulectl alone: an empty home, config and plugin root.
export HOME="$work/stock/home" XDG_CONFIG_HOME="$work/stock/config" CAPSULECTL_PLUGIN_ROOTS="$work/stock/plugins"
mkdir -p "$HOME" "$XDG_CONFIG_HOME" "$CAPSULECTL_PLUGIN_ROOTS"
stock() { ! capsulectl deal --help >/dev/null 2>&1; }
check "capsulectl here has no deal plugin" stock

# portable PAGE RECORDS: every check of the two layers on a shared page and
# an exported records file, in a directory of its own. It prints its checks
# and returns 1 if any failed.
portable() {
  local page="$1" records="$2" dir saved="$fail" status
  dir="$(mktemp -d "$work/check.XXXXXX")"
  cp "$page" "$dir/page.html"
  cp "$records" "$dir/records.json"
  fail=0
  (
    cd "$dir"
    portable_checks
    exit "$fail"
  ) && status=0 || status=1
  fail="$saved"
  return "$status"
}

portable_checks() {
  # The page layer.
  capsulectl verify --bundle page.html >verify.json 2>/dev/null && verdict=0 || verdict=$?
  check "verify --bundle: says what this core can of the copy" core_says "$verdict" verify.json
  check "the page loads nothing from the network" no_remote page.html
  render page.html
  check "the page ran offline with no console.error, uncaught error or unhandled rejection" no_render_errors page.html.dom
  # The pill element itself: the page's stylesheet names data-verify values too.
  # The page verifies its bundle in the browser, checkpoint signature
  # included (capsule-viewer 0.4.0), with no check unrun. No witness covers
  # its log, so it reads incomplete, never verified (capsule-viewer#1320).
  check "the page says its unwitnessed bundle is incomplete" contains page.html.dom 'class="cv-pill" data-verify="incomplete"'
  check "the page ran every check" no_check_unrun page.html.dom
  # capsule-viewer's x-deal-v0 receipt module draws the page (evidencebook#869).
  check "the page renders the deal" contains page.html.dom 'class="cv-kit" data-receipt-module="capsuleviewer.receipt.unilateral/v0">'
  check "the page says its text is sealed and checked" contains page.html.dom 'data-sealed="x-deal-report"'
  page_bundle page.html >bundle.json
  check "every bundle record is on the deal's book" on_book bundle.json

  # The record layer: the exported records, read as neutral typed records.
  check "the exported records are the payloads the bundle's records commit to, in order" bound records.json bundle.json
  check "each record's prev is the digest of the one before it" chained records.json
  facts records.json >facts.txt || true
  check "the typed records carry the facts: authorized, proposed, checked DO, paid \$6.27 on the card rail" \
    contains facts.txt "authorized=pay proposed=pay:627:USD:max627 evaluated=DO paid=out:pay:627:USD:card"
  # Both layers state the same thing: each line the page shows for a step
  # is the one the typed record of that step implies.
  # Technical details names the count in section 2's own line, in place of the
  # "Records in this bundle: N records" heading (capsule-viewer#1160, 0.33.0).
  check "the page lists as many records as were exported" \
    contains page.html.dom "<p class=\"td-lede\">$(jq length records.json) records. Open a row"
  # step_line_present DOM LINE: a step-line paragraph reads "The receipt's
  # line: LINE" once its sourced spans are stripped (capsule-viewer#589).
  step_line_present() {
    perl -ne 'while (/<p data-sealed-text="step-line">(.*?)<\/p>/g) { ($t = $1) =~ s/<[^>]*>//g; print "$t\n" }' "$1" | grep -qxF "The receipt's line: $2"
  }
  local line
  line=$(record_line records.json proposed-action/v0 '"About to \(.action) \(money)"')
  check "the page shows what the proposed action says ($line)" step_line_present page.html.dom "$line"
  line=$(record_line records.json action-evaluation/v0 'if .disposition == "DO" and .findings == [] then "Check: no differences" else "(evaluated \(.disposition))" end')
  check "the page shows what the evaluation says ($line)" step_line_present page.html.dom "$line"
  # An act is its own item: the page says it once, as the item's line
  # (capsule-cli#341), and that line says what the action record says.
  local did
  # The receipt's modules draw each value as a sourced span (capsule-viewer#589).
  did=$(grep -o '<p data-sealed-text="item"><span [^>]*>[^<]*</span> · <span [^>]*>Did: [^<]*</span></p>' page.html.dom | sed 's/<[^>]*>//g; s/.* · //')
  line=$(record_line records.json action-record/v0 '"Did: \(.action) \(money)"')
  check "the page's line for the act says what the action record says ($line)" contains_text "$did" "$line "
  line=$(record_line records.json action-record/v0 '" on the \(.rail) rail"')
  check "and says how it was paid ($line)" contains_text "$did" "$line"
}

# core_says STATUS VERIFY_JSON: without the deal plugin, an older core passes the copy; a newer one passes what it
# reads and names the two parts it did not.
core_says() {
  if "$new_core"; then
    [[ "$1" -eq 11 ]] && jq -e '.verdict == "INCOMPLETE" and ([.not_read[].kind] | sort) == ["x-deal-report/v0", "x-deal-v0"]
      and (.say | contains("x-deal-report/v0") and contains("x-deal-v0"))' "$2" >/dev/null
  else
    [[ "$1" -eq 0 ]] && jq -e '.verdict == "VALID"' "$2" >/dev/null
  fi
}

# invalid PAGE: verify --bundle calls it INVALID, exit 1.
invalid() {
  local status out="$1.verify.json"
  capsulectl verify --bundle "$1" >"$out" 2>/dev/null && status=0 || status=$?
  [[ "$status" -eq 1 ]] && jq -e '.verdict == "INVALID"' "$out" >/dev/null
}

# with_the_plugin PAGE: with the deal plugin the copy is VALID, exit 0, and a newer core leaves nothing unread.
with_the_plugin() {
  local status out="$1.plugin.json"
  CAPSULECTL_PLUGIN_ROOTS="$work/reader-plugins" capsulectl verify --bundle "$1" >"$out" 2>/dev/null && status=0 || status=$?
  [[ "$status" -eq 0 ]] && jq -e --argjson new "$new_core" '.verdict == "VALID" and (($new | not) or ((.not_read // []) | length) == 0)' "$out" >/dev/null
}

# contains_text TEXT PART: TEXT holds PART.
contains_text() { [[ -n "$1" && "$1" == *"$2"* ]]; }

# The reasons the page names for the checks it did not run: the parenthesised
# codes of its banner detail. A page whose records and checkpoint verify runs
# every check (capsule-viewer 0.4.0: the browser verifies the checkpoint
# signature), so it names none; a regression that skips a check would put its
# code here.
unrun_reasons() { grep -o '<p class="cv-banner-detail" data-banner-detail="">[^<]*</p>' "$1" | grep -o '([a-z_][a-z_]*)' | tr '\n' ' '; }
no_check_unrun() { [[ -z "$(unrun_reasons "$1")" ]]; }

# record_line RECORDS TYPE FILTER: FILTER (jq) on the body of the one record
# of TYPE, with money its amount as the page writes it ($6.27); a stand-in
# that no page shows when there is not exactly one.
record_line() {
  jq -r --arg type "$2" 'def money: "$\(.amount_minor / 100 | floor).\(.amount_minor % 100 + 100 | tostring | .[1:])";
    [.[] | select(.type == $type) | .body] | if length == 1 then .[0] | '"$3"' else "(not one \($type))" end' "$1" 2>/dev/null || echo "(unreadable records)"
}

# on_book BUNDLE: every record is on the deal's evidence book (the deal store
# is a shelf of books, capsule-cli#242).
on_book() {
  jq -e --arg book "deal/$deal_id" '(.records | length) > 0 and all(.records[]; .evidence_record_header.book_id == $book)' "$1" >/dev/null
}

# no_remote PAGE: no element loads a resource from another origin.
no_remote() { ! grep -Eiq '(src|href|action)="(https?:)?//' "$1"; }

# record_digest: the SHA-256 of each exported record's exact bytes, one per
# line. jq re-serializes, so the bytes are first checked to be exactly the
# file's: "[" + the records, compact, comma-joined + "]".
record_digests() {
  local n i
  [[ "$(printf '[%s]' "$(jq -r '[.[] | tojson] | join(",")' "$1")")" == "$(cat "$1")" ]] || return 1
  n=$(jq length "$1")
  for ((i = 0; i < n; i++)); do jq -cj ".[$i]" "$1" | sha256; done
}
bound() { # records bundle
  local got want
  got=$(record_digests "$1") || return 1
  want=$(jq -r '.records | sort_by(.evidence_record_header.seq)[] | .evidence_record_header.payload_commitments | if length == 1 then .[0] else error("not one payload") end' "$2") || return 1
  [[ -n "$got" && "$got" == "$want" ]]
}
chained() { # records
  local digests
  digests=$(record_digests "$1") || return 1
  jq -e --argjson d "$(printf '%s\n' "$digests" | jq -R . | jq -s .)" '
    . as $r | all(range(0; length); . as $i | ($r[$i].prev // $r[$i]["x-deal-v0"].prev) as $p
      | if $i == 0 then $p == null else $p.digest == $d[$i - 1] end)' "$1" >/dev/null
}
# facts records: what the typed records say, by their own references: the
# evaluation checked the proposed action, the action record relied on that
# evaluation and on the task authority, which allowed the action.
facts() {
  local digests
  digests=$(record_digests "$1") || return 1
  jq -er --argjson d "$(printf '%s\n' "$digests" | jq -R . | jq -s .)" '
    [to_entries[] | {digest: $d[.key], type: .value.type, body: .value.body}] as $r
    | def one($t): [$r[] | select(.type == $t)] | if length == 1 then .[0] else error("not one \($t)") end;
    one("task-authority/v0") as $ta | one("proposed-action/v0") as $pa
    | one("action-evaluation/v0") as $ev | one("action-record/v0") as $ar
    | if $ev.body.proposed_action_digest != $pa.digest then error("the evaluation checks another proposal")
      elif $ev.body.task_authority_ref.digest != $ta.digest then error("the evaluation rests on another authority")
      elif $ar.body.evaluation_ref.digest != $ev.digest then error("the action rests on another evaluation")
      elif ([$ar.body.authority_basis[].ref.digest] | index($ta.digest)) == null then error("the action names no task authority")
      elif ($ta.body.allowed_actions | index($ar.body.action)) == null then error("the authority does not allow the action")
      else "authorized=\($ta.body.allowed_actions | join(",")) proposed=\($pa.body.action):\($pa.body.amount_minor):\($pa.body.currency):max\($pa.body.authorized_max_minor) evaluated=\($ev.body.disposition) paid=\($ar.body.direction):\($ar.body.action):\($ar.body.amount_minor):\($ar.body.currency):\($ar.body.rail)"
      end' "$1"
}

if portable "$work/out/recipient.html" "$work/out/records.json" >"$work/portable.log" 2>&1; then
  sed 's/^/     /' "$work/portable.log"
  echo "ok   the shared copy and its records stand on their own"
else
  sed 's/^/     /' "$work/portable.log" >&2
  echo "FAIL the shared copy and its records stand on their own" >&2
  fail=1
fi

# 5. Broken copies: each must fail the same check, and fail it where the
# break is: the checks named after the page and records must be among those
# that failed.
broken() { # name, page, records, then the checks that must fail
  local name="$1" page="$2" records="$3" want missing=""
  shift 3
  if portable "$page" "$records" >"$work/$name.log" 2>&1; then
    sed 's/^/     /' "$work/$name.log" >&2
    echo "FAIL $name: the check fails" >&2
    fail=1
    return
  fi
  for want in "$@"; do
    grep -qxF "FAIL $want" "$work/$name.log" || missing="$missing; $want"
  done
  if [[ -n "$missing" ]]; then
    sed 's/^/     /' "$work/$name.log" >&2
    echo "FAIL $name: the check fails where it should (passed:${missing#;})" >&2
    fail=1
  else
    echo "ok   $name: the check fails ($(grep -c '^FAIL' "$work/$name.log") failed, among them: $(printf '%s; ' "$@" | sed 's/; $//'))"
  fi
}
# refused PAGE: opened offline, the page itself says its bundle failed.
refused() {
  render "$1"
  contains "$1.dom" 'class="cv-pill" data-verify="failed"' && lacks "$1.dom" 'class="cv-pill" data-verify="verified"'
}
cd "$work/out"
check "with the deal plugin, the copy is VALID" with_the_plugin recipient.html
page_bundle recipient.html >bundle.json

# broken-bundle: the action record's payload commitment edited in the page's
# bundle (data in a JSON element, so the page's CSP needs no change).
jq -c --arg last "$(jq -r '.records | max_by(.evidence_record_header.seq) | .capsule_id' bundle.json)" \
  '(.records[] | select(.capsule_id == $last)).evidence_record_header.payload_commitments[0] |= (if startswith("0") then "1" else "0" end + .[1:])' bundle.json>broken-bundle.json
replace_bundle recipient.html broken-bundle.json >broken-bundle.html
check "broken-bundle: the copy differs" differs recipient.html broken-bundle.html
broken broken-bundle broken-bundle.html records.json "verify --bundle: says what this core can of the copy" "the page says its unwitnessed bundle is incomplete"
check "broken-bundle: the page says its bundle failed" refused broken-bundle.html
check "broken-bundle: verify --bundle: INVALID, exit 1" invalid broken-bundle.html

# dropped-record: the bundle without its last record (the action taken).
jq -c '.records |= (sort_by(.evidence_record_header.seq) | .[:-1])' bundle.json >dropped-record.json
replace_bundle recipient.html dropped-record.json >dropped-record.html
broken dropped-record dropped-record.html records.json "verify --bundle: says what this core can of the copy" "the page says its unwitnessed bundle is incomplete"
check "dropped-record: the page says its bundle failed" refused dropped-record.html
check "dropped-record: verify --bundle: INVALID, exit 1" invalid dropped-record.html

# forged-checkpoint: a byte of the log checkpoint's signature changed. The
# records still verify, so only the checkpoint check can catch it: the page,
# which verifies the checkpoint signature itself (capsule-viewer 0.4.0), and
# verify --bundle must both call the bundle failed.
jq -c '.checkpoint.cose |= (.[:-8] + (if .[-8:-7] == "A" then "B" else "A" end) + .[-7:])' bundle.json >forged-checkpoint.json
replace_bundle recipient.html forged-checkpoint.json >forged-checkpoint.html
check "forged-checkpoint: the copy differs" differs recipient.html forged-checkpoint.html
check "forged-checkpoint: the page says its bundle failed" refused forged-checkpoint.html
check "forged-checkpoint: and names the checkpoint as the invalid part" contains forged-checkpoint.html.dom ' data-checkpoint="invalid"'
check "the unforged page's checkpoint is not invalid" lacks page.html.dom ' data-checkpoint="invalid"'
check "forged-checkpoint: verify --bundle: INVALID, exit 1" invalid forged-checkpoint.html

# broken-records: the exported action record says $62.70 was paid.
jq -c '(.[] | select(.type == "action-record/v0") | .body.amount_minor) |= 6270' records.json | tr -d '\n' >broken-records.json
check "broken-records: the records differ" differs records.json broken-records.json
broken broken-records recipient.html broken-records.json \
  "the exported records are the payloads the bundle's records commit to, in order" \
  "the page's line for the act says what the action record says (Did: pay \$62.70)"

exit "$fail"
