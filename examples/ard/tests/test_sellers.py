# SPDX-License-Identifier: Apache-2.0
"""Each seller's own file (#299): what it discloses and what it offers are read from ``sellers/<name>.yaml``, and the
signed disclosure policy its commitment's ``lcap.policy_uri`` names is served where that URI points."""
from __future__ import annotations

import base64
import hashlib
import json
import os
import shutil
import sys
import urllib.error
import urllib.parse
import urllib.request

import pytest
import rfc8785
import yaml
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey

import ard
import cast
import commitment as cm
from discovery import Discovery

sys.path.insert(0, str(cast.PACKS_DIR.parent / "compiler"))
import disclosure_pack  # noqa: E402

pytestmark = pytest.mark.usefixtures("schedule_due")


needs_ctl = pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal")


def test_each_seller_file_holds_the_terms_the_code_used_to_fix():
    for name, price in (("alder", 2000), ("kestrel", 1000)):
        s = cast.SELLERS[name]
        assert s["price_msat"] == price and s["item"] == "200 conference badges, delivered by Friday"
        assert s["discloses"] == {"pack": "ard-demo-disclosure", "subjects": ["checkpoints"],
                                  "derivations": ["standard_history/6"], "human_gated": False, "answers_within": "PT1H"}
        assert s["policy"]["profile"] == "disclosure-pack/0"
    assert cast.SELLERS["kestrel"]["shipped"] == "150 of 200 badges"  # the run's story stays in the code, not the file


def test_each_seller_file_says_it_holds_placeholders_and_only_disclosure_terms_and_the_offer():
    for name in cast.SHIPS:
        text = (cast.SELLERS_DIR / f"{name}.yaml").read_text()
        assert text.startswith("# Demo placeholders:")
        assert "Disclosure terms and the offer only" in text


GOOD_FILE = ("label: X\noffer: {product: p}\nterms_pack: ard-demo-deal-terms\n"
             "discloses: {pack: ard-demo-disclosure, subjects: [checkpoints], derivations: [standard_history/6], "
             "human_gated: false, answers_within: PT1H}\n")


@pytest.mark.parametrize("was,now", [
    ("subjects: [checkpoints]", "subjects: []"),
    ("pack: ard-demo-disclosure, ", ""),
    ("pack: ard-demo-disclosure", "pack: ard-demo-deal-terms"),
    ("human_gated: false", "human_gated: 'no'"),
    ("{product: p}", "{product: p, discount: 1}"),
    ("{product: p}", "{item: x, price_msat: 5}"),
    ("terms_pack: ard-demo-deal-terms\n", ""),
    ("label: X\n", "label: X\nextra: 1\n"),
    (GOOD_FILE, "just text\n"),
])
def test_a_seller_file_with_a_wrong_or_extra_member_is_refused(tmp_path, monkeypatch, was, now):
    monkeypatch.setattr(cast, "SELLERS_DIR", tmp_path)
    products = {"x": {"p": {"title": "t", "price_msat": 1}}}
    (tmp_path / "x.yaml").write_text(GOOD_FILE)
    assert cast.seller_file("x", products)["item"] == "t"
    assert was in GOOD_FILE
    (tmp_path / "x.yaml").write_text(GOOD_FILE.replace(was, now))
    with pytest.raises(ValueError, match="needs label, offer|not a valid disclosure pack source|cannot read"):
        cast.seller_file("x", products)


def test_an_edited_seller_file_is_what_the_sellers_own_entry_lists(tmp_path, monkeypatch):
    (tmp_path / "alder.yaml").write_text(
        "label: Aldermoss Badge Works\noffer: {product: lanyards-300}\nterms_pack: ard-demo-deal-terms\n"
        "discloses: {pack: ard-demo-disclosure, subjects: [checkpoints], derivations: [standard_history/6], human_gated: true, answers_within: PT2H}\n")
    monkeypatch.setattr(cast, "SELLERS_DIR", tmp_path)
    alder = cast.seller_file("alder", {"alder": {"lanyards-300": {"title": "300 lanyards", "price_msat": 1500}}})
    assert (alder["product"], alder["item"], alder["price_msat"]) == ("lanyards-300", "300 lanyards", 1500)
    assert alder["discloses"] == {"pack": "ard-demo-disclosure", "subjects": ["checkpoints"], "derivations": ["standard_history/6"],
                                  "human_gated": True, "answers_within": "PT2H"}
    monkeypatch.setattr(cm, "verify", lambda doc: None)
    d = Discovery({"alder": alder}, lambda n: {"key_id": "k", "profile": cm.PROFILE})
    try:
        with urllib.request.urlopen(d.sellers["alder"].origin + ard.WELL_KNOWN) as r:
            (e,) = json.loads(r.read())["entries"]
    finally:
        d.close()
    assert e["x-demo-offer"] == {"item": "300 lanyards", "price_msat": 1500, "currency": "msat"}


