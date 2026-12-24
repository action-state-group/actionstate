# SPDX-License-Identifier: Apache-2.0
"""Every failing exit of the operator's commands ends with the R1 failure object (asg R1, evidencebook#1799)."""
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
