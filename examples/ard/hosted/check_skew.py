#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Whether a hosted seller runs the release guests install (DESIGN.md 3c). Read-only, no secrets: it asks each seller's public
``/build.json`` for the capsulectl version and the capsule-engine asset (name and digest) its image was built with and compares
them with the latest published capsulectl release (the rule of ``scripts/latest_release.sh``) and the capsule-engine asset of
that release, so a seller on the same capsulectl version but another engine is a difference too. A difference exits 1 with the two versions, so a nightly job can open a ``ci-red``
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


def latest_engine(version: str) -> str:
    """The ``capsule-engine:`` line a seller built from that release records (hosted/install_release.sh): the linux-amd64 asset
    (Cloud Run runs amd64) and its digest in evidencebook's SHA256SUMS for the release."""
    asset = f"capsule-engine-{version}-linux-amd64"
    url = f"https://github.com/action-state-group/evidencebook/releases/download/capsulectl/{version}/SHA256SUMS"
    try:
        with urllib.request.urlopen(url, timeout=15) as r:
            sums = r.read().decode()
    except Exception as exc:  # noqa: BLE001
        print(f"could not read the {version} SHA256SUMS ({exc.__class__.__name__})")
        sys.exit(2)
    for line in sums.splitlines():
        digest, _, name = line.partition("  ")
        if name.strip() == asset and re.fullmatch(r"[0-9a-f]{64}", digest):
            return f"capsule-engine: {asset} {digest}"
    print(f"the {version} SHA256SUMS lists no {asset}")
    sys.exit(2)


# the two forms of the engine line an image records: the release asset and its digest, and (older images) the go/ tag and commit
ENGINE_LINE = re.compile(r"capsule-engine: (capsule-engine-v\d+\.\d+\.\d+-linux-(amd64|arm64) [0-9a-f]{64}|go/v\d+\.\d+\.\d+ [0-9a-f]{40})")


def built_with(origin: str) -> tuple[str, str]:
    """The capsulectl version and the ``capsule-engine:`` line of the seller's /build.json."""
    with urllib.request.urlopen(origin.rstrip("/") + "/build.json", timeout=15) as r:  # a public page of our own service
        lines = json.load(r)["build"]
    version = engine = None
    for line in lines:
        if line.startswith("capsulectl: "):
            version = line.split(": ", 1)[1].strip()
            if not re.fullmatch(r"v\d+\.\d+\.\d+", version):  # printed, and parsed by the workflow: only a version may pass
                raise ValueError("its /build.json names no capsulectl version")
        elif line.startswith("capsule-engine: "):
            if engine is not None or not ENGINE_LINE.fullmatch(line.strip()):  # a damaged record is not a lag: exit 2, no deploy
                raise ValueError("its /build.json has a damaged capsule-engine line")
            engine = line.strip()
    if version is None:
        raise ValueError("its /build.json names no capsulectl version")
    if engine is None:
        raise ValueError("its /build.json names no capsule-engine")
    return version, engine


def main(origins: list[str]) -> int:
    want, bad = latest_release(), 0
    want_engine = latest_engine(want)
    for o in origins:
        try:
            have, engine = built_with(o)
        except Exception as exc:  # noqa: BLE001
            print(f"{o}: could not read /build.json ({exc.__class__.__name__})")
            return 2
        verdict = "same" if have == want and engine == want_engine else "DIFFERENT"
        if verdict == "DIFFERENT" and have == want:
            verdict += " (same capsulectl, capsule-engine differs)"
        print(f"{o}: image {have}, latest release {want}: {verdict}")
        bad += verdict != "same"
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
