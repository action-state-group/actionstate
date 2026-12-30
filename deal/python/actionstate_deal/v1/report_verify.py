# SPDX-License-Identifier: Apache-2.0
"""A sealed v1 report read against its deal's first record, as Go's
``VerifyReport`` (``dealprofile/xdealv1/report_verify.go``; design note §9,
"Verifying a report"), held to Go by ``testdata/deal-v1/report-verify`` and
the x-deal-v1 differential (``test/interop/deal-v1``).

Go reads the payload strictly into its ``Report`` type and refuses text
that type would not write back. :func:`_exact` is that test, against the
type as ``TestTypesTable`` writes it (``gotypes.table()["report"]``):

- every member is named exactly as its field;
- a member its field leaves out when empty (``omitempty``) or zero
  (``omitzero``) is absent rather than empty or zero, and every other
  member is present;
- a null stands only where Go keeps one: a pointer, a list, a map or a raw
  member;
- each value is of its field's kind, an integer in its range.

Go reads a member in another case and then refuses the text when it writes
it back under the field's name; it is refused here at once, with the same
outcome.
"""
from __future__ import annotations

import hashlib
import json
import re
from dataclasses import dataclass
from typing import Any

from agent_action_capsule.canonical import jcs

from ..check import StageError
from ..names import AUDIENCE_AUDIT, AUDIENCE_DISPUTE, REPORT_ACTION_ID, REPORT_TYPE
from . import gotypes, rawjson
from .book_links import NOT_COUNTED_AFTER, NOT_COUNTED_AGREEMENT, NOT_COUNTED_PREV
from .check import _read_text, backup_named, utc_second
from .names import KIND_AGREEMENT, PROFILE, ROLE_BUYER, ROLE_SELLER, TYPE_AGREE
from .sent import _agent_input_digest, _err, _pair_members, _verify_capsule, pair, verify_book

__all__ = ["STAGE_REPORT", "ReportRead", "report_pair", "verify_report"]

#: A sealed report read against its deal's first record (Go ``StageReport``).
STAGE_REPORT = "report"

_RANGE = {"int64": (-(1 << 63), (1 << 63) - 1), "uint64": (0, (1 << 64) - 1)}
_PAIR = "report pair {record, agent_input}"

_DIGEST = re.compile(r"[0-9a-f]{64}")


def report_pair(capsule: bytes, envelope: bytes, payload: bytes) -> bytes:
    """A sealed report as it travels (Go ``ReportPair``): the form of a sent
    pair, the payload as its agent_input."""
    return pair(capsule, envelope, payload)


@dataclass(frozen=True)
class ReportRead:
    """A verified report (Go ``ReportRead``): the report payload as a JSON
    value, its Capsule id and the key that signed it. ``agreement_unchecked``
    are the ids of the records a bundle carries whose book's agreement it does
    not carry: their agreement_ref was not checked."""

    report: dict
    capsule_id: str
    key_id: str
    agreement_unchecked: tuple = ()


