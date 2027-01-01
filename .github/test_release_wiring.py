# SPDX-License-Identifier: Apache-2.0
"""This repository's release wiring: releases.json, the publishers and the Prepare options agree."""
from __future__ import annotations

import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).parent))
import release
import release_plan as rp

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
    jobs = text.split("\n  verify:\n")[0].split("  publish:")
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


def test_ts_publisher_runs_every_part_of_the_package_check_before_it_publishes() -> None:
    """actionstate#3878: the suite is sharded out of `npm run check`; a part added to that script must be run here too."""
    text = (GITHUB / "workflows" / "publish-ts.yml").read_text()
    scripts = json.loads((GITHUB.parent / "report/viewer/ts/package.json").read_text())["scripts"]
    assert scripts["check"] == "npm run format:check && npm run typecheck && npm test && npm run build && npm run check:package"
    test = text.split("\n  test:\n")[1].split("\n  build:\n")[0]
    build = text.split("\n  build:\n")[1].split("\n  publish:\n")[0]
    shards = json.loads((GITHUB.parent / "report/viewer/ts/test/shards.json").read_text())
    assert f"shard: [{', '.join(shards)}]" in test and f"npm test -- --shard=${{{{ matrix.shard }}}}/{len(shards)}" in test
    for job in (test, build):
        assert "CAPSULE_VIEWER_PIN_COMMIT" in job and "CAPSULE_VIEWER_RELEASE=" in job and "pageruntime.sh --stage" in job
        assert "RELEASE_TAG: ${{" in job and "id-token" not in job
    assert "npm run format:check && npm run typecheck && npm run build && npm run check:package" in build
    assert "needs: [visual, test]" in build


def _step(text: str, name: str) -> str:
    """The workflow's step of that name, up to the next step or comment."""
    found = re.search(rf"\n      - name: {re.escape(name)}\n.*?(?=\n\n|\n      [-#]|\Z)", text, re.S)
    assert found, name
    return found.group(0)


def test_each_publisher_builds_what_it_compares_before_it_compares() -> None:
    """actionstate#3878: a re-run of a half-published release finds the package on the registry and compares it with
    this run's build, which must be where the comparison reads."""
    rust = (GITHUB / "workflows" / "publish-rust.yml").read_text()
    compare = rust.index("- name: Compare with crates.io")
    assert rust.index("- name: Publish dry run") < rust.index("- name: Package the crate for the comparison") < compare
    assert '--artifacts "$WORKSPACE/target/package"' in rust[compare:]
    ts = (GITHUB / "workflows" / "publish-ts.yml").read_text()
    step = _step(ts, "Compare with npm")
    assert step.index("npm pack") < step.index("release_plan.py plan") and '--artifacts "$RUNNER_TEMP/pack"' in step
    python = (GITHUB / "workflows" / "publish-python.yml").read_text()
    assert python.index("-m build") < python.index('--artifacts "$PACKAGE_DIR/dist"')


@pytest.mark.skipif(shutil.which("cargo") is None, reason="needs cargo (CI has it)")
def test_a_rerun_after_a_crate_published_skips_it(tmp_path: Path, monkeypatch) -> None:
    """The workflow's own packaging command, run with cargo, leaves the archive the comparison reads: a published crate
    of the same bytes is then skipped, not refused."""
    step = _step((GITHUB / "workflows" / "publish-rust.yml").read_text(), "Package the crate for the comparison")
    command = re.search(r"\n        run: (.+)", step).group(1)
    crate = tmp_path / "demo"
    (crate / "src").mkdir(parents=True)
    (crate / "src/lib.rs").write_text("")
    (crate / "Cargo.toml").write_text('[package]\nname = "demo"\nversion = "1.0.0"\nedition = "2021"\nlicense = "MIT"\ndescription = "d"\n')
    env = {**os.environ, "CRATE": "demo", "CARGO_TARGET_DIR": str(crate / "target"), "CARGO_NET_OFFLINE": "true"}
    subprocess.run(["cargo", "generate-lockfile"], cwd=crate, env=env, check=True, capture_output=True, timeout=300)
    subprocess.run(["bash", "-euo", "pipefail", "-c", command], cwd=crate, env=env, check=True, capture_output=True, timeout=300)
    published = (crate / "target/package/demo-1.0.0.crate").read_bytes()
    monkeypatch.setattr(rp, "fetch", lambda url, **kw: json.dumps({"version": {"checksum": hashlib.sha256(published).hexdigest()}}).encode())
    state = rp.crate_state("demo", "1.0.0", rp.Registries(), crate / "target/package")
    assert state.action == "skip", state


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


