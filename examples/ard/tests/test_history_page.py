"""capsule-viewer#681 and #843, the demo half: what the demo's own History page input tells the viewer. It carries the party's
signed card and capsulectl's verify answer, and for each deal the card counts only facts the party's own records give: no
Countersigned without a countersigner, no text above the header, the deals' real first and last record times, the deal's
own price and which deals are sample history. The viewer words every status and outcome itself."""
from __future__ import annotations

import hashlib
import html
import json
import os
from pathlib import Path
import re
import shutil
from types import SimpleNamespace

import pytest

import pages
import party as pt
import wording

AT = "2026-11-29T10:00:{:02d}Z"


def deal(n: int, *, role="provided", rows=None, happened="stamped_by_both", at=None):
    return {"deal": f"{n:02x}" * 32, "agreed_at": at or AT.format(n), "role": role,
            "amount": {"value": "100", "assetCode": "BTC", "assetScale": 8},
            "rows": rows if rows is not None else [{"owed_by": "counterparty", "status": "agreed", "value": "met"},
                                                   {"owed_by": "holder", "status": "agreed", "value": "met"}],
            "happened": happened, "disputes": []}


def card_doc(deals):
    """A party's own card bundle as ``card_bundle`` writes it, counting ``deals``."""
    return {"records": [{"capsule_id": "c1", "key_id": "k"}], "disclosures": {"c1": {"agent_input": {"outcomes": {"of": len(deals)}}}},
            "extensions": {"x-standard-history/v0": {"as_of": {"anchor_time": "2026-11-29T10:05:00Z"}, "deals": deals}}}


def verified(doc, **more):
    """capsulectl's ``verify`` answer for ``doc``: it binds the bundle by its digest, which the viewer checks."""
    return {"verdict": "VALID", "bundle_digest": hashlib.sha256(pages._canonical(doc).encode()).hexdigest(), **more}


def view(deals, **kw):
    doc = card_doc(deals)
    return pages.owner_card_input(doc, verified(doc), name="Kestrelwick Badge Works", built_at="2026-11-29T11:00:00Z", witnessed=None, **kw)


def _bounded(seconds):
    """A command prefix that ends what follows after `seconds`, also when pytest is gone."""
    return ["perl", "-e", "alarm shift; exec @ARGV or die", str(seconds)]


def test_the_bound_on_chrome_holds_after_its_starter_is_gone():
    import subprocess
    import sys
    import time

    starter = "import subprocess, sys; print(subprocess.Popen(sys.argv[1:], stdout=subprocess.DEVNULL).pid)"
    out = subprocess.run([sys.executable, "-c", starter, *_bounded(2), "sleep", "60"],
                         capture_output=True, text=True, timeout=30, check=True)
    pid, deadline = int(out.stdout), time.monotonic() + 15
    while time.monotonic() < deadline:
        try:
            os.kill(pid, 0)
        except ProcessLookupError:
            return
        time.sleep(0.1)
    pytest.fail(f"process {pid} outlived its bound")


def test_a_deal_no_witness_has_timed_is_not_drawn_as_witnessed():
    # a /5 card counts it (no_witness_time): the card's own witnessed anchor is not that deal's witness
    def page(deals):
        doc = card_doc(deals)
        got = pages.owner_card_input(doc, verified(doc), name="Kestrelwick Badge Works", built_at="2026-11-29T11:00:00Z",
                                     witnessed={"by": "w", "at": "2026-11-29T10:00:00Z"})
        return [got["deals"][d["deal"]]["time_stamped"]["state"] for d in sorted(deals, key=lambda d: d["deal"])]

    assert page([deal(1), deal(2)]) == ["passed", "passed"]
    assert page([deal(1), {**deal(2), "no_witness_time": True}]) == ["passed", "none"]


def listed(n: int, opened: str, last: str, role="seller"):
    return {"deal_id": f"deal-{n:016x}", "kind": "deal", "role": role, "opened_at": opened, "last_record_at": last}


@pytest.mark.parametrize("happened", ["stamped_by_both", "receipt_only", "no_record"])
def test_no_deal_is_countersigned_because_both_sides_stamped_it(happened):
    got = view([deal(1, happened=happened)])
    assert got["deals"][deal(1)["deal"]]["countersigned"] == {"state": "none"}


def test_the_input_is_the_signed_card_and_the_demo_adds_no_row_check_or_wording():
    got = view([deal(1), deal(2)])
    assert (got["reader"], got["page"], got["audience"]) == ("owner", "deals", {"kind": "private"})
    assert got["rows"] == [] and got["checks"] == []  # the viewer shows capsulectl verify's checks, not the demo's
    # every check the viewer draws is credited to this source (history-view ranBy), and some checks are the deal copy's and the
    # report's, not the card's verify: it names the party's own profile, never "capsulectl verify" alone (Codex on #1782)
    assert got["checked"]["by"] == "your own copy of capsulectl"
    assert json.loads(got["machine"]["text"]) == card_doc([deal(1), deal(2)])
    for member in got["deals"].values():  # every member is raw: no outcome, result, status or wording of the demo's own
        assert set(member) <= {"opened_at", "last_at", "time_stamped", "countersigned", "sample", "amount", "counterparty",
                               "other_side", "live"}


def test_a_card_that_is_not_the_file_capsulectl_verified_is_refused_never_drawn():
    doc = card_doc([deal(1)])
    with pytest.raises(pages.pt.Refused, match="not the file capsulectl verified"):
        pages.owner_card_input(doc, {**verified(doc), "bundle_digest": "0" * 64}, name="Kestrelwick Badge Works",
                               built_at="2026-11-29T11:00:00Z", witnessed=None)


def test_the_page_puts_nothing_above_the_header(monkeypatch):
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", "/nonexistent")  # no main build: the vendored release script
    text = pages.history_page(view([deal(1)]), "History · Kestrelwick Badge Works")
    body = text[text.index("<body>") + len("<body>"):]
    assert body.startswith('<div id="history"></div>')
    assert "ard-labels" not in text and "Time-stamped by" not in text and not hasattr(pages, "labels")


def test_a_deals_real_opened_and_last_step_times_come_from_the_party_s_own_listing():
    got = view([deal(1, at="2026-11-29T10:00:05Z")],
               listing=[listed(1, "2026-11-29T10:00:04Z", "2026-11-29T10:09:30Z")])["deals"][deal(1)["deal"]]
    assert (got["opened_at"], got["last_at"]) == ("2026-11-29T10:00:04Z", "2026-11-29T10:09:30Z")


