# SPDX-License-Identifier: BSD-3-Clause
"""The ``inference-service-history/3`` vectors (``vectors/inference-service-history-v3/``), checked
from their inputs alone.

Each case runs through the evaluator of ``test_inference_service_history_v0_vectors.py``, loaded
here as a separate instance under ``evidence-interop/1``, which reads ``witness_named`` and the
receipts carried beside the envelope under the definition's revision (§5.2, §8.2). The result must
equal the case's whole ``expected`` block, the line each case shows must be the ``/3`` wording
pack's string, and the generator must regenerate the directory byte for byte.
"""
from __future__ import annotations

import importlib.util
import json
import re
import subprocess
import sys
import tempfile
from pathlib import Path

import pytest

pytest.importorskip("cryptography")

ROOT = Path(__file__).resolve().parents[2]
DIR = ROOT / "testdata" / "inference-service-history-v3"
DATA = json.loads((DIR / "vectors.json").read_text(encoding="utf-8"))
CASES = DATA["cases"]
HISTORY_CASES = [c for c in CASES if c["kind"] == "history"]
GENERATOR = ROOT / "python" / "scripts" / "generate_inference_service_history_v3_vectors.py"
BASE_FILE = Path(__file__).with_name("test_inference_service_history_v0_vectors.py")
PACK = json.loads((ROOT / "spec" / "history-frame" / "inference-service-history-3-pack.json").read_text())
PACK_2 = json.loads((ROOT / "spec" / "history-frame" / "inference-service-history-2-pack.json").read_text())


def _load(name: str, **flags: object):
    spec = importlib.util.spec_from_file_location(name, BASE_FILE)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    for k, v in flags.items():
        setattr(module, k, v)  # read by the module before anything else
    spec.loader.exec_module(module)
    return module


base = _load("inference_service_history_vectors_for_v3", _PROFILE_VERSION=1)
BY_ID = {c["id"]: c for c in CASES}


def test_corpus_shape():
    assert DATA["count"] == len(CASES) == 19
    assert sum(1 for c in CASES if c["expected"].get("accepted")) == 12
    assert [c["id"] for c in CASES if c["kind"] == "refusal"] == ["refused-v3-witness-state-unknown"]
    assert DATA["profile"] == "evidence-interop/1" and DATA["history_profile"] == "inference-service-history/3"


@pytest.mark.parametrize("case", HISTORY_CASES, ids=[c["id"] for c in HISTORY_CASES])
def test_case(case):
    result = base.run_history(case)
    assert result == base.comparable(case["expected"])
    assert sorted(base.failing(result)) == sorted(case["expected"]["fails"])


def test_pair():
    case = BY_ID["v3-two-anchors"]
    assert base.run_pair(case) == base.comparable(case["expected"])
    first, again, later = case["inputs"]["histories"]
    envs = [base.run_reply(case, h)[1] for h in (first, again, later)]
    # §8.2: the value held when each checkpoint was cut; the first anchor's artifact is the same bytes
    # when it is asked again after witnessing was turned on.
    assert [e["artifact"]["witness_named"] for e in envs] == [False, False, True]
    assert envs[0]["artifact"] == envs[1]["artifact"]
    assert first["reply"] != again["reply"]  # a different request and time, the same artifact


def test_refusal():
    case = BY_ID["refused-v3-witness-state-unknown"]
    result, env = base.run_reply(case, case["inputs"])
    assert env is None
    assert {k: result[k] for k in ("message_type", "reason")} == {"message_type": "refusal",
                                                                  "reason": "policy_declined"}
    assert result["properties"] == case["expected"]["properties"]
    assert result["requirements"] == case["expected"]["requirements"]
    assert case["inputs"]["definition"]["profile"] == "inference-service-history/3"


