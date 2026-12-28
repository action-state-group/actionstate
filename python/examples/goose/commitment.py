# SPDX-License-Identifier: Apache-2.0
"""Step 03 Advertise: the node's signed ``evidence-commitment/1``.

The commitment says how the node can be asked for evidence and what it can
answer, never what it has done: it carries no counts. Its schema is the loop's
(evidence-network/loop ``steps/03-advertise.md``), exactly those members, and
``scripts/check_commitment.py`` there is the checker. The operator publishes it
by adding the two files :func:`write` lays out under the loop repository's
``nodes/commitments/`` by pull request; nothing here publishes anything.

Both the commitment and its ``disclosure-policy/0`` are signed with the node's
own key (its ``key_id``, the profile's signing key) over their RFC 8785 (JCS) form
without ``sig``. One ``history_card/2`` is stapled, the profile's own: a sampled chain
of its cadence checkpoints with no deal counts (``deal standard-history staple``).
The commitment's ``checkpoint`` is that card's last checkpoint (evidencebook#1462): the node's newest cadence
checkpoint, the one ``deal tick`` commits every live log into, and not the node book's newest.
Only the reply is stapled, because ``evidence-commitment/1`` has no member for the
request: a verifier of the commitment sees ``request_binding`` as NOT_PRESENT.
"""
from __future__ import annotations

import base64
import hashlib
import json
import re
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from agent_action_capsule._ed25519_strict import verify_strict
from cryptography.exceptions import InvalidSignature

import goose_node as gn

def jcs(value: Any) -> bytes:
    """RFC 8785 for the documents signed here: strings, integers, booleans, null, lists and objects (no floats)."""
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()


PROFILE = "evidence-commitment/1"
POLICY_PROFILE = "disclosure-policy/0"
#: The community a Goose node's cards belong to in the loop's list.
COMMUNITY = "goose"
#: DER SubjectPublicKeyInfo prefix of an Ed25519 key (RFC 8410).
ED25519_SPKI = bytes.fromhex("302a300506032b6570032100")
#: The forms the loop's checker requires of the members a caller sets
#: (``scripts/check_commitment.py``: ``HEX64``, ``DURATION``, ``TOKEN``),
#: refused here before anything is signed or written.
HEX64 = re.compile(r"^[0-9a-f]{64}$")
DURATION = re.compile(r"^P(?=\d|T\d)(?:\d+D)?(?:T(?=\d)(?:\d+H)?(?:\d+M)?(?:\d+S)?)?$")
TOKEN = re.compile(r"^[a-z0-9][a-z0-9_./:+-]*$")
#: What the node discloses, and to whom: its History card to anyone, a deal's files to that deal's
#: counterparty only (the files each deal verb writes for it).
POLICY = {"stranger_safe": ["history_card/2"], "share_deal_file": "counterparty"}


@dataclass(frozen=True)
class Settings:
    """How the node is asked. The defaults say what it does today: a request
    reaches its book through the operator, who answers by running a tool, so
    a person approves each answer (``human_gated``)."""

    endpoint: str = f"book:{gn.NODE_BOOK}"
    bindings: tuple[str, ...] = ("evidencebook/respond",)
    subjects: tuple[str, ...] = ("checkpoints", "full_history")
    derivations: tuple[str, ...] = ("history_card/2",)
    predicate_classes: tuple[str, ...] = ("performed:counterparty_agreement",)
    human_gated: bool = True
    answers_within: str = "PT24H"
    policy: dict = field(default_factory=lambda: dict(POLICY))
    #: The relays the node reads its mailbox on (binding nostr-mailbox-v0 §4.3). Set, the commitment
    #: names ``ask.nostr {mailbox_key, relays}`` and the node is askable with no listener of its own.
    relays: tuple[str, ...] = ()
    #: How often (seconds) the node polls those relays. Not a member of the commitment, which
    #: carries no number: it bounds ``answers_within`` from below, since a node cannot be
    #: expected to answer faster than it looks.
    poll_interval: int = 30


