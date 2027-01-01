# SPDX-License-Identifier: Apache-2.0
"""A v1 record's strict reading, its checks and its digest, as Go's
``dealprofile/xdealv1`` (``check.go``, ``record.go``).

A refusal matches Go's in its stage and, at the record and agreement
stages, in its text. At the schema stage the detail is ``jsonschema``'s
wording where Go's validator has its own, and at the canonicalization stage
a JCS failure carries the Python JCS implementation's text.
"""
from __future__ import annotations

import hashlib
import json
import re
from dataclasses import dataclass
from functools import lru_cache
from pathlib import Path
from typing import Any

from agent_action_capsule import cosekey
from agent_action_capsule.canonical import jcs, json_digest, loads_bounded
from jsonschema import Draft202012Validator
from referencing import Registry, Resource

from ..check import StageError, _Float, _float, _go_quote, _go_v, _leaves, _refuse_constant
from . import dispute_copy, gotime, gotypes, outside_word
from ..re2 import go_patterns as _go_patterns
from .gotypes import ABSENT, GoTypeError
from .names import (
    ASK_INSIDE, ASK_OUTSIDE, ASK_SIGNATURE_DOMAIN, ASK_TO_HOLDER, ASK_UNCHECKED, ASKER_ADJUDICATOR,
    ASKER_COUNTERPARTY, ROW_KIND_SHARING, SHARE_DERIVATIONS,
    CANONICALIZATION, CHOICE_CONFIRM, DIGEST_ALG, KIND_AGREEMENT, KIND_DISPUTE, PROFILE, RECORD_REF,
    SIDE_ACCEPTOR, SIDE_OFFERER, TYPE_ADMIT, TYPE_AGENT_MOVE, TYPE_AGREE, TYPE_ANSWER, TYPE_APPROVAL, TYPE_ASK,
    TYPE_CHALLENGE_DECISION, TYPE_SENT_MESSAGE, TYPE_APPROVAL_NOTICE, TYPE_CHECK, TYPE_CLAIM, TYPE_COUNTERPARTY_PROFILE, TYPE_DETAIL_CHANGE,
    TYPE_DISCLOSURE, TYPE_DISPUTE,
    TYPE_EVIDENCE, TYPE_INTENT, TYPE_MESSAGE, TYPE_PERFORM, TYPE_PROPOSE, TYPE_RULES_VERDICT, TYPE_RULING,
    TYPE_SALE, TYPE_SALE_UNPOST, TYPE_SETTLE, TYPE_STATEMENT, TYPE_THREAD, TYPE_THREAD_OPENED, TYPE_VERDICT,
)

__all__ = [
    "STAGE_CANONICALIZATION", "STAGE_SCHEMA", "STAGE_RECORD", "STAGE_DIGEST", "STAGE_AGREEMENT",
    "PLACEMENT_DEAL_BOOK", "PLACEMENT_CASE_BOOK", "PLACEMENT_JOURNAL", "Record", "SealContext", "StageError",
    "check", "check_agreement", "check_dispute", "check_ruling", "check_sealed", "decode", "digest", "encode",
    "placement_of", "profile_schema", "ref_to", "rows_digest",
]

STAGE_CANONICALIZATION = "canonicalization"
STAGE_SCHEMA = "schema"
#: The record checks of design §3: where a record is sealed, deal_id
#: presence, and the rules within one record that the schema does not state.
STAGE_RECORD = "record"
STAGE_DIGEST = "digest"
#: An agreement, dispute or ruling read against another record.
STAGE_AGREEMENT = "agreement"

PLACEMENT_DEAL_BOOK = "deal_book"
PLACEMENT_CASE_BOOK = "case_book"
PLACEMENT_JOURNAL = "journal"

_DEAL_BOOK_TYPES = (TYPE_PERFORM, TYPE_SETTLE, TYPE_STATEMENT, TYPE_DISPUTE, TYPE_RULES_VERDICT)
_NO_DEAL_ID = (TYPE_INTENT, TYPE_ADMIT, TYPE_SALE, TYPE_THREAD, TYPE_THREAD_OPENED, TYPE_SALE_UNPOST,
               TYPE_COUNTERPARTY_PROFILE, TYPE_DISCLOSURE)
_JOURNEY_TYPES = (TYPE_MESSAGE, TYPE_SENT_MESSAGE, TYPE_CLAIM, TYPE_EVIDENCE, TYPE_DETAIL_CHANGE, TYPE_AGENT_MOVE)
_ASK_TYPES = (TYPE_ASK, TYPE_ANSWER)

_DATA = Path(__file__).resolve().parent.parent / "_data" / "schemas"


def _err(stage: str, detail: str) -> StageError:
    return StageError(stage, detail)


# -- the record as Go's types hold it --------------------------------------------------


#: The values of a record's counterparty_class (AAC standard-history §7).
COUNTERPARTY_CLASSES = ("person_agent", "business_agent", "shop_preauth")


@dataclass(frozen=True)
class Record:
    """A v1 record read into Go's types (Go ``xdealv1.Record``): ``block``
    and ``body`` are the Go values :mod:`gotypes` reads, a ``dict`` per
    struct with every field, zero values included. As Go marshals a
    record's current fields, :attr:`value`, and every check and digest of a
    record, writes them as they are now."""

    block: dict
    body: dict
    #: SH §7's counterparty_class, a top-level member of the record beside
    #: the block and the body (Go ``Record.CounterpartyClass``); "" leaves it out.
    counterparty_class: str = ""

    @property
    def record_type(self) -> str:
        return self.block["record_type"]

    @property
    def value(self) -> Any:
        """The record's JSON as the types write it (Go ``Record.MarshalJSON``)."""
        t = gotypes.body_type(self.block["record_type"])
        if self.block["record_type"] == TYPE_EVIDENCE and outside_word.names_a_role(self.body):
            t = outside_word.BODY
        if t is None:
            raise ValueError(f"xdealv1: record type {_go_quote(self.block['record_type'])} is not an x-deal-v1 type")
        out = {PROFILE: gotypes.write(self.block, gotypes.block_type()), "body": gotypes.write(self.body, t)}
        if self.counterparty_class != "":
            out["counterparty_class"] = self.counterparty_class
        return out


