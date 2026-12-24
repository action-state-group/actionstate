"""examples/quickstart/setup.sh and the re-run skip of examples/quickstart/install_capsulectl.sh (evidencebook-skills#837).

setup.sh runs against a local stand-in of this repository (a bare git repository whose install_capsulectl.sh only logs)
with a temporary HOME and stand-in gh and python3, so each test sees what it clones, moves, installs or refuses.
install_capsulectl.sh runs against a stand-in GitHub (git ls-remote, the SHA256SUMS probes and `gh release download`),
whose downloaded capsulectl and plugin are scripts that answer --version and `plugin ls` as the released ones do.

    python3 -m unittest tests.test_quickstart_setup
"""
import json
import os
import pathlib
import re
import shlex
import shutil
import stat
import subprocess
import sys
import tempfile
import textwrap

import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
SETUP = ROOT / "examples" / "quickstart" / "setup.sh"
INSTALL = ROOT / "examples" / "quickstart" / "install_capsulectl.sh"
HELPER = ROOT / "examples" / "latest_release.sh"
BASH = shutil.which("bash")
GIT = shutil.which("git")
JQ = shutil.which("jq")


def write_exe(path, body):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("#!/bin/bash\n" + textwrap.dedent(body))
    path.chmod(path.stat().st_mode | stat.S_IEXEC)


def git(*args, cwd=None):
    env = {**os.environ, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid", "GIT_COMMITTER_NAME": "t",
           "GIT_COMMITTER_EMAIL": "t@example.invalid", "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_SYSTEM": "/dev/null"}
    return subprocess.run([GIT, *args], cwd=cwd, env=env, check=True, capture_output=True, text=True).stdout.strip()


# The tools setup.sh needs, each linked into the test's own bin folder so one can be left out.
TOOLS = ("git", "curl", "jq", "shasum", "tar", "bash", "mkdir", "dirname", "cat", "rm", "mktemp", "env", "grep", "sed",
         "awk", "sort", "uname", "basename", "ls", "cp", "mv", "touch", "printf", "head", "tr", "install", "chmod")


