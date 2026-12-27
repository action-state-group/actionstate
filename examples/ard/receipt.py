# SPDX-License-Identifier: Apache-2.0
"""A party's own receipt for a deal as a page (:func:`receipt_page`, capsulectl's own ``deal report --html``,
evidencebook#935), and the words the demo's tools take from capsulectl's report of a deal (:func:`row_lines`,
:func:`countersign_line`).

The page is drawn by capsulectl from its own verify report of the party's copy, with capsule-viewer's receipt page: it says
the other side's half and the book's witness time as capsulectl verified them, and adds nothing. Nothing here computes a
row's status: every line is read from capsulectl's report."""
from __future__ import annotations

import json
from datetime import datetime
from pathlib import Path

import feeds
import pages
import party as pt
import screens

#: What a chat receipt says once when the payment is simulated (Sherlock on #1783).
SIMULATED = "Simulated payment: no money moved."
ROWS = screens.ROW_WORDS

#: How long the receipt page waits for the witness to take the checkpoint it stamps first.
PAGE_WAIT_S = pt.STAMP_WAIT_S


YOU = "you"


def whose(name: str) -> str:
    """The possessive a receipt line gives the party whose book it is: "your" for the person reading their own receipt
    (a seller's owner, ``YOU``; evidencebook-skills#456), else "<name>'s"."""
    return "your" if name == YOU else f"{name}'s"


#: The words of capsulectl's refusal to report a book that has records after its last checkpoint (evidencebook
#: ``deal_v1_report.go``); a report rests on a checkpoint.
NEEDS_CHECKPOINT = "after its last checkpoint"


def read_report(p: pt.Party, deal_id: str, until: float | None = None) -> dict:
    """The deal's report as capsulectl gives it now. A report rests on a checkpoint, and only a seller's agent cuts them
    on its own, so a book with records after its last checkpoint (a buyer's, any time after her step) is refused:
    take the checkpoint then and read again, as the receipt page does before it draws (evidencebook-skills#565). A
    checkpoint that does not come leaves the refusal to the caller, which says why with :func:`unreadable`. Only the
    checkpoint is needed, not the witness's receipt of it, so this does not wait for the witness."""
    try:
        return p.report(deal_id)
    except pt.Refused as exc:
        if NEEDS_CHECKPOINT not in str(exc):
            raise
    try:
        p.wait_checkpoint(PAGE_WAIT_S, witness=False, **({} if until is None else {"until": until}))
    except pt.Refused as exc:
        p.log(f"checkpoint before the report of {deal_id}: {exc!r}")
    return p.report(deal_id)


def unreadable(exc: Exception, whose_log: str) -> str:
    """Why a refusal left something unread, in plain words and with no promise of a time (Sherlock2 on #565, Buzz
    3721c0b3): the stamp case, else where the full reason is. The person is told no tool's name and sees no raw refusal,
    which can carry paths, hex or flags (the party's own log, :meth:`Party.log`, holds it); ``whose_log`` is the possessive
    of the party whose log that is ("Maya's", "your")."""
    if (old := feeds.old_viewer()) and old in str(exc):  # its command failed: the one repair a person can make (#1783)
        return old
    if NEEDS_CHECKPOINT in str(exc):
        return "it has records newer than its last stamp, and a new stamp could not be made"
    return f"the full reason is in {whose_log} agent log"


class ReceiptError(RuntimeError):
    """No receipt page: capsulectl refused to draw it."""


def shown_rows(p: pt.Party, deal_id: str) -> dict[str, dict]:
    """Each term of the deal as the viewer's receipt page shows it (``capsule-viewer-words receipt-model`` on the party's
    own copy and capsulectl's verify of it), by term: ``{"shown": ..., "words": ...}``. The demo decides no status and
    keeps no status words (evidencebook#1783). Raises :class:`ReceiptError` when the copy or the words cannot be read."""
    bundle = p.bundle(deal_id, wait=pt.STAMP_WAIT_S)
    verified = p.write("receipt-verify.json", p.verify(bundle, report_on_fail=True))
    said = feeds.viewer_says("the receipt's rows", "receipt-model", str(bundle), "--verify", str(verified), keep=False)
    try:
        model = json.loads(said)
        rows = {row["term"]: row for row in model["rows"]}
        # a copy that did not verify is answered too, with no model and no rows: never a receipt of unread terms
        if model["result"]["kind"] != "checked" or model["model"] is None or not rows:
            raise ReceiptError(said)
    except (ValueError, KeyError, TypeError):
        raise ReceiptError(said) from None
    return rows


