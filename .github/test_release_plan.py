# SPDX-License-Identifier: Apache-2.0
"""Tests for release_plan.py: the tree checks of each mode and the registry states of
docs/design/one-release.md 2.4, against fake registries (local HTTP servers)."""
from __future__ import annotations

import base64
import hashlib
import http.server
import io
import json
import os
import re
import subprocess
import sys
import tarfile
import textwrap
import threading
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).parent))
import release_pairing as rpair
import release_plan as rp

REPO_ROOT = Path(__file__).resolve().parent.parent
COMMIT = "a" * 40
OTHER = "b" * 40


@pytest.fixture(autouse=True)
def unsigned_git(monkeypatch):
    """The test repositories' tags and commits are unsigned whatever the user's git config says (tag.gpgsign)."""
    for i, (key, value) in enumerate((("tag.gpgsign", "false"), ("commit.gpgsign", "false"))):
        monkeypatch.setenv(f"GIT_CONFIG_KEY_{i}", key)
        monkeypatch.setenv(f"GIT_CONFIG_VALUE_{i}", value)
    monkeypatch.setenv("GIT_CONFIG_COUNT", "2")


class FakeRegistry:
    """Serves a path -> (status, body) table on a local port, as every registry's read API."""

    def __init__(self) -> None:
        self.routes: dict[str, bytes] = {}
        registry = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def do_GET(self) -> None:
                body = registry.routes.get(self.path)
                self.send_response(404 if body is None else 200)
                self.end_headers()
                if body is not None:
                    self.wfile.write(body)

            def log_message(self, *args: object) -> None:
                pass

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.url = f"http://127.0.0.1:{self.server.server_address[1]}"

    def put(self, path: str, value: object) -> None:
        self.routes[path] = value if isinstance(value, bytes) else json.dumps(value).encode()

    def close(self) -> None:
        self.server.shutdown()


@pytest.fixture
def fake():
    registry = FakeRegistry()
    yield registry
    registry.close()


@pytest.fixture
def regs(fake):
    return rp.Registries(crates=fake.url, pypi=fake.url, npm=fake.url, github=fake.url)


def crate_bytes(files: dict[str, bytes]) -> bytes:
    buffer = io.BytesIO()
    with tarfile.open(fileobj=buffer, mode="w:gz") as tar:
        for path, data in files.items():
            info = tarfile.TarInfo(f"demo-1.0.0/{path}")
            info.size = len(data)
            tar.addfile(info, io.BytesIO(data))
    return buffer.getvalue()


# ---------------------------------------------------------------- crates.io

def test_crate_absent_same_other_unverified(fake, regs, tmp_path):
    assert rp.crate_state("demo", "1.0.0", regs, None).state == rp.ABSENT
    built = crate_bytes({"src/lib.rs": b"a", ".cargo_vcs_info.json": COMMIT.encode()})
    (tmp_path / "demo-1.0.0.crate").write_bytes(built)
    fake.put("/api/v1/crates/demo/1.0.0", {"version": {"checksum": hashlib.sha256(built).hexdigest()}})
    assert rp.crate_state("demo", "1.0.0", regs, tmp_path).state == rp.SAME
    assert rp.crate_state("demo", "1.0.0", regs, None).state == rp.UNVERIFIED  # exists, nothing to compare
    # A different checksum but identical unpacked files is the same source (packaging is not byte-stable).
    repacked = crate_bytes({".cargo_vcs_info.json": COMMIT.encode(), "src/lib.rs": b"a"})
    fake.put("/api/v1/crates/demo/1.0.0", {"version": {"checksum": "0" * 64}})
    fake.put("/api/v1/crates/demo/1.0.0/download", repacked)
    assert rp.crate_state("demo", "1.0.0", regs, tmp_path).state == rp.SAME
    # A matching vcs file list or commit is not enough: one differing file refuses.
    changed = crate_bytes({"src/lib.rs": b"CHANGED", ".cargo_vcs_info.json": COMMIT.encode()})
    fake.put("/api/v1/crates/demo/1.0.0/download", changed)
    assert rp.crate_state("demo", "1.0.0", regs, tmp_path).state == rp.OTHER


# ---------------------------------------------------------------- PyPI

def pypi_meta(files: dict[str, str]) -> dict:
    return {"urls": [{"filename": f, "digests": {"sha256": d}} for f, d in files.items()]}


def write_files(tmp_path: Path, files: dict[str, bytes]) -> dict[str, str]:
    for name, data in files.items():
        (tmp_path / name).write_bytes(data)
    return {n: hashlib.sha256(d).hexdigest() for n, d in files.items()}


def test_pypi_states(fake, regs, tmp_path):
    files = {"demo-1.0.0.tar.gz": b"sdist", "demo-1.0.0-py3-none-any.whl": b"wheel"}
    digests = write_files(tmp_path, files)
    assert rp.pypi_state("demo", "1.0.0", regs, tmp_path, COMMIT).state == rp.ABSENT
    fake.put("/pypi/demo/1.0.0/json", pypi_meta(digests))
    assert rp.pypi_state("demo", "1.0.0", regs, tmp_path, COMMIT).state == rp.SAME
    assert rp.pypi_state("demo", "1.0.0", regs, None, COMMIT).state == rp.UNVERIFIED
    # A partial upload: the wheel is there, the sdist is not.
    fake.put("/pypi/demo/1.0.0/json", pypi_meta({"demo-1.0.0-py3-none-any.whl": digests["demo-1.0.0-py3-none-any.whl"]}))
    partial = rp.pypi_state("demo", "1.0.0", regs, tmp_path, COMMIT)
    assert partial.state == rp.PARTIAL and partial.action == "upload-missing" and "tar.gz" in partial.detail
    # A file that differs is refused unless a verified attestation names this commit.
    fake.put("/pypi/demo/1.0.0/json", pypi_meta({**digests, "demo-1.0.0.tar.gz": "0" * 64}))
    assert rp.pypi_state("demo", "1.0.0", regs, tmp_path, COMMIT).state == rp.OTHER
    assert rp.pypi_state("demo", "1.0.0", regs, tmp_path, COMMIT, attested=lambda n, v, f, d, c: c == COMMIT).state == rp.SAME
    assert rp.pypi_state("demo", "1.0.0", regs, tmp_path, OTHER, attested=lambda n, v, f, d, c: c == COMMIT).state == rp.OTHER
    # A file PyPI holds that the rebuild lacks is not ours.
    fake.put("/pypi/demo/1.0.0/json", pypi_meta({**digests, "extra.whl": "1" * 64}))
    assert rp.pypi_state("demo", "1.0.0", regs, tmp_path, COMMIT).state == rp.OTHER


# ---------------------------------------------------------------- npm

def test_npm_states(fake, regs, tmp_path):
    assert rp.npm_state("@org/demo", "1.0.0", regs, None, COMMIT).state == rp.ABSENT
    tgz = b"tarball"
    (tmp_path / "demo-1.0.0.tgz").write_bytes(tgz)
    integrity = "sha512-" + base64.b64encode(hashlib.sha512(tgz).digest()).decode()
    fake.put("/@org%2Fdemo/1.0.0", {"dist": {"integrity": integrity}, "gitHead": COMMIT})
    assert rp.npm_state("@org/demo", "1.0.0", regs, tmp_path, COMMIT).state == rp.SAME
    assert rp.npm_state("@org/demo", "1.0.0", regs, None, COMMIT).state == rp.UNVERIFIED
    # gitHead alone never stands for the tarball: an integrity difference is refused whatever gitHead says.
    fake.put("/@org%2Fdemo/1.0.0", {"dist": {"integrity": "sha512-xx"}, "gitHead": COMMIT})
    assert rp.npm_state("@org/demo", "1.0.0", regs, tmp_path, COMMIT).state == rp.OTHER
    fake.put("/@org%2Fdemo/1.0.0", {"dist": {"integrity": integrity}, "gitHead": OTHER})
    assert rp.npm_state("@org/demo", "1.0.0", regs, tmp_path, COMMIT).state == rp.OTHER


# ---------------------------------------------------------------- GitHub release and Go tag

def put_releases(fake, releases: list[dict]) -> None:
    """The list route, drafts included, with the page after the last empty."""
    fake.put("/repos/o/r/releases?per_page=100&page=1", releases)
    fake.put("/repos/o/r/releases?per_page=100&page=2", [])


def test_github_release_states(fake, regs, tmp_path):
    tag = "actionstate/v1.0.0"
    with pytest.raises(rp.PlanError):  # an unreadable list is never "no such release"
        rp.github_release_state("rel", "o/r", tag, regs, tmp_path)
    put_releases(fake, [])
    assert rp.github_release_state("rel", "o/r", tag, regs, tmp_path).state == rp.ABSENT
    put_releases(fake, [{"tag_name": "other", "draft": False}, {"tag_name": tag, "draft": True, "assets": []}])
    draft = rp.github_release_state("rel", "o/r", tag, regs, tmp_path)  # a draft is found by the list, never by tag
    assert draft.state == rp.DRAFT and draft.action == "finish"
    (tmp_path / "tool").write_bytes(b"tool")
    tool = hashlib.sha256(b"tool").hexdigest()
    (tmp_path / "SHA256SUMS").write_text(f"{tool}  tool\n{'2' * 64}  tool.sigstore.json\n")
    final = {"tag_name": tag, "draft": False, "assets": [{"name": "tool", "digest": "sha256:" + tool},
                                                        {"name": "tool.sigstore.json", "digest": "sha256:" + "9" * 64}]}
    put_releases(fake, [final])
    ok = lambda t, c, files: t == tag and c == COMMIT and bool(files)
    assert rp.github_release_state("rel", "o/r", tag, regs, tmp_path, ok, COMMIT).state == rp.SAME  # bundles are not compared
    # Matching bytes are not enough: the attestations must be verified (the default verifier is none).
    assert rp.github_release_state("rel", "o/r", tag, regs, tmp_path).state == rp.UNVERIFIED
    assert rp.github_release_state("rel", "o/r", tag, regs, tmp_path, ok, OTHER).state == rp.UNVERIFIED
    assert rp.github_release_state("rel", "o/r", tag, regs, None).state == rp.UNVERIFIED
    (tmp_path / "SHA256SUMS").write_text("")  # an empty list compares nothing
    assert rp.github_release_state("rel", "o/r", tag, regs, tmp_path, ok, COMMIT).state == rp.UNVERIFIED
    (tmp_path / "SHA256SUMS").write_text(f"{tool}  tool\n")
    extra = {**final, "assets": [*final["assets"], {"name": "engine", "digest": "sha256:" + "7" * 64}]}
    put_releases(fake, [{**final, "assets": [*final["assets"], {"name": "pairing.json", "digest": "sha256:" + "8" * 64}]}])
    assert rp.github_release_state("rel", "o/r", tag, regs, tmp_path, ok, COMMIT).state == rp.SAME  # generated in phase 4
    put_releases(fake, [extra])  # an incomplete rebuild list: the release holds an asset the rebuild lacks
    assert rp.github_release_state("rel", "o/r", tag, regs, tmp_path, ok, COMMIT).state == rp.OTHER
    put_releases(fake, [{**final, "assets": [{"name": "tool", "digest": "sha256:" + "5" * 64}]}])
    assert rp.github_release_state("rel", "o/r", tag, regs, tmp_path, ok, COMMIT).state == rp.OTHER
    # The file the attestation is checked on must be the one SHA256SUMS and the release name.
    put_releases(fake, [final])
    (tmp_path / "tool").write_bytes(b"swapped")
    assert rp.github_release_state("rel", "o/r", tag, regs, tmp_path, ok, COMMIT).state == rp.UNVERIFIED
    (tmp_path / "tool").unlink()
    assert rp.github_release_state("rel", "o/r", tag, regs, tmp_path, ok, COMMIT).state == rp.UNVERIFIED


