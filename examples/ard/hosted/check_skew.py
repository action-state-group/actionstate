#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Whether a hosted seller runs the release guests install (DESIGN.md 3c). Read-only, no secrets: it asks each seller's public
``/build.json`` for the capsulectl version its image was built with and compares it with the latest published capsulectl release
(the rule of ``scripts/latest_release.sh``). A difference exits 1 with the two versions, so a nightly job can open a ``ci-red``
issue; an unreachable seller or any other failure exits 2 (not a difference). Exit 1 means only a confirmed difference: the
hosted-skew workflow dispatches the redeploy on it (DEPLOY.md section 6).

    check_skew.py https://alder-svc.yzhang.io https://kestrel-svc.yzhang.io"""
from __future__ import annotations

import json
import re
import subprocess
import sys
import urllib.request
from pathlib import Path

LATEST = Path(__file__).resolve().parents[3] / "scripts" / "latest_release.sh"


def latest_release() -> str:
    run = subprocess.run(["bash", "-c", f". {LATEST} && resolve_latest_capsulectl && printf '%s' \"$CAPSULECTL_VERSION\""],
                         capture_output=True, text=True)
    out = run.stdout.strip() if run.returncode == 0 else ""
    if not re.fullmatch(r"v\d+\.\d+\.\d+", out):
        print(f"could not resolve the latest release ({out!r})")
        sys.exit(2)
    return out


def built_with(origin: str) -> str:
    with urllib.request.urlopen(origin.rstrip("/") + "/build.json", timeout=15) as r:  # a public page of our own service
        lines = json.load(r)["build"]
    for line in lines:
        if line.startswith("capsulectl: "):
            version = line.split(": ", 1)[1].strip()
            if not re.fullmatch(r"v\d+\.\d+\.\d+", version):  # printed, and parsed by the workflow: only a version may pass
                raise ValueError("its /build.json names no capsulectl version")
            return version
    raise ValueError("its /build.json names no capsulectl version")


def main(origins: list[str]) -> int:
    want, bad = latest_release(), 0
    for o in origins:
        try:
            have = built_with(o)
        except Exception as exc:  # noqa: BLE001
            print(f"{o}: could not read /build.json ({exc.__class__.__name__})")
            return 2
        print(f"{o}: image {have}, latest release {want}: {'same' if have == want else 'DIFFERENT'}")
        bad += have != want
    return 1 if bad else 0


def run(argv: list[str]) -> int:
    if not argv:
        sys.exit("usage: check_skew.py <seller origin>...")
    try:
        return main(argv)
    except Exception as exc:  # noqa: BLE001 -- an uncaught error would exit 1, which dispatches a deploy
        print(f"the check failed ({exc.__class__.__name__}: {exc})")
        return 2


if __name__ == "__main__":
    sys.exit(run(sys.argv[1:]))
