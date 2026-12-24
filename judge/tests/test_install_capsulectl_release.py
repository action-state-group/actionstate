"""examples/quickstart/install_capsulectl.sh, release path: the core and the plugins come from their own releases (evidencebook#1929, #2048).

Since capsule-cli v0.1.15 the judge, calibration, ... verbs are separate release assets (capsulectl-<name>-<version>-<platform>),
and since evidencebook#1950 an evidencebook capsulectl release carries a core with its own version, so the release, the core and
capsule-cli's plugin release are three different numbers here (EB, CORE, CLI). The script reads the core's name from
evidencebook's SHA256SUMS, picks the newest capsule-cli release whose judge was built for that core, reads the plugin names from
its SHA256SUMS, checks each against it and against the core's version, and installs them with the --main path's
cli_plugins_install. The stand-in GitHub below serves releases whose SHA256SUMS holds real digests (real shasum), launchers that
answer cli-plugin-metadata, and a capsulectl that refuses a plugin built for another core as the real one does.

    python3 -m unittest test_install_capsulectl_release
"""
import hashlib
import json
import os
import pathlib
import platform
import re
import shlex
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
EB, CORE, CLI = "v0.1.16", "v0.1.18", "v0.1.20"   # the evidencebook release, its core, capsule-cli's release built for that core
OLD_CLI, OLD_CORE = "v0.1.17", "v0.1.17"            # a capsule-cli release built for the core before
NEXT_CLI = "v0.1.21"                                 # a capsule-cli release built for a core newer than evidencebook's
CLI_SHA, EB_SHA, CORE_SHA = "a" * 40, "b" * 40, "c" * 40
SYSTEM, MACHINE = platform.system(), platform.machine()
P = {("Darwin", "arm64"): "darwin-arm64", ("Linux", "x86_64"): "linux-amd64",
     ("Linux", "aarch64"): "linux-arm64", ("Linux", "arm64"): "linux-arm64"}.get((SYSTEM, MACHINE))


def write_exe(path, body):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("#!/bin/bash\n" + textwrap.dedent(body))
    path.chmod(path.stat().st_mode | stat.S_IEXEC)


