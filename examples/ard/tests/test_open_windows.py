# SPDX-License-Identifier: Apache-2.0
"""``goose/open-windows.py`` opens the sellers first and Maya last, then tiles the windows with the enabled Quarters of
the Move & Resize menu and reads their frames back; a tile that fails, or that the frames show did not happen, prints
one line with what it read, the permission to grant and the manual fallback, and never fails the open.
No Goose and no osascript run: ``subprocess.run`` is recorded."""
from __future__ import annotations

import importlib.util
import json
import plistlib
import shlex
import subprocess
import types
from pathlib import Path

import sys
import pytest

HERE = Path(__file__).resolve().parents[1]
_spec = importlib.util.spec_from_file_location("open_windows_tile", HERE / "goose" / "open-windows.py")
ow = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(ow)


#: The four windows in the quarters of a 1352x848 screen, front to back: what the enabled Quarters gave on Goose 1.59.2
#: (2026-11-26).
TILED = "0 30 676 409\n676 30 676 409\n0 439 676 409\n676 439 676 409\n"
#: What the disabled Quarters heading left: every window at one frame.
STACKED = "676 439 676 409\n" * 4


@pytest.fixture
def calls(monkeypatch, tmp_path):
    """Every subprocess.run the script makes, with a link per role and no waiting; osascript answers as ``result``."""
    class Made(list):
        result: dict

    made = Made()
    result = {"code": 0, "stderr": "", "raise": None, "layout": TILED}

    def run(cmd, **kw):
        made.append(list(cmd))
        if cmd[0] == "osascript":
            if result["raise"]:
                raise result["raise"]
            stdout = result["layout"] if list(cmd) == ow.LAYOUT else ""
            return types.SimpleNamespace(returncode=result["code"], stdout=stdout, stderr=result["stderr"])
        return types.SimpleNamespace(returncode=0, stdout="", stderr="")

    monkeypatch.setattr(ow.subprocess, "run", run)
    monkeypatch.setattr(ow.time, "sleep", lambda s: None)
    monkeypatch.setattr(ow, "link", lambda role, rail, placeholders=False, open_pages=False: f"goose://recipe?config={role}")
    monkeypatch.setattr(ow.envhelp, "message", lambda *a, **k: None)
    monkeypatch.setattr(ow, "recipe", lambda role, rail, placeholders=False, open_pages=False: {"title": role, "open_pages": open_pages})
    monkeypatch.setattr(ow, "to_link", lambda r: f"goose://recipe?config={r['title']}")
    monkeypatch.setattr(ow.reset, "_hashes", lambda user=None: tmp_path / "recipe_hashes")  # nothing trusted yet
    monkeypatch.setattr(ow.reset, "note_trust", lambda recipes, root: made.append(["note", [r["title"] for r in recipes], str(root)]))
    # Goose is not running until the script starts it with `open -a Goose`
    monkeypatch.setattr(ow.reset, "goose_running", lambda: any(c[:3] == ["open", "-a", "Goose"] for c in made))
    monkeypatch.setattr(ow, "recent_dirs_file", lambda: tmp_path / "goose-userdata" / "recent-dirs.json")
    monkeypatch.setenv("ARD_GOOSE_ROOT", str(tmp_path / "goose-root"))
    monkeypatch.setenv("ARD_HOME", str(tmp_path / "home"))
    acp = tmp_path / "acp" / "node_modules" / ".bin"
    acp.mkdir(parents=True)
    (acp / "claude-agent-acp").write_text("#!/bin/sh\n")
    monkeypatch.setenv("ARD_ACP_PREFIX", str(tmp_path / "acp"))
    # the demo Goose set to Claude Code ACP, with no system layer and nothing in launchd's environment (#340)
    (tmp_path / "goose-root" / "config").mkdir(parents=True)
    (tmp_path / "goose-root" / "config" / "config.yaml").write_text("active_provider: claude-acp\n")
    monkeypatch.setattr(ow, "SYSTEM_CONFIG", tmp_path / "no-system.yaml")
    monkeypatch.setattr(ow, "launchd_env", lambda name: "")
    made.result = result
    started = []  # every look finds one server more than the last: each window loads at once
    monkeypatch.setattr(ow, "server_pids", lambda role: started.append(role) or set(map(str, range(len(started)))))
    monkeypatch.setattr(ow, "GOOSE_PLIST", tmp_path / "Info.plist")
    _installed("1.59.2")  # the pinned Goose
    return made