def _record_of(doc: Any) -> Record:
    """Go ``Record.UnmarshalJSON`` over a decoded value: the two members,
    the block, the body of its type, then the round trip."""
    if not isinstance(doc, dict):
        raise GoTypeError("json: cannot read a non-object into a record")
    for k in doc:
        if k not in (PROFILE, "body", "counterparty_class"):
            raise GoTypeError(f"json: unknown field {json.dumps(k)}")
    if PROFILE not in doc or "body" not in doc:
        raise GoTypeError("xdealv1: a record has an x-deal-v1 block and a body")
    try:
        block = gotypes.read(doc[PROFILE], gotypes.block_type())
    except GoTypeError as exc:
        raise GoTypeError(f"xdealv1: the x-deal-v1 block: {exc}") from None
    t = gotypes.body_type(block["record_type"])
    if block["record_type"] == TYPE_EVIDENCE and outside_word.names_a_role(doc["body"]):
        t = outside_word.BODY
    if t is None:
        raise GoTypeError(f"xdealv1: record type {_go_quote(block['record_type'])} is not an x-deal-v1 type")
    try:
        body = gotypes.read(doc["body"], t)
    except GoTypeError as exc:
        raise GoTypeError(f"xdealv1: a {block['record_type']} body: {exc}") from None
    klass = doc.get("counterparty_class")
    if klass is not None:
        if not isinstance(klass, str):
            raise GoTypeError("json: cannot unmarshal a non-string into a record's counterparty_class")
        if klass not in COUNTERPARTY_CLASSES:
            raise GoTypeError("xdealv1: counterparty_class is person_agent, business_agent or shop_preauth")
    r = Record(block, body, klass or "")
    try:
        want = jcs(doc)
    except Exception as exc:  # noqa: BLE001 - Go's sameRecord refuses what JCS refuses (a float)
        raise GoTypeError(f"xdealv1: {exc}") from None
    if jcs(r.value) != want:
        raise GoTypeError("xdealv1: the record's text does not read as its type: it would encode to other bytes")
    return r


def decode(record: Any) -> Record:
    """Reads a v1 record's JSON text (Go ``xdealv1.Decode``): it refuses
    what the text check refuses, a member the types do not name, and text
    the types would not encode back to. It runs no schema or record check:
    :func:`check` does. ``record`` is text (``bytes`` or ``str``) or a
    :class:`Record`."""
    if isinstance(record, Record):
        return record
    return _record_of(_read_text(_raw(record)))


# -- the text --------------------------------------------------------------------------


def _raw(record: Any) -> bytes:
    if isinstance(record, Record):
        record = record.value
    if isinstance(record, (bytes, bytearray)):
        return bytes(record)
    if isinstance(record, str):
        try:
            return record.encode("utf-8")
        except UnicodeEncodeError:
            raise _err(STAGE_CANONICALIZATION, "invalid UTF-8") from None
    try:
        return json.dumps(record, ensure_ascii=False, allow_nan=False).encode("utf-8")
    except ValueError as exc:  # a float no JSON number holds, set on a Record by hand
        raise _err(STAGE_CANONICALIZATION, f"not JCS-serializable: {exc}") from None


def _hex4(b: bytes) -> int:
    r = 0
    for c in b:
        r <<= 4
        if 0x30 <= c <= 0x39:
            r |= c - 0x30
        elif 0x61 <= c <= 0x66:
            r |= c - 0x61 + 10
        elif 0x41 <= c <= 0x46:
            r |= c - 0x41 + 10
    return r


def _check_text(raw: bytes) -> None:
    """Go ``checkText``: invalid UTF-8, an escaped surrogate outside a pair,
    and an object member given twice are refused."""
    try:
        raw.decode("utf-8")
    except UnicodeDecodeError:
        raise _err(STAGE_CANONICALIZATION, "invalid UTF-8") from None
    in_string = False
    i, n = 0, len(raw)
    while i < n:
        c = raw[i]
        if not in_string:
            in_string = c == 0x22
        elif c == 0x22:
            in_string = False
        elif c == 0x5C and i + 1 < n:
            i += 1
            if raw[i] != 0x75 or i + 4 >= n:
                i += 1
                continue
            r = _hex4(raw[i + 1:i + 5])
            i += 4
            if 0xD800 <= r <= 0xDFFF:
                if r >= 0xDC00 or i + 6 >= n or raw[i + 1] != 0x5C or raw[i + 2] != 0x75:
                    raise _err(STAGE_CANONICALIZATION, "an escaped surrogate outside a pair")
                lo = _hex4(raw[i + 3:i + 7])
                if not 0xDC00 <= lo <= 0xDFFF:
                    raise _err(STAGE_CANONICALIZATION, "an escaped surrogate outside a pair")
                i += 6
        i += 1


def _pairs(pairs: list[tuple[str, Any]]) -> dict:
    out: dict = {}
    for k, v in pairs:
        if k in out:
            raise _Repeat(k)
        out[k] = v
    return out


class _Repeat(ValueError):
    def __init__(self, name: str) -> None:
        super().__init__(f"member {_go_quote(name)} given twice")


def _read_text(raw: bytes) -> Any:
    """The text check, then one JSON value with numbers as written."""
    _check_text(raw)
    try:
        # Bounded as Go's JCS bounds nesting (AAC MAX_NESTING_DEPTH, 128 in
        # both): deeper text is a canonicalization refusal in both.
        return loads_bounded(raw.decode("utf-8"), object_pairs_hook=_pairs, parse_float=_float,
                             parse_constant=_refuse_constant)
    except _Repeat as exc:
        raise _err(STAGE_CANONICALIZATION, str(exc)) from None
    except ValueError as exc:
        raise _err(STAGE_CANONICALIZATION, f"not one JSON value: {exc}") from None


