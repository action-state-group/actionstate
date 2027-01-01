# SPDX-License-Identifier: Apache-2.0
"""The check of the hosted sellers with a new buyer's retail rules (actionstate#4161), with a stand-in capsulectl."""
import json
import re
from pathlib import Path

import pytest

import buyer_check as bc

KEY, DIGEST = "a" * 64, "b" * 64
PAYMENT = {"rail": "card", "refundable": True, "conditions": {"test_payment": "yes"}}
ORIGIN = "https://kestrel-svc.example.org"
FAKE = """#!/usr/bin/env python3
import json, os, sys
a = sys.argv[1:]
log = os.environ["CAPSULECTL_PLUGIN_ROOTS"] + "/log"
open(log, "a").write(json.dumps([a, {n: json.load(open(n)) for n in ("offer.json", "opening.json") if os.path.exists(n)}]) + "\\n")
if a[:2] == ["http", "ask"]:
    open("card.json", "w").write(json.dumps({"anchor": {"digest": "%s"}, "responder": "%s"}))
if "offer" in a:
    print(json.dumps({"deal_id": "deal-0123456789abcdef"}))
if "admit" in a:
    if "--card-anchor" in a:
        print(json.dumps({"verdict": "GO"}))
    else:
        sys.exit("refused: its age is not known")
""" % (DIGEST, KEY)


@pytest.fixture
def shop(tmp_path, monkeypatch):
    """A seller's public pages by URL, and the stand-in on PATH; a page that is missing cannot be read."""
    (tmp_path / "bin").mkdir()
    (tmp_path / "bin/capsulectl").write_text(FAKE)
    (tmp_path / "bin/capsulectl").chmod(0o755)
    (tmp_path / "pack.json").write_text("{}")
    monkeypatch.setenv("PATH", f"{tmp_path / 'bin'}:/usr/bin:/bin")
    monkeypatch.setenv("CAPSULECTL_PLUGIN_ROOTS", str(tmp_path))
    pages = {f"{ORIGIN}/commitments/kestrel.json": json.dumps({"key_id": KEY}).encode(), f"{ORIGIN}/evidence/anchors/{DIGEST}.json": b"{}",
             f"{ORIGIN}/.well-known/ard.json": json.dumps({"entries": [{"x-demo-offer": {"payment": PAYMENT}}]}).encode()}

    def get(url):
        if url not in pages:
            raise bc.Broken(url)
        return pages[url]

    monkeypatch.setattr(bc, "get", get)
    return pages, lambda: bc.main([ORIGIN, "--pack", str(tmp_path / "pack.json")]), tmp_path / "log"


def test_every_order_admitted_exits_0_and_asks_what_a_buyer_would(shop, capsys):
    _, check, log = shop
    assert check() == 0
    assert capsys.readouterr().out.splitlines() == ["kestrel, $9.99 as its listing says: admitted", "kestrel, $200.00 as its listing says: admitted"]
    calls = [json.loads(line) for line in log.read_text().splitlines()]
    admits = [files for args, files in calls if "admit" in args]
    assert [f["offer.json"]["terms"]["price_minor"] for f in admits] == [999, 20000]
    for f in admits:
        assert f["offer.json"]["to"] == KEY and f["opening.json"]["who"]["domain"] == "kestrel-svc.example.org"
        assert f["opening.json"]["recourse"] == {"rail": "card", "refundable": True}
        assert f["offer.json"]["terms"]["conditions"] == {"test_payment": "yes"}
    assert not [args for args, _ in calls if "settle" in args or "agree" in args]  # no deal is made


def test_a_card_without_its_receipt_is_refused_with_the_rules_own_words(shop, capsys):
    pages, check, _ = shop
    del pages[f"{ORIGIN}/evidence/anchors/{DIGEST}.json"]
    assert check() == 1
    assert capsys.readouterr().out.count("REFUSED: refused: its age is not known") == 2


def test_a_listing_that_names_no_payment_is_asked_as_the_simulated_one_it_is(shop):
    pages, check, log = shop
    pages[f"{ORIGIN}/.well-known/ard.json"] = json.dumps({"entries": [{"x-demo-offer": {}, "x-other": {"payment": PAYMENT}}]}).encode()
    check()
    admits = [files for args, files in map(json.loads, log.read_text().splitlines()) if "admit" in args]
    assert all(f["opening.json"]["recourse"] == {"rail": "simulated", "refundable": False} for f in admits) and len(admits) == 2


def test_a_card_signed_by_another_key_is_refused(shop, capsys):
    pages, check, _ = shop
    pages[f"{ORIGIN}/commitments/kestrel.json"] = json.dumps({"key_id": "c" * 64}).encode()
    assert check() == 1 and "not signed by the key" in capsys.readouterr().out


def test_a_seller_that_cannot_be_asked_is_not_a_refusal(shop, capsys):
    pages, check, _ = shop
    del pages[f"{ORIGIN}/commitments/kestrel.json"]
    assert check() == 2
    assert "could not check" in capsys.readouterr().err


def test_the_retail_pack_is_the_repositorys_own():
    root = Path(bc.__file__).resolve().parents[3]
    assert json.loads((root / "packs/admission-retail/compiled/pack-definition.json").read_text())["pack_id"].startswith("asg/admission_retail/")


def test_the_deploy_runs_it_then_a_guest_deal_in_steps_that_take_no_seller_off():
    yaml = pytest.importorskip("yaml")
    wf = Path(bc.__file__).resolve().parents[3] / ".github/workflows/hosted-sellers-deploy.yml"
    step, deal = yaml.safe_load(wf.read_text())["jobs"]["deploy"]["steps"][-2:]
    assert 'docker run --rm --entrypoint python "$DIGEST" hosted/buyer_check.py' in step["run"]
    assert not re.search(r"gcloud|rollback", step["run"]) and 'exit "$code"' in step["run"]
    assert 'hosted/tests/hand_guests.py /tmp/none "$s" /tmp/hand' in deal["run"] and 'exit "$failed"' in deal["run"]
    assert not re.search(r"gcloud|rollback", deal["run"])
