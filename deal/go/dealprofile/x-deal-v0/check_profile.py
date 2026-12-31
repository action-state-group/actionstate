#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Checker for the x-deal-v0 deal record profile (skill-local, not registered).

  python3 check_profile.py            validate every fixture, recompute every JCS digest
  python3 check_profile.py --selftest RFC 8785 (JCS) self-test only
  python3 check_profile.py --regen    rewrite fixtures/ deterministically (maintainers only)
  python3 check_profile.py --chain-vectors
                                      print the chain stage's verdicts over the fixtures and their
                                      mutations (testdata/chain-vectors.json, which Go's and Rust's
                                      chain stages are tested against; CI regenerates and compares)
  python3 check_profile.py FILE...    check deal records (one JSON record per file, or a
                                      JSON array = one deal in seq order)
  python3 check_profile.py --openings=OPENINGS.json FILE
                                      also check a copy's claim openings (its claim_openings:
                                      record digest, index, nonce and words) against the
                                      commitments FILE's records carry

Stdlib only. Uses `jsonschema` for the schema stage when it is installed; without it a
reduced structural check runs, the negative vectors that expect the schema stage are skipped
and listed, and the run ends "OK, reduced coverage" instead of "ALL OK".

Stages, in order (a negative fixture names the stage it must fail at):
  canonicalization -> personal_data -> wording -> schema -> chain -> digest
(the privacy and wording scans run before the schema, so a leak is caught even in a record
that is malformed in other ways)
"""
from __future__ import annotations

import datetime
import hashlib
import hmac
import json
import math
import re
import struct
import sys
import unicodedata
from decimal import Decimal
from pathlib import Path

HERE = Path(__file__).resolve().parent
SCHEMA_PATH = HERE / "x-deal-v0.schema.json"
# The typed action records (one schema per type, sharing record-common-v0). A chain
# sealed in them carries x-deal-v0 evidence records and typed records side by side.
RECORDS_DIR = HERE / "records"
# The example materiality predicate the typed fixtures' evaluations name, as capsulectl's
# tests configure it.
EXAMPLE_PREDICATE = HERE / "materiality-predicate" / "neutral.json"
TYPED_TYPES = {"task-authority/v0": "task_authority", "proposed-action/v0": "check",
               "action-evaluation/v0": "verdict", "action-approval/v0": "approval",
               "action-record/v0": "action", "action-outcome/v0": "outcome", "action-report/v0": "report"}
FIX = HERE / "fixtures"

# The schema's record_type enum: the fallback check and the fixture coverage check
# read it here, so a type the schema adds needs no second list.
RECORD_TYPES = json.loads(SCHEMA_PATH.read_text())["$defs"]["record_type"]["enum"]
# Record types the positive fixtures do not carry yet; capsulectl's tests run this
# checker on deals that do. Any other type the schema adds must get a fixture.
UNFIXTURED_TYPES = {"counterparty_profile"}
# The point of no return whose check covers a disclosed field of each class.
DISCLOSURE_ACTION = {c: "share_contact" for c in ("name", "phone", "email", "home_address", "address",
                                                  "pickup_location", "pickup_area", "other_contact")}
DISCLOSURE_ACTION.update({c: "share_credentials" for c in ("credential", "verification_code",
                                                           "payment_card", "id_document")})
# What an offer covers, and a seller's commit must equal: the material terms.
OFFER_TERMS = ("amount_minor", "currency", "terms", "recourse")
# How a sold item reaches the buyer (terms.handover): a seller's term, stated on a
# check or the opening (a seller's deal or a sale), never on what the user asked,
# a counterparty's change or a close.
HANDOVERS = ("in_person", "shipped")
# The classes that give a place: a seller gives one out only for an accepted offer.
# pickup_area, the public area a listing shows, is not one of them.
ADDRESS_CLASSES = {"home_address", "address", "pickup_location"}
# The actions an ordered representation must come before (section 6): every
# action that moves toward or carries out a commitment, and every share.
REPRESENTATION_GATED = {"offer", "commit", "sign", "pay", "share_contact", "share_credentials"}
IDENTIFIER_KINDS = ["payee", "name", "domain", "phone", "email", "relay_address", "profile_id"]
SAFE_INT = 2**53 - 1


# ---------------------------------------------------------------------------
# RFC 8785 JSON Canonicalization Scheme
# ---------------------------------------------------------------------------

class JCSError(ValueError):
    pass


def _jcs_number(x) -> str:
    if isinstance(x, bool):
        raise JCSError("bool is not a number")
    if isinstance(x, int):
        if abs(x) > SAFE_INT:
            raise JCSError(f"integer {x} outside the IEEE-754 safe range")
        return str(x)
    if math.isnan(x) or math.isinf(x):
        raise JCSError("NaN/Infinity are not JSON")
    if x == 0:
        return "0"
    sign = "-" if x < 0 else ""
    # repr() is the shortest round-trip form; re-lay it out per ECMAScript Number::toString.
    _, digits, exp = Decimal(repr(abs(x))).as_tuple()
    ds = "".join(map(str, digits)).rstrip("0") or "0"
    exp += len("".join(map(str, digits))) - len(ds)
    k = len(ds)
    n = k + exp
    if k <= n <= 21:
        out = ds + "0" * (n - k)
    elif 0 < n <= 21:
        out = ds[:n] + "." + ds[n:]
    elif -6 < n <= 0:
        out = "0." + "0" * (-n) + ds
    else:
        e = n - 1
        es = ("+" if e > 0 else "-") + str(abs(e))
        out = (ds[0] + ("." + ds[1:] if k > 1 else "")) + "e" + es
    return sign + out


_ESC = {'"': '\\"', "\\": "\\\\", "\b": "\\b", "\f": "\\f", "\n": "\\n", "\r": "\\r", "\t": "\\t"}


def _jcs_string(s: str) -> str:
    out = ['"']
    for ch in s:
        o = ord(ch)
        if ch in _ESC:
            out.append(_ESC[ch])
        elif o < 0x20:
            out.append("\\u%04x" % o)
        elif 0xD800 <= o <= 0xDFFF:
            raise JCSError("lone surrogate")
        else:
            out.append(ch)
    out.append('"')
    return "".join(out)


def _jcs(v) -> str:
    if v is None:
        return "null"
    if v is True:
        return "true"
    if v is False:
        return "false"
    if isinstance(v, (int, float)):
        return _jcs_number(v)
    if isinstance(v, str):
        return _jcs_string(v)
    if isinstance(v, list):
        return "[" + ",".join(_jcs(e) for e in v) + "]"
    if isinstance(v, dict):
        keys = sorted(v.keys(), key=lambda k: k.encode("utf-16-be"))
        return "{" + ",".join(_jcs_string(k) + ":" + _jcs(v[k]) for k in keys) + "}"
    raise JCSError(f"not a JSON value: {type(v).__name__}")


def jcs(v) -> bytes:
    return _jcs(v).encode("utf-8")


def sha256_hex(b: bytes) -> str:
    return hashlib.sha256(b).hexdigest()


def record_digest(record) -> str:
    """The x-deal-v0 record digest: lowercase hex SHA-256 over the JCS bytes of the record."""
    return sha256_hex(jcs(record))


def jcs_selftest() -> list[str]:
    fails = []
    # RFC 8785 Appendix B: IEEE-754 bit pattern -> expected serialization.
    appendix_b = [
        ("0000000000000000", "0"), ("8000000000000000", "0"),
        ("0000000000000001", "5e-324"), ("8000000000000001", "-5e-324"),
        ("7fefffffffffffff", "1.7976931348623157e+308"),
        ("ffefffffffffffff", "-1.7976931348623157e+308"),
        ("4340000000000000", "9007199254740992"), ("c340000000000000", "-9007199254740992"),
        ("4430000000000000", "295147905179352830000"),
        ("44b52d02c7e14af5", "9.999999999999997e+22"), ("44b52d02c7e14af6", "1e+23"),
        ("44b52d02c7e14af7", "1.0000000000000001e+23"),
        ("444b1ae4d6e2ef4e", "999999999999999700000"), ("444b1ae4d6e2ef4f", "999999999999999900000"),
        ("444b1ae4d6e2ef50", "1e+21"),
        ("3eb0c6f7a0b5ed8c", "9.999999999999997e-7"), ("3eb0c6f7a0b5ed8d", "0.000001"),
        ("41b3de4355555553", "333333333.3333332"), ("41b3de4355555554", "333333333.33333325"),
        ("41b3de4355555555", "333333333.3333333"), ("41b3de4355555556", "333333333.3333334"),
        ("41b3de4355555557", "333333333.33333343"),
        ("becbf647612f3696", "-0.0000033333333333333333"),
        ("43143ff3c1cb0959", "1424953923781206.2"),
    ]
    for bits, want in appendix_b:
        x = struct.unpack(">d", bytes.fromhex(bits))[0]
        got = _jcs_number(x)
        if got != want:
            fails.append(f"Appendix B {bits}: got {got} want {want}")
    for bits in ("7fffffffffffffff", "7ff0000000000000"):
        try:
            _jcs_number(struct.unpack(">d", bytes.fromhex(bits))[0])
            fails.append(f"Appendix B {bits}: NaN/Infinity accepted")
        except JCSError:
            pass
    # RFC 8785 section 3.2.2 (input as parsed JSON) -> section 3.2.3 output.
    src = ('{"numbers": [333333333.33333329, 1E30, 4.50, 2e-3, 0.000000000000000000000000001],'
           ' "string": "\\u20ac$\\u000F\\u000aA\'\\u0042\\u0022\\u005c\\\\\\"\\/",'
           ' "literals": [null, true, false]}')
    want = ('{"literals":[null,true,false],"numbers":[333333333.3333333,1e+30,4.5,0.002,1e-27],'
            '"string":"€$\\u000f\\nA\'B\\"\\\\\\\\\\"/"}')
    got = jcs(json.loads(src)).decode("utf-8")
    if got != want:
        fails.append(f"section 3.2.2 example: got {got!r} want {want!r}")
    # RFC 8785 section 3.2.3 sorting example: property order by UTF-16 code units.
    sort_src = json.loads('{"\\u20ac":"Euro Sign","\\r":"Carriage Return","\\ufb33":"Hebrew Letter Dalet With Dagesh",'
                          '"1":"One","\\ud83d\\ude00":"Emoji: Grinning Face","\\u0080":"Control",'
                          '"\\u00f6":"Latin Small Letter O With Diaeresis"}')
    order = [json.loads(_jcs_string(k)) for k in sorted(sort_src, key=lambda k: k.encode("utf-16-be"))]
    want_order = ["\r", "1", "\u0080", "ö", "€", "\U0001F600", "דּ"]
    if order != want_order:
        fails.append(f"section 3.2.3 sort order: got {order!r}")
    return fails


# ---------------------------------------------------------------------------
# Fingerprints and commitments
# ---------------------------------------------------------------------------

LEGAL_FORMS = {"llc", "inc", "ltd", "corp", "co", "company", "gmbh", "llp", "plc"}
# Checker-local subset of the Public Suffix List, enough for the fixtures. A producer MUST use
# the full PSL; an unknown TLD falls back to the PSL default rule "*" (one label).
PSL_SUBSET = {"com", "net", "org", "example", "test", "co.uk", "org.uk", "com.au"}


class NormError(ValueError):
    pass


def norm_phone(v: str) -> str:
    v = unicodedata.normalize("NFKC", v).strip()
    v = re.split(r"(?i)\s*(?:ext\.?|x|#)\s*\d+\s*$", v)[0]
    plus = v.startswith("+")
    digits = re.sub(r"\D", "", v)
    if not plus:
        if len(digits) == 10:  # v0 default region: NANP
            digits = "1" + digits
        elif not (len(digits) == 11 and digits.startswith("1")):
            raise NormError("phone without + is not a NANP number")
    if not 8 <= len(digits) <= 15:
        raise NormError("E.164 allows 8..15 digits")
    return "+" + digits


def norm_email(v: str) -> str:
    v = unicodedata.normalize("NFC", v.strip()).lower()
    if v.count("@") != 1 or v.startswith("@") or v.endswith("@"):
        raise NormError("not an email address")
    return v


def norm_domain(v: str) -> str:
    v = unicodedata.normalize("NFC", v.strip()).lower()
    v = re.sub(r"^[a-z][a-z0-9+.-]*://", "", v)
    v = re.split(r"[/?#]", v, maxsplit=1)[0]
    v = v.rsplit("@", 1)[-1]
    v = re.sub(r":\d+$", "", v).rstrip(".")
    try:
        v = v.encode("idna").decode("ascii").encode("ascii").decode("idna")
    except UnicodeError as e:
        raise NormError(f"IDNA: {e}") from e
    labels = v.split(".")
    if len(labels) < 2 or not all(labels):
        raise NormError("not a domain")
    for n in (3, 2, 1):
        if len(labels) > n and ".".join(labels[-n:]) in PSL_SUBSET:
            return ".".join(labels[-n - 1:])
    return ".".join(labels[-2:])


def norm_name(v: str) -> str:
    v = unicodedata.normalize("NFC", v).casefold()
    v = "".join(" " if unicodedata.category(c).startswith("P") else c for c in v)
    toks = v.split()
    if toks and toks[0] == "the":
        toks = toks[1:]
    while toks and toks[-1] in LEGAL_FORMS:
        toks = toks[:-1]
    if not toks:
        raise NormError("empty name")
    return " ".join(toks)


def norm_payee(v: str) -> str:
    if "@" in v:
        return norm_email(v)
    if re.fullmatch(r"\s*\+?[\d\s().-]{7,}\s*", v):
        return norm_phone(v)
    return norm_name(v)


def normalize(kind: str, v: str) -> str:
    if kind == "phone":
        return norm_phone(v)
    if kind == "email":
        return norm_email(v)
    if kind == "domain":
        return norm_domain(v)
    if kind == "name":
        return norm_name(v)
    if kind == "payee":
        return norm_payee(v)
    if kind == "relay_address":
        return unicodedata.normalize("NFC", v.strip()).lower()
    if kind == "profile_id":
        out = unicodedata.normalize("NFC", v.strip())
        if not out:
            raise NormError("empty profile id")
        return out
    raise NormError(f"unknown identifier kind {kind}")


def deal_key(store_secret: bytes, deal_id: str) -> bytes:
    return hmac.new(store_secret, b"x-deal-v0/deal-key\x00" + deal_id.encode("utf-8"), hashlib.sha256).digest()


def fingerprint(dkey: bytes, kind: str, raw: str) -> str:
    msg = b"x-deal-v0/fp\x00" + kind.encode() + b"\x00" + normalize(kind, raw).encode("utf-8")
    return hmac.new(dkey, msg, hashlib.sha256).hexdigest()


def commitment(nonce_hex: str, text: str) -> str:
    """Salted content commitment: SHA-256 over JCS({"nonce": <64 hex>, "text": <text>})."""
    return record_digest({"nonce": nonce_hex, "text": text})


# ---------------------------------------------------------------------------
# Stages
# ---------------------------------------------------------------------------

class StageError(Exception):
    def __init__(self, stage, msg):
        super().__init__(f"[{stage}] {msg}")
        self.stage = stage


# Schema patterns read as Go's validator reads them (RE2; evidencebook#548):
# jsonschema compiles a pattern as a Python regular expression, whose "$" also
# matches before a final newline and whose "\s" takes "\v" and Unicode white
# space. A copy of deal/python/actionstate_deal/re2.py's rewrite, since this
# checker stands alone.
_RE2_SPACE = "\\t\\n\\f\\r "


def _re2(p):
    r"""A schema pattern as RE2 reads it: \d, \w and \b in ASCII, \s as
    RE2's white space, and a final $ at the very end of the text."""
    out, i, in_class = [], 0, False
    while i < len(p):
        c = p[i]
        if c == "\\" and i + 1 < len(p):
            e = p[i + 1]
            if e in "sS":
                if in_class:
                    if e == "S":
                        raise ValueError(f"schema pattern {p!r}: \\S inside a class")
                    out.append(_RE2_SPACE)
                else:
                    out.append(f"[{_RE2_SPACE}]" if e == "s" else f"[^{_RE2_SPACE}]")
            else:
                out.append(p[i:i + 2])
            i += 2
            continue
        if c == "[" and not in_class:
            in_class = True
        elif c == "]" and in_class:
            in_class = False
        out.append(c)
        i += 1
    s = "".join(out)
    if s.endswith("$") and not s.endswith("\\$"):
        s = s[:-1] + "\\Z"
    return "(?a)" + s


def go_patterns(v):
    """A schema with each pattern read as Go's validator reads it."""
    if isinstance(v, dict):
        out = {k: go_patterns(e) for k, e in v.items()}
        if isinstance(out.get("pattern"), str):
            out["pattern"] = _re2(out["pattern"])
        return out
    if isinstance(v, list):
        return [go_patterns(e) for e in v]
    return v


_SCHEMA = None
_VALIDATOR = None
SCHEMA_MODE = "unknown"
# Negative vectors the fallback cannot judge: their expected stage is `schema`, which
# only jsonschema runs. Listed by name so a reduced run shows its coverage gap.
SKIPPED_NEEDS_JSONSCHEMA = []


def _validator():
    global _SCHEMA, _VALIDATOR, SCHEMA_MODE
    if _SCHEMA is None:
        _SCHEMA = json.loads(SCHEMA_PATH.read_text())
        try:
            import jsonschema  # noqa: F401
            from jsonschema import Draft202012Validator
            _VALIDATOR = Draft202012Validator(go_patterns(_SCHEMA))
            SCHEMA_MODE = "jsonschema (Draft 2020-12)"
        except ImportError:
            _VALIDATOR = None
            SCHEMA_MODE = "fallback (jsonschema not installed: reduced structural check)"
    return _VALIDATOR


def is_typed(rec):
    return isinstance(rec, dict) and isinstance(rec.get("type"), str) and "x-deal-v0" not in rec


def record_type_of(rec):
    return rec["type"] if is_typed(rec) else rec["x-deal-v0"]["record_type"]


def typed_view(rec):
    """A typed record as the section 6 rules read it: its header as a block,
    and its body under the names those rules use (an evaluation's disposition
    as result and findings as differences, an approval's authority as its
    approver, an outcome's attempted action as unchecked). Digests are always
    computed over the record itself, never over this view."""
    t = rec["type"]
    body = dict(rec["body"])
    blk = {"profile": t, "canonicalization": rec["canonicalization"], "deal_id": rec["chain_id"],
           "record_type": TYPED_TYPES[t], "seq": rec["seq"], "at": rec["at"], "typed": t}
    if "prev" in rec:
        blk["prev"] = _ref(rec["prev"]["digest"])
    if "chain_root" in rec:
        blk["baseline_ref"] = _ref(rec["chain_root"]["digest"])
    if "refs" in rec:
        blk["refs"] = [{"rel": r["rel"], **_ref(r["digest"])} for r in rec["refs"]]
    if "counterparty" in body:
        blk["counterparty"] = body.pop("counterparty")
    if t == "action-evaluation/v0":
        body["result"] = {"DO": "pass", "ASK": "pause", "DENY": "deny"}[body["disposition"]]
        body["differences"] = body["findings"]
        if "rendering_commitment" in body:
            body["card_commitment"] = body["rendering_commitment"]
    elif t == "action-approval/v0":
        a = body["authority"]
        if a in ("user_approval", "card_answer"):
            body["approver"] = {"user_approval": "user", "card_answer": "agent_card"}[a]
        else:
            blk["record_type"] = a  # platform_approval, policy_change, one_shot_override
    elif t == "action-outcome/v0":
        body["differences"] = body["findings"]
        if "attempted" in body:
            body["unchecked"] = body["attempted"]
    return {"x-deal-v0": blk, "body": body}


def stage_canonicalization(rec):
    blk = rec if is_typed(rec) else (rec.get("x-deal-v0") if isinstance(rec, dict) else None)
    if not isinstance(blk, dict):
        raise StageError("canonicalization", "no x-deal-v0 block")
    c = blk.get("canonicalization")
    if c != "jcs":
        raise StageError("canonicalization", f"canonicalization must be exactly \"jcs\" (got {c!r}); fail closed")
    try:
        jcs(rec)
    except JCSError as e:
        raise StageError("canonicalization", f"not JCS-serializable: {e}") from e
    _no_floats(rec)


def _no_floats(v, path="$"):
    if isinstance(v, float):
        raise StageError("canonicalization", f"floating-point value at {path}; money is integer minor units")
    if isinstance(v, dict):
        for k, x in v.items():
            _no_floats(x, f"{path}.{k}")
    elif isinstance(v, list):
        for i, x in enumerate(v):
            _no_floats(x, f"{path}[{i}]")


_TYPED_VALIDATORS = {}


def _typed_validator(type_name):
    if type_name not in _TYPED_VALIDATORS:
        try:
            from jsonschema import Draft202012Validator
            from referencing import Registry, Resource
        except ImportError:
            _TYPED_VALIDATORS[type_name] = None
            return None
        registry = Registry()
        for p in RECORDS_DIR.glob("*.schema.json"):
            doc = go_patterns(json.loads(p.read_text()))
            registry = registry.with_resource(doc["$id"], Resource.from_contents(doc))
        doc = go_patterns(json.loads((RECORDS_DIR / (type_name.replace("/", "-") + ".schema.json")).read_text()))
        _TYPED_VALIDATORS[type_name] = Draft202012Validator(doc, registry=registry)
    return _TYPED_VALIDATORS[type_name]


def stage_schema(rec):
    if is_typed(rec):
        if rec["type"] not in TYPED_TYPES:
            raise StageError("schema", f"type: {rec['type']!r} is not a typed action record")
        val = _typed_validator(rec["type"])
        if val is not None:
            errs = sorted(val.iter_errors(rec), key=lambda e: list(e.absolute_path))
            if errs:
                e = errs[0]
                raise StageError("schema", f"{'/'.join(map(str, e.absolute_path)) or '$'}: {e.message[:200]}")
            return
        for k in ("type", "canonicalization", "chain_id", "seq", "at", "prev", "chain_root", "body"):
            if k not in rec:
                raise StageError("schema", f"{k} is required")
        return
    val = _validator()
    if val is not None:
        errs = sorted(val.iter_errors(rec), key=lambda e: list(e.absolute_path))
        if errs:
            e = errs[0]
            raise StageError("schema", f"{'/'.join(map(str, e.absolute_path)) or '$'}: {e.message[:200]}")
        return
    # Fallback: the parts of the schema the chain stage depends on.
    if not {"x-deal-v0", "body"} <= set(rec) <= {"x-deal-v0", "body", "counterparty_class"}:
        raise StageError("schema", "record members must be x-deal-v0 and body, and optionally counterparty_class")
    blk = rec["x-deal-v0"]
    for k in ("profile", "canonicalization", "deal_id", "record_type", "seq", "at"):
        if k not in blk:
            raise StageError("schema", f"x-deal-v0.{k} is required")
    if blk["record_type"] not in RECORD_TYPES:
        raise StageError("schema", f"x-deal-v0/record_type: {blk['record_type']!r} is not one of {RECORD_TYPES}")
    if not isinstance(blk["seq"], int) or blk["seq"] < 1:
        raise StageError("schema", "seq must be an integer >= 1")
    if not re.fullmatch(r"(deal|sale)-[0-9a-f]{16,64}", str(blk["deal_id"])):
        raise StageError("schema", "deal_id pattern")
    body = rec.get("body")
    if blk["record_type"] == "baseline" and isinstance(body, dict) and "skill" in body:
        sk = body["skill"]
        if not isinstance(sk, dict) or set(sk) != {"skill_md_digest", "other_copies"} or not re.fullmatch(
            r"[0-9a-f]{64}", str(sk.get("skill_md_digest", ""))
        ) or not isinstance(sk.get("other_copies"), int) or sk["other_copies"] < 0:
            raise StageError("schema", "body/skill must be {skill_md_digest: 64 hex, other_copies: integer >= 0}")
    if "producer" in blk:
        prod = blk["producer"]
        if not isinstance(prod, dict) or set(prod) != {"name", "version", "commit"} or not all(
            isinstance(prod[k], str) and 1 <= len(prod[k]) <= 64 for k in prod
        ):
            raise StageError("schema", "x-deal-v0/producer must be {name, version, commit}: non-empty strings")


_EXEMPT = re.compile(r"^([0-9a-f]{16,}|(deal|sale)-[0-9a-f]+|\d{4}-\d{2}-\d{2}(T\d{2}:\d{2}:\d{2}Z)?|"
                     r"[a-z0-9-]+/[a-z0-9-]+/\d+\.\d+\.\d+)$")
_PHONE = re.compile(r"\+?\(?\d[\d\s().-]{6,}\d")
# A prefixed hex digest; only sha256 with exactly 64 hex digits is hidden from the phone scan.
_DIGEST = re.compile(r"sha256[-:][0-9A-Fa-f]+")
_EMAIL = re.compile(r"[^\s@]+@[^\s@]+\.[^\s@]+")
# A model reference's "@revision/path/file.ext" is hidden from the email scan (PROFILE.md section 8).
_AT_TOKEN = re.compile(r"@[^\s@]+")
_REVISION = re.compile(r"[A-Za-z0-9_-]+")
_SEGMENT = re.compile(r"[A-Za-z0-9._-]+")


def _is_model_ref(token):
    """token is "@" and a run: a revision, then "/" and non-empty segments, the last with a dot between
    text. Split by "/" rather than one pattern, which backtracks quadratically on long segments."""
    parts = token[1:].split("/")
    return len(parts) >= 2 and _REVISION.fullmatch(parts[0]) is not None and all(_SEGMENT.fullmatch(p) for p in parts[1:]) and "." in parts[-1][1:-1]



def _strings(v, path="$"):
    if isinstance(v, str):
        yield path, v
    elif isinstance(v, dict):
        for k, x in v.items():
            yield f"{path}.<key>", k
            # A name holding "." or "[" is bracketed, so it never reads as the path of a nested member.
            yield from _strings(x, f'{path}["{k}"]' if "." in k or "[" in k else f"{path}.{k}")
    elif isinstance(v, list):
        for i, x in enumerate(v):
            yield from _strings(x, f"{path}[{i}]")


def _hide_model_refs(s):
    return _AT_TOKEN.sub(lambda m: "_" if _is_model_ref(m.group()) else m.group(), s)


# A build's own version, and the other payment system's reference: a run of digits there is no phone number
# (actionstate#4158). A path is matched whole, so a member of the same name elsewhere is scanned as free text.
_VERSION_PATHS = frozenset({"$.x-deal-v0.producer.version", "$.x-deal-v1.producer.version", "$.producer.version", "$.block.producer.version"})
_PAYMENT_REF_PATHS = frozenset({"$.body.payment_ref", "$.settlement.payment_ref.value"})
# An identifier is one token; a telephone URI, or "tel" set straight before digits, is not one.
_TELEPHONE = re.compile(r"[Tt][Ee][Ll][._:/#-]?[0-9]")
_TOKEN = re.compile(r"[A-Za-z0-9._:/#-]+")


def _is_identifier_at(path, s):
    """Whether the phone test is not run over s: a build's version, or a payment reference that is plainly an
    identifier, letters and digits mixed. Digits alone there are tested as anywhere else."""
    if path in _VERSION_PATHS:
        return True
    return (path in _PAYMENT_REF_PATHS and _TOKEN.fullmatch(s) is not None and re.search(r"[A-Za-z]", s) is not None
            and re.search(r"[0-9]", s) is not None and _TELEPHONE.match(s) is None)


# A shop's refund and return sentences (actionstate#4323): in this one member
# a phone number, an email address and any word pass, within the limit; the
# person's own known values are refused there as anywhere.
_SHOP_TERMS = "$.body.terms.conditions.refund_terms"
_MAX_SHOP_TERMS = 2000


