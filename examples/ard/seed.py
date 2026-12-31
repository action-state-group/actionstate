# SPDX-License-Identifier: Apache-2.0
"""The sample history, made before the demo: each seller's deals with its own sample buyer, as many as
``cast.SAMPLE_DEALS`` says (Aldermoss 15, Kestrelwick 10, #317), each a real x-deal-v1
deal made with capsulectl-deal (offer, admission, intent, agreement, payment legs, delivery, both sides' statements),
naming the demo's adjudicator and Action State's witness like every live deal. No money moves: the payment reference is
a made-up sample one. Every deal holds.

A /3 card counts a deal as held only once its rows are agreed after their contest window (AAC standard-history §11.3),
and capsulectl takes no other clock than the real one. Every sample deal is due, and its window ends, :data:`MAKE_S`
seconds after the seed starts. A statement counts only if its first stamp is inside the window (dealprofile/xdealv1
``carriedStatements``), so each party stamps on demand (``deal tick --now``) once its deals are made, and the seed is done.
A machine too slow or busy for the window makes its sample deals again with a longer one (:func:`seed`, #3801).
A stamp's time is cut to the minute (evidencebook ``shelf_stamp.go``), so a card counts the deals held from the first
stamp in a later minute than the window's end, which each seller's agent takes as it starts (by then almost always
due). The seed is set-up, run before anyone watches."""
from __future__ import annotations

import hashlib
import os
import shutil
import tempfile
import threading
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Callable

import adjudicator as adj
import feeds
import flow
import folders
import party as pt
import screens
from cast import (BACKFILL, BACKFILL_ITEM, BACKFILL_LABEL, BACKFILL_PRICE_MSAT, BACKFILL_SELLER, BUYER, HELD_FROM, SAMPLE_DEALS, SEED_RAIL, SELLERS,
                  sample_buyer, sample_seller)

#: Every sample deal is due, and its contest window ends, this many seconds after the seed starts: room to make all of
#: them and have the witness take their stamp, on a slow witness too. The seed itself ends as soon as the stamps are
#: taken; the cards count the deals held from the first minute after this.
MAKE_S = 120
#: How many windows a seed tries, each twice the one before: :data:`MAKE_S`, then two and four times it (#3801).
WINDOWS = 3
#: How many of a seller's sample deals are made side by side.
STREAMS = 2
#: A sample deal is made only with at least this long left in its window, for the stamp that times it.
MIN_LEFT_S = 20
#: The sample buyer's answer to its own payment check: the demo operator's, for the sample buyer it runs.
SAMPLE_APPROVAL = "Sample deal: the operator approves this payment for the sample buyer it runs. No money moves."
#: What the sample buyer says to return a sample purchase: the demo operator's plain answer, as the writer takes it.
SAMPLE_RETURN = "Used. Return it."


def parties(home: Path) -> dict[str, pt.Party]:
    """Every party's profile, made once: Maya (a person), the sellers and the sample buyer (whose processes act on their
    own, so their checks pin ``builtin:neutral`` materiality), and the adjudicator's key."""
    adj.Adjudicator(home).create()
    # A buyer with a backfilled history (scenario B) is made without the witness, as a seller is, for the same reason
    out = {BUYER: pt.Party(home, BUYER).create("person", witness=False) if BACKFILL else buyer_profile(home)}
    for name in BACKFILL:
        out[sample_seller(name)] = pt.Party(home, sample_seller(name)).create("node", neutral=True, witness=False)
    for name in SELLERS:
        # Made without the witness: each sample deal's agree stamps on its own (capsulectl deal_v1_agree.go), and with a
        # witness every such stamp is one more delivery, one after another, on the seed's path. The seller names the
        # witness once its deals are made (Party.add_witness), so one stamp covering them all is the one it sees.
        # The sample buyers never need it: only the sellers' cards are read.
        out[name] = pt.Party(home, name).create("node", neutral=True, witness=False)
        out[sample_buyer(name)] = pt.Party(home, sample_buyer(name)).create("person", neutral=True, witness=False)
    return out


