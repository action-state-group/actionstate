# SPDX-License-Identifier: Apache-2.0
import json
import os
import time

import pytest

pytest.importorskip("mcp")  # the endpoint is the MCP server's; CI's demo environment has both
if not os.environ.get("ARD_EVIDENCEBOOK"):
    pytest.skip("ARD_EVIDENCEBOOK names the evidencebook checkout the demo imports", allow_module_level=True)

import books as bk  # noqa: E402
import endpoint as ep  # noqa: E402
import hostlimits as limits  # noqa: E402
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
    p = bk.BookProvider(store, "alder", tmp_path / "inst", FakeAgent, mode="shared")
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


def test_a_key_cannot_change_a_deal_that_is_not_its_own(tmp_path):
    e, p = make(tmp_path)
    with pytest.raises(Refused, match="not bound to the key"):
        e.put("deal-00000001", "agree", "{}", K1)  # no deal of this key's
    assert json.loads(e.files("maya", K1)) == []
    assert not any(home_of(p).rglob("deal-00000001.*"))  # nothing was written for it


def test_every_key_reads_the_one_shared_card(tmp_path):
    e, p = make(tmp_path)
    assert json.loads(e.ard("/cards/alder.json", K1)) == {"card": "sample"}  # the seed's card until a deal changes it
    e.put("deal-00000001", "from", FROM, K1)
    (home_of(p) / "stage" / "cards" / "alder.json").write_text('{"card": "after K1 deal"}')
    assert "after" in e.ard("/cards/alder.json", K1)
    assert "after" in e.ard("/cards/alder.json", K2)  # the seller's one record counts every guest's deal
    assert e.ard("/.well-known/ard.json", K2) == '{"entries": []}'


def test_the_per_key_rate_answers_busy(tmp_path):
    import hostlimits
    e, _ = make(tmp_path, key_limiter=hostlimits.RateLimiter(2))
    e.files("maya", K1)
    e.files("maya", K1)
    with pytest.raises(Refused, match="busy, retry later"):
        e.files("maya", K1)
    e.files("maya", K2)  # another key has its own allowance




def home_of(p):
    return p._loaded["shared"].book.home


def test_guests_share_one_book_and_see_only_their_own_deals(tmp_path):
    """The shared book holds every guest's deal (each counted on the one card); a guest's deal_list and deal_get reach only its own."""
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    e.put("deal-00000002", "from", FROM, K2)
    assert len(p._loaded) == 1  # one book, not one per guest
    (home_of(p) / "stage" / "outbox" / "alder" / "maya").mkdir(parents=True, exist_ok=True)
    for deal in ("deal-00000001", "deal-00000002"):
        (home_of(p) / "stage" / "outbox" / "alder" / "maya" / f"{deal}.agree.json").write_text(json.dumps({"deal": deal}))
    assert [d["deal_id"] for d in json.loads(e.files("maya", K1))] == ["deal-00000001"]
    assert [d["deal_id"] for d in json.loads(e.files("maya", K2))] == ["deal-00000002"]
    assert json.loads(e.get("deal-00000001", "agree", "maya", K1)) == {"deal": "deal-00000001"}
    with pytest.raises(Refused):  # K2 cannot read K1's file
        e.get("deal-00000001", "agree", "maya", K2)
    assert e.withdraw("deal-00000001", K2) == "unknown"  # nor take K1's offer back (and it is not told from no deal)


def test_a_key_may_start_three_deals_a_day(tmp_path):
    e, _ = make(tmp_path)
    for i in range(ep.MAX_DEALS_PER_KEY_DAY):
        e.put(f"deal-0000000{i}", "from", FROM, K1)
    with pytest.raises(Refused, match="takes 3 deals in 24 hours from one buyer"):
        e.put("deal-000000aa", "from", FROM, K1)
    e.put("deal-0000000b", "from", FROM, K2)  # another key is not held back
    e.put("deal-00000000", "from", FROM, K1)  # a deal it already has is not a new one


def test_the_per_key_day_window_slides(tmp_path):
    e, p = make(tmp_path)
    for i in range(ep.MAX_DEALS_PER_KEY_DAY):
        e.put(f"deal-0000000{i}", "from", FROM, K1)
    ep._caps(home_of(p), "alder", "from", "deal-000000aa", K1, now=time.time() + ep.DAY_S + 5)  # a day later: allowed


