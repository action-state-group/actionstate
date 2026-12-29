"""Each tau2-live command the two airline skills name fails with one R1 object (capsule-cli-result/v1) on stdout:
a missing input, a malformed input and a refusal of the command's own, with the exit status it had before."""
import json
import pathlib
import subprocess
import sys

import pytest

DEMO = pathlib.Path(__file__).resolve().parents[1]


def failed(script, *args):
    proc = subprocess.run([sys.executable, str(DEMO / script), *map(str, args)], capture_output=True, text=True,
                          stdin=subprocess.DEVNULL, timeout=120)
    (line,) = [printed for printed in proc.stdout.splitlines() if "capsule-cli-result/v1" in printed]
    return proc.returncode, json.loads(line), proc.stderr


@pytest.mark.parametrize("script", ["evaluate.py", "deal_report.py", "export_walkthrough.py", "range_report.py",
                                    "roleplay.py"])
def test_a_usage_error_is_an_input_failure(script):
    code, said, stderr = failed(script, "--no-such-flag")
    assert (code, said["error_class"]) == (2, "invalid_input")
    assert "usage:" in stderr


@pytest.mark.parametrize("script", ["evaluate.py", "deal_report.py", "export_walkthrough.py"])
def test_a_missing_case_is_an_input_failure(script, tmp_path):
    code, said, stderr = failed(script, tmp_path / "no-case")
    assert (code, said["error_class"]) == (1, "invalid_input"), stderr
    assert "no-case" in stderr
    assert "Traceback" not in stderr


@pytest.mark.parametrize("script", ["evaluate.py", "deal_report.py", "export_walkthrough.py"])
def test_a_malformed_case_is_an_input_failure(script, tmp_path):
    (tmp_path / "case.json").write_text("{not json")
    code, said, stderr = failed(script, tmp_path)
    assert (code, said["error_class"]) == (1, "invalid_input"), stderr


@pytest.mark.parametrize("script", ["evaluate.py", "deal_report.py"])
def test_an_incomplete_case_is_the_commands_own_refusal(script, tmp_path):
    (tmp_path / "case.json").write_text(json.dumps({"status": "stopped"}))
    code, said, stderr = failed(script, tmp_path)
    assert (code, said["error_class"]) == (1, "refused"), stderr
    assert "--allow-incomplete" in stderr


def test_a_missing_tool_or_a_crashed_judge_is_a_failed_operation_not_a_refusal(capsys):
    sys.path.insert(0, str(DEMO))
    import r1_exit

    def stopped():
        sys.exit("evaluate.py: no Result was built, so nothing was cited.\njudge exited 1")

    with pytest.raises(SystemExit):
        r1_exit.run(stopped)
    assert json.loads(capsys.readouterr().out)["error_class"] == "operation_failed"


def test_a_missing_capsulectl_is_a_failed_operation_not_wrong_input(tmp_path):
    proc = subprocess.run([sys.executable, str(DEMO / "range_report.py"), str(tmp_path / "work")], env={"PATH": ""},
                          capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=120)
    (line,) = [printed for printed in proc.stdout.splitlines() if "capsule-cli-result/v1" in printed]
    assert (proc.returncode, json.loads(line)["error_class"]) == (1, "operation_failed"), proc.stderr


def test_a_missing_tool_is_not_a_file_of_theirs_under_the_folder_they_named(tmp_path, monkeypatch, capsys):
    sys.path.insert(0, str(DEMO))
    import r1_exit
    monkeypatch.chdir(tmp_path)
    monkeypatch.setattr(sys, "argv", ["deal_report.py", "case", "--state", "."])

    def stopped():
        raise FileNotFoundError(2, "No such file or directory", "capsulectl")

    with pytest.raises(SystemExit):
        r1_exit.run(stopped)
    assert json.loads(capsys.readouterr().out)["error_class"] == "operation_failed"


@pytest.mark.parametrize(("output", "error_class"), [
    ('{"spec_version":"capsule-cli-result/v1","error_class":"conflict","requirement":"conflict","reason":"r",'
     '"retryable":false,"available_actions":[]}\n capsulectl-book: said why', "conflict"),
    ("capsulectl-book: no space left on device", "operation_failed")])
def test_a_failed_capsulectl_command_keeps_its_own_classification(output, error_class, capsys):
    sys.path.insert(0, str(DEMO))
    import r1_exit

    def stopped():
        raise r1_exit.Relayed(output)

    with pytest.raises(SystemExit) as exit_:
        r1_exit.run(stopped)
    assert (exit_.value.code, json.loads(capsys.readouterr().out)["error_class"]) == (1, error_class)


def test_a_work_folder_that_is_not_empty_is_refused(tmp_path):
    (tmp_path / "kept").write_text("x")
    code, said, stderr = failed("range_report.py", tmp_path)
    assert (code, said["error_class"]) == (1, "refused"), stderr


def test_the_range_check_fails_the_same_way_on_a_python_without_the_demos_dependencies(tmp_path):
    (tmp_path / "a-file").write_text("x")
    proc = subprocess.run([sys.executable, "-I", "-S", str(DEMO / "tests" / "e2e_range.py"), str(tmp_path / "a-file")],
                          capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=120)
    (line,) = [printed for printed in proc.stdout.splitlines() if "capsule-cli-result/v1" in printed]
    assert proc.returncode == 1 and json.loads(line)["spec_version"] == "capsule-cli-result/v1", proc.stderr


def test_an_unknown_task_is_refused():
    code, said, stderr = failed("roleplay.py", "--task", "no-such-task", "--state", "/nonexistent/state")
    assert code == 1, stderr


def test_a_missing_file_of_the_programs_own_keeps_its_traceback(capsys):
    sys.path.insert(0, str(DEMO))
    import r1_exit

    def main():
        raise FileNotFoundError(2, "No such file or directory", "/opt/nothing/of-yours")

    with pytest.raises(SystemExit):
        r1_exit.run(main)
    out = capsys.readouterr()
    assert "Traceback" in out.err and json.loads(out.out)["error_class"] == "operation_failed"


def test_a_missing_case_with_a_newline_in_its_name_is_still_one_line(tmp_path):
    _, _, stderr = failed("deal_report.py", tmp_path / "no\ncase")
    assert stderr.count("\n") == 1 and "no\\ncase" in stderr


def test_ctrl_c_in_the_checkpoint_wait_is_one_line_and_exit_130(capsys):
    sys.path.insert(0, str(DEMO))
    import deal_report
    import r1_exit

    class Stopped:
        def run(self, *args, **kwargs):
            raise KeyboardInterrupt

    with pytest.raises(SystemExit) as stop:
        r1_exit.run(lambda: deal_report.checkpoint_now(Stopped(), "book"))
    assert stop.value.code == 130
    said = capsys.readouterr()
    assert said.out == ""
    assert said.err == "stopped while waiting for the checkpoint; no report was sealed. Run it again.\n"


def test_a_missing_case_with_a_leading_dash_after_the_separator_is_still_theirs(capsys, monkeypatch, tmp_path):
    sys.path.insert(0, str(DEMO))
    import r1_exit

    monkeypatch.chdir(tmp_path)
    monkeypatch.setattr(sys, "argv", ["deal_report.py", "--", "-no-case"])

    def main():
        raise FileNotFoundError(2, "No such file or directory", str(tmp_path / "-no-case" / "conversation.json"))

    with pytest.raises(SystemExit):
        r1_exit.run(main)
    said = capsys.readouterr()
    assert json.loads(said.out)["error_class"] == "invalid_input" and "Traceback" not in said.err
