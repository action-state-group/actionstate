# SPDX-License-Identifier: Apache-2.0
"""Who the screens say runs a hosted seller: Action State for our own zone only."""
import pytest

import screens


@pytest.mark.parametrize("zone,ours", [("yzhang.io", True), ("YZHANG.IO.", True), ("shops.example", False)])
def test_only_our_own_zones_sellers_are_said_to_be_run_by_action_state(monkeypatch, zone, ours):
    monkeypatch.setenv("ARD_DNSAID_DOMAIN", zone)
    note = screens.hosted_demo_note("kestrel")
    intro = screens.discovery_lines("dns-aid", zone, ["_index"], [], "", "", True)[1]
    for words in (note, intro):
        assert ("run by Action State" in words) is ours, words
        assert (f"run by whoever operates {zone}, not by Action State" in words) is not ours, words
        assert "no money moves" in words or "money moves" in words
