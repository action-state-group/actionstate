# SPDX-License-Identifier: Apache-2.0
"""The whole story, end to end, with the real binaries: capsulectl-deal (``CAPSULECTL_DEAL``), capsule-engine
(``CAPSULE_ENGINE``), and the capsulectl-actionstate launcher a spending limit runs through (``CAPSULECTL_ACTIONSTATE``); capsulectl-deal also rules as the adjudicator's own profile) and a witness every agreement names:
the one ``ARD_E2E_WITNESS_URL`` and ``ARD_E2E_WITNESS_KEY`` name (scripts/skills-check.sh and CI's local leg start one;
:func:`_local_witness`), or Action State's hosted one only with ``ARD_E2E_WITNESS=hosted`` (CI's hosted leg); with
neither it refuses (:mod:`_e2ewitness`, evidencebook-skills#453). It seeds a home (about a minute), then runs
deal 1 (Maya buys from Kestrel, Kestrel's own delivery record says 150 of 200, Maya disputes, the adjudicator rules
against Kestrel, both enter the ruling) and deal 2 (Kestrel's card counts the lost dispute; Maya's own ruling makes it
NO; a buyer who holds no ruling sees LIMIT from the card alone; Alder is GO and paid).

With the hosted witness it needs the network. It runs only with ``ARD_E2E=1`` (CI's ard-demo job sets it). The approval dialogs are answered in
the test, as ``demo.py run --auto`` does: never on a real rail."""
from __future__ import annotations

import contextlib
import json
import os
import re
import sys
import threading
import time
from pathlib import Path

import pytest
import _e2ewitness
import _ports
from _stampwait import stamp_wait, try_tick

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))  # examples/, for deal_page
from deal_page import render_options  # noqa: E402

pytestmark = pytest.mark.skipif(os.environ.get("ARD_E2E") != "1" or not all(
    os.environ.get(v) for v in ("CAPSULECTL_DEAL", "CAPSULE_ENGINE", "CAPSULECTL_ACTIONSTATE", "ARD_EVIDENCEBOOK")),
    reason="ARD_E2E=1 with CAPSULECTL_DEAL, CAPSULE_ENGINE, CAPSULECTL_ACTIONSTATE and ARD_EVIDENCEBOOK set")


def _local_witness(mp: pytest.MonkeyPatch) -> None:
    """Name the witness ``ARD_E2E_WITNESS_URL`` and ``ARD_E2E_WITNESS_KEY`` give, instead of the hosted one: scripts/skills-check.sh
    starts one on this machine (capsule-anchor's ci/local-witness, evidencebook-skills#371), so parallel local checks
    neither wait on nor load Action State's service. The demo's own code then names it the way ``ARD_WITNESS=local`` does
    (evidencebook-skills#382): every profile after ``deal init`` (:meth:`party.Party.create`), and the buyer's pack trusts
    its key (:func:`pack.starting`). CI's local leg starts one the same way (tests.yml, #378); a person's run, and CI's
    hosted leg (nightly and by hand, ``ARD_E2E_WITNESS=hosted``), keep the hosted witness. Its name on the screens
    stays the hosted one's, which the page checks below read."""
    import party as pt

    try:
        local = _e2ewitness.choose(os.environ)
    except _e2ewitness.Refused as exc:
        raise pytest.UsageError(str(exc)) from None
    if local is None:  # ARD_E2E_WITNESS=hosted: CI's hosted leg only
        return
    url, key = local
    mp.setattr(pt, "WITNESS_URL", url)
    mp.setattr(pt, "WITNESS_KEY", key)



def _payloads(bundle) -> list[dict]:
    """The record payloads an Evidence Bundle carries (``extensions["evidencebook/payloads"]``, base64 of each JSON)."""
    import base64
    got = json.loads(Path(bundle).read_text())["extensions"]["evidencebook/payloads"]
    return [json.loads(base64.urlsafe_b64decode(v + "=" * (-len(v) % 4))) for v in got.values()]

@pytest.fixture(scope="module")
def world(tmp_path_factory):
    os.environ.setdefault("ARD_STAGE_PORT", str(_ports.free_base()))  # never a fixed port (evidencebook#2533)
    import adjudicator as adj
    import finder
    import flow
    import pack as packs
    import party as pt
    import seed
    import stage
    from cast import SELLERS

    import ard
    # stage reads its ports when first imported: a test run earlier in this process may have imported it on the demo's
    # own 47481 (#1920), so this run fails rather than serve beside a person's demo
    assert stage.HTTP_PORT != ard.DEFAULT_STAGE_PORT, "stage was imported on the demo's own port: set ARD_STAGE_PORT"

    with pytest.MonkeyPatch.context() as mp:  # undone however the fixture ends, a failed set-up too
        mp.setenv("ARD_WITNESS", "public")
        mp.setenv("ARD_TRANSPORT", "mcp")  # the demo's own transport: the sellers' MCP endpoints carry the deal files
        _local_witness(mp)
        home = tmp_path_factory.mktemp("ard-e2e")
        # The pages a deal writes (pages.path, the receipt page) go to this home, not to ARD_HOME's (#324).
        mp.setenv("ARD_HOME", str(home))
        seed.seed(home, say=lambda *_: None)
        st = stage.Stage(home)
        agents = {n: flow.SellerAgent(home, n) for n in SELLERS}
        maya = pt.Party(home, "maya")
        seen = finder.find(home, maya)  # no DNS-AID lookup in a test (ARD_DNSAID=off): the registry path
        seen.use()
        entries = seen.entries
        w = {"home": home, "stage": st, "agents": agents, "maya": maya, "adj": adj.Adjudicator(home),
             "pack": packs.starting(), "entries": entries,
             "keys": {e["id"]: e["commitment"]["key_id"] for e in entries}}
        yield w
        for a in agents.values():
            a.stop()
        st.close()


#: How long a test waits for a seller's published card to carry its witness's receipt: longer than an on-demand publish
#: waits (flow.CARD_STAMP_WAIT_S); the seller's loop publishes the stamped card once the witness has taken it (#350).
CARD_STAMPED_WAIT_S = 120


def _wait_stamped(w, seller: str) -> None:
    import flow

    card = flow.stage_dir(w["home"]) / "cards" / f"{seller}.json"
    stamp_wait(lambda: card.is_file() and flow.stamped(card), f"{seller}'s published card carrying its receipt",
               CARD_STAMPED_WAIT_S)


def _assess(w, buyer_party):
    import buyer

    out = {}
    for e in w["entries"]:
        _wait_stamped(w, e["id"])
        ev = buyer.gather(w["home"], buyer_party, e)
        # #350: a real verify of each seeded shared card checks its witness's receipt for the card's anchor
        # (reader_witnesses, evidencebook#957), so Maya is told it is time-stamped
        assert ev.read is not None and ev.read.witness_status == "pass", (e["id"], ev.checks)
        out[e["id"]] = (ev, buyer.assess(buyer_party, ev, w["keys"][e["id"]], e["offer"]["price_msat"], w["pack"]))
    return out


class _Ahead:
    """``time`` as one module sees it, its ``monotonic`` moved ``by`` seconds ahead."""

    def __init__(self, by: list):
        self.by = by

    def __getattr__(self, name):
        return getattr(time, name)

    def monotonic(self) -> float:
        return time.monotonic() + self.by[0]


def _buy(w, key, a, who=None, answer_after: float = 0, picked: str = ""):
    """Ask, open the deal and pay (buyer.open_and_pay). ``answer_after`` is how long the person takes to answer the
    payment dialog: the clock of the buyer's waits (``buyer``, ``link``) moves that far ahead, so a wait begun before the
    answer is over; nothing is sent to the seller before the yes."""
    import buyer
    import link
    import pay
    import wire

    who = who or w["maya"]
    rail = pay.FakeRail()
    ahead, sent = [0.0], []  # sent: (kind, whether the person had said yes) of each file sent to the seller
    answered = False

    def spy(real):
        def send(home, me, seller, deal_id, kind, *rest):
            sent.append((kind, answered))
            return real(home, me, seller, deal_id, kind, *rest)
        return send

    real_batch = link.send_batch

    def send_batch(home, me, seller, deal_id, files):
        sent.extend((kind, answered) for kind, _ in files)
        return real_batch(home, me, seller, deal_id, files)

    def ask(summary) -> bool:
        w["last_question"] = summary  # the dialog as shown, capsulectl's card included (buyer.question)
        before = wire.pending(w["home"], key, "offer")
        nonlocal answered
        ahead[0] += answer_after
        assert wire.pending(w["home"], key, "offer") == before  # the seller hears nothing before the yes
        answered = True
        return True
    # recorded outlives the patched clock: the report thread may call after it
    with pytest.MonkeyPatch.context() as recorded:
        with pytest.MonkeyPatch.context() as mp:
            for mod in (buyer, link):
                mp.setattr(mod, "time", _Ahead(ahead))
            for name in ("send", "send_json"):
                mp.setattr(link, name, spy(getattr(link, name)))
            mp.setattr(link, "send_batch", send_batch)
            checks, reports = _record_reports(who, recorded)
            deal, _ = buyer.open_and_pay(w["home"], who, key, w["keys"][key], a, w["adj"].named(), rail, "Pay (test)", ask,
                                         lambda *_: None, simulated=True, picked=picked)
            assert ("offer", True) in sent and all(yes for _, yes in sent), sent
        # delivery is taken while the report runs, as in the chat (it waits on capsulectl's store lock if it must)
        shipped = buyer.shipped(buyer.await_delivery(w["home"], who, deal))
        _join_reports()
    # evidencebook-skills#971: the check is reported once, paused or not. The rules run only under a confirmed limit
    # (limits.pin): without one capsulectl says there is no Result
    want = "sealed" if (checks[0].get("rules") or {}).get("status") == "evaluated" else "no_result"
    assert [(r["status"], r["check_id"]) for r in reports] == [(want, checks[0]["check_id"])], reports
    return deal, shipped


