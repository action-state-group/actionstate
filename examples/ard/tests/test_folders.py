# SPDX-License-Identifier: Apache-2.0
"""The demo's folders (actionstate#3804): a folder's own variable, else inside ``ARD_DEMO_DIR``, else the usual place."""
from __future__ import annotations

import os
import re
import subprocess
import sys
from pathlib import Path

import pytest

import folders
import reset

ARD = Path(__file__).resolve().parents[1]

FOLDERS = [
    (folders.home, "ARD_HOME", "ard-commerce-demo", "~/.config/ard-commerce-demo"),
    (folders.goose_root, "ARD_GOOSE_ROOT", "ard-commerce-goose", "~/.config/ard-commerce-goose"),
    (folders.acp_prefix, "ARD_ACP_PREFIX", "acp", "~/ard-demo/acp"),
    (folders.testbed, "ARD_TESTBED", "testbed", "~/ard-demo/testbed"),
    (folders.capsule_anchor, "ARD_CAPSULE_ANCHOR", "capsule-anchor", "~/ard-demo/capsule-anchor"),
]


@pytest.mark.parametrize("of,var,inside,usual", FOLDERS, ids=[f[1] for f in FOLDERS])
def test_own_variable_then_demo_dir_then_usual_place(monkeypatch, tmp_path, of, var, inside, usual):
    monkeypatch.delenv(var, raising=False)
    monkeypatch.delenv("ARD_DEMO_DIR", raising=False)
    assert of() == Path(usual).expanduser()
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "demo"))
    assert of() == tmp_path / "demo" / inside
    monkeypatch.setenv(var, str(tmp_path / "own"))
    assert of() == tmp_path / "own"


def test_a_relative_demo_dir_is_made_absolute(monkeypatch, tmp_path):
    monkeypatch.chdir(tmp_path)
    monkeypatch.delenv("ARD_HOME", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", "demo")
    assert folders.home() == Path(os.getcwd()) / "demo" / "ard-commerce-demo"


def test_home_option_wins_over_demo_dir_and_loses_to_ard_home(monkeypatch, tmp_path):
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "demo"))
    monkeypatch.delenv("ARD_HOME", raising=False)
    assert folders.home(str(tmp_path / "given")) == tmp_path / "given"
    monkeypatch.setenv("ARD_HOME", str(tmp_path / "own"))
    assert folders.home(str(tmp_path / "given")) == tmp_path / "own"


def test_shown_commands_name_the_demo_dir(monkeypatch, tmp_path):
    monkeypatch.delenv("ARD_DEMO_DIR", raising=False)
    command = "cd ~/ard-demo/x && ls $HOME/ard-demo/y"
    assert folders.shown(command) == command
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "a b"))
    assert folders.shown(command) == f"cd '{tmp_path}/a b'/x && ls '{tmp_path}/a b'/y"


def test_a_command_typed_again_states_a_relative_demo_dir_as_absolute(monkeypatch, tmp_path):
    monkeypatch.chdir(tmp_path)
    monkeypatch.setenv("ARD_DEMO_DIR", "demo")
    assert folders.retype("(cd ~/ard-demo && x)").startswith(f"export ARD_DEMO_DIR={tmp_path.resolve() / 'demo'}; (cd ")
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "demo"))
    assert folders.retype("(cd ~/ard-demo && x)") == f"(cd {tmp_path / 'demo'} && x)"


def test_the_help_names_the_moved_demo_home_as_the_default(monkeypatch, tmp_path):
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path))
    assert folders.shown("the demo home (default ~/.config/ard-commerce-demo)") == \
        f"the demo home (default {tmp_path / 'ard-commerce-demo'})"


def test_no_other_file_states_a_default_folder():
    literal = re.compile(r"""["']~/(\.config/ard-commerce-(demo|goose)|ard-demo(/(acp|testbed|capsule-anchor))?)["']""")
    allowed = {("goose/open-windows.py", "ACP_PREFIX_DEFAULT"), ("testbed.py", "default = Path("),
               ("envhelp.py", 'Var("ARD_HOME"')}  # the usual place, said to the person
    found = []
    for path in ARD.rglob("*.py"):
        name = path.relative_to(ARD).as_posix()
        if name == "folders.py" or name.startswith(("tests/", "hosted/")):
            continue
        for line in path.read_text().splitlines():
            if literal.search(line) and not any(name == f and word in line for f, word in allowed) and "folders.shown" not in line:
                found.append(f"{name}: {line.strip()}")
    assert not found


def test_two_demo_folders_never_share_a_tmux_server(monkeypatch, tmp_path):
    testbed = pytest.importorskip("testbed")
    monkeypatch.delenv("ARD_TESTBED", raising=False)
    monkeypatch.delenv("ARD_TESTBED_TMUX", raising=False)
    names = []
    for one in ("one", "two"):
        monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / one))
        names.append(testbed.tmux_socket())
    assert len({*names, "ard-testbed"}) == 3


