# SPDX-License-Identifier: Apache-2.0
"""The x-deal-v1 bundle extension, as Go's ``report_bundle.go`` (``ReportBundle``,
``ReportBook``, ``VerifyReportBundle``; design note §9, "The bundle extension";
PROFILE §10), held to Go by ``testdata/deal-v1/report-bundle`` and the x-deal-v1
differential (``test/interop/deal-v1``).

What a bundle carrying a v1 report adds so a reader can verify the report and
read the records its rows rely on, the payment legs a payment check read
included. The host builds and seals the bundle; this module defines the
extension and verifies it.
"""
from __future__ import annotations

import base64
import binascii
import dataclasses
import json
import re
from dataclasses import dataclass, field

from agent_action_capsule.canonical import compute_capsule_id, json_digest
from capsule_evidence_store._cll import read_checkpoint
from capsule_evidence_store.errors import InvalidError
from cll.checkpoint.core import InclusionProof, verify_inclusion

from ..check import StageError, _go_quote
from . import exact, goscan, gotime, rawjson
from .book_links import verify_relied_links
from .check import (PLACEMENT_DEAL_BOOK, check as _check_record, check_agreement, decode as _decode_record,
                    digest as _record_digest, placement_of, replaced, same_agreed_deal, same_referee_members,
                    utc_second)
from ..keys import commit_text
from ..names import (AUDIENCE_ADJUDICATOR, AUDIENCE_AUDIT, AUDIENCE_COUNTERPARTY, AUDIENCE_DISPUTE,
                     AUDIENCE_KEEP)
from .names import (
    KIND_AGREEMENT, ROLE_BUYER, ROLE_SELLER, SIDE_ACCEPTOR, SIDE_OFFERER, TYPE_AGREE, TYPE_PERFORM, TYPE_PROPOSE, TYPE_SETTLE,
)
from .report import ROWS_LISTED, ROWS_NOT_STARTED, ROWS_WITHHELD, SIDE_ADJUDICATOR
from .report_verify import STAGE_REPORT, ReportRead, verify_report
from .payment import _settlement_member
from .sent import SETTLEMENT_MEMBER, _compact, _err, _raw_message, _record_members, verify_book, verify_sent
from .start import STATE_STARTED

__all__ = ["ReportBook", "ReportBundle", "verify_report_bundle", "verify_words"]

_EXTENSION = {"sealed_report": None, "book": None}
_OPENED = {"nonce": None, "text": None}
_OPENED_WITH = ("deal_type", "channel", "rail", "refundable")
_OPENING = {"intent": None, "seller": {"name": _OPENED, "domain": _OPENED},
            "opened_with": {part: _OPENED for part in _OPENED_WITH}}
_REPLACEMENT = {"offer": None, "replaced": None, "agreements": None}
_BOOK = {"agreement": None, "relied_on": None, "offer": None, "opening": _OPENING, "words": None, "disclosure": None,
         "replacement": _REPLACEMENT}

REPLACEMENT_REPLACED = "replaced"  # both new agreements are held
REPLACEMENT_NOT_AGREED = "not_agreed"  # proposed; this file does not hold both new agreements
_NONCE_HEX = re.compile(r"[0-9a-f]{64}")


@dataclass(frozen=True)
class ReportBook:
    """The extension's book (Go ``ReportBook``): the holder's deal book record
    at seq 1, the agreement :func:`.report_verify.verify_report` reads the
    report against, and every record the report's rows rely on, by record id,
    each as its book pair ``{record, header, payload}`` (its bytes as the book
    sealed them). The relied-on records are those of every row the holder
    computed, so a copy whose rows are withheld (an adjudicator's) or not
    started carries the same records as one that lists them."""

    agreement: bytes
    relied_on: dict[str, bytes] = field(default_factory=dict)
    # The offer the agreement cites, as its sent pair {record, agent_input}
    # (Go ``ReportBook.Offer``), on a keep or counterparty copy; None for none.
    offer: bytes | None = None
    # A keep copy's opening (Go ``ReportBook.Opening``; evidencebook#1174,
    # Steven's u561 item 3, ops u565): the member's JSON, ``{"intent": the
    # holder's opening intent record, "seller": {"name": {nonce, text},
    # "domain": {nonce, text}}, "opened_with": {"deal_type": {nonce, text},
    # ...}}``, the last two as the intent commits; None for none.
    opening: bytes | None = None
    # A keep copy's words (Go ``ReportBook.Words``; actionstate#3405): the
    # member's JSON; None for none.
    words: bytes | None = None
    # The yes of a dispute copy (Go ``ReportBook.Disclosure``): the member's
    # JSON; None for none.
    disclosure: bytes | None = None
    # The records that show the report's replacement (Go
    # ``ReportBook.Replacement``; actionstate#3809): ``{"offer": the new
    # offer's sent pair, "replaced": the other side's agreement's book pair or
    # None, "agreements": both sides' new agreement pairs or None}``, each as
    # bytes; None for none.
    replacement: dict | None = None


@dataclass(frozen=True)
class ReportBundle:
    """The x-deal-v1 bundle extension (Go ``ReportBundle``): the sealed
    report's Capsule id, as x-deal-v0's ``sealed_report``, and the book."""

    sealed_report: str
    book: ReportBook

    def json(self) -> bytes:
        """The extension as Go's ``json.Marshal`` writes it: the members in
        field order, the relied_on keys in byte order, each pair compacted as
        a ``json.RawMessage`` is. Raises :class:`ValueError` for a pair that
        is not one JSON value, as Go's ``json.Marshal`` errs."""

        def text(b: bytes) -> str:
            # json.Marshal of a json.RawMessage: text that is not one JSON
            # value is refused, then compacted.
            return _compact(_raw_message(b))

        def key(s: str) -> str:
            return _compact(json.dumps(s, ensure_ascii=False))

        relied = ",".join(f"{key(k)}:{text(self.book.relied_on[k])}"
                          for k in sorted(self.book.relied_on, key=lambda k: k.encode("utf-8")))
        offer = "" if self.book.offer is None else f',"offer":{text(self.book.offer)}'
        if self.book.opening is not None:
            offer += f',"opening":{text(self.book.opening)}'
        if self.book.words is not None:
            offer += f',"words":{text(self.book.words)}'
        if self.book.disclosure is not None:
            offer += f',"disclosure":{text(self.book.disclosure)}'
        if (x := self.book.replacement) is not None:
            inner = f'"offer":{text(x["offer"])}'
            if x.get("replaced") is not None:
                inner += f',"replaced":{text(x["replaced"])}'
            if x.get("agreements"):
                inner += f',"agreements":[{",".join(text(a) for a in x["agreements"])}]'
            offer += f',"replacement":{{{inner}}}'
        out = (f'{{"sealed_report":{key(self.sealed_report)},"book":{{"agreement":{text(self.book.agreement)},'
               f'"relied_on":{{{relied}}}{offer}}}}}')
        return out.encode("utf-8", "surrogateescape")


