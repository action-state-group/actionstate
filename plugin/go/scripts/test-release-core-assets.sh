#!/usr/bin/env bash
# test-release-core-assets.sh -- runs release-core-assets.sh against a stub release of
# capsule-evidence (the core) and a DIST of stub launchers, with stub gh and go
# commands. The core version differs from the release's own, as the ruling u1669 has
# it. The script must pass, and must refuse: a missing or unlisted launcher, a launcher
# that reports another name, version or core_version (or none), a changed binary, a
# release it cannot find and a SHA256SUMS that lists a file twice.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
sha256() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

core=v9.9.9 # capsule-evidence's capsulectl release
rel=v0.0.0-test
mkdir -p "$work/core" "$work/bin"
launchers=()
for l in $(RELEASE_BUILD_LAUNCHERS_ONLY=1 "$here/release-build.sh"); do launchers+=("$l"); done
# The list is the checkout's: every cmd/capsulectl-<name> of the launcher modules, so a new plugin cannot be left out.
root=$(cd "$here/../../.." && pwd)
want=$(cd "$root" && ls -d {deal/go,judge/go,internal/plugin,plugin/go,report/go}/cmd/capsulectl-* | sed 's#.*/##' | sort)
[ "$(printf '%s\n' "${launchers[@]}" | sort)" = "$want" ] \
  || { echo "FAIL release-build.sh's launchers differ from the cmd/capsulectl-* folders:"; diff <(printf '%s\n' "${launchers[@]}" | sort) <(echo "$want"); exit 1; }
[ "${#launchers[@]}" = 11 ] || { echo "FAIL ${#launchers[@]} launchers, want 11"; exit 1; }
# A launcher stub: answers cli-plugin-metadata with the name, version and core_version given.
launcher() { # launcher FILE NAME VERSION CORE_VERSION (none: a handshake without core_version)
  local meta="{\"name\":\"$2\",\"version\":\"$3\",\"core_version\":\"$4\"}"
  [ "$4" = none ] && meta="{\"name\":\"$2\",\"version\":\"$3\"}"
  # shellcheck disable=SC2016 # the stub's own $1, written literally
  printf '#!/bin/sh\n[ "$1" = cli-plugin-metadata ] && echo '"'"'%s'"'"'\nexit 0\n' "$meta" > "$1"
  chmod +x "$1"
}
for target in linux-amd64 linux-arm64 darwin-arm64; do
  # shellcheck disable=SC2016
  printf '#!/bin/sh\n[ "$1" = --version ] && echo "capsulectl %s (commit abc123)"\nexit 0\n' "$core" > "$work/core/capsulectl-$core-$target"
done
echo '{}' > "$work/core/capsulectl-$core.sigstore.json"
(cd "$work/core" && sha256 capsulectl-* > SHA256SUMS)

cat > "$work/bin/go" <<STUB
#!/bin/sh
case "\$*" in
  "list -m -f {{.Version}} github.com/action-state-group/capsule-evidence/capsulectl") echo $core ;;
  "mod download"*) echo '{"Origin":{"Hash":"abc123"}}' ;;
  "env GOHOSTOS") echo linux ;;
  "env GOHOSTARCH") echo amd64 ;;
esac
STUB
cat > "$work/bin/gh" <<STUB
#!/usr/bin/env bash
case "\$1 \$2" in
  "release view") [ -n "\${GH_NO_RELEASE:-}" ] && exit 1; echo false ;;
  "attestation verify") exit 0 ;;
  "release download")
    dir= patterns=()
    shift 2
    while [ \$# -gt 0 ]; do
      case "\$1" in --dir) dir=\$2; shift ;; --repo) shift ;; --pattern) patterns+=("\$2"); shift ;; esac
      shift
    done
    for p in "\${patterns[@]}"; do cp "$work/core/"\$p "\$dir/"; done ;;
esac
STUB
chmod +x "$work/bin/go" "$work/bin/gh"

fresh() { # fresh NAME: a dist with every launcher for every target, as release-build.sh names them
  mkdir -p "$work/dist-$1"
  : > "$work/dist-$1/SHA256SUMS"
  local l target
  for l in "${launchers[@]}"; do
    for target in linux-amd64 linux-arm64 darwin-arm64; do
      launcher "$work/dist-$1/$l-$rel-$target" "${l#capsulectl-}" "$rel" "$core"
    done
  done
}
fails=0
# check NAME WANT-EXIT WANT-OUTPUT-SUBSTRING [MUTATION-FUNCTION]: MUTATION gets the dist folder
check() {
  local name=$1 want=$2 text=$3 got=0
  fresh "$name"
  [ -z "${4:-}" ] || "$4" "$work/dist-$name"
  PATH="$work/bin:$PATH" "$here/release-core-assets.sh" "$rel" "$work/dist-$name" > "$work/$name.log" 2>&1 || got=$?
  if [ "$got" != "$want" ] || ! grep -q -- "$text" "$work/$name.log"; then
    echo "FAIL $name: exit $got (want $want), output:"; sed 's/^/  /' "$work/$name.log"
    fails=$((fails + 1))
  else
    echo "ok   $name"
  fi
}
one=capsulectl-judge-$rel-linux-amd64
other_core() { launcher "$1/$one" judge "$rel" v1.0.0; }
no_core() { launcher "$1/$one" judge "$rel" none; }
other_name() { launcher "$1/$one" deal "$rel" "$core"; }
other_version() { launcher "$1/$one" judge v7.0.0 "$core"; }
missing() { rm "$1/capsulectl-map-$rel-darwin-arm64"; }
extra() { launcher "$1/capsulectl-extra-$rel-linux-amd64" extra "$rel" "$core"; }

check all-launchers 0 "added capsulectl $core"
for f in "capsulectl-$core-linux-arm64" "capsulectl-$core.sigstore.json"; do
  [ "$(grep -c " $f\$" "$work/dist-all-launchers/SHA256SUMS")" = 1 ] || { echo "FAIL SHA256SUMS lacks $f"; fails=$((fails + 1)); }
done
check missing-launcher 1 "lacks capsulectl-map-$rel-darwin-arm64" missing
check unlisted-launcher 1 "holds capsulectl-extra-$rel-linux-amd64" extra
check other-core 1 "reports core_version \"v1.0.0\", not the core's $core" other_core
check no-core 1 'reports core_version "", not the core' no_core
check other-name 1 'reports name "deal", not judge' other_name
check other-version 1 "reports version \"v7.0.0\", not $rel" other_version

cp "$work/core/SHA256SUMS" "$work/core-sums"
# One line twice and another missing: the count alone would still be right.
{ grep -v "capsulectl-$core-linux-amd64\$" "$work/core-sums"; grep "capsulectl-$core-darwin-arm64\$" "$work/core-sums"; } > "$work/core/SHA256SUMS"
check core-duplicate-line-refused 1 'does not list each of its files once'
cp "$work/core-sums" "$work/core/SHA256SUMS"
echo changed >> "$work/core/capsulectl-$core-linux-arm64"
check changed-core-refused 1 'do not match its SHA256SUMS'
(cd "$work/core" && sha256 capsulectl-* > SHA256SUMS)
GH_NO_RELEASE=1 check unpublished-refused 1 'has no release'
[ "$fails" = 0 ]
