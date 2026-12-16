#!/usr/bin/env python3
# SPDX-License-Identifier: BSD-3-Clause
"""Generate the conformance vectors of the verdict counts member of the Inference-Service History
Profile v0 (``spec/inference-service-history-profile-v0.md`` §4.3, §5.3, §6; open point SH-14).

They are built on the Standard History of ``generate_inference_service_history_v0_vectors.py``: the
same node stream, definition frame, period policy and card, with a third member, ``verdict_counts``,
that counts the referee verdicts the node holds about itself, per closed period, per model hash and
per result. Every expected status is stated by hand from the profile text and each case cites the
sections it comes from. Nothing here imports or runs a verifier.

The member's shape is fixed for these vectors only and is not registered (SH-12):
``{"check": "referee_verdict", "signed_by": "checker", "policy": <digest>, "periods": [...]}``; a
period lists, for each of the four results in the order of §5.3, one cell per model hash and then
the result's total, in the unit ``referee_verdicts``, labelled ``self_reported``. Each result is a
table of its own with the floor and complementary suppression of §6.2; no total across results is
listed. Whether the node or the other party asked the referee is not in the artifact (§5.3).

Output: ``vectors/inference-service-history-verdicts-v0/`` (or ``--out DIR``). Deterministic.
``README.md`` is never rewritten; every file in the directory is listed in ``SHA256SUMS``.
"""
from __future__ import annotations

import argparse
import copy
import importlib
import json
import sys
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import generate_inference_service_history_v0_vectors as g

ROOT = g.ROOT
DEFAULT_OUT = ROOT / "testdata" / "inference-service-history-verdicts-v0"
SET = "aac-inference-service-history-verdicts-v0"
SPEC = g.SPEC
NAME = "service_history_verdicts_example/0"
RESULTS = ["corroborated", "contradicted", "inconclusive", "not_comparable"]  # §5.3
UNIT = "referee_verdicts"
FLOOR = g.POLICY["floor"]
STATUS = ("Conformance vectors for the verdict counts member of the informational Inference-Service History "
          "Profile v0. Every key is a test key derived from a public seed; never use one for anything else.")

# What the node holds, per closed period (1 to 3 October): result -> model hash -> verdicts.
H1, H2 = g.shx(b"verdict vectors: model identity hash 1"), g.shx(b"verdict vectors: model identity hash 2")
HELD = [
    # Period 1: contradicted has 3 (under the floor, so its total is withheld); not_comparable has 5, the floor.
    {"corroborated": {H1: 9, H2: 6}, "contradicted": {H1: 3}, "inconclusive": {}, "not_comparable": {H2: 5}},
    # Period 2: contradicted has H1 7 and H2 2: H2 is under the floor beside a published total of 9, so
    # H1 is withheld with it (§6.2 item 3, complementary).
    {"corroborated": {H1: 5}, "contradicted": {H1: 7, H2: 2}, "inconclusive": {H2: 11}, "not_comparable": {}},
    # Period 3.
    {"corroborated": {H1: 20, H2: 8}, "contradicted": {}, "inconclusive": {H1: 5, H2: 6}, "not_comparable": {H1: 1}},
]


def vcell(result: str, model_hash: str | None, value: int | None, *, suppressed: str | None = None,
          unit: str = UNIT, label: str = "self_reported") -> dict:
    dimension = {"result": result} if model_hash is None else {"model_hash": model_hash, "result": result}
    c: dict[str, Any] = {"dimension": dimension, "label": label, "unit": unit, "value": value}
    if suppressed is not None:
        c["value"] = None
        c["suppressed"] = suppressed
    return c


def result_cells(result: str, per_model: dict[str, int]) -> list[dict]:
    """§6.2 by hand, one result's table: a cell under the floor is withheld; where a published total
    stands beside exactly one withheld model, the smallest other published model goes with it."""
    total = sum(per_model.values())
    below = [m for m, n in per_model.items() if n < FLOOR]
    comp: set[str] = set()
    if total >= FLOOR and len(below) == 1:
        others = [m for m in per_model if m not in below]
        if others:
            comp = {min(others, key=lambda m: (per_model[m], m))}
    cells = []
    for m in sorted(per_model):
        if m in below:
            cells.append(vcell(result, m, None, suppressed="below_floor"))
        elif m in comp:
            cells.append(vcell(result, m, None, suppressed="complementary"))
        else:
            cells.append(vcell(result, m, per_model[m]))
    cells.append(vcell(result, None, None, suppressed="below_floor") if total < FLOOR
                 else vcell(result, None, total))
    return cells


