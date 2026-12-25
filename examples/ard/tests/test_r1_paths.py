# SPDX-License-Identifier: Apache-2.0
"""Every failing exit of the operator's commands ends with the R1 failure object (asg R1, evidencebook#1799)."""
import importlib.util
import json
import os
import re
import subprocess
import sys
from pathlib import Path

import pytest

ARD = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ARD))

import r1  # noqa: E402


def _setup(tmp_path, *args, **env):
    done = subprocess.run(["/bin/bash", str(ARD / "setup.sh"), *args], capture_output=True, text=True, timeout=60,
                          env={"PATH": os.environ["PATH"], "HOME": str(tmp_path), **env})
    return done.returncode, done.stdout.splitlines(), done.stderr


def test_the_set_up_objects_are_the_helpers():
    text = (ARD / "setup.sh").read_text()
    body = re.search(r"^r1_object\(\) \{\n(.*?)^\}", text, re.M | re.S).group(1)
    literals = [json.loads(lit) for lit in re.findall(r"'(\{[^']*\})'", body)]
    assert literals == [r1.failure(cause) for cause in ("input", "other", "not_set_up")]


@pytest.mark.parametrize("args, env", [
    (["--nope"], {}),
    (["--update"], {}),
    ([], {"ARD_EVIDENCEBOOK_REF": "x"}),
    (["--main"], {"ARD_RELEASE_SET_FILE": "x"}),
])
def test_a_wrong_option_or_variable_ends_with_the_input_object(tmp_path, args, env):
    code, out, err = _setup(tmp_path, *args, **env)
    assert code == 1 and "Set-up stopped: " in err
    assert json.loads(out[-1]) == r1.failure("input")


def test_a_successful_exit_prints_no_object(tmp_path):
    code, out, _ = _setup(tmp_path, "--help")
    assert code == 0 and not any("capsule-cli-result" in line for line in out)


def test_a_set_up_that_cannot_finish_ends_with_not_set_up(tmp_path):
    # no uname on PATH: the first command of the set-up fails, with no stop() of its own
    code, out, _ = _setup(tmp_path, PATH=str(tmp_path))
    assert code != 0
    assert json.loads(out[-1]) == r1.failure("not_set_up")


def test_a_words_command_failure_names_no_home_folder(monkeypatch, tmp_path):
    import feeds

    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setenv("ARD_VIEWER_WORDS", str(tmp_path / "missing" / "capsule-viewer-words"))
    said = feeds.viewer_says("the card's counts", "counts")
    assert "~/missing/capsule-viewer-words" in said and str(tmp_path) not in said


def test_the_testbed_scripts_object_is_the_helpers():
    text = (ARD / "testbed.sh").read_text()
    assert [json.loads(lit) for lit in re.findall(r"printf '%s\\n' '(\{[^']*\})'", text)] == [r1.failure("not_set_up")]


def test_the_testbed_without_a_set_up_ends_with_not_set_up(tmp_path):
    done = subprocess.run(["/bin/bash", str(ARD / "testbed.sh")], capture_output=True, text=True, timeout=60,
                          env={"PATH": os.environ["PATH"], "HOME": str(tmp_path)})
    assert done.returncode != 0 and json.loads(done.stdout.splitlines()[-1]) == r1.failure("not_set_up")


@pytest.mark.parametrize("run, code, cause", [
    (lambda: 2, 2, "input"),
    (lambda: 1, 1, "other"),
    (lambda: sys.exit(2), 2, "input"),
    (lambda: sys.exit("no"), "no", "refused"),
], ids=["returns 2", "returns 1", "argparse", "a message"])
def test_the_guard_ends_a_failing_exit_with_one_object(capsys, run, code, cause):
    try:
        got = r1.guard(run, "refused" if cause == "refused" else "other")
    except SystemExit as exc:
        got = exc.code
    assert got == code
    assert [json.loads(line) for line in capsys.readouterr().out.splitlines()] == [r1.failure(cause)]


def test_the_guard_says_an_uncaught_error_and_keeps_it(capsys):
    def run():
        raise ValueError("x")

    with pytest.raises(ValueError):
        r1.guard(run)
    assert json.loads(capsys.readouterr().out) == r1.failure("input")


@pytest.mark.parametrize("tty", [True, False])
def test_the_guard_adds_nothing_to_what_the_command_said(monkeypatch, capsys, tty):
    monkeypatch.setattr(sys.stdout, "isatty", lambda: tty, raising=False)

    def run():
        r1.say("not_set_up", person_has_it=True)
        return 2

    assert r1.guard(run) == 2
    assert capsys.readouterr().out.count("capsule-cli-result") == (0 if tty else 1)


def test_the_guard_leaves_success_and_a_told_code_alone(capsys):
    class Told(int):
        pass

    assert r1.guard(lambda: 0) == 0 and r1.guard(lambda: Told(2)) == 2
    assert capsys.readouterr().out == ""


@pytest.mark.parametrize("script, args", [
    ("demo.py", []), ("ucp/show.py", []), ("ucp/show.py", ["record", "nobody", "x"]), ("countersigner.py", ["--nope"]),
    ("demo.py", ["reset", "--home", "/"]), ("testbed.py", ["--nope"]), ("goose/open-windows.py", ["--nope"]),
])
def test_each_command_ends_a_failure_with_one_object(tmp_path, script, args):
    how = ["-m", "ucp.show"] if script == "ucp/show.py" else [str(ARD / script)]
    done = subprocess.run([sys.executable, *how, *args], cwd=ARD, capture_output=True, text=True, timeout=120,
                          env={**os.environ, "HOME": str(tmp_path), "ARD_HOME": str(tmp_path) if script != "demo.py" else "/"})
    said = [line for line in done.stdout.splitlines() if "capsule-cli-result" in line]
    assert done.returncode != 0 and len(said) == 1 and done.stdout.splitlines()[-1] == said[0], done


@pytest.mark.parametrize("stops", [EOFError, KeyboardInterrupt])
def test_the_object_is_a_line_of_its_own_after_a_waiting_prompt(capsys, stops):
    def run():
        print("[y/N] ", end="")
        raise stops

    with pytest.raises(stops):
        r1.guard(run)
    assert json.loads(capsys.readouterr().out.splitlines()[-1]) == r1.failure("other")


def test_a_testbed_without_its_python_keeps_the_shells_exit_and_message(tmp_path):
    skills = tmp_path / "evidencebook-skills"
    (skills / "examples" / "ard").mkdir(parents=True)
    done = subprocess.run(["/bin/bash", str(ARD / "testbed.sh")], capture_output=True, text=True, timeout=60,
                          env={"PATH": os.environ["PATH"], "HOME": str(tmp_path), "ARD_DEMO_DIR": str(tmp_path),
                               "ARD_TESTBED_SET_UP_DONE": "1"})
    assert done.returncode != 0 and ".venv/bin/python: No such file" in done.stderr  # bash's own words
    assert json.loads(done.stdout.splitlines()[-1]) == r1.failure("not_set_up")


def test_the_tiling_hint_names_both_permission_panes():
    """A refused Automation permission is not asked for again, so the hint names that pane too (actionstate#3372)."""
    spec = importlib.util.spec_from_file_location("open_windows_hint", Path(__file__).resolve().parents[1] / "goose" / "open-windows.py")
    ow = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(ow)
    assert "Accessibility" in ow.GRANT and "Automation (System Events)" in ow.GRANT
