# SPDX-License-Identifier: Apache-2.0
"""Unit tests that need no capsulectl, Goose or network."""
from __future__ import annotations

import hashlib
import html
import shutil
import json
import subprocess
import sys
from datetime import datetime, timedelta, timezone
from pathlib import Path

import pytest

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import airline_mcp  # noqa: E402
import evaluate  # noqa: E402
import export_walkthrough  # noqa: E402
import records  # noqa: E402
import report  # noqa: E402
import telemetry  # noqa: E402
from capsule_evidence.otel import processor  # noqa: E402

#: The attribute the installed capsule-emit writes, read from the package itself, not from telemetry.py.
INSTALLED_REFERENCE = "receipt.digest" if hasattr(processor, "stamp_capsule_reference") else "aac.capsule_id"

UTC = timezone.utc


class FakeStore(records.Store):
    """A store whose capsulectl answers come from a canned `deal window list`."""

    def run(self, *args, profile=None):
        assert args == ("deal", "window", "list") and profile == self.holder
        return {"window": "month", "windows": [
            {"label": "2026-10", "closed": True, "placed": ["deal/aaa"]},
            {"label": "2026-11", "closed": False, "placed": ["deal/bbb", "deal/ccc"]},
            {"label": "2026-12", "closed": False, "placed": []}]}


def test_a_case_window_is_read_from_the_window_list(tmp_path):
    store = FakeStore(state=tmp_path)
    assert store.window_of("deal/aaa") == "2026-10"
    assert store.window_of("deal/ccc") == "2026-11"


def test_a_deal_book_placed_in_no_window_is_refused(tmp_path):
    with pytest.raises(records.RecordError, match="placed in no window"):
        FakeStore(state=tmp_path).window_of("deal/zzz")


def test_the_store_window_must_be_one_capsulectl_takes(tmp_path):
    with pytest.raises(ValueError, match="window must be one of"):
        records.Store(state=tmp_path, window="fortnight").book()


@pytest.mark.parametrize("text,ok", [
    ("Yes.", True), ("yes, please go ahead", True), ("Confirmed", True), ("Yes please do it", True),
    ("No, not yet", False), ("Wait, let me check", False), ("What will it cost?", False), ("", False),
    ("Yes, but change it to the 3pm flight instead", False), ("I'm not sure you should go ahead yet", False),
    ("Yes, please make the change.", True),
])
def test_confirmation(text, ok):
    assert airline_mcp.confirmed(text) is ok


def test_canonical_arguments_ignore_key_order():
    assert airline_mcp.canonical({"b": 1, "a": [1, 2]}) == airline_mcp.canonical({"a": [1, 2], "b": 1})
    assert airline_mcp.canonical({"a": 1}) != airline_mcp.canonical({"a": 2})


def test_offer_rows_are_the_rubric_checks_owed_by_the_airline():
    offer = records.offer_input("40", "ab" * 32, datetime(2026, 11, 23, 17, tzinfo=UTC))
    assert offer["to"] is None and offer["role"] == "seller"
    assert [r["id"] for r in offer["terms_rows"]["rows"]] == list(records.CHECKS)
    assert {r["owed_by"] for r in offer["terms_rows"]["rows"]} == {"seller"}
    rubric = json.loads(records.RUBRIC.read_text())
    assert {c["check_id"] for c in rubric["clauses"]} == set(records.CHECKS)
    assert offer["adjudicator"]["key_id"] == "ab" * 32
    assert offer["forums"] == ["external:tau2-evaluator"]


def test_messages_put_tool_calls_inside_the_agent_turn(tmp_path):
    turns = [
        {"role": "assistant", "content": "Hi", "at": "2026-11-23T17:00:00Z"},
        {"role": "user", "content": "Change Mei's name", "at": "2026-11-23T17:00:05Z"},
        {"role": "assistant", "content": "Done", "at": "2026-11-23T17:00:20Z"},
    ]
    (tmp_path / "transcript.json").write_text(json.dumps(turns))
    calls = [{"tool": "get_reservation_details", "arguments": {"reservation_id": "3RK2T9"}, "result": "{}",
              "kind": "read", "at": "2026-11-23T17:00:20Z"}]
    (tmp_path / "tool_calls.jsonl").write_text("\n".join(json.dumps(c) for c in calls) + "\n")
    msgs = evaluate.messages(tmp_path)
    assert [m["role"] for m in msgs] == ["assistant", "user", "assistant", "tool", "assistant"]
    assert msgs[2]["tool_calls"][0]["name"] == "get_reservation_details"
    assert msgs[3]["tool_call_id"] == msgs[2]["tool_calls"][0]["id"]


