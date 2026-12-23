"""SCRATCH BRANCH ONLY (evidencebook#1765 hand run): the two hosted sellers served on this Mac over HTTPS, on a local witness.

  python handrun/hosted_local.py up        start the witness, seed both sellers, serve them; prints the exports to use
  python handrun/hosted_local.py pause     the next checkpoint a seller sends freezes it right after (the moment to kill)
  python handrun/hosted_local.py crash S   kill seller S (alder or kestrel) and throw its instance's disk away
  python handrun/hosted_local.py start S   start seller S again from the "bucket"
  python handrun/hosted_local.py down      stop everything"""
from __future__ import annotations

import json
import os
import shutil
import signal
import subprocess
import sys
import time
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent
ARD = HERE.parent
sys.path[:0] = [str(ARD), str(ARD / "hosted")]
ROOT = Path(os.environ.get("ARD_HANDRUN_DIR", "~/ard-handrun")).expanduser()
STATE, CONF = ROOT / "state.json", HERE / "local.json"
PORTS = {"alder": 58451, "kestrel": 58452}


def state() -> dict:
    return json.loads(STATE.read_text())


def seller_env(s: dict) -> dict:
    return {**os.environ, **s["witness"], "ARD_HOSTED_STORE_DIR": str(ROOT / "bucket"), "ARD_RAIL": "fake",
            "ARD_TEST_PAUSE": str(ROOT / "pause")}


def start(seller: str) -> None:
    s = state()
    log = open(ROOT / f"{seller}.log", "a")
    env = {**seller_env(s), "ARD_HOSTED_HOSTS": f"localhost:{PORTS[seller]}"}  # the signed https target names the port
    p = subprocess.Popen([sys.executable, str(Path(__file__).resolve()), "serve", seller], env=env, stdout=log,
                         stderr=log, stdin=subprocess.DEVNULL, start_new_session=True)
    s["pids"][seller] = p.pid
    STATE.write_text(json.dumps(s))
    import ssl
    ctx = ssl.create_default_context(cafile=s["witness"]["SSL_CERT_FILE"])
    for _ in range(120):
        try:
            urllib.request.urlopen(f"https://localhost:{PORTS[seller]}/health", context=ctx, timeout=3).read()
            return print(f"{seller} answers at https://localhost:{PORTS[seller]} (log {ROOT / (seller + '.log')})")
        except OSError:
            if p.poll() is not None:
                break
            time.sleep(1)
    raise SystemExit(f"{seller} did not start: see {ROOT / (seller + '.log')}")


def serve(seller: str) -> None:
    import uvicorn

    import server

    root = ROOT / "instance" / seller
    tls = Path(os.environ["SSL_CERT_FILE"]).parent
    app = server.build_app(seller, server.store_from_env(), root, f"https://localhost:{PORTS[seller]}")
    uvicorn.run(app, host="127.0.0.1", port=PORTS[seller], log_level="warning", proxy_headers=False,
                ssl_keyfile=str(tls / "tls.key"), ssl_certfile=str(tls / "tls.crt"))


def stop(pid: int) -> None:
    try:
        os.killpg(pid, signal.SIGKILL)
    except ProcessLookupError:
        pass


def main(argv: list[str]) -> None:
    cmd = argv[1] if len(argv) > 1 else ""
    if cmd == "serve":
        return serve(argv[2])
    if cmd == "up":
        if ROOT.exists():
            raise SystemExit(f"{ROOT} exists: run `down` first")
        ROOT.mkdir(parents=True)
        import testbed

        witness = testbed.start_witness()
        STATE.write_text(json.dumps({"witness": witness, "pids": {}}))
        for seller in PORTS:
            subprocess.run([sys.executable, str(ARD / "hosted" / "server.py"), "seed", seller], check=True,
                           env={**seller_env(state()), "ARD_HOSTED_ROOT": str(ROOT / "seed" / seller)})
            start(seller)
        CONF.write_text(json.dumps({"endpoints": {n: f"https://localhost:{p}/mcp" for n, p in PORTS.items()}}))
        print("\nRun these in the shell that opens Maya's window:")
        for k, v in witness.items():
            print(f"export {k}='{v}'")
    elif cmd == "pause":
        (ROOT / "pause").write_text("")
        print("armed: watch the seller logs for PAUSED")
    elif cmd in ("crash", "start"):
        seller = argv[2]
        if cmd == "crash":
            stop(state()["pids"][seller])
            (ROOT / "pause").unlink(missing_ok=True)
            shutil.rmtree(ROOT / "instance" / seller, ignore_errors=True)
            print(f"{seller} killed; its instance disk is gone, only the bucket is left")
        else:
            start(seller)
    elif cmd == "down":
        import testbed

        if STATE.is_file():
            for pid in state()["pids"].values():
                stop(pid)
        testbed.stop_witness()
        CONF.unlink(missing_ok=True)
        shutil.rmtree(ROOT, ignore_errors=True)
    else:
        raise SystemExit(__doc__)


if __name__ == "__main__":
    main(sys.argv)
