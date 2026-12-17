"""The rule for the latest capsulectl release (evidencebook-skills#513, #515): the newest vX.Y.Z that BOTH capsule-cli and
evidencebook have published, no pre-release, a lookup that fails for any reason but a 404 stops the run, nothing falls back
to an older release. examples/latest_release.sh holds it once; the docs' copy-pasteable blocks carry it inline, and each
block is run here against the same stand-in GitHub as the helper, so a block that drifts from the rule fails.

    python3 -m unittest tests.test_latest_release
"""
import pathlib
import re
import shutil
import stat
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
HELPER = ROOT / "examples" / "latest_release.sh"
# Every doc a person outside Action State follows to install capsulectl.
DOCS = [ROOT / "examples" / "terms-pack-report" / "README.md"]
# Every script that installs a released capsulectl.
SCRIPTS = [ROOT / "examples" / "quickstart" / "install_capsulectl.sh"]
BASH = shutil.which("bash")

# The stand-in git serves $STUB/tags/<repository> (lines "<commit> <ref>"); the stand-in curl answers a SHA256SUMS probe
# with 200 for each "<repository>/<tag>" line of $STUB/published and 404 otherwise, and cannot reach a URL holding the text
# in $STUB/curl-fail (no network).
GIT = r'''#!/bin/bash
[ "$1" = ls-remote ] || exit 2
shift; [ "$1" != --tags ] || shift
repo=${1##*/}; shift
[ -f "$STUB/tags/$repo" ] || exit 0
while read -r commit ref; do
  for pat in "$@"; do case $ref in $pat) printf '%s\t%s\n' "$commit" "$ref" ;; esac; done
done <"$STUB/tags/$repo"
# $STUB/git-fail: the listing was cut off after what it printed (git exits 128)
[ ! -f "$STUB/git-fail" ] || exit 128
'''
CURL = r'''#!/bin/bash
url=${!#}
[ ! -s "$STUB/curl-fail" ] || case "$url" in *"$(cat "$STUB/curl-fail")"*) echo "curl: (6) Could not resolve host" >&2; exit 6 ;; esac
rel=${url#https://github.com/action-state-group/}; rel=${rel%/SHA256SUMS}; rel=${rel/\/releases\/download\//\/}
if grep -qxF "$rel" "$STUB/published"; then printf 200; else printf 404; fi
'''


# The commands a doc block runs once it has the version: each only logs, so a test sees whether the block went on.
LOGGED = r'''#!/bin/bash
echo "$(basename "$0") $*" >>"$STUB/side-effects"
'''


def c(n):
    return str(n) * 40


class Stub:
    def __init__(self, tmp):
        self.dir = pathlib.Path(tmp)
        (self.dir / "tags").mkdir()
        (self.dir / "bin").mkdir()
        (self.dir / "published").write_text("")
        for name, body in (("git", GIT), ("curl", CURL), ("gh", LOGGED), ("shasum", LOGGED), ("install", LOGGED),
                           ("capsulectl", LOGGED)):
            f = self.dir / "bin" / name
            f.write_text(body)
            f.chmod(f.stat().st_mode | stat.S_IEXEC)

    def tag(self, repo, name, commit, published=True):
        with (self.dir / "tags" / repo).open("a") as f:
            f.write(f"{commit} refs/tags/{name}\n")
        if published:
            with (self.dir / "published").open("a") as f:
                f.write(f"{repo}/{name}\n")

    def release(self, v, cli=None, eb=None):
        self.tag("capsule-cli", v, cli or c(1))
        self.tag("evidencebook", f"capsulectl/{v}", eb or c(2))

    def env(self):
        return {"PATH": f"{self.dir / 'bin'}:/usr/bin:/bin", "STUB": str(self.dir), "HOME": str(self.dir)}


def run_bash(stub, code):
    return subprocess.run([BASH, "-c", code], env=stub.env(), capture_output=True, text=True, stdin=subprocess.DEVNULL,
                          timeout=60)


def doc_block(path):
    """The copy-pasteable install block of a doc: its first fenced block that holds `V=$(`, whole, as a person pastes it
    (resolution, the stop message, then the downloads and the install)."""
    text = path.read_text()
    for fence in re.findall(r"```sh\n(.*?)```", text, re.S):
        if "V=$(" in fence:
            return fence
    raise AssertionError(f"{path} has no block that resolves V")


def helper_answer(stub):
    run = run_bash(stub, f'. "{HELPER}"; resolve_latest_capsulectl && echo "$CAPSULECTL_VERSION $CAPSULE_CLI_COMMIT $EVIDENCEBOOK_COMMIT"')
    return run


