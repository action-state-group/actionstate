# SPDX-License-Identifier: Apache-2.0
"""witness_probe's exit status (evidencebook-skills#378): 0 only when every profile took every stamp in time."""
from __future__ import annotations

import threading

import party as pt
import pytest
import witness_probe


class FakeParty:
    """A profile whose stamps the witness takes, or not, as ``outcome(name)`` says."""
    outcome = staticmethod(lambda name: "taken")

    def __init__(self, home, name):
        self.name = name

    def create(self, holder_kind, witness=True):
        if FakeParty.outcome(self.name) == "no profile":
            raise pt.Refused("capsulectl-deal init refused")
        return self

    def run_by(self, deadline, *args):
        """A checkpoint cut now, not yet taken: only a later poll can say it was."""
        assert args == ("tick", "--now")
        self.cut = getattr(self, "cut", 0) + 1
        return {"state": "ticked", "checkpoint": self.cut, "delivered": []}

    def tick(self, deadline=None):
        taken = [] if FakeParty.outcome(self.name) == "slow" else [self.cut]
        return {"state": "idle", "delivered": taken}


@pytest.fixture
def fake(monkeypatch):
    monkeypatch.setattr(pt, "Party", FakeParty)
    monkeypatch.delenv("ARD_E2E_WITNESS_URL", raising=False)
    monkeypatch.delenv("ARD_E2E_WITNESS_KEY", raising=False)
    monkeypatch.setenv("ARD_WITNESS", "off")  # main sets it to public; monkeypatch restores it afterwards
    mine = threading.local()  # each profile's thread has its own clock, so another's looks never run out its wait

    def monotonic():
        mine.now = getattr(mine, "now", -7) + 7  # each look is 7 s on: a stamp never taken ends without sleeping
        return mine.now
    monkeypatch.setattr(witness_probe.time, "monotonic", monotonic)
    monkeypatch.setattr(witness_probe.time, "sleep", lambda s: None)
    monkeypatch.setattr(pt, "witnessed", lambda: True)
    return FakeParty


def test_every_stamp_taken_passes(fake, monkeypatch, capsys):
    monkeypatch.setattr(fake, "outcome", staticmethod(lambda name: "taken"))
    assert witness_probe.main(["--stamps", "2", "--parallel", "2"]) == 0
    out = capsys.readouterr().out
    assert f"{pt.WITNESS_URL}: 4 of 4 stamps taken within 30 s" in out


@pytest.mark.parametrize("how, status", [("slow", 1), ("no profile", witness_probe.CANNOT_MEASURE)])
def test_a_slow_stamp_or_a_failed_profile_fails_and_names_the_witness(fake, monkeypatch, capsys, how, status):
    # a slow stamp is 1; a profile that could not be made did not measure the witness, 2 (#382)
    monkeypatch.setattr(fake, "outcome", staticmethod(lambda name: how if name == "probe-1" else "taken"))
    assert witness_probe.main(["--stamps", "2", "--parallel", "2"]) == status
    out = capsys.readouterr().out
    assert f"{pt.WITNESS_URL}: 2 of 4 stamps not taken within 30 s: probe-1" in out


@pytest.mark.parametrize("delivered, on_backoff, raised", [
    ([1], False, pt.WitnessSlow),  # taken, but seen only after the wait ran out
    ([], True, pt.WitnessWaiting),  # the first try is still backing off: nothing was sent
    ([], False, pt.WitnessSlow),
])
def test_a_stamp_not_taken_in_time_says_what_happened(fake, monkeypatch, delivered, on_backoff, raised):
    party, now, polls = FakeParty(None, "probe-0"), [0.0], []
    monkeypatch.setattr(witness_probe.time, "monotonic", lambda: now[0])
    monkeypatch.setattr(pt, "_on_backoff", lambda tick: on_backoff)

    def tick(deadline=None):
        polls.append(deadline)
        now[0] = deadline + 1  # the poll answers after the wait has run out
        return {"state": "idle", "delivered": delivered}
    party.tick = tick
    with pytest.raises(raised):
        witness_probe.take(party, 10)
    assert polls == [10.0]


def test_a_poll_cut_off_by_the_end_of_the_wait_is_said_as_the_wait(fake, monkeypatch):
    party = FakeParty(None, "probe-0")
    now = [0.0]
    monkeypatch.setattr(witness_probe.time, "monotonic", lambda: now[0])
    monkeypatch.setattr(pt, "_on_backoff", lambda tick: True)

    def tick(deadline=None):
        now[0] = deadline
        raise pt.Refused("capsulectl-deal tick did not answer in time")
    party.tick = tick
    with pytest.raises(pt.WitnessWaiting):
        witness_probe.take(party, 10)


def test_a_first_stamp_that_does_not_answer_is_bounded_by_the_wait(fake, monkeypatch):
    party, now, asked = FakeParty(None, "probe-0"), [0.0], []
    monkeypatch.setattr(witness_probe.time, "monotonic", lambda: now[0])

    def run_by(deadline, *args):
        asked.append(deadline)
        now[0] = deadline
        raise pt.Refused("capsulectl-deal tick did not finish in time")
    party.run_by = run_by
    with pytest.raises(pt.WitnessSlow):
        witness_probe.take(party, 10)
    assert asked == [10.0]


def test_no_checkout_cannot_measure(monkeypatch, capsys):
    def missing():
        raise witness_probe._paths.SetupError("ARD_EVIDENCEBOOK is not set")
    monkeypatch.setattr(witness_probe._paths, "setup", missing)
    assert witness_probe.main([]) == witness_probe.CANNOT_MEASURE
    assert "could not measure the witness: ARD_EVIDENCEBOOK is not set" in capsys.readouterr().out
