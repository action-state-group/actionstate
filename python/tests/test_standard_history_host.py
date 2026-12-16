# SPDX-License-Identifier: Apache-2.0
"""The host's side of the store's Standard History seams: a derivation
registered through ``evidencebook.StandardHistorySource`` serves the reply
octets of the shared vectors, the staple check is evidencebook's own
(``evidencebook.check_staple``, ``evidencebook.staple.check_staple``,
``evidence.history``) and keeps the verdict the store's built-in check gave on
the shared staple vectors, and a card is never accepted without a checker."""
from __future__ import annotations

import importlib
import json
from datetime import datetime, timedelta
from pathlib import Path
from typing import Any

import pytest

import evidencebook as eb
from evidencebook import evidence, standard_history as sh

# ``evidencebook.staple`` the attribute is the store's function; the module is this one.
eb_staple = importlib.import_module("evidencebook.staple")

TESTDATA = Path(__file__).resolve().parents[2] / "testdata"
V = json.loads((TESTDATA / "standard-history-respond" / "vectors.json").read_text())
EPISTEMIC = {"producer_claim": eb.PRODUCER_CLAIM, "observed_event": eb.OBSERVED_EVENT}


def _host_inputs(anchor: Any, records: list[eb.Record]) -> tuple[dict, list[dict]]:
    assert getattr(anchor, "anchor", None) or anchor.anchor_digest  # a DeriveInput on the new path, a Checkpoint on the old one
    """One deal per ``deal_terms`` record: its statement, the record id as the
    deal and the commit time as the agreement."""
    deals = [{**r.header.statement, "deal": r.record_id, "agreed_at": r.header.committed_at}
             for r in records if r.header.record_type == "deal_terms"]
    return {"digest": V["policy_digest"], "window": {"months": V["policy_months"]}}, deals


def _book(holder_kind: str, older: bool = False) -> eb.Book:
    at = [datetime.fromisoformat(V["start"].replace("Z", "+00:00"))]

    def now() -> datetime:
        at[0] += timedelta(seconds=1)
        return at[0]

    source = eb.StandardHistorySource(holder_kind, _host_inputs)
    seams = {"standard_history": source} if older else {"card_derivations": source.card_derivations()}
    b = eb.Book(V["book_id"], V["operator"], signer=eb.Ed25519Signer(bytes.fromhex(V["signer_seed"])),
                log_id=V["log_id"], log_key=eb.Ed25519Signer(bytes.fromhex(V["log_seed"])), now=now,
                responder=eb.ResponderPolicy(refusal_policy=eb.REFUSAL_POLICY_SPECIFIC), **seams)
    for e in V["entries"]:
        b.append(eb.Entry(e["record_type"], EPISTEMIC[e["epistemic_type"]],
                          counterparty_ref=e.get("counterparty_ref", ""), statement=e.get("statement")))
    return b


@pytest.mark.parametrize("scenario", [s for s in V["scenarios"] if s["source"]], ids=lambda s: s["name"])
def test_a_registered_card_is_served_as_the_shared_vectors_say(scenario: dict[str, Any]) -> None:
    b = _book(scenario["holder_kind"])
    assert b.checkpoint().anchor_digest == scenario["pin"]
    for case in scenario["cases"]:
        reply, _ = b.respond(eb.Message(case["request"].encode()),
                             eb.RespondOptions(authenticated_requester=case.get("requester", "")))
        assert reply.message.octets.decode() == case["reply"], case["name"]


@pytest.mark.parametrize("holder_kind", ["person", "node"])
def test_the_older_registration_still_answers(holder_kind: str) -> None:
    """The documented ``Book(standard_history=eb.StandardHistorySource(...))`` keeps working: the store
    answers a signed requester an envelope (it derives the card itself until the store drops its copy)."""
    b = _book(holder_kind, older=True)
    b.checkpoint()  # the anchor the vector request pins
    scenario = next(s for s in V["scenarios"] if s["holder_kind"] == holder_kind and s["source"])
    case = next(c for c in scenario["cases"] if c["outcome"] == "artifact")
    reply, _ = b.respond(eb.Message(case["request"].encode()),
                         eb.RespondOptions(authenticated_requester=case.get("requester", "")))
    assert reply.envelope is not None and sh.is_standard(sh.check_card(json.loads(reply.envelope.artifact)))


def test_an_unusable_source_registers_nothing() -> None:
    with pytest.raises(eb.InvalidError):
        eb.StandardHistorySource("robot", _host_inputs).card_derivations()
    with pytest.raises(eb.InvalidError):
        eb.StandardHistorySource("person", None).card_derivations()  # type: ignore[arg-type]


