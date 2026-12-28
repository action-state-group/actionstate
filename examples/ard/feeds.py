# SPDX-License-Identifier: Apache-2.0
"""What the testbed's roles without an agent saw, for their own screens (evidencebook-skills#382).

The witness and the payment rail run no agent and keep no book of the demo's, so their screens are fed from where the
demo already knows the facts: each stamp a party sends the witness (:meth:`party.Party.tick` and ``stamp``, from
capsulectl's own ``deal tick`` output), and each invoice and payment where Maya's agent pays (:func:`buyer.open_and_pay`,
which knows who pays whom). Each event is one JSON line in ``<home>/feeds/<role>.jsonl``; ``demo.py watch <role>``
prints them in plain words as they come. A feed never holds a record's content, a payment preimage or a key: the
witness's line carries only what the witness receives (a stamp's number and size, never a record), the rail's only the
amount, who pays whom, and a payment reference cut short. Writing a feed never fails the step it reports."""
from __future__ import annotations

import json
import os
import subprocess
import time
from dataclasses import dataclass
from datetime import datetime, timezone
from pathlib import Path
from typing import Callable, Iterator

ROLES = ("witness", "rail", "catalog", "countersigner")


def path(home: Path, role: str) -> Path:
    return Path(home).expanduser() / "feeds" / f"{role}.jsonl"


def _append(home: Path, role: str, event: dict) -> None:
    try:
        f = path(home, role)
        f.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        with open(f, "a") as fh:
            fh.write(json.dumps({"at": datetime.now(timezone.utc).isoformat(timespec="seconds"), **event}) + "\n")
    except Exception:  # noqa: BLE001 - a screen's feed is never worth failing the deal step it reports
        pass


def drop_parties(home: Path, parties: list[str]) -> None:
    """Take these parties' lines out of the witness screen's feed: the seed makes them again, with new keys (#3801)."""
    f = path(home, "witness")
    if not f.is_file():
        return
    kept = []
    for line in f.read_text().splitlines(keepends=True):
        try:
            if json.loads(line).get("party") in parties:
                continue
        except (ValueError, AttributeError):
            pass  # a line that is no event is the reader's to judge
        kept.append(line)
    f.write_text("".join(kept))


def stamp(home: Path, party: str, witness: str, tick: dict, kind: str = "routine", every: str = "") -> None:
    """One ``deal tick`` a party ran, as capsulectl reports it: the stamp it cut, if any, and each stamp it delivered to
    the witness or still has waiting, each by its checkpoint's size and, where capsulectl names it, its number.
    ``kind`` is why the tick ran: ``routine`` for the cadence's poll, ``deal`` for a stamp a deal step asked for;
    ``every`` is the cadence's interval (``1m``), for the routine line. A tick that cut nothing, delivered nothing and
    has nothing waiting says nothing about the witness, so it is left out; one with stamps waiting is kept, since it can
    be the first report of a stamp cut inside ``deal agree`` or ``deal ruling``, or the first try at sending one."""
    if tick.get("witness") == "not_configured" or "error" in tick:
        return
    delivered, pending = tick.get("delivered") or [], tick.get("pending") or []
    ticked = tick.get("state") == "ticked"
    if not ticked and not delivered and not pending:
        return
    numbers = _numbers(tick)
    _append(home, "witness", {
        "party": party, "witness": witness, "kind": kind, "every": every,
        "cut": {"no": tick.get("tick"), "size": tick.get("checkpoint")} if ticked else None,
        "delivered": [{"size": s, "no": numbers.get(s)} for s in delivered if isinstance(s, int)],
        "pending": [{"size": p["checkpoint"], "no": numbers.get(p["checkpoint"]), "tried": not p.get("not_tried_this_run")}
                    for p in pending if isinstance(p, dict) and isinstance(p.get("checkpoint"), int)]})


