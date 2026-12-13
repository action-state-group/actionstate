#!/usr/bin/env python3
"""The one reader of a profile's case shelf (one book per support ticket, as `capsulectl book backfill run
--case-books` and `book case publish` make it), shared by scripts/run_case_set.py, scripts/run_daily.py,
scripts/run_weekly.py and scripts/rollup_day.py (#712, #833).

`get` and `cll list` take no --case, so a case book's records are listed through the `case_bundle` that
`book case set seal --payloads none` seals for it (headers only, conversation text withheld by digest);
each record's payload is then read by its own `get --capsule-id`. A seal writes: a book that changed since
its last case_bundle gets a new one, and a selection whose bundles changed gets a new case_set record. A
repeat over unchanged books with the same selection is reused and writes nothing.

The day a case belongs to is the UTC day of its first source row (evidencebook's report.CaseSourceStart,
the rule `--from/--to` selects by); the days its book committed records on are what a daily Close covers.
"""
import concurrent.futures
import contextlib
import datetime
import fcntl
import hashlib
import json
import os
import pathlib
import sys
import tempfile
import threading

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from capsulectl_calls import EvidenceUnavailable, case_books, payload, run  # noqa: E402
from clause_report import is_clause_report  # noqa: E402


def seal_set(ctl, profile, cases, payloads, period=None):
    """`book case set seal`; returns its JSON (set, cases: [{case, log_id, record}], size). `period` is
    (from, to), UTC dates both included: the cases whose first source row falls in it (evidencebook#1219)."""
    return run(ctl, "book", "case", "set", "seal", "--profile", profile, "--cases", cases, "--payloads", payloads,
               *(["--from", period[0], "--to", period[1]] if period else []))


def bundle_of(ctl, profile, record_id):
    """The evidence bundle a case_bundle record carries as its payload."""
    record = run(ctl, "get", "--profile", profile, "--capsule-id", record_id)
    for artifact in record.get("artifacts") or []:
        content = artifact.get("content")
        if isinstance(content, dict) and "bundle_kind" in content:
            return content
    raise EvidenceUnavailable(f"case_bundle {record_id} carries no bundle payload "
                              f"(sealed without its text, or its payload was purged)")


class NotJudgeable(EvidenceUnavailable):
    """A case book that was read but cannot be judged yet: it holds no conversation, or two, or its
    conversation states no time (a book still being imported, or one an interrupted pass left so).
    Any other failure (a `get` or a seal that fails) is not this: it stops the reading."""


# Every clause report's ActionID starts with this (its pre-rename word is kept so the identity string does not change).
REPORT_ACTION = "urn:evidencebook-skills:evaluation-report:"


# How many `get` processes read one case's records at once.
READ_WORKERS = 8


def read_case(ctl, profile, book_case, bundle):
    """(conversation capsule id, conversation body, [(capsule id, body)...], day) of one case. The bundle
    (sealed without text, so it always fits) lists the book's records; the payloads of the conversation and of
    our own reports are read one by one with `get --capsule-id`, which has no size limit. The conversation is
    the one record whose payload names a `case` block."""
    bodies, conversations = [], []
    records = [r for r in bundle.get("records") or [] if "/case/" not in (r.get("action_id") or "")]  # not the book's own root, import and index records
    # One `capsulectl get` process per record, about 0.1 s each and 40 or more a case: read together, in the records' order
    # (#1080, #817, #830). A `get` only reads, so concurrent reads change nothing, and a failure is raised as before.
    # A few records at a time, so the payloads of records this function drops are not all held at once.
    stop = threading.Event()  # set by the first failed read, at once: results come back in order, so the caller sees it later

    def read(record):
        if stop.is_set():
            return None
        try:
            return payload(ctl, profile, record["capsule_id"])
        except BaseException:
            stop.set()
            raise

    pool = concurrent.futures.ThreadPoolExecutor(max_workers=READ_WORKERS)
    try:
        for start in range(0, len(records), READ_WORKERS * 2):
            chunk = records[start:start + READ_WORKERS * 2]
            for record, body in zip(chunk, pool.map(read, chunk)):
                action_id = record.get("action_id") or ""
                if not isinstance(body, dict):
                    continue
                if action_id.startswith(REPORT_ACTION):
                    bodies.append((record["capsule_id"], body))
                elif isinstance(body.get("case"), dict):
                    conversations.append((record["capsule_id"], body))
    finally:
        pool.shutdown(wait=True, cancel_futures=True)  # an interrupt or a failure starts no read that has not begun
    if len(conversations) != 1:
        raise NotJudgeable(f"case {book_case}: its book holds {len(conversations)} conversation Capsules, "
                                  "not one; it cannot be judged")
    conv_id, conv = conversations[0]
    day = case_day(bundle, conv_id)
    # A report that names another conversation Capsule judged a conversation this book no longer holds:
    # it takes no part in reuse, the rollup or the determinations, whatever its verdict.
    bodies = [(i, b) for i, b in bodies if not is_clause_report(b) or b.get("source_capsule_id") == conv_id]
    bodies.append((conv_id, conv))
    return conv_id, conv, bodies, day


