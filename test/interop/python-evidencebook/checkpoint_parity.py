# SPDX-License-Identifier: Apache-2.0
"""Differential test of the CLL checkpoint reader: the Python package's
against Go's (checkpointed-local-log checkpoint.ParseRecord, as
checkpointFromStatement applies it).

    python checkpoint_parity.py cases cases.json
    go -C test/interop run ./checkpoint-parity < cases.json > go.json
    python checkpoint_parity.py compare cases.json go.json

Each case is one field of a real checkpoint statement changed by one rule
(its type, range, null, absence, encoding), signed again under the log key,
so the signature never decides it.

The Python reader must agree with Go on every case, and the cases
BOTH_REFUSE, BOTH_REFUSE_STARTS and BOTH_ACCEPT list must get that verdict:
two readers that agree on the wrong one fail too. GO_STILL_REFUSES names the
cases Go gets wrong with the library version its modules pin: Go must refuse
exactly these, so the comparison fails once it accepts one, and the entry goes.
"""
from __future__ import annotations

import hashlib
import json
import sys
from datetime import datetime, timedelta, timezone

import cbor2

import evidencebook as eb
from evidencebook._cll import read_checkpoint

LOG_KEY = eb.Ed25519Signer(hashlib.sha256(b"checkpoint parity: log key").digest())

#: Cases both readers must refuse, named without the first-/second- prefix, with
#: the reason. Sections are draft-mih-scitt-checkpointed-local-log-06's.
_DETERMINISTIC = "§4: the claims are deterministically encoded"
_KEYS = "§4: every map has only integer or text-string keys"
_PROOF = "§4.4: the consistency proof is present exactly when the log grew from a size above 0, and verifies"
_ENVELOPE = "both readers require deterministic encoding of the envelope too; the draft does not say so yet"
_ISSUED_AT = "both readers take issued_at only with upper-case T and Z and no leap second; the draft does not say so yet"
BOTH_REFUSE: dict[str, str] = {
    "claims-indefinite": _DETERMINISTIC,
    "claims-noncanonical-order": _DETERMINISTIC,
    "claims-prev-size-equal-with-proof": _PROOF,
    "claims-prev-commitment-of-commitment": _PROOF,
    "claims-extra-nonscalar-keys": _KEYS,
    "claims-extra-one-and-true": _KEYS,
    "claims-extra-depth-32": "§4: 16 levels must be read, more may be refused; both readers refuse 32",
    "protected-indefinite": _ENVELOPE,
    "outer-payload-long-length": _ENVELOPE,
    "outer-unprotected-noncanonical-empty": _ENVELOPE,
    "claims-issued-at-lowercase": _ISSUED_AT,
    "claims-issued-at-leap-second-1990": _ISSUED_AT,
    "claims-issued-at-leap-second-1990-offset": _ISSUED_AT,
    "claims-issued-at-leap-second-2016": _ISSUED_AT,
}
#: Every case whose name, without the first-/second- prefix, starts so: a proof changed, missing or not due.
BOTH_REFUSE_STARTS: dict[str, str] = {"claims-consistency_proof-": _PROOF, "claims-proof-": _PROOF}
#: Cases both readers must accept.
BOTH_ACCEPT: dict[str, str] = {
    "claims-prev-size-equal": "§4.4: a checkpoint of an unchanged log carries no consistency proof",
    "protected-cwt-iss-not-identifier": "§4.6: a verifier refuses no checkpoint for the characters in iss and sub",
}
#: Cases of BOTH_ACCEPT that Go still refuses, with what ends it.
GO_STILL_REFUSES: dict[str, str] = {
    "protected-cwt-iss-not-identifier": "until the Go modules require checkpointed-local-log/go v0.17.0 (actionstate#3902)",
}


def required(name: str) -> tuple[str, str] | None:
    """The verdict both readers must give this case and why, or None where they only have to agree."""
    bare = name.split("-", 1)[1]
    if bare in BOTH_ACCEPT:
        return "accept", BOTH_ACCEPT[bare]
    why = BOTH_REFUSE.get(bare) or next((w for start, w in BOTH_REFUSE_STARTS.items() if bare.startswith(start)), None)
    return ("refuse", why) if why else None