def _record_reports(party, mp) -> tuple[list, list]:
    """Every answer ``deal check`` and ``deal rules-result`` give ``party`` while ``mp`` holds."""
    checks, reports, real = [], [], party.ctl.run

    def run(*args, **kw):
        out = real(*args, **kw)
        {"check": checks, "rules-result": reports}.get(args[0], []).append(out)
        return out
    mp.setattr(party.ctl, "run", run)
    return checks, reports


def _join_reports() -> None:
    for t in threading.enumerate():
        if t.name == "ard-rules-result":
            t.join(timeout=60)
            assert not t.is_alive()


def _rules_results(reports: list, *verdicts: str) -> None:
    """The buyer's own ``deal/<id>/rules`` book holds one Result per check, with ``r05-spending-limits`` as given."""
    _join_reports()
    assert [r["status"] for r in reports] == ["sealed"] * len(verdicts), reports
    assert all(r["log_id"].endswith("/rules") for r in reports)
    got = [c["verdict"] for r in reports for c in r["result"]["claims"] if c["requirement_ref"] == "r05-spending-limits"]
    assert got == list(verdicts), got


def _report_and_a_verb_wait_for_the_store(maya, deal, check_id: str) -> None:
    """The report runs beside the next verb (a delivery's ``deal receive``): both wait for capsulectl's store lock, held
    here, and both succeed once it is let go."""
    import fcntl

    import buyer

    lock, = maya.dir.rglob("*.deal.lock")
    done: list = []
    with open(lock) as held, pytest.MonkeyPatch.context() as mp:
        _, reports = _record_reports(maya, mp)
        fcntl.flock(held, fcntl.LOCK_EX)
        buyer.report_rules(maya, deal, {"check_id": check_id})
        verb = threading.Thread(target=lambda: done.append(maya.ctl.run("list", "--json")))
        verb.start()
        time.sleep(2)
        assert not done and not reports, "neither verb may pass the held lock"
        fcntl.flock(held, fcntl.LOCK_UN)
        verb.join(timeout=60)
        _join_reports()
        assert done and [r["status"] for r in reports] == ["already_sealed"], (done, reports)


def _chrome() -> str:
    """Google Chrome or Chromium: CHROME, else the usual places. None fails the test as NOT RUN, never a pass."""
    import shutil
    for c in (os.environ.get("CHROME", ""), "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
              "google-chrome", "google-chrome-stable", "chromium", "chromium-browser"):
        if c and (shutil.which(c) or os.access(c, os.X_OK)):
            return c
    pytest.fail("NOT RUN: no Chrome to draw the receipt page (set CHROME)")


def _drawn(page) -> str:
    """The page's DOM after its script has drawn it, as a person's browser shows it: headless Chrome with a throwaway
    profile and no keychain (judge/tests/fresh_env_deals.sh does the same). Chrome can exit non-zero from its own teardown
    after writing the DOM, so the DOM is the result, not the exit status."""
    import subprocess
    import tempfile
    with tempfile.TemporaryDirectory() as profile:
        run = subprocess.run([_chrome(), "--headless=new", "--use-mock-keychain", "--password-store=basic",
                              f"--user-data-dir={profile}", "--disable-gpu", "--window-size=1280,2400",
                              "--virtual-time-budget=60000", "--dump-dom", f"file://{page}"],
                             capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=180)
    assert run.stdout.strip(), f"Chrome drew nothing for {page}: {run.stderr[-2000:]}"
    return run.stdout


def _text(drawn: str) -> str:
    """The words a drawn page shows: no script, style or markup."""
    import html
    return " ".join(html.unescape(re.sub(r"<[^>]*>", " ", re.sub(r"(?s)<(script|style)\b.*?</\1>", "", drawn))).split())


def _until(pred, seconds, step=3):
    stop = time.time() + seconds
    while time.time() < stop:
        got = pred()
        if got:
            return got
        time.sleep(step)
    return pred()


