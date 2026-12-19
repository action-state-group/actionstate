#!/usr/bin/env python3
"""Check an aac.wording-pack/v0 file and its pinned digest with capsulectl's own verb.

    check(path, digest, capsulectl=None)  -> the parsed pack, or PackError

The check is `capsulectl book report check-wording --wording FILE --wording-digest HEX`, the viewer's
own check of a wording pack (evidencebook#1541): the digest is the lowercase hex SHA-256 of the exact bytes,
the pack is an aac.wording-pack/v0 object, and its keys and words are the ones the page reads. The pack
compiler (validate, compile, the catalog), judge/report.sh and judge/run_case_set.py all ask it, so a pack
the page would refuse is refused first, with nothing written, and there is no second copy of the rules here
to drift from the viewer's (evidencebook#1786).

Which capsulectl: the `capsulectl` argument, else $CAPSULECTL, else `capsulectl` on PATH (the same
selection judge/report.sh's --capsulectl makes). Without one that has the verb, check raises PackError
saying so; nothing is guessed.
"""
from __future__ import annotations

import json
import os
import pathlib
import subprocess
import tempfile

import wording_base

VERSION = "aac.wording-pack/v0"
VERB = ("book", "report", "check-wording")
# The verb reads one small file and writes nothing; a minute is far beyond a healthy run.
TIMEOUT_SECONDS = 60

# (bytes, digest, capsulectl) the verb already accepted: validating a pack source and compiling it, the
# catalog and every test ask for the same bytes again, and the answer cannot change for the same
# bytes and the same binary within a run.
_ACCEPTED = set()


class PackError(Exception):
    pass


def selected_capsulectl(capsulectl=None):
    return capsulectl or os.environ.get("CAPSULECTL") or "capsulectl"


def check_bytes(raw, digest, capsulectl=None, name="wording.json"):
    """Return the parsed pack for `raw`, once capsulectl's check-wording accepts those exact bytes under `digest`.

    The verb is handed a copy of `raw`, and the pack is parsed from `raw` too, so a file replaced while the verb
    runs cannot make the caller read bytes that were not checked."""
    binary = selected_capsulectl(capsulectl)
    key = (raw, digest, binary)
    if key not in _ACCEPTED:
        try:
            tmp = tempfile.TemporaryDirectory(prefix="wording-pack-")
        except OSError as e:
            raise PackError(f"cannot make room to check the wording pack ({e})") from None
        with tmp:
            copy = pathlib.Path(tmp.name) / pathlib.Path(name).name
            try:
                copy.write_bytes(raw)
            except OSError as e:
                raise PackError(f"cannot write a copy of the wording pack to check it ({e})") from None
            try:
                proc = subprocess.run([binary, *VERB, "--wording", str(copy), "--wording-digest", digest],
                                      stdin=subprocess.DEVNULL, capture_output=True, text=True,
                                      timeout=TIMEOUT_SECONDS)
            except subprocess.TimeoutExpired:
                raise PackError(f"{binary} {' '.join(VERB)} did not answer within {TIMEOUT_SECONDS} s") from None
            except OSError as e:
                raise PackError(f"cannot run {binary} to check the wording pack ({e}): the pack check is "
                                f"`capsulectl {' '.join(VERB)}`, so put a capsulectl that has it on PATH "
                                "or set CAPSULECTL") from None
        if proc.returncode != 0:
            detail = (proc.stderr.strip() or proc.stdout.strip()
                      or f"exited {proc.returncode} with no message")
            raise PackError(f"{name}: {detail}".replace(str(copy), name))
        # A capsulectl without the verb may print its parent's help and exit 0; the verb's own answer names the digest.
        try:
            answered = json.loads(proc.stdout).get("wording_sha256") == digest
        except (ValueError, AttributeError):
            answered = False
        if not answered:
            raise PackError(f"{binary} has no `capsulectl {' '.join(VERB)}` (it printed no check result): "
                            "use capsulectl v0.1.15 or later, on PATH or through CAPSULECTL")
        _ACCEPTED.add(key)
    try:
        pack = json.loads(raw)
    except ValueError as e:  # the verb accepted it, so this is not expected; never a traceback
        raise PackError(f"{name} is not JSON: {e}") from None
    # The four words belong to the shared base layer (wording/en.json): a pack words its own rows, never them.
    entries = pack.get("entries") if isinstance(pack, dict) else None
    clash = wording_base.overrides(entries) if isinstance(entries, dict) else []
    if clash:
        raise PackError(f"{name}: {', '.join(clash)} would override the shared wording (wording/en.json); "
                        "drop the entry or give it the shared word")
    return pack


def check(path, digest, capsulectl=None):
    """Return the parsed pack at `path`, or raise PackError saying what is wrong."""
    path = pathlib.Path(path)
    try:
        raw = path.read_bytes()
    except OSError as e:
        raise PackError(f"cannot read the wording pack: {e}") from None
    return check_bytes(raw, digest, capsulectl, name=str(path))
