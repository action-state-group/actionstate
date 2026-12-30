# SPDX-License-Identifier: Apache-2.0
"""``demo.py reset``: put this Mac back to before the demo ran.

In order, and changing nothing until every check passes: refuse a home that is ``/``, your user folder or a folder
above it, or a symlink; refuse while Goose Desktop runs (its windows hold servers on the home and would trust the
recipes again); find who holds files under the home or listens on the stage's ports (``lsof``; refuse if that cannot
be checked). The demo's own processes are Python running ``stage.py``, ``desktop_server.py`` or ``watch.py`` that
either hold one of the home's lock files (a ``desktop_server.py`` holds ``.desktop-<role>.lock``, a ``watch.py``
``.watch-<role>.lock``, a ``stage.py`` ``stage/.stage.lock``, :data:`stage.STAGE_LOCK`), or, like a stage started before stages held a lock, hold a file
under the home or listen on the stage's ports and either name this home in their arguments or run from this
checkout's ``examples/ard``, whatever commit started them. A countersigner whose home was renamed aside (the operator's way
round a held home) is found by process: the service's own command line, run in a folder whose ``state.json`` names its
pid, with a certificate that is no longer that folder's (:func:`countersigner.orphan_folder`), wherever it ran. Anything else holding the home or listening on those ports stops
the reset. Then stop ours (SIGTERM, then SIGKILL, each pid checked again just before each signal), check again, delete
the home, and clear Goose's trust in the recipes the demo's windows opened, so each window asks Trust and Execute
again.

Goose Desktop 1.59.2 keeps one file per trusted recipe, ``<userData>/recipe_hashes/<sha256>.hash`` (one folder for
every Goose on the Mac, the demo's included). :func:`trust_hash` computes that name the way Goose does, so
``open-windows.py`` notes the hash of each recipe it opens (:func:`note_trust`, in the demo's own Goose root, which
every home shares and reset keeps) and reset deletes exactly those files: never a recipe the person trusted, and never
by time. When no noted hash names a file (nothing trusted yet, or a Goose that names its files differently), it deletes
nothing and says so."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import pwd
import re
import shlex
import shutil
import signal
import subprocess
import sys
import time
from pathlib import Path

import countersigner
import folders

SAVED_RECIPE = "maya-buys-conference-badges.yaml"
DEFAULT_HOME = folders.HOME_DEFAULT
HERE = Path(__file__).resolve().parent  # this checkout's examples/ard: a stage or server run from here is ours
STAGE_LOCK = ".stage.lock"  # stage.STAGE_LOCK, kept here so reset needs none of the demo's heavier modules
#: The demo's own Goose root: Goose 1.59.2 keeps its config (provider, extensions), data and state under
#: ``GOOSE_PATH_ROOT`` when it is set (crates/goose/src/config/paths.rs), and Goose Desktop reads it from its own
#: environment at launch (ui/desktop/src/main.ts). So the demo starts Goose itself with this root and never writes the
#: user's own ~/.config/goose. It lives outside the demo home, so reset keeps it and the provider setup is done once.
GOOSE_ROOT_DEFAULT = folders.GOOSE_ROOT_DEFAULT


def goose_root() -> Path:
    return folders.goose_root()


class ResetRefused(SystemExit):
    """The reset changed nothing: the message says why and what to do."""


#: Goose Desktop's main binary, as the end of a process's executable path.
GOOSE_APP = "Goose.app/Contents/MacOS/Goose"


def goose_pids() -> list[int]:
    """The processes that are Goose Desktop (its main binary, not the ``goose`` CLI)."""
    run = subprocess.run(["pgrep", "-f", GOOSE_APP], capture_output=True, text=True, stdin=subprocess.DEVNULL)
    if run.returncode not in (0, 1):
        raise ResetRefused(f"could not check whether Goose runs (pgrep: {run.stderr.strip() or run.returncode}).")
    # pgrep -f also lists a process that only names that path in its arguments (a shell, a grep): each one's own
    # executable is what counts (#1014: "still running" with no Goose to quit)
    return [pid for pid in map(int, run.stdout.split()) if _executable(pid).endswith(GOOSE_APP)]


def _executable(pid: int) -> str:
    run = subprocess.run(["ps", "-ww", "-o", "comm=", "-p", str(pid)], capture_output=True, text=True, stdin=subprocess.DEVNULL)
    if not run.stdout.strip() and _alive(pid):  # it runs and cannot be named: never taken to be something else
        raise ResetRefused(f"could not check whether Goose runs (ps could not name pid {pid}: "
                           f"{run.stderr.strip() or run.returncode}).")
    return run.stdout.strip()


def goose_running() -> bool:
    """Whether Goose Desktop runs."""
    return bool(goose_pids())


#: How long reset waits for Goose to exit: `osascript -e 'quit app "Goose"'` returns before Goose has gone.
#: Goose with four windows needs longer than 15 s to quit (#1840).
GOOSE_WAIT_S = 60.0
#: How long reset waits for the Claude Code ACP adapters Goose started under the demo's folder to exit (#1775): they outlive the reset by
#: about 8 s, which the RUNBOOK's shut-down `ps` check then shows as leftovers.
ACP_WAIT_S = 30.0


def acp_prefix() -> Path:
    """:func:`folders.acp_prefix`, where goose/open-windows.py starts them."""
    return folders.acp_prefix()


def acp_pids(prefix: Path | None = None) -> list[int]:
    """The processes whose command line names ``<prefix>/`` (the adapters Goose started for the demo's windows); an error
    that stops the check is raised as :class:`OSError`, never taken to mean none run."""
    pattern = re.escape(f"{prefix or acp_prefix()}/")  # pgrep -f takes a pattern: a prefix with ( or . is matched as written
    run = subprocess.run(["pgrep", "-f", pattern], capture_output=True, text=True, stdin=subprocess.DEVNULL)
    if run.returncode not in (0, 1):
        raise OSError(f"pgrep: {run.stderr.strip() or run.returncode}")
    return [pid for pid in map(int, run.stdout.split()) if pid != os.getpid()]


def wait_acp_exit(wait_s: float | None = None) -> list[int]:
    """Wait up to ``wait_s`` for the adapters to exit; the pids still running after that (empty when all went)."""
    end = time.monotonic() + (ACP_WAIT_S if wait_s is None else wait_s)
    left = acp_pids()
    while left and time.monotonic() < end:
        time.sleep(0.5)
        left = acp_pids()
    return left


def goose_quitting(wait_s: float | None = None) -> bool:
    """Whether Goose Desktop still runs after waiting up to ``wait_s`` for a quit already asked for to finish."""
    end = time.monotonic() + (GOOSE_WAIT_S if wait_s is None else wait_s)
    while goose_running():
        if time.monotonic() >= end:
            return True
        time.sleep(0.5)
    return False


def _lsof(*args: str) -> list[tuple[int, str, str]]:
    """``(pid, fd, name)`` for each open file ``lsof`` reports; refuses if lsof is missing or fails."""
    if not shutil.which("lsof"):
        raise ResetRefused("lsof is needed to see what holds the home, and it is not on PATH.")
    run = subprocess.run(["lsof", "-F", "pfn", *args], capture_output=True, text=True, stdin=subprocess.DEVNULL)
    if run.returncode not in (0, 1) or run.stderr.strip():  # any complaint means the scan may be partial
        raise ResetRefused(f"lsof could not finish ({run.stderr.strip() or run.returncode}). Run reset again; if it keeps failing, "
                           "stop stage.py and desktop_server.py yourself.")
    out, pid, fd = [], None, ""
    for line in run.stdout.splitlines():
        tag, value = line[:1], line[1:]
        if tag == "p":
            pid = int(value)
        elif tag == "f":
            fd = value
        elif tag == "n" and pid is not None:
            out.append((pid, fd, value))
    return out


#: The demo's own scripts: a lock holder is ours only if it is Python running one of these.
SCRIPTS = ("stage.py", "desktop_server.py", "watch.py")


def _locks(home: Path) -> list[Path]:
    found = sorted([*home.glob(".desktop-*.lock"), *home.glob(".watch-*.lock")])
    if (home / "stage" / STAGE_LOCK).exists() or (home / "stage" / STAGE_LOCK).is_symlink():
        found.append(home / "stage" / STAGE_LOCK)
    for lock in found:
        if lock.is_symlink() or not lock.is_file():
            raise ResetRefused(f"{lock} is not a plain file, so who holds it says nothing about this home.")
    return found


def _argv(pid: int) -> list[str] | None:
    """The process's own argument list, word boundaries kept (``ps`` joins them with spaces, so a path with a space
    in it would split): ``/proc/<pid>/cmdline`` on Linux, ``KERN_PROCARGS2`` on macOS. None if it cannot be read."""
    proc = Path(f"/proc/{pid}/cmdline")
    if proc.exists():
        try:
            return [a.decode(errors="replace") for a in proc.read_bytes().split(b"\0") if a]
        except OSError:
            return None
    try:
        import ctypes
        import ctypes.util

        libc = ctypes.CDLL(ctypes.util.find_library("c"), use_errno=True)
        mib = (ctypes.c_int * 3)(1, 49, pid)  # CTL_KERN, KERN_PROCARGS2
        size = ctypes.c_size_t(0)
        if libc.sysctl(mib, 3, None, ctypes.byref(size), None, 0) != 0:
            return None
        buf = ctypes.create_string_buffer(size.value)
        if libc.sysctl(mib, 3, buf, ctypes.byref(size), None, 0) != 0:
            return None
        raw = buf.raw[: size.value]
        argc = int.from_bytes(raw[:4], "little")
        rest = raw[4:]
        rest = rest[rest.index(b"\0"):].lstrip(b"\0")  # skip the executable path and its padding
        return [a.decode(errors="replace") for a in rest.split(b"\0")[:argc]]
    except (OSError, ValueError, AttributeError):
        return None


#: Python's long options that take the next word as their value.
_VALUE_OPTIONS = {"--check-hash-based-pycs"}


def _script_at(argv: list[str] | None) -> int | None:
    """Where in ``argv`` Python's script is, when ``argv`` is Python running one of :data:`SCRIPTS` (not ``-c`` or
    ``-m``)."""
    if not argv or "python" not in Path(argv[0]).name.lower():
        return None
    i = 1
    while i < len(argv) and argv[i].startswith("-"):
        arg = argv[i]
        i += 1
        if arg == "--":
            break
        if arg == "-":  # the program comes from stdin
            return None
        if arg.startswith("--"):
            i += 1 if arg in _VALUE_OPTIONS else 0
            continue
        # Short options group (-Bu) and the last may take its value attached (-Wignore, -ccode) or as the next word.
        for k, flag in enumerate(arg[1:], start=1):
            if flag in "cm":  # -c, -m and their grouped or attached forms (-Ic, -c'…'): not a script
                return None
            if flag in "WX":
                i += 0 if arg[k + 1:] else 1
                break
    return i if i < len(argv) and Path(argv[i]).name in SCRIPTS else None


def _runs_our_script(pid: int) -> bool:
    """Whether ``pid`` is Python running one of :data:`SCRIPTS` as its script."""
    return _script_at(_argv(pid)) is not None


def _cwd(pid: int) -> Path | None:
    """The process's working directory, to read the relative paths in its arguments."""
    for _, fd, name in _lsof("-a", "-p", str(pid), "-d", "cwd"):
        if fd == "cwd":
            return Path(name)
    return None


