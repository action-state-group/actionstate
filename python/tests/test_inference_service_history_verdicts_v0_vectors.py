# SPDX-License-Identifier: BSD-3-Clause
"""The verdict counts vectors (``vectors/inference-service-history-verdicts-v0/``), checked from
their inputs alone.

The evaluator here reads each case's History artifact and applies the profile's rules to its
``verdict_counts`` member (§4.3, §5.3, §6.2, §6.3) with its own code, not the generator's. It must
agree with every case's ``expected`` block, and the generator must regenerate the directory
byte for byte. The IP envelope checks and the other History properties are those of
``test_inference_service_history_v0_vectors.py`` for the same frame; this module checks only
what the member adds.

``receipt-audit-vectors.json`` is the second file of the directory (§5.4, ``inference-service-history/4``):
record-level counting cases and Histories whose ``receipt_audit_counts`` member is checked here with its own
code. ``vectors.json``, the referee verdict counts, keeps its bytes.
"""
from __future__ import annotations

import base64
import hashlib
import json
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "python" / "scripts"))
import generate_inference_service_history_verdicts_v0_vectors as gen  # noqa: E402

DIR = ROOT / "testdata" / "inference-service-history-verdicts-v0"
AUDIT = DIR / "receipt-audit-vectors.json"
# SHA-256 of vectors.json: the referee verdict vectors are frozen (§5.3, §5.4), as they were before /4 but for the
# interop profile their exchanges name, evidence-interop/3 (capsule-evidence#1167).
REFEREE_VECTORS_SHA256 = "6c0b52eaba0e892f484944306daf910e9a5043a6313e3fcded1a570e6bb2f610"
RESULTS = ["corroborated", "contradicted", "inconclusive", "not_comparable"]
# The order a verifier reports the first failing property in.
ORDER = ["artifact_form", "units", "labels", "period_alignment", "period_floor"]


def corpus() -> dict:
    return json.loads((DIR / "vectors.json").read_text())


def artifact_of(case: dict) -> dict:
    envelope = json.loads(case["inputs"]["reply"]["octets_text"])
    raw = envelope["artifact"]
    return json.loads(base64.urlsafe_b64decode(raw + "=" * (-len(raw) % 4)))


def fails(case: dict) -> set[str]:
    """The History properties the case's verdict counts break, by the profile's rules."""
    art = artifact_of(case)
    floor = corpus()["period_policy"]["document"]["floor"]
    out: set[str] = set()
    v = art.get("verdict_counts")
    if "verdict_counts" not in art.get("declared", []) or v is None:
        return {"artifact_form"}
    if v.get("check") != "referee_verdict" or v.get("signed_by") != "checker":
        out.add("artifact_form")
    if v.get("policy") != corpus()["period_policy"]["digest"]:
        out.add("period_alignment")
    counted = art["period_counts"]["periods"]
    if [(p["from"], p["to"]) for p in v["periods"]] != [(p["from"], p["to"]) for p in counted]:
        out.add("period_alignment")
    for period in v["periods"]:
        cells = period["cells"]
        # Results appear in the order of §5.3, each as models in hash order, then the total.
        position = [RESULTS.index(c["dimension"]["result"]) if c["dimension"].get("result") in RESULTS else -1
                    for c in cells]
        if -1 in position or position != sorted(position):
            out.add("artifact_form")
            continue
        for index, _result in enumerate(RESULTS):
            group = [c for c, p in zip(cells, position) if p == index]
            models = [c for c in group if "model_hash" in c["dimension"]]
            totals = [c for c in group if "model_hash" not in c["dimension"]]
            if [c["dimension"]["model_hash"] for c in models] != sorted(c["dimension"]["model_hash"]
                                                                       for c in models):
                out.add("artifact_form")
            if len(totals) != 1 or group[-1] is not totals[0]:
                out.add("artifact_form")
                continue
            for c in group:
                if c["unit"] != "referee_verdicts":
                    out.add("units")
                if c["label"] != "self_reported":
                    out.add("labels")
                if c.get("suppressed") is None:
                    if c["value"] is None or c["value"] < floor:
                        out.add("period_floor")
                elif c["value"] is not None or c["suppressed"] not in ("below_floor", "complementary"):
                    # §6.2: a withheld cell states no value and one of the two reasons.
                    out.add("period_floor")
            total = totals[0]
            withheld = [c for c in models if c.get("suppressed") is not None]
            published = sum(c["value"] for c in models if c.get("suppressed") is None)
            if total.get("suppressed") is None:
                # §6.2 item 3: one withheld model beside a published total gives it away.
                if len(withheld) == 1:
                    out.add("period_floor")
                if published > total["value"] or (not withheld and published != total["value"]):
                    out.add("period_floor")
    return out


