# SPDX-License-Identifier: Apache-2.0
"""Every failed MCP tool call answers with the R1 object (capsule-cli-result/v1), built by
``capsule_engine.failure`` and nowhere else (evidencebook#2470, #2430). ``error`` is the one-line text; the tool's own
``reason`` and ``message`` are under ``detail``. The cause is fixed by the call site, never read from the text."""
from __future__ import annotations

import asyncio
import json
from pathlib import Path

import pytest

from capsule_engine.failure import CAUSES, RESERVED, SPEC_VERSION, failure
from capsule_engine.folds.errors import FoldDefinitionError, FoldDeterminismError
from capsule_engine.mcp import tools

CATALOG_DIR = Path(__file__).parent.parent / "capsule_engine" / "folds" / "catalog_defs"
FIXTURE_LEDGER = Path(__file__).parent / "fixtures" / "sample_ledger.jsonl"
MISSING = "deadbeef" * 8


def r1(obj: dict) -> dict:
    return {k: obj[k] for k in RESERVED if k in obj}


def assert_r1(result: dict, cause: str, reason: str) -> None:
    assert r1(result) == r1(failure(cause))
    assert isinstance(result["error"], str) and "\n" not in result["error"]
    assert result["detail"]["reason"] == reason
    assert result["detail"]["message"] == result["error"]
    assert set(result) == set(r1(result)) | {"error", "detail"}


def test_the_table_matches_evidencebooks():
    """The other copy, which the other MCP and HTTP surfaces build with and which is compared with capsulectl."""
    other = pytest.importorskip("evidencebook.failure")
    assert (CAUSES, RESERVED, SPEC_VERSION) == (other.CAUSES, other.RESERVED, other.SPEC_VERSION)


@pytest.fixture
def loaded(store):
    for line in FIXTURE_LEDGER.read_text(encoding="utf-8").splitlines():
        if line.strip():
            store.append(json.loads(line))
    return store


@pytest.mark.parametrize("since", ["not a date", "2026-02-30", ""])
def test_a_bad_since_is_an_input_failure_not_a_raw_error(loaded, since):
    assert_r1(tools.ledger_query(loaded, since=since), "input", "invalid_since")


@pytest.mark.parametrize("until", ["not a date", "2026-02-30", "2026-13-01", ""])
def test_a_bad_until_is_an_input_failure_not_a_raw_error(loaded, until):
    assert_r1(tools.ledger_query(loaded, until=until), "input", "invalid_until")


@pytest.mark.parametrize("until", ["2026-12-31", "2026-12-31T00:00:00Z", "2026-12-31T00:00:00"])
def test_a_valid_until_is_not_a_failure(loaded, until):
    assert "error" not in tools.ledger_query(loaded, until=until)


def test_unknown_fold_is_an_input_failure(loaded):
    assert_r1(tools.fold_get(loaded, CATALOG_DIR, fold="no.such.fold/1.0.0"), "input", "not_found")


def test_unreadable_fold_definition_is_an_input_failure(loaded, tmp_path):
    bad = tmp_path / "bad.yaml"
    bad.write_text("not: a fold definition\n", encoding="utf-8")
    result = tools.fold_get(loaded, CATALOG_DIR, fold=str(bad))
    assert result["error_class"] == "invalid_input" and result["requirement"] == "input"
    assert result["detail"]["reason"]


def test_a_rolling_fold_without_as_of_is_an_input_failure(loaded):
    result = tools.fold_get(loaded, CATALOG_DIR, fold="spend.weekly/3.0.0", key="x")
    assert_r1(result, "input", "as_of_required_not_wall_clock")


@pytest.mark.parametrize("as_of", ["yesterday", "2026-02-30T00:00:00Z", "2026-07-01", "2026-07-01T00:00:00"])
def test_a_bad_as_of_is_an_input_failure_not_a_raw_error(loaded, as_of):
    assert_r1(tools.fold_get(loaded, CATALOG_DIR, fold="spend.weekly/3.0.0", key="x", as_of=as_of), "input", "invalid_as_of")
    assert_r1(tools.budget_remaining(loaded, CATALOG_DIR, {"money.transfer": 100}, agent="x", as_of=as_of), "input", "invalid_as_of")


def test_a_fold_the_ledger_data_breaks_is_other_not_input():
    result = tools._fold_error(FoldDeterminismError("float_in_reduce_field", "a float in a reduce field"))
    assert_r1(result, "other", "float_in_reduce_field")


def test_a_fold_definition_error_is_input():
    assert_r1(tools._fold_error(FoldDefinitionError("bad_thing", "it is bad")), "input", "bad_thing")


def test_a_missing_caps_fold_is_a_server_fault_not_the_callers_input(loaded, tmp_path):
    result = tools.budget_remaining(loaded, tmp_path, {"money.transfer": 100}, agent="x")
    assert_r1(result, "other", "not_found")


@pytest.mark.parametrize("tool", [tools.decision_explain, tools.record_get, tools.record_verify])
def test_an_unknown_capsule_id_is_an_input_failure(loaded, tool):
    assert_r1(tool(loaded, capsule_id=MISSING), "input", "not_found")


def test_every_cause_the_tools_use_is_in_the_helper_table():
    assert {"input", "other"} <= set(CAUSES)


def test_a_fold_path_that_cannot_be_read_is_an_input_failure(loaded, tmp_path):
    assert_r1(tools.fold_get(loaded, CATALOG_DIR, fold=str(tmp_path)), "input", "unreadable_fold")


