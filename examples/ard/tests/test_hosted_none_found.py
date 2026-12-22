# SPDX-License-Identifier: Apache-2.0
"""`demo.py run --hosted` when DNS finds no hosted seller (evidencebook-skills#980): the refusal sentence, no traceback."""
import json
import subprocess
from types import SimpleNamespace

import pytest

import demo
import dnsaid
import r1

pt = demo.pt
REAL_DISCOVER = dnsaid.discover


@pytest.fixture
def stage_closed(tmp_path, monkeypatch):
    """A hosted terminal run through discovery with ``ARD_SELLERS=hosted`` stubbed up to the stage; returns the stage's closes."""
    closed = []
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    monkeypatch.setenv("ARD_SELLERS", "local")  # --hosted writes it: monkeypatch puts the old value back
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setattr(demo.packs, "starting", lambda: None)
    monkeypatch.setattr(pt, "profile_exists", lambda home, name: True)
    monkeypatch.setattr(pt, "Party", lambda home, name: SimpleNamespace(name=name))
    monkeypatch.setattr(demo.finder, "attach", lambda home, maya: None)
    monkeypatch.setattr(demo.stage, "Stage", lambda home: SimpleNamespace(close=lambda: closed.append(True)))
    monkeypatch.setattr(demo.adj, "Adjudicator", lambda home: SimpleNamespace())
    monkeypatch.setattr(dnsaid, "discover", lambda ports: dnsaid.Decision("registry", reasons=["no records"]))
    monkeypatch.setattr(demo.finder.ard, "lookup", lambda *a: pytest.fail("the local registry must not be searched"))
    monkeypatch.setattr(demo.Script, "buy", lambda self, made, key: pytest.fail("a purchase was started"))
    return closed


REFUSAL = ("--hosted, but no hosted sellers were found: {}. Nothing was searched on this computer; "
           "open the windows without --hosted for the run on your own Mac.\n")
REFUSED_OBJECT = r1.text(r1.failure("refused")) + "\n"  # the R1 object after the line (evidencebook#2591)


@pytest.mark.parametrize("answer, why", [
    ("empty", "no sellers were returned for _index._agents.zone.test (no network, or the records are not published)"),
    ("timeout", "the DNS lookup did not answer in 10 s")])
def test_run_hosted_with_no_hosted_sellers_says_only_that_before_the_stage_starts(stage_closed, monkeypatch, capsys, answer, why):
    lookups = []

    def run(cmd, **kwargs):  # the lookup's child process
        lookups.append(cmd)
        if answer == "timeout":
            raise subprocess.TimeoutExpired(cmd, kwargs["timeout"])
        return SimpleNamespace(stdout=json.dumps({"agents": []}))
    monkeypatch.setattr(dnsaid, "discover", REAL_DISCOVER)
    monkeypatch.delenv("ARD_DNSAID", raising=False)
    monkeypatch.setenv("ARD_DNSAID_DOMAIN", "zone.test")
    monkeypatch.setattr(dnsaid.subprocess, "run", run)
    # a taken stage port is never reached, so it is never what the person is told first
    monkeypatch.setattr(demo.stage, "Stage", lambda home: pytest.fail("the stage was started"))

    assert demo.main(["run", "--hosted"]) == 2

    said = capsys.readouterr()
    assert (said.out, said.err) == (REFUSAL.format(why) + REFUSED_OBJECT, "")
    assert len(lookups) == 1  # at most one timeout to wait for


def test_run_hosted_looks_dns_up_once_and_uses_its_endpoints(stage_closed, monkeypatch):
    hosted = {n: f"https://{n}-svc.yzhang.io/mcp" for n in demo.stage.MCP_PORTS}
    decision = dnsaid.Decision("dns-aid", hosted, dnsaid.Finding("yzhang.io"), hosted=set(hosted))
    lookups, asked, linked = [], [], []
    monkeypatch.setattr(dnsaid, "discover", lambda ports: lookups.append(ports) or decision)
    monkeypatch.setattr(demo.buyer, "build_difference", lambda origin: asked.append(origin))
    monkeypatch.setattr(demo.finder.link, "make",
                        lambda home, me, endpoint, key: linked.append({n: endpoint(n) for n in hosted}))
    monkeypatch.setattr(demo.finder.link, "install", lambda me, routes: None)
    monkeypatch.setattr(demo.finder.link, "deal_key", lambda maya: None)
    monkeypatch.setattr(demo.finder.ard, "lookup_dns", lambda endpoints, *a: asked.append(endpoints) or [])
    monkeypatch.setattr(demo.buyer, "record_search", lambda *a: None)
    monkeypatch.setattr(demo.buyer, "deals_from_notes", lambda maya: [])
    monkeypatch.setattr("builtins.input", lambda prompt="": "")

    assert demo.main(["run", "--hosted"]) == 2  # no entries: no seller to assess

    assert len(lookups) == 1
    assert linked == [hosted]
    assert asked == [*sorted(u.removesuffix("/mcp") for u in hosted.values()), hosted]


def test_ctrl_c_during_the_lookup_starts_nothing(stage_closed, monkeypatch, capsys):
    def interrupted(ports):
        raise KeyboardInterrupt
    monkeypatch.setattr(dnsaid, "discover", interrupted)
    monkeypatch.setattr(demo.stage, "Stage", lambda home: pytest.fail("the stage was started"))

    assert demo.main(["run", "--hosted"]) == 130

    assert capsys.readouterr().out == f"\ninterrupted: nothing was started\n{r1.text(r1.failure('other'))}\n"


def test_hosted_sellers_chosen_by_the_environment_are_still_refused_by_discovery(stage_closed, monkeypatch, capsys):
    monkeypatch.setenv("ARD_SELLERS", "hosted")  # no --hosted: nothing is looked up before the stage starts
    monkeypatch.setattr(demo.flow, "SellerAgent", lambda home, name: SimpleNamespace(stop=lambda take_rulings: None))
    # an earlier deal whose pending ruling cannot be entered: the refused run leaves it for the next run, so it cannot
    # turn the refusal into a traceback
    monkeypatch.setattr(demo.buyer, "deals_from_notes", lambda maya: [SimpleNamespace(seller="kestrel")])
    monkeypatch.setattr(demo.flow, "enter_rulings", lambda *a: (_ for _ in ()).throw(pt.Refused("ruling refused")))

    assert demo.main(["run"]) == 2

    assert capsys.readouterr().out.endswith(REFUSAL.format("no records") + REFUSED_OBJECT)
    assert stage_closed == [True]


def test_another_runtime_error_from_discovery_is_not_swallowed(stage_closed, monkeypatch):
    def broken(*a, **k):
        raise RuntimeError("something else")
    monkeypatch.setattr(demo.finder, "find", broken)
    monkeypatch.setattr(demo.finder, "decide", lambda: None)
    monkeypatch.setattr(demo.finder, "no_hosted_sellers", lambda d: None)
    monkeypatch.setattr(demo.finder, "hosted_build_problem", lambda d: None)
    monkeypatch.setattr(demo.buyer, "deals_from_notes", lambda maya: [])
    with pytest.raises(RuntimeError, match="something else"):
        demo.main(["run", "--hosted"])
    assert stage_closed == [True]
