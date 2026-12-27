# SPDX-License-Identifier: Apache-2.0
import atexit
import os
import pwd
import shlex
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

import pytest

HERE = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(HERE))
import _paths  # noqa: E402

_paths.setup()

# The tests never use the person's own demo folders (evidencebook-skills#357, #324): a laptop holds a seeded demo home
# that CI's clean runner lacks, so a test that read it passed locally and failed on main (#353). Each folder below is
# taken from its variable when that is set (scripts/skills-check.sh gives every job fresh, empty ones) and is otherwise a fresh,
# empty one of this test process's own, so a laptop and CI test the same thing. The real folders are those of the user
# this process runs as, from the password database: a test that changes $HOME (test_reset.py's ``mac``) never moves them.
# The viewer's words command (capsule-viewer#845) is a node program, the real one, never a copy of its words: this
# checkout's report/viewer as built by `npm ci && npm run build` in report/viewer/ts (skills.yml's ard-demo job does
# that before the tests), or the build ARD_TEST_VIEWER_WORDS names (scripts/skills-check.sh). Without a build, a test that
# prints its words sees the command's failure line.
_WORDS = Path(tempfile.mkdtemp(prefix="ard-words-")) / "capsule-viewer-words"
_WORDS_JS = os.environ.get("ARD_TEST_VIEWER_WORDS") or str(Path(__file__).resolve().parents[3] / "report/viewer/ts/dist/words-cli.js")
_WORDS.write_text(f"#!/bin/sh\nexec node {shlex.quote(_WORDS_JS)} \"$@\"\n")
_WORDS.chmod(0o755)
os.environ["ARD_VIEWER_WORDS"] = str(_WORDS)
# only the process that made the folder removes it: a test's forked child runs the exit hooks it inherited (#3222)
atexit.register(lambda owner=os.getpid(): os.getpid() == owner and shutil.rmtree(_WORDS.parent, True))

DEMO_HOMES = ("ARD_HOME", "ARD_GOOSE_ROOT", "ARD_TESTBED", "ARD_ACP_PREFIX", "ARD_CAPSULE_ANCHOR", "ARD_DEMO_DIR",
              "ARD_GOOSE_USERDATA")
_USER = Path(pwd.getpwuid(os.getuid()).pw_dir)
#: The person's own folders the demo's code reaches by default: the demo home (demo.DEFAULT_HOME), its Goose root
#: (reset.GOOSE_ROOT_DEFAULT), the testbed, its capsule-anchor checkout, the ACP prefix and the main-mode record and History script under ~/ard-demo (not
#: ~/ard-demo itself, which the RUNBOOK's checkouts of this repository and evidencebook live in), and the person's own
#: Goose settings and recipe trust, which reset.clear_recipe_trust edits.
REAL_FOLDERS = [_USER / ".config" / "ard-commerce-demo", _USER / ".config" / "ard-commerce-goose",
                _USER / "ard-demo" / "testbed", _USER / "ard-demo" / "acp", _USER / "ard-demo" / "capsule-anchor",
                _USER / "ard-demo" / "viewer-main", _USER / "ard-demo" / "viewer-set", _USER / "ard-demo" / "resolved.txt",
                _USER / ".config" / "goose", _USER / "Library" / "Application Support" / "Goose"]
#: Folders guarded as themselves only, never what is inside them: ~/ard-demo is opened, listed, removed or renamed by no
#: test, while the checkouts inside it stay open (the tests run from them).
REAL_FOLDERS_EXACT = [_USER / "ard-demo"]


def _inside(path: str, roots) -> bool:
    return any(path == str(r) or path.startswith(str(r) + os.sep) for r in roots)


