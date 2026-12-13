# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#565: a buyer's window runs no tick loop, so her book can hold records after its last checkpoint,
and capsulectl refuses a report then. :func:`receipt.read_report` takes the checkpoint the report needs and reads again;
a report that still could not be read says why and promises no time. No binary is run: the party is a stand-in whose
``report`` refuses until a checkpoint is taken."""
from __future__ import annotations

import re

import pytest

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

    def log(self, line):
        self.logged.append(line)


def _why(p):
    with pytest.raises(pt.Refused) as e:
        receipt.read_report(p, DEAL)
    return receipt.unreadable(e.value, receipt.whose(receipt.YOU))


def test_a_book_with_records_after_its_last_checkpoint_gives_the_report(tmp_path):
    p = Maya(tmp_path)
    assert receipt.read_report(p, DEAL) == ROWS and p.stamps == 1


def test_a_book_already_covered_cuts_no_extra_checkpoint(tmp_path):
    p = Maya(tmp_path)
    p.covered = True
    assert receipt.read_report(p, DEAL) == ROWS and p.stamps == 0


def test_a_checkpoint_that_cannot_be_taken_says_why_and_promises_no_time(tmp_path):
    p = Maya(tmp_path, stamp_fails=True)
    why = _why(p)
    assert why == "it has records newer than its last stamp, and a new stamp could not be made" and "minute" not in why
    assert any("witness endpoint is down" in line for line in p.logged)  # the real cause is in the party's own log


def test_another_refusal_points_to_the_log_and_cuts_no_checkpoint(tmp_path):
    class P(Maya):
        def report(self, deal_id):
            raise pt.Refused("deal book not found for " + deal_id + "\nmore")
    p = P(tmp_path)
    assert _why(p) == "the full reason is in your agent log" and p.stamps == 0


def test_a_countersign_read_that_refuses_says_why():
    line = receipt.countersign_line(pt.Refused(REFUSAL), "Maya", "Alder")
    assert "could not be read: it has records newer than its last stamp" in line and "minute" not in line


def test_the_countersign_answer_never_names_or_speaks_of_her_665():
    line = receipt.countersign_line(None, receipt.YOU, "Alder Print Co.")
    assert not re.search(r"Maya|\bshe\b|\bher\b", line) and "your records" in line, line