def _offer(p, deal):  # a deal counts against the limit once the seller accepted it (its `agreed` mark, written for a verified offer only)
    (home_of(p) / "alder" / "handled").mkdir(parents=True, exist_ok=True)
    (home_of(p) / "alder" / "handled" / f"{deal}.agreed").write_text("")


def test_the_shared_book_stops_at_its_guest_deal_limit_with_a_plain_line(tmp_path, monkeypatch):
    monkeypatch.setattr(ep, "MAX_GUEST_DEALS", 2)
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    e.put("deal-00000002", "from", FROM, K2)
    _offer(p, "deal-00000001")
    _offer(p, "deal-00000002")
    with pytest.raises(Refused, match="has reached its limit of 2 guest deals. A new demo seller, with a new key and fresh records"):
        e.put("deal-00000003", "from", FROM, "c" * 64)
    e.put("deal-00000001", "offer", json.dumps({"record": {"key_id": K1}}), K1)  # a deal already in the book goes on to its end


def test_bare_bindings_do_not_spend_the_deal_limit_and_are_dropped(tmp_path, monkeypatch):
    """A key is free: a `from` that no offer follows must not use up the seller's budget for ever."""
    monkeypatch.setattr(ep, "MAX_GUEST_DEALS", 2)
    e, p = make(tmp_path, starts=limits.NewBooks(per_ip=1000, per_seller=1000))
    for i in range(5):  # five bare bindings from five keys: more than the limit
        e.put(f"deal-0000000{i}", "from", FROM, f"{i:x}" * 64)
    e.put("deal-0000000f", "from", FROM, "d" * 64)  # still not at the limit: none of them is a deal
    wire = home_of(p) / "stage" / "wire" / "alder"
    assert len(list(wire.glob("deal-*.key.bound"))) == 6
    ep._caps(home_of(p), "alder", "from", "deal-000000ff", "e" * 64, now=time.time() + ep.BARE_BINDING_S + 5)
    assert not list(wire.glob("deal-0000000*.key.bound")) and not list(wire.glob("deal-0000000*.from.json"))  # dropped with their files


def test_a_junk_offer_a_key_writes_for_free_is_not_a_deal(tmp_path):
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    e.put("deal-00000001", "offer", json.dumps({"record": {"key_id": K1}}), K1)  # stored, never taken by the seller
    ep._caps(home_of(p), "alder", "from", "deal-00000002", K2, now=time.time() + ep.BARE_BINDING_S + 5)
    assert not (home_of(p) / "stage" / "wire" / "alder" / "deal-00000001.key.bound").exists()  # dropped with its files


def test_a_deal_with_an_offer_is_not_dropped(tmp_path):
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    _offer(p, "deal-00000001")
    ep._caps(home_of(p), "alder", "from", "deal-00000002", K2, now=time.time() + 10 * ep.BARE_BINDING_S)
    assert (home_of(p) / "stage" / "wire" / "alder" / "deal-00000001.key.bound").is_file()


def test_deal_starts_are_bounded_per_client_address(tmp_path):
    addr = ["1.1.1.1"]
    e, _ = make(tmp_path, starts=limits.NewBooks(per_ip=2, per_seller=100), address=lambda: addr[0])
    e.put("deal-00000001", "from", FROM, K1)
    e.put("deal-00000002", "from", FROM, K2)
    with pytest.raises(Refused, match="starting too many deals from this address"):
        e.put("deal-00000003", "from", FROM, "c" * 64)
    addr[0] = "2.2.2.2"  # another address (another guest) is not held back
    e.put("deal-00000003", "from", FROM, "c" * 64)


def test_a_full_book_is_the_sellers_not_the_guests(tmp_path):
    e, _ = make(tmp_path)
    with pytest.raises(Refused, match="size limit. A new demo seller, with a new key and fresh records"):
        e._run(K1, True, lambda inner: (_ for _ in ()).throw(ep.state.TooLarge("x")))

