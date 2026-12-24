#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Tests scripts/rename-module-paths.py and scripts/check-module-paths.sh on a small
# throwaway repository (evidencebook#1294): the check fails before the rename, the rename
# moves the launcher folder and rewrites paths and go.mod pins, the check passes after, a
# second run changes nothing, and the check fails again on a path left behind.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
git init -q .
git config user.email t@example.invalid
git config user.name t
mkdir -p docs/design release-set scripts capsulectl/cmd deal/go engine/go detrand_src internal/detrand internal/shelfscript
cp "$here/rename-module-paths.py" "$here/check-module-paths.sh" scripts/
org=github.com/action-state-group
printf 'module %s/evidencebook/capsulectl\n\ngo 1.27.0\n\nrequire (\n\t%s/evidencebook/deal/go v0.0.0-20261201000000-aaaaaaaaaaaa\n\t%s/capsule-engine/go v0.9.1-0.20261201000000-bbbbbbbbbbbb\n)\n' "$org" "$org" "$org" > capsulectl/go.mod
printf '%s/evidencebook/deal/go v0.0.0-20261201000000-aaaaaaaaaaaa h1:x=\n%s/capsule-engine/go v0.9.1-0.20261201000000-bbbbbbbbbbbb h1:y=\n%s/keep/me v1.0.0 h1:z=\n' "$org" "$org" "$org" > capsulectl/go.sum
printf 'module %s/evidencebook/deal/go\n\ngo 1.27.0\n' "$org" > deal/go/go.mod
printf 'module %s/capsule-engine/go\n\ngo 1.27.0\n' "$org" > engine/go/go.mod
printf 'package main\n\nimport _ "%s/evidencebook/deal/go"\n\nvar up = "../../deal/go"\nvar inside = "../testdata"\n' "$org" > capsulectl/cmd/main.go
mkdir -p capsulectl/scripts && printf 'ROOT=$(cd "$(dirname "$0")/../.." && pwd)\n' > capsulectl/scripts/check-core-pins.sh
mkdir -p deal/go/internal/deal
printf 'package deal\n\nvar p = filepath.Join("..", "..", "..", "..", "capsulectl", "scripts")\n' > deal/go/internal/deal/p.go
printf 'package shelfscript\n' > internal/shelfscript/s.go
printf 'package detrand\n' > internal/detrand/d.go
printf 'Run `capsulectl/scripts/test.sh` and keep tag capsulectl/v0.1.16 as is.\n' > README.md
printf 'The old module %s/capsule-engine/go is history here.\n' "$org" > CHANGELOG.md
printf 'old %s/capsule-engine/go stays in the note\n' "$org" > docs/design/module-paths.md
printf '{"go_module": "%s/capsule-engine/go"}\n' "$org" > release-set/release-set.json
git add . >/dev/null
git commit -qm fixture

fail() { echo "FAIL: $*" >&2; exit 1; }

if scripts/check-module-paths.sh >/dev/null 2>&1; then fail "the check passed before the rename"; fi

