# SPDX-License-Identifier: Apache-2.0
"""Tests for scripts/release_set_drift.py: the manifest check, the two resolutions and the drift check every product reuses.

Every failure class has a test that fails when the check is broken. The real-artifact fixtures under release-set/fixtures are
``go version -m`` module lines of released darwin-arm64 binaries: those of set 1's releases (v0.1.8) must equal the set
(``test_the_released_v0_1_8_artifacts_equal_the_set``); those of capsulectl/v0.1.5, held against the candidate set of that time
(set-candidate-v0.1.5.json), must fail, as the gate differs inside one release
(``test_the_released_v0_1_5_artifacts_drift_on_the_gate``)."""
from __future__ import annotations

import copy
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import release_set_drift as rsd  # noqa: E402

REPO = Path(__file__).resolve().parent.parent
FIX = REPO / "release-set" / "fixtures"
# The cases below break one thing in a fixed set: set 1 as released. The committed set moves on and has its own test.
SET = json.loads((FIX / "release-set-1.json").read_text())
CANDIDATE = json.loads((FIX / "set-candidate-v0.1.5.json").read_text())
VIEWER_MOD = "github.com/action-state-group/capsule-viewer/go"
AAC_MOD = "github.com/action-state-group/agent-action-capsule/go"
CLI = "action-state-group/capsule-cli"
EB = "action-state-group/evidencebook"
CTL = ("action-state-group/evidencebook", "capsulectl/v0.1.8")


def catalog_bytes(d: dict) -> bytes:
    return json.dumps({"packs": [{"id": i, "definition_digest": g} for i, g in d["packs"]["packs"].items()]}).encode()


def doc() -> dict:
    d = copy.deepcopy(SET)
    d["packs"]["catalog_sha256"] = hashlib.sha256(catalog_bytes(d)).hexdigest()  # the Fake's catalog is built from the set's own pairs
    return d


def cli_go_mod(d: dict, **versions) -> bytes:
    """capsule-cli's go.mod as the set's cut should find it, a version replaced by name where a test breaks one."""
    mods = {c["go_module"]: versions.get(n.replace("-", "_"), c["go_version"])
            for n, c in d["components"].items() if n in rsd.CLI_REQUIRES}
    return ("module x\n\nrequire (\n" + "".join(f"\t{m} {v}\n" for m, v in mods.items() if v) + ")\n").encode()


def ctl_go_mod(d: dict, **versions) -> bytes:
    """capsulectl/go.mod as the set's cut should find it: every set module, as cli_go_mod writes capsule-cli's."""
    mods = {c["go_module"]: versions.get(n.replace("-", "_"), c["go_version"])
            for n, c in d["components"].items() if "go_module" in c}
    return ("module x\n\nrequire (\n" + "".join(f"\t{m} {v}\n" for m, v in mods.items() if v) + ")\n").encode()


class FakeRemote(rsd.Remote):
    """Answers from tables so each test can break one thing: tags, heads, ancestors, releases, npm, catalog bytes."""

    def __init__(self, d: dict):
        self.d = d
        self.tags, self.heads, self.ancestors, self.rels, self.npms, self.reads = {}, {}, set(), {}, {}, []
        self.catalog = catalog_bytes(d)
        self.trees = {}
        self.go_mod = cli_go_mod(d)
        self.ctl_go_mod = ctl_go_mod(d)
        self.old_layout = False  # a commit from before the launcher module moved to plugin/go has it in capsulectl/
        self.launcher_go_mod = {"deal/go/go.mod": ctl_go_mod(d), "report/go/go.mod": ctl_go_mod(d)}
        for c in list(d["components"].values()) + [d["packs"]]:
            if "tag" in c:
                self.tags[(c["repo"], c["tag"])] = c["commit"]
                if c.get("release"):
                    self.rels[(c["repo"], c["tag"])] = {"draft": False, "assets": {a: {"url": f"https://dl/{a}", "digest": g} for a, g in c.get("assets", {}).items()}}
                if "npm" in c:
                    self.npms[(c["npm"]["package"], c["npm"]["version"])] = {"gitHead": c["commit"], "files": dict(c["npm"]["files"])}
            else:
                self.ancestors.add((c["repo"], c["commit"]))
            self.heads[(c["repo"], "main")] = c["commit"]

    def tag_commit(self, repo, tag):
        return self.tags.get((repo, tag))

    def branch_head(self, repo, branch):
        self.reads.append(repo)
        if (repo, branch) not in self.heads:
            raise rsd.Cannot(f"{repo} has no branch {branch}")
        return self.heads[(repo, branch)]

    def on_branch(self, repo, commit, branch):
        return (repo, commit) in self.ancestors

    def release(self, repo, tag):
        return self.rels.get((repo, tag))

    def tree(self, repo, commit, path):
        return self.trees[commit]

    def file(self, repo, commit, path):
        if path in self.launcher_go_mod and self.launcher_go_mod[path] is None:
            raise rsd.Cannot(f"https://raw.githubusercontent.com/{repo}/{commit}/{path}: HTTP 404")
        if path == "plugin/go/go.mod" and self.old_layout:
            raise rsd.Cannot(f"https://raw.githubusercontent.com/{repo}/{commit}/{path}: HTTP 404")
        return {"go.mod": self.go_mod, "capsulectl/go.mod": self.ctl_go_mod, "plugin/go/go.mod": self.ctl_go_mod,
                **self.launcher_go_mod}.get(path, self.catalog)

    def npm(self, package, version, paths):
        return self.npms[(package, version)]


def test_the_committed_set_is_valid():
    committed = json.loads((REPO / "release-set" / "release-set.json").read_text())
    assert rsd.check_set(committed) == []
    assert committed["packs"]["packs"], "the set carries the catalog's pack digests"
    assert committed["components"]["capsule-viewer-ts"]["npm"]["files"], "the viewer script's digest is in the set"
    # a company set names no capsule-cli: its release builds those launchers itself (evidencebook#1297)
    assert set(SET["components"]) - {"capsule-cli"} <= set(committed["components"]), "a later set drops no other component"


def test_the_committed_manifest_is_valid_and_names_every_r9_component():
    assert rsd.check_set(SET) == []
    assert {"capsule-cli", "capsulectl", "capsule-engine", "capsule-viewer-go", "capsule-viewer-ts", "gate"} <= set(SET["components"])
    assert SET["packs"]["packs"], "the set carries the catalog's pack digests"
    assert SET["components"]["capsule-viewer-ts"]["npm"]["files"], "the viewer script's digest is in the set"


@pytest.mark.parametrize("mutate,fragment", [
    (lambda d: d["components"].pop("gate"), "missing gate"),
    (lambda d: d["components"]["capsule-cli"].update(branch="main"), "exactly one of tag"),
    (lambda d: d["components"]["capsule-engine"].pop("branch"), "exactly one of tag"),
    (lambda d: d["components"]["capsule-cli"].update(commit="main"), "does not match"),
    (lambda d: d["components"]["capsule-engine"].update(branch="feature/x"), "want 'main'"),
    (lambda d: d["components"]["gate"].update(extra=1), "unknown member"),
    (lambda d: d.update(schema="release-set/v2"), "want 'release-set/v1'"),
    (lambda d: d["components"]["gate"].update(assets={"a": "00" * 32}), "assets are the release's"),
    (lambda d: d["components"]["capsulectl"].pop("release"), "assets are the release's, so release must be true"),
    (lambda d: d["components"]["capsule-viewer-go"].update(go_version="main"), "is not the tag's version v0.33.0"),
    (lambda d: d["components"]["capsule-viewer-go"].update(go_version="v0.8.1"), "is not the tag's version v0.33.0"),
    (lambda d: d["components"]["capsule-engine"].update(go_version="v0.9.1-0.20261208021541-aaaaaaaaaaaa"), "is not a pseudo-version of commit 11c53a5988ec"),
    (lambda d: d["components"]["capsule-engine"].update(go_version="main"), "is not a pseudo-version of commit"),
    (lambda d: d["components"]["capsule-cli"].pop("go_module"), "go_version needs go_module"),
    (lambda d: d["components"]["capsule-viewer-ts"]["npm"].update(files={}), "npm lists no file"),
    (lambda d: d["components"]["capsule-cli"].pop("release"), "capsule-cli: must be a published release"),
    (lambda d: d["components"]["capsulectl"].update(assets={}), "capsulectl: must list asset capsulectl-v0.1.8-darwin-arm64"),
    (lambda d: d["components"]["capsulectl"]["assets"].pop("capsulectl-deal-v0.1.8-linux-arm64"), "must list asset capsulectl-deal-v0.1.8-linux-arm64"),
    (lambda d: d["components"]["capsule-viewer-ts"]["npm"].update(files={"package.json": "1" * 64}), "npm must list dist/history-view.iife.js"),
    (lambda d: d["components"]["capsule-engine"].update(go_version="v0.9.1-20261208021541-11c53a5988ecx"), "is not a pseudo-version of commit"),
    (lambda d: d["components"]["capsulectl"].pop("release"), "capsulectl: must be a published release"),
    (lambda d: d["components"]["capsule-viewer-ts"].pop("npm"), "must name its npm package"),
    (lambda d: d["components"]["capsule-viewer-go"].update(go_module="github.com/other/viewer"), "go_module must be github.com/action-state-group/capsule-viewer/go"),
    (lambda d: d["components"]["capsule-engine"].update(go_version="v0.9.1-bogus-11c53a5988ec"), "is not a pseudo-version of commit"),
    (lambda d: d["components"]["capsule-engine"].update(npm=SET["components"]["capsule-viewer-ts"]["npm"]), "npm belongs to a released tag"),
])
def test_an_invalid_manifest_is_refused(mutate, fragment):
    d = doc()
    mutate(d)
    errs = rsd.check_set(d)
    assert any(fragment in e for e in errs), errs


def release_of(version: str, launcher: bool) -> dict:
    """A set whose capsule-cli and capsulectl entries are the release of this version, with every asset the check requires
    (and the launcher's, if asked), each a digest of its own name."""
    d = doc()
    ctl, cli = d["components"]["capsulectl"], d["components"]["capsule-cli"]
    ctl["tag"], cli["tag"], cli["go_version"] = f"capsulectl/{version}", version, version
    names = [f"{b}-{version}-{pl}" for b in rsd.CTL_BINARIES + ((rsd.LAUNCHER,) if launcher else ()) for pl in rsd.PLATFORMS]
    ctl["assets"] = {n: hashlib.sha256(n.encode()).hexdigest() for n in names}
    cli["assets"] = {n: hashlib.sha256(n.encode()).hexdigest()
                     for n in (f"{b}-{version}-{pl}" for b in rsd.CLI_BINARIES for pl in rsd.PLATFORMS)}
    return d


def test_a_set_of_a_capsulectl_before_the_launcher_needs_no_launcher_asset():
    """Sets 1 to 3 name capsulectl releases that never carried capsulectl-actionstate: they still pass without it."""
    assert not rsd.ships_launcher("v0.1.14")
    assert rsd.check_set(release_of("v0.1.14", launcher=False)) == []
    assert rsd.check_set(doc()) == []  # set 1 as released (capsulectl v0.1.8)


def test_a_set_of_capsulectl_v0_1_15_lists_the_launcher_for_every_platform():
    assert all(rsd.ships_launcher(v) for v in ("v0.1.15", "v0.1.16", "v0.2.0", "v1.0.0", "v0.1.15-rc1"))
    d = release_of("v0.1.15", launcher=True)
    assert rsd.check_set(d) == []
    for pl in rsd.PLATFORMS:
        broken = copy.deepcopy(d)
        broken["components"]["capsulectl"]["assets"].pop(f"capsulectl-actionstate-v0.1.15-{pl}")
        errs = rsd.check_set(broken)
        assert any(f"capsulectl: must list asset capsulectl-actionstate-v0.1.15-{pl}" in e for e in errs), errs


def test_a_set_of_capsulectl_v0_1_15_without_any_launcher_asset_fails():
    errs = rsd.check_set(release_of("v0.1.15", launcher=False))
    assert [e for e in errs if "capsulectl-actionstate" in e].__len__() == len(rsd.PLATFORMS), errs


def test_a_manifest_that_is_not_an_object_is_an_error_not_a_crash(tmp_path, capsys):
    f = tmp_path / "set.json"
    f.write_text("[]")
    assert rsd.main(["manifest", str(f)]) == 1
    assert "want object" in capsys.readouterr().err


def test_every_entry_verified_live_passes():
    d = doc()
    assert rsd.verify_online(d, FakeRemote(d)) == []


def test_online_refuses_a_missing_tag_a_moved_tag_and_a_commit_off_main():
    d = doc()
    r = FakeRemote(d)
    del r.tags[("action-state-group/capsule-viewer", "go/v0.33.0")]
    r.tags[(CLI, "v0.1.8")] = "1" * 40
    r.ancestors.discard(("action-state-group/capsule-engine", d["components"]["capsule-engine"]["commit"]))
    errs = " | ".join(rsd.verify_online(d, r))
    assert "has no tag go/v0.33.0" in errs and "tag v0.1.8 names " in errs and "is not on action-state-group/capsule-engine main" in errs


def test_a_tag_pushed_without_a_published_release_fails_even_with_no_assets_listed():
    d = doc()
    r = FakeRemote(d)
    del r.rels[(CLI, "v0.1.8")]
    assert any("capsule-cli" in e and "no published release" in e for e in rsd.verify_online(d, r))
    r = FakeRemote(d)
    r.rels[CTL]["draft"] = True
    assert any("capsulectl" in e and "no published release" in e for e in rsd.verify_online(d, r))
    d["components"]["capsulectl"]["assets"] = {}
    r = FakeRemote(d)
    del r.rels[CTL]
    assert any("capsulectl" in e and "no published release" in e for e in rsd.verify_online(d, r)), "emptying assets does not bypass"


def test_online_refuses_a_missing_asset_and_a_replaced_asset():
    d = doc()
    r = FakeRemote(d)
    del r.rels[CTL]["assets"]["deal-skill-v0.1.8.tar.gz"]
    assert any("lacks assets deal-skill-v0.1.8.tar.gz" in e for e in rsd.verify_online(d, r))
    r = FakeRemote(d)
    r.rels[CTL]["assets"]["capsulectl-book-v0.1.8-linux-amd64"]["digest"] = "ab" * 32  # GitHub hashed other bytes
    assert any("capsulectl-book-v0.1.8-linux-amd64 is " + "ab" * 32 in e for e in rsd.verify_online(d, r))


def test_without_a_github_digest_the_asset_bytes_are_downloaded_and_hashed_not_trusted_to_sha256sums():
    d = doc()
    a = "deal-skill-v0.1.8.tar.gz"
    d["components"]["capsulectl"]["assets"][a] = hashlib.sha256(b"the real bytes").hexdigest()
    r = FakeRemote(d)
    r.rels[CTL]["assets"][a]["digest"] = ""
    r.rels[CTL]["assets"]["SHA256SUMS"] = {"url": "https://dl/sums", "digest": ""}
    r.download = lambda url: b"the real bytes"
    assert rsd.verify_online(d, r) == []
    r.download = lambda url: b"replaced bytes, SHA256SUMS left as it was"
    assert any(a in e and "in the release, the set says" in e for e in rsd.verify_online(d, r))


