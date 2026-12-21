# SPDX-License-Identifier: Apache-2.0
"""The store under this package's names (capsule-evidence#537): every module of
capsule_evidence_store is the one ``evidencebook.<module>``, none is a copy here,
a range of checkpoints is asked and answered as ``checkpoint_range``, and the
distribution can be published: it requires no direct reference."""
from __future__ import annotations

import importlib
import importlib.metadata
import json
import pkgutil
from pathlib import Path

import capsule_evidence_store
import pytest

import evidencebook as eb
from book_support import PEERS, Clock, book, keys_of

MODULES = sorted(m.name for m in pkgutil.iter_modules(capsule_evidence_store.__path__))


# What the host owns instead of the store (docs/design/standard-history-home.md §4): the staple
# module, whose card check is evidencebook's own, and the names that carry the card's meaning.
OWN_MODULES = {"staple"}
OWN_NAMES = {"staple", "check_staple", "StandardHistorySource", "derive_standard_history"}


def test_every_store_module_is_this_packages_too() -> None:
    assert MODULES
    for name in MODULES:
        module = importlib.import_module(f"evidencebook.{name}")
        if name in OWN_MODULES:
            assert module.__file__.endswith(f"evidencebook/{name}.py"), name
            continue
        assert module is importlib.import_module(f"capsule_evidence_store.{name}"), name


def test_every_store_name_is_this_packages_too() -> None:
    for name in capsule_evidence_store.__all__:
        if name in OWN_NAMES:
            assert getattr(eb, name) is not getattr(capsule_evidence_store, name), name
            continue
        assert getattr(eb, name) is getattr(capsule_evidence_store, name), name
    assert callable(eb.staple) and eb.evidence.__name__ == "evidencebook.evidence"


def test_the_host_names_are_exported_whether_or_not_the_store_lists_them() -> None:
    """``import *`` and ``__all__`` carry the host's own names once, against a store
    that still lists them and one that no longer does."""
    assert len(eb.__all__) == len(set(eb.__all__))
    for name in ("StandardHistorySource", "derive_standard_history"):
        assert name in eb.__all__, name
    scope: dict = {}
    exec("from evidencebook import *", scope)  # noqa: S102
    assert scope["StandardHistorySource"] is eb.StandardHistorySource
    assert scope["derive_standard_history"] is eb.derive_standard_history
    assert scope["check_staple"] is eb.check_staple


def test_no_store_module_is_copied_here() -> None:
    here = Path(eb.__file__).parent
    assert sorted(p.stem for p in here.glob("*.py")) == ["__init__", "evidence", "failure", "row_status", "standard_history", "standard_history_host", "staple"]


def many() -> eb.Book:
    b = book(Clock(), "responder")
    for _ in range(3):
        b.append(eb.Entry("observation", eb.OBSERVED_EVENT))
        b.checkpoint()
    return b


def test_a_checkpoint_range_this_package_asks_for_is_answered() -> None:
    responder, requester = many(), book(Clock(), "requester")
    request = eb.EvidenceRequest(eb.checkpoint_range_subject(1, 2),
                                 eb.Coverage(expected_pin=responder.checkpoints()[-1].anchor_digest))
    out = eb.evidence.ask(requester, request, "r", keys_of(responder),
                          lambda m: responder.respond(m, PEERS)[0].message)
    assert out.state == eb.evidence.ARTIFACT and out.artifact, out.reason


def _range_request(responder: eb.Book, form: str) -> eb.Message:
    pin = responder.checkpoints()[-1].anchor_digest
    return eb.Message((f'{{"coverage":{{"expected_pin":"{pin}"}},"nonce":"n-1","profile":"evidence-interop/0",'
                       f'"subject":{{"{form}":[1,2]}}}}').encode())


def test_a_received_checkpoint_range_is_answered_in_its_form() -> None:
    responder = many()
    reply, _ = responder.respond(_range_request(responder, "checkpoint_range"), PEERS)
    assert reply.envelope is not None, reply.refusal
    assert json.loads(reply.message.octets)["subject"] == {"checkpoint_range": [1, 2]}


def test_a_range_under_the_old_checkpoints_form_is_refused() -> None:
    # evidence request -03 section 3.1 gives a range its own token.
    responder = many()
    reply, _ = responder.respond(_range_request(responder, "checkpoints"), PEERS)
    assert reply.envelope is None and reply.refusal.reason == "request_malformed"


def test_the_distribution_requires_no_direct_reference() -> None:
    # PyPI refuses an upload whose metadata holds one.
    required = importlib.metadata.requires("capsule-evidencebook")
    assert required and not [r for r in required if "@" in r]