def _bad(detail: str) -> StageError:
    return _err(STAGE_REPORT, f"the x-deal-v1 extension: {detail}")


def _elements(text: str) -> list[str]:
    """The texts of a JSON array's elements (Go's ``[]json.RawMessage``)."""
    b = rawjson._b(text)
    if not b.startswith(b"["):
        raise rawjson.GoJSONError("json: cannot unmarshal into a slice")
    out, i = [], goscan._skip(b, 1)
    while b[i:i + 1] != b"]":
        end = rawjson._scan(b, i).end
        out.append(rawjson.raw_text(b[i:end]))
        i = goscan._skip(b, end)
        if b[i:i + 1] == b",":
            i = goscan._skip(b, i + 1)
    return out


def _replacement_texts(raw: str) -> dict:
    """``book.replacement`` as Go's ``strictUnmarshal`` reads it, each record
    its bytes."""
    m = rawjson.strict_struct(raw, {"offer": "raw", "replaced": "raw", "agreements": "raw"})
    agreements = m["agreements"]
    return {"offer": b"" if m["offer"] is None else rawjson._b(m["offer"]),
            "replaced": None if m["replaced"] is None else rawjson._b(m["replaced"]),
            "agreements": None if agreements in (None, "null") else [rawjson._b(e) for e in _elements(agreements)]}


def _read(ext: bytes) -> tuple:
    """The extension as Go's ``strictUnmarshal`` into ``ReportBundle`` and
    ``exactObject`` read it: the sealed report id, the agreement's text (a
    null kept as the text ``null``, as ``json.RawMessage`` keeps it) and the
    relied_on pairs' texts (``None`` for a missing member or a null), the
    offer's text (``None`` when it is left out, ``null`` kept as text) and the
    opening's text (``None`` when it is left out or null)."""
    text = rawjson.text_check(bytes(ext))
    try:
        top = rawjson.strict_struct(text, {"sealed_report": "raw", "book": "raw"})
        sealed = "" if top["sealed_report"] is None else rawjson.string_value(top["sealed_report"])
        book = top["book"]
        book_members = rawjson.strict_struct(book, {"agreement": "raw", "relied_on": "map", "offer": "raw",
                                                      "opening": "raw", "words": "raw",
                                                      "disclosure": "raw", "replacement": "raw"}) \
            if book is not None else {"agreement": None, "relied_on": None, "offer": None, "opening": None,
                                      "words": None, "disclosure": None, "replacement": None}
        replacement = book_members["replacement"]
        replacement = None if replacement in (None, "null") else replacement
        opening = book_members["opening"]
        if opening == "null":
            opening = None
        if opening is not None:
            # Go's strictUnmarshal into ReportOpening, OpeningTexts and Opened.
            op = rawjson.strict_struct(opening, {"intent": "raw", "seller": "raw", "opened_with": "raw"})
            # Go's Opened: a member of another JSON type is refused here, not later.
            _openings(op["seller"], ("name", "domain"))
            _openings(op["opened_with"], _OPENED_WITH)
        # Go's exactObject (evidencebook#559): the reader above also takes a
        # member in another case.
        why = exact.exact_object(rawjson.unmarshal_map(text) or {}, _EXTENSION, False, "the extension")
        if not why and book is not None:
            why = exact.exact_object(rawjson.unmarshal_map(book) or {}, _BOOK, False, "the extension.book")
        if not why and opening is not None:
            # The opening's members are read as parsed values, so a member in
            # another case is refused as Go's exactObject refuses it.
            why = exact.exact_object(json.loads(opening), _OPENING, False, "the extension.book.opening")
        if not why and replacement is not None:
            why = exact.exact_object(rawjson.unmarshal_map(replacement) or {}, _REPLACEMENT, False,
                                     "the extension.book.replacement")
        if replacement is not None:
            replacement = _replacement_texts(replacement)
    except rawjson.GoJSONError as exc:
        raise _bad(str(exc)) from None
    if why:
        raise _bad(why)
    words, disclosure = book_members["words"], book_members["disclosure"]
    return (sealed, book_members["agreement"], book_members["relied_on"], book_members["offer"], opening,
            None if words == "null" else words, None if disclosure == "null" else disclosure, replacement)


