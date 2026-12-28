# SPDX-License-Identifier: Apache-2.0
"""The x-deal-v1 holder's naming of rulings (PROFILE §5, "statement": a
receiving library MUST; evidencebook#527), as Go's ``name_rulings.go``
(``BookEntry``, ``NameRulings``, ``NameAllRulings``), and the helpers it
shares with Go's ``status_provider.go`` (``logsOf``, ``counted``).

A counted ruling of a deal's adjudicator that the holder's deal book does
not name yet gets a statement naming it, sealed in that book by the receive
call itself (:meth:`.holder.ReceiveProfile.after_receive`), so the holder's
own status reads the ruling whichever way it went.
"""
from __future__ import annotations

import re
from dataclasses import dataclass
from datetime import datetime, timezone
from typing import Any, Callable

from agent_action_capsule.canonical import jcs

from capsule_evidence_store.errors import BusyError
from capsule_evidence_store.record import CITES, PRODUCER_CLAIM, Entry, Link
from ..names import STEP_RECORD_TYPE
from .book_links import drop_unlinked, follows
from .check import Record, check, decode, digest, encode, ref_to
from .names import (CANONICALIZATION, KIND_AGREEMENT, PROFILE, TYPE_AGREE, TYPE_CHALLENGE_DECISION, TYPE_RULING,
                    TYPE_STATEMENT)
from .sent import SENT_LOG_PREFIX, verify_book

__all__ = ["book_entry", "name_all_rulings", "name_rulings"]

#: The store's refusal of an append whose record it stored and will commit
#: with a later one; it is the only report of which record that is.
_KEPT = re.compile(r"record ([0-9a-f]{64}) is stored but not yet committed; it keeps seq ")

#: Tests only: run after a naming statement is built and before it is
#: appended; what it raises is the naming's (Go ``nameRulingsBeforeAppend``).
_before_append: Callable[[], None] | None = None


def book_entry(record: Any, prev_record_id: str = "") -> Entry:
    """The entry that seals ``record`` in its deal book (Go ``BookEntry``,
    design §3.1): its JCS bytes as the one payload, header record_type
    ``deal_step``, the deal id as the subject and, past seq 1, a cites link
    to ``prev_record_id``. Append it with ``Book.append_at`` at the record's
    seq, and on :class:`BusyError` read the book again and rebuild it."""
    r = decode(record) if not isinstance(record, Record) else record
    payload, _ = encode(r)
    links: tuple = ()
    if r.block["seq"] > 1:
        if not prev_record_id:
            raise ValueError("xdealv1: a deal-book record past seq 1 cites the record before it")
        links = (Link(CITES, prev_record_id),)
    return Entry(STEP_RECORD_TYPE, PRODUCER_CLAIM, payloads=(payload,), subject_ref=r.block["deal_id"], links=links)


def name_rulings(shelf: Any, deal_ids: list[str], at: datetime) -> list[str]:
    """Seals, in the holder's deal book of each deal given, a statement
    naming each counted ruling of that deal's adjudicator the book does not
    name yet (Go ``NameRulings``); returns the record ids sealed, in order.
    What it raises carries the ids sealed before it as ``sealed``.
    A deal with no v1 deal book, or whose agreement names no adjudicator, is
    passed over. It takes the shelf's locks."""
    if not deal_ids:
        return []
    want = set(deal_ids)
    return _name_rulings(shelf, want.__contains__, at)


def name_all_rulings(shelf: Any, at: datetime) -> list[str]:
    """:func:`name_rulings` over every v1 deal book the shelf holds (Go
    ``NameAllRulings``), the sweep a status provider runs before a stamp."""
    return _name_rulings(shelf, lambda _: True, at)


def _name_rulings(shelf: Any, want: Callable[[str], bool], at: datetime) -> list[str]:
    sealed: list[str] = []
    try:
        _name_books(shelf, want, at, sealed)
    except Exception as exc:
        # Go returns the ids sealed before the error beside it, whatever
        # failed: the statements already sealed stay, and a retry passes
        # them over.
        exc.sealed = list(sealed)  # type: ignore[attr-defined]
        raise
    return sealed


