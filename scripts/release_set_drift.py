#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""The release set's manifest check and the drift check every product reuses (RULES v2.1 R9 and R19, company-internal-all#214).

``release-set/release-set.json`` names one release-set version and the exact versions it carries (docs/RELEASE-SET.md).
A product pins that one version; this script fails when what the product pins or installs differs from it. Python
standard library only, so a product's CI runs it as it is. Exit status: 0 the compared things are equal, 1 they differ
or the file is invalid, 2 something could not be read, so no check passes without having compared.

    release_set_drift.py manifest [--online] [FILE]            validate the manifest; --online also verifies every entry live
    release_set_drift.py resolve --release OUT                 the newest published release set, read once, written to OUT
    release_set_drift.py resolve --main SET OUT                each component of SET at its main, read once, written to OUT
    release_set_drift.py pins SET PINS [--root DIR]            a product's pins and forbidden references against SET
    release_set_drift.py artifacts SET FILE... [--pins PINS]   installed binaries and assets against SET
    release_set_drift.py pack SET COMPILER_OUTPUT.json         a compiled pack's definition digest against SET's packs
"""
from __future__ import annotations

import argparse
import atexit
import fnmatch
import hashlib
import io
import json
import os
import platform
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
MANIFEST = ROOT / "release-set" / "release-set.json"
SCHEMA = ROOT / "release-set" / "schema.json"
SHA256 = re.compile(r"^[0-9a-f]{64}$")
# Names a moving thing, for the message only. What decides is equality with the set's tag or commit, so a branch name this
# list has never seen fails as well.
FLOATING = re.compile(r"^(latest|main|master|head|refs/heads/.*|origin/.*)$", re.I)
# A reference to a moving thing anywhere in an install file, whatever else the file pins: a pin on one line does not excuse
# another line that follows `latest` or a branch. A product may add its own in `moving_patterns`.
MOVING_PATTERNS = [r"releases/latest", r"@(main|master)\b", r"refs/heads/", r"/archive/(main|master)\b"]
# These two are only moving when the line is about one of our components (`docker run postgres:latest` is not ours).
COMPONENT_MOVING = [r"\blatest\b"]
# A branch checkout is moving in a file that installs any of our components, even with clone, cd and checkout on separate lines.
# `git -C dir` is allowed before the verb; after `--` a word is a path, not a branch (`git checkout -- docs/main`).
_GIT = r"\bgit(?:\s+-C\s+\S+)?"
FILE_MOVING = [_GIT + r"\s+(?:checkout|switch)\s+(?:-(?!-\s)\S*\s+)*(?:main|master)\b",
               _GIT + r"\s+clone\b.*\s(?:-b|--branch)(?:\s+|=)(?:main|master)\b"]
MAX_DIGEST_BYTES = 256_000_000
OWNER = "github.com/action-state-group"
# What each component must carry, so a manifest cannot be made to pass by leaving a check out of an entry: a Go module path
# for every component a Go binary links, a published release for the two release artifacts (capsulectl with assets), and the
# npm package for the viewer script.
GO_MODULES = {"capsule-cli": f"{OWNER}/capsule-cli", "capsule-engine": f"{OWNER}/capsule-engine/go",
              "capsule-viewer-go": f"{OWNER}/capsule-viewer/go", "capsule-emit-go": f"{OWNER}/capsule-emit/go",
              "capsule-evidence-go": f"{OWNER}/capsule-evidence/go",
              "capsule-evidence-capsulectl": f"{OWNER}/capsule-evidence/capsulectl",
              "checkpointed-local-log-go": f"{OWNER}/checkpointed-local-log/go", "gate": f"{OWNER}/agent-action-capsule/go"}
# A module of this repository that moved to its actionstate path (evidencebook#1294, docs/design/module-paths.md 6.3): a published
# set records what was published, the old path, and release-set/ is never rewritten; a go.mod that requires the module under
# either path, and a pin file that names either, is the same component.
RENAMED_MODULES = {f"{OWNER}/capsule-engine/go": f"{OWNER}/actionstate/engine/go",
                   f"{OWNER}/capsule-viewer/go": f"{OWNER}/actionstate/report/viewer/go"}
# Where a renamed module's history now lives. Its new path starts at v0.0.0 (the old repository's tags are another module's), so
# a pin at the new path is held to the commit being on that repository's main, not to a version above the set's.
RENAMED_HOME = {f"{OWNER}/actionstate/engine/go": "action-state-group/actionstate",
                f"{OWNER}/actionstate/report/viewer/go": "action-state-group/actionstate"}


def module_names(module: str) -> set[str]:
    """The paths one module is known by: its own, and its old or new path when it was renamed."""
    names = {module}
    for old, new in RENAMED_MODULES.items():
        if module in (old, new):
            names |= {old, new}
    return names


# capsule-evidence/go is the module capsule-emit/go moved to (evidencebook#1940). A set may carry it beside capsule-emit-go while
# the released builders still link the old path, so no builder is required to require it; one that does must require the set's version.
# capsule-evidence/capsulectl is the capsulectl core, which capsulectl's release carries from capsule-evidence's own release instead of
# capsule-cli's (evidencebook#1950, Steven's ruling u1669): a set that carries it names the core's own version, which capsulectl's
# go.mod must require, and capsulectl is then numbered by itself. A set without it (sets 1 to 5) keeps the core in capsulectl's assets.
OPTIONAL_MODULES = ("capsule-evidence-go", "capsule-evidence-capsulectl")
CORE = "capsule-evidence-capsulectl"
CORE_REPO = "action-state-group/capsule-evidence"
RELEASED = {"capsule-cli", "capsulectl", "capsule-evidence-capsulectl"}
# The set's Go modules capsule-cli is built from (the engine is linked by capsulectl's release, not by capsule-cli).
CLI_REQUIRES = ("capsule-viewer-go", "capsule-emit-go", "checkpointed-local-log-go", "gate")
#: The engine module the company's binaries link. From set ENGINE_STATED_FROM a company set states the version of it that
#: its capsule-engine holds (``capsule-engine.engine_version``, actionstate#3698): ``go_version`` stays the old
#: repository's tag, and the release's own version number does not say which engine was built (v0.47.0 built v0.46.0).
ENGINE_MODULE = f"{OWNER}/actionstate/engine/go"
ENGINE_STATED_FROM = 13
ENGINE_BINARIES = ("capsule-engine", "capsulectl-actionstate", "capsulectl-book", "capsulectl-deal")  # these link the engine
PLATFORMS = ("linux-amd64", "linux-arm64", "darwin-arm64")
# One capsulectl release carries the engine and the plugins; the presentation plugin is a capsule-cli release asset.
CTL_BINARIES = ("capsulectl", "capsulectl-book", "capsulectl-deal", "capsule-engine")
CLI_BINARIES = ("capsulectl-presentation",)
REQUIRED_ASSETS = {"capsulectl": CTL_BINARIES, "capsule-cli": CLI_BINARIES, CORE: ("capsulectl",)}
# A set that carries CORE: the core binary is CORE's asset, not capsulectl's, and capsule-cli's release carries the result launcher too.
CTL_BINARIES_SPLIT = tuple(b for b in CTL_BINARIES if b != "capsulectl")
CLI_BINARIES_SPLIT = CLI_BINARIES + ("capsulectl-result",)
# A company release (capsulectl's tag actionstate/vX.Y.Z, evidencebook#1297, docs/design/one-release.md): every launcher is
# built from this repository and listed under capsulectl, the core is CORE's asset, and there is no capsule-cli component.
# Sets cut before name a capsulectl/vX.Y.Z tag and keep the rules above.
COMPANY_PREFIX = "actionstate/"
COMPANY_REPO = "action-state-group/actionstate"
COMPANY_BINARIES = tuple(f"capsulectl-{n}" for n in ("book", "deal", "actionstate", "contract", "discover", "map", "settlement",
                                                     "judge", "calibration", "presentation", "result")) + ("capsule-engine",)


PAIRING_SCHEMA = "actionstate-pairing/1"


def is_company(components: dict) -> bool:
    return str(components.get("capsulectl", {}).get("tag", "")).startswith(COMPANY_PREFIX)


# The public rules-check launcher ships with capsulectl from v0.1.15 (evidencebook#1298): a set whose capsulectl is that version
# or later must list it for every platform; sets 1 to 3 name older capsulectl releases, which never carried it.
LAUNCHER = "capsulectl-actionstate"
LAUNCHER_SINCE = (0, 1, 15)


def ships_launcher(ver: str) -> bool:
    """Whether a capsulectl release of this version (vX.Y.Z, possibly with a pre-release suffix) carries the launcher."""
    m = re.match(r"v(\d+)\.(\d+)\.(\d+)", ver)
    return m is not None and tuple(int(g) for g in m.groups()) >= LAUNCHER_SINCE
PAGE_SCRIPT = "dist/history-view.iife.js"


def is_pseudo(version: str, commit: str) -> bool:
    """A Go pseudo-version of the commit: vX.Y.Z-TIMESTAMP-COMMIT12 (no earlier tag), vX.Y.Z-pre.0.TIMESTAMP-COMMIT12 or
    vX.Y.Z-0.TIMESTAMP-COMMIT12 (golang.org/x/mod/module/pseudo.go)."""
    # Numbers have no leading zero, as in Go's semver (golang.org/x/mod/semver). Forms: vX.0.0-TIMESTAMP-C (no earlier
    # version), vX.Y.Z-PRE.0.TIMESTAMP-C (after a prerelease), vX.Y.Z-0.TIMESTAMP-C (after a release).
    pre = rf"(?:{_IDENT}(?:\.{_IDENT})*\.)?"
    return bool(re.fullmatch(rf"(?:v{_NUM}\.0\.0-|v{_NUM}\.{_NUM}\.{_NUM}-{pre}0\.)\d{{14}}-" + commit[:12], version, re.ASCII))


class Cannot(Exception):
    """Something could not be read (exit 2)."""


class Drift(Exception):
    """A version the Go tool itself refuses (exit 1)."""


# ---- versions: Go's semver precedence and what Go says a version is ----------------------------------------------------
_NUM, _IDENT = r"(?:0|[1-9]\d*)", r"(?:0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*)"  # golang.org/x/mod/semver
SEMVER = re.compile(rf"^v({_NUM})\.({_NUM})\.({_NUM})(?:-({_IDENT}(?:\.{_IDENT})*))?(?:\+incompatible)?$", re.ASCII)  # Go reads ASCII digits only


def semver_key(version: str):
    """A sort key in semantic-version precedence order, or None when the string is not a version."""
    m = SEMVER.match(version)
    if not m:
        return None
    pre = m.group(4)
    ids = (1,) if pre is None else (0, tuple((0, int(i), "") if i.isdigit() else (1, 0, i) for i in pre.split(".")))
    return int(m.group(1)), int(m.group(2)), int(m.group(3)), ids


def is_release(version: str) -> bool:
    """Whether the string is exactly vX.Y.Z: no prerelease part (every pseudo-version has one) and no +incompatible."""
    return bool(re.fullmatch(rf"v{_NUM}\.{_NUM}\.{_NUM}", version, re.ASCII))


GO_REFUSALS = ("invalid version:", "invalid pseudo-version:", "unknown revision", "resolves to version")
READ_FAILURES = ("exit status", "fatal:", "dial tcp", "i/o timeout", "TLS ", "connection ", "HTTP ", "reading https://")


_go_dir: str | None = None


def go_dir() -> str:
    """The directory of this run's Go module cache: empty when the run starts, filled only from the source repositories,
    removed when the process ends. Every lookup of the run shares it, so a repository is cloned once: this one is large
    enough that a clone for each module asked about did not finish within go_origin's limit (#3417)."""
    global _go_dir
    if _go_dir is None:
        # not TemporaryDirectory(ignore_cleanup_errors=True): that needs Python 3.10, and macOS ships 3.9 (#3315)
        _go_dir = tempfile.mkdtemp()
    return _go_dir


