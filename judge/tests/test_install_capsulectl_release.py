"""examples/quickstart/install_capsulectl.sh, release path: capsule-cli's own plugins (evidencebook#1929).

Since capsule-cli v0.1.15 the judge, calibration, ... verbs are separate release assets (capsulectl-<name>-<version>-<platform>),
so a release path that installed only the core and the book plugin failed step 8 with `unknown command "judge"`. The script
reads the plugin names from capsule-cli's SHA256SUMS, checks each against it, and installs them with the --main path's
cli_plugins_install. The stand-in GitHub below serves a release whose SHA256SUMS holds real digests (real shasum), and a
capsulectl that lists the plugins installed in this HOME.

    python3 -m unittest test_install_capsulectl_release
"""
import pathlib
import platform
import shutil
import stat
import subprocess
import tempfile
import textwrap
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
INSTALL = ROOT / "examples" / "quickstart" / "install_capsulectl.sh"
BASH = shutil.which("bash")
JQ = shutil.which("jq")
SHASUM = shutil.which("shasum")
V = "v0.1.9"
CLI, EB = "a" * 40, "b" * 40
SYSTEM, MACHINE = platform.system(), platform.machine()
P = {("Darwin", "arm64"): "darwin-arm64", ("Linux", "x86_64"): "linux-amd64",
     ("Linux", "aarch64"): "linux-arm64", ("Linux", "arm64"): "linux-arm64"}.get((SYSTEM, MACHINE))


def write_exe(path, body):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("#!/bin/bash\n" + textwrap.dedent(body))
    path.chmod(path.stat().st_mode | stat.S_IEXEC)


# git serves the two release tags, curl answers every SHA256SUMS probe with 200
STUB_GIT = f'''
[ "$1" = ls-remote ] || exit 2
shift; [ "$1" != --tags ] || shift
repo=${{1##*/}}; shift
case $repo in capsule-cli) c={CLI}; t={V} ;; evidencebook) c={EB}; t=capsulectl/{V} ;; esac
for pat in "$@"; do case "refs/tags/$t" in $pat) printf '%s\\trefs/tags/%s\\n' "$c" "$t" ;; esac; done
'''
STUB_CURL = "printf 200\n"
# gh writes the requested assets of $STUB/release-<repo>: a file per name listed in $STUB/assets-<repo>; SHA256SUMS lists them
# all (so it can name assets that were not asked for), with the digest of the file served, or of "tampered" for $STUB/tamper
STUB_GH = r'''
echo "gh $*" >>"$STUB/log"
[ "$1 $2" = "release download" ] || exit 0
repo=${5##*/}; shift 3; dir=.; want=()
while [ $# -gt 0 ]; do case $1 in -D) dir=$2; shift 2 ;; -R) repo=${2##*/}; shift 2 ;; -p) want+=("$2"); shift 2 ;; *) shift ;; esac; done
while read -r f; do
  [ -n "$f" ] || continue
  mkdir -p "$STUB/served-$repo"
  case $f in capsulectl-v*) cp "$STUB/core-body" "$STUB/served-$repo/$f" ;; *) printf 'content of %s from %s\n' "$f" "$repo" >"$STUB/served-$repo/$f" ;; esac
done <"$STUB/assets-$repo"
for f in "${want[@]}"; do
  if [ "$f" = SHA256SUMS ]; then
    : >"$dir/SHA256SUMS"
    while read -r a; do
      [ -n "$a" ] || continue
      if [ "$a" = "$(cat "$STUB/tamper" 2>/dev/null)" ]; then d=$(printf 'tampered\n' | shasum -a 256 | cut -d' ' -f1); else d=$(shasum -a 256 <"$STUB/served-$repo/$a" | cut -d' ' -f1); fi
      echo "$d  $a" >>"$dir/SHA256SUMS"
    done <"$STUB/assets-$repo"
  else
    for g in "$STUB"/served-$repo/$f; do cp "$g" "$dir/${g##*/}"; done  # $f may be a glob, as gh's -p takes
  fi
done
'''
# capsulectl: --version, `plugin install <file>` copies the launcher into this HOME's plugin folder, `plugin ls` lists the
# launchers there with the version the stub's plugin-version file names (default: the release's)
STUB_CAPSULECTL = f'''
P=$HOME/.local/lib/capsulectl/plugins
case "$1 ${{2:-}}" in
  "--version "*) echo "capsulectl {V} (commit {CLI})" ;;
  "book --version") echo "capsulectl-book {V} (commit {EB})" ;;
  "plugin install") n=$(basename "$3"); n=${{n%%-{V}-*}}; cp "$3" "$P/$n"; chmod +x "$P/$n"
                    echo '{{"version_check":"matches capsulectl {V}"}}' ;;
  "plugin ls")
    out=""
    for f in "$P"/capsulectl-*; do
      [ -x "$f" ] || continue
      n=${{f##*/capsulectl-}}; v={V}; [ ! -f "$STUB/plugin-version-$n" ] || v=$(cat "$STUB/plugin-version-$n")
      view='[]'; [ "$n" != book ] || view='[{{"id":"capsuleviewer.standard-history/v0"}}]'
      out="$out{{\\"name\\":\\"$n\\",\\"path\\":\\"$f\\",\\"version\\":\\"$v\\",\\"presentations\\":$view}},"
    done
    echo "{{\\"plugins\\":[${{out%,}}],\\"refused\\":[]}}" ;;
esac
'''