def _replacement_read(first, ag: dict, x: dict) -> dict:
    """Checks the records of a replacement against the deal's agreement as the
    holder sealed it and returns the member they show (Go
    ``replacementRead``); ``x`` holds the bytes of ``offer``, ``replaced`` or
    None, and ``agreements``, a list of bytes or None. Every party, link and
    time is read from a signed record. Raises ValueError."""
    def no(msg: str) -> ValueError:
        return ValueError(f"replacement: {msg}")

    holder, other = first.key_id, ag.get("counterparty_key")
    if not isinstance(other, str):
        raise no("the agreement names no other key, so no offer replaces it")
    if holder == other:
        raise no("the agreement's two parties are one key")
    other_role = ROLE_SELLER if ag["role"] == ROLE_BUYER else ROLE_BUYER
    try:
        sent = verify_sent(x.get("offer") or b"")
    except (ValueError, StageError) as exc:
        raise no(f"the offer: {exc}") from None
    of, replaces = sent.record.body, sent.record.body.get("replaces")
    if sent.record.record_type != TYPE_PROPOSE or not replaces:
        raise no("the offer is not a propose that replaces an agreement")
    if sent.key_id == holder:
        by, to = ag["role"], other
    elif sent.key_id == other:
        by, to = other_role, holder
    else:
        raise no("the offer is signed by no party of the agreement")
    if sent.record.block["deal_id"] == first.record.block["deal_id"]:
        raise no("the offer is of the deal it would replace, not a new one")
    if of.get("to") != to:
        raise no("the offer is not addressed to the other side")
    if of["role"] != by:
        raise no("the offer's role is not the side of its signer")
    target = first.digest
    if sent.key_id == holder:
        if x.get("replaced") is not None:
            raise no("an offer of the holder's names the holder's own agreement, so replaced is not carried")
    else:
        if x.get("replaced") is None:
            raise no("the other side's offer is read against its agreement, which is not carried")
        try:
            t = verify_book(x["replaced"])
        except (ValueError, StageError) as exc:
            raise no(f"replaced: {exc}") from None
        theirs = t.record.record_type == TYPE_AGREE and t.record.body["kind"] == KIND_AGREEMENT \
            and same_agreed_deal(t.record.body, ag)
        if theirs:  # one with the holder, to the same rows, on the other side
            a = t.record.body
            theirs = a.get("rows_digest") == ag.get("rows_digest") and a.get("role") == other_role \
                and a.get("counterparty_layer") is True and a.get("counterparty_key") == holder
        if not theirs or t.seq != 1 or t.key_id != other or t.record.block["deal_id"] != first.record.block["deal_id"]:
            raise no("replaced is not the other side's agreement of this deal")
        target = t.digest
    if replaces["digest"] != target:
        raise no(f"the offer replaces {replaces['digest']}, not the proposer's agreement of this deal")
    m = {"state": REPLACEMENT_NOT_AGREED, "offer": sent.digest, "by": by, "at": sent.record.block["at"]}
    pairs = x.get("agreements")
    if pairs is None:
        return m
    if len(pairs) != 2:
        raise no("a replacement is agreed by both sides' agreements, or carries none")
    books, accepted = [], ""  # accepted: the acceptor's agreement, which the offerer's names
    for pair in pairs:
        try:
            b = verify_book(pair)
        except (ValueError, StageError) as exc:
            raise no(f"a new agreement: {exc}") from None
        if b.record.record_type != TYPE_AGREE or b.record.body["kind"] != KIND_AGREEMENT or b.seq != 1:
            raise no(f"{b.record_id} is not an agreement that opens a book")
        if b.record.body["side"] == SIDE_ACCEPTOR:
            accepted = b.record_id
        books.append(b)
    sides, ids = set(), []
    for b in books:
        side = b.record.body["side"]
        try:
            check_agreement(b.record, sent.record, accepted)
        except (ValueError, StageError) as exc:
            raise no(f"{b.record_id}: {exc}") from None
        # The check above asks this only of an agreement that states a layer.
        if side == SIDE_OFFERER and (b.record.block.get("seen") or None) != accepted:
            raise no(f"{b.record_id}: the offerer's agreement names the acceptor's agreement it holds in seen")
        if b.key_id != (to if side == SIDE_ACCEPTOR else sent.key_id):
            raise no(f"{b.record_id} is not signed by the {side}'s party of this deal")
        # And it is an agreement with the other side only when it names them.
        peer = sent.key_id if side == SIDE_ACCEPTOR else to
        if b.record.body.get("counterparty_layer") is not True or b.record.body.get("counterparty_key") != peer:
            raise no(f"{b.record_id} does not name the other side's key in counterparty_key")
        sides.add(side)
        ids.append(b.record_id)
        at = b.record.block["at"]
        if m["state"] != REPLACEMENT_REPLACED or utc_second(at) > utc_second(m["at"]):
            m["state"], m["at"] = REPLACEMENT_REPLACED, at
    if sides != {SIDE_OFFERER, SIDE_ACCEPTOR}:
        raise no("the two agreements are not the offerer's and the acceptor's")
    m["agreements"] = sorted(ids)
    return m


def replacement_of(first, ag: dict, held: list) -> tuple[dict | None, dict | None]:
    """The replacement a report states, and its records (Go
    ``replacementOf``): the one offer both sides agreed to; with none agreed,
    the one offer still open, else the latest of the closed ones. Two agreed,
    or two open, count neither. ``held`` is each replacement offer the holder
    holds, as ``(records, closed)``."""
    offers: dict[str, list] = {}  # by offer digest: [member, records, closed]
    for records, is_closed in held:
        x = dict(records)
        if x.get("agreements") is not None and len(x["agreements"]) != 2:
            x["agreements"] = None
        try:
            try:
                m = _replacement_read(first, ag, x)
            except ValueError:
                if x.get("agreements") is None:
                    raise
                x["agreements"] = None
                m = _replacement_read(first, ag, x)
        except ValueError:
            continue
        o = offers.setdefault(m["offer"], [m, x, is_closed])
        # One offer held more than once is one offer: a read with both
        # agreements stands for it, and it is closed if any of them is.
        o[2] = o[2] or is_closed
        if m["state"] == REPLACEMENT_REPLACED and o[0]["state"] != REPLACEMENT_REPLACED:
            o[0], o[1] = m, x
    agreed, open_, closed = [], [], []
    for m, x, is_closed in offers.values():
        (agreed if m["state"] == REPLACEMENT_REPLACED else closed if is_closed else open_).append((m, x))
    for kept in (agreed, open_):
        if kept:
            return kept[0] if len(kept) == 1 else (None, None)
    if closed:
        return max(closed, key=lambda c: (c[0]["at"], c[0]["offer"]))
    return None, None