@pytest.mark.parametrize("entries, listing", [
    ([deal(1)], []),
    ([deal(1)], [listed(1, AT.format(0), AT.format(30), role="buyer")]),
    ([deal(1)], [listed(1, AT.format(20), AT.format(30))]),
    ([deal(3)], [listed(1, AT.format(0), AT.format(30)), listed(2, AT.format(2), AT.format(30))]),
    ([deal(3), deal(4)], [listed(1, AT.format(0), AT.format(30))]),
], ids=["no listing", "another role", "outside the log's times", "two listed deals fit", "two entries fit one listed deal"])
def test_without_one_sure_listed_deal_neither_time_is_sent_and_the_viewer_says_the_agreement_time(entries, listing):
    # the viewer takes opened_at and last_at together or neither (capsule-viewer#843): a guess is never half of a pair
    for member in view(entries, listing=listing)["deals"].values():
        assert "opened_at" not in member and "last_at" not in member


def test_the_join_does_not_depend_on_the_order_of_the_listing():
    entries = [deal(5, at="2026-11-29T10:00:05Z"), deal(9, at="2026-11-29T10:30:05Z")]
    a = listed(1, "2026-11-29T10:00:04Z", "2026-11-29T10:01:00Z")
    b = listed(2, "2026-11-29T10:30:04Z", "2026-11-29T10:45:00Z")
    want = [("2026-11-29T10:30:04Z", "2026-11-29T10:45:00Z"), ("2026-11-29T10:00:04Z", "2026-11-29T10:01:00Z")]
    for listing in ([a, b], [b, a]):
        got = view(entries, listing=listing)["deals"]
        assert [(got[e["deal"]]["opened_at"], got[e["deal"]]["last_at"]) for e in reversed(entries)] == want


MSAT_1000 = {"value": "1000", "assetCode": "BTC", "assetScale": 11}


def test_deals_agreed_before_the_seeds_boundary_are_sample_history_and_the_rest_were_made_in_this_run():
    deals = [deal(n) for n in (1, 2, 3, 4)]
    boundary = pages._when(AT.format(3)).timestamp()  # a deal agreed at the boundary itself is of this run
    got = view(deals, sample_before=boundary)["deals"]
    assert [got[deal(n)["deal"]].get("sample") for n in (4, 3, 2, 1)] == [None, None, True, True]
    assert not any("sample" in m for m in view(deals)["deals"].values())  # a buyer's card has no sample deal


@pytest.fixture
def seeded(monkeypatch, tmp_path):
    import test_card_stamp as t
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    return t, tmp_path


def card_rows(t, tmp_path, deals, seller):
    """The per-deal members of the page the party's own card gives, newest deal first."""
    p = t.OwnCard(tmp_path, t.report("pass"), deals=deals)
    page = pages.card_page(p, "Aldermoss Badge Works", rail="simulated", seller=seller).read_text()
    got = json.loads(page.split('id="history-input">')[1].split("</script>")[0])["deals"]
    return [got[d["deal"]] for d in sorted(deals, key=lambda d: d["agreed_at"], reverse=True)]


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
    assert got["deals"][deal(1)["deal"]]["opened_at"] == "2026-11-29T10:00:04"
    early, late = deal(1, at="2026-11-29T10:00:00Z"), deal(2, at="2026-11-29T10:00:00.100Z")
    got = view([late, early], sample_before=pages._when("2026-11-29T10:00:00.050Z").timestamp())["deals"]
    assert (got[late["deal"]].get("sample"), got[early["deal"]].get("sample")) == (None, True)
    assert view([deal(1, at="2026-11-29T05:00:00-05:00"), deal(2, at="2026-11-29T10:00:01Z")],
                sample_before=pages._when("2026-11-29T10:00:00.5Z").timestamp())["deals"][deal(1)["deal"]]["sample"]


def test_a_buyers_deal_joins_the_buyer_side_listing_and_a_listing_with_no_role_joins_nothing():
    entry = deal(1, role="bought", at="2026-11-29T10:00:05Z")
    got = view([entry], listing=[listed(1, "2026-11-29T10:00:04Z", "2026-11-29T10:09:00Z", role="buyer")])["deals"][entry["deal"]]
    assert (got["opened_at"], got["last_at"]) == ("2026-11-29T10:00:04Z", "2026-11-29T10:09:00Z")
    bare = {"deal_id": "deal-1", "kind": "deal", "opened_at": "2026-11-29T10:00:04Z", "last_record_at": "2026-11-29T10:09:00Z"}
    got = view([entry], listing=[bare])["deals"][entry["deal"]]
    assert "opened_at" not in got and "last_at" not in got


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


def test_the_history_deal_says_the_countersign_the_receipt_says():
    got = view([deal(1), deal(2)], countersigns={deal(2)["deal"]: STAMP})["deals"]
    assert got[deal(2)["deal"]]["countersigned"] == pages.countersign_slot(STAMP) and got[deal(1)["deal"]]["countersigned"] == {"state": "none"}
    none = view([deal(1), deal(2)], countersigns={deal(1)["deal"]: {"finding": "not_countersigned"}})["deals"]
    assert all(m["countersigned"] == {"state": "none"} for m in none.values())


class Maya:
    """A party whose card lists two deals, the newest countersigned (capsulectl's report stamps the listed deal)."""
    name = "maya"

    def __init__(self, tmp_path, stamps):
        self.tmp_path, self.stamps, self.logged = tmp_path, stamps, []
        self.dir = tmp_path / "maya"

    def wait_checkpoint(self, seconds=0, say=None, witness=True, until=None):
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
            "name": {"text": "Aldermoss Badge Works"}, "domain": {"text": "alder.test"}}}}}}}))
        return path

    def report(self, deal_id):
        return {"report": {"rows": [{"id": pages.pt.PAID, "owed": {"amount_minor": 1000, "currency": "BTC"}}]}}

    def verify(self, bundle, report_on_fail=False):
        assert report_on_fail  # an INVALID copy is a failed check, never an unread one (#713)
        if Path(bundle).stem.startswith("deal-"):
            return {"verdict": self.verdicts.get(Path(bundle).stem, "VALID")}
        return verified(json.loads(Path(bundle).read_text()), witness="pass")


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


def _members(got):
    """The deals' members of a page input from ``Maya``, the newest deal first (deal 2 is newer)."""
    return [got["deals"][deal(n, role="bought")["deal"]] for n in (2, 1)]