@unittest.skipUnless(BASH and JQ and SHASUM and P, "needs bash, jq, shasum and a machine with a released capsulectl")
class ReleasePathPlugins(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.stub = pathlib.Path(tmp.name)
        self.home = self.stub / "home"
        self.home.mkdir()
        for name, body in (("git", STUB_GIT), ("curl", STUB_CURL), ("gh", STUB_GH), ("tar", self.tar())):
            write_exe(self.stub / "bin" / name, body)
        # the core asset the stand-in gh serves is the capsulectl stub, so the script installs the stub as the real one
        write_exe(self.stub / "core-body", STUB_CAPSULECTL)
        self.serve(core=True)

    @staticmethod
    def tar():
        return 'while [ $# -gt 0 ]; do [ "$1" != -C ] || mkdir -p "$2/standard-history-module"; shift; done\n'

    def serve(self, core=True, plugins=("judge", "calibration", "result", "my-plugin"), manifest_only=()):
        cli = [f"capsulectl-{V}-{P}"] if core else []
        cli += [f"capsulectl-{n}-{V}-{P}" for n in (*plugins, *manifest_only)]
        (self.stub / "assets-capsule-cli").write_text("\n".join(cli) + "\n")
        (self.stub / "assets-evidencebook").write_text(f"capsulectl-book-{V}-{P}\nstandard-history-{V}.tar.gz\n")
        (self.stub / "log").write_text("")

    def run_install(self):
        env = {"PATH": f"{self.stub / 'bin'}:/usr/bin:/bin:{pathlib.Path(JQ).parent}:{pathlib.Path(SHASUM).parent}",
               "STUB": str(self.stub), "HOME": str(self.home)}
        return subprocess.run([BASH, str(INSTALL)], env=env, capture_output=True, text=True, stdin=subprocess.DEVNULL,
                              timeout=60)

    def plugin_names(self):
        d = self.home / ".local/lib/capsulectl/plugins"
        return sorted(p.name for p in d.glob("capsulectl-*")) if d.is_dir() else []

    def downloads(self):
        return [l for l in (self.stub / "log").read_text().splitlines() if l.startswith("gh release download")]

    def test_every_plugin_of_the_release_is_installed_from_the_same_release(self):
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(self.plugin_names(),
                         ["capsulectl-book", "capsulectl-calibration", "capsulectl-judge", "capsulectl-my-plugin", "capsulectl-result"])
        capsule_cli_downloads = [d for d in self.downloads() if "-R action-state-group/capsule-cli" in d]
        self.assertEqual(len(capsule_cli_downloads), 1, capsule_cli_downloads)
        self.assertIn(f" {V} ", capsule_cli_downloads[0])
        self.assertIn(f"-p capsulectl-*-{V}-{P}", capsule_cli_downloads[0])

    def test_a_second_run_with_the_plugins_in_place_downloads_nothing(self):
        self.assertEqual(self.run_install().returncode, 0)
        (self.stub / "log").write_text("")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(self.downloads(), [])
        self.assertIn("already installed", run.stdout)

    def test_a_missing_plugin_or_one_of_another_version_is_installed_again(self):
        self.assertEqual(self.run_install().returncode, 0)
        (self.home / ".local/lib/capsulectl/plugins/capsulectl-calibration").unlink()
        self.assertEqual(self.run_install().returncode, 0)
        self.assertIn("capsulectl-calibration", self.plugin_names())
        self.assertTrue(self.downloads())
        # an older judge in the right folder is not this release's: it is installed again, and capsulectl still lists the old
        # version, which stops the install with the plugin-load diagnostic
        (self.stub / "plugin-version-judge").write_text("v0.1.1")
        (self.stub / "log").write_text("")
        run = self.run_install()
        self.assertTrue(self.downloads(), run.stdout + run.stderr)
        self.assertNotEqual(run.returncode, 0, run.stdout)
        self.assertIn("does not load capsule-cli", run.stderr)

    def test_a_release_without_judge_or_calibration_stops_and_installs_nothing(self):
        for missing in ("judge", "calibration"):
            self.serve(plugins=tuple(n for n in ("judge", "calibration", "result", "my-plugin") if n != missing))
            run = self.run_install()
            self.assertNotEqual(run.returncode, 0, run.stdout)
            self.assertIn(f"lists no capsulectl-{missing} plugin", run.stderr)
            self.assertEqual(self.plugin_names(), [])

    def test_a_plugin_whose_checksum_fails_installs_nothing(self):
        (self.stub / "tamper").write_text(f"capsulectl-judge-{V}-{P}")
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, run.stdout)
        self.assertEqual(self.plugin_names(), [])

    def test_the_book_plugin_installed_is_evidencebooks_not_a_capsule_cli_asset_of_the_same_name(self):
        self.serve(plugins=("judge", "calibration", "book"))
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        launcher = (self.home / ".local/lib/capsulectl/plugins/capsulectl-book").read_text()
        self.assertIn("from evidencebook", launcher)


if __name__ == "__main__":
    unittest.main()
