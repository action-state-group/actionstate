# SPDX-License-Identifier: Apache-2.0
"""N guests at once against a hosted seller with the real binaries and the real witness (DESIGN.md 7): run by hand, not by CI.

    ARD_EVIDENCEBOOK=... CAPSULECTL_DEAL=... CAPSULE_ENGINE=... ARD_WITNESS=off ARD_TRANSPORT=mcp ARD_DNSAID=off \\
    GUESTS=4 python hosted/tests/hand_guests.py <store dir> <seller> <work dir>

With ``ARD_HAND_URL=http://host:port/mcp`` it uses a server already running (the built image, or a deployed service: https://<host>/mcp,
whose seller key is read from its public commitment) instead of starting one.

The store holds the seller's ``base/`` (``server.py seed``). The script serves it on localhost with the real entrypoint,
runs two guests through offer, agreement, payment, delivery and both statements using only signed MCP requests (the buyer's own
code: ``link.SellerLink``), then checks that each guest sees only its own deal and that each guest's card counts its own deal."""
from __future__ import annotations

import json
import os
import socket
import subprocess
import sys
import time
from pathlib import Path

HERE = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(HERE.parent))

import link  # noqa: E402
import party as pt  # noqa: E402
import adjudicator as adj  # noqa: E402
import flow  # noqa: E402
import state  # noqa: E402
from cast import SAMPLE_DEALS, SELLERS  # noqa: E402


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def guest_deal(home: Path, me: str, seller: str, url: str, seller_key: str) -> str:
    """One deal as a guest's buyer makes it (``seed.sample_deal``'s buyer half, with each file handed over MCP)."""
    maya = pt.Party(home, me).create("person", neutral=True, witness=False)
    private = link.deal_key(maya)
    link.use(home, me, lambda s: url, private)
    named = adj.Adjudicator(home).create().named()
    price = SELLERS[seller]["price_msat"]
    decision = flow.sample_buyer_decision(price)
    item = SELLERS[seller]["item"]
    o = maya.offer(seller_key, item, price, decision["pack"]["digest"], named, SELLERS[seller]["terms_pack"])
    deal_id = o["deal_id"]
    link.send_json(home, me, seller, deal_id, "from", {"buyer": me})
    link.send(home, me, seller, deal_id, "offer", o["file"])
    maya.receive(link.wait(home, me, seller, deal_id, "agree", 120))
    maya.admit(deal_id, decision)
    intent = maya.intent(deal_id, "hand test", "purchase", ["pay"], price, "the seller")
    link.send(home, me, seller, deal_id, "agree", maya.agree(o["offer"], intent)["file"])
    import hashlib
    ref = hashlib.sha256(f"hand test, no money moved: {deal_id}".encode()).hexdigest()
    check = maya.check(deal_id, "pay", item, price, "the seller", {"amount_minor": price, "payment_ref": ref})
    if not check.get("proceed"):
        maya.approve(deal_id, check, "proceed", "hand test: simulated rail, no money moves")
    leg = maya.pay_leg(deal_id, check["check_id"])
    link.send_json(home, me, seller, deal_id, "ref", {"amount_msat": price, "payment_ref": ref, "simulated": True})
    link.send(home, me, seller, deal_id, "paid", leg)
    maya.receive(link.wait(home, me, seller, deal_id, "received", 120))
    maya.receive(link.wait(home, me, seller, deal_id, "act", 120))
    met = {pt.PAID: "met", pt.DELIVERED: "met"}
    link.send(home, me, seller, deal_id, "statement", maya.statement(deal_id, met))
    link.refresh(me, [seller])
    return deal_id


