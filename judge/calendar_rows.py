"""The book rows a report's calendar view reads, and the dataset plan that selects them
(evidencebook-skills#747).

capsule-viewer's calendar draws from the sealed dataset of the Result: one `daily_run` row
for every day the daily run evaluated (a day with none is drawn "not run", never zero) and
one `case` row per judged case, both dated by `event_time_claim`
(capsule-viewer docs/design/report-views.md section 1 and chart-spec.md "Runs and not run";
reader: evidencebook report/charts.go:18,177-245). Nothing else writes them, so this module
does:

    day_rows(day_result)              -> [("daily_run", at, statement), ("case", at, statement), ...]
    dataset_plan(...)                 -> the Plan IR v0 `book result build --plan` runs over the book

and `append_rows` seals the rows through `capsulectl book record append` (evidencebook#1217).
The row shapes are the viewer note's; the plan is a population over the two record types and
a window over `event_time_claim` that is exactly the report's days, so the viewer's "not run"
covers the days inside the window and never the days after an open period.
"""
import argparse
import datetime
import json
import pathlib
import subprocess
import sys

import capsulectl_calls
import chart_views

DAILY_RUN = "daily_run"
CASE = "case"
WINDOW_FIELD = "event_time_claim"
PLAN_RECORD_TYPES = [CASE, DAILY_RUN]


def day_end(day):
    """The instant a day's rows are dated: its last second, UTC."""
    return f"{day}T23:59:59Z"


def _case_of(claim_id):
    return claim_id.split("::", 1)[0]


def day_rows(day, result, good_verdict="met"):
    """The rows one day's Result v0 yields: a `daily_run` (the day was evaluated) and one `case`
    per case with its case-level verdict (Sherlock2's roll-up, #747): `not_met` if any requirement
    is not met, else `not_evaluable` if any could not be judged, else `good_verdict`, the pack's
    name for a case that met all (chart_views.py: `met` for the airline pack, `met_all` for the EU
    one). `out_of_scope` and `not_yet_in_force` stay out of the roll-up and never count as met: a
    case with only those reads `not_evaluable`."""
    by_case = {}
    for claim in result.get("claims", []):
        by_case.setdefault(_case_of(claim["id"]), []).append(claim["verdict"])
    at = day_end(day)
    rows = [(DAILY_RUN, at, {"judgment": f"{len(by_case)} cases judged"})]
    for case_id in sorted(by_case):
        verdicts = by_case[case_id]
        judged = [v for v in verdicts if v not in ("out_of_scope", "not_yet_in_force")]
        if "not_met" in judged:
            verdict = "not_met"
        elif judged and all(v == "met" for v in judged):
            verdict = good_verdict
        else:
            verdict = "not_evaluable"  # also a case with only out_of_scope or not_yet_in_force claims
        rows.append((CASE, at, {"verdict": verdict, "case": case_id}))
    return rows


def dataset_plan(book_id, through_seq, first_day, last_day, contract_ref, pack):
    """The Plan IR v0 (aac spec/evidence-plan-ir-v0.md) `book result build --plan` runs: the
    book's daily_run and case records through `through_seq`, windowed to the report's days and
    to this pack's rows (`statement.pack`), so two packs or two runs in one book never add to one
    another's day. The header holds fixed values and the window's last day, so the same rows give the same plan."""
    datetime.date.fromisoformat(first_day)
    datetime.date.fromisoformat(last_day)

    def node(node_id, operator, params, inputs):
        return {"id": node_id, "family": "traditional", "operator": operator, "tier": "recomputed",
                "classification": "CLOUD_SAFE", "contract_ref": contract_ref, "inputs": inputs, "params": params}

    return {
        "header": {"ir_version": "evidence-plan-ir-v0", "contract_ref": contract_ref,
                   "planner_id": "local:evidencebook-skills-report",
                   "created_at": day_end(last_day), "replay_seed": "report-calendar-v1"},
        "nodes": [
            node("population", "traditional.population",
                 {"book_id": book_id, "through_seq": through_seq, "record_types": PLAN_RECORD_TYPES}, []),
            node("window", "traditional.window",
                 {"field": WINDOW_FIELD, "from": first_day, "to": last_day},
                 [{"by": "node", "node_id": "population"}]),
            node("pack", "traditional.filter", {"where": [{"field": "statement.pack", "equal": pack}]},
                 [{"by": "node", "node_id": "window"}]),
        ],
    }


