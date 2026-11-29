# SPDX-License-Identifier: Apache-2.0
"""The deploy workflow is a security surface (DESIGN.md "Redeploy workflow"): started by hand only, a permissions block, actions
pinned to commits, no input in a run line, a protected environment, keyless auth."""
import re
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
    ignore = (WF.parents[2] / "demo" / "ard" / "hosted" / "Dockerfile.dockerignore").read_text().split()
    assert "gha-creds-*.json" in ignore and "**/gha-creds-*.json" in ignore


def test_the_ci_image_job_builds_and_smokes_but_never_pushes_or_authenticates():
    d = yaml.safe_load((WF.parent / "fast.yml").read_text())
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
    deploy = (WF.parents[2] / "demo" / "ard" / "hosted" / "DEPLOY.md").read_text()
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
    wait = int(re.search(r"sleep (\d+)", step).group(1))
    # the request deadline, the wedge exit (1 s), the HTTP timeout (120 s) and the stop signal's 10 s: a writer is gone before the wait ends
    assert wait > max(books.REQUEST_S + 1, 120) + 10 + 30
