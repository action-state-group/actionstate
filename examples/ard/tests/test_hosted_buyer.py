# SPDX-License-Identifier: Apache-2.0
"""The buyer side of the hosted sellers (evidencebook-skills#526): finding them at https hosts, reading their card through the
endpoint, the demo-seller wording, the refusal of a dispute, and the retry of a busy answer."""
import os
from types import SimpleNamespace

import pytest

import dnsaid
import link
import screens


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
    assert seen["origins"]["alder.test"] == "https://alder-svc.yzhang.io"  # the host its record names
    assert seen["origins"]["kestrel.test"].startswith("http://127.0.0.1:")  # a local seller keeps the stage's table
    assert [e["hosted"] for e in f.entries] == [True, False] and f.hosted == ("alder",)
    assert link.links["maya"].hosted("alder") and not link.links["maya"].hosted("kestrel")
    assert link.hosted("maya", "alder") and not link.hosted("maya", "kestrel") and not link.hosted("nobody", "alder")
    assert "demo sellers run by Action State" in f.lines[1] and "no money moves" in f.lines[1]


def test_a_hosted_listing_says_it_is_a_demo_seller_with_its_real_sample_count():
    item = {"id": "kestrel", "name": "Kestrel Print", "entry": {"trustManifest": {"identity": "kestrel.test"}}, "hosted": True,
            "publisher": "kestrel.test", "checks": [], "via": "dns-aid"}
    line = [l for l in screens.listing_lines(item) if "demo seller:" in l]
    assert line == ["  demo seller: Demo seller run by Action State, not an independent business. Payment is simulated and no money "
                    "moves; its first 10 deals are sample history made before the guest run. It is replaced after 100 guest deals."]
    assert not any("demo seller:" in l for l in screens.listing_lines({**item, "hosted": False}))


def test_after_a_hosted_deal_the_guest_is_told_where_it_stands():
    import buyer
    plain = buyer.after_delivery("alder", "200 of 200 badges")
    hosted = buyer.after_delivery("alder", "200 of 200 badges", hosted=True)
    assert hosted.startswith(plain) and hosted.endswith(screens.HOSTED_AFTER_DEAL)
    assert "still open to dispute for 7 days" in hosted and "may be replaced" in hosted and "no disputes" in hosted


def test_a_dispute_against_a_hosted_seller_is_refused_in_plain_words(tmp_path, monkeypatch):
    import buyer
    import party as pt
    monkeypatch.setattr(link, "hosted", lambda me, seller: seller == "alder")
    deal = SimpleNamespace(me="maya", seller="alder", deal_id="deal-00000001")
    with pytest.raises(pt.Refused, match="The guest run does not include disputes: this is a demo seller."):
        buyer.dispute(tmp_path, Maya(), deal, lambda line: None)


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


def test_a_hosted_sellers_card_line_explains_the_other_deals_and_not_final_yet():
    line = screens.signed_line("Alder Print Co.", "alder", True, hosted=True)
    assert line.startswith("Signed by Alder Print Co. and time-stamped")
    assert "Its first 15 deals are sample history the operator made before this run." in line  # computed from cast.SAMPLE_DEALS
    assert "guests' deals with this demo seller, yours included once you have made one" in line
    assert '"Not final yet" deals are still inside their 7-day dispute window.' in line
    assert screens.signed_line("Alder Print Co.", "alder", True) == screens.signed_line("Alder Print Co.", "alder", True, hosted=False)
    assert "guests' deals" not in screens.signed_line("Alder Print Co.", "alder", True)  # the on-your-Mac card keeps its line


def test_demo_run_hosted_ends_at_the_completed_deal_without_a_traceback(monkeypatch, capsys, tmp_path):
    import demo
    import buyer
    calls = []

    class FakeScript:
        def __init__(self, home, rail, auto, real, hosted=False):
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
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setattr(demo.pt, "Party", lambda home, name: SimpleNamespace(exists=True))
    monkeypatch.setattr(demo.pay, "from_env", lambda rail: None)
    monkeypatch.setattr(buyer, "confirm_by_question", lambda *a, **k: calls.append("confirm"))
    monkeypatch.delenv("ARD_SELLERS", raising=False)
    args = demo.parser().parse_args(["run", "--hosted", "--auto", "--home", str(tmp_path)])
    assert demo.cmd_run(args) == 0
    out = capsys.readouterr().out
    assert "The guest run does not include disputes: this is a demo seller. This run ends here." in out
    assert ("script", True) in calls and "confirm" in calls and calls[-1] == "closed"
    assert os.environ["ARD_SELLERS"] == "hosted"


def test_demo_run_hosted_refuses_a_real_rail_before_anything_starts(monkeypatch, capsys, tmp_path):
    import demo
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setattr(demo.pt, "Party", lambda home, name: SimpleNamespace(exists=True))
    monkeypatch.setattr(demo, "Script", lambda *a, **k: (_ for _ in ()).throw(AssertionError("nothing starts")))
    monkeypatch.setattr(demo.pay, "from_env", lambda rail: (_ for _ in ()).throw(AssertionError("no rail is built")))
    for rail in ("local", "lightning"):
        args = demo.parser().parse_args(["run", "--hosted", "--rail", rail, "--home", str(tmp_path)])
        assert demo.cmd_run(args) == 2
    assert "simulated rail only" in capsys.readouterr().out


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
