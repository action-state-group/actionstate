"""capsule-viewer#681, the demo half: what the demo's History page model tells the viewer. The rows input carries only
facts the party's own records give: no Countersigned without a countersigner, no text above the header, the deals'
real first and last record times, plain amounts and outcomes, and which deals are sample history."""
from __future__ import annotations

import json

import pytest

import pages

AT = "2026-11-29T10:00:{:02d}Z"


def deal(n: int, *, role="provided", rows=None, happened="stamped_by_both", at=None):
    return {"deal": f"{n:02x}" * 32, "agreed_at": at or AT.format(n), "role": role,
            "amount": {"value": "100", "assetCode": "BTC", "assetScale": 8},
            "rows": rows if rows is not None else [{"owed_by": "counterparty", "status": "agreed", "value": "met"},
                                                   {"owed_by": "holder", "status": "agreed", "value": "met"}],
            "happened": happened, "disputes": []}


def view(deals, **kw):
    return pages.history_input(deals, name="Kestrel Print", built_at="2026-11-29T11:00:00Z", witnessed=None, **kw)


def listed(n: int, opened: str, last: str, role="seller"):
    return {"deal_id": f"deal-{n:016x}", "kind": "deal", "role": role, "opened_at": opened, "last_record_at": last}


@pytest.mark.parametrize("happened", ["stamped_by_both", "receipt_only", "no_record"])
def test_no_row_is_countersigned_because_both_sides_stamped_it(happened):
    row = view([deal(1, happened=happened)])["rows"][0]
    assert row["second_signature"] == {"state": "none"} and "countersigned" not in row
    assert row["both_sides_signed"] == ({"state": "passed", "by": "the other party", "at": row["opened_at"]}
                                        if happened == "stamped_by_both" else {"state": "none"})


def test_the_other_partys_stamp_is_a_builder_run_check_and_countersigning_is_never_claimed():
    ok = view([deal(1), deal(2)])
    assert {"id": "both_sides_signed", "status": "pass"} in ok["checks"]
    assert not any(c["id"] == "second_signature" for c in ok["checks"])
    mixed = view([deal(1), deal(2, happened="no_record")])
    assert {"id": "both_sides_signed", "status": "not_run"} in mixed["checks"]
    assert view([])["checks"][0] == {"id": "both_sides_signed", "status": "not_run"}


def test_the_page_puts_nothing_above_the_header(monkeypatch):
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", "/nonexistent")  # no main build: the vendored release script
    text = pages.history_page(view([deal(1)]), "History · Kestrel Print")
    body = text[text.index("<body>") + len("<body>"):]
    assert body.startswith('<div id="history"></div>')
    assert "ard-labels" not in text and "Time-stamped by" not in text and not hasattr(pages, "labels")


def test_a_deals_real_opened_and_last_step_times_come_from_the_party_s_own_listing():
    got = view([deal(1, at="2026-11-29T10:00:05Z")],
               listing=[listed(1, "2026-11-29T10:00:04Z", "2026-11-29T10:09:30Z")])["rows"][0]
    assert (got["opened_at"], got["last_at"]) == ("2026-11-29T10:00:04Z", "2026-11-29T10:09:30Z")


@pytest.mark.parametrize("entries, listing", [
    ([deal(1)], []),
    ([deal(1)], [listed(1, AT.format(0), AT.format(30), role="buyer")]),
    ([deal(1)], [listed(1, AT.format(20), AT.format(30))]),
    ([deal(3)], [listed(1, AT.format(0), AT.format(30)), listed(2, AT.format(2), AT.format(30))]),
    ([deal(3), deal(4)], [listed(1, AT.format(0), AT.format(30))]),
], ids=["no listing", "another role", "outside the log's times", "two listed deals fit", "two entries fit one listed deal"])
def test_without_one_sure_listed_deal_both_times_are_the_agreement_time(entries, listing):
    rows = view(entries, listing=listing)["rows"]
    for row, e in zip(rows, sorted(entries, key=lambda e: e["agreed_at"], reverse=True)):
        assert row["opened_at"] == row["last_at"] == e["agreed_at"]


