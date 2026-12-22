# SPDX-License-Identifier: Apache-2.0
"""viewer_modfile (examples/ard/main_viewer.sh) when capsule-viewer's main requires a newer module than evidencebook pins
(evidencebook-skills#1120: `go: updates to go.mod needed; to update it: go mod tidy`). Real go, no network."""
import os
import shutil
import subprocess
from pathlib import Path

import pytest

HERE = Path(__file__).resolve().parent.parent
VIEWER_MOD = "github.com/action-state-group/capsule-viewer/go"
VIEWER_MOD_NEW = "github.com/action-state-group/actionstate/report/viewer/go"

pytestmark = pytest.mark.skipif(not shutil.which("go"), reason="needs the real go")


def _write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)


def _fixture(root):
    """ctl pins dep v1.0.0; the viewer checkout's go module needs dep v1.1.0; dep is a local folder both resolve to."""
    dep, viewer, ctl = root / "dep", root / "viewer", root / "ctl"
    _write(dep / "go.mod", "module example.com/dep\n\ngo 1.21\n")
    _write(dep / "dep.go", "package dep\n\nconst V = 1\n")
    _write(viewer / "go" / "go.mod", f"module {VIEWER_MOD}\n\ngo 1.21\n\nrequire example.com/dep v1.1.0\n\nreplace example.com/dep => {dep}\n")
    _write(viewer / "go" / "v.go", 'package viewer\n\nimport "example.com/dep"\n\nconst V = dep.V\n')
    _write(ctl / "go.mod", f"module example.com/ctl\n\ngo 1.21\n\nrequire (\n\t{VIEWER_MOD} v0.1.0\n\texample.com/dep v1.0.0\n)\n\n"
                           f"replace example.com/dep => {dep}\n")
    _write(ctl / "go.sum", "")
    _write(ctl / "main.go", f'package main\n\nimport v "{VIEWER_MOD}"\n\nfunc main() {{ _ = v.V }}\n')
    return ctl, viewer


def _env():
    return {**os.environ, "GOFLAGS": "", "GOPROXY": "off", "GOWORK": "off"}


def _modfile(ctl, viewer, out):
    return subprocess.run(["/bin/bash", "-c", f'. "{HERE / "main_viewer.sh"}" && viewer_modfile "{ctl}" "{viewer}" "{out}"'],
                          capture_output=True, text=True, env=_env())


def test_requirements_the_viewer_raised_are_resolved_in_the_staged_modfile_only(tmp_path):
    ctl, viewer = _fixture(tmp_path)
    own = (ctl / "go.mod").read_text(), (ctl / "go.sum").read_text()
    out = tmp_path / "out" / "modfile"
    run = _modfile(ctl, viewer, out)
    assert run.returncode == 0, run.stderr
    staged = (out / "go.mod").read_text()
    assert "example.com/dep v1.1.0" in staged and str(viewer / "go") in staged
    assert ((ctl / "go.mod").read_text(), (ctl / "go.sum").read_text()) == own, "the checkout's own manifest is never written"
    build = subprocess.run(["go", "build", "-o", str(tmp_path / "ctl.bin"), "."], cwd=ctl, capture_output=True, text=True,
                           env={**_env(), "GOFLAGS": f"-modfile={out / 'go.mod'}"})
    assert build.returncode == 0, build.stderr


def test_without_the_tidy_the_same_build_needs_a_go_mod_update(tmp_path):
    """The failure the helper prevents: replace only, no resolution."""
    ctl, viewer = _fixture(tmp_path)
    stage = tmp_path / "stage"
    stage.mkdir()
    shutil.copy(ctl / "go.mod", stage)
    shutil.copy(ctl / "go.sum", stage)
    subprocess.run(["go", "mod", "edit", f"-modfile={stage / 'go.mod'}", "-replace", f"{VIEWER_MOD}={viewer / 'go'}"],
                   cwd=ctl, check=True, env=_env())
    build = subprocess.run(["go", "build", "-o", str(tmp_path / "x.bin"), "."], cwd=ctl, capture_output=True, text=True,
                           env={**_env(), "GOFLAGS": f"-modfile={stage / 'go.mod'}"})
    assert build.returncode != 0 and "updates to go.mod needed" in build.stderr


def test_a_tidy_that_fails_leaves_no_modfile(tmp_path):
    ctl, viewer = _fixture(tmp_path)
    _write(ctl / "extra.go", 'package main\n\nimport _ "example.com/missing"\n')  # nothing can resolve it (GOPROXY=off)
    out = tmp_path / "out" / "modfile"
    run = _modfile(ctl, viewer, out)
    assert run.returncode != 0 and "example.com/missing" in run.stderr, run.stderr  # it was tidy that stopped
    assert not out.exists() and not list(out.parent.glob("*.partial*"))


