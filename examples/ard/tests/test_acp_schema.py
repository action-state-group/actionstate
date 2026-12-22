# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2053: what the demo's ACP seller and buyer put on the wire, checked against the extension's own schema
(``acp/schemas/acp-extension-v1.json``, with the UCP extension's shapes it references), as agent-action-capsule's
``check_acp_extension_examples.py`` checks the note's example. The only exceptions are the addresses: the demo serves over HTTP on this
computer and the card pointer's address is the demo's ``urn:ard:`` form, where the schema asks for ``https://``. Those are rewritten to
an HTTPS address, and nothing else is. ACP's own published schema is checked when ``$AAC_CHECKOUT`` names a checkout that holds it."""
from __future__ import annotations

import json
import os
from pathlib import Path

import jsonschema
import pytest
from referencing import Registry, Resource

from _acp_world import CARD, TERMS_DOC, World
from acp import evidence

FIX = Path(__file__).parent.parent / "acp" / "schemas"
OURS = json.loads((FIX / "acp-extension-v1.json").read_text())
THEIRS = json.loads((FIX / "ucp-extension-v1.json").read_text())
REG = Registry().with_resources([(s["$id"], Resource.from_contents(s)) for s in (OURS, THEIRS)])


def _https(x):
    """The demo's HTTP and urn: addresses as HTTPS ones: the exception, and the only one."""
    if isinstance(x, dict):
        return {k: _https(v) for k, v in x.items()}
    if isinstance(x, list):
        return [_https(v) for v in x]
    if isinstance(x, str) and x.startswith("http://127.0.0.1"):
        return "https://" + x[len("http://"):]
    if isinstance(x, str) and x.startswith("urn:ard:"):
        return "https://buyer.example/" + x[len("urn:ard:"):].replace(":", "/")
    return x


def _errors(name: str, instance) -> list[str]:
    v = jsonschema.Draft202012Validator({"$ref": f"{OURS['$id']}#/$defs/{name}"}, registry=REG)
    return [f"{'/'.join(map(str, e.absolute_path))}: {e.message[:100]}" for e in v.iter_errors(_https(instance))]


def _flow():
    w = World()
    s = w.create()
    u = w.call("acp_update_checkout_session", {"id": s["id"], "update": {"evidence_link": {"buyer_card": CARD}}})
    return w, s, u, w.complete(s["id"])


def test_the_https_rewrite_changes_only_addresses():
    assert _https({"a": ["http://127.0.0.1:9/x", "urn:ard:maya:history-card", "net 30", "https://x"]}) == {
        "a": ["https://127.0.0.1:9/x", "https://buyer.example/maya/history-card", "net 30", "https://x"]}


def test_every_member_the_seller_sends_validates_at_its_location():
    w, s, u, done = _flow()
    assert _errors("session_member", s["evidence_link"]) == []  # the create response: profile, deal id and terms
    assert _errors("session_member", u["evidence_link"]) == []  # the update response: with the buyer card echo
    assert _errors("session_member", done["evidence_link"]) == []
    assert _errors("embedded_order_member", done["order"]["evidence_link"]) == []  # deal_id only
    assert _errors("request_member", {"buyer_card": CARD}) == []
    assert _errors("session_member", {**s["evidence_link"], "score": 5}) != []  # a score is not the extension's to carry


def test_the_evidence_profile_validates_and_a_stray_member_does_not():
    w = World()
    doc = json.loads(w.store.profile_text())
    assert _errors("evidence_profile", doc) == []
    assert _errors("evidence_profile", {**doc, "limits": {}}) != []


def test_the_profile_address_validates_as_a_profile_url():
    w = World()
    assert _errors("profile_url", w.store.profile_url()) == []
    assert _errors("profile_url", "http://shop.example/profile.json") != []  # HTTPS only: the demo's HTTP is the stated exception


def test_the_declaration_names_the_extension_with_its_four_paths():
    decl = evidence.declaration()
    assert decl["name"] == OURS["name"] and decl["schema"] == OURS["$id"]
    assert len(decl["extends"]) == 4 and all(p.startswith("$.") for p in decl["extends"])


CHECKOUT = Path(os.environ.get("AAC_CHECKOUT", "/nonexistent")) / "schemas" / "vendor" / "acp" / "schema.agentic_checkout.json"


@pytest.mark.skipif(not CHECKOUT.is_file(), reason="set AAC_CHECKOUT to an agent-action-capsule checkout to check ACP's published schema")
def test_a_session_with_the_member_fails_acps_published_schema_at_the_member_only_and_passes_once_it_is_admitted():
    published = json.loads(CHECKOUT.read_text())
    w, s, u, done = _flow()

    def errs(schema, instance):
        v = jsonschema.Draft202012Validator({"$ref": "#/$defs/CheckoutSessionWithOrder", **{k: schema[k] for k in ("$defs",)}})
        return [e for e in v.iter_errors(_https(instance))]
    got = errs(published, done)
    assert got and all("evidence_link" in e.message or list(e.absolute_path)[-1:] == ["evidence_link"]
                       or "evidence_link" in str(e.validator_value) for e in got), [e.message for e in got]
    admitted = json.loads(json.dumps(published))
    for name in ("CheckoutSessionBase", "Order"):
        admitted["$defs"][name]["properties"]["evidence_link"] = True
    assert errs(admitted, done) == []


def _published():
    published = json.loads(CHECKOUT.read_text())
    for name in ("CheckoutSessionBase", "Order", "CheckoutSessionCreateRequest", "CheckoutSessionUpdateRequest"):
        published["$defs"][name]["properties"]["evidence_link"] = True  # the extension's own member is checked by the tests above

    def errs(name, instance):
        v = jsonschema.Draft202012Validator({"$ref": f"#/$defs/{name}", "$defs": published["$defs"]})
        return [f"{'/'.join(map(str, e.absolute_path))}: {e.message[:120]}" for e in v.iter_errors(_https(instance))]
    return errs


@pytest.mark.skipif(not CHECKOUT.is_file(), reason="set AAC_CHECKOUT to an agent-action-capsule checkout to check ACP's published schema")
def test_every_message_of_the_run_passes_acps_published_schema_apart_from_the_member():
    from acp import shopper
    errs = _published()
    w = World()
    sent = []

    def spy(tool, args):
        got = w.call(tool, args)
        sent.append((tool, args, got))
        return got
    o = w.offer()
    opened = shopper.open_session(spy, w.ard_get, "127.0.0.1:9", o, 2, CARD, TERMS_DOC)
    purchase = shopper.complete(spy, opened, o, 2)  # the buyer's own requests, not the fixture's
    tools = [t for t, _, _ in sent]
    assert tools == ["acp_create_checkout_session", "acp_update_checkout_session", "acp_complete_checkout_session"], tools
    (_, create, created), (_, update, updated), (_, complete, done) = sent
    assert errs("CheckoutSessionCreateRequest", create["checkout_session"]) == []  # items without a quantity, the capabilities
    assert errs("CheckoutSession", created) == []
    assert errs("CheckoutSessionUpdateRequest", update["update"]) == []  # the card offered on update
    assert errs("CheckoutSession", updated) == []
    assert errs("CheckoutSessionCompleteRequest", complete["complete"]) == []  # the simulated payment data, with its credential
    assert errs("CheckoutSessionWithOrder", done) == []
    assert w.store.deliver(purchase.order_id)
    assert errs("CheckoutSessionWithOrder", w.call("acp_get_checkout_session", {"id": opened.session["id"]})) == []  # with the delivered event
    bare = w.create(extension=False)
    assert errs("CheckoutSession", bare) == [] and bare["capabilities"] == {}  # a session that does not use the extension
    assert errs("DiscoveryResponse", evidence.discovery_document("http://127.0.0.1:9")) == []
