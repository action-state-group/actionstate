# SPDX-License-Identifier: Apache-2.0
"""evidencebook#1765: the hosted seller saves its book between cutting a checkpoint and sending it, so a book restored from
that save continues the witness's chain. The order is tested with a stand-in party; the restore runs the real capsulectl-deal
(``CAPSULECTL_DEAL``) on a local capsule-anchor witness (``ARD_E2E_WITNESS_URL`` and ``ARD_E2E_WITNESS_KEY``, as the
end-to-end test's local leg names it)."""
from __future__ import annotations

import os
import shutil
from datetime import datetime, timedelta, timezone

import pytest

import books as bk
import buyer
import flow
import party as pt
import server
import state
from cast import SELLERS
from test_books import K1, FakeAgent, provider


def _at(seconds: float) -> str:
    return (datetime.now(timezone.utc) + timedelta(seconds=seconds)).strftime("%Y-%m-%dT%H:%M:%SZ")


class Verbs:
    """A party as :func:`server.two_phase` uses one: each verb and each save goes to ``seen``."""

    def __init__(self, home, cut: dict):
        self.dir, self.cut, self.seen, self.fed = home / "alder", cut, [], []

    def run(self, *args):
        self.seen.append(args)
        return dict(self.cut) if "--deliver-for" in args else {"state": "not_due", "delivered": [7]}

    def run_by(self, deadline, *args):
        return self.run(*args)

    def _fed(self, tick, kind):
        self.fed.append(kind)
        return tick


@pytest.fixture
def saved(tmp_path, monkeypatch):
    """The book's save, registered as a request registers it: it marks itself in the party's ``seen``."""
    def register(party, fail: bool = False):
        def save():
            if fail:
                raise bk.CommitFailed("the book could not be saved")
            party.seen.append("saved")
        monkeypatch.setitem(bk._SAVES, str(tmp_path), save)
        return party
    return register


@pytest.mark.parametrize("name, now, kind", [("stamp", ("--now",), "deal"), ("tick", (), "routine")])
def test_the_book_is_saved_between_the_cut_and_the_send(tmp_path, saved, name, now, kind):
    p = saved(Verbs(tmp_path, {"state": "ticked", "checkpoint": 7, "tick": 3, "due": _at(60)}))
    out = server.two_phase(p, name)
    assert p.seen == [("tick", *now, *server.CUT_ONLY), "saved", ("tick",)]
    assert out == {"state": "ticked", "checkpoint": 7, "tick": 3, "delivered": [7]} and p.fed == [kind]


def test_a_poll_about_to_come_due_sends_nothing_it_has_not_saved(tmp_path, saved):
    p = saved(Verbs(tmp_path, {"state": "not_due", "due": _at(server.DUE_MARGIN_S / 2)}))
    server.two_phase(p, "tick")
    assert p.seen == [("tick", *server.CUT_ONLY), "saved"] * 2


def test_a_save_that_outlasts_the_cadence_cuts_and_saves_again_before_sending(tmp_path, saved):
    p = saved(Verbs(tmp_path, {}))
    cuts = iter([{"state": "ticked", "checkpoint": 7, "tick": 3, "due": _at(0)},   # due by the time the save is over
                 {"state": "ticked", "checkpoint": 9, "tick": 4, "due": _at(60)}])
    p.run = lambda *a: p.seen.append(a) or (next(cuts) if "--deliver-for" in a else {"state": "not_due", "delivered": [7, 9]})
    out = server.two_phase(p, "stamp")
    assert p.seen == [("tick", "--now", *server.CUT_ONLY), "saved", ("tick", *server.CUT_ONLY), "saved", ("tick",)]
    assert out["checkpoint"] == 7 and out["tick"] == 3 and out["delivered"] == [7, 9]  # the first cut: a wait counts 7 or 9


def test_a_book_that_cannot_be_saved_sends_nothing(tmp_path, saved):
    p = saved(Verbs(tmp_path, {"state": "ticked", "checkpoint": 7}), fail=True)
    with pytest.raises(bk.CommitFailed):
        server.two_phase(p, "stamp")
    assert p.seen == [("tick", "--now", *server.CUT_ONLY)]


# -- the real capsulectl-deal on a local witness ----------------------------------------------------------------------

LOCAL = os.environ.get("ARD_E2E_WITNESS_URL", ""), os.environ.get("ARD_E2E_WITNESS_KEY", "")
NEEDS_WITNESS = pytest.mark.skipif(not (os.environ.get("CAPSULECTL_DEAL") and all(LOCAL)),
                                   reason="CAPSULECTL_DEAL and ARD_E2E_WITNESS_URL/_KEY name capsulectl-deal and a witness")


