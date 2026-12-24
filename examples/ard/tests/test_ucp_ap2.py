# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2011 part 3, AP2 mandates over the UCP checkout: the seller's merchant_authorization, the platform's checkout
mandate, a seller that places an order only on a mandate over the checkout as presented, and a buyer that signs none without
the person's approval."""
from __future__ import annotations

import copy
import dataclasses
import json
import uuid

import pytest
from agent_action_capsule.canonical import json_digest

from ucp import ap2, catalog, checkout, shopper

META = {"ucp-agent": {"profile": "https://buyer.example/profile.json"}}
CARD = {"form": "standard_history/6", "digest_alg": "SHA-256", "digest": "b" * 64, "expected_pin": "a" * 64,
        "uri": "https://buyer.example/evidence"}
from test_ucp_checkout import COMMITMENT, TERMS, _read
ME = "1" * 64
KEY, KID = ap2.new_key(), "alder-ap2"
PLAT, PKID = ap2.new_key(), "platform-1"


def _store(**kw):
    return checkout.Store(catalog.catalogs()["alder"], COMMITMENT, signing=(KEY, KID), require_mandate=True, **kw)


def _meta(**more):
    return {"ucp-agent": {**META["ucp-agent"], "keys": [ap2.jwk(PLAT.public_key(), PKID)]}, **more}


def _create(st, link=True):
    co = {"line_items": [{"item": {"id": "badges-200"}, "quantity": 1}], "currency": "USD"}
    if link:
        co[checkout.CAP_EVIDENCE] = {"buyer_card": copy.deepcopy(CARD)}
    return st.create_checkout({"meta": _meta(), "checkout": co}, ME)


def _pay(mandate=None):
    co = {"payment": {"instruments": [{"id": "i", "handler_id": checkout.HANDLER_ID, "type": "simulated", "selected": True}]}}
    if mandate is not None:
        co["ap2"] = {"checkout_mandate": mandate}
    return co


def _paid(c, mandate=None):
    """The complete request of a platform that signs both mandates over ``c``: the checkout mandate, and the payment mandate bound to it."""
    mandate = mandate or ap2.sign_mandate(c, PLAT, PKID)
    co = _pay(mandate)
    co["payment"]["instruments"][0]["credential"] = {"type": "token", "token": ap2.sign_payment_mandate(c, mandate, "i", PLAT, PKID)}
    return co


def _complete(st, c, co):
    return st.complete_checkout({"meta": {**META, "idempotency-key": str(uuid.uuid4())}, "id": c["id"], "checkout": co}, ME)


# -- the primitives -------------------------------------------------------------------------------------------------------------

DOC = {"id": "chk_1", "currency": "USD", "totals": [{"type": "total", "amount": 5}]}


def test_a_merchant_authorization_verifies_and_covers_everything_but_ap2():
    signed = ap2.merchant_authorize(DOC, KEY, KID)
    ap2.verify_merchant_authorization(signed, [ap2.jwk(KEY.public_key(), KID)])
    assert signed["ap2"]["merchant_authorization"].count(".") == 2 and ".." in signed["ap2"]["merchant_authorization"]
    for bad in ({**signed, "currency": "EUR"}, {**signed, "totals": [{"type": "total", "amount": 4}]}):
        with pytest.raises(ap2.Ap2Error):
            ap2.verify_merchant_authorization(bad, [ap2.jwk(KEY.public_key(), KID)])


def test_a_merchant_authorization_from_another_key_or_kid_or_shape_is_refused():
    signed = ap2.merchant_authorize(DOC, KEY, KID)
    other = ap2.jwk(ap2.new_key().public_key(), KID)
    for keys in ([other], [ap2.jwk(KEY.public_key(), "elsewhere")], [], [ap2.jwk(KEY.public_key(), KID)] * 2):
        with pytest.raises(ap2.Ap2Error):
            ap2.verify_merchant_authorization(signed, keys)
    h = signed["ap2"]["merchant_authorization"].split("..")[0]
    for auth in (h + "." + "x" + ".sig", "a.b", "", None, h + "..!!!"):
        with pytest.raises(ap2.Ap2Error):
            ap2.verify_merchant_authorization({**signed, "ap2": {"merchant_authorization": auth}}, [ap2.jwk(KEY.public_key(), KID)])


