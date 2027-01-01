# SPDX-License-Identifier: Apache-2.0
"""A copy of the v1 report (design §9), as Go's ``dealprofile/xdealv1``
``report.go`` builds it from books: start and each row as the start rule and
rowstatus give them, settled, and the members the copy's audience may have.

Reading the books from a shelf (Go ``StatusProvider.Report``) is the
shelf's part. Books and the report are JSON values in the shape Go writes
(the vectors under ``testdata/deal-v1/report``). A refusal raises
:class:`.status.StatusError`.
"""
from __future__ import annotations

import re
from typing import Any

from agent_action_capsule.canonical import jcs

from .. import row_status, standard_history_card
from ..names import AUDIENCE_ADJUDICATOR, AUDIENCE_AUDIT, AUDIENCE_COUNTERPARTY, AUDIENCE_KEEP, REPORT_TYPE
from ..report import normalize_referee
from .check import backup_named, digest, utc_second
from . import golenient
from .gotypes import NIL_RAW
from .names import LEG_PAYER, PROFILE, ROLE_BUYER, ROLE_SELLER, TYPE_CHALLENGE_DECISION, TYPE_SETTLE, VALUE_NOT_MET
from .sent import unchecked_rows
from .start import STATE_STARTED, FirstAct, StartInput, start
from .status import (
    StatusError, _books_of, _decode, TimedRecord, _Books, _compute, _first_remedy, _other, _row_inputs, _Sources, build_status,
    resolve_time,
)

__all__ = [
    "ROWS_LISTED", "ROWS_NOT_STARTED", "ROWS_WITHHELD", "PROOF_HELD", "PROOF_NOT_YET", "PROOF_NO_LAYER",
    "REMEDY_NOT_COUNTED", "CHECK_PASSED", "CHECK_FAILED", "CHECK_NOT_RUN", "CHECK_NOT_RECOMPUTED", "NOT_SET",
    "SIDE_ADJUDICATOR", "build_report", "build_report_rows", "report_payload", "settled",
]

ROWS_LISTED = "listed"
ROWS_NOT_STARTED = "not_started"
ROWS_WITHHELD = "withheld"

PROOF_HELD = "held"
PROOF_NOT_YET = "not_yet"
PROOF_NO_LAYER = "no_layer"

REMEDY_NOT_COUNTED = "not_counted"

CHECK_PASSED = "passed"
CHECK_FAILED = "failed"
CHECK_NOT_RUN = "not_run"
CHECK_NOT_RECOMPUTED = "not_recomputed"

NOT_SET = "not_set"

#: A case book record's side in relied_on.
SIDE_ADJUDICATOR = "adjudicator"

_NONCE = re.compile(r"[0-9a-f]{64}\Z")


def _bad(detail: str) -> StatusError:
    return StatusError("xdealv1: report: " + detail)


#: The copy, as the report API takes it: its text is Go's map[string]any.
_COPY_CUSTOM: golenient.Custom = {}


def _copy_struct() -> dict:
    return {"audience": "string", "nonce": "string", "referee": "string", "as_of": "string",
            "text": {"map": "raw"}}


def _read_copy(v: Any) -> dict:
    """The copy read as Go reads a struct of these members."""
    if v is None:
        v = {}
    if not isinstance(v, dict):
        raise StatusError("xdealv1: report: a copy is an object")
    fields = _copy_struct()
    out = {name: golenient.zero(t) for name, t in fields.items()}
    try:
        for k, e in v.items():
            name = k if k in fields else next((f for f in fields if golenient.fold(f) == golenient.fold(k)), None)
            if name is not None:
                out[name] = golenient.read(e, fields[name], _COPY_CUSTOM, out[name])
    except golenient.GoDecodeError as exc:
        raise StatusError(str(exc)) from None
    return out


def build_report(books: dict, copy: dict) -> dict:
    """One copy of the v1 report from ``books`` at ``copy["as_of"]`` (design
    §9; Go ``BuildReport``). ``books`` holds ``Books`` (status books),
    ``Stamps``, ``Own``, ``Counterpart``, ``Checkpoint`` and ``Fact``;
    ``copy`` holds ``audience``, ``nonce``, ``referee``, ``as_of`` and,
    optionally, ``text``. It refuses what :func:`.status.build_status`
    refuses, an unknown audience, a nonce that is not 64 lowercase hex, a
    referee on a copy that is not an adjudicator's or none on one that is,
    an as_of that is not RFC 3339 UTC to the second, and books holding a
    record timed after as_of."""
    return build_report_rows(books, copy)[0]


