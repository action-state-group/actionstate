"""A verifier for COSE Receipts of an RFC 9162 transparency log, written from RFC 9162 section 2.1.3.2,
RFC 9942 / RFC 9052 and AAC interop-profile-v2 section 6.2.2, with the public-file restrictions of
docs/interop/ucp-extension.md section 13.2. It imports no code from AAC or scitt-cose.

The leaf entry is a parameter, because the two rules under test differ in it: the service hashes the
registered Signed Statement bytes (leaf = SHA-256(0x00 || statement)); AAC 6.2.2 hashes the 32 raw octets
of the checkpoint digest (leaf = SHA-256(0x00 || digest))."""
from __future__ import annotations

import hashlib
from dataclasses import dataclass, field

from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey

L = 2**252 + 27742317777372353535851937790883648493  # Ed25519 group order
# Encodings of the points of small order (RFC 8032 section 5.1.7 asks for the cofactorless equation; AAC
# 6.2.2 also refuses a key or R of small order).
SMALL_ORDER = {bytes.fromhex(h) for h in (
    "0100000000000000000000000000000000000000000000000000000000000000",
    "ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
    "0000000000000000000000000000000000000000000000000000000000000000",
    "0000000000000000000000000000000000000000000000000000000000000080",
    "c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a",
    "c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac03fa",
    "26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
    "26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc85")}


class Malformed(ValueError):
    pass


@dataclass(frozen=True)
class Tag:
    number: int
    value: object


def _decode(b: bytes, i: int, depth: int, top: bool):
    """One CBOR item under the 6.2.2 receipt encoding rule: definite lengths, shortest arguments, no
    repeated key, no float, no simple value but false/true/null, no tag but the outer 18, depth <= 16."""
    if depth > 16:
        raise Malformed("nested more than 16 levels")
    if i >= len(b):
        raise Malformed("truncated")
    major, info = b[i] >> 5, b[i] & 31
    i += 1
    if major == 7:
        if info in (20, 21, 22):
            return (False, True, None)[info - 20], i
        raise Malformed("float or simple value")
    if info < 24:
        arg = info
    elif info in (24, 25, 26, 27):
        n = 1 << (info - 24)
        if i + n > len(b):
            raise Malformed("truncated")
        arg = int.from_bytes(b[i:i + n], "big")
        i += n
        if arg < (24, 1 << 8, 1 << 16, 1 << 32)[info - 24]:
            raise Malformed("argument not in its shortest form")
    else:
        raise Malformed("indefinite length or reserved")
    if major == 0:
        return arg, i
    if major == 1:
        return -1 - arg, i
    if major in (2, 3):
        if i + arg > len(b):
            raise Malformed("truncated")
        raw = b[i:i + arg]
        if major == 3:
            try:
                return raw.decode("utf-8"), i + arg
            except UnicodeDecodeError:
                raise Malformed("text string not UTF-8") from None
        return raw, i + arg
    if major == 4:
        out = []
        for _ in range(arg):
            item, i = _decode(b, i, depth + 1, False)
            out.append(item)
        return out, i
    if major == 5:
        m: dict = {}
        for _ in range(arg):
            k, i = _decode(b, i, depth + 1, False)
            if not isinstance(k, (int, str)) or isinstance(k, bool):
                raise Malformed("map key neither integer nor text")
            v, i = _decode(b, i, depth + 1, False)
            if k in m:
                raise Malformed("repeated map key")
            m[k] = v
        return m, i
    if arg != 18 or not top:
        raise Malformed("tag other than the outer 18")
    v, i = _decode(b, i, depth + 1, False)
    return Tag(18, v), i


def decode(b: bytes, top: bool = False):
    item, end = _decode(b, 0, 0, top)
    if end != len(b):
        raise Malformed("trailing octets")
    return item


def leaf_hash(entry: bytes) -> bytes:
    return hashlib.sha256(b"\x00" + entry).digest()


def root_from_inclusion(leaf: bytes, index: int, size: int, path: list[bytes]) -> bytes:
    """RFC 9162 section 2.1.3.2."""
    if index >= size:
        raise Malformed("leaf_index not below tree_size")
    fn, sn, r = index, size - 1, leaf
    for p in path:
        if sn == 0:
            raise Malformed("path longer than the tree is deep")
        if fn & 1 or fn == sn:
            r = hashlib.sha256(b"\x01" + p + r).digest()
            if not fn & 1:
                while not fn & 1 and fn != 0:
                    fn >>= 1
                    sn >>= 1
        else:
            r = hashlib.sha256(b"\x01" + r + p).digest()
        fn >>= 1
        sn >>= 1
    if sn != 0:
        raise Malformed("path shorter than the tree is deep")
    return r