def git_repo(tmp_path: Path) -> tuple[Path, str]:
    run = lambda *a: subprocess.run(["git", *a], cwd=tmp_path, check=True, capture_output=True, text=True).stdout.strip()
    run("init", "-q", "-b", "main")
    run("-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "one")
    first = run("rev-parse", "HEAD")
    run("-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "two")
    return tmp_path, first


def test_go_tag_states(tmp_path):
    repo, first = git_repo(tmp_path)
    head = subprocess.run(["git", "rev-parse", "HEAD"], cwd=repo, capture_output=True, text=True, check=False).stdout.strip()
    assert rp.go_tag_state("m", repo, "m/go/v1.0.0", head).state == rp.ABSENT
    subprocess.run(["git", "tag", "m/go/v1.0.0", head], cwd=repo, check=True)
    assert rp.go_tag_state("m", repo, "m/go/v1.0.0", head).state == rp.SAME
    other = rp.go_tag_state("m", repo, "m/go/v1.0.0", first)  # the tag is on another commit: refuse, never move
    assert other.state == rp.OTHER and other.action == "refuse"


def test_actions():
    assert {s: rp.ACTION[s] for s in rp.ACTION} == {
        rp.ABSENT: "publish", rp.SAME: "skip", rp.DRAFT: "finish", rp.PARTIAL: "upload-missing",
        rp.OTHER: "refuse", rp.UNVERIFIED: "refuse"}


def test_a_registry_outage_is_not_absent(regs):
    with pytest.raises(rp.PlanError):
        rp.fetch("http://127.0.0.1:9/never")  # connection refused must not read as 404


# ---------------------------------------------------------------- interruption and resume (2.4)

def test_interruption_after_each_package_then_rerun_from_the_same_commit(fake, regs, tmp_path):
    """A release stopped after package k is re-run: the packages up to k are skipped, the rest publish;
    one published from another commit refuses; with no rebuilt artifacts nothing existing is skipped."""
    packages = {
        "crates/a": {"kind": "cargo", "name": "a", "manifest": "x", "tag_prefix": "crates/a-v", "company": True},
        "engine/python": {"kind": "python", "name": "b", "manifest": "x", "tag_prefix": "b/v", "workflow": "publish-python.yml", "company": True},
        "ts": {"kind": "npm", "name": "c", "manifest": "x", "tag_prefix": "c/v", "company": True},
    }
    crate = crate_bytes({"src/lib.rs": b"a"})
    (tmp_path / "crates_a").mkdir()
    (tmp_path / "crates_a" / "a-1.0.0.crate").write_bytes(crate)
    (tmp_path / "engine_python").mkdir()
    digests = write_files(tmp_path / "engine_python", {"b-1.0.0.tar.gz": b"s", "b-1.0.0-py3-none-any.whl": b"w"})
    (tmp_path / "ts").mkdir()
    (tmp_path / "ts" / "c-1.0.0.tgz").write_bytes(b"t")
    integrity = "sha512-" + base64.b64encode(hashlib.sha512(b"t").digest()).decode()
    publish = [
        lambda: fake.put("/api/v1/crates/a/1.0.0", {"version": {"checksum": hashlib.sha256(crate).hexdigest()}}),
        lambda: fake.put("/pypi/b/1.0.0/json", pypi_meta(digests)),
        lambda: fake.put("/c/1.0.0", {"dist": {"integrity": integrity}, "gitHead": COMMIT}),
    ]
    names = list(packages)
    for k in range(len(names) + 1):
        fake.routes.clear()
        for fn in publish[:k]:
            fn()
        states = rp.package_states(tmp_path, packages, "1.0.0", COMMIT, regs, tmp_path)
        assert [s.action for s in states] == ["skip"] * k + ["publish"] * (len(names) - k)
        # The same run with no rebuilt artifacts: nothing that exists is skipped on trust.
        blind = rp.package_states(tmp_path, packages, "1.0.0", COMMIT, regs, None)
        assert [s.action for s in blind] == ["refuse"] * k + ["publish"] * (len(names) - k)
    # One package published from another commit refuses the whole run's plan for that package.
    fake.routes.clear()
    publish[0]()
    fake.put("/pypi/b/1.0.0/json", pypi_meta({**digests, "b-1.0.0.tar.gz": "0" * 64}))
    states = rp.package_states(tmp_path, packages, "1.0.0", COMMIT, regs, tmp_path)
    assert [s.action for s in states] == ["skip", "refuse", "publish"]


def test_pypi_invalid_metadata_and_incomplete_rebuild(fake, regs, tmp_path):
    fake.put("/pypi/demo/1.0.0/json", {"info": {}})  # 200 without a file list is not "absent"
    with pytest.raises(rp.PlanError):
        rp.pypi_state("demo", "1.0.0", regs, tmp_path, COMMIT)
    fake.put("/pypi/demo/1.0.0/json", pypi_meta({"demo-1.0.0-py3-none-any.whl": "1" * 64}))
    (tmp_path / "demo-1.0.0-py3-none-any.whl").write_bytes(b"x")  # a rebuild with only the wheel
    assert rp.pypi_state("demo", "1.0.0", regs, tmp_path, COMMIT).state == rp.UNVERIFIED


def test_go_requires_reads_tabs_and_single_line_requires():
    text = "module m\nrequire\tgithub.com/a/b v1.0.0\nrequire (\n\tgithub.com/c/d v2.0.0 // indirect\n)\n"
    assert rp.go_requires(text) == [("github.com/a/b", "v1.0.0"), ("github.com/c/d", "v2.0.0")]


# ---------------------------------------------------------------- the real attestation verifiers

REPO = "action-state-group/actionstate"
FILE = "demo-1.0.0.tar.gz"
DIGEST = "d" * 64


def der(tag: int, body: bytes) -> bytes:
    n = len(body)
    length = bytes([n]) if n < 0x80 else bytes([0x81, n]) if n < 0x100 else bytes([0x82, n >> 8, n & 0xFF])
    return bytes([tag]) + length + body


def certificate_with(commit: str, critical: bool = False) -> bytes:
    """A DER blob holding Fulcio's source-digest extension the way a certificate does (the rest is filler)."""
    ext = rp.SOURCE_DIGEST_OID + (b"\x01\x01\xff" if critical else b"") + der(0x04, der(0x0C, commit.encode()))
    return der(0x30, b"\x30\x03\x02\x01\x01" + der(0x30, ext))


def provenance(file=FILE, digest=DIGEST, commit=COMMIT, repository=REPO, workflow="publish-python.yml", critical=False) -> dict:
    statement = {"_type": "https://in-toto.io/Statement/v1", "subject": [{"name": file, "digest": {"sha256": digest}}]}
    return {"version": 1, "attestation_bundles": [{
        "publisher": {"kind": "GitHub", "repository": repository, "workflow": workflow},
        "attestations": [{"version": 1,
                          "verification_material": {"certificate": base64.b64encode(certificate_with(commit, critical)).decode()},
                          "envelope": {"statement": base64.b64encode(json.dumps(statement).encode()).decode()}}]}]}


def encode_oid(dotted: str) -> bytes:
    arcs = [int(a) for a in dotted.split(".")]
    body = bytes([arcs[0] * 40 + arcs[1]])
    for arc in arcs[2:]:
        parts = [arc & 0x7F]
        arc >>= 7
        while arc:
            parts.append(0x80 | (arc & 0x7F))
            arc >>= 7
        body += bytes(reversed(parts))
    return der(0x06, body)


def test_the_source_digest_oid_is_fulcio_s_1_3_6_1_4_1_57264_1_13():
    assert rp.SOURCE_DIGEST_OID == encode_oid("1.3.6.1.4.1.57264.1.13")


def test_certificate_source_digest_is_read_with_and_without_a_critical_flag():
    assert rp.certificate_source_digest(certificate_with(COMMIT)) == COMMIT
    assert rp.certificate_source_digest(certificate_with(COMMIT, critical=True)) == COMMIT
    assert rp.certificate_source_digest(b"\x30\x00") is None
    assert rp.certificate_source_digest(rp.SOURCE_DIGEST_OID) is None  # truncated


def match(**kw) -> bool:
    commit = kw.pop("expect_commit", COMMIT)
    return rp.pypi_provenance_matches(provenance(**kw), FILE, DIGEST, commit, REPO, "publish-python.yml")


def test_pypi_provenance_matches_only_the_file_repository_workflow_and_commit():
    assert match()
    assert not match(file="other.tar.gz")  # wrong subject name
    assert not match(digest="e" * 64)  # wrong digest
    assert not match(repository="someone/else")  # other repository
    assert not match(workflow="evil.yml")  # other workflow
    assert not match(expect_commit=OTHER)  # other commit
    assert not rp.pypi_provenance_matches({}, FILE, DIGEST, COMMIT, REPO, "publish-python.yml")  # no bundles
    bad = provenance()
    bad["attestation_bundles"][0]["attestations"][0]["envelope"]["statement"] = "!!"
    assert not rp.pypi_provenance_matches(bad, FILE, DIGEST, COMMIT, REPO, "publish-python.yml")


def test_malformed_provenance_is_a_refusal_not_a_crash():
    for bad in ([], {"attestation_bundles": [None]}, {"attestation_bundles": [{"publisher": []}]},
                {"attestation_bundles": [{"publisher": {"kind": "GitHub", "repository": REPO, "workflow": "publish-python.yml"},
                                          "attestations": [None]}]}, {"attestation_bundles": "x"}):
        assert rp.pypi_provenance_matches(bad, FILE, DIGEST, COMMIT, REPO, "publish-python.yml") is False


def test_pypi_verifier_fetches_the_published_files_provenance_and_runs_the_signature_check(fake, regs):
    route = f"/integrity/demo/1.0.0/{FILE}/provenance"
    commands: list[list[str]] = []

    shown: list[bytes] = []

    def run(cmd):
        commands.append(cmd)
        shown.append(Path(cmd[cmd.index("--provenance-file") + 1]).read_bytes())  # read before the temp directory goes
        return 0

    verify = rp.pypi_verifier(regs, REPO, "publish-python.yml", run)
    assert verify("demo", "1.0.0", FILE, DIGEST, COMMIT) is False  # PyPI serves none: refused
    assert commands == []
    fake.put(route, provenance())
    assert verify("demo", "1.0.0", FILE, DIGEST, COMMIT) is True
    cmd = commands[0]
    assert cmd[:4] == ["pypi-attestations", "verify", "pypi", "--repository"] and f"pypi:{FILE}" in cmd
    assert shown[0] == fake.routes[route]  # the signature is checked on the very provenance that was matched
    assert verify("demo", "1.0.0", FILE, DIGEST, OTHER) is False  # same file, another commit
    fake.put(route, b"not json")
    assert verify("demo", "1.0.0", FILE, DIGEST, COMMIT) is False
    fake.put(route, provenance())
    assert rp.pypi_verifier(regs, REPO, "publish-python.yml", lambda c: 1)("demo", "1.0.0", FILE, DIGEST, COMMIT) is False  # bad signature


def test_a_missing_tool_refuses():
    assert rp.run_command(["no-such-tool-for-the-release-plan"]) == 127


def test_release_verifier_checks_signer_tag_and_commit_of_every_asset(tmp_path):
    seen: list[list[str]] = []
    files = [tmp_path / "a", tmp_path / "b"]
    wf = ".github/workflows/release.yml"
    verify = rp.release_verifier(REPO, wf, (), lambda c: seen.append(c) or 0)
    assert verify("actionstate/v1.0.0", COMMIT, files)
    assert len(seen) == 2
    cmd = seen[0]
    assert cmd[:3] == ["gh", "attestation", "verify"]
    assert cmd[cmd.index("--repo") + 1] == REPO
    assert cmd[cmd.index("--signer-workflow") + 1] == f"{REPO}/.github/workflows/release.yml"
    assert cmd[cmd.index("--source-ref") + 1] == "refs/tags/actionstate/v1.0.0"  # the same commit under another tag refuses
    assert cmd[cmd.index("--source-digest") + 1] == COMMIT
    assert not rp.release_verifier(REPO, wf, (), lambda c: 1)("t", COMMIT, files)  # a failing asset
    # Upstream binaries (the core's, capsule-cli's) keep their own attestation: only this repository's assets are checked here.
    seen.clear()
    mixed = [tmp_path / "capsulectl-book-1.0.0-linux", tmp_path / "capsulectl-v0.1.21-linux-amd64"]
    upstream = tuple(rp.company(rp.load_packages(REPO_ROOT))["launchers"]["upstream_patterns"])  # the real patterns
    assert rp.release_verifier(REPO, wf, ("capsulectl-book-",), lambda c: seen.append(c) or 0, upstream)("t", COMMIT, mixed)
    assert len(seen) == 1 and seen[0][3].endswith("capsulectl-book-1.0.0-linux")
    assert not rp.release_verifier(REPO, wf, ("capsulectl-book-",), lambda c: 0, upstream)("t", COMMIT, [mixed[1]])  # nothing of ours
    name = "capsulectl-v0.1.22-darwin-arm64"
    assert rp.release_verifier(REPO, wf, ("capsulectl-book-",), lambda c: 0, upstream)("t", COMMIT, [mixed[0], tmp_path / name])
    # every launcher is built here (#1917), capsule-cli's former result and presentation included: attested as ours
    ours = tuple(rp.company(rp.load_packages(REPO_ROOT))["launchers"]["attested_prefixes"])
    built = [tmp_path / f"capsulectl-{n}-v1.2.3-linux-amd64" for n in ("contract", "discover", "map", "settlement", "judge", "calibration", "presentation", "result")]
    seen.clear()
    assert rp.release_verifier(REPO, wf, ours, lambda c: seen.append(c) or 0, upstream)("t", COMMIT, built)
    assert [c[3] for c in seen] == [str(f) for f in built]
    for name in ("capsulectl-1junk", "capsulectl-v0.1.22-linux-amd64.exe", "capsulectl-result-v0.1.21-linux-arm64", "xcapsulectl-v0.1.22-linux-amd64"):
        assert not rp.release_verifier(REPO, wf, ("capsulectl-book-",), lambda c: 0, upstream)("t", COMMIT, [mixed[0], tmp_path / name])
    unknown = [*mixed, tmp_path / "surprise.bin"]  # an asset neither ours nor a known upstream one refuses
    assert not rp.release_verifier(REPO, wf, ("capsulectl-book-",), lambda c: 0, upstream)("t", COMMIT, unknown)
    assert not verify("t", COMMIT, [])  # nothing to verify is not a pass


def test_the_default_wiring_runs_the_real_tools(fake, regs, tmp_path, monkeypatch):
    """No injected verifier: a differing PyPI file and a final release go through pypi-attestations and gh."""
    ran: list[list[str]] = []
    monkeypatch.setattr(rp, "run_command", lambda cmd: ran.append(cmd) or 0)
    packages = {
        "py": {"kind": "python", "name": "b", "manifest": "x", "tag_prefix": "py/v", "workflow": "publish-python.yml", "company": True},
        "launchers": {"kind": "release", "repo": REPO, "tag_prefix": "actionstate/v", "workflow": "release.yml", "company": True,
                      "attested_prefixes": ["capsulectl-book-"]},
    }
    (tmp_path / "py").mkdir()
    write_files(tmp_path / "py", {"b-1.0.0.tar.gz": b"s", "b-1.0.0-py3-none-any.whl": b"w"})
    sdist = "b-1.0.0.tar.gz"
    listed = {sdist: "0" * 64, "b-1.0.0-py3-none-any.whl": hashlib.sha256(b"w").hexdigest()}
    fake.put("/pypi/b/1.0.0/json", pypi_meta(listed))
    fake.put(f"/integrity/b/1.0.0/{sdist}/provenance", provenance(file=sdist, digest="0" * 64))
    (tmp_path / "launchers").mkdir()
    (tmp_path / "launchers" / "capsulectl-book-1.0.0-linux").write_bytes(b"book")
    book = hashlib.sha256(b"book").hexdigest()
    (tmp_path / "launchers" / "SHA256SUMS").write_text(f"{book}  capsulectl-book-1.0.0-linux\n")
    fake.put(f"/repos/{REPO}/releases?per_page=100&page=1", [{
        "tag_name": "actionstate/v1.0.0", "draft": False, "assets": [{"name": "capsulectl-book-1.0.0-linux", "digest": "sha256:" + book}]}])
    fake.put(f"/repos/{REPO}/releases?per_page=100&page=2", [])
    states = rp.package_states(tmp_path, packages, "1.0.0", COMMIT, regs, tmp_path)
    assert [s.state for s in states] == [rp.SAME, rp.SAME]
    verbs = [c[:3] for c in ran]
    assert ["pypi-attestations", "verify", "pypi"] in verbs and ["gh", "attestation", "verify"] in verbs
    pypi_cmd = next(c for c in ran if c[0] == "pypi-attestations")
    assert f"pypi:{sdist}" in pypi_cmd
    # The same flow with a failing tool refuses both.
    monkeypatch.setattr(rp, "run_command", lambda cmd: 1)
    assert [s.state for s in rp.package_states(tmp_path, packages, "1.0.0", COMMIT, regs, tmp_path)] == [rp.OTHER, rp.UNVERIFIED]


def test_package_states_uses_the_real_verifiers_by_default(fake, regs, tmp_path):
    """With no injected verifier a differing PyPI file and a final release are refused, never accepted."""
    packages = {"py": {"kind": "python", "name": "b", "manifest": "x", "tag_prefix": "py/v", "workflow": "publish-python.yml", "company": True}}
    (tmp_path / "py").mkdir()
    write_files(tmp_path / "py", {"b-1.0.0.tar.gz": b"s", "b-1.0.0-py3-none-any.whl": b"w"})
    fake.put("/pypi/b/1.0.0/json", pypi_meta({"b-1.0.0.tar.gz": "0" * 64, "b-1.0.0-py3-none-any.whl": hashlib.sha256(b"w").hexdigest()}))
    [state] = rp.package_states(tmp_path, packages, "1.0.0", COMMIT, regs, tmp_path)
    assert state.state == rp.OTHER and "attestation" in state.detail  # PyPI serves no provenance


# ---------------------------------------------------------------- tree checks

GOMOD_PLUGIN = """module github.com/action-state-group/actionstate/plugin/go

go 1.27

require (
\tgithub.com/action-state-group/capsule-evidence/capsulectl v0.1.21
\tgithub.com/action-state-group/capsule-cli v0.1.20
\tgithub.com/action-state-group/actionstate/deal/go v0.3.0
\tgithub.com/action-state-group/actionstate/internal/plugin v0.0.0-20261221030213-2f1866c76af9
)
"""


@pytest.fixture
def tree(tmp_path):
    (tmp_path / "plugin/go").mkdir(parents=True)
    (tmp_path / "plugin/go/go.mod").write_text(GOMOD_PLUGIN)
    (tmp_path / "deal/go").mkdir(parents=True)
    (tmp_path / "deal/go/go.mod").write_text("module github.com/action-state-group/actionstate/deal/go\n")
    (tmp_path / "internal/plugin").mkdir(parents=True)
    (tmp_path / "internal/plugin/go.mod").write_text("module github.com/action-state-group/actionstate/internal/plugin\n")
    (tmp_path / "eng").mkdir()
    (tmp_path / "eng/pyproject.toml").write_text('[project]\nname = "e"\nversion = "0.5.0"\n')
    (tmp_path / "ts").mkdir()
    (tmp_path / "ts/package.json").write_text('{"name": "t", "version": "0.5.0"}\n')
    (tmp_path / "old").mkdir()
    (tmp_path / "old/pyproject.toml").write_text('[project]\nname = "o"\nversion = "0.1.0"\n')
    packages = {
        "plugin/go": {"kind": "go", "path": "plugin/go", "tag_prefix": "plugin/go/v", "company": True, "core_pin": True},
        "deal/go": {"kind": "go", "path": "deal/go", "tag_prefix": "deal/go/v", "company": True},
        "internal/plugin": {"kind": "go", "path": "internal/plugin", "unpublished": True,
                            "allowed_pins": ["2f1866c76af9"]},
        "eng": {"kind": "python", "name": "e", "manifest": "eng/pyproject.toml", "tag_prefix": "eng/v", "company": True},
        "ts": {"kind": "npm", "name": "t", "manifest": "ts/package.json", "tag_prefix": "ts/v", "company": True},
        "old": {"kind": "python", "name": "o", "manifest": "old/pyproject.toml", "tag_prefix": "old/v", "deprecate": True},
    }
    (tmp_path / ".github").mkdir()
    (tmp_path / ".github/company-packages.json").write_text(json.dumps(packages))
    subprocess.run(["git", "init", "-q", "-b", "main"], cwd=tmp_path, check=True)
    subprocess.run(["git", "add", "-A"], cwd=tmp_path, check=True)
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "x"], cwd=tmp_path, check=True)
    return tmp_path


def test_candidate_is_the_next_minor_and_refuses_a_manifest_at_or_above(tree):
    packages = rp.load_packages(tree)
    assert rp.candidate_version(tree, packages) == "0.6.0"
    assert rp.check_candidate(tree, packages, "0.6.0") == []
    assert rp.check_candidate(tree, packages, "0.5.0")  # a company manifest is already at 0.5.0


