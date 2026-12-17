"""Controls and mutants for verifier.py. No network: every receipt is a recorded file or built here."""
import base64
import hashlib
import json
import os
import sys
from pathlib import Path

import cbor2
import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.hazmat.primitives.serialization import Encoding, PublicFormat

import verifier as v

V = Path(__file__).parent / "vectors"


def RAW(k):
    return k.public_key().public_bytes(Encoding.Raw, PublicFormat.Raw)


def merkle_root(leaves):  # RFC 9162 section 2.1.1
    if len(leaves) == 1:
        return leaves[0]
    k = 1 << ((len(leaves) - 1).bit_length() - 1)
    return hashlib.sha256(b"\x01" + merkle_root(leaves[:k]) + merkle_root(leaves[k:])).digest()


def path(leaves, m):  # RFC 9162 section 2.1.3.1
    if len(leaves) == 1:
        return []
    k = 1 << ((len(leaves) - 1).bit_length() - 1)
    if m < k:
        return path(leaves[:k], m) + [merkle_root(leaves[k:])]
    return path(leaves[k:], m - k) + [merkle_root(leaves[:k])]


def receipt(key, entries, index, *, protected=None, unprotected=None, alg=-19):
    leaves = [v.leaf_hash(e) for e in entries]
    p = cbor2.dumps(protected if protected is not None else {1: alg, 4: RAW(key), 395: 1, 15: {6: 1794148710}})
    sig = key.sign(v.sig_structure(p, merkle_root(leaves)))
    up = unprotected if unprotected is not None else {396: {-1: [cbor2.dumps([len(leaves), index, path(leaves, index)])]}}
    return cbor2.dumps(cbor2.CBORTag(18, [p, up, None, sig]))


KEY = Ed25519PrivateKey.generate()
ENTRIES = [hashlib.sha256(b"e%d" % i).digest() for i in range(7)]


@pytest.mark.parametrize("n", [1, 2, 3, 5, 7])
def test_every_leaf_of_every_size(n):
    for i in range(n):
        assert v.verify_receipt(receipt(KEY, ENTRIES[:n], i), ENTRIES[i], [RAW(KEY)], public=True).status == "PASS"


def test_iat_is_reported():
    assert v.verify_receipt(receipt(KEY, ENTRIES, 3), ENTRIES[3], [RAW(KEY)]).iat == 1794148710


MUTANTS = {
    "wrong entry": lambda: (receipt(KEY, ENTRIES, 3), ENTRIES[4], [RAW(KEY)]),
    "wrong key": lambda: (receipt(KEY, ENTRIES, 3), ENTRIES[3], [RAW(Ed25519PrivateKey.generate())]),
    "altered path": lambda: (receipt(KEY, ENTRIES, 3, unprotected={396: {-1: [cbor2.dumps([7, 3, [b"\0" * 32] * 3])]}}),
                             ENTRIES[3], [RAW(KEY)]),
    "path too short": lambda: (receipt(KEY, ENTRIES, 3, unprotected={396: {-1: [cbor2.dumps([7, 3, []])]}}),
                               ENTRIES[3], [RAW(KEY)]),
    "crit label": lambda: (receipt(KEY, ENTRIES, 3, protected={1: -19, 4: RAW(KEY), 395: 1, 2: [1]}),
                           ENTRIES[3], [RAW(KEY)]),
    "extra protected label": lambda: (receipt(KEY, ENTRIES, 3, protected={1: -19, 395: 1, 5: b"x"}),
                                      ENTRIES[3], [RAW(KEY)]),
    "wrong vds": lambda: (receipt(KEY, ENTRIES, 3, protected={1: -19, 395: 2}), ENTRIES[3], [RAW(KEY)]),
    "vds is true": lambda: (receipt(KEY, ENTRIES, 3, protected={1: -19, 395: True}), ENTRIES[3], [RAW(KEY)]),
    "kid not bytes": lambda: (receipt(KEY, ENTRIES, 3, protected={1: -19, 4: "text", 395: 1}), ENTRIES[3], [RAW(KEY)]),
    "CWT_Claims not a map": lambda: (receipt(KEY, ENTRIES, 3, protected={1: -19, 395: 1, 15: 5}), ENTRIES[3], [RAW(KEY)]),
    "text label": lambda: (receipt(KEY, ENTRIES, 3, protected={1: -19, 395: 1, "x": 1}), ENTRIES[3], [RAW(KEY)]),
    "integer below -2^63": lambda: (receipt(KEY, ENTRIES, 3, protected={1: -19, 395: 1, -70000: -(1 << 63) - 1}),
                                    ENTRIES[3], [RAW(KEY)]),
    "path one hash too long": lambda: (receipt(KEY, ENTRIES, 3, unprotected={396: {-1: [cbor2.dumps(
        [7, 3, path([v.leaf_hash(e) for e in ENTRIES], 3) + [b"\0" * 32]])]}}), ENTRIES[3], [RAW(KEY)]),
    "proof not an array": lambda: (receipt(KEY, ENTRIES, 3, unprotected={396: {-1: [cbor2.dumps({1: 2})]}}),
                                   ENTRIES[3], [RAW(KEY)]),
    "extra unprotected label": lambda: (receipt(KEY, ENTRIES, 3, unprotected={396: {-1: []}, 1: 2}),
                                        ENTRIES[3], [RAW(KEY)]),
    "trailing octet": lambda: (receipt(KEY, ENTRIES, 3) + b"\0", ENTRIES[3], [RAW(KEY)]),
}


