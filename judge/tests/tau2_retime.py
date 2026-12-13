#!/usr/bin/env python3
"""Tests only: a copy of a tau2 results file with trial 0's conversations moved to other days, so a pipeline test
gets books on several days. Each conversation and its messages move by the same whole days, clock time kept.
The reader itself never moves a day (examples/quickstart/tau2_reader.py).

    tau2_retime.py RESULTS OUT TASKS DAY STEP [DAYS]
        TASKS (comma-separated, in order): the i-th lands on DAY + i*STEP days, wrapping within DAYS days of DAY
        when DAYS is given
"""
import datetime as dt
import json
import sys

KEYS = ("timestamp", "start_time", "end_time")


def move(record: dict, delta: dt.timedelta) -> None:
    for key in KEYS:
        if record.get(key):
            record[key] = (dt.datetime.fromisoformat(record[key]) + delta).isoformat()


def main(results, out, tasks, day, step, days=None):
    with open(results) as f:
        data = json.load(f)
    sims = {str(s["task_id"]): s for s in data["simulations"] if s["trial"] == 0}
    for i, task in enumerate(tasks.split(",")):
        sim = sims[task]
        offset = i * int(step)
        to = dt.date.fromisoformat(day) + dt.timedelta(days=offset % int(days) if days else offset)
        delta = to - dt.datetime.fromisoformat(sim["timestamp"]).date()
        move(sim, delta)
        for msg in sim["messages"]:
            move(msg, delta)
    with open(out, "w") as f:
        json.dump(data, f)


if __name__ == "__main__":
    main(*sys.argv[1:])
