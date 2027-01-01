# SPDX-License-Identifier: Apache-2.0
"""The buyer side of the hosted sellers (evidencebook-skills#526): finding them at https hosts, reading their card through the
endpoint, the demo-seller wording, the refusal of a dispute, and the retry of a busy answer."""
import json
import os
from types import SimpleNamespace

import pytest

import dnsaid
import link
import screens
import wording


class Maya:
    name = "maya"


def _decision():
    return dnsaid.Decision("dns-aid", {"alder": "https://alder-svc.yzhang.io/mcp", "kestrel": "http://127.0.0.1:47502/mcp"},
                           dnsaid.Finding("yzhang.io", {"alder": {}, "kestrel": {}}), hosted={"alder"})


def test_the_finder_trusts_a_hosted_sellers_own_site_and_flags_it(tmp_path, monkeypatch):
    import ard
    import finder
    seen = {}
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    monkeypatch.setattr(link, "deal_key", lambda party: None)
    monkeypatch.setattr(finder.dnsaid, "discover", lambda ports: _decision())

    def lookup(endpoints, origins, get, catalog):
        seen["origins"] = origins
        return [{"id": "alder"}, {"id": "kestrel"}]
    monkeypatch.setattr(ard, "lookup_dns", lookup)
    f = finder.find(tmp_path, Maya())
    f.use()
    assert seen["origins"]["alder.test"] == "https://alder-svc.yzhang.io"  # the host its record names
    assert seen["origins"]["kestrel.test"].startswith("http://127.0.0.1:")  # a local seller keeps the stage's table
    assert [e["hosted"] for e in f.entries] == [True, False] and f.hosted == ("alder",)
    assert link.links["maya"].hosted("alder") and not link.links["maya"].hosted("kestrel")
    assert link.hosted("maya", "alder") and not link.hosted("maya", "kestrel") and not link.hosted("nobody", "alder")
    assert "demo sellers run by Action State" in f.lines[1] and "no money moves" in f.lines[1]


def test_a_hosted_listing_says_it_is_a_demo_seller_with_its_real_sample_count():
    item = {"id": "kestrel", "name": "Kestrelwick Badge Works", "entry": {"trustManifest": {"identity": "kestrel.test"}}, "hosted": True,
            "publisher": "kestrel.test", "checks": [], "via": "dns-aid"}
    line = [l for l in screens.listing_lines(item) if "demo seller:" in l]
    assert line == ["  demo seller: Demo seller run by Action State, not an independent business. Payment is simulated and no money "
                    "moves; its first 10 deals are sample history made before the guest run. After 100 guest deals it is replaced by a new demo seller "
                    "with fresh records, so a deal made here may no longer be on its card."]
    assert not any("demo seller:" in l for l in screens.listing_lines({**item, "hosted": False}))


def test_after_a_hosted_deal_the_guest_is_told_where_it_stands():
    import buyer
    plain = buyer.after_delivery("alder", "200 of 200 badges")
    hosted = buyer.after_delivery("alder", "200 of 200 badges", hosted=True)
    assert hosted.startswith(plain) and hosted.endswith(screens.HOSTED_AFTER_DEAL)
    assert f"so until then it counts as not final. {wording.HOSTED_CANNOT_DISPUTE}" in hosted  # #1106
    assert "may be replaced" in hosted and "nobody disputes" not in hosted


def test_a_dispute_against_a_hosted_seller_is_refused_in_plain_words(tmp_path, monkeypatch):
    import buyer
    import party as pt
    monkeypatch.setattr(link, "hosted", lambda me, seller: seller == "alder")
    deal = SimpleNamespace(me="maya", seller="alder", deal_id="deal-00000001")
    with pytest.raises(pt.Refused, match="The guest run does not include disputes: this is a demo seller."):
        buyer.dispute(tmp_path, Maya(), deal)


def test_a_hosted_card_is_read_through_the_endpoint_not_the_stage(tmp_path, monkeypatch):
    import flow
    import party as pt
    calls = []

    class Reader:
        def tmp(self, name):
            return str(tmp_path / name)
    with pytest.raises(pt.Refused, match="could not be read from its endpoint"):
        flow.fetch_card(tmp_path, Reader(), "alder", "k" * 64, lambda: calls.append(1) or (_ for _ in ()).throw(OSError("down")))
    assert calls == [1]
    with pytest.raises(pt.Refused, match="no History card|has published no"):  # no remote: today's stage folder, which has none
        flow.fetch_card(tmp_path, Reader(), "alder", "k" * 64)


def test_a_hosted_call_may_take_longer_than_a_local_one():
    assert link._timeout_for(("https://alder-svc.yzhang.io/mcp",)) == link.HOSTED_CALL_S > link.CALL_S
    assert link._timeout_for(("http://127.0.0.1:47501/mcp",)) == link.CALL_S


@pytest.mark.parametrize("answer,raises", [("REFUSED: busy, retry later", RuntimeError), ("REFUSED: not signed", "refused"),
                                           ("stored", None)])
def test_a_busy_answer_is_retried_not_a_refusal(monkeypatch, answer, raises):
    import asyncio
    pytest.importorskip("mcp")
    import mcp.client
    import mcp.client.streamable_http as sh
    import party as pt

    class FakeClient:
        def __init__(self, server):
            pass

        async def __aenter__(self):
            return self

        async def __aexit__(self, *a):
            return False

        async def call_tool(self, tool, args):
            return SimpleNamespace(content=[SimpleNamespace(text=answer)], is_error=False)
    monkeypatch.setattr(mcp.client, "Client", FakeClient)
    monkeypatch.setattr(sh, "streamable_http_client", lambda url, http_client=None: url)
    run = lambda: asyncio.run(link._call("http://127.0.0.1:1/mcp", "deal_put", {}, None))  # noqa: E731
    if raises is None:
        assert run() == "stored"
    elif raises == "refused":
        with pytest.raises(pt.Refused):
            run()
    else:
        with pytest.raises(RuntimeError):  # retried like an endpoint that is down; a Refused is never retried
            run()


