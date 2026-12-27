# SPDX-License-Identifier: Apache-2.0
"""Each party's History card as a page on screen (design note ``docs/skills/design/ard-buyer-seller-skills.md``
§3.6 item 11).

The page is capsule-viewer's History view (``history-view/v0``, capsule-viewer
``docs/design/history-view.md``), drawn by the released script itself: ``dist/history-view.iife.js`` of the npm package
``@action-state-group/capsule-viewer`` at the release set's version (evidencebook-skills#1150), checked against the digest
the set names (:func:`viewer_script`); a main run draws with the script built from capsule-viewer main instead. The view draws and never verifies: the party builds the
view model from its own ``standard_history/6`` card (``capsulectl deal standard-history card``, its own copy, which
lists the deal entries the card counts), and the page inlines the script and the model, so it opens offline and
fetches nothing (its Content-Security-Policy is ``default-src 'none'``).

The owner's own page is the viewer's signed-card input (``reader: owner``, ``page: deals``, capsule-viewer#843 and #844):
the party's own card bundle and capsulectl's verify answer for it, and for each deal the card counts, what only this
party's own book adds (:func:`owner_card_input`). The viewer words every status, ruling, term, outcome, price band and count
itself; the demo derives no outcome and holds no copy of those words. Nothing is written above the view: the page carries no
demo banner (Ethan, 2026-11-17) and no label text (capsule-viewer#681). Which deals are sample history, made before this run,
is said with each deal's ``sample`` member; the real first and last record times come from the party's ``deal list --json``.

A deal's ``countersigned`` slot is capsulectl's own countersign stamp for it (the one the receipt says; #641), and a deal's
members are raw (#627, capsule-viewer #692): its own exact price, the counterparty, the other side's statement and the live
catch-up word, beside the seller's site and the dispute counts. A release set-up and a main set-up send the same members
(#1793). A received card (``reader: recipient``) is :func:`received_card_input`'s."""
from __future__ import annotations

import calendar
import hashlib
import html
import json
import math
import os
import re
import subprocess
import time
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Callable, Iterable

import party as pt
from cast import BACKFILL, BACKFILL_LABEL, BUYER, HELD_FROM, SAMPLE_DEALS, label as seller_label

HERE = Path(__file__).resolve().parent
DEFAULT_HOME = "~/.config/ard-commerce-demo"


class PageError(RuntimeError):
    pass


def home() -> Path:
    return Path(os.environ.get("ARD_HOME", DEFAULT_HOME)).expanduser()


def main_viewer_dir() -> Path | None:
    """The folder holding capsule-viewer main's History script, when this is a main run (evidencebook-skills#525), else None.

    ``ARD_VIEWER_MAIN`` names it (CI); unset, it is ``viewer-main`` under the demo's folder (``ARD_DEMO_DIR``, default
    ``~/ard-demo``) when that exists: ``setup.sh --main`` builds it and a release set-up removes it. A main run whose folder
    has no script fails in :func:`viewer_script`; it never draws the page with a release set's script."""
    env = os.environ.get("ARD_VIEWER_MAIN")
    if env:
        return Path(env).expanduser()
    default = Path(os.environ.get("ARD_DEMO_DIR", "~/ard-demo")).expanduser() / "viewer-main"
    return default if default.is_dir() else None


def set_viewer_dir() -> Path:
    """The folder holding the History script of the release set's capsule-viewer (evidencebook-skills#1150):
    ``ARD_VIEWER_SET``, else ``viewer-set`` under the demo's folder, where ``setup.sh`` puts it (release_set.sh ``viewer``)."""
    env = os.environ.get("ARD_VIEWER_SET")
    return Path(env).expanduser() if env else Path(os.environ.get("ARD_DEMO_DIR", "~/ard-demo")).expanduser() / "viewer-set"


def viewer_script() -> str:
    """capsule-viewer's History script, checked against the .sha256 file beside it, which main mode's build writes and a
    release set-up writes from the release set's digest."""
    main = main_viewer_dir()
    folder, kind = (main, "capsule-viewer main's") if main is not None else (set_viewer_dir(), "the release set's")
    again = "run setup.sh --main --update" if main is not None else "run setup.sh again"
    script, sums = folder / "history-view.iife.js", folder / "history-view.iife.js.sha256"
    try:
        data, want = script.read_bytes(), sums.read_text().split()[0]
    except (OSError, IndexError) as exc:
        raise PageError(f"{kind} History script is not at {folder} ({exc}); {again}") from None
    got = hashlib.sha256(data).hexdigest()
    if got != want:
        raise PageError(f"{script} is not the script its {sums.name} names (sha256 {got}); {again}")
    return data.decode()


def viewer_label() -> str:
    """Which capsule-viewer drew the History page, as the quickstart pages say theirs (#1812): the script's digest (checked by
    :func:`viewer_script`) and where it came from: the evidencebook commit (main, or the ref ``ARD_EVIDENCEBOOK_REF`` names) the viewer (report/viewer) was built from (``built``, written by setup.sh --main) or the release set's
    number (``set``, written by the release set-up)."""
    main = main_viewer_dir()
    folder, field = (main, "built") if main is not None else (set_viewer_dir(), "set")
    try:
        digest = (folder / "history-view.iife.js.sha256").read_text().split()[0][:12]
    except (OSError, IndexError):
        digest = "unknown"
    try:
        came = (folder / field).read_text().split()[0]
    except (OSError, IndexError):
        came = ""
    where = f"evidencebook {came[:7]}" if main is not None and came else f"release set {came}" if came else "unrecorded origin"
    return f"this page's code: capsule-viewer History script, {where}, sha256 {digest}"


def _own_row(rows: list[dict]) -> dict | None:
    """This party's own row (``owed_by == "holder"``) of a card entry, or None: the viewer's own term, the one a live report may add to."""
    return next((r for r in rows if r.get("owed_by") == "holder"), None)


#: The own-row statuses a live report may give a row the card still reads as ``not_due`` (evidencebook-skills#767): the two
#: words the viewer's ``live`` member takes (capsule-viewer#844). The card is counted as of the last witness stamp, so for a
#: minute or so after the sides have spoken it says ``not_due`` while the party's own report (the receipt's source) already
#: says ``agreed_so_far``. The viewer draws that beside the signed card ("Since this card was signed, your records say: ...
#: Not in a signed card yet.") and never in place of the card's own word. A ruling or a dispute is never sent as ``live``.
_LAGGED = {"agreed_so_far", "waiting"}

#: The report row id of this party's own term, by the role it played.
_OWN_REPORT_ROW = {"provided": pt.DELIVERED, "bought": pt.PAID}


def _live_own_rows(p: pt.Party, entries: list[dict], sample_before: float | None,
                   joined: dict[str, dict]) -> dict[str, str]:
    """Each card entry's own row as the party's live report says it (``deal report --read-only``), as the viewer's ``live`` word
    (``agreed_so_far`` or ``waiting``): only for a deal whose own row the card reads ``not_due`` and whose report names a
    status of :data:`_LAGGED`, and none when the report has a ruled or disputed row. A sample deal and a report that cannot
    be read are left out (logged): the card's word stands. These are the cases the viewer accepts the member for."""
    out = {}
    for deal, listed in joined.items():
        entry = next(e for e in entries if e["deal"] == deal)
        own = _own_row(entry.get("rows", []))
        if own is None or own.get("status") != "not_due":
            continue
        if sample_before is not None and _when(entry["agreed_at"]).timestamp() < sample_before:
            continue
        try:
            rep = p.report(listed["deal_id"])
            rows = rep.get("report", rep).get("rows", [])
            if any(r.get("status") in ("ruled", "in_dispute", "in_disagreement") for r in rows):
                continue
            row = next((r for r in rows if r.get("id") == _OWN_REPORT_ROW.get(entry.get("role", ""))), None)
            status = row.get("status") if row else None
            if isinstance(status, str) and status in _LAGGED:  # a report of another shape leaves the card's word, never fails the page
                out[deal] = status
        except (pt.Refused, AttributeError, TypeError) as exc:
            p.log(f"report of {listed['deal_id']} for the History page: {exc!r}")
    return out


