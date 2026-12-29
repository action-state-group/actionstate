# SPDX-License-Identifier: Apache-2.0
import json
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


def _stored(tmp_path, name, rail, seller="alder", key="k1"):
    make_home(tmp_path / name, seller)
    (tmp_path / name / "stage" / "commitments" / f"{seller}.json").write_text(json.dumps({"key_id": key}))
    if rail is not None:
        (tmp_path / name / seller / "rail").write_text(rail)
    return state.pack(tmp_path / name, state.seller_paths(seller))


def _serve(tmp_path, monkeypatch, store, seller="alder"):
    """``server.py serve`` as the image runs it, up to the listener; the stores it built its app on (none: it stopped before)."""
    import adjudicator
    import server
    import uvicorn
    built = []
    monkeypatch.setenv("ARD_HOSTED_ROOT", str(tmp_path / "srv"))
    monkeypatch.setenv("ARD_HOSTED_ORIGIN", "http://127.0.0.1:1")
    monkeypatch.delenv("ARD_HOSTED_BOOK", raising=False)
    monkeypatch.setattr(server, "store_from_env", lambda: store)
    monkeypatch.setattr(server, "build_app", lambda name, st, *a: built.append(st))
    monkeypatch.setattr(uvicorn, "run", lambda *a, **k: None)
    for name, value in (("enable", None), ("public_url", None)):
        monkeypatch.setattr(adjudicator, name, lambda value=value: value)
    try:
        server.main(["server.py", "serve", seller])
    except SystemExit as exc:
        return built, str(exc)
    return built, None


OLD = "was not seeded in US dollars"


@pytest.mark.parametrize("base,live,refused", [
    (("ucp", "k1"), None, None), (("ucp", "k1"), ("ucp", "k1"), None), ((None, "k1"), None, f"base/alder.tar {OLD}"),
    (("fake", "k1"), None, f"base/alder.tar {OLD}"), (("ucp", "k1"), (None, "k0"), f"live/alder.tar {OLD}"),
    ((None, "k1"), ("ucp", "k1"), f"base/alder.tar {OLD}"), (("ucp", "k2"), ("ucp", "k1"), "live/alder.tar holds another identity")])
def test_only_a_book_seeded_in_dollars_under_the_bases_key_is_served(tmp_path, monkeypatch, base, live, refused):
    """evidencebook#2133: an old msat book, either mix of an old and a new one, and the live book of the seller before a replacement
    each stop the start before the app is built, and nothing is written."""
    monkeypatch.delenv("ARD_SCENARIO", raising=False)
    store = state.LocalStore(tmp_path / "bucket")
    for which, book in (("base", base), ("live", live)):
        if book:
            store.put(f"{which}/alder.tar", _stored(tmp_path, which, book[0], key=book[1]), 0)
    before = {o: store.generation(o) for o in ("base/alder.tar", "live/alder.tar")}
    built, said = _serve(tmp_path, monkeypatch, store)
    assert (said is None and len(built) == 1) if refused is None else (refused in said and not built)
    assert {o: store.generation(o) for o in before} == before


def test_an_old_book_put_back_while_the_server_runs_is_not_restored(tmp_path, monkeypatch):
    import server
    monkeypatch.delenv("ARD_SCENARIO", raising=False)
    store = state.LocalStore(tmp_path / "bucket")
    store.put("base/alder.tar", _stored(tmp_path, "b", "ucp"), 0)
    (served,), _ = _serve(tmp_path, monkeypatch, store)
    book = state.Book(served, "alder", tmp_path / "home")
    assert book.restore() == "base" and book.snapshot() == store.generation("live/alder.tar")
    store.put("live/alder.tar", _stored(tmp_path, "l", None), store.generation("live/alder.tar"))
    with pytest.raises(server.WrongBook, match=OLD):
        book.restore()
    assert (tmp_path / "home" / "alder" / "rail").read_text() == "ucp"  # refused before the files were replaced


def test_a_scenario_b_book_from_before_the_mark_is_still_served(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_SCENARIO", "b")
    store = state.LocalStore(tmp_path / "bucket")
    store.put("base/sparrow.tar", _stored(tmp_path, "b", None, "sparrow"), 0)
    assert _serve(tmp_path, monkeypatch, store, "sparrow") == ([store], None)


@pytest.mark.parametrize("rail,served", [("ucp", True), ("fake", False)])
def test_what_the_seed_publishes_carries_the_rail_it_was_seeded_on(tmp_path, monkeypatch, rail, served):
    """The real ``seed_one`` and ``serve``, with the parties, their deals and the witness stood in for."""
    import types

    import adjudicator
    import party
    import seed
    import server
    monkeypatch.delenv("ARD_SCENARIO", raising=False)
    monkeypatch.setenv("ARD_RAIL", rail)

    class Party:
        def __init__(self, home, name):
            self.home, self.name = home, name

        def create(self, *a, **k):
            if self.name == "alder":  # the sample buyer's files are never packed
                make_home(self.home, self.name)
            return self

        def add_witness(self):
            pass

    def agent(home, seller, **k):
        (home / "stage" / "commitments" / f"{seller}.json").write_text(json.dumps({"key_id": "k1"}))
        return types.SimpleNamespace(stop=lambda: None)
    monkeypatch.setattr(party, "Party", Party)
    monkeypatch.setattr(party, "witnessed", lambda: False)
    monkeypatch.setattr(adjudicator, "Adjudicator", lambda home: types.SimpleNamespace(create=lambda: types.SimpleNamespace(named=dict)))
    monkeypatch.setattr(seed, "sample_deal", lambda *a: None)
    monkeypatch.setattr(server, "seller_agent_class", lambda: agent)
    store = state.LocalStore(tmp_path / "bucket")
    server.seed_one("alder", tmp_path / "seedhome", store, say=lambda line: None)
    built, said = _serve(tmp_path, monkeypatch, store)
    assert (bool(built), said is None) == (served, served)
