"""The dispute copy (PROFILE §10, actionstate#3542): a copy the holder makes
for one named decider, under the person's recorded yes. Nothing writes one
yet; these are what a reader reads."""

from __future__ import annotations

import base64
import hashlib
import json
import re
from dataclasses import dataclass
from pathlib import Path

from agent_action_capsule.canonical import jcs
from jsonschema import Draft202012Validator

from ..check import StageError
from ..names import REPORT_EXTENSION
from .names import (LEG_PAYER, ROLE_BUYER, ROLE_SELLER, TYPE_PERFORM, TYPE_PROPOSE, TYPE_SETTLE,
                    TYPE_STATEMENT)

_DATA = Path(__file__).resolve().parent.parent / "_data" / "schemas"

#: The journal record of the yes: inert for act authorization.
TYPE_DISCLOSURE_YES = "disclosure_yes"

#: Bounds the yes record's JCS bytes.
MAX_DISCLOSURE_YES = 262_144


def refusal(body: dict, block: dict, size: int, absent: object) -> str | None:
    """Why the record rules refuse the yes, ``None`` when they pass (Go ``checkDisclosureYes``)."""
    if block["seq"] != 0 or any(
        block[m] not in (absent, None) for m in ("agreement_ref", "refs", "counterparty")
    ) or block["seen"] is not absent:
        return "a disclosure_yes carries no seq, seen, agreement_ref, refs or counterparty"
    if size > MAX_DISCLOSURE_YES:
        return f"a disclosure_yes is at most {MAX_DISCLOSURE_YES} bytes"
    seen: set[str] = set()
    for entry in body["manifest"]:
        if entry["digest"] in seen:
            return f"the manifest names the record {entry['digest']} twice"
        seen.add(entry["digest"])
    return None


#: The rows are the definition's for the reason and side.
ROW_SET_MATCHED = "matched"
#: The reader holds no definition.
ROW_SET_NOT_EVALUABLE = "not_evaluable"

_MAX_ROWS = 256
_MAX_ROW_RECORDS = 64
_PAYLOADS = "evidencebook/payloads"
_BUNDLE_MEMBERS = {"bundle_kind", "bundle_version", "checkpoint", "completeness",
                   "disclosures", "extensions", "records", "root", "verification"}
_DISCLOSURE = {"checkpoint", "record_id", "record", "header", "capsule", "inclusion"}
_BASE64URL = re.compile(r"[A-Za-z0-9_-]*")


@dataclass(frozen=True)
class DisputeRead:
    """A verified dispute copy (Go ``DisputeRead``). ``yes`` is the holder's
    record of an answer, not proof a person gave it."""

    report: object
    yes: dict
    at: str
    row_set: str
    #: The ids of the rows whose verdict is checked against the copy's records,
    #: and those of every other row, whose verdict is stated by the sender and
    #: not checked (rule 17). Each row is in one.
    checked: tuple[str, ...] = ()
    stated: tuple[str, ...] = ()


