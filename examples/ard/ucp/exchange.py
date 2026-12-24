# SPDX-License-Identifier: Apache-2.0
"""A log of what Maya's agent sent to a seller's UCP endpoint and what came back, as sent and received (not re-queried), so a
presenter can show a step's JSON (``python -m ucp.show steps``, RUNBOOK-UCP "See the UCP payloads").

One JSON line per exchange in ``<ARD_HOME>/maya/ucp-exchanges.jsonl``: the step (``U1`` ARD search, ``U2`` UCP find, ``U4`` buy), the seller, the tool
or page, the request arguments and the response. U1's ARD reads (the registry's ``POST /search``, each seller's ``/.well-known/ard.json``, its signed terms and the catalog entry) are logged by ``ard._fetch`` the same way. The deal key signs the HTTP request outside these arguments, so no key or
secret is here; the AP2 mandate in ``complete_checkout`` is the signed token the seller sees. A reset removes the demo home, and
the log with it. A log that cannot be written never stops the purchase: the log is for the presenter, not the buyer."""
from __future__ import annotations

import json
import os
import uuid
from datetime import datetime
from urllib.parse import urlsplit
from pathlib import Path
from typing import Callable

FILE = "ucp-exchanges.jsonl"


def home() -> Path:
    return Path(os.environ.get("ARD_HOME") or "~/.config/ard-commerce-demo").expanduser()


def path() -> Path:
    return home() / "maya" / FILE


_RUNS: dict[str, str] = {}  # step -> the id of its current run, in this process


def new_run(step: str) -> None:
    """A step starts again: its exchanges from here are one run, apart from an earlier ``find`` or ``buy`` of the same step."""
    _RUNS[step] = uuid.uuid4().hex[:8]


def log(step: str, seller: str, tool: str, request, response) -> None:
    """One exchange, from a caller that is not an endpoint call (the ARD reads of U1). Only Maya's process writes the log."""
    if os.environ.get("ARD_ROLE", "maya") == "maya":
        _append({"step": step, "run": _RUNS.get(step), "seller": seller, "tool": tool, "request": request, "response": response})


def fetched(url: str, body: bytes | None, got: bytes | None, exc: BaseException | None) -> None:
    """One of the buyer's ARD reads (``ard._fetch``), logged as U1. Nothing that goes wrong here may change the read: a response
    too deep for the JSON reader, say, is logged as text and the read goes on."""
    try:
        parts = urlsplit(url)
        method = "POST" if body else "GET"
        sent = {"method": method, "url": url, **({"body": json.loads(body)} if body else {})}
        got_text = None if got is None else got.decode("utf-8", "replace")
        log("U1", parts.netloc, f"{method} {parts.path}", sent,
            {"error": f"{type(exc).__name__}: {exc}"} if exc is not None else body_of(got_text))
    except Exception:  # noqa: BLE001 - the log is the presenter's; the ARD read must not depend on it
        pass


def _append(entry: dict) -> None:
    try:
        p = path()
        p.parent.mkdir(parents=True, exist_ok=True)
        with p.open("a") as f:
            f.write(json.dumps({"at": datetime.now().astimezone().isoformat(timespec="seconds"), **entry}) + "\n")
    except (OSError, ValueError, RecursionError):
        pass  # the presenter's log is not worth a failed order


def body_of(text: str):
    try:
        return json.loads(text)
    except (ValueError, RecursionError):
        return text


def calls(step: str, seller: str, call: Callable[[str, dict], dict], ard_get: Callable[[str], str]):
    """``call`` and ``ard_get`` of one seller's endpoint, each exchange logged under ``step`` as it happens."""
    def logged_call(tool: str, args: dict) -> dict:
        entry = {"step": step, "run": _RUNS.get(step), "seller": seller, "tool": tool, "request": args}
        try:
            got = call(tool, args)
        except BaseException as exc:  # noqa: BLE001 - logged, then raised unchanged
            _append({**entry, "response": {"error": f"{type(exc).__name__}: {exc}"}})
            raise
        _append({**entry, "response": got})
        return got

    def logged_get(page: str) -> str:
        entry = {"step": step, "run": _RUNS.get(step), "seller": seller, "tool": "ard_get", "request": {"path": page}}
        try:
            text = ard_get(page)
        except BaseException as exc:  # noqa: BLE001
            _append({**entry, "response": {"error": f"{type(exc).__name__}: {exc}"}})
            raise
        _append({**entry, "response": body_of(text)})
        return text
    return logged_call, logged_get


def read(step: str | None = None) -> list[dict]:
    """The logged exchanges, oldest first: those of ``step``'s latest run (one ``find``, one ``buy``, one ARD search), or every
    one when ``step`` is None. A line that cannot be read (a write cut short) is skipped."""
    p = path()
    rows: list[dict] = []
    for line in (p.read_text().splitlines() if p.is_file() else []):
        try:
            rows.append(json.loads(line))
        except ValueError:
            continue
    if step is None:
        return rows
    mine = [r for r in rows if r.get("step") == step]
    return [r for r in mine if r.get("run") == mine[-1].get("run")] if mine else []