def _numbers(tick: dict) -> dict[int, int]:
    """Each delivered or pending checkpoint's stamp number, by its size, as ``deal tick`` reports it: ``delivered_ticks``
    (``{"checkpoint": size, "tick": N}`` for each delivered size) and the ``tick`` of each ``pending`` row
    (evidencebook#1083). A capsulectl without them (v0.1.1) gives none, and the demo never works a number out from the
    sizes: the cadence's numbering is capsulectl's alone."""
    out: dict[int, int] = {}
    for row in [*(tick.get("delivered_ticks") or []), *(tick.get("pending") or [])]:
        if isinstance(row, dict) and isinstance(row.get("checkpoint"), int) and isinstance(row.get("tick"), int):
            out[row["checkpoint"]] = row["tick"]
    return out


def payment(home: Path, kind: str, payer: str, payee: str, amount_msat: int, reference: str, rail: str) -> None:
    """One step on the rail: ``invoice`` (the payee's invoice for the amount), ``paid``, ``sent`` (not confirmed yet) or
    ``not_paid``."""
    _append(home, "rail", {"kind": kind, "payer": payer, "payee": payee, "amount_msat": amount_msat,
                           "reference": reference[:12], "rail": rail})


def countersigned(home: Path, party: str, deal_id: str, stamp: dict) -> None:
    """One countersign upgrade a party asked for: what capsulectl's report says the countersigner signed (the rung, how
    far into the party's records), never a record, a digest or a payment's detail."""
    _append(home, "countersigner", {"party": party, "deal": deal_id[5:13], "rung": stamp.get("rung"),
                                    "finding": stamp.get("finding"), "through": stamp.get("through_step"),
                                    "steps": stamp.get("steps")})


def catalog_read(home: Path, seller: str, product: str) -> None:
    """One read of a seller's product from the catalog stand-in (a buyer's agent checking a listing)."""
    _append(home, "catalog", {"kind": "read", "seller": seller, "product": product})


def _dollar_run() -> bool:
    """Whether this is the dollar run (``ARD_RAIL=ucp``, evidencebook#2027). Read from the environment: these monitors run
    without the demo's modules (``ARD_EVIDENCEBOOK`` unset), so they never import ``party``."""
    return os.environ.get("ARD_RAIL") == "ucp"


#: The viewer's own command for the words a host prints (capsule-viewer#845); setup.sh installs it under ~/ard-demo.
def viewer_words() -> Path:
    """Where that command is: ``ARD_VIEWER_WORDS``, else the folder setup.sh installs it into (``ARD_DEMO_DIR``)."""
    demo = Path(os.environ.get("ARD_DEMO_DIR", "~/ard-demo")).expanduser()  # the folder setup.sh installs into (reset.py, pages.py read it too)
    return Path(os.environ.get("ARD_VIEWER_WORDS") or demo / "viewer-words" / "node_modules" / ".bin" / "capsule-viewer-words")


#: The first capsule-viewer release whose words command has ``text`` and ``amount --value``, which this demo calls
#: (evidencebook#1783).
VIEWER_NEEDS = "0.45.0"


def old_viewer() -> str:
    """Why an installed words command is too old for this demo, or "" when it is not one setup.sh installed from an older
    release (a build from a checkout is named by its commit, not by a version, and is taken as it is)."""
    command = viewer_words()
    if len(command.parents) < 3:
        return ""
    prefix = command.parents[2]  # <prefix>/node_modules/.bin/capsule-viewer-words
    if (prefix / "built-from").exists():
        return ""
    try:
        have = json.loads((prefix / "node_modules/@action-state-group/capsule-viewer/package.json").read_text())["version"]
        release, dash, _ = have.partition("-")  # 0.45.0-rc.1 comes before 0.45.0
        older = ([int(x) for x in release.split(".")], not dash) < ([int(x) for x in VIEWER_NEEDS.split(".")], True)
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        return ""
    return f"this demo needs capsule-viewer {VIEWER_NEEDS} or later and {have} is installed: run setup.sh again" if older else ""


_VIEWER_SAID: dict[tuple[str, ...], str] = {}  # one run of the command per distinct ask in this process (evidencebook#1783)


