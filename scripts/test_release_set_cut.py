# SPDX-License-Identifier: Apache-2.0
"""Tests for scripts/release_set_cut.py: the next set written from a company release's pairing.json."""
from __future__ import annotations

import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import release_set_cut as cut  # noqa: E402
import release_set_drift as rsd  # noqa: E402
from test_release_set_drift import ENGINE_NEW, REPO, FakeRemote, company_doc, pairing_of  # noqa: E402


def cut_remote(d: dict, at_tag: dict | None = None, at_release: dict | None = None) -> FakeRemote:
    """The fake of a release whose plugin/go/go.mod pins engine/go v0.48.0, with engine/go at that tag and at the release."""
    r = FakeRemote(d)
    r.ctl_go_mod += f"\nrequire {ENGINE_NEW} v0.48.0\n".encode()
    r.tags[(rsd.COMPANY_REPO, "engine/go/v0.48.0")] = "e" * 40
    tagged = {"pack.go": "100644 a", "CHANGELOG.md": "100644 b"} if at_tag is None else at_tag
    r.trees = {"engine/go/v0.48.0": tagged, d["components"]["capsulectl"]["commit"]: at_release or tagged}
    return r


def test_the_cut_set_is_the_release_the_pairing_names(tmp_path, capsys):
    want = company_doc()
    previous = json.loads((REPO / "release-set" / "release-set.json").read_text())
    pairing = tmp_path / "pairing.json"
    pairing.write_text(json.dumps(pairing_of(want)))
    (tmp_path / "previous.json").write_text(json.dumps(previous))
    out = tmp_path / "next.json"
    args = [str(pairing), str(tmp_path / "previous.json"), "--out", str(out)]
    assert cut.main(args, cut_remote(want)) == 0, capsys.readouterr().err
    got = json.loads(out.read_text())
    assert got["release_set"] == previous["release_set"] + 1 and "capsule-cli" not in got["components"]
    for name in ("capsulectl", rsd.CORE):
        assert got["components"][name] == want["components"][name], name
    assert rsd.check_set(got) == [] and rsd.pairing_errs(got, pairing_of(want)) == []


def test_the_cut_refuses_an_unreadable_pairing_a_missing_core_tag_and_a_missing_launcher(tmp_path, capsys):
    d = company_doc()
    previous = tmp_path / "previous.json"
    previous.write_text((REPO / "release-set" / "release-set.json").read_text())
    pairing = tmp_path / "pairing.json"
    pairing.write_text("not json")
    assert cut.main([str(pairing), str(previous)], cut_remote(d)) == 2
    pairing.write_text(json.dumps(pairing_of(d)))
    remote = cut_remote(d)
    del remote.tags[(rsd.CORE_REPO, d["components"][rsd.CORE]["tag"])]
    assert cut.main([str(pairing), str(previous)], remote) == 2
    p = pairing_of(d)
    p["assets"] = [a for a in p["assets"] if not a["name"].startswith("capsulectl-judge-")]
    pairing.write_text(json.dumps(p))
    assert cut.main([str(pairing), str(previous)], cut_remote(d)) == 1
    assert "must list asset capsulectl-judge-" in capsys.readouterr().err


def _cut(tmp_path, remote_of):
    d = company_doc()
    (tmp_path / "previous.json").write_text((REPO / "release-set" / "release-set.json").read_text())
    (tmp_path / "pairing.json").write_text(json.dumps(pairing_of(d)))
    out = tmp_path / "next.json"
    code = cut.main([str(tmp_path / "pairing.json"), str(tmp_path / "previous.json"), "--out", str(out)], remote_of(d))
    return code, json.loads(out.read_text()) if out.exists() else None


def test_the_cut_states_the_engine_the_release_pins_and_a_difference_in_its_own_documents_passes(tmp_path):
    code, got = _cut(tmp_path, lambda d: cut_remote(d, {"pack.go": "100644 a", "CHANGELOG.md": "100644 b", "README.md": "100644 b"},
                                                     {"pack.go": "100644 a", "CHANGELOG.md": "100644 c", "README.md": "100644 c"}))
    assert code == 0 and got["components"]["capsule-engine"]["engine_version"] == "v0.48.0"
    assert got["components"]["capsule-engine"]["go_version"] == company_doc()["components"]["capsule-engine"]["go_version"]


def test_the_cut_refuses_a_pin_whose_tag_lacks_an_engine_change(tmp_path, capsys):
    code, got = _cut(tmp_path, lambda d: cut_remote(d, {"pack.go": "100644 a"}, {"pack.go": "100644 z", "new.go": "100644 n"}))
    err = capsys.readouterr().err
    assert code == 1 and got is None and "pins engine/go v0.48.0" in err and "new.go, pack.go" in err


def test_the_cut_refuses_a_markdown_change_inside_an_engine_folder(tmp_path, capsys):
    code, got = _cut(tmp_path, lambda d: cut_remote(d, {"everyday/README.md": "100644 b"}, {"everyday/README.md": "100644 c"}))
    assert code == 1 and got is None and "everyday/README.md" in capsys.readouterr().err