def verify_dispute_copy(bundle: bytes, definition: bytes | None = None) -> DisputeRead:
    """Reads a whole dispute copy (Go ``VerifyDisputeCopy``, PROFILE §10): the
    report and its extension, the recorded yes and its proof, that the file is
    the one the yes names, and that it carries nothing the yes does not.
    ``definition`` is the compiled readiness pack the reader holds. The
    Evidence Bundle's own proofs are the bundle verifier's. Raises
    :class:`StageError` where Go refuses."""
    # Here, since check.py imports this module for the record rules.
    from .check import _no_floats, _read_text, decode as decode_record
    from .names import PROFILE
    from .report_bundle import _checkpoint, _journal_record, _verify_bundle
    from .report_verify import STAGE_REPORT
    from .sent import verify_book, verify_sent

    def bad(m: str):
        return StageError(STAGE_REPORT, f"the dispute copy: {m}")

    doc = _read_text(bytes(bundle))
    if not isinstance(doc, dict):
        raise bad("not an object")
    for name in doc:
        if name not in _BUNDLE_MEMBERS:
            raise bad(f"the bundle has a member {name!r}")
    exts = doc.get("extensions")
    exts = exts if isinstance(exts, dict) else {}
    for name in exts:
        if name not in (PROFILE, REPORT_EXTENSION, _PAYLOADS):
            raise bad(f"the bundle has an extension {name!r}")
    if PROFILE not in exts or REPORT_EXTENSION not in exts:
        raise bad(f"the bundle carries no {PROFILE} or no {REPORT_EXTENSION} extension")
    _no_floats(doc, "$")
    why = _shape(doc)
    if why:
        raise bad(why)
    read = _verify_bundle(_text(exts[REPORT_EXTENSION]), _text(exts[PROFILE]), True)
    r = read.report
    book = exts[PROFILE]["book"]
    first = verify_book(_text(book["agreement"]))
    ag = first.record.body

    d = book["disclosure"]
    if not isinstance(d, dict) or set(d) != _DISCLOSURE:
        raise bad("book.disclosure does not carry exactly its members")
    try:
        checkpoint = _checkpoint(d["checkpoint"], ag.get("checkpoint_key", ""))
    except (ValueError, KeyError, TypeError) as exc:
        raise bad(f"the yes's checkpoint: {exc}") from None
    try:
        record, _ = _journal_record(d, checkpoint)
    except ValueError as exc:
        raise bad(f"the yes: {exc}") from None
    if record.block["record_type"] != TYPE_DISCLOSURE_YES:
        raise bad(f"book.disclosure holds a {record.block['record_type']} record")
    yes = d["record"]["body"]

    # The file is the one the yes names. The yes's header goes with it, so it
    # is read first: the journal writes no subject_ref, and one that is there
    # names this deal.
    if book["disclosure"]["header"].get("subject_ref", r["deal_id"]) != r["deal_id"]:
        raise bad("the yes is filed under another deal")
    del book["disclosure"]
    if hashlib.sha256(jcs(doc)).hexdigest() != yes["copy_digest"]:
        raise bad("the file is not the copy the yes names (copy_digest)")

    if record.block["deal_id"] != r["deal_id"]:
        raise bad("the yes is of another deal than the report's")
    if yes["agreement"]["digest"] != first.digest:
        raise bad("the yes names another agreement")
    at = r["deal_checkpoint"]
    if not any(all(c[k] == at[k] for k in ("log_id", "mmr_size", "root")) for c in yes["checkpoints"]):
        raise bad("the report rests on a checkpoint the yes does not name")
    key = yes["reader"].get("key", "")
    if key and key == ag.get("counterparty_key"):
        raise bad("the reader the yes names is the other party of the deal")

    # Every record the copy carries is one the yes names, and no other.
    carried = {first.digest}
    other = ROLE_SELLER if ag["role"] == ROLE_BUYER else ROLE_BUYER
    records = []
    for _, pair in sorted(book["relied_on"].items()):
        b = verify_book(_text(pair))
        carried.add(b.digest)
        # A record of neither party states no fact.
        # The counterparty's key first, as Go's role map has it.
        if b.key_id == ag.get("counterparty_key"):
            records.append((other, b.record))
        elif b.key_id == first.key_id:
            records.append((ag["role"], b.record))
    offered = []
    if book.get("offer") is not None:
        sent = verify_sent(_text(book["offer"]))
        carried.add(sent.digest)
        if sent.record.record_type == TYPE_PROPOSE:
            offered = sent.record.body["terms_rows"]["rows"] or []
    named: set[str] = set()
    for m in yes["manifest"]:
        if "content" in m:
            raise bad("the manifest says whether bytes go of a record that has none")
        if m["digest"] not in carried:
            raise bad(f"the yes names the record {m['digest']}, which the copy does not carry")
        named.add(m["digest"])
    for digest in sorted(carried - named):
        raise bad(f"the copy carries the record {digest}, which the yes does not name")
    why = (_disclosures(doc, named, r["deal_id"]) or _capsules(doc) or _payloads(exts.get(_PAYLOADS), named)
           or _readiness(r["readiness"], yes, first.digest))
    if why:
        raise bad(why)
    row_set = ROW_SET_NOT_EVALUABLE
    want: list[tuple[str, str]] = []
    if definition is not None:
        try:
            want = _definition_rows(definition, yes)
        except (ValueError, TypeError, AttributeError, KeyError) as exc:
            raise bad(str(exc)) from None
        if [rid for rid, _ in want] != [row["id"] for row in r["readiness"]["rows"]]:
            raise bad(f"the rows are not the definition's for reason {yes['reason']!r} and side {yes['side']!r}, "
                      "each once, in its order")
        row_set = ROW_SET_MATCHED
    checked, stated, why = _verdicts(r["readiness"]["rows"], want, dispute_facts(yes["reason"], offered, records))
    if why:
        raise bad(why)
    return DisputeRead(read, yes, record.block["at"], row_set, checked, stated)


