#!/usr/bin/env bash
# Tests text-only.sh and that the three planning jobs use it.
set -euo pipefail
cd "$(dirname "$0")/../.."
script=.github/scripts/text-only.sh
failed=0
fail() { echo "FAIL: $*" >&2; failed=1; }

# run MODE STATUS PATH...: what the script keeps
run() {
  local mode=$1
  shift
  printf '%s\0' "$@" | bash "$script" "$mode"
}
dropped() { local out; out=$(run "$1" M "$2") || fail "$1 $2 errored"; [[ -z $out ]] || fail "$1 should drop $2"; }
kept() { local out; out=$(run "$1" "$2" "$3") || fail "$1 $2 $3 errored"; [[ $out == "$3" ]] || fail "$1 should keep $2 $3"; }

for mode in unread ci; do
  for p in CHANGELOG.md CLAUDE.md CONTRIBUTING.md RELEASING.md SECURITY.md changelog.d/a.md docs/ADAPTERS.md \
    docs/PORT-PARITY.md docs/PRD-EVIDENCE-INTEROP.md docs/RELEASE-SET.md docs/design.md docs/design/x/y.md \
    docs/start/a.md docs/verification/a.md docs/spikes/a.md; do
    dropped "$mode" "$p"
    kept "$mode" A "$p"
    kept "$mode" D "$p"
    kept "$mode" T "$p"
  done
  for p in README.md AGENTS.md VECTORS.md docs/GUIDE.md docs/THIRD-PARTY-VERIFIER.md docs/PORT-PARITY.tsv \
    docs/skills/README.md docs/design/2712-found-later.md docs/design/a.png docs/contributing/jump-start.md \
    spec/x.md testdata/a/README.md deal/go/CHANGELOG.md changelog.d/a.sh examples/a.py skills/deal/scripts/a.sh; do
    kept "$mode" M "$p"
  done
done
for p in skills/deal/SKILL.md examples/ard/DEPLOY.md compiler/a.md judge/a.md packs/x/y.md; do
  dropped ci "$p"
  kept unread M "$p"
  kept ci A "$p"
done

out=$(run unread M CHANGELOG.md M 'a b.go' M docs/design.md A 'ü.md')
[[ $out == $'a b.go\nü.md' ]] || fail "a mixed list: $out"
[[ -z $(printf '' | bash "$script" ci) ]] || fail "no input should keep nothing"
printf 'M\0a\nb\0' | bash "$script" ci >/dev/null 2>&1 && fail "a newline path should fail"
printf 'M\0' | bash "$script" ci >/dev/null 2>&1 && fail "a status without a path should fail"
printf 'a.go\0b.go\0' | bash "$script" ci >/dev/null 2>&1 && fail "a list without statuses should fail"
bash "$script" </dev/null >/dev/null 2>&1 && fail "no mode should fail"
bash "$script" all </dev/null >/dev/null 2>&1 && fail "an unknown mode should fail"

grep -qF 'text-only.sh ci' .github/workflows/ci.yml || fail "ci.yml does not plan from text-only.sh ci"
for w in skills capsulectl; do
  grep -qF 'text-only.sh unread' ".github/workflows/$w.yml" || fail "$w.yml does not plan from text-only.sh unread"
  grep -E '^    paths:' ".github/workflows/$w.yml" | grep -qF '".github/scripts/text-only.sh"' \
    || fail "$w.yml's push paths lack text-only.sh"
done

((failed == 0)) && echo "text-only: ok"
exit "$failed"
