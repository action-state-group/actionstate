#!/usr/bin/env bash
# The plugins that were capsule-cli's (judge, calibration, contract, discover, map, result, settlement, presentation),
# built from an evidencebook checkout (evidencebook#1917). Since capsule-cli#839 those verbs are plugins, so a capsulectl
# built alone answers `unknown command "judge"` (evidencebook-skills#1218). The list is the checkout's: every
# cmd/capsulectl-<name> of deal/go, judge/go and internal/plugin is a plugin, except capsulectl-deal, a launcher that the
# release build makes; this script keeps no copy of the names.
#
#   install-capsulectl-plugins.sh build EB_DIR OUT_DIR
#       builds each into OUT_DIR as capsulectl-<name>. PLUGIN_LDFLAGS, when set, is the -ldflags the checkout's capsulectl was
#       built with, so each plugin's core_version matches (the release build does the same, capsulectl/scripts/release-build.sh).
#   install-capsulectl-plugins.sh root EB_DIR CAPSULECTL ROOT
#       builds them and puts a copy of each in the plugin root ROOT that CAPSULECTL_PLUGIN_ROOTS names, then checks with
#       CAPSULECTL's `plugin ls` that each is listed from ROOT and that nothing is refused: a plugin that fails its handshake,
#       or an older one of the same name earlier on the roots, fails here and not three steps later.
set -euo pipefail
die() { echo "install-capsulectl-plugins: $*" >&2; exit 1; }

MODULES=(deal/go judge/go internal/plugin)  # the modules of the checkout that hold plugin launchers

build() { # EB_DIR OUT_DIR
  local d f m name flags=()
  [[ -n "${PLUGIN_LDFLAGS:-}" ]] && flags=(-ldflags "$PLUGIN_LDFLAGS")
  mkdir -p "$2"
  out=$(unset CDPATH; cd "$2" && pwd) # absolute: the build runs in the checkout
  for m in "${MODULES[@]}"; do
    for d in "$1/$m"/cmd/capsulectl-*/; do
      [[ -d "$d" ]] || continue
      name=$(basename "$d")
      [[ "$name" != capsulectl-deal ]] || continue
      (cd "$1/$m" && go build -trimpath ${flags[@]+"${flags[@]}"} -o "$out/$name" "./cmd/$name") || die "$name did not build from $1/$m"
      f=$name
    done
  done
  [[ -n "${f:-}" ]] || die "$1 has no cmd/capsulectl-* plugin in ${MODULES[*]}"
}

case "${1:-}" in
  build) (($# == 3)) || die "usage: $0 build EB_DIR OUT_DIR"; build "$2" "$3" ;;
  root)
    (($# == 4)) || die "usage: $0 root EB_DIR CAPSULECTL ROOT"
    eb=$2 ctl=$3 root=$4
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    build "$eb" "$tmp"
    mkdir -p "$root"
    chmod 755 "$root"
    names=()
    for f in "$tmp"/capsulectl-*; do
      install -m 755 "$f" "$root/$(basename "$f")"
      names+=("$(basename "$f")")
    done
    CAPSULECTL_PLUGIN_ROOTS="$root" "$ctl" plugin ls | python3 -c '
import json, os, sys
listing = json.load(sys.stdin)
root = os.path.realpath(sys.argv[1])
loaded = {p["name"]: os.path.realpath(p["path"]) for p in listing.get("plugins", [])}
bad = []
for launcher in sys.argv[2:]:
    name = launcher.removeprefix("capsulectl-")
    want = os.path.join(root, launcher)
    if loaded.get(name) != want:
        bad.append(f"{launcher}: loaded from {loaded.get(name)!r}, expected {want!r}")
bad += [f"refused: {r}" for r in listing.get("refused", [])]
if bad:
    sys.exit("install-capsulectl-plugins: capsulectl does not load the plugins just installed:\n  " + "\n  ".join(bad))
print("plugins loaded from %s: %s" % (root, " ".join(sorted(loaded))))
' "$root" "${names[@]}"
    ;;
  *) die "usage: $0 build EB_DIR OUT_DIR | root EB_DIR CAPSULECTL ROOT" ;;
esac
