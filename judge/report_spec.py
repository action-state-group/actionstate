#!/usr/bin/env python3
"""Report from records, with no judge: a declarative "report spec" YAML names
which sealed records count, how to group them (by day, by region, ...), which
sums/counts to compute, and which thresholds or per-record invariants make a
claim met/unmet -- computed deterministically, with no rubric and no Jev.
Every claim this module produces carries tier "recomputed" and cites the
capsule ids of the records it was computed from, so the report and the
verifier can both recompute it from the same book.

This is judge/rollup_day.py's sibling, not its replacement: where
rollup_day.py turns a day's JUDGED clause-report/v1 capsules (one Jev
verdict per clause per case) into a Result v0 document, this module turns the
SEALED RECORDS THEMSELVES -- no judge in the loop at all -- into the same
Result v0 shape, by calling the exact same judge/result_v0.py functions
(build_result_v0_for_day) rollup_day.py calls. A "case" (one conversation) is
the group-less building block in both modules; what differs is only how a
criterion's verdict gets decided -- a judge's answer there, a declarative
spec's deterministic computation here.

    python3 judge/report_spec.py --profile tau2 --spec compiler/specs/tau2-airline-no-judge.yaml \\
        --capsulectl capsulectl --generated-at 2026-09-23T23:59:59Z --out RUN_DIR/rollup

Writes one result-v0-<group>.json per group (day, or whatever --spec's
group_by names) plus a summary.json -- the same file-naming convention
rollup_day.py uses, so judge/report.sh's tail (book result build ->
checkpoint -> disclose -> book report build) runs identically over either module's output.

Report spec v1 shape (see compiler/specs/tau2-airline-no-judge.yaml for a worked
example, compiler/specs/mesh-llm-settlement-draft.yaml for a second use case's DRAFT):

    spec_version: report-spec/v1
    id: <becomes the contract id>
    version: <int, becomes the contract_ref "<id>@<version>">
    title: <free text, the report's headline>
    group_by: day              # or the name of any field a source's own
                                # `fields:` mapping projects (e.g. region, or
                                # a `join` composite of two fields for a
                                # "per region per day" grouping -- see
                                # apply_field_projections's own docstring)
    sources:
      - name: <referenced by other sources/metrics/claims>
        kind: case | record | tool_result | flatten
        # kind: case        -- one row per sealed conversation record (a book
        #   entry whose payload is {"case": {...}, "agent_interaction": {...}}).
        #   Built-in fields: case_id, day, tool_call_count, the three record-
        #   completeness answers (see task_record_checks), plus whatever
        #   `fields:` (dotted paths into the payload) names.
        # kind: record      -- `case`'s sibling for a use case whose sealed
        #   records aren't tau2's conversation shape: `match:` (dotted path ->
        #   required value, e.g. {record_type: mesh-settlement-exchange/v1})
        #   selects which book records count; `fields:` projects whatever the
        #   use case's own record carries (e.g. peer_id, served, earned, paid).
        # kind: tool_result -- `from:` a case source, `tool_name:` the tool
        #   whose JSON-parsed result becomes the row (one row per call),
        #   carrying the parent's case_id/day plus the result's own fields
        #   verbatim (e.g. tau2's cancel_reservation result: reservation_id,
        #   cabin, insurance, payment_history, ...).
        # kind: flatten     -- `from:` a tool_result (or case) source, `path:`
        #   a field on it holding a list; one row per list entry, carrying the
        #   parent's scalar fields plus the entry's own. `match_offsets_field:`
        #   (optional) computes __has_offset_match per row: true when some
        #   OTHER entry in the SAME parent list carries the negated amount --
        #   a generic ledger-reconciliation primitive (a charge offset by a
        #   refund, a debit offset by a credit), not specific to one domain.
        #   `where:` (optional, evaluated after __has_offset_match so it can
        #   read it) keeps only matching entries.
    metrics:
      - name: <referenced by threshold claims and the report title; not
              "title" or "period", which the title template already uses>
        source: <a source name>
        op: count | count_distinct | sum
        field: <dotted into the row, required for sum and count_distinct;
                sum needs a finite, non-boolean number on every row>
        where: <optional safe_expr string, filters rows before aggregating>
        abs: <optional bool, sum only -- abs() of the total, for signed ledgers>
    claims:
      - id: <becomes requirement_ref; "<group>::<id>" becomes the claim id>
        description: <free text>
        kind: threshold
        metric: <a metric name, evaluated for this group>
        op: "<=" | ">=" | "<" | ">" | "==" | "!="
        value: <number, or a safe_expr string over this group's own metrics>
      - id: <...>
        kind: forall
        source: <a source name>
        assert: <safe_expr string over one row of that source; must hold for
                 EVERY row in this group for the claim to be met -- not_evaluable
                 when the group has no rows for that source>
        where: <optional safe_expr: only rows it accepts count for this claim;
               none left is the zero-rows case>
        not_evaluable_when: <optional safe_expr: any row it matches makes the
                            claim not_evaluable, before `where` is applied>
    switches:
      out_of_scope_verdict: <optional bool, default false: a claim with
                             readable sources and zero rows is out_of_scope
                             instead of not_evaluable (claims may opt out with
                             never_out_of_scope: true)>
    presentation:
      card: <one of capsule-cli's reportCards, e.g. "outcome", "settlement">
      title_template: <a str.format() template over {title}, {period}, and
                       every metric name (a missing metric reads "unknown";
                       a bare numeric field gets comma thousands separators,
                       "{n}" -> "1,919", unless it carries its own spec,
                       "{n:.2f}"), rendered once per group and passed
                       to `capsulectl book report build --presentation` -- the
                       Result v0 View block's own schema is closed over
                       spec_version/producer_name/logo_data_url/title (no room
                       for a custom metrics block), so the computed sums/counts
                       surface in the report's title line, not as a new field>

Fail-closed: missing or unreadable evidence is not_evaluable, never met and
never zero. A claim is met or not_met only when every row it reads could be
read and carries every field its expression reads. Otherwise it is
not_evaluable:
- a tool result that is missing, not JSON or not an object, a ledger list
  that is missing or not a list, or an entry that is not an object or tries
  to set a provenance/grouping field, is kept as an UNREADABLE row, never
  skipped;
- an expression that reads a field the row does not carry (safe_expr
  MissingField; absent is never None);
- a sum over a value that is not a finite number;
- readable sources but zero rows to check (a forall over zero rows, a
  threshold whose metrics aggregate nothing), when the out_of_scope switch is
  off or the claim is never_out_of_scope.
With `switches: {out_of_scope_verdict: true}` (ruling 10) a zero-rows claim is
out_of_scope ("did not apply") instead, citing the records examined to find
that (summary.json; evaluate_group), or not_evaluable when there are none to
cite. Its contract grants out_of_scope_allowed (compiler/evidence_contract.py
from_report_spec), so the Result carries it as a claim in
aggregate.buckets.out_of_scope; a spec version published before that grant
(#798) keeps the legacy exclusion (judge/result_v0.py). A claim is never met on zero
rows. A claim may set `never_out_of_scope: true` to stay not_evaluable.
A threshold claim cites the records behind EVERY metric it uses, its `value`
side included. summary.json lists each not_evaluable claim's reason per group.
"""
import pathlib as _pl, sys as _sys
_sibling_dirs = ('../compiler',)  # code folders this module imports from; one flat import namespace
for _rel in _sibling_dirs:
    _p = str((_pl.Path(__file__).resolve().parent / _rel).resolve())
    if _p not in _sys.path:
        _sys.path.append(_p)

import argparse
import ast
import datetime
import hashlib
import json
import math
import pathlib
import re
import string
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from capsulectl_calls import case_id_of, list_capsules, parse_rfc3339, payload, provenance_mode_of  # noqa: E402
from result_v0 import (PROVENANCE_MODES, build_result_v0_for_day, coverage_report_from_records,  # noqa: E402
                       legacy_ungranted, report_title)
