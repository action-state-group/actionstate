# SPDX-License-Identifier: Apache-2.0
"""The terminal run when no seller can be assessed (evidencebook-skills#975): a plain line, no seller to pick, no deal."""
from types import SimpleNamespace

import pytest
import r1

import demo

pt = demo.pt
REFUSED = [{"id": k, "name": k, "problem": "its listing was refused"} for k in demo.SELLERS]
NO_CARD = [{"id": k, "name": k, "offer": {"price_msat": 1000}, "commitment": {"key_id": f"key-{k}"}} for k in demo.SELLERS]


# no hosted case for an empty search: a hosted discovery lists every seller it found or stops before the assessment (#980)
@pytest.mark.parametrize("entries, hosted", [(REFUSED, False), (REFUSED, True), (NO_CARD, False), (NO_CARD, True), ([], False)],
                         ids=["listings-refused", "listings-refused-hosted", "cards-refused", "cards-refused-hosted", "none-found"])
def test_no_assessable_seller_ends_the_run_with_a_plain_line(tmp_path, monkeypatch, capsys, entries, hosted):
    asked, closed, reads = [], [], []
    entries = [{**e, "hosted": hosted} for e in entries]

    def no_card(*args, **kwargs):
        reads.append("remote" in kwargs)  # a hosted seller's card is read through its endpoint
        raise pt.Refused("the card could not be read")
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv("ARD_SELLERS", "local")  # --hosted writes it: monkeypatch puts the old value back
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setattr(demo.packs, "starting", lambda: None)
    monkeypatch.setattr(pt, "profile_exists", lambda home, name: True)
    monkeypatch.setattr(pt, "Party", lambda home, name: SimpleNamespace(name=name))
    monkeypatch.setattr(demo.finder, "decide", lambda: None)
    monkeypatch.setattr(demo.finder, "no_hosted_sellers", lambda d: None)
    monkeypatch.setattr(demo.finder, "hosted_build_problem", lambda d: None)
    monkeypatch.setattr(demo.finder, "attach", lambda home, maya: None)
    monkeypatch.setattr(demo.stage, "Stage", lambda home: SimpleNamespace())
    monkeypatch.setattr(demo.flow, "SellerAgent", lambda home, name: SimpleNamespace())
    monkeypatch.setattr(demo.flow, "fetch_card", no_card)
    monkeypatch.setattr(demo.adj, "Adjudicator", lambda home: SimpleNamespace())
    monkeypatch.setattr(demo.buyer, "deals_from_notes", lambda maya: [])
    monkeypatch.setattr(demo.buyer, "agreed_deals", lambda maya, deals: [])
    monkeypatch.setattr(demo.Script, "discover", lambda self: setattr(self, "entries", entries))
    monkeypatch.setattr(demo.Script, "buy", lambda self, made, key: pytest.fail("a purchase was started"))
    monkeypatch.setattr(demo.Script, "close", lambda self, wait=True: closed.append(wait))
    monkeypatch.setattr("builtins.input", lambda prompt="": asked.append(prompt))

    assert demo.main(["run", *(["--hosted"] if hosted else [])]) == 2

    out = capsys.readouterr().out
    assert "no seller could be assessed: no deal opens and nothing is paid" in out
    assert out.strip().splitlines()[-1] == r1.text(r1.failure("refused"))
    assert len(asked) == 1 and "assess both" in asked[0]  # the pause before the assessment, none to pick a seller
    assert closed == [True]
    assert reads == [hosted] * sum("commitment" in e for e in entries)