def test_the_sellers_open_first_maya_last_then_the_windows_are_tiled(calls, capsys):
    assert ow.main(["--rail", "fake"]) == 0
    assert calls[0][:2] == ["note", ["alder", "kestrel", "adjudicator", "maya"]]  # the trust note comes before any window can be trusted
    assert calls[0][2].endswith("goose-root")  # in the demo's Goose root, which every home shares and reset keeps
    assert calls[1][:4] == ["open", "-a", "Goose", "--env"] and calls[1][4].startswith("GOOSE_PATH_ROOT=")
    assert calls[1][4].endswith("goose-root")  # the demo's own Goose root, never the user's ~/.config/goose
    import json as _json
    assert calls[1][5] == "--env" and calls[1][6].startswith("GOOSE_SEARCH_PATHS=")
    assert _json.loads(calls[1][6].split("=", 1)[1]) == [str(ow.LOCKED_DIR)]  # the demo's locked adapter (#276)
    assert calls[1][7:11] == ["--env", f"ARD_ACP_PREFIX={ow.acp_prefix()}", "--env", f"ARD_PYTHON={ow.sys.executable}"]
    # Goose starts on Aldermoss's link, so it opens no window of its own (#322); then the other three, Maya last
    assert calls[1][-1] == "goose://recipe?config=alder"
    assert [c[1] for c in calls[2:5]] == [f"goose://recipe?config={r}" for r in ("kestrel", "adjudicator", "maya")]
    assert calls[5] == ow.TILE and calls[6] == ow.LAYOUT and len(calls) == 7  # the click, then the frames read back
    # the enabled Quarters under Arrange: the first item of that name is a disabled heading, and clicking it did nothing
    assert 'whose name is "Quarters" and enabled is true' in ow.TILE[-1]
    assert all('tell application "System Events"' in line for line in ow.TILE[2::2])  # one permission: System Events only
    assert ow.LAYOUT[2].startswith('tell application "System Events"')
    out = capsys.readouterr()
    assert out.err == "" and out.out.endswith("tiled the four windows in quarters (read back from the screen)\n")


@pytest.mark.parametrize("code,stderr,exc,why,grant", [
    (1, "execution error: osascript is not allowed assistive access. (-1719)", None, "not allowed assistive access", True),
    (1, "execution error: Not authorized to send Apple events to System Events. (-1743)", None, "(-1743)", True),
    (0, "", subprocess.TimeoutExpired("osascript", 30), "timed out", True),  # a pending permission prompt
    (1, "execution error: Can't get menu item \"Quarters\".\n(-1728)", None, "Can't get menu item", False),
    (1, "", None, "osascript exit 1", False),
    (0, "", FileNotFoundError("osascript"), "osascript", False),
])
def test_a_failed_tile_prints_one_line_with_the_manual_fallback_and_the_open_still_succeeds(calls, capsys, code, stderr, exc, why, grant):
    calls.result.update(code=code, stderr=stderr, **{"raise": exc})
    assert ow.main(["--rail", "fake"]) == 0
    assert sum(c[0] == "osascript" for c in calls) == 6  # the first try and two retries, 10 s apart, each reading the frames
    err = capsys.readouterr().err.splitlines()
    assert len(err) == 5 and all("trying again in 10 s" in line for line in err[:2])
    assert why in err[2]  # the message on one line even when osascript printed two
    assert ("System Settings, Privacy & Security, Accessibility" in err[2]) is grant  # the grant only for a permission
    assert err[2].endswith("Window, Move & Resize, then Quarters under Arrange (the Quarters above Top Left is only a heading).")
    assert err[3] == "" and shlex.split(err[4]) == [*ow.TILE, ">/dev/null"]  # a blank line, then the exact command to paste


def test_a_tile_that_works_on_a_retry_prints_only_the_retry_note(calls, capsys, monkeypatch):
    answers = iter([(False, "not allowed assistive access (-1719)", True), (True, "", False)])
    monkeypatch.setattr(ow, "_tile_once", lambda: next(answers))
    assert ow.main(["--rail", "fake"]) == 0
    err = capsys.readouterr().err.splitlines()
    assert err == ["could not tile the windows yet (not allowed assistive access (-1719)); trying again in 10 s: "
                   "allow the access macOS asks for."]


def _installed(version: str) -> None:
    ow.GOOSE_PLIST.write_bytes(plistlib.dumps({"CFBundleShortVersionString": version}))


def _new_windows(calls, monkeypatch, fronts):
    """osascript's reads of FRONT answer ``fronts(n)`` for the n-th one; everything else is the fixture's."""
    fixture, reads = ow.subprocess.run, []

    def run(cmd, **kw):
        if list(cmd) == ow.FRONT:
            reads.append(cmd)
            return types.SimpleNamespace(returncode=0, stdout=fronts(len(reads)), stderr="")
        return fixture(cmd, **kw)

    monkeypatch.setattr(ow.subprocess, "run", run)


def _links(calls):
    return [c[1] if c[0] == "open" and c[1] != "-a" else c[-1] for c in calls if c[0] == "open"]


def test_a_goose_that_reuses_windows_is_asked_for_a_new_one_before_each_further_link(calls, capsys, monkeypatch):
    _installed("1.64.0")
    _new_windows(calls, monkeypatch, lambda n: f"true {n + 1}\n")
    assert ow.main([]) == 0
    first, *rest = [f"goose://recipe?config={role}" for role in ow.roles()]
    assert _links(calls) == [first, *(link for r in rest for link in (ow.NEW_WINDOW, r))]
    assert ow.DO_NOT_CLICK in capsys.readouterr().out


@pytest.mark.parametrize("version", ["1.59.2", "1.61.1"])
def test_an_older_goose_is_sent_the_links_alone(calls, version):
    _installed(version)
    assert ow.main([]) == 0
    assert _links(calls) == [f"goose://recipe?config={role}" for role in ow.roles()]


