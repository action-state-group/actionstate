# SPDX-License-Identifier: Apache-2.0
"""The static listing of the hosted sellers (examples/ard/listing/build.py, evidencebook#1737)."""
import base64
import hashlib
import json
import sys
from pathlib import Path

import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.hazmat.primitives.serialization import Encoding, PublicFormat

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "listing"))

import ard  # noqa: E402
import build as listing  # noqa: E402
import commitment as cm  # noqa: E402

ORIGIN, PUBLISHER = "https://demo.example.ai", "demo.example.ai"
SOURCES = {"alder": "https://alder.invalid", "kestrel": "https://kestrel.invalid"}


def signed_commitment(policy: bytes, uri: str = "") -> bytes:
    key = Ed25519PrivateKey.generate()
    pub = key.public_key().public_bytes(Encoding.Raw, PublicFormat.Raw)
    doc = {"profile": cm.PROFILE, "node_id": pub.hex(), "key_id": pub.hex(),
           "spki": base64.b64encode(cm.ED25519_SPKI + pub).decode(), "ask": {"endpoint": "ard:stage"},
           "answers_within": "PT1H", "history_cards": [],
           "lcap": {"policy_uri": uri or f"policies/{pub.hex()}.json", "policy_digest": hashlib.sha256(policy).hexdigest()}}
    sig = base64.urlsafe_b64encode(key.sign(cm.jcs(doc))).decode().rstrip("=")
    doc["sig"] = {"alg": "Ed25519", "canon": "jcs", "value": sig}
    return ard.commitment_octets(doc)


@pytest.fixture()
def sellers():
    """What each hosted seller serves, by URL, in its real shape (hosted/server.py base_pages)."""
    pages = {}
    for name, source in SOURCES.items():
        policy = json.dumps({"seller": name}).encode()
        octets = signed_commitment(policy)
        seller = {"label": {"alder": "Alder Print Co.", "kestrel": "Kestrel Print"}[name], "item": "200 badges",
                  "price_msat": 2000, "product": "badges-200", "catalog_url": "http://127.0.0.1:47481/catalog/x.json"}
        doc = json.loads(octets)
        pages[source + ard.WELL_KNOWN] = json.dumps(ard.manifest(name, seller, doc, source)).encode()
        pages[f"{source}/commitments/{name}.json"] = octets
        pages[f"{source}/commitments/{doc['lcap']['policy_uri']}"] = policy
    return pages


def built(pages, **kw):
    return listing.build(kw.get("origin", ORIGIN), kw.get("publisher", PUBLISHER), SOURCES, pages.__getitem__)


def test_the_tree_holds_the_sellers_own_bytes_under_public_names(sellers):
    files = built(sellers)
    assert files[".well-known/ard.json"] == files[".well-known/ai-catalog.json"]
    assert files["commitments/kestrelwick.json"] == sellers["https://kestrel.invalid/commitments/kestrel.json"]
    for name in ("aldermoss", "kestrelwick"):
        uri = json.loads(files[f"commitments/{name}.json"])["lcap"]["policy_uri"]
        assert f"commitments/{uri}" in files
    manifest = json.loads(files[".well-known/ard.json"])
    assert manifest["specVersion"] == "1.0"
    assert manifest["host"] == {"displayName": "Action State demo sellers (fictional)", "identifier": "did:web:demo.example.ai"}
    alder, kestrel = manifest["entries"]
    assert kestrel["identifier"] == "urn:air:demo.example.ai:print:kestrelwick"
    assert kestrel["displayName"] == "Kestrelwick Badge Works (fictional ARD demo seller)"
    assert alder["displayName"] == "Aldermoss Badge Works (fictional ARD demo seller)"
    assert alder["description"] == "Fictional demo seller of conference badges; nothing is for sale. Sample history, simulated payment"
    assert 2 <= len(alder["representativeQueries"]) <= 5
    assert alder["x-demo-offer"] == {"item": "200 badges", "price_msat": 2000, "currency": "msat"}
    text = files[".well-known/ard.json"].decode()
    assert "Kestrel Print" not in text and "Alder Print" not in text and ".test" not in text and "127.0.0.1" not in text and "yzhang" not in text