def test_two_deals_a_ruled_dispute_limits_the_seller_in_deal_2(world):
    import adjudicator as adj
    import buyer
    import flow
    import party as pt
    import screens

    w = world
    # deal 1: both clean, both GO
    made = _assess(w, w["maya"])
    from cast import SAMPLE_DEALS
    for key, (ev, a) in made.items():
        n = SAMPLE_DEALS[key]  # each seller's own sample history (#317)
        assert ev.card["outcomes"] == {"of": n, "held": n, "did_not_hold": 0, "undecided": 0}, key
        assert a.verdict == "GO", (key, a.reasons)
    deal, shipped = _buy(w, "kestrel", made["kestrel"][1])
    assert shipped == "150 of 200 badges"
    # #573: the rows of Maya's report after the short delivery, before any dispute: Kestrel said its payment row met when the
    # rail payment arrived and its delivery not met in its own record
    import receipt
    def maya_text() -> str:
        buyer.seller_statements(w["home"], w["maya"])  # her window keeps what a seller sent on its own refresh (desktop_server)
        rep = receipt.read_report(w["maya"], deal.deal_id)
        return "\n".join(receipt.row_lines(rep.get("report", rep), receipt.shown_rows(w["maya"], deal.deal_id),
                                          record=flow.delivery_record(w["maya"], deal.deal_id)))
    # #1074: Maya's own book has records after its last checkpoint here (nothing cuts hers before a dispute), so her report is
    # refused until the assessment takes one; the real report then says the seller alone stated the delivery not met
    def stated() -> bool:
        buyer.seller_statements(w["home"], w["maya"])
        return buyer.own_history(w["maya"], w["keys"]["kestrel"]).stated_not_met == [deal.deal_id]
    assert _until(stated, 60, 2), "own_history never found the seller's own not-met statement"
    # the seller publishes its delivery, then its payment statement: wait for the statement to reach her book
    def payment_stated() -> bool:
        rep = receipt.read_report(w["maya"], deal.deal_id)
        buyer.seller_statements(w["home"], w["maya"])
        return any(r["id"] == buyer.pt.PAID and r["status"] == "waiting" for r in rep.get("report", rep)["rows"])
    assert _until(payment_stated, 60, 2), "the seller's payment statement never reached Maya's book"
    before = maya_text()
    assert "Shipped 150 of 200 badges, said delivery was not met. Either side can dispute until " in before, before
    assert "Not due" not in before and "Simulated payment: no money moved" in before, before

    # the dispute; the adjudicator asks both sides for their books; each answers in full; the ruling
    buyer.dispute(w["home"], w["maya"], deal)
    case = _case(w, w["maya"], deal.deal_id, 2)
    names = flow.case_names(case)
    assert names == {"buyer": "Maya", "seller": "Kestrel Print"}
    view = flow.case_view(case, names)
    assert set(view.answered) == {"buyer", "seller"}
    assert "Kestrel Print's own signed delivery record: 150 of 200 badges" in view.deciding
    assert "Kestrel Print's statement on the delivery: not met" in view.deciding  # beside the record's words (#416)
    # the answers carry the rules digest the agreement names, so the adjudicator's guard against old rules reads one
    assert adj._rules_digests([a["file"] for a in case["answers"].values()]) == {adj.rules_digest()}
    # no person rules (#416): the adjudicator's own step checks the case and seals the ruling on Kestrel's own word,
    # then takes its stamp (a slow witness: later, in the background, #307) and sends it to both parties
    assert w["adj"].rule_decided() == [deal.deal_id]
    assert w["adj"].rule_decided() == []  # once only
    fresh = _fresh(w, deal.deal_id)
    r, k = fresh["ruling"], fresh["decision"]["decisive"]
    # the record on disk is the stamp's resend, which seals nothing new (sealed: false); the ruling itself is there
    assert r["ruling"] and set(r["books"]) == {"buyer", "seller"}
    assert (r["value"], r["against"], r["decided_by"]) == ("not_met", "seller", k["record_id"])
    lines = flow.case_lines(flow.case_view(fresh, names), names)
    assert ("Ruled without a person: Kestrel Print stated in its own signed record that the delivery was not met (its "
            "record says 150 of 200 badges shipped). Against Kestrel Print. Either side may challenge it within 7 days. A "
            "challenge is recorded beside the ruling and never replaces it.") in [x.strip() for x in lines], lines

    # each side enters it in its own records and sends its book back; the entry check reads both
    _until(lambda: (flow.enter_rulings(w["home"], w["maya"], "buyer", "kestrel", lambda *_: None) or True)
           and w["maya"].notes(flow.BOOK_SENT), 300)
    _until(lambda: w["agents"]["kestrel"].party.notes(flow.BOOK_SENT), 300)
    # the ruling's witnessed time reaches Maya: with the ruling, or on the ruling file sent again once stamped (#307)
    def ruling_stamp_line() -> str:
        later = [t for t in adj.LATER if t.name == f"ruling-stamp-{deal.deal_id[5:13]}"]
        if not later:
            return "The adjudicator's stamp was delivered in time, so the ruling's receipt did not reach Maya's records."
        if later[-1].is_alive():
            # the thread stamps, then sends the ruling again (adjudicator._send_ruling): alive is either step
            return (f"The adjudicator's background stamp was still running: waiting for {pt.WITNESS_NAME} to take the "
                    "ruling's stamp, or sending the stamped ruling again.")
        return "The adjudicator's wait for the ruling's stamp had ended."
    stamp_wait(lambda: (flow.enter_rulings(w["home"], w["maya"], "buyer", "kestrel", lambda *_: None) or True) and (
        w["maya"].notes(flow.RULING_ENTERED)[0]["statement"]["stamped_at"] or w["maya"].notes(flow.RULING_STAMPED)),
        "the ruling's witnessed time in Maya's records", adj.LATER_S + 30, detail=ruling_stamp_line)
    # both entries read time-stamped once the witness has taken each side's book: Maya's proof goes on a later round of
    # her entering (flow.enter_rulings), Kestrel's with its agent's; as long as the demo waits for a stamp taken later
    read: list[str] = []

    def both_witnessed():
        flow.enter_rulings(w["home"], w["maya"], "buyer", "kestrel", lambda *_: None)
        rows = w["adj"].entries(_fresh(w, deal.deal_id))
        read[:] = sorted(x["words"] for x in rows)
        return len(rows) == 2 and all(x["state"] == "entered" for x in rows)  # both sides, time-stamped (#1787's words)
    stamp_wait(both_witnessed, "both parties' entries of the ruling", adj.LATER_S, step=5,
               detail=lambda: f"The adjudicator's entry check read {read}" + (
                   f": {pt.WITNESS_NAME} had not stamped every book sent with an entry yet."
                   if any("not time-stamped yet" in x for x in read) else "."))

    # #458: the witness's screen after a run with both agreements and the ruling, whose stamps capsulectl cuts inside
    # `deal agree` and `deal ruling` and a later tick delivers: every line names whose book, and where capsulectl
    # numbers what it delivers (evidencebook#1083), no party's number is skipped
    import feeds
    from cast import label
    events = [json.loads(x) for x in feeds.path(w["home"], "witness").read_text().splitlines()]
    deal_lines, routine_lines = feeds.witness_screen(events, label)
    who = "|".join(re.escape(label(p)) for p in ("maya", "kestrel", "alder", "adjudicator"))
    for line in deal_lines:
        assert re.match(rf"\d{{4}}-\d\d-\d\d \d\d:\d\d:\d\d \S+  ({who})'s book (sent|has) ", line), line
    for line in routine_lines:
        assert re.match(rf"({who})'s routine stamps, one a minute: ", line), line
    hashes = feeds.witness_hashes(events)
    assert {h.party for h in hashes if h.kind == "deal"} >= {"maya", "kestrel", "adjudicator"}
    for party in {h.party for h in hashes}:
        nos = [h.no for h in hashes if h.party == party]
        if None not in nos:
            assert nos == list(range(nos[0], nos[0] + len(nos))), (party, nos)

    # #411: RUNBOOK step 13 opens Maya's Kestrel receipt as a page once the ruling is in her records. The page draws the
    # seal for a final not-met ruling (Steven, 2026-11-27: "Didn't go as agreed"), in the browser: capsule-viewer's
    # script sets data-seal when it renders, so the page is read as Chrome draws it.
    import receipt
    # #573: after the ruling Maya's payment row reads met (both sides said it), never "waiting" or "not due"
    after = maya_text()
    assert "payment: Both say the same so far" in after and "Not due" not in after, after
    assert "delivery: provisionally ruled not met, against the seller" in after, after
    # evidencebook-skills#628 (evidencebook#1186): the operator runs Maya and the adjudicator, so the controller binding the
    # demo made (adjudicator.binding_record) and the ruling file make Maya's own report say the ruling's adjudicator is not
    # independent, on the ruled row of the sealed report her receipt page is built from. Without the binding, the same report
    # has no `independence` member: the report never says a ruling is independent.
    import wire
    kestrel_report = w["maya"].report(deal.deal_id)
    ruled = [r for r in kestrel_report.get("report", kestrel_report)["rows"] if r.get("ruling")]
    assert [r["ruling"].get("independence") for r in ruled] == ["shared_operator"], ruled
    unbound = w["maya"].run("report", "--deal", deal.deal_id, "--read-only", "--ruling",
                            str(wire.path(w["home"], "maya", deal.deal_id, "ruling")))
    assert all("independence" not in r["ruling"] for r in unbound.get("report", unbound)["rows"] if r.get("ruling")), unbound
    # #628 (evidencebook#1185): her bundle's settle records say the rail they ran on, from the run's own setting
    legs = {p["body"]["leg"]: p["body"].get("rail") for p in _payloads(w["maya"].bundle(deal.deal_id))
            if p.get("x-deal-v1", {}).get("record_type") == "settle"}
    assert legs and set(legs.values()) == {"simulated"}, legs
    kestrel_page = receipt.receipt_page(w["maya"], "Maya", deal.deal_id, rail="simulated", seller=False)
    shown = _drawn(kestrel_page)
    assert 'data-seal="not_as_agreed"' in shown, "the receipt page draws no Didn't-go-as-agreed seal"
    # read as text: the page wraps each value in an element naming its source (capsule-viewer's receipt view-model,
    # "Ruled: <span data-src=...>Delivery</span> not met"), so the line is not one string in the markup
    import html
    text = " ".join(html.unescape(re.sub(r"<[^>]*>", "", re.sub(r"(?s)<(script|style)\b.*?</\1>", "", shown))).split())
    # the ruling is inside its 7-day challenge window (adjudicator.py), so the headline says "Provisionally ruled" (capsule-viewer
    # receipt finality, evidencebook#2557)
    assert "Didn't go as agreed" in text and "Provisionally ruled: Delivery not met" in text
    # #479 (Steven's u655): the page's witness line names the run's witness and draws no "not listed as independent"
    # sentence (capsule-viewer#513's two witness sentences; the ladder's static rung text says "independent" too), since
    # the directory marks it as the reader's own. The text above leaves out the page's script, which carries every
    # wording, those sentences included.
    # The receipt's proof list says the witness once, as one line: "Witness time-stamp: {witness} at {at}, on your own
    # book" (deal.proof.witness.filled_checked in capsule-viewer's go/receipt/wording-en.json; capsule-viewer#796,
    # Sherlock2's #790 words; "time stamp" before capsule-viewer#1394, which releases up to the pinned set still draw).
    # Both are asserted: the witness's name (its host may follow it) and a time, in that order.
    assert re.search(rf"Witness time[- ]stamp: {re.escape(pt.WITNESS_NAME)}( \([^)]*\))? at [A-Z][a-z]{{2}} \d{{1,2}}, "
                     rf"\d{{4}}, \d{{1,2}}:\d\d [AP]M [A-Z+0-9:-]+, on your own book", text), text
    assert f"The directory entry for {pt.WITNESS_NAME} does not list it as independent" not in text, text
    # the witness line's not-listed variant (deal.proof.witness.filled_checked_not_listed) appends this sentence; the host
    # after the name may hold a period, so the sentence is matched alone
    assert "Its directory entry does not list it as independent of the parties" not in text, text

    # a reopened window remembers Maya's deals from her own records, and routes the ruling to that deal's seller
    import buyer as b
    assert [d.deal_id for d in b.deals_from_notes(w["maya"])] == [deal.deal_id]
    assert b.seller_of(w["maya"])(deal.deal_id) == "kestrel"
    assert _fresh(w, deal.deal_id)["ruling"]["against"] == "seller"

    # Kestrel's ruling line, from its own report and the stamp time its agent noted (#360): the remedy Maya's card shows
    kestrel, ticks = w["agents"]["kestrel"].party, [None]
    entered = flow.rulings_entered(kestrel)
    assert list(entered) == [deal.deal_id]
    rep = kestrel.report(deal.deal_id)
    # the delivered count from each side's own records, as the ruling lines name it (#457): Kestrel's sealed delivery
    # record and the delivery record Maya kept
    stated = flow.DeliveryRecord("150 of 200 badges", True)  # Kestrel's record states its delivery not met (#416)
    assert flow.delivery_record(kestrel, deal.deal_id) == stated
    assert flow.delivery_record(w["maya"], deal.deal_id) == stated
    seller_line = screens.ruled_for_seller(rep.get("report", rep), entered[deal.deal_id],
                                           flow.delivery_record(kestrel, deal.deal_id))
    assert len(seller_line) == 1 and seller_line[0].startswith(
        "The adjudicator ruled against you on your own signed statement that the delivery was not met (150 of 200 "
        "badges shipped). ")
    # a reopened Kestrel window shows this deal's events again, from the lines it kept (#457, re-entry; #1194)
    earlier = "\n".join(w["agents"]["kestrel"].kept())
    for line in ("deal agreed: ", "paid: the buyer says it paid 1 sat",
                 "shipped to the buyer: 150 of 200 badges (your delivery record says so, and says the "
                 "delivery was not met)", f"dispute received: the buyer disputed the delivery of deal {deal.deal_id[5:13]}",
                 f"the adjudicator asked for your books of deal {deal.deal_id[5:13]}: sent in full"):
        assert line in earlier, earlier
    assert seller_line[0].endswith(screens.NO_REFUND)

    # Kestrel's own card counts it once Kestrel stamps (on demand: no wait for the cadence), as its agent's
    # republish(now=True) does; the tick is kept to say whether the witness had taken the stamp
    def kestrel_card():
        ticks[0] = try_tick(kestrel.stamp)  # a refusal is tried again next round, as the agent's republish does
        published = try_tick(lambda: {"card": flow.publish_card(w["home"], kestrel)})
        if "error" in published:
            ticks[0] = {"error": f"publishing the card: {published['error']}"}
            return None
        c, _, _ = flow.read_card(published["card"])
        # the dispute's count and the deal's outcome can come one checkpoint apart: wait for both
        return c if c["disputes"]["received"]["by_outcome"]["against"] and c["outcomes"]["did_not_hold"] else None
    card = stamp_wait(kestrel_card, "Kestrel's card counting the ruling", adj.LATER_S, tick=lambda: ticks[0])
    assert card["outcomes"]["did_not_hold"] == 1 and flow.decided(card)["decided"] == {"against": 1, "of": 1}
    # the shared copy Maya fetches leaves out the deal entries; a /5 card counts a deal with no witnessed time (no
    # not_counted member), so its line never says one waits for a time-stamp
    import screens
    shared = json.loads((w["home"] / "stage" / "cards" / "kestrel.json").read_text())
    assert "deals" not in shared["extensions"]["x-standard-history/v0"] and "not_counted" not in card
    assert "waiting for a time-stamp" not in screens.card_line(card)

    # deal 2: Maya's own ruling makes Kestrel NO, and the card's count shows with it
    made = _assess(w, w["maya"])
    ev, a = made["kestrel"]
    assert a.verdict == "NO" and "adverse-adjudication" in a.reasons and "disputes-against" in a.reasons
    line = screens.decision_line(a, ev)
    assert line.startswith("Not from this seller: you hold a ruling against it") and "Its card also says" not in line
    assert made["alder"][1].verdict == "GO", (made["alder"][1].tier, made["alder"][1].reasons, made["alder"][0].card)

    # a buyer who holds no ruling: LIMIT from the card alone (Steven's #280 rule)
    second = pt.Party(w["home"], "second-buyer").create("person")
    import finder
    finder.attach(w["home"], second)  # a second buyer signs with its own deal key
    ev2, a2 = _assess(w, second)["kestrel"]
    assert a2.verdict == "LIMIT" and a2.reasons == ["disputes-against"], a2.reasons
    assert screens.decision_line(a2, ev2).startswith(
        "Small orders only: a dispute about this seller was decided against them. Its card says: Disputes received from other parties, "
        "across all counted deals: 1 (1 ruled against them).")

    # Alder is paid, delivers all 200, and Maya says she received it. The person answers the payment dialog late, after
    # 185 s on the buyer's waits' clock (_buy): within its 10-minute wait (desktop_server.DIALOG_GIVE_UP_S) but longer than
    # any wait for the other side (flow.WAIT_S): nothing reaches the seller before the yes (evidencebook-skills#289), so the
    # deal still goes through.
    assert 185 > flow.WAIT_S
    # evidencebook#1114: capsulectl's card says "first time dealing with this seller" beside a rules escalation or a
    # broken limit (deal_card.go, card.why.first_dealing). Maya never dealt with Alder, after her deal with Kestrel, so
    # Alder's held-order card says it as Kestrel's did (RUNBOOK steps 6 and 14): her limit is exactly the week's total with
    # this order (as step 14's 3,000 msat), so only the rules' own hold asks, and she picks Alder and answers Buy anyway.
    # The seller publishers are different registrable domains (ard.publisher).
    import limits
    limit = made["kestrel"][1].price_msat + made["alder"][1].price_msat
    limits.seal(w["maya"], limit, f"Set your spending limit to {limit:,} msat?\nAnswer: Set limit")
    deal2, shipped2 = _buy(w, "alder", made["alder"][1], answer_after=185, picked="Pick Alder Print Co.")
    assert "first time dealing with this seller" in w["last_question"].text.lower(), w["last_question"].text
    assert shipped2 == "200 of 200 badges"
    buyer.close_received(w["home"], w["maya"], deal2)
    w["deal2"] = deal2

    # #242: Maya's receipt page is capsulectl's own (deal report --html), drawn with the hosted witness's directory
    import receipt
    page = receipt.receipt_page(w["maya"], "Maya", deal2.deal_id, rail="simulated", seller=False)
    html = page.read_text()
    assert page.stat().st_size > 10000 and "<html" in html.lower()
    assert '"status":"verified","witness":"Action State\'s witness"' in html, "the page carries the witness time capsulectl verified"
    # #273: the page carries its bundle, so `capsulectl verify --bundle RECEIPT.html` checks it as capsulectl's help
    # says, and finds the same bundle the page's own verify report names.
    checked = w["maya"].verify(page)
    assert checked["verdict"] == "VALID", checked
    carried = render_options(html)
    assert checked["bundle_digest"] == carried["verifierReport"]["bundle_digest"]
    # #990: the same deal's page offers a dispute to the local demo's Maya, and a guest run's page offers and announces none
    # the offer is the viewer's problem row (data-surface="problem"), whatever its heading says (capsule-viewer#1583 renamed
    # "Raise a problem" to "Dispute a term"; evidencebook#2013)
    local_dom = _drawn(page)
    guest_dom = _drawn(receipt.receipt_page(w["maya"], "Maya", deal2.deal_id, rail="simulated", seller=False, guest=True))
    local, guest = _text(local_dom), _text(guest_dom)
    import wording
    offers = re.compile(r"raise a problem|dispute a term|(can|could|may) dispute|About the adjudicator", re.I)
    assert 'data-surface="problem"' in local_dom and "Either side can dispute until" in local, local
    assert 'data-surface="problem"' not in guest_dom and not offers.search(guest), guest
    assert wording.HOSTED_CANNOT_DISPUTE in guest, guest

