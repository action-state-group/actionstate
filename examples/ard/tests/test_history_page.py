"""capsule-viewer#681, the demo half: what the demo's History page model tells the viewer. The rows input carries only
facts the party's own records give: no Countersigned without a countersigner, no text above the header, the deals'
real first and last record times, plain amounts and outcomes, and which deals are sample history."""
from __future__ import annotations

import html
import json
import os
from pathlib import Path
import re
import shutil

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


def test_a_deal_no_witness_has_timed_is_not_drawn_as_witnessed():
    # a /5 card counts it (no_witness_time): the card's own witnessed anchor is not that deal's witness
    def page(deals):
        got = pages.history_input(deals, name="Kestrel Print", built_at="2026-11-29T11:00:00Z",
                                  witnessed={"by": "w", "at": "2026-11-29T10:00:00Z"})
        check = next(c for c in got["checks"] if c["id"] == "witness")["status"]
        return [r["witness"]["state"] for r in sorted(got["rows"], key=lambda r: r["record"])], check

    assert page([deal(1), deal(2)]) == (["passed", "passed"], "pass")
    assert page([deal(1), {**deal(2), "no_witness_time": True}]) == (["passed", "none"], "not_run")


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


MSAT_1000 = {"value": "1000", "assetCode": "BTC", "assetScale": 11}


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


@pytest.mark.parametrize("status", sorted(pages._OPEN) + ["no_statement", "not_reached", "not_due"])
def test_met_means_closed_as_agreed_never_a_deal_still_open_to_dispute(status):
    # Sherlock2 on #627: the History's Done rests on result "met", so a deal whose window is still open must arrive as open
    assert view([deal(1, rows=rows_of(status, "met"))])["rows"][0]["result"] != "met"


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


# --- the countersign (#641) and the members capsule-viewer main draws (#627) ---------------------------------------------

STAMP = {"rung": "countersigned", "signer": "the demo's countersigner", "recomputed_at": "2026-11-29T10:30:00.731966Z",
         "through_step": 3, "steps": 3}


@pytest.mark.parametrize("stamp", [{**STAMP, "signer": ""}, {**STAMP, "recomputed_at": None}, {"rung": "countersigned"}])
def test_a_stamp_that_names_no_signer_or_time_is_not_a_pass(stamp):
    assert pages.countersign_slot(stamp) == {"state": "none"}


def test_a_countersigned_deal_is_a_passed_second_signature_with_who_when_and_how_far():
    assert pages.countersign_slot(STAMP) == {"state": "passed", "by": "the demo's countersigner",
                                             "at": "2026-11-29T10:30:00.731966Z", "through": {"k": 3, "n": 3}}
    part = pages.countersign_slot({**STAMP, "rung": "countersigned_in_part", "through_step": 2})
    assert part["state"] == "passed" and part["through"] == {"k": 2, "n": 3}


@pytest.mark.parametrize("stamp", [
    None, {}, {"finding": "not_countersigned"}, {"finding": "self_countersigned"}, {"finding": "unresolved_signer"},
    {"finding": "unverified"}, {"finding": "unchecked"}])
def test_a_deal_whose_countersignature_does_not_count_is_none_never_failed(stamp):
    # "unverified" also says "of a type that is not checked" (receipt.countersign_line), so it is not drawn as failed
    assert pages.countersign_slot(stamp) == {"state": "none"}


def test_the_history_row_and_check_say_the_countersign_the_receipt_says():
    got = view([deal(1), deal(2)], countersigns={deal(2)["deal"]: STAMP})
    assert [r["second_signature"]["state"] for r in got["rows"]] == ["passed", "none"]  # newest first
    assert {"id": "second_signature", "status": "pass"} in got["checks"]
    none = view([deal(1), deal(2)], countersigns={deal(1)["deal"]: {"finding": "not_countersigned"}})
    assert not any(c["id"] == "second_signature" for c in none["checks"])


class Maya:
    """A party whose card lists two deals, the newest countersigned (capsulectl's report stamps the listed deal)."""
    name = "maya"

    def __init__(self, tmp_path, stamps):
        self.tmp_path, self.stamps, self.logged = tmp_path, stamps, []
        self.dir = tmp_path / "maya"

    def wait_checkpoint(self, seconds=0, say=None):
        pass

    def log(self, text):
        self.logged.append(text)

    def deals(self):
        return [listed(1, "2026-11-29T10:00:00Z", "2026-11-29T10:00:03Z", role="buyer"),
                listed(2, "2026-11-29T10:01:00Z", "2026-11-29T10:01:04Z", role="buyer")]

    def countersigned(self, deal_id):
        stamp = self.stamps[deal_id]
        if isinstance(stamp, Exception):
            raise stamp
        return stamp

    def card_bundle(self, shared):
        card = {"outcomes": {"of": 2}, "disputes": {"received": {"by_outcome": {"open": 1, "against": 2, "for": 1}},
                                                    "raised": {"by_outcome": {"open": 1, "split": 1}}}}
        deals = [deal(1, role="bought", at="2026-11-29T10:00:02Z"), deal(2, role="bought", at="2026-11-29T10:01:03Z")]
        doc = {"records": [{"capsule_id": "c1"}], "disclosures": {"c1": {"agent_input": card}},
               "extensions": {"x-standard-history/v0": {"as_of": {"anchor_time": "2026-11-29T10:05:00Z"}, "deals": deals}}}
        path = self.tmp_path / "card.json"
        path.write_text(json.dumps(doc))
        return path

    verdicts: dict = {}  # per deal id: a verdict word, or an exception for a copy that cannot be made

    def bundle(self, deal_id):
        verdict = self.verdicts.get(deal_id, "VALID")
        if isinstance(verdict, Exception):
            raise verdict
        path = self.tmp_path / f"{deal_id}.json"  # a buyer's own copy carries the seller's sealed opening (#674)
        path.write_text(json.dumps({"extensions": {"x-deal-v1": {"book": {"opening": {"seller": {
            "name": {"text": "Alder Print Co."}, "domain": {"text": "alder.test"}}}}}}}))
        return path

    def report(self, deal_id):
        return {"report": {"rows": [{"id": pages.pt.PAID, "owed": {"amount_minor": 1000, "currency": "BTC"}}]}}

    def verify(self, bundle, report_on_fail=False):
        assert report_on_fail  # an INVALID copy is a failed check, never an unread one (#713)
        return {"verdict": self.verdicts.get(Path(bundle).stem, "VALID") if Path(bundle).stem.startswith("deal-") else "VALID",
                "witness": "pass"}