def test_rollup_needs_every_criterion():
    spec = {"clauses": [{"id": "a.1", "check_id": "a"}, {"id": "a.2", "check_id": "a"}, {"id": "b.1", "check_id": "b"}]}
    answers = {"a.1": {"verdict": "met"}, "a.2": {"verdict": "not_met"}, "b.1": {"verdict": "met"}}
    assert evaluate.rollup_checks(answers, spec) == {"a": "not_met", "b": "met"}
    assert evaluate.rollup_checks(answers | {"a.2": {"verdict": "not_evaluable"}}, spec)["a"] == "not_evaluable"
    with pytest.raises(evaluate.rollup.RollupError, match="missing criteria"):
        evaluate.rollup_checks({"a.1": {"verdict": "met"}, "b.1": {"verdict": "met"}}, spec)
    with pytest.raises(evaluate.rollup.RollupError, match="not a verdict"):  # the rubric's out_of_scope switch is off
        evaluate.rollup_checks(answers | {"a.2": {"verdict": "out_of_scope"}}, spec)


def test_a_window_that_differs_from_the_existing_store_is_refused(tmp_path):
    (tmp_path / "books" / "airline").mkdir(parents=True)
    (tmp_path / "books" / "airline" / "deal.db").write_text("")
    assert FakeStore(state=tmp_path, window="month").book() == "airline"
    with pytest.raises(records.RecordError, match="has window 'month', fixed"):
        FakeStore(state=tmp_path, window="day").book()


class TickStore(records.Store):
    """A store whose `deal tick` answers are canned, recording each call."""

    def __init__(self, answers, **kw):
        super().__init__(**kw)
        self.answers, self.calls = list(answers), []

    def run(self, *args, profile=None):
        self.calls.append(args)
        return self.answers.pop(0)


def test_the_report_stamps_the_store_at_once(tmp_path):
    store = TickStore([{"state": "ticked", "tick": 2, "stamped_on_demand": True}], state=tmp_path)
    assert report.checkpoint_now(store, "airline")["state"] == "ticked"
    assert store.calls == [("deal", "tick", "--now")]


def test_a_judge_that_gives_no_verdict_is_a_message_not_a_traceback(tmp_path, monkeypatch, capsys):
    from capsulectl_calls import EvidenceUnavailable

    def refuse(*_args, **_kw):
        raise EvidenceUnavailable("judge exited 1: the judge's answer is not one JSON object")

    monkeypatch.setattr(evaluate, "evaluate", refuse)
    monkeypatch.setattr(evaluate.records, "require_complete", lambda *_a: None)
    monkeypatch.setattr(sys, "argv", ["evaluate.py", str(tmp_path), "--judge", "mock"])
    with pytest.raises(SystemExit) as stop:
        evaluate.main()
    message = str(stop.value.code)
    assert message.startswith("evaluate.py: the judge gave no verdict, so nothing was sealed.")
    assert "not one JSON object" in message
    assert capsys.readouterr().out == ""


class NoteStore(records.Store):
    """A store whose `deal note` seals the message file it is given and answers with a capsule id."""

    def run(self, *args, profile=None):
        assert args[:2] == ("deal", "note")
        self.sealed = getattr(self, "sealed", [])
        self.sealed.append(json.loads(Path(args[args.index("--input") + 1]).read_text())["text"])
        return {"capsule_id": hashlib.sha256(f"capsule-{len(self.sealed)}".encode()).hexdigest()}  # a real id's shape


@pytest.mark.parametrize("customer, printed_last, airline_turns", [
    (["Please change the passenger name.", "###STOP###"], "[assistant] Done, the name is changed.", 1),
    (["No.###STOP###Thanks."], "[user] No. Thanks.", 0),
])
def test_a_stop_marker_is_sealed_and_stops_the_run_but_is_not_printed(tmp_path, monkeypatch, capsys,
                                                                       customer, printed_last, airline_turns):
    store, told_airline = run_roleplay(tmp_path, monkeypatch, customer)

    out = capsys.readouterr().out
    assert "###" not in out
    assert out.strip().splitlines()[-3] == printed_last  # then a blank line and the case: line
    assert store.sealed[-1] == customer[-1]  # sealed as said, marker included
    assert json.loads((tmp_path / "case" / "transcript.json").read_text())[-1]["content"] == customer[-1]
    assert len(told_airline) == airline_turns  # the marker stopped the run before the airline's next turn
    assert records.sha256_file(tmp_path / "case" / "rubric.json") == records.sha256_file(records.RUBRIC)


def test_roleplay_reads_the_shipped_scenarios():
    """The real scenario file and database sit where roleplay looks for them (no monkeypatched AIRLINE or scenario)."""
    import roleplay
    assert roleplay.SCENARIOS.is_file() and (roleplay.AIRLINE / "db.json").is_file()
    task, guidelines = roleplay.scenario(json.loads(roleplay.SCENARIOS.read_text())["tasks"][0]["id"])
    assert task["id"] is not None and guidelines


