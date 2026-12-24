# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2011 part 4: get_order with the record the order links. The buyer reads the order, then the record at the path the
order names, and reports a record that is not this purchase's (swapped, altered, unsigned, another deal's) as not matching."""
from __future__ import annotations

import dataclasses
import json
import os
import re
import subprocess
import uuid
from urllib.parse import urlsplit

import pytest
from agent_action_capsule.canonical import json_digest

from ucp import ap2, capsules, catalog, checkout, profile, shopper, ucp_validate

META = {"ucp-agent": {"profile": "https://buyer.example/profile.json"}}
CARD = {"form": "standard_history/6", "digest_alg": "SHA-256", "digest": "b" * 64, "expected_pin": "a" * 64,
        "uri": "https://buyer.example/evidence"}
from test_ucp_checkout import COMMITMENT, TERMS, _profile
ME, OTHER = "1" * 64, "2" * 64
KEY, KID = ap2.new_key(), "alder-ap2"
PLAT = shopper.Platform(ap2.new_key(), "buyer-platform")


def _world(caller=ME, signing=True, card=CARD):
    st = checkout.Store(catalog.catalogs()["alder"], COMMITMENT, signing=(KEY, KID) if signing else None, require_mandate=signing)
    call = lambda tool, args: getattr(st, tool)(args, caller)  # noqa: E731

    def ard_get(path):
        if path == "/commitments/alder.json":
            return COMMITMENT.decode()
        if path == profile.WELL_KNOWN:
            return _profile(st)
        m = re.fullmatch(r"/records/(terms-standing|deal-[0-9a-f]{12}(?:-evt_[0-9a-f]{12})?)\.json", path)
        text = st.record_text(m.group(1), caller) if m else None
        if text is None:
            raise RuntimeError("no such page")
        return text
    v = st.catalog.variant("badges-200")
    offer = shopper.Offer("alder", "badges-200", "badges-200-default", v["title"], v["price_cents"], "USD")
    keys = [st.records.jwk(), *([st.merchant_jwk] if signing else [])]
    p = shopper.buy(call, offer, 2, card, 48000, TERMS["digest"], PLAT, keys, approved=True, read=ard_get) if signing else \
        shopper.buy(call, offer, 2, card, 48000, TERMS["digest"], merchant_keys=keys, read=ard_get)
    return st, call, ard_get, offer, p, keys


def test_the_order_and_its_record_match_the_purchase():
    st, call, ard_get, offer, p, keys = _world()
    got = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert got.ok, got.problems


def test_the_order_carries_the_deal_and_the_digest_of_the_record():
    st, call, ard_get, offer, p, keys = _world()
    o = call("get_order", {"meta": META, "id": p.order_id})
    link = o[checkout.CAP_EVIDENCE]
    assert link["deal_id"] == p.deal_id and link["deal"]["uri"] == f"https://demo-seller.invalid/records/{p.deal_id}.json"
    assert "records" not in link  # nothing delivered yet
    assert o["id"] == p.order_id and o["checkout_id"] == p.checkout_id and o["totals"][-1]["amount"] == 48000


def test_an_unknown_order_and_another_keys_order_are_not_found():
    st, call, *_ = _world()
    assert call("get_order", {"meta": META, "id": "ord_none"})["messages"][0]["code"] == "not_found"
    st2, call2, ard2, offer, p, keys = _world()
    assert st2.get_order({"meta": META, "id": p.order_id}, OTHER)["messages"][0]["code"] == "not_found"
    assert st2.record_text(p.deal_id, OTHER) is None


def _record_of(st, name):
    return json.loads(st.record_text(name, ME))


def _serve(st, name, value):
    st._served[name] = (st._served[name][0], json.dumps(value))


def _problems(st, call, ard_get, offer, p, keys):
    got = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert not got.ok and not got.unchecked
    return " ".join(got.problems)


def test_an_altered_record_is_reported_as_not_matching():
    world = _world()
    st, p = world[0], world[4]
    _serve(st, p.deal_id, {**_record_of(st, p.deal_id), "operator": "someone"})
    assert "not the one the reference names" in _problems(*world)


def test_a_record_of_another_purchase_swapped_in_is_reported():
    world = _world()
    st, p = world[0], world[4]
    other_st, _, _, _, op, _ = _world()
    st._served[p.deal_id] = (p.deal_id, other_st._served[op.deal_id][1])  # a genuine record of another deal
    assert "not the one the reference names" in _problems(*world)


@pytest.mark.parametrize("edit", [lambda r: {k: v for k, v in r.items() if k != "signature"},
                                  lambda r: {**r, "key_id": "0" * 64}])
def test_an_unsigned_record_is_not_signed_by_the_published_key(edit):
    world = _world()
    st, p = world[0], world[4]
    _serve(st, p.deal_id, edit(_record_of(st, p.deal_id)))
    assert "record key" in _problems(*world)


def test_a_record_signed_by_a_key_the_profile_does_not_list_is_reported():
    st, call, ard_get, offer, p, keys = _world()
    assert "record key" in _problems(st, call, ard_get, offer, dataclasses.replace(p, record_keys=frozenset()), keys)


def test_an_order_that_differs_from_the_purchase_is_reported():
    st, call, ard_get, offer, p, keys = _world()
    st._orders[p.order_id]  # exists
    st._checkouts[p.checkout_id]["totals"] = [{"type": "subtotal", "amount": 1}, {"type": "total", "amount": 1}]
    got = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert not got.ok and any("total" in x for x in got.problems)


def test_the_seller_not_having_the_order_is_reported():
    st, call, ard_get, offer, p, keys = _world()
    got = shopper.check_order(lambda t, a: call(t, {**a, "id": "ord_none"}), ard_get, p, offer, 2, CARD, keys)
    assert not got.ok and got.problems == ("the seller has no such order",)


def test_a_malformed_answer_is_a_finding_not_a_crash():
    st, call, ard_get, offer, p, keys = _world()
    for bad in ({"ucp": {"status": "success"}}, {"ucp": {"status": "success"}, "id": p.order_id, "line_items": None}):
        got = shopper.check_order(lambda t, a, b=bad: b, ard_get, p, offer, 2, CARD, keys)
        assert not got.ok


needs_validator = pytest.mark.skipif(ucp_validate.available() is not None, reason=str(ucp_validate.available()))


@needs_validator
def test_the_order_is_valid_under_the_release_schema():
    st, call, ard_get, offer, p, keys = _world()
    o = call("get_order", {"meta": META, "id": p.order_id})
    ok, said = ucp_validate.validate_response(o, op="read", schema=f"{ucp_validate.REMOTE}/schemas/shopping/order.json")
    assert ok, said


# -- the order's shape, the record's whole content, and what a reader that cannot read is told ----------------------------------------


def _tamper_order(world, edit):
    st, call, ard_get, offer, p, keys = world
    return shopper.check_order(lambda t, a: edit(call(t, a)), ard_get, p, offer, 2, CARD, keys)


@pytest.mark.parametrize("name,edit", [
    ("no permalink", lambda o: {k: v for k, v in o.items() if k != "permalink_url"}),
    ("no fulfillment", lambda o: {k: v for k, v in o.items() if k != "fulfillment"}),
    ("no totals", lambda o: {k: v for k, v in o.items() if k != "totals"}),
    ("float quantity", lambda o: {**o, "line_items": [{**o["line_items"][0], "quantity": {"original": 2.0}}]}),
    ("unit price 1", lambda o: {**o, "line_items": [{**o["line_items"][0], "item": {**o["line_items"][0]["item"], "price": 1}}]}),
    ("line id removed", lambda o: {**o, "line_items": [{k: v for k, v in o["line_items"][0].items() if k != "id"}]}),
    ("line status removed", lambda o: {**o, "line_items": [{k: v for k, v in o["line_items"][0].items() if k != "status"}]}),
    ("line removed status", lambda o: {**o, "line_items": [{**o["line_items"][0], "status": "removed"}]}),
    ("quantity total removed", lambda o: {**o, "line_items": [{**o["line_items"][0], "quantity": {
        k: v for k, v in o["line_items"][0]["quantity"].items() if k != "total"}}]}),
    ("quantity fulfilled removed", lambda o: {**o, "line_items": [{**o["line_items"][0], "quantity": {
        k: v for k, v in o["line_items"][0]["quantity"].items() if k != "fulfilled"}}]}),
    ("fulfilled is false", lambda o: {**o, "line_items": [{**o["line_items"][0], "quantity": {**o["line_items"][0]["quantity"], "fulfilled": False}}]}),
    ("total zero", lambda o: {**o, "line_items": [{**o["line_items"][0], "quantity": {**o["line_items"][0]["quantity"], "total": 0}}]}),
    ("line totals cleared", lambda o: {**o, "line_items": [{k: v for k, v in o["line_items"][0].items() if k != "totals"}]}),
    ("digest_alg other", lambda o: {**o, checkout.CAP_EVIDENCE: {**o[checkout.CAP_EVIDENCE], "deal": {
        **o[checkout.CAP_EVIDENCE]["deal"], "digest_alg": "other"}}}),
    ("extra reference member", lambda o: {**o, checkout.CAP_EVIDENCE: {**o[checkout.CAP_EVIDENCE], "deal": {
        **o[checkout.CAP_EVIDENCE]["deal"], "x": 1}}}),
    ("another record path", lambda o: {**o, checkout.CAP_EVIDENCE: {**o[checkout.CAP_EVIDENCE], "deal": {
        **o[checkout.CAP_EVIDENCE]["deal"], "uri": "/records/deal-aaaaaaaaaaaa.json"}}}),
])
def test_an_order_that_is_not_the_purchase_or_not_an_order_is_reported(name, edit):
    got = _tamper_order(_world(), edit)
    assert not got.ok, name


def _reseal(st, p, effect=None, references=None):
    """The seller seals another deal capsule with the same key and links the order to it."""
    old = _record_of(st, p.deal_id)
    new = st.records._seal(p.deal_id, {"type": "commerce.deal", "external_ref": p.deal_id,
                                       "response_digest": old["effect"]["response_digest"], **(effect or {})},
                           old["references"] if references is None else references)
    _serve(st, p.deal_id, new)
    st._deals[p.order_id] = (p.deal_id, new)


@pytest.mark.parametrize("change,word", [
    ({"effect": {"external_ref": "deal-aaaaaaaaaaaa"}}, "differs in effect"),
    ({"effect": {"response_digest": "e" * 64}}, "differs in effect"),
    ({"effect": {"type": "ucp.deal"}}, "differs in effect"),
    ({"references": []}, "differs in references"),
])
def test_a_record_the_seller_re_signed_with_other_content_is_reported(change, word):
    world = _world()
    _reseal(world[0], world[4], **change)
    assert word in _problems(*world)


def test_a_page_that_cannot_be_fetched_is_no_answer_and_one_that_is_no_record_is_a_finding():
    st, call, ard_get, offer, p, keys = _world()

    def down(path):
        raise RuntimeError("no such page")
    assert shopper.check_order(call, down, p, offer, 2, CARD, keys).unchecked  # no page: nothing is known about the record
    bad = shopper.check_order(call, lambda path: "not json", p, offer, 2, CARD, keys)
    assert not bad.ok and not bad.unchecked  # a page that is no record is the seller's wrong answer
    assert shopper.check_order(lambda t, a: (_ for _ in ()).throw(ConnectionError("down")), ard_get, p, offer, 2, CARD, keys).unchecked


def test_an_answer_does_not_share_the_stored_order():
    st, call, ard_get, offer, p, keys = _world()
    o = call("get_order", {"meta": META, "id": p.order_id})
    o["line_items"][0]["item"]["price"] = 1
    o["line_items"][0]["totals"][0]["amount"] = 1
    assert call("get_order", {"meta": META, "id": p.order_id})["line_items"][0]["item"]["price"] == 24000
    assert st._checkouts[p.checkout_id]["line_items"][0]["item"]["price"] == 24000


# -- over the signed endpoint: the buyer's key reads the order and the record, another key neither -------------------------------------


def test_the_order_and_record_are_read_over_the_signed_endpoint_by_the_buyers_key_only(tmp_path):
    import hashlib

    from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

    import link
    import seller_mcp
    from ucp import client, profile

    commitment = b'{"key_id": "k"}'  # the signed commitment as the seller serves it
    e = seller_mcp.SellerEndpoint(tmp_path, "alder", origin_get=lambda p: commitment if p == "/commitments/alder.json" else None,
                                  terms_origin="https://alder.example").start()
    try:
        buyer, other = Ed25519PrivateKey.from_private_bytes(bytes([5]) * 32), Ed25519PrivateKey.from_private_bytes(bytes([6]) * 32)
        call, ard_get = client.signed_caller(e.url, buyer), client.signed_ard(e.url, buyer)
        prof = json.loads(ard_get(profile.WELL_KNOWN))
        offer = shopper.search("alder", call, "badges")[0]
        digest = hashlib.sha256(commitment).hexdigest()
        p = shopper.buy(call, offer, 1, CARD, 24000, digest, PLAT, prof["keys"], approved=True, read=ard_get)
        assert shopper.check_order(call, ard_get, p, offer, 1, CARD, prof["keys"]).ok
        o_call, o_ard = client.signed_caller(e.url, other), client.signed_ard(e.url, other)
        assert o_call("get_order", {"meta": META, "id": p.order_id})["messages"][0]["code"] == "not_found"
        with pytest.raises(Exception, match="no such page"):
            o_ard(f"/records/{p.deal_id}.json")
        assert not shopper.check_order(o_call, o_ard, p, offer, 1, CARD, prof["keys"]).ok
    finally:
        e.close()


# -- delivery: the seller delivers (simulated) and the order shows it ------------------------------------------------------------


def test_before_the_seller_delivers_the_order_says_so_and_after_it_shows_one_delivered_event():
    st, call, ard_get, offer, p, keys = _world()
    before = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert before.ok and not before.delivered
    assert st.deliver(p.order_id) and not st.deliver(p.order_id)  # once
    after = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert after.ok and after.delivered, after.problems
    order = call("get_order", {"meta": {"ucp-agent": {"profile": "https://x.example/p"}}, "id": p.order_id})
    ev = order["fulfillment"]["events"][0]
    assert ev["type"] == "delivered" and order["line_items"][0]["status"] == "fulfilled"
    assert order["line_items"][0]["quantity"]["fulfilled"] == 2 and ev["line_items"] == [{"id": order["line_items"][0]["id"], "quantity": 2}]


def test_an_unknown_order_is_not_delivered():
    st, call, ard_get, offer, p, keys = _world()
    assert st.deliver("ord_000000000000") is False


@pytest.mark.parametrize("name,edit", [
    ("another type", lambda e: {**e, "type": "shipped"}),
    ("another quantity", lambda e: {**e, "line_items": [{**e["line_items"][0], "quantity": 1}]}),
    ("another line", lambda e: {**e, "line_items": [{**e["line_items"][0], "id": "li_other"}]}),
    ("a float quantity", lambda e: {**e, "line_items": [{**e["line_items"][0], "quantity": 2.0}]}),
    ("a bad time", lambda e: {**e, "occurred_at": "yesterday"}),
    ("an extra member", lambda e: {**e, "extra": 1}),
])
def test_a_delivery_that_is_not_the_purchases_is_reported(name, edit):
    st, call, ard_get, offer, p, keys = _world()
    st.deliver(p.order_id)

    def edited(tool, args):
        out = call(tool, args)
        if tool == "get_order":
            out = {**out, "fulfillment": {"events": [edit(out["fulfillment"]["events"][0])]}}
        return out
    got = shopper.check_order(edited, ard_get, p, offer, 2, CARD, keys)
    assert not got.ok and not got.delivered and any("delivery" in x for x in got.problems), (name, got.problems)


def test_a_delivered_line_with_no_event_or_an_event_on_an_undelivered_line_is_reported():
    st, call, ard_get, offer, p, keys = _world()

    def no_event(tool, args):
        out = call(tool, args)
        if tool == "get_order":
            out = {**out, "line_items": [{**out["line_items"][0], "status": "fulfilled",
                                          "quantity": {**out["line_items"][0]["quantity"], "fulfilled": 2}}]}
        return out
    assert not shopper.check_order(no_event, ard_get, p, offer, 2, CARD, keys).ok
    st.deliver(p.order_id)

    def undelivered_line(tool, args):
        out = call(tool, args)
        if tool == "get_order":
            out = {**out, "line_items": [{**out["line_items"][0], "status": "processing",
                                          "quantity": {**out["line_items"][0]["quantity"], "fulfilled": 0}}]}
        return out
    assert not shopper.check_order(undelivered_line, ard_get, p, offer, 2, CARD, keys).ok


def test_a_delivery_noted_in_the_file_by_another_process_shows_on_the_order(tmp_path):
    path = checkout.deliveries_path(tmp_path, "alder")
    st = checkout.Store(catalog.catalogs()["alder"], COMMITMENT, signing=(KEY, KID), require_mandate=True, deliveries=path)
    call = lambda tool, args: getattr(st, tool)(args, ME)  # noqa: E731
    v = st.catalog.variant("badges-200")
    offer = shopper.Offer("alder", "badges-200", "badges-200-default", v["title"], v["price_cents"], "USD")
    def read(path):
        if path == profile.WELL_KNOWN:
            return _profile(st)
        name = path[len("/records/"):-len(".json")]
        return COMMITMENT.decode() if path.startswith("/commitments/") else st.record_text(name, ME)
    keys = [st.merchant_jwk, st.records.jwk()]
    p = shopper.buy(call, offer, 1, CARD, 24000, TERMS["digest"], PLAT, keys, approved=True, read=read)
    assert call("get_order", {"meta": META, "id": p.order_id})["fulfillment"] == {}
    checkout.note_delivery(path, p.order_id, "2026-12-18T12:00:00Z")  # the seller's window, another process
    checkout.note_delivery(path, p.order_id, "2027-01-01T00:00:00Z")  # a second notice changes nothing
    ev = call("get_order", {"meta": META, "id": p.order_id})["fulfillment"]["events"][0]
    assert ev["occurred_at"] == "2026-12-18T12:00:00Z" and st.deliver(p.order_id) is False


def test_a_seller_error_that_is_not_not_found_is_no_answer_and_accuses_nobody():
    st, call, ard_get, offer, p, keys = _world()

    def down(tool, args):
        out = call(tool, args)
        return {"ucp": {"version": out["ucp"]["version"], "status": "error"}, "messages": [{"type": "error", "code": "unavailable"}]} \
            if tool == "get_order" else out
    got = shopper.check_order(down, ard_get, p, offer, 2, CARD, keys)
    assert got.unchecked and not got.ok
    gone = shopper.check_order(lambda t, a: call(t, {**a, "id": "ord_none"}), ard_get, p, offer, 2, CARD, keys)
    assert not gone.unchecked and "no such order" in gone.problems[0]  # not_found is the seller's own word: a finding


def test_a_mismatch_already_found_is_not_taken_back_by_a_later_failure_to_read():
    st, call, ard_get, offer, p, keys = _world()

    def altered(tool, args):
        out = call(tool, args)
        return {**out, "checkout_id": "chk_other"} if tool == "get_order" else out

    def no_page(path):
        raise RuntimeError("the page is down")
    got = shopper.check_order(altered, no_page, p, offer, 2, CARD, keys)
    assert not got.ok and not got.unchecked and any("not the one placed" in x for x in got.problems)


def test_a_delivery_for_another_line_than_the_one_completed_is_reported_even_when_order_and_event_agree():
    st, call, ard_get, offer, p, keys = _world()
    st.deliver(p.order_id)

    def relabelled(tool, args):
        out = call(tool, args)
        if tool == "get_order":
            line = {**out["line_items"][0], "id": "li_other"}
            ev = {**out["fulfillment"]["events"][0], "line_items": [{"id": "li_other", "quantity": 2}]}
            out = {**out, "line_items": [line], "fulfillment": {"events": [ev]}}
        return out
    got = shopper.check_order(relabelled, ard_get, p, offer, 2, CARD, keys)
    assert not got.ok and any("line is not the one" in x for x in got.problems)


@pytest.mark.parametrize("edit", [lambda e: {**e, "occurred_at": "2026-02-30T10:00:00Z"}, lambda e: {**e, "tracking_number": 5},
                                  lambda e: {**e, "carrier": ""}, lambda e: {**e, "description": None}])
def test_a_malformed_delivery_event_is_reported(edit):
    st, call, ard_get, offer, p, keys = _world()
    st.deliver(p.order_id)

    def edited(tool, args):
        out = call(tool, args)
        return {**out, "fulfillment": {"events": [edit(out["fulfillment"]["events"][0])]}} if tool == "get_order" else out
    assert not shopper.check_order(edited, ard_get, p, offer, 2, CARD, keys).ok


def test_a_completed_checkout_with_no_line_id_binds_nothing_and_is_reported():
    import dataclasses
    st, call, ard_get, offer, p, keys = _world()
    got = shopper.check_order(call, ard_get, dataclasses.replace(p, line_id=""), offer, 2, CARD, keys)
    assert not got.ok and any("line is not the one" in x for x in got.problems)


def test_a_timezone_offset_that_is_not_a_real_one_is_not_a_delivery_time():
    assert shopper._real_time("2026-12-18T10:00:00+05:30") and shopper._real_time("2026-12-18T10:00:00Z")
    assert not shopper._real_time("2026-12-18T10:00:00+00:60") and not shopper._real_time("2026-12-18T10:00:00+24:00")


def test_one_delivered_purchase_writes_the_three_capsules_under_protocol_neutral_names():
    """actionstate#2175, #2011 (e): one purchase writes `commerce.terms`, `commerce.deal` and, once delivered,
    `commerce.order_entry`; no record type names a commerce protocol, and the order links each."""
    st, call, ard_get, offer, p, keys = _world()
    terms = json.loads(ard_get("/records/terms-standing.json"))
    st.deliver(p.order_id)
    order = call("get_order", {"meta": META, "id": p.order_id})
    link = order[checkout.CAP_EVIDENCE]
    deal = json.loads(ard_get(f"/records/{p.deal_id}.json"))
    (record,) = link["records"]
    entry = json.loads(ard_get(record["record"]["uri"][len("https://demo-seller.invalid"):]))
    assert [c["effect"]["type"] for c in (terms, deal, entry)] == ["commerce.terms", "commerce.deal", "commerce.order_entry"]
    assert record["target"] == {"kind": "fulfillment_event", "id": order["fulfillment"]["events"][0]["id"]}
    assert call("get_order", {"meta": META, "id": p.order_id})[checkout.CAP_EVIDENCE] == link  # sealed once
    got = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert got.ok and got.delivered, got.problems


@pytest.mark.parametrize("change", [{"effect": {"type": "commerce.order_entry", "status": "confirmed", "response_digest": "e" * 64}},
                                    {"references": []}])
def test_a_delivery_record_that_is_not_this_delivery_is_reported(change):
    st, call, ard_get, offer, p, keys = _world()
    st.deliver(p.order_id)
    link = call("get_order", {"meta": META, "id": p.order_id})[checkout.CAP_EVIDENCE]
    name = link["records"][0]["record"]["uri"].rsplit("/", 1)[1][:-5]
    old = json.loads(st.record_text(name, ME))
    new = st.records._seal(old["action_id"], {**old["effect"], **change.get("effect", {})},
                           change.get("references", old["references"]))
    _serve(st, name, new)
    st._entries[p.order_id]["record"]["digest"] = new["capsule_id"]
    got = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert not got.ok and any("delivery" in x for x in got.problems), got.problems


@pytest.mark.parametrize("card", [CARD, None], ids=["with a card pointer", "without one"])
@pytest.mark.skipif(not os.environ.get("UCP_LINK_READER"), reason="UCP_LINK_READER names the built test/interop/ucp-link")
def test_the_pinned_capsule_evidence_reader_reads_the_three_capsules_and_matches_them_to_the_purchase(card):
    """actionstate#2175: the reader every other party runs, over what one purchase writes."""
    st, call, ard_get, offer, p, keys = _world(card=card)
    st.deliver(p.order_id)
    order = call("get_order", {"meta": META, "id": p.order_id})
    done = call("get_checkout", {"meta": META, "id": p.checkout_id})
    link = order[checkout.CAP_EVIDENCE]
    origin = "https://demo-seller.invalid"
    uris = [done[checkout.CAP_EVIDENCE]["terms"]["uri"], link["deal"]["uri"], link["records"][0]["record"]["uri"]]
    prof = profile.business_profile(f"{origin}/mcp", checkout.capabilities(with_ap2=True, config=st.profile_config()))
    purchase = {"origin": origin, "profile": {**prof, "keys": keys}, "checkout": done, "order": order,
                "capsules": {u: json.loads(ard_get(u[len(origin):])) for u in uris},
                "terms": {done[checkout.CAP_EVIDENCE]["terms"]["document_uri"]: json.loads(COMMITMENT)},
                "mandate": st._placed_with[p.checkout_id]}
    ran = subprocess.run([os.environ["UCP_LINK_READER"]], input=json.dumps(purchase), capture_output=True, text=True, timeout=60)
    assert ran.returncode == 0, ran.stdout + ran.stderr


