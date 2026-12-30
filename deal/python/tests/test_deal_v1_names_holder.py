# SPDX-License-Identifier: Apache-2.0
"""The other side's stamped agreement reads as held by both only when it
names the holder (Go ``TestStatusProofNamesTheHolder``). The records are
those of the holder transcript ``status-provider-at-a-stamp``."""
from __future__ import annotations

import copy
import datetime
from types import SimpleNamespace

import pytest

from actionstate_deal.v1 import sent
from actionstate_deal.v1.holder import CanActInput, ReceiveProfile
from actionstate_deal.v1.status_provider import StatusProvider, naming_holder
from agent_action_capsule.canonical import jcs
from capsule_evidence_store.record import CITES, Entry, Link

from test_deal_v1_holder import CASES, case, entry_of, replay


def steps_copy():
    """The members of a report copy, as a holder transcript passes them."""
    for c in CASES:
        for s in c["steps"]:
            if s["op"] == "report" and s["in"]["audience"] == "keep":
                return s["in"]
    raise AssertionError("no keep report in the transcripts")


def seal(p, step, record):
    p.tick()
    book = p.shelf.open(step["log"])
    e = entry_of(record)
    links = (Link(CITES, book.records()[-1].record_id),) if book.size() > 0 else ()
    rec = book.append(Entry(e.record_type, e.epistemic_type, payloads=e.payloads, subject_ref=e.subject_ref,
                            links=links, members=dict(step.get("members") or {})))
    stored = book._stored[rec.record_id]
    return rec.record_id, sent.book_pair(jcs(stored.capsule), stored.envelope, stored.header, jcs(record))


@pytest.mark.parametrize("names_the_holder", [True, False])
def test_status_proof_names_the_holder(tmp_path, names_the_holder):
    steps = case("status-provider-at-a-stamp")["steps"]
    parties = replay(case("status-provider-at-a-stamp"), tmp_path, upto=3)
    buyer, seller = parties["buyer"], parties["seller"]
    theirs, mine = copy.deepcopy(steps[3]["record"]), copy.deepcopy(steps[4]["record"])
    if not names_the_holder:
        theirs["body"]["counterparty_key"] = seller.signer.public_key().hex()
    their_id, their_pair = seal(seller, steps[3], theirs)
    mine["x-deal-v1"]["seen"] = their_id
    my_id, _ = seal(buyer, steps[4], mine)

    pairs = {d: bytes.fromhex(h) for d, h in steps[7]["in"].items()}
    buyer.status = StatusProvider(offer_pair=pairs.get)
    buyer.reopen()
    seller.tick()
    seller.cadence.stamp(seller.now)
    res = buyer.shelf.receive(their_pair, seller.cadence.stamp_proof(their_id, 0, "counterparty"))
    assert not res.refusals

    buyer.tick()
    buyer.cadence.stamp(buyer.now)
    value = buyer.shelf.openings(my_id, "counterparty")[-1].status_opening.to_json()["value"]
    assert value["counterparty_proof_held"] is names_the_holder
    assert value["start"]["counterpart_agreement_held"] is names_the_holder
    copy_ = dict(steps_copy(), as_of=buyer.now.strftime("%Y-%m-%dT%H:%M:%SZ"))
    report = buyer.status.report(steps[4]["log"], copy_)
    assert report["rests_on"].get("counterparty_refused") == (None if names_the_holder else "names_another")
    assert ("counterparty" in report["rests_on"]) is names_the_holder
    # The first act waits on an agreement that names the holder (Go ``CanAct``).
    receive = ReceiveProfile(buyer.shelf)
    assert receive.can_act(CanActInput(mine["x-deal-v1"]["deal_id"], their_id)) is names_the_holder


@pytest.mark.parametrize("apart", [0, 1])
def test_receipts_that_read_as_equal_refuse(tmp_path, apart):
    """The first received agreement decides; of two whose receipt times read as equal, the one that does not
    name the holder does, whatever its log id."""
    steps = case("status-provider-at-a-stamp")["steps"]
    parties = replay(case("status-provider-at-a-stamp"), tmp_path, upto=3)
    seller = parties["seller"]
    sender, holder = seller.signer.public_key().hex(), parties["buyer"].signer.public_key().hex()
    right = copy.deepcopy(steps[3]["record"])
    wrong = copy.deepcopy(right)
    wrong["body"]["counterparty_key"] = sender
    at = datetime.datetime(2026, 11, 1, tzinfo=datetime.timezone.utc)
    held = []
    for log, record, after in (("deal/" + "a" * 32, right, apart), ("deal/" + "b" * 32, wrong, 0)):
        _, pair = seal(seller, dict(steps[3], log=log), record)
        held.append(SimpleNamespace(record=pair, received_at=at + datetime.timedelta(microseconds=after),
                                    received=SimpleNamespace(sender_key=sender, log_id=log, position=1, digest=log, prev="")))
    assert naming_holder(held, sender, holder, [])[1] == "names_another"


@pytest.mark.parametrize("first_wrong, second_wrong, names_second, refused", [
    (True, False, True, True),
    (False, True, True, True),
    (False, False, True, False),
    (False, True, False, False),
])
def test_the_received_and_the_named_agreement_must_both_name_the_holder(tmp_path, first_wrong, second_wrong,
                                                                        names_second, refused):
    """Go ``TestTheReceivedAndTheNamedAgreementMustBothNameTheHolder``."""
    steps = case("status-provider-at-a-stamp")["steps"]
    parties = replay(case("status-provider-at-a-stamp"), tmp_path, upto=3)
    seller = parties["seller"]
    sender, holder = seller.signer.public_key().hex(), parties["buyer"].signer.public_key().hex()
    at = datetime.datetime(2026, 11, 1, tzinfo=datetime.timezone.utc)
    held = []
    for after, (log, wrong) in enumerate((("deal/" + "a" * 32, first_wrong), ("deal/" + "b" * 32, second_wrong))):
        record = copy.deepcopy(steps[3]["record"])
        if wrong:
            record["body"]["counterparty_key"] = sender
        _, pair = seal(seller, dict(steps[3], log=log), record)
        held.append(SimpleNamespace(record=pair, received_at=at + datetime.timedelta(seconds=after),
                                    received=SimpleNamespace(sender_key=sender, log_id=log, position=1, digest=log, prev="")))
    left, why = naming_holder(held, sender, holder, [held[1].received.digest] if names_second else [])
    assert why == ("names_another" if refused else "")
    assert len(left) == (0 if refused else 2)
