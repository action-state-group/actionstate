# SPDX-License-Identifier: Apache-2.0
"""Scenario B's whole story, end to end, with the real binaries and the witness ``test_e2e.py`` names. It has its own
home and ports and shares nothing with that file's deals (actionstate#3690). CI's ard-demo job runs the two files one
after the other: side by side, each file's seed ran past its window on a runner (actionstate#3772). It runs only with ``ARD_E2E=1``, as that file does."""
from __future__ import annotations

import inspect
import json
import os
import re
import time
from pathlib import Path

import pytest
import _ports
from test_e2e import _local_witness, pytestmark  # noqa: F401  (the same witness and the same skip)


# -- scenario B (evidencebook#1818): Brackwillow Desk Supply, Marlowick Refurb and Becket, through the windows' own tools ------------------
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
            # Run 0: each seller window's first reply; Brackwillow Desk Supply's owner approves its terms file (standing approval)
            answers[:] = ["yes"]
            out = window("tallbrook", ds.ard_seller_activity)
            assert shown[-1][0] == "Your offer-terms file" and "You approved your offer-terms file" in out
            # the window's next watch brings the answer as a new line, once (#3871)
            assert window("tallbrook", ds.ard_seller_watch).count("You approved your offer-terms file") == 1
            assert az.sealed_digest(agents["tallbrook"].b.p, agents["tallbrook"].b.t) == agents["tallbrook"].b.t.digest
            window("sparrow", ds.ard_seller_activity)
            assert len(shown) == 1  # Marlowick's file has no auto_agree: its owner is asked per counter instead
            # Becket: his limits, the search, the cards and the assessment
            answers[:] = ["yes", "yes"]
            out = tool(ds.ard_find_sellers, "I need a USB4 laptop dock by Thursday.", per_order_msat=10000,
                       weekly_msat=12000)
            assert "Brackwillow Desk Supply" in out and "Marlowick Refurb" in out
            tool(ds.ard_show_history)
            assert "Good to buy" in tool(ds.ard_assess)
            # Brackwillow Desk Supply offers its per-buyer terms under the sealed file, from Becket's card rows
            out = tool(ds.ard_ask_offer, "Brackwillow Desk Supply")
            assert "Brackwillow Desk Supply offers:" in out and "returns (days) 30" in out and "Under its owner's sealed terms file" in out
            assert "deals 7, as buyer 7, disputes lost 0, used returns 1 (sample history, backfilled by the demo operator)" in out
            # Act 1: Wednesday is outside auto_agree: a signed decline, the offer standing; Thursday is inside: agreed
            out = tool(ds.ard_counter, "Brackwillow Desk Supply", delivery_days=1)
            assert "Brackwillow Desk Supply declined your counter, signed. Its offer still stands:" in out
            assert "Why:" not in out  # the shop says only that it declined (actionstate#2167)
            out = tool(ds.ard_counter, "Brackwillow Desk Supply", delivery_days=2)
            assert "Brackwillow Desk Supply agreed:" in out and "delivery (days) 2" in out and "sealed terms file" in out
            assert ("It agreed on your record: 7 deals as buyer on record in the last 3 months, paid or not, no disputes lost "
                    "(sample history, backfilled by the demo operator).") in out  # Sherlock2 on #1920
            n_dialogs = len(shown)
            out = watch("tallbrook", lambda o: "agreed with Becket" in o)
            assert len(shown) == n_dialogs  # Brackwillow Desk Supply never asks its owner mid-deal
            assert "declined Becket's counter" in out and "agreed with Becket" in out and "citing the sealed terms file" in out
            answers[:] = ["yes"]
            out = tool(ds.ard_pay, "Brackwillow Desk Supply")
            assert "Brackwillow Desk Supply's delivery record says it shipped 1 of 1 dock." in out, out
            assert "· refundable ·" in shown[-1][1] and "not refundable" not in shown[-1][1]  # 30-day returns
            # Becket named the dock and the 2-day delivery himself, sealed as his: only Brackwillow Desk Supply's returns are a pick
            assert "I have no record that you named return days 30." in shown[-1][1], shown[-1][1]  # Brackwillow Desk Supply set it
            assert "I picked" not in shown[-1][1]
            assert "delivery days 2" not in shown[-1][1] and "named USB4 laptop dock" not in shown[-1][1]
            # the pivot: the used laptop from Marlowick; Becket counters past the file; the owner says no, then yes.
            # A person takes the cadence's minute before Run 8: Becket's card then counts Run 7's purchase as well (from
            # the cadence's next checkpoint, not an on-demand stamp), and says how many of its 8 are the sample ones
            # (#1920's hand run at 819a3a32)
            becket, until = pt.Party(home, "becket"), time.monotonic() + 90
            while flow.read_card(becket.card_bundle(shared=True))[0]["roles"]["bought"] < 8:
                assert time.monotonic() < until, "Becket's card never counted Run 7's purchase"
                becket.tick()
                time.sleep(5)
            live = "deals 8, as buyer 8, disputes lost 0 (7 of those 8 deals as buyer are sample history, backfilled by the demo operator)"
            said = "I saw Marlowick Refurb sells used ones. Ask it for its offer on the used laptop."
            assert "Pass the person's words" in tool(ds.ard_ask_offer, "Marlowick", "laptop-x1-used")  # not the dock's
            out = tool(ds.ard_ask_offer, "Marlowick", "laptop-x1-used", said)
            assert "Marlowick Refurb offers: price 8,490 msat" in out and "battery at least (%) 85" in out
            assert f"It read the buyer's History card: {live}." in out, out
            assert "asking its owner" in tool(ds.ard_counter, "Marlowick", warranty_days=90, battery_min_pct=90)
            answers[:] = ["no"]
            out = watch("sparrow", lambda o: "Your shop declined the counter" in o)
            title, text = shown[-1]
            assert title == "Becket's counter" and f"Becket's History card shows: {live}." in text
            assert "battery at least (%) 85 → 90; warranty (days) 30 → 90" in text and "Your shop declined the counter" in out
            out = tool(ds.ard_counter_answer, "Marlowick")
            assert "Marlowick Refurb declined your counter, signed. Its offer still stands:" in out and "warranty (days) 30" in out
            assert "asking its owner" in tool(ds.ard_counter, "Marlowick", warranty_days=90, battery_min_pct=90)
            answers[:] = ["yes"]
            out = watch("sparrow", lambda o: "your shop sent its signed counter" in o)
            assert "your shop sent its signed counter" in out
            out = tool(ds.ard_counter_answer, "Marlowick")
            assert "Marlowick Refurb offers:" in out and "warranty (days) 90" in out and "battery at least (%) 88" in out
            out = tool(ds.ard_accept, "Marlowick")
            assert "Marlowick Refurb agreed:" in out and "Both sides signed the agreement." in out
            assert "already agreed" in tool(ds.ard_accept, "Marlowick")  # the offer is taken exactly once
            answers[:] = ["yes"]
            out = tool(ds.ard_pay, "Marlowick")
            # the 7-day limit counts the run's own two payments, 9,990 of 10,000, never the operator's backfilled sample
            # purchases (#1818's run read 16,990 msat: 1,500 + 8,490 + 7 backfilled at 1,000, over this limit)
            assert "7-day limit" not in shown[-1][1] and "· refundable ·" in shown[-1][1], shown[-1]
            # the battery floor his agent accepted in Marlowick's counter is said so (#3660)
            assert "you asked for 90; the seller's counter, which your agent accepted, says 88" in shown[-1][1], shown[-1]
            assert "Marlowick Refurb's delivery record says it shipped 1 used laptop, battery at 91%." in out, out
            out = watch("sparrow", lambda o: "shipped to the buyer" in o)
            assert "shipped to the buyer: 1 used laptop, battery at 91%" in out
            # Act 2's claim: the owner accepts, the shop signs not met, and the adjudicator rules on that statement
            assert "warranty claim sent" in tool(ds.ard_claim_warranty, "Marlowick", 70)
            answers[:] = ["yes"]
            # the claim's dialog can come a tick before the dispute's line in the log: watch until both have shown
            out = watch("sparrow", lambda o: "your shop signed that the warranty was not met" in o
                        and "disputed the battery warranty" in o)
            assert shown[-1][0] == "Becket's warranty claim" and "You shipped it at 91%" in shown[-1][1]
            assert "disputed the battery warranty" in out and "your shop signed that the warranty was not met" in out
            mp.setattr(ds, "ROLE", "adjudicator")
            import adjudicator as adj

            # The case says to ask again until the ruling has gone out to both parties. The product may take this long: the
            # window's loop rules once both sides' answers are in, or RULE_AFTER_S after asking with the one that came (a
            # side answers only after its own stamp's checkpoint), then sends the ruling after the ruling's stamp's next
            # scheduled checkpoint, waited for one cadence interval and Adjudicator.stamp's own seconds more. ASK_EVERY_S and
            # CASE_WAIT_S cover the loop's next round and the sealing and sending themselves (#3772).
            allowed = adj.RULE_AFTER_S + pt.CADENCE_S + (inspect.signature(adj.Adjudicator.stamp).parameters["seconds"].default
                                                         + ds.ASK_EVERY_S + ds.CASE_WAIT_S)
            stop = time.monotonic() + allowed
            while "Sent to both parties" not in (out := tool(ds.ard_case)) and time.monotonic() < stop:
                time.sleep(2)
            assert "the battery warranty: disputed by Becket" in out
            assert "Ruled without a person: Marlowick Refurb stated in its own signed record that the battery warranty was not met." in out
            assert "Sent to both parties" in out
            assert "Against Marlowick Refurb. It orders Marlowick Refurb to make a repair by " in out  # script v6 run 11
            ruled = [c["ruling"] for c in adj.Adjudicator(home).cases() if c["ruling"]]
            assert len(ruled) == 1 and ruled[0]["remedy"]["kind"] == "repair"
            sealed = _find(json.loads(Path(ruled[0]["file"]).read_text()), "remedy")  # the signed ruling's own remedy
            assert sealed["kind"] == "repair", sealed
            import screens

            # the signed due time is 14 days after the ruling was decided, and both windows show that same time
            shown_due = screens.local_time(sealed["due"], date=True)
            assert f"It orders Marlowick Refurb to make a repair by {shown_due}." in out
            ruled_deal = next(c["deal_id"] for c in adj.Adjudicator(home).cases() if c["ruling"])
            decided = adj.decision(home, ruled_deal)["decided_at"]  # the decision the due time counts from
            assert adj.epoch(sealed["due"]) - adj.epoch(decided) == adj.REMEDY_DAYS * 86400, (sealed, decided)
            mp.setattr(ds, "ROLE", "sparrow")
            # Marlowick's window watches until its owner types, so its watch says the ruling in full once it is entered
            # (the hand run of #1920 could not stop the watch to ask "What's new?"); its activity says the same
            out = watch("sparrow", lambda got: "It orders you to make a repair by " in got)
            assert "the adjudicator's ruling on deal " in out and "The adjudicator ruled against you" in out, out
            assert f"It orders you to make a repair by {shown_due}." in out, out
            out = window("sparrow", ds.ard_seller_activity)
            assert "The adjudicator ruled against you" in out and f"It orders you to make a repair by {shown_due}." in out, out
            assert screens_no_refund() not in out
            # Act 3, Run 16: the dock goes back on the person's own words, under the real rules that asked at Run 7
            mp.setattr(ds, "ROLE", "becket")
            out = tool(ds.ard_return_item, "Marlowick Refurb", "used", "Used. Return it.")  # two paid items: it asks
            assert "Which one should go back" in out and "return sent" not in out, out
            out = tool(ds.ard_return_item, "Brackwillow Desk Supply", "used", "Used. Return it.", "The Brackwillow Desk Supply dock.")
            assert "return sent to the seller, as used" in out and "the seller recorded it received" in out, out
            mp.setattr(ds, "ROLE", "tallbrook")
            out = watch("tallbrook", lambda got: "Becket returned the item" in got)
            assert "your shop recorded it received, used" in out, out
            mp.setattr(ds, "ROLE", "becket")
            # Run 17: Brackwillow Desk Supply's offer changes once Becket's card counts the return: a card states its time to the
            # minute, so one taken in the minute the return was stamped does not count it yet
            until = time.monotonic() + 240
            while True:
                time.sleep(10)
                out = tool(ds.ard_ask_offer, "Brackwillow Desk Supply")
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