from rollup import RollupError  # noqa: E402
from safe_expr import ExprError, MissingField, RecordValueError, check_expr, eval_expr  # noqa: E402

_SCALAR_TYPES = (str, int, float, bool, type(None))

# A row whose evidence could not be read (a tool result that is missing, not
# JSON or not an object; a ledger list that is missing or not a list; an entry
# that is not an object or tries to set a protected field) is KEPT, marked with
# this key and the reason. It is never dropped: a dropped row makes a forall
# vacuously true and a count or sum too small. Any metric or claim over a
# source holding one is not_evaluable.
UNREADABLE = "__unreadable"

# Fields a tool result or ledger entry may never set on its row: the
# provenance (every "__" field, e.g. __capsule_id) and grouping fields the
# engine carries from the parent. Setting one could move a row to another
# group or make a claim cite an unrelated record.
_ALWAYS_PROTECTED = ("day", "case_id")

# Metric names the title template already uses for its own fields.
_RESERVED_METRIC_NAMES = ("title", "period")


class ReportSpecError(ValueError):
    """A report spec named a source/metric/claim shape this engine refuses to
    guess about -- a config bug fails the run closed, same discipline as
    rollup.RollupError for the judged path."""


class MetricUnknown(ReportSpecError):
    """A metric's value can't be known from the evidence: a row it aggregates
    is unreadable, misses the field, or holds a value that isn't a finite
    number. evaluate_group scores every claim that uses it not_evaluable."""


def _is_protected(key, protected):
    return key.startswith("__") or key in protected


def _unreadable_row(carried, reason):
    row = dict(carried)
    row[UNREADABLE] = reason
    return row


def get_path(obj, dotted_path):
    """Dict-only dotted-path lookup (e.g. "case.domain") -- never indexes a
    list; a report spec that needs a list's entries uses a `flatten` source
    instead, where the engine's own code decides how parent/child fields
    combine, not a path string. None if any hop is missing or isn't a dict."""
    cur = obj
    for part in dotted_path.split("."):
        if not isinstance(cur, dict) or part not in cur:
            return None
        cur = cur[part]
    return cur


_MISSING = object()


def _get_path_or_missing(obj, dotted_path):
    cur = obj
    for part in dotted_path.split("."):
        if not isinstance(cur, dict) or part not in cur:
            return _MISSING
        cur = cur[part]
    return cur


def _scalars_only(row):
    return {k: v for k, v in row.items() if isinstance(v, _SCALAR_TYPES)}


def apply_field_projections(row, body, fields):
    """Fill in `row`'s `fields` entries in declaration order -- YAML mapping
    order is preserved by PyYAML's safe_load, and that order is load-bearing
    here: each entry is either a bare dotted path into `body` (the plain
    case), or {"join": [names...], "sep": "/"} (default "/"), which reads
    those NAMES BACK OUT OF `row` ITSELF (already-built-in fields like "day",
    or an earlier entry in this same `fields` mapping) and joins them into one
    composite grouping key -- e.g. a "per region per day" grouping, where
    neither "region" nor "day" alone is the group, but
    group_by has only ever needed one field name. A `join` naming a field
    declared later in the same mapping reads it back as the string "None"
    (get()'s own default), not a crash -- a spec ordering bug is visible in
    the output, never silently resolved by guessing the author's intent."""
    for name, projection in fields.items():
        if isinstance(projection, str):
            # A path the body does not carry leaves the field ABSENT, never
            # None: an expression reading it raises MissingField
            # (compiler/safe_expr.py), so missing evidence never passes. A
            # path holding JSON null projects None, which is a value. A row
            # that already carries a field of this name (a tool-result row
            # holds its parent's fields) drops it, so a missing path can
            # never inherit the parent's value.
            value = _get_path_or_missing(body, projection)
            if value is _MISSING:
                row.pop(name, None)
            else:
                row[name] = value
        elif isinstance(projection, dict) and "join" in projection:
            sep = projection.get("sep", "/")
            row[name] = sep.join(str(row.get(part)) for part in projection["join"])
        else:
            raise ReportSpecError(f"unsupported field projection for {name!r}: {projection!r}")
    return row


def _tool_call_count(messages):
    # A record this reader cannot parse counts no calls; task_record_checks answers cannot_tell for it.
    if not isinstance(messages, list):
        return 0
    return sum(len(m["tool_calls"]) for m in messages if isinstance(m, dict) and isinstance(m.get("tool_calls"), list))


def _is_nonempty(message):
    """A message's non-empty flag: the sealed `nonempty` (a record sealed without
    text, as capsule-emit's task-request does by default), else its content."""
    if "nonempty" in message:
        return message["nonempty"] is True
    content = message.get("content")
    if isinstance(content, str):
        return bool(content.strip())
    if isinstance(content, list):  # content parts, read as capsule-emit's task-request reads them
        return any(isinstance(p, dict) and isinstance(p.get("text"), str) and p["text"].strip() for p in content)
    return bool(content)


def task_record_checks(messages):
    """The three record-completeness answers for one task's sealed messages, each
    "yes", "no", "cannot_tell" (the messages are absent or not a list of messages)
    or "not_applicable" (the task made no tool call). They read only roles, order,
    call ids and non-empty flags, so they answer on a record sealed without text.

    - task_message_first: a non-empty user message comes before the first tool call.
    - call_results_in_order: every tool call has exactly one tool return with its
      id, after it; a missing, duplicate or early return, or a call id used twice
      or absent, is "no". (`_tool_results` keys returns by id and so overwrites a
      duplicate and ignores order; this check does neither.)
    - final_reply: after the last tool return and the last tool call, a non-empty
      assistant message that makes no further call.

    It proves the record is complete, not that the task went well."""
    if not isinstance(messages, list) or not all(isinstance(m, dict) for m in messages):
        return dict.fromkeys(("task_message_first", "call_results_in_order", "final_reply"), "cannot_tell")
    for m in messages:  # a tool_calls that is not a list of objects is a record we cannot read
        tc = m.get("tool_calls")
        if tc and not (isinstance(tc, list) and all(isinstance(c, dict) for c in tc)):
            return dict.fromkeys(("task_message_first", "call_results_in_order", "final_reply"), "cannot_tell")
    calls = [(i, c) for i, m in enumerate(messages) for c in (m.get("tool_calls") or [])]
    if not calls:
        return dict.fromkeys(("task_message_first", "call_results_in_order", "final_reply"), "not_applicable")
    first_call = calls[0][0]
    first = any(m.get("role") == "user" and _is_nonempty(m) for m in messages[:first_call])
    returns = [(i, m.get("tool_call_id")) for i, m in enumerate(messages) if m.get("role") == "tool"]
    ids = [c.get("id") for _, c in calls]
    ordered = all(isinstance(cid, str) and cid for cid in ids) and len(set(ids)) == len(ids)
    if ordered:
        for (call_at, call), cid in zip(calls, ids):
            at = [i for i, rid in returns if rid == cid]
            if len(at) != 1 or at[0] <= call_at:
                ordered = False
                break
    after = max([i for i, _ in returns] + [i for i, _ in calls])  # past the last return and the last call
    final = any(m.get("role") == "assistant" and _is_nonempty(m) and not m.get("tool_calls")
                for m in messages[after + 1:]) if returns else False
    yes_no = lambda ok: "yes" if ok else "no"  # noqa: E731
    return {"task_message_first": yes_no(first), "call_results_in_order": yes_no(ordered), "final_reply": yes_no(final)}


