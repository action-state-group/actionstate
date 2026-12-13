# SPDX-License-Identifier: Apache-2.0
"""The member the sellers sign, against evidencebook's own disclosure pack profile (evidencebook-skills#949): its
schema and its shared vectors, read from the evidencebook checkout (``ARD_EVIDENCEBOOK``). A release set from before the
profile has neither file, and there the check is skipped, saying so."""
from __future__ import annotations

import json

import jsonschema
import pytest

import _paths
import cast


def _file(*parts: str):
    f = _paths.evidencebook().joinpath(*parts)
    if not f.is_file():
        pytest.skip(f"{f} is not in this evidencebook checkout (it predates the disclosure pack profile)")
    return json.loads(f.read_text())


def test_each_sellers_policy_is_a_member_evidencebooks_schema_accepts():
    validator = jsonschema.Draft202012Validator(_file("schemas", "disclosure-pack.schema.json"))
    for name in cast.SHIPS:
        validator.validate(cast.SELLERS[name]["policy"])


def test_the_schema_in_use_still_refuses_its_own_refused_vectors():
    validator = jsonschema.Draft202012Validator(_file("schemas", "disclosure-pack.schema.json"))
    vectors = _file("testdata", "disclosure-pack", "members.json")
    assert vectors["valid"] and vectors["refused"]
    for v in vectors["valid"]:
        validator.validate(v["member"])
    for v in vectors["refused"]:
        assert not validator.is_valid(v["member"]), v["name"]


def test_the_policy_digest_is_the_profiles():
    """The catalog's digest of the pack is the profile's policy digest, computed the way its vectors compute it."""
    import hashlib

    import rfc8785

    for v in _file("testdata", "disclosure-pack", "digests.json"):
        signed = _file("testdata", "disclosure-pack", *v["file"].split("/"))
        assert hashlib.sha256(rfc8785.dumps(signed["policy"])).hexdigest() == v["policy_digest"], v["file"]
    catalog = json.loads((cast.PACKS_DIR / "catalog.json").read_text())["packs"]
    (entry,) = [e for e in catalog if e["id"] == "ard-demo-disclosure"]
    assert entry["definition_digest"] == hashlib.sha256(rfc8785.dumps(cast.SELLERS["alder"]["policy"])).hexdigest()