@pytest.mark.parametrize("name", MUTANTS)
def test_mutant_fails(name):
    r, e, k = MUTANTS[name]()
    assert v.verify_receipt(r, e, k).status == "FAIL"


def test_array_head_not_shortest_is_refused():
    r = receipt(KEY, ENTRIES, 3)
    assert r[1] == 0x84  # tag 18 is d2, then the array head
    bad = r[:1] + b"\x98\x04" + r[2:]
    assert v.verify_receipt(bad, ENTRIES[3], [RAW(KEY)]).status == "FAIL"


def test_es256_receipt_is_not_checked_without_a_p256_key():
    r = receipt(KEY, ENTRIES, 3, protected={1: -7, 395: 1})
    assert v.verify_receipt(r, ENTRIES[3], [RAW(KEY)]).status == "NOT_CHECKED"


def test_large_protected_header_does_not_raise():
    r = receipt(KEY, ENTRIES, 3, protected={1: -19, 395: 1, -70000: b"x" * 70000})
    assert v.verify_receipt(r, ENTRIES[3], [RAW(KEY)]).status == "PASS"


@pytest.mark.parametrize("iat,expected", [(0, 0), (2**53 - 1, 2**53 - 1), (2**53, None), (-1, None), ("x", None)])
def test_iat_outside_its_range_is_no_time(iat, expected):
    r = receipt(KEY, ENTRIES, 3, protected={1: -19, 395: 1, 15: {6: iat}})
    got = v.verify_receipt(r, ENTRIES[3], [RAW(KEY)])
    assert got.status == "PASS" and got.iat == expected


def test_small_order_and_non_canonical_points_are_refused():
    ident = (1).to_bytes(32, "little")  # the identity: a key of small order
    noncanon = (2**255 - 19 + 5).to_bytes(32, "little")  # y = p + 5 >= p
    sig = bytes(64)
    for key in (ident, noncanon):
        assert not v._ed25519_strict(key, sig, b"m")
    good = KEY.sign(b"m")
    assert v._ed25519_strict(RAW(KEY), good, b"m")
    assert not v._ed25519_strict(RAW(KEY), ident + good[32:], b"m")
    assert not v._ed25519_strict(RAW(KEY), noncanon + good[32:], b"m")


def test_no_key_is_not_checked():
    assert v.verify_receipt(receipt(KEY, ENTRIES, 0), ENTRIES[0], []).status == "NOT_CHECKED"


def test_high_s_signature_is_refused():
    r = list(cbor2.loads(receipt(KEY, ENTRIES, 0)).value)
    s = int.from_bytes(r[3][32:], "little") + v.L
    r[3] = r[3][:32] + (s % 2**256).to_bytes(32, "little")
    assert v.verify_receipt(cbor2.dumps(cbor2.CBORTag(18, r)), ENTRIES[0], [RAW(KEY)]).status == "FAIL"


def test_public_file_restrictions():
    cwt = {1: -19, 4: RAW(KEY), 395: 1, 15: {1: "https://x", 2: "log", 6: 1}}
    r = receipt(KEY, ENTRIES, 0, protected=cwt)
    assert v.verify_receipt(r, ENTRIES[0], [RAW(KEY)]).status == "PASS"
    assert "CWT_Claims" in v.verify_receipt(r, ENTRIES[0], [RAW(KEY)], public=True).reason
    text_kid = receipt(KEY, ENTRIES, 0, protected={1: -19, 4: b"x" * 43, 395: 1})
    assert "kid" in v.verify_receipt(text_kid, ENTRIES[0], [RAW(KEY)], public=True).reason


# ---- controls from AAC's committed vectors (agent-action-capsule 9964193, vectors/ucp-extension) ----
def b64(s):
    return base64.urlsafe_b64decode(s + "=" * (-len(s) % 4))