@pytest.mark.parametrize("front", ["false 2\n", "true 1\n"])
def test_no_new_window_in_front_stops_before_the_link_that_would_replace_one(calls, capsys, monkeypatch, front):
    _installed("1.64.0")
    _new_windows(calls, monkeypatch, lambda n: front)
    assert ow.main([]) == 1
    assert _links(calls) == [f"goose://recipe?config={ow.roles()[0]}", ow.NEW_WINDOW]
    assert ow.NOT_NEW in capsys.readouterr().err


def test_no_permission_to_read_the_windows_stops_and_says_how_to_allow_it(calls, capsys, monkeypatch):
    _installed("1.64.0")
    calls.result.update(code=1, stderr="osascript is not allowed assistive access. (-1719)")
    assert ow.main([]) == 1
    assert ow.GRANT in capsys.readouterr().err


@pytest.mark.parametrize("plist", [None, b"not a plist", b'<?xml version="1.0"?><plist version="1.0"><dict><key>CF',
                                   plistlib.dumps({"CFBundleShortVersionString": "1"})])
def test_an_unreadable_goose_version_opens_nothing_and_says_so(calls, capsys, plist):
    ow.GOOSE_PLIST.unlink()
    if plist is not None:
        ow.GOOSE_PLIST.write_bytes(plist)
    assert ow.main([]) != 0
    assert _links(calls) == []
    assert ow.NO_VERSION.format(plist=ow.GOOSE_PLIST) in capsys.readouterr().err


@pytest.mark.parametrize("args", [["--print"], ["--only", "maya"]])
def test_print_and_a_single_window_tile_nothing(calls, args):
    assert ow.main(["--rail", "fake", *args]) == 0
    assert all(c[0] != "osascript" for c in calls)
    assert any(c[0] == "note" for c in calls) is (args[0] == "--only")  # --print opens nothing, so it notes nothing


def test_a_running_goose_is_refused_and_nothing_opens(calls, capsys, monkeypatch):
    # a running Goose (the user's own) would take the recipes into its own settings
    monkeypatch.setattr(ow.reset, "goose_running", lambda: True)
    assert ow.main(["--rail", "fake"]) == 2
    assert calls == []
    assert "Goose Desktop is running: quit it first" in capsys.readouterr().err


def test_goose_only_starts_the_demo_goose_and_opens_no_window(calls, capsys):
    assert ow.main(["--goose-only"]) == 0
    assert [c[:4] for c in calls] == [["open", "-a", "Goose", "--env"]]
    assert not any(a.startswith("goose://") for a in calls[0])  # the settings only: Goose opens its own window
    assert "started the demo's own Goose on" in capsys.readouterr().out


def test_a_goose_root_inside_the_demo_home_is_refused(calls, capsys, monkeypatch, tmp_path):
    # reset deletes the demo home: the provider setup must not live there
    monkeypatch.setenv("ARD_GOOSE_ROOT", str(tmp_path / "home" / "goose"))
    assert ow.main(["--rail", "fake"]) == 2 and calls == []
    assert "inside the demo home" in capsys.readouterr().err


def test_the_default_goose_root_is_outside_the_default_home():
    root, home = Path(ow.GOOSE_ROOT_DEFAULT).expanduser(), Path(ow.reset.DEFAULT_HOME).expanduser()
    assert home not in root.parents and root != home