def test_online_holds_the_npm_package_to_the_commit_and_the_file_digest():
    d = doc()
    r = FakeRemote(d)
    key = ("@action-state-group/capsule-viewer", "0.33.1")
    r.npms[key] = {"gitHead": "9" * 40, "files": {"dist/history-view.iife.js": "0" * 64}}
    errs = " | ".join(rsd.verify_online(d, r))
    assert "was published from " + "9" * 40 in errs and "npm dist/history-view.iife.js is " + "0" * 64 in errs


def test_online_holds_the_pack_catalog_to_its_digest_and_every_listed_pair():
    d = doc()
    r = FakeRemote(d)
    r.catalog = r.catalog + b" "
    assert any("another sha256" in e for e in rsd.verify_online(d, r))
    d2 = doc()
    pid = next(iter(d2["packs"]["packs"]))
    r2 = FakeRemote(d2)
    d2["packs"]["packs"][pid] = "0" * 64
    assert any(pid in e and "the set says" + " " + "0" * 64 in e for e in rsd.verify_online(d2, r2))
    r3 = FakeRemote(doc())
    d3 = doc()
    d3["packs"]["packs"]["asg/not-in-catalog/1.0.0"] = "1" * 64
    assert any("asg/not-in-catalog/1.0.0 is absent" in e for e in rsd.verify_online(d3, r3))
    d4 = doc()
    r4 = FakeRemote(d4)
    d4["packs"]["packs"].clear()  # a set that carries none of the catalog's packs cannot pass
    assert any("the set says nothing" in e for e in rsd.verify_online(d4, r4))


def test_a_network_failure_is_exit_2_never_a_pass(tmp_path, capsys):
    class Down(rsd.Remote):
        def tag_commit(self, repo, tag):
            raise rsd.Cannot("no network")

    assert rsd.main(["manifest", "--online"], remote=Down()) == 2
    assert "cannot compare" in capsys.readouterr().err
    assert rsd.main(["manifest", str(tmp_path / "missing.json")]) == 2


# ---- resolution -------------------------------------------------------------------------------------------------------------
def _release(n, draft=False):
    return {"tag_name": f"release-set/v{n}", "draft": draft, "assets": [{"name": "release-set.json", "browser_download_url": "https://dl/set"}]}


def _resolver(d, rels, body=None):
    r = FakeRemote(d)
    r.releases = lambda repo, prefix: rels
    r.download = lambda url: body if body is not None else json.dumps(d).encode()
    r.tags[("o/r", "release-set/v10")] = "c" * 40
    return r


def test_resolve_release_takes_the_numerically_greatest_published_set_once_and_records_its_digest():
    d = doc()
    d["release_set"] = 10
    raw = json.dumps(d).encode()
    got = rsd.resolve_release(_resolver(d, [_release(9), _release(10), _release(11, draft=True)], raw), "o/r")
    assert got["release_set"] == 10
    assert got["resolved"] == {"from": "release-set/v10", "repo": "o/r", "commit": "c" * 40, "manifest_sha256": rsd.manifest_digest(d)}
    with pytest.raises(rsd.Cannot, match="no published"):
        rsd.resolve_release(_resolver(d, [_release(3, draft=True)]), "o/r")


def test_resolve_release_passes_over_a_number_that_was_tagged_and_never_published():
    # release-set/v9 is a tag without a release: the published releases decide, never the tags or a run of numbers
    d = doc()
    d["release_set"] = 10
    r = _resolver(d, [_release(8), _release(10)])
    r.tags[("o/r", "release-set/v9")] = "d" * 40
    assert rsd.resolve_release(r, "o/r")["resolved"]["from"] == "release-set/v10"
    only8 = doc()
    only8["release_set"] = 8
    r = _resolver(only8, [_release(8)])
    r.tags.update({("o/r", "release-set/v8"): "e" * 40, ("o/r", "release-set/v9"): "d" * 40})
    assert rsd.resolve_release(r, "o/r")["resolved"]["from"] == "release-set/v8"


def test_resolve_release_refuses_a_manifest_that_is_not_the_tags_number():
    d = doc()  # release_set 1, attached to the v10 release
    with pytest.raises(rsd.Cannot, match="says release set 1"):
        rsd.resolve_release(_resolver(d, [_release(10)]), "o/r")


def test_a_published_set_checks_out_against_the_digest_recorded_when_it_was_resolved(tmp_path):
    d = doc()
    d["release_set"] = 10
    raw = json.dumps(d).encode()
    got = rsd.resolve_release(_resolver(d, [_release(10)], raw), "o/r")
    (tmp_path / "resolved.json").write_text(json.dumps(got))
    cfg = _product(tmp_path, set_no=10)
    (tmp_path / "pins.json").write_text(json.dumps(cfg))
    (tmp_path / "release-set.pin").write_text(f"release_set=10\nmanifest_sha256={got['resolved']['manifest_sha256']}\n")
    assert rsd.main(["pins", str(tmp_path / "resolved.json"), str(tmp_path / "pins.json"), "--root", str(tmp_path)]) == 0


def test_resolve_release_reads_every_page_of_releases():
    class Pages(rsd.Remote):
        def __init__(self):
            self.asked = []

        def _api(self, path):
            self.asked.append(path)
            page = int(path.rsplit("=", 1)[1])
            return [{"tag_name": f"other/v{i}"} for i in range(100)] if page < 3 else [{"tag_name": "release-set/v2"}]

    r = Pages()
    assert [x["tag_name"] for x in r.releases("o/r", "release-set/v")] == ["release-set/v2"]
    assert len(r.asked) == 3


def test_resolve_main_reads_each_repository_once_and_the_result_has_the_manifests_shape():
    d = doc()
    r = FakeRemote(d)
    for key in list(r.heads):
        r.heads[key] = "e" * 40
    r.heads[(d["packs"]["repo"], "main")] = "f" * 40
    got = rsd.resolve_main(r, d)
    assert r.reads.count("action-state-group/capsule-viewer") == 1, "viewer Go and TS are one commit"
    assert got["components"]["capsule-viewer-go"]["commit"] == got["components"]["capsule-viewer-ts"]["commit"] == "e" * 40
    assert all(c["branch"] == "main" and not {"tag", "assets", "release", "npm", "go_version"} & set(c) for c in got["components"].values())
    assert got["packs"]["commit"] == "f" * 40
    assert got["packs"]["catalog_sha256"] == hashlib.sha256(r.catalog).hexdigest(), "the catalog digest follows the commit"
    assert rsd.check_set(got) == [], got
    del r.heads[("action-state-group/capsule-engine", "main")]
    with pytest.raises(rsd.Cannot, match="resolving capsule-engine"):
        rsd.resolve_main(r, d)


def test_a_resolved_main_set_still_compares_binaries_by_commit(tmp_path):
    d = doc()
    r = FakeRemote(d)
    r.heads[("action-state-group/capsule-viewer", "main")] = "b609c97901e0b6ada2175dd7878f969c7401bb83"
    got = rsd.resolve_main(r, d)
    info = lambda p: {VIEWER_MOD: "v0.33.0"}  # noqa: E731
    f = tmp_path / "bin"
    f.write_bytes(b"x")
    wrong = rsd.check_artifacts(got, [f], info=info)
    assert any("links " + VIEWER_MOD + " v0.33.0" in e and "a pseudo-version of b609c97901e0" in e for e in wrong)
    assert rsd.check_artifacts(got, [f], info=lambda p: {VIEWER_MOD: "v0.33.1-0.20261201000000-b609c97901e0"}) == []


# ---- pins -----------------------------------------------------------------------------------------------------------------
def _product(tmp_path, viewer="v0.33.0", extra_files=None, set_no=1, gate="v0.27.0"):
    (tmp_path / "go.mod").write_text(f"module x\n\nrequire (\n\t{VIEWER_MOD} {viewer}\n\t{AAC_MOD} {gate}\n)\n")
    (tmp_path / "release-set.pin").write_text(f"release_set={set_no}\nmanifest_sha256={{DIGEST}}\n")
    for name, text in (extra_files or {}).items():
        p = tmp_path / name
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text)
    return {
        "set_pin": {"file": "release-set.pin", "pattern": r"release_set=(\d+)", "digest_pattern": r"manifest_sha256=(\w+)"},
        "pins": [
            {"component": "capsule-viewer-go", "file": "go.mod", "kind": "gomod", "module": VIEWER_MOD},
            {"component": "gate", "file": "go.mod", "kind": "gomod", "module": AAC_MOD},
        ],
        "install_globs": ["*.sh", ".github/workflows/*.yml"],
        "component_names": ["capsulectl", "capsule-viewer"],
        "ignore": [],
        "vendored": {"name_globs": ["*/vendor/capsule-viewer-*/*", "vendor/capsule-viewer-*/*"], "markers": ["capsule-viewer", "history-view"]},
    }


def _check(tmp_path, cfg, digest=None, d=None):
    d = d or SET
    want = rsd.manifest_digest(d)
    pin = tmp_path / "release-set.pin"
    pin.write_text(pin.read_text().replace("{DIGEST}", digest or want))
    return rsd.check_pins(d, cfg, tmp_path, want)


def _repin(tmp_path):
    (tmp_path / "release-set.pin").write_text("release_set=1\nmanifest_sha256={DIGEST}\n")


def test_pins_equal_to_the_set_pass(tmp_path):
    assert _check(tmp_path, _product(tmp_path)) == []


def test_deliberate_drift_a_viewer_pin_that_differs_from_the_set_fails(tmp_path):
    assert _check(tmp_path, _product(tmp_path, viewer="v0.30.1")) == ["go.mod: capsule-viewer-go is v0.30.1, the set carries v0.33.0"]


def test_the_cli_exits_1_on_that_drift(tmp_path, capsys):
    cfg = _product(tmp_path, viewer="v0.29.0")
    (tmp_path / "pins.json").write_text(json.dumps(cfg))
    (tmp_path / "set.json").write_text(json.dumps(SET))
    pin = tmp_path / "release-set.pin"
    pin.write_text(pin.read_text().replace("{DIGEST}", rsd.manifest_digest(SET)))
    assert rsd.main(["pins", str(tmp_path / "set.json"), str(tmp_path / "pins.json"), "--root", str(tmp_path)]) == 1
    assert "drift: go.mod: capsule-viewer-go is v0.29.0" in capsys.readouterr().err


@pytest.mark.parametrize("value", ["latest", "main", "refs/heads/main", "feature/foo", "v0.33.0-rc1", "b609c97901e0b6ada2175dd7878f969c7401bb83"])
def test_any_pinned_value_that_is_not_the_sets_version_fails_even_a_branch_name_nobody_listed(tmp_path, value):
    errs = _check(tmp_path, _product(tmp_path, viewer=value))
    assert len(errs) == 1 and f"is {value}" in errs[0]


def test_moving_references_are_named_as_such(tmp_path):
    assert "(a moving reference)" in _check(tmp_path, _product(tmp_path, viewer="latest"))[0]
    assert "(a moving reference)" not in _check(tmp_path, _product(tmp_path, viewer="feature/foo"))[0]


def test_a_replace_directive_does_not_hide_behind_the_declared_version(tmp_path):
    cfg = _product(tmp_path)
    (tmp_path / "go.mod").write_text((tmp_path / "go.mod").read_text() + f"\nreplace {VIEWER_MOD} => ../capsule-viewer/go\n")
    errs = _check(tmp_path, cfg)
    assert errs == [f"go.mod: capsule-viewer-go is (replaced by a replace directive), the set carries v0.33.0"]


def test_the_set_pin_must_name_this_set_and_its_digest(tmp_path):
    cfg = _product(tmp_path)
    errs = _check(tmp_path, cfg, digest="0" * 64)
    assert len(errs) == 1 and "pins manifest digest" in errs[0]
    (tmp_path / "release-set.pin").write_text("release_set=2\nmanifest_sha256=0\n")
    assert any("pins release set 2, the set is 1" in e for e in rsd.check_pins(SET, cfg, tmp_path, "0"))


def test_a_pin_file_that_compares_nothing_cannot_pass(tmp_path):
    cfg = _product(tmp_path)
    cfg["pins"] = []
    with pytest.raises(rsd.Cannot, match="would compare nothing"):
        _check(tmp_path, cfg)
    cfg = _product(tmp_path)
    del cfg["set_pin"]
    with pytest.raises(rsd.Cannot, match="would compare nothing"):
        _check(tmp_path, cfg)


def test_an_install_entry_the_pin_file_missed_fails_and_an_ignore_needs_its_reason(tmp_path):
    cfg = _product(tmp_path, extra_files={"scripts/install.sh": "curl .../capsulectl-v1\n", "setup.sh": "unrelated\n"})
    assert any("scripts/install.sh" in e and "no pin reads it" in e for e in _check(tmp_path, cfg))
    cfg["ignore"] = [{"path": "scripts/install.sh"}]
    _repin(tmp_path)
    errs = _check(tmp_path, cfg)
    assert any("an ignore needs its reason" in e for e in errs) and any("scripts/install.sh" in e for e in errs)
    cfg["ignore"] = [{"path": "scripts/install.sh", "reason": "a third-party installer"}]
    _repin(tmp_path)
    assert _check(tmp_path, cfg) == []


def test_one_correct_pin_in_an_install_file_does_not_excuse_a_moving_reference_in_it(tmp_path):
    cfg = _product(tmp_path, extra_files={"install.sh": "V=v0.33.0\ncurl https://github.com/o/r/releases/latest/download/capsulectl\n"})
    cfg["pins"].append({"component": "capsule-viewer-go", "file": "install.sh", "kind": "regex", "pattern": r"V=(\S+)"})
    errs = _check(tmp_path, cfg)
    assert len(errs) == 1 and errs[0].startswith("install.sh:2: a moving reference")


@pytest.mark.parametrize("line", ["git clone -b main https://x/r@main", "ref: refs/heads/main", "curl https://x/archive/main.tar.gz", "pip install git+https://x/r@master"])
def test_the_default_moving_references_are_refused_in_workflows_too(tmp_path, line):
    cfg = _product(tmp_path, extra_files={".github/workflows/ci.yml": f"run: {line}\n"})
    cfg["ignore"] = []
    assert any(".github/workflows/ci.yml:1: a moving reference" in e for e in _check(tmp_path, cfg))


def test_a_product_can_add_its_own_moving_pattern(tmp_path):
    cfg = _product(tmp_path, extra_files={"fetch.sh": "tag=$(newest_release)\n"})
    cfg["pins"].append({"component": "capsule-viewer-go", "file": "go.mod", "kind": "gomod", "module": VIEWER_MOD})
    cfg["moving_patterns"] = [r"newest_release"]
    assert any("fetch.sh:1: a moving reference" in e for e in _check(tmp_path, cfg))


def test_an_install_file_that_cannot_be_read_is_exit_2_not_a_pass(tmp_path):
    import os
    cfg = _product(tmp_path, extra_files={"install.sh": "x"})
    (tmp_path / "install.sh").chmod(0)
    try:
        if os.access(tmp_path / "install.sh", os.R_OK):
            pytest.skip("this user can read a mode 0 file")
        with pytest.raises(rsd.Cannot, match="cannot read"):
            _check(tmp_path, cfg)
    finally:
        (tmp_path / "install.sh").chmod(0o644)


