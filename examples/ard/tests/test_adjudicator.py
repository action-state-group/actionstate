"""A party whose records refuse to give the adjudicator a copy: an outcome for that request, not the end of the run."""

from __future__ import annotations

import pytest

pytest.importorskip("mcp")
import adjudicator as adj
import party as pt
from test_adjudicator_offer import Answering, DEAL, answer, ask, home, sent  # noqa: F401


class Refusing(Answering):
    def __init__(self, tmp, why: str):
        super().__init__(tmp)
        self.why = why

    def run(self, *args):
        self.steps.append(args[0])
        raise pt.Refused(self.why)


@pytest.mark.parametrize("why", ["refusing to write the shared copy: the page would carry a private value",
                                 "refusing to write the shared copy: the page would spell out a private value",
                                 "refusing to write the shared copy: the page would carry a card number",
                                 "refusing to write the shared copy: the page would carry a code",
                                 "refusing to write the audit copy: a record it must carry holds a personal detail you keep"])
def test_a_refused_copy_is_said_once_and_not_tried_again(home, sent, why):  # noqa: F811
    ask(home)
    p, said = Refusing(home, why), []
    assert answer(home, p, said) == []
    assert len(said) == 1 and said[0].endswith("was not answered: your records refused it for your books, so it is not "
                                               "tried again"), said
    assert "answer-buyer" not in sent
    assert answer(home, p, said) == [] and p.steps.count("respond") == 1 and len(said) == 1


def test_any_other_refusal_is_still_raised(home, sent):  # noqa: F811
    ask(home)
    with pytest.raises(pt.Refused, match="no such profile"):
        answer(home, Refusing(home, "no such profile"), [])
