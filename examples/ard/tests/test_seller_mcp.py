# SPDX-License-Identifier: Apache-2.0
"""A seller's MCP endpoint and the buyer's link to it, over real HTTP on 127.0.0.1 (no network, no capsulectl): what a
buyer puts, lists, gets and withdraws, and what it never touches."""
import logging
import json
import os
import threading
import time

import pytest
from pathlib import Path

import link
import seller_mcp
import wire
from party import Refused

@pytest.fixture(autouse=True)
def _quick_send(monkeypatch):
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")  # the transport under test (the suite's default is the shared folder)
    monkeypatch.setattr(link, "FLUSH_S", 1)  # a send to an endpoint that is down gives up quickly


DEAL = "deal-" + "ab" * 8
OTHER = "deal-" + "cd" * 8


@pytest.fixture()
def endpoint(tmp_path):
    e = seller_mcp.SellerEndpoint(tmp_path, "alder", require_signature=False).start()
    yield e
    e.close()


def _link(tmp_path, endpoint, me="maya"):
    return link.SellerLink(tmp_path, me, lambda seller: endpoint.url if seller == "alder" else None)


def test_put_lands_in_the_sellers_inbox_and_every_buyer_kind_is_taken(tmp_path, endpoint):
    for kind in wire.TO_SELLER:
        body = json.dumps({"buyer": "maya", "kind": kind})
        assert endpoint.put(DEAL, kind, body) == "stored"
        assert wire.path(tmp_path, "alder", DEAL, kind).read_text() == body


@pytest.mark.parametrize("deal_id,kind,content", [
    ("../evil", "offer", "{}"), ("deal-xyz", "offer", "{}"), (DEAL, "act", "{}"), (DEAL, "../x", "{}"),
    (DEAL, "offer", ""), (DEAL, "offer", "not json"), (DEAL, "offer", "[1]"), (DEAL, "offer", "x" * (1 << 20 + 1)),
    (DEAL, "from", "{}"), (DEAL, "from", json.dumps({"buyer": "../x"})), (DEAL, "from", json.dumps({"buyer": "A B"}))])
def test_put_refuses_what_is_not_a_file_of_the_wire(tmp_path, endpoint, deal_id, kind, content):
    with pytest.raises(Refused):
        endpoint.put(deal_id, kind, content)
    assert not list((tmp_path / "stage" / "wire").rglob("*.json")) if (tmp_path / "stage" / "wire").exists() else True


def test_a_put_again_replaces_whole_and_equal_bytes_are_a_no_op(tmp_path, endpoint):
    endpoint.put(DEAL, "statement", '{"a": 1}')
    endpoint.put(DEAL, "statement", '{"a": 1}')
    endpoint.put(DEAL, "statement", '{"a": 2}')
    assert wire.path(tmp_path, "alder", DEAL, "statement").read_text() == '{"a": 2}'
    assert not [p for p in (tmp_path / "stage" / "wire" / "alder").iterdir() if p.name.endswith(".tmp")]


def test_concurrent_puts_to_one_slot_leave_one_writers_complete_bytes(tmp_path, endpoint):
    bodies = [json.dumps({"n": i, "pad": "x" * 5000}) for i in range(12)]
    ts = [threading.Thread(target=endpoint.put, args=(DEAL, "offer", b)) for b in bodies]
    [t.start() for t in ts]
    [t.join() for t in ts]
    assert wire.path(tmp_path, "alder", DEAL, "offer").read_text() in bodies


def test_the_outbox_is_per_buyer_and_lists_only_what_a_seller_hands_a_buyer(tmp_path, endpoint):
    src = tmp_path / "f.json"
    src.write_text('{"k": 1}')
    wire.hand_to_buyer(tmp_path, "alder", "maya", DEAL, "agree", src)
    wire.hand_to_buyer(tmp_path, "alder", "other-buyer", OTHER, "act", src)
    assert [(i["deal_id"], i["kind"]) for i in json.loads(endpoint.files("maya"))] == [(DEAL, "agree")]
    assert [(i["deal_id"], i["kind"]) for i in json.loads(endpoint.files("other-buyer"))] == [(OTHER, "act")]
    assert endpoint.get(DEAL, "agree", "maya") == '{"k": 1}'
    with pytest.raises(Refused):
        endpoint.get(DEAL, "agree", "other-buyer")  # that buyer's outbox has no such file
    with pytest.raises(Refused):
        endpoint.get(DEAL, "offer", "maya")  # not a seller-to-buyer kind
    with pytest.raises(Refused):
        endpoint.files("../x")