def verify_report(report: bytes, first: bytes) -> ReportRead:
    """Checks a sealed v1 report against its deal's first record (Go
    ``VerifyReport``): ``first`` is the book pair of the record at seq 1 of
    the holder's deal book. Raises :class:`StageError` where Go refuses."""
    report = bytes(report)
    p = _pair_members(report, STAGE_REPORT, ("record", "agent_input"), _PAIR)
    capsule, capsule_id, key_id = _verify_capsule(STAGE_REPORT, p["record"], p["public_key"])
    c = json.loads(capsule)
    action_id, action_type = c.get("action_id"), c.get("action_type")
    if action_id != REPORT_ACTION_ID or action_type != "fyi":
        raise _err(STAGE_REPORT, f"not a report Capsule: action_id {action_id!r}, action_type {action_type!r}")
    try:
        doc = _read_text(rawjson._b(p["agent_input"]))
        payload = jcs(doc)
    except StageError as exc:
        raise _err(STAGE_REPORT, f"the payload: {exc.detail}") from None
    except Exception as exc:  # noqa: BLE001 - JCS refuses it
        raise _err(STAGE_REPORT, f"the payload: {exc}") from None
    if _agent_input_digest(capsule) != hashlib.sha256(payload).hexdigest():
        raise _err(STAGE_REPORT, "the payload is not the one the Capsule commits (agent_input_digest)")
    try:
        _exact(doc, gotypes.table()["report"], "")
        _nulls(doc)
    except _NotAReport as exc:
        raise _err(STAGE_REPORT, f"the payload does not read as a report: {exc}") from None
    if doc["type"] != REPORT_TYPE or doc["profile"] != PROFILE:
        raise _err(STAGE_REPORT, f"not a deal_report of {PROFILE}")
    # Whether the deal names a backup adjudicator is read from its agreement,
    # verified below; a first record that does not verify is refused there.
    try:
        ag = verify_book(first).record
        backup = ag.record_type == TYPE_AGREE and backup_named(ag.body)
    except StageError:
        backup = False
    _check_rulings(doc, backup)
    if ("readiness" in doc) != (doc["audience"] == AUDIENCE_DISPUTE):
        raise _err(STAGE_REPORT, "a dispute report, and only it, has a readiness member")
    if doc["audience"] == AUDIENCE_AUDIT:
        _audit_withholds(doc)
    _check_conflict(doc)
    b = verify_book(first)
    r = b.record
    if r.record_type != TYPE_AGREE or r.body["kind"] != KIND_AGREEMENT or b.seq != 1:
        raise _err(STAGE_REPORT, "the first record is not the agreement at seq 1 of a deal book")
    if r.block["deal_id"] != doc["deal_id"] or b.log_id != doc["rests_on"]["own"]["log_id"]:
        raise _err(STAGE_REPORT, "the first record is not of the book the report rests on")
    if key_id != b.key_id:
        raise _err(STAGE_REPORT, "the report is signed by another key than its deal's first record")
    return ReportRead(doc, capsule_id, key_id)


_RECORD_ID = re.compile(r"^[0-9a-f]{64}$")


def _check_conflict(doc: dict) -> None:
    """Refuses a conflict member that contradicts the report (Go
    ``conflictCheck``): a basis other than the two named, an agreement named
    when nothing counts or left out when something does, an empty or unordered
    others list, an other agreement in the counted log, a record id that is
    not one, or one repeated."""
    cp = doc["rests_on"].get("counterparty")
    c = cp.get("conflict") if cp else None
    if c is None:
        return

    def bad(m: str) -> None:
        raise _err(STAGE_REPORT, m)

    if c["basis"] not in ("first_received", "named"):
        bad(f"conflict.basis is {c['basis']!r}, not 'first_received' or 'named'")
    agreement = c.get("agreement", "")
    if (cp["counted"] > 0) != (agreement != ""):
        bad("conflict.agreement is named exactly when the counterparty book counts a record")
    if agreement and not _RECORD_ID.fullmatch(agreement):
        bad(f"conflict.agreement {agreement!r} is not a record id")
    others = c["others"] or []
    if not others:
        bad("conflict.others is empty")
    seen = {agreement} if agreement else set()
    for i, o in enumerate(others):
        if not o["log_id"] or o["log_id"] == cp["log_id"]:
            bad(f"conflict.others[{i}].log_id {o['log_id']!r} is empty or the counted log")
        if i > 0 and o["log_id"] <= others[i - 1]["log_id"]:
            bad("conflict.others is not in rising log id order")
        if not _RECORD_ID.fullmatch(o["record_id"]):
            bad(f"conflict.others[{i}].record_id {o['record_id']!r} is not a record id")
        if o["record_id"] in seen:
            bad(f"conflict.others[{i}].record_id repeats another agreement")
        seen.add(o["record_id"])