def test_a_missing_demo_adapter_refuses_with_the_pinned_local_install(calls, capsys, tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_ACP_PREFIX", str(tmp_path / "no-acp"))
    assert ow.main(["--rail", "fake"]) == 1  # the windows need the adapter with Claude Code ACP (#340)
    assert not any(c[:3] == ["open", "-a", "Goose"] for c in calls)
    err = capsys.readouterr().err
    assert f"npm install --prefix {tmp_path / 'no-acp'} @agentclientprotocol/claude-agent-acp@{ow.ACP_PIN}" in err
    assert "never npm install -g" in err and " -g " not in ow.acp_install()


def test_the_search_path_env_is_valid_json_with_an_expanded_absolute_path(calls, monkeypatch):
    # Goose parses GOOSE_SEARCH_PATHS from the environment as JSON; a literal $HOME or ~ would never resolve
    import json as _json

    monkeypatch.delenv("ARD_ACP_PREFIX")
    monkeypatch.setattr(ow, "acp_prefix", lambda: Path(ow.ACP_PREFIX_DEFAULT).expanduser())
    monkeypatch.setattr(ow.Path, "exists", lambda self: True)
    assert ow.main(["--goose-only"]) == 0
    value = next(arg for arg in calls[0] if arg.startswith("GOOSE_SEARCH_PATHS="))
    paths = _json.loads(value.split("=", 1)[1])
    assert isinstance(paths, list) and len(paths) == 1
    assert Path(paths[0]).is_absolute() and "$" not in paths[0] and "~" not in paths[0]
    assert paths[0].endswith("examples/ard/goose/locked")
    prefix = next(arg for arg in calls[0] if arg.startswith("ARD_ACP_PREFIX="))
    assert prefix.endswith("ard-demo/acp") and "~" not in prefix and "$" not in prefix


def test_a_recipe_reset_could_not_clear_opens_nothing(calls, capsys, monkeypatch):
    def refuse(recipes, root):
        raise ValueError("trust_hash covers the demo's recipe shape only")
    monkeypatch.setattr(ow.reset, "note_trust", refuse)
    assert ow.main(["--rail", "fake"]) == 2
    assert calls == []  # no Goose started, no window opened
    assert "the demo's recipe shape only; nothing was opened" in capsys.readouterr().err


def test_no_window_is_opened_with_a_spending_limit(monkeypatch):
    # evidencebook-skills#361: the limit is only the one the person confirms in chat, so nothing where the windows are
    # opened sets one, even a variable left over from an earlier version
    for var, value in (("CAPSULE_ENGINE", "/e"), ("ARD_EVIDENCEBOOK", "/b"), ("CAPSULECTL_DEAL", "/d"), ("ARD_LIMIT_MSAT", "2000")):
        monkeypatch.setenv(var, value)
    monkeypatch.setattr(ow, "instructions", lambda role, rail, env=None: "")
    for role in ("maya", "alder", "kestrel", "adjudicator"):
        assert not any("LIMIT" in a for a in ow.recipe(role, "fake")["extensions"][0]["args"])


def test_stacked_windows_are_reported_as_read_not_as_tiled(calls, capsys):
    # #322: osascript exits 0 whatever the click did; the frames read back decide
    calls.result["layout"] = STACKED
    assert ow.main(["--rail", "fake"]) == 0
    # the first try and two retries, each reading the frames while the windows may still move
    assert [c for c in calls if c[0] == "osascript"] == ([ow.TILE] + [ow.LAYOUT] * ow.SETTLE_READS) * 3
    out = capsys.readouterr()
    assert "tiled the four windows" not in out.out
    err = out.err.splitlines()
    assert len(err) == 5 and all("trying again in 10 s." in line for line in err[:2])
    assert err[2].startswith("could not tile the windows (the four windows are not in quarters).")
    assert "676" not in out.err  # no raw coordinate reaches the person (#1146)
    assert "System Settings" not in err[2]  # not a permission
    assert shlex.split(err[4]) == [*ow.TILE, ">/dev/null"]


def test_a_read_back_without_permission_asks_for_it(calls, capsys, monkeypatch):
    def run(cmd, **kw):
        calls.append(list(cmd))
        if list(cmd) == ow.LAYOUT:
            return types.SimpleNamespace(returncode=1, stdout="", stderr="osascript is not allowed assistive access. (-1719)")
        return types.SimpleNamespace(returncode=0, stdout="", stderr="")
    monkeypatch.setattr(ow.subprocess, "run", run)
    assert ow.tile(say=lambda line: None).startswith(
        "could not tile the windows (could not read the windows back: osascript is not allowed assistive access. (-1719)). "
        "Turn on your terminal app in System Settings")


SHORT = [(0, 30, 676, 400), (676, 30, 676, 400), (0, 344, 676, 400), (676, 344, 676, 400)]  # the 2026-12-01 hand run
Q = [(0, 30, 676, 409), (676, 30, 676, 409), (0, 439, 676, 409), (676, 439, 676, 409)]


@pytest.mark.parametrize("seen,problem", [
    (Q, None),
    ([Q[3], Q[0], Q[2], Q[1]], None),  # any order: Maya's in front wherever Quarters put her
    # a display left of the main one, and quarters that share an edge point or two (an odd-sized screen)
    ([(-1512, 25, 757, 450), (-757, 25, 757, 450), (-1512, 474, 757, 450), (-757, 474, 757, 450)], None),
    # macOS's margins between tiled windows
    ([(8, 38, 660, 393), (684, 38, 660, 393), (8, 447, 660, 393), (684, 447, 660, 393)], None),
    ([(676, 439, 676, 409)] * 4, "the four windows are not in quarters"),
    # side by side but not quarters: a row of four, and four small windows in the corners of the screen
    ([(0, 30, 338, 818), (338, 30, 338, 818), (676, 30, 338, 818), (1014, 30, 338, 818)], "the four windows are not in quarters"),
    ([(0, 30, 200, 150), (1152, 30, 200, 150), (0, 698, 200, 150), (1152, 698, 200, 150)], "the four windows are not in quarters"),
    ([*Q[:3], (100, 100, 676, 409)], "the four windows are not in quarters"),
    # #736: a screen too short for two rows of Goose's smallest windows (400): the rows overlap by what is missing, and that
    # is as tiled as the screen allows
    (SHORT, None),
    # the same overlap with windows taller than Goose's smallest are not forced by the screen: not a tile
    ([(0, 30, 676, 409), (676, 30, 676, 409), (0, 400, 676, 409), (676, 400, 676, 409)], "the four windows are not in quarters"),
    # nearly stacked windows are not a short screen's rows, whatever their bounding box says
    ([(0, 30, 676, 400), (300, 30, 676, 400), (0, 31, 676, 400), (300, 31, 676, 400)], "the four windows are not in quarters"),
    ([(0, 30, 676, 400), (676, 30, 676, 400), (0, 31, 676, 400), (676, 31, 676, 400)], "the four windows are not in quarters"),
    # side by side windows that overlap are never excused, whatever their height
    ([(0, 30, 676, 400), (300, 30, 676, 400), (0, 344, 676, 400), (676, 344, 676, 400)], "the four windows are not in quarters"),
    ([*Q[:3], (676, 439, 0, 0)], "a window has no size"),
    # Goose's own launch window (or one the person opened) is not one of the four: the tile cannot be judged
    ([*Q, (676, 439, 676, 409)], "Goose shows 5 windows, not four"),
    (Q[:3], "Goose shows 3 windows, not four"),
    ([], "Goose shows 0 windows, not four"),
])
def test_layout_problem(seen, problem):
    got = ow.layout_problem(seen)
    assert got is None if problem is None else got.startswith(problem)


def test_frames_reads_the_layout_lines():
    assert ow.frames("0 30 676 409\n676 30 676 409\n\n") == [(0, 30, 676, 409), (676, 30, 676, 409)]
    assert ow.frames("-1352 25 676 409\n") == [(-1352, 25, 676, 409)]  # a display left of the main one


def test_an_unreadable_read_back_is_reported_not_raised(calls, capsys):
    calls.result["layout"] = "missing value\n"
    assert ow.main(["--rail", "fake"]) == 0
    err = capsys.readouterr().err
    assert "could not tile the windows (could not read the windows back)" in err and "missing value" not in err


def test_a_recipe_goose_already_trusts_is_named_before_its_window_opens(calls, capsys, tmp_path):
    # #322: Goose 1.59.2 skips the Trust prompt only for a recipe whose trust file exists
    (tmp_path / "recipe_hashes").mkdir()
    (tmp_path / "recipe_hashes" / f"{ow.reset.trust_hash({'title': 'maya'})}.hash").write_text("2026-11-26T19:40:00Z")
    assert ow.main(["--rail", "fake"]) == 0
    err = capsys.readouterr().err
    assert err.startswith("Goose already trusts these recipes, so their windows open with no Trust and Execute prompt: "
                          "maya. On the simulated rail that is fine: go on. To be asked again, repeat RUNBOOK steps 3 to 7 "
                          "(\"Quit Goose and reset\" to \"Click Trust and Execute in every window\"). On the real rail, Maya's "
                          "window must show the prompt, so repeat them with the changes under \"Each real run\".")
    assert [c[1] for c in calls if c[0] == "open" and c[1].startswith("goose://")][-1].endswith("maya")  # still opens


def test_the_steps_the_trusted_message_names_are_the_runbooks_own_headings():
    # #653: the message cites RUNBOOK steps 3 to 7 by their titles; a retitled or renumbered step must fail here
    runbook = (Path(__file__).resolve().parents[1] / "RUNBOOK.md").read_text()
    assert "### 3. Quit Goose and reset\n" in runbook and "### 7. Click Trust and Execute in every window\n" in runbook
    assert "**Each real run.**" in runbook
    assert "steps 3 to 7 (\"Quit Goose and reset\" to \"Click Trust and Execute in every window\")" in ow.TRUSTED
    assert "Before each run" not in ow.TRUSTED


def test_frames_still_moving_are_read_again_before_the_click_is_repeated(calls, capsys, monkeypatch):
    reads = iter([STACKED, "0 30 900 600\n500 30 676 409\n0 439 676 409\n676 439 676 409\n", TILED])
    monkeypatch.setattr(ow, "_osascript", lambda cmd: ((next(reads) if cmd == ow.LAYOUT else ""), "", False))
    assert ow.tile(say=lambda line: pytest.fail(line)) is None  # tiled on the third read of one click


def test_a_read_back_that_times_out_asks_for_the_permission(calls, monkeypatch):
    def run(cmd, **kw):
        if list(cmd) == ow.LAYOUT:
            raise subprocess.TimeoutExpired("osascript", 30)
        return types.SimpleNamespace(returncode=0, stdout="", stderr="")
    monkeypatch.setattr(ow.subprocess, "run", run)
    msg = ow.tile(say=lambda line: None)
    assert msg.startswith("could not tile the windows (could not read the windows back: ") and "Accessibility" in msg


@pytest.mark.parametrize("value, opens", [(None, True), ("1", True), ("0", False)])
def test_the_desktop_windows_open_their_pages_unless_the_shell_says_0(calls, monkeypatch, value, opens):
    # A person's Goose Desktop run opens the card and receipt pages; ARD_OPEN_PAGES=0 keeps them closed (#465).
    if value is None:
        monkeypatch.delenv("ARD_OPEN_PAGES", raising=False)
    else:
        monkeypatch.setenv("ARD_OPEN_PAGES", value)
    made = []
    monkeypatch.setattr(ow, "recipe", lambda role, rail, placeholders=False, open_pages=False:
                        made.append(open_pages) or {"title": role})
    assert ow.main(["--rail", "fake"]) == 0
    assert made == [opens] * 4


def test_hosted_flag_opens_only_maya_and_hands_the_choice_to_her_recipe(calls, monkeypatch):
    """--hosted (RUNBOOK-DNS.md) is the person's choice of the hosted-sellers path (evidencebook-skills#552); no variable is typed."""
    import os
    monkeypatch.setenv("ARD_SELLERS", "local")  # registers the restore: main() sets the variable in this process
    monkeypatch.delenv("ARD_SELLERS")
    monkeypatch.setattr(ow, "hosted_problem", lambda home: None)  # Maya's profile and the build: test_seed_hosted.py (#566)
    assert ow.main(["--hosted"]) == 0
    assert os.environ["ARD_SELLERS"] == "hosted"
    real = importlib.util.module_from_spec(spec := importlib.util.spec_from_file_location(
        "open_windows_real", Path(__file__).resolve().parents[1] / "goose" / "open-windows.py"))
    spec.loader.exec_module(real)
    env = {"CAPSULE_ENGINE": "x", "ARD_EVIDENCEBOOK": "y", "CAPSULECTL_DEAL": "z", "ARD_SELLERS": "hosted"}
    assert "ARD_SELLERS=hosted" in repr(real.recipe("maya", "fake", environ=env))
    assert sum(1 for c in calls if c[0] == "note") == 1  # one window: Maya's
    monkeypatch.setenv("ARD_SELLERS", "hosted")  # one left in the shell never decides: without the flag the run is local
    ow.main(["--rail", "fake", "--print"])
    assert os.environ["ARD_SELLERS"] == "local"
    with pytest.raises(SystemExit):
        ow.main(["--hosted", "--only", "alder"])


def test_a_tile_on_a_locked_screen_says_so_and_not_accessibility(calls, capsys, monkeypatch):
    """PR 681's hand run: with the screen locked the tile failed and the message sent the person to Accessibility."""
    calls.result.update(code=1, stderr="execution error: Not authorized to send Apple events to System Events. (-1743)",
                        **{"raise": None})
    monkeypatch.setattr(ow, "screen_locked", lambda: True)
    assert ow.main(["--rail", "fake"]) == 0
    err = capsys.readouterr().err.splitlines()
    assert err[0] == "could not tile the windows yet (the screen is locked); trying again in 10 s."
    assert err[2] == "could not tile the windows: " + ow.LOCKED and "Accessibility" not in " ".join(err)
    assert err[3] == "" and shlex.split(err[4]) == [*ow.TILE, ">/dev/null"]


@pytest.mark.parametrize("out, locked", [('    | "CGSSessionScreenIsLocked"=Yes\n', True), ('    | "kCGSSessionOnConsoleKey"=Yes\n', False)])
def test_screen_locked_reads_the_console_session(monkeypatch, out, locked):
    monkeypatch.setattr(ow.subprocess, "run", lambda cmd, **kw: types.SimpleNamespace(returncode=0, stdout=out, stderr=""))
    assert ow.screen_locked() is locked


def test_the_hosted_buyer_recipe_names_dns_aid_not_the_local_registry():
    """PR 681's hand run: the hosted recipe's preview said "a local stand-in registry" at 127.0.0.1."""
    real = importlib.util.module_from_spec(spec := importlib.util.spec_from_file_location(
        "open_windows_hosted_text", Path(__file__).resolve().parents[1] / "goose" / "open-windows.py"))
    spec.loader.exec_module(real)
    hosted = real.instructions("maya", "fake", env={"ARD_SELLERS": "hosted"})
    assert "DNS-AID on yzhang.io" in hosted and "stand-in registry" not in hosted and "127.0.0.1" not in hosted
    local = real.instructions("maya", "fake", env={})
    assert "(a local stand-in registry, run by the operator)" in local


def test_a_zone_override_is_in_the_hosted_recipe_and_the_opening_line(calls, monkeypatch, capsys):
    """One zone, dnsaid's (#788): the recipe's facts and the opening line never name different ones."""
    monkeypatch.setattr(ow, "hosted_problem", lambda home: None)
    monkeypatch.setenv("ARD_DNSAID_DOMAIN", "example.org")
    assert ow.main(["--hosted"]) == 0
    said = capsys.readouterr().out
    assert "(example.org)" in said and "yzhang.io" not in said
    spec = importlib.util.spec_from_file_location("ow_zone", Path(__file__).resolve().parents[1] / "goose" / "open-windows.py")
    spec.loader.exec_module(real := importlib.util.module_from_spec(spec))
    facts = real.instructions("maya", "fake", env={"ARD_SELLERS": "hosted", "ARD_DNSAID_DOMAIN": "example.net"})
    assert "DNS-AID on example.net" in facts and "yzhang.io" not in facts  # from the env given, not the process's
    assert "not Action State's demo sellers, and Action State has not checked who runs them" in facts
    assert "run by Action State" not in facts
    ours = real.instructions("maya", "fake", env={"ARD_SELLERS": "hosted"})
    assert "(demo sellers run by Action State)" in ours


def test_a_short_screen_is_tiled_as_far_as_it_allows_and_says_so(calls, capsys):
    # #736: four 676x400 windows overlapping by 86 points were reported as "could not tile" on every run
    calls.result["layout"] = "0 30 676 400\n676 30 676 400\n0 344 676 400\n676 344 676 400\n"
    assert ow.main(["--rail", "fake"]) == 0
    out = capsys.readouterr()
    assert out.err == "" and sum(c == ow.TILE for c in calls) == 1  # no retry
    assert "as far as this screen allows" in out.out and "overlap the bottom two by 86 points" in out.out
    assert "Click a window to bring it forward" in out.out


def test_tile_note_is_none_without_an_overlap():
    assert ow.tile_note(Q) is None
    assert "86 points" in ow.tile_note(SHORT)


def test_the_hosted_line_states_the_per_buyer_limit_and_a_real_rail_is_refused(calls, monkeypatch, capsys):
    """#757, #2133: the hosted sellers take 3 deals in 24 hours from one buyer, in US dollars, payment simulated."""
    monkeypatch.setenv("ARD_SELLERS", "local")
    monkeypatch.setenv("ARD_RAIL", "x")  # main sets it: register it first so the teardown restores it
    monkeypatch.setattr(ow, "hosted_problem", lambda home: None)
    assert ow.main(["--hosted"]) == 0
    said = capsys.readouterr().out
    assert "Each seller takes 3 deals in 24 hours from one buyer. You cannot dispute a deal in the guest run." in said
    assert "buys one deal" not in said
    env = {"CAPSULE_ENGINE": "x", "ARD_EVIDENCEBOOK": "y", "CAPSULECTL_DEAL": "z", "ARD_DNSAID_DOMAIN": "example.org"}
    spec = importlib.util.spec_from_file_location("ow_real", Path(__file__).resolve().parents[1] / "goose" / "open-windows.py")
    spec.loader.exec_module(real := importlib.util.module_from_spec(spec))
    assert "ARD_DNSAID_DOMAIN=example.org" in repr(real.recipe("maya", "fake", environ=env))
    for rail in ("lightning", "local", "fake"):  # the msat rails
        with pytest.raises(SystemExit):
            ow.main(["--rail", rail, "--hosted"])
        assert ow.wording.HOSTED_DOLLARS_ONLY in capsys.readouterr().err


def test_a_failed_click_with_the_windows_already_in_quarters_is_tiled(calls, capsys, monkeypatch):
    """The click failed (no menu bar yet) while the windows stood in quarters, and the run said "could not tile"."""
    monkeypatch.setattr(ow, "_osascript", lambda cmd: (TILED, "", False) if cmd == ow.LAYOUT
                        else (None, "System Events: Can't get menu bar 1", False))
    assert ow.tile(say=lambda line: pytest.fail(line)) is None


def test_goose_opens_its_windows_in_the_demos_own_folder_not_the_last_used_one(calls, tmp_path):
    """evidencebook-skills#1155: Goose takes the first entry of its recent folders for every window, so the demo's empty
    folder goes first, the others stay, and it is not listed twice."""
    import json
    recent = ow.recent_dirs_file()
    recent.parent.mkdir(parents=True)
    work = (tmp_path / "goose-root" / "work").resolve()
    recent.write_text(json.dumps({"dirs": ["/old/clone", str(work)]}))
    assert ow.main(["--rail", "fake"]) == 0
    assert json.loads(recent.read_text())["dirs"] == [str(work), "/old/clone"]
    assert work.is_dir() and not list(work.iterdir())


@pytest.mark.parametrize("tty", [True, False])
def test_windows_on_another_rail_than_the_seeded_history_are_refused_before_anything_opens(
        calls, capsys, monkeypatch, tmp_path, tty):
    monkeypatch.setattr(sys.stdout, "isatty", lambda: tty)
    (tmp_path / "home").mkdir()
    (tmp_path / "home" / ow.cast.SEED_RAIL).write_text("ucp")
    assert ow.main(["--rail", "fake"]) == 2
    assert calls == []
    out, err = capsys.readouterr()
    assert "made on the ucp rail" in err and "windows would run on the fake rail" in err and "--rail ucp" in err
    assert ("Record keeping is not set up" in out) is not tty  # a person at a terminal reads the refusal alone


def test_windows_open_when_nothing_is_seeded_yet(calls):
    assert ow.main(["--rail", "fake"]) == 0


def test_windows_open_on_the_rail_the_history_was_seeded_on(calls, tmp_path):
    (tmp_path / "home").mkdir()
    (tmp_path / "home" / ow.cast.SEED_RAIL).write_text("fake")
    assert ow.main(["--rail", "fake"]) == 0


def test_windows_on_another_rail_of_the_same_currency_open(calls, tmp_path):
    (tmp_path / "home").mkdir()
    (tmp_path / "home" / ow.cast.SEED_RAIL).write_text("lightning")
    assert ow.main(["--rail", "fake"]) == 0


def test_an_unreadable_rail_file_is_refused_in_one_line(calls, capsys, tmp_path):
    (tmp_path / "home").mkdir()
    (tmp_path / "home" / ow.cast.SEED_RAIL).write_bytes(b"\xff\xfe")
    assert ow.main(["--rail", "fake"]) == 2
    assert calls == [] and "cannot be read" in capsys.readouterr().err



def test_the_default_rail_is_refused_for_a_history_seeded_on_a_msat_rail(calls, capsys, tmp_path):
    (tmp_path / "home").mkdir()
    (tmp_path / "home" / ow.cast.SEED_RAIL).write_text("fake")
    assert ow.main([]) == 2
    assert calls == [] and "made on the fake rail" in capsys.readouterr().err


@pytest.mark.parametrize("set_", [True, False])
def test_the_windows_are_told_the_demo_folder_set_up_installed_into(set_, tmp_path):
    # actionstate#3549: without it a window reads the viewer under ~/ard-demo
    environ = {"CAPSULE_ENGINE": "/e", "ARD_EVIDENCEBOOK": "/b", "CAPSULECTL_DEAL": "/d"}
    if set_:
        environ["ARD_DEMO_DIR"] = str(tmp_path / "demo")
    line = f"ARD_DEMO_DIR={tmp_path / 'demo'}"
    assert (line in json.dumps(ow.recipe("maya", "fake", environ=environ))) is set_


def test_goose_is_started_with_the_demo_folder(calls, monkeypatch, tmp_path):
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "demo"))
    monkeypatch.setattr(ow.Path, "exists", lambda self: True)
    assert ow.main(["--goose-only"]) == 0
    assert f"ARD_DEMO_DIR={tmp_path / 'demo'}" in calls[0]