def _agreed(home, monkeypatch):
    """A seller that has just agreed to an offer: its agreement is stamped locally and nothing of it sent."""
    monkeypatch.setenv("ARD_WITNESS", "local")
    monkeypatch.setattr(pt, "WITNESS_URL", LOCAL[0], raising=False)
    monkeypatch.setattr(pt, "WITNESS_KEY", LOCAL[1], raising=False)
    maya = pt.Party(home, "maya").create("person")
    seller = pt.Party(home, "kestrel").create("node", neutral=True)
    judge = pt.Party(home, "judge").create("node")
    named = {"key_id": judge.key_id, "rules_digest": "2" * 64, "rules_url": "http://127.0.0.1:1/rules"}
    offer = maya.offer(seller.key_id, "200 badges", 1000, "1" * 64, named, SELLERS["kestrel"]["terms_pack"])
    seller.receive(offer["file"])
    seller.admit(offer["deal_id"], flow.seller_decision(1000))
    seller.intent(offer["deal_id"], "sell badges at the listed price", "service", ["commit"], None, "the buyer")
    seller.agree(offer["offer"])
    return seller


def _lose_and_restore(seller, snapshot):
    shutil.rmtree(seller.dir)
    shutil.copytree(snapshot, seller.dir, symlinks=True)
    return pt.Party(seller.dir.parent, seller.name)


def _refused(tick: dict) -> list:
    return [p for p in tick.get("pending") or [] if p.get("http_status") == 409]


@NEEDS_WITNESS
def test_a_book_restored_from_between_the_phases_gets_the_receipt_and_goes_on(tmp_path, monkeypatch):
    home, snapshot = tmp_path / "home", tmp_path / "snapshot"
    seller = _agreed(home, monkeypatch)
    monkeypatch.setitem(bk._SAVES, str(seller.dir.parent),
                        lambda: shutil.copytree(seller.dir, snapshot, symlinks=True))
    first = server.two_phase(seller, "stamp")
    assert first["delivered"] and not _refused(first), first  # the witness has it; the snapshot has no receipt of it
    restored = _lose_and_restore(seller, snapshot)
    again = restored.run("tick")
    assert first["checkpoint"] in again["delivered"] and not _refused(again), again
    restored.note("intent", {"verbatim": "after the restore", "asked": {}})
    later = restored.run("tick", "--now")
    assert later["delivered"] and not _refused(later), later


@NEEDS_WITNESS
def test_a_checkpoint_whose_save_failed_never_reached_the_witness(tmp_path, monkeypatch):
    home, snapshot = tmp_path / "home", tmp_path / "snapshot"
    seller = _agreed(home, monkeypatch)
    shutil.copytree(seller.dir, snapshot, symlinks=True)

    def fail():
        raise bk.CommitFailed("the book could not be saved")
    monkeypatch.setitem(bk._SAVES, str(seller.dir.parent), fail)
    seller.note("intent", {"verbatim": "cut, then not saved", "asked": {}})
    with pytest.raises(bk.CommitFailed):
        server.two_phase(seller, "stamp")
    restored = _lose_and_restore(seller, snapshot)  # the lost checkpoint is in no save
    restored.note("intent", {"verbatim": "the restored book's own", "asked": {}})
    after = restored.run("tick", "--now")
    assert after["delivered"] and not _refused(after), after  # so the witness never had it


@NEEDS_WITNESS
def test_a_book_restored_from_before_the_cut_is_refused(tmp_path, monkeypatch):
    """The control: without the save between the phases, the same loss is the 409 of evidencebook#1765."""
    home, snapshot = tmp_path / "home", tmp_path / "snapshot"
    seller = _agreed(home, monkeypatch)
    shutil.copytree(seller.dir, snapshot, symlinks=True)
    seller.note("intent", {"verbatim": "only the lost instance holds this", "asked": {}})
    assert seller.run("tick", "--now")["delivered"]
    restored = _lose_and_restore(seller, snapshot)
    restored.note("intent", {"verbatim": "the restored book's own", "asked": {}})
    assert _refused(restored.run("tick", "--now"))


def test_a_save_in_a_request_s_round_is_in_the_bucket_before_the_round_ends(tmp_path, monkeypatch):
    stored = []

    class Saving(FakeAgent):
        def round(self):
            (self.home / "stage" / "wire" / "alder" / "deal-00000001.offer.json").write_text("{}")
            was = store.get(key)
            bk.save_now(self.home)
            stored.append(store.get(key) != was)

    monkeypatch.setattr(bk, "_SAVES", {})
    p, store = provider(tmp_path, mode="shared")
    p.make_agent = Saving
    key = state.Book(store, "alder", tmp_path / "unused").obj
    p.serve(K1, True, lambda home: None)
    assert stored == [True]
