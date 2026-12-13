"""The book rows a report's calendar view reads, and the dataset plan that selects them
(evidencebook-skills#747).

capsule-viewer's calendar draws from the sealed dataset of the Result: one `daily_run` row
for every day the daily run evaluated (a day with none is drawn "not run", never zero) and
one `case` row per judged case, both dated by `event_time_claim`
(capsule-viewer docs/skills/design/report-views.md section 1 and chart-spec.md "Runs and not run";
reader: evidencebook report/charts.go:18,177-245), and one `adjudication` row per person's blind
re-grade of a judged report, dated by the rating's `rated_at` (the calendar's `◆ {n} recorded`,
report-views.md "Calendar cells, timeline and co-failure"; evidencebook-skills#862). Nothing else
writes them, so this module does:

    day_rows(day_result, ...)         -> [("daily_run", at, statement), ("case", at, statement), ...]
    dataset_plan(...)                 -> the Plan IR v0 `book result build --plan` runs over the book

and `append_rows` seals the rows in one `capsulectl book record append rows` call (evidencebook#1438).
The row shapes are the viewer note's; the plan is a population over the three record types and
a window over `event_time_claim` that is exactly the report's days, so the viewer's "not run"
covers the days inside the window and never the days after an open period.
"""
import pathlib as _pl, sys as _sys
_sibling_dirs = ('../compiler',)  # code folders this module imports from; one flat import namespace
for _rel in _sibling_dirs:
    _p = str((_pl.Path(__file__).resolve().parent / _rel).resolve())
    if _p not in _sys.path:
        _sys.path.append(_p)

import argparse
import datetime
import hashlib
import json
import pathlib
import re
import subprocess
import sys

import capsulectl_calls
import chart_views
from published_contracts import resolve_contract_ref
from rollup import informational_from_clauses

DAILY_RUN = "daily_run"
CASE = "case"
ADJUDICATION = "adjudication"
WINDOW_FIELD = "event_time_claim"
PLAN_RECORD_TYPES = [CASE, DAILY_RUN, ADJUDICATION]


def day_end(day):
    """The instant a day's rows are dated: its last second, UTC."""
    return f"{day}T23:59:59Z"


def _case_of(claim_id):
    return claim_id.split("::", 1)[0]


def day_rows(day, result, good_verdict="met", informational=frozenset()):
    """The rows one day's Result v0 yields: a `daily_run` (the day was evaluated) and one `case`
    per case with its case-level verdict (Sherlock2's roll-up, #747): `not_met` if any requirement
    is not met, else `not_evaluable` if any could not be judged, else `good_verdict`, the pack's
    name for a case that met all (chart_views.py: `met` for the airline pack, `met_all` for the EU
    one). `out_of_scope` and `not_yet_in_force` stay out of the roll-up and never count as met: a
    case with only those reads `not_evaluable`.

    A claim of a requirement in `informational` (the clause ids the pack marks informational,
    rollup.informational_from_clauses) is set aside as the rollup sets it aside: it never decides the
    case (Steven, 2026-11-01, evidencebook-skills#68). The case keeps its row, so a case whose only
    results are informational reads `not_evaluable`, as one with only out_of_scope claims does; the
    calendar has no value of its own for it (capsule-viewer#1044, Sherlock2's round 2; the legend
    sentence is the viewer's)."""
    by_case = {}
    for claim in result.get("claims", []):
        requirement = claim.get("requirement_ref") or claim["id"].split("::", 1)[-1]
        verdicts = by_case.setdefault(_case_of(claim["id"]), [])
        if requirement not in informational:
            verdicts.append(claim["verdict"])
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
            verdict = "not_evaluable"  # also a case with only out_of_scope, not_yet_in_force or informational claims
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