def _tool_results(messages, tool_name):
    """(call, parsed_result_or_None) for every call to `tool_name`, in
    conversation order -- a small, generic correlator (tool_calls[] carry the
    call id; the matching tool-role message carries the result under the same
    id), independent of judge/recompute.py's own tau2-specific helper of the
    same shape: that one lives with the tau2 policy checkers it serves, this
    one is this engine's own, reusable for any tool-calling conversation
    format, not just tau2's."""
    results_by_id = {m.get("tool_call_id"): m for m in (messages or []) if m.get("role") == "tool"}
    out = []
    for m in messages or []:
        for call in m.get("tool_calls") or []:
            if call.get("name") != tool_name:
                continue
            res_msg = results_by_id.get(call.get("id"))
            parsed = None
            if res_msg is not None and res_msg.get("content"):
                try:
                    parsed = json.loads(res_msg["content"])
                except (json.JSONDecodeError, TypeError):
                    parsed = None
            out.append((call, parsed))
    return out


def select_case_rows(capsulectl, profile, date_from=None, date_to=None, fields=None):
    """One row per sealed conversation in [date_from, date_to] (inclusive,
    either end optional) -- built-in fields case_id/day/tool_call_count and the
    task_record_checks answers, plus `fields` (name -> dotted path into the payload)."""
    rows = []
    for entry in list_capsules(capsulectl, profile):
        day = parse_rfc3339(entry["appended_at"]).date()
        if date_from is not None and day < date_from:
            continue
        if date_to is not None and day > date_to:
            continue
        body = payload(capsulectl, profile, entry["capsule_id"])
        if not isinstance(body, dict) or not isinstance(body.get("case"), dict):
            continue
        rows.append(case_row(entry["capsule_id"], body, day.isoformat(),
                             provenance_mode_of(capsulectl, profile, entry["capsule_id"]), fields))
    return rows


def case_row(capsule_id, body, day, provenance_mode, fields=None):
    """The `kind: case` row of one conversation record (its payload `body`, with a `case` block), on `day`
    (YYYY-MM-DD): the built-in fields and the `fields` projections. Shared by the book path
    (select_case_rows) and the case-set path (judge/run_case_set.py), which reads each case book's
    conversation itself."""
    messages = (body.get("agent_interaction") or {}).get("messages")
    try:
        case_id = case_id_of(body["case"])
    except ValueError as e:
        raise ReportSpecError(f"case record {capsule_id}: {e}") from e
    row = {
        "case_id": case_id,
        "day": day,
        "tool_call_count": _tool_call_count(messages),
        **task_record_checks(messages),
        "__capsule_id": capsule_id,
        "__provenance_mode": provenance_mode,
        "__messages": messages,
    }
    apply_field_projections(row, body, fields or {})
    return row


def select_record_rows(capsulectl, profile, match=None, fields=None, date_from=None, date_to=None):
    """One row per sealed book record matching `match` (a dict of dotted-path
    -> required value, e.g. {"record_type": "mesh-settlement-exchange/v1"}) --
    the `kind: case` source's sibling for a use case whose sealed records
    aren't tau2's own {"case": ..., "agent_interaction": ...} shape (e.g. a
    mesh-llm settlement exchange record). Built-in fields: day, __capsule_id,
    plus `fields` (name -> dotted path into the payload) -- no tool_call_count
    or __messages here, since those are specific to a conversation's own
    shape, not every record's."""
    match, fields = match or {}, fields or {}
    rows = []
    for entry in list_capsules(capsulectl, profile):
        day = parse_rfc3339(entry["appended_at"]).date()
        if date_from is not None and day < date_from:
            continue
        if date_to is not None and day > date_to:
            continue
        body = payload(capsulectl, profile, entry["capsule_id"])
        if not isinstance(body, dict):
            continue
        if any(get_path(body, path) != value for path, value in match.items()):
            continue
        row = {"day": day.isoformat(), "__capsule_id": entry["capsule_id"]}
        apply_field_projections(row, body, fields)
        rows.append(row)
    return rows


def extract_tool_result_rows(parent_rows, tool_name, fields=None, protected=_ALWAYS_PROTECTED):
    """One row per matching tool call in each parent (case) row: the parsed
    result's own fields, plus the parent's carried SCALARS ONLY (case_id,
    day, __capsule_id) -- `_scalars_only` drops the parent's own
    `__messages` (and any other list/dict field) before it ever reaches this
    row, so a safe_expr claim never sees it. A further `flatten` source
    reads its own raw list fields straight out of `result`/`row`, not from
    a carried `__messages`.

    A call whose result is missing, not JSON or not an object is not
    skipped: it becomes an UNREADABLE row (the call happened; what it
    returned can't be read), so every claim over this source is
    not_evaluable rather than vacuously met. So does a result that tries to
    set a protected field (`protected`, plus every "__" field)."""
    fields = fields or {}
    out = []
    for i, prow in enumerate(parent_rows):
        carried = _scalars_only(prow)
        for j, (call, result) in enumerate(_tool_results(prow.get("__messages"), tool_name)):
            row_id = f"{prow['case_id']}::{tool_name}::{j}"
            if not isinstance(result, dict):
                out.append(dict(_unreadable_row(carried, f"{tool_name} result {j} is missing, not JSON "
                                                         f"or not an object"), __row_id=row_id))
                continue
            clash = sorted(k for k in result if _is_protected(k, protected))
            if clash:
                out.append(dict(_unreadable_row(carried, f"{tool_name} result {j} sets protected "
                                                         f"field(s) {clash!r}"), __row_id=row_id))
                continue
            # A projection may never name a protected field (load_spec
            # refuses it). A direct caller that passes one anyway and whose
            # path is missing gets an UNREADABLE row, never a row that lost
            # its group or provenance and so drops out of every group.
            lost = sorted(name for name, projection in fields.items()
                          if isinstance(projection, str) and _is_protected(name, protected)
                          and _get_path_or_missing(result, projection) is _MISSING)
            if lost:
                out.append(dict(_unreadable_row(carried, f"{tool_name} result {j} has no value for protected "
                                                         f"projection(s) {lost!r}"), __row_id=row_id))
                continue
            row = dict(result)
            row.update(carried)
            row["__row_id"] = row_id
            apply_field_projections(row, result, fields)
            out.append(row)
    return out


_NUMERIC_TYPES = (int, float)


def _offset_matches(amounts):
    """One bool per entry of `amounts`: whether it pairs one-to-one with some
    OTHER entry carrying its negation, each entry consumed by at most one
    pairing. A greedy bipartite match, not a mere existence check: an
    existence check (claude-security finding, this job, CWE-697 -- a real,
    panel-confirmed bug in an earlier version of this function) let TWO
    refunds of the same magnitude both "match" a single charge, since each
    independently found the same unconsumed charge entry. Non-numeric or
    bool entries (JSON permits either where a ledger amount is expected) are
    never matched, never compared with `-`, and never crash the match --
    they simply read as unreconciled, consistent with "absent is never
    pass": a malformed ledger entry is not reconciled evidence."""
    numeric = [isinstance(a, _NUMERIC_TYPES) and not isinstance(a, bool) for a in amounts]
    matched = [False] * len(amounts)
    for i in range(len(amounts)):
        if matched[i] or not numeric[i]:
            continue
        for j in range(len(amounts)):
            if j == i or matched[j] or not numeric[j]:
                continue
            if amounts[j] == -amounts[i]:
                matched[i] = matched[j] = True
                break
    return matched