def test_a_vendored_viewer_copy_fails_by_name_by_marker_and_by_a_renamed_copy_of_a_shipped_file(tmp_path):
    cfg = _product(tmp_path, extra_files={"demo/vendor/capsule-viewer-0.29.0/dist.js": "x"})
    (tmp_path / "pages").mkdir()
    (tmp_path / "pages" / "renamed.dat").write_bytes(b"a copy")
    (tmp_path / "pages" / "edited.js").write_text("// capsule-viewer history-view, edited and renamed\nvar a=1;\n")
    d = doc()
    d["components"]["capsule-viewer-ts"]["npm"]["files"]["dist/history-view.iife.js"] = hashlib.sha256(b"a copy").hexdigest()
    errs = _check(tmp_path, cfg, d=d)
    assert any("demo/vendor/capsule-viewer-0.29.0/dist.js" in e and "vendored copy" in e for e in errs)
    assert any("pages/renamed.dat" in e and "digest of a file the set ships" in e for e in errs), "the digest comes from the set, no product list"
    assert any("pages/edited.js" in e and "capsule-viewer, history-view" in e for e in errs)


def test_a_large_renamed_copy_of_a_shipped_binary_is_still_found(tmp_path, monkeypatch):
    cfg = _product(tmp_path)
    big = tmp_path / "bin" / "ctl"
    big.parent.mkdir()
    big.write_bytes(b"0" * 5_000_000)
    d = doc()
    d["components"]["capsulectl"]["assets"]["capsulectl-v0.1.8-darwin-arm64"] = hashlib.sha256(big.read_bytes()).hexdigest()
    assert any("bin/ctl" in e and "digest of a file the set ships" in e for e in _check(tmp_path, cfg, d=d))


def test_an_allowed_copy_is_held_to_its_content_and_its_source_commit(tmp_path):
    cfg = _product(tmp_path, extra_files={"vendor/capsule-viewer-spec/schema.json": "{}"})
    assert any("vendor/capsule-viewer-spec/schema.json" in e for e in _check(tmp_path, cfg))
    good = hashlib.sha256(b"{}").hexdigest()
    cfg["vendored"]["allowed_copies"] = [{"path": "vendor/capsule-viewer-spec/schema.json", "source_commit": "a" * 40}]
    _repin(tmp_path)
    assert any("vendor/capsule-viewer-spec/schema.json" in e for e in _check(tmp_path, cfg)), "no sha256, not allowed"
    cfg["vendored"]["allowed_copies"] = [{"path": "vendor/capsule-viewer-spec/schema.json", "source_commit": "a" * 40, "sha256": good}]
    _repin(tmp_path)
    assert _check(tmp_path, cfg) == []
    (tmp_path / "vendor/capsule-viewer-spec/schema.json").write_text('{"edited": true}')
    _repin(tmp_path)
    assert any("content differs from the listed digest" in e for e in _check(tmp_path, cfg))


# ---- a component's own pins -----------------------------------------------------------------------------------------------
EMIT_MOD = "github.com/action-state-group/capsule-emit/go"
VIEWER_REPO = "action-state-group/capsule-viewer"
EMIT_REPO = "action-state-group/capsule-emit"
NEW = "a" * 40
PSEUDO = "v0.6.1-0.20261209000000-" + NEW[:12]


def _component(tmp_path, viewer="v0.33.0", emit=None, commit=NEW, on_main=True, lister=None):
    emit = emit or SET["components"]["capsule-emit-go"]["go_version"]
    (tmp_path / "go.mod").write_text(f"module x\n\nrequire (\n\t{VIEWER_MOD} {viewer}\n\t{EMIT_MOD} {emit}\n)\n")
    (tmp_path / "release-set.pin").write_text(f"release_set=1\nmanifest_sha256={rsd.manifest_digest(SET)}\n")
    cfg = {
        "component": "capsule-cli",
        "set_pin": {"file": "release-set.pin", "pattern": r"release_set=(\d+)", "digest_pattern": r"manifest_sha256=(\w+)"},
        "pins": [
            {"component": "capsule-viewer-go", "file": "go.mod", "kind": "gomod", "module": VIEWER_MOD},
            {"component": "capsule-emit-go", "file": "go.mod", "kind": "gomod", "module": EMIT_MOD},
        ],
    }
    remote = FakeRemote(SET)
    if on_main:
        remote.ancestors |= {(VIEWER_REPO, commit), (EMIT_REPO, commit)}

    def fake(module, version):
        return "https://github.com/" + (VIEWER_REPO if module == VIEWER_MOD else EMIT_REPO), commit

    return cfg, remote, lister or fake


def _run(tmp_path, cfg, remote, lister, d=SET):
    return rsd.check_pins(d, cfg, tmp_path, rsd.manifest_digest(SET), remote, lister)


ENGINE_OLD = "github.com/action-state-group/capsule-engine/go"
ENGINE_NEW = "github.com/action-state-group/actionstate/engine/go"


def test_a_go_mod_is_read_for_the_exact_module_path_asked():
    # evidencebook#1294: the old and the new path of a renamed module are different modules with different histories
    text = f"module x\nrequire {ENGINE_NEW} v0.0.0-20261222031641-de99ebfa76c8\n"
    assert rsd.gomod_version(text, ENGINE_NEW) == "v0.0.0-20261222031641-de99ebfa76c8"
    assert rsd.gomod_version(text, ENGINE_OLD) is None


def test_a_pin_on_the_renamed_path_is_never_equal_to_the_sets_old_path_version(tmp_path):
    want = SET["components"]["capsule-engine"]["go_version"]
    assert SET["components"]["capsule-engine"]["go_module"] == ENGINE_OLD  # the published manifest keeps what was published
    cfg, remote, _ = _component(tmp_path)
    cfg["pins"] = [{"component": "capsule-engine", "file": "go.mod", "kind": "gomod", "module": ENGINE_NEW}]
    (tmp_path / "go.mod").write_text(f"module x\n\nrequire {ENGINE_NEW} {want}\n")

    def refuses(module, version):
        raise rsd.Drift(f"{module}@{version}: unknown revision")

    errs = _run(tmp_path, cfg, remote, refuses)
    assert len(errs) == 1 and "which Go refuses" in errs[0]


def test_a_pin_file_naming_the_renamed_path_needs_a_go_mod_that_requires_it(tmp_path):
    cfg, remote, lister = _component(tmp_path)
    cfg["pins"] = [{"component": "capsule-engine", "file": "go.mod", "kind": "gomod", "module": ENGINE_NEW}]
    (tmp_path / "go.mod").write_text(f"module x\n\nrequire {ENGINE_OLD} v0.10.0\n")
    with pytest.raises(rsd.Cannot):
        _run(tmp_path, cfg, remote, lister)


HOME = "action-state-group/actionstate"


def _renamed(tmp_path, version, commit=NEW, url=None, on_main=True):
    cfg, remote, _ = _component(tmp_path, commit=commit, on_main=on_main)
    cfg["pins"] = [{"component": "capsule-engine", "file": "go.mod", "kind": "gomod", "module": ENGINE_NEW}]
    (tmp_path / "go.mod").write_text(f"module x\n\nrequire {ENGINE_NEW} {version}\n")
    remote.ancestors |= {(HOME, commit)} if on_main else set()
    return cfg, remote, lambda module, v: (url or f"https://github.com/{HOME}", commit)


def test_a_renamed_module_may_run_ahead_with_a_pseudo_version_below_the_sets_old_history(tmp_path):
    # the new path starts at v0.0.0, which sorts below the set's v0.10.0, so only the commit on the new repository's main counts
    assert _run(tmp_path, *_renamed(tmp_path, "v0.0.0-20261222031641-de99ebfa76c8")) == []


def test_a_renamed_module_whose_commit_is_not_on_the_new_repositorys_main_fails(tmp_path):
    errs = _run(tmp_path, *_renamed(tmp_path, "v0.0.0-20261222031641-de99ebfa76c8", on_main=False))
    assert len(errs) == 1 and "is not on action-state-group/actionstate main" in errs[0]


def test_a_renamed_module_that_comes_from_another_repository_fails(tmp_path):
    errs = _run(tmp_path, *_renamed(tmp_path, "v0.0.0-20261222031641-de99ebfa76c8", url="https://github.com/someone/else"))
    assert len(errs) == 1 and "comes from https://github.com/someone/else" in errs[0]


VIEWER_NEW = "github.com/action-state-group/actionstate/report/viewer/go"


def test_the_viewer_on_its_renamed_path_is_held_to_a_commit_on_actionstates_main(tmp_path):
    # evidencebook#1294 rename PR 6: capsule-viewer/go moved to report/viewer/go; its new path starts at v0.0.0
    version = "v0.0.0-20261222152154-d3861d3b5562"
    cfg, remote, _ = _component(tmp_path, commit=NEW)
    cfg["pins"] = [{"component": "capsule-viewer-go", "file": "go.mod", "kind": "gomod", "module": VIEWER_NEW}]
    (tmp_path / "go.mod").write_text(f"module x\n\nrequire {VIEWER_NEW} {version}\n")
    remote.ancestors |= {(HOME, NEW)}
    assert _run(tmp_path, cfg, remote, lambda m, v: (f"https://github.com/{HOME}", NEW)) == []
    remote.ancestors -= {(HOME, NEW)}
    errs = _run(tmp_path, cfg, remote, lambda m, v: (f"https://github.com/{HOME}", NEW))
    assert len(errs) == 1 and "is not on action-state-group/actionstate main" in errs[0]


def test_a_component_equal_to_the_set_passes_without_asking_anything(tmp_path):
    def never(module, version):
        raise AssertionError("an equal pin is not looked up")

    assert _run(tmp_path, *_component(tmp_path, lister=never)) == []


@pytest.mark.parametrize("viewer,emit", [("v0.33.1", None), ("v0.34.0", None), ("v0.33.0", PSEUDO)])
def test_a_component_may_run_ahead_with_a_released_tag_or_a_commit_on_main(tmp_path, viewer, emit):
    assert _run(tmp_path, *_component(tmp_path, viewer=viewer, emit=emit)) == []


@pytest.mark.parametrize("viewer", ["v0.32.0", "v0.33.0-rc1", "v0.32.1-0.20261209000000-aaaaaaaaaaaa"])
def test_deliberate_drift_a_component_that_falls_behind_the_set_fails(tmp_path, viewer):
    errs = _run(tmp_path, *_component(tmp_path, viewer=viewer))
    assert len(errs) == 1 and "older than the set's v0.33.0" in errs[0]


@pytest.mark.parametrize("viewer", ["main", "latest", "v1", "v0.34.0-01", "v0.34.1\u0660"])
def test_a_component_pin_that_is_no_version_fails(tmp_path, viewer):
    errs = _run(tmp_path, *_component(tmp_path, viewer=viewer))
    assert len(errs) == 1 and "not both versions" in errs[0]


def test_a_component_replace_directive_fails(tmp_path):
    args = _component(tmp_path)
    with (tmp_path / "go.mod").open("a") as f:
        f.write(f"replace {VIEWER_MOD} => ../viewer\n")
    errs = _run(tmp_path, *args)
    assert len(errs) == 1 and "replaced" in errs[0]


def _beside_main(tmp_path, viewer="v0.33.1", tag="go/v0.33.1", tagged=NEW, repo=VIEWER_REPO, url=None):
    """A viewer pin whose commit is not on main; `repo` has `tag` at `tagged` (None: no tag)."""
    lister = (lambda m, v: (url, NEW)) if url else None
    cfg, remote, lister = _component(tmp_path, viewer=viewer, on_main=False, lister=lister)
    if tagged:
        remote.tags[(repo, tag)] = tagged
    return cfg, remote, lister


def test_a_patch_release_tagged_beside_main_passes(tmp_path):
    assert _run(tmp_path, *_beside_main(tmp_path)) == []


@pytest.mark.parametrize("kwargs,fragment", [
    ({"tagged": None}, "is not its tag go/v0.33.1 (no such tag)"),
    ({"tagged": "b" * 40}, "is not its tag go/v0.33.1 (bbbbbbbbbbbb)"),
    ({"tag": "v0.33.1"}, "is not its tag go/v0.33.1 (no such tag)"),  # another module's tag of the same number
    ({"repo": "someone/capsule-viewer"}, "is not its tag go/v0.33.1 (no such tag)"),
    ({"url": "https://github.com/someone/capsule-viewer"}, "comes from https://github.com/someone/capsule-viewer"),
    ({"viewer": "v0.32.1", "tag": "go/v0.32.1"}, "older than the set's v0.33.0"),
    ({"viewer": "v0.34.0-rc1", "tag": "go/v0.34.0-rc1"}, "not on action-state-group/capsule-viewer main"),
    ({"viewer": "v0.33.1-0.20261209000000-" + NEW[:12], "tag": "go/v0.33.1-0.20261209000000-" + NEW[:12]},
     "not on action-state-group/capsule-viewer main"),
    ({"viewer": "v2.0.0+incompatible", "tag": "go/v2.0.0+incompatible"}, "not on action-state-group/capsule-viewer main"),
])
def test_a_newer_component_pin_off_main_fails_unless_it_is_that_repositorys_release(tmp_path, kwargs, fragment):
    errs = _run(tmp_path, *_beside_main(tmp_path, **kwargs))
    assert len(errs) == 1 and fragment in errs[0]


def test_a_tag_beside_main_that_cannot_be_read_never_passes(tmp_path):
    cfg, remote, lister = _beside_main(tmp_path)

    def offline(repo, tag):
        raise rsd.Cannot("offline")

    remote.tag_commit = offline
    with pytest.raises(rsd.Cannot):
        _run(tmp_path, cfg, remote, lister)


def test_a_renamed_modules_release_must_be_on_main(tmp_path):
    # its new path is not compared with the set's version, so a tag alone does not show it is newer
    cfg, remote, lister = _renamed(tmp_path, "v0.0.1", on_main=False)
    remote.tags[(HOME, "engine/go/v0.0.1")] = lister(None, None)[1]
    errs = _run(tmp_path, cfg, remote, lister)
    assert len(errs) == 1 and "is not on action-state-group/actionstate main" in errs[0]


def test_a_version_go_refuses_is_drift(tmp_path):
    def refuses(module, version):
        raise rsd.Drift("invalid pseudo-version: does not match version-control timestamp")

    errs = _run(tmp_path, *_component(tmp_path, emit=PSEUDO, lister=refuses))
    assert len(errs) == 1 and "Go refuses" in errs[0]


def test_a_component_pin_from_another_repository_fails(tmp_path):
    errs = _run(tmp_path, *_component(tmp_path, emit=PSEUDO, lister=lambda m, v: ("https://github.com/someone/fork", NEW)))
    assert len(errs) == 1 and "comes from https://github.com/someone/fork" in errs[0]


def test_a_component_lookup_that_cannot_be_read_never_passes(tmp_path):
    def offline(module, version):
        raise rsd.Cannot("no network")

    with pytest.raises(rsd.Cannot):
        _run(tmp_path, *_component(tmp_path, emit=PSEUDO, lister=offline))


@pytest.mark.parametrize("mutate", [
    lambda c: c.update(component="capsule-nothing"),
    lambda c: c.update(component="gate"),
    lambda c: c["pins"][0].update(field="tag"),
    lambda c: c["pins"][0].update(module=EMIT_MOD),
    lambda c: c["pins"][0].update(component="gate"),
])
def test_a_component_pin_file_that_would_compare_something_else_is_refused(tmp_path, mutate):
    cfg, remote, lister = _component(tmp_path)
    mutate(cfg)
    with pytest.raises(rsd.Cannot):
        _run(tmp_path, cfg, remote, lister)


def test_a_component_compares_only_with_a_published_set(tmp_path):
    d = copy.deepcopy(SET)
    d["resolved"] = {"from": "main"}
    with pytest.raises(rsd.Cannot):
        _run(tmp_path, *_component(tmp_path), d=d)