# -- the stages ------------------------------------------------------------------------


def check(record: Any) -> None:
    """Runs the stages over ``record`` (canonicalization, schema, record);
    raises the first refusal as a :class:`StageError` (Go ``Check``)."""
    raw = _raw(record)
    _check(_read_text(raw))


def encode(record: Any) -> tuple[bytes, str]:
    """A record's payload, the JCS bytes it seals, and its record digest,
    once it passes :func:`check` (Go ``Encode``)."""
    doc = _read_text(_raw(record))
    _check(doc)
    return jcs(doc), json_digest(doc)


def digest(record: Any) -> str:
    """A record's record digest: lowercase hex SHA-256 over its JCS bytes,
    with no normalization pass (Go ``Digest``)."""
    return json_digest(_read_text(_raw(record)))


def rows_digest(terms_rows: Any) -> str:
    """The rows digest of an offer's terms_rows: SHA-256 over the JCS bytes
    of rows and named together, as Go's ``TermsRows`` writes them (§4.2,
    Go ``RowsDigest``). ``terms_rows`` is JSON text, or a JSON value (the
    Go value of a :class:`Record` body's ``terms_rows`` included): it is read
    into the type and written back, so a zero value ``omitzero`` leaves out
    is left out."""
    t = gotypes.terms_rows_type()
    if isinstance(terms_rows, (bytes, bytearray, str)):
        terms_rows = _read_text(_raw(terms_rows))
    return json_digest(gotypes.write(gotypes.read(_go_json(terms_rows), t), t))


def _go_json(v: Any) -> Any:
    """A Go value as JSON: the markers of an absent member as absent."""
    if isinstance(v, dict):
        return {k: _go_json(e) for k, e in v.items() if e is not ABSENT and e is not gotypes.NIL_RAW}
    if isinstance(v, list):
        return [_go_json(e) for e in v]
    return v


def ref_to(d: str) -> dict:
    """The digest reference to a record with digest ``d`` (Go ``RefTo``)."""
    return {"type": RECORD_REF, "digest_alg": DIGEST_ALG, "digest": d}


def _check(doc: Any) -> None:
    rec = doc if isinstance(doc, dict) else {}
    blk = rec.get(PROFILE)
    if not isinstance(blk, dict):
        raise _err(STAGE_CANONICALIZATION, "no x-deal-v1 block")
    c = blk.get("canonicalization")
    if not (isinstance(c, str) and c == CANONICALIZATION):
        raise _err(STAGE_CANONICALIZATION, f'canonicalization must be exactly "jcs" (got {_go_v(c)}); fail closed')
    _no_floats(doc, "$")
    try:
        jcs(doc)
    except Exception as exc:  # noqa: BLE001 - every JCS refusal is this stage's
        raise _err(STAGE_CANONICALIZATION, f"not JCS-serializable: {exc}") from None
    _stage_schema(doc)
    try:
        r = _record_of(doc)
    except GoTypeError as exc:
        raise _err(STAGE_SCHEMA, str(exc)) from None
    _check_record(r)


def _no_floats(v: Any, path: str) -> None:
    if isinstance(v, _Float):
        raise _err(STAGE_CANONICALIZATION, f"a float at {path}; numbers are integers")
    if isinstance(v, dict):
        for k in sorted(v):
            _no_floats(v[k], f"{path}.{k}")
    elif isinstance(v, list):
        for i, e in enumerate(v):
            _no_floats(e, f"{path}[{i}]")


def profile_schema() -> bytes:
    """The raw x-deal-v1 record schema."""
    return (_DATA / "x-deal-v1.schema.json").read_bytes()


@lru_cache(maxsize=None)
def _validator() -> Draft202012Validator:
    v0 = _go_patterns(json.loads((_DATA / "x-deal-v0.schema.json").read_bytes()))
    v1 = _go_patterns(json.loads(profile_schema()))
    registry = Registry().with_resources([
        ("https://agentactioncapsule.org/profiles/x-deal-v0/record.schema.json", Resource.from_contents(v0)),
        ("https://agentactioncapsule.org/profiles/x-deal-v1/record.schema.json", Resource.from_contents(v1)),
    ])
    return Draft202012Validator(v1, registry=registry)


@lru_cache(maxsize=None)
def _v0_body_validator(name: str) -> Draft202012Validator:
    v0 = _go_patterns(json.loads((_DATA / "x-deal-v0.schema.json").read_bytes()))
    schema = {"$ref": f"https://agentactioncapsule.org/profiles/x-deal-v0/record.schema.json#/$defs/{name}"}
    registry = Registry().with_resource(
        "https://agentactioncapsule.org/profiles/x-deal-v0/record.schema.json", Resource.from_contents(v0))
    return Draft202012Validator(schema, registry=registry)


def _schema_errors(validator: Draft202012Validator, doc: Any) -> list[str]:
    errs = sorted(validator.iter_errors(doc), key=lambda e: [str(p) for p in e.absolute_path])
    leaves: list[str] = []
    for e in errs:
        _leaves(e, leaves)
    return leaves


def _stage_schema(doc: Any) -> None:
    leaves = _schema_errors(_validator(), doc)
    if leaves:
        raise StageError(STAGE_SCHEMA, leaves[0], leaves)


# -- where a record is sealed ----------------------------------------------------------