def extract_flatten_rows(parent_rows, path, match_offsets_field=None, where=None, protected=_ALWAYS_PROTECTED):
    """One row per entry of the list at `path` on each parent row, carrying
    the parent's scalar fields plus the entry's own. `match_offsets_field`,
    when given, computes __has_offset_match via _offset_matches() -- a
    generic ledger-reconciliation primitive, not specific to any one
    domain's field names. `where` (a safe_expr string, evaluated per
    candidate row, AFTER __has_offset_match is set so it can read it) keeps
    only matching entries.

    Fail-closed: a parent that is unreadable, a `path` that is missing or not
    a list, an entry that is not an object or sets a protected field
    (`protected`, plus every "__" field), and an entry whose `where` reads a
    field it does not carry each yield an UNREADABLE row instead of being
    skipped. An empty list yields no rows: that is a ledger with no entries,
    not an unreadable one."""
    out = []
    for prow in parent_rows:
        carried = _scalars_only(prow)
        if UNREADABLE in prow:  # the parent couldn't be read: neither can its list
            out.append(dict(carried))
            continue
        items = prow.get(path)
        if not isinstance(items, list):
            out.append(_unreadable_row(carried, f"{path!r} is missing or not a list"))
            continue
        amounts = [it.get(match_offsets_field) if isinstance(it, dict) else None for it in items] \
            if match_offsets_field else None
        offset_matches = _offset_matches(amounts) if match_offsets_field is not None else None
        for i, item in enumerate(items):
            if not isinstance(item, dict):
                out.append(_unreadable_row(carried, f"{path}[{i}] is not an object"))
                continue
            # A child entry never overwrites the parent's provenance or
            # grouping fields: that could move a failing row to another group
            # or make a claim cite an unrelated record.
            clash = sorted(k for k in item if _is_protected(k, protected))
            if clash:
                out.append(_unreadable_row(carried, f"{path}[{i}] sets protected field(s) {clash!r}"))
                continue
            row = dict(carried)
            row.update(_scalars_only(item))
            if match_offsets_field is not None:
                row["__has_offset_match"] = offset_matches[i]
            try:
                keep = where is None or eval_expr(where, row)
            except (MissingField, RecordValueError) as e:
                # The filter can't be decided for this entry, so it can't be
                # filtered out either: kept, unreadable.
                out.append(_unreadable_row(carried, f"{path}[{i}]: {_problem_text('where', where, e)}"))
                continue
            except ExprError as e:
                raise ReportSpecError(f"flatten source {path!r}: where {where!r}: {e}") from e
            if keep:
                out.append(row)
    return out


def build_rows(spec, capsulectl, profile, date_from=None, date_to=None, cases=None):
    """name -> list of rows, for every source the spec declares, in order
    (a source may name an earlier source as its own `from`). `cases`, when given, is the
    conversations of a case set as (capsule id, payload, day, provenance mode) and replaces reading the book:
    a `kind: case` source is built from them, and a `kind: record` source is refused (a case
    book holds a conversation, not the other records such a source selects)."""
    rows_by_name, kind_by_name = {}, {}
    protected = tuple(_ALWAYS_PROTECTED) + (spec.get("group_by", "day"),)
    for source in spec["sources"]:
        kind = source["kind"]
        if kind == "case" and cases is not None:
            rows_by_name[source["name"]] = [case_row(cid, body, day, mode, source.get("fields"))
                                            for cid, body, day, mode in cases]
        elif kind == "case":
            rows_by_name[source["name"]] = select_case_rows(
                capsulectl, profile, date_from, date_to, source.get("fields"))
        elif kind == "record" and cases is not None:
            raise ReportSpecError(f"source {source['name']!r}: a `kind: record` source reads a book's own records, "
                                  "and a case set holds conversations only")
        elif kind == "record":
            rows_by_name[source["name"]] = select_record_rows(
                capsulectl, profile, source.get("match"), source.get("fields"), date_from, date_to)
        elif kind == "tool_result":
            parent = rows_by_name.get(source["from"])
            if parent is None:
                raise ReportSpecError(f"source {source['name']!r}: unknown `from` source {source['from']!r}")
            if kind_by_name.get(source["from"]) != "case":
                # tool_result reads __messages, a field only a `kind: case` row carries
                # (select_case_rows' own built-in) -- any other parent kind silently
                # yields zero rows forever (desk-review finding, this job), never an
                # error, which looks exactly like "no matching tool calls" instead of
                # "this spec is wrong."
                raise ReportSpecError(
                    f"source {source['name']!r}: `from: {source['from']!r}` must be a `kind: case` "
                    f"source (it is {kind_by_name.get(source['from'])!r})")
            rows_by_name[source["name"]] = extract_tool_result_rows(parent, source["tool_name"], source.get("fields"),
                                                                    protected)
        elif kind == "flatten":
            parent = rows_by_name.get(source["from"])
            if parent is None:
                raise ReportSpecError(f"source {source['name']!r}: unknown `from` source {source['from']!r}")
            rows_by_name[source["name"]] = extract_flatten_rows(
                parent, source["path"], source.get("match_offsets_field"), source.get("where"), protected)
        else:
            raise ReportSpecError(f"source {source['name']!r}: unknown kind {kind!r}")
        kind_by_name[source["name"]] = kind
    return rows_by_name


def metric_rows(metric, rows):
    """The rows a metric actually aggregates over -- its own `where` applied,
    nothing else. The single place both compute_metric() and a threshold
    claim's own evidence (evaluate_group()) go through, so a claim citing
    "the records it was computed from" (this module's own docstring promise)
    can never cite a row the metric's where clause filtered out.

    Raises MetricUnknown when a row is unreadable or its `where` reads a field
    the row does not carry: whether that row counts can't be decided."""
    unreadable = [r[UNREADABLE] for r in rows if UNREADABLE in r]
    if unreadable:
        raise MetricUnknown(f"metric {metric['name']!r}: {len(unreadable)} unreadable row(s), "
                            f"e.g. {unreadable[0]}")
    kept = []
    for r in rows:
        try:
            if metric.get("where") is None or eval_expr(metric["where"], r):
                kept.append(r)
        except (MissingField, RecordValueError) as e:
            raise MetricUnknown(f"metric {metric['name']!r}: {_problem_text('where', metric['where'], e)}") from e
    return kept


def _row_value(row, field):
    """A row's `field`: the flat key when the row carries it, else a dotted
    path into the row's own nested values. _MISSING when neither."""
    if field in row:
        return row[field]
    return _get_path_or_missing(row, field) if "." in field else _MISSING


def _in_range_number(v):
    """A non-boolean int or float a threshold can compare and JSON can carry
    as a finite number: a float must be finite, and an int (exact in Python,
    so math.isfinite(10**400) would raise OverflowError) must lie within the
    float range."""
    if isinstance(v, bool):
        return False
    if isinstance(v, int):
        return abs(v) <= sys.float_info.max
    return isinstance(v, float) and math.isfinite(v)


def _short(v):
    """repr(v), cut short: a 400-digit int never fills a rationale."""
    text = repr(v)
    return text if len(text) <= 40 else text[:37] + "..."


def _problem_text(what, expr, e):
    """Why an expression could not be decided over a record: the field and a
    shortened value for a record problem (safe_expr.RecordValueError), the
    missing-field message otherwise. `what` names the spec key (assert, where)."""
    if isinstance(e, RecordValueError):
        if e.derived and e.divisor:
            return f"{what} {expr!r}: field {e.field!r} makes a divisor 0, which cannot be calculated"
        if e.derived:
            return (f"{what} {expr!r}: field {e.field!r} is used in a calculation that gives {_short(e.value)}, "
                    "which the expression cannot use")
        return f"{what} {expr!r}: field {e.field!r} holds {_short(e.value)}, which the expression cannot use"
    return f"{what} {expr!r}: {e}"


def _value_cause(e):
    """The x-not-evaluable kind and field of an error that is a value the expression cannot use, else None.
    Only the kind and the field: never the value or any other record text. `field` is a name out of the
    spec's own expression (safe_expr). A missing field is no cause here, and neither is a derived value
    other than a zero divisor (the field itself does not hold it)."""
    if not isinstance(e, RecordValueError) or (e.derived and not e.divisor):
        return None
    return {"kind": "zero_divisor" if e.divisor else "unusable_value", "field": e.field}


