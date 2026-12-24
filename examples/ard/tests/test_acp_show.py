# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2053: ``python -m acp.show`` (RUNBOOK-ACP.md, "See the ACP payloads"): what it prints is what the seller serves, it reads the
profile from the address the last session named, and it refuses another deal's record or a missing step."""
from __future__ import annotations

import json
import re

import pytest

from acp import show
from acp import exchange


#: The viewer's time form; its failure sentence does not match.
SHOWN = r"\d{4}-\d\d-\d\d \d\d:\d\d:\d\d \S+"


@pytest.fixture()
def home(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    return tmp_path


def _log(step, seller, tool, request, response):
    exchange.new_run(step)
    exchange._append({"step": step, "run": exchange._RUNS[step], "seller": seller, "tool": tool, "request": request, "response": response})


def test_steps_print_only_acp_exchanges_cut_to_sixty_characters_unless_full(home):
    from ucp import exchange as ucp_exchange
    ucp_exchange.new_run("U4")
    ucp_exchange._append({"step": "U4", "run": "r", "seller": "kestrel", "tool": "create_checkout", "request": {}, "response": {"ucp": 1}})
    _log("A4", "kestrel", "acp_create_checkout_session", {"checkout_session": {"x": "y"}}, {"id": "cs_1", "note": "z" * 200})
    out = show.steps("A4")
    assert "acp_create_checkout_session" in out and "(200 chars)" in out and "create_checkout\n" not in out
    assert "z" * 200 in show.steps("A4", full=True)
    # when each exchange happened, in the viewer's time form with its zone (#3162)
    import screens
    at = exchange.read("A4")[0]["at"]
    assert f"({screens.local_time(at)})" in out and re.fullmatch(SHOWN, screens.local_time(at))
    assert "U4" not in show.steps(None)
    # the two runs keep their own logs: the UCP view reads nothing of the ACP exchanges, and this one nothing of UCP's
    assert [r["step"] for r in ucp_exchange.read(None)] == ["U4"] and [r["step"] for r in exchange.read(None)] == ["A4"]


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


def test_the_ucp_steps_show_the_time_in_the_viewers_form(home):
    import screens
    from ucp import exchange as ucp_exchange
    from ucp import show as ucp_show
    ucp_exchange.new_run("U4")
    ucp_exchange._append({"step": "U4", "run": "r", "seller": "kestrel", "tool": "create_checkout", "request": {}, "response": {}})
    at = ucp_exchange.read("U4")[0]["at"]
    assert f"({screens.local_time(at)})" in ucp_show.steps("U4") and re.fullmatch(SHOWN, screens.local_time(at))