def _name_books(shelf: Any, want: Callable[[str], bool], at: datetime, sealed: list[str]) -> None:
    from .holder import _V1, _v1_payload

    for log_id in shelf.books():
        book = shelf.open(log_id)
        first = [r for r in book.records() if r.seq == 1]
        if len(first) != 1:
            continue
        rec, kind = _v1_payload(book, first[0])
        if kind != _V1 or rec.record_type != TYPE_AGREE:
            continue
        ag = rec.body
        if ag["kind"] != KIND_AGREEMENT or not want(rec.block["deal_id"]) or not isinstance(ag["adjudicator"], dict):
            continue
        _name_rulings_in(shelf, book, ag, rec.block["deal_id"], at, sealed)


def _name_rulings_in(shelf: Any, book: Any, ag: dict, deal: str, at: datetime, out: list[str]) -> None:
    """Seals the statements one deal book needs, each from a fresh read,
    appended at the place it was built for: a write in between makes it read
    again, up to three times (Go ``nameRulingsIn``). A book with a record not
    readable now as x-deal-v1 is never written to."""
    attempt = 0
    # Records an append stored but could not commit: a later read finds one
    # sealed once a later append has committed it.
    kept: set[str] = set()
    while True:
        own, whole = _read_own_book(book)
        if not whole:
            return
        _claim(own, kept, out)
        held = shelf.held_by_deal(deal)
        names = _first_unnamed(shelf, held, ag["adjudicator"]["key_id"], deal, own)
        if names is None:
            return
        r, prev = _naming_statement(shelf, held, ag, deal, own, names, at)
        e = book_entry(r, prev)
        if _before_append is not None:
            _before_append()
        try:
            rec = book.append_at(r.block["seq"], e)
        except BusyError as exc:
            stored = _KEPT.match(str(exc))
            if stored:
                kept.add(stored[1])
            if attempt < 3:
                attempt += 1
                continue  # the book moved: read it again
            _claim(_read_own_book(book)[0], kept, out)
            raise
        out.append(rec.record_id)
        attempt = 0


def _claim(own: list[_Own], kept: set[str], out: list[str]) -> None:
    """Adds to ``out`` the records of ``own`` that are in ``kept``."""
    out.extend(o.record_id for o in own if o.record_id in kept and o.record_id not in out)


@dataclass(frozen=True)
class _Own:
    record: Record
    record_id: str


def _read_own_book(book: Any) -> tuple[list[_Own], bool]:
    """The holder's book as records, and whether every record read as
    x-deal-v1 (Go ``readOwnBook``)."""
    from .holder import _V1, _v1_payload

    own = []
    for r in book.records():
        rec, kind = _v1_payload(book, r)
        if kind != _V1:
            return [], False
        own.append(_Own(rec, r.record_id))
    return own, bool(own)


def _named_by_adjudicator(r: Record) -> tuple[str, str] | None:
    """The member and digest of the adjudicator's record (a ruling or a
    challenge decision) a statement names arriving, None when ``r`` names none (Go
    ``namedByAdjudicator``)."""
    if r.record_type != TYPE_STATEMENT:
        return None
    names = r.body.get("names")
    if isinstance(names, dict):
        for member in ("ruling", "challenge_decision"):
            if isinstance(names.get(member), dict):
                return member, names[member]["digest"]
    return None


def _first_unnamed(shelf: Any, held: list, adjudicator: str, deal: str, own: list[_Own]) -> dict | None:
    """The ``names`` member for the first counted ruling or challenge
    decision of the deal by the adjudicator, over every case book, that
    ``own`` does not name; None for none (Go ``firstUnnamed``)."""
    named = {_named_by_adjudicator(o.record) for o in own}
    for log_id in logs_of(held, adjudicator, lambda r: r.record_type == TYPE_RULING):
        for h in counted(shelf, held, adjudicator, log_id):
            t = h.record.record_type
            if h.record.block["deal_id"] != deal or t not in (TYPE_RULING, TYPE_CHALLENGE_DECISION):
                continue
            d = digest(h.record)
            member = "ruling" if t == TYPE_RULING else "challenge_decision"
            if (member, d) not in named:
                return {member: ref_to(d)}
    return None


