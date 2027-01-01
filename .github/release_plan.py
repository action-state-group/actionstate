#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""The plan of one company release (docs/design/one-release.md 2.3 and 2.4).

It reads ``.github/company-packages.json`` and decides, from the tree and from each
registry, whether a release at version V may proceed and what each package needs:

``plan --candidate``
    Print the next V and fail if a company manifest is already at or above it.
``plan --version V`` (dry run on a prepared branch) and ``--release`` (on the tag)
    Check every company manifest equals V, V differs from the core's version, no
    ``replace``, sibling pins, the core and capsule-cli pins are published releases,
    ``unpublished`` and ``deprecate`` entries are unchanged, and every manifest in the
    tree is listed. ``--release`` also requires the commit on main.
``plan --rehearsal NAMES --rc N``
    The same over the named packages only, at the pre-release form of V.
``plan --state`` / ``plan --verify --artifacts DIR``
    Pass 1 reads each package's registry state; pass 2 compares the registry with the
    artifacts phase 1 rebuilt. A version that exists but cannot be compared is
    ``unverified`` and refused, never skipped.

States (2.4): absent -> publish; same -> skip; draft -> finish; partial -> upload the
missing files; other, unverified -> refuse. It writes nothing to a registry or to git.
"""
from __future__ import annotations

import argparse
import base64
import dataclasses
import datetime
import hashlib
import io
import json
import os
import re
import subprocess
import sys
import tarfile
import tempfile
import urllib.error
import urllib.parse
import urllib.request
from collections.abc import Callable
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import changelog_fragments
try:
    import release
except ModuleNotFoundError as err:  # release.py needs tomllib (3.11) or the tomli package (actionstate#3315)
    if err.name != "tomli":
        raise
    sys.exit(f"release_plan.py needs Python 3.11 or later, or the tomli package; this is Python {sys.version.split()[0]}")
import release_set_cut

PACKAGES = Path(".github/company-packages.json")
UNRELEASED_PINS = Path(".github/python-interop-3.txt")  # the commits CI installs until the packages with evidence-interop/3 are released
# The manifests whose Python verifiers cannot read a log in the mmr-profile-01 leaf format before those releases.
UNRELEASED_PINS_MANIFESTS = ("python/pyproject.toml", "deal/python/pyproject.toml", "engine/python/pyproject.toml", "report/viewer/pyproject.toml")
ORG = "github.com/action-state-group"
REPOSITORY = "action-state-group/actionstate"  # the repository whose workflows publish and sign (owner/name)
OUR_REPOS = (f"{ORG}/actionstate/", f"{ORG}/evidencebook/")
CORE_MODULE = f"{ORG}/capsule-evidence/capsulectl"
CLI_MODULE = f"{ORG}/capsule-cli"
SEMVER = re.compile(r"v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?")
# vX.Y.Z-<ts>-<sha>, vX.Y.Z-pre.0.<ts>-<sha> and vX.Y.Z-0.<ts>-<sha> (go.dev/ref/mod#pseudo-versions)
PSEUDO = re.compile(r"v[0-9]+\.[0-9]+\.[0-9]+-(?:[0-9A-Za-z.]+\.)?([0-9]{14})-([0-9a-f]{12})")
# Where each file kind keeps its manifests; anything else is not a package manifest.
MANIFEST_NAMES = ("go.mod", "pyproject.toml", "package.json", "Cargo.toml")
SKIP_PARTS = ("testdata", "node_modules")

ABSENT, SAME, OTHER, PARTIAL, UNVERIFIED, DRAFT = "absent", "same", "other", "partial", "unverified", "draft"
ACTION = {ABSENT: "publish", SAME: "skip", DRAFT: "finish", PARTIAL: "upload-missing", OTHER: "refuse", UNVERIFIED: "refuse"}


class PlanError(Exception):
    """A refusal: the release must not proceed."""


@dataclasses.dataclass(frozen=True)
class State:
    package: str
    state: str
    detail: str = ""

    @property
    def action(self) -> str:
        return ACTION[self.state]


@dataclasses.dataclass
class Registries:
    """Base URLs of the registries, so a test points them at local servers."""
    crates: str = "https://crates.io"
    pypi: str = "https://pypi.org"
    npm: str = "https://registry.npmjs.org"
    github: str = "https://api.github.com"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None  # a 3xx surfaces as an HTTP error: a credential never follows a redirect


OPENER = urllib.request.build_opener(NoRedirect)


def fetch(url: str, follow: bool = False) -> bytes | None:
    """The body at ``url``, or None for a 404; any other failure raises, so an outage never reads as absent."""
    headers = {"User-Agent": "release-plan", "Accept": "application/json"}
    token = os.environ.get("GITHUB_TOKEN") or os.environ.get("GH_TOKEN")
    parsed = urllib.parse.urlsplit(url)
    if token and parsed.scheme == "https" and parsed.hostname == "api.github.com":
        headers["Authorization"] = f"Bearer {token}"  # only to GitHub's API, and a redirect is never followed
    request = urllib.request.Request(url, headers=headers)
    try:
        # A credential never follows a redirect; only a credential-free request may (crates.io downloads redirect to a CDN).
        opener = urllib.request.build_opener() if follow and "Authorization" not in headers else OPENER
        with opener.open(request, timeout=30) as response:
            return response.read()
    except urllib.error.HTTPError as exc:
        if exc.code == 404:
            return None
        raise PlanError(f"{url}: HTTP {exc.code}") from exc
    except (urllib.error.URLError, TimeoutError) as exc:
        raise PlanError(f"{url}: {exc}") from exc


def fetch_json(url: str) -> dict | list | None:
    """The JSON object or list at ``url``; None only for a 404, so a 200 holding `null` or text is an error."""
    body = fetch(url)
    if body is None:
        return None
    try:
        data = json.loads(body)
    except ValueError as exc:
        raise PlanError(f"{url}: not JSON") from exc
    if not isinstance(data, dict | list):
        raise PlanError(f"{url}: not a JSON object or list")
    return data


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


# ---------------------------------------------------------------- packages

def load_packages(repo: Path) -> dict:
    return json.loads((repo / PACKAGES).read_text())


def entries(packages: dict) -> dict:
    return {name: e for name, e in packages.items() if name != "ignore" and not name.startswith("_")}


def company(packages: dict) -> dict:
    return {n: e for n, e in entries(packages).items() if e.get("company")}


def entry_dir(repo: Path, entry: dict) -> Path:
    """A Go module's directory: its post-rename path, or the one it has until its rename PR lands."""
    found = [repo / entry[key] for key in ("path", "was") if key in entry and (repo / entry[key] / "go.mod").exists()]
    if len(found) > 1:
        raise PlanError(f"go.mod at both {entry['path']!r} and {entry['was']!r}: the module is half renamed")
    if not found:
        raise PlanError(f"no go.mod at {entry.get('path')!r} or {entry.get('was')!r}")
    return found[0]


def manifest_version(repo: Path, entry: dict) -> str:
    path = repo / entry["manifest"]
    try:
        return release.read_version(entry["kind"], path.read_text())
    except KeyError:
        return "unversioned"  # a private workspace manifest with no version of its own


def parse_version(version: str) -> tuple[int, int, int]:
    m = re.match(r"(\d+)\.(\d+)\.(\d+)", version)
    if m is None:
        raise PlanError(f"{version!r} is not a release version")
    return int(m[1]), int(m[2]), int(m[3])


def expected_version(kind: str, version: str, rc: int | None) -> str:
    """V in a registry's own pre-release form for a rehearsal (PEP 440 rc1, npm -rc.1)."""
    if rc is None:
        return version
    return {"python": f"{version}rc{rc}", "npm": f"{version}-rc.{rc}", "cargo": f"{version}-rc.{rc}"}.get(kind, version)


# ---------------------------------------------------------------- go.mod

def go_requires(gomod: str) -> list[tuple[str, str]]:
    """Module and version of every require line, single-line and block form."""
    found, in_block = [], False
    for raw in gomod.splitlines():
        line = raw.split("//")[0].strip()
        if re.match(r"require\s*\($", line):
            in_block = True
        elif in_block and line == ")":
            in_block = False
        elif in_block and line:
            parts = line.split()
            found.append((parts[0], parts[1]))
        elif re.match(r"require\s+\S", line) and "(" not in line:
            parts = line.split()
            found.append((parts[1], parts[2]))
    return found


def has_replace(gomod: str) -> bool:
    return any(line.split("//")[0].strip().startswith("replace") for line in gomod.splitlines())


def core_version(repo: Path, packages: dict) -> str | None:
    """The capsulectl core the company plugin module requires; None when no entry carries a core pin."""
    pinned = [e for e in company(packages).values() if e.get("core_pin")]
    for entry in pinned:
        for module, version in go_requires((entry_dir(repo, entry) / "go.mod").read_text()):
            if module == CORE_MODULE:
                return version.removeprefix("v")
    if pinned:
        raise PlanError("the plugin module no longer requires the capsulectl core")
    return None


# ---------------------------------------------------------------- tree checks (2.3 phase 0)

def candidate_version(repo: Path, packages: dict) -> str:
    """The next minor above every company manifest's version (a 0.x release train) and every engine/go
    tag, which release-engine.yml may have put ahead of the manifests."""
    highest = (0, 0, 0)
    for entry in company(packages).values():
        if "manifest" in entry:
            highest = max(highest, parse_version(manifest_version(repo, entry)))
    highest = max([highest, *engine_versions(repo)])
    return f"{highest[0]}.{highest[1] + 1}.0"


def check_versions(repo: Path, packages: dict, version: str, names: list[str] | None, rc: int | None) -> list[str]:
    problems = []
    for name, entry in company(packages).items():
        if names is not None and name not in names:
            continue
        if "manifest" not in entry:
            continue
        want = expected_version(entry["kind"], version, rc)
        have = manifest_version(repo, entry)
        if have != want:
            problems.append(f"{name}: manifest says {have}, the release is {want}")
        build = (repo / entry["manifest"]).parent / "src" / "viewer-build.ts"
        if entry["kind"] == "npm" and (build.exists() or is_viewer(entry)):
            stated = viewer_build_version(build.parent.parent)
            if stated != have:
                problems.append(f"{name}: src/viewer-build.ts states viewerVersion {stated}, package.json says {have}")
    return problems


def check_not_core(repo: Path, packages: dict, version: str) -> list[str]:
    core = core_version(repo, packages)
    return [f"V {version} equals the core's version {core}"] if core == version else []


def check_not_a_core_tag(version: str, regs: Registries) -> list[str]:
    """The company release never shares its version number with a core release, past ones included (actionstate#2534 F10):
    V is refused when capsule-evidence has a capsulectl/vV tag, whichever core this release embeds."""
    tag = f"capsulectl/v{version}"
    if fetch_json(f"{regs.github}/repos/action-state-group/capsule-evidence/git/ref/tags/{tag}") is None:
        return []
    return [f"V {version} is a core release's number: capsule-evidence has the tag {tag}"]


VIEWER_VERSION = re.compile(r'^(\s*viewerVersion: ")([^"]*)(",)$', re.M)


def is_viewer(entry: dict) -> bool:
    return str(entry.get("name", "")).endswith("/capsule-viewer")


def set_viewer_build_version(package_dir: Path, version: str, required: bool = False) -> None:
    """The viewer states its own version in src/viewer-build.ts, and its build refuses a package.json that
    disagrees; the receipt goldens that quote it are regenerated by the prepare workflow (regen-goldens.sh)."""
    build = package_dir / "src" / "viewer-build.ts"
    if required and not build.exists():
        raise PlanError(f"{build} is missing: the viewer states its own version there")
    if build.exists():
        text = build.read_text()
        if len(VIEWER_VERSION.findall(text)) != 1:
            raise PlanError(f"{build} has no single viewerVersion line")
        build.write_text(VIEWER_VERSION.sub(lambda m: m.group(1) + version + m.group(3), text))