# ---------------------------------------------------------------- release.yml: the phases (one-release.md 2.3)

def release_jobs() -> dict[str, str]:
    """release.yml's jobs as name -> text, from the two-space-indented job headers (no YAML library needed)."""
    text = (GITHUB / "workflows" / "release.yml").read_text()
    body = text[text.index("\njobs:\n") + len("\njobs:\n"):]
    parts = re.split(r"(?m)^  ([a-z][a-z0-9-]*):\n", body)
    return dict(zip(parts[1::2], parts[2::2]))


def needs_of(job: str) -> list[str]:
    found = re.search(r"(?m)^    needs: \[?([a-z, -]+?)\]?$", release_jobs()[job])
    return [n.strip() for n in found.group(1).split(",")] if found else []


def test_release_runs_on_the_company_tag_and_dry_runs_on_the_machinery() -> None:
    text = (GITHUB / "workflows" / "release.yml").read_text()
    head = text[text.index("\non:\n"): text.index("\njobs:\n")]
    assert 'tags: ["actionstate/v*"]' in head and "capsulectl/v*" not in head
    assert "workflow_dispatch:" in head and "pull_request:" in head
    for path in ("company-packages.json", "release_plan.py", "release_pairing.py", "workflows/release.yml", "workflows/publish-ts.yml"):
        assert f'".github/{path}"' in head, path


def test_release_phases_run_in_order_and_nothing_writes_before_the_approval() -> None:
    jobs = release_jobs()
    assert list(jobs) == ["plan", "build", "viewer-check", "approve", "registries", "launchers", "go-tags", "publish"]
    assert needs_of("build") == ["plan"] and needs_of("viewer-check") == ["plan"]
    assert needs_of("approve") == ["plan", "build", "viewer-check"]
    assert "approve" in needs_of("registries") and "registries" in needs_of("launchers")
    assert needs_of("go-tags") == ["plan", "registries", "launchers"]  # Go tags follow every registry publish
    assert needs_of("publish") == ["plan", "registries", "launchers", "go-tags"]
    for name in ("plan", "build", "viewer-check", "approve"):  # a dry run and the approval wait hold a read-only token and no OIDC
        assert "contents: read" in jobs[name] and "write" not in jobs[name].split("steps:")[0], name
        assert "id-token" not in jobs[name], name
    assert "environment:" in jobs["approve"] and "github.event_name == 'push'" in jobs["approve"]
    for name in ("plan", "build", "viewer-check", "registries", "launchers", "go-tags", "publish"):
        assert "environment:" not in jobs[name], name  # one approval, before the first write
    for name in ("plan", "build", "viewer-check"):
        assert "git push" not in jobs[name] and not re.search(r"gh release (create|upload|edit)", jobs[name]) and "/dispatches" not in jobs[name], name


def test_release_registries_stop_for_the_owner_then_dispatch_and_wait() -> None:
    registries = release_jobs()["registries"]
    assert registries.index("release_plan.py bootstrap") < registries.index("/dispatches")
    assert 'bash "$GITHUB_WORKSPACE/.github/scripts/watch-run.sh" "$run" ||' in registries  # a failed publisher stops the phases after it
    assert "already exists on another commit" in registries
    assert 'ref="refs/tags/$tag"' in registries  # the full ref, so a branch named like the tag cannot take the run