def verify_report_bundle(report: bytes, ext: bytes) -> ReportRead:
    """Checks a sealed v1 report (its pair, as :func:`.report_verify.verify_report`
    reads it) with the x-deal-v1 bundle extension that carries it, ``ext`` (Go
    ``VerifyReportBundle``), so every host and page applies one rule. ``ext``
    is exactly ``{sealed_report, book: {agreement, relied_on}}``, relied_on an
    object (empty when no row relies on a record), its book optionally also
    carrying ``offer``. It is refused unless:

    - the report passes ``verify_report`` against ``book.agreement``, and
      ``sealed_report`` is the report Capsule's id;
    - the copy's audience and rows agree: an adjudicator's copy is withheld
      with no rows, no other copy is withheld, rows appear only when listed,
      and a keep or counterparty copy is listed exactly when its deal has
      started;
    - each relied_on pair passes ``verify_book``, is of the report's deal, has
      its record id as its key, and is signed by a party of the agreement: the
      agreement's own key (the holder), its counterparty_key, or its
      adjudicator's key; the holder's sit in rests_on.own's log at a seq no
      greater than its size, and, where the copy names rests_on.counterparty,
      the counterparty's sit in that log at a seq no greater than its counted;
      a keep or counterparty copy that names none carries no counterparty
      record, and in an adjudicator's copy the counterparty's records sit in
      one log;
    - an adjudicator's copy, and only it, names a referee;
    - when the rows are listed, the keys are exactly the records the rows name
      in relied_on, each named with the side of its pair's signer;
    - an offer, on any copy (the producer leaves it off an adjudicator's,
      unruled), passes
      ``verify_sent``, is a propose whose record digest is the offer the
      agreement cites, and is signed by the offerer: the agreement's own key
      when the holder made the offer, else its counterparty_key.

    A bundle that passes shows the records the holder says its rows rest on,
    signed by the deal's parties; like the report, it is not a recomputation.
    In a copy whose rows are not listed nothing ties the keys to rows; an
    adjudicator's records have no log bound, and in an adjudicator's copy,
    which names no counterparty prefix, the counterparty's records are bound
    only to one log. Raises :class:`StageError` where Go refuses."""
    return _verify_bundle(report, ext, False)


def _verify_bundle(report: bytes, ext: bytes, dispute: bool) -> ReportRead:
    """``verify_report_bundle``; ``dispute`` says the caller is
    :func:`.dispute_copy.verify_dispute_copy`, which alone reads a dispute copy."""
    sealed, agreement, relied_on, offer, opening, words, disclosure, replacement = _read(ext)
    if agreement is None or relied_on is None:
        raise _bad("the book carries an agreement and a relied_on object")
    first_bytes = rawjson._b(agreement)
    read = verify_report(report, first_bytes)
    r = read.report
    if sealed != read.capsule_id:
        raise _bad(f"sealed_report {_go_quote(sealed)} is not the report Capsule's id {read.capsule_id}")
    adj = r["audience"] == AUDIENCE_ADJUDICATOR
    if dispute != (r["audience"] == AUDIENCE_DISPUTE):
        raise _bad(f"audience {_go_quote(r['audience'])}: a dispute copy is read whole, by VerifyDisputeCopy, "
                   "and it alone reads nothing else")
    if dispute != (disclosure is not None):
        raise _bad("a dispute copy, and only it, carries book.disclosure")
    if dispute and (opening is not None or words is not None):
        raise _bad("a dispute copy carries no whole book, no opening and no words")
    if not dispute and r["audience"] not in (AUDIENCE_KEEP, AUDIENCE_COUNTERPARTY, AUDIENCE_AUDIT) and not adj:
        raise _bad(f"audience {_go_quote(r['audience'])} is not a copy audience")
    if adj != (r.get("referee", "") != ""):
        raise _bad("an adjudicator's copy, and only it, names a referee")
    if adj != (r["rows_state"] == ROWS_WITHHELD):
        raise _bad(f"an adjudicator's copy, and only it, is withheld; this {r['audience']} copy is "
                   f"{_go_quote(r['rows_state'])}")
    listed = r["rows_state"] == ROWS_LISTED
    if not listed and r["rows"]:
        raise _bad(f"a {r['rows_state']} copy lists no rows")
    if not adj and listed != (r["start"]["state"] == STATE_STARTED):
        raise _bad("a keep, counterparty or audit copy is listed exactly when its deal has started; this one is "
                   f"{_go_quote(r['rows_state'])} at start {_go_quote(r['start']['state'])}")
    if not adj and not listed and r["rows_state"] != ROWS_NOT_STARTED:
        raise _bad(f"rows_state {_go_quote(r['rows_state'])} is not one of listed, not_started, withheld")

    first = verify_book(first_bytes)
    ag = first.record.body  # verify_report checked it is the agreement
    if opening is not None:
        _verify_opening(opening, r["audience"], first.record.block["deal_id"], ag)
    if words is not None:
        try:
            parsed = json.loads(words)
            intent = (ag.get("intent") or {}).get("digest", "")
            verify_words(parsed, r["audience"], first.record.block["deal_id"], ag.get("checkpoint_key", ""), intent,
                         first.record.block["at"])
        except ValueError as exc:
            raise _bad(str(exc)) from None
    other = ROLE_SELLER if ag["role"] == ROLE_BUYER else ROLE_BUYER
    if (replacement is None) != (r.get("replacement") is None):
        raise _bad("book.replacement is carried exactly when the report has a replacement")
    if replacement is not None:
        if r["audience"] not in (AUDIENCE_KEEP, AUDIENCE_COUNTERPARTY):
            raise _bad(f"only a keep or counterparty copy states a replacement, not a {r['audience']} copy")
        try:
            shown = _replacement_read(first, ag, replacement)
        except ValueError as exc:
            raise _bad(str(exc)) from None
        if shown != r["replacement"]:
            raise _bad("the report's replacement is not what its records show")
    term_names = None  # the terms', None when the copy carries no offer
    side_of = {first.key_id: ag["role"]}
    if isinstance(ag.get("counterparty_key"), str):
        side_of[ag["counterparty_key"]] = other
    if isinstance(ag.get("adjudicator"), dict):
        side_of[ag["adjudicator"]["key_id"]] = SIDE_ADJUDICATOR
    if offer is not None:
        try:
            sent = verify_sent(rawjson._b(offer))
        except StageError as exc:
            raise _bad(f"the offer: {exc}") from None
        offerer = first.key_id if ag["side"] == SIDE_OFFERER else ag.get("counterparty_key") or ""
        if sent.record.record_type != TYPE_PROPOSE:
            raise _bad(f"the offer is a {sent.record.record_type} record, not a propose")
        if sent.record.block["deal_id"] != r["deal_id"]:
            raise _bad(f"the offer is of deal {_go_quote(sent.record.block['deal_id'])}, not the report's")
        if sent.digest != ag["offer"]["digest"]:
            raise _bad(f"the offer {sent.digest} is not the offer {ag['offer']['digest']} the agreement cites")
        if sent.key_id != offerer:
            raise _bad("the offer is not signed by the deal's offerer")
        if not same_referee_members(ag, sent.record.body):
            raise _bad("the agreement's backup adjudicator and referee statements are not the offer's")
        if sent.record.record_type == TYPE_PROPOSE:
            term_names = sent.record.body["terms_rows"].get("named") or {}
        # The offer travels whole, and an ask is a way to reach the offerer: an
        # audit copy never carries such an offer (evidencebook#1058).
        if r["audience"] == AUDIENCE_AUDIT and sent.record.body.get("ask") is not None:
            raise _bad("an audit copy carries no offer that names an ask")
    own, cp = r["rests_on"]["own"], r["rests_on"].get("counterparty")
    sides: dict[str, str] = {}
    carried = {}  # record digest -> its pair
    counterpart_log = ""
    for rid in sorted(relied_on, key=lambda k: k.encode("utf-8", "surrogateescape")):
        b = verify_book(rawjson._b(relied_on[rid]))
        if b.record_id != rid:
            raise _bad(f"relied_on {rid} holds the record {b.record_id}")
        if b.record.block["deal_id"] != r["deal_id"]:
            raise _bad(f"relied_on {rid} is of deal {_go_quote(b.record.block['deal_id'])}, not the report's")
        side = side_of.get(b.key_id)
        if side is None:
            raise _bad(f"relied_on {rid} is signed by no party of the agreement")
        theirs = side == other
        if side == ag["role"] and (b.log_id != own["log_id"] or b.seq > own["size"]):
            raise _bad(f"relied_on {rid} is not in the holder's book the report rests on")
        if theirs and cp is not None and (b.log_id != cp["log_id"] or b.seq > cp["counted"]):
            raise _bad(f"relied_on {rid} is not in the counterparty's prefix the report rests on")
        if theirs and cp is None and not adj:
            raise _bad(f"relied_on {rid} is the counterparty's, and the report counted none of its book")
        # An adjudicator's copy names no counterparty prefix: its records sit
        # in one book at least.
        if b.key_id != first.key_id and b.record.record_type == TYPE_AGREE and b.record.body["kind"] == KIND_AGREEMENT:
            if not same_referee_members(b.record.body, ag):
                raise _bad(f"relied_on {rid} is an agreement that states another referee than the holder's")
        if theirs and counterpart_log != "" and b.log_id != counterpart_log:
            raise _bad(f"relied_on {rid} is in another counterparty book than {counterpart_log}")
        if theirs:
            counterpart_log = b.log_id
        sides[rid] = side
        carried[b.digest] = b
    # A record the report lists as not counted is not one the copy relies on,
    # whether or not its rows are listed.
    for n in r.get("not_counted") or []:
        if n["record_id"] in relied_on:
            raise _bad(f"relied_on {n['record_id']} is in not_counted")
    try:
        unchecked = verify_relied_links([*carried.values(), first], side_of, ag["role"], first.digest)
    except ValueError as exc:
        raise _bad(str(exc)) from None
    read = dataclasses.replace(read, agreement_unchecked=tuple(unchecked))
    if listed:
        _verify_unchecked_legs(relied_on, carried, r["rows"], side_of, term_names)
    if not listed:
        return read
    named: set[str] = set()
    for row in r["rows"]:
        for src in row["relied_on"]:
            side = sides.get(src["record"])
            if side is None:
                raise _bad(f"row {_go_quote(row['id'])} relies on {src['record']}, which relied_on does not carry")
            if side != src["side"]:
                raise _bad(f"row {_go_quote(row['id'])} names {src['record']} as the {src['side']}'s, "
                           f"and it is signed by the {side}")
            named.add(src["record"])
    for rid in sorted(sides, key=lambda k: k.encode("utf-8", "surrogateescape")):
        if rid not in named:
            raise _bad(f"relied_on carries {rid}, on which no row relies")
    return read


