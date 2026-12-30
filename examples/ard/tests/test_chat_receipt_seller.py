# SPDX-License-Identifier: Apache-2.0
"""The seller's name a buyer's own verified keep copy carries (evidencebook-skills#560): the name and domain of the
x-deal-v1 extension's ``book.opening``. A blank, missing or non-text name is no name."""
from __future__ import annotations

import pytest

import receipt


def _copy(name="Aldermoss Badge Works", domain="alder.test", opening=True):
    seller = {"name": {"nonce": "n" * 64, "text": name}}
    if domain is not None:
        seller["domain"] = {"nonce": "d" * 64, "text": domain}
    book = {"agreement": {}, "opening": {"intent": {}, "seller": seller}} if opening else {"agreement": {}}
    return {"extensions": {"x-deal-v1": {"sealed_report": "r", "book": book}}}


def test_the_copys_name_and_domain():
    assert receipt.sealed_seller(_copy()) == "Aldermoss Badge Works (alder.test)"
    assert receipt.sealed_seller(_copy(), domain=False) == "Aldermoss Badge Works"
    assert receipt.sealed_seller(_copy(domain=None)) == "Aldermoss Badge Works"


@pytest.mark.parametrize("copy", [
    _copy(opening=False), _copy(name="  ", domain="alder.test"), {"extensions": []},
    {"extensions": {"x-deal-v1": {"book": {"opening": {"seller": {"name": {"text": 7}}}}}}},
], ids=["no-opening", "blank-name", "no-extension", "non-text"])
def test_a_copy_without_a_usable_name_gives_none(copy):
    assert receipt.sealed_seller(copy) == ""