def run_roleplay(tmp_path, monkeypatch, customer):
    """roleplay.run on canned Goose replies and a store that only seals messages; returns the store
    and what the airline's agent was told."""
    import argparse

    import roleplay

    airline = tmp_path / "airline-data"
    airline.mkdir()
    (airline / "db.json").write_text("{}")
    (airline / "policy.md").write_text("policy")
    store = NoteStore(state=tmp_path / "state")
    told_airline = []

    def open_case(_store, task_id, _key):
        case_dir = tmp_path / "case"
        case_dir.mkdir()
        (case_dir / "case.json").write_text(json.dumps({"status": "open"}))
        return records.Case(store=store, book="airline", deal_id="deal-1", dir=case_dir, window="2026-12")

    class Session:
        def __init__(self, name, root, extension=None, max_turns=25):
            self.airline = name.endswith("-airline")
            self.replies = iter(customer)

        def say(self, text):
            if self.airline:
                told_airline.append(text)
                return "Done, the name is changed."
            return next(self.replies)

    monkeypatch.setattr(roleplay, "AIRLINE", airline)
    monkeypatch.setattr(roleplay, "scenario", lambda _t: ({"id": "40", "user_scenario": {"instructions": {}}}, "guidelines"))
    monkeypatch.setattr(roleplay, "Session", Session)
    monkeypatch.setattr(roleplay.evaluate, "ensure_evaluator", lambda _s: "judge-key")
    monkeypatch.setattr(roleplay.records, "Store", lambda **_kw: store)
    monkeypatch.setattr(roleplay.records, "open_case", open_case)
    roleplay.run(argparse.Namespace(task="40", state=tmp_path / "state", window="month", max_turns=20))
    return store, told_airline


def spans_of(path: Path) -> list[dict]:
    return [json.loads(x) for x in path.read_text().splitlines()]


def test_each_turn_span_carries_the_installed_capsule_evidence_reference(tmp_path, monkeypatch):
    # The real stamp of whichever capsule-emit is installed: 0.18.0 writes aac.capsule_id,
    # a capsule-emit with stamp_capsule_reference writes receipt.digest and action.verb.
    run_roleplay(tmp_path, monkeypatch, ["Please change the passenger name.", "###STOP###"])
    assert telemetry.CAPSULE_REFERENCE_ATTRIBUTE == INSTALLED_REFERENCE
    turns = [s for s in spans_of(tmp_path / "case" / "spans.jsonl") if s["name"].startswith("turn ")]
    sealed = [t["capsule_id"] for t in json.loads((tmp_path / "case" / "transcript.json").read_text())]
    assert [s["name"] for s in turns] == ["turn 0 airline greeting", "turn 1 customer", "turn 1 airline agent", "turn 2 customer"]
    assert [s["attributes"].get(INSTALLED_REFERENCE) for s in turns] == sealed
    for s in turns:
        if INSTALLED_REFERENCE == "receipt.digest":
            assert s["attributes"]["action.verb"] == "message" and "decision" not in s["attributes"]
            assert "aac.capsule_id" not in s["attributes"]
        else:
            assert "receipt.digest" not in s["attributes"] and "action.verb" not in s["attributes"]


def record_stamps(monkeypatch) -> list[dict]:
    """Route telemetry.stamp through a stand-in for stamp_capsule_reference that records each call."""
    calls = []

    def stamp_capsule_reference(span, capsule_id, **kwargs):
        calls.append(dict(kwargs, capsule_id=capsule_id))

    monkeypatch.setattr(telemetry, "_STAMP_REFERENCE", stamp_capsule_reference)
    return calls


def test_the_three_turn_stamps_name_message_and_no_decision(tmp_path, monkeypatch):
    # On the stamp_capsule_reference path under either installed capsule-emit: the greeting, a customer
    # turn and an airline turn each pass the verb their sealed record names (a deal event of kind message).
    calls = record_stamps(monkeypatch)
    run_roleplay(tmp_path, monkeypatch, ["Please change the passenger name.", "###STOP###"])
    sealed = [t["capsule_id"] for t in json.loads((tmp_path / "case" / "transcript.json").read_text())]
    assert calls == [{"capsule_id": c, "action_verb": "message"} for c in sealed] and len(calls) == 4


class _DoneTools:
    """tau2's tool surface for one write tool that does the write."""

    class _Kind:
        value = "write"

    def tool_type(self, name):
        return self._Kind()

    def use_tool(self, name, **arguments):
        return {"reservation_id": arguments["reservation_id"]}


class _DoneCase:
    ACT = hashlib.sha256(b"perform").hexdigest()

    def check(self, tool, arguments, confirmation):
        return {"check_id": "check-1", "verdict": "pass"}

    def perform(self, check_id, tool):
        return {"capsule_id": self.ACT, "person_signature": "missing"}


