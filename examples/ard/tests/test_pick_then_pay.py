# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#1133: ``ard_pick`` asks the payment question itself, so it no longer depends on the agent calling
``ard_pay`` after the pick (the agent sometimes ended its turn there and no question appeared). No binary is run."""
from __future__ import annotations

import asyncio

import desktop_server as ds


def _tool(name: str):
    return next(t for t in asyncio.run(ds.server.list_tools()) if t.name == name)


def test_the_tools_descriptions_tell_the_agent_not_to_pay_a_second_time():
    pick = " ".join(_tool("ard_pick").description.split())
    assert "this same call then goes on to the payment" in pick and "call no ard_pay after it" in pick, pick
    pay = " ".join(_tool("ard_pay").description.split())
    assert "ard_pick already does this for the seller it picks" in pay, pay
