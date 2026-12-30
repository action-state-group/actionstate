# SPDX-License-Identifier: Apache-2.0
"""The UCP payload view (``python -m ucp.show``, RUNBOOK-UCP "See the UCP payloads"): each subcommand prints the payload a
seller's endpoint serves to Maya's key, read only, and the unsigned or wrong-key reader is refused."""
from __future__ import annotations

import base64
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
    assert out["effect"]["type"] == "commerce.deal" and out["effect"]["external_ref"] == deal and out["signature"]


def test_order_is_read_through_the_records_order_id(placed):
    deal, _ = placed
    out = json.loads(show.show("order", "kestrel", deal))
    assert out["id"].startswith("ord_") and out["checkout_id"] == "chk_" + deal[5:]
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
    with pytest.raises(SystemExit, match="deal-<12 to 32 hex>"):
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
    from agent_action_capsule.canonical import compute_capsule_id
    deal, _ = placed
    assert show.main(["record", "kestrel", deal]) == 0
    printed = capsys.readouterr().out
    order = json.loads(show.show("order", "kestrel", deal))
    assert compute_capsule_id(json.loads(printed)) == order["org.agentactioncapsule.shopping.evidence_link"]["deal"]["digest"]


def assert_no_key_material(printed: str) -> None:
    """No private key in the print: not the buyer's seed in either spelling, no JWK private member, no PEM block. The
    words "seed" or "private" are not searched for: the public keys printed are random base64url and can spell them
    (actionstate#3772)."""
    seed = bytes.fromhex(_seed_hex(BUYER))
    assert seed.hex() not in printed.lower()
    assert base64.urlsafe_b64encode(seed).decode().rstrip("=") not in printed
    assert base64.b64encode(seed).decode().rstrip("=") not in printed
    assert not re.search(r'"d"\s*:', printed)
    assert "-----BEGIN" not in printed  # a PEM block; base64url has no run of hyphens a key would draw by chance


@pytest.mark.parametrize("leak", [_seed_hex(BUYER), '{"d": "x"}', "-----BEGIN PRIVATE KEY-----",
                                  base64.urlsafe_b64encode(bytes.fromhex(_seed_hex(BUYER))).decode().rstrip("=")])
def test_the_key_material_check_finds_each_spelling(leak):
    with pytest.raises(AssertionError):
        assert_no_key_material(f"=== U4 {leak}")


def test_a_public_key_that_spells_seed_is_no_key_material():
    assert_no_key_material('"x": "puee0seedYGWaoqdFJkJwUmrXtOostPnYDP44qc-2bU", "kind": "private-sale", "y": "aBEGINz"')


def test_steps_prints_what_the_buyer_sent_and_got_for_find_and_buy(placed, capsys):
    from ucp import exchange
    exchange.path().unlink(missing_ok=True)
    deal, eps = placed  # the order was placed before the log was cleared: place a second purchase through the demo to log it
    from test_ucp_demo import CARD, COMMIT, BUYER  # noqa: F401
    d = _demo(eps, [])
    f = next(x for x in d.find("badges") if x.offer.seller == "kestrel")
    d.buy(f, 1)
    assert show.main(["steps", "U2"]) == 0
    u2 = capsys.readouterr().out
    assert "=== U2 kestrel search_catalog" in u2 and '"query": "badges"' in u2 and "--- sent" in u2 and '"badges-200"' in u2
    assert not [ln for ln in u2.splitlines() if ln.startswith("=== U4")]
    assert show.main(["steps", "U4"]) == 0
    u4 = capsys.readouterr().out
    headers = [ln.split()[1:4] for ln in u4.splitlines() if ln.startswith("=== ")]
    assert headers == [["U4", "kestrel", "create_checkout"], ["U4", "kestrel", "ard_get"], ["U4", "kestrel", "ard_get"], ["U4", "kestrel", "ard_get"],
                       ["U4", "kestrel", "complete_checkout"], ["U4", "kestrel", "get_order"], ["U4", "kestrel", "ard_get"]]
    assert "checkout_mandate" in u4 and "org.agentactioncapsule.shopping.evidence_link" in u4 and "get_order" in u4
    assert "/records/deal-" in u4  # the record fetch
    assert_no_key_material(u4)
    assert not [ln for ln in u4.splitlines() if ln.startswith("=== U2")]


