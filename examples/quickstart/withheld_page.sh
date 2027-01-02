#!/usr/bin/env bash
# Build a page on which some claims read "Withheld by the holder" (evidencebook#1918): the case set of RUNBOOK.md
# step 8, disclosed with its payloads withheld, judged by the everyday-rules pack with the mock judge (no key, no
# model). Run it from the checkout's root after step 8 (the folder that holds checkpoint.json). Each command is printed
# before it runs.
# The mock judge's verdicts change with the book's content, so a claim reads "Withheld by the holder" on almost every
# book, not on all (actionstate#3287). With `one-record` as the third argument, the judge is asked about one record whose
# text is not in the bundle: no judge runs, and every judged rule reads Withheld.
set -euo pipefail
report=${1:-./airline-report}
out=${2:-./withheld-report}
repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
pack=$repo/packs/everyday-rules/compiled
[ -f "$report/run.json" ] || { echo "No $report/run.json: run RUNBOOK.md step 8 first." >&2; exit 1; }
[ ! -e "$out" ] || { echo "$out already exists: move it, or give another folder as the second argument." >&2; exit 1; }
mkdir -p "$out"

show() { { printf '+'; printf ' %q' "$@"; echo; } >&2; }
run() { show "$@"; "$@"; }

# The case set disclosed with its payloads stays out of the folder you may share.
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT

set_record=$(jq -r .case_set "$report/run.json")
run capsulectl disclose --profile tau2 --root "$set_record" --closure-depth 2 --payloads selected --out "$scratch/all.json" >/dev/null

# Withhold every record's payload. capsulectl refuses, naming them, the ids that are not in this root's closure.
ids=$(jq -r '.records[].capsule_id' "$scratch/all.json")
withhold=()
for id in $ids; do withhold+=(--withhold-payload "$id"); done
# within ROOT [FLAGS]: keep in `withhold` the ids that are in ROOT's closure (capsulectl names the others and refuses)
within() {
  local root=$1 refusal outside keep=() i
  shift
  local probe=(capsulectl disclose --profile tau2 --root "$root" --closure-depth 2 "$@" --payloads selected "${withhold[@]}" --out "$scratch/probe.json")
  rm -f "$scratch/probe.json"
  show "${probe[@]}"
  refusal=$("${probe[@]}" 2>&1) && return 0
  outside=$(printf '%s\n' "$refusal" | awk -v at="names no record of this bundle's closure: " 'i = index($0, at) { if (!n++) { s = substr($0, i + length(at)); match(s, /^[0-9a-f, ]*/); print substr(s, 1, RLENGTH) } }' | tr -d ,)
  [ -n "$outside" ] || { printf '%s\n' "$refusal" >&2; exit 1; }
  for ((i = 1; i < ${#withhold[@]}; i += 2)); do
    case " $outside " in *" ${withhold[i]} "*) ;; *) keep+=(--withhold-payload "${withhold[i]}") ;; esac
  done
  withhold=("${keep[@]}")
}
within "$set_record"
run capsulectl disclose --profile tau2 --root "$set_record" --closure-depth 2 --payloads selected "${withhold[@]}" --out "$out/withheld.json" >/dev/null

only=()
if [ "${3:-}" = one-record ]; then
  only=(--capsule-id "$(jq -r 'first(.disclosures as $d | .records[].capsule_id | select($d[.] == null))' "$out/withheld.json")")
fi

echo "+ JEV_JUDGE_BACKEND=mock (the mock judge: its verdicts are placeholders)" >&2
JEV_JUDGE_BACKEND=mock run python3 "$repo/judge/judge_bundle.py" --bundle "$out/withheld.json" --pack "$pack/compiled.json" ${only[@]+"${only[@]}"} \
  --generated-at "$(date -u +%FT%TZ)" --out "$out/result.json"
run capsulectl book result build --profile tau2 --result "$out/result.json" --out "$out/result-sealed.json" \
  --capsule-out "$out/result-capsule.json" >/dev/null
run capsulectl cll checkpoint create --profile tau2 >/dev/null
result_record=$(jq -r '.capsule_id // .id' "$out/result-capsule.json")
within "$result_record" --closure-depth 3
run capsulectl disclose --profile tau2 --root "$result_record" --closure-depth 3 \
  --payloads selected "${withhold[@]}" --out "$out/bundle.json" >/dev/null
run python3 "$repo/compiler/wire_presentation.py" --bundle "$out/bundle.json" --presentation "$pack/presentation.json" \
  --out "$out/bundle-wired.json"
# A one-record Result cites no window chain, and the report refuses a holder key for such a bundle.
key=()
[ "${3:-}" = one-record ] || key=(--holder-checkpoint-key "$(jq -r .public_key checkpoint.json)")
run capsulectl book report build --profile tau2 --bundle "$out/bundle-wired.json" --card outcome \
  ${key[@]+"${key[@]}"} \
  --wording "$pack/wording.en.json" --wording-digest "$(cat "$pack/wording.en.sha256")" --out "$out/report.html" >/dev/null
echo "The page is at $out/report.html. Its trust section lists the claims that read \"Withheld by the holder\"."