def viewer_build_version(package_dir: Path) -> str | None:
    build = package_dir / "src" / "viewer-build.ts"
    found = VIEWER_VERSION.findall(build.read_text()) if build.exists() else []
    return found[0][1] if len(found) == 1 else None


def set_version(repo: Path, entry: dict, version: str, lockfiles: set[str]) -> None:
    """Raise one company manifest (and its package-lock or Cargo.lock entries) to V, keeping the rest verbatim.
    `lockfiles` are every workspace lock a crate of ours appears in (the crate's own, and another workspace's
    that depends on it by path), as release.py's `bump` does for one package."""
    kind, manifest = entry["kind"], repo / entry["manifest"]
    current = release.read_version(kind, manifest.read_text())
    if kind == "npm":
        data = json.loads(manifest.read_text())
        data["version"] = version
        release.write_json(manifest, data)
        lock_path = manifest.with_name("package-lock.json")
        if lock_path.exists():
            lock = json.loads(lock_path.read_text())
            lock["version"] = version
            lock["packages"][""]["version"] = version
            release.write_json(lock_path, lock)
        set_viewer_build_version(manifest.parent, version, required=is_viewer(entry))
        return
    manifest.write_text(release.replace_toml_version(manifest.read_text(), release.TABLE[kind], current, version))
    if kind == "cargo":
        name = release.tomllib.loads(manifest.read_text())["package"]["name"]
        own = entry.get("lockfile")
        if own and not release.replace_lock_version(repo / own, name, current, version):
            raise PlanError(f"{own} has no {name} {current} entry")
        for lockfile in sorted(lockfiles - {own}):
            release.replace_lock_version(repo / lockfile, name, current, version)


INSTALL_DOCS = ("README.md", "docs/GUIDE.md")
INSTALL_PIN = re.compile(r"(go get\s+github\.com/action-state-group/actionstate/(?:report/go|deal/go/agentact))@(\S*)")
INSTALL_VERSION = re.compile(
    r"v(?:0\.0\.0-[0-9]{14}-[0-9a-f]{12}|(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*))")
# The page that installs a release's launchers: its "Install a release" section names the release as V and the
# core its plugins are built for as C.
INSTALL_PAGE = "plugin/go/README.md"
INSTALL_PAGE_SECTION = re.compile(r"^## Install a release\n.*?^Another release of[^\n]*", re.M | re.S)
INSTALL_PAGE_PINS = re.compile(r"^V=(v[0-9]+\.[0-9]+\.[0-9]+) C=(v[0-9]+\.[0-9]+\.[0-9]+)$", re.M)


def rewrite_install_page(repo: Path, version: str, core: str | None) -> list[str]:
    """Every V and C the install section names become this release and the core it requires. A tree without the page
    changes nothing; a page whose section or V= line cannot be read is an error."""
    path = repo / INSTALL_PAGE
    if not path.exists():
        return []
    text = path.read_text()
    section = INSTALL_PAGE_SECTION.search(text)
    pins = section and INSTALL_PAGE_PINS.search(section.group(0))
    if not pins:
        raise PlanError(f"{INSTALL_PAGE}: no 'Install a release' section with a V=vX.Y.Z C=vX.Y.Z line")
    old_version, old_core = pins.group(1), pins.group(2)
    new = {old_version: f"v{version}", old_core: f"v{core}" if core else old_core}
    both = re.compile("|".join(rf"{re.escape(v)}(?![0-9])" for v in new))
    updated = text[:section.start()] + both.sub(lambda m: new[m.group(0)], section.group(0)) + text[section.end():]
    if updated == text:
        return []
    path.write_text(updated)
    return [f"{INSTALL_PAGE}: install release -> v{version}"]


PSEUDO_SENTENCE = "The version is a commit on `main` until the first actionstate release; it then becomes that release's tag."


def rewrite_install_pins(repo: Path, version: str) -> list[str]:
    """The install lines of README.md and docs/GUIDE.md that pin report/go and deal/go/agentact name the release:
    a pseudo-version (a commit on main, before the first release) or the last release's tag becomes v<version>, and the
    sentence that explains the pseudo-version goes with the blank line after it. A pin in any other form, or no pin at
    all, is an error: the docs must not ship pointing at the wrong version."""
    changes, found = [], 0
    for name in INSTALL_DOCS:
        path = repo / name
        if not path.exists():
            continue
        text = path.read_text()

        def pin(match: re.Match) -> str:
            if not INSTALL_VERSION.fullmatch(match.group(2)):
                raise PlanError(f"{name}: the install pin {match.group(2)!r} is neither a pseudo-version nor a release tag")
            return f"{match.group(1)}@v{version}"

        new = INSTALL_PIN.sub(pin, text)
        found += len(INSTALL_PIN.findall(text))
        lines, kept, skip_blank = new.split("\n"), [], False
        for line in lines:
            if line.strip() == PSEUDO_SENTENCE:
                skip_blank = True
                continue
            if skip_blank and line.strip() == "":
                skip_blank = False
                continue
            skip_blank = False
            kept.append(line)
        new = "\n".join(kept)
        if new != text:
            path.write_text(new)
            changes.append(f"{name}: install pins -> v{version}")
    if not found:
        raise PlanError(f"no install pin of report/go or deal/go/agentact found in {', '.join(INSTALL_DOCS)}")
    return changes


def prepare(repo: Path, packages: dict, version: str) -> list[str]:
    """`prepare V`: raise every company manifest to V. The candidate checks run first (every manifest below V,
    V is not the core's), and every manifest is read back after, so a package the edit missed fails here and
    not at the release's phase 0. A failure part way leaves edits behind: the caller's checkout is discarded."""
    if not re.fullmatch(r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)", version):
        raise PlanError(f"{version!r} is not major.minor.patch")
    problems = check_candidate(repo, packages, version) + check_not_core(repo, packages, version) + check_unreleased_pins(repo)
    if problems:
        raise PlanError("; ".join(problems))
    lockfiles = {e["lockfile"] for e in entries(packages).values() if e.get("kind") == "cargo" and e.get("lockfile")}
    changes = []
    for name, entry in company(packages).items():
        if "manifest" not in entry:
            continue
        changes.append(f"{name}: {manifest_version(repo, entry)} -> {version}")
        set_version(repo, entry, version, lockfiles)
    changes += rewrite_install_pins(repo, version)
    changes += rewrite_install_page(repo, version, core_version(repo, packages))
    problems = check_versions(repo, packages, version, None, None)
    if problems:
        raise PlanError("after the edit: " + "; ".join(problems))
    return changes


def check_candidate(repo: Path, packages: dict, version: str) -> list[str]:
    target = parse_version(version)
    return [f"{n}: manifest {manifest_version(repo, e)} is already at or above {version}"
            for n, e in company(packages).items()
            if "manifest" in e and parse_version(manifest_version(repo, e)) >= target]


def module_dir_of(module: str) -> str | None:
    for prefix in OUR_REPOS:
        if module.startswith(prefix):
            return module.removeprefix(prefix)
    return None


def commit_time(repo: Path, commit: str) -> str | None:
    """The commit's UTC time as Go writes it in a pseudo-version."""
    result = subprocess.run(["git", "-C", str(repo), "show", "-s", "--format=%cd", "--date=format-local:%Y%m%d%H%M%S", commit],
                            capture_output=True, text=True, check=False, env={**os.environ, "TZ": "UTC"})
    return result.stdout.strip() if result.returncode == 0 else None


def check_pseudo(repo: Path, name: str, module: str, version: str, stamp: str, short: str, main_ref: str | None) -> list[str]:
    if main_ref is None:
        return [f"{name}: pin {module} {version} cannot be checked: no main ref to check the commit against"]
    if release_line_problems(repo, short, main_ref) != []:
        return [f"{name}: pin {module} {version}: commit {short} is not on {main_ref} or an accounted-for release branch"]
    if stamp != commit_time(repo, short):
        return [f"{name}: pin {module} {version}: its timestamp is not commit {short}'s time"]
    return []


def check_go(repo: Path, packages: dict, tag_exists: Callable[[str], bool], main_ref: str | None = None) -> list[str]:
    """No ``replace``; each sibling pin is a published tag or an allowed pseudo-version commit."""
    problems = []
    all_entries = entries(packages)
    by_dir = {}
    for e in all_entries.values():
        if e["kind"] == "go":
            by_dir[e["path"]] = e
            if "was" in e:
                by_dir[e["was"]] = e
    for name, entry in company(packages).items():
        if entry["kind"] != "go":
            continue
        gomod = (entry_dir(repo, entry) / "go.mod").read_text()
        if has_replace(gomod):
            problems.append(f"{name}: go.mod has a replace")
        for module, version in go_requires(gomod):
            sub = module_dir_of(module)
            if sub is None:
                continue
            sibling = by_dir.get(sub)
            if sibling is None:
                problems.append(f"{name}: requires {module}, which is not in company-packages.json")
                continue
            pseudo = PSEUDO.fullmatch(version)
            if pseudo and sibling.get("company"):
                # proxy.golang.org gives up fetching a commit of this repository, so a released go.mod takes a
                # published module only by its tag (actionstate#3491; release-engine.yml tags one ahead).
                problems.append(f"{name}: pin {module} {version} is a commit version of a published module: require its tag")
            elif pseudo:  # group 1 is the timestamp, group 2 the commit
                allowed = sibling.get("allowed_pins", [])
                if not any(len(c) >= 12 and c[:12] == pseudo[2] for c in allowed):
                    problems.append(f"{name}: pin {module} {version} is a pseudo-version whose commit {pseudo[2]} is not in allowed_pins")
                else:
                    problems += check_pseudo(repo, name, module, version, pseudo[1], pseudo[2], main_ref)
            elif SEMVER.fullmatch(version):
                if not tag_exists(f"{sibling['tag_prefix']}{version.removeprefix('v')}" if sibling.get("tag_prefix") else ""):
                    problems.append(f"{name}: pin {module} {version} is not a published tag")
            else:
                problems.append(f"{name}: pin {module} {version} is neither a tag nor a pseudo-version")
    return problems


def github_release_published(regs: Registries, repo: str, tag: str) -> bool:
    data = fetch_json(f"{regs.github}/repos/{repo}/releases/tags/{urllib.parse.quote(tag, safe='')}")
    return data is not None and not data.get("draft", False)


def check_pins_published(repo: Path, packages: dict, regs: Registries) -> list[str]:
    """The core a plugin module requires, and capsule-cli where it still does, are published releases (release.yml checks the core)."""
    problems = []
    for entry in company(packages).values():
        if not entry.get("core_pin"):
            continue
        requires = go_requires((entry_dir(repo, entry) / "go.mod").read_text())
        if CORE_MODULE not in [m for m, _ in requires]:
            problems.append(f"the plugin module does not require {CORE_MODULE}")  # capsule-cli is only a tool dependency now
        for module, version in requires:
            if module == CORE_MODULE:
                ok = SEMVER.fullmatch(version) and github_release_published(regs, "action-state-group/capsule-evidence", f"capsulectl/{version}")
                if not ok:
                    problems.append(f"core pin {version} is not a published capsule-evidence release")
            elif module == CLI_MODULE:
                ok = SEMVER.fullmatch(version) and github_release_published(regs, "action-state-group/capsule-cli", version)
                if not ok:
                    problems.append(f"capsule-cli pin {version} is not a published release")
    return problems


