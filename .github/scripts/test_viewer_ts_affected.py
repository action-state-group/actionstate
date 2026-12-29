"""Tests of viewer-ts-affected.sh, which picks the viewer ts tests a pull request runs
(evidencebook#2505). They run against the checkout's own ts/ tests; vitest's module
graph is replaced by a listing file (VIEWER_TS_RELATED_LIST), so no npm install is needed.

    python -m pytest -q -c /dev/null --rootdir . .github/scripts/test_viewer_ts_affected.py
"""

import os
import subprocess
import tempfile
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / ".github/scripts/viewer-ts-affected.sh"
SRC = "report/viewer/ts/src"
TEST = "report/viewer/ts/test"


def run(mode, paths, related=None, out=None):
    env = dict(os.environ)
    with tempfile.TemporaryDirectory() as tmp:
        if related is not None:
            listing = Path(tmp) / "related.txt"
            listing.write_text("".join(f"{t}\n" for t in related))
            env["VIEWER_TS_RELATED_LIST"] = str(listing)
        outfile = out or str(Path(tmp) / "tests.txt")
        args = ["classify"] if mode == "classify" else ["plan", outfile]
        done = subprocess.run(
            ["bash", str(SCRIPT), *args],
            input="".join(f"{p}\n" for p in paths),
            capture_output=True,
            text=True,
            cwd=ROOT,
            env=env,
        )
        assert done.returncode == 0, done.stderr
        tests = Path(outfile).read_text().split() if mode == "plan" else []
        return done.stdout, tests


def plan(paths, related):
    out, tests = run("plan", paths, related)
    fields = dict(line.split("=", 1) for line in out.splitlines())
    return fields["mode"], int(fields["shards"]), tests


def a_source():
    # Any source that exists in this checkout.
    return f"{SRC}/{sorted(p.name for p in (ROOT / SRC).glob('*.ts'))[0]}"


def test_classify_sources_and_tests_are_related():
    out, _ = run("classify", [a_source(), f"{TEST}/shards.test.ts"])
    assert out.strip() == "related"


def test_classify_everything_else_is_full():
    for path in [
        "report/viewer/ts/package.json",
        "report/viewer/ts/vitest.config.ts",
        "report/viewer/ts/src/wording/dealing.en.json",
        "report/viewer/ts/test/helpers/one-viewer-pages.ts",
        "report/viewer/ts/test/goldens/x.html",
        "report/viewer/ts/test/shards.json",
        "report/viewer/ts/scripts/build-iife.mjs",
        "report/viewer/README.md",
        "report/viewer/src/capsule_viewer/static/standard_history_card.js",
        "report/viewer/tests/testdata/deal-v1/keep-copy.bundle.json",
        "report/viewer/go/pageruntime/x.js",
        ".github/workflows/viewer.yml",
        ".github/scripts/viewer-ts-affected.sh",
        ".github/scripts/test_viewer_ts_affected.py",
        ".github/scripts/paths-changed.sh",
        "report/viewer/ts/src/a b.ts",
        "report/viewer/ts/src/[x].ts",
        "report/viewer/ts/src/-x.ts ",
        "report/viewer/ts/src/é.ts",
        "report/viewer/ts/src/deleted-by-this-change.ts",
        "report/viewer/ts/test/deleted-by-this-change.test.ts",
        "report/viewer/something-new/x",
    ]:
        out, _ = run("classify", [a_source(), path])
        assert out.strip() == "full", path


def test_classify_a_deal_vector_beside_a_source_is_full():
    for path in [
        "testdata/deal-v1/own-words/cases.json",
        "testdata/x-deal-v1-mldsa/vectors.json",
        "deal/go/testdata/deal-v1-report-bundle/vectors.json",
        "deal/go/internal/deal/testdata/deal-verify/x.json",
    ]:
        out, _ = run("classify", [a_source(), path])
        assert out.strip() == "full", path


def test_classify_paths_no_ts_test_reads_do_not_force_full():
    out, _ = run("classify", [a_source(), "changelog.d/x.md", "README.md", "docs/x.md"])
    assert out.strip() == "related"


def test_classify_a_change_outside_the_viewer_alone_is_full():
    out, _ = run("classify", ["README.md"])
    assert out.strip() == "full"


def test_a_source_selects_its_related_tests_and_the_always_included_ones():
    mode, shards, tests = plan([a_source()], related=[f"test/shards.test.ts"])
    assert mode == "related"
    assert "test/shards.test.ts" in tests
    # Tests that scan or bundle ts/src, which no module graph shows.
    assert "test/wording-no-emoji.test.ts" in tests
    assert "test/runtime-neutrality.test.ts" in tests
    # An indirect consumer: it bundles through test/helpers/presentation-harness.ts.
    assert "test/presentation-builder-outcome-all.test.ts" in tests
    assert 3 <= shards <= 5


def test_a_source_nothing_reaches_runs_everything():
    # A source no ts/ file names, and the module graph (here the empty listing)
    # relates to no test: a skip would hide it, so the whole suite runs.
    texts = [p.read_text() for p in (ROOT / "report/viewer/ts").rglob("*.ts") if "node_modules" not in p.parts]
    lonely = [
        p.name
        for p in (ROOT / SRC).glob("*.ts")
        if sum(p.stem in t for t in texts) <= 1
    ]
    if not lonely:
        pytest.skip("every source in this checkout is named by some test")
    assert plan([f"{SRC}/{lonely[0]}"], related=[]) == ("full", 5, [])


def test_a_changed_test_file_alone_runs_that_file_on_three_shards():
    mode, shards, tests = plan([f"{TEST}/shards.test.ts"], related=[])
    assert (mode, shards, tests) == ("related", 3, ["test/shards.test.ts"])


def test_shard_count_follows_the_selection_and_never_drops_below_three():
    many = sorted(p.name for p in (ROOT / TEST).glob("*.test.ts"))
    paths = [f"{TEST}/{n}" for n in many]
    assert plan(paths, related=[])[:2] == ("related", 5)
    assert plan(paths[:1], related=[])[:2] == ("related", 3)


def test_a_source_selects_the_tests_that_read_the_staged_page_runtime():
    # test/go-history-selection-page-browser.test.ts reads go/pageruntime, built from ts/src.
    _, _, tests = plan([a_source()], related=["test/shards.test.ts"])
    assert "test/go-history-selection-page-browser.test.ts" in tests


def test_a_failing_vitest_listing_fails_the_plan():
    with tempfile.TemporaryDirectory() as tmp:
        env = dict(os.environ, VIEWER_TS_RELATED_LIST=str(Path(tmp) / "missing.txt"))
        done = subprocess.run(
            ["bash", str(SCRIPT), "plan", str(Path(tmp) / "out.txt")],
            input=a_source() + "\n",
            capture_output=True,
            text=True,
            cwd=ROOT,
            env=env,
        )
    assert done.returncode != 0


def test_an_unsafe_name_selected_indirectly_runs_everything():
    # An unchanged test whose name a shell word or a glob would change, selected by vitest.
    for name in ["test/a b.test.ts", "test/[x].test.ts", "test/é.test.ts"]:
        assert plan([a_source()], related=[name]) == ("full", 5, []), name


def test_an_unsafe_changed_name_that_exists_is_full():
    # Real files, so only the name guard (not the existence check) can answer.
    made = []
    try:
        for name in ["a b.ts", "[x].ts", "é.ts"]:
            path = ROOT / SRC / name
            path.write_text("export {};\n")
            made.append(path)
            out, _ = run("classify", [f"{SRC}/{name}"])
            assert out.strip() == "full", name
    finally:
        for path in made:
            path.unlink()
