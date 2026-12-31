# SPDX-License-Identifier: Apache-2.0
"""One party of the demo on its own capsulectl-deal profile: Maya, Aldermoss, Kestrelwick or the sample buyer.

Every operation is one verb of the ``capsulectl-deal`` plugin, run through the Goose reference's ``Ctl``
(evidencebook ``python/examples/goose/ctl.py``, at the commit the run sheet pins), with the party's directory as
the profile's ``HOME``. The node book (what the party did outside a deal: its assessments, its pick, the cards it
read) is the Goose reference's ``goose/node`` book through its :class:`goose_node.Node`. Nothing here keeps a deal
record of its own or computes a row's status: capsulectl seals, keeps and counts.

The demo's deals are x-deal-v1 deals that name the demo's adjudicator and Action State's hosted witness in the
agreement both sides sign (:func:`offer_members`). #833's own ``Node.open_deal`` names neither, so the offer is
written here and every other step uses the same verbs the Goose reference does."""
from __future__ import annotations

import functools
import hashlib
import json
import os
import shutil
import subprocess
import tempfile
import threading
import time
import uuid
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Any, Mapping
from urllib.parse import urlsplit

import _paths

_paths.setup()

import feeds  # noqa: E402
import goose_node as gn  # noqa: E402
import ctl as ctl_mod  # noqa: E402
from ctl import Ctl, Refused  # noqa: E402

# The Goose reference's Ctl and engine read their binaries from these; the demo's own variables name them.
os.environ.setdefault("GOOSE_CAPSULECTL_DEAL", os.environ.get("CAPSULECTL_DEAL", "capsulectl-deal"))
os.environ.setdefault("GOOSE_CAPSULE_ENGINE", os.environ.get("CAPSULE_ENGINE", "capsule-engine"))

__all__ = ["Party", "Refused", "WitnessSlow", "WitnessWaiting", "HOSTED_WITNESS_KEY", "HOSTED_WITNESS_URL", "WITNESS_KEY", "WITNESS_URL",
           "WITNESS_NAME", "WITNESS_FACT", "witness_url", "witness_key", "witnessed", "profile_exists"]

# The witness this run names. The hosted one (``HOSTED_WITNESS_URL``, ``HOSTED_WITNESS_KEY``) is ``deal init``'s
# default, read from the build that has it (``capsulectl-deal witness``) on first use, never at import: no copy of it
# is kept here. It is run by Action State and attests existence and time, never the merits (Steven's u120), so no screen
# calls it independent or not; it receives checkpoint hashes only. With ``ARD_WITNESS=local`` the run names the one
# ``ARD_WITNESS_URL`` and ``ARD_WITNESS_KEY`` give (a capsule-anchor witness the testbed starts on this Mac,
# ``testbed.py``), run by the operator, who runs every party here, and ``WITNESS_URL``/``WITNESS_KEY`` are plain
# names here. Otherwise they are the hosted one's (:func:`__getattr__`).
_HOSTED_NAMES = {"HOSTED_WITNESS_URL": 0, "HOSTED_WITNESS_KEY": 1, "WITNESS_URL": 0, "WITNESS_KEY": 1}


@functools.lru_cache(maxsize=None)
def _hosted() -> tuple[str, str]:
    """The hosted witness's endpoint and public key, as ``capsulectl-deal witness`` prints them."""
    binary = os.environ.get("GOOSE_CAPSULECTL_DEAL", "capsulectl-deal")
    try:
        done = subprocess.run([binary, "witness"], capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60,
                              check=True)
        got = json.loads(done.stdout)
        return got["witness_endpoint"], got["witness_public_key"]
    except (OSError, subprocess.SubprocessError, ValueError, KeyError, TypeError) as e:
        raise Refused(f"{binary} witness did not give the default witness: {getattr(e, 'stderr', '') or e}",
                      cause="not_set_up") from None


def __getattr__(name: str) -> str:
    if name in _HOSTED_NAMES:
        return _hosted()[_HOSTED_NAMES[name]]
    raise AttributeError(f"module {__name__!r} has no attribute {name!r}")


def witness_url() -> str:
    return globals()["WITNESS_URL"] if "WITNESS_URL" in globals() else _hosted()[0]


def witness_key() -> str:
    return globals()["WITNESS_KEY"] if "WITNESS_KEY" in globals() else _hosted()[1]


def witness_first_mention() -> str:
    """The witness as an output names it first: with its host, which is what capsulectl calls any witness not ours."""
    return f"{WITNESS_NAME} ({urlsplit(witness_url()).netloc})"


class _WitnessFact(Mapping):
    """``{"witness": <the run's witness key>}``, read when it is used."""

    def __getitem__(self, name: str) -> str:
        if name != "witness":
            raise KeyError(name)
        return witness_key()

    def __iter__(self):
        return iter(("witness",))

    def __len__(self) -> int:
        return 1


#: The operator's witness fact for an assessment (``buyer.OPERATOR_FACTS``).
WITNESS_FACT: Mapping = _WitnessFact()

WITNESS_NAME = "Action State's witness"
if os.environ.get("ARD_WITNESS") == "local":
    WITNESS_NAME = "the local test witness"
    WITNESS_URL, WITNESS_KEY = os.environ.get("ARD_WITNESS_URL", ""), os.environ.get("ARD_WITNESS_KEY", "")
    if not (WITNESS_URL and WITNESS_KEY):
        raise SystemExit("ARD_WITNESS=local needs both ARD_WITNESS_URL and ARD_WITNESS_KEY (testbed.py sets them)")
#: The demo's cadence: one checkpoint a minute (capsulectl's shortest, ``cadence.go``), no jitter. A step that needs its
#: records stamped waits for it (:meth:`Party.wait_checkpoint`): after a purchase's first deal step nothing is stamped
#: off the schedule (evidencebook#2033).
CADENCE_INTERVAL = "1m"
CADENCE_S = 60
CADENCE = f"cadence:\n  interval: {CADENCE_INTERVAL}\n  jitter: 0s\n"
#: The History card's derivation every party makes and every buyer accepts (capsulectl's own default: /4's rules,
#: plus shop purchases paid up front).
#: How long one stamp takes the hosted witness to take, at most, when it is well (measured 3 to 6 s): a second wait is
#: not started with less than this left.
STAMP_TRY_S = 6
#: How long a step that shows the party's own records waits for the witness to take the stamp it just cut: the hosted
#: witness under load took 13 to 46 s (evidencebook-skills#370), so a card or page is drawn from a stamp the witness took,
#: not from the previous one, and nobody is told to ask again.
STAMP_WAIT_S = 30
CARD_DERIVATION = "standard_history/6"
#: The one forum the demo's agreements accept: the demo adjudicator, an outside party to the deal.
FORUM = "external:ard-demo"
#: The two rows of every demo deal (the Goose reference's own, ``goose_node.ROW`` and ``DELIVERED``).
PAID, DELIVERED = gn.ROW, gn.DELIVERED
#: How long one capsule-cli ``capsulectl`` call may take: a countersign request waits up to 30 s for the service.
CORE_TIMEOUT_S = 90
#: The run's currency (evidencebook#2027). The ``ucp`` rail is the dollar run: every amount a deal carries is in US cents, and the
#: sellers' prices are their UCP catalogs'. Any other rail keeps the frozen Lightning run: BTC, where capsulectl reads an
#: ``amount_minor`` in msat (deal_rules.go msatCurrency). The ``*_msat`` names below carry the run's minor unit, whichever it is.
CURRENCY = "USD" if os.environ.get("ARD_RAIL") == "ucp" else "BTC"