def _head(major: int, n: int) -> bytes:
    if n < 24:
        return bytes([major << 5 | n])
    for width, code in ((1, 24), (2, 25), (4, 26), (8, 27)):
        if n < 1 << (8 * width):
            return bytes([major << 5 | code]) + n.to_bytes(width, "big")
    raise ValueError(n)


def raw_map(pairs: list[tuple[object, object]], indefinite: bool = False) -> bytes:
    """A CBOR map in exactly this order, duplicates kept; a value that is
    bytes already encoded is passed as ("raw", bytes)."""
    def item(v):
        return v[1] if isinstance(v, tuple) and v and v[0] == "raw" else cbor2.dumps(v)
    body = b"".join(item(k) + item(v) for k, v in pairs)
    return (b"\xbf" + body + b"\xff") if indefinite else _head(5, len(pairs)) + body


def sign(protected: bytes, payload: bytes, *, unprotected=None, tag: int | None = 18, extra=None,
         signature=None) -> bytes:
    to_be_signed = cbor2.dumps(["Signature1", protected, b"", payload])
    sig = LOG_KEY.sign(to_be_signed) if signature is None else signature
    body = [protected, {} if unprotected is None else unprotected, payload, sig]
    if extra is not None:
        body.append(extra)
    return cbor2.dumps(cbor2.CBORTag(tag, body) if tag is not None else body)


def base_book():
    clock = [datetime(2026, 10, 12, tzinfo=timezone.utc)]

    def now():
        clock[0] += timedelta(seconds=1)
        return clock[0]

    book = eb.Book("parity", "parity-operator", signer=LOG_KEY, log_id="parity-log", log_key=LOG_KEY, now=now)
    book.append(eb.Entry("observation", eb.OBSERVED_EVENT))
    first = book.checkpoint()
    book.append(eb.Entry("observation", eb.OBSERVED_EVENT))
    second = book.checkpoint()
    return first, second


def parts(statement: bytes) -> tuple[dict, dict]:
    protected_bstr, _, payload, _ = cbor2.loads(statement).value
    return cbor2.loads(protected_bstr), cbor2.loads(payload)


def canonical(claims: dict) -> bytes:
    return cbor2.dumps(claims, canonical=True)


def cases() -> dict[str, bytes]:
    first, second = base_book()
    out: dict[str, bytes] = {"base-first": first.statement, "base-second": second.statement}
    for label, cp in (("first", first), ("second", second)):
        out.update(mutations(label, cp, second))
    return out