def test_the_buyers_link_puts_and_fetches_over_http(tmp_path, endpoint):
    lk = _link(tmp_path, endpoint)
    assert lk.put("alder", DEAL, "from", b'{"buyer": "maya"}') is True
    assert lk.put("alder", DEAL, "offer", b'{"o": 1}') is True
    assert wire.path(tmp_path, "alder", DEAL, "offer").read_text() == '{"o": 1}'
    assert lk.sent("alder", DEAL, "offer") and lk.queued() == 0
    src = tmp_path / "a.json"
    src.write_text('{"agreed": true}')
    wire.hand_to_buyer(tmp_path, "alder", "maya", DEAL, "agree", src)
    assert not wire.path(tmp_path, "maya", DEAL, "agree").exists()  # not in her inbox until she syncs
    got = lk.wait("alder", DEAL, "agree", 5)
    assert got.read_text() == '{"agreed": true}' and got == wire.path(tmp_path, "maya", DEAL, "agree")


def test_a_wait_picks_up_a_file_that_arrives_later_in_the_deadline(tmp_path, endpoint):
    lk = _link(tmp_path, endpoint)
    src = tmp_path / "a.json"
    src.write_text("{}")
    threading.Timer(1.0, wire.hand_to_buyer, (tmp_path, "alder", "maya", DEAL, "act", src)).start()
    t = time.monotonic()
    assert lk.wait("alder", DEAL, "act", 10).is_file() and time.monotonic() - t < 9


def test_a_wait_that_gets_nothing_says_so(tmp_path, endpoint):
    with pytest.raises(Refused, match="no agree from the other side"):
        _link(tmp_path, endpoint).wait("alder", DEAL, "agree", 1)


def test_a_send_to_an_endpoint_that_is_down_stays_queued_and_goes_out_exactly_as_it_was(tmp_path):
    lk = link.SellerLink(tmp_path, "maya", lambda s: "http://127.0.0.1:9/mcp")
    assert lk.put("alder", DEAL, "from", b'{"buyer": "maya"}') is False
    assert lk.put("alder", DEAL, "offer", b'{"o": 1}') is False
    assert lk.queued("alder") == 2 and not lk.sent("alder", DEAL, "from")
    e = seller_mcp.SellerEndpoint(tmp_path, "alder", require_signature=False).start()  # the seller comes up
    try:
        lk.endpoint = lambda s: e.url
        lk.flush("alder", 5)
        assert lk.queued() == 0 and lk.sent("alder", DEAL, "from") and lk.sent("alder", DEAL, "offer")
        assert wire.path(tmp_path, "alder", DEAL, "offer").read_bytes() == b'{"o": 1}'
    finally:
        e.close()


def test_a_queue_survives_the_window_and_keeps_its_order(tmp_path, endpoint):
    down = link.SellerLink(tmp_path, "maya", lambda s: None)
    down.put("alder", DEAL, "ref", b'{"r": 1}')
    down.put("alder", DEAL, "paid", b'{"p": 1}')
    reopened = _link(tmp_path, endpoint)  # a new process, the same home
    reopened.sync("alder")
    assert reopened.queued() == 0
    assert reopened.sent("alder", DEAL, "ref") and reopened.sent("alder", DEAL, "paid")


def test_an_endpoint_refusal_reaches_the_caller_with_its_reason_and_is_not_retried(tmp_path, endpoint):
    lk = _link(tmp_path, endpoint)
    with pytest.raises(Refused, match="did not take the offer: a file is JSON"):
        lk.put("alder", DEAL, "offer", b"not json")
    assert lk.queued() == 0
    [rejected] = (tmp_path / "maya" / "sendq" / "alder").glob("*.rejected")
    assert rejected.read_text() == "a file is JSON"


