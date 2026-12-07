# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#565: a buyer's window runs no tick loop, so her book can hold records after its last checkpoint,
and capsulectl refuses a report then. The receipt takes the checkpoint the report needs and reads again, at any point
after the deal is agreed; a report that still could not be read says why and promises no time. No binary is run: the party
is a stand-in whose ``report`` refuses until a checkpoint is taken."""
from __future__ import annotations

import json
import types

import pytest

import desktop_server as ds
import flow
import party as pt
import receipt

DEAL = "deal-954bfe2500000000"
REFUSAL = ("your deal book of " + DEAL + " has records after its last checkpoint, and a report rests on a checkpoint: "
           "the next cadence tick covers it (every 1m; deal tick runs one once it is due), then run the command again")
ROWS = {"report": {"as_of": "2026-11-29T19:48:00Z", "rows": [{"id": "delivered", "status": "agreed_so_far"}]}}


class Maya:
    """A buyer's book: records after the last checkpoint until ``stamp`` (or ``wait_checkpoint``) takes one."""

    def __init__(self, tmp_path, stamp_fails=False):
        self.dir, self.fails, self.stamps, self.covered, self.logged = tmp_path, stamp_fails, 0, False, []

    def stamp(self):
        self.stamps += 1
        if self.fails:
            raise pt.Refused("capsulectl tick: the witness endpoint is down")
        self.covered = True
        return {"state": "ticked"}

    def wait_checkpoint(self, seconds=30, say=None):
        return self.stamp()

    def report(self, deal_id):
        if not self.covered:
            raise pt.Refused(REFUSAL)
        return ROWS

    def bundle(self, deal_id):
        path = self.dir / "keep-copy.json"
        path.write_text(json.dumps({}))
        return path

    def verify(self, bundle, proof=None):
        return {"verdict": "VALID", "extensions": []}

    def countersigned(self, deal_id):
        return self.report(deal_id).get("countersign") or {}

    def log(self, line):
        self.logged.append(line)


@pytest.fixture(autouse=True)
def _offline(monkeypatch):
    monkeypatch.setattr(pt, "witnessed", lambda: False)
    monkeypatch.setattr(flow, "delivery_record", lambda p, deal_id: None)


def _text(p):
    return receipt.receipt_text(p, "Maya", DEAL, real=False, seller=False, counterparty="Alder Print Co.")


def test_a_book_with_records_after_its_last_checkpoint_gives_the_receipt(tmp_path):
    p = Maya(tmp_path)
    out = _text(p)
    assert p.stamps == 1 and "could not be read" not in out and "not ready" not in out, out
    assert "met so far, as both sides said; either side can raise a problem" in out, out


def test_a_book_already_covered_cuts_no_extra_checkpoint(tmp_path):
    p = Maya(tmp_path)
    p.covered = True
    assert "met so far" in _text(p) and p.stamps == 0


def test_the_receipt_tool_gives_it_in_a_buyers_window(tmp_path, monkeypatch):
    p = Maya(tmp_path)
    monkeypatch.setattr(ds, "_own_deal", lambda: (p, "Maya", DEAL))
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(deals=[], latest=lambda key=None: types.SimpleNamespace(seller="alder")))
    monkeypatch.setattr(ds, "_real", lambda: False)
    monkeypatch.setitem(ds.SELLERS, "alder", {**ds.SELLERS.get("alder", {}), "label": "Alder Print Co."})
    out = ds.ard_show_receipt()
    assert "met so far" in out and "could not be read" not in out, out


def test_a_checkpoint_that_cannot_be_taken_says_why_and_promises_no_time(tmp_path):
    p = Maya(tmp_path, stamp_fails=True)
    out = _text(p)
    assert ("Your receipt for deal 954bfe25 could not be read: it has records newer than its last stamp, and a new "
            "stamp could not be made.") in out, out
    assert "minute" not in out and "not ready" not in out
    assert any("witness endpoint is down" in line for line in p.logged)  # the real cause is in the party's own log


def test_another_refusal_is_said_in_capsulectls_own_first_line(tmp_path):
    class P(Maya):
        def report(self, deal_id):
            raise pt.Refused("deal book not found for " + deal_id + "\nmore")
    p = P(tmp_path)
    out = _text(p)
    assert out.startswith("Your receipt for deal 954bfe25 could not be read: the full reason is in your agent log.")
    assert "deal book not found" not in out and "capsulectl" not in out  # the raw refusal stays in the log
    assert p.stamps == 0  # only the checkpoint refusal cuts a checkpoint


def test_a_countersign_read_that_refuses_says_why(tmp_path):
    line = receipt.countersign_line(receipt._countersigned(types.SimpleNamespace(
        countersigned=lambda d: (_ for _ in ()).throw(pt.Refused(REFUSAL)), log=lambda *_: None), DEAL), "Maya", "Alder")
    assert "could not be read: it has records newer than its last stamp" in line and "minute" not in line


def test_the_buyers_receipt_and_the_countersign_answer_never_name_or_speak_of_her_665(tmp_path, monkeypatch):
    """#665 (Sherlock2): a receipt read in its owner's own window says "your", title and body (over #581's "Maya's receipt")."""
    import re
    for p in (Maya(tmp_path), Maya(tmp_path, stamp_fails=True)):
        out = _text(p)
        assert out.startswith("Your receipt for deal 954bfe25"), out
        assert not re.search(r"Maya|\bshe\b|\bher\b|\bHer\b", out), out
    line = receipt.countersign_line(None, receipt.YOU, "Alder Print Co.")
    assert not re.search(r"Maya|\bshe\b|\bher\b", line) and "your records" in line, line