def test_a_further_replace_is_in_the_staged_modfile_before_the_resolution(tmp_path):
    """The quickstart's checkouts: a module with a folder given is taken from it, not fetched (GOPROXY=off here)."""
    ctl, viewer = _fixture(tmp_path)
    other = tmp_path / "other"
    _write(other / "go.mod", "module example.com/other\n\ngo 1.21\n")
    _write(other / "o.go", "package other\n")
    _write(viewer / "go" / "go.mod", (viewer / "go" / "go.mod").read_text() + "\nrequire example.com/other v0.3.0\n")
    _write(viewer / "go" / "v.go", 'package viewer\n\nimport (\n\t"example.com/dep"\n\t_ "example.com/other"\n)\n\nconst V = dep.V\n')
    out = tmp_path / "out" / "modfile"
    run = subprocess.run(["/bin/bash", "-c", f'. "{HERE / "main_viewer.sh"}" && viewer_modfile "{ctl}" "{viewer}" "{out}" "example.com/other={other}"'],
                         capture_output=True, text=True, env=_env())
    assert run.returncode == 0, run.stderr
    assert str(other) in (out / "go.mod").read_text()


def test_the_three_launcher_modules_each_get_a_manifest_in_one_folder_or_none_does(tmp_path):
    """viewer_modfiles (evidencebook#1293): capsulectl's own go.mod is copied, deal/go's and report/go's carry the replacement and
    the viewer's requirements; a module that fails leaves no folder at all, so release-build.sh never reads half a set."""
    eb = tmp_path / "eb"
    _, viewer = _fixture(tmp_path)
    for module in ("deal/go", "report/go"):
        shutil.copytree(tmp_path / "ctl", eb / module)
    plain = eb / "capsulectl"
    _write(plain / "go.mod", "module example.com/plain\n\ngo 1.21\n")
    _write(plain / "go.sum", "")
    out = tmp_path / "out" / "modfiles"
    run = subprocess.run(["/bin/bash", "-c", f'. "{HERE / "main_viewer.sh"}" && viewer_modfiles "{eb}" "{viewer}" "{out}"'],
                         capture_output=True, text=True, env=_env())
    assert run.returncode == 0, run.stderr
    assert (out / "capsulectl" / "go.mod").read_text() == (plain / "go.mod").read_text()
    for name in ("deal-go", "report-go"):
        staged = (out / name / "go.mod").read_text()
        assert "example.com/dep v1.1.0" in staged and str(viewer / "go") in staged, name
    assert not list(out.parent.glob("*.partial*"))
    # the second module cannot be edited: nothing is left, not even the first module's manifest
    bad = tmp_path / "bad" / "modfiles"
    (eb / "report/go/go.mod").unlink()
    run = subprocess.run(["/bin/bash", "-c", f'. "{HERE / "main_viewer.sh"}" && viewer_modfiles "{eb}" "{viewer}" "{bad}"'],
                         capture_output=True, text=True, env=_env())
    assert run.returncode != 0
    assert not bad.exists() and not list(bad.parent.glob("*.partial*"))


def test_a_launcher_on_the_old_viewer_path_gets_no_replace_from_a_renamed_viewer(tmp_path):
    """evidencebook#1294: Go refuses a replace whose folder declares another path, so the pinned viewer is kept."""
    ctl, viewer = _fixture(tmp_path)
    _write(viewer / "go" / "go.mod", (viewer / "go" / "go.mod").read_text().replace(VIEWER_MOD, VIEWER_MOD_NEW))
    out = tmp_path / "out" / "modfile"
    run = _modfile(ctl, viewer, out)
    assert run.returncode == 0, run.stderr
    assert "no viewer replace" in run.stderr
    staged = (out / "go.mod").read_text()
    assert str(viewer / "go") not in staged and f"{VIEWER_MOD} v0.1.0" in staged
    # the other replacements (the shared plugin module) still apply
    run = subprocess.run(["/bin/bash", "-c", f'. "{HERE / "main_viewer.sh"}" && viewer_modfile "{ctl}" "{viewer}" "{tmp_path / "o2"}" "example.com/extra={tmp_path / "extra"}"'],
                         capture_output=True, text=True, env=_env())
    assert run.returncode == 0, run.stderr
    assert f"example.com/extra => {tmp_path / 'extra'}" in (tmp_path / "o2" / "go.mod").read_text()


def test_a_launcher_on_the_new_viewer_path_gets_the_replace(tmp_path):
    ctl, viewer = _fixture(tmp_path)
    for f in (ctl / "go.mod", ctl / "main.go", viewer / "go" / "go.mod"):
        f.write_text(f.read_text().replace(VIEWER_MOD, VIEWER_MOD_NEW))
    out = tmp_path / "out" / "modfile"
    run = _modfile(ctl, viewer, out)
    assert run.returncode == 0, run.stderr
    assert f"{VIEWER_MOD_NEW} => {viewer / 'go'}" in (out / "go.mod").read_text()


def test_the_link_checks_of_the_checkouts_viewer_are_unconditional():
    """evidencebook#1294 (decision company-internal-all#309): the skills.yml check relaxed between rename PR 5 and 7 is strict again
    (the quickstart installer's is eb-1297's change), and the launchers in this checkout import the viewer's new path, so the helper replaces it and the checks see the link."""
    root = HERE.parent.parent
    skills = (root / ".github" / "workflows" / "skills.yml").read_text()
    assert 'go version -m "$RUNNER_TEMP/bin/capsulectl-deal" | grep -F "$GITHUB_WORKSPACE/report/viewer/go"' in skills
    assert "Transitional (evidencebook#1294" not in skills
    assert "grep -q 'actionstate/report/viewer/go ' deal/go/go.mod" not in skills, "the link check is conditional again"
    for module in ("deal/go", "report/go"):
        assert f"{VIEWER_MOD_NEW} " in (root / module / "go.mod").read_text(), module