def _is_named_record(leg, carried: dict, rows: list, side_of: dict, named: dict | None) -> bool:
    """Whether leg is a named record of the terms (PROFILE 4.4), which every
    row lists: the first carried record of the named side's book with the
    name's mark (Go ``isNamedRecord``). A copy that carries no offer (named
    None) names none, so any mark is read as a name there."""
    if not all(any(s["record"] == leg.record_id for s in row["relied_on"]) for row in rows):
        return False
    for mark in leg.record.block.get("marks") or []:
        if named is not None and (mark not in named or named[mark]["side"] != side_of.get(leg.key_id)):
            continue
        if not any(o.key_id == leg.key_id and o.log_id == leg.log_id and o.seq < leg.seq
                   and mark in (o.record.block.get("marks") or []) for o in carried.values()):
            return True
    return False


def _is_first_remedy(leg, carried: dict, side_of: dict, row: dict) -> bool:
    """Whether leg is row's first remedy, which the row lists: of the owing
    side, and no carried record of its book before it is a remedy for the row
    (Go ``isFirstRemedyOf``)."""
    def remedies(read) -> bool:
        body = read.record.body if read.record.record_type in (TYPE_SETTLE, TYPE_PERFORM) else None
        return body is not None and body["remedy_for"] is not None and body["remedy_for"]["row"] == row["id"]

    if side_of.get(leg.key_id) != row["owed_by"] or not remedies(leg):
        return False
    return not any(o.key_id == leg.key_id and o.log_id == leg.log_id and o.seq < leg.seq and remedies(o)
                   for o in carried.values())


