# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#629: on the goose command line with Claude Code ACP the buyer skill's text does not reach the
agent (#588), so ard_pick's own tool description is where it learns to call ard_pay in the same turn. Without that it
printed the pick line and ended its turn, and the presenter had to type "Go on." before the payment dialog opened.
No binary is run."""
from __future__ import annotations

import asyncio

import desktop_server as ds


def _tool(name: str):
    return next(t for t in asyncio.run(ds.server.list_tools()) if t.name == name)


def test_the_pick_tools_description_tells_the_agent_to_pay_in_the_same_turn():
    text = " ".join(_tool("ard_pick").description.split())
    assert "call ard_pay for the same seller in this same turn" in text, text
    assert "without waiting for the person to type anything" in text, text
    assert "That is not a step of your own" in text, text  # the first message forbids steps of the agent's own
