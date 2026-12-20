# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2011 part 4: get_order with the record the order links. The buyer reads the order, then the record at the path the
order names, and reports a record that is not this purchase's (swapped, altered, unsigned, another deal's) as not matching."""
from __future__ import annotations

import json
import re

import pytest

from ucp import ap2, catalog, checkout, shopper, ucp_validate

META = {"ucp-agent": {"profile": "https://buyer.example/profile.json"}}
CARD = {"form": "standard_history/5", "digest_alg": "SHA-256", "digest": "b" * 64, "expected_pin": "a" * 64,
        "uri": "https://buyer.example/evidence"}
TERMS = {"type": "agent-action-capsule", "digest_alg": "SHA-256", "digest": "d" * 64,
         "uri": "https://alder.example/commitments/alder.json", "document_uri": "https://alder.example/commitments/alder.json"}
ME, OTHER = "1" * 64, "2" * 64
KEY, KID = ap2.new_key(), "alder-ap2"
PLAT = shopper.Platform(ap2.new_key(), "buyer-platform")


def _world(caller=ME, signing=True):
    st = checkout.Store(catalog.catalogs()["alder"], TERMS, signing=(KEY, KID) if signing else None, require_mandate=signing)
    call = lambda tool, args: getattr(st, tool)(args, caller)  # noqa: E731

    def ard_get(path):
        m = re.fullmatch(r"/records/(deal-[0-9a-f]{12})\.json", path)
        text = st.record_text(m.group(1), caller) if m else None
        if text is None:
            raise RuntimeError("no such page")
        return text
    v = st.catalog.variant("badges-200")
    offer = shopper.Offer("alder", "badges-200", "badges-200-default", v["title"], v["price_cents"], "USD")
    keys = [st.merchant_jwk] if signing else []
    p = shopper.buy(call, offer, 2, CARD, 48000, TERMS["digest"], PLAT if signing else None, keys or None, approved=True) if signing else \
        shopper.buy(call, offer, 2, CARD, 48000, TERMS["digest"])
    return st, call, ard_get, offer, p, keys


def test_the_order_and_its_record_match_the_purchase():
    st, call, ard_get, offer, p, keys = _world()
    got = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert got.ok, got.problems


def test_the_order_carries_the_deal_and_the_digest_of_the_record():
    st, call, ard_get, offer, p, keys = _world()
    o = call("get_order", {"meta": META, "id": p.order_id})
    link = o[checkout.CAP_EVIDENCE]
    assert link["deal_id"] == p.deal_id and link["deal"]["uri"] == f"/records/{p.deal_id}.json"
    assert o["id"] == p.order_id and o["checkout_id"] == p.checkout_id and o["totals"][-1]["amount"] == 48000


def test_an_unknown_order_and_another_keys_order_are_not_found():
    st, call, *_ = _world()
    assert call("get_order", {"meta": META, "id": "ord_none"})["messages"][0]["code"] == "not_found"
    st2, call2, ard2, offer, p, keys = _world()
    assert st2.get_order({"meta": META, "id": p.order_id}, OTHER)["messages"][0]["code"] == "not_found"
    assert st2.record_text(p.deal_id, OTHER) is None


def _swap(st, deal_id, change):
    doc = json.loads(st._records[deal_id])
    doc["record"].update(change)
    st._records[deal_id] = json.dumps(doc, sort_keys=True, indent=2)


@pytest.mark.parametrize("change,word", [({"total": 1}, "total"), ({"order_id": "ord_other"}, "order_id"),
                                         ({"deal_id": "deal-aaaaaaaaaaaa"}, "deal_id"), ({"terms_digest": "e" * 64}, "terms_digest"),
                                         ({"buyer_card_digest": "e" * 64}, "buyer_card_digest")])
def test_an_altered_record_is_reported_as_not_matching(change, word):
    st, call, ard_get, offer, p, keys = _world()
    _swap(st, p.deal_id, change)
    got = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert not got.ok
    assert any(word in x for x in got.problems) and any("digest" in x for x in got.problems) and any("signed" in x for x in got.problems)


def test_a_record_of_another_purchase_swapped_in_is_reported():
    st, call, ard_get, offer, p, keys = _world()
    other_st, ocall, oard, ooffer, op, okeys = _world()
    st._records[p.deal_id] = other_st._records[op.deal_id]  # a genuine record the seller signed, of another deal
    got = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert not got.ok and any("digest" in x for x in got.problems)


def test_an_unsigned_record_is_not_signed_by_the_published_key():
    st, call, ard_get, offer, p, keys = _world()
    doc = json.loads(st._records[p.deal_id])
    doc.pop("signature")
    st._records[p.deal_id] = json.dumps(doc)
    got = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert not got.ok and any("signed" in x for x in got.problems)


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


def _resign(st, deal_id, edit):
    """The seller re-signs an edited record and updates the digest: what a record the seller itself changed looks like."""
    doc = json.loads(st._records[deal_id])
    rec = edit(doc["record"])
    doc = {"record": rec, "signature": ap2.merchant_authorize(rec, KEY, KID)["ap2"]["merchant_authorization"]}
    st._records[deal_id] = json.dumps(doc, sort_keys=True, indent=2)
    import hashlib
    st._record_digests[deal_id] = hashlib.sha256(st._records[deal_id].encode()).hexdigest()


@pytest.mark.parametrize("edit,word", [
    (lambda r: {**r, "line_items": []}, "line_items"),
    (lambda r: {**r, "line_items": [{"item": "badges-200", "quantity": 9, "unit_price": 24000}]}, "line_items"),
    (lambda r: {**r, "type": "other"}, "type"),
    (lambda r: {**r, "total": "48000"}, "total"),
    (lambda r: {**r, "ap2": {"x": 1}}, "members"),
    (lambda r: {**r, "extra": 1}, "members"),
])
def test_a_record_the_seller_re_signed_with_other_content_is_reported(edit, word):
    st, call, ard_get, offer, p, keys = _world()
    _resign(st, p.deal_id, edit)
    got = shopper.check_order(call, ard_get, p, offer, 2, CARD, keys)
    assert not got.ok and any(word in x for x in got.problems), got.problems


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

    commitment = b'{"key_id": "k"}'
    e = seller_mcp.SellerEndpoint(tmp_path, "alder", origin_get=lambda p: commitment if p == "/commitments/alder.json" else None,
                                  terms_origin="https://alder.example").start()
    try:
        buyer, other = Ed25519PrivateKey.from_private_bytes(bytes([5]) * 32), Ed25519PrivateKey.from_private_bytes(bytes([6]) * 32)
        call, ard_get = client.signed_caller(e.url, buyer), client.signed_ard(e.url, buyer)
        prof = json.loads(ard_get(profile.WELL_KNOWN))
        offer = shopper.search("alder", call, "badges")[0]
        digest = hashlib.sha256(commitment).hexdigest()
        p = shopper.buy(call, offer, 1, CARD, 24000, digest, PLAT, prof["keys"], approved=True)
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
    st = checkout.Store(catalog.catalogs()["alder"], TERMS, signing=(KEY, KID), require_mandate=True, deliveries=path)
    call = lambda tool, args: getattr(st, tool)(args, ME)  # noqa: E731
    v = st.catalog.variant("badges-200")
    offer = shopper.Offer("alder", "badges-200", "badges-200-default", v["title"], v["price_cents"], "USD")
    p = shopper.buy(call, offer, 1, CARD, 24000, TERMS["digest"], PLAT, [st.merchant_jwk], approved=True)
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


def test_what_the_demo_writes_for_a_purchase_names_no_commerce_protocol_in_a_record_type():
    """#2011 (e), agent-action-capsule#1000: the demo's own records of a UCP purchase (the order record the seller seals and
    the order's evidence link) carry no `ucp.*` record type: the record is a "demo-order-record" and the link's capability is
    the neutral `org.agentactioncapsule.shopping.evidence_link`. The AAC capsules named `commerce.terms`, `commerce.deal`
    and `commerce.order_entry` are written by the deal flow, not here (see Store._seal_record), and read by the pinned
    capsule-evidence adapter (adapter/ucp's pin test)."""
    st, call, ard_get, offer, p, keys = _world()
    record = json.loads(st.record_text(p.deal_id, ME))["record"]
    order = call("get_order", {"meta": META, "id": p.order_id})
    assert record["type"] == "demo-order-record"
    assert not re.search(r"\bucp\.(terms|deal|order_entry)\b", json.dumps([record, order]))
    assert checkout.CAP_EVIDENCE == "org.agentactioncapsule.shopping.evidence_link"
