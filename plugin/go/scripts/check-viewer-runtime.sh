#!/usr/bin/env bash
# check-viewer-runtime.sh -- every launcher that links the viewer must carry the page runtime of this tree
# (actionstate#4103: internal/plugin kept an older report/viewer/go pin, so the released presentation plugin
# drew pages without the release's viewer). Compared by content, not by version: the runtime of the
# report/viewer/go each module resolves against report/viewer/go/pageruntime here. Exit 1 names each module.
#
#   check-viewer-runtime.sh [ROOT]
#
# ROOT is the repository root (default: this script's). After a release refreshes the runtime, this fails until
# report/viewer/go is tagged (release-engine.yml) and the modules' pins are raised.
set -euo pipefail

ROOT=${1:-$(cd "$(dirname "$0")/../../.." && pwd)}
VIEWER=github.com/action-state-group/actionstate/report/viewer/go
RUNTIME=pageruntime/evidence-graph.iife.js
want=$ROOT/report/viewer/go/$RUNTIME
[ -s "$want" ] || { echo "check-viewer-runtime.sh: $want is missing" >&2; exit 1; }

status=0 linked=0
for dir in plugin/go deal/go report/go internal/plugin judge/go; do
  # The version the module's launchers link; a module whose launchers link no viewer package prints nothing.
  versions=$(go -C "$ROOT/$dir" list -deps -f "{{with .Module}}{{if eq .Path \"$VIEWER\"}}{{.Version}}{{end}}{{end}}" ./cmd/...) || {
    echo "check-viewer-runtime.sh: the launchers of $dir do not list" >&2
    status=1
    continue
  }
  version=$(printf '%s\n' "$versions" | sed '/^$/d' | sort -u)
  [ -n "$version" ] || continue
  linked=$((linked + 1))
  got=$(go -C "$ROOT/$dir" list -m -f '{{.Dir}}' "$VIEWER")/$RUNTIME
  # The script itself, not its recorded checksum: it is what a launcher embeds.
  if ! cmp -s "$want" "$got"; then
    echo "check-viewer-runtime.sh: $dir builds pages with report/viewer/go $version, whose page runtime is not this tree's; tag report/viewer/go ahead and raise the pin" >&2
    status=1
  fi
done
[ "$linked" -gt 0 ] || { echo "check-viewer-runtime.sh: no launcher module links $VIEWER, so nothing was checked" >&2; status=1; }
[ "$status" -ne 0 ] || echo "check-viewer-runtime.sh: the $linked modules that link the viewer carry this tree's page runtime"
exit "$status"
