# SPDX-License-Identifier: Apache-2.0
"""Maya's chat receipt names the seller only as her own verified keep copy carries it (evidencebook-skills#560): the
name and domain of the x-deal-v1 extension's ``book.opening``, which capsulectl verify checks (evidencebook
``VerifyReportBundle``). A copy without it, one that does not verify, or a blank name leaves the name out; it is never
filled from the ``counterparty`` the tool passes. No binary is run: the party is a stand-in that hands back a copy."""
from __future__ import annotations

import json

import pytest

import flow
import party as pt
import receipt

DEAL = "deal-c139be6c00000000"
FIRST = "Your receipt for deal c139be6c"


class _Party:
    def __init__(self, tmp_path, copy: dict, verdict: str = "VALID"):
        self._copy, self._verdict, self._tmp = copy, verdict, tmp_path
        self.dir = tmp_path

    def report(self, deal_id):
        return {"report": {"as_of": "2026-11-29T19:48:00Z", "rows": []}}

    def bundle(self, deal_id):
        path = self._tmp / "keep-copy.json"
        path.write_text(json.dumps(self._copy))
        return path

    def verify(self, bundle, proof=None):
        return {"verdict": self._verdict, "extensions": []}

    def log(self, *_):
        pass


def _copy(name="Alder Print Co.", domain="alder.test", opening=True):
    seller = {"name": {"nonce": "n" * 64, "text": name}}
    if domain is not None:
        seller["domain"] = {"nonce": "d" * 64, "text": domain}
    book = {"agreement": {}, "opening": {"intent": {}, "seller": seller}} if opening else {"agreement": {}}
    return {"extensions": {"x-deal-v1": {"sealed_report": "r", "book": book}}}


@pytest.fixture(autouse=True)
def _offline(monkeypatch):
    monkeypatch.setattr(pt, "witnessed", lambda: False)
    monkeypatch.setattr(receipt, "_countersigned", lambda p, deal_id: None)
    monkeypatch.setattr(flow, "delivery_record", lambda p, deal_id: None)


def _first(tmp_path, copy, verdict="VALID", counterparty="Alder Print Co.", seller=False, name="Maya"):
    out = receipt.receipt_text(_Party(tmp_path, copy, verdict), name, DEAL, real=False, seller=seller,
                               counterparty=counterparty)
    return out.splitlines()[0]


def test_a_copy_that_carries_the_name_opens_the_line_with_it(tmp_path):
    line = _first(tmp_path, _copy())
    assert line.startswith(f"{FIRST} with the seller you recorded as Alder Print Co. (alder.test), from your own records"), line


def test_a_name_without_a_domain_says_the_name_alone(tmp_path):
    line = _first(tmp_path, _copy(domain=None))
    assert " as Alder Print Co., from your own records" in line, line


def test_the_name_is_the_copys_not_the_labels(tmp_path):
    line = _first(tmp_path, _copy(name="Another Shop", domain=None), counterparty="Alder Print Co.")
    assert "Another Shop" in line and "Alder" not in line, line


@pytest.mark.parametrize("copy,verdict", [
    (_copy(opening=False), "VALID"),                   # the copy carries no opening
    (_copy(name="  ", domain="alder.test"), "VALID"),  # a blank name is no name
    (_copy(), "INVALID"),                              # a copy that did not verify names nothing
    ({"extensions": []}, "VALID"),                     # no x-deal-v1 extension
    ({"extensions": {"x-deal-v1": {"book": {"opening": {"seller": {"name": {"text": 7}}}}}}}, "VALID"),
], ids=["no-opening", "blank-name", "not-valid", "no-extension", "non-text"])
def test_a_copy_without_a_usable_name_leaves_it_out_and_never_fills_it(tmp_path, copy, verdict):
    line = _first(tmp_path, copy, verdict, counterparty="Alder Print Co.")
    assert line.startswith(f"{FIRST}, from your own records"), line
    assert "Alder" not in line and "seller it recorded" not in line, line


def test_a_sellers_own_receipt_is_unchanged(tmp_path):
    line = _first(tmp_path, _copy(), seller=True, name="Kestrel Print", counterparty="Maya")
    assert line.startswith("Kestrel Print: your receipt for deal c139be6c, from your own records"), line
    assert "recorded as" not in line


def test_a_copy_that_cannot_be_read_again_names_no_one(tmp_path):
    party = _Party(tmp_path, _copy())
    party.bundle = lambda deal_id: tmp_path / "gone.json"  # verify said VALID; the file is not there
    out = receipt.receipt_text(party, "Maya", DEAL, real=False, seller=False, counterparty="Alder Print Co.")
    assert out.splitlines()[0].startswith(f"{FIRST}, from your own records"), out


def test_the_buyers_receipt_says_your_never_her_name_or_its(tmp_path):
    """evidencebook-skills#665 (Sherlock2, over #581's "Maya's receipt"): read in its owner's own window, the receipt says
    "Your receipt for deal ...", whatever the name given; the line that cannot be read says it the same way."""
    first = _first(tmp_path, _copy())
    assert first.startswith("Your receipt for deal c139be6c") and "its receipt" not in first and "Maya" not in first, first
    assert _first(tmp_path, _copy(), name="Dana").startswith("Your receipt for deal c139be6c")
    party = _Party(tmp_path, _copy())
    party.report = lambda deal_id: (_ for _ in ()).throw(pt.Refused("no report"))
    out = receipt.receipt_text(party, "Maya", DEAL, real=False, seller=False)
    assert out.startswith("Your receipt for deal c139be6c could not be read"), out