#!/usr/bin/env bash
# Prints the packages of one Go module a pull request's race job runs, one per
# line (./internal/book form, relative to the module), from the changed paths
# read on stdin (repository-root relative, as `git diff --no-renames
# --name-only` prints them). Empty output means no race job (evidencebook#925).
#
#   race-packages.sh root|capsulectl|deal-go|report-go < changed-paths
#
# A changed path inside the module belongs to the deepest package directory
# holding it, its testdata and embedded files included. A Go file in no package directory (a new or deleted
# package) races everything. A package is raced when it, or any package its
# tests import, changed. Per module below:
#   full    a path matching it (a shared input: the module files, this script,
#           the workflow, a fixture tree tests read from outside their package)
#           races every package
#   ignore  a path matching it changes nothing here (nested modules, the engine
#           tree and its vectors, prose)
#   also    GLOB=PKG: a path matching it also marks PKG changed (a package
#           whose tests read another package's files)
#   exclude left out of a pull request's one race job: internal/deal, whose
#           race pass the capsulectl plan job shards on its own
#           (evidencebook#1404)
# RACE_PACKAGES_TOUCHED=1 (scripts/pre-push.sh, evidencebook#1392) prints only
# the packages the change touches: a Go file's own directory's package (none for
# a deleted package), another path's deepest package; no full, also or exclude,
# no importers.
# Globs match the repository-root relative path; `*` also matches `/`.
set -euo pipefail

full_globs=() ignore_globs=() also=() exclude=()
case "${1:-}" in
  root)
    # The module of the interop programs and the checks that read other trees
    # (test/interop; the root module is gone, evidencebook#1294): its packages'
    # tests read testdata/personal-history-basic-v0, python/examples/goose,
    # docs/PORT-PARITY.* and the deal/go and internal/plugin sources.
    module_dir=test/interop
    full_globs=(test/interop/go.mod test/interop/go.sum .github/scripts/race-packages.sh .github/scripts/go-test-queue.sh .github/workflows/ci.yml 'testdata/personal-history-basic-v0/*')
    also=('python/examples/goose/nostr_mailbox.py=./goose-limit' 'docs/PORT-PARITY.*=./port-parity' 'deal/go/agentact/*=./port-parity'
      'deal/go/dealprofile/*=./port-parity' 'deal/go/rowstatus/*=./port-parity' 'internal/plugin/standardhistoryhost/*=./port-parity'
      'schemas/*=./parity' 'testdata/disclosure-pack/*=./parity')
    ;;
  capsulectl)
    # What is left of plugin/go: the actionstate launcher, internal/check and
    # the release scripts. cmd's tests build both plugins from their modules
    # (go -C), so a change to either module reaches them.
    module_dir=plugin/go
    full_globs=(plugin/go/go.mod plugin/go/go.sum plugin/go/scripts/test.sh .github/scripts/race-packages.sh .github/scripts/go-test-queue.sh
      .github/workflows/capsulectl.yml 'plugin/go/testdata/*' 'deal/go/testdata/*' 'deal/go/dealprofile/*' 'report/go/testdata/*'
      'testdata/card-registration-v0/*' 'testdata/live16-ask/*')
    also=('deal/go/internal/*=./cmd' 'deal/go/cmd/*=./cmd' 'report/go/internal/*=./cmd' 'report/go/cmd/*=./cmd' 'internal/plugin/*=./cmd')
    ;;
  deal-go)
    module_dir=deal/go
    full_globs=(deal/go/go.mod deal/go/go.sum plugin/go/scripts/test.sh .github/scripts/race-packages.sh .github/scripts/go-test-queue.sh
      .github/workflows/capsulectl.yml 'deal/go/testdata/*' 'deal/go/third_party/*' 'plugin/go/testdata/*' 'skills/deal/*'
      'testdata/*')
    # cmd's tests build the launcher and read internal/deal/testdata.
    also=('deal/go/internal/*=./cmd' 'internal/plugin/*=./internal/deal')
    # No test of this module reads x-deal-v1's PROFILE.md (one reads x-deal-v0's), and no go:embed
    # takes it, so a change to it alone selects nothing. Named, not *.md: TestFixtures refuses a
    # Markdown file it does not know under fixtures/ (actionstate#3604).
    ignore_globs=('deal/python/*' 'deal/rust/*' deal/go/dealprofile/x-deal-v1/PROFILE.md deal/go/dealprofile/x-deal-v1/fixtures/README.md)
    exclude=(./internal/deal)
    ;;
  report-go)
    module_dir=report/go
    full_globs=(report/go/go.mod report/go/go.sum plugin/go/scripts/test.sh .github/scripts/race-packages.sh .github/scripts/go-test-queue.sh
      .github/workflows/report.yml 'plugin/go/testdata/presentation/*' 'testdata/card-registration-v0/*' 'testdata/live16-ask/*')
    also=('report/go/internal/*=./cmd' 'internal/plugin/*=./internal/book')
    # The report package itself is report.yml's.
    exclude=(.)
    ;;
  *)
    echo 'usage: race-packages.sh root|capsulectl|deal-go|report-go < changed-paths' >&2
    exit 2
    ;;