def placement_of(record: Any) -> str:
    """Where a record of this type and block is sealed (§3.2, Go
    ``PlacementOf``): an agreement, perform, settle, statement, dispute and
    rules_verdict in a deal book; a ruling in a case book; an ask or answer
    in a deal book when it has a seq, else in the journal; every other
    record in the journal."""
    r = decode(record)
    t = r.record_type
    if t in (TYPE_RULING, TYPE_CHALLENGE_DECISION):
        return PLACEMENT_CASE_BOOK
    if t in _DEAL_BOOK_TYPES:
        return PLACEMENT_DEAL_BOOK
    if t == TYPE_AGREE:
        return PLACEMENT_DEAL_BOOK if r.body["kind"] == KIND_AGREEMENT else PLACEMENT_JOURNAL
    if t in _ASK_TYPES and r.block["seq"] > 0:
        return PLACEMENT_DEAL_BOOK
    return PLACEMENT_JOURNAL


def _check_record(r: Record) -> None:
    b, t = r.block, r.record_type
    place = placement_of(r)
    seen_present = b["seen"] is not ABSENT
    # A later intent names the one it replaces, and cites nothing else; no
    # other record carries such a ref (actionstate#3472).
    if replaced(r.block) and (place != PLACEMENT_JOURNAL or t != TYPE_INTENT or len(b["refs"]) != 1):
        raise _err(STAGE_RECORD, "only a later intent carries a replaces ref, and it carries that one ref alone")
    if place in (PLACEMENT_DEAL_BOOK, PLACEMENT_CASE_BOOK):
        if b["seq"] < 1:
            raise _err(STAGE_RECORD, f"a {t} record in a {place} carries its seq")
        if (b["prev"] is not None) != (b["seq"] > 1):
            raise _err(STAGE_RECORD, "a book record carries prev exactly when its seq is past 1")
        if place == PLACEMENT_CASE_BOOK:
            if seen_present or b["agreement_ref"] is not None:
                raise _err(STAGE_RECORD, f"a {t} carries no seen and no agreement_ref")
        else:
            if not seen_present:
                raise _err(STAGE_RECORD,
                           "a deal-book record carries seen (null when nothing is held from the other side)")
            if b["refs"] is not None:
                raise _err(STAGE_RECORD,
                           "a deal-book record carries no refs: it cites only through its type's own members")
            if (b["agreement_ref"] is not None) != (b["seq"] > 1):
                raise _err(STAGE_RECORD, "a deal-book record carries agreement_ref exactly when its seq is past 1")
            if t == TYPE_AGREE and r.body["kind"] == KIND_AGREEMENT and b["seq"] != 1:
                raise _err(STAGE_RECORD, "an agreement opens its deal book: seq 1")
            if t != TYPE_AGREE and b["seq"] == 1:
                raise _err(STAGE_RECORD, f"a deal book opens with its agreement, not a {t}")
    else:
        if b["seq"] != 0 or b["prev"] is not None or b["agreement_ref"] is not None or seen_present:
            raise _err(STAGE_RECORD, "a journal record carries no seq, prev, agreement_ref or seen, so a record "
                                     "sent whole shows no place in the journal")
        if t == TYPE_SENT_MESSAGE and any(b[m] is not None for m in ("refs", "marks", "counterparty")):
            raise _err(STAGE_RECORD, "a sent message carries no refs, marks or counterparty fingerprint: it cites "
                                     "only previous and seen")
        if t == TYPE_APPROVAL_NOTICE and any(b[m] is not None for m in ("refs", "marks", "counterparty")):
            raise _err(STAGE_RECORD, "an approval statement carries no refs, marks or counterparty fingerprint: it cites "
                                     "only what its body names")
        if t == TYPE_PROPOSE and b["refs"] is not None:
            raise _err(STAGE_RECORD, "an offer, sent whole, carries no refs: it cites only through counter_to")
        if t == TYPE_AGREE and (b["refs"] is not None or b["marks"] is not None or b["counterparty"] is not None):
            raise _err(STAGE_RECORD, f"a {r.body['kind']} carries no refs, marks or counterparty fingerprint: it "
                                     "names nothing beyond the offer it answers")
    _check_dates(r)
    _check_deal_id(r, place)
    _check_body(r)


REPLACES = "replaces"


def replaced(block: dict) -> str:
    """The digest a later intent's replaces ref names, "" for a record with
    none (Go ``replaced``)."""
    return next((ref["digest"] for ref in block.get("refs") or () if ref.get("rel") == REPLACES), "")


def _check_deal_id(r: Record, place: str) -> None:
    t, has = r.record_type, r.block["deal_id"] != ""
    required = absent = False
    if place != PLACEMENT_JOURNAL:
        required = True
    elif t in _JOURNEY_TYPES or t in _ASK_TYPES:
        pass
    elif t == TYPE_INTENT and replaced(r.block):
        # A later intent made for one deal carries its deal_id; one that
        # serves more than one deal, or none yet, does not.
        pass
    elif t in _NO_DEAL_ID:
        absent = True
    elif t == TYPE_APPROVAL:
        if r.body["choice"] == CHOICE_CONFIRM:
            absent = True
        else:
            required = True
    else:
        required = True
    if required and not has:
        raise _err(STAGE_RECORD, f"a {t} record carries deal_id")
    if absent and has:
        raise _err(STAGE_RECORD, f"a {t} record carries no deal_id: it predates or spans deals")


_REFEREE_MEMBERS = ("backup_adjudicator", "adjudicator_statement", "backup_adjudicator_statement")


def _given(v: Any) -> Any:
    """A member's value, an absent one read as null. By type: a deep copy of a
    record copies the absent marker too."""
    return None if isinstance(v, type(ABSENT)) else v


def backup_named(agreement_body: Any) -> bool:
    """Whether an agreement's body names a backup adjudicator (Go
    ``BackupNamed``).

    It is the one place that decides which rulings count when a backup is
    named: none does. This version does not work out which of the referee's
    and the backup's rulings counts (PROFILE.md "One ruling counts"; the full
    rule is https://github.com/action-state-group/actionstate/issues/4452), so
    no ruling of such a deal reads as final: rows, disputes and remedies are
    computed as with no ruling, and a report states the ruling provisional."""
    return _given(agreement_body.get("backup_adjudicator", ABSENT)) is not None