# git serves the tags listed in $STUB/tags-<repository> (one "<commit> <ref>" per line)
STUB_GIT = r'''
[ "$1" = ls-remote ] || exit 2
shift; [ "$1" != --tags ] || shift
repo=${1##*/}; shift
[ -f "$STUB/tags-$repo" ] || exit 0
while read -r commit ref; do
  for pat in "$@"; do case $ref in $pat) printf '%s\t%s\n' "$commit" "$ref" ;; esac; done
done <"$STUB/tags-$repo"
'''
# curl answers every SHA256SUMS probe with 200 except for a "<repository>/<tag>" line of $STUB/unpublished
STUB_CURL = r'''
url=${!#}
rel=${url#https://github.com/action-state-group/}; rel=${rel%/SHA256SUMS}; rel=${rel%/pairing.json}; rel=${rel/\/releases\/download\//\/}
if grep -qxF "$rel" "$STUB/unpublished" 2>/dev/null; then printf 404; else printf 200; fi
'''
# shasum: the real one, except that `shasum-fail` in $STUB makes a digest computation (not a -c check) fail
STUB_SHASUM = r'''
if [ -f "$STUB/shasum-fail" ]; then case " $* " in *" -c "*) ;; *) exit 1 ;; esac; fi
exec @SHASUM@ "$@"
'''
# gh writes the requested assets of the release (gh release download TAG -R org/repo -D dir -p pattern...): a file per name listed
# in $STUB/assets-<repo>, in which @T@ is the release tag. SHA256SUMS lists them all (so it can name assets that were not asked
# for), with the digest of the file served, or of "tampered" for $STUB/tamper. A capsule-cli plugin is a launcher that answers
# cli-plugin-metadata with the core it was built for: CORE for the release the script is meant to take, OLD_CORE for the older
# one, or what $STUB/core-<tag> or $STUB/plugin-core-<name> says.
STUB_GH = r'''
echo "gh $*" >>"$STUB/log"
[ "$1 $2" = "release download" ] || exit 0
tag=$3; shift 3; dir=.; want=(); repo=
while [ $# -gt 0 ]; do case $1 in -D) dir=$2; shift 2 ;; -R) repo=${2##*/}; shift 2 ;; -p) want+=("$2"); shift 2 ;; *) shift ;; esac; done
vtag=${tag#capsulectl/}
served=$STUB/served-$repo-${tag//\//_}
mkdir -p "$served"
names=()
while read -r f; do
  [ -n "$f" ] || continue
  f=${f//@T@/$vtag}
  if [ -f "$STUB/no-judge-$vtag" ]; then case $f in capsulectl-judge-*) continue ;; esac; fi
  names+=("$f")
  case $f in
    capsulectl-v*) cp "$STUB/core-body" "$served/$f" ;;
    capsulectl-book-*|standard-history-*) printf 'content of %s from %s\n' "$f" "$repo" >"$served/$f" ;;
    capsulectl-*)
      n=${f#capsulectl-}; n=${n%%-v[0-9]*}
      core=$(cat "$STUB/core-$vtag" 2>/dev/null || { [ "$vtag" = @OLD_CLI@ ] && echo @OLD_CORE@ || echo @CORE@; })
      [ ! -f "$STUB/plugin-core-$n" ] || core=$(cat "$STUB/plugin-core-$n")
      printf '#!/bin/bash\n[ "$1" != cli-plugin-metadata ] || echo '"'"'{"name":"%s","version":"%s","core_version":"%s"}'"'"'\n# from %s\n' \
        "$n" "$vtag" "$core" "$repo" >"$served/$f"
      chmod +x "$served/$f" ;;
  esac
done <"$STUB/assets-$repo"
for f in "${want[@]}"; do
  if [ "$f" = SHA256SUMS ]; then
    : >"$dir/SHA256SUMS"
    for a in "${names[@]}"; do
      # a failing shasum must stop the stand-in, never write a line with an empty digest (evidencebook#2230: the installer's awk
      # then reads no name from that line and reports the plugin as missing)
      if [ "$a" = "$(cat "$STUB/tamper" 2>/dev/null)" ]; then src=$STUB/tampered-body; else src=$served/$a; fi
      d=$(shasum -a 256 <"$src") || { echo "stub gh: shasum failed for $a" >&2; exit 1; }
      d=${d%% *}
      [ "${#d}" -eq 64 ] || { echo "stub gh: no digest for $a" >&2; exit 1; }
      echo "$d  $a" >>"$dir/SHA256SUMS"
    done
    # what this call served, kept per call for the failure message (the same release is downloaded more than once)
    n=$(wc -l <"$STUB/log" | tr -d ' ')
    cp "$dir/SHA256SUMS" "$STUB/snap-$n-$repo-$vtag.sums"
    printf '%s\n' "${names[@]}" >"$STUB/snap-$n-$repo-$vtag.assets"
  else
    for g in "$served"/$f; do cp "$g" "$dir/${g##*/}"; done  # $f may be a glob, as gh's -p takes
  fi
done
'''.replace("@OLD_CLI@", OLD_CLI).replace("@OLD_CORE@", OLD_CORE).replace("@CORE@", CORE)
# capsulectl: --version, `plugin install <file>` copies the launcher into this HOME's plugin folder and refuses one built for
# another core (as the real core does), `plugin ls` lists the launchers there with the version they report
STUB_CAPSULECTL = f'''
P=$HOME/.local/lib/capsulectl/plugins
case "$1 ${{2:-}}" in
  "--version "*) echo "capsulectl {CORE} (commit {CORE_SHA})" ;;
  "book --version") echo "capsulectl-book {EB} (commit {EB_SHA})" ;;
  "plugin install")
    [ ! -x "$3" ] || {{ seen=$("$3" cli-plugin-metadata | jq -r '.core_version // empty'); \\
      [ -z "$seen" ] || [ "$seen" = {CORE} ] || {{ echo "capsulectl: not installed: $(basename "$3") is built for capsulectl $seen but this capsulectl is {CORE}; install the matching release, or pass --allow-version-mismatch" >&2; exit 1; }}; }}
    n=$(basename "$3"); n=$(echo "$n" | sed -E 's/-v[0-9]+[.][0-9]+[.][0-9]+-.*//'); cp "$3" "$P/$n"; chmod +x "$P/$n"
    echo '{{"version_check":"matches capsulectl {CORE}"}}' ;;
  "plugin ls")
    out=""
    for f in "$P"/capsulectl-*; do
      [ -x "$f" ] || continue
      n=${{f##*/capsulectl-}}; v=$("$f" cli-plugin-metadata 2>/dev/null | jq -r '.version // empty'); [ -n "$v" ] || v={EB}
      [ ! -f "$STUB/plugin-version-$n" ] || v=$(cat "$STUB/plugin-version-$n")
      view='[]'; [ "$n" != book ] || view='[{{"id":"capsuleviewer.standard-history/v0"}}]'
      out="$out{{\\"name\\":\\"$n\\",\\"path\\":\\"$f\\",\\"version\\":\\"$v\\",\\"presentations\\":$view}},"
    done
    echo "{{\\"plugins\\":[${{out%,}}],\\"refused\\":[]}}" ;;
esac
'''