#: A relay URL in the one written form the loop's checker accepts (``scripts/check_commitment.py``
#: ``RELAY``): wss, a lowercase host, no default port, no bare ``/`` path.
RELAY = re.compile(r"^wss://(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)*"
                   r"|\[[0-9a-f:.]+\])(?::(?P<port>[1-9][0-9]{0,4}))?(?P<path>/[A-Za-z0-9._~!$&'()*+,;=:@%/-]*)?$")
_DURATION_PARTS = re.compile(r"^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$")


def seconds(duration: str) -> int:
    """The length in seconds of an ISO 8601 ``duration`` in days, hours, minutes and seconds."""
    m = _DURATION_PARTS.fullmatch(duration)
    if not m or not DURATION.fullmatch(duration):
        raise gn.Refused(f"{duration!r} is not an ISO 8601 duration in days, hours, minutes or seconds")
    d, h, mi, s = (int(x or 0) for x in m.groups())
    return ((d * 24 + h) * 60 + mi) * 60 + s


def _b64(raw: bytes) -> str:
    return base64.b64encode(raw).decode("ascii")


def _b64url(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode("ascii")


def _signed(node: gn.Node, doc: dict) -> dict:
    """``doc`` with ``sig``: Ed25519 by the node key over its JCS form without ``sig``."""
    doc = {k: v for k, v in doc.items() if k != "sig"}
    doc["sig"] = {"alg": "Ed25519", "canon": "jcs", "value": _b64url(node.sign(jcs(doc)))}
    return doc


def verify(doc: Any) -> None:
    """Refuse a commitment that is not a well-formed ``evidence-commitment/1`` signed by the key it
    names (its ``key_id``, which its ``spki`` must carry), over its JCS form without ``sig``."""
    try:
        if doc["profile"] != PROFILE:
            raise gn.Refused(f"not an {PROFILE}")
        spki = base64.b64decode(doc["spki"], validate=True)
        key = bytes.fromhex(doc["key_id"])
        sig = doc["sig"]
        if spki != ED25519_SPKI + key or sig["alg"] != "Ed25519" or sig["canon"] != "jcs":
            raise gn.Refused("the commitment's key_id is not the key its spki names")
        raw = base64.urlsafe_b64decode(sig["value"] + "=" * (-len(sig["value"]) % 4))
        if not verify_strict(key, jcs({k: v for k, v in doc.items() if k != "sig"}), raw):
            raise InvalidSignature
        doc["ask"]["endpoint"], doc["answers_within"], doc["history_cards"]
    except gn.Refused:
        raise
    except (KeyError, TypeError, ValueError, InvalidSignature):
        raise gn.Refused("the commitment is malformed or its signature does not verify") from None


def _dump(doc: dict) -> bytes:
    return (json.dumps(doc, indent=2, sort_keys=True) + "\n").encode()


def check(node_id: str, s: Settings) -> None:
    """Refuse what the loop's checker would refuse of the members a caller sets."""
    if not HEX64.fullmatch(node_id):
        raise gn.Refused("node_id is the node's id in the loop's list: 64 lowercase hex")
    if not DURATION.fullmatch(s.answers_within):
        raise gn.Refused("answers_within is an ISO 8601 duration in days, hours, minutes or seconds, e.g. PT24H")
    if not s.endpoint.strip():
        raise gn.Refused("the endpoint is not empty")
    for name, values in (("bindings", s.bindings), ("subjects", s.subjects), ("derivations", s.derivations)):
        if not values or not all(TOKEN.fullmatch(v) for v in values):
            raise gn.Refused(f"{name} are lowercase names, e.g. evidencebook/respond")
    if s.relays:
        seen = set()
        for url in s.relays:
            m = RELAY.fullmatch(url)
            if not m or m.group("port") == "443" or m.group("path") == "/":
                raise gn.Refused(f"relay {url!r} is not wss://host[:port][/path] with a lowercase host, "
                                 "no default port and no bare /")
            if url in seen:
                raise gn.Refused(f"relay {url!r} is listed twice")
            seen.add(url)
        if not isinstance(s.poll_interval, int) or isinstance(s.poll_interval, bool) or s.poll_interval <= 0:
            raise gn.Refused("poll_interval is a positive whole number of seconds")
        if seconds(s.answers_within) < s.poll_interval:
            raise gn.Refused(f"answers_within ({s.answers_within}) is shorter than the poll interval "
                             f"({s.poll_interval}s): a node cannot answer faster than it looks")


def build(node: gn.Node, node_id: str = "", settings: Settings | None = None,
          now: datetime | None = None) -> tuple[dict, bytes]:
    """The node's commitment and its policy file's bytes, both signed by the
    node key. ``node_id`` is the node's id in the loop's list (its key id when
    empty)."""
    s = settings or Settings()
    node_id = node_id or node.key_id
    check(node_id, s)
    policy_bytes = _dump(_signed(node, {"profile": POLICY_PROFILE, "key_id": node.key_id, "policy": s.policy}))
    ask = {"endpoint": s.endpoint, "bindings": list(s.bindings)}
    if s.relays:
        ask["nostr"] = {"mailbox_key": node.mailbox_key, "relays": list(s.relays)}
    # The card is the profile's history_card/2 reply (a staple's reply, the answer to the holder's own request over
    # its cadence checkpoints), as of the newest tick. The commitment's checkpoint is taken from the card, not read
    # again, so it is the card's anchor whatever ticks meanwhile.
    staple = node._run("standard-history", "staple")["staple"]
    card = json.dumps(staple["reply"], sort_keys=True, separators=(",", ":")).encode()
    artifact = json.loads(base64.urlsafe_b64decode(
        staple["reply"]["artifact"] + "=" * (-len(staple["reply"]["artifact"]) % 4)))
    if not artifact["history"]:
        raise gn.Refused("the History card lists no checkpoint, so there is no checkpoint to commit to")
    stream, statement = artifact["evidence_stream"], bytes.fromhex(artifact["history"][-1]["checkpoint"])
    # Advertising also cuts the node book's checkpoint: the node answers asks from it (loop_ask_mailbox's
    # history_card/2 is refused without one). The commitment does not carry it.
    node.checkpoint(gn.NODE_BOOK)
    at = (now or datetime.now(timezone.utc)).astimezone(timezone.utc)
    doc = {
        "profile": PROFILE,
        "node_id": node_id,
        "key_id": node.key_id,
        "spki": _b64(ED25519_SPKI + bytes.fromhex(node.key_id)),
        "issued_at": at.strftime("%Y-%m-%dT%H:%M:%SZ"),
        "ask": ask,
        "answers": {"subjects": list(s.subjects), "derivations": list(s.derivations)},
        "lcap": {"policy_digest": hashlib.sha256(policy_bytes).hexdigest(),
                 "policy_uri": f"policies/{node_id}.json",
                 "predicate_classes": list(s.predicate_classes)},
        "checkpoint": {"sha256": hashlib.sha256(statement).hexdigest(), "bytes": _b64(statement)},
        "human_gated": s.human_gated,
        "answers_within": s.answers_within,
        "history_cards": [{
            "stream": stream,
            "community": COMMUNITY,
            "checkpoint_key": _b64url(ED25519_SPKI + bytes.fromhex(node.checkpoint_key_id)),
            "derivation": "history_card/2",
            "sha256": hashlib.sha256(card).hexdigest(),
            "bytes": _b64(card),
        }],
    }
    return _signed(node, doc), policy_bytes


def write(out_dir: str | Path, doc: dict, policy_bytes: bytes) -> tuple[Path, Path]:
    """Write ``<node_id>.json`` and ``policies/<node_id>.json`` under
    ``out_dir``, laid out as they go under the loop's ``nodes/commitments/``."""
    out = Path(out_dir).expanduser()
    (out / "policies").mkdir(parents=True, exist_ok=True)
    commitment, policy = out / f"{doc['node_id']}.json", out / "policies" / f"{doc['node_id']}.json"
    commitment.write_bytes(_dump(doc))
    policy.write_bytes(policy_bytes)
    return commitment, policy