def drop_go_dir() -> None:
    global _go_dir
    if _go_dir is not None:
        shutil.rmtree(_go_dir, ignore_errors=True)
        _go_dir = None


atexit.register(drop_go_dir)


def blobless(env: dict) -> dict:
    """env with git told to fetch commits and trees and leave file contents until one is read: a lookup needs the history
    and a go.mod, and a whole copy of this repository is large enough that the fetch passed go_origin's limit (#3603)."""
    given = env.get("GIT_CONFIG_COUNT") or "0"
    if not given.isascii() or not given.isdigit():
        raise Cannot(f"GIT_CONFIG_COUNT is not a count: {given!r}")
    n, env = int(given), dict(env)
    pairs = (("remote.origin.promisor", "true"), ("remote.origin.partialclonefilter", "blob:none"))
    for i, (key, value) in enumerate(pairs, n):
        env[f"GIT_CONFIG_KEY_{i}"], env[f"GIT_CONFIG_VALUE_{i}"] = key, value
    env["GIT_CONFIG_COUNT"] = str(n + len(pairs))
    return env


def go_origin(module: str, version: str) -> tuple[str, str]:
    """(repository URL, full commit) of a module version, asked of the source repository with this run's own module cache
    (go_dir), so Go itself validates a pseudo-version's base and timestamp and no answer cached before the run stands in. A version Go refuses raises Drift;
    anything else that fails (network, a missing tool, an answer without the commit) raises Cannot."""
    whole = dict(os.environ, GOPROXY="direct", GONOPROXY="", GOPRIVATE="", GOWORK="off", GO111MODULE="on",
                 GOFLAGS="-modcacherw", GOTOOLCHAIN="local", GIT_TERMINAL_PROMPT="0")
    env = blobless(whole)
    # A full fetch of a large repository can stall or drop, so a run or read that fails is tried once more
    # (actionstate#3486); a version Go refuses is a verdict and is not asked again.
    for attempt in (1, 2):
        if attempt == 2:
            drop_go_dir()  # a killed or failed git can leave the cache locked (#3603), so the retry starts an empty one
        tmp = go_dir()
        env["GOMODCACHE"] = os.path.join(tmp, "mod")
        try:
            r = subprocess.run(["go", "list", "-m", "-json", f"{module}@{version}"], cwd=tmp, env=env, capture_output=True,
                               text=True, stdin=subprocess.DEVNULL, timeout=150)  # both together as one was
        except (OSError, subprocess.TimeoutExpired) as exc:
            if attempt == 1:
                continue
            raise Cannot(f"cannot run go list for {module}@{version}: {exc}") from exc
        why = r.stderr.strip()
        refused = any(v in why for v in GO_REFUSALS) and not any(f in why for f in READ_FAILURES)
        # Go reads any failed `git cat-file` as a file that is not there, a blob not fetched on demand included,
        # so a missing go.mod is a verdict only from a whole fetch.
        if env is not whole and refused and "missing" in why and "go.mod" in why:
            env, refused = whole, False  # no verdict: ask again whole, and a second attempt leaves none
            if attempt == 1:
                continue
        if r.returncode == 0 or refused or attempt == 2:
            break
    if r.returncode != 0:
        # Go words its verdicts on a version this way, and wraps a failed git or network read in the same words, so a
        # verdict counts as drift only when nothing in it says a read failed.
        if refused:
            raise Drift(why)
        raise Cannot(f"go list {module}@{version} failed: {why}")
    try:
        info = json.loads(r.stdout)
        got, origin = info["Version"], info["Origin"]
        url, commit = origin["URL"], origin["Hash"]
    except (ValueError, KeyError, TypeError) as exc:
        raise Cannot(f"go list {module}@{version} gave no origin: {exc}") from exc
    if got != version or not re.fullmatch(r"[0-9a-f]{40}", str(commit)):
        raise Cannot(f"go list {module}@{version} answered {got} at {commit!r}, not that version at a full commit")
    return url, commit


# ---- the schema: the small subset of JSON Schema release-set/schema.json uses ------------------------------------------
def validate(value, schema: dict, path: str = "$", top: dict | None = None) -> list[str]:
    top = top or schema
    if "$ref" in schema:  # only "#/<member>" of the schema file
        schema = top[schema["$ref"].removeprefix("#/")]
    errs: list[str] = []
    t = schema.get("type")
    kinds = {"object": dict, "array": list, "string": str, "integer": int, "boolean": bool}
    if t and (not isinstance(value, kinds[t]) or (t == "integer" and isinstance(value, bool))):
        return [f"{path}: want {t}"]
    if "const" in schema and value != schema["const"]:
        errs.append(f"{path}: want {schema['const']!r}")
    if "pattern" in schema and not re.search(schema["pattern"], value):
        errs.append(f"{path}: {value!r} does not match {schema['pattern']}")
    if "minimum" in schema and value < schema["minimum"]:
        errs.append(f"{path}: below {schema['minimum']}")
    if t == "object":
        for k in schema.get("required", []):
            if k not in value:
                errs.append(f"{path}: missing {k}")
        props = schema.get("properties", {})
        for k, v in value.items():
            if k in props:
                errs += validate(v, props[k], f"{path}.{k}", top)
            elif "patternProperties" in schema and any(re.search(p, k) for p in schema["patternProperties"]):
                p = next(p for p in schema["patternProperties"] if re.search(p, k))
                errs += validate(v, schema["patternProperties"][p], f"{path}.{k}", top)
            elif schema.get("additionalProperties") is False:
                errs.append(f"{path}: unknown member {k}")
            elif isinstance(schema.get("additionalProperties"), dict):
                errs += validate(v, schema["additionalProperties"], f"{path}.{k}", top)
    if t == "array":
        for i, v in enumerate(value):
            errs += validate(v, schema.get("items", {}), f"{path}[{i}]", top)
    return errs