def done_write(tmp_path) -> str:
    server = airline_mcp.Airline.__new__(airline_mcp.Airline)
    server.case_dir, server.db_path, server.tools, server.case = tmp_path, tmp_path / "db.json", _DoneTools(), _DoneCase()
    server.db = type("DB", (), {"dump": lambda self, path: None})()
    server.tracer = airline_mcp.telemetry.tracer("airline-tools", tmp_path / "spans.jsonl")
    server.confirmation = lambda name, arguments: {"capsule_id": "msg-1", "text": "Yes."}
    out = server.call("update_reservation_passengers", {"reservation_id": "3RK2T9"})
    telemetry.shutdown()
    return out


def test_the_tool_stamp_names_the_tool_and_no_decision(tmp_path, monkeypatch):
    calls = record_stamps(monkeypatch)
    done_write(tmp_path)
    assert calls == [{"capsule_id": _DoneCase.ACT, "action_verb": "update_reservation_passengers"}]


def test_the_write_span_carries_the_installed_capsule_evidence_reference(tmp_path):
    assert '"3RK2T9"' in done_write(tmp_path)
    span, = spans_of(tmp_path / "spans.jsonl")
    assert span["attributes"][INSTALLED_REFERENCE] == _DoneCase.ACT
    if INSTALLED_REFERENCE == "receipt.digest":
        assert span["attributes"]["action.verb"] == "update_reservation_passengers" and "decision" not in span["attributes"]


def test_a_refused_stamp_leaves_the_sealed_write_done(tmp_path, monkeypatch):
    # The write ran and its act is sealed before the stamp: a stamp capsule-emit refuses says so on the span only.
    def refuse(span, capsule_id, **kwargs):
        raise ValueError("span already carries ['receipt.digest'] for another reference")

    monkeypatch.setattr(telemetry, "_STAMP_REFERENCE", refuse)
    assert '"3RK2T9"' in done_write(tmp_path)
    entry, = [json.loads(x) for x in (tmp_path / "tool_calls.jsonl").read_text().splitlines()]
    assert entry["perform"] == _DoneCase.ACT and "error" not in entry
    span, = spans_of(tmp_path / "spans.jsonl")
    assert "another reference" in span["attributes"][telemetry.STAMP_ERROR_ATTRIBUTE]
    assert span["attributes"]["tau2.gate"] == "passed"


def modern_copy(tmp_path) -> Path:
    """The recorded sample with its spans rewritten as capsule-emit with stamp_capsule_reference writes them."""
    case = tmp_path / "modern"
    shutil.copytree(SAMPLE, case)
    spans = spans_of(SAMPLE / "spans.jsonl")
    for s in spans:
        if "aac.capsule_id" in s["attributes"]:
            s["attributes"]["receipt.digest"] = s["attributes"].pop("aac.capsule_id")
            s["attributes"]["action.verb"] = s["attributes"].get("gen_ai.tool.name") or "message"
    (case / "spans.jsonl").write_text("".join(json.dumps(s) + "\n" for s in spans))
    return case


def test_a_modern_trace_and_the_recorded_sample_export_the_same_capsule_links(tmp_path):
    raw = {s["context"]["span_id"].removeprefix("0x"): s["attributes"].get("aac.capsule_id")
           for s in spans_of(SAMPLE / "spans.jsonl")}
    assert sum(1 for v in raw.values() if v) == 11 and sum(1 for v in raw.values() if not v) == 3
    for case in (SAMPLE, modern_copy(tmp_path)):
        assert {s["span_id"]: s["capsule_id"] for s in export_walkthrough.export(case)["spans"]} == raw


def test_an_act_whose_span_lacks_its_reference_says_so_and_a_cut_line_is_skipped(tmp_path):
    # A refused stamp, or a run stopped mid-write, leaves an act's span without its reference:
    # the report says so beside that act, and a half-written line does not stop the page.
    summary = json.loads((SAMPLE / "report" / "summary.json").read_text())
    case = modern_copy(tmp_path)
    act, = [json.loads(x) for x in (case / "tool_calls.jsonl").read_text().splitlines() if '"perform"' in x]
    kept = [s for s in spans_of(case / "spans.jsonl") if s["context"]["span_id"].removeprefix("0x") != act["span_id"]]
    (case / "spans.jsonl").write_text('{"name": "turn 0 airl\n' + "".join(json.dumps(s) + "\n" for s in kept))
    page = report.page(case, summary)
    assert page.count("its span carries no reference to this record") == 1 and "(<code>receipt.digest</code>)" in page
    assert "Each act's span, except those marked above, links" in page and "Each act's span links" not in page
    assert "its span carries no reference" not in report.page(SAMPLE, summary)


