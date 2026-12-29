# SPDX-License-Identifier: Apache-2.0
"""The Ledger module and its page: capsule-emit's ``ledger view --html``, moved
here (its HTML assertions came from capsule-emit's ``test_viewer.py``), under
agent-action-capsule's presentation contract.

Every record is built and signed by ``capsule_evidence.produce``. Its evidence
file is the one its producer hands over: agent-action-capsule's unproven
bundle of every record (these records carry no checkpoint), or its
``build_evidence_bundle`` over a checkpointed CLL log. Every result is
capsule-emit's ``check_evidence_file`` of that file.
"""
from __future__ import annotations

import dataclasses
import importlib.util
import json
import re
import types
from pathlib import Path

import jsonschema
import pytest
from agent_action_capsule.bundle import build_unproven_bundle
from capsule_evidence.evidence_file import Check, check_evidence_file
from evidence_report_helpers import (
    capsule_input,
    exported_bundle,
    frozen_check,
    ledger_records,
    no_link_or_script,
    node_key,
    signed_record,
)

from capsule_viewer.evidence_report import BundleMismatch
from capsule_viewer.kit.contract import check_fragment, check_module_renders
from capsule_viewer.ledger import (
    MANIFEST,
    LedgerModel,
    LedgerModule,
    check_and_render,
    context_from_check,
    ledger_page,
    row,
)
from capsule_viewer.ledger.__main__ import main
from capsule_viewer.ledger.module import _verdict_cell
from capsule_viewer.registry import AmbiguityError, Registry, co_matchable
from capsule_viewer.shell import FAILED, REFUSAL

AAC = Path(__file__).parent / "testdata" / "aac-presentation"
GOLDENS = Path(__file__).parent / "testdata" / "ledger"
OVER_CAP = [{"name": "AmountUnderCap", "passed": False, "reason": "over cap"}, {"name": "VendorKnown", "passed": False, "reason": "unknown vendor"}]


@pytest.fixture
def ledger(tmp_path) -> list[dict]:
    """A grant, a write under it that passed its gate, and one refused."""
    _, identity = node_key(tmp_path / "k.pem")
    return ledger_records(identity, over_cap=OVER_CAP)


def _bundle(records: list[dict]) -> dict:
    """The evidence file of a ledger with no checkpoint, as its producer makes
    one: every record, the last as the root, with no log proof."""
    return build_unproven_bundle(records, root=records[-1]["capsule_id"])


def _outcome(page: str) -> str:
    return re.search(r'data-outcome="([a-z_]+)">', page).group(1)


def _rows(page: str) -> int:
    body = page[page.index("<tbody>") : page.index("</tbody>")] if "<tbody>" in page else ""
    return body.count("<tr>")


# -- the page capsule-emit drew, moved -----------------------------------------


def test_every_record_is_a_row_with_its_id_action_and_actor(ledger):
    records = ledger
    check, page = check_and_render(_bundle(records), source="demo.jsonl")
    assert check.verdict == "INCOMPLETE"  # no signed checkpoint: not tied to any log
    assert _outcome(page) == "incomplete"
    assert _rows(page) == 3
    for record in records:
        assert record["capsule_id"][:16] in page
    assert "acme-co (authority-grant)" in page
    assert f"agent [↑ dispatched:{records[0]['capsule_id'][:8]}] (confirmed)" in page
    assert f"confirms→{records[0]['capsule_id'][:8]}…" in page
    assert "spend:dispatched_unconfirmed" in page and "spend:applied" not in page and "spend:rejected" in page


def test_a_refusal_is_marked_and_counted_and_a_normal_record_is_not(ledger):
    _, page = check_and_render(_bundle(ledger), source="demo.jsonl")
    assert page.count('data-refusal="true"') == 1 and page.count('data-refusal="false"') == 2
    assert "REFUSED (over-authority)" in page
    assert re.search(r'<dt class="cv-metric__label">Records</dt><dd class="cv-metric__value">3</dd>', page)
    assert re.search(r'<dt class="cv-metric__label">Refusals</dt><dd class="cv-metric__value">1</dd>', page)
    assert "demo.jsonl" in page


