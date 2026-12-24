# SPDX-License-Identifier: Apache-2.0
"""The deploy workflow is a security surface (DESIGN.md "Redeploy workflow"): started by hand only, a permissions block, actions
pinned to commits, no input in a run line, a protected environment, keyless auth."""
import hashlib
import json
import os
import re
import shutil
import subprocess
from pathlib import Path

import pytest

yaml = pytest.importorskip("yaml")
WF = Path(__file__).resolve().parents[4] / ".github" / "workflows" / "hosted-sellers-deploy.yml"


def load():
    return yaml.safe_load(WF.read_text())


def test_only_a_manual_trigger_and_no_default_permissions():
    d = load()
    on = d.get("on", d.get(True))
    assert list(on) == ["workflow_dispatch"]
    assert d["permissions"] == {}
    job = d["jobs"]["deploy"]
    assert job["permissions"] == {"contents": "read", "id-token": "write"}
    assert job["environment"] == "hosted-sellers"
    assert d["jobs"]["resolve"]["permissions"] == {"contents": "read"} and "environment" not in d["jobs"]["resolve"]
    assert job["needs"] == "resolve"
    assert d["concurrency"]["cancel-in-progress"] is False
    # the cases service queues apart from the sellers: a cases run awaiting approval never holds a sellers deploy
    assert d["concurrency"]["group"] == "hosted-sellers-deploy${{ inputs.sellers == 'cases' && '-cases' || '' }}"


def test_every_action_is_pinned_to_a_commit():
    uses = [s["uses"] for j in load()["jobs"].values() for s in j["steps"] if "uses" in s]
    assert uses and all(re.fullmatch(r"[\w./-]+@[0-9a-f]{40}", u) for u in uses)


def test_no_input_or_untrusted_value_reaches_a_run_line():
    for j in load()["jobs"].values():
        for s in j["steps"]:
            assert "${{" not in s.get("run", ""), s.get("name")


def test_auth_is_keyless_and_nothing_is_a_secret():
    text = WF.read_text()
    assert "credentials_json" not in text and "secrets." not in text
    assert "workload_identity_provider" in text and "vars.HOSTED_WIF_PROVIDER" in text


def test_it_never_deploys_a_service_that_does_not_exist_yet():
    text = WF.read_text()
    assert "services describe" in text and "first deploy" in text


def test_the_approved_commit_is_fixed_before_approval_and_the_build_precedes_authentication():
    d = load()
    out = d["jobs"]["resolve"]["outputs"]["sha"]
    assert "steps.sha.outputs.sha" in out
    deploy = d["jobs"]["deploy"]["steps"]
    assert deploy[0]["with"]["ref"] == "${{ needs.resolve.outputs.sha }}"
    names = [s.get("name", s.get("uses", "")) for s in deploy]
    build = next(i for i, n in enumerate(names) if n.startswith("Build the image"))
    auth = next(i for i, n in enumerate(names) if "google-github-actions/auth" in n)
    assert build < auth  # the image build never sees the credential file the auth action writes


def test_the_credential_file_is_kept_out_of_the_image_context():
    ignore = (WF.parents[2] / "examples" / "ard" / "hosted" / "Dockerfile.dockerignore").read_text().split()
    assert "gha-creds-*.json" in ignore and "**/gha-creds-*.json" in ignore


def test_the_ci_image_job_builds_and_smokes_but_never_pushes_or_authenticates():
    d = yaml.safe_load((WF.parent / "skills.yml").read_text())
    job = d["jobs"]["hosted-image"]
    text = " ".join(str(s.get("run", "")) + str(s.get("uses", "")) for s in job["steps"])
    assert "smoke.sh" in text and "docker build" in text
    for bad in ("docker push", "gcloud", "google-github-actions", "secrets.", "id-token"):
        assert bad not in text and bad not in str(job.get("permissions", ""))
    assert "permissions" not in job or job["permissions"] in (None, {"contents": "read"})  # the workflow's read-only default


def test_every_deployed_service_is_labeled_and_runs_as_the_bucket_only_account():
    text = WF.read_text()
    assert "--labels app=ard-demo" in text
    assert 'RUNTIME_SA: ard-seller-runtime@fluxxom.iam.gserviceaccount.com' in text and '--service-account "$RUNTIME_SA"' in text
    deploy = (WF.parents[2] / "examples" / "ard" / "hosted" / "DEPLOY.md").read_text()
    assert deploy.count("--labels app=ard-demo") >= 3 and deploy.count("--service-account ard-seller-runtime@") >= 2


