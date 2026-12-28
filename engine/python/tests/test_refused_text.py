# SPDX-License-Identifier: Apache-2.0
"""A value a check refuses is the caller's own text: it is in none of what the
check records. Go twin: engine/go/guard/refused_text_test.go."""
from capsule_engine.guards.action import Action
from capsule_engine.guards.checks.channel_change import check_channel_change
from capsule_engine.guards.checks.recipient_role import check_recipient_role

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
