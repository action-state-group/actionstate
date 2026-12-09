# SPDX-License-Identifier: Apache-2.0
"""The alert for hosted sellers behind the release (evidencebook-skills#1037): its own workflow, and its own ci-red issue even
while another workflow's is open. The report script runs for real against a stand-in ``gh``. On a confirmed difference the
workflow dispatches the redeploy (evidencebook-skills#1115): the dispatch step runs for real against a stand-in ``gh`` too."""
from __future__ import annotations

import os
import subprocess
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[4]
WORKFLOWS = ROOT / ".github" / "workflows"
FLOW = yaml.safe_load((WORKFLOWS / "hosted-skew.yml").read_text())
REPORT = FLOW["jobs"]["report"]
ENV = REPORT["steps"][-1]["env"]
REDEPLOY = FLOW["jobs"]["redeploy"]
DEPLOY = yaml.safe_load((WORKFLOWS / "hosted-sellers-deploy.yml").read_text())


def test_it_is_scheduled_through_the_day_and_never_runs_on_a_pull_request():
    on = FLOW[True]  # YAML reads the key `on` as true
    assert set(on) == {"schedule", "workflow_dispatch"} and on["schedule"] == [{"cron": "17 * * * *"}]
    assert "check_skew.py https://alder-svc.yzhang.io https://kestrel-svc.yzhang.io" in FLOW["jobs"]["hosted-skew"]["steps"][-1]["run"]
    assert "hosted-skew" not in yaml.safe_load((WORKFLOWS / "tests.yml").read_text())["jobs"]


def test_only_a_red_run_on_main_or_the_schedule_reports_with_what_the_script_needs():
    assert REPORT["needs"] == ["hosted-skew"]
    assert REPORT["if"] == "failure() && (github.event_name == 'schedule' || github.ref == 'refs/heads/main')"
    assert REPORT["permissions"]["issues"] == "write" and {"GH_TOKEN", "TITLE", "RUN", "ASSIGNEE"} <= set(ENV)


def test_its_issue_is_its_own_while_the_heavy_tests_one_is_open(tmp_path):
    heavy = yaml.safe_load((WORKFLOWS / "tests.yml").read_text())["jobs"]["report"]["steps"][-1]["env"]["TITLE"]
    log, issues, gh = tmp_path / "gh.log", tmp_path / "open", tmp_path / "gh"
    issues.write_text(f"3\t{heavy}\n")  # the open issues, one "number<tab>title" a line
    # `issue list` runs the script's own --jq over every open issue, as GitHub would hand them to it (a search matches loosely)
    gh.write_text('#!/usr/bin/env bash\necho "$*" >> "$GH_LOG"\ncase "$1 $2" in\n'
                  '  "label list") echo ci-red ;;\n'
                  '  "issue list") while [ "$1" != --jq ]; do shift; done\n'
                  '    jq -Rn \'[inputs | split("\\t") | {number: (.[0] | tonumber), title: .[1]}]\' "$GH_OPEN" | jq -r "$2" ;;\n'
                  '  "issue create") n=$(($(cat "$GH_NEXT") + 1)); echo "$n" > "$GH_NEXT"; printf "%s\\t%s\\n" "$n" "$TITLE" >> "$GH_OPEN"\n'
                  '    echo "https://github.com/o/r/issues/$n" ;;\nesac\n')
    (tmp_path / "next").write_text("10")
    gh.chmod(0o755)
    env = {**os.environ, "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}", "GH_LOG": str(log), "GH_OPEN": str(issues), "GH_NEXT": str(tmp_path / "next"),
           "GITHUB_REPOSITORY": "o/r", "TITLE": ENV["TITLE"], "ASSIGNEE": "someone", "REPORT_SETTLE_SECONDS": "0"}

    def red(run: str) -> str:
        log.write_text("")
        subprocess.run(["bash", str(ROOT / ".github/scripts/report-failure.sh")], env={**env, "RUN": run}, check=True)
        return log.read_text()

    first = red("run-1")
    assert f"issue create --repo o/r --title {ENV['TITLE']} --body Failed: run-1" in first
    assert "--add-label ci-red --add-assignee someone" in first and "issue comment 3 " not in first
    own = issues.read_text().splitlines()[-1].split("\t")[0]
    again = red("run-2")
    assert f"issue comment {own} --repo o/r --body Failed again: run-2" in again and "issue create" not in again
    issues.write_text(f"3\t{heavy}\n")  # closed after the sellers recovered
    assert "issue create" in red("run-3")
    assert issues.read_text().splitlines()[-1].split("\t")[0] != own