def test_gate_checks_show_with_their_reasons(ledger):
    _, page = check_and_render(_bundle(ledger))
    assert '<span class="cv-muted" data-gate="pass">✓ AmountUnderCap</span>' in page
    assert '<span class="cv-tone--negative" data-gate="fail">✗ VendorKnown (unknown vendor)</span>' in page
    assert "over cap" in page


def test_each_records_identity_and_signature_are_the_verifiers(ledger):
    records = ledger
    check, page = check_and_render(_bundle(records))
    for record in records:
        assert f"Record {record['capsule_id']}" in page
    assert page.count("intact; signature authored") == 3
    assert [r.signature for r in check.records] == ["authored"] * 3


def test_a_tampered_record_is_the_refusal_with_no_row(ledger):
    bundle = _bundle(ledger)
    records = bundle["records"]
    records[1]["timestamp"] = "1999-01-01T00:00:00Z"
    check, page = check_and_render(bundle)
    assert check.verdict == "INVALID" and _outcome(page) == "failed"
    assert REFUSAL in page and _rows(page) == 0 and "REFUSED" not in page
    assert f"Record {records[1]['capsule_id']}" in page and "does not match its id" in page


def test_a_tampered_signature_is_the_refusal(ledger):
    bundle = _bundle(ledger)
    records = bundle["records"]
    sig = records[0]["signature"]
    records[0]["signature"] = sig[:-4] + ("1111" if sig.endswith("0000") else "0000")
    check, page = check_and_render(bundle)
    assert check.verdict == "INVALID" and REFUSAL in page and _rows(page) == 0
    assert "producer_signature_invalid:" in page and "signature invalid" in page


def test_the_page_is_offline(ledger):
    _, page = check_and_render(_bundle(ledger))
    csp = re.search(r'http-equiv="Content-Security-Policy" content="([^"]+)"', page).group(1)
    assert "default-src &#x27;none&#x27;" in csp and "connect-src &#x27;none&#x27;" in csp
    assert not re.search(r"\s(src|href)=|<script|https?://|@import|url\(", page)


# -- the cli -------------------------------------------------------------------


def test_the_cli_writes_the_page_and_exits_with_the_verdict(ledger, tmp_path, capsys):
    path = tmp_path / "bundle.json"
    path.write_text(json.dumps(_bundle(ledger)), encoding="utf-8")
    out = tmp_path / "out.html"
    assert main([str(path), "-o", str(out)]) == 2  # INCOMPLETE
    assert "ledger: INCOMPLETE — wrote 3 record(s)" in capsys.readouterr().out
    page = out.read_text(encoding="utf-8")
    assert _rows(page) == 3 and "AmountUnderCap" in page


def test_the_cli_draws_a_bundle_capsule_evidence_proved_as_verified(tmp_path, capsys):
    """A bundle proving the whole log under its signed checkpoint: the page
    is verified and the command exits 0."""
    path, _ = exported_bundle(tmp_path)
    capsys.readouterr()
    out = tmp_path / "out.html"
    assert main([str(path), "-o", str(out)]) == 0  # VALID
    assert "ledger: VALID — wrote 3 record(s)" in capsys.readouterr().out
    page = out.read_text(encoding="utf-8")
    assert _outcome(page) == "verified" and _rows(page) == 3
    assert "claimed log position" not in page and "log position 1;" in page


def test_the_cli_exits_1_on_a_tampered_bundle(ledger, tmp_path):
    bundle = _bundle(ledger)
    bundle["records"][1]["timestamp"] = "1999-01-01T00:00:00Z"
    path = tmp_path / "bundle.json"
    path.write_text(json.dumps(bundle), encoding="utf-8")
    assert main([str(path), "-o", str(tmp_path / "out.html")]) == 1


@pytest.mark.parametrize("content, words", [("", "not a readable JSON file"), (None, "not a readable JSON file"),
                                            ("[]", "not a JSON object")])