def test_release_publish_verifies_old_and_new_identities_before_the_draft_is_published() -> None:
    publish = release_jobs()["publish"]
    final = publish.index("--draft=false")
    for needle in ("--signer-workflow \"$signer\"", "action-state-group/evidencebook/.github/workflows/release.yml", "is not on $GITHUB_SHA"):
        assert needle in publish and publish.index(needle) < final, needle
    launchers = release_jobs()["launchers"]
    assert "--draft" in launchers and "--draft=false" not in launchers  # the release stays a draft until phase 6
    assert launchers.index("release_pairing.py") < launchers.index("Attest pairing.json") < launchers.index("Upload the draft GitHub release")


def test_release_compares_the_complete_set_and_waits_for_its_own_publisher_run() -> None:
    jobs = release_jobs()
    launchers = jobs["launchers"]
    # The published release holds the core's binaries, so the state check reads the set after they are in dist.
    assert launchers.index("scripts/release-core-assets.sh") < launchers.index("release_plan.py --repo ../.. plan --package launchers") < launchers.index("Write pairing.json")
    assert "gh release delete" in launchers  # a leftover draft is replaced, never patched with --clobber
    assert "--clobber" not in launchers
    assert "return_run_details=true" in jobs["registries"] and "headSha" in jobs["registries"]
    assert "shell: bash" in (GITHUB / "workflows" / "release.yml").read_text().split("\njobs:\n")[0]  # pipefail for every step
    assert "--source-ref" in jobs["publish"] and "--source-digest" in jobs["publish"]


def test_release_refuses_a_package_tag_on_another_commit_before_the_first_publish() -> None:
    registries = release_jobs()["registries"]
    first_check = registries.index("already exists on another commit")
    assert first_check < registries.index("/dispatches") and first_check < registries.index("git push")


def test_release_reads_remote_tags_so_that_only_exit_two_means_absent() -> None:
    text = (GITHUB / "workflows" / "release.yml").read_text()
    assert "if git ls-remote" not in text  # a network failure must stop the run, not read as "no tag"
    for job in ("registries", "go-tags"):
        body = release_jobs()[job]
        assert "remote_tag_exists()" in body and '2) return 1' in body and "remote_tag_exists \"$tag\"" in body, job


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
    release = 'CAPSULE_VIEWER_RELEASE="$(node -p "require(\'./package.json\').version")"'
    assert f"export {release}\n" in step and step.index("export ") < step.index("npm run build")
    assert f"run: {release} npm test -- --shard=" in text  # the tests build the page script too

def test_prepare_redraws_the_goldens_that_quote_the_viewers_version() -> None:
    # prepare moves viewerVersion; the receipt goldens quote it, so the same step redraws them (no hand edits).
    text = (GITHUB / "workflows" / "prepare-release.yml").read_text()
    step = text[text.index("- name: Raise every company package"):text.index("- name: Bump the version")]
    assert step.index("release_plan.py prepare") < step.index("npm ci") < step.index("report/viewer/scripts/regen-goldens.sh --pages") \
        < step.index("changelog_fragments.py fold")
    assert "actions/setup-node@" in text[:text.index("- name: Raise every company package")]


def test_release_builds_attests_and_pairs_every_launcher_without_capsule_cli() -> None:
    jobs = release_jobs()
    text = (GITHUB / "workflows" / "release.yml").read_text()
    launchers = re.search(r"(?m)^LAUNCHERS=\((.*?)\)$", (ROOT / "plugin/go/scripts/release-build.sh").read_text(), re.S).group(1).split()
    assert len(launchers) == 11
    attest = jobs["launchers"].split("Attest build provenance of the assets")[1].split("Attach the attestation bundle")[0]
    for launcher in launchers:
        assert f"plugin/go/dist/{launcher}-*" in attest, launcher  # every launcher is attested by this workflow
    # No capsule-cli pin, version or launcher flag: the eight that were capsule-cli's are built here (#1297).
    assert "capsule-cli/" not in jobs["build"] and "CLI_VERSION" not in text and "--cli-version" not in text and "--cli-launcher" not in text
    assert "RELEASE_BUILD_LAUNCHERS_ONLY=1 scripts/release-build.sh" in jobs["launchers"]  # bundles, release set: the script's list
    assert "RELEASE_BUILD_LAUNCHERS_ONLY=1 scripts/release-build.sh" in jobs["build"]  # the handshake names and versions