@pytest.fixture
def maya_page(monkeypatch, tmp_path):
    import test_card_stamp as t
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setattr(pages.pt, "anchor_witness", lambda out: "pass")
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "none"))

    def make(stamps, main=False, verdicts=None):
        monkeypatch.setattr(pages, "main_viewer_dir", lambda: tmp_path if main else None)
        monkeypatch.setattr(pages, "viewer_script", lambda: "")  # the members are read from the model, not drawn here
        p = Maya(tmp_path, stamps)
        p.verdicts = verdicts or {}
        page = pages.card_page(p, "Maya", rail="simulated", seller=False).read_text()
        return p, json.loads(page.split('id="history-input">')[1].split("</script>")[0])
    return make


def test_the_card_page_reads_each_joined_deals_stamp_from_capsulectl_and_the_row_says_it(maya_page):
    p, got = maya_page({"deal-0000000000000001": {"finding": "not_countersigned"}, "deal-0000000000000002": STAMP})
    assert [r["second_signature"]["state"] for r in got["rows"]] == ["passed", "none"]


def test_a_deal_whose_report_cannot_be_read_stays_none_and_is_logged(maya_page):
    p, got = maya_page({"deal-0000000000000001": STAMP, "deal-0000000000000002": pages.pt.Refused("no report")})
    assert [r["second_signature"]["state"] for r in got["rows"]] == ["none", "passed"]
    assert any("deal-0000000000000002" in line and "countersign" in line for line in p.logged)


def test_a_page_for_the_released_viewer_is_sent_the_same_members_as_main(maya_page, monkeypatch):
    # the two pages are built a moment apart: one clock, so a second boundary between them is not a difference (#2207)
    class Frozen(pages.datetime):
        @classmethod
        def now(cls, tz=None):
            return pages.datetime(2026, 12, 20, 7, 23, 9, tzinfo=tz)
    monkeypatch.setattr(pages, "datetime", Frozen)
    # #1793: a release set-up (the default for people outside Action State) draws the disputes, other side and checks too
    stamps = {"deal-0000000000000001": STAMP, "deal-0000000000000002": STAMP}
    _, released = maya_page(stamps)
    _, main = maya_page(stamps, main=True)
    assert released == main
    assert released["disputes"] == {"open": 2, "decided": 4} and all("other_side" in r for r in released["rows"])


def test_a_page_for_the_main_viewer_sends_the_raw_members_and_no_words(maya_page):
    _, got = maya_page({"deal-0000000000000001": STAMP, "deal-0000000000000002": STAMP}, main=True)
    assert got["disputes"] == {"open": 2, "decided": 4}  # received and raised: no ruling yet / a ruling of any outcome
    assert got["holder"] == {"name": "Maya"}  # a buyer has no site
    for r in got["rows"]:
        # the owner's own page keeps the exact money; the band is for pages other people see (#674, capsule-viewer#713 step 8)
        assert "value_band" not in r and "money" not in r and r["amount"] and "amount_is_floor" not in r
        assert r["other_side"] == {"side": "seller", "result": "met", "record": r["record"]}
        assert r["amount"] == MSAT_1000 and r["counterparty"] == "Alder Print Co."  # #674: from the book, not the listing
    for c in got["checks"]:  # every check that ran names capsulectl and its time (#713, capsule-viewer#790)
        assert c["status"] == "pass" and c["by"] == "capsulectl" and c["at"]
    # the witness check is named now: the owner's own capsulectl ran it (reverses #656); both checks reach the viewer
    assert {c["id"] for c in got["checks"]} == {"both_sides_signed", "witness", "second_signature", "deal_report"}
    assert next(c for c in got["checks"] if c["id"] == "witness")["by"] == "capsulectl"
    assert next(c for c in got["checks"] if c["id"] == "deal_report")["by"] == "capsulectl"
    assert next(c for c in got["checks"] if c["id"] == "second_signature")["at"] == STAMP["recomputed_at"]  # the stamp's own time


def test_the_deal_report_check_is_the_per_deal_verify_and_a_failed_one_is_failed_not_unread(maya_page):
    stamps = {"deal-0000000000000001": STAMP, "deal-0000000000000002": STAMP}
    _, bad = maya_page(stamps, main=True, verdicts={"deal-0000000000000001": "INVALID"})
    report = next(c for c in bad["checks"] if c["id"] == "deal_report")
    assert report["status"] == "fail" and report["by"] == "capsulectl" and report["at"]
    p, none = maya_page(stamps, main=True, verdicts={"deal-0000000000000001": pages.pt.Refused("no copy"),
                                                       "deal-0000000000000002": pages.pt.Refused("no copy")})
    report = next(c for c in none["checks"] if c["id"] == "deal_report")
    assert report == {"id": "deal_report", "status": "not_run"} and any("deal verify" in line for line in p.logged)
    _, part = maya_page(stamps, main=True, verdicts={"deal-0000000000000001": pages.pt.Refused("no copy")})
    assert next(c for c in part["checks"] if c["id"] == "deal_report")["status"] == "pass"  # the one read, verified


def test_a_main_page_for_a_seller_says_its_demo_site_and_leaves_sample_rows_without_band_or_side():
    entries = [deal(1), deal(2)]
    got = pages.history_input(entries, name="Kestrel Print", built_at="2026-11-29T11:00:00Z", witnessed=None,
                              sample_before=pages._when(AT.format(2)).timestamp(),
                              v5={"site": "kestrel.test", "disputes": {"open": 0, "decided": 0}})
    assert got["holder"] == {"name": "Kestrel Print", "site": "kestrel.test", "demo": True}
    real, sample = got["rows"]
    assert "value_band" not in real and "amount" in real and "other_side" in real
    assert sample["sample"] is True and "value_band" not in sample and "other_side" not in sample and "amount" in sample
    assert "counterparty" not in sample  # the viewer refuses it on a sample row