def test_the_cli_refuses_a_file_that_is_not_an_evidence_file(tmp_path, capsys, content, words):
    path = tmp_path / "bundle.json"
    if content is not None:
        path.write_text(content, encoding="utf-8")
    assert main([str(path), "-o", str(tmp_path / "out.html")]) == 1
    assert words in capsys.readouterr().err
    assert not (tmp_path / "out.html").exists()


@pytest.mark.parametrize("records", [None, 5, "abc", {"a": 1}])
def test_the_cli_draws_the_refusal_for_malformed_records(tmp_path, capsys, records):
    """A file whose ``records`` is not a list fails the check; the page still
    shows that refusal instead of the command crashing."""
    path = tmp_path / "bundle.json"
    path.write_text(json.dumps({"bundle_kind": "evidence-bundle/v2", "bundle_version": "2", "records": records}))
    out = tmp_path / "out.html"
    assert main([str(path), "-o", str(out)]) == 1  # INVALID
    assert "ledger: INVALID — wrote 0 record(s)" in capsys.readouterr().out
    page = out.read_text(encoding="utf-8")
    assert _rows(page) == 0


# -- the contract --------------------------------------------------------------


def test_a_result_for_another_ledger_is_refused(ledger, tmp_path):
    records = ledger
    bundle = _bundle(records)
    other = _bundle(records[:2])
    with pytest.raises(BundleMismatch):
        ledger_page(bundle, check_evidence_file(other))


def test_a_module_failure_leaves_the_verification_as_it_was(ledger, monkeypatch):
    bundle = _bundle(ledger)
    check = check_evidence_file(bundle)
    good = ledger_page(bundle, check)

    def boom(self, model, services):
        raise RuntimeError("module failure")

    monkeypatch.setattr(LedgerModule, "render", boom)
    failed = ledger_page(bundle, check)
    assert FAILED in failed and _rows(failed) == 0
    verification = re.compile(r'<div class="cv-verification" data-cv="verification-details">.*?</ul></div>', re.S)
    assert verification.findall(failed)[-1] == verification.findall(good)[-1]
    assert _outcome(failed) == _outcome(good) == "incomplete"


def test_an_altered_result_shows_as_altered(ledger):
    """The page shows the verifier's result, not one of its own: a VALID-looking
    result is never upgraded, a failed one never softened."""
    bundle = _bundle(ledger)
    check = check_evidence_file(bundle)
    failed = dataclasses.replace(check, checks=[*check.checks[:2], dataclasses.replace(check.checks[2], status="fail")])
    assert REFUSAL in ledger_page(bundle, failed)
    assert _outcome(ledger_page(bundle, check)) == "incomplete"


def test_a_valid_result_is_verified_with_every_row(ledger):
    """This ledger's file carries no signed checkpoint, so capsule-emit calls
    it INCOMPLETE at best; a VALID result (as for a file built with one) draws
    as verified, with the rows."""
    bundle = _bundle(ledger)
    check = check_evidence_file(bundle)
    valid = dataclasses.replace(check, checks=[dataclasses.replace(c, status="pass", findings=()) for c in check.checks])
    assert valid.verdict == "VALID"
    page = ledger_page(bundle, valid)
    assert _outcome(page) == "verified" and _rows(page) == 3 and REFUSAL not in page


def test_hostile_record_text_and_ledger_name_are_text(tmp_path):
    _, identity = node_key(tmp_path / "k.pem")
    hostile = '<script>alert(1)</script><a href="javascript:alert(1)">x</a>'
    record = signed_record(identity, capsule_input(0, "write_po", developer=hostile, operator=hostile), payload={"step": 0},
                           gate_checks=[{"name": hostile, "passed": False, "reason": hostile}])
    _, page = check_and_render(_bundle([record]), source=hostile)
    no_link_or_script(page)
    assert "&lt;script&gt;alert(1)&lt;/script&gt;" in page


