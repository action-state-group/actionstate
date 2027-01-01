# SPDX-License-Identifier: Apache-2.0
"""How the parties hand each other files: a folder per receiver under the stage (``<home>/stage/wire/<to>/``), one
file per deal step, named ``<deal id>.<kind>.json``. A file is what a capsulectl verb wrote for the other side (an
offer, an agreement, a leg, an act, a statement, a dispute, a ruling's naming statement), copied whole; the receiver
keeps it with ``deal receive``, which checks it. Nothing here reads or changes a file's contents.

The kinds, in a deal's order: ``offer`` (buyer to seller), ``agree`` (each way), ``paid`` (the buyer's payer leg, with
the payment reference beside it), ``received`` (the seller's payee leg), ``act`` (the seller's delivery), ``dispute``
(the buyer's), ``case`` (the adjudicator case and ruling a party learned of), ``named`` (a party's statement naming
the ruling it entered)."""
from __future__ import annotations

import contextlib
import fcntl
import json
import os
import re
import tempfile
import time
from pathlib import Path

from party import Refused

#: How buyer and seller hand each other files: ``mcp`` (the default: each seller's MCP endpoint carries them,
#: :mod:`seller_mcp` and :mod:`link`) or ``wire`` (today's shared folder, for the tests that do not exercise MCP).
#: A dispute's files go the same way: by the adjudicator's endpoint (:func:`link.use_adjudicator`), or by the folder.
TRANSPORT_ENV = "ARD_TRANSPORT"

#: What a name and a deal id look like on the wire: both become path parts, so nothing else is accepted.
NAME = re.compile(r"[a-z0-9][a-z0-9-]{0,31}")
DEAL = re.compile(r"deal-[0-9a-f]{8,64}")
#: Buyer to seller files, and seller to buyer files, the two directions an endpoint carries.
#: Scenario B adds the negotiation's files (:mod:`seller_b`): ``ask``, ``counter`` and ``accept`` to the seller,
#: ``answer`` to the buyer.
TO_SELLER = ("from", "offer", "agree", "ref", "paid", "statement", "dispute", "named", "ask", "counter", "accept", "claim", "return", "cardrequest")
TO_BUYER = ("agree", "refused", "received", "act", "statement", "named", "answer", "return-received", "cardanswer")


#: What a dispute's parties and the adjudicator's endpoint carry (evidencebook#1770), by the party's side where both send one.
SIDES = ("buyer", "seller")
TO_ADJUDICATOR = ("parties", "dispute", *(f"{k}-{s}" for k in ("answer", "offer", "book", "proof") for s in SIDES))
#: ``basis`` is what a ruling rests on (row, value, the deciding statement), which the pushed ruling file does not carry.
FROM_ADJUDICATOR = ("adjrequest", "basis", "ruling", "binding")


def transport() -> str:
    return "wire" if os.environ.get(TRANSPORT_ENV, "mcp") == "wire" else "mcp"


def _dir(home: Path, to: str) -> Path:
    d = Path(home).expanduser() / "stage" / "wire" / to
    d.mkdir(parents=True, exist_ok=True)
    return d


def signed_bytes(doc: dict) -> bytes:
    """A signed record pair, carried inside another file as JSON, written back as capsulectl wrote it: compact, keys in
    the order read, and Go's escapes (``<``, ``>``, ``&``, U+2028, U+2029). A record's payload commitment is the hash
    of its payload's exact bytes and ``deal receive`` keeps the bytes as given, so a pair written back with Python's
    default spacing is kept, but no report can carry it later (evidencebook#1818: ``deal report --bundle`` failed on
    every scenario B deal)."""
    text = json.dumps(doc, separators=(",", ":"), ensure_ascii=False)
    for ch, esc in (("<", "\\u003c"), (">", "\\u003e"), ("&", "\\u0026"), ("\u2028", "\\u2028"), ("\u2029", "\\u2029")):
        text = text.replace(ch, esc)
    return text.encode()