def money(minor: int) -> str:
    """An amount in the run's unit for a person to read, in the viewer's words (:func:`feeds.money`): "1,500 msat" on the
    Lightning run, "$200.00" on the dollar run, where ``minor`` is cents."""
    return feeds.money(minor) if CURRENCY == "BTC" else feeds.dollars(minor)


def engine_amount(minor: int) -> tuple[str, str]:
    """``(amount, currency)`` as capsule-engine's admission input reads them for ``minor``: msat on the Lightning run as ever
    (``("1000", "msat")``), and, on the dollar run, dollars with the cents (``("200.00", "USD")``: the pack's USD tiers count
    dollars, so a price in cents must not be read as dollars)."""
    if CURRENCY == "BTC":
        return str(minor), "msat"
    return f"{minor // 100}.{minor % 100:02d}", CURRENCY


class WitnessSlow(Refused):
    """The witness took no stamp of this party's within a wait. Its words are a person's (evidencebook-skills#327): the
    last tick's output goes to the party's own log (:meth:`Party.log`), never into a chat."""


class WitnessWaiting(Refused):
    """No stamp was taken within a wait because none was sent: capsulectl holds a delivery that did not get through until
    its next try is due. Not :class:`WitnessSlow`: the witness may be answering by now (evidencebook-skills#692)."""


def _on_backoff(tick: dict) -> bool:
    """Whether a tick sent the witness nothing because the oldest delivery it holds is waiting for its next try: that one
    was tried before (``reason`` is not ``not_attempted``) and not this run (``deal tick``'s ``not_tried_this_run``).
    A tick that delivered an older one did send, and may have skipped the next only for want of time."""
    if tick.get("delivered"):
        return False
    pending = tick.get("pending") or []
    oldest = pending[0] if pending and isinstance(pending[0], dict) else {}
    return bool(oldest.get("not_tried_this_run")) and oldest.get("reason") not in (None, "not_attempted")


#: The card bundle's extension that carries its witness's receipt for its anchor (evidencebook#957).
CARD_ANCHOR_WITNESS = "x-standard-history-anchor-witness/v0"
#: Said when the card's time-stamp receipt does not check out under the witness's key.
STAMP_FAILED = "its time-stamp receipt does not check out"


def not_verified(subject: str, verdict: str) -> str:
    """Said when ``subject`` (``Your History card``, ``Aldermoss Badge Works's card``) fails verify on a verdict other than
    its time-stamp receipt (Sherlock2 on #350). INCOMPLETE is not a failed signature: capsulectl also reads it when a
    member is a refusal (capsule-cli ``composed.go``)."""
    if verdict == "INCOMPLETE":
        return (f"{subject} could not be fully checked: capsulectl deal verify reported it INCOMPLETE, because part of "
                "what it covers is withheld or missing from the file.")
    return f"{subject} does not verify: capsulectl deal verify reported it {verdict}."


def anchor_witness(out: dict) -> str:
    """The status of a History card's time-stamp, as ``verify --bundle`` reports it (evidencebook#957):
    ``reader_witnesses`` checks the witness's receipt for the card's anchor (pass; withheld when it could not be checked
    under the directory given; fail), and is absent when the card carries no receipt (""). The core ``witnesses`` row
    beside it is about the card bundle's own log, which no witness sees, so it is never read for a card."""
    return (out.get("reader_witnesses") or {}).get("status", "")


def witnessed() -> bool:
    """True unless ``ARD_WITNESS=off``: a Mac with no network can still run, its records then timed locally only."""
    return os.environ.get("ARD_WITNESS", "public") != "off"


class StampWait:
    """The stamps one wait cut, and whether the witness took any of them. A checkpoint covers every record before it,
    so any checkpoint cut during the wait that the witness took times every record sealed before the wait began; an
    older or a newer one left pending (the witness answered it with an error) does not undo that."""

    def __init__(self) -> None:
        self.first: int | None = None  # the first checkpoint this wait cut
        self.taken = False

    def add(self, tick: dict) -> bool:
        if not witnessed() or tick.get("witness") == "not_configured":
            self.taken = self.taken or tick.get("state") == "ticked"
            return self.taken
        if tick.get("state") == "ticked" and self.first is None:
            self.first = tick.get("checkpoint")
        if self.first is not None and any(d >= self.first for d in (tick.get("delivered") or [])):
            self.taken = True
        return self.taken


def refused_for_good(tick: dict) -> str:
    """What to say when the witness refused a checkpoint and capsulectl will not send it again (its pending row says
    ``permanent``): waiting or stamping again cannot help. "" for any other tick: a slow or busy witness's, and a conflict's
    (409), which says something of that one checkpoint and nothing of the next."""
    row = next((p for p in tick.get("pending") or [] if p.get("reason") == "witness_error" and p.get("permanent") is True
                and p.get("http_status") != 409), None)
    if row is None:
        return ""
    code = row.get("http_status")
    return f"{WITNESS_NAME} refuses this capsulectl's checkpoints" + (f" (HTTP {code})" if code else "") + "; trying again cannot help"


def witness_directory() -> dict:
    """The witness directory ``verify --bundle --witness-directory`` and the adjudicator take: the run's one witness,
    marked ``own_witness`` (Steven's u655: a page draws no "not listed as independent" line for a witness the reader's
    directory marks as its own; capsule-viewer#513, evidencebook ``deal_witnessed_row.go``). Both are the reader's own:
    the hosted one is Action State's, and the local test witness is run by the operator who runs every party here.
    ``independent_of`` stays unset: that list names party keys, a different claim (#479)."""
    return {"witnesses": [{"name": WITNESS_NAME, "endpoint": witness_url(), "key_ids": [witness_key()],
                           "own_witness": True}]}


def _iso(at: datetime) -> str:
    return at.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def profile_exists(home: Path, name: str) -> bool:
    """Whether ``name``'s profile is made under ``home``, read without making anything: a :class:`Party` makes its folder
    and a node's temporary folder as it is built, which a refused command must not leave behind (PR 681's hand run)."""
    return (Path(home).expanduser() / name / "deal" / "signing.seed").is_file()


def _who(name: str, domain: str, profile_id: str) -> dict:
    """The other side as an intent and a check name it (``deal`` input's ``who``)."""
    return {"name": name, "domain": domain or f"{name[:12]}.invalid", **({"profile_id": profile_id} if profile_id else {})}