def test_a_deal_without_an_amount_draws_without_one_and_the_page_is_still_built():
    # the shape of Becket's standard_history/6 card from the Scenario B hand run (evidencebook#1629): its seven sample deals
    # carry no amount, only the deal made in the run does; the own page was refused with 'amount' (a KeyError)
    bare = {"deal": "02" * 32, "agreed_at": AT.format(2), "role": "bought", "happened": "stamped_by_both", "disputes": [],
            "returns": [], "rows": [{"owed_by": "holder", "status": "agreed", "value": "met", "kind": "not_stated", "stated_by": "both"},
                                    {"owed_by": "counterparty", "status": "agreed", "value": "met", "kind": "not_stated",
                                     "stated_by": "both"}]}
    got = view([bare, deal(3, role="bought")], sample_before=pages._when(AT.format(3)).timestamp())
    sample, real = got["rows"][1], got["rows"][0]
    assert "amount" not in sample and "amount_is_floor" not in sample and sample["sample"] is True
    assert real["amount"] == {"value": "100", "assetCode": "BTC", "assetScale": 8} and real["amount_is_floor"] is True


def test_an_empty_card_sends_no_member_the_viewer_refuses_without_a_row():
    got = pages.history_input([], name="Maya", built_at="2026-11-29T11:00:00Z", witnessed=None,
                              v5={"site": None, "disputes": {"open": 0, "decided": 0}})
    assert got["rows"] == [] and "disputes" not in got and set(got["holder"]) == {"name"}
    assert all("by" not in c for c in got["checks"])


@pytest.mark.parametrize("rows, said", [
    ([{"owed_by": "counterparty", "status": "agreed", "value": "not_met"}], {"side": "buyer", "result": "not_met", "record": "r"}),
    ([{"owed_by": "counterparty", "status": "uncontested", "value": "met"}], None),  # nobody said anything
    ([{"owed_by": "counterparty", "status": "ruled", "value": "not_met"}], None),  # a ruling is not a statement
    ([{"owed_by": "holder", "status": "agreed", "value": "met"}], None),
])
def test_the_other_side_is_said_only_from_its_own_agreed_statement(rows, said):
    assert pages._other_side(rows, "provided", "r") == said


def _drawn_text(rows, tmp_path, dom_only: bool = False) -> str:
    """The page's text after its script has drawn it, in headless Chrome with a throwaway profile (no Chrome fails as NOT RUN)."""
    import re
    page = tmp_path / "h.html"
    page.write_text(pages.history_page(rows, "History"), encoding="utf-8")
    dom = _drawn_dom(page, tmp_path)
    if dom_only:
        return dom
    return html.unescape(re.sub(r"\s+", " ", re.sub(r"<[^>]+>", " ", re.sub(r"<(style|script).*?</\1>", "", dom, flags=re.S))))


def _drawn_dom(page, tmp_path) -> str:
    """The DOM of the page file ``page`` once its script has run."""
    import subprocess
    chrome = next((c for c in (os.environ.get("CHROME", ""), "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
                               *(shutil.which(n) or "" for n in ("google-chrome", "google-chrome-stable", "chromium")))
                   if c and os.path.exists(c)), None)
    if chrome is None:
        pytest.fail("NOT RUN: no Chrome to draw the History page (set CHROME)")
    return subprocess.run([chrome, "--headless=new", "--use-mock-keychain", "--password-store=basic",
                           f"--user-data-dir={tmp_path / 'profile'}", "--dump-dom", page.as_uri()],
                          capture_output=True, text=True, timeout=120, stdin=subprocess.DEVNULL).stdout


def test_the_released_script_draws_a_countersigned_slot_with_its_coverage_and_refuses_nothing(monkeypatch, tmp_path):
    """The slot's by, at and through are 0.31.0's own members, so a release set-up draws the page (it refuses unknown ones)."""
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "none"))
    part = {**STAMP, "rung": "countersigned_in_part", "through_step": 2}
    rows = view([deal(1), deal(2)], countersigns={deal(1)["deal"]: part, deal(2)["deal"]: STAMP})
    text = _drawn_text(rows, tmp_path)
    assert "Another key also signed these records" in text and "2 of 2" in text and "refused" not in text.lower()


@pytest.mark.skipif(not os.environ.get("ARD_VIEWER_MAIN"), reason="only a main run builds the script (ARD_VIEWER_MAIN)")
@pytest.mark.parametrize("stamps, count", [([STAMP, {}], "1 of 2"), ([STAMP, STAMP], "2 of 2")])
def test_the_main_viewer_draws_the_countersign_the_history_row_says(tmp_path, stamps, count):
    """The real script in headless Chrome: Maya's History after the countersign counts it (#641), never 0 of 2. The words around
    the count are the viewer's and change with it (a partly countersigned book read "not checked here" before capsule-viewer
    #690), so only the countersign line and its count are pinned."""
    import re
    # the two deals are 20 seconds apart: a deal joins its listing only when the two pick each other alone (_joined)
    listing = [listed(n, AT.format(n * 20), AT.format(n * 20), role="buyer") for n in (1, 2)]
    rows = view([deal(1, role="bought", at=AT.format(20)), deal(2, role="bought", at=AT.format(40))],
                countersigns={deal(2, role="bought")["deal"]: stamps[0], deal(1, role="bought")["deal"]: stamps[1]},
                listing=listing, sealed={deal(n, role="bought")["deal"]: {"msat": 100000} for n in (1, 2)},
                v5={"site": None, "disputes": {"open": 0, "decided": 0}})
    text = _drawn_text(rows, tmp_path)
    # Every place the page states the countersign says this count. Other "0 of 2" fractions on the page are not the
    # countersign: since capsule-viewer #1050 the Backed-by tiles and Checks rows open in place and state the witness
    # stamps' own fraction ("Witnessed: 0 of 2 rows carry the witness's time-stamp."), which this book has none of.
    said = re.findall(r"Another key also signed (\d+ of \d+) deals", text)
    assert said and set(said) == {count}
    assert "or more" not in text and "100 sat" in text  # the viewer says a whole sat in sats (capsule-viewer#824); the owner's own page says the deal's own price (#674)