def check_untouched(repo: Path, packages: dict, base: str) -> list[str]:
    """``unpublished`` and ``deprecate`` entries keep their version: a company release does not move them."""
    if release.git(repo, "cat-file", "-e", f"{base}^{{commit}}").returncode != 0:
        return [f"base {base!r} is not a commit"]
    problems = []
    for name, entry in entries(packages).items():
        if not (entry.get("unpublished") or entry.get("deprecate")) or "manifest" not in entry:
            continue
        if release.git(repo, "cat-file", "-e", f"{base}:{entry['manifest']}").returncode != 0:
            continue  # the file is new since the base: nothing to compare
        shown = release.git(repo, "show", f"{base}:{entry['manifest']}")
        if shown.returncode != 0:
            problems.append(f"{name}: git show failed: {shown.stderr.strip()}")
            continue
        try:
            before = release.read_version(entry["kind"], shown.stdout)
        except KeyError:
            before = "unversioned"
        if before != manifest_version(repo, entry):
            problems.append(f"{name}: version changed since {base}, but it is not part of the company release")
    return problems


def check_complete(repo: Path, packages: dict) -> list[str]:
    """Every manifest in the tree is listed, or ignored with a reason."""
    listed = set()
    for entry in entries(packages).values():
        for key in ("manifest",):
            if key in entry:
                listed.add(entry[key])
        if entry["kind"] == "go":
            for key in ("path", "was"):
                if key in entry:
                    listed.add(f"{entry[key]}/go.mod")
    ignored = set(packages.get("ignore", {}))
    tracked = release.git(repo, "ls-files").stdout.split("\n")
    problems = []
    for path in tracked:
        is_manifest = Path(path).name in MANIFEST_NAMES and not any(p in SKIP_PARTS for p in Path(path).parts)
        if is_manifest and path not in listed and path not in ignored:
            problems.append(f"{path} is in the tree but not in company-packages.json")
    for entry_name, entry in entries(packages).items():
        if entry["kind"] == "go":
            try:
                entry_dir(repo, entry)
            except PlanError as exc:
                problems.append(f"{entry_name}: {exc}")
        elif "manifest" in entry and not (repo / entry["manifest"]).exists():
            problems.append(f"{entry_name}: {entry['manifest']} does not exist")
    return problems


def check_blocked(packages: dict, names: list[str] | None) -> list[str]:
    """A company entry with a `blocked` reason is not ready to release: the plan refuses it until the reason is removed."""
    return [f"{n}: blocked: {e['blocked']}" for n, e in company(packages).items()
            if e.get("blocked") and (names is None or n in names)]


def check_unreleased_pins(repo: Path) -> list[str]:
    """While UNRELEASED_PINS is in the tree, the Python packages are tested only against commits: the versions their
    published lower bounds accept lack what they need, so a release would not work as installed."""
    if not (repo / UNRELEASED_PINS).exists():
        return []
    return [f"{UNRELEASED_PINS} is in the tree: CI tests the Python packages against unreleased commits. Release those "
            f"packages, raise the versions in {', '.join(UNRELEASED_PINS_MANIFESTS)}, and remove the file"]


RELEASE_BRANCH = re.compile(r"refs/remotes/origin/release/v(\d+\.\d+\.\d+)")


def release_line_problems(repo: Path, commit: str, main: str) -> list[str] | None:
    """For a commit that is not on ``main``: None when no release/v<V> branch holds it, else why it may not be
    released from there. Every commit since the branch left main must be a fix of main or the release's own."""
    if release.git(repo, "merge-base", "--is-ancestor", commit, main).returncode == 0:
        return []
    refs = release.git(repo, "for-each-ref", "--contains", commit, "--format=%(refname)", "refs/remotes/origin/release/")
    versions = [m[1] for m in map(RELEASE_BRANCH.fullmatch, refs.stdout.split()) if m]
    if refs.returncode != 0 or not versions:
        return None
    if len(versions) != 1:
        return [f"{commit[:12]} is on more than one release branch"]
    since = release.git(repo, "rev-list", "--reverse", f"{main}..{commit}")
    if since.returncode != 0:
        return [f"git rev-list failed: {since.stderr.strip()}"]
    problems = []
    for one in since.stdout.split():
        if not fix_problems(repo, one, main):
            continue
        try:
            release_change = release_change_problems(repo, one, versions[0], release_rebuild(versions[0]))
        except (PlanError, subprocess.CalledProcessError, OSError, ValueError) as err:
            release_change = [f"{one[:12]}: cannot be rebuilt: {err}"]
        if release_change:
            problems += fix_problems(repo, one, main) + release_change
    return problems


def release_pull_request_problems(repo: Path, base: str, head: str, main: str) -> list[str]:
    """The required check of a pull request into release/v<V>: its change from ``base``, squashed as it will be
    merged, is one fix of main or the release's own."""
    named = re.fullmatch(r"(?:origin/)?release/v(\d+\.\d+\.\d+)", base)
    if not named:
        return [f"{base!r} is not a release/v<V> branch"]
    if release.git(repo, "merge-base", "--is-ancestor", base, head).returncode != 0:
        return [f"{head[:12]} does not hold the tip of {base}: rebase the pull request on it"]
    message = release.git(repo, "show", "-s", "--format=%B", head).stdout
    made = release.git(repo, "-c", "user.name=check", "-c", "user.email=check@invalid", "-c", "commit.gpgsign=false",
                       "commit-tree", f"{head}^{{tree}}", "-p", base, "-m", message)
    if made.returncode != 0:
        return [f"cannot squash {head} onto {base}: {made.stderr.strip()}"]
    one = made.stdout.strip()
    fix = fix_problems(repo, one, main)
    if not fix:
        return []
    try:
        own = release_change_problems(repo, one, named[1], release_rebuild(named[1]))
    except (PlanError, subprocess.CalledProcessError, OSError, ValueError) as err:
        own = [f"cannot be rebuilt: {err}"]
    return fix + own if own else []


def check_merged_back(repo: Path, version: str, main: str) -> list[str]:
    """The release before ``version``, if it was cut on a release branch, has been merged back: main's viewer
    manifest, the version every company release moves, is not behind it."""
    tags = release.git(repo, "tag", "--list", "actionstate/v*").stdout.split()
    before = [(parse_version(t.removeprefix("actionstate/v")), t) for t in tags
              if re.fullmatch(r"actionstate/v\d+\.\d+\.\d+", t)]
    before = [(v, t) for v, t in before if v < parse_version(version)]
    if not before:
        return []
    _, tag = max(before)
    if release.git(repo, "merge-base", "--is-ancestor", tag, main).returncode == 0:
        return []
    cut = release.git(repo, "merge-base", tag, main).stdout.strip()
    if not cut:
        return [f"{tag} and {main} share no commit"]
    # What a merge back brings is looked for where it would have landed, each commit since the cut that changed the
    # changelog, not only on today's main: a later pull request may reuse a fragment's name.
    missing = release_missing(repo, main, cut, tag)
    landed = release.git(repo, "rev-list", f"{cut}..{main}", "--", "CHANGELOG.md", str(COMPANY_VERSION_MANIFEST)).stdout.split()
    if not missing or any(not release_missing(repo, rev, cut, tag) for rev in landed):
        return []
    return [f"{tag} was released from a branch that is not merged back into {main}: " + "; ".join(missing)]


def release_missing(repo: Path, rev: str, cut: str, tag: str) -> list[str]:
    """What of the release tagged ``tag``, cut at ``cut``, the tree at ``rev`` lacks."""
    missing = []
    for line in release.git(repo, "diff", "--name-status", "--no-renames", cut, tag).stdout.splitlines():
        status, path = line.split("\t", 1)
        if status == "D" and path.startswith("changelog.d/"):
            if blob(repo, rev, path) is not None:
                missing.append(f"{path} (folded by the release)")
        elif path == str(COMPANY_VERSION_MANIFEST):
            ours = blob(repo, rev, path)
            if ours is None or parse_version(json.loads(ours)["version"]) < parse_version(json.loads(blob(repo, tag, path))["version"]):
                missing.append(f"{path} (the release's version)")
        elif path.rsplit("/", 1)[-1] == "go.mod":
            have = dict(go_requires((blob(repo, rev, path) or b"").decode()))
            for module, at in go_requires((blob(repo, tag, path) or b"").decode()):
                if not module.startswith(OWN_MODULE):
                    continue
                ours, released = semver_key(have.get(module, "").removeprefix("v")), semver_key(at.removeprefix("v"))
                if ours is None or released is None or ours < released:
                    missing.append(f"{path}: {module} {at}")
        elif path.rsplit("/", 1)[-1] == "CHANGELOG.md":
            # The release's entries, its hand-added headings and notes included: a preparation made on main folds
            # the same fragments but has none of those.
            have_lines = set((blob(repo, rev, path) or b"").splitlines())
            added = set((blob(repo, tag, path) or b"").splitlines()) - set((blob(repo, cut, path) or b"").splitlines())
            if added - have_lines:
                missing.append(f"{path} (the release's entries)")
    return missing


def check_main(repo: Path, commit: str, main: str) -> list[str]:
    on_release = release_line_problems(repo, commit, main)
    if on_release is not None:
        return on_release
    result = release.git(repo, "merge-base", "--is-ancestor", commit, main)
    if result.returncode == 1:
        return [f"{commit} is not an ancestor of {main}"]
    if result.returncode != 0:
        return [f"git merge-base failed: {result.stderr.strip()}"]
    return []


# A protected release branch (actionstate#4485): after the cut from main, each commit is one fix from main, unchanged.
# The change itself is compared with main's commits, so no commit message is trusted or needed.


def patch_id(repo: Path, commit: str) -> str:
    """The id of the commit's change against its first parent: line numbers aside, byte for byte."""
    diff = subprocess.run(["git", "diff-tree", "-p", "--binary", "--full-index", "--no-renames", f"{commit}^", commit],
                          cwd=repo, check=True, capture_output=True).stdout
    out = subprocess.run(["git", "patch-id", "--verbatim"], cwd=repo, check=True, capture_output=True,
                         input=b"commit " + commit.encode() + b"\n" + diff).stdout.split()
    return out[0].decode() if out else ""


def fix_problems(repo: Path, commit: str, main: str) -> list[str]:
    """Why ``commit``, on a release branch, is not one fix of ``main`` carried over unchanged; empty when it is."""
    short = commit[:12]
    parents = release.git(repo, "rev-list", "--parents", "-n", "1", commit).stdout.split()[1:]
    if len(parents) != 1:
        return [f"{short}: not a commit with one parent"]
    change = patch_id(repo, commit)
    cut = release.git(repo, "merge-base", commit, main).stdout.strip()
    since = release.git(repo, "rev-list", "--no-merges", f"{cut}..{main}").stdout.split() if cut else []
    if not change or all(change != patch_id(repo, source) for source in since):
        return [f"{short}: its change is not that of any commit of {main} since the branch was cut"]
    return []


# The other commit a release branch holds: the release's own preparation and pins. It is checked against what the
# tooling writes from the commit's parent; what a build writes (goldens, report pages, the built page runtime, which the
# viewer's tag check rebuilds) is taken by path, its notices with it (their versions are checked), its Go file may
# change only the constants the build records, and a go.mod or go.sum may move only this repository's modules.
PAGERUNTIME_GO = "report/viewer/go/pageruntime/pageruntime.go"
PAGERUNTIME_RECORD = re.compile(rb'(?m)^const (Commit|TsTree|Release) = "[0-9A-Za-z.\-]*"$')
GENERATED = re.compile(r"^(report/viewer/go/pageruntime/(evidence-graph\.iife\.js(\.sha256)?|THIRD_PARTY_NOTICES\.md)"
                       r"|report/viewer/go/emitter/runtime-style-hashes\.txt"
                       r"|report/viewer/ts/test/goldens/.*|.*/testdata/presentation/.*/(page\.html|snapshot\.json))$")