def verdict_counts(held: list[dict] = HELD) -> dict:
    periods = []
    for i, by_result in enumerate(held):
        cells = [c for r in RESULTS for c in result_cells(r, by_result[r])]
        periods.append({"cells": cells, "from": g.DAY[i], "to": g.DAY[i + 1]})
    return {"check": "referee_verdict", "periods": periods, "policy": g.POLICY_DIGEST, "signed_by": "checker"}


def definition() -> dict:
    d = g.standard_definition()
    d["name"] = NAME
    d["members"] = d["members"] + [{
        "name": "verdict_counts", "required": True,
        "reads": ["record: referee verdict held by this node", "record: model identity hash",
                  "record: committed_at"],
        "units": [{"where": "periods[].cells[]", "unit": UNIT}],
        "claims": {"asserted_by": "provider", "label": "provider states",
                   "where": ["periods[].cells[].dimension.model_hash"]},
    }]
    reads: list[str] = []
    for m in d["members"]:
        reads += [r for r in m["reads"] if r not in reads]
    d["reads"] = reads
    d["spec"] = "vectors/inference-service-history-verdicts-v0/README.md"
    return d


def history(counts: dict | None = None, verdicts: dict | None = None, d: dict | None = None,
            declare: bool = True) -> dict:
    d = d or definition()
    members = {"period_counts": counts or g.period_counts()}
    if declare:
        members["verdict_counts"] = verdicts or verdict_counts()
    art = g.artifact(d, g.ANCHOR_N, 3, members)
    if not declare:
        art["verdict_counts"] = verdicts or verdict_counts()
    return g.history(d, "requester-1/verdicts", art, "2026-10-04T00:00:05Z")