def test_withdraw_wins_until_the_seller_claims_the_offer(tmp_path, endpoint):
    lk = _link(tmp_path, endpoint)
    lk.put("alder", DEAL, "from", b'{"buyer": "maya"}')
    lk.put("alder", DEAL, "offer", b"{}")
    assert lk.withdraw("alder", DEAL) == "withdrawn"
    assert not wire.path(tmp_path, "alder", DEAL, "offer").exists()
    assert wire.claim(tmp_path, "alder", DEAL) is False  # nothing left for the seller to take
    lk.put("alder", OTHER, "offer", b"{}")
    assert wire.claim(tmp_path, "alder", OTHER) is True
    assert lk.withdraw("alder", OTHER) == "already_accepted"
    assert wire.path(tmp_path, "alder", OTHER, "offer").is_file()
    assert lk.withdraw("alder", "deal-" + "ee" * 8) == "unknown"


def test_a_withdraw_when_the_endpoint_cannot_be_asked_is_uncertain(tmp_path):
    lk = link.SellerLink(tmp_path, "maya", lambda s: "http://127.0.0.1:9/mcp")
    assert lk.withdraw("alder", DEAL) == "uncertain"


def test_the_link_opens_nothing_under_the_sellers_folders(tmp_path, endpoint, monkeypatch):
    import builtins
    import os
    opened = []
    real_open, real_stat = builtins.open, os.stat
    guarded = (str(tmp_path / "stage" / "wire" / "alder"), str(tmp_path / "stage" / "outbox"))

    def watch(path):
        if threading.current_thread().name.startswith("MainThread") and str(path).startswith(guarded):
            opened.append(str(path))

    monkeypatch.setattr(builtins, "open", lambda p, *a, **k: (watch(p), real_open(p, *a, **k))[1])
    monkeypatch.setattr(os, "stat", lambda p, *a, **k: (watch(p), real_stat(p, *a, **k))[1])
    lk = _link(tmp_path, endpoint)
    lk.put("alder", DEAL, "from", b'{"buyer": "maya"}')
    lk.sync("alder")
    lk.sent("alder", DEAL, "from")
    assert opened == []


# -- who may call: the buyer's deal key ----------------------------------------------------------------------------

from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey  # noqa: E402

import httpsig  # noqa: E402


def _key(n: int) -> Ed25519PrivateKey:
    return Ed25519PrivateKey.from_private_bytes(bytes([n]) * 32)


KEY_A, KEY_B = _key(1), _key(2)
A, B = httpsig.key_id_of(KEY_A), httpsig.key_id_of(KEY_B)


@pytest.fixture()
def signed(tmp_path):
    e = seller_mcp.SellerEndpoint(tmp_path, "alder").start()
    yield e
    e.close()


def _offer(key_id: str, **more) -> bytes:
    """An offer file as capsulectl-deal writes it (evidencebook xdealv1.Pair): the signer's key_id is in its ``record``."""
    return json.dumps({"record": {"key_id": key_id, "signature": "00"}, "agent_input": {"body": {}}, **more}).encode()


def _signed_link(tmp_path, endpoint, key, me="maya"):
    return link.SellerLink(tmp_path, me, lambda s: endpoint.url if s == "alder" else None, private=key)


def test_a_request_without_a_valid_signature_never_reaches_a_tool(tmp_path, signed):
    lk = _signed_link(tmp_path, signed, None)  # sends unsigned
    assert lk.put("alder", DEAL, "from", b'{"buyer": "maya"}') is False  # a 401 is a failure to deliver, queued
    assert not wire.path(tmp_path, "alder", DEAL, "from").exists()


def test_signatures_verify_and_every_part_is_checked():
    body = b'{"a": 1}'
    h = {k.lower(): v for k, v in httpsig.sign(KEY_A, "POST", "http://127.0.0.1:1/mcp", body, now=1000).items()}
    assert httpsig.verify("POST", "http://127.0.0.1:1/mcp", body, h, now=1000) == A
    for method, uri, b, hh, now in [("GET", "http://127.0.0.1:1/mcp", body, h, 1000),
                                    ("POST", "http://127.0.0.1:2/mcp", body, h, 1000),
                                    ("POST", "http://127.0.0.1:1/mcp", b"{}", h, 1000),
                                    ("POST", "http://127.0.0.1:1/mcp", body, h, 1000 + httpsig.SKEW_S + 1),
                                    ("POST", "http://127.0.0.1:1/mcp", body, {**h, "signature-input": h["signature-input"].replace(A, B)}, 1000),
                                    ("POST", "http://127.0.0.1:1/mcp", body, {k: v for k, v in h.items() if k != "signature"}, 1000)]:
        with pytest.raises(httpsig.BadSignature):
            httpsig.verify(method, uri, b, hh, now=now)