def _text(value) -> bytes:
    return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode()


def _shape(doc: dict) -> str | None:
    """Refuses a container of the copy that is not its closed shape."""
    from .check import _go_patterns

    schema = _go_patterns(json.loads((_DATA / "x-deal-v1-dispute-copy.schema.json").read_bytes()))
    for err in Draft202012Validator(schema).iter_errors(doc):
        return f"its shape: /{'/'.join(map(str, err.absolute_path))}: {err.message[:200]}"
    return None


def _capsules(doc: dict) -> str | None:
    """Each Capsule in records is its pair's, which the pair's verification
    reads."""
    from .names import PROFILE

    book = doc["extensions"][PROFILE]["book"]
    pairs = [book.get("agreement"), book.get("offer"), *book.get("relied_on", {}).values()]
    capsules = {p["record"]["capsule_id"]: p["record"] for p in pairs if p}
    for capsule in doc["records"]:
        # The bundle's Capsule is the pair's, with or without the two members
        # the pair's signature adds.
        pair = capsules.get(capsule["capsule_id"])
        unsigned = {k: v for k, v in (pair or {}).items() if k not in ("signature", "key_id")}
        if pair is None or capsule not in (pair, unsigned):
            return f"the Capsule {capsule['capsule_id']} is not the one its record is carried with"
    return None


def _disclosures(doc: dict, named: set[str], deal_id: str) -> str | None:
    """The log's records are those the bundle discloses, and
    each disclosed header is of a named record of this deal."""
    for rid, one in doc["disclosures"].items():
        header = one["agent_input"]
        if any(p not in named for p in header["payload_commitments"]):
            return f"the disclosure {rid} is of a record the yes does not name"
        if header["subject_ref"] != deal_id or header["book_id"] != doc["checkpoint"]["log_id"]:
            return f"the disclosure {rid} is of another deal or log"
    carried: set[str] = set()
    for capsule in doc["records"]:
        rid = capsule["capsule_id"]
        if rid not in doc["disclosures"] or rid in carried:
            return f"the bundle carries the Capsule {rid} of a record it does not disclose, or twice"
        carried.add(rid)
    if doc["root"] not in carried:
        return "the bundle's root is no record it carries"
    return None


def _payloads(v, named: set[str]) -> str | None:
    """Each carried payload is of a named record, keyed by its digest."""
    if v is None:
        return None
    if not isinstance(v, dict):
        return f"{_PAYLOADS} is not an object"
    for digest, one in v.items():
        raw = None
        if isinstance(one, str) and _BASE64URL.fullmatch(one) and len(one) % 4 != 1:
            raw = base64.urlsafe_b64decode(one + "=" * (-len(one) % 4))
        if raw is None or base64.urlsafe_b64encode(raw).rstrip(b"=").decode() != one or hashlib.sha256(raw).hexdigest() != digest or digest not in named:
            return "the bundle carries a payload of a record the yes does not name"
    return None


def _readiness(rd: dict, yes: dict, agreement: str) -> str | None:
    if any(rd[m] != yes[m] for m in ("pack", "rulebook_edition", "reason", "side")):
        return "the readiness member's pack, edition, reason or side is not the yes's"
    rows = rd["rows"]
    if not isinstance(rows, list) or len(rows) > _MAX_ROWS:
        return f"readiness.rows is a list of 0 to {_MAX_ROWS} rows"
    manifest = {m["digest"] for m in yes["manifest"]}
    used = {agreement}
    ids: set[str] = set()
    for row in rows:
        rid = row["id"]
        if not rid or rid in ids:
            return f"a readiness row has no id or the id {rid!r} twice"
        ids.add(rid)
        if row["verdict"] not in ("met", "not_met", "not_evaluable", "does_not_apply"):
            return f"row {rid!r}: verdict {row['verdict']!r}"
        if not row["disclosed"] and "records" in row:
            return f"row {rid!r}: records on a row that is not disclosed"
        records = row.get("records") or []
        if row["disclosed"] and not 1 <= len(records) <= _MAX_ROW_RECORDS:
            return f"row {rid!r}: a disclosed row has 1 to {_MAX_ROW_RECORDS} records"
        seen: set[str] = set()
        for digest in records:
            if digest in seen or digest not in manifest:
                return f"row {rid!r}: the record {digest} is named twice or not in the manifest"
            seen.add(digest)
            used.add(digest)
    for m in yes["manifest"]:
        if m["digest"] not in used:
            return f"the record {m['digest']} is evidence for no row"
    return None


