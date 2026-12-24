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

# git: `show` prints the manifest, `ls-remote` the tag's lines ($STUB/refs-later from the second call on)
GIT = r'''
shift 2
case $1 in
  show) cat "$STUB/manifest" ;;
  ls-remote) if [ -f "$STUB/asked" ] && [ -f "$STUB/refs-later" ]; then cat "$STUB/refs-later"; else cat "$STUB/refs"; fi; touch "$STUB/asked" ;;
esac
'''
# gh: the POST creates draft 7 and keeps the notes, the upload keeps the file under the asked name (or $STUB/asset-name) as asset 8
GH = r'''
echo "$*" >>"$STUB/log"
url=$4
case "$2 $3" in
  "-X POST") case $url in
      repos/*/releases) echo 7 ;;
      https://uploads.github.com/*/releases/7/assets*)
        while [ $# -gt 0 ]; do [ "$1" != --input ] || in=$2; shift; done
        mkdir -p "$STUB/draft"; name=${url##*name=}; cp "$in" "$STUB/draft/$(cat "$STUB/asset-name" 2>/dev/null || echo "$name")"
        [ ! -f "$STUB/altered" ] || echo ' ' >>"$STUB/draft/release-set.json" ;;
    esac ;;
  "-X PATCH") [ ! -f "$STUB/draft-gone" ] || exit 1 ;;
  "repos/action-state-group/actionstate/releases/7 --jq") for f in "$STUB"/draft/*; do echo "8 ${f##*/}"; done ;;
  "repos/action-state-group/actionstate/releases/assets/8 -H") cat "$STUB/draft/release-set.json" ;;
esac
'''
# python3: the drift script's `resolve` writes $STUB/resolved; everything else is the real interpreter
PY = r'''
case "$*" in
  */release_set_drift.py\ resolve*)
    echo x >>"$STUB/resolves"
    [ ! -f "$STUB/fail-times" ] || [ "$(wc -l <"$STUB/resolves")" -gt "$(cat "$STUB/fail-times")" ] || exit 2
    # $STUB/stale is what the first calls return, as many as $STUB/stale-times says
    if [ -f "$STUB/stale-times" ] && [ "$(wc -l <"$STUB/resolves")" -le "$(cat "$STUB/stale-times")" ]; then cp "$STUB/stale" "${@: -1}"
    else cp "$STUB/resolved" "${@: -1}"; fi
    exit 0 ;;
esac
exec "$REAL_PYTHON" "$@"
'''


