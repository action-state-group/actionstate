#!/usr/bin/env bash
# test-check-viewer-runtime.sh -- check-viewer-runtime.sh on fixture modules (actionstate#4103): it passes when
# every launcher module that links the viewer carries the tree's page runtime, and fails naming the module
# whose viewer carries other bytes, also when the recorded checksums agree. The live pins are not read: between
# a runtime refresh and the pin pull requests they differ by design, and the release tag's build checks them.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export GOWORK=off GOFLAGS=-mod=mod GOPROXY=off
VIEWER=github.com/action-state-group/actionstate/report/viewer/go

viewer() { # DIR RUNTIME
  mkdir -p "$1/pageruntime"
  printf 'module %s\n\ngo 1.27\n' "$VIEWER" > "$1/go.mod"
  printf 'package pageruntime\n' > "$1/pageruntime/pageruntime.go"
  printf '%s\n' "$2" > "$1/pageruntime/evidence-graph.iife.js"
  echo recorded > "$1/pageruntime/evidence-graph.iife.js.sha256"
}
launcher() { # MODULE VIEWER_DIR, or no VIEWER_DIR for a module that links no viewer
  local dir=$work/root/$1
  mkdir -p "$dir/cmd/x"
  printf 'module fixture/%s\n\ngo 1.27\n' "$1" > "$dir/go.mod"
  if [ -n "${2:-}" ]; then
    printf '\nrequire %s v0.0.0\n\nreplace %s => %s\n' "$VIEWER" "$VIEWER" "$2" >> "$dir/go.mod"
    printf 'package main\n\nimport _ "%s/pageruntime"\n\nfunc main() {}\n' "$VIEWER" > "$dir/cmd/x/main.go"
  else
    printf 'package main\n\nfunc main() {}\n' > "$dir/cmd/x/main.go"
  fi
}

viewer "$work/root/report/viewer/go" 'new runtime'
viewer "$work/old" 'old runtime'
for m in plugin/go deal/go report/go internal/plugin; do launcher "$m" "$work/root/report/viewer/go"; done
launcher judge/go
"$here/check-viewer-runtime.sh" "$work/root" > "$work/clean.log" 2>&1 || { cat "$work/clean.log"; echo "FAIL: matching runtimes do not pass" >&2; exit 1; }

launcher internal/plugin "$work/old"
if "$here/check-viewer-runtime.sh" "$work/root" > "$work/stale.log" 2>&1; then
  cat "$work/stale.log"; echo "FAIL: a stale runtime with an equal recorded checksum passed" >&2; exit 1
fi
grep -q 'internal/plugin builds pages' "$work/stale.log" || { cat "$work/stale.log"; echo "FAIL: the refusal does not name internal/plugin" >&2; exit 1; }
if grep -qE '(plugin/go|deal/go|report/go) builds pages' "$work/stale.log"; then cat "$work/stale.log"; echo "FAIL: a matching module was refused" >&2; exit 1; fi
echo "ok: matching runtimes pass, and a module carrying other bytes is refused by name"