def _definition_rows(definition: bytes, yes: dict) -> list[tuple[str, str]]:
    """The ids and checks of a compiled pack's rows for the yes's reason and side, after
    the pack's digest, id, version and edition are checked against the yes."""
    pack = json.loads(definition)
    body = {"pack_id": yes["pack"]["pack_id"], "pack_version": yes["pack"]["pack_version"]}
    body.update({k: pack[k] for k in ("judge", "sample_policy", "rulebook_edition") if k in pack})
    body["rows"] = [{k: v for k, v in row.items() if k != "row_digest"} for row in pack.get("rows") or []]
    want = []
    for row in body["rows"]:
        if row.get("reason") == yes["reason"] and row.get("side") == yes["side"]:
            if not isinstance(row.get("id"), str) or not row["id"]:
                raise ValueError("the definition: a row of this reason and side has no id")
            check = row.get("check")
            want.append((row["id"], check if isinstance(check, str) else ""))
    if hashlib.sha256(jcs(body)).hexdigest() != yes["pack"]["definition_digest"]:
        raise ValueError("the definition is not the one the yes names (definition_digest)")
    if pack.get("contract_ref") != f"{yes['pack']['pack_id']}@{yes['pack']['pack_version']}":
        raise ValueError("the definition's contract_ref is not the yes's pack")
    if pack.get("rulebook_edition") != yes["rulebook_edition"]:
        raise ValueError("the definition's rulebook_edition is not the yes's")
    return want


def dispute_facts(reason: str, offered: list, records: list) -> set[str]:
    """The checks whose fact the disclosed records hold on their own, so that
    no record left out of the copy can undo it (PROFILE rule 17). They are the
    readiness evaluator's (Go ``deal/go/readiness``) for these checks. Each
    record comes with the role of the party that signed it."""
    held: set[str] = set()
    delivery: set[str] = set()
    for row in offered:
        if row.get("kind") == "delivery":
            delivery.add(row["id"])
            if (row.get("due") or {}).get("at"):
                held.add("expected_date_or_address")
                # Under 13.7 (a cancelled order) the day it was expected
                # answers the date received row.
                if reason == "13.7":
                    held.add("date_received")

    def received(body: dict) -> None:
        if any(s["value"] == "met" and s["row"] in delivery for s in body.get("statements") or []):
            held.add("date_received")

    for role, record in records:
        kind, body, buyer = record.record_type, record.body, role == ROLE_BUYER
        if kind == TYPE_SETTLE:
            if not buyer and body["leg"] == LEG_PAYER and (body.get("reverses") or body.get("remedy_for")):
                held.add("credit_due")
            if buyer and not body.get("reverses"):
                received(body)
        elif kind == TYPE_PERFORM and buyer:
            received(body)
            if body["act"] in ("return_used", "return_unused"):
                held.add("return_made")
                if body.get("carrier") and body.get("tracking"):
                    held.add("return_details")
        elif kind == TYPE_STATEMENT and buyer:
            received(body)
            if body.get("cancel_request"):
                held.add("cancellation_date")
    return held


# The checks a record decides (rule 17): those dispute_facts can report.
_RECORDED_CHECKS = frozenset({"expected_date_or_address", "date_received", "return_made",
                              "return_details", "cancellation_date", "credit_due"})


def _verdicts(verdicts: list, rows: list[tuple[str, str]],
              held: set[str]) -> tuple[tuple[str, ...], tuple[str, ...], str | None]:
    """Lists each row once, as checked against the disclosed records or as
    stated by the sender, and refuses a verdict they contradict (rule 17).
    ``held`` are the checks whose record the copy carries. ``rows`` is empty
    without the pack's definition: every row is stated then."""
    checked, stated = [], []
    for i, row in enumerate(verdicts):
        rid, verdict = row["id"], row["verdict"]
        check = rows[i][1] if rows else None
        if check not in _RECORDED_CHECKS or verdict == "does_not_apply":
            stated.append(rid)
            continue
        has = check in held
        if verdict == ("met" if has else "not_evaluable"):
            checked.append(rid)
        elif not has and verdict == "not_met":
            stated.append(rid)
        else:
            none = "" if has else ", which hold no record that shows it"
            return (), (), f"row {rid!r}: the verdict {verdict} contradicts the disclosed records{none}"
    return tuple(checked), tuple(stated), None
