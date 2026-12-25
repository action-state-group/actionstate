# SPDX-License-Identifier: Apache-2.0
"""The hosted path's seed makes only Maya's profile; the on-your-Mac seed is unchanged (evidencebook-skills#566)."""
import os
import re

import pytest
import r1


@pytest.mark.parametrize("flags, called", [([], "seed"), (["--hosted"], "seed_hosted")])
def test_demo_seed_runs_the_full_seed_and_with_hosted_only_mayas_profile(monkeypatch, tmp_path, flags, called):
    import demo
    calls = []
    monkeypatch.setattr(demo.seeding, "seed", lambda home: calls.append(("seed", home)))
    monkeypatch.setattr(demo.seeding, "seed_hosted", lambda home: calls.append(("seed_hosted", home)))
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv("ARD_SELLERS", "local")  # seed --hosted sets it: setenv first so the test restores it (Codex on #681)
    assert demo.main(["seed", *flags]) == 0
    assert calls == [(called, tmp_path)]


@pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal")
def test_the_hosted_seed_makes_maya_only_and_a_second_run_changes_nothing(tmp_path, monkeypatch):
    import party as pt
    import seed
    from cast import BUYER, HELD_FROM

    monkeypatch.setenv("ARD_WITNESS", "off")  # no witness on CI's runner: the profile is the same either way
    said = []
    seed.seed_hosted(tmp_path, say=said.append)
    # only Maya's folder: no seller, sample buyer or adjudicator profile, no sample deals and no sample-held-from
    assert sorted(p.name for p in tmp_path.iterdir()) == [BUYER]
    assert not (tmp_path / HELD_FROM).exists()
    assert pt.Party(tmp_path, BUYER).exists
    assert said and said[0].startswith("Maya's profile is made")
    key = pt.Party(tmp_path, BUYER).key_id
    seed.seed_hosted(tmp_path, say=said.append)  # again: the same profile, nothing more
    assert sorted(p.name for p in tmp_path.iterdir()) == [BUYER] and pt.Party(tmp_path, BUYER).key_id == key


@pytest.mark.parametrize("flags, says", [([], "no sample history yet: run `python demo.py seed` first"),
                                         (["--hosted"], "no profile for Maya yet: run `python demo.py seed --hosted` first")])
def test_an_unseeded_run_names_the_seed_of_its_own_path(monkeypatch, capsys, tmp_path, flags, says):
    import demo
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setenv("ARD_HOME", str(tmp_path))  # empty: no profile for Maya
    monkeypatch.setenv("ARD_SELLERS", "local")  # cmd_run sets it for --hosted: setenv first so the test restores it
    assert demo.main(["run", *flags]) == 2
    assert capsys.readouterr().out.strip() == f"{says}\n{r1.text(r1.failure('not_set_up'))}"
    assert not any(tmp_path.iterdir())  # the refusal made no folder (PR 681's hand run)


@pytest.mark.parametrize("flags, says", [([], "`demo.py seed` to start over"), (["--hosted"], "`demo.py seed --hosted` to start over")])
def test_an_interrupted_run_names_the_seed_of_its_own_path(monkeypatch, capsys, tmp_path, flags, says):
    from types import SimpleNamespace

    import demo

    class Interrupted:
        def __init__(self, *a, **k):
            pass

        def discover(self):
            raise KeyboardInterrupt

        def close(self, wait=True):
            pass
    monkeypatch.setattr(demo, "Script", Interrupted)
    monkeypatch.setattr(demo.finder, "decide", lambda: None)  # the run's DNS lookup finds hosted sellers of the same build
    monkeypatch.setattr(demo.finder, "no_hosted_sellers", lambda d: None)
    monkeypatch.setattr(demo.finder, "hosted_build_problem", lambda d: None)
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setattr(demo.pt, "profile_exists", lambda home, name: True)
    monkeypatch.setattr(demo.pay, "from_env", lambda rail: None)
    monkeypatch.setenv("ARD_SELLERS", "local")
    assert demo.main(["run", *flags, "--home", str(tmp_path)]) == 130
    out = capsys.readouterr().out
    assert says in out and out.strip().splitlines()[-1] == r1.text(r1.failure("other"))


@pytest.mark.parametrize("sellers, says", [("local", "run `python demo.py seed` first"), ("hosted", "run `python demo.py seed --hosted` first")])
def test_mayas_unseeded_window_names_the_seed_of_its_own_path(monkeypatch, tmp_path, sellers, says):
    import desktop_server as ds
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv("ARD_SELLERS", sellers)
    with pytest.raises(RuntimeError, match=re.escape(says)):
        ds._seeded()