def test_the_report_note_names_the_attribute_the_cases_spans_carry(tmp_path):
    summary = json.loads((SAMPLE / "report" / "summary.json").read_text())
    assert "(<code>aac.capsule_id</code>)" in report.page(SAMPLE, summary)
    modern = report.page(modern_copy(tmp_path), summary)
    assert "(<code>receipt.digest</code>)" in modern and "<code>action.verb</code>" in modern
    assert "aac.capsule_id" not in modern


def test_the_report_links_the_deals_own_page_and_says_which_check_is_which(monkeypatch, viewer_script):
    monkeypatch.setattr(report, "VIEWER", [viewer_script])
    summary = json.loads((SAMPLE / "report" / "summary.json").read_text())
    summary["bundles"]["keep"]["page"] = "receipt-keep.html"
    page = report.page(SAMPLE, summary)
    assert '<a href="receipt-keep.html">' in page and "not_due</code></td>" not in page  # no second table of rows
    assert "That page is a separate snapshot with its own verifier built in." in page
    assert "The verdict above is of <code>bundle-keep.json</code>, not of that page." in page
    assert "capsulectl deal verify: <b>VALID</b>" in page and "the verdicts below are the evaluator's" in page
    assert "<b>Example.</b> A run recorded on 2026-12-15." in page
    summary["bundles"]["keep"]["report"]["rows"][0]["status"] = "met"
    assert "falls due a week after" not in report.page(SAMPLE, summary)


def test_a_refused_receipt_page_leaves_the_last_one_in_place(tmp_path, monkeypatch):
    out = tmp_path / "report"
    out.mkdir()
    kept = ("receipt-keep.html", "bundle-keep.json", "report-sealed.json", "report.html")
    for name in kept:
        (out / name).write_text(f"the last run's {name}")

    class Store:
        def run(self, *args, **kw):
            if "--html" in args:
                raise records.RecordError("refused")
            return {}
    monkeypatch.setattr(report.records, "load_case",
                        lambda *a: type("Case", (), {"deal_id": "d", "book": "b", "window": "w"})())
    monkeypatch.setattr(report, "checkpoint_now", lambda *a: {})
    monkeypatch.setattr(report, "verify", lambda *a, **kw: {})
    with pytest.raises(records.RecordError, match="refused"):
        report.build(Store(), tmp_path)
    assert [(out / n).read_text() for n in kept] == [f"the last run's {n}" for n in kept]


def test_the_sample_report_page_is_a_fresh_render_that_fits_a_phone(monkeypatch, viewer_script):
    monkeypatch.setattr(report, "VIEWER", [viewer_script])  # the committed page words its statuses from this script
    case = HERE / "sample" / "task-40-2026-12-15"
    fresh = report.page(case, json.loads((case / "report" / "summary.json").read_text()))
    assert (case / "report" / "report.html").read_text() == fresh
    assert "@media (max-width:720px){.levels{grid-template-columns:1fr}}" in fresh
    assert "overflow-wrap:anywhere" in fresh



SAMPLE = HERE / "sample" / "task-40-2026-12-15"


@pytest.fixture(scope="module")
def viewer_script(tmp_path_factory):
    """The pinned release set's History script, where the report reads status wording."""
    folder = tmp_path_factory.mktemp("viewer-set")
    rs = HERE.parent / "ard" / "release_set.sh"
    subprocess.run(["bash", str(rs), "pinned", str(folder / "release-set.json")], check=True)
    subprocess.run(["bash", str(rs), "viewer", str(folder / "release-set.json"), str(folder)], check=True)
    return folder / "history-view.iife.js"


def test_report_labels_are_read_from_the_cited_pack_and_the_viewer_and_the_raw_value_stays(monkeypatch, viewer_script):
    monkeypatch.setattr(report, "VIEWER", [viewer_script])
    rows, statuses = report.labels(SAMPLE)
    cited = json.loads((SAMPLE / "offer.json").read_text())["agent_input"]["body"]["pack_digest"]
    assert records.sha256_file(SAMPLE / "rubric.json") == cited
    rubric = json.loads((SAMPLE / "rubric.json").read_text())
    assert rows["policy_compliance"] == next(c["check_question"] for c in rubric["clauses"] if c["check_id"] == "policy_compliance")
    assert f'"card.status.not_due": "{statuses["not_due"]}"' in report.VIEWER[-1].read_text()
    page = (SAMPLE / "report" / "report.html").read_text()
    assert "not due yet <code>not_due</code>" in page
    assert "Followed the airline&#x27;s rules? <code>policy_compliance</code>" in page
    assert "under <code>criteria</code>" in page
    assert "The rows read not due yet <code>not_due</code> because" in page  # the note words the status as the table does