def test_the_first_offer_binds_the_deal_to_the_key_that_signed_it(tmp_path, signed):
    a = _signed_link(tmp_path, signed, KEY_A)
    assert a.put("alder", DEAL, "from", b'{"buyer": "maya"}') and a.put("alder", DEAL, "offer", _offer(A))
    assert a.put("alder", DEAL, "ref", b'{"r": 1}') is True
    assert json.loads(wire.path(tmp_path, "alder", DEAL, "ref").read_text()) == {"r": 1}


def test_another_key_cannot_put_into_a_bound_deal(tmp_path, signed):
    a, b = _signed_link(tmp_path, signed, KEY_A), _signed_link(tmp_path, signed, KEY_B, me="intruder")
    a.put("alder", DEAL, "from", b'{"buyer": "maya"}')
    a.put("alder", DEAL, "offer", _offer(A))
    for kind, body in (("paid", b"{}"), ("statement", b"{}"), ("from", b'{"buyer": "intruder"}'), ("offer", _offer(B))):
        with pytest.raises(Refused, match="not bound to the key|bound to another key"):  # refused, not retried
            b.put("alder", DEAL, kind, body)
    assert not wire.path(tmp_path, "alder", DEAL, "paid").exists()
    assert wire.path(tmp_path, "alder", DEAL, "offer").is_file()


def test_an_offer_must_be_signed_under_the_key_that_signed_the_request(tmp_path, signed):
    a = _signed_link(tmp_path, signed, KEY_A)
    with pytest.raises(Refused, match="not signed under the key"):  # the file names another signer
        a.put("alder", DEAL, "offer", _offer(B))
    assert not wire.path(tmp_path, "alder", DEAL, "offer").exists()
    for bad in ({"agent_input": {}}, {"key_id": A, "agent_input": {}}):  # names none, or not in its record
        with pytest.raises(Refused, match="not signed under the key"):
            a.put("alder", DEAL, "offer", json.dumps(bad).encode())


def test_a_deal_bound_to_one_buyer_name_is_not_rebound_to_another(tmp_path, signed):
    a = _signed_link(tmp_path, signed, KEY_A)
    a.put("alder", DEAL, "from", b'{"buyer": "maya"}')
    with pytest.raises(Refused, match="another key or buyer name"):
        a.put("alder", DEAL, "from", b'{"buyer": "someone-else"}')


def test_the_outbox_is_answered_only_to_the_key_and_buyer_name_the_deal_is_bound_to(tmp_path, signed):
    a, b = _signed_link(tmp_path, signed, KEY_A), _signed_link(tmp_path, signed, KEY_B)
    a.put("alder", DEAL, "from", b'{"buyer": "maya"}')
    a.put("alder", DEAL, "offer", _offer(A))
    src = tmp_path / "a.json"
    src.write_text('{"agreed": true}')
    wire.hand_to_buyer(tmp_path, "alder", "maya", DEAL, "agree", src)
    assert [(i["deal_id"], i["kind"]) for i in json.loads(signed.files("maya", A))] == [(DEAL, "agree")]
    assert json.loads(signed.files("maya", B)) == []  # another key sees nothing of it, under any name
    assert json.loads(signed.files("other-name", A)) == []
    with pytest.raises(Refused):
        signed.get(DEAL, "agree", "maya", B)
    with pytest.raises(Refused):
        signed.get(DEAL, "agree", "other-name", A)
    assert a.sync("alder") == 1 and wire.path(tmp_path, "maya", DEAL, "agree").is_file()
    assert b.sync("alder") == 0
    with pytest.raises(Refused):
        signed.files("maya", None)  # a call with no key at all


def test_withdraw_needs_the_deals_key(tmp_path, signed):
    a, b = _signed_link(tmp_path, signed, KEY_A), _signed_link(tmp_path, signed, KEY_B)
    a.put("alder", DEAL, "from", b'{"buyer": "maya"}')
    a.put("alder", DEAL, "offer", _offer(A))
    assert b.withdraw("alder", DEAL) == "uncertain"  # the endpoint refuses it
    assert wire.path(tmp_path, "alder", DEAL, "offer").is_file()
    assert a.withdraw("alder", DEAL) == "withdrawn"


