# SPDX-License-Identifier: Apache-2.0
"""The environment the demo's commands need, for ``demo.py`` and ``goose/open-windows.py``: the help text's
"Environment" section and, before a command starts, one message naming every missing variable with the export line
that sets it, instead of a traceback from deep inside the demo. It imports nothing of the demo's own."""
from __future__ import annotations

import os
import shutil
from dataclasses import dataclass
from pathlib import Path

import _paths
import folders


#: How to install ln-pay-local at the commit the runbook pins (its "Real rail, once" step), never an unpinned build.
LN_PAY_LOCAL_COMMIT = "4b936bb164d7dcea4db37075ad336d4a9f2ec102"
LN_PAY_LOCAL_INSTALL = ("([ -d $HOME/ard-demo/ln-pay-local ] || git clone -q https://github.com/action-state-group/ln-pay-local "
                        "$HOME/ard-demo/ln-pay-local) && "
                        f"git -C $HOME/ard-demo/ln-pay-local fetch -q origin {LN_PAY_LOCAL_COMMIT} && "
                        f"git -C $HOME/ard-demo/ln-pay-local checkout -q {LN_PAY_LOCAL_COMMIT} && "
                        "cargo install --path $HOME/ard-demo/ln-pay-local --locked")


@dataclass(frozen=True)
class Var:
    name: str
    what: str
    example: str
    needed_by: tuple[str, ...]  # "seed", "run", "windows"; with "local" only on the local rail; () when optional
    check: str = ""  # "checkout", "program" or "dir": what a set value must be


VARS = (
    Var("ARD_EVIDENCEBOOK", "the evidencebook checkout at the pinned commit (the Goose reference on capsulectl-deal)",
        "/path/to/evidencebook", ("seed", "run", "windows"), "checkout"),
    Var("CAPSULECTL_DEAL", "the capsulectl-deal binary built from that checkout: every deal record is its",
        "/path/to/capsulectl-deal", ("seed", "run", "windows"), "program"),
    Var("CAPSULE_ENGINE", "the capsule-engine binary (setup.sh installs it from the capsulectl release into ~/ard-demo/bin; --main builds it from engine/go of the evidencebook checkout)",
        "/path/to/capsule-engine", ("seed", "run", "windows"), "program"),
    Var("CAPSULECTL_ACTIONSTATE", "the capsulectl-actionstate launcher, the public rules check a buyer's spending limit runs through "
        "(setup.sh installs it from the capsulectl release into ~/ard-demo/bin; --main builds it with the plugins). Needed only "
        "when a spending limit is set", "/path/to/capsulectl-actionstate", (), "program"),
    Var("ARD_WALLET_BUYER", "the buyer's wallet directory (ln-pay-local init --wallet <dir>; fund it)",
        "/path/to/buyer-wallet", ("local",), "dir"),
    Var("ARD_WALLET_SELLER", "the sellers' wallet directory (ln-pay-local init --wallet <dir>)",
        "/path/to/seller-wallet", ("local",), "dir"),
    Var("ARD_PAY_LOCAL", "the ln-pay-local binary, if it is not on the PATH", "/path/to/ln-pay-local", (), "program"),
    Var("CAPSULECTL", "capsule-cli's own capsulectl, if it is not on the PATH (the set-up installs it there): the "
        "countersign upgrade after deal 2 sends its request with it", "/path/to/capsulectl", (), "program"),
    Var("ARD_HOME", "the demo home (default ~/.config/ard-commerce-demo)", "~/.config/ard-commerce-demo", ()),
    Var("ARD_WITNESS", "off keeps the History cards unwitnessed (no network); local sends each checkpoint to the "
        "witness ARD_WITNESS_URL and ARD_WITNESS_KEY name (testbed.py starts one on this Mac and sets all three); by "
        "default each checkpoint goes to Action State's hosted witness, witness.agentactioncapsule.org, which receives "
        "hashes only", "off", ()),
    Var("ARD_OPEN_PAGES", "1 opens the card and receipt pages in the browser when an agent asks for one. open-windows.py "
        "sets it in the Goose Desktop windows it opens, unless this is 0; nothing else sets it (#465)", "0", ()),
    Var("ARD_EVENTS_WAKE", "EXPERIMENTAL, off by default: 1 makes each window's MCP server offer the MCP Events extension "
        "(poll delivery of one event, evidence_request.arrived, a pointer only). No Goose build subscribes to it yet, so "
        "the window's own loop still answers (#1199)", "0", ()),
)


