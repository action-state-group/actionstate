#!/usr/bin/env bash
# test-release-build-version.sh -- checks that release-build.sh refuses a VERSION that cannot
# name the release assets before building anything (the tag form capsulectl/v0.1.0 used to
# build the launchers and fail at the first archive name), and still accepts the release,
# CI and development forms. Each case stops right after the check (RELEASE_BUILD_TAR_ONLY=1)
# with a stub GNU tar, so it needs no tar of the host's. Called by test-release-build-tar.sh.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/gnu"
# shellcheck disable=SC2016 # the stub's own $1, written literally
printf '#!/bin/sh\n[ "$1" = --version ] && echo "tar (GNU tar) 1.35"\n' > "$work/gnu/tar"
chmod +x "$work/gnu/tar"

fails=0
check() {  # check NAME VERSION WANT-EXIT WANT-OUTPUT-SUBSTRING
  local name=$1 version=$2 want=$3 text=$4 got=0
  env -u TAR PATH="$work/gnu:/usr/bin:/bin" RELEASE_BUILD_TAR_ONLY=1 \
    "$here/release-build.sh" "$version" 0000000 "$work/out-$name" > "$work/$name.log" 2>&1 || got=$?
  if [ "$got" != "$want" ] || ! grep -q -- "$text" "$work/$name.log" || [ -e "$work/out-$name" ]; then
    echo "FAIL $name: exit $got (want $want), output:"; sed 's/^/  /' "$work/$name.log"
    fails=$((fails + 1))
  else
    echo "ok   $name"
  fi
}
check tag-form-refused     capsulectl/v0.1.18 2 '(here: v0.1.18)'
check unsafe-chars-refused 'v0.1.18;x'        2 'may hold only letters'
check leading-dot-refused  .v0.1.18           2 'may hold only letters'
check release-version-ok   v0.1.18            0 '^tar$'
check ci-version-ok        v0.0.0-ci          0 '^tar$'
check rc-version-ok        v0.1.0-rc53        0 '^tar$'
check ard-main-version-ok  main-abc1234       0 '^tar$'
[ "$fails" = 0 ]
