# SPDX-License-Identifier: Apache-2.0
"""The terminal run when the payment is refused (evidencebook-skills#1050): the sentence, no traceback, no ruling wait."""
from types import SimpleNamespace

import pytest

import demo
import r1

pt = demo.pt
RULES = "refused by your rules, not put to you: over your limit; nothing was sent to the seller and nothing was paid"
OLD_SOFTWARE = ("Your copy of the deal software is too old for this demo, or did not answer. Run the set-up again, then ask "
                "again. Nothing was sent and nothing was paid.")
AFTER_PAYMENT = "Aldermoss Badge Works did not take the paid: no such file"
NO_AGREEMENT = "No agreement from Aldermoss Badge Works arrived in 180 s: the offer is withdrawn, nothing was paid"


@pytest.mark.parametrize("sentence, refused_deal", [(RULES, 1), (OLD_SOFTWARE, 1), (AFTER_PAYMENT, 1), (RULES, 2),
                                                     (NO_AGREEMENT, 1)],
                         ids=["rules", "old-software", "after-payment", "deal-2-ruling-pending", "no-agreement"])
def test_a_refused_payment_ends_the_run_without_a_ruling_wait(tmp_path, monkeypatch, capsys, sentence, refused_deal):
    calls, stopped = [], []
    made = {k: SimpleNamespace(verdict="GO", price_msat=1000) for k in demo.SELLERS}
    deal = SimpleNamespace(seller=next(iter(demo.SELLERS)))

    def open_and_pay(*args, **kwargs):
        calls.append(1)
        if len(calls) == refused_deal:
            raise (demo.buyer.NoAgreement if sentence is NO_AGREEMENT else pt.Refused)(sentence)
        return deal, SimpleNamespace(invoice_msat=1000, status="succeeded", fee_msat=0)

    def waited(timeout=None):
        pytest.fail("the run waited for a ruling stamp")

    def dispute(self, d):  # deal 1's ruling is still waiting for its stamp when deal 2 is refused
        demo.adj.LATER.append(SimpleNamespace(is_alive=lambda: True, join=waited))

    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setattr(demo.adj, "LATER", [])
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setattr(demo.packs, "starting", lambda: None)
    monkeypatch.setattr(pt, "profile_exists", lambda home, name: True)
    monkeypatch.setattr(pt, "Party", lambda home, name: SimpleNamespace(name=name))
    monkeypatch.setattr(demo.finder, "attach", lambda home, maya: None)
    monkeypatch.setattr(demo.stage, "Stage", lambda home: SimpleNamespace(close=lambda: stopped.append("stage")))
    monkeypatch.setattr(demo.flow, "SellerAgent",
                        lambda home, name: SimpleNamespace(stop=lambda take_rulings: stopped.append(take_rulings)))
    monkeypatch.setattr(demo.adj, "Adjudicator", lambda home: SimpleNamespace(named=lambda: {}))
    monkeypatch.setattr(demo.buyer, "seal_pick", lambda *a: None)
    monkeypatch.setattr(demo.buyer, "hosted_problem", lambda *a: None)
    monkeypatch.setattr(demo.buyer, "open_and_pay", open_and_pay)
    monkeypatch.setattr(demo.buyer, "await_delivery", lambda *a: {})
    monkeypatch.setattr(demo.buyer, "shipped", lambda observed: "150 of 200 badges")
    monkeypatch.setattr(demo.buyer, "deals_from_notes", lambda maya: pytest.fail("rulings were taken on close"))
    monkeypatch.setattr(demo.Script, "discover", lambda self: setattr(self, "keys", {k: k for k in demo.SELLERS}))
    monkeypatch.setattr(demo.Script, "assess", lambda self, heading: made)
    monkeypatch.setattr(demo.Script, "dispute", dispute)

    assert demo.main(["run", "--auto"]) == 2

    out = capsys.readouterr().out
    # #1064: no agreement came back, which is not the seller refusing: the sentence alone, no status word
    last = sentence if sentence is NO_AGREEMENT else f"REFUSED: {sentence}"
    assert out.rstrip().endswith(f"{last}\n{r1.text(r1.failure('refused'))}")  # the R1 object after it (#2591)
    assert ("REFUSED: " + sentence in out) == (sentence is not NO_AGREEMENT)
    if sentence is AFTER_PAYMENT:  # the money moved: no line says otherwise
        assert "nothing was paid" not in out.lower()
    assert len(calls) == refused_deal
    assert stopped == [False] * len(demo.SELLERS) + ["stage"]