def test_a_busy_page_read_is_retried_a_few_times_then_given_up(monkeypatch):
    calls = []

    def run(*a, **k):
        calls.append(1)
        if len(calls) < 3:
            raise RuntimeError("REFUSED: busy, retry later")
        return "{}"
    monkeypatch.setattr(link, "_run", run)
    monkeypatch.setattr(link.time, "sleep", lambda s: None)
    lk = link.SellerLink("/tmp", "maya", lambda s: "https://alder-svc.yzhang.io/mcp")
    assert lk.ard_get("alder", "/cards/alder.json") == b"{}" and len(calls) == 3
    calls.clear()
    monkeypatch.setattr(link, "_run", lambda *a, **k: calls.append(1) or (_ for _ in ()).throw(RuntimeError("REFUSED: busy, x")))
    with pytest.raises(RuntimeError):
        lk.ard_get("alder", "/cards/alder.json")
    assert len(calls) == link.ARD_GET_TRIES
    monkeypatch.setattr(link, "_run", lambda *a, **k: (_ for _ in ()).throw(RuntimeError("endpoint broke")))
    with pytest.raises(RuntimeError, match="endpoint broke"):
        lk.ard_get("alder", "/cards/alder.json")  # only a busy answer is waited out


def test_a_reopened_window_keeps_the_hosted_endpoints_discovery_verified(tmp_path, monkeypatch):
    import finder
    notes = []

    class Mayas:
        name = "maya"

        def note(self, kind, statement, **kw):
            notes.append({"kind": kind, "statement": statement})

        def notes(self, kind):
            return [n for n in notes if n["kind"] == kind]
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    monkeypatch.setenv("ARD_SELLERS", "hosted")  # a window opened again keeps the hosted endpoints only on the hosted path
    monkeypatch.setattr(link, "deal_key", lambda party: None)
    finder._remember(Mayas(), _decision())
    finder.attach(tmp_path, Mayas())  # a window opened again, with no new search
    assert link.links["maya"].endpoint("alder") == "https://alder-svc.yzhang.io/mcp" and link.links["maya"].hosted("alder")
    assert link.links["maya"].endpoint("kestrel").startswith("http://127.0.0.1:")  # a seller never discovered keeps the stage's
    import desktop_server as ds  # the reopened window still knows which of her deals is a guest's (#990)
    deals = [SimpleNamespace(deal_id="deal-a", seller="alder"), SimpleNamespace(deal_id="deal-k", seller="kestrel")]
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: SimpleNamespace(deals=deals))
    assert ds._guest("deal-a") and not ds._guest("deal-k")


def test_a_hosted_sellers_signed_line_says_whose_the_counts_are_once_it_shows_them():
    """#1056: while the card may hold samples the line says only that the counts are the seller's and what "not final
    yet" is; once the samples have left the window, it names them."""
    hidden = screens.signed_line("Aldermoss Badge Works", "alder", True, hosted=True, counted=True, samples="hidden")
    assert hidden.startswith(f"Signed by Aldermoss Badge Works and {screens.WITNESS_LINE} These are the seller's own counts. ")
    assert "sample deals" not in hidden and "guests' deals" not in hidden
    line = screens.signed_line("Aldermoss Badge Works", "alder", True, hosted=True, samples="aged")
    assert line.startswith("Signed by Aldermoss Badge Works and time-stamped") and "These are the seller's own counts." in line
    assert ("These counts are guests' deals with this demo seller, yours included once you have made one; "
            "the operator's 15 sample deals are older than the card's window.") in line  # computed from cast.SAMPLE_DEALS
    assert '"Not final yet" deals are still inside their 7-day dispute window.' in line
    other = screens.signed_line("Aldermoss Badge Works", "alder", True, hosted=True, samples="other")
    assert "sample deals" not in other and "guests' deals" not in other  # another deployment's seller: this demo knows neither
    assert other.endswith('"Not final yet" deals are still inside their 7-day dispute window.')
    assert screens.signed_line("Aldermoss Badge Works", "alder", True) == screens.signed_line("Aldermoss Badge Works", "alder", True, hosted=False)
    assert "guests' deals" not in screens.signed_line("Aldermoss Badge Works", "alder", True)  # the on-your-Mac card keeps its line


def test_a_hosted_sellers_card_line_says_mayas_deal_is_counted_once_she_has_one():
    """#693: once Maya has a deal with a hosted seller, its card line no longer reads as if her deal were not there yet."""
    before = screens.signed_line("Aldermoss Badge Works", "alder", True, hosted=True, samples="aged")
    after = screens.signed_line("Aldermoss Badge Works", "alder", True, hosted=True, own_deal=True, samples="aged")
    assert "yours included once you have made one" in before and "yours included once you have made one" not in after
    assert "yours included, each about a minute after the witness stamps it" in after
    assert '"Not final yet" deals are still inside their 7-day dispute window.' in after
    assert screens.signed_line("Aldermoss Badge Works", "alder", True, own_deal=True) == screens.signed_line("Aldermoss Badge Works", "alder", True)


def test_has_deal_with_counts_only_an_agreed_deal_with_that_seller_under_its_current_key(monkeypatch, tmp_path):
    import buyer
    deals = [buyer.Deal("d1", "alder", "key-old", 2000, "offer"), buyer.Deal("d2", "kestrel", "key-k", 1000, "offer"),
             buyer.Deal("d3", "alder", "key-new", 2000, "offer")]
    took = {"d1", "d2"}
    monkeypatch.setattr(buyer, "deals_from_notes", lambda maya: deals)
    monkeypatch.setattr(buyer, "agreed_deals", lambda maya, ds: [d for d in ds if d.deal_id in took])
    assert buyer.has_deal_with(None, "kestrel", "key-k")
    assert buyer.has_deal_with(None, "alder", "key-old")
    assert not buyer.has_deal_with(None, "alder", "key-new")  # the seller did not take it
    assert not buyer.has_deal_with(None, "alder", "key-replaced")  # a replaced seller: fresh records
    monkeypatch.setattr(buyer, "deals_from_notes", lambda maya: [])
    assert not buyer.has_deal_with(None, "alder", "key-old")


