# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2053: ``python -m acp.show`` (RUNBOOK-ACP.md, "See the ACP payloads"): what it prints is what the seller serves, it reads the
profile from the address the last session named, and it refuses another deal's record or a missing step."""
from __future__ import annotations

import json

import pytest

from acp import show
from ucp import exchange


@pytest.fixture()
def home(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    return tmp_path


def _log(step, seller, tool, request, response):
    exchange.new_run(step)
    exchange._append({"step": step, "run": exchange._RUNS[step], "seller": seller, "tool": tool, "request": request, "response": response})


def test_steps_print_only_acp_exchanges_cut_to_sixty_characters_unless_full(home):
    _log("U4", "kestrel", "create_checkout", {}, {"ucp": 1})
    _log("A4", "kestrel", "acp_create_checkout_session", {"checkout_session": {"x": "y"}}, {"id": "cs_1", "note": "z" * 200})
    out = show.steps("A4")
    assert "acp_create_checkout_session" in out and "(200 chars)" in out and "create_checkout\n" not in out
    assert "z" * 200 in show.steps("A4", full=True)
    assert "U4" not in show.steps(None)


def test_steps_with_nothing_logged_or_another_step_are_refused(home):
    with pytest.raises(SystemExit, match="nothing logged yet"):
        show.steps("A4")
    with pytest.raises(SystemExit, match="A2 \\(find\\), A4 \\(buy\\) or A5"):
        show.steps("U4")


def test_the_profile_is_read_from_the_address_the_last_session_named(home):
    with pytest.raises(SystemExit, match="no session logged yet"):
        show._profile_url()
    _log("A4", "kestrel", "acp_create_checkout_session", {}, {"evidence_link": {"profile": "http://127.0.0.1:1/acp/evidence-profiles/ep_x.json"}})
    assert show._profile_url() == "http://127.0.0.1:1/acp/evidence-profiles/ep_x.json"


def test_a_record_or_session_needs_a_deal_id(home):
    for what in ("record", "session"):
        with pytest.raises(SystemExit, match="needs a deal id"):
            show.show(what, "kestrel", "nope")
    assert show.main([]) == 2 and show.main(["order", "kestrel"]) == 2