def test_a_consumer_pin_file_stays_strict(tmp_path):
    cfg, remote, lister = _component(tmp_path, viewer="v0.33.1")
    del cfg["component"]
    assert any("capsule-viewer-go is v0.33.1, the set carries v0.33.0" in e for e in _run(tmp_path, cfg, remote, lister))


@pytest.mark.parametrize("stderr,error", [
    ("go: m@v9: invalid pseudo-version: preceding tag (v0.9.0) not found", rsd.Drift),
    ("go: m@v9: invalid version: unknown revision go/v9", rsd.Drift),
    ("go: m@v9: reading m at revision v9: resolves to version v0.1.1-0.20260101000000-aaaaaaaaaaaa (v9 is not a tag)", rsd.Drift),
    ("go: m@v2: invalid version: module contains a go.mod file, so module path must match major version", rsd.Drift),
    ("go: m@v9: invalid version: Get https://proxy: dial tcp: connection refused", rsd.Cannot),
    ("go: m@v9: invalid version: missing go/go.mod at revision go/v9", rsd.Drift),
    ("go: m@v9: invalid version: git ls-remote -q origin: exit status 128:\n\tfatal: unable to access", rsd.Cannot),
    ("go: module m@v9: Get https://sum.golang.org: dial tcp: i/o timeout", rsd.Cannot),
])
def test_go_origin_tells_a_refused_version_from_a_failed_read(monkeypatch, stderr, error):
    monkeypatch.setattr(rsd.subprocess, "run", lambda *a, **k: subprocess.CompletedProcess(a, 1, "", stderr))
    with pytest.raises(error):
        rsd.go_origin("m", "v9")


@pytest.mark.parametrize("answer", [
    {"Version": "v9", "Origin": {"URL": "u"}},
    {"Version": "v9", "Origin": {"URL": "u", "Hash": "abc"}},
    {"Version": "v8", "Origin": {"URL": "u", "Hash": NEW}},
    {"Version": "v9"},
])
def test_go_origin_without_the_full_commit_cannot_compare(monkeypatch, answer):
    monkeypatch.setattr(rsd.subprocess, "run", lambda *a, **k: subprocess.CompletedProcess(a, 0, json.dumps(answer), ""))
    with pytest.raises(rsd.Cannot):
        rsd.go_origin("m", "v9")


@pytest.fixture(autouse=True)
def fresh_go_dir():
    """Each test is its own run: it starts without a Go module cache and leaves none."""
    rsd.drop_go_dir()
    yield
    rsd.drop_go_dir()


def test_go_origin_asks_the_source_with_an_empty_module_cache(monkeypatch):
    seen = {}

    def run(argv, **kw):
        seen.update(argv=argv, env=kw["env"], cache=list(Path(kw["cwd"]).iterdir()))
        return subprocess.CompletedProcess(argv, 0, json.dumps({"Version": "v9", "Origin": {"URL": "u", "Hash": NEW}}), "")

    monkeypatch.setenv("GOPRIVATE", "x")
    monkeypatch.setattr(rsd.subprocess, "run", run)
    assert rsd.go_origin("m", "v9") == ("u", NEW)
    assert seen["argv"][-1] == "m@v9" and seen["cache"] == []
    assert seen["env"]["GOPROXY"] == "direct" and seen["env"]["GOPRIVATE"] == "" and seen["env"]["GOMODCACHE"].endswith("mod")


@pytest.mark.parametrize("answer", [{}, {"status": "unknown"}])
def test_an_unclear_ancestry_answer_cannot_compare(monkeypatch, answer):
    remote = rsd.Remote()
    monkeypatch.setattr(remote, "_api", lambda path: answer)
    with pytest.raises(rsd.Cannot):
        remote.on_branch(VIEWER_REPO, NEW, "main")


@pytest.mark.parametrize("change,fragment", [
    ({"capsule_viewer_go": "v0.33.1"}, "capsule-viewer-go: capsule-cli"),
    ({"gate": "v0.26.0"}, "gate: capsule-cli"),
])
def test_a_cut_whose_capsule_cli_links_other_module_versions_fails(change, fragment):
    d = doc()
    remote = FakeRemote(d)
    remote.go_mod = cli_go_mod(d, **change)
    assert any(fragment in e for e in rsd.verify_online(d, remote))


@pytest.mark.parametrize("name", rsd.CLI_REQUIRES)
def test_a_cut_whose_capsule_cli_go_mod_lacks_one_module_fails(name):
    d = doc()
    remote = FakeRemote(d)
    remote.go_mod = cli_go_mod(d, **{name.replace("-", "_"): None})
    errs = rsd.verify_online(d, remote)
    assert len(errs) == 1 and errs[0].startswith(f"{name}: ") and "not at all" in errs[0]


@pytest.mark.parametrize("first,second", [("v0.34.0", "v0.33.0"), ("v0.33.0", "v0.34.0")])
def test_two_requires_of_one_module_do_not_hide_each_other(first, second):
    text = f"module x\nrequire {VIEWER_MOD} {first}\nrequire {VIEWER_MOD} {second}\n"
    assert rsd.gomod_version(text, VIEWER_MOD) == "(required at two versions)"


def test_a_pseudo_version_with_a_non_ascii_digit_is_not_one():
    commit = "436481442c37"
    assert rsd.is_pseudo(f"v0.6.1-0.20261208130320-{commit}", commit)
    assert not rsd.is_pseudo(f"v0.6.1-0.2026120813032\u0660-{commit}", commit)


def test_a_cut_holds_capsule_cli_to_any_other_set_module_it_requires():
    d = doc()
    remote = FakeRemote(d)
    engine = d["components"]["capsule-engine"]["go_module"]
    remote.go_mod = cli_go_mod(d) + f"require {engine} v0.9.0\n".encode()
    errs = rsd.verify_online(d, remote)
    assert len(errs) == 1 and errs[0].startswith("capsule-engine: ")


def test_a_component_pin_that_is_no_version_fails_even_when_the_set_says_the_same(tmp_path):
    cfg, remote, lister = _component(tmp_path, viewer="main")
    d = copy.deepcopy(SET)
    d["components"]["capsule-viewer-go"].update(tag="go/main", go_version="main")
    (tmp_path / "release-set.pin").write_text(f"release_set=1\nmanifest_sha256={rsd.manifest_digest(d)}\n")
    errs = rsd.check_pins(d, cfg, tmp_path, rsd.manifest_digest(d), remote, lister)
    assert len(errs) == 1 and "not both versions" in errs[0]


def test_versions_order_by_semantic_version_precedence():
    ordered = ["v0.32.9", "v0.33.0-rc1", "v0.33.0-rc2", "v0.33.0-rc10", "v0.33.0", "v0.33.1-0.20261209000000-aaaaaaaaaaaa",
               "v0.33.1", "v0.100.0", "v1.0.0"]
    # rc10 is one alphanumeric identifier, so it sorts before rc2 (semver 11.4.2).
    ordered[2:4] = ["v0.33.0-rc10", "v0.33.0-rc2"]
    assert sorted(reversed(ordered), key=rsd.semver_key) == ordered
    assert rsd.semver_key("main") is None and rsd.semver_key("v0.33") is None


def test_an_ignored_install_file_still_may_not_carry_a_moving_reference(tmp_path):
    cfg = _product(tmp_path, extra_files={"action.sh": "go install github.com/action-state-group/capsule-viewer/go@main\n"})
    cfg["ignore"] = [{"path": "action.sh", "reason": "names the viewer only"}]
    errs = _check(tmp_path, cfg)
    assert len(errs) == 1 and "action.sh:1: a moving reference" in errs[0]


# ---- artifacts ------------------------------------------------------------------------------------------------------------
def staged(tmp_path, *names, d=None):
    """A copy of the set whose listed assets have the digests of small stand-in files, and the stand-ins' paths: the build info
    comes from the fixtures, so only the names and digests of the files matter."""
    d = d or doc()
    paths = []
    for n in names:
        p = tmp_path / n
        p.write_bytes(n.encode())
        for c in d["components"].values():
            if n in c.get("assets", {}):
                c["assets"][n] = hashlib.sha256(n.encode()).hexdigest()
        paths.append(p)
    return d, paths


def fixture_info(name):
    def info(path):
        return rsd.parse_build_info((FIX / f"{name}-v0.1.5.buildinfo.txt").read_text())
    return info


@pytest.mark.parametrize("name", ["capsule-engine", "capsule-emit-go", "checkpointed-local-log-go"])
def test_a_committed_set_names_each_go_modules_exact_version(name):
    d = doc()
    del d["components"][name]["go_version"]
    assert rsd.check_set(d) == [f"components.{name}: must name the exact go_version a build links"]


def test_a_set_cannot_mix_capsulectl_and_capsule_cli_versions():
    d = doc()
    c = d["components"]["capsule-cli"]
    c["tag"], c["go_version"] = "v0.1.7", "v0.1.7"
    c["assets"] = {a.replace("v0.1.8", "v0.1.7"): g for a, g in c["assets"].items()}
    assert rsd.check_set(d) == ["components: capsule-cli v0.1.7 and capsulectl v0.1.8 are not one version"]


def test_an_asset_listed_by_both_releases_must_have_one_digest():
    d = doc()
    d["components"]["capsule-cli"]["assets"]["capsulectl-v0.1.8-linux-amd64"] = "0" * 64
    errs = rsd.check_set(d)
    assert len(errs) == 1 and "asset capsulectl-v0.1.8-linux-amd64 is listed with another digest" in errs[0]


def test_an_npm_file_and_a_release_asset_of_one_name_must_have_one_digest():
    d = doc()
    d["components"]["capsulectl"]["assets"]["history-view.iife.js"] = "0" * 64
    errs = rsd.check_set(d)
    assert len(errs) == 1 and "history-view.iife.js is listed with another digest" in errs[0]


def test_a_hand_edited_resolution_cannot_skip_the_release_checks():
    d = doc()
    d["resolved"] = {"from": "main"}
    assert any("capsulectl: a set resolved from main carries no tag" in e for e in rsd.check_set(d))


def test_the_released_v0_1_8_artifacts_equal_the_set(tmp_path):
    for name in ("capsulectl", "capsulectl-book", "capsulectl-deal", "capsule-engine", "capsulectl-presentation"):
        d, (p,) = staged(tmp_path, f"{name}-v0.1.8-darwin-arm64")
        info = lambda _, n=name: rsd.parse_build_info((FIX / f"{n}-v0.1.8.buildinfo.txt").read_text())
        assert rsd.check_artifacts(d, [p], info=info) == [], name


@pytest.mark.parametrize("component,binary", [("capsulectl", "capsule-engine"), ("capsule-cli", "capsulectl-presentation")])
@pytest.mark.parametrize("platform", ["linux-amd64", "linux-arm64", "darwin-arm64"])
def test_a_release_without_the_engine_or_the_presentation_plugin_is_not_a_set(component, binary, platform):
    d = doc()
    del d["components"][component]["assets"][f"{binary}-v0.1.8-{platform}"]
    assert rsd.check_set(d) == [f"components.{component}: must list asset {binary}-v0.1.8-{platform}"]


def test_the_released_v0_1_5_artifacts_drift_on_the_gate(tmp_path):
    d, (core_path,) = staged(tmp_path, "capsulectl-v0.1.5-darwin-arm64", d=copy.deepcopy(CANDIDATE))
    core = rsd.check_artifacts(d, [core_path], info=fixture_info("capsulectl"))
    assert core == [f"capsulectl-v0.1.5-darwin-arm64: links {AAC_MOD} v0.26.1-0.20261201135150-8e1260794ba5, the set's gate carries v0.26.1-0.20261203053514-44756b774920"]
    for plugin in ("book", "deal"):
        d, (p,) = staged(tmp_path, f"capsulectl-{plugin}-v0.1.5-darwin-arm64", d=copy.deepcopy(CANDIDATE))
        got = rsd.check_artifacts(d, [p], info=fixture_info(f"capsulectl-{plugin}"))
        assert got == [], got


def test_a_consistent_set_of_artifacts_passes_and_a_swapped_viewer_fails(tmp_path):
    d, (core,) = staged(tmp_path, "capsulectl-v0.1.5-darwin-arm64", d=copy.deepcopy(CANDIDATE))
    d["components"]["gate"]["go_version"] = "v0.26.1-0.20261201135150-8e1260794ba5"
    d["components"]["gate"]["commit"] = "8e1260794ba5" + "0" * 28
    assert rsd.check_artifacts(d, [core], info=fixture_info("capsulectl")) == []
    d["components"]["capsule-viewer-go"]["go_version"] = "v0.30.0"
    errs = rsd.check_artifacts(d, [core], info=fixture_info("capsulectl"))
    assert len(errs) == 1 and "capsule-viewer/go v0.31.0, the set's capsule-viewer-go carries v0.30.0" in errs[0]


def test_a_go_binary_that_links_none_of_the_sets_modules_compares_nothing_and_fails(tmp_path):
    f = tmp_path / "renamed-binary"
    f.write_bytes(b"x")
    errs = rsd.check_artifacts(doc(), [f], info=lambda p: {"github.com/other/mod": "v1.0.0"})
    assert errs == ["renamed-binary: links none of the modules the set names, so nothing was compared"]


def test_a_module_replaced_in_the_build_is_not_the_version_it_declares(tmp_path):
    f = tmp_path / "ctl"
    f.write_bytes(b"x")
    text = f"\tdep\t{VIEWER_MOD}\tv0.33.0\th1:x\n\t=>\t../capsule-viewer/go\t\n"
    assert rsd.parse_build_info(text) == {VIEWER_MOD: "(replaced)"}
    errs = rsd.check_artifacts(doc(), [f], info=lambda p: rsd.parse_build_info(text))
    assert errs == [f"ctl: links {VIEWER_MOD} (replaced), the set's capsule-viewer-go carries v0.33.0"]


def test_an_asset_with_another_digest_fails_a_swapped_package(tmp_path):
    f = tmp_path / "deal-skill-v0.1.8.tar.gz"
    f.write_bytes(b"not the released tarball")
    errs = rsd.check_artifacts(SET, [f])
    assert len(errs) == 1 and "deal-skill-v0.1.8.tar.gz: sha256" in errs[0]
    f.write_bytes(b"x")
    d = doc()
    d["components"]["capsulectl"]["assets"]["deal-skill-v0.1.8.tar.gz"] = hashlib.sha256(b"x").hexdigest()
    assert rsd.check_artifacts(d, [f]) == []


def test_the_viewer_script_is_compared_by_the_digest_the_set_records(tmp_path):
    f = tmp_path / "history-view.iife.js"
    f.write_bytes(b"(function(){})()")
    errs = rsd.check_artifacts(SET, [f])
    assert len(errs) == 1 and "history-view.iife.js: sha256" in errs[0] and "capsule-viewer-ts" in errs[0]


def test_a_file_that_is_neither_an_asset_nor_a_go_binary_cannot_be_compared(tmp_path):
    f = tmp_path / "other.bin"
    f.write_bytes(b"x")
    with pytest.raises(rsd.Cannot):
        rsd.check_artifacts(SET, [f])
    with pytest.raises(rsd.Cannot, match="no file"):
        rsd.check_artifacts(SET, [])


def test_the_main_module_built_from_a_checkout_names_no_version():
    assert rsd.parse_build_info("\tmod\tgithub.com/a/b\t(devel)\t\n\tdep\tgithub.com/c/d\tv1.0.0\th1:x\n") == {"github.com/c/d": "v1.0.0"}


