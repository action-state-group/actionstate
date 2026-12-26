# SPDX-License-Identifier: Apache-2.0
"""Publishing a hosted seller's changed file under the identity it has (``hosted/publish.py``, evidencebook-skills#949):
only the commitment and its policy in the base change, the book still opens, a run that fails part way is finished by
running it again, and a restore takes only that seller's own backup."""
from __future__ import annotations

import hashlib
import io
import json
import os
import sys
import tarfile
from pathlib import Path

import pytest

import cast

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "hosted"))
import publish  # noqa: E402
import state  # noqa: E402

pytestmark = [pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal"),
              pytest.mark.usefixtures("schedule_due")]

OLD_POLICY = {"stranger_safe": ["history_card/2"], "share_deal_file": "counterparty"}


def _seeded(tmp_path: Path, store: state.ObjectStore, name: str, monkeypatch) -> None:
    """A base as the first seed published it: the seller offering ``full_history`` under the earlier policy."""
    import flow
    import party as pt

    old = {**cast.SELLERS[name], "policy": OLD_POLICY,
           "discloses": {**cast.SELLERS[name]["discloses"], "subjects": ["checkpoints", "full_history"]}}
    with monkeypatch.context() as m:
        m.setitem(cast.SELLERS, name, old)
        home = tmp_path / f"seed-{name}"
        pt.Party(home, name).create("node", neutral=True, witness=False)
        flow.SellerAgent(home, name, start=False).party.close()
    state.Book(store, name, home).publish_base()


def _members(data: bytes) -> dict[str, bytes]:
    with tarfile.open(fileobj=io.BytesIO(data)) as t:
        return {m.name: t.extractfile(m).read() for m in t.getmembers() if m.isfile()}


@pytest.fixture
def store(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    return state.LocalStore(tmp_path / "bucket")


def test_only_the_commitment_and_its_policy_change(tmp_path, monkeypatch, store):
    import commitment as cm
    import party as pt

    _seeded(tmp_path, store, "alder", monkeypatch)
    before, gen = store.get("base/alder.tar")
    said = []
    publish.publish(store, ["alder"], said.append)
    after, now = store.get("base/alder.tar")
    old, new = _members(before), _members(after)
    assert old.keys() == new.keys()
    changed = {n for n in old if old[n] != new[n]}
    doc = json.loads(new["stage/commitments/alder.json"])
    policy_name = f"stage/commitments/{doc['lcap']['policy_uri']}"
    assert changed == {"stage/commitments/alder.json", policy_name}
    was = json.loads(old["stage/commitments/alder.json"])
    assert doc["key_id"] == was["key_id"] and doc["checkpoint"] == was["checkpoint"] and doc["history_cards"] == was["history_cards"]
    assert doc["answers"]["subjects"] == ["checkpoints"]
    cm.verify(doc)
    assert hashlib.sha256(new[policy_name]).hexdigest() == doc["lcap"]["policy_digest"]
    assert json.loads(new[policy_name])["policy"] == cast.SELLERS["alder"]["policy"]
    assert store.get(f"backup/alder-{gen}.tar")[0] == before and now > gen
    state.unpack(after, tmp_path / "restored")  # the book in the published base still opens
    assert pt.Party(tmp_path / "restored", "alder").key_id == doc["key_id"]

    publish.publish(store, ["alder"], said.append)  # again: nothing to write
    assert store.get("base/alder.tar")[1] == now and "nothing written" in said[-1]


@pytest.mark.parametrize("landed", [False, True])
def test_a_run_that_fails_on_the_second_seller_is_finished_by_running_it_again(tmp_path, monkeypatch, store, landed):
    for name in ("alder", "kestrel"):
        _seeded(tmp_path, store, name, monkeypatch)
    put, failed = store.put, []

    def fail_once(name, data, if_generation_match):
        if name == "base/kestrel.tar" and not failed:
            failed.append(name)
            if landed:
                put(name, data, if_generation_match)  # the write is there although its answer is lost
            raise TimeoutError("no answer")
        return put(name, data, if_generation_match)

    monkeypatch.setattr(store, "put", fail_once)
    said = []
    with pytest.raises(TimeoutError):
        publish.publish(store, ["alder", "kestrel"], said.append)
    assert "kestrel: publishing FAILED" in said[-1] and "Published by this run: alder." in said[-1]
    backup = next(line.rsplit(" ", 1)[1] for line in said if line.startswith("kestrel: writing the base"))
    publish.publish(store, ["alder", "kestrel"], said.append)
    if landed:  # what the two runs printed is enough to undo the write whose answer was lost
        assert f"nothing written (base generation {store.get('base/kestrel.tar')[1]})" in said[-1]
        publish.restore(store, "kestrel", backup, store.get("base/kestrel.tar")[1])
        assert store.get("base/kestrel.tar")[0] == store.get(backup)[0]
        publish.publish(store, ["kestrel"], said.append)
    for name in ("alder", "kestrel"):
        doc = json.loads(_members(store.get(f"base/{name}.tar")[0])[f"stage/commitments/{name}.json"])
        assert doc["answers"]["subjects"] == ["checkpoints"]


def test_a_restore_refuses_a_base_written_since(tmp_path, monkeypatch, store):
    _seeded(tmp_path, store, "alder", monkeypatch)
    publish.publish(store, ["alder"], lambda line: None)
    data, now = store.get("base/alder.tar")
    store.put("base/alder.tar", data, now)
    backup = next(p.name for p in store.root.iterdir() if p.name.startswith("backup__") and not p.name.endswith(".gen"))
    with pytest.raises(state.Conflict):
        publish.restore(store, "alder", backup.replace("__", "/"), now)


def test_a_restore_takes_only_this_sellers_backup_under_this_identity(tmp_path, monkeypatch, store):
    for name in ("alder", "kestrel"):
        _seeded(tmp_path, store, name, monkeypatch)
    kestrel, gen = store.get("base/kestrel.tar")[0], store.get("base/alder.tar")[1]
    store.put("backup/kestrel-1.tar", kestrel, 0)
    with pytest.raises(publish.PublishError, match="not a backup of alder"):
        publish.restore(store, "alder", "backup/kestrel-1.tar", gen)
    store.put("backup/alder-9.tar", kestrel, 0)
    with pytest.raises(publish.PublishError, match="no commitment of alder|another identity"):
        publish.restore(store, "alder", "backup/alder-9.tar", gen)
    assert store.get("base/alder.tar")[1] == gen


def test_a_setting_a_fresh_commitment_would_refuse_writes_nothing(tmp_path, monkeypatch, store):
    _seeded(tmp_path, store, "alder", monkeypatch)
    gen = store.get("base/alder.tar")[1]
    bad = {**cast.SELLERS["alder"], "discloses": {**cast.SELLERS["alder"]["discloses"], "answers_within": "PTbad"}}
    monkeypatch.setitem(cast.SELLERS, "alder", bad)
    with pytest.raises(ValueError, match="answers_within"):
        publish.publish(store, ["alder"], lambda line: None)
    assert store.get("base/alder.tar")[1] == gen
