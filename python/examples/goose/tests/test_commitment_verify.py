# SPDX-License-Identifier: Apache-2.0
"""The counterparty's check of a node's published commitment: ``capsulectl-deal verify --history``, run on the
counterparty's own profile under the publisher's two keys (evidencebook#1462).

A commitment staples a reply and no request, so it never answers a request of the reader's: the most it reaches is
exit 3 with nothing failed, ``request_binding`` NOT_PRESENT and ``caller_invariance`` NOT_CHECKED."""
from __future__ import annotations

import base64
import hashlib
import json
import os
import subprocess
from pathlib import Path

import pytest
from conftest import _have

import commitment as cm
import goose_node as gn

# Only the plugin: no deal is agreed, so capsule-engine is not needed.
pytestmark = pytest.mark.skipif(not _have("GOOSE_CAPSULECTL_DEAL", "capsulectl-deal"),
                                reason="capsulectl-deal is not installed (GOOSE_CAPSULECTL_DEAL)")
NOT_A_PASS = {"request_binding": "NOT_PRESENT", "caller_invariance": "NOT_CHECKED"}


def stamp(node: gn.Node) -> None:
    """A cadence checkpoint at once, off the five-minute schedule (``deal tick --now``, for tests)."""
    node._run("tick", "--now")


@pytest.fixture
def nodes(_offline, tmp_path):
    """A buyer and a seller with two cadence checkpoints each, so the card's last checkpoint is not its first.
    Opened after ``_offline``: a node opened before it takes the public witness."""
    opened = {}
    for name in ("buyer", "seller"):
        node = gn.Node.open(tmp_path / name, operator=f"goose-{name}")
        node.note(gn.JOINED, {"operator": node.operator, "key_id": node.key_id}, once="key_id")
        stamp(node)
        node.note(gn.ADMITTED, {"peer": "c" * 64, "decision": "GO"}, once="peer")
        stamp(node)
        opened[name] = node
    yield opened
    for node in opened.values():
        node.close()


def verify_history(reader: gn.Node, publisher: gn.Node, file: Path) -> tuple[int, dict]:
    env = {**os.environ, "HOME": str(reader.home), "XDG_CONFIG_HOME": str(reader.home / ".config")}
    done = subprocess.run([reader.ctl.binary, "--profile", reader.ctl.profile, "verify", "--history", str(file),
                           "--counterparty-key", publisher.key_id, "--checkpoint-key", publisher.checkpoint_key_id],
                          capture_output=True, text=True, env=env, timeout=120)
    assert done.stdout, done.stderr
    return done.returncode, json.loads(done.stdout)


def card_history(doc: dict) -> list:
    reply = json.loads(base64.b64decode(doc["history_cards"][0]["bytes"]))
    return json.loads(base64.urlsafe_b64decode(reply["artifact"] + "=" * (-len(reply["artifact"]) % 4)))["history"]


@pytest.mark.parametrize("publisher, reader", [("buyer", "seller"), ("seller", "buyer")])
def test_the_counterparty_finds_nothing_failed_in_a_nodes_commitment(nodes, tmp_path, publisher, reader):
    doc, policy = cm.build(nodes[publisher])
    file, _ = cm.write(tmp_path, doc, policy)
    code, report = verify_history(nodes[reader], nodes[publisher], file)
    assert (code, report["findings"]) == (3, []), report
    [staple] = report["staples"]
    assert {k: v for k, v in staple["properties"].items() if v != "PASS"} == NOT_A_PASS
    assert {"checkpoint_anchor", "commitment_signature"} <= staple["properties"].keys()
    # The two checks below are the commitment's own: its stated digest, and that its checkpoint is the card's
    # last (whether the verifier compares those two is capsule-cli#788's question).
    statement = base64.b64decode(doc["checkpoint"]["bytes"])
    assert doc["checkpoint"]["sha256"] == hashlib.sha256(statement).hexdigest()
    history = card_history(doc)
    assert len(history) > 1 and statement.hex() == history[-1]["checkpoint"]


def test_a_later_tick_gives_a_commitment_with_the_later_checkpoint(nodes):
    node = nodes["buyer"]
    before, _ = cm.build(node)
    node.note(gn.ADMITTED, {"peer": "d" * 64, "decision": "NO"}, once="peer")
    stamp(node)
    after, _ = cm.build(node)
    assert after["checkpoint"] != before["checkpoint"]
    assert base64.b64decode(after["checkpoint"]["bytes"]).hex() == card_history(after)[-1]["checkpoint"]


def test_a_commitment_under_a_key_the_capsule_library_refuses():
    key = b"\x01" + bytes(31)
    doc = {"profile": cm.PROFILE, "key_id": key.hex(), "spki": base64.b64encode(cm.ED25519_SPKI + key).decode(),
           "ask": {"endpoint": "book:x"}, "answers_within": "PT1H", "history_cards": [],
           "sig": {"alg": "Ed25519", "canon": "jcs",
                   "value": base64.urlsafe_b64encode(key + bytes(32)).decode().rstrip("=")}}
    with pytest.raises(gn.Refused, match="does not verify"):
        cm.verify(doc)