def _row_cause(e, row):
    """_value_cause(e) naming the record (capsule id) the value was read from, or None."""
    cause = _value_cause(e)
    if cause is not None and "__capsule_id" in row:
        cause["record"] = row["__capsule_id"]
    return cause


def _metric_causes(metric, rows):
    """Every value cause among all of `metric`'s rows, not only the first one compute_metric() stops
    at, so the one reported never depends on row order. It changes no verdict: an unreadable row or a
    missing field is no value cause, and a row compute_metric() never reached cannot fail the report.
    A value read through _row_value's nested path, not the row's own field, is marked `nested`: the
    field's projection is not where it came from."""
    if any(UNREADABLE in r for r in rows):
        return []
    causes = []
    for r in rows:
        try:
            if metric.get("where") is not None and not eval_expr(metric["where"], r):
                continue
        except (MissingField, RecordValueError) as e:
            causes.append(_row_cause(e, r))
            continue
        except ExprError:
            continue
        field = metric.get("field")
        if metric["op"] not in ("sum", "count_distinct") or not field:
            continue
        v = _row_value(r, field)
        if v is _MISSING:
            continue
        unusable = (not _in_range_number(v) if metric["op"] == "sum"
                    else not isinstance(v, (str, int, float)) or isinstance(v, bool))
        if unusable:
            cause = _row_cause(RecordValueError("unusable metric operand", field, v), r)
            if field not in r:
                cause["nested"] = True
            causes.append(cause)
    return [c for c in causes if c is not None]


def _payload_path(spec, source_name, field):
    """The record payload path `field` of a source was projected from, only when that is explicit: the
    `fields:` entry of a source whose rows are records' own payloads. None otherwise (a built-in,
    joined, tool-result or flattened field)."""
    for source in spec.get("sources") or []:
        if source["name"] == source_name and source.get("kind") in ("case", "record"):
            path = (source.get("fields") or {}).get(field)
            return path if isinstance(path, str) else None
    return None


def _one_cause(spec, found, cited):
    """The one x-not-evaluable member of a claim out of `found` [(source name or None, cause)]: the
    smallest by (record, field, kind), so row order never changes it. `record` stays only when the
    claim cites that record, and `path` only beside a `record`."""
    members = []
    for source, cause in found:
        member = dict(cause)
        nested = member.pop("nested", False)
        if member.get("record") not in cited:
            member.pop("record", None)
        elif member["kind"] == "unusable_value" and not nested:
            path = _payload_path(spec, source, member["field"])
            if path is not None:
                member["path"] = path
        members.append(member)
    return min(members, key=lambda m: ("record" not in m, m.get("record", ""), m["field"], m["kind"],
                                       m.get("path", "")))


UNREAD = object()  # one row's result when an expression could not be decided over it


def _eval_rows(what, expr, rows, problems, stop_at_problem, causes=None):
    """[(row, value or UNREAD)] for `expr` (the spec key `what`) over `rows`. A record problem (a missing field,
    or a value the expression cannot use) leaves that row UNREAD and its reason is appended to `problems`;
    a spec mistake raises.
    `stop_at_problem` (a legacy spec version, whose verdicts are byte-pinned) ends at the first problem."""
    out = []
    for r in rows:
        try:
            out.append((r, eval_expr(expr, r)))
        except (MissingField, RecordValueError) as e:
            problems.append(_problem_text(what, expr, e))
            cause = _row_cause(e, r)
            if causes is not None and cause is not None:
                causes.append(cause)
            out.append((r, UNREAD))
            if stop_at_problem:
                break
    return out


def compute_metric(metric, rows):
    """count, count_distinct (rows with distinct values of `field`) or sum.
    sum requires a finite, non-boolean number on every row it aggregates: a
    missing field, null, "", a list or a bool is never counted as zero or
    one. Neither is a value outside the float range (an int past it, inf,
    nan), nor a total that leaves it (two 1e308 rows sum to inf). Any of
    those raises MetricUnknown, so the claim reads not_evaluable."""
    rows = metric_rows(metric, rows)
    op = metric["op"]
    if op == "count":
        return len(rows)
    if op in ("sum", "count_distinct"):
        field = metric.get("field")
        if not field:
            raise ReportSpecError(f"metric {metric['name']!r}: op {op!r} needs a `field`")
        values = []
        for r in rows:
            v = _row_value(r, field)
            if v is _MISSING:
                raise MetricUnknown(f"metric {metric['name']!r}: a row has no {field!r}")
            values.append(v)
        if op == "count_distinct":
            if any(not isinstance(v, (str, int, float)) or isinstance(v, bool) for v in values):
                raise MetricUnknown(f"metric {metric['name']!r}: {field!r} is not a scalar id on some row")
            return len(set(values))
        for v in values:
            if not _in_range_number(v):
                raise MetricUnknown(f"metric {metric['name']!r}: field {field!r} is not a finite number "
                                    f"in range on some row ({_short(v)})")
        try:
            total = sum(values)
        except OverflowError:  # an int past float range added to a float
            raise MetricUnknown(f"metric {metric['name']!r}: the sum of {field!r} is out of range") from None
        if not _in_range_number(total):  # two finite floats can still sum to inf
            raise MetricUnknown(f"metric {metric['name']!r}: the sum of {field!r} is out of range")
        return abs(total) if metric.get("abs") else total
    raise ReportSpecError(f"metric {metric['name']!r}: unknown op {op!r}")


def _expr_names(expr):
    """The metric names a threshold claim's `value` expression reads."""
    try:
        return check_expr(expr)
    except ExprError as e:
        raise ReportSpecError(f"not a valid expression: {expr!r}: {e}") from e


def _cited(rows):
    return {r["__capsule_id"] for r in rows if "__capsule_id" in r}


_OPS = {"<=": lambda a, b: a <= b, ">=": lambda a, b: a >= b, "<": lambda a, b: a < b,
        ">": lambda a, b: a > b, "==": lambda a, b: a == b, "!=": lambda a, b: a != b}


def out_of_scope_allowed(spec, claim):
    """The spec's switches.out_of_scope_verdict (ruling 10), unless the claim
    itself is never_out_of_scope: whether the claim may answer out_of_scope."""
    return bool((spec.get("switches") or {}).get("out_of_scope_verdict")) and not claim.get("never_out_of_scope")


def grants_out_of_scope(spec, claim):
    """Whether the claim's contract requirement carries `out_of_scope_allowed`
    (compiler/evidence_contract.py from_report_spec) and so its Result claims do: every
    claim that may answer out_of_scope, but under a spec version published before
    report-spec rows were granted (result_v0.legacy_ungranted: agent-activity-starter@1,
    tau2-airline-no-judge@1, #798), whose out_of_scope stays an exclusion."""
    return out_of_scope_allowed(spec, claim) and not legacy_ungranted(contract_ref(spec))


def _examined(spec, group_rows, name):
    """The records read to find that source `name` has no row in this group: its own
    rows when it has any (a forall's `where` or a metric's rejected them all), else
    the rows of the nearest source in its `from` chain that has any (a tool_result or
    flatten source built from them, which found nothing). Empty when the whole chain
    is: nothing examined can be cited."""
    sources = {s["name"]: s for s in spec["sources"]}
    seen = set()
    while name is not None and name not in seen:
        seen.add(name)
        cited = _cited(group_rows.get(name, []))
        if cited:
            return cited
        name = (sources.get(name) or {}).get("from")
    return set()


