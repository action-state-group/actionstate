# SPDX-License-Identifier: Apache-2.0
"""A seed that does not finish inside its window makes its sample deals again with a longer one (actionstate#3801)."""
from __future__ import annotations

import json
import os
import shutil
import time
from pathlib import Path

import pytest

import feeds
import party as pt
import folders
import seed

needs_binaries = pytest.mark.skipif(not all(os.environ.get(v) for v in ("CAPSULECTL_DEAL", "CAPSULE_ENGINE")),
                                    reason="CAPSULECTL_DEAL and CAPSULE_ENGINE set")


class FakeParty:
    """A party's folder, as :func:`seed.parties` leaves it, and the deals made in it."""

    def __init__(self, home: Path, name: str) -> None:
        self.dir = home / name
        self.dir.mkdir(parents=True, exist_ok=True)

    def card_bundle(self, shared: bool = False):
        raise pt.Refused("no card")

    def deals(self) -> list:
        return sorted(self.dir.glob("deal-*"))

    def close(self) -> None:
        pass


class Windows:
    """:func:`seed._make_history` standing in: the first ``slow`` windows run out, leaving a deal in every party."""

    def __init__(self, monkeypatch, slow: int, late: bool = True) -> None:
        self.seen: list[int] = []
        self.slow, self.late = slow, late
        monkeypatch.setattr(seed, "parties", lambda home: {n: FakeParty(home, n) for n in seed._makers()})
        monkeypatch.setattr(seed.adj, "Adjudicator", lambda home: type("A", (), {"named": lambda self: {}})())
        monkeypatch.setattr(seed, "_make_history", self)

    def __call__(self, ps, named, window_s, say):
        self.seen.append(window_s)
        for p in ps.values():
            (p.dir / f"deal-{window_s}").write_text("")
        end = int(time.time()) + window_s
        if len(self.seen) > self.slow:
            return end, [], False
        return end, ["alder: sample deal 2: refused"], self.late


def test_a_window_that_ran_out_is_made_again_twice_as_long(tmp_path, monkeypatch):
    w, said = Windows(monkeypatch, slow=1), []
    seed.seed(tmp_path, say=said.append)
    assert w.seen == [seed.MAKE_S, 2 * seed.MAKE_S]
    assert any("making them again" in line for line in said)
    for name in seed._makers():
        assert [f.name for f in (tmp_path / name).iterdir()] == [f"deal-{2 * seed.MAKE_S}"]  # nothing of the first
    assert (tmp_path / seed.HELD_FROM).is_file()


def test_three_windows_that_run_out_stop_the_seed_with_the_reset_commands(tmp_path, monkeypatch):
    w = Windows(monkeypatch, slow=seed.WINDOWS)
    with pytest.raises(SystemExit, match="seed stopped") as stopped:
        seed.seed(tmp_path, say=lambda line: None)
    assert w.seen == [seed.MAKE_S, 2 * seed.MAKE_S, 4 * seed.MAKE_S] and folders.retype(seed.RESET_COMMAND) in str(stopped.value)
    assert ("\nThis was tried 3 times, allowing 120, 240 and 480 s. If this machine was busy with other work, stop that "
            "work, then start over with the RUNBOOK's step 3, then step 4:\n  ") in str(stopped.value)
    assert not (tmp_path / seed.HELD_FROM).exists()


def test_a_failure_well_inside_the_window_is_not_tried_again(tmp_path, monkeypatch):
    w = Windows(monkeypatch, slow=seed.WINDOWS, late=False)
    with pytest.raises(SystemExit, match="seed stopped") as stopped:
        seed.seed(tmp_path, say=lambda line: None)
    assert w.seen == [seed.MAKE_S] and "\nStart over with the RUNBOOK's step 3" in str(stopped.value)


@pytest.mark.parametrize("window_s, ran_out", [(3600, False), (0, True)], ids=["early refusal", "window over"])
def test_only_failures_as_the_window_runs_out_count_as_a_slow_machine(monkeypatch, window_s, ran_out):
    monkeypatch.setenv("ARD_WITNESS", "off")

    def sample_deal(buyer, seller, *args, **kw):
        if seller.name == list(seed.SELLERS)[0]:
            raise pt.Refused("refused")
        return "id"

    class Stamper:
        def __init__(self, name: str) -> None:
            self.name = name

        def add_witness(self) -> None:
            pass

        def stamp(self) -> dict:
            return {"state": "ticked"}

    monkeypatch.setattr(seed, "sample_deal", sample_deal)
    ps = {n: Stamper(n) for n in seed._makers()}
    _, errors, got = seed._make_history(ps, {}, window_s, lambda line: None)
    assert errors and got is ran_out


REFUSED = {"state": "ticked", "checkpoint": 4, "delivered": [], "pending": [
    {"checkpoint": 4, "http_status": 400, "permanent": True, "reason": "witness_error"}]}


