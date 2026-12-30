# SPDX-License-Identifier: Apache-2.0
"""Per-scope single-writer locking for evaluate-and-reserve (issue #51 point 2).

``History.append`` (``guards/history.py``) already serializes every write to
one history through its own lock -- that guarantees physical
correctness (no torn writes, no corrupted index) but says nothing about
*business* atomicity: two concurrent evaluate-and-reserve calls for the same
scope can each read the fold aggregate, each see room under the cap, and each
append a reservation -- over-reserving the scope even though every individual
append was itself safe.

A scope is (cap definition digest, subject identity) -- narrower than the
whole ledger, per #51: two different subjects, or two different caps, don't
contend on each other's lock.

A :class:`ScopeLocks` is one engine's, so :func:`history_lock` is what
serializes the engines of one process that share a history. Across processes, a
store directory admits one open writer at a time (its log's lock); a ``History``
shared between processes some other way needs its own serialization.
"""
from __future__ import annotations

import contextlib
import threading
import weakref
from collections.abc import Iterator

__all__ = ["ScopeKey", "ScopeLocks", "history_lock"]

# (cap fold definition digest, subject identity e.g. Action.developer)
ScopeKey = tuple[str, str]


class ScopeLocks:
    """A registry of per-scope locks, created lazily on first use.

    Locks are never removed -- bounded by the number of distinct
    (fold_digest, subject) pairs ever seen by this process, which is
    acceptable for v0 (a TTL/eviction policy is a later concern, same
    category as the fold catalog's own no-caching-across-calls note).
    """

    def __init__(self) -> None:
        self._registry_lock = threading.Lock()
        self._locks: dict[ScopeKey, threading.Lock] = {}

    def get(self, scope: ScopeKey) -> threading.Lock:
        with self._registry_lock:
            lock = self._locks.get(scope)
            if lock is None:
                lock = threading.Lock()
                self._locks[scope] = lock
            return lock


#: Keyed by identity: a ``History`` need be neither hashable nor distinct under ``==``.
_by_history: dict[int, threading.Lock] = {}
_registry_lock = threading.Lock()
#: The histories this thread holds the lock of.
_held = threading.local()


@contextlib.contextmanager
def history_lock(history: object) -> Iterator[None]:
    """Hold the one holds lock of ``history`` across a read, a decision and the
    append, among every engine of this process that shares it. A thread that
    already holds it is refused, where waiting would never end."""
    held = _held.__dict__.setdefault("histories", set())
    if id(history) in held:
        raise OSError("this thread already holds the history's holds lock")
    with _registry_lock:
        lock = _by_history.get(id(history))
        if lock is None:
            lock = _by_history[id(history)] = threading.Lock()
            # Dropped with its history. One that takes no weak reference keeps
            # its entry, and a later object at the same id only shares the lock.
            with contextlib.suppress(TypeError):
                weakref.finalize(history, _by_history.pop, id(history), None)
    with lock:
        held.add(id(history))
        try:
            yield
        finally:
            held.discard(id(history))