# ---- packs ----------------------------------------------------------------------------------------------------------------
def test_a_compiled_pack_as_the_compiler_prints_it_must_carry_the_sets_definition_digest(tmp_path):
    pid, digest = next(iter(SET["packs"]["packs"].items()))
    f = tmp_path / "printed.json"
    f.write_text(json.dumps({"pack_id": pid, "pack_version": "1.0.0", "definition_digest": digest}))  # pack_compile.py's printed shape
    assert rsd.check_pack(SET, f) == []
    f.write_text(json.dumps({"pack_id": pid, "definition_digest": "0" * 64}))
    assert "definition digest" in rsd.check_pack(SET, f)[0]
    f.write_text(json.dumps({"pack_id": "asg/other/1.0.0", "definition_digest": digest}))
    assert "no such pack" in rsd.check_pack(SET, f)[0]
    f.write_text(json.dumps({"rows": [], "definition_digest": digest}))  # a compiled.json without the id: nothing to compare
    with pytest.raises(rsd.Cannot, match="pack_id"):
        rsd.check_pack(SET, f)


# ---- the second round's findings --------------------------------------------------------------------------------------------
def test_resolve_release_refuses_an_invalid_manifest():
    d = {"schema": "release-set/v1", "release_set": 10}
    with pytest.raises(rsd.Cannot, match="invalid manifest"):
        rsd.resolve_release(_resolver(doc(), [_release(10)], json.dumps(d).encode()), "o/r")


def test_a_resolved_set_that_was_edited_after_resolution_is_refused(tmp_path, capsys):
    d = doc()
    d["release_set"] = 10
    got = rsd.resolve_release(_resolver(d, [_release(10)], json.dumps(d).encode()), "o/r")
    got["components"]["capsule-viewer-go"]["go_version"] = "v0.30.0"  # the recorded digest is the old one
    got["components"]["capsule-viewer-go"]["tag"] = "go/v0.30.0"
    cfg = _product(tmp_path, viewer="v0.30.0", set_no=10)
    (tmp_path / "set.json").write_text(json.dumps(got))
    (tmp_path / "pins.json").write_text(json.dumps(cfg))
    assert rsd.main(["pins", str(tmp_path / "set.json"), str(tmp_path / "pins.json"), "--root", str(tmp_path)]) == 1
    assert "edited after it was resolved" in capsys.readouterr().err
    assert rsd.main(["artifacts", str(tmp_path / "set.json"), str(tmp_path / "pins.json")]) == 1


def test_the_committed_manifest_may_not_carry_a_resolved_member(tmp_path, capsys):
    d = doc()
    d["resolved"] = {"from": "main"}
    f = tmp_path / "set.json"
    f.write_text(json.dumps(d))
    assert rsd.main(["manifest", str(f)]) == 1
    assert "only a resolution writes one" in capsys.readouterr().err


def test_go_pins_against_a_set_resolved_from_main_match_a_pseudo_version_of_the_commit(tmp_path):
    d = doc()
    r = FakeRemote(d)
    r.heads[("action-state-group/capsule-viewer", "main")] = "b609c97901e0b6ada2175dd7878f969c7401bb83"
    got = rsd.resolve_main(r, d)
    gate = "v0.27.1-0.20261209000000-4203084308aa"
    cfg = _product(tmp_path, viewer="v0.33.1-0.20261201000000-b609c97901e0", gate=gate)
    assert _check(tmp_path, cfg, d=got) == []
    errs = _check(tmp_path, _product(tmp_path, viewer="v0.33.1-0.20261201000000-aaaaaaaaaaaa", gate=gate), d=got)
    assert any("capsule-viewer-go is v0.33.1-0.20261201000000-aaaaaaaaaaaa, the set carries a pseudo-version of b609c97901e0" in e for e in errs)


def test_a_quoted_module_path_does_not_hide_a_replace(tmp_path):
    cfg = _product(tmp_path)
    (tmp_path / "go.mod").write_text((tmp_path / "go.mod").read_text() + f'\nreplace "{VIEWER_MOD}" => ../capsule-viewer/go\n')
    assert _check(tmp_path, cfg) == ["go.mod: capsule-viewer-go is (replaced by a replace directive), the set carries v0.33.0"]


@pytest.mark.parametrize("line", ["curl -L .../capsulectl-latest", "capsulectl_tag=latest", "git clone https://x/capsulectl && git checkout main", "pip install git+https://x/r@main"])
def test_the_default_moving_references_include_latest_and_a_branch_checkout(tmp_path, line):
    cfg = _product(tmp_path, extra_files={"install.sh": f"{line}\n"})
    cfg["pins"].append({"component": "capsule-viewer-go", "file": "install.sh", "kind": "regex", "pattern": r"(?s)\A(.*)\Z"})
    assert any("install.sh:1: a moving reference" in e for e in _check(tmp_path, cfg))


def test_a_comment_that_says_latest_is_not_an_install_line(tmp_path):
    cfg = _product(tmp_path, extra_files={"install.sh": "# the latest release is read below\nV=v0.33.0\n"})
    cfg["pins"].append({"component": "capsule-viewer-go", "file": "install.sh", "kind": "regex", "pattern": r"V=(\S+)"})
    assert _check(tmp_path, cfg) == []


def test_the_set_pin_must_carry_a_digest_pattern(tmp_path):
    cfg = _product(tmp_path)
    del cfg["set_pin"]["digest_pattern"]
    with pytest.raises(rsd.Cannot, match="digest_pattern"):
        _check(tmp_path, cfg)


def test_an_allowed_copy_needs_a_full_source_commit(tmp_path):
    cfg = _product(tmp_path, extra_files={"vendor/capsule-viewer-spec/schema.json": "{}"})
    cfg["vendored"]["allowed_copies"] = [{"path": "vendor/capsule-viewer-spec/schema.json", "source_commit": "invalid", "sha256": hashlib.sha256(b"{}").hexdigest()}]
    assert any("vendor/capsule-viewer-spec/schema.json" in e for e in _check(tmp_path, cfg))


# ---- the third round -------------------------------------------------------------------------------------------------------
@pytest.mark.parametrize("version,ok", [
    ("v0.26.1-0.20261203053514-44756b774920", True),
    ("v0.26.1-20261203053514-44756b774920", False),  # without ".0." only vX.0.0 is a pseudo-version
    ("v1.0.0-20261203053514-44756b774920", True),
    ("v0.26.1-rc.0.20261203053514-44756b774920", True),
    ("v0.26.1-bogus-44756b774920", False),
    ("v0.26.1-0.20261203053514-aaaaaaaaaaaa", False),
    ("v0.26.1-0.2026-44756b774920", False),
    ("main", False),
    ("v00.0.0-20261203053514-44756b774920", False),
    ("v0.026.1-0.20261203053514-44756b774920", False),
    ("v0.26.01-0.20261203053514-44756b774920", False),
    ("v0.26.1-rc.01.0.20261203053514-44756b774920", False),
])
def test_pseudo_version_shapes(version, ok):
    assert rsd.is_pseudo(version, "44756b774920d73dceb435e30a2cdcbe26a3cbf4") is ok


def test_a_bogus_version_ending_in_the_commit_is_not_accepted_for_a_main_resolved_set(tmp_path):
    d = doc()
    r = FakeRemote(d)
    got = rsd.resolve_main(r, d)
    f = tmp_path / "bin"
    f.write_bytes(b"x")
    bogus = "v0.26.1-bogus-4203084308aa"
    errs = rsd.check_artifacts(got, [f], info=lambda p: {AAC_MOD: bogus})
    assert errs and "a pseudo-version of 4203084308aa" in errs[0]
    assert any(f"gate is {bogus}" in e for e in _check(tmp_path, _product(tmp_path, gate=bogus), d=got))


def test_a_go_escaped_module_path_does_not_hide_a_replace(tmp_path):
    cfg = _product(tmp_path)
    escaped = VIEWER_MOD.replace("-", "\\x2d")
    (tmp_path / "go.mod").write_text((tmp_path / "go.mod").read_text() + f'\nreplace "{escaped}" => ../capsule-viewer/go\n')
    assert _check(tmp_path, cfg) == ["go.mod: capsule-viewer-go is (replaced by a replace directive), the set carries v0.33.0"]


def test_a_replace_block_is_found_too(tmp_path):
    cfg = _product(tmp_path)
    (tmp_path / "go.mod").write_text((tmp_path / "go.mod").read_text() + f"\nreplace (\n\t{VIEWER_MOD} v0.33.0 => ../x\n)\n")
    assert any("(replaced by a replace directive)" in e for e in _check(tmp_path, cfg))


def test_a_resolved_set_needs_its_recorded_digest_and_a_main_resolution_records_one(tmp_path, capsys):
    d = doc()
    got = rsd.resolve_main(FakeRemote(d), d)
    assert got["resolved"]["manifest_sha256"] == rsd.manifest_digest(got)
    (tmp_path / "pins.json").write_text("{}")
    f = tmp_path / "set.json"
    got["packs"]["packs"][next(iter(got["packs"]["packs"]))] = "0" * 64  # a pack digest edited after resolution
    f.write_text(json.dumps(got))
    pf = tmp_path / "printed.json"
    pf.write_text(json.dumps({"pack_id": next(iter(got["packs"]["packs"])), "definition_digest": "0" * 64}))
    assert rsd.main(["pack", str(f), str(pf)]) == 1
    assert "edited after it was resolved" in capsys.readouterr().err
    del got["resolved"]["manifest_sha256"]
    f.write_text(json.dumps(got))
    assert rsd.main(["pack", str(f), str(pf)]) == 1
    assert "without the digest" in capsys.readouterr().err


def test_a_published_release_set_cannot_be_a_main_resolution():
    d = doc()
    d["release_set"] = 10
    main_doc = rsd.resolve_main(FakeRemote(d), d)
    with pytest.raises(rsd.Cannot, match="resolved member"):
        rsd.resolve_release(_resolver(d, [_release(10)], json.dumps(main_doc).encode()), "o/r")


def test_a_third_party_reference_in_an_install_file_is_not_drift(tmp_path):
    cfg = _product(tmp_path, extra_files={"install.sh": "V=v0.33.0\ndocker run postgres:latest\n"})
    cfg["pins"].append({"component": "capsule-viewer-go", "file": "install.sh", "kind": "regex", "pattern": r"V=(\S+)"})
    assert _check(tmp_path, cfg) == []


# ---- round 3 findings ------------------------------------------------------------------------------------------------------
def test_an_excluded_version_is_not_the_pin(tmp_path):
    cfg = _product(tmp_path)
    g = tmp_path / "go.mod"
    g.write_text(g.read_text().replace(f"{VIEWER_MOD} v0.33.0", f"{VIEWER_MOD} v0.29.0") + f"\nexclude (\n\t{VIEWER_MOD} v0.33.0\n)\n")
    assert _check(tmp_path, cfg) == ["go.mod: capsule-viewer-go is v0.29.0, the set carries v0.33.0"]


def test_a_comment_mentioning_an_arrow_is_not_a_replace(tmp_path):
    cfg = _product(tmp_path)
    g = tmp_path / "go.mod"
    g.write_text(g.read_text().replace(f"{VIEWER_MOD} v0.33.0", f"{VIEWER_MOD} v0.33.0 // old => new after the upgrade"))
    assert _check(tmp_path, cfg) == []


def test_a_branch_checkout_on_its_own_line_is_moving_in_a_file_that_installs_a_component(tmp_path):
    cfg = _product(tmp_path, extra_files={"install.sh": "V=v0.33.0\ngit clone https://x/capsule-viewer\ncd capsule-viewer\ngit checkout main\n"})
    cfg["pins"].append({"component": "capsule-viewer-go", "file": "install.sh", "kind": "regex", "pattern": r"V=(\S+)"})
    assert any("install.sh:4: a moving reference" in e for e in _check(tmp_path, cfg))


@pytest.mark.parametrize("line", ["git -C capsule-viewer checkout main", "git clone --branch=main https://x/capsule-viewer", "git clone -b main https://x/capsule-viewer", "git switch master"])
def test_checkout_forms_with_a_directory_flag_or_an_equals_sign_are_moving(tmp_path, line):
    cfg = _product(tmp_path, extra_files={"install.sh": f"V=v0.33.0\n# capsule-viewer\n{line}\n"})
    cfg["pins"].append({"component": "capsule-viewer-go", "file": "install.sh", "kind": "regex", "pattern": r"V=(\S+)"})
    assert any("install.sh:3: a moving reference" in e for e in _check(tmp_path, cfg))


@pytest.mark.parametrize("line", ["git checkout -- docs/main", "git checkout -- main.go", "git checkout v0.33.0", "git -C capsule-viewer checkout v0.33.0"])
def test_a_path_or_a_tag_checkout_is_not_a_branch(tmp_path, line):
    cfg = _product(tmp_path, extra_files={"install.sh": f"V=v0.33.0\n# capsule-viewer\n{line}\n"})
    cfg["pins"].append({"component": "capsule-viewer-go", "file": "install.sh", "kind": "regex", "pattern": r"V=(\S+)"})
    assert _check(tmp_path, cfg) == []


# ---- this repository as the builder of capsulectl -------------------------------------------------------------------------
@pytest.mark.parametrize("name,version", [("capsule_viewer_go", "v0.34.0"), ("capsule_cli", None), ("capsule_engine", "v0.9.0")])
def test_a_cut_whose_capsulectl_go_mod_differs_from_the_set_fails(name, version):
    d = doc()
    remote = FakeRemote(d)
    remote.ctl_go_mod = ctl_go_mod(d, **{name: version})
    errs = rsd.verify_online(d, remote)
    assert len(errs) == 1 and errs[0].startswith(f"{name.replace('_', '-')}: capsulectl ")


@pytest.mark.parametrize("old_layout", [False, True])
def test_a_cut_reads_capsulectls_go_mod_where_the_commit_keeps_it(old_layout):
    # evidencebook#1294: plugin/go/go.mod, or capsulectl/go.mod at a commit from before the folder moved
    d = doc()
    remote = FakeRemote(d)
    remote.old_layout = old_layout
    assert rsd.verify_online(d, remote) == []
    remote.ctl_go_mod = ctl_go_mod(d, capsule_viewer_go="v0.34.0")
    errs = rsd.verify_online(d, remote)
    assert len(errs) == 1 and errs[0].startswith("capsule-viewer-go: capsulectl ")


def test_the_repository_that_builds_capsulectl_may_run_ahead_and_not_behind(tmp_path):
    cfg, remote, lister = _component(tmp_path, viewer="v0.33.1")
    cfg["component"] = "capsulectl"
    assert _run(tmp_path, cfg, remote, lister) == []
    cfg, remote, lister = _component(tmp_path, viewer="v0.32.0")
    cfg["component"] = "capsulectl"
    assert any("older than the set" in e for e in _run(tmp_path, cfg, remote, lister))


VIEWER_VERSION = SET["components"]["capsule-viewer-go"]["go_version"]


def _from_viewer(module, version):
    return "https://github.com/" + VIEWER_REPO, NEW


def _built(tmp_path, viewer=VIEWER_VERSION, on_main=True):
    p = tmp_path / "capsulectl-deal-v0.0.0-ci-linux-amd64"
    p.write_bytes(b"built here")
    remote = FakeRemote(SET)
    if on_main:
        remote.ancestors.add((VIEWER_REPO, NEW))
    return p, lambda _: {VIEWER_MOD: viewer}, remote


def _built_errors(p, info, remote, component="capsulectl", lister=_from_viewer):
    return rsd.check_artifacts(SET, [p], info=info, component=component, remote=remote, lister=lister)


