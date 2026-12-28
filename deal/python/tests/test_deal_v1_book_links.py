# SPDX-License-Identifier: Apache-2.0
"""The links between a book's records, over Go's shared cases
(testdata/deal-v1/holder/book-links.json)."""

import base64
import json
from pathlib import Path
from types import SimpleNamespace

import pytest

from actionstate_deal.v1 import book_links
from actionstate_deal.v1.sent import verify_book

V = json.loads((Path(__file__).resolve().parents[3] / "testdata" / "deal-v1" / "holder" / "book-links.json").read_text())


def _pair(name):
    return base64.b64decode(V["records"][name])


def _read(name):
    return verify_book(_pair(name))


def test_follows():
    for f in V["follows"]:
        assert book_links.follows(_read(f["prev"]), _read(f["next"])) is f["want"], f


@pytest.mark.parametrize("case", V["relied"], ids=lambda c: c["name"])
def test_relied_links(case):
    carried = [_read(n) for n in case["carried"]]
    side_of = {b.key_id: "buyer" for b in carried}
    holder = "buyer" if case["holder_is_signer"] else "seller"
    if case["error"]:
        with pytest.raises(ValueError, match=case["error"]):
            book_links.verify_relied_links(carried, side_of, holder, case["holder_agreement"])
        return
    got = book_links.verify_relied_links(carried, side_of, holder, case["holder_agreement"])
    assert got == sorted(case["unchecked"])


@pytest.mark.parametrize("case", V["not_counted"], ids=lambda c: c["name"])
def test_not_counted(case):
    held = []
    for name in case["held"]:
        b = _read(name)
        held.append(SimpleNamespace(record=_pair(name),
                                    received=SimpleNamespace(digest=b.record_id, sender_key=b.key_id)))
    got = book_links.not_counted_records(held, [_read("agreement").key_id])
    assert got == sorted(case["want"], key=lambda n: n["record_id"])