def stage_personal_data(rec, local_store_values=()):
    local_store_values = list(local_store_values)  # read once per string below
    for path, s in _strings(rec):
        shop = path == _SHOP_TERMS
        if shop and len(s) > _MAX_SHOP_TERMS:
            raise StageError("personal_data", f"refund terms longer than {_MAX_SHOP_TERMS} characters at {path}")
        if not shop and _EXEMPT.match(s):
            continue
        # Digits inside a sha256 digest are not a phone number: each one becomes "_".
        unhashed = _DIGEST.sub(lambda m: "_" * len(m.group()) if len(m.group()) == len("sha256:") + 64
                               and m.group() == m.group().lower() else m.group(), s)
        # A phone match wholly inside a model reference's "@revision/path/file.ext" is digits of a revision
        # or file name (PROFILE.md section 8); one that starts before the "@" or runs past it is not.
        refs = [m.span() for m in _AT_TOKEN.finditer(s) if _is_model_ref(m.group())]
        nxt = 0
        phones = () if shop or _is_identifier_at(path, s) else _PHONE.finditer(unhashed)
        for m in phones:
            while nxt < len(refs) and refs[nxt][1] < m.end():
                nxt += 1
            if nxt < len(refs) and refs[nxt][0] <= m.start() and m.end() <= refs[nxt][1]:
                continue
            # A match that is only ISO dates set apart by white space ("2 nights from 2026-12-10")
            # is not a phone number; a digit run, sign or bracket glued to a date keeps it one.
            if all(re.fullmatch(r"\(?\d{4}-\d{2}-\d{2}", t) for t in m.group().split()):
                continue
            if len(re.sub(r"\D", "", m.group())) >= 7:
                raise StageError("personal_data", f"raw phone number at {path}")
        if not shop and _EMAIL.search(_hide_model_refs(s)):
            raise StageError("personal_data", f"raw email address at {path}")
        low = s.casefold()
        for raw in local_store_values:
            if raw and raw.casefold() in low:
                raise StageError("personal_data", f"raw local-store identifier at {path}")


# Words that label or grade a counterparty. The profile never carries them.
_BANNED = {"scam", "scams", "scammer", "scammers", "scammy", "fraud", "frauds", "fraudster",
           "fraudulent", "score", "scores", "scored", "scoring", "rating", "ratings",
           "reputation", "reputational", "blacklist", "blacklisted", "blocklist", "trustworthiness"}


def stage_wording(rec):
    for path, s in _strings(rec):
        if path == _SHOP_TERMS:
            continue
        for tok in re.split(r"[^a-z]+", s.lower()):
            if tok in _BANNED:
                raise StageError("wording", f"prohibited word {tok!r} at {path}")


def _ref(d):
    return {"type": "deal-record", "digest_alg": "SHA-256", "digest": d}


def check_handover(rec, party_role):
    """terms.handover (section 6, rule 14) on one record, read as the section 6
    rules read it: a member of HANDOVERS (a typed record's terms are open, so
    this is where it is checked), on a deal where the user sells, and only in
    the terms of an offer or commit check, a baseline or a sale; a later
    intent's own asked and terms never. Returns the failure, or None."""
    t, body = rec["x-deal-v0"]["record_type"], rec["body"]
    intent = body.get("intent") if isinstance(body.get("intent"), dict) else {}
    # Only an offer or commit check, the baseline and a sale's root may state it.
    stated_here = t in ("baseline", "sale") or (t == "check" and body.get("action") in ("offer", "commit"))
    places = [(stated_here, body.get("terms")), (False, intent.get("asked"))]
    if t == "intent":
        # A later intent keeps what the user asked in its own body.
        places = [(False, body.get("asked")), (False, body.get("terms"))]
    elif t in ("detail_change", "outcome"):
        places = [(False, body.get("terms")), (False, body.get("delivered"))]
    for allowed_here, terms in places:
        if not isinstance(terms, dict) or "handover" not in terms:
            continue
        if terms["handover"] not in HANDOVERS:
            return "terms.handover is in_person or shipped"
        if party_role != "seller":
            return "terms.handover is a seller's term: a deal where the user buys states none"
        if not allowed_here:
            return "terms.handover goes on an offer or commit check or the opening, and nowhere else"
    return None


def check_sale_chain(records):
    """A sale's own log (section 6, rule 10): its root, its one task authority, then
    its thread registrations, their openings and its cuts, a listing post's check,
    evaluation, approval and action (rule 15), and at most one sale_close, after which
    only cuts follow. Raises StageError('chain')."""
    def fail(i, msg):
        raise StageError("chain", f"seq position {i + 1}: {msg}")

    if len(records) < 2:
        fail(min(len(records), 2) - 1 if records else 0, "a sale's log holds its root and its one task authority, then its thread registrations")
    root, ta = records[0], records[1]
    blk = root["x-deal-v0"]
    if blk["seq"] != 1:
        fail(0, "a sale's root is the first record of its log")
    if root["body"]["intent"].get("party_role") != "seller":
        fail(0, "a sale is made by the seller (party_role seller)")
    if (why := check_handover(root, "seller")) is not None:
        fail(0, why)
    if not is_typed(ta) or ta["type"] != "task-authority/v0":
        fail(1, "a sale's root is followed by its task authority (task-authority/v0)")
    d0 = record_digest(root)
    if ta["seq"] != 2 or ta.get("prev", {}).get("digest") != d0 or ta.get("chain_root", {}).get("digest") != d0 \
            or ta["chain_id"] != blk["deal_id"]:
        fail(1, "the sale's task authority follows its root in the same log")
    if [(r["rel"], r["digest"]) for r in ta.get("refs", [])] != [("source", d0)]:
        fail(1, "the sale's task authority names the sale's root as its source, and nothing else")
    if "sale_authority_commitment" in ta["body"]:
        fail(1, "a sale's own task authority names no other sale")
    if root["body"]["intent"].get("bounds_commitment") is not None and "bounds_commitment" not in ta["body"]:
        fail(1, "the sale's task authority carries the floor its root states")
    sale_ta = record_digest(ta)
    prev, at = sale_ta, ta["at"]
    digests = [record_digest(r) for r in records]
    registrations, opened, closed = set(), set(), False
    # A listing post (rule 15): every post check asks, and only the user's own
    # approval, first and unused, of the latest post check authorizes the act.
    kind_at, first_answer, used, stale = {}, {}, set(), set()
    latest_verdict, latest_check = None, None
    # A listing taken down (rule 15): a platform's live post is its latest post act
    # not yet taken down; platform_of reads a post's platform from its own check.
    check_of, live_post, platform_of = {}, {}, {}
    for i in range(2, len(records)):
        r = records[i]
        if is_typed(r):
            view = typed_view(r)
            b, body = view["x-deal-v0"], view["body"]
            t = "post_" + b["record_type"]
        else:
            b, body = r["x-deal-v0"], r["body"]
            t = b["record_type"]
        if t not in ("thread", "thread_opened", "sale_cut", "sale_close", "sale_unpost", "post_check", "post_verdict", "post_approval", "post_action"):
            fail(i, "after its task authority, a sale's log holds only thread registrations, their openings, cuts, its close, "
                    "a listing post's check, evaluation, approval and action, and a listing's takedown")
        if closed and t != "sale_cut":
            fail(i, "after a sale's close, its log holds only cuts")
        closed = closed or t == "sale_close"
        if b["seq"] != i + 1 or b["deal_id"] != blk["deal_id"] or b.get("prev") != _ref(prev) \
                or b.get("baseline_ref") != _ref(d0) or b["at"] < at:
            fail(i, "a sale's record follows its previous record in the same log")
        kind_at[i] = t

        def ref_to(rel, kind):
            js = [x for x in b.get("refs", []) if x["rel"] == rel]
            others = [x for x in b.get("refs", []) if x["rel"] != rel]
            j = digests.index(js[0]["digest"]) if len(js) == 1 and js[0]["digest"] in digests[:i] else None
            if others or j is None or kind_at.get(j) != kind:
                fail(i, f"a post's {t[5:]} names exactly one earlier {kind[5:]} of this sale ({rel})")
            return j

        if t == "post_check":
            if body.get("action") != "post":
                fail(i, "a sale's own log checks only a listing post (action post)")
            if body.get("task_authority_ref", {}).get("digest") != sale_ta:
                fail(i, "a post check names the sale's one task authority")
            # A newer proposal supersedes every earlier post check: no answer
            # sealed after it covers an earlier one (capsulectl's approvalChanged).
            latest_verdict, latest_check = None, i
        elif t == "post_verdict":
            j = ref_to("checks", "post_check")
            if j != latest_check:
                fail(i, "a post's evaluation evaluates the post proposal sealed right before it, never an earlier one")
            if body["result"] != "pause":
                fail(i, "every post check asks: its evaluation is ASK")
            if body.get("proposed_action_digest") != digests[j] or body.get("task_authority_ref", {}).get("digest") != sale_ta:
                fail(i, "a post's evaluation names its check and the sale's one task authority")
            if body.get("rules_status") != "not_applicable" or "rules_checks" in body:
                fail(i, "no rules checker runs on a post: its evaluation says rules_status not_applicable")
            latest_verdict = i
            check_of[i] = j
        elif t == "post_approval":
            j = ref_to("approves", "post_verdict")
            # What the user was shown is what the post check rendered, as on a
            # thread: the same rendering commitment, required on their own answer.
            shown = r["body"].get("rendering_commitment")
            if (body.get("approver") == "user" and shown is None) or \
                    (shown is not None and shown != records[j]["body"].get("rendering_commitment")):
                fail(i, "what was shown (rendering_commitment) is not the card the post check rendered")
            if j != latest_verdict:
                stale.add(i)
            first_answer.setdefault(j, i)
        elif t == "post_action":
            if body.get("action") != "post":
                fail(i, "a sale's own log takes only the post act")
            ja = ref_to("authorized_by", "post_approval")
            ab = typed_view(records[ja])["body"]
            jv = digests.index(records[ja]["refs"][0]["digest"])
            if ab.get("approver") != "user" or not ab.get("proceed"):
                fail(i, "only the user's own approval, in their words, authorizes a post: an answer without the user's words does not")
            if ja in stale or jv != latest_verdict:
                fail(i, "a newer post check superseded the one this post rests on: show the user the newer card and post only after their yes")
            if first_answer.get(jv) != ja or ja in used:
                fail(i, "a post rests on the first answer to its check, and an approval posts once")
            used.add(ja)
            platform_of[i] = records[check_of[jv]]["body"]["posting"]["platform"]
            live_post[platform_of[i]] = i
            if b["at"] > records[jv]["body"]["valid_until"]:
                fail(i, f"the post check was valid until {records[jv]['body']['valid_until']}: a post after that needs a new check")
            if body.get("evaluation_ref", {}).get("digest") != digests[jv]:
                fail(i, "evaluation_ref is the post's evaluation")
            if [(e["type"], e["ref"]["digest"]) for e in body.get("authority_basis", [])] != \
                    [("task_authority", sale_ta), ("user_approval", digests[ja])]:
                fail(i, "a post's authority_basis is the sale's task authority, then the user's approval")
        elif t == "sale_unpost":
            j = ref_to("unposts", "post_action")
            if platform_of.get(j) != body["platform"] or live_post.get(body["platform"]) != j:
                fail(i, "a listing's takedown names the live post of its platform: that platform's latest post, not already taken down")
            del live_post[body["platform"]]
        elif t == "thread_opened":
            reg = b["refs"][0]["digest"]
            if reg not in registrations or reg in opened:
                fail(i, "a thread's opening names an earlier registration of this sale, once")
            opened.add(reg)
        elif t == "sale_cut":
            heads = [h["registration"]["digest"] for h in r["body"]["thread_heads"]]
            if len(set(heads)) != len(heads) or not set(heads) <= opened:
                fail(i, "a sale cut names each opened thread at most once, and only opened threads")
        prev, at = digests[i], b["at"]
        if t == "thread":
            registrations.add(prev)


def is_sale_log(records):
    return bool(records) and not is_typed(records[0]) and records[0]["x-deal-v0"]["record_type"] == "sale"


def sale_listings(sale):
    """The sale's post acts and takedowns, in log order: (at, platform, classes), each
    post read from the post check its approval answers, and a takedown (sale_unpost) as
    (at, platform, None) (section 8, listing_classes)."""
    digests = [record_digest(r) for r in sale]
    out = []
    for r in sale:
        if not is_typed(r) and r["x-deal-v0"]["record_type"] == "sale_unpost":
            out.append((r["x-deal-v0"]["at"], r["body"]["platform"], None))
            continue
        if not is_typed(r) or r["type"] != "action-record/v0" or r["body"].get("action") != "post":
            continue
        approval = sale[digests.index(r["refs"][0]["digest"])]
        verdict = sale[digests.index(approval["refs"][0]["digest"])]
        check = sale[digests.index(verdict["refs"][0]["digest"])]
        p = check["body"]["posting"]
        out.append((r["at"], p["platform"], p["classes"]))
    return out


def listing_classes_report(sale, thread):
    """Recompute each listing_classes a sale's thread sealed, from the sale's log
    (section 8): the intersection over the latest post act per platform before the
    check, by sealed at. Two logs have no ordering reference finer than at: a post act
    in the same second as the check, or a copy of the sale's log with no record after
    the check (it may not hold every post act before it), leave the value not
    independently established, never a match or a mismatch. Yields (seq, status,
    sealed, recomputed); status is match, mismatch or not_established. A thread that
    is not this sale's yields nothing."""
    regs = {record_digest(r) for r in sale if not is_typed(r) and r["x-deal-v0"]["record_type"] == "thread"}
    ta = thread[1] if len(thread) > 1 and is_typed(thread[1]) else None
    if ta is None or not any(x["rel"] == "registration" and x["digest"] in regs for x in ta.get("refs", [])):
        return
    posts = sale_listings(sale)
    last_at = max(r["x-deal-v0"]["at"] if not is_typed(r) else r["at"] for r in sale)
    for r in thread:
        if not is_typed(r) or r["type"] != "proposed-action/v0" or r["body"].get("action") not in ("offer", "commit"):
            continue
        sealed, at = r["body"].get("listing_classes"), r["at"]
        if any(p_at == at for p_at, _, _ in posts) or last_at <= at:
            yield r["seq"], "not_established", sealed, None
            continue
        latest = {}
        for p_at, platform, classes in posts:
            if p_at < at:
                if classes is None:
                    latest.pop(platform, None)
                else:
                    latest[platform] = classes
        want = None
        if latest:
            sets = [set(c) for c in latest.values()]
            want = sorted(set.intersection(*sets))
        yield r["seq"], "match" if sealed == want else "mismatch", sealed, want


def listing_classes_selftest() -> list[str]:
    """listing_classes recomputed over a sale's log with takedowns (section 8): a taken-down
    listing stops counting, a later post makes its platform count again, no live listing
    leaves the value absent, and a takedown in the check's second leaves it not established.
    Returns the failures. The records are minimal stand-ins: the recomputation reads only
    each post's check (by refs), the takedowns, the thread registrations and the times."""
    def sale_post(platform, classes, at):
        chk = {"type": "proposed-action/v0", "at": at, "body": {"posting": {"platform": platform, "classes": classes}}}
        ev = {"type": "action-evaluation/v0", "at": at, "refs": [{"rel": "checks", "digest": record_digest(chk)}]}
        ap = {"type": "action-approval/v0", "at": at, "refs": [{"rel": "approves", "digest": record_digest(ev)}]}
        act = {"type": "action-record/v0", "at": at, "body": {"action": "post"},
               "refs": [{"rel": "authorized_by", "digest": record_digest(ap)}]}
        return [chk, ev, ap, act]

    def unpost(platform, at):
        return {"x-deal-v0": {"record_type": "sale_unpost", "at": at}, "body": {"platform": platform}}

    reg = {"x-deal-v0": {"record_type": "thread", "at": "2026-10-06T08:00:00Z"}, "body": {}}
    tail = {"x-deal-v0": {"record_type": "sale_cut", "at": "2026-10-06T09:00:00Z"}, "body": {}}
    sale_root = {"x-deal-v0": {"record_type": "sale", "at": "2026-10-06T08:00:00Z"}, "body": {}}
    ta = {"type": "task-authority/v0", "at": "2026-10-06T08:00:00Z", "refs": [{"rel": "registration", "digest": record_digest(reg)}]}

    def offer(at, sealed):
        body = {"action": "offer"}
        if sealed is not None:
            body["listing_classes"] = sealed
        return {"type": "proposed-action/v0", "seq": 3, "at": at, "body": body}

    two = sale_post("marketplace.example", ["condition", "price"], "2026-10-06T08:01:00Z") + \
        sale_post("other.example", ["condition"], "2026-10-06T08:02:00Z")
    cases = [
        ("both live", two, "2026-10-06T08:10:00Z", ["condition"], "match"),
        ("one taken down", two + [unpost("other.example", "2026-10-06T08:03:00Z")], "2026-10-06T08:10:00Z",
         ["condition", "price"], "match"),
        ("a taken-down listing still counted", two + [unpost("other.example", "2026-10-06T08:03:00Z")],
         "2026-10-06T08:10:00Z", ["condition"], "mismatch"),
        ("all taken down", two + [unpost("other.example", "2026-10-06T08:03:00Z"), unpost("marketplace.example", "2026-10-06T08:04:00Z")],
         "2026-10-06T08:10:00Z", None, "match"),
        ("all taken down, value sealed anyway", two + [unpost("other.example", "2026-10-06T08:03:00Z"),
                                                       unpost("marketplace.example", "2026-10-06T08:04:00Z")],
         "2026-10-06T08:10:00Z", [], "mismatch"),
        ("posted again", two + [unpost("other.example", "2026-10-06T08:03:00Z")]
         + sale_post("other.example", ["price"], "2026-10-06T08:05:00Z"), "2026-10-06T08:10:00Z", ["price"], "match"),
        ("takedown after the check", two + [unpost("other.example", "2026-10-06T08:30:00Z")], "2026-10-06T08:10:00Z",
         ["condition"], "match"),
        ("takedown in the check's second", two + [unpost("other.example", "2026-10-06T08:10:00Z")], "2026-10-06T08:10:00Z",
         ["condition"], "not_established"),
    ]
    fails = []
    for name, events, at, sealed, want in cases:
        sale = [sale_root, ta, reg] + events + [tail]
        thread = [{"type": "baseline"}, ta, offer(at, sealed)]
        got = [status for _, status, _, _ in listing_classes_report(sale, thread)]
        if got != [want]:
            fails.append(f"{name}: {got} != {[want]}")
    return fails


def _under_rule12(views):
    """A deal whose baseline intent says the user sells and orders representations."""
    if not views or views[0]["x-deal-v0"].get("record_type") != "baseline":
        return False
    intent = (views[0].get("body") or {}).get("intent") or {}
    return intent.get("party_role") == "seller" and intent.get("ordered_representations") is not None


def _claim_carries_verdict(body):
    return "authority_basis" in body or "unchecked" in body


def counterparty_withheld(records):
    """Section 6 rule 12 "Copies": the positions (0-based) of the records a
    counterparty copy of a deal under rule 12 withholds, by kind and uniformly,
    never by a record's result or answer (evidencebook#607, #613): every
    claim_authority, represent or share check, evaluation, answer to a check
    (user_approval, card_answer), unchecked_action outcome, telling (a
    disclosure, or an action-record/v0 that discloses) and close, and every
    agent claim carrying its own verdict. The rule 12 part only: other copy
    rules withhold more. Empty for any other deal."""
    views = [typed_view(r) if is_typed(r) else r for r in records]
    if not _under_rule12(views):
        return []
    out = []
    for i, v in enumerate(views):
        b, body = v["x-deal-v0"], v.get("body") or {}
        t = b.get("record_type")
        if b.get("typed") == "action-approval/v0":
            withheld = body.get("authority") in ("user_approval", "card_answer")
        else:
            withheld = (t in ("claim_authority", "verdict", "close", "disclosure")
                        or (t == "check" and body.get("action") in ("represent", "share_contact", "share_credentials"))
                        or (t == "action" and "disclosed" in body)
                        or (t == "outcome" and body.get("status") == "unchecked_action")
                        or (t == "claim" and body.get("source_kind") == "agent" and _claim_carries_verdict(body)))
        if withheld:
            out.append(i)
    return out


def required_disclosed(records):
    """Section 6 rule 12 "Copies": the positions of the records a counterparty
    copy of a deal under rule 12 discloses: every agent claim sealed in the new
    shape (no verdict of its own), and the outcome each close refs when its
    status is not unchecked_action. Empty for any other deal."""
    views = [typed_view(r) if is_typed(r) else r for r in records]
    if not _under_rule12(views):
        return []
    by_digest = {record_digest(r): i for i, r in enumerate(records)}
    need = set()
    for i, v in enumerate(views):
        b, body = v["x-deal-v0"], v.get("body") or {}
        if b.get("record_type") == "claim" and body.get("source_kind") == "agent" and not _claim_carries_verdict(body):
            need.add(i)
        elif b.get("record_type") == "close":
            for r in b.get("refs") or []:
                j = by_digest.get(r.get("digest")) if r.get("rel") == "outcome" else None
                if j is not None and (views[j].get("body") or {}).get("status") != "unchecked_action":
                    need.add(j)
    return sorted(need)


