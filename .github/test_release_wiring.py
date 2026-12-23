# SPDX-License-Identifier: Apache-2.0
"""This repository's release wiring: releases.json, the publishers and the Prepare options agree."""
from __future__ import annotations

import json
import re
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import release

GITHUB = Path(__file__).parent
ROOT = GITHUB.parent
CONFIG = json.loads((GITHUB / "releases.json").read_text())


def test_python_package_is_listed() -> None:
    assert CONFIG["python"] == {
        "kind": "python",
        "manifest": "python/pyproject.toml",
        "tag_prefix": "python/v",
        "workflow": "publish-python.yml",
    }


def test_every_entry_has_its_manifest_and_publisher() -> None:
    for name, entry in CONFIG.items():
        assert (ROOT / entry["manifest"]).is_file(), name
        publisher = (GITHUB / "workflows" / entry["workflow"]).read_text()
        assert entry["workflow"] != "publish-python.yml" or "environment: pypi" in publisher, name
        assert "workflow_dispatch" in publisher, name  # tag-release.yml starts it by dispatch


def test_prepare_offers_exactly_the_listed_packages() -> None:
    text = (GITHUB / "workflows" / "prepare-release.yml").read_text()
    first = re.search(r"options: \[([^\]]*)\]", text)  # the package input comes before the bump input
    assert first is not None
    # `company` is not a releases.json entry: it raises every company package (company-packages.json) at once.
    assert sorted(o.strip() for o in first.group(1).split(",")) == sorted([*CONFIG, "company"])


def test_python_publisher_checks_the_tag_and_package() -> None:
    text = (GITHUB / "workflows" / "publish-python.yml").read_text()
    for prefix in ("python/v", "engine/python/v", "deal/python/v"):
        assert f"'{prefix}'" in text or f"refs/tags/{prefix}" in text
    assert 'release_plan.py entry "$RELEASE_TAG"' in text  # the tag names the package and its directory, and is checked
    assert 'python -m build "$PACKAGE_DIR"' in text
    assert "path: ${{ steps.route.outputs.dir }}/dist/" in text  # the build step writes here and the artifact carries it
    # A company package is compared with PyPI before the upload; skip-existing only completes a partial upload.
    assert 'release_plan.py plan --package "$PACKAGE_KEY"' in text
    assert "group: publish-python-${{ github.ref }}" in text  # one run per tag: no race with itself
    assert "if: needs.build.outputs.action != 'skip'" in text
    assert "skip-existing: ${{ needs.build.outputs.action == 'upload-missing' || needs.build.outputs.action == 'legacy' }}" in text
    assert "skip-existing: true" not in text
    assert "packages-dir: dist/" in text  # the upload job reads the downloaded artifact
    jobs = text.split("\n  verify:\n")[0].split("  publish:")
    assert "id-token: write" not in jobs[0] and "id-token: write" in jobs[1]  # only the upload job holds OIDC
    assert "run:" not in jobs[1]  # the upload job runs no repository or build code
    assert "ref:" not in text  # the checkout takes the triggering ref and SHA, not a short tag name


def test_rust_publisher_checks_out_the_triggering_tag() -> None:
    text = (GITHUB / "workflows" / "publish-rust.yml").read_text()
    code = "\n".join(line for line in text.splitlines() if not line.lstrip().startswith("#"))
    steps = [s for s in re.split(r"(?m)^      - ", code) if "actions/checkout@" in s]
    assert len(steps) == code.count("actions/checkout@") == 2
    for step in steps:
        assert not re.search(r"""\bref["']?[ \t]*:""", step)  # a short tag name would let a same-named branch win


def test_rust_publisher_routes_by_the_tag_and_compares_company_crates() -> None:
    text = (GITHUB / "workflows" / "publish-rust.yml").read_text()
    assert 'release_plan.py entry "$GITHUB_REF_NAME"' in text
    assert 'release_plan.py plan --package "$CRATE_KEY"' in text
    assert "if: needs.check.outputs.action != 'skip'" in text
    assert "working-directory: rust" not in text  # the workspace is the entry's, not fixed
    assert 'cargo publish --locked --no-verify -p "$CRATE"' in text  # the credential job rebuilds nothing; the check job verified
    assert text.count("working-directory: ${{ steps.tag.outputs.workspace }}") >= 3
    assert "working-directory: ${{ needs.check.outputs.workspace }}" in text  # the upload job publishes from the same workspace
    jobs = text.split("  publish:")
    assert "id-token: write" not in jobs[0] and "id-token: write" in jobs[1]  # only the upload job holds OIDC


def test_ts_publisher_is_a_root_workflow_on_the_company_tag() -> None:
    text = (GITHUB / "workflows" / "publish-ts.yml").read_text()
    assert not (GITHUB.parent / "report/viewer/.github/workflows/publish-ts.yml").exists()  # moved, not copied
    entry = json.loads((GITHUB / "company-packages.json").read_text())["report/viewer/ts"]
    assert entry["workflow"] == "publish-ts.yml" and entry["tag_prefix"] == "report/viewer/ts/v"
    assert "startsWith(github.ref, 'refs/tags/report/viewer/ts/v')" in text
    assert "'refs/tags/ts/v'" not in text and "ts/v')" not in text.replace("report/viewer/ts/v')", "")
    assert 'release_plan.py entry "$RELEASE_TAG"' in text
    assert 'release_plan.py plan --package report/viewer/ts' in text
    assert "ref:" not in text  # a short tag name could resolve to a branch of the same name; the event's own SHA is checked out
    assert "if: needs.build.outputs.action == 'publish'" in text  # a version npm already holds is never re-published
    build, publish = text.split("  build:")[1].split("  publish:")
    assert "npm ci" in build and "npm ci" not in publish  # no install script runs while the job can publish
    assert "run: npm publish --ignore-scripts" in publish and "npm publish" not in build
    assert "working-directory: report/viewer/ts" in text and "working-directory: report/viewer\n" in text  # the visual job
    publish = text.split("  publish:")[1]
    assert "id-token: write" in publish and "id-token: write" not in text.split("  publish:")[0]  # only publish holds OIDC
    pkg = json.loads((GITHUB.parent / "report/viewer/ts/package.json").read_text())["repository"]
    assert pkg["url"].endswith("/action-state-group/actionstate.git") and pkg["directory"] == "report/viewer/ts"  # npm's trusted publisher checks it