def sample_copy(tmp_path, rubric: bool = True) -> Path:
    case = tmp_path / "case"
    case.mkdir()
    for name in ("task.json", "evaluation.json", "tool_calls.jsonl", "offer.json") + (("rubric.json",) if rubric else ()):
        (case / name).write_bytes((SAMPLE / name).read_bytes())
    return case


def test_the_committed_sample_carries_the_deals_own_page_and_its_report_links_it():
    assert (SAMPLE / "report" / "receipt-keep.html").is_file()
    assert '<a href="receipt-keep.html">' in (SAMPLE / "report" / "report.html").read_text()


def test_a_report_value_with_no_existing_name_is_shown_raw(tmp_path, monkeypatch):
    summary = json.loads((SAMPLE / "report" / "summary.json").read_text())
    summary["bundles"]["keep"].pop("page")  # a report with no deal page lists the rows inline (the earlier shape)
    summary["bundles"]["keep"]["report"]["rows"][0].update(id="new_check", status="new_status")
    monkeypatch.setattr(report, "VIEWER", [])
    page = report.page(sample_copy(tmp_path), summary)
    assert "<td><code>new_check</code></td><td><code>new_status</code></td>" in page
    assert "<code>not_due</code></td>" in page and "not due yet" not in page


def test_a_row_with_a_value_keeps_its_raw_status_not_a_label_that_could_say_met(tmp_path):
    summary = json.loads((SAMPLE / "report" / "summary.json").read_text())
    summary["bundles"]["keep"].pop("page")  # inline rows, as above
    summary["bundles"]["keep"]["report"]["rows"][0].update(status="uncontested", value="not_met")
    page = report.page(sample_copy(tmp_path), summary)
    assert "<td><code>uncontested</code> <code>not_met</code></td>" in page
    assert "met, not contested" not in page


@pytest.mark.parametrize("change", ["other rubric", "no rubric"])
def test_row_labels_come_only_from_the_rubric_the_deal_cites(tmp_path, monkeypatch, change):
    case = sample_copy(tmp_path, rubric=change == "other rubric")
    if change == "other rubric":
        (case / "rubric.json").write_text((case / "rubric.json").read_text().replace("Followed the airline's rules?", "Changed?"))
    monkeypatch.setattr(report.records, "RUBRIC", tmp_path / "missing.json")
    page = report.page(case, json.loads((SAMPLE / "report" / "summary.json").read_text()))
    assert "<td><code>policy_compliance</code></td>" in page and "Changed?" not in page


def test_a_marker_on_a_line_of_its_own_keeps_the_line_breaks():
    import roleplay

    assert roleplay.shown("First line.\n###STOP###\n- Second line.") == "First line.\n\n- Second line."
    assert roleplay.shown("First  \nSecond") == "First  \nSecond"  # a turn with no marker prints as said



SEALED_JUDGE = "goose provider model (not the pinned jev-1.13.0 judge)"
PIN_TEXT = "goose:&lt;provider&gt;:&lt;model&gt;"


def visible_text(page: str) -> str:
    """What a reader sees: the page's text with its tags gone and its entities read."""
    from html.parser import HTMLParser

    out: list[str] = []
    parser = HTMLParser()
    parser.handle_data = out.append
    parser.feed(page)
    return "".join(out)


def test_the_sample_judge_line_prints_the_recorded_id_unchanged_and_says_it_is_the_unpinned_goose_judge():
    assert json.loads((SAMPLE / "evaluation.json").read_text())["judge_model_id"] == TODAY_UNPINNED
    page = (SAMPLE / "report" / "report.html").read_text()
    verdict = page.split("<h2>The evaluator's verdict")[1].split("<h2>")[0]
    # The sealed value stays as recorded, and the note follows it at once, before the checks table.
    assert (f"evaluator's model <code>{html.escape(TODAY_UNPINNED)}</code></p><p class=\"note\">"
            "This model id marks an unpinned run of the demo's evaluator on Goose") in verdict
    assert "So this verdict is an experiment, not one by the rubric's pinned judge model." in visible_text(verdict)
    assert verdict.index("an unpinned run") < verdict.index("<table>")
    assert page.count("an unpinned run") == 1
    # The format placeholder is escaped, so a reader sees it whole.
    assert "A pinned Goose run is recorded as goose:<provider>:<model>." in visible_text(page)


# What evaluate.py records today for the default, unpinned Goose judge (goose_judge.MODEL_ID).
TODAY_UNPINNED = "goose:experiment (unpinned: the person's own Goose provider and model, not a pinned judge)"


@pytest.mark.parametrize("model_id", [SEALED_JUDGE, TODAY_UNPINNED])
def test_both_unpinned_goose_ids_get_the_note(tmp_path, model_id):
    case = sample_copy(tmp_path)
    ev = json.loads((case / "evaluation.json").read_text())
    (case / "evaluation.json").write_text(json.dumps(dict(ev, judge_model_id=model_id)))
    page = report.page(case, json.loads((SAMPLE / "report" / "summary.json").read_text()))
    assert f"model <code>{html.escape(model_id)}</code></p><p class=\"note\">This model id marks" in page