def test_demo_run_hosted_ends_at_the_completed_deal_without_a_traceback(monkeypatch, capsys, tmp_path):
    import demo
    import buyer
    calls = []

    class FakeScript:
        def __init__(self, home, rail, auto, real, hosted=False, dns=None):
            calls.append(("script", hosted))
            self.maya = object()
            self.ask = lambda q: True

        def discover(self): pass
        def pause(self, p): pass
        def assess(self, h): return {"kestrel": SimpleNamespace(price_msat=1000, verdict="GO"), "alder": SimpleNamespace(price_msat=2000, verdict="GO")}
        def buy(self, made, key): return SimpleNamespace(seller=key)
        def dispute(self, deal): raise AssertionError("a hosted run does not dispute")
        def close(self, wait=True): calls.append("closed")
    monkeypatch.setattr(demo, "Script", FakeScript)
    monkeypatch.setattr(demo.finder, "decide", lambda: None)  # the run's DNS lookup finds hosted sellers of the same build
    monkeypatch.setattr(demo.finder, "no_hosted_sellers", lambda d: None)
    monkeypatch.setattr(demo.finder, "hosted_build_problem", lambda d: None)
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setattr(demo.pt, "profile_exists", lambda home, name: True)
    monkeypatch.setattr(demo.pay, "from_env", lambda rail: None)
    monkeypatch.setattr(buyer, "confirm_by_question", lambda *a, **k: calls.append("confirm"))
    monkeypatch.setenv("ARD_SELLERS", "local")  # cmd_run sets it itself: setenv first so the test restores it (an unset variable would leak "hosted" into later tests)
    args = demo.parser().parse_args(["run", "--hosted", "--auto", "--home", str(tmp_path)])
    assert demo.cmd_run(args) == 0
    out = capsys.readouterr().out
    assert "The guest run does not include disputes: this is a demo seller. The demo run on your own computer does. This run ends here." in out
    assert "If you received it, you can say so" in out and "You ordered 200 badges." not in out  # hosted sellers ship in full (#693)
    assert ("script", True) in calls and "confirm" in calls and calls[-1] == "closed"
    assert os.environ["ARD_SELLERS"] == "hosted"


def test_hosted_sellers_left_in_the_shell_never_take_an_msat_run(monkeypatch, capsys, tmp_path):
    import demo
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setattr(demo.pt, "profile_exists", lambda home, name: True)
    monkeypatch.setattr(demo.pay, "from_env", lambda rail: (_ for _ in ()).throw(AssertionError("no rail is built")))
    monkeypatch.setenv("ARD_SELLERS", "hosted")  # left by an earlier run, with no --hosted
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    assert demo.cmd_run(demo.parser().parse_args(["run", "--rail", "fake", "--home", str(tmp_path)])) == 2
    assert "the hosted sellers take US dollars" in capsys.readouterr().out


def test_demo_run_hosted_refuses_a_real_rail_before_anything_starts(monkeypatch, capsys, tmp_path):
    import demo
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setattr(demo.pt, "profile_exists", lambda home, name: True)
    monkeypatch.setattr(demo, "Script", lambda *a, **k: (_ for _ in ()).throw(AssertionError("nothing starts")))
    monkeypatch.setattr(demo.pay, "from_env", lambda rail: (_ for _ in ()).throw(AssertionError("no rail is built")))
    for rail in ("local", "lightning", "fake"):  # the msat rails (#2133)
        args = demo.parser().parse_args(["run", "--hosted", "--rail", rail, "--home", str(tmp_path)])
        assert demo.cmd_run(args) == 2
    assert "the hosted sellers take US dollars" in capsys.readouterr().out


def test_a_hosted_script_keeps_the_stage_for_the_catalog_and_starts_no_seller(monkeypatch, tmp_path):
    import demo
    started = []
    monkeypatch.setattr(demo.stage, "Stage", lambda home: started.append("stage") or SimpleNamespace(close=lambda: None))
    monkeypatch.setattr(demo.flow, "SellerAgent", lambda home, n: started.append(("seller", n)))
    monkeypatch.setattr(demo.pt, "Party", lambda home, name: SimpleNamespace())
    monkeypatch.setattr(demo.finder, "attach", lambda home, maya: None)
    monkeypatch.setattr(demo.adj, "Adjudicator", lambda home: None)
    monkeypatch.setattr(demo.packs, "starting", lambda: None)
    demo.Script(tmp_path, None, True, False, hosted=True)
    assert started == ["stage"]
    started.clear()
    demo.Script(tmp_path, None, True, False)
    assert started[0] == "stage" and len(started) == 3  # the on-your-Mac path still starts both sellers


def test_a_hosted_listing_linking_the_default_stage_is_read_from_the_guests_own_stage(monkeypatch):
    import ard
    fetched = []
    monkeypatch.setattr(ard, "_fetch", lambda url: fetched.append(url) or json.dumps(
        {"seller": "alder", "product": "badges", "title": "badges", "price_msat": 2000}).encode())
    offer = {"product": "badges", "item": "badges", "price_msat": 2000, "catalog": f"{ard.DEFAULT_CATALOG_ORIGIN}/catalog/alder/badges.json"}
    own = "http://127.0.0.1:47881"
    item = {"id": "alder", "checks": []}
    assert ard._catalog_check(item, offer, own) is True
    assert fetched == [f"{own}/catalog/alder/badges.json"]  # the entry is read from this buyer's stage, never from the address the listing names
    for link in ("http://evil.example/catalog/alder/badges.json", "http://127.0.0.1:9999/catalog/alder/badges.json"):
        item = {"id": "alder", "checks": []}
        assert ard._catalog_check(item, {**offer, "catalog": link}, own) is False
        assert item["problem"] == ard.CATALOG_UNLINKED


