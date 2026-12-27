# SPDX-License-Identifier: Apache-2.0
"""The demo's folders (actionstate#3804): a folder's own variable, else inside ``ARD_DEMO_DIR``, else the usual place."""
from __future__ import annotations

import os
import re
import subprocess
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


def test_the_end_of_a_run_names_what_stays_in_the_home_folder(tmp_path):
    assert reset.kept_lines(tmp_path) == []
    (tmp_path / "bin").mkdir()
    (tmp_path / "bin" / "capsulectl").write_text("")
    (tmp_path / "lib/capsulectl/plugins/standard-history-module").mkdir(parents=True)
    said = reset.kept_lines(tmp_path)
    assert said[0].startswith("Kept outside the demo folder")
    assert said[1] == f"  rm -rf {tmp_path}/bin/capsulectl {tmp_path}/lib/capsulectl/plugins/standard-history-module"
