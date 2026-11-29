# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#342 (carried by #340): the RUNBOOK's header is the one place for the pins, so the set-up script
(setup.sh, #364), the ard-demo CI job and the code's own pins must agree with it."""
from __future__ import annotations

import importlib.util
import re
from pathlib import Path

import envhelp

HERE = Path(__file__).resolve().parents[1]
RUNBOOK = (HERE / "RUNBOOK.md").read_text()
HEADER = next(line for line in RUNBOOK.splitlines() if line.startswith("This guide runs evidencebook-skills main."))
SETUP = (HERE / "setup.sh").read_text()
CI = (HERE.parents[1] / ".github" / "workflows" / "tests.yml").read_text()


def _pin(name: str) -> str:
    """A pin setup.sh sets at its top (``NAME=value``)."""
    m = re.search(rf"^{name}=(\S+)$", SETUP, re.M)
    assert m, f"setup.sh sets no {name}"
    return m.group(1)


def test_setup_resolves_what_is_ours_when_it_runs_and_the_header_pins_none_of_it():
    """evidencebook-skills#513: capsulectl, evidencebook, capsule-cli and capsule-engine are resolved by setup.sh when it
    runs (the latest published releases, or main with --main), so neither setup.sh nor the header holds a pin of them;
    only third-party versions stay fixed, and the header is where they are."""
    for name in ("CAPSULECTL_VERSION", "CAPSULE_ENGINE_TAG", "EVIDENCEBOOK_COMMIT", "CAPSULE_CLI_COMMIT", "CAPSULE_ENGINE_COMMIT"):
        assert re.search(rf'^{name}=""$', SETUP, re.M), f"setup.sh fixes {name}"
    assert not re.search(r"\b[0-9a-f]{40}\b", SETUP), "setup.sh holds a commit"
    assert "resolve_latest_release" in SETUP and "scripts/latest_release.sh" in SETUP
    assert "not pinned here" in HEADER and "latest published capsulectl release" in HEADER
    assert not re.search(r"capsulectl v\d+\.\d+\.\d+, installed from", HEADER)


def test_ci_runs_main_of_the_four_dependencies():
    """evidencebook-skills#513, #525: our own runs (CI included) build evidencebook, capsule-cli and capsule-engine from
    their main, with capsule-viewer main under the deal plugin and as the History page's script, and record the commits;
    the header's pins are the release set a person outside Action State installs. The ard-demo job therefore carries no
    pin of those four, and no binary cache that a pin-shaped key could keep."""
    job = CI.split("  ard-demo:", 1)[1].split("\n  tau2-live:", 1)[0]
    for repo in ("evidencebook", "capsule-cli", "capsule-engine", "capsule-viewer"):
        assert re.search(rf"repository: action-state-group/{repo}\n\s+ref: main\n", job), f"ard-demo does not check out {repo} at main"
    assert not re.search(r"(EVIDENCEBOOK_REF|CAPSULE_ENGINE_TAG|CAPSULECTL_VERSION):", job)
    assert "actions/cache" not in job.split("steps:", 1)[1], "a binary cache would serve an older main"
    assert "rev-parse HEAD" in job and "GITHUB_STEP_SUMMARY" in job, "the job must record the commits it built"
    # the plugin is built against the capsule-viewer checkout and the History script comes from it, through setup.sh's own helper
    assert "demo/ard/main_viewer.sh" in job and "viewer_modfile" in job and "viewer_history_bundle" in job
    assert 'GOFLAGS="-modfile=$RUNNER_TEMP/modfile/go.mod"' in job and "ARD_VIEWER_MAIN=" in job and "GITHUB_ENV" in job
    assert "go version -m" in job and "$GITHUB_WORKSPACE/.deps/capsule-viewer/go" in job, "the job must check the replacement took"


def test_setup_main_mode_is_the_internal_path_and_never_falls_back():
    """setup.sh --main resolves the three repositories at origin/main and records them; the default resolves the latest published releases."""
    assert re.search(r"--main\) MAIN_MODE=1", SETUP) and "ARD_SETUP_MAIN" in SETUP
    assert "if [ \"$MAIN_MODE\" = 1 ]; then capsulectl_main_step; else capsulectl_step; fi" in SETUP
    for repo in ("evidencebook", "capsule-cli", "capsule-engine", "capsule-viewer"):
        assert f"at_commit {repo} origin/main built" in SETUP
    assert "--main" in RUNBOOK and "resolved.txt" in RUNBOOK and "never falls back" in RUNBOOK
    assert "--main" in (HERE / "testbed.sh").read_text()
    assert 'DEMO="${ARD_DEMO_DIR:-$HOME/ard-demo}"' in SETUP and "ARD_DEMO_DIR" in (HERE / "testbed.sh").read_text()  # one folder for set-up, reset and pages


def test_the_code_pins_are_in_the_header():
    spec = importlib.util.spec_from_file_location("ow", HERE / "goose" / "open-windows.py")
    ow = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(ow)
    assert f"adapter {ow.ACP_PIN}" in HEADER and _pin("ACP_VERSION") == ow.ACP_PIN
    assert f"ln-pay-local {envhelp.LN_PAY_LOCAL_COMMIT[:7]}" in HEADER
    assert f"Goose Desktop {_pin('GOOSE_VERSION')}" in HEADER


def test_the_testbed_starts_the_witness_the_local_check_starts():
    # one witness release for the testbed's local witness and the local check's and CI's local leg (#371, #378): moved
    # together; scripts/check.sh reads them from tests.yml's ard-demo job
    import testbed

    pins = dict(re.findall(r"(?m)^      (LOCAL_WITNESS(?:_START)?_REF): ([0-9a-f]{40})", CI.split("ard-demo:", 1)[1]))
    assert pins == {"LOCAL_WITNESS_REF": testbed.CAPSULE_ANCHOR_PIN, "LOCAL_WITNESS_START_REF": testbed.LOCAL_WITNESS_START_PIN}


def test_tau2_live_follows_the_latest_release_for_readers_and_main_for_ci():
    """tau2-live's README resolves the latest published capsulectl release when run, for a person outside Action State;
    its CI job and ard-demo's build main instead (#513, test above and below)."""
    job = CI.split("\n  tau2-live:", 1)[1]
    for repo in ("evidencebook", "capsule-cli", "capsule-engine"):
        assert re.search(rf"repository: action-state-group/{repo}\n\s+ref: main\n", job), repo
    assert not re.search(r"(CAPSULECTL_VERSION|CAPSULE_ENGINE_REF):", job)
    tau2 = (HERE.parent / "tau2-live" / "README.md").read_text()
    assert "sort -V -r" in tau2 and "capsule-engine@$E" in tau2 and "@latest" not in tau2 and not re.search(r"V=v\d", tau2), \
        "tau2-live's README resolves the latest release and engine tag when it runs, never a fixed one"


def test_the_countersigner_is_the_header_capsule_anchor():
    import countersigner

    assert f"capsule-anchor {countersigner.ANCHOR_REF[:7]} " in HEADER


def test_fast_ci_follows_the_siblings_main():
    """evidencebook-skills#513: fast.yml's jobs build or check out the siblings at main and print the commits; the pins that
    stay are the witness release the hosted witness runs (tests.yml LOCAL_WITNESS_*) and the judge pin in requirements.txt,
    each tied to something that must not move with main."""
    fast = (HERE.parents[1] / ".github" / "workflows" / "fast.yml").read_text()
    assert not re.search(r"(?m)^\s+[A-Z_]+_REF: [0-9a-f]{40}", fast), "fast.yml pins a sibling"
    assert not re.search(r"CAPSULECTL_VERSION|AAC_REF|CAPSULE_CLI_REF|EVIDENCEBOOK_REF", fast)
    for repo in ("agent-action-capsule", "capsule-engine", "evidencebook", "capsule-cli"):
        assert re.search(rf"repository: action-state-group/{repo}\n\s+ref: main\n", fast), repo
    assert "GITHUB_STEP_SUMMARY" in fast