@pytest.mark.parametrize("outcome, gate", [("verified", True), ("incomplete", True), ("failed", False), ("not_checked", False)])
def test_the_gate_passes_only_a_result_where_nothing_failed(ledger, outcome, gate):
    bundle = _bundle(ledger)
    context = context_from_check(bundle, check_evidence_file(bundle))
    altered = dataclasses.replace(context, verification=dataclasses.replace(context.verification, outcome=outcome))
    assert altered.verified is gate


def test_the_module_conforms_and_its_output_is_on_the_allowlist(ledger):
    bundle = _bundle(ledger)
    context = context_from_check(bundle, check_evidence_file(bundle))
    fragment = check_module_renders(LedgerModule("demo.jsonl"), context)
    assert check_fragment(fragment) == []
    assert 'data-level="L0"' in fragment and 'data-level="L1"' in fragment
    assert "cv-verification" not in fragment  # L2 is the core's, drawn by the shell


@pytest.mark.parametrize("depth, rows_open", [("L0", False), ("L1", True), ("L2", True)])
def test_depth_opens_the_rows_and_never_hides_a_check(ledger, depth, rows_open):
    check, page = check_and_render(_bundle(ledger), depth=depth)
    assert ('<details class="cv-drilldown" data-cv="drilldown" open>' in page) is rows_open
    assert _rows(page) == 3  # every level is in the document at every depth
    for record in check.records:
        assert f"Record {record.capsule_id}" in page
    with pytest.raises(ValueError):
        LedgerModule(depth="L3")


def test_a_module_that_draws_nothing_still_leaves_the_checks(ledger, monkeypatch):
    bundle = _bundle(ledger)
    monkeypatch.setattr(LedgerModule, "render", lambda self, model, services: "")
    page = ledger_page(bundle, check_evidence_file(bundle))
    assert "intact; signature authored" in page and _outcome(page) == "incomplete"


def test_what_the_file_carries_unchecked_is_listed(ledger):
    bundle = _bundle(ledger)
    check = dataclasses.replace(
        check_evidence_file(bundle), countersignatures=2, extensions=("x-a",), missing=("ab" * 32,)
    )
    page = ledger_page(bundle, check)
    assert "2 countersignature(s): carried, not verified" in page
    assert "Extension blocks: carried, not interpreted" in page and "x-a" in page
    assert "1 cited record(s) not in the file" in page
    assert "No witness receipt is checked" in page  # the witness check, whatever its status
    assert "no log position" in page


@pytest.mark.parametrize("membership, words", [("pass", "log position 7;"), ("withheld", "claimed log position 7, not proven"),
                                                ("fail", "claimed log position 7, not proven")])
def test_a_log_position_is_claimed_until_membership_is_proven(ledger, membership, words):
    bundle = _bundle(ledger)
    check = check_evidence_file(bundle)
    check = dataclasses.replace(
        check,
        checks=[dataclasses.replace(c, status=membership) if c.name == "per_record_membership" else c for c in check.checks],
        records=[dataclasses.replace(r, seq=7) for r in check.records],
    )
    page = ledger_page(bundle, check)
    assert words in page
    if membership != "pass":
        assert "log position 7;" not in page.replace("claimed log position 7", "")


def test_an_unverified_context_is_never_rendered(ledger):
    bundle = _bundle(ledger)
    bundle["records"][0]["operator"] = "edited"
    context = context_from_check(bundle, check_evidence_file(bundle))
    assert not context.verified and LedgerModule().canRender(context) is False
    with pytest.raises(ValueError):
        LedgerModule().buildModel(context)


def test_the_manifest_is_schema_valid_and_the_alternative_to_aacs_floor():
    schema = json.loads((AAC / "presentation-manifest-v0.json").read_text(encoding="utf-8"))
    validator = jsonschema.Draft202012Validator({**schema, "$ref": "#/$defs/PresentationManifest"})
    assert sorted(validator.iter_errors(MANIFEST), key=str) == []
    builtins = {p.stem: json.loads(p.read_text(encoding="utf-8")) for p in sorted((AAC / "builtin").glob("*.json"))}
    floors = [m for m in builtins.values() if m["fallback"]]
    assert [m["id"] for m in floors] == ["aac.builtin.no-aggregate/v0"]
    registry = Registry()
    registry.register(floors[0], lambda context: True)
    with pytest.raises(AmbiguityError):
        registry.register(MANIFEST, lambda context: True)
    # Never in the specific tier, so it never competes with a specific module.
    assert all(co_matchable(m, MANIFEST) and not m["fallback"] for m in builtins.values() if not m["fallback"])


