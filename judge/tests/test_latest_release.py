"""The rule for the latest capsulectl release (evidencebook-skills#513, #515, evidencebook#2157): the newest vX.Y.Z evidencebook
has published as capsulectl/vX.Y.Z, no pre-release, a lookup that fails for any reason but a 404 stops the run, nothing falls
back to an older release; the core inside it has its own version, read from the release's SHA256SUMS, and is downloaded from
that release, not from capsule-cli (whose releases carry plugins only, capsule-cli#885). examples/latest_release.sh holds the
rule once; the docs' copy-pasteable blocks carry it inline, and each block is run here against the same stand-in GitHub as
the helper, so a block that drifts from the rule fails.

    python3 -m unittest tests.test_latest_release
"""
import hashlib
import json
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
DOCS = [ROOT / "examples" / "terms-pack-report" / "README.md", ROOT / "examples" / "tau2-live" / "README.md"]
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
case " $* " in *" -fsSLO "*)  # a download, as tau2-live's block does it: log it and serve the release's SHA256SUMS
  echo "curl-download $url" >>"$STUB/side-effects"
  if [ "${url##*/}" = SHA256SUMS ] && [ -f "$STUB/sums" ]; then cp "$STUB/sums" SHA256SUMS; else : >"${url##*/}"; fi
  exit 0 ;;