def counts_as_final(ruling_body: Any, backup: bool) -> bool:
    """Whether a ruling is one to apply: marked final, on a deal with no backup
    adjudicator (:func:`backup_named`), and not stepped_in."""
    return bool(ruling_body["final"]) and not backup and not ruling_body.get("stepped_in")


def stepped_in_unnamed(ruling_body: Any, backup: bool) -> bool:
    """A ruling marked stepped_in on a deal that names no backup adjudicator.
    PROFILE.md refuses it, so it is read as no ruling."""
    return bool(ruling_body.get("stepped_in")) and not backup


def same_referee_members(a: Any, b: Any) -> bool:
    """Whether two records of one deal (an offer or an agreement) state the
    same backup and referee statements; an absent backup is a null one. A
    statement is about its adjudicator, so with one the adjudicator is the same."""
    if (_given(a.get("adjudicator_statement", ABSENT)) or _given(b.get("adjudicator_statement", ABSENT))) \
            and not _same_adjudicator(a.get("adjudicator", ABSENT), b.get("adjudicator", ABSENT)):
        return False
    return all(_given(a.get(k, ABSENT)) == _given(b.get(k, ABSENT)) for k in _REFEREE_MEMBERS)


def same_agreed_deal(a: Any, b: Any) -> bool:
    """Whether two agreements are the two sides' of one deal's terms: one
    offer, and the same referee members. A reader that compared another's offer
    digest with one it holds calls this; one that pairs an agreement with its
    offer, the proof sender and a copy's relied-on agreement call
    :func:`same_referee_members`."""
    return a["offer"]["digest"] == b["offer"]["digest"] and same_referee_members(a, b)


def _check_referees(body: Any) -> None:
    """Go ``checkReferees`` (actionstate#668)."""
    adj = _given(body.get("adjudicator", ABSENT))
    raw_backup = body.get("backup_adjudicator", ABSENT)
    backup = _given(raw_backup)
    st = _given(body.get("adjudicator_statement", ABSENT))
    backup_st = _given(body.get("backup_adjudicator_statement", ABSENT))
    if backup is not None and adj is None:
        why = "a backup adjudicator is named only beside an adjudicator"
    elif backup is not None and backup["key_id"] == adj["key_id"]:
        why = "the backup adjudicator's key differs from the adjudicator's"
    elif (backup is not None) != (backup_st is not None):
        why = "backup_adjudicator_statement is present exactly when a backup adjudicator is named"
    elif (raw_backup is not ABSENT or backup_st is not None) and st is None:
        why = "a record with referee members carries adjudicator_statement"
    elif st is not None and adj is None:
        why = "adjudicator_statement is about an adjudicator: none is named"
    else:
        return
    raise _err(STAGE_RECORD, why)


def _check_own_ties(body: Any) -> None:
    own = _given(body.get("own_ties", ABSENT))
    if (own is not None) != (_given(body.get("adjudicator_statement", ABSENT)) is not None):
        raise _err(STAGE_RECORD, "an agreement carries own_ties exactly when it carries adjudicator_statement")
    if own is not None and (own["backup_adjudicator"] is None) != (
            _given(body.get("backup_adjudicator_statement", ABSENT)) is None):
        raise _err(STAGE_RECORD, "own_ties.backup_adjudicator is null exactly when no backup adjudicator is named")


def _check_messages(m: Any) -> None:
    if m is not None and m["sent"] is None and m["seen"] is None:
        raise _err(STAGE_RECORD, "messages names at least one message")


def _check_body(r: Record) -> None:
    t, body = r.record_type, r.body
    if t == TYPE_PROPOSE:
        _check_witnesses(body["witnesses"])
        _check_forums(body["adjudicator"], body["forums"])
        _check_referees(body)
        if body["messages"] is not None and body["conversation"] == "":
            raise _err(STAGE_RECORD, "an offer that names messages carries their conversation")
        _check_messages(body["messages"])
        _check_sharing(body.get("sharing") or [], body["terms_rows"])
        _check_rows(body["terms_rows"])
    elif t == TYPE_ASK:
        _check_ask(body)
    elif t == TYPE_AGREE:
        _check_messages(body["messages"])
        _check_witnesses(body["witnesses"])
        if body["kind"] == KIND_AGREEMENT:
            _check_forums(body["adjudicator"], body["forums"])
            _check_referees(body)
            _check_own_ties(body)
            layer = body["counterparty_layer"] is True
            seen_null = r.block["seen"] is None
            key_null = body["counterparty_key"] is None
            if not layer and (not seen_null or not key_null):
                raise _err(STAGE_RECORD, "an agreement with a counterparty that runs no layer has seen null and "
                                         "counterparty_key null")
            if layer and key_null:
                raise _err(STAGE_RECORD, "an agreement with a counterparty that runs the layer names its record key "
                                         "in counterparty_key")
            if body["side"] == SIDE_ACCEPTOR and not seen_null:
                raise _err(STAGE_RECORD, "the acceptor's agreement comes first: its seen is null")
    elif t == dispute_copy.TYPE_DISCLOSURE_YES:
        why = dispute_copy.refusal(r.value["body"], r.block, len(jcs(r.value)), ABSENT)
        if why:
            raise _err(STAGE_RECORD, why)
    elif t == TYPE_EVIDENCE and outside_word.names_a_role(r.value["body"]):
        why = outside_word.refusal(r.value["body"], r.value[PROFILE], ABSENT)
        if why:
            raise _err(STAGE_RECORD, why)
    elif t == TYPE_INTENT:
        _check_v0_body(r, ("seller", "opened_with"), "body_intent")
    elif t == TYPE_CHECK:
        _check_v0_body(r, ("payment_ref", "nonce"), "body_check")
    elif t == TYPE_VERDICT:
        _check_v0_body(r, ("received_history", "rules_input", "nonce"), "body_verdict")
    elif t == TYPE_APPROVAL:
        _check_v0_body(r, ("nonce",), "body_approval")