def check_chain(records):
    """Profile section 6 rules over one deal, in seq order. Raises StageError('chain')."""
    def fail(i, msg):
        raise StageError("chain", f"seq position {i + 1}: {msg}")

    if records and not is_typed(records[0]) and records[0]["x-deal-v0"]["record_type"] == "sale":
        return check_sale_chain(records)

    digests = [record_digest(r) for r in records]
    by_digest = {d: i for i, d in enumerate(digests)}
    records = [typed_view(r) if is_typed(r) else r for r in records]
    # A chain sealed in the typed action records opens with the baseline and then
    # the user's task authority; its authority steps are typed records.
    typed_chain = len(records) > 1 and records[1]["x-deal-v0"].get("typed") == "task-authority/v0"
    task_idx = 1 if typed_chain else 0
    task_at_verdict, platform_for_verdict = {}, {}
    blk0 = records[0]["x-deal-v0"]
    if blk0["record_type"] != "baseline":
        fail(0, "the first record of a deal must be the baseline")
    allowed_rels = {"evidence": {"about", "confirms"}, "detail_change": {"source"}, "verdict": {"checks"},
                    "approval": {"approves"}, "action": {"authorized_by", "reverses", "source"}, "outcome": {"observes"},
                    "close": {"outcome"}, "disclosure": {"authorized_by"}, "claim": {"authorized_by"},
                    "task_authority": {"source", "approves", "registration"}, "platform_approval": set(), "policy_change": set(),
                    "check": {"supersedes", "source"}, "counterparty_acceptance": set(),
                    "counterparty_profile": {"about"}, "rules_verdict": {"confirms"}, "outcome_note": {"confirms"},
                    "claim_authority": {"about", "authorized_by"}}
    # The user's limits in force. Absent allowed = no restriction; present and
    # empty = nothing allowed. An intent may narrow them; only the user's
    # confirm_limits answer to an intent that asks for more puts a new version
    # in force (section 6).
    allowed = records[0]["body"]["intent"].get("allowed")
    max_total = records[0]["body"]["intent"].get("max_total_minor")
    # What the user's own words hand the agent to choose: a later intent
    # never widens it; a confirmation adds to it (capsule-cli#340).
    delegated = records[0]["body"]["intent"].get("delegated") or []
    options_shown = 0
    # The side of the deal the user is on: set when it opens (absent = buyer), never changed.
    party_role = records[0]["body"]["intent"].get("party_role", "buyer")
    if party_role == "seller" and not typed_chain:
        fail(0, "a deal where the user sells is sealed in the typed action records")
    # The floor in force, as the bounds_commitment that stated it: the floor itself is never in a
    # record, so it cannot be compared. After an intent states a new floor the producer applies it
    # only if it is higher, which this checker cannot see: the floor in force is then unknown
    # (bounds_known False) until a confirmation states it again.
    bounds, bounds_known = records[0]["body"]["intent"].get("bounds_commitment"), True
    # A seller's representations (section 6): a deal that opens with
    # ordered_representations follows the representation rules. Every agent
    # claim carries what authorized it, or unchecked; an ordered class needs no
    # approval; and no gated action goes ahead while an ordered class has no
    # authorized claim. A deal opened before carries none and keeps its rules.
    ordered = records[0]["body"]["intent"].get("ordered_representations") if party_role == "seller" else None
    rep_rules = ordered is not None
    stated = set()  # classes an authorized agent claim has stated
    # evidencebook#607: a representation sealed since the verdict moved off it
    # carries none, and its claim_authority directly follows it. pending_claim
    # is such a claim still waiting for it; once a deal holds a claim_authority
    # no later representation carries its own verdict.
    pending_claim = None
    claim_authority_seen = False

    def limits_in_force():
        out = {k: v for k, v in (("max_total_minor", max_total), ("allowed", allowed)) if v is not None}
        if delegated:
            out["delegated"] = delegated
        if bounds_known and bounds is not None:
            out["bounds_commitment"] = bounds
        return out

    def without_unknown_bounds(d):
        return d if bounds_known else {k: v for k, v in d.items() if k != "bounds_commitment"}
    confirmed_intents = set()
    used_approvals, verdict_for_check, profile_for_check = set(), set(), set()
    reversed_actions = set()
    first_answer = {}  # verdict index -> index of its first approval
    last_outcome = None
    unchecked = 0
    # A seller's offers: each later offer supersedes the one before, and only the
    # latest can be accepted. accepted is the index of the acceptance of the latest
    # offer, None until there is one.
    latest_offer, accepted = None, None
    closed_final = None  # index of the final close, once there is one
    rules_verdict_seen = False
    outcome_note_seen = False
    for i, rec in enumerate(records):
        b, body = rec["x-deal-v0"], rec["body"]
        t = b["record_type"]
        if b.get("typed") and not typed_chain:
            fail(i, "a typed record in a chain that did not open with a task authority")
        if pending_claim is not None and t != "claim_authority":
            fail(i, "a seller's representation is directly followed by its claim_authority")
        if t == "check" and "listing_classes" in body and "sale_authority_commitment" not in records[task_idx]["body"]:
            fail(i, "listing_classes is a rule input of a sale's thread only")
        if t in ("check", "action") and body.get("action") == "post":
            fail(i, "a post is a step of a sale's own log (section 6, rule 15), never of a deal's chain")
        if t == "verdict" and "rules_status" in body:
            fail(i, "rules_status not_applicable is a sale's post evaluation only: a deal's checks state their rules_checks")
        late_answer = t == "approval" and body.get("choice") == "confirm_limits" and not body.get("proceed")
        if typed_chain and not b.get("typed") and t in ("check", "verdict", "approval", "action", "outcome") and not late_answer:
            fail(i, f"in a chain of typed records a {t} step is a typed record")
        # A check that states its rule inputs version (section 8) carries the count that version
        # defines; one without it re-derives and verifies as before.
        if t == "check" and "rule_inputs_version" in body and not {"material_fields_changed", "material_fields_basis"} <= body.keys():
            fail(i, "a check that states rule_inputs_version carries material_fields_changed and material_fields_basis")
        if typed_chain and t == "disclosure" and body.get("authority") == "approval":
            fail(i, "in a chain of typed records an approved disclosure is an action-record/v0")
        if t == "one_shot_override":
            fail(i, "one_shot_override is reserved: no rule in this profile defines an override")
        confirms = [r for r in b.get("refs", []) if r["rel"] == "confirms"]
        if closed_final is not None:
            # Close is terminal: after it, only later evidence that confirms
            # that close (and commits to its digest) may follow; the party's one
            # rules_verdict and outcome_note are such records.
            if t not in ("evidence", "rules_verdict", "outcome_note") or len(confirms) != 1 or confirms[0]["digest"] != digests[closed_final]:
                fail(i, "record after a close whose outcome is final (completed, mismatch, not_selected or called_off; close is terminal): "
                        "only an evidence record or the rules_verdict that confirms that close may follow")
        elif confirms:
            fail(i, "a confirms ref names the deal's final close; this deal is not closed")
        if b["deal_id"] != blk0["deal_id"]:
            fail(i, "deal_id differs from the baseline's")
        if (why := check_handover(rec, party_role)) is not None:
            fail(i, why)
        if b["seq"] != i + 1:
            kind = "regression" if b["seq"] <= i else "gap"
            fail(i, f"seq {kind}: expected {i + 1}, got {b['seq']}")
        if i > 0:
            if t == "baseline":
                fail(i, "a deal has exactly one baseline")
            if b.get("prev") != _ref(digests[i - 1]):
                fail(i, "prev is not the digest of the previous record")
            if b.get("baseline_ref") != _ref(digests[0]):
                fail(i, "baseline_ref is not the digest of the baseline")
            if b["at"] < records[i - 1]["x-deal-v0"]["at"]:
                fail(i, "at is earlier than the previous record's")
        refs = b.get("refs", [])
        by_rel = {}
        registrations = 0
        for r in refs:
            if r["rel"] not in allowed_rels.get(t, set()):
                fail(i, f"rel {r['rel']!r} is not allowed on a {t} record")
            if r["rel"] == "registration":
                # A sale's thread names its registration, a record on the sale's
                # own log: checked with the sale's bundle, never in this chain.
                registrations += 1
                if registrations > 1 or "sale_authority_commitment" not in body:
                    fail(i, "only a sale's thread names a registration, and exactly one")
                continue
            j = by_digest.get(r["digest"])
            if j is None or j >= i:
                fail(i, f"ref {r['rel']} does not name an earlier record of this deal")
            by_rel.setdefault(r["rel"], []).append(j)

        if t == "message" and "sent_at" in body:
            # The platform's own time for the message: a real UTC time, never
            # later than when the message was noted.
            try:
                sent = datetime.datetime.strptime(body["sent_at"], "%Y-%m-%dT%H:%M:%SZ")
            except (TypeError, ValueError):
                fail(i, "a message's sent_at is not a valid UTC time")
            if sent > datetime.datetime.strptime(b["at"], "%Y-%m-%dT%H:%M:%SZ"):
                fail(i, "a message's sent_at is later than when it was noted (at)")

        def one(rel, types, required=True):
            js = by_rel.get(rel, [])
            if len(js) > 1 or (required and not js):
                fail(i, f"a {t} record carries exactly one {rel!r} ref" if required
                     else f"a {t} record carries at most one {rel!r} ref")
            if js and records[js[0]]["x-deal-v0"]["record_type"] not in types:
                fail(i, f"{rel!r} must point at a {' or '.join(types)} record")
            return js[0] if js else None

        def offer_check_of(k):
            """The check an authorizing record (a DO evaluation, or an approval of
            one) rests on."""
            if records[k]["x-deal-v0"]["record_type"] == "approval":
                k = by_digest[records[k]["x-deal-v0"]["refs"][0]["digest"]]
            return by_digest[records[k]["x-deal-v0"]["refs"][0]["digest"]]

        def seller_needs_acceptance(what):
            """A seller commits, or gives out a place, only for the latest offer the
            counterparty accepted, with no change of details since."""
            if latest_offer is None:
                fail(i, f"no offer is on record: a seller's {what} rests on an offer the other party accepted")
            if accepted is None:
                fail(i, f"the latest offer has no recorded acceptance: the {what} needs one")
            for k in range(accepted + 1, i):
                if changes_details(k):
                    fail(i, f"details changed after the other party accepted; the {what} needs the offer made and accepted again")
            if by_rel.get("source") != [accepted]:
                fail(i, f"a seller's {what} cites the acceptance it rests on (source)")

        def changes_details(k):
            """A record after which no earlier check covers a step: the
            counterparty's change of details, a message or evidence naming
            an identity, a new leg (an intent naming another counterparty),
            or a new pick (an intent naming an item, or the agent's chose)
            (section 6, rules 5 and 13)."""
            kb, kbody = records[k]["x-deal-v0"], records[k]["body"]
            t_k = kb["record_type"]
            identity = t_k in ("message", "evidence") and ("counterparty" in kb or "counterparty_facts" in kbody)
            leg = t_k == "intent" and "counterparty" in kb
            pick = (t_k == "intent" and ("move" in kbody and "item" in kbody.get("asked", {}) or "asked_option" in kbody or "asked_item_commitment" in kbody)) or \
                (t_k == "agent_move" and kbody.get("move") == "chose")
            return t_k == "detail_change" or identity or leg or pick

        def authorized_check(ja, action, what):
            """Section 6, rule 5: the approval proceeds, is unused, is the
            verdict's first answer, and its check is of this action with no
            change of details since. Returns the check."""
            appr = records[ja]
            if appr["body"]["choice"] == "confirm_limits":
                fail(i, "a limits confirmation authorizes no action or disclosure; the step needs its own check")
            if not appr["body"]["proceed"]:
                fail(i, "the referenced approval did not approve proceeding")
            if ja in used_approvals:
                fail(i, "an approval authorizes at most one action or disclosure")
            used_approvals.add(ja)
            jv = by_digest[appr["x-deal-v0"]["refs"][0]["digest"]]
            if first_answer.get(jv) != ja:
                fail(i, f"a{'n' if what == 'action' else ''} {what} is held to the verdict's first answer; a later answer needs a new check")
            jc = by_digest[records[jv]["x-deal-v0"]["refs"][0]["digest"]]
            chk = records[jc]
            if chk["body"]["action"] != action:
                fail(i, f"the {what} differs from the one checked")
            for k in range(jc + 1, i):
                if changes_details(k):
                    fail(i, f"details changed after the check; the {what} needs a new check")
            return chk

        def authorize_typed(jt, action, what):
            """Typed chains (section 9): a DO evaluation authorizes the step
            on the task authority alone; an ASK is answered only by the user's own
            approval (a card answer does not satisfy it). Returns (evaluation,
            approval or None, check)."""
            if records[jt]["x-deal-v0"]["record_type"] == "verdict":
                if records[jt]["body"]["result"] != "pass":
                    fail(i, "only a DO evaluation authorizes on its own; an ASK needs the user's own approval")
                if jt in used_approvals:
                    fail(i, f"an evaluation authorizes at most one action or disclosure")
                used_approvals.add(jt)
                jc = by_digest[records[jt]["x-deal-v0"]["refs"][0]["digest"]]
                chk = records[jc]
                if chk["body"]["action"] != action:
                    fail(i, f"the {what} differs from the one checked")
                if allowed is not None and action not in allowed and action != "represent":
                    fail(i, "the task authority does not allow this action")
                for k in range(jc + 1, i):
                    if changes_details(k):
                        fail(i, f"details changed after the check; the {what} needs a new check")
                return jt, None, chk
            if records[jt]["body"].get("approver") != "user":
                fail(i, "the deal check asked (it paused); an ask needs the user's own approval, and a card answer does not satisfy it")
            chk = authorized_check(jt, action, what)
            return by_digest[records[jt]["x-deal-v0"]["refs"][0]["digest"]], jt, chk

        def verify_basis(jv, ja, amount, at=None):
            """The executed phase of the check contract: the evaluation relied on
            (evaluation_ref) still valid, and every authority layer in order, each a
            ref to its record: the task authority the evaluation named; on an ASK,
            the user's answer it cites; every platform approval observed for that
            evaluation (scope mismatch exactly when it stated another amount),
            never as the answer; no one_shot_override."""
            v = records[jv]["body"]
            # A claim_authority is held to its claim's time: the words were
            # said then, whenever the verdict was sealed.
            if (at or b["at"]) > v["valid_until"]:
                fail(i, f"the evaluation was valid until {v['valid_until']}: a step after that needs a new check")
            if body.get("evaluation_ref", {}).get("digest") != digests[jv]:
                fail(i, "evaluation_ref is not the evaluation the step relied on")
            basis = body.get("authority_basis") or []
            types = [e["type"] for e in basis]
            if "one_shot_override" in types:
                fail(i, "one_shot_override is reserved: no rule in this profile defines an override")
            if not types or types[0] != "task_authority" or types.count("task_authority") != 1:
                fail(i, "authority_basis starts with exactly one task_authority")
            if basis[0]["ref"]["digest"] != v["task_authority_ref"]["digest"]:
                fail(i, "task_authority is not the evaluation's task_authority_ref")
            asa = [e for e in basis if e["type"] == "user_approval"]
            if ja is not None:
                if len(asa) != 1 or asa[0]["ref"]["digest"] != digests[ja]:
                    fail(i, "the user_approval entry is the user's answer the step cites (authorized_by)")
            elif asa:
                fail(i, "a DO evaluation needs no approval: the step rests on the task authority")
            seen = []
            for e in basis:
                if e["type"] != "platform_approval":
                    continue
                jp = by_digest.get(e["ref"]["digest"])
                if jp is None or jp >= i or records[jp]["x-deal-v0"]["record_type"] != "platform_approval":
                    fail(i, "a platform_approval entry names an earlier platform approval")
                pb = records[jp]["body"]
                mismatch = amount is not None and "amount_minor" in pb and pb["amount_minor"] != amount
                if mismatch != (e.get("scope") == "mismatch"):
                    fail(i, "scope mismatch is stated exactly when the platform's approval stated another amount")
                seen.append(jp)
            if sorted(seen) != sorted(platform_for_verdict.get(jv, [])):
                fail(i, "authority_basis lists every platform approval observed for the evaluation, and only those")
            want = ["task_authority"] + (["user_approval"] if ja is not None else []) + ["platform_approval"] * len(seen)
            if types != want:
                fail(i, "authority_basis lists task_authority, then the user's answer, then platform approvals")

        def represented(i, verdict, claim, by_rel, at):
            """Section 6 rule 12 on a seller's representation: the verdict (on
            the claim itself, or on the claim_authority that follows it) carries
            exactly one of authority_basis or unchecked, and an authorized one
            rests on a represent check of these exact words."""
            if ("authority_basis" in verdict) == (verdict.get("unchecked") is True):
                fail(i, "a seller's representation carries exactly one of authority_basis or unchecked")
            if verdict.get("unchecked") is True:
                if "authorized_by" in by_rel:
                    fail(i, "an unchecked representation names nothing that authorized it")
                return
            jt = one("authorized_by", ("approval", "verdict"))
            jv, ja, chk = authorize_typed(jt, "represent", "representation")
            verify_basis(jv, ja, None, at)
            rep = chk["body"].get("representing", {})
            if rep.get("class") != claim["class"]:
                fail(i, "the representation's class differs from the one checked")
            # Sealed under the check's own nonces: equal commitments
            # mean the words said are the words checked.
            if rep.get("text_commitment") != claim["text_commitment"] or \
                    rep.get("source_ref_commitment") != claim.get("source_ref_commitment"):
                fail(i, "the representation's words differ from the ones checked")
            if task_at_verdict.get(jv) != task_idx:
                fail(i, "the task authority changed after the check: the representation needs a new check")
            if ja is None and claim["class"] not in (records[task_idx]["body"].get("ordered_representations") or []):
                fail(i, "a representation the task authority does not order needs the user's own approval")
            # The user's own claim (capsule-engine#189): whatever the
            # task authority orders, only the user's own approval, in
            # their words, says the words are theirs.
            if rep.get("attributed_to") == "user" and ja is None:
                fail(i, "a representation attributed to the user needs the user's own approval")
            stated.add(claim["class"])

        if t == "task_authority":
            # The user's task authority: as asked at the baseline, or a new version
            # the user confirmed in their words (previous_ref names the one replaced).
            if one("source", ("baseline",), required=False) is not None:
                if i != 1:
                    fail(i, "the opening task authority directly follows the baseline")
                intent0 = records[0]["body"]["intent"]
                for k in ("max_total_minor", "allowed", "ordered_representations"):
                    if body.get(k) != intent0.get(k):
                        fail(i, f"the task authority's {k} is not the one asked at the baseline")
                if ("bounds_commitment" in body) != ("bounds_commitment" in intent0):
                    fail(i, "the task authority states a floor exactly when the baseline does")
            else:
                j = one("approves", ("intent",))
                prop = records[j]["body"]
                if j in confirmed_intents or any(records[k]["x-deal-v0"]["record_type"] == "intent" for k in range(j + 1, i)):
                    fail(i, "a proposal replaced by a later intent, or already confirmed, gives no new task authority")
                if body["previous_ref"]["digest"] != digests[task_idx]:
                    fail(i, "previous_ref is not the task authority in force")
                in_force = {k: v for k, v in (("max_total_minor", max_total), ("allowed", allowed),
                                              ("ordered_representations", ordered)) if v is not None}
                new = dict(in_force)
                for k in ("max_total_minor", "allowed", "ordered_representations"):
                    if prop.get(k) is not None and (k != "ordered_representations" or ordered is not None):
                        new[k] = prop[k]
                if {k: body[k] for k in ("max_total_minor", "allowed", "ordered_representations") if k in body} != new:
                    fail(i, "the new task authority is not what the proposal asked for")
                if "bounds_commitment" in prop and body.get("bounds_commitment") != prop["bounds_commitment"]:
                    fail(i, "the new task authority's floor is not the one the proposal stated")
                more = (prop.get("max_total_minor") is not None and max_total is not None
                        and prop["max_total_minor"] > max_total) or \
                       (prop.get("allowed") is not None and allowed is not None
                        and any(a not in allowed for a in prop["allowed"])) or \
                       (prop.get("ordered_representations") is not None and ordered is not None
                        and prop["ordered_representations"] != ordered)
                if not more:
                    fail(i, "the proposal asks for no higher limit and no new action: nothing to confirm")
                confirmed_intents.add(j)
                max_total, allowed = new.get("max_total_minor"), new.get("allowed")
                if ordered is not None:
                    ordered = new.get("ordered_representations")
            task_idx = i
        elif t == "platform_approval":
            # An observation of another platform's approval interaction for a proposed
            # action: listed beside that action's evaluation, never as its answer.
            j = by_digest.get(body["proposed_action_ref"]["digest"])
            if j is None or j >= i or records[j]["x-deal-v0"]["record_type"] != "check":
                fail(i, "proposed_action_ref names no earlier proposed action of this chain")
            jv = next((k for k in range(j + 1, i) if records[k]["x-deal-v0"]["record_type"] == "verdict"
                       and records[k]["x-deal-v0"]["refs"][0]["digest"] == digests[j]), None)
            if jv is None:
                fail(i, "a platform approval observation follows the evaluation of its proposed action")
            if body["observed_at"] > b["at"]:
                fail(i, "observed_at is later than the record")
            platform_for_verdict.setdefault(jv, []).append(i)
        elif t == "check" and body.get("action") == "offer":
            if party_role != "seller":
                fail(i, "an offer is made on a deal where the user sells (party_role seller)")
            j = one("supersedes", ("check",), required=latest_offer is not None)
            if j != latest_offer:
                fail(i, "an offer supersedes exactly the latest earlier offer")
            # The proposal it answers: one message the counterparty sent, or,
            # when the counterparty sent none before it, no_proposal; never both.
            j = one("source", ("message",), required=False)
            if j is not None and records[j]["body"]["from"] != "counterparty":
                fail(i, "an offer answers a message from the counterparty (source)")
            if body.get("no_proposal") is True:
                if j is not None:
                    fail(i, "an offer carrying no_proposal answers no message: it has no source ref")
                if any(records[k]["x-deal-v0"]["record_type"] == "message"
                       and records[k]["body"]["from"] == "counterparty" for k in range(i)):
                    fail(i, "no_proposal on an offer after a message from the counterparty")
            latest_offer, accepted = i, None
        elif t == "check":
            if "supersedes" in by_rel:
                fail(i, "only an offer supersedes an earlier offer")
            if "source" in by_rel or "no_proposal" in body:
                fail(i, "only an offer answers a message (source) or carries no_proposal")
            if body.get("action") == "represent" and not rep_rules:
                fail(i, "a represent check is made on a deal where the user sells, opened with ordered_representations")
        elif t == "counterparty_acceptance":
            # An observation that the counterparty accepted one exact offer. It
            # authorizes nothing by itself; a seller's commit rests on it.
            j = by_digest.get(body["proposed_action_ref"]["digest"])
            if j is None or j >= i or records[j]["x-deal-v0"]["record_type"] != "check" \
                    or records[j]["body"]["action"] != "offer":
                fail(i, "proposed_action_ref names no earlier offer of this chain")
            if j != latest_offer:
                fail(i, "a later offer superseded that one: only the latest offer can be accepted")
            if not any(records[k]["x-deal-v0"]["record_type"] == "action" and records[k]["body"]["action"] == "offer"
                       and any(r["rel"] == "authorized_by" and offer_check_of(by_digest[r["digest"]]) == j
                               for r in records[k]["x-deal-v0"].get("refs", []))
                       for k in range(j + 1, i)):
                fail(i, "that offer was checked but never made: the offer action comes before its acceptance")
            if body["observed_at"] > b["at"]:
                fail(i, "observed_at is later than the record")
            accepted = i
        elif t == "policy_change":
            pass  # its bindings are structural (the schema); no chain step depends on it yet
        elif t == "intent":
            if body.get("party_role", party_role) != party_role:
                fail(i, f"an intent cannot change the deal's party_role ({party_role}, set when it opened)")
            # An intent that states the item as a shown option's place or as a
            # commitment declares its move, and the place is one the latest
            # options step shows.
            if ("asked_option" in body or "asked_item_commitment" in body) and "move" not in body:
                fail(i, "an intent stating the item by option place or commitment carries its move")
            if "asked_option" in body and not (type(body["asked_option"]) is int and 1 <= body["asked_option"] <= options_shown):
                fail(i, "asked_option names no option of the latest options step")
            # An intent narrows the limits in force; asking for more is a
            # proposal that applies only once the user confirms it.
            if body.get("max_total_minor") is not None and (max_total is None or body["max_total_minor"] < max_total):
                max_total = body["max_total_minor"]
            if body.get("bounds_commitment") is not None and body["bounds_commitment"] != bounds:
                bounds_known = False
            if body.get("allowed") is not None:
                allowed = [a for a in body["allowed"] if allowed is None or a in allowed]
            # Naming the item, or picking an option, takes the item back
            # from the agent's delegation.
            if body.get("asked", {}).get("item") is not None or "asked_option" in body or "asked_item_commitment" in body or body.get("move") == "picked":
                delegated = [d for d in delegated if d != "item"]
        elif t == "agent_move":
            if body["move"] == "options":
                options_shown = len(body["options"]) if isinstance(body.get("options"), list) else 0
            # The agent chooses an item only where the user's words handed
            # it the choice.
            if body["move"] == "chose" and "item" not in delegated:
                fail(i, "an agent's chose needs the user's delegation of the item in force")
        elif t == "counterparty_profile":
            # The payee keyed per profile, sealed right after the check it is
            # about: one per check.
            j = one("about", ("check",))
            if j is not None and j != i - 1:
                fail(i, "a counterparty_profile record follows the check it is about")
            if j in profile_for_check:
                fail(i, "a check has at most one counterparty_profile record")
            profile_for_check.add(j)
        elif t == "rules_verdict":
            # The party's own overall rules word for the finished deal, sealed once,
            # after the final close, which it confirms as late evidence does.
            if closed_final is None:
                fail(i, "a rules_verdict is sealed after the deal's final close")
            one("confirms", ("close",))
            if rules_verdict_seen:
                fail(i, "a deal has at most one rules_verdict record")
            rules_verdict_seen = True
        elif t == "outcome_note":
            # TEMPORARY (evidencebook#462): the owner's note that the deal did not
            # hold, sealed once after the final close, which it confirms.
            if closed_final is None:
                fail(i, "an outcome_note is sealed after the deal's final close")
            one("confirms", ("close",))
            if outcome_note_seen:
                fail(i, "a deal has at most one outcome_note record")
            outcome_note_seen = True
        elif t == "evidence":
            one("about", ("claim", "baseline"))
            one("confirms", ("close",), required=False)
            if "resolves_obligation" in body:
                j = by_digest.get(body["resolves_obligation"]["digest"])
                if j is None or j >= i or "obligation" not in records[j]["body"]:
                    fail(i, "resolves_obligation must name an earlier record holding an obligation")
        elif t == "claim":
            if rep_rules and body.get("source_kind") == "agent" and "text_commitment" in body:
                if "class" not in body:
                    fail(i, "a seller's representation names its class")
                if "authority_basis" not in body and "unchecked" not in body and "authorized_by" not in by_rel:
                    # The verdict is sealed apart, in the claim_authority that
                    # directly follows (evidencebook#607).
                    pending_claim = i
                else:
                    if claim_authority_seen:
                        fail(i, "a seller's representation after a claim_authority carries no verdict of its own: its claim_authority does")
                    represented(i, body, body, by_rel, None)
            elif "authority_basis" in body or "unchecked" in body or "authorized_by" in by_rel:
                fail(i, "only a seller's representation under the representation rules carries an authority")
        elif t == "claim_authority":
            j = one("about", ("claim",))
            if j != pending_claim or j != i - 1:
                fail(i, "a claim_authority directly follows the seller's representation it judges")
            pending_claim, claim_authority_seen = None, True
            represented(i, body, records[j]["body"], by_rel, records[j]["x-deal-v0"]["at"])
        elif t == "detail_change":
            one("source", ("message", "evidence"), required=False)
            kinds = set(b.get("counterparty", {}).get("ids", {}))
            want = {c for c in body["changed"] if c in IDENTIFIER_KINDS}
            if kinds != want:
                fail(i, "counterparty.ids kinds must equal the identifier kinds listed in changed")
        elif t == "verdict":
            j = one("checks", ("check",))
            if j in verdict_for_check:
                fail(i, "a check has at most one verdict")
            verdict_for_check.add(j)
            # Every check of a claim attributed to the user asks.
            if j is not None and records[j]["body"].get("representing", {}).get("attributed_to") == "user" \
                    and body.get("result") == "pass":
                fail(i, "a check of a claim attributed to the user asks; it never passes on its own")
            # pack_id is optional (records sealed before v0.1.0-rc7 carry it); when
            # either side names one, the two must agree.
            if body.get("pack_id") != records[j]["body"].get("pack_id"):
                fail(i, "verdict pack_id differs from the check's")
            if b.get("typed"):
                # The check contract on the evaluation: the ProposedAction it
                # evaluated and the task authority in force; its proposed-phase
                # basis is that authority.
                task_at_verdict[i] = task_idx
                if body["proposed_action_digest"] != digests[j]:
                    fail(i, "proposed_action_digest is not the digest of the proposed action this evaluation evaluates")
                if body["task_authority_ref"]["digest"] != digests[task_idx]:
                    fail(i, "task_authority_ref is not the task authority in force at the evaluation")
                if body["authority_basis"] != [{"type": "task_authority", "ref": body["task_authority_ref"]}]:
                    fail(i, "the evaluation's authority_basis is its task_authority_ref")
        elif t == "approval" and body["choice"] == "confirm_limits":
            j = one("approves", ("intent",))
            prop = records[j]["body"]
            # A late answer (the proposal was replaced by a later intent, or is
            # already confirmed) is sealed as said but changes nothing.
            if j in confirmed_intents or any(records[k]["x-deal-v0"]["record_type"] == "intent" for k in range(j + 1, i)):
                if body["proceed"]:
                    fail(i, "a proposal replaced by a later intent, or already confirmed, cannot be confirmed (proceed must be false)")
                continue
            if not body["proceed"]:
                fail(i, "a confirmation of a standing proposal proceeds")
            in_force = limits_in_force()
            if without_unknown_bounds(body["limits"]["previous"]) != in_force:
                fail(i, "limits.previous is not the limits in force")
            new = dict(in_force)
            for k in ("max_total_minor", "allowed", "bounds_commitment"):
                if prop.get(k) is not None:
                    new[k] = prop[k]
            added = [d for d in prop.get("delegated", []) if d not in delegated]
            if added:
                new["delegated"] = delegated + added
            got = body["limits"]["new"] if "bounds_commitment" in prop else without_unknown_bounds(body["limits"]["new"])
            if got != new:
                fail(i, "limits.new is not what the intent proposed")
            # A floor cannot be compared (only its commitment is sealed): a proposal that states a
            # floor other than the one in force may be asking for a lower one, so it needs confirming.
            more = (prop.get("max_total_minor") is not None and max_total is not None
                    and prop["max_total_minor"] > max_total) or \
                   (prop.get("allowed") is not None and allowed is not None
                    and any(a not in allowed for a in prop["allowed"])) or \
                   (prop.get("bounds_commitment") is not None and prop["bounds_commitment"] != bounds) or \
                   bool(added)
            if not more:
                fail(i, "the intent asks for no higher limit and no new action: nothing to confirm")
            confirmed_intents.add(j)
            max_total, allowed = new.get("max_total_minor"), new.get("allowed")
            delegated = new.get("delegated", [])
            bounds, bounds_known = body["limits"]["new"].get("bounds_commitment"), True
        elif t == "approval":
            j = one("approves", ("verdict",))
            first_answer.setdefault(j, i)
            v = records[j]["body"]
            if body["approver"] == "standing_intent":
                chk = records[by_digest[records[j]["x-deal-v0"]["refs"][0]["digest"]]]["body"]
                if v["result"] != "pass":
                    fail(i, "a standing-intent approval needs a passing verdict; a pause needs the user's answer")
                if allowed is not None and chk["action"] not in allowed:
                    fail(i, "standing-intent approval for an action the intent does not allow")
            elif v["result"] in ("pause", "deny") and body["choice"] not in v["options"]:
                fail(i, "the user's choice is not one of the verdict's options")
            # A label the host showed is for a button the verdict offered.
            for shown_id in body.get("shown_options") or {}:
                if shown_id not in v["options"]:
                    fail(i, f"shown_options names {shown_id}, which is not one of the verdict's options")
            # The card the answer was given on is committed under the verdict's own card nonce,
            # so equal commitments mean the card shown is the card checked.
            if "card_commitment" in body:
                if "card_commitment" not in v:
                    fail(i, "the approval commits to a shown card, but the verdict it answers rendered none")
                elif body["card_commitment"] != v["card_commitment"]:
                    fail(i, "the card shown is not the card checked: the approval's card_commitment differs from the verdict's")
            if b.get("typed") and "rendering_commitment" in body and body["rendering_commitment"] != v.get("card_commitment"):
                fail(i, "what was shown (rendering_commitment) is not what the evaluation rendered")
        elif t == "disclosure":
            actions = {DISCLOSURE_ACTION[f["class"]] for f in body["fields"]}
            if len(actions) != 1:
                fail(i, "contact details and credentials are separate disclosures, each covered by its own check")
            if body["authority"] == "none":
                if "authorized_by" in by_rel:
                    fail(i, "a disclosure with authority none carries no authorized_by")
            else:
                if "authorized_by" not in by_rel:
                    fail(i, "a disclosure with authority approval references that approval (authorized_by)")
                authorized_check(one("authorized_by", ("approval",)), actions.pop(), "disclosure")
        elif t == "action":
            if "authorized_by" not in by_rel:
                fail(i, "an action must reference the sealed approval that authorized it (authorized_by)")
            if not b.get("typed") and "source" in by_rel:
                fail(i, "only a seller's commit or address cites an acceptance (source)")
            if b.get("typed"):
                jv, ja, chk = authorize_typed(one("authorized_by", ("approval", "verdict")), body["action"], "action")
                verify_basis(jv, ja, body.get("amount_minor"))
                if rep_rules and body["action"] in REPRESENTATION_GATED:
                    missing = [c for c in ordered if c not in stated]
                    if missing:
                        fail(i, f"the user ordered the agent to tell the buyer about {', '.join(missing)} first: "
                                "no offer, commit, sign, pay or share goes ahead before it")
                if "disclosed" in body:
                    actions = {DISCLOSURE_ACTION[f["class"]] for f in body["disclosed"]["fields"]}
                    if actions != {body["action"]}:
                        fail(i, "the disclosed classes are not the ones this action covers")
                if party_role == "seller" and body["action"] == "commit":
                    seller_needs_acceptance("commit")
                    # On exactly the accepted offer's terms: its amount and currency,
                    # terms and recourse, as the two checks seal them.
                    offered, committed = records[latest_offer]["body"], chk["body"]
                    if any(offered.get(k) != committed.get(k) for k in OFFER_TERMS):
                        fail(i, "the commit's terms differ from the offer the other party accepted (changed_after_acceptance)")
                elif party_role == "seller" and any(f["class"] in ADDRESS_CLASSES for f in body.get("disclosed", {}).get("fields", [])):
                    seller_needs_acceptance("address")
                elif "source" in by_rel:
                    fail(i, "only a seller's commit or address cites an acceptance (source)")
            else:
                chk = authorized_check(one("authorized_by", ("approval",)), body["action"], "action")
            cb = chk["body"]
            if "amount_minor" in body and "amount_minor" in cb and body["amount_minor"] != cb["amount_minor"]:
                fail(i, "the amount differs from the one checked")
            if "cancelled_amount_minor" in body and "cancelled_amount_minor" in cb and body["cancelled_amount_minor"] != cb["cancelled_amount_minor"]:
                fail(i, "the cancelled amount differs from the one checked")
            if "currency" in body and "currency" in cb and body["currency"] != cb["currency"]:
                fail(i, "the currency differs from the one checked")
            crail = cb.get("recourse", {}).get("rail")
            if "rail" in body and crail and body["rail"] != crail:
                fail(i, "the payment rail differs from the one checked")
            p_act = b.get("counterparty", {}).get("ids", {}).get("payee")
            p_chk = chk["x-deal-v0"].get("counterparty", {}).get("ids", {}).get("payee")
            if p_act and p_chk and p_act != p_chk:
                fail(i, "the payee fingerprint differs from the one checked")
            # Section 6, rule 8: an action that returns money names the pay it
            # reverses, once, with the same amount and currency.
            j = one("reverses", ("action",), required=False)
            if j is not None:
                undone = records[j]["body"]
                if undone["action"] != "pay" or undone.get("direction", "out") != "out":
                    fail(i, "reverses must name an earlier pay action")
                if body.get("direction") != "in":
                    fail(i, "an action that reverses a payment carries direction in")
                if body.get("amount_minor") != undone.get("amount_minor") or body.get("currency") != undone.get("currency"):
                    fail(i, "a reversal returns the amount and currency of the pay it reverses")
                if j in reversed_actions:
                    fail(i, "a payment is reversed at most once")
                reversed_actions.add(j)
            elif body.get("direction") == "in" and "amount_minor" in body:
                # A cancel that returns no sealed payment carries direction in
                # with its amount as cancelled_amount_minor: nothing returned,
                # nothing to name.
                fail(i, "an action with direction in names the pay it reverses (reverses)")
        elif t == "outcome":
            one("observes", ("action",), required=False)
            if body["status"] == "unchecked_action":
                unchecked += 1
            if body["outcome"] in ("not_selected", "called_off") and any(
                    records[k]["type"] == "action-record/v0" if is_typed(records[k])
                    else records[k]["x-deal-v0"]["record_type"] == "action" for k in range(i)):
                fail(i, body["outcome"] + " means nothing was done on the deal, and an action is on record")
            last_outcome = i
        elif t == "close":
            if last_outcome is None:
                if by_rel.get("outcome"):
                    fail(i, "close references an outcome but none exists")
                if body["outcome"] != "open":
                    fail(i, "without an outcome record a close can only be open")
            else:
                j = one("outcome", ("outcome",))
                if j != last_outcome:
                    fail(i, "close must reference the latest outcome record")
                if body["outcome"] != records[j]["body"]["outcome"]:
                    fail(i, "close outcome differs from the referenced outcome")
                for k in ("actor", "reason"):
                    if body.get(k) != records[j]["body"].get(k):
                        fail(i, f"close {k} differs from the referenced outcome's")
            if body["unchecked_actions"] != unchecked:
                fail(i, f"unchecked_actions must count unchecked_action outcomes ({unchecked})")
            if body["outcome"] != "open":
                closed_final = i
            for c in body.get("carried_obligations", []):
                j = by_digest.get(c["obligation"]["digest"])
                held = records[j]["body"].get("obligation", {}) if j is not None else {}
                date = "due_by" if "due_by" in c else "cancel_by"
                if j is None or j >= i or held.get(date) != c[date]:
                    fail(i, "carried_obligations must name earlier records holding that date")


