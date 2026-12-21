#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Tests scripts/remove-root-module.py and scripts/check-root-removal.sh on a fixture
# repository: the check fails before, the moves and rewrites happen, the check passes
# after, a second run changes nothing, and a re-introduced root import fails the check.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
git init -q . && git config user.email t@example.invalid && git config user.name t
org=github.com/action-state-group
mkdir -p scripts standardhistory agentact rowstatus internal/detrand internal/shelfscript deal/go/dealprofile report/go testdata/shelf
cp "$here/remove-root-module.py" "$here/check-root-removal.sh" scripts/
cat > facade.go <<EOG
package evidencebook

import store "$org/capsule-evidence/go/store"

type (
	Book           = store.Book
	MaterialRecord = store.MaterialRecord
)

func CheckHistoryCard2(artifact []byte, anchor string) error {
	return store.CheckHistoryCard2(artifact, anchor)
}
EOG
cat > standard_history_host.go <<EOG
package evidencebook

import (
	"$org/evidencebook/standardhistory"
)

func CardChecker(token string) (standardhistory.Deal, error) {
	var m MaterialRecord
	_ = m
	return standardhistory.Deal{}, nil
}
EOG
printf 'package evidencebook\n' > standard_history_test.go
cat > standardhistory/standardhistory.go <<'EOG'
package standardhistory

import "time"

const Derivation = "standard_history/1"

var Properties = []string{"a"}

type Deal struct{ ID string }

func Derive(d Deal, at time.Time) (string, error) { return d.ID, nil }
EOG
printf 'package agentact\n\nconst X = 1\n' > agentact/agentact.go
printf 'package rowstatus\n' > rowstatus/rowstatus.go
mkdir -p test/interop/row-status && printf 'sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "python"))\nsys.path.insert(0, str(Path(__file__).resolve().parents[1]))\n' > test/interop/row-status/diff.py
printf 'package detrand\n\nfunc New(s string) int { return len(s) }\n' > internal/detrand/detrand.go
cat > internal/shelfscript/receipt.go <<EOG
package shelfscript

import (
	evidencebook "$org/evidencebook"
)

func MintReceipt() evidencebook.Book { return evidencebook.Book{} }
EOG
echo '{"file": "shelf.db", "keys": {}, "host_parameters": {}}' > testdata/shelf/script.json
cat > deal/go/dealprofile/use.go <<EOG
package dealprofile

import (
	"$org/evidencebook"
	"$org/evidencebook/agentact"
	"$org/evidencebook/internal/detrand"
	"$org/evidencebook/standardhistory"
)

var _ = agentact.X
var _ = detrand.New
var _ standardhistory.Deal
var _ evidencebook.Book
var _, _ = evidencebook.CardChecker("t")
EOG
cat > deal/go/dealprofile/standard_history_test.go <<EOG
package dealprofile

import "$org/evidencebook/standardhistory"

var _ standardhistory.Deal
EOG
mkdir -p adapter/acp
printf 'package adapter\n' > adapter/facade.go
printf 'package acp\n' > adapter/acp/facade.go
cat > deal/go/dealprofile/adapter_use_test.go <<EOG
package dealprofile

import (
	"$org/evidencebook/adapter"
	"$org/evidencebook/adapter/acp"
)

var _ adapter.Adapter
var _ acp.Adapter
EOG
cat > report/go/use.go <<EOG
package report

import "$org/evidencebook"

var _, _ = evidencebook.CardChecker("t")
EOG
printf 'module %s/evidencebook\n\ngo 1.27.0\n' "$org" > go.mod
printf 'module %s/evidencebook/deal/go\n\ngo 1.27.0\n\nrequire %s/evidencebook v0.1.0\n' "$org" "$org" > deal/go/go.mod
printf 'module %s/evidencebook/report/go\n\ngo 1.27.0\n\nrequire %s/evidencebook v0.1.0\n' "$org" "$org" > report/go/go.mod
git add -- scripts facade.go standard_history_host.go standard_history_test.go standardhistory agentact rowstatus internal deal report test testdata go.mod >/dev/null
git commit -qm fixture

fail() { echo "FAIL: $*" >&2; exit 1; }

# The stages alone: a moves only the shared packages, b the deal/go ones, and together
# they equal one pass.
staged=$(mktemp -d); trap 'rm -rf "$work" "$staged"' EXIT
cp -R "$work/." "$staged/"
( cd "$staged"
  python3 scripts/remove-root-module.py --stage a >/dev/null
  [ -f internal/plugin/standardhistory/standardhistory.go ] || fail "stage a did not move standardhistory"
  [ -d agentact ] || fail "stage a moved agentact"
  python3 scripts/remove-root-module.py --stage b >/dev/null
  [ -f deal/go/agentact/agentact.go ] || fail "stage b did not move agentact"
  git add -- agentact rowstatus standardhistory internal deal report scripts standard_history_host.go standard_history_test.go go.mod facade.go test testdata >/dev/null 2>&1
  git commit -qm "stages a and b"
  echo "// edited after the copy" >> agentact/agentact.go && git commit -qam "drift"
  python3 scripts/remove-root-module.py --stage c >/dev/null 2>&1 && fail "stage c deleted an original changed after its copy"
  [ -f agentact/agentact.go ] || fail "the refusal still deleted the original"
  echo "// edited after the copy" >> deal/go/agentact/agentact.go && git commit -qam "reconciled"
  python3 scripts/remove-root-module.py --stage c --allow-drift agentact >/dev/null || fail "stage c refused after the change was brought over"
  scripts/check-root-removal.sh >/dev/null || fail "the stages together left the root imported"
  # what stage c alone owns, which the one-pass assertions below would not catch if it broke
  grep -q "$org/capsule-evidence/go/store/adapter/acp\"" deal/go/dealprofile/adapter_use_test.go || fail "stage c did not rewrite the adapter imports of deal/go"
  ! grep -q "$org/evidencebook/adapter" deal/go/dealprofile/adapter_use_test.go || fail "stage c left a root adapter import in deal/go"
  ! grep -q "evidencebook v0.1.0" deal/go/go.mod || fail "stage c left the root requirement in deal/go/go.mod" )