def write_atomic(path: Path, data: bytes) -> None:
    """Create or replace ``path`` whole. The temporary file is this call's own (two writers of one path never share
    one), and the rename is atomic, so a reader sees one writer's complete bytes."""
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp = tempfile.mkstemp(dir=path.parent, prefix=f".{path.name}.", suffix=".tmp")
    try:
        with os.fdopen(fd, "wb") as f:
            f.write(data)
        os.replace(tmp, path)
    except BaseException:
        Path(tmp).unlink(missing_ok=True)
        raise


def path(home: Path, to: str, deal_id: str, kind: str) -> Path:
    return _dir(home, to) / f"{deal_id}.{kind}.json"


def send(home: Path, to: str, deal_id: str, kind: str, file: str | Path) -> Path:
    """Hand ``file`` (what a verb wrote) to ``to``."""
    dest = path(home, to, deal_id, kind)
    write_atomic(dest, Path(file).read_bytes())
    return dest


def send_json(home: Path, to: str, deal_id: str, kind: str, doc: dict) -> Path:
    dest = path(home, to, deal_id, kind)
    write_atomic(dest, json.dumps(doc).encode())
    return dest


class NotTaken(Refused):
    """The seller said it does not take the offer: not a wait that ran out."""


def raise_if_not_taken(home: Path, me: str, deal_id: str, kind: str) -> None:
    """A wait for the seller's agreement ends where the seller said it does not take the offer, with its reason
    (actionstate#4634). The reason is the seller's words: one line of them, no longer than a screen's."""
    f = path(home, me, deal_id, "refused")
    if kind != "agree" or not f.is_file():
        return
    try:
        reason = " ".join(str(json.loads(f.read_text())["reason"]).split())
    except (OSError, ValueError, KeyError, TypeError):
        reason = ""
    raise NotTaken("the seller did not take the offer" + (f": {''.join(c for c in reason if c.isprintable())[:300]}" if reason else ""))


def wait(home: Path, me: str, deal_id: str, kind: str, seconds: float) -> Path:
    """The file of ``kind`` for this deal, once it arrives in ``me``'s folder."""
    f = path(home, me, deal_id, kind)
    stop = time.time() + seconds
    while time.time() < stop:
        if f.is_file():
            return f
        raise_if_not_taken(home, me, deal_id, kind)
        time.sleep(0.3)
    raise Refused(f"no {kind} from the other side in {int(seconds)} s")


def pending(home: Path, me: str, kind: str) -> list[tuple[str, Path]]:
    """The deal ids and files of ``kind`` in ``me``'s folder, oldest first."""
    d = _dir(home, me)
    files = sorted(d.glob(f"*.{kind}.json"), key=lambda p: p.stat().st_mtime)
    return [(f.name[: -len(f".{kind}.json")], f) for f in files]


# -- the seller's side of an MCP endpoint (:mod:`seller_mcp`) -------------------------------------------------------
# A seller keeps two folders for it: its inbox, ``wire/<seller>/`` (what a buyer put there, read by the seller's loop
# as before) and its outbox, ``stage/outbox/<seller>/<buyer>/`` (what the seller has for a buyer, which the buyer
# fetches). Nothing but the endpoint and the seller touches either.

def check_names(deal_id: str, kind: str | None = None, name: str | None = None) -> None:
    """Refuse a deal id, kind or party name that is not what the wire carries."""
    if not DEAL.fullmatch(deal_id or ""):
        raise Refused(f"not a deal id: {str(deal_id)[:40]!r}")
    if kind is not None and not re.fullmatch(r"[a-z][a-z-]{0,23}", kind):
        raise Refused(f"not a kind: {str(kind)[:40]!r}")
    if name is not None and not NAME.fullmatch(name or ""):
        raise Refused(f"not a party name: {str(name)[:40]!r}")


def outbox_dir(home: Path, seller: str, to: str) -> Path:
    check_names("deal-00000000", name=seller)
    check_names("deal-00000000", name=to)
    d = Path(home).expanduser() / "stage" / "outbox" / seller / to
    d.mkdir(parents=True, exist_ok=True)
    return d


def outbox_path(home: Path, seller: str, to: str, deal_id: str, kind: str) -> Path:
    check_names(deal_id, kind)
    return outbox_dir(home, seller, to) / f"{deal_id}.{kind}.json"