def test_the_join_does_not_depend_on_the_order_of_the_listing():
    entries = [deal(5, at="2026-11-29T10:00:05Z"), deal(9, at="2026-11-29T10:30:05Z")]
    a = listed(1, "2026-11-29T10:00:04Z", "2026-11-29T10:01:00Z")
    b = listed(2, "2026-11-29T10:30:04Z", "2026-11-29T10:45:00Z")
    want = [("2026-11-29T10:30:04Z", "2026-11-29T10:45:00Z"), ("2026-11-29T10:00:04Z", "2026-11-29T10:01:00Z")]
    for listing in ([a, b], [b, a]):
        assert [(r["opened_at"], r["last_at"]) for r in view(entries, listing=listing)["rows"]] == want


@pytest.mark.parametrize("amount, said", [
    ({"value": "1", "assetCode": "BTC", "assetScale": 8}, "1 sat or more"),
    ({"value": "1000", "assetCode": "BTC", "assetScale": 8}, "1,000 sat or more"),
    ({"value": "1000", "assetCode": "USD", "assetScale": 2}, "10.00 USD or more"),
])
def test_an_amount_is_a_plain_lower_bound_with_no_band_jargon(amount, said):
    assert pages._money(amount) == said and "band" not in said


def rows_of(status, value=None):
    return [{"owed_by": "counterparty", "status": "agreed", "value": "met"},
            {"owed_by": "holder", "status": status, **({"value": value} if value else {})}]


@pytest.mark.parametrize("status, value, outcome, result", [
    ("agreed", "met", "Delivery met \u00b7 both sides said so", "met"),
    ("uncontested", "met", "Delivery met \u00b7 no problem raised in time", "met"),
    ("agreed", "not_met", "Delivery not met", "not_met"),
    ("uncontested", "not_met", "Delivery not met", "not_met"),
    ("ruled", "not_met", "Delivery ruled not met", "ruled_not_met"),
    ("ruled", "met", "Delivery ruled met", "met"),
    ("agreed_so_far", "met", "Going as agreed so far", "open"),
    ("in_dispute", None, "In dispute before the adjudicator", "open"),
    ("in_disagreement", None, "The two sides said different things", "open"),
    ("waiting", None, "Waiting for the other party to say how it went", "open"),
    ("not_due", None, "Nothing is due yet", "open"),
    ("no_statement", None, "Neither side has said how it went yet", "not_evaluable"),
    ("not_reached", None, "No term has come due yet", "not_evaluable"),
])
def test_a_rows_outcome_and_result_are_this_partys_own_row_only(status, value, outcome, result):
    row = view([deal(1, rows=rows_of(status, value))])["rows"][0]
    assert (row["outcome"], row["result"]) == (outcome, result)


def test_a_deal_with_no_row_of_this_party_is_not_evaluable():
    row = view([deal(1, rows=[{"owed_by": "counterparty", "status": "ruled", "value": "not_met"}])])["rows"][0]
    assert row["result"] == "not_evaluable" and row["outcome"] == "No term recorded"


def test_the_term_is_named_by_the_role_the_party_played():
    assert view([deal(1, role="bought", rows=rows_of("ruled", "not_met"))])["rows"][0]["outcome"] == "Payment ruled not met"
    assert view([deal(1, role="provided", rows=rows_of("ruled", "not_met"))])["rows"][0]["outcome"] == "Delivery ruled not met"


