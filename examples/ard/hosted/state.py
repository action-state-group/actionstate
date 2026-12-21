# SPDX-License-Identifier: Apache-2.0
"""A hosted seller's state: its operational files (profile with key and book, bindings, the deal files it holds and hands
out, its commitment and card) kept as tar objects in a private bucket.

``base/<seller>.tar`` is the seed (key and sample history), written once, create-only. A guest's book is
``fork/<seller>/<key_id>.tar``, made from the base on the guest's first binding call and replaced after each round that changed
it, with a generation-match precondition on the generation this instance loaded (:class:`Conflict` when another writer got
there first). The shared fallback keeps one book as ``live/<seller>.tar``. Nothing here prints or logs a byte of a file: only object names, sizes and generations.

A capsulectl profile names its own absolute paths (``<dir>/deal/signing.seed`` in the profile yaml, found by the relocation
test, DESIGN.md 7b), so :func:`pack` records the root it was packed at and :func:`unpack` rewrites that root in the profile
files; a restore at the same path rewrites nothing."""
from __future__ import annotations

import contextlib
import fcntl
import io
import tarfile
import threading
from pathlib import Path
from typing import Protocol

ROOT_NOTE = ".packed-root"
GCS_TIMEOUT_S = 30  # each bucket call; the request has one deadline besides (books.REQUEST_S)


class TooLarge(Exception):
    """A book grew past its byte budget: nothing is written and the request does not succeed."""


class Conflict(Exception):
    """The object changed since this instance read it (or exists, for a create-only write)."""


class Throttled(Exception):
    """The bucket asked for the write to slow down (HTTP 429 or 503): Cloud Storage takes about one write a second to one
    object. Not a :class:`Conflict`: nothing changed, and the same write may be tried again after a wait."""


class ObjectStore(Protocol):
    def get(self, name: str) -> tuple[bytes, int] | None: ...
    def generation(self, name: str) -> int: ...
    def put(self, name: str, data: bytes, if_generation_match: int) -> int: ...


class LocalStore:
    """A directory standing in for the bucket (tests, and a laptop dry run): the same generation semantics."""

    def __init__(self, root: Path):
        self.root, self._lock = Path(root), threading.Lock()
        self.root.mkdir(parents=True, exist_ok=True)
        self._lockfile = self.root / ".lock"

    @contextlib.contextmanager
    def _exclusive(self):
        """One writer or reader at a time across threads and across stores on the same directory (the bucket's atomicity)."""
        with self._lock, open(self._lockfile, "a") as fh:
            fcntl.flock(fh, fcntl.LOCK_EX)
            try:
                yield
            finally:
                fcntl.flock(fh, fcntl.LOCK_UN)

    def _gen(self, name: str) -> int:
        g = self.root / (name.replace("/", "__") + ".gen")
        return int(g.read_text()) if g.is_file() else 0

    def generation(self, name: str) -> int:
        with self._exclusive():
            return self._gen(name)

    def get(self, name: str):
        with self._exclusive():
            f = self.root / name.replace("/", "__")
            return (f.read_bytes(), self._gen(name)) if f.is_file() else None

    def put(self, name: str, data: bytes, if_generation_match: int) -> int:
        with self._exclusive():
            if self._gen(name) != if_generation_match:
                raise Conflict(name)
            gen = self._gen(name) + 1
            (self.root / name.replace("/", "__")).write_bytes(data)
            (self.root / (name.replace("/", "__") + ".gen")).write_text(str(gen))
            return gen


class GcsStore:
    """The private bucket (``google-cloud-storage``, imported on first use: the image has it, the tests do not).

    ``retries=False`` turns the client library's own retries off and ``timeout`` bounds each call: the cases endpoint's
    allowance does its own bounded retries inside one request (cases.Allowance), which the library's (up to 120 s on a 429
    or 503) would outlast. The sellers keep the library's defaults."""

    def __init__(self, bucket: str, timeout: float = GCS_TIMEOUT_S, retries: bool = True):
        from google.cloud import storage

        self.bucket = storage.Client().bucket(bucket)
        self.timeout = timeout
        self._opts = {} if retries else {"retry": None}

    def generation(self, name: str) -> int:
        blob = self.bucket.get_blob(name, timeout=self.timeout, **self._opts)
        return blob.generation if blob is not None else 0

    def get(self, name: str):
        from google.api_core.exceptions import ServiceUnavailable, TooManyRequests

        try:
            blob = self.bucket.get_blob(name, timeout=self.timeout, **self._opts)
            return (blob.download_as_bytes(timeout=self.timeout, **self._opts), blob.generation) if blob is not None else None
        except (TooManyRequests, ServiceUnavailable):
            raise Throttled(name) from None

    def put(self, name: str, data: bytes, if_generation_match: int) -> int:
        from google.api_core.exceptions import PreconditionFailed, ServiceUnavailable, TooManyRequests

        blob = self.bucket.blob(name)
        try:
            blob.upload_from_string(data, content_type="application/x-tar", if_generation_match=if_generation_match,
                                    timeout=self.timeout, **self._opts)
        except PreconditionFailed:
            raise Conflict(name) from None
        except (TooManyRequests, ServiceUnavailable):
            raise Throttled(name) from None
        return blob.generation


