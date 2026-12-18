# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2027, PR 1a: the ``ucp`` rail is the dollar run (US cents, the seller's own UCP catalog price) and every other rail
keeps the frozen Lightning run's msat, unchanged. The currency is read from ``ARD_RAIL`` when the modules load, so each case
runs in its own interpreter."""
from __future__ import annotations

import json
import os
import subprocess
import sys
from pathlib import Path

import pytest

ARD = Path(__file__).resolve().parent.parent
PROBE = ("import json, party, cast, ard; d = {'name': 'kestrel'}; "
         "e = ard.entry('kestrel', cast.SELLERS['kestrel'], d, 'http://x'); "
         "print(json.dumps({'cur': party.CURRENCY, 'price': {n: s['price_msat'] for n, s in cast.SELLERS.items()}, "
         "'listed': e['x-demo-offer']}, sort_keys=True))")


def _run(rail: str | None) -> dict:
    env = {k: v for k, v in os.environ.items() if k != "ARD_RAIL"}
    if rail is not None:
        env["ARD_RAIL"] = rail
    out = subprocess.run([sys.executable, "-c", PROBE], cwd=ARD, env=env, capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, out.stderr
    return json.loads(out.stdout.splitlines()[-1])


@pytest.mark.parametrize("rail", [None, "fake", "lightning", "local"])
def test_every_other_rail_keeps_the_frozen_msat_run(rail):
    got = _run(rail)
    assert got["cur"] == "BTC" and got["price"] == {"alder": 2000, "kestrel": 1000}  # catalog.yaml's msat, as before
    # the listing the buyer reads, exactly as the frozen run publishes it
    assert got["listed"] == {"item": "200 conference badges, delivered by Friday", "price_msat": 1000, "currency": "msat"}


def test_the_ucp_rail_is_dollars_at_the_sellers_own_ucp_catalog_price():
    got = _run("ucp")
    assert got["cur"] == "USD" and got["price"] == {"alder": 24000, "kestrel": 20000}  # ucp/products.yaml, in cents
    assert got["listed"]["price_msat"] == 20000 and got["listed"]["currency"] == "USD"  # not published as msat


def test_the_ucp_rail_pays_nothing_and_the_others_are_unchanged():
    import pay

    assert type(pay.from_env("ucp")) is type(pay.from_env("fake")) is pay.FakeRail
    assert type(pay.from_env("lightning")) is pay.LightningRail
