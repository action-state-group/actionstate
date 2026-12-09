# SPDX-License-Identifier: Apache-2.0
"""A party's own receipt for a deal as a page (:func:`receipt_page`, capsulectl's own ``deal report --html``,
evidencebook#935), and the words the demo's tools take from capsulectl's report of a deal (:func:`row_lines`,
:func:`countersign_line`).

The page is drawn by capsulectl from its own verify report of the party's copy, with capsule-viewer's receipt page: it says
the other side's half and the book's witness time as capsulectl verified them, and adds nothing. Nothing here computes a
row's status: every line is read from capsulectl's report."""
from __future__ import annotations

from pathlib import Path

import pages
import party as pt
import screens

#: A row both sides said was met whose window to disagree is still open.
MET_SO_FAR = "met so far, as both sides said"
#: What either side can still do on such a row (never said to a hosted guest, evidencebook-skills#990).
CAN_RAISE = "; either side can raise a problem"
#: How each row status reads (evidencebook ``rowstatus``), in this demo's words.
STATUS = {
    "agreed": "met, as both sides said", "agreed_so_far": MET_SO_FAR + CAN_RAISE,
    "uncontested": "met, as one side said and the other did not contest", "waiting": "one side has said; waiting for the other",
    "in_disagreement": "the two sides disagree", "in_dispute": "in dispute, before the adjudicator",
    "ruled": "ruled by the adjudicator", "not_due": "not due yet", "no_statement": "no one said",
    "not_reached": "its date was never set",
}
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


def read_report(p: pt.Party, deal_id: str) -> dict:
    """The deal's report as capsulectl gives it now. A report rests on a checkpoint, and only a seller's agent cuts them
    on its own, so a book with records after its last checkpoint (a buyer's, any time after her step) is refused:
    take the checkpoint then and read again, as the receipt page does before it draws (evidencebook-skills#565). A
    checkpoint that cannot be taken leaves the refusal to the caller, which says why with :func:`unreadable`. Only the
    checkpoint is needed, not the witness's receipt of it, so this does not wait for the witness."""
    try:
        return p.report(deal_id)
    except pt.Refused as exc:
        if NEEDS_CHECKPOINT not in str(exc):
            raise
    try:
        p.stamp()
    except pt.Refused as exc:
        p.log(f"checkpoint before the report of {deal_id}: {exc!r}")
    return p.report(deal_id)


def unreadable(exc: Exception, whose_log: str) -> str:
    """Why a refusal left something unread, in plain words and with no promise of a time (Sherlock2 on #565, Buzz
    3721c0b3): the stamp case, else where the full reason is. The person is told no tool's name and sees no raw refusal,
    which can carry paths, hex or flags (the party's own log, :meth:`Party.log`, holds it); ``whose_log`` is the possessive
    of the party whose log that is ("Maya's", "your")."""
    if NEEDS_CHECKPOINT in str(exc):
        return "it has records newer than its last stamp, and a new stamp could not be made"
    return f"the full reason is in {whose_log} agent log"


class ReceiptError(RuntimeError):
    """No receipt page: capsulectl refused to draw it."""


def _until(row: dict) -> str:
    """The end of the row's window to disagree, as the sealed terms give it ("" when the row carries none)."""
    end = row.get("window_end")
    return f" until {screens.local_time(end, date=True)}" if end else ""


def row_lines(report: dict, record=None, real: bool = False, guest: bool = False) -> list[str]:
    """Each row's status as capsulectl's report says it, in the receipt's words: what the person's agent may say of the
    deal's state (evidencebook-skills#457: "complete" for a deal still open to dispute). Read by the buyer.

    A row that is waiting names the side that spoke (evidencebook-skills#573, Sherlock2's words): the report gives the
    value but not the side, so this reads it from the report's own ``relied_on`` (:func:`_spoke`); where that names no one
    side the row says only "one side". A payment row
    with no statement whose payment the book records never reads "not due yet"; ``record`` is the seller's own signed
    delivery record (:func:`flow.delivery_record`), for the count on a delivery it said was not met.

    For a hosted guest's deal (``guest``) neither a "met so far" row nor a short delivery offers a problem or names its
    date: the guest run takes no dispute (evidencebook-skills#990, Sherlock2's wording). Hosted sellers ship in full now,
    but a delivery sealed short by an earlier build keeps its record (flow.SellerAgent)."""
    lines = []
    for row in report.get("rows", []):
        what = ROWS.get(row["id"], screens.UNKNOWN_ROW)
        status = STATUS.get(row.get("status", ""), row.get("status", ""))
        line = f"{what}: {status}"
        if row.get("status") == "ruled" and row.get("ruling"):
            r = row["ruling"]
            line = f"{what}: the adjudicator ruled it {'not met' if r.get('value') == 'not_met' else 'met'}, against the {r.get('against')}"
        elif row.get("status") == "waiting" and row.get("value"):
            # rowstatus gives a waiting row the value the one side that has said stated (evidencebook rowstatus.go,
            # Waiting); a bare "(met)" after "waiting for the other" read as a contradiction (evidencebook-skills#467)
            said = "met" if row["value"] == "met" else "not met"
            line = _waiting(what, said, row, record, guest)
        elif row.get("status") == "not_due" and row["id"] == pt.PAID and _payment_recorded(row):
            line = f"{what}: recorded on the {'' if real else 'simulated '}rail; neither side has said yet whether it was met"
        elif row.get("status") in ("agreed", "agreed_so_far"):
            # A row both sides said was not met says that, never "met ... (not met)" (Sherlock2 on #997)
            if row.get("value") == "not_met":
                count = f" ({record.shipped} delivered)" if record is not None and row["id"] == pt.DELIVERED else ""
                line = f"{what}: both sides said it was not met{count}"
            elif row["status"] == "agreed_so_far":
                line = f"{what}: {MET_SO_FAR}"
            # "either side can raise a problem until <window end>" (Sherlock2 on #573); never to a guest
            if row["status"] == "agreed_so_far" and not guest:
                line += CAN_RAISE + _until(row)
        elif row.get("value") and not (row["value"] == "met" and row.get("status") == "agreed"):
            line += f" ({'met' if row['value'] == 'met' else 'not met'})"
        lines.append(line)
    return lines


