#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""The multi-role testbed (evidencebook-skills#382): every role of the ARD deal, each on its own screen, in one step.

    python testbed.py up [--agents desktop|cli] [--witness public|local|off] [--no-probe]
                                     # measure the hosted witness, reset, start the witness, seed, start the
                                     # countersigner, open every screen
    python testbed.py reopen [--agents desktop|cli]      # open the agents again (after quitting Goose), same witness
    python testbed.py down                               # close the screens, reset, stop the witness
    python testbed.py env                                # the export lines for this testbed's witness

The roles and their choices are in ``testbed.yaml``. The four agents (Aldermoss and Kestrelwick, the sellers; Maya, the buyer;
the adjudicator) each get a Goose Desktop window (``goose/open-windows.py``), or with ``agents: cli`` a goose command line session in a
window of the testbed's tmux session (no Goose Desktop, no Terminal window; the way an agent with no screen runs it); the witness, the payment rail, the catalog
stand-in and the countersigner, which run no agent, each get a window of the tmux session ``ard-testbed`` showing what the parties sent that role and got back (``watch.py``). ``up`` runs,
in this order: if Goose is running, ask before quitting it; ``demo.py reset`` (which also stops the screens of an
earlier run); stop the witness an earlier ``up`` started; start the witness (``witness: local``), ``demo.py seed``, open the
screens in tmux, open the Goose windows. A failure or Ctrl-C before the windows open stops the witness this run
started, and so does a window that does not open. ``testbed.sh`` runs the set-up script first and then this, so one command does all of it.