def _naming_statement(shelf: Any, held: list, ag: dict, deal: str, own: list[_Own], names: dict,
                      at: datetime) -> tuple[Record, str]:
    """The statement naming ``names`` as the book's next record, and the
    record id it cites (Go ``namingStatement``): seen is the last record of
    the counterparty's counted prefix held now (PROFILE §6)."""
    seen = None
    key = ag["counterparty_key"]
    if isinstance(key, str):
        log, _ = counterparty_agreement_log(held, key, [o.record.block["seen"] for o in own if o.record.block.get("seen")])
        if log:
            theirs = counted(shelf, held, key, log)
            if theirs:
                seen = theirs[-1].record_id
    last = own[-1]
    block = {"profile": PROFILE, "canonicalization": CANONICALIZATION, "record_type": TYPE_STATEMENT,
             "deal_id": deal, "at": at.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"), "seq": len(own) + 1,
             "prev": ref_to(digest(last.record)), "agreement_ref": ref_to(digest(own[0].record)), "seen": seen}
    r = decode(jcs({PROFILE: block, "body": {"statements": [], "names": names}}))
    check(r)
    return r, last.record_id


@dataclass(frozen=True)
class HeldBookRecord:
    """A counted book record held from a sender (Go ``heldBookRecord``):
    the record, its record id and its book pair."""

    record: Record
    record_id: str
    pair: bytes


def logs_of(held: list, sender: str, first: Callable[[Record], bool]) -> list[str]:
    """The logs of ``sender``'s records held for the deal whose held first
    record passes ``first``, sorted (Go ``logsOf``)."""
    out: list[str] = []
    for h in held:
        rr = h.received
        if rr.sender_key != sender or rr.position != 1 or rr.log_id.startswith(SENT_LOG_PREFIX) or rr.log_id in out:
            continue
        try:
            b = verify_book(h.record)
        except ValueError:
            continue
        if first(b.record):
            out.append(rr.log_id)
    return sorted(out)


def counted(shelf: Any, held: list, sender: str, log_id: str) -> list[HeldBookRecord]:
    """``sender``'s counted prefix of ``log_id`` as far as the deal's held
    records reach it (Go ``counted``): from position 1, each the one held
    record that follows the last, up to the prefix's size and before any
    fork. It stops, never fails, at a counted record not held for the
    deal."""
    return counted_with(shelf, held, sender, log_id)[0]


def named_branch(held: list, sender: str, log_id: str, named: list[str]) -> list[HeldBookRecord]:
    """The branch of ``sender``'s book ``log_id``, forked at its first record,
    that the holder's own book names as received in ``seen`` (Go
    ``namedBranch`` over ``branchNamed``). A book naming none of the held
    records reads the one first record held, when only one chains from seq 1;
    none when two do, or when the book names two branches."""
    reads, pairs = {}, {}
    for h in held:
        if h.received.sender_key != sender or h.received.log_id != log_id:
            continue
        try:
            b = verify_book(h.record)
        except ValueError:
            continue
        if b.record_id == h.received.digest:
            reads[b.record_id], pairs[b.record_id] = b, h.record
    drop_unlinked(reads)
    chained = {i: b for i, b in reads.items() if _branch_to(reads, i) is not None}
    head = None
    for i in named:
        if i in chained and (head is None or chained[i].seq > head.seq):
            head = chained[i]
    if head is not None:
        branch = _branch_to(chained, head.record_id)
        # A seen naming a record of another book is not on this one.
        if any(i in chained and branch[chained[i].seq - 1].record_id != i for i in named):
            return []
    else:
        roots = [b for b in chained.values() if b.seq == 1]
        if len(roots) != 1:
            return []
        branch = roots
    while True:
        nxt = [b for b in chained.values() if b.seq > 1 and b.prev == branch[-1].record_id]
        if len(nxt) != 1:
            break
        branch.append(nxt[0])
    return [HeldBookRecord(b.record, b.record_id, pairs[b.record_id]) for b in branch]


def _branch_to(held: dict, record_id: str) -> list | None:
    """The chain from seq 1 to ``record_id``, ``None`` when a record of it is
    not held (Go ``branchTo``)."""
    b = held.get(record_id)
    if b is None:
        return None
    # Appended, never sized from the sender's seq, which may be huge.
    out = []
    for i in range(b.seq, 0, -1):
        if b is None or b.seq != i:
            return None
        out.append(b)
        b = held.get(b.prev)
    return out[::-1]


