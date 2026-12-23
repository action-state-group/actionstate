# SPDX-License-Identifier: Apache-2.0
"""A backfilled buyer's sample purchases seal the sample seller's name, so his History rows name it (evidencebook#2653)."""
import time
from unittest import mock

import pytest

import cast
import seed


def sealed_names(monkeypatch, buyer_name: str) -> set[str]:
    """Every name the buyer of one sample deal gives the other side, in what it seals."""
    monkeypatch.setattr(seed, "BACKFILL", {"becket": 7})
    monkeypatch.setattr(seed.flow, "seller_decision", lambda price: {})
    monkeypatch.setattr(seed.flow, "sample_buyer_decision", lambda price: {"pack": {"digest": "d"}})
    monkeypatch.setattr(seed.pt, "payment_ref_type", lambda leg: "preimage")
    buyer, seller = mock.MagicMock(), mock.MagicMock()
    buyer.name, seller.name = buyer_name, "sample-seller-becket"
    buyer.perform_return.return_value = seller.perform_return.return_value = ("file", "record")
    seed.sample_deal(buyer, seller, 0, {}, int(time.time()) + seed.MAKE_S, "Sample purchase", "sample history",
                     returned=True)
    names = {buyer.intent.call_args.args[5], buyer.check.call_args.args[4], buyer.perform_return.call_args.args[3]}
    assert buyer.intent.called and buyer.check.called and buyer.perform_return.called
    return names


@pytest.mark.parametrize("buyer, name", [("becket", cast.BACKFILL_SELLER), ("sample-buyer-tallbrook", "the seller")])
def test_the_buyer_of_a_backfilled_history_names_the_sample_seller(monkeypatch, buyer, name):
    assert sealed_names(monkeypatch, buyer) == {name}