def mutations(label: str, cp, second) -> dict[str, bytes]:
    """Every case for one checkpoint (a first one, or one extending another)."""
    out: dict[str, bytes] = {}
    prot, claims = parts(cp.statement)
    prot_bstr = cbor2.dumps(prot)

    def claims_case(name: str, changed: dict, payload: bytes | None = None) -> None:
        body = canonical(changed) if payload is None else payload
        # CLL -02: the CWT sub is the log id whatever the claims say, so it stays as signed.
        p = dict(prot)
        out[f"{label}-claims-{name}"] = sign(cbor2.dumps(p), body)

    # Each claim missing, null, or of another type.
    for name in [*claims, "cadence"]:
        if name in claims:
            claims_case(f"{name}-missing", {k: v for k, v in claims.items() if k != name})
        claims_case(f"{name}-null", dict(claims, **{name: None}))
        claims_case(f"{name}-bool", dict(claims, **{name: True}))
        claims_case(f"{name}-text", dict(claims, **{name: "x"}))
        claims_case(f"{name}-int", dict(claims, **{name: 1}))
    claims_case("extra-member", dict(claims, extra=1))
    claims_case("indefinite", claims, raw_map(sorted(claims.items(), key=lambda kv: (len(kv[0]), kv[0])),
                                            indefinite=True))
    claims_case("noncanonical-order", claims, raw_map(list(reversed(list(claims.items())))))
    claims_case("duplicate-kind", claims,
                raw_map([("kind", "cll-checkpoint"), *sorted(claims.items(), key=lambda kv: (len(kv[0]), kv[0]))]))
    claims_case("kind-other", dict(claims, kind="checkpoint"))
    claims_case("log-size-zero", dict(claims, log_size=0))
    claims_case("log-size-float", dict(claims, log_size=float(claims["log_size"])))
    claims_case("log-size-uint64-max", dict(claims, log_size=(1 << 64) - 1))
    claims_case("prev-size-above-log-size", dict(claims, prev_size=claims["log_size"] + 1))
    # A commitment is the peaks' 32 octets one after another; logs before that wrote a CBOR array of them.
    peaks = [claims["commitment"][i:i + 32] for i in range(0, len(claims["commitment"]), 32)]
    claims_case("commitment-empty", dict(claims, commitment=b""))
    claims_case("commitment-empty-array", dict(claims, commitment=b"\x80"))
    claims_case("commitment-cbor-array", dict(claims, commitment=cbor2.dumps(peaks)))
    claims_case("commitment-short-peak", dict(claims, commitment=claims["commitment"][:-1]))
    claims_case("commitment-one-peak-more", dict(claims, commitment=claims["commitment"] + bytes(32)))
    claims_case("commitment-one-peak-less", dict(claims, commitment=claims["commitment"][:-32]))
    claims_case("prev-commitment-empty", dict(claims, prev_commitment=b""))
    claims_case("prev-commitment-empty-array", dict(claims, prev_commitment=b"\x80"))
    claims_case("prev-commitment-of-commitment", dict(claims, prev_commitment=claims["commitment"]))
    for name, text in (("offset", claims["issued_at"][:-1] + "+01:00"), ("lowercase", claims["issued_at"].lower()),
                       ("fraction-10", claims["issued_at"][:-1] + ".1234567890Z"),
                       ("fraction", claims["issued_at"][:-1] + ".5Z"), ("empty", ""),
                       ("no-zone", claims["issued_at"][:-1]), ("date-only", claims["issued_at"][:10]),
                       ("leap-second", claims["issued_at"][:17] + "60Z"), ("hour-24", claims["issued_at"][:11] + "24:00:00Z")):
        claims_case(f"issued-at-{name}", dict(claims, issued_at=text))
    for name, value in (("zero", 0), ("one", 1), ("2^53-1", (1 << 53) - 1), ("2^53", 1 << 53)):
        claims_case(f"cadence-{name}", dict(claims, cadence=value))
    for name, text in (("comma-fraction", claims["issued_at"][:-1] + ",5Z"),
                       ("offset-plus-24", claims["issued_at"][:-1] + "+24:00"),
                       ("offset-minus-24", claims["issued_at"][:-1] + "-24:00"),
                       ("year-0000", "0000" + claims["issued_at"][4:]),
                       ("year-0000-offset", "0000-01-01T05:00:00+05:00"),
                       ("leap-second-end-of-day", claims["issued_at"][:11] + "23:59:60Z"),
                       ("february-30", claims["issued_at"][:5] + "02-30" + claims["issued_at"][10:])):
        claims_case(f"issued-at-{name}", dict(claims, issued_at=text))
    # A one-mountain MMR beyond cll Python's 2^50 limit, and one past the portable range.
    first_of_size = {k: v for k, v in claims.items() if k != "consistency_proof"}
    claims_case("log-size-2^51-1", dict(first_of_size, log_size=(1 << 51) - 1, prev_size=0, prev_commitment=b"",
                                        commitment=peaks[0]))
    claims_case("log-size-2^54-1", dict(first_of_size, log_size=(1 << 54) - 1, prev_size=0, prev_commitment=b"",
                                        commitment=peaks[0]))
    claims_case("oversized", dict(claims, padding=bytes(70000)))
    for name, text in (("leap-second-1990", "1990-12-31T23:59:60Z"), ("leap-second-1990-offset", "1990-12-31T15:59:60-08:00"),
                       ("leap-second-2016", "2016-12-31T23:59:60Z"), ("leap-second-not-at-day-end", "1990-12-31T23:58:60Z")):
        claims_case(f"issued-at-{name}", dict(claims, issued_at=text))
    claims_case("extra-nonscalar-keys", dict(claims, extra={(1, 2): 0, True: [1], "k": {(): b""}}))
    nested: object = 0
    for _ in range(31):
        nested = [nested]
    claims_case("extra-depth-32", dict(claims, extra=nested))  # the claims map is the 32nd level
    claims_case("extra-depth-33", dict(claims, extra=[nested]))
    claims_case("log-size-bignum", claims, payload_with(claims, "log_size", "c2" + cbor2.dumps(claims["log_size"].to_bytes(2, "big")).hex()))
    claims_case("extra-simple-two-byte", claims, payload_with(claims, "extra", "f800"))
    claims_case("extra-one-and-true", claims, payload_with(claims, "extra", raw_map([(1, "a"), (True, "b")]).hex()))
    claims_case("extra-repeated-key", claims, payload_with(claims, "extra", raw_map([(1, "a"), (1, "b")]).hex()))
    claims_case("extra-repeated-key-long-head", claims,
                payload_with(claims, "extra", raw_map([(1, "a"), (("raw", b"\x18\x01"), "b")]).hex()))
    claims_case("extra-break-in-tag", claims, payload_with(claims, "extra", "c1ff"))
    if claims["prev_size"]:
        claims_case("prev-size-equal-with-proof", dict(claims, prev_size=claims["log_size"], prev_commitment=claims["commitment"]))
        claims_case("prev-size-equal", dict({k: v for k, v in claims.items() if k != "consistency_proof"},
                                            prev_size=claims["log_size"], prev_commitment=claims["commitment"]))
    if "consistency_proof" in claims:
        size_a, size_b, paths, right_peaks = cbor2.loads(claims["consistency_proof"])
        for name, changed in (("size-a-text", [str(size_a), size_b, paths, right_peaks]),
                              ("size-a-wrong", [size_a + 1, size_b, paths, right_peaks]),
                              ("size-b-wrong", [size_a, size_b + 1, paths, right_peaks]),
                              ("right-peaks-int", [size_a, size_b, paths, [1]]),
                              ("paths-text", [size_a, size_b, [["x"]], right_peaks]),
                              ("paths-tampered", [size_a, size_b, [[bytes(32) for _ in path] for path in paths], right_peaks]),
                              ("paths-null", [size_a, size_b, [None for _ in paths], right_peaks]),
                              ("extra-member", [size_a, size_b, paths, right_peaks, 1]),
                              ("missing-member", [size_a, size_b, paths])):
            claims_case(f"proof-{name}", dict(claims, consistency_proof=cbor2.dumps(changed)))
        claims_case("proof-not-bytes", dict(claims, consistency_proof=[size_a, size_b, paths, right_peaks]))
    else:
        _, later = parts(second.statement)
        claims_case("proof-on-first", dict(claims, consistency_proof=later["consistency_proof"]))

    payload = canonical(claims)

    def header_case(name: str, protected_bstr: bytes) -> None:
        out[f"{label}-protected-{name}"] = sign(protected_bstr, payload)

    cwt, kid = prot[15], prot[4]
    header_case("noncanonical-order", raw_map([(3, prot[3]), (1, prot[1]), (4, kid), (15, cwt)]))
    header_case("duplicate-alg", raw_map([(1, prot[1]), (1, prot[1]), (3, prot[3]), (4, kid), (15, cwt)]))
    header_case("indefinite", raw_map(list(prot.items()), indefinite=True))
    header_case("extra-label", cbor2.dumps({**prot, 99: "x"}))
    header_case("missing-kid", cbor2.dumps({k: v for k, v in prot.items() if k != 4}))
    header_case("alg-es256", cbor2.dumps({**prot, 1: -7}))
    header_case("alg-text", cbor2.dumps({**prot, 1: "EdDSA"}))
    header_case("alg-label-text", raw_map([("1", prot[1]), (3, prot[3]), (4, kid), (15, cwt)]))
    header_case("alg-label-bool", raw_map([(True, prot[1]), (3, prot[3]), (4, kid), (15, cwt)]))
    header_case("content-type-other", cbor2.dumps({**prot, 3: "application/cbor"}))
    header_case("content-type-int", cbor2.dumps({**prot, 3: 60}))
    header_case("kid-short", cbor2.dumps({**prot, 4: kid[:31]}))
    header_case("kid-text", cbor2.dumps({**prot, 4: kid.hex()}))
    header_case("kid-other-key", cbor2.dumps({**prot, 4: hashlib.sha256(b"other").digest()}))
    header_case("empty", b"")
    header_case("cwt-extra-claim", cbor2.dumps({**prot, 15: {**cwt, 3: "x"}}))
    header_case("cwt-iss-int", cbor2.dumps({**prot, 15: {1: 7, 2: cwt[2]}}))
    header_case("cwt-sub-log-id", cbor2.dumps({**prot, 15: {1: cwt[1], 2: cwt[1]}}))
    header_case("cwt-sub-foreign", cbor2.dumps({**prot, 15: {1: cwt[1], 2: "other-log"}}))
    header_case("cwt-sub-mismatch", cbor2.dumps({**prot, 15: {1: cwt[1], 2: cwt[1] + "#1"}}))
    header_case("cwt-label-bool", cbor2.dumps({**prot, 15: {True: cwt[1], 2: cwt[2]}}))
    header_case("cwt-duplicate-iss", raw_map([(1, prot[1]), (3, prot[3]), (4, kid),
                                              (15, ("raw", raw_map([(1, cwt[1]), (1, cwt[1]), (2, cwt[2])])))]))
    header_case("cwt-not-map", cbor2.dumps({**prot, 15: [cwt[1], cwt[2]]}))
    header_case("cwt-iss-not-identifier",
                cbor2.dumps({**prot, 15: {1: "not an id!", 2: "not an id!"}}))

    header_case("alg-ed25519-fully-specified", cbor2.dumps({**prot, 1: -19}))
    header_case("crit-understood", cbor2.dumps({**prot, 2: [1]}))
    header_case("crit-not-understood", cbor2.dumps({**prot, 2: [99], 99: "x"}))
    header_case("crit-empty", cbor2.dumps({**prot, 2: []}))
    header_case("iv-and-partial-iv", cbor2.dumps({**prot, 5: b"\x00" * 16, 6: b"\x00"}))
    header_case("text-label-1-beside-alg", cbor2.dumps({**prot, "1": -8}))
    header_case("true-label-beside-alg", raw_map([*prot.items(), (True, "x")]))
    header_case("crit-lists-crit", cbor2.dumps({**prot, 2: [2]}))
    sig = LOG_KEY.sign(cbor2.dumps(["Signature1", prot_bstr, b"", payload]))
    for name, unprotected in (("crit", {2: [1]}), ("kid-again", {4: kid}), ("partial-iv-beside-protected-iv", {6: b"\x00"}),
                              ("iv-text", {5: "x"})):
        base = cbor2.dumps({**prot, 5: b"\x00" * 16}) if name == "partial-iv-beside-protected-iv" else prot_bstr
        out[f"{label}-unprotected-{name}"] = sign(base, payload, unprotected=unprotected)
    out[f"{label}-outer-payload-nested-indefinite"] = b"\xd2\x84" + cbor2.dumps(prot_bstr) + b"\xa0" + b"\x5f\x5f" + \
        cbor2.dumps(payload) + b"\xff\xff" + cbor2.dumps(sig)
    out[f"{label}-outer-unprotected-noncanonical-empty"] = b"\xd2\x84" + cbor2.dumps(prot_bstr) + b"\xb8\x00" + \
        cbor2.dumps(payload) + cbor2.dumps(LOG_KEY.sign(cbor2.dumps(["Signature1", prot_bstr, b"", payload])))
    out[f"{label}-outer-untagged"] = sign(prot_bstr, payload, tag=None)
    out[f"{label}-outer-tag-17"] = sign(prot_bstr, payload, tag=17)
    out[f"{label}-outer-unprotected-label"] = sign(prot_bstr, payload, unprotected={33: b"x"})
    sig = LOG_KEY.sign(cbor2.dumps(["Signature1", prot_bstr, b"", payload]))
    out[f"{label}-outer-unprotected-null"] = cbor2.dumps(cbor2.CBORTag(18, [prot_bstr, None, payload, sig]))
    out[f"{label}-outer-detached"] = cbor2.dumps(cbor2.CBORTag(18, [prot_bstr, {}, None, sig]))
    out[f"{label}-outer-five-elements"] = sign(prot_bstr, payload, extra=b"")
    out[f"{label}-outer-empty-signature"] = sign(prot_bstr, payload, signature=b"")
    out[f"{label}-outer-bad-signature"] = sign(prot_bstr, payload, signature=bytes(64))
    long_head = b"\x59" + len(payload).to_bytes(2, "big") if len(payload) < 256 else None
    if long_head:
        out[f"{label}-outer-payload-long-length"] = b"\xd2\x84" + cbor2.dumps(prot_bstr) + b"\xa0" + long_head + \
            payload + cbor2.dumps(sig)
    return out