OWN_MODULE = "github.com/action-state-group/actionstate/"


NOTICES = "report/viewer/go/pageruntime/THIRD_PARTY_NOTICES.md"
RUNTIME = "report/viewer/go/pageruntime/evidence-graph.iife.js"
# A package's row. A release may change its version and nothing else of the file, so no row can be written another way
# to get past the comparison with the lockfile; a new or reworded row is made on main before the cut.
NOTICE_OWN = ("| Component |", "|---", "| capsule-viewer ")  # the head, and the row of the page's own code
NOTICE_ROW = re.compile(r"(?m)^(\| (@?[a-z0-9._/-]+)(?: \([^|]*\))? \| )([0-9][0-9A-Za-z.+-]*)(?= \|)")


def notice_problems(repo: Path, commit: str) -> list[str]:
    """Why the page runtime's notices (written by hand) may not go with the commit's runtime: something other than a
    row's version was changed, or a row does not state the version the commit bundles (scripts/pageruntime.sh --write
    only names such a row)."""
    notices, before = blob(repo, commit, NOTICES), blob(repo, f"{commit}^", NOTICES)
    lock = blob(repo, commit, "report/viewer/ts/package-lock.json")
    if notices is None or before is None or lock is None:
        return [f"{NOTICES}: cannot be checked: it or report/viewer/ts/package-lock.json is gone"]
    text, packages = notices.decode(), json.loads(lock)["packages"]
    problems = []
    if NOTICE_ROW.sub(r"\1", text) != NOTICE_ROW.sub(r"\1", before.decode()):
        problems.append(f"{NOTICES}: a release changes only the versions of its rows")
    problems += [f"{NOTICES}: cannot read the row {line[:80]!r}" for line in text.splitlines()
                 if "|" in line and not line.startswith(NOTICE_OWN) and not NOTICE_ROW.match(line)]
    for _, name, stated in NOTICE_ROW.findall(text):
        locked = packages.get("node_modules/" + name, {}).get("version", "none")
        if stated != locked:
            problems.append(f"{NOTICES}: states {name} {stated}, the lockfile has {locked}")
    return problems


def blob(repo: Path, commit: str, path: str) -> bytes | None:
    got = subprocess.run(["git", "cat-file", "blob", f"{commit}:{path}"], cwd=repo, check=False, capture_output=True)
    return got.stdout if got.returncode == 0 else None


def changed_paths(repo: Path, before: str, after: str | None = None) -> set[str]:
    """The paths that differ; with no ``after``, between ``before`` and the working tree."""
    if after is None:
        release.git(repo, "add", "-A")
        out = release.git(repo, "diff", "--cached", "--name-only", "--no-renames", "-z", before).stdout
    else:
        out = release.git(repo, "diff", "--name-only", "--no-renames", "-z", before, after).stdout
    return {p for p in out.split("\0") if p}


def pin_problems(repo: Path, commit: str, path: str, version: str) -> list[str]:
    before = set((blob(repo, f"{commit}^", path) or b"").decode().splitlines())
    after = set((blob(repo, commit, path) or b"").decode().splitlines())
    problems = []
    for line in sorted(before ^ after):
        words = line.replace("require ", "").split()
        if not words or not words[0].startswith(OWN_MODULE):
            problems.append(f"{path}: changes a line that is not one of this repository's modules: {line.strip()!r}")
        elif line in after and path.endswith("go.mod"):
            module, at = words[0].removeprefix(OWN_MODULE), words[1]
            tagged = release.git(repo, "rev-parse", "--verify", "--quiet", f"refs/tags/{module}/{at}").returncode == 0
            if at != f"v{version}" and not (module == "engine/go" and tagged):
                problems.append(f"{path}: takes {module} {at}, neither v{version} nor a tagged engine/go")
    return problems


def release_rebuild(version: str) -> Callable[[Path], None]:
    """What the release tooling writes: prepare, unless the tree is at ``version`` already, then the fragment fold."""
    def rebuild(tree: Path) -> None:
        packages = load_packages(tree)
        if not check_candidate(tree, packages, version):
            prepare(tree, packages, version)
        if changelog_fragments.fold(tree):
            raise PlanError("the changelog fragments of the tree do not fold")
    return rebuild


def only_added(expected: bytes | None, actual: bytes | None) -> bool:
    """``actual`` is ``expected`` with lines added: a changelog takes a version heading or a note by hand, which
    can change no program; what the fragments say may not be dropped or reworded."""
    if expected is None or actual is None:
        return False
    rest = iter(actual.splitlines())
    return all(line in rest for line in expected.splitlines())


def release_change_problems(repo: Path, commit: str, version: str,
                            rebuild: Callable[[Path], None]) -> list[str]:
    """Why ``commit`` is not the preparation or a pin change of release ``version``; empty when it is.
    ``rebuild`` writes into a checkout of the commit's parent what the release tooling writes there."""
    short = commit[:12]
    changed = changed_paths(repo, f"{commit}^", commit)
    with tempfile.TemporaryDirectory() as tmp:
        tree = Path(tmp) / "tree"
        for args in (["clone", "-q", "--shared", "--no-checkout", str(repo.resolve()), str(tree)],):
            subprocess.run(["git", *args], check=True, capture_output=True)
        subprocess.run(["git", "checkout", "-q", "--detach", f"{commit}^"], cwd=tree, check=True, capture_output=True)
        rebuild(tree)
        written = changed_paths(tree, "HEAD")
        # A refreshed runtime may bundle other versions than its notices, changed or not, state.
        problems = notice_problems(repo, commit) if changed & {RUNTIME, NOTICES} else []
        for path in sorted(changed | written):
            if GENERATED.match(path):
                continue
            if path.rsplit("/", 1)[-1] in ("go.mod", "go.sum") and path not in written:
                problems += pin_problems(repo, commit, path, version)
                continue
            expected = (tree / path).read_bytes() if (tree / path).is_file() else None
            actual = blob(repo, commit, path)
            if path == PAGERUNTIME_GO and expected is not None and actual is not None:
                if PAGERUNTIME_RECORD.sub(rb"", actual) == PAGERUNTIME_RECORD.sub(rb"", expected):
                    continue
            if path not in changed:
                # A pin change does not prepare again: only a preparation must hold all the tooling writes.
                if any(p in changed for p in written):
                    problems.append(f"{path}: the preparation writes it and {short} leaves it out")
            elif actual != expected and not (path.rsplit("/", 1)[-1] == "CHANGELOG.md" and only_added(expected, actual)):
                problems.append(f"{path}: {short} has something other than what the release tooling writes")
        return problems


def crate_name_problems(packages: dict, regs: Registries, version: str, rc: int | None, today: str) -> tuple[list[str], list[str]]:
    """2.5: a crate awaiting its owner's first publish must show its name free the same day; a name that
    already carries this repository's crate (its `repository` field) is left to the source check, so a re-run
    after the owner's publish never fails here. Returns (problems, lines to print)."""
    problems, lines = [], []
    for name, entry in company(packages).items():
        if entry["kind"] != "cargo" or not entry.get("first_publish_by_owner"):
            continue
        if not entry.get("owners"):
            # The re-run after the owner's first publish is the same commit, so the owner must be listed before it.
            problems.append(f"{name}: no `owners` in the entry; add the publishing account's crates.io login before the release commit")
            continue
        meta = fetch_json(f"{regs.crates}/api/v1/crates/{entry['name']}")
        if meta is None:
            lines.append(f"crate name {entry['name']}: free on crates.io on {today}")
            continue
        # `repository` is free text anyone can set, so it proves nothing: the name is ours only when one of the
        # crate's owners is listed in the entry's `owners` (the owner adds the login after the first publish).
        found = fetch_json(f"{regs.crates}/api/v1/crates/{entry['name']}/owners")
        logins = {u.get("login") for u in (found or {}).get("users", []) if isinstance(u, dict)} if isinstance(found, dict) else set()
        if logins & set(entry.get("owners", ())):
            lines.append(f"crate name {entry['name']}: already ours on crates.io ({today}); the source check decides")
        else:
            problems.append(f"{name}: the crate name {entry['name']} is taken on crates.io by "
                            f"{', '.join(sorted(x for x in logins if x)) or 'an owner not in the entry'}")
    return problems, lines


# ---------------------------------------------------------------- registry state (2.4)

def crate_state(name: str, version: str, regs: Registries, artifacts: Path | None) -> State:
    meta = fetch_json(f"{regs.crates}/api/v1/crates/{name}/{version}")
    if meta is None:
        return State(name, ABSENT)
    built = None if artifacts is None else artifacts / f"{name}-{version}.crate"
    if built is None or not built.exists():
        return State(name, UNVERIFIED, "no rebuilt .crate to compare")
    built_bytes = built.read_bytes()
    if sha256(built_bytes) == meta["version"]["checksum"]:
        return State(name, SAME, "checksum equal")
    published = fetch(f"{regs.crates}/api/v1/crates/{name}/{version}/download", follow=True)
    if published is None:
        return State(name, UNVERIFIED, "the crate's download is unavailable")
    if crate_files(published) == crate_files(built_bytes):
        return State(name, SAME, "every unpacked file equal")
    return State(name, OTHER, "an unpacked file differs from the rebuild")


def crate_files(data: bytes) -> dict[str, str]:
    """sha256 of every file of a .crate, keyed by its path under the top directory."""
    files = {}
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as tar:
        for member in tar.getmembers():
            if member.isfile():
                path = member.name.split("/", 1)[1] if "/" in member.name else member.name
                files[path] = sha256(tar.extractfile(member).read())
    return files


Runner = Callable[[list[str]], int]
PyPIAttested = Callable[[str, str, str, str, str], bool]  # project, version, file, the digest PyPI lists, release commit
ReleaseAttested = Callable[[str, str, list[Path]], bool]  # tag, release commit, the rebuilt files


def run_command(cmd: list[str]) -> int:
    """Exit status of a command; a tool that is not installed is a failure, so it refuses."""
    try:
        return subprocess.run(cmd, check=False, capture_output=True, text=True, timeout=300).returncode
    except (OSError, subprocess.TimeoutExpired):
        return 127


def no_attestation(*_: object) -> bool:
    """An attestation check with no verifier behind it refuses."""
    return False


# Fulcio's "source repository digest" certificate extension (the commit a workflow ran at), DER-encoded OID.
SOURCE_DIGEST_OID = bytes.fromhex("060a" "2b06010401" "83bf30" "010d")  # 1.3.6.1.4.1.57264.1.13


def der_length(data: bytes, at: int) -> tuple[int, int]:
    first = data[at]
    if first < 0x80:
        return first, at + 1
    n = first & 0x7F
    return int.from_bytes(data[at + 1:at + 1 + n], "big"), at + 1 + n


def certificate_source_digest(der: bytes) -> str | None:
    """The commit in a Fulcio certificate's source-digest extension (OCTET STRING of a UTF8String), or None."""
    at = der.find(SOURCE_DIGEST_OID)
    if at < 0:
        return None
    at += len(SOURCE_DIGEST_OID)
    try:
        if der[at] == 0x01:  # the optional `critical` BOOLEAN
            at += 3
        if der[at] != 0x04:
            return None
        _, at = der_length(der, at + 1)
        if der[at] != 0x0C:
            return None
        length, start = der_length(der, at + 1)
        return der[start:start + length].decode()
    except (IndexError, UnicodeDecodeError):
        return None


