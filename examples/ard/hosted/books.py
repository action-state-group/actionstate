# SPDX-License-Identifier: Apache-2.0
"""One request at one guest's book (DESIGN.md 3): the lock, the load, the work, the snapshot, then the answer.

``BookProvider`` is the seam between the two designs Sherlock2 ruled on: ``shared`` (default, the one ``server.py`` serves) gives every guest the seller's one book,
``fork`` gives each guest their own; it is kept for the tests of that design. Both run the same request path, so the limits, the snapshot and the
round are written once. Nothing leaves a request before its state is committed to the bucket, and nothing runs after the
response (Cloud Run gives a container no CPU then)."""
from __future__ import annotations

import hashlib
import os
import re
import threading
import time
from dataclasses import dataclass, field
from pathlib import Path
from typing import Callable, Protocol, TypeVar

import state

T = TypeVar("T")
LOCK_WAIT_S = 15  # under the buyer's 20 s call timeout, so a busy answer arrives instead of a timeout
#: The deadline of the request whose thread is building an agent, for the agent's wait for a checkpoint.
building = threading.local()
REQUEST_S = 100  # one deadline for the whole request (lock, load, work, round, commit); the HTTP timeout is 120 s
ROUND_JOIN_S = 100
MAX_LOADED = 20
#: A book's snapshot may not exceed this many bytes (the container's disk is memory; set from the measured seed, DESIGN.md 7b)
MAX_BOOK_BYTES = 48 << 20
PACKING = threading.BoundedSemaphore(2)  # snapshots built at once: each holds a whole tar in memory
EVICT_IDLE_S = 300
TMP_MAX_AGE_S = 600


#: One book home's "save the book to the bucket now", set by the request that holds its lock (evidencebook#1765).
_SAVES: dict[str, Callable[[], None]] = {}


def save_now(home: Path) -> None:
    """Snapshot the book under ``home`` to the bucket, if it changed. The hosted seller calls this between cutting a
    checkpoint and sending it to the witness, so a book restored to any snapshot holds every checkpoint the witness may
    have. Raises what a commit raises; nothing is then sent."""
    save = _SAVES.get(str(home))
    if save is not None:
        save()


class Busy(Exception):
    """Nothing wrong: try again soon (the buyer retries ``REFUSED: busy``)."""


class NoBook(Exception):
    """This key has no book and the call does not make one."""


class Unavailable(Exception):
    """Another instance wrote the book first: this instance reloads and answers 503; nothing was acknowledged."""


class CommitFailed(Unavailable):
    """The book could not be written to the bucket (not a lost race): what is on this instance is kept, and committed by the next
    request. Throwing it away would put the book behind the witness for good if it holds a stamp (409 for every guest)."""


class StampRefused(Unavailable):
    """The witness refused a checkpoint as not continuing the chain it holds (HTTP 409): this book has forked from the witness's chain
    (two instances stamped, or a book restored behind it). Nothing is acknowledged: the request answers 503 and the instance reloads
    the book the bucket holds, rather than succeed without a receipt and promise a card line that cannot come. The bucket holds what the
    round saved before it sent (:func:`save_now`, evidencebook#1765): those records stay, and a retry finds their marks."""


class _Report(Exception):
    """Carries what ``serve``'s ``then`` found out of the lock and the failure handling below it: the book is committed, nothing is
    reloaded because of it."""

    def __init__(self, exc: BaseException):
        self.exc = exc


class Wedge(Unavailable):
    """An operation outlived the request's deadline: the instance stops (the next one restores from the bucket)."""


class Agent(Protocol):
    def round(self) -> None: ...
    def close(self) -> None: ...


@dataclass
class Loaded:
    """A book registered on this instance. ``agent`` is None until the request that holds its lock has loaded it; ``pins``
    counts the requests that hold or wait for it (eviction never takes a pinned book)."""
    book: state.Book
    agent: Agent | None = None
    lock: threading.Lock = field(default_factory=threading.Lock)
    used: float = 0.0
    pins: int = 0
    dirty: bool = False  # the last commit failed (not a lost race): the book on this instance is ahead of the bucket