@pytest.mark.parametrize("viewer", [VIEWER_VERSION, "v0.34.0", "v0.34.1-0.20261209000000-" + NEW[:12]])
def test_a_built_binary_may_link_an_equal_or_newer_module(tmp_path, viewer):
    assert _built_errors(*_built(tmp_path, viewer=viewer)) == []


@pytest.mark.parametrize("kwargs,fragment", [
    ({"viewer": "v0.32.0"}, "older than the set"),
    ({"viewer": "v0.34.1-0.20261209000000-" + NEW[:12], "on_main": False}, "is not on"),
    ({"viewer": "(replaced)"}, "not both versions"),
])
def test_deliberate_drift_a_built_binary_behind_off_main_or_replaced_fails(tmp_path, kwargs, fragment):
    errs = _built_errors(*_built(tmp_path, **kwargs))
    assert len(errs) == 1 and fragment in errs[0]


def test_a_built_binary_may_link_a_patch_release_tagged_beside_main(tmp_path):
    p, info, remote = _built(tmp_path, viewer="v0.33.1", on_main=False)
    errs = _built_errors(p, info, remote)
    assert len(errs) == 1 and "no such tag" in errs[0]
    remote.tags[(VIEWER_REPO, "go/v0.33.1")] = NEW
    assert _built_errors(p, info, remote) == []


def test_a_built_binary_whose_newer_module_cannot_be_looked_up_never_passes(tmp_path):
    def offline(module, version):
        raise rsd.Cannot("offline")

    with pytest.raises(rsd.Cannot):
        _built_errors(*_built(tmp_path, viewer="v0.34.0"), lister=offline)


def test_a_built_binary_linking_the_renamed_path_is_held_to_the_new_repository_not_to_the_sets_version(tmp_path):
    want = SET["components"]["capsule-engine"]["go_version"]
    p = tmp_path / "capsule-engine-v0.0.0-ci-linux-amd64"
    p.write_bytes(b"built here")

    def refuses(module, version):
        raise rsd.Drift(f"{module}@{version}: unknown revision")

    errs = rsd.check_artifacts(SET, [p], info=lambda _: {ENGINE_NEW: want}, component="capsulectl", remote=FakeRemote(SET), lister=refuses)
    assert len(errs) == 1 and "which Go refuses" in errs[0]
    ok = tmp_path / "engine-ok"
    ok.write_bytes(b"built here too")
    remote = FakeRemote(SET)
    remote.ancestors.add((HOME, NEW))
    assert rsd.check_artifacts(SET, [ok], info=lambda _: {ENGINE_NEW: "v0.0.0-20261222031641-" + NEW[:12]}, component="capsulectl",
                               remote=remote, lister=lambda m, v: (f"https://github.com/{HOME}", NEW)) == []


def test_without_a_component_a_newer_linked_module_is_still_drift(tmp_path):
    assert len(_built_errors(*_built(tmp_path, viewer="v0.34.0"), component=None)) == 1


def test_a_component_binary_still_needs_a_set_module_and_a_listed_assets_digest(tmp_path):
    p, _, remote = _built(tmp_path)
    errs = _built_errors(p, lambda _: {}, remote)
    assert len(errs) == 1 and "links none of the modules" in errs[0]
    asset = tmp_path / "capsulectl-v0.1.8-linux-amd64"
    asset.write_bytes(b"not the released bytes")
    errs = _built_errors(asset, lambda _: {VIEWER_MOD: VIEWER_VERSION}, remote)
    assert len(errs) == 1 and "sha256" in errs[0]


# ---- artifacts --pins, through the command line --------------------------------------------------------------------------
def _cli_artifacts(tmp_path, monkeypatch, component, d=SET, digest=None):
    cfg, remote, _ = _component(tmp_path)
    if component is None:
        del cfg["component"]
    else:
        cfg["component"] = component
    remote.ancestors.add((VIEWER_REPO, NEW))
    (tmp_path / "release-set.pin").write_text(f"release_set=1\nmanifest_sha256={digest or rsd.manifest_digest(d)}\n")
    (tmp_path / "pins.json").write_text(json.dumps(cfg))
    (tmp_path / "set.json").write_text(json.dumps(d))
    binary = tmp_path / "capsulectl-deal-v0.0.0-ci-linux-amd64"
    binary.write_bytes(b"built here")
    monkeypatch.setattr(rsd.subprocess, "run", lambda *a, **k: subprocess.CompletedProcess(
        a, 0, f"x: go1.27\n\tdep\t{VIEWER_MOD}\tv0.34.0\th1:x\n", ""))
    monkeypatch.setattr(rsd.check_artifacts, "__defaults__", (rsd.build_info, None, None, _from_viewer))
    return rsd.main(["artifacts", str(tmp_path / "set.json"), str(binary), "--pins", str(tmp_path / "pins.json"),
                     "--root", str(tmp_path)], remote=remote)


def test_artifacts_with_a_component_pin_file_accepts_a_newer_module(tmp_path, monkeypatch):
    assert _cli_artifacts(tmp_path, monkeypatch, "capsulectl") == 0


def test_artifacts_with_a_consumers_pin_file_stays_strict(tmp_path, monkeypatch):
    assert _cli_artifacts(tmp_path, monkeypatch, None) == 1


def test_artifacts_refuses_a_set_pin_with_another_digest(tmp_path, monkeypatch, capsys):
    assert _cli_artifacts(tmp_path, monkeypatch, "capsulectl", digest="0" * 64) == 1
    assert "pins manifest digest" in capsys.readouterr().err


def test_a_component_never_compares_artifacts_with_a_resolved_set(tmp_path, monkeypatch, capsys):
    d = copy.deepcopy(SET)
    d["resolved"] = {"from": "release-set/v1", "manifest_sha256": rsd.manifest_digest(SET)}
    assert _cli_artifacts(tmp_path, monkeypatch, "capsulectl", d=d) == 2
    assert "published set" in capsys.readouterr().err


# ---- scripts/check-release-set.sh -----------------------------------------------------------------------------------------
def _script(tmp_path, manifest, *args):
    """The script in a product of its own that pins SET (so a later set in release-set/ changes nothing here), with a stand-in
    ``gh`` that hands out ``manifest`` for that pin's release only; its last argument is the download directory."""
    root = tmp_path / "product"
    (root / "scripts").mkdir(parents=True, exist_ok=True)
    for name in ("check-release-set.sh", "release_set_drift.py"):
        shutil.copy2(Path(__file__).resolve().parent / name, root / "scripts" / name)
    shutil.copytree(REPO / "release-set", root / "release-set", dirs_exist_ok=True)
    cfg, _, _ = _component(root)
    (root / "release-set-pins.json").write_text(json.dumps(cfg))
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir(exist_ok=True)
    (tmp_path / "manifest.json").write_text(json.dumps(manifest))
    gh = bin_dir / "gh"
    gh.write_text('#!/bin/sh\n[ "$3" = release-set/v1 ] || exit 9\neval "dir=\\${$#}"\ncp "$MANIFEST" "$dir/release-set.json"\n')
    gh.chmod(0o755)
    env = dict(os.environ, PATH=f"{bin_dir}{os.pathsep}{os.environ['PATH']}", MANIFEST=str(tmp_path / "manifest.json"))
    return subprocess.run([str(root / "scripts" / "check-release-set.sh"), *args], env=env, capture_output=True, text=True, timeout=300)


def test_the_script_refuses_a_manifest_that_is_not_the_pinned_one(tmp_path):
    d = copy.deepcopy(SET)
    d["packs"]["commit"] = "b" * 40
    got = _script(tmp_path, d)
    assert got.returncode == 1 and "pins manifest digest" in got.stderr, got.stderr
    binary = tmp_path / "capsulectl-deal-v0.0.0-ci-linux-amd64"
    binary.write_bytes(b"not a Go binary")
    got = _script(tmp_path, d, "--artifacts", str(binary))
    assert got.returncode == 1 and "pins manifest digest" in got.stderr, got.stderr


def test_the_script_passes_a_product_that_pins_the_set_and_refuses_a_bad_call(tmp_path):
    got = _script(tmp_path, SET)
    assert got.returncode == 0, got.stderr
    assert _script(tmp_path, SET, "--artifacts").returncode == 2


def test_one_module_version_is_looked_up_once_for_all_binaries(tmp_path):
    p, info, remote = _built(tmp_path, viewer="v0.34.0")
    other = tmp_path / "capsulectl-book-v0.0.0-ci-linux-amd64"
    other.write_bytes(b"built here too")
    asked = []

    def lister(module, version):
        asked.append(module)
        return _from_viewer(module, version)

    assert rsd.check_artifacts(SET, [p, other], info=info, component="capsulectl", remote=remote, lister=lister) == []
    assert len(asked) == 1


# ---- the capsule-emit/go to capsule-evidence/go move (evidencebook#1940) ----------------------------------------------------
EVIDENCE_MOD = "github.com/action-state-group/capsule-evidence/go"
EVIDENCE = {"repo": "action-state-group/capsule-evidence", "tag": "go/v0.8.0", "commit": "c4eb14788f32b37cd54ccdeebf190d03d95897c8",
            "go_module": EVIDENCE_MOD, "go_version": "v0.8.0"}


def with_evidence(**changes) -> dict:
    d = doc()
    d["components"]["capsule-evidence-go"] = {**EVIDENCE, **changes}
    return d


def test_a_set_may_carry_capsule_evidence_beside_capsule_emit_and_old_sets_stay_valid():
    assert rsd.check_set(doc()) == []
    assert rsd.check_set(with_evidence()) == []


def test_the_committed_manifest_names_capsule_evidence_go_v0_19_0_and_the_core_from_its_own_release():
    c = json.loads(rsd.MANIFEST.read_text())["components"]
    assert c["capsule-evidence-go"] == {**EVIDENCE, "tag": "go/v0.19.0", "go_version": "v0.19.0",
                                        "commit": "f8e65cd4fd121cf7c3b2c1b417537cefc3517363"} and "capsule-emit-go" in c
    # a company set (evidencebook#1297): the core is capsule-evidence's, its three binaries listed
    assert c["capsule-evidence-capsulectl"]["tag"] == "capsulectl/v0.1.33" and c["capsulectl"]["tag"] == "actionstate/v0.54.0"
    assert {a.rsplit("-v0.1.33-", 1)[-1] for a in c["capsule-evidence-capsulectl"]["assets"] if "-v0.1.33-" in a} \
        == {"darwin-arm64", "linux-amd64", "linux-arm64"}
    assert rsd.check_set(json.loads(rsd.MANIFEST.read_text()), committed=True) == []


def test_the_committed_manifest_pins_a_viewer_that_reads_standard_history_6():
    # set 6's viewer v0.41.0 reads only standard_history/1 to /5; v0.42.0 reads /6 and the named-UTC ruling needs 0.42.1 or later (evidencebook#2184)
    c = json.loads(rsd.MANIFEST.read_text())["components"]
    ver = lambda v: tuple(int(x) for x in v.removeprefix("v").split("."))  # noqa: E731
    assert ver(c["capsule-viewer-go"]["go_version"]) >= (0, 42, 1)
    assert ver(c["capsule-viewer-ts"]["npm"]["version"]) >= (0, 42, 1)
    # one minor; a TypeScript-only patch (0.43.1: the words command) has no Go tag, and capsulectl links the Go module it built with.
    # A company release links the viewer under its path in actionstate, which the set's entry cannot name yet (the pinned
    # validator accepts the old module path only), so there the Go entry may stay at the last tag of the old path.
    go, ts = ver(c["capsule-viewer-go"]["go_version"]), ver(c["capsule-viewer-ts"]["npm"]["version"])
    tag = c["capsulectl"]["tag"]
    assert go <= ts
    if tag.startswith("actionstate/"):  # one company version: the npm package is the release's (docs/design/one-release.md)
        assert ts == ver(tag.rsplit("/", 1)[1])
    else:
        assert go[:2] == ts[:2]


def test_capsule_evidence_go_must_name_its_module_and_an_exact_version():
    assert rsd.check_set(with_evidence(go_module=EMIT_MOD)) == [f"components.capsule-evidence-go: go_module must be {EVIDENCE_MOD}"]
    d = with_evidence()
    del d["components"]["capsule-evidence-go"]["go_version"]
    assert "components.capsule-evidence-go: must name the exact go_version a build links" in rsd.check_set(d)


def test_a_set_still_needs_capsule_emit_go():
    d = with_evidence()
    del d["components"]["capsule-emit-go"]
    assert rsd.check_set(d)


@pytest.mark.parametrize("builders", ["emit_only", "evidence_at_the_set_version"])
def test_a_cut_accepts_builders_that_do_not_or_do_require_capsule_evidence(builders):
    d = with_evidence()
    remote = FakeRemote(d)
    remote.go_mod = cli_go_mod(d)
    remote.ctl_go_mod = ctl_go_mod(d, **({"capsule_evidence_go": None} if builders == "emit_only" else {}))
    if builders == "evidence_at_the_set_version":
        remote.go_mod += f"require {EVIDENCE_MOD} v0.8.0\n".encode()
    assert rsd.verify_online(d, remote) == []


@pytest.mark.parametrize("who", ["capsule-cli", "capsulectl"])
def test_a_cut_whose_builder_requires_another_capsule_evidence_version_fails(who):
    d = with_evidence()
    remote = FakeRemote(d)
    remote.go_mod = cli_go_mod(d) + f"require {EVIDENCE_MOD} v0.7.0\n".encode()
    remote.ctl_go_mod = ctl_go_mod(d, capsule_evidence_go="v0.7.0")
    errs = rsd.verify_online(d, remote)
    assert any(e.startswith(f"capsule-evidence-go: {who}") and "v0.7.0" in e for e in errs)


# ---- the packs entry names this repository (evidencebook#1987) -----------------------------------------------------------
class RepoRemote(FakeRemote):
    """A FakeRemote whose files are keyed by (repo, commit, path), so a read from the wrong repository or commit fails, and
    whose file reads are recorded."""

    def __init__(self, d: dict, files: dict):
        super().__init__(d)
        self.files, self.file_reads = files, []

    def file(self, repo, commit, path):
        self.file_reads.append((repo, commit, path))
        if (repo, commit, path) not in self.files:
            raise rsd.Cannot(f"no {path} at {repo}@{commit[:12]}")
        return self.files[(repo, commit, path)]


def test_the_committed_set_takes_its_packs_from_this_repository_not_the_archived_skills_repository():
    committed = json.loads(rsd.MANIFEST.read_text())
    assert committed["packs"]["repo"] == EB
    assert "evidencebook-skills" not in json.dumps(committed)
    assert rsd.check_set(committed, committed=True) == []