# -- what the code review of the first round found ------------------------------------------------------------------------

def test_a_payments_two_files_are_both_queued_before_either_is_sent(tmp_path, endpoint, monkeypatch):
    lk = _link(tmp_path, endpoint)
    calls = []

    def die(*a, **k):  # the window closes during the first upload
        calls.append(a[1:3])
        raise KeyboardInterrupt

    monkeypatch.setattr(link, "_run", die)
    with pytest.raises(KeyboardInterrupt):
        lk.put_batch("alder", DEAL, [("ref", b'{"r": 1}'), ("paid", b'{"p": 1}')])
    assert lk.queued("alder") == 2 and len(calls) == 1  # the payer leg is held, though only the first was tried
    monkeypatch.undo()
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    reopened = _link(tmp_path, endpoint)
    reopened.sync("alder")
    assert reopened.queued() == 0 and reopened.sent("alder", DEAL, "ref") and reopened.sent("alder", DEAL, "paid")
    assert wire.path(tmp_path, "alder", DEAL, "paid").read_bytes() == b'{"p": 1}'


def test_two_flushers_of_one_queue_send_each_file_once_without_error(tmp_path, endpoint):
    for i in range(6):
        wire.write_atomic(tmp_path / "maya" / "sendq" / "alder" / f"{i:020d}.{DEAL}.statement.json", b'{"n": %d}' % i)
    errors = []

    def flush():
        try:
            _link(tmp_path, endpoint).flush("alder", 5)
        except BaseException as exc:  # noqa: BLE001
            errors.append(exc)
    ts = [threading.Thread(target=flush) for _ in range(4)]
    [t.start() for t in ts]
    [t.join() for t in ts]
    assert errors == [] and _link(tmp_path, endpoint).queued() == 0
    assert wire.path(tmp_path, "alder", DEAL, "statement").read_bytes() == b'{"n": 5}'  # the newest, last


def test_an_offer_withdrawn_cannot_be_brought_back_by_a_late_upload(tmp_path, endpoint):
    lk = _link(tmp_path, endpoint)
    lk.put("alder", DEAL, "from", b'{"buyer": "maya"}')
    lk.put("alder", DEAL, "offer", b"{}")
    assert lk.withdraw("alder", DEAL) == "withdrawn"
    with pytest.raises(Refused, match="withdrawn"):
        lk.put("alder", DEAL, "offer", b"{}")  # the upload that was in flight
    with pytest.raises(Refused, match="withdrawn"):
        lk.put("alder", DEAL, "from", b'{"buyer": "maya"}')
    assert not wire.path(tmp_path, "alder", DEAL, "offer").exists() and wire.claim(tmp_path, "alder", DEAL) is False


def test_an_offer_the_seller_refused_can_still_be_taken_back(tmp_path, endpoint):
    lk = _link(tmp_path, endpoint)
    lk.put("alder", DEAL, "offer", b"{}")
    assert wire.claim(tmp_path, "alder", DEAL) is True
    wire.release(tmp_path, "alder", DEAL)  # the seller refused it (wrong price, unreadable)
    assert lk.withdraw("alder", DEAL) == "withdrawn"


def test_a_withdrawal_of_a_deal_that_never_reached_the_seller_says_unknown(tmp_path, signed):
    assert _signed_link(tmp_path, signed, KEY_A).withdraw("alder", DEAL) == "unknown"


def test_a_file_the_seller_replaces_reaches_the_buyer_again(tmp_path, endpoint):
    lk = _link(tmp_path, endpoint)
    src = tmp_path / "a.json"
    src.write_text('{"v": 1}')
    wire.hand_to_buyer(tmp_path, "alder", "maya", DEAL, "statement", src)
    assert lk.sync("alder") == 1 and lk.sync("alder") == 0
    src.write_text('{"v": 2}')
    wire.hand_to_buyer(tmp_path, "alder", "maya", DEAL, "statement", src)
    assert lk.sync("alder") == 1
    assert wire.path(tmp_path, "maya", DEAL, "statement").read_text() == '{"v": 2}'


