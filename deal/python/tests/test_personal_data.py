"""The vectors Go, Python and Rust read (actionstate#4158), through both Python scans."""

import importlib
import importlib.util
import json
from pathlib import Path

import pytest

check = importlib.import_module("actionstate_deal.check")

ROOT = Path(__file__).resolve().parents[3]
CASES = json.loads((ROOT / "testdata/personal-data/scan.json").read_text(encoding="utf-8"))

_spec = importlib.util.spec_from_file_location("check_profile_v0", ROOT / "deal/go/dealprofile/x-deal-v0/check_profile.py")
reference = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(reference)


@pytest.mark.parametrize("case", CASES, ids=[c["name"] for c in CASES])
def test_scan(case):
    scans = [(check._stage_personal_data, check.StageError),
             (reference.stage_personal_data, reference.StageError)]
    for scan, error in scans:
        if case["refused"] is None:
            scan(case["record"], case.get("local_values", []))
            continue
        with pytest.raises(error) as caught:
            scan(case["record"], case.get("local_values", []))
        assert case["refused"] in str(caught.value)