def test_each_line_is_the_packs_string():
    """§5.2, §8.5 item 3: the line shown where a History carries no receipt, from the /3 pack."""
    shown = {}
    for c in HISTORY_CASES:
        key = base.run_history(c)["shows"]["witness"].get("no_receipt")
        if key is not None:
            shown[c["id"]] = PACK["strings"][key]
    assert shown == {"v3-witness-named-no-receipt": "witness named, no receipt yet",
                     "v3-no-witness": "no witness named",
                     "v3-detailed-witness-named": "witness named, no receipt yet",
                     # a receipt over no checkpoint of the card is not one the History carries
                     "v3-receipt-beside-not-covering": "witness named, no receipt yet"}
    assert "card.witness_pending" not in PACK_2["strings"]


def test_a_receipt_beside_the_same_reply_removes_the_line():
    a, b = BY_ID["v3-witness-named-no-receipt"], BY_ID["v3-receipt-beside"]
    assert a["inputs"]["reply"] == b["inputs"]["reply"] and "witness_receipts" not in a["inputs"]
    assert base.run_history(a)["shows"]["witness"]["no_receipt"] == "card.witness_pending"
    assert base.run_history(b)["shows"]["witness"]["no_receipt"] is None


def test_the_member_is_the_revisions():
    """witness_named is required under /3 and refused under /2, on the same artifact."""
    case = BY_ID["v3-standard-served"]
    _, env = base.run_reply(case, case["inputs"])
    d = dict(case["inputs"]["definition"])
    assert base.artifact_form(d, env)
    for p in base.PROFILES[:3]:
        d["profile"] = p
        assert not base.artifact_form(d, env), p


def test_copies_count_once_in_either_order():
    """§5.2 under /3: a forged copy beside a valid one never changes what is counted, in either order,
    and the reserved-name mutant fails for its name alone."""
    case = json.loads(json.dumps(BY_ID["v3-receipt-beside"]))
    good = case["inputs"]["witness_receipts"][0]
    forged = dict(good, sig="00" * 64)
    shown = []
    for order in ([good, forged], [forged, good]):
        case["inputs"]["witness_receipts"] = order
        _, env = base.run_reply(case, case["inputs"])
        w = base.witness_shown(case, env)
        shown.append((w["witness_receipts_counted"], sorted(x["reason"] for x in w["witness_receipts_not_counted"])))
        assert base.card_content(case, env)  # §5.2: unsigned carriage fails nothing
    assert shown[0] == shown[1] == (1, ["signature does not verify"])
    d = json.loads(json.dumps(BY_ID["mutant-v3-member-named-witness-named"]["inputs"]["definition"]))
    assert not base.definition_form(d)
    d["members"][-1]["name"] = "host_flag"
    assert base.definition_form(d)


def test_receipts_beside_are_read_only_under_3():
    """A /2 reply's inputs.witness_receipts is not read: §5.2's beside rule is /3's."""
    case = json.loads(json.dumps(BY_ID["v3-receipt-beside"]))
    case["inputs"]["definition"]["profile"] = "inference-service-history/2"
    _, env = base.run_reply(case, case["inputs"])
    assert env["beside"] == [] and env["revision"] == 2


def test_every_case_is_listed_in_the_spec():
    spec = (ROOT / DATA["spec"]).read_text(encoding="utf-8")
    section = spec.split("### 9.7", 1)[1].split("\n## ", 1)[0]
    assert set(re.findall(r"^\| `([a-z0-9-]+)` \|", section, re.M)) == {c["id"] for c in CASES}


def test_the_directory_is_regenerated_byte_for_byte():
    with tempfile.TemporaryDirectory() as tmp:
        (Path(tmp) / "README.md").write_bytes((DIR / "README.md").read_bytes())
        subprocess.run([sys.executable, str(GENERATOR), "--out", tmp], check=True, cwd=GENERATOR.parent)
        for name in ("vectors.json", "manifest.json", "SHA256SUMS"):
            assert (Path(tmp) / name).read_bytes() == (DIR / name).read_bytes(), name