def live_listed(n: int, role="seller", key="ab" * 32):
    """One deal as the live ``deal list --json`` prints it (evidencebook capsulectl deal_list.go): the summary says "not
    recorded" and no amount for every live x-deal-v1 deal, and the counterparty is known by key (#674 hand run of 1a63e02)."""
    return {**listed(n, "2026-11-29T10:00:00Z", "2026-11-29T10:00:09Z", role=role), "state": "open", "version": "x-deal-v1",
            "summary": {"what": "badges", "counterparty": "not recorded", "amount": None, "outcome": "open", "text": ""},
            "counterparty_key": key, "counterparty_fingerprint": key[:16]}


def _owner_rows(listing, sealed=None):
    return pages.history_input([deal(1)], name="Kestrel Print", built_at="2026-11-29T11:00:00Z", witnessed=None,
                               listing=listing, sealed=sealed, v5={"site": None, "disputes": {"open": 0, "decided": 0}})["rows"]


def test_an_owner_row_names_the_sellers_name_and_price_its_own_book_carries_674():
    # Sherlock2 (#674, capsule-viewer#713 step 8): the owner's own page says who the deal was with and what it cost
    row = _owner_rows([live_listed(1)], sealed={deal(1)["deal"]: {"name": "Alder Print Co.", "msat": 2000}})[0]
    assert row["counterparty"] == "Alder Print Co." and row["amount"] == {"value": "2000", "assetCode": "BTC", "assetScale": 11} and "amount_is_floor" not in row and "value_band" not in row


def test_a_live_listing_alone_gives_the_deal_number_and_the_card_band_never_a_guess_674():
    row = _owner_rows([live_listed(1)])[0]  # the book gave nothing: only `deal list --json`'s own members
    # #1194: the number chat says for this deal, never a key reference that matches nothing a person has seen
    assert row["counterparty"] == f"deal {live_listed(1)['deal_id'][5:13]}"
    assert row["amount_is_floor"] is True and "money" not in row  # the card's band amount, sent as a floor: claims no more than the card does
    assert "counterparty" not in _owner_rows([])[0]  # the entry joins to no listed deal


def test_the_sealed_price_must_be_a_non_negative_whole_number_674():
    for bad in ({"msat": -1}, {"msat": "2000"}, {}):
        assert _owner_rows([live_listed(1)], sealed={deal(1)["deal"]: bad})[0]["amount_is_floor"] is True


def test_the_owners_page_says_the_deals_own_price_with_the_released_viewer_too_1136():
    """evidencebook-skills#1136: a page with no v5 members is still the owner's own, so the price is exact."""
    rows = view([deal(1)], listing=[live_listed(1)], sealed={deal(1)["deal"]: {"name": "Alder Print Co.", "msat": 2000}})["rows"]
    assert "counterparty" not in rows[0] and rows[0]["amount"] == {"value": "2000", "assetCode": "BTC", "assetScale": 11} and "amount_is_floor" not in rows[0]


def test_the_owners_page_says_a_dollar_deals_own_price_not_the_card_floor():
    sealed = {deal(1)["deal"]: {"amount": {"value": "1500", "assetCode": "USD", "assetScale": 2}}}
    row = view([deal(1)], listing=[live_listed(1)], sealed=sealed)["rows"][0]
    assert row["amount"] == {"value": "1500", "assetCode": "USD", "assetScale": 2} and "amount_is_floor" not in row


def test_the_own_page_of_scenario_bs_buyer_is_headed_with_becket_not_maya(monkeypatch):
    import types
    import desktop_server
    monkeypatch.setattr(desktop_server, "ROLE", "becket")
    monkeypatch.setattr(desktop_server, "BUYER", "becket")
    monkeypatch.setattr(desktop_server, "label", lambda name: {"becket": "Becket", "maya": "Maya"}.get(name, name))
    monkeypatch.setattr(desktop_server, "session", lambda: types.SimpleNamespace(maya="the buyer's party"))
    assert desktop_server._own() == ("the buyer's party", "Becket")
    monkeypatch.setattr(desktop_server, "BUYER", "maya")
    assert desktop_server._own()[1] == "Maya"


def test_a_deal_whose_card_entry_has_no_amount_takes_the_exact_price_without_a_floor_flag():
    # Scenario B hand run at 570d7ec0a: deal-6ef8c69a5c1c2871 (15.00 USD) was on the /6 card with no amount, so the row had no
    # floor flag, and swapping in the exact price deleted the flag with ``del`` and refused the page with 'amount_is_floor'
    bare = {k: v for k, v in deal(1, role="bought").items() if k != "amount"}
    sealed = {bare["deal"]: {"amount": {"value": "1500", "assetCode": "USD", "assetScale": 2}}}
    row = view([bare], listing=[live_listed(1, role="buyer")], sealed=sealed)["rows"][0]
    assert row["amount"] == {"value": "1500", "assetCode": "USD", "assetScale": 2} and "amount_is_floor" not in row
    # and with no exact price either, the row carries no amount at all (the viewer's amount is optional)
    row = view([bare], listing=[live_listed(1, role="buyer")])["rows"][0]
    assert "amount" not in row and "amount_is_floor" not in row


def test_a_zero_amount_is_no_price_so_a_free_sample_row_keeps_no_amount():
    # Scenario B hand run at 4f7987d5f: Becket's seven backfilled sample purchases (price 0) read "0.00 USD"
    bare = {k: v for k, v in deal(1, role="bought").items() if k != "amount"}
    for zero in ({"msat": 0}, {"amount": None}):
        row = view([bare], listing=[live_listed(1, role="buyer")], sealed={bare["deal"]: zero})["rows"][0]
        assert "amount" not in row and "amount_is_floor" not in row


def test_a_page_given_no_sealed_price_keeps_the_band_674():
    rows = view([deal(1)], listing=[live_listed(1)])["rows"]
    assert rows[0]["amount_is_floor"] is True


def test_a_sample_row_never_carries_the_other_side_or_the_deals_price_even_when_its_book_has_them_674():
    # the viewer refuses `counterparty` on a sample row; a sample deal keeps the card's own band text
    row = pages.history_input([deal(1, at=AT.format(10))], name="Kestrel Print", built_at="2026-11-29T11:00:00Z", witnessed=None,
                              listing=[{**live_listed(1), "opened_at": AT.format(10), "last_record_at": AT.format(10)}],
                              sealed={deal(1)["deal"]: {"name": "Alder Print Co.", "msat": 2000}},
                              sample_before=pages._when(AT.format(30)).timestamp(),
                              v5={"site": None, "disputes": {"open": 0, "decided": 0}})["rows"][0]
    assert row["sample"] is True and "counterparty" not in row and row["amount_is_floor"] is True


