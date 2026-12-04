# SPDX-License-Identifier: Apache-2.0
"""Unit tests that need no capsulectl, Goose or network."""
from __future__ import annotations

import json
import sys
from datetime import datetime, timedelta, timezone
from pathlib import Path

import pytest

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import airline_mcp  # noqa: E402
import evaluate  # noqa: E402
import records  # noqa: E402
import report  # noqa: E402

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
    got = evaluate.rollup({"a.1": {"verdict": "met"}, "a.2": {"verdict": "not_met"}, "b.1": {"verdict": "met"}}, spec)
    assert got == {"a": "not_met", "b": "met"}
    assert evaluate.rollup({"a.1": {"verdict": "met"}}, spec)["a"] == "not_evaluable"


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
        return {"capsule_id": f"capsule-{len(self.sealed)}"}


@pytest.mark.parametrize("customer, printed_last, airline_turns", [
    (["Please change the passenger name.", "###STOP###"], "[assistant] Done, the name is changed.", 1),
    (["No.###STOP###Thanks."], "[user] No. Thanks.", 0),
])
def test_a_stop_marker_is_sealed_and_stops_the_run_but_is_not_printed(tmp_path, monkeypatch, capsys,
                                                                       customer, printed_last, airline_turns):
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

    out = capsys.readouterr().out
    assert "###" not in out
    assert out.strip().splitlines()[-3] == printed_last  # then a blank line and the case: line
    assert store.sealed[-1] == customer[-1]  # sealed as said, marker included
    assert json.loads((tmp_path / "case" / "transcript.json").read_text())[-1]["content"] == customer[-1]
    assert len(told_airline) == airline_turns  # the marker stopped the run before the airline's next turn
    assert records.sha256_file(tmp_path / "case" / "rubric.json") == records.sha256_file(records.RUBRIC)


def test_the_sample_report_page_is_a_fresh_render_that_fits_a_phone():
    case = HERE / "sample" / "task-40-2026-11-24"
    fresh = report.page(case, json.loads((case / "report" / "summary.json").read_text()))
    assert (case / "report" / "report.html").read_text() == fresh
    assert "@media (max-width:720px){.levels{grid-template-columns:1fr}}" in fresh
    assert "overflow-wrap:anywhere" in fresh



SAMPLE = HERE / "sample" / "task-40-2026-11-24"


def test_report_labels_are_read_from_the_cited_pack_and_the_viewer_and_the_raw_value_stays():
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


def test_a_report_value_with_no_existing_name_is_shown_raw(tmp_path, monkeypatch):
    summary = json.loads((SAMPLE / "report" / "summary.json").read_text())
    summary["bundles"]["keep"]["report"]["rows"][0].update(id="new_check", status="new_status")
    monkeypatch.setattr(report, "VIEWER", [])
    page = report.page(sample_copy(tmp_path), summary)
    assert "<td><code>new_check</code></td><td><code>new_status</code></td>" in page
    assert "<code>not_due</code></td>" in page and "not due yet" not in page


def test_a_row_with_a_value_keeps_its_raw_status_not_a_label_that_could_say_met(tmp_path):
    summary = json.loads((SAMPLE / "report" / "summary.json").read_text())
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