def rows_tag(contract_ref, rows, scope=None):
    """The tag (`statement.pack`) the rows are appended under and the plan selects by: the contract_ref, `+`,
    and 16 hex characters of a digest over `scope` and the rows. `scope` is the case-set path's whole set id
    (judge/run_case_set.py), or the book the rows go into on report.sh's path (main), so rows sealed in an
    earlier window's book never stand for this run's: a plan reads one book (#916). Rows the same report wrote
    before with other verdicts, or before an informational rule was set aside (capsule-viewer#1044), carry
    another tag, so a rerun never counts a case twice; the same scope and rows give the same tag."""
    body = json.dumps(rows, sort_keys=True) if scope is None else json.dumps([scope, rows], sort_keys=True)
    return f"{contract_ref}+{hashlib.sha256(body.encode()).hexdigest()[:16]}"


def append_rows(capsulectl, profile, rows, pack):
    """Seal the rows in one `capsulectl book record append rows` call and return each row's printed
    {record_type, book_id, seq, record_id, event_time_claim, already_recorded}, in row order: plan_book reads
    the book and seq the plan needs from all of them. Any other answer stops the run (EvidenceUnavailable),
    naming the line that failed; the same rows again finish a partial write, adding none twice."""
    if not rows:
        return []
    lines = []
    for record_type, at, statement in rows:
        row = {"type": record_type.replace("_", "-"), "at": at, "pack": pack}
        if record_type == DAILY_RUN:
            row["judgment"] = statement["judgment"]
        elif record_type == ADJUDICATION:
            # No agreement is passed: capsulectl reads both capsules and seals it (evidencebook#1283).
            row.update(report_digest=statement["report_digest"], rating_capsule_id=statement["rating_capsule_id"])
        else:
            row.update(case_id=statement["case"], verdict=statement["verdict"])
        lines.append(json.dumps(row))
    try:
        proc = subprocess.run([capsulectl, "book", "record", "append", "rows", "--file", "-", "--profile", profile],
                              input="\n".join(lines) + "\n", capture_output=True, text=True)
    except OSError as e:
        raise capsulectl_calls.EvidenceUnavailable(f"capsulectl book record append rows could not run: {e}") from e
    try:
        out = json.loads(proc.stdout)
    except ValueError:
        out = None
    out = out if isinstance(out, dict) else {}
    receipts, failed = out.get("rows"), out.get("failed")
    if (proc.returncode == 0 and failed is None and isinstance(receipts, list) and len(receipts) == len(rows)
            and all(isinstance(r, dict) and isinstance(r.get("book_id"), str) and isinstance(r.get("seq"), int)
                    for r in receipts)):
        return receipts
    if isinstance(failed, dict):
        # line 0: the failure is not about one row (the book would not open, or the checkpoint failed).
        where = f"line {failed['line']}: " if failed.get("line") else ""
        receipts = receipts if isinstance(receipts, list) else []
        held = sum(1 for r in receipts if isinstance(r, dict) and r.get("already_recorded"))
        why = (f"{where}{failed.get('error')}; of {len(rows)} row(s), {len(receipts) - held} written by this call "
               f"and {held} held already; a rerun writes any left")
    else:
        why = out.get("error") or f"no receipt for each of the {len(rows)} row(s)"
    raise capsulectl_calls.EvidenceUnavailable(
        f"capsulectl book record append rows exited {proc.returncode}: {why}: {proc.stderr.strip()}")


def current_book(capsulectl, profile):
    """The book `book result build` writes into and a dataset plan must read (evidencebook
    capsulectl/internal/book/resultplan.go): the profile's newest window (`book window list` lists
    them oldest first), or None for a store not split by window, which has one book. Any other
    failure stops the run (EvidenceUnavailable), as judge/run_weekly.py `windowed` does."""
    proc = subprocess.run([capsulectl, "book", "window", "list", "--profile", profile], capture_output=True, text=True)
    if proc.returncode != 0:
        if "not split by window" in proc.stderr + proc.stdout:
            return None
        raise capsulectl_calls.EvidenceUnavailable(
            f"capsulectl book window list exited {proc.returncode}: {proc.stderr.strip()}")
    try:
        book = json.loads(proc.stdout)["windows"][-1]["log_id"]
    except (ValueError, KeyError, IndexError, TypeError) as e:
        raise capsulectl_calls.EvidenceUnavailable(f"capsulectl book window list printed no newest window: {e}") from e
    if not isinstance(book, str) or not book:
        raise capsulectl_calls.EvidenceUnavailable(f"capsulectl book window list names its newest window {book!r}")
    return book


