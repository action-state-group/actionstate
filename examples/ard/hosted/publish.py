# SPDX-License-Identifier: Apache-2.0
"""Publish what a hosted seller's file says now, under the identity it already has (evidencebook-skills#949).

The public pages come from ``base/<seller>.tar``, which a deploy never rewrites, so a changed disclosure pack or seller
file reaches nobody by itself. This re-signs the two published files of the base, the commitment and its disclosure
policy, with the seller's own key, and leaves every other byte of the base, and the live book, as they are. It never
starts the seller's agent or builds a commitment afresh: both cut a checkpoint, and a book that diverges from what the
witness accepted is refused for ever (DESIGN.md 3). The commitment keeps its checkpoint and its card.

Each base is copied to ``backup/<seller>-<generation>.tar`` first and replaced only if it is still that generation.
Publishing is repeatable: a base that already says what the file says is left alone, so a run that failed part way (or
whose write answered with an error although it landed) is finished by running it again, with the services still off.
Nothing is undone by itself; :func:`restore` puts one backup back when a person decides to."""
from __future__ import annotations

import hashlib
import io
import json
import tarfile
import tempfile
from datetime import datetime, timezone
from pathlib import Path

import state


class PublishError(RuntimeError):
    pass


def _replaced(data: bytes, files: dict[str, bytes]) -> bytes:
    """The tar ``data`` with the content of the members in ``files`` replaced (a member it does not hold is added)."""
    out, left = io.BytesIO(), dict(files)
    with tarfile.open(fileobj=io.BytesIO(data)) as src, tarfile.open(fileobj=out, mode="w") as dst:
        for m in src.getmembers():
            if m.name in left:
                body = left.pop(m.name)
                m.size = len(body)
                dst.addfile(m, io.BytesIO(body))
            else:
                dst.addfile(m, src.extractfile(m) if m.isfile() else None)
        for name, body in left.items():
            info = tarfile.TarInfo(name)
            info.size, info.mode = len(body), 0o644
            dst.addfile(info, io.BytesIO(body))
    return out.getvalue()


def republished(data: bytes, seller: str, now: datetime | None = None) -> bytes | None:
    """The base ``data`` with the commitment and policy ``seller``'s file says now, signed by the base's own key; None
    when it already says that."""
    import party as pt  # first: it puts the evidencebook Goose reference on the import path

    import ard
    import commitment as cm
    import flow

    with tempfile.TemporaryDirectory() as tmp:
        home = Path(tmp) / "home"
        state.unpack(data, home)
        commitments = home / "stage" / "commitments"
        doc = json.loads((commitments / f"{seller}.json").read_bytes())
        cm.verify(doc)
        node = pt.Party(home, seller).node
        if node.key_id != doc["key_id"]:
            raise PublishError(f"{seller}: the base's key is not the one its commitment names")
        settings = flow.seller_settings(seller)
        cm.check(node.key_id, settings)  # what a fresh commitment is refused for
        # the signing and the file form are the commitment's own (evidencebook commitment.build), without its checkpoint
        policy = cm._dump(cm._signed(node, {"profile": cm.POLICY_PROFILE, "key_id": node.key_id, "policy": settings.policy}))
        said = {"answers": {"subjects": list(settings.subjects), "derivations": list(settings.derivations)},
                "human_gated": settings.human_gated, "answers_within": settings.answers_within}
        uri = doc["lcap"]["policy_uri"]
        held = commitments / uri
        if held.is_file() and held.read_bytes() == policy and all(doc[k] == v for k, v in said.items()):
            return None
        at = (now or datetime.now(timezone.utc)).astimezone(timezone.utc)
        new = cm._signed(node, {**doc, **said, "issued_at": at.strftime("%Y-%m-%dT%H:%M:%SZ"),
                                "lcap": {**doc["lcap"], "policy_digest": hashlib.sha256(policy).hexdigest()}})
        cm.verify(new)
        return _replaced(data, {f"stage/commitments/{uri}": policy,
                                f"stage/commitments/{seller}.json": ard.commitment_octets(new)})


def _key_id(data: bytes, seller: str) -> str:
    """The key the commitment in the base ``data`` names."""
    try:
        with tarfile.open(fileobj=io.BytesIO(data)) as t:
            return json.load(t.extractfile(f"stage/commitments/{seller}.json"))["key_id"]
    except (KeyError, ValueError, TypeError, tarfile.TarError):
        raise PublishError(f"{seller}: no commitment of {seller}'s in that archive") from None


def restore(store: state.ObjectStore, seller: str, backup: str, written: int) -> int:
    """Put ``backup`` back as the seller's base, only while the base is still the generation ``written`` and only a
    backup of this seller under the identity the base has."""
    if not backup.startswith(f"backup/{seller}-") or written <= 0:
        raise PublishError(f"{backup} is not a backup of {seller}'s base, or {written} is not a generation")
    got, base = store.get(backup), store.get(f"base/{seller}.tar")
    if got is None or base is None:
        raise PublishError(f"no {backup if got is None else f'base/{seller}.tar'}")
    if _key_id(got[0], seller) != _key_id(base[0], seller):
        raise PublishError(f"{backup} holds another identity than {seller}'s base: replacing one is DEPLOY.md section 8")
    return store.put(f"base/{seller}.tar", got[0], written)


def publish(store: state.ObjectStore, sellers: list[str], say=print) -> None:
    """Publish each of ``sellers`` anew, in turn; the first failure stops the run and says which bases it wrote."""
    done: list[str] = []
    for seller in sellers:
        name = f"base/{seller}.tar"
        try:
            got = store.get(name)
            if got is None:
                raise PublishError(f"no {name}: run `server.py seed {seller}` first")
            data, gen = got
            new = republished(data, seller)
            if new is None:
                say(f"{seller}: its base already says what its file says; nothing written (base generation {gen}). If an "
                    f"earlier run wrote it, undo: server.py restore {seller} <the backup that run named> {gen}")
                continue
            backup = f"backup/{seller}-{gen}.tar"
            try:
                store.put(backup, data, 0)
            except state.Conflict:  # an earlier run's backup of the same generation
                held = store.get(backup)
                if held is None or held[0] != data:
                    raise
            # said before the write: if its answer is lost, this line still names what an undo needs
            say(f"{seller}: writing the base (generation {gen}); its backup is {backup}")
            now = store.put(name, new, gen)
        except Exception:
            say(f"{seller}: publishing FAILED; its base may or may not be written. Published by this run: "
                f"{', '.join(done) or 'none'}. Leave the services off and run publish again, which finishes what is left.")
            raise
        done.append(seller)
        say(f"{seller}: published; base generation {gen} -> {now}; undo: server.py restore {seller} {backup} {now}")