def _started_for(pid: int, home: Path) -> bool:
    """Whether ``pid`` is our script for this home with no lock to show it (a stage started before stages held one):
    its arguments name this home, or its script is this checkout's own, whatever commit started it. A stage that names a
    home serves that one: another home's stage from this checkout is not ours."""
    argv = _argv(pid)
    i = _script_at(argv)
    if i is None:
        return False
    base = None

    def path(arg: str) -> Path | None:
        nonlocal base
        try:  # a stranger's argument (~nosuchuser, a symlink loop) is no match, never a traceback
            p = Path(arg).expanduser()
            if not p.is_absolute():
                base = base or _cwd(pid)
                if base is None:
                    return None
                p = base / p
            return p.resolve()
        except (RuntimeError, OSError):
            return None

    script, target = path(argv[i]), home.resolve()
    named = [a for a in argv[i + 1:] if not a.startswith("-")]
    if script is not None and script.parent == HERE and not (script.name == "stage.py" and named):
        return True
    return any(path(a) == target for a in named)


def _lock_holders(home: Path) -> set[int]:
    locks = _locks(home)
    return {pid for pid, _, _ in _lsof(*map(str, locks))} - {os.getpid()} if locks else set()


def _alive(pid: int) -> bool:
    """Whether ``pid`` still exists (a process we may not signal exists too)."""
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    return True