def append_rows(run, capsulectl, profile, rows, pack):
    """Seal each row with `capsulectl book record append` and return the last append's printed
    {book_id, seq, ...} (record_id, event_time_claim, already_recorded): the plan reads the book through that seq. `run(capsulectl, *args)` is
    capsulectl_calls.run (the parsed JSON of the command)."""
    last = None
    for record_type, at, statement in rows:
        if record_type == DAILY_RUN:
            args = ["daily-run", "--at", at, "--judgment", statement["judgment"], "--pack", pack]
        else:
            args = ["case", "--at", at, "--case-id", statement["case"], "--verdict", statement["verdict"], "--pack", pack]
        last = run(capsulectl, "book", "record", "append", *args, "--profile", profile)
    return last


def calendar_decl(spec_path):
    """(pack_id, good_verdict) when the pack declares a calendar view in chart_views.PACK_VIEWS
    (the pack is the compiled contract's id, `<pack_id>/v<n>`), else None."""
    pack_id = json.loads(pathlib.Path(spec_path).read_text()).get("contract", "").split("/")[0]
    lanes = (chart_views.PACK_VIEWS.get(pack_id) or {}).get("calendar")
    if not lanes:
        return None
    classes = next(l["classes"] for l in lanes if l["role"] == "judgment")
    return pack_id, next(v for v, c in classes.items() if c == "good")


def write_charts(spec_path, out):
    """Write the pack's chart views, the list `book report build --charts` takes, to `out`.
    False when the pack declares none."""
    pack_id = json.loads(pathlib.Path(spec_path).read_text()).get("contract", "").split("/")[0]
    block = chart_views.build_block(pack_id)
    if not block:
        return False
    pathlib.Path(out).write_text(json.dumps(block["charts"]))
    return True


def main(argv):
    if argv[:1] == ["charts"]:
        ap = argparse.ArgumentParser(prog="calendar_rows.py charts")
        ap.add_argument("--spec", required=True)
        ap.add_argument("--out", required=True)
        args = ap.parse_args(argv[1:])
        return 0 if write_charts(args.spec, args.out) else 3
    """Append the window's rows to the book and write the dataset plan `book result build --plan`
    runs. Exit 0: plan written. Exit 3: nothing to draw (the pack declares no calendar, or this
    capsulectl cannot append rows); report.sh then builds the Result without a plan, as before."""
    ap = argparse.ArgumentParser(description=main.__doc__)
    ap.add_argument("--profile", required=True)
    ap.add_argument("--spec", required=True)
    ap.add_argument("--capsulectl", default="capsulectl")
    ap.add_argument("--first", required=True)
    ap.add_argument("--last", required=True)
    ap.add_argument("--plan-out", required=True, type=pathlib.Path)
    ap.add_argument("--day-result", action="append", default=[], metavar="DAY=FILE")
    args = ap.parse_args(argv)
    decl = calendar_decl(args.spec)
    if decl is None:
        print("calendar rows: the pack declares no calendar view, none appended", file=sys.stderr)
        return 3
    probe = subprocess.run([args.capsulectl, "book", "record", "append", "--help"], capture_output=True, text=True)
    if probe.returncode != 0:
        print(f"calendar rows: {args.capsulectl} has no `book record append` (evidencebook#1217); "
              "the page is built without a calendar", file=sys.stderr)
        return 3
    pack_id, good = decl
    spec = json.loads(pathlib.Path(args.spec).read_text())
    contract_ref = spec.get("contract_ref") or spec["contract"]
    rows = []
    for item in args.day_result:
        day, _, path = item.partition("=")
        rows += day_rows(day, json.loads(pathlib.Path(path).read_text()), good)
    last = append_rows(capsulectl_calls.run, args.capsulectl, args.profile, rows, contract_ref)
    if last is None:
        print("calendar rows: no day to record", file=sys.stderr)
        return 3
    plan = dataset_plan(last["book_id"], last["seq"], args.first, args.last, contract_ref, contract_ref)
    args.plan_out.write_text(json.dumps(plan, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