def _printed(done: subprocess.CompletedProcess, verb: str) -> Any:
    """The JSON a finished verb printed; a non-zero exit raises :class:`Refused` with the verb's own words."""
    text = done.stdout.decode("utf-8", "replace").strip()
    try:
        out = json.loads(text) if text else {}
    except ValueError:
        out = {}
    if done.returncode != 0:
        why = out.get("error") if isinstance(out, dict) else None
        raise Refused(why or done.stderr.decode("utf-8", "replace").strip() or f"{verb} failed")
    return out


def takes_shown_options(binary: str) -> bool:
    """Whether this ``capsulectl-deal`` takes ``deal note --shown-options`` (evidencebook#1588; no release up to v0.1.11
    has it). Asked at each approval, since a set-up run again replaces the binary in place; no answer counts as no, so a
    flag it may refuse is never put on the payment path."""
    try:
        out = subprocess.run([binary, "note", "--help"], capture_output=True, stdin=subprocess.DEVNULL, timeout=30)
    except (OSError, subprocess.SubprocessError):
        return False
    return out.returncode == 0 and b"--shown-options" in out.stdout  # bytes: help text that does not decode never raises


def takes_picker_unknown(binary: str) -> bool:
    """Whether this ``capsulectl-deal`` takes ``deal check --picker-unknown`` (released since v0.1.10): the check then
    says it has no record of the person naming a term, rather than that the agent picked it. Asked at each check, as
    :func:`takes_shown_options`; no answer counts as no."""
    try:
        out = subprocess.run([binary, "check", "--help"], capture_output=True, stdin=subprocess.DEVNULL, timeout=30)
    except (OSError, subprocess.SubprocessError):
        return False
    return out.returncode == 0 and b"--picker-unknown" in out.stdout


#: The deal verbs that write to a party's book (capsulectl-deal's Record and Ask groups): one of these is a deal step, whoever
#: took it (a payment, a late delivery, a seller's statement, a dispute), and starts the cadence's routine ticks again
#: (:attr:`Party.wrote_at`, desktop_server.Session.tick).
WRITING = frozenset({"admit", "agree", "check", "close", "decline", "dispute", "emit", "init", "note", "offer", "perform", "receive",
                     "request", "respond", "ruling", "seal", "settle", "statement", "terms-leg", "terms-result", "rules-result"})


def writes(args) -> bool:
    """Whether a deal verb call writes to the book: a :data:`WRITING` verb, except ``ruling entries`` (a read) and with
    ``report --share`` (it logs the disclosure)."""
    if not args:
        return False
    if args[0] == "report":
        return "--share" in args
    return args[0] in WRITING and not (args[0] == "ruling" and len(args) > 1 and args[1] == "entries")