SHELLS = [sh for sh in (shutil.which("bash"), shutil.which("zsh")) if sh]


def block_answer(stub, path, shell=BASH):
    """The block typed into an interactive shell (a person's paste: every line runs, whatever the one before it did),
    in a scratch directory, then the version it left. Returns the run and the commands it went on to run."""
    work = stub.dir / "work"
    work.mkdir(exist_ok=True)
    (stub.dir / "side-effects").write_text("")
    script = f'cd "{work}"\n{doc_block(path)}\necho "V=$V"\n'
    run = subprocess.run([shell, "-i"], input=script, env=stub.env(), capture_output=True, text=True, timeout=60)
    return run, (stub.dir / "side-effects").read_text().splitlines()


class Resolution(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.stub = Stub(self.tmp.name)

    def both(self):
        """The helper's and every doc block's answer (in each interactive shell) to the world as it stands: the version,
        or None when they stop."""
        h = helper_answer(self.stub)
        answers = {"helper": h.stdout.split()[0] if h.returncode == 0 and h.stdout.strip() else None}
        self.went_on = {}
        for d in DOCS:
            for sh in SHELLS:
                b, side = block_answer(self.stub, d, sh)
                m = re.search(r"^V=(\S*)$", b.stdout, re.M)
                key = f"{d.name} in {pathlib.Path(sh).name}"
                answers[key] = (m.group(1) or None) if m else None
                self.went_on[key] = side
        return answers, h

    def assert_nothing_went_on(self):
        self.assertEqual({k: v for k, v in self.went_on.items() if v}, {}, "a block went on after it had no version")

    def test_newest_version_both_have_published(self):
        s = self.stub
        s.release("v0.1.2", c(3), c(4))
        s.release("v0.1.3", c(5), c(6))
        s.release("v0.1.10", c(7), c(8))  # a version sorts as a version, not as text
        s.tag("evidencebook", "capsulectl/v0.1.11", c(9), published=False)  # tagged by one repository, not released
        answers, h = self.both()
        self.assertEqual(set(answers.values()), {"v0.1.10"}, answers)
        self.assertEqual(h.stdout.split(), ["v0.1.10", c(7), c(8)])

    def test_a_release_only_one_repository_published_is_skipped(self):
        s = self.stub
        s.release("v0.1.3")
        s.tag("evidencebook", "capsulectl/v0.1.4", c(4))  # capsule-cli has not published v0.1.4
        answers, _ = self.both()
        self.assertEqual(set(answers.values()), {"v0.1.3"}, answers)

    def test_pre_releases_and_other_tags_are_ignored(self):
        s = self.stub
        s.release("v0.1.3")
        s.release("v0.1.4-rc1")
        s.tag("evidencebook", "v9.9.9", c(9))  # not a capsulectl tag
        s.release("v0.1.0-rc54")
        answers, _ = self.both()
        self.assertEqual(set(answers.values()), {"v0.1.3"}, answers)

    def test_a_failed_lookup_stops_and_never_picks_an_older_release(self):
        s = self.stub
        s.release("v0.1.3")
        s.release("v0.1.4")
        (s.dir / "curl-fail").write_text("capsule-cli/releases/download/v0.1.4/")  # no network for the newest one
        answers, h = self.both()
        self.assertEqual(set(answers.values()), {None}, answers)
        self.assertIn("could not ask GitHub whether capsule-cli v0.1.4 is published", h.stderr)
        self.assert_nothing_went_on()

    def test_a_listing_cut_off_part_way_is_not_the_whole_list(self):
        s = self.stub
        s.release("v0.1.3")
        s.release("v0.1.4")  # the listing dies after printing what it had: a shorter list must never be taken as the whole
        (s.dir / "git-fail").write_text("")
        answers, h = self.both()
        self.assertEqual(set(answers.values()), {None}, answers)
        self.assertNotEqual(h.returncode, 0)
        self.assert_nothing_went_on()

    def test_a_block_that_has_a_version_goes_on_to_fetch_it(self):
        self.stub.release("v0.1.3")
        self.both()
        for key, side in self.went_on.items():
            self.assertTrue(any(line.startswith("gh release download v0.1.3 ") for line in side), (key, side))

    def test_nothing_published_stops(self):
        self.stub.tag("evidencebook", "capsulectl/v0.1.4", c(4), published=False)
        answers, h = self.both()
        self.assertEqual(set(answers.values()), {None}, answers)
        self.assertNotEqual(h.returncode, 0)
        self.assertIn("found no capsulectl release that both", h.stderr)
        self.assert_nothing_went_on()

    def test_a_caller_can_own_the_failure(self):
        """examples/ard/setup.sh defines latest_fail first, so its own stop wording applies."""
        run = run_bash(self.stub, f'latest_fail() {{ echo "CALLER: $*"; exit 7; }}; . "{HELPER}"; resolve_latest_capsulectl')
        self.assertEqual(run.returncode, 7)
        self.assertIn("CALLER: found no capsulectl release", run.stdout)


class PerComponent(unittest.TestCase):
    """What the quickstart installer asks of each repository on its own (evidencebook#2048): evidencebook's latest capsulectl
    release, whatever number capsule-cli is at, and capsule-cli's latest published releases, newest first."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.stub = Stub(self.tmp.name)

    def test_the_evidencebook_release_is_taken_whatever_capsule_cli_has_published(self):
        s = self.stub
        s.release("v0.1.3", c(3), c(4))
        s.tag("evidencebook", "capsulectl/v0.1.5", c(5))      # capsule-cli has no v0.1.5, and has a newer v0.1.7 of its own
        s.tag("capsule-cli", "v0.1.7", c(7))
        s.tag("evidencebook", "capsulectl/v0.1.6", c(6), published=False)  # tagged, not released
        run = run_bash(s, f'. "{HELPER}"; resolve_latest_capsulectl_release && echo "$CAPSULECTL_VERSION $EVIDENCEBOOK_COMMIT"')
        self.assertEqual(run.returncode, 0, run.stderr)
        self.assertEqual(run.stdout.split(), ["v0.1.5", c(5)])

    def test_no_evidencebook_release_stops(self):
        self.stub.tag("evidencebook", "capsulectl/v0.1.4", c(4), published=False)
        run = run_bash(self.stub, f'. "{HELPER}"; resolve_latest_capsulectl_release')
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("found no capsulectl release that evidencebook has published", run.stderr)

    def test_capsule_cli_releases_come_newest_first_published_only_and_no_more_than_asked(self):
        s = self.stub
        for v in ("v0.1.2", "v0.1.9", "v0.1.10", "v0.1.11"):
            s.tag("capsule-cli", v, c(1))
        s.tag("capsule-cli", "v0.1.12", c(1), published=False)
        s.tag("capsule-cli", "v0.1.13-rc1", c(1))
        run = run_bash(s, f'. "{HELPER}"; published_capsule_cli_releases 3')
        self.assertEqual(run.returncode, 0, run.stderr)
        self.assertEqual(run.stdout.split(), ["v0.1.11", "v0.1.10", "v0.1.9"])

    def test_a_failed_capsule_cli_lookup_stops_and_never_skips_to_an_older_release(self):
        s = self.stub
        s.tag("capsule-cli", "v0.1.2", c(1))
        s.tag("capsule-cli", "v0.1.3", c(1))
        (s.dir / "curl-fail").write_text("capsule-cli/releases/download/v0.1.3/")
        run = run_bash(s, f'. "{HELPER}"; published_capsule_cli_releases')
        self.assertNotEqual(run.returncode, 0)
        self.assertEqual(run.stdout, "")
        self.assertIn("could not ask GitHub whether capsule-cli v0.1.3 is published", run.stderr)


class NothingIsPinned(unittest.TestCase):
    def test_no_release_candidate_is_named_in_the_install_paths(self):
        for path in DOCS + SCRIPTS:
            # a "Status" line records what a hand run used; it is not a pin
            text = "\n".join(l for l in path.read_text().splitlines() if not l.startswith("Status"))
            self.assertNotRegex(text, r"v0\.1\.\d+(-rc\d+)?\b(?!\))", f"{path.name} names a capsulectl version")
            self.assertNotRegex(text, r"\brc\d\d\b", f"{path.name} names a release candidate")

    def test_the_install_scripts_resolve_through_the_helper(self):
        for path in SCRIPTS:
            text = path.read_text()
            self.assertIn("examples/latest_release.sh", text)
            self.assertIn("resolve_latest_capsulectl", text)

    def test_the_ard_set_up_takes_a_release_set_and_holds_no_copy_of_the_rule(self):
        # evidencebook-skills#1150: the ARD demo installs one release set, not the newest release per component
        text = (ROOT / "examples" / "ard" / "setup.sh").read_text()
        self.assertIn("examples/ard/release_set.sh", text)
        self.assertNotIn("latest_release.sh", text)
        for name in ("release_status()", "semver_tags()", "tag_commit()"):
            self.assertNotIn(name, text)


if __name__ == "__main__":
    unittest.main()
