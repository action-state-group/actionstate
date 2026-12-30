"""The dispute copy (PROFILE §10, actionstate#3542): a copy the holder makes
for one named decider, under the person's recorded yes. Nothing writes one
yet; these are what a reader reads."""

from __future__ import annotations

import base64
import copy
import hashlib
import json
import re
from dataclasses import dataclass
from pathlib import Path

from agent_action_capsule.canonical import jcs
from jsonschema import Draft202012Validator

from ..check import StageError
from ..names import REPORT_EXTENSION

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
    from .report_bundle import _verify_bundle
    from .report_verify import STAGE_REPORT
    from .sent import verify_book, verify_sent

    def bad(m: str):
        return StageError(STAGE_REPORT, f"the dispute copy: {m}")

    doc = _read_text(bytes(bundle))
    if not isinstance(doc, dict):
        raise bad("not an object")
    _no_floats(doc, "$")
    why, unknown = _shape(doc)
    if why:
        raise bad(why)
    if unknown:
        raise bad(_newer_copy(bytes(bundle), *unknown[0]))
    exts = doc.get("extensions")
    exts = exts if isinstance(exts, dict) else {}
    if PROFILE not in exts or REPORT_EXTENSION not in exts:
        raise bad(f"the bundle carries no {PROFILE} or no {REPORT_EXTENSION} extension")
    read = _verify_bundle(_text(exts[REPORT_EXTENSION]), _text(exts[PROFILE]), True)
    r = read.report
    book = exts[PROFILE]["book"]
    first = verify_book(_text(book["agreement"]))
    ag = first.record.body

    d = book["disclosure"]
    try:
        record = _open_yes(ag, d)
    except ValueError as exc:
        raise bad(str(exc)) from None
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
    carried.update(verify_book(_text(pair)).digest for pair in book["relied_on"].values())
    if book.get("offer") is not None:
        carried.add(verify_sent(_text(book["offer"])).digest)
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
    if definition is not None:
        try:
            want = _definition_rows(definition, yes)
        except (ValueError, TypeError, AttributeError, KeyError) as exc:
            raise bad(str(exc)) from None
        if want != [row["id"] for row in r["readiness"]["rows"]]:
            raise bad(f"the rows are not the definition's for reason {yes['reason']!r} and side {yes['side']!r}, "
                      "each once, in its order")
        row_set = ROW_SET_MATCHED
    return DisputeRead(read, yes, record.block["at"], row_set)


def _text(value) -> bytes:
    return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode()


def _open_yes(agreement: dict, d: object):
    """The recorded yes ``d``: its proof under a journal checkpoint signed by
    the agreement's ``checkpoint_key``. Raises :class:`ValueError`."""
    from .report_bundle import _checkpoint, _journal_record

    if not isinstance(d, dict) or set(d) != _DISCLOSURE:
        raise ValueError("book.disclosure does not carry exactly its members")
    try:
        checkpoint = _checkpoint(d["checkpoint"], agreement.get("checkpoint_key", ""))
    except (ValueError, KeyError, TypeError) as exc:
        raise ValueError(f"the yes's checkpoint: {exc}") from None
    try:
        record, _ = _journal_record(d, checkpoint)
    except ValueError as exc:
        raise ValueError(f"the yes: {exc}") from None
    if record.block["record_type"] != TYPE_DISCLOSURE_YES:
        raise ValueError(f"book.disclosure holds a {record.block['record_type']} record")
    return record


def _shape(doc: dict) -> tuple[str | None, list]:
    """Refuses a container of the copy that is not its closed shape. Fields no
    shape names are returned instead, as ``(place, name)``, when the copy is
    well shaped without them (Go ``disputeShape``); the one place any name is
    read is an offer's ``conditions``, free text inside the offer's payload."""
    from .check import _go_patterns
    from .names import PROFILE

    schema = _go_patterns(json.loads((_DATA / "x-deal-v1-dispute-copy.schema.json").read_bytes()))
    validator = Draft202012Validator(schema)
    doc = copy.deepcopy(doc)
    # A field is unknown only when no shape of the copy declares its name
    # anywhere: a known field in the wrong place is a broken shape.
    declared = _declared(schema)
    unknown = [((), name) for name in doc if name not in _BUNDLE_MEMBERS]
    exts = doc.get("extensions")
    if isinstance(exts, dict):
        unknown += [(("extensions",), name) for name in exts if name not in (PROFILE, REPORT_EXTENSION, _PAYLOADS)]
    for at, name in unknown:
        if name in declared:
            return f"its shape: the bundle has {'an extension' if at else 'a member'} {_quoted(name)}", []
    _drop(doc, unknown)
    errors = list(validator.iter_errors(doc))
    if errors:
        err = errors[0]
        why = f"its shape: /{'/'.join(map(str, err.absolute_path))}: {err.message[:200]}"
        refused: dict[tuple, set] = {}
        rest = list(errors)
        while rest:
            err = rest.pop(0)
            rest.extend(err.context or ())
            if err.validator != "additionalProperties" or err.validator_value is not False:
                continue
            known, patterns = err.schema.get("properties", {}), err.schema.get("patternProperties", {})
            names = {k for k in err.instance if k not in known and not any(re.search(p, k) for p in patterns)}
            refused.setdefault(tuple(err.absolute_path), set()).update(names - declared)
        found = [(at, name) for at, names in refused.items() for name in names]
        _drop(doc, found)
        if next(validator.iter_errors(doc), None) is not None:
            return why, []
        unknown += found
    return None, sorted(unknown, key=lambda f: ([str(step) for step in f[0]], f[1]))


