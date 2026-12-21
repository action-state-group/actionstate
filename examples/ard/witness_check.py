#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check that Action State's witness takes a real stamp (evidencebook-skills#359).

A witness whose home page answers can still refuse or drop every stamp (Steven's run at 2fa6abe: "Its home page answered
in 0.15 s all night, but stamps timed out or were refused"). So this check makes a real stamp and waits for the
witness's receipt:

1. A throwaway capsulectl-deal profile in a new temporary folder (``deal init``, which names Action State's hosted
   witness, capsulectl's default). Its log id is random per ``deal init`` (evidencebook
   ``deal/go/internal/deal/deal.go``), so the check never touches a person's or a demo deal's log and cannot advance
   or fork one. The folder is deleted afterwards.
2. On-demand stamps (``deal tick --now``) for up to :data:`WAIT_S` seconds, until one tick reports a checkpoint
   ``delivered``: the witness answered it with a receipt capsulectl checked. Each tick gets the time left as its
   ``--deliver-for`` budget (the default 5 s would end a slower witness's request first), and none starts with under
   :data:`MIN_TRY_S` left.
3. A refusal (any answered 4xx but 403: capsulectl records a 409 as sent once more and others as ``permanent``, read from the
   pending row's ``permanent`` and ``http_status`` fields, never its words;
   capsule-cli ``cli/checkpoint.go``) fails at once; a witness not reached, timing out or answering 403 or 5xx fails once the wait
   is over. Each failure is one plain line; capsulectl's own output goes to a log file, never to the screen.

What one check writes to the witness: the checkpoints of one new, empty log (hashes, a size and a time, never content).

    python examples/ard/witness_check.py      # exit 0 when the witness took the stamp, 1 when not

It needs ``ARD_EVIDENCEBOOK`` (the Goose reference's ``Ctl``) and ``CAPSULECTL_DEAL``, as the demo does. With
``ARD_WITNESS=off`` the demo names no witness, so there is nothing to check and it says so."""
from __future__ import annotations

import os
import re
import shutil
import subprocess
import sys
import tempfile
import time
from dataclasses import dataclass
from pathlib import Path
from typing import Callable

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import _paths  # noqa: E402

#: How long the check waits for the witness to take a stamp. A well witness takes one in 3 to 6 s (party.STAMP_TRY_S);
#: under load it took 13 to 46 s (evidencebook-skills#370), and a slow witness that does take stamps should not stop
#: the set-up. capsulectl ends one witness request after 30 s, so this leaves room for a second try.
WAIT_S = 60
#: capsulectl starts no witness request with under 2 s of its budget left (capsule-cli ``witnessBudgetFloor``), and a
#: ``--deliver-for`` of 0 means no limit, so no tick is run with less than this left.
MIN_TRY_S = 2
#: The witness's name in what a person reads (party.WITNESS_NAME, kept here so the check needs none of the demo's
#: heavier modules).
WITNESS_NAME = "Action State's witness"
PROFILE = "ard-witness-check"
#: How long the plugin's ``--version`` may take; the line is printed without it when it does not answer.
_VERSION_TIMEOUT_S = 10


@dataclass
class Result:
    ok: bool
    line: str


def _short(version: str) -> str:
    """``capsulectl-deal v0.1.15`` (what ``--version`` prints) as ``v0.1.15``: the line already says capsulectl-deal."""
    return version.removeprefix("capsulectl-deal").strip()


def classify(tick: dict, version: str = "") -> Result | None:
    """What one ``deal tick --now`` result says about the witness: taken, refused for good, or ``None`` (not yet: try
    again while the wait lasts)."""
    # A refusal first: a tick can deliver an older checkpoint and have the witness refuse the newer one for good, which
    # is the failure this check is for (capsulectl keeps each row's result, evidencebook deal_cadence.go). A 409 counts
    # at once although capsulectl sends it once more a minute later (capsule-cli 052a8a6 ``cli/checkpoint.go``): the
    # probe's log is new, so the witness has no earlier checkpoint of it that the stamp could fail to continue.
    for p in tick.get("pending") or []:
        # the row's own fields, not its text: `permanent` (capsulectl never sends it again) and `http_status` (0: no HTTP
        # answer; evidencebook#1242, capsulectl-deal v0.1.15 on). A witness_error row with no `http_status` is from a
        # capsulectl-deal that predates the fields: it cannot be told from a 409, so it fails at once rather than pass
        status = p.get("http_status")
        known = isinstance(status, int) and not isinstance(status, bool)  # a number, as v0.1.15 on writes it
        if p.get("reason") == "witness_error" and (p.get("permanent") is True or status == 409 or not known):
            if not known:  # a capsulectl-deal older than v0.1.15, or a status that is no number: it cannot say what the witness answered
                # Sherlock's wording (Bots Buzz e3156b6b): before v0.1.16 capsulectl-deal cannot check the public witness's receipts (#2100)
                return Result(False, f"{WITNESS_NAME} did not complete a test stamp, and this capsulectl-deal" + (f" ({_short(version)})" if version else "")
                              + " did not say why. Update capsulectl-deal to v0.1.16 or later and run the check again.")
            if status == 0:
                # Status 0 is no HTTP answer capsulectl could use: not reached, or a receipt that came back and failed
                # its check (deal_cadence.go; evidencebook#2100: the public witness signs receipts under COSE alg -19,
                # which capsulectl-deal before v0.1.16 does not accept: it runs the receipt check, built on checkpointed-local-log go v0.6.0). The witness did not necessarily refuse.
                return Result(False, f"{WITNESS_NAME} did not complete a test stamp: capsulectl got no answer it could "
                              "use (no HTTP status). The witness's home page may still load, but the demo's records "
                              "would not be time-stamped." + (f" ({version})" if version else ""))
            code = status
            return Result(False, f"{WITNESS_NAME} answered but refused a test stamp"
                          + (f" (HTTP {code})" if code else "")
                          + ". Its home page may still load, but the demo's records would not be time-stamped.")
    if tick.get("delivered"):
        return Result(True, f"{WITNESS_NAME} took a test stamp.")
    return None


def last_reason(tick: dict, wait_s: float = WAIT_S) -> str:
    """The plain line for a wait that ended without a stamp taken, from the last tick's pending rows."""
    rows = tick.get("pending") or []
    reasons = {p.get("reason") for p in rows}
    if "network_consent_needed" in reasons:
        return f"{WITNESS_NAME} could not be reached: check this Mac's network."
    if "witness_timeout" in reasons:
        return f"{WITNESS_NAME} did not answer a test stamp within {round(wait_s)} seconds."
    for row in rows:  # every row, not one per reason: a later row of the same reason must not hide an earlier status
        code = row.get("http_status")
        if row.get("reason") in ("witness_error", "refused") and isinstance(code, int) and not isinstance(code, bool) and code:
            return f"{WITNESS_NAME} answered a test stamp with an error (HTTP {code})."
    return f"{WITNESS_NAME} took no test stamp."


def _version(binary: str | None) -> str:
    """What the line names when the plugin that stamped is named, e.g. ``capsulectl-deal v0.1.15``: the plugin carries
    the receipt check, so its version tells a helper whether it predates v0.1.16's alg -19 support (evidencebook#2100). Empty
    when it cannot be read."""
    try:
        out = subprocess.run([binary or "capsulectl-deal", "--version"], capture_output=True, text=True, timeout=_VERSION_TIMEOUT_S,
                             check=False).stdout.strip()
    except (OSError, subprocess.SubprocessError):
        return ""
    m = re.match(r"(\S+ v\d+\.\d+\.\d+\S*)", out)
    return m.group(1) if m else ""


def check(say: Callable[[str], None] = print, log: Path | None = None, endpoint: str = "",
          wait_s: float = WAIT_S) -> Result:
    """Make a real stamp on a throwaway log and wait for the witness to take it. ``endpoint`` (tests only) points the
    throwaway profile at another witness; ``log`` collects capsulectl's own output."""
    if os.environ.get("ARD_WITNESS", "public") == "off":
        return Result(True, "ARD_WITNESS=off: this run names no witness, so there is none to check.")
    _paths.setup()
    from ctl import Ctl, Refused  # noqa: E402

    home = Path(tempfile.mkdtemp(prefix="ard-witness-check-"))

    def note(line: str) -> None:
        if log is not None:
            with open(log, "a") as fh:
                fh.write(line.rstrip() + "\n")

    try:
        ctl = Ctl(home, PROFILE, os.environ.get("CAPSULECTL_DEAL"))
        try:
            ctl.run("init", "--dir", str(home / "deal"))
            if endpoint:
                prof = home / ".config" / "capsule" / "profiles" / f"{PROFILE}.yaml"
                prof.write_text(re.sub(r"(?m)^(\s*endpoint:).*$", rf"\1 {endpoint}", prof.read_text()))
        except Refused as exc:
            note(f"deal init: {exc}")
            return Result(False, "The witness check could not make its test log: capsulectl-deal refused it.")
        version = _version(os.environ.get("CAPSULECTL_DEAL"))
        stop, tick = time.monotonic() + wait_s, {}
        while (left := stop - time.monotonic()) >= MIN_TRY_S:
            try:
                tick = ctl.run("tick", "--now", "--deliver-for", f"{left:.1f}s")
            except Refused as exc:
                tick = {}
                note(f"deal tick --now: {exc}")
            else:
                note(f"deal tick --now: {tick}")
            if (r := classify(tick, version)) is not None:
                return r
            time.sleep(min(2.0, max(0.0, stop - time.monotonic() - MIN_TRY_S)))
        return Result(False, last_reason(tick, wait_s))
    finally:
        shutil.rmtree(home, ignore_errors=True)


def main(argv: list[str] | None = None) -> int:
    log = Path(tempfile.mkstemp(prefix="ard-witness-check-", suffix=".log")[1])
    try:
        r = check(log=log)
    except _paths.SetupError as exc:
        print(f"The witness check cannot run: {exc}.", file=sys.stderr)
        return 1
    if r.ok:
        log.unlink(missing_ok=True)
        print(r.line)
        return 0
    print(r.line, file=sys.stderr)
    print(f"The details are in {log}.", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