def test_a_card_read_is_made_after_a_fresh_stamp_from_the_shared_book(tmp_path):
    """The card a guest reads counts their deal: the agent is asked to stamp first, and the read comes after the round."""
    e, p = make(tmp_path)

    class Stamping(FakeAgent):
        def round(self):
            if getattr(self, "card_now", False):
                self.card_now = False
                (self.home / "stage" / "cards" / "alder.json").write_text('{"card": "after the stamp"}')
    p.make_agent = Stamping
    assert "after the stamp" in e.ard("/cards/alder.json", K1)  # a key with no deal reads the shared book's card too
    assert "after the stamp" in e.ard("/cards/alder.json", K2)


def test_a_dispute_is_refused_at_the_endpoint_whatever_the_buyer_does(tmp_path):
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    with pytest.raises(Refused, match="The guest run does not include disputes: this is a demo seller."):
        e.put("deal-00000001", "dispute", "{}", K1)
    assert not (home_of(p) / "stage" / "wire" / "alder" / "deal-00000001.dispute.json").exists()


def test_withdrawing_an_unknown_deal_writes_nothing_and_does_not_tell_it_from_another_keys(tmp_path):
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    e.put("deal-00000001", "offer", json.dumps({"record": {"key_id": K1}}), K1)
    wire = home_of(p) / "stage" / "wire" / "alder"
    before = sorted(f.name for f in wire.iterdir())
    for i in range(20):
        assert e.withdraw(f"deal-ffffff{i:02x}", K2) == "unknown"
    assert e.withdraw("deal-00000001", K2) == "unknown"  # another key's deal answers the same
    assert sorted(f.name for f in wire.iterdir()) == before  # no lock file, no marker
    assert e.withdraw("deal-00000001", K1) in ("withdrawn", "already_accepted")  # its own works


def test_a_refused_offer_is_not_an_accepted_deal(tmp_path):
    """The seller writes its `offer` mark for a refused offer too (a wrong price, an unreadable file): that is not an accepted deal."""
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    (home_of(p) / "alder" / "handled").mkdir(parents=True, exist_ok=True)
    (home_of(p) / "alder" / "handled" / "deal-00000001.offer").write_text("rejected")
    (home_of(p) / "alder" / "handled" / "deal-00000001.offer-refusal").write_text("{}")
    ep._caps(home_of(p), "alder", "from", "deal-00000002", K2, now=time.time() + ep.BARE_BINDING_S + 5)
    assert not (home_of(p) / "stage" / "wire" / "alder" / "deal-00000001.key.bound").exists()
    assert not (home_of(p) / "alder" / "handled" / "deal-00000001.offer-refusal").exists()  # goes with the deal's files


def test_two_bindings_made_below_the_limit_cannot_both_be_accepted_past_it(tmp_path, monkeypatch):
    monkeypatch.setattr(ep, "MAX_GUEST_DEALS", 1)
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)  # two bare bindings, made while the book is below its limit
    e.put("deal-00000002", "from", FROM, K2)
    offer = lambda k: json.dumps({"record": {"key_id": k}})  # noqa: E731
    e.put("deal-00000001", "offer", offer(K1), K1)
    _offer(p, "deal-00000001")  # the seller accepts the first: the book is at its limit
    with pytest.raises(Refused, match="has reached its limit of 1 guest deals"):
        e.put("deal-00000002", "offer", offer(K2), K2)  # the second's offer is refused where it would become accepted
    e.put("deal-00000001", "offer", offer(K1), K1)  # the accepted deal goes on (a retry of its file)


def test_an_offer_needs_the_deal_to_have_been_begun_by_a_from(tmp_path):
    e, _ = make(tmp_path)
    with pytest.raises(Refused, match="start the deal again"):
        e.put("deal-00000001", "offer", json.dumps({"record": {"key_id": K1}}), K1)  # offer first: no binding, no allowance spent
    e.put("deal-00000001", "from", FROM, K1)
    e.put("deal-00000001", "offer", json.dumps({"record": {"key_id": K1}}), K1)


def test_an_offer_arriving_after_its_binding_expired_is_refused_not_stranded(tmp_path, monkeypatch):
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    real = time.time
    monkeypatch.setattr(ep.time, "time", lambda: real() + ep.BARE_BINDING_S + 5)  # the connection was down for 15 minutes
    with pytest.raises(Refused, match="start the deal again"):
        e.put("deal-00000001", "offer", json.dumps({"record": {"key_id": K1}}), K1)


