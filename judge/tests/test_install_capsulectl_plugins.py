"""judge/install-capsulectl-plugins.sh (evidencebook-skills#1218): the plugins that were capsule-cli's are built from the
cmd/capsulectl-* directories of an evidencebook checkout's deal/go, judge/go and internal/plugin modules (not the capsulectl-deal launcher), put in the plugin root, and checked against what capsulectl's `plugin ls` says it loaded.

`go` and `capsulectl` are stand-ins here: the first writes an executable at its -o path and logs its arguments, the second
prints the `plugin ls` listing a test file holds. The real pair is exercised by skills.yml's report-grades job.

    (cd judge/tests && python3 -m unittest test_install_capsulectl_plugins)
"""
import json
import os
import pathlib
import subprocess
import tempfile
import textwrap
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "install-capsulectl-plugins.sh"  # judge/, where the script sits next to this tests/ folder


class InstallCliPlugins(unittest.TestCase):
    def setUp(self):
        self.t = pathlib.Path(tempfile.mkdtemp(prefix="icp-"))
        self.addCleanup(lambda: subprocess.run(["rm", "-rf", str(self.t)]))
        self.cli = self.t / "evidencebook"
        for module, name in (("judge/go", "judge"), ("deal/go", "contract")):
            (self.cli / module / "cmd" / f"capsulectl-{name}").mkdir(parents=True)
        (self.cli / "deal/go/cmd/capsulectl-deal").mkdir()  # a launcher the release build makes, not a plugin built here
        (self.cli / "capsulectl" / "cmd" / "capsulectl").mkdir(parents=True)  # the core is not a plugin
        self.bin = self.t / "bin"
        self.bin.mkdir()
        self.golog = self.t / "go.log"
        go = self.bin / "go"
        go.write_text(textwrap.dedent(f"""\
            #!/bin/bash
            printf '%s\\n' "$PWD|$(printf '<%s>' "$@")" >>"{self.golog}"
            while [ $# -gt 0 ]; do [ "$1" = -o ] && out=$2; shift; done
            case "$out" in *"${{FAIL_PLUGIN:-no-such-plugin}}") exit 1;; esac
            printf '#!/bin/sh\\n' >"$out"; chmod 755 "$out"
        """))
        go.chmod(0o755)
        self.listing = self.t / "listing.json"
        self.root = self.t / "plugins"
        ctl = self.t / "capsulectl"
        ctl.write_text(f'#!/bin/sh\ncat "{self.listing}"\n')
        ctl.chmod(0o755)
        self.ctl = ctl

    def listing_for(self, root, **override):
        plugins = [{"name": n, "path": str(pathlib.Path(root) / f"capsulectl-{n}")} for n in ("judge", "contract")]
        for p in plugins:
            p["path"] = override.get(p["name"], p["path"])
        self.listing.write_text(json.dumps({"plugins": plugins, "refused": override.get("refused", [])}))

    def run_script(self, *args, cwd=None, **env):
        e = {**os.environ, "PATH": f"{self.bin}:{os.environ['PATH']}", **env}
        return subprocess.run(["bash", str(SCRIPT), *map(str, args)], capture_output=True, text=True, env=e,
                              stdin=subprocess.DEVNULL, timeout=60, cwd=cwd)

    def test_builds_every_plugin_dir_and_loads_them_from_the_root(self):
        self.listing_for(self.root.resolve())  # plugin ls reports resolved paths (/private/var on macOS)
        run = self.run_script("root", self.cli, self.ctl, self.root)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(sorted(p.name for p in self.root.iterdir()), ["capsulectl-contract", "capsulectl-judge"])
        self.assertEqual(oct(self.root.stat().st_mode & 0o777), "0o755")
        self.assertEqual(len(self.golog.read_text().splitlines()), 2)  # the core (cmd/capsulectl) was not built

    def test_a_same_name_plugin_loaded_from_another_root_fails(self):
        self.listing_for(self.root, judge="/usr/local/lib/capsulectl/plugins/capsulectl-judge")
        run = self.run_script("root", self.cli, self.ctl, self.root)
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("capsulectl-judge: loaded from", run.stderr)

    def test_a_refused_plugin_fails(self):
        self.listing_for(self.root, refused=["capsulectl-map: handshake failed"])
        run = self.run_script("root", self.cli, self.ctl, self.root)
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("refused: capsulectl-map", run.stderr)

    def test_a_plugin_that_is_not_listed_fails(self):
        self.listing.write_text(json.dumps({"plugins": [], "refused": []}))
        run = self.run_script("root", self.cli, self.ctl, self.root)
        self.assertNotEqual(run.returncode, 0)

    def test_a_build_failure_names_the_plugin(self):
        run = self.run_script("build", self.cli, self.t / "out", FAIL_PLUGIN="capsulectl-contract")
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("capsulectl-contract did not build", run.stderr)

    def test_a_checkout_with_no_plugin_dir_fails(self):
        empty = self.t / "empty"
        (empty / "capsulectl" / "cmd" / "capsulectl").mkdir(parents=True)
        run = self.run_script("build", empty, self.t / "out")
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("no cmd/capsulectl-* plugin", run.stderr)

    def test_the_deal_launcher_is_not_built_and_each_plugin_builds_in_its_module(self):
        run = self.run_script("build", self.cli, self.t / "out")
        self.assertEqual(run.returncode, 0, run.stderr)
        self.assertEqual(sorted(p.name for p in (self.t / "out").iterdir()), ["capsulectl-contract", "capsulectl-judge"])
        cwds = sorted(l.split("|")[0].replace(str(self.cli.resolve()), "").replace(str(self.cli), "") for l in self.golog.read_text().splitlines())
        self.assertEqual(cwds, ["/deal/go", "/judge/go"])

    def test_the_ldflags_of_the_core_reach_each_plugin_build(self):
        run = self.run_script("build", self.cli, self.t / "out", PLUGIN_LDFLAGS="-X p.CLIVersion=main-abc1234")
        self.assertEqual(run.returncode, 0, run.stderr)
        lines = self.golog.read_text().splitlines()
        self.assertEqual(len(lines), 2)
        self.assertTrue(all("<-ldflags><-X p.CLIVersion=main-abc1234>" in l for l in lines), lines)

    def test_a_relative_out_dir_is_the_callers_not_the_checkouts(self):
        run = self.run_script("build", self.cli, "out", cwd=self.t, CDPATH=".")  # an exported CDPATH makes `cd` print the path
        self.assertEqual(run.returncode, 0, run.stderr)
        self.assertEqual(sorted(p.name for p in (self.t / "out").iterdir()), ["capsulectl-contract", "capsulectl-judge"])
        self.assertFalse((self.cli / "out").exists())


if __name__ == "__main__":
    unittest.main()