def fingerprint(home: Path, rels: list[str]) -> str:
    """What the book's files are now: any write, in any of them, changes it (a snapshot is taken only then)."""
    h = hashlib.sha256()
    for rel in rels:
        root = home / rel
        for f in sorted([root] if root.is_file() else root.rglob("*") if root.is_dir() else []):
            if f.is_file() and "tmp" not in f.relative_to(home).parts:
                st = f.stat()
                h.update(f"{f.relative_to(home)}:{st.st_size}:{st.st_mtime_ns}\n".encode())
    return h.hexdigest()


#: What ``Party.card_bundle`` writes at each publication (``<12 hex>-card-shared.json``, ``<12 hex>-card.json``): the only
#: files in ``tmp/`` that nothing refers to later. Every other file there is a verb's output that a step marker names.
DISPOSABLE = re.compile(r"[0-9a-f]{12}-card(-shared)?\.json")


def clean_tmp(home: Path, rels: list[str], now: float | None = None) -> None:
    """Delete disposable card bundles in each party's ``tmp/`` older than :data:`TMP_MAX_AGE_S`, so polling cannot grow a
    book (a bundle is made at each publication). Nothing else in ``tmp/`` is touched: the step markers point at it."""
    now = time.time() if now is None else now
    for rel in rels:
        t = home / rel / "tmp"
        if t.is_dir():
            for f in t.iterdir():
                if f.is_file() and DISPOSABLE.fullmatch(f.name) and now - f.stat().st_mtime > TMP_MAX_AGE_S:
                    f.unlink(missing_ok=True)