def cases() -> list[dict]:
    out: list[dict] = []

    def case(cid: str, title: str, cites: list[str], source: str, h: dict, fail: str | None) -> None:
        hprops = g.props(g.STANDARD_PROPS, **({fail: "FAIL"} if fail else {}))
        if fail == "artifact_form":
            # §8.3: when artifact_form is FAIL no property after it is reported.
            keep = g.STANDARD_PROPS[:g.STANDARD_PROPS.index("artifact_form") + 1]
            hprops = {k: hprops[k] for k in keep}
        cov = g.standard_coverage()
        out.append({"id": cid, "title": title, "cites": cites, "source": source, "kind": "history",
                    "pins": g.pins(), "inputs": h,
                    "expected": {"exchange": g.answered(h["reply"]), "history_properties": hprops, "coverage": cov,
                                 "shows": {"witness": g.witness(3)}, "accepted": fail is None,
                                 "fails": [fail] if fail else []}})

    case("verdict-counts-held",
         "A Standard History whose verdict counts show all four results, a cell under the floor and a complementary one",
         ["§4.3", "§5.3", "§6.1", "§6.2", "§6.3"], "constructed", history(), None)

    def tampered(edit) -> dict:
        v = verdict_counts()
        edit(v)
        return history(verdicts=v)

    def first(v: dict, **where) -> dict:
        return next(c for p in v["periods"] for c in p["cells"]
                    if all(c["dimension"].get(k) == x for k, x in where.items()) and c["value"] is not None)

    case("mutant-verdict-cell-below-floor", "A verdict cell published with a value under the floor",
         ["§6.2", "§6.3"], "constructed: the contradicted total of period 2 published as 4",
         tampered(lambda v: first(v, result="contradicted", model_hash=None).update(value=4)), "period_floor")

    def drop_complementary(v: dict) -> None:
        c = next(c for c in v["periods"][1]["cells"]
                 if c["dimension"] == {"model_hash": H1, "result": "contradicted"})
        c.update(value=7, suppressed=None)
        del c["suppressed"]
    case("mutant-verdict-complementary-not-suppressed",
         "A withheld model beside a published total, with no other cell withheld with it",
         ["§6.2"], "constructed: period 2's H1 contradicted cell published as 7", tampered(drop_complementary),
         "period_floor")

    def drop_table(v: dict) -> None:
        v["periods"][1]["cells"] = [c for c in v["periods"][1]["cells"]
                                    if c["dimension"]["result"] != "inconclusive"]
    case("mutant-verdict-result-table-dropped", "A period that lists no inconclusive cells at all",
         ["§5.3", "§13 SH-12"], "constructed: period 2 without its inconclusive table", tampered(drop_table),
         "artifact_form")

    def withheld_with_a_value(v: dict) -> None:
        c = next(c for c in v["periods"][0]["cells"] if c.get("suppressed") == "below_floor")
        c["value"] = 3
    case("mutant-verdict-withheld-cell-carries-a-value", "A withheld cell that still states its value",
         ["§6.2", "§6.3"], "constructed: period 1's under-floor contradicted cell with the value 3",
         tampered(withheld_with_a_value), "period_floor")

    def unknown_reason(v: dict) -> None:
        c = next(c for c in v["periods"][0]["cells"] if c.get("suppressed") == "below_floor")
        c["suppressed"] = "because"
    case("mutant-verdict-withheld-for-an-unknown-reason", "A withheld cell whose reason is not one of the profile's",
         ["§6.2", "§6.3"], "constructed: period 1's under-floor contradicted cell withheld as 'because'",
         tampered(unknown_reason), "period_floor")

    def another_unit(v: dict) -> None:
        v["periods"][0]["cells"][0]["unit"] = "exchanges_served"
    case("mutant-verdict-cell-in-another-unit", "A verdict cell counted in exchanges_served",
         ["§5.1"], "constructed: the first cell's unit changed", tampered(another_unit), "units")

    def stronger(v: dict) -> None:
        v["periods"][0]["cells"][0]["label"] = "peer_confirmed"
    case("mutant-verdict-cell-labelled-peer-confirmed", "A verdict count labelled peer_confirmed",
         ["§5.3", "§7.1"], "constructed: the first cell's label changed", tampered(stronger), "labels")

    def by_node(v: dict) -> None:
        v["signed_by"] = "node"
    case("mutant-verdict-counts-signed-by-the-node", "A verdict count that names the node itself as the signer",
         ["§5.3", "§13 SH-12"], "constructed: signed_by node", tampered(by_node), "artifact_form")

    def other_check(v: dict) -> None:
        v["check"] = "audit_result"
    case("mutant-verdict-counts-of-another-check", "A verdict count that names another kind of check",
         ["§5.3", "§13 SH-12"], "constructed: check audit_result", tampered(other_check), "artifact_form")

    def blended(v: dict) -> None:
        v["periods"][0]["cells"].append(vcell("all", None, 34))
    case("mutant-verdict-results-added-together", "A cell adding the results into one figure",
         ["§5.1", "§5.3", "§13 SH-12"], "constructed: a cell with the dimension {result: all} and the value 34",
         tampered(blended), "artifact_form")

    def swapped(v: dict) -> None:
        cells = v["periods"][0]["cells"]
        cells[0], cells[1] = cells[1], cells[0]
    case("mutant-verdict-models-out-of-order", "A result's model cells not in model hash order",
         ["§5.3", "§13 SH-12"], "constructed: the first two cells of period 1 swapped", tampered(swapped),
         "artifact_form")

    def other_policy(v: dict) -> None:
        v["policy"] = "0" * 64
    case("mutant-verdict-counts-name-another-policy", "Verdict counts naming another period policy",
         ["§6.1", "§6.3"], "constructed: policy digest changed", tampered(other_policy), "period_alignment")

    def dropped_period(v: dict) -> None:
        v["periods"].pop(1)
    case("mutant-verdict-counts-omit-a-period", "Verdict counts that leave a closed period out",
         ["§6.1", "§6.3"], "constructed: period 2 removed", tampered(dropped_period), "period_alignment")

    case("mutant-verdict-counts-undeclared", "A verdict_counts member the artifact does not declare",
         ["§8.2", "§13 SH-12"], "constructed: declared lists only history_card and period_counts",
         history(declare=False), "artifact_form")
    return out


# ---------------------------------------------------------------------------
# Receipt audits (§5.4, ``inference-service-history/4``): ``receipt-audit-vectors.json``
# ---------------------------------------------------------------------------

AUDIT_FILE = "receipt-audit-vectors.json"
AUDIT_SET = "aac-inference-service-history-receipt-audits-v0"
AUDIT_PROFILE = "inference-service-history/4"
AUDIT_NAME = "service_history_receipt_audits_example/4"
AUDIT_RESULTS = ["passed", "failed"]  # §5.4: the order the counting table lists them in
AUDIT_UNIT = "receipt_audits"
AUDIT_STATUS = ("Conformance vectors for the receipt audit counts member of inference-service-history/4 of the "
                "informational Inference-Service History Profile, over evidence-interop/1. Every key is a test key "
                "derived from a public seed; never use one for anything else.")
EPOCH = datetime(2026, 10, 1, tzinfo=timezone.utc)


def period_of(committed_at: str) -> int:
    """§6.1: the period (a day here) the node's stream committed a record in, counted from the epoch."""
    t = datetime.fromisoformat(committed_at.replace("Z", "+00:00"))
    return (t - EPOCH).days