def test_a_deal_names_the_item_the_chosen_sellers_file_lists(monkeypatch):
    import buyer

    monkeypatch.setitem(cast.SELLERS, "kestrel", {**cast.SELLERS["kestrel"], "item": "300 lanyards"})
    seen = []

    class Maya:
        def check(self, deal_id, action, item, *a, **kw):
            seen.append(item)
            return {}

    buyer.check_payment(Maya(), buyer.Deal("deal-1", "kestrel", "k", 1000, "o", "simulated"), "ref")
    assert seen == ["300 lanyards"]


def test_the_policy_uri_resolves_against_the_commitment_url_on_the_sellers_own_origin(monkeypatch):
    monkeypatch.setattr(cm, "verify", lambda doc: None)
    node = "ab" * 32
    docs = {n: {"key_id": f"{n}-key", "profile": cm.PROFILE, "lcap": {"policy_uri": f"policies/{node}.json"}}
            for n in cast.SHIPS}
    served = {f"policies/{node}.json": b'{"profile":"disclosure-policy/0"}\n'}
    d = Discovery({n: cast.SELLERS[n] for n in cast.SHIPS}, docs.get, policy=served.get)
    try:
        url = d.sellers["alder"].origin + "/commitments/alder.json"
        with urllib.request.urlopen(urllib.parse.urljoin(url, docs["alder"]["lcap"]["policy_uri"])) as r:
            assert r.read() == served[f"policies/{node}.json"]
        with pytest.raises(urllib.error.HTTPError):  # only the URI the commitment names
            urllib.request.urlopen(d.sellers["alder"].origin + f"/commitments/policies/{'cd' * 32}.json")
    finally:
        d.close()


def test_the_stage_serves_only_a_policy_file_under_its_commitments(tmp_path):
    import stage

    st = stage.Stage.__new__(stage.Stage)
    st.dir = tmp_path
    (tmp_path / "commitments" / "policies").mkdir(parents=True)
    (tmp_path / "commitments" / "policies" / f"{'ab' * 32}.json").write_bytes(b"policy")
    (tmp_path / "secret.json").write_bytes(b"secret")
    assert st.policy(f"policies/{'ab' * 32}.json") == b"policy"
    assert st.policy("../secret.json") is None and st.policy("policies/../../secret.json") is None
    assert st.policy(f"policies/{'cd' * 32}.json") is None


@needs_ctl
def test_a_changed_seller_file_changes_the_signed_commitment_the_entry_and_the_served_policy(tmp_path, monkeypatch):
    import flow
    import party as pt
    import stage

    alder = {**cast.SELLERS["alder"], "price_msat": 1500,
             "discloses": {"subjects": ["checkpoints"], "derivations": ["standard_history/6"], "human_gated": True,
                           "answers_within": "PT2H"}}
    monkeypatch.setitem(cast.SELLERS, "alder", alder)
    monkeypatch.setattr(flow, "SELLERS", cast.SELLERS)
    pt.Party(tmp_path, "alder").create("node", neutral=True, witness=False)
    agent = flow.SellerAgent(tmp_path, "alder", start=False)
    doc = json.loads((flow.stage_dir(tmp_path) / "commitments" / "alder.json").read_bytes())
    assert doc["key_id"] == agent.party.key_id
    assert doc["answers"] == {"subjects": ["checkpoints"], "derivations": ["standard_history/6"]}
    assert doc["human_gated"] is True and doc["answers_within"] == "PT2H"
    cm.verify(doc)
    assert ard.entry("alder", alder, doc, "http://x")["x-demo-offer"]["price_msat"] == 1500

    st = stage.Stage.__new__(stage.Stage)
    st.dir = flow.stage_dir(tmp_path)
    d = Discovery({"alder": alder}, lambda n: doc if n == "alder" else None, policy=st.policy)
    try:
        url = d.sellers["alder"].origin + "/commitments/alder.json"
        with urllib.request.urlopen(urllib.parse.urljoin(url, doc["lcap"]["policy_uri"])) as r:
            policy = r.read()
    finally:
        d.close()
    assert hashlib.sha256(policy).hexdigest() == doc["lcap"]["policy_digest"]
    assert json.loads(policy)["key_id"] == doc["key_id"]