def test_a_completed_checkout_read_again_is_the_answer_the_deal_capsule_commits_to():
    st, call, ard_get, offer, p, keys = _world()
    again = call("get_checkout", {"meta": META, "id": p.checkout_id})
    assert json_digest(again) == p.completed_digest == json.loads(ard_get(f"/records/{p.deal_id}.json"))["effect"]["response_digest"]


@pytest.mark.parametrize("what,config", [
    ("a key the profile does not name for records", {"record_kids": ["another"]}),
    ("terms the profile does not name", {"sealed_terms": {"digest": "0" * 64, "uri": "https://demo-seller.invalid/records/terms-standing.json"}}),
])
def test_buy_refuses_records_the_profile_does_not_stand_behind(what, config):
    st, call, ard_get, offer, p, keys = _world(signing=False)

    def read(path):
        got = ard_get(path)
        if path == profile.WELL_KNOWN:
            doc = json.loads(got)
            doc["ucp"]["capabilities"][checkout.CAP_EVIDENCE][0]["config"].update(config)
            return json.dumps(doc)
        return got
    with pytest.raises(shopper.CheckoutRefused, match="terms"):
        shopper.buy(call, offer, 2, CARD, 48000, TERMS["digest"], merchant_keys=keys, read=read)


@pytest.mark.parametrize("extra", [{"request_digest": "a" * 64}, {"external_ref": "deal-ffffffffffff"}])
def test_buy_refuses_a_standing_terms_capsule_of_another_shape(extra):
    st, call, ard_get, offer, p, keys = _world(signing=False)
    st._terms_link()
    octets, old = st._terms_sealed
    new = st.records._seal(old["action_id"], {**old["effect"], **extra})
    st._terms_sealed = (octets, new)
    st._terms_capsules[new["capsule_id"]] = new
    with pytest.raises(shopper.CheckoutRefused):
        shopper.buy(call, offer, 2, CARD, 48000, TERMS["digest"], merchant_keys=keys, read=ard_get)