def test_every_shell_variable_the_deploy_step_uses_is_assigned_before_it_is_used():
    """`set -u` makes an unset variable fatal: a deploy that edited the script and lost an assignment failed on every run."""
    step = next(s["run"] for s in load()["jobs"]["deploy"]["steps"] if s.get("name", "").startswith("Redeploy each service"))
    for var in ("hosts", "prev"):
        first_use = step.index(f"${var}") if f"${var}" in step else step.index(f"${{{var}")
        assert step.index(f"{var}=") < first_use, var


def test_the_redeploy_never_lets_two_revisions_run_at_once():
    """Two instances stamping one book split it from the witness's chain for good: the service is switched off, drained, deployed
    with no traffic, given its traffic, and only then switched back on to automatic scaling. A failed run leaves it switched off."""
    step = next(s["run"] for s in load()["jobs"]["deploy"]["steps"] if s.get("name", "").startswith("Redeploy each service"))
    loop = step[step.index("for s in $SELLERS"):]
    order = [loop.index(m) for m in ('--scaling=0', "sleep 180", "gcloud run deploy", "--no-traffic", "--to-latest", "--scaling=auto")]
    assert order == sorted(order) and len(set(order)) == 6, order
    assert "--scaling=auto" not in loop[loop.index("gcloud run deploy"):loop.index("--to-latest")]  # not in the deploy itself
    rollback = step[step.index("rollback()"):step.index("trap ")]
    assert rollback.index("--scaling=0") < rollback.index("--to-revisions")  # disabled before the old revision gets its traffic back
    assert "--scaling=auto" not in rollback  # a failed run does not switch the old revision back on


def test_the_drain_wait_outlasts_the_code_bound_on_a_request():
    import re
    import books
    step = next(s["run"] for s in load()["jobs"]["deploy"]["steps"] if s.get("name", "").startswith("Redeploy each service"))
    waits = [int(w) for w in re.findall(r"^\s*sleep (\d+)$", step, re.M)]
    # the request deadline, the wedge exit (1 s), the HTTP timeout (120 s) and the stop signal's 10 s: a writer is gone before the wait ends
    assert len(waits) == 2 and min(waits) > max(books.REQUEST_S + 1, 120) + 10 + 30  # the deploy's drain and the rollback's


def run_of(job, step_id_or_name):
    return next(s["run"] for s in load()["jobs"][job]["steps"] if s.get("id") == step_id_or_name or s.get("name") == step_id_or_name)


def bash(script, cwd, fakes, **env):
    """One step's script as the runner runs it, with `fakes` (name to bash body) first on PATH. Nothing reaches a cloud."""
    bin_ = cwd / "bin"
    bin_.mkdir(exist_ok=True)
    for name, body in fakes.items():
        (bin_ / name).write_text(f"#!/usr/bin/env bash\n{body}\n")
        (bin_ / name).chmod(0o755)
    return subprocess.run([shutil.which("bash"), "-c", script], cwd=cwd, capture_output=True, text=True, timeout=60,
                          env={"PATH": f"{bin_}{os.pathsep}{os.environ['PATH']}", **env})


ENGINE_DIGEST = "d" * 64
SET_DIGEST = "f" * 64
RECORD = "\n".join(["evidencebook-skills: " + "a" * 40, "release-set: 7 " + SET_DIGEST, "capsulectl: v1.2.3",
                    "capsule-cli: " + "b" * 40, "evidencebook: " + "c" * 40,
                    "capsule-engine: capsule-engine-v1.2.3-linux-amd64 " + ENGINE_DIGEST])