def test_a_relative_demo_folder_reaches_the_windows_as_a_full_path(monkeypatch, tmp_path):
    monkeypatch.chdir(tmp_path)
    environ = {"CAPSULE_ENGINE": "/e", "ARD_EVIDENCEBOOK": "/b", "CAPSULECTL_DEAL": "/d", "ARD_DEMO_DIR": "./demo"}
    assert f"ARD_DEMO_DIR={tmp_path.resolve() / 'demo'}" in json.dumps(ow.recipe("maya", "fake", environ=environ))


def test_every_seller_window_says_it_is_working_before_its_first_tool_call():
    """actionstate#4527: a seller's first reply took minutes with nothing said."""
    sellers = [p for p in ow.ALL_PARTIES.values() if "ard_seller_activity" in p["prompt"]]
    line = ('Before your first tool call write exactly this line, once: "Reading your shop\'s records to make your History '
            'card, which can take a few minutes."')
    assert sellers and all(p["prompt"].startswith(line) for p in sellers)
    assert all(p["prompt"].index(line) < p["prompt"].index("Call ard_seller_activity") for p in sellers)


def _loading(monkeypatch, loads_after):
    """``server_pids`` of a Goose where ``role``'s window loads once its link has been sent ``loads_after[role]`` times
    (never for 0); a role not named loads at its first."""
    sent = {}
    run = ow.subprocess.run

    def counting(cmd, **kw):
        if cmd[0] == "open":
            role = cmd[-1].partition("config=")[2]
            sent[role] = sent.get(role, 0) + 1
        return run(cmd, **kw)

    monkeypatch.setattr(ow.subprocess, "run", counting)
    monkeypatch.setattr(ow, "server_pids",
                        lambda role: {"1"} if 0 < loads_after.get(role, 1) <= sent.get(role, 0) else set())