@unittest.skipUnless(BASH and JQ and SHASUM and P, "needs bash, jq, shasum and a machine with a released capsulectl")
class ReleasePathPlugins(unittest.TestCase):
    PLUGINS = ("judge", "calibration", "contract", "result", "presentation", "my-plugin")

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
        (self.stub / "tampered-body").write_text("tampered\n")
        write_exe(self.stub / "bin" / "shasum", STUB_SHASUM.replace("@SHASUM@", shlex.quote(SHASUM)))
        (self.stub / "tags-evidencebook").write_text(f"{EB_SHA} refs/tags/capsulectl/{EB}\n")
        self.cli_releases(OLD_CLI, CLI)
        self.serve()

    @staticmethod
    def tar():
        return 'while [ $# -gt 0 ]; do [ "$1" != -C ] || mkdir -p "$2/standard-history-module"; shift; done\n'

    def cli_releases(self, *tags):
        (self.stub / "tags-capsule-cli").write_text("".join(f"{CLI_SHA} refs/tags/{t}\n" for t in tags))

    def serve(self, plugins=PLUGINS, core=True):
        cli = ["capsulectl-@T@-" + P] if core else []
        cli += [f"capsulectl-{n}-@T@-{P}" for n in plugins]
        (self.stub / "assets-capsule-cli").write_text("\n".join(cli) + "\n")
        # evidencebook's release: its core has its own version, which is not the release's
        (self.stub / "assets-evidencebook").write_text(
            f"capsulectl-{CORE}-{P}\ncapsulectl-book-@T@-{P}\nstandard-history-@T@.tar.gz\n")
        (self.stub / "log").write_text("")

    def run_install(self):
        for f in self.stub.glob("snap-*"):   # the snapshots of an earlier run are not this run's evidence
            f.unlink()
        env = {"PATH": f"{self.stub / 'bin'}:/usr/bin:/bin:{pathlib.Path(JQ).parent}:{pathlib.Path(SHASUM).parent}",
               "STUB": str(self.stub), "HOME": str(self.home)}
        return subprocess.run([BASH, str(INSTALL)], env=env, capture_output=True, text=True, stdin=subprocess.DEVNULL,
                              timeout=60)

    def test_a_release_before_the_company_one_needs_a_signed_in_gh(self):
        write_exe(self.stub / "bin" / "gh", "#!/bin/bash\nexit 1\n")
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("gh is not signed in to GitHub", run.stderr)
        self.assertEqual(self.plugin_names(), [])

    def detail(self, run):
        """The run's output and both sides of the plugin check: every SHA256SUMS and asset listing the stand-in gh served."""
        out = [run.stdout, run.stderr, "assets-capsule-cli: " + (self.stub / "assets-capsule-cli").read_text()]
        for f in sorted(self.stub.glob("snap-*")):
            out.append(f"{f.name}:\n{f.read_text()}")
        return "\n".join(out)

    def plugin_names(self):
        d = self.home / ".local/lib/capsulectl/plugins"
        return sorted(p.name for p in d.glob("capsulectl-*")) if d.is_dir() else []

    def downloads(self):
        return [l for l in (self.stub / "log").read_text().splitlines() if l.startswith("gh release download")]

    def test_core_release_and_plugin_release_have_three_different_numbers_and_install_together(self):
        run = self.run_install()
        self.assertEqual(run.returncode, 0, self.detail(run))
        self.assertNotIn("allow-version-mismatch", (self.stub / "log").read_text())
        self.assertEqual(self.plugin_names(),
                         ["capsulectl-book", "capsulectl-calibration", "capsulectl-contract", "capsulectl-judge", "capsulectl-my-plugin",
                          "capsulectl-presentation", "capsulectl-result"])
        downloads = self.downloads()
        # the core comes from evidencebook's release, under the core's own version, not from capsule-cli
        eb = [d for d in downloads if "-R action-state-group/evidencebook" in d and f"-p capsulectl-{CORE}-{P}" in d]
        self.assertEqual(len(eb), 1, downloads)
        self.assertIn(f" capsulectl/{EB} ", eb[0])
        cli = [d for d in downloads if "-R action-state-group/capsule-cli" in d and "-p capsulectl-*-" in d]
        self.assertEqual(len(cli), 1, downloads)
        self.assertIn(f" {CLI} ", cli[0])
        self.assertIn(f"-p capsulectl-*-{CLI}-{P}", cli[0])
        self.assertEqual(subprocess.run([str(self.home / ".local/bin/capsulectl"), "--version"], capture_output=True, text=True,
                                        env={"HOME": str(self.home)}).stdout.strip(), f"capsulectl {CORE} (commit {CORE_SHA})")

    def test_a_capsule_cli_release_built_for_another_core_is_skipped_for_the_one_built_for_this_core(self):
        # a release built for a core newer than evidencebook's, then the matching one, then the one before it
        self.cli_releases(OLD_CLI, CLI, NEXT_CLI)
        (self.stub / f"core-{NEXT_CLI}").write_text("v0.1.19")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, self.detail(run))
        cli = [d for d in self.downloads() if "-R action-state-group/capsule-cli" in d and "-p capsulectl-*-" in d]
        self.assertEqual(len(cli), 1, cli)
        self.assertIn(f" {CLI} ", cli[0])

    def test_only_a_capsule_cli_release_built_for_the_core_before_stops_and_installs_nothing(self):
        # the report of evidencebook#2048: capsule-cli's latest plugins were built for core v0.1.17, evidencebook's core is v0.1.18
        self.cli_releases(OLD_CLI)
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, self.detail(run))
        self.assertIn(f"capsulectl {CORE}", run.stderr)
        self.assertIn(f"{OLD_CLI} built for {OLD_CORE}", run.stderr)
        self.assertEqual(self.plugin_names(), [])
        self.assertFalse((self.home / ".local/bin/capsulectl").exists())
        self.assertNotIn("allow-version-mismatch", (self.stub / "log").read_text())

    def test_a_plugin_built_for_another_core_in_the_chosen_release_stops_and_installs_nothing(self):
        (self.stub / "plugin-core-my-plugin").write_text(OLD_CORE)
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, self.detail(run))
        self.assertIn(f"capsulectl-my-plugin was built for capsulectl {OLD_CORE}, not {CORE}", run.stderr)
        self.assertEqual(self.plugin_names(), [])

    def test_a_second_run_with_the_plugins_in_place_downloads_only_the_list(self):
        self.assertEqual(self.run_install().returncode, 0)
        (self.stub / "log").write_text("")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, self.detail(run))
        # only evidencebook's SHA256SUMS, which names the core the machine is compared with
        downloads = self.downloads()
        self.assertEqual(len(downloads), 1, downloads)
        self.assertTrue(downloads[0].endswith("-p SHA256SUMS"), downloads)
        self.assertIn("already installed", run.stdout)

    def test_a_missing_plugin_or_one_built_for_another_core_is_installed_again(self):
        self.assertEqual(self.run_install().returncode, 0)
        (self.home / ".local/lib/capsulectl/plugins/capsulectl-calibration").unlink()
        self.assertEqual(self.run_install().returncode, 0)
        self.assertIn("capsulectl-calibration", self.plugin_names())
        self.assertTrue(len(self.downloads()) > 1)
        # a judge built for the core before is not this release's, whatever version it reports: it is installed again
        write_exe(self.home / ".local/lib/capsulectl/plugins/capsulectl-judge",
                  f"""[ "$1" != cli-plugin-metadata ] || echo '{{"name":"judge","version":"{OLD_CLI}","core_version":"{OLD_CORE}"}}'\n""")
        (self.stub / "log").write_text("")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, self.detail(run))
        self.assertTrue(len(self.downloads()) > 1, self.downloads())
        got = subprocess.run([str(self.home / ".local/lib/capsulectl/plugins/capsulectl-judge"), "cli-plugin-metadata"],
                             capture_output=True, text=True).stdout
        self.assertIn(f'"core_version":"{CORE}"', got)

    def test_a_plugin_listed_at_another_version_stops_the_install_with_the_plugin_load_diagnostic(self):
        (self.stub / "plugin-version-judge").write_text("v0.1.1")
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, self.detail(run))
        self.assertIn("does not load capsule-cli", run.stderr)

    def test_no_output_is_piped_into_a_quiet_grep(self):
        # grep -q stops at its match; under pipefail the writer may then die of SIGPIPE and the match reads as none, so a
        # listed plugin was sometimes reported missing (evidencebook#2230). The race needs load, so the form is refused here.
        quiet = re.compile(r"(?<!\|)\|(?!\|)&?\s*[ef]?grep\s+(?:-\S+\s+)*?(?:-[a-zA-Z]*q[a-zA-Z]*|--quiet|--silent)\s")
        for bad in ("w | grep -qx a", "w |\n  grep -q a", "w | grep --quiet a", "w | grep -F -q a", "w |& egrep -q a"):
            self.assertRegex(bad, quiet)
        for good in ("w || grep -q a f", "grep -q a <<<b", "w | grep a", "w | grep -F quiet"):
            self.assertNotRegex(good, quiet)
        code = "\n".join(l for l in INSTALL.read_text().splitlines() if not l.lstrip().startswith("#"))
        self.assertNotRegex(code, quiet)

    def test_a_release_missing_any_plugin_the_quickstart_needs_stops_and_installs_nothing(self):
        for missing in ("judge", "calibration", "contract", "result", "presentation"):
            self.serve(plugins=tuple(n for n in self.PLUGINS if n != missing))
            run = self.run_install()
            self.assertNotEqual(run.returncode, 0, self.detail(run))
            # a release without a judge is no candidate at all; any other missing plugin is named
            want = "lists no judge" if missing == "judge" else f"lists no capsulectl-{missing} plugin"
            self.assertIn(want, run.stderr, self.detail(run))
            self.assertEqual(self.plugin_names(), [], missing)

    def test_a_matching_release_is_found_however_many_newer_ones_were_built_for_another_core(self):
        newer = [f"v0.1.{n}" for n in range(30, 38)]
        self.cli_releases(OLD_CLI, CLI, *newer)
        for t in newer:
            (self.stub / f"core-{t}").write_text("v0.2.0")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, self.detail(run))
        cli = [d for d in self.downloads() if "-R action-state-group/capsule-cli" in d and "-p capsulectl-*-" in d]
        self.assertIn(f" {CLI} ", cli[0])

    def test_an_old_release_without_a_judge_is_skipped_and_named_in_the_stop_message(self):
        self.cli_releases("v0.1.5", OLD_CLI)
        (self.stub / "no-judge-v0.1.5").write_text("")
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, self.detail(run))
        self.assertIn("v0.1.5 lists no judge", run.stderr)
        self.assertIn(f"{OLD_CLI} built for {OLD_CORE}", run.stderr)
        self.assertEqual(self.plugin_names(), [])

    def test_a_plugin_whose_checksum_fails_installs_nothing(self):
        (self.stub / "tamper").write_text(f"capsulectl-judge-{CLI}-{P}")
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, self.detail(run))
        self.assertIn("FAILED", run.stdout + run.stderr, self.detail(run))
        self.assertNotIn("stub gh", run.stderr, self.detail(run))
        self.assertEqual(self.plugin_names(), [])

    def test_a_shasum_that_fails_stops_the_stand_in_instead_of_serving_a_line_without_a_digest(self):
        (self.stub / "shasum-fail").write_text("")
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, self.detail(run))
        self.assertIn("stub gh: shasum failed for ", run.stderr, self.detail(run))
        self.assertNotIn("lists no capsulectl-", run.stderr, self.detail(run))
        self.assertEqual(self.plugin_names(), [])
        # the stand-in stopped before serving any list, and the working shasum serves only well-formed lines
        self.assertEqual(list(self.stub.glob("snap-*.sums")), [])
        (self.stub / "shasum-fail").unlink()
        self.assertEqual(self.run_install().returncode, 0)
        sums = list(self.stub.glob("snap-*.sums"))
        self.assertTrue(sums)
        for f in sums:
            for line in f.read_text().splitlines():
                self.assertRegex(line, r"^[0-9a-f]{64}  \S+$", f.name)

    def test_the_book_plugin_installed_is_evidencebooks_not_a_capsule_cli_asset_of_the_same_name(self):
        self.serve(plugins=("judge", "calibration", "contract", "result", "presentation", "book"))
        run = self.run_install()
        self.assertEqual(run.returncode, 0, self.detail(run))
        launcher = (self.home / ".local/lib/capsulectl/plugins/capsulectl-book").read_text()
        self.assertIn("from evidencebook", launcher)