def test_runbook_dns_quotes_the_lines_a_hosted_guest_sees():
    """RUNBOOK-DNS.md quotes the listing, card and key-limit lines as the code says them (the hand run of PR 681 found them stale)."""
    from pathlib import Path

    import screens
    import wording
    text = " ".join((Path(__file__).resolve().parents[1] / "RUNBOOK-DNS.md").read_text().split())
    for line in (screens.hosted_demo_note("kestrel"), wording.hosted_card_note(15, False), wording.hosted_card_note(15, True),
                 screens.HOSTED_KEY_LIMIT, screens.HOSTED_NO_DISPUTE):
        assert " ".join(line.split()) in text, line


def _hosted_dns(monkeypatch, theirs, mine="a" * 40):
    """DNS names both sellers at hosted endpoints, each image built from ``theirs[seller]``; this computer's build is ``mine``."""
    import buyer
    import dnsaid
    import stage
    hosted = {n: f"https://{n}-svc.yzhang.io/mcp" for n in stage.MCP_PORTS}
    monkeypatch.setattr(dnsaid, "discover", lambda ports, command=None: dnsaid.Decision("dns-aid", hosted, hosted=set(hosted)))
    monkeypatch.setattr(buyer, "local_deal_commit", lambda: mine)
    monkeypatch.setattr(buyer, "seller_build_commit", lambda origin: theirs.get(origin.split("//")[1].split("-svc")[0]))


def test_the_hosted_build_check_stops_on_a_different_build_and_passes_the_same_or_an_unknown_one(monkeypatch):
    import finder
    _hosted_dns(monkeypatch, {"alder": "a" * 40, "kestrel": "b" * 40})
    said = finder.hosted_build_problem()
    assert said.startswith("The hosted demo sellers run the deal software built from evidencebook bbbbbbb, and this computer's is "
                           "built from aaaaaaa") and "set-up without --main" in said
    _hosted_dns(monkeypatch, {"alder": "a" * 40, "kestrel": "a" * 40})
    assert finder.hosted_build_problem() is None
    _hosted_dns(monkeypatch, {"alder": None, "kestrel": "a" * 40})  # unknown is not a difference
    assert finder.hosted_build_problem() is None
    _hosted_dns(monkeypatch, {"alder": "b" * 40, "kestrel": "b" * 40}, mine=None)
    assert finder.hosted_build_problem() is None


def test_no_hosted_sellers_in_dns_is_left_to_discovery(monkeypatch):
    import dnsaid
    import finder
    monkeypatch.setattr(dnsaid, "discover", lambda ports, command=None: dnsaid.Decision("registry", reasons=["DNS returned nothing"]))
    assert finder.hosted_build_problem() is None


def test_demo_seed_and_run_hosted_stop_before_anything_on_a_different_build(monkeypatch, capsys, tmp_path):
    import demo
    _hosted_dns(monkeypatch, {"alder": "b" * 40, "kestrel": "b" * 40})
    monkeypatch.setattr(demo.seeding, "seed_hosted", lambda home: (_ for _ in ()).throw(AssertionError("nothing is made")))
    monkeypatch.setattr(demo.packs, "engine", lambda: None)
    monkeypatch.setattr(demo.packs, "skills_checkout", lambda: None)
    monkeypatch.setattr(demo, "Script", lambda *a, **k: (_ for _ in ()).throw(AssertionError("nothing starts")))
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv("ARD_SELLERS", "local")  # both commands set it for --hosted: setenv first so the test restores it
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")  # the hosted run looks DNS up only when deal files go over MCP
    assert demo.main(["seed", "--hosted"]) == 2
    monkeypatch.setattr(demo.pt, "profile_exists", lambda home, name: True)
    assert demo.main(["run", "--hosted"]) == 2
    out = capsys.readouterr().out
    assert out.count("The hosted demo sellers run the deal software built from evidencebook bbbbbbb") == 2


def _open_windows():
    import importlib.util
    from pathlib import Path
    spec = importlib.util.spec_from_file_location("open_windows_566", Path(__file__).resolve().parents[1] / "goose" / "open-windows.py")
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def test_open_windows_hosted_refuses_without_mayas_profile_or_on_a_different_build(monkeypatch, capsys, tmp_path):
    ow = _open_windows()
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv("ARD_SELLERS", "local")  # main sets it from the flag: setenv first so the test restores it
    monkeypatch.setattr(ow.envhelp, "message", lambda *a, **k: None)
    monkeypatch.setattr(ow, "launch_goose", lambda *a, **k: (_ for _ in ()).throw(AssertionError("Goose does not start")))
    monkeypatch.setattr(ow.reset, "goose_running", lambda: False)
    assert ow.main(["--rail", "fake", "--hosted"]) == 2
    out = capsys.readouterr()
    assert out.err.strip() == "no profile for Maya yet: run `python demo.py seed --hosted` first" and "Opening" not in out.out
    import party
    assert not any(tmp_path.iterdir())  # the refusal made no folder (the hand run of PR 681 found maya/ and goose-* left)
    monkeypatch.setattr(party, "profile_exists", lambda home, name: True)
    _hosted_dns(monkeypatch, {"alder": "b" * 40, "kestrel": "b" * 40})
    assert ow.main(["--rail", "fake", "--hosted"]) == 2
    assert capsys.readouterr().err.startswith("The hosted demo sellers run the deal software built from evidencebook bbbbbbb")


