# SPDX-License-Identifier: Apache-2.0
"""Unit tests that need no capsulectl, Goose or network."""
from __future__ import annotations

import hashlib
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
import deal_report  # noqa: E402
import evaluate  # noqa: E402
import export_walkthrough  # noqa: E402
import records  # noqa: E402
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
    assert deal_report.checkpoint_now(store, "airline")["state"] == "ticked"
    assert store.calls == [("deal", "tick", "--now")]


def test_a_judge_that_gives_no_verdict_is_a_message_not_a_traceback(tmp_path, monkeypatch, capsys):
    def refuse(*_args, **_kw):
        raise evaluate.EvaluationError("judge exited 1: the judge's answer is not one JSON object")

    monkeypatch.setattr(evaluate, "evaluate", refuse)
    monkeypatch.setattr(evaluate.records, "require_complete", lambda *_a: None)
    monkeypatch.setattr(sys, "argv", ["evaluate.py", str(tmp_path), "--judge", "mock"])
    with pytest.raises(SystemExit) as stop:
        evaluate.main()
    message = str(stop.value.code)
    assert message.startswith("evaluate.py: no Result was built, so nothing was cited.")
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


def older_copy(tmp_path) -> Path:
    """The recorded sample with its spans rewritten as the demo wrote them before stamp_capsule_reference."""
    case = tmp_path / "older"
    shutil.copytree(SAMPLE, case)
    spans = spans_of(SAMPLE / "spans.jsonl")
    for s in spans:
        if "receipt.digest" in s["attributes"]:
            s["attributes"]["aac.capsule_id"] = s["attributes"].pop("receipt.digest")
            s["attributes"].pop("action.verb", None)
    (case / "spans.jsonl").write_text("".join(json.dumps(s) + "\n" for s in spans))
    return case


def test_an_older_trace_and_the_recorded_sample_export_the_same_capsule_links(tmp_path):
    raw = {s["context"]["span_id"].removeprefix("0x"): s["attributes"].get("receipt.digest")
           for s in spans_of(SAMPLE / "spans.jsonl")}
    assert sum(1 for v in raw.values() if v) == 11 and sum(1 for v in raw.values() if not v) == 3
    for case in (SAMPLE, older_copy(tmp_path)):
        assert {s["span_id"]: s["capsule_id"] for s in export_walkthrough.export(case)["spans"]} == raw


def test_a_refused_receipt_page_leaves_the_last_one_in_place(tmp_path, monkeypatch):
    out = tmp_path / "report"
    out.mkdir()
    kept = ("receipt-keep.html", "bundle-keep.json", "report-sealed.json")
    for name in kept:
        (out / name).write_text(f"the last run's {name}")

    class Store:
        def run(self, *args, **kw):
            if "--html" in args:
                raise records.RecordError("refused")
            return {}
    monkeypatch.setattr(deal_report.records, "load_case",
                        lambda *a: type("Case", (), {"deal_id": "d", "book": "b", "window": "w"})())
    monkeypatch.setattr(deal_report, "checkpoint_now", lambda *a: {})
    monkeypatch.setattr(deal_report, "verify", lambda *a, **kw: {})
    with pytest.raises(records.RecordError, match="refused"):
        deal_report.build(Store(), tmp_path)
    assert [(out / n).read_text() for n in kept] == [f"the last run's {n}" for n in kept]


SAMPLE = HERE / "sample" / "task-40-2026-12-23"


def test_a_marker_on_a_line_of_its_own_keeps_the_line_breaks():
    import roleplay

    assert roleplay.shown("First line.\n###STOP###\n- Second line.") == "First line.\n\n- Second line."
    assert roleplay.shown("First  \nSecond") == "First  \nSecond"  # a turn with no marker prints as said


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


def judged_case(tmp_path, known="Your user id is anya_garcia_5901.") -> Path:
    case = tmp_path / "judged"
    case.mkdir()
    (case / "case.json").write_text(json.dumps({"deal_id": "deal-1", "opened_at": "2026-12-15T17:12:19Z"}))
    (case / "task.json").write_text(json.dumps({"id": "40", "user_scenario": {"instructions": {"known_info": known}}}))
    (case / "transcript.json").write_text(json.dumps([{"role": "user", "content": "Hi", "at": "2026-12-15T17:12:20Z"}]))
    return case


def offer_citing(case: Path, pack: str, rules: str) -> None:
    deal = json.loads((case / "case.json").read_text())["deal_id"]
    (case / "offer.json").write_text(json.dumps({"agent_input": {"body": {"pack_digest": pack,
                                                                        "adjudicator": {"rules_digest": rules}},
                                                                "x-deal-v1": {"deal_id": deal}}}))


def test_a_case_is_judged_only_under_the_rules_its_offer_cites(tmp_path):
    case = judged_case(tmp_path)
    have = records.sha256_file(records.RUBRIC)
    offer_citing(case, have, have)
    evaluate.check_offer(case)
    for pack, rules in ((have, "0" * 64), ("0" * 64, have)):
        offer_citing(case, pack, rules)
        with pytest.raises(evaluate.EvaluationError, match="does not judge it"):
            evaluate.check_offer(case)
    offer_citing(case, have, have)
    offer = json.loads((case / "offer.json").read_text())
    offer["agent_input"]["x-deal-v1"]["deal_id"] = "deal-another"
    (case / "offer.json").write_text(json.dumps(offer))
    with pytest.raises(evaluate.EvaluationError, match="not this case's"):
        evaluate.check_offer(case)