@pytest.mark.parametrize("role, own, said", [
    ("bought", {"status": "waiting", "value": "met"}, "Delivery ruled not met"),
    ("bought", {"status": "agreed", "value": "met"}, "Delivery ruled not met"),
    ("provided", {"status": "waiting", "value": "met"}, "Payment ruled not met"),
])
def test_a_ruling_on_the_other_partys_term_is_ruled_for_the_holder_and_said_in_its_own_words(role, own, said):
    # Maya's own term (paying) stands; the delivery row of the other party was ruled not met (Sherlock2, #681)
    rows = [{"owed_by": "counterparty", "status": "ruled", "value": "not_met", "remedy": "none"},
            {"owed_by": "holder", **own}]
    row = view([deal(1, role=role, rows=rows)])["rows"][0]
    assert (row["result"], row["outcome"]) == ("ruled_for_holder", said)


@pytest.mark.parametrize("role, said", [("bought", "Delivery ruled met"), ("provided", "Payment ruled met")])
def test_a_ruling_that_the_other_partys_term_was_met_settles_the_deal_as_met_in_its_own_words(role, said):
    # Maya disputed, and the adjudicator ruled the seller's delivery met: her page must not say "waiting" (Sherlock2, #681)
    rows = [{"owed_by": "counterparty", "status": "ruled", "value": "met"},
            {"owed_by": "holder", "status": "waiting", "value": "met"}]
    row = view([deal(1, role=role, rows=rows)])["rows"][0]
    assert (row["result"], row["outcome"]) == ("met", said)


@pytest.mark.parametrize("other, own, result", [
    ({"status": "ruled", "value": "not_met"}, {"status": "ruled", "value": "not_met"}, "ruled_not_met"),  # both failed
    ({"status": "ruled", "value": "met"}, {"status": "ruled", "value": "met"}, "met"),  # both ruled met: own row decides
    ({"status": "waiting", "value": "met"}, {"status": "waiting", "value": "met"}, "open"),
    ({"status": "ruled"}, {"status": "waiting", "value": "met"}, "open"),  # a ruling with no value says nothing
    ({"status": "agreed", "value": "not_met"}, {"status": "agreed", "value": "met"}, "met"),  # agreed, no ruling
])
def test_no_ruling_on_the_other_partys_term_or_a_ruling_on_the_holders_own_keeps_the_own_row_result(other, own, result):
    rows = [{"owed_by": "counterparty", **other}, {"owed_by": "holder", **own}]
    assert view([deal(1, role="bought", rows=rows)])["rows"][0]["result"] == result


def test_deals_agreed_before_the_seeds_boundary_are_sample_history_and_the_rest_were_made_in_this_run():
    deals = [deal(n) for n in (1, 2, 3, 4)]
    boundary = pages._when(AT.format(3)).timestamp()  # a deal agreed at the boundary itself is of this run
    rows = view(deals, sample_before=boundary)["rows"]
    assert [r["record"][:2] for r in rows] == ["04", "03", "02", "01"]  # newest first
    assert [r.get("sample") for r in rows] == [None, None, True, True]
    assert all("result" in r for r in rows)  # the page counts sample deals by their result too
    assert not any("sample" in r for r in view(deals)["rows"])  # a buyer's card has no sample deal


@pytest.fixture
def seeded(monkeypatch, tmp_path):
    import test_card_stamp as t
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    return t, tmp_path


def card_rows(t, tmp_path, deals, seller):
    p = t.OwnCard(tmp_path, t.report("pass"), deals=deals)
    page = pages.card_page(p, "Alder Print Co.", rail="simulated", seller=seller).read_text()
    return json.loads(page.split('id="history-input">')[1].split("</script>")[0])["rows"]


def test_the_card_page_marks_a_sellers_sample_deals_by_the_seeds_boundary(seeded, monkeypatch):
    t, tmp_path = seeded
    monkeypatch.setitem(pages.SAMPLE_DEALS, "alder", 3)
    (tmp_path / "sample-held-from").write_text(str(int(pages._when(AT.format(4)).timestamp())))
    rows = card_rows(t, tmp_path, [deal(n) for n in range(1, 6)], seller=True)
    assert sum(1 for r in rows if r.get("sample")) == 3 and [r.get("sample") for r in rows][:2] == [None, None]


