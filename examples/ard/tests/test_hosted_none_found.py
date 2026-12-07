# SPDX-License-Identifier: Apache-2.0
"""`demo.py run --hosted` when DNS finds no hosted seller (evidencebook-skills#980): the refusal sentence, no traceback."""
from types import SimpleNamespace

import pytest

import demo
import dnsaid

pt = demo.pt


@pytest.fixture
def stage_closed(tmp_path, monkeypatch):
    """A hosted terminal run up to discovery, with the empty-DNS input of test_dnsaid.py; returns the stage's closes."""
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


def test_no_hosted_sellers_ends_the_run_with_the_refusal_sentence(stage_closed, monkeypatch, capsys):
    # an earlier deal whose pending ruling cannot be entered: the refused run leaves it for the next run, so it cannot
    # turn the refusal into a traceback
    monkeypatch.setattr(demo.buyer, "deals_from_notes", lambda maya: [SimpleNamespace(seller="kestrel")])
    monkeypatch.setattr(demo.flow, "enter_rulings", lambda *a: (_ for _ in ()).throw(pt.Refused("ruling refused")))

    assert demo.main(["run", "--hosted"]) == 2

    out = capsys.readouterr().out
    assert out.endswith("--hosted, but no hosted sellers were found: no records. Nothing was searched on this computer; "
                        "open the windows without --hosted for the run on your own Mac.\n")
    assert stage_closed == [True]


def test_another_runtime_error_from_discovery_is_not_swallowed(stage_closed, monkeypatch):
    def broken(*a, **k):
        raise RuntimeError("something else")
    monkeypatch.setattr(demo.finder, "find", broken)
    monkeypatch.setattr(demo.buyer, "deals_from_notes", lambda maya: [])
    with pytest.raises(RuntimeError, match="something else"):
        demo.main(["run", "--hosted"])
    assert stage_closed == [True]
