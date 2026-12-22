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
import hashlib
import io
import json
import os
import re
import subprocess
import sys
import tarfile
import urllib.error
import urllib.parse
import urllib.request
from collections.abc import Callable
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import release

PACKAGES = Path(".github/company-packages.json")
ORG = "github.com/action-state-group"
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


def fetch_json(url: str) -> dict | None:
    body = fetch(url)
    return None if body is None else json.loads(body)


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
    """The next minor above every company manifest's version (a 0.x release train)."""
    highest = (0, 0, 0)
    for entry in company(packages).values():
        if "manifest" in entry:
            highest = max(highest, parse_version(manifest_version(repo, entry)))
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
    return problems


def check_not_core(repo: Path, packages: dict, version: str) -> list[str]:
    core = core_version(repo, packages)
    return [f"V {version} equals the core's version {core}"] if core == version else []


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
    if release.git(repo, "merge-base", "--is-ancestor", short, main_ref).returncode != 0:
        return [f"{name}: pin {module} {version}: commit {short} is not on {main_ref}"]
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
            if pseudo:  # group 1 is the timestamp, group 2 the commit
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
    """The core and capsule-cli that a plugin module requires are published releases (release.yml does the same)."""
    problems = []
    for entry in company(packages).values():
        if not entry.get("core_pin"):
            continue
        requires = go_requires((entry_dir(repo, entry) / "go.mod").read_text())
        for wanted in (CORE_MODULE, CLI_MODULE):
            if wanted not in [m for m, _ in requires]:
                problems.append(f"the plugin module does not require {wanted}")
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


def check_main(repo: Path, commit: str, main: str) -> list[str]:
    result = release.git(repo, "merge-base", "--is-ancestor", commit, main)
    if result.returncode == 1:
        return [f"{commit} is not an ancestor of {main}"]
    if result.returncode != 0:
        return [f"git merge-base failed: {result.stderr.strip()}"]
    return []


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


def no_attestation(file: str, commit: str) -> bool:
    """The default PyPI attestation check: none is available, so a differing file is refused."""
    return False


def pypi_state(name: str, version: str, regs: Registries, artifacts: Path | None, commit: str,
               attested: Callable[[str, str], bool] = no_attestation) -> State:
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
        if built[file] != digest and not attested(file, commit):
            return State(name, OTHER, f"{file} differs from the rebuild and has no verified attestation for {commit}")
    missing = sorted(set(built) - set(published))
    if missing:
        return State(name, PARTIAL, "missing: " + ", ".join(missing))
    return State(name, SAME)


def npm_state(name: str, version: str, regs: Registries, artifacts: Path | None, commit: str) -> State:
    meta = fetch_json(f"{regs.npm}/{urllib.parse.quote(name, safe='@')}/{version}")
    if meta is None:
        return State(name, ABSENT)
    tarballs = [] if artifacts is None else sorted(artifacts.glob("*.tgz"))
    if not tarballs:
        return State(name, UNVERIFIED, "no rebuilt tarball to compare")
    integrity = "sha512-" + base64.b64encode(hashlib.sha512(tarballs[0].read_bytes()).digest()).decode()
    if meta.get("dist", {}).get("integrity") != integrity:
        return State(name, OTHER, "dist.integrity differs from the rebuilt tarball")
    if meta.get("gitHead") != commit:
        return State(name, OTHER, f"gitHead {meta.get('gitHead')!r} is not {commit}")
    return State(name, SAME)


def no_release_attestation(tag: str, commit: str) -> bool:
    """The default check of a final release's attestations (signer, tag, commit): none is available, so it is refused."""
    return False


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
                         attested: Callable[[str, str], bool] = no_release_attestation, commit: str = "") -> State:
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
    if not attested(tag, commit):
        return State(name, UNVERIFIED, "the release's attestations (signer, tag, commit) are not verified")
    return State(name, SAME)


def go_tag_state(name: str, repo: Path, tag: str, commit: str) -> State:
    found = release.git(repo, "rev-parse", "--verify", "--quiet", f"refs/tags/{tag}^{{commit}}")
    if found.returncode != 0:
        return State(name, ABSENT)
    return State(name, SAME) if found.stdout.strip() == commit else State(name, OTHER, f"{tag} is on {found.stdout.strip()}")


def package_states(repo: Path, packages: dict, version: str, commit: str, regs: Registries, artifacts: Path | None,
                   names: list[str] | None = None, rc: int | None = None,
                   attested: Callable[[str, str], bool] = no_attestation,
                   release_attested: Callable[[str, str], bool] = no_release_attestation) -> list[State]:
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
        sub = None if artifacts is None else artifacts / name.replace("/", "_")
        if sub is not None and not sub.is_dir():
            sub = None
        tag = f"{entry['tag_prefix']}{v}"
        if kind == "go":
            states.append(go_tag_state(name, repo, tag, commit))
        elif kind == "cargo":
            states.append(crate_state(entry["name"], v, regs, sub))
        elif kind == "python":
            states.append(pypi_state(entry["name"], v, regs, sub, commit, attested))
        elif kind == "npm":
            states.append(npm_state(entry["name"], v, regs, sub, commit))
        elif kind == "release":
            states.append(github_release_state(name, entry["repo"], tag, regs, sub, release_attested, commit))
    # Label by package key: the crate and the PyPI project of one name are different packages.
    return [dataclasses.replace(s, package=name) for s, name in zip(states, selected, strict=True)]


# ---------------------------------------------------------------- command

def format_states(states: list[State]) -> str:
    return "\n".join(f"{s.package:32} {s.state:10} {s.action:15} {s.detail}" for s in states)


def validate_args(args: argparse.Namespace) -> None:
    """Refuse mixed modes and malformed values before anything is read."""
    modes = [m for m in ("candidate", "release", "rehearsal") if getattr(args, m)]
    if len(modes) > 1:
        raise PlanError(f"modes are exclusive: {', '.join('--' + m for m in modes)}")
    if args.state and args.verify:
        raise PlanError("--state and --verify are separate passes")
    if args.candidate and (args.state or args.verify):
        raise PlanError("--candidate reads no registry")
    if args.verify and not (args.artifacts and args.artifacts.is_dir()):
        raise PlanError("--verify needs --artifacts DIR, the phase-1 rebuild")
    if args.version and not re.fullmatch(r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)", args.version):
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
        if args.release:
            problems += check_main(repo, commit, args.main)
        if args.state or args.verify:
            states = package_states(repo, packages, version, commit, regs, args.artifacts if args.verify else None, names, rc)
            print(format_states(states))
            if args.verify:
                problems += [f"{s.package}: {s.state}: {s.detail}" for s in states if s.action == "refuse"]
    for problem in problems:
        print(f"refused: {problem}", file=sys.stderr)
    return 1 if problems else 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--repo", type=Path, default=Path("."))
    sub = parser.add_subparsers(dest="command", required=True)
    plan = sub.add_parser("plan")
    plan.add_argument("--version")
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
    regs = Registries(args.crates_url, args.pypi_url, args.npm_url, args.github_url)
    try:
        return run_plan(args, regs)
    except (PlanError, ValueError, KeyError, OSError) as exc:
        print(f"refused: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