def load_set(path: Path) -> dict:
    try:
        return json.loads(Path(path).read_text())
    except (OSError, ValueError) as exc:
        raise Cannot(f"cannot read the release set {path}: {exc}") from exc


def manifest_digest(doc: dict) -> str:
    """The set's digest: sha256 of its canonical JSON (sorted keys, no spacing) without the `resolved` member, so it is the same
    for the file in the repository, the copy a release carries and a resolved copy, and a resolved copy that was edited differs."""
    body = {k: v for k, v in doc.items() if k != "resolved"}
    return hashlib.sha256(json.dumps(body, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def check_set(doc, committed: bool = False) -> list[str]:
    """Structure from schema.json, then the rules a schema cannot say. A Go version is bound to the source: a tag entry's is
    its tag's version, a no-tag entry's is a pseudo-version ending in its commit, so a version cannot be edited to `main` or to
    another commit while the tag and commit stay."""
    try:
        schema = json.loads(SCHEMA.read_text())
    except (OSError, ValueError) as exc:
        raise Cannot(f"cannot read {SCHEMA}: {exc}") from exc
    errs = validate(doc, schema)
    if errs:
        return errs
    if committed and "resolved" in doc:
        return ["a published or committed manifest carries a resolved member: only a resolution writes one"]
    from_main = doc.get("resolved", {}).get("from") == "main"  # a set resolved from main has no tags, releases or npm files
    company = is_company(doc["components"])
    if company:
        ctl = doc["components"]["capsulectl"]
        if ctl.get("repo") != COMPANY_REPO:
            errs.append(f"components.capsulectl: a company release is {COMPANY_REPO}'s, not {ctl.get('repo')}'s")
        if "capsule-cli" in doc["components"]:
            errs.append("components.capsule-cli: a company release carries its launchers itself, so the set names no capsule-cli")
        if CORE not in doc["components"]:
            errs.append(f"components: a company release takes the core from {CORE}, which the set does not name")
    elif not from_main and "capsule-cli" not in doc["components"]:
        errs.append("components: missing capsule-cli")
    for name, c in doc["components"].items():
        at = f"components.{name}"
        if from_main and ("tag" in c or "release" in c or "assets" in c or "npm" in c):
            errs.append(f"{at}: a set resolved from main carries no tag, release, assets or npm files")
        if name in GO_MODULES and c.get("go_module") != GO_MODULES[name]:
            errs.append(f"{at}: go_module must be {GO_MODULES[name]}")
        if name in GO_MODULES and "go_version" not in c and not from_main:
            errs.append(f"{at}: must name the exact go_version a build links")
        if name == CORE and not from_main and (c.get("repo") != CORE_REPO or ("tag" in c and c["tag"] != f"capsulectl/{c.get('go_version')}")):
            errs.append(f"{at}: the core is {CORE_REPO}'s release with the tag capsulectl/<go_version>, not {c.get('repo')} {c.get('tag')}")
        if name in RELEASED and not c.get("release") and not from_main:
            errs.append(f"{at}: must be a published release (release: true)")
        if name in REQUIRED_ASSETS and "tag" in c and not from_main:
            ver = c["tag"].rsplit("/", 1)[-1]
            split = CORE in doc["components"]
            binaries = {"capsulectl": CTL_BINARIES_SPLIT, "capsule-cli": CLI_BINARIES_SPLIT}.get(name) if split else None
            binaries = (binaries or REQUIRED_ASSETS[name]) + ((LAUNCHER,) if name == "capsulectl" and ships_launcher(ver) else ())
            if company and name == "capsulectl":
                binaries = COMPANY_BINARIES
                errs += [f"{at}: must list asset {a}" for a in (f"standard-history-{ver}.tar.gz", f"deal-view-{ver}.tar.gz")
                         if a not in c.get("assets", {})]
            want = [f"{b}-{ver}-{pl}" for b in binaries for pl in PLATFORMS]
            errs += [f"{at}: must list asset {a}" for a in want if a not in c.get("assets", {})]
        if name == "capsule-viewer-ts" and not from_main and PAGE_SCRIPT not in c.get("npm", {}).get("files", {}):
            errs.append(f"{at}: npm must list {PAGE_SCRIPT}")
        if name == "capsule-viewer-ts" and "npm" not in c and not from_main:
            errs.append(f"{at}: must name its npm package and the page script's digest")
        if ("tag" in c) == ("branch" in c):
            errs.append(f"{at}: exactly one of tag (a released tag) or branch (main, for a commit with no tag)")
        if "tag" not in c:
            for k in ("assets", "release", "npm"):
                if k in c:
                    errs.append(f"{at}: {k} belongs to a released tag")
        if c.get("assets") and not c.get("release"):
            errs.append(f"{at}: assets are the release's, so release must be true")
        if "go_version" in c and "go_module" not in c:
            errs.append(f"{at}: go_version needs go_module")
        if name == "capsule-engine" and company and not from_main and doc["release_set"] >= ENGINE_STATED_FROM \
                and "engine_version" not in c:
            errs.append(f"{at}: set {doc['release_set']} must state engine_version")
        if "engine_version" in c and name != "capsule-engine":
            errs.append(f"{at}: engine_version belongs to capsule-engine")
        if "go_module" in c:
            if "tag" in c and c.get("go_version") != c["tag"].rsplit("/", 1)[-1]:
                errs.append(f"{at}: go_version {c.get('go_version')} is not the tag's version {c['tag'].rsplit('/', 1)[-1]}")
            if "branch" in c and "go_version" in c and not is_pseudo(c["go_version"], c["commit"]):
                errs.append(f"{at}: go_version {c['go_version']} is not a pseudo-version of commit {c['commit'][:12]}")
        if "npm" in c and not c["npm"].get("files"):
            errs.append(f"{at}: npm lists no file")
    if not from_main:
        errs += _release_errs(doc["components"])
    return errs


def _release_errs(components: dict) -> list[str]:
    """What holds across entries: a set without CORE has capsulectl and capsule-cli released as one version (a plugin is refused
    by a core of another); a set with CORE numbers capsulectl by itself and holds the core pin instead (capsulectl's go.mod
    must require CORE's version, checked when the set is cut and in every build), so no two numbers need to match. An asset
    name listed twice has one digest, since `artifacts` compares a file by its name."""
    errs: list[str] = []
    versions = {n: components[n]["tag"].rsplit("/", 1)[-1] for n in RELEASED if "tag" in components.get(n, {})}
    if CORE not in components and len(set(versions.values())) > 1:
        errs.append(f"components: capsule-cli {versions['capsule-cli']} and capsulectl {versions['capsulectl']} are not one version")
    seen: dict[str, str] = {}
    for name, c in components.items():
        for a, digest in _listed_files(c):
            if seen.setdefault(a, digest) != digest:
                errs.append(f"components.{name}: asset {a} is listed with another digest elsewhere")
    return errs


def _listed_files(c: dict) -> list[tuple[str, str]]:
    """The (file name, sha256) pairs an entry lists, release assets and npm files, as `artifacts` matches them."""
    return list(c.get("assets", {}).items()) + [(Path(p).name, d) for p, d in c.get("npm", {}).get("files", {}).items()]


# ---- the remote: every read of GitHub and npm goes through this, so tests replace it -------------------------------------
class Remote:
    def tag_commit(self, repo: str, tag: str) -> str | None:
        """The commit a tag names (peeled), or None when the tag does not exist."""
        refs = self._ls_remote(repo, ["--tags"], [f"refs/tags/{tag}", f"refs/tags/{tag}^{{}}"])
        return refs.get(f"refs/tags/{tag}^{{}}") or refs.get(f"refs/tags/{tag}")

    def branch_head(self, repo: str, branch: str) -> str:
        refs = self._ls_remote(repo, [], [f"refs/heads/{branch}"])
        if f"refs/heads/{branch}" not in refs:
            raise Cannot(f"{repo} has no branch {branch}")
        return refs[f"refs/heads/{branch}"]

    @staticmethod
    def _ls_remote(repo: str, flags: list[str], refs: list[str]) -> dict[str, str]:
        try:
            out = subprocess.run(["git", "ls-remote", *flags, f"https://github.com/{repo}", *refs],
                                 capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60, check=True).stdout
        except (subprocess.CalledProcessError, subprocess.TimeoutExpired, OSError) as exc:
            raise Cannot(f"cannot read {repo}: {exc}") from exc
        return {line.split()[1]: line.split()[0] for line in out.splitlines() if line.strip()}

    def on_branch(self, repo: str, commit: str, branch: str) -> bool:
        """Whether the commit is the branch head or an ancestor of it."""
        status = self._api(f"repos/{repo}/compare/{branch}...{commit}").get("status")
        if status not in ("identical", "behind", "ahead", "diverged"):
            raise Cannot(f"{repo} did not say how {commit} compares with {branch}")
        return status in ("identical", "behind")

    def tree(self, repo: str, commit: str, path: str) -> dict[str, str]:
        """{file path under ``path``: blob sha} of the folder at a commit."""
        parent, _, name = path.rpartition("/")
        entries = self._api(f"repos/{repo}/contents/{parent}?ref={commit}")
        sha = next((e["sha"] for e in entries if e["name"] == name and e["type"] == "dir"), None)
        if sha is None:
            raise Cannot(f"{repo} has no folder {path} at {commit}")
        data = self._api(f"repos/{repo}/git/trees/{sha}?recursive=1")
        if data.get("truncated"):
            raise Cannot(f"{repo} did not list all of {path} at {commit}")
        return {e["path"]: f"{e['mode']} {e['sha']}" for e in data["tree"] if e["type"] != "tree"}

    def release(self, repo: str, tag: str) -> dict | None:
        """{"draft": bool, "assets": {name: {"url": ..., "digest": sha256 hex or ""}}}, or None when there is no release."""
        try:
            data = self._api(f"repos/{repo}/releases/tags/{tag}")
        except Cannot as exc:
            if "HTTP 404" in str(exc):
                return None
            raise
        return {"draft": bool(data.get("draft")),
                "assets": {a["name"]: {"url": a["browser_download_url"], "digest": str(a.get("digest") or "").removeprefix("sha256:")}
                           for a in data.get("assets", [])}}

    def releases(self, repo: str, prefix: str) -> list[dict]:
        """Every release whose tag starts with prefix, across pages."""
        out: list[dict] = []
        for page in range(1, 21):
            data = self._api(f"repos/{repo}/releases?per_page=100&page={page}")
            out += [r for r in data if r.get("tag_name", "").startswith(prefix)]
            if len(data) < 100:
                return out
        raise Cannot(f"{repo} has more releases than the 20 pages this reads")

    def file(self, repo: str, commit: str, path: str) -> bytes:
        return self._get(f"https://raw.githubusercontent.com/{repo}/{commit}/{path}")

    def download(self, url: str) -> bytes:
        return self._get(url)

    def npm(self, package: str, version: str, paths: list[str]) -> dict:
        """{"gitHead": ..., "files": {path: sha256}} of a published npm package version."""
        try:
            meta = json.loads(self._get(f"https://registry.npmjs.org/{package}/{version}"))
            tar = tarfile.open(fileobj=io.BytesIO(self._get(meta["dist"]["tarball"])), mode="r:gz")
        except (ValueError, KeyError, tarfile.TarError) as exc:
            raise Cannot(f"cannot read npm {package}@{version}: {exc}") from exc
        files = {}
        for p in paths:
            try:
                files[p] = hashlib.sha256(tar.extractfile(f"package/{p}").read()).hexdigest()  # type: ignore[union-attr]
            except (KeyError, AttributeError):
                pass
        return {"gitHead": meta.get("gitHead", ""), "files": files}

    def _api(self, path: str):
        try:
            return json.loads(self._get(f"https://api.github.com/{path}"))
        except ValueError as exc:
            raise Cannot(f"GitHub answered {path} with something that is not JSON") from exc

    def _get(self, url: str) -> bytes:
        req = urllib.request.Request(url, headers={"Accept": "application/vnd.github+json", "User-Agent": "release-set-check"})
        if (tok := os.environ.get("GITHUB_TOKEN") or os.environ.get("GH_TOKEN")) and ("github.com" in url or "githubusercontent" in url):
            req.add_header("Authorization", f"Bearer {tok}")
        try:
            with urllib.request.urlopen(req, timeout=120) as r:
                return r.read()
        except urllib.error.HTTPError as exc:
            raise Cannot(f"{url}: HTTP {exc.code}") from exc
        except (urllib.error.URLError, TimeoutError, OSError) as exc:
            raise Cannot(f"cannot read {url}: {exc}") from exc


def pairing_errs(doc: dict, pairing: dict) -> list[str]:
    """A company set against the pairing.json of its release: the set is generated from that file (release_set_cut.py), so
    any value that differs is drift."""
    try:
        ctl, core = doc["components"]["capsulectl"], doc["components"][CORE]
        names = [a["name"] for a in pairing["assets"]]
        twice = sorted({n for n in names if names.count(n) > 1})
        if twice:
            return [f"pairing.json: lists {', '.join(twice)} more than once"]
        assets = {o: {a["name"]: a["sha256"] for a in pairing["assets"] if a["origin"] == o} for o in ("company", "core")}
        pairs = [("schema", PAIRING_SCHEMA, pairing["schema"]), ("tag", ctl.get("tag"), pairing["tag"]),
                 ("commit", ctl["commit"], pairing["commit"]),
                 ("core release tag", core.get("tag"), pairing["core"]["release_tag"]),
                 ("core version", core.get("go_version"), pairing["core"]["version"]),
                 ("core repository", core.get("repo"), pairing["core"]["repository"]),
                 ("core signer", {"repository": CORE_REPO, "workflow": ".github/workflows/capsulectl-release.yml"},
                  pairing["core"]["signer"]),
                 ("company_version", ctl.get("tag", "").rsplit("/v", 1)[-1], pairing["company_version"]),
                 ("signer", {"repository": COMPANY_REPO, "workflow": ".github/workflows/release.yml"}, pairing["signer"])]
    except (KeyError, TypeError) as exc:
        return [f"pairing.json: cannot be compared with the set: missing {exc}"]
    errs = [f"pairing.json: {what} is {theirs}, the set says {ours}" for what, ours, theirs in pairs if ours != theirs]
    for name, origin, entry in (("capsulectl", "company", ctl), (CORE, "core", core)):
        ours, theirs = entry.get("assets", {}), assets[origin]
        errs += [f"pairing.json: {a} is {theirs.get(a, 'absent')}, the set's {name} says {ours.get(a, 'nothing')}"
                 for a in sorted(set(ours) | set(theirs)) if ours.get(a) != theirs.get(a)]
    return errs


def _pairing_online(components: dict, remote: Remote) -> list[str]:
    ctl = components["capsulectl"]
    if "tag" not in ctl:
        return []
    rel = remote.release(ctl["repo"], ctl["tag"])
    if rel is None or "pairing.json" not in rel["assets"]:
        return [f"capsulectl: the release {ctl['tag']} has no pairing.json"]
    try:
        pairing = json.loads(remote.download(rel["assets"]["pairing.json"]["url"]))
    except ValueError as exc:
        raise Cannot(f"the pairing.json of {ctl['tag']} is not JSON: {exc}") from exc
    return pairing_errs({"components": components}, pairing)


def host_platform() -> str:
    """This machine as an asset name ends, or "" for one no release builds."""
    arch = {"x86_64": "amd64", "amd64": "amd64", "arm64": "arm64", "aarch64": "arm64"}.get(platform.machine().lower(), "")
    return f"{platform.system().lower()}-{arch}" if arch else ""


def version_output(path: Path) -> str:
    """What the binary prints for ``--version``."""
    try:
        return subprocess.run([str(path), "--version"], capture_output=True, text=True, stdin=subprocess.DEVNULL,
                              timeout=60, check=True).stdout
    except (subprocess.CalledProcessError, subprocess.TimeoutExpired, OSError) as exc:
        raise Cannot(f"cannot run {path.name} --version: {exc}") from exc


def _engine_online(doc: dict, remote: Remote, info=None, run=version_output) -> list[str]:
    """Each binary the company release ships that links the engine links exactly ``capsule-engine.engine_version``, read
    from its build info on every platform; this machine's own binaries also print the version stated for them (the engine's
    version for capsule-engine, the release's for a launcher, which ``-trimpath`` keeps out of the build info). Unlike
    ``artifacts``, no newer build passes: these are the set's own files. Bytes that are not the set's are never run."""
    ctl = doc["components"]["capsulectl"]
    stated = doc["components"].get("capsule-engine", {}).get("engine_version")
    if stated is None or "tag" not in ctl:  # check_set says from which set it must be stated
        return []
    rel = remote.release(ctl["repo"], ctl["tag"])
    if rel is None:  # _entry_online says so
        return []
    release_version, host = ctl["tag"].rsplit("/", 1)[-1], host_platform()
    binaries = {f"{b}-{release_version}-{pl}" for b in COMPANY_BINARIES for pl in PLATFORMS}
    errs: list[str] = []
    with tempfile.TemporaryDirectory() as tmp:
        for name, digest in sorted(ctl.get("assets", {}).items()):
            # the binaries only: archives and signature files hold no engine; a missing asset is _entry_online's
            if name not in binaries or name not in rel["assets"]:
                continue
            data = remote.download(rel["assets"][name]["url"])
            if hashlib.sha256(data).hexdigest() != digest:
                errs.append(f"capsulectl: {name} downloads with another sha256 than the set's")
                continue
            path = Path(tmp) / name
            path.write_bytes(data)
            path.chmod(0o755)
            engine = name.startswith("capsule-engine-")
            must = any(name.startswith(f"{b}-{release_version}-") for b in ENGINE_BINARIES)
            linked = (info or build_info)(path).get(ENGINE_MODULE)
            if linked != stated and (linked is not None or must):
                errs.append(f"capsule-engine: {name} links engine {linked or 'not at all'}, the set states {stated}")
            if host and name.endswith(f"-{host}"):
                want = stated if engine else release_version
                words = run(path).split()
                got = words[1] if len(words) > 1 else "nothing"
                if got != want:
                    errs.append(f"capsule-engine: {name} --version says {got}, the set states {want}" if engine else
                                f"capsulectl: {name} --version says {got}, the release is {want}")
    return errs


def verify_online(doc: dict, remote: Remote) -> list[str]:
    """Every entry is read live. A tag exists and names its commit; a `release` entry is also a published, non-draft release
    whose listed assets are present with the digest GitHub computed from the asset's bytes (downloaded and hashed where GitHub
    gives none); an npm file equals the published package's, whose gitHead is the commit; a no-tag
    commit is the head of main or an ancestor of it; and the packs are what the catalog holds at the set's commit."""
    errs: list[str] = []
    for name, c in doc["components"].items():
        errs += _entry_online(name, c, remote)
    errs += _component_modules_online(doc["components"], remote)
    if is_company(doc["components"]) and CORE in doc["components"]:
        errs += _pairing_online(doc["components"], remote)
    if "capsulectl" in doc["components"]:
        errs += _engine_online(doc, remote)
    errs += _packs_online(doc["packs"], remote)
    return errs


# The components that are built from the set's Go modules, and whose own pin check lets their main run ahead of a set:
# component name -> (its go.mod at the commit the set names, the set modules that go.mod must require).
AHEAD_COMPONENTS = {"capsule-cli": ("go.mod", CLI_REQUIRES),
                    "capsulectl": ("plugin/go/go.mod", tuple(n for n in GO_MODULES if n not in OPTIONAL_MODULES))}


# The launcher modules capsulectl's release builds beside capsulectl/ (evidencebook#1293): they, not capsulectl/go.mod, link the viewer.
# A commit from before the move has neither file.
LAUNCHER_MODS = ("deal/go/go.mod", "report/go/go.mod")


def _component_modules_online(components: dict, remote: Remote, lister=None) -> list[str]:
    """So a set is held to this when it is cut: the go.mod at the commit it names for each such component requires every
    set module it builds with at the set's version."""
    errs: list[str] = []
    for builder, (path, required) in AHEAD_COMPONENTS.items():
        if builder not in components:  # a company release has no capsule-cli (check_set holds which sets may lack it)
            continue
        b = components[builder]
        if CORE in components:
            # The set that carries the core holds capsulectl's go.mod to it, and the builders no longer link capsule-emit/go
            # (they moved to capsule-evidence/go), so that module is compared only where a go.mod still names it.
            required = tuple(n for n in required if n != "capsule-emit-go") + ((CORE,) if builder == "capsulectl" else ())
        if builder == "capsulectl":
            # A set cut before the launcher module moved to plugin/go names a commit that has it in capsulectl/ (evidencebook#1294).
            try:
                remote.file(b["repo"], b["commit"], path)
            except Cannot as exc:
                if "HTTP 404" not in str(exc):
                    raise
                path = "capsulectl/go.mod"
        manifests = [(path, required)]
        if builder == "capsulectl":
            # The viewer is linked by the deal and report launchers, not by capsulectl's own module, once both exist (evidencebook#1293):
            # then a capsulectl go.mod that still names it must match the set but is not required to, and the launcher modules are
            # required to. A commit from before the move has neither launcher module and keeps the viewer in capsulectl's; one with
            # only one of them is not a layout this check knows.
            found = []
            for extra in LAUNCHER_MODS:
                try:
                    remote.file(b["repo"], b["commit"], extra)
                    found.append(extra)
                except Cannot as exc:
                    if "HTTP 404" not in str(exc):
                        raise
            if found and len(found) != len(LAUNCHER_MODS):
                errs.append(f"{builder} {b['commit'][:12]} has {', '.join(found)} but not {', '.join(m for m in LAUNCHER_MODS if m not in found)}")
            elif found:
                manifests = [(path, tuple(n for n in required if n != "capsule-viewer-go"))] + [(m, ("capsule-viewer-go",)) for m in found]
        for mpath, mreq in manifests:
            text = remote.file(b["repo"], b["commit"], mpath).decode("utf-8", "replace")
            for name, c in components.items():
                if name == builder or "go_module" not in c:
                    continue
                got = gomod_version(text, c["go_module"])
                if got is None:
                    # A renamed module's new path has its own history (RENAMED_HOME): not the set's version, a commit on main.
                    moved = RENAMED_MODULES.get(c["go_module"])
                    new = gomod_version(text, moved) if moved else None
                    if new is not None:
                        why = ahead_error({"components": components}, {"component": builder, "module": moved}, new,
                                          c.get("go_version") or "", remote, lister or go_origin)
                        if why:
                            errs.append(f"{name}: {builder} {b['commit'][:12]} requires {moved}, which {why}")
                        continue
                if got is None and name not in mreq:
                    continue
                if got != c.get("go_version"):
                    where = builder if mpath == path else f"{builder} ({mpath})"
                    errs.append(f"{name}: {where} {b['commit'][:12]} requires {c['go_module']} {got or 'not at all'}, the set says {c.get('go_version')}")
    return errs


def _entry_online(name: str, c: dict, remote: Remote) -> list[str]:
    repo = c["repo"]
    if "tag" not in c:
        return [] if remote.on_branch(repo, c["commit"], c["branch"]) else [f"{name}: {c['commit']} is not on {repo} {c['branch']}"]
    got = remote.tag_commit(repo, c["tag"])
    if got is None:
        return [f"{name}: {repo} has no tag {c['tag']}"]
    if got != c["commit"]:
        return [f"{name}: {repo} tag {c['tag']} names {got}, the set says {c['commit']}"]
    errs: list[str] = []
    if c.get("release"):
        rel = remote.release(repo, c["tag"])
        if rel is None or rel["draft"]:
            return [f"{name}: {repo} tag {c['tag']} has no published release"]
        missing = [a for a in c.get("assets", {}) if a not in rel["assets"]]
        if missing:
            return [f"{name}: the release {c['tag']} lacks assets {', '.join(sorted(missing))}"]
        for a, want in c.get("assets", {}).items():
            # GitHub's own digest of the asset's bytes; where it gives none, the bytes are downloaded and hashed (a
            # SHA256SUMS the release also carries could have been left unchanged when an asset was replaced).
            have = rel["assets"][a]["digest"] or hashlib.sha256(remote.download(rel["assets"][a]["url"])).hexdigest()
            if have != want:
                errs.append(f"{name}: {a} is {have} in the release, the set says {want}")
    if "npm" in c:
        n = c["npm"]
        got_npm = remote.npm(n["package"], n["version"], list(n["files"]))
        if got_npm["gitHead"] != c["commit"]:
            errs.append(f"{name}: npm {n['package']}@{n['version']} was published from {got_npm['gitHead'] or 'no recorded commit'}, the set says {c['commit']}")
        for p, want in n["files"].items():
            if got_npm["files"].get(p) != want:
                errs.append(f"{name}: npm {p} is {got_npm['files'].get(p) or 'absent'}, the set says {want}")
    return errs


def _packs_online(p: dict, remote: Remote) -> list[str]:
    errs = _entry_online("packs", {"repo": p["repo"], "branch": p["branch"], "commit": p["commit"]}, remote)
    if errs:
        return errs
    raw = remote.file(p["repo"], p["commit"], p["catalog"])
    if hashlib.sha256(raw).hexdigest() != p["catalog_sha256"]:
        errs.append(f"packs: {p['catalog']} at {p['commit'][:12]} has another sha256 than the set's catalog_sha256")
    try:
        catalog = {x["id"]: x["definition_digest"] for x in json.loads(raw)["packs"]}
    except (ValueError, KeyError, TypeError) as exc:
        raise Cannot(f"{p['catalog']} at {p['commit'][:12]} is not a pack catalog: {exc}") from exc
    for pid in sorted(set(catalog) | set(p["packs"])):
        if catalog.get(pid) != p["packs"].get(pid):
            errs.append(f"packs: {pid} is {catalog.get(pid) or 'absent'} in the catalog, the set says {p['packs'].get(pid) or 'nothing'}")
    return errs


# ---- resolution: read once, then every later step reads the result --------------------------------------------------------
def resolve_release(remote: Remote, repo: str) -> dict:
    """The numerically greatest published release set. Its manifest is read from the release, must say the number its tag
    says, and is returned with the tag's commit and the manifest's sha256, so what a consumer later installs cannot be a
    different set from the one resolved here."""
    rels = [r for r in remote.releases(repo, "release-set/v") if not r.get("draft")]
    nums = sorted((int(m.group(1)), r) for r in rels if (m := re.fullmatch(r"release-set/v(\d+)", r["tag_name"])))
    if not nums:
        raise Cannot(f"{repo} has no published release-set/vN release")
    n, rel = nums[-1]
    commit = remote.tag_commit(repo, f"release-set/v{n}")
    if commit is None:
        raise Cannot(f"{repo} release release-set/v{n} has no tag")
    asset = next((a for a in rel.get("assets", []) if a["name"] == "release-set.json"), None)
    if asset is None:
        raise Cannot(f"the release release-set/v{n} carries no release-set.json")
    raw = remote.download(asset["browser_download_url"])
    try:
        doc = json.loads(raw)
    except ValueError as exc:
        raise Cannot(f"release-set/v{n}'s release-set.json is not JSON: {exc}") from exc
    if not isinstance(doc, dict) or doc.get("release_set") != n:
        raise Cannot(f"release-set/v{n} carries a manifest that says release set {doc.get('release_set') if isinstance(doc, dict) else doc!r}")
    if errs := check_set(doc, committed=True):
        raise Cannot(f"release-set/v{n} carries an invalid manifest: {errs[0]}")
    doc["resolved"] = {"from": f"release-set/v{n}", "repo": repo, "commit": commit, "manifest_sha256": manifest_digest(doc)}
    return doc


def resolve_main(remote: Remote, doc: dict) -> dict:
    """The same components at the head of main, each repository read once (two components of one repository get one commit).
    The result has the manifest's shape: tags, releases, assets and npm files go (no tag is the commit's), go_module stays and
    its version is then any pseudo-version of the commit, and the packs are the catalog at the commit it now names."""
    out = json.loads(json.dumps(doc))
    heads: dict[str, str] = {}

    def head(repo: str, who: str) -> str:
        if repo not in heads:
            try:
                heads[repo] = remote.branch_head(repo, "main")
            except Cannot as exc:
                raise Cannot(f"resolving {who}: {exc}") from exc
        return heads[repo]

    for name, c in out["components"].items():
        for k in ("tag", "assets", "release", "npm", "go_version", "engine_version"):
            c.pop(k, None)
        c["branch"], c["commit"] = "main", head(c["repo"], name)
    p = out["packs"]
    p["commit"], p["branch"] = head(p["repo"], "packs"), "main"
    raw = remote.file(p["repo"], p["commit"], p["catalog"])
    try:
        p["packs"] = {x["id"]: x["definition_digest"] for x in json.loads(raw)["packs"]}
    except (ValueError, KeyError, TypeError) as exc:
        raise Cannot(f"{p['catalog']} at {p['commit'][:12]} is not a pack catalog: {exc}") from exc
    p["catalog_sha256"] = hashlib.sha256(raw).hexdigest()
    out["resolved"] = {"from": "main", "commits": heads}
    out["resolved"]["manifest_sha256"] = manifest_digest(out)
    return out


# ---- pins: what a product's own files say, against the set ----------------------------------------------------------------
def want_value(doc: dict, pin: dict, got: str) -> str:
    """What the product's value must be. A set resolved from main has no tags: a Go pin then matches any pseudo-version of the
    commit (that is what the module system makes of it) and any other pin is the commit itself."""
    c = doc["components"][pin["component"]]
    field = pin.get("field", "go_version" if "go_module" in c else "tag")
    if field in c:
        return c[field]
    if field == "go_version" and is_pseudo(got, c["commit"]):
        return got
    if field in ("go_version", "tag"):
        return c["commit"] if field == "tag" else f"a pseudo-version of {c['commit'][:12]}"
    raise Cannot(f"the set's {pin['component']} has no {field}")


def read_text(path: Path) -> str:
    try:
        return path.read_text()
    except (OSError, UnicodeDecodeError) as exc:
        raise Cannot(f"cannot read {path}: {exc}") from exc


def _go_token(tok: str) -> str:
    """A go.mod path or version token, decoding the quoted form Go accepts (``"a\\x2db"`` is ``a-b``)."""
    if len(tok) >= 2 and tok[0] == tok[-1] == '"':
        try:
            return bytes(tok[1:-1], "latin-1").decode("unicode_escape")
        except UnicodeDecodeError:
            return tok
    return tok


def gomod_version(text: str, module: str) -> str | None:
    """The version a go.mod requires of a module, None when it requires none; a replaced module has no version."""
    got, block = None, None
    for raw in text.splitlines():
        line = re.sub(r"\s*//.*$", "", raw).strip()
        if not line:
            continue
        if line == ")":
            block = None
            continue
        m = re.match(r"^(module|go|toolchain|require|replace|exclude|retract)\s*(\(?)\s*(.*)$", line)
        if m and m.group(2):
            block = m.group(1)
            continue
        verb, rest = (m.group(1), m.group(3)) if m else (block, line)
        if verb not in ("require", "replace"):
            continue  # `exclude` and `retract` name versions that are not the pin
        t = re.match(r'^("(?:[^"\\]|\\.)*"|[^\s=]+)(?:\s+(\S+))?', rest)
        if not t or _go_token(t.group(1)) != module:
            continue
        if verb == "replace":
            return "(replaced by a replace directive)"
        if t.group(2):
            version = _go_token(t.group(2))
            if got not in (None, version):
                return "(required at two versions)"
            got = version
    return got


def read_pin(root: Path, pin: dict) -> str:
    path = root / pin["file"]
    text = read_text(path)
    if pin["kind"] == "gomod":
        got = gomod_version(text, pin["module"])
        if got is None:
            raise Cannot(f"{path} requires no {pin['module']}")
        return got
    m = re.search(pin["pattern"], text, re.M)
    if not m:
        raise Cannot(f"{path} has nothing matching {pin['pattern']}")
    return m.group(1)


def check_component(doc: dict, cfg: dict) -> str | None:
    """The component this product is (capsule-cli, or capsulectl for the repository that builds it), or None for a product
    that only consumes the set. A component is built from the set's modules before any set can carry a newer one, so its
    go.mod pins may be newer than the set; the pin file may then only hold each go.mod module against that module's own
    entry, and only against a published manifest."""
    name = cfg.get("component")
    if name is None:
        return None
    if name not in AHEAD_COMPONENTS:  # only these are held to the set again when a set is cut
        raise Cannot(f"the pin file's component {name!r}: only {' and '.join(AHEAD_COMPONENTS)} may run ahead of the set")
    if "resolved" in doc:
        raise Cannot("a component compares with a published set, not a resolved one")
    for pin in cfg["pins"]:
        if pin["kind"] != "gomod" or (pin.get("optional") and pin["component"] not in doc["components"]):
            continue
        entry = doc["components"].get(pin["component"], {})
        if "field" in pin or pin["module"] not in module_names(entry.get("go_module", "")):
            raise Cannot(f"{pin['component']}: a component's go.mod pin names that entry's go_module and no field")
    return name


def ahead_error(doc: dict, pin: dict, got: str, want: str, remote: Remote, lister) -> str | None:
    """Why a component's go.mod version that differs from the set is drift, or None when it is a newer commit on the
    module's main or a newer release the module's repository has tagged, on main or beside it (a patch release)."""
    module = pin["module"]
    repo = RENAMED_HOME.get(module)
    if repo is None:
        have, base = semver_key(got), semver_key(want)
        if have is None or base is None:
            return f"is {got}, and the set's is {want}: not both versions"
        if have <= base:
            return f"is {got}, older than the set's {want}"
        repo = doc["components"][pin["component"]]["repo"]
    try:
        url, commit = lister(module, got)
    except Drift as exc:
        return f"is {got}, which Go refuses: {exc}"
    if url != f"https://github.com/{repo}":
        return f"is {got}, which comes from {url}, not {repo}"
    if remote.on_branch(repo, commit, "main"):
        return None
    if module in RENAMED_HOME or not is_release(got):
        return f"is {got}, whose commit {commit[:12]} is not on {repo} main"
    tag = f"{module.removeprefix(f'github.com/{repo}').strip('/')}/{got}".lstrip("/")
    tagged = remote.tag_commit(repo, tag)
    if tagged != commit:
        return (f"is {got}, whose commit {commit[:12]} is not on {repo} main and is not its tag {tag}"
                f" ({tagged[:12] if tagged else 'no such tag'})")
    return None


def check_set_pin(doc: dict, cfg: dict, root: Path, set_sha256: str) -> list[str]:
    """The product's one set pin names this set and its digest."""
    sp = cfg.get("set_pin") or {}
    if not sp.get("digest_pattern"):
        raise Cannot("the pin file names no set_pin with its digest_pattern, so it would compare nothing")
    errs: list[str] = []
    got = read_pin(root, {"kind": "regex", "file": sp["file"], "pattern": sp["pattern"]})
    if got != str(doc["release_set"]):
        errs.append(f"{sp['file']} pins release set {got}, the set is {doc['release_set']}")
    dgot = read_pin(root, {"kind": "regex", "file": sp["file"], "pattern": sp["digest_pattern"]})
    if dgot != set_sha256:
        errs.append(f"{sp['file']} pins manifest digest {dgot}, the set's digest is {set_sha256}")
    return errs


def check_pins(doc: dict, cfg: dict, root: Path, set_sha256: str = "", remote: Remote | None = None, lister=go_origin) -> list[str]:
    """Each declared pin equals the set's entry (a moving reference is named as such); the one set pin names this set and its
    digest; a component's own go.mod pins may also be newer (check_component); every file matching the install globs
    that names a component is either read by a pin or ignored with a reason, and no install file may carry a moving
    reference whatever else it pins, an ignored one included; vendored copies of a component fail. A file that cannot
    be read is exit 2."""
    errs: list[str] = []
    if not cfg.get("set_pin") or not cfg.get("pins") or not cfg["set_pin"].get("digest_pattern"):
        raise Cannot("the pin file names no set_pin (with its digest_pattern) or no pins, so it would compare nothing")
    component = check_component(doc, cfg)
    errs += check_set_pin(doc, cfg, root, set_sha256)
    sp = cfg["set_pin"]
    covered = {p["file"] for p in cfg["pins"]}
    for pin in cfg["pins"]:
        if pin.get("optional") and pin["component"] not in doc["components"]:
            continue  # a component the pinned set does not carry yet (the set that adds it is cut after the release that needs it)
        got = read_pin(root, pin)
        want = want_value(doc, pin, got)
        # A component's go.mod pin that is no version fails even when the set carries the same string.
        # A renamed module's new path has its own history: the set's version is the old path's, so equal text proves nothing.
        if got != want or (pin["kind"] == "gomod" and pin.get("module") in RENAMED_HOME) or (component and pin["kind"] == "gomod" and semver_key(got) is None):
            if component and pin["kind"] == "gomod":
                why = ahead_error(doc, pin, got, want, remote or Remote(), lister)
                if why:
                    errs.append(f"{pin['file']}: {pin['component']} {why}")
                continue
            kind = " (a moving reference)" if FLOATING.match(got) else ""
            errs.append(f"{pin['file']}: {pin['component']} is {got}{kind}, the set carries {want}")
    ignored = {i["path"] for i in cfg.get("ignore", []) if i.get("reason")}
    errs += [f"ignore {i.get('path')}: an ignore needs its reason" for i in cfg.get("ignore", []) if not i.get("reason")]
    moving = [re.compile(p) for p in MOVING_PATTERNS + cfg.get("moving_patterns", [])]
    comp_moving = [re.compile(p) for p in COMPONENT_MOVING]
    file_moving = [re.compile(p) for p in FILE_MOVING]
    names = cfg.get("component_names", [])
    for rel in sorted(_files(root, cfg.get("install_globs", []))):
        text = read_text(root / rel)
        file_ours = any(n in text for n in names)
        for lineno, line in enumerate(text.splitlines(), 1):
            ours = any(n in line for n in names)
            if not line.lstrip().startswith(("#", "//")) and (any(rx.search(line) for rx in moving) or (ours and any(rx.search(line) for rx in comp_moving)) or (file_ours and any(rx.search(line) for rx in file_moving))):
                errs.append(f"{rel}:{lineno}: a moving reference in an install file ({line.strip()[:80]})")
        if rel not in covered and rel not in ignored and any(n in text for n in cfg.get("component_names", [])):
            errs.append(f"{rel}: installs or names one of our components, but no pin reads it and it is not ignored with a reason")
    errs += check_vendored(doc, cfg.get("vendored", {}), root)
    return errs


def _files(root: Path, globs: list[str]) -> set[str]:
    out = set()
    for dirpath, dirs, files in os.walk(root):
        dirs[:] = [d for d in dirs if d not in (".git", "node_modules", ".venv")]
        for f in files:
            rel = os.path.relpath(os.path.join(dirpath, f), root)
            if any(fnmatch.fnmatch(rel, g) for g in globs):
                out.add(rel)
    return out


def shipped_digests(doc: dict) -> set[str]:
    """The sha256 of every file the set itself ships: release assets and npm files."""
    out = set()
    for c in doc["components"].values():
        out |= set(c.get("assets", {}).values())
        out |= set(c.get("npm", {}).get("files", {}).values())
    return out


def check_vendored(doc: dict, cfg: dict, root: Path) -> list[str]:
    """A vendored copy of a component is a file whose path matches a name glob, whose digest is one of the files the set ships
    (renamed or not), or, for scripts and styles, whose text carries every package marker. An allowed copy (a spec or fixture
    copy held to a source commit) is bound to its content: it must have the digest listed. A copy that is renamed, edited and
    carries no marker is not found."""
    errs: list[str] = []
    allowed = {a["path"]: a for a in cfg.get("allowed_copies", []) if re.fullmatch(r"[0-9a-f]{40}", a.get("source_commit", "")) and a.get("path") and a.get("sha256")}
    digests = shipped_digests(doc) | set(cfg.get("component_file_digests", []))
    markers = cfg.get("markers", [])
    for rel in sorted(_files(root, ["*"])):
        p = root / rel
        if rel in allowed:
            if hashlib.sha256(p.read_bytes()).hexdigest() != allowed[rel]["sha256"]:
                errs.append(f"{rel}: an allowed copy of source {allowed[rel]['source_commit'][:12]}, but its content differs from the listed digest")
            continue
        if any(fnmatch.fnmatch(rel, g) for g in cfg.get("name_globs", [])):
            errs.append(f"{rel}: a vendored copy of one of our components (R19: no vendored copies)")
        elif p.stat().st_size <= MAX_DIGEST_BYTES and hashlib.sha256(p.read_bytes()).hexdigest() in digests:
            errs.append(f"{rel}: has the digest of a file the set ships, so it is a copy of that component")
        elif markers and p.suffix in (".js", ".css", ".mjs") and all(m in p.read_text(errors="replace") for m in markers):
            errs.append(f"{rel}: carries {', '.join(markers)}, so it is a vendored copy of a component")
    return errs


# ---- artifacts: what is installed, against the set ------------------------------------------------------------------------
def build_info(path: Path) -> dict[str, str]:
    """module -> version of a Go binary, from ``go version -m``."""
    try:
        out = subprocess.run(["go", "version", "-m", str(path)], capture_output=True, text=True, stdin=subprocess.DEVNULL,
                             timeout=120, check=True).stdout
    except (subprocess.CalledProcessError, subprocess.TimeoutExpired, OSError) as exc:
        raise Cannot(f"cannot read the build info of {path}: {exc}") from exc
    return parse_build_info(out)


def parse_build_info(text: str) -> dict[str, str]:
    """A module replaced in the build (a ``=>`` line) reads as replaced: its declared version is not what was linked. The main
    module of a checkout is ``(devel)`` and names no version."""
    mods: dict[str, str] = {}
    last = ""
    for line in text.splitlines():
        parts = line.split("\t")
        if len(parts) >= 4 and parts[1] in ("dep", "mod") and parts[3] != "(devel)":
            last = parts[2]
            mods[last] = parts[3]
        elif len(parts) >= 3 and parts[1] == "=>" and last:
            mods[last] = "(replaced)"
    return mods


def check_artifacts(doc: dict, files: list[Path], info=build_info, component: str | None = None,
                    remote: Remote | None = None, lister=go_origin) -> list[str]:
    """A file named as an asset or npm file of the set must have its sha256. A Go binary must link at least one module the set
    names, and every one it links must be the set's version (a tag entry's go_version; a resolved main entry's any
    pseudo-version of its commit); a binary that links none of them, or has one replaced, fails rather than passing silently.
    A file that is neither a listed asset nor a Go binary cannot be compared (exit 2). For a component (see
    check_component) a linked module may also be newer than the set, as its go.mod pin may; listed assets still need
    their sha256."""
    errs: list[str] = []
    if not files:
        raise Cannot("no file to compare")
    assets: dict[str, tuple[str, str]] = {}
    for n, c in doc["components"].items():
        for a, d in _listed_files(c):
            assets[a] = (n, d)
    mods = {m: (n, c) for n, c in doc["components"].items() if "go_module" in c for m in module_names(c["go_module"])}
    ahead: dict[tuple[str, str], str | None] = {}  # (module, version) -> ahead_error's answer, read once for all files
    for f in files:
        if f.name in assets:
            got = hashlib.sha256(f.read_bytes()).hexdigest()
            if got != assets[f.name][1]:
                errs.append(f"{f.name}: sha256 {got}, the set's {assets[f.name][0]} lists {assets[f.name][1]}")
        try:
            have = info(f)
        except Cannot:
            if f.name in assets:
                continue  # a listed file that is not a Go binary (an archive, a script) was compared by digest
            raise
        linked = [m for m in mods if m in have]
        if not linked:
            errs.append(f"{f.name}: links none of the modules the set names, so nothing was compared")
        for module in linked:
            n, c = mods[module]
            stated = c.get("engine_version")
            if module == ENGINE_MODULE and stated:
                got = have[module]
                if got == stated:
                    continue
                now = semver_key(got)
                why = f"links {module} {got}, the set states that its {n} holds engine {stated}"
                if component and now is not None and now > semver_key(stated):  # a build newer than the pinned set
                    why = ahead_error(doc, {"component": n, "module": module}, got, stated, remote or Remote(), lister)
                if why:
                    errs.append(f"{f.name}: {why}")
                continue
            want = c.get("go_version")
            ok = have[module] == want if want else is_pseudo(have[module], c["commit"])
            if module in RENAMED_HOME:
                ok = False  # the new path has its own history: the set's version is the old path's
            if not ok and component:
                key = (module, have[module])
                if key not in ahead:
                    ahead[key] = ahead_error(doc, {"component": n, "module": module}, have[module], want or "", remote or Remote(), lister)
                if ahead[key]:
                    errs.append(f"{f.name}: {n} {ahead[key]}")
            elif not ok:
                errs.append(f"{f.name}: links {module} {have[module]}, the set's {n} carries {want or 'a pseudo-version of ' + c['commit'][:12]}")
    return errs


def check_pack(doc: dict, compiled: Path) -> list[str]:
    """A compiled pack, as the compiler prints it (``pack_id`` and ``definition_digest``), against the set's packs."""
    try:
        data = json.loads(compiled.read_text())
    except (OSError, ValueError) as exc:
        raise Cannot(f"cannot read {compiled}: {exc}") from exc
    pid, digest = (data.get("pack_id") or data.get("id")), data.get("definition_digest")
    if not pid or not digest:
        raise Cannot(f"{compiled} names no pack_id or definition_digest")
    want = doc["packs"]["packs"].get(pid)
    if want is None:
        return [f"{pid}: the set carries no such pack"]
    return [] if want == digest else [f"{pid}: definition digest {digest}, the set carries {want}"]


# ---- the command line --------------------------------------------------------------------------------------------------------
def report(errs: list[str], ok: str) -> int:
    if errs:
        for e in errs:
            print(f"drift: {e}", file=sys.stderr)
        return 1
    print(ok)
    return 0


def main(argv: list[str] | None = None, remote: Remote | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    m = sub.add_parser("manifest")
    m.add_argument("file", nargs="?", default=str(MANIFEST))
    m.add_argument("--online", action="store_true")
    r = sub.add_parser("resolve")
    g = r.add_mutually_exclusive_group(required=True)
    g.add_argument("--release", action="store_true")
    g.add_argument("--main", action="store_true")
    r.add_argument("--repo", default="action-state-group/evidencebook")
    r.add_argument("args", nargs="+")
    p = sub.add_parser("pins")
    p.add_argument("set")
    p.add_argument("pins")
    p.add_argument("--root", default=".")
    a = sub.add_parser("artifacts")
    a.add_argument("set")
    a.add_argument("files", nargs="+")
    a.add_argument("--pins", help="the product's pin file: checks its set pin, and for a component accepts newer modules")
    a.add_argument("--root", default=".")
    k = sub.add_parser("pack")
    k.add_argument("set")
    k.add_argument("compiled")
    ns = ap.parse_args(argv)
    remote = remote or Remote()
    try:
        if ns.cmd == "manifest":
            doc = load_set(Path(ns.file))
            errs = check_set(doc, committed=True)
            if not errs and ns.online:
                errs = verify_online(doc, remote)
            what = "every entry verified live" if ns.online else "valid (offline)"
            return report(errs, f"release set {doc['release_set'] if not errs else '?'}: {what}")
        if ns.cmd == "resolve":
            if ns.release:
                doc, out = resolve_release(remote, ns.repo), Path(ns.args[0])
            else:
                if len(ns.args) != 2:
                    raise Cannot("resolve --main wants SET and OUT")
                src = load_set(Path(ns.args[0]))
                if errs := check_set(src):
                    return report(errs, "")
                doc, out = resolve_main(remote, src), Path(ns.args[1])
            out.write_text(json.dumps(doc, indent=2, sort_keys=True) + "\n")
            print(f"resolved {doc['resolved']['from']} -> {out}")
            return 0
        doc = load_set(Path(ns.set))
        if errs := check_set(doc):
            return report(errs, "")
        digest = manifest_digest(doc)
        rec = doc.get("resolved", {}).get("manifest_sha256")
        if "resolved" in doc and not rec:
            return report(["a resolved set without the digest its resolution recorded cannot be trusted"], "")
        if rec and rec != digest:
            return report([f"the resolved set was edited after it was resolved: it digests to {digest}, resolution recorded {rec}"], "")
        cfg = {}
        if ns.cmd in ("pins", "artifacts") and ns.pins:
            try:
                cfg = json.loads(Path(ns.pins).read_text())
            except (OSError, ValueError) as exc:
                raise Cannot(f"cannot read the pin file {ns.pins}: {exc}") from exc
        if ns.cmd == "pins":
            ok = "no pin is behind or off" if cfg.get("component") else "every pin equals"
            return report(check_pins(doc, cfg, Path(ns.root), digest, remote), f"{ok} release set {doc['release_set']}")
        if ns.cmd == "artifacts":
            errs, component = [], None
            if ns.pins:
                component = check_component(doc, cfg)
                errs = check_set_pin(doc, cfg, Path(ns.root), digest)
                if errs:  # another set than the pinned one: nothing built is compared with it
                    return report(errs, "")
            errs += check_artifacts(doc, [Path(f) for f in ns.files], component=component, remote=remote)
            ok = "no artifact is behind or off" if component else "every artifact equals"
            return report(errs, f"{ok} release set {doc['release_set']}")
        return report(check_pack(doc, Path(ns.compiled)), f"the pack equals release set {doc['release_set']}")
    except Cannot as exc:
        print(f"cannot compare: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