def build_report_rows(books: dict, copy: dict) -> tuple[dict, list[dict]]:
    """``build_report`` with every row it computed, listed in the copy or
    not: the records they rely on are the ones the x-deal-v1 bundle extension
    carries for every copy (Go ``buildReport``)."""
    rbooks = _decode(books, "report_books")
    c = _read_copy(copy)
    audience, nonce, as_of = c["audience"], c["nonce"], c["as_of"]
    if audience not in (AUDIENCE_KEEP, AUDIENCE_COUNTERPARTY, AUDIENCE_ADJUDICATOR, AUDIENCE_AUDIT):
        raise _bad(f"audience {_q(audience)} is not a copy audience")
    if not _NONCE.match(nonce):
        raise _bad("the nonce must be 64 lowercase hex")
    referee = normalize_referee(c["referee"])
    if audience == AUDIENCE_ADJUDICATOR and referee == "":
        raise _bad("an adjudicator's copy names the referee it is handed to")
    if audience != AUDIENCE_ADJUDICATOR and referee != "":
        raise _bad("only an adjudicator's copy names a referee")
    if utc_second(as_of) is None:
        raise _bad(f"as_of {_q(as_of)} is not RFC 3339 UTC to the second")
    sb = _books_of(rbooks["Books"])
    v = build_status(sb)
    stamps = rbooks["Stamps"] or {}
    own = sb.own[0].record.body

    def resolve(rs: list[TimedRecord]) -> list[TimedRecord]:
        # A decision's stamp is never resolved: the status value's disputes
        # were computed with it not made.
        return [TimedRecord(r.record, r.record_id,
                            resolve_time(r.time, {} if r.record.record_type == TYPE_CHALLENGE_DECISION else stamps))
                for r in rs]

    rb = _Books(sb.offer, resolve(sb.own), resolve(sb.counterpart), resolve(sb.case_book), sb.conflicting,
                sb.payments, sb.checks,
                other_terms=sb.other_terms)
    for rs in (rb.own, rb.counterpart, rb.case_book):
        for r in rs:
            if r.time is not None and r.time > as_of:
                raise _bad(f"record {r.record_id} is timed {r.time}, after as_of {as_of}")
    ins, srcs = _row_inputs(rb, as_of)
    st = v["start"]
    try:
        started = start(StartInput(
            at=as_of, side=st["side"], counterparty_layer=st["counterparty_layer"], agree_by=st["agree_by"],
            counterpart_agreement_held=st["counterpart_agreement_held"],
            same_offer_and_rows=st["same_offer_and_rows"], offerer_names_acceptor=st["offerer_names_acceptor"],
            offerer_agreement_time=resolve_time(st["offerer_agreement_time"], stamps),
            acceptor_names_offerer=st["acceptor_names_offerer"],
            cancellation_named_first=st["cancellation_named_first"],
            first_act=None if st["first_act"] is None else FirstAct(resolve_time(st["first_act"]["time"], stamps))))
    except ValueError as exc:
        raise StatusError(str(exc)) from None
    text = c["text"]
    r: dict[str, Any] = {
        "type": REPORT_TYPE, "profile": PROFILE, "deal_id": sb.offer.block["deal_id"], "audience": audience,
        "nonce": nonce, "as_of": as_of, "deal_checkpoint": rbooks["Checkpoint"],
        "pack_digest": sb.offer.body["pack_digest"], "start": started.value(), "settled": False, "rows_state": "",
        "rows": [],
        "rests_on": {"own": rbooks["Own"], "counterparty_layer": v["counterparty_layer"],
                     "counterparty_kind": v["counterparty_kind"], "counterparty_proof": _counterparty_proof(v)},
        "status_fact": rbooks["Fact"], "report": text if text is not None else {},
    }
    if referee:
        r["referee"] = referee
    if rbooks.get("NotCounted"):
        r["not_counted"] = rbooks["NotCounted"]
    if rbooks.get("Refused"):
        r["rests_on"]["counterparty_refused"] = rbooks["Refused"]
    legs = _payment_legs(rb)
    rows = [_report_row(rb, agreed, inp, src, legs.get(agreed["id"], []), as_of)
            for agreed, inp, src in zip(sb.offer.body["terms_rows"]["rows"] or [], ins, srcs)]
    r["settled"] = settled(r["start"], rows)
    if audience == AUDIENCE_ADJUDICATOR:
        r["rows_state"] = ROWS_WITHHELD
    elif started.state != STATE_STARTED:
        r["rows_state"] = ROWS_NOT_STARTED
    else:
        r["rows_state"] = ROWS_LISTED
        r["rows"] = rows
    if audience != AUDIENCE_ADJUDICATOR:
        if rbooks["Counterpart"] is not None:
            cp = dict(rbooks["Counterpart"])
            if cp.get("conflict") is None:  # written only when there is a second agreement
                cp.pop("conflict", None)
            else:
                cf = dict(cp["conflict"])
                if not cf.get("agreement"):  # left out while nothing of the book counts
                    cf.pop("agreement", None)
                cp["conflict"] = cf
            r["rests_on"]["counterparty"] = cp
        ws = [{"key_id": w["key_id"], **({"url": w["url"]} if w["url"] else {})} for w in own["witnesses"] or ()]
        if ws:
            r["rests_on"]["witnesses"] = ws
        if v["disputes"]:
            r["disputes"] = v["disputes"]
        if v.get("rulings_unnamed"):
            r["rulings_unnamed"] = v["rulings_unnamed"]
        if v.get("challenge_decisions_unnamed"):
            r["challenge_decisions_unnamed"] = v["challenge_decisions_unnamed"]
    if audience == AUDIENCE_AUDIT:
        # An audit copy carries no witness evidence (u219, evidencebook#1058):
        # no witnesses and no record's witnessed time.
        r["rests_on"].pop("witnesses", None)
        for row in r["rows"]:
            for src in row["relied_on"]:
                src["time"], src["witnessed"] = None, False
    return r, rows


