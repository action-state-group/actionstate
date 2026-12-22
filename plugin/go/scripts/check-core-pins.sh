#!/usr/bin/env bash
# check-core-pins.sh -- capsulectl, deal/go, report/go, internal/plugin and judge/go must resolve one
# version of capsule-evidence/capsulectl (the core every launcher embeds:
# release-build.sh reads it once; evidencebook#1293).
# Three modules build the three launchers of one release, so a pin that moves in
# one module alone would ship a launcher built against another core than the
# release names. Exit 1 names each module and what it resolves.
#
#   check-core-pins.sh [ROOT]
#
# ROOT is the repository root (default: this script's). RELEASE_BUILD_MODFILES
# (see release-build.sh) names replacement go.mod files to read instead.
set -euo pipefail

ROOT=${1:-$(cd "$(dirname "$0")/../../.." && pwd)}
MODULES=(plugin/go:capsulectl deal/go:deal-go report/go:report-go)
PINNED=(github.com/action-state-group/capsule-evidence/capsulectl)
# internal/plugin holds the plugins the launchers import and judge/go the judge and calibration launchers
# (evidencebook#1917), so both resolve the same core. Their manifests are not among RELEASE_BUILD_MODFILES'
# replacements, so that mode checks the three launcher modules only. capsulectl alone still requires
# capsule-cli (until its pin is removed with the release), so there is nothing for it to agree with.
CORE_ONLY=(internal/plugin:internal-plugin judge/go:judge-go)

status=0
for pkg in "${PINNED[@]}"; do
  first="" first_module=""
  entries=("${MODULES[@]}")
  [ "$pkg" != github.com/action-state-group/capsule-evidence/capsulectl ] || [ -n "${RELEASE_BUILD_MODFILES:-}" ] || entries+=("${CORE_ONLY[@]}")
  for entry in "${entries[@]}"; do
    dir=${entry%%:*} name=${entry##*:}
    flag=()
    [ -z "${RELEASE_BUILD_MODFILES:-}" ] || flag=("-modfile=$RELEASE_BUILD_MODFILES/$name/go.mod")
    got=$(go -C "$ROOT/$dir" list ${flag[@]+"${flag[@]}"} -m -f '{{.Version}}' "$pkg") || {
      echo "check-core-pins.sh: $dir does not resolve $pkg" >&2
      status=1
      continue
    }
    if [ -z "$first" ]; then
      first=$got first_module=$dir
    elif [ "$got" != "$first" ]; then
      echo "check-core-pins.sh: $pkg is $got in $dir but $first in $first_module; the modules must pin one version" >&2
      status=1
    fi
  done
done
[ "$status" -ne 0 ] || if [ -n "${RELEASE_BUILD_MODFILES:-}" ]; then
  echo "check-core-pins.sh: capsulectl, deal/go and report/go resolve one capsule-evidence/capsulectl"
else
  echo "check-core-pins.sh: capsulectl, deal/go, report/go, internal/plugin and judge/go resolve one capsule-evidence/capsulectl"
fi
exit "$status"