def _when(stamp: str) -> datetime:
    """An RFC 3339 time as an aware datetime; a time with no offset is read as UTC (capsulectl writes UTC)."""
    at = datetime.fromisoformat(stamp.replace("Z", "+00:00"))
    return at if at.tzinfo else at.replace(tzinfo=timezone.utc)


#: How far a deal's ``agreed_at`` (the holder's clock at sealing) may sit outside its log's first and last record times.
_JOIN_SKEW = timedelta(seconds=2)


def _joined(entries: list[dict], listing: list[dict], records_of: Callable[[str], set[str]] | None = None) -> dict[str, dict]:
    """Each card entry's one sure listed deal from ``deal list --json``, keyed by the entry's deal. The card's deal entry carries
    only ``agreed_at`` and its book id, which no listing field repeats, so the first pass joins an entry to a listed deal
    only when the two pick each other alone: the listed deals of its role whose log's first and last record times hold its
    ``agreed_at`` are that one deal, and that deal fits no other entry.

    An entry that pass cannot settle (two same-role deals open at once, so a deal agreed while the other was open fits both
    windows: #743) is settled by what both sides do carry: the entry's book id is the record id of its deal book's first
    record (evidencebook ``Shelf.bookIDOf``), and the party's own copy of a deal holds that record. ``records_of(deal_id)``
    gives the record ids of that copy (empty when it cannot be read); an entry joins the one candidate deal whose copy holds
    its book id, and none when no or more than one candidate does. Without ``records_of`` an entry the first pass cannot
    settle has no join and the caller falls back to ``agreed_at`` and to nothing said about the book: never a guess."""
    side = {"provided": "seller", "bought": "buyer"}
    listed = [x for x in listing if x.get("kind") == "deal" and x.get("opened_at") and x.get("last_record_at")]
    fits = {e["deal"]: [x["deal_id"] for x in listed if x.get("role") == side.get(e.get("role", ""))
                        and _when(x["opened_at"]) - _JOIN_SKEW <= _when(e["agreed_at"]) <= _when(x["last_record_at"]) + _JOIN_SKEW]
            for e in entries}
    taken = [d for ids in fits.values() for d in ids]
    by_id = {x["deal_id"]: x for x in listed}
    out = {deal: by_id[ids[0]]
           for deal, ids in fits.items() if len(ids) == 1 and taken.count(ids[0]) == 1}
    if records_of is not None:
        for deal, ids in fits.items():
            if deal in out or not ids:
                continue
            held = [d for d in ids if deal in records_of(d)]
            if len(held) == 1:
                out[deal] = by_id[held[0]]
    return out


def countersign_slot(stamp: dict | None) -> dict:
    """The row's ``second_signature`` slot from capsulectl's countersign stamp for the deal (``deal report --read-only``,
    ``countersign``), the same stamp the receipt line says: passed only for the rung ``countersigned`` or
    ``countersigned_in_part``, with its signer, time and how far into the party's records it reaches. Any other finding
    (not countersigned, self-countersigned, unresolved signer, unchecked, unverified) is ``none``: the finding ``unverified``
    also covers a type that is not checked, so it is never drawn as failed from here."""
    if not isinstance(stamp, dict) or stamp.get("rung") not in ("countersigned", "countersigned_in_part"):
        return {"state": "none"}
    if not (stamp.get("signer") and stamp.get("recomputed_at")):  # a countersigned slot names who and when, never a bare pass
        return {"state": "none"}
    slot = {"state": "passed", "by": stamp["signer"], "at": stamp["recomputed_at"]}
    k, n = stamp.get("through_step"), stamp.get("steps")
    if type(k) is int and type(n) is int and 0 <= k <= n and n > 0:
        slot["through"] = {"k": k, "n": n}
    return slot


def _own_price(sealed: dict | None) -> dict | None:
    """The deal's own price as its owner's book says it, as the raw amount the viewer says with its own words (#841, #1779):
    the payment row's ``owed`` in the party's own report (the amount the receipt reads), where the card entry carries only the
    value band's floor. A BTC ``amount_minor`` is msat and a USD one is cents (party.py CURRENCY). None when no report was read or it holds no such
    amount: the viewer then draws the card's band amount as a floor, which says "or more" and so claims nothing more.
    ``deal list --json`` is not the source: its ``summary`` says "not recorded" and no amount for a live deal."""
    sealed = sealed or {}
    if isinstance(sealed.get("amount"), dict):  # another currency's own price (the dollar run: cents, scale 2)
        return dict(sealed["amount"])
    msat = sealed.get("msat")
    return {"value": str(msat), "assetCode": "BTC", "assetScale": 11} if type(msat) is int and msat > 0 else None


def _counterparty(listed: dict | None, sealed: dict | None) -> str | None:
    """The other side of a deal as the owner's own page names it (the viewer's ``counterparty``, owner rows only): the seller's
    name the buyer's own verified copy carries (:func:`_sealed_details`, the name the receipt says), else the deal's number
    as chat says it (a seller's book holds no buyer name, and a key reference matched nothing a person had seen:
    evidencebook-skills#1194). None when the entry has no listed deal (:func:`_joined`): nothing is guessed or made up."""
    if not listed:
        return None
    name = (sealed or {}).get("name")
    if isinstance(name, str) and name.strip():
        return name.strip()[:200]
    deal_id = listed.get("deal_id")
    return f"deal {deal_id[5:13]}" if isinstance(deal_id, str) and deal_id.startswith("deal-") else None


def _other_side(rows: list[dict], role: str, record: str) -> dict | None:
    """The other side's own statement held in this book as the viewer's raw ``other_side``: its row is ``agreed`` (both sides
    said so; ``uncontested`` means nobody said anything and a ruling is not a statement); None when the book holds none."""
    other = next((r for r in rows if r.get("owed_by") != "holder"), None)
    if not other or other.get("status") != "agreed" or other.get("value") not in ("met", "not_met"):
        return None
    side = {"provided": "buyer", "bought": "seller"}.get(role)
    return {"side": side, "result": other["value"], "record": record} if side else None