def _utc_day(stated):
    """The UTC date of an RFC 3339 time (a time with no offset is read as UTC), or None when it does not read."""
    if not isinstance(stated, str):
        return None
    try:
        when = datetime.datetime.fromisoformat(stated.replace("Z", "+00:00"))
    except ValueError:
        return None
    return (when.astimezone(datetime.timezone.utc) if when.tzinfo else when).date().isoformat()


def _first_source_times(bundle):
    """The `source_time_span.earliest` of each backfill_import record's own statement in a case bundle, as
    evidencebook reads them (report.CaseSourceStart over the import records' headers): not a same-named field
    of any other record or of a nested value."""
    for disclosure in (bundle.get("disclosures") or {}).values():
        record = disclosure.get("agent_input") if isinstance(disclosure, dict) else None
        if not isinstance(record, dict) or record.get("record_type") != "backfill_import":
            continue
        span = (record.get("statement") or {}).get("source_time_span")
        if isinstance(span, dict) and isinstance(span.get("earliest"), str):
            yield span["earliest"]


def case_day(bundle, conv_id):
    """The UTC day a case belongs to: the day of its first source row, the earliest `source_time_span.earliest`
    of its import records, which is evidencebook's rule (report.CaseSourceStart, the one `--from/--to` selects
    by), so the calendar and the period never place a case apart. A book with no timed import row falls back
    to the conversation Capsule's own time (provenance_mode.source_asserted_at, else its timestamp). Never
    today's date."""
    days = sorted(filter(None, map(_utc_day, _first_source_times(bundle))))
    if days:
        return days[0]
    for record in bundle.get("records") or []:
        if record.get("capsule_id") == conv_id:
            day = _utc_day((record.get("provenance_mode") or {}).get("source_asserted_at") or record.get("timestamp"))
            if day:
                return day
    raise NotJudgeable(f"conversation Capsule {conv_id} states no time, so its day on the calendar is unknown")


def committed_days(bundle, conv_id):
    """The UTC days on which a case book committed the records a daily Close is sealed for: its import
    records, its conversation Capsule and our clause reports. A Close covers its book's records by commit
    time (evidencebook `ownWindow`), so these are the days whose Close holds them. A published Capsule
    states its commit time in its evidence_record_header (its own `timestamp` is the producer's); a record
    of the book itself (root, import) is stamped when it is committed."""
    days = set()
    for record in bundle.get("records") or []:
        capsule_id = record.get("capsule_id")
        disclosure = (bundle.get("disclosures") or {}).get(capsule_id)
        kind = (disclosure or {}).get("agent_input", {}).get("record_type") if isinstance(disclosure, dict) else None
        header = record.get("evidence_record_header") or {}
        if kind == "backfill_import":
            day = _utc_day(record.get("timestamp"))
        elif capsule_id == conv_id or (record.get("action_id") or "").startswith(REPORT_ACTION):
            day = _utc_day(header.get("committed_at"))
        else:
            continue
        if day:
            days.add(day)
    return days


