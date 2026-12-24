# SPDX-License-Identifier: Apache-2.0
"""actionstate#2038: what the signed ``commerce.deal`` record of one UCP purchase covers of the WHAT slot rule in
draft-mih-sato-agent-accountability-composition-02: a record that cross-references an adjacent slot's record signs that
profile's label, the record's identifier and a digest of its exact bytes. Each test states what holds today, and
docs/design/2038-composition-check.md reports it by slot. A change that fails one of these changes that report."""
from __future__ import annotations

import hashlib
import json

import pytest
from agent_action_capsule.canonical import compute_capsule_id, json_digest
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey
from scitt_cose.cose_sign1 import verify_sign1

from test_ucp_order import _record_of, _world
from ucp import capsules


@pytest.fixture(scope="module")
def purchase():
    """The store's signed deal record of one completed purchase, and the two objects it names."""
    st, _, _, _, p, _ = _world()
    return st, _record_of(st, p.deal_id), st._completed[p.checkout_id], st._placed_with[p.checkout_id]


def _ref(deal, kind):
    (ref,) = [r for r in deal["references"] if r["type"] == kind]
    return ref


def test_the_signature_covers_both_references(purchase):
    st, deal, _, _ = purchase
    body = {k: v for k, v in deal.items() if k not in ("capsule_id", "signature", "key_id")}
    assert compute_capsule_id(body) == deal["capsule_id"]
    assert {r["type"] for r in body["references"]} >= {capsules.CHECKOUT_TYPE, capsules.MANDATE_TYPE}
    pem = Ed25519PublicKey.from_public_bytes(st.records.public).public_bytes(
        serialization.Encoding.PEM, serialization.PublicFormat.SubjectPublicKeyInfo)
    verified = verify_sign1(bytes.fromhex(deal["signature"]), public_key_pem=pem)
    assert verified.payload == bytes.fromhex(deal["capsule_id"])


@pytest.mark.parametrize("kind", [capsules.CHECKOUT_TYPE, capsules.MANDATE_TYPE])
def test_a_reference_holds_a_type_and_a_digest_and_no_identifier(purchase, kind):
    # The label is the type name, with no profile version; nothing names the record but its digest.
    _, deal, _, _ = purchase
    assert set(_ref(deal, kind)) == {"type", "digest_alg", "digest", "citation_purpose"}


def test_the_labels_carry_no_version(purchase):
    _, deal, _, _ = purchase
    assert sorted(r["type"] for r in deal["references"]) == ["agent-action-capsule", "ap2.checkout_mandate", "ucp.checkout"]


def test_no_signed_member_names_the_checkout_by_its_id(purchase):
    # The whole signed body, not the reference alone: the draft reads the signed payload.
    _, deal, completed, _ = purchase
    body = {k: v for k, v in deal.items() if k not in ("signature", "key_id")}
    assert completed["id"] not in json.dumps(body)


def test_the_checkout_digest_is_of_its_jcs_form(purchase):
    _, deal, completed, _ = purchase
    assert _ref(deal, capsules.CHECKOUT_TYPE)["digest"] == json_digest(completed)


def test_the_mandate_digest_is_not_of_the_mandates_own_bytes(purchase):
    # The mandate is a string: what is digested is its quoted JSON form.
    _, deal, _, mandate = purchase
    digest = _ref(deal, capsules.MANDATE_TYPE)["digest"]
    assert digest == json_digest(mandate) != hashlib.sha256(mandate.encode("ascii")).hexdigest()