@pytest.mark.parametrize("window_s", [3600, seed.MIN_LEFT_S // 2], ids=["early", "as the window ends"])
def test_a_checkpoint_refused_for_good_ends_the_history_at_once(monkeypatch, window_s):
    """actionstate#4171: it was stamped again every second for three windows, 14 minutes in all."""
    monkeypatch.delenv("ARD_WITNESS", raising=False)
    stamps = []

    class Stamper:
        def add_witness(self) -> None:
            pass

        def stamp(self) -> dict:
            stamps.append(1)
            return REFUSED

    monkeypatch.setattr(seed, "sample_deal", lambda *args, **kw: "id")
    _, errors, ran_out = seed._make_history({n: Stamper() for n in seed._makers()}, {}, window_s, lambda line: None)
    assert len(stamps) == len(errors) and not ran_out  # one stamp each, and no longer window follows
    assert all(e.endswith("refuses this capsulectl's checkpoints (HTTP 400); trying again cannot help") for e in errors)


def test_a_local_witness_that_refuses_stops_the_seed_before_any_deal(tmp_path, monkeypatch):
    w = Windows(monkeypatch, slow=0)
    monkeypatch.setenv("ARD_WITNESS", "local")
    monkeypatch.setattr(seed, "_local_witness_refusal", lambda: "it refuses")
    with pytest.raises(SystemExit, match="seed stopped before any sample deal was made: it refuses"):
        seed.seed(tmp_path, say=lambda line: None)
    assert w.seen == []


@pytest.mark.parametrize("row", [{"http_status": 503, "permanent": False}, {"http_status": 0},
                                 {"http_status": 409, "permanent": True}])
def test_a_busy_or_unreached_witness_is_not_a_refusal(row):
    assert pt.refused_for_good({"pending": [{"reason": "witness_error", **row}]}) == ""
    assert pt.refused_for_good({"delivered": [4], "pending": []}) == ""


def test_a_history_that_dies_without_saying_why_is_not_tried_again(monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")

    class Stamper:
        def __init__(self, name: str) -> None:
            self.name = name

        def add_witness(self) -> None:
            pass

        def stamp(self) -> dict:
            raise ValueError("not a refusal")

    monkeypatch.setattr(seed, "sample_deal", lambda *args, **kw: "id")
    monkeypatch.setattr(seed.threading, "excepthook", lambda hook: None)
    _, errors, ran_out = seed._make_history({n: Stamper(n) for n in seed._makers()}, {}, 0, lambda line: None)
    assert errors and not ran_out


def test_a_party_folder_that_was_there_before_is_never_removed(tmp_path, monkeypatch):
    name = seed._makers()[0]
    (tmp_path / name).mkdir()
    (tmp_path / name / "mine").write_text("kept")
    w = Windows(monkeypatch, slow=1)
    with pytest.raises(SystemExit, match="seed stopped"):
        seed.seed(tmp_path, say=lambda line: None)
    assert w.seen == [seed.MAKE_S] and (tmp_path / name / "mine").read_text() == "kept"


@pytest.mark.parametrize("name", seed._makers())
def test_an_interrupted_seed_with_any_partys_deals_left_is_refused(tmp_path, monkeypatch, name):
    w = Windows(monkeypatch, slow=0)
    (tmp_path / name).mkdir()
    (tmp_path / name / "deal-left").write_text("")
    with pytest.raises(SystemExit, match="did not finish"):
        seed.seed(tmp_path, say=lambda line: None)
    assert w.seen == []


def test_the_witness_screen_loses_only_the_remade_parties_lines(tmp_path):
    f = feeds.path(tmp_path, "witness")
    f.parent.mkdir(parents=True)
    f.write_text("".join(json.dumps({"party": p}) + "\n" for p in ("alder", "maya", "alder")) + "not json\n")
    feeds.drop_parties(tmp_path, ["alder"])
    assert f.read_text() == json.dumps({"party": "maya"}) + "\nnot json\n"


@needs_binaries
def test_a_slow_machine_finishes_in_the_second_window_with_new_stores(tmp_path, monkeypatch):
    """Real deals: the first window runs out after one seller is done and stamped, and the other is still at work."""
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setattr(seed, "MAKE_S", 60)
    sellers = list(seed.SELLERS)
    monkeypatch.setattr(seed, "SAMPLE_DEALS", {n: 1 for n in sellers})
    made, keys, stalled = seed.sample_deal, {}, []

    def slow_once(buyer, seller, price, named, window_end, *args, **kw):
        keys.setdefault(seller.name, seller.key_id)
        if seller.name == sellers[-1] and not stalled:
            stalled.append(True)
            time.sleep(max(0, window_end - time.time()))
        return made(buyer, seller, price, named, window_end, *args, **kw)

    monkeypatch.setattr(seed, "sample_deal", slow_once)
    said: list[str] = []
    seed.seed(tmp_path, say=said.append)
    assert stalled and any("making them again, allowing 120 s" in line for line in said), said
    ps = seed.parties(tmp_path)
    try:
        for name in sellers:
            assert len(ps[name].deals()) == 1, name
            assert ps[name].key_id != keys[name], name  # a new log: nothing for a witness to see forked
    finally:
        for p in ps.values():
            p.close()