# a rewritten Go file comes out gofmt-clean (the new path sorts differently among its imports)
printf 'package x\n\nimport (\n\t"%s/capsule-engine/go/guard"\n\t"%s/evidencebook/deal/go"\n)\n' "$org" "$org" > deal/go/sorted.go
git add deal/go/sorted.go >/dev/null
python3 scripts/rename-module-paths.py --only deal/go
[ -z "$(gofmt -l deal/go/sorted.go)" ] || fail "a rewritten Go file is not gofmt-clean"
git reset -q --hard
# --also repoints an already-renamed dependency inside the renamed module, pinned by --pin
printf 'package x\n\nimport (\n\t"%s/capsule-engine/go/guard"\n)\n' "$org" > deal/go/dep.go
printf 'module %s/evidencebook/deal/go\n\ngo 1.27.0\n\nrequire %s/capsule-engine/go v0.9.1\n' "$org" "$org" > deal/go/go.mod
git add deal/go/dep.go deal/go/go.mod >/dev/null
python3 scripts/rename-module-paths.py --only deal/go --also engine/go --pin actionstate/engine/go=v0.0.0-20261201000000-cccccccccccc
grep -q "$org/actionstate/engine/go/guard" deal/go/dep.go || fail "--also did not repoint the import"
grep -q "require $org/actionstate/engine/go v0.0.0-20261201000000-cccccccccccc" deal/go/go.mod || fail "--also did not pin the dependency"
if python3 scripts/rename-module-paths.py --only deal/go --also plugin/go >/dev/null 2>&1; then fail "--also accepted plugin/go"; fi
git reset -q --hard
# --only renames one module: its own path and folder, nothing else, no launcher move
python3 scripts/rename-module-paths.py --only engine/go
head -1 engine/go/go.mod | grep -q "module $org/actionstate/engine/go\$" || fail "--only: engine module path not renamed"
[ -f capsulectl/go.mod ] || fail "--only moved the launcher folder"
grep -q "$org/capsule-engine/go v0.9.1" capsulectl/go.mod || fail "--only rewrote an importer's requirement"
grep -q "$org/evidencebook/deal/go" capsulectl/go.mod || fail "--only rewrote another module's path"
if python3 scripts/rename-module-paths.py --only nosuch/go >/dev/null 2>&1; then fail "--only accepted a folder with no module"; fi
git reset -q --hard
# the viewer's module sits inside report/viewer/, whose text the other renames leave alone: --only takes just its own folder
mkdir -p report/viewer/go/receipt report/viewer/docs/design report/go
printf 'module %s/capsule-viewer/go\n\ngo 1.27.0\n' "$org" > report/viewer/go/go.mod
printf 'package receipt\n\nimport _ "%s/capsule-viewer/go/emitter"\n' "$org" > report/viewer/go/receipt/receipt.go
printf 'old %s/capsule-viewer/go stays in the design history\n' "$org" > report/viewer/docs/design/note.md
printf 'module x\n\nrequire %s/capsule-viewer/go v0.33.0\n' "$org" > report/go/go.mod
mkdir -p examples/ard/tests
printf 'VIEWER_GO_MODULE=%s/capsule-viewer/go\nVIEWER_GO_MODULE_NEW=%s/actionstate/report/viewer/go\n' "$org" "$org" > examples/ard/main_viewer.sh
git add examples >/dev/null
git add report >/dev/null
python3 scripts/rename-module-paths.py --only report/viewer/go
head -1 report/viewer/go/go.mod | grep -q "module $org/actionstate/report/viewer/go\$" || fail "--only: viewer module path not renamed"
grep -q "$org/actionstate/report/viewer/go/emitter" report/viewer/go/receipt/receipt.go || fail "--only: the viewer's own import not renamed"
grep -q "$org/capsule-viewer/go stays" report/viewer/docs/design/note.md || fail "--only rewrote a viewer design note"
grep -q "$org/capsule-viewer/go v0.33.0" report/go/go.mod || fail "--only rewrote an importer's requirement"
grep -q "VIEWER_GO_MODULE=$org/capsule-viewer/go\$" examples/ard/main_viewer.sh || fail "--only rewrote the helper's old viewer path"
# a full run (no --only) must not touch the files that hold the viewer's old and new path side by side
python3 -c 'import importlib.util as u; s = u.spec_from_file_location("r", "scripts/rename-module-paths.py"); m = u.module_from_spec(s); s.loader.exec_module(m); \
  assert {"examples/ard/main_viewer.sh", "examples/ard/tests/test_viewer_modfile.py"} <= set(m.EXCLUDE_FILES)' || fail "the helper and its test are not excluded from the rename"
git reset -q --hard
git clean -fdq
before=$(git status --short; git diff | shasum)
if python3 scripts/rename-module-paths.py --also engine/go >/dev/null 2>&1; then fail "--also without --only was accepted"; fi
[ -f capsulectl/go.mod ] || fail "--also without --only moved the launcher folder"
if python3 scripts/rename-module-paths.py --only deal/typo >/dev/null 2>&1; then fail "--only accepted an unknown folder"; fi
if python3 scripts/rename-module-paths.py --only deal/go --also engine/typo >/dev/null 2>&1; then fail "--also accepted an unknown folder"; fi
[ "$before" = "$(git status --short; git diff | shasum)" ] || fail "a refused run wrote files"
for bad in "" plugin/go; do
  if python3 scripts/rename-module-paths.py --only "$bad" >/dev/null 2>&1; then fail "--only accepted '$bad'"; fi
done
printf 'build dir capsulectl/scripts stays\n' > deal/go/pin_note.txt
printf 'p := filepath.Join("..", "capsulectl", "scripts")\n' > deal/go/join_note.go
git add deal/go/pin_note.txt deal/go/join_note.go >/dev/null
python3 scripts/rename-module-paths.py --only deal/go
grep -q "capsulectl/scripts" deal/go/pin_note.txt || fail "--only rewrote a folder reference to the launcher that did not move"
grep -q '"capsulectl", "scripts"' deal/go/join_note.go || fail "--only rewrote a joined folder reference to the launcher that did not move"
git reset -q --hard
git checkout -q -- . && git clean -fdq

# an install of a released tag keeps the path that tag declared (it is not this tree's module)
printf '(cd "$root" && go install %s/evidencebook/capsulectl/cmd/capsulectl-deal@v0.1.4)\n' "$org" > deal/go/old-install.sh
printf '(cd "$root" && go build %s/evidencebook/deal/go/cmd/x)\n' "$org" > deal/go/new-build.sh
git add deal/go/old-install.sh deal/go/new-build.sh >/dev/null

python3 scripts/rename-module-paths.py
grep -q "$org/evidencebook/capsulectl/cmd/capsulectl-deal@v0.1.4" deal/go/old-install.sh || fail "a released-tag install was renamed"
grep -q "$org/actionstate/deal/go/cmd/x" deal/go/new-build.sh || fail "a build line was not renamed"
git add . >/dev/null