def _check_rulings(doc: dict, backup: bool = False) -> None:
    """Each ruled row's ruling: against buyer, seller or null, and an optional
    independence that is only "shared_operator" (the producer's finding,
    evidencebook#1186; this port does not compute it), and an optional
    challenge_by that is RFC 3339 UTC to the second with Z (evidencebook#2006;
    the port does not write it), and an optional finality, the producer's
    finding as of as_of that a reader cannot recompute (evidencebook#2593): it
    is refused only where impossible. With a ``backup`` adjudicator named no
    ruling counts (``backup_named``): no row is ruled, and a ruling marked
    final shows on a row that is not, stated provisional."""
    for row in doc["rows"]:
        ruling = row["ruling"] or {}
        # With a backup named no ruling counts, so no row is ruled, with a
        # ruling line or without one.
        if backup and row.get("status") == "ruled":
            raise _err(STAGE_REPORT, f"row {row['id']!r}: a ruled row with a backup adjudicator named: this version cannot tell which ruling counts")
        if row["ruling"] is not None:
            # A final ruling only on a ruled row; a provisional one (final
            # false) only on a row that is not, always with its record digest
            # (evidencebook#2550), which a final ruling from before may lack.
            final, status, digest = ruling.get("final"), row.get("status"), ruling.get("digest")
            ruled = status == "ruled"
            if backup and final is True and ruling.get("finality") != "provisional":
                raise _err(STAGE_REPORT, f"row {row['id']!r}: ruling.finality is {ruling.get('finality')!r} with a backup adjudicator named, not 'provisional': this version cannot tell which ruling counts")
            if final is True and not ruled and not backup:
                raise _err(STAGE_REPORT, f"row {row['id']!r}: a final ruling on a row whose status is {status!r}, not 'ruled'")
            if final is False and ruled:
                raise _err(STAGE_REPORT, f"row {row['id']!r}: a ruled row's ruling is not final")
            if final is False and digest is None:
                raise _err(STAGE_REPORT, f"row {row['id']!r}: a provisional ruling has no digest")
            if digest is not None and not (isinstance(digest, str) and _DIGEST.fullmatch(digest)):
                raise _err(STAGE_REPORT, f"row {row['id']!r}: ruling.digest {digest!r} is not 64 lowercase hex")
        against = ruling.get("against")
        if against is not None and against not in (ROLE_BUYER, ROLE_SELLER):
            raise _err(STAGE_REPORT, f"row {row['id']!r}: a ruling is against buyer, seller or null, not {against!r}")
        independence = ruling.get("independence")
        if independence is not None and independence != "shared_operator":
            raise _err(STAGE_REPORT, f"row {row['id']!r}: ruling.independence is {independence!r}, not 'shared_operator' or absent")
        challenge_by = ruling.get("challenge_by")
        if challenge_by is not None and not (isinstance(challenge_by, str) and utc_second(challenge_by)):
            raise _err(STAGE_REPORT, f"row {row['id']!r}: ruling.challenge_by {challenge_by!r} must be a UTC time to the second ending in Z, like 2026-12-17T09:38:10Z")
        if "finality" in ruling:
            finality = ruling["finality"]
            if finality not in ("final", "provisional") or not isinstance(finality, str):
                raise _err(STAGE_REPORT, f"row {row['id']!r}: ruling.finality is {finality!r}, not 'final', 'provisional' or absent")
            if finality == "final":
                if ruling.get("final") is not True:
                    raise _err(STAGE_REPORT, f"row {row['id']!r}: ruling.finality is 'final' on a ruling that is not final")
                if challenge_by is not None and not (utc_second(doc["as_of"]) and utc_second(challenge_by) and doc["as_of"] > challenge_by):
                    raise _err(STAGE_REPORT, f"row {row['id']!r}: ruling.finality is 'final' at as_of {doc['as_of']}, not after challenge_by {challenge_by}")


class _NotAReport(ValueError):
    pass


def _int(t: Any) -> bool:
    return isinstance(t, str) and t in _RANGE


def _fields(t: dict) -> list[dict]:
    return gotypes.table()["structs"][t["struct"]]


def _empty(v: Any, t: Any) -> bool:
    """Go's omitempty: false, 0, "", and a nil or empty pointer, list or map."""
    if v is None:
        return True
    if t in ("string", "bool") or _int(t):
        return not v
    if isinstance(t, dict) and ("slice" in t or "map" in t):
        return len(v) == 0
    return False


def _zero(v: Any, t: Any) -> bool:
    """Go's omitzero: the type's zero value (a nil list, not an empty one)."""
    if v is None:
        return True
    if t in ("string", "bool") or _int(t):
        return not v
    if isinstance(t, dict) and "struct" in t:
        return isinstance(v, dict) and all(f["name"] in v and _zero(v[f["name"]], f["type"]) for f in _fields(t))
    return False


