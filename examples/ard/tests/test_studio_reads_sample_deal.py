# SPDX-License-Identifier: Apache-2.0
"""Terms Pack Studio reads the demo's own records (evidencebook-skills#1063): a seller's Evidence Bundle of a completed
sample deal, which the demo prices in msat and whose delivery it records as the act ``delivered``, gives all four sale
facts, and the demo's deal terms pack decides its three rows from them."""
from __future__ import annotations

import json
import os
import sys
import time
from pathlib import Path

import pytest
import yaml

import cast
import party as pt

ROOT = Path(__file__).resolve().parents[3]
sys.path[:0] = [str(ROOT / "compiler" / "studio"), str(ROOT / "compiler" / "evaluators")]
import deal_store  # noqa: E402
import transaction  # noqa: E402

needs_binaries = pytest.mark.skipif(not (os.environ.get("CAPSULECTL_DEAL") and os.environ.get("CAPSULE_ENGINE")),
                                    reason="CAPSULECTL_DEAL and CAPSULE_ENGINE")


@needs_binaries
@pytest.mark.parametrize("seller", ["alder", "kestrel"])
def test_studio_reads_the_four_sale_facts_of_a_completed_sample_deal(tmp_path, monkeypatch, seller):
    import adjudicator as adj
    import seed

    monkeypatch.setenv("ARD_WITNESS", "off")
    price = cast.SELLERS[seller]["price_msat"]
    named = adj.Adjudicator(tmp_path).create().named()
    s = pt.Party(tmp_path, seller).create("node", neutral=True, witness=False)
    b = pt.Party(tmp_path, "sample-buyer").create("person", neutral=True, witness=False)
    try:
        deal_id = seed.sample_deal(b, s, price, named, int(time.time()) + seed.MAKE_S)
        s.stamp()  # a v1 deal's bundle needs a checkpoint over its records; `deal export` refuses an x-deal-v1 deal
        bundle_file = tmp_path / "bundle.json"
        s.run("report", "--deal", deal_id, "--bundle", str(bundle_file))
    finally:
        s.close()
        b.close()
    sale = deal_store.sale_from_bundle(deal_id, json.loads(bundle_file.read_text()))
    assert sale["offered_price"] == sale["accepted_price"] == price
    assert sale["paid_at"] <= sale["delivered_at"]
    assert set(sale) == {"deal_id", "offered_price", "accepted_price", "paid_at", "delivered_at"}
    pack = yaml.safe_load((ROOT / "packs" / "ard-demo-deal-terms" / "pack-source.yaml").read_text())
    assert transaction.evaluate(pack["rows"], [sale]) == {deal_id: {
        "paid_before_delivered": "met", "delivered_within_days": "met", "price_as_offered": "met"}}