def test_versions_every_company_manifest_equals_v(tree):
    packages = rp.load_packages(tree)
    assert rp.check_versions(tree, packages, "0.5.0", None, None) == []
    problems = rp.check_versions(tree, packages, "0.6.0", None, None)
    assert len(problems) == 2 and any("eng" in p for p in problems)


def test_rehearsal_checks_only_the_named_packages_in_their_own_prerelease_form(tree):
    packages = rp.load_packages(tree)
    (tree / "eng/pyproject.toml").write_text('[project]\nname = "e"\nversion = "0.6.0rc1"\n')
    assert rp.check_versions(tree, packages, "0.6.0", ["eng"], 1) == []
    assert rp.expected_version("npm", "0.6.0", 1) == "0.6.0-rc.1"
    assert rp.check_versions(tree, packages, "0.6.0", ["ts"], 1)  # the npm manifest is not at its rc form


def test_v_must_not_equal_the_core(tree):
    packages = rp.load_packages(tree)
    assert rp.check_not_core(tree, packages, "0.1.21")
    assert rp.check_not_core(tree, packages, "0.5.0") == []


def test_v_must_not_be_any_core_releases_number(fake, regs):
    assert rp.check_not_a_core_tag("0.47.0", regs) == []
    ref = "refs/tags/capsulectl/v0.1.18"
    fake.put("/repos/action-state-group/capsule-evidence/git/ref/tags/capsulectl/v0.1.18", {"ref": ref})
    problems = rp.check_not_a_core_tag("0.1.18", regs)  # an older core than the one embedded
    assert len(problems) == 1 and "capsulectl/v0.1.18" in problems[0]


def test_go_replace_and_sibling_pins(tree, monkeypatch):
    monkeypatch.setattr(rp, "check_pseudo", lambda *a: [])
    packages = rp.load_packages(tree)
    published = {"deal/go/v0.3.0"}
    assert rp.check_go(tree, packages, lambda t: t in published) == []
    assert any("not a published tag" in p for p in rp.check_go(tree, packages, lambda t: False))
    (tree / "plugin/go/go.mod").write_text(GOMOD_PLUGIN + "\nreplace github.com/x/y => ../y\n")
    assert any("replace" in p for p in rp.check_go(tree, packages, lambda t: t in published))
    (tree / "plugin/go/go.mod").write_text(GOMOD_PLUGIN.replace("2f1866c76af9", "deadbeef0000"))
    assert any("allowed_pins" in p for p in rp.check_go(tree, packages, lambda t: t in published))


def test_core_and_cli_pins_must_be_published_releases(tree, fake, regs):
    packages = rp.load_packages(tree)
    assert len(rp.check_pins_published(tree, packages, regs)) == 2
    fake.put("/repos/action-state-group/capsule-evidence/releases/tags/capsulectl%2Fv0.1.21", {"draft": False})
    fake.put("/repos/action-state-group/capsule-cli/releases/tags/v0.1.20", {"draft": True})  # a draft is not published
    problems = rp.check_pins_published(tree, packages, regs)
    assert len(problems) == 1 and "capsule-cli" in problems[0]
    fake.put("/repos/action-state-group/capsule-cli/releases/tags/v0.1.20", {"draft": False})
    assert rp.check_pins_published(tree, packages, regs) == []


def test_unpublished_and_deprecate_entries_must_not_change(tree):
    packages = rp.load_packages(tree)
    assert rp.check_untouched(tree, packages, "HEAD") == []
    (tree / "old/pyproject.toml").write_text('[project]\nname = "o"\nversion = "0.2.0"\n')
    assert any("old" in p for p in rp.check_untouched(tree, packages, "HEAD"))


def test_completeness_every_manifest_is_listed(tree):
    packages = rp.load_packages(tree)
    assert rp.check_complete(tree, packages) == []
    (tree / "stray").mkdir()
    (tree / "stray/go.mod").write_text("module stray\n")
    subprocess.run(["git", "add", "stray/go.mod"], cwd=tree, check=True)
    assert any("stray/go.mod" in p for p in rp.check_complete(tree, packages))


def test_a_module_not_yet_renamed_is_found_at_its_old_directory(tmp_path):
    (tmp_path / "capsulectl").mkdir()
    (tmp_path / "capsulectl/go.mod").write_text("module m\n")
    entry = {"kind": "go", "path": "plugin/go", "was": "capsulectl"}
    assert rp.entry_dir(tmp_path, entry) == tmp_path / "capsulectl"
    with pytest.raises(rp.PlanError):
        rp.entry_dir(tmp_path, {"kind": "go", "path": "nowhere"})


def test_main_ancestry_only_in_release_mode(tree):
    head = subprocess.run(["git", "rev-parse", "HEAD"], cwd=tree, capture_output=True, text=True, check=False).stdout.strip()
    assert rp.check_main(tree, head, "main") == []
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "y"], cwd=tree, check=True)
    assert rp.check_main(tree, "HEAD", "HEAD~1")  # not an ancestor of the older commit


def test_pseudo_pins_match_an_allowed_commit_exactly(tree):
    packages = rp.load_packages(tree)
    published = {"deal/go/v0.3.0"}
    # An allowed commit shorter than 12 characters, or empty, matches nothing.
    for allowed in ([], [""], ["2f1866"]):
        packages["internal/plugin"]["allowed_pins"] = allowed
        assert any("allowed_pins" in p for p in rp.check_go(tree, packages, lambda t: t in published))


def test_pseudo_pins_must_be_on_main_with_the_commit_s_own_time(tree):
    head = subprocess.run(["git", "rev-parse", "HEAD"], cwd=tree, capture_output=True, text=True, check=True).stdout.strip()
    stamp = rp.commit_time(tree, head)
    assert stamp and len(stamp) == 14
    good = f"v0.0.0-{stamp}-{head[:12]}"
    assert rp.check_pseudo(tree, "n", "m", good, stamp, head[:12], "main") == []
    wrong_time = f"v0.0.0-20200101000000-{head[:12]}"
    assert any("timestamp" in p for p in rp.check_pseudo(tree, "n", "m", wrong_time, "20200101000000", head[:12], "main"))
    assert any("no main ref" in p for p in rp.check_pseudo(tree, "n", "m", good, stamp, head[:12], None))  # never skipped
    assert any("not on" in p for p in rp.check_pseudo(tree, "n", "m", good.replace(head[:12], "0" * 12), stamp, "0" * 12, "main"))


def test_a_removed_core_pin_fails_and_a_removed_cli_pin_does_not(tree, fake, regs):
    packages = rp.load_packages(tree)
    (tree / "plugin/go/go.mod").write_text(GOMOD_PLUGIN.replace("\tgithub.com/action-state-group/capsule-cli v0.1.20\n", ""))
    assert not any("capsule-cli" in p for p in rp.check_pins_published(tree, packages, regs))  # all launchers are built here now
    (tree / "plugin/go/go.mod").write_text(GOMOD_PLUGIN.replace("\tgithub.com/action-state-group/capsule-evidence/capsulectl", "\tgithub.com/example/other"))
    assert any("capsule-evidence/capsulectl" in p for p in rp.check_pins_published(tree, packages, regs))


def test_a_half_renamed_module_is_refused(tmp_path):
    for d in ("capsulectl", "plugin/go"):
        (tmp_path / d).mkdir(parents=True)
        (tmp_path / d / "go.mod").write_text("module m\n")
    with pytest.raises(rp.PlanError):
        rp.entry_dir(tmp_path, {"kind": "go", "path": "plugin/go", "was": "capsulectl"})


def test_an_invalid_base_is_not_a_new_file(tree):
    packages = rp.load_packages(tree)
    assert rp.check_untouched(tree, packages, "no-such-ref") == ["base 'no-such-ref' is not a commit"]


# ---------------------------------------------------------------- the CLI

@pytest.fixture
def mini(tmp_path):
    """A repository with two company packages and no Go module, for the command-line runs."""
    (tmp_path / "rust/a").mkdir(parents=True)
    (tmp_path / "rust/a/Cargo.toml").write_text('[package]\nname = "a"\nversion = "1.0.0"\n')
    (tmp_path / "py").mkdir()
    (tmp_path / "py/pyproject.toml").write_text('[project]\nname = "b"\nversion = "1.0.0"\n')
    packages = {
        "crates/a": {"kind": "cargo", "name": "a", "manifest": "rust/a/Cargo.toml", "tag_prefix": "crates/a-v", "company": True},
        "py": {"kind": "python", "name": "b", "manifest": "py/pyproject.toml", "tag_prefix": "py/v", "workflow": "publish-python.yml", "company": True,
               "rehearsable": True},
    }
    (tmp_path / ".github").mkdir()
    (tmp_path / ".github/company-packages.json").write_text(json.dumps(packages))
    (tmp_path / "docs").mkdir()  # prepare also moves the install pins of the docs
    (tmp_path / "docs/GUIDE.md").write_text("go get github.com/action-state-group/actionstate/report/go@v1.0.0\n")
    subprocess.run(["git", "init", "-q", "-b", "main"], cwd=tmp_path, check=True)
    subprocess.run(["git", "add", "-A"], cwd=tmp_path, check=True)
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "x"], cwd=tmp_path, check=True)
    return tmp_path


def cli(repo: Path, fake: FakeRegistry, *args: str) -> int:
    urls = [f"--{r}-url={fake.url}" for r in ("crates", "pypi", "npm", "github")]
    return rp.main(["--repo", str(repo), "plan", *urls, *args])


def test_cli_rejects_mixed_and_malformed_arguments(mini, fake, capsys):
    assert cli(mini, fake, "--candidate", "--release", "--version", "1.0.0") == 1  # modes are exclusive
    assert cli(mini, fake, "--candidate", "--state") == 1
    assert cli(mini, fake, "--version", "1.0.0", "--state", "--verify") == 1
    assert cli(mini, fake, "--version", "1.0.0", "--verify") == 1  # no --artifacts
    assert cli(mini, fake, "--version", "v1.0.0") == 1
    assert cli(mini, fake, "--version", "1.0.0", "--rehearsal", "typo") == 1  # a typo is not silently skipped
    assert cli(mini, fake, "--version", "1.0.0", "--rehearsal", " ") == 1
    err = capsys.readouterr().err
    assert "exclusive" in err and "not company packages: typo" in err


def test_cli_refuses_a_rehearsal_of_an_unrehearsable_package_and_a_bad_commit(mini, fake, capsys):
    assert cli(mini, fake, "--version", "1.0.0", "--rehearsal", "crates/a") == 1  # a crate is not marked rehearsable
    assert cli(mini, fake, "--candidate", "--commit", "no-such-commit") == 1  # candidate checks the commit too
    err = capsys.readouterr().err
    assert "cannot be rehearsed" in err and "is not a commit" in err


def test_prepare_raises_every_company_manifest_lockfiles_and_the_npm_lock_to_v(mini, capsys):
    (mini / "rust/Cargo.lock").write_text('[[package]]\nname = "a"\nversion = "1.0.0"\n\n[[package]]\nname = "serde"\nversion = "1.0.0"\n')
    (mini / "web").mkdir()
    (mini / "web/package.json").write_text(json.dumps({"name": "w", "version": "1.0.0"}))
    (mini / "web/package-lock.json").write_text(json.dumps({"version": "1.0.0", "packages": {"": {"version": "1.0.0"}}}))
    path = mini / ".github/company-packages.json"
    packages = json.loads(path.read_text())
    packages["crates/a"]["lockfile"] = "rust/Cargo.lock"
    packages["web"] = {"kind": "npm", "name": "w", "manifest": "web/package.json", "tag_prefix": "web/v", "company": True}
    path.write_text(json.dumps(packages))
    assert rp.main(["--repo", str(mini), "prepare", "--version", "1.1.0"]) == 0
    assert "crates/a: 1.0.0 -> 1.1.0" in capsys.readouterr().out
    assert 'version = "1.1.0"' in (mini / "rust/a/Cargo.toml").read_text()
    assert 'version = "1.1.0"' in (mini / "py/pyproject.toml").read_text()
    lock = (mini / "rust/Cargo.lock").read_text()
    assert 'name = "a"\nversion = "1.1.0"' in lock and 'name = "serde"\nversion = "1.0.0"' in lock  # only our crate moves
    assert json.loads((mini / "web/package.json").read_text())["version"] == "1.1.0"
    npm_lock = json.loads((mini / "web/package-lock.json").read_text())
    assert npm_lock["version"] == "1.1.0" and npm_lock["packages"][""]["version"] == "1.1.0"
    assert rp.check_versions(mini, rp.load_packages(mini), "1.1.0", None, None) == []  # what phase 0 would read


def test_prepare_refuses_a_version_not_above_every_manifest_and_a_bad_one(mini, capsys):
    assert rp.main(["--repo", str(mini), "prepare", "--version", "1.0.0"]) == 1  # at, not above, the manifests
    assert rp.main(["--repo", str(mini), "prepare", "--version", "v1.1.0"]) == 1
    assert rp.main(["--repo", str(mini), "prepare", "--version", "1.1"]) == 1
    err = capsys.readouterr().err
    assert "already at or above" in err and "is not major.minor.patch" in err
    assert 'version = "1.0.0"' in (mini / "py/pyproject.toml").read_text()  # nothing was edited


def test_prepare_fails_when_a_lockfile_lacks_the_crate(mini, capsys):
    (mini / "rust/Cargo.lock").write_text('[[package]]\nname = "other"\nversion = "1.0.0"\n')
    path = mini / ".github/company-packages.json"
    packages = json.loads(path.read_text())
    packages["crates/a"]["lockfile"] = "rust/Cargo.lock"
    path.write_text(json.dumps(packages))
    assert rp.main(["--repo", str(mini), "prepare", "--version", "1.1.0"]) == 1
    assert "has no a 1.0.0 entry" in capsys.readouterr().err


def test_the_baseline_is_never_the_release_s_own_tag(mini):
    for tag in ("actionstate/v0.9.0", "actionstate/v1.0.0"):
        subprocess.run(["git", "tag", tag], cwd=mini, check=True)
    assert rp.last_company_tag(mini, "1.0.0") == "actionstate/v0.9.0"
    assert rp.last_company_tag(mini, "0.9.0") == "actionstate/v1.0.0"


def test_pseudo_version_forms():
    for v in ("v0.0.0-20261222031641-de99ebfa76c8", "v1.2.4-0.20261222031641-de99ebfa76c8", "v1.2.4-pre.0.20261222031641-de99ebfa76c8"):
        assert rp.PSEUDO.fullmatch(v) and rp.PSEUDO.fullmatch(v)[1] == "20261222031641" and rp.PSEUDO.fullmatch(v)[2] == "de99ebfa76c8"


def test_a_redirect_is_followed_only_without_a_credential():
    class Redirect(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path == "/to":
                self.send_response(302)
                self.send_header("Location", "/ok")
                self.end_headers()
            else:
                self.send_response(200)
                self.end_headers()
                self.wfile.write(b"cdn")

        def log_message(self, *a):
            pass

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Redirect)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    base = f"http://127.0.0.1:{server.server_address[1]}"
    try:
        assert rp.fetch(f"{base}/to", follow=True) == b"cdn"  # a credential-free download may redirect
        with pytest.raises(rp.PlanError):
            rp.fetch(f"{base}/to")  # by default a 3xx is an error
    finally:
        server.shutdown()


def test_a_redirect_is_not_followed(fake, tmp_path, monkeypatch):
    class Redirect(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            self.send_response(302)
            self.send_header("Location", "http://127.0.0.1:1/x")
            self.end_headers()

        def log_message(self, *a):
            pass

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Redirect)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    try:
        with pytest.raises(rp.PlanError):
            rp.fetch(f"http://127.0.0.1:{server.server_address[1]}/")
    finally:
        server.shutdown()


class FakeRegistryDown:
    url = "http://127.0.0.1:9"