@pytest.mark.skipif(not os.environ.get("CAPSULECTL"), reason="CAPSULECTL names capsule-cli's capsulectl (countersign request)")
def test_the_countersign_upgrade_after_deal_2(world, tmp_path):
    """#383, Sherlock2's what (Buzz f903059c): after deal 2 Maya asks the demo's countersigner, which admits only the
    demo's parties, to countersign her own records of it; her receipt then says so, from capsulectl's stored
    countersignature. Someone it does not admit is refused and keeps "Not countersigned yet"."""
    import countersigner as cs
    import party as pt
    import receipt
    from cast import ADJUDICATOR, BUYER, SELLERS

    w = world
    deal2 = w.get("deal2")
    assert deal2 is not None, "deal 2 ran first (test_two_deals_a_ruled_dispute_limits_the_seller_in_deal_2)"
    maya = w["maya"]
    d = cs.default_dir(w["home"])
    parties = [pt.Party(w["home"], n) for n in (BUYER, *SELLERS, ADJUDICATOR)]
    try:
        env = cs.start(d, parties)
        before = maya.countersigned(deal2.deal_id)
        assert receipt.countersign_line(before, receipt.YOU) == \
            "Not countersigned yet: no countersigner has signed your records of this deal."
        stamp = maya.countersign(deal2.deal_id, env)
        assert stamp["rung"] == "countersigned", stamp
        assert stamp["signer"] == cs.NAME and stamp["through_step"] == stamp["steps"]
        text = receipt.countersign_line(maya.countersigned(deal2.deal_id), receipt.YOU)
        assert "Countersigned by the demo's countersigner at " in text and "not independent of them" in text
        # evidencebook-skills#560: Maya's own keep copy of the real deal carries the sealed seller name
        named = receipt.sealed_seller(json.loads(maya.bundle(deal2.deal_id).read_text()))
        assert named.startswith("Alder Print Co."), named
        # RUNBOOK step 16 opens Maya's receipt page after the upgrade: its file carries the countersigned copy and the
        # directory row that names the demo's countersigner, for the page's own check (evidencebook#1015; the stamp
        # itself is drawn by the page's script, which the hand run reads in a browser), and it still verifies.
        page = receipt.receipt_page(maya, "Maya", deal2.deal_id, rail="simulated", seller=False)
        html = page.read_text()
        copy = render_options(html)["countersignedCopy"]
        assert [r["name"] for r in copy["countersigners"]] == [cs.NAME], copy["countersigners"]
        assert copy["bundle"]["countersignatures"], "the copy carries the countersignature"
        assert maya.verify(page)["verdict"] == "VALID"
        # a restart keeps its key, so the countersignature still resolves (Codex, plan review)
        cs.stop(d)
        env = cs.start(d, parties)  # a new port: the outsider below must reach this one (Codex, round 1)
        assert maya.countersigned(deal2.deal_id)["rung"] == "countersigned"
        # someone the countersigner does not admit is refused, and nothing is stored for them
        outsider = pt.Party(w["home"], "sample-buyer-alder")  # the seed's buyer of Alder's sample deals
        outsider.core("profile", "update", "--profile", outsider.profile, "--countersign-directory", str(d / "directory.json"))
        deals = [x["deal_id"] for x in outsider.deals() if x.get("version") == "x-deal-v1"]
        assert deals
        log = d / "countersigner.log"
        seen = len(log.read_text().splitlines())
        with pytest.raises(pt.Refused):
            outsider.countersign(deals[0], env)
        # capsulectl hides the service's words (capsule-cli cli/command.go: "sensitive details suppressed"), so the
        # countersigner's own access log shows it was the service that refused it (Codex, round 1): its strict
        # registration policy answers 422 to an issuer it has not enrolled (capsule-anchor countersign/bundle.py)
        new = log.read_text().splitlines()[seen:]
        assert any('"POST /countersign/register HTTP/1.1" 422' in x for x in new), new
        assert outsider.countersigned(deals[0]) == {"finding": "not_countersigned", "directory": str(d / "directory.json")}
    finally:
        cs.stop(d)


def test_a_declined_or_unanswered_payment_leaves_the_sellers_card_as_it_was(world):
    """evidencebook-skills#295: an order the person declined, or a dialog nobody answered, must not show on the seller's
    card as a sale. The dialog comes before anything reaches the seller (#289), so the seller's own card counts the same
    deals and rows after both, and no offer reached its folder."""
    import adjudicator as adj
    import buyer
    import flow
    import pay
    import wire

    w = world
    seller = w["agents"]["alder"].party

    def card():
        # A stamp the witness has taken: the card then counts everything sealed before it that was agreed by its time.
        # A stamp alone is not enough, since a standard_history/3 card leaves out a deal the witness has not timed yet
        # (evidencebook deal_standard_history3.go), so an earlier test's deal would join the count between reads (#378).
        seller.wait_checkpoint(adj.LATER_S)
        c, _, _ = flow.read_card(seller.card_bundle(shared=True))
        return c["outcomes"], c["disputes"]["received"]["of"]

    def card_of_every_deal():
        got = card()
        return got if got[0]["of"] == deals else None
    # the seller's deal list has every deal at once. Its card is dated to the minute and counts a deal agreed within
    # that minute only from the next one (#1023), so the first read waits until it counts every earlier test's deal
    deals, offers = len(seller.deals()), wire.pending(w["home"], "alder", "offer")
    before = stamp_wait(card_of_every_deal, f"Alder's card counting its {deals} deals", adj.LATER_S, step=5)
    a = _assess(w, w["maya"])["alder"][1]
    for how, answer in (("declined", "no"), ("no answer in time", None)):
        made = buyer.open_and_pay(w["home"], w["maya"], "alder", w["keys"]["alder"], a, w["adj"].named(), pay.FakeRail(),
                                  f"Pay (test, {how})", lambda summary: answer, lambda *_: None, simulated=True)
        assert made is None
    assert len(seller.deals()) == deals and wire.pending(w["home"], "alder", "offer") == offers
    assert card() == before


