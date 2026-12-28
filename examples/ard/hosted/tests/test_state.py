# SPDX-License-Identifier: Apache-2.0
import logging
import os
from pathlib import Path

import pytest

import state


def make_home(home: Path, seller="alder"):
    (home / seller / "deal").mkdir(parents=True)
    seed = home / seller / "deal" / "signing.seed"
    seed.write_text("SECRET-SEED-BYTES")
    seed.chmod(0o600)
    prof = home / seller / ".config" / "capsule" / "profiles"
    prof.mkdir(parents=True)
    (prof / f"ard-{seller}.yaml").write_text(f"signing_seed_file: {seed}\n")
    (home / "stage" / "wire" / seller).mkdir(parents=True)
    (home / "stage" / "wire" / seller / "seed-note.txt").write_text("{}")
    (home / "stage" / "commitments").mkdir(parents=True)
    (home / "stage" / "commitments" / f"{seller}.json").write_text("{}")
    # another party's key sits in the same seed home and must never be packed
    (home / "adjudicator" / "deal").mkdir(parents=True)
    (home / "adjudicator" / "deal" / "signing.seed").write_text("ADJUDICATOR-KEY")


def test_pack_holds_only_the_sellers_files_and_keeps_modes(tmp_path):
    make_home(tmp_path / "h")
    data = state.pack(tmp_path / "h", state.seller_paths("alder"))
    assert b"ADJUDICATOR-KEY" not in data
    state.unpack(data, tmp_path / "r")
    seed = tmp_path / "r" / "alder" / "deal" / "signing.seed"
    assert seed.read_text() == "SECRET-SEED-BYTES" and seed.stat().st_mode & 0o777 == 0o600
    assert not (tmp_path / "r" / "adjudicator").exists()


def test_restore_at_another_path_rewrites_the_profile_root(tmp_path):
    make_home(tmp_path / "a")
    data = state.pack(tmp_path / "a", state.seller_paths("alder"))
    state.unpack(data, tmp_path / "b")
    yaml = (tmp_path / "b" / "alder" / ".config" / "capsule" / "profiles" / "ard-alder.yaml").read_text()
    assert str(tmp_path / "b") in yaml and str(tmp_path / "a") not in yaml


def test_unpack_refuses_a_path_out_of_the_folder(tmp_path):
    import io, tarfile
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w") as t:
        info = tarfile.TarInfo("../escape")
        info.size = 1
        t.addfile(info, io.BytesIO(b"x"))
    with pytest.raises(Exception):
        state.unpack(buf.getvalue(), tmp_path / "r")
    assert not (tmp_path / "escape").exists()


def test_base_is_create_only_and_a_second_seed_cannot_replace_it(tmp_path):
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "h")
    state.Book(store, "alder", tmp_path / "h").publish_base()
    first = store.get("base/alder.tar")[0]
    (tmp_path / "h" / "alder" / "deal" / "signing.seed").write_text("A-NEW-IDENTITY")
    with pytest.raises(state.Conflict):
        state.Book(store, "alder", tmp_path / "h").publish_base()
    assert store.get("base/alder.tar")[0] == first  # still the first seed's bytes
    got = state.Book(store, "alder", tmp_path / "r")
    got.restore()
    assert (tmp_path / "r" / "alder" / "deal" / "signing.seed").read_text() == "SECRET-SEED-BYTES"


def test_restore_prefers_the_books_own_object_and_a_stale_writer_loses(tmp_path):
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "h")
    state.Book(store, "alder", tmp_path / "h").publish_base()
    a = state.Book(store, "alder", tmp_path / "a", "fork/alder/k.tar")
    assert a.restore() == "base" and not a.exists()
    (tmp_path / "a" / "stage" / "wire" / "alder" / "deal-00000002.offer.json").write_text("{}")
    a.snapshot()
    b = state.Book(store, "alder", tmp_path / "b", "fork/alder/k.tar")
    assert b.restore() == "own"
    assert (tmp_path / "b" / "stage" / "wire" / "alder" / "deal-00000002.offer.json").is_file()
    b.snapshot()  # b wrote after a: a is now stale
    assert a.stale()
    with pytest.raises(state.Conflict):
        a.snapshot()