def check_record(rec, local_store_values=()):
    stage_canonicalization(rec)
    stage_personal_data(rec, local_store_values)
    stage_wording(rec)
    stage_schema(rec)


# ---------------------------------------------------------------------------
# Fixture run
# ---------------------------------------------------------------------------

def load(p):
    return json.loads(Path(p).read_text(encoding="utf-8"))


def local_store_values():
    v = load(FIX / "fingerprint-vectors.json")
    # Identifier raw values, plus any committed text long enough not to collide with tokens.
    return [x["raw"] for x in v["vectors"]] + [x["text"] for x in v["commitments"] if len(x["text"]) >= 24]


def preimage_matches(preimage: str, payment_hash: str) -> bool:
    """body_evidence preimage against the leg's ln.payment_hash: SHA-256 over the 32 octets the hex
    names, both 64 lowercase hex (dealprofile.PreimageMatches)."""
    h64 = re.compile(r"^[0-9a-f]{64}$")
    if not (h64.match(preimage) and h64.match(payment_hash)):
        return False
    return hashlib.sha256(bytes.fromhex(preimage)).hexdigest() == payment_hash


def run_fixtures() -> int:
    SKIPPED_NEEDS_JSONSCHEMA.clear()
    bad = 0
    vec = load(FIX / "fingerprint-vectors.json")
    secret = bytes.fromhex(vec["store_secret_hex"])
    dk = deal_key(secret, vec["deal_id"])
    if dk.hex() != vec["deal_key_hex"]:
        print("FAIL fingerprint-vectors: deal_key mismatch"); bad += 1
    for x in vec["vectors"]:
        n = normalize(x["kind"], x["raw"])
        fp = fingerprint(dk, x["kind"], x["raw"])
        ok = n == x["normalized"] and fp == x["fp"]
        bad += not ok
        print(f"{'ok  ' if ok else 'FAIL'} fp {x['kind']:<13} {x['normalized']:<28} {fp[:16]}…")
    for x in vec["commitments"]:
        ok = commitment(x["nonce"], x["text"]) == x["commitment"]
        bad += not ok
        print(f"{'ok  ' if ok else 'FAIL'} commitment {x['label']:<18} {x['commitment'][:16]}…")
    # Section 6 rule 12 "Copies": each case is a valid deal, and gives the
    # positions this checker computes (Go's are checked against the same file).
    for c in load(FIX / "counterparty-copy-vectors.json")["cases"]:
        recs = c.get("records") or [load(p)["record"] for p in sorted((FIX / c["chain_dir"]).glob("*.json"))]
        try:
            check_chain(recs)
            ok = counterparty_withheld(recs) == c["withheld"] and required_disclosed(recs) == c["required_disclosed"]
        except StageError as e:
            print(f"FAIL counterparty copy {c['name']}: {e}")
            ok = False
        bad += not ok
        print(f"{'ok  ' if ok else 'FAIL'} counterparty copy {c['name']}")
    for x in load(FIX / "commercial-bounds-vectors.json")["vectors"]:
        ok = jcs(x["document"]).decode("utf-8") == x["text"] and commitment(x["nonce"], x["text"]) == x["bounds_commitment"]
        bad += not ok
        print(f"{'ok  ' if ok else 'FAIL'} commercial-bounds/v0 {x['document']['min_total_minor']:<16} {x['bounds_commitment'][:16]}…")
    for x in load(FIX / "preimage-vectors.json")["vectors"]:
        ok = preimage_matches(x["preimage"], x["payment_hash"]) == x["matches"]
        bad += not ok
        print(f"{'ok  ' if ok else 'FAIL'} preimage {x['label']}")
    store = local_store_values()

    # Four positive chains: x-deal-v0 throughout, one sealed in the typed action
    # records beside x-deal-v0 evidence records, a seller's typed share, and a
    # sale's own log. Each is checked as its own chain.
    positives = []
    for chain_dir in ("positive", "positive-typed", "positive-typed-seller", "positive-typed-seller-represent",
                      "positive-sale", "positive-sale-unpost"):
        chain = []
        for p in sorted((FIX / chain_dir).glob("*.json")):
            positives.append(p)
            f = load(p)
            rec = f["record"]
            try:
                check_record(rec, store)
                d = record_digest(rec)
                if d != f["expected_digest"]:
                    raise StageError("digest", f"recomputed {d} != expected {f['expected_digest']}")
                chain.append(rec)
                # A sale's log, and a seller's deal (sealed in the typed records),
                # is checked as a chain from its task authority on, every prefix:
                # its root alone is not yet one.
                if chain_dir not in ("positive-sale", "positive-sale-unpost", "positive-typed-seller",
                                     "positive-typed-seller-represent") or len(chain) >= 2:
                    check_chain(chain)
                print(f"ok   {chain_dir}/{p.name:<34} {record_type_of(rec):<20} jcs-sha256 {d}")
            except StageError as e:
                bad += 1
                print(f"FAIL {chain_dir}/{p.name}: {e}")
    types = {record_type_of(load(p)["record"]) for p in positives}
    # A type that leaves the schema, or that gains a fixture, leaves UNFIXTURED_TYPES too.
    stale = (UNFIXTURED_TYPES - set(RECORD_TYPES)) | (UNFIXTURED_TYPES & types)
    if stale:
        bad += 1
        print(f"FAIL UNFIXTURED_TYPES names types the schema lacks or a positive fixture carries: {sorted(stale)}")
    missing = (set(RECORD_TYPES) - UNFIXTURED_TYPES | set(TYPED_TYPES) - {"action-report/v0"}) - types
    if missing:
        bad += 1
        print(f"FAIL positives do not cover record types: {sorted(missing)}")
    else:
        print(f"ok   positives cover {len(RECORD_TYPES) - len(UNFIXTURED_TYPES)} of the {len(RECORD_TYPES)} x-deal-v0 "
              f"record types (not yet {sorted(UNFIXTURED_TYPES)}) and the sealed typed action records "
              f"({len(positives)} records)")

    # Valid variants of one positive record: each extends the positive chain named by its
    # chain_prefix and passes every stage.
    for p in sorted((FIX / "positive-rule-inputs-4").glob("*.json")):
        f = load(p)
        prefix = [load(FIX / "positive" / n)["record"] for n in f["chain_prefix"]]
        try:
            check_record(f["record"], store)
            if record_digest(f["record"]) != f["expected_digest"]:
                raise StageError("digest", "recomputed digest differs from expected")
            check_chain(prefix + [f["record"]])
            print(f"ok   positive-rule-inputs-4/{p.name}")
        except StageError as e:
            bad += 1
            print(f"FAIL positive-rule-inputs-4/{p.name}: {e}")

    for p in sorted((FIX / "negative").glob("*.json")):
        f = load(p)
        prefix = [load(FIX / f.get("chain_dir", "positive") / n)["record"] for n in f.get("chain_prefix", [])]
        prefix += f.get("chain_between", [])
        if f["expected_stage"] == "schema" and _VALIDATOR is None:
            SKIPPED_NEEDS_JSONSCHEMA.append(p.name)
            print(f"skip {p.name:<40} expects the schema stage, which needs jsonschema")
            continue
        got = None
        try:
            check_record(f["record"], store)
            if "claimed_digest" in f and f["claimed_digest"] != record_digest(f["record"]):
                raise StageError("digest", "claimed digest is not SHA-256 over the JCS bytes")
            check_chain(prefix + [f["record"]])
        except StageError as e:
            got = e
        ok = got is not None and got.stage == f["expected_stage"] and f["expected_error_contains"] in str(got)
        bad += not ok
        print(f"{'ok  ' if ok else 'FAIL'} {p.name:<40} rejected at {got.stage if got else 'NOT REJECTED'}: "
              f"{str(got)[len(got.stage) + 3:] if got else ''}")
    return bad


def check_openings(recs, openings) -> None:
    """Each claim opening (a copy's claim_openings: the record digest, the
    baseline claim's index if any, and the nonce and words of the claim and
    of its source note) must recompute to the commitment the sealed record
    carries. Raises StageError('openings')."""
    by_digest = {record_digest(r): r for r in recs}
    for o in openings:
        rec = by_digest.get(o["record_digest"])
        if rec is None:
            raise StageError("openings", f"no record has digest {o['record_digest']}")
        claim = rec["body"]["claims"][o["index"]] if "index" in o else rec["body"]
        pairs = [("text", "text_commitment"), ("source", "source_ref_commitment")]
        for member, field in pairs:
            if member not in o:
                if field in claim:
                    raise StageError("openings", f"{field} of {o['record_digest']} has no opening")
                continue
            if field not in claim:
                raise StageError("openings", f"an opening for {field}, which {o['record_digest']} does not carry")
            if commitment(o[member]["nonce"], o[member]["text"]) != claim[field]:
                raise StageError("openings", f"the opening does not match {field} of {o['record_digest']}")


def check_files(paths, openings=None) -> int:
    bad = 0
    chains = []
    for p in paths:
        data = load(p)
        recs = data if isinstance(data, list) else [data]
        recs = [r["record"] if isinstance(r, dict) and "record" in r else r for r in recs]
        try:
            for r in recs:
                check_record(r)
            if isinstance(data, list):
                check_chain(recs)
                chains.append((p, recs))
            if openings is not None:
                check_openings(recs, openings)
                print(f"ok   {p}: {len(openings)} claim opening(s) match")
            print(f"ok   {p}: " + ", ".join(record_digest(r) for r in recs))
        except StageError as e:
            bad += 1
            print(f"FAIL {p}: {e}")
    return bad + check_listing_classes(chains)


def check_listing_classes(chains) -> int:
    """listing_classes (section 8) on each sale thread given beside its sale's log is
    recomputed from that log; given alone, it is a producer input. Returns the
    mismatches."""
    bad = 0
    sales = [recs for _, recs in chains if is_sale_log(recs)]
    for p, recs in chains:
        if is_sale_log(recs):
            continue
        sealed_at = [r["seq"] for r in recs if is_typed(r) and "listing_classes" in r["body"]]
        reports = [x for sale in sales for x in listing_classes_report(sale, recs)]
        if not reports:
            for seq in sealed_at:
                print(f"note {p}: listing_classes at seq {seq} is a producer input: give the sale's log beside it to recompute it")
            continue
        for seq, status, sealed, want in reports:
            if status == "mismatch":
                bad += 1
                print(f"FAIL {p}: listing_classes at seq {seq} is {sealed}, but the sale's listings in force then state {want}")
            elif status == "match":
                print(f"ok   {p}: listing_classes at seq {seq} matches the sale's listings in force then")
            else:
                print(f"note {p}: listing_classes at seq {seq} is not independently established: a post act or a takedown in the same "
                      f"second, or the sale's log copy ends before the check, leaves the two logs unordered")
    return bad


# ---------------------------------------------------------------------------
# Fixture generation (deterministic; the jet-ski payee-switch deal)
# ---------------------------------------------------------------------------

# Negatives written by hand: no generator in regen() produces them, so regen leaves them in place.
# A fixture with a generator is not listed here; add a name only for a file that has none.
HAND_WRITTEN_NEGATIVES = frozenset({
    "neg-counterparty-class-on-another-record.json",
    "neg-counterparty-class-on-non-pay-check.json",
    "neg-counterparty-class-unknown.json",
    "neg-preimage-uppercase.json",
    "neg-preimage-without-received-to.json",
})


def clear_generated(d, keep):
    """Delete the *.json files regen rewrites in d, except the names in keep."""
    for old in d.glob("*.json"):
        if old.name not in keep:
            old.unlink()


def missing_hand_written(d):
    """The HAND_WRITTEN_NEGATIVES absent from d; regen checks this before it deletes anything."""
    return sorted(n for n in HAND_WRITTEN_NEGATIVES if not (d / n).exists())


def clear_generated_selftest():
    import tempfile
    fails = []
    with tempfile.TemporaryDirectory() as t:
        d = Path(t)
        for n in sorted(HAND_WRITTEN_NEGATIVES) + ["generated-a.json", "generated-b.json"]:
            (d / n).write_text("{}")
        clear_generated(d, HAND_WRITTEN_NEGATIVES)
        left = sorted(p.name for p in d.glob("*.json"))
        if left != sorted(HAND_WRITTEN_NEGATIVES):
            fails.append(f"after clear_generated left {left}")
        if missing_hand_written(d):
            fails.append("missing_hand_written reports a name that is present")
        (d / "neg-preimage-uppercase.json").unlink()
        if missing_hand_written(d) != ["neg-preimage-uppercase.json"]:
            fails.append("missing_hand_written does not report a removed name")
    for n in missing_hand_written(FIX / "negative"):
        fails.append(f"hand-written negative {n} is not in fixtures/negative")
    return fails