def test_the_plan_runs_the_crate_name_check(mini, fake, capsys):
    path = mini / ".github/company-packages.json"
    packages = json.loads(path.read_text())
    packages["crates/a"]["first_publish_by_owner"] = True
    path.write_text(json.dumps(packages))
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-am", "owner"], cwd=mini, check=True)
    assert cli(mini, fake, "--version", "1.0.0") == 1  # no owner listed: refused even though the name is free
    assert "no `owners`" in capsys.readouterr().err
    # The owner's crates.io login is in the release commit before the owner publishes, so every run below
    # is the same commit and only the registry's answers change.
    packages["crates/a"]["owners"] = ["company-owner"]
    path.write_text(json.dumps(packages))
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-am", "owners"], cwd=mini, check=True)
    assert cli(mini, fake, "--version", "1.0.0") == 0
    assert "crate name a: free on crates.io" in capsys.readouterr().out
    core_tag = "/repos/action-state-group/capsule-evidence/git/ref/tags/capsulectl/v1.0.0"
    fake.put(core_tag, {"ref": "refs/tags/capsulectl/v1.0.0"})  # a core release has this number (#2534 F10)
    assert cli(mini, fake, "--version", "1.0.0") == 1
    assert "core release's number" in capsys.readouterr().err
    del fake.routes[core_tag]
    fake.put("/api/v1/crates/a", {"crate": {}})  # taken by someone else
    fake.put("/api/v1/crates/a/owners", {"users": [{"login": "squatter"}]})
    assert cli(mini, fake, "--version", "1.0.0") == 1
    assert "taken on crates.io" in capsys.readouterr().err
    fake.put("/api/v1/crates/a/owners", {"users": [{"login": "company-owner"}]})  # after the owner's first publish
    assert cli(mini, fake, "--version", "1.0.0") == 0
    assert "already ours" in capsys.readouterr().out
    capsys.readouterr()
    assert cli(mini, FakeRegistryDown(), "--version", "1.0.0") == 1  # the default mode needs crates.io
    assert "/api/v1/crates/" in capsys.readouterr().err
    urls = [f"--{r}-url={fake.url}" for r in ("crates", "pypi", "npm")] + [f"--github-url={FakeRegistryDown.url}"]
    assert rp.main(["--repo", str(mini), "plan", *urls, "--version", "1.0.0"]) == 1  # an unread tag is not an absent one
    assert "git/ref/tags/capsulectl/v1.0.0" in capsys.readouterr().err
    packages["py"]["rehearsable"] = True
    path.write_text(json.dumps(packages))
    (mini / "py/pyproject.toml").write_text('[project]\nname = "b"\nversion = "1.0.0rc1"\n')
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-am", "rc"], cwd=mini, check=True)
    assert cli(mini, FakeRegistryDown(), "--version", "1.0.0", "--rehearsal", "py") == 0  # a rehearsal reaches no crate


def test_this_repositorys_new_crates_pass_phase_0_before_and_after_their_first_publish(fake, regs):
    packages = json.loads((Path(__file__).parent / "company-packages.json").read_text())
    crates = {n: e for n, e in rp.company(packages).items() if e.get("first_publish_by_owner")}
    assert sorted(e["name"] for e in crates.values()) == ["actionstate-deal", "capsule-engine"]
    for published in (False, True):
        if published:  # both exist on crates.io, owned by ethanyzhang
            for entry in crates.values():
                fake.put(f"/api/v1/crates/{entry['name']}", {"crate": {}})
                fake.put(f"/api/v1/crates/{entry['name']}/owners", {"users": [{"login": "ethanyzhang"}]})
        problems, lines = rp.crate_name_problems(packages, regs, "1.0.0", None, "2026-12-22")
        assert problems == [] and len(lines) == 2, problems


def test_a_blocked_company_entry_stops_the_plan_until_the_reason_is_removed(mini, fake, capsys):
    path = mini / ".github/company-packages.json"
    packages = json.loads(path.read_text())
    packages["crates/a"]["blocked"] = "the library rename is not done"
    path.write_text(json.dumps(packages))
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-am", "blocked"], cwd=mini, check=True)
    assert cli(mini, fake, "--version", "1.0.0") == 1
    assert "crates/a: blocked: the library rename is not done" in capsys.readouterr().err
    del packages["crates/a"]["blocked"]
    path.write_text(json.dumps(packages))
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-am", "unblocked"], cwd=mini, check=True)
    assert cli(mini, fake, "--version", "1.0.0") == 0


def test_no_release_while_ci_tests_against_unreleased_python_packages(mini, fake, capsys):
    pins = mini / rp.UNRELEASED_PINS
    pins.write_text("x @ git+https://example.org/x@0\n")
    for args in (["add", str(rp.UNRELEASED_PINS)], ["commit", "-q", "-m", "pins"]):
        subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", *args], cwd=mini, check=True)
    assert cli(mini, fake, "--version", "1.0.0") == 1
    assert f"{rp.UNRELEASED_PINS} is in the tree" in capsys.readouterr().err
    assert rp.main(["--repo", str(mini), "prepare", "--version", "1.1.0"]) == 1
    assert f"{rp.UNRELEASED_PINS} is in the tree" in capsys.readouterr().err
    assert 'version = "1.0.0"' in (mini / "py/pyproject.toml").read_text()  # nothing was edited
    assert cli(mini, fake, "--candidate") == 0  # a pull request's run of the release workflow still passes
    pins.unlink()
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-am", "released"], cwd=mini, check=True)
    assert cli(mini, fake, "--version", "1.0.0") == 0


def test_cli_modes(mini, fake, capsys):
    assert cli(mini, fake, "--candidate") == 0 and capsys.readouterr().out.strip() == "1.1.0"
    assert cli(mini, fake, "--candidate", "--version", "1.0.0") == 1  # a manifest is already at it
    assert cli(mini, fake, "--version", "1.0.0") == 0  # the default (dry run) checks every manifest
    assert cli(mini, fake, "--version", "1.1.0") == 1  # the manifests are not at it
    head = subprocess.run(["git", "rev-parse", "HEAD"], cwd=mini, check=True, capture_output=True, text=True).stdout.strip()
    put_skills_run(fake, head, [("macos-bash3", "skipped")])
    assert cli(mini, fake, "--version", "1.0.0", "--release", "--main", "main") == 1  # its macOS job did not run
    assert "no green macos-bash3 job" in capsys.readouterr().err
    assert cli(mini, fake, "--version", "1.0.0") == 0  # a dry run does not ask for it
    put_skills_run(fake, head, [("macos-bash3", "success")])
    assert cli(mini, fake, "--version", "1.0.0", "--release", "--main", "main") == 0  # HEAD is on main
    assert cli(mini, fake, "--version", "1.0.0", "--release", "--main", "no-such") == 1
    # A rehearsal checks only the named package, at its registry's pre-release form.
    (mini / "py/pyproject.toml").write_text('[project]\nname = "b"\nversion = "1.1.0rc1"\n')
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-am", "rc"], cwd=mini, check=True)
    assert cli(mini, fake, "--version", "1.1.0", "--rehearsal", "py") == 0
    assert cli(mini, fake, "--version", "1.1.0", "--rehearsal", "crates/a") == 1
    (mini / "py/pyproject.toml").write_text('[project]\nname = "b"\nversion = "1.1.0rc1"\n# edited\n')  # the working tree is not the commit planned
    assert cli(mini, fake, "--version", "1.1.0", "--rehearsal", "py") == 1
    assert "uncommitted" in capsys.readouterr().err


def test_cli_two_passes_with_an_interruption_after_each_package(mini, fake, tmp_path_factory, capsys):
    """Pass 1 reads state, pass 2 compares the rebuild; a release stopped after package k and re-run from the
    same commit passes with the first k skipped, and with no rebuild nothing that exists is skipped."""
    artifacts = tmp_path_factory.mktemp("artifacts")
    crate = crate_bytes({"src/lib.rs": b"a"})
    (artifacts / "crates_a").mkdir()
    (artifacts / "crates_a" / "a-1.0.0.crate").write_bytes(crate)
    (artifacts / "py").mkdir()
    digests = write_files(artifacts / "py", {"b-1.0.0.tar.gz": b"s", "b-1.0.0-py3-none-any.whl": b"w"})
    publish = [
        lambda: fake.put("/api/v1/crates/a/1.0.0", {"version": {"checksum": hashlib.sha256(crate).hexdigest()}}),
        lambda: fake.put("/pypi/b/1.0.0/json", pypi_meta(digests)),
    ]
    empty = tmp_path_factory.mktemp("empty")
    for k in range(3):
        fake.routes.clear()
        for fn in publish[:k]:
            fn()
        assert cli(mini, fake, "--version", "1.0.0", "--state") == 0
        capsys.readouterr()
        assert cli(mini, fake, "--version", "1.0.0", "--verify", "--artifacts", str(artifacts)) == 0
        out = capsys.readouterr().out
        assert out.count("skip") == k and out.count("publish") == 2 - k
        # With no rebuilt files to compare, what exists is refused, never skipped on trust.
        assert cli(mini, fake, "--version", "1.0.0", "--verify", "--artifacts", str(empty)) == (1 if k else 0)
    fake.put("/pypi/b/1.0.0/json", pypi_meta({**digests, "b-1.0.0.tar.gz": "0" * 64}))  # another commit's file
    assert cli(mini, fake, "--version", "1.0.0", "--verify", "--artifacts", str(artifacts)) == 1


# ---------------------------------------------------------------- the publisher workflows' view of a tag

def commit_all(repo: Path, message: str) -> None:
    subprocess.run(["git", "add", "-A"], cwd=repo, check=True)
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", message], cwd=repo, check=True)


@pytest.fixture
def routed(mini):
    """`mini` plus a legacy releases.json entry, and the version 1.0.0 in every manifest."""
    (mini / ".github/releases.json").write_text(json.dumps(
        {"legacy": {"kind": "python", "manifest": "py2/pyproject.toml", "tag_prefix": "python/v", "workflow": "publish-python.yml"}}))
    (mini / "py2").mkdir()
    (mini / "py2/pyproject.toml").write_text('[project]\nname = "old"\nversion = "1.0.0"\n')
    commit_all(mini, "legacy")
    return mini


def test_route_names_the_package_directory_and_workspace_of_a_tag(routed):
    assert rp.route(routed, "py/v1.0.0", "HEAD", "main") == {
        "key": "py", "kind": "python", "name": "b", "version": "1.0.0", "legacy": "false", "dir": "py", "workspace": ""}
    crate = rp.route(routed, "crates/a-v1.0.0", "HEAD", "main")
    assert crate["name"] == "a" and crate["workspace"] == "rust" and crate["dir"] == "rust/a" and crate["legacy"] == "false"
    old = rp.route(routed, "python/v1.0.0", "HEAD", "main")  # the deprecated package's final release keeps its route
    assert old["legacy"] == "true" and old["dir"] == "py2"


def test_route_refuses_a_python_package_while_ci_tests_against_unreleased_ones(routed):
    pins = routed / rp.UNRELEASED_PINS
    pins.write_text("x @ git+https://example.org/x@0\n")
    for tag in ("py/v1.0.0", "python/v1.0.0"):  # a company package and a deprecated one, each released by its own tag
        with pytest.raises(rp.PlanError, match="python-interop-3.txt is in the tree"):
            rp.route(routed, tag, "HEAD", "main")
    assert rp.route(routed, "crates/a-v1.0.0", "HEAD", "main")["key"] == "crates/a"
    pins.unlink()
    assert rp.route(routed, "py/v1.0.0", "HEAD", "main")["key"] == "py"


def test_the_manifests_named_by_the_pin_refusal_exist():
    for manifest in rp.UNRELEASED_PINS_MANIFESTS:
        assert (REPO_ROOT / manifest).exists(), manifest


def test_route_refuses_a_wrong_tag(routed):
    for tag, message in (("py/v1.0.1", "does not match"), ("nothing/v1.0.0", "matches 0"), ("py/vx", "not a")):
        with pytest.raises(rp.PlanError, match=message):
            rp.route(routed, tag, "HEAD", "main")
    with pytest.raises(rp.PlanError):  # a commit that is not on main
        rp.route(routed, "py/v1.0.0", "HEAD", "no-such-ref")


