# SPDX-License-Identifier: Apache-2.0
"""What a book record past seq 1 names of its own book (Go ``book_links.go``):
``prev``, the record digest of the record its header cites, and, in a deal
book, ``agreement_ref``, the record digest of the agreement the book opens
with (PROFILE.md "The block"). Every reader that has the named record holds
the record to them."""

from __future__ import annotations

from ..check import StageError
from .sent import verify_book

__all__ = ["NOT_COUNTED_AFTER", "NOT_COUNTED_AGREEMENT", "NOT_COUNTED_PREV", "drop_unlinked", "follows",
           "names_agreement", "names_prev", "not_counted_records", "verify_relied_links"]

#: Why a received record of the other side's book is kept and not counted.
NOT_COUNTED_PREV = ("kept, but not counted: this record does not follow the record before it in the other side's book; "
                    "keep the file, and if there is a dispute, show it to the referee")
NOT_COUNTED_AFTER = ("kept, but not counted: it follows a record in the other side's book that is itself not counted; keep the "
                     "file, and if there is a dispute, show it to the referee")
NOT_COUNTED_AGREEMENT = ("kept, but not counted: this record names a different agreement, not this deal's; keep the "
                         "file, and if there is a dispute, show it to the referee")


def names_prev(p, b) -> bool:
    """Whether ``b``'s prev is the record digest of ``p``, the record its
    header cites."""
    ref = b.record.block.get("prev")
    return ref is not None and ref["digest"] == p.digest


def names_agreement(b, agreement: str) -> bool:
    """Whether ``b``'s agreement_ref is ``agreement``. A case book's records
    carry none."""
    ref = b.record.block.get("agreement_ref")
    return ref is None or ref["digest"] == agreement


def follows(p, b) -> bool:
    """Whether ``b`` is the record after ``p`` in ``p``'s book."""
    if b.prev != p.record_id or not names_prev(p, b):
        return False
    agreement = p.digest
    ref = p.record.block.get("agreement_ref")
    if p.seq > 1 and ref is not None:
        agreement = ref["digest"]
    return names_agreement(b, agreement)


def not_counted_records(held: list, signers: list[str]) -> list[dict]:
    """The held records signed by one of ``signers`` that are kept and not
    counted, rising by record id, each with why (Go ``NotCountedRecords``)."""
    reads, agreements = {}, {}
    for h in held:
        if h.received.sender_key not in signers:
            continue
        try:
            b = verify_book(h.record)
        except (ValueError, StageError):
            continue
        if b.record_id != h.received.digest:
            continue
        reads[b.record_id] = b
    for b in reads.values():
        if b.seq == 1:
            agreements.setdefault((b.key_id, b.log_id), []).append(b.digest)
    why: dict[str, str] = {}
    for b in sorted(reads.values(), key=lambda r: r.seq):
        if b.seq <= 1:
            continue
        p = reads.get(b.prev)
        if p is not None and (p.key_id != b.key_id or p.log_id != b.log_id):
            p = None
        a = agreements.get((b.key_id, b.log_id), [])
        if a and not any(names_agreement(b, d) for d in a):
            why[b.record_id] = NOT_COUNTED_AGREEMENT
        elif p is not None and not names_prev(p, b):
            why[b.record_id] = NOT_COUNTED_PREV
        elif p is not None and p.record_id in why:
            why[b.record_id] = NOT_COUNTED_AFTER
    return [{"record_id": rid, "why": why[rid]} for rid in sorted(why)]


def drop_unlinked(reads: dict) -> None:
    """Removes the records that are not the record after the one they cite,
    where ``reads`` (by record id) holds that one."""
    drop = [i for i, b in reads.items() if b.seq > 1 and b.prev in reads and not follows(reads[b.prev], b)]
    for i in drop:
        del reads[i]


def verify_relied_links(carried: list, side_of: dict, holder: str, holder_agreement: str) -> list[str]:
    """Holds the records a copy carries to each other (Go
    ``verifyReliedLinks``). Returns the ids, rising, of the records whose
    book's agreement the copy does not show; raises ``ValueError`` for one
    that names another agreement or another record as prev."""
    by_id = {b.record_id: b for b in carried}
    agreements: dict = {}
    for b in by_id.values():
        if b.seq == 1:
            agreements.setdefault((b.key_id, b.log_id), []).append(b.digest)
    unchecked = []
    for rid in sorted(by_id):
        b = by_id[rid]
        if b.seq <= 1:
            continue
        p = by_id.get(b.prev)
        if p is not None and p.key_id == b.key_id and p.log_id == b.log_id and not names_prev(p, b):
            raise ValueError(f"relied_on {rid}: prev is not the record digest of the record its header cites")
        if b.record.block.get("agreement_ref") is None:
            continue
        agreement = [holder_agreement] if side_of.get(b.key_id) == holder else agreements.get((b.key_id, b.log_id))
        if agreement is None:
            unchecked.append(rid)
        elif not any(names_agreement(b, d) for d in agreement):
            raise ValueError(f"relied_on {rid}: agreement_ref is not the record digest of the agreement its book "
                             "opens with")
    return unchecked
