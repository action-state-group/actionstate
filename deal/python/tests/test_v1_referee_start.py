"""Agreements that differ in the referee are not one deal's start
(actionstate#668)."""

import copy
import json
from pathlib import Path

from actionstate_deal.v1.check import same_referee_members
from actionstate_deal.v1.start import BookRecord, StartBooks, start_from_books

STATEMENT = {"operator": "o", "ties": "none", "fee_payer": "buyer", "record_url": "u"}


def test_two_records_state_the_same_referee_members():
    agreement = {"adjudicator_statement": STATEMENT, "own_ties": {"adjudicator": "none"}}
    assert same_referee_members(agreement, {"adjudicator_statement": dict(STATEMENT), "backup_adjudicator": None})
    for other in ({}, {"adjudicator_statement": {**STATEMENT, "fee_payer": "seller"}},
                  {"adjudicator_statement": STATEMENT, "backup_adjudicator": {"key_id": "k"}}):
        assert not same_referee_members(agreement, other)


def test_start_does_not_count_agreements_that_differ():
    path = Path(__file__).parents[3] / "testdata/deal-v1/start/books.json"
    case = next(c for c in json.loads(path.read_text())["cases"] if c["name"] == "timed-in-time")

    def same(edit):
        books = copy.deepcopy(case["books"])
        edit(books["counterpart"][0]["record"]["body"])
        books = StartBooks(at=books["at"], offer=books["offer"],
                           own=[BookRecord(**r) for r in books["own"]],
                           counterpart=[BookRecord(**r) for r in books["counterpart"]])
        return start_from_books(books)[0].same_offer_and_rows

    assert same(lambda body: None) is True
    assert same(lambda body: body.update(adjudicator_statement=STATEMENT)) is False
