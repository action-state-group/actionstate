"""examples/terms-pack-report/claude_code_reader.py (evidencebook#3310 item 2)."""
import hashlib
import json
import pathlib
import sys

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "examples" / "terms-pack-report"))
import claude_code_reader as reader  # noqa: E402

# Lines of a real Claude Code 2.1.337 session (a haiku run that listed and read one file), cut to the fields the
# reader looks at, with the session and call ids replaced and tool inputs and replies emptied.
SAMPLE = r'''{"type":"queue-operation","operation":"enqueue","timestamp":"2026-12-25T13:58:40.318Z","sessionId":"00000000-0000-4000-8000-000000000001"}
{"type":"assistant","isSidechain":false,"sessionId":"00000000-0000-4000-8000-000000000001","timestamp":"2026-12-25T13:58:41.053Z","version":"2.1.337","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_sample01","name":"Glob","input":{}}]}}
{"type":"assistant","isSidechain":false,"sessionId":"00000000-0000-4000-8000-000000000001","timestamp":"2026-12-25T13:58:41.986Z","version":"2.1.337","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_sample02","name":"Read","input":{}}]}}
{"type":"assistant","isSidechain":false,"sessionId":"00000000-0000-4000-8000-000000000001","timestamp":"2026-12-25T13:58:42.797Z","version":"2.1.337","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}
'''
SESSION = "00000000-0000-4000-8000-000000000001"


def call(call_id, tool, at="2026-12-25T10:00:00Z", session=SESSION):
    return {"type": "assistant", "sessionId": session, "timestamp": at,
            "message": {"content": [{"type": "tool_use", "id": call_id, "name": tool, "input": {"command": "secret-arg"}}]}}


def write(path, entries, tail=""):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("".join((e if isinstance(e, str) else json.dumps(e)) + "\n" for e in entries) + tail)
    return path


def test_the_real_sample(tmp_path):
    log = tmp_path / f"{SESSION}.jsonl"
    log.write_text(SAMPLE)
    lines = reader.read_session(log)
    assert [(x["kind"], x.get("tool"), x["cursor"]) for x in lines] == [
        ("row", "Glob", 0), ("row", "Read", 1), ("horizon", None, 0)]
    raw = SAMPLE.encode().split(b"\n")[1]
    assert lines[0]["raw_digest"] == hashlib.sha256(raw).hexdigest()
    assert lines[0]["source"] == f"claude-code.{SESSION}" and lines[0]["task"] == SESSION


def test_nothing_but_ids_times_and_names_is_copied(tmp_path):
    log = write(tmp_path / "s.jsonl", [{"type": "user", "message": {"content": "secret-prompt"}}, call("toolu_a", "Bash")])
    out = json.dumps(reader.read_session(log))
    assert "secret" not in out


def test_subagents_are_their_own_source_and_a_repeated_call_counts_once(tmp_path):
    log = write(tmp_path / f"{SESSION}.jsonl", [call("toolu_a", "Agent"), call("toolu_a", "Agent")])
    write(tmp_path / SESSION / "subagents" / "agent-ab12.jsonl", [call("toolu_b", "Read")])
    rows = [x for x in reader.read_session(log) if x["kind"] == "row"]
    assert [(r["id"], r["record_kind"], r["source"]) for r in rows] == [
        ("toolu_a", "subtask", f"claude-code.{SESSION}"), ("toolu_b", "tool_call", "claude-code.agent-ab12")]
    assert rows[1]["task"] == "agent-ab12" and rows[1]["parent_task"] == SESSION


def test_an_unreadable_line_is_a_declared_gap_and_a_half_written_last_line_is_not(tmp_path):
    broken = {"type": "assistant", "message": {"content": [{"type": "tool_use"}]}}
    log = write(tmp_path / "s.jsonl", ["{not json", broken, call("toolu_a", "Read")], tail='{"type":"assist')
    lines = reader.read_session(log)
    assert [x["kind"] for x in lines] == ["row", "horizon", "gap"]
    assert lines[-1]["reason"] == "2 lines of the session log could not be read"


def test_the_newest_session_of_the_directory_is_the_default(tmp_path, monkeypatch, capsys):
    project = tmp_path / "config" / "projects" / "-work-my-app"
    old = write(project / "old.jsonl", [call("toolu_old", "Read")])
    write(project / "new.jsonl", [call("toolu_new", "Read")])
    import os
    os.utime(old, (1, 1))
    env = {"CLAUDE_CONFIG_DIR": str(tmp_path / "config")}
    assert reader.newest_session(pathlib.Path("/work/my_app"), env).name == "new.jsonl"
    with pytest.raises(SystemExit, match="no Claude Code session log"):
        reader.newest_session(pathlib.Path("/work/other"), env)


def test_a_log_with_no_tool_call_is_an_error_and_writes_nothing(tmp_path):
    log = write(tmp_path / "s.jsonl", [{"type": "something-new"}])
    out = tmp_path / "rows.jsonl"
    with pytest.raises(SystemExit, match="no tool call found"):
        reader.main([str(log), "--out", str(out)])
    assert not out.exists()
