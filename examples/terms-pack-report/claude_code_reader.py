#!/usr/bin/env python3
"""Reads a Claude Code session log and writes backfill-source-record/v0 lines, which
`capsulectl book backfill run` imports (plugin/go/BACKFILL.md, "Input").

    claude_code_reader.py [SESSION.jsonl ...] --out rows.jsonl

With no SESSION it reads the newest session of the current directory's project, under
$CLAUDE_CONFIG_DIR (default ~/.claude)/projects/. A session's subagent logs
(<session>/subagents/*.jsonl) are read with it.

One line is written for each tool call: its id, time, tool name and session, and the SHA-256 of
the log line that holds it. No prompt, reply, tool argument or tool output is copied.

Where the format comes from: Claude Code documents where these files are
(https://code.claude.com/docs/en/sessions.md, "Where transcripts are stored") and says the entry
format is internal and changes between versions. This reader was written against the logs of
Claude Code 2.1.337. A line it cannot read is declared as a gap, never skipped in silence, and a
log in which it finds no tool call is an error.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import pathlib
import re
import sys

# Tools that start another agent: their row is a subtask.
SUBTASK_TOOLS = {"Agent", "Task"}
TOKEN = re.compile(r"[^a-z0-9_.-]+")


def project_dir(cwd: pathlib.Path, env=os.environ) -> pathlib.Path:
    base = pathlib.Path(env.get("CLAUDE_CONFIG_DIR") or pathlib.Path.home() / ".claude")
    return base / "projects" / re.sub(r"[^A-Za-z0-9]", "-", str(cwd))


def newest_session(cwd: pathlib.Path, env=os.environ) -> pathlib.Path:
    folder = project_dir(cwd, env)
    logs = sorted(folder.glob("*.jsonl"), key=lambda p: (p.stat().st_mtime, p.name))
    if not logs:
        raise SystemExit(f"no Claude Code session log in {folder}; name one: claude_code_reader.py SESSION.jsonl --out FILE")
    return logs[-1]


def subagent_logs(session: pathlib.Path) -> list[pathlib.Path]:
    return sorted((session.parent / session.stem / "subagents").glob("*.jsonl"))


def source_name(log: pathlib.Path) -> str:
    return ("claude-code." + TOKEN.sub("-", log.stem.lower()))[:64]


def read_log(log: pathlib.Path, parent: str | None = None) -> list[dict]:
    """The lines for one log file: one row per tool call, then its horizon, and a gap if any line was unreadable."""
    source = source_name(log)
    rows, seen, unreadable = [], set(), 0
    for raw in log.read_bytes().split(b"\n")[:-1]:  # what follows the last newline is a line still being written
        if not raw.strip():
            continue
        try:
            entry = json.loads(raw)
            if entry.get("type") != "assistant":
                continue
            calls = [b for b in entry["message"]["content"] if isinstance(b, dict) and b.get("type") == "tool_use"]
            found = [(b["id"], b["name"], entry["timestamp"], entry["sessionId"]) for b in calls]
            if not all(isinstance(v, str) and v for call in found for v in call):
                raise ValueError("a tool call without an id, name, time or session")
        except (ValueError, KeyError, TypeError, AttributeError):
            unreadable += 1
            continue
        for call_id, tool, at, session in found:
            if call_id in seen:
                continue
            seen.add(call_id)
            row = {"kind": "row", "source": source, "cursor": len(rows), "id": call_id, "at": at,
                   "record_kind": "subtask" if tool in SUBTASK_TOOLS else "tool_call", "tool": tool,
                   "tool_call_id": call_id, "task": session, "raw_digest": hashlib.sha256(raw).hexdigest()}
            if parent:
                row["task"], row["parent_task"] = log.stem, parent
            rows.append(row)
    lines = list(rows)
    if rows:
        lines.append({"kind": "horizon", "source": source, "cursor": 0, "at": rows[0]["at"]})
    if unreadable:
        lines.append({"kind": "gap", "source": source,
                      "reason": f"{unreadable} lines of the session log could not be read"})
    return lines


def read_session(session: pathlib.Path) -> list[dict]:
    lines = read_log(session)
    for log in subagent_logs(session):
        lines += read_log(log, parent=session.stem)
    return lines


def main(argv: list[str]) -> None:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("sessions", nargs="*", type=pathlib.Path, help="session logs (default: this directory's newest)")
    ap.add_argument("--out", required=True, type=pathlib.Path)
    a = ap.parse_args(argv)
    sessions = a.sessions or [newest_session(pathlib.Path.cwd())]
    lines = []
    for s in sessions:
        if not s.is_file():
            raise SystemExit(f"{s} is not a file")
        lines += read_session(s)
    calls = sum(x["kind"] == "row" for x in lines)
    if not calls:
        raise SystemExit("no tool call found in " + ", ".join(map(str, sessions)) +
                         ": either the session used no tool, or this Claude Code version writes a log this reader does not know")
    a.out.write_text("".join(json.dumps(x, separators=(",", ":")) + "\n" for x in lines))
    print(f"{calls} tool calls from {', '.join(map(str, sessions))} -> {a.out}")


if __name__ == "__main__":
    main(sys.argv[1:])