COMPANY = "v0.2.0"
NINE = ("book", "judge", "calibration", "contract", "discover", "map", "result", "settlement", "presentation")
# curl for a company release: a probe (-o /dev/null) answers 200 when $STUB/dl/<tag>/<file> exists, else 404; a download copies it
STUB_CURL_COMPANY = r'''
url=${!#}
out=; prev=; for a in "$@"; do [ "$prev" != -o ] || out=$a; prev=$a; done
rel=${url#https://github.com/action-state-group/}; rel=${rel#*/releases/download/}
if [ "$out" = /dev/null ]; then
  [ ! -f "$STUB/offline" ] || { echo "curl: (6) Could not resolve host" >&2; exit 6; }
  if [ -f "$STUB/dl/$rel" ]; then printf 200; else printf 404; fi; exit 0
fi
echo "curl $url" >>"$STUB/log"
cp "$STUB/dl/$rel" "$out" 2>/dev/null || exit 22
'''
# gh: signed in unless $STUB/gh-signed-out; one older than 2.68 (no --source-ref) when $STUB/gh-old; verify fails when $STUB/bad-signature
STUB_GH_COMPANY = r'''
echo "gh $*" >>"$STUB/log"
case "$1 $2" in
  "auth status") [ ! -f "$STUB/gh-signed-out" ] ;;
  "attestation verify")
    if [ -f "$STUB/gh-no-attestation" ]; then echo 'unknown command "attestation" for "gh"' >&2; exit 1; fi
    if [ "$3" = --help ]; then
      if [ -f "$STUB/gh-old" ]; then echo "  --signer-workflow"; else echo "  --source-digest  --source-ref"; fi
    else
      if [ -f "$STUB/bad-signature" ]; then echo "Error: error getting bundle version: validation error: unsupported media type:" >&2; exit 1; fi
      [ ! -f "$STUB/gh-old" ]
    fi ;;
esac
'''