#: What the help of a script that does not run a command calls that command.
ELSEWHERE = {"seed": "demo.py seed", "run": "demo.py run", "windows": "goose/open-windows.py (the Goose windows)"}


def _needs(var: Var, command: str, rail: str) -> bool:
    if "local" in var.needed_by:
        return rail == "local" and command in ("run", "windows")
    return command in var.needed_by


def _bad(var: Var, value: str) -> str | None:
    """Why a set value cannot work, or None. The value is read as the demo reads it, with no ``~`` expansion (a quoted
    ``~`` reaches the demo as it is)."""
    path = Path(value)
    if var.check == "checkout" and not _paths.is_checkout(path):
        return f"{var.name}={value} is not an evidencebook checkout with the Goose reference on capsulectl-deal (no python/examples/goose/ctl.py)"
    if var.check == "program" and not (path.is_file() and os.access(path, os.X_OK)):
        return f"{var.name}={value} is not an executable file"
    if var.check == "dir" and not path.is_dir():
        return f"{var.name}={value} is not a directory"
    return None


def problems(command: str | None, rail: str = "fake") -> tuple[list[Var], list[str]]:
    """``(missing, wrong)`` for ``command`` (``seed``, ``run``, ``reset`` or ``windows``) on ``rail``."""
    missing, wrong = [], []
    for var in VARS:
        value = os.environ.get(var.name)
        if command is None:
            continue
        if var.name == "ARD_PAY_LOCAL":  # optional, but a set one must be a program on the local rail
            if rail == "local" and command in ("run", "windows") and value and (why := _bad(var, value)):
                wrong.append(why)
            continue
        if not _needs(var, command, rail):
            continue
        if not value:
            missing.append(var)
        elif why := _bad(var, value):
            wrong.append(why)
    if rail == "local" and command in ("run", "windows") and not os.environ.get("ARD_PAY_LOCAL") \
            and not shutil.which("ln-pay-local"):
        wrong.append(f"ln-pay-local is not on the PATH: install it at the pinned commit ({folders.shown(LN_PAY_LOCAL_INSTALL)}), "
                     "or set ARD_PAY_LOCAL to the binary")
    return missing, wrong


def message(command: str, rail: str = "fake", as_command: str | None = None) -> str | None:
    """One message for what ``command`` lacks (checked as ``as_command`` when given), with the export line to copy;
    None when nothing is missing."""
    missing, wrong = problems(as_command or command, rail)
    if not missing and not wrong:
        return None
    lines = []
    if missing:
        lines.append(f"{command} needs these environment variables, which are not set: "
                     + ", ".join(v.name for v in missing) + ".")
        lines += [f"  {v.name}: {folders.shown(v.what)}" for v in missing]
        lines.append("Set them (put your own paths in), then run again:")
        lines.append("  export " + " ".join(f"{v.name}={v.example}" for v in missing))
    lines += wrong
    return "\n".join(lines)


def help_text(commands: dict[str, str]) -> str:
    """The "Environment" section of a help message; ``commands`` maps a command to what it is called in the text."""
    out = ["Environment:"]
    for var in VARS:
        if var.needed_by == ():
            need = "optional"
        elif "local" in var.needed_by:
            need = "needed by " + " and ".join(commands[c] for c in ("run", "windows") if c in commands) + " with --rail local"
        elif here := [commands[c] for c in var.needed_by if c in commands]:
            need = "needed by " + ", ".join(here)
        else:
            need = "not needed here; needed by " + ", ".join(ELSEWHERE[c] for c in var.needed_by)
        out.append(f"  {var.name:<17} {folders.shown(var.what)}; {need}")
    # Every variable the table lists as needed, here or by another script, so one export line serves both scripts.
    core = [v for v in VARS if v.needed_by and "local" not in v.needed_by]
    local = [v for v in VARS if "local" in v.needed_by]
    out.append("")
    out.append("Set them (put your own paths in):")
    out.append("  export " + " ".join(f"{v.name}={v.example}" for v in core))
    out.append("  export " + " ".join(f"{v.name}={v.example}" for v in local) + "   # --rail local only")
    if "reset" in commands:
        out.append(f"{commands['reset']} needs none of them.")
    return "\n".join(out)
