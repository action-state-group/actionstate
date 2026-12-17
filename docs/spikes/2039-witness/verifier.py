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
P = 2**255 - 19
# y coordinates (mod p) of the eight points of small order of edwards25519; the sign bit is ignored.
_Y8 = int.from_bytes(bytes.fromhex("c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a"), "little")
SMALL_ORDER_Y = frozenset({0, 1, P - 1, _Y8, P - _Y8})
MAX_RECEIPT = 10 * 1024 * 1024
MAX_IAT = 2**53 - 1
PRIVATE = -65536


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
        if arg >= 1 << 63:
            raise Malformed("integer below -2^63")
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


def _canonical_not_small(point: bytes) -> bool:
    y = int.from_bytes(point, "little") & ((1 << 255) - 1)
    return y < P and y not in SMALL_ORDER_Y


def _ed25519_strict(key: bytes, sig: bytes, msg: bytes) -> bool:
    """RFC 8032 5.1.7 cofactorless equation, with A and R canonical and not of small order and S < L."""
    if len(key) != 32 or len(sig) != 64 or not (_canonical_not_small(key) and _canonical_not_small(sig[:32])):
        return False
    if int.from_bytes(sig[32:], "little") >= L:
        return False
    try:
        Ed25519PublicKey.from_public_bytes(key).verify(sig, msg)
    except (InvalidSignature, ValueError):
        return False
    return True


def head(major: int, n: int) -> bytes:
    if n < 24:
        return bytes([major << 5 | n])
    for info, size in ((24, 1), (25, 2), (26, 4), (27, 8)):
        if n < 1 << (8 * size):
            return bytes([major << 5 | info]) + n.to_bytes(size, "big")
    raise ValueError("argument too large")


def sig_structure(protected: bytes, root: bytes) -> bytes:
    """RFC 9052 4.4 Sig_structure with an empty external AAD."""
    return (head(4, 4) + head(3, 10) + b"Signature1" + head(2, len(protected)) + protected + head(2, 0)
            + head(2, len(root)) + root)


@dataclass
class Result:
    status: str  # "PASS", "FAIL" or "NOT_CHECKED" (profile 6.2.2: no key of the type listed)
    reason: str = ""
    iat: int | None = None
    steps: list[str] = field(default_factory=list)


def public_failure(protected: dict) -> str | None:
    """The public-file restrictions on a Receipt (ucp-extension.md 13.2): only alg, vds, optionally kid
    (32 octets) and CWT_Claims holding only iat, a non-negative integer, and no private-use label."""
    if set(protected) - {1, 4, 15, 395}:
        return f"protected labels outside alg, kid, CWT_Claims, vds: {sorted(set(protected) - {1, 4, 15, 395})}"
    if 4 in protected and len(protected[4]) != 32:
        return "kid is not 32 octets"
    if 15 in protected:
        c = protected[15]
        if set(c) != {6}:
            return f"CWT_Claims carry more than iat: {sorted(map(str, c))}"
        if not (type(c[6]) is int and c[6] >= 0):
            return "iat is not a non-negative integer"
    return None


def path_length(size: int, index: int) -> int:
    """RFC 9162 2.1.3.1: the number of hashes of the audit path for leaf ``index`` of a tree of ``size``."""
    n = 0
    while size > 1:
        k = 1 << ((size - 1).bit_length() - 1)
        size, index = (k, index) if index < k else (size - k, index - k)
        n += 1
    return n


def _is_int(x) -> bool:
    return type(x) is int


def parse(receipt: bytes):
    """Step 1 of 6.2.2: (alg, protected_bytes, headers, proofs, signature) or Malformed."""
    if not 0 < len(receipt) <= MAX_RECEIPT:
        raise Malformed("not 1 to 10,485,760 octets")
    tagged = decode(receipt, top=True)
    if not isinstance(tagged, Tag) or not isinstance(tagged.value, list) or len(tagged.value) != 4:
        raise Malformed("not a tag-18 COSE_Sign1 of four items")
    protected_b, unprotected, payload, signature = tagged.value
    if not (isinstance(protected_b, bytes) and protected_b and payload is None):
        raise Malformed("protected header empty or payload attached")
    if not (isinstance(signature, bytes) and len(signature) == 64):
        raise Malformed("signature not 64 octets")
    headers = decode(protected_b)
    if not isinstance(headers, dict):
        raise Malformed("protected header not a map")
    for label, value in headers.items():
        if _is_int(label) and label == 1:
            ok = _is_int(value) and value in (-8, -19, -7)
        elif _is_int(label) and label == 395:
            ok = _is_int(value) and value == 1
        elif _is_int(label) and label == 4:
            ok = isinstance(value, bytes)
        elif _is_int(label) and label == 15:
            ok = isinstance(value, dict)
        else:
            ok = _is_int(label) and label < PRIVATE
        if not ok:
            raise Malformed(f"protected label {label!r} is not allowed or has the wrong value")
    if 1 not in headers or 395 not in headers:
        raise Malformed("protected header lacks alg or vds")
    if not isinstance(unprotected, dict) or list(unprotected) != [396]:
        raise Malformed("unprotected header is not exactly vdp")
    vdp = unprotected[396]
    if not isinstance(vdp, dict) or list(vdp) != [-1]:
        raise Malformed("vdp is not exactly the inclusion proofs (-1)")
    raw = vdp[-1]
    if not isinstance(raw, list) or not 1 <= len(raw) <= 16:
        raise Malformed("not one to 16 inclusion proofs")
    proofs = []
    for blob in raw:
        proof = decode(blob) if isinstance(blob, bytes) else None
        if not isinstance(proof, list) or len(proof) != 3:
            raise Malformed("inclusion proof is not [tree_size, leaf_index, inclusion_path]")
        size, index, path = proof
        if not (_is_int(size) and _is_int(index)) or not 0 <= index < size <= 1 << 62:
            raise Malformed("tree_size or leaf_index out of range")
        if not isinstance(path, list) or len(path) != path_length(size, index) \
                or not all(isinstance(p, bytes) and len(p) == 32 for p in path):
            raise Malformed("inclusion path does not fit tree_size and leaf_index")
        proofs.append((size, index, path))
    return headers[1], protected_b, headers, proofs, signature


def verify_receipt(receipt: bytes, entry: bytes, keys: list[bytes], *, public: bool = False) -> Result:
    """Verify one Receipt for the leaf entry ``entry`` under the raw Ed25519 public ``keys`` (the relying
    party's policy). An ES256 Receipt is NOT_CHECKED, as this verifier lists no P-256 key. With ``public`` the
    13.2 header restrictions are applied first, as AAC's reader does."""
    try:
        alg, protected_b, headers, proofs, signature = parse(receipt)
    except (Malformed, ValueError, TypeError, RecursionError) as exc:
        return Result("FAIL", f"not of the 6.2.2 form: {exc}")
    if public and (why := public_failure(headers)):
        return Result("FAIL", f"public-file restriction: {why}")
    if alg == -7 or not keys:
        return Result("NOT_CHECKED", "no key of the type the alg needs in the policy")
    claims = headers.get(15)
    iat = claims.get(6) if isinstance(claims, dict) else None
    iat = iat if _is_int(iat) and 0 <= iat <= MAX_IAT else None
    roots = [root_from_inclusion(leaf_hash(entry), index, size, path) for size, index, path in proofs]
    for key in keys:
        for root in roots:
            if _ed25519_strict(key, signature, sig_structure(protected_b, root)):
                return Result("PASS", iat=iat)
    return Result("FAIL", "no listed key verifies the receipt over this entry")