def _exact(v: Any, t: Any, at: str) -> None:
    """Refuses ``v`` unless Go reads it as type ``t`` and writes it back as
    it is."""
    where = at or "the payload"
    if t == "raw":
        return
    if isinstance(t, dict) and ("ptr" in t or "slice" in t or "map" in t) and v is None:
        return
    if t == "string":
        if not isinstance(v, str):
            raise _NotAReport(f"{where} is not a string")
        return
    if t == "bool":
        if not isinstance(v, bool):
            raise _NotAReport(f"{where} is not a bool")
        return
    if _int(t):
        lo, hi = _RANGE[t]
        if isinstance(v, bool) or not isinstance(v, int) or not lo <= v <= hi:
            raise _NotAReport(f"{where} is not a Go {t}")
        return
    if "ptr" in t:
        _exact(v, t["ptr"], at)
        return
    if "slice" in t:
        if not isinstance(v, list):
            raise _NotAReport(f"{where} is not a list")
        for i, e in enumerate(v):
            _exact(e, t["slice"], f"{at}[{i}]")
        return
    if "map" in t:
        if not isinstance(v, dict):
            raise _NotAReport(f"{where} is not an object")
        for k, e in v.items():
            _exact(e, t["map"], f"{at}.{k}")
        return
    # A struct: a null leaves it zero, which writes back as a whole object.
    if not isinstance(v, dict):
        raise _NotAReport(f"{where} is not an object")
    fields = {f["name"]: f for f in _fields(t)}
    for k in v:
        if k not in fields:
            raise _NotAReport(f"json: unknown field {json.dumps(k)}")
    for name, f in fields.items():
        path = f"{at}.{name}" if at else name
        if name not in v:
            if not (f.get("omitempty") or f.get("omitzero")):
                raise _NotAReport(f"{path} is missing")
            continue
        # Its kind first: the empty and zero tests read a value of it.
        _exact(v[name], f["type"], path)
        if f.get("omitempty") and _empty(v[name], f["type"]) or f.get("omitzero") and _zero(v[name], f["type"]):
            raise _NotAReport(f"{path} is given empty, which the report leaves out")


def _nulls(doc: dict) -> None:
    """Go's ``reportNulls``: what the round trip keeps but ``BuildReport``
    never writes."""
    if doc["rows"] is None:
        raise _NotAReport("rows is null")
    if doc["report"] is None:
        raise _NotAReport("report is null")
    if doc.get("rulings_unnamed", 0) < 0:
        raise _NotAReport("rulings_unnamed is negative")
    if doc.get("challenge_decisions_unnamed", 0) < 0:
        raise _NotAReport("challenge_decisions_unnamed is negative")
    last = ""
    for i, n in enumerate(doc.get("not_counted") or []):
        rid = n["record_id"]
        if not _RECORD_ID.fullmatch(rid) or i > 0 and rid <= last:
            raise _NotAReport("not_counted is not record ids in rising order")
        if n["why"] not in (NOT_COUNTED_PREV, NOT_COUNTED_AGREEMENT, NOT_COUNTED_AFTER):
            raise _NotAReport(f"not_counted[{i}].why is not one of the reasons")
        last = rid
    listed = {n["record_id"] for n in doc.get("not_counted") or []}
    for row in doc["rows"]:
        if row["relied_on"] is None:
            raise _NotAReport(f"row {row['id']!r}: relied_on is null")
        if row["late"]["statements"] is None or row["late"]["disputes"] is None:
            raise _NotAReport(f"row {row['id']!r}: a late list is null")
        if not isinstance(row["owed"], dict):
            raise _NotAReport(f"row {row['id']!r}: owed is not an object")
        for src in row["relied_on"]:
            if src["record"] in listed:
                raise _NotAReport(f"row {row['id']!r}: relied_on {src['record']!r} is in not_counted")
            if src["witnessed"] != (src["time"] is not None):
                raise _NotAReport(
                    f"row {row['id']!r}: relied_on {src['record']!r} is witnessed exactly when it has a time")


def _audit_withholds(r: dict) -> None:
    """Refuses an audit copy's report that carries witness evidence
    (evidencebook#1058, u219): a witness, a relied_on record's witnessed
    time, or a referee (Go ``auditWithholds``)."""
    if r.get("referee", ""):
        raise _err(STAGE_REPORT, "an audit copy names no referee")
    if r["rests_on"].get("witnesses"):
        raise _err(STAGE_REPORT, "an audit copy names no witnesses")
    for row in r["rows"]:
        for src in row["relied_on"]:
            if src.get("time") is not None or src.get("witnessed"):
                raise _err(STAGE_REPORT, f"an audit copy gives no witnessed time: row {row['id']!r}, "
                           f"relied_on {src['record']}")