def _run(tmp_path, commit=COMMIT, tag_at=COMMIT, resolved_from="release-set/v10", number=None, **flags):
    import release_set_drift as rsd

    manifest = (ROOT / "release-set" / "release-set.json").read_text()
    n = json.loads(manifest)["release_set"]
    if number is not None:
        manifest = manifest.replace(f'"release_set": {n},', f'"release_set": {number},')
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
        if k == "refs":
            (stub / "refs").write_text(v)
            continue
        (stub / k.replace("_", "-")).write_text(v)
    (stub / "notes").write_text("notes\n")
    (stub / "log").write_text("")
    env = {"PATH": f"{stub / 'bin'}:{os.environ['PATH']}", "STUB": str(stub), "PYTHON3": str(stub / "bin" / "py"),
           "REAL_PYTHON": shutil.which("python3"), "RELEASE_SET_RETRY_SECONDS": "0", "HOME": str(stub)}
    run = subprocess.run(["bash", str(ROOT / "scripts" / "release-set-publish.sh"), commit, str(stub / "notes")], env=env,
                         capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
    return run, (stub / "log").read_text().splitlines()


def _published(log):
    return [line for line in log if line.startswith("api -X PATCH")]


def test_it_publishes_the_draft_it_checked_by_its_id_and_never_as_latest(tmp_path):
    run, log = _run(tmp_path)
    assert run.returncode == 0, run.stdout + run.stderr
    create = next(line for line in log if line.startswith("api -X POST repos/"))
    assert "draft=true" in create and "make_latest=false" in create
    # the release is never looked up by its tag: a draft that takes its place cannot be the one published
    assert not [line for line in log if line.startswith("release ")]
    assert _published(log) == ["api -X PATCH repos/action-state-group/actionstate/releases/7 -F draft=false -f make_latest=false"]


@pytest.mark.parametrize("flags, why", [({"asset_name": "at-merge.json"}, "not release-set.json alone"),
                                        ({"altered": "x"}, "differs from the manifest")])
def test_a_wrong_asset_stops_before_publishing(tmp_path, flags, why):
    run, log = _run(tmp_path, **flags)
    assert run.returncode != 0 and why in run.stderr, run.stdout + run.stderr
    assert not _published(log)


def test_a_tag_moved_while_the_draft_was_checked_stops_before_publishing(tmp_path):
    run, log = _run(tmp_path, refs_later=f"{'b' * 40}\trefs/tags/release-set/v10^{{}}\n")
    assert run.returncode != 0, run.stdout + run.stderr
    assert not _published(log)


def test_a_draft_that_is_gone_is_not_replaced_by_another(tmp_path):
    run, _ = _run(tmp_path, draft_gone="x")
    assert run.returncode != 0 and "could not publish" in run.stderr, run.stdout + run.stderr


@pytest.mark.parametrize("kw, why", [
    ({"commit": "abc123"}, "full 40-character"), ({"tag_at": "b" * 40}, "not " + COMMIT), ({"tag_at": ""}, "no annotated tag"),
    # a ref that only ends like the tag, or a lightweight tag, is not the tag
    ({"refs": f"{COMMIT}\trefs/tags/z/refs/tags/release-set/v10^{{}}\n"}, "no annotated tag"),
    ({"refs": f"{COMMIT}\trefs/tags/release-set/v10\n"}, "no annotated tag"),
    ({"number": '"10"'}, "release_set"), ({"number": 0}, "not a valid set")])
def test_a_bad_commit_tag_or_manifest_creates_nothing(tmp_path, kw, why):
    run, log = _run(tmp_path, **kw)
    assert run.returncode != 0 and why in run.stderr, run.stdout + run.stderr
    assert not log


def _resolves(tmp_path):
    return len((tmp_path / "resolves").read_text().splitlines())


STALE = json.dumps({"resolved": {"from": "release-set/v8", "commit": "c" * 40, "manifest_sha256": "0" * 64}})


def test_a_release_list_that_lags_is_asked_again_and_the_release_is_published_once(tmp_path):
    run, log = _run(tmp_path, stale=STALE, stale_times="3")
    assert run.returncode == 0, run.stdout + run.stderr
    assert _resolves(tmp_path) == 4 and len(_published(log)) == 1


def test_a_resolve_that_keeps_returning_the_set_before_is_an_error(tmp_path):
    run, log = _run(tmp_path, resolved_from="release-set/v8")
    assert run.returncode != 0 and "does not return it" in run.stderr, run.stdout + run.stderr
    assert _resolves(tmp_path) == 10 and len(_published(log)) == 1


def test_a_resolve_that_fails_once_is_asked_again(tmp_path):
    run, log = _run(tmp_path, fail_times="1")
    assert run.returncode == 0, run.stdout + run.stderr
    assert _resolves(tmp_path) == 2 and len(_published(log)) == 1


@pytest.mark.parametrize("field, value", [("commit", "c" * 40), ("manifest_sha256", "0" * 64)])
def test_this_set_at_another_commit_or_digest_is_an_error_at_once(tmp_path, field, value):
    import release_set_drift as rsd

    doc = json.loads((ROOT / "release-set" / "release-set.json").read_text())
    got = {"from": f"release-set/v{doc['release_set']}", "commit": COMMIT, "manifest_sha256": rsd.manifest_digest(doc), field: value}
    run, log = _run(tmp_path, stale=json.dumps({"resolved": got}), stale_times="99")
    assert run.returncode != 0 and "does not return it" in run.stderr, run.stdout + run.stderr
    assert _resolves(tmp_path) == 1 and len(_published(log)) == 1