def test_no_file_content_reaches_a_log(tmp_path, caplog):
    caplog.set_level(logging.DEBUG)
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "h")
    b = state.Book(store, "alder", tmp_path / "h")
    b.publish_base()
    b.restore()
    b.snapshot()
    assert "SECRET-SEED-BYTES" not in caplog.text


def test_restore_without_a_seed_says_so(tmp_path):
    with pytest.raises(FileNotFoundError, match="seed job"):
        state.Book(state.LocalStore(tmp_path / "b"), "alder", tmp_path / "h").restore()


def test_generation_reads_do_not_race_writes(tmp_path):
    import threading
    store = state.LocalStore(tmp_path / "b")
    stop, errs = threading.Event(), []

    def writer():
        gen = 0
        while not stop.is_set():
            gen = store.put("x", b"1", gen)

    def reader():
        for _ in range(2000):
            try:
                store.generation("x")
            except Exception as exc:  # noqa: BLE001
                errs.append(exc)
                return
    w = threading.Thread(target=writer)
    w.start()
    reader()
    stop.set()
    w.join()
    assert not errs


def test_the_bucket_calls_are_bounded_and_keep_the_librarys_retries(monkeypatch):
    import sys
    import types
    calls = []
    changed = type("PreconditionFailed", (Exception,), {})

    class Blob:
        generation = 7

        def download_as_bytes(self, **kw):
            calls.append(kw)
            return b"{}"

        def upload_from_string(self, data, if_generation_match, **kw):
            calls.append(kw)
            if if_generation_match != 7:
                raise changed()

    bucket = types.SimpleNamespace(get_blob=lambda name, **kw: calls.append(kw) or Blob(), blob=lambda name: Blob())
    storage = types.SimpleNamespace(Client=lambda: types.SimpleNamespace(bucket=lambda b: bucket))
    for name, module in {"google": types.ModuleType("google"), "google.cloud": types.SimpleNamespace(storage=storage),
                         "google.cloud.storage": storage, "google.api_core": types.ModuleType("google.api_core"),
                         "google.api_core.exceptions": types.SimpleNamespace(PreconditionFailed=changed)}.items():
        monkeypatch.setitem(sys.modules, name, module)
    store = state.GcsStore("b")
    assert store.get("x") == (b"{}", 7) and store.generation("x") == 7 and store.put("x", b"{}", 7) == 7
    with pytest.raises(state.Conflict):
        store.put("x", b"{}", 6)
    assert len(calls) == 5 and all(kw["timeout"] == state.GCS_TIMEOUT_S and "retry" not in kw for kw in calls)


def _stored(tmp_path, name, rail, seller="alder"):
    make_home(tmp_path / name, seller)
    if rail is not None:
        (tmp_path / name / seller / "rail").write_text(rail)
    return state.pack(tmp_path / name, state.seller_paths(seller))


@pytest.mark.parametrize("base,live,refused", [("ucp", None, None), ("ucp", "ucp", None), (None, None, "base"), ("fake", None, "base"),
                                               ("ucp", None, "live"), (None, "ucp", "base")])
def test_a_seller_book_not_seeded_in_dollars_is_refused(tmp_path, monkeypatch, base, live, refused):
    """evidencebook#2133: an old msat book, and either mix of an old and a new one, stops the start; nothing is written."""
    import server
    monkeypatch.delenv("ARD_SCENARIO", raising=False)
    store = state.LocalStore(tmp_path / "bucket")
    store.put("base/alder.tar", _stored(tmp_path, "b", base), 0)
    if live is not None or refused == "live":
        store.put("live/alder.tar", _stored(tmp_path, "l", live), 0)
    before = {o: store.generation(o) for o in ("base/alder.tar", "live/alder.tar")}
    if refused:
        with pytest.raises(SystemExit, match=f"{refused}/alder.tar was not seeded in US dollars"):
            server.check_rail(store, "alder")
    else:
        server.check_rail(store, "alder")
    assert {o: store.generation(o) for o in before} == before


def test_a_scenario_b_book_from_before_the_mark_is_still_served(tmp_path, monkeypatch):
    import server
    monkeypatch.setenv("ARD_SCENARIO", "b")
    store = state.LocalStore(tmp_path / "bucket")
    store.put("base/sparrow.tar", _stored(tmp_path, "b", None, "sparrow"), 0)
    server.check_rail(store, "sparrow")
