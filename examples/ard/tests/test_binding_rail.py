# SPDX-License-Identifier: Apache-2.0
"""The controller binding and the rail the demo passes to capsulectl (evidencebook-skills#628, evidencebook#1185 and #1186):
``deal report --ruling FILE --binding FILE`` for a ruled deal, and ``deal settle --status ... --rail TOKEN`` on the test
rail. The end-to-end assertions (the sealed report's ``ruling.independence``, the settle record's rail) are in test_e2e.py."""
import json
import time
from pathlib import Path

import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey, Ed25519PublicKey

import adjudicator as adj
import party as pt
import wire

DEAL = "deal-0123456789abcdef"


def _seed(path: Path) -> str:
    key = Ed25519PrivateKey.generate()
    from cryptography.hazmat.primitives import serialization as s
    raw = key.private_bytes(s.Encoding.Raw, s.PrivateFormat.Raw, s.NoEncryption())
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(raw.hex() + "\n")
    return key.public_key().public_bytes_raw().hex()


def _jcs(record: dict) -> bytes:
    return json.dumps({k: v for k, v in record.items() if k != "sigs"}, sort_keys=True, separators=(",", ":"),
                      ensure_ascii=False).encode()


def test_the_binding_record_has_the_form_capsulectl_reads_and_two_valid_signatures(tmp_path):
    a_id, b_id = _seed(tmp_path / "adj.key"), _seed(tmp_path / "maya" / "deal" / "signing.seed")
    now = time.time()
    r = adj.binding_record(tmp_path / "adj.key", tmp_path / "maya" / "deal" / "signing.seed", now=now)
    # the members controller-binding/0 requires (agent-action-capsule go/controllerbinding wellFormed)
    assert r["binding_version"] == "controller-binding/0" and r["claim"] == "same_controller_asserted"
    assert r["method"] == "dual_signature/0" and r["revocation"] == "revocation_statement/0"
    assert r["keys"] == sorted([a_id, b_id]) and r["keys"][0] < r["keys"][1]
    assert r["not_before"] <= r["issued_at"] < r["not_after"]
    assert r["not_before"] < time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(now))  # holds at an earlier stamp too
    assert [s["key_id"] for s in r["sigs"]] == r["keys"]
    for s in r["sigs"]:  # each key signed the record without its sigs
        Ed25519PublicKey.from_public_bytes(bytes.fromhex(s["key_id"])).verify(bytes.fromhex(s["sig"]), _jcs(r))


class _Recorder:
    def __init__(self):
        self.calls = []

    def run(self, *args):
        self.calls.append(list(args))
        return {}


def _party(tmp_path) -> tuple[pt.Party, _Recorder]:
    p = pt.Party.__new__(pt.Party)  # a Party made without capsulectl: only its folder and runner matter here
    p.dir = tmp_path / "maya"
    p.dir.mkdir()
    p.name = "maya"
    p.tmp = lambda name: str(p.dir / name)  # type: ignore[method-assign]
    rec = _Recorder()
    p.run = rec.run  # type: ignore[method-assign]
    return p, rec


def test_a_report_passes_the_ruling_and_binding_only_when_both_files_are_held(tmp_path):
    p, rec = _party(tmp_path)
    assert p.ruling_args(DEAL) == []  # no ruling, no binding
    wire.send_json(tmp_path, "maya", DEAL, "ruling", {"ruling": "x"})
    assert p.ruling_args(DEAL) == []  # a ruling alone: no binding, so no flags and no independence member
    wire.send_json(tmp_path, "maya", DEAL, "binding", {"claim": "same_controller_asserted"})
    got = p.ruling_args(DEAL)
    assert got == ["--ruling", str(wire.path(tmp_path, "maya", DEAL, "ruling")),
                   "--binding", str(wire.path(tmp_path, "maya", DEAL, "binding"))]
    p.report(DEAL)
    assert rec.calls[-1] == ["report", "--deal", DEAL, "--read-only", *got]
    p.bundle(DEAL)  # her own copy carries them; a copy shared with the adjudicator or a withheld one does not
    assert rec.calls[-1][-4:] == got
    p.bundle(DEAL, withheld=True)
    assert "--ruling" not in rec.calls[-1]


