"""examples/quickstart/install_capsulectl.sh, release path: everything comes from one company release actionstate/vX.Y.Z, held to
its pairing.json (evidencebook#1297, #3038). The stand-in GitHub below serves that release's files with real digests (real
shasum), launchers that answer cli-plugin-metadata, and a capsulectl that refuses a plugin built for another core as the real
one does.

    python3 -m unittest test_install_capsulectl_release
"""
import hashlib
import json
import os
import pathlib
import platform
import re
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
EB, CORE = "v0.1.16", "v0.1.18"   # a release from before the company one, and the core inside the company release
OLD_CORE = "v0.1.17"               # a core a plugin may wrongly be built for
EB_SHA, CORE_SHA = "b" * 40, "c" * 40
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
# capsulectl: --version, `plugin install <file>` copies the launcher into this HOME's plugin folder and refuses one built for
# another core (as the real core does), `plugin ls` lists the launchers there with the version they report
STUB_CAPSULECTL = f'''
P=$HOME/.local/lib/capsulectl/plugins
case "$1 ${{2:-}}" in
  "--version "*) echo "capsulectl {CORE} (commit {CORE_SHA})" ;;
  "book --version") echo "capsulectl-book {EB} (commit {EB_SHA})" ;;
  "plugin install")
    [ ! -f "$STUB/flaky-load" ] || {{ rm "$STUB/flaky-load"; echo "capsulectl: operation failed" >&2; exit 1; }}
    [ ! -x "$3" ] || {{ seen=$("$3" cli-plugin-metadata | jq -r '.core_version // empty'); \\
      [ -z "$seen" ] || [ "$seen" = {CORE} ] || {{ echo "capsulectl: not installed: $(basename "$3") is built for capsulectl $seen but this capsulectl is {CORE}; install the matching release, or pass --allow-version-mismatch" >&2; exit 1; }}; }}
    n=$(basename "$3"); n=$(echo "$n" | sed -E 's/-v[0-9]+[.][0-9]+[.][0-9]+-.*//'); cp "$3" "$P/$n"; chmod +x "$P/$n"
    [ -f "$STUB/version-check" ] && echo "{{\\"version_check\\":\\"$(cat "$STUB/version-check")\\"}}" || echo '{{"version_check":"matches capsulectl {CORE}"}}' ;;
  "plugin ls")
    [ ! -f "$STUB/refuse-book" ] || {{ echo "{{\\"plugins\\":[],\\"refused\\":[{{\\"path\\":\\"$P/capsulectl-book\\"}}]}}"; exit 0; }}
    out=""
    for f in "$P"/capsulectl-*; do
      [ -x "$f" ] || continue
      n=${{f##*/capsulectl-}}; v=$("$f" cli-plugin-metadata 2>/dev/null | jq -r '.version // empty'); [ -n "$v" ] || v={EB}
      [ ! -f "$STUB/plugin-version-$n" ] || v=$(cat "$STUB/plugin-version-$n")
      view='[]'; [ "$n" != book ] || view='[{{"id":"capsuleviewer.standard-history/v0"}}]'
      [ "$n" != deal ] || [ ! -f "$P/capsulectl-deal.d/receipt.js" ] || view='[{{"id":"stub.receipt/v0"}}]'
      [ "$n" != book ] || [ ! -x "$STUB/shadow" ] || f=$STUB/shadow
      out="$out{{\\"name\\":\\"$n\\",\\"path\\":\\"$f\\",\\"version\\":\\"$v\\",\\"presentations\\":$view}},"
    done
    echo "{{\\"plugins\\":[${{out%,}}],\\"refused\\":$(cat "$STUB/refused" 2>/dev/null || echo '[]')}}" ;;
esac
'''


TAR = ('d=standard-history-module; case "$*" in *deal-view*) d=capsulectl-deal.d ;; esac\n'
       'while [ $# -gt 0 ]; do [ "$1" != -C ] || { mkdir -p "$2/$d"; [ $d != capsulectl-deal.d ] || : >"$2/$d/receipt.js"; }; shift; done\n')
