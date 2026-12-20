#!/usr/bin/env bash
# test-release-build-version.sh -- checks that release-build.sh refuses a VERSION that is not a
# module version at its start, before building anything: the tag form capsulectl/v0.1.0 used to
# build the launchers and fail at the first archive name. Called by test-release-build-tar.sh.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

fails=0
check() {  # check NAME VERSION WANT-EXIT WANT-OUTPUT-SUBSTRING
  local name=$1 version=$2 want=$3 text=$4 got=0
  RELEASE_BUILD_TAR_ONLY=1 "$here/release-build.sh" "$version" 0000000 "$work/out-$name" > "$work/$name.log" 2>&1 || got=$?
  if [ "$got" != "$want" ] || ! grep -q -- "$text" "$work/$name.log" || { [ "$want" != 0 ] && [ -e "$work/out-$name" ]; }; then
    echo "FAIL $name: exit $got (want $want), output:"; sed 's/^/  /' "$work/$name.log"
    fails=$((fails + 1))
  else
    echo "ok   $name"
  fi
}
check tag-form-refused     capsulectl/v0.1.18 2 '(here: v0.1.18)'
check no-leading-v-refused 0.1.18             2 'not '"'"'0.1.18'"'"
check two-parts-refused    v0.1               2 'not '"'"'v0.1'"'"
check unsafe-chars-refused 'v0.1.18;x'        2 "may hold only letters"
check release-version-ok   v0.1.18            0 '^'
check ci-version-ok        v0.0.0-ci          0 '^'
check rc-version-ok        v0.1.0-rc53        0 '^'
[ "$fails" = 0 ]