def buyer_profile(home: Path) -> pt.Party:
    """Maya's profile: the one thing a Maya-only home needs (the hosted path, :func:`seed_hosted`). A new one takes a
    checkpoint at once: ``deal init`` schedules the first at its own five minutes, before the demo's one-minute cadence is
    written, so a purchase right after setup would wait for one in vain (#4159)."""
    maya = pt.Party(home, BUYER)
    if not maya.exists:
        maya.create("person").stamp("routine")
    return maya


def seed_hosted(home: Path, say: Callable[[str], None] = print) -> None:
    """The seed of the hosted-sellers path (RUNBOOK-DNS.md, evidencebook-skills#566): only Maya's profile. The sellers run
    elsewhere with their own sample history, so no seller, sample buyer or sample deal is made here, and no adjudicator key:
    the local stage the hosted run starts makes that (stage.Stage). A later full seed of the same home keeps this profile."""
    home = Path(home).expanduser()
    buyer_profile(home).close()
    say("Maya's profile is made (the hosted sellers bring their own sample history; this seed makes nothing else).")


def sample_deal(buyer: pt.Party, seller: pt.Party, price_msat: int, adjudicator: dict, window_end: int,
                item: str = "", words: str = "sample deal", returned: bool = False, window_s: int = MAKE_S) -> str:
    """One sample deal, both sides run here, handing each other the files each verb writes. Its rows are due, and their
    window ends, at ``window_end`` (a ``time.time()``). ``item`` is the seller's listing unless given (a backfilled
    purchase's), and ``words`` the buyer's sealed intent. ``returned``: the buyer then returns the item as used and the
    seller records it received, used (one sample history return, both sides recorded: it counts as ``used_both``)."""
    decision, bought = flow.seller_decision(price_msat), flow.sample_buyer_decision(price_msat)
    item = item or SELLERS[seller.name]["item"]
    # how the buyer names the seller in what it seals: a backfilled history's rows are read from it (#2653)
    to = BACKFILL_SELLER if buyer.name in BACKFILL else "the seller"
    left = window_end - int(time.time())  # offer adds it to now, cut to the second: the window ends at window_end
    if left < MIN_LEFT_S:  # no time left to stamp it inside its window: it would never count as held
        raise pt.Refused(f"the sample deals took longer than their window ({window_s} s) allows")
    o = buyer.offer(seller.key_id, item, price_msat, bought["pack"]["digest"], adjudicator,
                    # the operator's sample seller of a backfilled history has no file: it deals under the demo's one
                    # deal terms pack, which every seller's file names
                    SELLERS.get(seller.name, next(iter(SELLERS.values())))["terms_pack"], due_s=left, window_s=left)
    deal_id = o["deal_id"]
    seller.receive(o["file"])
    seller.admit(deal_id, decision)
    seller.intent(deal_id, "sell at the listed price (sample deal)", "service", ["commit"], None, "the buyer")
    buyer.receive(seller.agree(o["offer"])["file"])
    buyer.admit(deal_id, bought)
    intent = buyer.intent(deal_id, words, "purchase", ["pay"], price_msat, to)
    seller.receive(buyer.agree(o["offer"], intent)["file"])
    ref = hashlib.sha256(f"sample payment, no money moved: {deal_id}".encode()).hexdigest()
    check = buyer.check(deal_id, "pay", item, price_msat, to, {"amount_minor": price_msat, "payment_ref": ref})
    if check.get("verdict") != "pass":
        # A payment pauses for a person whatever the materiality predicate says. The sample buyer is the demo
        # operator's own stand-in, so its answer is the operator's, in words that say so.
        buyer.approve(deal_id, check, "proceed", SAMPLE_APPROVAL)
    paid = buyer.pay_leg(deal_id, check["check_id"], rail="simulated")  # the sample history moves no money
    seller.receive(paid)
    buyer.receive(seller.received_leg(deal_id, price_msat, ref, rail="simulated", ref_type=pt.payment_ref_type(paid)))
    commit = seller.check(deal_id, "commit", item, price_msat, "the buyer")
    if not commit.get("proceed"):
        raise pt.Refused(f"the seller's delivery check paused: {commit.get('verdict')}")
    buyer.receive(seller.perform(deal_id, commit["check_id"], "delivered:badges_200_of_200"))
    met = {pt.PAID: "met", pt.DELIVERED: "met"}
    buyer.receive(seller.statement(deal_id, met))
    seller.receive(buyer.statement(deal_id, met))
    if returned:
        sent, record_id = buyer.perform_return(deal_id, "return_used", item, to, SAMPLE_RETURN)
        seller.receive(sent)
        got, _ = seller.perform_return(deal_id, "return_received_used", item, "the buyer", answers=record_id)
        buyer.receive(got)
    return deal_id


