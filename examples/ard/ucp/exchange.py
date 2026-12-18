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
import time
from pathlib import Path
from typing import Callable

FILE = "ucp-exchanges.jsonl"


def home() -> Path:
    return Path(os.environ.get("ARD_HOME") or "~/.config/ard-commerce-demo").expanduser()


def path() -> Path:
    return home() / "maya" / FILE


def log(step: str, seller: str, tool: str, request, response) -> None:
    """One exchange, from a caller that is not an endpoint call (the ARD reads of U1). Only Maya's process writes the log."""
    if os.environ.get("ARD_ROLE", "maya") == "maya":
        _append({"step": step, "seller": seller, "tool": tool, "request": request, "response": response})


def _append(entry: dict) -> None:
    try:
        p = path()
        p.parent.mkdir(parents=True, exist_ok=True)
        with p.open("a") as f:
            f.write(json.dumps({"at": time.strftime("%Y-%m-%dT%H:%M:%S"), **entry}) + "\n")
    except OSError:
        pass  # the presenter's log is not worth a failed order


def body(text: str):
    try:
        return json.loads(text)
    except ValueError:
        return text


def calls(step: str, seller: str, call: Callable[[str, dict], dict], ard_get: Callable[[str], str]):
    """``call`` and ``ard_get`` of one seller's endpoint, each exchange logged under ``step`` as it happens."""
    def logged_call(tool: str, args: dict) -> dict:
        entry = {"step": step, "seller": seller, "tool": tool, "request": args}
        try:
            got = call(tool, args)
        except BaseException as exc:  # noqa: BLE001 - logged, then raised unchanged
            _append({**entry, "response": {"error": f"{type(exc).__name__}: {exc}"}})
            raise
        _append({**entry, "response": got})
        return got

    def logged_get(page: str) -> str:
        entry = {"step": step, "seller": seller, "tool": "ard_get", "request": {"path": page}}
        try:
            text = ard_get(page)
        except BaseException as exc:  # noqa: BLE001
            _append({**entry, "response": {"error": f"{type(exc).__name__}: {exc}"}})
            raise
        _append({**entry, "response": body(text)})
        return text
    return logged_call, logged_get


def read(step: str | None = None) -> list[dict]:
    """The logged exchanges, oldest first: all of ``step``'s latest run (the last ``U2`` or ``U4`` exchanges after the previous
    other step), or every one when ``step`` is None."""
    p = path()
    rows = [json.loads(line) for line in p.read_text().splitlines() if line.strip()] if p.is_file() else []
    if step is None:
        return rows
    out: list[dict] = []
    for r in reversed(rows):
        if r["step"] == step:
            out.append(r)
        elif out:
            break
    return out[::-1]