def test_every_case_agrees_with_the_independent_evaluation():
    data = corpus()
    assert data["count"] == len(data["cases"]) == 15
    for case in data["cases"]:
        expected = set(case["expected"]["fails"])
        got = fails(case)
        assert got == expected, (case["id"], got, expected)
        assert case["expected"]["accepted"] is (not expected), case["id"]
        reported = case["expected"]["history_properties"]
        assert {p for p, s in reported.items() if s == "FAIL"} == expected, case["id"]
        # §8.3: the properties up to the first failing one in the profile's order are reported when
        # artifact_form fails (none after it); otherwise every property is.
        if "artifact_form" in expected:
            assert list(reported) == gen.g.STANDARD_PROPS[:3], case["id"]
        else:
            assert list(reported) == gen.g.STANDARD_PROPS, case["id"]
        assert expected <= set(ORDER)


def test_the_positive_case_withholds_what_the_floor_withholds():
    case = corpus()["cases"][0]
    art = artifact_of(case)
    p1 = art["verdict_counts"]["periods"][0]["cells"]
    contradicted = [c for c in p1 if c["dimension"]["result"] == "contradicted"]
    assert [c.get("suppressed") for c in contradicted] == ["below_floor", "below_floor"]
    p2 = art["verdict_counts"]["periods"][1]["cells"]
    reasons = sorted(c["suppressed"] for c in p2
                     if c["dimension"]["result"] == "contradicted" and "suppressed" in c)
    assert reasons == ["below_floor", "complementary"]


def test_the_directory_is_regenerated_byte_for_byte():
    with tempfile.TemporaryDirectory() as tmp:
        # The README is written by hand and listed in SHA256SUMS with the generated files.
        (Path(tmp) / "README.md").write_bytes((DIR / "README.md").read_bytes())
        gen.write(Path(tmp))
        for name in ("vectors.json", "receipt-audit-vectors.json", "manifest.json", "SHA256SUMS"):
            assert (Path(tmp) / name).read_bytes() == (DIR / name).read_bytes(), name


def test_sha256sums_list_every_file():
    sums = dict(line.split("  ")[::-1] for line in (DIR / "SHA256SUMS").read_text().splitlines())
    for path in DIR.iterdir():
        if path.name == "SHA256SUMS":
            continue
        assert sums[path.name] == hashlib.sha256(path.read_bytes()).hexdigest()


# ---------------------------------------------------------------------------
# Receipt audits (§5.4)
# ---------------------------------------------------------------------------

AUDIT_RESULTS = ["passed", "failed"]


def audits() -> dict:
    return json.loads(AUDIT.read_text())


def recount(records: list[dict]) -> list[dict]:
    """§5.4 over the three closed days of 1 to 3 October, from the records alone: a record counts when the
    requesting node is a party and the result is passed or failed; one attempt (its exchange and attempt
    identifier) counts once, by the first such record the log committed, on the day it committed it."""
    days = [{"passed": 0, "failed": 0} for _ in range(3)]
    counted: set[tuple[str, str]] = set()
    for r in records:  # log order
        key = (r["exchange"], r["attempt"])
        if (r["signer"] != "requester" or r["trusted"] is not True or not r["attempt"] or not r["exchange"]
                or r["result"] not in AUDIT_RESULTS or key in counted):
            continue
        counted.add(key)
        day = int(r["committed_at"][8:10]) - 1  # "2026-10-DD": the policy's epoch is 1 October, a day long
        if 0 <= day < 3:
            days[day][r["result"]] += 1
    return days


def audit_fails(case: dict) -> set[str]:
    art = artifact_of(case)
    floor = audits()["period_policy"]["document"]["floor"]
    v = art.get("receipt_audit_counts")
    if "receipt_audit_counts" not in art.get("declared", []) or v is None:
        return {"artifact_form"}
    out: set[str] = set()
    if v.get("check") != "receipt_audit" or v.get("signed_by") != "requesting_node":
        out.add("artifact_form")
    if v.get("policy") != audits()["period_policy"]["digest"]:
        out.add("period_alignment")
    if [(p["from"], p["to"]) for p in v["periods"]] != [(p["from"], p["to"]) for p in art["period_counts"]["periods"]]:
        out.add("period_alignment")
    for period in v["periods"]:
        cells = period["cells"]
        # §5.4: one cell for each of passed and failed, in that order, with no dimension but the result.
        if [c["dimension"] for c in cells] != [{"result": r} for r in AUDIT_RESULTS]:
            out.add("artifact_form")
            continue
        for c in cells:
            if c["unit"] != "receipt_audits":
                out.add("units")
            if c["label"] != "self_reported":
                out.add("labels")
            if c.get("suppressed") is None:
                if c["value"] is None or c["value"] < floor:
                    out.add("period_floor")
            elif c["value"] is not None or c["suppressed"] not in ("below_floor", "complementary"):
                out.add("period_floor")
    return out


def test_the_referee_verdict_vectors_keep_their_bytes():
    assert hashlib.sha256((DIR / "vectors.json").read_bytes()).hexdigest() == REFEREE_VECTORS_SHA256
    assert corpus()["count"] == 15


