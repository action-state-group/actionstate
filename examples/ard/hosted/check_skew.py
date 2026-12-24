#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Whether a hosted seller runs the release set this repository pins (DESIGN.md 3c; evidencebook-skills#1150). Read-only, no
secrets: it asks each seller's public ``/build.json`` for the release set (number and manifest digest) and the capsule-engine
asset (name and digest) its image was built with and compares them with the set ``examples/release-set.pin`` names and that set's
capsule-engine asset, so a seller on the same set but another engine is a difference too. An image built before the set was
recorded is a difference. A difference exits 1 with the two, so a nightly job can open a ``ci-red`` issue; an unreachable
seller or any other failure exits 2 (not a difference). Exit 1 means only a confirmed difference: the hosted-skew workflow
dispatches the redeploy on it (DEPLOY.md section 6).

    check_skew.py https://alder-svc.yzhang.io https://kestrel-svc.yzhang.io"""
from __future__ import annotations

import json
import re
import subprocess
import sys
import tempfile
import urllib.request
from pathlib import Path

ARD = Path(__file__).resolve().parents[1]


def pinned_set() -> tuple[str, str, str]:
    """The pinned set as a seller records it ("<number> <manifest digest>"), its capsulectl version and the ``capsule-engine:``
    line an image built from it records (hosted/install_release.sh): the linux-amd64 asset (Cloud Run runs amd64) and its digest."""
    pin = (ARD.parents[1] / "examples/release-set.pin").read_text()
    number = re.search(r"^release_set=(\d+)$", pin, re.M)
    digest = re.search(r"^manifest_sha256=([0-9a-f]{64})$", pin, re.M)
    if not number or not digest:
        print("examples/release-set.pin names no release set")
        sys.exit(2)
    with tempfile.TemporaryDirectory() as tmp:
        out = Path(tmp) / "release-set.json"
        run = subprocess.run(["bash", str(ARD / "release_set.sh"), "pinned", str(out)], capture_output=True, text=True)
        if run.returncode != 0:
            print(f"could not read release set {number.group(1)} ({run.stderr.strip()[-200:]})")
            sys.exit(2)
        capsulectl = json.loads(out.read_text())["components"]["capsulectl"]
    # a company release is actionstate/vX.Y.Z, an older one capsulectl/vX.Y.Z (as install_release.sh reads them)
    tag = re.fullmatch(r"(?:actionstate|capsulectl)/(.+)", capsulectl["tag"])
    if not tag:
        print(f"release set {number.group(1)} names an unknown capsulectl tag {capsulectl['tag']}")
        sys.exit(2)
    version = tag.group(1)
    asset = f"capsule-engine-{version}-linux-amd64"
    if asset not in capsulectl["assets"]:
        print(f"release set {number.group(1)} lists no {asset}")
        sys.exit(2)
    return f"{number.group(1)} {digest.group(1)}", version, f"capsule-engine: {asset} {capsulectl['assets'][asset]}"


# the two forms of the engine line an image records: the release asset and its digest, and (older images) the go/ tag and commit
ENGINE_LINE = re.compile(r"capsule-engine: (capsule-engine-v\d+\.\d+\.\d+-linux-(amd64|arm64) [0-9a-f]{64}|go/v\d+\.\d+\.\d+ [0-9a-f]{40})")


def built_with(origin: str) -> tuple[str | None, str, str]:
    """The ``release-set:`` value (None from an image built before it was recorded), the capsulectl version and the
    ``capsule-engine:`` line of the seller's /build.json; a malformed line, or a second engine line, is a read failure."""
    with urllib.request.urlopen(origin.rstrip("/") + "/build.json", timeout=15) as r:  # a public page of our own service
        lines = json.load(r)["build"]
    release_set = engine = version = None
    for line in lines:
        if line.startswith("capsulectl: "):
            version = line.split(": ", 1)[1].strip()
            if not re.fullmatch(r"v\d+\.\d+\.\d+", version):  # printed: only a version may pass
                raise ValueError("its /build.json names no capsulectl version")
        elif line.startswith("release-set: "):
            release_set = line.split(": ", 1)[1].strip()
            if not re.fullmatch(r"\d+ [0-9a-f]{64}", release_set):  # printed: only a set and a digest may pass
                raise ValueError("its /build.json has a damaged release-set line")
        elif line.startswith("capsule-engine: "):
            if engine is not None or not ENGINE_LINE.fullmatch(line.strip()):  # a damaged record is not a lag: exit 2, no deploy
                raise ValueError("its /build.json has a damaged capsule-engine line")
            engine = line.strip()
    if version is None:
        raise ValueError("its /build.json names no capsulectl version")
    if engine is None:
        raise ValueError("its /build.json names no capsule-engine")
    return release_set, version, engine


def main(origins: list[str]) -> int:
    (want, want_version, want_engine), bad = pinned_set(), 0
    for o in origins:
        try:
            have, version, engine = built_with(o)
        except Exception as exc:  # noqa: BLE001
            print(f"{o}: could not read /build.json ({exc.__class__.__name__})")
            return 2
        verdict = "same" if (have, version, engine) == (want, want_version, want_engine) else "DIFFERENT"
        if verdict == "DIFFERENT" and have == want:
            verdict += " (same release set, capsulectl or capsule-engine differs)"
        shown = f"release set {have.split()[0]}" if have else "no release set"
        print(f"{o}: image {shown}, pinned release set {want.split()[0]}: {verdict}")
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
