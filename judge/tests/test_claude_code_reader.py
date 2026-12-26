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
SAMPLE = r'''{"type":"queue-operation","operation":"enqueue","timestamp":"2026-12-25T13:58:40.318Z","sessionId":"0f3a9c1e-7b2d-4e8a-9d41-c5a2b7e6f0a1"}
{"type":"assistant","isSidechain":false,"sessionId":"0f3a9c1e-7b2d-4e8a-9d41-c5a2b7e6f0a1","timestamp":"2026-12-25T13:58:41.053Z","version":"2.1.337","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_sample01","name":"Glob","input":{}}]}}
{"type":"assistant","isSidechain":false,"sessionId":"0f3a9c1e-7b2d-4e8a-9d41-c5a2b7e6f0a1","timestamp":"2026-12-25T13:58:41.986Z","version":"2.1.337","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_sample02","name":"Read","input":{}}]}}
{"type":"assistant","isSidechain":false,"sessionId":"0f3a9c1e-7b2d-4e8a-9d41-c5a2b7e6f0a1","timestamp":"2026-12-25T13:58:42.797Z","version":"2.1.337","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}
'''
SESSION = "0f3a9c1e-7b2d-4e8a-9d41-c5a2b7e6f0a1"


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
    assert [(r["id"], r["record_kind"]) for r in rows] == [("toolu_a", "subtask"), ("toolu_b", "tool_call")]
    assert rows[1]["task"] == "agent-ab12" and rows[1]["parent_task"] == SESSION
    assert rows[0]["source"] == f"claude-code.{SESSION}" != rows[1]["source"]


def test_a_source_is_the_sessions_not_the_files_and_a_grown_log_keeps_its_rows(tmp_path):
    first = reader.read_session(write(tmp_path / "a.jsonl", [call("toolu_a", "Read")]))
    grown = reader.read_session(write(tmp_path / "copy.jsonl", [call("toolu_a", "Read"), call("toolu_b", "Read")]))
    assert grown[0] == first[0] and grown[1]["cursor"] == 1
    # two sessions' subagents of the same file name are two sources
    other = "0f3a9c1e-7b2d-4e8a-9d41-c5a2b7e6f0a2"
    sources = set()
    for n, session in enumerate((SESSION, other)):
        log = write(tmp_path / f"s{n}.jsonl", [call(f"toolu_{n}", "Agent", session=session)])
        write(tmp_path / f"s{n}" / "subagents" / "agent-1.jsonl", [call(f"toolu_sub{n}", "Read", session=session)])
        sources.add(reader.read_session(log)[-2]["source"])
    assert len(sources) == 2


@pytest.mark.parametrize("bad", [
    "{not json",
    '{"type":"assist',
    {"type": "assistant", "message": {"content": [{"type": "tool_use"}]}},
    {"type": "assistant", "sessionId": SESSION, "message": {"content": {"type": "tool_use"}}},
    call("toolu_x", "Read", at="yesterday"),
    call("toolu_x", "Read", at="2026-13-45T10:00:00Z"),
    call("toolu_x", "Read", at="2026-12-25T10:00:00+99:99"),
    {"sessionId": SESSION, "message": {"content": []}},
    {"type": "reply", "sessionId": SESSION, "message": {"content": [{"type": "tool_use"}]}},
    {"type": "reply", "sessionId": SESSION, "message": {"content": {"type": "tool_use"}}},
    call("a@example.com", "Read"),
])
def test_what_cannot_be_read_is_a_declared_gap(tmp_path, bad):
    log = write(tmp_path / "s.jsonl", [call("toolu_a", "Read"), bad])
    lines = reader.read_session(log)
    assert [x["kind"] for x in lines] == ["row", "horizon", "gap"]
    assert lines[-1]["reason"] == "1 lines of the session log could not be read"


def test_an_id_with_the_shape_of_a_card_number_is_written_without_digits(tmp_path):
    ids = [f"12345678-9012-4123-8123-abcdefabcde{n}" for n in "ab"]
    tasks = [reader.read_session(write(tmp_path / f"{n}.jsonl", [call("toolu_a", "Read", session=i)]))[0]["task"]
             for n, i in enumerate(ids)]
    assert tasks[0] != tasks[1] and all(not reader.CARD_SHAPE.search(t) for t in tasks)
    # a value that looks like another's encoding stays apart from it
    a = "toolu_0000000000000"
    assert len({a, reader.identifier(a), reader.identifier(reader.identifier(a)), "toolu_ggggggggggggg"}) == 4


def test_a_complete_last_line_without_a_newline_is_read(tmp_path):
    log = tmp_path / "s.jsonl"
    log.write_text(json.dumps(call("toolu_a", "Read")))
    assert [x["kind"] for x in reader.read_session(log)] == ["row", "horizon"]


def test_a_subagent_log_that_cannot_be_read_or_understood_is_a_gap(tmp_path):
    log = write(tmp_path / "s.jsonl", [call("toolu_a", "Agent")])
    (tmp_path / "s" / "subagents" / "agent-dir.jsonl").mkdir(parents=True)  # opening it fails
    write(tmp_path / "s" / "subagents" / "agent-new.jsonl", [{"type": "something-new"}])
    gaps = sorted(x["reason"] for x in reader.read_session(log) if x["kind"] == "gap")
    assert gaps == ["a session log could not be opened", "a session log held no reply of the agent that could be read"]


def test_a_request_record_that_repeats_a_call_is_not_a_gap(tmp_path):
    repeat = {"type": "api-request-blob", "message": {"content": [{"type": "tool_use"}]}}
    log = write(tmp_path / "s.jsonl", [call("toolu_a", "Read"), repeat])
    assert [x["kind"] for x in reader.read_session(log)] == ["row", "horizon"]


def test_an_unlistable_subagents_folder_is_a_gap_also_over_an_existing_out(tmp_path, monkeypatch):
    log = write(tmp_path / "s.jsonl", [call("toolu_a", "Read")])

    def refused(_):
        raise PermissionError("no")

    monkeypatch.setattr(reader, "subagent_logs", refused)
    out = write(tmp_path / "rows.jsonl", ["old"])
    reader.main([str(log), "--out", str(out)])
    assert '"kind":"gap"' in out.read_text()


def test_a_session_log_is_never_overwritten(tmp_path):
    log = write(tmp_path / "s.jsonl", [call("toolu_a", "Read")])
    before = log.read_bytes()
    (tmp_path / "alias.jsonl").symlink_to(log)
    sub = write(tmp_path / "s" / "subagents" / "agent-1.jsonl", [call("toolu_b", "Read")])
    for out in (log, tmp_path / "alias.jsonl", sub):
        with pytest.raises(SystemExit, match="one of the session logs"):
            reader.main([str(log), "--out", str(out)])
    assert log.read_bytes() == before
    # a hard link to a log, outside the folder, is replaced as a name and the log keeps its bytes
    (tmp_path / "link.jsonl").hardlink_to(sub)
    kept = sub.read_bytes()
    reader.main([str(log), "--out", str(tmp_path / "link.jsonl")])
    assert sub.read_bytes() == kept and '"kind":"row"' in (tmp_path / "link.jsonl").read_text()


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


def test_a_failed_write_leaves_no_file_behind(tmp_path):
    log = write(tmp_path / "logs" / "s.jsonl", [call("toolu_a", "Read")])
    out = tmp_path / "work" / "a-folder"
    out.mkdir(parents=True)
    with pytest.raises(OSError):
        reader.main([str(log), "--out", str(out)])
    assert [p.name for p in out.parent.iterdir()] == ["a-folder"]