def test_a_payment_the_seller_could_not_read_comes_back_as_a_plain_refusal(tmp_path):
    """The seller's agent marks a file it cannot read 'rejected' in the round that runs with the request: say so in that answer."""
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    handled = home_of(p) / "alder" / "handled"
    handled.mkdir(parents=True, exist_ok=True)
    (handled / "deal-00000001.paid").write_text("rejected")
    with pytest.raises(Refused, match="This demo seller could not read your payment, so it did not accept it. No money moved"):
        e.put("deal-00000001", "paid", json.dumps({"record": {"key_id": K1}}), K1)
    (handled / "deal-00000001.paid").write_text("")  # taken: no refusal
    e.put("deal-00000001", "paid", json.dumps({"record": {"key_id": K1}}), K1)


def _bound_at(p, deal, t):
    f = home_of(p) / "stage" / "wire" / "alder" / f"{deal}.key.bound"
    os.utime(f, (t, t))


def _snapshot(home):
    return {str(f.relative_to(home)): (f.read_bytes(), f.stat().st_mtime) for f in sorted(home.rglob("*")) if f.is_file()}


def test_the_allowance_counts_what_the_limit_decides_by(tmp_path):
    """#678: the read says what `_caps` would decide for this key's next deal: its own deals bound in the last 24 hours, a bare
    binding only while it is young, never another key's."""
    e, p = make(tmp_path, starts=limits.NewBooks(per_ip=1000, per_seller=1000))
    now = time.time()
    assert json.loads(e.allowance(K1)) == {"limit": 3, "window_s": ep.DAY_S, "remaining": 3, "oldest_leaves_at": None, "refusal": None}
    e.put("deal-00000001", "from", FROM, K1)
    _offer(p, "deal-00000001")
    _bound_at(p, "deal-00000001", now - 3600)
    e.put("deal-00000009", "from", FROM, K2)  # another key's deal is not counted
    _offer(p, "deal-00000009")
    got = json.loads(e.allowance(K1))
    assert got["remaining"] == 2 and got["refusal"] is None and abs(got["oldest_leaves_at"] - (now - 3600 + ep.DAY_S)) < 2
    e.put("deal-00000002", "from", FROM, K1)  # a bare binding, still young: counted, as _caps counts it
    assert json.loads(e.allowance(K1))["remaining"] == 1
    _bound_at(p, "deal-00000002", now - ep.BARE_BINDING_S - 60)  # past 15 minutes with no offer: _caps would drop it first
    assert json.loads(e.allowance(K1))["remaining"] == 2
    e.put("deal-00000003", "from", FROM, K1)
    _offer(p, "deal-00000003")
    e.put("deal-00000004", "from", FROM, K1)
    _offer(p, "deal-00000004")
    got = json.loads(e.allowance(K1))
    assert got["remaining"] == 0 and got["refusal"] == ep.KEY_LINE.format(n=3)
    with pytest.raises(Refused, match="takes 3 deals in 24 hours"):  # the decision agrees with the read
        ep._caps(home_of(p), "alder", "from", "deal-00000005", K1)
    _bound_at(p, "deal-00000001", now - ep.DAY_S - 5)  # the oldest left the 24 hours: one free again, for both
    got = json.loads(e.allowance(K1))
    assert got["remaining"] == 1 and got["refusal"] is None
    ep._caps(home_of(p), "alder", "from", "deal-00000005", K1)


def test_a_stalled_binding_is_counted_from_the_sellers_binding_time(tmp_path):
    """Codex's P1 on #677: a deal bound 23 h 50 min ago whose first acknowledgement came hours later. The buyer's own records call it
    recent; the seller's count, from the binding, lets it go ten minutes later, and says so."""
    e, p = make(tmp_path)
    now = time.time()
    for i, age in enumerate((ep.DAY_S - 600, 3600, 60)):
        e.put(f"deal-0000000{i}", "from", FROM, K1)
        _offer(p, f"deal-0000000{i}")
        _bound_at(p, f"deal-0000000{i}", now - age)
    got = json.loads(e.allowance(K1))
    assert got["remaining"] == 0 and abs(got["oldest_leaves_at"] - (now + 600)) < 2
    assert ep.allowance(home_of(p), "alder", K1, now + 601)["refusal"] is None
    ep._caps(home_of(p), "alder", "from", "deal-000000aa", K1, now=now + 601)  # and the decision takes it