def test_the_card_page_reads_each_joined_deals_stamp_from_capsulectl_and_the_deal_says_it(maya_page):
    p, got = maya_page({"deal-0000000000000001": {"finding": "not_countersigned"}, "deal-0000000000000002": STAMP})
    assert [m["countersigned"]["state"] for m in _members(got)] == ["passed", "none"]


def test_a_deal_whose_report_cannot_be_read_stays_none_and_is_logged(maya_page):
    p, got = maya_page({"deal-0000000000000001": STAMP, "deal-0000000000000002": pages.pt.Refused("no report")})
    assert [m["countersigned"]["state"] for m in _members(got)] == ["none", "passed"]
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
    assert released["disputes"] == {"open": 2, "decided": 4} and all("other_side" in m for m in released["deals"].values())


def test_a_page_for_the_main_viewer_sends_the_raw_members_and_no_words(maya_page):
    _, got = maya_page({"deal-0000000000000001": STAMP, "deal-0000000000000002": STAMP}, main=True)
    assert got["disputes"] == {"open": 2, "decided": 4}  # received and raised: no ruling yet / a ruling of any outcome
    assert got["holder"] == {"name": "Maya"}  # a buyer has no site
    assert set(got["deals"]) == {deal(1, role="bought")["deal"], deal(2, role="bought")["deal"]}
    for key, m in got["deals"].items():
        # the owner's own page keeps the exact money; the band is for pages other people see (#674, capsule-viewer#713 step 8)
        assert "value_band" not in m and "money" not in m and "amount_is_floor" not in m
        assert m["other_side"] == {"side": "seller", "result": "met", "record": key[:16]}
        assert m["amount"] == MSAT_1000 and m["counterparty"] == "Aldermoss Badge Works"  # #674: from the book, not the listing
    # the checks are capsulectl verify's own, which the viewer reads from the answer beside the card (no demo-run check)
    assert got["checks"] == [] and got["rows"] == []
    assert got["deal_report"] == "pass" and got["machine"]["verify"]["verdict"] == "VALID"
    assert json.loads(got["machine"]["text"])["extensions"]["x-standard-history/v0"]["deals"][0]["deal"] in got["deals"]


def test_the_deal_report_check_is_the_per_deal_verify_and_a_failed_one_is_failed_not_unread(maya_page):
    stamps = {"deal-0000000000000001": STAMP, "deal-0000000000000002": STAMP}
    _, bad = maya_page(stamps, main=True, verdicts={"deal-0000000000000001": "INVALID"})
    assert bad["deal_report"] == "fail"
    p, none = maya_page(stamps, main=True, verdicts={"deal-0000000000000001": pages.pt.Refused("no copy"),
                                                       "deal-0000000000000002": pages.pt.Refused("no copy")})
    assert none["deal_report"] == "not_run" and any("deal verify" in line for line in p.logged)
    _, part = maya_page(stamps, main=True, verdicts={"deal-0000000000000001": pages.pt.Refused("no copy")})
    assert part["deal_report"] == "pass"  # the one read, verified


def test_a_main_page_for_a_seller_says_its_demo_site_and_leaves_sample_deals_without_price_or_side():
    entries = [deal(1), deal(2)]
    got = view(entries, sample_before=pages._when(AT.format(2)).timestamp(),
               sealed={d["deal"]: {"name": "Aldermoss Badge Works", "msat": 2000} for d in entries},
               listing=[live_listed(1)], v5={"site": "kestrel.test", "disputes": {"open": 0, "decided": 0}})
    assert got["holder"] == {"name": "Kestrelwick Badge Works", "site": "kestrel.test", "demo": True}
    real, sample = got["deals"][deal(2)["deal"]], got["deals"][deal(1)["deal"]]
    assert "other_side" in real and "amount" in real and "value_band" not in real
    # the viewer refuses a counterparty, an other side and a live word on a sample deal; the card's own band stands
    assert sample["sample"] is True and not {"other_side", "counterparty", "amount", "live"} & set(sample)


def test_an_empty_card_sends_a_deals_page_with_no_deal_and_no_dispute_counts_the_site_did_not_give():
    doc = card_doc([])
    got = pages.owner_card_input(doc, verified(doc), name="Maya", built_at="2026-11-29T11:00:00Z", witnessed=None,
                                 v5={"site": None, "disputes": None})
    assert got["deals"] == {} and "disputes" not in got and set(got["holder"]) == {"name"}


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
    return subprocess.run([*_bounded(130), chrome, "--headless=new", "--use-mock-keychain", "--password-store=basic",
                           f"--user-data-dir={tmp_path / 'profile'}", "--dump-dom", page.as_uri()],
                          capture_output=True, text=True, timeout=120, stdin=subprocess.DEVNULL).stdout


OWNER_CARD = Path(__file__).parent / "fixtures" / "owner-card-yours.json"  # capsule-viewer ts/v0.41.0 vectors, case card-yours
WITNESSED = {"by": "Action State's witness", "at": "2026-11-27T03:12:00Z"}
LEDGER = {**STAMP, "signer": "Ledger Notary", "recomputed_at": "2026-11-20T10:00:00Z"}


def _owner_page(monkeypatch, tmp_path, *, live_status=None, **kw):
    """The demo's own input for a real owner's card (the viewer's vector card, an 11-deal book) drawn by the vendored script in
    headless Chrome: ``(input, text)``. Deal-302 is bought for 100 sat from Acme Print; the first two deals are sample history;
    ``live_status`` makes deal-310's own row ``not_due`` in the card and gives the live report's word for it."""
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "none"))
    doc = json.loads(OWNER_CARD.read_text())
    if live_status:
        next(d for d in doc["extensions"]["x-standard-history/v0"]["deals"] if d["deal"] == "deal-310")["rows"][0]["status"] = "not_due"
    listing = [{"deal_id": "deal-bbbbbbbbbbbbbbbb", "kind": "deal", "role": "buyer",
                "opened_at": "2026-09-05T09:59:00Z", "last_record_at": "2026-09-05T10:09:00Z"}]
    got = pages.owner_card_input(
        doc, verified(doc, producer_signatures={"status": "pass"}, reader_witnesses={"status": "pass"}), name="Maya",
        built_at="2026-11-27T03:15:00Z", witnessed=WITNESSED, listing=listing,
        sample_before=pages._when("2026-09-04T00:00:00Z").timestamp(), countersigns={"deal-302": LEDGER},
        sealed={"deal-302": {"msat": 100000, "name": "Acme Print"}}, deal_reports={"deal-302": True},
        live={"deal-310": live_status} if live_status else {}, v5={"site": None, "disputes": {"open": 1, "decided": 2}}, **kw)
    return got, _drawn_text(got, tmp_path)


