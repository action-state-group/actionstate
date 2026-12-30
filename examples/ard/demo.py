#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""The ARD two-seller demo: Maya buys 200 conference badges twice from sellers found through ARD.

    python demo.py seed            # once, before anyone watches: the sample history (15 + 10 deals), under a minute
    python demo.py seed --hosted   # the hosted-sellers path (RUNBOOK-DNS.md, release set-up only): Maya's profile only
    python demo.py run [--rail lightning]
    python demo.py run --hosted    # the hosted-sellers path in this terminal: one deal on the simulated rail, no dispute
                                   # (with ARD_ADJUDICATOR_URL set here and on the sellers: a short delivery is disputed)
    python demo.py reset           # stop the demo's processes, forget the home, clear Goose's recipe trust

Deal 1: Maya picks Kestrelwick Badge Works, the cheaper seller; Kestrelwick's own delivery record says 150 of 200 badges; Maya
disputes; the demo's adjudicator rules against Kestrelwick. Deal 2: Kestrelwick's card counts the lost dispute, Maya's own
records hold the ruling, and Maya buys from Aldermoss Badge Works. The Goose windows run the same story (RUNBOOK.md); this
script runs it in one terminal, each dialog asked at the prompt. The environment each command needs is listed at the
end of --help."""
from __future__ import annotations

import argparse
import os
import json
import sys
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import _paths  # noqa: E402
import envhelp  # noqa: E402
import folders  # noqa: E402
import r1  # noqa: E402

DEFAULT_HOME = folders.HOME_DEFAULT


def resolve_rail(args) -> str:
    """The run's rail: the one named, else ``ucp`` (in dollars, payment simulated): the main run, and the only rail the hosted
    sellers take (evidencebook#2133)."""
    return args.rail or "ucp"


def takes_hosted_sellers(args) -> bool:
    """Whether this command goes to the hosted sellers: ``--hosted``, or, for ``run``, an ``ARD_SELLERS`` left in the shell
    (dnsaid.sellers). They price in dollars, so both take only ``ucp`` (evidencebook#2133)."""
    return args.hosted or (args.command == "run" and os.environ.get("ARD_SELLERS", "").strip().lower() == "hosted")


def parser() -> argparse.ArgumentParser:
    """The command line; its help ends with the environment each command needs. It needs none of the demo's modules."""
    ap = argparse.ArgumentParser(prog="demo.py", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter,
                                 epilog=envhelp.help_text({"seed": "seed", "run": "run", "reset": "reset"}))
    ap.add_argument("command", nargs="?", choices=["seed", "run", "reset"])
    ap.add_argument("--home")
    ap.add_argument("--end-of-run", action="store_true", help="reset only: shutting a run down, so main is not refreshed")
    ap.add_argument("--rail", choices=["ucp", "fake", "lightning", "local"], default=None,
                    help="ucp (the default): the main run, in US dollars, payment simulated; fake, lightning and local are the older msat runs "
                    "(--hosted takes ucp only)")
    ap.add_argument("--auto", action="store_true", help="no pauses; every question answered yes (simulated rail only)")
    ap.add_argument("--hosted", action="store_true", help="the hosted-sellers path (RUNBOOK-DNS.md). seed: make Maya's profile only "
                    "(the hosted sellers' sample history is their own). run: in this terminal, Maya finds "
                    "the sellers through DNS-AID, buys one deal on the simulated rail and the run ends there (no second deal; no dispute "
                    "unless ARD_ADJUDICATOR_URL is set here and on the sellers)")
    return ap


if __name__ == "__main__":
    # Before the setup below, which needs ARD_EVIDENCEBOOK: no command prints the help, a missing variable one
    # message with the export line (no traceback), and reset, which needs none of them, runs here.
    _args = r1.guard(parser().parse_args)
    if _args.command is None:
        parser().print_help()
        r1.say("input")
        sys.exit(2)
    # the rail decides the run's currency (party.CURRENCY, read when the modules load): an ARD_RAIL left in the shell by an earlier
    # run never decides, the flag does
    _args.rail = resolve_rail(_args)
    os.environ["ARD_RAIL"] = _args.rail
    if _args.command in ("seed", "run") and takes_hosted_sellers(_args) and _args.rail != "ucp":  # before the environment's gaps: a rail it never takes
        import wording  # noqa: E402

        print(wording.HOSTED_DOLLARS_ONLY)
        r1.say("input")
        sys.exit(2)
    if _gap := envhelp.message(_args.command, _args.rail):
        r1.say("not_set_up")
        sys.exit(_gap + "\n(demo.py --help lists every variable.)")
    if _args.command == "reset":
        import reset  # noqa: E402

        sys.exit(r1.guard(lambda: reset.main((["--home", _args.home] if _args.home else []) + (["--end-of-run"] if _args.end_of_run else [])), "refused"))

_paths.setup()

import adjudicator as adj  # noqa: E402
import ard  # noqa: E402
import buyer  # noqa: E402
import finder  # noqa: E402
import flow  # noqa: E402
import link  # noqa: E402
import hf_search  # noqa: E402
import pack as packs  # noqa: E402
import pages  # noqa: E402
import party as pt  # noqa: E402
import pay  # noqa: E402
import screens  # noqa: E402
import wording  # noqa: E402
import seed as seeding  # noqa: E402
import stage  # noqa: E402
from cast import ASK, BUYER, FULL_SHIP, SELLERS  # noqa: E402


def rule(title: str) -> None:
    print(f"\n── {title} " + "─" * max(4, 70 - len(title)))


class Stopped(Exception):
    """A refused payment ends the terminal run: its sentence is already printed (#1050)."""


class Script:
    """The whole story in one process: the stage, both sellers' agents, Maya's steps and the adjudicator's."""

    def __init__(self, home: Path, rail: pay.Rail, auto: bool, real: bool, hosted: bool = False, dns=None):
        self.home, self.rail, self.auto, self.real, self.hosted = home, rail, auto, real, hosted
        self.dns = dns  # the hosted run's DNS decision, taken before the stage started (finder.decide)
        # on the hosted path the sellers run elsewhere (Cloud Run): no seller agent is started on this Mac. The stage stays: it serves the
        # catalog stand-in that discovery checks each listing against, and the demo's adjudicator files.
        self.stage = stage.Stage(home)
        self.agents = {} if hosted else {n: flow.SellerAgent(home, n) for n in SELLERS}
        self.maya = pt.Party(home, BUYER)
        finder.attach(home, self.maya)
        self.adjudicator = adj.Adjudicator(home)
        self.pack = packs.starting()
        self.entries: list[dict] = []
        self.keys: dict[str, str] = {}

    def close(self, wait: bool = True) -> None:
        """Stop the run. With ``wait``, first wait for a ruling stamp still being asked for in the background
        (adjudicator.LATER, #307), so the ruling with its stamp reaches both parties and Maya enters it; an
        interrupted run (Ctrl-C) does not wait, and a second Ctrl-C during the wait stops it too."""
        try:
            pending = [t for t in adj.LATER if t.is_alive()] if wait else []
            if pending:
                print(f"waiting up to {adj.LATER_S // 60} minutes for {pt.WITNESS_NAME} to stamp the ruling before "
                      "closing (Ctrl-C stops without it)")
                stop = time.monotonic() + adj.LATER_S
                for t in pending:
                    t.join(max(stop - time.monotonic(), 0))
            if wait:  # a ruling sent again with its stamp, now or earlier in the run: each side takes it before stopping
                for deal in buyer.deals_from_notes(self.maya):
                    flow.enter_rulings(self.home, self.maya, "buyer", deal.seller, print)
        except KeyboardInterrupt:
            wait = False
            print("\nstopped without the ruling's stamp")
        finally:
            for a in self.agents.values():  # each seller takes a stamped ruling after its loop stops, not alongside it
                a.stop(take_rulings=wait)
            self.stage.close()

    def ask(self, question: str) -> bool:
        print(f"\n{question}")
        if self.auto:
            print("[--auto: yes]")
            return True
        return input("[y/N] ").strip().lower() in ("y", "yes")

    def answer(self, q: buyer.Question) -> str:
        """The payment question at the terminal, as the dialog shows it: its title, its text (with capsulectl's card
        when the check paused) and its two choices; ``yes`` or ``no`` as typed (Enter is the safe one)."""
        print(f"\n{q.title}\n{q.text}")
        if self.auto:
            print(f"[--auto: {q.yes}]")
            return "yes"
        q.shown = True
        typed = input(f"[{q.yes}: y / {q.no}: N] ").strip().lower()
        return "yes" if typed in ("y", "yes") else "no"

    def countersign(self, deal: buyer.Deal) -> None:
        """The countersign upgrade after deal 2, as Maya's ``ard_countersign`` does it in Goose (RUNBOOK step 16): the
        demo's countersigner (``countersigner.py up``) countersigns Maya's own records of the deal, and the line is her
        receipt's, from capsulectl's report. A refusal says why and changes nothing, as the tool's does."""
        import countersigner as cs
        import receipt

        name = SELLERS[deal.seller]["label"]
        try:
            service = cs.env(Path(os.environ.get("ARD_COUNTERSIGN_DIR") or cs.default_dir(self.home)))
            stamp = self.maya.countersign(deal.deal_id, service)
        except (cs.CountersignerError, pt.Refused) as exc:
            print(f"REFUSED: {exc}")
            return
        print(f"Maya's deal {deal.deal_id[5:13]} with {name}: " + receipt.countersign_line(stamp, "Maya"))

    def pause(self, prompt: str) -> None:
        if not self.auto:
            input(f"\n[{prompt}] ")

    def discover(self) -> None:
        rule("Maya asks her agent")
        print(f"Maya: {ASK}")
        rule("ARD discovery")
        seen = finder.find(self.home, self.maya, d=self.dns)
        self.entries = seen.entries
        if seen.lines:
            print("\n".join("  " + line for line in seen.lines))
        buyer.record_search(self.maya, seen.registry, stage.QUERY, self.entries)
        seen.keep()
        seen.use()
        self.keys = {e["id"]: e["commitment"]["key_id"] for e in self.entries if "commitment" in e}
        for e in self.entries:
            price = screens.msat(e["offer"]["price_msat"]) if "offer" in e else "?"
            print(f"  found: {e['name']:18} {price:>10}   commitment {'verified' if 'commitment' in e else 'REFUSED: ' + e['problem']}")
        if hf_search.enabled():
            print("\n".join(hf_search.report(stage.QUERY)))

    def assess(self, heading: str) -> dict[str, buyer.Assessment]:
        rule(heading)
        made = {}
        self.evidence: dict = {}  # what each assessment was made from, read again at Buy
        for e in self.entries:
            ev = buyer.gather(self.home, self.maya, e, buyer.agreed_deals(self.maya, buyer.deals_from_notes(self.maya)))
            print(f"\n{e['name']}")
            print("\n".join("  " + line for line in screens.check_lines(ev)))
            if ev.card is None:
                continue
            samples, state = pages.hosted_chat_samples(ev.read, e["id"]) if e.get("hosted") else (None, "")
            print(f"  History card: {screens.card_line(ev.card, samples=samples)}")
            own = bool(e.get("hosted")) and "commitment" in e and buyer.has_deal_with(self.maya, e["id"], e["commitment"]["key_id"])
            print(f"  {screens.signed_line(e['name'], e['id'], ev.read is not None and ev.read.witness_status == 'pass', bool(e.get('hosted')), own, counted=samples is not None, listed=not ev.dealt, samples=state)}")
            a = buyer.assess(self.maya, ev, self.keys[e["id"]], e["offer"]["price_msat"], self.pack)
            made[e["id"]], self.evidence[e["id"]] = a, ev
            ceiling = self.pack.ceiling_msat(a.tier) if a.tier else None
            print(f"  assessment: {screens.decision_line(a, ev, ceiling)}")
        return made

    def buy(self, made: dict[str, buyer.Assessment], key: str) -> buyer.Deal | None:
        a, name = made[key], SELLERS[key]["label"]
        said = f"Pick {name}."  # the terminal run's Maya names the seller herself (#454)
        buyer.seal_pick(self.maya, self.keys[key], a, [m for k, m in made.items() if k != key], said)
        # asked before the pick line, which never sits above a refusal (#757); open_and_pay asks again before paying
        if a.verdict == "GO" and (problem := buyer.hosted_problem(self.home, self.maya, key, self.keys[key])):
            print(f"REFUSED: {problem}")
            return None
        rule(f"Maya picks {name}")
        print(screens.picked_line(name, a.price_msat))
        if a.verdict != "GO":
            print(screens.limit_outcome(a))
            return None
        words = "over Lightning, which moves real money" if self.real else "on the simulated rail: no money moves"

        def ask(q: buyer.Question):
            answer = self.answer(q)
            if answer is True or answer == "yes":
                buyer.assess_again(self.maya, self.evidence.get(key), key, self.keys[key], a.price_msat, self.pack)
            return answer
        try:
            made = buyer.open_and_pay(self.home, self.maya, key, self.keys[key], a, self.adjudicator.named(), self.rail,
                                      f"Pay {name} {screens.msat(a.price_msat)} {words}.", ask, print,
                                      simulated=not self.real, rail_words=words, picked=said)
        except pt.Refused as exc:
            # no agreement came back: not the seller's refusal, so no status word (#1064; as the desktop tool does)
            print(exc if isinstance(exc, buyer.NoAgreement) else f"REFUSED: {exc}")
            raise Stopped from None
        if made is None:
            print("not approved: nothing was sent to the seller and nothing was paid")
            return None
        deal, payment = made
        print(screens.paid_line(payment.invoice_msat, payment.fee_msat, payment.status, self.real))
        observed = buyer.await_delivery(self.home, self.maya, deal)
        self.shipped = buyer.shipped(observed)
        print(screens.delivered_line(name, self.shipped))
        return deal

    def nudge(self, seller: str) -> None:
        """A hosted seller takes its steps in a round a request runs: ask it for what it has, which runs one."""
        if self.hosted:
            link.refresh(BUYER, [seller])

    def card_counts(self, seller: str) -> tuple[int, float]:
        """A hosted seller's card as it serves it now: disputes ruled against it, and the time it is as of."""
        card, as_of, _ = flow.read_card(self.maya.write("card.json", json.loads(link.ard_get(BUYER, seller, f"/cards/{seller}.json"))))
        return card["disputes"]["received"]["by_outcome"]["against"], adj.epoch(as_of["anchor_time"])

    def dispute(self, deal: buyer.Deal) -> bool:
        """False when a hosted dispute did not end with both parties' entries and a card that counts the ruling."""
        before = self.card_counts(deal.seller)[0] if self.hosted else 0
        rule("Maya disputes the delivery")
        buyer.dispute(self.home, self.maya, deal)
        print(screens.DISPUTE_RAISED.format(seller=SELLERS[deal.seller]["label"]))
        rule("The adjudicator")
        print(screens.independence_line())
        print("the adjudicator asks each side for its books; each side's agent answers on its own")
        # Each side answers once the witness takes its stamp, or after ANSWER_WAIT_S without one: wait past that.
        stop = time.time() + adj.ANSWER_WAIT_S + 30
        while True:
            raw = next(c for c in self.adjudicator.gather(5) if c["deal_id"] == deal.deal_id)
            adj.answer_requests(self.home, self.maya, BUYER, "buyer", print)
            self.nudge(deal.seller)
            if len(raw["answers"]) == 2 or time.time() > stop:
                break
        raw = next(c for c in self.adjudicator.cases() if c["deal_id"] == deal.deal_id)  # with an answer sent just now
        if len(raw["answers"]) < 2:
            print(f"only {len(raw['answers'])} of the 2 sides answered in time; the case shows what came")
        # the adjudicator rules on its own, with no question to anyone (evidencebook-skills#416): at once on both answers,
        # or, with one, once RULE_AFTER_S has passed since it asked, on the answers in by then (a late one still counts)
        if len(raw["answers"]) < 2:
            print(f"the adjudicator rules {adj.RULE_AFTER_S // 60} minutes after asking, on the answers in by then")
        stop = adj.epoch(raw["asked_at"]) + adj.RULE_AFTER_S + 30
        while True:
            adj.answer_requests(self.home, self.maya, BUYER, "buyer", print)
            self.adjudicator.rule_decided()
            self.adjudicator.resume()
            self.nudge(deal.seller)
            raw = next(c for c in self.adjudicator.cases() if c["deal_id"] == deal.deal_id)
            if raw["ruling"] or adj.needs_person(raw["decision"], raw["answers"]) or time.time() > stop:
                break
            time.sleep(1)
        names = flow.case_names(raw)
        print("\n".join(flow.case_lines(flow.case_view(raw, names), names)))
        if not raw["ruling"]:
            return False
        if pt.witnessed() and not adj.stamped(self.home, deal.deal_id):
            print(f"Not yet time-stamped: {pt.WITNESS_NAME} did not answer within 12 seconds. Both parties have the "
                  f"ruling without a stamp. This run keeps asking for {adj.LATER_S // 60} minutes and, once stamped, "
                  "sends the ruling to both parties again with its stamp.")
        print("Sent to both parties; each enters it.")
        if self.hosted:
            return hosted_entries(self, deal, before)
        agent = self.agents[deal.seller]
        stop = time.time() + 60
        while time.time() < stop and not (self.maya.notes(flow.RULING_ENTERED) and agent.party.notes(flow.RULING_ENTERED)):
            flow.enter_rulings(self.home, self.maya, "buyer", deal.seller, print)
            time.sleep(1)
        stop = time.time() + 30  # the seller stamps now, so its card counts the ruling (a second stamp, if the deal's
        while time.time() < stop:  # outcome follows the dispute's count by one)
            agent.republish(now=True)
            card, _, _ = flow.read_card(self.home / "stage" / "cards" / f"{deal.seller}.json")
            if card["disputes"]["received"]["by_outcome"]["against"] and card["outcomes"]["did_not_hold"]:
                break
            time.sleep(2)
        return True


def hosted_entries(script: "Script", deal: buyer.Deal, before: int) -> bool:
    """Enter the ruling and wait until the adjudicator holds both parties' books with their entries. The seller is on
    another host: it enters in the rounds these requests run."""
    stop = time.time() + 120
    while True:
        flow.enter_rulings(script.home, script.maya, "buyer", deal.seller, print)
        script.nudge(deal.seller)
        script.adjudicator.gather(1)
        case = next(c for c in script.adjudicator.cases() if c["deal_id"] == deal.deal_id)
        entries = script.adjudicator.entries(case)
        if len(entries) == 2 and all(e.get("state") == "entered" for e in entries):
            print("Both parties entered the ruling.")
            break
        if time.time() > stop:
            print("Not both parties' entries reached the adjudicator in time.")
            return False
        time.sleep(1)
    # the seller's card is as of a whole minute: wait for one that counts the ruling, so the next read of it shows it
    entered = time.time()  # a card as of an earlier time may count another guest's ruling, not this one
    stop = entered + 150
    while time.time() < stop:
        script.nudge(deal.seller)
        against, as_of = script.card_counts(deal.seller)
        if against > before and as_of >= entered:
            return True
        time.sleep(5)
    print("The seller's History card does not count the ruling yet.")
    return False


def cmd_seed(args) -> int:
    home = folders.home(args.home)
    if args.hosted:
        if resolve_rail(args) != "ucp":  # before anything is looked up or made
            print(wording.HOSTED_DOLLARS_ONLY)
            r1.say("input")
            return 2
        os.environ["ARD_SELLERS"] = "hosted"  # as cmd_run: the build check looks the hosted sellers up (dnsaid.sellers)
        if problem := finder.hosted_build_problem():  # before anything is made: a payment would be refused (#566)
            print(problem)
            r1.say("refused")
            return 2
    (seeding.seed_hosted if args.hosted else seeding.seed)(home)
    return 0


def cmd_run(args) -> int:
    args.rail = resolve_rail(args)
    packs.engine(), packs.skills_checkout()
    home = folders.home(args.home)
    os.environ["ARD_HOME"] = str(home)  # the run's buyer log (ucp.exchange) goes to this run's home, not the default one
    seed = "demo.py seed --hosted" if args.hosted else "demo.py seed" + ("" if args.rail == "ucp" else f" --rail {args.rail}")  # the hosted path's seed makes Maya's profile only (#566)
    if not pt.profile_exists(home, BUYER):  # makes nothing: a refused run leaves no folder behind
        print(f"no {'profile for Maya' if args.hosted else 'sample history'} yet: run `python {seed}` first")
        r1.say("not_set_up")
        return 2
    real = args.rail in ("lightning", "local")
    if args.auto and real:
        print("--auto answers every question yes, so it is refused on a rail that moves real money")
        r1.say("input")
        return 2
    failed = ""  # the R1 cause, printed after the run is closed: closing may print lines of its own
    wait = True  # whether closing the stage waits for and takes rulings
    if takes_hosted_sellers(args) and args.rail != "ucp":
        print(wording.HOSTED_DOLLARS_ONLY)
        r1.say("input")
        return 2
    dns = None
    if args.hosted:
        os.environ["ARD_SELLERS"] = "hosted"  # the same internal choice open-windows.py --hosted makes (dnsaid.sellers)
        adj.enable()  # ARD_ADJUDICATOR_URL counts only here: a dispute with a seller on another host
        try:
            dns = finder.decide()  # the run's one lookup: refused on before the stage starts (#992)
            # then, before the stage starts too, a build whose payment the sellers would refuse (#566)
            if problem := finder.no_hosted_sellers(dns) or finder.hosted_build_problem(dns):
                print(problem)
                r1.say("refused")
                return 2
        except KeyboardInterrupt:
            print("\ninterrupted: nothing was started")
            r1.say("other")
            return 130
    try:
        s = Script(home, pay.from_env(args.rail), args.auto, real, hosted=args.hosted, dns=dns)
    except (RuntimeError, OSError) as exc:  # a port the stage needs is taken (another demo on this Mac), not a bug to read a traceback for
        print(f"The demo's local stage could not start ({exc}). Another demo may be using its ports on this Mac: close it "
              "(or run `demo.py reset`), then run this again.")
        r1.say("conflict")
        return 2
    try:
        s.discover()
        s.pause("Enter: read each seller's History card and assess both")
        made = s.assess("Deal 1: History cards and assessment")
        if not made:  # every listing or History card was refused, or none was found: there is no seller to pick (#975)
            print("\nno seller could be assessed: no deal opens and nothing is paid")
            failed = "refused"
            return 2
        s.pause("Enter: Maya picks the cheaper seller")
        cheaper = min(made, key=lambda k: made[k].price_msat)
        deal = s.buy(made, cheaper)
        if args.hosted:  # the guest run ends at the completed deal (hosted sellers refuse disputes, and deal 2 follows from the dispute)
            if deal is not None and adj.public_url() and s.shipped != FULL_SHIP[1]:
                s.pause("Enter: Maya disputes the short delivery")
                if not s.dispute(deal):
                    print("The dispute did not finish in this run.")
                    failed = "other"
                    return 1
                s.assess("After the ruling: History cards read again")
                return 0
            if deal is not None:
                print(buyer.after_delivery(deal.seller, FULL_SHIP[1], hosted=True))  # a hosted seller ships in full (cast.FULL_SHIP)
                buyer.confirm_by_question(home, s.maya, deal, SELLERS[deal.seller]["label"], s.ask, print)
            print(screens.HOSTED_NO_DISPUTE + " This run ends here.")
            return 0
        if deal is not None:
            s.pause("Enter: Maya disputes the short delivery")
            s.dispute(deal)
        s.pause("Enter: deal 2, Maya orders again")
        made = s.assess("Deal 2: History cards and assessment again")
        go = [k for k, a in made.items() if a.verdict == "GO"]
        if go:
            d2 = s.buy(made, go[0])
            if d2 is not None:
                print(buyer.after_delivery(d2.seller, "200 of 200 badges"))
                buyer.confirm_by_question(home, s.maya, d2, SELLERS[d2.seller]["label"], s.ask, print)
                s.pause("Enter: Maya asks for deal 2 to be countersigned")
                s.countersign(d2)
        return 0
    except finder.NoHostedSellers as exc:  # nothing was searched or bought (#980)
        print(exc)
        wait = False  # take no earlier deal's ruling now: one that is refused would end in a traceback
        failed = "refused"
        return 2
    except Stopped:
        wait = False  # as above: no ruling wait after a refusal
        failed = "refused"
        return 2
    except KeyboardInterrupt:
        wait = False
        print(f"\ninterrupted: the deals so far are kept; run `demo.py reset` and `{seed}` to start over")
        failed = "other"
        return 130
    finally:
        s.close(wait=wait)
        if failed:
            r1.say(failed)


def main(argv: list[str] | None = None) -> int:
    ap = parser()
    sys.stdout.reconfigure(line_buffering=True)
    args = ap.parse_args(argv)
    if args.command is None:
        ap.print_help()
        return 2
    return {"seed": cmd_seed, "run": cmd_run}[args.command](args)


if __name__ == "__main__":
    sys.exit(r1.guard(main))