def _makers() -> list[str]:
    """The parties that make sample deals: each seller and its sample buyer, and each backfilled buyer (scenario B) and
    its sample seller. Never Maya, and never the adjudicator."""
    return ([n for name in SELLERS for n in (name, sample_buyer(name))]
            + [n for name in BACKFILL for n in (name, sample_seller(name))])


def seed(home: Path, say: Callable[[str], None] = print) -> None:
    """Make each seller's sample deals and have the witness take the one stamp that times them inside their window. A
    seeded home is left as it is; a run cut off part way needs ``demo.py reset`` first (its deals' windows are over).

    A window the machine did not finish in (#3801) is followed by a longer one: the parties that made sample deals are
    made again, with new keys, so the witness sees new logs and no fork. That removes only folders this call made: a
    home that already held one of them is left as it is, and the seed stops."""
    home = Path(home).expanduser()
    fresh = not any((home / n).exists() for n in _makers())  # before parties() makes them
    ps = parties(home)
    named = adj.Adjudicator(home).named()

    for name in SELLERS:  # a home a run has used is not seeded again: its cards count live deals and rulings
        try:
            card, _, _ = flow.read_card(ps[name].card_bundle(shared=True))
        except pt.Refused:
            continue
        if card["outcomes"]["did_not_hold"] or card["disputes"]["received"]["of"] or card["outcomes"]["of"] > SAMPLE_DEALS[name]:
            raise SystemExit(f"{SELLERS[name]['label']}'s card already counts deals of a run ({card['outcomes']['of']} deals, "
                             f"{card['disputes']['received']['of']} disputes): run `demo.py reset`, then `{_seed_word()}`")

    if (home / HELD_FROM).is_file():
        say("already seeded: the sample history is made and stamped")
        return
    for name in _makers():
        if ps[name].deals():
            raise SystemExit(f"{name} has sample deals from a seed that did not finish: their windows are over, so they "
                             f"can never count as held. Run `demo.py reset`, then `{_seed_word()}`")
    if os.environ.get("ARD_WITNESS") == "local" and (why := _local_witness_refusal()):
        raise SystemExit(f"seed stopped before any sample deal was made: {why}.")
    started = time.monotonic()
    for attempt in range(1, WINDOWS + 1):
        window_s = MAKE_S * 2 ** (attempt - 1)
        window_end, errors, ran_out = _make_history(ps, named, window_s, say)
        if not errors:
            break
        if not (ran_out and fresh and attempt < WINDOWS):
            again = "Start over with the RUNBOOK's step 3, then step 4:"
            if ran_out and attempt == WINDOWS:  # one more try the same way ends the same way: say what was tried
                tried = [MAKE_S * 2 ** i for i in range(WINDOWS)]
                again = (f"This was tried {WINDOWS} times, allowing {', '.join(map(str, tried[:-1]))} and {tried[-1]} s. "
                         "If this machine was busy with other work, stop that work, then start over with the RUNBOOK's "
                         "step 3, then step 4:")
            raise SystemExit("seed stopped: " + "; ".join(errors) + f"\n{again}\n  "
                             + folders.retype(RESET_COMMAND) + "\n  " + folders.retype(seed_command(os.environ.get("ARD_RAIL", "ucp"))))
        say(f"the sample deals did not finish within {window_s} s on this machine: making them again, allowing "
            f"{2 * window_s} s")
        for p in ps.values():
            p.close()
        feeds.drop_parties(home, _makers())  # first: cut off here, the folders' deals still refuse the next run
        for n in _makers():
            shutil.rmtree(home / n)
        ps = parties(home)
    (home / SEED_RAIL).write_text(os.environ.get("ARD_RAIL", "ucp"))  # before HELD_FROM, which marks the seed as finished
    (home / HELD_FROM).write_text(str(_floor_minute(window_end) + 60))
    say(sample_made_line(time.monotonic() - started, _floor_minute(window_end) + 60))
    for p in ps.values():
        p.close()