def test_the_allowance_reports_the_book_full_while_the_key_has_deals_left(tmp_path, monkeypatch):
    """A key with deals left can still be refused a new one when the shared book is full: the read says that sentence."""
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    _offer(p, "deal-00000001")
    monkeypatch.setattr(ep, "MAX_GUEST_DEALS", 1)
    got = json.loads(e.allowance(K2))  # another key, none of its own deals: the book itself is full
    assert got["remaining"] == 3 and got["refusal"] == ep.LIMIT_LINE.format(n=1)


def test_the_allowance_read_changes_no_deal(tmp_path):
    """The read binds, prunes and writes nothing of any deal: a bare binding past 15 minutes stays until a deal call prunes it."""
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    _bound_at(p, "deal-00000001", time.time() - ep.BARE_BINDING_S - 60)
    wire = home_of(p) / "stage" / "wire"
    before = _snapshot(wire)
    for key in (K1, K2, "c" * 64):
        e.allowance(key)
    assert _snapshot(wire) == before


def test_an_unsigned_allowance_read_is_refused(tmp_path):
    e, _ = make(tmp_path)
    with pytest.raises(Refused, match="not signed"):
        e.allowance(None)


def test_a_key_with_no_book_has_its_whole_allowance(tmp_path):
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "seed")
    state.Book(store, "alder", tmp_path / "seed").publish_base()
    state.unpack(store.get("base/alder.tar")[0], tmp_path / "inst" / "base")
    p = bk.BookProvider(store, "alder", tmp_path / "inst", FakeAgent, mode="fork")
    e = ep.HostedEndpoint(p, "alder", lambda path: None)
    got = json.loads(e.allowance(K1))
    assert got["remaining"] == 3 and got["refusal"] is None
    assert store.get(f"fork/alder/{K1}.tar") is None  # the read made no book for it


def test_the_allowance_counts_an_offer_the_requests_own_round_takes(tmp_path, monkeypatch):
    """Codex on #678: the request runs one round of the seller, which may accept a pending offer: the read is taken after it."""
    import test_books
    monkeypatch.setattr(ep, "MAX_GUEST_DEALS", 1)
    e, p = make(tmp_path)
    e.put("deal-00000002", "from", FROM, K2)  # another guest's offer, not yet taken
    monkeypatch.setattr(test_books.FakeAgent, "round", lambda self: _offer(p, "deal-00000002"))  # this round takes it
    assert json.loads(e.allowance(K1))["refusal"] == ep.LIMIT_LINE.format(n=1)


def test_the_files_a_key_holds_never_refuse_a_deal(tmp_path):
    """#678 (Sherlock2): the per-key file cap is gone. It counted a key's files for the book's life, so it refused the key for good and
    cut a deal off mid-way; the files are bounded by the deals (one file of each kind, a deal; 3 deals a day; 100 in the book)."""
    e, p = make(tmp_path)
    e.put("deal-00000001", "from", FROM, K1)
    _offer(p, "deal-00000001")
    wire = home_of(p) / "stage" / "wire" / "alder"
    for i in range(80):  # more files than the old cap of 60, in a deal of the key's
        (wire / f"deal-00000001.stuff{i}.json").write_text("{}")
    assert json.loads(e.allowance(K1))["refusal"] is None
    ep._caps(home_of(p), "alder", "from", "deal-00000002", K1)  # a new deal is taken
    ep._caps(home_of(p), "alder", "paid", "deal-00000001", K1)  # and the deal under way goes on
    assert not hasattr(ep, "MAX_FILES_PER_KEY")


def test_a_hosted_sellers_ucp_profile_names_its_public_https_address(tmp_path):
    """evidencebook#2011: the buyer reaches a hosted seller through its public name, so its profile must say so, not 127.0.0.1."""
    import json

    from ucp import profile

    e, _ = make(tmp_path, public_hosts=("alder.example",))
    got = json.loads(e.ard(profile.WELL_KNOWN, K1))
    assert profile.mcp_endpoint(got) == "https://alder.example/mcp"
    # a hosted seller of the demo catalog still answers its other public pages as before
    assert e.ard("/.well-known/ard.json", K1) == '{"entries": []}'