def test_the_hosted_stage_starts_no_seller_endpoint_and_a_port_clash_is_a_plain_sentence(monkeypatch, capsys, tmp_path):
    import demo
    import seller_mcp
    import stage
    started = []
    monkeypatch.setenv("ARD_SELLERS", "hosted")
    monkeypatch.setattr(stage.wire, "transport", lambda: "mcp")
    monkeypatch.setattr(seller_mcp, "SellerEndpoint", lambda *a, **k: started.append("endpoint") or SimpleNamespace(start=lambda: None, close=lambda: None))
    monkeypatch.setattr("discovery.Discovery", lambda *a, **k: SimpleNamespace(registry=SimpleNamespace(url="x"), sellers={}, close=lambda: None))
    monkeypatch.setattr(stage.adj, "Adjudicator", lambda home: SimpleNamespace(create=lambda: None))
    stage.Stage(tmp_path)
    assert started == []  # nothing of a seller starts on the hosted path
    # a taken port ends the run in one sentence, not a traceback
    monkeypatch.setattr(demo.finder, "decide", lambda: None)  # the run's DNS lookup finds hosted sellers of the same build
    monkeypatch.setattr(demo.finder, "no_hosted_sellers", lambda d: None)
    monkeypatch.setattr(demo.finder, "hosted_build_problem", lambda d: None)
    monkeypatch.setattr(demo, "Script", lambda *a, **k: (_ for _ in ()).throw(RuntimeError("alder's MCP endpoint did not start on port 47501")))
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setattr(demo.pt, "profile_exists", lambda home, name: True)
    monkeypatch.setattr(demo.pay, "from_env", lambda rail: None)
    args = demo.parser().parse_args(["run", "--hosted", "--auto", "--home", str(tmp_path)])
    assert demo.cmd_run(args) == 2
    out = capsys.readouterr().out
    assert "The demo's local stage could not start (alder's MCP endpoint did not start on port 47501)." in out and "Traceback" not in out


def test_the_default_catalog_origin_ard_knows_is_the_stages_default_port(monkeypatch):
    import ard
    import importlib
    import stage
    monkeypatch.delenv("ARD_STAGE_PORT", raising=False)
    importlib.reload(stage)
    try:
        assert stage.HTTP_PORT == ard.DEFAULT_STAGE_PORT and stage.CATALOG_ORIGIN == ard.DEFAULT_CATALOG_ORIGIN
    finally:
        importlib.reload(stage)


def test_a_hosted_stage_is_up_without_local_seller_ports(monkeypatch):
    import http.server
    import threading
    import socket
    import stage

    class H(http.server.BaseHTTPRequestHandler):
        def do_POST(self):
            body = b'{"error": "query.text is required"}'
            self.send_response(200)
            self.send_header("content-length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *a):
            pass
    srv = http.server.HTTPServer(("127.0.0.1", 0), H)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    port = srv.server_address[1]
    monkeypatch.setattr(stage, "HTTP_PORT", port)
    monkeypatch.setattr(stage, "REGISTRY_URL", f"http://127.0.0.1:{port}/search")
    closed = {}
    for n in ("alder", "kestrel"):
        with socket.socket() as sk:
            sk.bind(("127.0.0.1", 0))
            closed[n] = sk.getsockname()[1]  # a port nobody listens on
    monkeypatch.setattr(stage, "MCP_PORTS", closed)
    monkeypatch.setattr(stage.wire, "transport", lambda: "mcp")
    try:
        monkeypatch.setenv("ARD_SELLERS", "hosted")
        assert stage.stage_up() is True  # the registry answers; no local seller endpoint is expected
        monkeypatch.setenv("ARD_SELLERS", "local")
        with pytest.raises(RuntimeError, match="no MCP endpoint"):
            stage.stage_up()  # the on-your-Mac path still requires them
    finally:
        srv.shutdown()


def test_an_idle_window_does_not_ask_a_hosted_seller_but_an_open_deal_and_its_grace_do(monkeypatch):
    """The background loop asked both Cloud Run sellers every 3 s while a window was open and idle, so they never scaled to zero."""
    import buyer
    import flow
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)  # both sellers hosted
    deals, seen = [], []
    maya = SimpleNamespace(name="maya", notes=lambda kind="": [{"statement": {"deal_id": d}} for d in (seen if kind == flow.DELIVERED_SEEN else [])])
    monkeypatch.setattr(buyer, "deals_from_notes", lambda m: deals)
    done = {}
    assert buyer.hosted_sellers_awaited(maya, done, 0.0) == []  # no deal: nobody is asked
    deals.append(SimpleNamespace(deal_id="deal-1", seller="kestrel"))
    assert buyer.hosted_sellers_awaited(maya, done, 1.0) == ["kestrel"]  # an open deal: only its seller
    seen.append("deal-1")
    assert buyer.hosted_sellers_awaited(maya, done, 2.0) == ["kestrel"]  # delivery just seen: the grace
    assert buyer.hosted_sellers_awaited(maya, done, 2.0 + buyer.HOSTED_GRACE_S + 1) == []  # then nobody
    monkeypatch.setattr(link, "hosted", lambda me, seller: seller == "kestrel")  # on-your-Mac seller: always asked
    assert buyer.hosted_sellers_awaited(maya, done, 1000.0) == ["alder"]


def test_seller_statements_asks_only_the_sellers_it_is_given(monkeypatch):
    import buyer
    asked = []
    monkeypatch.setattr(link, "refresh", lambda me, sellers: asked.append(list(sellers)))
    monkeypatch.setattr(buyer.wire, "pending", lambda *a: [])
    maya = SimpleNamespace(name="maya", dir=None)
    buyer.seller_statements(None, maya, [])
    buyer.seller_statements(None, maya, ["kestrel"])
    buyer.seller_statements(None, maya)
    assert asked == [[], ["kestrel"], ["alder", "kestrel"]] or asked[:2] == [[], ["kestrel"]] and set(asked[2]) == {"alder", "kestrel"}


def test_a_queued_file_a_withdrawn_offer_and_a_stalled_deal(monkeypatch):
    import buyer
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    queued = set()
    monkeypatch.setattr(link, "queued", lambda me, seller: seller in queued)
    deals, seen, withdrawn = [], [], []
    maya = SimpleNamespace(name="maya", notes=lambda kind="": [{"statement": {"deal_id": d}} for d in (seen if kind == "ard_delivery_seen" else withdrawn)])
    monkeypatch.setattr(buyer, "deals_from_notes", lambda m: deals)
    done = {}
    deals.append(SimpleNamespace(deal_id="deal-1", seller="kestrel"))
    seen.append("deal-1")
    later = buyer.HOSTED_GRACE_S + 10
    assert buyer.hosted_sellers_awaited(maya, done, 0.0) == ["kestrel"]
    assert buyer.hosted_sellers_awaited(maya, done, later) == []  # the grace is over ...
    queued.add("kestrel")  # ... but Maya's statement is still queued for it (it was down): it is asked, so the queue is flushed
    assert buyer.hosted_sellers_awaited(maya, done, later) == ["kestrel"]
    queued.clear()
    deals.append(SimpleNamespace(deal_id="deal-2", seller="alder"))
    withdrawn.append("deal-2")  # a confirmed withdrawal is over: never awaited
    assert buyer.hosted_sellers_awaited(maya, done, later) == []
    withdrawn.clear()  # an uncertain withdrawal stays open ... but not for ever
    assert buyer.hosted_sellers_awaited(maya, done, later) == ["alder"]
    assert buyer.hosted_sellers_awaited(maya, done, later + buyer.HOSTED_OPEN_MAX_S + 1) == []