def test_route_releases_a_commit_off_main_only_for_a_company_package_and_under_the_content_check(routed, monkeypatch):
    def git(*args):
        return rp.release.git(routed, "-c", "user.name=t", "-c", "user.email=t@example.com",
                              "-c", "commit.gpgsign=false", *args).stdout.strip()

    off = git("commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "off main")
    git("update-ref", "refs/remotes/origin/release/v1.0.0", off)
    monkeypatch.setattr(rp, "release_change_problems", lambda *a: ["not the release's own"])
    monkeypatch.setattr(rp, "fix_problems", lambda *a: ["not a fix"])
    for tag in ("py/v1.0.0", "python/v1.0.0"):  # the branch's name alone releases nothing
        with pytest.raises(rp.PlanError):
            rp.route(routed, tag, off, "main")
    monkeypatch.setattr(rp, "fix_problems", lambda *a: [])
    assert rp.route(routed, "py/v1.0.0", off, "main")["key"] == "py"
    with pytest.raises(rp.PlanError, match="not an ancestor of main"):  # a final release of an old name: main only
        rp.route(routed, "python/v1.0.0", off, "main")


def test_entry_command_writes_the_step_outputs(routed, tmp_path, monkeypatch, capsys):
    out = tmp_path / "github-output"
    monkeypatch.setenv("GITHUB_OUTPUT", str(out))
    assert rp.main(["--repo", str(routed), "entry", "crates/a-v1.0.0", "--main", "main"]) == 0
    assert "workspace=rust" in out.read_text() and "name=a" in out.read_text()
    assert rp.main(["--repo", str(routed), "entry", "py/v9.9.9", "--main", "main"]) == 1  # a refusal fails the step
    assert "refused:" in capsys.readouterr().err


def package_cli(repo, fake, key, version, artifacts, out, monkeypatch):
    monkeypatch.setenv("GITHUB_OUTPUT", str(out))
    return cli(repo, fake, "--package", key, "--version", version, "--artifacts", str(artifacts))


def test_package_command_decides_publish_skip_upload_missing_and_refuse(mini, fake, tmp_path, monkeypatch):
    """What a publisher job does with the answer: publish when absent, skip when the same, upload only the
    missing file of a partial upload, and fail (exit 1) when PyPI holds another source."""
    dist = tmp_path / "dist"
    dist.mkdir()
    digests = write_files(dist, {"b-1.0.0.tar.gz": b"s", "b-1.0.0-py3-none-any.whl": b"w"})
    out = tmp_path / "out"
    assert package_cli(mini, fake, "py", "1.0.0", dist, out, monkeypatch) == 0 and "action=publish" in out.read_text()
    fake.put("/pypi/b/1.0.0/json", pypi_meta(digests))
    out.write_text("")
    assert package_cli(mini, fake, "py", "1.0.0", dist, out, monkeypatch) == 0 and "action=skip" in out.read_text()
    fake.put("/pypi/b/1.0.0/json", pypi_meta({"b-1.0.0-py3-none-any.whl": digests["b-1.0.0-py3-none-any.whl"]}))
    out.write_text("")
    assert package_cli(mini, fake, "py", "1.0.0", dist, out, monkeypatch) == 0 and "action=upload-missing" in out.read_text()
    fake.put("/pypi/b/1.0.0/json", pypi_meta({**digests, "b-1.0.0.tar.gz": "0" * 64}))  # another source, no attestation
    out.write_text("")
    assert package_cli(mini, fake, "py", "1.0.0", dist, out, monkeypatch) == 1 and "action=refuse" in out.read_text()
    empty = tmp_path / "empty"
    empty.mkdir()
    out.write_text("")
    assert package_cli(mini, fake, "py", "1.0.0", empty, out, monkeypatch) == 1  # exists but nothing to compare: unverified


def test_package_command_for_a_crate_compares_the_packaged_crate(mini, fake, tmp_path, monkeypatch):
    crate = crate_bytes({"src/lib.rs": b"a"})
    target = tmp_path / "package"
    target.mkdir()
    (target / "a-1.0.0.crate").write_bytes(crate)
    out = tmp_path / "out"
    assert package_cli(mini, fake, "crates/a", "1.0.0", target, out, monkeypatch) == 0 and "action=publish" in out.read_text()
    fake.put("/api/v1/crates/a/1.0.0", {"version": {"checksum": hashlib.sha256(crate).hexdigest()}})
    out.write_text("")
    assert package_cli(mini, fake, "crates/a", "1.0.0", target, out, monkeypatch) == 0 and "action=skip" in out.read_text()
    fake.put("/api/v1/crates/a/1.0.0", {"version": {"checksum": "0" * 64}})
    fake.put("/api/v1/crates/a/1.0.0/download", crate_bytes({"src/lib.rs": b"different"}))
    out.write_text("")
    assert package_cli(mini, fake, "crates/a", "1.0.0", target, out, monkeypatch) == 1


def test_package_command_refuses_bad_arguments(mini, fake, tmp_path):
    assert cli(mini, fake, "--package", "py", "--version", "1.0.0") == 1  # no --artifacts
    assert cli(mini, fake, "--package", "nope", "--version", "1.0.0", "--artifacts", str(tmp_path)) == 1  # not a company package
    assert cli(mini, fake, "--package", "py", "--candidate", "--artifacts", str(tmp_path)) == 1  # modes are exclusive


# ---------------------------------------------------------------- the real tree

def test_the_real_package_list_covers_every_manifest():
    packages = rp.load_packages(REPO_ROOT)
    assert rp.check_complete(REPO_ROOT, packages) == []


def test_every_company_package_has_what_its_kind_needs():
    for name, entry in rp.company(rp.load_packages(REPO_ROOT)).items():
        assert entry.get("tag_prefix", "").endswith("v"), name
        if entry["kind"] in ("python", "npm", "cargo"):
            assert entry["name"] and entry["manifest"] and entry["workflow"], name


def test_cli_candidate_on_the_real_tree(capsys):
    assert rp.main(["--repo", str(REPO_ROOT), "plan", "--candidate"]) == 0
    assert capsys.readouterr().out.strip().count(".") == 2


def test_the_real_tree_sibling_pins_pass(monkeypatch):
    """Every sibling pin of the real go.mod files is a published tag or an allowed pseudo-version
    (ancestry on main is checked by the plan itself, which needs full history)."""
    monkeypatch.setattr(rp, "check_pseudo", lambda *a: [])
    # The commit versions of published modules still to move to a tag (actionstate#3491): a release refuses
    # them, and each line here goes when its pin moves.
    # The v0.50.0 release tags engine/go/v0.50.0 and drops the engine/go lines.
    pending = {("deal/go", "report/viewer/go"), ("report/go", "deal/go"), ("report/go", "report/viewer/go"),
               ("deal/go", "engine/go"), ("plugin/go", "engine/go")}
    problems = rp.check_go(REPO_ROOT, rp.load_packages(REPO_ROOT), lambda t: True)
    found = set()
    for problem in problems:
        assert problem.endswith("require its tag"), problem
        name, module = problem.split(":", 1)[0], problem.split()[2]
        found.add((name, module.removeprefix("github.com/action-state-group/actionstate/")))
    assert found <= pending


def test_tags_lists_every_company_package_but_the_launchers_at_v_in_file_order(mini, capsys):
    (mini / "go").mkdir()
    (mini / "go/go.mod").write_text("module example.test/go\n\ngo 1.24\n")
    path = mini / ".github/company-packages.json"
    packages = json.loads(path.read_text())
    packages["go"] = {"kind": "go", "path": "go", "tag_prefix": "go/v", "company": True}
    packages["launchers"] = {"kind": "release", "tag_prefix": "actionstate/v", "workflow": "release.yml", "company": True}
    path.write_text(json.dumps(packages))
    assert rp.main(["--repo", str(mini), "tags", "--version", "1.2.3"]) == 0
    rows = [json.loads(line) for line in capsys.readouterr().out.splitlines()]
    assert [(r["key"], r["tag"]) for r in rows] == [("crates/a", "crates/a-v1.2.3"), ("py", "py/v1.2.3"), ("go", "go/v1.2.3")]
    assert rows[1]["workflow"] == "publish-python.yml" and rows[2]["module"] == "example.test/go"
    assert rp.main(["--repo", str(mini), "tags", "--version", "1.2.3", "--rc", "2"]) == 0
    rc = {r["key"]: r["tag"] for r in map(json.loads, capsys.readouterr().out.splitlines())}
    assert rc["py"] == "py/v1.2.3rc2" and rc["crates/a"] == "crates/a-v1.2.3-rc.2"


def test_bootstrap_stops_for_a_crate_not_on_crates_io_and_passes_once_it_is(mini, fake, capsys):
    path = mini / ".github/company-packages.json"
    packages = json.loads(path.read_text())
    packages["crates/a"]["first_publish_by_owner"] = True
    path.write_text(json.dumps(packages))
    assert rp.main(["--repo", str(mini), "bootstrap", f"--crates-url={fake.url}"]) == 1
    assert "crate a is not on crates.io" in capsys.readouterr().err
    fake.put("/api/v1/crates/a", {"crate": {"name": "a"}})  # any version: trusted publishing takes it from here
    assert rp.main(["--repo", str(mini), "bootstrap", f"--crates-url={fake.url}"]) == 0


# ---------------------------------------------------------------- release_pairing.py: pairing.json (design 2.6)
# These sit here until ci.yml's and scripts/pre-push.sh's explicit test lists can name a separate file.

PAIR_COMMIT = "a" * 40
TARGET = "linux-amd64"


def make_dist(tmp_path: Path, files: dict[str, bytes]) -> Path:
    dist = tmp_path / "dist"
    dist.mkdir()
    lines = []
    for name, data in files.items():
        (dist / name).write_bytes(data)
        lines.append(f"{hashlib.sha256(data).hexdigest()}  {name}")
    (dist / "SHA256SUMS").write_text("\n".join(lines) + "\n")
    return dist


PREFIXES = ["capsulectl-book-", "capsulectl-deal-"]
COMPANY = {f"capsulectl-book-v0.2.0-{TARGET}": b"book", f"capsulectl-deal-v0.2.0-{TARGET}": b"deal",
           "capsulectl-book-v0.2.0.sigstore.json": b"bundle"}
CORE = {f"capsulectl-v0.1.5-{TARGET}": b"core", "capsulectl-v0.1.5.sigstore.json": b"corebundle"}
CLI = {f"capsulectl-result-v0.1.19-{TARGET}": b"result", "capsulectl-plugins-v0.1.19.sigstore.json": b"clibundle"}


def test_a_release_with_the_core_only_writes_the_field_list_and_no_capsule_cli(tmp_path):
    dist = make_dist(tmp_path, {**COMPANY, **CORE})
    doc = rpair.build(dist, "actionstate/v0.2.0", PAIR_COMMIT, "v0.1.5", prefixes=PREFIXES)
    assert doc["schema"] == "actionstate-pairing/1" and doc["company_version"] == "0.2.0" and doc["tag"] == "actionstate/v0.2.0"
    assert doc["signer"] == {"repository": "action-state-group/actionstate", "workflow": ".github/workflows/release.yml"}
    assert doc["core"] == {"version": "v0.1.5", "release_tag": "capsulectl/v0.1.5", "repository": "action-state-group/capsule-evidence",
                           "signer": {"repository": "action-state-group/capsule-evidence", "workflow": ".github/workflows/capsulectl-release.yml"},
                           "bundle": "capsulectl-v0.1.5.sigstore.json"}
    assert "capsule_cli" not in doc  # optional: absent when the release carries none of capsule-cli's binaries
    origins = {a["name"]: a["origin"] for a in doc["assets"]}
    assert origins[f"capsulectl-v0.1.5-{TARGET}"] == "core" and origins["capsulectl-v0.1.5.sigstore.json"] == "core"
    assert origins[f"capsulectl-book-v0.2.0-{TARGET}"] == "company" and origins["capsulectl-book-v0.2.0.sigstore.json"] == "company"
    assert rpair.validate(doc) == []
    assert [a["name"] for a in doc["assets"]] == list(rpair.sums(dist))  # SHA256SUMS order, not alphabetical
    assert [a["name"] for a in doc["assets"]] != sorted(a["name"] for a in doc["assets"])  # the core's files come last in the input
    assert doc["assets"][0]["sha256"] == hashlib.sha256(dist.joinpath(doc["assets"][0]["name"]).read_bytes()).hexdigest()


def test_capsule_cli_assets_get_their_origin_and_signer_when_it_is_carried(tmp_path):
    dist = make_dist(tmp_path, {**COMPANY, **CORE, **CLI})
    doc = rpair.build(dist, "actionstate/v0.2.0", PAIR_COMMIT, "v0.1.5", "v0.1.19", ["capsulectl-result"], prefixes=PREFIXES)
    assert doc["capsule_cli"]["signer"]["repository"] == "action-state-group/capsule-cli"
    assert doc["capsule_cli"]["bundle"] == "capsulectl-plugins-v0.1.19.sigstore.json"
    origins = {a["name"]: a["origin"] for a in doc["assets"]}
    assert origins[f"capsulectl-result-v0.1.19-{TARGET}"] == "capsule_cli" and origins["capsulectl-plugins-v0.1.19.sigstore.json"] == "capsule_cli"
    assert rpair.validate(doc) == []


@pytest.mark.parametrize(("change", "message"), [
    ({"tag": "actionstate/0.2.0"}, "is not actionstate/v<version>"),
    ({"tag": "capsulectl/v0.2.0"}, "is not actionstate/v<version>"),
    ({"commit": "abc"}, "40-hex"),
    ({"core_version": "0.1.5"}, "v-prefixed"),
    ({"tag": "actionstate/v0.1.5"}, "equals the core's"),
    ({"cli_version": "v0.1.19"}, "go together"),
    ({"cli_launchers": ["capsulectl-result"]}, "go together"),
])
def test_values_it_cannot_trust_are_refused(tmp_path, change, message):
    dist = make_dist(tmp_path, {**COMPANY, **CORE})
    args = {"tag": "actionstate/v0.2.0", "commit": PAIR_COMMIT, "core_version": "v0.1.5", "cli_version": None, "cli_launchers": None}
    args.update(change)
    with pytest.raises(rpair.PairingError, match=message):
        rpair.build(dist, args["tag"], args["commit"], args["core_version"], args["cli_version"], args["cli_launchers"], prefixes=PREFIXES)


def test_sums_and_files_must_agree(tmp_path):
    dist = make_dist(tmp_path, {**COMPANY, **CORE})
    (dist / "stray").write_bytes(b"x")
    with pytest.raises(rpair.PairingError, match="unlisted"):
        rpair.build(dist, "actionstate/v0.2.0", PAIR_COMMIT, "v0.1.5", prefixes=PREFIXES)
    (dist / "stray").unlink()
    (dist / f"capsulectl-book-v0.2.0-{TARGET}").write_bytes(b"changed")
    with pytest.raises(rpair.PairingError, match="the file is"):
        rpair.build(dist, "actionstate/v0.2.0", PAIR_COMMIT, "v0.1.5", prefixes=PREFIXES)
    (dist / "SHA256SUMS").unlink()
    with pytest.raises(rpair.PairingError, match="does not exist"):
        rpair.build(dist, "actionstate/v0.2.0", PAIR_COMMIT, "v0.1.5", prefixes=PREFIXES)


def test_a_malformed_or_duplicate_sums_line_is_refused(tmp_path):
    dist = make_dist(tmp_path, COMPANY | CORE)
    first = (dist / "SHA256SUMS").read_text().splitlines()[0]
    (dist / "SHA256SUMS").write_text(first + "\n" + first + "\n")
    with pytest.raises(rpair.PairingError, match="twice"):
        rpair.sums(dist)
    (dist / "SHA256SUMS").write_text("nonsense\n")
    with pytest.raises(rpair.PairingError, match="not `sha256"):
        rpair.sums(dist)


def test_validate_rejects_what_a_resolver_must_not_trust(tmp_path):
    good = rpair.build(make_dist(tmp_path, {**COMPANY, **CORE}), "actionstate/v0.2.0", PAIR_COMMIT, "v0.1.5", prefixes=PREFIXES)
    assert rpair.validate(good) == []
    bad_schema = {**good, "schema": "actionstate-pairing/2"}
    assert "unknown schema" in rpair.validate(bad_schema)[0]
    no_bundle = json.loads(json.dumps(good))
    no_bundle["core"]["bundle"] = "gone.sigstore.json"
    assert any("not among the assets" in p for p in rpair.validate(no_bundle))
    odd_origin = json.loads(json.dumps(good))
    odd_origin["assets"][0]["origin"] = "capsule_cli"  # this release carries none
    assert any("not one this release carries" in p for p in rpair.validate(odd_origin))
    dup = json.loads(json.dumps(good))
    dup["assets"].append(dup["assets"][0])
    assert any("twice" in p for p in rpair.validate(dup))
    assert rpair.validate([]) == ["not an object"]
    wrong_tag = {**good, "tag": "actionstate/v9.9.9"}
    assert any("tag is not" in p for p in rpair.validate(wrong_tag))


def test_the_command_writes_pairing_json_and_a_rerun_overwrites_it_without_listing_it(tmp_path, capsys):
    dist = make_dist(tmp_path, {**COMPANY, **CORE})
    argv = ["--dist", str(dist), "--tag", "actionstate/v0.2.0", "--commit", PAIR_COMMIT, "--core-version", "v0.1.5"]
    assert rpair.main(argv) == 0
    written = json.loads((dist / "pairing.json").read_text())
    assert "pairing.json" not in {a["name"] for a in written["assets"]}  # it is attested on its own, not listed in itself
    assert rpair.main(argv) == 0  # the second run ignores its own output
    assert json.loads((dist / "pairing.json").read_text()) == written
    assert rpair.main([*argv[:-1], "0.1.5"]) == 1
    assert "refused:" in capsys.readouterr().err


def test_a_file_that_is_nobody_s_is_refused_not_labelled_company(tmp_path):
    # capsule-cli's launcher and bundle are in dist but the caller named no capsule-cli: they are not ours to label.
    dist = make_dist(tmp_path, {**COMPANY, **CORE, **CLI})
    with pytest.raises(rpair.PairingError, match="capsulectl-plugins-v0.1.19.sigstore.json: not the core's|capsulectl-result-v0.1.19"):
        rpair.build(dist, "actionstate/v0.2.0", PAIR_COMMIT, "v0.1.5", prefixes=PREFIXES)
    # a named launcher at another version than --cli-version is refused too
    (tmp_path / "two").mkdir()
    dist2 = make_dist(tmp_path / "two", {**COMPANY, **CORE, **CLI, f"capsulectl-map-v0.1.18-{TARGET}": b"map"})
    with pytest.raises(rpair.PairingError, match="capsulectl-map-v0.1.18"):
        rpair.build(dist2, "actionstate/v0.2.0", PAIR_COMMIT, "v0.1.5", "v0.1.19", ["capsulectl-result"], prefixes=PREFIXES)


def test_validate_checks_the_signer_identities_and_the_tag_fields_against_the_version(tmp_path):
    good = rpair.build(make_dist(tmp_path, {**COMPANY, **CORE, **CLI}), "actionstate/v0.2.0", PAIR_COMMIT, "v0.1.5", "v0.1.19", ["capsulectl-result"], prefixes=PREFIXES)
    assert rpair.validate(good) == []
    for path, value in ((("signer", "repository"), "unrelated/repo"), (("core", "signer", "repository"), "unrelated/repo"),
                        (("capsule_cli", "signer", "workflow"), ".github/workflows/other.yml"), (("core", "version"), "v9.9.9"),
                        (("core", "repository"), "unrelated/repo"), (("capsule_cli", "release_tag"), "v0.0.1")):
        bad = json.loads(json.dumps(good))
        node = bad
        for key in path[:-1]:
            node = node[key]
        node[path[-1]] = value
        assert rpair.validate(bad), path


def test_a_capsule_cli_file_at_the_company_version_is_still_refused_when_not_named(tmp_path):
    same = {f"capsulectl-result-v0.2.0-{TARGET}": b"r", "capsulectl-plugins-v0.2.0.sigstore.json": b"p"}
    dist = make_dist(tmp_path, {**COMPANY, **CORE, **same})
    with pytest.raises(rpair.PairingError, match="capsulectl-result-v0.2.0|capsulectl-plugins-v0.2.0"):
        rpair.build(dist, "actionstate/v0.2.0", PAIR_COMMIT, "v0.1.5", prefixes=PREFIXES)


def test_the_real_company_packages_file_names_the_attested_prefixes():
    assert "capsulectl-book-" in rpair.attested_prefixes(rpair.PACKAGES)
    # the shared admission packs are our own release file (actionstate#2881)
    assert rpair.origin_of("admission-packs-v1.2.3.tar.gz", "1.2.3", "v0.9.9", None, [],
                           rpair.attested_prefixes(rpair.PACKAGES)) == "company"
    with pytest.raises(rpair.PairingError, match="no launchers.attested_prefixes"):
        rpair.attested_prefixes(Path("/nonexistent/company-packages.json"))


# ---------------------------------------------------------------- a version below the registry's latest

def test_version_orderings():
    pk, sk = rp.pep440_key, rp.semver_key
    assert pk("0.4.1") < pk("0.5.0rc1") < pk("0.5.0") < pk("0.5.0.post1") < pk("0.10.0") < pk("2.0")
    assert pk("0.5.0a1") < pk("0.5.0b1") < pk("0.5.0rc1") and pk("0.5.0.dev1") < pk("0.5.0a1") and pk("1.0") == pk("1.0.0")
    assert pk("1.0.0") < pk("1.0.0.post1") < pk("2.0")
    assert sk("0.4.1") < sk("0.5.0-rc.1") < sk("0.5.0") < sk("0.10.0") < sk("2.0.0-preview.1") < sk("2.0.0")
    assert sk("1.0.0-rc.1") != sk("1.0.0-rc1") and sk("1.0.0-rc.2") < sk("1.0.0-rc.10") and sk("1.0.0-1") < sk("1.0.0-a")
    assert pk("not a version") is None and sk("1.0") is None


def test_a_version_below_the_registrys_latest_is_refused_for_every_registry(fake, regs):
    fake.put("/pypi/demo/json", {"releases": {"0.4.0": [{"x": 1}], "0.4.1": [{"x": 1}], "0.3.0": []}})
    assert rp.below_registry_latest("p", "python", "demo", "0.4.0rc1", regs).state == rp.OTHER
    assert "0.4.1" in rp.below_registry_latest("p", "python", "demo", "0.4.0rc1", regs).detail
    assert rp.below_registry_latest("p", "python", "demo", "0.4.2", regs) is None
    fake.put("/pypi/post/json", {"releases": {"1.0.0.post1": [{"x": 1}]}})
    assert rp.below_registry_latest("p", "python", "post", "1.0.0", regs).state == rp.OTHER
    fake.put("/api/v1/crates/demo", {"versions": [{"num": "0.1.0"}, {"num": "0.3.0"}]})
    assert rp.below_registry_latest("c", "cargo", "demo", "0.2.0", regs).state == rp.OTHER
    assert rp.below_registry_latest("c", "cargo", "demo", "0.3.1", regs) is None
    fake.put("/api/v1/crates/pre", {"versions": [{"num": "2.0.0-preview.1"}]})
    assert rp.below_registry_latest("c", "cargo", "pre", "1.0.0", regs).state == rp.OTHER
    fake.put("/@org%2Fdemo", {"versions": {"1.2.0": {}, "1.10.0": {}}})
    assert rp.below_registry_latest("n", "npm", "@org/demo", "1.9.0", regs).state == rp.OTHER
    assert rp.below_registry_latest("n", "npm", "@org/demo", "1.11.0", regs) is None
    # A package the registry does not list yet has no latest (a 404).
    assert rp.below_registry_latest("n", "npm", "@org/other", "0.0.1", regs) is None


def test_a_listed_equal_version_and_an_unreadable_registry_answer_are_refused(fake, regs):
    # The version list holds the target although its own endpoint said absent: not above, refused.
    fake.put("/@org%2Fdemo", {"versions": {"1.0.0": {}}})
    assert rp.below_registry_latest("n", "npm", "@org/demo", "1.0.0", regs).state == rp.OTHER
    # A 200 answer without the version list is an error, never an empty history.
    fake.put("/@org%2Fbroken", {"error": "unavailable"})
    with pytest.raises(rp.PlanError):
        rp.below_registry_latest("n", "npm", "@org/broken", "9.0.0", regs)
    fake.put("/api/v1/crates/broken", {"errors": []})
    with pytest.raises(rp.PlanError):
        rp.below_registry_latest("c", "cargo", "broken", "9.0.0", regs)
    fake.put("/pypi/broken/json", {"info": {}})
    with pytest.raises(rp.PlanError):
        rp.below_registry_latest("p", "python", "broken", "9.0.0", regs)
    fake.put("/api/v1/crates/nonum", {"versions": [{"num": "0.9.0"}, {"num": None}]})
    with pytest.raises(rp.PlanError):
        rp.below_registry_latest("c", "cargo", "nonum", "1.0.0", regs)
    fake.put("/pypi/nofiles/json", {"releases": {"2.0.0": None}})
    with pytest.raises(rp.PlanError):
        rp.below_registry_latest("p", "python", "nofiles", "1.0.0", regs)
    # A first publish of a version this plan cannot read is refused too.
    assert rp.below_registry_latest("n", "npm", "@org/never", "banana", regs).state == rp.OTHER
    # A registry version this plan cannot order refuses instead of being skipped.
    fake.put("/pypi/odd/json", {"releases": {"banana": [{"x": 1}]}})
    assert rp.below_registry_latest("p", "python", "odd", "1.0.0", regs).state == rp.OTHER


def test_package_states_refuse_a_version_below_what_the_registry_holds(fake, regs, tmp_path):
    packages = {
        "engine/python": {"kind": "python", "name": "demo", "manifest": "x", "tag_prefix": "demo/v", "workflow": "publish-python.yml", "company": True},
    }
    fake.put("/pypi/demo/json", {"releases": {"0.4.1": [{"x": 1}]}})
    refused = rp.package_states(tmp_path, packages, "0.4.0", COMMIT, regs, None)
    assert [s.action for s in refused] == ["refuse"] and "0.4.1" in refused[0].detail
    assert [s.action for s in rp.package_states(tmp_path, packages, "0.5.0", COMMIT, regs, None)] == ["publish"]


def test_state_pass_refuses_a_go_tag_on_another_commit_before_anything_is_written(mini, fake, capsys):
    (mini / "go").mkdir()
    (mini / "go/go.mod").write_text("module example.test/go\n\ngo 1.24\n")
    path = mini / ".github/company-packages.json"
    packages = json.loads(path.read_text())
    packages["go"] = {"kind": "go", "path": "go", "tag_prefix": "go/v", "company": True}
    path.write_text(json.dumps(packages))
    rp.release.git(mini, "add", ".github/company-packages.json", "go/go.mod")
    rp.release.git(mini, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "go")
    rp.release.git(mini, "tag", "go/v1.0.0", "HEAD~1")  # on another commit
    cli(mini, fake, "--state", "--version", "1.0.0")
    assert "go/v1.0.0 is on" in capsys.readouterr().err


def test_npm_version_recorded_from_another_commit_is_refused_without_a_rebuild(fake, regs):
    fake.put("/pkg/1.0.0", {"gitHead": "f" * 40, "dist": {"integrity": "sha512-x"}})
    state = rp.npm_state("pkg", "1.0.0", regs, None, COMMIT)
    assert state.state == rp.OTHER and "gitHead" in state.detail


def test_prepare_raises_the_viewers_own_stated_version_and_phase_0_reads_it(mini, capsys):
    (mini / "web/src").mkdir(parents=True)
    (mini / "web/package.json").write_text(json.dumps({"name": "w", "version": "1.0.0"}))
    (mini / "web/src/viewer-build.ts").write_text('export const VIEWER_BUILD = {\n  viewerVersion: "1.0.0",\n  other: "1.0.0",\n};\n')
    path = mini / ".github/company-packages.json"
    packages = json.loads(path.read_text())
    packages["web"] = {"kind": "npm", "name": "w", "manifest": "web/package.json", "tag_prefix": "web/v", "company": True}
    path.write_text(json.dumps(packages))
    assert rp.main(["--repo", str(mini), "prepare", "--version", "1.1.0"]) == 0
    text = (mini / "web/src/viewer-build.ts").read_text()
    assert 'viewerVersion: "1.1.0",' in text and 'other: "1.0.0"' in text  # only that line moves
    assert rp.check_versions(mini, rp.load_packages(mini), "1.1.0", None, None) == []
    (mini / "web/src/viewer-build.ts").write_text(text.replace('viewerVersion: "1.1.0"', 'viewerVersion: "1.0.0"'))
    assert any("states viewerVersion 1.0.0, package.json says 1.1.0" in p
               for p in rp.check_versions(mini, rp.load_packages(mini), "1.1.0", None, None))  # a missed edit fails at phase 0


def test_the_viewer_must_state_its_version_in_one_viewer_build_line(mini):
    (mini / "web/src").mkdir(parents=True)
    (mini / "web/package.json").write_text(json.dumps({"name": "@x/capsule-viewer", "version": "1.0.0"}))
    path = mini / ".github/company-packages.json"
    packages = json.loads(path.read_text())
    packages["web"] = {"kind": "npm", "name": "@x/capsule-viewer", "manifest": "web/package.json", "tag_prefix": "web/v", "company": True}
    path.write_text(json.dumps(packages))
    loaded = rp.load_packages(mini)
    # file missing: phase 0's read-back reports it, and the edit refuses
    assert any("states viewerVersion None" in p for p in rp.check_versions(mini, loaded, "1.0.0", None, None))
    with pytest.raises(rp.PlanError, match="is missing"):
        rp.set_viewer_build_version(mini / "web", "1.1.0", required=True)
    # two viewerVersion lines: not a single stated version
    (mini / "web/src/viewer-build.ts").write_text('  viewerVersion: "1.0.0",\n  viewerVersion: "1.0.0",\n')
    with pytest.raises(rp.PlanError, match="no single viewerVersion line"):
        rp.set_viewer_build_version(mini / "web", "1.1.0", required=True)
    assert any("states viewerVersion None" in p for p in rp.check_versions(mini, loaded, "1.0.0", None, None))


GUIDE_PINS = (
    "```bash\ngo get github.com/action-state-group/actionstate/report/go@v0.0.0-20261223035900-0dd8dab7db06\n```\n\n"
    "The version is a commit on `main` until the first actionstate release; it then becomes that release's tag.\n\n"
    "```bash\ngo get github.com/action-state-group/actionstate/deal/go/agentact@v0.0.0-20261223035900-0dd8dab7db06\n```\n\n"
    "The version is a commit on `main` until the first actionstate release; it then becomes that release's tag.\n\nNext.\n")


def test_prepare_rewrites_the_install_pins_and_drops_the_pseudo_version_sentence(mini):
    (mini / "docs/GUIDE.md").write_text(GUIDE_PINS)
    (mini / "README.md").write_text("go get github.com/action-state-group/capsule-evidence/go/store@v0.11.0\n")
    assert rp.main(["--repo", str(mini), "prepare", "--version", "1.1.0"]) == 0
    guide = (mini / "docs/GUIDE.md").read_text()
    assert "report/go@v1.1.0\n" in guide and "deal/go/agentact@v1.1.0\n" in guide
    assert "pseudo" not in guide and "until the first actionstate release" not in guide and "v0.0.0-" not in guide
    assert guide.endswith("```\n\nNext.\n")  # the blank line after each dropped sentence goes with it
    assert (mini / "README.md").read_text() == "go get github.com/action-state-group/capsule-evidence/go/store@v0.11.0\n"  # other modules untouched


def test_prepare_moves_a_released_install_pin_to_the_next_release(mini):
    (mini / "docs/GUIDE.md").write_text("go get github.com/action-state-group/actionstate/report/go@v1.0.5\n")
    assert rp.main(["--repo", str(mini), "prepare", "--version", "1.1.0"]) == 0
    assert (mini / "docs/GUIDE.md").read_text() == "go get github.com/action-state-group/actionstate/report/go@v1.1.0\n"


def test_prepare_refuses_a_pin_it_cannot_rewrite_or_none(mini):
    guide = mini / "docs/GUIDE.md"
    guide.unlink()
    with pytest.raises(rp.PlanError, match="no install pin"):  # no pin at all (here no file)
        rp.rewrite_install_pins(mini, "1.1.0")
    for bad in ("v1.2.3-rc.1", "v0.1.1-0.20261223035900-0dd8dab7db06", "latest", "main", "v01.2.3", ""):
        guide.write_text(f"go get github.com/action-state-group/actionstate/report/go@{bad}\n")
        with pytest.raises(rp.PlanError, match="neither a pseudo-version nor a release tag"):
            rp.rewrite_install_pins(mini, "1.1.0")


def test_an_empty_pin_next_to_a_good_one_is_refused(mini):
    (mini / "docs/GUIDE.md").write_text(
        "go get github.com/action-state-group/actionstate/report/go@\n"
        "go get github.com/action-state-group/actionstate/deal/go/agentact@v1.0.0\n")
    with pytest.raises(rp.PlanError, match="neither a pseudo-version nor a release tag"):
        rp.rewrite_install_pins(mini, "1.1.0")


def test_install_pins_tolerate_spacing_a_missing_final_newline_and_a_repeat(mini):
    guide = mini / "docs/GUIDE.md"
    guide.write_text("go get  github.com/action-state-group/actionstate/report/go@v1.0.5\n\n" + rp.PSEUDO_SENTENCE)  # no final newline
    assert rp.rewrite_install_pins(mini, "1.1.0") == ["docs/GUIDE.md: install pins -> v1.1.0"]
    assert guide.read_text() == "go get  github.com/action-state-group/actionstate/report/go@v1.1.0\n"
    assert rp.rewrite_install_pins(mini, "1.1.0") == []  # the same release twice changes nothing
    (mini / "README.md").write_text("go get github.com/action-state-group/actionstate/deal/go/agentact@v0.0.0-20261223035900-0dd8dab7db06\n")
    rp.rewrite_install_pins(mini, "1.2.0")  # a second release moves both files
    assert "@v1.2.0" in guide.read_text() and "@v1.2.0" in (mini / "README.md").read_text()


PAGE = ("Kept: v1.0.0.\n\n## Install a release\n\nThe block below installs `actionstate/v1.0.0`, built for capsulectl v0.1.2.\n"
        "```bash\nV=v1.0.0 C=v0.1.2\necho \"v1.0.0 installed.\"\n```\n"
        "Another release of `actionstate/vX.Y.Z`: change `V`.\n\nAfter: v1.0.0.\n")


def test_the_install_page_names_the_release_and_its_core(mini):
    page = mini / "plugin/go/README.md"
    page.parent.mkdir(parents=True, exist_ok=True)
    page.write_text(PAGE)
    assert rp.rewrite_install_page(mini, "1.1.0", "0.1.27") == ["plugin/go/README.md: install release -> v1.1.0"]
    want = PAGE.replace("`actionstate/v1.0.0`", "`actionstate/v1.1.0`").replace("V=v1.0.0", "V=v1.1.0")
    want = want.replace('"v1.0.0 installed', '"v1.1.0 installed').replace("v0.1.2", "v0.1.27")
    assert page.read_text() == want  # outside the section nothing moves
    assert rp.rewrite_install_page(mini, "1.1.0", "0.1.27") == []


def test_the_install_page_without_its_release_line_is_refused(mini):
    page = mini / "plugin/go/README.md"
    page.parent.mkdir(parents=True, exist_ok=True)
    page.write_text(PAGE.replace("V=v1.0.0 C=v0.1.2", "V=main"))
    with pytest.raises(rp.PlanError, match="no 'Install a release' section"):
        rp.rewrite_install_page(mini, "1.1.0", "0.1.27")


def test_the_real_install_page_can_be_rewritten(tmp_path):
    page = tmp_path / "plugin/go/README.md"
    page.parent.mkdir(parents=True)
    real = (Path(__file__).parent.parent / "plugin/go/README.md").read_text()
    page.write_text(real)
    assert rp.rewrite_install_page(tmp_path, "9.9.9", "8.8.8")
    section = rp.INSTALL_PAGE_SECTION.search(page.read_text()).group(0)
    assert set(re.findall(r"v[0-9]+\.[0-9]+\.[0-9]+", section)) <= {"v9.9.9", "v8.8.8", "v0.44.0", "v0.44.1"}


# ---------------------------------------------------------------- a module tagged ahead of the release (actionstate#3491)

def viewer_repo(tmp_path: Path, prepared: str = "1.1.0") -> tuple[Path, str]:
    repo, _ = engine_repo(tmp_path)
    change(repo, "report/viewer/ts/package.json", json.dumps({"version": prepared}))
    return repo, change(repo, "report/viewer/go/go.mod", "module github.com/action-state-group/actionstate/report/viewer/go\n")


def test_a_viewer_tag_needs_its_own_workflow_and_the_prepared_version(tmp_path):
    repo, sha = viewer_repo(tmp_path)
    asked = []
    assert rp.module_tag_problems(repo, "report/viewer/go/v1.1.0", sha, "main", lambda w: asked.append(w) or [sha]) == []
    assert asked == ["viewer.yml"]
    found = rp.module_tag_problems(repo, "report/viewer/go/v1.2.0", sha, "main", lambda w: [sha])
    assert any("prepared for company version 1.1.0, not 1.2.0" in p for p in found)
    subprocess.run(["git", "tag", "actionstate/v1.1.0"], cwd=repo, check=True)
    found = rp.module_tag_problems(repo, "report/viewer/go/v1.1.0", sha, "main", lambda w: [sha])
    assert any("the company release holds that version" in p for p in found)


def test_a_tag_holds_the_release_on_the_same_commit_or_with_the_same_module(tmp_path):
    repo, sha = viewer_repo(tmp_path)
    tagged = change(repo, "LICENSE", "one\n")
    tag = "report/viewer/go/v1.1.0"
    subprocess.run(["git", "tag", tag], cwd=repo, check=True)
    assert rp.tag_holds_release(repo, tag, tagged)  # the same commit
    later = change(repo, "docs/x.md", "x\n")
    assert rp.tag_holds_release(repo, tag, later)  # earlier, the module byte for byte the same
    # the state read of the dry run and of the tag run agrees with it
    packages = {"report/viewer/go": {"kind": "go", "path": "report/viewer/go", "tag_prefix": "report/viewer/go/v",
                                     "company": True}}
    state = lambda commit: rp.package_states(repo, packages, "1.1.0", commit, None, None)[0].state
    assert state(later) == rp.SAME
    assert state(sha) == rp.OTHER  # a tag on a later commit than the release
    assert not rp.tag_holds_release(repo, tag, sha)  # a tag after the release commit is not an earlier one
    assert not rp.tag_holds_release(repo, "report/go/v1.1.0", later)  # no tag
    assert not rp.tag_holds_release(repo, tag, change(repo, "LICENSE", "two\n"))  # the module zip carries it
    assert state("HEAD") == rp.OTHER  # other contents since the tag: still refused
    subprocess.run(["git", "checkout", "-q", "-b", "other", tagged], cwd=repo, check=True)
    moved = change(repo, "report/viewer/go/x.go", "package x\n")
    assert not rp.tag_holds_release(repo, tag, moved)  # earlier, another module tree


def test_a_deal_tag_needs_every_published_sibling_at_a_tag(tmp_path):
    repo, _ = viewer_repo(tmp_path)
    viewer = "github.com/action-state-group/actionstate/report/viewer/go"
    head = "module github.com/action-state-group/actionstate/deal/go\n"
    by_commit = change(repo, "deal/go/go.mod", head + f"require {viewer} v0.45.1-0.20261226112829-1494151bc049\n")
    found = rp.module_tag_problems(repo, "deal/go/v1.1.0", by_commit, "main", lambda w: [by_commit])
    assert any("by commit" in p for p in found)
    untagged = change(repo, "deal/go/go.mod", head + f"require {viewer} v1.1.0\n")
    found = rp.module_tag_problems(repo, "deal/go/v1.1.0", untagged, "main", lambda w: [untagged])
    assert any("which is not a tag" in p for p in found)
    subprocess.run(["git", "tag", "report/viewer/go/v1.1.0"], cwd=repo, check=True)
    assert rp.module_tag_problems(repo, "deal/go/v1.1.0", untagged, "main", lambda w: [untagged]) == []
    subprocess.run(["git", "tag", "report/viewer/go/v1.0.0"], cwd=repo, check=True)
    old = change(repo, "deal/go/go.mod", head + f"require {viewer} v1.0.0\n")
    found = rp.module_tag_problems(repo, "deal/go/v1.1.0", old, "main", lambda w: [old])
    assert any("this release's viewer is v1.1.0" in p for p in found)


def test_an_engine_tag_never_takes_the_version_a_release_is_being_prepared_at(tmp_path):
    repo, sha = viewer_repo(tmp_path)
    subprocess.run(["git", "tag", "report/viewer/go/v1.1.0"], cwd=repo, check=True)
    found = rp.module_tag_problems(repo, "engine/go/v1.1.0", sha, "main", lambda w: [sha])
    assert any("being prepared holds that version" in p for p in found)
    repo2 = tmp_path / "two"
    repo2.mkdir()
    repo2, sha2 = viewer_repo(repo2)
    subprocess.run(["git", "tag", "engine/go/v1.1.0"], cwd=repo2, check=True)
    found = rp.module_tag_problems(repo2, "report/viewer/go/v1.1.0", sha2, "main", lambda w: [sha2])
    assert any("already holds that version" in p for p in found)


def test_a_published_sibling_taken_by_commit_is_refused(tmp_path):
    repo, _ = engine_repo(tmp_path)
    change(repo, "deal/go/go.mod", "module github.com/action-state-group/actionstate/deal/go\n"
           "require github.com/action-state-group/actionstate/engine/go v0.0.0-20261223035900-0dd8dab7db06\n")
    packages = {"engine/go": {"kind": "go", "path": "engine/go", "tag_prefix": "engine/go/v", "company": True,
                              "allowed_pins": ["0dd8dab7db06"]},
                "deal/go": {"kind": "go", "path": "deal/go", "tag_prefix": "deal/go/v", "company": True}}
    assert rp.check_go(repo, packages, lambda t: True) == [
        "deal/go: pin github.com/action-state-group/actionstate/engine/go v0.0.0-20261223035900-0dd8dab7db06 "
        "is a commit version of a published module: require its tag"]


# ---------------------------------------------------------------- the engine module alone (actionstate#3199)

def engine_repo(tmp_path: Path) -> tuple[Path, str]:
    """A repository whose main holds the engine module and one earlier engine tag."""
    subprocess.run(["git", "init", "-q", "-b", "main"], cwd=tmp_path, check=True)
    for path, text in (("engine/go/go.mod", "module github.com/action-state-group/actionstate/engine/go\n"),
                       ("docs/a.md", "a\n")):
        (tmp_path / path).parent.mkdir(parents=True, exist_ok=True)
        (tmp_path / path).write_text(text)
    commit_all(tmp_path, "engine")
    subprocess.run(["git", "tag", "engine/go/v0.45.0"], cwd=tmp_path, check=True)
    return tmp_path, head_of(tmp_path)


def head_of(repo: Path) -> str:
    return subprocess.run(["git", "rev-parse", "HEAD"], cwd=repo, capture_output=True, text=True, check=True).stdout.strip()


def change(repo: Path, path: str, text: str) -> str:
    (repo / path).parent.mkdir(parents=True, exist_ok=True)
    (repo / path).write_text(text)
    commit_all(repo, path)
    return head_of(repo)


def engine_problems(repo: Path, sha: str, green: list[str], tag: str = "engine/go/v0.46.0") -> list[str]:
    return rp.module_tag_problems(repo, tag, sha, "main", lambda workflow: green)


def test_engine_tag_at_a_green_commit_alone(tmp_path):
    repo, green = engine_repo(tmp_path)
    assert engine_problems(repo, green, [green]) == []
    later = change(repo, "docs/x.md", "x\n")  # engine tests read files outside engine.yml's paths, so no run is inherited
    assert any("no successful engine.yml run" in p for p in engine_problems(repo, later, [green]))
    assert any("no successful engine.yml run" in p for p in engine_problems(repo, green, [later]))


@pytest.mark.parametrize("tag, words", [
    ("engine/go/v0.46.0-rc.1", "is not <module>/v"),
    ("engine/go/0.46.0", "is not <module>/v"),
    ("report/go/v0.46.0", "is not <module>/v"),
    ("engine/go/v0.45.0", "already exists"),
    ("engine/go/v0.44.9", "not above the newest"),
    ("engine/go/v2.0.0", "needs a new module path"),
])
def test_engine_tag_refuses_the_name(tmp_path, tag, words):
    repo, green = engine_repo(tmp_path)
    assert any(words in p for p in engine_problems(repo, green, [green], tag))


def test_engine_tag_refuses_the_commit(tmp_path):
    repo, green = engine_repo(tmp_path)
    assert "not a full commit SHA" in engine_problems(repo, green[:12], [green])[0]
    assert "not a commit" in engine_problems(repo, "c" * 40, [green])[0]
    subprocess.run(["git", "checkout", "-q", "-b", "side"], cwd=repo, check=True)
    side = change(repo, "engine/go/x.go", "package x\n")
    assert "is not on main" in engine_problems(repo, side, [side])[0]


def test_engine_tag_refuses_a_version_the_company_release_holds(tmp_path):
    # The company tag is pushed first; its Go tags follow only in phase 5.
    repo, green = engine_repo(tmp_path)
    subprocess.run(["git", "tag", "actionstate/v0.46.0"], cwd=repo, check=True)
    assert any("company release holds" in p for p in engine_problems(repo, green, [green]))


def test_engine_tag_refuses_an_annotated_tags_object(tmp_path):
    repo, green = engine_repo(tmp_path)
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@example.com", "tag", "-a", "-m", "x", "other"], cwd=repo, check=True)
    obj = subprocess.run(["git", "rev-parse", "other"], cwd=repo, capture_output=True, text=True, check=True).stdout.strip()
    assert obj != green and "not a commit" in engine_problems(repo, obj, [obj])[0]


def test_engine_tag_refuses_another_module_path(tmp_path):
    repo, _ = engine_repo(tmp_path)
    old = change(repo, "engine/go/go.mod", "module github.com/action-state-group/capsule-engine/go\n")
    assert any("does not declare" in p for p in engine_problems(repo, old, [old]))


def test_engine_green_runs_counts_only_full_runs_on_main_at_the_commit(fake):
    base = f"/repos/o/r/actions/workflows/engine.yml/runs?head_sha={COMMIT}&branch=main&event="
    run = {"head_branch": "main", "conclusion": "success", "head_sha": COMMIT, "event": "push"}
    others = [{**run, "event": "pull_request"}, {**run, "head_sha": OTHER}]
    fake.put(f"{base}push&status=success&per_page=100", {"workflow_runs": [run, *others]})
    for event in ("schedule", "workflow_dispatch"):
        fake.put(f"{base}{event}&status=success&per_page=100", {"workflow_runs": others})
    assert rp.green_runs_at("o/r", fake.url, "engine.yml", COMMIT) == [COMMIT]


def test_engine_green_runs_refuses_what_it_cannot_read(fake):
    with pytest.raises(rp.PlanError):
        rp.green_runs_at("o/r", fake.url, "engine.yml", COMMIT)


def put_skills_run(fake, sha, jobs, event="push", branch="main"):
    base = f"/repos/{rp.REPOSITORY}/actions"
    for e in ("push", "schedule", "workflow_dispatch"):
        runs = [{"id": 7, "head_sha": sha, "head_branch": branch, "event": e}] if e == event else []
        fake.put(f"{base}/workflows/skills.yml/runs?head_sha={sha}&branch=main&event={e}&per_page=100",
                 {"workflow_runs": runs})
    put_jobs(fake, 1, jobs, len(jobs))


def put_jobs(fake, page, jobs, total):
    fake.put(f"/repos/{rp.REPOSITORY}/actions/runs/7/jobs?filter=all&per_page=100&page={page}",
             {"total_count": total, "jobs": [{"name": n, "conclusion": c} for n, c in jobs]})


@pytest.mark.parametrize("event", ["push", "schedule", "workflow_dispatch"])
def test_a_release_commit_with_a_green_macos_bash3_job_passes_even_when_the_run_failed_elsewhere(fake, event):
    put_skills_run(fake, COMMIT, [("unit", "failure"), ("macos-bash3", "success")], event=event)
    assert rp.macos_bash3_problems(fake.url, COMMIT) == []


@pytest.mark.parametrize("jobs", [[], [("unit", "success")], [("macos-bash3", "skipped")],
                                  [("macos-bash3", "failure")], [("macos-bash3", "cancelled")], [("macos-bash3", None)]])
def test_a_release_commit_without_a_finished_green_macos_bash3_job_is_refused(fake, jobs):
    put_skills_run(fake, COMMIT, jobs)
    assert "no green macos-bash3 job" in rp.macos_bash3_problems(fake.url, COMMIT)[0]


def test_an_earlier_attempts_pass_on_a_later_page_still_counts(fake):
    put_skills_run(fake, COMMIT, [])
    put_jobs(fake, 1, [("macos-bash3", "cancelled")], 2)
    put_jobs(fake, 2, [("macos-bash3", "success")], 2)
    assert rp.macos_bash3_problems(fake.url, COMMIT) == []


def test_another_branchs_macos_bash3_run_does_not_count(fake):
    put_skills_run(fake, COMMIT, [("macos-bash3", "success")], branch="other")
    assert rp.macos_bash3_problems(fake.url, COMMIT)


def test_a_release_branch_commit_takes_the_macos_bash3_run_of_its_branch(fake):
    base = f"/repos/{rp.REPOSITORY}/actions"
    for event in ("push", "schedule", "workflow_dispatch"):
        runs = [{"id": 7, "head_sha": COMMIT, "head_branch": "release/v1.2.3", "event": event}] if event == "push" else []
        fake.put(f"{base}/workflows/skills.yml/runs?head_sha={COMMIT}&branch=release/v1.2.3&event={event}&per_page=100",
                 {"workflow_runs": runs})
    put_jobs(fake, 1, [("macos-bash3", "success")], 1)
    assert rp.macos_bash3_problems(fake.url, COMMIT, "release/v1.2.3") == []


def test_unreadable_macos_bash3_runs_stop_the_plan(fake):
    with pytest.raises(rp.PlanError):
        rp.macos_bash3_problems(fake.url, COMMIT)


def test_engine_environment_must_already_require_review_from_main(fake):
    base = "/repos/o/r/environments/engine-go-release"
    assert "does not exist" in rp.engine_environment_problems("o/r", fake.url)[0]
    fake.put(base, {"protection_rules": [], "deployment_branch_policy": None})  # as GitHub creates one by itself
    fake.put(f"{base}/deployment-branch-policies", {"branch_policies": []})
    assert len(rp.engine_environment_problems("o/r", fake.url)) == 3
    held = {"can_admins_bypass": False,
            "protection_rules": [{"type": "required_reviewers", "reviewers": [{"type": "User"}]}],
            "deployment_branch_policy": {"custom_branch_policies": True, "protected_branches": False}}
    fake.put(base, held)
    main = {"name": "main", "type": "branch"}
    fake.put(f"{base}/deployment-branch-policies", {"branch_policies": [main]})
    assert rp.engine_environment_problems("o/r", fake.url) == []
    for bypass in ({**held, "can_admins_bypass": True}, {k: v for k, v in held.items() if k != "can_admins_bypass"}):
        fake.put(base, bypass)
        assert "bypass" in rp.engine_environment_problems("o/r", fake.url)[0]
    fake.put(base, held)
    fake.put(f"{base}/deployment-branch-policies", {"branch_policies": [main, {"name": "v*", "type": "tag"}]})
    assert "main alone" in rp.engine_environment_problems("o/r", fake.url)[0]


def test_a_company_release_refuses_a_go_tag_on_another_commit(tmp_path):
    repo, first = engine_repo(tmp_path)
    packages = {"engine/go": {"kind": "go", "path": "engine/go", "tag_prefix": "engine/go/v", "company": True}}
    later = change(repo, "docs/x.md", "x\n")
    assert rp.tags_elsewhere(repo, packages, "0.45.0", first) == []  # its own tag: a re-run
    assert "another object" in rp.tags_elsewhere(repo, packages, "0.45.0", later)[0]
    assert rp.tags_elsewhere(repo, packages, "0.46.0", later) == []
    tree = subprocess.run(["git", "rev-parse", "HEAD^{tree}"], cwd=repo, capture_output=True, text=True, check=True).stdout.strip()
    subprocess.run(["git", "tag", "engine/go/v0.46.0", tree], cwd=repo, check=True)
    assert "not a commit" in rp.tags_elsewhere(repo, packages, "0.46.0", later)[0]


def test_the_candidate_is_above_an_engine_tag(tmp_path):
    repo, _ = engine_repo(tmp_path)
    subprocess.run(["git", "tag", "engine/go/v0.46.0"], cwd=repo, check=True)
    assert rp.candidate_version(repo, {}) == "0.47.0"


@pytest.mark.parametrize("unfetchable", [None, "example.com/m/b"])
def test_go_tags_step_go_gets_every_module_from_an_empty_cache(tmp_path, unfetchable):
    """actionstate#3577: every Go module is tagged first, then `go get`-ed as a consumer would; one failure stops the job."""
    workflow = (REPO_ROOT / ".github/workflows/release.yml").read_text()
    block = workflow.split("then go get each from an empty module cache\n        run: |\n", 1)[1].split("\n  # Phase 6.", 1)[0]
    script = textwrap.dedent(block)
    log = tmp_path / "calls"
    rows = "".join(json.dumps({"kind": "go", "tag": f"{m}/v1.2.3", "module": f"example.com/m/{m}"}) + "\n" for m in "ab")
    stubs = {
        "python3": f"cat <<'ROWS'\n{rows}ROWS",
        "git": f'[ "$1" = ls-remote ] && exit 2; echo "git $*" >> {log}',
        # `mod init` makes go.mod; `get` needs it and a module cache of its own that nothing has filled.
        "go": f'[ "$1" = get ] || {{ touch go.mod; exit 0; }}\n'
              f'[ -f go.mod ] && [ "$GOMODCACHE" = "$PWD/mod" ] && [ ! -e "$GOMODCACHE" ] || exit 9\n'
              f'mkdir "$GOMODCACHE"; echo "$PWD" >> {tmp_path}/probes\n'
              f'echo "go $* proxy=$GOPROXY sumdb=$GOSUMDB nosum=$GONOSUMDB" >> {log}\n'
              f'[ "$2" != "{unfetchable}/...@v1.2.3" ]',
        "sleep": "exit 0",
    }
    for name, body in stubs.items():
        (tmp_path / name).write_text(f"#!/bin/bash\n{body}\n")
        (tmp_path / name).chmod(0o755)
    env = {**os.environ, "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}", "VERSION": "1.2.3",
           "RUNNER_TEMP": str(tmp_path), "GITHUB_SHA": "0" * 40, "GITHUB_STEP_SUMMARY": str(tmp_path / "summary")}
    done = subprocess.run(["bash", "-c", script], env=env, capture_output=True, text=True, cwd=tmp_path)
    calls = log.read_text().splitlines()
    assert [c.split()[1] for c in calls[:4]] == ["tag", "push", "tag", "push"]  # both tags exist before any fetch
    gets = [c for c in calls if c.startswith("go get")]
    assert gets[0] == "go get example.com/m/a/...@v1.2.3 proxy=https://proxy.golang.org,direct sumdb=sum.golang.org nosum="
    assert (done.returncode == 0) == (unfetchable is None), done.stdout + done.stderr
    assert not any(Path(p).exists() for p in (tmp_path / "probes").read_text().split())  # every cache is removed
    assert unfetchable is None or f"cannot go get {unfetchable}@v1.2.3" in done.stdout


def test_a_program_pinning_an_older_engine_than_the_release_commit_is_refused(tmp_path):
    """v0.52.0: the launchers pinned engine/go v0.50.1 while engine/go at the release commit had moved on."""
    def git(*args):
        subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", *args], cwd=tmp_path, check=True, capture_output=True)

    def write(path, text):
        (tmp_path / path).parent.mkdir(parents=True, exist_ok=True)
        (tmp_path / path).write_text(text)

    def commit():
        git("add", "-A")
        git("commit", "-q", "-m", "x")

    def require(version):
        return f"module m\n\nrequire github.com/action-state-group/actionstate/engine/go {version}\n"

    packages = {"engine/go": {}}
    git("init", "-q", "-b", "main")
    write("engine/go/guard/fold.go", "package guard\n")
    write("engine/go/CHANGELOG.md", "old\n")
    for module in rp.ENGINE_PROGRAM_MODULES:
        write(f"{module}/go.mod", require("v0.50.1"))
    commit()
    git("tag", "engine/go/v0.50.1")
    write("engine/go/CHANGELOG.md", "new\n")  # no binary holds it
    commit()
    assert rp.check_engine_pins(tmp_path, packages, "HEAD") == []

    write("engine/go/guard/fold.go", "package guard // changed\n")
    commit()
    problems = rp.check_engine_pins(tmp_path, packages, "HEAD")
    assert [p.split()[0] for p in problems] == list(rp.ENGINE_PROGRAM_MODULES)
    assert "guard/fold.go" in problems[0]

    git("tag", "engine/go/v0.52.1")
    for module in rp.ENGINE_PROGRAM_MODULES:
        write(f"{module}/go.mod", require("v0.52.1"))
    commit()
    assert rp.check_engine_pins(tmp_path, packages, "HEAD") == []

    write("deal/go/go.mod", require("v0.99.0"))  # a pin with no tag cannot be compared
    commit()
    assert any("cannot read" in p for p in rp.check_engine_pins(tmp_path, packages, "HEAD"))

    git("tag", "engine/go/v0.53.0", "engine/go/v0.52.1")  # the same content under another version
    write("deal/go/go.mod", require("v0.53.0"))
    commit()
    assert ["different engine/go versions" in p for p in rp.check_engine_pins(tmp_path, packages, "HEAD")] == [True]

    quoted = 'module m\n\nrequire "github.com/action-state-group/actionstate/engine/go" v0.50.1\n'
    write("deal/go/go.mod", quoted)
    commit()
    assert any(p.startswith("deal/go pins engine/go v0.50.1") for p in rp.check_engine_pins(tmp_path, packages, "HEAD"))

    write("deal/go/go.mod", require("v0.52.1"))
    write("plugin/go/go.mod", "module m\n")  # a program module with no engine line
    (tmp_path / "report/go/go.mod").unlink()  # and one with no go.mod
    commit()
    problems = rp.check_engine_pins(tmp_path, packages, "HEAD")
    assert [p.split()[0] for p in problems] == ["plugin/go/go.mod", "report/go/go.mod"]
    assert all("no engine/go pin" in p for p in problems)
    assert rp.check_engine_pins(tmp_path, packages, "f" * 40) != []  # a tree that cannot be read is not an absent engine
    assert rp.check_engine_pins(tmp_path, {}, "HEAD") == []


# ---------------------------------------------------------------- a fix carried to a release branch (actionstate#4485)


@pytest.fixture
def release_branch(tmp_path: Path):
    """main with a fix on it, and release/v1 cut before the fix."""
    repo = tmp_path / "rb"
    repo.mkdir()

    def git(*args: str) -> str:
        return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
                               *args], cwd=repo, check=True, capture_output=True, text=True).stdout.strip()

    def write(name: str, text: str, message: str) -> str:
        (repo / name).write_text(text)
        git("add", name)
        git("commit", "-qm", message)
        return git("rev-parse", "HEAD")

    git("init", "-q", "-b", "main")
    write("a.py", "one\ntwo\n", "base")
    git("branch", "release/v1")
    fix = write("a.py", "one\nfixed\n", "fix")
    git("checkout", "-q", "release/v1")
    return repo, git, write, fix