def test_steps_with_nothing_logged_says_where_it_looked(monkeypatch, tmp_path, capsys):
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    with pytest.raises(SystemExit, match="nothing logged yet"):
        show.main(["steps"])
    with pytest.raises(SystemExit, match="U1 .ARD search., U2 .find. or U4"):
        show.main(["steps", "U9"])


def test_a_log_that_cannot_be_written_does_not_stop_the_purchase(world, monkeypatch, tmp_path):
    eps, asked = world
    blocked = tmp_path / "file"
    blocked.write_text("x")
    monkeypatch.setenv("ARD_HOME", str(blocked))  # maya/ cannot be made under a file
    d = _demo(eps, asked)
    assert d.buy(next(f for f in d.find("badges") if f.offer.seller == "kestrel"), 1).order.ok


def test_steps_u1_shows_the_registry_search_and_the_sellers_own_page_as_fetched(tmp_path, monkeypatch, capsys):
    """U1: ard._fetch (the buyer's every ARD read) logs the POST /search and the GET of a seller's page, request and response."""
    import threading
    from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

    import ard

    class H(BaseHTTPRequestHandler):
        def log_message(self, *a):
            pass

        def do_POST(self):
            self.rfile.read(int(self.headers["Content-Length"]))
            self._send(b'{"results": [{"identifier": "urn:air:alder.example:x:badges"}]}')

        def do_GET(self):
            self._send(b'{"entries": []}')

        def _send(self, b):
            self.send_response(200)
            self.send_header("Content-Length", str(len(b)))
            self.end_headers()
            self.wfile.write(b)

    srv = ThreadingHTTPServer(("127.0.0.1", 0), H)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv("ARD_ROLE", "maya")
    base = f"http://127.0.0.1:{srv.server_address[1]}"
    try:
        ard.search(base + "/search", "conference badges")
        ard._fetch(base + "/.well-known/ard.json")
    finally:
        srv.shutdown()
    assert show.main(["steps", "U1"]) == 0
    out = capsys.readouterr().out
    assert "=== U1" in out and "POST /search" in out and '"text": "conference badges"' in out and "urn:air:alder.example" in out
    assert "GET /.well-known/ard.json" in out and '"entries": []' in out
    monkeypatch.setenv("ARD_ROLE", "alder")  # a seller's process writes nothing
    before = (tmp_path / "maya" / "ucp-exchanges.jsonl").read_text()
    srv2 = ThreadingHTTPServer(("127.0.0.1", 0), H)
    threading.Thread(target=srv2.serve_forever, daemon=True).start()
    try:
        ard._fetch(f"http://127.0.0.1:{srv2.server_address[1]}/x")
    finally:
        srv2.shutdown()
    assert (tmp_path / "maya" / "ucp-exchanges.jsonl").read_text() == before


def test_a_second_find_is_its_own_run_and_steps_shows_only_the_latest(placed, capsys):
    from ucp import exchange
    deal, eps = placed
    exchange.path().unlink(missing_ok=True)
    d = _demo(eps, [])
    d.find("badges")
    d.find("badges")
    assert show.main(["steps", "U2"]) == 0
    out = capsys.readouterr().out
    assert len([ln for ln in out.splitlines() if ln.startswith("=== U2")]) == len(eps)  # one search per seller, the second find's only


def test_a_cut_short_log_line_does_not_hide_the_steps_before_it(tmp_path, monkeypatch, capsys):
    from ucp import exchange
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    exchange.new_run("U2")
    exchange.log("U2", "kestrel", "search_catalog", {"q": 1}, {"ok": True})
    with exchange.path().open("a") as f:
        f.write('{"step": "U4", "seller": "kes')  # a write cut short
    assert show.main(["steps", "U2"]) == 0 and "search_catalog" in capsys.readouterr().out
    assert [r["tool"] for r in exchange.read()] == ["search_catalog"]


