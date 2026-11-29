# SPDX-License-Identifier: Apache-2.0
import json
import os

import pytest

pytest.importorskip("mcp")  # the endpoint is the MCP server's; CI's demo environment has both
if not os.environ.get("ARD_EVIDENCEBOOK"):
    pytest.skip("ARD_EVIDENCEBOOK names the evidencebook checkout the demo imports", allow_module_level=True)

import books as bk  # noqa: E402
import endpoint as ep  # noqa: E402
import state  # noqa: E402
from party import Refused  # noqa: E402
from test_books import FakeAgent, K1, K2  # noqa: E402
from test_state import make_home  # noqa: E402

FROM = json.dumps({"buyer": "maya"})


def make(tmp_path, sample_files=0, **kw):
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "seed")
    for i in range(sample_files):  # the sample deals' own files, in the folder a guest's files go to
        (tmp_path / "seed" / "stage" / "wire" / "alder" / f"deal-{i:08x}.agree.json").write_text("{}")
    (tmp_path / "seed" / "stage" / "cards").mkdir(parents=True)
    (tmp_path / "seed" / "stage" / "cards" / "alder.json").write_text('{"card": "sample"}')
    state.Book(store, "alder", tmp_path / "seed").publish_base()
    base = tmp_path / "inst" / "base"
    state.unpack(store.get("base/alder.tar")[0], base)
    p = bk.BookProvider(store, "alder", tmp_path / "inst", FakeAgent)
    return ep.HostedEndpoint(p, "alder", lambda path: b'{"entries": []}' if path == "/.well-known/ard.json" else None, **kw), p


def test_a_guest_reaches_only_their_own_deals(tmp_path):
    e, _ = make(tmp_path)
    assert e.put("deal-00000001", "from", FROM, K1) == "stored"
    assert e.put("deal-00000002", "from", FROM, K2) == "stored"
    assert json.loads(e.files("maya", K1)) == [] and json.loads(e.files("maya", K2)) == []
    with pytest.raises(Refused):  # K2 cannot withdraw or read K1's deal: it has no such deal in its own book
        e.get("deal-00000001", "agree", "maya", K2)


def test_an_unsigned_request_is_refused_before_any_book(tmp_path):
    e, p = make(tmp_path)
    with pytest.raises(Refused, match="not signed"):
        e.put("deal-00000001", "from", FROM, None)
    assert not p._loaded


def test_a_change_to_a_deal_without_a_book_says_start_again(tmp_path):
    e, p = make(tmp_path)
    with pytest.raises(Refused, match="start the deal again"):
        e.put("deal-00000001", "agree", "{}", K1)
    assert json.loads(e.files("maya", K1)) == [] and e.withdraw("deal-00000001", K1) == "unknown"
    assert not p._loaded  # none of these made a book


def test_the_sample_card_for_a_key_without_a_book_and_its_own_after(tmp_path):
    e, p = make(tmp_path)
    assert json.loads(e.ard("/cards/alder.json", K1)) == {"card": "sample"}
    e.put("deal-00000001", "from", FROM, K1)
    (p._loaded[K1].book.home / "stage" / "cards" / "alder.json").write_text('{"card": "after K1 deal"}')
    assert "after" in e.ard("/cards/alder.json", K1)
    assert json.loads(e.ard("/cards/alder.json", K2)) == {"card": "sample"}  # another guest's card is the sample one
    assert e.ard("/.well-known/ard.json", K2) == '{"entries": []}'


def test_the_per_book_deal_cap_counts_the_guests_deals_only(tmp_path):
    e, _ = make(tmp_path)
    for i in range(ep.MAX_DEALS_PER_BOOK):
        e.put(f"deal-0000000{i}", "from", FROM, K1)
    with pytest.raises(Refused, match="at most"):
        e.put("deal-000000aa", "from", FROM, K1)
    e.put("deal-00000001", "from", FROM, K1)  # an existing deal of the book is not a new one


def test_the_per_key_rate_answers_busy(tmp_path):
    import hostlimits
    e, _ = make(tmp_path, key_limiter=hostlimits.RateLimiter(2))
    e.files("maya", K1)
    e.files("maya", K1)
    with pytest.raises(Refused, match="busy, retry later"):
        e.files("maya", K1)
    e.files("maya", K2)  # another key has its own allowance


def test_the_sample_historys_files_do_not_count_against_a_guests_file_cap(tmp_path):
    e, _ = make(tmp_path, sample_files=ep.MAX_FILES_PER_BOOK + 5)
    assert e.put("deal-ffffff01", "from", FROM, K1) == "stored"


def test_the_per_book_file_cap_refuses_the_next_file(tmp_path):
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    wire = p._loaded[K1].book.home / "stage" / "wire" / "alder"
    for i in range(ep.MAX_FILES_PER_BOOK):
        (wire / f"deal-00000001.stuff{i}.json").write_text("{}")
    with pytest.raises(Refused, match="at most"):
        e.put("deal-00000001", "offer", json.dumps({"key_id": K1}), K1)