def test_a_picked_fix_is_accepted(release_branch):
    repo, git, write, fix = release_branch
    git("cherry-pick", "-x", fix)
    assert rp.fix_problems(repo, git("rev-parse", "HEAD"), "main") == []


@pytest.mark.parametrize("text", ["one\nfixed\nextra\n", "one\n  fixed\n"])  # more lines; other indentation only
def test_an_adapted_fix_is_refused(release_branch, text):
    repo, _, write, fix = release_branch
    commit = write("a.py", text, f"fix\n\n(cherry picked from commit {fix})")
    assert "not that of any commit" in rp.fix_problems(repo, commit, "main")[0]


def test_the_message_does_not_matter_and_only_a_change_main_made_since_the_cut_is_a_fix(release_branch):
    repo, git, write, fix = release_branch
    plain = write("a.py", "one\nfixed\n", "squashed, with no picked-from line")
    assert rp.fix_problems(repo, plain, "main") == []
    elsewhere = write("b.py", "x\n", f"fix\n\n(cherry picked from commit {fix})")
    assert "not that of any commit" in rp.fix_problems(repo, elsewhere, "main")[0]


# ---------------------------------------------------------------- the release's own commits on that branch


def prepare_like(tree: Path) -> None:
    """Stands for the release tooling: the version file raised, the fragment folded."""
    (tree / "VERSION").write_text("1.1.0\n")
    (tree / "CHANGELOG.md").write_text("log\nentry\n")
    (tree / "changelog.d" / "a.md").unlink(missing_ok=True)


