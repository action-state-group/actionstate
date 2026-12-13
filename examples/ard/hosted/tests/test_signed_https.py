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


HASH_URL_HOST = "alder-fbn53me2qq-uc.a.run.app"  # what `gcloud run services describe --format 'value(status.url)'` returned
KESTREL_HOST = "kestrel-1020437450833.us-central1.run.app"


def test_every_listed_run_app_name_of_the_service_is_accepted(tmp_path):
    """The first redeploy run failed its signed check at the hash URL: a service has more than one run.app name, and the
    deploy lists them all."""
    app = endpoint(tmp_path, (PUBLIC, RUN_APP, HASH_URL_HOST))
    key = Ed25519PrivateKey.generate()
    got = statuses(app, [(h, f"https://{h}/mcp", key) for h in (HASH_URL_HOST, RUN_APP, PUBLIC)])
    assert all(s not in (401, 421) for s in got), got


def test_a_request_for_the_other_sellers_host_is_refused(tmp_path):
    """Cross-seller replay: a request signed for kestrel's host, sent to alder with Host: kestrel, or with Host: alder."""
    app = endpoint(tmp_path, (PUBLIC, RUN_APP, HASH_URL_HOST))  # alder's names only
    key = Ed25519PrivateKey.generate()
    got = statuses(app, [(KESTREL_HOST, f"https://{KESTREL_HOST}/mcp", key),  # Host not alder's: the host check
                         (HASH_URL_HOST, f"https://{KESTREL_HOST}/mcp", key),  # alder's Host, kestrel's signed target
                         ("kestrel-svc.yzhang.io", "https://kestrel-svc.yzhang.io/mcp", key)])
    assert got == [421, 401, 421], got


def test_no_pattern_or_port_form_is_a_public_host(tmp_path):
    app = endpoint(tmp_path, (PUBLIC, RUN_APP))
    key = Ed25519PrivateKey.generate()
    got = statuses(app, [("x.run.app", "https://x.run.app/mcp", key), (PUBLIC + ":8080", f"https://{PUBLIC}:8080/mcp", key)])
    assert got == [421, 421], got


def test_the_host_check_is_the_endpoints_when_public_hosts_are_set_and_the_local_names_still_pass(tmp_path):
    app = endpoint(tmp_path, (RUN_APP,))
    key = Ed25519PrivateKey.generate()
    got = statuses(app, [("localhost:8080", "http://localhost:8080/mcp", key), ("[::1]:9", "http://[::1]:9/mcp", key)])
    assert all(s not in (401, 421) for s in got), got


def test_an_origin_that_is_not_ours_is_still_refused(tmp_path):
    """A signed request with an allowed Host and a foreign Origin is refused by the transport (the MCP spec requires the
    Origin check); a request with our own Origin, or none, passes."""
    app = endpoint(tmp_path, (PUBLIC,))
    key = Ed25519PrivateKey.generate()

    async def with_origin(origin):
        sent = []
        h = {"host": PUBLIC, "content-type": "application/json", "accept": "application/json, text/event-stream",
             **httpsig.sign(key, "POST", f"https://{PUBLIC}/mcp", BODY), **({"origin": origin} if origin else {})}
        scope = {"type": "http", "method": "POST", "path": "/mcp", "query_string": b"", "scheme": "http",
                 "headers": [(k.lower().encode(), v.encode()) for k, v in h.items()], "client": ("1.1.1.1", 1), "server": ("x", 80)}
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

    async def main():
        async with app.app.router.lifespan_context(app.app):
            return [await with_origin(o) for o in ("https://evil.example", f"https://{PUBLIC}", None)]
    foreign, ours, none = asyncio.run(main())
    assert foreign == 403 and ours not in (401, 403, 421) and none not in (401, 403, 421), (foreign, ours, none)