def test_only_a_confirmed_difference_on_main_dispatches_with_no_more_power_than_that():
    assert REDEPLOY["needs"] == ["hosted-skew"]
    # exit 1 only: an unreachable seller or a crash (2) and a hung probe (124) never dispatch; a cancelled run does not either
    assert REDEPLOY["if"] == "${{ !cancelled() && needs.hosted-skew.outputs.code == '1' && github.ref == 'refs/heads/main' }}"
    assert REDEPLOY["permissions"] == {"actions": "write", "contents": "read"}
    step = REDEPLOY["steps"][-1]
    assert step["env"]["GH_TOKEN"] == "${{ github.token }}" and "uses" not in step
    assert "--repo \"$GITHUB_REPOSITORY\" --ref main" in step["run"]
    probe = FLOW["jobs"]["hosted-skew"]
    assert probe["outputs"]["code"] == "${{ steps.probe.outputs.code }}" and probe["steps"][-1]["id"] == "probe"
    # the approval gate stays the deploy workflow's: the dispatch adds no input that skips it, and its run is named for the release
    assert DEPLOY["jobs"]["deploy"]["environment"] == "hosted-sellers"
    assert set(DEPLOY[True]["workflow_dispatch"]["inputs"]) == {"ref", "sellers", "trigger"}
    assert "inputs.trigger" in DEPLOY["run-name"]


def test_a_crash_of_the_check_is_not_a_difference(monkeypatch, capsys):
    import sys
    sys.path.insert(0, str(ROOT / "demo" / "ard" / "hosted"))
    import check_skew
    monkeypatch.setattr(check_skew, "latest_release", lambda: (_ for _ in ()).throw(OSError("no bash")))
    assert check_skew.run(["https://a"]) == 2 and "failed" in capsys.readouterr().out
    monkeypatch.setattr(check_skew, "latest_release", lambda: "v0.1.8")
    monkeypatch.setattr(check_skew, "latest_engine", lambda v: ENGINE)
    monkeypatch.setattr(check_skew, "built_with", lambda o: ("v0.1.7", ENGINE))
    assert check_skew.run(["https://a"]) == 1  # a confirmed difference stays exit 1


ENGINE = "capsule-engine: capsule-engine-v0.1.8-linux-amd64 " + "d" * 64


def _skew(monkeypatch, capsys, built, engine_lines=ENGINE, release="v0.1.8"):
    import sys
    sys.path.insert(0, str(ROOT / "demo" / "ard" / "hosted"))
    import check_skew
    monkeypatch.setattr(check_skew, "latest_release", lambda: release)
    monkeypatch.setattr(check_skew, "latest_engine", lambda v: engine_lines)
    monkeypatch.setattr(check_skew, "built_with", lambda o: built)
    code = check_skew.run(["https://a"])
    return code, capsys.readouterr().out


def test_a_seller_on_the_release_with_its_engine_asset_is_the_same(monkeypatch, capsys):
    code, out = _skew(monkeypatch, capsys, ("v0.1.8", ENGINE))
    assert code == 0 and "latest release v0.1.8: same" in out


def test_the_same_capsulectl_with_another_engine_is_a_difference_the_workflow_can_read(monkeypatch, capsys):
    """A seller still on the engine built from source (the old record names a go/ tag and a commit) or on another asset's digest
    matches the release's capsulectl version, yet it is behind: exit 1, with the line the redeploy step reads the release from."""
    import re
    for have in ("capsule-engine: go/v0.9.0 " + "a" * 40, ENGINE.replace("d" * 64, "e" * 64)):
        code, out = _skew(monkeypatch, capsys, ("v0.1.8", have))
        assert code == 1 and "latest release v0.1.8: DIFFERENT (same capsulectl, capsule-engine differs)" in out
        assert re.search(r"latest release (v[0-9][0-9.]*): ", out).group(1) == "v0.1.8"  # hosted-skew.yml's own sed


def test_a_damaged_engine_record_is_not_a_difference(monkeypatch, capsys):
    """/build.json read for real: an empty, malformed or repeated capsule-engine line is a read failure (exit 2), never the confirmed
    difference (exit 1) that dispatches a deploy and uses up the release's one automatic run."""
    import io
    import json
    import sys
    sys.path.insert(0, str(ROOT / "demo" / "ard" / "hosted"))
    import check_skew
    monkeypatch.setattr(check_skew, "latest_release", lambda: "v0.1.8")
    monkeypatch.setattr(check_skew, "latest_engine", lambda v: ENGINE)

    def seller(*engine_lines):
        body = json.dumps({"build": ["capsulectl: v0.1.8", *engine_lines]}).encode()
        monkeypatch.setattr(check_skew.urllib.request, "urlopen", lambda *a, **k: io.BytesIO(body))
    for lines in (["capsule-engine: "], ["capsule-engine: go/v0.9.0"], ["capsule-engine: capsule-engine-v0.1.8-linux-amd64 abc"],
                  ["capsule-engine: go/vbroken " + "a" * 40],
                  [ENGINE, ENGINE], []):
        seller(*lines)
        assert check_skew.run(["https://a"]) == 2, lines
        assert "could not read /build.json" in capsys.readouterr().out
    seller("capsule-engine: go/v0.9.0 " + "a" * 40)  # an older image's well-formed line is a difference
    assert check_skew.run(["https://a"]) == 1