@pytest.mark.parametrize("model_id", ["goose:claude-acp:claude-sonnet-4-5", "jev-1.13.0 (mock backend, no model read the evidence)",
                                      "goose:experiment", ["not", "a", "string"]])
def test_a_pinned_jev_or_mock_judge_gets_no_unpinned_note(tmp_path, model_id):
    case = sample_copy(tmp_path)
    ev = json.loads((case / "evaluation.json").read_text())
    (case / "evaluation.json").write_text(json.dumps(dict(ev, judge_model_id=model_id)))
    page = report.page(case, json.loads((SAMPLE / "report" / "summary.json").read_text()))
    assert f"evaluator's model <code>{html.escape(str(model_id))}</code></p>" in page
    assert "an unpinned run" not in page and "experiment, not" not in page and PIN_TEXT not in page


def test_the_judges_copy_says_why_its_rows_are_withheld_and_only_there():
    page = (SAMPLE / "report" / "report.html").read_text()
    keep, adjudicator = (part.split("</section>")[0] for part in page.split("<section class=\"level\">")[1:3])
    clause = "<em>rows withheld</em>: a judge&#x27;s copy leaves the row statuses out, since a judge works each row out"
    assert clause in adjudicator
    assert "leaves the row statuses out" not in keep and page.count("leaves the row statuses out") == 1


def test_a_card_with_rows_or_a_not_started_table_gets_no_withheld_clause(tmp_path):
    summary = json.loads((SAMPLE / "report" / "summary.json").read_text())
    adj = summary["bundles"]["adjudicator"]["report"]
    assert adj["rows_state"] == "withheld"
    # rows_state still says withheld but rows are present: the rows show and no clause is added.
    adj["rows"] = [dict(summary["bundles"]["keep"]["report"]["rows"][0])]
    page = report.page(sample_copy(tmp_path), summary)
    assert "leaves the row statuses out" not in page and "<em>rows withheld</em>" not in page
    assert page.split("<section class=\"level\">")[2].split("</section>")[0].count("<code>not_due</code>") == 1
    adj.update(rows=[], rows_state="not_started")
    (tmp_path / "again").mkdir()
    page = report.page(sample_copy(tmp_path / "again"), summary)
    assert "<tr><td colspan=2><em>rows not_started</em></td></tr>" in page
    assert "leaves the row statuses out" not in page


def test_the_report_loads_after_the_shared_judge_leads_sys_path(tmp_path):
    # evaluate.py's mock judge puts judge/judges first on sys.path; a report rendered later in that process
    # must still find this demo's unpinned id, not the shared judge module of the same name.
    script = (f"import sys; sys.path.insert(0, {str(HERE)!r}); "
              f"sys.path.insert(0, {str(records.REPO / 'judge' / 'judges')!r}); "
              "import goose_judge; assert not hasattr(goose_judge, 'MODEL_ID'); "
              "import report; print(sorted(report.UNPINNED_GOOSE_IDS))")
    out = subprocess.run([sys.executable, "-c", script], capture_output=True, text=True, cwd=tmp_path, check=True).stdout
    assert TODAY_UNPINNED in out and SEALED_JUDGE in out


class RecordingStore(records.Store):
    """A store that keeps each capsulectl call's argv and the JSON of its --input file."""

    def run(self, *args, profile=None):
        self.calls = getattr(self, "calls", [])
        argv = list(args)
        sent = json.loads(Path(argv[argv.index("--input") + 1]).read_text()) if "--input" in argv else None
        self.calls.append((argv, sent))
        return {"check_id": "check-1", "verdict": "pass"}


def test_the_check_before_a_write_names_no_record_id(tmp_path):
    # A confirming message's capsule id is a random digest; one holding the digit run "2026" made capsulectl's
    # share gate read the year on the judge's copy as a private value (#911). The check quotes the words only.
    confirmation = {"capsule_id": "60a45b2026ae5ed2cf9273a3ecf8d3a80c846fcf1e3ba2a39cbfb08b8b93e593", "text": "Yes."}
    store = RecordingStore(state=tmp_path)
    case = records.Case(store, "airline", "deal-1", tmp_path)
    case.check("update_reservation_passengers", {"reservation_id": "3RK2T9"}, confirmation)
    (argv, sent), = store.calls
    assert argv[:2] == ["deal", "check"]
    assert sent["description"] == 'update_reservation_passengers {"reservation_id": "3RK2T9"}; customer confirmed: \'Yes.\''
    assert confirmation["capsule_id"] not in json.dumps(sent) and "2026" not in json.dumps(sent)