def demo_homes(env, make=lambda var: tempfile.mkdtemp(prefix=f"{var.lower()}-")) -> dict[str, str]:
    """The folder each of :data:`DEMO_HOMES` takes: ``env``'s value, else ``make(var)``. A value inside one of
    :data:`REAL_FOLDERS` is refused, before any folder is made."""
    real = [os.path.realpath(r) for r in REAL_FOLDERS]
    for var in DEMO_HOMES:
        value = env.get(var)
        if value and _inside(os.path.realpath(os.path.expanduser(value)), real):
            raise pytest.UsageError(f"{var}={value} is the person's own demo folder; the tests use a fresh one "
                                    f"(unset {var}, or point it at an empty folder)")
    return {var: env.get(var) or make(var) for var in DEMO_HOMES}


# No test opens a page in the host's browser, whatever the shell exported: pages.open_page opens only on
# ARD_OPEN_PAGES=1, which only a person's Goose Desktop windows carry (#465).
os.environ.pop("ARD_OPEN_PAGES", None)
# The tests hand files by the shared folder unless one exercises the MCP endpoints (those set ARD_TRANSPORT themselves), and
# none looks DNS records up: no test depends on the network or on records on a domain somebody else runs.
os.environ["ARD_TRANSPORT"] = "wire"
os.environ["ARD_DNSAID"] = "off"

_made = [v for v in DEMO_HOMES if not os.environ.get(v)]
os.environ.update(demo_homes(os.environ))
for _var in _made:
    atexit.register(shutil.rmtree, os.environ[_var], True)


class RealFolderTouched(RuntimeError):
    """A test reached one of :data:`REAL_FOLDERS`."""


class _Guard:
    """An audit hook that refuses any file operation under :data:`REAL_FOLDERS` (``os.stat`` raises no audit event, so
    a bare existence check passes). The refusal is raised where the operation is, and also noted, because code that
    catches the error (``except Exception``, say) would hide it: the test that made it fails afterwards all the same."""

    #: The events whose first one or two arguments are paths.
    EVENTS = {"open": 1, "os.listdir": 1, "os.scandir": 1, "os.mkdir": 1, "os.remove": 1, "os.rmdir": 1, "os.chmod": 1,
              "os.truncate": 1, "os.utime": 1, "shutil.rmtree": 1, "os.rename": 2, "os.replace": 2, "os.link": 2,
              "os.symlink": 2, "shutil.copytree": 2, "shutil.copyfile": 2, "shutil.move": 2}

    #: The events refused on an exact folder (:data:`REAL_FOLDERS_EXACT`): its own listing, removal or renaming.
    EXACT_EVENTS = {"open": 1, "os.listdir": 1, "os.scandir": 1, "os.rmdir": 1, "os.remove": 1, "shutil.rmtree": 1,
                    "os.rename": 2, "os.replace": 2, "shutil.move": 2}

    def __init__(self, roots, exact=()):
        # A root that is a symbolic link is guarded under both names.
        self.roots = sorted({f(r) for r in roots for f in (os.path.abspath, os.path.realpath)})
        self.exact = {f(r) for r in exact for f in (os.path.abspath, os.path.realpath)}
        self.touched: list[str] = []

    def __call__(self, event, args):
        n = max(self.EVENTS.get(event, 0), self.EXACT_EVENTS.get(event, 0) if self.exact else 0)
        if not n:
            return
        for arg in args[:n]:
            if isinstance(arg, (str, bytes, os.PathLike)):
                p = os.fsdecode(os.fspath(arg))
                if not os.path.isabs(p):
                    try:
                        p = os.path.join(os.getcwd(), p)
                    except OSError:  # the working folder is gone: a relative path then names nothing of the person's
                        continue
                p = os.path.normpath(p)
                if (event in self.EVENTS and _inside(p, self.roots)) or (event in self.EXACT_EVENTS and p in self.exact):
                    self.touched.append(f"{event} {p}")
                    raise RealFolderTouched(f"{event} {p}: the tests never use the person's own demo folders "
                                            "(conftest.REAL_FOLDERS); use the fresh one in the folder's variable")

    def take(self) -> list[str]:
        out, self.touched = self.touched, []
        return out