def test_the_viewer_draws_the_owners_signed_card_input_the_demo_sends_and_refuses_nothing(monkeypatch, tmp_path):
    """The vendored (release set) script in headless Chrome: the demo's input is read whole, and the page says the viewer's own
    words for the counts, a ruled deal, the sample deals and the deal's own price, none of them the demo's."""
    got, text = _owner_page(monkeypatch, tmp_path)
    assert "refused" not in text.lower() and "Your private copy" in text and "Download your private card" in text
    assert "10 deals: 1 met" in text and "3 ruled against you" in text and "1 ruled for you" in text
    assert "Plus 2 sample deals, listed below and not counted" in text and "2 sample deals Made by the operator earlier" in text
    assert "Ruled: your side's term not met" in text and "Ruled against you" in text
    # the owner's own page says the deal's own price, never a band (#674, #1136): "or more" is the card's band for the others
    assert re.search(r"Bought · Acme Print · [^·]+ · 100 sat", text)  # not "or more": that is the card's band
    assert "Disputes open 1 2 decided" in text and got["disputes"] == {"open": 1, "decided": 2}
    assert "Countersigned ✓ 1 of 10" in text  # deal-302's countersign slot, capsulectl's stamp: one of the card's 10 counted deals


def test_the_live_catch_up_row_is_beside_the_signed_card_and_never_looks_signed(monkeypatch, tmp_path):
    """Sherlock2 (capsule-viewer#843): a deal whose card still reads its own term as not due says what the live report says in
    its own line, "not in a signed card yet", and the card's own word stays above it."""
    got, text = _owner_page(monkeypatch, tmp_path, live_status="agreed_so_far")
    assert got["deals"]["deal-310"]["live"] == "agreed_so_far"
    assert "Since this card was signed, your records say: both say the same so far . Not in a signed card yet." in text
    assert "3 still open" in text  # the counts and headline stay on the signed card; the live row is not counted into them


def test_the_live_word_waiting_is_drawn_in_the_viewers_words(monkeypatch, tmp_path):
    _, text = _owner_page(monkeypatch, tmp_path, live_status="waiting")
    assert "Since this card was signed, your records say: waiting for the other side . Not in a signed card yet." in text


class OwnerFixture(Maya):
    """Maya with the viewer's own owner card (an 11-deal book): deal-302 is hers, bought from Aldermoss Badge Works for 100 sat."""
    SELLERS = {}

    def deals(self):
        return [{**live_listed(1, role="buyer"), "opened_at": "2026-09-05T09:59:00Z", "last_record_at": "2026-09-05T10:09:00Z"}]

    def card_bundle(self, shared):
        path = self.tmp_path / "card.json"
        path.write_text(OWNER_CARD.read_text())
        return path

    def report(self, deal_id):
        return {"report": {"rows": [{"id": pages.pt.PAID, "owed": {"amount_minor": 100000, "currency": "BTC"}}]}}


def test_card_page_hands_the_viewer_an_input_it_draws_whole_with_the_deals_own_price(monkeypatch, tmp_path):
    """card_page itself, end to end over a party's own card: the page file it writes, drawn by the vendored script in headless
    Chrome, says the card's counts, a ruled deal, the deal's exact price and the counterparty from the party's own book."""
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setattr(pages.pt, "anchor_witness", lambda out: "pass")
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    page = pages.card_page(OwnerFixture(tmp_path, {"deal-0000000000000001": {"finding": "not_countersigned"}}), "Maya",
                           rail="simulated", seller=False)
    got = json.loads(page.read_text().split('id="history-input">')[1].split("</script>")[0])
    assert got["deals"]["deal-302"]["amount"] == {"value": "100000", "assetCode": "BTC", "assetScale": 11}
    assert got["deals"]["deal-302"]["counterparty"] == "Aldermoss Badge Works" and got["machine"]["file"] == "maya-history-card.json"
    text = html.unescape(re.sub(r"\s+", " ", re.sub(r"<[^>]+>", " ", re.sub(r"<(style|script).*?</\1>", "", _drawn_dom(page, tmp_path), flags=re.S))))
    assert "refused" not in text.lower() and "12 deals" not in text and "11 deals" in text
    assert re.search(r"Bought · Aldermoss Badge Works · [^·]+ · 100 sat", text) and "Ruled against you" in text


def live_listed(n: int, role="seller", key="ab" * 32):
    """One deal as the live ``deal list --json`` prints it (evidencebook capsulectl deal_list.go): the summary says "not
    recorded" and no amount for every live x-deal-v1 deal, and the counterparty is known by key (#674 hand run of 1a63e02)."""
    return {**listed(n, "2026-11-29T10:00:00Z", "2026-11-29T10:00:09Z", role=role), "state": "open", "version": "x-deal-v1",
            "summary": {"what": "badges", "counterparty": "not recorded", "amount": None, "outcome": "open", "text": ""},
            "counterparty_key": key, "counterparty_fingerprint": key[:16]}


def _owner_member(listing, sealed=None):
    return view([deal(1)], listing=listing, sealed=sealed, v5={"site": None, "disputes": {"open": 0, "decided": 0}})["deals"][deal(1)["deal"]]


def test_an_owner_deal_names_the_sellers_name_and_price_its_own_book_carries_674():
    # Sherlock2 (#674, capsule-viewer#713 step 8): the owner's own page says who the deal was with and what it cost
    m = _owner_member([live_listed(1)], sealed={deal(1)["deal"]: {"name": "Aldermoss Badge Works", "msat": 2000}})
    assert m["counterparty"] == "Aldermoss Badge Works" and m["amount"] == {"value": "2000", "assetCode": "BTC", "assetScale": 11}
    assert not {"amount_is_floor", "value_band"} & set(m)


def test_a_live_listing_alone_gives_the_deal_number_and_no_price_the_card_keeps_its_band_never_a_guess_674():
    m = _owner_member([live_listed(1)])  # the book gave nothing: only `deal list --json`'s own members
    # #1194: the number chat says for this deal, never a key reference that matches nothing a person has seen
    assert m["counterparty"] == f"deal {live_listed(1)['deal_id'][5:13]}"
    assert "amount" not in m and "money" not in m  # no amount member: the viewer draws the card's band, "or more", claiming no more than the card
    assert "counterparty" not in _owner_member([])  # the entry joins to no listed deal