def aac_receipts():
    proofs = json.load(open(V / "aac-deal-7f3a1c.proofs.json"))
    policy = json.load(open(V / "aac-witness-policy.json"))
    keys = [bytes.fromhex(k)[12:] for w in policy["witnesses"] for k in w["keys"]]
    for st in proofs["stamps"]:
        digest = hashlib.sha256(b64(st["checkpoint"])).digest()
        for r in st["receipts"]:
            yield b64(r), digest, keys


def test_aac_stamp_receipts_pass_under_aac_leaf_rule():
    got = [v.verify_receipt(r, d, k, public=True) for r, d, k in aac_receipts()]
    assert got and all(x.status == "PASS" for x in got)


AAC = os.environ.get("AAC_PYTHON_DIR")


@pytest.mark.skipif(not AAC, reason="AAC_PYTHON_DIR not set")
def test_differential_against_aac_check_anchor_receipt():
    """Random structural and byte mutations of AAC's own stamp receipts: this verifier and AAC's
    check_anchor_receipt agree on PASS, FAIL and NOT_CHECKED for every one."""
    import random
    sys.path.insert(0, AAC)
    from agent_action_capsule.witness import check_anchor_receipt
    policy = json.load(open(V / "aac-witness-policy.json"))
    rng = random.Random(1)
    checked = 0
    for r, d, k in aac_receipts():
        cases = [r]
        for _ in range(3000):
            m = bytearray(r)
            for _ in range(rng.choice([1, 1, 2])):
                m[rng.randrange(len(m))] = rng.randrange(256)
            cases.append(bytes(m))
        cases += [r[:n] for n in (0, 1, 10, len(r) - 1)] + [r + b"\0"]
        for c in cases:
            want = check_anchor_receipt(d.hex(), c, policy).status
            got = v.verify_receipt(c, d, k).status
            assert got == want, (want, got, c.hex())
            checked += 1
    assert checked > 3000


@pytest.mark.skipif(not AAC, reason="AAC_PYTHON_DIR not set")
def test_hand_built_mutants_agree_with_aac():
    sys.path.insert(0, AAC)
    from agent_action_capsule.witness import check_anchor_receipt
    cases = [f() for f in MUTANTS.values()] + [
        (receipt(KEY, ENTRIES, 3, protected={1: -7, 395: 1}), ENTRIES[3], [RAW(KEY)]),
        (receipt(KEY, ENTRIES, 3, protected={1: -19, 395: 1, -70000: b"x" * 70000}), ENTRIES[3], [RAW(KEY)]),
        (receipt(KEY, ENTRIES, 3), ENTRIES[3], [RAW(KEY)])]
    for r, e, k in cases:
        policy = {"witnesses": [{"name": "w", "keys": [(bytes.fromhex("302a300506032b6570032100") + x).hex()
                                                       for x in k]}]}
        want = check_anchor_receipt(e.hex(), r, policy).status
        assert v.verify_receipt(r, e, k).status == want


def test_aac_stamp_receipt_fails_under_service_leaf_rule():
    r, d, k = next(aac_receipts())
    assert v.verify_receipt(r, b"some statement bytes", k).status == "FAIL"


# ---- the recorded ts.isoluce.net receipts (read-only GETs of already-registered entries) ----
SERVICE_KEY = b64(json.load(open(V / "ts-isoluce-net.jwks.json"))["keys"][0]["x"])
STATEMENT = (V / "verdict-record.signed-statement.cose").read_bytes()
RECORDED = ["verdict-record.receipt.cbor", "live-entry-signed-size-0.receipt.cbor"]


@pytest.mark.parametrize("name", RECORDED)
def test_service_receipt_passes_under_service_leaf_rule(name):
    assert v.verify_receipt((V / name).read_bytes(), STATEMENT, [SERVICE_KEY]).status == "PASS"


@pytest.mark.parametrize("name", RECORDED)
def test_service_receipt_fails_under_aac_leaf_rule(name):
    """AAC 6.2.2: the leaf entry is the 32 octets of a checkpoint digest, not the statement."""
    digest = hashlib.sha256(STATEMENT).digest()
    assert v.verify_receipt((V / name).read_bytes(), digest, [SERVICE_KEY]).status == "FAIL"


@pytest.mark.parametrize("name", RECORDED)
def test_service_receipt_breaks_the_public_header_restrictions(name):
    """Two separate breaks, each independent of the leaf: kid is 43 ASCII octets (base64url text), and
    CWT_Claims carry iss and sub beside iat."""
    receipt_bytes = (V / name).read_bytes()
    r = v.verify_receipt(receipt_bytes, STATEMENT, [SERVICE_KEY], public=True)
    assert r.status == "FAIL" and "kid" in r.reason
    protected = cbor2.loads(cbor2.loads(receipt_bytes).value[0])
    assert len(protected[4]) == 43 and set(protected[15]) == {1, 2, 6}
    assert "CWT_Claims" in v.public_failure({**protected, 4: b"\0" * 32})