def _there(pid: int) -> bool:
    """Whether ``pid`` is a process that can still hold something: one that exited but is not yet reaped (state ``Z``)
    still takes a signal, and holds no file (#1014)."""
    if not _alive(pid):
        return False
    run = subprocess.run(["ps", "-o", "state=", "-p", str(pid)], capture_output=True, text=True, stdin=subprocess.DEVNULL)
    return not run.stdout.strip().startswith("Z") and (run.returncode == 0 or _alive(pid))


def _scan_failed(e: Exception) -> str:
    """A scan for the demo's countersigners failed, so none is known: say what to look for by hand
    rather than promise that a repeat works."""
    return (f"{e} Look in the output of `ps -axww | grep \"[{countersigner.APP[0]}]{countersigner.APP[1:]}\"` for processes "
            "running the demo's countersigner (whatever home they name), stop the ones you started by their pid, then reset again.")


def _ours(home: Path) -> set[int]:
    """The demo's own processes on this home (see the module's docstring)."""
    return holders(home)[0]


def holders(home: Path) -> tuple[set[int], dict[int, str], set[int]]:
    """``(ours, others, inside)`` for this home: the demo's own processes, any other process holding a file under it
    (pid: file), and processes whose working directory is in it (a shell, say). Listeners on the stage's ports that
    are ours count in ``ours``; :func:`_listeners` names the rest."""
    holding_locks = _lock_holders(home) if home.exists() else set()
    ours = {pid for pid in holding_locks if _runs_our_script(pid)}
    others, inside = {pid: "a lock file of this home" for pid in holding_locks - ours}, set()
    found = _lsof("+D", str(home)) if home.exists() else []
    near = {pid for pid, _, _ in found} | set(_listeners())
    ours |= {pid for pid in near - ours - holding_locks - {os.getpid()} if _started_for(pid, home)}
    # the demo's countersigner on this home (countersigner.py: capsule-anchor, its folder inside the home)
    ours |= {pid for pid in near - ours - {os.getpid()} if countersigner.is_ours(countersigner.default_dir(home), pid)}
    # a countersigner whose home was renamed aside: no home names it, so it is found by process (#644)
    try:
        ours |= countersigner.orphans() - {os.getpid()}
    except countersigner.CountersignerError as e:
        raise ResetRefused(_scan_failed(e)) from None
    for pid, fd, name in found:
        if pid == os.getpid() or pid in ours:
            continue
        if fd == "cwd":
            inside.add(pid)
        else:
            others.setdefault(pid, name)
    # A holder that exited after lsof listed it is neither ours nor in the way: _runs_our_script cannot read the argv of
    # a pid that is gone, so it would otherwise count as a foreign holder and refuse with nothing to close (#544).
    others = {pid: name for pid, name in others.items() if _there(pid)}
    return ours, others, {pid for pid in inside if _there(pid)}