def test_a_confirmed_withdrawal_is_noted_as_the_end_of_the_deal(monkeypatch, tmp_path):
    import buyer
    notes = []
    maya = SimpleNamespace(name="maya", note=lambda kind, st, **k: notes.append((kind, st)), receive=lambda f: None)
    deal = SimpleNamespace(seller="kestrel", me="maya", deal_id="deal-9", offer="o", offer_file="f", seller_key="k", price_msat=1000, rail="fake")
    monkeypatch.setattr(link, "send_json", lambda *a: None)
    monkeypatch.setattr(link, "send", lambda *a: None)
    monkeypatch.setattr(link, "wait", lambda *a: (_ for _ in ()).throw(buyer.pt.Refused("no answer")))
    monkeypatch.setattr(link, "withdraw", lambda *a: "withdrawn")
    with pytest.raises(buyer.pt.Refused, match="withdrawn"):
        buyer.send_deal(tmp_path, maya, deal, None, lambda line: None)
    assert (buyer.DEAL_WITHDRAWN, {"deal_id": "deal-9"}) in notes
    notes.clear()
    monkeypatch.setattr(link, "withdraw", lambda *a: "endpoint_down")  # an uncertain withdrawal is not an end
    with pytest.raises(buyer.pt.Refused):
        buyer.send_deal(tmp_path, maya, deal, None, lambda line: None)
    assert all(k != buyer.DEAL_WITHDRAWN for k, _ in notes)


def test_a_buyer_on_another_capsulectl_than_the_hosted_seller_is_told_before_any_payment(monkeypatch, tmp_path):
    import buyer
    mine, theirs = "3d220264217c8180d4a6929a2326855e37f6ce4b", "af2a845888dfe52b5ab014af81144258714ff339"
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    monkeypatch.setattr(link, "links", {"maya": SimpleNamespace(endpoint=lambda s: "https://kestrel-svc.yzhang.io/mcp")})
    monkeypatch.setattr(buyer, "local_deal_commit", lambda: mine)
    monkeypatch.setattr(buyer, "seller_build_commit", lambda origin: theirs if origin == "https://kestrel-svc.yzhang.io" else None)
    monkeypatch.setattr(buyer, "deals_from_notes", lambda m: [])
    monkeypatch.setattr(link, "allowance", lambda me, seller: {})  # the seller takes a deal: only the build is checked here
    logged = []
    maya = SimpleNamespace(name="maya", log=logged.append)
    text = buyer.hosted_problem(tmp_path, maya, "kestrel")
    assert "not the same build" in text and "Nothing was sent and nothing was paid" in text and "Either side may need updating" in text and "install the release" in text
    # #701 review (u276): the line promises no update nothing checks
    assert "the demo sellers need updating, and nothing you do here changes that." in text and "try again later" not in text
    # #1037: how long it lasts and whom to tell
    assert "there is no set time" in text and "https://github.com/action-state-group/evidencebook/issues/new" in text
    assert "capsulectl" not in text and "af2a845" not in text and "af2a845" in logged[0] and "3d22026" in logged[0]  # no tool name or ids in a person's line
    monkeypatch.setattr(buyer, "seller_build_commit", lambda origin: mine)  # the same build: no problem
    assert buyer.hosted_problem(tmp_path, maya, "kestrel") is None
    monkeypatch.setattr(buyer, "seller_build_commit", lambda origin: None)  # unknown is not a difference
    assert buyer.hosted_problem(tmp_path, maya, "kestrel") is None
    monkeypatch.setattr(link, "hosted", lambda me, seller: False)  # an on-your-Mac seller is not checked
    monkeypatch.setattr(buyer, "seller_build_commit", lambda origin: theirs)
    assert buyer.hosted_problem(tmp_path, maya, "kestrel") is None


def test_the_per_key_limit_is_said_before_the_payment_question_from_the_buyers_own_records(monkeypatch, tmp_path):
    """For a seller that does not report its own count (not yet redeployed with deal_allowance): the buyer's own records."""
    import os
    import time
    import buyer
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    monkeypatch.setattr(link, "allowance", lambda me, seller: link.UNSUPPORTED)
    receipts = {}
    monkeypatch.setattr(link, "links", {"maya": SimpleNamespace(endpoint=lambda s: "http://127.0.0.1:1/mcp",
                                                                 _receipt=lambda seller, deal_id, kind: receipts[deal_id])})
    deals = [SimpleNamespace(deal_id=f"deal-{i:08x}", seller="kestrel", me="maya", seller_key="k-new") for i in range(3)]
    monkeypatch.setattr(buyer, "deals_from_notes", lambda m: deals)
    monkeypatch.setattr(buyer, "agreed_deals", lambda maya, ds: list(ds))
    for d in deals:
        f = tmp_path / f"{d.deal_id}.offer"
        f.write_text("{}")
        receipts[d.deal_id] = f
    maya = SimpleNamespace(name="maya")
    assert buyer.hosted_problem(tmp_path, maya, "kestrel", "k-new") == screens.HOSTED_KEY_LIMIT
    assert buyer.hosted_problem(tmp_path, maya, "kestrel", "k-other") is None  # a replaced seller is a new key: its limit starts again
    old = time.time() - 2 * 86400
    for f in receipts.values():
        os.utime(f, (old, old))  # all sent more than 24 hours ago: not used up
    assert buyer.hosted_problem(tmp_path, maya, "kestrel", "k-new") is None
    for f in receipts.values():  # a file fetched or touched later does not make the deal recent: only the send receipt counts
        (tmp_path / "unrelated").write_text("x")
    assert buyer.hosted_problem(tmp_path, maya, "kestrel", "k-new") is None