def evaluate_group(spec, group_key, rows_by_name, group_field, reasons=None, out_of_scope=None, states=None,
                   causes=None):
    """One group's (criterion_verdicts, report_digests, metric_values) --
    every claim in the spec, evaluated over only this group's own rows.

    Fail-closed: a claim is not_evaluable, never met, when
    - a row it reads is unreadable (UNREADABLE), or its expression reads a
      field the row does not carry (safe_expr.MissingField);
    - a metric it uses is unknown (MetricUnknown: unreadable rows, a missing
      field, a sum over a value that isn't a finite number);
    - its sources were all readable but it has zero rows to check (a forall
      over zero rows, a threshold whose metrics aggregate nothing) AND the
      spec's out_of_scope switch is off or the claim is never_out_of_scope.
    With the switch on (switches.out_of_scope_verdict, ruling 10) such a claim
    is out_of_scope: it did not apply. It is never met on zero rows. It cites
    the records examined to establish it did not apply (_examined: the claim's
    own source rows a `where` rejected, else those of the nearest source in its
    `from` chain with rows; a threshold, its metrics' sources), in `out_of_scope`
    (and the summary.json) and as its digests; with nothing examined to cite it
    is not_evaluable. Its contract grants out_of_scope (grants_out_of_scope), so
    it is a Result claim in its own bucket; under a legacy spec version
    (agent-activity-starter@1, tau2-airline-no-judge@1) it cites the group's
    base-source records and the Result keeps it out of claims[], counted in
    coverage.excluded_not_applicable (judge/result_v0.py).
    A threshold claim cites the records of EVERY metric it uses, its `value`
    side included, so the disclosure can recompute both sides. A not_evaluable
    claim that would cite nothing cites the group's base-source records, the
    records scanned to find it could not be evaluated: every Result claim cites
    at least one record (agent-action-capsule#353). `reasons`, when
    given, is filled with {claim id: why it is not_evaluable}; `out_of_scope`
    with {claim id: {"reason", "scanned"}}; `states`, when given, with {claim id:
    the evidence state of a not_evaluable claim} (Evidence Result v0 section 1: GAP when
    no record was found to check, INSUFFICIENT when records were found but cannot be
    read or decided on, UNKNOWN when whether any record backs the claim was not
    established); metric_values holds None for an unknown metric. `causes`, when given,
    is filled with {claim id: the claim's x-not-evaluable member} for a claim a value
    left not_evaluable (_value_cause); a legacy spec version gets none."""
    reasons = {} if reasons is None else reasons
    states = {} if states is None else states
    out_of_scope = {} if out_of_scope is None else out_of_scope
    causes = {} if causes is None else causes
    found = {}  # claim id -> [(source name or None, value cause)]
    group_rows = {name: [r for r in rows if r.get(group_field) == group_key] for name, rows in rows_by_name.items()}

    legacy = legacy_ungranted(f"{spec.get('id')}@{spec.get('version')}")
    metric_values, metric_cited, metric_unknown, metric_causes = {}, {}, {}, {}
    for m in spec.get("metrics", []):
        if m["source"] not in group_rows:
            raise ReportSpecError(f"metric {m['name']!r}: unknown source {m['source']!r}")
        if m.get("where") is not None:
            try:
                check_expr(m["where"])
            except ExprError as e:
                raise ReportSpecError(f"metric {m['name']!r}: where {m['where']!r}: {e}") from e
        try:
            metric_values[m["name"]] = compute_metric(m, group_rows[m["source"]])
            metric_cited[m["name"]] = _cited(metric_rows(m, group_rows[m["source"]]))
        except MetricUnknown as e:
            metric_values[m["name"]] = None
            metric_unknown[m["name"]] = str(e)
            metric_cited[m["name"]] = _cited(group_rows[m["source"]])
            if not legacy:
                metric_causes[m["name"]] = [(m["source"], c) for c in _metric_causes(m, group_rows[m["source"]])]
        except ExprError as e:
            raise ReportSpecError(f"metric {m['name']!r}: where {m.get('where')!r}: {e}") from e

    base_rows = group_rows.get(spec["sources"][0]["name"], [])
    verdicts, digests = {}, {}

    def zero_rows(claim, why, examined):
        # Readable sources, nothing to check: did not apply when the switch
        # allows it, citing the records examined to find that (`examined`, source
        # names; _examined); not_evaluable when nothing examined can be cited, or
        # when the switch does not allow it. A legacy spec version (#798) keeps
        # citing the group's base-source records, its out_of_scope an exclusion.
        cid = claim["id"]
        if legacy:
            scanned = sorted(_cited(base_rows))
        else:
            scanned = sorted(set().union(*(_examined(spec, group_rows, n) for n in examined)))
        if out_of_scope_allowed(spec, claim) and scanned:
            verdicts[cid] = "out_of_scope"
            digests[cid] = scanned
            out_of_scope[cid] = {"reason": f"did not apply: {why}", "scanned": scanned}
        else:
            verdicts[cid] = "not_evaluable"
            reasons[cid] = why
            states[cid] = "GAP"

    for claim in spec["claims"]:
        cid = claim["id"]
        kind = claim["kind"]
        if kind == "threshold":
            metric_name = claim["metric"]
            if metric_name not in metric_values:
                raise ReportSpecError(f"claim {cid!r}: unknown metric {metric_name!r}")
            op = claim["op"]
            if op not in _OPS:
                raise ReportSpecError(f"claim {cid!r}: unknown op {op!r}")
            value = claim["value"]
            used = [metric_name]
            if not isinstance(value, (int, float)) or isinstance(value, bool):
                if not isinstance(value, str):
                    raise ReportSpecError(f"claim {cid!r}: value must be a number or an expression, got {value!r}")
                for name in _expr_names(value):
                    if name not in metric_values:
                        raise ReportSpecError(f"claim {cid!r}: value {value!r} names unknown metric {name!r}")
                    used.append(name)
            cited = set().union(*(metric_cited[n] for n in used))
            digests[cid] = sorted(cited)
            unknown = [n for n in used if n in metric_unknown]
            if unknown:
                verdicts[cid] = "not_evaluable"
                reasons[cid] = metric_unknown[unknown[0]]
                states[cid] = "INSUFFICIENT"
                found[cid] = [c for n in unknown for c in metric_causes.get(n, [])]
                continue
            left = metric_values[metric_name]
            if not cited:
                # no record behind it: a zero-rows claim, even when the value would divide by zero
                metric_sources = [spec_metric(spec, n)["source"] for n in used]
                zero_rows(claim, "no record behind any metric this claim uses", metric_sources)
                if verdicts[cid] == "not_evaluable" and any(
                        metric_rows(spec_metric(spec, n), group_rows[spec_metric(spec, n)["source"]]) for n in used):
                    states[cid] = "UNKNOWN"  # rows exist but cite no record: whether any backs the claim is not established
                continue
            try:
                right = value if isinstance(value, (int, float)) else eval_expr(value, metric_values)
            except RecordValueError as e:
                verdicts[cid] = "not_evaluable"
                reasons[cid] = _problem_text("value", value, e)
                states[cid] = "INSUFFICIENT"
                cause = _value_cause(e)  # over metrics, so it names a metric and no record
                found[cid] = [] if cause is None else [(None, cause)]
                continue
            except ExprError as e:
                raise ReportSpecError(f"claim {cid!r}: value {value!r}: {e}") from e
            verdicts[cid] = "met" if _OPS[op](left, right) else "not_met"
        elif kind == "forall":
            if claim["source"] not in group_rows:
                raise ReportSpecError(f"claim {cid!r}: unknown source {claim['source']!r}")
            for what in ("not_evaluable_when", "where", "assert"):
                if claim.get(what) is not None:  # a spec mistake is found whichever rows are read, or none, unreadable ones included
                    try:
                        check_expr(claim[what])
                    except ExprError as e:
                        raise ReportSpecError(f"claim {cid!r}: {'filter' if what != 'assert' else what} "
                                              f"{claim[what]!r}: {e}") from e
            source_rows = group_rows[claim["source"]]
            digests[cid] = sorted(_cited(source_rows))
            unreadable = [r[UNREADABLE] for r in source_rows if UNREADABLE in r]
            if unreadable:
                verdicts[cid] = "not_evaluable"
                reasons[cid] = f"{len(unreadable)} unreadable row(s), e.g. {unreadable[0]}"
                states[cid] = "INSUFFICIENT"
                continue
            all_rows = source_rows

            def rows_of(what, expr, rows, found):
                try:
                    return _eval_rows(what, expr, rows, found, legacy, row_causes)
                except ExprError as e:  # a spec mistake: syntax, an operator the language refuses
                    raise ReportSpecError(f"claim {cid!r}: {'filter' if what != 'assert' else what} {expr!r}: {e}") from e

            row_causes = []

            def undecided(reason):
                verdicts[cid] = "not_evaluable"
                reasons[cid] = reason
                states[cid] = "INSUFFICIENT"
                if problems and not legacy:  # the records that could not be read are evidence of why it is undecided
                    digests[cid] = sorted(_cited(all_rows))

            # A record problem (a missing field, a value an expression cannot use) leaves that row unreadable, never
            # a verdict by itself: a row that fails the assert makes the claim not_met whatever the other rows hold,
            # else an unreadable row makes it not_evaluable, so row order never changes the verdict. A legacy spec
            # version's verdicts are byte-pinned, so it stops at the first problem as it always did.
            problems = []
            # `not_evaluable_when`: a row it matches cannot be told either way (a record
            # the reader could not parse), so the claim is not_evaluable, never "no".
            unknown = claim.get("not_evaluable_when")
            if unknown is not None:
                results = rows_of("not_evaluable_when", unknown, source_rows, problems)
                if any(v is not UNREAD and v for _, v in results):
                    undecided(f"a row matches not_evaluable_when {unknown!r}")
                    continue
                if legacy and problems:
                    undecided(f"claim filter: {problems[0]}")
                    continue
                # a row it could not be applied to is not judged by the assert: it can neither fail nor pass it
                source_rows = [r for r, v in results if v is not UNREAD]
            # `where`: rows it rejects do not apply to this claim (a task that made no call).
            if claim.get("where") is not None:
                where_problems = []
                results = rows_of("where", claim["where"], source_rows, where_problems)
                if legacy and where_problems:
                    undecided(f"claim filter: {where_problems[0]}")
                    continue
                problems += where_problems
                source_rows = [r for r, v in results if v is not UNREAD and v]
                digests[cid] = sorted(_cited(source_rows))
            if not source_rows:
                if problems:
                    undecided(problems[0])
                    found[cid] = [(claim["source"], c) for c in row_causes]
                    continue
                why = (f"no {claim['source']!r} row matches where {claim['where']!r}: nothing to check"
                       if claim.get("where") is not None and group_rows[claim["source"]]
                       else f"no {claim['source']!r} rows in this group: nothing to check")
                zero_rows(claim, why, [claim["source"]])
                continue
            if not digests[cid]:
                verdicts[cid] = "not_evaluable"
                reasons[cid] = f"{claim['source']!r} rows cite no record"
                states[cid] = "UNKNOWN"
                continue
            results = rows_of("assert", claim["assert"], source_rows, problems)
            if any(v is not UNREAD and not v for _, v in results):
                verdicts[cid] = "not_met"
            elif problems:
                undecided(problems[0])
                found[cid] = [(claim["source"], c) for c in row_causes]
            else:
                verdicts[cid] = "met"
        else:
            raise ReportSpecError(f"claim {cid!r}: unknown kind {kind!r}")
    scanned = sorted(_cited(base_rows))
    for cid, verdict in verdicts.items():
        if verdict == "not_evaluable" and not digests.get(cid):
            digests[cid] = scanned
    if legacy:
        # a legacy spec version's Results are byte-pinned: every undecided claim there has always sealed GAP
        for cid in states:
            states[cid] = "GAP"
    else:
        for cid, claim_causes in found.items():
            if claim_causes:
                causes[cid] = _one_cause(spec, claim_causes, set(digests[cid]))
    return verdicts, digests, metric_values