def _spoke(row: dict) -> bool | None:
    """Whether the buyer is the side that spoke on this waiting row, or None. On a row that carries no payment legs, the
    report's own ``relied_on`` names the side of the one statement it rests on; the payment row's list holds both sides'
    legs, so it names no one side."""
    sides = {s.get("side") for s in row.get("relied_on") or []}
    if row.get("id") != pt.PAID and len(sides) == 1 and sides <= {"buyer", "seller"}:
        return sides == {"buyer"}
    return None


def _waiting(what: str, said: str, row: dict, record, guest: bool) -> str:
    """A waiting row's line: who said it and who is waited for. The one side's words follow the report's value."""
    buyer_said = _spoke(row)
    if buyer_said is None:
        return f"{what}: one side has said it was {said}; waiting for the other"
    if buyer_said:
        return f"{what}: you said it was {said}; waiting for the seller to say"
    if row["id"] == pt.DELIVERED and said == "not met":
        count = f" ({record.shipped} delivered)" if record is not None else ""
        offer = "" if guest else f"; you can agree or raise a problem{_until(row)}"
        return f"{what}: the seller said it was not met{count}{offer}"
    return f"{what}: the seller said it was {said}; waiting for you to say"


def _payment_recorded(row: dict) -> bool:
    """Whether the payment row rests on a payment this book holds: capsulectl lists the records it relied on, and
    the settle legs the payment check read are among them (evidencebook ``ReportSource``); a payment the check found
    failed is not one it recorded."""
    return row.get("check") != "failed" and (bool(row.get("relied_on")) or row.get("check") == "passed")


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


def countersign_line(cs: dict | Exception | None, name: str, counterparty: str) -> str:
    """The receipt's countersign line from capsulectl's report of the deal (``countersign``, the stamp evidencebook
    states from its stored countersignatures, ``deal_grade.go`` ``storedCountersignOf``), never computed here: the rung
    ``countersigned`` or ``countersigned_in_part`` with the signer, its time and how far into the party's records it
    reaches; with no rung, ``finding`` says why. Sherlock2's words on #383 (Buzz f903059c)."""
    if isinstance(cs, Exception):
        return f"No countersign line: the report of {whose(name)} records could not be read: {unreadable(cs, whose(name))}."
    if cs is None:
        return f"No countersign line: no report of {whose(name)} records was given."
    rung = cs.get("rung")
    if rung in ("countersigned", "countersigned_in_part"):
        at = cs.get("recomputed_at", "")
        k, n = cs.get("through_step"), cs.get("steps")
        line = (f"Countersigned by {cs.get('signer') or 'a countersigner'}"
                + (f" at {screens.local_time(at, date=True)}" if at else "")
                + ". It signed "
                # "all 3 of your records" when it reaches the whole book; a partial reach keeps its range (Sherlock2, #674)
                + (f"all {n} of" if k == n else f"the first {k} of {n} of")
                + f" {whose(name)} records of this deal: their fingerprints and times, and {whose(name)} payments' amounts, fees, "
                "references and status. It does not "
                f"cover {counterparty}'s records. In this demo the operator runs it and every party, so it "
                "is not independent of them.")
        if rung == "countersigned_in_part" and isinstance(k, int) and isinstance(n, int) and k < n:
            line += f" Records {k + 1} to {n} are not countersigned yet."
        return line
    finding = cs.get("finding", "not_countersigned")
    if finding == "not_countersigned":
        return f"Not countersigned yet: no countersigner has signed {whose(name)} records of this deal."
    # a countersignature is held but does not count: the reason in the words capsule-viewer's receipt uses for the same
    # findings (go/receipt/wording-en.json countersign.reported.*); capsulectl deal_grade.go storedCountersignOf maps a
    # signature that fails to verify to unverified; why one is unchecked: dealStoredCountersignature there
    why = {"self_countersigned": f"it is by {whose(name)} own key, and a self-countersignature is not a check by anyone else",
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