class Party:
    """A party's directory under the demo home (its profile's ``HOME``)."""

    deadline: float | None = None  # a request's own end (hosted/server.py): no wait for a checkpoint passes it

    wrote_at = float("-inf")  # never (not 0.0: time.monotonic can be small just after a boot); ``time.monotonic`` of the last deal verb that wrote to this party's book (:data:`WRITING`)

    def __init__(self, home: Path, name: str) -> None:
        self.name = name
        self.dir = Path(home).expanduser() / name
        self.profile = f"ard-{name}"
        self.dir.mkdir(parents=True, exist_ok=True, mode=0o700)
        self.ctl = Ctl(self.dir, self.profile)
        self.node = gn.Node(self.dir, self.profile, "ard-demo@v2", self.ctl)
        self._lock = threading.RLock()
        #: The decision this party sealed for each deal (:meth:`admit`): a decision admits one deal only.
        self.admitted: dict[str, dict] = {}

    # -- set-up -----------------------------------------------------------------------------

    @property
    def exists(self) -> bool:
        return profile_exists(self.dir.parent, self.name)

    def create(self, holder_kind: str, key_file: str = "", neutral: bool = False, witness: bool = True) -> Party:
        """Make the profile once: keys, the store, the hosted witness unless ``ARD_WITNESS=off``, a one-minute cadence,
        and who holds the card (``person`` for a buyer, ``node`` for a shop). ``neutral`` pins capsulectl's
        ``builtin:neutral`` materiality predicate, so a check pauses only on what the predicate finds material, not on
        every attribute the agent picked: a seller's process delivers without a person at the keyboard."""
        if self.exists:
            return self
        self.dir.mkdir(parents=True, exist_ok=True, mode=0o700)
        args = ["init", "--dir", str(self.dir / "deal")]
        # ``deal init`` can name only the hosted witness (capsulectl ``DealDefaultWitness``): any other is named after it
        # only a witness this run names itself can be another one (a plain WITNESS_URL); the hosted one is deal init's
        other = witnessed() and witness and "WITNESS_URL" in globals() and (
            os.environ.get("ARD_WITNESS") == "local" or witness_url() != _hosted()[0])
        if not witnessed() or not witness or other:
            args.append("--no-witness")
        if key_file:
            args += ["--signing-key-file", key_file, "--checkpoint-key-file", key_file]
        if neutral:
            args += ["--materiality", "builtin:neutral"]
        self.run(*args)
        prof = self.dir / ".config" / "capsule" / "profiles" / f"{self.profile}.yaml"
        with open(prof, "a") as fh:
            fh.write(CADENCE)
        self.run("standard-history", "declare", "--holder-kind", holder_kind)
        if other:
            self.add_witness()
        return self

    def add_witness(self) -> None:
        """Name the run's witness (:data:`WITNESS_URL`) in a profile made without one (``create(witness=False)``, or
        :meth:`create` for a witness other than the hosted one): its next stamp, which covers
        every record before it, is the first the witness sees. Unless ``ARD_WITNESS=off``."""
        if not witnessed():
            return
        prof = self.dir / ".config" / "capsule" / "profiles" / f"{self.profile}.yaml"
        text = prof.read_text()
        url = witness_url()
        if "endpoint: " + url in text:
            return
        if "\ncheckpoint:\n" not in text:
            raise Refused(f"{self.name}: its profile has no checkpoint section to name the witness in")
        # The same two lines ``deal init`` writes when it names the witness (endpoint and the witness's key).
        prof.write_text(text.replace("\ncheckpoint:\n",
                                     f"\ncheckpoint:\n    endpoint: {url}\n    public_key: {witness_key()}\n", 1))

    def log(self, line: str) -> None:
        """Append a line to this party's own log (``<party>/agent.log``): what a chat line leaves out, such as a verb's
        raw output, for whoever looks into a failure (evidencebook-skills#327). Never raises."""
        if getattr(self, "dir", None) is None:  # a Party made without __init__ (tests) has no folder
            return
        try:
            with open(self.dir / "agent.log", "a") as fh:
                fh.write(f"{datetime.now(timezone.utc).strftime('%Y-%m-%dT%H:%M:%SZ')}  {line}\n")
        except OSError:
            pass

    def run(self, *args: str) -> Any:
        with self._lock:
            out = self.ctl.run(*args)
        self._wrote(args)  # only a verb that ran and was accepted: a refused record stays a refusal, not a deal step
        return out

    def _wrote(self, args: tuple[str, ...]) -> None:
        if writes(args):
            self.wrote_at = time.monotonic()

    def run_by(self, deadline: float, *args: str) -> Any:
        """:meth:`run` that is over by ``deadline`` (``time.monotonic``): it waits for this party's lock only until then,
        and a verb still running then is killed, so it never holds the lock past it (evidencebook-skills#1192).
        ``Ctl.run`` takes no time limit, so the call is made here, with the same binary, profile and environment."""
        late = f"capsulectl-deal {args[0]} did not finish in time"
        if not self._lock.acquire(timeout=max(0.0, deadline - time.monotonic())):
            raise Refused(late)
        try:
            if (left := deadline - time.monotonic()) <= 0:
                raise Refused(late)
            env = {**os.environ, "HOME": str(self.ctl.home), "XDG_CONFIG_HOME": str(self.ctl.home / ".config")}
            try:
                done = subprocess.run([self.ctl.binary, "--profile", self.ctl.profile, *args], env=env,
                                      capture_output=True, timeout=left, stdin=subprocess.DEVNULL, check=False)
            except FileNotFoundError:
                raise Refused(f"{self.ctl.binary} is not installed: install the capsulectl-deal plugin "
                              "(`capsulectl plugin install`) or set GOOSE_CAPSULECTL_DEAL") from None
            except subprocess.TimeoutExpired:
                raise Refused(late) from None
        finally:
            self._lock.release()
        out = _printed(done, f"capsulectl-deal {args[0]}")  # raises Refused on a refusal: no write then
        self._wrote(args)
        return out

    def core(self, *args: str, env: dict[str, str] | None = None) -> Any:
        """Run capsule-cli's own ``capsulectl`` (``CAPSULECTL``, else ``capsulectl`` on the PATH, else the one setup.sh
        installs in ``~/.local/bin``, which a person's terminal need not have on its PATH) on this party's profile, for the verbs the deal plugin does not carry (``countersign request``, ``profile update``), and return
        the JSON it prints. A refusal raises :class:`Refused` with its own words; ``env`` adds variables."""
        full = {**os.environ, "HOME": str(self.dir), "XDG_CONFIG_HOME": str(self.dir / ".config"), **(env or {})}
        binary = (os.environ.get("CAPSULECTL") or shutil.which("capsulectl", path=full.get("PATH"))
                  or shutil.which("capsulectl", path=str(Path.home() / ".local" / "bin")) or "capsulectl")
        try:
            with self._lock:
                done = subprocess.run([binary, *args], env=full, capture_output=True, timeout=CORE_TIMEOUT_S,
                                      stdin=subprocess.DEVNULL, check=False)
        except FileNotFoundError:
            raise Refused(f"{binary} is not installed: install capsulectl (the RUNBOOK's set-up) or set CAPSULECTL") from None
        except subprocess.TimeoutExpired:
            raise Refused(f"capsulectl {args[0]} did not finish in {CORE_TIMEOUT_S}s") from None
        return _printed(done, f"capsulectl {args[0]}")

    def close(self) -> None:
        self.node.close()

    @property
    def key_id(self) -> str:
        return self.node.key_id

    @property
    def checkpoint_key_id(self) -> str:
        return self.node.checkpoint_key_id

    @property
    def seed_file(self) -> Path:
        """The record key's seed file (64 hex)."""
        return self.dir / "deal" / "signing.seed"

    def tmp(self, name: str) -> str:
        """A new path under the party's own scratch folder for a file a verb writes."""
        d = self.dir / "tmp"
        d.mkdir(exist_ok=True, mode=0o700)
        return str(d / f"{uuid.uuid4().hex[:12]}-{name}")

    def write(self, name: str, content: Any) -> str:
        path = self.tmp(name)
        Path(path).write_text(content if isinstance(content, str) else json.dumps(content))
        return path

    # -- the node book ------------------------------------------------------------------------

    def note(self, record_type: str, statement: dict, **kw: Any) -> dict:
        with self._lock:
            return self.node.note(record_type, statement, **kw)

    def notes(self, record_type: str = "") -> list[dict]:
        with self._lock:
            return self.node.notes(record_type)

    # -- the cadence and the card -------------------------------------------------------------

    def tick(self, deadline: float | None = None) -> dict:
        """The cadence's poll: a checkpoint when one is due (a minute after the last), else nothing new. ``deadline``
        (``time.monotonic``): over by then, through :meth:`run_by`, so a slow tick never holds the party's lock past it
        (a buyer's loop must not stall her payment or report)."""
        began = time.monotonic()
        return self._fed(self.run("tick") if deadline is None else self.run_by(deadline, "tick"), "routine", began)

    def stamp(self, kind: str = "deal") -> dict:
        """A checkpoint now, whatever the cadence (``deal tick --now``). For setup and seeding only, before any purchase:
        a deal's step waits for the schedule (:meth:`wait_checkpoint`)."""
        return self._fed(self.run("tick", "--now"), kind)

    def _fed(self, tick: dict, kind: str, began: float | None = None) -> dict:
        """A tick, also written to the witness's screen (:func:`feeds.stamp`). A checkpoint it cut is remembered with
        when the tick ``began``, for a wait in another thread."""
        if began is not None and tick.get("state") == "ticked":
            self._cut = (began, tick)
        if tick.get("delivered"):  # a later poll delivers an earlier checkpoint too, whichever thread ran it
            self._delivered = max(self.__dict__.get("_delivered", 0), *tick["delivered"])
        feeds.stamp(self.dir.parent, self.name, WITNESS_NAME, tick, kind, CADENCE_INTERVAL)
        return tick

    def wait_checkpoint(self, seconds: float = 30, say=None, witness: bool = True,
                        until: float | None = None) -> dict:
        """Wait for the schedule's next checkpoint, one the witness takes (:class:`StampWait`): the cadence's own poll
        (:meth:`tick`), never an on-demand stamp. It covers every record sealed before the wait began, whichever thread's
        poll cut it. The wait is at most ``seconds`` past one cadence interval. With ``witness`` False it ends at the
        checkpoint itself, which is all a report needs. ``until`` (``time.monotonic``) is a caller's own bound: the wait and
        its polls end by then. A party whose ``stopping`` event is set waits no longer."""
        start = time.monotonic()
        stop = start + CADENCE_S + seconds if until is None else until
        wait, sent, seen, stopping = StampWait(), False, None, self.__dict__.get("stopping")
        if (limit := getattr(self, "deadline", None)) is not None:  # a request's own end (hosted/server.py)
            stop = until = min(stop, limit)
        if until is not None and start >= until:  # no time left: no poll, no pause
            raise WitnessWaiting(f"no time was left to wait for {WITNESS_NAME}'s stamp")
        while True:
            if stopping is not None and stopping.is_set():
                raise Refused("the window is closing, so no checkpoint was waited for")
            try:
                t, failed = self.tick() if until is None else self.tick(until), None
            except Refused as exc:
                t, failed = {"error": str(exc)}, exc
            cut = self.__dict__.get("_cut")
            if cut and cut[0] >= start and cut is not seen:  # cut by another thread's poll since this wait began
                seen = cut
                if wait.add(cut[1]) or not witness:
                    return cut[1]
            if wait.add(t) or (not witness and t.get("state") == "ticked"):
                return t
            if wait.first is not None and self.__dict__.get("_delivered", 0) >= wait.first:
                return t
            sent = sent or (wait.first is not None and not _on_backoff(t))
            if say:
                say("waiting for your next scheduled checkpoint, at most a minute")
                say = None
            pause = max(0.0, min(1.0, stop - time.monotonic()))
            if stopping is None:
                time.sleep(pause)
            else:
                stopping.wait(pause)
            if time.monotonic() >= stop:
                self.log(f"no stamp taken in {int(stop - start)} s; last tick: {json.dumps(t)}")
                if failed is not None and wait.first is None:  # no checkpoint was cut: this party's own failure
                    raise failed
                if not sent:
                    raise WitnessWaiting(f"the stamp waits for its next try: nothing was sent to {WITNESS_NAME} "
                                         f"in {int(stop - start)} s")
                raise WitnessSlow(f"{WITNESS_NAME} took no stamp within {int(stop - start)} s")

    def card_bundle(self, shared: bool) -> Path:
        """The party's :data:`CARD_DERIVATION` card as a bundle, as of its newest checkpoint: the shared copy (the card,
        its policy and its anchor) or its own copy (with the deal entries it counts)."""
        out = self.tmp("card-shared.json" if shared else "card.json")
        self.run("standard-history", "card", "--derivation", CARD_DERIVATION, "--out", out,
                 *(["--shared"] if shared else []))
        return Path(out)

    # -- deals --------------------------------------------------------------------------------

    def offer(self, to_key: str, item: str, price_msat: int, pack_digest: str, adjudicator: dict,
              terms_pack: dict[str, str], due_s: int = 86400, window_s: int = 7 * 86400) -> dict:
        """As the buyer: the offer to ``to_key``, naming the adjudicator, the forum and (unless ``ARD_WITNESS=off``) the
        hosted witness, written to a file for the seller to keep with ``deal receive``. The two rows are the Goose
        reference's: the buyer owes the price, the seller owes delivery, both due ``due_s`` after now, contested up to
        ``window_s`` after now. ``terms_pack`` names the seller's deal
        terms pack (``cast.terms_pack_ref``), in the delivery row's ``owed``: both agreements are signed over the rows."""
        now = datetime.now(timezone.utc)
        due, end = _iso(now + timedelta(seconds=due_s)), _iso(now + timedelta(seconds=window_s))
        members = {
            "role": "buyer", "to": to_key, "terms": {"item": item, "price_minor": price_msat, "currency": CURRENCY},
            "pack_digest": pack_digest,
            "agree_by": _iso(now + timedelta(days=2)),
            "terms_rows": {"rows": [
                {"id": PAID, "owed_by": "buyer", "owed": {"amount_minor": price_msat, "currency": CURRENCY},
                 "recomputed": True, "due": {"at": due}, "window_end": {"at": end}},
                {"id": DELIVERED, "owed_by": "seller", "owed": terms_pack, "due": {"at": due}, "window_end": {"at": end}}],
                "named": {}},
            "adjudicator": adjudicator, "forums": [FORUM],
            "witnesses": [{"key_id": witness_key(), "url": witness_url()}] if witnessed() else [],
        }
        out = self.tmp("offer.json")
        done = self.run("offer", "--input", self.write("offer-in.json", members), "--out", out)
        return {"deal_id": done["deal_id"], "offer": done["offer"], "file": out}

    def receive(self, file: str | Path, out: str = "") -> dict:
        return self.run("receive", str(file), *(["--out", out] if out else []))

    def admit(self, deal_id: str, decision: dict) -> str:
        """Seal capsule-engine's admitting decision for the deal (``deal admit``). A retry that decided again finds the deal
        already decided, and ``deal agree`` uses that decision; every other refusal is raised, a decision another deal used
        among them (evidencebook#2589)."""
        try:
            sealed = self.run("admit", "--deal", deal_id, "--input", self.write("admit.json", decision))["admit"]
        except Refused as exc:
            if "already has an admission decision" not in str(exc):
                raise
            return ""
        self.admitted[deal_id] = decision
        return sealed

    def used_elsewhere(self, decision: dict, deal_id: str = "") -> bool:
        """Whether ``decision`` was already sealed for a deal other than ``deal_id``."""
        return any(d == decision for other, d in self.admitted.items() if other != deal_id)

    def intent(self, deal_id: str, words: str, kind: str, allowed: list[str], limit_msat: int | None,
               who: str, refundable: bool = False, rail: str = "lightning", domain: str = "", profile_id: str = "",
               asked: dict | None = None) -> str:
        """Seal what the person asked for this deal (``deal note --kind intent``). ``asked`` is what they named, as the
        check's terms carry it (``item``, ``conditions``): the check then counts those as theirs, not the agent's picks."""
        said: dict = {"verbatim": words, "allowed": allowed}
        if asked:
            said["asked"] = asked
        if limit_msat is not None:
            said["max_total_minor"] = limit_msat
        opening = {"type": kind, "who": _who(who, domain, profile_id),
                   "recourse": {"rail": rail, "refundable": refundable}}
        try:
            done = self.run("note", "--deal", deal_id, "--kind", "intent", "--input", self.write("intent.json", said),
                            "--opening", self.write("opening.json", opening))["intent"]
            self._record_terms(deal_id, rail=rail, refundable=refundable,
                               payee={k: v for k, v in (("domain", domain), ("profile_id", profile_id)) if v})
            return done
        except Refused as exc:
            if "already open" not in str(exc):
                raise
            return ""

    def picked(self, deal_id: str, words: str, item: str) -> str:
        """Seal the person's own pick after the opening intent (``deal note --kind intent``, evidencebook purchase.md,
        "The user picked from options"): ``words`` are theirs, and ``item`` is written exactly as the check's
        ``terms.item``, so capsulectl counts it as theirs, never as the agent's pick. Their limit and actions stay as
        the opening sealed them."""
        said = {"verbatim": words, "asked": {"item": item}}
        return self.run("note", "--deal", deal_id, "--kind", "intent", "--input", self.write("picked.json", said))["capsule_id"]

    def agree(self, offer_digest: str, intent: str = "") -> dict:
        out = self.tmp("agree.json")
        done = self.run("agree", offer_digest, *(["--intent", intent] if intent else []), "--out", out)
        return {**done, "file": out}

    def check(self, deal_id: str, action: str, item: str, price_msat: int, who: str, extra: dict | None = None,
              rail: str = "lightning", domain: str = "", profile_id: str = "", refundable: bool = False,
              picker_unknown: bool = False, remember: bool = True) -> dict:
        """The final review of an act (``deal check``): ``proceed``, or a pause with the card the person must see.
        ``refundable`` as the deal was agreed: a scenario B deal with return days is (evidencebook#1818).
        ``picker_unknown``: a term the person did not name was set by the other side, not picked by this agent, so the
        check says only that there is no record of the person naming it (``--picker-unknown``, where it is taken)."""
        body = {"action": action, "terms": {"item": item, "price_minor": price_msat, "currency": CURRENCY},
                "who": _who(who, domain, profile_id), "recourse": {"rail": rail, "refundable": refundable},
                **(extra or {})}
        flags = ["--picker-unknown"] if picker_unknown and takes_picker_unknown(self.ctl.binary) else []
        done = self.run("check", "--deal", deal_id, "--input", self.write("check.json", body), *flags)
        if remember:
            terms = {"item": item, "price": price_msat, "rail": rail, "refundable": refundable}
            if done.get("verdict") == "pass":
                self._record_terms(deal_id, payee={k: v for k, v in (("domain", domain), ("profile_id", profile_id)) if v},
                                   **terms)
            else:  # a held check says nothing about the deal until the person approves it (approve)
                self._record_terms(deal_id, held={done["check_id"]: terms})
        return done

    def _terms_file(self, deal_id: str) -> Path:
        return self.dir / f"terms-{deal_id}.json"

    def _held_terms(self, deal_id: str) -> dict:
        """The terms kept so far: none when none were noted, or when an earlier version's stopped run left the file cut off."""
        try:
            return json.loads(self._terms_file(deal_id).read_text())
        except (FileNotFoundError, ValueError):
            return {}

    def recourse_of(self, deal_id: str) -> dict:
        """The rail and the way back this party's opening sealed for the deal, for its later checks; empty when it noted none."""
        held = self._held_terms(deal_id)
        return {k: held[k] for k in ("rail", "refundable") if k in held}

    def _record_terms(self, deal_id: str, **terms: Any) -> None:
        if not hasattr(self, "dir"):  # no folder of its own, so no later return to check
            return
        path = self._terms_file(deal_id)
        held = self._held_terms(deal_id)
        import wire  # it imports this module

        wire.write_atomic(path, json.dumps({**held, **terms}).encode())  # a run stopped in the middle leaves the old file

    def ordered(self, deal_id: str, item: str) -> None:
        """Keep the item of a dollar order, which its checkout checked, not :meth:`check`: a return is of this item."""
        self._record_terms(deal_id, item=item)

    def deal_terms(self, deal_id: str) -> dict:
        """What this side last said the deal is on (its intent, then its checks): the rail and refundability, and after
        a check the item and price. A return is checked against them, so its check reports no change to them (#3175)."""
        try:
            return json.loads(self._terms_file(deal_id).read_text())
        except FileNotFoundError:
            raise Refused("Nothing was returned. This side has no record of the deal's terms") from None

    def approve(self, deal_id: str, check: dict, choice: str, said: str, shown: dict[str, str] | None = None) -> dict:
        """The person's answer to a check that paused, sealed with the card they were shown and, when this capsulectl
        takes them, the labels of the buttons they were shown (``shown``, option id to label: evidencebook#1569)."""
        args = ["note", "--deal", deal_id, "--kind", "approval", "--check", check["check_id"], "--choice", choice,
                "--said", said, "--shown-card", self.write("card.txt", check["card"])]
        if shown and takes_shown_options(self.ctl.binary):
            args += ["--shown-options", json.dumps(shown)]
        sealed = self.run(*args)
        if choice == "proceed" and hasattr(self, "dir") and self._terms_file(deal_id).is_file():
            held = json.loads(self._terms_file(deal_id).read_text()).get("held", {}).get(check["check_id"])
            if held:
                self._record_terms(deal_id, **held)
        return sealed

    def sending(self, deal_id: str, check_id: str, rail: str = "") -> None:
        """Count the buyer's payment as in flight (``deal settle --sent``) before any money moves: capsulectl checks it
        against the rules again here (a payment since the check may have used up the limit), and a refusal sends
        nothing. Running it again for a payment already counted is not a refusal.

        On the fake rail (``rail`` "simulated") a capsulectl that takes no Lightning reference on a check whose card said
        no money moves (evidencebook#1864) gets the same reference as ``acp.order_id``; a released one that takes it
        seals what it always did. A real rail never does this: its refusal stands."""
        try:
            self._send(deal_id, check_id, "ln.payment_hash")
        except Refused as exc:
            if rail != "simulated" or "is for a simulated payment" not in str(exc):
                raise
            self._send(deal_id, check_id, "acp.order_id")

    def _send(self, deal_id: str, check_id: str, ref_type: str) -> None:
        try:
            self.run("settle", "--deal", deal_id, "--sent", "--check", check_id, "--payment-ref-type", ref_type)
        except Refused as exc:
            if not any(w in str(exc) for w in ("in flight", "is used")):
                raise

    def payment_failed(self, deal_id: str, check_id: str, rail: str = "") -> None:
        """Close a payment counted as sent that the rail says failed (``deal settle --status failed``): no spend is
        counted for it, and the approval it used stays used."""
        self.run("settle", "--deal", deal_id, "--check", check_id, "--status", "failed", *rail_args(rail, getattr(getattr(self, "ctl", None), "binary", "")),
                 "--out", self.tmp("failed-leg.json"))

    def pay_leg(self, deal_id: str, check_id: str, rail: str = "") -> str:
        """The buyer's payment: counted as in flight (:meth:`sending`, a no-op once done), then the payer leg settled,
        written for the seller. The payment reference is the one the check bound."""
        self.sending(deal_id, check_id, rail)
        out = self.tmp("payer-leg.json")
        self.run("settle", "--deal", deal_id, "--check", check_id, "--status", "settled", *rail_args(rail, getattr(getattr(self, "ctl", None), "binary", "")), "--out", out)
        return out

    def received_leg(self, deal_id: str, amount_msat: int, payment_ref: str, rail: str = "",
                     ref_type: str = "ln.payment_hash") -> str:
        """The seller's payee leg. ``ref_type`` is the payer leg's (:func:`payment_ref_type`): the two legs join only
        when they name the payment the same way."""
        out = self.tmp("payee-leg.json")
        self.run("settle", "--deal", deal_id, "--received", str(amount_msat), "--receive-fee", "0", "--status", "settled",
                 "--payment-ref-type", ref_type, "--payment-ref", payment_ref, *rail_args(rail, getattr(getattr(self, "ctl", None), "binary", "")), "--out", out)
        return out

    def perform(self, deal_id: str, check_id: str, observed: str, statements: dict[str, str] | None = None) -> str:
        """Seal the delivery (``deal perform``) with its own words (``observed``) and, when given, this party's own
        statements on rows (``row: value``) in the same record."""
        out = self.tmp("act.json")
        args = ["perform", "--deal", deal_id, "--act", "delivered", "--check", check_id, "--observed", observed]
        for row, value in sorted((statements or {}).items()):
            args += ["--statement", f"{row}={value}"]
        self.run(*args, "--out", out)
        return out

    def _refuse_changed_return(self, deal_id: str, item: str, who: str, said: str, payee: dict | None, terms: dict,
                               price: int | None) -> None:
        """A return of another item or to another shop: what changed is the check's to say, and no yes is taken."""
        price = terms.get("price") if price is None else price
        if price is None or "rail" not in terms:
            raise Refused("Nothing was returned. This side has no record of the deal's price")
        check = self.check(deal_id, "commit", item, price, who, rail=terms["rail"], refundable=terms["refundable"],
                           remember=False, **(payee or {}))
        if not check.get("proceed") and not any(o["id"] == "proceed" for o in check.get("options") or []):
            self.approve(deal_id, check, "proceed", said)  # the check offers only Hold: its refusal, in its words
        what = "; ".join(d.get("text", "") for d in check.get("differences") or []) or "the item or the shop"
        raise Refused("Nothing was returned. A return goes to the deal's own shop, for its own item, and this demo "
                      "cannot take a yes for anything else. What changed: " + what.rstrip("."))

    def perform_return(self, deal_id: str, act: str, item: str, who: str, said: str = "", answers: str = "",
                       payee: dict | None = None, price: int | None = None) -> tuple[str, str]:
        """Seal a return act on the deal (``deal perform --act``: ``return_used`` or ``return_unused`` by the buyer,
        ``return_received_used`` or ``return_received_unused`` by the seller; spec/standard-history-v0.md §15). No
        check is asked for (x-deal-v1 PROFILE §8): a buyer's return rests on ``said``, the person's own words naming
        the condition, sealed here as their message first; a seller's receipt states what the shop found and rests on
        nothing. A return that is not of the deal's own item, or not to the shop the deal was paid to
        (evidencebook#3066), is refused and nothing is sealed. The second side passes ``answers``, the first record's
        id, which pairs the two on card. Returns (the record's file, its id)."""
        if not act.startswith("return_received_"):
            if not said.strip():
                raise Refused("Nothing was returned. A return needs the person's own words, saying used or unused")
            terms = self.deal_terms(deal_id)
            if item != terms.get("item") or (payee or {}) != terms.get("payee", {}):
                self._refuse_changed_return(deal_id, item, who, said, payee, terms, price)
            time.sleep(1)  # records carry whole seconds: the words must be sealed in a later one than the agreement
            self.run("note", "--deal", deal_id, "--kind", "message", "--input",
                     self.write("return-words.json", {"from": "user", "text": said}))
        out = self.tmp("return.json")
        args = ["perform", "--deal", deal_id, "--act", act, "--observed", act, "--out", out]
        if answers:
            args += ["--answers", answers]
        done = self.run(*args)
        return out, done["record_id"]

    def statement(self, deal_id: str, rows: dict[str, str]) -> str:
        out = self.tmp("statement.json")
        args = ["statement", "--deal", deal_id, "--out", out]
        for row, value in sorted(rows.items()):
            args += ["--statement", f"{row}={value}"]
        self.run(*args)
        return out

    def dispute(self, deal_id: str, row: str) -> dict:
        out = self.tmp("dispute.json")
        done = self.run("dispute", "--deal", deal_id, "--row", row, "--out", out)
        return {**done, "file": out}

    def ruling_args(self, deal_id: str) -> list[str]:
        """``--ruling FILE --binding FILE`` for a deal whose ruling file and controller-binding record this party holds
        (the adjudicator sends both, :meth:`adjudicator.Adjudicator._send_binding`): the file as the adjudicator last wrote
        it, with the witness's receipt once it came, since a binding is judged at the time a witness stamped the ruling.
        capsulectl then writes ``ruling.independence`` on the ruled row; with no binding nothing is added, so the report
        never says a ruling is independent."""
        import wire  # imports Refused from here, so not at the top
        ruling, binding = (wire.path(self.dir.parent, self.name, deal_id, k) for k in ("ruling", "binding"))
        if ruling.is_file() and binding.is_file():
            return ["--ruling", str(ruling), "--binding", str(binding)]
        return []

    def report(self, deal_id: str) -> dict:
        """The deal's report as it stands (``deal report --read-only``): each row's status, read from capsulectl."""
        return self.run("report", "--deal", deal_id, "--read-only", *self.ruling_args(deal_id))

    def bundle(self, deal_id: str, share: str = "keep", to: str = "", wait: float = 0, say=None,
               withheld: bool = False) -> Path:
        """The deal's report as an Evidence Bundle: the party's own copy (``keep``), or a copy shared with the
        ``adjudicator`` or the ``counterparty`` (put on record first). A report rests on a checkpoint, so with ``wait``
        it waits for the tick that covers the deal."""
        stop = time.monotonic() + wait
        while True:
            out = self.tmp("withheld-copy.json" if withheld else f"{share}-copy.json")
            args = ["report", "--deal", deal_id, "--bundle", out, *(["--withheld"] if withheld else []),
                    *(self.ruling_args(deal_id) if share == "keep" and not withheld else [])]
            if share != "keep":
                args += ["--share", share, "--to", to or share]
            try:
                self.run(*args)
                return Path(out)
            except Refused as exc:
                if "after its last checkpoint" not in str(exc) or time.monotonic() >= stop:
                    raise
            try:
                self.wait_checkpoint(max(stop - time.monotonic(), 1), say)
            except (WitnessSlow, WitnessWaiting):
                # the stamp was cut, and a report needs only that checkpoint, not the witness's receipt of it (a proof
                # sent later carries the receipt, adjudicator.send_proof_once_witnessed): the report is tried once more
                stop = time.monotonic()
            say = None

    def countersign(self, deal_id: str, service: dict[str, str], wait: float = 30, say=None) -> dict:
        """The countersign upgrade on this party's own book for one deal (capsulectl ``skills/deal/ASSURANCE.md``,
        "Switch a deal to countersign"): the withheld copy a countersigner is shown (waiting, as :meth:`bundle` does,
        for a checkpoint that covers the deal), ``capsulectl countersign request`` to the countersigner ``service``
        names (:func:`countersigner.env`), the only step that sends anything, then ``deal countersign``, which verifies
        it and keeps it with the deal. Returns the report's ``countersign``: capsulectl's stamp from the stored
        countersignature, never one computed here."""
        copy = self.bundle(deal_id, wait=wait, say=say, withheld=True)
        self.core("--profile", self.profile, "countersign", "request", "--service", service["ARD_COUNTERSIGN_URL"],
                  "--window", deal_id, "--bundle", str(copy), env={"SSL_CERT_FILE": service["SSL_CERT_FILE"]})
        self.run("countersign", "--deal", deal_id, "--bundle", str(copy))
        stamp = self.countersigned(deal_id)
        feeds.countersigned(self.dir.parent, self.name, deal_id, stamp)  # the countersigner's testbed screen
        return stamp

    def countersigned(self, deal_id: str) -> dict:
        """The deal's countersign stamp as capsulectl's report states it (``deal report --read-only``,
        ``countersign``: from the stored countersignatures, resolved against the profile's directory)."""
        return self.report(deal_id).get("countersign") or {}

    def proof(self, deal_id: str, copy: Path) -> Path:
        """The file of the stamp proof and witness receipts behind a copy, for the adjudicator's entry check."""
        out = self.tmp("proof.json")
        self.run("checkpoint", "proof", "--deal", deal_id, "--copy", str(copy), "--out", out)
        return Path(out)

    def deals(self) -> list[dict]:
        return self.run("list", "--json")

    def verify(self, bundle: Path, proof: Path | None = None, report_on_fail: bool = False) -> dict:
        """``capsulectl verify --bundle`` on a file, with the hosted witness's directory so its receipts are checked. With
        ``proof`` (``deal checkpoint proof`` of that same copy), its x-deal-v1 entry also says the book's witness time,
        ``witnessed: {status, witness, at}``, as ``deal report --html`` draws it (evidencebook ``deal_v1_witnessed.go``).
        With ``report_on_fail``, a verdict other than VALID returns verify's report (it prints it, then exits non-zero:
        capsule-cli ``verify_bundle.go``), so the caller can say which check failed (#350); any other failure raises."""
        args = ["verify", "--bundle", str(bundle)]
        if witnessed():
            args += ["--witness-directory", self.write("witnesses.json", witness_directory())]
            if proof is not None:
                args += ["--stamp-proof", str(proof)]
        if not report_on_fail:
            return self.run(*args)
        with self._lock:
            return verify_report(self.ctl, args)


