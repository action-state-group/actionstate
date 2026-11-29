# SPDX-License-Identifier: Apache-2.0
import asyncio
import json

import server


def call(app, path, method="GET"):
    sent = []

    async def receive():
        return {"type": "http.request", "body": b""}

    async def send(m):
        sent.append(m)
    asyncio.run(app({"type": "http", "path": path, "method": method, "headers": [], "client": ("1.1.1.1", 1)}, receive, send))
    return sent[0]["status"], (sent[1]["body"] if len(sent) > 1 else b"")


def test_public_pages_are_unsigned_and_the_rest_goes_to_the_signed_app(tmp_path, monkeypatch):
    f = tmp_path / "build"
    f.write_text("capsulectl: v0.1.3\nevidencebook: abc\n")
    monkeypatch.setattr(server, "BUILD_FILE", f)
    reached = []

    async def mcp(scope, receive, send):
        reached.append(scope["path"])
        await send({"type": "http.response.start", "status": 401, "headers": []})
    pages = {"/.well-known/ard.json": b'{"entries": []}', "/commitments/alder.json": b"{}"}
    app = server.PublicPages(mcp, pages.get)
    assert call(app, "/health") == (200, b"ok")
    status, body = call(app, "/build.json")
    assert status == 200 and json.loads(body)["build"][0] == "capsulectl: v0.1.3"
    assert call(app, "/.well-known/ard.json") == (200, b'{"entries": []}')
    assert call(app, "/commitments/alder.json")[0] == 200
    assert call(app, "/commitments/missing.json")[0] == 401 and reached == ["/commitments/missing.json"]  # not a page: signed app
    assert call(app, "/mcp", "POST")[0] == 401 and reached[-1] == "/mcp"


def test_a_missing_build_file_reports_an_empty_build(tmp_path, monkeypatch):
    monkeypatch.setattr(server, "BUILD_FILE", tmp_path / "none")
    assert json.loads(server.build_info()) == {"build": []}


def test_the_store_is_the_bucket_unless_a_directory_stands_in(tmp_path, monkeypatch):
    import state
    monkeypatch.setenv("ARD_HOSTED_STORE_DIR", str(tmp_path / "b"))
    assert isinstance(server.store_from_env(), state.LocalStore)


def test_usage_is_refused():
    import pytest
    with pytest.raises(SystemExit):
        server.main(["server.py", "frobnicate", "alder"])