class Book:
    """A party's own book as capsulectl reads it: the report's payment row, a copy and its verdict."""
    def __init__(self, tmp_path, *, owed=None, seller=("Alder Print Co.", "alder.test"), verdict="VALID", refuse=False):
        self.tmp_path, self.owed, self.seller, self.verdict, self.refuse, self.logged = tmp_path, owed, seller, verdict, refuse, []

    def log(self, text):
        self.logged.append(text)

    def report(self, deal_id):
        if self.refuse:
            raise pages.pt.Refused("no report")
        rows = [{"id": pages.pt.PAID, "owed": self.owed}] if self.owed else []
        return {"report": {"rows": rows}}

    def bundle(self, deal_id):
        opening = {"seller": {"name": {"text": self.seller[0]}, "domain": {"text": self.seller[1]}}}
        path = self.tmp_path / f"{deal_id}.json"
        path.write_text(json.dumps({"extensions": {"x-deal-v1": {"book": {"opening": opening}}}}))
        return path

    def verify(self, bundle, report_on_fail=False):
        return {"verdict": self.verdict}


def test_the_sealed_details_are_read_where_the_receipt_reads_them_674(tmp_path):
    book = Book(tmp_path, owed={"amount_minor": 2000, "currency": "BTC"})
    got, key = pages._sealed_details(book, [deal(1, role="bought")], [live_listed(1, role="buyer")], None), deal(1)["deal"]
    assert got == {key: {"msat": 2000, "name": "Alder Print Co."}}  # the name alone, not "(alder.test)"
    # a seller's book holds no buyer name: its row has the price and the key reference only
    seller = pages._sealed_details(book, [deal(1, role="provided")], [live_listed(1, role="seller")], None)
    assert seller == {key: {"msat": 2000}}


def test_the_sealed_details_leave_out_what_cannot_be_read_and_log_it_674(tmp_path):
    key = deal(1)["deal"]
    args = ([deal(1, role="bought")], [live_listed(1, role="buyer")], None)
    assert pages._sealed_details(Book(tmp_path, refuse=True), *args) == {key: {"name": "Alder Print Co."}}
    assert pages._sealed_details(Book(tmp_path, owed={"amount_minor": 2000}, verdict="INVALID"), *args) == {key: {"msat": 2000}}
    refused = Book(tmp_path, refuse=True)
    pages._sealed_details(refused, *args)
    assert any("report of" in line for line in refused.logged)
    usd = Book(tmp_path, owed={"amount_minor": 2000, "currency": "USD"}, seller=("", ""))
    # the dollar run's payment row is cents: the owner's page says the deal's own price, not the card's band floor (Scenario B
    # hand run: a $15.00 order read "10 USD or more"); a blank name is no name
    assert pages._sealed_details(usd, *args) == {key: {"amount": {"value": "2000", "assetCode": "USD", "assetScale": 2}}}
    free = Book(tmp_path, owed={"amount_minor": 0, "currency": "USD"}, seller=("", ""))
    assert pages._sealed_details(free, *args) == {key: {}}  # a free sample purchase has no price to say, not "0.00 USD"
    other = Book(tmp_path, owed={"amount_minor": 2000, "currency": "EUR"}, seller=("", ""))
    assert pages._sealed_details(other, *args) == {key: {}}  # a currency the demo has no rail for is left out, never guessed


def test_a_sealed_sample_deal_is_skipped_674(tmp_path):
    before = pages._when(AT.format(30)).timestamp()
    book = Book(tmp_path, owed={"amount_minor": 2000, "currency": "BTC"})
    listing = [{**live_listed(1, role="buyer"), "opened_at": AT.format(10), "last_record_at": AT.format(10)}]
    assert pages._sealed_details(book, [deal(1, role="bought", at=AT.format(10))], listing, before) == {}


def test_a_report_or_copy_of_another_shape_leaves_the_field_out_and_never_stops_the_card_674(tmp_path):
    key, args = deal(1)["deal"], ([deal(1, role="bought")], [live_listed(1, role="buyer")], None)

    class Odd(Book):
        def __init__(self, tmp_path, report=None, copy="null"):
            super().__init__(tmp_path)
            self._report, self._copy = report, copy

        def report(self, deal_id):
            return self._report

        def bundle(self, deal_id):
            path = self.tmp_path / "odd.json"
            path.write_text(self._copy)
            return path

    paid = lambda owed: {"report": {"rows": [{"id": pages.pt.PAID, "owed": owed}]}}  # noqa: E731
    for report in (paid("2000 msat"), paid(None), {"report": {"rows": None}}, {"report": None}, {}):
        assert pages._sealed_details(Odd(tmp_path, report), *args) == {key: {}}, report  # copy "null": no name either
    assert pages._sealed_details(Odd(tmp_path, paid({"amount_minor": 5, "currency": "BTC"}), copy="[1]"), *args) == {key: {"msat": 5}}


def _overlap_rows(entries, listing, records_of=None):
    return pages._joined(entries, listing, records_of)


def test_two_overlapping_deals_each_join_their_own_book_by_the_first_record_743():
    """Deal 2 is agreed while deal 1 is still open, so its ``agreed_at`` sits in both deals' log windows: the time window alone
    joins neither (#743). The card entry's book id is its deal book's first record, which the party's own copy of that deal holds."""
    a, b = deal(1, role="bought", at="2026-11-29T10:00:05Z"), deal(2, role="bought", at="2026-11-29T10:00:40Z")
    listing = [listed(1, "2026-11-29T10:00:00Z", "2026-11-29T10:09:00Z", role="buyer"),
               listed(2, "2026-11-29T10:00:30Z", "2026-11-29T10:09:30Z", role="buyer")]
    assert _overlap_rows([a, b], listing) == {}  # the first pass guesses nothing
    held, asked = {listing[0]["deal_id"]: {a["deal"], "rec-a2"}, listing[1]["deal_id"]: {b["deal"], "rec-b2"}}, []

    def records_of(deal_id):
        asked.append(deal_id)
        return held[deal_id]
    got = _overlap_rows([a, b], listing, records_of)
    assert {k: v["deal_id"] for k, v in got.items()} == {a["deal"]: listing[0]["deal_id"], b["deal"]: listing[1]["deal_id"]}
    # a copy that cannot be read, or holds no such record, or two that do, leaves the entry unjoined: never a guess
    assert _overlap_rows([a, b], listing, lambda d: set()) == {}
    assert b["deal"] not in _overlap_rows([a, b], listing, lambda d: {a["deal"], b["deal"]})  # two copies hold it: no pick