def test_a_deal_both_signed_counts_once_on_the_sellers_card_while_the_witness_is_away(world, monkeypatch):
    """#2011: with both signatures in the deal and the witness not answering, the seller's card goes up by exactly 1 at the
    next checkpoint; once the witness takes it the same deal is timed and is still counted once."""
    import adjudicator as adj
    import flow

    w = world
    seller = w["agents"]["alder"].party

    def card() -> tuple[int, dict]:
        """The seller's own card: its count of deals, and its deal entries by deal (the shared copy carries none)."""
        bundle = Path(seller.card_bundle(shared=False))
        doc = json.loads(bundle.read_text())
        counted = flow.read_card(bundle)[0]["outcomes"]["of"]
        rows = doc["extensions"]["x-standard-history/v0"].get("deals") or []
        assert len({d["deal"] for d in rows}) == len(rows), rows  # no deal is listed twice
        return counted, {d["deal"]: d for d in rows}

    def every_deal():
        seller.wait_checkpoint(adj.LATER_S)
        got = card()
        return got if got[0] == len(seller.deals()) else None
    # settled first: a card counts a deal agreed in its own minute only from the next one (#1023)
    before, entries = stamp_wait(every_deal, "Alder's card counting every earlier deal", adj.LATER_S, step=5)
    a = _assess(w, w["maya"])["alder"][1]
    with _witness_unreachable(monkeypatch):
        _buy(w, "alder", a)

        def counted():
            try_tick(seller.tick)  # a checkpoint that covers the deal; its delivery fails here
            got = card()
            return got if got[0] == before + 1 else None
        _, offline = stamp_wait(counted, "Alder's card counting the new deal without the witness", 420, step=10)
    (new,) = offline.keys() - entries.keys()
    assert offline[new].get("no_witness_time") is True, offline[new]

    def timed():
        try_tick(seller.tick)
        got = card()
        return got if new in got[1] and not got[1][new].get("no_witness_time") else None
    of, _ = stamp_wait(timed, "the witness taking the checkpoint over the new deal", 420, step=10)
    assert of == before + 1, (of, before)


def test_a_seller_window_closed_at_pay_time_delivers_when_it_reopens(world):
    """The seller's window is closed when the buyer pays: the buyer's wait ends and says so, nothing is lost, and when the
    seller's window reopens its agent records the payment and delivers; the buyer's agent then picks the delivery up
    and closes the deal on the buyer's side (Maya's window does this every few seconds)."""
    import buyer
    import finder
    import flow
    import party as pt
    import pay

    w = world
    second = pt.Party(w["home"], "second-buyer").create("person")
    finder.attach(w["home"], second)
    ev, a = _assess(w, second)["alder"]
    assert a.verdict == "GO"
    w["agents"]["alder"].stop()  # the window closes
    rail = pay.FakeRail()
    w["agents"]["alder"] = flow.SellerAgent(w["home"], "alder")  # the offer needs the seller's agreement first
    deal = buyer.open_deal(w["home"], second, "alder", w["keys"]["alder"], a, w["adj"].named(), lambda *_: None,
                           rail=rail.SEALED, me=second.name)
    w["agents"]["alder"].stop()  # closed again before Maya pays
    inv = rail.invoice(a.price_msat)
    check = buyer.check_payment(second, deal, inv.payment_hash)
    if not check.get("proceed"):
        second.approve(deal.deal_id, check, "proceed", "Pay (test)\nAnswer: Pay")
    buyer.pay(w["home"], second, deal, check, rail.pay_invoice(inv).reference, simulated=True)
    with pytest.raises(pt.Refused, match="has not recorded the payment and the delivery yet"):
        buyer.await_delivery(w["home"], second, deal, seconds=5)
    assert buyer.pick_up_deliveries(w["home"], second, lambda *_: None) == []
    w["agents"]["alder"] = flow.SellerAgent(w["home"], "alder")  # the window reopens
    said: list[str] = []
    got = _until(lambda: buyer.pick_up_deliveries(w["home"], second, said.append), 300)
    assert got == [deal.deal_id]
    assert any("200 of 200" in x for x in said) and any(x.startswith("Nothing has been sent in your name") for x in said)
    assert not second.notes(buyer.RECEIVED_SAID)  # F10: nothing said in her name without her yes
    assert buyer.pick_up_deliveries(w["home"], second, said.append) == []  # once only


def test_a_silent_seller_is_read_from_the_records_it_signed_that_the_buyer_holds(world):
    """A second buyer buys from Alder; Alder's agent stops before the adjudicator asks for its books. The buyer's answer
    carries its own book and the copy it holds of Alder's, so the case still reads Alder's own signed delivery record
    (u211 item 2: a silent side is ruled on only from records it signed), and the ruling reads Alder's book from the
    buyer's held copy."""
    import adjudicator as adj
    import buyer
    import flow
    import party as pt

    w = world
    second = pt.Party(w["home"], "second-buyer").create("person")
    import finder
    finder.attach(w["home"], second)  # a second buyer signs with its own deal key
    ev, a = _assess(w, second)["alder"]
    assert a.verdict == "GO"
    deal, shipped = _buy(w, "alder", a, second)
    assert shipped == "200 of 200 badges"
    w["agents"]["alder"].stop()  # silent from here on
    buyer.dispute(w["home"], second, deal)
    case = _case(w, second, deal.deal_id, 1, seconds=60)
    view = flow.case_view(case, flow.case_names(case))
    assert set(view.answered) == {"buyer"}
    assert "Alder Print Co.'s own signed delivery record: 200 of 200 badges" in view.deciding
    # the adjudicator waits RULE_AFTER_S for the silent side, then checks on the one answer: no record Alder signed
    # states the delivery not met, so the case needs a person and nothing is sealed (#416)
    assert w["adj"].rule_decided(now=time.time() + adj.RULE_AFTER_S) == []
    fresh = _fresh(w, deal.deal_id)
    assert fresh["ruling"] is None and fresh["decision"]["needs_person"].startswith("the seller "), fresh["decision"]
    assert any(x.strip().startswith("This case needs a person: ") for x in
               flow.case_lines(flow.case_view(fresh, flow.case_names(fresh)), flow.case_names(fresh)))
    r = w["adj"].rule(case, view.row, "met", "none")
    seller_book = r["books"]["seller"]["records"]
    assert seller_book and {x["timed_by"] for x in seller_book} <= {"own_stamp", "holder_link"}


def _case(w, party, deal_id: str, answers: int, seconds: float = 300) -> dict:
    """The adjudicator asks; this buyer's agent answers (a seller's agent answers on its own); the case once ``answers``
    sides have answered."""
    import adjudicator as adj

    def ready():
        w["adj"].ask()
        adj.answer_requests(w["home"], party, party.name, "buyer", lambda *_: None)
        c = next((c for c in w["adj"].cases() if c["deal_id"] == deal_id), None)
        return c if c and len(c["answers"]) >= answers else None
    case = _until(ready, seconds)
    assert case, f"no {answers} answers for {deal_id}"
    return case


def _fresh(w, deal_id: str) -> dict:
    return next(c for c in w["adj"].cases() if c["deal_id"] == deal_id)


@contextlib.contextmanager
def _witness_unreachable(monkeypatch):
    """The witness answers nothing while inside, its endpoint unchanged. The hosted one: a proxy on a closed port. A
    local one (:func:`_local_witness`) is on localhost, which Go never sends through a proxy, so its certificate is left
    out of the trusted roots instead and every delivery fails before it reaches the witness."""
    with monkeypatch.context() as m:
        if os.environ.get("ARD_E2E_WITNESS_URL"):
            roots = next(f for f in ("/etc/ssl/cert.pem", "/etc/ssl/certs/ca-certificates.crt") if os.path.isfile(f))
            m.setenv("SSL_CERT_FILE", roots)  # the system roots alone (macOS's file, Ubuntu's), as start.sh reads them
        else:
            m.setenv("HTTPS_PROXY", "http://127.0.0.1:9")  # nothing listens: the delivery fails
        yield


def test_a_checkpoint_the_witness_did_not_get_is_delivered_by_a_later_tick_after_a_re_entry(world, monkeypatch):
    """evidencebook-skills#287: a checkpoint whose delivery failed (here, a proxy that answers nothing) stays pending, and
    a later tick, run by a new process on the same home as a reopened window does, is accepted by the witness and
    leaves nothing pending (capsulectl delivers the newest checkpoint, which extends the last one the witness took).
    "Later": after a failed delivery capsulectl waits out a growing retry delay before it tries the witness again, so the
    first tick after the network returns may deliver nothing (CI at 5deff10)."""
    import flow
    import party as pt

    w = world
    # Kestrel's agent ticks the same profile on its own cadence: closed for this test (as a closed window is), so the
    # failed delivery is this test's and the recovery is the reopened window's, never the agent's; reopened after.
    agent = w["agents"]["kestrel"]
    agent.stop()
    for t in agent.threads:
        t.join(60)
    assert not any(t.is_alive() for t in agent.threads), "Kestrel's agent did not stop"
    try:
        p = pt.Party(w["home"], "kestrel")
        p.note(flow.JOINED, {"operator": p.profile, "key_id": p.key_id})  # something new, so the next tick checkpoints
        with _witness_unreachable(monkeypatch):  # reachable again on every way out, before the agent reopens
            failed = _until(lambda: (lambda t: t if t.get("state") == "ticked" else None)(p.tick()), 120, step=5)
        assert failed["pending"], failed
        again = pt.Party(w["home"], "kestrel")  # a reopened window: a new object, each verb a new process
        ticks: list[dict] = []

        # done once this window's ticks have delivered and the newest leaves nothing pending: a slow witness may take
        # the failed checkpoint and its successors over more than one tick
        def delivered():
            ticks.append(try_tick(again.tick))
            return ticks[-1] if any(t.get("delivered") for t in ticks) and ticks[-1].get("pending") == [] else None
        stamp_wait(delivered, f"Kestrel's checkpoint {failed.get('checkpoint')} after its failed delivery", 420, step=10,
                   tick=lambda: ticks[-1] if ticks else None)
    finally:
        w["agents"]["kestrel"] = flow.SellerAgent(w["home"], "kestrel")