def _no_home(text: str) -> str:
    """``text`` with the user's home folder written as ``~``: a line on a shared screen never names the Mac user (#2181)."""
    return text.replace(str(Path.home()), "~")


def viewer_says(what: str, *args: str, keep: bool = True) -> str:
    """What the viewer's words command prints for ``args`` (``capsule-viewer-words ARGS``), the demo keeping no copy of it
    (evidencebook#1780, #1783). ``what`` names the line in a failure ("the card's counts"). A command that is missing or
    fails shows its failure in the line's place; the line is never left out. Only a printed answer is kept: the same ask is
    one run of the command per process, a failure is tried again."""
    done_before = _VIEWER_SAID.get(args)  # ``keep=False``: the arguments name files whose bytes change
    if keep and done_before is not None:
        return done_before
    try:
        done = subprocess.run([str(viewer_words()), *args], capture_output=True, text=True, errors="replace",
                              timeout=30, check=False)
    except (OSError, subprocess.SubprocessError) as exc:
        return f"The viewer's words command could not run ({_no_home(str(exc))}), so {what} cannot be shown."
    if done.returncode != 0 or not done.stdout.strip():
        why = [old_viewer()] if old_viewer() else (done.stderr or done.stdout).strip().splitlines()[:1] or [f"exit {done.returncode}"]
        return f"The viewer's words command failed ({_no_home(why[0])}), so {what} cannot be shown."
    if keep:
        _VIEWER_SAID[args] = done.stdout.strip()
    return done.stdout.strip()


#: The figures this agent has met (the sellers' prices and the person's limits, typed or set), whose unit every bitcoin
#: amount it says takes (evidencebook#1783).
_PURCHASE: tuple[int, ...] = ()


def count_in(*figures: int) -> None:
    """Say every later amount in the unit ``figures`` take together with it and with the earlier ones: they are never
    dropped, a later search included, so the unit the person met never changes back."""
    global _PURCHASE
    _PURCHASE = tuple(dict.fromkeys((*_PURCHASE, *figures)))


def dollars(cents: int) -> str:
    """US cents as a person reads them, the viewer's words (``$10.00``)."""
    return viewer_says(f"the amount of {cents:,} US cents", "amount", "--value", str(cents), "--code", "USD", "--scale", "2")


def money(minor: int) -> str:
    """An amount for a person to read, in the viewer's words: bitcoin (``1 sat``, ``1,500 msat``) or, on the dollar run,
    :func:`dollars` for cents."""
    if _dollar_run():
        return dollars(minor)
    if _PURCHASE:
        return amounts(minor)[0]
    return viewer_says(f"the amount of {minor:,} msat", "amount", "--msat", str(minor))


def amounts(*minors: int) -> list[str]:
    """Bitcoin amounts one line compares, each as a person reads it, all in one unit: the viewer's rule
    (``capsule-viewer-words amount --msat A --msat B``), in the unit of the figures met too (:func:`count_in`). On the
    dollar run each is :func:`money`'s."""
    if _dollar_run():
        return [money(m) for m in minors]
    what = "the amounts of " + " and ".join(f"{m:,} msat" for m in minors)
    compared = (*minors, *_PURCHASE)
    args = ("amount", *(a for m in compared for a in ("--msat", str(m))))
    said = viewer_says(what, *args).split("\n")
    if len(said) != len(compared):  # a failure, one sentence: it stands in each amount's place
        why = said[0] if said[0].startswith("The viewer's words") else f"The viewer's words command printed {len(said)} lines, so {what} cannot be shown."
        _VIEWER_SAID.pop(args, None)  # not an answer: the next ask runs the command again
        return [why] * len(minors)
    return said[:len(minors)]


