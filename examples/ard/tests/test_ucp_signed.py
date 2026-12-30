# SPDX-License-Identifier: Apache-2.0
"""The signatures kept with an order (actionstate#4313): good, tampered and missing, and nothing secret in the file."""
import json

import httpsig
import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from ucp import checkout, signed

from test_ucp_checkout import PAY, _complete, _create, store  # noqa: F401: the fixture

KEY = Ed25519PrivateKey.generate()
URL = "https://seller.example/mcp"


def _request(body: dict | bytes) -> dict:
    raw = body if isinstance(body, bytes) else json.dumps(body).encode()
    headers = {k.lower(): v for k, v in httpsig.sign(KEY, "POST", URL, raw).items()}
    return {"method": "POST", "target": URL, "body": raw, "headers": {**headers, "authorization": "Bearer sekret-header"}}


def _placed(store, tmp_path, create, complete):  # noqa: F811
    now = [create]
    store._signed, store._signatures = lambda: now[0], tmp_path / "kept"
    c = _create(store)
    now[0] = complete
    done = _complete(store, c, pay=PAY)
    path = tmp_path / "kept" / f"{done['order']['id']}.json"
    return path, json.loads(path.read_text())


def test_a_placed_order_keeps_both_signatures_and_they_check_again(store, tmp_path, capsys):  # noqa: F811
    path, doc = _placed(store, tmp_path, _request({"params": {"arguments": {"checkout": {"line_items": []}}}}), _request({"payment": "sekret-credential"}))
    create, complete = doc["requests"]
    assert [create["tool"], complete["tool"]] == ["create_checkout", "complete_checkout"]
    assert signed.check(create) == signed.check(complete) == "good"
    assert create["key"]["ed25519_public_key"] == httpsig.key_id_of(KEY)
    assert "body" in create and "body" not in complete and "payment" in complete["body_left_out"]
    assert "sekret" not in path.read_text() and "authorization" not in path.read_text()
    assert signed.main([str(path)]) == 0
    assert "does not show that a person approved" in capsys.readouterr().out


@pytest.mark.parametrize("body", [
    {"checkout": {"payment": {"credential": "sekret-credential"}}},
    {"meta": {"access_token": "sekret-token"}},
    {"meta": {"authorization": "Bearer sekret-bearer"}},
    {"meta": {"profile": "Bearer sekret-in-a-known-member"}},
    {"meta": {"profile": "https://a.example/p?access_token=sekret-query"}},
    {"meta": {"profile": "//a.example/p?access_token=sekret-relative"}},
    b'{"meta": {"x": "sekret-first", "x": "https://sekret@a.example"}}',  # a repeated member hides nothing
    b"not json sekret",
])
def test_a_create_body_that_may_hold_a_secret_is_not_kept(store, tmp_path, body):  # noqa: F811
    path, doc = _placed(store, tmp_path, _request(body), _request({}))
    assert "body" not in doc["requests"][0] and doc["requests"][0]["body_left_out"]
    assert "sekret" not in path.read_text()
    assert signed.check(doc["requests"][0]) == "good"


@pytest.mark.parametrize("change", [
    lambda e: e.update(target=URL + "x"),
    lambda e: e.update(body=e["body"] + " "),
    lambda e: e["headers"].update(signature="sig1=:" + "A" * 86 + "==:"),
    lambda e: e["key"].update(ed25519_public_key="0" * 64),
    lambda e: e.pop("headers"),
])
def test_a_tampered_entry_is_bad(store, tmp_path, change):  # noqa: F811
    path, doc = _placed(store, tmp_path, _request({"checkout": {}}), _request({}))
    change(doc["requests"][0])
    assert signed.check(doc["requests"][0]).startswith("bad")
    path.write_text(json.dumps(doc))
    assert signed.main([str(path)]) == 1


def test_a_request_to_a_url_with_a_query_is_not_kept(store, tmp_path):  # noqa: F811
    asked = {**_request({}), "target": URL + "?access_token=sekret-url"}
    path, doc = _placed(store, tmp_path, asked, asked)
    assert [r["signature"] for r in doc["requests"]] == ["not kept", "not kept"]
    assert "sekret" not in path.read_text() and signed.main([str(path)]) == 0


def test_an_entry_that_says_none_and_carries_a_signature_is_bad(store, tmp_path):  # noqa: F811
    _, doc = _placed(store, tmp_path, _request({}), _request({}))
    assert signed.check({**doc["requests"][0], "signature": "none"}).startswith("bad")


def test_an_unsigned_order_is_recorded_as_none_and_is_not_a_failure(store, tmp_path):  # noqa: F811
    path, doc = _placed(store, tmp_path, None, None)
    assert [r["signature"] for r in doc["requests"]] == ["none", "none"]
    assert signed.main([str(path)]) == 0


def test_the_file_is_where_the_seller_keeps_it(tmp_path):
    assert checkout.signatures_path(tmp_path, "alder") == tmp_path / ".ucp-signatures-alder"