[ -f plugin/go/go.mod ] || fail "launcher folder not moved to plugin/go"
grep -q 'dirname "$0")/../../.. && pwd' plugin/go/scripts/check-core-pins.sh || grep -q '/../../.."' plugin/go/scripts/check-core-pins.sh || fail "the moved script does not climb one more level"
[ ! -e capsulectl/go.mod ] || fail "capsulectl/go.mod still exists"
[ -f internal/shelfscript/s.go ] || fail "the root internals moved: they stay with the root"
head -1 plugin/go/go.mod | grep -q "module $org/actionstate/plugin/go\$" || fail "launcher module path not renamed"
head -1 engine/go/go.mod | grep -q "module $org/actionstate/engine/go\$" || fail "engine module path not renamed"
grep -q "actionstate/deal/go v0.0.0-00010101000000-000000000000" plugin/go/go.mod || fail "own-module pin not replaced by the placeholder"
grep -q "actionstate/engine/go v0.0.0-00010101000000-000000000000" plugin/go/go.mod || fail "engine pin not replaced by the placeholder"
grep -q "keep/me" plugin/go/go.sum || fail "go.sum lost an unrelated line"
if grep -q "actionstate/deal/go\|actionstate/engine/go" plugin/go/go.sum; then fail "go.sum kept an own-module line"; fi
grep -q "$org/actionstate/deal/go\"" plugin/go/cmd/main.go || fail "import path not rewritten"
grep -q '"../../../deal/go"' plugin/go/cmd/main.go || fail "a climb out of the moved module is not deepened"
grep -q '"../testdata"' plugin/go/cmd/main.go || fail "a climb inside the moved module was changed"
grep -q '"plugin", "go", "scripts"' deal/go/internal/deal/p.go || fail "a joined capsulectl element is not rewritten"
grep -q 'plugin/go/scripts/test.sh' README.md || fail "folder reference not rewritten"
grep -q 'tag capsulectl/v0.1.16' README.md || fail "a tag prefix was rewritten"
grep -q "$org/capsule-engine/go" CHANGELOG.md || fail "a changelog was rewritten"
grep -q "$org/capsule-engine/go" docs/design/module-paths.md || fail "the design note was rewritten"
grep -q "$org/capsule-engine/go" release-set/release-set.json || fail "a release-set file was rewritten"

scripts/check-module-paths.sh >/dev/null 2>&1 || fail "the check failed after the rename"

treehash() { find . -path ./.git -prune -o -type f -print | sort | xargs shasum | shasum; }
# a resolved pin from an earlier run survives a rerun
sed -i.bak "s#\\($org/actionstate/deal/go\\) v[^ ]*#\\1 v1.2.3#" plugin/go/go.mod && rm plugin/go/go.mod.bak
grep -q "actionstate/deal/go v1.2.3" plugin/go/go.mod || fail "fixture: the pin was not set"
before=$(treehash)
python3 scripts/rename-module-paths.py
[ "$before" = "$(treehash)" ] || fail "a second run changed files (or reset a resolved pin)"

printf 'import "%s/evidencebook/deal/go"\n' "$org" > plugin/go/cmd/late.go
git add . >/dev/null
if scripts/check-module-paths.sh >/dev/null 2>&1; then fail "the check passed with an old path left"; fi

git rm -qf plugin/go/cmd/late.go
scripts/check-module-paths.sh >/dev/null 2>&1 || fail "the check failed once the old path was removed"

# the launcher folder left behind as a bare word (evidencebook#2216); the tool's own name is not one
printf 'Run capsulectl deal or `for c in capsulectl-book`.\nrun: capsulectl plugin list\nTOOL_MODULES=(capsulectl x)\ncheck_pkgs_of capsulectl\ncd capsulectl-book\nps -C capsulectl -o pid=\n' > plugin/go/tool.sh
git add plugin/go/tool.sh
scripts/check-module-paths.sh >/dev/null 2>&1 || fail "the check took the tool's name for the folder"
for stale in 'cctl_all=$(pkgs_of capsulectl)' 'MODULES=(capsulectl:capsulectl deal/go:x)' 'for m in capsulectl deal/go; do :; done' 'M=${CAPSULE_TEST_MODULE:-capsulectl}' \
  'CAPSULE_TEST_MODULE=capsulectl bash t.sh' 'module_dir=capsulectl' '        working-directory: capsulectl' '(cd capsulectl && go build)' 'git ls-files capsulectl deal/go' 'go -C capsulectl vet ./...'; do
  printf '%s\n' "$stale" > plugin/go/stale.sh
  git add plugin/go/stale.sh
  if scripts/check-module-paths.sh >/dev/null 2>&1; then fail "the check passed a bare folder word: $stale"; fi
done

echo "ok: rename-module-paths"