def spec_metric(spec, metric_name):
    for m in spec.get("metrics", []):
        if m["name"] == metric_name:
            return m
    raise ReportSpecError(f"unknown metric: {metric_name!r}")


def contract_ref(spec):
    return f"{spec['id']}@{spec['version']}"


class _Unknown(str):
    """The title's word for a metric that could not be computed."""


class _TitleFormatter(string.Formatter):
    """str.format for a title: a bare numeric field (no format spec) gets comma
    thousands separators (1919 -> "1,919", 1919.0 -> "1,919", 12345.5 -> "12,345.5"); a field
    with its own spec keeps it. The comma form is fixed, with no locale
    lookup, so a sealed title never varies by machine. bool and "unknown"
    are left alone."""

    def format_field(self, value, format_spec):
        if isinstance(value, _Unknown):  # a spec such as {n:.2f} cannot format "unknown"
            return str(value)
        if not format_spec and isinstance(value, (int, float)) and not isinstance(value, bool):
            if isinstance(value, float) and value.is_integer():
                value = int(value)
            return f"{value:,}"
        return super().format_field(value, format_spec)


def render_title(spec, group_key, metric_values):
    template = (spec.get("presentation") or {}).get("title_template")
    if not template:
        return report_title(spec, group_key)
    try:
        shown = {k: (_Unknown("unknown") if v is None else v) for k, v in metric_values.items()}
        return _TitleFormatter().format(template, title=spec.get("title", spec["id"]), period=group_key, **shown)
    except (KeyError, IndexError) as e:
        raise ReportSpecError(f"presentation.title_template {template!r} names a field this spec "
                               f"doesn't compute: {e}") from e


def safe_filename(value):
    """A group key as a file-name part: unchanged when it is already
    [A-Za-z0-9._-]+ (a day, "2026-10-01"); otherwise the escaped form plus a
    digest of the original key, so two keys that escape alike ("peer/a",
    "peer_a") never share a file."""
    value = str(value)
    escaped = re.sub(r"[^A-Za-z0-9._-]", "_", value)
    if escaped == value:
        return value
    return f"{escaped}-{hashlib.sha256(value.encode()).hexdigest()[:12]}"


def _conversation_coverage(spec, rows, group_field, group_key, doc, cref):
    """The group's coverage_report: every claim rests on the group's conversation rows, each counted by
    the provenance mode its own case record states. None, never a guess, when a row states none or when
    a source reads records other than conversations (`kind: record`): a claim over those would be
    counted as resting on the conversations' provenance."""
    if any(source["kind"] not in ("case", "tool_result", "flatten") for source in spec["sources"]):
        return None
    mine = [r for r in rows if r.get(group_field) == group_key]
    if not mine or not doc["claims"] or any(r.get("__provenance_mode") not in PROVENANCE_MODES for r in mine):
        return None
    records = [(r["__provenance_mode"], r["__capsule_id"]) for r in mine]
    return coverage_report_from_records(cref, {c["requirement_ref"]: ([c["id"]], records) for c in doc["claims"]})


