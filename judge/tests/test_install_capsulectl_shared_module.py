"""examples/quickstart/install_capsulectl.sh, --main path: shared_replace (evidencebook#1294).

The replace of the shared helper module into the checkout is made only when the launcher module's go.mod requires the
module path the checkout's go.mod declares. Between the renames of internal/plugin and of report/go the launcher requires the
old path while the folder declares the new one, and a replace of one into the other cannot build.

    python3 -m unittest test_install_capsulectl_shared_module
"""
import pathlib
import shutil
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
INSTALL = ROOT / "examples" / "quickstart" / "install_capsulectl.sh"
BASH = shutil.which("bash")
OLD = "github.com/action-state-group/evidencebook/internal/plugin"
NEW = "github.com/action-state-group/actionstate/internal/plugin"


def function_text(name):
    """The shared_replace function, cut out of the script (the script runs its install when sourced)."""
    lines, out, on = INSTALL.read_text().split("\n"), [], False
    for line in lines:
        if line.startswith(name + "() {"):
            on = True
        if on:
            out.append(line)
            if line == "}":
                break
    return "\n".join(out)


class SharedReplace(unittest.TestCase):
    def run_it(self, declared, launcher_go_mod):
        with tempfile.TemporaryDirectory() as d:
            d = pathlib.Path(d)
            (d / "shared").mkdir()
            (d / "shared" / "go.mod").write_text(f"module {declared}\n\ngo 1.27.0\n")
            (d / "go.mod").write_text(launcher_go_mod)
            script = function_text("shared_replace") + f'\nshared_replace "{d}/go.mod" "{d}/shared"\n'
            r = subprocess.run([BASH, "-c", script], capture_output=True, text=True)
            return r.returncode, r.stdout.strip(), d

    def test_a_launcher_requiring_the_declared_path_gets_the_replace(self):
        rc, out, d = self.run_it(NEW, f"module x\n\nrequire (\n\t{NEW} v0.0.0-20261222151135-0e1737ab319e\n)\n")
        self.assertEqual((rc, out), (0, f"{NEW}={d}/shared"))

    def test_a_launcher_on_the_old_path_gets_no_replace_and_the_build_uses_its_pin(self):
        rc, out, _ = self.run_it(NEW, f"module x\n\nrequire (\n\t{OLD} v0.0.0-20261222044145-4101ee563b91\n)\n")
        self.assertEqual((rc, out), (0, ""))

    def test_a_single_line_require_counts(self):
        rc, out, d = self.run_it(OLD, f"module x\n\nrequire {OLD} v0.0.0-20261222044145-4101ee563b91\n")
        self.assertEqual((rc, out), (0, f"{OLD}={d}/shared"))

    def test_a_folder_with_no_go_mod_gets_no_replace(self):
        with tempfile.TemporaryDirectory() as d:
            script = function_text("shared_replace") + f'\nshared_replace "{d}/go.mod" "{d}/none"\n'
            r = subprocess.run([BASH, "-c", script], capture_output=True, text=True)
            self.assertEqual((r.returncode, r.stdout.strip()), (0, ""))

    def test_a_go_mod_that_declares_no_module_fails(self):
        with tempfile.TemporaryDirectory() as d:
            (pathlib.Path(d) / "none").mkdir()
            (pathlib.Path(d) / "none" / "go.mod").write_text("go 1.27.0\n")
            script = function_text("shared_replace") + f'\nshared_replace "{d}/go.mod" "{d}/none"\n'
            r = subprocess.run([BASH, "-c", script], capture_output=True, text=True)
            self.assertNotEqual(r.returncode, 0)


if __name__ == "__main__":
    unittest.main()