``witness: local`` starts capsule-anchor at the release :data:`CAPSULE_ANCHOR_PIN` names, with capsule-anchor's own
``ci/local-witness/start.sh`` (its own venv, an in-memory store, a throwaway key, ``https://localhost:<port>`` with a
self-signed certificate), under ``$ARD_TESTBED`` (default ``~/ard-demo/testbed``), and writes the variables every
process of the run needs (``ARD_WITNESS=local``, ``ARD_WITNESS_URL``, ``ARD_WITNESS_KEY``, ``SSL_CERT_FILE``) to
``$ARD_TESTBED/witness.env``, which ``reopen`` and ``env`` read. The witness keeps nothing across a restart, so every
``up`` resets and seeds again."""
from __future__ import annotations

import argparse
import hashlib
import importlib.util
import os
import re
import shlex
import shutil
import signal
import subprocess
import sys
import textwrap
import time
from pathlib import Path

import yaml

import r1
import countersigner
from cast import SELLERS
import folders

HERE = Path(__file__).resolve().parent
CONFIG = HERE / "testbed.yaml"
AGENTS = ("alder", "kestrel", "adjudicator", "maya")
#: How the four agents run: Goose Desktop windows (the default, a person at the screen) or goose command line sessions in
#: tmux windows (evidencebook-skills#447: no Goose Desktop, so an agent with no screen can run the testbed).
AGENT_MODES = ("desktop", "cli")
SCREENS = ("witness", "rail", "catalog", "countersigner")
#: A screen's window title where the role's name alone would say too little once its heading scrolls away.
TITLES = {"countersigner": "Countersigner (testbed, not independent)"}
WITNESSES = ("public", "local", "off")
RAILS = ("ucp", "fake")  # a rail that moves real money stays behind the RUNBOOK's real-rail steps
#: The capsule-anchor release the testbed's local witness runs, started by that release's own ci/local-witness/start.sh, and the
#: demo's countersigner too. It must read the checkpoints the released capsulectl writes: v0.1.4 refused them all (actionstate#4171).
#: CI's end-to-end test follows capsule-anchor main (evidencebook-skills#892), and one more step starts this pin and stamps on it.
CAPSULE_ANCHOR_PIN = countersigner.ANCHOR_REF
CAPSULE_ANCHOR_REPO = "https://github.com/action-state-group/capsule-anchor"


class Stop(SystemExit):
    """The testbed stopped: the message says why and what to do. ``cause`` names its R1 object (evidencebook#2591)."""

    def __init__(self, message: str, cause: str = "refused", person_has_it: bool = False) -> None:
        super().__init__(message)
        self.cause, self.person_has_it = cause, person_has_it


def config(path: Path = CONFIG) -> dict:
    """``testbed.yaml``, refused unless it names known roles, all four agents among them, and known choices."""
    c = yaml.safe_load(path.read_text()) or {}
    roles = c.get("roles")
    c.setdefault("agents", "desktop")
    if set(c) != {"roles", "witness", "rail", "agents"} or not isinstance(roles, list):
        raise Stop(f"{path}: needs roles, witness and rail (and agents, if named) only")
    unknown = [r for r in roles if r not in AGENTS + SCREENS]
    if unknown or len(set(roles)) != len(roles):
        raise Stop(f"{path}: roles are {', '.join(AGENTS + SCREENS)}, each once; not {', '.join(map(str, unknown)) or 'a repeat'}")
    if missing := [a for a in AGENTS if a not in roles]:
        raise Stop(f"{path}: the deal needs all four agents; {', '.join(missing)} is missing")
    if c["witness"] not in WITNESSES or c["rail"] not in RAILS or c["agents"] not in AGENT_MODES:
        raise Stop(f"{path}: witness is one of {', '.join(WITNESSES)}; rail is {', '.join(RAILS)}; "
                   f"agents is one of {', '.join(AGENT_MODES)}")
    return c


def state_dir() -> Path:
    return folders.testbed()


def home() -> Path:
    return folders.home()


def witness_env_file() -> Path:
    return state_dir() / "witness.env"


def read_env(f: Path) -> dict[str, str]:
    out = {}
    if f.is_file():
        for line in f.read_text().splitlines():
            if line.startswith("export ") and "=" in line:
                k, v = line[len("export "):].split("=", 1)
                out[k] = shlex.split(v)[0] if v else ""
    return out


def write_env(f: Path, env: dict[str, str]) -> None:
    f.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    f.write_text("".join(f"export {k}={shlex.quote(v)}\n" for k, v in env.items()))


# -- the local witness -------------------------------------------------------------------------------------------------

def _pid_file() -> Path:
    return state_dir() / "local-witness" / "pid"


def _is_our_witness(pid: int) -> bool:
    """Whether ``pid`` is the witness this testbed started: uvicorn serving capsule-anchor with our own TLS key file.
    The key's path is the mark, not the venv's: the venv's python resolves to the interpreter it was made from (the
    Homebrew one), so ``ps`` never shows the venv path (evidencebook-skills#595). ``start.sh`` passes the key as
    ``--ssl-keyfile <dir>/tls.key``, a path under this testbed's own state dir, so no other process carries it."""
    # ``-ww``: no width limit. procps cuts the line at ``$COLUMNS`` (80 on some runners) when it is set, and the key
    # path is near the end of a long command line (evidencebook-skills#599).
    run = subprocess.run(["ps", "-ww", "-o", "command=", "-p", str(pid)], capture_output=True, text=True,
                         stdin=subprocess.DEVNULL)
    cmd = run.stdout.strip()
    key = state_dir() / "local-witness" / "tls.key"
    # The path must end at a word boundary: ``tls.key.bak`` or ``tls.key/x`` is not our key file.
    ours = re.search(re.escape(f"--ssl-keyfile {key}") + r"(\s|$)", cmd)
    return run.returncode == 0 and "capsule_anchor" in cmd and ours is not None


def stop_witness(say=print) -> None:
    """Stop the witness an earlier ``up`` started, if it still runs; never another process that took its pid."""
    f = _pid_file()
    try:
        pid = int(f.read_text().strip())
    except (OSError, ValueError):
        pid = None
    if pid and _is_our_witness(pid):
        os.kill(pid, signal.SIGTERM)
        for _ in range(50):
            if not _is_our_witness(pid):
                break
            time.sleep(0.1)
        else:
            os.kill(pid, signal.SIGKILL)
        say(f"stopped the testbed's local witness (pid {pid})")
    f.unlink(missing_ok=True)
    witness_env_file().unlink(missing_ok=True)


def _checkout() -> Path:
    """capsule-anchor at :data:`CAPSULE_ANCHOR_PIN`, under ``~/ard-demo`` beside the demo's other checkouts."""
    src = folders.capsule_anchor()
    git = ["git", "-C", str(src)]
    if not (src / ".git").is_dir():
        subprocess.run(["git", "clone", "--quiet", CAPSULE_ANCHOR_REPO, str(src)], check=True, stdin=subprocess.DEVNULL)
    have = lambda ref: subprocess.run([*git, "cat-file", "-e", f"{ref}^{{commit}}"], capture_output=True).returncode == 0
    if not have(CAPSULE_ANCHOR_PIN):
        subprocess.run([*git, "fetch", "--quiet", "origin"], check=True, stdin=subprocess.DEVNULL)
    if subprocess.run([*git, "status", "--porcelain"], capture_output=True, text=True).stdout.strip():
        raise Stop(f"{src} has changes of its own; the testbed does not move it. Commit or remove them, or set "
                   "ARD_CAPSULE_ANCHOR to another folder")
    subprocess.run([*git, "checkout", "--quiet", "--detach", CAPSULE_ANCHOR_PIN], check=True, stdin=subprocess.DEVNULL)
    return src


def witness_python() -> str:
    """A Python 3.11 or later for the local witness's own venv, which the countersigner needs too (both run
    capsule-anchor; the set-up accepts 3.10): this one, else the newest ``python3.N`` on the PATH. Refused before
    anything changes when there is none."""
    if sys.version_info >= (3, 11):
        return sys.executable
    for name in ("python3.14", "python3.13", "python3.12", "python3.11", "python3"):
        exe = shutil.which(name)
        if exe and subprocess.run([exe, "-c", "import sys; sys.exit(sys.version_info < (3, 11))"],
                                  capture_output=True, stdin=subprocess.DEVNULL).returncode == 0:
            return exe
    raise Stop("the local witness and the countersigner need Python 3.11 or later (brew install python); nothing "
               "was changed")


def start_witness(say=print) -> dict[str, str]:
    """Start the local witness with capsule-anchor's own start script; return the variables naming it."""
    src = _checkout()
    d = state_dir()
    d.mkdir(parents=True, exist_ok=True, mode=0o700)
    script = d / "start.sh"
    script.write_bytes(subprocess.run(["git", "-C", str(src), "show", f"{CAPSULE_ANCHOR_PIN}:ci/local-witness/start.sh"],
                                      check=True, capture_output=True).stdout)
    out = d / "start.out"
    out.write_text("")
    env = {k: v for k, v in os.environ.items() if not k.upper().endswith("_PROXY")}  # its own localhost checks
    env.update(RUNNER_TEMP=str(d), SRC=str(src), GITHUB_OUTPUT=str(out), BLOCK="false")
    env["PYTHON"] = witness_python()
    say(f"starting the testbed's local witness (capsule-anchor {countersigner.ANCHOR_VERSION}; about a minute)")
    log = d / "start.log"
    with open(log, "w") as fh:
        run = subprocess.run(["bash", str(script)], env=env, stdout=fh, stderr=subprocess.STDOUT, stdin=subprocess.DEVNULL)
    if run.returncode != 0:
        raise Stop(f"the local witness did not start; the details are in {log}")
    got = dict(line.split("=", 1) for line in out.read_text().splitlines() if "=" in line)
    w = {"ARD_WITNESS": "local", "ARD_WITNESS_URL": got["url"], "ARD_WITNESS_KEY": got["public-key"],
         "SSL_CERT_FILE": got["ca-bundle"]}
    write_env(witness_env_file(), w)
    say(f"the local witness answers at {w['ARD_WITNESS_URL']}; its log is {got['log']}")
    return w


# -- the screens -------------------------------------------------------------------------------------------------------

def _python() -> str:
    return sys.executable


def run_env(witness: dict[str, str]) -> dict[str, str]:
    """This shell's environment with the run's witness: ``witness`` as given, else the hosted one (any witness variable
    this shell carries from an earlier run is dropped, so it cannot name a witness that is gone)."""
    env = {k: v for k, v in os.environ.items() if k not in ("ARD_WITNESS", "ARD_WITNESS_URL", "ARD_WITNESS_KEY")}
    env.update(witness or {"ARD_WITNESS": "public"})
    env["ARD_SELLERS"] = "local"  # the testbed is the on-your-Mac path, whatever this shell or DNS says (evidencebook-skills#552)
    return env


#: The tmux session that holds the testbed's screens, one window each (Ethan, 2026-11-26: no Terminal windows).
TMUX_SESSION = "ard-testbed"


def tmux_socket() -> str:
    """The name of the tmux server the testbed owns, never tmux's default server: every tmux call names it (``-L``), so
    nothing the testbed starts or stops can land on the server a person's own sessions run on, whatever ``TMUX`` says. It is
    ``ard-testbed`` for the default testbed folder and carries a hash of the folder for any other (``ARD_TESTBED``), so
    two testbeds on one Mac never share a server; ``ARD_TESTBED_TMUX`` names it outright."""
    if name := os.environ.get("ARD_TESTBED_TMUX"):
        return name
    default = Path("~/ard-demo/testbed").expanduser()
    return "ard-testbed" if state_dir() == default else "ard-testbed-" + hashlib.sha1(str(state_dir()).encode()).hexdigest()[:8]


def attach_command() -> str:
    return f"tmux -L {shlex.quote(tmux_socket())} attach -t {TMUX_SESSION}"


def _tmux(*args: str) -> subprocess.CompletedProcess:
    return subprocess.run(["tmux", "-L", tmux_socket(), *args], capture_output=True, text=True, stdin=subprocess.DEVNULL)


def close_screens() -> None:
    """End the testbed's tmux session, if one is left from an earlier run (its screens' processes go with it)."""
    if shutil.which("tmux"):
        _tmux("kill-session", "-t", f"={TMUX_SESSION}")


def open_screen(role: str, env: dict[str, str]) -> None:
    """One window of the testbed's tmux session (:data:`TMUX_SESSION`) running ``watch.py <role>``, named for the role."""
    if not shutil.which("tmux"):
        raise Stop("tmux is not installed, and the testbed's screens run in it: brew install tmux, then run this again")
    keep = ("ARD_HOME", "ARD_RAIL")  # the screens word the amounts and the catalog for the run's rail
    exports = "".join(f"export {k}={shlex.quote(env[k])}; " for k in keep if env.get(k))
    cmd = f"{exports}exec {shlex.quote(_python())} {shlex.quote(str(HERE / 'watch.py'))} {role}"
    _new_window(TITLES.get(role, role_name(role) + " (testbed)"), cmd, f"the {role} screen")


#: How long the pane of a failed command lives on after the command ends (:func:`_held`).
FAIL_HOLD_S = 1


def _held(cmd: str) -> str:
    """``cmd`` run so that, when it fails, its pane's process outlives it by :data:`FAIL_HOLD_S`. tmux can lose output it has
    not yet read from the pty when the pane's process ends: tmux 3.4 on Linux left a window dead (status 3) and blank for
    ``echo boom; exit 3`` about 1 in 400 times (evidencebook-skills#577), so a person would not see why a session failed.
    The hold gives tmux the time to read first. The exit status is the command's own, so the pane still ends as failed."""
    script = f"sh -c {shlex.quote(cmd)}; rc=$?; [ $rc -eq 0 ] || sleep {FAIL_HOLD_S}; exit $rc"
    return f"exec sh -c {shlex.quote(script)}"


def _new_window(name: str, cmd: str, what: str, keep_failed: bool = False) -> None:
    """A window of the testbed's tmux session (the session is made by the first one), running ``cmd``. With ``keep_failed``
    a window whose command fails stays, showing its output, so the reason can be read."""
    if not shutil.which("tmux"):
        raise Stop("tmux is not installed, and the testbed runs in it: brew install tmux, then run this again")
    if keep_failed:
        cmd = _held(cmd)
    # keep_failed: remain-on-exit failed (tmux 3.2 or later) is set by the same tmux call that makes the window, so a
    # command that ends at once cannot take its window, and its output, with it before the option is there
    keep = [";", "set-option", "-w", "-t", f"={TMUX_SESSION}:={name}", "remain-on-exit", "failed"] if keep_failed else []
    if _tmux("has-session", "-t", f"={TMUX_SESSION}").returncode == 0:
        run = _tmux("new-window", "-d", "-t", f"={TMUX_SESSION}:", "-n", name, cmd, *keep)
    else:
        run = _tmux("new-session", "-d", "-s", TMUX_SESSION, "-n", name, "-x", "160", "-y", "48", cmd, *keep)
    if run.returncode != 0:
        raise Stop(f"could not open {what} in tmux: {' '.join(run.stderr.split()) or run.returncode}")


class Told(int):
    """An exit code whose failure the command that gave it has already said, object included."""


def open_windows(env: dict[str, str], rail: str) -> int:
    rc = subprocess.run([_python(), str(HERE / "goose" / "open-windows.py"), "--rail", rail], env=env).returncode
    return Told(rc) if rc == 2 else rc  # 2: open-windows' own refusals, each already said (#3040)


# -- the agents as goose command line sessions (evidencebook-skills#447) ----------------------------------------------------

def by_hand(command: str) -> str:
    """A session's command as a person types it in a terminal of their own: without the ``exec`` that replaces the
    shell (after the ``cd ... &&`` the session starts with, or at the start), so Goose ending does not end their terminal."""
    return re.sub(r"(^|&& )exec ", r"\1", command, count=1)


def role_name(role: str) -> str:
    """What a window of ``role`` is called: a seller by the first word of its label, not by its id."""
    return SELLERS[role]["label"].split()[0] if role in SELLERS else role.capitalize()


def said_name(role: str) -> str:
    """``role`` inside a sentence: a seller by name, the others as the command line takes them."""
    return role_name(role) if role in SELLERS else role


def agent_window(role: str) -> str:
    return role_name(role) + " (agent)"


def _open_windows_module():
    spec = importlib.util.spec_from_file_location("open_windows_cli", HERE / "goose" / "open-windows.py")
    mod = importlib.util.module_from_spec(spec)
    sys.path.insert(0, str(HERE))
    try:
        spec.loader.exec_module(mod)
    finally:
        sys.path.remove(str(HERE))
    return mod


def _window_names(role: str) -> tuple[str, ...]:
    """``role``'s window names: its own, and the id-made one a run from before actionstate#4281 may still hold."""
    return tuple(dict.fromkeys((agent_window(role), role.capitalize() + " (agent)")))


def agent_windows_open() -> set[str]:
    """The roles whose goose session still runs: a quit session ends its window (it is the window's only process), and one
    that failed leaves its window, dead, to be read (:func:`open_agents_cli`)."""
    run = _tmux("list-windows", "-t", f"={TMUX_SESSION}", "-F", "#{pane_dead}|#{window_name}")
    alive = {line.split("|", 1)[1] for line in run.stdout.splitlines() if line.startswith("0|")} if run.returncode == 0 else set()
    return {role for role in AGENTS if alive.intersection(_window_names(role))}


def _why_it_ended(role: str) -> str:
    """The last lines a goose session printed before it ended (its window stays when it failed), else nothing."""
    run = _tmux("capture-pane", "-p", "-S", "-", "-t", f"={TMUX_SESSION}:={agent_window(role)}")  # -S -: tmux moves a dead pane's screen into its history
    lines = [l.rstrip() for l in run.stdout.splitlines() if l.strip()] if run.returncode == 0 else []
    return "\n".join("    " + l for l in lines[-12:])


def close_agents() -> None:
    """End the goose sessions of an earlier run, if any are left (their extensions end with them), by window name: nothing
    else in the session or on the server is touched. Before a reset, which stops the demo's extensions but not the goose
    sessions that own them."""
    if shutil.which("tmux"):
        for role in AGENTS:
            for name in _window_names(role):
                _tmux("kill-window", "-t", f"={TMUX_SESSION}:={name}")  # a role with no window: tmux says so, nothing else


#: How long a goose session is given to stay up before the agents count as started: one that cannot start (the adapter
#: missing, a recipe it refuses) ends its window within a few seconds.
START_WAIT_S = 6


def open_agents_cli(env: dict[str, str], rail: str, refresh: bool, say=print) -> int:
    """Start the agents that are not running as goose command line sessions, Maya last, each a window of the testbed's tmux
    session. 0 once they all run after :data:`START_WAIT_S`, else 1 with the ones that ended (their windows go with them)."""
    ow = _open_windows_module()
    if problem := ow.rail_problem(home(), rail):  # as the Desktop windows: a history in the other currency reads as none
        raise Stop(problem, "not_set_up", person_has_it=True)
    try:
        commands = ow.cli_commands(rail, env, state_dir() / "agents", refresh=refresh)
    except ow.ConfigError as e:
        raise Stop(str(e)) from None
    running = agent_windows_open()
    todo = [role for role in AGENTS if role not in running]
    if not todo:
        say("the agents are already running; nothing was opened")
        return 0
    for role in todo:
        _tmux("kill-window", "-t", f"={TMUX_SESSION}:={agent_window(role)}")  # a failed session's window left from before
        _new_window(agent_window(role), commands[role], f"the {role} agent", keep_failed=True)
    time.sleep(START_WAIT_S + FAIL_HOLD_S)  # a session that fails at the end of START_WAIT_S is dead by now
    gone = [role for role in todo if role not in agent_windows_open()]
    if gone:
        for role in gone:
            say(f"the {said_name(role)} goose session ended at start" + (f"; it printed:\n{why}" if (why := _why_it_ended(role)) else ""))
        say(f"To run one by hand in a terminal of your own:\n  {by_hand(commands[gone[0]])}")
        return 1
    say(f"started the {', '.join(map(said_name, todo))} goose session{'s' if len(todo) > 1 else ''}")  # which ones, for a reopen
    # wrapped at words (a terminal breaks a long line mid-word, #736), but never inside the attach command, which is pasted
    text = textwrap.fill(
        f"the agents are goose sessions in tmux, one window each ({attach_command().replace(' ', chr(0))}; Ctrl-b n moves "
        "to the next); press Ctrl-C in a window until it prints 'session closed' to end that session",
        width=min(shutil.get_terminal_size().columns, 80), break_long_words=False, break_on_hyphens=False)
    say(text.replace(chr(0), " "))
    return 0


#: How long ``_goose_check`` waits for a Goose that is already quitting (the RUNBOOK's ``osascript quit`` returns before it
#: has gone) before it treats Goose as running (evidencebook-skills#736).
GOOSE_QUIT_WAIT_S = 5.0


def _goose_check(ask=input, shutdown: bool = False) -> None:
    import reset

    if not reset.goose_running() or not reset.goose_quitting(GOOSE_QUIT_WAIT_S):
        return
    question = ("Goose Desktop is still running. Quit Goose now so the testbed can shut down? [y/N] " if shutdown else
                "Goose Desktop is running, and the testbed opens its own. Quit Goose now? [y/N] ")
    answer = ask(question).strip().lower()
    if answer not in ("y", "yes"):
        raise Stop("Goose is still running: quit it, then run this again. Nothing was changed.")
    subprocess.run(["osascript", "-e", 'quit app "Goose"'], check=False, stdin=subprocess.DEVNULL)
    if reset.goose_quitting():
        raise Stop("Goose did not quit: quit it yourself, then run this again. Nothing was changed.")


#: The hosted witness's probe (evidencebook-skills#378): one stamp from each of four fresh profiles at once, about the
#: load of the four parties of a run, each given the receipt page's wait (``receipt.PAGE_WAIT_S``).
PROBE = [str(HERE / "tests" / "witness_probe.py"), "--stamps", "1", "--parallel", "4"]


def probe_hosted(say=print) -> str:
    """``"ok"`` when the hosted witness took every probe stamp within the receipt page's wait, ``"slow"`` when it did
    not, ``"unmeasured"`` when the probe could not measure it (exit 2, ``witness_probe.CANNOT_MEASURE``); the probe's
    lines go to the screen."""
    say("measuring Action State's hosted witness: one test stamp from each of four throwaway profiles at once, as a "
        "run's four parties would send (up to a minute)")
    env = {k: v for k, v in os.environ.items() if not k.startswith(("ARD_E2E_WITNESS", "ARD_WITNESS"))}
    rc = subprocess.run([_python(), *PROBE], env=env).returncode
    return {0: "ok", 1: "slow"}.get(rc, "unmeasured")


#: What up asks when the probe did not pass, by its outcome.
SWITCH = {
    "slow": "The hosted witness did not take every test stamp within the 30 seconds a receipt page waits, so receipts "
            "may show no witness time.",
    "unmeasured": "The hosted witness could not be measured (the reason is above).",
}


MARKER_MAX_AGE_S = 1800  # a set-up's word that it just resolved main goes stale quickly


def _checkout_head() -> str:
    return subprocess.run(["git", "-C", str(HERE), "rev-parse", "HEAD"], capture_output=True, text=True).stdout.strip()


def main_resolved_by_set_up(now: float | None = None) -> bool:
    """Did the set-up that this very process's ``testbed.sh`` ran just resolve and build main (evidencebook-skills#542)?

    ``setup.sh`` leaves ``$DEMO/.main-resolved`` (commit, time, process id) when it ends well in testbed mode; it is read
    once and always deleted. It counts only if it names this checkout's commit and this process (testbed.sh execs into
    testbed.py, so the process id is the same) and is under half an hour old: a marker left by a run that died, another commit
    or another launch is ignored. ``up`` without a set-up before it finds none and its reset follows main, as before.
    The marker serves a run started by a pre-fix ``testbed.sh``, whose old text, still running after the set-up moved the
    checkout, never sets a flag; a current testbed.sh re-executes the checkout's own copy instead (testbed.sh)."""
    import reset
    path = reset.demo_dir() / ".main-resolved"
    try:
        text = path.read_text()
    except OSError:
        return False
    path.unlink(missing_ok=True)
    try:
        commit, stamp, pid = text.split()
        age = (time.time() if now is None else now) - int(stamp)
        return commit == _checkout_head() and int(pid) == os.getpid() and 0 <= age <= MARKER_MAX_AGE_S
    except ValueError:
        return False


def up(c: dict, say=print, ask=input, probe: bool = True) -> int:
    cli = c.get("agents") == "cli"
    # the seed, the screens and the windows are one run, on the config's rail; in this process too, since the modules it
    # loads for a command line run (cast's catalog) read the rail when they are imported
    os.environ["ARD_RAIL"] = c["rail"]
    # testbed.sh's set-up has just resolved and built main (evidencebook-skills#542): only this run's reset is told so
    # (a testbed.sh from #543 exports the flag itself: take it out of this environment, so only the marker, which that
    # file's set-up also leaves, says so for this run's reset and nothing started later inherits it)
    os.environ.pop("ARD_MAIN_RESOLVED", None)
    reset_env = {**os.environ, **({"ARD_MAIN_RESOLVED": "1"} if main_resolved_by_set_up() else {})}
    if not cli:  # a goose command line session needs no Goose Desktop; reset still refuses while one of its windows runs
        _goose_check(ask)
    if c["witness"] == "public" and probe and (outcome := probe_hosted(say)) != "ok":
        answer = ask(f"{SWITCH[outcome]} Bring the testbed up on the local test witness instead? Receipts will then "
                     "name it, not Action State's witness. [Y/n] ")
        if answer.strip().lower() in ("", "y", "yes"):
            c["witness"] = "local"
    if c["witness"] == "local" or "countersigner" in c["roles"]:
        witness_python()  # both run capsule-anchor, which needs 3.11: refused here, before the reset, not after it
    close_agents()  # an earlier run's goose sessions (whichever mode this run is) own the demo's extensions: end them before the reset does
    if subprocess.run([_python(), str(HERE / "demo.py"), "reset"], env=reset_env).returncode != 0:
        raise Stop("reset refused (it says why above); nothing else was done")
    stop_witness(say)  # only once the reset went through: a refused reset leaves the earlier run as it was
    witness: dict[str, str] = {}
    started, ok, countersigner = False, False, False
    try:
        if c["witness"] == "local":
            started = True  # from here: start.sh may leave its witness running even when it fails
            witness = start_witness(say)
        elif c["witness"] == "off":
            witness = {"ARD_WITNESS": "off"}
            write_env(witness_env_file(), witness)
        env = run_env(witness)
        if subprocess.run([_python(), str(HERE / "demo.py"), "seed", "--rail", c["rail"]], env=env).returncode != 0:
            raise Stop("seed failed (it says why above)")
        # the countersign upgrade's countersigner (countersigner.py, evidencebook-skills#383): after the seed, which makes
        # the parties it admits; it trusts the run's witness certificate through env's SSL_CERT_FILE; reset stops it
        if "countersigner" in c["roles"]:
            countersigner = True  # from here: a failed start leaves nothing, but a later failure leaves it running
            if subprocess.run([_python(), str(HERE / "countersigner.py"), "up"], env=env).returncode != 0:
                raise Stop("the countersigner did not start (it says why above)")
        close_screens()  # an earlier run's screens, stopped by the reset
        for role in SCREENS:
            if role in c["roles"]:
                open_screen(role, env)
        if any(role in c["roles"] for role in SCREENS):
            say(f"the screens are in tmux: {attach_command()} (Ctrl-b n for the next one)")
        rc = open_agents_cli(env, c["rail"], refresh=True, say=say) if cli else open_windows(env, c["rail"])
        ok = rc == 0  # the windows are open: the witness and the screens now belong to them, until `down`
        if not ok:
            say("the windows did not all open; stopping this run's screens and witness. Run testbed.py up again")
        return rc
    except KeyboardInterrupt:
        say("\ninterrupted")
        return 130
    finally:
        if not ok:  # a failed or interrupted run leaves nothing of its own running
            stop_screens(home())
            close_screens()
            if countersigner:
                subprocess.run([_python(), str(HERE / "countersigner.py"), "down"], env=os.environ)
            if started:
                stop_witness(say)


def stop_screens(h: Path) -> None:
    """Stop the screens (``watch.py``) open on this home: each holds ``.watch-<role>.lock``, and only a process running
    our ``watch.py`` is signalled, as reset does."""
    import reset

    for lock in sorted(h.glob(".watch-*.lock")):
        for pid, _, _ in reset._lsof(str(lock)):
            if pid != os.getpid() and reset._runs_our_script(pid):
                try:
                    os.kill(pid, signal.SIGTERM)
                except ProcessLookupError:
                    pass


def reopen(c: dict) -> int:
    """The agents again, on the witness ``up`` started (``witness.env``), or the hosted one: the Goose Desktop windows, or
    with ``agents: cli`` the goose sessions that are not running (on the same Goose root, home and witness)."""
    os.environ["ARD_RAIL"] = c["rail"]
    witness = read_env(witness_env_file())
    if witness.get("ARD_WITNESS") == "local":
        try:
            pid = int(_pid_file().read_text().strip())
        except (OSError, ValueError):
            pid = 0
        if not (pid and _is_our_witness(pid)):
            raise Stop("the testbed's local witness is no longer running, and the records already made name it: run "
                       "testbed.py up again (it resets and seeds)", "not_set_up")
    if c.get("agents") == "cli":
        return open_agents_cli(run_env(witness), c["rail"], refresh=False)
    return open_windows(run_env(witness), c["rail"])


def down(say=print, ask=input, cli: bool = False) -> int:
    if not cli:
        _goose_check(ask, shutdown=True)
    close_agents()  # the goose sessions of a cli run (none, after a desktop one): their extensions hold the home reset clears
    # --end-of-run: a shut-down resolves and builds nothing, so it is quiet and offline-safe and resolved.txt keeps the run's commits
    rc = subprocess.run([_python(), str(HERE / "demo.py"), "reset", "--end-of-run"], env=os.environ).returncode
    if rc != 0:  # the home and its windows' records stay, so the witness they name stays too
        raise Stop("reset refused (it says why above); the witness was left running")
    close_screens()
    stop_witness(say)
    return 0


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(prog="testbed.py", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("command", choices=["up", "reopen", "down", "env"])
    ap.add_argument("--agents", choices=AGENT_MODES,
                    help="override testbed.yaml's agents for this run: desktop (Goose Desktop windows) or cli (goose "
                         "command line sessions in tmux windows; no Goose Desktop)")
    ap.add_argument("--witness", choices=WITNESSES, help="override testbed.yaml's witness for this run")
    ap.add_argument("--no-probe", action="store_true",
                    help="with the hosted witness, skip measuring it before the run (up only)")
    args = ap.parse_args(argv)
    sys.stdout.reconfigure(line_buffering=True)
    try:
        c = config()
        if args.witness:
            c["witness"] = args.witness
        if args.agents:
            c["agents"] = args.agents
        if args.command == "env":
            sys.stdout.write(witness_env_file().read_text() if witness_env_file().is_file() else "")
            return 0
        code = {"up": lambda: up(c, probe=not args.no_probe), "reopen": lambda: reopen(c),
                "down": lambda: down(cli=c["agents"] == "cli")}[args.command]()
        if code and not isinstance(code, Told):  # interrupted, or an agent window did not open: after what the run printed
            r1.say("other")
        return code
    except Stop as e:
        print(f"testbed: {e}", file=sys.stderr)
        r1.say(e.cause, e.person_has_it)
        return 2


if __name__ == "__main__":
    import r1  # noqa: E402

    sys.exit(r1.guard(main))