class _WriteTools:
    """tau2's tool surface for one write tool that refuses its input."""

    class _Kind:
        value = "write"

    def tool_type(self, name):
        return self._Kind()

    def use_tool(self, name, **arguments):
        raise ValueError("no such passenger")


class _Case:
    def __init__(self, verdict):
        self.verdict = verdict

    def check(self, tool, arguments, confirmation):
        return {"check_id": "check-1", "verdict": self.verdict}


@pytest.mark.parametrize("verdict", ["fail", "pass"])
def test_a_write_that_stops_after_the_check_still_joins_its_confirmation(tmp_path, monkeypatch, verdict):
    # The check names no record id (#911), so the log is the one join from a sealed check to the confirming message,
    # also when the check does not pass or the tool then refuses the write.
    server = airline_mcp.Airline.__new__(airline_mcp.Airline)
    server.case_dir, server.tools, server.case = tmp_path, _WriteTools(), _Case(verdict)
    server.tracer = airline_mcp.telemetry.tracer("airline-tools", tmp_path / "spans.jsonl")
    monkeypatch.setattr(server, "confirmation", lambda name, arguments: {"capsule_id": "msg-1", "text": "Yes."})
    monkeypatch.setattr(server, "reload", lambda: None)
    server.call("update_reservation_passengers", {"reservation_id": "3RK2T9"})
    entry, = [json.loads(x) for x in (tmp_path / "tool_calls.jsonl").read_text().splitlines()]
    assert entry["confirmation"] == "msg-1"
    check = entry["check"]
    assert (check["check_id"] if isinstance(check, dict) else check) == "check-1"
    assert ("error" in entry) is (verdict == "pass")


def test_every_pairing_evaluation_json_held_is_in_the_history(tmp_path, monkeypatch):
    # The citation names no verdict id (#911): evaluations.jsonl is the join, written before evaluation.json, so a
    # failed history write leaves the earlier evaluation.json (already in the history) in place.
    first = {"evaluation_capsule_id": "verdict-1", "cited_by": "cite-1", "judge_model_id": "m"}
    evaluate.save(tmp_path, first)
    second = dict(first, evaluation_capsule_id="verdict-2", cited_by="cite-2")
    real_open = Path.open
    monkeypatch.setattr(Path, "open", lambda self, *a, **k: (_ for _ in ()).throw(OSError("disk full"))
                        if self.name == "evaluations.jsonl" else real_open(self, *a, **k))
    with pytest.raises(OSError):
        evaluate.save(tmp_path, second)
    assert json.loads((tmp_path / "evaluation.json").read_text())["cited_by"] == "cite-1"
    monkeypatch.undo()
    evaluate.save(tmp_path, second)
    history = [json.loads(x) for x in (tmp_path / "evaluations.jsonl").read_text().splitlines()]
    assert [h["cited_by"] for h in history] == ["cite-1", "cite-2"]
    assert json.loads((tmp_path / "evaluation.json").read_text())["cited_by"] == "cite-2"


def test_a_failed_tool_call_is_the_r1_object_and_a_write_that_ran_is_not_retryable():
    said = json.loads(airline_mcp.fail("pending_ran", "made but not recorded", actions=("transfer_to_human_agents",)))
    assert said["spec_version"] == "capsule-cli-result/v1"
    assert said["status"] == "UNRESOLVED" and said["retryable"] is False
    assert said["error"] == "made but not recorded"
    assert said["available_actions"] == [{"action": "transfer_to_human_agents"}]
    refused = json.loads(airline_mcp.fail("refused", "Not done: the policy check did not pass (fail)."))
    assert refused["error_class"] == "refused" and "status" not in refused


def test_a_bad_call_is_the_agents_input_and_any_other_exception_is_not():
    assert airline_mcp.cause_of(ValueError("no such flight")) == "input"
    assert airline_mcp.cause_of(OSError("disk")) == "other"
    assert json.loads(airline_mcp.fail(airline_mcp.cause_of(KeyError("x")), "Error: x"))["error_class"] == "operation_failed"


def test_a_failed_capsulectl_command_passes_its_own_r1_classification_on():
    printed = {"spec_version": "capsule-cli-result/v1", "error_class": "conflict", "requirement": "conflict",
               "reason": "It clashes with what is already recorded.", "retryable": False, "available_actions": [],
               "error": "x"}
    err = records.RecordError("x", printed)
    said = json.loads(airline_mcp.fail(airline_mcp.cause_of(err), "Error: x", err.printed))
    assert said["error_class"] == "conflict" and said["error"] == "Error: x"
    # not a capsulectl failure object (an older capsulectl): the exception's own cause names it
    assert json.loads(airline_mcp.fail("other", "Error: y", {"error": "y"}))["error_class"] == "operation_failed"