def test_a_jwk_that_is_not_a_p256_point_is_refused():
    good = ap2.jwk(KEY.public_key(), KID)
    for bad in ({**good, "kty": "RSA"}, {**good, "crv": "P-384"}, {**good, "x": "AAAA"}, {**good, "y": good["x"]}, "x", None):
        with pytest.raises(ap2.Ap2Error):
            ap2.public_of(bad)


def test_a_float_is_not_canonicalised():
    with pytest.raises(ap2.Ap2Error):
        ap2.jcs({"a": 1.5})


# -- the seller ---------------------------------------------------------------------------------------------------------------------


def test_every_answer_carries_the_sellers_authorization_that_verifies_under_its_published_key():
    st = _store()
    c = _create(st)
    keys = [st.merchant_jwk, st.records.jwk()]
    ap2.verify_merchant_authorization(c, keys)
    ap2.verify_merchant_authorization(st.get_checkout({"meta": META, "id": c["id"]}, ME), keys)
    assert checkout.CAP_AP2 in c["ucp"]["capabilities"]


def test_without_a_mandate_no_order_is_placed():
    st = _store()
    c = _create(st)
    got = _complete(st, c, _pay())
    assert got["messages"][0]["code"] == "mandate_required" and not st._orders


def test_with_a_mandate_over_the_presented_checkout_the_order_is_placed():
    st = _store()
    c = _create(st)
    done = _complete(st, c, _paid(c))
    assert done["status"] == "completed" and len(st._orders) == 1
    ap2.verify_merchant_authorization(done, [st.merchant_jwk, st.records.jwk()])


def test_a_mandate_that_does_not_verify_or_does_not_cover_this_checkout_is_refused():
    st = _store()
    c, d = _create(st), _create(st)
    good = ap2.sign_mandate(c, PLAT, PKID)
    other_key = ap2.new_key()
    forged = ap2.sign_mandate(c, other_key, PKID)  # right kid, wrong key
    unlisted = ap2.sign_mandate(c, PLAT, "unknown")
    tampered = copy.deepcopy(c)
    tampered["totals"][-1]["amount"] = 1
    over_tampered = ap2.sign_mandate(ap2.merchant_authorize(tampered, other_key, KID), PLAT, PKID)  # not the seller's signature
    unauthorised = ap2.merchant_authorize(tampered, KEY, KID)  # the seller's key, but a state it never presented
    sig, scope, auth = "mandate_invalid_signature", "mandate_scope_mismatch", "merchant_authorization_invalid"
    for m, code in ((forged, sig), (unlisted, sig), (over_tampered, auth), (ap2.sign_mandate(unauthorised, PLAT, PKID), scope),
                    (good + "x", sig), ("a.b.c", sig), ("x", sig),
                    (ap2.sign_mandate(d, PLAT, PKID), scope)):  # the last: a mandate of another checkout, replayed
        got = _complete(st, c, _pay(m))
        assert got["messages"][0]["code"] == code, (m, got["messages"][0])
    assert not st._orders
    assert _complete(st, c, _paid(c, good))["status"] == "completed"


def test_a_mandate_goes_stale_when_the_checkout_changes():
    st = _store()
    c = _create(st, link=False)
    old = ap2.sign_mandate(c, PLAT, PKID)
    st.update_checkout({"meta": META, "id": c["id"], "checkout": {"line_items": [{"item": {"id": "badges-200"}, "quantity": 3}]}}, ME)
    assert _complete(st, c, _pay(old))["messages"][0]["code"] == "mandate_scope_mismatch" and not st._orders


def test_platform_keys_in_the_request_are_checked_when_the_checkout_opens():
    st = _store()
    co = {"line_items": [{"item": {"id": "badges-200"}, "quantity": 1}], "currency": "USD"}
    for keys in ("x", [{"kty": "EC"}], [ap2.jwk(PLAT.public_key(), "a")] * 3):
        with pytest.raises(checkout.CheckoutError):
            st.create_checkout({"meta": {"ucp-agent": {**META["ucp-agent"], "keys": keys}}, "checkout": co}, ME)


def test_ap2_member_of_a_complete_is_only_the_mandate():
    st = _store()
    c = _create(st)
    with pytest.raises(checkout.CheckoutError):
        _complete(st, c, {**_pay(), "ap2": {"checkout_mandate": "a.b.c", "x": 1}})