def counted_with(shelf: Any, held: list, sender: str, log_id: str) -> tuple[list[HeldBookRecord], Any]:
    """:func:`counted` and the counted prefix it walked (Go ``countedWith``)."""
    prefix = shelf.counted_prefix(sender, log_id)
    limit = prefix.size
    if prefix.fork_at > 0 and prefix.fork_at - 1 < limit:
        limit = prefix.fork_at - 1
    following: dict[str, list] = {}
    for h in held:
        if h.received.sender_key == sender and h.received.log_id == log_id:
            following.setdefault(h.received.prev, []).append(h)
    out: list[HeldBookRecord] = []
    prev = ""
    last = None
    for pos in range(1, limit + 1):
        cands = following.get(prev, [])
        if len(cands) != 1 or cands[0].received.position != pos:
            break
        h = cands[0]
        try:
            b = verify_book(h.record)
        except ValueError:
            break
        if last is not None and not follows(last, b):
            break
        last = b
        out.append(HeldBookRecord(b.record, h.received.digest, h.record))
        prev = h.received.digest
    return out, prefix


def agreement_logs(held: list, sender: str) -> list[str]:
    """The logs of ``sender``'s records held for the deal that open with an
    agreement, sorted (Go ``AgreementLogs``)."""
    return logs_of(held, sender, lambda r: r.record_type == TYPE_AGREE and r.body["kind"] == KIND_AGREEMENT)


def choose_counterparty_log(held: list, sender: str, own_seen: list[str]) -> tuple[str, list[str], str]:
    """The log of ``sender``'s book the holder reads as the other side's, the
    other such logs, and why this one is read: ``first_received`` or
    ``named`` (Go ``ChooseCounterpartyLog``). A book's author picks its own log
    id, so log id order never decides: the log holding a record the holder's
    own records name in seen is read, else the log whose held records were
    received earliest (the first record received fixes the holder's
    counterparty log); two equal stamps fall to the lower log id. The basis is
    ``named`` only when the named log is not also the first received; it is
    "" when there is no second agreement."""
    logs = agreement_logs(held, sender)
    if len(logs) < 2:
        return (logs[0] if logs else ""), [], ""
    first: dict[str, datetime] = {}
    named: set[str] = set()
    for h in held:
        rr = h.received
        if rr.sender_key != sender or rr.log_id not in logs:
            continue
        if rr.log_id not in first or h.received_at < first[rr.log_id]:
            first[rr.log_id] = h.received_at
        if rr.digest in own_seen:
            named.add(rr.log_id)

    def earliest(only: bool) -> str:
        pool = [lg for lg in logs if lg in named] if only else logs
        return min(pool, key=lambda lg: (first[lg], lg)) if pool else ""

    by_order = earliest(False)
    pick, basis = earliest(True), "named"
    if not pick or pick == by_order:
        pick, basis = by_order, "first_received"
    return pick, [lg for lg in logs if lg != pick], basis


def counterparty_agreement_log(held: list, sender: str, own_seen: list[str]) -> tuple[str, list[str]]:
    """:func:`choose_counterparty_log`'s log and its others (Go
    ``counterpartyAgreementLog``)."""
    pick, others, _ = choose_counterparty_log(held, sender, own_seen)
    return pick, others


def agreement_record_id(held: list, sender: str, log_id: str) -> str:
    """The record id of the agreement that opens ``sender``'s log ``log_id`` as
    held for the deal: the lowest when a fork holds two at position 1 (Go
    ``agreementRecordID``)."""
    best = ""
    for h in held:
        rr = h.received
        if rr.sender_key != sender or rr.log_id != log_id or rr.position != 1:
            continue
        try:
            b = verify_book(h.record)
        except Exception:  # noqa: BLE001 - an unreadable record is no agreement
            continue
        if b.record_id != rr.digest or b.record.record_type != TYPE_AGREE or b.record.body["kind"] != KIND_AGREEMENT:
            continue
        if not best or rr.digest < best:
            best = rr.digest
    return best