def catalog_lines(products: dict[str, dict[str, dict]], label: Callable[[str], str]) -> list[str]:
    """What the catalog stand-in lists: each seller's products, titles and prices. On the dollar run the price is the seller's
    own UCP catalog price in cents (the one place a dollar price is written), not the stand-in file's msat."""
    def price(seller: str, pid: str, p: dict) -> int:
        if not _dollar_run():
            return p["price_msat"]
        from ucp import catalog as ucp_catalog

        return ucp_catalog.demo_catalogs()[seller].variant(pid)["price_cents"]

    return [f"  {label(seller)}: product {pid}, {p['title']}, {money(price(seller, pid, p))}"
            for seller, items in products.items() for pid, p in items.items()]


@dataclass
class Hash:
    """One stamp of a party's book as the witness's screen tells it: its number (None when the feed cannot tell it),
    why it was cut, and what became of it."""
    party: str
    witness: str
    size: int
    no: int | None = None
    kind: str = "deal"  # a size no tick of the feed cut was cut inside `deal agree` or `deal ruling`: a deal's stamp
    seen: str = ""  # when the feed first reported it
    taken: str = ""  # when the witness time-stamped it, "" while it has not
    tried: bool = False  # sent at least once while it waits
    every: str = ""  # the cadence's interval, as the party reported it


def witness_hashes(events: list[dict]) -> list[Hash]:
    """Every stamp the witness feed reports, each party's in the order they were cut (checkpoint sizes only grow). A
    stamp's number is the one capsulectl gave it (the tick that cut it, or the tick that delivered it or has it
    waiting); a stamp cut inside ``deal agree`` or ``deal ruling`` that no report numbers keeps none. This reads the
    whole feed, so the order its lines were written in changes nothing."""
    by_party: dict[str, dict[int, Hash]] = {}
    for e in events:
        if "party" not in e or not isinstance(e.get("delivered"), list):
            continue  # a line of the feed's earlier shape (before #458): it names no checkpoint by size
        seen = by_party.setdefault(e["party"], {})

        def get(size: int, no: int | None) -> Hash:
            h = seen.get(size)
            if h is None:
                h = seen[size] = Hash(e["party"], e["witness"], size, seen=e["at"])
            h.seen = min(h.seen, e["at"])
            h.every = e.get("every") or h.every
            if no is not None:
                h.no = no
            return h

        cut = e.get("cut") or {}
        if isinstance(cut.get("size"), int):
            get(cut["size"], cut.get("no") if isinstance(cut.get("no"), int) else None).kind = e.get("kind", "routine")
        for d in e["delivered"]:
            h = get(d["size"], d.get("no"))
            h.taken = min(h.taken, e["at"]) if h.taken else e["at"]
        for p in e["pending"]:
            get(p["size"], p.get("no")).tried |= p["tried"]
    return [h for seen in by_party.values() for _, h in sorted(seen.items())]


def _clock(at: str) -> str:
    """A screen line's date and time with its zone ("2026-11-25 12:16:32 CST"), from the demo's one formatter, ``screens.local_time`` (#742). Imported
    here because screens imports party, which imports this module."""
    from screens import local_time
    return local_time(at)


@dataclass
class Line:
    """One line of the witness's screen about one stamp: ``key`` names the stamp (its party and checkpoint size) and
    ``state`` how far it got, so a screen that follows the feed prints it again only when it gets further."""
    key: tuple[str, int]
    state: str  # "waiting" (not sent this run), "sent" (no time-stamp back yet) or "taken"
    at: str
    text: str


def _every(interval: str) -> str:
    """The cadence's interval in words: ``1m`` is "one a minute", ``5m`` "one every 5 minutes"."""
    n = interval[:-1] if interval.endswith("m") else ""
    if n == "1":
        return "one a minute"
    if n.isdigit():
        return f"one every {n} minutes"
    return f"one every {interval}" if interval else "on the cadence"


def _nos(hs: list[Hash]) -> str:
    """Stamp numbers as a reader scans them: "no. 22", "no. 22 to 23", or listed when not one run."""
    nos = [h.no for h in hs]
    if None in nos:
        return ""
    if len(nos) == 1:
        return f"no. {nos[0]}"
    if nos == list(range(nos[0], nos[0] + len(nos))):
        return f"no. {nos[0]} to {nos[-1]}"
    return "no. " + ", ".join(str(n) for n in nos)