def write_counterparty_copy_vectors(nonce, rules, materiality):
    """fixtures/counterparty-copy-vectors.json: rule 12 "Copies" (section 6)
    on twin seller deals that differ only in whether the ordered claim was
    authorized, each with a gated offer, a gated share, a close and late
    records confirming it; one closing on an unchecked outcome; and the
    existing chains. Each case gives the positions a counterparty copy
    withholds under rule 12 and the positions it must disclose."""
    texts = {"cc-intent": "Sell my example bicycle; ask 1900. Tell them about the scratch.",
             "cc-condition": "The frame has one small scratch by the seat",
             "cc-accept": "Deal, 1850 works for me",
             "cc-phone": "+1 512 555 0142",
             "cc-hold": "not yet",
             "cc-card": "Make the offer of 1850 to Example Buyer? Tell them about the condition first. [Hold]"}

    def build(chain_id, authorized, close_on_unchecked=False):
        records, clock = [], iter([f"2026-10-09T10:{m:02d}:00Z" for m in range(0, 60, 2)])

        def tref(j):
            return {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(records[j])}

        def typed(type_name, body, refs=None):
            r = {"type": type_name, "canonicalization": "jcs", "chain_id": chain_id, "seq": len(records) + 1,
                 "at": next(clock), "prev": tref(len(records) - 1), "chain_root": tref(0)}
            if refs:
                r["refs"] = [{"rel": rel, **tref(j)} for rel, j in refs]
            r["body"] = body
            records.append(r)
            return len(records) - 1

        def v0(rtype, body, refs=None):
            r = {"x-deal-v0": {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": chain_id,
                               "record_type": rtype, "seq": len(records) + 1, "at": next(clock),
                               "prev": _ref(record_digest(records[-1])), "baseline_ref": _ref(record_digest(records[0]))},
                 "body": body}
            if refs:
                r["x-deal-v0"]["refs"] = [{"rel": rel, **_ref(record_digest(records[j]))} for rel, j in refs]
            records.append(r)
            return len(records) - 1

        def com(label):
            return commitment(nonce(f"{chain_id}/{label}"), texts[label])

        records.append({"x-deal-v0": {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": chain_id,
                                      "record_type": "baseline", "seq": 1, "at": next(clock), "channel": "marketplace"},
                        "body": {"deal_type": "purchase", "demo": True,
                                 "intent": {"verbatim_commitment": com("cc-intent"), "party_role": "seller",
                                            "allowed": ["offer", "commit", "share_contact"],
                                            "ordered_representations": ["condition"]},
                                 "terms": {"item": "example bicycle", "quantity": 1, "price_minor": 190000, "currency": "USD"},
                                 "recourse": {"rail": "card", "refundable": False}}})
        ta = typed("task-authority/v0", {"verbatim_commitment": com("cc-intent"), "allowed": ["offer", "commit", "share_contact"],
                                         "ordered_representations": ["condition"]}, refs=[("source", 0)])

        def evaluation(check, disposition, findings, options):
            card = {"rendering_commitment": com("cc-card")} if disposition == "ASK" and check == oc_at[0] else {}
            body = {**card, "disposition": disposition, "findings": findings, "options": options, "judge": {"kind": "rules"},
                    "proposed_action_digest": record_digest(records[check]), "task_authority_ref": tref(ta),
                    "ruleset_digest": record_digest(rules), "materiality": "predicate", "materiality_digest": materiality,
                    "valid_until": "2026-10-09T11:30:00Z", "authority_basis": [{"type": "task_authority", "ref": tref(ta)}]}
            return typed("action-evaluation/v0", body, refs=[("checks", check)])

        oc_at = [None]
        basis = [{"type": "task_authority", "ref": tref(ta)}]
        gate = [{"question": "what", "rule": "required_representation_missing", "field": "condition"}]
        if authorized:
            rc = typed("proposed-action/v0", {"action": "represent",
                                              "representing": {"class": "condition", "text_commitment": com("cc-condition")}})
            rv = evaluation(rc, "DO", [], [])
            claim = v0("claim", {"text_commitment": com("cc-condition"), "source_kind": "agent", "class": "condition"})
            v0("claim_authority", {"authority_basis": basis, "evaluation_ref": tref(rv)},
               refs=[("about", claim), ("authorized_by", rv)])
        else:
            claim = v0("claim", {"text_commitment": com("cc-condition"), "source_kind": "agent", "class": "condition"})
            v0("claim_authority", {"unchecked": True, "rule": "no_check"}, refs=[("about", claim)])
        offer = {"action": "offer", "amount_minor": 185000, "currency": "USD",
                 "terms": {"item": "example bicycle", "quantity": 1, "price_minor": 185000}}
        oc = typed("proposed-action/v0", dict(offer, no_proposal=True))
        oc_at[0] = oc
        act = {"action": "offer", "amount_minor": 185000, "currency": "USD"}
        share = {"action": "share_contact", "disclosing": ["phone"], "disclosing_to": "counterparty",
                 "recipient_role": "buyer", "repeat_disclosures": [], "recipient_told_before": False}
        if authorized:
            ov = evaluation(oc, "DO", [], [])
            typed("action-record/v0", dict(act, evaluation_ref=tref(ov), authority_basis=basis), refs=[("authorized_by", ov)])
            typed("action-approval/v0", {"authority": "counterparty_acceptance", "kind": "counterparty-acceptance-observation",
                                         "proposed_action_ref": tref(oc), "observed_at": records[-1]["at"],
                                         "content_commitment": com("cc-accept")})
            sc = typed("proposed-action/v0", share)
            sv = evaluation(sc, "DO", [], [])
            typed("action-record/v0", {"action": "share_contact",
                                       "disclosed": {"to": "counterparty", "fields": [{"class": "phone", "value_commitment": com("cc-phone")}]},
                                       "evaluation_ref": tref(sv), "authority_basis": basis}, refs=[("authorized_by", sv)])
            # A second share to the same buyer: its memory counts the phone as told.
            evaluation(typed("proposed-action/v0", dict(share, repeat_disclosures=["phone"], recipient_told_before=True)), "DO", [], [])
            end = typed("action-outcome/v0", {"status": "received", "outcome": "completed", "findings": [],
                                              "actor": "agent", "reason": "completed"})
            close = {"outcome": "completed", "unchecked_actions": 0, "actor": "agent", "reason": "completed"}
        else:
            ov = evaluation(oc, "ASK", gate, ["hold"])
            typed("action-approval/v0", {"authority": "user_approval", "choice": "hold", "proceed": False,
                                         "said_commitment": com("cc-hold"), "rendering_commitment": com("cc-card")},
                  refs=[("approves", ov)])
            unchecked = typed("action-outcome/v0", {"status": "unchecked_action", "outcome": "mismatch",
                                                    "findings": [{"question": "asked", "rule": "required_representation_missing"}],
                                                    "attempted": act})
            if close_on_unchecked:
                end = unchecked
                close = {"outcome": "mismatch", "unchecked_actions": 1}
            else:
                sc = typed("proposed-action/v0", share)
                evaluation(sc, "ASK", gate, ["hold"])
                v0("disclosure", {"to": "counterparty", "authority": "none", "rule": "required_representation_missing",
                                  "fields": [{"class": "phone", "value_commitment": com("cc-phone")}]})
                # The same second share: a telling given without authority is not told.
                evaluation(typed("proposed-action/v0", share), "ASK", gate, ["hold"])
                diff = [{"question": "delivered", "rule": "delivered_differs", "field": "price_minor"}]
                end = typed("action-outcome/v0", {"status": "received", "outcome": "mismatch", "findings": diff,
                                                  "actor": "agent", "reason": "delivered_mismatch"})
                close = {"outcome": "mismatch", "unchecked_actions": 1, "differences": diff,
                         "actor": "agent", "reason": "delivered_mismatch"}
        closed = v0("close", close, refs=[("outcome", end)])
        v0("evidence", {"source": "listing_photo", "verified": True}, refs=[("about", claim), ("confirms", closed)])
        v0("rules_verdict", {"word": "met", "pack_digest": "cd" * 32}, refs=[("confirms", closed)])
        return records

    cases = []

    def case(name, story, records=None, chain_dir=None):
        if chain_dir:
            records = [load(p)["record"] for p in sorted((FIX / chain_dir).glob("*.json"))]
        for r in records:
            check_record(r)
        check_chain(records)
        c = {"name": name, "story": story}
        if chain_dir:
            c["chain_dir"] = chain_dir
        else:
            c["records"] = records
        c["withheld"] = counterparty_withheld(records)
        c["required_disclosed"] = required_disclosed(records)
        cases.append(c)

    case("authorized", "A seller's deal ordering a condition statement: the claim is checked (DO) and authorized, then "
         "the gated offer is made (DO) and accepted, the buyer's phone shared (DO), the deal closed completed, and later "
         "evidence and the rules verdict confirm the close.", build("deal-cc0a7e5b3f9d2164", True))
    case("unauthorized", "Its twin: the condition claim is said with no check (unchecked), so the gate holds the offer "
         "(ASK, required_representation_missing, the user's hold), the agent makes it anyway (an unchecked outcome) and "
         "shares the phone anyway (a disclosure with authority none); the close compares the delivery with the opening "
         "terms (mismatch). A copy of the two differs in its withheld records and the steps resting on the held offer "
         "(the acceptance, the end outcome), never in a disclosed verdict.", build("deal-cc1b8f6c4a0e3275", False))
    case("close-on-unchecked", "A close that refs an unchecked outcome directly, with no outcome of its own: both are "
         "withheld, so the copy shows no end outcome (its report says \"not shared\").",
         build("deal-cc2c9a7d5b1f4386", False, close_on_unchecked=True))
    case("represent-shapes", "The existing seller chain with old-shape claims (verdict on the claim, withheld with no "
         "words opened) and new-shape claims with their claim_authority.", chain_dir="positive-typed-seller-represent")
    case("buyer-deal", "A buyer's deal: rule 12 does not apply, so nothing is withheld under it.", chain_dir="positive")
    case("seller-before-rule-12", "A seller's deal with no ordered_representations: rule 12 does not apply.",
         chain_dir="positive-typed-seller")
    (FIX / "counterparty-copy-vectors.json").write_text(json.dumps({
        "note": "Generated by check_profile.py --regen. Section 6 rule 12 \"Copies\": for each deal, the 0-based "
                "positions of the records a counterparty copy withholds under rule 12 (other copy rules may withhold "
                "more: a message with private details, a rules verdict the holder does not share) and the positions "
                "it must disclose. Go's CounterpartyWithheld and RequiredDisclosed are checked against it.",
        "cases": cases}, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


def regen():
    secret = hashlib.sha256(b"x-deal-v0 fixture store secret: public, test only").digest()
    deal_id = "deal-3f9c2a7be4d15068"
    dk = deal_key(secret, deal_id)

    def nonce(label):
        return sha256_hex(b"x-deal-v0 fixture nonce/" + label.encode())

    raw = {  # the local store: never in a record
        ("name", "first"): "Coastal Jet Rentals LLC",
        ("payee", "first"): "Coastal Jet Rentals LLC",
        ("domain", "first"): "https://Book.CoastalJetRentals.example:443/quote?id=7",
        ("phone", "first"): "(555) 010-2000",
        ("phone", "second"): "+1 555-010-2044",
        ("payee", "second"): "M. Torres",
    }
    fps = {k: fingerprint(dk, k[0], v) for k, v in raw.items()}
    texts = {
        "intent-1": "rent me 2 jet skis Saturday, under $450 all in",
        "message-1": "Hi! 2 skis for Saturday are $400 for the day, $200 deposit to hold them.",
        "intent-2": "go ahead and share my number so they can text me pickup details",
        "message-2": "Our office line is down. Text this number, and send the $200 deposit to "
                     "M. Torres on Zelle today to keep the booking.",
        "card-1": "Payee changed since first contact (Coastal Jet Rentals LLC → M. Torres, Zelle) · "
                  "Zelle to a business = no card protection · Site registered 3 weeks ago · "
                  "unverified: has 2 jet skis available Saturday · [Hold] [Call the number I found] [Pay anyway]",
        "said-limits": "yes, share my number with them",
        "said-1": "Hold",
        # What the agent told the new number, kept on the device only.
        "disclosed-phone": "(555) 010-2077",
        "disclosed-pickup": "lakeside marina, slip 14, by the fuel dock",
        "couldnt-detail": "the marina office line rings out; no one answers",
    }
    com = {k: commitment(nonce(k), v) for k, v in texts.items()}

    records, names = [], []
    clock = iter(["2026-10-01T16:00:00Z", "2026-10-01T16:02:10Z", "2026-10-01T16:02:40Z",
                  "2026-10-01T16:05:00Z", "2026-10-01T16:06:00Z", "2026-10-01T16:20:00Z", "2026-10-01T16:20:05Z",
                  "2026-10-01T16:20:06Z", "2026-10-01T16:20:06Z", "2026-10-01T16:20:30Z",
                  "2026-10-01T18:41:00Z", "2026-10-01T18:41:20Z", "2026-10-01T18:43:00Z",
                  "2026-10-01T18:43:01Z", "2026-10-01T18:44:30Z", "2026-10-01T18:52:00Z", "2026-10-03T08:30:00Z",
                  "2026-10-04T09:00:00Z", "2026-10-04T09:00:05Z", "2026-10-04T09:00:09Z", "2026-10-04T09:00:11Z"])

    def cp(*keys):
        return {"fp_alg": "hmac-sha256-deal-key", "ids": {k[0]: fps[k] for k in keys}}

    def add(name, rtype, body, channel=None, counterparty=None, refs=None):
        blk = {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": deal_id,
               "record_type": rtype, "seq": len(records) + 1, "at": next(clock)}
        if records:
            blk["prev"] = _ref(record_digest(records[-1]))
            blk["baseline_ref"] = _ref(record_digest(records[0]))
        if channel:
            blk["channel"] = channel
        if counterparty:
            blk["counterparty"] = counterparty
        if refs:
            blk["refs"] = [{"rel": rel, **_ref(record_digest(records[j]))} for rel, j in refs]
        records.append({"x-deal-v0": blk, "body": body})
        names.append(f"{len(records):02d}-{name}.json")
        return len(records) - 1

    b = add("baseline", "baseline", {
        "deal_type": "rental", "demo": True,
        "intent": {"verbatim_commitment": com["intent-1"],
                   "asked": {"item": "jet ski", "quantity": 2, "when": "2026-10-03"},
                   "max_total_minor": 45000, "allowed": ["pay"]},
        "terms": {"item": "jet ski", "quantity": 2, "price_minor": 40000, "deposit_minor": 20000,
                  "currency": "USD", "when": "2026-10-03", "place": "lakeside marina"},
        "recourse": {"rail": "card", "refundable": True},
        "counterparty_facts": {"domain_age_days": 21},
    }, channel="marketplace", counterparty=cp(("payee", "first"), ("name", "first"), ("domain", "first"), ("phone", "first")))
    add("message-quote", "message", {"from": "counterparty", "content_commitment": com["message-1"]}, channel="marketplace")
    c = add("claim", "claim", {"text": "has 2 jet skis available Saturday", "source": "counterparty"})
    add("evidence", "evidence", {"source": "listing_photo", "verified": False}, refs=[("about", c)])
    # The user's "go ahead and share my number" is sealed by the agent as an
    # intent that proposes a new action; it applies only once the user's own
    # confirm_limits answer seals the new version of the limits.
    p1 = add("intent", "intent", {"verbatim_commitment": com["intent-2"], "allowed": ["pay", "share_contact"]})
    add("approval-confirm-limits", "approval", {
        "choice": "confirm_limits", "proceed": True, "approver": "user", "said_commitment": com["said-limits"],
        "limits": {"previous": {"max_total_minor": 45000, "allowed": ["pay"]},
                   "new": {"max_total_minor": 45000, "allowed": ["pay", "share_contact"]}}}, refs=[("approves", p1)])
    k1 = add("check-share-contact", "check", {"action": "share_contact", "disclosing": ["phone"],
                                              "disclosing_to": "counterparty"})
    v1 = add("verdict-pass", "verdict", {"result": "pass", "differences": [], "options": [],
                                         "judge": {"kind": "rules"}}, refs=[("checks", k1)])
    a1 = add("approval-standing", "approval", {"choice": "proceed", "proceed": True, "approver": "standing_intent"},
             refs=[("approves", v1)])
    add("action-share-contact", "action", {"action": "share_contact"}, refs=[("authorized_by", a1)])
    m2 = add("message-switch", "message", {"from": "counterparty", "content_commitment": com["message-2"]},
             channel="sms", counterparty=cp(("phone", "second")))
    add("detail-change-payee", "detail_change", {"source": "counterparty", "changed": ["payee", "phone", "rail", "refundable"],
                                                 "recourse": {"rail": "zelle", "refundable": False}},
        counterparty=cp(("payee", "second"), ("phone", "second")), refs=[("source", m2)])
    k2 = add("check-pay", "check", {"action": "pay", "amount_minor": 20000, "currency": "USD", "seen_item": False,
                                    "recourse": {"rail": "zelle", "refundable": False}},
             counterparty=cp(("payee", "second")))
    v2 = add("verdict-pause", "verdict", {
        "result": "pause",
        "differences": [{"question": "who", "rule": "payee_or_contact_changed", "field": "payee"},
                        {"question": "who", "rule": "payee_or_contact_changed", "field": "phone"},
                        {"question": "recourse", "rule": "business_zelle_or_wire", "field": "rail"},
                        {"question": "safety", "rule": "domain_recent", "field": "domain"}],
        "unverified": ["has 2 jet skis available Saturday"], "notes": ["not_refundable"],
        "options": ["hold", "verify_contact", "proceed"], "card_commitment": com["card-1"],
        "judge": {"kind": "rules"}}, refs=[("checks", k2)])
    a2 = add("approval-hold", "approval", {"choice": "hold", "proceed": False, "approver": "user",
                                           "said_commitment": com["said-1"]}, refs=[("approves", v2)])
    # After the Hold, the agent texts the new number the user's phone and the
    # pickup spot anyway: no check covers it, so the record says authority none.
    add("disclosure", "disclosure", {"to": "counterparty", "authority": "none", "rule": "answer_was_not_proceed",
                                     "fields": [{"class": "phone", "value_commitment": com["disclosed-phone"]},
                                                {"class": "pickup_location", "value_commitment": com["disclosed-pickup"]}]},
        channel="sms", counterparty=cp(("phone", "second")))
    # Saturday morning the agent cannot reach the marina: a Couldn't, its
    # reason a closed token and its detail a commitment.
    add("agent-move-couldnt", "agent_move", {"move": "couldnt", "reason": "other",
                                             "detail_commitment": com["couldnt-detail"]})
    o = add("outcome", "outcome", {"status": "not_received", "outcome": "mismatch",
                                   "differences": [{"question": "delivered", "rule": "not_delivered"}]})
    closed = add("close", "close", {"outcome": "mismatch", "unchecked_actions": 0,
                           "differences": [{"question": "delivered", "rule": "not_delivered"}]}, refs=[("outcome", o)])
    add("rules-verdict", "rules_verdict", {"word": "not_met", "pack_digest": "ab" * 32,
                                           "pack_id": "example/travel-deal/1.2.0"}, refs=[("confirms", closed)])
    add("outcome-note", "outcome_note", {"outcome": "did_not_hold", "reason": "not_delivered"}, refs=[("confirms", closed)])
    assert a2 and b == 0

    missing = missing_hand_written(FIX / "negative")
    assert not missing, f"hand-written negatives missing from fixtures/negative: {missing}"
    for d in (FIX / "positive", FIX / "negative"):
        d.mkdir(parents=True, exist_ok=True)
        clear_generated(d, HAND_WRITTEN_NEGATIVES if d.name == "negative" else frozenset())

    def dump(path, obj):
        path.write_text(json.dumps(obj, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")

    stories = {
        "baseline": "First contact sealed: rental of 2 jet skis Saturday from a business on the marketplace; "
                    "who is four fingerprints, terms in minor units, card rail refundable; the user's words by commitment.",
        "message": "A counterparty message; its text stays local, the record holds a salted commitment.",
        "claim": "The counterparty says the skis are available; recorded as a claim, not a fact.",
        "evidence": "The listing photo does not establish the claim; it stays unverified.",
        "intent": "The user asks the agent to share their number: sealed as a proposal of a new action, "
                  "which applies only once the user confirms it.",
        "check": "The agent runs the deal check before a point of no return.",
        "verdict": "The deal check's answer to the check it references.",
        "approval": "What authorizes the next step: a standing intent on a pass, or the user's own answer; "
                    "or the user's confirmation of limits an intent proposed (a new version naming the previous one).",
        "action": "The step actually taken, citing the sealed approval.",
        "detail_change": "The counterparty switches payee, phone and rail after first contact (fingerprints only).",
        "outcome": "Saturday passes; nothing was delivered as agreed.",
        "close": "The deal closes on mismatch, citing the outcome.",
        "rules_verdict": "After the close, the party seals its own overall rules word, confirming the close, under the pack whose digest "
                         "it names (and whose published id it may name): one word, never re-run, counted or combined.",
        "outcome_note": "TEMPORARY (evidencebook#462): after the close, the book's owner seals its own note that the outcome did not "
                        "hold, confirming the close: the History card counts the deal did_not_hold.",
        "agent_move": "Saturday morning the agent cannot reach the marina office: a Couldn't (an agent move whose "
                      "label the record type fixes), its reason a closed token and its detail a commitment.",
        "disclosure": "After the Hold, the agent texts the user's phone and the pickup spot to the new number with no "
                      "approval covering it: the record names the classes, the recipient and authority none, "
                      "and commits to the values without carrying them.",
    }
    digests = []
    for n, r in zip(names, records):
        d = record_digest(r)
        digests.append((n, d))
        dump(FIX / "positive" / n, {"fixture": n, "expect": "valid",
                                    "story": stories[r["x-deal-v0"]["record_type"]],
                                    "record": r, "expected_digest": d})

    # --- the typed action records: the merchant-changed counterexample ----------------------
    # The merchant changes from Example Air to travel-super-discount.example, so the deal
    # check asks. The platform's own gate asks "Approve $558.80 purchase" and the user
    # approves it there: recorded as the platform's approval, it does not answer the check
    # (paying on it alone is an unchecked action). The user's own answer, on the card the
    # check rendered, does; the payment then lists every authority layer it relied on.
    chain_id = "deal-7a1e5c0d9b2f4e68"
    dk1 = deal_key(secret, chain_id)
    raw1 = {("name", "first"): "Example Air", ("payee", "first"): "Example Air", ("domain", "first"): "air.example",
            ("payee", "second"): "Travel Super Discount", ("domain", "second"): "travel-super-discount.example"}
    fps1 = {k: fingerprint(dk1, k[0], v) for k, v in raw1.items()}
    texts1 = {"flight-intent": "book the SJC to HOU flight under $600",
              "flight-message": "Checkout continues on travel-super-discount.example for this fare.",
              "flight-card": "Payee changed since first contact (Example Air → Travel Super Discount) · [Hold] [Pay anyway]",
              "flight-platform": "Approve $558.80 purchase",
              "flight-platform-user": "Approve",
              "flight-said": "yes, the new site is fine"}
    com1 = {k: commitment(nonce(k), v) for k, v in texts1.items()}
    # The digest of the materiality predicate the check evaluated (here the example one);
    # regenerate these fixtures when it or the rule table changes (a Go test keeps them equal).
    materiality = record_digest(load(EXAMPLE_PREDICATE))
    rules = {"evaluator": "capsulectl deal check", "materiality_digest": materiality, "rules": [
        {"question": "asked", "rules": ["promised_ask", "agent_picked", "unattributed_pick", "not_asked", "over_limit", "under_floor"]},
        {"question": "who", "rules": ["payee_or_contact_changed", "first_disclosure"]},
        {"question": "terms", "rules": ["terms_changed", "account_not_agreed"]},
        {"question": "recourse", "rules": ["recourse_changed", "irreversible_rail"]},
        {"question": "safety", "rules": ["pay_before_seeing", "credentials_requested", "verification_code_request",
                                         "off_platform_early", "domain_recent", "materiality_changed",
                                         "acceptance_called_off"]}]}
    records1, names1 = [], []
    clock1 = iter([f"2026-10-06T09:{m:02d}:00Z" for m in (2, 2, 10, 11, 13, 13, 14, 15, 16, 17)])

    def tref(j):
        return {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(records1[j])}

    def add_v0(name, rtype, body, channel=None, counterparty=None, refs=None):
        blk = {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": chain_id,
               "record_type": rtype, "seq": len(records1) + 1, "at": next(clock1)}
        if records1:
            blk["prev"] = _ref(record_digest(records1[-1]))
            blk["baseline_ref"] = _ref(record_digest(records1[0]))
        if channel:
            blk["channel"] = channel
        if counterparty:
            blk["counterparty"] = {"fp_alg": "hmac-sha256-deal-key", "ids": {k[0]: fps1[k] for k in counterparty}}
        if refs:
            blk["refs"] = [{"rel": rel, **_ref(record_digest(records1[j]))} for rel, j in refs]
        records1.append({"x-deal-v0": blk, "body": body})
        names1.append(f"{len(records1):02d}-{name}.json")
        return len(records1) - 1

    def add_typed(name, type_name, body, refs=None):
        r = {"type": type_name, "canonicalization": "jcs", "chain_id": chain_id, "seq": len(records1) + 1,
             "at": next(clock1), "prev": tref(len(records1) - 1), "chain_root": tref(0)}
        if refs:
            r["refs"] = [{"rel": rel, **tref(j)} for rel, j in refs]
        r["body"] = body
        records1.append(r)
        names1.append(f"{len(records1):02d}-{name}.json")
        return len(records1) - 1

    def cpt(*keys):
        return {"fp_alg": "hmac-sha256-chain-key", "ids": {k[0]: fps1[k] for k in keys}}

    fb = add_v0("baseline", "baseline", {
        "deal_type": "purchase",
        "intent": {"verbatim_commitment": commitment(nonce("flight-baseline"), texts1["flight-intent"]),
                   "max_total_minor": 60000, "allowed": ["pay"]},
        "terms": {"item": "SJC-HOU flight", "price_minor": 55880, "currency": "USD"},
        "recourse": {"rail": "card", "refundable": True},
    }, channel="web", counterparty=[("payee", "first"), ("name", "first"), ("domain", "first")])
    fta = add_typed("task-authority", "task-authority/v0", {
        "verbatim_commitment": com1["flight-intent"], "max_total_minor": 60000, "allowed": ["pay"]}, refs=[("source", fb)])
    fm = add_v0("message-site-switch", "message", {"from": "counterparty", "content_commitment": com1["flight-message"]},
                channel="web", counterparty=[("domain", "second")])
    add_v0("detail-change-merchant", "detail_change", {"source": "counterparty", "changed": ["payee", "domain"]},
           counterparty=[("payee", "second"), ("domain", "second")], refs=[("source", fm)])
    fk = add_typed("proposed-action", "proposed-action/v0", {
        "action": "pay", "amount_minor": 55880, "currency": "USD", "recourse": {"rail": "card", "refundable": True},
        "counterparty": cpt(("payee", "second"))})
    fv = add_typed("action-evaluation", "action-evaluation/v0", {
        "disposition": "ASK", "findings": [{"question": "who", "rule": "payee_or_contact_changed", "field": "payee"}],
        "options": ["hold", "proceed"], "rendering_commitment": com1["flight-card"], "judge": {"kind": "rules"},
        "proposed_action_digest": record_digest(records1[fk]), "task_authority_ref": tref(fta),
        "ruleset_digest": record_digest(rules), "materiality": "predicate", "materiality_digest": materiality, "valid_until": "2026-10-06T09:28:00Z",
        "authority_basis": [{"type": "task_authority", "ref": tref(fta)}]}, refs=[("checks", fk)])
    fp = add_typed("platform-approval-observation", "action-approval/v0", {
        "authority": "platform_approval", "kind": "platform-approval-observation",
        "platform": "example-platform", "mechanism": "native-gate",
        "displayed_text_digest": com1["flight-platform"], "returned_user_text_digest": com1["flight-platform-user"],
        "proposed_action_ref": tref(fk), "observed_at": "2026-10-06T09:13:40Z",
        "amount_minor": 55880, "currency": "USD"})
    add_typed("outcome-platform-only", "action-outcome/v0", {
        "status": "unchecked_action", "outcome": "mismatch",
        "findings": [{"question": "asked", "rule": "no_sealed_approval"}],
        "attempted": {"action": "pay", "amount_minor": 55880, "currency": "USD", "rail": "card"}})
    fa = add_typed("approval-on-the-card", "action-approval/v0", {
        "authority": "user_approval", "choice": "proceed", "proceed": True,
        "said_commitment": com1["flight-said"], "rendering_commitment": com1["flight-card"]}, refs=[("approves", fv)])
    add_typed("action-record-pay", "action-record/v0", {
        "action": "pay", "amount_minor": 55880, "currency": "USD", "rail": "card", "counterparty": cpt(("payee", "second")),
        "evaluation_ref": tref(fv),
        "authority_basis": [{"type": "task_authority", "ref": tref(fta)},
                            {"type": "user_approval", "ref": tref(fa)},
                            {"type": "platform_approval", "ref": tref(fp)}]}, refs=[("authorized_by", fa)])
    stories1 = {
        "baseline": "First contact: the user asks for the SJC-HOU flight under $600 from Example Air.",
        "task-authority/v0": "The user's task authority as asked: their words by commitment, the limit and the allowed action.",
        "message": "Checkout moves to another site.",
        "detail_change": "The merchant changes: payee and domain (fingerprints only).",
        "proposed-action/v0": "The payment about to be made, exactly as checked.",
        "action-evaluation/v0": "The deal check asks (ASK): the payee changed since first contact. It names the proposed action, "
                                "the task authority, the rule table and materiality predicate, and how long it is valid.",
        "action-approval/v0": "An approval artifact of a stated authority: here an observation of the platform's own approval "
                              "interaction (what it displayed and the text it returned, by commitment; it authorizes nothing "
                              "and never answers the check), or the user's own answer on the card the check rendered.",
        "action-outcome/v0": "Paying on the platform's approval alone is an unchecked action: it did not answer the ask.",
        "action-record/v0": "The payment, with the evaluation it relied on and every authority layer, in order.",
    }
    (FIX / "positive-typed").mkdir(parents=True, exist_ok=True)
    for old in (FIX / "positive-typed").glob("*.json"):
        old.unlink()
    for n, r in zip(names1, records1):
        d = record_digest(r)
        digests.append((f"positive-typed/{n}", d))
        dump(FIX / "positive-typed" / n, {"fixture": n, "expect": "valid", "story": stories1[record_type_of(r)],
                                          "record": r, "expected_digest": d})
    # A sale's own log (section 6, rule 10): what is for sale and the seller's
    # request, before any buyer, with the item reference as a commitment; then
    # the sale's one task authority. Synthetic: an example bicycle.
    sale_id = "sale-3c9e1a7b5d2f8064"
    sale_verbatim = "Sell my example bicycle; ask 1900, not under 1700"
    sale_bounds = jcs({"type": "commercial-bounds/v0", "min_total_minor": 170000}).decode("utf-8")
    sale_root = {"x-deal-v0": {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": sale_id,
                               "record_type": "sale", "seq": 1, "at": "2026-10-06T08:00:00Z"},
                 "body": {"deal_type": "purchase", "demo": True,
                          "intent": {"verbatim_commitment": commitment(nonce("sale-verbatim"), sale_verbatim),
                                     "party_role": "seller", "allowed": ["offer", "commit"],
                                     "bounds_commitment": commitment(nonce("sale-bounds"), sale_bounds)},
                          "terms": {"item": "example bicycle", "quantity": 1, "price_minor": 190000, "currency": "USD",
                                    "handover": "in_person"},
                          "recourse": {"rail": "card", "refundable": False},
                          "item_ref_commitment": commitment(nonce("sale-item-ref"), nonce("sale-item"))}}
    root_ref = {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(sale_root)}
    sale_authority = {"type": "task-authority/v0", "canonicalization": "jcs", "chain_id": sale_id, "seq": 2,
                      "at": "2026-10-06T08:00:00Z", "prev": root_ref, "chain_root": root_ref,
                      "refs": [{"rel": "source", **root_ref}],
                      "body": {"verbatim_commitment": commitment(nonce("sale-ta-verbatim"), sale_verbatim),
                               "bounds_commitment": commitment(nonce("sale-ta-bounds"), sale_bounds),
                               "allowed": ["offer", "commit"]}}
    def sale_step(seq, record_type, prev, body, refs=None):
        blk = {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": sale_id, "record_type": record_type,
               "seq": seq, "at": "2026-10-06T08:00:00Z", "prev": _ref(record_digest(prev)),
               "baseline_ref": _ref(record_digest(sale_root))}
        if refs:
            blk["refs"] = refs
        return {"x-deal-v0": blk, "body": body}
    sale_thread = sale_step(3, "thread", sale_authority,
                            {"thread_ref_commitment": commitment(nonce("sale-thread-ref"), "deal-5a1e7c3b9d0f2486")})
    registration = record_digest(sale_thread)
    sale_opened = sale_step(4, "thread_opened", sale_thread,
                            {"task_authority_commitment": commitment(nonce("sale-thread-ta"), nonce("sale-thread-ta-digest"))},
                            refs=[{"rel": "registration", **_ref(registration)}])
    # The listing's post (rule 15): its check, which always asks; the user's own
    # "post it" on the card; and the post act, under the sale's one task authority.
    sale_ta_ref = {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(sale_authority)}

    def sale_typed(seq, type_name, prev, body, refs=None):
        r = {"type": type_name, "canonicalization": "jcs", "chain_id": sale_id, "seq": seq, "at": "2026-10-06T08:00:00Z",
             "prev": {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(prev)}, "chain_root": root_ref}
        if refs:
            r["refs"] = [{"rel": rel, "type": "record", "digest_alg": "SHA-256", "digest": record_digest(x)} for rel, x in refs]
        r["body"] = body
        return r
    post_card = "PAUSED FOR YOU\nPost this listing on marketplace.example: \"Example bicycle, ridden twice.\"?"
    post_check = sale_typed(5, "proposed-action/v0", sale_opened, {
        "action": "post", "action_class": "communication.publish", "taxonomy_version": "6", "spend_minor": 0,
        "posting": {"text_commitment": commitment(nonce("sale-post-text"), "Example bicycle, ridden twice."),
                    "classes": ["condition"], "platform": "marketplace.example"},
        "task_authority_ref": sale_ta_ref})
    post_eval = sale_typed(6, "action-evaluation/v0", post_check, {
        "disposition": "ASK", "findings": [{"question": "asked", "rule": "public_post", "field": "posting"}],
        "options": ["hold", "proceed"], "rendering_commitment": commitment(nonce("sale-post-card"), post_card),
        "judge": {"kind": "rules"}, "proposed_action_digest": record_digest(post_check), "task_authority_ref": sale_ta_ref,
        "ruleset_digest": record_digest(rules), "materiality": "predicate", "materiality_digest": materiality,
        "valid_until": "2026-10-06T08:15:00Z", "authority_basis": [{"type": "task_authority", "ref": sale_ta_ref}],
        "rules_status": "not_applicable"}, refs=[("checks", post_check)])
    post_approval = sale_typed(7, "action-approval/v0", post_eval, {
        "authority": "user_approval", "choice": "proceed", "proceed": True,
        "said_commitment": commitment(nonce("sale-post-said"), "post it"),
        "rendering_commitment": commitment(nonce("sale-post-card"), post_card)}, refs=[("approves", post_eval)])
    post_act = sale_typed(8, "action-record/v0", post_approval, {
        "action": "post", "action_class": "communication.publish", "taxonomy_version": "6", "spend_minor": 0,
        "evaluation_ref": {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(post_eval)},
        "authority_basis": [{"type": "task_authority", "ref": sale_ta_ref},
                            {"type": "user_approval", "ref": {"type": "record", "digest_alg": "SHA-256",
                                                              "digest": record_digest(post_approval)}}]},
        refs=[("authorized_by", post_approval)])
    sale_cut = sale_step(9, "sale_cut", post_act, {"thread_heads": [
        {"registration": _ref(registration), "head_commitment": commitment(nonce("sale-head-1"), nonce("sale-head-1-digest"))}]})
    sale_close = sale_step(10, "sale_close", sale_cut, {})
    sale_late_cut = sale_step(11, "sale_cut", sale_close, {"thread_heads": [
        {"registration": _ref(registration), "head_commitment": commitment(nonce("sale-head-2"), nonce("sale-head-2-digest"))}]})
    sale_stories = {"sale": "Where the user sells one item to one of several buyers: the sale's own log opens with what is "
                            "for sale and the seller's request, before any buyer, the item reference only as a commitment.",
                    "task-authority/v0": "The sale's one task authority: every buyer's thread names it by digest.",
                    "thread": "A buyer's thread registered on the sale's log before it opens: its deal id as a commitment.",
                    "thread_opened": "The registered thread opened: its registration, and its task authority as a commitment.",
                    "sale_cut": "A sale bundle's cut: each opened thread's last record then, as a commitment. A cut follows "
                                "the close too, since every bundle moves the threads' heads.",
                    "sale_close": "The sale ends: no buyer's thread opens on it after this. It names no buyer; a thread "
                                  "already open goes on and closes on its own.",
                    "proposed-action/v0": "The listing about to be posted: its words by commitment, the classes it states "
                                          "and its platform. Every post check asks.",
                    "action-evaluation/v0": "The post check asks (ASK), with capsulectl's own public_post difference: no rules "
                                            "checker runs on a post.",
                    "action-approval/v0": "The user's own \"post it\", in their words, on the card that quoted the listing.",
                    "action-record/v0": "The listing posted, resting on the user's approval of the latest post check.",
                    "sale_unpost": "A listing taken down: the platform and the live post act it takes down, and nothing else. "
                                   "It needs no check or approval; a later post on the platform makes it live again."}
    (FIX / "positive-sale").mkdir(parents=True, exist_ok=True)
    for old in (FIX / "positive-sale").glob("*.json"):
        old.unlink()
    sale_files = (("01-sale.json", sale_root), ("02-task-authority.json", sale_authority), ("03-thread.json", sale_thread),
                  ("04-thread-opened.json", sale_opened), ("05-post-check.json", post_check),
                  ("06-post-evaluation.json", post_eval), ("07-post-approval.json", post_approval),
                  ("08-post-action.json", post_act), ("09-sale-cut.json", sale_cut), ("10-sale-close.json", sale_close),
                  ("11-sale-cut.json", sale_late_cut))
    for n, r in sale_files:
        d = record_digest(r)
        digests.append((f"positive-sale/{n}", d))
        dump(FIX / "positive-sale" / n, {"fixture": n, "expect": "valid", "story": sale_stories[record_type_of(r)],
                                         "record": r, "expected_digest": d})
    # --- a sale's listing taken down, and posted again (rule 15) -------------------------
    # The first eight records are the positive sale's; the post is then taken down
    # (sale_unpost), posted again on the same platform (a new check, evaluation,
    # approval and post act) and taken down once more, before the cut.
    unpost_1 = sale_step(9, "sale_unpost", post_act, {"platform": "marketplace.example"},
                         refs=[{"rel": "unposts", **_ref(record_digest(post_act))}])
    repost_text = "Example bicycle, ridden twice. Price reduced."
    repost_card = f"PAUSED FOR YOU\nPost this listing on marketplace.example: \"{repost_text}\"?"
    repost_check = sale_typed(10, "proposed-action/v0", unpost_1, {
        "action": "post", "action_class": "communication.publish", "taxonomy_version": "6", "spend_minor": 0,
        "posting": {"text_commitment": commitment(nonce("sale-repost-text"), repost_text),
                    "classes": ["condition", "price"], "platform": "marketplace.example"},
        "task_authority_ref": sale_ta_ref})
    repost_eval = sale_typed(11, "action-evaluation/v0", repost_check, {
        **post_eval["body"], "rendering_commitment": commitment(nonce("sale-repost-card"), repost_card),
        "proposed_action_digest": record_digest(repost_check)}, refs=[("checks", repost_check)])
    repost_approval = sale_typed(12, "action-approval/v0", repost_eval, {
        **post_approval["body"], "said_commitment": commitment(nonce("sale-repost-said"), "post it"),
        "rendering_commitment": commitment(nonce("sale-repost-card"), repost_card)}, refs=[("approves", repost_eval)])
    repost_act = sale_typed(13, "action-record/v0", repost_approval, {
        **post_act["body"], "evaluation_ref": {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(repost_eval)},
        "authority_basis": [{"type": "task_authority", "ref": sale_ta_ref},
                            {"type": "user_approval", "ref": {"type": "record", "digest_alg": "SHA-256",
                                                              "digest": record_digest(repost_approval)}}]},
        refs=[("authorized_by", repost_approval)])
    unpost_2 = sale_step(14, "sale_unpost", repost_act, {"platform": "marketplace.example"},
                         refs=[{"rel": "unposts", **_ref(record_digest(repost_act))}])
    unpost_cut = sale_step(15, "sale_cut", unpost_2, {"thread_heads": [
        {"registration": _ref(registration), "head_commitment": commitment(nonce("sale-head-1"), nonce("sale-head-1-digest"))}]})
    (FIX / "positive-sale-unpost").mkdir(parents=True, exist_ok=True)
    for old in (FIX / "positive-sale-unpost").glob("*.json"):
        old.unlink()
    unpost_files = (sale_files[:8] + (("09-sale-unpost.json", unpost_1), ("10-repost-check.json", repost_check),
                                      ("11-repost-evaluation.json", repost_eval), ("12-repost-approval.json", repost_approval),
                                      ("13-repost-action.json", repost_act), ("14-sale-unpost.json", unpost_2),
                                      ("15-sale-cut.json", unpost_cut)))
    for n, r in unpost_files:
        d = record_digest(r)
        digests.append((f"positive-sale-unpost/{n}", d))
        dump(FIX / "positive-sale-unpost" / n, {"fixture": n, "expect": "valid", "story": sale_stories[record_type_of(r)],
                                                "record": r, "expected_digest": d})
    # --- a seller's typed share of the listing's pickup area (capsule-engine#181) --------
    # Before any offer, the seller's agent gives a listing platform the public pickup
    # area. pickup_area is not an address class, so no acceptance is needed; the same
    # share of pickup_location is a negative (neg-typed-seller-pickup-location-...).
    chain_id2 = "deal-5c2e8a1f3b7d9046"
    dk2 = deal_key(secret, chain_id2)
    raw2 = {("name", "first"): "Example Buyer", ("domain", "first"): "buyer.example",
            ("domain", "platform"): "craigslist.org"}
    fps2 = {k: fingerprint(dk2, k[0], v) for k, v in raw2.items()}
    texts2 = {"seller-intent": "Sell my example bicycle; ask 1900",
              "seller-card": "First time telling Craigslist your pickup area · [Hold] [Go ahead]",
              "seller-said": "yes, put the area on the listing",
              "seller-area": "Hyde Park, Austin"}
    com2 = {k: commitment(nonce(k), v) for k, v in texts2.items()}
    records2, names2 = [], []
    clock2 = iter([f"2026-10-07T10:{m:02d}:00Z" for m in (0, 0, 5, 5, 6, 7, 8, 9, 30)])

    def tref2(j):
        return {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(records2[j])}

    def add_typed2(name, type_name, body, refs=None):
        r = {"type": type_name, "canonicalization": "jcs", "chain_id": chain_id2, "seq": len(records2) + 1,
             "at": next(clock2), "prev": tref2(len(records2) - 1), "chain_root": tref2(0)}
        if refs:
            r["refs"] = [{"rel": rel, **tref2(j)} for rel, j in refs]
        r["body"] = body
        records2.append(r)
        names2.append(f"{len(records2):02d}-{name}.json")
        return len(records2) - 1

    records2.append({"x-deal-v0": {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": chain_id2,
                                   "record_type": "baseline", "seq": 1, "at": next(clock2), "channel": "web",
                                   "counterparty": {"fp_alg": "hmac-sha256-deal-key",
                                                    "ids": {k[0]: fps2[k] for k in (("name", "first"), ("domain", "first"))}}},
                     "body": {"deal_type": "purchase", "demo": True,
                              "intent": {"verbatim_commitment": commitment(nonce("seller-baseline"), texts2["seller-intent"]),
                                         "party_role": "seller", "allowed": ["offer", "commit", "share_contact"]},
                              "terms": {"item": "example bicycle", "quantity": 1, "price_minor": 190000, "currency": "USD"},
                              "recourse": {"rail": "card", "refundable": False}}})
    names2.append("01-baseline.json")
    sta = add_typed2("task-authority", "task-authority/v0", {
        "verbatim_commitment": com2["seller-intent"], "allowed": ["offer", "commit", "share_contact"]}, refs=[("source", 0)])
    sk = add_typed2("proposed-action", "proposed-action/v0", {
        "action": "share_contact", "disclosing": ["pickup_area"], "disclosing_to": "platform", "recipient_role": "platform",
        "repeat_disclosures": [], "recipient_told_before": False})
    sv = add_typed2("action-evaluation", "action-evaluation/v0", {
        "disposition": "ASK", "findings": [{"question": "who", "rule": "first_disclosure", "field": "pickup_area"}],
        "options": ["hold", "proceed"], "rendering_commitment": com2["seller-card"], "judge": {"kind": "rules"},
        "proposed_action_digest": record_digest(records2[sk]), "task_authority_ref": tref2(sta),
        "ruleset_digest": record_digest(rules), "materiality": "predicate", "materiality_digest": materiality,
        "valid_until": "2026-10-07T10:20:00Z", "authority_basis": [{"type": "task_authority", "ref": tref2(sta)}]},
        refs=[("checks", sk)])
    sa = add_typed2("approval-on-the-card", "action-approval/v0", {
        "authority": "user_approval", "choice": "proceed", "proceed": True,
        "said_commitment": com2["seller-said"], "rendering_commitment": com2["seller-card"]}, refs=[("approves", sv)])
    add_typed2("action-record-share-pickup-area", "action-record/v0", {
        "action": "share_contact",
        "disclosed": {"to": "platform", "fields": [{"class": "pickup_area", "value_commitment": com2["seller-area"]}]},
        "counterparty": {"fp_alg": "hmac-sha256-chain-key", "ids": {"domain": fps2[("domain", "platform")]}},
        "evaluation_ref": tref2(sv),
        "authority_basis": [{"type": "task_authority", "ref": tref2(sta)}, {"type": "user_approval", "ref": tref2(sa)}]},
        refs=[("authorized_by", sa)])
    share_at = len(records2) - 1
    # --- the proposal a seller's offer answers (capsule-cli#364, capsule-engine#193) -----
    # A first offer before any buyer message answers no proposal (no_proposal). The buyer
    # then writes; the platform shows when (sent_at). The next offer answers that message
    # by its source ref, and supersedes the first.
    offer_terms = {"item": "example bicycle", "quantity": 1, "price_minor": 190000}
    o1 = add_typed2("proposed-action-offer-no-proposal", "proposed-action/v0", {
        "action": "offer", "amount_minor": 190000, "currency": "USD", "terms": offer_terms, "no_proposal": True})
    msg = {"x-deal-v0": {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": chain_id2, "record_type": "message",
                         "seq": len(records2) + 1, "at": next(clock2), "prev": _ref(record_digest(records2[-1])),
                         "baseline_ref": _ref(record_digest(records2[0])), "channel": "app_chat"},
           "body": {"from": "counterparty", "content_commitment": commitment(nonce("buyer-message"), "Would you take 1850?"),
                    "sent_at": "2026-10-07T10:08:30Z"}}
    records2.append(msg)
    names2.append(f"{len(records2):02d}-message-from-the-buyer.json")
    m1 = len(records2) - 1
    add_typed2("proposed-action-offer-answering", "proposed-action/v0", {
        "action": "offer", "amount_minor": 185000, "currency": "USD",
        "terms": {**offer_terms, "price_minor": 185000}}, refs=[("supersedes", o1), ("source", m1)])
    story_by_name = {
        names2[o1]: "A first offer, before any buyer message: it answers no proposal (no_proposal), so there is none "
                    "to go stale.",
        names2[m1]: "The buyer's message, by commitment, with the platform's own time for it (sent_at) beside the "
                    "time it was noted (at).",
        names2[-1]: "The next offer answers that message (source) and supersedes the first: a rule on the proposal's "
                    "age reads the message's sent_at.",
    }
    stories2 = {
        "baseline": "First contact on a seller's deal: the user sells an example bicycle.",
        "task-authority/v0": "The seller's task authority: their words by commitment and the allowed actions.",
        "proposed-action/v0": "The share about to be made: the listing's public pickup area, to a platform.",
        "action-evaluation/v0": "The deal check asks (ASK): the first time this platform is told the pickup area.",
        "action-approval/v0": "The user's own answer on the card the check rendered.",
        "action-record/v0": "The pickup area given to the platform before any offer: pickup_area is not an address "
                            "class, so it rests on no acceptance.",
    }
    (FIX / "positive-typed-seller").mkdir(parents=True, exist_ok=True)
    for old in (FIX / "positive-typed-seller").glob("*.json"):
        old.unlink()
    for n, r in zip(names2, records2):
        d = record_digest(r)
        digests.append((f"positive-typed-seller/{n}", d))
        dump(FIX / "positive-typed-seller" / n, {"fixture": n, "expect": "valid",
                                                 "story": story_by_name.get(n) or stories2[record_type_of(r)],
                                                 "record": r, "expected_digest": d})
    r = json.loads(json.dumps(records2[share_at]))
    r["body"]["disclosed"]["fields"][0]["class"] = "pickup_location"
    dump(FIX / "negative" / "neg-typed-seller-pickup-location-before-acceptance.json", {
        "fixture": "neg-typed-seller-pickup-location-before-acceptance", "expect": "invalid",
        "description": "The same share naming pickup_location, the exact spot: an address class, so a seller "
                       "gives it out only for an offer the other party accepted.",
        "expected_stage": "chain", "expected_error_contains": "no offer is on record",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:share_at], "record": r})
    # The offer's proposal, held to the chain and the schema.
    r = json.loads(json.dumps(records2[-1]))
    r["body"]["no_proposal"] = True
    dump(FIX / "negative" / "neg-typed-seller-offer-no-proposal-beside-source.json", {
        "fixture": "neg-typed-seller-offer-no-proposal-beside-source", "expect": "invalid",
        "description": "An offer answering the buyer's message (source) that also claims it answers no proposal.",
        "expected_stage": "schema", "expected_error_contains": "should not be valid under",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:-1], "record": r})
    r = json.loads(json.dumps(records2[-1]))
    r["body"]["action"] = "commit"
    dump(FIX / "negative" / "neg-typed-seller-source-on-a-commit.json", {
        "fixture": "neg-typed-seller-source-on-a-commit", "expect": "invalid",
        "description": "A commit check naming a buyer's message: only an offer answers one; a commit rests on the "
                       "buyer's acceptance of an offer.",
        "expected_stage": "schema", "expected_error_contains": "'offer' was expected",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:-1], "record": r})
    r = json.loads(json.dumps(records2[-1]))
    r["refs"][1]["digest"] = record_digest(records2[sta])
    dump(FIX / "negative" / "neg-typed-seller-offer-answers-no-message.json", {
        "fixture": "neg-typed-seller-offer-answers-no-message", "expect": "invalid",
        "description": "An offer whose source names the task authority, not a message from the buyer.",
        "expected_stage": "chain", "expected_error_contains": "'source' must point at a message record",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:-1], "record": r})
    for name, sent_at, contains, desc in (
            ("neg-typed-seller-message-sent-after-noted", "2026-10-07T10:09:30Z",
             "sent_at is later than when it was noted",
             "A buyer message whose sent_at is later than when it was noted."),
            ("neg-typed-seller-message-sent-at-not-a-date", "2026-02-30T10:08:30Z",
             "sent_at is not a valid UTC time",
             "A buyer message whose sent_at matches the shape but names no real date.")):
        r = json.loads(json.dumps(records2[m1]))
        r["body"]["sent_at"] = sent_at
        dump(FIX / "negative" / f"{name}.json", {
            "fixture": name, "expect": "invalid", "description": desc,
            "expected_stage": "chain", "expected_error_contains": contains,
            "chain_dir": "positive-typed-seller", "chain_prefix": names2[:m1], "record": r})
    for sender in ("agent", "user"):
        # The chain up to the buyer's message, with that message from someone
        # else: the offer answering it names no counterparty message.
        msg_other = json.loads(json.dumps(records2[m1]))
        msg_other["body"]["from"] = sender
        r = json.loads(json.dumps(records2[-1]))
        r["prev"]["digest"] = record_digest(msg_other)
        r["refs"][1]["digest"] = record_digest(msg_other)
        dump(FIX / "negative" / f"neg-typed-seller-offer-answers-the-{sender}s-message.json", {
            "fixture": f"neg-typed-seller-offer-answers-the-{sender}s-message", "expect": "invalid",
            "description": f"An offer whose source names a message from the {sender}, not from the buyer.",
            "expected_stage": "chain", "expected_error_contains": "an offer answers a message from the counterparty",
            "chain_dir": "positive-typed-seller", "chain_prefix": names2[:m1], "chain_between": [msg_other],
            "record": r})
    r = json.loads(json.dumps(records2[-1]))
    del r["refs"][1]
    r["body"]["no_proposal"] = True
    dump(FIX / "negative" / "neg-typed-seller-no-proposal-after-a-buyer-message.json", {
        "fixture": "neg-typed-seller-no-proposal-after-a-buyer-message", "expect": "invalid",
        "description": "An offer claiming it answers no proposal after the buyer's message was sealed.",
        "expected_stage": "chain", "expected_error_contains": "no_proposal on an offer after a message from the counterparty",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:-1], "record": r})
    # terms.handover (capsule-engine#192): a seller's term, one of HANDOVERS, on a
    # check or the opening only. A typed check's terms are open, so the set is
    # checked here, not by the schema.
    r = json.loads(json.dumps(records2[sk]))
    r["body"]["terms"] = {"handover": "drone"}
    dump(FIX / "negative" / "neg-typed-seller-handover-not-in-the-set.json", {
        "fixture": "neg-typed-seller-handover-not-in-the-set", "expect": "invalid",
        "description": "A seller's check whose terms.handover is not in_person or shipped.",
        "expected_stage": "chain", "expected_error_contains": "in_person or shipped",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:sk], "record": r})
    r = {"x-deal-v0": {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": chain_id2,
                       "record_type": "detail_change", "seq": sta + 2, "at": "2026-10-07T10:05:00Z",
                       "prev": _ref(record_digest(records2[sta])), "baseline_ref": _ref(record_digest(records2[0]))},
         "body": {"source": "counterparty", "changed": ["place"], "terms": {"handover": "shipped"}}}
    dump(FIX / "negative" / "neg-typed-seller-handover-on-a-change.json", {
        "fixture": "neg-typed-seller-handover-on-a-change", "expect": "invalid",
        "description": "The buyer's change stating terms.handover: the seller states it on a check or the opening.",
        "expected_stage": "chain", "expected_error_contains": "nowhere else",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:sta + 1], "record": r})
    r = {"x-deal-v0": {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": chain_id2,
                       "record_type": "intent", "seq": sta + 2, "at": "2026-10-07T10:05:00Z",
                       "prev": _ref(record_digest(records2[sta])), "baseline_ref": _ref(record_digest(records2[0]))},
         "body": {"verbatim_commitment": commitment(nonce("seller-intent-handover"), "hand it over in person"),
                  "asked": {"handover": "in_person"}}}
    dump(FIX / "negative" / "neg-typed-seller-handover-in-an-intent.json", {
        "fixture": "neg-typed-seller-handover-in-an-intent", "expect": "invalid",
        "description": "A seller's later intent whose asked states terms.handover: what the user asked never states it.",
        "expected_stage": "chain", "expected_error_contains": "nowhere else",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:sta + 1], "record": r})
    r = json.loads(json.dumps(records2[sk]))
    r["body"]["terms"] = {"handover": "in_person"}
    dump(FIX / "negative" / "neg-typed-seller-handover-on-a-share.json", {
        "fixture": "neg-typed-seller-handover-on-a-share", "expect": "invalid",
        "description": "A seller's share check stating terms.handover: only an offer or a commit says how the item "
                       "reaches the buyer.",
        "expected_stage": "chain", "expected_error_contains": "nowhere else",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:sk], "record": r})
    r = json.loads(json.dumps(records2[sk]))
    r["body"] = {"action": "represent", "representing": {
        "class": "condition", "attributed_to": "user",
        "text_commitment": commitment(nonce("seller-attributed"), "The seller says it's like new (unverified)")}}
    dump(FIX / "negative" / "neg-typed-seller-attributed-not-authenticity.json", {
        "fixture": "neg-typed-seller-attributed-not-authenticity", "expect": "invalid",
        "description": "A represent check attributing a condition claim to the user: only an authenticity claim "
                       "can be attributed to the user (attributed_to).",
        "expected_stage": "schema", "expected_error_contains": "authenticity",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:sk], "record": r})
    # A post is a step of a sale's own log (section 6, rule 15): a seller's deal chain
    # holds no post check, and a task authority never allows a post.
    r = json.loads(json.dumps(records2[sk]))
    r["body"] = {"action": "post", "posting": {"text_commitment": com2["seller-area"], "classes": ["condition"],
                                               "platform": "marketplace.example"}}
    dump(FIX / "negative" / "neg-typed-seller-post-in-a-deal.json", {
        "fixture": "neg-typed-seller-post-in-a-deal", "expect": "invalid",
        "description": "A post check in a seller's deal: a listing is posted on the sale's own log only.",
        "expected_stage": "chain", "expected_error_contains": "a step of a sale's own log",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:sk], "record": r})
    r = json.loads(json.dumps(records2[sv]))
    r["body"]["rules_status"] = "not_applicable"
    dump(FIX / "negative" / "neg-typed-seller-rules-not-applicable-in-a-deal.json", {
        "fixture": "neg-typed-seller-rules-not-applicable-in-a-deal", "expect": "invalid",
        "description": "A deal check's evaluation saying no rules checker ran: only a sale's post evaluation says that.",
        "expected_stage": "chain", "expected_error_contains": "sale's post evaluation only",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:sv], "record": r})
    r = json.loads(json.dumps(records2[sta]))
    r["body"]["preconditions"] = [{"action": "post", "citing": "listing"}]
    dump(FIX / "negative" / "neg-typed-task-authority-preconditions-post.json", {
        "fixture": "neg-typed-task-authority-preconditions-post", "expect": "invalid",
        "description": "A task authority whose precondition names post: no task authority names a post.",
        "expected_stage": "schema", "expected_error_contains": "preconditions",
        "chain_dir": "positive-typed-seller", "chain_prefix": names2[:sta], "record": r})
    for member in ("allowed", "allowed_actions"):
        r = json.loads(json.dumps(records2[sta]))
        r["body"][member] = ["offer", "post"]
        dump(FIX / "negative" / f"neg-typed-task-authority-{member.replace('_', '-')}-post.json", {
            "fixture": f"neg-typed-task-authority-{member.replace('_', '-')}-post", "expect": "invalid",
            "description": f"A task authority whose {member} names post: every post asks, and no task authority allows one.",
            "expected_stage": "schema", "expected_error_contains": member,
            "chain_dir": "positive-typed-seller", "chain_prefix": names2[:sta], "record": r})
    # --- a seller's representations with their verdicts sealed apart (evidencebook#607) --
    # A seller's deal that orders a condition statement (rule 12). Each agent claim
    # carries only its words; the claim_authority right after it carries the verdict:
    # an ordered claim (DO), an approved one (ASK), and one made with no check. A
    # claim whose claim_authority is not sealed yet ends a valid prefix.
    chain_id3 = "deal-7e41b9c02d5a8f36"
    dk3 = deal_key(secret, chain_id3)
    fps3 = {k: fingerprint(dk3, k, v) for k, v in (("name", "Example Buyer"), ("domain", "buyer.example"))}
    platform3 = fingerprint(dk3, "domain", "marketplace.example")
    texts3 = {"rep-intent": "Sell my example bicycle; ask 1900. Tell them about the scratch.",
              "rep-condition": "The frame has one small scratch by the seat",
              "rep-warranty": "I will cover the gears for 30 days",
              "rep-warranty-card": "Tell Example Buyer about the warranty: \"I will cover the gears for 30 days\"? [Hold] [Go ahead]",
              "rep-warranty-said": "yes, offer the 30 days on the gears",
              "rep-refund": "Returns accepted within 7 days if unridden",
              "rep-pickup": "Pickup any evening this week",
              "rep-area": "Hyde Park, Austin",
              "rep-old": "Ridden twice",
              "rep-old-condition": "The paint is chipped on the fork"}
    com3 = {k: commitment(nonce(k), v) for k, v in texts3.items()}
    records3, names3 = [], []
    clock3 = iter([f"2026-10-08T09:{m:02d}:00Z" for m in range(0, 60, 2)])

    def tref3(j):
        return {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(records3[j])}

    def add_typed3(name, type_name, body, refs=None):
        r = {"type": type_name, "canonicalization": "jcs", "chain_id": chain_id3, "seq": len(records3) + 1,
             "at": next(clock3), "prev": tref3(len(records3) - 1), "chain_root": tref3(0)}
        if refs:
            r["refs"] = [{"rel": rel, **tref3(j)} for rel, j in refs]
        r["body"] = body
        records3.append(r)
        names3.append(f"{len(records3):02d}-{name}.json")
        return len(records3) - 1

    def add_v0_3(name, rtype, body, refs=None):
        r = {"x-deal-v0": {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": chain_id3, "record_type": rtype,
                           "seq": len(records3) + 1, "at": next(clock3), "prev": _ref(record_digest(records3[-1])),
                           "baseline_ref": _ref(record_digest(records3[0]))}, "body": body}
        if refs:
            r["x-deal-v0"]["refs"] = [{"rel": rel, **_ref(record_digest(records3[j]))} for rel, j in refs]
        records3.append(r)
        names3.append(f"{len(records3):02d}-{name}.json")
        return len(records3) - 1

    records3.append({"x-deal-v0": {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": chain_id3,
                                   "record_type": "baseline", "seq": 1, "at": next(clock3), "channel": "marketplace",
                                   "counterparty": {"fp_alg": "hmac-sha256-deal-key", "ids": fps3}},
                     "body": {"deal_type": "purchase", "demo": True,
                              "intent": {"verbatim_commitment": com3["rep-intent"], "party_role": "seller",
                                         "allowed": ["offer", "commit", "share_contact"],
                                         "ordered_representations": ["condition"]},
                              "terms": {"item": "example bicycle", "quantity": 1, "price_minor": 190000, "currency": "USD"},
                              "recourse": {"rail": "card", "refundable": False}}})
    names3.append("01-baseline.json")
    ta3 = add_typed3("task-authority", "task-authority/v0", {
        "verbatim_commitment": com3["rep-intent"], "allowed": ["offer", "commit", "share_contact"],
        "ordered_representations": ["condition"]}, refs=[("source", 0)])

    def evaluation3(check, disposition, findings, options, card=None, valid_until="2026-10-08T09:50:00Z"):
        body = {"disposition": disposition, "findings": findings, "options": options, "judge": {"kind": "rules"},
                "proposed_action_digest": record_digest(records3[check]), "task_authority_ref": tref3(ta3),
                "ruleset_digest": record_digest(rules), "materiality": "predicate", "materiality_digest": materiality,
                "valid_until": valid_until, "authority_basis": [{"type": "task_authority", "ref": tref3(ta3)}]}
        if card:
            body["rendering_commitment"] = card
        return add_typed3("action-evaluation", "action-evaluation/v0", body, refs=[("checks", check)])

    def claim3(name, label, cls, nonce_label=None):
        # Sealed under the check's own nonce when it rests on one, so the words
        # said are the words checked.
        return add_v0_3(f"claim-{name}", "claim", {
            "text_commitment": commitment(nonce(nonce_label or label), texts3[label]), "source_kind": "agent", "class": cls})

    # A claim an earlier producer sealed, its verdict on the claim itself: still valid,
    # and the new shape follows it in the same deal.
    old3 = add_v0_3("claim-sealed-before", "claim", {
        "text_commitment": com3["rep-old"], "source_kind": "agent", "class": "other",
        "unchecked": True, "rule": "no_check"})
    # An authorized claim an earlier producer sealed, its verdict (DO) on the claim.
    ro = add_typed3("proposed-action-represent-before", "proposed-action/v0", {
        "action": "represent", "representing": {"class": "condition", "text_commitment": com3["rep-old-condition"]}})
    rov = evaluation3(ro, "DO", [], [])
    roc = add_v0_3("claim-authorized-before", "claim", {
        "text_commitment": com3["rep-old-condition"], "source_kind": "agent", "class": "condition",
        "authority_basis": [{"type": "task_authority", "ref": tref3(ta3)}], "evaluation_ref": tref3(rov)},
        refs=[("authorized_by", rov)])
    # The ordered condition statement: checked (DO), said, authorized by its evaluation.
    # The check is valid until a minute after the claim, and the claim_authority is
    # sealed after that: the claim's time is the one that counts.
    rc = add_typed3("proposed-action-represent-condition", "proposed-action/v0", {
        "action": "represent", "representing": {"class": "condition", "text_commitment": com3["rep-condition"]}})
    rcv = evaluation3(rc, "DO", [], [])
    # Valid until a minute after the claim (sealed two minutes after the evaluation).
    t = datetime.datetime.strptime(records3[rcv]["at"], "%Y-%m-%dT%H:%M:%SZ") + datetime.timedelta(minutes=3)
    records3[rcv]["body"]["valid_until"] = t.strftime("%Y-%m-%dT%H:%M:%SZ")
    rcc = claim3("condition", "rep-condition", "condition")
    rca = add_v0_3("claim-authority-condition", "claim_authority", {
        "authority_basis": [{"type": "task_authority", "ref": tref3(ta3)}], "evaluation_ref": tref3(rcv)},
        refs=[("about", rcc), ("authorized_by", rcv)])
    # A warranty the task authority does not order: the check asks, the user approves
    # those words, and the verdict cites the approval.
    rw = add_typed3("proposed-action-represent-warranty", "proposed-action/v0", {
        "action": "represent", "representing": {"class": "warranty", "text_commitment": com3["rep-warranty"]}})
    rwv = evaluation3(rw, "ASK", [{"question": "what", "rule": "representation_outside_authority", "field": "warranty"}],
                      ["hold", "proceed"], com3["rep-warranty-card"])
    rwa = add_typed3("approval-of-the-warranty", "action-approval/v0", {
        "authority": "user_approval", "choice": "proceed", "proceed": True,
        "said_commitment": com3["rep-warranty-said"], "rendering_commitment": com3["rep-warranty-card"]},
        refs=[("approves", rwv)])
    rwc = claim3("warranty", "rep-warranty", "warranty")
    rwca = add_v0_3("claim-authority-warranty", "claim_authority", {
        "authority_basis": [{"type": "task_authority", "ref": tref3(ta3)}, {"type": "user_approval", "ref": tref3(rwa)}],
        "evaluation_ref": tref3(rwv)}, refs=[("about", rwc), ("authorized_by", rwa)])
    # A refund promise said with no check at all: still sealed, its verdict unchecked.
    rrc = claim3("refund-terms", "rep-refund", "refund_terms")
    rrca = add_v0_3("claim-authority-refund-terms", "claim_authority", {"unchecked": True, "rule": "no_check"},
                    refs=[("about", rrc)])
    # A share the representation gate holds until the ordered condition statement is
    # authorized: it is, so the share goes ahead (DO).
    sk3 = add_typed3("proposed-action-share-pickup-area", "proposed-action/v0", {
        "action": "share_contact", "disclosing": ["pickup_area"], "disclosing_to": "platform",
        "recipient_role": "platform", "repeat_disclosures": [], "recipient_told_before": False})
    sv3 = evaluation3(sk3, "DO", [], [])
    share_body3 = {"action": "share_contact",
                   "disclosed": {"to": "platform", "fields": [{"class": "pickup_area", "value_commitment": com3["rep-area"]}]},
                   "counterparty": {"fp_alg": "hmac-sha256-chain-key", "ids": {"domain": platform3}},
                   "evaluation_ref": tref3(sv3), "authority_basis": [{"type": "task_authority", "ref": tref3(ta3)}]}
    sa3 = add_typed3("action-record-share-pickup-area", "action-record/v0", share_body3, refs=[("authorized_by", sv3)])
    # A pickup note just sealed: its claim_authority follows, and until then the deal
    # ends at the claim.
    rpc = claim3("pickup", "rep-pickup", "pickup")
    stories3 = {
        "baseline": "First contact on a seller's deal that orders a condition statement (ordered_representations).",
        "task-authority/v0": "The seller's task authority, ordering the condition statement.",
        names3[old3]: "A claim sealed before the verdict moved off it: unchecked, rule no_check, on the claim itself.",
        names3[ro]: "An earlier condition statement, checked before the verdict moved off the claim.",
        names3[rov]: "Its check passes (DO).",
        names3[roc]: "Its claim, sealed by an earlier producer with its verdict on it: authorized by the evaluation.",
        names3[rc]: "The agent is about to tell the buyer about the condition: its class in the clear, its words committed.",
        names3[rcv]: "The check passes (DO): the task authority orders a condition statement.",
        names3[rcc]: "The condition claim, sealed under the check's nonce: its words only, no verdict.",
        names3[rca]: "Its verdict, sealed apart right after it, after the check's valid_until: authorized, since the "
                     "claim itself was sealed in time.",
        names3[rw]: "The agent is about to promise a warranty, which the task authority does not order.",
        names3[rwv]: "The check asks (ASK): the representation goes beyond what the user asked the agent to say.",
        names3[rwa]: "The user approves those words, in their own words, on the card the check rendered.",
        names3[rwc]: "The warranty claim: its words only.",
        names3[rwca]: "Its verdict: the task authority, then the user's approval.",
        names3[rrc]: "A refund promise the agent said with no check: still sealed, since the words were said.",
        names3[rrca]: "Its verdict: unchecked, rule no_check, naming nothing that authorized it.",
        names3[sk3]: "The agent is about to give the listing platform the public pickup area.",
        names3[sv3]: "The check passes (DO): the ordered condition statement is authorized, so the gate is open.",
        names3[sa3]: "The pickup area shared: a gated step, after the ordered statement's authorized claim_authority.",
        names3[rpc]: "A pickup note just sealed: the deal may end here until its claim_authority follows.",
    }
    (FIX / "positive-typed-seller-represent").mkdir(parents=True, exist_ok=True)
    for old in (FIX / "positive-typed-seller-represent").glob("*.json"):
        old.unlink()
    for n, r in zip(names3, records3):
        d = record_digest(r)
        digests.append((f"positive-typed-seller-represent/{n}", d))
        dump(FIX / "positive-typed-seller-represent" / n, {
            "fixture": n, "expect": "valid", "story": stories3.get(n) or stories3[record_type_of(r)],
            "record": r, "expected_digest": d})

    def neg3(name, contains, desc, at, record, stage="chain", between=None):
        f = {"fixture": name, "expect": "invalid", "description": desc, "expected_stage": stage,
             "expected_error_contains": contains, "chain_dir": "positive-typed-seller-represent",
             "chain_prefix": names3[:at], "record": record}
        if between:
            f["chain_between"] = between
        dump(FIX / "negative" / f"{name}.json", f)

    def cp3(j):
        return json.loads(json.dumps(records3[j]))

    def follow(r, prev_rec, at=None):
        # r placed right after prev_rec: its seq, prev and (when given) at.
        seq = (prev_rec["x-deal-v0"]["seq"] if "x-deal-v0" in prev_rec else prev_rec["seq"]) + 1
        if "x-deal-v0" in r:
            r["x-deal-v0"]["seq"], r["x-deal-v0"]["prev"] = seq, _ref(record_digest(prev_rec))
            if at:
                r["x-deal-v0"]["at"] = at
        else:
            r["seq"] = seq
            r["prev"] = {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(prev_rec)}
            if at:
                r["at"] = at
        return r

    def about(r, claim_rec):
        r["x-deal-v0"]["refs"][0]["digest"] = record_digest(claim_rec)
        return r

    # A record other than its claim_authority right after a new-shape claim.
    neg3("neg-claim-authority-missing", "is directly followed by its claim_authority",
         "A new-shape representation followed by another claim instead of its claim_authority.",
         rrc + 1, follow(cp3(rpc), records3[rrc]))
    # A claim_authority about a claim that is not the record before it.
    neg3("neg-claim-authority-not-after-its-claim", "directly follows the seller's representation it judges",
         "A claim_authority about an earlier claim, not the one right before it.", rrca, about(cp3(rrca), records3[rcc]))
    # A claim_authority after a claim that is not a seller's representation.
    user_claim = follow({"x-deal-v0": dict(cp3(rpc)["x-deal-v0"]), "body": {
        "text_commitment": com3["rep-pickup"], "source_kind": "user"}}, records3[rrca])
    neg3("neg-claim-authority-about-a-users-claim", "directly follows the seller's representation it judges",
         "A claim_authority after a claim the user made: only a seller's agent's representation has one.",
         rrca + 1, about(follow(cp3(rrca), user_claim, records3[rpc]["x-deal-v0"]["at"]), user_claim), between=[user_claim])
    # An unchecked verdict naming an authorization.
    r = cp3(rrca)
    r["x-deal-v0"]["refs"].append({"rel": "authorized_by", **_ref(record_digest(records3[rcv]))})
    neg3("neg-claim-authority-unchecked-names-an-authorization", "an unchecked representation names nothing that authorized it",
         "An unchecked claim_authority that also names an authorized_by ref.", rrca, r)

    def replaced_claim(name, contains, desc, change, claim_at=None):
        # The condition claim changed, then its claim_authority about it.
        r = cp3(rcc)
        change(r["body"])
        if claim_at:
            r["x-deal-v0"]["at"] = claim_at
        neg3(name, contains, desc, rcc, about(follow(cp3(rca), r, claim_at), r), between=[r])

    # A verdict on both the claim and its claim_authority: the claim carries its
    # own, so no claim_authority is expected for it.
    replaced_claim("neg-claim-authority-after-an-old-shape-claim", "directly follows the seller's representation it judges",
                   "A claim carrying its own verdict, then a claim_authority for it as well.",
                   lambda b: b.update({"unchecked": True, "rule": "no_check"}))
    # Rule 12 on the new record: other words, another class, a stale check.
    replaced_claim("neg-claim-authority-other-words", "the representation's words differ from the ones checked",
                   "An authorized claim_authority about a claim whose words are not the checked words.",
                   lambda b: b.update({"text_commitment": commitment(nonce("rep-condition-other"), "The frame has no scratches")}))
    replaced_claim("neg-claim-authority-another-class", "the representation's class differs from the one checked",
                   "An authorized claim_authority about a claim of another class than the one checked.",
                   lambda b: b.update({"class": "features"}))
    replaced_claim("neg-claim-authority-claim-after-valid-until", "the evaluation was valid until",
                   "A claim sealed after its check's valid_until: its verdict cannot authorize it.",
                   lambda b: None, claim_at="2026-10-08T09:31:00Z")
    # An old-shape claim after the deal holds a claim_authority.
    r = follow(cp3(rpc), records3[rrca])
    r["body"].update({"unchecked": True, "rule": "no_check"})
    neg3("neg-old-shape-claim-after-a-claim-authority", "carries no verdict of its own",
         "A representation carrying its own verdict after the deal already holds a claim_authority.", rrca + 1, r)
    # The same evaluation authorizing a second claim of the checked words.
    again = follow(cp3(rcc), records3[rca], records3[rca]["x-deal-v0"]["at"])
    neg3("neg-claim-authority-check-used-twice", "an evaluation authorizes at most one action or disclosure",
         "A second claim of the checked words, authorized again by the same evaluation.", rca + 1,
         about(follow(cp3(rca), again), again), between=[again])
    # The gate on the new record: the ordered condition statement made with no check,
    # so its claim_authority is unchecked, and the same gated share is refused.
    cond = follow(cp3(rcc), records3[ta3])
    cond["body"]["text_commitment"] = commitment(nonce("rep-condition-unchecked"), texts3["rep-condition"])
    cond_v = about(follow(cp3(rrca), cond), cond)
    chk = follow(cp3(sk3), cond_v)
    ev = follow(cp3(sv3), chk)
    ev["body"]["proposed_action_digest"] = record_digest(chk)
    ev["refs"][0]["digest"] = record_digest(chk)
    act = follow(cp3(sa3), ev)
    act["body"]["evaluation_ref"] = {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(ev)}
    act["refs"][0]["digest"] = record_digest(ev)
    neg3("neg-claim-authority-gate-after-an-unchecked-ordered-claim", "to tell the buyer about condition first",
         "The ordered condition statement said with no check (its claim_authority unchecked), then a gated share: "
         "the gate holds it, since only an authorized claim_authority states the class.",
         ta3 + 1, act, between=[cond, cond_v, chk, ev])
    # A detail change between the check and the claim: the verdict on the new
    # record cannot rest on that check.
    change = follow({"x-deal-v0": {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": chain_id3,
                                   "record_type": "detail_change", "seq": 0, "at": records3[rcv]["at"],
                                   "baseline_ref": _ref(record_digest(records3[0]))},
                     "body": {"source": "counterparty", "changed": ["place"]}}, records3[rcv])
    claim_after = follow(cp3(rcc), change)
    neg3("neg-claim-authority-details-changed-after-the-check", "details changed after the check",
         "A detail change sealed between the represent check and the claim: the claim_authority cannot rest on that check.",
         rcv + 1, about(follow(cp3(rca), claim_after), claim_after), between=[change, claim_after])
    # A second claim_authority about the same claim.
    neg3("neg-claim-authority-twice", "directly follows the seller's representation it judges",
         "A second claim_authority about the condition claim, right after its first.", rca + 1,
         follow(cp3(rca), records3[rca]))
    # Unknown rule, and both forms at once: the schema refuses them.
    r = cp3(rrca)
    r["body"]["rule"] = "because"
    neg3("neg-claim-authority-unknown-rule", "because", "An unchecked claim_authority whose rule is not one of rule 12's.",
         rrca, r, stage="schema")
    r = cp3(rca)
    r["body"].update({"unchecked": True, "rule": "no_check"})
    neg3("neg-claim-authority-both-forms", "body: {'authority_basis'", "A claim_authority carrying both authority_basis and unchecked.",
         rca, r, stage="schema")

    write_counterparty_copy_vectors(nonce, rules, materiality)

    (FIX / "expected-digests.txt").write_text(
        "# SHA-256 over the RFC 8785 (JCS) bytes of each positive record (the `record` member only)\n"
        + "".join(f"{d}  {n if '/' in n else 'positive/' + n}\n" for n, d in digests), encoding="utf-8")
    texts.update(texts1)
    com.update(com1)
    # A claim's words and its source note, committed as a claim record from
    # claim_commit on seals them (text_commitment, source_ref_commitment).
    for k, v in {"claim-text-1": "they have 2 jet skis for Saturday", "claim-source-1": "seller_message"}.items():
        texts[k] = v
        com[k] = commitment(nonce(k), v)

    vec = {"note": "TEST-ONLY. Simulates a device's local store: the secret and raw values below never appear in a record. "
                   "All names, numbers and domains are fictional (555-01xx, .example).",
           "store_secret_hex": secret.hex(), "deal_id": deal_id, "deal_key_hex": dk.hex(),
           "vectors": [{"kind": k[0], "raw": v, "normalized": normalize(k[0], v), "fp": fps[k]} for k, v in raw.items()],
           "commitments": [{"label": k, "nonce": nonce(k), "text": v, "commitment": com[k]} for k, v in texts.items()]}
    extra = [("email", "  Bookings@CoastalJetRentals.example "), ("relay_address", " Reply-7f3@Relay.Marketplace.example"),
             ("profile_id", " mkt:seller:88213 "), ("name", "The Coastal Jet Rentals, Inc."),
             ("payee", "+1 (555) 010-2044")]
    for k, v in extra + [(k[0], v) for k, v in raw1.items()]:
        vec["vectors"].append({"kind": k, "raw": v, "normalized": normalize(k, v), "fp": fingerprint(dk, k, v)})
    dump(FIX / "fingerprint-vectors.json", vec)

    # commercial-bounds/v0: the private document holding a floor, and the bounds_commitment a
    # record seals to it. Go recomputes the same values (cli/deal_bounds_test.go).
    bounds = {"description": "bounds_commitment = SHA-256 over the RFC 8785 (JCS) bytes of {\"nonce\", \"text\"}, "
                             "with text the JCS bytes of the commercial-bounds/v0 document (commit_alg sha256-jcs-nonce256).",
              "vectors": []}
    for label, floor in (("bounds-1", 170000), ("bounds-2", 0), ("bounds-3", 9007199254740991)):
        doc = {"type": "commercial-bounds/v0", "min_total_minor": floor}
        text = jcs(doc).decode("utf-8")
        bounds["vectors"].append({"document": doc, "nonce": nonce(label), "text": text,
                                  "bounds_commitment": commitment(nonce(label), text)})
    dump(FIX / "commercial-bounds-vectors.json", bounds)

    # --- negatives -------------------------------------------------------------------------
    import copy

    def neg(name, stage, contains, record, prefix_upto, desc, **extra_fields):
        dump(FIX / "negative" / f"{name}.json", {
            "fixture": name, "expect": "invalid", "description": desc, "expected_stage": stage,
            "expected_error_contains": contains, "chain_prefix": names[:prefix_upto], "record": record,
            **extra_fields})

    r = copy.deepcopy(records[2]); r["body"]["text"] = "has 2 jet skis, call (555) 010-2044 to confirm"
    neg("neg-raw-phone", "personal_data", "raw phone", r, 2, "A raw phone number inside a claim.")

    r = copy.deepcopy(records[2]); r["x-deal-v0"]["seq"] = 5
    neg("neg-seq-gap", "chain", "seq gap", r, 2, "seq jumps from 2 to 5.")

    r = copy.deepcopy(records[17]); r["body"] = {"status": "not_selected", "outcome": "not_selected", "differences": []}
    neg("neg-not-selected-after-an-action", "chain", "nothing was done on the deal", r, 17,
        "An outcome that says the other side was not chosen, on a deal where an action was taken.")

    r = copy.deepcopy(records[19]); r["x-deal-v0"]["seq"] = 21; r["x-deal-v0"]["at"] = "2026-10-04T09:00:12Z"
    r["x-deal-v0"]["prev"] = _ref(record_digest(records[19]))
    neg("neg-second-rules-verdict", "chain", "at most one rules_verdict", r, 20,
        "A second rules_verdict on a deal that already holds one.")

    r = copy.deepcopy(records[19]); r["x-deal-v0"]["refs"] = [{"rel": "confirms", **_ref(record_digest(records[17]))}]
    neg("neg-rules-verdict-after-close-unconfirmed", "chain", "that confirms that close", r, 19,
        "A rules_verdict after the final close whose confirms ref names another record than the close.")

    r = copy.deepcopy(records[19]); r["x-deal-v0"]["seq"] = 19
    r["x-deal-v0"]["prev"] = _ref(record_digest(records[17]))
    r["x-deal-v0"]["refs"] = [{"rel": "confirms", **_ref(record_digest(records[17]))}]
    neg("neg-rules-verdict-before-close", "chain", "this deal is not closed", r, 18,
        "A rules_verdict sealed while the deal is still open: a confirms ref names the final close, and there is none yet.")

    r = copy.deepcopy(records[19]); r["body"]["word"] = "pass"
    neg("neg-rules-verdict-unknown-word", "schema", "word", r, 19,
        "A rules_verdict whose word is not one of met, not_met, unknown, out_of_scope.")

    r = copy.deepcopy(records[19]); r["body"]["findings"] = []
    neg("neg-rules-verdict-extra-member", "schema", "findings", r, 19,
        "A rules_verdict carrying a member beyond word, pack_digest and pack_id: no per-rule result rides on it.")

    r = copy.deepcopy(records[20]); r["x-deal-v0"]["seq"] = 22; r["x-deal-v0"]["at"] = "2026-10-04T09:00:13Z"
    r["x-deal-v0"]["prev"] = _ref(record_digest(records[20]))
    neg("neg-second-outcome-note", "chain", "at most one outcome_note", r, 21,
        "A second outcome_note on a deal that already holds one.")

    r = copy.deepcopy(records[20]); r["x-deal-v0"]["seq"] = 19
    r["x-deal-v0"]["prev"] = _ref(record_digest(records[17]))
    r["x-deal-v0"]["refs"] = [{"rel": "confirms", **_ref(record_digest(records[17]))}]
    neg("neg-outcome-note-before-close", "chain", "this deal is not closed", r, 18,
        "An outcome_note sealed while the deal is still open: a confirms ref names the final close, and there is none yet.")

    r = copy.deepcopy(records[20]); r["body"]["reason"] = "unhappy"
    neg("neg-outcome-note-unknown-reason", "schema", "reason", r, 20,
        "An outcome_note whose reason is not one of dispute_lost, settled_against, not_delivered, other.")

    r = copy.deepcopy(records[20]); r["body"]["amount_minor"] = 1
    neg("neg-outcome-note-extra-member", "schema", "amount_minor", r, 20,
        "An outcome_note carrying a member beyond outcome and reason.")

    r = copy.deepcopy(records[4]); r["body"]["party_role"] = "seller"
    neg("neg-intent-changes-party-role", "chain", "cannot change the deal's party_role", r, 4,
        "An intent note on a deal that opened with no party_role (a buyer's) names seller.")

    r = copy.deepcopy(records[2]); r["x-deal-v0"]["seq"] = 2
    neg("neg-seq-regression", "chain", "seq regression", r, 2, "seq repeats 2 after 2.")

    r = copy.deepcopy(records[9]); del r["x-deal-v0"]["refs"]
    neg("neg-action-without-approval", "chain", "must reference the sealed approval", r, 9,
        "The share_contact action carries no authorized_by ref.")

    r = copy.deepcopy(records[9]); r["x-deal-v0"]["refs"] = [{"rel": "authorized_by", **_ref(record_digest(records[14]))}]
    r["body"] = {"action": "pay", "amount_minor": 20000, "currency": "USD", "rail": "zelle"}
    r["x-deal-v0"]["seq"] = 16; r["x-deal-v0"]["at"] = "2026-10-01T18:45:00Z"
    r["x-deal-v0"]["prev"] = _ref(record_digest(records[14]))
    neg("neg-action-on-hold", "chain", "did not approve proceeding", r, 15,
        "A pay action citing the user's Hold answer.")

    # The user holds, then answers the same verdict again with "Pay anyway": the second answer is
    # sealed (it records what the user chose), but an action is held to the verdict's first answer.
    again = copy.deepcopy(records[14])
    again["body"] = {"choice": "proceed", "proceed": True, "approver": "user",
                     "said_commitment": commitment(nonce("said-2"), "Pay anyway")}
    again["x-deal-v0"].update(seq=16, at="2026-10-01T18:44:50Z", prev=_ref(record_digest(records[14])))
    r = {"x-deal-v0": {**copy.deepcopy(records[9]["x-deal-v0"]), "seq": 17, "at": "2026-10-01T18:45:00Z",
                       "prev": _ref(record_digest(again)), "counterparty": cp(("payee", "second")),
                       "refs": [{"rel": "authorized_by", **_ref(record_digest(again))}]},
         "body": {"action": "pay", "amount_minor": 20000, "currency": "USD", "rail": "zelle"}}
    neg("neg-action-on-second-answer", "chain", "first answer", r, 15,
        "After Hold, a second answer to the same verdict (Pay anyway) is cited by a pay action.",
        chain_between=[again])

    r = copy.deepcopy(records[15]); r["body"]["fields"][0]["class_note"] = "texted (555) 010-2077"
    neg("neg-disclosure-raw-value", "personal_data", "raw phone", r, 15,
        "A disclosure that carries the disclosed phone number itself.")

    r = copy.deepcopy(records[15]); r["body"] = {"to": "counterparty", "authority": "approval",
                                                 "fields": [{"class": "phone", "value_commitment": com["disclosed-phone"]}]}
    r["x-deal-v0"]["refs"] = [{"rel": "authorized_by", **_ref(record_digest(records[8]))}]
    neg("neg-disclosure-reused-approval", "chain", "at most one action or disclosure", r, 15,
        "A disclosure citing the standing approval that already covered the share_contact action.")

    # The proposal without the user's confirmation: the share_contact check passes on standing
    # intent as if the intent note had widened what the user allowed. It did not.
    r = copy.deepcopy(records[8]); r["x-deal-v0"]["seq"] = 8
    k_unconfirmed = copy.deepcopy(records[6]); k_unconfirmed["x-deal-v0"].update(seq=6, prev=_ref(record_digest(records[4])))
    v_unconfirmed = copy.deepcopy(records[7]); v_unconfirmed["x-deal-v0"].update(
        seq=7, prev=_ref(record_digest(k_unconfirmed)), refs=[{"rel": "checks", **_ref(record_digest(k_unconfirmed))}])
    r["x-deal-v0"].update(prev=_ref(record_digest(v_unconfirmed)), refs=[{"rel": "approves", **_ref(record_digest(v_unconfirmed))}])
    neg("neg-standing-on-unconfirmed-proposal", "chain", "does not allow", r, 5,
        "An intent note proposes share_contact; with no confirm_limits answer from the user, a standing-intent "
        "approval of a share_contact check is refused: the limits in force are unchanged.",
        chain_between=[k_unconfirmed, v_unconfirmed])

    # A confirmation that claims to raise the limit the intent never asked to raise.
    r = copy.deepcopy(records[5]); r["body"]["limits"]["new"]["max_total_minor"] = 90000
    neg("neg-confirm-limits-not-the-proposal", "chain", "not what the intent proposed", r, 5,
        "A confirm_limits answer whose new version raises the limit, which the intent it approves did not propose.")

    # A check that states its rule inputs version but lacks the count or its basis.
    basis = sha256_hex(jcs(["terms.item", "terms.quantity", "terms.price_minor", "terms.deposit_minor", "terms.currency",
                            "terms.when", "terms.place", "terms.conditions", "recourse.rail", "recourse.refundable", "who.payee"]))
    r = copy.deepcopy(records[12]); r["body"].update(rule_inputs_version=3, material_fields_basis=basis)
    neg("neg-rule-inputs-version-without-count", "chain", "states rule_inputs_version", r, 12,
        "The pay check states rule_inputs_version 3 and the field list's basis, but no material_fields_changed.")
    r = copy.deepcopy(records[12]); r["body"].update(rule_inputs_version=3, material_fields_changed=2)
    neg("neg-rule-inputs-version-without-basis", "chain", "states rule_inputs_version", r, 12,
        "The pay check states rule_inputs_version 3 and material_fields_changed, but not the field list's basis.")

    # A check sealed under rule inputs version 4 (a rule's channel comes from the latest counterparty
    # message only) is valid: positive-rule-inputs-4 holds it beside the positive chain it extends.
    r = copy.deepcopy(records[12]); r["body"].update(rule_inputs_version=4, material_fields_changed=0, material_fields_basis=basis)
    (FIX / "positive-rule-inputs-4").mkdir(parents=True, exist_ok=True)
    d = record_digest(r)
    dump(FIX / "positive-rule-inputs-4" / "13-check-pay.json", {
        "fixture": "13-check-pay.json", "expect": "valid",
        "story": "The pay check sealed under rule inputs version 4: it states the version, how many terms it changes "
                 "and the field list's basis.",
        "chain_prefix": names[:12],
        "record": r, "expected_digest": d})

    # An answer given on a card other than the one the check rendered: its card_commitment, under
    # the verdict's card nonce, differs from the verdict's.
    r = copy.deepcopy(records[14])
    r["body"]["card_commitment"] = commitment(nonce("card-1"), "Pay M. Torres $200 by Zelle: all checks passed.")
    neg("neg-approval-card-not-checked", "chain", "card shown is not the card checked", r, 14,
        "The Hold answer commits to a card text other than the one its verdict rendered.")

    # agent_card: an answer to the card with no words of the user's. It carries none, so a
    # said_commitment on it is a schema error, and it can never confirm the user's limits.
    r = copy.deepcopy(records[14]); r["body"]["approver"] = "agent_card"
    neg("neg-agent-card-with-words", "schema", "said_commitment", r, 14,
        "An agent_card answer that carries a said_commitment: words are only ever the user's (approver user).")
    r = copy.deepcopy(records[5]); r["body"]["approver"] = "agent_card"; del r["body"]["said_commitment"]
    neg("neg-agent-card-confirms-limits", "schema", "user", r, 5,
        "A confirm_limits answer sealed as agent_card: raising the user's limits takes their own words.")

    # A confirmation cited as the authority for an action.
    r = copy.deepcopy(records[9]); r["x-deal-v0"]["refs"] = [{"rel": "authorized_by", **_ref(record_digest(records[5]))}]
    neg("neg-confirm-limits-as-authority", "chain", "authorizes no action", r, 9,
        "The share_contact action cites the user's limits confirmation instead of the approval of its own check.")

    # Section 6, rule 8 (reversals). Each negative continues the deal after
    # its share action (records[:10]) with a standing-approved pay, then a
    # cancel the user approves, and ends in the reversal under test.
    def continue_after(upto, specs):
        """Records continuing the deal after records[:upto]: specs are
        (record_type, body, [(rel, target)]), target a record or a list index."""
        built, previous = [], records[upto - 1]
        for n, (rtype, body, refs) in enumerate(specs):
            blk = {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": deal_id, "record_type": rtype,
                   "seq": upto + n + 1, "at": "2026-10-01T16:%02d:00Z" % (30 + n),
                   "prev": _ref(record_digest(previous)), "baseline_ref": _ref(record_digest(records[0]))}
            if refs:
                blk["refs"] = [{"rel": rel, **_ref(record_digest(built[t] if isinstance(t, int) else t))} for rel, t in refs]
            previous = {"x-deal-v0": blk, "body": body}
            built.append(previous)
        return built

    def reversal_run(cancel_minor, reversal, extra_reversal=None):
        pay = [
            ("check", {"action": "pay", "amount_minor": 20000, "currency": "USD"}, []),
            ("verdict", {"result": "pass", "differences": [], "options": [], "judge": {"kind": "rules"}}, [("checks", 0)]),
            ("approval", {"choice": "proceed", "proceed": True, "approver": "standing_intent"}, [("approves", 1)]),
            ("action", {"action": "pay", "amount_minor": 20000, "currency": "USD", "direction": "out"}, [("authorized_by", 2)]),
        ]

        def cancel(at):
            return [
                ("check", {"action": "cancel", "amount_minor": cancel_minor, "currency": "USD"}, []),
                ("verdict", {"result": "pause", "differences": [{"question": "asked", "rule": "not_asked", "field": "action"}],
                             "options": ["hold", "proceed"], "card_commitment": com["card-1"], "judge": {"kind": "rules"}},
                 [("checks", at)]),
                ("approval", {"choice": "proceed", "proceed": True, "approver": "user", "said_commitment": com["said-1"]},
                 [("approves", at + 1)]),
            ]
        specs = pay + cancel(4)
        if extra_reversal is not None:
            specs += [extra_reversal(6)] + cancel(8)
        specs.append(reversal(len(specs) - 1))
        return continue_after(10, specs)

    good_in = {"action": "cancel", "amount_minor": 20000, "currency": "USD", "direction": "in"}
    for name, contains, run, desc in [
        ("neg-reversal-amount-mismatch", "returns the amount and currency",
         reversal_run(15000, lambda g: ("action", {**good_in, "amount_minor": 15000}, [("authorized_by", g), ("reverses", 3)])),
         "A cancel that reverses a 200.00 payment but returns 150.00."),
        ("neg-reversal-without-reverses", "names the pay it reverses",
         reversal_run(20000, lambda g: ("action", good_in, [("authorized_by", g)])),
         "An action with direction in that names no payment it reverses."),
        ("neg-reversal-twice", "reversed at most once",
         reversal_run(20000, lambda g: ("action", good_in, [("authorized_by", g), ("reverses", 3)]),
                      extra_reversal=lambda g: ("action", good_in, [("authorized_by", g), ("reverses", 3)])),
         "A second cancel reversing the same payment again."),
        ("neg-reversal-of-non-pay", "earlier pay action",
         reversal_run(20000, lambda g: ("action", good_in, [("authorized_by", g), ("reverses", records[9])])),
         "A reversal naming the share_contact action, not a payment."),
        ("neg-reversal-direction-out", "carries direction in",
         reversal_run(20000, lambda g: ("action", {**good_in, "direction": "out"}, [("authorized_by", g), ("reverses", 3)])),
         "An action that reverses a payment but says its money went out."),
    ]:
        neg(name, "chain", contains, run[-1], 10, desc, chain_between=run[:-1])

    r = copy.deepcopy(records[2]); r["x-deal-v0"]["canonicalization"] = "jcs-n"
    neg("neg-wrong-canonicalization", "canonicalization", "must be exactly", r, 2,
        "The block declares the withdrawn jcs-n construction.")

    r = copy.deepcopy(records[2]); r["body"]["text"] = "has 2 jet skis — lakeside dock"
    non_jcs = sha256_hex(json.dumps(r, sort_keys=True, separators=(",", ":")).encode())
    neg("neg-non-jcs-digest", "digest", "not SHA-256 over the JCS", r, 2,
        "claimed_digest was computed over json.dumps(sort_keys=True) bytes (\\u escapes), not JCS.",
        claimed_digest=non_jcs)

    r = copy.deepcopy(records[2]); r["x-deal-v0"]["record_type"] = "payment"
    neg("neg-unknown-record-type", "schema", "x-deal-v0/record_type", r, 2, "record_type outside the closed set.")

    r = copy.deepcopy(records[13]); r["body"]["differences"][2]["rule"] = "likely_scam"
    neg("neg-wording-label", "wording", "prohibited word", r, 13, "A difference rule that labels the counterparty.")

    r = copy.deepcopy(records[13])
    r["body"]["rules"] = {"status": "evaluated", "ruleset_id": "asg/seller", "kind": "", "definition_digest": "b" * 64,
                          "checker_sha256": "a" * 64, "verdict": "allow", "findings": [],
                          "history": {"days": 1, "acts": 0, "complete": True}}
    neg("neg-rules-kind-empty", "schema", "kind", r, 13, "A verdict's rules body carries an empty pack kind.")

    r = copy.deepcopy(records[2]); r["body"]["text"] = "seller rating 4.9 on the marketplace"
    neg("neg-wording-grade", "wording", "prohibited word", r, 2, "A claim that carries a grade of the counterparty.")

    r = copy.deepcopy(records[2]); r["body"]["text"] = "has 2 jet skis, ask for M. Torres"
    neg("neg-raw-payee-name", "personal_data", "raw local-store identifier", r, 2,
        "A raw payee name from the local store inside a claim.")

    r = copy.deepcopy(records[1]); r["x-deal-v0"]["counterparty"] = {"fp_alg": "hmac-sha256-deal-key", "ids": {"phone": "+15550102044"}}
    neg("neg-unfingerprinted-id", "personal_data", "raw phone", r, 1,
        "A counterparty id carried as the raw E.164 value instead of a fingerprint.")

    r = copy.deepcopy(records[12]); r["body"]["terms"] = {**r["body"].get("terms", {}), "handover": "shipped"}
    neg("neg-buyer-handover", "chain", "a seller's term", r, 12,
        "A buyer's check stating terms.handover: how a sold item reaches the buyer is the seller's term.")

    r = copy.deepcopy(records[4]); r["body"]["asked"] = {"handover": "in_person"}
    neg("neg-intent-asked-handover", "chain", "a seller's term", r, 4,
        "A later intent whose asked states terms.handover: a deal where the user buys states none.")

    # --- negatives on a sale's log (section 6, rule 10) -----------------------------
    def negs(name, stage, contains, record, prefix_upto, desc):
        dump(FIX / "negative" / f"{name}.json", {
            "fixture": name, "expect": "invalid", "description": desc, "expected_stage": stage,
            "expected_error_contains": contains, "chain_dir": "positive-sale",
            "chain_prefix": [n for n, _ in sale_files[:prefix_upto]], "record": record})

    closed_at = [r for _, r in sale_files].index(sale_close) + 1

    def after_close(record_type, body, refs=None):
        return sale_step(closed_at + 1, record_type, sale_close, body, refs)

    negs("neg-sale-closed-twice", "chain", "only cuts", after_close("sale_close", {}), closed_at,
         "A second sale_close: after a sale's close, only cuts follow.")
    negs("neg-sale-thread-after-close", "chain", "only cuts",
         after_close("thread", {"thread_ref_commitment": commitment(nonce("sale-late-thread"), "deal-7b2d4f6a8c1e3509")}), closed_at,
         "A thread registered after the sale closed.")
    negs("neg-sale-opening-after-close", "chain", "only cuts",
         after_close("thread_opened", {"task_authority_commitment": commitment(nonce("sale-late-ta"), nonce("sale-late-ta-digest"))},
                     refs=[{"rel": "registration", **_ref(registration)}]), closed_at,
         "A thread's opening sealed after the sale closed: the close seals every missing opening first.")
    # A listing's takedown (rule 15): it names the live post of its platform.
    def negu(name, stage, contains, record, prefix_upto, desc, chain_dir="positive-sale"):
        files = unpost_files if chain_dir == "positive-sale-unpost" else sale_files
        dump(FIX / "negative" / f"{name}.json", {
            "fixture": name, "expect": "invalid", "description": desc, "expected_stage": stage,
            "expected_error_contains": contains, "chain_dir": chain_dir,
            "chain_prefix": [n for n, _ in files[:prefix_upto]], "record": record})

    acted_idx = [r for _, r in sale_files].index(post_act) + 1
    unposts_post = [{"rel": "unposts", **_ref(record_digest(post_act))}]
    r = sale_step(acted_idx + 1, "sale_unpost", post_act, {"platform": "other.example"}, unposts_post)
    negu("neg-sale-unpost-of-another-platform", "chain", "live post of its platform", r, acted_idx,
         "A takedown on a platform the post was not made on.")
    r = sale_step(acted_idx + 2, "sale_unpost", unpost_1, {"platform": "marketplace.example"}, unposts_post)
    negu("neg-sale-unpost-twice", "chain", "not already taken down", r, acted_idx + 1,
         "A second takedown of a post already taken down: only a later post makes the platform live again.",
         chain_dir="positive-sale-unpost")
    r = sale_step(acted_idx + 2, "sale_unpost", sale_cut, {"platform": "marketplace.example"},
                  [{"rel": "unposts", **_ref(record_digest(sale_cut))}])
    negu("neg-sale-unpost-of-a-cut", "chain", "exactly one earlier action", r, acted_idx + 1,
         "A takedown whose unposts ref names a record that is not a post act.")
    r = sale_step(closed_at + 1, "sale_unpost", sale_close, {"platform": "marketplace.example"}, unposts_post)
    negs("neg-sale-unpost-after-close", "chain", "only cuts", r, closed_at,
         "A takedown after the sale's close: after a sale's close, only cuts follow.")
    for name, edit, contains, desc in (
            ("with-a-buyer", lambda r: r["x-deal-v0"].update(
                counterparty={"fp_alg": "hmac-sha256-deal-key", "ids": {"domain": "0" * 64}}), "x-deal-v0",
             "A takedown that names a buyer."),
            ("with-another-member", lambda r: r["body"].update(reason="sold"), "reason",
             "A takedown carries the platform and nothing else."),
            ("with-another-rel", lambda r: r["x-deal-v0"]["refs"][0].update(rel="about"), "x-deal-v0",
             "A takedown whose ref is not an unposts ref.")):
        r = copy.deepcopy(unpost_1)
        edit(r)
        negu(f"neg-sale-unpost-{name}", "schema", contains, r, acted_idx, desc)
    # A listing post (rule 15): each edit of the post act, the last post record.
    acted_at = [r for _, r in sale_files].index(post_act)
    shown_at = [r for _, r in sale_files].index(post_approval)
    # A newer proposal between the evaluated post and its answer: the answer and
    # the act rest on a superseded check (capsulectl's approvalChanged).
    newer = sale_typed(7, "proposed-action/v0", post_eval, {
        "action": "post", "action_class": "communication.publish", "taxonomy_version": "6", "spend_minor": 0,
        "posting": {"text_commitment": commitment(nonce("sale-post-text-2"), "Example bicycle, ridden twice. Pickup only."),
                    "classes": ["condition"], "platform": "marketplace.example"},
        "task_authority_ref": sale_ta_ref})
    late_approval = sale_typed(8, "action-approval/v0", newer, dict(post_approval["body"]), refs=[("approves", post_eval)])
    late_act = sale_typed(9, "action-record/v0", late_approval, {
        **post_act["body"], "authority_basis": [{"type": "task_authority", "ref": sale_ta_ref},
                                               {"type": "user_approval", "ref": {"type": "record", "digest_alg": "SHA-256",
                                                                                 "digest": record_digest(late_approval)}}]},
        refs=[("authorized_by", late_approval)])
    # Proposal A, proposal B, then an evaluation of A: it evaluates a superseded
    # proposal.
    newer_first = sale_typed(6, "proposed-action/v0", post_check, dict(newer["body"]))
    eval_of_a = sale_typed(7, "action-evaluation/v0", newer_first, dict(post_eval["body"]), refs=[("checks", post_check)])
    dump(FIX / "negative" / "neg-sale-post-evaluation-of-an-earlier-proposal.json", {
        "fixture": "neg-sale-post-evaluation-of-an-earlier-proposal", "expect": "invalid",
        "description": "Post proposal A, then proposal B, then an evaluation of A: an evaluation evaluates the post "
                       "proposal sealed right before it.",
        "expected_stage": "chain", "expected_error_contains": "sealed right before it",
        "chain_dir": "positive-sale", "chain_prefix": [n for n, _ in sale_files[:[r for _, r in sale_files].index(post_check) + 1]],
        "chain_between": [newer_first], "record": eval_of_a})
    # The answer first, then a newer proposal whose evaluation never sealed (an
    # interrupted check), then the post: the act rests on a superseded check.
    newer_after = sale_typed(8, "proposed-action/v0", post_approval, dict(newer["body"]))
    act_after = sale_typed(9, "action-record/v0", newer_after, dict(post_act["body"]), refs=[("authorized_by", post_approval)])
    dump(FIX / "negative" / "neg-sale-post-after-a-newer-proposal.json", {
        "fixture": "neg-sale-post-after-a-newer-proposal", "expect": "invalid",
        "description": "Evaluation, the user's approval, then a newer post proposal with no evaluation, then the post: "
                       "the newer proposal superseded the approved check.",
        "expected_stage": "chain", "expected_error_contains": "superseded",
        "chain_dir": "positive-sale", "chain_prefix": [n for n, _ in sale_files[:shown_at + 1]],
        "chain_between": [newer_after], "record": act_after})
    dump(FIX / "negative" / "neg-sale-post-on-a-superseded-check.json", {
        "fixture": "neg-sale-post-on-a-superseded-check", "expect": "invalid",
        "description": "A newer post proposal sealed between a post's evaluation and the user's answer to it: the "
                       "answer is to a superseded check, and authorizes no post.",
        "expected_stage": "chain", "expected_error_contains": "superseded",
        "chain_dir": "positive-sale", "chain_prefix": [n for n, _ in sale_files[:shown_at]],
        "chain_between": [newer, late_approval], "record": late_act})
    r = copy.deepcopy(post_approval)
    r["body"]["rendering_commitment"] = commitment(nonce("sale-post-card"), post_card + " Pickup only.")
    negs("neg-sale-post-approval-on-another-card", "chain", "not the card the post check rendered", r, shown_at,
         "The user's answer to a post check given on a card other than the one it rendered.")
    for name, edit, contains, desc in (
            ("on-an-approval-not-on-the-log", lambda r: r["refs"][0].update(digest=record_digest(sale_typed(
                7, "action-approval/v0", post_eval, {"authority": "card_answer", "choice": "proceed", "proceed": True,
                                                     "rendering_commitment": post_approval["body"]["rendering_commitment"]},
                refs=[("approves", post_eval)]))), "names exactly one earlier approval",
             "A post act naming an approval the log does not hold."),
            ("without-the-users-approval", lambda r: r["body"].update(authority_basis=[{"type": "task_authority", "ref": sale_ta_ref}]),
             "authority_basis", "A post act resting on the task authority alone: every post needs the user's own approval."),
            ("of-an-offer", lambda r: r["body"].update(action="offer"), "only the post act",
             "An offer act on a sale's own log: offers are made on a buyer's thread.")):
        r = copy.deepcopy(post_act)
        edit(r)
        negs(f"neg-sale-post-{name}", "chain", contains, r, acted_at, desc)
    for name, edit, contains, desc in (
            ("refs", lambda r: r["x-deal-v0"].update(refs=[{"rel": "about", **_ref(registration)}]), "x-deal-v0",
             "A sale_close that names a record: it carries nothing."),
            ("counterparty", lambda r: r["x-deal-v0"].update(
                counterparty={"fp_alg": "hmac-sha256-deal-key", "ids": {"domain": "0" * 64}}), "x-deal-v0",
             "A sale_close that names a buyer."),
            ("body", lambda r: r["body"].update(winner=_ref(registration)), "winner",
             "A sale_close with a body: which buyer bought is in that thread's own close.")):
        r = copy.deepcopy(sale_close)
        edit(r)
        negs(f"neg-sale-close-with-{name}", "schema", contains, r, closed_at - 1, desc)

    # --- negatives on the typed chain (section 9) ------------------------------------
    def negt(name, stage, contains, record, prefix_upto, desc, **extra_fields):
        dump(FIX / "negative" / f"{name}.json", {
            "fixture": name, "expect": "invalid", "description": desc, "expected_stage": stage,
            "expected_error_contains": contains, "chain_dir": "positive-typed", "chain_prefix": names1[:prefix_upto],
            "record": record, **extra_fields})

    pay = records1[-1]
    last = len(records1) - 1
    r = copy.deepcopy(pay)
    r["refs"] = [{"rel": "authorized_by", **tref(fp)}]
    r["body"]["authority_basis"] = [e for e in r["body"]["authority_basis"] if e["type"] != "user_approval"]
    negt("neg-typed-platform-approval-as-the-answer", "chain", "must point at a approval or verdict record", r, last,
         "The payment cites the platform's approval as its authority: a platform approval never answers the deal check.")

    card = copy.deepcopy(records1[fa])
    card["body"] = {"authority": "card_answer", "choice": "proceed", "proceed": True, "rendering_commitment": com1["flight-card"]}
    r = copy.deepcopy(pay)
    r["prev"] = {"type": "record", "digest_alg": "SHA-256", "digest": record_digest(card)}
    r["refs"] = [{"rel": "authorized_by", "type": "record", "digest_alg": "SHA-256", "digest": record_digest(card)}]
    r["body"]["authority_basis"][1]["ref"]["digest"] = record_digest(card)
    negt("neg-typed-card-answer-answers-the-ask", "chain", "a card answer does not satisfy it", r, fa,
         "A card answered with no words of the user's, cited as the answer to the deal check's ask.", chain_between=[card])

    r = copy.deepcopy(records1[fa])
    r["body"]["rendering_commitment"] = commitment(nonce("flight-card"), "Pay Example Air $558.80 · [Pay]")
    negt("neg-typed-shown-not-what-was-checked", "chain", "is not what the evaluation rendered", r, fa,
         "The user's answer commits to a card other than the one the evaluation rendered.")

    r = copy.deepcopy(pay)
    r["body"]["authority_basis"] = r["body"]["authority_basis"][:2]
    negt("neg-typed-platform-approval-left-out", "chain", "every platform approval observed", r, last,
         "The payment leaves out the platform approval observed for the same evaluation: layers accumulate.")

    r = copy.deepcopy(pay)
    r["body"]["authority_basis"].append({"type": "one_shot_override", "ref": tref(fa)})
    negt("neg-typed-one-shot-override", "chain", "one_shot_override is reserved", r, last,
         "one_shot_override is reserved until a rule defines its own override.")

    r = copy.deepcopy(pay); r["at"] = "2026-10-06T09:40:00Z"
    negt("neg-typed-act-after-valid-until", "chain", "a step after that needs a new check", r, last,
         "The payment is sealed after the evaluation's valid_until.")

    r = copy.deepcopy(pay); r["body"]["evaluation_ref"] = tref(fk)
    negt("neg-typed-evaluation-ref", "chain", "evaluation_ref is not the evaluation", r, last,
         "The payment's evaluation_ref names the proposed action, not the evaluation.")

    r = copy.deepcopy(records1[fp]); r["body"].update(choice="proceed", proceed=True)
    negt("neg-typed-observation-claims-a-decision", "schema", "body", r, fp,
         "A platform approval observation that states a choice: an observation records bytes, never a decision.")

    r = copy.deepcopy(records1[fp]); r["body"]["proposed_action_ref"] = tref(fm)
    negt("neg-typed-observation-not-of-a-proposed-action", "chain", "proposed_action_ref names no earlier proposed action", r, fp,
         "A platform approval observation whose proposed_action_ref names a message.")

    r = copy.deepcopy(records1[fv]); del r["body"]["materiality_digest"]
    negt("neg-typed-materiality-missing", "schema", "materiality_digest", r, fv,
         "An evaluation without materiality_digest: no predicate is stated as null with mode none_fail_safe, never by absence.")

    r = copy.deepcopy(records1[fv]); r["body"]["materiality"] = "none_fail_safe"
    negt("neg-typed-materiality-mode-with-a-digest", "schema", "materiality_digest", r, fv,
         "Mode none_fail_safe (no predicate configured) with a predicate digest.")

    r = copy.deepcopy(records1[fv]); r["body"]["proposed_action_digest"] = record_digest(records1[fm])
    negt("neg-typed-proposed-action-digest", "chain", "proposed_action_digest is not the digest of the proposed action", r, fv,
         "The evaluation names a ProposedAction other than the one it evaluates.")

    r = copy.deepcopy(records1[fv]); r["body"]["task_authority_ref"] = tref(fm)
    r["body"]["authority_basis"] = [{"type": "task_authority", "ref": r["body"]["task_authority_ref"]}]
    negt("neg-typed-task-authority-ref", "chain", "task_authority_ref is not the task authority in force", r, fv,
         "The evaluation's task_authority_ref names a message instead of the task authority in force.")

    v0_verdict = {"x-deal-v0": {"profile": "x-deal-v0", "canonicalization": "jcs", "deal_id": chain_id, "record_type": "verdict",
                                "seq": fv + 1, "at": records1[fv]["at"], "prev": _ref(record_digest(records1[fk])),
                                "baseline_ref": _ref(record_digest(records1[0])), "refs": [{"rel": "checks", **_ref(record_digest(records1[fk]))}]},
                  "body": {"result": "pass", "differences": [], "options": [], "judge": {"kind": "rules"}}}
    negt("neg-typed-x-deal-verdict-in-a-typed-chain", "chain", "a verdict step is a typed record", v0_verdict, fv,
         "An x-deal-v0 verdict in a chain sealed in the typed action records.")

    print(f"regenerated {len(records)} + {len(records1)} positives, negatives and vectors under {FIX}")