GUARD = _Guard(REAL_FOLDERS, REAL_FOLDERS_EXACT)
sys.addaudithook(GUARD)


def _fail_if_touched(when: str) -> None:
    touched = GUARD.take()
    if touched:
        pytest.fail(f"touched the person's own demo folders ({when}): " + "; ".join(touched), pytrace=False)


@pytest.fixture(autouse=True)
def _no_real_folder():
    _fail_if_touched("in a fixture set up for this test")  # a module or session fixture may have
    yield
    _fail_if_touched("in this test")


@pytest.fixture(autouse=True)
def _no_real_folder_lookup(monkeypatch):
    """countersigner.orphans() looks at every process on the machine and, for one that is a demo countersigner, reads the
    ``state.json`` of the folder it works in: a person's running demo would make a reset test read their own demo folder
    (#654). A working folder inside :data:`REAL_FOLDERS` is reported as none, so such a process is not looked into; the scan
    is otherwise the real one."""
    import countersigner

    real = countersigner._cwd
    roots = [os.path.realpath(r) for r in REAL_FOLDERS]

    def cwd(pid):
        found = real(pid)
        return None if found and _inside(os.path.realpath(found), roots) else found

    monkeypatch.setattr(countersigner, "_cwd", cwd)


@pytest.fixture(autouse=True)
def _the_runs_rail_and_sellers_are_restored():
    """``open-windows.py main()`` sets ``ARD_RAIL`` and ``ARD_SELLERS`` from its flags, as the run's own choice, and with ``ucp`` the
    default a test that calls it with no ``--rail`` would leave the dollar run's ``ARD_RAIL=ucp`` in the worker's environment: the
    limits of a later test's stand-in party (msat records) are then not read (limits.sealed reads only its own run's), and the
    payment path fails (the CI run of #2134). Each test starts with the environment it found and leaves it so."""
    before = {var: os.environ.get(var) for var in ("ARD_RAIL", "ARD_SELLERS")}
    yield
    for var, value in before.items():
        if value is None:
            os.environ.pop(var, None)
        else:
            os.environ[var] = value


@pytest.fixture(autouse=True)
def _no_figures_met(monkeypatch):
    """The unit of one test's figures (feeds.count_in) is not the next test's."""
    import feeds

    monkeypatch.setattr(feeds, "_PURCHASE", ())


@pytest.fixture(autouse=True)
def _login_home_is_home(monkeypatch):
    """reset finds Goose's own files under the login user's home from the password database (#1126), which a test's ``HOME``
    does not move: here it follows ``HOME``, so a test that moves ``HOME`` keeps reset out of the person's own Goose."""
    import reset

    monkeypatch.setattr(reset, "_login_home", lambda: Path.home())


def pytest_sessionfinish(session):
    # What a fixture's teardown touched after the last test.
    touched = GUARD.take()
    if touched:
        print("\ntouched the person's own demo folders: " + "; ".join(touched), file=sys.stderr)
        session.exitstatus = pytest.ExitCode.TESTS_FAILED


os.environ.setdefault("CAPSULE_WITNESS", "off")
# Every agreement names Action State's hosted witness by default (party.WITNESS_URL); the unit tests never reach it, and
# only tests/test_e2e.py and test_e2e_b.py turn it back on.
os.environ.setdefault("ARD_WITNESS", "off")
# pytest-xdist workers compile the pack at the same time: each compiles into a folder of its own (pack.compile_source),
# and the servers a test starts inherit it.
if os.environ.get("PYTEST_XDIST_WORKER"):
    os.environ["ARD_PACK_WORK"] = os.environ["PYTEST_XDIST_WORKER"]


def needs_engine() -> bool:
    return bool(os.environ.get("CAPSULE_ENGINE"))


engine_only = pytest.mark.skipif(not needs_engine(), reason="CAPSULE_ENGINE names the evaluator")