def test_the_sealed_price_must_be_a_non_negative_whole_number_674():
    for bad in ({"msat": -1}, {"msat": "2000"}, {}):
        assert "amount" not in _owner_member([live_listed(1)], sealed={deal(1)["deal"]: bad})


def test_the_owners_page_says_the_deals_own_price_whatever_the_viewer_1136():
    """evidencebook-skills#1136: a page with no v5 members is still the owner's own, so the price is exact."""
    got = view([deal(1)], listing=[live_listed(1)], sealed={deal(1)["deal"]: {"name": "Aldermoss Badge Works", "msat": 2000}})
    assert got["deals"][deal(1)["deal"]]["amount"] == {"value": "2000", "assetCode": "BTC", "assetScale": 11}


def test_a_sample_deal_never_carries_the_other_side_the_counterparty_or_the_deals_price_even_when_its_book_has_them_674():
    # the viewer refuses `counterparty` and `other_side` on a sample deal; a sample deal keeps the card's own band text
    m = view([deal(1, at=AT.format(10))],
             listing=[{**live_listed(1), "opened_at": AT.format(10), "last_record_at": AT.format(10)}],
             sealed={deal(1)["deal"]: {"name": "Aldermoss Badge Works", "msat": 2000}},
             sample_before=pages._when(AT.format(30)).timestamp(),
             live={deal(1)["deal"]: "agreed_so_far"})["deals"][deal(1)["deal"]]
    assert m["sample"] is True and not {"counterparty", "other_side", "amount", "live"} & set(m)


def test_the_owners_page_says_a_dollar_deals_own_price_not_the_card_floor():
    sealed = {deal(1)["deal"]: {"amount": {"value": "1500", "assetCode": "USD", "assetScale": 2}}}
    m = view([deal(1)], listing=[live_listed(1)], sealed=sealed)["deals"][deal(1)["deal"]]
    assert m["amount"] == {"value": "1500", "assetCode": "USD", "assetScale": 2}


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


def test_a_deal_whose_card_entry_has_no_amount_takes_the_exact_price_or_sends_none():
    # Scenario B hand run (evidencebook#1629): a /6 card's sample deals carry no amount; the page is still built, and a deal
    # made in the run says its own price (15.00 USD)
    bare = {k: v for k, v in deal(1, role="bought").items() if k != "amount"}
    sealed = {bare["deal"]: {"amount": {"value": "1500", "assetCode": "USD", "assetScale": 2}}}
    m = view([bare], listing=[live_listed(1, role="buyer")], sealed=sealed)["deals"][bare["deal"]]
    assert m["amount"] == {"value": "1500", "assetCode": "USD", "assetScale": 2}
    m = view([bare], listing=[live_listed(1, role="buyer")])["deals"][bare["deal"]]
    assert "amount" not in m


def test_a_zero_amount_is_no_price_so_a_free_sample_deal_sends_no_amount():
    # Scenario B hand run: Becket's seven backfilled sample purchases (price 0) read "0.00 USD"
    bare = {k: v for k, v in deal(1, role="bought").items() if k != "amount"}
    for zero in ({"msat": 0}, {"amount": None}):
        m = view([bare], listing=[live_listed(1, role="buyer")], sealed={bare["deal"]: zero})["deals"][bare["deal"]]
        assert "amount" not in m



class Book:
    """A party's own book as capsulectl reads it: the report's payment row, a copy and its verdict."""
    def __init__(self, tmp_path, *, owed=None, seller=("Aldermoss Badge Works", "alder.test"), verdict="VALID", refuse=False):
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
    assert got == {key: {"msat": 2000, "name": "Aldermoss Badge Works"}}  # the name alone, not "(alder.test)"
    # a seller's book holds no buyer name: its row has the price and the key reference only
    seller = pages._sealed_details(book, [deal(1, role="provided")], [live_listed(1, role="seller")], None)
    assert seller == {key: {"msat": 2000}}


