# SPDX-License-Identifier: Apache-2.0
"""The alert for hosted sellers behind the release (evidencebook-skills#1037): its own workflow, and its own ci-red issue even
while another workflow's is open. The report script runs for real against a stand-in ``gh``."""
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


def test_it_is_scheduled_through_the_day_and_never_runs_on_a_pull_request():
    on = FLOW[True]  # YAML reads the key `on` as true
    assert set(on) == {"schedule", "workflow_dispatch"} and on["schedule"] == [{"cron": "17 */2 * * *"}]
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