def test_a_completed_answer_that_cannot_be_digested_is_an_unknown_order_never_no_order():
    st, call, ard_get, offer, p, keys = _world(signing=False)
    huge = lambda t, a: {**call(t, a), "x": 2 ** 60} if t == "complete_checkout" else call(t, a)  # noqa: E731
    with pytest.raises(shopper.OrderUnknown):
        shopper.buy(huge, offer, 2, CARD, 48000, TERMS["digest"], merchant_keys=keys, read=ard_get)


@pytest.mark.parametrize("edit", [
    lambda cfg: cfg.update(record_kids="other-alder-records"),
    lambda cfg: cfg["sealed_terms"].update(document_uri="https://elsewhere.invalid/commitments/alder.json"),
])
def test_buy_holds_record_kids_to_a_list_and_the_standing_terms_to_the_whole_reference(edit):
    st, call, ard_get, offer, p, keys = _world(signing=False)

    def read(path):
        got = ard_get(path)
        if path != profile.WELL_KNOWN:
            return got
        doc = json.loads(got)
        edit(doc["ucp"]["capabilities"][checkout.CAP_EVIDENCE][0]["config"])
        return json.dumps(doc)
    with pytest.raises(shopper.CheckoutRefused):
        shopper.buy(call, offer, 2, CARD, 48000, TERMS["digest"], merchant_keys=keys, read=read)


