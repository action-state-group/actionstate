# SPDX-License-Identifier: Apache-2.0
"""Where the History page puts its "A ruling has arrived" line (actionstate#2905 item e)."""
from __future__ import annotations

import re

import pytest

import pages
from test_card_stamp import OwnCard, report
from test_history_page import _drawn_dom

#: A stand-in for the viewer's script: the parts of a drawn view the line's place depends on.
_STUB = ("var HistoryView={historyViewStyles:'',renderHistoryView:function(input,el){el.innerHTML="
         "'<div class=\"cv-history\">%s<div id=\"rest\"></div></div>';}};")


@pytest.mark.parametrize("top,order", [('<div class="cvh-top">title</div>', ["cvh-top", "ard-lag", "rest"]),
                                       ('<div><header></header></div>', ["header", "ard-lag", "rest"]),
                                       ("", ["ard-lag", "rest"])])
def test_the_ruling_line_is_drawn_under_the_header_row_not_above_the_title(monkeypatch, tmp_path, top, order):
    monkeypatch.setattr(pages, "viewer_script", lambda: _STUB % top)
    monkeypatch.setattr(pages, "viewer_label", lambda: "stub")
    page = tmp_path / "h.html"
    page.write_text(pages.history_page({}, "History", "A ruling has arrived but is not on this card yet."), encoding="utf-8")
    drawn = _drawn_dom(page, tmp_path).split("<script", 1)[0]
    found = re.findall(r'class="(cvh-top)"|<(header)>|id="(ard-lag|rest)"', drawn)
    assert [a or b or c for a, b, c in found] == order


@pytest.mark.parametrize("lags", [True, False])
def test_a_card_short_of_a_ruling_is_drawn_as_incomplete(monkeypatch, tmp_path, lags):
    """actionstate#2838: the line alone leaves the card reading as complete."""
    drawn = []
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setitem(pages.SAMPLE_DEALS, "alder", 1)
    monkeypatch.setattr(pages, "viewer_script", lambda: "input.incomplete")
    monkeypatch.setattr(pages, "_lacks_a_ruling", lambda *a: lags)
    monkeypatch.setattr(pages, "_rulings_here", lambda p: {"deal-1": "2026-11-25T17:00:00Z"} if lags else {})
    monkeypatch.setattr(pages, "history_page", lambda view, title, lag=None: drawn.append(view) or "")
    (tmp_path / "sample-held-from").write_text(str(int(pages._when("2026-11-25T18:00:00Z").timestamp())))
    pages.card_page(OwnCard(tmp_path, report("pass")), "Aldermoss Badge Works", rail="simulated", seller=True)
    assert drawn[0].get("incomplete", False) is lags