def _command(pid: int) -> str:
    run = subprocess.run(["ps", "-ww", "-o", "command=", "-p", str(pid)], capture_output=True, text=True, stdin=subprocess.DEVNULL)
    return run.stdout.strip()


def _signal_ours(home: Path, pids: set[int], sig: int) -> set[int]:
    """Send ``sig`` to each pid that is still ours right now (a pid that let go may have been reused); return the
    ones signalled."""
    still = _ours(home) & pids
    for pid in still:
        try:
            os.kill(pid, sig)
        except ProcessLookupError:
            pass
    return still


def _stop(home: Path, pids: set[int], wait_s: float = 5.0) -> None:
    left = _signal_ours(home, pids, signal.SIGTERM)
    deadline = time.monotonic() + wait_s
    while left and time.monotonic() < deadline:
        _reap(left)
        left = _ours(home) & left
        time.sleep(0.1)
    if left:
        _signal_ours(home, left, signal.SIGKILL)
        end = time.monotonic() + wait_s
        while _ours(home) & left and time.monotonic() < end:
            _reap(left)
            time.sleep(0.1)


def _reap(pids: set[int]) -> None:
    """Collect children of this process that exited (tests start their stand-ins as children)."""
    for pid in pids:
        try:
            os.waitpid(pid, os.WNOHANG)
        except ChildProcessError:
            pass