def test_the_recorded_sample_holds_a_result_under_the_rules_its_offer_cites():
    """One recording agrees with itself: the offer's rules are its rubric.json, and evaluation.json states the
    verdicts and judge of the sealed Result. It is not held to the pack's current version."""
    cited = json.loads((SAMPLE / "offer.json").read_text())["agent_input"]["body"]["pack_digest"]
    assert cited == records.sha256_file(SAMPLE / "rubric.json")
    sealed = json.loads((SAMPLE / "evaluation" / "result-sealed.json").read_text())
    stated = json.loads((SAMPLE / "evaluation.json").read_text())
    assert evaluate.verdicts(sealed) == stated["verdicts"] and len(stated["verdicts"]) == 9
    assert evaluate.judge_model(sealed) == stated["judge_model_id"] and stated["judge_model_id"].startswith("goose:")


def test_a_refused_rerun_leaves_no_earlier_page_or_evaluation(tmp_path):
    case = judged_case(tmp_path)
    offer_citing(case, "0" * 64, "0" * 64)
    (case / "evaluation").mkdir()
    for left in (case / "evaluation.json", case / "evaluation" / "report.html"):
        left.write_text("an earlier run's")
    with pytest.raises(evaluate.EvaluationError):
        evaluate.evaluate(None, case, None, None, "mock")
    assert not (case / "evaluation.json").exists() and not (case / "evaluation" / "report.html").exists()


def test_a_folder_that_is_not_a_case_loses_nothing(tmp_path):
    (tmp_path / "evaluation").mkdir()
    mine = (tmp_path / "evaluation.json", tmp_path / "evaluation" / "report.html")
    for f in mine:
        f.write_text("not a case's")
    evaluate.discard(tmp_path)
    assert [f.read_text() for f in mine] == ["not a case's"] * 2


def test_the_mock_judge_and_a_judge_command_are_refused_together(tmp_path, monkeypatch, capsys):
    monkeypatch.setattr(sys, "argv", ["evaluate.py", str(tmp_path), "--judge", "mock", "--judge-cmd", "x",
                                      "--judge-model-id", "m"])
    with pytest.raises(SystemExit):
        evaluate.main()
    assert "two judges" in capsys.readouterr().err


def test_the_conversation_request_is_the_same_each_time_and_names_the_customer(tmp_path):
    case = judged_case(tmp_path)
    request, person = evaluate.conversation_request(case)
    assert person == "anya_garcia_5901" and evaluate.conversation_request(case) == (request, person)
    assert request["capsule"]["Timestamp"] == "2026-12-15T17:12:19Z"
    assert request["payload"]["case"] == {"benchmark": "tau2", "domain": "airline", "task_id": "40", "trial": 0}


def test_a_task_that_names_no_user_is_refused(tmp_path):
    with pytest.raises(evaluate.EvaluationError, match="names no user id"):
        evaluate.conversation_request(judged_case(tmp_path, known="You booked a flight."))


class ShelfStore(records.Store):
    """A store whose evaluator shelf already holds the named case books; records each publish."""

    def run(self, *args, profile=None):
        if args[:3] == ("book", "case", "list"):
            return {"cases": [{"case": c} for c in self.books]}
        assert args[:3] == ("book", "case", "publish")
        self.books.append(args[args.index("--case") + 1])
        return {"capsule_id": "c"}


def test_a_retry_publishes_nothing_and_a_changed_conversation_is_refused(tmp_path):
    case = judged_case(tmp_path)
    store = ShelfStore(state=tmp_path)
    store.books = []
    evaluate.publish_conversation(store, case, "p", "deal-1")
    evaluate.publish_conversation(store, case, "p", "deal-1")
    assert store.books == ["deal-1"]
    (case / "transcript.json").write_text(json.dumps([{"role": "user", "content": "Changed", "at": "2026-12-15T17:12:20Z"}]))
    with pytest.raises(evaluate.EvaluationError, match="different conversation"):
        evaluate.publish_conversation(store, case, "p", "deal-1")


def test_every_pairing_evaluation_json_held_is_in_the_history(tmp_path):
    for i in (1, 2):
        evaluate.save(tmp_path, {"result_record": f"r{i}", "cited_by": f"c{i}", "judge_model_id": "m"})
    history = [json.loads(x) for x in (tmp_path / "evaluations.jsonl").read_text().splitlines()]
    assert [h["result_record"] for h in history] == ["r1", "r2"]
    assert json.loads((tmp_path / "evaluation.json").read_text())["result_record"] == "r2"


def test_the_verdicts_and_judge_are_read_from_the_results_claims():
    claim = {"id": "deal-1::a.b", "verdict": "met", "x-judge-pin": {"pin": {"model_id": "m1"}}}
    document = {"claims": [claim, {"id": "calibration", "verdict": "met"}]}
    assert evaluate.verdicts(document) == {"a.b": "met"} and evaluate.judge_model(document) == "m1"
    with pytest.raises(evaluate.EvaluationError, match="no claims"):
        evaluate.verdicts({})


def test_the_goose_judge_is_pinned_to_the_installed_version(monkeypatch):
    import goose_judge

    monkeypatch.setattr(goose_judge.judge, "goose_version", lambda _binary: "1.59.0")
    command, model_id = evaluate.goose_judge_command("claude-sonnet-5-6")
    assert "--goose-version 1.59.0" in command and model_id == "goose:claude-acp:claude-sonnet-5-6"