def test_a_spending_limit_holds_an_order_before_the_seller_hears_of_it(world, monkeypatch):
    """evidencebook#890: with a spending limit she confirmed, sealed in her own book (evidencebook-skills#361), Maya's
    profile pins the Everyday Rules 0.3.8 as run by the public ``capsulectl-actionstate`` launcher
    (``guard check --pack --limits``, evidencebook#1816) as its rules checker, and capsulectl's ``deal check`` runs them on the payment, checked on
    her offer before it is sent. Over her limit, the order is held: one question that lists every reason, with
    capsulectl's card under it. Don't buy seals her no and cancels the unsent
    offer, so Alder's book is as it was; Buy anyway seals her yes on the card she saw, and the order is sent and paid."""
    import buyer
    import flow
    import limits
    import party as pt
    import pay
    import screens
    import wire

    w = world
    w["agents"]["alder"].stop()  # an earlier test may have closed its window: open it again
    w["agents"]["alder"] = flow.SellerAgent(w["home"], "alder")
    seller = w["agents"]["alder"].party
    a = _assess(w, w["maya"])["alder"][1]
    assert a.verdict == "GO"
    limit = a.price_msat // 2  # this order alone is over it
    checks, reports = _record_reports(w["maya"], monkeypatch)
    # her confirmed limit, read back from her own book by the payment path. Last in this module: it stays in her book.
    limits.seal(w["maya"], limit, f"Set your spending limit to {limit:,} msat?\nAnswer: Set limit")
    deals, offers = len(seller.deals()), wire.pending(w["home"], "alder", "offer")
    asked = []

    def answer(how, shows=False):
        def ask(q):
            asked.append(q)
            q.shown = shows
            return how
        return ask
    noted, confirmed, run = [], [], w["maya"].ctl.run

    def recorded(*args):
        out = run(*args)  # only a note capsulectl took is listed
        if args[:1] == ("note",) and "approval" in args:
            if "confirm_limits" in args:
                confirmed.append((args, out))
            else:
                noted.append(args)
        return out
    monkeypatch.setattr(w["maya"].ctl, "run", recorded)
    assert buyer.open_and_pay(w["home"], w["maya"], "alder", w["keys"]["alder"], a, w["adj"].named(), pay.FakeRail(),
                              "Pay (test)", answer("no", True), lambda *_: None, simulated=True, request="200 badges by Friday") is None
    q = asked[-1]
    assert q.held is not None and (q.yes, q.no) == ("Buy anyway", "Don't buy")
    said = screens.viewer_says("the limit", "amount", "--msat", str(limit))  # capsulectl says it as the viewer does (#2665)
    over = f"over your {said} per-order limit"  # capsulectl's words for the finding (evidencebook#1241)
    assert over in q.held.reasons and "per_order" in q.held.limits
    assert f"{screens.CARD_HEAD}\nPAUSED FOR YOU" in q.text  # capsulectl's card, in full, under the question
    assert f"{said} per-order limit" in q.text  # the card reads the limit her sealed intent carries (#361)
    # nothing records what item she asked for, so the card claims nothing about who named it (evidencebook#2837)
    assert "Check the item: 200 conference badges, delivered by Friday." in q.text
    assert len(seller.deals()) == deals and wire.pending(w["home"], "alder", "offer") == offers

    made = buyer.open_and_pay(w["home"], w["maya"], "alder", w["keys"]["alder"], a, w["adj"].named(), pay.FakeRail(),
                              "Pay (test)", answer("yes", True), lambda *_: None, simulated=True, picked="Pick Alder Print Co.")
    assert made is not None
    # both answers, shown: capsulectl takes the labels with each (evidencebook#1569). This run's capsulectl-deal is built from
    # evidencebook main, which has the flag; asking the probe here would let a probe that always says no pass
    assert [json.loads(n[n.index("--shown-options") + 1]) for n in noted] == [{"hold": "Don't buy", "proceed": "Buy anyway"}] * 2
    # #3686: the yes on Buy anyway is noted as this order's limit before the agreement, in the card's words; Don't buy
    # notes none
    [(args, out)] = confirmed
    assert args[args.index("--said") + 1].startswith(q.title) and args[args.index("--said") + 1].endswith("Answer: Buy anyway")
    assert out["limits"]["previous"]["max_total_minor"] == limit
    assert out["limits"]["new"]["max_total_minor"] == a.price_msat
    assert limits.sealed(w["maya"]) == limits.Limits(limit, limit)  # her spending limit stays
    _rules_results(reports, "not_met", "not_met")  # evidencebook-skills#971: Don't buy's check and Buy anyway's
    # evidencebook#1816: through the launcher, each finding stays sealed per rule with the ruleset and its definition digest,
    # which is the pinned pack's (``--pack`` explicit), and the per-order figure is the limit she confirmed
    for c in checks:
        rules = c["rules"]
        assert rules["status"] == "evaluated" and rules["definition_digest"] == limits.DEFINITION_DIGEST, rules
        assert rules["ruleset_id"] and rules["tier"] and rules["findings"], rules
        assert all(f["id"] and f["verdict"] for f in rules["findings"])
    _report_and_a_verb_wait_for_the_store(w["maya"], made[0], reports[-1]["check_id"])
    assert over in asked[-1].held.reasons
    # her own pick (#454): capsulectl's card no longer says the agent picked it
    assert f"{screens.CARD_HEAD}\nPAUSED FOR YOU" in asked[-1].text and "I picked" not in asked[-1].text, asked[-1].text
    deal, _ = made
    assert buyer.shipped(buyer.await_delivery(w["home"], w["maya"], deal))

    # a reopened window (a new Party on the same home) reads the limit she confirmed last: raised to this order's
    # price, the order fits on its own, and her earlier payments this week still count, so the weekly limit holds it
    # (Codex on #361)
    raised = a.price_msat
    limits.seal(w["maya"], raised, f"Set your spending limit to {raised:,} msat?\nAnswer: Set limit")
    again = pt.Party(w["home"], "maya")
    assert limits.sealed(again) == limits.Limits(raised, raised)
    assert buyer.open_and_pay(w["home"], again, "alder", w["keys"]["alder"], a, w["adj"].named(), pay.FakeRail(),
                              "Pay (test)", answer("no"), lambda *_: None, simulated=True) is None
    held = asked[-1].held
    assert held is not None and "per_order" not in held.limits and held.limits["weekly"][0] == raised
    assert held.limits["weekly"][1] >= 2 * a.price_msat  # this order and at least the one paid above, kept

    # reaching the limit is within it (Sherlock2 on #361: RUNBOOK step 14, Kestrel's 1,000 and Alder's 2,000 make exactly
    # a 3,000 msat week): with the limit set to this week's total with this order, earlier paid deals included, no limit
    # holds the order and capsulectl's card says it is within the limit (capsule-engine fails the window only when the
    # total is over it)
    exact = held.limits["weekly"][1]
    limits.seal(w["maya"], exact, f"Set your spending limit to {exact:,} msat?\nAnswer: Set limit")
    assert buyer.open_and_pay(w["home"], pt.Party(w["home"], "maya"), "alder", w["keys"]["alder"], a, w["adj"].named(),
                              pay.FakeRail(), "Pay (test)", answer("no"), lambda *_: None, simulated=True) is None
    q = asked[-1]
    assert q.held is not None and not q.held.limits, q.held  # held only for its other reasons (no refund)
    said = screens.viewer_says("the limit", "amount", "--msat", str(exact))
    assert f"within your {said} per-order limit" in q.text and "over your" not in q.text


@pytest.mark.parametrize("over", [("per_order",), ("weekly",), ("per_order", "weekly")], ids=["per-order", "7-day", "both"])
def test_the_held_questions_first_price_takes_the_unit_of_its_reasons(world, over):
    """#1783: the dialog the flow puts up (capsulectl's findings, then limits.read, then the question) says every amount
    in msat when a limit is no whole sat, its first line's price too."""
    import buyer
    import finder
    import flow
    import limits
    import party as pt
    import pay
    import screens

    w = world
    w["agents"]["alder"].stop()  # an earlier test may have closed its window: open it again
    w["agents"]["alder"] = flow.SellerAgent(w["home"], "alder")
    new = pt.Party(w["home"], f"unit-buyer-{len(over)}-{over[0].replace(chr(95), chr(45))}").create("person")
    finder.attach(w["home"], new)
    a = _assess(w, new)["alder"][1]
    assert a.verdict == "GO"
    under = a.price_msat * 3 // 4  # no whole sat for Alder's 2,000 msat: 1,500 msat
    assert under % 1000
    for period in limits.PERIODS:
        limit = under if period in over else a.price_msat * 10
        limits.seal(new, limit, f"Set your spending limit to {limit:,} msat?\nAnswer: Set limit", period)
    asked = []
    assert buyer.open_and_pay(w["home"], new, "alder", w["keys"]["alder"], a, w["adj"].named(), pay.FakeRail(),
                              "Pay (test)", lambda q: asked.append(q) or "no", lambda *_: None, simulated=True,
                              picked="Pick Alder Print Co.") is None
    dialog = asked[-1].text.split(screens.CARD_HEAD)[0]
    first = dialog.split("\n")[0]
    assert f" for {a.price_msat:,} msat" in first, first
    assert " sat" not in dialog.replace("msat", ""), dialog


