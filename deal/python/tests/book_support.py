# SPDX-License-Identifier: Apache-2.0
"""A book, its keys and a clock for the tests of what this package adds."""
from __future__ import annotations

import hashlib
from datetime import datetime, timedelta, timezone

from agent_action_capsule.canonical import jcs

import capsule_evidence_store as eb

START = datetime(2026, 10, 1, tzinfo=timezone.utc)


def key(label: str) -> eb.Ed25519Signer:
    return eb.Ed25519Signer(hashlib.sha256(label.encode()).digest())


class Clock:
    def __init__(self) -> None:
        self.at = START

    def __call__(self) -> datetime:
        self.at += timedelta(seconds=1)
        return self.at


def book(clock: Clock, name: str = "b", store: eb.Store | None = None, **kwargs) -> eb.Book:
    # The suites assert the specific reasons; an empty policy is uniform (#225).
    kwargs.setdefault("responder", eb.ResponderPolicy(refusal_policy=eb.REFUSAL_POLICY_SPECIFIC))
    return eb.Book(name, f"{name}-operator", signer=key(f"{name} signer"), log_id=f"{name}-log",
                   log_key=key(f"{name} log"), store=store, now=clock, **kwargs)


def keys_of(b: eb.Book) -> eb.ResponderKeys:
    return eb.ResponderKeys(signer=b.key_id, checkpoint=b.checkpoints()[-1].key_id)


PEERS = eb.RespondOptions(authenticated_requester="alice", policy=eb.SharePolicy(history_segments="peers"))


def resign(envelope: dict, signer: eb.Ed25519Signer) -> bytes:
    signed = ("profile", "request_digest", "subject", "derivation", "anchor", "artifact_digest", "verification",
              "responder", "issued_at")
    envelope["sig"] = signer.sign(jcs({k: envelope[k] for k in signed if k in envelope})).hex()
    return jcs(envelope)