def owner_card_input(doc: dict, verify_out: dict, *, name: str, built_at: str, witnessed: dict | None,
                     listing: list[dict] | None = None, sample_before: float | None = None,
                     countersigns: dict[str, dict] | None = None, v5: dict | None = None,
                     deal_reports: dict[str, bool] | None = None, sealed: dict[str, dict] | None = None,
                     joined: dict[str, dict] | None = None, live: dict[str, str] | None = None,
                     receipts: dict[str, str] | None = None, file: str = "history-card.json") -> dict:
    """The ``history-view/v0`` input of a party's own signed card as the owner's deals page (``reader: owner``, ``page: deals``,
    capsule-viewer#843): the card bundle ``doc`` as capsulectl wrote it and capsulectl's own ``verify`` answer for it (bound
    by the bundle's digest, which the viewer checks), and per card entry (``deals``, keyed by the entry's deal id) what only
    this party's own book adds. The viewer words every status, ruling, term, outcome and count from the signed card; the
    demo says none of them.

    ``witnessed`` is ``{"by", "at"}`` of the witnessed checkpoint the card is anchored on, or ``None``; ``listing`` is the
    party's ``deal list --json`` (the deals' real first and last record times); ``sample_before`` is the time (seconds since
    the epoch) the sample history counts from, the seed's own ``sample-held-from`` boundary: a deal agreed before it is
    sample history the operator made before this run (``sample``; Sherlock2, #681: never chosen by count).

    A card entry's members, all raw: ``opened_at`` and ``last_at`` (the listing's real record times, together, only for a
    deal :func:`_joined` found); ``time_stamped`` (the card's witness, ``none`` for a deal no witness has
    timed: a /5 card also counts one, ``no_witness_time``); ``countersigned`` (:func:`countersign_slot`, capsulectl's stamp
    the receipt says, ``none`` without one: capsule-viewer#681, Sherlock2: Countersigned only from a record naming who
    countersigned); ``amount`` (:func:`_own_price`, the deal's own price, never a band); ``counterparty`` (:func:`_counterparty`)
    and ``other_side`` (:func:`_other_side`), neither for a sample deal; ``live`` (``live``, :func:`_live_own_rows`);
    ``receipt`` (``receipts``, :func:`_receipt_files`: the deal's receipt page file beside this one, only where written).
    ``counterparty`` is on this private input only: the card in ``machine`` never carries it (Sherlock2, capsule-viewer#843).

    ``v5`` carries ``site`` (a seller's own address; the viewer never infers a demo) and ``disputes`` (``{"open",
    "decided"}``) (#627, capsule-viewer #692). ``deal_reports`` is capsulectl's own ``deal verify`` result per card entry's
    deal (:func:`_deal_reports`: True for VALID, False for any other verdict; a deal whose copy could not be read is absent): the
    ``deal_report`` check is ``pass`` when every read deal verified, ``fail`` when any did not, ``not_run`` when none was read
    (evidencebook-skills#713). ``sealed`` is each entry's own price and the seller's name from its own book
    (:func:`_sealed_details`); a deal with none keeps the card's band text and the counterparty's deal number (#674)."""
    countersigns = countersigns or {}
    live = live or {}
    receipts = receipts or {}
    v5 = v5 or {}
    entries = doc["extensions"]["x-standard-history/v0"].get("deals") or []
    joined = _joined(entries, listing or []) if joined is None else joined  # card_page passes the one join its details used
    machine, _ = _machine(doc, verify_out, file)
    deals = {}
    for d in entries:
        deal = d["deal"]
        member: dict = {}
        if deal in joined:  # the listing's real times; without one sure listed deal the viewer says the agreement time
            member.update(opened_at=joined[deal]["opened_at"], last_at=joined[deal]["last_record_at"])
        # a /5 card also counts a deal no witness has timed (no_witness_time): the card's own anchor is not its witness
        member["time_stamped"] = ({"state": "passed", **witnessed} if witnessed and not d.get("no_witness_time")
                                  else {"state": "none"})
        member["countersigned"] = countersign_slot(countersigns.get(deal))
        if deal in receipts:  # the viewer draws "Open this deal's receipt" on the row (#2115, capsule-viewer#685)
            member["receipt"] = receipts[deal]
        if sample_before is not None and _when(d["agreed_at"]).timestamp() < sample_before:
            member["sample"] = True  # a sample deal's line takes no price, counterparty, other side or live word
        else:
            details = (sealed or {}).get(deal)
            # The owner's own page says the deal's own price, not the card's band floor: the band is for pages other people
            # see (Sherlock2, capsule-viewer#713 step 8, evidencebook-skills#674, #1136).
            if amount := _own_price(details):
                member["amount"] = amount
            if who := _counterparty(joined.get(deal), details):
                member["counterparty"] = who
            if side := _other_side(d.get("rows", []), d.get("role", ""), deal[:16]):
                member["other_side"] = side
            if deal in live:
                member["live"] = live[deal]
        deals[deal] = member
    read = list((deal_reports or {}).values())
    holder = {"name": name}
    if v5.get("site"):
        holder.update(site=v5["site"], demo=True)
    out = {"view": "history-view/v0", "kind": "deal", "surface": "neutral", "reader": "owner", "page": "deals",
           "holder": holder, "audience": {"kind": "private"}, "built_at": built_at,
           "checked": {"where": "builder", "by": "your own copy of capsulectl"},
           "rows": [], "checks": [], "machine": machine,
           "deal_report": "not_run" if not read else "pass" if all(read) else "fail", "deals": deals}
    if v5.get("disputes") is not None:
        out["disputes"] = v5["disputes"]
    return out


def _script_json(value: dict) -> str:
    """JSON safe inside a <script> element: no "</" or "<!--" can end or bend it."""
    return json.dumps(value, ensure_ascii=False).replace("<", "\\u003c").replace(">", "\\u003e").replace("&", "\\u0026")


#: The heading and signer line of a card Maya was sent before any deal, headed with the name its ARD listing gives
#: (Sherlock2's words, capsule-viewer#923 and #1090). The viewer's own ``card.title.listed`` and
#: ``card.module.signer.listed`` say "listing" and take other words only from an overlay, and only on a ``product`` page.
LISTED_TITLE = "History · {name} (name from its ARD listing, not checked)"
LISTED_SIGNER = "Signed by key {key}, the key {name}'s ARD listing named when this card was received"
_LISTED_OVERLAY = {"id": "ard-demo.listed-name",
                   "entries": {"card.title.listed": LISTED_TITLE, "card.module.signer.listed": LISTED_SIGNER}}


def history_page(view_input: dict, title: str, lag: str | None = None) -> str:
    """A self-contained page: capsule-viewer's History view drawn by its own script, and nothing above it. The body has no
    margin, as in capsule-viewer's own page template, so the view's paper reaches the window's edges (no white frame).
    ``lag`` is a line put in the drawn view itself, under its header row (actionstate#2905; at the view's top when it draws
    none), so it takes the view's font, colours, margins and column in whichever layout the view draws
    (evidencebook-skills#1160)."""
    overlay = "," + _script_json(_LISTED_OVERLAY) if view_input.get("holder", {}).get("listed_name") else ""
    note = ("var root=document.getElementById('history').firstElementChild,p=document.createElement('p');"
            f"p.id='ard-lag';p.className='cvh-wide';p.style.margin='0';p.textContent={_script_json(lag)};"
            "var h=root&&root.querySelector('header'),top=root&&root.querySelector('.cvh-top');"
            "if(!top&&h)top=h.parentElement===root?h:h.parentElement;"
            "if(top)top.after(p);else(root||document.getElementById('history')).prepend(p);") if lag else ""
    # the line naming the page's code goes to the end of the drawn view, so it takes the view's column (#2786); it stays
    # where it is in the page when nothing is drawn
    foot = ("var r=document.getElementById('history').firstElementChild,c=document.getElementById('ard-code');"
            "if(r&&r.classList.contains('cv-history')){c.className='cvh-wide';c.style.margin='0';r.append(c);}")
    return (
        "<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">"
        "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'\">"
        "<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">"
        f"<title>{html.escape(title)}</title><style>body{{margin:0}}</style></head><body>"
        "<div id=\"history\"></div>"
        "<noscript>This page draws its History with capsule-viewer's script; allow scripts for this file.</noscript>"
        f"<p id=\"ard-code\" style=\"margin:8px 16px;font:12px system-ui,sans-serif;color:#666\">{html.escape(viewer_label())}</p>"
        f"<script>{viewer_script()}</script>"
        f"<script type=\"application/json\" id=\"history-input\">{_script_json(view_input)}</script>"
        "<script>(function(){var s=document.createElement('style');s.textContent=HistoryView.historyViewStyles;"
        "document.head.appendChild(s);HistoryView.renderHistoryView(JSON.parse("
        f"document.getElementById('history-input').textContent),document.getElementById('history'){overlay});{note}{foot}}})();</script>"
        "</body></html>\n")


def path(name: str, kind: str) -> Path:
    """A new page file under the demo home's pages folder (a verb may refuse to overwrite one)."""
    stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%S%fZ")
    out = home() / "pages" / f"{name}-{kind}-{stamp}.html"
    out.parent.mkdir(parents=True, exist_ok=True)
    return out


def write(name: str, kind: str, page: str) -> Path:
    out = path(name, kind)
    out.write_text(page, encoding="utf-8")
    return out


def _receipt_files(name: str, joined: dict[str, dict]) -> dict[str, str]:
    """Each card deal in ``joined`` whose receipt page is already written beside the History page, with the newest such
    file's name (:func:`path`, ``receipt.receipt_page``). A deal with no page yet gets no link (#2115)."""
    out = {}
    for deal, listed in joined.items():
        pages = sorted((home() / "pages").glob(f"{name}-receipt-{listed['deal_id']}-*.html"))  # the stamp in the name sorts
        if pages:
            out[deal] = pages[-1].name
    return out


