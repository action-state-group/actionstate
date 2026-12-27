# SPDX-License-Identifier: Apache-2.0
"""The x-deal-v1 deal book's status provider (design §8.1, §8.2), as Go's
``dealprofile/xdealv1`` ``status_provider.go`` (``StatusProvider``) and the
report it computes from a shelf (``report.go``, ``StatusProvider.Report``).

At each stamp the shelf asks it, through :meth:`StatusProvider.book_values`,
for a v1 deal book's profile, link value and status value; before each
stamp it names every counted ruling still unnamed
(:meth:`StatusProvider.before_stamp`). :meth:`StatusProvider.report` is a
copy of the v1 report of a deal book from what the shelf holds now.
"""
from __future__ import annotations

import json
from dataclasses import dataclass
from datetime import datetime
from typing import Any, Callable

from agent_action_capsule.canonical import jcs

from capsule_evidence_store.errors import BusyError, CorruptError
from ..names import AUDIENCE_ADJUDICATOR, AUDIENCE_COUNTERPARTY, AUDIENCE_KEEP
from .check import Record, StageError, check_agreement, digest, encode
from .names import (KIND_AGREEMENT, KIND_CHALLENGE, PROFILE, TYPE_AGREE, TYPE_CHALLENGE_DECISION, TYPE_DISPUTE, TYPE_PROPOSE, TYPE_RULING, TYPE_SETTLE,
                    TYPE_STATEMENT)
from .naming import (_branch_to as branch_to, _named_by_adjudicator, agreement_logs, agreement_record_id, choose_counterparty_log, counted, counted_with, logs_of,
                     name_all_rulings, named_branch)
from .payment import PaymentInput, _settlement_member, payment_check
from .report import build_report_rows
from .report_bundle import ReportBook, replacement_of
from .book_links import drop_unlinked, follows, not_counted_records
from .sent import SENT_LOG_PREFIX, SETTLEMENT_MEMBER, _record_members, book_pair, payment_rows, unchecked_rows, verify_book, verify_sent
from .status import _decisions_in, build_status

__all__ = ["StatusProvider"]

_SIDE_OFFERER = "offerer"


# Why the other side's agreement is not taken (the report's rests_on.counterparty_refused).
REFUSED_NAMES_ANOTHER = "names_another"
REFUSED_NAMES_NO_ONE = "names_no_one"
# A record the holder's own records name cannot be followed to the first record of its branch, and the records held
# do not settle whether that first record names the holder (Go ``RefusedNotTraced``).
REFUSED_NOT_TRACED = "not_traced"
# The agreement's rows, witnesses, adjudicator or forums are not those of the offer it cites.
REFUSED_DIFFERS_FROM_OFFER = "differs_from_offer"


def shelf_offers(shelf: Any, journal: Any = None) -> Callable[[str], Record | None]:
    """Finds, on the holder's shelf, the offer an agreement cites: one received sent whole, or the holder's own in
    its journal, newest first; None when it is not held. A journal record that cannot be read is raised when the
    offer is not found (Go ``offerLookup``)."""
    found: dict[str, Record | None] = {}

    def read(d: str) -> Record | None:
        from .holder import _V1, _v1_payload

        for h in shelf.held_first(SENT_LOG_PREFIX + d):
            try:
                s = verify_sent(h.record)
            except (ValueError, StageError):
                continue
            if s.digest == d:
                return s.record
        jr = journal if journal is not None else shelf.journal()
        unread = None
        for r in reversed(jr.records()):
            try:
                rec, kind = _v1_payload(jr, r)
            except Exception as exc:  # noqa: BLE001 - raised below when the offer is not found
                unread = exc
                continue
            if kind == _V1 and rec.record_type == TYPE_PROPOSE and digest(rec) == d:
                return rec
        if unread is not None:
            raise unread
        return None

    def of(d: str) -> Record | None:
        if d not in found:
            found[d] = read(d)
        return found[d]

    return of


