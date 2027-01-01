#!/usr/bin/env python3
"""Every job that reports a red run also reports one stopped by its time limit.

A job past timeout-minutes ends "cancelled", not "failure", so a report job
gated on failure() alone stays silent. A report job is a job that runs
report-failure.sh in a step with no condition of its own.
"""
import pathlib
import re
import sys

WORKFLOWS = pathlib.Path(__file__).resolve().parents[1] / "workflows"
NEEDED = "always() && (failure() || contains(needs.*.result, 'cancelled'))"
# Not yet changed. Remove a name when its report job takes the condition: the test fails if it is still listed then.
WAITING = set()
# skills.yml reports through its result job: its other jobs' cancellations include one that is not a failure (a
# macOS job that never got a runner, evidencebook#1939). After a job's time limit cancelled() and failure() are both
# false in a dependent job (run 53078239469), so the red result job is what makes failure() true, and the result
# job's own time limit is read from needs.result.result. ci-scripts_test.sh holds that condition.
THROUGH_RESULT = {"skills.yml"}
# A job the reporter does not need is one it cannot see fail or run out of time. The one exception: skills.yml's
# obligations-report (always(), needed by the reporter) turns red for a part that failed, timed out or was skipped.
UNSEEN = {"skills.yml": {"obligations-report-part"}}


def jobs(text):
    body = re.split(r"(?m)^jobs:\n", text, maxsplit=1)[-1]
    parts = re.split(r"(?m)^  ([A-Za-z0-9_-]+):\n", body)
    return dict(zip(parts[1::2], parts[2::2]))


def report_jobs(text):
    return {name: job for name, job in jobs(text).items()
            if name in ("report", "report-failure") and "report-failure.sh" in job}


def needs(job):
    line = re.search(r"(?m)^    needs: \[(.*)\]$", job)
    return [n.strip() for n in line.group(1).split(",")] if line else []


def handles_timeout(job):
    condition = re.search(r"(?m)^    if: (.*)$", job)
    return bool(condition) and condition.group(1).startswith(NEEDED + " && ")


def problems(files):
    found = []
    for name, text in sorted(files.items()):
        reporting = report_jobs(text)
        if "report-failure.sh" in text and not reporting:
            found.append(f"{name}: runs report-failure.sh but has no report job")
        for job, body in sorted(reporting.items()):
            missing = set(jobs(text)) - set(reporting) - set(needs(body)) - UNSEEN.get(name, set())
            if missing:
                found.append(f"{name}: {job} does not need {', '.join(sorted(missing))}")
        if name in THROUGH_RESULT:
            continue
        silent = sorted(job for job, body in reporting.items() if not handles_timeout(body))
        if silent and name not in WAITING:
            found.append(f"{name}: {', '.join(silent)} is silent when a job runs out of time")
        if reporting and not silent and name in WAITING:
            found.append(f"{name}: takes the condition now, remove it from WAITING")
    return found


def main():
    files = {p.name: p.read_text() for p in WORKFLOWS.glob("*.yml")}
    # The check itself: a report job on failure() alone is found.
    old = "jobs:\n  report-failure:\n    if: failure() && github.event_name == 'schedule'\n    run: report-failure.sh\n"
    assert problems({"x.yml": old}), "a report job on failure() alone passed"
    blind = ("jobs:\n  result:\n    run: x\n  report-failure:\n    needs: [a]\n    if: " + NEEDED
             + " && x\n    run: report-failure.sh\n")
    assert problems({"x.yml": blind}), "a report job that does not need every job passed"
    found = problems(files)
    for line in found:
        print("FAIL", line)
    if not found:
        print("ok   report jobs: a stopped job is reported; waiting:", ", ".join(sorted(WAITING)))
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main())