def report_payload(report: dict) -> bytes:
    """The report's payload bytes: its JCS form (Go ``ReportPayload``)."""
    return jcs(report)


def _q(s: str) -> str:
    from ..check import _go_quote

    return _go_quote(s)


def _counterparty_proof(v: dict) -> str:
    if not v["counterparty_layer"]:
        return PROOF_NO_LAYER
    return PROOF_HELD if v["counterparty_proof_held"] else PROOF_NOT_YET


def _report_check(agreed: dict, check: str) -> str:
    if not agreed["recomputed"]:
        return CHECK_NOT_RECOMPUTED
    if check == "pass":
        return CHECK_PASSED
    if check == "fail":
        return CHECK_FAILED
    return CHECK_NOT_RUN


def _payment_legs(b: _Books) -> dict[str, list[tuple[str, int]]]:
    """Each payment row's PaymentResult mapped to the book records it read
    (Go ``paymentLegs``): ``checked_over``, whose first entry is the offer's
    digest and whose others are settle legs of the holder's or the
    counterparty's book. Refuses a result whose first entry is not the
    offer's digest, or that names a record the books given do not hold."""
    unchecked = unchecked_rows(b.offer.body["terms_rows"])
    if not b.payments and not unchecked:
        return {}
    od = digest(b.offer)
    held: dict[str, tuple[str, int]] = {}
    for book, recs in (("o", b.own), ("c", b.counterpart)):
        for i, r in enumerate(recs):
            held.setdefault(digest(r.record), (book, i))
    out: dict[str, list[tuple[str, int]]] = {}
    for row in sorted(b.payments):
        over = b.payments[row]["checked_over"] or []
        if not over or over[0] != od:
            raise _bad(f"row {row}'s payment check does not begin with the offer's digest")
        refs = []
        for d in over[1:]:
            if d not in held:
                raise _bad(f"row {row}'s payment check read record {d}, which the books given do not hold")
            refs.append(held[d])
        out[row] = refs + _unchecked_legs(b, held, over, b.payments[row].get("not_checked") or [])
    for row in unchecked:
        over, not_checked = _unchecked_result(b, od, row)
        refs = _unchecked_legs(b, held, over, not_checked)
        if refs:
            out[row["id"]] = out.get(row["id"], []) + refs
    return out