_SETTLE_TAKES_RAIL: dict[str, bool] = {}


def return_record(doc: dict) -> dict:
    """What a sealed return record says of itself, read from its own bytes and never from a wrapper around it: ``act``,
    ``deal_id``, ``record_id`` and ``answers`` (the first record's id on the second side's record, else "")."""
    try:
        rec = doc["record"]
        body, deal = rec["payload"]["body"], rec["payload"]["x-deal-v1"]
        return {"act": body["act"], "deal_id": deal["deal_id"], "record_id": rec["record"]["capsule_id"],
                "answers": body.get("answers", "")}
    except (KeyError, TypeError):
        raise Refused("this is not a sealed return record") from None


def payment_ref_type(leg: str | Path) -> str:
    """The reference type of the sealed payer leg file ``leg``; ``ln.payment_hash`` when it states none. A file that
    cannot be read raises, so the payee leg is not sealed under a guess and the step is tried again."""
    todo = [json.loads(Path(leg).read_text())]
    while todo:
        o = todo.pop()
        if isinstance(o, dict):
            ref = o.get("payment_ref")
            if isinstance(ref, dict) and isinstance(ref.get("type"), str):
                return ref["type"]
            todo.extend(o.values())
        elif isinstance(o, list):
            todo.extend(o)
    return "ln.payment_hash"