class ShelfCase:
    """One case book as read_shelf returns it. `conv_id`/`conv` are None for a book whose conversation
    Capsule is not published yet, or whose records could not be read (`error` says why); `source_day` is
    the day of its first source row, None when no import record states one (such a book is in no day's
    selection, as evidencebook's `--from/--to` leaves it out); `day` is case_day's, which falls back to the
    conversation's own time; `committed` holds the days a daily Close covers in it."""

    def __init__(self, book_case, record, conv_id, conv, bodies, source_day, day, committed, error=None):
        self.book_case, self.record, self.conv_id, self.conv = book_case, record, conv_id, conv
        self.bodies, self.source_day, self.day, self.committed, self.error = bodies, source_day, day, committed, error


def source_day(bundle):
    """The UTC day of a case book's first source row, or None when no import record states one."""
    days = sorted(filter(None, map(_utc_day, _first_source_times(bundle))))
    return days[0] if days else None


def read_shelf(ctl, profile, cases="all", payloads="none", period=None, strict=True, days=None):
    """`book case set seal` over the selection, then each book's records. Returns (the seal's JSON,
    [ShelfCase]). `strict` (run_case_set.py's reading) refuses a book it cannot judge: no conversation, two,
    or no stated time. Not strict (the cron skills'), such a book comes back with its error and no
    conversation, so one book still being imported, or one an interrupted pass left without its import
    record, never stops a day's judging or Closes of the others. With `days`, a book whose first source row
    (which its bundle states) is on none of those days is left out and none of its records is read, so a record
    there that cannot be read is neither seen nor reported (#817)."""
    if not strict and cases == "all" and period is None and not case_books(ctl, profile):
        return {}, []  # an empty shelf: `case set seal` refuses it, and the cron skills have nothing to read
    sealed = seal_set(ctl, profile, cases, payloads, period)
    out = []
    for entry in sealed.get("cases") or []:
        bundle = bundle_of(ctl, profile, entry["record"])
        first = source_day(bundle)
        if days is not None and first not in days:
            continue
        try:
            conv_id, conv, bodies, day = read_case(ctl, profile, entry["case"], bundle)
        except NotJudgeable as e:
            if strict:
                raise
            out.append(ShelfCase(entry["case"], entry["record"], None, None, [], first, first,
                                 committed_days(bundle, None), str(e)))
            continue
        out.append(ShelfCase(entry["case"], entry["record"], conv_id, conv, _on_case_day(bodies, day), first, day,
                             committed_days(bundle, conv_id)))
    return sealed, out


def judge_pin_digest(ctl, pin_input, work):
    """`capsulectl judge pin` over this run's pin input, written to a folder of this call's own under
    `work`: two runs sharing a work folder (two packs, one --out) never read each other's pin file."""
    with tempfile.TemporaryDirectory(dir=work, prefix="judge-pin-") as folder:
        path = pathlib.Path(folder) / "judge-pin.json"
        path.write_text(json.dumps(pin_input))
        return run(ctl, "judge", "pin", str(path))["judge_pin_digest"]


def _on_case_day(bodies, day):
    """The case's bodies with each clause report's `period` read as the case's own day. A report sealed
    before #833 states the day its run was given (run_case_set.py's --date), not its case's day; the
    stored Capsule keeps that, but every reader groups, deduplicates and reruns it by the case's day, the
    day its replacement would state (a rollup's rerun command for a run date on which no case falls
    would judge nothing). A report already on the case's day is the same object."""
    want = f"day:{day}"
    return [(i, dict(b, period=want) if is_clause_report(b) and day and b.get("period") != want else b)
            for i, b in bodies]


@contextlib.contextmanager
def shelf_lock(profile):
    """Held from reading a profile's case books to publishing their judgments, by every script that judges
    them (run_case_set.py, run_daily.py), so two runs never judge one case twice from the same snapshot:
    a judge call costs money, and two different answers for one clause would conflict. A per-user advisory
    lock, under the same HOME as the capsulectl profiles it names."""
    base = pathlib.Path(os.environ.get("XDG_STATE_HOME") or pathlib.Path.home() / ".local" / "state")
    path = base / "evidencebook-skills" / "locks" / f"{hashlib.sha256(profile.encode()).hexdigest()[:32]}.lock"
    path.parent.mkdir(parents=True, exist_ok=True)
    with open(path, "a") as handle:
        fcntl.flock(handle, fcntl.LOCK_EX)
        try:
            yield
        finally:
            fcntl.flock(handle, fcntl.LOCK_UN)