def test_runbook_quotes_the_slow_witness_line_of_runs_9_and_10():
    """#685: the RUNBOOK gives the slow-witness form as the adjudicator's window says it, with a time; once, in Run 9 (#3252)."""
    from pathlib import Path

    import desktop_server as ds
    text = " ".join((Path(__file__).resolve().parents[1] / "RUNBOOK.md").read_text().split())
    assert text.count(ds.SLOW_STAMP_LINE) == 1
    run9, run10 = text.split("### Run 9.", 1)[1].split("### Run 10.", 1)
    assert ds.SLOW_STAMP_LINE in run9 and "The same two delays as in Run 9 are fine here." in run10.split("### Run 11.", 1)[0] and "up to an hour" in ds.SLOW_STAMP_LINE


@pytest.mark.parametrize("sent, stamped", [(False, False), (True, False), (True, True)])
def test_the_ruling_is_said_sent_only_once_sent_and_a_pending_stamp_promises_no_time_it_cannot_keep(
        monkeypatch, capsys, tmp_path, sent, stamped):
    """#685, and Codex on PR 681: a sealed ruling is not called sent before both parties were handed it."""
    import desktop_server as ds
    import wire
    from cast import ADJUDICATOR
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setattr(ds.pt, "witnessed", lambda: True)
    monkeypatch.setattr(ds.adj, "stamped", lambda home, deal: stamped)
    deal = "deal-0123456789"
    if sent:
        wire.send_json(tmp_path, ADJUDICATOR, deal, "ruling-sent", {"at": "now"})
    ds._sent_line({"ruling": {"row": "x"}, "deal_id": deal})
    out = capsys.readouterr().out.splitlines()
    if not sent:
        assert out == [ds.NOT_SENT_LINE]
    else:
        assert out == ["Sent to both parties; each enters it in its own records."] + ([] if stamped else [ds.SLOW_STAMP_LINE])


def test_runbook_quotes_the_not_sent_line():
    from pathlib import Path

    import desktop_server as ds
    text = " ".join((Path(__file__).resolve().parents[1] / "RUNBOOK.md").read_text().split())
    assert text.count(ds.NOT_SENT_LINE) == 1
    run9, run10 = text.split("### Run 9.", 1)[1].split("### Run 10.", 1)
    assert ds.NOT_SENT_LINE in run9 and "The same two delays as in Run 9 are fine here." in run10.split("### Run 11.", 1)[0]


def test_a_ruling_line_never_starts_with_the_local_witness_name(monkeypatch):
    """#686: the local witness is "the local test witness", lower case; no shown sentence starts with it."""
    import re

    import screens
    monkeypatch.setattr(screens.pt, "WITNESS_NAME", "the local test witness")
    report = {"rows": [{"id": "delivered", "status": "ruled", "ruling": {"value": "not_met", "against": "seller"}}]}
    for at in ("", "2026-12-01T10:00:00Z"):
        for line in screens.ruled_for_seller(report, at):
            assert not re.search(r"(^|[.!?] )the local test witness", line), line


def test_a_sellers_published_offer_line_names_no_key_fingerprint(monkeypatch, tmp_path):
    """#679 item 3, Sherlock2's words: the shop's offer, signed with the shop's key; no "commitment", no fingerprint."""
    from types import SimpleNamespace

    import flow
    key = "4b2c1fee" + "0" * 56
    agent = flow.SellerAgent.__new__(flow.SellerAgent)
    agent.name, agent.home, agent.log = "kestrel", tmp_path, []
    agent._lock = __import__("threading").Lock()
    agent.party = SimpleNamespace(notes=lambda kind: [1], node=None, key_id=key)
    monkeypatch.setattr(flow.cm, "build", lambda node, settings: ({"key_id": key, "lcap": {"policy_uri": "p.json"}}, b"{}"))
    monkeypatch.setattr(flow.ard, "commitment_octets", lambda doc: b"{}")
    agent.advertise()
    line = agent.log[-1].split("  ", 1)[1]
    assert line == "your shop published its offer at 1 sat, signed with your shop's key"
    assert "4b2c1fee" not in line and "commitment" not in line