_SEEDED: dict[str, Path] = {}


@pytest.fixture(scope="session")
def seeded_home(tmp_path_factory):
    """``seeded_home(dest, kestrel_card)`` fills ``dest`` with a copy of a seeded demo home. Seeding the sample
    history takes about 35 s on CI, so each test process seeds once per ``kestrel_card`` mode and every module gets
    its own copy (nodes open their books by paths under the home, so a copy is a home of its own)."""
    import fcntl
    import shutil

    # Under pytest-xdist the workers share the parent of their base temp, so they seed each mode once between them.
    root = tmp_path_factory.getbasetemp()
    if os.environ.get("PYTEST_XDIST_WORKER"):
        root = root.parent

    def make(dest: Path, kestrel_card: str = "sentinel") -> Path:
        if kestrel_card not in _SEEDED:
            home, done = root / f"seeded-{kestrel_card}", root / f"seeded-{kestrel_card}.done"
            with open(root / f"seeded-{kestrel_card}.lock", "w") as lock:
                fcntl.flock(lock, fcntl.LOCK_EX)  # one process seeds; the others wait, then copy
                if not done.exists():
                    import seed
                    from world import World

                    shutil.rmtree(home, ignore_errors=True)  # a seed cut off part way is not reused
                    with World(home) as world:
                        seed.seed(world, say=lambda *_: None, kestrel_card=kestrel_card)
                    done.touch()
            _SEEDED[kestrel_card] = home
        shutil.copytree(_SEEDED[kestrel_card], dest, dirs_exist_ok=True)
        return dest

    return make


@pytest.fixture(autouse=True)
def _no_links_between_tests(request):
    """A buyer's MCP link (link.links) lives in the process: one test's must not carry a later test's files. The
    end-to-end module's own fixture (``world``) makes its buyers' links once for all its tests, so it keeps them."""
    import link
    if "world" in request.fixturenames:
        yield
        return
    link.links.clear()
    yield
    link.links.clear()


@pytest.fixture(scope="session", autouse=True)
def release_set_viewer(tmp_path_factory):
    """The History script of the pinned release set, fetched once per test process into ARD_VIEWER_SET, unless a run
    already names one. A main run (ARD_VIEWER_MAIN) fetches it too: the tests that unset that variable draw with it."""
    if os.environ.get("ARD_VIEWER_SET"):
        yield
        return
    folder = tmp_path_factory.mktemp("viewer-set")
    rs = HERE / "release_set.sh"
    try:
        got = subprocess.run(["bash", str(rs), "pinned", str(folder / "release-set.json")], timeout=90).returncode == 0 \
            and subprocess.run(["bash", str(rs), "viewer", str(folder / "release-set.json"), str(folder)], timeout=90).returncode == 0
    except subprocess.TimeoutExpired:
        got = False
    if not got:  # only the tests that draw a page need it, and they fail saying the script is not there
        yield
        return
    os.environ["ARD_VIEWER_SET"] = str(folder)
    yield
    del os.environ["ARD_VIEWER_SET"]


@pytest.fixture(autouse=True)
def _no_cached_viewer_words(monkeypatch):
    """screens caches the words command's answers per process (#1783): each test asks its own command."""
    import feeds
    monkeypatch.setattr(feeds, "_VIEWER_SAID", {})


@pytest.fixture
def schedule_due(monkeypatch):
    """Every scheduled poll is due at once, for a test that runs a whole flow on real books: a step waits for the
    cadence's next checkpoint (evidencebook#2033), up to a minute each. The wait itself is test_stamp_wait.py's."""
    import time

    import party as pt

    def tick(self, deadline=None):
        began = time.monotonic()
        args = ("tick", "--now")
        return self._fed(self.run(*args) if deadline is None else self.run_by(deadline, *args), "routine", began)
    monkeypatch.setattr(pt.Party, "tick", tick)
