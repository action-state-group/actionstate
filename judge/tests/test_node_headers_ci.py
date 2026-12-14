"""CI jobs that install Node: each runs .github/scripts/use-node-headers.sh right after actions/setup-node
(evidencebook-skills#1078). Without it node-gyp downloads Node's headers into the shared ~/.cache/node-gyp while npm
runs the install scripts of fs-ext and the other native addons at once, and a compile that read half-extracted headers
failed (the same flake action-state-group/checkpointed-local-log#152 fixed). The helper writes npm_config_nodedir to
$GITHUB_ENV, so every later step, a script's `npm ci` included, builds against the headers inside the Node install.

    python3 -m unittest tests.test_node_headers_ci
"""
import os
import pathlib
import subprocess
import tempfile
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
HELPER = ROOT / ".github" / "scripts" / "use-node-headers.sh"
WORKFLOWS = [ROOT / ".github" / "workflows" / "skills.yml"]  # the imported skills tree's workflow; ci.yml and the others have their own checks
RUN_HELPER = "bash .github/scripts/use-node-headers.sh"


class WorkflowsUseNodeHeaders(unittest.TestCase):
    def test_every_setup_node_is_followed_by_the_helper(self):
        seen = 0
        for path in WORKFLOWS:
            doc = yaml.safe_load(path.read_text())
            for name, job in (doc.get("jobs") or {}).items():
                steps = job.get("steps") or []
                for i, step in enumerate(steps):
                    if not str(step.get("uses", "")).startswith("actions/setup-node@"):
                        continue
                    seen += 1
                    nxt = steps[i + 1] if i + 1 < len(steps) else {}
                    self.assertEqual(str(nxt.get("run", "")).strip(), RUN_HELPER,
                                     f"{path.name} job {name}: the step after setup-node must run `{RUN_HELPER}`")
        self.assertEqual(seen, 3, "the jobs with setup-node: terms-studio-v1, obligations-report-part, ard-demo")

    def test_tests_yml_main_push_filter_names_the_helper(self):
        doc = yaml.safe_load((ROOT / ".github" / "workflows" / "skills.yml").read_text())
        paths = (doc.get(True) or doc.get("on"))["push"]["paths"]
        self.assertIn(".github/scripts/use-node-headers.sh", paths)


class Helper(unittest.TestCase):
    def run_helper(self, node_root, env_file):
        bindir = pathlib.Path(node_root) / "bin"
        env = {**os.environ, "PATH": f"{bindir}:{os.environ['PATH']}", "GITHUB_ENV": str(env_file)}
        return subprocess.run(["bash", str(HELPER)], env=env, capture_output=True, text=True)

    def fake_node(self, root, headers):
        (root / "bin").mkdir()
        node = root / "bin" / "node"
        node.write_text("#!/bin/sh\necho v22.0.0\n")
        node.chmod(0o755)
        if headers:
            (root / "include" / "node").mkdir(parents=True)
            (root / "include" / "node" / "node.h").write_text("")

    def test_points_node_gyp_at_the_install(self):
        with tempfile.TemporaryDirectory() as d:
            root = pathlib.Path(d).resolve() / "node"
            root.mkdir()
            self.fake_node(root, True)
            env_file = pathlib.Path(d) / "env"
            r = self.run_helper(root, env_file)
            self.assertEqual(r.returncode, 0, r.stderr)
            self.assertEqual(env_file.read_text(), f"npm_config_nodedir={root}\n")

    def test_fails_when_the_install_has_no_headers(self):
        with tempfile.TemporaryDirectory() as d:
            root = pathlib.Path(d).resolve() / "node"
            root.mkdir()
            self.fake_node(root, False)
            env_file = pathlib.Path(d) / "env"
            r = self.run_helper(root, env_file)
            self.assertNotEqual(r.returncode, 0)
            self.assertIn("no include/node/node.h", r.stderr)
            self.assertFalse(env_file.exists())


if __name__ == "__main__":
    unittest.main()