def stand_in_set(root, assets, core="capsule-cli", ctl_tag="capsulectl/v1.2.3"):
    """A repository root whose pinned set is a stand-in: the helper's calls the resolve step makes. ``core`` names the
    component the set carries the capsulectl core under: capsule-cli (sets 1 to 5) or capsule-evidence-capsulectl (from set 6)."""
    (root / "examples" / "ard").mkdir(parents=True)
    (root / "set.json").write_text(json.dumps({"components": {
        core: {"commit": "b" * 40, "tag": "capsulectl/v0.9.9" if core != "capsule-cli" else "v1.2.3"},
        "capsulectl": {"commit": "c" * 40, "tag": ctl_tag, "assets": assets}}}))
    (root / "examples" / "ard" / "release_set.sh").write_text(
        'rs_pin() { if [ "$1" = release_set ]; then echo 7; else echo ' + SET_DIGEST + '; fi; }\n'
        'rs_pinned() { cp set.json "$1"; }\n'
        "rs_get() { python3 -c 'import json,sys\nv=json.load(open(sys.argv[1]))\nfor k in sys.argv[2].split(\".\"): v=v[k]\nprint(v)' \"$1\" \"$2\"; }\n")


def test_the_set_is_resolved_before_the_approval_in_the_image_records_own_format(tmp_path):
    resolve = load()["jobs"]["resolve"]
    assert resolve["outputs"]["record"] == "${{ steps.release.outputs.record }}"
    # the engine asset is the linux-amd64 one, whatever else the set lists
    stand_in_set(tmp_path, {"capsule-engine-v1.2.3-darwin-arm64": "1" * 64, "capsule-engine-v1.2.3-linux-amd64": ENGINE_DIGEST})
    out, summary = tmp_path / "out", tmp_path / "summary"
    run = bash(run_of("resolve", "release"), tmp_path, {}, SHA="a" * 40, GITHUB_OUTPUT=str(out), GITHUB_STEP_SUMMARY=str(summary),
               RUNNER_TEMP=str(tmp_path))
    assert run.returncode == 0, run.stderr
    assert out.read_text() == f"record<<END_OF_RECORD\n{RECORD}\nEND_OF_RECORD\n"
    assert RECORD in summary.read_text()
    # the same six labels, in the same order, as the build writes into the image
    install = (WF.parents[2] / "examples" / "ard" / "hosted" / "install_release.sh").read_text()
    written = next(line for line in install.splitlines() if line.startswith('{ echo "evidencebook-skills:'))
    labels = re.findall(r'echo "([\w$-]+):', written + install.split(written)[1].splitlines()[1])
    assert [("capsule-cli" if x == "$CORE" else x) for x in labels] == [line.split(":")[0] for line in RECORD.splitlines()]
    # the engine is the release's asset, installed by the same checked download as the plugins, and no longer built from a clone
    assert '"capsule-engine-$V-$PLATFORM"' in install and "go build" not in install and "capsule-engine-$V-$PLATFORM $(sha256sum" in install
    assert "go build" not in (WF.parents[2] / "examples" / "ard" / "hosted" / "Dockerfile").read_text()


def test_a_set_that_carries_the_core_from_capsule_evidence_records_that_component_not_capsule_cli(tmp_path):
    """From set 6 the core is capsule-evidence-capsulectl (evidencebook#1928): the approved line and the image's line name it, and
    hosted/install_release.sh downloads the core from capsule-evidence's release by that entry's digest."""
    stand_in_set(tmp_path, {"capsule-engine-v1.2.3-linux-amd64": ENGINE_DIGEST}, core="capsule-evidence-capsulectl")
    out = tmp_path / "out"
    run = bash(run_of("resolve", "release"), tmp_path, {}, SHA="a" * 40, GITHUB_OUTPUT=str(out),
               GITHUB_STEP_SUMMARY=str(tmp_path / "summary"), RUNNER_TEMP=str(tmp_path))
    assert run.returncode == 0, run.stderr
    assert f"capsulectl: v1.2.3\ncapsule-evidence-capsulectl: {'b' * 40}\nevidencebook: " in out.read_text()
    assert "capsule-cli:" not in out.read_text()


def test_a_company_set_resolves_the_engine_by_the_tags_last_segment(tmp_path):
    stand_in_set(tmp_path, {"capsule-engine-v1.2.3-linux-amd64": ENGINE_DIGEST}, core="capsule-evidence-capsulectl",
                 ctl_tag="actionstate/v1.2.3")
    out = tmp_path / "out"
    run = bash(run_of("resolve", "release"), tmp_path, {}, SHA="a" * 40, GITHUB_OUTPUT=str(out),
               GITHUB_STEP_SUMMARY=str(tmp_path / "summary"), RUNNER_TEMP=str(tmp_path))
    assert run.returncode == 0, run.stderr
    assert f"capsule-engine: capsule-engine-v1.2.3-linux-amd64 {ENGINE_DIGEST}" in out.read_text()


