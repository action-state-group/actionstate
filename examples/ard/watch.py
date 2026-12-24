#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""The screen of a testbed role that runs no agent: the witness, the payment rail, the catalog stand-in or the
countersigner (evidencebook-skills#382).

    python watch.py witness|rail|catalog|countersigner [--home DIR] [--once]

Prints what that role saw so far, then each new event as it comes (:mod:`feeds`), until Ctrl-C or ``demo.py reset``,
which stops it like the demo's other processes (it holds ``<home>/.watch-<role>.lock``). The witness's screen gives each
deal's stamp a line and folds each party's routine stamps into one line at the bottom (:func:`feeds.witness_screen`).
``--once`` prints what is there and ends. ``testbed.py up`` opens one Terminal window for each."""
from __future__ import annotations

import argparse
import fcntl
import json
import os
import re
import shutil
import sys
import textwrap
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import feeds  # noqa: E402
from cast import label  # noqa: E402

DEFAULT_HOME = "~/.config/ard-commerce-demo"


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(prog="watch.py", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("role", choices=feeds.ROLES)
    ap.add_argument("--home", default=DEFAULT_HOME)
    ap.add_argument("--once", action="store_true", help="print what the role saw so far and end")
    args = ap.parse_args(argv)
    home = Path(os.environ.get("ARD_HOME", args.home)).expanduser()
    sys.stdout.reconfigure(line_buffering=True)
    print(fit(feeds.heading(args.role)))
    if args.role == "catalog":
        from cast import offered_products

        print("\n".join(fit(x) for x in feeds.catalog_lines(offered_products(), label)))
    print()
    if args.once:
        if feeds.path(home, args.role).is_file():
            events = [json.loads(line) for line in feeds.path(home, args.role).read_text().splitlines()]
            if args.role == "witness":
                deals, routine = feeds.witness_screen(events, label)
                print("\n".join(fit(x) for x in deals + ([""] if deals and routine else []) + routine))
            else:
                for event in events:
                    print(fit(feeds.words(args.role, event, label)))
        return 0
    home.mkdir(parents=True, exist_ok=True, mode=0o700)
    lock = open(home / f".watch-{args.role}.lock", "w")  # held while this runs, so reset finds and stops it
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        print(f"The {args.role}'s screen is already open in another window.")
        return 1
    try:
        if args.role == "witness":
            witness(home, sys.stdout)
        for event in feeds.follow(home, args.role):
            print(fit(feeds.words(args.role, event, label)))
    except KeyboardInterrupt:
        return 0
    return 0


def witness(home: Path, out, poll_s: float = 0.5) -> None:
    """The witness's screen as its feed grows: each deal's stamp line once, as it comes, so the terminal keeps them
    all in its scrollback, and below them each party's folded routine line, written over in place on a terminal (on
    anything else, again each time it changes). A deal stamp's line is printed again when it changes (sent, then
    time-stamped), never because another stamp's line reads the same. Never ends."""
    events: list[dict] = []
    printed: set[tuple[tuple[str, int], str]] = set()  # each stamp's line, by the stamp and how far it got
    footer: list[str] = []
    footer_rows = 0  # the terminal rows the footer took when it was written: a later resize cannot change what is there
    tty = out.isatty()
    for batch in feeds.batches(home, "witness", poll_s):
        events += batch
        deals, routine = feeds.witness_lines(events, label)
        new = [line for line in deals if (line.key, line.state) not in printed]
        if not new and routine == footer:
            continue
        if tty and footer:
            out.write(f"\x1b[{footer_rows}A\x1b[J")  # up over the old footer, and clear to the end of the screen
        for line in new:
            out.write(fit(line.text, out) + "\n")
        printed.update((line.key, line.state) for line in new)
        if tty or routine != footer:
            for line in routine:
                out.write(fit(line, out) + "\n")
        footer, footer_rows = routine, _rows(routine, out)
        out.flush()


#: Lines are wrapped at most this wide, whatever the terminal: a terminal resized, or a tmux window attached from a
#: narrower one, after a line was printed cannot be rewrapped, and 80 columns is the narrowest the RUNBOOK's screens fit.
WRAP_MAX = 80


def _rows(lines: list[str], out=None) -> int:
    """How many terminal rows the lines take, wrapped at the terminal's width now: a word longer than a row (which :func:`fit`
    leaves to the terminal) takes the rows it runs over."""
    width = max(shutil.get_terminal_size().columns, 1)
    return sum(max(1, -(-len(row) // width)) for line in lines for row in fit(line, out).split("\n"))


def fit(line: str, out=None) -> str:
    """The line wrapped at word boundaries to the terminal's width now (a terminal itself breaks a long line mid-word,
    evidencebook-skills#736), the continuation lines indented under the words after a leading ``YYYY-MM-DD HH:MM:SS ZONE  `` time. A word
    longer than the width is left to the terminal; a line that already fits, a blank one and any line going to something
    other than a terminal (``out``, default stdout) come back as they are."""
    out = out or sys.stdout
    width = min(max(shutil.get_terminal_size().columns, 1), WRAP_MAX)
    if not out.isatty() or len(line) <= width:
        return line
    clock = re.match(r"\d{4}-\d\d-\d\d \d\d:\d\d:\d\d \S+ {2}", line)
    indent = " " * (clock.end() if clock else 0)
    if len(indent) >= width // 2:
        indent = ""
    return "\n".join(textwrap.wrap(line, width, subsequent_indent=indent, break_long_words=False, break_on_hyphens=False))


if __name__ == "__main__":
    sys.exit(main())