def _folded(opening: str, hs: list[Hash], witness: str, backlog: bool = False) -> str:
    """One party's folded stamps as one line. The routine line keeps Sherlock2's words (#458): how many the witness
    time-stamped (the newest's number and time), then how many wait, every stamp not taken counting as waiting. The
    backlog line of stamps cut again while the witness was slow (Sherlock2 on #728) orders its parts by what needs
    attention, stuck first, then waiting, then done, names each part's numbers, puts each hash in exactly one part and
    leaves out a part that is empty."""
    taken = [h for h in hs if h.taken]
    if not backlog:
        line = f"{opening}: {witness} time-stamped "
        if taken:
            last = taken[-1]  # the newest: a party's hashes are in the order they were cut
            line += f"{len(taken)}, the last {'no. ' + str(last.no) if last.no is not None else 'one'} at {_clock(last.taken)}"
        else:
            line += "none yet"
        waiting = [h for h in hs if not h.taken]
        if waiting:
            nos = _nos(waiting)
            line += f"; {len(waiting)} waiting" + (f" ({nos})" if nos else "")
        return line + "."
    parts = []
    for name, group in (("sent with no time-stamp back yet", [h for h in hs if not h.taken and h.tried]),
                        ("waiting to send", [h for h in hs if not h.taken and not h.tried])):
        if group:
            nos = _nos(group)
            parts.append(f"{len(group)} {name}" + (f" ({nos})" if nos else ""))
    if taken:
        last = taken[-1]
        parts.append(f"{len(taken)} sent and time-stamped by {witness} (the last, "
                     f"{'no. ' + str(last.no) if last.no is not None else 'one'}, at {_clock(last.taken)})")
    return f"{opening}: " + "; ".join(parts) + "."


def witness_lines(events: list[dict], label: Callable[[str], str]) -> tuple[list[Line], list[str]]:
    """The witness's screen (Sherlock2's ruling and wording on #458 and #461): a line for each stamp a deal step asked
    for, and one line for each party's routine stamps, folded. Every line says only what the party's book knows: what
    it sent, and whether a time-stamp came back."""
    lines: list[Line] = []
    routine: dict[str, list[Hash]] = {}
    retries: dict[str, list[Hash]] = {}  # checkpoints cut again while the witness took none (#728)
    for h in witness_hashes(events):
        if h.kind == "routine":
            routine.setdefault(h.party, []).append(h)
            continue
        if h.kind == "retry":
            retries.setdefault(h.party, []).append(h)
            continue
        who, key = label(h.party), (h.party, h.size)
        if h.no is None:
            sent, waits = f"{who}'s book sent a hash for this deal step", f"{who}'s book has a hash for this deal step"
        else:
            sent, waits = f"{who}'s book sent hash no. {h.no}", f"{who}'s book has hash no. {h.no}"
        if h.taken:
            lines.append(Line(key, "taken", h.taken, f"{_clock(h.taken)}  {sent}; {h.witness} time-stamped it."))
        elif h.tried:
            lines.append(Line(key, "sent", h.seen, f"{_clock(h.seen)}  {sent}; no time-stamp back from {h.witness} yet."))
        else:
            lines.append(Line(key, "waiting", h.seen, f"{_clock(h.seen)}  {waits} waiting to send to {h.witness}."))
    folded = []
    for party, hs in routine.items():
        witness, every = hs[-1].witness, next((h.every for h in reversed(hs) if h.every), "")
        folded.append(_folded(f"{label(party)}'s routine stamps, {_every(every)}", hs, witness))
    for party, hs in retries.items():
        folded.append(_folded(f"{label(party)}'s book, stamps cut again while {hs[-1].witness} was slow", hs, hs[-1].witness,
                              backlog=True))
    return sorted(lines, key=lambda x: (x.at, x.key)), folded


def witness_screen(events: list[dict], label: Callable[[str], str]) -> tuple[list[str], list[str]]:
    """:func:`witness_lines` as the text a screen prints: the deal steps' lines, then the routine lines."""
    lines, folded = witness_lines(events, label)
    return [x.text for x in lines], folded