def test_a_malformed_fold_file_puts_one_line_in_error_and_the_whole_text_in_detail(loaded, tmp_path):
    bad = tmp_path / "bad.yaml"
    bad.write_text("fold_id: [unclosed\n  - x: : :\n", encoding="utf-8")
    result = tools.fold_get(loaded, CATALOG_DIR, fold=str(bad))
    assert "\n" not in result["error"] and result["requirement"] == "input"
    assert result["detail"]["message"].startswith(result["error"]) and "\n" in result["detail"]["message"]


@pytest.mark.parametrize("args", [{"since_days": 10**9}, {"timestamp": "not a time"}])
def test_action_been_done_with_an_unusable_window_is_an_input_failure(loaded, args):
    result = tools.action_been_done(loaded, verb="v", operator="o", developer="d", **args)
    assert_r1(result, "input", "invalid_window")


def test_a_budget_query_with_no_cap_does_not_need_a_valid_as_of(loaded):
    result = tools.budget_remaining(loaded, CATALOG_DIR, {}, agent="x", action_class="no.such.class", as_of="yesterday")
    assert result.get("cap_configured") is False


@pytest.mark.parametrize("tool, args, reason", [
    ("ledger_query", {"until": "not a date"}, "invalid_until"),
    # Through the real artifact store, whose UTC conversion of a bound overflows at the calendar's edge.
    ("ledger_query", {"since": "0001-01-01T00:00:00+01:00"}, "invalid_since"),
])
def test_the_server_returns_the_r1_object_through_the_real_mcp_dispatch(tmp_path, monkeypatch, tool, args, reason):
    """The same dispatch a real MCP host uses (as test_mcp_session.py), over a real store: the registered tool adds nothing
    to the object."""
    import capsule_engine.mcp.server as srv

    monkeypatch.setenv("CAPSULE_STORE", str(tmp_path))
    for name in ("_config", "_ledger", "_close_ledger", "_guard"):
        monkeypatch.setattr(srv, name, None)
    try:
        answer = json.loads(asyncio.run(srv.mcp.call_tool(tool, args))[0][0].text)
    finally:
        if srv._close_ledger is not None:
            srv._close_ledger()
    assert_r1(answer, "input", reason)


def test_a_non_utf8_fold_file_is_an_input_failure(loaded, tmp_path):
    bad = tmp_path / "bad.yaml"
    bad.write_bytes(b"\xff\xfe\x00")
    assert_r1(tools.fold_get(loaded, CATALOG_DIR, fold=str(bad)), "input", "unreadable_fold")


def test_an_unreadable_server_catalog_is_other_not_input(loaded, monkeypatch):
    def boom(self, *a, **k):
        raise PermissionError("denied")

    monkeypatch.setattr(tools.Catalog, "get", boom)
    assert_r1(tools.fold_get(loaded, CATALOG_DIR, fold="spend.weekly/3.0.0"), "other", "catalog_unreadable")
    assert_r1(tools.budget_remaining(loaded, CATALOG_DIR, {"money.transfer": 100}, agent="x"), "other", "catalog_unreadable")


def test_a_fold_that_does_not_read_as_of_still_takes_any_as_of(loaded):
    result = tools.fold_get(loaded, CATALOG_DIR, fold="actions.count_by_developer/1.0.0", key="procurement-agent@v1", as_of="2026-12-31")
    assert "error" not in result


def test_a_fold_name_the_filesystem_rejects_is_a_fold_id_not_a_crash(loaded):
    assert_r1(tools.fold_get(loaded, CATALOG_DIR, fold="q" * 300), "input", "not_found")
    assert_r1(tools.fold_get(loaded, CATALOG_DIR, fold="a\x00b"), "input", "not_found")


def test_a_backend_fault_under_a_valid_since_is_not_called_the_callers_input(loaded, monkeypatch):
    def boom(*a, **k):
        raise ValueError("stored record is not JSON")

    monkeypatch.setattr(loaded, "find", boom)
    with pytest.raises(ValueError, match="not JSON"):
        tools.ledger_query(loaded, since="2026-12-30T00:00:00Z")


@pytest.mark.parametrize("tool", ["fold_get", "budget_remaining"])
def test_an_as_of_that_puts_the_window_start_before_year_1_is_an_input_failure(store, tool):
    store.append({"capsule_id": "a" * 64, "operator": "x", "developer": "x", "timestamp": "2026-12-30T00:00:00Z",
                  "asg_payload": {"amount_minor": 10}, "disposition": {"decision": "accept"}})
    early = "0001-01-01T00:00:00Z"
    if tool == "fold_get":
        result = tools.fold_get(store, CATALOG_DIR, fold="spend.weekly/1.0.0", key="x", as_of=early)
    else:
        result = tools.budget_remaining(store, CATALOG_DIR, {"money.transfer": 100}, agent="x", as_of=early)
    assert_r1(result, "input", "invalid_as_of")


def test_an_until_at_the_calendar_edge_is_only_compared_not_converted(loaded):
    assert tools.ledger_query(loaded, until="0001-01-01T00:00:00+01:00")["matched"] == 0


def test_a_fold_path_the_process_may_not_stat_is_unreadable_not_unknown(loaded, monkeypatch):
    def denied(self, *a, **k):
        raise PermissionError("denied")

    monkeypatch.setattr(tools.Path, "exists", denied)
    assert_r1(tools.fold_get(loaded, CATALOG_DIR, fold="somewhere/fold.yaml"), "input", "unreadable_fold")