def test_prepare_release_has_a_company_choice_that_releases_nothing_by_itself() -> None:
    text = (GITHUB / "workflows" / "prepare-release.yml").read_text()
    assert "options: [company, crates/evidencebook, python]" in text
    assert "release_plan.py plan --candidate" in text and "release_plan.py prepare --version" in text
    assert "changelog_fragments.py fold" in text
    assert 'tag="actionstate/v$version"' in text and 'branch="release/company-v$version"' in text
    assert "if: inputs.package == 'company'" in text and "if: inputs.package != 'company'" in text  # one path per choice
    assert "git add -A" not in text and "git add ." not in text  # the commit stages the touched paths only
    # tag-release.yml reads releases.json only, so merging the company PR tags nothing: no company entry is in it.
    releases = json.loads((GITHUB / "releases.json").read_text())
    company = json.loads((GITHUB / "company-packages.json").read_text())
    assert not [k for k, e in company.items() if isinstance(e, dict) and e.get("company") and k in releases]


def test_release_notes_name_each_packages_own_changelog() -> None:
    text = (GITHUB / "workflows" / "tag-release.yml").read_text()
    assert "python) changelog=python/CHANGELOG.md" in text
    assert "crates/evidencebook) changelog=rust/evidencebook/CHANGELOG.md" in text
    assert "See rust/evidencebook/CHANGELOG.md" not in text
    assert (ROOT / "python/CHANGELOG.md").is_file()


def test_tag_release_dispatches_every_package_before_failing(tmp_path: Path) -> None:
    """A failed dispatch of the first package still dispatches the second; the step then fails."""
    text = (GITHUB / "workflows" / "tag-release.yml").read_text()
    block = text.split("        run: |\n", 1)[1]
    script = "".join(line[10:] + "\n" for line in block.splitlines())
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    calls = tmp_path / "calls"
    (bin_dir / "python").write_text(
        '#!/bin/sh\n[ "$2" = changed ] && printf "python 0.1.0 python/v0.1.0 publish-python.yml\\n'
        'crates/evidencebook 0.0.7 crates/evidencebook-v0.0.7 publish-rust.yml\\n"\nexit 0\n')
    (bin_dir / "git").write_text("#!/bin/sh\nexit 1\n")  # no tag exists yet
    (bin_dir / "gh").write_text(
        f'#!/bin/sh\necho "$@" >> {calls}\n[ "$1 $2" = "workflow run" ] && [ "$3" = publish-python.yml ] && exit 42\nexit 0\n')
    for tool in bin_dir.iterdir():
        tool.chmod(0o755)
    env = {"PATH": f"{bin_dir}:/usr/bin:/bin", "RUNNER_TEMP": str(tmp_path), "GITHUB_SHA": "abc",
           "GITHUB_STEP_SUMMARY": str(tmp_path / "summary"), "BEFORE": "000", "GH_TOKEN": "x"}
    result = subprocess.run(["bash", "-c", script], env=env, capture_output=True, text=True)
    assert result.returncode == 1, result.stderr
    dispatched = [line for line in calls.read_text().splitlines() if line.startswith("workflow run")]
    assert dispatched == [
        "workflow run publish-python.yml --ref refs/tags/python/v0.1.0",
        "workflow run publish-rust.yml --ref refs/tags/crates/evidencebook-v0.0.7",
    ]
    assert "could not dispatch publish-python.yml" in result.stderr


def test_python_manifest_version_is_readable() -> None:
    entry = CONFIG["python"]
    version = release.read_version(entry["kind"], (ROOT / entry["manifest"]).read_text())
    assert version  # the unreleased 0.1.0.dev0 reads; a hand bump to 0.1.0 is what releases it


def test_python_publisher_verifies_what_pypi_serves_after_the_upload() -> None:
    text = (GITHUB / "workflows" / "publish-python.yml").read_text()
    verify = text[text.index("\n  verify:\n"):]
    assert "needs: [build, publish]" in verify and "release_plan.py plan --package" in verify and "action=skip" in verify
    assert "id-token" not in verify  # a read-only job: it uploads nothing


def test_ts_publisher_states_the_release_to_the_build() -> None:
    # The npm page script is built by `npm run check`: without CAPSULE_VIEWER_RELEASE it reads "unreleased"
    # for a report/viewer/ts/v<V> tag (built-commit.mjs only knows the old ts/v<V> tags).
    text = (GITHUB / "workflows" / "publish-ts.yml").read_text()
    step = text[text.index("- name: Check the package"):]
    step = step[:step.index("\n      - name: Confirm the built bundle")]
    assert 'CAPSULE_VIEWER_RELEASE="$(node -p "require(\'./package.json\').version")" npm run check' in step
