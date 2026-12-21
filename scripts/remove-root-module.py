#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Take every company module off the root module's package (evidencebook#1294, step 1 of
docs/design/module-paths.md section 6.2). Run from the repository root; rerunnable:

    scripts/remove-root-module.py        # apply
    scripts/check-root-removal.sh        # fails on any import of the root left

What it does, in order:

1. Moves the company-owned packages out of the root module:
   `standardhistory/` to `internal/plugin/standardhistory` and `standard_history_host.go`
   (with its test) to `internal/plugin/standardhistoryhost`, which names the store's names
   through a generated alias file (the packages both launchers may link, since the book
   launcher must not link the deal module); `agentact/`, `rowstatus/` and the
   `test/interop/row-status` program to `deal/go/`. A moved tree's relative `../` paths
   that leave it are lengthened for its new depth.
2. Writes `deal/go/standardhistory`, the public package of section 1, as a facade of the
   moved package's pure exports, regenerated from its source on each run, and gives
   deal/go its own small test helper (`deal/go/internal/detrand`, `shelfscript`; Sherlock2's
   ruling on #1294) in place of the root's internals.
3. Rewrites every other Go file's imports: the root package becomes capsule-evidence's
   store under the alias `evidencebook` (the facade's names are the store's names, so no
   other line changes), the host's names go to the moved package, the moved packages to
   their new paths.
4. Drops the root's require and sums from the modules that no longer import it and
   requires `deal/go` where a module now imports its packages (PLACEHOLDER until a pin of
   the merged commit is given; `go mod tidy` then fills the indirect requires).

Left alone on purpose: the files that stay in the root module until capsule-evidence
takes the store core (capsule-evidence#537): facade.go, the root tests, adapter/,
cmd/evidencebook, evidenceplan/ and the other vector packages, internal/detrand,
internal/shelfscript and the interop programs. Nothing outside them imports the root
afterwards, so removing the module is `git rm` of that list (printed at the end).
"""
import os
import re
import shutil
import subprocess
import sys

ORG = "github.com/action-state-group/"
ROOT = ORG + "evidencebook"
STORE = ORG + "capsule-evidence/go/store"
PLACEHOLDER = "v0.0.0-00010101000000-000000000000"

MOVES = [
    ("standardhistory", "internal/plugin/standardhistory"),
    ("agentact", "deal/go/agentact"),
    ("rowstatus", "deal/go/rowstatus"),
    ("test/interop/row-status", "deal/go/test/interop/row-status"),
    ("standard_history_host.go", "internal/plugin/standardhistoryhost/host.go"),
    ("standard_history_test.go", "internal/plugin/standardhistoryhost/host_test.go"),
]

# Command lines and paths in docs and workflows that name a moved program (ordered).
TEXT_REPLACEMENTS = [
    (re.compile(r"(?<![\w/])go build (-o \S+ \./test/interop/row-status)"), r"go -C deal/go build \1"),
    (re.compile(r"(?<!deal/go/)test/interop/row-status/diff\.py"), "deal/go/test/interop/row-status/diff.py"),
]
# Edits to one file: (old, new); skipped when new is already there.
FILE_REPLACEMENTS = {
    "deal/go/test/interop/row-status/diff.py": [
        ('parents[3] / "python"', 'parents[5] / "python"'),
        ("sys.path.insert(0, str(Path(__file__).resolve().parents[1]))",
         'sys.path.insert(0, str(Path(__file__).resolve().parents[5] / "test" / "interop"))'),
    ],
    "port_parity_test.go": [(
        '\t"dealprofile":         "deal/go/dealprofile",\n',
        '\t"agentact":            "deal/go/agentact",\n\t"dealprofile":         "deal/go/dealprofile",\n'
        '\t"rowstatus":           "deal/go/rowstatus",\n')],
}
TEXT_EXCLUDE = ("changelog.d/", "docs/design/module-paths.md", "release-set/",
                "scripts/remove-root-module.py", "scripts/check-root-removal.sh",
                "scripts/test-remove-root-module.sh")

# Package import paths that move (old, new).
IMPORT_MOVES = [
    (ROOT + "/agentact", ROOT + "/deal/go/agentact"),
    (ROOT + "/rowstatus", ROOT + "/deal/go/rowstatus"),
]
SH_OLD = ROOT + "/standardhistory"
SH_SHARED = ROOT + "/internal/plugin/standardhistory"
SH_PUBLIC = ROOT + "/deal/go/standardhistory"
SH_HOST = ROOT + "/internal/plugin/standardhistoryhost"

# The root's internals stay with the root; deal/go gets its own helper.
HELPER_OLD = {ROOT + "/internal/detrand": ROOT + "/deal/go/internal/detrand",
              ROOT + "/internal/shelfscript": ROOT + "/deal/go/internal/shelfscript"}

# Files that stay in the root module (see the module doc): never rewritten.
ROOT_STAYS_DIRS = ("test/interop/personal-history/", "testdata/personal-history-basic-v0/producer/", "adapter/", "cmd/evidencebook/", "evidenceplan/", "inferencehistory/",
                   "personalhistorybasic/", "personalhistoryoutcome/", "witness/",
                   "internal/detrand/", "internal/shelfscript/")
ROOT_STAYS_FILES = ("facade.go", "example_guide_test.go", "goose_reply_limit_test.go",
                    "parity_test.go", "port_parity_test.go", "store_fixtures_test.go",
                    "go.mod", "go.sum")


# The staged pull requests of the design note (section 6.2): each pins merged commits of the
# stage before, so main builds at every tip. "all" is the one-pass run the proof uses.
#   a: internal/plugin takes standardhistory and its host
#   b: deal/go takes agentact, rowstatus, the row-status interop program and the helper
#   c: everything else stops importing the root (report/go, capsulectl, the interop programs)
STAGE_MOVES = {
    "a": {"standardhistory", "standard_history_host.go", "standard_history_test.go"},
    "b": {"agentact", "rowstatus", "test/interop/row-status"},
    "c": set(),
}
STAGE = "all"
PINS = {}
ALLOW_DRIFT = set()


def stage_of(p):
    """The stage a file or module directory belongs to."""
    if p == "internal/plugin" or p.startswith("internal/plugin/"):
        return "a"
    if p == "deal/go" or p.startswith("deal/go/"):
        return "b"
    return "c"


def in_stage(p):
    return STAGE == "all" or stage_of(p) == STAGE


def git(*args):
    return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout


def read(p):
    try:
        with open(p, encoding="utf-8") as f:
            return f.read()
    except (UnicodeDecodeError, OSError):
        return None


def write(p, text):
    os.makedirs(os.path.dirname(p) or ".", exist_ok=True)
    with open(p, "w", encoding="utf-8") as f:
        f.write(text)


def root_stays(p):
    return p in ROOT_STAYS_FILES or p.startswith(ROOT_STAYS_DIRS)


UP_QUOTED = re.compile(r'"((?:\.\./)+)')
UP_JOIN = re.compile(r'"\.\.",(?:\s*"\.\.",)*')


def shift_climbs(text, sub, delta):
    """A moved file's relative climbs that leave the moved tree (more `../` than the
    file's depth inside it) need `delta` more, since the tree now sits deeper."""
    def quoted(m):
        n = m.group(1).count("../")
        return '"' + ("../" * (n + delta) if n > sub else m.group(1))
    def joined(m):
        n = m.group(0).count('"..",')
        return m.group(0) + ((' "..",') * delta if n > sub else "")
    return UP_JOIN.sub(joined, UP_QUOTED.sub(quoted, text))


def do_moves():
    """One pass ("all") moves. In the stages the new copy is added first (a, b) so every
    file the root's other packages still use stays where it is, and the originals go in
    stage c, once nothing reads them."""
    moved = 0
    if STAGE == "c":
        todo, drifted = [], []
        for src, dst in MOVES:
            if os.path.exists(src) and os.path.exists(dst):
                todo.append(src)
                # The copy's first commit; a change to the original after it never reached the copy.
                added = git("log", "--diff-filter=A", "--format=%H", "--", dst).split()
                if added and src not in ALLOW_DRIFT and subprocess.run(
                        ["git", "diff", "--quiet", added[-1], "HEAD", "--", src]).returncode != 0:
                    drifted.append(src)
        if drifted:  # all checked before anything is deleted
            sys.exit("changed after its copy: " + ", ".join(drifted)
                     + "\nbring each change over, then rerun with --allow-drift PATH for it")
        for src in todo:
            git("rm", "-r", "-q", "--", src)  # git refuses a file with local edits
        return len(todo)
    for src, dst in MOVES:
        if STAGE != "all" and src not in STAGE_MOVES[STAGE]:
            continue
        if os.path.exists(src) and not os.path.exists(dst):
            was_dir = os.path.isdir(src)
            os.makedirs(os.path.dirname(dst), exist_ok=True)
            if STAGE == "all":
                git("mv", src, dst)
            elif was_dir:
                shutil.copytree(src, dst)
            else:
                shutil.copy2(src, dst)
            if STAGE != "all":
                git("add", "--", dst)
            moved += 1
            delta = dst.count("/") - src.count("/")
            files = [os.path.join(r, f) for r, _, fs in os.walk(dst) for f in fs] if was_dir else [dst]
            for f in files:
                if not f.endswith(".go") or not was_dir:
                    continue
                text = read(f)
                new = shift_climbs(text, f.count("/") - dst.count("/") - 1, delta)
                if new != text:
                    write(f, new)
    return moved


HOST_DIR = "internal/plugin/standardhistoryhost/"


def host_names():
    """The exported names of the moved host (they were the root's)."""
    text = read(HOST_DIR + "host.go") or ""
    names = set(re.findall(r"^(?:func|type) ([A-Z]\w*)", text, re.M))
    names |= set(re.findall(r"^var ([A-Z]\w*)", text, re.M))
    names |= set(re.findall(r"^const ([A-Z]\w*)", text, re.M))
    for blk in re.findall(r"^(?:var|const) \((.*?)^\)", text, re.M | re.S):
        names |= set(re.findall(r"^\t([A-Z]\w*)", blk, re.M))
    return names


def facade_names():
    """(kind, name) of every name the root's facade.go re-exports from the store."""
    text = read("facade.go") or ""
    out = []
    for kind, blk in re.findall(r"^(type|const|var) \((.*?)^\)", text, re.M | re.S):
        out += [(kind, n) for n in re.findall(r"^\t([A-Z]\w*)\s+= store\.", blk, re.M)]
    out += [("var", n) for n in re.findall(r"^func ([A-Z]\w*)\(", text, re.M)]
    return out


def fix_host_files():
    """host.go and its test were the root package's: they become their own package, which
    names the pure package by import and the store's names through generated aliases."""
    texts = {}
    for f in ("host.go", "host_test.go"):
        p = HOST_DIR + f
        text = read(p)
        if text is None:
            continue
        new = re.sub(r"^package \w+", "package standardhistoryhost", text, count=1, flags=re.M)
        new = new.replace('"' + SH_OLD + '"', '"' + SH_SHARED + '"')
        # the root package's tests read testdata/ from their own directory
        new = new.replace('"testdata/', '"../../../testdata/')
        new = re.sub(r'(?<!"\.\.", )"testdata"', '"..", "..", "..", "testdata"', new)
        if new != text:
            write(p, new)
        texts[f] = new
    if not texts:
        return
    body = "\n".join(texts.values())
    declared = set(re.findall(r"^(?:func|type|var|const) ([A-Z]\w*)", body, re.M))
    lines = ["// SPDX-License-Identifier: Apache-2.0", "",
             "package standardhistoryhost", "",
             "// The store's names this package's files used unqualified when they were the root",
             "// package's. Generated by scripts/remove-root-module.py; do not edit.",
             'import store "' + STORE + '"', ""]
    for kind, n in facade_names():
        if n in declared or not re.search(r"(?<![.\w])" + n + r"\b", body):
            continue
        lines.append(f"{'type' if kind == 'type' else kind} {n} = store.{n}" if kind != "var" else f"var {n} = store.{n}")
    write(HOST_DIR + "names_gen.go", "\n".join(lines) + "\n")


def exported_decls(path):
    """(kind, name) of the exported top-level declarations of one Go source file."""
    text = read(path) or ""
    out = []
    for m in re.finditer(r"^(const|var|type|func) ([A-Z]\w*)", text, re.M):
        out.append((m.group(1), m.group(2)))
    for kind, blk in re.findall(r"^(const|var) \((.*?)^\)", text, re.M | re.S):
        for n in re.findall(r"^\t([A-Z]\w*)", blk, re.M):
            out.append((kind, n))
    return out


def func_wrapper(path, name):
    """A wrapper `func Name(params) results { return impl.Name(args) }` of one single-line
    exported function; the parameter and result types resolve to the facade's own aliases."""
    m = re.search(r"^func " + name + r"\((.*?)\)\s*(.*?)\s*\{", read(path) or "", re.M)
    if not m:
        sys.exit(f"remove-root-module: {path}: no single-line signature for func {name}")
    params, results = m.group(1), m.group(2)
    names, parts, depth, cur = [], [], 0, ""
    for ch in params + ",":
        if ch in "([{":
            depth += 1
        elif ch in ")]}":
            depth -= 1
        if ch == "," and depth == 0:
            parts.append(cur.strip())
            cur = ""
        else:
            cur += ch
    for part in parts:
        names.append(part.split()[0])
    call = f"impl.{name}({', '.join(names)})"
    return f"func {name}({params}) {results} {{\n\treturn {call}\n}}\n"


def write_facade():
    if STAGE not in ("all", "b"):
        return
    src = "internal/plugin/standardhistory/standardhistory.go"
    if not os.path.exists(src):
        return
    lines = ["// SPDX-License-Identifier: Apache-2.0", "",
             "// Package standardhistory is the public path of the standard_history derivation and",
             "// checks. The implementation is internal/plugin/standardhistory, which the book and",
             "// deal launchers share; this package re-exports its pure surface (generated by",
             "// scripts/remove-root-module.py; do not edit).",
             "package standardhistory", "",
             "import impl \"" + SH_SHARED + "\"", ""]
    seen = set()
    prev = None
    for kind, name in exported_decls(src):
        if name in seen:
            continue
        seen.add(name)
        if prev is not None and prev != kind and prev != "func":
            lines.append("")  # a blank line between groups of one kind
        prev = kind
        if kind == "type":
            lines.append(f"type {name} = impl.{name}")
        elif kind == "const":
            lines.append(f"const {name} = impl.{name}")
        elif kind == "func":  # a wrapper, so no caller can reassign the shared function
            lines.append(func_wrapper(src, name))
        else:  # var: the value itself
            lines.append(f"var {name} = impl.{name}")
    text = "\n".join(lines) + "\n"
    if "time." in text:
        text = text.replace('import impl "' + SH_SHARED + '"', 'import (\n\t"time"\n\n\timpl "' + SH_SHARED + '"\n)', 1)
    write("deal/go/standardhistory/standardhistory.go", text)


DETRAND_SRC = "internal/detrand/detrand.go"

SHELFSCRIPT_HELPER = '''// SPDX-License-Identifier: Apache-2.0

// Package shelfscript is deal/go's test helper for the scripted shelf (evidencebook#254):
// the host parameters, the three keys, the witness directory and the witness receipt that
// the shelf vectors fix. The shelf script itself, its phases and its vectors stay with the
// store core; TestMatchesScript checks this copy against testdata/shelf/script.json.
// Generated by scripts/remove-root-module.py; do not edit.
package shelfscript

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	aacwitness "github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/fxamacker/cbor/v2"
	"github.com/veraison/go-cose"
)

// The host parameters every process that writes the scripted shelf uses.
const (
	FileName   = "shelf.db"
	Operator   = "shelf-vectors-operator"
	Namespace  = "shelf"
	WitnessURL = "https://witness.test"
)

func seed32(first byte) []byte {
	s := make([]byte, ed25519.SeedSize)
	for i := range s {
		s[i] = first + byte(i)
	}
	return s
}

// The keys: the record signer, the checkpoint key and the witness.
var (
	SignerKey     = ed25519.NewKeyFromSeed(seed32(0x01))
	CheckpointKey = ed25519.NewKeyFromSeed(seed32(0x11))
	WitnessKey    = ed25519.NewKeyFromSeed(seed32(0x21))
)

// Directory is the cadence's witness directory: the script's one witness.
func Directory() (aacwitness.Directory, error) {
	raw := fmt.Sprintf(`{"witnesses": [{"name": "test witness", "endpoint": %q, "key_ids": [%q]}]}`,
		WitnessURL, hex.EncodeToString(WitnessKey.Public().(ed25519.PublicKey)))
	return aacwitness.ParseDirectory([]byte(raw))
}

'''

SHELFSCRIPT_TEST = '''// SPDX-License-Identifier: Apache-2.0

package shelfscript

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMatchesScript keeps this helper's keys and host parameters equal to the shelf
// script's vectors, which stay in testdata/shelf with the store core.
func TestMatchesScript(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/action-state-group/capsule-evidence/go").Output()
	require.NoError(t, err)
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "store", "testdata", "shelf", "script.json"))
	require.NoError(t, err)
	var script struct {
		File string            `json:"file"`
		Keys map[string]string `json:"keys"`
		Host struct {
			Operator  string `json:"operator"`
			Originals struct {
				Namespace string `json:"namespace"`
			} `json:"originals"`
			Cadence struct {
				WitnessURL string `json:"witness_url"`
			} `json:"cadence"`
		} `json:"host_parameters"`
	}
	require.NoError(t, json.Unmarshal(raw, &script))
	assert.Equal(t, script.File, FileName)
	assert.Equal(t, script.Host.Operator, Operator)
	assert.Equal(t, script.Host.Originals.Namespace, Namespace)
	assert.Equal(t, script.Host.Cadence.WitnessURL, WitnessURL)
	for name, key := range map[string]ed25519.PrivateKey{"signer": SignerKey, "checkpoint": CheckpointKey, "witness": WitnessKey} {
		assert.Equal(t, script.Keys[name+"_seed"], hex.EncodeToString(key.Seed()), name)
	}
}
'''


def write_helper():
    if STAGE not in ("all", "b"):
        return
    if os.path.exists(DETRAND_SRC):
        write("deal/go/internal/detrand/detrand.go", read(DETRAND_SRC))
        if os.path.exists("internal/detrand/detrand_test.go"):
            write("deal/go/internal/detrand/detrand_test.go", read("internal/detrand/detrand_test.go"))
    receipt = read("internal/shelfscript/receipt.go")
    if receipt is not None:
        body = receipt.split(")\n", 1)[1]  # after the import block
        body = body.replace("evidencebook.", "evidencebook.")
        write("deal/go/internal/shelfscript/shelfscript.go", SHELFSCRIPT_HELPER + body.lstrip("\n"))
        write("deal/go/internal/shelfscript/script_test.go", SHELFSCRIPT_TEST)


def importers(modules):
    for p in git("ls-files", "*.go").split("\n"):
        if p and not root_stays(p) and os.path.isfile(p) and in_stage(p):
            yield p


def host_import(p):
    """Every file of deal/go names the public facade (so the facade is what its tests exercise); the
    other modules, which must not link deal/go, name the shared package.
    (The host's own files are in the host package; this is for the pure package.)"""
    if p.startswith("deal/go/") and not p.startswith("deal/go/standardhistory/"):
        return SH_PUBLIC
    return SH_SHARED


def in_code(text, pattern):
    """Whether the pattern occurs outside // comments."""
    code = "\n".join(re.sub(r"//.*$", "", l) for l in text.split("\n"))
    return re.search(pattern, code) is not None


def add_import(text, path):
    """Add an import of path: into the import block, or as its own statement after the
    package clause for a file with no block."""
    if re.search(r'"' + re.escape(path) + '"', text):
        return text
    if re.search(r"^import \(\n", text, re.M):
        return re.sub(r"(^import \(\n)", r'\1\t"' + path + '"\n', text, count=1, flags=re.M)
    return re.sub(r"(^package \w+\n)", r'\1\nimport "' + path + '"\n', text, count=1, flags=re.M)


def drop_import(text, path):
    return re.sub(r'(?m)^(?:\t|import )"' + re.escape(path) + '"\n', "", text)


def rewrite_go(p, hosts):
    text = read(p)
    if text is None or ROOT not in text:
        return False
    new = text
    uses_host = [n for n in hosts if re.search(r"\bevidencebook\." + n + r"\b", new)]
    if uses_host:
        new = re.sub(r"\bevidencebook\.(" + "|".join(sorted(uses_host)) + r")\b", r"standardhistoryhost.\1", new)
    for old, repl in HELPER_OLD.items():
        if p.startswith("deal/go/"):
            new = new.replace('"' + old + '"', '"' + repl + '"')
    for old, repl in IMPORT_MOVES:
        new = new.replace('"' + old + '"', '"' + repl + '"')
    new = new.replace('"' + SH_OLD + '"', '"' + host_import(p) + '"')
    if uses_host:
        new = add_import(new, SH_HOST)
    # the root package becomes the store, under the alias the file already uses
    if in_code(new, r"\bevidencebook\."):
        new = re.sub(r'(?m)^(\s*(?:import\s+)?)(?:evidencebook )?"' + re.escape(ROOT) + r'"$', r'\1evidencebook "' + STORE + '"', new)
    else:
        new = re.sub(r'(?m)^\s*(?:import\s+)?(?:evidencebook |_ )?"' + re.escape(ROOT) + r'"\n', "", new)
    if not in_code(new, r"\bstandardhistoryhost\."):
        new = drop_import(new, SH_HOST)
    if new == text:
        return False
    write(p, new)
    return True


def module_of(p):
    """The directory of the go.mod that owns the file."""
    d = os.path.dirname(p)
    while d:
        if os.path.exists(os.path.join(d, "go.mod")):
            return d
        d = os.path.dirname(d)
    return "."


# Packages that stay in the root module until capsule-evidence#537.
ROOT_PKGS = ("adapter", "evidenceplan", "inferencehistory", "personalhistorybasic",
             "personalhistoryoutcome", "witness", "internal/detrand", "internal/shelfscript",
             "cmd/evidencebook")


def imports_exact(src, path):
    return re.search(r'(?m)^\s*(?:import\s+)?(?:[\w.]+\s+)?"' + re.escape(path) + r'"\s*$', src) is not None


def imports(src, path):
    """Whether the Go source has an import declaration of the path or of one below it."""
    return re.search(r'(?m)^\s*(?:import\s+)?(?:[\w.]+\s+)?"' + re.escape(path) + r'(?:/[^"]*)?"\s*$', src) is not None


def fix_modfiles():
    own = {ROOT + "/deal/go", ROOT + "/internal/plugin"}
    for gm in [p for p in git("ls-files", "go.mod", "**/go.mod").split("\n") if p]:
        d = os.path.dirname(gm) or "."
        if d == "." or not (in_stage(d) or (STAGE == "c" and d == "deal/go")):
            continue
        text = read(gm)
        files = [p for p in git("ls-files", "--", d).split("\n") if p.endswith(".go") and module_of(p) == d]
        src = "\n".join(read(p) or "" for p in files)
        new = text
        root_left = imports_exact(src, ROOT) or any(imports(src, ROOT + "/" + q) for q in ROOT_PKGS)
        if not root_left:
            new = re.sub(r"(?m)^\s*(?:require\s+)?" + re.escape(ROOT) + r" v\S+.*\n", "", new)
        mod = re.search(r"^module (\S+)", new, re.M).group(1)
        for dep in own:
            if dep != mod and imports(src, dep) and dep not in new:
                new = new.rstrip("\n") + f"\n\nrequire {dep} {PINS.get(dep, PLACEHOLDER)}\n"
        for dep, ver in PINS.items():
            new = re.sub(r"(?m)^(\s*(?:require\s+)?)" + re.escape(dep) + r" v\S+", r"\g<1>" + dep + " " + ver, new)
        if new != text:
            write(gm, new)
            sumf = os.path.join(d, "go.sum")
            if os.path.exists(sumf) and not re.search(r"(?m)^\s*(?:require\s+)?" + re.escape(ROOT) + r" v", new):
                s = read(sumf)
                write(sumf, "".join(l for l in s.splitlines(True) if not l.startswith(ROOT + " ")))


def rewrite_texts():
    n = 0
    if STAGE not in ("all", "b"):
        return n
    for p, edits in FILE_REPLACEMENTS.items():
        for old, repl in edits:
            text = read(p)  # again for each edit: the one before may have rewritten the file
            if text is not None and repl not in text and old in text:
                write(p, text.replace(old, repl, 1))
                n += 1
    for p in git("ls-files", "-z").split("\0"):
        if not p or p.startswith(TEXT_EXCLUDE) or p.endswith("CHANGELOG.md") or not os.path.isfile(p):
            continue
        text = read(p)
        if text is None:
            continue
        new = text
        for old, repl in TEXT_REPLACEMENTS:
            new = old.sub(repl, new)
        if new != text:
            write(p, new)
            n += 1
    return n


def rewrite_adapter_imports():
    """Stage c (and the one pass): the root's adapter/{acp,ucp,x402} only re-export
    capsule-evidence's go/store/adapter, so a file outside adapter/ and cmd/evidencebook
    imports the store's package directly (the package names are the same)."""
    if STAGE not in ("all", "c"):
        return 0
    n = 0
    for p in git("ls-files", "*.go").split("\n"):
        if not p or p.startswith(("adapter/", "cmd/evidencebook/")) or not os.path.isfile(p):
            continue
        text = read(p)
        if text is None or ROOT + "/adapter" not in text:
            continue
        new = re.sub(r'"' + re.escape(ROOT) + r'/adapter((?:/\w+)?)"', r'"' + STORE + r'/adapter\1"', text)
        if new != text:
            write(p, new)
            subprocess.run(["gofmt", "-w", p], check=True)
            n += 1
    return n


def main():
    global STAGE
    import argparse
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--stage", choices=["a", "b", "c", "all"], default="all")
    ap.add_argument("--allow-drift", action="append", default=[], metavar="PATH",
                    help="stage c: delete this original although it changed after its copy (the change was brought over by hand)")
    ap.add_argument("--pin", action="append", default=[], metavar="MODULE=VERSION",
                    help="require this own module at a merged commit's pseudo-version")
    args = ap.parse_args()
    STAGE = args.stage
    global ALLOW_DRIFT
    ALLOW_DRIFT = set(args.allow_drift)
    for pin in args.pin:
        mod, _, ver = pin.partition("=")
        PINS[mod if mod.startswith(ORG) else ORG + mod] = ver
    if not (os.path.isdir(".git") or os.path.isfile(".git")):
        sys.exit("run from the repository root")
    moved = do_moves()
    fix_host_files()
    write_facade()
    write_helper()
    adapters = rewrite_adapter_imports()
    hosts = host_names()
    changed = [p for p in importers(None) if rewrite_go(p, hosts)]
    if changed:
        subprocess.run(["gofmt", "-w", *changed], check=True)
    gen = [p for p in (HOST_DIR + "names_gen.go",) if os.path.exists(p)]
    gen += [os.path.join(r, f) for d in ("deal/go/standardhistory", "deal/go/internal/detrand", "deal/go/internal/shelfscript")
            if os.path.isdir(d) for r, _, fs in os.walk(d) for f in fs if f.endswith(".go")]
    if gen:
        subprocess.run(["gofmt", "-w", *gen], check=True)
    texts = rewrite_texts()
    fix_modfiles()
    print(f"remove-root-module: rewrote {texts} text files")
    print(f"remove-root-module: moved {moved}; rewrote {len(changed)} Go files; {adapters} adapter imports to the store")
    stay = [p for p in git("ls-files", "*.go", "go.mod", "go.sum").split("\n")
            if p and root_stays(p)]
    print(f"left in the root module until capsule-evidence#537: {len(stay)} Go files")


if __name__ == "__main__":
    main()