def pypi_provenance_matches(provenance: dict, file: str, digest: str, commit: str, repository: str, workflow: str) -> bool:
    """The parsed provenance names this file and digest, this repository's workflow and the release commit.

    The signature itself is checked by the runner (`pypi-attestations verify`) on the same provenance."""
    try:
        return provenance_names(provenance, file, digest, commit, repository, workflow)
    except (AttributeError, TypeError, KeyError, ValueError, IndexError):
        return False  # valid JSON of the wrong shape is a refusal, never a crash


def provenance_names(provenance: dict, file: str, digest: str, commit: str, repository: str, workflow: str) -> bool:
    bundles = provenance.get("attestation_bundles") or []
    if not bundles:
        return False
    for bundle in bundles:
        publisher = bundle.get("publisher") or {}
        if publisher.get("kind") != "GitHub" or publisher.get("repository") != repository \
                or Path(publisher.get("workflow", "")).name != workflow:
            return False
        attestations = bundle.get("attestations") or []
        if not attestations:
            return False
        for attestation in attestations:
            try:
                statement = json.loads(base64.b64decode(attestation["envelope"]["statement"]))
                subjects = statement["subject"]
                cert = base64.b64decode(attestation["verification_material"]["certificate"])
            except (KeyError, ValueError, TypeError):
                return False
            if len(subjects) != 1 or subjects[0].get("name") != file or subjects[0].get("digest", {}).get("sha256") != digest:
                return False
            if certificate_source_digest(cert) != commit:
                return False
    return True


def pypi_verifier(regs: Registries, repository: str, workflow: str, run: Runner | None = None) -> PyPIAttested:
    """The production PyPI check: PyPI's provenance for the published file, matched and signature-verified."""
    def attested(name: str, version: str, file: str, digest: str, commit: str) -> bool:
        body = fetch(f"{regs.pypi}/integrity/{name}/{version}/{file}/provenance")
        if body is None:
            return False
        try:
            provenance = json.loads(body)
        except ValueError:
            return False
        if not pypi_provenance_matches(provenance, file, digest, commit, repository, workflow):
            return False
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "provenance.json"
            path.write_bytes(body)
            cmd = ["pypi-attestations", "verify", "pypi", "--repository", f"https://github.com/{repository}",
                   "--provenance-file", str(path), f"pypi:{file}"]
            return (run or run_command)(cmd) == 0
    return attested


def release_verifier(repository: str, workflow: str, prefixes: tuple[str, ...] = (), run: Runner | None = None,
                     upstream: tuple[str, ...] = ()) -> ReleaseAttested:
    """The production release check: every rebuilt asset this repository built (names starting with one of
    `prefixes`) has a build attestation from the release workflow at the release tag and commit. Assets matching
    an `upstream` pattern (the core's and capsule-cli's binaries) keep their upstream attestation, which the
    release script already verified and whose bytes the digest comparison pins; any other asset refuses."""
    def attested(tag: str, commit: str, files: list[Path]) -> bool:
        if not prefixes:
            own = list(files)
        else:
            own = [f for f in files if f.name.startswith(prefixes)]
            carried = [f for f in files if f not in own and any(re.fullmatch(u, f.name) for u in upstream)]
            if len(own) + len(carried) != len(files):
                return False  # an asset that is neither ours nor a known upstream one is not vouched for
        return bool(own) and all(
            (run or run_command)(["gh", "attestation", "verify", str(f), "--repo", repository,
                                  "--signer-workflow", f"{repository}/{workflow}",
                                  "--source-ref", f"refs/tags/{tag}", "--source-digest", commit]) == 0
            for f in own)
    return attested


def pypi_state(name: str, version: str, regs: Registries, artifacts: Path | None, commit: str,
               attested: PyPIAttested = no_attestation) -> State:
    meta = fetch_json(f"{regs.pypi}/pypi/{name}/{version}/json")
    if meta is None:
        return State(name, ABSENT)
    if "urls" not in meta:
        raise PlanError(f"PyPI answered {name} {version} without a file list")
    if not meta["urls"]:
        return State(name, ABSENT)
    built = {} if artifacts is None else {p.name: sha256(p.read_bytes()) for p in artifacts.iterdir() if p.is_file()}
    # A rebuild with only some of the files would make a partial upload look complete.
    if not any(f.endswith(".tar.gz") for f in built) or not any(f.endswith(".whl") for f in built):
        return State(name, UNVERIFIED, "the rebuild lacks the sdist or a wheel")
    published = {u["filename"]: u["digests"]["sha256"] for u in meta["urls"]}
    for file, digest in published.items():
        if file not in built:
            return State(name, OTHER, f"{file} is on PyPI but not in the rebuild")
        if built[file] != digest and not attested(name, version, file, digest, commit):
            return State(name, OTHER, f"{file} differs from the rebuild and has no verified attestation for {commit}")
    missing = sorted(set(built) - set(published))
    if missing:
        return State(name, PARTIAL, "missing: " + ", ".join(missing))
    return State(name, SAME)


def npm_state(name: str, version: str, regs: Registries, artifacts: Path | None, commit: str) -> State:
    meta = fetch_json(f"{regs.npm}/{urllib.parse.quote(name, safe='@')}/{version}")
    if meta is None:
        return State(name, ABSENT)
    if meta.get("gitHead") not in (None, "", commit):  # recorded from another commit: known without a rebuild
        return State(name, OTHER, f"gitHead {meta.get('gitHead')!r} is not {commit}")
    tarballs = [] if artifacts is None else sorted(artifacts.glob("*.tgz"))
    if not tarballs:
        return State(name, UNVERIFIED, "no rebuilt tarball to compare")
    integrity = "sha512-" + base64.b64encode(hashlib.sha512(tarballs[0].read_bytes()).digest()).decode()
    if meta.get("dist", {}).get("integrity") != integrity:
        return State(name, OTHER, "dist.integrity differs from the rebuilt tarball")
    if meta.get("gitHead") != commit:
        return State(name, OTHER, f"gitHead {meta.get('gitHead')!r} is not {commit}")
    return State(name, SAME)


def find_release(regs: Registries, repo: str, tag: str) -> dict | None:
    """A release by tag among the repository's releases, drafts included (the by-tag route does not return drafts)."""
    page = 1
    while True:
        data = fetch_json(f"{regs.github}/repos/{repo}/releases?per_page=100&page={page}")
        if data is None:
            raise PlanError(f"{repo}: the release list is not readable (404)")  # never read as "no such release"
        if not data:
            return None
        for item in data:
            if item.get("tag_name") == tag:
                return item
        page += 1


def github_release_state(name: str, repo: str, tag: str, regs: Registries, artifacts: Path | None,
                         attested: ReleaseAttested = no_attestation, commit: str = "") -> State:
    data = find_release(regs, repo, tag)
    if data is None:
        return State(name, ABSENT)
    if data.get("draft"):
        return State(name, DRAFT, "a draft is finished, never skipped")
    sums = None if artifacts is None else artifacts / "SHA256SUMS"
    if sums is None or not sums.exists():
        return State(name, UNVERIFIED, "no rebuilt SHA256SUMS to compare")
    rebuilt = {}
    for line in sums.read_text().splitlines():
        digest, _, file = line.partition("  ")
        if file and not file.endswith(".sigstore.json"):  # a re-run signs a new attestation bundle
            rebuilt[file] = digest
    if not rebuilt:
        return State(name, UNVERIFIED, "the rebuilt SHA256SUMS lists no reproducible asset")
    assets = {a["name"]: a.get("digest", "").removeprefix("sha256:") for a in data.get("assets", [])}
    # pairing.json is generated after the rebuild (phase 4, 2.6) and checked there; SHA256SUMS and bundles are not rebuilt bytes.
    generated = {"SHA256SUMS", "pairing.json"}
    extra = sorted(f for f in assets if f not in rebuilt and f not in generated and not f.endswith(".sigstore.json"))
    if extra:
        return State(name, OTHER, "the release holds assets the rebuild lacks: " + ", ".join(extra))
    for file, digest in rebuilt.items():
        if assets.get(file) != digest:
            return State(name, OTHER, f"{file} differs from the rebuild or is absent")
        local = sums.parent / file
        # The attestation is checked on the file itself, so the file must be the one the list and the release name.
        if not local.is_file() or sha256(local.read_bytes()) != digest:
            return State(name, UNVERIFIED, f"the rebuilt {file} is missing or does not match SHA256SUMS")
    assert sums is not None  # an absent SHA256SUMS returned above
    if not attested(tag, commit, [sums.parent / f for f in rebuilt]):
        return State(name, UNVERIFIED, "the release's attestations (signer, tag, commit) are not verified")
    return State(name, SAME)


def go_tag_state(name: str, repo: Path, tag: str, commit: str) -> State:
    found = release.git(repo, "rev-parse", "--verify", "--quiet", f"refs/tags/{tag}^{{commit}}")
    if found.returncode != 0:
        return State(name, ABSENT)
    if tag_holds_release(repo, tag, commit):  # this commit, or a module tagged ahead that is unchanged (#3491)
        return State(name, SAME)
    return State(name, OTHER, f"{tag} is on {found.stdout.strip()}")


_PEP440 = re.compile(
    r"v?(?:(\d+)!)?(\d+(?:\.\d+)*)(?:[-_.]?(a|alpha|b|beta|c|rc|pre|preview)[-_.]?(\d*))?"
    r"(?:(?:-(\d+))|(?:[-_.]?(?:post|rev|r)[-_.]?(\d*)))?(?:[-_.]?dev[-_.]?(\d*))?(?:\+[0-9a-z.]+)?", re.I)
_SEMVER = re.compile(r"v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z.-]+)?")


def pep440_key(version: str) -> tuple | None:
    """PEP 440 ordering: dev < a < b < rc < final < post; None for a string this does not read."""
    m = _PEP440.fullmatch(version.strip())
    if not m:
        return None
    epoch, release, pre, pre_n, post_implicit, post_n, dev = m.groups()
    parts = [int(x) for x in release.split(".")]
    while len(parts) > 1 and parts[-1] == 0:
        parts.pop()
    rank = {"a": 1, "alpha": 1, "b": 2, "beta": 2, "c": 3, "rc": 3, "pre": 3, "preview": 3}
    has_post = post_implicit is not None or post_n is not None or bool(re.search(r"(post|rev|r)[-_.]?\d*(?:[-_.]?dev|\+|$)", version, re.I))
    post = int(post_implicit or post_n or 0) if has_post else -1
    dev_key = (int(dev or 0),) if dev is not None else (10**9,)
    pre_key = (rank[pre.lower()], int(pre_n or 0)) if pre else ((0, 0) if (dev is not None and post == -1) else (9, 0))
    return (int(epoch or 0), tuple(parts), pre_key, post, dev_key)


def semver_key(version: str) -> tuple | None:
    """SemVer 2.0 ordering: numeric identifiers below alphanumeric ones, a release above its pre-releases."""
    m = _SEMVER.fullmatch(version.strip())
    if not m:
        return None
    pre = tuple((0, int(i), "") if i.isdigit() else (1, 0, i) for i in m.group(4).split(".")) if m.group(4) else None
    return (int(m.group(1)), int(m.group(2)), int(m.group(3)), (1,) if pre is None else (0, pre))


def version_key(kind: str, version: str) -> tuple | None:
    return pep440_key(version) if kind == "python" else semver_key(version)


