# SPDX-License-Identifier: Apache-2.0
"""A seller's commitment lists only what ``deal respond`` answers (actionstate#4047), over real books."""
import json
from datetime import datetime, timedelta, timezone
from pathlib import Path

import pytest

import cast
import flow
import party as pt

pytestmark = pytest.mark.usefixtures("schedule_due")  # real books (tests/conftest.py)


@pytest.mark.parametrize("name", sorted(p.stem for p in cast.SELLERS_DIR.glob("*.yaml")))
def test_every_derivation_a_sellers_file_lists_is_answered(tmp_path, monkeypatch, name):
    monkeypatch.setenv("ARD_WITNESS", "off")
    import yaml

    listed = yaml.safe_load((cast.SELLERS_DIR / f"{name}.yaml").read_text())["discloses"]["derivations"]
    seller = pt.Party(tmp_path, "alder").create("node", neutral=True, witness=False)
    maya = pt.Party(tmp_path, "maya").create("node", neutral=True, witness=False)
    seller.stamp()  # a card is built only as of a checkpoint that follows its declaration
    for derivation in listed:
        asked = flow.card_request(datetime.now(timezone.utc) - timedelta(minutes=5))
        request = Path(seller.tmp("ask.json"))
        request.write_text(json.dumps({**asked, "derivation": derivation}, sort_keys=True, separators=(",", ":")))
        out = Path(seller.tmp("answer.json"))
        got = seller.run("respond", "--request", str(request), "--requester", maya.key_id, "--output", str(out))
        assert got["outcome"] == "artifact", (name, derivation, got)
