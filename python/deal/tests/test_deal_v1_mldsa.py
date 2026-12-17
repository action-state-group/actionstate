# SPDX-License-Identifier: Apache-2.0
"""testdata/x-deal-v1-mldsa/vectors.json: sent, book and report pairs signed
with Ed25519, ML-DSA-65 and ML-DSA-87 verify or are refused as stated, as Go
and Rust read them."""

import json
from pathlib import Path

import pytest

import evidencebook_deal.v1 as v1

VECTORS = Path(__file__).resolve().parents[3] / "testdata" / "x-deal-v1-mldsa" / "vectors.json"
CASES = json.loads(VECTORS.read_text())["cases"]


def _bytes(pair: dict) -> bytes:
    return json.dumps(pair, separators=(",", ":"), ensure_ascii=False).encode()


def test_every_case_is_read():
    assert len(CASES) == 40


@pytest.mark.parametrize("case", CASES, ids=lambda c: c["name"])
def test_mldsa_pair(case):
    pair = _bytes(case["pair"])
    read = {
        "sent": lambda: v1.verify_sent(pair),
        "book": lambda: v1.verify_book(pair),
        "report": lambda: v1.verify_report(pair, _bytes(case["first"])),
    }[case["kind"]]
    if case.get("valid", False):
        read()
    else:
        with pytest.raises(v1.StageError):
            read()


def test_mldsa_payment_check():
    """testdata/x-deal-v1-mldsa/payment.json: the payment check over ML-DSA-65
    parties passes, and a leg of a key that is neither party's is refused
    (evidencebook#1552)."""
    from evidencebook_deal.v1 import payment

    v = json.loads(VECTORS.with_name("payment.json").read_text())
    legs = [_bytes(leg) for leg in v["legs"]]
    inp = payment.PaymentInput(offer=_bytes(v["offer"]), offer_digest=v["offer_digest"],
                               acceptor_key=v["acceptor_key"], row=v["row"], legs=legs)
    res = payment.payment_check(inp)
    assert res.check == "pass", res.reason
    assert not res.excluded
    assert len(res.checked_over) == 3
    assert v["pending"] not in res.checked_over, "the superseded leg is not read"

    inp = payment.PaymentInput(offer=inp.offer, offer_digest=inp.offer_digest, acceptor_key=inp.acceptor_key,
                               row=inp.row, legs=[legs[1], _bytes(v["stranger"])])
    with pytest.raises(v1.StageError, match="neither party's key"):
        payment.payment_check(inp)