def words(role: str, event: dict, label: Callable[[str], str]) -> str:
    """One event as the role's screen says it (the witness's screen is :func:`witness_screen`)."""
    at = _clock(event["at"])
    if role == "countersigner":
        who = label(event["party"])
        sent = (f"{who}'s book sent its own records of deal {event['deal']} (digests and seal times, and its own "
                "payments' amounts, fees, references and status; never the other side's records)")
        if event.get("rung") in ("countersigned", "countersigned_in_part"):
            return (f"{at}  {sent}; the demo's countersigner signed records 1 to {event['through']} of "
                    f"{event['steps']}, as capsulectl reports.")
        return (f"{at}  {sent}; no countersignature counts yet (capsulectl's finding: "
                f"{event.get('finding') or 'not_countersigned'}).")
    if role == "catalog":
        return f"{at}  A buyer's agent read {label(event['seller'])}'s product {event['product']} to check its listing."
    simulated = " (simulated: no money moves)" if event["rail"] == "simulated" else ""
    amount = money(event["amount_msat"])
    if event["kind"] == "invoice":
        line = f"{label(event['payee'])} made an invoice for {amount} to {label(event['payer'])}"
    elif event["kind"] == "paid":
        line = f"{label(event['payer'])} paid {label(event['payee'])} {amount}"
    elif event["kind"] == "sent":
        line = f"{label(event['payer'])} sent {label(event['payee'])} {amount}; the rail has not confirmed it yet"
    else:
        line = f"{label(event['payer'])}'s payment of {amount} to {label(event['payee'])} did not go through; no money moved"
    return f"{at}  {line}{simulated}, reference {event['reference']}."


HEADINGS = {
    "witness": "The witness, as each party's book reports it: each party sends it a hash over its own book (never a "
               "record), and it signs back the time it saw that hash. The names are this demo's labels: the witness "
               "sees only each book's key and log id. A stamp a deal step asks for gets its own line; each party's "
               "routine stamps share one line per party at the bottom, and so do stamps cut again while the witness "
               "was slow.",
    "rail": "The payment rail, as the buyer's agent reports each invoice and payment.",
    "countersigner": "The countersigner, as each party's book reports it: a party sends it its own records of one deal "
                     "as digests with their seal times, and for each of its own payments whether it sent or received "
                     "it, the amount, fees, payment reference, status and when it saw it (never a payment's secret, "
                     "never the other side's records), and it signs them. It is the demo's own, run by the operator, "
                     "who also runs every party here, so it is not independent of them.",
    "catalog": "The catalog, a stand-in for a store platform's product catalog (not a real store), as the demo's stage "
               "that serves it reports: what it lists, and each time an agent reads a product from it.",
}


def heading(role: str) -> str:
    """A screen's opening line. On the dollar run the catalog is each seller's own UCP catalog, not the stand-in."""
    if role == "catalog" and _dollar_run():
        return ("The catalog: each seller's own UCP catalog, with its prices in US dollars. These are demo sellers, not "
                "real stores.")
    return HEADINGS[role]


def follow(home: Path, role: str, poll_s: float = 0.5) -> Iterator[dict]:
    """The role's events from the start of its feed, then each new one as it comes; never ends."""
    for batch in batches(home, role, poll_s):
        yield from batch


def batches(home: Path, role: str, poll_s: float = 0.5) -> Iterator[list[dict]]:
    """The role's events from the start of its feed, then the new ones, as each read finds them (a read that finds
    none yields nothing); never ends."""
    f, pos = path(home, role), 0
    while True:
        got = []
        if f.is_file():
            with open(f) as fh:
                fh.seek(pos)
                while line := fh.readline():
                    if not line.endswith("\n"):
                        break  # a line still being written: read it whole next time
                    pos = fh.tell()
                    try:
                        got.append(json.loads(line))
                    except json.JSONDecodeError:
                        continue
        if got:
            yield got
        time.sleep(poll_s)