def test_deals_that_join_by_time_alone_read_no_copy_743():
    a, b = deal(1, role="bought", at=AT.format(20)), deal(2, role="bought", at=AT.format(40))
    listing = [listed(n, AT.format(n * 20), AT.format(n * 20), role="buyer") for n in (1, 2)]

    def never(deal_id):
        raise AssertionError("a deal the time window settles needs no copy")
    assert len(_overlap_rows([a, b], listing, never)) == 2


class Overlapping(Maya):
    """Maya's book with two deals open at once (#743): each has its own price and seller, and its own copy holds its own first
    record (a record's ``capsule_id``, as the card's own bundle and every evidencebook bundle name them)."""
    SELLERS = {1: ("Alder Print Co.", 2000), 2: ("Birch Press", 3000)}

    def deals(self):
        return [{**live_listed(1, role="buyer"), "opened_at": "2026-11-29T10:00:00Z", "last_record_at": "2026-11-29T10:09:00Z"},
                {**live_listed(2, role="buyer"), "opened_at": "2026-11-29T10:00:30Z", "last_record_at": "2026-11-29T10:09:30Z"}]

    def card_bundle(self, shared):
        path = super().card_bundle(shared)
        doc = json.loads(path.read_text())
        doc["extensions"]["x-standard-history/v0"]["deals"] = [deal(1, role="bought", at="2026-11-29T10:00:05Z"),
                                                               deal(2, role="bought", at="2026-11-29T10:00:40Z")]
        path.write_text(json.dumps(doc))
        return path

    def _n(self, deal_id):
        return int(deal_id[-1])

    def report(self, deal_id):
        return {"report": {"rows": [{"id": pages.pt.PAID, "owed": {"amount_minor": self.SELLERS[self._n(deal_id)][1],
                                                                   "currency": "BTC"}}]}}

    def bundle(self, deal_id):
        n, name = self._n(deal_id), self.SELLERS[self._n(deal_id)][0]
        path = self.tmp_path / f"{deal_id}.json"
        path.write_text(json.dumps({"records": [{"capsule_id": deal(n)["deal"]}, {"capsule_id": f"later-{n}"}],
                                    "extensions": {"x-deal-v1": {"book": {"opening": {"seller": {
                                        "name": {"text": name}, "domain": {"text": "x.test"}}}}}}}))
        return path


def test_the_card_page_gives_two_overlapping_deals_each_its_own_price_and_name_743(monkeypatch, tmp_path):
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setattr(pages.pt, "anchor_witness", lambda out: "pass")
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "none"))
    monkeypatch.setattr(pages, "main_viewer_dir", lambda: tmp_path)
    monkeypatch.setattr(pages, "viewer_script", lambda: "")
    p = Overlapping(tmp_path, {f"deal-{n:016x}": STAMP for n in (1, 2)})
    page = pages.card_page(p, "Maya", rail="simulated", seller=False).read_text()
    rows = json.loads(page.split('id="history-input">')[1].split("</script>")[0])["rows"]
    # each row keeps the details of its own deal, told apart by its own log's first and last record times
    assert {r["opened_at"]: (r["amount"]["value"], r["counterparty"], r["last_at"]) for r in rows} == {
        "2026-11-29T10:00:00Z": ("2000", "Alder Print Co.", "2026-11-29T10:09:00Z"),
        "2026-11-29T10:00:30Z": ("3000", "Birch Press", "2026-11-29T10:09:30Z")}


# evidencebook-skills#767: the card is counted as of the last witness stamp, so for a minute or so after both sides have
# spoken it reads the own row "not_due" while the party's live report already reads "agreed_so_far". One deal state, one sentence.

class Live:
    """A party's live report (``deal report --read-only``) of its one deal: the rows' ids and statuses it says."""
    def __init__(self, rows, refuse=False):
        self.rows, self.refuse, self.logged = rows, refuse, []

    def log(self, text):
        self.logged.append(text)

    def report(self, deal_id):
        if self.refuse:
            raise pages.pt.Refused("no report")
        return {"report": {"rows": self.rows}}


def _report_rows(own_id, status, other="agreed_so_far", value="met"):
    other_id = pages.pt.PAID if own_id == pages.pt.DELIVERED else pages.pt.DELIVERED
    return [{"id": own_id, "status": status, "value": value}, {"id": other_id, "status": other, "value": "met"}]


def _page_sentence(card_status, report, role="bought", refuse=False):
    """The row's sentence for a card whose own row reads ``card_status``, drawn the way card_page draws it."""
    d = deal(1, role=role, rows=[{"owed_by": "counterparty", "status": card_status}, {"owed_by": "holder", "status": card_status}])
    joined = {d["deal"]: live_listed(1, role={"bought": "buyer", "provided": "seller"}[role])}
    book = Live(report, refuse=refuse)
    live = pages._live_own_rows(book, [d], None, joined)
    row = pages.history_input([d], name="Maya", built_at="2026-11-29T11:00:00Z", witnessed=None, live=live)["rows"][0]
    return row["outcome"], row["result"], book


@pytest.mark.parametrize("role, own_id", [("bought", pages.pt.PAID), ("provided", pages.pt.DELIVERED)])
def test_one_deal_state_reads_one_sentence_whichever_the_stamp_has_reached_767(role, own_id):
    # the stamp has not reached the statements (card not_due) and has (card agreed_so_far): the live report says the same
    report = _report_rows(own_id, "agreed_so_far")
    before = _page_sentence("not_due", report, role)[:2]
    after = _page_sentence("agreed_so_far", report, role)[:2]
    assert before == after == ("Going as agreed so far", "open")


def test_the_live_report_waiting_is_taken_too_767():
    assert _page_sentence("not_due", _report_rows(pages.pt.PAID, "waiting"))[:2] == (
        "Waiting for the other party to say how it went", "open")