def test_a_placed_order_is_answered_only_for_the_mandate_that_placed_it():
    st = _store()
    c = _create(st)
    m = ap2.sign_mandate(c, PLAT, PKID)
    done = _complete(st, c, _paid(c, m))
    assert _complete(st, c, _paid(c, m)) == done or _complete(st, c, _paid(c, m))["status"] == "completed"
    assert _complete(st, c, _pay())["messages"][0]["code"] == "mandate_required"
    assert _complete(st, c, _pay(ap2.sign_mandate(c, PLAT, PKID)))["messages"][0]["code"] == "mandate_scope_mismatch"
    assert len(st._orders) == 1


def test_a_seller_that_requires_a_mandate_needs_its_signing_key():
    with pytest.raises(ValueError):
        checkout.Store(catalog.catalogs()["alder"], COMMITMENT, require_mandate=True)


def test_a_platform_without_a_key_gets_agent_missing_key():
    st = _store()
    co = {"line_items": [{"item": {"id": "badges-200"}, "quantity": 1}], "currency": "USD"}
    c = st.create_checkout({"meta": META, "checkout": co}, ME)
    assert _complete(st, c, _pay("a.b.c"))["messages"][0]["code"] == "agent_missing_key"


def test_a_jws_is_read_strictly():
    good = ap2.merchant_authorize(DOC, KEY, KID)
    h, _, sig = good["ap2"]["merchant_authorization"].split(".")
    keys = [ap2.jwk(KEY.public_key(), KID)]
    st = _store()
    c = _create(st)
    good_m = ap2.sign_mandate(c, PLAT, PKID).split(".")
    for m in (f"{good_m[0]}.é.{good_m[2]}", f"é.{good_m[1]}.{good_m[2]}", f"{good_m[0]}.{good_m[1]}.é"):
        assert _complete(st, c, _pay(m))["messages"][0]["code"] == "mandate_invalid_signature"
    for text in ("YQ!!!!", "YQ==", "Y", "YR"):  # outside the alphabet, padded, an impossible length, a non-canonical last digit
        with pytest.raises(ap2.Ap2Error):
            ap2.b64u_decode(text)
    crit = ap2.b64u(json.dumps({"alg": "ES256", "kid": KID, "crit": ["exp"], "exp": 1}).encode())
    with pytest.raises(ap2.Ap2Error, match="critical"):
        ap2.verify_merchant_authorization({**good, "ap2": {"merchant_authorization": f"{crit}..{sig}"}}, keys)
    with pytest.raises(ap2.Ap2Error) as e:
        ap2.verify_merchant_authorization({k: v for k, v in good.items() if k != "ap2"}, keys)
    assert e.value.code == "merchant_authorization_missing"


def test_a_seller_that_does_not_require_a_mandate_places_the_order_without_one():
    st = checkout.Store(catalog.catalogs()["alder"], COMMITMENT, signing=(KEY, KID), require_mandate=False)
    assert _complete(st, _create(st), _pay())["status"] == "completed"


# -- the buyer ------------------------------------------------------------------------------------------------------------------------


def _direct(st):
    return lambda tool, args: getattr(st, tool)(args, ME)


def _offer(st):
    v = st.catalog.variant("badges-200")
    return shopper.Offer("alder", "badges-200", "badges-200-default", v["title"], v["price_cents"], "USD")


PLATFORM = shopper.Platform(PLAT, PKID)


def test_the_buyer_signs_a_mandate_once_the_person_approved_and_the_order_is_placed():
    st = _store()
    p = shopper.buy(_direct(st), _offer(st), 1, CARD, 24000, TERMS["digest"], PLATFORM, [st.merchant_jwk, st.records.jwk()], approved=True, read=_read(st))
    assert p.order_id in st._orders


@pytest.mark.parametrize("approved", [False, None, "false", 1, "yes"])
def test_only_an_explicit_true_approves(approved):
    st = _store()
    with pytest.raises(shopper.NotApproved):
        shopper.buy(_direct(st), _offer(st), 1, CARD, 24000, TERMS["digest"], PLATFORM, [st.merchant_jwk, st.records.jwk()], approved=approved, read=_read(st))
    assert not st._orders


def test_no_approval_means_no_mandate_no_order_and_a_cancelled_checkout():
    st = _store()
    with pytest.raises(shopper.NotApproved):
        shopper.buy(_direct(st), _offer(st), 1, CARD, 24000, TERMS["digest"], PLATFORM, [st.merchant_jwk, st.records.jwk()], approved=False, read=_read(st))
    assert not st._orders and all(c["status"] == "canceled" for c in st._checkouts.values())


def test_the_buyer_without_a_platform_cannot_buy_from_a_seller_that_requires_a_mandate():
    st = _store()
    with pytest.raises(shopper.CheckoutRefused):
        shopper.buy(_direct(st), _offer(st), 1, CARD, 24000, TERMS["digest"], read=_read(st))
    assert not st._orders