def test_release_set_cache_is_inside_the_demo_dir(tmp_path):
    script = f'. "{ARD}/release_set.sh"; rs_pin() {{ case $1 in tool_commit) printf "%040d" 0;; *) echo x/y;; esac; }}; curl() {{ while [ "$1" != -o ]; do shift; done; : > "$2"; }}; rs_tool'
    env = {**os.environ, "ARD_DEMO_DIR": str(tmp_path / "demo"), "HOME": str(tmp_path / "home")}
    env.pop("RS_CACHE", None), env.pop("RS_TOOL", None)
    out = subprocess.run(["/bin/bash", "-c", script], env=env, capture_output=True, text=True, stdin=subprocess.DEVNULL)
    assert out.stdout.startswith(str(tmp_path / "demo" / "release-set")), out.stdout + out.stderr
    assert not (tmp_path / "home" / ".cache").exists()


def test_reset_under_a_demo_dir_keeps_what_else_is_there(monkeypatch, tmp_path):
    demo = tmp_path / "demo"
    (demo / "ard-commerce-demo").mkdir(parents=True)
    (demo / "home").mkdir()
    (demo / "home" / "mine.txt").write_text("keep")
    monkeypatch.setenv("ARD_DEMO_DIR", str(demo))
    monkeypatch.delenv("ARD_HOME", raising=False)
    reset._check_target(folders.home())
    (demo / "ard-commerce-demo").rmdir()
    (demo / "ard-commerce-demo").symlink_to(demo / "home")
    with pytest.raises(reset.ResetRefused):
        reset._check_target(folders.home())


def _put(local, *names):
    for name in names:
        path = local / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.unlink(missing_ok=True)
        path.write_text("")


@pytest.mark.parametrize("before", [[], ["bin/capsulectl"], list(folders.KEPT)], ids=["all-ours", "some-before", "all-before"])
def test_the_end_of_a_run_offers_to_remove_only_what_the_demo_put_there(tmp_path, before):
    local, demo = tmp_path / "local", tmp_path / "demo"
    _put(local, *before)
    was = folders.outside(local)
    _put(local, *(n for n in folders.KEPT if n not in before))
    folders.note(demo, was, local)
    said = reset.kept_lines(local, demo)
    assert said[0].startswith("Still on this computer, outside the demo folder")
    ours = [str(local / n) for n in folders.KEPT if n not in before]
    removal = [line for line in said if line.startswith("  rm -rf ")]
    assert removal == (["  rm -rf " + " ".join(ours)] if ours else [])
    assert [line for line in said if "was here before this run" in line] == (
        ["  was here before this run: " + ", ".join(str(local / n) for n in before)] if before else [])


def test_the_end_of_a_run_says_nothing_with_nothing_outside_or_no_record(tmp_path):
    local, demo = tmp_path / "local", tmp_path / "demo"
    folders.note(demo, {}, local)
    assert reset.kept_lines(local, demo) == []
    _put(local, "bin/capsulectl")
    assert reset.kept_lines(local, tmp_path / "other") == []


def test_only_this_folders_own_copies_are_offered(tmp_path):
    local, one, two = tmp_path / "local", tmp_path / "one", tmp_path / "two"
    name = "bin/capsulectl"
    was = folders.outside(local)
    _put(local, name)
    folders.note(one, was, local)
    folders.note(two, folders.outside(local), local)  # another folder, or a set-up after an interrupted one
    assert folders.noted(two) == {}
    was = folders.outside(local)
    os.utime(local / name, ns=(1, 1))  # folder one's next set-up writes it again
    folders.note(one, was, local)
    assert name in folders.noted(one)
    (local / name).rename(tmp_path / "old")  # removed, then another folder puts its own there
    _put(local, name)
    assert not any(line.startswith("  rm -rf ") for line in reset.kept_lines(local, one))


def test_the_set_up_script_notes_what_it_installs(tmp_path):
    env = {**os.environ, "HOME": str(tmp_path / "home")}
    run = lambda *args: subprocess.run([sys.executable, str(ARD / "folders.py"), *args], env=env, check=True,
                                       capture_output=True, text=True, stdin=subprocess.DEVNULL).stdout
    before = run("outside")
    _put(tmp_path / "home" / ".local", "bin/capsulectl")
    run("note", str(tmp_path / "demo"), before)
    assert list(folders.noted(tmp_path / "demo")) == ["bin/capsulectl"]
    script = (ARD / "setup.sh").read_text()
    assert '"$kept" outside' in script and '"$kept" note "$DEMO"' in script


def test_a_folder_of_views_unpacked_over_is_no_longer_this_folders(tmp_path):
    local, one = tmp_path / "local", tmp_path / "one"
    name = "lib/capsulectl/plugins/standard-history-module"
    was = folders.outside(local)
    _put(local, f"{name}/assets/view.js")
    os.utime(local / name / "assets" / "view.js", ns=(1, 1))
    folders.note(one, was, local)
    assert any(line.startswith("  rm -rf ") for line in reset.kept_lines(local, one))
    (local / name / "assets" / "view.js").write_text("")  # another set-up unpacks the same release over it
    os.utime(local / name / "assets" / "view.js", ns=(1, 1))  # with the release's fixed write time
    assert not any(line.startswith("  rm -rf ") for line in reset.kept_lines(local, one))
