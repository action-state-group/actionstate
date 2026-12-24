# SPDX-License-Identifier: Apache-2.0
"""The alert for hosted sellers behind the release (evidencebook-skills#1037): its own workflow, and its own ci-red issue even
while another workflow's is open. The report script runs for real against a stand-in ``gh``. On a confirmed difference the
workflow dispatches the redeploy (evidencebook-skills#1115): the dispatch step runs for real against a stand-in ``gh`` too."""
from __future__ import annotations

import os
import re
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
    assert set(on) == {"schedule", "workflow_dispatch"}  # never a pull_request or push trigger
    assert on["schedule"] == [{"cron": "17 * * * *"}]
    # the name before and after the rename (evidencebook#1296), and no other: the whole expression, so an `&&` would fail
    assert FLOW["jobs"]["hosted-skew"]["if"] == (
        "github.repository == 'action-state-group/evidencebook' || github.repository == 'action-state-group/actionstate'")
    assert "check_skew.py https://alder-svc.yzhang.io https://kestrel-svc.yzhang.io" in FLOW["jobs"]["hosted-skew"]["steps"][-1]["run"]
    assert "hosted-skew" not in yaml.safe_load((WORKFLOWS / "skills.yml").read_text())["jobs"]


def test_only_a_red_run_on_main_or_the_schedule_reports_with_what_the_script_needs():
    assert REPORT["needs"] == ["hosted-skew"]
    assert REPORT["if"] == "failure() && (github.event_name == 'schedule' || github.ref == 'refs/heads/main')"
    assert REPORT["permissions"]["issues"] == "write" and {"GH_TOKEN", "TITLE", "RUN", "ASSIGNEE"} <= set(ENV)


def test_its_issue_is_its_own_while_the_heavy_tests_one_is_open(tmp_path):
    heavy = yaml.safe_load((WORKFLOWS / "skills.yml").read_text())["jobs"]["report-failure"]["steps"][-1]["env"]["TITLE"]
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


SET = "2 " + "a" * 64
ENGINE = "capsule-engine: capsule-engine-v0.1.10-linux-amd64 " + "d" * 64
V = "v0.1.10"


def _check_skew():
    import sys
    sys.path.insert(0, str(ROOT / "examples" / "ard" / "hosted"))
    import check_skew
    return check_skew


def test_a_crash_of_the_check_is_not_a_difference(monkeypatch, capsys):
    check_skew = _check_skew()
    monkeypatch.setattr(check_skew, "pinned_set", lambda: (_ for _ in ()).throw(OSError("no bash")))
    assert check_skew.run(["https://a"]) == 2 and "failed" in capsys.readouterr().out
    monkeypatch.setattr(check_skew, "pinned_set", lambda: (SET, V, ENGINE))
    monkeypatch.setattr(check_skew, "built_with", lambda o: ("1 " + "b" * 64, V, ENGINE))
    assert check_skew.run(["https://a"]) == 1  # a confirmed difference stays exit 1


def _skew(monkeypatch, capsys, built):
    check_skew = _check_skew()
    monkeypatch.setattr(check_skew, "pinned_set", lambda: (SET, V, ENGINE))
    monkeypatch.setattr(check_skew, "built_with", lambda o: built)
    code = check_skew.run(["https://a"])
    return code, capsys.readouterr().out


def test_a_seller_on_the_pinned_set_with_its_engine_asset_is_the_same(monkeypatch, capsys):
    code, out = _skew(monkeypatch, capsys, (SET, V, ENGINE))
    assert code == 0 and "pinned release set 2: same" in out


def test_an_older_image_or_another_digest_or_engine_is_a_difference_the_workflow_can_read(monkeypatch, capsys):
    """An image built before the set was recorded, one on the same set number with another digest, and one with another
    engine are all behind: exit 1, with the line the redeploy step reads the set from."""
    import re
    for built in ((None, V, ENGINE), ("2 " + "b" * 64, V, ENGINE), (SET, V, ENGINE.replace("d" * 64, "e" * 64)),
                  (SET, "v0.1.9", ENGINE), (SET, V, "capsule-engine: go/v0.9.0 " + "a" * 40)):
        code, out = _skew(monkeypatch, capsys, built)
        assert code == 1 and "pinned release set 2: DIFFERENT" in out, built
        assert re.search(r"pinned release set ([0-9][0-9]*): ", out).group(1) == "2"  # hosted-skew.yml's own sed