@unittest.skipUnless(BASH and GIT and JQ and pathlib.Path("/bin/bash").exists(), "needs bash, git and jq")
class SetUp(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.t = pathlib.Path(tmp.name)
        self.home = self.t / "home"
        self.home.mkdir()
        self.log = self.t / "log"
        self.log.write_text("")
        # the stand-in repository: this setup.sh, and an install_capsulectl.sh that logs and puts a capsulectl in place
        src = self.t / "src"
        (src / "examples" / "quickstart").mkdir(parents=True)
        shutil.copy(SETUP, src / "examples" / "quickstart" / "setup.sh")
        write_exe(src / "examples" / "quickstart" / "install_capsulectl.sh", f'''\
            echo "install_capsulectl $(git -C "$(dirname "$0")" rev-parse --short=7 HEAD)${{*:+ $*}}" >>"{self.log}"
            [ ! -f "{self.t}/build-fails" ] || {{ echo "capsulectl main did not build" >&2; exit 1; }}
            mkdir -p ~/.local/bin && printf '#!/bin/bash\\necho "capsulectl v0.0.1 (commit cccccccccccccccccccccccccccccccccccccccc)"\\n' >~/.local/bin/capsulectl
            chmod +x ~/.local/bin/capsulectl
            ''')
        git("init", "-q", "-b", "main", cwd=src)
        git("add", ".", cwd=src)
        git("commit", "-q", "-m", "first", cwd=src)
        self.first = git("rev-parse", "HEAD", cwd=src)
        (src / "README.md").write_text("second\n")
        git("add", ".", cwd=src)
        git("commit", "-q", "-m", "second", cwd=src)
        self.second = git("rev-parse", "HEAD", cwd=src)
        self.origin = self.t / "origin.git"
        git("clone", "-q", "--bare", str(src), str(self.origin))
        self.src = src
        # the tools: real ones linked in, gh and python3 stand-ins
        self.bin = self.t / "bin"
        self.bin.mkdir()
        for name in TOOLS:
            real = shutil.which(name)
            if real:
                (self.bin / name).symlink_to(real)
        write_exe(self.bin / "gh", f'''\
            echo "gh $*" >>"{self.log}"
            [ "$1 $2" != "auth status" ] || [ ! -f "{self.t}/signed-out" ]
            ''')
        # python3 -m venv makes a .venv whose python logs pip installs and says the packages are there once installed
        write_exe(self.bin / "python3", f'''\
            case "$1" in
              -c) case "$2" in *version_info*) [ ! -f "{self.t}/old-python" ] ;; *) exit 0 ;; esac; exit ;;
              -m) [ "$2" = venv ] || exit 2; d=${{!#}}; [ "$3" != --clear ] || rm -rf "$d"; mkdir -p "$d/bin"; echo "venv $d" >>"{self.log}"
                  : >"$d/bin/activate"
                  cat >"$d/bin/python" <<'PY'
            #!/bin/bash
            d=$(cd "$(dirname "$0")/.." && pwd)
            case "$1" in
              -m) [ "$3" = --version ] && exit 0; echo "pip ${{*:3}}" >>"{self.log}"; touch "$d/installed" ;;
              -) [ -f "$d/installed" ] ;;
            esac
            PY
                  chmod +x "$d/bin/python" ;;
              *) exit 2 ;;
            esac
            ''')

    def run_setup(self, script=SETUP, args=(), **env):
        e = {"PATH": str(self.bin), "HOME": str(self.home), "QUICKSTART_REPO_URL": str(self.origin), **env}
        return subprocess.run(["/bin/bash", str(script), *args], env=e, capture_output=True, text=True,
                              stdin=subprocess.DEVNULL, timeout=60)

    @property
    def checkout(self):
        return self.home / "outcome-report" / "evidencebook-skills"

    def logged(self):
        return self.log.read_text().splitlines()

    def assert_stopped(self, run, words):
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        lines = run.stderr.strip().splitlines()
        self.assertEqual(len(lines), 1, run.stderr)
        self.assertTrue(lines[0].startswith("Set-up stopped: "), run.stderr)
        self.assertIn(words, lines[0])

    def test_a_fresh_machine_gets_the_checkout_capsulectl_and_the_venv(self):
        run = self.run_setup()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(git("rev-parse", "HEAD", cwd=self.checkout), self.second)
        log = self.logged()
        self.assertIn(f"install_capsulectl {self.second[:7]}", log)
        self.assertIn("pip install --quiet pyyaml rfc8785 jsonschema jevals==0.1.4", log)
        # the two lines a person types next, since this script cannot change the terminal that ran it
        self.assertIn('  cd ~/outcome-report/evidencebook-skills && . .venv/bin/activate\n'
                      '  export PATH="$VIRTUAL_ENV/bin:$HOME/.local/bin:$PATH"\n', run.stdout)
        # the runbook's step 2 shows the same two lines
        runbook = (ROOT / "examples" / "quickstart" / "RUNBOOK.md").read_text()
        self.assertIn("cd ~/outcome-report/evidencebook-skills && . .venv/bin/activate\n"
                      'export PATH="$VIRTUAL_ENV/bin:$HOME/.local/bin:$PATH"\n', runbook)
        self.assertIn(f"Set-up is done at evidencebook {self.second[:7]}, capsulectl v0.0.1", run.stdout)

    def test_the_two_printed_lines_work_from_any_folder_and_an_active_venv(self):
        """Typed as printed, from another folder and in a terminal with another venv active, they enter the checkout
        (whose name holds a space, a quote and a $) and put its python ahead of ~/.local/bin, with capsulectl found."""
        for d in (self.t / "my 'reports' $HOME", self.home / "under home 'x' $PATH"):
            with self.subTest(folder=str(d)):
                self.typed_lines_work(d)

    def typed_lines_work(self, d):
        run = self.run_setup(QUICKSTART_DIR=str(d))
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        lines = [l.strip() for l in run.stdout.rstrip("\n").splitlines()[-2:]]
        write_exe(self.home / ".local/bin/python3", "")  # a python of the person's own there
        venv = d / "evidencebook-skills" / ".venv"
        shutil.rmtree(venv)  # a real venv, for its real activate script
        other = self.t / "other-venv"
        for v in (venv, other):
            subprocess.run([sys.executable, "-m", "venv", "--without-pip", str(v)], check=True)
        typed = f". {shlex.quote(str(other))}/bin/activate\ncd /\n" + "\n".join(lines) + \
            "\npwd; command -v python3; command -v capsulectl\n"
        out = subprocess.run(["/bin/bash", "-c", typed], env={"PATH": str(self.bin), "HOME": str(self.home)},
                             capture_output=True, text=True, timeout=60)
        self.assertEqual(out.stdout.splitlines(), [str(d / "evidencebook-skills"), str(venv / "bin" / "python3"),
                                                   str(self.home / ".local/bin/capsulectl")], out.stderr)

    def test_a_venv_cut_short_is_made_again(self):
        venv = self.checkout / ".venv"
        for name, cut in (("python there, pip not", lambda: write_exe(venv / "bin" / "python", "exit 1\n")),
                          ("activate missing", lambda: (venv / "bin" / "activate").unlink()),
                          ("activate a folder", lambda: ((venv / "bin" / "activate").unlink(),
                                                         (venv / "bin" / "activate").mkdir()))):
            with self.subTest(cut=name):
                self.assertEqual(self.run_setup().returncode, 0)
                cut()
                self.log.write_text("")
                run = self.run_setup()
                self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
                self.assertIn(f"venv {venv}", self.logged())

    def test_a_second_run_moves_nothing_and_makes_no_new_venv(self):
        self.assertEqual(self.run_setup().returncode, 0)
        self.log.write_text("")
        run = self.run_setup()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn(f"evidencebook: already at {self.second[:7]}", run.stdout)
        self.assertIn("already made", run.stdout)
        log = self.logged()
        # install_capsulectl.sh is asked again: its own check decides whether a newer release is there (InstallSkip)
        self.assertIn(f"install_capsulectl {self.second[:7]}", log)
        self.assertFalse([l for l in log if l.startswith(("venv ", "pip "))], log)

    def test_a_newer_main_is_followed(self):
        self.assertEqual(self.run_setup().returncode, 0)
        (self.src / "README.md").write_text("third\n")
        git("commit", "-q", "-am", "third", cwd=self.src)
        git("push", "-q", str(self.origin), "main", cwd=self.src)
        third = git("rev-parse", "HEAD", cwd=self.src)
        run = self.run_setup()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(git("rev-parse", "HEAD", cwd=self.checkout), third)

    def test_a_ref_is_kept_from_both_entry_points(self):
        run = self.run_setup(QUICKSTART_REF=self.first)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(git("rev-parse", "HEAD", cwd=self.checkout), self.first)
        # the checked-out path, at the same ref: stays there, and the checkout's own copy ran the rest
        run = self.run_setup(script=self.checkout / "examples" / "quickstart" / "setup.sh", QUICKSTART_REF=self.first)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(git("rev-parse", "HEAD", cwd=self.checkout), self.first)
        self.assertIn(f"install_capsulectl {self.first[:7]}", self.logged())

    def test_an_unknown_ref_stops(self):
        self.assert_stopped(self.run_setup(QUICKSTART_REF="no-such-branch"), "could not get branch no-such-branch")

    def test_a_ref_that_is_not_a_branch_or_a_full_commit_is_refused(self):
        git("tag", "v-tag", self.first, cwd=self.src)
        git("push", "-q", str(self.origin), "v-tag", cwd=self.src)
        for ref in ("main:refs/heads/x", "--upload-pack=x"):
            with self.subTest(ref=ref):
                self.assert_stopped(self.run_setup(QUICKSTART_REF=ref), "neither a full commit id nor a branch name")
        # a tag is not a branch: it is looked up as refs/heads/v-tag, which origin does not have
        self.assert_stopped(self.run_setup(QUICKSTART_REF="v-tag"), "could not get branch v-tag")
        # an annotated tag's own id is not a commit id
        git("tag", "-a", "-m", "t", "v-annotated", self.first, cwd=self.src)
        git("push", "-q", str(self.origin), "v-annotated", cwd=self.src)
        tag_id = git("rev-parse", "v-annotated", cwd=self.src)
        self.assert_stopped(self.run_setup(QUICKSTART_REF=tag_id), "is not a commit")
        # a short commit id reads as a branch name, which origin does not have
        self.assert_stopped(self.run_setup(QUICKSTART_REF=self.first[:7]), f"could not get branch {self.first[:7]}")

    def test_a_branch_deleted_at_origin_is_not_taken_from_an_earlier_fetch(self):
        git("push", "-q", str(self.origin), f"{self.first}:refs/heads/try", cwd=self.src)
        self.assertEqual(self.run_setup(QUICKSTART_REF="try").returncode, 0)
        git("fetch", "-q", "origin", cwd=self.checkout)  # origin/try is now in the checkout
        git("push", "-q", str(self.origin), ":refs/heads/try", cwd=self.src)
        git("tag", "try", self.second, cwd=self.src)  # a tag of the same name is not taken for the branch
        git("push", "-q", str(self.origin), "refs/tags/try", cwd=self.src)
        self.assert_stopped(self.run_setup(QUICKSTART_REF="try"), "could not get branch try")
        self.assertEqual(git("rev-parse", "HEAD", cwd=self.checkout), self.first)

    def test_python_older_than_3_10_stops_before_anything_is_done(self):
        (self.t / "old-python").write_text("")
        script = self.t / "a folder" / "setup.sh"  # the path is as downloaded to a mktemp folder: it may hold a space
        script.parent.mkdir()
        shutil.copy(SETUP, script)
        run = self.run_setup(script, args=("--continue",))
        self.assert_stopped(run, "older than 3.10")
        # the message names the retry (#1075): a newer Python's folder first on PATH, the Homebrew form written out,
        # the script and its options as a shell reads them back
        self.assertIn("brew install python@3.12", run.stderr)
        self.assertIn('PATH="$(brew --prefix python@3.12)/libexec/bin:$PATH" /bin/bash ' + str(script).replace(" ", "\\ ") + " --continue\n", run.stderr)  # bash's %q writes a space as backslash space
        self.assertFalse(self.checkout.exists())

    def test_the_older_python_retry_line_keeps_the_variables_set_for_this_run(self):
        # a QUICKSTART_REF given to this run is not in the script's own arguments, so the line names it (#1075)
        (self.t / "old-python").write_text("")
        run = self.run_setup(QUICKSTART_REF="a branch", QUICKSTART_DIR=str(self.t / "my dir"))
        self.assert_stopped(run, "older than 3.10")
        self.assertIn(f"/libexec/bin:$PATH\" QUICKSTART_REF=a\\ branch QUICKSTART_DIR={str(self.t / 'my dir').replace(' ', chr(92) + ' ')} /bin/bash ", run.stderr)

    def test_the_retry_the_python_message_gives_makes_the_environment_with_the_newer_python(self):
        (self.t / "old-python").write_text("")
        script = self.t / "a folder" / "setup.sh"
        script.parent.mkdir()
        shutil.copy(SETUP, script)
        stopped = self.run_setup(script)
        self.assert_stopped(stopped, "older than 3.10")
        # what `brew --prefix python@3.12`/libexec/bin holds: a python3 that is 3.10 or later
        brew = self.t / "brew-python" / "libexec" / "bin"
        brew.mkdir(parents=True)
        newer = (self.bin / "python3").read_text().replace(f'[ ! -f "{self.t}/old-python" ]', "true")
        write_exe(brew / "python3", newer)
        write_exe(self.bin / "brew", f'[ "$1 $2" = "--prefix python@3.12" ] && echo "{self.t}/brew-python"')
        # the line the message gives, run as a person pastes it
        line = stopped.stderr.split("then run: ", 1)[1].strip()  # the message ends with the line
        run = subprocess.run(["/bin/bash", "-c", line],
                             env={"PATH": str(self.bin), "HOME": str(self.home), "QUICKSTART_REPO_URL": str(self.origin)},
                             capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertTrue((self.checkout / ".venv" / "bin" / "python").exists())

    def test_an_ssh_clone_of_this_repository_is_accepted(self):
        url = "https://github.com/action-state-group/evidencebook"
        git("clone", "-q", str(self.origin), str(self.checkout))
        git("remote", "set-url", "origin", "git@github.com:action-state-group/evidencebook.git", cwd=self.checkout)
        # the URL setup.sh expects is the public one; the clone's fetch goes to the local stand-in through insteadOf
        cfg = self.t / "gitconfig"
        cfg.write_text(f'[url "{self.origin}"]\n\tinsteadOf = git@github.com:action-state-group/evidencebook.git\n')
        run = self.run_setup(QUICKSTART_REPO_URL=url, GIT_CONFIG_GLOBAL=str(cfg))
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)

    def test_a_checkout_of_the_old_repository_moves_to_evidencebook(self):
        """A checkout made when this code lived in evidencebook-skills: same history, so origin is changed, not refused."""
        url = "https://github.com/action-state-group/evidencebook"
        git("clone", "-q", str(self.origin), str(self.checkout))
        git("remote", "set-url", "origin", "https://github.com/action-state-group/evidencebook-skills", cwd=self.checkout)
        cfg = self.t / "gitconfig"
        cfg.write_text(f'[url "{self.origin}"]\n\tinsteadOf = {url}\n')
        run = self.run_setup(QUICKSTART_REPO_URL=url, GIT_CONFIG_GLOBAL=str(cfg))
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("Moving", run.stdout)
        self.assertEqual(git("config", "remote.origin.url", cwd=self.checkout), url)

    def test_an_old_checkout_with_changes_of_its_own_keeps_its_origin(self):
        """The address is changed only in a clean checkout: changes of its own stop set-up before anything is touched."""
        url = "https://github.com/action-state-group/evidencebook"
        old = "https://github.com/action-state-group/evidencebook-skills"
        git("clone", "-q", str(self.origin), str(self.checkout))
        git("remote", "set-url", "origin", old, cwd=self.checkout)
        tracked = next(iter(git("ls-files", cwd=self.checkout).splitlines()))
        with open(self.checkout / tracked, "a") as f:
            f.write("mine\n")
        run = self.run_setup(QUICKSTART_REPO_URL=url)
        self.assert_stopped(run, "has changes of its own")
        self.assertEqual(git("config", "remote.origin.url", cwd=self.checkout), old)

    def test_a_missing_tool_stops(self):
        for tool in ("jq",):
            with self.subTest(tool=tool):
                kept = self.t / f"kept-{tool}"
                (self.bin / tool).rename(kept)
                try:
                    self.assert_stopped(self.run_setup(), f"{tool} is not installed")
                finally:
                    kept.rename(self.bin / tool)
                self.assertFalse(self.checkout.exists())

    def test_a_folder_that_is_not_a_checkout_stops(self):
        self.checkout.mkdir(parents=True)
        (self.checkout / "notes.txt").write_text("mine\n")
        self.assert_stopped(self.run_setup(), "is there but is not a git checkout")
        self.assertEqual((self.checkout / "notes.txt").read_text(), "mine\n")

    def test_a_folder_inside_another_checkout_stops(self):
        other = self.t / "outer"
        git("clone", "-q", str(self.origin), str(other))
        (other / "examples" / "evidencebook-skills").mkdir()  # the checkout's place is a folder inside "outer"
        run = self.run_setup(QUICKSTART_DIR=str(other / "examples"))
        self.assert_stopped(run, "is there but is not a git checkout")
        self.assertEqual(git("rev-parse", "HEAD", cwd=other), self.second)

    def test_an_origin_that_only_looks_like_this_repository_stops(self):
        git("clone", "-q", str(self.origin), str(self.checkout))
        url = "https://github.com/action-state-group/evidencebook-skills"
        for bad in ("https://example.org/x@github.com:action-state-group/evidencebook-skills",
                    "https://example.org/action-state-group/evidencebook-skills",
                    "github.com/action-state-group/evidencebook-skills"):  # a local path, not GitHub
            with self.subTest(origin=bad):
                git("remote", "set-url", "origin", bad, cwd=self.checkout)
                self.assert_stopped(self.run_setup(QUICKSTART_REPO_URL=url), "not " + url)

    def test_an_origin_with_several_urls_stops(self):
        git("clone", "-q", str(self.origin), str(self.checkout))
        git("config", "--add", "remote.origin.url", str(self.t / "elsewhere.git"), cwd=self.checkout)
        self.assert_stopped(self.run_setup(), "several URLs for origin")

    def test_a_checkout_of_another_repository_stops(self):
        other = self.t / "other.git"
        git("clone", "-q", "--bare", str(self.src), str(other))
        git("clone", "-q", str(other), str(self.checkout))
        self.assert_stopped(self.run_setup(), "not " + str(self.origin))

    def test_a_checkout_with_changes_of_its_own_is_not_moved(self):
        git("clone", "-q", str(self.origin), str(self.checkout))
        git("checkout", "-q", "--detach", self.first, cwd=self.checkout)
        (self.checkout / "examples" / "quickstart" / "install_capsulectl.sh").write_text("# changed\n")
        self.assert_stopped(self.run_setup(), "has changes of its own")
        self.assertEqual(git("rev-parse", "HEAD", cwd=self.checkout), self.first)
        self.assertFalse([l for l in self.logged() if not l.startswith("gh auth")], self.logged())

    def test_an_unknown_option_stops(self):
        e = {"PATH": str(self.bin), "HOME": str(self.home)}
        run = subprocess.run(["/bin/bash", str(SETUP), "--nightly"], env=e, capture_output=True, text=True,
                             stdin=subprocess.DEVNULL, timeout=60)
        self.assert_stopped(run, "unknown option --nightly")

    def test_the_clones_leave_old_file_contents_behind(self):
        # actionstate#2710: a full clone was most of the set-up's time on CI
        # README.md changes in a third commit, so its old content is only in the history
        old_blob = git("rev-parse", f"{self.second}:README.md", cwd=self.src)
        (self.src / "README.md").write_text("third\n")
        git("commit", "-q", "-am", "third", cwd=self.src)
        third = git("rev-parse", "HEAD", cwd=self.src)
        git("push", "-q", str(self.origin), "main", cwd=self.src)
        self.siblings()
        sibling = self.home / "outcome-report" / "evidencebook"
        origins = {self.checkout: self.origin, sibling: self.org / "evidencebook"}
        for origin in origins.values():
            git("config", "uploadpack.allowFilter", "true", cwd=origin)
        urls = {"QUICKSTART_REPO_URL": self.origin.as_uri(), "QUICKSTART_ORG_URL": self.org.as_uri()}
        run = self.run_main(**urls)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        for checkout in origins:
            self.assertEqual(git("config", "remote.origin.partialclonefilter", cwd=checkout), "blob:none", checkout)
            self.assertEqual(git("rev-parse", "HEAD", cwd=checkout), third)
            self.assertIn(f"?{old_blob}", git("rev-list", "--objects", "--all", "--missing=print", cwd=checkout), checkout)
        # a commit that needs it is still set up: git fetches the blob then
        run = self.run_setup(QUICKSTART_REF=self.second, QUICKSTART_REPO_URL=urls["QUICKSTART_REPO_URL"])
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual((self.checkout / "README.md").read_text(), "second\n")

    # ---- --main (evidencebook-skills#1007) --------------------------------------------------------------------------
    def siblings(self, *tools):
        """The repositories --main resolves, as local stand-ins, and stand-ins for the tools it needs."""
        self.org = self.t / "org"
        self.heads = {}
        for name in ("evidencebook",):  # the viewer is report/viewer of it (evidencebook#1629)
            git("clone", "-q", "--bare", str(self.src), str(self.org / name))
            self.heads[name] = self.second
        for tool in tools or ("go", "node", "npm"):
            write_exe(self.bin / tool, "")

    def run_main(self, args=("--main",), **env):
        return self.run_setup(args=args, **{"QUICKSTART_ORG_URL": str(self.org), **env})

    @property
    def resolved(self):
        return self.home / "outcome-report" / "resolved.txt"

    def installs(self):
        return [l for l in self.logged() if l.startswith("install_capsulectl")]

    def test_main_survives_the_hand_off_and_records_the_commits(self):
        self.siblings()
        folder = self.home / "outcome-report"
        for name, kwargs in (("--main", {}), ("QUICKSTART_SETUP_MAIN", {"args": (), "QUICKSTART_SETUP_MAIN": "1"})):
            with self.subTest(asked=name):
                self.log.write_text("")
                run = self.run_main(**kwargs)
                self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
                self.assertEqual(self.installs(), [f"install_capsulectl {self.second[:7]} --main {folder}"])
                self.assertEqual(self.resolved.read_text(),
                                 f"mode: main\nevidencebook-skills: {self.second}\nevidencebook: {self.second}\n"
                                 f"capsule-evidence: cccccccccccccccccccccccccccccccccccccccc\n")
                self.assertIn(f"Built from (main, recorded in {self.resolved})", run.stdout)
                self.assertTrue((self.checkout / ".venv").is_dir())

    def test_a_checkout_whose_setup_does_not_know_main_stops_instead_of_installing_a_release(self):
        self.siblings()
        (self.src / "examples" / "quickstart" / "setup.sh").write_text(
            '#!/bin/bash\n[ "$*" = --continue ] || { echo "unknown option ${*:2}" >&2; exit 1; }\necho released\n')
        git("commit", "-q", "-am", "a setup.sh from before --main", cwd=self.src)
        git("push", "-q", str(self.origin), "HEAD:refs/heads/old", cwd=self.src)
        run = self.run_main(args=(), QUICKSTART_SETUP_MAIN="1", QUICKSTART_REF="old")
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn("unknown option --main", run.stderr)
        self.assertNotIn("released", run.stdout)

    def test_main_follows_a_newer_main_and_update_makes_no_venv(self):
        self.siblings()
        self.assertEqual(self.run_main().returncode, 0)
        git("push", "-q", "-f", str(self.org / "evidencebook"), f"{self.first}:refs/heads/main", cwd=self.src)
        shutil.rmtree(self.checkout / ".venv")
        self.log.write_text("")
        run = self.run_main(args=("--main", "--update"))
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn(f"evidencebook: {self.first}\n", self.resolved.read_text())
        self.assertFalse((self.checkout / ".venv").exists())
        self.assertEqual(len(self.installs()), 1)

    def test_update_without_main_stops(self):
        self.assert_stopped(self.run_setup(args=("--update",)), "--update is for --main only")
        self.assertFalse(self.checkout.exists())

    def test_the_default_set_up_needs_no_go_and_drops_a_main_record(self):
        self.siblings()
        self.assertEqual(self.run_main().returncode, 0)
        for tool in ("go", "node", "npm"):
            (self.bin / tool).unlink()
        self.log.write_text("")
        run = self.run_setup()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(self.installs(), [f"install_capsulectl {self.second[:7]}"])
        self.assertFalse(self.resolved.exists())

    def test_main_without_go_node_or_npm_stops_before_anything_is_done(self):
        for missing in ("go", "node", "npm"):
            with self.subTest(missing=missing):
                shutil.rmtree(self.t / "org", ignore_errors=True)
                self.siblings()
                (self.bin / missing).unlink()
                self.assert_stopped(self.run_main(), f"{missing} is not installed")
                self.assertFalse(self.checkout.exists())

    def test_a_main_that_cannot_be_fetched_stops_and_no_older_one_is_taken(self):
        self.siblings()
        self.assertEqual(self.run_main().returncode, 0)
        git("update-ref", "-d", "refs/heads/main", cwd=self.org / "evidencebook")  # origin/main stays in the checkout
        self.log.write_text("")
        run = self.run_main()
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn("Set-up stopped: could not get evidencebook's main", run.stderr)
        self.assertEqual(self.installs(), [])
        self.assertFalse(self.resolved.exists())

    def test_a_main_that_does_not_build_stops_with_no_release_instead(self):
        self.siblings()
        self.assertEqual(self.run_main().returncode, 0)
        (self.t / "build-fails").write_text("")
        self.log.write_text("")
        run = self.run_main()
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn("capsulectl main did not build", run.stderr)
        self.assertIn("Set-up stopped: capsulectl was not built from main", run.stderr)
        self.assertEqual(len(self.installs()), 1, "a second install (a release fallback) ran")
        self.assertIn("--main", self.installs()[0])
        self.assertFalse(self.resolved.exists())

    def test_a_sibling_with_changes_of_its_own_is_not_built_from(self):
        self.siblings()
        self.assertEqual(self.run_main().returncode, 0)
        (self.home / "outcome-report" / "evidencebook" / "examples" / "quickstart" / "setup.sh").write_text("# mine\n")
        self.log.write_text("")
        run = self.run_main()
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn("evidencebook has changes of its own", run.stderr)
        self.assertEqual(self.installs(), [])

    def test_a_sibling_with_an_untracked_file_is_not_built_from(self):
        self.siblings()
        self.assertEqual(self.run_main().returncode, 0)
        (self.home / "outcome-report" / "evidencebook" / "extra.go").write_text("package main\n")
        self.log.write_text("")
        run = self.run_main()
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn("evidencebook has changes of its own", run.stderr)
        self.assertEqual(self.installs(), [])

    def test_shellcheck(self):
        sc = shutil.which("shellcheck")
        if not sc:
            self.skipTest("shellcheck is not installed")
        run = subprocess.run([sc, str(SETUP)], capture_output=True, text=True)
        self.assertEqual(run.returncode, 0, run.stdout)

    def test_setup_names_no_capsulectl_version_and_installs_through_the_script(self):
        text = SETUP.read_text()
        self.assertIn("examples/quickstart/install_capsulectl.sh", text)
        for copied in ("gh release download", "SHA256SUMS", "latest_release.sh", "plugin install"):
            self.assertNotIn(copied, text)
        self.assertNotRegex(text, r"\bv0\.1\.\d+")


# The stand-in GitHub for install_capsulectl.sh: git serves $STUB/tags/<repository>, curl answers a SHA256SUMS probe with
# 200 for each "<repository>/<tag>" line of $STUB/published, and gh writes the release's files: SHA256SUMS, a capsulectl
# and a book plugin that answer --version with the version and the commit $STUB/commit-<repository> names, and the view.
STUB_GIT = r'''
[ "$1" = ls-remote ] || exit 2
shift; [ "$1" != --tags ] || shift
repo=${1##*/}; shift
[ -f "$STUB/tags/$repo" ] || exit 0
while read -r commit ref; do
  for pat in "$@"; do case $ref in $pat) printf '%s\t%s\n' "$commit" "$ref" ;; esac; done
done <"$STUB/tags/$repo"
'''
STUB_CURL = r'''
url=${!#}
rel=${url#https://github.com/action-state-group/}; rel=${rel%/SHA256SUMS}; rel=${rel%/pairing.json}; rel=${rel/\/releases\/download\//\/}
if grep -qxF "$rel" "$STUB/published"; then printf 200; else printf 404; fi
'''
STUB_GH = r'''
echo "gh $*" >>"$STUB/log"
[ "$1 $2" = "release download" ] || exit 0
tag=$3; shift 3; dir=.; files=(); repo=
while [ $# -gt 0 ]; do case $1 in -D) dir=$2; shift 2 ;; -R) repo=${2##*/}; shift 2 ;; -p) files+=("$2"); shift 2 ;; *) shift ;; esac; done
v=${tag#capsulectl/}
case "$(uname -s)-$(uname -m)" in Darwin-arm64) plat=darwin-arm64 ;; Linux-x86_64) plat=linux-amd64 ;; *) plat=linux-arm64 ;; esac
# the release's own list: evidencebook's names its core (here at the release's number) beside the book plugin and the view,
# capsule-cli's names the plugins the quickstart needs
case $repo in
  evidencebook) listed=("capsulectl-$v-$plat" "capsulectl-book-$v-$plat" "standard-history-$v.tar.gz") ;;
  *) listed=(); for n in judge calibration contract result presentation; do listed+=("capsulectl-$n-$v-$plat"); done ;;
esac
: >"$dir/SHA256SUMS"
for f in "${listed[@]}"; do echo "0000000000000000000000000000000000000000000000000000000000000000  $f" >>"$dir/SHA256SUMS"; done
for f in "${files[@]}"; do
  case $f in
    SHA256SUMS) continue ;;
    capsulectl-\**) for g in "${listed[@]}"; do
        sed "s/@V@/$v/g; s/@C@/$(cat "$STUB/commit-capsule-cli-$v")/" "$STUB/capsulectl.tmpl" >"$dir/$g"; done ;;
    capsulectl-book-*) sed "s/@V@/$v/g; s/@C@/$(cat "$STUB/commit-evidencebook-$v")/" "$STUB/book.tmpl" >"$dir/$f" ;;
    capsulectl-*) sed "s/@V@/$v/g; s/@C@/$(cat "$STUB/commit-capsule-cli-$v")/" "$STUB/capsulectl.tmpl" >"$dir/$f" ;;
    standard-history-*) printf 'view' >"$dir/$f" ;;
  esac
done
'''
CAPSULECTL_TMPL = r'''
P=$HOME/.local/lib/capsulectl/plugins
case "$1 ${2:-}" in
  "--version "*) echo "capsulectl @V@ (commit @C@)" ;;
  "cli-plugin-metadata "*) echo '{"version":"@V@","core_version":"@V@"}' ;;
  "book --version") [ ! -f "$STUB/refuse-book" ] || exit 1
                   if [ -x "$STUB/shadow" ]; then "$STUB/shadow"; else "$P/capsulectl-book" --version; fi ;;
  "plugin install") n=$(basename "$3"); case $n in capsulectl-book-*) n=capsulectl-book ;; esac
                    cp "$3" "$P/$n"; chmod +x "$P/$n"
                    echo "{\"version_check\":\"$(cat "$STUB/version-check" 2>/dev/null || echo "matches capsulectl @V@")\"}" ;;
  "plugin ls") if [ -f "$STUB/refuse-book" ]; then
                 echo "{\"plugins\":[],\"refused\":[{\"path\":\"$P/capsulectl-book\"}]}"
               elif [ -x "$P/capsulectl-book" ]; then
                 v=$("$P/capsulectl-book" --version | awk '{print $2}')
                 path=$P/capsulectl-book; [ ! -x "$STUB/shadow" ] || path=$STUB/shadow
                 view='[]'; [ ! -d "$P/standard-history-module" ] || view='[{"id":"capsuleviewer.standard-history/v0"}]'
                 refused=$(cat "$STUB/refused" 2>/dev/null || echo '[]')
                 more=; for f in "$P"/capsulectl-*; do n=${f##*/capsulectl-}; [ "$n" = book ] || more="$more,{\"name\":\"$n\",\"path\":\"$f\",\"version\":\"$v\"}"; done
                 echo "{\"plugins\":[{\"name\":\"book\",\"path\":\"$path\",\"version\":\"$v\",\"presentations\":$view}$more],\"refused\":$refused}"
               else echo '{"plugins":[],"refused":[]}'; fi ;;
esac
'''
BOOK_TMPL = r'''
[ ! -f "$STUB/refuse-book" ] || touch "$STUB/book-ran"
echo "capsulectl-book @V@ (commit @C@)"
'''


@unittest.skipUnless(BASH and JQ, "needs bash and jq")
class InstallSkip(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.stub = pathlib.Path(tmp.name)
        self.home = self.stub / "home"
        self.home.mkdir()
        (self.stub / "tags").mkdir()
        (self.stub / "published").write_text("")
        bindir = self.stub / "bin"
        for name, body in (("git", STUB_GIT), ("curl", STUB_CURL), ("gh", STUB_GH)):
            write_exe(bindir / name, body)
        write_exe(bindir / "shasum", 'cat >/dev/null\n')  # every checksum passes: the checks themselves are not under test here
        write_exe(bindir / "tar", 'while [ $# -gt 0 ]; do [ "$1" != -C ] || mkdir -p "$2/standard-history-module"; shift; done\n')
        write_exe(self.stub / "capsulectl.tmpl", CAPSULECTL_TMPL)
        write_exe(self.stub / "book.tmpl", BOOK_TMPL)

    def release(self, v, cli, eb):
        for repo, tag, commit in (("capsule-cli", v, cli), ("evidencebook", f"capsulectl/{v}", eb)):
            with (self.stub / "tags" / repo).open("a") as f:
                f.write(f"{commit} refs/tags/{tag}\n")
            with (self.stub / "published").open("a") as f:
                f.write(f"{repo}/{tag}\n")
            (self.stub / f"commit-{repo}-{v}").write_text(commit)

    def install(self):
        (self.stub / "log").write_text("")
        env = {"PATH": f"{self.stub / 'bin'}:/usr/bin:/bin:{pathlib.Path(JQ).parent}", "STUB": str(self.stub),
               "HOME": str(self.home)}
        run = subprocess.run([BASH, str(INSTALL)], env=env, capture_output=True, text=True, stdin=subprocess.DEVNULL,
                             timeout=60)
        downloads = [l for l in (self.stub / "log").read_text().splitlines() if l.startswith("gh release download")]
        return run, downloads

    def version(self):
        return subprocess.run([str(self.home / ".local/bin/capsulectl"), "--version"], capture_output=True,
                              text=True, env={"HOME": str(self.home)}).stdout.strip()

    def assert_only_the_list_was_read(self, downloads):
        """A run that finds the release installed reads evidencebook's SHA256SUMS, which names the core, and nothing else."""
        self.assertEqual(len(downloads), 1, downloads)
        self.assertIn("-R action-state-group/evidencebook", downloads[0])
        self.assertTrue(downloads[0].endswith("-p SHA256SUMS"), downloads)

    def test_a_second_run_downloads_nothing_and_a_newer_release_is_installed(self):
        self.release("v0.1.4", "a" * 40, "b" * 40)
        run, downloads = self.install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(len(downloads), 5, downloads)
        self.assertEqual(self.version(), f"capsulectl v0.1.4 (commit {'a' * 40})")

        run, downloads = self.install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assert_only_the_list_was_read(downloads)
        self.assertIn("capsulectl v0.1.4, the capsulectl-book plugin v0.1.4 and capsule-cli's plugins (v0.1.4): already installed", run.stdout)

        self.release("v0.1.5", "c" * 40, "d" * 40)
        run, downloads = self.install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(len(downloads), 5, downloads)
        self.assertTrue(all(" v0.1.5 " in d or " capsulectl/v0.1.5 " in d for d in downloads), downloads)
        self.assertEqual(self.version(), f"capsulectl v0.1.5 (commit {'c' * 40})")

    def test_a_development_build_line_is_printed_once_with_what_was_not_checked(self):
        # through the script's own entry, not the helper alone (#1220)
        self.release("v0.1.4", "a" * 40, "b" * 40)
        (self.stub / "version-check").write_text("not checked: this capsulectl is a development build (main-abc1234)")
        run, _ = self.install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        want = ("not checked: this capsulectl is a development build (main-abc1234); "
                "the capsulectl version this plugin was built for was not compared with this capsulectl's")
        self.assertEqual(run.stdout.count(want), 1, run.stdout)

    def test_a_missing_view_or_plugin_or_another_build_is_installed_again(self):
        self.release("v0.1.4", "a" * 40, "b" * 40)
        self.assertEqual(self.install()[0].returncode, 0)
        plugins = self.home / ".local/lib/capsulectl/plugins"
        for name, breakit in (
                ("the view", lambda: shutil.rmtree(plugins / "standard-history-module")),
                ("the plugin", lambda: (plugins / "capsulectl-book").unlink()),
                ("a capsulectl of another version", lambda: (self.home / ".local/bin/capsulectl").write_text(
                    "#!/bin/bash\necho 'capsulectl v0.1.3 (commit " + "e" * 40 + ")'\n"))):
            with self.subTest(broken=name):
                breakit()
                run, downloads = self.install()
                self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
                self.assertEqual(len(downloads), 5, downloads)
                run, downloads = self.install()
                self.assert_only_the_list_was_read(downloads)

    def test_a_book_launcher_on_another_root_is_not_taken_for_this_one(self):
        """capsulectl finds a book plugin elsewhere first: the install runs, and its check then stops, naming it."""
        self.release("v0.1.4", "a" * 40, "b" * 40)
        self.assertEqual(self.install()[0].returncode, 0)
        write_exe(self.stub / "shadow", "echo shadow\n")
        run, downloads = self.install()
        self.assertEqual(len(downloads), 5, downloads)
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("does not load the book plugin just installed", run.stderr)

    def test_a_launcher_capsulectl_refuses_is_never_run(self):
        self.release("v0.1.4", "a" * 40, "b" * 40)
        self.assertEqual(self.install()[0].returncode, 0)
        (self.stub / "refuse-book").write_text("")
        run, downloads = self.install()
        self.assertNotEqual(run.returncode, 0)
        self.assertEqual(len(downloads), 5, downloads)
        self.assertFalse((self.stub / "book-ran").exists(), "the refused launcher was run")

    def test_another_refused_plugin_is_named_and_does_not_stop_the_install(self):
        self.release("v0.1.4", "a" * 40, "b" * 40)
        (self.stub / "refused").write_text('[{"path": "/x/capsulectl-other", "reason": "handshake failed"}]')
        run, downloads = self.install()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("capsulectl refuses another plugin", run.stderr)
        run, downloads = self.install()
        self.assert_only_the_list_was_read(downloads)

    def test_a_failed_release_lookup_downloads_and_changes_nothing(self):
        self.release("v0.1.4", "a" * 40, "b" * 40)
        self.assertEqual(self.install()[0].returncode, 0)
        before = (self.home / ".local/bin/capsulectl").read_text()
        (self.stub / "published").write_text("")  # GitHub answers no release both repositories published
        run, downloads = self.install()
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("no published capsulectl release was found", run.stderr)
        self.assertEqual(downloads, [])
        self.assertEqual((self.home / ".local/bin/capsulectl").read_text(), before)


# What a fake `go` answers to the commands that resolve capsule-evidence's capsulectl module at main (evidencebook#2002).
RESOLVE_ANSWERS = ('case "$1" in get) exit 0;; list) echo v0.1.18-0.20261216130224-7ccc962fbc76; exit 0;; '
                   'mod) echo \'{"Origin":{"Hash":"7ccc962fbc768f4e1cd48b1038f36f9979743834"}}\'; exit 0;; esac; ')


@unittest.skipUnless(BASH and GIT and JQ, "needs bash, git and jq")
class InstallFromMain(unittest.TestCase):
    """install_capsulectl.sh --main, where a build fails: the installed capsulectl stays, and nothing is downloaded.
    The build that succeeds is judge/tests/quickstart_guide.sh --main's, on the real repositories."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.t = pathlib.Path(tmp.name)
        self.dir = self.t / "checkouts"
        for name in ("evidencebook",):  # the viewer is its report/viewer folder (evidencebook#1629)
            repo = self.dir / name
            (repo / "report" / "go").mkdir(parents=True)  # evidencebook#1293: the book plugin is built from report/go, its own module
            (repo / "report" / "go" / "go.mod").write_text("module x\n")
            (repo / "report" / "go" / "go.sum").write_text("")
            (repo / "capsulectl").mkdir()  # evidencebook's capsulectl module, whose files the main resolution copies
            (repo / "capsulectl" / "go.mod").write_text("module y\n")
            (repo / "capsulectl" / "go.sum").write_text("")
            write_exe(repo / "report" / "viewer" / "scripts" / "pageruntime.sh", f'echo "pageruntime $* in $(basename "$(git rev-parse --show-toplevel)")" >>"{self.t}/log"; [ ! -f "{self.t}/stage-fails" ]\n')
            git("init", "-q", "-b", "main", cwd=repo)
            git("add", ".", cwd=repo)
            git("commit", "-q", "-m", "one", cwd=repo)
        self.tmp = self.t / "tmp"
        self.tmp.mkdir()
        self.home = self.t / "home"
        self.installed = self.home / ".local/bin/capsulectl"
        self.installed.parent.mkdir(parents=True)
        self.installed.write_text("the one before\n")
        write_exe(self.t / "bin" / "go", f'echo "go $* token=${{GH_TOKEN:-none}}" >>"{self.t}/log"; {RESOLVE_ANSWERS}exit 1\n')
        write_exe(self.t / "bin" / "gh", f'echo "gh $*" >>"{self.t}/log"; exit 1\n')
        (self.t / "log").write_text("")

    def install(self, **extra):
        env = {"PATH": f"{self.t / 'bin'}:{pathlib.Path(GIT).parent}:{pathlib.Path(JQ).parent}:/usr/bin:/bin",
               "HOME": str(self.home), "GH_TOKEN": "not-for-a-build", "TMPDIR": str(self.tmp), **extra}
        return subprocess.run([BASH, str(INSTALL), "--main", str(self.dir)], env=env, capture_output=True, text=True,
                              stdin=subprocess.DEVNULL, timeout=60)

    def assert_failed(self, run, words):
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn(words, run.stderr)
        self.assertEqual(self.installed.read_text(), "the one before\n")
        log = (self.t / "log").read_text()
        self.assertNotIn("gh ", log)
        self.assertNotIn("not-for-a-build", log)
        self.assertEqual(list(self.dir.glob(".viewer-build*")), [])
        # the work tree is removed from the checkout's registration too, not only the folder
        self.assertEqual(len(git("worktree", "list", cwd=self.dir / "evidencebook").splitlines()), 1)

    def main_module(self, info, module):
        """install_capsulectl.sh's main_module on a `go version -m` output (fields tab-separated, each line led by a tab)."""
        body = re.search(r"(?ms)^main_module\(\) \{.*?^\}\n", INSTALL.read_text()).group(0)
        return subprocess.run([BASH, "-c", body + 'main_module "$1" "$2"', "_", info, module], capture_output=True, text=True).returncode

    def test_the_book_plugin_is_checked_to_be_built_from_report_go_itself(self):
        """The binary's main module is report/go, which evidencebook#1293 made the book plugin's own module (it was a replaced dependency)."""
        org = "github.com/action-state-group/evidencebook"
        info = (f"x/capsulectl-book: go1.27\n\tpath\t{org}/report/go/cmd/capsulectl-book\n\tmod\t{org}/report/go\t(devel)\t\n"
                f"\tdep\t{org}/internal/plugin\tv0.0.0\t\n\t=>\t/checkouts/evidencebook/internal/plugin\n")
        self.assertEqual(self.main_module(info, f"{org}/report/go"), 0)
        # a build in another module of the same repository, or of the old report module, names a launcher and carries other code
        for other in (f"{org}/capsulectl", f"{org}/deal/go", f"{org}/report"):
            self.assertNotEqual(self.main_module(info.replace(f"{org}/report/go\t(devel)", f"{other}\t(devel)"), f"{org}/report/go"), 0, other)
        # a replaced dependency of that name is not the main module
        self.assertNotEqual(self.main_module(f"\tmod\t{org}/capsulectl\t(devel)\t\n\tdep\t{org}/report/go\tv0.1.0\t\n", f"{org}/report/go"), 0)

    def test_a_viewer_whose_page_runtime_does_not_build_is_named(self):
        (self.t / "stage-fails").write_text("")
        self.assert_failed(self.install(), "the viewer in evidencebook main (")

    def test_the_page_runtime_is_staged_in_a_work_tree_of_the_evidencebook_checkout(self):
        self.install()
        log = (self.t / "log").read_text()
        self.assertRegex(log, r"pageruntime --stage in \.viewer-build\.")  # run from report/viewer of the work tree, not the checkout
        self.assertEqual(git("status", "--porcelain", cwd=self.dir / "evidencebook"), "")

    def test_capsule_evidence_main_is_resolved_first_and_its_commit_printed(self):
        run = self.install()
        self.assertIn("capsule-evidence main at 7ccc962fbc768f4e1cd48b1038f36f9979743834", run.stdout)
        lines = (self.t / "log").read_text().splitlines()
        get = next(i for i, l in enumerate(lines) if l.startswith("go get ") and "capsule-evidence/capsulectl/cmd/capsulectl@main" in l)
        build = next(i for i, l in enumerate(lines) if l.startswith("go build"))
        self.assertLess(get, build)
        # the change is made in a copy of the module files: the checkout setup.sh requires clean stays clean, and the
        # dispatcher is the build that reads the copy
        self.assertIn("-modfile=", lines[get])
        self.assertIn("-modfile=", lines[build])
        download = next(l for l in lines if l.startswith("go mod download"))
        self.assertIn("-modfile=", download)
        self.assertEqual(git("status", "--porcelain", cwd=self.dir / "evidencebook"), "")

    def test_resolution_comes_before_the_page_runtime_build(self):
        write_exe(self.dir / "evidencebook" / "report" / "viewer" / "scripts" / "pageruntime.sh", f'echo runtime >>"{self.t}/log"\n')
        git("add", ".", cwd=self.dir / "evidencebook")
        git("commit", "-q", "-m", "two", cwd=self.dir / "evidencebook")
        self.install()
        log = (self.t / "log").read_text()
        self.assertLess(log.index("go get "), log.index("runtime"))

    def test_a_capsule_evidence_main_that_does_not_resolve_stops_the_install_before_any_build(self):
        write_exe(self.t / "bin" / "go", f'echo "go $*" >>"{self.t}/log"; [ "$1" = get ] && exit 1; exit 0\n')
        self.assert_failed(self.install(), "could not resolve capsule-evidence's capsulectl module at main")
        self.assertNotIn("go build", (self.t / "log").read_text())

    def test_a_download_that_names_no_commit_stops_the_install(self):
        write_exe(self.t / "bin" / "go", RESOLVE_ANSWERS.replace('{"Origin":{"Hash":"7ccc962fbc768f4e1cd48b1038f36f9979743834"}}', '{"Origin":{}}') + 'exit 1\n')
        self.assert_failed(self.install(), "names no commit")

    def test_a_capsulectl_that_does_not_build_is_named(self):
        self.assert_failed(self.install(), "capsule-evidence main (")

    def test_download_and_npm_noise_goes_to_the_log_the_set_up_names(self):
        # the page runtime's npm notice and go's download lines are not among the set-up's own lines (#1220)
        write_exe(self.dir / "evidencebook" / "report" / "viewer" / "scripts" / "pageruntime.sh", 'printf "npm notice no newline"\n')
        git("add", ".", cwd=self.dir / "evidencebook")
        git("commit", "-q", "-m", "two", cwd=self.dir / "evidencebook")
        write_exe(self.t / "bin" / "go", RESOLVE_ANSWERS + 'echo "go: downloading example.com/m v1.0.0"; for i in 1 2 3; do echo "go: boom" >&2; done; exit 1\n')

        run = self.install()
        logs = list(self.tmp.glob("evidencebook-setup.*/build.log"))
        self.assertEqual(len(logs), 1, logs)
        log = logs[0]
        self.assertEqual(list(self.dir.glob("build*")), [])  # nothing is written into the user's folder
        self.assert_failed(run, "capsule-evidence main (")
        self.assertIn(f"goes to {log}", run.stdout)
        self.assertNotIn("npm notice", run.stdout + run.stderr)
        self.assertIn("npm notice no newline", log.read_text())
        self.assertIn("go: downloading example.com/m v1.0.0", log.read_text())
        # a failed step still shows its own diagnostic, and where the rest is
        self.assertIn("go: boom", run.stderr)
        self.assertEqual(run.stderr.count("go: boom"), 1, run.stderr)  # a repeated line is shown once
        self.assertNotIn("go: downloading", run.stderr)
        self.assertNotIn("npm notice", run.stderr)  # the earlier step's unterminated last line is not joined to this step's
        self.assertIn(str(log), run.stderr)

    def test_a_repeated_diagnostic_stays_visible_at_the_end_of_the_summary(self):
        write_exe(self.t / "bin" / "go", RESOLVE_ANSWERS + 'echo "go: boom" >&2; for i in $(seq 1 41); do echo "line $i" >&2; done; echo "go: boom" >&2; exit 1\n')
        run = self.install()
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        shown = run.stderr.splitlines()
        self.assertEqual(shown.count("go: boom"), 1, run.stderr)
        self.assertGreater(shown.index("go: boom"), shown.index("line 41"))  # the last occurrence is the one kept

    def test_a_log_that_cannot_be_written_stops_with_that_cause(self):
        run = self.install(TMPDIR=str(self.t / "missing"))
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn("could not make a folder for the build log", run.stderr)
        self.assertEqual(self.installed.read_text(), "the one before\n")

    def test_each_run_has_its_own_private_log_and_the_users_files_are_not_touched(self):
        mine = self.dir / "build.log.backup"
        mine.write_text("mine\n")
        link = self.dir / "build.log"
        target = self.t / "precious"
        target.write_text("keep me\n")
        link.symlink_to(target)
        self.install()
        self.install()
        self.assertEqual(mine.read_text(), "mine\n")
        self.assertEqual(target.read_text(), "keep me\n")
        logs = list(self.tmp.glob("evidencebook-setup.*/build.log"))
        self.assertEqual(len(logs), 2, logs)  # one folder per run
        for log in logs:
            self.assertEqual(log.parent.stat().st_mode & 0o777, 0o700)


@unittest.skipUnless(BASH and JQ, "needs bash and jq")
class VersionCheckLine(unittest.TestCase):
    """The line install_capsulectl.sh prints from `capsulectl plugin install`'s version_check field (#1220)."""

    def line(self, field):
        text = INSTALL.read_text()
        start = text.index("version_check_line() {")
        fn = text[start:text.index("\n}\n", start) + 3]
        run = subprocess.run([BASH, "-c", fn + "\nversion_check_line"], input=json.dumps({"version_check": field}),
                             env={"PATH": f"{pathlib.Path(JQ).parent}:/usr/bin:/bin"}, capture_output=True, text=True, timeout=30)
        self.assertEqual(run.returncode, 0, run.stderr)
        return run.stdout.strip()

    def test_a_development_build_names_what_was_not_checked(self):
        got = self.line("not checked: this capsulectl is a development build (main-abc1234)")
        self.assertEqual(got, "not checked: this capsulectl is a development build (main-abc1234); "
                              "the capsulectl version this plugin was built for was not compared with this capsulectl's")

    def test_any_other_value_is_printed_as_it_is(self):
        self.assertEqual(self.line("ok: core_version 1.2.3 matches"), "ok: core_version 1.2.3 matches")


if __name__ == "__main__":
    unittest.main()