def _local_witness_refusal() -> str:
    """Whether the run's local witness refuses a first checkpoint, asked with a throwaway profile before the minutes the sample
    deals take (actionstate#4171); "" when it takes it or is only slow."""
    with tempfile.TemporaryDirectory(prefix="ard-first-stamp-") as d:
        p = pt.Party(Path(d), "first-stamp").create("node", neutral=True)
        try:
            return pt.refused_for_good(p.stamp())
        finally:
            p.close()


def _make_history(ps: dict[str, pt.Party], named: dict, window_s: int,
                  say: Callable[[str], None]) -> tuple[int, list[str], bool]:
    """One try at every sample deal and the stamps that time them, inside a window of ``window_s`` seconds: the window's
    end, what failed (nothing: every history is made and stamped), and whether every failure came as the window ran out
    (one earlier than that is not the machine's speed)."""
    errors: list[str] = []
    early: list[str] = []  # failures with time still left in the window
    # Whole seconds: each deal's terms state this exact time (party._iso writes whole seconds), so the check below and
    # every deal's window end are the same instant.
    window_end = int(time.time()) + window_s

    def fail(message: str, slow: bool = True) -> None:
        """``slow`` False: a failure no longer window would mend, whenever it comes."""
        errors.append(message)
        if not slow or time.time() < window_end - MIN_LEFT_S:
            early.append(message)

    finished: set[str] = set()  # a seller is done only when its worker says so: any other way out is a failure

    # Each history: who stamps it, the buyer and seller of its deals, how many, at what price, for what, in whose words.
    # A seller's sample deals are stamped by the seller; a buyer's backfilled purchases by that buyer (scenario B).
    histories = {name: (ps[name], ps[sample_buyer(name)], ps[name], SAMPLE_DEALS[name], SELLERS[name]["price_msat"], "",
                        "sample deal") for name in SELLERS}
    histories |= {name: (ps[name], ps[name], ps[sample_seller(name)], n, BACKFILL_PRICE_MSAT, BACKFILL_ITEM, BACKFILL_LABEL)
                  for name, n in BACKFILL.items()}

    def run(name: str) -> None:
        stamper, buyer, seller, count, price, item, words = histories[name]

        def stream(k: int) -> None:
            for i in range(k, count, STREAMS):
                try:
                    # one of a backfilled buyer's purchases was returned used, both sides recorded (Act 3's first return)
                    sample_deal(buyer, seller, price, named, window_end, item, words, returned=name in BACKFILL and i == 0,
                                window_s=window_s)
                except Exception as exc:
                    fail(f"{name}: sample deal {i + 1}: {exc}")
                    return
        # Deals made side by side: each verb runs alone on its party's store (Party's lock), so while the seller seals a
        # step of one deal, the buyer seals a step of another.
        streams = [threading.Thread(target=stream, args=(k,)) for k in range(STREAMS)]
        for t in streams:
            t.start()
        for t in streams:
            t.join()
        if any(e.startswith(f"{name}:") for e in errors):
            return
        # One witnessed stamp times every statement of these deals. A statement's time is when the witness received the
        # stamp that covers it, so it must reach the witness before the window ends; one the witness did not take (it
        # answers slowly or with an error under load) is taken again. The sample buyer stamps nothing: the seller's stamp
        # covers the buyer's statements it holds.
        try:
            stamper.add_witness()
        except Exception as exc:
            fail(f"{name}: {exc}")
            return
        wait = pt.StampWait()
        while True:
            try:
                got = stamper.stamp()
            except pt.Refused as exc:
                got = {"error": str(exc)}
            # Taken before the window ends: the witness's receipt time is before this check. Any stamp of this wait the
            # witness took covers every sample record (party.StampWait); one it answered with an error stays pending
            # and goes with a later tick.
            if wait.add(got) and time.time() < window_end:
                finished.add(name)
                return
            if why := pt.refused_for_good(got):
                fail(f"{name}: {why}", slow=False)
                return
            if time.time() > window_end - 5:
                fail(f"{name}: its sample deals were not stamped by the witness within their window ({window_s} s): "
                              f"{_why(got)}")
                return
            time.sleep(1)

    say("making the sample deals: " + ", ".join(f"{n} {histories[n][3]}" for n in histories))
    threads = [threading.Thread(target=run, args=(n,)) for n in histories]
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    if errors or finished != set(histories):
        silent = [f"{n}: its sample deals did not finish" for n in histories if n not in finished and
                  not any(e.startswith(f"{n}:") for e in errors)]
        errors += silent
        early += silent  # a thread that died without saying why: not known to be the window's doing
    return window_end, errors, bool(errors) and not early


