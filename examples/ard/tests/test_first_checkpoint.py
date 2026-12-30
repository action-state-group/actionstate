"""Maya's new profile has its next checkpoint due within a minute, so her first purchase's wait for one ends (#4159)."""

from __future__ import annotations

import os
from datetime import datetime, timedelta, timezone

import pytest

import party as pt
import seed

needs_ctl = pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal")


@needs_ctl
def test_a_new_buyer_waits_one_interval(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    polled = seed.buyer_profile(tmp_path).tick()
    due = datetime.fromisoformat(polled["due"].replace("Z", "+00:00"))
    assert due <= datetime.now(timezone.utc) + timedelta(seconds=pt.CADENCE_S), polled


def test_only_a_new_buyer_is_stamped(tmp_path, monkeypatch):
    """A seed run again on the same home leaves the schedule alone."""
    stamps, there = [], []
    monkeypatch.setattr(pt.Party, "exists", property(lambda self: bool(there)))
    monkeypatch.setattr(pt.Party, "create", lambda self, kind: there.append(kind) or self)
    monkeypatch.setattr(pt.Party, "stamp", lambda self, kind="deal": stamps.append(kind) or {})
    seed.buyer_profile(tmp_path)
    seed.buyer_profile(tmp_path)
    assert (there, stamps) == (["person"], ["routine"])