def count_audits(records: list[dict]) -> list[dict[str, int]]:
    """§5.4 by hand, over the three closed periods: a record counts when the party that made the request signed it
    under a trusted key, it states an exchange and an attempt, and its status is passed or failed; one attempt (its exchange and attempt identifier) counts once, by
    the first such record in the order the node's log holds them, in the period that committed it."""
    out = [dict.fromkeys(AUDIT_RESULTS, 0) for _ in range(3)]
    seen: set[tuple[str, str]] = set()
    for r in records:  # the records are in log order, the order the node's stream committed them
        key = (r["exchange"], r["attempt"])
        if (r["signer"] != "requester" or not r["trusted"] or not r["attempt"] or not r["exchange"]
                or r["result"] not in AUDIT_RESULTS or key in seen):
            continue
        seen.add(key)
        if 0 <= period_of(r["committed_at"]) < 3:
            out[period_of(r["committed_at"])][r["result"]] += 1
    return out


def rec(attempt: str | None, result: str, at: str, *, exchange: str | None = "", signer: str = "requester",
        trusted: bool = True, sealed_at: str | None = None) -> dict:
    """An audit record of the node's log (§5.4): ``signer`` is who signed it, the ``requester`` (the party that made
    the request), the ``audited_node`` or an ``other`` party; ``trusted`` is whether the key is one the policy
    accepts (item 1); ``result`` is the record's status, of which only passed and failed are results (item 3)."""
    r = {"attempt": attempt, "committed_at": at, "exchange": f"x-{attempt}" if exchange == "" else exchange,
         "result": result, "signer": signer, "trusted": trusted}
    if sealed_at:
        r["sealed_at"] = sealed_at
    return r


def audit_stream() -> list[dict]:
    """The audit records the node's log holds: counted ones that give the held counts below, and ones that
    must not count (an unverified result, a later record of a counted attempt, a record of a party that is
    not to the exchange)."""
    out: list[dict] = []
    held = [{"passed": 9, "failed": 3}, {"passed": 5, "failed": 0}, {"passed": 12, "failed": 6}]
    for i, per in enumerate(held):
        day = f"2026-10-0{i + 1}"
        for result in AUDIT_RESULTS:
            for n in range(per[result]):
                out.append(rec(f"p{i + 1}-{result}-{n}", result, f"{day}T{9 + n % 8:02d}:{n % 60:02d}:00Z"))
    # Not counted, or counted once.
    out.append(rec("p1-passed-0", "passed", "2026-10-02T08:00:00Z", exchange="x-p1-passed-0"))        # repeat
    out.append(rec("p1-passed-1", "failed", "2026-10-02T08:01:00Z", exchange="x-p1-passed-1"))        # conflict
    out.append(rec("u1", "unverified", "2026-10-01T07:00:00Z"))                                       # never
    out.append(rec("np1", "passed", "2026-10-02T07:00:00Z", signer="other"))                          # not the requester
    return sorted(out, key=lambda r: r["committed_at"])  # log order: committed_at never goes back


HELD_AUDITS = count_audits(audit_stream())


def audit_cell(result: str, value: int, *, unit: str = AUDIT_UNIT, label: str = "self_reported") -> dict:
    c: dict[str, Any] = {"dimension": {"result": result}, "label": label, "unit": unit, "value": value}
    if value < FLOOR:  # §6.2 item 1: a result's table has one cell, so no other item acts on it
        c["value"] = None
        c["suppressed"] = "below_floor"
    return c


def audit_counts(held: list[dict[str, int]] = HELD_AUDITS) -> dict:
    periods = [{"cells": [audit_cell(r, per[r]) for r in AUDIT_RESULTS], "from": g.DAY[i], "to": g.DAY[i + 1]}
               for i, per in enumerate(held)]
    return {"check": "receipt_audit", "periods": periods, "policy": g.POLICY_DIGEST, "signed_by": "requesting_node"}


def audit_definition(with_verdicts: bool = False, audits: bool = True) -> dict:
    v3 = importlib.import_module("generate_inference_service_history_v3_vectors")  # switches g to evidence-interop/1
    d = v3.standard_definition()
    members = [m for m in d["members"]]
    if with_verdicts:
        members.append(next(m for m in definition()["members"] if m["name"] == "verdict_counts"))
    if audits:
        members.append({
            "name": "receipt_audit_counts", "required": True,
            "reads": ["record: receipt audit held by this node", "record: committed_at"],
            "units": [{"where": "periods[].cells[]", "unit": AUDIT_UNIT}],
        })
    reads: list[str] = []
    for m in members:
        reads += [r for r in m["reads"] if r not in reads]
    d.update(members=members, name=AUDIT_NAME, profile=AUDIT_PROFILE, reads=[*reads, v3.WITNESS_READ],
             spec="testdata/inference-service-history-verdicts-v0/README.md")
    return d