def test_a_pack_change_in_this_repository_is_caught_by_the_resolved_main_set(tmp_path, capsys):
    """packs and capsulectl share this repository: one read gives both its head, and the packs are the catalog at that head,
    so a pack compiled from the pinned digest no longer matches once a pack changes here."""
    d = doc()
    d["packs"]["repo"] = EB
    assert d["components"]["capsulectl"]["repo"] == EB
    old_pid, old_digest = next(iter(d["packs"]["packs"].items()))
    head = "a" * 40
    new_catalog = json.dumps({"packs": [
        *({"id": i, "definition_digest": g} for i, g in d["packs"]["packs"].items() if i != old_pid),
        {"id": old_pid, "definition_digest": "1" * 64},
        {"id": "a-new-pack", "definition_digest": "2" * 64},
    ]}).encode()
    r = RepoRemote(d, {(EB, head, d["packs"]["catalog"]): new_catalog})
    for key in list(r.heads):
        r.heads[key] = "e" * 40
    r.heads[(EB, "main")] = head
    got = rsd.resolve_main(r, d)
    assert r.reads.count(EB) == 1, "packs and capsulectl are read once"
    assert got["packs"]["commit"] == got["components"]["capsulectl"]["commit"] == head
    assert got["packs"]["packs"][old_pid] == "1" * 64 and got["packs"]["packs"]["a-new-pack"] == "2" * 64
    assert r.file_reads == [(EB, head, d["packs"]["catalog"])], "the catalog is read from this repository only"
    assert rsd.check_set(got) == []
    resolved = tmp_path / "resolved.json"
    resolved.write_text(json.dumps(got))
    printed = tmp_path / "printed.json"
    printed.write_text(json.dumps({"pack_id": old_pid, "definition_digest": old_digest}))
    assert rsd.main(["pack", str(resolved), str(printed)]) == 1
    assert f"{old_pid}: definition digest {old_digest}, the set carries {'1' * 64}" in capsys.readouterr().err
    printed.write_text(json.dumps({"pack_id": old_pid, "definition_digest": "1" * 64}))
    assert rsd.main(["pack", str(resolved), str(printed)]) == 0


def test_the_packs_catalog_is_read_from_the_repository_the_entry_names():
    d = doc()
    d["packs"]["repo"] = EB
    ok = RepoRemote(d, {(EB, d["packs"]["commit"], d["packs"]["catalog"]): catalog_bytes(d)})
    assert rsd._packs_online(d["packs"], ok) == []
    assert ok.file_reads == [(EB, d["packs"]["commit"], d["packs"]["catalog"])]
    d["packs"]["repo"] = "action-state-group/evidencebook-skills"
    errs = rsd._packs_online(d["packs"], ok)
    assert errs and "evidencebook-skills" in errs[0], errs


# ---- the capsulectl core from capsule-evidence (evidencebook#1950, ruling u1669) ------------------------------------------

CORE_MOD = "github.com/action-state-group/capsule-evidence/capsulectl"


def split_set(ctl="v0.1.20", cli="v0.1.19", core="v0.1.18") -> dict:
    """A set whose capsulectl core is capsule-evidence's own release: three different numbers, each entry listing the assets
    its own release carries (the core binary is the core's, the result launcher is capsule-cli's)."""
    d = release_of(cli, launcher=True)
    names = lambda ver, bins: {f"{b}-{ver}-{pl}": hashlib.sha256(f"{b}-{ver}-{pl}".encode()).hexdigest()
                               for b in bins for pl in rsd.PLATFORMS}
    ctl_c, cli_c = d["components"]["capsulectl"], d["components"]["capsule-cli"]
    ctl_c["tag"] = f"capsulectl/{ctl}"
    ctl_c["assets"] = names(ctl, rsd.CTL_BINARIES_SPLIT + (rsd.LAUNCHER,))
    cli_c["assets"] = names(cli, rsd.CLI_BINARIES_SPLIT)
    d["components"][rsd.CORE] = {
        "repo": "action-state-group/capsule-evidence", "tag": f"capsulectl/{core}", "commit": "c" * 40, "release": True,
        "go_module": CORE_MOD, "go_version": core, "assets": names(core, ("capsulectl",))}
    return d


def test_a_set_whose_core_is_capsule_evidences_needs_no_matching_numbers():
    d = split_set()
    versions = {n: d["components"][n]["tag"].rsplit("/", 1)[-1] for n in ("capsulectl", "capsule-cli", rsd.CORE)}
    assert len(set(versions.values())) == 3, versions
    assert rsd.check_set(d) == []


def test_a_set_without_the_core_keeps_one_version_for_capsule_cli_and_capsulectl():
    d = release_of("v0.1.15", launcher=True)
    d["components"]["capsulectl"]["tag"] = "capsulectl/v0.1.16"
    assert any("are not one version" in e for e in rsd.check_set(d))


@pytest.mark.parametrize("mutate,fragment", [
    (lambda d: d["components"][rsd.CORE]["assets"].pop("capsulectl-v0.1.18-linux-arm64"), f"{rsd.CORE}: must list asset capsulectl-v0.1.18-linux-arm64"),
    (lambda d: d["components"]["capsule-cli"]["assets"].pop("capsulectl-result-v0.1.19-darwin-arm64"), "capsule-cli: must list asset capsulectl-result-v0.1.19-darwin-arm64"),
    (lambda d: d["components"][rsd.CORE].pop("release"), f"{rsd.CORE}: must be a published release"),
    (lambda d: d["components"][rsd.CORE].update(go_version="v0.1.17"), "is not the tag's version v0.1.18"),
    (lambda d: d["components"][rsd.CORE].update(go_module="github.com/other/core"), "go_module must be " + CORE_MOD),
    (lambda d: d["components"][rsd.CORE].update(repo="action-state-group/capsule-cli"), "the core is action-state-group/capsule-evidence's release"),
    (lambda d: d["components"][rsd.CORE].update(tag="v0.1.18"), "with the tag capsulectl/<go_version>"),
    (lambda d: d["components"]["capsulectl"]["assets"].update({"capsulectl-v0.1.20-linux-amd64": "1" * 64,
                                                               "capsulectl-v0.1.18-linux-amd64": "2" * 64}), "listed with another digest elsewhere"),
])
def test_a_split_set_is_held_to_the_core_and_the_result_launcher(mutate, fragment):
    d = split_set()
    mutate(d)
    assert any(fragment in e for e in rsd.check_set(d)), rsd.check_set(d)


def test_the_core_pin_is_the_cut_check_capsulectls_go_mod_must_require_the_cores_version():
    d = split_set()
    assert rsd.verify_online(d, FakeRemote(d)) == []
    remote = FakeRemote(d)
    remote.ctl_go_mod = ctl_go_mod(d).replace(f"{CORE_MOD} v0.1.18".encode(), f"{CORE_MOD} v0.1.17".encode())
    errs = rsd.verify_online(d, remote)
    assert errs == [f"{rsd.CORE}: capsulectl {d['components']['capsulectl']['commit'][:12]} requires {CORE_MOD} v0.1.17, the set says v0.1.18"], errs
    remote.ctl_go_mod = ctl_go_mod(d, capsule_evidence_capsulectl=None)
    assert any("requires" in e and "not at all" in e for e in rsd.verify_online(d, remote))


def test_a_pin_for_a_component_the_pinned_set_lacks_is_skipped_only_when_marked_optional(tmp_path):
    cfg = _product(tmp_path)
    cfg["pins"].append({"component": rsd.CORE, "file": "go.mod", "kind": "gomod", "module": CORE_MOD, "optional": True})
    assert _check(tmp_path, cfg) == []  # SET has no core component: nothing to compare yet
    d = split_set()
    text = (tmp_path / "go.mod").read_text()
    (tmp_path / "go.mod").write_text(text.replace("\n)\n", f"\n\t{CORE_MOD} v0.1.17\n)\n"))
    errs = _check(tmp_path, cfg, d=d)
    assert any(f"{rsd.CORE} is v0.1.17, the set carries v0.1.18" in e for e in errs), errs
    del cfg["pins"][-1]["optional"]
    with pytest.raises(KeyError):
        _check(tmp_path, cfg)


def test_a_component_pin_file_may_carry_an_optional_pin_the_pinned_set_lacks(tmp_path):
    """The real pin file is a component's (capsulectl): its optional core pin must not stop the comparison while the pinned set
    (sets 1 to 5) has no core entry, and must hold the pin to the set once it does."""
    cfg, remote, lister = _component(tmp_path)
    cfg["pins"].append({"component": rsd.CORE, "file": "go.mod", "kind": "gomod", "module": CORE_MOD, "optional": True})
    assert _run(tmp_path, cfg, remote, lister) == []
    cfg["pins"][-1].pop("optional")
    with pytest.raises(rsd.Cannot):
        _run(tmp_path, cfg, remote, lister)


def test_a_set_that_carries_the_core_no_longer_requires_the_builders_to_link_capsule_emit():
    """capsule-cli and capsulectl moved to capsule-evidence/go: the set that adds the core is cut against their real go.mod files."""
    d = split_set()
    remote = FakeRemote(d)
    remote.go_mod = cli_go_mod(d, capsule_emit_go=None)
    remote.ctl_go_mod = ctl_go_mod(d, capsule_emit_go=None)
    assert rsd.verify_online(d, remote) == []
    still_linked = ctl_go_mod(d, capsule_emit_go="v0.0.1")
    remote.ctl_go_mod = still_linked
    assert any("capsule-emit-go: capsulectl" in e for e in rsd.verify_online(d, remote)), "a go.mod that still names it must match the set"
    # without the core (sets 1 to 5) the module stays required
    old = doc()
    old_remote = FakeRemote(old)
    old_remote.go_mod = cli_go_mod(old, capsule_emit_go=None)
    assert any("capsule-emit-go: " in e and "not at all" in e for e in rsd.verify_online(old, old_remote))


def test_capsulectl_go_mod_need_not_name_the_viewer_since_the_launchers_moved_out():
    """The deal and report launchers moved to deal/go and report/go (evidencebook#1293); only they link the viewer."""
    d = doc()
    remote = FakeRemote(d)
    remote.ctl_go_mod = ctl_go_mod(d, capsule_viewer_go=None)
    assert rsd.verify_online(d, remote) == []
    remote.ctl_go_mod = ctl_go_mod(d, capsule_viewer_go="v0.0.1")
    assert any("capsule-viewer-go: capsulectl" in e for e in rsd.verify_online(d, remote)), "a go.mod that still names it must match the set"


@pytest.mark.parametrize("path", rsd.LAUNCHER_MODS)
def test_a_launcher_module_must_require_the_sets_viewer(path):
    d = doc()
    remote = FakeRemote(d)
    remote.launcher_go_mod[path] = ctl_go_mod(d, capsule_viewer_go="v0.0.1")
    assert any("capsule-viewer-go: capsulectl (" + path in e for e in rsd.verify_online(d, remote))
    remote.launcher_go_mod[path] = ctl_go_mod(d, capsule_viewer_go=None)
    assert any("capsule-viewer-go: capsulectl (" + path in e and "not at all" in e for e in rsd.verify_online(d, remote))


def test_a_commit_from_before_the_move_has_no_launcher_modules():
    d = doc()
    remote = FakeRemote(d)
    remote.launcher_go_mod = {p: None for p in rsd.LAUNCHER_MODS}
    assert rsd.verify_online(d, remote) == []


def test_one_launcher_module_without_the_other_is_refused_and_a_pre_move_commit_keeps_the_viewer_in_capsulectls_go_mod():
    d = doc()
    remote = FakeRemote(d)
    remote.launcher_go_mod["deal/go/go.mod"] = None
    assert any("has report/go/go.mod but not deal/go/go.mod" in e for e in rsd.verify_online(d, remote))
    remote.launcher_go_mod = {p: None for p in rsd.LAUNCHER_MODS}
    remote.ctl_go_mod = ctl_go_mod(d, capsule_viewer_go=None)
    assert any("capsule-viewer-go: capsulectl" in e and "not at all" in e for e in rsd.verify_online(d, remote))


# ---- a company release (actionstate/vX.Y.Z, evidencebook#1297) -------------------------------------------------------
COMPANY_V = "v0.2.0"


def company_doc() -> dict:
    """The committed set re-cut as a company release: every launcher under capsulectl, the core from capsule-evidence,
    no capsule-cli."""
    d = json.loads((REPO / "release-set" / "release-set.json").read_text())
    d["components"].pop("capsule-cli", None)  # a committed company set has none already
    d["release_set"] = 12  # before engine_version: a test that wants it states it itself
    d["components"]["capsule-engine"].pop("engine_version", None)
    ctl = d["components"]["capsulectl"]
    ctl["repo"], ctl["tag"] = rsd.COMPANY_REPO, f"actionstate/{COMPANY_V}"
    ctl["assets"] = {f"{b}-{COMPANY_V}-{pl}": hashlib.sha256(f"{b}{pl}".encode()).hexdigest()
                     for b in rsd.COMPANY_BINARIES for pl in rsd.PLATFORMS}
    for archive in ("standard-history", "deal-view"):
        ctl["assets"][f"{archive}-{COMPANY_V}.tar.gz"] = hashlib.sha256(archive.encode()).hexdigest()
    return d


def pairing_of(d: dict) -> dict:
    ctl, core = d["components"]["capsulectl"], d["components"][rsd.CORE]
    return {"schema": rsd.PAIRING_SCHEMA, "tag": ctl["tag"], "commit": ctl["commit"],
            "company_version": COMPANY_V[1:],
            "signer": {"repository": rsd.COMPANY_REPO, "workflow": ".github/workflows/release.yml"},
            "core": {"version": core["go_version"], "release_tag": core["tag"], "repository": core["repo"],
                     "signer": {"repository": rsd.CORE_REPO, "workflow": ".github/workflows/capsulectl-release.yml"}},
            "assets": [{"name": n, "sha256": h, "origin": o} for o, c in (("company", ctl), ("core", core))
                       for n, h in c["assets"].items()]}


def company_remote(d: dict, pairing: dict) -> FakeRemote:
    remote = FakeRemote(d)
    ctl = d["components"]["capsulectl"]
    remote.rels[(ctl["repo"], ctl["tag"])]["assets"]["pairing.json"] = {"url": "https://dl/pairing.json", "digest": ""}
    remote.download = lambda url: json.dumps(pairing).encode()
    return remote


def test_a_company_set_is_valid_and_names_no_capsule_cli():
    assert rsd.check_set(company_doc()) == []


@pytest.mark.parametrize("launcher", [b for b in rsd.COMPANY_BINARIES])
def test_a_company_set_missing_any_launcher_asset_fails(launcher):
    d = company_doc()
    del d["components"]["capsulectl"]["assets"][f"{launcher}-{COMPANY_V}-darwin-arm64"]
    assert any(f"must list asset {launcher}-{COMPANY_V}-darwin-arm64" in e for e in rsd.check_set(d))


def test_a_company_set_with_capsule_cli_or_without_the_core_or_from_another_repository_fails():
    base = company_doc()
    d = copy.deepcopy(base)
    d["components"]["capsule-cli"] = copy.deepcopy(SET["components"]["capsule-cli"])
    assert any("names no capsule-cli" in e for e in rsd.check_set(d))
    d = copy.deepcopy(base)
    del d["components"][rsd.CORE]
    assert any("takes the core from" in e for e in rsd.check_set(d))
    d = copy.deepcopy(base)
    d["components"]["capsulectl"]["repo"] = "action-state-group/evidencebook"
    assert any("a company release is" in e for e in rsd.check_set(d))


def test_a_company_asset_listed_twice_with_two_digests_fails():
    d = company_doc()
    name = f"capsulectl-judge-{COMPANY_V}-linux-amd64"
    d["components"][rsd.CORE]["assets"][name] = "0" * 64
    assert any(f"asset {name} is listed with another digest elsewhere" in e for e in rsd.check_set(d))


def test_a_set_of_an_older_release_still_needs_capsule_cli():
    d = doc()
    del d["components"]["capsule-cli"]
    assert any("missing capsule-cli" in e for e in rsd.check_set(d))


def test_online_checks_a_company_set_without_capsule_cli():
    d = company_doc()
    d["packs"]["catalog_sha256"] = hashlib.sha256(catalog_bytes(d)).hexdigest()
    assert rsd.verify_online(d, company_remote(d, pairing_of(d))) == []