scripts/check-root-removal.sh >/dev/null 2>&1 && fail "check passed before the removal"
python3 scripts/remove-root-module.py >/dev/null
scripts/check-root-removal.sh || fail "check failed after the removal"
[ -f deal/go/agentact/agentact.go ] && [ -f deal/go/rowstatus/rowstatus.go ] || fail "agentact/rowstatus not moved to deal/go"
[ -f internal/plugin/standardhistory/standardhistory.go ] && [ -f internal/plugin/standardhistoryhost/host.go ] || fail "standardhistory and host not moved"
grep -q '^package standardhistoryhost' internal/plugin/standardhistoryhost/host.go || fail "host package clause"
grep -q 'type Deal = impl.Deal' deal/go/standardhistory/standardhistory.go || fail "facade type alias"
grep -q 'const Derivation = impl.Derivation' deal/go/standardhistory/standardhistory.go || fail "facade const"
grep -q 'var Properties = impl.Properties' deal/go/standardhistory/standardhistory.go || fail "facade var"
grep -q '^func Derive(d Deal, at time.Time) (string, error) {$' deal/go/standardhistory/standardhistory.go && grep -q 'return impl.Derive(d, at)' deal/go/standardhistory/standardhistory.go || fail "facade func is not a wrapper"
! grep -q 'var Derive' deal/go/standardhistory/standardhistory.go || fail "facade func is a reassignable variable"
grep -q '"time"' deal/go/standardhistory/standardhistory.go || fail "facade lacks the time import"
grep -q "$org/evidencebook/deal/go/standardhistory\"" deal/go/dealprofile/standard_history_test.go || fail "test file of deal/go not on the public package"
grep -q 'type MaterialRecord = store.MaterialRecord' internal/plugin/standardhistoryhost/names_gen.go || fail "generated store alias"
[ -f deal/go/internal/detrand/detrand.go ] && [ -f deal/go/internal/shelfscript/shelfscript.go ] && [ -f deal/go/internal/shelfscript/script_test.go ] || fail "deal/go helper not written"
grep -q "evidencebook \"$org/capsule-evidence/go/store\"" deal/go/dealprofile/use.go || fail "root import not turned into the store"
grep -q "$org/evidencebook/deal/go/agentact\"" deal/go/dealprofile/use.go || fail "agentact import not moved"
grep -q "$org/evidencebook/deal/go/internal/detrand\"" deal/go/dealprofile/use.go || fail "detrand import not the helper"
grep -q "$org/evidencebook/deal/go/standardhistory\"" deal/go/dealprofile/use.go || fail "public package not used by dealprofile"
grep -q 'parents\[5\] / "python"' deal/go/test/interop/row-status/diff.py && grep -q 'parents\[5\] / "test" / "interop"' deal/go/test/interop/row-status/diff.py || fail "both path edits of diff.py must apply"
grep -q "$org/capsule-evidence/go/store/adapter\"" deal/go/dealprofile/adapter_use_test.go && grep -q "$org/capsule-evidence/go/store/adapter/acp\"" deal/go/dealprofile/adapter_use_test.go || fail "adapter imports not rewritten to the store"
! grep -q "$org/evidencebook/adapter" deal/go/dealprofile/adapter_use_test.go || fail "root adapter import left"
grep -q 'package adapter' adapter/facade.go || fail "the root adapter package itself must stay"
grep -q "standardhistoryhost.CardChecker" report/go/use.go || fail "host name not rewritten"
grep -q "internal/plugin v0.0.0-00010101000000-000000000000" report/go/go.mod || fail "report/go does not require internal/plugin"
if grep -q "evidencebook v0.1.0" deal/go/go.mod; then fail "deal/go still requires the root"; fi
treehash() { find . -path ./.git -prune -o -type f -print | sort | xargs shasum | shasum; }
before=$(treehash)
python3 scripts/remove-root-module.py | grep -q "moved 0; rewrote 0 Go files" || fail "a second run changed Go files"
[ "$(treehash)" = "$before" ] || fail "a second run changed the tree"
printf 'package report\n\nimport _ "%s/evidencebook"\n' "$org" > report/go/again.go
git add -- report/go/again.go
if scripts/check-root-removal.sh >/dev/null 2>&1; then fail "check passed with the root imported again"; fi
echo "ok: remove-root-module"