def _check_v0_body(r: Record, own: tuple[str, ...], name: str) -> None:
    """Go ``checkV0Body``: the body without v1's own members, as Go writes
    the embedded v0 struct, against v0's closed ``$defs/<name>``."""
    v0 = {k: v for k, v in r.value["body"].items() if k not in own}
    leaves = _schema_errors(_v0_body_validator(name), v0)
    if leaves:
        raise _err(STAGE_SCHEMA, f"the {name.removeprefix('body_')} body is not v0's {name}: {leaves[0]}")


def _check_dates(r: Record) -> None:
    times = [r.block["at"]]
    if r.record_type == TYPE_PROPOSE:
        body = r.body
        times += [body["stated_at"], body["agree_by"]]
        for row in body["terms_rows"]["rows"] or ():
            times += [row["due"]["at"], row["window_end"]["at"]]
        for n in (body["terms_rows"]["named"] or {}).values():
            times.append(n["latest"])
    elif r.record_type == TYPE_RULING and r.body["remedy"] is not None:
        times.append(r.body["remedy"]["due"])
    elif r.record_type in (TYPE_STATEMENT, TYPE_DISPUTE):
        times.append(r.body.get("answer_by") or "")
    for s in times:
        if s != "" and not _utc_second(s):
            raise _err(STAGE_RECORD, f"{_go_quote(s)} is not a UTC time to the second that exists")


_TIME = re.compile(r"([0-9]{4})-([0-9]{2})-([0-9]{2})T([0-9]{2}):([0-9]{2}):([0-9]{2})Z\Z")
_DAYS = (31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31)


def utc_second(s: str) -> tuple[int, ...] | None:
    """An RFC 3339 UTC time to the second that exists, as a tuple that
    orders as the instants do, or ``None``: what Go's
    ``time.Parse(time.RFC3339, s)`` reads and prints back in UTC as ``s``
    (year 0 included, which Go's proleptic calendar holds)."""
    m = _TIME.match(s)
    if not m:
        return None
    y, mo, d, h, mi, sec = (int(g) for g in m.groups())
    leap = y % 4 == 0 and (y % 100 != 0 or y % 400 == 0)
    if not 1 <= mo <= 12 or h > 23 or mi > 59 or sec > 59:
        return None
    if not 1 <= d <= _DAYS[mo - 1] + (1 if mo == 2 and leap else 0):
        return None
    return (y, mo, d, h, mi, sec)


def _utc_second(s: str) -> bool:
    """A record's time: :func:`utc_second`, of year 1 or later (rowstatus
    reads no year before 1)."""
    t = utc_second(s)
    return t is not None and t[0] >= 1


def _check_forums(adjudicator: Any, forums: Any) -> None:
    none = adjudicator is None
    if none and forums:
        raise _err(STAGE_RECORD, "an offer or agreement with no adjudicator names no forum")
    if not none and not forums:
        raise _err(STAGE_RECORD, "an offer or agreement with an adjudicator names the forums both sides accept")


def _check_witnesses(ws: Any) -> None:
    seen: set[str] = set()
    for w in ws or ():
        if w["key_id"] in seen:
            raise _err(STAGE_RECORD, f"witness {w['key_id']} is named twice")
        seen.add(w["key_id"])


def _witness_keys(ws: Any) -> list[str]:
    return sorted(w["key_id"] for w in ws or ())


def _check_rows(tr: dict) -> None:
    seen: set[str] = set()
    named = tr["named"] or {}
    for row in tr["rows"] or ():
        if row["id"] in seen:
            raise _err(STAGE_RECORD, f"row {row['id']} is given twice")
        seen.add(row["id"])
        for d in (row["due"], row["window_end"]):
            if d["after"] != "" and d["after"] not in named:
                raise _err(STAGE_RECORD, f"row {row['id']} hangs on {d['after']}, which is not named")


# -- the sharing term (actionstate#3416), as Go's sharing.go -------------------------


def _check_sharing(entries: list, tr: dict) -> None:
    rows = {r["id"] for r in tr["rows"] or () if r["kind"] == ROW_KIND_SHARING}
    named = tr["named"] or {}
    for e in entries:
        row, who, after = e["row"], e["who"], e["until"].get("after") or ""
        if row not in rows:
            raise _err(STAGE_RECORD, f"a sharing entry names a row of kind sharing that has no other entry: {row}")
        rows.discard(row)
        if bool(who.get("role")) == bool(who.get("key_id")):
            raise _err(STAGE_RECORD, "a sharing entry names a role or a key, one of them")
        if after and after not in named:
            raise _err(STAGE_RECORD, f"a sharing entry hangs on {after}, which is not named")
    if rows:
        raise _err(STAGE_RECORD, "every row of kind sharing has its entry")


def _check_ask(body: dict) -> None:
    asker, signature = body.get("asker"), body.get("signature") or ""
    received = bool(body.get("term") or asker or signature)
    if received != (body["to"] == ASK_TO_HOLDER) or (received and not asker):
        raise _err(STAGE_RECORD, "an ask the holder received, and only it, carries to holder with its asker")
    if asker and not asker.get("role") and not asker.get("key_id"):
        raise _err(STAGE_RECORD, "an asker names a role or a key")
    if signature and not asker.get("key_id"):
        raise _err(STAGE_RECORD, "a signature goes with the asker's key")


def ask_signing_bytes(request_digest: str) -> bytes:
    """What an asker's key signs: the domain, a zero byte and the request
    digest in lowercase hex."""
    return ASK_SIGNATURE_DOMAIN + b"\x00" + request_digest.encode()