def test_the_buyers_lookup_accepts_the_tree(sellers, monkeypatch):
    files = built(sellers)
    entries = json.loads(files[".well-known/ard.json"])["entries"]
    monkeypatch.setattr(ard, "search", lambda url, text: {"results": entries})
    monkeypatch.setattr(ard, "_fetch", lambda url, body=None: files[url.removeprefix(ORIGIN + "/")])
    found = ard.lookup("https://registry.invalid/search", {PUBLISHER: ORIGIN}, "conference badges print")
    assert [(f["id"], f.get("problem")) for f in found] == [("aldermoss", None), ("kestrelwick", None)]


@pytest.mark.parametrize("origin,publisher", [
    ("http://demo.example.ai", "demo.example.ai"), ("https://demo.example.ai/x", "demo.example.ai"),
    ("https://127.0.0.1", "127.0.0.1"), ("https://demo.example.ai", "alder.test"),
    ("https://demo.example.ai", "other.ai"), ("https://notexample.ai", "example.ai"),
    ("https://demo.example.ai:8443", "demo.example.ai")])
def test_a_publisher_or_origin_that_is_not_the_sites_own_is_refused(sellers, origin, publisher):
    with pytest.raises(listing.ListingError):
        built(sellers, origin=origin, publisher=publisher)


def test_the_publisher_may_be_the_parent_domain(sellers):
    files = built(sellers, publisher="example.ai")
    assert b"urn:air:example.ai:print:aldermoss" in files[".well-known/ard.json"]
    assert json.loads(files[".well-known/ard.json"])["host"]["identifier"] == "did:web:example.ai"


@pytest.mark.parametrize("page", ["commitments/alder.json", "policy", ard.WELL_KNOWN.lstrip("/")])
def test_a_seller_page_that_does_not_check_out_is_refused(sellers, page):
    if page == "policy":
        url = next(u for u in sellers if u.startswith("https://alder.invalid/commitments/policies/"))
    else:
        url = f"https://alder.invalid/{page}"
    sellers[url] = b'{"entries": []}'
    with pytest.raises(listing.ListingError):
        built(sellers)


def test_a_commitment_signed_by_no_one_is_refused(sellers):
    url = "https://alder.invalid/commitments/alder.json"
    doc = json.loads(sellers[url])
    doc["answers_within"] = "PT2H"  # changed after signing
    sellers[url] = ard.commitment_octets(doc)
    entry = json.loads(sellers["https://alder.invalid" + ard.WELL_KNOWN])
    entry["entries"][0]["trustManifest"]["attestations"][0]["digest"] = "sha256:" + hashlib.sha256(sellers[url]).hexdigest()
    sellers["https://alder.invalid" + ard.WELL_KNOWN] = json.dumps(entry).encode()
    with pytest.raises(listing.ListingError, match="does not verify"):
        built(sellers)


def test_write_refuses_a_used_directory_and_check_names_stale_files(sellers, tmp_path):
    out = tmp_path / "tree"
    listing.write(built(sellers), out)
    with pytest.raises(listing.ListingError):
        listing.write(built(sellers), out)
    assert listing.stale(out, SOURCES, sellers.__getitem__) == []
    (out / "commitments" / "kestrelwick.json").write_bytes(b"old")
    assert listing.stale(out, SOURCES, sellers.__getitem__) == ["commitments/kestrelwick.json"]


def test_two_sellers_naming_one_policy_address_with_different_policies_are_refused(sellers):
    for name, source in SOURCES.items():
        uri = "policies/" + "0" * 64 + ".json"
        policy = json.dumps({"seller": name}).encode()
        octets = signed_commitment(policy, uri)
        sellers[f"{source}/commitments/{name}.json"] = octets
        sellers[f"{source}/commitments/{uri}"] = policy
        entry = json.loads(sellers[source + ard.WELL_KNOWN])
        entry["entries"][0]["trustManifest"]["attestations"][0]["digest"] = "sha256:" + hashlib.sha256(octets).hexdigest()
        sellers[source + ard.WELL_KNOWN] = json.dumps(entry).encode()
    with pytest.raises(listing.ListingError, match="different policy"):
        built(sellers)


def test_a_sellers_own_catalog_names_it_as_host(sellers):
    own = json.loads(sellers["https://kestrel.invalid" + ard.WELL_KNOWN])
    assert own["host"] == {"displayName": "Kestrel Print", "identifier": "did:web:kestrel.test"}