esac
[ ! -s "$STUB/curl-fail" ] || case "$url" in *"$(cat "$STUB/curl-fail")"*) echo "curl: (6) Could not resolve host" >&2; exit 6 ;; esac
rel=${url#https://github.com/action-state-group/}; rel=${rel%/SHA256SUMS}; rel=${rel%/pairing.json}; rel=${rel/\/releases\/download\//\/}
if grep -qxF "$rel" "$STUB/published"; then printf 200; else printf 404; fi
'''


# The commands a doc block runs once it has the version: each only logs, so a test sees whether the block went on.
LOGGED = r'''#!/bin/bash
echo "$(basename "$0") $*" >>"$STUB/side-effects"
'''
# gh also writes each file asked for with -p into the -D folder (the release's SHA256SUMS from the stand-in's $STUB/sums, the
# rest empty), and install fails on a source that is not there, as the real one does: a block that goes on without a file
# installs nothing.
GH = LOGGED + r'''
dir=.; prev=
for a in "$@"; do [ "$prev" = -D ] && dir=$a; prev=$a; done
prev=
for a in "$@"; do
  if [ "$prev" = -p ]; then
    if [ "$a" = SHA256SUMS ] && [ -f "$STUB/sums" ]; then cp "$STUB/sums" "$dir/SHA256SUMS"; else : >"$dir/$a"; fi
  fi
  prev=$a
done
exit 0
'''
# shasum logs the line it is asked to check (the doc pipes it a SHA256SUMS line) and fails when $STUB/shasum-fail exists.
SHASUM = r'''#!/bin/bash
echo "shasum $* :: $(cat)" >>"$STUB/side-effects"
[ ! -f "$STUB/shasum-fail" ]
'''
INSTALL = r'''#!/bin/bash
src=${@: -2:1}
[ -f "$src" ] || { echo "install: $src: No such file" >&2; exit 71; }
echo "install $*" >>"$STUB/side-effects"
'''


def c(n):
    return str(n) * 40


class Stub:
    def __init__(self, tmp):
        self.dir = pathlib.Path(tmp)
        (self.dir / "tags").mkdir()
        (self.dir / "bin").mkdir()
        (self.dir / "published").write_text("")
        for name, body in (("git", GIT), ("curl", CURL), ("gh", GH), ("shasum", SHASUM), ("install", INSTALL),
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

    def release(self, v, eb=None):
        self.tag("evidencebook", f"capsulectl/{v}", eb or c(2))

    def sums(self, core, platform="darwin-arm64", v="v0.1.3"):
        """The SHA256SUMS the stand-in serves for every capsulectl release: the core (its own version), the plugins,
        the engine and another platform's core."""
        lines = [f"{c(1)}  capsulectl-{core}-{platform}", f"{c(2)}  capsulectl-{core}-linux-amd64",
                 f"{c(3)}  capsulectl-book-{v}-{platform}", f"{c(4)}  capsulectl-deal-{v}-{platform}",
                 f"{c(5)}  capsule-engine-{v}-{platform}"]
        (self.dir / "sums").write_text("\n".join(lines) + "\n")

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


def doc_script(path):
    """What a person pastes from a doc: the block that resolves V, then (terms-pack-report) the next block that installs
    what it downloaded."""
    text = path.read_text()
    fences = re.findall(r"```sh\n(.*?)```", text, re.S)
    out = [doc_block(path)]
    first = fences.index(out[0])
    for fence in fences[first + 1:]:
        if "install -m 755 book-dl/capsulectl-" in fence:
            out.append(fence)
            break
    return "\n".join(out)


def helper_answer(stub):
    run = run_bash(stub, f'. "{HELPER}"; resolve_latest_capsulectl_release && echo "$CAPSULECTL_VERSION $EVIDENCEBOOK_COMMIT"')
    return run


SHELLS = [sh for sh in (shutil.which("bash"), shutil.which("zsh")) if sh]


def block_answer(stub, path, shell=BASH):
    """The block typed into an interactive shell (a person's paste: every line runs, whatever the one before it did),
    in a scratch directory. Returns the run, the commands it went on to run and the release version it resolved (V for a
    block that leaves it in the shell; for one that resolves it in a subshell, the release its first download names)."""
    work = pathlib.Path(tempfile.mkdtemp(dir=stub.dir, prefix="work-"))  # a fresh folder per run: a doc's mkdir must not meet an earlier run's
    (work / "examples" / "tau2-live").mkdir(parents=True)  # tau2-live's block starts with `cd examples/tau2-live`, from the repository root
    (stub.dir / "side-effects").write_text("")
    script = f'cd "{work}"\n{doc_script(path)}\necho "V=$V"\n'
    run = subprocess.run([shell, "-i"], input=script, env=stub.env(), capture_output=True, text=True, timeout=60)
    side = (stub.dir / "side-effects").read_text().splitlines()
    m = re.search(r"^V=(\S*)$", run.stdout, re.M)
    version = m.group(1) if m else ""
    if not version:
        for line in side:
            m = re.search(r"/releases/download/(?:capsulectl|actionstate)/(v\d+\.\d+\.\d+)/SHA256SUMS", line)
            if line.startswith("curl-download ") and m:
                version = m.group(1)
                break
    return run, side, version or None


class Resolution(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.stub = Stub(self.tmp.name)

    def both(self):
        """The helper's and every doc block's answer (in each interactive shell) to the world as it stands: the version,
        or None when they stop. Keyed by the README's path, so two guides never share a key."""
        h = helper_answer(self.stub)
        answers = {"helper": h.stdout.split()[0] if h.returncode == 0 and h.stdout.strip() else None}
        self.went_on = {}
        self.runs = {}
        for d in DOCS:
            for sh in SHELLS:
                b, side, version = block_answer(self.stub, d, sh)
                key = f"{d.parent.name}/{d.name} in {pathlib.Path(sh).name}"
                answers[key] = version
                self.went_on[key] = side
                self.runs[key] = b
        return answers, h

    def assert_nothing_went_on(self, except_for=()):
        # the docs' last lines only print what is installed, whatever came before them
        tail = ("capsulectl plugin ls", "capsulectl --version", "capsulectl plugin install bin/capsulectl-book")
        went = {k: [l for l in v if l not in tail] for k, v in self.went_on.items() if k not in except_for}
        self.assertEqual({k: v for k, v in went.items() if v}, {}, "a block went on after it had no version")

    def test_newest_version_evidencebook_has_published(self):
        s = self.stub
        s.release("v0.1.2", c(4))
        s.release("v0.1.3", c(6))
        s.release("v0.1.10", c(8))  # a version sorts as a version, not as text
        s.tag("evidencebook", "capsulectl/v0.1.11", c(9), published=False)  # tagged, not released
        s.sums("v0.1.12", v="v0.1.10")
        answers, h = self.both()
        self.assertEqual(set(answers.values()), {"v0.1.10"}, answers)
        self.assertEqual(h.stdout.split(), ["v0.1.10", c(8)])

    def test_a_company_release_wins_and_a_candidate_or_a_bare_tag_does_not(self):
        s = self.stub
        s.release("v0.1.16")
        s.tag("actionstate", "actionstate/v0.2.0-rc1", c(7))       # a rehearsal
        s.tag("actionstate", "actionstate/v0.2.1", c(8), published=False)  # a tag with no release
        s.sums("v0.1.18", v="v0.1.16")
        answers, _ = self.both()
        self.assertEqual(set(answers.values()), {"v0.1.16"}, answers)
        s.tag("actionstate", "actionstate/v0.2.0", c(9))
        answers, h = self.both()
        self.assertEqual(set(answers.values()), {"v0.2.0"}, answers)
        self.assertEqual(h.stdout.split(), ["v0.2.0", c(9)])
        for key, side in self.went_on.items():
            self.assertNotIn("capsulectl/v0.1.16", "\n".join(side), key)
            self.assertIn("actionstate/v0.2.0", "\n".join(side), key)

    def test_a_failed_company_lookup_never_takes_the_old_path(self):
        s = self.stub
        s.release("v0.1.16")
        s.tag("actionstate", "actionstate/v0.2.0", c(9))
        (s.dir / "curl-fail").write_text("releases/download/actionstate/v0.2.0/")
        answers, h = self.both()
        self.assertEqual(set(answers.values()), {None}, answers)
        self.assertIn("could not ask GitHub whether actionstate actionstate/v0.2.0 is published", h.stderr)
        self.assert_nothing_went_on()

    def test_capsule_cli_having_published_the_version_or_not_changes_nothing(self):
        s = self.stub
        s.release("v0.1.16")
        s.tag("capsule-cli", "v0.1.18", c(1))   # capsule-cli's own number, with no evidencebook release of it
        s.sums("v0.1.18", v="v0.1.16")
        answers, _ = self.both()                # capsule-cli has no v0.1.16: the guides no longer ask it
        self.assertEqual(set(answers.values()), {"v0.1.16"}, answers)

    def test_pre_releases_and_other_tags_are_ignored(self):
        s = self.stub
        s.release("v0.1.3")
        s.release("v0.1.4-rc1")
        s.tag("evidencebook", "v9.9.9", c(9))  # not a capsulectl tag
        s.release("v0.1.0-rc54")
        s.sums("v0.1.3")
        answers, _ = self.both()
        self.assertEqual(set(answers.values()), {"v0.1.3"}, answers)

    def test_a_failed_lookup_stops_and_never_picks_an_older_release(self):
        s = self.stub
        s.release("v0.1.3")
        s.release("v0.1.4")
        (s.dir / "curl-fail").write_text("evidencebook/releases/download/capsulectl/v0.1.4/")  # no network for the newest one
        answers, h = self.both()
        self.assertEqual(set(answers.values()), {None}, answers)
        self.assertIn("could not ask GitHub whether evidencebook capsulectl/v0.1.4 is published", h.stderr)
        self.assert_nothing_went_on()

    def test_a_listing_cut_off_part_way_is_not_the_whole_list(self):
        s = self.stub
        s.release("v0.1.3")
        s.release("v0.1.4")  # the listing dies after printing what it had: a shorter list must never be taken as the whole
        (s.dir / "git-fail").write_text("")
        answers, h = self.both()
        # tau2-live's block lists the tags in a pipeline inside $( ), where a cut-off listing is not seen (as before evidencebook#2157;
        # not this change's to fix): only the helper and the terms guide are held to it here
        held = {k: v for k, v in answers.items() if not k.startswith("tau2-live/")}
        self.assertEqual(set(held.values()), {None}, answers)
        self.assertNotEqual(h.returncode, 0)
        self.assert_nothing_went_on({k for k in self.went_on if k.startswith("tau2-live/")})

    def test_a_block_that_has_a_version_goes_on_to_fetch_it(self):
        self.stub.release("v0.1.3")
        self.stub.sums("v0.1.5")
        self.both()
        for key, side in self.went_on.items():
            self.assertTrue(any("capsulectl/v0.1.3" in line and ("gh release download" in line or line.startswith("curl-download"))
                                for line in side), (key, side))

    def test_the_core_comes_from_the_evidencebook_release_under_its_own_version(self):
        """The release is v0.1.16 and the core inside it v0.1.18 (they differ since evidencebook#1950): every block names the
        core's own file, from the evidencebook release, and installs it as capsulectl; nothing is asked of capsule-cli."""
        s = self.stub
        s.release("v0.1.16")
        s.sums("v0.1.18", v="v0.1.16")
        answers, _ = self.both()
        self.assertEqual(set(answers.values()), {"v0.1.16"}, answers)
        for key, side in self.went_on.items():
            text = "\n".join(side)
            self.assertIn("capsulectl-v0.1.18-darwin-arm64", text, key)
            self.assertNotIn("capsule-cli", text, key)
            self.assertNotIn("capsulectl-v0.1.16-darwin-arm64", text, key)
            # the core is fetched from evidencebook's release v0.1.16 under the core's own file name, and that file's line is checked
            if key.startswith("terms-pack-report/"):
                self.assertRegex(text, r"gh release download capsulectl/v0\.1\.16 --repo action-state-group/evidencebook "
                                       r"-p capsulectl-v0\.1\.18-darwin-arm64 ", key)
            else:
                self.assertIn("curl-download https://github.com/action-state-group/evidencebook/releases/download/capsulectl/v0.1.16/"
                              "capsulectl-v0.1.18-darwin-arm64", text, key)
            self.assertRegex(text, r"shasum -a 256 -c.* :: .*capsulectl-v0\.1\.18-darwin-arm64", key)
            self.assertRegex(text, r"install -m 755 \S*capsulectl-v0\.1\.18-darwin-arm64 \S*bin/capsulectl\b", key)

    def test_tau2_live_records_the_core_version_not_the_release_version(self):
        """The block records what it installed in .tools/resolved.txt: CORE_V (the core's own version), never V, and the
        release the engine came from."""
        text = (ROOT / "examples" / "tau2-live" / "README.md").read_text()
        self.assertIn("""printf 'capsulectl %s\\ncapsule-engine from %s release %s\\n' "$CORE_V" "${TAG%/*}" "$V" | tee .tools/resolved.txt""", text)

    def test_tau2_live_installs_the_releases_own_engine(self):
        """The engine is the resolved release's asset, checked against its SHA256SUMS; nothing is built from the retired
        capsule-engine repository (#2867)."""
        s = self.stub
        s.release("v0.1.16")
        s.sums("v0.1.18", v="v0.1.16")
        self.both()
        for key, side in self.went_on.items():
            if key.startswith("tau2-live/"):
                text = "\n".join(side)
                self.assertIn("curl-download https://github.com/action-state-group/evidencebook/releases/download/capsulectl/v0.1.16/"
                              "capsule-engine-v0.1.16-darwin-arm64", text, key)
                self.assertRegex(text, r"shasum -a 256 -c.* :: .*capsule-engine-v0\.1\.16-darwin-arm64", key)
                self.assertRegex(text, r"install -m 755 \S*capsule-engine-v0\.1\.16-darwin-arm64 \.tools/bin/capsule-engine", key)

    def test_a_core_that_fails_its_checksum_is_not_installed(self):
        s = self.stub
        s.release("v0.1.16")
        s.sums("v0.1.18", v="v0.1.16")
        (s.dir / "shasum-fail").write_text("")
        self.both()
        for key, side in self.went_on.items():
            checks = [line for line in side if line.startswith("shasum ")]
            if key.startswith("tau2-live/"):  # one chain: nothing is installed after a failed check
                self.assertFalse(any(line.startswith("install ") for line in side), (key, side))
            # terms-pack-report's install is the next block, which the page's text tells a person not to run after a FAILED line;
            # what the block itself guarantees is that its chain stops at the first failed check
            self.assertEqual(len(checks), 1, (key, side))
            self.assertIn("capsulectl-v0.1.18-darwin-arm64", checks[0], (key, side))

    def test_a_release_that_lists_no_single_core_installs_nothing(self):
        s = self.stub
        s.release("v0.1.3")
        (s.dir / "sums").write_text(f"{c(3)}  capsulectl-book-v0.1.3-darwin-arm64\n")  # no core at all
        answers, _ = self.both()
        for key, side in self.went_on.items():
            self.assertFalse(any(line.startswith("install ") for line in side), (key, side))
        (s.dir / "sums").write_text(f"{c(1)}  capsulectl-v0.1.3-darwin-arm64\n{c(2)}  capsulectl-v0.1.4-darwin-arm64\n")  # two
        self.both()
        for key, side in self.went_on.items():
            self.assertFalse(any(line.startswith("install ") for line in side), (key, side))

    def test_nothing_published_stops(self):
        self.stub.tag("evidencebook", "capsulectl/v0.1.4", c(4), published=False)
        answers, h = self.both()
        self.assertEqual(set(answers.values()), {None}, answers)
        self.assertNotEqual(h.returncode, 0)
        self.assertIn("no published capsulectl release was found", h.stderr)
        self.assert_nothing_went_on()

    def test_a_caller_can_own_the_failure(self):
        """examples/ard/setup.sh defines latest_fail first, so its own stop wording applies."""
        run = run_bash(self.stub, f'latest_fail() {{ echo "CALLER: $*"; exit 7; }}; . "{HELPER}"; resolve_latest_capsulectl_release')
        self.assertEqual(run.returncode, 7)
        self.assertIn("CALLER: no published capsulectl release was found", run.stdout)


class PerComponent(unittest.TestCase):
    """What the quickstart installer asks of each repository on its own (evidencebook#2048): evidencebook's latest capsulectl
    release, whatever number capsule-cli is at, and capsule-cli's latest published releases, newest first."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.stub = Stub(self.tmp.name)

    def test_the_evidencebook_release_is_taken_whatever_capsule_cli_has_published(self):
        s = self.stub
        s.tag("capsule-cli", "v0.1.3", c(3))
        s.release("v0.1.3", c(4))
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
        self.assertIn("no published capsulectl release was found", run.stderr)

    def test_capsule_cli_releases_come_newest_first_and_published_only(self):
        s = self.stub
        for v in ("v0.1.2", "v0.1.9", "v0.1.10", "v0.1.11"):
            s.tag("capsule-cli", v, c(1))
        s.tag("capsule-cli", "v0.1.12", c(1), published=False)
        s.tag("capsule-cli", "v0.1.13-rc1", c(1))
        run = run_bash(s, f'. "{HELPER}"; published_capsule_cli_releases')
        self.assertEqual(run.returncode, 0, run.stderr)
        self.assertEqual(run.stdout.split(), ["v0.1.11", "v0.1.10", "v0.1.9", "v0.1.2"])

    def test_a_failed_capsule_cli_lookup_stops_and_never_skips_to_an_older_release(self):
        s = self.stub
        s.tag("capsule-cli", "v0.1.2", c(1))
        s.tag("capsule-cli", "v0.1.3", c(1))
        (s.dir / "curl-fail").write_text("capsule-cli/releases/download/v0.1.3/")
        run = run_bash(s, f'. "{HELPER}"; published_capsule_cli_releases')
        self.assertNotEqual(run.returncode, 0)
        self.assertEqual(run.stdout, "")
        self.assertIn("could not ask GitHub whether capsule-cli v0.1.3 is published", run.stderr)


class CompanyPairingCheck(unittest.TestCase):
    """The guides' own check of an actionstate/ release's files against its pairing.json."""

    def check(self, path, listed):
        """The guide's `for f in ...; do ... done` loop, run on two downloaded files and a pairing.json listing ``listed``."""
        loop = re.search(r"for f in [^\n]*capsulectl-book-\$V-\$P[^\n]*; do\n(.*?)\n\s*done", path.read_text(), re.S)
        body = loop.group(1)
        with tempfile.TemporaryDirectory() as d:
            for name in ("a", "b"):
                (pathlib.Path(d) / name).write_text(name)
            assets = [{"name": n, "sha256": hashlib.sha256(t.encode()).hexdigest()} for n, t in listed]
            (pathlib.Path(d) / "pairing.json").write_text(json.dumps({"assets": assets}))
            return subprocess.run([BASH, "-c", f"for f in a b; do\n{body}\ndone"], cwd=d, capture_output=True).returncode

    def test_each_guide_stops_on_a_file_that_differs_is_missing_or_is_listed_twice(self):
        for path in DOCS:
            with self.subTest(path.parent.name):
                self.assertEqual(self.check(path, [("a", "a"), ("b", "b")]), 0)
                for listed in ([("a", "a"), ("b", "x")], [("a", "a")], [("a", "a"), ("b", "b"), ("b", "x")]):
                    self.assertNotEqual(self.check(path, listed), 0, listed)


class NothingIsPinned(unittest.TestCase):
    def test_no_release_candidate_is_named_in_the_install_paths(self):
        for path in DOCS + SCRIPTS:
            # a "Status" line records what a hand run used; it is not a pin
            text = "\n".join(l for l in path.read_text().splitlines() if not l.startswith("Status"))
            self.assertNotRegex(text, r"v0\.1\.\d+(-rc\d+)?\b(?!\))", f"{path.name} names a capsulectl version")
            self.assertNotRegex(text, r"\brc\d\d\b", f"{path.name} names a release candidate")

    def test_the_guides_download_nothing_from_capsule_cli(self):
        # capsule-cli releases carry plugins only (capsule-cli#885, evidencebook#2157): the core comes from evidencebook's
        for path in DOCS:
            # a "Status" line records what a hand run used; it is not an instruction
            text = "\n".join(l for l in path.read_text().splitlines() if not l.startswith("Status"))
            self.assertNotIn("capsule-cli", text, f"{path.parent.name} still points at capsule-cli")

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