def registry_versions(kind: str, name: str, regs: Registries) -> list[str]:
    """Every version the registry lists for a package ([] when the registry answers 404 for it). A 200 answer
    without the version list is an error, never an empty history."""
    if kind == "cargo":
        meta = fetch_json(f"{regs.crates}/api/v1/crates/{name}")
        if meta is None:
            return []
        if not isinstance(meta, dict) or not isinstance(meta.get("versions"), list):
            raise PlanError(f"crates.io answered {name} without a version list")
        if not all(isinstance(v, dict) and isinstance(v.get("num"), str) for v in meta["versions"]):
            raise PlanError(f"crates.io answered {name} with a version record that has no version number")
        return [v["num"] for v in meta["versions"]]
    if kind == "python":
        meta = fetch_json(f"{regs.pypi}/pypi/{name}/json")
        if meta is None:
            return []
        if not isinstance(meta, dict) or not isinstance(meta.get("releases"), dict):
            raise PlanError(f"PyPI answered {name} without a release list")
        if not all(isinstance(files, list) for files in meta["releases"].values()):
            raise PlanError(f"PyPI answered {name} with a release that has no file list")
        return [v for v, files in meta["releases"].items() if files]
    if kind == "npm":
        meta = fetch_json(f"{regs.npm}/{urllib.parse.quote(name, safe='@')}")
        if meta is None:
            return []
        if not isinstance(meta, dict) or not isinstance(meta.get("versions"), dict):
            raise PlanError(f"npm answered {name} without a version list")
        return list(meta["versions"])
    return []


def below_registry_latest(name: str, kind: str, registry_name: str, version: str, regs: Registries) -> State | None:
    """A version that is not on the registry must be above the registry's newest, or the release would publish
    an older number after a newer one (capsule-engine's PyPI 0.4.1 against the repository's 0.4.0). The registry's
    list holding the version itself, or a version this cannot read, refuses too: the plan never guesses."""
    listed = registry_versions(kind, registry_name, regs)
    mine = version_key(kind, version)
    if mine is None:
        return State(name, OTHER, f"{version} is not a version this plan can order")
    if not listed:
        return None
    keyed = []
    for v in listed:
        k = version_key(kind, v)
        if k is None:
            return State(name, OTHER, f"the registry lists {v}, which this plan cannot order; release is refused until it is checked by hand")
        keyed.append((k, v))
    newest_key, newest = max(keyed)
    if mine <= newest_key:
        return State(name, OTHER, f"{version} is not above the registry's latest {newest}; release a higher version")
    return None


def package_states(repo: Path, packages: dict, version: str, commit: str, regs: Registries, artifacts: Path | None,
                   names: list[str] | None = None, rc: int | None = None,
                   attested: PyPIAttested | None = None, release_attested: ReleaseAttested | None = None,
                   flat: bool = False) -> list[State]:
    unknown = sorted(set(names or []) - set(company(packages)))
    if unknown or (names is not None and not names):
        raise PlanError(f"not company packages: {', '.join(unknown) or '(none named)'}")
    states, selected = [], []
    for name, entry in company(packages).items():
        if names is not None and name not in names:
            continue
        selected.append(name)
        v = expected_version(entry["kind"], version, rc)
        kind = entry["kind"]
        # A publisher job holds one package's artifacts in one directory (flat); the plan holds one per package.
        sub = artifacts if flat else None if artifacts is None else artifacts / name.replace("/", "_")
        if sub is not None and not sub.is_dir():
            sub = None
        tag = f"{entry['tag_prefix']}{v}"
        if kind == "go":
            states.append(go_tag_state(name, repo, tag, commit))
        elif kind == "cargo":
            states.append(crate_state(entry["name"], v, regs, sub))
        elif kind == "python":
            states.append(pypi_state(entry["name"], v, regs, sub, commit,
                                     attested or pypi_verifier(regs, REPOSITORY, entry["workflow"])))
        elif kind == "npm":
            states.append(npm_state(entry["name"], v, regs, sub, commit))
        elif kind == "release":
            states.append(github_release_state(name, entry["repo"], tag, regs, sub,
                                                release_attested or release_verifier(
                                                    entry["repo"], f".github/workflows/{entry['workflow']}",
                                                    tuple(entry.get("attested_prefixes", ())),
                                                    upstream=tuple(entry.get("upstream_patterns", ()))), commit))
    # A version the registry does not have yet must be above its latest.
    for i, name in enumerate(selected):
        entry = company(packages)[name]
        if states[i].state == ABSENT and entry["kind"] in ("cargo", "python", "npm"):
            v = expected_version(entry["kind"], version, rc)
            refused = below_registry_latest(name, entry["kind"], entry["name"], v, regs)
            if refused is not None:
                states[i] = refused
    # Label by package key: the crate and the PyPI project of one name are different packages.
    return [dataclasses.replace(s, package=name) for s, name in zip(states, selected, strict=True)]


# ---------------------------------------------------------------- the publisher workflows' view of a tag

def route(repo: Path, tag: str, commit: str = "HEAD", main: str = "origin/main") -> dict[str, str]:
    """Which package a release tag publishes, after the identity checks release.py's `check` makes (the tag is the
    entry's prefix plus its manifest version, the commit is on main, or for a company entry passes `check_main`). The company entries come first; the
    entries of `.github/releases.json` (the deprecated packages' final releases) keep their old route."""
    candidates = [(k, e, False) for k, e in company(load_packages(repo)).items() if "manifest" in e]
    legacy = release.load_config(repo)
    candidates += [(k, e, True) for k, e in legacy.items()]
    matches = [(k, e, old) for k, e, old in candidates if tag.startswith(e["tag_prefix"])]
    if len(matches) != 1:
        raise PlanError(f"{tag!r} matches {len(matches)} package tag prefixes (one is required)")
    key, entry, old = matches[0]
    if entry["kind"] == "python" and (problems := check_unreleased_pins(repo)):  # `plan` does not run for a package released alone
        raise PlanError("; ".join(problems))
    # A company package may be released from a release/v<V> branch, under `on-main`'s content check (actionstate#4485);
    # release.py knows `main` only, so it is then given the commit itself and checks the tag against the manifest.
    if not old and (problems := check_main(repo, commit, main)):
        raise PlanError("; ".join(problems))
    try:
        release.check(repo, entry, tag, commit, main if old else commit)
    except ValueError as exc:
        raise PlanError(str(exc)) from exc
    prefix = entry["tag_prefix"]
    name = entry.get("name") or (prefix.removeprefix("crates/").removesuffix("-v") if entry["kind"] == "cargo" else key)
    return {
        "key": key, "kind": entry["kind"], "name": name, "version": tag[len(prefix):], "legacy": str(old).lower(),
        "dir": str(Path(entry["manifest"]).parent),
        "workspace": entry.get("workspace") or ("rust" if entry["kind"] == "cargo" else ""),
    }


def write_outputs(values: dict[str, str]) -> None:
    """Print `key=value` lines, and append them to $GITHUB_OUTPUT when a workflow step runs this."""
    lines = "".join(f"{k}={v}\n" for k, v in values.items())
    print(lines, end="")
    target = os.environ.get("GITHUB_OUTPUT")
    if target:
        with open(target, "a", encoding="utf-8") as out:
            out.write(lines)


# ---------------------------------------------------------------- what release.yml's phases read

def go_module(repo: Path, entry: dict) -> str:
    for line in (entry_dir(repo, entry) / "go.mod").read_text().splitlines():
        if line.startswith("module "):
            return line.split()[1]
    raise PlanError(f"no module line in the go.mod of {entry.get('path') or entry.get('was')}")


def tag_rows(repo: Path, packages: dict, version: str, rc: int | None = None) -> list[dict]:
    """Every company package's tag at V, in the order of company-packages.json (a crate that another one
    depends on is listed first, a Go module last in the tree's own order): what phases 3 and 5 push and dispatch.
    The launchers' own tag is the company tag, which the run already holds, so they are not listed."""
    rows = []
    for key, entry in company(packages).items():
        if entry["kind"] == "release":
            continue
        row = {"key": key, "kind": entry["kind"], "tag": entry["tag_prefix"] + expected_version(entry["kind"], version, rc),
               "workflow": entry.get("workflow", "")}
        if entry["kind"] == "go":
            row["module"] = go_module(repo, entry)
        rows.append(row)
    return rows


def tag_holds_release(repo: Path, tag: str, commit: str) -> bool:
    """Whether an existing ``tag`` may stand for the release at ``commit``: it is on that commit, or it is a module
    tag release-engine.yml made earlier (actionstate#3491) whose module is byte for byte the same there, the root
    LICENSE a module without its own carries included."""
    found = release.git(repo, "rev-parse", "--verify", "--quiet", f"refs/tags/{tag}^{{commit}}").stdout.strip()
    target = release.git(repo, "rev-parse", "--verify", "--quiet", f"{commit}^{{commit}}").stdout.strip()
    if not found or not target:
        return False
    if found == target:
        return True
    named = MODULE_TAG.fullmatch(tag)
    # engine/go's own tags between releases keep their versions: a company release never takes one over.
    if not named or named[1] == "engine/go" or release.git(repo, "merge-base", "--is-ancestor", found, target).returncode != 0:
        return False

    def at(rev: str, path: str) -> str:
        return release.git(repo, "rev-parse", "--verify", "--quiet", f"{rev}:{path}").stdout.strip()

    paths = [named[1]] if at(target, f"{named[1]}/LICENSE") else [named[1], "LICENSE"]
    return bool(at(target, named[1])) and all(at(found, path) == at(target, path) for path in paths)


def tags_elsewhere(repo: Path, packages: dict, version: str, commit: str, rc: int | None = None) -> list[str]:
    """Go module tags of V that already exist on another commit. The proxy keeps a tag for good, so a release
    of V would stop at phase 5, after the registries published: phase 0 refuses it instead."""
    problems = []
    for row in tag_rows(repo, packages, version, rc):
        if row["kind"] != "go":
            continue
        ref = f"refs/tags/{row['tag']}"
        if release.git(repo, "rev-parse", "--verify", "--quiet", ref).returncode != 0:
            continue
        found = release.git(repo, "rev-parse", "--verify", "--quiet", f"{ref}^{{commit}}").stdout.strip()
        if not tag_holds_release(repo, row["tag"], commit):  # found is empty for a tag of a tree or blob
            problems.append(f"{row['tag']} already exists on another object ({found[:12] or 'not a commit'}): take the next free version")
    return problems


# The modules whose programs the release ships, each with the engine compiled in from its go.mod pin.
ENGINE_PROGRAM_MODULES = ("plugin/go", "deal/go", "report/go")


def check_engine_pins(repo: Path, packages: dict, commit: str) -> list[str]:
    """Why a program of this release would be built with another engine than the release commit holds. v0.52.0 shipped
    with engine/go v0.50.1 while engine/go at its commit had moved on: nothing compared the two before the tag."""
    engine = "github.com/action-state-group/actionstate/engine/go"

    def tree(rev: str) -> dict[str, str] | None:
        listing = release.git(repo, "ls-tree", "-rz", f"{rev}:engine/go")
        if listing.returncode != 0:
            return None
        return {line.split("\t", 1)[1]: line.split()[2] for line in listing.stdout.split("\0") if line}

    if "engine/go" not in packages:  # a release without the engine module (a test's) builds no program with it
        return []
    released = tree(commit)
    if released is None:
        return [f"cannot read engine/go at {commit[:12]}, so no program's engine pin can be checked"]
    problems = []
    pins = {}
    for module in ENGINE_PROGRAM_MODULES:
        gomod = release.git(repo, "show", f"{commit}:{module}/go.mod")
        # Go also reads a quoted module path.
        requires = go_requires(gomod.stdout) if gomod.returncode == 0 else []
        pin = {required.strip('"'): at for required, at in requires}.get(engine)
        if pin is None:
            problems.append(f"{module}/go.mod at {commit[:12]} has no engine/go pin that can be read")
            continue
        pins[module] = pin
        tagged = tree(f"refs/tags/engine/go/{pin}")
        if tagged is None:
            problems.append(f"{module} pins engine/go {pin}: cannot read engine/go at that tag and at {commit[:12]}")
            continue
        differs = release_set_cut.engine_differences(tagged, released)
        if differs:
            problems.append(f"{module} pins engine/go {pin}, and engine/go at {commit[:12]} differs from it in "
                            f"{', '.join(differs[:5])}{' and more' if len(differs) > 5 else ''}: "
                            "release the engine, move the pin and cut again")
    if len(set(pins.values())) > 1:  # the release set states one engine version for every program
        problems.append("the programs pin different engine/go versions: "
                        + ", ".join(f"{module} {pin}" for module, pin in pins.items()))
    return problems