INSTALL = WF.parents[2] / "examples" / "ard" / "hosted" / "install_release.sh"
CORE_STAND_IN = '#!/bin/bash\necho "$@" >> "$HOME/core-calls"\n'


def run_install(tmp_path, core, digest_of_core=None, company=False, launchers=(), book_and_deal=True, git="exit 0"):
    """install_release.sh against a stand-in set and stand-in GitHub: a fake curl that serves files by URL (and logs each URL),
    a fake git, and the core the set names. ``core`` is capsule-cli (sets 1 to 5) or capsule-evidence-capsulectl (from set 6).
    Returns the run, the URLs fetched and the record the image would hold."""
    root, home, bin_, www = tmp_path / "root", tmp_path / "home", tmp_path / "bin", tmp_path / "www"
    for d in (root / "examples" / "ard", home, bin_, www):
        d.mkdir(parents=True)
    host = "https://github.com/action-state-group"
    v, cv = "v1.2.3", ("v0.9.9" if core != "capsule-cli" else "v1.2.3")
    core_url = (f"{host}/capsule-evidence/releases/download/capsulectl/{cv}" if core != "capsule-cli"
                else f"{host}/capsule-cli/releases/download/{v}")
    files = {f"{core_url}/capsulectl-{cv}-linux-amd64": CORE_STAND_IN}
    ctl_tag = f"actionstate/{v}" if company else f"capsulectl/{v}"
    ctl = f"{host}/{'actionstate' if company else 'evidencebook'}/releases/download/{ctl_tag}"
    core_launchers = (f"capsulectl-book-{v}-linux-amd64", f"capsulectl-deal-{v}-linux-amd64") if book_and_deal else ()
    for name in (*core_launchers, f"capsule-engine-{v}-linux-amd64"):
        files[f"{ctl}/{name}"] = "#!/bin/bash\necho x\n"
    for name in launchers:
        files[f"{ctl}/capsulectl-{name}-{v}-linux-amd64"] = "#!/bin/bash\necho x\n"
    for name in (f"standard-history-{v}.tar.gz", f"deal-view-{v}.tar.gz"):
        files[f"{ctl}/{name}"] = "not a tarball"
    sha = lambda text: hashlib.sha256(text.encode()).hexdigest()  # noqa: E731
    assets = {u.rsplit("/", 1)[1]: sha(t) for u, t in files.items() if u.startswith(ctl)}
    core_name = f"capsulectl-{cv}-linux-amd64"
    comps = {"capsulectl": {"commit": "c" * 40, "tag": ctl_tag, "assets": assets},
             core: {"commit": "b" * 40, "tag": f"capsulectl/{cv}" if core != "capsule-cli" else v,
                    "assets": {core_name: digest_of_core or sha(files[f"{core_url}/{core_name}"])}}}
    (root / "set.json").write_text(json.dumps({"components": comps}))
    (root / "examples" / "ard" / "release_set.sh").write_text(
        'rs_pin() { if [ "$1" = release_set ]; then echo 7; else echo ' + SET_DIGEST + '; fi; }\n'
        'rs_pinned() { cp ' + str(root / "set.json") + ' "$1"; }\n'
        "rs_get() { python3 -c 'import json,sys\nv=json.load(open(sys.argv[1]))\nfor k in sys.argv[2].split(\".\"): v=v[k]\nprint(v)' \"$1\" \"$2\"; }\n")
    for url, text in files.items():
        (www / hashlib.sha256(url.encode()).hexdigest()).write_text(text)
    fakes = {"curl": f'echo "$@" >> {tmp_path}/urls; url=${{!#}}; out=; while [ $# -gt 0 ]; do [ "$1" != -o ] || out=$2; shift; done\n'
                     f'cp {www}/$(printf %s "$url" | shasum -a 256 | cut -d" " -f1) "$out"',
             "tar": "exit 0", "git": f'echo "$@" >> {tmp_path}/git-calls; {git}', "uname": 'echo x86_64', "sha256sum": "shasum -a 256 \"$@\"",
             "sleep": f'echo "$1" >> {tmp_path}/sleeps'}
    for name, body in fakes.items():
        (bin_ / name).write_text(f"#!/usr/bin/env bash\n{body}\n")
        (bin_ / name).chmod(0o755)
    (home / ".local" / "bin").mkdir(parents=True)
    plug = home / ".local" / "bin" / "capsulectl"  # the installed core is replaced by the downloaded one; plugin install is its job
    run = subprocess.run([shutil.which("bash"), str(INSTALL), str(root)], capture_output=True, text=True, timeout=60,
                         env={"PATH": f"{bin_}{os.pathsep}{os.environ['PATH']}", "HOME": str(home), "DEMO_SHA": "a" * 40,
                              "ORG": host, "TMPDIR": str(tmp_path)})
    urls = (tmp_path / "urls").read_text().split() if (tmp_path / "urls").exists() else []
    record = (home / "ard-hosted-build").read_text() if (home / "ard-hosted-build").exists() else ""
    return run, [u for u in urls if u.startswith("https://")], record, plug


