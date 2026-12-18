# SPDX-License-Identifier: Apache-2.0
"""The UCP payload view (``python -m ucp.show``, RUNBOOK-UCP "See the UCP payloads"): each subcommand prints the payload a
seller's endpoint serves to Maya's key, read only, and the unsigned or wrong-key reader is refused."""
from __future__ import annotations

import json
import re

import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

import reset
from ucp import show
from test_ucp_demo import BUYER, world, _demo  # noqa: F401 - the real signed endpoints and the demo over them

OTHER = Ed25519PrivateKey.from_private_bytes(bytes([9]) * 32)


def _seed_hex(private) -> str:
    from cryptography.hazmat.primitives import serialization as s
    return private.private_bytes(s.Encoding.Raw, s.PrivateFormat.Raw, s.NoEncryption()).hex()


@pytest.fixture()
def placed(world, monkeypatch, tmp_path):
    """An order placed on kestrel, and the view pointed at the test endpoints with Maya's key in a demo home."""
    eps, asked = world
    d = _demo(eps, asked)
    got = d.buy(next(f for f in d.find("badges") if f.offer.seller == "kestrel"), 2)
    deal = re.search(r"deal-[0-9a-f]{12}", " ".join(got.lines)).group(0)
    seed = tmp_path / "home" / "maya" / "deal" / "signing.seed"
    seed.parent.mkdir(parents=True)
    seed.write_text(_seed_hex(BUYER))
    monkeypatch.setenv("ARD_HOME", str(tmp_path / "home"))
    monkeypatch.setattr(show, "url_of", lambda seller: eps[seller].url)
    return deal, eps


def test_profile_names_the_evidence_link_and_ap2_mandate_capabilities(placed):
    out = json.loads(show.show("profile", "kestrel"))
    caps = out["ucp"]["capabilities"]
    assert "org.agentactioncapsule.shopping.evidence_link" in caps and "dev.ucp.common.payment.ap2_mandate" in caps


def test_search_prints_the_sellers_own_catalog_answer(placed):
    out = json.loads(show.show("search", "kestrel", "badges"))
    assert [p["id"] for p in out["products"]] == ["badges-200"]


def test_checkout_prints_the_evidence_link_and_the_sellers_authorization(placed):
    deal, _ = placed
    out = json.loads(show.show("checkout", "kestrel", deal))
    link = out["org.agentactioncapsule.shopping.evidence_link"]
    assert link["deal_id"] == deal and len(link["terms"]["digest"]) == 64 and link["buyer_card"]["form"].startswith("standard_history/")
    assert out["id"] == "chk_" + deal[5:] and out["status"] == "completed" and "merchant_authorization" in out["ap2"]
    assert "checkout_mandate" not in json.dumps(out)  # the buyer's mandate is the seller's input, never served back


def test_record_prints_the_sellers_signed_order_record(placed):
    deal, _ = placed
    out = json.loads(show.show("record", "kestrel", deal))
    assert out["record"]["deal_id"] == deal and out["record"]["total"] == 40000 and out["signature"]


def test_order_is_read_through_the_records_order_id(placed):
    deal, _ = placed
    rec = json.loads(show.show("record", "kestrel", deal))["record"]
    out = json.loads(show.show("order", "kestrel", deal))
    assert out["id"] == rec["order_id"] and out["checkout_id"] == rec["checkout_id"]
    assert out["org.agentactioncapsule.shopping.evidence_link"]["deal_id"] == deal


def test_another_key_reads_neither_the_record_nor_the_checkout(placed, tmp_path, monkeypatch):
    deal, _ = placed
    (tmp_path / "home" / "maya" / "deal" / "signing.seed").write_text(_seed_hex(OTHER))
    with pytest.raises(Exception, match="no such page"):
        show.show("record", "kestrel", deal)
    got = show.show("checkout", "kestrel", deal)  # a checkout it did not open is answered as an error, never as the checkout
    assert json.loads(got)["messages"][0]["code"] == "not_found" and "no such checkout" in got
    assert "merchant_authorization" not in got and "evidence_link" not in got


@pytest.mark.parametrize("what", ["record", "checkout", "order"])
@pytest.mark.parametrize("bad", [None, "", "deal-1", "chk_8040eb0a9674", "deal-8040eb0a9674/../x"])
def test_a_deal_subcommand_needs_a_deal_id(what, bad):
    with pytest.raises(SystemExit, match="deal-<12 hex>"):
        show.show(what, "kestrel", bad)


def test_main_names_its_usage_and_an_unknown_seller(capsys):
    assert show.main([]) == 2 and "python -m ucp.show profile" in capsys.readouterr().err
    with pytest.raises(SystemExit, match="no such seller"):
        show.url_of("nobody")


def test_url_of_is_the_stage_port_plus_the_sellers_offset(monkeypatch):
    monkeypatch.setenv("ARD_STAGE_PORT", "47481")
    assert show.url_of("kestrel") == f"http://127.0.0.1:{47481 + reset.MCP_PORT_OFFSETS['kestrel']}/mcp"
    assert show.url_of("alder").endswith(":47501/mcp") and show.url_of("kestrel").endswith(":47502/mcp")


def test_key_without_a_demo_home_says_where_it_looked(monkeypatch, tmp_path):
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    with pytest.raises(SystemExit, match="no deal key at"):
        show.key()


def test_main_prints_the_record_exactly_so_its_digest_is_the_one_the_order_names(placed, capsys):
    import hashlib
    deal, _ = placed
    assert show.main(["record", "kestrel", deal]) == 0
    printed = capsys.readouterr().out
    order = json.loads(show.show("order", "kestrel", deal))
    assert hashlib.sha256(printed.encode()).hexdigest() == order["org.agentactioncapsule.shopping.evidence_link"]["deal"]["digest"]