def agreement_fault(rec: Record, holder: str, offer_of: Callable[[str], Record | None] | None) -> str:
    """Why an agreement of the other side does not count for ``holder``: it does not name it, or its rows,
    witnesses, adjudicator or forums are not those of the offer it cites; or "". An agreement citing an offer that
    is not held is left to the checks that need that offer (Go ``agreementFault``)."""
    if rec.record_type != TYPE_AGREE:
        return ""
    ag = rec.body
    if not (ag.get("counterparty_layer") is True and ag.get("counterparty_key") == holder):
        return REFUSED_NAMES_ANOTHER if isinstance(ag.get("counterparty_key"), str) else REFUSED_NAMES_NO_ONE
    offer = offer_of(ag["offer"]["digest"]) if offer_of is not None else None
    if offer is None:
        return ""
    try:
        # What the agreement saw is its own here: whether it joins the holder's agreement is the start rule's.
        check_agreement(rec, offer, rec.block.get("seen") or "")
    except (ValueError, StageError):
        return REFUSED_DIFFERS_FROM_OFFER
    return ""


def _seen_of(records) -> list[str]:
    """The record ids ``records`` name in seen."""
    return [r.block["seen"] for r in records if r.block.get("seen")]


def naming_holder(held: list, sender: str, holder: str, own_seen: list[str],
                  offer_of: Callable[[str], Record | None] | None = None) -> tuple[list, str]:
    """The agreement of ``sender``'s that counts, or why none does: ``held``, or ``held`` without any agreement log
    of ``sender``, and why. Every agreement of ``sender``'s that decides must name ``holder`` as a party with records
    of its own and match the offer it cites (:func:`agreement_fault`). Those are the first one received (the first of
    the log received first) and the one the holder's own records name in seen (``own_seen``): the first record of
    each branch they name. A later agreement that does name ``holder`` does not replace one that does not (Go
    ``namingHolder``)."""
    first_log = choose_counterparty_log(held, sender, [])[0]
    logs = agreement_logs(held, sender)
    received = {lg: min(h.received_at for h in held if h.received.sender_key == sender and h.received.log_id == lg) for lg in logs}
    reads: dict = {}
    opening: dict = {}
    # What the records name, by log, taken before any record is set aside: a named record that reads no further still
    # names its log.
    named: dict = {}
    firsts = []
    for h in held:
        rr = h.received
        if rr.sender_key != sender:
            continue
        if rr.digest in own_seen:
            named.setdefault(rr.log_id, []).append(rr.digest)
        try:
            b = verify_book(h.record)
        except (ValueError, StageError):
            continue
        if b.record_id == rr.digest:
            reads.setdefault(rr.log_id, {})[b.record_id] = b
        r = b.record
        if rr.position != 1 or r.record_type != TYPE_AGREE or r.body["kind"] != KIND_AGREEMENT:
            continue
        opening.setdefault(rr.log_id, {})[b.digest] = r
        # Receipt times are compared to the microsecond in every implementation: a log whose first receipt reads as
        # equal to the first one's decides too (Go ``receivedAt``).
        if first_log and received.get(rr.log_id) == received[first_log]:
            firsts.append((rr.log_id != first_log, rr.log_id, h.received_at, r))
    # Of each such log the first received decides: a fork's later one changes nothing, unless the holder's records
    # name its branch; of receipts that read as equal, one that does not name the holder refuses.
    at = {lg: min(f[2] for f in firsts if f[1] == lg) for _, lg, _, _ in firsts}
    agreements = [ag for _, lg, t, ag in sorted(firsts, key=lambda f: f[:2]) if t == at[lg]]
    unknown = False
    for log_id in sorted(named):
        of = reads.get(log_id, {})
        # The agreement each named record cites, read before an unlinked record is set aside.
        cites = {s: of[s].record.block.get("agreement_ref") for s in named[log_id] if s in of}
        drop_unlinked(of)
        for seen in named[log_id]:
            branch = branch_to(of, seen)
            if branch is None:
                # A record between is not held. The named record still cites its book's agreement: a first record held
                # with that digest is the one. Otherwise which it is is not known.
                ref = cites.get(seen)
                cited = opening.get(log_id, {}).get(ref["digest"]) if ref else None
                if cited is not None:
                    agreements.append(cited)
                else:
                    unknown = True
            elif branch[0].record.record_type == TYPE_AGREE and branch[0].record.body["kind"] == KIND_AGREEMENT:
                agreements.append(branch[0].record)
    why = ""
    for rec in agreements:
        fault = agreement_fault(rec, holder, offer_of)
        # A naming reason is said before differs_from_offer, and of two alike the earlier.
        if not why or (why == REFUSED_DIFFERS_FROM_OFFER and fault):
            why = fault
    # What is known against one is said before what is not known.
    if not why and unknown:
        why = REFUSED_NOT_TRACED
    if not why:
        return held, ""
    return [h for h in held if h.received.sender_key != sender or h.received.log_id not in logs], why