# ---------------------------------------------------------------- one Go module alone (release-engine.yml)

ENGINE_PREFIX = "engine/go/v"
ENGINE_TAG = re.compile(r"engine/go/v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")
# The modules release-engine.yml may tag alone, each with the workflow that must have passed on main at the commit.
# engine/go has its own versions between company releases; the other two are tagged at the company version ahead
# of the release, so the next pin takes a tag (actionstate#3491).
MODULE_WORKFLOWS = {"engine/go": "engine.yml", "report/viewer/go": "viewer.yml", "deal/go": "capsulectl.yml"}
MODULE_TAG = re.compile(rf"({'|'.join(MODULE_WORKFLOWS)})/v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")
COMPANY_VERSION_MANIFEST = "report/viewer/ts/package.json"
ENGINE_ENVIRONMENT = "engine-go-release"


def module_versions(repo: Path, module_dir: str) -> list[tuple[int, int, int]]:
    tags = release.git(repo, "tag", "--list", f"{module_dir}/v*").stdout.split()
    return [(int(m[2]), int(m[3]), int(m[4])) for m in map(MODULE_TAG.fullmatch, tags) if m and m[1] == module_dir]


def engine_versions(repo: Path) -> list[tuple[int, int, int]]:
    return module_versions(repo, "engine/go")


def released_from(repo: Path, sha: str, main: str) -> str:
    """The branch whose runs vouch for ``sha``: main, or the release/v<V> branch that holds it."""
    if release.git(repo, "merge-base", "--is-ancestor", sha, main).returncode == 0:
        return "main"
    refs = release.git(repo, "for-each-ref", "--contains", sha, "--format=%(refname)", "refs/remotes/origin/release/")
    for ref in refs.stdout.split():
        if RELEASE_BRANCH.fullmatch(ref):
            return ref.removeprefix("refs/remotes/origin/")
    return "main"


def green_runs_at(repo_slug: str, github_url: str, workflow: str, sha: str, branch: str = "main") -> list[str]:
    """The successful runs of ``workflow`` on ``branch`` at exactly ``sha``. Only push, schedule and dispatch runs
    count: they run every job, where a pull request's run may skip them all and still succeed."""
    found = []
    for event in ("push", "schedule", "workflow_dispatch"):
        data = fetch_json(f"{github_url}/repos/{repo_slug}/actions/workflows/{workflow}/runs"
                          f"?head_sha={sha}&branch={branch}&event={event}&status=success&per_page=100")
        if not isinstance(data, dict) or not isinstance(data.get("workflow_runs"), list):
            raise PlanError(f"{repo_slug}: cannot read {workflow}'s runs")
        found += [run["head_sha"] for run in data["workflow_runs"]
                  if run.get("head_sha") == sha and run.get("head_branch") == branch
                  and run.get("conclusion") == "success" and run.get("event") == event]
    return found


def macos_bash3_problems(github_url: str, sha: str, branch: str = "main") -> list[str]:
    """Why ``sha`` may not be released: its own macos-bash3 job of skills.yml has not finished green on ``branch``. A pull
    request runs that job only for some changes (actionstate#4587), and a run dropped from the queue leaves the other
    checks green, so the job is asked for by name. The run as a whole may have failed elsewhere."""
    base = f"{github_url}/repos/{REPOSITORY}/actions"
    for event in ("push", "schedule", "workflow_dispatch"):
        data = fetch_json(f"{base}/workflows/skills.yml/runs?head_sha={sha}&branch={branch}&event={event}&per_page=100")
        if not isinstance(data, dict) or not isinstance(data.get("workflow_runs"), list):
            raise PlanError(f"{REPOSITORY}: cannot read skills.yml's runs")
        for run in data["workflow_runs"]:
            if run.get("head_sha") != sha or run.get("head_branch") != branch or run.get("event") != event:
                continue
            page, seen = 1, 0
            while True:  # every attempt's jobs: a later, cancelled attempt does not take a pass away
                jobs = fetch_json(f"{base}/runs/{run['id']}/jobs?filter=all&per_page=100&page={page}")
                if not isinstance(jobs, dict) or not isinstance(jobs.get("jobs"), list):
                    raise PlanError(f"{REPOSITORY}: cannot read the jobs of run {run['id']}")
                if any(j.get("name") == "macos-bash3" and j.get("conclusion") == "success" for j in jobs["jobs"]):
                    return []
                seen += len(jobs["jobs"])
                if not jobs["jobs"] or seen >= jobs.get("total_count", 0):
                    break
                page += 1
    return [f"{sha} has no green macos-bash3 job on {branch}: wait for its skills.yml run, or re-run it (gh run rerun RUN keeps "
            "its commit; with no run at all, gh workflow run skills.yml --ref {branch} while it is {branch}'s head), then re-run "
            "this run's failed jobs on the same tag"]


def engine_environment_problems(repo_slug: str, github_url: str) -> list[str]:
    """GitHub creates an environment a job names, with no protection, so the tag job's approval exists only
    if the environment already does: required reviewers no administrator can bypass, and deployments from main alone."""
    base = f"{github_url}/repos/{repo_slug}/environments/{ENGINE_ENVIRONMENT}"
    env = fetch_json(base)
    policies = fetch_json(f"{base}/deployment-branch-policies") if env is not None else None
    if not isinstance(env, dict) or not isinstance(policies, dict):
        return [f"the environment {ENGINE_ENVIRONMENT} does not exist (plugin/go/scripts/release-settings.sh)"]
    reviewed = any(rule.get("type") == "required_reviewers" and rule.get("reviewers")
                   for rule in env.get("protection_rules") or [])
    main_only = (env.get("deployment_branch_policy") or {}).get("custom_branch_policies") is True and [
        (b.get("name"), b.get("type")) for b in policies.get("branch_policies") or []] == [("main", "branch")]
    problems = [] if reviewed else [f"the environment {ENGINE_ENVIRONMENT} has no required reviewers"]
    if env.get("can_admins_bypass") is not False:
        problems.append(f"the environment {ENGINE_ENVIRONMENT} lets administrators bypass its review")
    return problems if main_only else problems + [f"the environment {ENGINE_ENVIRONMENT} does not take main alone"]


def module_tag_problems(repo: Path, tag: str, sha: str, main_ref: str,
                        green_runs: Callable[[str], list[str]]) -> list[str]:
    """Why ``tag`` must not be created at ``sha``; empty when it may be. A Go tag cannot be moved or
    deleted, so anything not positively established is a refusal."""
    named = MODULE_TAG.fullmatch(tag)
    if not named:
        return [f"{tag!r} is not <module>/vMAJOR.MINOR.PATCH for one of {', '.join(MODULE_WORKFLOWS)}"]
    module_dir, workflow = named[1], MODULE_WORKFLOWS[named[1]]
    if not re.fullmatch(r"[0-9a-f]{40}", sha):
        return [f"{sha!r} is not a full commit SHA"]
    kind = release.git(repo, "cat-file", "-t", sha)
    if kind.returncode != 0 or kind.stdout.strip() != "commit":  # an annotated tag's object peels to one, but is not one
        return [f"{sha} is not a commit of this repository"]
    on_release = release_line_problems(repo, sha, main_ref)
    if on_release is None:
        return [f"{sha} is not on {main_ref} or a release/v<V> branch"]
    if on_release:
        return on_release
    version = (int(named[2]), int(named[3]), int(named[4]))
    dotted = ".".join(map(str, version))
    problems = check_merged_back(repo, dotted, main_ref)  # before a tag that cannot be moved
    if version[0] >= 2:  # a /vN module path: the proxy check below would ask for the wrong module
        problems.append(f"{tag}: major {version[0]} needs a new module path, which this workflow does not release")
    if release.git(repo, "rev-parse", "--verify", "--quiet", f"refs/tags/{tag}").returncode == 0:
        problems.append(f"{tag} already exists")
    elif any(v >= version for v in module_versions(repo, module_dir)):
        problems.append(f"{tag} is not above the newest {module_dir}/v tag")
    company_tag = f"actionstate/v{dotted}"
    if release.git(repo, "tag", "--list", company_tag, f"{company_tag}-*").stdout.strip():
        problems.append(f"the company release holds that version ({company_tag})")
    if module_dir == "engine/go":
        held = [d for d in MODULE_WORKFLOWS if d != "engine/go" and version in module_versions(repo, d)]
        if held:  # a release prepared at this version: its modules are tagged, and engine's could not be reused
            problems.append(f"the company release being prepared holds that version ({held[0]}/v{dotted})")
    else:
        if version in engine_versions(repo):
            problems.append(f"engine/go/v{dotted} already holds that version, so no company release can take it")
        # What this module requires of the others must already be tags: its own tag is permanent.
        needs = release.git(repo, "show", f"{sha}:{module_dir}/go.mod").stdout
        for required, at in go_requires(needs):
            sub = module_dir_of(required)
            if sub is None or sub.startswith("internal/"):
                continue
            if PSEUDO.fullmatch(at):
                problems.append(f"{module_dir}/go.mod at {sha} takes {sub} by commit: move that pin to its tag first")
            elif sub == "report/viewer/go" and at != f"v{dotted}":
                problems.append(f"{module_dir}/go.mod at {sha} takes {sub} {at}: this release's viewer is v{dotted}")
            elif release.git(repo, "rev-parse", "--verify", "--quiet", f"refs/tags/{sub}/{at}").returncode != 0:
                problems.append(f"{module_dir}/go.mod at {sha} requires {sub} {at}, which is not a tag")
        manifest = release.git(repo, "show", f"{sha}:{COMPANY_VERSION_MANIFEST}")
        prepared = json.loads(manifest.stdout).get("version") if manifest.returncode == 0 else None
        if prepared != dotted:
            problems.append(f"{sha} is prepared for company version {prepared}, not {dotted}: merge that release's prep first")
    module_path = f"github.com/action-state-group/actionstate/{module_dir}"
    gomod = release.git(repo, "show", f"{sha}:{module_dir}/go.mod")
    module = re.search(r"(?m)^module\s+(\S+)", gomod.stdout)
    if gomod.returncode != 0 or not module or module[1] != module_path:
        problems.append(f"{module_dir}/go.mod at {sha} does not declare {module_path}")
    if sha not in green_runs(workflow):
        problems.append(f"no successful {workflow} run on {released_from(repo, sha, main_ref)} at {sha} (run it again, or dispatch it)")
    return problems


def bootstrap_problems(packages: dict, regs: Registries) -> list[str]:
    """Phase 2 (2.5): a crate that is not on crates.io at all has no trusted publisher to publish it, so its
    owner publishes the first version by hand. One already there (any version) publishes in phase 3."""
    problems = []
    for key, entry in company(packages).items():
        if entry["kind"] == "cargo" and entry.get("first_publish_by_owner") and \
                fetch_json(f"{regs.crates}/api/v1/crates/{entry['name']}") is None:
            problems.append(f"{key}: crate {entry['name']} is not on crates.io: its owner publishes the first version "
                            f"from this commit (RELEASING.md, First publish), then re-run this workflow")
    return problems