class BookProvider:
    """Which book a signing key reaches: its own (``mode="fork"``) or the seller's one (``mode="shared"``)."""

    def __init__(self, store: state.ObjectStore, seller: str, root: Path, make_agent: Callable[[Path], Agent],
                 mode: str = "shared", clock: Callable[[], float] = time.monotonic,
                 new_book_allowed: Callable[[str], bool] = lambda _addr: True,
                 new_book_refund: Callable[[str], None] = lambda _addr: None,
                 on_wedged: Callable[[], None] = lambda: threading.Timer(1.0, os._exit, (3,)).start()):
        if mode not in ("fork", "shared"):
            raise ValueError(f"ARD_HOSTED_BOOK is fork or shared, not {mode!r}")
        self.store, self.seller, self.root, self.make_agent, self.mode = store, seller, Path(root), make_agent, mode
        self.clock, self.new_book_allowed, self.new_book_refund, self.on_wedged = clock, new_book_allowed, new_book_refund, on_wedged
        self._loaded: dict[str, Loaded] = {}
        self._mu = threading.Lock()
        self.wedged = False
        #: Bytes a book must keep free of every ordinary commit (home -> bytes), or None: work the book has promised to finish later (the
        #: evidence API's held requests) needs room, and a commit that would take it is refused TooLarge like one past the limit.
        self.reserve: Callable[[Path], int] | None = None

    def _name(self, key: str) -> str:
        return "shared" if self.mode == "shared" else key

    def _obj(self, key: str) -> str:
        return f"live/{self.seller}.tar" if self.mode == "shared" else f"fork/{self.seller}/{key}.tar"

    def _pin(self, key: str) -> tuple[str, Loaded]:
        """Register (never load) the book for ``key`` and pin it, under the provider lock and in constant time. A book
        that would be the 21st evicts the least recently used idle one (never a pinned one) or answers busy."""
        name = self._name(key)
        with self._mu:
            e = self._loaded.get(name)
            if e is None:
                if len(self._loaded) >= MAX_LOADED:
                    self._evict()
                e = self._loaded[name] = Loaded(state.Book(self.store, self.seller, self.root / "books" / name, self._obj(key)))
                e.used = self.clock()
            e.pins += 1
            return name, e

    def _unpin(self, name: str, e: Loaded) -> None:
        """Release a pin; the last one removes an entry that never got (or lost) its agent, decided under the provider lock,
        so a request that loaded the same entry meanwhile keeps it."""
        with self._mu:
            e.pins -= 1
            if e.pins == 0 and e.agent is None and self._loaded.get(name) is e:
                del self._loaded[name]

    def _evict(self) -> None:
        """Drop the least recently used book idle for :data:`EVICT_IDLE_S` and unpinned (lossless: its state is in the
        bucket). Called with the provider lock held."""
        now = self.clock()
        idle = [(n, e) for n, e in self._loaded.items() if e.pins == 0 and now - e.used >= EVICT_IDLE_S]
        if not idle:
            raise Busy("busy, this seller is serving its most guests; try again in a few minutes")
        name, e = min(idle, key=lambda p: p[1].used)
        del self._loaded[name]
        if e.agent is not None:
            e.agent.close()
        state.wipe(e.book.home, e.book.rels)

    def serve(self, key: str, binding: bool, work: Callable[[Path], T], address: str = "",
              on_agent: Callable[[Agent], None] | None = None, after_round: bool = False,
              then: Callable[[Path], BaseException | None] | None = None,
              completes_hold: Callable[[], bool] | None = None) -> T:
        """Run ``work(book home)`` and one round of the book's agent, snapshot if anything changed, then return. The whole
        request has one deadline, spent on loading, the round and the commit alike; any failure after the book was touched
        reloads it from the bucket, so a request never sees state that was not committed. A wedged instance keeps the lock
        it holds and answers nothing more."""
        if self.wedged:
            raise Unavailable("this instance is stopping")
        deadline = self.clock() + REQUEST_S
        name, e = self._pin(key)
        holding = False
        try:
            if not e.lock.acquire(timeout=min(LOCK_WAIT_S, REQUEST_S)):
                raise Busy("busy")
            holding = True
            e.used = self.clock()
            try:
                if self.wedged:  # another request wedged the instance while this one waited for the lock
                    raise Unavailable("this instance is stopping")
                out = self._locked(key, binding, work, address, e, deadline, on_agent, after_round, completes_hold)
                if then is not None and (problem := then(e.book.home)) is not None:  # looked at once the round is committed
                    raise _Report(problem)
                return out
            except _Report as report:
                raise report.exc from None
            except Wedge:
                holding = False  # a live worker may still be writing under this lock: nothing else may touch the book
                raise
            except NoBook:
                raise
            except CommitFailed:
                e.dirty = True  # keep the book as it is: it is committed first on the next request
                raise
            except BaseException:
                if e.dirty:  # a book the bucket would not take holds a stamp the witness has given: whatever failed now, it stays
                    raise
                if e.agent is not None:  # state may be partly changed in memory or on disk: reload what is committed
                    e.agent.close()
                    e.agent = None
                state.wipe(e.book.home, e.book.rels)
                raise
            finally:
                if holding:
                    e.lock.release()
        finally:
            self._unpin(name, e)

    def _bounded(self, fn: Callable[[], T], deadline: float) -> T:
        """Run ``fn`` in a thread joined until the request's deadline, re-raising what it raises. Past the deadline the
        instance is wedged: every later request answers an error and the process exits a second after this one is answered."""
        remaining = deadline - self.clock()
        if remaining <= 0:  # out of time before starting: nothing is running, so nothing is wedged
            raise Unavailable("the request's deadline passed")
        box: dict = {}

        def run():
            try:
                box["out"] = fn()
            except BaseException as exc:  # noqa: BLE001 -- carried to the request's thread
                box["exc"] = exc
        t = threading.Thread(target=run, daemon=True)
        t.start()
        t.join(min(ROUND_JOIN_S, remaining))
        if t.is_alive():
            self.wedged = True
            self.on_wedged()
            raise Wedge("an operation did not finish; this instance is stopping")
        if "exc" in box:
            raise box["exc"]
        return box.get("out")

    def _locked(self, key, binding, work, address, e: Loaded, deadline: float, on_agent=None, after_round=False, completes_hold=None):
        book = e.book
        saved = [None]  # the files' fingerprint at the last mid-round save

        def save() -> None:
            now = fingerprint(book.home, book.rels)
            if now != saved[0]:
                # while the agent is built, the whole limit, as for the commit that follows it
                self._commit(book, None if e.agent is None else self._limit(book, bool(completes_hold and completes_hold())))
                saved[0] = now
        _SAVES[str(book.home)] = save
        if e.dirty and e.agent is not None:  # commit what the last request could not, before anything else (a metadata read comes after)
            try:
                self._bounded(lambda: self._commit(book), deadline)
            except Unavailable as exc:
                if isinstance(exc, (CommitFailed, Wedge)) or "another instance" not in str(exc):
                    raise
                # another instance committed first: its book is the one that stands. Ours is dropped and reloaded, or every request
                # would repeat the same stale-generation commit for good
                e.agent.close()
                e.agent = None
                state.wipe(book.home, book.rels)
            e.dirty = False
        if e.agent is not None and self._bounded(book.stale, deadline):
            expired = not self._bounded(book.exists, deadline) and book.gen != 0  # the object was deleted (a session that expired)
            e.agent.close()  # another instance wrote since (or the session expired): reload before answering anything
            e.agent = None
            if expired and not binding:
                state.wipe(book.home, book.rels)
                raise NoBook(key)
        charged = False
        if e.agent is None:
            made = not self._bounded(book.exists, deadline)
            if made and not binding and self.mode == "fork":  # the one shared book always exists (from the base)
                raise NoBook(key)
            if made and self.mode == "fork":
                if not self.new_book_allowed(address):
                    raise Busy("this seller is not taking new guests today; try again tomorrow")
                charged = True

            try:
                self._bounded(book.restore, deadline)
                # Claim the generation BEFORE the agent stamps: two cold instances that both restored generation G must not both stamp
                # children of G (the witness would take one chain and the bucket the other, and every later stamp would be refused).
                # The one that loses the write reloads without ever having stamped.
                self._bounded(lambda: self._commit(book), deadline)
                restored = fingerprint(book.home, book.rels)
                def build(home=book.home):
                    building.deadline = deadline
                    return self.make_agent(home)
                e.agent = self._bounded(build, deadline)
                # Building the agent stamps (the witness takes a checkpoint, and the chain moves on): that must be committed before the
                # request can fail, or a refused request would put the book back behind the witness for good (409 for every guest)
                # Under the whole limit: the stamp is already in the witness, so a refusal here would drop a stamp the witness accepted. The
                # reserve holds one stamp's room beyond each pending request (``reserve``), so the whole limit never takes a decline's room.
                if fingerprint(book.home, book.rels) != restored:
                    self._bounded(lambda: self._commit(book), deadline)
            except BaseException:
                if charged:
                    self.new_book_refund(address)
                raise
        try:
            before = fingerprint(book.home, book.rels)
            out = None if after_round else work(book.home)
            e.agent.deadline = deadline  # lets the agent skip a step it cannot finish (HostedAgent.round)
            if on_agent is not None:  # a hint to the agent for this round (a card read asks for a fresh stamp)
                on_agent(e.agent)
            self._bounded(e.agent.round, deadline)
            if after_round:  # what the round just made is what is read (a card read after its fresh stamp)
                out = work(book.home)
            clean_tmp(book.home, book.rels)
            if fingerprint(book.home, book.rels) != before or book.gen == 0:  # gen 0: a book not yet stored
                self._bounded(lambda: self._commit(book, self._limit(book, bool(completes_hold and completes_hold()))), deadline)
            return out
        except BaseException:
            if charged:  # the new book was never stored: the guest's allowance is not spent
                self.new_book_refund(address)
            raise

    def _limit(self, book: state.Book, completes_hold: bool = False) -> int:
        """The size an ordinary commit may reach: the book's limit less what its pending work still needs (``reserve``). The commits that
        only store what a restore or an earlier request already made keep the whole limit, so a book is never stuck unable to save."""
        return MAX_BOOK_BYTES - (self.reserve(book.home, completes_hold) if self.reserve else 0)

    @staticmethod
    def _commit(book: state.Book, limit: int | None = None) -> None:
        with PACKING:
            try:
                book.snapshot(MAX_BOOK_BYTES if limit is None else limit)
            except state.Conflict:
                raise Unavailable("another instance wrote this book first") from None
            except state.TooLarge:
                raise
            except Exception as exc:  # noqa: BLE001 -- the bucket did not take it: keep the book, say so
                raise CommitFailed(f"the book could not be saved ({type(exc).__name__})") from None
