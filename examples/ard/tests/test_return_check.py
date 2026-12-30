# SPDX-License-Identifier: Apache-2.0
"""A return never approves a pause it did not expect (evidencebook#3066): it stops, and nothing is sealed or sent."""
import os
import subprocess
import sys
from pathlib import Path

import pytest

import _e2ewitness
import buyer
import desktop_server as ds
import party as pt
from test_scenario_b_tools import WORDS, _paid_dock, _website, becket, world  # noqa: F401

ARD = Path(__file__).resolve().parents[1]


pytestmark = pytest.mark.usefixtures("schedule_due")


def test_a_return_under_another_shop_id_is_the_persons_to_answer(becket, monkeypatch):  # noqa: F811
    s, _ = becket
    _paid_dock(s, monkeypatch, "fake", _website)
    # another shop on the same main domain: the check still offers to go on, so only the demo's own rule stops it
    monkeypatch.setattr(buyer, "payee", lambda me, seller: {"domain": "tallbrook.yzhang.io", "profile_id": "sparrow.yzhang.io"})
    out = ds.ard_return_item("Brackwillow Desk Supply", "used", WORDS)
    assert out.startswith("REFUSED:") and "Nothing was returned" in out and "What changed: " in out, out
    assert "Profile changed since first contact (tallbrook.yzhang.io → sparrow.yzhang.io)" in out and "Confirm your order" not in out and ".." not in out, out
    assert "return sent" not in out
    assert not s.maya.notes(ds.buyer_b.RETURNED) and not s.maya.notes(ds.buyer_b.RETURN_SENT)


@pytest.mark.parametrize("rail", ["ucp", "fake"])
def test_a_return_of_another_item_is_the_persons_to_answer(becket, monkeypatch, rail):  # noqa: F811
    s, _ = becket
    _paid_dock(s, monkeypatch, rail, _website)
    deal = s.deals[-1]
    with pytest.raises(pt.Refused, match="Nothing was returned"):
        s.maya.perform_return(deal.deal_id, "return_used", "A different thing", "Brackwillow Desk Supply", "I am returning it.",
                              payee=_website(ds.BUYER, "tallbrook"))


@pytest.mark.parametrize("rail", ["ucp", "fake"])
def test_the_page_after_a_return_names_no_change(becket, world, monkeypatch, rail):  # noqa: F811
    """The return's check carries the deal's own price, rail and refundability (#3175)."""
    s, _ = becket
    _paid_dock(s, monkeypatch, rail, _website)
    assert "return sent to the seller" in ds.ard_return_item("Brackwillow Desk Supply", "used", WORDS)
    s.maya.stamp()  # a report rests on a checkpoint
    out = s.maya.tmp("page.html")
    s.maya.run("report", "--deal", s.deals[-1].deal_id, "--html", out)
    assert "changed since it was agreed" not in Path(out).read_text()
    assert "confirming a commitment" not in Path(out).read_text()  # the return asked for no check, so no pause
    shop = world[2]["tallbrook"].p
    shop.stamp()
    out = shop.tmp("page.html")
    shop.run("report", "--deal", s.deals[-1].deal_id, "--html", out)
    assert "changed since it was agreed" not in Path(out).read_text()


def test_a_return_needs_the_persons_words_naming_the_condition(becket, monkeypatch):  # noqa: F811
    s, _ = becket
    _paid_dock(s, monkeypatch, "fake", _website)
    for words in ("", "Please send it back.", "I have not used it, send it back."):
        out = ds.ard_return_item("Brackwillow Desk Supply", "used", words)
        assert out.startswith("REFUSED:") and "used" in out and "return sent" not in out, out
    assert not s.maya.notes(ds.buyer_b.RETURNED) and not s.maya.notes(ds.buyer_b.RETURN_SENT)


def test_a_held_check_leaves_the_recorded_terms_until_it_is_approved(becket, monkeypatch):  # noqa: F811
    s, _ = becket
    _paid_dock(s, monkeypatch, "fake", _website)
    deal = s.deals[-1]
    before = s.maya.deal_terms(deal.deal_id)["price"]
    held = s.maya.check(deal.deal_id, "commit", "A different thing", before + 700, "Brackwillow Desk Supply",
                        **_website(ds.BUYER, "tallbrook"))
    assert not held.get("proceed") and s.maya.deal_terms(deal.deal_id)["price"] == before


#: Reads, in a process of the run's own rail and scenario, the page of every deal Becket returned on the seeded home.
_RETURNED_PAGES = """
import base64, json, os, sys
from pathlib import Path
import adjudicator as adj, seed
home = Path(os.environ["ARD_HOME"])
sides = seed.parties(home)
adj.Adjudicator(home).named()
for becket, d in [(p, d) for p in sides.values() for d in p.deals()]:
    becket.stamp()  # a report rests on a checkpoint
    out = becket.tmp("page.html")
    becket.run("report", "--deal", d["deal_id"], "--html", out)
    print(Path(out).read_text())
    for v in json.loads(becket.bundle(d["deal_id"]).read_text())["extensions"]["evidencebook/payloads"].values():
        print("PAYLOAD", base64.urlsafe_b64decode(v + "=" * (-len(v) % 4)).decode())
"""


def test_scenario_b_seeds_in_dollars_and_its_returned_deal_names_no_change(tmp_path):
    """The dollar seed returns one of Becket's backfilled purchases; its return must pass, and the page must not say
    the price or the payment changed (#3175)."""
    env = dict(os.environ)
    if env.get("ARD_E2E_WITNESS") != "hosted" and not env.get("ARD_E2E_WITNESS_URL"):
        pytest.skip("needs a witness: ARD_E2E_WITNESS_URL and ARD_E2E_WITNESS_KEY, or ARD_E2E_WITNESS=hosted")
    local = _e2ewitness.choose(env)
    env.update(ARD_HOME=str(tmp_path / "home"), ARD_SCENARIO="b", ARD_RAIL="ucp", ARD_WITNESS="public")
    if local:
        env.update(ARD_WITNESS="local", ARD_WITNESS_URL=local[0], ARD_WITNESS_KEY=local[1])
    made = subprocess.run([sys.executable, str(ARD / "demo.py"), "seed", "--rail", "ucp"], env=env, cwd=ARD,
                          capture_output=True, text=True, timeout=900)
    assert made.returncode == 0 and "Sample history made" in made.stdout, made.stdout + made.stderr
    pages = subprocess.run([sys.executable, "-c", _RETURNED_PAGES], env=env, cwd=ARD, capture_output=True, text=True,
                           timeout=600)
    assert pages.returncode == 0, pages.stderr[-3000:]
    assert "changed since it was agreed" not in pages.stdout
    assert "return_used" in pages.stdout and "return_received_used" in pages.stdout  # a return was made, both sides