def main(store_dir: str, seller: str, work: str) -> None:
    n = int(os.environ.get("GUESTS", "2"))
    work = Path(work)
    work.mkdir(parents=True, exist_ok=True)
    port = free_port()
    log = work / "server.log"
    env = {**os.environ, "ARD_HOSTED_STORE_DIR": store_dir, "ARD_HOSTED_ROOT": str(work / "server"), "PORT": str(port),
           "ARD_HOSTED_ORIGIN": f"http://127.0.0.1:{port}", "ARD_TRANSPORT": "mcp"}
    remote = os.environ.get("ARD_HAND_URL")  # an already running server (the built image, a deployed service), not one started here
    srv = None if remote else subprocess.Popen([sys.executable, str(HERE / "server.py"), "serve", seller], env=env,
                                               stdin=subprocess.DEVNULL, stdout=open(log, "w"), stderr=subprocess.STDOUT)
    try:
        url = remote or f"http://127.0.0.1:{port}/mcp"
        from urllib.parse import urlparse
        ready = urlparse(url)
        for _ in range(60):
            try:
                socket.create_connection((ready.hostname, ready.port or (443 if ready.scheme == "https" else 80)), 1).close()
                break
            except OSError:
                time.sleep(0.5)
        if remote:  # a deployed seller: its key is the one its own public, signed commitment names
            import urllib.request
            origin = remote.rsplit("/mcp", 1)[0]
            with urllib.request.urlopen(f"{origin}/commitments/{seller}.json", timeout=20) as r:  # a public page of our own service
                seller_key = json.load(r)["key_id"]
        else:
            base = work / "basecopy"
            state.unpack(state.LocalStore(Path(store_dir)).get(f"base/{seller}.tar")[0], base)
            seller_key = pt.Party(base, seller).key_id
        os.environ["ARD_TRANSPORT"] = "mcp"
        before = None  # the card's counts before this run's guests: a deployed seller's book already holds earlier guests' deals
        if remote:
            reader = pt.Party(work / "reader", "maya-reader").create("person", neutral=True, witness=False)
            link.use(work / "reader", "maya-reader", lambda s: url, link.deal_key(reader))
            rf = work / "reader" / "card0.json"
            rf.write_bytes(link.links["maya-reader"].ard_get(seller, f"/cards/{seller}.json"))
            before = flow.read_card(rf)[0]["outcomes"]
        t0 = time.monotonic()
        import concurrent.futures as cf
        names = [f"maya-{chr(97 + i)}" for i in range(n)]
        with cf.ThreadPoolExecutor(n) as pool:  # every guest at once
            futs = {m: pool.submit(guest_deal, work / f"guest{m[-1].upper()}", m, seller, url, seller_key) for m in names}
            deals = {m: f.result() for m, f in futs.items()}
        t_done = time.monotonic()
        print(f"{n} guests at once, each a full deal, took {t_done - t0:.0f} s")
        for me in names:  # a guest sees only its own deal
            ids = {d["deal_id"] for d in json.loads(link._run(link._call, url, "deal_list", {"buyer": me}, link.links[me].private))}
            assert ids == {deals[me]}, (me, ids)
        witnessed = os.environ.get("ARD_WITNESS") != "off"
        want = (before["of"] if before else SAMPLE_DEALS[seller]) + n
        counted_after = None
        for _ in range(12):  # a card read asks the seller for a stamp that covers the deals so far, then reads
            f = work / "card.json"
            f.write_bytes(link.links[names[0]].ard_get(seller, f"/cards/{seller}.json"))
            card, _, _ = flow.read_card(f)
            if card["outcomes"]["of"] == want:
                counted_after = time.monotonic() - t_done
                break
            time.sleep(10)
        text = f.read_text()
        others = [d for m, d in deals.items() if d in text]
        assert not others, f"the card names deals: {others}"  # a guest reads counts, never another guest's deal id
        if witnessed:
            assert counted_after is not None, f"the card never counted all {n} deals (outcomes {card['outcomes']})"
            assert card["outcomes"]["undecided"] == (before["undecided"] if before else 0) + n and card["outcomes"]["held"] == (before["held"] if before else SAMPLE_DEALS[seller]), card["outcomes"]
            print(f"the card counts all {n} deals, each not final yet, {counted_after:.0f} s after the last deal: {json.dumps(card['outcomes'])}")
        else:
            print("card change NOT checked without the witness; outcomes", json.dumps(card["outcomes"]))
        if not remote:
            out = log.read_text()
            bad = [l for l in out.splitlines() if l.startswith(("witness pending", "seller step failed"))]
            assert not bad, "the service log shows: " + "; ".join(bad[:5])  # no 409 in any tick result, no failed step
            print("no witness pending entry and no failed step in the service log")
        print("OK")
    finally:
        if srv is not None:
            srv.terminate()
            srv.wait(10)


if __name__ == "__main__":
    main(*sys.argv[1:4])
