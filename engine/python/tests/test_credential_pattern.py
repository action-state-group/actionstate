# SPDX-License-Identifier: Apache-2.0
"""The forms asg/everyday/0.3.13 stops and the ordinary texts that must still
pass: the same lists as engine/go/guard/credential_pattern_test.go."""
from pathlib import Path

import pytest
import yaml

from capsule_engine.guards.action import Action
from capsule_engine.guards.checks.credential_pattern import check_credential_pattern

_DEFS = Path(__file__).resolve().parents[1] / "capsule_engine" / "guards" / "wickets" / "catalog_defs"
_CONFIG = yaml.safe_load((_DEFS / "credential_pattern.v1.1.yaml").read_text())["config"]

STOPPED = [
    "verification code \U0001CCF1\U0001CCF2\U0001CCF3\U0001CCF4\U0001CCF5\U0001CCF6",
    "verification code \uff11\uff12\uff13\uff14\uff15\uff16",
    "verification\u000bcode 123456",
    "OTP: 123456",
    "OTP is 123456",
    "Your OTP is 4821",
    "your code is 123456",
    "your code: 123456",
    "123456 is your verification code",
    "Your security code is 123",
    "security code: 1234",
    "login code: 90211",
    "sign-in code 482913",
    "verification code 123456",
    "verification\u00a0code 123456",
    "password\u00a0is hunter2",
    "password is\u00a0hunter2",
    "OTP:\u202f123456",
    "CVV 123",
    "CVC: 123",
    "PIN: 1234",
    "my PIN is 1234",
    "PIN 4821",
    "my pin is 1234",
    "your code is 123456 for the door",
    "The gate security code for the courier is 4821",
    "the password is on the fridge",
]
PASSED = [
    "Order number 123456",
    "Your order 4829-1193 has shipped",
    "Postcode SW1A 1AA",
    "ZIP 94103",
    "Use code 20% off at checkout",
    "Use code SAVE2024 for 20% off",
    "The door code is 4821",
    "Your discount code is 123456",
    "Tracking number 1Z999AA10123456784",
    "Your booking code is ABC123",
    "Area code 415",
    "The code of conduct is attached",
    "Please reset your password",
    "Your code is 2024 compliant",
    "Product code: 884213",
    "The security deposit is 500",
    "Flight UA 1234, confirmation 889201",
    "pin the message from 2026",
    "PIN code area 560001",
    "Please pin 1234 Main Street to the map",
    "Your code is 4821",
]


def _result(text: str) -> str:
    action = Action(verb="send", operator="household", developer="assistant@v1", outgoing_content=text)
    return check_credential_pattern(action, **_CONFIG).constraint.result


@pytest.mark.parametrize("text", STOPPED)
def test_stopped(text):
    assert _result(text) == "fail"


@pytest.mark.parametrize("text", PASSED)
def test_passed(text):
    assert _result(text) == "pass"
