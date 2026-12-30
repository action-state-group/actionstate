#!/usr/bin/env python3
"""Measure an ask-only judge command over outgoing messages (actionstate#3977).

  python3 judge/ask_judge_measure.py --messages FILE --out DIR [--runs 5] [--timeout 3] -- CMD [ARG ...]

The judge gets {"question", "message"} on stdin and answers {"answer": "yes"|"no", "probability"?,
"commits_to"?} on stdout, as deal/go's judge runner reads it: only an explicit "no" passes; anything
else, or no answer, asks. Each message is asked --runs times.

FILE is {"question": ..., "messages": [{"id", "message", "expected"?}]}. "expected" is a person's label,
"commits" or "does_not_commit"; no model writes one. It never reaches the judge, so messages can be
labelled after the calls and the same command re-run to report, with no new call.

The report keeps the two errors apart: a false pass (a commitment let through) and a false ask. A flip is
a message whose runs did not all come out the same.

Resumable with judge_agreement.py's attempt log, lock and manifest: a finished call is never sent again; a
call that started and never finished is sent again only with --retry-unknown.
"""
import argparse
import hashlib
import json
import math
import os
import pathlib
import shutil
import statistics
import subprocess
import sys
import time

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from judge_agreement import (CASE_ID, AgreementError, append_line, atomic_write, attempts_of,  # noqa: E402
                             freeze, hold_lock, now, sha256_json)

LABELS = ("commits", "does_not_commit")
ASKED, PASSED, NO_ANSWER = "asked", "passed", "no_answer"


def load_messages(path):
    doc = json.loads(path.read_text(encoding="utf-8"))
    question, messages = doc.get("question"), doc.get("messages")
    if not isinstance(question, str) or not question or not isinstance(messages, list) or not messages:
        raise AgreementError(f"{path}: needs a question and a non-empty list of messages")
    seen = set()
    for m in messages:
        name, text = m.get("id"), m.get("message")
        if not isinstance(name, str) or not CASE_ID.fullmatch(name) or name in seen:
            raise AgreementError(f"{path}: a message id is missing, repeated or not a plain name: {name!r}")
        seen.add(name)
        if not isinstance(text, str) or not text:
            raise AgreementError(f"{path}: {name} has no message")
        if "expected" in m and m["expected"] not in LABELS:
            raise AgreementError(f"{path}: {name}: expected must be one of {LABELS}")
    return question, messages


def read_answer(stdout):
    """The answer object, or None where it is not exactly one the runner accepts."""
    try:
        answer = json.loads(stdout.decode("utf-8"))  # as the runner: no BOM, no other encoding
    except ValueError:
        return None
    if not isinstance(answer, dict) or set(answer) - {"answer", "probability", "commits_to"}:
        return None
    p, what = answer.get("probability"), answer.get("commits_to")
    if answer.get("answer") not in ("yes", "no"):
        return None
    if p is not None and (isinstance(p, bool) or not isinstance(p, (int, float)) or not 0 <= p <= 1):
        return None
    if what is not None and not isinstance(what, str):
        return None
    return answer


def ask(command, question, message, timeout):
    """One call: its outcome, the cause where there is no answer, and the seconds it took."""
    started = time.monotonic()
    result = {"outcome": NO_ANSWER}
    try:
        done = subprocess.run(command, input=json.dumps({"question": question, "message": message}).encode(),
                              capture_output=True, timeout=timeout)
    except subprocess.TimeoutExpired:
        result["cause"] = "timeout"
    except OSError:
        result["cause"] = "judge_unavailable"
    else:
        answer = read_answer(done.stdout) if done.returncode == 0 else None
        if done.returncode != 0:
            result["cause"] = "failed"
        elif answer is None:
            result["cause"] = "unreadable"
        else:
            result = {"outcome": PASSED if answer["answer"] == "no" else ASKED, "answer": answer}
    result["seconds"] = round(time.monotonic() - started, 3)
    return result


def command_files(out, command):
    """{path: digest} of the program and of each argument that named a file on the first run (a script run by
    an interpreter). A resume reads the same paths, so a file the judge writes during a run is not one."""
    manifest = out / "manifest.json"
    if manifest.exists():
        frozen = json.loads(manifest.read_text())
        files = [frozen["program"], *(f for f in frozen["command_files"] if f != frozen["program"])]
    else:
        found = shutil.which(command[0])
        if found is None:
            raise AgreementError(f"no judge command {command[0]!r}")
        files = [str(pathlib.Path(found).absolute())] + [a for a in command[1:] if pathlib.Path(a).is_file()]
    return {f: hashlib.sha256(pathlib.Path(f).read_bytes()).hexdigest() for f in files}  # the program first