def test_one_seller_on_an_old_image_is_enough(monkeypatch, capsys):
    check_skew = _check_skew()
    monkeypatch.setattr(check_skew, "pinned_set", lambda: (SET, V, ENGINE))
    monkeypatch.setattr(check_skew, "built_with", lambda o: ((None if o == "https://b" else SET), V, ENGINE))
    assert check_skew.run(["https://a", "https://b"]) == 1


def test_a_damaged_record_is_not_a_difference(monkeypatch, capsys):
    """/build.json read for real: an empty or malformed line, or a second engine line, is a read failure (exit 2), never the confirmed
    difference (exit 1) that dispatches a deploy and uses up the set's one automatic run."""
    import io
    import json
    check_skew = _check_skew()
    monkeypatch.setattr(check_skew, "pinned_set", lambda: (SET, V, ENGINE))

    def seller(*lines, version="capsulectl: v0.1.10", release=f"release-set: {SET}"):
        body = json.dumps({"build": [version, release, *lines]}).encode()
        monkeypatch.setattr(check_skew.urllib.request, "urlopen", lambda *a, **k: io.BytesIO(body))
    for lines in (["capsule-engine: "], ["capsule-engine: go/v0.9.0"], ["capsule-engine: capsule-engine-v0.1.8-linux-amd64 abc"],
                  ["capsule-engine: go/vbroken " + "a" * 40], [ENGINE, ENGINE], []):
        seller(*lines)
        assert check_skew.run(["https://a"]) == 2, lines
        assert "could not read /build.json" in capsys.readouterr().out
    for damaged in ({"release": "release-set: two"}, {"version": "capsulectl: "}):
        seller(ENGINE, **damaged)
        assert check_skew.run(["https://a"]) == 2, damaged
        assert "could not read /build.json" in capsys.readouterr().out
    seller(ENGINE)
    assert check_skew.run(["https://a"]) == 0


def test_a_set_that_cannot_be_read_is_not_a_difference(monkeypatch, capsys):
    """Nothing to compare with: exit 2 (not 1, which would dispatch a deploy the approval would then refuse)."""
    import subprocess as sp

    import pytest
    check_skew = _check_skew()
    monkeypatch.setattr(check_skew.subprocess, "run", lambda *a, **k: sp.CompletedProcess(a, 1, "", "release-set/v2 has another digest"))
    with pytest.raises(SystemExit) as stop:
        check_skew.run(["https://a"])
    pinned = re.search(r"^release_set=(\d+)$", (ROOT / "examples/release-set.pin").read_text(), re.M).group(1)  # whichever set the pin names
    assert stop.value.code == 2 and f"could not read release set {pinned}" in capsys.readouterr().out


def _pinned(monkeypatch, tag):
    """pinned_set() over a set whose capsulectl entry has this tag."""
    import json
    import subprocess as sp
    check_skew = _check_skew()

    def read(cmd, **kw):
        assets = {"capsule-engine-v0.44.0-linux-amd64": "d" * 64}
        Path(cmd[-1]).write_text(json.dumps({"components": {"capsulectl": {"tag": tag, "assets": assets}}}))
        return sp.CompletedProcess(cmd, 0, "", "")
    monkeypatch.setattr(check_skew.subprocess, "run", read)
    return check_skew


def test_the_engine_asset_is_found_under_a_company_tag_and_an_older_one(monkeypatch):
    for tag in ("actionstate/v0.44.0", "capsulectl/v0.44.0"):
        _, version, engine = _pinned(monkeypatch, tag).pinned_set()
        assert version == "v0.44.0" and engine == "capsule-engine: capsule-engine-v0.44.0-linux-amd64 " + "d" * 64


def test_an_unknown_capsulectl_tag_is_not_a_difference(monkeypatch, capsys):
    import pytest
    with pytest.raises(SystemExit) as stop:
        _pinned(monkeypatch, "other/v0.44.0").run(["https://a"])
    assert stop.value.code == 2 and "unknown capsulectl tag other/v0.44.0" in capsys.readouterr().out


def _dispatch(tmp_path, runs, release="2", lookup_fails=False, recheck=1):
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
                  f'echo "https://a: image release set 1, pinned release set {release}: DIFFERENT"\nexit {recheck}\n')
    py.chmod(0o755)
    env = {**os.environ, "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}", "GH_LOG": str(log), "GH_RUNS": str(tmp_path / "runs.json"),
           "GITHUB_REPOSITORY": "o/r", "GH_TOKEN": "x"}
    log.write_text("")
    run = subprocess.run(["bash", "-c", REDEPLOY["steps"][-1]["run"]], env=env, capture_output=True, text=True)
    return run, log.read_text()