def _with_keys(ard_get, change):
    """``ard_get`` whose profile lists the record key altered by ``change``."""
    def read(path):
        got = ard_get(path)
        if path != profile.WELL_KNOWN:
            return got
        doc = json.loads(got)
        doc["keys"] = [change(k) if k["kty"] == "OKP" else k for k in doc["keys"]]
        return json.dumps(doc)
    return read


@pytest.mark.parametrize("change", [{"use": "enc"}, {"kty": "EC"}, {"key_ops": ["sign"]}, {"key_ops": "never-verify"}])
def test_buy_refuses_a_record_key_that_may_not_verify(change):
    st, call, ard_get, offer, p, keys = _world(signing=False)
    with pytest.raises(shopper.CheckoutRefused):
        shopper.buy(call, offer, 2, CARD, 48000, TERMS["digest"], merchant_keys=keys,
                    read=_with_keys(ard_get, lambda k: {**k, **change}))


def test_the_record_keys_are_the_profiles_at_checkout_not_the_ones_read_at_search():
    st, call, ard_get, offer, p, keys = _world(signing=False)
    stale = [capsules.Signer("alder", st.records.kid).jwk()]  # the same name, the key the seller had at search
    again = shopper.buy(call, offer, 2, CARD, 48000, TERMS["digest"], merchant_keys=stale, read=ard_get)
    assert again.record_keys == p.record_keys


