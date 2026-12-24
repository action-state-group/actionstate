# SPDX-License-Identifier: Apache-2.0
"""scripts/release-set-publish.sh against a stand-in git and gh: it publishes only a draft whose asset is the manifest."""
from __future__ import annotations

import json
import os
import shutil
import subprocess
import textwrap
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
COMMIT = "a" * 40

# git: `show` prints the manifest, `ls-remote` the tag's lines
GIT = r'''
shift 2
case $1 in show) cat "$STUB/manifest" ;; ls-remote) cat "$STUB/refs" ;; esac
'''
# gh: create keeps the uploaded file under its own name (or $STUB/asset-name), view lists it, download copies it back
GH = r'''
echo "$*" >>"$STUB/log"
case "$2" in
  create) mkdir -p "$STUB/draft"; cp "$4" "$STUB/draft/$(cat "$STUB/asset-name" 2>/dev/null || basename "$4")"
          [ ! -f "$STUB/altered" ] || echo ' ' >>"$STUB/draft/release-set.json" ;;
  view) ls "$STUB/draft" ;;
  download) while [ $# -gt 0 ]; do [ "$1" != --dir ] || cp "$STUB/draft/release-set.json" "$2/"; shift; done ;;
esac
'''
# python3: the drift script's `resolve` writes $STUB/resolved; everything else is the real interpreter
PY = r'''
for a in "$@"; do
  case $a in */release_set_drift.py) cp "$STUB/resolved" "${@: -1}"; exit 0 ;; esac
done
exec "$REAL_PYTHON" "$@"
'''


def _run(tmp_path, commit=COMMIT, tag_at=COMMIT, resolved_from="release-set/v10", **flags):
    import release_set_drift as rsd

    manifest = (ROOT / "release-set" / "release-set.json").read_text()
    n = json.loads(manifest)["release_set"]
    stub = tmp_path
    (stub / "bin").mkdir()
    for name, body in (("git", GIT), ("gh", GH), ("py", PY)):
        p = stub / "bin" / name
        p.write_text("#!/bin/bash\n" + textwrap.dedent(body))
        p.chmod(0o755)
    (stub / "manifest").write_text(manifest)
    (stub / "refs").write_text(f"{'f' * 40}\trefs/tags/release-set/v{n}\n{tag_at}\trefs/tags/release-set/v{n}^{{}}\n" if tag_at else "")
    (stub / "resolved").write_text(json.dumps({"resolved": {
        "from": resolved_from.replace("v10", f"v{n}"), "commit": COMMIT, "manifest_sha256": rsd.manifest_digest(json.loads(manifest))}}))
    for k, v in flags.items():
        (stub / k.replace("_", "-")).write_text(v)
    (stub / "notes").write_text("notes\n")
    (stub / "log").write_text("")
    env = {"PATH": f"{stub / 'bin'}:{os.environ['PATH']}", "STUB": str(stub), "PYTHON3": str(stub / "bin" / "py"),
           "REAL_PYTHON": shutil.which("python3"), "HOME": str(stub)}
    run = subprocess.run(["bash", str(ROOT / "scripts" / "release-set-publish.sh"), commit, str(stub / "notes")], env=env,
                         capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
    return run, (stub / "log").read_text().splitlines()


def _published(log):
    return [line for line in log if line.startswith("release edit")]


def test_it_publishes_a_verified_draft_and_never_as_latest(tmp_path):
    run, log = _run(tmp_path)
    assert run.returncode == 0, run.stdout + run.stderr
    create = next(line for line in log if line.startswith("release create"))
    assert "--draft" in create and "--latest=false" in create and "--verify-tag" in create
    assert len(_published(log)) == 1 and "--draft=false" in _published(log)[0] and "--latest=false" in _published(log)[0]


@pytest.mark.parametrize("flags, why", [({"asset_name": "at-merge.json"}, "not release-set.json alone"),
                                        ({"altered": "x"}, "differs from the manifest")])
def test_a_wrong_asset_stops_before_publishing(tmp_path, flags, why):
    run, log = _run(tmp_path, **flags)
    assert run.returncode != 0 and why in run.stderr, run.stdout + run.stderr
    assert not _published(log)


@pytest.mark.parametrize("kw, why", [({"commit": "abc123"}, "full 40-character"), ({"tag_at": "b" * 40}, "not " + COMMIT),
                                     ({"tag_at": ""}, "has no tag")])
def test_a_short_commit_or_a_tag_elsewhere_creates_nothing(tmp_path, kw, why):
    run, log = _run(tmp_path, **kw)
    assert run.returncode != 0 and why in run.stderr, run.stdout + run.stderr
    assert not log


def test_a_resolve_that_returns_the_set_before_is_an_error(tmp_path):
    run, _ = _run(tmp_path, resolved_from="release-set/v8")
    assert run.returncode != 0 and "does not return it" in run.stderr, run.stdout + run.stderr
