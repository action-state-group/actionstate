"""The store directory's log holds entries and no tree (evidencebook#3324).

The CLL leaf format applies when a tree is committed over a log. ``open_store``
(``guards/history.py``) names none because the history appends entries and never
commits one, so the module's default leaf is never written; this fails if it starts
to. The note is here and not there: the gold-label runs pin that source tree by digest.
"""

from __future__ import annotations

import json

from capsule_engine.events.capsule import build_event_capsule
from capsule_engine.guards.history import LOG_FILE, open_store
from capsule_engine.guards.signing import LocalSigner

SIGNER = LocalSigner(key_id="history-leaf-test", secret=b"history-leaf-test-secret")


def _event(n: int) -> dict:
    return build_event_capsule(
        operator="op", developer="dev", signer=SIGNER, event="probe", detail={"n": n},
        timestamp=f"2026-10-0{n + 1}T00:00:00Z",
    )


def test_a_store_log_commits_no_tree(tmp_path):
    with open_store(tmp_path / "s", signer=SIGNER, create=True) as store:
        store.append(_event(0))
    with open_store(tmp_path / "s", signer=SIGNER) as store:
        store.append(_event(1))
        assert store.size() == 2
        assert store.log.load_cll().size == 0
    lines = [json.loads(line) for line in (tmp_path / "s" / LOG_FILE).read_text(encoding="utf-8").splitlines()]
    assert not [line for line in lines if line["type"] == "cll.commit"]
    assert len([line for line in lines if line["type"] == "entry.append"]) == 2