def audit_cases() -> dict:
    """The receipt audit set. It is built under evidence-interop/1 and ``/4``, so the generator's switches
    (``use_profile`` when the ``/1`` generator is imported) are restored before this returns."""
    saved = (g.PROFILE, g.DEFAULT_OUT, g.SET, g.STATUS)
    names = [f"generate_inference_service_history_v{n}_vectors" for n in (1, 2, 3)]
    fresh = [n for n in names if n not in sys.modules]
    try:
        v2, v3 = importlib.import_module(names[1]), importlib.import_module(names[2])
        g.PROFILE = "evidence-interop/1"
        return _audit_cases(v2, v3)
    finally:
        g.PROFILE, g.DEFAULT_OUT, g.SET, g.STATUS = saved
        # A module imported only for this set is dropped, so that a later import in this process runs its own
        # ``use_profile(1)`` again instead of finding the switch undone above.
        for n in fresh:
            sys.modules.pop(n, None)


def _audit_cases(v2: Any, v3: Any) -> dict:
    out: list[dict] = []
    stream = audit_stream()
    d, d_both = audit_definition(), audit_definition(with_verdicts=True)
    counts = v2.period_counts()

    def periods_of(held: list[dict[str, int]]) -> list[dict]:
        return [{"from": g.DAY[i], "to": g.DAY[i + 1], **per} for i, per in enumerate(held)]

    def counting(cid: str, title: str, cites: list[str], source: str, records: list[dict],
                 held: list[dict[str, int]]) -> None:
        out.append({"id": cid, "title": title, "cites": cites, "source": source, "kind": "counting",
                    "inputs": {"period_policy": g.POLICY_DIGEST, "records": records},
                    "expected": {"counts": periods_of(held)}})

    z = {"passed": 0, "failed": 0}

    def periods(*per: dict[str, int]) -> list[dict[str, int]]:
        return [*per, *[dict(z) for _ in range(3 - len(per))]]

    counting("audit-stream-held", "The audit stream the History cases count: each attempt once, by its first "
             "passed or failed record", ["§5.4", "§6.1"],
             "constructed: the counted records, one record repeating a counted attempt, one contradicting it, "
             "an unverified one and one signed by another party", stream, HELD_AUDITS)
    counting("audit-first-terminal-counts-once", "A passed and a failed attempt, one record each",
             ["§5.4"], "constructed: two attempts of two exchanges",
             [rec("a1", "passed", "2026-10-01T10:00:00Z"), rec("a2", "failed", "2026-10-01T11:00:00Z")],
             periods({"passed": 1, "failed": 1}))
    counting("audit-unverified-never-counts", "An unverified record, alone",
             ["§5.4"], "constructed: one unverified record", [rec("a1", "unverified", "2026-10-01T10:00:00Z")],
             periods(dict(z)))
    counting("audit-unverified-then-result", "An unverified record and then a passed one of the same attempt: the "
             "result counts, in the period that committed it",
             ["§5.4", "§6.1"], "constructed: unverified on 1 October, passed on 2 October",
             [rec("a1", "unverified", "2026-10-01T23:00:00Z"), rec("a1", "passed", "2026-10-02T01:00:00Z")],
             periods(dict(z), {"passed": 1, "failed": 0}))
    counting("audit-conflicting-later-result-not-counted", "A passed record and a later failed record of the same "
             "attempt, in another period: only the first counts, and the later one is shown nowhere",
             ["§5.4", "§6.1 item 4"], "constructed: passed on 1 October, failed on 2 October",
             [rec("a1", "passed", "2026-10-01T10:00:00Z"), rec("a1", "failed", "2026-10-02T10:00:00Z")],
             periods({"passed": 1, "failed": 0}))
    counting("audit-repeat-not-counted", "A passed record repeated in a later period",
             ["§5.4", "§6.1 item 4"], "constructed: passed on 1 and on 3 October",
             [rec("a1", "passed", "2026-10-01T10:00:00Z"), rec("a1", "passed", "2026-10-03T10:00:00Z")],
             periods({"passed": 1, "failed": 0}))
    counting("audit-delayed-commitment-counts-where-committed", "A result sealed by the requesting node before a "
             "period boundary and committed to the node's log after it counts in the later period",
             ["§5.4", "§6.1 item 4"], "constructed: sealed_at 23:59:50 on 1 October, committed_at 00:00:10 on 2 October",
             [rec("a1", "passed", "2026-10-02T00:00:10Z", sealed_at="2026-10-01T23:59:50Z")],
             periods(dict(z), {"passed": 1, "failed": 0}))
    counting("audit-same-attempt-name-other-exchange", "The same attempt identifier on two exchanges is two attempts",
             ["§5.4"], "constructed: attempt a1 of x-1 and of x-2",
             [rec("a1", "passed", "2026-10-01T10:00:00Z", exchange="x-1"),
              rec("a1", "passed", "2026-10-01T11:00:00Z", exchange="x-2")], periods({"passed": 2, "failed": 0}))
    counting("audit-two-attempts-of-one-exchange", "Two attempts of one exchange, each a passed record: two attempts",
             ["§5.4"], "constructed: attempts a1 and a2 of x-1",
             [rec("a1", "passed", "2026-10-01T10:00:00Z", exchange="x-1"),
              rec("a2", "passed", "2026-10-01T11:00:00Z", exchange="x-1")], periods({"passed": 2, "failed": 0}))
    counting("audit-untrusted-key-not-counted", "An audit signed under a key the policy does not accept",
             ["§5.4 item 1"], "constructed: one record with trusted false",
             [rec("a1", "passed", "2026-10-01T10:00:00Z", trusted=False)], periods(dict(z)))
    counting("audit-without-an-attempt-not-counted", "An audit that states no attempt",
             ["§5.4 item 2"], "constructed: one record with no attempt", [rec(None, "passed", "2026-10-01T10:00:00Z",
                                                                              exchange="x-1")], periods(dict(z)))
    counting("audit-without-an-exchange-not-counted", "An audit that cites no exchange",
             ["§5.4 item 2"], "constructed: one record with no exchange",
             [rec("a1", "passed", "2026-10-01T10:00:00Z", exchange=None)], periods(dict(z)))
    counting("audit-not-the-requester-not-counted", "An audit signed by a party other than the one that made the request",
             ["§5.4 item 1"], "constructed: one record signed by an other party",
             [rec("a1", "passed", "2026-10-01T10:00:00Z", signer="other")], periods(dict(z)))
    counting("audit-signed-by-the-audited-node-not-counted", "An audit the audited node signed itself",
             ["§5.4 item 1"], "constructed: one passed record signed by the audited node",
             [rec("a1", "passed", "2026-10-01T10:00:00Z", signer="audited_node")], periods(dict(z)))
    counting("audit-not-drawn-not-counted", "A record whose status is not_drawn, which is not a result",
             ["§5.4 item 3"], "constructed: one not_drawn record", [rec("a1", "not_drawn", "2026-10-01T10:00:00Z")],
             periods(dict(z)))
    counting("audit-not-audited-not-counted", "A record whose status is not_audited, which is not a result",
             ["§5.4 item 3"], "constructed: one not_audited record", [rec("a1", "not_audited", "2026-10-01T10:00:00Z")],
             periods(dict(z)))
    counting("audit-log-order-not-timestamp-order", "Two qualifying records of one attempt: the log holds the failed one "
             "first, and the later passed one carries an earlier committed_at; the first in log order counts",
             ["§5.4"], "constructed: attempt a1, failed then passed, both signed by the requester",
             [rec("a1", "failed", "2026-10-02T10:00:01Z"), rec("a1", "passed", "2026-10-02T10:00:00Z")],
             periods(dict(z), {"passed": 0, "failed": 1}))
    counting("audit-first-record-meeting-the-items-counts", "A failed record under a key the policy does not accept, "
             "then a passed one under an accepted key: the passed one counts",
             ["§5.4"], "constructed: attempt a1, failed untrusted on 1 October, passed trusted on 2 October",
             [rec("a1", "failed", "2026-10-01T10:00:00Z", trusted=False), rec("a1", "passed", "2026-10-02T10:00:00Z")],
             periods(dict(z), {"passed": 1, "failed": 0}))

    def case(cid: str, title: str, cites: list[str], source: str, h: dict, fail: str | None) -> None:
        hprops = g.props(g.STANDARD_PROPS, **({fail: "FAIL"} if fail else {}))
        if fail == "artifact_form":
            keep = g.STANDARD_PROPS[:g.STANDARD_PROPS.index("artifact_form") + 1]  # §8.3
            hprops = {k: hprops[k] for k in keep}
        out.append({"id": cid, "title": title, "cites": cites, "source": source, "kind": "history",
                    "pins": g.pins(), "inputs": h,
                    "expected": {"exchange": g.answered(h["reply"]), "history_properties": hprops,
                                 "coverage": g.standard_coverage(),
                                 "shows": {"witness": v3.witness(named=True, **v3.BASE_WITNESS)},
                                 "accepted": fail is None, "fails": [fail] if fail else []}})

    def history(c: dict | None = None, defn: dict | None = None, declare: bool = True,
                extra: dict | None = None, bare: bool = False) -> dict:
        dn = defn or d
        members: dict[str, Any] = {"period_counts": counts}
        if declare:
            members["receipt_audit_counts"] = c or audit_counts()
        members.update(extra or {})
        art = v3.artifact(dn, members, True)
        if not declare and not bare:
            art["receipt_audit_counts"] = c or audit_counts()
        return g.history(dn, "requester-1/audits", art, "2026-10-04T00:00:05Z")

    case("receipt-audit-counts-held", "A /4 Standard History whose receipt audit counts show passed and failed, a "
         "cell under the floor withheld", ["§4.3", "§5.4", "§6.1", "§6.2"],
         "constructed: audit-stream-held's counts", history(), None)
    case("receipt-audit-counts-beside-verdict-counts", "Referee verdict counts and receipt audit counts in one "
         "History: two members, two kinds of check, never added", ["§5.3", "§5.4"],
         "constructed: receipt-audit-counts-held with the verdict counts member of the verdicts set beside it",
         history(defn=d_both, extra={"verdict_counts": v2.verdict_counts(gv_held())}), None)

    d_ref = audit_definition(with_verdicts=True, audits=False)
    case("verdict-counts-alone-under-4", "A /4 Standard History that carries the referee verdict counts and no "
         "receipt audit counts: the member is unchanged by /4", ["§5.3", "§5.4"],
         "constructed: the verdict counts member of receipt-audit-counts-beside-verdict-counts alone",
         history(defn=d_ref, declare=False, extra={"verdict_counts": v2.verdict_counts(gv_held())}, bare=True), None)

    def tampered(edit: Any) -> dict:
        c = audit_counts()
        edit(c)
        return history(c)

    def first(c: dict, **where: Any) -> dict:
        return next(x for p in c["periods"] for x in p["cells"]
                    if all(x["dimension"].get(k) == v for k, v in where.items()) and x["value"] is not None)

    case("mutant-audit-cell-below-floor", "A receipt audit cell published with a value under the floor",
         ["§6.2"], "constructed: period 1's passed cell (9) published as 4",
         tampered(lambda c: first(c, result="passed").update(value=4)), "period_floor")

    def wd(c: dict) -> None:
        x = next(x for x in c["periods"][0]["cells"] if x.get("suppressed"))
        x["value"] = 3
    case("mutant-audit-withheld-cell-carries-a-value", "A withheld audit cell that still states its value",
         ["§6.2"], "constructed: period 1's failed cell (3) withheld, with the value 3", tampered(wd), "period_floor")

    def signed_node(c: dict) -> None:
        c["signed_by"] = "node"
    case("mutant-audit-counts-signed-by-the-node", "A receipt audit count that names the node itself as the signer",
         ["§5.4", "§13 SH-17"], "constructed: signed_by node", tampered(signed_node), "artifact_form")

    def signed_checker(c: dict) -> None:
        c["signed_by"] = "checker"
    case("mutant-audit-counts-signed-by-the-checker", "A receipt audit count that names a referee's role as the "
         "signer, which would read as an independent check", ["§5.3", "§5.4", "§13 SH-17"],
         "constructed: signed_by checker", tampered(signed_checker), "artifact_form")

    def as_referee(c: dict) -> None:
        c["check"] = "referee_verdict"
    case("mutant-audit-counts-named-as-referee-verdicts", "A receipt audit count that names the referee check",
         ["§5.3", "§5.4"], "constructed: check referee_verdict", tampered(as_referee), "artifact_form")

    def other_check(c: dict) -> None:
        c["check"] = "audit_result"
    case("mutant-audit-counts-of-another-check", "A count that names a kind of check outside the closed list",
         ["§5.3", "§5.4"], "constructed: check audit_result", tampered(other_check), "artifact_form")

    def as_verdict_unit(c: dict) -> None:
        c["periods"][0]["cells"][0]["unit"] = "referee_verdicts"
    case("mutant-audit-cell-in-the-referee-unit", "An audit cell counted in referee_verdicts",
         ["§5.1", "§5.4"], "constructed: the first cell's unit", tampered(as_verdict_unit), "units")

    def stronger(c: dict) -> None:
        c["periods"][0]["cells"][0]["label"] = "peer_confirmed"
    case("mutant-audit-cell-labelled-peer-confirmed", "An audit count labelled peer_confirmed",
         ["§5.4", "§7.1"], "constructed: the first cell's label", tampered(stronger), "labels")

    def unverified_cell(c: dict) -> None:
        c["periods"][0]["cells"].append(audit_cell("unverified", 7))
    case("mutant-audit-unverified-is-counted", "A cell counting unverified audits",
         ["§5.4 item 3"], "constructed: a cell with the result unverified and the value 7",
         tampered(unverified_cell), "artifact_form")

    def blended(c: dict) -> None:
        c["periods"][0]["cells"].append(audit_cell("all", 12))
    case("mutant-audit-results-added-together", "A cell adding passed and failed into one figure",
         ["§5.1", "§5.4"], "constructed: a cell with the dimension {result: all}", tampered(blended), "artifact_form")

    def into_referee(c: dict) -> None:
        c["periods"][0]["cells"].append(vcell("corroborated", None, 21))
    case("mutant-audit-counts-carry-a-referee-cell", "A referee verdict cell inside the audit counts",
         ["§5.3", "§5.4"], "constructed: a corroborated cell in the unit referee_verdicts",
         tampered(into_referee), "artifact_form")

    def out_of_order(c: dict) -> None:
        cells = c["periods"][0]["cells"]
        cells[0], cells[1] = cells[1], cells[0]
    case("mutant-audit-results-out-of-order", "failed before passed", ["§5.4"],
         "constructed: the two cells of period 1 swapped", tampered(out_of_order), "artifact_form")

    def other_policy(c: dict) -> None:
        c["policy"] = "0" * 64
    case("mutant-audit-counts-name-another-policy", "Audit counts naming another period policy",
         ["§6.1"], "constructed: policy digest changed", tampered(other_policy), "period_alignment")

    def drop_period(c: dict) -> None:
        c["periods"].pop(1)
    case("mutant-audit-counts-omit-a-period", "Audit counts that leave a closed period out",
         ["§6.1"], "constructed: period 2 removed", tampered(drop_period), "period_alignment")

    case("mutant-audit-counts-undeclared", "A receipt_audit_counts member the artifact does not declare",
         ["§8.2"], "constructed: declared lists only history_card and period_counts", history(declare=False),
         "artifact_form")
    ids = [c["id"] for c in out]
    assert len(ids) == len(set(ids)), "duplicate case id"
    return {
        "set": AUDIT_SET, "status": AUDIT_STATUS, "profile": "evidence-interop/1", "history_profile": AUDIT_PROFILE,
        "spec": SPEC, "example_definitions": [AUDIT_NAME],
        "test_keys": {"note": "TEST-ONLY. Each private key is the 32-byte Ed25519 seed SHA-256(seed_label).",
                      "keys": {n: {"seed_label": g.SEED_LABELS[n], "public": g.PUB[n]} for n in g.SEED_LABELS}},
        "period_policy": {"document": g.POLICY, "digest": g.POLICY_DIGEST},
        "results": AUDIT_RESULTS, "unit": AUDIT_UNIT, "standard_properties": g.STANDARD_PROPS,
        "count": len(out), "cases": out,
    }