def _run(status="completed", title="redeploy hosted sellers (both) from main"):
    return {"status": status, "display_title": title}


def test_it_dispatches_once_per_set_and_never_over_an_active_or_failed_automatic_run(tmp_path):
    run, log = _dispatch(tmp_path, [_run()])
    assert run.returncode == 0 and "workflow run hosted-sellers-deploy.yml --repo o/r --ref main -f trigger=skew release-set/v2" in log
    lines = log.splitlines()  # the second probe comes before any run lookup, so a deploy started during it is seen
    assert lines[0].endswith("python3 probe") and lines[1].startswith("api ") and lines[-1].startswith("workflow run")
    # the release is the second probe's: a newer one shipped since the first probe is the one dispatched for
    run, log = _dispatch(tmp_path, [_run()], release="3")
    assert "-f trigger=skew release-set/v3" in log and "release-set/v2" not in log
    for status in ("queued", "waiting", "requested", "pending", "in_progress"):  # a manual run waiting for approval included
        run, log = _dispatch(tmp_path, [_run(status), _run()])
        assert run.returncode == 0 and "workflow run" not in log, status
    # a cases deploy waiting for approval is another service: the sellers' lag is still answered
    run, log = _dispatch(tmp_path, [_run("waiting", "redeploy hosted sellers (cases) from main"), _run()])
    assert "-f trigger=skew release-set/v2" in log
    # already dispatched for this release, whatever became of it: a person decides the next run
    run, log = _dispatch(tmp_path, [_run(title="redeploy hosted sellers (both) from main [skew release-set/v2]")])
    assert run.returncode == 0 and "workflow run" not in log
    # a newer release is answered even when the run for the earlier one failed
    run, log = _dispatch(tmp_path, [_run(title="redeploy hosted sellers (both) from main [skew release-set/v1]")])
    assert "-f trigger=skew release-set/v2" in log


def test_a_lag_a_manual_deploy_fixed_since_the_probe_is_not_dispatched_again(tmp_path):
    for code in (0, 2):  # the sellers match now, or the second probe could not tell
        run, log = _dispatch(tmp_path, [_run()], recheck=code)
        assert run.returncode == 0 and "workflow run" not in log and "nothing dispatched" in run.stdout


def test_a_seller_cannot_put_anything_but_a_set_and_a_digest_into_the_probe_output(monkeypatch):
    import io
    import json
    check_skew = _check_skew()
    body = json.dumps({"build": ["capsulectl: v0.1.10", "release-set: 2 x\npinned release set 99: x"]})
    monkeypatch.setattr(check_skew.urllib.request, "urlopen", lambda *a, **k: io.StringIO(body))
    try:
        check_skew.built_with("https://a")
    except ValueError:
        pass
    else:
        raise AssertionError("a multi-line value was accepted")


def test_a_failed_status_lookup_or_an_unreadable_set_dispatches_nothing(tmp_path):
    run, log = _dispatch(tmp_path, [_run()], lookup_fails=True)
    assert run.returncode != 0 and "workflow run" not in log
    run, log = _dispatch(tmp_path, [_run()], release="")
    assert run.returncode != 0 and "workflow run" not in log


def test_the_cases_probe_is_off_until_its_endpoint_is_set_and_reports_on_its_own():
    job, report = FLOW["jobs"]["cases"], FLOW["jobs"]["cases-report"]
    assert job["if"].endswith("&& vars.CASES_ENDPOINT != ''")
    assert "cases.py check" in job["steps"][-1]["run"] and "install_release.sh" in job["steps"][1]["run"]
    assert "${{" not in job["steps"][-1]["run"]  # its values reach the shell only through env
    assert report["needs"] == ["cases"] and "issues" in report["permissions"]
    title = report["steps"][-1]["env"]["TITLE"]
    assert "outputs.code == '4'" in title and "throttled" in title and "does not answer" in title
    assert title != ENV["TITLE"]  # never the sellers' issue
    assert "cases" not in str(FLOW["jobs"]["redeploy"]["needs"])  # a cases failure never dispatches a seller redeploy