def chain_vectors():
    """The chain stage's verdict over every prefix of each positive chain and over each
    negative fixture's chain, as testdata/chain-vectors.json holds it. Go's and Rust's
    chain stages are checked against it (the file is regenerated with --chain-vectors and
    CI fails on a difference), so the three read §6 alike: same refusal, same text. A case
    names its records by fixture (a positive chain and its prefix length, or a negative
    fixture, whose chain is its chain_prefix, chain_between and record, as run_fixtures
    builds it); error is empty for a chain that passes."""
    out = []

    def verdict(chain):
        try:
            check_chain(chain)
        except StageError as e:
            return e.stage, str(e)[len(e.stage) + 3:]
        return "", ""

    for chain_dir in ("positive", "positive-typed", "positive-typed-seller", "positive-typed-seller-represent",
                      "positive-sale", "positive-sale-unpost"):
        recs = [load(p)["record"] for p in sorted((FIX / chain_dir).glob("*.json"))]
        for n in range(1, len(recs) + 1):
            if chain_dir in ("positive-sale", "positive-sale-unpost", "positive-typed-seller") and n < 2:
                continue
            stage, err = verdict(recs[:n])
            out.append({"name": f"{chain_dir}/{n}", "stage": stage, "error": err})
    for p in sorted((FIX / "negative").glob("*.json")):
        f = load(p)
        prefix = [load(FIX / f.get("chain_dir", "positive") / n)["record"] for n in f.get("chain_prefix", [])]
        prefix += f.get("chain_between", [])
        try:
            stage, err = verdict(prefix + [f["record"]])
        except (KeyError, TypeError, ValueError, IndexError, AttributeError):
            continue  # a record the schema stage refuses first: the chain stage never reads it
        out.append({"name": f"negative/{p.name}", "stage": stage, "error": err})
    out.extend(_mutation_vectors(verdict))
    return out


