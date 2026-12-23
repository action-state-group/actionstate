# SPDX-License-Identifier: Apache-2.0
"""A ruling in Maya's own book is fed to capsule-engine with its adjudicator's key, read from her own agreement, so a
pack that lists adjudicators counts it (actionstate#2526). Her book is a stand-in shaped as capsulectl's reports and
bundle are; the evaluator and the pack compiler are the real ones where ``CAPSULE_ENGINE`` names a binary."""
from __future__ import annotations

import json
import os
import shutil
import types
import uuid
from datetime import datetime, timezone

import pytest

import buyer
import pack as packs
import party as pt

LISTED, OTHER = "cd" * 32, "ef" * 32
RULED = {"id": pt.DELIVERED, "status": "ruled", "value": "not_met",
         "ruling": {"final": True, "against": "seller", "value": "not_met"}}


class Maya:
    """One deal with the seller, its report, and her own copy of it naming ``key`` as the adjudicator."""
    name = "maya"

    def __init__(self, tmp_path, rows, key=LISTED, export_fails=False):
        self.dir, self.rows, self.key, self.fails, self.copies, self.lines = tmp_path, rows, key, export_fails, 0, []

    def notes(self, kind=""):
        return []

    def deals(self):
        return [{"deal_id": "deal-1", "version": "x-deal-v1", "counterparty_key": "k",
                 "last_record_at": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")}]

    def report(self, deal_id):
        return {"report": {"settled": True, "rows": self.rows}}

    def log(self, line):
        self.lines.append(line)

    def bundle(self, deal_id):
        self.copies += 1
        if self.fails:
            raise pt.Refused("capsulectl: the copy could not be written")
        body = {"adjudicator": {"key_id": self.key}}
        path = self.dir / "copy.json"
        path.write_text(json.dumps({"extensions": {"x-deal-v1": {"book": {"agreement": {"payload": {"body": body}}}}}}))
        return path


def verdicts(own):
    evidence = buyer.Evidence("kestrel")
    return buyer.inputs(evidence, 1000, own, datetime.now(timezone.utc), name_rulings=True)["own"]["verdicts"]


def test_a_final_ruling_is_fed_with_the_agreements_adjudicator(tmp_path):
    maya = Maya(tmp_path, [RULED, dict(RULED, id=pt.PAID)])
    own = buyer.own_history(maya, "k")
    assert [(v["adjudicator"], v["final"], v["adverse"]) for v in verdicts(own)] == [(LISTED, True, True)] * 2
    assert maya.copies == 1  # one copy a deal, however many rows are ruled
    assert not (tmp_path / "copy.json").exists()  # and it is not left behind


def test_under_a_pack_that_lists_no_adjudicator_the_engine_is_told_nothing_new(tmp_path):
    own = buyer.own_history(Maya(tmp_path, [RULED]), "k")
    sent = buyer.inputs(buyer.Evidence("kestrel"), 1000, own, datetime.now(timezone.utc))["own"]["verdicts"]
    assert [sorted(v) for v in sent] == [["adverse", "at"]]  # an older engine refuses final and adjudicator
    assert not buyer.lists_adjudicators(listing(tmp_path, []))


def test_an_unruled_deal_makes_no_copy(tmp_path):
    maya = Maya(tmp_path, [{"id": pt.DELIVERED, "status": "met"}])
    assert verdicts(buyer.own_history(maya, "k")) == []
    assert maya.copies == 0


def test_a_failed_read_is_not_tried_again_for_each_row_and_leaves_no_copy(tmp_path):
    failing = Maya(tmp_path, [RULED, dict(RULED, id=pt.PAID)], export_fails=True)
    assert [r["adjudicator"] for r in buyer.own_history(failing, "k").rulings] == ["", ""] and failing.copies == 1

    class Unreadable(Maya):
        def bundle(self, deal_id):
            path = self.dir / "bad.json"
            path.write_text("{}")
            return path

    assert buyer.own_history(Unreadable(tmp_path, [RULED]), "k").rulings[0]["adjudicator"] == ""
    assert not (tmp_path / "bad.json").exists()


def listing(tmp_path, adjudicators):
    path = tmp_path / "pack.json"
    path.write_text(json.dumps({"trust_roots": {"adjudicators": adjudicators} if adjudicators else {}}))
    return types.SimpleNamespace(path=path)


def test_an_unread_key_stops_only_a_pack_that_lists_adjudicators(tmp_path):
    maya = Maya(tmp_path, [RULED], export_fails=True)
    own = buyer.own_history(maya, "k")
    assert own.rulings[0]["adjudicator"] == "" and maya.lines
    with pytest.raises(pt.Refused, match="could not read from your agreement"):
        buyer.check_rulings_named(own, listing(tmp_path, [LISTED]))
    buyer.check_rulings_named(own, listing(tmp_path, []))  # every final ruling counts there
    buyer.check_rulings_named(buyer.own_history(Maya(tmp_path, [RULED]), "k"), listing(tmp_path, [LISTED]))


@pytest.mark.skipif(not os.environ.get("CAPSULE_ENGINE"), reason="CAPSULE_ENGINE names the evaluator")
@pytest.mark.parametrize("key, counted", [(LISTED, True), (OTHER, False)])
def test_the_engine_counts_a_listed_adjudicators_ruling_only(tmp_path, key, counted):
    text = packs.source_path().read_text()
    listed = text.replace("\ntrust_roots:\n", f'\ntrust_roots:\n  adjudicators: ["{LISTED}"]\n')
    assert listed != text
    work = packs.skills_checkout() / "demo-ard" / f"pytest-adjudicator-{uuid.uuid4().hex[:8]}"
    try:
        compiled = packs.compile_source(listed, packs.version_of(listed), work)
        own = buyer.own_history(Maya(tmp_path, [RULED], key=key), "k")
        assert buyer.lists_adjudicators(compiled) == [LISTED]
        out = pt.decide(compiled.path,
                        buyer.inputs(buyer.Evidence("kestrel"), 1000, own, datetime.now(timezone.utc), name_rulings=True))
    finally:
        shutil.rmtree(work, ignore_errors=True)
    row = next(r for r in out["rows"] if r["row"] == "adverse-adjudication")
    assert (row["result"] == "fail") is counted, row
    assert (out["verdict"] == "NO") is counted, out["verdict"]