def settle_takes_rail(binary: str) -> bool:
    """Whether this ``capsulectl-deal`` knows ``settle --rail`` (evidencebook#1185, in main, not in the v0.1.3 release). The demo runs on
    either: against the release (a guest's install, the hosted seller image) it leaves the flag out and the record says nothing about the
    rail, as before; asking once per binary. When the binary cannot be asked, assume it does and let the call say what is wrong."""
    if binary not in _SETTLE_TAKES_RAIL:
        try:
            out = subprocess.run([binary, "settle", "--help"], capture_output=True, text=True, timeout=30)
            _SETTLE_TAKES_RAIL[binary] = "--rail" in (out.stdout + out.stderr)
        except (OSError, subprocess.SubprocessError):
            return True
    return _SETTLE_TAKES_RAIL[binary]


def rail_args(rail: str, binary: str = "") -> list[str]:
    """``--rail TOKEN`` for a ``deal settle --status`` call (evidencebook#1185): the rail from the run's own setting
    (``simulated`` on the test rail, a real rail's id otherwise), sealed on the settle record. Empty when the run does not
    know it: the record then says nothing about the rail. Never worked out from a hash, forum or domain, and never given
    with ``--sent``, which seals no record. With ``binary``, empty too when that capsulectl-deal has no such flag (the release)."""
    if binary and not settle_takes_rail(binary):
        return []
    return ["--rail", rail] if rail else []