def payload_with(claims: dict, name: str, value_hex: str) -> bytes:
    """The claims map with ``name``'s value replaced by raw CBOR octets."""
    items = [(k, ("raw", bytes.fromhex(value_hex)) if k == name else v) for k, v in claims.items()]
    if name not in claims:
        items.append((name, ("raw", bytes.fromhex(value_hex))))
    return raw_map(items)


def python_verdict(statement: bytes) -> str:
    try:
        read_checkpoint(statement)
    except eb.BookError as exc:
        return str(exc)
    except Exception as exc:  # noqa: BLE001 -- any other failure is a reader defect, reported as such
        return f"UNEXPECTED {type(exc).__name__}: {exc}"
    return "accept"


def main() -> int:
    if sys.argv[1:2] == ["cases"] and len(sys.argv) == 3:
        rows = [{"name": name, "statement_hex": statement.hex(), "python": python_verdict(statement)}
                for name, statement in cases().items()]
        with open(sys.argv[2], "w", encoding="utf-8") as f:
            json.dump(rows, f, indent=1)
        return 0
    if sys.argv[1:2] == ["compare"] and len(sys.argv) == 4:
        rows = json.load(open(sys.argv[2], encoding="utf-8"))
        go = json.load(open(sys.argv[3], encoding="utf-8"))
        bare = [row["name"].split("-", 1)[1] for row in rows]
        unknown = [case for case in (*BOTH_REFUSE, *BOTH_ACCEPT, *GO_STILL_REFUSES) if case not in bare]
        unknown += [start for start in BOTH_REFUSE_STARTS if not any(name.startswith(start) for name in bare)]
        if unknown:
            raise SystemExit(f"the harness does not make these listed cases: {unknown}")
        wrong = 0
        for row in rows:
            py, g = row["python"], go[row["name"]]
            py_v, go_v = ("accept" if v == "accept" else "refuse" for v in (py, g))
            want = required(row["name"])
            ok = py_v == go_v and not py.startswith("UNEXPECTED") and (want is None or py_v == want[0])
            still = GO_STILL_REFUSES.get(row["name"].split("-", 1)[1])
            if still:
                ok = py_v == "accept" and go_v == "refuse"
                want = ("accept", f"{want[1]}; Go refuses it {still}")
            wrong += not ok
            print(f"{'ok  ' if ok else 'FAIL'} {row['name']}: go={go_v} python={py_v}"
                  + (f"  [both must {want[0]}; {want[1]}]" if want else "")
                  + ("" if ok else f"\n     go: {g}\n     py: {py}")
                  + ("\n     Go accepts it now: remove it from GO_STILL_REFUSES" if still and go_v == "accept" else ""))
        print(f"\n{len(rows)} cases: {len(rows) - wrong} as required, {wrong} not")
        return 1 if wrong else 0
    raise SystemExit("usage: checkpoint_parity.py cases OUT | compare CASES GO_VERDICTS")


if __name__ == "__main__":
    sys.exit(main())