def test_a_re_ask_after_an_unsent_cancel_still_says_first_time(world):
    """evidencebook-skills#933 and #935: a draft cancelled after Don't buy or a timeout is not an earlier dealing, so the
    next ask of the same seller gives the same reason line; after one sent deal with it the clause is gone."""
    import buyer
    import finder
    import flow
    import limits
    import party as pt
    import pay

    w = world
    w["agents"]["alder"].stop()  # an earlier test may have closed its window: open it again
    w["agents"]["alder"] = flow.SellerAgent(w["home"], "alder")
    new = pt.Party(w["home"], "re-asking-buyer").create("person")  # no deal with Alder
    finder.attach(w["home"], new)
    a = _assess(w, new)["alder"][1]
    assert a.verdict == "GO"
    limit = a.price_msat * 10  # within it: only the rules' own hold asks
    limits.seal(new, limit, f"Set your spending limit to {limit:,} msat?\nAnswer: Set limit")
    asked = []

    def ask(answer):
        return buyer.open_and_pay(w["home"], new, "alder", w["keys"]["alder"], a, w["adj"].named(), pay.FakeRail(),
                                  "Pay (test)", lambda q: asked.append(q) or answer, lambda *_: None, simulated=True,
                                  picked="Pick Alder Print Co.")  # her own pick, as the RUNBOOK's
    first = "your rules ask for your OK on this. First time dealing with this seller."
    # the first ask, the re-ask after Don't buy, the re-ask after a timeout (no answer)
    for n, answer in enumerate(("no", None, "no"), 1):
        assert ask(answer) is None
        assert len(asked) == n  # this ask put its own question
        text = asked[-1].text
        # capsule-engine says "merchant" at release set 2 and "seller" on main (evidencebook#1511): this run builds main
        assert first in text and re.search(r"No earlier payment to this (merchant|seller)\b", text), text
    made = ask("yes")
    assert made is not None
    assert buyer.shipped(buyer.await_delivery(w["home"], new, made[0]))
    before = len(asked)
    assert ask("no") is None
    assert len(asked) == before + 1
    text = asked[-1].text
    # the repeat line comes first, so the rules' own reason is a second sentence (#2726)
    assert "your rules ask for your ok on this" in text.lower() and "first time dealing" not in text.lower(), text


def test_the_set_ups_witness_check_takes_a_real_stamp(monkeypatch, tmp_path):
    """The set-up's witness check (evidencebook-skills#359) against Action State's hosted witness: one throwaway log,
    its stamp taken. It runs only in CI's hosted leg (``ARD_E2E_WITNESS=hosted``, nightly and by hand); a run on a local
    witness (``ARD_E2E_WITNESS_URL``: scripts/skills-check.sh, CI's local leg) skips it and stamps nothing on the hosted one
    (#375, #453)."""
    import witness_check as wc

    try:
        local = _e2ewitness.choose(os.environ)
    except _e2ewitness.Refused as exc:
        raise pytest.UsageError(str(exc)) from None
    if local is not None:
        pytest.skip("this run's witness is local; this test is for Action State's hosted witness")
    monkeypatch.setenv("ARD_WITNESS", "public")
    r = wc.check(log=tmp_path / "check.log")
    assert r == wc.Result(True, "Action State's witness took a test stamp."), (tmp_path / "check.log").read_text()


def test_a_sellers_published_card_opens_as_a_page_headed_by_a_name_only_when_the_key_matches(world):
    """evidencebook-skills#600 with real cards and capsulectl's own verify: the page is drawn from the card Maya fetched, bound to
    the verify answer by its digest. The seller's name heads it when Maya's own deal record gives the card's key, and else,
    said to be not checked, when the card is signed by the key its ARD listing's commitment names (#813)."""
    import html
    import re
    import types

    import flow
    import pages

    w = world
    ev = _assess(w, w["maya"])["alder"][0]
    signer = w["keys"]["alder"]
    deal = types.SimpleNamespace(seller="alder", seller_key=signer)
    named = pages.received_card_page(w["maya"], ev.read, "alder", [deal])
    unnamed = pages.received_card_page(w["maya"], ev.read, "alder", [types.SimpleNamespace(seller="alder", seller_key="0" * 64)])
    assert named != unnamed and "Alder Print Co." in named.read_text()  # the input names her; the other page does not
    assert "Alder Print Co." not in re.search(r'id="history-input">(.*?)</script>', unnamed.read_text(), re.S).group(1)
    text = html.unescape(re.sub(r"\s+", " ", re.sub(r"<[^>]+>", " ", re.sub(r"<(style|script).*?</\1>", "", _drawn(named), flags=re.S))))
    assert "Alder Print Co." in text and "Your private copy" not in text and "Copy made for you" in text
    # #813: with no deal, the name from the listing she fetched the card by, said to be that and not checked
    assert ev.listing == ("Alder Print Co.", signer)
    listed = pages.received_card_page(w["maya"], ev.read, "alder", [], listing=ev.listing)
    heading = re.search(r'<h1 class="cvh-title">(.*?)</h1>', _drawn(listed), re.S).group(1)
    assert html.unescape(re.sub(r"<[^>]+>", "", heading)) == "History · Alder Print Co. (name from its ARD listing, not checked)"
    # another seller's valid card put where Alder's was fetched gets none of Alder's listing name
    ev.read.file.write_bytes((flow.stage_dir(w["home"]) / "cards" / "kestrel.json").read_bytes())
    swapped = pages.received_card_page(w["maya"], ev.read, "alder", [], listing=ev.listing)
    assert "<title>History card</title>" in swapped.read_text() and "Alder Print Co." not in swapped.read_text()


# -- scenario B (evidencebook#1818): Tallbrook, Sparrow Refurb and Becket, through the windows' own tools ------------------
# The cast is read when its modules are imported (cast.SCENARIO), so scenario B runs in its own process:
# test_scenario_b_end_to_end starts test_scenario_b_story there with ARD_SCENARIO=b and ARD_ROLE=becket. The story calls
# each window's tools as the person's typed lines make the agents call them (RUNBOOK-B.md), the dialogs answered here.

def _find(doc, key: str):
    """The first value of ``key`` anywhere in ``doc`` (a signed record's nested body)."""
    if isinstance(doc, dict):
        if key in doc:
            return doc[key]
        doc = list(doc.values())
    if isinstance(doc, list):
        for v in doc:
            if (got := _find(v, key)) is not None:
                return got
    return None


def screens_no_refund() -> str:
    import screens

    return screens.NO_REFUND


#: Words no line a person sees in scenario B may carry (design note §3.3: the case is made from card rows, never a score).
B_BANNED = re.compile(r"\b(score|rating|rated|trusted|trustworthy|verified good)\b", re.I)


def test_scenario_b_end_to_end():
    import subprocess
    import sys

    if os.environ.get("ARD_SCENARIO") == "b":
        pytest.skip("the outer run of scenario B: test_scenario_b_story is the story")
    here = Path(__file__).resolve()
    # the stage's ports are read when stage.py is imported, before the story runs: chosen here, free ones, never the demo's
    # own 47481; another process may take one between the choice and the stage's bind, so that run is made again (#2533)
    for _ in range(3):
        env = {**os.environ, "ARD_SCENARIO": "b", "ARD_ROLE": "becket", "ARD_RAIL": "fake",
               "ARD_STAGE_PORT": str(_ports.free_base())}
        r = subprocess.run([sys.executable, "-m", "pytest", "-q", "-p", "no:cacheprovider", "-s",
                            f"{here}::test_scenario_b_story"], cwd=here.parents[1], env=env, stdin=subprocess.DEVNULL,
                           capture_output=True, text=True, timeout=1800)
        if r.returncode == 0 or not ("is in use" in r.stdout or "did not start on port" in r.stdout):
            break
    assert r.returncode == 0 and " passed" in r.stdout, r.stdout[-6000:] + r.stderr[-3000:]