def build_documents(spec, rows_by_name, generated_at):
    """Pure: rows_by_name (already built, no I/O) -> {group_key: Result v0
    document}, plus the per-group metric values -- groups them by
    spec['group_by'] (default "day"), evaluates every claim per group
    (evaluate_group), and calls the SAME judge/result_v0.build_result_v0_for_day
    function judge/rollup_day.py calls for the judged path, one group at a
    time. Separated from build_report_from_records's file-writing/capsulectl-I/O
    so this half -- the actual contract-building logic -- has a direct unit
    test, the same split judge/tests/test_rollup_day.py's own docstring describes for
    group_reports()/rollup_case() versus collect_reports()."""
    group_field = spec.get("group_by", "day")
    all_claims = tuple(c["id"] for c in spec["claims"])
    tiers = {c: "recomputed" for c in all_claims}
    cref = contract_ref(spec)
    # What each rule says, on its claim, for the report page to show (actionstate#3755): the same text the spec's
    # evidence contract has as the requirement's `statement`. A claim with no description carries none.
    # The two spec versions result_v0.legacy_ungranted names keep their old Results byte for byte (#798).
    statements = {} if legacy_ungranted(cref) else {
        c["id"]: " ".join(c["description"].split()) for c in spec["claims"]
        if isinstance(c.get("description"), str) and c["description"].strip()}

    # The FIRST listed source decides which groups exist at all (desk-review
    # finding: undocumented) -- a claim/metric over a later source only ever
    # narrows an already-existing group's rows, it can never add a new group.
    # tau2-airline-no-judge.yaml and mesh-llm-settlement-draft.yaml both list
    # their base conversation/exchange source first for exactly this reason.
    base_source = spec["sources"][0]["name"]
    group_keys = sorted({r.get(group_field) for r in rows_by_name.get(base_source, []) if r.get(group_field) is not None})

    docs, group_results = {}, []
    for group_key in group_keys:
        reasons, oos, states, causes = {}, {}, {}, {}
        verdicts, digests, metric_values = evaluate_group(spec, group_key, rows_by_name, group_field, reasons, oos,
                                                          states, causes)
        try:
            doc = build_result_v0_for_day(
                f"{group_field}:{group_key}", [(str(group_key), verdicts, digests, tiers)],
                generated_at, all_claims, cref,
                allow_out_of_scope=bool((spec.get("switches") or {}).get("out_of_scope_verdict")),
                never_out_of_scope=frozenset(c["id"] for c in spec["claims"] if c.get("never_out_of_scope")),
                out_of_scope_allowed=frozenset(c["id"] for c in spec["claims"] if grants_out_of_scope(spec, c)),
                # Result v0 section 1: why each undecided claim has no verdict (evaluate_group's `states`)
                claim_extras={str(group_key): {
                    cid: {**({"x-rule-statement": statements[cid]} if cid in statements else {}),
                          **({"evidence_state": states[cid],
                              **({"x-not-evaluable": causes[cid]} if cid in causes else {})}
                             if v == "not_evaluable" else {})}
                    for cid, v in verdicts.items()}})
        except RollupError as e:
            raise ReportSpecError(f"group {group_key!r}: {e}") from e
        doc["view"]["title"] = render_title(spec, group_key, metric_values)
        report = _conversation_coverage(spec, rows_by_name.get(base_source, []), group_field, group_key, doc, cref)
        if report:
            doc["coverage_report"] = report
        docs[group_key] = doc
        entry = {group_field: str(group_key), "claims": len(doc["claims"]), "metrics": metric_values}
        if reasons:
            entry["not_evaluable"] = reasons
        if oos:
            entry["out_of_scope"] = oos
        group_results.append(entry)
    return docs, group_results


def build_report_from_records(spec, capsulectl, profile, generated_at, out_dir, date_from=None, date_to=None):
    """The engine's own entry point (also judge/report.sh's no-judge path):
    reads the book (build_rows), computes every group's Result v0 document
    (build_documents), and writes one result-v0-<group>.json plus a
    summary.json -- same file-naming convention judge/rollup_day.py uses, so
    judge/report.sh's tail doesn't need to know which path produced its
    input."""
    rows_by_name = build_rows(spec, capsulectl, profile, date_from, date_to)
    docs, group_results = build_documents(spec, rows_by_name, generated_at)

    out_dir.mkdir(parents=True, exist_ok=True)
    names = [safe_filename(k) for k in docs]
    if len(set(names)) != len(names):
        raise ReportSpecError(f"two groups map to one result file: {sorted(docs)!r}")
    for group_key, entry in zip(docs, group_results):
        out_path = out_dir / f"result-v0-{safe_filename(group_key)}.json"
        out_path.write_text(json.dumps(docs[group_key], indent=2))
        entry["out"] = str(out_path)

    summary = {"spec": spec["id"], "contract_ref": contract_ref(spec), "groups": group_results}
    (out_dir / "summary.json").write_text(json.dumps(summary, indent=2))
    print(json.dumps(summary, indent=2))
    return summary


def _check_projection_names(spec, path):
    """A `fields:` projection never names a field the engine owns: a "__"
    field (provenance), `day` or `case_id` on any source, and, on a derived
    (`tool_result`) source, the report's group_by field, which the row
    carries from its parent. A projection whose path is missing removes its
    field from the row, so one of these names could take a row out of every
    group and leave a forall over the source vacuously met."""
    group_by = spec.get("group_by", "day")
    for source in spec.get("sources") or []:
        fields = source.get("fields") or {}
        if not isinstance(fields, dict):
            raise ReportSpecError(f"{path}: source {source.get('name')!r}: `fields` must be a mapping")
        derived = source.get("kind") == "tool_result"
        for name in fields:
            name = str(name)
            if name.startswith("__") or name in _ALWAYS_PROTECTED or (derived and name == group_by):
                raise ReportSpecError(
                    f"{path}: source {source.get('name')!r}: projection {name!r} names a field the engine "
                    f"owns (every \"__\" field, {', '.join(_ALWAYS_PROTECTED)}"
                    + (f", and the group_by field {group_by!r} on a derived source" if derived else "")
                    + "); rename it")


def load_spec(path):
    import yaml
    try:
        spec = yaml.safe_load(pathlib.Path(path).read_text())
    except yaml.YAMLError as e:
        raise ReportSpecError(f"{path}: not valid YAML: {e}") from e
    if not isinstance(spec, dict):
        raise ReportSpecError(f"{path}: must be a YAML mapping, got {type(spec).__name__}")
    if spec.get("spec_version") != "report-spec/v1":
        raise ReportSpecError(f"{path}: spec_version must be report-spec/v1, got {spec.get('spec_version')!r}")
    for key in ("id", "version", "sources", "claims"):
        if not spec.get(key):
            raise ReportSpecError(f"{path}: missing or empty required key {key!r}")
    switch = (spec.get("switches") or {}).get("out_of_scope_verdict", False)
    if not isinstance(switch, bool):
        raise ReportSpecError(f"{path}: switches.out_of_scope_verdict must be a boolean")
    for c in spec["claims"]:
        if not isinstance(c.get("never_out_of_scope", False), bool):
            raise ReportSpecError(f"{path}: claim {c.get('id')!r}: never_out_of_scope must be a boolean")
    _check_projection_names(spec, path)
    for m in spec.get("metrics", []) or []:
        if m.get("name") in _RESERVED_METRIC_NAMES:
            raise ReportSpecError(f"{path}: metric name {m['name']!r} is reserved (the title template's own "
                                  f"{{{m['name']}}}); rename it")
    return spec


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--profile", required=True)
    ap.add_argument("--spec", required=True, type=pathlib.Path, help="a report-spec/v1 YAML file")
    ap.add_argument("--capsulectl", default="capsulectl")
    ap.add_argument("--generated-at", required=True)
    ap.add_argument("--out", required=True, type=pathlib.Path)
    ap.add_argument("--date-from", default=None, help="YYYY-MM-DD, inclusive")
    ap.add_argument("--date-to", default=None, help="YYYY-MM-DD, inclusive")
    args = ap.parse_args(argv)

    spec = load_spec(args.spec)
    date_from = datetime.date.fromisoformat(args.date_from) if args.date_from else None
    date_to = datetime.date.fromisoformat(args.date_to) if args.date_to else None
    try:
        build_report_from_records(spec, args.capsulectl, args.profile, args.generated_at, args.out,
                                   date_from, date_to)
    except (ReportSpecError, RollupError) as e:
        print(json.dumps({"error": str(e)}, indent=2))
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