def test_a_window_that_came_up_empty_is_sent_its_link_again(calls, capsys, monkeypatch):
    _installed("1.64.0")
    _new_windows(calls, monkeypatch, lambda n: f"true {4 if n > 3 else n + 1}\n")
    _loading(monkeypatch, {"maya": 2})
    assert ow.main([]) == 0
    assert _links(calls).count("goose://recipe?config=maya") == 2
    assert "The window for maya has not loaded it" in capsys.readouterr().out


@pytest.mark.parametrize("version,sends", [("1.64.0", 2), ("1.59.2", 1)])
def test_a_window_that_never_loads_fails_and_no_further_one_is_opened(calls, capsys, monkeypatch, version, sends):
    _installed(version)
    _new_windows(calls, monkeypatch, lambda n: "true 2\n")
    _loading(monkeypatch, {"kestrel": 0})
    assert ow.main([]) == 1
    links = [link for link in _links(calls) if "recipe" in link]
    assert links == ["goose://recipe?config=alder"] + ["goose://recipe?config=kestrel"] * sends
    assert "The window for kestrel did not load it" in capsys.readouterr().err


def test_only_a_server_of_the_demo_with_that_role_counts(monkeypatch):
    out = (f" 11 /usr/bin/python {ow.SERVER} HOME=/h ARD_ROLE=maya X=1\n"
           f" 12 /usr/bin/python {ow.SERVER} ARD_ROLE=alder\n"
           " 13 /usr/bin/python /elsewhere/server.py ARD_ROLE=maya\n")
    monkeypatch.setattr(ow.subprocess, "run", lambda cmd, **kw: types.SimpleNamespace(returncode=0, stdout=out, stderr=""))
    assert ow.server_pids("maya") == {"11"}