@dataclass
class _Own:
    """A record of the holder's book (Go ``ownRecord``): the status record
    and its book pair."""

    rec: dict
    pair: bytes


class StatusProvider:
    """A v1 deal book's values at each stamp (Go ``StatusProvider``).

    ``shelf`` is the shelf it serves. ``offer_pair(offer_digest)`` returns
    the offer's sent pair as the host sent or received it (the library keeps
    no sent Capsule); ``None``, or a ``None`` pair, leaves a payment row's
    check not run. ``replacements(deal_id)`` returns the replacement offers
    the host holds that name an agreement of that deal, each as ``(records,
    closed)``: ``records`` as :attr:`.report_bundle.ReportBook.replacement`,
    ``closed`` when declined or cancelled (actionstate#3809)."""

    def __init__(self, shelf: Any = None, offer_pair: Callable[[str], bytes | None] | None = None,
                 replacements: Callable[[str], list] | None = None) -> None:
        self.shelf = shelf
        self.offer_pair = offer_pair
        self.replacements = replacements

    # -- what a stamp asks ---------------------------------------------------------------

    def before_stamp(self, at: datetime) -> None:
        """Names every counted ruling the holder holds that its deal book
        does not name yet (Go ``BeforeStamp``, :func:`.naming.name_all_rulings`)."""
        if self.shelf is None:
            raise ValueError("xdealv1: the status provider has no shelf")
        name_all_rulings(self.shelf, at)

    def book_values(self, inp: Any) -> tuple[str, dict, dict] | None:
        """A v1 deal book's ``(profile, link value, status value)``, ``None``
        for any other book (Go ``BookValues``)."""
        if self.shelf is None:
            raise ValueError("xdealv1: the status provider has no shelf")
        got = self._status_books(inp)
        if got is None:
            return None
        books, link, _, _ = got
        return PROFILE, link, build_status(books)

    # -- the books -----------------------------------------------------------------------

    def _status_books(self, inp: Any) -> tuple[dict, dict, dict | None, dict[str, bytes]] | None:
        """What the status value is built from, as Go's ``StatusBooks``
        writes it, with the link value and the counterparty's counted prefix
        a report rests on and the book pair of each record read, by record id:
        the holder's own records and every record held for the deal (Go
        ``statusBooks``); ``None`` for a book that is not a v1 deal book."""
        own = self._own_book(inp)
        if not own:
            return None
        first = own[0].rec["record"]
        ag, deal = first.body, first.block["deal_id"]
        offer = self._offer(inp.journal, ag["offer"]["digest"])
        keys = [w["key_id"] for w in ag["witnesses"] or []]
        for i, o in enumerate(own):
            o.rec["time"] = self._own_time(inp, i + 1, keys)
        held = self.shelf.held_by_deal(deal)
        # A book whose agreement does not name us is not the other side's book of this deal: nothing of it
        # starts, counts or is stamped by both (Go ``namingHolder``).
        if isinstance(ag["counterparty_key"], str):
            held, _ = naming_holder(held, ag["counterparty_key"], verify_book(own[0].pair).key_id,
                                    _seen_of(o.rec["record"] for o in own), shelf_offers(self.shelf, inp.journal))
        link: dict = {"last_received": None, "checked_over": []}
        theirs: list = []
        their_log, prefix, others, basis = "", None, [], ""
        counterpart: list[dict] = []
        proof_held = False
        key = ag["counterparty_key"]
        if isinstance(key, str):
            own_seen = [o.rec["record"].block["seen"] for o in own if o.rec["record"].block.get("seen")]
            log, others, basis = choose_counterparty_log(held, key, own_seen)
            if log:
                their_log = log
                theirs, prefix = counted_with(self.shelf, held, key, their_log)
                # Forked at its first record, so nothing is counted: the branch
                # the holder's own book names is read (evidencebook#878).
                if prefix.fork_at == 1 and not theirs:
                    theirs = named_branch(held, key, their_log, own_seen)
            for i, t in enumerate(theirs):
                counterpart.append({"record": t.record, "record_id": t.record_id,
                                    "time": self._received_time(inp, their_log, i + 1, keys)})
            if theirs:
                last = theirs[-1]
                link["last_received"] = {"log_id": their_log, "size": len(theirs), "record_digest": last.record_id}
                from .holder import proof_covers

                proof_held = proof_covers(self.shelf, key, their_log, theirs[0].record_id, theirs[0].record.body)
        case_book: list[dict] = []
        conflicting: list[str] = []
        unnamed, decisions_unnamed = 0, 0
        adj = ag["adjudicator"]
        if isinstance(adj, dict):
            case_book, conflicting, unnamed, decisions_unnamed = _case_book(self.shelf, held, adj["key_id"], [o.rec for o in own],
                                                         counterpart)
        payments, other_terms = self._payments(offer, ag, own, theirs)
        over = sorted({d for r in payments.values() for d in r.checked_over})
        link["checked_over"] = over
        books: dict = {"offer": _value(offer), "own": [_status_record(o.rec) for o in own],
                       "counterpart": [_status_record(r) for r in counterpart],
                       "case_book": [_status_record(r) for r in case_book], "proof_held": proof_held}
        if conflicting:
            books["conflicting_final_rulings"] = conflicting
        if payments:
            books["payments"] = {row: r.value() for row, r in payments.items()}
        if other_terms:
            books["other_terms"] = other_terms
        if unnamed:
            books["rulings_unnamed"] = unnamed
        if decisions_unnamed:
            books["challenge_decisions_unnamed"] = decisions_unnamed
        cp = None
        # Nothing read of a forked book (the holder names no branch): the fork
        # is still shown, with nothing counted.
        if theirs or (their_log and prefix.fork_at > 0):
            cp = {"log_id": their_log, "counted": len(theirs), "last": theirs[-1].record_id if theirs else "",
                  "fork_at": prefix.fork_at}
        if cp is not None and others:
            conflict: dict = {"basis": basis, "others": [
                {"log_id": lg, "record_id": agreement_record_id(held, key, lg)} for lg in others]}
            if theirs:
                conflict["agreement"] = theirs[0].record_id
            cp["conflict"] = conflict
        pairs = {o.rec["record_id"]: o.pair for o in own}
        for h in held:
            pairs.setdefault(h.received.digest, h.record)
        return books, link, cp, pairs

    def _own_book(self, inp: Any) -> list[_Own]:
        """The holder's book through its handle, ``[]`` when it is not opened
        by a v1 agreement; a record not readable now ends the read (Go
        ``ownBook``)."""
        from .holder import _V1, _v1_payload

        if inp.book is None or inp.journal is None:
            return []
        out: list[_Own] = []
        for i, r in enumerate(inp.book.records()):
            rec, kind = _v1_payload(inp.book, r)
            if kind != _V1:
                if i == 0:
                    return []
                break
            if i == 0 and (rec.record_type != TYPE_AGREE or rec.body["kind"] != KIND_AGREEMENT):
                return []
            stored = inp.book._stored[r.record_id]
            pair = book_pair(jcs(stored.capsule), stored.envelope, stored.header, encode(rec)[0])
            out.append(_Own({"record": rec, "record_id": r.record_id, "time": None}, pair))
        return out

    def _offer(self, journal: Any, d: str) -> Record:
        """The offer whose record digest is ``d``: the holder's own, in its
        journal, or the one it received sent whole (Go ``offer``)."""
        from .holder import _V1, _v1_payload

        for r in journal.records():
            rec, kind = _v1_payload(journal, r)
            if kind == _V1 and rec.record_type == TYPE_PROPOSE and digest(rec) == d:
                return rec
        for h in self.shelf.held_first(SENT_LOG_PREFIX + d):
            try:
                s = verify_sent(h.record)
            except (ValueError, StageError):
                continue
            if s.digest == d:
                return s.record
        raise ValueError(f"xdealv1: status: the deal's offer {d} is not held")

    def _own_time(self, inp: Any, seq: int, keys: list[str]) -> Any:
        """The time of the holder's record at ``seq`` (Go ``ownTime``): from a
        named witness, else the first stamp covering it, else this stamp."""
        t = self.shelf.record_time_by_key(inp.book_id, seq, keys)
        if t is not None:
            return _known(t)
        n = self.shelf.record_stamp(inp.book_id, seq)
        return _stamp(n if n is not None else inp.n)

    def _received_time(self, inp: Any, log_id: str, pos: int, keys: list[str]) -> Any:
        """The time the holder's stamps give the counterparty's record at
        ``pos`` (Go ``receivedTime``)."""
        t = self.shelf.received_record_time_by_key(inp.book_id, log_id, pos, keys)
        if t is not None:
            return _known(t)
        n = self.shelf.received_record_stamp(inp.book_id, log_id, pos)
        return _stamp(n if n is not None else inp.n)

    def _payments(self, offer: Record, ag: dict, own: list[_Own], theirs: list) -> tuple[dict, list[str]]:
        """Each payment row's check over both books, when the host gives the
        offer's sent pair (Go ``payments``), and the settles held under other
        terms (Go ``otherTermsSettles``)."""
        rows = payment_rows(offer.body["terms_rows"])
        unchecked = unchecked_rows(offer.body["terms_rows"])
        if not (rows or unchecked):
            return {}, []
        od = digest(offer)
        pair = None if self.offer_pair is None else self.offer_pair(od)
        if pair is None:
            # No leg's terms can be read without the offer's pair.
            legs = [o.pair for o in own] + [t.pair for t in theirs]
            return {}, other_terms_settles(None, legs, True) if unchecked else []
        acceptor = ""
        if ag["side"] == _SIDE_OFFERER:
            if isinstance(ag["counterparty_key"], str):
                acceptor = ag["counterparty_key"]
        else:
            try:
                acceptor = verify_book(own[0].pair).key_id
            except (ValueError, StageError):
                acceptor = ""
        legs = [o.pair for o in own] + [t.pair for t in theirs]
        out = {}
        for row in rows:
            try:
                res = payment_check(PaymentInput(pair, od, acceptor, row, legs))
            except StageError:
                if acceptor == "":
                    continue  # no acceptor key known yet: not run
                raise
            out[row] = res
        # Only a report row with a payment check, or with refunds none runs
        # on, reads settle legs (Go).
        return out, other_terms_settles(pair, legs, len(rows) != 1) if out or unchecked else []

    # -- the report ----------------------------------------------------------------------

    def report(self, log_id: str, copy: dict) -> dict:
        """A copy of the v1 report of the holder's deal book ``log_id`` (Go
        ``StatusProvider.Report``), from what the shelf holds now, at the
        book's latest checkpoint, which must cover the whole book. It writes
        nothing; it takes the shelf's locks, so it is never called from a
        stamp or a receive."""
        return self.report_with_book(log_id, copy)[0]

    def report_with_book(self, log_id: str, copy: dict) -> tuple[dict, ReportBook]:
        """:meth:`report` with the book pairs the report rests on, read in
        the same snapshot (Go ``StatusProvider.ReportWithBook``; design §9,
        "The bundle extension"): the holder's agreement at seq 1 and every
        record the report's rows rely on, whether the copy lists its rows or
        not. The host carries them as the x-deal-v1 bundle extension's book
        (:class:`.report_bundle.ReportBundle`) beside the sealed report."""
        from .holder import _V1, _v1_payload

        if self.shelf is None:
            raise ValueError("xdealv1: the status provider has no shelf")
        book = self.shelf.open(log_id)
        first = [r for r in book.records() if r.seq == 1]
        not_v1 = ValueError(f"xdealv1: report: book {log_id} is not an x-deal-v1 deal book")
        if len(first) != 1:
            raise not_v1
        rec, kind = _v1_payload(book, first[0])
        if kind != _V1 or rec.record_type != TYPE_AGREE or rec.body["kind"] != KIND_AGREEMENT:
            raise not_v1
        journal = self.shelf.existing_journal()
        if journal is None:
            raise ValueError("xdealv1: report: the shelf has no journal, which holds the deal's offer")
        book_id = first[0].record_id
        # The offer the agreement cites, as the holder holds its sent pair,
        # for a keep or counterparty copy (u561): none when the host gives
        # no pair.
        offer = None
        if self.offer_pair is not None and copy["audience"] != AUDIENCE_ADJUDICATOR:
            offer = self.offer_pair(rec.body["offer"]["digest"])
        for _ in range(3):
            got = self._report_books(log_id, book_id, book, journal)
            if got is not None:
                held = [] if self.replacements is None else self.replacements(rec.block["deal_id"])
                return _report_with_book(*got, copy, offer, held)
        raise BusyError(f"report: book {log_id} kept changing while it was read")

    def _report_books(self, log_id: str, book_id: str, book: Any, journal: Any) -> tuple[dict, dict[str, bytes]] | None:
        """One snapshot of what a report rests on, as Go's ``ReportBooks``
        writes it with the book pair of each record read, by record id;
        ``None`` when the book moved during the read (Go ``reportBooks``)."""
        from capsule_evidence_store.shelf_stamp import StatusInput

        cps = book.checkpoints()
        size = book.size()
        if not cps or cps[-1].entries != size:
            raise ValueError(f"xdealv1: report: book {log_id} has no checkpoint at its size {size}; "
                             "a stamp checkpoints it")
        cp = cps[-1]
        got = self._status_books(StatusInput(0, book_id, log_id, book, journal))
        if got is None:
            raise ValueError(f"xdealv1: report: book {log_id} is not an x-deal-v1 deal book")
        books, _, counterpart, pairs = got
        if book.size() != size:
            return None
        if len(books["own"]) != size:
            raise ValueError(f"xdealv1: report: book {log_id} holds a record past seq {len(books['own'])} "
                             "that is not a readable x-deal-v1 record")
        first = verify_book(pairs[books["own"][0]["record_id"]]).record
        ag = first.body
        signers = [ag["counterparty_key"]] if isinstance(ag.get("counterparty_key"), str) else []
        if isinstance(ag.get("adjudicator"), dict):
            signers.append(ag["adjudicator"]["key_id"])
        deal = first.block["deal_id"]
        held = self.shelf.held_by_deal(deal)
        unfit = not_counted_records(held, signers)
        refused = ""
        if isinstance(ag.get("counterparty_key"), str) and counterpart is None:
            _, refused = naming_holder(held, ag["counterparty_key"], verify_book(pairs[books["own"][0]["record_id"]]).key_id,
                                       [s for o in books["own"] if (s := o["record"][PROFILE].get("seen"))], shelf_offers(self.shelf, journal))
        return {**({"NotCounted": unfit} if unfit else {}), **({"Refused": refused} if refused else {}), "Books": books, "Stamps": None, "Counterpart": counterpart,
                "Own": {"log_id": log_id, "size": size, "last": books["own"][-1]["record_id"]},
                "Checkpoint": {"log_id": log_id, "mmr_size": cp.tree_size, "root": cp.root},
                "Fact": self._fact_current(book_id, books)}, pairs

    def _fact_current(self, book_id: str, books: dict) -> dict | None:
        """The book's last status fact against the status value the books
        build now, in JCS form; ``None`` before its first fact (Go
        ``factCurrent``)."""
        last = None
        for f in self.shelf.openings(book_id, "owner"):
            if f.status_opening is not None:
                last = f.status_opening
        if last is None:
            return None
        now = jcs(build_status(books))
        try:
            was = jcs(last.value)
        except Exception as exc:  # noqa: BLE001 - a stored opening JCS refuses
            raise CorruptError(f"book {book_id}'s last status opening: {exc}") from None
        return {"current": now == was}