def test_a_capability_list_that_is_not_a_list_of_names_is_refused():
    st, call, ard_get, offer, p, keys = _world(signing=False)
    with pytest.raises(checkout.CheckoutError, match="capabilities"):
        call("create_checkout", {"meta": {"ucp-agent": {"profile": "https://buyer.demo.test/p.json",
                                                        "capabilities": checkout.CAP_EVIDENCE + ".other"}},
                                 "checkout": {"currency": "USD", "line_items": [{"item": {"id": "badges-200"}, "quantity": 1}]}})


def test_a_later_change_of_the_profile_does_not_change_what_a_placed_order_is_held_to():
    st, call, ard_get, offer, p, keys = _world()

    def rotated(path):
        assert path != profile.WELL_KNOWN, "the order is held to the keys the profile named when it was placed"
        return ard_get(path)
    got = shopper.check_order(call, rotated, p, offer, 2, CARD, keys)
    assert got.ok, got.problems


# -- the buyer's checks against the pinned reader's (actionstate#2175) ------------------------------------------------
# The buyer refuses before paying in Python; capsule-evidence's reader is not in any release a demo computer installs. So
# each row below is judged by both: a buyer looser anywhere than the reader fails this table.


def _config_of(doc):
    return doc["ucp"]["capabilities"][checkout.CAP_EVIDENCE][0]["config"]


