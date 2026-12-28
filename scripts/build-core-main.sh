#!/usr/bin/env bash
# build-core-main.sh OUT [COMMIT] | --direct-env -- builds capsulectl, the core, from capsule-evidence's main into OUT, for our own runs and CI
# (asg-rules standing rule 3, evidencebook#2002). This repository's capsulectl module pins the core at a release; the change
# to main is made in a copy of its module files (go -modfile), so the checkout is never touched. It prints the full commit
# it got and fails when main does not resolve or does not build. The core used to be built from capsule-cli's cmd/capsulectl,
# a main.go over the same package (evidencebook#1917).
set -euo pipefail
# Our own repository is fetched from GitHub, not through the module proxy or the checksum database (actionstate#3874):
# the proxy can time out on a commit version, and go then takes the root module and reports the package as missing.
# The commit is still checked. Third-party modules come from the proxy as before. --direct-env prints the settings for
# scripts/skills-check.sh, which resolves the same module; `go env` gives the values in effect (GOPRIVATE's and `go env -w`'s
# too), which are kept.
direct_env() {
  local own=github.com/action-state-group/capsule-evidence noproxy nosumdb
  noproxy=$(go env GONOPROXY) && nosumdb=$(go env GONOSUMDB) || return 1
  printf 'export GONOPROXY=%q GONOSUMDB=%q\n' "$own${noproxy:+,$noproxy}" "$own${nosumdb:+,$nosumdb}"
}
if [[ "${1:-}" == --direct-env && $# == 1 ]]; then direct_env; exit; fi
(($# >= 1 && $# <= 2)) || { echo "usage: $0 OUT [COMMIT]" >&2; exit 2; }
root=$(cd "$(dirname "$0")/.." && pwd)
out=$1 want=main
(($# == 2)) && want=$2
[[ "$want" == main || "$want" =~ ^[0-9a-f]{40}$ ]] || { echo "build-core-main: COMMIT is not a full commit ($want)" >&2; exit 2; }
case "$out" in /*) ;; *) out=$PWD/$out ;; esac
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
ce=github.com/action-state-group/capsule-evidence/capsulectl
cp "$root/plugin/go/go.mod" "$work/ctl.mod"
cp "$root/plugin/go/go.sum" "$work/ctl.sum"
cd "$root/plugin/go"
# main is read from GitHub once: go's own `@main` goes through the module proxy, which caches what a branch names (actionstate#3068)
if [[ "$want" == main ]]; then
  want=$(git ls-remote https://github.com/action-state-group/capsule-evidence.git refs/heads/main | cut -f1) || want=
  [[ "$want" =~ ^[0-9a-f]{40}$ ]] || { echo "build-core-main: git ls-remote gave no commit for capsule-evidence main" >&2; exit 1; }
fi
direct=$(direct_env)
eval "$direct"
# the package that is built, not the module: only then does go.sum get what it imports (capsule-evidence#1173)
go get -modfile="$work/ctl.mod" "$ce/cmd/capsulectl@$want" >&2
version=$(go list -modfile="$work/ctl.mod" -m -f '{{.Version}}' "$ce")
commit=$(go mod download -modfile="$work/ctl.mod" -json "$ce@$version" | jq -er '.Origin.Hash')
[[ "$commit" == "$want" ]] || { echo "build-core-main: capsule-evidence $want was asked for and go took $commit" >&2; exit 1; }
echo "capsule-evidence main at $commit (capsulectl $version)"
mkdir -p "$(dirname "$out")"
# Named main-<commit>, never a release (as examples/quickstart/install_capsulectl.sh and examples/ard/setup.sh name theirs): when
# main sits on a release tag the module version is that tag, and the core would count as that release, warn about every plugin
# built from this tree and refuse to install one.
go build -modfile="$work/ctl.mod" -ldflags "-X $ce/cli.CLIVersion=main-${commit:0:7} -X $ce/cli.CLICommit=$commit" -o "$out" "$ce/cmd/capsulectl"