def _report_with_book(rb: dict, pairs: dict[str, bytes], copy: dict,
                      offer: bytes | None = None, held: list = ()) -> tuple[dict, ReportBook]:
    """The report and its book from ``pairs``, the book pair of each record
    the snapshot read, by record id, and ``offer``, the offer's sent pair a
    keep or counterparty copy carries (Go ``reportWithBook``)."""
    r, rows = build_report_rows(rb, copy)

    def pair(rid: str) -> bytes:
        if rid not in pairs:
            raise ValueError(f"xdealv1: report: no book pair read for record {rid}")
        return pairs[rid]

    agreement = pair(rb["Books"]["own"][0]["record_id"])
    relied = {src["record"]: pair(src["record"]) for row in rows for src in row["relied_on"]}
    # The new offer and agreements carry the new terms: only the two sides'
    # own copies, which hold them already, carry them.
    replacement = None
    if held and copy["audience"] in (AUDIENCE_KEEP, AUDIENCE_COUNTERPARTY):
        first = verify_book(agreement)
        member, replacement = replacement_of(first, first.record.body, held)
        if member is not None:
            r["replacement"] = member
    return r, ReportBook(agreement, relied, offer, replacement=replacement)


def _stamp(n: int) -> Any:
    """Go's ``StampTime(n)`` as it marshals: ``{"stamp": n}``, or null for
    0 (no stamp: a report reads no stamp of its own)."""
    return {"stamp": n} if n else None


