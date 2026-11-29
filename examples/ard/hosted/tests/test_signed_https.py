# SPDX-License-Identifier: Apache-2.0
"""The hosted bug the localhost tests could not see (found on the first deploy): behind Cloud Run the endpoint is reached over
HTTPS at a public host, the buyer signs ``https://<host>/mcp``, and the transport must accept that Host. A signed request built
for the public origin, with that Host, must get past the signature and the transport's host check."""
import asyncio
import json
import os

import pytest

pytest.importorskip("mcp")
if not os.environ.get("ARD_EVIDENCEBOOK"):
    pytest.skip("ARD_EVIDENCEBOOK names the evidencebook checkout the demo imports", allow_module_level=True)

import httpsig  # noqa: E402
import seller_mcp  # noqa: E402
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey  # noqa: E402

PUBLIC = "alder-svc.yzhang.io"
RUN_APP = "alder-1020437450833.us-central1.run.app"
BODY = json.dumps({"jsonrpc": "2.0", "id": 1, "method": "ping"}).encode()


async def acall(app, host, signed_for, key, path="/mcp"):
    """One request to the ASGI app with ``Host: host``, signed for the target URI ``signed_for`` (a TLS front end passes the
    request on as plain HTTP, so the app sees only the Host). Returns the response status."""
    sent = []
    headers = {"host": host, "content-type": "application/json", "accept": "application/json, text/event-stream",
               **httpsig.sign(key, "POST", signed_for, BODY)}
    scope = {"type": "http", "method": "POST", "path": path, "query_string": b"", "scheme": "http",
             "headers": [(k.lower().encode(), v.encode()) for k, v in headers.items()], "client": ("1.1.1.1", 1), "server": ("x", 80)}
    done = False

    async def receive():
        nonlocal done
        if not done:
            done = True
            return {"type": "http.request", "body": BODY, "more_body": False}
        await asyncio.sleep(30)

    async def send(m):
        sent.append(m)
    try:
        await asyncio.wait_for(app(scope, receive, send), 10)
    except asyncio.TimeoutError:
        pass
    return next(m["status"] for m in sent if m["type"] == "http.response.start")


def statuses(app, specs):
    """The status of each ``(host, signed_for, key)`` request, inside the MCP app's lifespan (its session manager needs it)."""
    inner = app.app  # the Starlette app under the signature middleware

    async def main():
        async with inner.router.lifespan_context(inner):
            return [await acall(app, *spec) for spec in specs]
    return asyncio.run(main())


def endpoint(tmp_path, hosts):
    return seller_mcp.SellerEndpoint(tmp_path, "alder", public_hosts=hosts).app()


def test_a_request_signed_for_the_public_https_origin_is_accepted(tmp_path):
    app = endpoint(tmp_path, (PUBLIC, RUN_APP))
    key = Ed25519PrivateKey.generate()
    got = statuses(app, [(h, f"https://{h}/mcp", key) for h in (PUBLIC, RUN_APP)])  # both public hosts
    assert all(s not in (401, 421) for s in got), got  # past the signature and the transport's host check


def test_the_same_request_without_the_public_hosts_is_what_the_first_deploy_got(tmp_path):
    app = endpoint(tmp_path, ())  # the endpoint as #528 shipped it: plain http on this computer
    key = Ed25519PrivateKey.generate()
    assert statuses(app, [(PUBLIC, f"https://{PUBLIC}/mcp", key),  # the https-signed request fails the signature
                          (PUBLIC, f"http://{PUBLIC}/mcp", key)]) == [401, 421]  # an http-signed one fails the host check


def test_a_host_that_is_not_public_is_not_trusted_as_https(tmp_path):
    app = endpoint(tmp_path, (PUBLIC,))
    key = Ed25519PrivateKey.generate()
    other, http_signed = statuses(app, [("evil.example", "https://evil.example/mcp", key),
                                        (PUBLIC, f"http://{PUBLIC}/mcp", key)])
    assert other in (401, 421)  # neither signature nor Host accepted
    assert http_signed == 401  # a public host's signed target is https, not http


def test_the_local_case_is_unchanged(tmp_path):
    app = endpoint(tmp_path, (PUBLIC,))
    key = Ed25519PrivateKey.generate()
    (status,) = statuses(app, [("127.0.0.1:47501", "http://127.0.0.1:47501/mcp", key)])
    assert status not in (401, 421)


def test_a_replayed_signature_for_another_target_is_refused(tmp_path):
    app = endpoint(tmp_path, (PUBLIC,))
    key = Ed25519PrivateKey.generate()
    assert statuses(app, [(PUBLIC, f"https://{PUBLIC}/other", key)]) == [401]  # signed for a different path