def seller_paths(seller: str) -> list[str]:
    """What a seller's snapshot holds, relative to the demo home: its profile and book (``<seller>``, with the key and the
    deal bindings), the deal files it received and the ones it holds for each buyer, its commitment and its card. No other party's directory: the seed home also holds the adjudicator's and the sample buyers' keys."""
    return [seller, f"stage/wire/{seller}", f"stage/outbox/{seller}", "stage/commitments", f"stage/cards/{seller}.json"]


def pack(home: Path, rels: list[str]) -> bytes:
    """``rels`` under ``home`` as a tar (modes kept: a signing seed is 0600 and capsulectl refuses it otherwise)."""
    home = Path(home).resolve()
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w") as t:
        for rel in rels:
            if (home / rel).exists():
                t.add(home / rel, arcname=rel)
        note = str(home).encode()
        info = tarfile.TarInfo(ROOT_NOTE)
        info.size, info.mode = len(note), 0o600
        t.addfile(info, io.BytesIO(note))
    return buf.getvalue()


def unpack(data: bytes, home: Path) -> None:
    """Restore ``data`` into ``home``, rewriting the packed root in the profile files when it differs."""
    home = Path(home).resolve()
    home.mkdir(parents=True, exist_ok=True, mode=0o700)
    with tarfile.open(fileobj=io.BytesIO(data)) as t:
        t.extractall(home, filter="data")  # refuses links and paths out of the folder
    note = home / ROOT_NOTE
    old = note.read_text() if note.is_file() else str(home)
    note.unlink(missing_ok=True)
    if old != str(home):
        for f in home.rglob("*.yaml"):
            if ".config" in f.parts:
                f.write_text(f.read_text().replace(old, str(home)))


def wipe(home: Path, rels: list[str]) -> None:
    import shutil

    for rel in rels:
        p = Path(home) / rel
        if p.is_dir() and not p.is_symlink():
            shutil.rmtree(p)
        elif p.exists() or p.is_symlink():
            p.unlink()


class Book:
    """One seller book: its files under ``home`` and the generation of its object (``live/<seller>`` for the shared book,
    ``fork/<seller>/<key_id>`` for a guest's) they were loaded from. A guest's book is made from ``base/<seller>``."""

    def __init__(self, store: ObjectStore, seller: str, home: Path, obj: str | None = None):
        self.store, self.seller, self.home, self.gen = store, seller, Path(home), 0
        self.obj = obj or f"live/{seller}.tar"
        self.rels = seller_paths(seller)

    @property
    def base(self) -> str:
        return f"base/{self.seller}.tar"

    def restore(self) -> str:
        """Load the book's own object if it exists, else the base; returns which (``own`` or ``base``). With neither, the
        seed job has not run."""
        got, which = self.store.get(self.obj), "own"
        if got is None:
            got, which = self.store.get(self.base), "base"
        if got is None:
            raise FileNotFoundError(f"no {self.base}: run the seed job first")
        wipe(self.home, self.rels)
        unpack(got[0], self.home)
        self.gen = got[1] if which == "own" else 0
        return which

    def exists(self) -> bool:
        return self.store.generation(self.obj) != 0

    def stale(self) -> bool:
        """Whether another instance wrote this book's object since this instance loaded it."""
        return self.store.generation(self.obj) != self.gen

    def snapshot(self, max_bytes: int = 1 << 30) -> int:
        """Write the object from the files; raises :class:`Conflict` if another instance wrote since this one loaded
        (or, for a new book, made it first), and :class:`TooLarge` over ``max_bytes`` (nothing is written)."""
        data = pack(self.home, self.rels)
        if len(data) > max_bytes:
            raise TooLarge(f"{self.obj}: {len(data)} bytes")
        self.gen = self.store.put(self.obj, data, self.gen)
        return self.gen

    def publish_base(self) -> None:
        """The seed's write: create-only, so a repeated or concurrent seed can never replace a seller's identity."""
        self.store.put(self.base, pack(self.home, self.rels), 0)

    def reset(self) -> None:
        """The shared book only: replace its object with the base (key unchanged), conditional on the generation loaded."""
        got = self.store.get(self.base)
        if got is None:
            raise FileNotFoundError(f"no {self.base}")
        self.gen = self.store.put(self.obj, got[0], self.gen)
        wipe(self.home, self.rels)
        unpack(got[0], self.home)
