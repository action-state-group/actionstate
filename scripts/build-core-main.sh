#!/usr/bin/env bash
# build-core-main.sh OUT -- builds capsulectl, the core, from capsule-evidence's main into OUT, for our own runs and CI
# (asg-rules standing rule 3, evidencebook#2002). This repository's capsulectl module pins the core at a release; the change
# to main is made in a copy of its module files (go -modfile), so the checkout is never touched. It prints the full commit
# it got and fails when main does not resolve or does not build. The core used to be built from capsule-cli's cmd/capsulectl,
# a main.go over the same package (evidencebook#1917).
set -euo pipefail
(($# == 1)) || { echo "usage: $0 OUT" >&2; exit 2; }
root=$(cd "$(dirname "$0")/.." && pwd)
out=$1
case "$out" in /*) ;; *) out=$PWD/$out ;; esac
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
ce=github.com/action-state-group/capsule-evidence/capsulectl
cp "$root/capsulectl/go.mod" "$work/ctl.mod"
cp "$root/capsulectl/go.sum" "$work/ctl.sum"
cd "$root/capsulectl"
go get -modfile="$work/ctl.mod" "$ce@main" >&2
version=$(go list -modfile="$work/ctl.mod" -m -f '{{.Version}}' "$ce")
commit=$(go mod download -modfile="$work/ctl.mod" -json "$ce@$version" | jq -er '.Origin.Hash')
[[ "$commit" =~ ^[0-9a-f]{40}$ ]] || { echo "build-core-main: capsule-evidence main did not resolve to a commit ($commit)" >&2; exit 1; }
echo "capsule-evidence main at $commit (capsulectl $version)"
mkdir -p "$(dirname "$out")"
go build -modfile="$work/ctl.mod" -o "$out" "$ce/cmd/capsulectl"