def test_the_key_limit_sentence_is_the_sellers_own():
    import sys
    sys.path.insert(0, str(__import__("pathlib").Path(__file__).resolve().parents[1] / "hosted"))
    import endpoint
    assert screens.HOSTED_KEY_LIMIT == endpoint.KEY_LINE.format(n=screens.HOSTED_DEALS_PER_KEY)


def test_a_quantity_the_sellers_do_not_sell_is_refused_before_the_search():
    import buyer
    assert "one order of 200 conference badges" in buyer.quantity_problem("Order 100 more badges from Kestrelwick Badge Works")
    assert "Ask for 200 badges" in buyer.quantity_problem("I need 1,000 conference badges by Friday")
    assert buyer.quantity_problem("I need 200 conference badges by Friday, under 3,000 msat.") is None
    assert buyer.quantity_problem("Order 200 more badges.") is None
    assert "Ask for 200 badges" in buyer.quantity_problem("Order badges: 100")
    assert "Ask for 200 badges" in buyer.quantity_problem("Order badges, quantity 100 please")
    assert buyer.quantity_problem("200 badges and 100 lanyards by Friday") is None  # only the badges are counted
    assert buyer.quantity_problem("Order 200 badges; lanyards quantity 100") is None  # a quantity in a clause about another product
    assert buyer.quantity_problem("200 conference badges by Friday") is None
    assert buyer.quantity_problem("show me the History cards") is None


def test_a_dispute_against_a_hosted_seller_is_refused_before_any_dialog(monkeypatch):
    import desktop_server as ds
    monkeypatch.setattr(ds, "session", lambda: SimpleNamespace(maya=SimpleNamespace(name="maya")))
    monkeypatch.setattr(ds, "_seller_key", lambda s: "kestrel")
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    out = ds.ard_dispute("kestrel")  # a tool returns its refusal as a line: nothing else is touched (no deal lookup, no dialog)
    assert out.startswith("REFUSED:") and "The guest run does not include disputes: this is a demo seller." in out


def test_the_reopened_window_says_what_to_do_in_plain_words():
    assert "ard_" not in screens.REOPENED and "find the sellers again" in screens.REOPENED
    # #1060's hand run: finding the sellers runs the search alone, so the line promises nothing more of it
    assert "find the sellers again; after that I can show their History cards" in screens.REOPENED and "DNS-AID" not in screens.REOPENED


def test_the_hosted_first_screen_says_there_is_no_adjudicator_in_plain_words():
    lines = screens.discovery_lines("dns-aid", "yzhang.io", ["TXT _index._agents.yzhang.io"], [], "", "", hosted=["alder", "kestrel"])
    text = " ".join(lines)
    assert "There is no adjudicator in this run" in text and "adjudicator run on this computer" not in text
    assert "witness that time-stamps the records (Action State's public witness)" in text and "the witness is Action State's" not in text
    assert "real:" not in text and "Stand-ins" not in text and "What is real here" in text


def test_a_reason_is_capsulectls_words_with_a_capital_and_never_reworded():
    # evidencebook-skills#783: the demo keeps no wording of its own for a rules finding (the map #677 added is gone)
    words = ["the same act was taken in another deal inside the window", "the payment is not refundable"]
    assert screens.reason_lines(words) == ["The same act was taken in another deal inside the window",
                                           "The payment is not refundable"]


def test_the_per_key_estimate_keeps_a_margin_and_ignores_a_later_touch(monkeypatch, tmp_path):
    import os
    import time
    import buyer
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    monkeypatch.setattr(link, "allowance", lambda me, seller: link.UNSUPPORTED)
    receipts = {}
    monkeypatch.setattr(link, "links", {"maya": SimpleNamespace(endpoint=lambda s: "http://127.0.0.1:1/mcp",
                                                                 _receipt=lambda seller, deal_id, kind: receipts[deal_id])})
    deals = [SimpleNamespace(deal_id=f"deal-{i:08x}", seller="kestrel", me="maya", seller_key="k") for i in range(3)]
    monkeypatch.setattr(buyer, "deals_from_notes", lambda m: deals)
    monkeypatch.setattr(buyer, "agreed_deals", lambda maya, ds: list(ds))
    for d in deals:
        f = tmp_path / d.deal_id
        f.write_text("{}")
        receipts[d.deal_id] = f
    maya = SimpleNamespace(name="maya")
    edge = time.time() - (86400 - buyer.HOSTED_ESTIMATE_MARGIN_S / 2)  # 23.75 h ago: inside the margin, the seller may already have let go
    for f in receipts.values():
        os.utime(f, (edge, edge))
    assert buyer.hosted_problem(tmp_path, maya, "kestrel", "k") is None


def test_the_demo_leaves_settle_rail_out_for_a_capsulectl_that_has_no_such_flag(monkeypatch):
    """The v0.1.3 release has no `deal settle --rail` (evidencebook#1185 is in main): the demo must run on it too (a guest's install and the
    hosted seller image), with the flag left out, and on main with it."""
    import subprocess
    import party
    party._SETTLE_TAKES_RAIL.clear()
    helps = {"release": "Usage: settle --deal --check --status", "main": "Usage: settle --deal --check --status --rail TOKEN"}
    monkeypatch.setattr(subprocess, "run", lambda cmd, **k: SimpleNamespace(stdout=helps[cmd[0]], stderr=""))
    assert party.rail_args("simulated", "release") == []
    assert party.rail_args("simulated", "main") == ["--rail", "simulated"]
    assert party.rail_args("", "main") == []  # a run that does not know its rail says nothing
    assert party.rail_args("simulated") == ["--rail", "simulated"]  # no binary asked: as before
    monkeypatch.setattr(subprocess, "run", lambda cmd, **k: (_ for _ in ()).throw(OSError("no such file")))
    assert party.rail_args("simulated", "missing") == ["--rail", "simulated"]  # cannot be asked: the call says what is wrong
    party._SETTLE_TAKES_RAIL.clear()