@pytest.fixture
def prepared(release_branch):
    repo, git, write, _ = release_branch
    (repo / "changelog.d").mkdir()
    write("changelog.d/a.md", "entry\n", "fragment")
    write("CHANGELOG.md", "log\n", "log")
    write("VERSION", "1.0.0\n", "version")
    write("go.mod", "require example.com/x v1.0.0\n", "module")

    def commit() -> str:
        git("add", "-A")
        git("commit", "-qm", "chore(release): company release 1.1.0")
        return git("rev-parse", "HEAD")

    return repo, git, commit


def test_the_preparation_as_the_tooling_writes_it_is_accepted(prepared):
    repo, _, commit = prepared
    prepare_like(repo)
    page = repo / "report" / "viewer" / "go" / "pageruntime"
    page.mkdir(parents=True)
    (page / "evidence-graph.iife.js.sha256").write_text("built\n")
    assert rp.release_change_problems(repo, commit(), "1.1.0", prepare_like) == []


@pytest.mark.parametrize("edit,says", [
    (lambda r: (r / "a.py").write_text("slipped in\n"), "a.py"),
    (lambda r: (r / "CHANGELOG.md").write_text("log\nentry, reworded\n"), "CHANGELOG.md"),
    (lambda r: (r / "go.mod").write_text("require example.com/x v1.2.0\n"), "not one of this repository's modules"),
    (lambda r: (r / "go.mod").write_text("require example.com/x v1.0.0\n\tgithub.com/action-state-group/actionstate/deal/go v9.9.9\n"),
     "neither v1.1.0 nor"),
    (lambda r: (r / "VERSION").write_text("1.0.0\n"), "leaves it out"),
])
def test_anything_else_in_a_release_commit_is_refused(prepared, edit, says):
    repo, _, commit = prepared
    prepare_like(repo)
    edit(repo)
    problems = rp.release_change_problems(repo, commit(), "1.1.0", prepare_like)
    assert problems and any(says in p for p in problems), problems