def _spoke(row: dict) -> bool | None:
    """Whether the buyer is the side that spoke on this waiting row, or None. On a row that carries no payment legs, the
    report's own ``relied_on`` names the side of the one statement it rests on; the payment row's list holds both sides'
    legs, so it names no one side."""
    sides = {s.get("side") for s in row.get("relied_on") or []}
    if row.get("id") != pt.PAID and len(sides) == 1 and sides <= {"buyer", "seller"}:
        return sides == {"buyer"}
    return None


def _text(key: str, **blanks: str) -> str:
    """One of the viewer's receipt sentences (``capsule-viewer-words text``)."""
    args = [a for name, value in blanks.items() for a in ("--set", f"{name}={value}")]
    return feeds.viewer_says("the receipt's sentence", "text", "--key", key, *args)


def _later(end: str | None, as_of: str | None) -> bool:
    """Whether the window's end is after the report's time; False when either is missing or unreadable."""
    try:
        return datetime.fromisoformat(end.replace("Z", "+00:00")) > datetime.fromisoformat(as_of.replace("Z", "+00:00"))
    except (AttributeError, TypeError, ValueError):
        return False


def row_lines(report: dict, shown: dict[str, dict], record=None, real: bool = False, guest: bool = False) -> list[str]:
    """What the chat receipt says of each term, in the viewer's words (Sherlock on evidencebook#1783): ``shown`` is
    :func:`shown_rows`; capsulectl's ``report`` gives the window, the value and the ruling the sentence names. ``record``
    is the seller's own signed delivery record (:func:`flow.delivery_record`), for the count on a delivery not met. A
    hosted guest (``guest``) is offered no dispute (evidencebook-skills#990)."""
    lines, offers = [], []
    for row in report.get("rows", []):
        what = ROWS.get(row["id"], screens.UNKNOWN_ROW)
        term = shown.get(row["id"]) or {}
        kind, words = term.get("shown", ""), term.get("words", "")
        end = row.get("window_end")
        # As the viewer: a dispute is offered only while the window is open at the report's own time.
        until = screens.local_time(end, date=True) if not guest and _later(end, report.get("as_of")) else ""
        offer = f"{_text('deal.tile.problems')} {until}" if until else ""
        others = [other for term_id, other in shown.items() if term_id != pt.PAID]
        counted = row["id"] == pt.DELIVERED and record is not None and \
            (kind == "other_not_met" or kind in ("agreed_not_met", "agreed_so_far_not_met"))
        if counted:
            line = _text("deal.step.perform.counted", count=record.shipped, term=what)
            if offer and row.get("status") != "agreed":
                line += f". {offer}"
        elif kind == "other_not_met":
            line = (_text("deal.top.other_not_met", term=what, until=until) if until
                    else _text("deal.top.other_not_met.nodate", term=what))
        elif kind in ("ruled", "ruled_provisional") and (row.get("ruling") or {}).get("value") == "not_met":
            suffix = ".provisional" if kind == "ruled_provisional" else ""
            against = row["ruling"].get("against")  # null on a ruling that goes against no one side
            line = (_text("deal.problem.ruled" + suffix, term=what, side=_text("deal.side." + against)) if against
                    else _text("deal.problem.ruled.bare" + suffix, term=what))
        elif kind == "payment_recorded" and row["id"] == pt.PAID and others and all(
                other.get("shown") in ("no_statement", "not_due") for other in others):
            line = _text("deal.top.paid_none_said")
        else:
            line = f"{what}: {words or screens.UNKNOWN_ROW}"
            if offer and kind in ("agreed_so_far", "agreed_so_far_not_met"):
                line += f". {offer}"
        lines.append(line.rstrip("."))
        offers.append(offer)
    # one term to a line; a dispute offer that more than one line ends with is said once, after them
    for offer in dict.fromkeys(o for o in offers if o):
        ending = [i for i, line in enumerate(lines) if line.endswith(f". {offer}")]
        if len(ending) > 1:
            for i in ending:
                lines[i] = lines[i].removesuffix(f". {offer}")
            lines.append(offer)
    if lines and not real and not any("no money moved" in line for line in lines):
        lines.append(SIMULATED.rstrip("."))
    return lines


def sealed_seller(copy: dict, *, domain: bool = True) -> str:
    """The seller's name (and domain) the buyer sealed, as the buyer's own keep copy carries them in its x-deal-v1
    extension's ``book.opening`` (evidencebook#1174), or "" when the copy carries no usable name. Read only from a copy
    ``capsulectl verify`` found VALID, whose check of the opening (evidencebook ``VerifyReportBundle``) is the one that
    makes the name the buyer's sealed one (the chat line relies on that result and does not repeat the check); a blank or
    non-text name is no name. ``domain=False`` gives the name alone (a History row names the other side by it)."""
    ext = copy.get("extensions")
    book = ext.get("x-deal-v1", {}).get("book") if isinstance(ext, dict) and isinstance(ext.get("x-deal-v1"), dict) else None
    seller = book.get("opening", {}).get("seller") if isinstance(book, dict) and isinstance(book.get("opening"), dict) else None
    if not isinstance(seller, dict):
        return ""

    def text(member: str) -> str:
        opened = seller.get(member)
        value = opened.get("text") if isinstance(opened, dict) else None
        return value.strip() if isinstance(value, str) else ""
    name, site = text("name"), text("domain")
    return f"{name} ({site})" if name and site and domain else name