COMPANY, NEXT = "v0.2.0", "v0.2.1"
TEN = ("book", "judge", "calibration", "contract", "deal", "discover", "map", "result", "settlement", "presentation")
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
# $STUB/flaky names a file whose next download fails, once; $STUB/broken one that always does
for f in flaky broken; do
  if [ -f "$STUB/$f" ] && [ "${url##*/}" = "$(cat "$STUB/$f")" ]; then
    [ "$f" = broken ] || rm "$STUB/$f"
    echo "curl: (56) Recv failure" >&2; exit 56
  fi
done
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
                           ("tar", TAR)):
            write_exe(self.stub / "bin" / name, body)
        (self.stub / "tags-actionstate").write_text(f"{EB_SHA} refs/tags/actionstate/{COMPANY}\n")
        (self.stub / "log").write_text("")
        self.dl = self.stub / "dl" / "actionstate" / COMPANY
        self.release()

    def release(self, edit=None, core_version_of=None, version=COMPANY):
        dl = self.stub / "dl" / "actionstate" / version
        dl.mkdir(parents=True, exist_ok=True)
        files = {f"capsulectl-{CORE}-{P}": ("core", "#!/bin/bash\n" + textwrap.dedent(
            STUB_CAPSULECTL.replace(EB, version)))}
        for n in TEN:
            core = (core_version_of or {}).get(n, CORE)
            pages = ',"presentations":[{"manifest":{"id":"stub.receipt/v0"}}]' if n == "deal" else ""
            files[f"capsulectl-{n}-{version}-{P}"] = ("company", "#!/bin/bash\n" +
                f"""[ "$1" != cli-plugin-metadata ] || echo '{{"name":"{n}","version":"{version}","core_version":"{core}"{pages}}}'\n""")
        files[f"standard-history-{version}.tar.gz"] = ("company", "history\n")
        files[f"deal-view-{version}.tar.gz"] = ("company", "view\n")
        files[f"capsule-engine-{version}-{P}"] = ("company", "#!/bin/bash\n")
        for name, (_, body) in files.items():
            (dl / name).write_text(body)
        (dl / "SHA256SUMS").write_text("x\n")
        (dl / "pairing.json.sigstore.json").write_text("{}\n")
        doc = {"schema": "actionstate-pairing/1", "company_version": version[1:], "tag": f"actionstate/{version}",
               "commit": EB_SHA, "signer": {"repository": "action-state-group/actionstate",
                                            "workflow": ".github/workflows/release.yml"},
               "core": {"version": CORE, "release_tag": f"capsulectl/{CORE}", "repository": "action-state-group/capsule-evidence",
                        "signer": {"repository": "action-state-group/capsule-evidence",
                                   "workflow": ".github/workflows/capsulectl-release.yml"}},
               "assets": [{"name": n, "origin": o,
                           "sha256": hashlib.sha256((dl / n).read_bytes()).hexdigest()}
                          for n, (o, _) in files.items()]}
        if edit:
            edit(doc)
        (dl / "pairing.json").write_text(json.dumps(doc))

    def run_install(self, path=None):
        env = {"PATH": path or f"{self.stub / 'bin'}:/usr/bin:/bin:{pathlib.Path(JQ).parent}:{pathlib.Path(SHASUM).parent}",
               "STUB": str(self.stub), "HOME": str(self.home)}
        return subprocess.run([BASH, str(INSTALL)], env=env, capture_output=True, text=True, stdin=subprocess.DEVNULL,
                              timeout=60)

    def downloads(self):
        """The files the run downloaded (release probes are not logged), by name."""
        return [l.rsplit("/", 1)[1] for l in (self.stub / "log").read_text().splitlines() if l.startswith("curl ")]

    def installed(self):
        d = self.home / ".local/lib/capsulectl/plugins"
        return sorted(p.name for p in d.glob("capsulectl-*") if p.is_file()) if d.is_dir() else []

    def refused(self, why):
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn(why, run.stderr)
        self.assertEqual(self.installed(), [])
        self.assertFalse((self.home / ".local/bin/capsulectl").exists())

    def test_installs_the_core_and_every_plugin_from_the_one_release(self):
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(self.installed(), sorted(f"capsulectl-{n}" for n in TEN))
        self.assertIn("signature checked", run.stdout)
        self.assertTrue(os.access(self.home / ".local/bin/capsule-engine", os.X_OK))
        log = (self.stub / "log").read_text()
        self.assertNotIn("capsule-cli", log)
        self.assertNotIn("capsulectl/v", log)
        self.assertNotIn("capsule-cli", INSTALL.read_text().split("# --main DIR")[0])
        self.assertIn(f"--source-ref refs/tags/actionstate/{COMPANY} --source-digest {EB_SHA}", log)

    def test_a_download_that_fails_once_is_tried_again(self):
        (self.stub / "flaky").write_text("pairing.json")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("curl: (56)", run.stderr)
        self.assertIn("retrying once", run.stderr)

    def test_a_download_that_keeps_failing_stops_naming_the_cause_and_that_a_rerun_is_safe(self):
        (self.stub / "broken").write_text(f"capsulectl-judge-{COMPANY}-{P}")
        self.refused("running this again is safe")
        self.assertEqual(self.downloads().count(f"capsulectl-judge-{COMPANY}-{P}"), 2)

    def test_a_plugin_load_that_fails_once_is_tried_again(self):
        (self.stub / "flaky-load").write_text("")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("retrying the plugin load once", run.stderr)

    def test_an_existing_install_is_replaced_in_place_and_its_own_files_are_kept(self):
        keep = self.home / ".config/capsulectl/profile.json"
        keep.parent.mkdir(parents=True)
        keep.write_text("mine\n")
        write_exe(self.home / ".local/lib/capsulectl/plugins/capsulectl-judge", "echo old\n")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn(COMPANY, (self.home / ".local/lib/capsulectl/plugins/capsulectl-judge").read_text())
        self.assertEqual(keep.read_text(), "mine\n")

    def test_it_says_what_it_found_and_what_it_installs_and_why_before_replacing(self):
        target = self.home / ".local/bin/capsulectl"
        write_exe(target, 'echo "capsulectl v9.9.9 (commit abc)"\n')
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        said = (f"found capsulectl v9.9.9 at {target}; replacing it with {CORE}, "
                f"the version release actionstate/{COMPANY}'s plugins are built for\n")
        self.assertEqual(run.stdout.count(said), 1, run.stdout)  # the trial install in the scratch HOME says nothing
        self.assertLess(run.stdout.index(said), run.stdout.index("book plugin:"))  # the first thing it replaces reports
        self.assertNotIn("on your PATH", run.stdout)

    def test_the_replaced_capsulectl_on_the_path_is_not_named_twice(self):
        target = self.home / ".local/bin/capsulectl"
        write_exe(target, 'echo "capsulectl v9.9.9 (commit abc)"\n')
        path = f"{target.parent}:{self.stub / 'bin'}:/usr/bin:/bin:{pathlib.Path(JQ).parent}:{pathlib.Path(SHASUM).parent}"
        run = self.run_install(path)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("replacing it with", run.stdout)
        self.assertNotIn("on your PATH", run.stdout)

    def test_a_build_of_main_says_it_too_before_it_replaces(self):
        main = INSTALL.read_text().split("install_main() {")[1].split("# ---- A company release")[0]
        self.assertLess(main.index('say_found "$CORE_V"'), main.index("install_set || die \"capsulectl does not load the book plugin just"))

    def test_a_fresh_install_replaces_nothing_and_another_capsulectl_on_the_path_is_named(self):
        other = self.stub / "bin" / "capsulectl"
        write_exe(other, "exit 1\n")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn(f"no capsulectl at {self.home / '.local/bin/capsulectl'}; installing {CORE}, ", run.stdout)
        self.assertNotIn("replacing", run.stdout)
        self.assertIn(f"note: capsulectl on your PATH is {other} (of an unreadable version)", run.stdout)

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
        self.assertEqual(self.downloads(), ["pairing.json", "pairing.json.sigstore.json"])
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

    def test_a_newer_release_is_installed_over_the_one_before(self):
        self.assertEqual(self.run_install().returncode, 0)
        self.release(version=NEXT)
        (self.stub / "tags-actionstate").write_text(
            f"{EB_SHA} refs/tags/actionstate/{COMPANY}\n{EB_SHA} refs/tags/actionstate/{NEXT}\n")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn(f"from release actionstate/{NEXT}: installed", run.stdout)
        self.assertIn(NEXT, (self.home / ".local/lib/capsulectl/plugins/capsulectl-judge").read_text())

    def test_a_missing_view_or_plugin_or_another_capsulectl_is_installed_again(self):
        self.assertEqual(self.run_install().returncode, 0)
        plugins = self.home / ".local/lib/capsulectl/plugins"
        for name, breakit in (
                ("the view", lambda: shutil.rmtree(plugins / "standard-history-module")),
                ("the deal view", lambda: shutil.rmtree(plugins / "capsulectl-deal.d")),
                ("one deal view file", lambda: (plugins / "capsulectl-deal.d/receipt.js").unlink()),
                ("the plugin", lambda: (plugins / "capsulectl-calibration").unlink()),
                ("capsulectl", lambda: (self.home / ".local/bin/capsulectl").write_text("#!/bin/bash\necho other\n"))):
            with self.subTest(broken=name):
                breakit()
                run = self.run_install()
                self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
                self.assertNotIn("already installed", run.stdout)
                self.assertIn("already installed", self.run_install().stdout)

    def test_a_book_launcher_on_another_root_is_not_taken_for_this_one(self):
        self.assertEqual(self.run_install().returncode, 0)
        write_exe(self.stub / "shadow", "echo shadow\n")
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("does not load release", run.stderr)
        self.assertIn("plugin ls, as the trial install saw it", run.stderr)
        self.assertIn(str(self.stub / "shadow"), run.stderr)

    def test_a_launcher_capsulectl_refuses_is_never_run(self):
        self.assertEqual(self.run_install().returncode, 0)
        ran = self.stub / "book-ran"
        write_exe(self.home / ".local/lib/capsulectl/plugins/capsulectl-book", f"touch {ran}\n")
        (self.stub / "refuse-book").write_text("")
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertFalse(ran.exists(), "the refused launcher was run")

    def test_another_refused_plugin_is_named_and_does_not_stop_the_install(self):
        (self.stub / "refused").write_text('[{"path": "/x/capsulectl-other", "reason": "handshake failed"}]')
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("capsulectl refuses another plugin", run.stderr)
        self.assertIn("already installed", self.run_install().stdout)

    def test_a_development_build_line_is_printed_once_with_what_was_not_checked(self):
        # through the script's own entry, not the helper alone (#1220)
        (self.stub / "version-check").write_text("not checked: this capsulectl is a development build (main-abc1234)")
        run = self.run_install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        want = ("not checked: this capsulectl is a development build (main-abc1234); "
                "the capsulectl version this plugin was built for was not compared with this capsulectl's")
        self.assertEqual(run.stdout.count(want), 1, run.stdout)

    def test_a_failed_lookup_changes_nothing_already_installed(self):
        self.assertEqual(self.run_install().returncode, 0)
        before = (self.home / ".local/bin/capsulectl").read_text()
        (self.stub / "offline").write_text("")
        (self.stub / "log").write_text("")
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("could not ask GitHub", run.stderr)
        self.assertEqual(self.downloads(), [])
        self.assertEqual((self.home / ".local/bin/capsulectl").read_text(), before)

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

    def test_the_notice_comes_before_the_first_thing_it_downloads_or_replaces(self):
        # A release that fails its first digest check replaces nothing, and the notice is already out.
        target = self.home / ".local/bin/capsulectl"
        write_exe(target, 'echo "capsulectl v9.9.9 (commit abc)"\n')
        before = target.read_text()
        (self.dl / f"capsulectl-{CORE}-{P}").write_text("tampered\n")
        run = self.run_install()
        self.assertNotEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn(f"found capsulectl v9.9.9 at {target}; replacing it with {CORE}", run.stdout)
        self.assertEqual(target.read_text(), before)

    def test_a_plugin_built_for_another_core_is_refused(self):
        self.release(core_version_of={"judge": OLD_CORE})
        self.refused(f"capsulectl-judge was built for capsulectl {OLD_CORE}")

    def test_without_a_published_company_release_it_stops_and_installs_nothing(self):
        (self.dl / "pairing.json").unlink()
        (self.dl / "SHA256SUMS").unlink()
        self.refused("no published capsulectl release was found")
        # an older capsulectl/ release is published: it is no company release, and nothing is taken from it
        (self.stub / "tags-evidencebook").write_text(f"{EB_SHA} refs/tags/capsulectl/{EB}\n")
        old = self.stub / "dl" / "capsulectl" / EB
        old.mkdir(parents=True)
        (old / "SHA256SUMS").write_text("x\n")
        self.refused("not a company release")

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