def test_one_poll_cycle_asks_each_seller_once_however_many_paid_deals_wait(monkeypatch, tmp_path):
    """The tester saw about 6 /mcp requests per 5 s cycle on one seller: the loop refreshed once for the statements and once PER paid deal
    still waiting for its delivery. One cycle is one refresh per awaited seller, whatever the number of stuck deals."""
    import buyer
    import wire
    refreshed = []
    monkeypatch.setattr(link, "refresh", lambda me, sellers: refreshed.append(list(sellers)))
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    deals = [SimpleNamespace(deal_id=f"deal-{i:08x}", seller="kestrel", me="maya") for i in range(5)]  # five paid, never delivered
    monkeypatch.setattr(buyer, "deals_from_notes", lambda m: deals)
    monkeypatch.setattr(buyer, "paid", lambda home, d: True)
    monkeypatch.setattr(wire, "path", lambda home, me, deal_id, kind: tmp_path / f"{deal_id}.{kind}")  # no file on the stage
    monkeypatch.setattr(buyer.wire, "pending", lambda *a: [])
    maya = SimpleNamespace(name="maya", notes=lambda kind="": [], dir=tmp_path)
    awaited = buyer.hosted_sellers_awaited(maya, {}, 0.0)
    assert awaited == ["kestrel"]
    buyer.seller_statements(tmp_path, maya, awaited)  # what the window's loop does each cycle, in this order
    assert buyer.pick_up_deliveries(tmp_path, maya, lambda line: None, refresh=False) == []
    assert refreshed == [["kestrel"]]  # one refresh (one deal_list) per cycle, not one per stuck deal


def test_a_poll_cycle_is_three_http_requests_per_ask_and_a_hosted_seller_is_asked_at_most_every_15_s(monkeypatch, tmp_path):
    """End to end on a real endpoint over HTTP: one ask (buyer.seller_statements -> link.refresh -> one deal_list tool call) is THREE
    HTTP requests (MCP initialize, initialized, the call). The tester measured 39 to 51 /mcp requests a minute at one ask per 3 s cycle."""
    import buyer
    import seller_mcp
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    requests = []
    real_app = seller_mcp.SellerEndpoint.app

    def counting_app(self):
        inner = real_app(self)

        async def app(scope, receive, send):
            if scope["type"] == "http":
                requests.append((scope["method"], scope["path"]))
            await inner(scope, receive, send)
        return app
    monkeypatch.setattr(seller_mcp.SellerEndpoint, "app", counting_app)
    endpoint = seller_mcp.SellerEndpoint(tmp_path, "kestrel", require_signature=False).start()
    try:
        sl = link.SellerLink(tmp_path, "maya", lambda seller: endpoint.url)
        monkeypatch.setattr(link, "links", {"maya": sl})
        monkeypatch.setattr(link, "hosted", lambda me, seller: True)
        maya = SimpleNamespace(name="maya", dir=tmp_path)
        monkeypatch.setattr(buyer.wire, "pending", lambda *a: [])
        buyer.seller_statements(tmp_path, maya, ["kestrel"])  # one ask
        assert len(requests) == 3, requests  # initialize, initialized, tools/call: what one cycle costs
        # the loop's cadence: over one minute of 3 s cycles a hosted seller is asked 4 times, 12 requests, not 20 asks and 60 requests
        polled, asks = {}, 0
        for cycle in range(20):
            asks += len(buyer.sellers_due("maya", ["kestrel"], polled, cycle * 3.0))
        assert asks == 4 and asks * 3 == 12
        monkeypatch.setattr(link, "hosted", lambda me, seller: False)  # an on-your-Mac seller is asked every cycle (it costs nothing)
        assert [len(buyer.sellers_due("maya", ["kestrel"], polled, c * 3.0)) for c in range(5)] == [1] * 5
    finally:
        endpoint.close()


def test_a_hosted_delivery_message_offers_no_dispute_and_the_offer_line_names_no_adjudicator(monkeypatch):
    import buyer
    short = buyer.after_delivery("kestrel", "partial:badges_150_of_200", hosted=True)
    assert "dispute the delivery" not in short and wording.HOSTED_CANNOT_DISPUTE in short
    assert "dispute the delivery" in buyer.after_delivery("kestrel", "partial:badges_150_of_200")  # on your Mac the offer stands
    said = []
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    monkeypatch.setattr(link, "send_json", lambda *a: None)
    monkeypatch.setattr(link, "send", lambda *a: None)
    monkeypatch.setattr(link, "wait", lambda *a: (_ for _ in ()).throw(buyer.pt.Refused("stop here")))
    monkeypatch.setattr(link, "withdraw", lambda *a: "withdrawn")
    maya = SimpleNamespace(name="maya", note=lambda *a, **k: None)
    deal = SimpleNamespace(seller="kestrel", me="maya", deal_id="deal-1", offer="o", offer_file="f", seller_key="k", price_msat=1000, rail="fake")
    with pytest.raises(buyer.pt.Refused):
        buyer.send_deal(None, maya, deal, None, said.append)
    assert "adjudicator" not in said[0] and "the agreement names" in said[0]


def _three_recent_deals(monkeypatch, tmp_path, buyer):
    """Maya's own records: three deals with Kestrelwick whose offers were acknowledged a moment ago (the estimate says used up)."""
    receipts = {}
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    monkeypatch.setattr(link, "links", {"maya": SimpleNamespace(endpoint=lambda s: "http://127.0.0.1:1/mcp",
                                                                 _receipt=lambda seller, deal_id, kind: receipts[deal_id])})
    deals = [SimpleNamespace(deal_id=f"deal-{i:08x}", seller="kestrel", me="maya", seller_key="k") for i in range(3)]
    monkeypatch.setattr(buyer, "deals_from_notes", lambda m: deals)
    monkeypatch.setattr(buyer, "agreed_deals", lambda maya, ds: list(ds))
    for d in deals:
        receipts[d.deal_id] = tmp_path / d.deal_id
        receipts[d.deal_id].write_text("{}")