def _record_jwk(change):
    return lambda doc: doc.update(keys=[{**k, **change} if k["kty"] == "OKP" else k for k in doc["keys"]])


def _cfg(**change):
    return lambda doc: _config_of(doc).update(change)


ELSEWHERE = "https://elsewhere.invalid"


def _second_record_key(doc):
    other = capsules.Signer("alder", "alder-records-2").jwk()
    doc["keys"].append(other)
    _config_of(doc)["record_kids"].append(other["kid"])


def _sealing(kind, extra):
    """The seller writes ``extra`` into every ``kind`` record's effect."""
    def setup(st, mp):
        real = st.records._seal
        mp.setattr(st.records, "_seal", lambda action, effect, *a, **k: real(
            action, {**effect, **extra} if effect["type"] == kind else effect, *a, **k))
    return setup


def _answering(change):
    """The seller alters every checkout it answers."""
    def setup(st, mp):
        real = st._view

        def view(c, *a):
            out = real(c, *a)
            change(out)
            return out
        mp.setattr(st, "_view", view)
    return setup


def _origin(value):
    return lambda st, mp: setattr(st, "origin", value)


def _endpoint(value):
    def edit(doc):
        for service in doc["ucp"]["services"]["dev.ucp.shopping"]:
            service["endpoint"] = value
    return edit


def _extra_key(doc):
    doc["keys"].append("not a key")


def _two_entries(doc):
    doc["ucp"]["capabilities"][checkout.CAP_EVIDENCE] *= 2


