"""The check of a bundle file before a model reads it (actionstate#3799): capsulectl's own verify, on the bytes
that are judged. A deal bundle goes to `capsulectl deal verify`, any other to `capsulectl verify`."""

import json
import os
import pathlib
import re
import shutil
import subprocess
import tempfile

INSTALL = "bash examples/quickstart/install_capsulectl.sh && export PATH=~/.local/bin:$PATH"
TIMEOUT_SECONDS = 300
CHECKED, SKIPPED = "checked", "skipped"
# A deal plugin older than this reads a newer file INVALID though nothing was changed.
DEAL_FLOOR = (0, 47, 0)


class Refused(ValueError):
    """The file is not judged."""


def _is_deal(bundle):
    extensions = bundle.get("extensions") if isinstance(bundle, dict) else None
    return any(str(k).startswith(("x-deal", "x-history-selection/")) for k in extensions or {})


def _commands(deal):
    named = os.environ.get("CAPSULECTL")
    core = named or shutil.which("capsulectl")
    commands = [[core, "deal", "verify"] if deal else [core, "verify"]] if core else []
    # The deal plugin's own binary, where capsulectl is absent or does not have it.
    launcher = shutil.which("capsulectl-deal") if deal and not named else None
    return commands + ([[launcher, "verify"]] if launcher else [])


def _run(command):
    try:
        return subprocess.run(command, capture_output=True, text=True, timeout=TIMEOUT_SECONDS)
    except (OSError, subprocess.TimeoutExpired) as e:
        raise Refused(f"capsulectl did not finish checking this file, so nothing was judged: {e}")


def _too_old(command):
    """Whether the deal plugin behind `command` (…, "verify") is a release older than DEAL_FLOOR."""
    said = _run([*command[:-1], "--version"]).stdout
    release = re.match(r"capsulectl-deal v(\d+)\.(\d+)\.(\d+)(?!\d)(-)?", said)
    # A build from source says "0.1.0-dev", with no "v": it is not a release and has no floor.
    if not release:
        return False
    number = tuple(map(int, release.groups()[:3]))
    # A pre-release of the floor itself is older than the floor.
    return number < DEAL_FLOOR or number == DEAL_FLOOR and bool(release[4])


def _unchecked(result):
    """What the verdict does not cover: each part of verify's answer that did not pass, or passed with findings."""
    # None of these failed: any failed claim makes verify's verdict INVALID (capsulectl
    # internal/bundlecore/verify_bundle.go, claimsVerdict), which is refused before this. The same function
    # reads a pass that has findings as INCOMPLETE.
    names = []
    for name, part in result.items():
        for entry in part if isinstance(part, list) else [part]:
            if isinstance(entry, dict) and (entry.get("status") not in (None, "pass", "disclosure_match")
                                            or entry.get("findings")):
                names.append(str(entry.get("kind") or name))
    return sorted(set(names))


def skipped():
    return {"status": SKIPPED, "by": None, "verdict": None, "unchecked": [], "output": ""}


def check(raw, bundle):
    """verify's answer on `raw`, the bytes `bundle` was read from, as the sidecar's file_check. Raises Refused when
    it reads INVALID, is not a bundle to verify, or nothing here can check it."""
    deal = _is_deal(bundle)
    with tempfile.TemporaryDirectory(prefix="judge-verify-") as scratch:
        path = pathlib.Path(scratch) / "bundle.json"
        path.write_bytes(raw)
        commands, no_deal_part = _commands(deal), False
        for command in commands:
            if deal and _too_old(command):
                raise Refused(f"capsulectl is too old to check this file, so nothing was judged. Update it: {INSTALL}")
            done = _run([*command, "--bundle", str(path)])
            if 'unknown command "deal"' in done.stderr:
                no_deal_part = True
                continue
            name = " ".join([pathlib.Path(command[0]).name, *command[1:]])
            try:
                result = json.loads(done.stdout)
                verdict = result["verdict"]
            except (ValueError, KeyError, TypeError):
                result, verdict = {}, None
            if verdict == "INVALID":
                raise Refused(f"{name} reads this file as INVALID, so nothing was judged. Do not rely on this file: "
                              "ask whoever sent it for the original.")
            if verdict not in ("VALID", "INCOMPLETE"):
                why = (done.stderr.strip().splitlines() or [f"exit {done.returncode}"])[-1]
                raise Refused(f"{name} could not check this file, so nothing was judged: {why}")
            unchecked = _unchecked(result)
            # With nothing to name, the line sends the reader to capsulectl's own output: the run prints it.
            output = done.stdout + done.stderr if verdict != "VALID" and not unchecked else ""
            return {"status": CHECKED, "by": name, "verdict": verdict, "unchecked": unchecked, "output": output}
    if no_deal_part:
        raise Refused("capsulectl here cannot check a deal file, so nothing was judged. "
                      f"Install the deal part: {INSTALL}")
    raise Refused("capsulectl is not installed, so this file was not checked and nothing was judged. "
                  f"Install it: {INSTALL}. To judge the file unchecked, add --skip-verify.")


def words(file_check):
    """The one line a reader is told about the check."""
    if file_check["status"] == SKIPPED:
        return ("The file was not checked before the model read it. This ruling may rest on records that were "
                "changed.")
    line = f"The file was checked with capsulectl before the model read it: {file_check['verdict']}."
    if file_check["verdict"] != "VALID" and file_check["unchecked"]:
        line += " Not fully checked: " + ", ".join(file_check["unchecked"]) + "."
    elif file_check["verdict"] != "VALID":
        line += " See capsulectl's output."
    return line