def test_the_sellers_own_count_is_used_over_the_buyers_estimate(monkeypatch, tmp_path):
    """#678, Codex's P1 on #677: after a stall between the seller binding a deal and its first acknowledgement, the buyer's records call
    the deal recent while the seller, counting from the binding, already let it go. The seller's answer is the one used, both ways."""
    import buyer
    _three_recent_deals(monkeypatch, tmp_path, buyer)
    logged = []
    maya = SimpleNamespace(name="maya", log=logged.append)
    monkeypatch.setattr(link, "allowance", lambda me, seller: {"remaining": 1, "refusal": None, "oldest_leaves_at": None})
    assert buyer.hosted_problem(tmp_path, maya, "kestrel", "k") is None  # the estimate would have refused this deal
    monkeypatch.setattr(buyer, "deals_from_notes", lambda m: [])  # the buyer's records show nothing (another computer, say) ...
    monkeypatch.setattr(link, "allowance", lambda me, seller: {"remaining": 0, "refusal": screens.HOSTED_KEY_LIMIT,
                                                               "oldest_leaves_at": 1_800_000_000})
    assert buyer.hosted_problem(tmp_path, maya, "kestrel", "k") == screens.HOSTED_KEY_LIMIT  # ... the seller's count still says it
    assert "2027-01-15T08:00+00:00" in logged[-1]  # when it frees up, in Maya's log


def test_a_sellers_other_refusal_of_a_new_deal_is_said_before_the_question(monkeypatch, tmp_path):
    import buyer
    _three_recent_deals(monkeypatch, tmp_path, buyer)
    full = ("This demo seller has reached its limit of 100 guest deals. A new demo seller, with a new key and fresh records, replaces it; "
            "try again once it is listed.")
    monkeypatch.setattr(link, "allowance", lambda me, seller: {"remaining": 3, "refusal": full, "oldest_leaves_at": None})
    logged = []
    assert buyer.hosted_problem(tmp_path, SimpleNamespace(name="maya", log=logged.append), "kestrel", "k") == full
    assert full in logged[-1] and "leaves the 24 hours" not in logged[-1]  # no free-up time for a refusal it would not end (Sherlock2)


def test_a_seller_that_does_not_answer_its_count_is_never_said_to_be_at_its_limit(monkeypatch, tmp_path):
    """The read failed (busy, down, malformed): the buyer's estimate alone never says the limit, which a stall can make wrong."""
    import buyer
    _three_recent_deals(monkeypatch, tmp_path, buyer)
    monkeypatch.setattr(link, "allowance", lambda me, seller: None)
    logged = []
    maya = SimpleNamespace(name="maya", log=logged.append)
    said = buyer.hosted_problem(tmp_path, maya, "kestrel", "k")
    assert said == screens.HOSTED_ALLOWANCE_UNREAD and "nothing was sent and nothing was paid" in said and "3 deals" not in said
    assert said.endswith("You can try again.") and "minute" not in said  # #701 review (u276): no time nothing makes true
    assert "did not answer the allowance read" in logged[-1]
    monkeypatch.setattr(buyer, "deals_from_notes", lambda m: [])  # the estimate has room: on to the question, as before
    assert buyer.hosted_problem(tmp_path, maya, "kestrel", "k") is None


def test_the_allowance_is_not_read_from_a_seller_on_this_computer(monkeypatch, tmp_path):
    import buyer
    monkeypatch.setattr(link, "hosted", lambda me, seller: False)
    monkeypatch.setattr(link, "allowance", lambda me, seller: (_ for _ in ()).throw(AssertionError("asked")))
    assert buyer.hosted_problem(tmp_path, SimpleNamespace(name="maya"), "kestrel") is None


def test_runbook_dns_guides_the_guest_by_what_run_4_says():
    """#979: the hosted Kestrelwick's card can make it LIMIT, so the page names that line, what to pick instead and the pick
    line for it, each as the code says it on the dollar rail (evidencebook#2133), the hosted sellers' one rail."""
    import subprocess
    import sys
    from pathlib import Path

    ard_dir = Path(__file__).resolve().parents[1]
    text = " ".join((ard_dir / "RUNBOOK-DNS.md").read_text().split())
    probe = f"""
import json, pathlib
from types import SimpleNamespace
import pack, screens
from cast import SELLERS
p = pack.Pack("x", "1", "d", pathlib.Path({str(ard_dir.parent.parent / "packs/ard-demo-buyer/compiled/pack-definition.json")!r}), 0)
a = SimpleNamespace(verdict="LIMIT", cap_msat=p.ceiling_msat("T0"), price_msat=SELLERS["kestrel"]["price_msat"], reasons=["band-history"],
                    own=SimpleNamespace(rulings=[]))
print(json.dumps([screens.decision_line(a, SimpleNamespace(card={{}})), SELLERS["alder"]["label"],
                  *(screens.msat(SELLERS[n]["price_msat"]) for n in ("alder", "kestrel"))]))
"""
    out = subprocess.run([sys.executable, "-c", probe], cwd=ard_dir, env={**os.environ, "ARD_RAIL": "ucp"}, capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, out.stderr
    limited, alder, alder_price, kestrel_price = json.loads(out.stdout.splitlines()[-1])
    assert limited in text and f"{alder} at {alder_price} and Kestrelwick Badge Works at {kestrel_price}" in text
    # the whole of Run 5, so the Aldermoss pick stays conditional on what Aldermoss itself reads and "neither" stays a stop
    assert (f'Run 5. If Kestrelwick reads Good to buy, do Run 5 as written. If Kestrelwick does not read Good to buy and Aldermoss reads "Needs your OK" '
            f'(its {alder_price} is over your per-order limit), it can still be bought: type "Pick {alder}" instead and answer Buy anyway to its '
            f'payment question (Run 6). **Expect:** "Going with {alder} at {alder_price}." '
            "If neither reads Good to buy or Needs your OK, nothing can be bought: stop here") in text


def test_the_refusal_before_anything_starts_says_whom_to_tell_and_that_there_is_no_set_time():
    import screens
    text = screens.hosted_build_mismatch("a" * 40, "b" * 40)
    assert "set-up without --main" in text and "nothing you do here changes that" in text  # their own step stays first
    assert text.endswith(screens.HOSTED_SELLER_BEHIND) and "try again later" not in text
    assert "there is no set time" in text and "https://github.com/action-state-group/evidencebook/issues/new" in text