@pytest.mark.parametrize("new,ok", [
    ('const Commit = "bbbb"\nconst Release = "1.1.0"\nfunc Page() {}\n', True),
    ('const Commit = "bbbb"\nconst Release = "1.1.0"\nfunc Page() { steal() }\n', False),
])
def test_the_page_runtimes_go_file_may_change_only_what_the_build_records(prepared, new, ok):
    repo, git, commit = prepared
    page = repo / "report" / "viewer" / "go" / "pageruntime"
    page.mkdir(parents=True)
    (page / "pageruntime.go").write_text('const Commit = "aaaa"\nconst Release = "1.0.0"\nfunc Page() {}\n')
    commit()
    prepare_like(repo)
    (page / "pageruntime.go").write_text(new)
    assert (rp.release_change_problems(repo, commit(), "1.1.0", prepare_like) == []) is ok


@pytest.mark.parametrize("changed", ["THIRD_PARTY_NOTICES.md", "evidence-graph.iife.js"])
@pytest.mark.parametrize("stated,ok", [("2.0.0", True), ("1.9.0", False), ("`2.0.0`", False),
                                       ("2.0.0 | MIT |\n | dep | 1.9.0", False)])
def test_the_page_runtimes_notices_state_what_the_lockfile_has(prepared, changed, stated, ok):
    repo, _, commit = prepared
    prepare_like(repo)
    viewer = repo / "report" / "viewer"
    (viewer / "go" / "pageruntime").mkdir(parents=True)
    (viewer / "ts").mkdir()
    (viewer / "ts" / "package-lock.json").write_text('{"packages": {"node_modules/dep": {"version": "2.0.0"}}}')
    notices = viewer / "go" / "pageruntime" / "THIRD_PARTY_NOTICES.md"
    row = f"| Component | Version |\n|---|---|\n| capsule-viewer `ts/src` | x |\n| dep (the verifier) | {stated} | MIT |\n"
    notices.write_text(row if changed != notices.name else row.replace(f"| {stated} |", "| 1.0.0 |", 1))
    commit()
    prepare_like(repo)
    (notices.parent / changed).write_text(row if changed == notices.name else "built\n")
    assert (rp.release_change_problems(repo, commit(), "1.1.0", prepare_like) == []) is ok


def test_a_changelog_may_take_lines_by_hand(prepared):
    repo, _, commit = prepared
    prepare_like(repo)
    (repo / "CHANGELOG.md").write_text("log\n## 1.1.0\nentry\na note\n")
    assert rp.release_change_problems(repo, commit(), "1.1.0", prepare_like) == []


def test_a_commit_of_a_release_branch_is_released_only_when_all_of_it_is_accounted_for(release_branch):
    repo, git, write, fix = release_branch
    git("cherry-pick", "-x", fix)
    tip = git("rev-parse", "HEAD")
    assert rp.check_main(repo, tip, "main")  # on no release branch of origin yet
    git("update-ref", "refs/remotes/origin/release/v1.1.0", tip)
    assert rp.check_main(repo, tip, "main") == []
    slipped = write("a.py", "one\nfixed\nslipped in\n", "tidy up")
    git("update-ref", "refs/remotes/origin/release/v1.1.0", slipped)
    assert "not that of any commit" in rp.check_main(repo, slipped, "main")[0]


def test_a_prepare_branch_is_not_a_release_branch(release_branch):
    repo, git, write, fix = release_branch
    git("cherry-pick", "-x", fix)
    git("update-ref", "refs/remotes/origin/release/company-v1.1.0", git("rev-parse", "HEAD"))
    assert "not an ancestor" in rp.check_main(repo, "HEAD", "main")[0]


def test_a_pull_request_into_a_release_branch_is_judged_as_it_will_be_squashed(release_branch):
    repo, git, write, fix = release_branch
    git("checkout", "-q", "-b", "pr")
    git("cherry-pick", "-x", fix)
    assert rp.release_pull_request_problems(repo, "release/v1", "HEAD", "main")  # not a release/v<V> name
    git("branch", "release/v1.1.0", "release/v1")
    assert rp.release_pull_request_problems(repo, "release/v1.1.0", "HEAD", "main") == []
    write("a.py", "one\nfixed\nand more\n", "a second commit in the same pull request")
    assert rp.release_pull_request_problems(repo, "release/v1.1.0", "HEAD", "main")


def test_a_release_cut_on_a_branch_must_be_merged_back_before_the_next(release_branch):
    repo, git, write, _ = release_branch
    manifest = repo / rp.COMPANY_VERSION_MANIFEST
    manifest.parent.mkdir(parents=True)
    write(str(rp.COMPANY_VERSION_MANIFEST), '{"version": "1.1.0"}', "prepare 1.1.0")
    git("tag", "actionstate/v1.1.0")
    assert "not merged back" in rp.check_merged_back(repo, "1.2.0", "main")[0]
    assert rp.check_merged_back(repo, "1.1.0", "main") == []  # nothing before it
    git("checkout", "-q", "main")
    manifest.parent.mkdir(parents=True, exist_ok=True)
    write(str(rp.COMPANY_VERSION_MANIFEST), '{"version": "1.1.0"}', "merge back")
    assert rp.check_merged_back(repo, "1.2.0", "main") == []


def test_a_version_raised_by_hand_does_not_pass_for_a_merge_back(release_branch):
    repo, git, write, _ = release_branch
    version = str(rp.COMPANY_VERSION_MANIFEST)
    (repo / version).parent.mkdir(parents=True)
    (repo / "changelog.d").mkdir()
    git("checkout", "-q", "main")
    (repo / version).parent.mkdir(parents=True, exist_ok=True)
    (repo / "changelog.d").mkdir(exist_ok=True)
    write("changelog.d/a.md", "entry\n", "fragment")
    git("checkout", "-q", "-B", "release/v1.1.0", "main")
    git("rm", "-q", "changelog.d/a.md")
    (repo / version).parent.mkdir(parents=True, exist_ok=True)
    write(version, '{"version": "1.1.0"}', "prepare 1.1.0")
    git("tag", "actionstate/v1.1.0")
    git("checkout", "-q", "main")
    (repo / version).parent.mkdir(parents=True, exist_ok=True)
    write(version, '{"version": "1.2.0"}', "raised by hand")
    assert "changelog.d/a.md" in rp.check_merged_back(repo, "1.2.0", "main")[0]


def test_a_merge_back_needs_the_releases_changelog_lines_and_module_pins(release_branch):
    repo, git, write, _ = release_branch
    git("checkout", "-q", "main")
    (repo / "changelog.d").mkdir(exist_ok=True)
    write("changelog.d/a.md", "entry\n", "fragment")
    git("checkout", "-q", "-B", "release/v1.1.0", "main")
    git("rm", "-q", "changelog.d/a.md")
    module = "github.com/action-state-group/actionstate/deal/go"
    write("go.mod", f"require {module} v1.1.0\n", "pin")
    write("CHANGELOG.md", "## 1.1.0, noted by hand\n", "prepare")
    git("tag", "actionstate/v1.1.0")
    git("checkout", "-q", "main")
    found = rp.check_merged_back(repo, "1.2.0", "main")[0]
    assert "CHANGELOG.md" in found and f"{module} v1.1.0" in found  # main has neither the file nor the pin
    git("merge", "-q", "--squash", "release/v1.1.0")
    git("commit", "-qm", "merge back")
    assert rp.check_merged_back(repo, "1.2.0", "main") == []
    (repo / "changelog.d").mkdir(exist_ok=True)
    write("changelog.d/a.md", "a later entry\n", "a later fragment of a name the release folded")
    assert rp.check_merged_back(repo, "1.2.0", "main") == []