#: The RUNBOOK's step 3 and step 4 commands, as written there, for a seed that stopped part way.
RESET_COMMAND = "osascript -e 'quit app \"Goose\"'; (cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py reset)"
SEED_COMMAND = "(cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py seed)"


def _seed_word() -> str:
    """``demo.py seed`` as this run types it: a rail other than the default is named, so the retry makes the same history."""
    rail = os.environ.get("ARD_RAIL", "ucp")
    return "demo.py seed" if rail == "ucp" else f"demo.py seed --rail {rail}"


def seed_command(rail: str) -> str:
    """``SEED_COMMAND`` for the run's rail: the main run (``ucp``) is the plain command; another rail names itself, so a retry seeds
    the history the windows will read."""
    return SEED_COMMAND if rail == "ucp" else SEED_COMMAND.replace("demo.py seed)", f"demo.py seed --rail {rail})")


def _why(got: dict) -> str:
    """What the witness answered, in one short line: its own words for an error, never the raw reply."""
    reason = str(got.get("error") or got.get("message") or "").strip().splitlines()
    return (reason[0][:160] if reason else "it took no stamp")


def sample_made_line(took_s: float, held_from: float) -> str:
    """The line a person reads once the sample deals are made. The time is the first stamp after the deals' contest
    windows end, a minute or two ahead of the clock; a seller's agent waits for it before it publishes its card
    (``flow.SellerAgent.wait_sample_held``). It names no "windows": the same command opens the Goose windows
    (evidencebook-skills#518)."""
    when = screens.local_time(datetime.fromtimestamp(held_from, timezone.utc).isoformat())  # the viewer's form (#1783)
    return (f"Sample history made in {took_s:.0f} s. Each seller's card counts it from {when}; a seller "
            f"window opened before then waits until {when} to publish its card.")


def _floor_minute(at: float) -> int:
    """The start of the minute ``at`` falls in: a stamp's time (evidencebook ``shelf_stamp.go``, cut to the minute)."""
    return int(at) // 60 * 60