@pytest.mark.parametrize("core, host, version", [("capsule-cli", "capsule-cli/releases/download/v1.2.3", "v1.2.3"),
                                                  ("capsule-evidence-capsulectl", "capsule-evidence/releases/download/capsulectl/v0.9.9", "v0.9.9")])
def test_the_image_takes_the_core_from_the_release_the_set_names_and_records_that_component(tmp_path, core, host, version):
    run, urls, record, plug = run_install(tmp_path, core)
    assert run.returncode == 0, run.stdout + run.stderr
    assert f"https://github.com/action-state-group/{host}/capsulectl-{version}-linux-amd64" in urls
    assert plug.read_text() == CORE_STAND_IN  # the downloaded core, checked against the set's digest
    # the six lines, in the approved record's order and with the core's own line
    assert [line.split(":")[0] for line in record.splitlines()] == [
        "evidencebook-skills", "release-set", "capsulectl", core, "evidencebook", "capsule-engine"]
    assert f"{core}: {'b' * 40}" in record


@pytest.mark.parametrize("company, listed, installed", [
    (True, ("judge", "calibration", "presentation"), ["book", "calibration", "deal", "judge", "presentation"]),
    (False, (), ["book", "deal"])])
def test_the_image_installs_every_launcher_a_company_set_lists(tmp_path, company, listed, installed):
    """actionstate#2456: the hosted cases seed calls ``capsulectl judge pin``."""
    run, urls, _, plug = run_install(tmp_path, "capsule-evidence-capsulectl", company=company, launchers=listed)
    assert run.returncode == 0, run.stdout + run.stderr
    calls = (plug.parents[2] / "core-calls").read_text().splitlines()
    assert [c.rsplit("/", 1)[1] for c in calls if c.startswith("plugin install ")] == [
        f"capsulectl-{name}-v1.2.3-linux-amd64" for name in installed]


def test_a_company_set_listing_no_launcher_stops_the_build(tmp_path):
    run, urls, record, _ = run_install(tmp_path, "capsule-evidence-capsulectl", company=True, launchers=(), book_and_deal=False)
    assert run.returncode != 0
    assert "lists no launcher for linux-amd64" in run.stderr
    assert not record


def test_a_core_that_does_not_match_the_digest_the_set_lists_stops_the_build(tmp_path):
    run, _, record, plug = run_install(tmp_path, "capsule-evidence-capsulectl", digest_of_core="0" * 64)
    assert run.returncode != 0 and not plug.exists() and record == ""


def test_the_image_fetches_the_sets_evidencebook_commit_alone(tmp_path):
    run, _, _, plug = run_install(tmp_path, "capsule-evidence-capsulectl")
    assert run.returncode == 0, run.stdout + run.stderr
    calls = (tmp_path / "git-calls").read_text().splitlines()
    checkout = plug.parents[2] / "evidencebook"
    assert calls == [f"init -q {checkout}",
                     f"-C {checkout} remote add origin https://github.com/action-state-group/evidencebook",
                     f"-C {checkout} fetch -q --depth 1 origin {'c' * 40}",
                     f"-C {checkout} checkout -q --detach FETCH_HEAD"]


