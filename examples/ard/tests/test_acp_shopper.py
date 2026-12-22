# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2053: the buyer's checks of an ACP purchase (acp/shopper.py, note sections 4 and 5), over an in-process seller
(_acp_world.World): the session it will buy on, the profile the session names, the terms it shows, the member the completed session
must carry, and the record it reads again, with the profile fetched again from the same URL."""
from __future__ import annotations

import copy
import json

import pytest

from _acp_world import CARD, ORIGIN, TERMS_DOC, World
from acp import evidence, shopper


def _open(w, quantity=1, card=CARD, call=None, ard_get=None, terms_doc=TERMS_DOC):
    return shopper.open_session(call or w.call, ard_get or w.ard_get, ORIGIN, w.offer(), quantity, card, terms_doc)


def _buy(w, quantity=1, card=CARD):
    o = _open(w, quantity, card)
    return o, shopper.complete(w.call, o, w.offer(), quantity)


def test_a_purchase_with_the_card_checks_out_and_the_record_is_attributed():
    w = World()
    o, p = _buy(w, 2)
    assert o.card == CARD and o.profile is not None and p.total_cents == 48000 and p.deal_id.startswith("deal-")
    check = shopper.check_order(w.call, w.ard_get, ORIGIN, o, p)
    assert check.ok and check.unattributed is None and not check.delivered
    w.store.deliver(p.order_id)
    assert shopper.check_order(w.call, w.ard_get, ORIGIN, o, p).delivered


def test_a_purchase_with_no_card_goes_on_and_the_record_holds_no_card_digest():
    w = World()
    o, p = _buy(w, 1, card=None)
    assert o.card is None
    assert "buyer_card_digest" not in json.loads(w.ard_get(f"/records/{p.deal_id}.json"))["record"]
    assert shopper.check_order(w.call, w.ard_get, ORIGIN, o, p).ok


def test_a_card_form_the_profile_does_not_list_is_not_offered():
    w = World()
    calls = []

    def spy(tool, args):
        calls.append(tool)
        return w.call(tool, args)
    o = _open(w, card={**CARD, "form": "standard_history/99"}, call=spy)
    assert o.card is None and "acp_update_checkout_session" not in calls


def test_a_profile_that_cannot_be_read_leaves_the_record_unattributed_and_the_purchase_goes_on():
    w = World()

    def no_profile(path):
        if path == w.store.profile_path:
            raise RuntimeError("down")
        return w.ard_get(path)
    o = _open(w, ard_get=no_profile)
    assert o.profile is None and "could not be fetched" in o.profile_problem and o.card is None  # no profile: no card_forms to read
    p = shopper.complete(w.call, o, w.offer(), 1)
    check = shopper.check_order(w.call, no_profile, ORIGIN, o, p)
    assert not check.problems and check.unattributed and check.ok  # never the merchant's, never a failed purchase


def test_a_profile_on_another_origin_is_not_this_sellers():
    w = World()
    call = lambda tool, args: _elsewhere(w.call(tool, args))  # noqa: E731
    o = _open(w, call=call)
    assert o.profile is None and "not on the seller's origin" in o.profile_problem


def _elsewhere(s):
    if isinstance(s, dict) and "evidence_link" in s:
        s = copy.deepcopy(s)
        s["evidence_link"]["profile"] = s["evidence_link"]["profile"].replace("http://" + ORIGIN, "https://evil.example")
    return s


def test_a_profile_whose_sealed_terms_are_not_the_sessions_is_refused():
    w = World()
    other = {**w.terms, "digest": "e" * 64}
    real = w.store.profile_text

    def swapped():
        doc = json.loads(real())
        doc["config"]["sealed_terms"] = other
        return json.dumps(doc)
    w.store.profile_text = swapped
    with pytest.raises(shopper.Refused, match="sealed terms"):
        _open(w)


def test_a_terms_file_that_is_not_the_one_the_session_names_is_refused_and_a_missing_one_too():
    w = World()
    with pytest.raises(shopper.Refused, match="terms file"):
        _open(w, terms_doc=b'{"seller": "alder", "terms": "net 1"}')
    with pytest.raises(shopper.Refused, match="not read through ARD"):
        _open(w, terms_doc=None)


@pytest.mark.parametrize("change,message", [
    (lambda s: s.update(status="not_ready_for_payment"), "not ready for payment"),
    (lambda s: s.update(totals=[{"type": "total", "amount": 1}]), "totals 1 cents"),
    (lambda s: s["line_items"][0].update(quantity=5), "line is not what was asked"),
    (lambda s: s.pop("capabilities"), "does not declare"),
    (lambda s: s["evidence_link"].pop("terms"), "evidence_link"),
    (lambda s: [s["evidence_link"].pop(k) for k in ("terms", "deal_id")], "no deal id or no terms"),  # profile only, which the schema allows
])
def test_a_session_that_is_not_what_was_asked_for_is_refused(change, message):
    w = World()

    def bent(tool, args):
        s = copy.deepcopy(w.call(tool, args))
        change(s)
        return s
    with pytest.raises(shopper.Refused, match=message):
        _open(w, call=bent)


def test_a_session_that_changes_its_deal_after_the_card_is_offered_is_refused():
    w = World()

    def bent(tool, args):
        s = copy.deepcopy(w.call(tool, args))
        if tool == "acp_update_checkout_session":
            s["evidence_link"]["deal_id"] = "deal-" + "f" * 12
        return s
    with pytest.raises(shopper.Refused, match="changed its profile, deal id or terms"):
        _open(w, call=bent)


def test_an_echo_of_another_card_is_refused():
    w = World()

    def bent(tool, args):
        s = copy.deepcopy(w.call(tool, args))
        if tool == "acp_update_checkout_session":
            s["evidence_link"]["buyer_card"]["digest"] = "d" * 64
        return s
    with pytest.raises(shopper.Refused, match="another buyer card"):
        _open(w, call=bent)


@pytest.mark.parametrize("change", [
    lambda s: s["evidence_link"].update(deal_id="deal-" + "f" * 12),
    lambda s: s["evidence_link"]["terms"].update(digest="e" * 64),
    lambda s: s["order"].update(checkout_session_id="cs_other"),
    lambda s: s["order"].update(evidence_link={"deal_id": "deal-" + "f" * 12}),
    lambda s: s["totals"].append({"type": "tax", "amount": 1}),
])
def test_a_completed_session_that_is_not_the_one_presented_is_an_order_of_unknown_state(change):
    w = World()
    o = _open(w)

    def bent(tool, args):
        s = copy.deepcopy(w.call(tool, args))
        if tool == "acp_complete_checkout_session":
            change(s)
        return s
    with pytest.raises(shopper.OrderUnknown):
        shopper.complete(bent, o, w.offer(), 1)
    assert len(w.notes) == 1  # the order was placed: the buyer is told it may exist, never that it did not


def test_a_lost_answer_to_completing_is_an_order_of_unknown_state():
    w = World()
    o = _open(w)

    def lost(tool, args):
        if tool == "acp_complete_checkout_session":
            raise TimeoutError
        return w.call(tool, args)
    with pytest.raises(shopper.OrderUnknown, match="lost"):
        shopper.complete(lost, o, w.offer(), 1)


def test_a_seller_that_refuses_completion_is_not_an_unknown_order():
    w = World()
    o = _open(w)
    w.call("acp_cancel_checkout_session", {"id": o.session["id"], "idempotency_key": "key-aaaaaaaa"})
    with pytest.raises(shopper.Refused) as exc:
        shopper.complete(w.call, o, w.offer(), 1)
    assert not isinstance(exc.value, shopper.OrderUnknown) and "canceled" in str(exc.value)


def test_a_record_that_differs_from_the_purchase_is_named():
    w = World()
    o, p = _buy(w)
    doc = json.loads(w.ard_get(f"/records/{p.deal_id}.json"))
    doc["record"]["total"] = 1
    forged = lambda path: json.dumps(doc) if path.startswith("/records/") else w.ard_get(path)  # noqa: E731
    check = shopper.check_order(w.call, forged, ORIGIN, o, p)
    assert not check.ok and any("differs from this purchase in total" in x for x in check.problems)
    assert any("does not verify" in x for x in check.problems)  # signed over other content


def test_a_record_signature_that_does_not_verify_under_a_listed_key_is_a_problem_not_unattributed():
    w = World()
    o, p = _buy(w)
    doc = json.loads(w.ard_get(f"/records/{p.deal_id}.json"))
    doc["signature"]["sig"] = doc["signature"]["sig"][::-1]
    bad = lambda path: json.dumps(doc) if path.startswith("/records/") else w.ard_get(path)  # noqa: E731
    check = shopper.check_order(w.call, bad, ORIGIN, o, p)
    assert check.problems and check.unattributed is None


def test_a_key_removed_from_the_profile_after_the_purchase_leaves_the_record_unattributed():
    w = World()
    o, p = _buy(w)
    w.store._keys = [evidence.jwk(evidence.new_key(), "records-2027")]  # rotated and the old key removed: revoked
    check = shopper.check_order(w.call, w.ard_get, ORIGIN, o, p)
    assert not check.problems and check.unattributed and "not one of the profile's record keys" in check.unattributed
    assert shopper.check_order(w.call, w.ard_get, ORIGIN, o, p).ok  # the order still matches; only the attribution is withheld


def test_the_profile_is_read_again_from_the_same_url_when_the_record_is_read():
    w = World()
    o, p = _buy(w)
    fetched = []

    def spy(path):
        fetched.append(path)
        return w.ard_get(path)
    shopper.check_order(w.call, spy, ORIGIN, o, p)
    assert fetched == [f"/records/{p.deal_id}.json", w.store.profile_path]  # the record, then the profile again, not the copy kept


def test_an_order_that_cannot_be_read_is_unchecked_not_mismatched():
    w = World()
    o, p = _buy(w)

    def down(tool, args):
        raise ConnectionError("closed")
    check = shopper.check_order(down, w.ard_get, ORIGIN, o, p)
    assert check.unchecked and not check.problems and not check.ok


def _served(w, mutate):
    """``w.ard_get`` with the evidence profile it serves changed by ``mutate``."""
    def get(path):
        text = w.ard_get(path)
        if path != w.store.profile_path:
            return text
        doc = json.loads(text)
        mutate(doc)
        return json.dumps(doc)
    return get


@pytest.mark.parametrize("mutate", [
    lambda d: d["keys"][0].update(use="enc"),
    lambda d: d["keys"][0].update(alg="RS256"),
    lambda d: d["keys"][0].update(extra="x"),
    lambda d: d["keys"][0].update(x="short"),
    lambda d: d["config"]["card_forms"].append(d["config"]["card_forms"][0]),
    lambda d: d["config"].update(history_card={}),
    lambda d: d["config"].update(evidence_requests=False),
    lambda d: d["config"].update(record_kids=[{}]),
    lambda d: d["config"].update(history_card={"form": "standard_history/6", "uri": "not-a-url"}),
    lambda d: d["config"].update(evidence_requests={"uri": "ftp://example.org"}),
    lambda d: d["config"]["sealed_terms"].update(document_uri="nope"),
    lambda d: d["config"].update(evidence_requests={"uri": "https://["}),
    lambda d: d["config"].update(evidence_requests={"uri": "https://:443/x"}),
    lambda d: d["config"].update(evidence_requests={"uri": "https://example.org:bad/x"}),
    lambda d: d["config"].update(evidence_requests={"uri": "http://example.org/x"}),
    lambda d: d["config"].update(evidence_requests={"uri": "http://localhost:80@example.org/x"}),
    lambda d: d["config"].update(evidence_requests={"uri": "urn:ard:maya:history-card"}),
    lambda d: d["config"].update(evidence_requests={"uri": "https://bad host/x"}),
    lambda d: d["config"].update(evidence_requests={"uri": "https://example.org/%ZZ"}),
    lambda d: d["config"].update(evidence_requests={"uri": "https://example.org/a\x7fb"}),
    lambda d: d["config"].update(evidence_requests={"uri": "https://example.org/a|b"}),
    lambda d: d["config"].update(evidence_requests={"uri": "https://example.org/a\\b"}),
    lambda d: d["config"].update(history_card=None),
    lambda d: d["config"].update(evidence_requests=None),
], ids=["use", "alg", "extra-member", "short-key", "repeated-form", "empty-history-card", "false-requests", "kid-not-a-string",
        "card-uri-not-a-url", "requests-uri-ftp", "terms-uri-not-a-url", "bracket-host", "no-host", "bad-port", "http-off-machine", "userinfo-host", "urn-outside-card", "space-in-host", "bad-escape", "del-char", "bare-pipe", "backslash", "null-card", "null-requests"])
def test_a_profile_the_extensions_schema_rejects_leaves_the_record_unattributed(mutate):
    w = World()
    o, p = _buy(w)
    check = shopper.check_order(w.call, _served(w, mutate), ORIGIN, o, p)
    assert not check.problems and check.unattributed  # never a key to trust, never a failed purchase


def test_an_update_that_answers_another_session_is_refused():
    w = World()
    other = w.create()
    first = True

    def swap(tool, args):
        nonlocal first
        got = w.call(tool, args)
        if tool == "acp_update_checkout_session" and first:
            first = False
            return other
        return got
    with pytest.raises(shopper.Refused, match="another session"):
        _open(w, call=swap)


@pytest.mark.parametrize("change", [lambda s: s.update(currency="eur"), lambda s: s.update(capabilities={})], ids=["currency", "capabilities"])
def test_a_completed_session_whose_currency_or_declaration_changed_is_refused(change):
    w = World()
    o = _open(w)

    def altered(tool, args):
        got = w.call(tool, args)
        if tool == "acp_complete_checkout_session":
            change(got)
        return got
    with pytest.raises(shopper.Refused):
        shopper.complete(altered, o, w.offer(), 1)