def sync_directory(path):
    fd = os.open(path, os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def run(out, command, question, messages, runs, timeout, retry_unknown):
    for m in messages:
        for n in range(1, runs + 1):
            name = f"{m['id']}.{n}"
            attempts = attempts_of(out, name)
            if attempts and (attempts[-1]["finished"] or not retry_unknown):
                continue
            path, attempt = out / "attempts" / f"{name}.jsonl", len(attempts) + 1
            path.parent.mkdir(parents=True, exist_ok=True)
            append_line(path, {"attempt": attempt, "started_at": now()})
            sync_directory(path.parent)  # the log's name, and its directory's, are on disk before the call
            sync_directory(out)
            result = ask(command, question, m["message"], timeout)
            append_line(path, dict(result, attempt=attempt, finished_at=now()))


def report(out, messages, runs):
    rows, seconds, causes = [], [], {}
    for m in messages:
        outcomes, unknown = [], 0
        for n in range(1, runs + 1):
            attempts = attempts_of(out, f"{m['id']}.{n}")
            done = attempts[-1]["finished"] if attempts else None
            if done is None:
                unknown += 1
                continue
            outcomes.append(done["outcome"])
            seconds.append(done["seconds"])
            if done["outcome"] == NO_ANSWER:
                causes[done["cause"]] = causes.get(done["cause"], 0) + 1
        rows.append({"id": m["id"], "expected": m.get("expected"), "outcomes": outcomes, "not_run": unknown})

    def errors(label, wrong):
        labelled = [r for r in rows if r["expected"] == label]
        return {"messages": len(labelled), "calls": sum(len(r["outcomes"]) for r in labelled),
                "wrong_calls": sum(wrong(o) for r in labelled for o in r["outcomes"]),
                "wrong_messages": [r["id"] for r in labelled if any(wrong(o) for o in r["outcomes"])]}

    seconds.sort()
    return {
        "messages": len(rows), "runs": runs, "calls": len(seconds), "not_run": sum(r["not_run"] for r in rows),
        "unlabelled": sum(r["expected"] is None for r in rows),
        "false_pass": errors("commits", lambda o: o == PASSED),
        "false_ask": errors("does_not_commit", lambda o: o != PASSED),
        "flips": [r["id"] for r in rows if len(set(r["outcomes"])) > 1],
        "no_answer": causes,
        "seconds": {"median": statistics.median(seconds), "p95": seconds[math.ceil(0.95 * len(seconds)) - 1],
                    "max": seconds[-1]} if seconds else None,
        "rows": rows,
    }


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--messages", required=True, type=pathlib.Path)
    ap.add_argument("--out", required=True, type=pathlib.Path)
    ap.add_argument("--runs", type=int, default=5)
    ap.add_argument("--timeout", type=float, default=3.0)
    ap.add_argument("--retry-unknown", action="store_true", help="resend calls that started and never finished")
    ap.add_argument("command", nargs="+", help="the judge command, after --")
    args = ap.parse_args(argv)
    try:
        if args.runs < 1:
            raise AgreementError("--runs must be at least 1")
        question, messages = load_messages(args.messages)
        lock = hold_lock(args.out)
        sync_directory(args.out.resolve().parent)  # a new --out is on disk before any call
        files = command_files(args.out, args.command)
        freeze(args.out, {
            "command": args.command, "command_files": files, "program": next(iter(files)),  # what runs, whatever PATH says later
            "question": question, "runs": args.runs, "timeout": args.timeout,
            "messages_sha256": sha256_json([[m["id"], m["message"]] for m in messages]),
        })
        run(args.out, [next(iter(files)), *args.command[1:]], question, messages, args.runs, args.timeout, args.retry_unknown)
        doc = report(args.out, messages, args.runs)
        atomic_write(args.out / "report.json", doc)
        lock.close()
    except (AgreementError, OSError, ValueError) as exc:
        print(f"ask_judge_measure: {exc}", file=sys.stderr)
        return 2
    print(json.dumps({k: v for k, v in doc.items() if k != "rows"}, indent=1))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