def test_a_commit_that_cannot_be_fetched_stops_the_build(tmp_path):
    run, _, record, _ = run_install(tmp_path, "capsule-evidence-capsulectl", git='case "$*" in *" fetch "*) exit 1;; esac')
    assert run.returncode != 0 and record == ""
    assert (tmp_path / "sleeps").read_text().split() == ["20"] * 4


def test_a_refused_download_is_tried_again(tmp_path):
    once = f'case "$*" in *" fetch "*) [ -e {tmp_path}/refused ] || {{ : > {tmp_path}/refused; exit 1; }};; esac'
    run, _, record, _ = run_install(tmp_path, "capsule-evidence-capsulectl", git=once)
    assert run.returncode == 0 and record, run.stdout + run.stderr
    curls = (tmp_path / "urls").read_text().splitlines()
    assert curls and all(line.startswith("--retry 5 --retry-delay 20 ") for line in curls)


def test_a_set_without_the_engine_asset_approves_nothing(tmp_path):
    stand_in_set(tmp_path, {"capsule-engine-v1.2.3-darwin-arm64": "1" * 64})
    out = tmp_path / "out"
    run = bash(run_of("resolve", "release"), tmp_path, {}, SHA="a" * 40, GITHUB_OUTPUT=str(out),
               GITHUB_STEP_SUMMARY=str(tmp_path / "summary"), RUNNER_TEMP=str(tmp_path))
    assert run.returncode != 0 and "lists no capsule-engine-v1.2.3-linux-amd64" in run.stdout and not out.exists()


@pytest.mark.parametrize("approved, docker, ok", [
    (RECORD, f"printf '%s\\n' '{RECORD}'", True),
    (RECORD, "printf '%s\\n' '" + RECORD.replace("v1.2.3", "v1.2.4") + "'", False),
    (RECORD, "printf '%s\\n' '" + RECORD.replace(ENGINE_DIGEST, "e" * 64) + "'", False),  # the image holds another engine than the release's
    (RECORD, "exit 1", False),  # no record in the image
    ("", "true", False),  # nothing approved
])
def test_an_image_that_is_not_what_was_approved_stops_the_run(tmp_path, approved, docker, ok):
    only_the_pushed_digest = '[[ "$*" == "run --rm --network none --entrypoint cat r/seller@sha256:0 /home/ard/ard-hosted-build" ]] || exit 9\n'
    run = bash(run_of("deploy", "Check the pushed image against what was approved"), tmp_path, {"docker": only_the_pushed_digest + docker},
               APPROVED_RECORD=approved, DIGEST="r/seller@sha256:0", GITHUB_STEP_SUMMARY=str(tmp_path / "summary"))
    assert (run.returncode == 0) is ok, run.stdout + run.stderr
    names = [s.get("name", "") for s in load()["jobs"]["deploy"]["steps"]]
    check = names.index("Check the pushed image against what was approved")
    assert names.index("Push the image") < check < next(i for i, n in enumerate(names) if n.startswith("Redeploy each service"))


def redeploy(tmp_path, cannot_disable="", cannot_move="", interrupt=False):
    """The whole redeploy step against a fake gcloud, with kestrel's signed check failing after both services were deployed.
    Returns the exit status, the output and the log of gcloud calls and waits."""
    (tmp_path / "examples" / "ard" / "hosted").mkdir(parents=True)
    (tmp_path / "examples" / "ard" / "hosted" / "signed_check.py").write_text(
        "import sys\nsys.exit(3 if 'kestrel' in sys.argv[1] else 0)\n")
    log = tmp_path / "calls"
    gcloud = r'''
echo "$*" >> "$LOG"
case "$*" in
  *"--format json"*) echo '{"status":{"traffic":[{"percent":100,"revisionName":"'"$4"'-old"}]}}' ;;
  *urls*) echo '["https://'"$4"'.run.app"]' ;;
  *status.url*) echo "https://$4.run.app" ;;
  "run services update "*"--scaling=0")
    # the rollback's calls are the ones after kestrel was switched on
    if grep -q "update kestrel .*--scaling=auto" "$LOG" && [[ " $CANNOT_DISABLE " == *" $4 "* ]]; then exit 1; fi ;;
  "run services update-traffic "*"--to-revisions"*) [ "$4" != "$CANNOT_MOVE" ] || exit 1 ;;
esac'''
    fakes = {"gcloud": gcloud,
             "curl": 'case "$*" in *build.json) echo "evidencebook-skills: $DEMO_SHA" ;; esac',
             "sleep": 'echo "sleep $1" >> "$LOG"\n'
                      'if [ -n "$INTERRUPT" ] && grep -q "update kestrel .*--scaling=auto" "$LOG"; then kill -TERM $PPID; fi'}
    run = bash(run_of("deploy", "Redeploy each service that exists and check it; a failure puts every deployed service back"),
               tmp_path, fakes, LOG=str(log), SELLERS="alder kestrel", DEMO_SHA="a" * 40, DIGEST="r@sha256:0",
               PROJECT_ID="p", REGION="r", BUCKET="b", RUNTIME_SA="sa", CANNOT_DISABLE=cannot_disable, CANNOT_MOVE=cannot_move,
               INTERRUPT="1" if interrupt else "", GITHUB_STEP_SUMMARY=str(tmp_path / "summary"))
    calls = log.read_text().splitlines()
    on = max(i for i, c in enumerate(calls) if "--scaling=auto" in c)
    return run.returncode, run.stdout, calls[on + 1:]