def test_a_buyers_card_page_marks_no_sample_deal_and_needs_no_boundary(seeded):
    t, tmp_path = seeded
    assert not any("sample" in r for r in card_rows(t, tmp_path, [deal(n) for n in range(1, 4)], seller=False))


def test_a_seller_whose_boundary_disagrees_with_the_seeds_count_gets_no_false_row(seeded, monkeypatch):
    t, tmp_path = seeded
    monkeypatch.setitem(pages.SAMPLE_DEALS, "alder", 3)
    (tmp_path / "sample-held-from").write_text(str(int(pages._when(AT.format(3)).timestamp())))  # only 2 before it
    with pytest.raises(pages.pt.Refused, match="counts 2 sample deals"):
        card_rows(t, tmp_path, [deal(n) for n in range(1, 6)], seller=True)


@pytest.mark.parametrize("text", ["", "soon", "inf", "nan"])
def test_a_seller_whose_boundary_file_is_unreadable_is_told_to_reset_and_seed(seeded, text):
    t, tmp_path = seeded
    (tmp_path / "sample-held-from").write_text(text)
    with pytest.raises(pages.pt.Refused, match="unreadable: run `python demo.py reset`"):
        card_rows(t, tmp_path, [deal(1)], seller=True)


def test_a_boundary_file_with_bytes_that_are_not_text_is_unreadable_too(seeded):
    t, tmp_path = seeded
    (tmp_path / "sample-held-from").write_bytes(b"\xff\xfe\x00")
    with pytest.raises(pages.pt.Refused, match="unreadable"):
        card_rows(t, tmp_path, [deal(1)], seller=True)


def test_a_seller_with_no_seed_boundary_is_told_to_seed(seeded):
    t, tmp_path = seeded
    with pytest.raises(pages.pt.Refused, match="demo.py seed"):
        card_rows(t, tmp_path, [deal(1)], seller=True)


def test_a_time_with_no_offset_or_a_fraction_is_compared_as_the_instant_it_names():
    # a listing time without Z joins as UTC, and the oldest deal is the earliest instant, not the earliest string
    got = view([deal(1, at="2026-11-29T10:00:05Z")], listing=[listed(1, "2026-11-29T10:00:04", "2026-11-29T10:01:00")])
    assert got["rows"][0]["opened_at"] == "2026-11-29T10:00:04"
    early, late = deal(1, at="2026-11-29T10:00:00Z"), deal(2, at="2026-11-29T10:00:00.100Z")
    rows = view([late, early], sample_before=pages._when("2026-11-29T10:00:00.050Z").timestamp())["rows"]
    assert [(r["record"][:2], r.get("sample")) for r in rows] == [("02", None), ("01", True)]
    assert view([deal(1, at="2026-11-29T05:00:00-05:00"), deal(2, at="2026-11-29T10:00:01Z")],
                sample_before=pages._when("2026-11-29T10:00:00.5Z").timestamp())["rows"][1]["sample"]


def test_a_buyers_deal_joins_the_buyer_side_listing_and_a_listing_with_no_role_joins_nothing():
    entry = deal(1, role="bought", at="2026-11-29T10:00:05Z")
    got = view([entry], listing=[listed(1, "2026-11-29T10:00:04Z", "2026-11-29T10:09:00Z", role="buyer")])["rows"][0]
    assert (got["opened_at"], got["last_at"]) == ("2026-11-29T10:00:04Z", "2026-11-29T10:09:00Z")
    bare = {"deal_id": "deal-1", "kind": "deal", "opened_at": "2026-11-29T10:00:04Z", "last_record_at": "2026-11-29T10:09:00Z"}
    got = view([entry], listing=[bare])["rows"][0]
    assert got["opened_at"] == got["last_at"] == "2026-11-29T10:00:05Z"