def plan_book(current, appended):
    """(book_id, through_seq, held elsewhere) for the dataset plan, given `current` (current_book) and the
    rows `appended` (each append's printed result): through_seq is the highest seq of the rows in that book,
    or in the one book a store not split by window has. A repeated row is returned where it was first
    sealed, which can be an earlier window (evidencebook capsulectl/internal/book/record.go heldRow): such
    rows are counted, never mixed into through_seq, since a plan reads one book. book_id is None when no row
    is in that book."""
    book = current
    if book is None:
        books = {a["book_id"] for a in appended}
        if len(books) > 1:
            raise capsulectl_calls.EvidenceUnavailable(
                f"the calendar rows were appended to {len(books)} books of a store with no window")
        book = next(iter(books), None)
    here = [a["seq"] for a in appended if a["book_id"] == book]
    return (book if here else None), (max(here) if here else None), len(appended) - len(here)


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


# The first capsulectl release that writes and draws every calendar a report asks for: `book record append
# rows` (evidencebook#1438; v0.1.7). Its viewer floor is older: a week or a partial month needs v0.1.5
# (capsule-viewer#819), and an empty lane v0.1.4 (evidencebook#1226).
CALENDAR_RELEASE = "capsulectl v0.1.7"

# The build's refusals of a calendar that an older capsulectl's viewer cannot draw (capsule-viewer#819,
# evidencebook#1226). The run stops on them: a page built without its calendar would read "Days not
# recorded" for days the book recorded (Sherlock2, evidencebook-skills#916).
OLD_VIEWER_REFUSALS = ("view-window-not-months", "must be a list of groups")


class CalendarUnavailable(Exception):
    """A pack that declares a calendar view, and a capsulectl or a build that cannot draw it: the run stops
    before a page is written (#916)."""


def unavailable(what):
    return CalendarUnavailable(
        f"the pack declares a calendar view and {what}, so the page would read \"Days not recorded\" for days the "
        f"book recorded; no page was written or replaced. Install {CALENDAR_RELEASE} or later and rerun")


def old_viewer_refusal(text):
    """The CalendarUnavailable for a charted build's refusal `text` when it is one an older viewer gives,
    else None (any other refusal is the build's own failure)."""
    found = next((r for r in OLD_VIEWER_REFUSALS if r in text), None)
    return unavailable(f"this capsulectl's viewer refused to draw it ({found})") if found else None


def _help(capsulectl, *verb):
    """The full `--help` text of a capsulectl verb, or None when it exits non-zero (no such verb)."""
    done = subprocess.run([capsulectl, *verb, "--help"], capture_output=True, text=True)
    return done.stdout + done.stderr if done.returncode == 0 else None


def preflight(spec_path, capsulectl):
    """Before anything is judged or sealed: calendar_decl(spec_path), and for a pack that declares a calendar
    view, whether this capsulectl can append its rows and pass the views to the page build. Raises
    CalendarUnavailable when it cannot."""
    decl = calendar_decl(spec_path)
    if decl is None:
        return None
    # A capsulectl without the batch verb prints `append`'s own help and exits 0, so the probe reads for its flag.
    rows_help = _help(capsulectl, "book", "record", "append", "rows")
    if rows_help is None or not re.search(r"^\s+--file\s", rows_help, re.M):
        raise unavailable(f"{capsulectl} has no `book record append rows` (evidencebook#1438)")
    build = _help(capsulectl, "book", "report", "build")
    if build is None or not re.search(r"^\s+--charts\s", build, re.M):
        raise unavailable(f"{capsulectl}'s `book report build` has no --charts")
    return decl