def _verify_unchecked_legs(pairs: dict, carried: dict, rows: list, side_of: dict, named: dict | None) -> None:
    """The checks of the relied-on refunds and remedy payments, which the
    payment check read none of (actionstate#3473; Go
    ``verifyUncheckedLegs``): a refund reverses a payment leg the copy
    carries, of its signer's own book and the same terms leg, and a remedy
    names a row of the report. A row that a refund states or is a remedy for
    relied on it before this rule and is not held to it; nor is a named
    record of the terms."""
    def terms_ref(rid: str) -> str:
        member = _settlement_member(_record_members(rawjson._b(pairs[rid])).get(SETTLEMENT_MEMBER))
        return "" if member is None else member["terms_ref"]

    ids = {row["id"] for row in rows}
    by_id = {leg.record_id: leg for leg in carried.values()}
    for row in rows:
        for src in row["relied_on"]:
            leg = by_id.get(src["record"])
            if leg is None or leg.record.record_type != TYPE_SETTLE:
                continue
            body = leg.record.body
            remedy = body["remedy_for"]
            # Relied on before this rule, and read as it was then.
            if _is_named_record(leg, carried, rows, side_of, named) or any(s["row"] == row["id"] for s in body["statements"] or []):
                continue
            if remedy is not None and remedy["row"] not in ids:
                raise _bad(f"relied_on {leg.record_id} is a remedy for {_go_quote(remedy['row'])}, "
                           f"which is no row of the report")
            if body["reverses"] is None or _is_first_remedy(leg, carried, side_of, row):
                continue
            refusal = (f"the refund {leg.record_id} reverses {body['reverses']['digest']}, "
                       f"which this copy does not carry as a payment leg of the same side")
            target = carried.get(body["reverses"]["digest"])
            if target is None or target.key_id != leg.key_id or target.log_id != leg.log_id:
                raise _bad(refusal)
            paid = target.record.body if target.record.record_type == TYPE_SETTLE else None
            if paid is None or paid["reverses"] is not None or paid["remedy_for"] is not None:
                raise _bad(refusal)
            ref = terms_ref(leg.record_id)
            if ref == "" or ref != terms_ref(target.record_id):
                raise _bad(refusal)


def _opened(text: str | None) -> tuple[str, str]:
    """An ``Opened`` as Go reads it: a missing member or a null is empty."""
    if text is None or text == "null":
        return "", ""
    m = rawjson.strict_struct(text, {"nonce": "raw", "text": "raw"})
    return (rawjson.string_value(m["nonce"]) if m["nonce"] is not None else "",
            rawjson.string_value(m["text"]) if m["text"] is not None else "")


def _openings(text: str | None, parts: tuple[str, ...]) -> dict[str, tuple[str, str]] | None:
    """The openings a member of the opening carries, by part, a part left out
    or null not among them; None when the member is left out or null."""
    if text is None or text == "null":
        return None
    m = rawjson.strict_struct(text, {part: "raw" for part in parts})
    return {part: _opened(m[part]) for part in parts if m[part] is not None and m[part] != "null"}


def _open_text(what: str, opened: tuple[str, str], commitment: str) -> None:
    nonce, text = opened
    if not _NONCE_HEX.fullmatch(nonce):
        raise _bad(f"the {what} opening's nonce is not 64 lowercase hex")
    if commit_text(nonce, text) != commitment:
        raise _bad(f"the {what} opening does not open the intent's {what} commitment")


def _verify_opening(opening: str, audience: str, deal_id: str, ag: dict) -> None:
    """The checks of a keep copy's opening member (Go ``verifyOpening``): the
    copy is a keep copy; the agreement cites the intent by its digest; an
    intent that names a seller is a buyer's, as the agreement then is, and
    names the one the agreement binds; an intent that holds ``opened_with`` is
    of the agreement's own side; and each opening carried hashes to its
    commitment: the seller's exactly the ones the intent commits to, and of
    ``opened_with`` any of them."""
    def bad(detail: str) -> StageError:
        return _bad(detail)

    if audience != AUDIENCE_KEEP:
        raise bad(f"the opening is carried on a keep copy only, not a {audience} copy")
    op = rawjson.strict_struct(opening, {"intent": "raw", "seller": "raw", "opened_with": "raw"})
    intent_text = op["intent"] if op["intent"] is not None else "null"
    try:
        _check_record(rawjson._b(intent_text))
        rec = _decode_record(rawjson._b(intent_text))
    except StageError as exc:
        raise bad(f"the opening's intent: {exc}") from None
    except Exception as exc:  # a text the types do not read, as Go's Decode refuses
        raise bad(f"the opening's intent: {exc}") from None
    seller, sealed = None, None
    if rec.record_type == "intent":
        seller, sealed = rec.body.get("seller"), rec.body.get("opened_with")
    if not isinstance(seller, dict) and not isinstance(sealed, dict):
        raise bad("the opening's intent names no seller and holds no opened_with")
    if isinstance(seller, dict) and ag["role"] != ROLE_BUYER:
        raise bad("the opening is the buyer's: this agreement is the seller's")
    if isinstance(sealed, dict) and rec.body.get("party_role") != ag["role"]:
        raise bad("the opening's intent is not of the agreement's side")
    digest = _record_digest(rawjson._b(intent_text))
    cited = ag.get("intent")
    if not isinstance(cited, dict) or cited.get("digest") != digest:
        raise bad(f"the opening's intent {digest} is not the intent the agreement cites")
    if rec.block.get("deal_id") not in (None, "", deal_id):
        raise bad("the intent the agreement cites is another deal's")
    if isinstance(seller, dict):
        key, cpk = seller.get("key"), ag.get("counterparty_key")
        if (key is None) != (cpk is None) or (key is not None and key != cpk):
            raise bad("the opening's intent names a seller by another key than the agreement's counterparty")

    texts = _openings(op["seller"], ("name", "domain"))
    if not isinstance(seller, dict):
        if texts is not None and ("domain" in texts or texts.get("name", ("", "")) != ("", "")):
            raise bad("a seller opening is carried, and the intent names no seller")
    else:
        texts = texts or {}
        _open_text("name", texts.get("name", ("", "")), seller["name_commitment"])
        commitment = seller.get("domain_commitment") or ""
        if commitment == "" and "domain" in texts:
            raise bad("a domain opening is carried, and the intent commits to no domain")
        if commitment != "" and "domain" not in texts:
            raise bad("the intent commits to a domain and its opening is not carried")
        if "domain" in texts:
            _open_text("domain", texts["domain"], commitment)

    values = _openings(op["opened_with"], _OPENED_WITH)
    if values is None:
        return
    if not isinstance(sealed, dict):
        raise bad("an opened_with opening is carried, and the intent holds no opened_with")
    for part, opened in values.items():
        _open_text(part, opened, sealed[part]["commitment"])
        if opened[1] == "":
            raise bad(f'the {part} opening is empty: a value nobody gave is "not known"')
        if part == "refundable" and opened[1] not in ("yes", "no", "not known"):
            raise bad("the refundable opening is not yes, no or not known")


# -- the keep copy's words (actionstate#3405) ----------------------------------------