def test_derive_standard_history_refuses_inputs_that_make_no_standard_card() -> None:
    kwargs: dict[str, Any] = dict(anchor="ab" * 32, anchor_time="2026-10-27T12:00:00Z",
                                  first_checkpoint_time="2026-10-01T00:00:00Z",
                                  policy={"digest": "cd" * 32, "window": {"months": 3}}, deals=[])
    card = eb.derive_standard_history("person", **kwargs)
    assert sh.is_standard(sh.check_card(json.loads(card), policy=kwargs["policy"]))
    with pytest.raises(eb.InvalidError):
        eb.derive_standard_history("robot", **kwargs)
    with pytest.raises(eb.InvalidError):
        eb.derive_standard_history("person", **{**kwargs, "policy": {"digest": "cd" * 32, "window": {"months": 0}}})


def _staples(name: str) -> list[dict]:
    return json.loads((TESTDATA / "staple" / name).read_text())


def _staple_of(v: dict) -> eb.Staple:
    return eb.Staple(eb.Message(v["request"].encode()), eb.Reply(eb.Message(v["reply"].encode())))


@pytest.mark.parametrize("vector", _staples("staples.json") + _staples("staple-3.json"), ids=lambda v: v["name"])
def test_the_shared_staple_vectors_keep_their_verdicts(vector: dict) -> None:
    for check in (eb.check_staple, eb_staple.check_staple):
        if vector["pass"]:
            got = check(_staple_of(vector), vector["holder"])
            assert (got.nonce, got.anchor) == (vector["nonce"], vector["anchor"])
        else:
            with pytest.raises(eb.InvalidError):
                check(_staple_of(vector), vector["holder"])


def test_a_malformed_standard_card_is_refused_with_the_failing_rows() -> None:
    refused = 0
    for v in _staples("staples.json") + _staples("staple-3.json"):
        if v["pass"]:
            continue
        try:
            eb.check_staple(_staple_of(v), v["holder"])
        except eb.InvalidError as err:
            if isinstance(err, eb_staple.CardRefusedError):  # the others fail the staple itself
                assert any(row.status == "FAIL" for row in err.properties), v["name"]
                refused += 1
    assert refused >= 3


def _vector(name: str) -> dict:
    return next(v for v in _staples("staples.json") if v["name"] == name)


def test_a_standard_card_is_accepted_and_history_reads_its_properties() -> None:
    v = _vector("standard_history/1")
    assert eb.check_staple(_staple_of(v), v["holder"]).derivation == eb.DERIVATION_STANDARD_HISTORY
    h = evidence.history(_staple_of(v), v["holder"])
    assert h.properties["card_form"] == "PASS" and "FAIL" not in h.properties.values()


def test_no_checker_and_not_checked_never_succeed() -> None:
    v = _vector("standard_history/1")
    with pytest.raises(eb_staple.CardNotCheckedError):
        eb.check_staple(_staple_of(v), v["holder"], None)
    with pytest.raises(eb_staple.CardNotCheckedError):
        eb.check_staple(_staple_of(v), v["holder"], lambda token, card: eb_staple.CardVerdict(eb_staple.CARD_NOT_CHECKED))
    with pytest.raises(eb_staple.CardCheckFailedError):
        eb.check_staple(_staple_of(v), v["holder"], lambda token, card: 1 / 0)


def test_card_checker_answers_by_state() -> None:
    card = json.dumps(json.loads(eb.derive_standard_history(
        "person", anchor="ab" * 32, anchor_time="2026-10-27T12:00:00Z", first_checkpoint_time="2026-10-01T00:00:00Z",
        policy={"digest": "cd" * 32, "window": {"months": 3}}, deals=[])), separators=(",", ":")).encode()
    assert eb_staple.card_checker(sh.DERIVATION, card).state == eb_staple.CARD_ACCEPT
    assert eb_staple.card_checker(sh.DERIVATION_2, card).state == eb_staple.CARD_NOT_CHECKED
    refused = eb_staple.card_checker(sh.DERIVATION, b"not json")
    assert refused.state == eb_staple.CARD_REFUSE and refused.properties
    assert eb_staple.card_checker(sh.DERIVATION_3, card).state == eb_staple.CARD_REFUSE  # a /1 card is no /3 card


def test_staple_is_both_the_store_function_and_this_packages_module() -> None:
    import evidencebook.staple as st
    assert st is eb.staple and callable(eb.staple)
    assert eb.staple.check_staple is eb.check_staple and st.check_staple is eb.check_staple
    assert eb.staple.Staple is eb.Staple