# (what, the buyer accepts, the reader accepts, profile edit, seller change). The buyer takes only the shape this kit's
# sellers write, so it may refuse what the reader accepts; it must never accept what the reader refuses. None for the
# reader: its verdict is not the point of the row, only that the buyer refuses.
VERDICTS = [
    ("as the seller serves it", True, True, None, None),
    ("a key that may verify and sign", False, True, _record_jwk({"key_ops": ["verify", "sign"]}), None),
    ("a key with no use", False, True, lambda doc: [k.pop("use", None) for k in doc["keys"] if k["kty"] == "OKP"], None),
    ("two record keys", False, True, _second_record_key, None),
    ("two evidence link entries", False, None, _two_entries, None),
    ("a member of keys that is no key", False, None, _extra_key, None),
    ("a card form beside the one", False, None, _cfg(card_forms=["standard_history/6", "standard_history/5"]), None),
    ("another AP2 key shape", False, None, lambda doc: [k.update(extra=1) for k in doc["keys"] if k["kty"] == "EC"], None),
    ("a name with no key beside a good one", False, False, _cfg(record_kids=["alder-records", "missing"]), None),
    ("record_kids as one string", False, False, _cfg(record_kids="alder-records"), None),
    ("record_kids naming another key", False, False, _cfg(record_kids=["another"]), None),
    ("record_kids with a number", False, False, _cfg(record_kids=["alder-records", 1]), None),
    ("record_kids with an empty name", False, False, _cfg(record_kids=["alder-records", ""]), None),
    ("record_kids empty", False, False, _cfg(record_kids=[]), None),
    ("an unknown config member", False, False, _cfg(extra=1), None),
    ("a key for encryption", False, False, _record_jwk({"use": "enc"}), None),
    ("a key of another type", False, False, _record_jwk({"kty": "EC"}), None),
    ("a key that may only sign", False, False, _record_jwk({"key_ops": ["sign"]}), None),
    ("key_ops as one string", False, False, _record_jwk({"key_ops": "never-verify"}), None),
    ("no record key", False, False, lambda doc: doc.update(keys=[k for k in doc["keys"] if k["kty"] != "OKP"]), None),
    ("other standing terms", False, False, lambda doc: _config_of(doc)["sealed_terms"].update(digest="0" * 64), None),
    ("another document address", False, False, lambda doc: _config_of(doc)["sealed_terms"].update(document_uri=ELSEWHERE + "/commitments/alder.json"), None),
    ("an endpoint with a user part", False, None, _endpoint("https://x@demo-seller.invalid/mcp"), None),
    ("a host with a space", False, False, _endpoint("https://bad host/mcp"), _origin("https://bad host")),
    ("a checkout_id on the checkout", False, None, None, _answering(lambda out: out.update(checkout_id=out["id"]))),
    ("a number that is no JSON", False, None, lambda doc: doc.update(extra=float("nan")), None),
    ("a lone surrogate", False, None, lambda doc: doc.update(extra="\ud800"), None),
    ("another AP2 key", False, None, lambda doc: doc["keys"].__setitem__(0, ap2.jwk(ap2.new_key().public_key(), doc["keys"][0]["kid"])), None),
    ("an ap2 member more", False, None, None, _answering(lambda out: out.get("ap2", {}).update(extra=1))),
    ("addresses with no host", False, False, None, _origin("https:")),
    ("addresses on another host", False, None, None, _origin(ELSEWHERE)),
    ("an evidence link with a member more", False, None, None, _answering(lambda out: out[checkout.CAP_EVIDENCE].update(extra=1))),
    ("a checkout that does not declare AP2", False, None, None, _answering(lambda out: out["ucp"]["capabilities"].pop(checkout.CAP_AP2))),
    ("a deal id that is not the checkout's", False, None, None, _answering(lambda out: out[checkout.CAP_EVIDENCE].update(deal_id="deal-ffffffffffff"))),
    ("terms with a request_digest", False, False, None, _sealing("commerce.terms", {"request_digest": "a" * 64})),
    ("terms naming a deal", False, False, None, _sealing("commerce.terms", {"external_ref": "deal-ffffffffffff"})),
    ("a deal with a request_digest", False, False, None, _sealing("commerce.deal", {"request_digest": "a" * 64})),
    ("a delivery with a request_digest", False, False, None, _sealing("commerce.order_entry", {"request_digest": "a" * 64})),
]