def test_logging_never_changes_an_ard_read(tmp_path, monkeypatch):
    """A response too deep for the JSON reader is logged as text, not raised (the digest check that follows must see the bytes)."""
    from ucp import exchange
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    deep = b"[" * 20000 + b"]" * 20000
    real = json.loads

    def refusing(text, *args, **kwargs):
        # How deep a reader goes differs by Python version (3.15 reads these), so the refusal is made here.
        if text.startswith("[[["):
            raise RecursionError("too deep")
        return real(text, *args, **kwargs)

    with monkeypatch.context() as patched:
        patched.setattr(exchange.json, "loads", refusing)
        exchange.fetched("http://127.0.0.1:1/x", None, deep, None)  # no exception
    assert exchange.read()[0]["response"].startswith("[[[")


def test_a_demo_run_logs_to_the_runs_own_home(monkeypatch, tmp_path):
    monkeypatch.delenv("ARD_HOME", raising=False)
    import demo
    src = open(demo.__file__).read()
    assert 'os.environ["ARD_HOME"] = str(home)' in src.split("def cmd_run")[1].split("def ")[0]


def test_steps_cuts_long_strings_unless_full(tmp_path, monkeypatch, capsys):
    from ucp import exchange
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    long = "A" * 200
    exchange.new_run("U1")
    exchange.log("U1", "alder", "GET /x", {"url": "http://h/x", "keys": ["k" * 81, "short"]}, {"checkpoint": long, "n": 7, "ok": "fine"})
    assert show.main(["steps", "U1"]) == 0
    cut = capsys.readouterr().out
    assert long not in cut and "A" * 60 + "…(200 chars)" in cut and "k" * 60 + "…(81 chars)" in cut
    assert '"n": 7' in cut and '"ok": "fine"' in cut and '"short"' in cut and '"checkpoint"' in cut
    for argv in (["steps", "U1", "--full"], ["steps", "--full", "U1"], ["steps", "--full"]):
        assert show.main(argv) == 0
        assert long in capsys.readouterr().out
    assert show.shorten("x" * 80) == "x" * 80  # exactly the limit is kept
    assert show.main(["steps", "U1", "U2"]) == 2  # more than a step and --full: usage


@pytest.mark.parametrize("what", ["checkout", "order"])
def test_a_record_served_for_another_deal_is_not_followed(placed, monkeypatch, what):
    deal, _ = placed
    other = json.dumps({"deal_id": "deal-ffffffffffffffff", "checkout_id": "chk_ffffffffffff", "order_id": "ord_x"})
    monkeypatch.setattr(show.client, "signed_ard", lambda url, private: (lambda path: other))
    with pytest.raises(SystemExit, match="is for deal-ffffffffffffffff"):
        show.show(what, "kestrel", deal)


@pytest.mark.parametrize("what", ["checkout", "order"])
def test_a_checkout_or_order_of_another_deal_behind_a_matching_record_is_not_shown(placed, monkeypatch, what):
    """The record names this deal but points at another deal's checkout and order: the answer's own deal id is held to the deal asked."""
    deal, _ = placed
    rec = json.loads(show.show("record", "kestrel", deal))
    real_call = show.client.signed_caller

    def caller(url, private):
        call = real_call(url, private)

        def swapped(tool, args):
            got = call(tool, args)
            if isinstance(got, dict):
                got = {**got, show.EVIDENCE: {**(got.get(show.EVIDENCE) or {}), "deal_id": "deal-ffffffffffffffff"}}
            return got
        return swapped
    monkeypatch.setattr(show.client, "signed_caller", caller)
    with pytest.raises(SystemExit, match="not showing it"):
        show.show(what, "kestrel", deal)
    assert rec["effect"]["external_ref"] == deal


def test_the_ucp_runbook_says_what_the_evidence_link_names_and_that_its_addresses_are_not_pages():
    """actionstate#2175: the link names capsules; the local demo serves HTTP, so the walkthrough says the https address is
    a name read through ``ard_get``, never a page to open."""
    from pathlib import Path
    text = (Path(__file__).resolve().parents[1] / "RUNBOOK-UCP.md").read_text()
    part = text[text.index("### See the UCP payloads"):]
    assert "`commerce.terms`" in part and "`commerce.deal`" in part and "`commerce.order_entry`" in part
    assert "it is not a page to open" in part