def verify_report(c: Ctl, args: list[str]) -> dict:
    """``Ctl.run`` for ``verify``, keeping the report verify prints before a non-zero verdict exit (``Ctl.run`` drops it
    and raises). A failure with no report (no such file, a bundle verify cannot read) raises :class:`Refused`."""
    env = {**os.environ, "HOME": str(c.home), "XDG_CONFIG_HOME": str(c.home / ".config")}
    try:
        done = subprocess.run([c.binary, "--profile", c.profile, *args], env=env, capture_output=True,
                              timeout=ctl_mod.TIMEOUT, check=False)
    except FileNotFoundError:
        raise Refused(f"{c.binary} is not installed") from None
    except subprocess.TimeoutExpired:
        raise Refused(f"capsulectl-deal {args[0]} did not finish in {ctl_mod.TIMEOUT}s") from None
    try:
        out = json.loads(done.stdout.decode("utf-8", "replace").strip() or "{}")
    except ValueError:
        out = {}
    if done.returncode == 0 or (isinstance(out, dict) and out.get("verdict")):
        return out
    why = out.get("error") if isinstance(out, dict) else None
    raise Refused(why or done.stderr.decode("utf-8", "replace").strip() or f"capsulectl-deal {args[0]} failed")


def decide(pack: Path, inputs: dict, admit_refs: dict | None = None) -> dict:
    """``capsule-engine admission evaluate`` on ``inputs`` under ``pack``; with ``admit_refs`` the output carries the
    x-deal-v1 admit body ``deal admit`` seals."""
    files = []
    try:
        d = tempfile.mkdtemp(prefix="ard-engine-")
        files.append(d)
        inp = Path(d) / "input.json"
        inp.write_text(json.dumps(inputs))
        args = ["admission", "evaluate", "--pack", str(pack), "--input", str(inp)]
        if admit_refs is not None:
            refs = Path(d) / "refs.json"
            refs.write_text(json.dumps(admit_refs))
            args += ["--admit", str(refs)]
        return gn.engine(*args)
    finally:
        for f in files:
            shutil.rmtree(f, ignore_errors=True)


def empty_refs() -> dict:
    """The ``--admit`` refs of a decision made on no card and no asks (the digest of the empty document)."""
    return {"asks": [], "answers": [], "card_digest": hashlib.sha256(b"{}").hexdigest()}