def _signed_by(key: str, signature: str, digest: str) -> bool:
    try:
        public, sig = bytes.fromhex(key), bytes.fromhex(signature)
    except ValueError:
        return False
    return cosekey.verify(cosekey.Key(kty=cosekey.KTY_OKP, alg=0, crv=6, pub=public), cosekey.ALG_EDDSA,
                          ask_signing_bytes(digest), sig)


def _until(date: dict, named: dict, happened: dict, at: str) -> bool:
    end = date.get("at") or ""
    try:
        if date.get("after"):
            latest = (named.get(date["after"]) or {}).get("latest", "")
            start = happened.get(date["after"])
            if start is None or start > latest:
                start = latest
            limit = gotime.parse(start)[0] + (date.get("seconds") or 0)
        else:
            limit = gotime.parse(end)[0]
        return gotime.parse(at)[0] <= limit
    except ValueError:
        return False


def match_ask(*, deal_id: str, offer: dict, counterparty: str, adjudicator: str, holder: str,
              ask: dict, at: str,
              request: bytes, named: dict) -> dict:
    """What an ask is inside (Go ``MatchAsk``): ``result`` is inside, unchecked
    or outside; only ``rows`` can be stated not met on the ask, and the
    holder's agent does not answer on ``unchecked_rows`` without its person."""

    def outside(reason: str) -> dict:
        return {"result": ASK_OUTSIDE, "rows": [], "unchecked_rows": [], "reason": reason}

    digest = hashlib.sha256(request).hexdigest()
    try:
        _check_text(request)
        req = loads_bounded(request.decode("utf-8"))
    except (StageError, ValueError):
        return outside("request_mismatch")
    if digest != ask["request"]["digest"] or not isinstance(req, dict):
        return outside("request_mismatch")
    subject = req.get("subject")
    if not deal_id or not isinstance(subject, dict) or subject.get("correlation") != deal_id:
        return outside("no_such_subject")
    derivation = req.get("derivation")
    what = SHARE_DERIVATIONS.get(derivation) if isinstance(derivation, str) else None
    if what is None:
        return outside("derivation_unsupported")
    asker = ask.get("asker") or {}
    role, asked_key = asker.get("role") or "", asker.get("key_id") or ""
    signed = _signed_by(asked_key, ask.get("signature") or "", digest)
    rows: list[str] = []
    unchecked_rows: list[str] = []
    unauthenticated = expired = False
    for e in offer.get("sharing") or ():
        held = any(r["id"] == e["row"] and r["owed_by"] == holder for r in offer["terms_rows"].get("rows") or ())
        if not held or what not in e["what"]:
            continue
        who = e["who"]
        key, unchecked = who.get("key_id") or "", False
        if not key:
            if role != who.get("role"):
                continue
            # The signature does not cover the role: a key counts for a role
            # only when the agreement gives that role that key.
            if who["role"] == ASKER_ADJUDICATOR:
                if asked_key and asked_key != adjudicator:
                    unauthenticated = True
                    continue
                if not adjudicator:
                    continue
            elif who["role"] in (ASKER_COUNTERPARTY, "seller" if holder == "buyer" else "buyer"):
                key, unchecked = counterparty, not counterparty
            elif who["role"] == holder:
                # No asker holds the holder's own role.
                if asked_key:
                    unauthenticated = True
                    continue
                unchecked = True
            else:
                unchecked = True
        elif asked_key != key:
            continue
        if key and (asked_key != key or not signed):
            unauthenticated = True
            continue
        if not _until(e["until"], offer["terms_rows"].get("named") or {}, named, at):
            expired = True
            continue
        (unchecked_rows if unchecked else rows).append(e["row"])
    out = {"result": ASK_OUTSIDE, "rows": rows, "unchecked_rows": unchecked_rows, "reason": ""}
    if rows:
        out["result"] = ASK_INSIDE
    elif unchecked_rows:
        out["result"] = ASK_UNCHECKED
    elif unauthenticated:
        out["reason"] = "request_unauthenticated"
    elif expired:
        out["reason"] = "expired"
    else:
        out["reason"] = "not_covered"
    return out


def distinct_asks(asks: list, at: list) -> list[int]:
    """The record that stands for each ask, in order (Go ``DistinctAsks``):
    asks of the same asker (its key and role) with the same request digest are
    one ask; a record whose signature checks stands before one whose signature
    does not, then the earliest by its time (``at[i]`` is ``asks[i]``'s)."""
    best: dict = {}
    for i, a in enumerate(asks):
        p = a.get("asker") or {}
        k = (p.get("key_id") or "", p.get("role") or "", a["request"]["digest"])
        signed = _signed_by(k[0], a.get("signature") or "", k[2])
        rank = (not signed, gotime.parse(at[i])[0])
        if k not in best or rank < best[k][0]:
            best[k] = (rank, i)
    return sorted(i for _, i in best.values())


# -- the seal context ------------------------------------------------------------------


@dataclass(frozen=True)
class SealContext:
    """What the holder knows when it seals a journal record that the record
    alone does not show (§3.1): whether the offer of its deal exists, and
    whether an ask or answer is of an admission decision."""

    offer_exists: bool = False
    admission: bool = False


def check_sealed(record: Any, ctx: SealContext) -> None:
    """:func:`check`, and then §3.1's deal_id rule for the journal records
    whose presence depends on when they are sealed: a journey record carries
    deal_id exactly when its offer exists, and an ask or answer in the
    journal exactly when it is not of an admission (Go ``CheckSealed``)."""
    check(record)
    r = _record_of(_read_text(_raw(record)))
    if placement_of(r) != PLACEMENT_JOURNAL:
        return
    t, has = r.record_type, r.block["deal_id"] != ""
    if t in _JOURNEY_TYPES:
        want, when = ctx.offer_exists, "when its offer exists"
    elif t in _ASK_TYPES:
        want, when = not ctx.admission, "between the two parties of a deal"
    else:
        return
    if has != want:
        raise _err(STAGE_RECORD, f"a {t} record sealed here carries deal_id only {when}")


# -- one record read against another ---------------------------------------------------