def test_release_checks_the_viewer_page_runtime_before_approval_and_npm_is_built_with_its_pin() -> None:
    jobs = release_jobs()
    assert "go-release-check.sh" in jobs["viewer-check"] and "--dry-run" in jobs["viewer-check"]
    assert "viewer-check" in re.search(r"(?m)^    needs: \[?([a-z, -]+?)\]?$", jobs["approve"]).group(1)
    publish = (GITHUB / "workflows" / "publish-ts.yml").read_text()
    assert publish.index("go-release-check.sh --print-pin") < publish.index("CAPSULE_VIEWER_PIN_COMMIT: ${{ steps.pin.outputs.commit }}")
    assert "git rev-parse HEAD | cut" not in publish  # the bundle names the recorded commit, not the tag's


def test_the_release_notes_are_read_from_the_tagged_commit_and_hold_no_draft_marker() -> None:
    text = (GITHUB / "workflows" / "release.yml").read_text()
    launchers = release_jobs()["launchers"]
    # The notes are a string of the workflow file itself, and the draft is created by the run of the tag's own commit
    # (checkout without a ref), so the published notes are the tagged commit's.
    assert 'notes="' in launchers and "ref:" not in launchers.split("Check out repository")[1].split("- ")[0]
    assert "(wording for" not in text and "wording for Sherlock" not in text
    block = "\n".join(line.strip() for line in launchers[launchers.index('notes="'):launchers.index("flags=()")].splitlines())
    rendered = subprocess.run(["bash", "-euc", "VERSION=9.8.7 CORE_VERSION=v6.5.4 GITHUB_REPOSITORY=o/r\n" + block + 'printf "%s" "$notes"'],
                              capture_output=True, text=True, check=True).stdout
    # What every release's text must hold, not the prose of one release: the next release rewrites what is new.
    paragraphs = rendered.split("\n\n")
    assert paragraphs[0].startswith("actionstate 9.8.7: ") and "capsulectl v6.5.4" in paragraphs[0]
    assert "$VERSION" not in rendered and "$CORE_VERSION" not in rendered
    assert sum(p.startswith("Install the core capsulectl-v6.5.4-OS-ARCH") for p in paragraphs) == 1
    assert "set that pin again after this upgrade" in rendered
    # Every plugin file the install steps name is this release's.
    assert "capsulectl-book-9.8.7-OS-ARCH" in rendered and "capsulectl-deal-9.8.7-OS-ARCH" in rendered
    assert not re.search(r"capsulectl-(?:book|deal|actionstate)-v?(?!9\.8\.7)\d+\.\d+\.\d+", rendered)
    # Only text true for every release is here (actionstate#4061): the publisher adds what changed. So the body
    # names no version but this release's and its core's, and carries no per-release section.
    assert not re.search(r"\*\*(?:What is new|What changed|Fixed|Known limit|Do this first)", rendered)
    versions = re.compile(r"(?<![\w.])v?\d+\.\d+\.\d+(?!\.?\w)")
    assert versions.findall("Update capsulectl to v0.1.27. See capsulectl/v0.1.28, since 0.45.0.") == ["v0.1.27", "v0.1.28", "0.45.0"]
    assert set(versions.findall(rendered)) <= {"9.8.7", "v6.5.4"}
    # A reader of the block is warned before the command that replaces the actionstate.ai page's plugin.
    assert rendered.index("installed the plugins through actionstate.ai") < rendered.index("install ./capsulectl-actionstate-")
    # The install commands run as typed (actionstate#4068): a path for plugin install, and the archives as their own step.
    commands = [line.strip() for line in rendered.splitlines() if line.strip().startswith("capsulectl plugin install ")]
    assert commands and all(c.split()[3].startswith("./") for c in commands)
    for archive in ("standard-history", "deal-view", "actionstate-view"):
        assert f"tar -xzf {archive}-9.8.7.tar.gz -C $HOME/.local/lib/capsulectl/plugins" in rendered