def test_a_seller_offers_only_a_product_the_catalog_lists_for_it(tmp_path, monkeypatch):
    # evidencebook-skills#382: the offer's title and price are the catalog stand-in's, by the product id the file names
    (tmp_path / "alder.yaml").write_text(
        "label: Aldermoss Badge Works\noffer: {product: mugs}\nterms_pack: ard-demo-deal-terms\n"
        "discloses: {pack: ard-demo-disclosure, subjects: [checkpoints], derivations: [standard_history/6], human_gated: true, answers_within: PT2H}\n")
    monkeypatch.setattr(cast, "SELLERS_DIR", tmp_path)
    with pytest.raises(ValueError, match="does not list for alder"):
        cast.seller_file("alder", {"alder": {"badges-200": {"title": "t", "price_msat": 1}}})
    with pytest.raises(ValueError, match="does not list for alder"):  # another seller's product is not this one's
        cast.seller_file("alder", {"kestrel": {"mugs": {"title": "t", "price_msat": 1}}})


@pytest.mark.parametrize("body", [
    "products: {alder: {badges-200: {title: t, price_msat: 0}}}\n",
    "products: {alder: {badges-200: {title: '', price_msat: 5}}}\n",
    "products: {alder: {badges-200: {title: t, price_msat: 5, discount: 1}}}\n",
    "products: {alder: {}}\n",
    "products: {alder: {badges_200: {title: t, price_msat: 5}}}\n",  # not an id the stage's route serves
    "products: {}\nextra: 1\n",
    "just text\n",
])
def test_a_catalog_with_a_wrong_or_extra_member_is_refused(tmp_path, body):
    (tmp_path / "catalog.yaml").write_text(body)
    with pytest.raises(ValueError, match="needs products"):
        cast.catalog(tmp_path / "catalog.yaml")


def test_the_shipped_catalog_lists_each_sellers_offer():
    assert {n: (s["product"], s["price_msat"]) for n, s in cast.SELLERS.items()} == {
        "alder": ("badges-200", 2000), "kestrel": ("badges-200", 1000)}


def _write_pack(folder, source: dict) -> None:
    """The pack folder as the compiler leaves it: the source and its compiled member."""
    (folder / "compiled").mkdir(parents=True, exist_ok=True)
    (folder / "pack-source.yaml").write_text(yaml.safe_dump(source))
    assert disclosure_pack.validate_disclosure(source) == []
    (folder / "compiled" / "compiled.json").write_bytes(disclosure_pack.compiled_bytes(source))


def _signed_by(doc: dict) -> None:
    """The signature checked with RFC 8785 and the key the file names, not with the signer's own canonicalization."""
    body = {k: v for k, v in doc.items() if k != "sig"}
    sig = base64.urlsafe_b64decode(doc["sig"]["value"] + "=" * (-len(doc["sig"]["value"]) % 4))
    Ed25519PublicKey.from_public_bytes(bytes.fromhex(doc["key_id"])).verify(sig, rfc8785.dumps(body))


@needs_ctl
def test_a_changed_pack_setting_changes_both_sellers_signed_policies(tmp_path, monkeypatch):
    # evidencebook-skills#949: the source is recompiled, and what each seller signs and serves follows it
    import flow
    import party as pt

    packs = tmp_path / "packs"
    shutil.copytree(cast.PACKS_DIR / "ard-demo-deal-terms", packs / "ard-demo-deal-terms")
    source = yaml.safe_load((cast.PACKS_DIR / "ard-demo-disclosure" / "pack-source.yaml").read_text())
    monkeypatch.setattr(cast, "PACKS_DIR", packs)
    signed = {}
    for asks in (3, 4):
        source["tiers"]["stranger"]["budget"]["asks"] = asks
        _write_pack(packs / "ard-demo-disclosure", source)
        sellers = {n: {**cast.SELLERS[n], **cast.seller_file(n)} for n in cast.SHIPS}
        monkeypatch.setattr(flow, "SELLERS", sellers)
        for name in cast.SHIPS:
            home = tmp_path / f"{name}-{asks}"
            pt.Party(home, name).create("node", neutral=True, witness=False)
            flow.SellerAgent(home, name, start=False)
            commitments = flow.stage_dir(home) / "commitments"
            doc = json.loads((commitments / f"{name}.json").read_bytes())
            raw = (commitments / doc["lcap"]["policy_uri"]).read_bytes()
            policy = json.loads(raw)
            assert hashlib.sha256(raw).hexdigest() == doc["lcap"]["policy_digest"]
            assert policy["key_id"] == doc["key_id"] and "full_history" not in doc["answers"]["subjects"]
            _signed_by(policy)
            _signed_by(doc)
            signed[name, asks] = policy["policy"]
    for name in cast.SHIPS:
        assert signed[name, 3]["tiers"]["stranger"]["budget"]["asks"] == 3
        assert signed[name, 4]["tiers"]["stranger"]["budget"]["asks"] == 4