def moved_back(calls):
    return [c.split()[3] for c in calls if "--to-revisions" in c]


def test_a_failed_run_disables_drains_and_only_then_moves_traffic_back(tmp_path):
    rc, out, calls = redeploy(tmp_path)
    assert rc == 3, out  # the failure's own status
    rollback = [c for c in calls if not c.startswith("run services describe")]
    assert [c.split()[2:4] for c in rollback[:2]] == [["update", "alder"], ["update", "kestrel"]]
    assert all(c.endswith("--scaling=0") for c in rollback[:2]) and rollback[2] == "sleep 180"
    assert moved_back(rollback[3:]) == ["alder", "kestrel"] and "--to-revisions alder-old=100" in rollback[3]


def test_a_service_that_could_not_be_disabled_keeps_its_traffic_and_the_others_are_still_handled(tmp_path):
    rc, out, calls = redeploy(tmp_path, cannot_disable="alder")
    assert rc == 3 and moved_back(calls) == ["kestrel"], out
    assert "could not disable alder, so its traffic is left where it is" in out and "--to-revisions alder-old=100" in out
    assert "Only if that succeeds, wait 180 s" in out


def test_when_nothing_could_be_disabled_no_traffic_moves(tmp_path):
    rc, out, calls = redeploy(tmp_path, cannot_disable="alder kestrel")
    assert rc == 3 and moved_back(calls) == [] and "sleep 180" not in calls, out


def test_a_traffic_move_that_fails_does_not_stop_the_next_one(tmp_path):
    rc, out, calls = redeploy(tmp_path, cannot_move="alder")
    assert rc == 3 and moved_back(calls) == ["alder", "kestrel"] and "could not roll alder back" in out, out


def test_a_run_stopped_during_the_rollbacks_drain_moves_no_traffic(tmp_path):
    rc, out, calls = redeploy(tmp_path, interrupt=True)
    assert rc != 0 and moved_back(calls) == [] and calls[-1] == "sleep 180", out


# ---- the cases service (evidencebook#2125, DEPLOY.md 10) ----

CASES_STEP = "Redeploy the cases service and check it; a failure puts its traffic back"
CASES_VARS = dict(CASES_PAGE_URL="https://pages.example/eu.html", CASES_PAGE_SHA256="e" * 64, CASES_CHECKPOINT_KEY="ck",
                  CASES_RESPONDER_KEY="rk")


def cases_deploy(tmp_path, check_exit=0, urls=("https://cases-1.r.run.app", "https://cases-x.a.run.app"), **env):
    log = tmp_path / "calls"
    import json as _json
    svc = {"status": {"traffic": [{"percent": 100, "revisionName": "cases-old"}]},
           "spec": {"template": {"spec": {"containers": [{"env": [{"name": "ARD_HOSTED_ORIGIN", "value": "https://cases-1.r.run.app"}]}]}}},
           "metadata": {"annotations": {"run.googleapis.com/urls": _json.dumps(list(urls))}}}
    (tmp_path / "svc.json").write_text(_json.dumps(svc))
    gcloud = r'''
echo "$*" >> "$LOG"
case "$*" in
  *"--format json"*) cat "$SVC" ;;
esac'''
    fakes = {"gcloud": gcloud, "curl": 'case "$*" in *evidence-manifest) echo \'{"derivations":["record_payload/1"]}\' ;; esac',
             "docker": f'echo "docker $*" >> "$LOG"; exit {check_exit}'}
    run = bash(run_of("deploy", CASES_STEP), tmp_path, fakes, LOG=str(log), DIGEST="r@sha256:0", PROJECT_ID="p", REGION="r",
               BUCKET="b", RUNTIME_SA="sa", GITHUB_STEP_SUMMARY=str(tmp_path / "summary"), SVC=str(tmp_path / "svc.json"),
               **{**CASES_VARS, **env})
    return run, (log.read_text().splitlines() if log.exists() else [])