def _check_target(home: Path) -> None:
    if home.is_symlink():
        raise ResetRefused(f"{home} is a symbolic link: reset deletes only a real folder.")
    target, user = home.resolve(), Path.home().resolve()
    if target == Path(target.anchor) or target == user or target in user.parents:
        raise ResetRefused(f"refusing to reset {home}: it is / or your user folder or above it.")


#: In the demo's Goose root: the trust hashes of the recipes open-windows.py opened, for reset to delete.
DEMO_TRUST = "ard-recipe-trust.json"

#: The keys Goose Desktop 1.59.2 hashes, in its order (see :func:`trust_hash`): ``zRecipeDto`` and the stdio member of
#: ``zRecipeExtensionDto`` in ui/goose-acp-client/src/generated/zod.gen.ts at the v1.59.2 tag (9da692f).
_RECIPE_KEYS = ("version", "title", "description", "instructions", "prompt", "extensions", "settings", "activities",
                "author", "parameters", "response", "sub_recipes", "retry")
_STDIO_KEYS = ("name", "description", "cmd", "args", "envs", "env_keys", "timeout", "cwd", "bundled", "available_tools",
               "type")


def _login_home() -> Path:
    """The login user's home folder from the password database, not ``$HOME``: Goose.app, opened by the person's login,
    writes its trust files there whatever ``$HOME`` this command has (evidencebook-skills#1126)."""
    return Path(pwd.getpwuid(os.getuid()).pw_dir)


def _hashes(user: Path | None = None) -> Path:
    return (user or _login_home()) / "Library" / "Application Support" / "Goose" / "recipe_hashes"


def trust_hash(recipe: dict) -> str:
    """The name Goose Desktop 1.59.2 gives the trust file of ``recipe`` (without ``.hash``).

    At the v1.59.2 tag (9da692f), ui/desktop/src/utils/recipeHash.ts hashes ``JSON.stringify(recipe)`` with sha256, and
    the recipe it gets (ui/desktop/src/sessions.ts ``ensureRecipeConsent``) is the server's decode of the link
    (``_goose/unstable/recipes/decode``) parsed by the client's zod schema: keys in the schema's order, absent ones left
    out, ``version`` defaulting to "1.0.0". The decode returns a recipe like the demo's as it came, but normalizes
    some others (an extension without a description gets "", empty ``args``, ``envs`` or ``env_keys`` are dropped,
    disallowed ``envs`` too), so any recipe outside the demo's shape is refused rather than guessed: only stdio
    extensions with a description, non-empty ``args`` and no ``envs`` or ``env_keys``. Checked against real files: it
    gave the names of the three trust files Goose Desktop 1.59.2 made when the demo's windows were trusted in a
    by-hand run at evidencebook-skills a4e554d (2026-11-25 02:03 CST; Aldermoss 0d856bd5…, Kestrelwick 0c0d25da…, Maya
    673ea9e2…), and the fixture test checks one more."""
    r = {"version": "1.0.0", **recipe}
    out = {k: r[k] for k in _RECIPE_KEYS if k in r}
    if out.get("extensions"):
        if any(e.get("type") != "stdio" or not e.get("description") or not e.get("args") or "envs" in e
               or "env_keys" in e for e in out["extensions"]):
            raise ValueError("trust_hash covers the demo's recipe shape only: stdio extensions with a description, "
                             "non-empty args and no envs or env_keys")
        out["extensions"] = [{k: e[k] for k in _STDIO_KEYS if k in e} for e in out["extensions"]]
    return hashlib.sha256(json.dumps(out, separators=(",", ":"), ensure_ascii=False).encode()).hexdigest()


def _noted(root: Path) -> set[str]:
    try:
        names = json.loads((root / DEMO_TRUST).read_text())
    except (OSError, ValueError):
        return set()
    hexdigest = set("0123456789abcdef")
    return ({n for n in names if isinstance(n, str) and len(n) == 64 and set(n) <= hexdigest}
            if isinstance(names, list) else set())