_HEADER_TYPE = "deal_step"
_LINE = {"checkpoint", "record_id", "record", "header", "capsule", "inclusion", "openings"}
_PROOF = {"v", "kind", "size", "leaf_index", "witness", "peaks_left", "peaks_right"}
_CHECKPOINT = {"kind", "log_id", "id", "entries", "root", "tree_size", "key_id", "issued_at", "statement"}
_LOWER_HEX = re.compile(r"(?:[0-9a-f]{2})*")


def _object(value, keys: set, what: str, optional: set = frozenset()) -> dict:
    if not isinstance(value, dict) or not keys <= set(value) <= keys | optional:
        raise ValueError(f"the words' {what} does not carry exactly its members")
    return value


def _checkpoint(listed, pinned: str):
    _object(listed, _CHECKPOINT, "checkpoint")
    try:
        statement = base64.b64decode(listed["statement"], validate=True)
        if base64.b64encode(statement).decode() != listed["statement"]:
            raise ValueError("a checkpoint of the words states a statement that is not canonical base64")
        signed = read_checkpoint(statement)
    except (InvalidError, binascii.Error, TypeError) as exc:
        raise ValueError(f"the words' checkpoint: {exc}") from None
    if not pinned or signed.key_id != pinned:
        raise ValueError(f"the words' checkpoint is signed by {signed.key_id}, not the agreement's checkpoint_key")
    for name in ("kind", "log_id", "id", "entries", "root", "tree_size", "key_id"):
        # The type too: 9.0 equals 9 here, and no other reader takes it.
        if type(listed[name]) is not type(getattr(signed, name)) or listed[name] != getattr(signed, name):
            raise ValueError(f"the words' checkpoint lists a {name} that is not the signed one")
    if not isinstance(listed["issued_at"], str) \
            or gotime.parse(listed["issued_at"]) != divmod(signed.issued_at_ns, 1_000_000_000):
        raise ValueError("the words' checkpoint lists an issued_at that is not the signed one")
    return signed


def _hashes(value) -> list:
    if not isinstance(value, list) or not all(isinstance(h, str) and _LOWER_HEX.fullmatch(h) for h in value):
        raise ValueError("the words' inclusion proof does not show it under the checkpoint")
    return value


def _included(proof, checkpoint, capsule_id: str) -> bool:
    _object(proof, _PROOF, "inclusion proof", {"leaf"})
    # A proof that names no leaf format is a cll-02 one; a journal whose log has
    # the mmr-profile-01 leaf names it.
    leaf = proof.get("leaf", "cll-02")
    if leaf not in ("cll-02", "mmr-profile-01"):
        return False
    if any(type(proof[name]) is not int for name in ("v", "size", "leaf_index")) or type(proof["kind"]) is not str:
        return False
    built = InclusionProof(v=proof["v"], kind=proof["kind"], size=proof["size"], leaf_index=proof["leaf_index"],
                           witness=_hashes(proof["witness"]), peaks_left=_hashes(proof["peaks_left"]),
                           peaks_right=_hashes(proof["peaks_right"]))
    return proof["size"] == checkpoint.tree_size and verify_inclusion(
        bytes.fromhex(checkpoint.root), checkpoint.tree_size, proof["leaf_index"], bytes.fromhex(capsule_id), built,
        leaf_format=leaf)


def verify_words(words: dict, audience: str, deal_id: str, checkpoint_key: str, intent: str,
                 agreed_at: str = "") -> None:
    """The checks of a keep copy's words member (Go ``verifyWords``). Raises
    :class:`ValueError` where Go refuses."""
    try:
        _words(words, audience, deal_id, checkpoint_key, intent, agreed_at)
    except (TypeError, AttributeError, KeyError) as exc:
        raise ValueError(f"the words are not as their member states them: {exc!r}") from None


def _words(words: dict, audience: str, deal_id: str, checkpoint_key: str, intent: str, agreed_at: str) -> None:
    if audience != AUDIENCE_KEEP:
        raise ValueError(f"the words are carried on a keep copy only, not a {audience} copy")
    member = "limit_changed_outside"
    _object(words, {"checkpoints", "lines"} | ({member} & set(words)), "member")
    if member in words and words[member] is not True:
        raise ValueError("the words' limit_changed_outside is true or left out")
    if not words["checkpoints"] or not words["lines"]:
        raise ValueError("the words carry no checkpoint or no line")
    checkpoints = [_checkpoint(c, checkpoint_key) for c in words["checkpoints"]]
    # The intents the copy carries, so that a confirmation of any of them is
    # read as this deal's; _words_chain says which it may carry.
    intents = {intent} - {""}
    for line in words["lines"]:
        block = (line.get("record") or {}).get("x-deal-v1") if isinstance(line, dict) else None
        if isinstance(block, dict) and block.get("record_type") == "intent":
            intents.add(line.get("record_id"))
    seen: set = set()
    records = []
    for line in words["lines"]:
        _object(line, _LINE, "line")
        at = line["checkpoint"]
        if type(at) is not int or not 0 <= at < len(checkpoints):
            raise ValueError("a line of the words names no checkpoint")
        if line["record_id"] in seen:
            raise ValueError("the words repeat a record")
        seen.add(line["record_id"])
        block = _words_line(line, checkpoints[at], deal_id, intents)
        records.append(_WordsRecord(line["record_id"], block[0], block[1], gotime.parse(block[0]["at"]),
                                    checkpoints[at].log_id, line["inclusion"]["leaf_index"]))
    _words_chain(records, deal_id, intent, gotime.parse(agreed_at) if agreed_at else None)


@dataclass(frozen=True)
class _WordsRecord:
    """One verified line of the words with its place in the journal."""

    digest: str
    block: dict
    body: dict
    at: tuple
    log: str
    leaf: int

    def before(self, other: "_WordsRecord") -> bool:
        # By time, which never goes back in a journal, then by place in one
        # window's log.
        if self.at != other.at:
            return self.at < other.at
        return self.log == other.log and self.leaf < other.leaf