def check_dispute(dispute: Any, agreement: Any) -> None:
    """Reads a dispute of kind dispute against the agreement of its deal
    book (Go ``CheckDispute``): it goes to the adjudicator the agreement
    names, in one of the forums the agreement accepts, and its agreement_ref
    cites this agreement."""
    d, a = decode(dispute), decode(agreement)
    if d.record_type != TYPE_DISPUTE or d.body["kind"] != KIND_DISPUTE:
        raise _err(STAGE_AGREEMENT, "not a dispute of kind dispute")
    if a.record_type != TYPE_AGREE or a.body["kind"] != KIND_AGREEMENT:
        raise _err(STAGE_AGREEMENT, "not an agreement")
    if d.block["deal_id"] != a.block["deal_id"]:
        raise _err(STAGE_AGREEMENT, "the dispute is of another deal")
    ref = d.block["agreement_ref"]
    if ref is None or ref["digest"] != digest(a):
        raise _err(STAGE_AGREEMENT, "the dispute is bound to another agreement (agreement_ref)")
    adj = a.body["adjudicator"]
    if adj is None or adj is ABSENT:
        raise _err(STAGE_AGREEMENT, "the agreement names no adjudicator: no dispute is possible")
    if d.body["adjudicator"] != adj["key_id"]:
        raise _err(STAGE_AGREEMENT, "the dispute goes to another adjudicator than the agreement names")
    if d.body["forum"] not in (a.body["forums"] or ()):
        raise _err(STAGE_AGREEMENT, f"the dispute's forum {d.body['forum']} is not one the agreement accepts")


def check_ruling(ruling: Any, agreement: Any) -> None:
    """Reads a ruling against the agreement of the deal: it rules in one of
    the forums the agreement accepts (Go ``CheckRuling``)."""
    r, a = decode(ruling), decode(agreement)
    if r.record_type != TYPE_RULING:
        raise _err(STAGE_AGREEMENT, "not a ruling")
    if a.record_type != TYPE_AGREE or a.body["kind"] != KIND_AGREEMENT:
        raise _err(STAGE_AGREEMENT, "not an agreement")
    if r.block["deal_id"] != a.block["deal_id"]:
        raise _err(STAGE_AGREEMENT, "the ruling is of another deal")
    if r.body["forum"] not in (a.body["forums"] or ()):
        raise _err(STAGE_AGREEMENT, f"the ruling's forum {r.body['forum']} is not one the agreement accepts")
    if stepped_in_unnamed(r.body, backup_named(a.body)):
        raise _err(STAGE_AGREEMENT, "the ruling is marked stepped_in, and the agreement names no backup adjudicator")


def check_agreement(agreement: Any, offer: Any, held_acceptor_agreement: str) -> None:
    """Reads an agreement against the offer it cites (§3.3, §3.4; Go
    ``CheckAgreement``), after :func:`check` on both: the offer is a propose
    of the same deal whose record digest the agreement cites; the rows
    digest, the witnesses, the adjudicator and the forums are the offer's;
    the role is the offerer's on the offerer's side and the other on the
    acceptor's. ``held_acceptor_agreement`` is the record id of the
    acceptor's agreement the holder holds, which an offerer's agreement with
    a counterparty that runs the layer names in seen."""
    ag_r, of_r = decode(agreement), decode(offer)
    for r in (ag_r, of_r):
        check(r)
    ag = ag_r.body
    if ag_r.record_type != TYPE_AGREE or ag["kind"] != KIND_AGREEMENT:
        raise _err(STAGE_AGREEMENT, "not an agreement")
    if of_r.record_type != TYPE_PROPOSE:
        raise _err(STAGE_AGREEMENT, f"the agreement cites a {of_r.record_type}, not an offer")
    of = of_r.body
    if ag["offer"] != ref_to(digest(of_r)):
        raise _err(STAGE_AGREEMENT, "the agreement does not cite this offer's record digest")
    if ag_r.block["deal_id"] != of_r.block["deal_id"]:
        raise _err(STAGE_AGREEMENT, "the agreement's deal_id is not the offer's")
    rows = rows_digest(gotypes.write(of["terms_rows"], gotypes.terms_rows_type()))
    if ag["rows_digest"] != rows:
        raise _err(STAGE_AGREEMENT, "rows_digest is not the offer's rows digest")
    if _witness_keys(ag["witnesses"]) != _witness_keys(of["witnesses"]):
        raise _err(STAGE_AGREEMENT, "the agreement's witnesses are not the offer's")
    if not _same_adjudicator(ag["adjudicator"], of["adjudicator"]):
        raise _err(STAGE_AGREEMENT, "the agreement's adjudicator is not the offer's")
    if not same_referee_members(ag, of):
        raise _err(STAGE_AGREEMENT, "the agreement's backup adjudicator and referee statements are not the offer's")
    if sorted(ag["forums"] or ()) != sorted(of["forums"] or ()):
        raise _err(STAGE_AGREEMENT, "the agreement's forums are not the offer's")
    if ag["side"] == SIDE_OFFERER:
        if ag["role"] != of["role"]:
            raise _err(STAGE_AGREEMENT, "the offerer's role is the offer's")
        layer = ag["counterparty_layer"] is True
        seen = ag_r.block["seen"]
        if layer and (seen is None or seen is ABSENT or seen != held_acceptor_agreement):
            raise _err(STAGE_AGREEMENT, "the offerer's agreement names the acceptor's agreement it holds in seen")
    elif ag["side"] == SIDE_ACCEPTOR:
        if ag["role"] == of["role"]:
            raise _err(STAGE_AGREEMENT, "the acceptor's role is the other side of the offer's")


def _same_adjudicator(a: Any, b: Any) -> bool:
    if a is ABSENT or b is ABSENT:
        return (a is ABSENT) == (b is ABSENT)
    if a is None or b is None:
        return a is None and b is None
    return a == b