def note_trust(recipes: list[dict], root: Path) -> None:
    """Add the trust hashes of the recipes about to open to the note in the demo's Goose root."""
    root.mkdir(parents=True, exist_ok=True)
    (root / DEMO_TRUST).write_text(json.dumps(sorted(_noted(root) | {trust_hash(r) for r in recipes})))


def _saved_recipe(user: Path | None = None) -> Path:
    return (user or Path.home()) / ".config" / "goose" / "recipes" / SAVED_RECIPE


def clear_recipe_trust(root: Path, user: Path | None = None) -> int:
    """Delete the trust files named by the note (the recipes the demo's windows opened), then the note, and the saved
    Maya recipe; return how many trust files went. Nothing else in Goose's trust folder is touched."""
    _saved_recipe(user).unlink(missing_ok=True)
    hashes, gone = _hashes(user), 0
    for h in sorted(_noted(root)):
        f = hashes / f"{h}.hash"
        if f.is_file():
            f.unlink()
            gone += 1
    (root / DEMO_TRUST).unlink(missing_ok=True)
    return gone


#: The stage's ports beside its own: each seller's origin and each seller's MCP endpoint. Here, not in stage.py, so a
#: reset reads them with no evidencebook checkout; stage.py listens on the same ones.
#: Scenario B (``ARD_SCENARIO=b``, evidencebook#1818; cast.SCENARIO, read here from the environment since a reset imports
#: no cast) has Brackwillow Desk Supply and Marlowick on the same offsets.
_B = os.environ.get("ARD_SCENARIO") == "b"
SELLER_PORT_OFFSETS = {"tallbrook": 10, "sparrow": 11} if _B else {"alder": 10, "kestrel": 11}
MCP_PORT_OFFSETS = {"tallbrook": 20, "sparrow": 21} if _B else {"alder": 20, "kestrel": 21}
#: The adjudicator's MCP endpoint (evidencebook#1770).
ADJUDICATOR_PORT_OFFSET = 22


def demo_ports() -> list[int]:
    """Every port the demo's stage listens on: its own, then the seller sites and MCP endpoints beside it."""
    http = int(os.environ.get("ARD_STAGE_PORT", "47481"))
    offsets = (*SELLER_PORT_OFFSETS.values(), *MCP_PORT_OFFSETS.values(), ADJUDICATOR_PORT_OFFSET)
    return [http, *(http + o for o in offsets)]


def _listeners() -> dict[int, int]:
    """``{pid: port}`` for whatever listens on the demo's ports, ours or not."""
    ports = demo_ports()
    heard = []  # (pid, port): one lsof for every port, since each call costs a good part of a second (actionstate#4347)
    for pid, _, name in _lsof("-nP", *("-iTCP:%d" % port for port in ports), "-sTCP:LISTEN"):
        port = name.rpartition(":")[2]
        if not (port.isdigit() and int(port) in ports):
            raise ResetRefused(f"lsof listed pid {pid} on the stage's ports but not which one ({name or 'no name'}). Run reset "
                               "again; if it keeps failing, stop stage.py and desktop_server.py yourself.")
        heard.append((pid, int(port)))
    out = {}
    for pid, port in sorted(heard, key=lambda h: ports.index(h[1])):
        out.setdefault(pid, port)
    return out


def _refuse_on(others: dict[int, str], inside: set[int], home: Path, ours: set[int]) -> None:
    # looked at again just before refusing: a process that has gone since the scan is nothing to close (#1014)
    others = {pid: name for pid, name in others.items() if _there(pid)}
    inside = {pid for pid in inside if _there(pid)}
    listening = {pid: port for pid, port in _listeners().items() if pid not in ours and _there(pid)}
    if listening:
        listed = "; ".join(f"pid {pid} ({_command(pid) or 'gone'}) on port {port}" for pid, port in sorted(listening.items()))
        raise ResetRefused(f"Something other than the stage of {home} listens on the stage's ports: {listed}. Reset "
                           "leaves it alone: stop it, or give this home another ARD_STAGE_PORT, then reset again.")
    if others:
        listed = "; ".join(f"pid {pid} ({_command(pid) or 'gone'}) holds {name}" for pid, name in sorted(others.items()))
        raise ResetRefused(f"other processes hold files under {home}: {listed}. Close them, then reset again. An app "
                           "that keeps a folder of it open (the Claude app, for a folder connected to a session) lets go "
                           "once the folder is removed from that session or the app quits. Or leave this home: set "
                           "ARD_HOME to a new folder in every terminal, then reset and seed there.")
    if inside:
        listed = ", ".join(f"pid {pid} ({_command(pid) or 'gone'})" for pid in sorted(inside))
        raise ResetRefused(f"these are working in {home}: {listed}. cd out of it (a terminal: cd ~), then reset again.")