@pytest.mark.parametrize("mutate, fragment", [
    (lambda p: p.update(commit="0" * 40), "commit is"),
    (lambda p: p["core"].update(version="v0.0.1"), "core version is"),
    (lambda p: p["assets"].pop(0), "is absent"),
    (lambda p: p["assets"][-1].update(sha256="0" * 64), "the set's " + rsd.CORE),
    (lambda p: p.update(schema="actionstate-pairing/2"), "schema is"),
    (lambda p: p.pop("core"), "cannot be compared"),
    (lambda p: p.update(company_version="9.9.9"), "company_version is"),
    (lambda p: p.update(signer={}), "signer is"),
    (lambda p: p["core"].update(repository="someone/else"), "core repository is"),
    (lambda p: p["core"].update(signer={}), "core signer is"),
    (lambda p: p["assets"].append(dict(p["assets"][0], sha256="0" * 64)), "more than once"),
])
def test_online_refuses_a_company_set_that_differs_from_its_pairing_json(mutate, fragment):
    d = company_doc()
    d["packs"]["catalog_sha256"] = hashlib.sha256(catalog_bytes(d)).hexdigest()
    pairing = pairing_of(d)
    mutate(pairing)
    errs = rsd.verify_online(d, company_remote(d, pairing))
    assert any(fragment in e for e in errs), errs


def test_online_refuses_a_company_release_without_pairing_json():
    d = company_doc()
    d["packs"]["catalog_sha256"] = hashlib.sha256(catalog_bytes(d)).hexdigest()
    assert any("has no pairing.json" in e for e in rsd.verify_online(d, FakeRemote(d)))


def test_a_company_set_resolved_from_main_loses_its_tag_and_still_validates():
    d = company_doc()
    d["packs"]["catalog_sha256"] = hashlib.sha256(catalog_bytes(d)).hexdigest()
    remote = FakeRemote(d)
    for c in d["components"].values():
        remote.heads[(c["repo"], "main")] = c["commit"]
    out = rsd.resolve_main(remote, d)
    assert "capsule-cli" not in out["components"]
    assert rsd.check_set(out) == []


@pytest.mark.parametrize("archive", ["standard-history", "deal-view"])
def test_a_company_set_without_an_archive_the_setup_downloads_fails(archive):
    d = company_doc()
    del d["components"]["capsulectl"]["assets"][f"{archive}-{COMPANY_V}.tar.gz"]
    assert any(f"must list asset {archive}-{COMPANY_V}.tar.gz" in e for e in rsd.check_set(d))


@pytest.mark.parametrize("on_main", [True, False])
def test_a_builder_go_mod_requiring_a_renamed_module_is_held_to_main(on_main):
    """A commit of actionstate requires the engine at its new path (evidencebook#1294): the set still names the old one."""
    remote = FakeRemote(SET)
    old, new = f"{ENGINE_OLD} ".encode(), f"{ENGINE_NEW} ".encode()
    assert old in remote.ctl_go_mod
    remote.ctl_go_mod = remote.ctl_go_mod.replace(old, new)
    remote.launcher_go_mod = {p: m.replace(old, new) for p, m in remote.launcher_go_mod.items()}
    if on_main:
        remote.ancestors.add(("action-state-group/actionstate", NEW))
    errs = rsd._component_modules_online({k: v for k, v in SET["components"].items() if k != "capsule-cli"}, remote,
                                         lambda m, v: ("https://github.com/action-state-group/actionstate", NEW))
    assert (errs == []) is on_main, errs


def test_go_origin_shares_one_module_cache_across_a_run_and_removes_it_at_the_end(monkeypatch):
    seen = []

    def run(argv, cwd, env, **kwargs):
        cache = Path(env["GOMODCACHE"])
        seen.append((cache, (cache / "cloned").exists()))
        cache.mkdir(exist_ok=True)
        (cache / "cloned").touch()
        if len(seen) in (2, 3):  # the second lookup and its one retry
            raise OSError("no go")
        return subprocess.CompletedProcess(argv, 0, json.dumps({"Version": argv[-1].split("@")[1],
                                                               "Origin": {"URL": "u", "Hash": NEW}}), "")

    monkeypatch.setattr(rsd.subprocess, "run", run)
    rsd.go_origin("example.com/m/a", "v1.0.0")
    with pytest.raises(rsd.Cannot, match="cannot run go list"):
        rsd.go_origin("example.com/m/b", "v1.0.0")
    rsd.go_origin("example.com/m/c", "v1.0.0")
    cache, retried = seen[0][0], seen[2][0]
    # the retry starts an empty cache (#3603), which later lookups then share
    assert retried != cache and not cache.parent.exists()
    assert [c for c, _ in seen] == [cache, cache, retried, retried]
    assert [had for _, had in seen] == [False, True, False, True]
    rsd.drop_go_dir()
    assert not retried.parent.exists()


def test_a_run_of_the_script_leaves_no_go_module_cache_behind(tmp_path):
    code = ("import sys; sys.path.insert(0, sys.argv[1]); import release_set_drift as rsd; print(rsd.go_dir())")
    out = subprocess.run([sys.executable, "-c", code, str(Path(rsd.__file__).parent)], capture_output=True, text=True,
                         check=True, env=dict(os.environ, TMPDIR=str(tmp_path))).stdout.strip()
    assert Path(out).parent == tmp_path and not Path(out).exists()


def test_readme_go_store_version_is_the_one_this_repository_builds_against():
    """The README names one version (evidencebook#2735); it is report/go's requirement, not a number kept by hand."""
    required = re.search(r"capsule-evidence/go (v\S+)", (REPO / "report/go/go.mod").read_text()).group(1)
    readme = (REPO / "README.md").read_text()
    assert re.findall(r"capsule-evidence/go/store@(v[\d.]+)", readme) == [required]
    assert f"against `capsule-evidence/go` {required}):" in readme


GO_LIST_OK = json.dumps({"Version": "v1.0.0", "Origin": {"URL": "https://example.com/r", "Hash": "a" * 40}})


@pytest.mark.parametrize("first", [subprocess.TimeoutExpired("go", 300),
                                   subprocess.CompletedProcess([], 1, "", "git fetch: exit status 128: unexpected EOF")])
def test_go_origin_tries_a_failed_fetch_once_more(monkeypatch, first):
    answers = [first, subprocess.CompletedProcess([], 0, GO_LIST_OK, "")]

    def run(*args, **kwargs):
        answer = answers.pop(0)
        if isinstance(answer, BaseException):
            raise answer
        return answer

    monkeypatch.setattr(rsd.subprocess, "run", run)
    assert rsd.go_origin("example.com/r", "v1.0.0") == ("https://example.com/r", "a" * 40)
    assert not answers


@pytest.mark.parametrize("already", [None, "1"])
def test_go_origin_fetches_without_file_contents(monkeypatch, already):
    """A whole copy of the repository passed the lookup's limit (#3603); git settings the caller set stay."""
    for name in ("GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0"):
        monkeypatch.delenv(name, raising=False)
    if already:
        monkeypatch.setenv("GIT_CONFIG_COUNT", already)
        monkeypatch.setenv("GIT_CONFIG_KEY_0", "user.name")
        monkeypatch.setenv("GIT_CONFIG_VALUE_0", "kept")
    seen = []

    def run(argv, cwd, env, **kwargs):
        seen.append({env[f"GIT_CONFIG_KEY_{i}"]: env[f"GIT_CONFIG_VALUE_{i}"] for i in range(int(env["GIT_CONFIG_COUNT"]))})
        return subprocess.CompletedProcess(argv, 0, GO_LIST_OK, "")

    monkeypatch.setattr(rsd.subprocess, "run", run)
    rsd.go_origin("example.com/r", "v1.0.0")
    want = {"remote.origin.promisor": "true", "remote.origin.partialclonefilter": "blob:none"}
    assert seen == [dict(want, **({"user.name": "kept"} if already else {}))]


def test_go_origin_believes_a_missing_go_mod_only_from_a_whole_fetch(monkeypatch):
    monkeypatch.delenv("GIT_CONFIG_COUNT", raising=False)
    missing = subprocess.CompletedProcess([], 1, "", "go: m@v9: invalid version: missing go.mod at revision v9")
    for second, outcome in ((subprocess.CompletedProcess([], 0, GO_LIST_OK, ""), None), (missing, rsd.Drift)):
        answers, filtered = [missing, second], []

        def run(argv, cwd, env, **kwargs):
            filtered.append("GIT_CONFIG_COUNT" in env)
            return answers.pop(0)

        monkeypatch.setattr(rsd.subprocess, "run", run)
        if outcome is None:
            assert rsd.go_origin("example.com/r", "v1.0.0")[1] == "a" * 40
        else:
            with pytest.raises(outcome):
                rsd.go_origin("example.com/r", "v1.0.0")
        assert filtered == [True, False] and not answers


@pytest.mark.parametrize("first", [subprocess.TimeoutExpired("go", 150),
                                   subprocess.CompletedProcess([], 1, "", "git fetch: exit status 128: unexpected EOF")])
def test_go_origin_cannot_compare_when_the_retry_could_not_fetch_go_mod(monkeypatch, first):
    missing = subprocess.CompletedProcess([], 1, "", "go: m@v9: invalid version: missing go.mod at revision v9")
    answers = [first, missing]

    def run(*args, **kwargs):
        answer = answers.pop(0)
        if isinstance(answer, BaseException):
            raise answer
        return answer

    monkeypatch.setattr(rsd.subprocess, "run", run)
    with pytest.raises(rsd.Cannot, match="missing go.mod"):
        rsd.go_origin("example.com/r", "v1.0.0")


def test_go_origin_cannot_compare_under_a_broken_git_setting(monkeypatch):
    monkeypatch.setenv("GIT_CONFIG_COUNT", "bad")
    with pytest.raises(rsd.Cannot, match="GIT_CONFIG_COUNT"):
        rsd.go_origin("example.com/r", "v1.0.0")


def test_go_origin_gives_up_after_the_second_failure(monkeypatch):
    asked = []

    def run(*args, **kwargs):
        asked.append(1)
        raise subprocess.TimeoutExpired("go", 300)

    monkeypatch.setattr(rsd.subprocess, "run", run)
    with pytest.raises(rsd.Cannot, match="cannot run go list"):
        rsd.go_origin("example.com/r", "v1.0.0")
    assert len(asked) == 2


def test_go_origin_does_not_ask_a_refused_version_again(monkeypatch):
    asked = []

    def run(*args, **kwargs):
        asked.append(1)
        return subprocess.CompletedProcess([], 1, "", f"go: example.com/r@v1.0.0: {rsd.GO_REFUSALS[0]}")

    monkeypatch.setattr(rsd.subprocess, "run", run)
    with pytest.raises(rsd.Drift):
        rsd.go_origin("example.com/r", "v1.0.0")
    assert len(asked) == 1


# ---- the engine a set's binaries hold (actionstate#3698) ------------------------------------------------------------------
def _engine_set(linked: str, printed: str | None = None, stated: str = "v0.48.0"):
    """A company set stating ``stated`` whose release serves small files for its binaries; each links ``linked`` and prints
    ``printed`` (its own stated version when None)."""
    d = company_doc()
    d["components"]["capsule-engine"]["engine_version"] = stated
    ctl = d["components"]["capsulectl"]
    ctl["assets"] = {n: hashlib.sha256(n.encode()).hexdigest() for n in ctl["assets"]}
    ctl["assets"][f"capsulectl-deal-{COMPANY_V}.sigstore.json"] = "0" * 64  # never downloaded: it is no binary
    r = company_remote(d, pairing_of(d))
    r.download = lambda url: url.removeprefix("https://dl/").encode()
    ran = []

    def run(path):
        ran.append(path.name)
        return f"x {printed or (stated if path.name.startswith('capsule-engine-') else COMPANY_V)} (commit c)\\n"

    return rsd._engine_online(d, r, info=lambda p: {ENGINE_NEW: linked} if linked else {}, run=run), ran


def test_online_passes_a_set_whose_binaries_hold_the_engine_it_states(monkeypatch):
    monkeypatch.setattr(rsd, "host_platform", lambda: "linux-amd64")
    errs, ran = _engine_set("v0.48.0")
    assert errs == [] and ran and all(n.endswith("-linux-amd64") for n in ran)


@pytest.mark.parametrize("linked", ["v0.46.0", "v0.48.1"], ids=["older", "newer-than-the-set"])
def test_online_refuses_a_binary_with_another_engine_on_every_platform(monkeypatch, linked):
    monkeypatch.setattr(rsd, "host_platform", lambda: "linux-amd64")
    errs, _ = _engine_set(linked)
    for pl in rsd.PLATFORMS:
        assert f"capsule-engine: capsule-engine-{COMPANY_V}-{pl} links engine {linked}, the set states v0.48.0" in errs


def test_online_refuses_a_host_binary_that_prints_another_version(monkeypatch):
    monkeypatch.setattr(rsd, "host_platform", lambda: "linux-amd64")
    errs, _ = _engine_set("v0.48.0", printed="v0.46.0")
    assert f"capsule-engine: capsule-engine-{COMPANY_V}-linux-amd64 --version says v0.46.0, the set states v0.48.0" in errs
    assert f"capsulectl: capsulectl-deal-{COMPANY_V}-linux-amd64 --version says v0.46.0, the release is {COMPANY_V}" in errs


def test_a_set_without_the_engine_version_reads_until_set_13_and_is_refused_from_it():
    d = company_doc()
    assert rsd.check_set(d) == []
    d["release_set"] = 13
    assert rsd.check_set(d) == ["components.capsule-engine: set 13 must state engine_version"]
    d["components"]["capsule-engine"]["engine_version"] = "v0.48.0"
    assert rsd.check_set(d) == []
    d["components"]["gate"]["engine_version"] = "v0.48.0"
    assert any("engine_version belongs to capsule-engine" in e for e in rsd.check_set(d))


def test_online_refuses_a_launcher_that_should_link_the_engine_and_does_not(monkeypatch):
    monkeypatch.setattr(rsd, "host_platform", lambda: "")
    errs, ran = _engine_set(None)
    assert ran == [] and len(errs) == len(rsd.ENGINE_BINARIES) * len(rsd.PLATFORMS)
    assert f"capsule-engine: capsulectl-actionstate-{COMPANY_V}-linux-amd64 links engine not at all, the set states v0.48.0" in errs


@pytest.mark.parametrize("linked,component,fails", [("v0.48.0", None, False), ("v0.46.0", "capsulectl", True),
                                                   ("v0.49.0", "capsulectl", False), ("v0.49.0", None, True)],
                         ids=["equal", "older", "newer-for-a-component", "newer-for-a-consumer"])
def test_artifacts_holds_a_binary_to_the_stated_engine(tmp_path, linked, component, fails):
    d = company_doc()
    d["components"]["capsule-engine"]["engine_version"] = "v0.48.0"
    f = tmp_path / "capsule-engine-v0.0.0-ci-linux-arm64"
    f.write_bytes(b"x")
    r = FakeRemote(d)
    r.ancestors.add((rsd.RENAMED_HOME[ENGINE_NEW], "f" * 40))
    errs = rsd.check_artifacts(d, [f], info=lambda p: {ENGINE_NEW: linked}, component=component, remote=r,
                               lister=lambda m, v: (f"https://github.com/{rsd.RENAMED_HOME[ENGINE_NEW]}", "f" * 40))
    assert bool(errs) is fails, errs
    if fails:
        assert linked in errs[0] and "v0.48.0" in errs[0]
