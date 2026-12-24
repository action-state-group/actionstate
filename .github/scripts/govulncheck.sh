#!/usr/bin/env bash
# govulncheck.sh -- scan the Go module in the current directory for reachable
# vulnerabilities on each platform a release ships, since a vulnerable symbol can
# be reachable on one platform and not another. Fails when a scan finds one or
# cannot run, the vulnerability database being unreachable included. The form is
# capsule-evidence's capsulectl/scripts/govulncheck.sh.
set -euo pipefail
TARGETS=(linux/amd64 linux/arm64 darwin/arm64)

# Scan with the Go version go.mod names, which CI and a release use: a newer Go
# installed here would otherwise scan its own standard library instead. A
# toolchain line names it; without one the go line does.
want=$(sed -n 's/^toolchain //p' go.mod)
if [ -z "$want" ]; then
  version=$(sed -n 's/^go //p' go.mod)
  [[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "go.mod names no patch release of Go: '$version'" >&2; exit 1; }
  want=go$version
fi
export GOTOOLCHAIN=$want
have=$(go env GOVERSION)
test "$have" = "$want" || { echo "go.mod names $want; running $have" >&2; exit 1; }

# `./...` leaves out the packages of go.mod's tool lines. A release builds some of
# them (capsule-engine, at the engine version plugin/go requires), so they are
# scanned at the versions this module requires.
tools=$(go list tool)

bin=$(mktemp -d)
trap 'rm -rf -- "$bin"' EXIT
# Built for this machine, then run once per target. Its version is fixed here and
# verified against the Go checksum database when it is downloaded.
GOBIN="$bin" go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
for target in "${TARGETS[@]}"; do
  echo "== $target"
  GOOS=${target%/*} GOARCH=${target#*/} CGO_ENABLED=0 "$bin/govulncheck" ./... $tools
done