def _unchecked_result(b: _Books, od: str, row: dict) -> tuple[list[str], list[str]]:
    """What ``_unchecked_legs`` reads of a payment check, for a row none runs
    on: every payment leg of either book under the offer's terms leg, and as
    not checked every unsuperseded refund of a payment the row's owing party
    made and every unsuperseded remedy payment (Go
    ``uncheckedResult``)."""
    over, not_checked = [od], []
    own_role = b.own[0].record.body["role"]
    for signer, recs in ((own_role, b.own), (_other(own_role), b.counterpart)):
        settles = []
        superseded = set()
        legs = {}  # payment leg digest -> its leg
        for r in recs:
            if r.record.record_type != TYPE_SETTLE:
                continue
            d = digest(r.record)
            if d in b.other_terms:
                continue
            body = r.record.body
            if body["supersedes"] is not None:
                superseded.add(body["supersedes"]["digest"])
            if body["reverses"] is None and body["remedy_for"] is None:
                legs[d] = body["leg"]
            settles.append((d, body))
        for d, body in settles:
            if body["reverses"] is None and body["remedy_for"] is None:
                over.append(d)
            elif d in superseded:
                continue
            elif body["reverses"] is None:
                not_checked.append(d)
            else:
                # Who paid is read from the reversed payment, never from the
                # refund's own leg.
                leg = legs.get(body["reverses"]["digest"])
                payer = signer if leg == LEG_PAYER else _other(signer)
                if leg is not None and payer == row["owed_by"]:
                    not_checked.append(d)
    return over, not_checked


def _unchecked_legs(b: _Books, held: dict[str, tuple[str, int]], over: list[str],
                    not_checked: list[str]) -> list[tuple[str, int]]:
    """The refunds and remedy payments a row's payment check lists in
    ``not_checked`` that the row relies on too (actionstate#3473), in that
    order (Go ``uncheckedLegs``). A refund is listed only when it reverses a
    payment leg of its signer's own book that the check read, or that one it
    read supersedes; that leg is listed with it. A remedy payment is listed
    only when it names a row of the agreed terms."""
    books = {"o": b.own, "c": b.counterpart}

    def body_of(ref: tuple[str, int]) -> dict | None:
        record = books[ref[0]][ref[1]].record
        return record.body if record.record_type == TYPE_SETTLE else None

    rows = {row["id"] for row in b.offer.body["terms_rows"]["rows"] or []}
    # A leg the check read, or one such a leg supersedes, by its book.
    paid: set[tuple[str, int]] = set()
    for d in over[1:]:
        ref = held[d]
        while ref not in paid:
            paid.add(ref)
            body = body_of(ref)
            if body is None or body["supersedes"] is None:
                break
            older = held.get(body["supersedes"]["digest"])
            # A record under other terms is not superseded (§7).
            if older is None or older[0] != ref[0] or body["supersedes"]["digest"] in b.other_terms:
                break
            # Only a payment leg replaces, or is replaced (PaymentCheck).
            replaced = body_of(older)
            if replaced is None or replaced["reverses"] is not None or replaced["remedy_for"] is not None:
                break
            ref = older
    out: list[tuple[str, int]] = []
    for d in not_checked:
        if d not in held:
            raise _bad(f"the payment check lists record {d}, which the books given do not hold")
        ref = held[d]
        body = body_of(ref)
        if body is None:
            raise _bad(f"the payment check lists record {d}, which is no settle")
        if body["remedy_for"] is not None and body["remedy_for"]["row"] not in rows:
            continue
        if body["reverses"] is not None:
            target = held.get(body["reverses"]["digest"])
            if target is None or target[0] != ref[0] or target not in paid:
                continue
            reversed_ = body_of(target)
            if reversed_ is None or reversed_["reverses"] is not None or reversed_["remedy_for"] is not None:
                continue
            out.append(target)
        out.append(ref)
    return out