def test_a_report_that_also_says_not_due_keeps_nothing_is_due_yet_767():
    assert _page_sentence("not_due", _report_rows(pages.pt.PAID, "not_due", other="not_due", value=None))[:2] == (
        "Nothing is due yet", "open")


@pytest.mark.parametrize("other", ["ruled", "in_dispute", "in_disagreement"])
def test_a_ruling_or_dispute_in_the_report_is_never_promoted_over_the_card_767(other):
    # a stale card must not draw "Payment met" or "Going as agreed" for a deal whose report holds a ruling or a dispute
    assert _page_sentence("not_due", _report_rows(pages.pt.PAID, "agreed_so_far", other=other))[0] == "Nothing is due yet"
    assert _page_sentence("not_due", _report_rows(pages.pt.PAID, "ruled", value="not_met"))[0] == "Nothing is due yet"


def test_only_a_not_due_row_reads_the_report_and_an_unreadable_report_keeps_the_card_767():
    # a card row that already says something is never replaced, and the report is not even read for it
    assert _page_sentence("agreed", _report_rows(pages.pt.PAID, "waiting"))[0] == "Payment met · both sides said so"
    assert _page_sentence("agreed", _report_rows(pages.pt.PAID, "waiting"))[2].logged == []
    outcome, result, book = _page_sentence("not_due", [], refuse=True)
    assert (outcome, result) == ("Nothing is due yet", "open") and "no report" in book.logged[0]


def test_a_sample_deal_and_the_other_partys_row_are_left_alone_767():
    d = deal(1, role="bought", at="2026-11-29T10:00:01Z", rows=[{"owed_by": "counterparty", "status": "not_due"},
                                                                {"owed_by": "holder", "status": "not_due"}])
    joined = {d["deal"]: live_listed(1, role="buyer")}
    sampled = pages._live_own_rows(Live(_report_rows(pages.pt.PAID, "agreed_so_far")), [d], 1e12, joined)
    assert sampled == {}  # a sample deal is history from before this run
    rows = pages._caught_up(d["rows"], {"status": "agreed_so_far", "value": "met"})
    assert rows[0] == {"owed_by": "counterparty", "status": "not_due"} and rows[1]["status"] == "agreed_so_far"


@pytest.mark.parametrize("odd", [[{"id": pages.pt.PAID, "status": []}], [{"id": pages.pt.PAID, "status": {"a": 1}}],
                                 [{"id": pages.pt.PAID, "status": "waiting", "value": ["met"]}], ["not a row"], None])
def test_a_report_of_another_shape_keeps_the_card_and_never_fails_the_page_767(odd):
    outcome, result, book = _page_sentence("not_due", odd)
    assert result == "open" and outcome in ("Nothing is due yet", "Waiting for the other party to say how it went")


def test_the_released_script_shows_the_real_ruled_against_deal_of_a_received_card_and_keeps_its_samples_apart(
        monkeypatch, tmp_path):
    """The vendored script drawing the demo's own page model of a real card from a hand run, as Maya received it after the
    ruling: 10 sample deals and 1 real deal, disputed and ruled against (PR 792's hand run P1). On a card as of the seed's
    held-from time or later the page says the real deal did not go as agreed and shows the samples as a tile of their own,
    counted nowhere; on an older card it shows no outcome counts; without the count it called all 11 real."""
    import hashlib
    import pathlib
    card = pathlib.Path(__file__).parent / "fixtures" / "kestrel-card-ruled-against.json"
    doc = json.loads(card.read_text())
    sh = doc["extensions"]["x-standard-history/v0"]
    counts = doc["disclosures"][doc["records"][0]["capsule_id"]]["agent_input"]
    assert counts["outcomes"] == {"held": 10, "did_not_hold": 1, "undecided": 0, "of": 11}
    assert counts["disputes"]["received"]["by_outcome"]["against"] == 1
    key = doc["records"][0]["key_id"]
    as_of = pages._epoch(sh["as_of"]["anchor_time"])
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "none"))
    verify = {"verdict": "VALID", "bundle_digest": hashlib.sha256(pages._canonical(doc).encode()).hexdigest(),
              "producer_signatures": {"status": "pass"}}
    drawn = {}
    for tag, samples in (("held", (10, key, as_of - 3600)), ("older", (10, key, as_of + 60)), ("without", None)):
        view = pages.received_card_input(card, verify, seller="kestrel", deals=[], built_at="2026-12-03T07:09:00Z",
                                         sample_deals=samples)
        (tmp_path / tag).mkdir()
        drawn[tag] = _drawn_text(view, tmp_path / tag)
    held = drawn["held"]
    # the pinned viewer (set 6) words the count "1 deal , 1 didn't go as agreed" in one line; v0.43.0 (set 7, capsule-viewer#2422)
    # says "1 deal" and the outcome in a tile of its own: the viewer owns its words, so either is the page saying the same count
    assert "Didn't go as agreed" in held and ("1 deal , 1 didn't go as agreed" in held
                                              or ("Didn't go as agreed 1 deal" in held and re.search(r"(?<!\d)0 Met 1 Not met", held))), held
    # capsule-viewer#1378 starts the tile with a capital; only that letter may differ between the pinned viewer and main.
    assert re.search(r"10 [Ss]ample deals, not counted above", held) and "11 deals" not in held
    assert "Outcome counts not shown" not in held
    assert "Outcome counts not shown: this history includes sample deals." in drawn["older"] and "11 deals" not in drawn["older"]
    assert "11 deals , 1 didn't go as agreed" in drawn["without"] and "sample deals" not in drawn["without"].lower()


def test_a_history_page_body_has_no_margin_so_no_white_frame_shows_around_the_paper(monkeypatch, tmp_path):
    """The browser's default 8 px body margin left a white frame around the view's paper (Ethan, PR 792 hand run);
    capsule-viewer's own page template resets it, and so does the demo's page shell. Read back in headless Chrome."""
    import re
    import subprocess
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "none"))
    shell = pages.history_page(view([deal(1)]), "History")
    assert "<style>body{margin:0}</style></head>" in shell
    probe = "<script>document.body.setAttribute('data-margin',getComputedStyle(document.body).margin)</script></body>"
    page = tmp_path / "m.html"
    page.write_text(shell.replace("</body>", probe), encoding="utf-8")
    chrome = next((c for c in (os.environ.get("CHROME", ""), "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
                               *(shutil.which(n) or "" for n in ("google-chrome", "google-chrome-stable", "chromium")))
                   if c and os.path.exists(c)), None)
    if chrome is None:
        pytest.fail("NOT RUN: no Chrome to draw the History page (set CHROME)")
    dom = subprocess.run([chrome, "--headless=new", "--use-mock-keychain", "--password-store=basic",
                          f"--user-data-dir={tmp_path / 'profile'}", "--dump-dom", page.as_uri()],
                         capture_output=True, text=True, timeout=120, stdin=subprocess.DEVNULL).stdout
    assert re.search(r'data-margin="0px"', dom), dom[:300]


