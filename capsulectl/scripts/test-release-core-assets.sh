#!/usr/bin/env bash
# test-release-core-assets.sh -- runs release-core-assets.sh against stub releases of
# capsule-evidence (the core) and capsule-cli (the result and presentation launchers),
# with stub gh and go commands. The core and capsule-cli versions differ and neither is
# the release's own, as the ruling u1669 has it. The script must pass, and must refuse:
# a changed binary, a launcher that reports another core_version or none, a release it
# cannot find and a SHA256SUMS that lists a file twice.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
sha256() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

core=v9.9.9 # capsule-evidence's capsulectl release
cli=v8.8.8  # capsule-cli's release
rel=v0.0.0-test
mkdir -p "$work/core" "$work/cli" "$work/bin"
# A launcher stub: --version-less, answers cli-plugin-metadata with the core_version given.
launcher() { # launcher FILE CORE_VERSION (none: a handshake without core_version)
  local meta="{\"core_version\":\"$2\"}"
  [ "$2" = none ] && meta='{}'
  # shellcheck disable=SC2016 # the stub's own $1, written literally
  printf '#!/bin/sh\n[ "$1" = cli-plugin-metadata ] && echo '"'"'%s'"'"'\nexit 0\n' "$meta" > "$1"
  chmod +x "$1"
}
for target in linux-amd64 linux-arm64 darwin-arm64; do
  # shellcheck disable=SC2016
  printf '#!/bin/sh\n[ "$1" = --version ] && echo "capsulectl %s (commit abc123)"\nexit 0\n' "$core" > "$work/core/capsulectl-$core-$target"
  launcher "$work/cli/capsulectl-result-$cli-$target" "$core"
  launcher "$work/cli/capsulectl-presentation-$cli-$target" "$core"
done
echo '{}' > "$work/core/capsulectl-$core.sigstore.json"
echo '{}' > "$work/cli/capsulectl-$cli.sigstore.json"
(cd "$work/core" && sha256 capsulectl-* > SHA256SUMS)
(cd "$work/cli" && sha256 capsulectl-* > SHA256SUMS)

cat > "$work/bin/go" <<STUB
#!/bin/sh
case "\$*" in
  "list -m -f {{.Version}} github.com/action-state-group/capsule-evidence/capsulectl") echo $core ;;
  "list -m -f {{.Version}} github.com/action-state-group/capsule-cli") echo $cli ;;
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
    dir= repo= patterns=()
    shift 2
    while [ \$# -gt 0 ]; do
      case "\$1" in --dir) dir=\$2; shift ;; --repo) repo=\$2; shift ;; --pattern) patterns+=("\$2"); shift ;; esac
      shift
    done
    src="$work/core"; [ "\$repo" = action-state-group/capsule-cli ] && src="$work/cli"
    for p in "\${patterns[@]}"; do cp "\$src/"\$p "\$dir/"; done ;;
esac
STUB
chmod +x "$work/bin/go" "$work/bin/gh"

# The release's own launchers, as release-build.sh names them.
fresh() { # fresh NAME: a dist with the release's own launchers reporting the core's version
  mkdir -p "$work/dist-$1"
  : > "$work/dist-$1/SHA256SUMS"
  for l in capsulectl-book capsulectl-deal capsulectl-actionstate; do
    launcher "$work/dist-$1/$l-$rel-linux-amd64" "${2:-$core}"
  done
}
fails=0
check() { # check NAME WANT-EXIT WANT-OUTPUT-SUBSTRING [CORE_VERSION_OF_OWN_LAUNCHERS]
  local name=$1 want=$2 text=$3 got=0
  fresh "$name" "${4:-}"
  PATH="$work/bin:$PATH" "$here/release-core-assets.sh" "$rel" "$work/dist-$name" > "$work/$name.log" 2>&1 || got=$?
  if [ "$got" != "$want" ] || ! grep -q -- "$text" "$work/$name.log"; then
    echo "FAIL $name: exit $got (want $want), output:"; sed 's/^/  /' "$work/$name.log"
    fails=$((fails + 1))
  else
    echo "ok   $name"
  fi
}
check distinct-versions 0 "added capsulectl $core"
# The release carries the core's, the result and the presentation binaries once each.
for f in "capsulectl-$core-linux-arm64" "capsulectl-result-$cli-darwin-arm64" "capsulectl-presentation-$cli-linux-amd64" \
  "capsulectl-$core.sigstore.json" "capsulectl-plugins-$cli.sigstore.json"; do
  [ "$(grep -c " $f\$" "$work/dist-distinct-versions/SHA256SUMS")" = 1 ] || { echo "FAIL SHA256SUMS lacks $f"; fails=$((fails + 1)); }
done
check own-launcher-other-core 1 "reports core_version \"v1.0.0\", not the core's $core" v1.0.0
check own-launcher-no-core 1 'reports core_version "", not the core' none

cp "$work/core/SHA256SUMS" "$work/core-sums"
cp "$work/cli/SHA256SUMS" "$work/cli-sums"
# One line twice and another missing: the count alone would still be right.
{ grep -v "capsulectl-$core-linux-amd64\$" "$work/core-sums"; grep "capsulectl-$core-darwin-arm64\$" "$work/core-sums"; } > "$work/core/SHA256SUMS"
check core-duplicate-line-refused 1 'does not list each of its files once'
cp "$work/core-sums" "$work/core/SHA256SUMS"
echo changed >> "$work/core/capsulectl-$core-linux-arm64"
check changed-core-refused 1 'do not match its SHA256SUMS'
(cd "$work/core" && sha256 capsulectl-* > SHA256SUMS)
echo changed >> "$work/cli/capsulectl-result-$cli-linux-arm64"
check changed-result-refused 1 'do not match its SHA256SUMS'
(cd "$work/cli" && sha256 capsulectl-* > SHA256SUMS)
launcher "$work/cli/capsulectl-presentation-$cli-linux-amd64" v1.0.0
(cd "$work/cli" && sha256 capsulectl-* > SHA256SUMS)
check carried-launcher-other-core 1 "capsulectl-presentation-$cli-linux-amd64 reports core_version \"v1.0.0\""
GH_NO_RELEASE=1 check unpublished-refused 1 'has no release'
[ "$fails" = 0 ]
