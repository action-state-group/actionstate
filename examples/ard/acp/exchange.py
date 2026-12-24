# SPDX-License-Identifier: Apache-2.0
"""A log of what Maya's agent sent to a seller's ACP session tools and what came back, as sent and received (``python -m acp.show steps``,
RUNBOOK-ACP "See the ACP payloads"), in the shape of :mod:`ucp.exchange`'s but in a file of its own, ``<ARD_HOME>/maya/acp-exchanges.jsonl``,
so the UCP run's ``ucp.show steps`` reads nothing of it. Steps: ``A2`` find, ``A4`` buy, ``A5`` order status. A log that cannot be written
never stops the purchase."""
from __future__ import annotations

import json
import uuid
from datetime import datetime
from pathlib import Path
from typing import Callable

from ucp.exchange import body_of, home

FILE = "acp-exchanges.jsonl"
_RUNS: dict[str, str] = {}  # step -> the id of its current run, in this process


def path() -> Path:
    return home() / "maya" / FILE


def new_run(step: str) -> None:
    """A step starts again: its exchanges from here are one run, apart from an earlier one of the same step."""
    _RUNS[step] = uuid.uuid4().hex[:8]


def _append(entry: dict) -> None:
    try:
        p = path()
        p.parent.mkdir(parents=True, exist_ok=True)
        with p.open("a") as f:
            f.write(json.dumps({"at": datetime.now().astimezone().isoformat(timespec="seconds"), **entry}) + "\n")
    except (OSError, ValueError, RecursionError):
        pass  # the presenter's log is not worth a failed order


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
    """The logged exchanges, oldest first: those of ``step``'s latest run, or every one when ``step`` is None. A line that cannot be read is skipped."""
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