def test_the_sealed_details_leave_out_what_cannot_be_read_and_log_it_674(tmp_path):
    key = deal(1)["deal"]
    args = ([deal(1, role="bought")], [live_listed(1, role="buyer")], None)
    assert pages._sealed_details(Book(tmp_path, refuse=True), *args) == {key: {"name": "Aldermoss Badge Works"}}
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
    SELLERS = {1: ("Aldermoss Badge Works", 2000), 2: ("Birch Press", 3000)}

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
    members = json.loads(page.split('id="history-input">')[1].split("</script>")[0])["deals"].values()
    # each deal keeps the details of its own book, told apart by its own log's first and last record times
    assert {r["opened_at"]: (r["amount"]["value"], r["counterparty"], r["last_at"]) for r in members} == {
        "2026-11-29T10:00:00Z": ("2000", "Aldermoss Badge Works", "2026-11-29T10:09:00Z"),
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


def _live_word(card_status, report, role="bought", refuse=False):
    """The viewer's ``live`` member for a deal whose card reads its own row ``card_status``, drawn the way card_page draws it
    (None when no word is sent), and the party whose report was read."""
    d = deal(1, role=role, rows=[{"owed_by": "counterparty", "status": card_status}, {"owed_by": "holder", "status": card_status}])
    joined = {d["deal"]: live_listed(1, role={"bought": "buyer", "provided": "seller"}[role])}
    book = Live(report, refuse=refuse)
    live = pages._live_own_rows(book, [d], None, joined)
    member = view([d], joined=joined, live=live)["deals"][d["deal"]]
    return member.get("live"), book


@pytest.mark.parametrize("role, own_id", [("bought", pages.pt.PAID), ("provided", pages.pt.DELIVERED)])
def test_the_live_word_is_the_live_reports_own_row_only_where_the_card_still_reads_not_due_767(role, own_id):
    # the stamp has not reached the statements (card not_due): the live report's word goes in the viewer's `live` member
    report = _report_rows(own_id, "agreed_so_far")
    assert _live_word("not_due", report, role)[0] == "agreed_so_far"
    # the stamp has (card agreed_so_far): the card says it itself and no live word is sent
    assert _live_word("agreed_so_far", report, role)[0] is None


def test_the_live_report_waiting_is_taken_too_767():
    assert _live_word("not_due", _report_rows(pages.pt.PAID, "waiting"))[0] == "waiting"


def test_a_report_that_also_says_not_due_sends_no_live_word_767():
    assert _live_word("not_due", _report_rows(pages.pt.PAID, "not_due", other="not_due", value=None))[0] is None


@pytest.mark.parametrize("other", ["ruled", "in_dispute", "in_disagreement"])
def test_a_ruling_or_dispute_in_the_report_is_never_sent_as_a_live_word_767(other):
    # a stale card must not get "agreed so far" beside it for a deal whose report holds a ruling or a dispute
    assert _live_word("not_due", _report_rows(pages.pt.PAID, "agreed_so_far", other=other))[0] is None
    assert _live_word("not_due", _report_rows(pages.pt.PAID, "ruled", value="not_met"))[0] is None


def test_only_a_not_due_row_reads_the_report_and_an_unreadable_report_sends_nothing_767():
    # a card row that already says something is never added to, and the report is not even read for it
    word, book = _live_word("agreed", _report_rows(pages.pt.PAID, "waiting"))
    assert word is None and book.logged == []
    word, book = _live_word("not_due", [], refuse=True)
    assert word is None and "no report" in book.logged[0]


def test_a_sample_deal_and_the_other_partys_row_are_left_alone_767():
    d = deal(1, role="bought", at="2026-11-29T10:00:01Z", rows=[{"owed_by": "counterparty", "status": "not_due"},
                                                                {"owed_by": "holder", "status": "not_due"}])
    joined = {d["deal"]: live_listed(1, role="buyer")}
    sampled = pages._live_own_rows(Live(_report_rows(pages.pt.PAID, "agreed_so_far")), [d], 1e12, joined)
    assert sampled == {}  # a sample deal is history from before this run: the viewer refuses a live word there
    # a card whose own row reads something else gets no word, and the other party's row is never the one read
    other = {**d, "rows": [{"owed_by": "counterparty", "status": "not_due"}, {"owed_by": "holder", "status": "agreed"}]}
    assert pages._live_own_rows(Live(_report_rows(pages.pt.PAID, "agreed_so_far")), [other], None, joined) == {}


@pytest.mark.parametrize("odd", [[{"id": pages.pt.PAID, "status": []}], [{"id": pages.pt.PAID, "status": {"a": 1}}],
                                 [{"id": pages.pt.PAID, "status": "waiting", "value": ["met"]}], ["not a row"], None])
def test_a_report_of_another_shape_sends_no_unreadable_word_and_never_fails_the_page_767(odd):
    word, book = _live_word("not_due", odd)
    assert word in (None, "waiting")


def test_the_released_script_counts_a_received_cards_totals_and_labels_its_sample_deals(
        monkeypatch, tmp_path):
    """The vendored script drawing the demo's own page model of a real card from a hand run, as Maya received it after the
    ruling: 10 sample deals and 1 real deal, disputed and ruled against. The page counts the card's own totals and labels
    the samples (Sherlock's ruling on evidencebook#2422): with the split it says how many they are, on an older card only
    that there may be some, and without the count nothing of samples."""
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
    assert "10 of 11 counted deals met their terms , 1 didn't go as agreed" in held, held
    assert "10 of these 11 deals are sample data. The signed file does not mark which." in held, held
    assert "10 of 11 counted deals" in drawn["older"] and "may include sample data" in drawn["older"], drawn["older"]
    assert "10 of 11 counted deals" in drawn["without"] and "sample data" not in drawn["without"].lower()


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
    dom = subprocess.run([*_bounded(130), chrome, "--headless=new", "--use-mock-keychain", "--password-store=basic",
                          f"--user-data-dir={tmp_path / 'profile'}", "--dump-dom", page.as_uri()],
                         capture_output=True, text=True, timeout=120, stdin=subprocess.DEVNULL).stdout
    assert re.search(r'data-margin="0px"', dom), dom[:300]


SEPARATE = (" These are separate tallies in the signed file: one deal can carry several disputes, and this page does not "
            "match disputes to deals.")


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
        # the page adds how to read its two tallies, a sentence about the page itself; the counts are the same
        said = f"{drawn.removesuffix(SEPARATE)} {wording.DISPUTES_TAKEN_IN_ONLY}"  # the chat adds #3792's sentence
        assert drawn.endswith(SEPARATE) and chat.endswith(" " + said), (drawn, chat)
    if tag == "several":
        assert drawn == ("Disputes received from other parties, across all counted deals: 1,239 (1,000 ruled against Kestrelwick "
                         "Badge Works, 200 still open, 30 ruled for Kestrelwick Badge Works, 4 split, 5 withdrawn)." + SEPARATE)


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
    page = pages.history_page({"rows": []}, "t")
    assert pages.html.escape(pages.viewer_label()) in page
    # drawn, the line moves to the end of the view so it takes the view's column; undrawn, it stays on the page (#2786)
    assert '<p id="ard-code"' in page and "getElementById('ard-code');if(r&&r.classList.contains('cv-history'))" in page and "r.append(c)" in page


def test_the_viewer_label_does_not_fail_a_page_when_the_origin_is_unrecorded(tmp_path, monkeypatch):
    monkeypatch.setattr(pages, "main_viewer_dir", lambda: None)
    monkeypatch.setattr(pages, "set_viewer_dir", lambda: tmp_path / "nothing")
    assert pages.viewer_label().endswith("unrecorded origin, sha256 unknown")


# evidencebook#2597: the page's card leaves no deal out without saying so.
class LeftOut:
    """A party whose card verb answers with each of ``cards`` in turn: (anchor time, deals, verb output members)."""
    name = "alder"

    def __init__(self, tmp_path, cards, witness=True):
        self.tmp_path, self.cards, self.witness = tmp_path, list(cards), witness
        self.dir = tmp_path / "alder"
        self.made, self.stamps, self.docs = 0, 0, []

    def tmp(self, name):
        return str(self.tmp_path / f"{self.made}-{name}")

    def run(self, *args):
        assert args[:2] == ("standard-history", "card")
        at, deals, out = self.cards[min(self.made, len(self.cards) - 1)]
        doc = card_doc(deals)
        doc["extensions"]["x-standard-history/v0"]["as_of"]["anchor_time"] = at
        Path(args[args.index("--out") + 1]).write_text(json.dumps(doc))
        self.made += 1
        self.docs.append(doc)
        return out

    def wait_checkpoint(self, seconds=0, say=None, witness=True, until=None):
        self.stamps += 1
        if self.stamps > 1 and not self.witness:
            raise pt.Refused("no stamp")

    def deals(self):
        return []

    def verify(self, bundle, report_on_fail=False):
        return verified(json.loads(Path(bundle).read_text()), witnesses={"status": "withheld"},
                        reader_witnesses={"status": "not_run"})

    def log(self, line):
        pass

    def countersigned(self, deal_id):  # no report of a deal here: its row says nothing of it
        raise pt.Refused("none")

    report = bundle = countersigned


def left_out_page(monkeypatch, tmp_path, party, *, takes_incomplete=True):
    seen, slept = {}, []
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setattr(pages, "viewer_script", lambda: "input.incomplete" if takes_incomplete else "older")
    monkeypatch.setattr(pages, "history_page", lambda view, title, lag=None: seen.update(view=view, lag=lag) or "page")
    monkeypatch.setattr(pages.time, "sleep", slept.append)
    monkeypatch.setattr(pages.time, "time", lambda: pages._when("2026-11-29T10:05:30Z").timestamp())
    pages.card_page(party, "Aldermoss", rail="simulated", seller=False)
    return seen, slept


ONE, LATE = deal(1, at="2026-11-29T10:04:00Z"), deal(2, at="2026-11-29T10:05:03Z")


def test_a_deal_agreed_after_the_cards_minute_is_counted_by_a_card_cut_after_the_minute(monkeypatch, tmp_path):
    p = LeftOut(tmp_path, [("2026-11-29T10:05:00Z", [ONE, LATE], {}), ("2026-11-29T10:06:00Z", [ONE, LATE], {})])
    seen, slept = left_out_page(monkeypatch, tmp_path, p)
    assert (p.made, p.stamps, slept) == (2, 2, [30.0])  # until 10:06:00
    assert seen["lag"] is None and "incomplete" not in seen["view"]
    assert seen["view"]["machine"]["text"] == pages._canonical(p.docs[1])


def test_a_deal_agreed_at_the_cards_time_is_counted_with_no_wait(monkeypatch, tmp_path):
    p = LeftOut(tmp_path, [("2026-11-29T10:05:00Z", [ONE, deal(2, at="2026-11-29T10:05:00Z")], {})])
    seen, slept = left_out_page(monkeypatch, tmp_path, p)
    assert (p.made, p.stamps, slept, seen["lag"]) == (1, 1, [], None)


@pytest.mark.parametrize("witness", [True, False])
def test_a_deal_still_newer_than_the_card_is_said(monkeypatch, tmp_path, witness):
    p = LeftOut(tmp_path, [("2026-11-29T10:05:00Z", [ONE, LATE], {})], witness=witness)
    seen, _ = left_out_page(monkeypatch, tmp_path, p)
    assert p.made == (2 if witness else 1)
    assert seen["lag"] == ("This card doesn't count 1 of your deals yet. It was agreed after the card was made. "
                           "Open your History card again in a few minutes.")
    assert seen["view"]["incomplete"] is True
    # the page says its checks cover the records as of this time: the card's, never the later time the page was drawn
    assert seen["view"]["built_at"] == "2026-11-29T10:05:00Z"


@pytest.mark.parametrize("out, line", [
    ({"deals_not_stated": ["deal-a"]}, "This card is missing 1 of your deals. It was changing when the card was made."),
    ({"deals_not_stated": ["a", "b"]}, "This card is missing 2 of your deals. They were changing when the card was made."),
    ({"deals_maybe_stale": ["a"]}, "1 deal on this card may be out of date. It was changing when the card was made."),
    ({"deals_maybe_stale": ["a", "b"]}, "2 deals on this card may be out of date. They were changing when the card was made."),
])
def test_the_page_says_the_deals_its_card_does_not_state(monkeypatch, tmp_path, out, line):
    seen, _ = left_out_page(monkeypatch, tmp_path, LeftOut(tmp_path, [("2026-11-29T10:05:00Z", [ONE], out)]))
    assert seen["lag"] == f"{line} Open your History card again in a few minutes."
    assert seen["view"]["incomplete"] is True


def test_a_viewer_that_does_not_take_the_member_gets_the_line_only(monkeypatch, tmp_path):
    p = LeftOut(tmp_path, [("2026-11-29T10:05:00Z", [ONE], {"deals_not_stated": ["a"]})])
    seen, _ = left_out_page(monkeypatch, tmp_path, p, takes_incomplete=False)
    assert seen["lag"].startswith("This card is missing 1 of your deals.") and "incomplete" not in seen["view"]


def test_a_newer_deal_is_not_also_said_stale_and_a_late_ruling_shares_the_one_open_again(monkeypatch, tmp_path):
    p = LeftOut(tmp_path, [("2026-11-29T10:05:00Z", [ONE, LATE], {"deals_maybe_stale": ["deal-late"]})], witness=False)
    monkeypatch.setattr(pages, "_joined", lambda entries, listing, records_of=None: {LATE["deal"]: {
        "deal_id": "deal-late", "opened_at": LATE["agreed_at"], "last_record_at": LATE["agreed_at"]}})
    monkeypatch.setattr(pages, "_rulings_here", lambda p: {"deal-x": ""})
    seen, _ = left_out_page(monkeypatch, tmp_path, p)
    assert seen["lag"] == ("This card doesn't count 1 of your deals yet. It was agreed after the card was made. "
                           "A ruling has arrived but is not on this card yet. "
                           "Open your History card again in a few minutes.")


# evidencebook#2904: a ruling entered in the minute the card's time was cut to is counted on the first opening. The card
# is asked for at 10:05:30; its first checkpoint is cut to 10:05:00.
@pytest.mark.parametrize("entered, made, slept", [
    ("2026-11-29T10:05:03Z", 2, [30.0]),  # after the card's time: one checkpoint after that minute counts it
    ("2026-11-29T10:04:58Z", 1, []),  # the minute before: the first card has it, no wait
])
def test_a_ruling_entered_after_the_cards_time_is_counted_by_a_card_cut_after_the_minute(monkeypatch, tmp_path, entered,
                                                                                         made, slept):
    p = LeftOut(tmp_path, [("2026-11-29T10:05:00Z", [ONE], {}), ("2026-11-29T10:06:00Z", [ONE], {})])
    monkeypatch.setattr(pages, "_rulings_here", lambda p: {"deal-x": entered})
    seen, waits = left_out_page(monkeypatch, tmp_path, p)
    assert (p.made, p.stamps, waits) == (made, made, slept)
    assert seen["lag"] is None
    assert seen["view"]["machine"]["text"] == pages._canonical(p.docs[-1])


# -- #2539: a backfilled buyer's own page says which of its counted purchases are sample history ---------------

BOUNDARY = "2026-11-29T10:00:00Z"
OLD = [deal(n, role="bought", at=f"2026-11-29T09:{n:02d}:00Z") for n in range(1, 8)]
NEW = [deal(n, role="bought", at=f"2026-11-29T10:0{n - 7}:00Z") for n in (8, 9)]
#: agreed after the card's own time (10:05)
LATER = deal(10, role="bought", at="2026-11-29T10:05:30Z")


def backfilled(monkeypatch, tmp_path, entries, bought):
    """The line for Becket's card listing ``entries`` and counting ``bought`` purchases."""
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    (tmp_path / pages.HELD_FROM).write_text(str(pages._when(BOUNDARY).timestamp()))
    doc = card_doc(entries)
    doc["disclosures"]["c1"]["agent_input"]["roles"] = {"bought": bought, "provided": 0}
    return pages._backfill_line(SimpleNamespace(name="becket", log=lambda line: None), doc)


@pytest.mark.parametrize("entries, bought, want", [
    (OLD + NEW, 9, "7 of these 9 deals as buyer are"),
    (OLD, 7, "7 of these 7 deals as buyer are"),
    (OLD + NEW, 3, "1 of these 3 deals as buyer is"),  # six samples aged out of the window, still listed
    (OLD + NEW + [LATER], 9, "7 of these 9 deals as buyer are"),  # a purchase newer than the card is not counted
    (OLD + NEW, 2, None),  # every sample aged out
    (OLD + NEW, 1, None),  # and one of the new purchases too: never below none
    (NEW, 2, None),
], ids=["live ones too", "samples only", "some aged out", "newer purchase", "all aged out", "below none", "no samples"])
def test_a_backfilled_buyers_page_says_how_many_purchases_are_sample_history(monkeypatch, tmp_path, entries, bought, want):
    got = backfilled(monkeypatch, tmp_path, entries, bought)
    assert got == (want and f"{want} sample history, backfilled by the demo operator.")


def test_a_card_that_states_no_purchase_count_gets_no_sample_line(monkeypatch, tmp_path):
    assert backfilled(monkeypatch, tmp_path, OLD, None) is None


@pytest.mark.parametrize("entries, incomplete", [([ONE], False), ([ONE, LATE], True)], ids=["whole card", "a deal left out"])
def test_the_sample_line_stands_with_the_other_lines_and_marks_nothing_left_out(monkeypatch, tmp_path, entries, incomplete):
    p = LeftOut(tmp_path, [("2026-11-29T10:05:00Z", entries, {})])
    monkeypatch.setattr(pages, "BACKFILL", {"alder": 7})
    monkeypatch.setattr(pages, "_backfill_line", lambda party, doc: "SAMPLE.")
    seen, _ = left_out_page(monkeypatch, tmp_path, p)
    assert seen["lag"].startswith("SAMPLE.") and ("incomplete" in seen["view"]) is incomplete
    assert (seen["lag"] == "SAMPLE.") is not incomplete


#: A card's window and times: the samples were made as the history began, on 2026-11-29.
WINDOW = {"window": {"months": 3}, "since": "2026-11"}
TIMES = {"first_checkpoint_time": "2026-11-29T09:00:00Z", "anchor_time": "2026-11-29T10:05:00Z"}
PASSED = {**TIMES, "anchor_time": "2027-06-01T10:05:00Z"}
UNSURE = {"anchor_time": TIMES["anchor_time"]}


def backfilled_bundle(as_of, window=WINDOW):
    """A shared card bundle whose seven held deals are all real purchases as far as its file shows."""
    return {"records": [{"capsule_id": "c1", "key_id": "k"}],
            "disclosures": {"c1": {"agent_input": {**window, "outcomes": {"of": 7, "held": 7}}}},
            "extensions": {"x-standard-history/v0": {"as_of": as_of}}}


@pytest.mark.parametrize("holder, given, as_of, sample, split", [
    ("becket", None, TIMES, 7, True), ("becket", None, PASSED, None, False), ("becket", None, UNSURE, 7, False),
    ("maya", None, TIMES, None, False), ("alder", 7, TIMES, 7, True)],
    ids=["in the window", "aged out", "cannot tell", "no samples", "a seller's count as given"])
def test_a_received_card_from_a_backfilled_book_is_drawn_with_its_sample_count(monkeypatch, tmp_path, holder, given, as_of,
                                                                               sample, split):
    """#3292: the shared copy of a backfilled buyer's card gives the viewer the sample count, so it is labelled. Real
    purchases are split off as samples only when the drawn file shows the samples are still in its window."""
    seen = {}
    doc = backfilled_bundle(as_of)
    file = tmp_path / "card.json"
    file.write_text(json.dumps(doc))
    monkeypatch.setattr(pages, "BACKFILL", {"becket": 7})
    monkeypatch.setattr(pages, "_sample_boundary", lambda name: 100.0)
    monkeypatch.setattr(pages, "history_page", lambda view, title, lag=None: seen.update(view=view) or "page")
    monkeypatch.setattr(pages, "write", lambda name, kind, page: tmp_path / "page.html")
    reader = SimpleNamespace(name="tallbrook",
                             verify=lambda f, report_on_fail: verified(doc, producer_signatures={"status": "pass"}))
    pages.received_card_page(reader, SimpleNamespace(file=file, signer="k"), holder, [], given)
    assert seen["view"].get("sample") == sample
    assert ("sample_outcomes" in seen["view"]) is split


def test_a_backfilled_card_keeps_its_label_with_no_sample_boundary_on_file(monkeypatch, tmp_path):
    """#3292: no first checkpoint time and no readable sample boundary: still labelled, never split."""
    seen = {}
    doc = backfilled_bundle(UNSURE)
    file = tmp_path / "card.json"
    file.write_text(json.dumps(doc))
    monkeypatch.setattr(pages, "BACKFILL", {"becket": 7})
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setattr(pages, "history_page", lambda view, title, lag=None: seen.update(view=view) or "page")
    monkeypatch.setattr(pages, "write", lambda name, kind, page: tmp_path / "page.html")
    reader = SimpleNamespace(name="tallbrook",
                             verify=lambda f, report_on_fail: verified(doc, producer_signatures={"status": "pass"}))
    pages.received_card_page(reader, SimpleNamespace(file=file, signer="k"), "becket", [])
    assert seen["view"].get("sample") == 7 and "sample_outcomes" not in seen["view"]