def test_the_module_never_verifies():
    for name in ("capsule_viewer.ledger.module",):
        text = Path(importlib.util.find_spec(name).origin).read_text(encoding="utf-8")
        for forbidden in ("check_evidence_file", "verify", "hashlib", "bundle_digest", "disclosures"):
            assert forbidden not in text.replace("never verifies", ""), forbidden


@pytest.mark.parametrize(
    "record, actor",
    [
        ({"operator": "acme-co", "effect": {"type": "memory_write"}}, "acme-co (authority-grant)"),
        ({"chain": {"relation": "acted_under_authority", "parent_capsule_id": "aabbccdd1234"}}, "agent [↑ grant:aabbccdd]"),
        ({"chain": {"relation": "memory_delta", "parent_capsule_id": "aabbccdd1234"}}, "agent (memory-delta)"),
        ({"chain": {"relation": "acted_under_authority", "parent_capsule_id": "aabbccdd1234"},
          "effect": {"status": "planned"}, "disposition": {"decision": "denied"}}, "agent [↑ grant:aabbccdd] — REFUSED (over-authority)"),
        ({"developer": "agent@v1"}, "agent@v1"),
        ({}, "agent"),
    ],
)
def test_the_actor_lineage_labels_are_the_verifiers(record, actor):
    """Labels from older ledgers' chain relations too (capsule-emit's
    ``viewer._actor``, which its terminal table keeps)."""
    assert row(record).actor == actor


@pytest.mark.parametrize("case", sorted(p.name for p in GOLDENS.iterdir() if p.is_dir()))
def test_the_page_is_the_frozen_one(case):
    """``testdata/ledger/freeze.py`` wrote these; the JS offline test opens
    them. A change here is a change to the page: rerun it and review the diff."""
    path = GOLDENS / case
    bundle = json.loads((path / "bundle.json").read_text(encoding="utf-8"))
    check = frozen_check(json.loads((path / "check.json").read_text(encoding="utf-8")))
    assert ledger_page(bundle, check, source="ledger.jsonl") == (path / "page.html").read_text(encoding="utf-8")


@pytest.mark.parametrize(
    "witness, kind", [("pass", None), ("withheld", "not-witnessed"), (None, "witness-unreported")]
)
def test_a_verified_ledger_says_when_no_witness_receipt_was_checked(tmp_path, witness, kind):
    """evidencebook#209: a verified banner over a chain that checks only
    against its holder's own signatures carries a notice saying so; one whose
    witness receipt the verifier checked carries none."""
    _, bundle = exported_bundle(tmp_path)
    check = dataclasses.replace(
        check_evidence_file(bundle), witness=None if witness is None else Check("witnesses", witness)
    )
    page = ledger_page(bundle, check)
    assert _outcome(page) == "verified"
    notices = re.findall(r'data-notice="(not-witnessed|witness-unreported)"', page)
    assert notices == ([kind] if kind else [])
    if kind:
        # The notice sits right under the banner, before the rows.
        assert page.index(f'data-notice="{kind}"') < page.index("<tbody>")


@pytest.mark.parametrize(
    "witness, kind", [("pass", None), ("withheld", "not-witnessed"), (None, "witness-unreported")]
)
def test_a_ledger_whose_module_fails_keeps_the_witness_notice(tmp_path, monkeypatch, witness, kind):
    """The fallback page still shows the verified outcome in its checks, so it
    keeps the notice saying what that outcome does not cover."""
    _, bundle = exported_bundle(tmp_path)
    check = dataclasses.replace(
        check_evidence_file(bundle), witness=None if witness is None else Check("witnesses", witness)
    )

    def boom(self, model, services):
        raise RuntimeError("boom")

    monkeypatch.setattr(LedgerModule, "render", boom)
    page = ledger_page(bundle, check)
    assert FAILED in page and _outcome(page) == "verified"
    assert re.findall(r'data-notice="(not-witnessed|witness-unreported)"', page) == ([kind] if kind else [])