def _sample_boundary(name: str) -> float:
    """When the seller's sample history counts from: the seed's ``sample-held-from`` (cast.HELD_FROM), the first minute
    after the sample deals' contest windows end. A seller's card is published only from then (flow wait_sample_held), so no
    deal of the run is agreed before it."""
    file = home() / HELD_FROM
    try:
        text = file.read_text()
    except FileNotFoundError:
        raise pt.Refused("There is no sample history yet: run `python demo.py seed` first.") from None
    except (OSError, UnicodeDecodeError):
        text = ""
    try:
        at = float(text.strip())
    except ValueError:
        at = float("nan")
    if not math.isfinite(at):  # seed.py returns "already seeded" on a file that exists, so only a reset clears this
        raise pt.Refused("The demo's sample history record is unreadable: run `python demo.py reset`, then `python demo.py "
                         "seed` again.")
    return at


def _records_of(p: pt.Party) -> Callable[[str], set[str]]:
    """``_joined``'s ``records_of`` for the party's own book: the record ids its own copy of a deal holds (``deal report
    --bundle``, each record's ``capsule_id``), read once per deal. A copy that cannot be made or read gives no ids, logged:
    the entry then has no join, never a guess."""
    seen: dict[str, set[str]] = {}

    def records_of(deal_id: str) -> set[str]:
        if deal_id not in seen:
            try:
                body = json.loads(Path(p.bundle(deal_id)).read_text())
                seen[deal_id] = {r["capsule_id"] for r in body["records"] if isinstance(r.get("capsule_id"), str)}
            except (pt.Refused, OSError, ValueError, KeyError, TypeError, AttributeError) as exc:
                p.log(f"records of {deal_id} for the History page's join: {exc!r}")
                seen[deal_id] = set()
        return seen[deal_id]
    return records_of


def _countersigns(p: pt.Party, entries: list[dict], listing: list[dict], sample_before: float | None,
                  joined: dict[str, dict] | None = None) -> dict[str, dict]:
    """capsulectl's countersign stamp for each card entry that joins one book deal (:func:`_joined`), read the way the receipt
    reads it (``Party.countersigned``). A sample deal is skipped (its row is drawn collapsed and the operator made it), and a
    deal whose report cannot be read has no stamp here: its row stays ``none``, never a guess."""
    out = {}
    for deal, listed in (_joined(entries, listing) if joined is None else joined).items():
        entry = next(e for e in entries if e["deal"] == deal)
        if sample_before is not None and _when(entry["agreed_at"]).timestamp() < sample_before:
            continue
        try:
            out[deal] = p.countersigned(listed["deal_id"])
        except pt.Refused as exc:
            p.log(f"countersign of {listed['deal_id']} for the History page: {exc!r}")
    return out


def _deal_reports(p: pt.Party, entries: list[dict], listing: list[dict], sample_before: float | None,
                  joined: dict[str, dict] | None = None) -> dict[str, bool]:
    """capsulectl's ``deal verify`` of the party's own copy of each card entry that joins one book deal (:func:`_joined`), the
    pair a copy of a deal is checked with: True when the verdict is VALID, False for any other verdict (verify's report
    is kept, so an INVALID copy is a failed check, not an unread one). A sample deal is skipped, as in :func:`_countersigns`,
    and a copy that cannot be made or read is left out and logged, never guessed (evidencebook-skills#713)."""
    out = {}
    for deal, listed in (_joined(entries, listing) if joined is None else joined).items():
        entry = next(e for e in entries if e["deal"] == deal)
        if sample_before is not None and _when(entry["agreed_at"]).timestamp() < sample_before:
            continue
        try:
            out[deal] = p.verify(p.bundle(listed["deal_id"]), report_on_fail=True).get("verdict") == "VALID"
        except pt.Refused as exc:
            p.log(f"deal verify of {listed['deal_id']} for the History page: {exc!r}")
    return out


def _sealed_details(p: pt.Party, entries: list[dict], listing: list[dict], sample_before: float | None,
                    joined: dict[str, dict] | None = None) -> dict[str, dict]:
    """What the party's own book says of each card entry that joins one book deal (:func:`_joined`), read where the receipt reads
    it: ``msat``, the payment row's ``owed`` in capsulectl's report (capsulectl ``deal report``); and, on a buyer's deal, ``name``,
    the seller's name its own verified copy carries (receipt.py ``sealed_seller``, only from a copy ``verify`` found VALID). A
    seller's book holds no buyer name, so it has none. A sample deal is skipped, and anything unreadable is left out and logged,
    never guessed (evidencebook-skills#674: ``deal list --json`` says "not recorded" and no amount for a live deal)."""
    import receipt  # imports this module
    out = {}
    for deal, listed in (_joined(entries, listing) if joined is None else joined).items():
        entry = next(e for e in entries if e["deal"] == deal)
        if sample_before is not None and _when(entry["agreed_at"]).timestamp() < sample_before:
            continue
        found = {}
        try:
            rep = p.report(listed["deal_id"])
            owed = next((r.get("owed") for r in rep.get("report", rep).get("rows", []) if r.get("id") == pt.PAID), None)
            # a payment row of 0 is no price: a backfilled buyer's sample purchases are free (cast.BACKFILL_PRICE_MSAT), and a
            # page that said "0.00 USD" for them would state a price nobody agreed (Scenario B hand run at 4f7987d5f)
            if isinstance(owed, dict) and type(owed.get("amount_minor")) is int and owed["amount_minor"] > 0:
                if owed.get("currency", "BTC") == "BTC":
                    found["msat"] = owed["amount_minor"]
                elif owed.get("currency") == "USD":  # the dollar run's payment row: cents (party.py CURRENCY, money())
                    found["amount"] = {"value": str(owed["amount_minor"]), "assetCode": "USD", "assetScale": 2}
        except (pt.Refused, AttributeError, TypeError) as exc:  # a report of another shape leaves the price out, never the card
            p.log(f"report of {listed['deal_id']} for the History page: {exc!r}")
        if entry.get("role") == "bought":
            try:
                copy = p.bundle(listed["deal_id"])
                if p.verify(copy, report_on_fail=True).get("verdict") == "VALID":
                    body = json.loads(Path(copy).read_text())
                    name = receipt.sealed_seller(body, domain=False) if isinstance(body, dict) else ""
                    if name:
                        found["name"] = name
            except (pt.Refused, OSError, ValueError, AttributeError, TypeError) as exc:
                p.log(f"copy of {listed['deal_id']} for the History page: {exc!r}")
        out[deal] = found
    return out


def _v5(p: pt.Party, doc: dict, seller: bool) -> dict:
    """The owner page's members the demo sends to every viewer, release or main (see :func:`owner_card_input`; #1793): a seller's demo site, which is
    its ``.test`` publisher domain (discovery.py), and the dispute counts of the party's own card (``disputes`` received and
    raised: open is no ruling yet, decided is a ruling of any outcome)."""
    rec = doc["records"][0]
    card = doc["disclosures"][rec["capsule_id"]]["agent_input"]
    by = [r.get("by_outcome", {}) for r in (card.get("disputes", {}).get(k, {}) for k in ("received", "raised"))]
    return {"site": f"{p.name}.test" if seller else None,
            "disputes": {"open": sum(b.get("open", 0) for b in by),
                         "decided": sum(b.get(k, 0) for b in by for k in ("for", "against", "split", "no_finding"))}}


#: The checks of ``capsulectl verify --bundle`` the viewer's card page reads from its answer (capsule-viewer history-view.ts
#: ``PROOF_CHECKS``); a check capsulectl did not report, or reported in another word, is left out and the page says it
#: did not check it.
_PROOF = ("producer_signatures", "interval_coverage", "graph_closure", "per_record_membership", "checkpoint")


def received_holder_name(signer: str, seller: str, deals: list) -> str | None:
    """A received card's ``holder.name`` (Sherlock2, #600): the seller's name only when the card's signing key is the key the
    reader's own deal record gives for that seller, else None. The sealed card carries no name, and this name is never made
    up from the key or taken from a listing: a deal Maya made with that seller is the one record that ties it to a key. With
    None, the heading may still carry the listing's name, said to be not checked (:func:`listed_holder_name`)."""
    for d in deals:
        if d.seller == seller and d.seller_key == signer:
            return seller_label(seller)
    return None