def _ed25519_strict(key: bytes, sig: bytes, msg: bytes) -> bool:
    if len(key) != 32 or len(sig) != 64 or key in SMALL_ORDER or sig[:32] in SMALL_ORDER:
        return False
    if int.from_bytes(sig[32:], "little") >= L:
        return False
    try:
        Ed25519PublicKey.from_public_bytes(key).verify(sig, msg)
    except (InvalidSignature, ValueError):
        return False
    return True


def sig_structure(protected: bytes, root: bytes) -> bytes:
    def head(major: int, n: int) -> bytes:
        return bytes([major << 5 | n]) if n < 24 else bytes([major << 5 | 24, n]) if n < 256 \
            else bytes([major << 5 | 25]) + n.to_bytes(2, "big")
    return (b"\x84" + head(3, 10) + b"Signature1" + head(2, len(protected)) + protected + b"\x40"
            + head(2, len(root)) + root)


@dataclass
class Result:
    status: str  # "PASS", "FAIL" or "NOT_CHECKED" (profile 6.2.2: no key of the type listed)
    reason: str = ""
    iat: int | None = None
    steps: list[str] = field(default_factory=list)


def public_failure(protected: dict) -> str | None:
    """The public-file restrictions on a Receipt (ucp-extension.md 13.2): only alg, vds, optionally kid
    (32 octets) and CWT_Claims holding only iat."""
    if set(protected) - {1, 4, 15, 395}:
        return f"protected labels outside alg, kid, CWT_Claims, vds: {sorted(set(protected) - {1, 4, 15, 395})}"
    if 4 in protected and not (isinstance(protected[4], bytes) and len(protected[4]) == 32):
        return "kid is not 32 octets"
    if 15 in protected:
        c = protected[15]
        if not isinstance(c, dict) or set(c) != {6}:
            return f"CWT_Claims carry more than iat: {sorted(map(str, c)) if isinstance(c, dict) else c}"
        if not (type(c[6]) is int and c[6] >= 0):
            return "iat is not a non-negative integer"
    return None


def verify_receipt(receipt: bytes, entry: bytes, keys: list[bytes], *, public: bool = False) -> Result:
    """Verify one Receipt for the leaf entry ``entry`` under the raw Ed25519 public ``keys`` (the relying
    party's policy). With ``public`` the 13.2 header restrictions are applied first, as AAC's reader does."""
    try:
        tagged = decode(receipt, top=True)
        if not isinstance(tagged, Tag) or not isinstance(tagged.value, list) or len(tagged.value) != 4:
            raise Malformed("not a tag-18 COSE_Sign1 of four items")
        protected_b, unprotected, payload, signature = tagged.value
        if not (isinstance(protected_b, bytes) and protected_b and payload is None
                and isinstance(signature, bytes) and len(signature) == 64):
            raise Malformed("protected empty, payload not detached or signature not 64 octets")
        protected = decode(protected_b)
        if not isinstance(protected, dict) or protected.get(395) != 1 or protected.get(1) not in (-8, -19):
            raise Malformed("alg not EdDSA/Ed25519 or vds not 1")
        if 2 in protected:
            raise Malformed("crit present")
        if any(not (k in (1, 4, 15, 395) or (isinstance(k, int) and k < -65536)) for k in protected):
            raise Malformed("protected label outside alg, kid, CWT_Claims, vds and private use")
        if not isinstance(unprotected, dict) or set(unprotected) != {396} or not isinstance(unprotected[396], dict) \
                or set(unprotected[396]) != {-1}:
            raise Malformed("unprotected is not exactly vdp with key -1")
        proofs = unprotected[396][-1]
        if not isinstance(proofs, list) or not 1 <= len(proofs) <= 16:
            raise Malformed("one to 16 inclusion proofs required")
        parsed = []
        for blob in proofs:
            if not isinstance(blob, bytes):
                raise Malformed("inclusion proof not a byte string")
            size, index, path = decode(blob)
            if not (type(size) is int and 1 <= size <= 2**62 and type(index) is int and 0 <= index < size
                    and isinstance(path, list) and all(isinstance(p, bytes) and len(p) == 32 for p in path)):
                raise Malformed("inclusion proof fields out of range")
            parsed.append((size, index, path))
    except (Malformed, ValueError, TypeError) as exc:
        return Result("FAIL", f"not of the 6.2.2 form: {exc}")
    if public and (why := public_failure(protected)):
        return Result("FAIL", f"public-file restriction: {why}")
    if not keys:
        return Result("NOT_CHECKED", "no key in the policy")
    iat = protected.get(15, {}).get(6) if isinstance(protected.get(15), dict) else None
    for key in keys:
        for size, index, path in parsed:
            try:
                root = root_from_inclusion(leaf_hash(entry), index, size, path)
            except Malformed:
                continue
            if _ed25519_strict(key, signature, sig_structure(protected_b, root)):
                return Result("PASS", iat=iat)
    return Result("FAIL", "no inclusion proof rebuilds a root the listed key signed")
