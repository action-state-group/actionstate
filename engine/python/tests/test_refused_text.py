# SPDX-License-Identifier: Apache-2.0
"""A value a check refuses is the caller's own text: it is in none of what the
check records. Go twin: engine/go/guard/refused_text_test.go."""
import json
from pathlib import Path
from types import SimpleNamespace

import pytest

import capsule_engine
from capsule_engine.guards import Action, LocalSigner
from capsule_engine.guards.checks.channel_change import check_channel_change
from capsule_engine.guards.checks.recipient_role import check_recipient_role
from capsule_engine.guards.engine import GuardEngine
from capsule_engine.guards.history import MemoryHistory
from capsule_engine.guards.wickets.definition import WicketDefinition
from capsule_engine.packs import build_engine, install_pack, load_pack_dir

TEXT = "Jane Roe, 12 Oak Street"
CLASS = "communication.send"


def _action(**fields) -> Action:
    return Action(verb="send", operator="household", developer="assistant@v1", action_class=CLASS, **fields)


def test_refused_role_is_not_recorded():
    out = check_recipient_role(
        _action(recipient_role=TEXT), roles=["self"], allowed_roles=["self"], action_classes=[CLASS],
        closed_values=True,
    ).constraint
    assert out.result == "fail"
    assert "Jane" not in repr(out)
    assert out.evidence["recipient_role"] == "unrecognised"


def test_channel_outside_the_set_is_recorded_as_other():
    out = check_channel_change(
        _action(channel=TEXT, first_contact_channel="email"), seeded_channels=["email"], action_classes=[CLASS], closed_values=True
    ).constraint
    assert out.result == "fail"
    assert "Jane" not in repr(out)
    assert out.evidence["channel"] == "other"


def test_the_sealed_record_holds_no_refused_text(tmp_path):
    pack = load_pack_dir(Path(capsule_engine.__file__).parent / "packs" / "catalog" / "everyday")
    store = MemoryHistory()
    installed = install_pack(pack, project_dir=tmp_path, mode="observe")
    signer = LocalSigner(key_id="refused-text-key", secret=b"refused-text-fixed-key")
    engine = build_engine(installed, history=store, signer_provider=lambda: signer)
    action = _action(recipient_role=TEXT, channel=TEXT, first_contact_channel="email")
    capsule = engine.check(action).capsule
    store.close()
    assert "Jane" not in json.dumps(capsule)
    assert capsule["asg_payload"]["recipient_role"] == "unrecognised"
    assert capsule["asg_payload"]["channel"] == "unrecognised"


@pytest.mark.parametrize("channel,first", [(TEXT, "email"), (TEXT, "another place"), (TEXT, TEXT), ("email", TEXT)])
def test_a_replay_of_the_sealed_channels_decides_as_the_check_did(channel, first):
    seeded = ["email", "other"]
    pack_like = WicketDefinition(wicket_id="channel_change/1.2.0", check="channel_change", config={
        "action_classes": [CLASS], "seeded_channels": seeded, "closed_values": True})
    action = _action(channel=channel, first_contact_channel=first)
    sealed = GuardEngine._closed_action(SimpleNamespace(_wickets=(pack_like,)), action)
    was, again = (check_channel_change(a, seeded_channels=seeded, action_classes=[CLASS], closed_values=True).constraint
                  for a in (action, sealed))
    assert (again.result, again.evidence) == (was.result, was.evidence)
