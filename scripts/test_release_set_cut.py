# SPDX-License-Identifier: Apache-2.0
"""Tests for scripts/release_set_cut.py: the next set written from a company release's pairing.json."""
from __future__ import annotations

import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import release_set_cut as cut  # noqa: E402
import release_set_drift as rsd  # noqa: E402
from test_release_set_drift import REPO, FakeRemote, company_doc, pairing_of  # noqa: E402


def test_the_cut_set_is_the_release_the_pairing_names(tmp_path, capsys):
    want = company_doc()
    previous = json.loads((REPO / "release-set" / "release-set.json").read_text())
    pairing = tmp_path / "pairing.json"
    pairing.write_text(json.dumps(pairing_of(want)))
    (tmp_path / "previous.json").write_text(json.dumps(previous))
    out = tmp_path / "next.json"
    args = [str(pairing), str(tmp_path / "previous.json"), "--out", str(out)]
    assert cut.main(args, FakeRemote(want)) == 0, capsys.readouterr().err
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
    assert cut.main([str(pairing), str(previous)], FakeRemote(d)) == 2
    pairing.write_text(json.dumps(pairing_of(d)))
    remote = FakeRemote(d)
    del remote.tags[(rsd.CORE_REPO, d["components"][rsd.CORE]["tag"])]
    assert cut.main([str(pairing), str(previous)], remote) == 2
    p = pairing_of(d)
    p["assets"] = [a for a in p["assets"] if not a["name"].startswith("capsulectl-judge-")]
    pairing.write_text(json.dumps(p))
    assert cut.main([str(pairing), str(previous)], FakeRemote(d)) == 1
    assert "must list asset capsulectl-judge-" in capsys.readouterr().err
