# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#342 (carried by #340): the RUNBOOK's header is the one place for the pins a person's install uses, so
the set-up script (setup.sh, #364) and the code's own pins must agree with it; the ard-demo CI job and scripts/skills-check.sh pin
none of ours and follow main instead, recording the commits (#513, #892)."""
from __future__ import annotations

import importlib.metadata
import importlib.util
import re
import subprocess
import sys
from pathlib import Path

import envhelp

HERE = Path(__file__).resolve().parents[1]
RUNBOOK = (HERE / "RUNBOOK.md").read_text()
HEADER = next(line for line in RUNBOOK.splitlines() if line.startswith("This guide runs evidencebook-skills main."))
SETUP = (HERE / "setup.sh").read_text()
CI = (HERE.parents[1] / ".github" / "workflows" / "skills.yml").read_text()


PINS = (HERE.parents[1] / "examples/release-set.pin").read_text()


def _pin(name: str) -> str:
    """A version examples/release-set.pin names (``name=value``)."""
    m = re.search(rf"^{name}=(\S+)$", PINS, re.M)
    assert m, f"examples/release-set.pin names no {name}"
    return m.group(1)


def test_setup_resolves_what_is_ours_when_it_runs_and_the_header_pins_none_of_it():
    """evidencebook-skills#513: capsulectl, evidencebook, capsule-cli and capsule-engine are resolved by setup.sh when it
    runs (the latest published releases, or main with --main), so neither setup.sh nor the header holds a pin of them;
    only third-party versions stay fixed, and the header is where they are. A release's capsule-engine is an asset of the
    capsulectl release: its name and digest are resolved too (ENGINE_ASSET, ENGINE_DIGEST), and no engine tag is."""
    for name in ("RELEASE_SET", "ENGINE_ASSET", "ENGINE_DIGEST", "EVIDENCEBOOK_COMMIT", "CAPSULE_CLI_COMMIT", "CAPSULE_ENGINE_COMMIT"):
        assert re.search(rf'^{name}=""$', SETUP, re.M), f"setup.sh fixes {name}"
    assert not re.search(r"\b[0-9a-f]{40}\b", SETUP), "setup.sh holds a commit"
    assert "resolve_release_set" in SETUP and "examples/ard/release_set.sh" in SETUP
    assert "CAPSULE_ENGINE_TAG" not in SETUP, "a release's engine is its asset, not a go/ tag"
    assert "not pinned here" in HEADER and "newest published release set" in HEADER
    assert not re.search(r"capsulectl v\d+\.\d+\.\d+, installed from", HEADER)


def test_ci_runs_main_of_the_four_dependencies():
    """evidencebook-skills#513, #525: our own runs (CI included) build evidencebook, capsule-evidence's capsulectl and capsule-engine from
    their main, with the viewer of that evidencebook checkout (report/viewer) under the deal plugin and as the History page's script, and record the commits;
    the header's pins are the release set a person outside Action State installs. The ard-demo job therefore carries no
    pin of those four, and no binary cache that a pin-shaped key could keep."""
    job = CI.split("  ard-demo:", 1)[1].split("\n  tau2-live:", 1)[0]
    resolve = CI.split("\n  capsule-anchor:\n", 1)[1].split("\n  ard-demo:", 1)[0]
    assert "repo in capsule-evidence;" in resolve and "ls-remote" in resolve  # evidencebook, capsule-engine and capsulectl's source are this repository or built from the module now
    assert "needs.capsule-anchor.outputs.capsule-evidence" in job, "the core is the commit the run resolved once"
    assert "repository: action-state-group/capsule-viewer" not in job, "the viewer is report/viewer of the checkout the job runs in (evidencebook#1629)"
    assert not re.search(r"(EVIDENCEBOOK_REF|CAPSULE_ENGINE_TAG|CAPSULECTL_VERSION):", job)
    assert "actions/cache" not in job.split("steps:", 1)[1], "a binary cache would serve an older main"
    assert "rev-parse HEAD" in job and "GITHUB_STEP_SUMMARY" in job, "the job must record the commits it built"
    # the plugin is built against this checkout's report/viewer and the History script comes from it, through setup.sh's own helper
    assert "examples/ard/main_viewer.sh" in job and "viewer_modfile" in job and "viewer_history_bundle" in job
    assert 'GOFLAGS="-modfile=$RUNNER_TEMP/modfile/go.mod"' in job and "ARD_VIEWER_MAIN=" in job and "GITHUB_ENV" in job
    assert "go version -m" in job and "$GITHUB_WORKSPACE/report/viewer/go" in job, "the job must check the replacement took"


def test_setup_main_mode_is_the_internal_path_and_never_falls_back():
    """setup.sh --main resolves what is ours at main and records it, the engine from engine/go of that checkout; the default resolves the newest published release set."""
    assert re.search(r"--main\) MAIN_MODE=1", SETUP) and "ARD_SETUP_MAIN" in SETUP
    assert "if [ \"$MAIN_MODE\" = 1 ]; then capsulectl_main_step; else capsulectl_step; viewer_publish; fi" in SETUP
    assert "at_commit capsule-engine" not in SETUP and 'cd "$DEMO/evidencebook/engine/go" && go build' in SETUP  # the retired repository is not cloned (#2526)
    assert "at_commit capsule-viewer" not in SETUP and 'VIEWER_DIR="$DEMO/evidencebook/report/viewer"' in SETUP  # the viewer is a folder of the evidencebook checkout (evidencebook#1629)
    assert "at_commit capsule-cli" not in SETUP and "capsule-evidence.git\" refs/heads/main" in SETUP  # the core is capsule-evidence's main, resolved by ls-remote
    assert 'at_commit evidencebook "${eb_ref:-origin/main}" built' in SETUP  # main unless ARD_EVIDENCEBOOK_REF tries a ref (#2160)
    assert "--main" in RUNBOOK and "resolved.txt" in RUNBOOK and "never falls back" in RUNBOOK
    assert "--main" in (HERE / "testbed.sh").read_text()
    assert 'DEMO="${ARD_DEMO_DIR:-$HOME/ard-demo}"' in SETUP and "ARD_DEMO_DIR" in (HERE / "testbed.sh").read_text()  # one folder for set-up, reset and pages


def test_the_code_pins_are_in_the_header():
    spec = importlib.util.spec_from_file_location("ow", HERE / "goose" / "open-windows.py")
    ow = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(ow)
    assert f"adapter {ow.ACP_PIN}" in HEADER and _pin("acp") == ow.ACP_PIN
    assert f"ln-pay-local {envhelp.LN_PAY_LOCAL_COMMIT[:7]}" in HEADER
    assert f"Goose Desktop {_pin('goose')}" in HEADER


def test_the_third_party_versions_are_written_in_release_set_pin_only():
    """evidencebook-skills#942: set-up and the window launcher read them there; neither holds a number of its own."""
    assert re.search(r'^GOOSE_VERSION=""$', SETUP, re.M) and re.search(r'^ACP_VERSION=""$', SETUP, re.M)
    launcher = (HERE / "goose" / "open-windows.py").read_text()
    assert f'"{_pin("acp")}"' not in launcher and "examples/release-set.pin" in launcher
    assert not re.search(r"^capsulectl=", PINS, re.M), "the release set's manifest names the capsulectl version"


def test_ci_and_the_local_check_follow_capsule_anchor_main_and_the_testbed_keeps_its_pin():
    """evidencebook-skills#892: the local witness and the countersigner of ard-demo's end-to-end test come from capsule-anchor
    main, resolved once per run and recorded, in CI (both legs) and in scripts/skills-check.sh; the interactive testbed keeps its own
    pin, which neither follows."""
    import testbed

    resolve = CI.split("\n  capsule-anchor:\n", 1)[1].split("\n  ard-demo:", 1)[0]
    assert "git ls-remote https://github.com/action-state-group/capsule-anchor.git refs/heads/main" in resolve
    assert "GITHUB_OUTPUT" in resolve and "GITHUB_STEP_SUMMARY" in resolve and "::error::" in resolve
    job = CI.split("\n  ard-demo:", 1)[1].split("\n  tau2-live:", 1)[0]
    assert re.search(r"needs: \[[^\]]*capsule-anchor", job) and "CAPSULE_ANCHOR_SHA: ${{ needs.capsule-anchor.outputs.sha }}" in job
    assert "LOCAL_WITNESS" not in job and not re.search(r"\b[0-9a-f]{40}\b", re.sub(r"(?m)^.*uses: .*$", "", job)), "ard-demo pins a capsule-anchor commit"
    # the witness's source and its start script are the one checkout at the run's commit
    assert re.search(r"repository: action-state-group/capsule-anchor\n\s+ref: \$\{\{ env.CAPSULE_ANCHOR_SHA \}\}\n", job)
    assert "bash .deps/capsule-anchor/ci/local-witness/start.sh" in job and "PIP_NO_CACHE_DIR=1" in job
    # the countersigner: a fresh install of that commit in both legs, checked, and handed to the end-to-end tests
    cs = job.split("id: countersigner", 1)[1].split("\n      - name:", 1)[0]
    assert "if:" not in cs.split("run: |", 1)[0], "both legs install the countersigner"
    assert "--no-cache-dir" in cs and "capsule-anchor@$CAPSULE_ANCHOR_SHA" in cs and "direct_url.json" in cs
    assert "ARD_COUNTERSIGN_PYTHON=" in cs and "GITHUB_ENV" in cs
    assert "steps.countersigner.outcome == 'success'" in job.split("id: hosted-e2e", 1)[1]
    assert job.index("id: countersigner") < job.index("both deals end to end (the local witness)")
    # nothing that needs no capsule-anchor waits on it: the job runs after a failed resolve, and the demo's tests and the
    # hosted probe are gated on the build alone, so a failed install never skips them
    assert "if: ${{ !cancelled() && needs.changes.outputs.run == 'true' }}" in job.split("steps:", 1)[0]
    for step in ("name: the demo's tests", "id: probe"):
        gate = re.search(r"\n\s+if: (.*)\n", job.split(step, 1)[1].split("run: |", 1)[0]).group(1)
        assert "!cancelled() && steps.build.outcome == 'success'" in gate and "countersigner" not in gate, step

    check = (HERE.parents[1] / "scripts" / "skills-check.sh").read_text()
    body = check.split("\njob_ard_demo() {", 1)[1].split("\n}\n", 1)[0]
    assert "anchor_sha=$(main_sha capsule-anchor)" in body and body.count("main_sha capsule-anchor") == 1
    assert 'local_witness "$wdir" "$anchor_sha"' in body and "--no-cache" in body and "capsule-anchor@$anchor_sha" in body
    assert 'ARD_COUNTERSIGN_PYTHON="$cpy/bin/python"' in body and "direct_url.json" in body
    assert "LOCAL_WITNESS" not in check and "ANCHOR_REF" not in check

    # the testbed checks out and starts its own pin, never main, and CI starts that pin too (actionstate#4171)
    assert re.fullmatch(r"[0-9a-f]{40}", testbed.CAPSULE_ANCHOR_PIN)
    step = job.split("name: the witness the testbed pins takes a stamp", 1)[1].split("\n      - name:", 1)[0]
    assert "ARD_PINNED_WITNESS=1" in step and "tests/test_pinned_witness.py" in step
    src = (HERE / "testbed.py").read_text()
    assert '"checkout", "--quiet", "--detach", CAPSULE_ANCHOR_PIN]' in src
    assert 'f"{CAPSULE_ANCHOR_PIN}:ci/local-witness/start.sh"' in src


def test_tau2_live_follows_the_latest_release_for_readers_and_main_for_ci():
    """tau2-live's README resolves the latest published capsulectl release when run, for a person outside Action State;
    its CI job and ard-demo's build main instead (#513, test above and below)."""
    job = CI.split("\n  tau2-live:", 1)[1].split("\n  macos-bash3:", 1)[0]
    assert "repository: action-state-group/capsule-cli" not in job and "scripts/build-core-main.sh" in job, "the core is built from capsule-evidence's main"
    assert not re.search(r"(CAPSULECTL_VERSION|CAPSULE_ENGINE_REF):", job)
    tau2 = (HERE.parent / "tau2-live" / "README.md").read_text()
    assert "sort -V -r" in tau2 and "curl -fsSLO $EB/capsule-engine-$V-$P" in tau2 and "action-state-group/capsule-engine" not in tau2 and "@latest" not in tau2 and not re.search(r"V=v\d", tau2), \
        "tau2-live's README resolves the latest release, with its own engine, when it runs, never a fixed one"


def test_the_countersigner_is_the_header_capsule_anchor():
    import countersigner

    assert f"capsule-anchor {countersigner.ANCHOR_REF[:7]} " in HEADER


def test_fast_ci_follows_the_siblings_main():
    """evidencebook-skills#513: skills.yml's jobs build or check out the siblings at main and print the commits; the pins that
    stays is the judge pin in scripts/skills-requirements.txt, tied to something that must not move with main."""
    fast = (HERE.parents[1] / ".github" / "workflows" / "skills.yml").read_text()
    assert not re.search(r"(?m)^\s+[A-Z_]+_REF: [0-9a-f]{40}", fast), "skills.yml pins a sibling"
    assert not re.search(r"CAPSULECTL_VERSION|CAPSULE_CLI_REF|EVIDENCEBOOK_REF", fast)
    # AAC alone is held, at .github/aac-ref: the release go.mod requires (capsule-evidence#1167)
    assert re.search(r"repository: action-state-group/agent-action-capsule\n\s+ref: \$\{\{ env\.AAC_REF \}\}\n", fast) and ".github/aac-ref" in fast
    assert "action-state-group/capsule-cli" not in fast and "scripts/build-core-main.sh" in fast, "the core is built from capsule-evidence's main"
    assert "GITHUB_STEP_SUMMARY" in fast


def test_setup_checks_the_versions_it_installs():
    """The install and venv_ready read one list, VENV_PINS, so a moved pin cannot leave the check behind: a fresh
    install would then fail after it worked, and an old environment would never be updated."""
    assert 'pip install -q cryptography pyyaml rfc8785 "${VENV_PINS[@]}"' in SETUP
    ready = SETUP[SETUP.index("venv_ready() {") : SETUP.index("engine_and_venv_step() {")]

    def check(pin: str) -> int:
        script = f'VPY="$1"; VENV_PINS=("$2")\n{ready}\nvenv_ready'
        return subprocess.run(["bash", "-c", script, "bash", sys.executable, pin], check=False).returncode

    assert check(f"pytest=={importlib.metadata.version('pytest')}") == 0
    assert check("pytest==0") != 0
    assert check("no-such-package==1") != 0


def test_every_place_installs_the_versions_setup_installs():
    """The hosted sellers' image, the CI jobs and scripts/skills-check.sh test the versions a person's set-up installs: every
    install that names one of VENV_PINS' packages pins it to setup.sh's version, and pins the three all of them need."""
    pins = dict(p.split("==") for p in re.findall(r'"([^"]+==[^"]+)"', re.search(r"^VENV_PINS=\((.*)\)$", SETUP, re.M).group(1)))
    needed = {"mcp", "agent-action-capsule", "scitt-cose"}
    assert set(pins) == needed | {"dns-aid"}
    named = re.compile(rf"(?<![\w./-])({'|'.join(map(re.escape, pins))})(?![\w./-])(?:==([\w.]+))?")
    root = HERE.parents[1]
    installs = [("examples/ard/hosted/requirements.txt", re.sub(r"(?m)^#.*$", "", (root / "examples/ard/hosted/requirements.txt").read_text()))]
    for path, count in ((".github/workflows/skills.yml", 4), (".github/workflows/r1-surfaces.yml", 1), ("scripts/skills-check.sh", 3)):
        lines = [line for line in (root / path).read_text().splitlines() if re.search(r"pip.install|\$\(venv ", line) and named.search(line)]
        assert len(lines) == count, f"{path}: {len(lines)} installs of the demo's packages, this test knows {count}"
        installs += [(path, line) for line in lines]
    for path, text in installs:
        found = dict(named.findall(text))
        assert needed <= set(found), f"{path} leaves out {needed - set(found)}: {text.strip()}"
        wrong = {name: version for name, version in found.items() if version != pins[name]}
        assert not wrong, f"{path} installs {wrong}, setup.sh's VENV_PINS {pins}: {text.strip()}"