def test_the_buyer_refuses_a_checkout_the_published_key_did_not_authorise():
    st = _store()
    other = ap2.jwk(ap2.new_key().public_key(), KID)
    with pytest.raises(shopper.CheckoutRefused, match="authorisation"):
        shopper.buy(_direct(st), _offer(st), 1, CARD, 24000, TERMS["digest"], PLATFORM, [other, st.records.jwk()], approved=True, read=_read(st))
    assert not st._orders
    with pytest.raises(shopper.CheckoutRefused, match="published keys"):
        shopper.buy(_direct(st), _offer(st), 1, CARD, 24000, TERMS["digest"], PLATFORM, [], approved=True, read=_read(st))


# -- UCP's own validator over a signed answer (skipped where it is not found) --------------------------------------------------------

from ucp import ucp_validate  # noqa: E402

needs_validator = pytest.mark.skipif(ucp_validate.available() is not None, reason=str(ucp_validate.available()))


@needs_validator
def test_a_signed_checkout_answer_is_valid_under_the_release_schema():
    st = _store()
    c = _create(st)
    ok, said = ucp_validate.validate_response(c)
    assert ok, said
    ok, said = ucp_validate.validate_response(_complete(st, c, _paid(c)), op="complete")
    assert ok, said


# -- the payment mandate (UCP: payment.instruments[*].credential.token) ------------------------------------------------------------


def test_the_checkout_mandate_alone_places_no_order_the_payment_handler_wants_the_second_mandate():
    st = _store()
    c = _create(st)
    got = _complete(st, c, _pay(ap2.sign_mandate(c, PLAT, PKID)))
    assert got["messages"][0]["code"] == "payment_mandate_required" and not st._orders


def test_a_payment_mandate_for_another_total_checkout_instrument_or_consent_is_refused():
    st = _store()
    c, d = _create(st), _create(st)
    m = ap2.sign_mandate(c, PLAT, PKID)
    other_m = ap2.sign_mandate(c, PLAT, PKID)  # a second consent: another signature, so another digest
    cheaper = copy.deepcopy(c)
    cheaper["totals"][-1]["amount"] = 1
    tokens = {"another checkout": ap2.sign_payment_mandate(d, m, "i", PLAT, PKID),
              "another total": ap2.sign_payment_mandate(cheaper, m, "i", PLAT, PKID),
              "another instrument": ap2.sign_payment_mandate(c, m, "elsewhere", PLAT, PKID),
              "another consent": ap2.sign_payment_mandate(c, other_m, "i", PLAT, PKID),
              "another key": ap2.sign_payment_mandate(c, m, "i", ap2.new_key(), PKID),
              "the checkout mandate as payment": m, "garbage": "a.b.c"}
    for why, token in tokens.items():
        co = _pay(m)
        co["payment"]["instruments"][0]["credential"] = {"type": "token", "token": token}
        got = _complete(st, c, co)
        assert got["messages"][0]["code"] == "payment_mandate_invalid", why
    assert not st._orders


def test_the_record_points_at_the_exact_mandates_the_order_was_placed_on():
    st = _store()
    c = _create(st)
    m = ap2.sign_mandate(c, PLAT, PKID)
    co = _paid(c, m)
    done = _complete(st, c, co)
    assert done["status"] == "completed"
    deal = json.loads(st.record_text(done[checkout.CAP_EVIDENCE]["deal_id"], ME))
    assert [r["digest"] for r in deal["references"] if r["type"] == "ap2.checkout_mandate"] == [json_digest(m)]


def test_a_buyer_that_signs_both_mandates_has_a_record_that_names_them_and_a_swapped_digest_is_reported():
    st = _store()
    p = shopper.buy(_direct(st), _offer(st), 1, CARD, 24000, TERMS["digest"], PLATFORM, [st.merchant_jwk, st.records.jwk()], approved=True, read=_read(st))
    assert p.mandates is not None and len(p.mandates) == 2
    ok = shopper.check_order(_direct(st), _read(st), p, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()])
    assert ok.ok, ok.problems
    swapped = dataclasses.replace(p, mandate_reference="0" * 64)
    bad = shopper.check_order(_direct(st), _read(st), swapped, _offer(st), 1, CARD, [st.merchant_jwk, st.records.jwk()])
    assert not bad.ok and any("mandate" in x for x in bad.problems)