def test_a_slower_overlapping_download_leaves_the_first_arrival_time(tmp_path, endpoint, monkeypatch):
    lk = _link(tmp_path, endpoint)
    src = tmp_path / "a.json"
    src.write_text('{"v": 1}')
    wire.hand_to_buyer(tmp_path, "alder", "maya", DEAL, "agree", src)
    dest, run, overlapped = wire.path(tmp_path, "maya", DEAL, "agree"), link._run, []

    def slow(fn, url, tool, *args):  # the first download answers only after a second sync has delivered the file
        answer = run(fn, url, tool, *args)
        if tool == "deal_get" and not overlapped:
            overlapped.append(True)
            assert lk.sync("alder") == 1
            os.utime(dest, (1000, 1000))
        return answer

    monkeypatch.setattr(link, "_run", slow)
    assert lk.sync("alder") == 0
    assert overlapped and dest.read_text() == '{"v": 1}' and dest.stat().st_mtime == 1000


def test_a_request_over_the_limit_is_refused_before_it_is_read(tmp_path, signed):
    import httpx
    big = b"x" * (seller_mcp.MAX_REQUEST + 1)
    assert httpx.post(signed.url, content=big, timeout=20).status_code == 413  # declared length

    def chunks():  # no declared length
        for _ in range(0, len(big), 65536):
            yield b"x" * 65536
    assert httpx.post(signed.url, content=chunks(), timeout=20).status_code == 413
    assert httpx.post(signed.url, content=b"{}", timeout=20).status_code == 401  # small but unsigned


def test_the_stage_starts_its_endpoints_before_its_registry_and_closes_every_one_on_a_failure(tmp_path, monkeypatch):
    import socket

    import stage
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    monkeypatch.setattr(stage, "HTTP_PORT", 0)
    monkeypatch.setattr(stage, "SELLER_PORTS", {"alder": 0, "kestrel": 0})
    monkeypatch.setattr(stage, "MCP_PORTS", {"alder": 0, "kestrel": 0})

    class Adj:
        def __init__(self, home): pass
        def create(self): return self
    monkeypatch.setattr(stage.adj, "Adjudicator", Adj)
    real_start, started = seller_mcp.SellerEndpoint.start, []

    def start(self):
        if self.seller == "kestrel":
            raise RuntimeError("port taken")
        started.append(self)
        return real_start(self)
    monkeypatch.setattr(seller_mcp.SellerEndpoint, "start", start)
    with pytest.raises(RuntimeError, match="port taken"):
        stage.Stage(tmp_path)
    adjudicator, alder = started  # the two started before the failure are closed again
    for e in (adjudicator, alder):
        with socket.socket() as s:
            s.bind(("127.0.0.1", e.port))  # its port is free
    monkeypatch.setattr(seller_mcp.SellerEndpoint, "start", real_start)
    st = stage.Stage(tmp_path)  # started in order, then the registry: a registry that answers has its endpoints
    try:
        assert len(st.endpoints) == 3 and all(e._server.started for e in st.endpoints)
    finally:
        st.close()