def _report_row(b: _Books, agreed: dict, inp: dict, src: _Sources, legs: list[tuple[str, int]], as_of: str) -> dict:
    res = _compute(inp)
    try:
        late = row_status.compute_late(inp)
    except row_status.Invalid as exc:
        raise StatusError(f"rowstatus: {exc}") from None
    own_role = b.own[0].record.body["role"]

    def rec(ref: tuple[str, int]) -> tuple[TimedRecord, str]:
        book, i = ref
        if book == "o":
            return b.own[i], own_role
        if book == "c":
            return b.counterpart[i], ROLE_SELLER if own_role == ROLE_BUYER else ROLE_BUYER
        return b.case_book[i], SIDE_ADJUDICATOR

    owed = agreed["owed"]
    row: dict[str, Any] = {
        "id": agreed["id"], "owed_by": agreed["owed_by"], "owed": None if owed is NIL_RAW else owed,
        "due": res.due or NOT_SET, "window_end": res.window_end or NOT_SET, "status": res.status,
        "value": res.value or None, "remedy": res.remedy or None, "remedy_made": False, "local": res.local,
        "check": _report_check(agreed, inp.get("check") or ""),
        "late": {"statements": [], "disputes": []}, "ruling": None, "relied_on": [],
    }
    stmts, disputes = inp.get("statements") or [], inp.get("disputes") or []
    for i in late["late_statements"]:
        r, _ = rec(src.statements[i])
        row["late"]["statements"].append({"side": stmts[i]["side"], "value": stmts[i]["value"],
                                          "record": r.record_id})
    for i in late["late_disputes"]:
        r, _ = rec(src.disputes[i])
        row["late"]["disputes"].append({"side": disputes[i]["side"], "record": r.record_id})
    rulings = inp.get("rulings") or []

    def ruling_line(k: int) -> dict:
        # The line carries the ruling's own final mark, and the finality of the
        # ruling as it counts (rulings[k]["final"], counts_as_final).
        final = rulings[k]["final"]
        r, _ = rec(src.rulings[k])
        against = r.record.body["against"]
        return {"record": r.record_id, "digest": digest(r.record), "value": rulings[k]["value"],
                "against": against if isinstance(against, str) else None, "final": bool(r.record.body["final"]),
                "remedy_due": rulings[k].get("remedy_due"),
                # The producer's finality (evidencebook#2593), as Go gives it: the
                # mark, challenge_by and the time each challenge held as of as_of
                # was made (a challenge with no time is left out).
                "finality": standard_history_card.finality(
                    final=final, challenge_by=src.ruling_challenge_by[k] or None, at=as_of,
                    challenges=[{"at": t, "decided_at": None if d is None else rec(d)[0].time} for t, d in
                                ((rec(c)[0].time, d) for c, d in zip(src.ruling_challenges[k], src.decided[k]))
                                if t is not None and t <= as_of])}

    if res.status == "ruled":
        for k, ru in enumerate(rulings):
            if not ru["final"]:
                continue
            row["ruling"] = ruling_line(k)
            body = rec(src.rulings[k])[0].record.body
            if body["remedy"] is not None and body["remedy"]["amount_minor"] is not None:
                row["remedy"] = REMEDY_NOT_COUNTED
            break
    else:
        k = _provisional_ruling(inp, res.status)
        # With a backup named no ruling counts, and the report still shows
        # one, on a row not reached too: the first marked final, else the latest.
        if backup_named(b.own[0].record.body) and rulings:
            k = next((i for i, ref in enumerate(src.rulings) if rec(ref)[0].record.body["final"]), len(rulings) - 1)
        # A provisional ruling shows on the receipt with its digest, labeled
        # by final false; it is not applied, so status and remedy are
        # rowstatus's (evidencebook#2550).
        if k is not None:
            row["ruling"] = ruling_line(k)
    owing, owing_book = b.counterpart, "c"
    if own_role == agreed["owed_by"]:
        owing, owing_book = b.own, "o"
    remedy_ref = None
    i = _first_remedy([r.record for r in owing], agreed["id"])
    if i >= 0:
        row["remedy_made"] = True
        remedy_ref = (owing_book, i)
    refs = [src.named[n] for n in sorted(src.named)]
    for lst in (src.statements, src.disputes, src.withdrawals, src.rulings, src.remedies):
        refs += lst
    if remedy_ref is not None:
        refs.append(remedy_ref)
    # The settle legs the payment check read (Steven's ruling on #588).
    refs += legs
    seen: set[tuple[str, int]] = set()
    for ref in refs:
        if ref in seen:
            continue
        seen.add(ref)
        r, side = rec(ref)
        row["relied_on"].append({"record": r.record_id, "side": side, "time": r.time,
                                 "witnessed": r.time is not None})
    return row


def settled(start: Any, rows: list[dict]) -> bool:
    """Design §9's settled: the deal has started, and every row that is not
    not_reached is agreed (met, or not met with a remedy made), uncontested,
    or ruled with remedy none or made (Go ``settled``)."""
    state = start["state"] if isinstance(start, dict) else start.state
    if state != STATE_STARTED:
        return False
    for r in rows:
        status = r["status"]
        if status in ("not_reached", "uncontested"):
            continue
        if status == "agreed":
            if r["value"] == VALUE_NOT_MET and not r["remedy_made"]:
                return False
        elif status == "ruled":
            if r["remedy"] not in ("none", "made"):
                return False
        else:
            return False
    return True


def _provisional_ruling(inp: dict, status: str) -> int | None:
    """The index in inp's rulings of the ruling a row's report shows as
    provisional: the latest ruling not marked final, on a row rowstatus
    reached, whose case book holds no final ruling (Go's provisionalRuling)."""
    rulings = inp.get("rulings") or []
    if status in ("not_reached", "ruled") or inp.get("conflicting_final_rulings") or any(r["final"] for r in rulings):
        return None
    return len(rulings) - 1 if rulings else None