def _known(unix_seconds: int) -> str:
    """Go's ``time.Unix(t, 0).UTC().Format(time.RFC3339)`` for any integer,
    a year past 9999 or before 1 included (Go's ``2006`` layout: at least
    four digits, a minus sign before a negative year)."""
    days, rem = divmod(unix_seconds, 86400)
    # Howard Hinnant's civil_from_days, on the proleptic Gregorian calendar.
    z = days + 719468
    era = z // 146097
    doe = z - era * 146097
    yoe = (doe - doe // 1460 + doe // 36524 - doe // 146096) // 365
    y = yoe + era * 400
    doy = doe - (365 * yoe + yoe // 4 - yoe // 100)
    mp = (5 * doy + 2) // 153
    d = doy - (153 * mp + 2) // 5 + 1
    m = mp + 3 if mp < 10 else mp - 9
    y += m <= 2
    year = f"-{-y:04d}" if y < 0 else f"{y:04d}"
    hh, rem = divmod(rem, 3600)
    mm, ss = divmod(rem, 60)
    return f"{year}-{m:02d}-{d:02d}T{hh:02d}:{mm:02d}:{ss:02d}Z"


def _value(r: Record) -> Any:
    return r.value


def _status_record(r: dict) -> dict:
    """A status record as Go's ``StatusRecord`` writes it."""
    return {"record": _value(r["record"]), "record_id": r["record_id"], "time": r["time"]}


def _case_book(shelf: Any, held: list, adjudicator: str, own: list[dict],
               theirs: list[dict]) -> tuple[list, list, int, int]:
    """The adjudicator's rulings and challenge decisions either side has named
    arriving, timed by the earliest naming; the rows whose case book forked
    with different first final rulings; and how many counted rulings, and how
    many decisions, neither book names (Go ``caseBook``)."""
    records: list[dict] = []
    conflicting: set[str] = set()
    for log_id in logs_of(held, adjudicator, lambda r: r.record_type == TYPE_RULING):
        for h in counted(shelf, held, adjudicator, log_id):
            if h.record.record_type in (TYPE_RULING, TYPE_CHALLENGE_DECISION):
                records.append({"record": h.record, "record_id": h.record_id, "time": None})
        conflicting.update(_forked_finals(held, adjudicator, log_id))
    out = _named_rulings(records, own, theirs)

    def decisions(rs: list) -> int:
        return sum(1 for r in rs if r["record"].record_type == TYPE_CHALLENGE_DECISION)

    d, named_d = decisions(records), decisions(out)
    unnamed = (len(records) - d) - (len(out) - named_d)
    out = _without_discarded(records, out, own, theirs)
    return out, sorted(conflicting), unnamed, d - named_d


def _without_discarded(records: list[dict], named: list[dict], own: list[dict], theirs: list[dict]) -> list[dict]:
    """``named`` without what the case books' decisions discard, read over
    every record of them, the unnamed ones too: a replacement, and a decision
    on a challenge another one took (Go ``withoutDiscarded``)."""
    entries = [(r["record"], digest(r["record"])) for r in records]
    challenged = {digest(r["record"]): r["record"].body["ruling"]["digest"] for book in (own, theirs) for r in book
                  if r["record"].record_type == TYPE_DISPUTE and r["record"].body.get("kind") == KIND_CHALLENGE
                  and r["record"].body.get("ruling") is not None}
    _, _, never, later = _decisions_in(entries, challenged, set())
    drop = never | {entries[i][1] for i in later}
    return [r for r in named if digest(r["record"]) not in drop]


def _named_rulings(rulings: list[dict], own: list[dict], theirs: list[dict]) -> list[dict]:
    """The case book records either book names arriving, in case book order,
    each timed by the earliest naming (Go ``namedRulings``)."""
    # By the member named and the digest: a naming times only a record of its
    # kind.
    named_at: dict[tuple[str, str], Any] = {}
    for book in (own, theirs):
        for r in book:
            d = _named_by_adjudicator(r["record"])
            if d and (d not in named_at or _earlier(r["time"], named_at[d])):
                named_at[d] = r["time"]
    out = []
    for r in rulings:
        member = "ruling" if r["record"].record_type == TYPE_RULING else "challenge_decision"
        d = (member, digest(r["record"]))
        if d in named_at:
            out.append({**r, "time": named_at[d]})
    return out


def _earlier(a: Any, b: Any) -> bool:
    """Whether naming time ``a`` is earlier than ``b`` (Go ``earlier``): a
    known time before a stamp, else the earlier known time or the lower
    stamp."""
    ak, bk = isinstance(a, str), isinstance(b, str)
    if ak and bk:
        return a < b
    if ak or bk:
        return ak
    return (a or {}).get("stamp", 0) < (b or {}).get("stamp", 0)


def _forked_finals(held: list, adjudicator: str, log_id: str) -> list[str]:
    """The rows whose first final ruling differs between two branches of the
    adjudicator's case book held (Go ``forkedFinals``): each branch, from
    position 1 to a record no other held record follows, unbroken, applies
    its own first final ruling per row."""
    nodes: dict[str, tuple[str, dict | None]] = {}
    reads: dict = {}
    followed: set[str] = set()
    for h in held:
        rr = h.received
        if rr.sender_key != adjudicator or rr.log_id != log_id:
            continue
        try:
            b = verify_book(h.record)
        except (ValueError, StageError):
            continue
        ruling = b.record.body if b.record.record_type == TYPE_RULING else None
        # A stepped_in ruling is none here: refused with no backup, and with one
        # no ruling counts.
        if ruling is not None and ruling.get("stepped_in"):
            ruling = None
        nodes[rr.digest] = (rr.prev, ruling)
        reads[rr.digest] = b
    # A record that is not the record after the one it cites is left out
    # before the branches are read, so it hides no leaf.
    drop_unlinked(reads)
    nodes = {d: n for d, n in nodes.items() if d in reads}
    followed = {n[0] for n in nodes.values()}

    def decision(rb: dict) -> bytes:
        # Go compares {value, against, remedy} as it marshals them; any
        # faithful encoding compares the same.
        return jcs({"value": rb["value"], "against": rb["against"], "remedy": _go_value(rb["remedy"])})

    firsts: dict[str, set[bytes]] = {}
    for leaf in nodes:
        if leaf in followed:
            continue
        chain = []
        whole = False
        d = leaf
        while d in nodes:
            n = nodes[d]
            chain.append(n)
            if n[0] == "":
                whole = True
                break
            d = n[0]
        if not whole:
            continue
        seen: set[str] = set()
        for prev, rb in reversed(chain):
            if rb is None or not rb["final"] or rb["row"] in seen:
                continue
            seen.add(rb["row"])
            firsts.setdefault(rb["row"], set()).add(decision(rb))
    return sorted(row for row, ds in firsts.items() if len(ds) > 1)



def _go_value(v: Any) -> Any:
    """A Go value of the types table as JSON, absent members left out."""
    from .gotypes import ABSENT

    if isinstance(v, dict):
        return {k: _go_value(e) for k, e in v.items() if e is not ABSENT}
    if isinstance(v, list):
        return [_go_value(e) for e in v]
    return None if v is ABSENT else v


def other_terms_settles(offer_pair: bytes | None, legs: list[bytes],
                        unchecked: bool = False) -> list[str]:
    """The record digests, sorted, of the settles among legs that do not
    answer the terms leg of offer_pair, all of them without one, and when
    unchecked (no payment row, or several) those whose settlement member states no leg
    or status (Go ``otherTerms``)."""
    terms = None if offer_pair is None else verify_sent(offer_pair).capsule_id
    out = set()
    for raw in legs:
        read = verify_book(raw)
        if read.record.record_type != TYPE_SETTLE:
            continue
        stated = _record_members(raw).get(SETTLEMENT_MEMBER)
        member = _settlement_member(stated)
        if unchecked and not _states_leg_and_status(stated):
            out.add(read.digest)
        if terms is None or member is None or member["terms_ref"] != terms:
            out.add(read.digest)
    return sorted(out)


def _states_leg_and_status(raw: str | None) -> bool:
    """A settlement member, as its record's text, states its leg and status,
    each as text (Go ``statesLegAndStatus``)."""
    try:
        member = None if raw is None else json.loads(raw)
    except (ValueError, RecursionError):
        return False
    return isinstance(member, dict) and all(isinstance(member.get(k), str) for k in ("leg", "status"))