esac

touched=0
if [[ "${RACE_PACKAGES_TOUCHED:-}" == 1 ]]; then
  touched=1
  full_globs=() also=() exclude=()
fi

cd "$(git rev-parse --show-toplevel)/$module_dir"
prefix=""
[[ "$module_dir" == . ]] || prefix="${module_dir%/}/"
module=$(go list -m)
# Each go list runs in a checked assignment, so a resolution error fails the
# script instead of yielding an empty plan.
listed=$(go list -f '{{.ImportPath}}' ./...)
declare -A known=()
while IFS= read -r p; do [[ -z "$p" ]] || known["$p"]=1; done <<<"$listed"
if ((${#known[@]} == 0)); then
  echo "go list found no packages in $module_dir" >&2
  exit 1
fi

matches() { # path glob...
  local path=$1 g
  shift
  for g in "$@"; do
    # shellcheck disable=SC2053 # the glob is meant to match as a pattern
    [[ "$path" == $g ]] && return 0
  done
  return 1
}

declare -A changed=()
full=0
while IFS= read -r path; do
  [[ -n "$path" ]] || continue
  if ((${#full_globs[@]})) && matches "$path" "${full_globs[@]}"; then
    full=1
    continue
  fi
  if ((${#ignore_globs[@]})) && matches "$path" "${ignore_globs[@]}"; then
    continue
  fi
  for a in ${also[@]+"${also[@]}"}; do
    if matches "$path" "${a%%=*}"; then
      target=${a#*=}
      changed["$module/${target#./}"]=1
    fi
  done
  [[ -z "$prefix" || "$path" == "$prefix"* ]] || continue
  dir=$(dirname "${path#"$prefix"}")
  if ((touched)) && [[ "$path" == *.go ]]; then
    pkg=$module
    [[ "$dir" == . ]] || pkg=$module/$dir
    [[ -z "${known[$pkg]+x}" ]] || changed["$pkg"]=1
    continue
  fi
  while :; do
    if [[ "$dir" == . ]]; then
      if [[ -n "${known[$module]+x}" ]]; then
        changed["$module"]=1
      elif [[ "$path" == *.go ]]; then
        full=1
      fi
      break
    fi
    if [[ -n "${known[$module/$dir]+x}" ]]; then
      changed["$module/$dir"]=1
      break
    fi
    dir=$(dirname "$dir")
  done
done

if ((touched)); then
  for pkg in ${changed[@]+"${!changed[@]}"}; do
    if [[ "$pkg" == "$module" ]]; then echo .; else echo "./${pkg#"$module"/}"; fi
  done | sort
  exit 0
fi

# Every test binary's dependencies from one go list: a package's own entry,
# replaced by its test binary's (`<pkg>.test`) when it has tests, plus itself;
# the Deps of a binary are what `go list -test -deps <pkg>` lists. One call
# instead of one per package, which cost about a second each.
graph=$(go list -test -f '{{.ImportPath}}|{{join .Deps " "}}' ./...)
declare -A depsof=()
while IFS='|' read -r name deps; do
  case "$name" in
    *" ["*) ;;
    *.test) depsof["${name%.test}"]="$deps ${name%.test}" ;;
    *) [[ -n "${depsof[$name]+x}" ]] || depsof["$name"]="$deps $name" ;;
  esac
done <<<"$graph"

raced=()
for pkg in "${!known[@]}"; do
  if [[ "$pkg" == "$module" ]]; then rel=.; else rel="./${pkg#"$module"/}"; fi
  if ((${#exclude[@]})) && matches "$rel" "${exclude[@]}"; then
    continue
  fi
  if ((full)); then
    raced+=("$rel")
    continue
  fi
  # Words of a dependency list; a test variant's "[x.test]" word never matches.
  for dep in ${depsof[$pkg]-}; do
    if [[ -n "${changed[$dep]+x}" ]]; then
      raced+=("$rel")
      break
    fi
  done
done
((${#raced[@]} == 0)) || printf '%s\n' "${raced[@]}" | sort