def main(argv):
    """`charts --spec S --out F`: write the pack's chart views (exit 3: it declares none).
    `preflight --spec S --capsulectl C`: print {"calendar": true|false}; exit 4 when the pack declares a calendar
    view this capsulectl cannot draw.
    `refusal`: read a charted build's stderr; exit 4 with the stop message when an older viewer refused the
    calendar (OLD_VIEWER_REFUSALS), else exit 0.
    Otherwise: append the window's rows to the book and write the dataset plan `book result build --plan` runs.
    Exit 0: plan written. Exit 3: the pack declares no calendar view; report.sh then builds the Result without a
    plan, as before. Exit 4: the pack declares one this capsulectl cannot draw. Any other failure exits 1: for a
    pack with a calendar view, the run never goes on without it (#916)."""
    try:
        return _main(argv)
    except CalendarUnavailable as e:
        print(f"calendar: {e}", file=sys.stderr)
        return 4
    except capsulectl_calls.EvidenceUnavailable as e:
        print(f"calendar rows: {e}", file=sys.stderr)
        return 1


def _main(argv):
    if argv[:1] == ["charts"]:
        ap = argparse.ArgumentParser(prog="calendar_rows.py charts")
        ap.add_argument("--spec", required=True)
        ap.add_argument("--out", required=True)
        args = ap.parse_args(argv[1:])
        return 0 if write_charts(args.spec, args.out) else 3
    if argv[:1] == ["refusal"]:
        # A charted build's stderr on stdin: the stop message for an older viewer's refusal (exit 4), else exit 0.
        found = old_viewer_refusal(sys.stdin.read())
        if found:
            raise found
        return 0
    if argv[:1] == ["preflight"]:
        ap = argparse.ArgumentParser(prog="calendar_rows.py preflight")
        ap.add_argument("--spec", required=True)
        ap.add_argument("--capsulectl", default="capsulectl")
        args = ap.parse_args(argv[1:])
        print(json.dumps({"calendar": preflight(args.spec, args.capsulectl) is not None}))
        return 0
    ap = argparse.ArgumentParser(description=main.__doc__)
    ap.add_argument("--profile", required=True)
    ap.add_argument("--spec", required=True)
    ap.add_argument("--capsulectl", default="capsulectl")
    ap.add_argument("--first", required=True)
    ap.add_argument("--last", required=True)
    ap.add_argument("--plan-out", required=True, type=pathlib.Path)
    ap.add_argument("--day-result", action="append", default=[], metavar="DAY=FILE")
    args = ap.parse_args(argv)
    decl = preflight(args.spec, args.capsulectl)
    if decl is None:
        print("calendar rows: the pack declares no calendar view, none appended", file=sys.stderr)
        return 3
    pack_id, good = decl
    spec = json.loads(pathlib.Path(args.spec).read_text())
    contract_ref = resolve_contract_ref(spec)
    informational = informational_from_clauses(spec["clauses"])
    rows = []
    for item in args.day_result:
        day, _, path = item.partition("=")
        rows += day_rows(day, json.loads(pathlib.Path(path).read_text()), good, informational)
    if not rows:
        raise capsulectl_calls.EvidenceUnavailable("the pack declares a calendar view and no day was given to record")
    # The rows are tagged with the book they go into, so a rerun after the window rolled seals them afresh in the
    # new book rather than finding them held in the old one, which a plan over the new book cannot read.
    current = current_book(args.capsulectl, args.profile)
    tag = rows_tag(contract_ref, rows, current or "")
    appended = append_rows(args.capsulectl, args.profile, rows, tag)
    after = current_book(args.capsulectl, args.profile)
    book_id, through_seq, elsewhere = plan_book(after, appended)
    if after != current and not elsewhere:
        # The window rolled before the first append: every row is in the new book, under a tag naming the one
        # read above, so a rerun there would seal them again under another tag. Stop and rerun instead.
        raise capsulectl_calls.EvidenceUnavailable(
            "the store's window rolled before the calendar rows were appended: they are in the current book under "
            "a tag naming the previous one, so a rerun would seal them twice; nothing was built. Rerun: the rows "
            "are then sealed and tagged in the current window")
    if elsewhere or book_id is None:
        raise capsulectl_calls.EvidenceUnavailable(
            f"{elsewhere} of the {len(appended)} calendar rows are held in another book than the profile's current "
            "one (the window rolled while they were appended), and a plan reads one book; nothing was built. "
            "Rerun: the rows are then sealed in the current window")
    plan = dataset_plan(book_id, through_seq, args.first, args.last, contract_ref, tag)
    args.plan_out.write_text(json.dumps(plan, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