def test_a_fetch_of_a_sellers_address_does_not_follow_a_redirect(tmp_path):
    import http.server

    import ard

    class H(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            self.send_response(302)
            self.send_header("Location", "http://127.0.0.1:9/elsewhere")
            self.end_headers()

        def log_message(self, *a): pass
    srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    try:
        with pytest.raises(Exception, match="302"):
            ard._fetch(f"http://127.0.0.1:{srv.server_address[1]}/commitments/a.json")
    finally:
        srv.shutdown()


def test_a_batch_is_visible_to_a_flusher_all_at_once_or_not_at_all(tmp_path, endpoint, monkeypatch):
    lk = _link(tmp_path, endpoint)
    queue = tmp_path / "maya" / "sendq" / "alder"
    real_write, real_run, queued_at_first_send, started = wire.write_atomic, link._run, [], []

    def spy(path, data):
        real_write(path, data)
        if "sendq" in str(path) and not started:  # another flusher starts while the batch is being published
            started.append(threading.Thread(target=lk.flush, args=("alder", 5)))
            started[0].start()
            time.sleep(0.3)  # long enough for it to send the first file if nothing held it back

    def run(*a, **k):
        if not queued_at_first_send:
            queued_at_first_send.append(len(list(queue.glob("*.json"))))
        return real_run(*a, **k)
    monkeypatch.setattr(wire, "write_atomic", spy)
    monkeypatch.setattr(link, "_run", run)
    lk.put_batch("alder", DEAL, [("ref", b'{"r": 1}'), ("paid", b'{"p": 1}')])
    started[0].join()
    assert queued_at_first_send == [2]  # nothing was sent until both files were queued
    assert lk.sent("alder", DEAL, "ref") and lk.sent("alder", DEAL, "paid") and lk.queued() == 0


def test_a_file_another_flusher_refused_is_still_a_refusal_to_its_sender(tmp_path, endpoint, monkeypatch):
    lk = _link(tmp_path, endpoint)
    real = lk.flush

    def flush_elsewhere_first(seller=None, seconds=0):  # another flusher takes the queue and is refused
        link.SellerLink(tmp_path, "maya", lambda s: endpoint.url).flush(seller, 5)
        return real(seller, seconds)
    monkeypatch.setattr(lk, "flush", flush_elsewhere_first)
    with pytest.raises(Refused, match="a file is JSON"):
        lk.put("alder", DEAL, "offer", b"not json")


def test_a_withdrawal_that_comes_before_the_offer_refuses_the_offer_when_it_arrives(tmp_path, signed):
    a = _signed_link(tmp_path, signed, KEY_A)
    assert a.withdraw("alder", DEAL) == "unknown"  # nothing of the deal has reached the seller yet
    for kind, body in (("from", b'{"buyer": "maya"}'), ("offer", _offer(A))):
        with pytest.raises(Refused, match="withdrawn"):
            a.put("alder", DEAL, kind, body)  # the upload that was on its way
    assert not wire.path(tmp_path, "alder", DEAL, "offer").exists()


def test_a_withdrawal_is_one_step_under_the_deals_lock(tmp_path, signed):
    a, b = _signed_link(tmp_path, signed, KEY_A), _signed_link(tmp_path, signed, KEY_B)
    a.put("alder", DEAL, "from", b'{"buyer": "maya"}')
    a.put("alder", DEAL, "offer", _offer(A))
    assert wire.claim(tmp_path, "alder", DEAL) is True  # the seller took it
    assert b.withdraw("alder", DEAL) == "uncertain"  # another key: refused, nothing touched
    assert a.withdraw("alder", DEAL) == "already_accepted" and wire.path(tmp_path, "alder", DEAL, "offer").is_file()
    ran = []
    with pytest.raises(Refused, match="no"):
        wire.withdraw(tmp_path, "alder", OTHER, check=lambda: (ran.append(1), (_ for _ in ()).throw(Refused("no")))[1])
    assert ran == [1] and not wire.withdrawn(tmp_path, "alder", OTHER)  # a refused check leaves no mark


def test_the_endpoint_and_the_link_print_nothing_on_the_screen_of_whoever_runs_the_demo(tmp_path):
    import subprocess
    import sys
    code = (
        "import sys; sys.path.insert(0, %r); import _paths; _paths.setup(); import pathlib, link, seller_mcp;"
        "home = pathlib.Path(%r); e = seller_mcp.SellerEndpoint(home, 'alder', require_signature=False).start();"
        "lk = link.SellerLink(home, 'maya', lambda s: e.url);"
        "lk.put('alder', 'deal-' + 'ab' * 8, 'from', b'{\"buyer\": \"maya\"}'); lk.sync('alder'); e.close()"
        % (str(Path(__file__).resolve().parents[1]), str(tmp_path)))
    run = subprocess.run([sys.executable, "-c", code], capture_output=True, text=True, timeout=60, env={
        **os.environ, "ARD_TRANSPORT": "mcp"})
    assert run.returncode == 0, run.stderr
    assert run.stdout == "" and run.stderr == "", (run.stdout, run.stderr)


def test_the_allowance_read_over_signed_http_and_a_seller_without_it(tmp_path, signed, monkeypatch):
    """#678: the buyer reads the seller's allowance with a signed request. An on-your-Mac seller has no per-key limit ({}); a seller
    without the tool (a hosted seller not yet redeployed) is told apart from one that did not answer, by the MCP server's own answer."""
    lk = _signed_link(tmp_path, signed, KEY_A)
    assert lk.allowance("alder") == {}
    monkeypatch.setattr(link, "ALLOWANCE_TOOL", "deal_allowance_not_built")  # the real server's answer to a tool it does not have
    assert lk.allowance("alder") == link.UNSUPPORTED


def test_an_allowance_read_that_fails_is_retried_once_and_never_taken_for_an_answer(tmp_path, monkeypatch):
    monkeypatch.setattr(link, "ALLOWANCE_PAUSE_S", 0)
    lk = link.SellerLink(tmp_path, "maya", lambda s: "https://kestrel.example/mcp")
    answers = iter([RuntimeError("REFUSED: busy, retry later"), json.dumps({"remaining": 2, "refusal": None, "oldest_leaves_at": 1.0})])

    def call(fn, url, tool, args, private):
        a = next(answers)
        if isinstance(a, Exception):
            raise a
        return a
    monkeypatch.setattr(link, "_run", call)
    assert lk.allowance("kestrel")["remaining"] == 2  # busy, then the answer
    full = {"remaining": 0, "refusal": "full", "oldest_leaves_at": None}
    for bad in (["not json"], ["[1]"], [json.dumps({"remaining": "2", "refusal": None, "oldest_leaves_at": None})],
                [json.dumps({**full, "remaining": True})], [json.dumps({**full, "refusal": 5})], [json.dumps({**full, "remaining": -1})],
                [json.dumps({"remaining": 0})], [json.dumps({"remaining": 0, "refusal": "full"})],  # partial: Codex on #678
                [json.dumps({**full, "refusal": None})], [json.dumps({**full, "refusal": " "})],  # no deal left, yet no refusal
                [json.dumps({**full, "oldest_leaves_at": "soon"})], [Refused("x")],
                [RuntimeError("REFUSED: busy, retry later")] * 2):
        answers = iter(bad)
        assert lk.allowance("kestrel") is None
    answers = iter([RuntimeError("endpoint down"), json.dumps(full)])  # a call that failed (it may have timed out) is not repeated
    assert lk.allowance("kestrel") is None and next(answers) == json.dumps(full)
    answers = iter([RuntimeError("REFUSED: busy, retry later"), RuntimeError("Unknown tool: deal_allowance")])
    assert lk.allowance("kestrel") == link.UNSUPPORTED
    answers = iter([json.dumps(full)])
    assert lk.allowance("kestrel") == full


def test_many_endpoints_started_at_once_each_hold_their_own_port(tmp_path, monkeypatch):
    """evidencebook#2192: a port picked, let go and bound later can be taken by another start in between."""
    made = logging.Handler.__init__

    def slow(self, *args, **kwargs):  # widens the gap in which another setup can flush a handler not yet finished
        made(self, *args, **kwargs)
        time.sleep(0.005)

    monkeypatch.setattr(logging.Handler, "__init__", slow)
    ends = [seller_mcp.SellerEndpoint(tmp_path / str(n), "alder", require_signature=False) for n in range(12)]
    errors: list[Exception] = []

    def start(e):
        try:
            e.start()
        except Exception as exc:  # noqa: BLE001: reported below
            errors.append(exc)

    threads = [threading.Thread(target=start, args=(e,)) for e in ends]
    try:
        for t in threads:
            t.start()
        for t in threads:
            t.join(60)
        assert not errors and all(e._server.started for e in ends)
        assert len({e.port for e in ends}) == len(ends)
    finally:
        for e in ends:
            e.close()


def test_the_server_is_handed_the_socket_that_picked_the_port(tmp_path, monkeypatch):
    """Nothing is between the pick and the bind: the port is already bound when the server is made (evidencebook#2192)."""
    import socket

    import uvicorn

    real, taken = uvicorn.Server.run, []

    def run(server, sockets=None):
        with socket.socket() as other:
            try:
                other.bind(("127.0.0.1", server.config.port))
            except OSError:
                taken.append(True)
        real(server, sockets=sockets)

    monkeypatch.setattr(uvicorn.Server, "run", run)
    e = seller_mcp.SellerEndpoint(tmp_path, "alder", require_signature=False).start()
    e.close()
    assert taken == [True]


def test_a_start_that_fails_lets_go_of_its_port(tmp_path, monkeypatch):
    e = seller_mcp.SellerEndpoint(tmp_path, "alder", require_signature=False)
    monkeypatch.setattr(e, "app", lambda: (_ for _ in ()).throw(RuntimeError("no app")))
    with pytest.raises(RuntimeError, match="no app"):
        e.start()
    assert e._socket.fileno() == -1