def test_every_receipt_audit_case_agrees_with_the_independent_evaluation():
    data = audits()
    assert data["count"] == len(data["cases"]) == 36
    assert data["history_profile"] == "inference-service-history/4" and data["unit"] == "receipt_audits"
    kinds = {c["kind"] for c in data["cases"]}
    assert kinds == {"counting", "history"}
    for case in data["cases"]:
        if case["kind"] == "counting":
            times = [r["committed_at"] for r in case["inputs"]["records"]]
            if case["id"] != "audit-log-order-not-timestamp-order":  # the one case that pins log order over time
                assert times == sorted(times), case["id"]
            got = recount(case["inputs"]["records"])
            want = [{k: p[k] for k in AUDIT_RESULTS} for p in case["expected"]["counts"]]
            assert got == want, case["id"]
            assert [(p["from"], p["to"]) for p in case["expected"]["counts"]] == [
                (f"2026-10-0{i + 1}T00:00:00Z", f"2026-10-0{i + 2}T00:00:00Z") for i in range(3)], case["id"]
            continue
        expected = set(case["expected"]["fails"])
        # A /4 definition that lists no receipt_audit_counts member has nothing here to check (§5.4: optional).
        listed = {m["name"] for m in case["inputs"]["definition"]["members"]}
        got = audit_fails(case) if "receipt_audit_counts" in listed else set()
        assert got == expected, (case["id"], got, expected)
        assert case["expected"]["accepted"] is (not expected), case["id"]
        reported = case["expected"]["history_properties"]
        assert {p for p, s in reported.items() if s == "FAIL"} == expected, case["id"]
        names = gen.g.STANDARD_PROPS[:3] if "artifact_form" in expected else gen.g.STANDARD_PROPS
        assert list(reported) == names, case["id"]
        assert case["inputs"]["definition"]["profile"] == "inference-service-history/4", case["id"]


def test_the_held_audit_cells_are_the_recount_of_the_stream():
    data = audits()
    stream = next(c for c in data["cases"] if c["id"] == "audit-stream-held")["inputs"]["records"]
    held = recount(stream)
    assert held == [{"passed": 9, "failed": 3}, {"passed": 5, "failed": 0}, {"passed": 12, "failed": 6}]
    case = next(c for c in data["cases"] if c["id"] == "receipt-audit-counts-held")
    for period, per in zip(artifact_of(case)["receipt_audit_counts"]["periods"], held):
        for cell in period["cells"]:
            n = per[cell["dimension"]["result"]]
            if n < 5:
                assert cell == {**cell, "value": None, "suppressed": "below_floor"}
            else:
                assert cell["value"] == n and "suppressed" not in cell
    # A record that is committed after a period's end never counts in it, a requesting node that is not a
    # party never counts, and unverified never counts: the stream holds each kind, and none changes a figure.
    results = {r["result"] for r in stream}
    assert "unverified" in results and any(r["signer"] != "requester" for r in stream)


def test_the_two_counts_are_kept_apart_in_one_history():
    case = next(c for c in audits()["cases"] if c["id"] == "receipt-audit-counts-beside-verdict-counts")
    art = artifact_of(case)
    assert art["verdict_counts"]["check"] == "referee_verdict" and art["verdict_counts"]["signed_by"] == "checker"
    assert art["receipt_audit_counts"]["check"] == "receipt_audit"
    alone = artifact_of(next(c for c in audits()["cases"] if c["id"] == "receipt-audit-counts-held"))
    assert art["receipt_audit_counts"] == alone["receipt_audit_counts"]  # the referee counts change no audit cell
    referee_alone = artifact_of(next(c for c in audits()["cases"] if c["id"] == "verdict-counts-alone-under-4"))
    assert "receipt_audit_counts" not in referee_alone
    assert art["verdict_counts"] == referee_alone["verdict_counts"]  # the audit counts change no referee cell
    units = {c["unit"] for p in art["verdict_counts"]["periods"] for c in p["cells"]}
    assert units == {"referee_verdicts"}
    units = {c["unit"] for p in art["receipt_audit_counts"]["periods"] for c in p["cells"]}
    assert units == {"receipt_audits"}


def test_building_the_set_leaves_the_generators_switches_as_they_were():
    before = (gen.g.PROFILE, gen.g.SET, gen.g.STATUS)
    gen.audit_cases()
    assert (gen.g.PROFILE, gen.g.SET, gen.g.STATUS) == before


def test_a_later_import_of_the_v3_generator_still_builds_under_interop_3():
    """The set imports the /1 to /3 generators; one imported only for it is dropped afterwards, so that a later
    import in the same process runs the /1 generator's own set-up again."""
    code = ("import sys; sys.path.insert(0, %r); import generate_inference_service_history_verdicts_v0_vectors as v; "
            "v.build(); import generate_inference_service_history_v3_vectors as v3; print(v3.g.PROFILE)"
            % str(ROOT / "python" / "scripts"))
    done = subprocess.run([sys.executable, "-c", code], capture_output=True, text=True, check=True)
    assert done.stdout.strip() == "evidence-interop/3"
