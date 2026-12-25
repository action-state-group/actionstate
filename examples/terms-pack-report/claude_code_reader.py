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
import datetime as dt
import hashlib
import json
import os
import pathlib
import re
import sys
import tempfile

# Lines of another type that repeat a call for the model request they record, so they are not calls of their own.
REQUEST_RECORDS = {"api-request-blob"}
# Tools that start another agent: their row is a subtask.
SUBTASK_TOOLS = {"Agent", "Task"}
TOKEN = re.compile(r"[^a-z0-9_.-]+")
# What capsulectl accepts as an identifier; a value outside it would refuse the whole file.
IDENTIFIER = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}")
CARD_SHAPE = re.compile(r"\d(?:[ -]?\d){12,18}")
DIGITS_AS_LETTERS = str.maketrans("0123456789", "ghijklmnop")
RFC3339 = re.compile(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)")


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
    """The session's subagent logs; OSError when the folder is there and cannot be listed."""
    try:
        with os.scandir(session.parent / session.stem / "subagents") as entries:
            return sorted(pathlib.Path(e.path) for e in entries if e.name.endswith(".jsonl"))
    except FileNotFoundError:
        return []


def identifier(value: object) -> str:
    """value as an identifier capsulectl accepts. It refuses the shape of a card number (13 or more digits, spaces and
    hyphens allowed), which some session ids have by chance: such a value is written as its SHA-256 in letters only,
    the same from pass to pass and different for different values."""
    if not (isinstance(value, str) and IDENTIFIER.fullmatch(value)):
        raise ValueError("not an identifier")
    if CARD_SHAPE.search(value) or value.startswith("h-"):  # "h-" is the encoding's own, so no value passes as one
        return "h-" + hashlib.sha256(value.encode()).hexdigest().translate(DIGITS_AS_LETTERS)
    return value


def holds_a_call(entry: dict) -> bool:
    content = (entry.get("message") or {}).get("content")
    return any(isinstance(b, dict) and b.get("type") == "tool_use"
               for b in (content if isinstance(content, list) else [content]))


def identifier_or_hash(name: str) -> str:
    """identifier(name) for a file's name, which is this reader's to choose when it is not one."""
    try:
        return identifier(name)
    except ValueError:
        return identifier(hashlib.sha256(name.encode()).hexdigest()[:32])


def calls_of(entry: dict) -> list[tuple[str, str, str, str]]:
    """(id, tool, time, session) of each tool call in an assistant line; ValueError when the line is not one."""
    content = entry["message"]["content"]
    if isinstance(content, str):
        return []
    if not (isinstance(content, list) and all(isinstance(b, dict) and isinstance(b.get("type"), str) for b in content)):
        raise ValueError("an assistant line of another shape")
    found = []
    for b in content:
        if b["type"] != "tool_use":
            continue
        at = entry["timestamp"]
        if not (isinstance(at, str) and RFC3339.fullmatch(at)):
            raise ValueError("not an RFC 3339 time")
        dt.datetime.fromisoformat(at[:19])
        found.append((identifier(b["id"]), identifier(b["name"]), at, identifier(entry["sessionId"])))
    return found


def read_log(log: pathlib.Path, parent: str | None = None) -> list[dict]:
    """The lines for one log file: one row per tool call, then its horizon, and a gap for what could not be read.

    A source is named for the session the log's own lines give, not for the file: a copy read again under another
    name adds nothing twice."""
    calls, seen, unreadable, sessions, reason = [], set(), 0, [], None
    try:
        data = log.read_bytes()
    except OSError:
        data, reason = b"", "a session log could not be opened"
    for raw in data.split(b"\n"):  # a last line cut off mid-write does not parse, and is declared like any other
        if not raw.strip():
            continue
        try:
            entry = json.loads(raw)
            if not isinstance(entry.get("type"), str):
                raise ValueError("a line with no type")
            if entry["type"] != "assistant":
                if entry["type"] not in REQUEST_RECORDS and holds_a_call(entry):
                    raise ValueError("a tool call on a line of a type this reader does not know")
                continue
            found = calls_of(entry)
            sessions.append(identifier(entry["sessionId"]))
        except (ValueError, KeyError, TypeError, AttributeError):
            unreadable += 1
            continue
        for call_id, tool, at, _ in found:
            if call_id not in seen:
                seen.add(call_id)
                calls.append((call_id, tool, at, hashlib.sha256(raw).hexdigest()))
    session = sessions[0] if sessions else (parent or identifier_or_hash(log.stem))
    name = session if parent is None else hashlib.sha256(f"{parent}/{log.stem}".encode()).hexdigest()[:32]
    source = ("claude-code." + TOKEN.sub("-", name.lower()))[:64]
    lines = []
    for cursor, (call_id, tool, at, digest) in enumerate(calls):
        row = {"kind": "row", "source": source, "cursor": cursor, "id": call_id, "at": at,
               "record_kind": "subtask" if tool in SUBTASK_TOOLS else "tool_call", "tool": tool,
               "tool_call_id": call_id, "task": session, "raw_digest": digest}
        if parent:
            row["task"], row["parent_task"] = identifier_or_hash(log.stem), parent
        lines.append(row)
    if lines:
        lines.append({"kind": "horizon", "source": source, "cursor": 0, "at": lines[0]["at"]})
    if unreadable:
        reason = f"{unreadable} lines of the session log could not be read"
    elif not sessions and not reason:
        reason = "a session log held no reply of the agent that could be read"
    if reason:
        lines.append({"kind": "gap", "source": source, "reason": reason})
    return lines


def read_session(session: pathlib.Path) -> list[dict]:
    lines = read_log(session)
    parent = next((x["task"] for x in lines if x["kind"] == "row"), identifier_or_hash(session.stem))
    try:
        logs = subagent_logs(session)
    except OSError:
        return lines + [{"kind": "gap", "source": "claude-code.subagents",
                         "reason": "the folder of subagent logs could not be listed"}]
    for log in logs:
        lines += read_log(log, parent=parent)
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
    out = a.out.resolve()
    for log in sessions:
        # the session's own log, or anything in its subagents folder (which need not be listable to know that)
        if (a.out.exists() and a.out.samefile(log)) or (log.parent / log.stem / "subagents").resolve() in out.parents:
            raise SystemExit(f"{a.out} is one of the session logs; name another --out")
    # written beside --out and moved over it: whatever --out was linked to keeps its own bytes
    fd, temp = tempfile.mkstemp(dir=a.out.parent, suffix=".tmp")
    try:
        with os.fdopen(fd, "w") as f:
            f.write("".join(json.dumps(x, separators=(",", ":")) + "\n" for x in lines))
        os.replace(temp, a.out)
    finally:
        pathlib.Path(temp).unlink(missing_ok=True)  # already moved, unless writing or moving failed
    print(f"{calls} tool calls from {', '.join(map(str, sessions))} -> {a.out}")


if __name__ == "__main__":
    main(sys.argv[1:])
