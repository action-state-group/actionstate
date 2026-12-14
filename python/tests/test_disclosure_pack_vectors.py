# SPDX-License-Identifier: Apache-2.0
"""The disclosure pack profile v0 (docs/disclosure-pack-profile-v0.md): its schema and its vectors
(testdata/disclosure-pack). The migration and policy_mismatch verdicts are not evaluated: nothing
implements them yet."""

import base64
import hashlib
import json
import re
from pathlib import Path

import pytest

jsonschema = pytest.importorskip("jsonschema")
rfc8785 = pytest.importorskip("rfc8785")
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
VECTORS = ROOT / "testdata" / "disclosure-pack"
SCHEMA = json.loads((ROOT / "schemas" / "disclosure-pack.schema.json").read_text())
VALIDATOR = jsonschema.Draft202012Validator(SCHEMA)


def load(name):
    return json.loads((VECTORS / name).read_text())


MEMBERS = load("members.json")
DIGESTS = load("digests.json")
SHAPES = load("shapes.json")
CHECKS = load("check-cases.json")


def sha(octets):
    return hashlib.sha256(octets).hexdigest()


def test_the_schema_is_a_schema():
    jsonschema.Draft202012Validator.check_schema(SCHEMA)


def test_the_profile_example_is_the_person_default():
    text = (ROOT / "docs" / "disclosure-pack-profile-v0.md").read_text()
    (block,) = re.findall(r"```json\n(.*?)```", text, re.S)
    example = json.loads(block)
    VALIDATOR.validate(example)
    assert example == MEMBERS["valid"][0]["member"]


@pytest.mark.parametrize("case", MEMBERS["valid"], ids=lambda c: c["name"])
def test_valid(case):
    VALIDATOR.validate(case["member"])


@pytest.mark.parametrize("case", MEMBERS["refused"], ids=lambda c: c["name"])
def test_refused(case):
    errors = list(VALIDATOR.iter_errors(case["member"]))
    assert errors
    for error in errors:  # each member has one defect: every error is at it
        path = "/".join(str(p) for p in error.absolute_path)
        assert path == case["at"] or (case["at"] and path.startswith(case["at"] + "/")), error.message


@pytest.mark.parametrize("case", DIGESTS, ids=lambda c: c["file"])
def test_digests_and_signature(case):
    octets = (VECTORS / case["file"]).read_bytes()
    doc = json.loads(octets)
    assert sha(octets) == case["file_digest"]
    assert sha(rfc8785.dumps(doc["policy"])) == case["policy_digest"]
    VALIDATOR.validate(doc["policy"])
    assert set(doc) == {"profile", "key_id", "policy", "sig"} and doc["profile"] == "disclosure-policy/0"
    assert (doc["sig"]["alg"], doc["sig"]["canon"]) == ("Ed25519", "jcs")
    value = doc.pop("sig")["value"]
    Ed25519PublicKey.from_public_bytes(bytes.fromhex(doc["key_id"])).verify(
        base64.urlsafe_b64decode(value + "=" * (-len(value) % 4)), rfc8785.dumps(doc))


def test_which_digest_moves():
    base, resigned, changed = DIGESTS
    assert resigned["file_digest"] != base["file_digest"] and resigned["policy_digest"] == base["policy_digest"]
    assert changed["file_digest"] != base["file_digest"] and changed["policy_digest"] != base["policy_digest"]


@pytest.mark.parametrize("case", SHAPES, ids=lambda c: c["name"])
def test_earlier_shape(case):
    assert sha(rfc8785.dumps(case["policy"])) == case["policy_digest"]
    assert "profile" not in case["policy"] and list(VALIDATOR.iter_errors(case["policy"]))
    # What the table reads must fit the tier it reads it into.
    member = json.loads(json.dumps(MEMBERS["valid"][0]["member"]))
    reads = case["reads"]
    for tier in ("stranger", "identified", "counterparty", "under_contract"):
        if tier in reads:
            member["tiers"][tier]["answers"] = reads[tier]
    if "stranger_budget" in reads:
        member["tiers"]["stranger"]["budget"] = reads["stranger_budget"]
    member["private"] += [c for c in reads.get("private_adds", []) if c not in member["private"]]
    if "settings" in reads:  # each is the earlier member's own value
        assert reads["settings"] == {k: case["policy"][k] for k in ("name", "holder", "round", "window", "staple",
                                                                     "more_than_standard", "receipt",
                                                                     "asked_log_retention_days")}
        member["settings"] = reads["settings"]
    VALIDATOR.validate(member)


@pytest.mark.parametrize("case", CHECKS["cases"], ids=lambda c: c["name"])
def test_check_case_is_well_formed(case):
    assert case["expect"] in {"MATCH", "MISMATCH", "NOT_CHECKED"}
    assert case["reason"] and case["request"]["subject"]
    kept = case["retained"]
    assert ("finding" in case) == (case["expect"] == "MISMATCH")
    if "finding" in case:
        assert case["finding"]["policy_digest"] == kept["policy_digest"]
    if kept is not None:
        assert re.fullmatch("[0-9a-f]{64}", kept["policy_digest"])
        if "profile" in kept["policy"]:
            VALIDATOR.validate(kept["policy"])


def test_the_oversize_case_is_oversize():
    (case,) = [c for c in CHECKS["cases"] if "over the size limit" in c["name"]]
    assert len(rfc8785.dumps(case["request"])) > 16 * 1024  # the plugin's MAX_REQUEST_BYTES


def test_check_case_names_are_distinct():
    names = [c["name"] for c in CHECKS["cases"]]
    assert len(names) == len(set(names))


SETTLEMENT = "4bb371d34b195831017aff7da15cec952f0dbdb053da323b762fe44a839103db"  # settlement-disclosure/mesh-v1


def test_the_settlement_count_is_an_identified_tier_answer():
    # Profile section 3: a member may list settlement-disclosure/mesh-v1 in identified (and so counterparty), by its
    # definition digest, and never for strangers or under contract.
    known = [d["digest"] for d in CHECKS["known_definitions"]]
    assert SETTLEMENT in known and known[0] != SETTLEMENT  # exchange_corroboration/1 stays first
    (listed,) = [c for c in MEMBERS["valid"] if SETTLEMENT in c["member"]["tiers"]["identified"]["answers"]]
    assert listed["adoptable"]
    VALIDATOR.validate(listed["member"])
    refused = {c["at"] for c in MEMBERS["refused"] if "settlement" in c["name"]}
    assert refused == {"tiers/stranger/answers", "tiers/under_contract/answers"}
    for case in MEMBERS["refused"]:
        if "settlement" in case["name"]:
            assert list(VALIDATOR.iter_errors(case["member"]))