def test_cases_is_a_choice_and_only_its_own_step_runs_for_it():
    d = load()
    assert d["on" if "on" in d else True]["workflow_dispatch"]["inputs"]["sellers"]["options"] == ["both", "alder", "kestrel", "cases"]
    steps = {s.get("name"): s for s in d["jobs"]["deploy"]["steps"]}
    assert steps[CASES_STEP]["if"] == "inputs.sellers == 'cases'"
    assert steps["Redeploy each service that exists and check it; a failure puts every deployed service back"]["if"] == \
        "inputs.sellers != 'cases'"


def test_the_cases_deploy_checks_a_verified_fetch_with_the_images_own_capsulectl(tmp_path):
    run, calls = cases_deploy(tmp_path)
    assert run.returncode == 0, run.stdout + run.stderr
    deploy = next(c for c in calls if c.startswith("run deploy cases"))
    for want in ("--args cases", "--max-instances 1", "--labels app=ard-demo", "--service-account sa", "ARD_HOSTED_ORIGIN=https://cases-1.r.run.app"):
        assert want in deploy
    check = next(c for c in calls if c.startswith("docker run"))
    # the seeded (project-number) origin, not status.url's hash-form alias
    assert "r@sha256:0 hosted/cases.py check --endpoint https://cases-1.r.run.app" in check and "--responder-key rk" in check
    assert not any("--to-revisions" in c for c in calls)


def test_the_cases_deploy_refuses_an_origin_the_service_does_not_answer_on(tmp_path):
    run, calls = cases_deploy(tmp_path, urls=("https://cases-x.a.run.app",))
    assert run.returncode != 0 and "ARD_HOSTED_ORIGIN" in run.stdout and not any(c.startswith("run deploy") for c in calls)


def test_a_failed_cases_check_puts_the_old_revision_back(tmp_path):
    run, calls = cases_deploy(tmp_path, check_exit=1)
    assert run.returncode != 0
    assert calls[-1].startswith("run services update-traffic cases") and "--to-revisions cases-old=100" in calls[-1]


def test_the_cases_deploy_needs_the_page_and_keys_first(tmp_path):
    run, calls = cases_deploy(tmp_path, CASES_RESPONDER_KEY="")
    assert run.returncode != 0 and "CASES_RESPONDER_KEY" in run.stdout and calls == []


def test_the_install_downloads_a_company_set_from_the_actionstate_release(tmp_path):
    run, urls, record, _ = run_install(tmp_path, "capsule-evidence-capsulectl", company=True)
    assert run.returncode == 0, run.stdout + run.stderr
    assert any(u.endswith("action-state-group/actionstate/releases/download/actionstate/v1.2.3/capsule-engine-v1.2.3-linux-amd64") for u in urls)
    assert not any("evidencebook/releases/download/" in u for u in urls)
    assert "capsulectl: v1.2.3" in record.splitlines()


def test_both_sellers_answer_evidence_requests_over_https_and_cases_does_not():
    """#3229: the switch is part of the seller deploy, so a redeploy never drops it."""
    deploys = [line for line in WF.read_text().splitlines() if '--set-env-vars "' in line]
    sellers = [line for line in deploys if "ARD_HOSTED_BOOK=shared" in line]
    assert len(sellers) == 1 and "|ARD_HOSTED_EVIDENCE_HTTP=1" in sellers[0]  # one line, run for each of $SELLERS
    assert 'echo "SELLERS=alder kestrel"' in WF.read_text()
    assert not any("ARD_HOSTED_EVIDENCE_HTTP" in line for line in deploys if line not in sellers)