# ---------------------------------------------------------------- command

def format_states(states: list[State]) -> str:
    return "\n".join(f"{s.package:32} {s.state:10} {s.action:15} {s.detail}" for s in states)


def run_package(args: argparse.Namespace, regs: Registries) -> int:
    """`plan --package KEY --version V --artifacts DIR`: one package's state and action, for its publisher job.

    Exit 0 for publish, skip, upload-missing and finish; 1 for refuse and unverified. The version is the
    registry's own form (the tag's version, rc included). No tree check: the job's `entry` step made them."""
    packages = load_packages(args.repo)
    if not args.version or not args.artifacts:
        raise PlanError("--package needs --version and --artifacts")
    commit = release.git(args.repo, "rev-parse", "--verify", f"{args.commit}^{{commit}}").stdout.strip()
    if not commit:
        raise PlanError(f"--commit {args.commit!r} is not a commit")
    [state] = package_states(args.repo, packages, args.version, commit, regs, args.artifacts, [args.package], None, flat=True)
    print(format_states([state]))
    write_outputs({"action": state.action})
    return 1 if state.action == "refuse" else 0


def validate_args(args: argparse.Namespace) -> None:
    """Refuse mixed modes and malformed values before anything is read."""
    modes = [m for m in ("candidate", "release", "rehearsal", "package") if getattr(args, m)]
    if len(modes) > 1:
        raise PlanError(f"modes are exclusive: {', '.join('--' + m for m in modes)}")
    if args.state and args.verify:
        raise PlanError("--state and --verify are separate passes")
    if args.candidate and (args.state or args.verify):
        raise PlanError("--candidate reads no registry")
    if args.verify and not (args.artifacts and args.artifacts.is_dir()):
        raise PlanError("--verify needs --artifacts DIR, the phase-1 rebuild")
    if args.version and not args.package and not re.fullmatch(r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)", args.version):
        raise PlanError(f"--version {args.version!r} is not major.minor.patch")
    if args.rc < 1:
        raise PlanError("--rc counts from 1")
    if args.rehearsal is not None and not args.rehearsal.strip():
        raise PlanError("--rehearsal names no package")


def last_company_tag(repo: Path, version: str) -> str | None:
    """The newest company tag before this release: the release's own tag (a re-run) is never its own baseline."""
    tags = release.git(repo, "tag", "--list", "actionstate/v*", "--sort=-v:refname").stdout.split()
    tags = [t for t in tags if not re.fullmatch(rf"actionstate/v{re.escape(version)}(-rc[0-9]+)?", t)]
    return tags[0] if tags else None


def run_plan(args: argparse.Namespace, regs: Registries) -> int:
    validate_args(args)
    if args.package:
        return run_package(args, regs)
    repo = args.repo
    packages = load_packages(repo)
    resolved = release.git(repo, "rev-parse", "--verify", "--quiet", f"{args.commit}^{{commit}}")
    if resolved.returncode != 0:
        raise PlanError(f"--commit {args.commit!r} is not a commit")
    commit = resolved.stdout.strip()
    problems: list[str] = []
    if args.candidate:
        version = args.version or candidate_version(repo, packages)
        problems += check_candidate(repo, packages, version)
        print(version)
    else:
        if not args.version:
            raise PlanError("--version is required")
        version = args.version
        names = [n.strip() for n in args.rehearsal.split(",")] if args.rehearsal else None
        unknown = sorted(set(names or []) - set(company(packages)))
        if unknown:
            raise PlanError(f"not company packages: {', '.join(unknown)}")
        # 2.4: a rehearsal needs no owner and reaches no Go tag, so only a package marked `rehearsable` (an existing PyPI project or npm package).
        wrong = sorted(n for n in names or [] if not packages[n].get("rehearsable"))
        if wrong:
            raise PlanError(f"cannot be rehearsed on a real registry: {', '.join(wrong)}")
        rc = args.rc if names else None
        # The checks read the working tree, so it must be the commit being planned.
        if release.git(repo, "rev-parse", "HEAD").stdout.strip() != commit:
            problems.append(f"--commit {args.commit} is not the checked-out HEAD")
        if release.git(repo, "status", "--porcelain", "--untracked-files=no").stdout.strip():
            problems.append("the working tree has uncommitted changes")
        problems += check_versions(repo, packages, version, names, rc)
        problems += check_not_core(repo, packages, version)
        main_ref = args.main if release.git(repo, "rev-parse", "--verify", "--quiet", args.main).returncode == 0 else None
        if main_ref is None and args.release:
            problems.append(f"--main {args.main!r} is not a ref")
        problems += check_go(repo, packages, lambda t: bool(t) and release.git(repo, "rev-parse", "--verify", "--quiet", f"refs/tags/{t}").returncode == 0, main_ref)
        problems += check_pins_published(repo, packages, regs)
        base = args.base or last_company_tag(repo, version)
        if base is not None:  # the first company release has no earlier release to compare with
            problems += check_untouched(repo, packages, base)
        problems += check_complete(repo, packages)
        problems += check_blocked(packages, names)
        problems += check_unreleased_pins(repo)
        if not names:  # a rehearsal reaches no crate (2.4), so a crates.io outage must not block it
            name_problems, name_lines = crate_name_problems(packages, regs, version, rc, datetime.date.today().isoformat())
            problems += name_problems
            if name_lines:
                print("\n".join(name_lines))
            problems += check_not_a_core_tag(version, regs)  # a rehearsal makes no company release either
        if args.release:
            problems += check_main(repo, commit, args.main)
            problems += macos_bash3_problems(regs.github, commit, released_from(repo, commit, args.main))
        if not args.candidate:  # a dry run too: a tag made ahead that no longer holds the module stops it here
            if not names:
                problems += check_merged_back(repo, version, args.main)
            problems += tags_elsewhere(repo, packages, version, commit, rc)
            if not names:  # a rehearsal builds no program
                problems += check_engine_pins(repo, packages, commit)
        if args.state or args.verify:
            states = package_states(repo, packages, version, commit, regs, args.artifacts if args.verify else None, names, rc)
            print(format_states(states))
            if args.verify:
                problems += [f"{s.package}: {s.state}: {s.detail}" for s in states if s.action == "refuse"]
            else:
                # A state-only read has nothing to compare an existing version with (that is UNVERIFIED, left to the
                # publisher's own check), but a version known to come from another commit is refused before any write.
                problems += [f"{s.package}: {s.state}: {s.detail}" for s in states if s.state == OTHER]
    for problem in problems:
        print(f"refused: {problem}", file=sys.stderr)
    return 1 if problems else 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--repo", type=Path, default=Path("."))
    sub = parser.add_subparsers(dest="command", required=True)
    prepare_cmd = sub.add_parser("prepare", help="raise every company manifest to V (the release PR's edit)")
    prepare_cmd.add_argument("--version", required=True)
    entry_cmd = sub.add_parser("entry", help="the package a release tag publishes, after the tag and main checks")
    entry_cmd.add_argument("tag")
    entry_cmd.add_argument("--commit", default="HEAD")
    entry_cmd.add_argument("--main", default="origin/main")
    tags_cmd = sub.add_parser("tags", help="print every company package's tag at V as JSON lines, for phases 3 and 5")
    tags_cmd.add_argument("--version", required=True)
    tags_cmd.add_argument("--rc", type=int)
    accepts = sub.add_parser("tag-accepts", help="whether an existing tag may stand for the release at a commit")
    accepts.add_argument("--tag", required=True)
    accepts.add_argument("--commit", required=True)
    bootstrap_cmd = sub.add_parser("bootstrap", help="phase 2: refuse while a crate awaits its owner's first publish")
    bootstrap_cmd.add_argument("--crates-url", default=Registries.crates)
    engine = sub.add_parser("engine-tag", help="whether release-engine.yml may create one Go module's tag at a commit")
    engine.add_argument("--tag", required=True)
    engine.add_argument("--sha", required=True)
    engine.add_argument("--repo-slug", required=True)
    engine.add_argument("--main", default="origin/main")
    on_main = sub.add_parser("on-main", help="may a commit be released: on main, or on an accounted-for release branch")
    on_main.add_argument("--commit", default="HEAD")
    on_main.add_argument("--main", default="origin/main")
    release_pr = sub.add_parser("release-pr", help="the required check of a pull request into release/v<V>")
    release_pr.add_argument("--base", required=True)
    release_pr.add_argument("--head", default="HEAD")
    release_pr.add_argument("--main", default="origin/main")
    engine.add_argument("--github-url", default=Registries.github)
    plan = sub.add_parser("plan")
    plan.add_argument("--version")
    plan.add_argument("--package", help="one company package's state and action, for its publisher job (needs --artifacts)")
    plan.add_argument("--candidate", action="store_true")
    plan.add_argument("--release", action="store_true")
    plan.add_argument("--rehearsal", help="comma-separated package names")
    plan.add_argument("--rc", type=int, default=1)
    plan.add_argument("--state", action="store_true", help="pass 1: read each registry's state")
    plan.add_argument("--verify", action="store_true", help="pass 2: compare with --artifacts")
    plan.add_argument("--artifacts", type=Path)
    plan.add_argument("--commit", default="HEAD")
    plan.add_argument("--base", help="the earlier release to compare unpublished and deprecate entries with (default: the last actionstate/v* tag; none on the first release)")
    plan.add_argument("--main", default="origin/main")
    for field in ("crates", "pypi", "npm", "github"):
        plan.add_argument(f"--{field}-url", default=getattr(Registries, field))
    args = parser.parse_args(argv)
    try:
        if args.command == "entry":
            write_outputs(route(args.repo, args.tag, args.commit, args.main))
            return 0
        if args.command == "prepare":
            print("\n".join(prepare(args.repo, load_packages(args.repo), args.version)))
            return 0
        if args.command == "tags":
            for row in tag_rows(args.repo, load_packages(args.repo), args.version, args.rc):
                print(json.dumps(row))
            return 0
        if args.command == "tag-accepts":
            if tag_holds_release(args.repo, args.tag, args.commit):
                return 0
            print(f"refused: {args.tag} is on another commit than {args.commit} and does not hold the same module", file=sys.stderr)
            return 1
        if args.command in ("on-main", "release-pr"):
            found = check_main(args.repo, args.commit, args.main) if args.command == "on-main" else \
                release_pull_request_problems(args.repo, args.base, args.head, args.main)
            for problem in found:
                print(f"refused: {problem}", file=sys.stderr)
            return 1 if found else 0
        if args.command == "engine-tag":
            found = engine_environment_problems(args.repo_slug, args.github_url)
            found += module_tag_problems(args.repo, args.tag, args.sha, args.main,
                                         lambda workflow: green_runs_at(args.repo_slug, args.github_url, workflow, args.sha,
                                                                        released_from(args.repo, args.sha, args.main)))
            for problem in found:
                print(f"refused: {problem}", file=sys.stderr)
            if not found:
                print(f"{args.tag} may be created at {args.sha}")
            return 1 if found else 0
        if args.command == "bootstrap":
            found = bootstrap_problems(load_packages(args.repo), Registries(crates=args.crates_url))
            for problem in found:
                print(f"refused: {problem}", file=sys.stderr)
            return 1 if found else 0
        regs = Registries(args.crates_url, args.pypi_url, args.npm_url, args.github_url)
        return run_plan(args, regs)
    except (PlanError, ValueError, KeyError, OSError) as exc:
        print(f"refused: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
