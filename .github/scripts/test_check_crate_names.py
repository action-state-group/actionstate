# SPDX-License-Identifier: Apache-2.0
"""Tests for the crate-name check (docs/design/one-release.md 2.5), against a fake crates.io."""
import sys
from pathlib import Path

import pytest

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(HERE.parent))
import check_crate_names
import release_plan as rp
from test_release_plan import FakeRegistry

PACKAGES = {"crates/a": {"kind": "cargo", "name": "a", "manifest": "x", "tag_prefix": "crates/a-v", "company": True,
                         "first_publish_by_owner": True, "owners": ["company-owner"]},
            "crates/b": {"kind": "cargo", "name": "b", "manifest": "x", "tag_prefix": "crates/b-v", "company": True}}


@pytest.fixture
def fake():
    registry = FakeRegistry()
    yield registry
    registry.close()


def run(fake):
    return rp.crate_name_problems(PACKAGES, rp.Registries(crates=fake.url), "1.0.0", None, "2026-12-22")


def test_a_free_name_is_reported_with_the_date(fake):
    problems, lines = run(fake)
    assert problems == [] and lines == ["crate name a: free on crates.io on 2026-12-22"]  # b is not awaiting a first publish


def test_a_name_taken_by_another_owner_fails(fake):
    fake.put("/api/v1/crates/a", {"crate": {"repository": "https://github.com/someone/else"}})
    fake.put("/api/v1/crates/a/owners", {"users": [{"login": "squatter"}]})
    problems, _ = run(fake)
    assert len(problems) == 1 and "taken" in problems[0] and "squatter" in problems[0]
    # The repository field is free text: a squatter copying our URL is still refused.
    fake.put("/api/v1/crates/a", {"crate": {"repository": "https://github.com/action-state-group/actionstate"}})
    assert len(run(fake)[0]) == 1


def test_our_own_crate_after_the_owner_s_first_publish_passes_through_to_the_source_check(fake):
    packages = PACKAGES
    fake.put("/api/v1/crates/a", {"crate": {}})
    fake.put("/api/v1/crates/a/owners", {"users": [{"login": "someone"}, {"login": "company-owner"}]})
    problems, lines = rp.crate_name_problems(packages, rp.Registries(crates=fake.url), "1.0.0", None, "2026-12-22")
    assert problems == [] and "already ours" in lines[0]
    fake.put("/api/v1/crates/a/owners", {"users": []})  # an unreadable owner list never reads as ours
    assert len(rp.crate_name_problems(packages, rp.Registries(crates=fake.url), "1.0.0", None, "2026-12-22")[0]) == 1


def test_a_200_holding_null_is_an_error_not_a_free_name(fake):
    fake.put("/api/v1/crates/a", b"null")
    with pytest.raises(rp.PlanError):
        run(fake)
    fake.put("/api/v1/crates/a", b"not json")
    with pytest.raises(rp.PlanError):
        run(fake)


def test_an_entry_without_owners_is_refused_even_when_the_name_is_free(fake):
    packages = {"crates/a": {k: v for k, v in PACKAGES["crates/a"].items() if k != "owners"}}
    problems, _ = rp.crate_name_problems(packages, rp.Registries(crates=fake.url), "1.0.0", None, "2026-12-22")
    assert len(problems) == 1 and "owners" in problems[0]


def test_an_unreadable_crates_io_refuses(fake):
    with pytest.raises(rp.PlanError):
        rp.crate_name_problems(PACKAGES, rp.Registries(crates="http://127.0.0.1:9"), "1.0.0", None, "2026-12-22")


def test_the_real_list_names_only_the_two_new_crates():
    packages = rp.load_packages(HERE.parent.parent)
    awaiting = sorted(e["name"] for e in rp.company(packages).values() if e.get("first_publish_by_owner"))
    assert awaiting == ["actionstate-deal", "capsule-engine"]


def test_the_command_line_prints_and_exits(fake, capsys, tmp_path):
    (tmp_path / ".github").mkdir()
    import json
    (tmp_path / ".github/company-packages.json").write_text(json.dumps(PACKAGES))
    assert check_crate_names.main(["--crates-url", fake.url, "--repo", str(tmp_path)]) == 0
    assert "free on crates.io" in capsys.readouterr().out
    fake.put("/api/v1/crates/a", {"crate": {}})
    fake.put("/api/v1/crates/a/owners", {"users": [{"login": "x"}]})
    assert check_crate_names.main(["--crates-url", fake.url, "--repo", str(tmp_path)]) == 1