def reset_lines(trust_cleared: int, saved_recipe_removed: bool) -> list[str]:
    """What reset says about Goose, only for what it did: a person's first screen has no line for a step that found
    nothing to do (evidencebook-skills#518)."""
    lines = []
    if trust_cleared:
        lines.append(f"Cleared Goose's trust in {trust_cleared} of the demo's recipes, so each window asks Trust and "
                     "Execute again; other recipes keep their trust.")
    if saved_recipe_removed:
        lines.append("Removed the saved Maya recipe.")
    return lines


def reset(home: Path, say=print, root: Path | None = None) -> int:
    """Each check refuses with its reason; this adds what was changed by then: nothing before the stop, the stopped
    processes (and the home kept) after it."""
    try:
        _check_target(home)
        if goose_quitting():
            pids = ", ".join(map(str, goose_pids()))
            raise ResetRefused(f"Goose Desktop is still running after {GOOSE_WAIT_S:.0f} s{f' (pid {pids})' if pids else ''}: quit it first "
                               "(osascript -e 'quit app \"Goose\"'), then reset again.")
        ours, others, inside = holders(home)
        _refuse_on(others, inside, home, ours)
        try:  # where each countersigner of a renamed home ran, read before they stop
            lost = {pid: countersigner.orphan_folder(pid) for pid in ours}
        except countersigner.CountersignerError as e:
            raise ResetRefused(_scan_failed(e)) from None
        lost = {pid: folder for pid, folder in lost.items() if folder is not None}
    except ResetRefused as e:
        raise ResetRefused(f"{e} Nothing was changed.") from None
    try:
        if ours:
            _stop(home, ours)
            if ours - set(lost):
                say("stopped stage.py and desktop_server.py on this home (and its countersigner, if it ran): "
                    + ", ".join(f"pid {pid}" for pid in sorted(ours - set(lost))))
            for pid, folder in sorted(lost.items()):
                say(f"stopped the countersigner of a demo home that was renamed aside (it ran in {folder}): pid {pid}")
        again, others, inside = holders(home)  # again: nothing may have taken the home meanwhile
        if again:
            raise ResetRefused(f"stage.py or desktop_server.py {sorted(again)} did not stop. Stop them (kill -9 <pid>), then reset again.")
        _refuse_on(others, inside, home, again)
    except ResetRefused as e:
        done = "stage.py and desktop_server.py on this home were stopped; the home was kept." if ours else "Nothing was changed."
        raise ResetRefused(f"{e} {done}") from None
    if home.exists():
        shutil.rmtree(home)
    say(f"removed {home}")
    try:  # the home is already gone: a check that cannot run is said, never a reason to leave the trust cleanup undone
        still = wait_acp_exit()
    except OSError as exc:
        still = []
        say(f"could not check whether the agents' helper processes have exited ({exc}); the home was removed.")
    if still:
        say(f"the agents' helper processes are still running after {ACP_WAIT_S:.0f} s (pid {', '.join(map(str, still))}). "
            "Goose has quit, so they should stop on their own; check again in a minute.")
    saved = _saved_recipe().is_file()  # said only if there was one: clear_recipe_trust removes it either way
    gone = clear_recipe_trust(root or goose_root())
    for line in reset_lines(gone, saved):
        say(line)
    return 0


def demo_dir() -> Path:
    """Where ``setup.sh`` keeps its checkouts, builds and ``resolved.txt``."""
    return folders.demo_dir()