@pytest.mark.skipif(not os.environ.get("UCP_LINK_READER"), reason="UCP_LINK_READER names the built test/interop/ucp-link")
@pytest.mark.parametrize("what,by_buyer,by_reader,edit,setup", VERDICTS, ids=[v[0] for v in VERDICTS])
def test_the_buyer_never_accepts_what_the_pinned_reader_refuses(monkeypatch, what, by_buyer, by_reader, edit, setup):
    st = checkout.Store(catalog.catalogs()["alder"], COMMITMENT, signing=(KEY, KID), require_mandate=True)
    if setup:
        setup(st, monkeypatch)
    call = lambda tool, args: getattr(st, tool)(args, ME)  # noqa: E731
    keys = [st.merchant_jwk, st.records.jwk()]
    doc = json.loads(_profile(st))
    if edit:
        edit(doc)

    def read(path):
        if path == profile.WELL_KNOWN:
            return json.dumps(doc)
        if path.startswith("/commitments/"):
            return COMMITMENT.decode()
        return st.record_text(path[len("/records/"):-len(".json")], ME)
    v = st.catalog.variant("badges-200")
    offer = shopper.Offer("alder", "badges-200", "badges-200-default", v["title"], v["price_cents"], "USD")

    def buy():
        return shopper.buy(call, offer, 2, CARD, 48000, TERMS["digest"], PLAT, keys, approved=True, read=read)
    if by_reader is None:  # the seller's change breaks the purchase itself: only the buyer's refusal is the row
        with pytest.raises(shopper.CheckoutRefused):
            buy()
        assert not by_buyer
        return
    # an order to hand the reader, placed past every check of the buyer's: what is judged is the same either way
    meta = {"ucp-agent": {"profile": "https://buyer.demo.test/p.json", "keys": [PLAT.jwk]}}
    c = call("create_checkout", {"meta": meta, "checkout": {"currency": "USD", "line_items": [{"item": {"id": "badges-200"}, "quantity": 2}],
                                                             checkout.CAP_EVIDENCE: {"buyer_card": CARD}}})
    mandate = ap2.sign_mandate(c, PLAT.key, PLAT.kid)
    pay = {"payment": {"instruments": [{"id": "i1", "handler_id": checkout.HANDLER_ID, "type": "simulated", "selected": True,
                                        "credential": {"type": "token", "token": ap2.sign_payment_mandate(c, mandate, "i1", PLAT.key, PLAT.kid)}}]},
           "ap2": {"checkout_mandate": mandate}}
    placed = call("complete_checkout", {"meta": {**meta, "idempotency-key": str(uuid.uuid4())}, "id": c["id"], "checkout": pay})
    assert placed["status"] == "completed", placed
    st.deliver(placed["order"]["id"])
    order = call("get_order", {"meta": META, "id": placed["order"]["id"]})
    done = call("get_checkout", {"meta": META, "id": c["id"]})
    link, origin = order[checkout.CAP_EVIDENCE], "https://demo-seller.invalid"
    uris = [done[checkout.CAP_EVIDENCE]["terms"]["uri"], link["deal"]["uri"], link["records"][0]["record"]["uri"]]
    purchase = {"origin": origin, "profile": doc, "checkout": done, "order": order,
                "capsules": {u: json.loads(read(urlsplit(u).path)) for u in uris},
                "terms": {done[checkout.CAP_EVIDENCE]["terms"]["document_uri"]: json.loads(COMMITMENT)},
                "mandate": mandate}
    ran = subprocess.run([os.environ["UCP_LINK_READER"]], input=json.dumps(purchase), capture_output=True, text=True, timeout=60)
    assert ran.returncode in (0, 1), ran.stderr  # 2 is an input the reader could not read: no verdict at all
    reader = ran.returncode == 0
    try:
        bought = buy()
        st.deliver(bought.order_id)
        buyer = shopper.check_order(call, read, bought, offer, 2, CARD, keys).ok
    except shopper.CheckoutRefused:
        buyer = False
    assert buyer == by_buyer and by_reader in (None, reader) and not (buyer and not reader), (reader, ran.stdout + ran.stderr)


@pytest.mark.parametrize("path", ["/.well-known/ucp", "/commitments/alder.json", "/records/terms-standing.json"])
def test_buy_refuses_a_page_that_names_a_member_twice(path):
    st, call, ard_get, offer, p, keys = _world(signing=False)

    def read(got_path):
        text = ard_get(got_path)
        name = next(iter(json.loads(text)))
        return "{" + json.dumps(name) + ": 0, " + text.lstrip()[1:] if got_path == path else text
    with pytest.raises(shopper.CheckoutRefused):
        shopper.buy(call, offer, 2, CARD, 48000, TERMS["digest"], merchant_keys=keys, read=read)


@pytest.mark.parametrize("missing", ["/.well-known/ucp", "/commitments/alder.json", "/records/terms-standing.json", "record key"])
def test_a_purchase_the_buyer_could_not_judge_is_never_paid(missing):
    """actionstate#3142: "could not tell" (a record or key that cannot be had) leads to no payment."""
    st, call, ard_get, offer, p, keys = _world(signing=False)
    sent = []

    def counted(tool, args):
        sent.append(tool)
        return call(tool, args)

    def read(path):
        if path == missing:
            raise RuntimeError("no such page")
        got = ard_get(path)
        if path == profile.WELL_KNOWN and missing == "record key":
            doc = json.loads(got)
            doc["keys"] = [k for k in doc["keys"] if k["kty"] != "OKP"]
            return json.dumps(doc)
        return got
    with pytest.raises(shopper.CheckoutRefused):
        shopper.buy(counted, offer, 2, CARD, 48000, TERMS["digest"], merchant_keys=keys, read=read)
    assert "create_checkout" in sent and "complete_checkout" not in sent


@pytest.mark.parametrize("card", [{**CARD, "form": "standard_history/5"}, {**CARD, "uri": "http://card.invalid/c.json"}, {**CARD, "extra": 1}])
def test_a_card_pointer_of_another_shape_is_never_sent(card):
    st, call, ard_get, offer, p, keys = _world(signing=False)
    sent = []
    with pytest.raises(shopper.CheckoutRefused, match="History card"):
        shopper.buy(lambda tool, args: sent.append(tool), offer, 2, card, 48000, TERMS["digest"], merchant_keys=keys, read=ard_get)
    assert not sent


@pytest.mark.parametrize("which", ["checkout", "order"])
def test_an_empty_id_is_not_an_id(which):
    st, call, ard_get, offer, p, keys = _world(signing=False)

    def empty(tool, args):
        out = call(tool, args)
        if which == "checkout" and tool == "create_checkout":
            out["id"] = ""
        if which == "order" and tool == "complete_checkout":
            out["order"]["id"] = ""
        return out
    with pytest.raises((shopper.CheckoutRefused, shopper.OrderUnknown)):
        shopper.buy(empty, offer, 2, CARD, 48000, TERMS["digest"], merchant_keys=keys, read=ard_get)


@pytest.mark.parametrize("at", ["2000-01-01T00:00:00Z", "soon", 5, "2999-01-01T00:00:00"])
def test_an_expired_checkout_is_never_paid(at):
    st, call, ard_get, offer, p, keys = _world(signing=False)
    sent = []

    def expired(tool, args):
        sent.append(tool)
        out = call(tool, args)
        if tool == "create_checkout":
            out["expires_at"] = at
        return out
    with pytest.raises(shopper.CheckoutRefused, match="expired"):
        shopper.buy(expired, offer, 2, CARD, 48000, TERMS["digest"], merchant_keys=keys, read=ard_get)
    assert "complete_checkout" not in sent