def _drawn_disputes_line(view, tmp_path) -> str | None:
    """The text of the vendored page's received-disputes line (``data-history="disputes-received"``), or None when the page
    draws none."""
    import re
    dom = _drawn_text(view, tmp_path, dom_only=True)
    assert 'data-stamp="shared"' in dom, dom[:500]  # the card itself was drawn, so a missing line is the page's choice
    m = re.search(r'<p[^>]*data-history="disputes-received"[^>]*>(.*?)</p>', dom, flags=re.S)
    return html.unescape(re.sub(r"<[^>]+>", "", m.group(1))) if m else None


def _tally(**by) -> dict:
    """A received-disputes tally as capsulectl counts it: the buckets given, every other one zero, all in one forum."""
    keys = ("against", "open", "for", "split", "no_finding", "withdrawn")
    n = {k: by.get(k, 0) for k in keys}
    of = sum(n.values())
    return {"received": {"of": of, "by_outcome": {**n, "of": of},
                         "by_forum": {"auto": of, "network": 0, "rail": 0, "external": 0, "of": of}}}


@pytest.mark.parametrize("tag, tally, named, samples_split", [
    ("named", _tally(against=1), True, True),
    ("unnamed", _tally(against=1), False, True),
    ("zero", _tally(), True, True),
    ("several", _tally(against=1000, open=200, **{"for": 30}, split=4, withdrawn=5), True, True),
    ("withheld", _tally(against=1), True, False),
    ("withheld-unnamed", _tally(against=2, open=1), False, False),
    ("withheld-zero", _tally(), True, False),
])
def test_the_chat_words_a_received_cards_disputes_as_the_vendored_page_draws_them_829(monkeypatch, tmp_path, tag, tally,
                                                                                      named, samples_split):
    """Page and chat never word one card two ways (Sherlock2 on #829): the line the released script draws from the card,
    or its absence, is the clause screens.card_line says from the same counts, for a named and an unnamed holder (the page's
    rule, pages.received_holder_name), no dispute, a card whose samples cannot be split, and several buckets."""
    import hashlib
    import types
    import screens
    card = Path(__file__).parent / "fixtures" / "kestrel-card-ruled-against.json"
    doc = json.loads(card.read_text())
    key = doc["records"][0]["key_id"]
    counts = doc["disclosures"][doc["records"][0]["capsule_id"]]["agent_input"]
    counts["disputes"] = {**counts["disputes"], **tally}
    as_of = pages._epoch(doc["extensions"]["x-standard-history/v0"]["as_of"]["anchor_time"])
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "none"))
    bundle = tmp_path / "card.json"
    bundle.write_text(json.dumps(doc))
    verify = {"verdict": "VALID", "bundle_digest": hashlib.sha256(pages._canonical(doc).encode()).hexdigest(),
              "producer_signatures": {"status": "pass"}}
    deals = [types.SimpleNamespace(seller="kestrel", seller_key=key)] if named else []
    held_from = as_of - 3600 if samples_split else as_of + 60  # an older card cannot be split from its samples
    view = pages.received_card_input(bundle, verify, seller="kestrel", deals=deals, built_at="2026-12-03T07:09:00Z",
                                     sample_deals=(10, key, held_from))
    holder = pages.seller_label("kestrel") if named else None
    assert view["holder"].get("name") == holder
    drawn = _drawn_disputes_line(view, tmp_path)
    real = pages.real_counts(counts, doc["extensions"]["x-standard-history/v0"]["as_of"]["anchor_time"], 10, held_from)
    chat = screens.card_line(counts, samples=(10, real), holder=holder)
    if drawn is None:
        assert tally["received"]["of"] == 0 and "isputes" not in chat, chat
    else:
        assert chat.endswith(" " + drawn), (drawn, chat)
    if tag == "several":
        assert drawn == ("Disputes received from other parties, across all counted deals: 1,239 (1,000 ruled against Kestrel "
                         "Print, 200 still open, 30 ruled for Kestrel Print, 4 split, 5 withdrawn).")


def test_the_card_page_names_the_viewer_that_drew_it(tmp_path, monkeypatch):
    # #1812: a reader can tell which capsule-viewer drew the page, as on the quickstart pages
    set_dir, main_dir = tmp_path / "viewer-set", tmp_path / "viewer-main"
    for folder, field, value in ((set_dir, "set", "6"), (main_dir, "built", "a" * 40)):
        folder.mkdir()
        (folder / "history-view.iife.js.sha256").write_text("b" * 64 + "  history-view.iife.js\n")
        (folder / field).write_text(value + "\n")
    monkeypatch.setattr(pages, "main_viewer_dir", lambda: None)
    monkeypatch.setattr(pages, "set_viewer_dir", lambda: set_dir)
    assert pages.viewer_label() == "this page's code: capsule-viewer History script, release set 6, sha256 " + "b" * 12
    monkeypatch.setattr(pages, "main_viewer_dir", lambda: main_dir)
    assert pages.viewer_label() == "this page's code: capsule-viewer History script, evidencebook aaaaaaa, sha256 " + "b" * 12
    monkeypatch.setattr(pages, "viewer_script", lambda: "")
    assert pages.html.escape(pages.viewer_label()) in pages.history_page({"rows": []}, "t")


def test_the_viewer_label_does_not_fail_a_page_when_the_origin_is_unrecorded(tmp_path, monkeypatch):
    monkeypatch.setattr(pages, "main_viewer_dir", lambda: None)
    monkeypatch.setattr(pages, "set_viewer_dir", lambda: tmp_path / "nothing")
    assert pages.viewer_label().endswith("unrecorded origin, sha256 unknown")