#: The Unicode characters that reorder the text around them. The viewer isolates the name in its heading; the browser's
#: tab title is plain text, where one of these could turn "not checked" around, so a listing name with one is not used.
_BIDI = re.compile("[\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]")


def usable_name(name: object) -> str | None:
    """A name a seller's listing gives, or None for one that cannot be shown: not text, blank, with a text-direction
    control (:data:`_BIDI`), with a lone surrogate, or past the viewer's 200 UTF-16 units."""
    if not isinstance(name, str) or not name.strip() or _BIDI.search(name):
        return None
    try:
        units = len(name.encode("utf-16-le")) // 2
    except UnicodeEncodeError:  # a lone surrogate from the listing's JSON: nothing could be written with it
        return None
    return name if units <= 200 else None


def listed_holder_name(signer: str, listing: tuple | None) -> str | None:
    """The name a received card's heading may take from the seller's ARD listing: only when the card's signing key is the
    key of the commitment that listing names (``listing`` is ``(displayName, key_id)``, kept when the card was fetched),
    and the name is one :func:`usable_name` takes."""
    if listing is None or listing[1] != signer:
        return None
    return usable_name(listing[0])


def single_signer(read) -> str | None:
    """The one key that signed a card the chat read, or None for a card the page treats differently: not VALID
    (``read.verdict``, capsulectl's answer, which carries the producer signatures) or signed by more than one key. The page
    names no holder and, for a seeded seller, counts no samples of such a card (:func:`received_card_input`), so the chat
    does neither (#829); a hosted seller's card says it includes samples whatever it checks as (#1056)."""
    if read is None or read.verdict != "VALID":
        return None
    keys = {r.get("key_id") for r in json.loads(Path(read.file).read_text()).get("records", [])}
    return next(iter(keys)) if len(keys) == 1 else None


def chat_holder_name(read, seller: str, deals: list) -> str | None:
    """The name Maya's chat gives a card's holder, by the page's own rule (#829): :func:`received_holder_name` of the
    card's one signer (:func:`single_signer`), else None (the chat says "them")."""
    key = single_signer(read)
    return received_holder_name(key, seller, deals) if key else None