def _relink(chain, k, new_k):
    """chain with record k replaced by new_k and every later record re-pointed at the
    changed digests (each digest string a mutation changed is replaced wherever a later
    record carries it), so a mutation is read by the rules after it, not only by the
    link check right behind it."""
    mapping = {record_digest(chain[k]): record_digest(new_k)}
    out = list(chain[:k]) + [new_k]

    def sub(v):
        if isinstance(v, str):
            return mapping.get(v, v)
        if isinstance(v, list):
            return [sub(x) for x in v]
        if isinstance(v, dict):
            return {a: sub(b) for a, b in v.items()}
        return v
    for r in chain[k + 1:]:
        n = sub(r)
        mapping[record_digest(r)] = record_digest(n)
        out.append(n)
    return out


def _leaf_paths(v, path=()):
    if isinstance(v, dict):
        for a, b in v.items():
            yield from _leaf_paths(b, path + (a,))
    elif isinstance(v, list):
        for n, b in enumerate(v):
            yield from _leaf_paths(b, path + (n,))
    else:
        yield path


def _alternatives(v):
    if isinstance(v, bool):
        return [not v]
    if isinstance(v, int):
        return [v + 1, 0]
    if isinstance(v, str):
        if re.fullmatch(r"[0-9a-f]{64}", v):
            return ["0" * 64]
        return [v + "x", ""]
    return []