def _declared(schema: object) -> set:
    """The property names the copy's schema declares anywhere."""
    out: set = set()
    rest = [schema]
    while rest:
        node = rest.pop()
        if isinstance(node, dict):
            out.update(node.get("properties", {}) if isinstance(node.get("properties"), dict) else ())
            rest.extend(node.values())
        elif isinstance(node, list):
            rest.extend(node)
    return out


def _quoted(name: str) -> str:
    """A field's name, written the one way all three readers write it."""
    out = "".join("\\" + c if c in '"\\' else c if " " <= c < "\x7f" else f"\\u{{{ord(c):x}}}" for c in name)
    return f'"{out}"'


def _drop(doc: dict, fields: list) -> None:
    for at, name in fields:
        node = doc
        for step in at:
            node = node[step]
        del node[name]


def _newer_copy(bundle: bytes, at: tuple, name: str) -> str:
    """The refusal of a copy with a field this reader does not know (Go
    ``newerCopy``): it may need a newer reader only when the copy is the one the
    holder's yes names."""
    said = f"This copy has a field I don't know: {_quoted(name)}."
    try:
        named = _named_by_yes(bundle, at)
    except (ValueError, KeyError, TypeError, AttributeError, StageError) as exc:
        return f"{said} It could not be checked against the holder's yes: {exc}"
    if not named:
        return f"{said} It is not the copy the holder's yes names."
    return f"{said} It is the copy the holder's yes names. It may need a newer reader."


def _named_by_yes(bundle: bytes, at: tuple) -> bool:
    """Whether the copy is the one its recorded yes names, after checking the
    yes and its proof; a field inside the yes's own proof, which
    ``copy_digest`` does not cover, cannot be checked."""
    from .check import _read_text
    from .names import PROFILE
    from .sent import verify_book

    if len(at) >= 4 and at[1] == PROFILE and at[3] == "disclosure":
        raise ValueError("the field is in the yes's own proof")
    doc = _read_text(bundle)
    book = doc["extensions"][PROFILE]["book"]
    first = verify_book(_text(book["agreement"]))
    d = book["disclosure"]
    record = _open_yes(first.record.body, d)
    yes = d["record"]["body"]
    # The yes is of this deal, as the reading of the whole copy checks.
    deal_id = first.record.block["deal_id"]
    if d["header"].get("subject_ref", deal_id) != deal_id or record.block["deal_id"] != deal_id:
        raise ValueError("the yes is of another deal")
    del book["disclosure"]
    return hashlib.sha256(jcs(doc)).hexdigest() == yes["copy_digest"] and yes["agreement"]["digest"] == first.digest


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


def _definition_rows(definition: bytes, yes: dict) -> list[str]:
    """The ids of a compiled pack's rows for the yes's reason and side, after
    the pack's digest, id, version and edition are checked against the yes."""
    pack = json.loads(definition)
    body = {"pack_id": yes["pack"]["pack_id"], "pack_version": yes["pack"]["pack_version"]}
    body.update({k: pack[k] for k in ("judge", "sample_policy", "rulebook_edition") if k in pack})
    body["rows"] = [{k: v for k, v in row.items() if k != "row_digest"} for row in pack.get("rows") or []]
    if hashlib.sha256(jcs(body)).hexdigest() != yes["pack"]["definition_digest"]:
        raise ValueError("the definition is not the one the yes names (definition_digest)")
    if pack.get("contract_ref") != f"{yes['pack']['pack_id']}@{yes['pack']['pack_version']}":
        raise ValueError("the definition's contract_ref is not the yes's pack")
    if pack.get("rulebook_edition") != yes["rulebook_edition"]:
        raise ValueError("the definition's rulebook_edition is not the yes's")
    return [row["id"] for row in body["rows"] if row.get("reason") == yes["reason"] and row.get("side") == yes["side"]]