def test_settle_legs_carry_the_rail_given_and_never_on_sent(tmp_path):
    p, rec = _party(tmp_path)
    p.pay_leg(DEAL, "chk", rail="simulated")
    sent, settled = rec.calls
    assert sent[:3] == ["settle", "--deal", DEAL] and "--sent" in sent and "--rail" not in sent  # --sent refuses it
    assert settled[settled.index("--rail") + 1] == "simulated" and "--status" in settled
    p.received_leg(DEAL, 1000, "ref", rail="simulated")
    assert rec.calls[-1][rec.calls[-1].index("--rail") + 1] == "simulated"
    p.payment_failed(DEAL, "chk", rail="lightning")  # a real rail passes its own id
    assert rec.calls[-1][rec.calls[-1].index("--rail") + 1] == "lightning"
    rec.calls.clear()
    p.pay_leg(DEAL, "chk")  # a run that does not know its rail passes nothing: the record says nothing about it
    p.received_leg(DEAL, 1000, "ref")
    p.payment_failed(DEAL, "chk")
    assert not any("--rail" in c for c in rec.calls)


SIMULATED_REFUSAL = ("check chk is for a simulated payment (no money moves), and a ln.payment_hash reference is a Lightning "
                     "payment. Nothing was sent: run deal check again with the rail the payment will run on")


def _sent_types(rec: _Recorder) -> list[str]:
    return [c[c.index("--payment-ref-type") + 1] for c in rec.calls if "--sent" in c]


def _refusing(tmp_path, why: str) -> tuple[pt.Party, _Recorder]:
    """A party whose capsulectl refuses a ``ln.payment_hash`` send with ``why``."""
    p, rec = _party(tmp_path)

    def run(*args):
        rec.run(*args)
        if "--sent" in args and "ln.payment_hash" in args:
            raise pt.Refused(why)
        return {}
    p.run = run  # type: ignore[method-assign]
    return p, rec


def test_the_fake_rails_reference_goes_as_an_order_id_only_when_a_lightning_one_is_refused(tmp_path):
    p, rec = _refusing(tmp_path, SIMULATED_REFUSAL)
    p.pay_leg(DEAL, "chk", rail="simulated")
    assert _sent_types(rec) == ["ln.payment_hash", "acp.order_id"]
    (tmp_path / "release").mkdir()
    p, rec = _party(tmp_path / "release")
    p.pay_leg(DEAL, "chk", rail="simulated")  # a released capsulectl takes it, and seals what it always did
    assert _sent_types(rec) == ["ln.payment_hash"]


@pytest.mark.parametrize("rail,why", [("lightning", SIMULATED_REFUSAL), ("", SIMULATED_REFUSAL),
                                      ("simulated", "over your limit")])
def test_no_other_refusal_or_rail_changes_the_reference_type(tmp_path, rail, why):
    p, rec = _refusing(tmp_path, why)
    with pytest.raises(pt.Refused, match=why[:10]):
        p.sending(DEAL, "chk", rail=rail)
    assert _sent_types(rec) == ["ln.payment_hash"]


def test_the_payer_legs_reference_type_is_read_from_its_file(tmp_path):
    leg = tmp_path / "leg.json"
    leg.write_text(json.dumps({"settlement": {"payment_ref": {"type": "acp.order_id", "value": "r"}}}))
    assert pt.payment_ref_type(leg) == "acp.order_id"
    leg.write_text("{}")
    assert pt.payment_ref_type(leg) == "ln.payment_hash"
    with pytest.raises(OSError):  # never a guess for a file that was not read
        pt.payment_ref_type(tmp_path / "gone.json")


def test_the_binding_is_written_once_for_the_buyer_only(tmp_path):
    home = tmp_path
    a = adj.Adjudicator(home)
    _seed(a.key_file)
    _seed(home / "maya" / "deal" / "signing.seed")
    case = {"deal_id": DEAL, "parties": {"buyer": "maya", "seller": "kestrel"}}
    a._send_binding(case)
    first = wire.path(home, "maya", DEAL, "binding").read_bytes()
    a._send_binding(case)  # a ruling sent again again does not move the window
    assert wire.path(home, "maya", DEAL, "binding").read_bytes() == first
    assert not wire.path(home, "kestrel", DEAL, "binding").exists()
    # a buyer with no seed here (not the operator's party) gets none
    a._send_binding({"deal_id": DEAL, "parties": {"buyer": "someone", "seller": "kestrel"}})
    assert not wire.path(home, "someone", DEAL, "binding").exists()