def test_a_ledger_with_no_signed_checkpoint_draws_no_witness_notice(ledger):
    """No checkpoint, so nothing for a witness to cover: the incomplete banner
    and the checkpoint check say the file is tied to no log."""
    bundle = _bundle(ledger)
    check = check_evidence_file(bundle)
    assert not check.checkpoint_authenticated
    page = ledger_page(bundle, check)
    assert _outcome(page) == "incomplete"
    assert "data-notice=\"not-witnessed\"" not in page and "data-notice=\"witness-unreported\"" not in page


def test_a_failing_ledger_draws_no_witness_notice(ledger):
    bundle = _bundle(ledger)
    edited = json.loads(json.dumps(bundle))
    edited["records"][0]["timestamp"] = "1999-01-01T00:00:00Z"
    page = ledger_page(edited, check_evidence_file(edited))
    assert REFUSAL in page and "data-notice=\"not-witnessed\"" not in page


@pytest.mark.parametrize("decision", ["reject", "denied"])
@pytest.mark.parametrize(
    "status, shown", [("dispatched", "spend:dispatched_unconfirmed"), ("confirmed", "spend:applied"), ("failed", "spend:failed")]
)
def test_a_refused_record_whose_action_ran_says_both(decision, status, shown):
    record = {"disposition": {"decision": decision, "verdict_class": "executed"}, "effect": {"type": "spend", "status": status}}
    r = row(record)
    assert (r.refusal, r.effect) == (True, shown)
    cell = str(_verdict_cell(r))
    assert "executed, policy refused" in cell and "cv-tone--negative" in cell and 'data-refusal="true"' in cell


@pytest.mark.parametrize(
    "verdict, status, ran",
    [
        ("executed", "dispatched", True),
        ("executed", "failed", True),
        ("", "confirmed", True),
        ("blocked", "dispatched", True),
        ("blocked", "planned", False),
        ("blocked", "", False),
    ],
)
def test_the_refusals_tile_says_how_many_were_executed_anyway(verdict, status, ran):
    record = {"disposition": {"decision": "denied", "verdict_class": verdict}, "effect": {"type": "spend", "status": status}}
    model = LedgerModel("demo.jsonl", (row(record),))
    assert (model.refusals, model.refused_but_executed) == (1, 1 if ran else 0)
    tiles = []
    services = types.SimpleNamespace(
        metric_grid=lambda metrics: tiles.extend(metrics) or "", data_table=lambda *a: "", drilldown=lambda *a, **k: ""
    )
    module = LedgerModule("demo.jsonl")
    module.render(model, services)
    assert [t.note for t in tiles if t.label == "Refusals"] == ["1 executed anyway" if ran else ""]


def test_an_accepted_record_keeps_its_words():
    record = {"disposition": {"decision": "accept", "verdict_class": "executed"}, "effect": {"type": "spend", "status": "dispatched"}}
    r = row(record)
    assert (r.refusal, r.effect) == (False, "spend:dispatched_unconfirmed")
    assert "policy refused" not in str(_verdict_cell(r))


def test_a_refusal_before_the_action_ran_names_the_effect_rejected():
    record = {"disposition": {"decision": "reject", "verdict_class": "blocked"}, "effect": {"type": "spend", "status": "planned"}}
    assert (row(record).refusal, row(record).effect) == (True, "spend:rejected")
    # No grant is named, so the actor says nothing about one, and a confirming parent is no grant either.
    assert row(record).actor == "agent"
    for relation in ("confirms", "memory_delta"):
        chain = {"relation": relation, "parent_capsule_id": "aabbccdd1234"}
        assert "over-authority" not in row({**record, "chain": chain}).actor
