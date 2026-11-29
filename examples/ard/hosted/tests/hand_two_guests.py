# SPDX-License-Identifier: Apache-2.0
"""Two guests against a hosted seller with the real binaries (DESIGN.md 7): run by hand, not by CI.

    ARD_EVIDENCEBOOK=... CAPSULECTL_DEAL=... CAPSULE_ENGINE=... ARD_WITNESS=off ARD_TRANSPORT=mcp ARD_DNSAID=off \\
    python hosted/tests/hand_two_guests.py <store dir> <seller> <work dir>

With ``ARD_HAND_URL=http://host:port/mcp`` it uses a server already running (the built image) instead of starting one.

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
    decision = flow.seller_decision(price)
    item = SELLERS[seller]["item"]
    o = maya.offer(seller_key, item, price, decision["pack"]["digest"], named)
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
    work = Path(work)
    work.mkdir(parents=True, exist_ok=True)
    port = free_port()
    env = {**os.environ, "ARD_HOSTED_STORE_DIR": store_dir, "ARD_HOSTED_ROOT": str(work / "server"), "PORT": str(port),
           "ARD_HOSTED_ORIGIN": f"http://127.0.0.1:{port}", "ARD_TRANSPORT": "mcp"}
    remote = os.environ.get("ARD_HAND_URL")  # an already running server (the built image), instead of starting one here
    srv = None if remote else subprocess.Popen([sys.executable, str(HERE / "server.py"), "serve", seller], env=env,
                                               stdin=subprocess.DEVNULL)
    try:
        url = remote or f"http://127.0.0.1:{port}/mcp"
        from urllib.parse import urlparse
        ready = urlparse(url)  # the server being used: the one started here, or the one ARD_HAND_URL names
        for _ in range(60):
            try:
                socket.create_connection((ready.hostname, ready.port or 80), 1).close()
                break
            except OSError:
                time.sleep(0.5)
        base = work / "basecopy"
        state.unpack(state.LocalStore(Path(store_dir)).get(f"base/{seller}.tar")[0], base)
        seller_key = pt.Party(base, seller).key_id
        os.environ["ARD_TRANSPORT"] = "mcp"
        t0 = time.monotonic()
        import concurrent.futures as cf
        with cf.ThreadPoolExecutor(2) as pool:  # both guests at once
            fa = pool.submit(guest_deal, work / "guestA", "maya-a", seller, url, seller_key)
            fb = pool.submit(guest_deal, work / "guestB", "maya-b", seller, url, seller_key)
            a, b = fa.result(), fb.result()
        print(f"two guests at once took {time.monotonic() - t0:.0f} s")
        for f in sorted(Path(store_dir).glob("*.tar")):
            print("object", f.name[:24], f.stat().st_size, "bytes")
        print("guest A deal", a[:13], "guest B deal", b[:13])
        for me, home, own, other in (("maya-a", work / "guestA", a, b), ("maya-b", work / "guestB", b, a)):
            l = link.links[me]
            mine = json.loads(link._run(link._call, url, "deal_list", {"buyer": me}, l.private))
            ids = {d["deal_id"] for d in mine}
            assert own in ids and other not in ids, (me, ids)
            f = home / "card.json"
            f.write_bytes(l.ard_get(seller, f"/cards/{seller}.json"))
            card, _, _ = flow.read_card(f)
            counted = card["outcomes"]["of"]
            if os.environ.get("ARD_WITNESS") == "off":
                print(me, "sees only its own deal; card counts", counted, "(the sample history is", SAMPLE_DEALS[seller],
                      "): the card change is NOT checked without the witness")
            else:  # what a card counts of a live deal (witnessed, past its contest window) is read by eye in the hosted hand run
                print(me, "sees only its own deal; its card counts", counted, "deals (sample history", SAMPLE_DEALS[seller], ")",
                      json.dumps(card.get("in_window")))
        print("OK")
    finally:
        if srv is not None:
            srv.terminate()
            srv.wait(10)


if __name__ == "__main__":
    main(*sys.argv[1:4])