def test_scenario_b_story(tmp_path_factory):
    if os.environ.get("ARD_SCENARIO") != "b":
        pytest.skip("runs in its own process (test_scenario_b_end_to_end): the cast is read at import")
    import authorize as az
    import flow
    import party as pt
    import seed
    import stage
    from cast import SELLERS

    with pytest.MonkeyPatch.context() as mp:
        mp.setenv("ARD_WITNESS", "public")
        mp.setenv("ARD_TRANSPORT", "mcp")
        _local_witness(mp)
        home = tmp_path_factory.mktemp("ard-e2e-b")
        mp.setenv("ARD_HOME", str(home))
        import ard
        import desktop_server as ds

        # the stage and its sellers listen on ports of this test's own, never the person's demo's (ard.DEFAULT_STAGE_PORT)
        assert stage.HTTP_PORT == int(os.environ["ARD_STAGE_PORT"]) != ard.DEFAULT_STAGE_PORT

        assert ds.ROLE == "becket" and set(SELLERS) == {"tallbrook", "sparrow"}
        answers: list[str] = []
        shown: list[tuple[str, str]] = []

        def dialog(title, text, yes, no="Cancel"):
            shown.append((title, text))
            return "yes" if (answers.pop(0) if answers else "yes") == "yes" else ds.NO

        mp.setattr(ds, "dialog_answer", dialog)
        mp.setattr(ds, "_window_running", lambda e: True)  # the sellers run in this process, not in windows
        mp.setattr(ds, "WATCH_S", 5)
        seed.seed(home, say=lambda *_: None)
        st = stage.Stage(home)
        agents = {n: flow.SellerAgent(home, n) for n in SELLERS}
        cursor = {n: 0 for n in agents}
        seen: list[str] = []  # every line a person sees, in any window

        def tool(fn, *a, **k) -> str:
            out = fn(*a, **k)
            seen.append(out)
            return out

        def window(n: str, fn) -> str:
            mp.setattr(ds, "seller", lambda: agents[n])
            mp.setattr(ds, "_watched", cursor[n])
            out = tool(fn)
            cursor[n] = ds._watched
            return out

        def watch(n: str, until) -> str:
            """The seller window's loop (its recipe): ard_seller_watch again until ``until`` holds of what it showed."""
            got = ""
            for _ in range(24):
                got += window(n, ds.ard_seller_watch)
                if until(got):
                    break
            return got

        try:
            # Run 0: each seller window's first reply; Tallbrook's owner approves its terms file (standing approval)
            answers[:] = ["yes"]
            out = window("tallbrook", ds.ard_seller_activity)
            assert shown[-1][0] == "Your offer-terms file" and "You approved your offer-terms file" in out
            assert az.sealed_digest(agents["tallbrook"].b.p, agents["tallbrook"].b.t) == agents["tallbrook"].b.t.digest
            window("sparrow", ds.ard_seller_activity)
            assert len(shown) == 1  # Sparrow's file has no auto_agree: its owner is asked per counter instead
            # Becket: his limits, the search, the cards and the assessment
            answers[:] = ["yes", "yes"]
            out = tool(ds.ard_find_sellers, "I need a USB4 laptop dock by Thursday.", per_order_msat=10000,
                       weekly_msat=12000)
            assert "Tallbrook" in out and "Sparrow Refurb" in out
            tool(ds.ard_show_history)
            assert "Good to buy" in tool(ds.ard_assess)
            # Tallbrook offers its per-buyer terms under the sealed file, from Becket's card rows
            out = tool(ds.ard_ask_offer, "Tallbrook")
            assert "Tallbrook offers:" in out and "returns (days) 30" in out and "Under its owner's sealed terms file" in out
            assert "deals 7, bought 7, disputes lost 0, used returns 1 (sample history, backfilled by the demo operator)" in out
            # Act 1: Wednesday is outside auto_agree: a signed decline, the offer standing; Thursday is inside: agreed
            out = tool(ds.ard_counter, "Tallbrook", delivery_days=1)
            assert "Tallbrook declined your counter, signed. Its offer still stands:" in out
            assert "Why:" not in out  # the shop says only that it declined (actionstate#2167)
            out = tool(ds.ard_counter, "Tallbrook", delivery_days=2)
            assert "Tallbrook agreed:" in out and "delivery (days) 2" in out and "sealed terms file" in out
            assert ("It agreed on your record: 7 purchases on record in the last 3 months, no disputes lost "
                    "(sample history, backfilled by the demo operator).") in out  # Sherlock2 on #1920
            n_dialogs = len(shown)
            out = watch("tallbrook", lambda o: "agreed with Becket" in o)
            assert len(shown) == n_dialogs  # Tallbrook never asks its owner mid-deal
            assert "declined Becket's counter" in out and "agreed with Becket" in out and "citing the sealed terms file" in out
            answers[:] = ["yes"]
            out = tool(ds.ard_pay, "Tallbrook")
            assert "Tallbrook's delivery record says it shipped 1 of 1 dock." in out, out
            assert "· refundable ·" in shown[-1][1] and "not refundable" not in shown[-1][1]  # 30-day returns
            # Becket named the dock and the 2-day delivery himself, sealed as his: only Tallbrook's returns are a pick
            assert "I have no record that you named return days 30." in shown[-1][1], shown[-1][1]  # Tallbrook set it
            assert "I picked" not in shown[-1][1]
            assert "delivery days 2" not in shown[-1][1] and "named USB4 laptop dock" not in shown[-1][1]
            # the pivot: the used laptop from Sparrow; Becket counters past the file; the owner says no, then yes.
            # A person takes the cadence's minute before Run 8: Becket's card then counts Run 7's purchase as well (from
            # the cadence's next checkpoint, not an on-demand stamp), and says how many of its 8 are the sample ones
            # (#1920's hand run at 819a3a32)
            becket, until = pt.Party(home, "becket"), time.monotonic() + 90
            while flow.read_card(becket.card_bundle(shared=True))[0]["roles"]["bought"] < 8:
                assert time.monotonic() < until, "Becket's card never counted Run 7's purchase"
                becket.tick()
                time.sleep(5)
            live = "deals 8, bought 8, disputes lost 0 (7 of those 8 purchases are sample history, backfilled by the demo operator)"
            said = "I saw Sparrow Refurb sells used ones. Ask it for its offer on the used laptop."
            assert "Pass the person's words" in tool(ds.ard_ask_offer, "Sparrow", "laptop-x1-used")  # not the dock's
            out = tool(ds.ard_ask_offer, "Sparrow", "laptop-x1-used", said)
            assert "Sparrow Refurb offers: price 8,490 msat" in out and "battery at least (%) 85" in out
            assert f"It read the buyer's History card: {live}." in out, out
            assert "asking its owner" in tool(ds.ard_counter, "Sparrow", warranty_days=90, battery_min_pct=90)
            answers[:] = ["no"]
            out = watch("sparrow", lambda o: "Your shop declined the counter" in o)
            title, text = shown[-1]
            assert title == "Becket's counter" and f"Becket's History card shows: {live}." in text
            assert "battery at least (%) 85 → 90; warranty (days) 30 → 90" in text and "Your shop declined the counter" in out
            out = tool(ds.ard_counter_answer, "Sparrow")
            assert "Sparrow Refurb declined your counter, signed. Its offer still stands:" in out and "warranty (days) 30" in out
            assert "asking its owner" in tool(ds.ard_counter, "Sparrow", warranty_days=90, battery_min_pct=90)
            answers[:] = ["yes"]
            out = watch("sparrow", lambda o: "your shop sent its signed counter" in o)
            assert "your shop sent its signed counter" in out
            out = tool(ds.ard_counter_answer, "Sparrow")
            assert "Sparrow Refurb offers:" in out and "warranty (days) 90" in out and "battery at least (%) 88" in out
            out = tool(ds.ard_accept, "Sparrow")
            assert "Sparrow Refurb agreed:" in out and "Both sides signed the agreement." in out
            assert "already agreed" in tool(ds.ard_accept, "Sparrow")  # the offer is taken exactly once
            answers[:] = ["yes"]
            out = tool(ds.ard_pay, "Sparrow")
            # the 7-day limit counts the run's own two payments, 9,990 of 10,000, never the operator's backfilled sample
            # purchases (#1818's run read 16,990 msat: 1,500 + 8,490 + 7 backfilled at 1,000, over this limit)
            assert "7-day limit" not in shown[-1][1] and "· refundable ·" in shown[-1][1], shown[-1]
            assert "Sparrow Refurb's delivery record says it shipped 1 used laptop, battery at 91%." in out, out
            out = watch("sparrow", lambda o: "shipped to the buyer" in o)
            assert "shipped to the buyer: 1 used laptop, battery at 91%" in out
            # Act 2's claim: the owner accepts, the shop signs not met, and the adjudicator rules on that statement
            assert "warranty claim sent" in tool(ds.ard_claim_warranty, "Sparrow", 70)
            answers[:] = ["yes"]
            # the claim's dialog can come a tick before the dispute's line in the log: watch until both have shown
            out = watch("sparrow", lambda o: "your shop signed that the warranty was not met" in o
                        and "disputed the battery warranty" in o)
            assert shown[-1][0] == "Becket's warranty claim" and "You shipped it at 91%" in shown[-1][1]
            assert "disputed the battery warranty" in out and "your shop signed that the warranty was not met" in out
            mp.setattr(ds, "ROLE", "adjudicator")
            for _ in range(30):  # the case says to ask again until the ruling has gone out to both parties
                out = tool(ds.ard_case)
                if "Sent to both parties" in out:
                    break
                time.sleep(2)
            assert "the battery warranty: disputed by Becket" in out
            assert "Ruled without a person: Sparrow Refurb stated in its own signed record that the battery warranty was not met." in out
            assert "Sent to both parties" in out
            assert "Against Sparrow Refurb. It orders Sparrow Refurb to make a repair by " in out  # script v6 run 11
            import adjudicator as adj

            ruled = [c["ruling"] for c in adj.Adjudicator(home).cases() if c["ruling"]]
            assert len(ruled) == 1 and ruled[0]["remedy"]["kind"] == "repair"
            sealed = _find(json.loads(Path(ruled[0]["file"]).read_text()), "remedy")  # the signed ruling's own remedy
            assert sealed["kind"] == "repair", sealed
            import screens

            # the signed due time is 14 days after the ruling was decided, and both windows show that same time
            shown_due = screens.local_time(sealed["due"], date=True)
            assert f"It orders Sparrow Refurb to make a repair by {shown_due}." in out
            ruled_deal = next(c["deal_id"] for c in adj.Adjudicator(home).cases() if c["ruling"])
            decided = adj.decision(home, ruled_deal)["decided_at"]  # the decision the due time counts from
            assert adj.epoch(sealed["due"]) - adj.epoch(decided) == adj.REMEDY_DAYS * 86400, (sealed, decided)
            mp.setattr(ds, "ROLE", "sparrow")
            # Sparrow's window watches until its owner types, so its watch says the ruling in full once it is entered
            # (the hand run of #1920 could not stop the watch to ask "What's new?"); its activity says the same
            out = watch("sparrow", lambda got: "It orders you to make a repair by " in got)
            assert "the adjudicator's ruling on deal " in out and "The adjudicator ruled against you" in out, out
            assert f"It orders you to make a repair by {shown_due}." in out, out
            out = window("sparrow", ds.ard_seller_activity)
            assert "The adjudicator ruled against you" in out and f"It orders you to make a repair by {shown_due}." in out, out
            assert screens_no_refund() not in out
            # Act 3, Run 16: the dock goes back on the person's own words, under the real rules that asked at Run 7
            mp.setattr(ds, "ROLE", "becket")
            out = tool(ds.ard_return_item, "Sparrow Refurb", "used", "Used. Return it.")  # two paid items: it asks
            assert "Which one should go back" in out and "return sent" not in out, out
            out = tool(ds.ard_return_item, "Tallbrook", "used", "Used. Return it.", "The Tallbrook dock.")
            assert "return sent to the seller, as used" in out and "the seller recorded it received" in out, out
            mp.setattr(ds, "ROLE", "tallbrook")
            out = watch("tallbrook", lambda got: "Becket returned the item" in got)
            assert "your shop recorded it received, used" in out, out
            mp.setattr(ds, "ROLE", "becket")
            # Run 17: Tallbrook's offer changes once Becket's card counts the return: a card states its time to the
            # minute, so one taken in the minute the return was stamped does not count it yet
            until = time.monotonic() + 240
            while True:
                time.sleep(20)
                out = tool(ds.ard_ask_offer, "Tallbrook")
                if "used returns 2" in out or time.monotonic() > until:
                    break
            assert "used returns 2" in out and "returns (days) 14" in out, out
            assert "we refund after inspecting the item, not at drop-off" in out, out
            # two deals with distinct ids, and nothing a person saw scores anyone
            deals = {d.deal_id for d in ds.session().deals}
            assert len(deals) == 2
            for line in seen:
                assert not B_BANNED.search(line), line
        finally:
            for a in agents.values():
                a.stop()
            st.close()