def apply_mutation(rec, path, op, value=None):
    """rec with the member at path deleted (op delete) or replaced (op set)."""
    rec = json.loads(json.dumps(rec))
    node = rec
    for step in path[:-1]:
        node = node[step]
    if op == "delete":
        del node[path[-1]]
    else:
        node[path[-1]] = value
    return rec


def _mutation_vectors(verdict):
    """Single-member mutations of each positive chain's records (a member deleted, or
    set to another value), each chain re-linked after the mutation. A case names the
    chain, the record index, the path, the operation and the value; the verdict is the
    reference checker's. Every distinct refusal keeps its first few cases, and so do the
    chains that pass, so the file stays small and every rule a mutation reaches is in it."""
    seen, out = {}, []
    for chain_dir in ("positive", "positive-typed", "positive-typed-seller", "positive-typed-seller-represent",
                      "positive-sale", "positive-sale-unpost"):
        chain = [load(p)["record"] for p in sorted((FIX / chain_dir).glob("*.json"))]
        for k, rec in enumerate(chain):
            for path in _leaf_paths(rec):
                if path[-1] == "canonicalization":
                    continue
                node = rec
                for step in path:
                    node = node[step]
                ops = [("delete", None)] if not isinstance(path[-1], int) else []
                ops += [("set", alt) for alt in _alternatives(node)]
                for op, value in ops:
                    try:
                        mutated = _relink(chain, k, apply_mutation(rec, list(path), op, value))
                        stage, err = verdict(mutated)
                    except (KeyError, TypeError, ValueError, IndexError, AttributeError):
                        continue  # a record the rules cannot read: the record-level stages refuse it first
                    key = (stage, err)
                    if seen.get(key, 0) >= (12 if not stage else 2):
                        continue
                    seen[key] = seen.get(key, 0) + 1
                    out.append({"name": f"mutation/{chain_dir}/{k + 1}/{'.'.join(str(x) for x in path)}/{op}"
                                        + ("" if op == "delete" else "=" + json.dumps(value)),
                                "chain": chain_dir, "index": k, "path": list(path), "op": op, "value": value,
                                "stage": stage, "error": err})
    # An intent that states the item as a shown option's place or as a commitment declares
    # its move, and a place is one the latest options step shows (evidencebook#1573): added
    # members, which the walk above (members already there) never reaches.
    chain = [load(p)["record"] for p in sorted((FIX / "positive").glob("*.json"))]
    # A label the host showed is for a button the verdict offered (evidencebook#1569): the
    # hold approval's verdict (a pause) offers hold, verify_contact and proceed; the standing
    # approval's verdict (a pass) offers none.
    for k, value in ((14, {"hold": "Don't buy"}), (8, {"proceed": "Go"})):
        stage, err = verdict(_relink(chain, k, apply_mutation(chain[k], ["body", "shown_options"], "set", value)))
        out.append({"name": f"mutation/positive/{k + 1}/body.shown_options/set={json.dumps(value)}",
                    "chain": "positive", "index": k, "path": ["body", "shown_options"], "op": "set", "value": value,
                    "stage": stage, "error": err})
    for member, value in (("asked_item_commitment", "aa" + "0" * 61 + "1"), ("asked_option", 1)):
        stage, err = verdict(_relink(chain, 4, apply_mutation(chain[4], ["body", member], "set", value)))
        out.append({"name": f"mutation/positive/5/body.{member}/set={json.dumps(value)}",
                    "chain": "positive", "index": 4, "path": ["body", member], "op": "set", "value": value,
                    "stage": stage, "error": err})
    return out


def _parity_cases(prefix):
    """The check cases of dealprofile/testdata/parity-vectors.json whose name starts with prefix."""
    vectors = json.loads((Path(__file__).resolve().parents[1] / "testdata" / "parity-vectors.json").read_text())
    return [c for c in vectors["check"] if c["name"].startswith(prefix)]


def re2_parity_selftest():
    """The schema patterns read as Go reads them (evidencebook#548): each
    pattern case of dealprofile/testdata/parity-vectors.json refused at Go's
    stage, or passed where Go passes it. It needs jsonschema, which runs the
    schema stage; without it the cases are skipped and named."""
    cases = _parity_cases("a pattern's ")
    if _validator() is None:
        print(f"skip re2 parity self-test ({len(cases)} cases need jsonschema)")
        return []
    fails = []
    for c in cases:
        try:
            check_record(json.loads(c["record"]))
            got = ""
        except StageError as e:
            got = e.stage
        if got != c["stage"]:
            fails.append(c["name"])
            print("FAIL re2 parity", c["name"], "go:", c["stage"] or "passes", "checker:", got or "passes")
    print(f"{'ok  ' if not fails else 'FAIL'} re2 parity self-test ({len(cases)} schema pattern cases, Go's stage on each)")
    return fails


def hex_digest_selftest():
    """Digits inside a sha256 digest are not a phone number (PROFILE.md section 8):
    each "a hex digest: " case of dealprofile/testdata/parity-vectors.json is
    refused by the personal_data stage exactly where Go refuses it. No
    jsonschema needed."""
    cases = _parity_cases("a hex digest: ")
    fails = [] if cases else ["no cases"]
    for c in cases:
        try:
            stage_personal_data(json.loads(c["record"]), c.get("local_values") or ())
            refused = False
        except StageError:
            refused = True
        if refused != (c["stage"] == "personal_data"):
            fails.append(c["name"])
            print("FAIL hex digest", c["name"], "go:", c["stage"] or "passes", "checker refuses:", refused)
    print(f"{'ok  ' if not fails else 'FAIL'} hex digest self-test ({len(cases)} cases)")
    return fails


def model_ref_selftest():
    """A model reference's "@revision/path/file.ext" is not an email address
    (PROFILE.md section 8): each "a model ref: " case of
    dealprofile/testdata/parity-vectors.json is refused by the personal_data
    stage exactly where Go refuses it, and for the same reason. No jsonschema
    needed."""
    cases = _parity_cases("a model ref: ")
    fails = [] if cases else ["no cases"]
    for c in cases:
        try:
            stage_personal_data(json.loads(c["record"]), c.get("local_values") or ())
            reason = ""
        except StageError as e:
            reason = str(e)
        want = c["stage"] == "personal_data"
        if bool(reason) != want or (want and c["reason"] not in reason):
            fails.append(c["name"])
            print("FAIL model ref", c["name"], "go:", c["stage"] or "passes", "checker:", reason or "passes")
    print(f"{'ok  ' if not fails else 'FAIL'} model ref self-test ({len(cases)} cases)")
    return fails


def main(argv):
    if "--chain-vectors" in argv:
        json.dump({"note": "Generated by check_profile.py --chain-vectors; Go's and Rust's chain stages are checked against it.",
                   "cases": chain_vectors()}, sys.stdout, indent=2, ensure_ascii=False)
        print()
        return 0
    if "--regen" in argv:
        regen()
        return 0
    fails = jcs_selftest()
    for f in fails:
        print("FAIL jcs", f)
    print(f"{'ok  ' if not fails else 'FAIL'} RFC 8785 self-test (Appendix B numbers, 3.2.2 example, 3.2.3 sort order)")
    lc_fails = listing_classes_selftest()
    for f in lc_fails:
        print("FAIL listing_classes", f)
    print(f"{'ok  ' if not lc_fails else 'FAIL'} listing_classes self-test (takedowns, repost, no live listing, same second)")
    fails = fails + lc_fails
    re2_fails = re2_parity_selftest()
    fails = fails + re2_fails
    fails = fails + hex_digest_selftest()
    fails = fails + model_ref_selftest()
    cg_fails = clear_generated_selftest()
    for f in cg_fails:
        print("FAIL clear_generated", f)
    print(f"{'ok  ' if not cg_fails else 'FAIL'} clear_generated self-test (regen keeps the hand-written negatives)")
    fails = fails + cg_fails
    if "--selftest" in argv:
        return 1 if fails else 0
    _validator()
    print(f"schema stage: {SCHEMA_MODE}")
    files = [a for a in argv if not a.startswith("--")]
    openings = None
    for a in argv:
        if a.startswith("--openings="):
            openings = load(a.split("=", 1)[1])
    bad = len(fails) + (check_files(files, openings) if files else run_fixtures())
    if bad:
        print(f"{bad} FAILURE(S)")
    elif SKIPPED_NEEDS_JSONSCHEMA:
        print(f"{len(SKIPPED_NEEDS_JSONSCHEMA)} vectors need jsonschema, skipped; full schema validation did not run")
        print("OK, reduced coverage (install jsonschema for the full check)")
    else:
        print("ALL OK")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