def _words_chain(records: list, deal_id: str, cited: str, agreed_at) -> None:
    """The checks of the deal's chain of intents on its own copy (Go
    ``verifyWordsChain``; actionstate#3472)."""
    intents = {r.digest: r for r in records if r.block["record_type"] == "intent"}
    # The cited one may serve more than one deal, never another deal.
    if cited in intents and intents[cited].block.get("deal_id", "") not in ("", deal_id):
        raise ValueError("the intent the agreement cites is another deal's")
    later = [r for r in intents.values() if r.digest != cited and replaced(r.block)]
    if any(r.block.get("deal_id", "") != deal_id for r in later):
        raise ValueError("a later intent the agreement does not cite is not this deal's")
    named = {replaced(r.block) for r in intents.values() if r.block.get("deal_id", "") == deal_id} - {""}
    openings = [r for r in intents.values() if not replaced(r.block)]
    if any(r.digest != cited and r.digest not in named for r in openings):
        raise ValueError("a line's intent is not the intent the agreement cites, and no later intent of the deal "
                         "replaces it")
    if len(openings) > 1:
        raise ValueError("the words carry two opening intents")
    if later and cited not in intents:
        raise ValueError("the words carry a later intent without the intent the agreement cites")

    # The confirmations of each intent that said yes, and the intents that
    # were only answered too late.
    yes: dict = {}
    answered = set()
    for r in records:
        if r.block["record_type"] != "approval" or r.body.get("choice") != "confirm_limits":
            continue
        for digest in intents:
            if _approves(r.block) == [digest]:
                answered.add(digest)
                if r.body.get("proceed"):
                    yes.setdefault(digest, []).append(r)

    # The agreement cites an intent that waits for no yes when it is sealed.
    if cited in intents and not any(agreed_at is None or a.at <= agreed_at for a in yes.get(cited, ())):
        over = intents.get(replaced(intents[cited].block))
        # The opening intent never waits, whatever was asked about it later.
        if (cited in answered and replaced(intents[cited].block)) or (over is not None and _raises(intents[cited].body, over.body)):
            raise ValueError("the agreement cites a change that never had its yes")

    for new in intents.values():
        old = intents.get(replaced(new.block))
        if new.block.get("deal_id", "") != deal_id or old is None:
            continue
        if not old.before(new):
            raise ValueError("a later intent replaces one the journal does not hold before it")
        if old.digest in answered and replaced(old.block) and old.digest not in yes:
            raise ValueError("a later intent replaces one that never took effect")
        # One that raised what it replaced waited for its yes.
        over = intents.get(replaced(old.block))
        if over is not None and _raises(old.body, over.body) and not any(
                a.before(new) for a in yes.get(old.digest, ())):
            raise ValueError("a later intent replaces a raise that had no yes before it")
        for between in intents.values():
            if old.before(between) and between.before(new) and any(a.before(new) for a in yes.get(between.digest, ())):
                raise ValueError("a later intent replaces one that was no longer in force: another of the chain "
                                 "had its yes")


def _raises(body: dict, over: dict) -> bool:
    """Whether an intent asks for more than the one it replaces, by what a
    copy shows (Go ``raises``)."""
    total, before = body.get("max_total_minor"), over.get("max_total_minor")
    if total is not None and before is not None and total > before:
        return True
    allowed, held = body.get("allowed"), over.get("allowed")
    return allowed is not None and held is not None and any(a not in held for a in allowed)


def _approves(block: dict) -> list:
    return [ref.get("digest") for ref in block.get("refs") or () if ref.get("rel") == "approves"]


def _journal_record(line: dict, checkpoint) -> tuple:
    """The checks that the Capsule commits to the header of the journal record
    of the payload, under ``checkpoint``; returns the record and its digest.
    ``book.words`` and ``book.disclosure`` share them."""
    raw = json.dumps(line["record"], ensure_ascii=False).encode()
    try:
        _check_record(raw)
        digest = _record_digest(raw)
        record = _decode_record(raw)
    except StageError as exc:
        raise ValueError(f"a line's record: {exc}") from None
    if digest != line["record_id"]:
        raise ValueError("a line's record_id is not the record's digest")
    header, capsule = line["header"], line["capsule"]
    if (not isinstance(header, dict) or header.get("book_id") != checkpoint.log_id
            or header.get("record_type") != _HEADER_TYPE or header.get("links") not in (None, [])
            or header.get("payload_commitments") != [digest]):
        raise ValueError("a line's header is not the journal record of this payload")
    # The id recomputes without these members, so one would carry anything.
    if not isinstance(capsule, dict) or {"signature", "key_id"} & set(capsule):
        raise ValueError("a line's Capsule carries a member its id does not commit to")
    try:
        committed = capsule["model_attestation"]["compute_attestation"]["agent_input_digest"]
        capsule_id = compute_capsule_id(capsule)
        if committed != json_digest(header):
            raise ValueError("a line's Capsule does not commit to its header")
        if capsule.get("capsule_id") != capsule_id:
            raise ValueError("a line's Capsule id does not recompute")
    except (KeyError, TypeError, AttributeError):
        raise ValueError("a line's Capsule is not a journal record's") from None
    if not _included(line["inclusion"], checkpoint, capsule_id):
        raise ValueError("a line's inclusion proof does not show it under the checkpoint")
    return record, digest


def _words_line(line: dict, checkpoint, deal_id: str, intents: set) -> tuple:
    record, _ = _journal_record(line, checkpoint)
    block, body = record.block, record.body
    if block["record_type"] == "intent":
        member = "verbatim_commitment"
    elif block["record_type"] == "approval":
        approved = _approves(block)
        cites = body.get("choice") == "confirm_limits" and len(approved) == 1 and approved[0] in intents
        if block.get("deal_id", "") != deal_id and not cites:
            raise ValueError("a line's approval is another deal's")
        member = "said_commitment"
    else:
        raise ValueError(f"a {block['record_type']} record carries no words")
    openings = line["openings"]
    if not isinstance(openings, list) or len(openings) != 1:
        raise ValueError(f"a line opens something other than the record's {member}")
    o = _object(openings[0], {"member", "nonce", "text"}, "opening")
    if o["member"] != member or not isinstance(o["nonce"], str) or not _NONCE_HEX.fullmatch(o["nonce"]) \
            or not isinstance(o["text"], str) \
            or commit_text(o["nonce"], o["text"]) != body.get(member):
        raise ValueError(f"a line's text does not open the record's {member}")
    return block, body