def countersign_line(cs: dict | Exception | None, name: str) -> str:
    """The receipt's countersign line from capsulectl's report of the deal (``countersign``, the stamp evidencebook
    states from its stored countersignatures, ``deal_grade.go`` ``storedCountersignOf``), never computed here: the rung
    ``countersigned`` or ``countersigned_in_part`` with the signer, its time and capsulectl's own ``covers`` sentence
    (quoted as the party's receipt's when ``name`` is not the person reading, since it says "your"); with no rung,
    ``finding`` says why. Sherlock2's words on #383 (Buzz f903059c), coverage as capsulectl words it (#785)."""
    if isinstance(cs, Exception):
        return f"No countersign line: the report of {whose(name)} records could not be read: {unreadable(cs, whose(name))}."
    if cs is None:
        return f"No countersign line: no report of {whose(name)} records was given."
    rung = cs.get("rung")
    if rung in ("countersigned", "countersigned_in_part"):
        at = cs.get("recomputed_at", "")
        k, n = cs.get("through_step"), cs.get("steps")
        covers = cs.get("covers", "")
        if covers and name != YOU:
            covers = f'{whose(name)} receipt says: "{covers}"'
        line = (f"Countersigned by {cs.get('signer') or 'a countersigner'}"
                + (f" at {screens.local_time(at, date=True)}" if at else "")
                + ". " + (f"{covers} " if covers else "")
                + "In this demo the operator runs it and every party, so it is not independent of them.")
        if rung == "countersigned_in_part" and isinstance(k, int) and isinstance(n, int) and k < n:
            line += f" Records {k + 1} to {n} are not countersigned yet."
        return line
    finding = cs.get("finding", "not_countersigned")
    if finding == "not_countersigned":
        return f"Not countersigned yet: no countersigner has signed {whose(name)} records of this deal."
    # a countersignature is held but does not count: the reason in the words capsule-viewer's receipt uses for the same
    # findings (go/receipt/wording-en.json countersign.reported.*); capsulectl deal_grade.go storedCountersignOf maps a
    # signature that fails to verify to unverified; why one is unchecked: dealStoredCountersignature there
    why = {"self_countersigned": "it is by a key that signs a record in this Bundle, or by one named as its producer's, "
                                 "and a self-countersignature is not a check by anyone else",
           "unresolved_signer": "its signer is not listed in the countersigner directory, so who signed is unknown",
           "unverified": "it does not verify, or it is of a type that is not checked",
           }.get(finding, "it could not be checked: there is no usable countersigner directory, the one there could not "
                          "be read, or the countersigned copy stored there does not verify")
    return (f"Not countersigned: a countersignature is held for {whose(name)} records of this deal, but it does not "
            f"count: {why}.")


def receipt_page(p: pt.Party, name: str, deal_id: str, *, rail: str, seller: bool, guest: bool = False) -> Path:
    """Write the party's receipt page for a deal, and return its path: capsulectl's own page
    (``capsulectl deal report --html``, evidencebook#935), drawn with capsule-viewer's Go receipt package. A hosted guest run's page (``guest``) is drawn with ``--guest-run``,
    so it offers and announces no dispute (evidencebook-skills#990). A capsulectl that refuses the flag gives no page:
    never drawn without it."""
    out = pages.path(p.name, f"receipt-{deal_id}")
    # with the hosted witness's directory, so the page says the book's witness time capsulectl verified
    args = ("report", "--deal", deal_id, "--html", str(out),
            "--witness-directory", p.write("witnesses.json", pt.witness_directory()), *p.ruling_args(deal_id),
            *(("--guest-run",) if guest else ()))
    # A page rests on a checkpoint, and says the witness time only once the witness has taken it: stamp now and
    # wait for the witness, as the card page does. If it does not take the stamp in time the page is still drawn,
    # without the witness line, since capsulectl says only what it verified.
    try:
        p.wait_checkpoint(PAGE_WAIT_S)
    except pt.Refused:
        pass
    try:
        p.run(*args)
    except pt.Refused as exc:
        raise ReceiptError(str(exc)) from None
    return out