def follow_main(say=print, demo: Path | None = None) -> int:
    """Our own runs follow main (evidencebook-skills#525, asg-rules standing rule 3): when the set-up recorded ``mode: main``,
    run ``setup.sh --main --update``, which resolves evidencebook (with its viewer, report/viewer, and its
    engine, engine/go) at its origin/main and capsule-evidence's capsulectl at its main again, rebuilds what moved and records each commit in ``resolved.txt``. A person's release set-up
    (``mode: release``, or none) is left alone. A main that cannot be resolved or built fails the reset naming the step: the
    set-up's own message, and no fallback to what was built before. ``ARD_MAIN_RESOLVED=1`` (set by testbed.sh, whose set-up
    has just done exactly this) skips it, so the terminal shows the set-up once (evidencebook-skills#542)."""
    if os.environ.get("ARD_MAIN_RESOLVED") == "1":  # testbed.sh's set-up resolved and built main a moment ago (#542)
        return 0
    demo = demo or demo_dir()
    try:
        recorded = (demo / "resolved.txt").read_text().splitlines()
    except OSError:
        return 0
    if "mode: main" not in recorded:
        return 0
    kept = next((line.split(": ", 1)[1] for line in recorded if line.startswith("evidencebook-skills-ref: ")), "")
    if os.environ.get("ARD_SKILLS_REF"):
        kept = os.environ["ARD_SKILLS_REF"]
    where = f"evidencebook-skills stays at the ref tried, {kept[:7] if len(kept) == 40 else kept}," if kept else "evidencebook-skills at main,"
    tried = next((line.split(": ", 1)[1] for line in recorded if line.startswith("evidencebook-ref: ")), "")
    tried = os.environ.get("ARD_EVIDENCEBOOK_REF") or tried
    if tried:
        where += f" evidencebook stays at the ref tried, {tried[:7] if len(tried) == 40 else tried},"
    eb = "" if tried else "evidencebook, and "
    say(f"main mode: {where} resolving {eb}capsule-evidence's capsulectl, at main again ...")
    sys.stdout.flush()  # setup.sh writes to the same pipe, and its R1 object stays the last line
    run = subprocess.run(["/bin/bash", str(HERE / "setup.sh"), "--main", "--update"], stdin=subprocess.DEVNULL)
    if run.returncode != 0:
        stopped = SystemExit("reset removed the demo home, but main could not be followed (the set-up's message is above): "
                             "nothing was built from an older main.")
        stopped.said = True  # setup.sh ended with its own R1 object
        raise stopped
    return 0


def kept_lines(local: Path | None = None, demo: Path | None = None) -> list[str]:
    """What the end of a run says is still outside the demo folder (Sherlock2's words, Buzz 84a9d8f1): the removal command
    holds only what this demo folder's set-up put there (:func:`folders.note`). Nothing when nothing of
    it is there, or no set-up in this folder recorded it."""
    local = local or Path.home() / ".local"
    put = folders.noted(demo or demo_dir())
    present = folders.outside(local)
    if put is None or not present:
        return []
    lines = ["Still on this computer, outside the demo folder: capsulectl and its plugins. capsulectl loads plugins only "
             "from your home folder, so the demo could not keep them inside its own."]
    if ours := [shlex.quote(str(local / name)) for name in present if put.get(name) == present[name]]:
        lines += ["If nothing else here uses capsulectl, remove them with:", "  rm -rf " + " ".join(ours)]
    if old := [str(local / name) for name in present if put.get(name) != present[name]]:
        lines.append("  was here before this run: " + ", ".join(old))
    return lines


def main(argv: list[str] | None = None) -> int:
    """``demo.py reset [--home DIR] [--end-of-run]``; ``ARD_HOME`` wins over ``--home``, as for the demo's other commands.
    In main mode the reset that starts a run ends by following main (:func:`follow_main`); the one that ends a run
    (``--end-of-run``) only removes the home, resolves and builds nothing, and leaves ``resolved.txt`` naming what the
    run used (evidencebook-skills#535)."""
    ap = argparse.ArgumentParser(prog="demo.py reset", description=__doc__.splitlines()[0])
    ap.add_argument("--home")
    ap.add_argument("--end-of-run", action="store_true", help="shutting a run down: do not refresh main afterwards")
    args = ap.parse_args(argv)
    reset(folders.home(args.home))
    if args.end_of_run:
        for line in kept_lines():
            print(line)
        return 0
    return follow_main()