@unittest.skipUnless(BASH and JQ and SHASUM and P, "needs bash, jq, shasum and a machine with a released capsulectl")
class CompanyRelease(unittest.TestCase):
    """A published actionstate/vX.Y.Z: everything comes from that one release, held to its pairing.json."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.stub = pathlib.Path(tmp.name)
        self.home = self.stub / "home"
        self.home.mkdir()
        for name, body in (("git", STUB_GIT), ("curl", STUB_CURL_COMPANY), ("gh", STUB_GH_COMPANY),
                           ("tar", ReleasePathPlugins.tar())):
            write_exe(self.stub / "bin" / name, body)
        (self.stub / "tags-actionstate").write_text(f"{EB_SHA} refs/tags/actionstate/{COMPANY}\n")
        (self.stub / "log").write_text("")
        self.dl = self.stub / "dl" / "actionstate" / COMPANY
        self.release()

    def release(self, edit=None, core_version_of=None):
        self.dl.mkdir(parents=True, exist_ok=True)
        files = {f"capsulectl-{CORE}-{P}": ("core", "#!/bin/bash\n" + textwrap.dedent(
            STUB_CAPSULECTL.replace(EB, COMPANY)))}
        for n in NINE:
            core = (core_version_of or {}).get(n, CORE)
            files[f"capsulectl-{n}-{COMPANY}-{P}"] = ("company", "#!/bin/bash\n" +
                f"""[ "$1" != cli-plugin-metadata ] || echo '{{"name":"{n}","version":"{COMPANY}","core_version":"{core}"}}'\n""")
        files[f"standard-history-{COMPANY}.tar.gz"] = ("company", "history\n")
        files[f"capsule-engine-{COMPANY}-{P}"] = ("company", "#!/bin/bash\n")
        for name, (_, body) in files.items():
            (self.dl / name).write_text(body)
        (self.dl / "SHA256SUMS").write_text("x\n")
        (self.dl / "pairing.json.sigstore.json").write_text("{}\n")
        doc = {"schema": "actionstate-pairing/1", "company_version": COMPANY[1:], "tag": f"actionstate/{COMPANY}",
               "commit": EB_SHA, "signer": {"repository": "action-state-group/actionstate",
                                            "workflow": ".github/workflows/release.yml"},
               "core": {"version": CORE, "release_tag": f"capsulectl/{CORE}", "repository": "action-state-group/capsule-evidence",
                        "signer": {"repository": "action-state-group/capsule-evidence",
                                   "workflow": ".github/workflows/capsulectl-release.yml"}},
               "assets": [{"name": n, "origin": o,
                           "sha256": hashlib.sha256((self.dl / n).read_bytes()).hexdigest()}
                          for n, (o, _) in files.items()]}
        if edit:
            edit(doc)
        (self.dl / "pairing.json").write_text(json.dumps(doc))

    def run_install(self, path=None):
        env = {"PATH": path or f"{self.stub / 'bin'}:/usr/bin:/bin:{pathlib.Path(JQ).parent}:{pathlib.Path(SHASUM).parent}",
               "STUB": str(self.stub), "HOME": str(self.home)}
        return subprocess.run([BASH, str(INSTALL)], env=env, capture_output=True, text=True, stdin=subprocess.DEVNULL,
                              timeout=60)

    def installed(self):
        d = self.home / ".local/lib/capsulectl/plugins"
        return sorted(p.name for p in d.glob("capsulectl-*")) if d.is_dir() else []

    def refused(self, why):
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn(why, run.stderr)
        self.assertEqual(self.installed(), [])
        self.assertFalse((self.home / ".local/bin/capsulectl").exists())

    def test_installs_the_core_and_every_plugin_from_the_one_release(self):
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(self.installed(), sorted(f"capsulectl-{n}" for n in NINE))
        self.assertIn("signature checked", run.stdout)
        self.assertTrue(os.access(self.home / ".local/bin/capsule-engine", os.X_OK))
        log = (self.stub / "log").read_text()
        self.assertNotIn("capsule-cli", log)
        self.assertNotIn("capsulectl/v", log)
        self.assertIn(f"--source-ref refs/tags/actionstate/{COMPANY} --source-digest {EB_SHA}", log)

    def test_an_existing_install_is_replaced_in_place_and_its_own_files_are_kept(self):
        keep = self.home / ".config/capsulectl/profile.json"
        keep.parent.mkdir(parents=True)
        keep.write_text("mine\n")
        write_exe(self.home / ".local/lib/capsulectl/plugins/capsulectl-judge", "echo old\n")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn(COMPANY, (self.home / ".local/lib/capsulectl/plugins/capsulectl-judge").read_text())
        self.assertEqual(keep.read_text(), "mine\n")

    def test_an_engine_that_cannot_run_is_installed_again(self):
        self.assertEqual(self.run_install().returncode, 0)
        engine = self.home / ".local/bin/capsule-engine"
        engine.chmod(0o644)
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertNotIn("already installed", run.stdout)
        self.assertTrue(os.access(engine, os.X_OK))

    def test_a_second_run_downloads_only_pairing_and_a_changed_plugin_is_reinstalled(self):
        self.assertEqual(self.run_install().returncode, 0)
        (self.stub / "log").write_text("")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("already installed", run.stdout)
        self.assertNotIn(f"-{CORE}-{P}", (self.stub / "log").read_text())
        # a plugin of the same core and version but other bytes is not this release's
        judge = self.home / ".local/lib/capsulectl/plugins/capsulectl-judge"
        judge.write_text(judge.read_text() + "# another build\n")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertNotIn("already installed", run.stdout)

    def test_a_signed_out_gh_still_checks_the_bundle(self):
        (self.stub / "gh-signed-out").write_text("")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("signature checked", run.stdout)

    def test_without_gh_it_says_not_checked_and_prints_the_command(self):
        (self.stub / "bin/gh").unlink()
        tools = self.stub / "tools"  # every system command but gh: /usr/bin holds one on a CI runner
        tools.mkdir()
        for t in [*pathlib.Path("/usr/bin").iterdir(), *pathlib.Path("/bin").iterdir(), pathlib.Path(JQ), pathlib.Path(SHASUM)]:
            if t.name != "gh" and not (tools / t.name).is_symlink():
                (tools / t.name).symlink_to(t)
        run = self.run_install(path=f"{self.stub / 'bin'}:{tools}")
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("signature not checked", run.stdout)
        self.assertIn("gh attestation verify pairing.json", run.stdout)
        self.assertNotIn("verified", run.stdout)

    def test_a_gh_too_old_for_the_check_says_not_checked_and_installs(self):
        (self.stub / "gh-old").write_text("")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("signature not checked", run.stdout)
        self.assertIn("update gh and run the install again", run.stdout)

    def test_a_gh_with_no_attestation_command_gets_the_same_not_checked_line(self):
        (self.stub / "gh-no-attestation").write_text("")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("signature not checked", run.stdout)
        self.assertIn("Or check it yourself with gh 2.68 or later:", run.stdout)
        self.assertNotIn("could not confirm", run.stderr)

    def test_a_release_capsulectl_does_not_load_leaves_the_installed_one(self):
        (self.stub / "plugin-version-judge").write_text("v0.0.1\n")
        keep = self.home / ".local/lib/capsulectl/plugins/capsulectl-judge"
        write_exe(keep, "echo old\n")
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("nothing was installed", run.stderr)
        self.assertIn("echo old", keep.read_text())
        self.assertFalse((self.home / ".local/bin/capsulectl").exists())

    def test_a_bad_signature_stops_with_nothing_installed_and_never_falls_back(self):
        (self.stub / "bad-signature").write_text("")
        (self.stub / "tags-evidencebook").write_text(f"{EB_SHA} refs/tags/capsulectl/{EB}\n")
        self.refused("could not confirm that pairing.json was signed by")
        # a new enough gh that fails for any reason refuses, whatever its error says: never "not checked"
        run = self.run_install()
        self.assertIn("unsupported media type", run.stderr)
        self.assertNotIn("signature not checked", run.stdout)
        self.assertNotIn("capsulectl/", (self.stub / "log").read_text())

    def test_pairing_json_cannot_name_another_signer(self):
        self.release(lambda d: d["signer"].update(repository="someone/else"))
        self.refused("is not one this installer accepts")

    def test_another_commit_or_core_identity_is_refused(self):
        for name, edit in (("commit", lambda d: d.update(commit="0" * 40)),
                           ("repository", lambda d: d["core"].update(repository="someone/else")),
                           ("signer", lambda d: d["core"].update(signer={})),
                           ("tag", lambda d: d["core"].update(release_tag="capsulectl/v9.9.9"))):
            with self.subTest(name):
                self.release(edit=edit)
                self.refused("is not one this installer accepts")

    def test_a_core_that_reports_another_version_replaces_nothing(self):
        core = self.dl / f"capsulectl-{CORE}-{P}"

        def other(doc):
            core.write_text("#!/bin/bash\necho 'capsulectl v0.0.1 (commit x)'\n")
            next(a for a in doc["assets"] if a["name"] == core.name)["sha256"] = hashlib.sha256(core.read_bytes()).hexdigest()

        self.release(edit=other)
        self.refused("not " + CORE)

    def test_an_unknown_schema_is_refused(self):
        self.release(lambda d: d.update(schema="actionstate-pairing/2"))
        self.refused("is not one this installer accepts")

    def test_a_missing_launcher_and_a_duplicated_one_are_refused(self):
        name = f"capsulectl-map-{COMPANY}-{P}"
        self.release(lambda d: d.update(assets=[a for a in d["assets"] if a["name"] != name]))
        self.refused(f"does not list {name}")
        self.release(lambda d: d["assets"].extend([a for a in d["assets"] if a["name"] == name]))
        self.refused(f"does not list {name}")

    def test_an_asset_that_differs_from_its_digest_is_refused(self):
        (self.dl / f"capsulectl-judge-{COMPANY}-{P}").write_text("tampered\n")
        self.refused("nothing was installed")

    def test_a_plugin_built_for_another_core_is_refused(self):
        self.release(core_version_of={"judge": OLD_CORE})
        self.refused(f"capsulectl-judge was built for capsulectl {OLD_CORE}")

    def test_a_tag_with_no_published_release_and_a_release_candidate_leave_the_old_path(self):
        (self.dl / "pairing.json").unlink()
        (self.dl / "SHA256SUMS").unlink()
        (self.stub / "tags-actionstate").write_text(
            f"{EB_SHA} refs/tags/actionstate/{COMPANY}\n{EB_SHA} refs/tags/actionstate/{COMPANY}-rc1\n")
        run = self.run_install()
        # no company release: the old path, which here has no published capsulectl release either
        self.assertIn("no published capsulectl release was found", run.stderr, run.stdout + run.stderr)

    def test_a_company_release_missing_its_sums_is_still_the_company_release(self):
        (self.dl / "SHA256SUMS").unlink()
        (self.stub / "tags-evidencebook").write_text(f"{EB_SHA} refs/tags/capsulectl/{EB}\n")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn(f"from release actionstate/{COMPANY}: installed", run.stdout)

    def test_a_company_release_missing_its_pairing_stops_and_never_takes_the_old_path(self):
        (self.dl / "pairing.json").unlink()
        (self.stub / "tags-evidencebook").write_text(f"{EB_SHA} refs/tags/capsulectl/{EB}\n")
        self.refused("could not download pairing.json")

    def test_a_failed_lookup_stops_and_never_takes_the_old_path(self):
        (self.stub / "offline").write_text("")
        (self.stub / "tags-evidencebook").write_text(f"{EB_SHA} refs/tags/capsulectl/{EB}\n")
        self.refused("could not ask GitHub")


if __name__ == "__main__":
    unittest.main()