def gv_held() -> list[dict]:
    return copy.deepcopy(HELD)


def build() -> dict[str, bytes]:
    all_cases = cases()
    ids = [c["id"] for c in all_cases]
    assert len(ids) == len(set(ids))
    corpus = {
        "set": SET, "status": STATUS, "profile": g.PROFILE, "history_profile": g.HISTORY_PROFILE, "spec": SPEC,
        "example_definitions": [NAME],
        "test_keys": {"note": "TEST-ONLY. Each private key is the 32-byte Ed25519 seed SHA-256(seed_label).",
                      "keys": {n: {"seed_label": g.SEED_LABELS[n], "public": g.PUB[n]} for n in g.SEED_LABELS}},
        "period_policy": {"document": g.POLICY, "digest": g.POLICY_DIGEST},
        "results": RESULTS, "unit": UNIT, "standard_properties": g.STANDARD_PROPS,
        "count": len(all_cases), "cases": all_cases,
    }
    files = {"vectors.json": g._dump(corpus), AUDIT_FILE: g._dump(audit_cases())}
    files["manifest.json"] = g._dump({
        "set": SET, "status": STATUS, "spec": SPEC,
        "generator": "python/scripts/generate_inference_service_history_verdicts_v0_vectors.py",
        "files": [{"path": n, "sha256": g.shx(d), "count": json.loads(d).get("count")}
                  for n, d in sorted(files.items())],
    })
    return files


def write(out: Path) -> None:
    out.mkdir(parents=True, exist_ok=True)
    for name, data in build().items():
        (out / name).write_bytes(data)
    files = sorted((p.relative_to(out).as_posix(), p) for p in out.rglob("*") if p.is_file())
    lines = [f"{g.shx(p.read_bytes())}  {rel}" for rel, p in files if rel != "SHA256SUMS"]
    (out / "SHA256SUMS").write_text("\n".join(lines) + "\n", encoding="utf-8")


def main() -> None:
    parser = argparse.ArgumentParser(description=(__doc__ or "").splitlines()[0])
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    write(args.out or DEFAULT_OUT)


if __name__ == "__main__":
    main()