def _edited(change):
    """The compiled file with its member changed, written as the compiler writes it."""
    def edit(text: str) -> str:
        member = json.loads(text)
        change(member)
        return json.dumps(member, indent=2) + "\n"
    return edit


@pytest.mark.parametrize("edit", [
    _edited(lambda m: m.__setitem__("judged", [{"id": "r"}])),
    _edited(lambda m: m["tiers"]["under_contract"].__setitem__("answers", ["range"])),
    _edited(lambda m: m["tiers"]["identified"].__setitem__("answers", ["a" * 64])),
    _edited(lambda m: m["tiers"].pop("identified")),
    _edited(lambda m: m["tiers"]["stranger"]["budget"].__setitem__("asks", 1000)),
    lambda t: t.replace('"placeholder": true', '"placeholder": 1', 1),  # equal in Python, not in JSON
    lambda t: t.replace('"asks": null', '"asks": 3.0', 1),
    lambda t: t + "\n",  # whitespace only
])
def test_an_edited_compiled_file_is_never_signed_and_the_refusal_says_how_to_rebuild_it(tmp_path, monkeypatch, edit):
    packs = tmp_path / "packs"
    shutil.copytree(cast.PACKS_DIR / "ard-demo-deal-terms", packs / "ard-demo-deal-terms")
    shutil.copytree(cast.PACKS_DIR / "ard-demo-disclosure", packs / "ard-demo-disclosure")
    compiled = packs / "ard-demo-disclosure" / "compiled" / "compiled.json"
    was = compiled.read_text()
    assert edit(was) != was
    compiled.write_text(edit(was))
    monkeypatch.setattr(cast, "PACKS_DIR", packs)
    with pytest.raises(ValueError, match="is not what its pack source compiles to. Rebuild it: python3 compiler/pack_compile.py"):
        cast.seller_file("alder")


def test_a_pack_that_answers_anyone_what_the_seller_does_not_list_is_refused(tmp_path, monkeypatch):
    packs = tmp_path / "packs"
    shutil.copytree(cast.PACKS_DIR / "ard-demo-deal-terms", packs / "ard-demo-deal-terms")
    source = yaml.safe_load((cast.PACKS_DIR / "ard-demo-disclosure" / "pack-source.yaml").read_text())
    source["tiers"]["stranger"]["answers"] = ["history_card/1"]
    _write_pack(packs / "ard-demo-disclosure", source)
    monkeypatch.setattr(cast, "PACKS_DIR", packs)
    with pytest.raises(ValueError, match="do not list"):
        cast.seller_file("alder")


def test_scenario_b_is_its_own_cast_and_a_stays_the_default():
    # evidencebook#1818: ARD_SCENARIO=b brings Becket, Brackwillow Desk Supply and Marlowick; without it the cast is scenario A's
    import subprocess
    import sys
    script = ("import cast; print(cast.SCENARIO, sorted(cast.SELLERS), cast.BUYER, cast.label(cast.BUYER), "
              "cast.SELLERS[sorted(cast.SELLERS)[0]]['item'])")
    here = os.path.dirname(os.path.abspath(cast.__file__))
    run = lambda env: subprocess.run([sys.executable, "-c", script], cwd=here, capture_output=True, text=True, check=True,
                                     env={**os.environ, **env}).stdout.split(" ", 4)
    assert run({"ARD_SCENARIO": "b"})[:4] == ["b", "['sparrow',", "'tallbrook']", "becket"]
    a = run({"ARD_SCENARIO": ""})
    assert a[0] == "a" and "alder" in a[1] and a[3] == "maya"


def test_scenario_b_takes_scenario_as_ports_and_lists_its_terms():
    # evidencebook#1818: a reset under ARD_SCENARIO=b frees Brackwillow Desk Supply's and Marlowick's ports, on A's offsets
    import subprocess
    import sys
    here = os.path.dirname(os.path.abspath(cast.__file__))
    out = subprocess.run([sys.executable, "-c", "import reset; print(sorted(reset.MCP_PORT_OFFSETS.items()))"], cwd=here,
                         capture_output=True, text=True, check=True, env={**os.environ, "ARD_SCENARIO": "b"}).stdout
    assert out.strip() == "[('sparrow', 21), ('tallbrook', 20)]"
    laptop = cast.listings_b()["sparrow"]["laptop-x1-used"]
    assert laptop["battery_min_pct"] == 85 and laptop["condition"] == "used"
    assert cast.catalog_b()["sparrow"]["laptop-x1-used"] == {"title": laptop["title"], "price_msat": laptop["price_msat"]}