def _canonical(doc: dict) -> str:
    """The bundle's canonical JSON text: sorted members, no space, characters as they are. That is RFC 8785 for the members a
    card has (strings, integers, no floats); a bundle whose text differs from capsulectl's is refused by the digest check in
    :func:`received_card_input` (safe: no page), never drawn."""
    return json.dumps(doc, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def _epoch(stamp) -> float | None:
    """An RFC 3339 UTC time (``...Z``) as epoch seconds, or None when it is not one."""
    try:
        return datetime.fromisoformat(stamp.replace("Z", "+00:00")).timestamp()
    except (AttributeError, TypeError, ValueError):
        return None


def _readable_records(doc) -> bool:
    """Whether ``records`` is a list of objects whose ``key_id`` can be collected (an INVALID card's digest still matches)."""
    records = doc.get("records") if isinstance(doc, dict) else None
    if not isinstance(records, list) or not all(isinstance(r, dict) for r in records):
        return False
    try:
        {r.get("key_id") for r in records}
    except TypeError:  # an object or a list as a key id
        return False
    return True


#: How much newer than the card an agreement must be. The agreement file's time is local and a second download can move it a
#: few seconds later, and the seller's clock signs the card: closer than this, nothing is said rather than something wrong.
_PREDATES_MARGIN_S = 30


def card_predates(doc: dict, deals: Iterable[tuple[str, float | None]]) -> bool:
    """Whether the card ``doc`` is older than one of ``deals``, each ``(seller_key, agreed at in epoch seconds)`` of the reader, under
    the card's one signing key. Two signed times tell: the card record's own ``timestamp``, and the anchor checkpoint's
    ``issued_at``, used only when the checkpoint is the one the signed card names (``anchor`` is its SHA-256). That time is
    cut to the minute, so a minute is added to it; a deal counts only
    from :data:`_PREDATES_MARGIN_S` after the earlier of the two. The bundle's ``anchor_time`` is not signed and not read.
    Anything unreadable says False for the card, and skips that deal for a deal: nothing is claimed that cannot be read."""
    try:
        if len({r.get("key_id") for r in doc["records"]}) != 1:  # the page names no seller for it either
            return False
        rec = doc["records"][0]
        times = [_epoch(rec["timestamp"])]
        card = doc["disclosures"][rec["capsule_id"]]["agent_input"]
        raw = bytes.fromhex(doc["extensions"]["x-standard-history/v0"]["as_of"]["checkpoint"])
        issued = re.search(rb"issued_at.{1,2}?(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?Z)", raw, re.DOTALL)
        if issued and hashlib.sha256(raw).hexdigest() == card["anchor"]:
            at = _epoch(issued[1].decode())
            times.append(None if at is None else at + 60)
        older_than = min(t for t in times if t is not None)
        return any(key == rec["key_id"] and agreed is not None and agreed >= older_than + _PREDATES_MARGIN_S for key, agreed in deals)
    except (KeyError, IndexError, TypeError, ValueError, AttributeError):
        return False


def _machine(doc: dict, verify_out: dict, file: str) -> tuple[dict, dict]:
    """The viewer's ``machine`` member for the bundle ``doc`` and capsulectl's own ``verify`` answer for it, with the checks it
    reports (the ones the viewer's card page reads from the answer: a check capsulectl did not report, or reported in another
    word, is left out and the page says it did not check it). Refused when the bundle's canonical text is not the one verify
    answered for (its digest), or its records cannot be read: never a page for a bundle nobody verified."""
    text = _canonical(doc)
    digest = verify_out.get("bundle_digest", "")
    if hashlib.sha256(text.encode()).hexdigest() != digest or verify_out.get("verdict") not in ("VALID", "INVALID"):
        raise pt.Refused("This History card is not the file capsulectl verified, so no page is drawn for it.")
    if not _readable_records(doc):
        raise pt.Refused("This History card's records can't be read, so no page is drawn for it.")
    checks = {k: verify_out[k]["status"] for k in _PROOF if (verify_out.get(k) or {}).get("status") in ("pass", "fail", "withheld")}
    reader = (verify_out.get("reader_witnesses") or {}).get("status", "")
    verify = {"verdict": verify_out["verdict"], "bundle_digest": digest, "checks": checks}
    if reader in ("pass", "fail", "withheld"):
        checks["witnesses"] = reader
    if reader == "pass":
        verify["witness"] = {"by": pt.WITNESS_NAME,
                             "at": doc["extensions"]["x-standard-history/v0"]["as_of"]["anchor_time"]}
    return {"file": file, "text": text, "verify": verify}, checks


def received_card_input(bundle: Path, verify_out: dict, *, seller: str, deals: list, built_at: str,
                        sample_deals: tuple[int, str, float | None] | None = None, listing: tuple | None = None,
                        backfilled: bool = False) -> dict:
    """The ``history-view/v0`` card page model of a card someone sent (``reader: recipient``, counts only, no deal rows): the
    signed bundle as capsulectl wrote it and capsulectl's own ``verify`` answer for it, bound by the bundle's digest, which the
    viewer checks. The page runs and counts its own checks on the card; the demo adds none. The heading's name is
    :func:`received_holder_name` for the signer of THIS bundle (the file hashed and drawn, not a key read earlier), left out
    when None. With no such name, ``holder.listed_name`` is :func:`listed_holder_name` of the same signer and ``listing``,
    and ``holder.listed_key`` is that listing's key (never read from the card), lower-cased as the viewer takes it, on a
    ``product`` page, so :func:`history_page` can word that heading and the signer line. Refused when the bundle's canonical
    text is not the one verify answered for: never a page for a bundle nobody verified.

    ``sample_deals`` is ``(count, signer, held_from)``: how many of the card's deals are the operator's sample history
    (cast.SAMPLE_DEALS), the key of the seller this demo seeded, and the seed's ``sample-held-from`` time (the first minute
    after the sample deals' contest windows end, :func:`_sample_boundary`); passed only for a seller seeded here, once its
    seed finished. The viewer then keeps the samples out of its count of real deals and shows them as a tile of their own
    (its ``sample`` member); without it a card read 11 deals when 10 are samples, which the demo's own chat says they are
    not. The seed makes every sample deal go as agreed, and from ``held_from`` a stamp counts them held, so on a card as of
    that time or later the demo also says they all held (``sample_outcomes``): the viewer then counts the real deals, a
    not-met one included, rather than showing no outcome counts. When the card is older, or counts fewer held deals than
    there are samples (on a home older than the card's window they can age out), only the count is sent, and the viewer
    shows no outcome counts rather than refusing the page. Sent only for a card capsulectl found VALID with its producer
    signature passing and signed by that key alone; otherwise nothing is sent.

    ``backfilled`` is a backfilled buyer's card (cast.BACKFILL): the count goes only while this card's window can hold the
    samples, and with no split when the card cannot show that it does.

    ``held_from`` None is a hosted seller of this demo: it has no local seed record, so only ``sample`` is sent, never
    ``sample_outcomes``, unless the card's window has been shown to have passed the samples
    (:func:`_samples_may_remain`); the viewer then says the history includes sample deals and shows no outcome or dispute totals (Sherlock2, capsule-viewer#1167).
    """
    doc = json.loads(bundle.read_text())
    machine, checks = _machine(doc, verify_out, "card.json")
    if backfilled and sample_deals:  # judged on this same ``doc``, the one verify answered for
        present = _bundle_holds_samples(doc)
        n, signer, held_from = sample_deals
        # aged out: no count; unsure: labelled, and never split into real and sample outcomes
        sample_deals = None if present is False else (n, signer, None if present is None else held_from)
    # a name only for a card capsulectl found VALID with its producer signature passing, and with one signing key: an INVALID
    # card's key id is only what its file claims, and a forged card must not be headed with a seller's name
    keys = {r.get("key_id") for r in doc.get("records", [])}
    signers = set(keys)  # keys.pop() below empties it
    ok = verify_out["verdict"] == "VALID" and checks.get("producer_signatures") == "pass" and len(keys) == 1
    signer = keys.pop() if ok else None
    name = received_holder_name(signer, seller, deals) if ok else None
    listed = listed_holder_name(signer, listing) if ok and not name else None
    holder = {"name": name} if name else {"listed_name": listed, "listed_key": listing[1].lower()} if listed else {}
    out = {"view": "history-view/v0", "kind": "deal", "surface": "product" if listed else "neutral", "reader": "recipient",
           "holder": holder,
           "audience": {"kind": "shared"}, "built_at": built_at,
           "checked": {"where": "builder", "by": "capsulectl verify"}, "rows": [], "checks": [],
           "machine": machine}
    # a hosted seller's card is this demo's own history: say it includes samples whenever the card cannot show otherwise, even
    # one that does not check out or has two signing keys (fail closed, #1056)
    hosted = bool(sample_deals) and sample_deals[2] is None and bool(doc.get("records"))
    if sample_deals and sample_deals[0] > 0 and (hosted or (ok and signers == {sample_deals[1]})):
        n, _, held_from = sample_deals
        out["sample"] = n
        if held_from is None:
            if not _hosted_samples_may_remain(doc, n):
                del out["sample"]
        else:
            sh = doc.get("extensions", {}).get("x-standard-history/v0", {})
            rec = doc["records"][0]  # the one record (``ok``); the card is its disclosed agent_input (flow.read_card)
            card = ((doc.get("disclosures") or {}).get(rec.get("capsule_id")) or {}).get("agent_input") or {}
            as_of = sh.get("as_of") or {}
            if real_counts(card, as_of.get("anchor_time"), n, held_from) is not None:
                out["sample_outcomes"] = {"held": n, "did_not_hold": 0, "undecided": 0}
    return out


def _window_holds_samples(card, as_of: dict, margin: timedelta = timedelta(0)) -> bool | None:
    """Whether the card's window still holds the sample deals made as its history began: True or False only when the card
    shows it, None when anything is unreadable. The samples are made as the history begins (hosted/server.py
    ``seed_one``, seed.py), so they are in the card's window while that window starts no later than the history's first
    checkpoint, and they leave it together. The window starts ``months`` calendar months before the anchor's time, on that
    month's last day when it is shorter (standard-history-v0 5.1). The two times are the bundle's own, not signed, so the
    first checkpoint must fall in the month the signed card gives as ``since``. ``margin`` is how long after that
    checkpoint the samples may still have been made."""
    card = card if isinstance(card, dict) else {}
    as_of = as_of if isinstance(as_of, dict) else {}
    window = card.get("window")
    if not isinstance(window, dict):
        return None
    if window.get("all") is True:
        return True
    months, first = window.get("months"), as_of.get("first_checkpoint_time")
    stamps = (first, as_of.get("anchor_time"))
    # whole zero-padded UTC times only, as capsulectl writes them (strptime alone also takes "2027-3-3T6:52:0Z")
    if not all(isinstance(t, str) and re.fullmatch(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ", t, re.ASCII) for t in stamps):
        return None
    try:
        began, end = (datetime.strptime(t, "%Y-%m-%dT%H:%M:%SZ") for t in stamps)
    except ValueError:  # a day or an hour that does not exist
        return None
    if not isinstance(months, int) or isinstance(months, bool) or months <= 0 or began > end or card.get("since") != first[:7]:
        return None
    year, month = divmod(end.year * 12 + end.month - 1 - months, 12)
    if year < 1:
        return None
    start = end.replace(year=year, month=month + 1, day=min(end.day, calendar.monthrange(year, month + 1)[1]))
    return start <= began or start - began <= margin  # no sum: a time at the calendar's end would overflow


def _samples_may_remain(card, as_of: dict, n: int) -> bool:
    """Whether a hosted seller's card may still count its ``n`` sample deals: False only when it can be shown they have
    left (:func:`_window_holds_samples`; Sherlock2 on #1056: unreadable means unsure, and unsure hides the totals, as the
    page does for a card it cannot split). The card's own count does not matter, since a card whose window has passed the
    samples may count fewer than ``n`` deals."""
    return _window_holds_samples(card, as_of) is not False


def _bundle_holds_samples(doc: dict, margin: timedelta = timedelta(0)) -> bool | None:
    """:func:`_window_holds_samples` on a bundle that may be malformed: None for whatever cannot be read."""
    try:
        rec = doc["records"][0]
        card = ((doc.get("disclosures") or {}).get(rec.get("capsule_id")) or {}).get("agent_input") or {}
        return _window_holds_samples(card, doc["extensions"]["x-standard-history/v0"]["as_of"], margin)
    except (KeyError, IndexError, TypeError, AttributeError):
        return None


def _hosted_samples_may_remain(doc: dict, n: int) -> bool:
    """:func:`_samples_may_remain` on a bundle that may be malformed (a hosted card is read even when it does not check
    out): whatever cannot be read says the samples may remain."""
    return _bundle_holds_samples(doc) is not False


def own_hosted_samples(key: str) -> int | None:
    """The sample count of one of this demo's own hosted sellers, or None. Their zone is ``dnsaid.DOMAIN``; a zone
    ``ARD_DNSAID_DOMAIN`` names is another deployment, whose history this demo did not make. Whether a card still counts
    them is :func:`_samples_may_remain`'s answer."""
    import dnsaid
    import link

    own = dnsaid.sellers() == "hosted" and dnsaid.domain().lower().rstrip(".") == dnsaid.DOMAIN and link.hosted(BUYER, key)
    return SAMPLE_DEALS.get(key) if own else None


def hosted_chat_samples(read, key: str) -> tuple[tuple[int, None] | None, str]:
    """``(samples, state)`` for a hosted seller's card the chat read: screens.card_line's ``samples`` and the state
    screens.signed_line words. "hidden": the card may still hold the demo's sample deals, so the chat shows no outcome
    total, as the received card page shows none (Sherlock2, evidencebook-skills#1056). "aged": they have left its window.
    "other": the seller is another deployment's, which made its own history. Under the page's own test
    (:func:`_samples_may_remain`) on the card as ``flow.fetch_card`` parsed it, never the file again."""
    n = own_hosted_samples(key)
    if not n:
        return None, "other"
    if read is None or _samples_may_remain(read.card, read.as_of, n):
        return (n, None), "hidden"
    return None, "aged"


def real_counts(card: dict, anchor_time, n: int, held_from: float) -> dict | None:
    """The card's ``outcomes`` with the operator's ``n`` sample deals taken out, or None when the card cannot say they all
    held. The one sample rule both the received card page (:func:`received_card_input`'s ``sample_outcomes``) and the
    chat's card line (screens.card_line) use, so the two never count a card two ways (#816). The seed makes every sample
    deal go as agreed, and from ``held_from`` (:func:`_sample_boundary`) a stamp counts them held; so only a card as of that
    time or later that counts at least ``n`` held deals has them all among its held ones. An older card, or one whose
    samples aged out of its window, gives None: its outcome counts mix sample and real deals in a way nobody can split.

    The caller decides whose card this is (the seeded seller's, verified): this reads only the counts."""
    as_of = _epoch(anchor_time)
    o = card.get("outcomes") if isinstance(card, dict) else None
    held = o.get("held") if isinstance(o, dict) else None
    if n <= 0 or as_of is None or as_of < held_from or not isinstance(held, int) or held < n:
        return None
    if not all(isinstance(o.get(k, 0), int) for k in ("of", "did_not_hold", "undecided")) or o.get("of", 0) < n:
        return None
    return {**o, "of": o["of"] - n, "held": held - n}


def _card_time(card: Path) -> str:
    """The time of the records a received card shows, its own ``as_of``: the page prints ``built_at`` as that
    (history-view.md), so never the later time it was drawn (#2597). A file with no such time gets now."""
    try:
        return json.loads(card.read_text())["extensions"]["x-standard-history/v0"]["as_of"]["anchor_time"]
    except (OSError, ValueError, KeyError, TypeError):
        return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def received_card_page(maya: pt.Party, read, seller: str, deals: list, sample_deals: int | None = None,
                       listing: tuple | None = None, hosted: bool = False,
                       on_drawn: Callable[[dict], None] | None = None) -> Path:
    """Write a seller's published card, as Maya already fetched it (``flow.fetch_card``), as a History page: the file is
    verified again here and the page is drawn from, and named by, that same verified file. ``on_drawn`` is given the bundle
    that was drawn, only when capsulectl found it VALID with its producer signature passing."""
    out = maya.verify(read.file, report_on_fail=True)
    held_from = None
    backfilled = sample_deals is None and seller in BACKFILL  # a backfilled buyer's card is labelled too (actionstate#3292)
    if backfilled:
        sample_deals = BACKFILL[seller]
    if sample_deals and not hosted:  # a hosted seller has no seed record here: received_card_input reads its card
        try:
            held_from = _sample_boundary(seller)
        except pt.Refused:  # no finished seed (or an unreadable record): the count is not sent
            pass
    view = received_card_input(read.file, out, seller=seller, deals=deals,
                               sample_deals=((sample_deals, read.signer, held_from)
                                             if sample_deals and (hosted or backfilled or held_from is not None) else None),
                               built_at=_card_time(read.file), listing=listing, backfilled=backfilled)
    if on_drawn and out["verdict"] == "VALID" and (out.get("producer_signatures") or {}).get("status") == "pass":
        on_drawn(json.loads(view["machine"]["text"]))
    named, listed = view["holder"].get("name"), view["holder"].get("listed_name")
    # the browser's title says what the heading says, and no more
    title = f"History · {named}" if named else LISTED_TITLE.format(name=listed) if listed else "History card"
    return write(maya.name, f"{seller}-card", history_page(view, title))


def _backfill_line(p: pt.Party, doc: dict) -> str | None:
    """The line a backfilled buyer's own History page shows beside its count (Sherlock's words, actionstate#2539), or None.

    M is the card's own counted purchases (``roles.bought``). The samples among them are M less the purchases agreed since
    the sample history's boundary and up to the card's time: samples are the oldest, so one that aged out but is still
    listed, or a purchase newer than the card, is never counted as a sample. Never more than the sample purchases listed."""
    ext = doc["extensions"]["x-standard-history/v0"]
    try:
        card = doc["disclosures"][doc["records"][0]["capsule_id"]]["agent_input"]
        of = card["roles"]["bought"]
        boundary, anchor = _sample_boundary(p.name), _when(ext["as_of"]["anchor_time"]).timestamp()
        agreed = [_when(d["agreed_at"]).timestamp() for d in ext["deals"] if d.get("role") == "bought"]
        live = sum(1 for at in agreed if boundary <= at <= anchor)
        n = max(0, min(of - live, sum(1 for at in agreed if at < boundary)))
    except (pt.Refused, KeyError, IndexError, TypeError, ValueError) as exc:
        p.log(f"no sample-history line on the History page: {exc!r}")
        return None
    return f"{n} of these {of} purchases {'is' if n == 1 else 'are'} {BACKFILL_LABEL}." if n else None


def card_page(p: pt.Party, label: str, *, rail: str, seller: bool) -> Path:
    """Write the party's History card page from its own card, as of a checkpoint taken now, and return its path.

    ``rail`` is not read here any more (the page says nothing about the run's rail); callers still pass it.

    A ruling just entered is on the card only once Action State's witness has stamped it and a later checkpoint covers
    it, so the page waits for the stamps before cutting its checkpoint, and says so when the card still lacks a ruling
    (evidencebook-skills#1135)."""
    ruled = _rulings_here(p)
    try:
        p.wait_checkpoint(pt.STAMP_WAIT_S)
    except pt.Refused as exc:  # drawn from its last checkpoint: the card says which deals still wait for a time-stamp
        p.log(f"stamp for the card page: {exc!r}")
    bundle, not_stated, stale = _own_card(p)
    doc = json.loads(bundle.read_text())
    newer = _newer_than_card(doc)
    late = _after_card(doc, newer, ruled)
    if late:  # in the minute the card's time was cut to (#2597, #2904): one checkpoint after that minute counts them
        bundle, not_stated, stale, doc = _card_after_minute(p, max(late), (bundle, not_stated, stale, doc))
        newer = _newer_than_card(doc)
    ext = doc["extensions"]["x-standard-history/v0"]
    out = p.verify(bundle, report_on_fail=True)
    stamp = pt.anchor_witness(out)
    if stamp == "fail":  # never drawn as "not run": a receipt that does not check makes the card INVALID (#957)
        raise pt.Refused(f"Your History card does not verify: {pt.STAMP_FAILED}.")
    if out.get("verdict") != "VALID":
        raise pt.Refused(pt.not_verified("Your History card", out.get("verdict")))
    witnessed = {"by": pt.WITNESS_NAME, "at": ext["as_of"]["anchor_time"]} if stamp == "pass" else None
    # capsulectl writes `deals: []` in the own copy of a card that counts no deal (evidencebook#1074), and the page draws it.
    # The viewer's owner page (0.41.0) refuses a card whose deals are not a list ("its deals are not a list"), and the card's
    # text cannot be changed (the digest binds it), so a card with a null or missing list gets no page.
    if not isinstance(ext.get("deals"), list):
        raise pt.Refused("Your History card can't be drawn: it has no list of deals.")
    entries = ext["deals"]
    before = _sample_boundary(p.name) if seller else None
    listing = p.deals()
    joined = _joined(entries, listing, _records_of(p))  # once: the row and every detail below read the same join (#743)
    view = owner_card_input(doc, out, name=label, witnessed=witnessed,
                            # the page prints it as the time of the records it shows (history-view.md): the card's own, not the page's (#2597)
                            built_at=ext["as_of"]["anchor_time"], file=f"{p.name}-history-card.json",
                            listing=listing, sample_before=before, joined=joined,
                            countersigns=_countersigns(p, entries, listing, before, joined),
                            deal_reports=_deal_reports(p, entries, listing, before, joined),
                            live=_live_own_rows(p, entries, before, joined),
                            sealed=_sealed_details(p, entries, listing, before, joined),
                            receipts={} if seller else _receipt_files(p.name, joined),
                            v5=_v5(p, doc, seller))  # the release viewer reads them too (#1793)
    made = sum(1 for d in view["deals"].values() if d.get("sample"))
    if seller and made != SAMPLE_DEALS.get(p.name, 0):  # the seed's count is only a cross-check: a false row is worse
        raise pt.Refused(f"Your History card counts {made} sample deals from before this run, but the seed made "
                         f"{SAMPLE_DEALS.get(p.name, 0)}: run `demo.py reset`, then `demo.py seed` again.")
    # a deal newer than the card is not counted at all: it is not also "counted by an older status"
    newer_ids = {joined.get(d, {}).get("deal_id") for d in newer}
    stale = [d for d in stale if d not in newer_ids]
    said = _left_out_lines(len(not_stated), len(stale), len(newer))
    # The viewer counts "deals on this card" and drops "Every deal went as agreed" for a card that leaves deals out; a
    # viewer built before it took the member refuses an unknown one, so it is sent only to a viewer that has it.
    if said and "input.incomplete" in viewer_script():
        view["incomplete"] = True
    lagging = bool(ruled) and _lacks_a_ruling(doc, ruled, ext["as_of"].get("anchor_time", ""), joined)
    if said:  # one "open it again" for both
        said += [LAG_SAYS] * lagging + [AGAIN]
    elif lagging:
        said = [LAG_LINE]
    if lagging and "input.incomplete" in viewer_script():  # a card short of a ruling does not read as complete (#2838)
        view["incomplete"] = True
    # the sample line is no part of ``said``: it says nothing is missing from the card (actionstate#2539)
    sample = _backfill_line(p, doc) if not seller and p.name in BACKFILL else None
    note = " ".join(([sample] if sample else []) + said) or None
    page = history_page(view, f"History · {label}", note)
    return write(p.name, "history", page)


def _own_card(p: pt.Party) -> tuple[Path, list, list]:
    """The party's own card and, from the card verb's output (evidencebook#2597), the deals its checkpoint does not state
    and those it may state by an older status. A stand-in party with no ``run`` has only the card."""
    if not hasattr(p, "run"):
        return p.card_bundle(shared=False), [], []
    out = p.tmp("card.json")
    got = p.run("standard-history", "card", "--derivation", pt.CARD_DERIVATION, "--out", out)
    return Path(out), got.get("deals_not_stated") or [], got.get("deals_maybe_stale") or []


def _newer_than_card(doc: dict) -> list[str]:
    """The card's deal entries agreed after its own time: a checkpoint's time is cut to the whole minute, so these are
    listed and not counted (standard-history-v0 §5.1: a deal is in the window when agreed at or before that time)."""
    ext = doc["extensions"]["x-standard-history/v0"]
    at = ext["as_of"].get("anchor_time", "")
    try:
        end = _when(at)
        return [d["deal"] for d in ext.get("deals") or [] if _when(d["agreed_at"]) > end]
    except (ValueError, KeyError, TypeError):
        return []


def _after_card(doc: dict, newer: list[str], ruled: dict[str, str]) -> list[float]:
    """The times of what the card's time leaves out only by its cut to the minute or before: the deals in ``newer`` and
    each ruling in ``ruled`` entered after it."""
    import flow
    ext = doc["extensions"]["x-standard-history/v0"]
    at = ext["as_of"].get("anchor_time", "")
    times = [d["agreed_at"] for d in ext.get("deals") or [] if d["deal"] in newer]
    times += [entered for entered in ruled.values() if flow.later(entered, at)]
    return [_when(t).timestamp() for t in times]


def _card_after_minute(p: pt.Party, newest: float, first: tuple) -> tuple:
    """A checkpoint taken after the minute of ``newest`` and the card as of it; ``first`` (bundle, not stated, maybe
    stale, doc) stands when the witness takes no stamp."""
    time.sleep(min(max(math.floor(newest / 60) * 60 + 60 - time.time(), 0), 61))
    try:
        p.wait_checkpoint(pt.STAMP_WAIT_S)
    except pt.Refused as exc:
        p.log(f"stamp after the minute for the card page: {exc!r}")
        return first
    bundle, not_stated, stale = _own_card(p)
    return bundle, not_stated, stale, json.loads(bundle.read_text())


def _left_out_lines(not_stated: int, stale: int, newer: int) -> list[str]:
    """Sherlock's lines for a card that leaves a deal out or counts one by an older status (Buzz 7cba021b, 51917e0a)."""
    said = []
    if not_stated:
        said.append("This card is missing 1 of your deals. It was changing when the card was made." if not_stated == 1 else
                    f"This card is missing {not_stated} of your deals. They were changing when the card was made.")
    if newer:
        said.append("This card doesn't count 1 of your deals yet. It was agreed after the card was made." if newer == 1 else
                    f"This card doesn't count {newer} of your deals yet. They were agreed after the card was made.")
    if stale:
        said.append("1 deal on this card may be out of date. It was changing when the card was made." if stale == 1 else
                    f"{stale} deals on this card may be out of date. They were changing when the card was made.")
    return said


#: The line on the own card page when a ruling entered is not on the card it draws (evidencebook-skills#1135).
LAG_SAYS = "A ruling has arrived but is not on this card yet."
LAG_LINE = f"{LAG_SAYS} Open your History card again in a minute."
AGAIN = "Open your History card again in a few minutes."


def _rulings_here(p: pt.Party) -> dict[str, str]:
    """Each deal with a ruling that reached this party, and when it was noted entered ("" not yet): waited for first
    ({} with none, or for a stand-in party with no notes)."""
    import flow
    if not hasattr(p, "notes"):
        return {}
    stop = time.monotonic() + RULING_WAIT_S
    flow.await_entry(p.dir.parent, p, stop)
    flow.await_ruling_stamps(p, stop)
    entered = {n["statement"]["deal_id"]: n.get("committed_at", "") for n in p.notes(flow.RULING_ENTERED)}
    return {**{deal: "" for deal in flow.arrived_rulings(p.dir.parent, p)}, **entered}


#: How long the own card page waits for a ruling to be entered and stamped before it draws without it.
RULING_WAIT_S = 60


def _lacks_a_ruling(doc: dict, ruled: dict[str, str], anchor_time: str, joined: dict[str, dict]) -> bool:
    """Whether the card in ``doc`` was cut before a ruling in ``ruled``, or does not count one yet: one not entered,
    noted after its checkpoint, or on a deal it still shows in dispute; either way it was raised or received."""
    import flow
    rec = doc["records"][0]
    card = doc["disclosures"][rec["capsule_id"]]["agent_input"]
    entries = doc["extensions"]["x-standard-history/v0"].get("deals") or []
    # a card entry names its deal by its book's id, a ruling by the deal id: ``joined`` pairs them
    disputed = {joined.get(d.get("deal"), {}).get("deal_id") for d in entries
                if any(r.get("status") == "in_dispute" for r in d.get("rows", []))}
    return any(not at or flow.later(at, anchor_time) or deal in disputed for deal, at in ruled.items()) \
        or flow.card_lags(card, len(ruled))


def open_page(path: Path) -> bool:
    """Open the page in the default browser (macOS ``open``) only when ``ARD_OPEN_PAGES=1``; True when opened.

    Only a person's run sets it: ``goose/open-windows.py`` puts it in the windows it opens in Goose Desktop. Agent runs,
    tests, the goose command line and ``scripts/skills-check.sh`` leave it unset, so they never open a browser on the host's
    screen; the tool still writes the page and prints its path (#465)."""
    if os.environ.get("ARD_OPEN_PAGES") != "1":
        return False
    try:
        return subprocess.run(["open", str(path)], stdin=subprocess.DEVNULL, capture_output=True, timeout=30).returncode == 0
    except (OSError, subprocess.SubprocessError):
        return False