def hand_to_buyer(home: Path, seller: str, to: str, deal_id: str, kind: str, file: str | Path) -> Path:
    """The seller hands ``file`` to buyer ``to``: into its outbox over MCP, into the buyer's folder on the wire."""
    if transport() == "wire":
        return send(home, to, deal_id, kind, file)
    dest = outbox_path(home, seller, to, deal_id, kind)
    write_atomic(dest, Path(file).read_bytes())
    return dest


def hand_json(home: Path, seller: str, to: str, deal_id: str, kind: str, doc: dict) -> Path:
    """:func:`hand_to_buyer` for a document: into ``seller``'s outbox over MCP, into ``to``'s folder on the wire."""
    if transport() == "wire":
        return send_json(home, to, deal_id, kind, doc)
    dest = outbox_path(home, seller, to, deal_id, kind)
    write_atomic(dest, json.dumps(doc).encode())
    return dest


@contextlib.contextmanager
def slot(home: Path, seller: str, deal_id: str):
    """One deal's offer slot at a seller, held while the seller claims the offer or the buyer withdraws it, so exactly
    one of them wins (:func:`claimed`, :func:`withdraw`)."""
    check_names(deal_id, name=seller)
    lock = _dir(home, seller) / f".{deal_id}.lock"
    with open(lock, "a") as f:
        fcntl.flock(f, fcntl.LOCK_EX)
        try:
            yield
        finally:
            fcntl.flock(f, fcntl.LOCK_UN)


def _claim_mark(home: Path, seller: str, deal_id: str) -> Path:
    return _dir(home, seller) / f"{deal_id}.claimed"


def _withdrawn_mark(home: Path, seller: str, deal_id: str) -> Path:
    return _dir(home, seller) / f"{deal_id}.withdrawn"


def withdrawn(home: Path, seller: str, deal_id: str) -> bool:
    """Whether the buyer took this deal's offer back: no offer or ``from`` for it is taken afterwards."""
    return _withdrawn_mark(home, seller, deal_id).exists()


def claim(home: Path, seller: str, deal_id: str) -> bool:
    """The seller takes this deal's offer for itself: False when the buyer withdrew it first (it is gone)."""
    with slot(home, seller, deal_id):
        if not path(home, seller, deal_id, "offer").is_file():
            return False
        _claim_mark(home, seller, deal_id).touch()
        return True


def release(home: Path, seller: str, deal_id: str) -> None:
    """The seller did not take the offer it claimed (it refused it): the buyer may withdraw it again."""
    with slot(home, seller, deal_id):
        _claim_mark(home, seller, deal_id).unlink(missing_ok=True)


def store(home: Path, seller: str, deal_id: str, kind: str, data: bytes) -> bool:
    """Put a buyer's file into the seller's inbox, whole. For ``from`` and ``offer`` it is done under the deal's lock and
    refused (False) once the offer was withdrawn, so a delayed upload cannot bring a withdrawn offer back."""
    dest = path(home, seller, deal_id, kind)
    if kind not in ("from", "offer"):
        write_atomic(dest, data)
        return True
    with slot(home, seller, deal_id):
        if _withdrawn_mark(home, seller, deal_id).exists():
            return False
        write_atomic(dest, data)
        return True


def withdraw(home: Path, seller: str, deal_id: str, check=None) -> str:
    """The buyer takes its offer back: ``withdrawn``, ``already_accepted`` (the seller claimed it) or ``unknown`` (no offer
    was there). All under the deal's lock, so an upload cannot land between the look and the removal: the offer and its
    ``from`` go, and a mark makes any still on their way refused. ``check()``, if given, runs first, inside the lock, and
    may refuse the withdrawal (it raises)."""
    with slot(home, seller, deal_id):
        if check is not None:
            check()
        if _claim_mark(home, seller, deal_id).exists():
            return "already_accepted"
        offer = path(home, seller, deal_id, "offer")
        known = offer.is_file()
        for kind in ("offer", "from"):
            path(home, seller, deal_id, kind).unlink(missing_ok=True)
        _withdrawn_mark(home, seller, deal_id).touch()
        return "withdrawn" if known else "unknown"