def test_a_release_whose_sums_list_no_engine_asset_is_not_a_difference(monkeypatch, capsys):
    """Nothing to compare with: exit 2 (not 1, which would dispatch a deploy the approval would then refuse)."""
    import sys
    sys.path.insert(0, str(ROOT / "demo" / "ard" / "hosted"))
    import check_skew
    import pytest
    monkeypatch.setattr(check_skew, "latest_release", lambda: "v0.1.8")
    monkeypatch.setattr(check_skew.urllib.request, "urlopen", lambda *a, **k: __import__("io").BytesIO(b"%s  other\n" % (b"1" * 64)))
    monkeypatch.setattr(check_skew, "built_with", lambda o: ("v0.1.8", ENGINE))
    with pytest.raises(SystemExit) as stop:
        check_skew.run(["https://a"])
    assert stop.value.code == 2 and "lists no capsule-engine-v0.1.8-linux-amd64" in capsys.readouterr().out


def _dispatch(tmp_path, runs, release="v0.1.8", lookup_fails=False, recheck=1):
    """Run the dispatch step's own script against a stand-in ``gh`` whose run list is ``runs`` (newest first)."""
    import json
    gh, log = tmp_path / "gh", tmp_path / "gh.log"
    (tmp_path / "runs.json").write_text(json.dumps({"workflow_runs": runs}))
    gh.write_text('#!/usr/bin/env bash\necho "$*" >> "$GH_LOG"\n'
                  + ('[ "$1" = api ] && exit 1\n' if lookup_fails else "")
                  + 'if [ "$1" = api ]; then while [ "$1" != --jq ]; do shift; done; jq -r "$2" "$GH_RUNS"; fi\n')
    gh.chmod(0o755)
    py = tmp_path / "python3"  # the second probe, right before the dispatch: its exit code is the case
    py.write_text(f'#!/usr/bin/env bash\necho "$0 probe" >> "$GH_LOG"\n'
                  f'echo "https://a: image v0.1.7, latest release {release}: DIFFERENT"\nexit {recheck}\n')
    py.chmod(0o755)
    env = {**os.environ, "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}", "GH_LOG": str(log), "GH_RUNS": str(tmp_path / "runs.json"),
           "GITHUB_REPOSITORY": "o/r", "GH_TOKEN": "x"}
    log.write_text("")
    run = subprocess.run(["bash", "-c", REDEPLOY["steps"][-1]["run"]], env=env, capture_output=True, text=True)
    return run, log.read_text()


def _run(status="completed", title="redeploy hosted sellers (both) from main"):
    return {"status": status, "display_title": title}


def test_it_dispatches_once_per_release_and_never_over_an_active_or_failed_automatic_run(tmp_path):
    run, log = _dispatch(tmp_path, [_run()])
    assert run.returncode == 0 and "workflow run hosted-sellers-deploy.yml --repo o/r --ref main -f trigger=skew v0.1.8" in log
    lines = log.splitlines()  # the second probe comes before any run lookup, so a deploy started during it is seen
    assert lines[0].endswith("python3 probe") and lines[1].startswith("api ") and lines[-1].startswith("workflow run")
    # the release is the second probe's: a newer one shipped since the first probe is the one dispatched for
    run, log = _dispatch(tmp_path, [_run()], release="v0.1.9")
    assert "-f trigger=skew v0.1.9" in log and "v0.1.8" not in log
    for status in ("queued", "waiting", "requested", "pending", "in_progress"):  # a manual run waiting for approval included
        run, log = _dispatch(tmp_path, [_run(status), _run()])
        assert run.returncode == 0 and "workflow run" not in log, status
    # already dispatched for this release, whatever became of it: a person decides the next run
    run, log = _dispatch(tmp_path, [_run(title="redeploy hosted sellers (both) from main [skew v0.1.8]")])
    assert run.returncode == 0 and "workflow run" not in log
    # a newer release is answered even when the run for the earlier one failed
    run, log = _dispatch(tmp_path, [_run(title="redeploy hosted sellers (both) from main [skew v0.1.7]")])
    assert "-f trigger=skew v0.1.8" in log


def test_a_lag_a_manual_deploy_fixed_since_the_probe_is_not_dispatched_again(tmp_path):
    for code in (0, 2):  # the sellers match now, or the second probe could not tell
        run, log = _dispatch(tmp_path, [_run()], recheck=code)
        assert run.returncode == 0 and "workflow run" not in log and "nothing dispatched" in run.stdout


def test_a_seller_cannot_put_anything_but_a_version_into_the_probe_output(monkeypatch):
    import io
    import json
    import sys
    sys.path.insert(0, str(ROOT / "demo" / "ard" / "hosted"))
    import check_skew
    body = json.dumps({"build": ["capsulectl: v0.1.7\nlatest release v0.1.99: x"]})
    monkeypatch.setattr(check_skew.urllib.request, "urlopen", lambda *a, **k: io.StringIO(body))
    try:
        check_skew.built_with("https://a")
    except ValueError:
        pass
    else:
        raise AssertionError("a multi-line value was accepted")


def test_a_failed_status_lookup_or_an_unreadable_release_dispatches_nothing(tmp_path):
    run, log = _dispatch(tmp_path, [_run()], lookup_fails=True)
    assert run.returncode != 0 and "workflow run" not in log
    run, log = _dispatch(tmp_path, [_run()], release="")
    assert run.returncode != 0 and "workflow run" not in log