def test_the_old_identity_check_names_a_release_built_under_the_old_name() -> None:
    text = (GITHUB / "workflows" / "release.yml").read_text()
    step = text.split("- name: Verify the previous release, an old one")[1].split("- name: Verify the newest earlier release")[0]
    # Not the newest capsulectl release: v0.1.21 was built after the rename and names the new repository.
    assert "old=capsulectl/v0.1.19\n" in step and "gh release list" not in step
    assert "--repo action-state-group/evidencebook " in step
    # The newest earlier release (never a draft, never this one) is checked under the current name.
    step = text.split("- name: Verify the newest earlier release")[1].split("- name: Publish the GitHub release")[0]
    assert "--exclude-drafts" in step and 'select(. < (' in step and '--repo "$GITHUB_REPOSITORY" --signer-workflow' in step


def test_the_engine_tag_workflow_and_the_company_release_cannot_run_at_once() -> None:
    engine = (GITHUB / "workflows" / "release-engine.yml").read_text()
    company = (GITHUB / "workflows" / "release.yml").read_text()
    assert "concurrency:\n  group: go-module-tags\n  cancel-in-progress: false\n  queue: max" in engine
    assert "group: ${{ github.event_name == 'push' && 'go-module-tags' || format('release-{0}', github.ref) }}\n" \
        "  cancel-in-progress: false\n  queue: max\n" in company


def test_the_engine_tag_workflow_writes_one_tag_after_the_check_and_the_approval() -> None:
    text = (GITHUB / "workflows" / "release-engine.yml").read_text()
    check, tag = text.split("\n  tag:\n")[0], text.split("\n  tag:\n")[1].split("\n  verify:\n")[0]
    assert "workflow_dispatch" in check and "push:" not in check and "if: github.ref == 'refs/heads/main'" in check
    assert "contents: write" not in check and text.count("contents: write") == 1 and "contents: write" in tag
    assert "needs: check" in tag and "environment: engine-go-release" in tag
    assert tag.index("release_plan.py engine-tag") < tag.index('gh api -X POST "repos/$GITHUB_REPOSITORY/git/refs"')
    assert text.count("git/refs") == 1 and "git push" not in text
    # The inputs reach a shell only as environment variables, never spliced into a script.
    assert [line.strip() for line in text.splitlines() if "inputs." in line] == ["TAG: ${{ inputs.tag }}", "SHA: ${{ inputs.sha }}"]


def test_the_release_branch_check_runs_mains_checker_on_pull_requests_into_release_branches():
    text = (GITHUB / "workflows" / "release-branch.yml").read_text()
    assert 'branches: ["release/v*"]' in text and "ref: main" in text
    assert 'release_plan.py release-pr --base "origin/$BASE" --head "$HEAD_SHA"' in text
    prepare = (GITHUB / "workflows" / "prepare-release.yml").read_text()
    assert 'branch_version="${GITHUB_REF#refs/heads/release/v}"' in prepare


@pytest.mark.parametrize("workflow", ["viewer", "engine", "capsulectl", "skills"])
def test_the_workflows_a_release_reads_runs_of_also_run_on_a_push_to_a_release_branch(workflow):
    text = (ROOT / ".github/workflows" / f"{workflow}.yml").read_text()
    assert '  push:\n    branches: [main, "release/v*"]' in text
