#!/usr/bin/env python3
# SPDX-License-Identifier: BSD-3-Clause
"""Generate the conformance vectors of ``inference-service-history/3``
(``spec/inference-service-history-profile-v0.md`` §5.2, §8.2, §8.4, §8.5).

``/3`` is ``/2`` with the artifact member ``witness_named``: the node's signed statement of whether
its witness configuration, when it cut the anchor's checkpoint, named a witness. A History that
carries no receipt is shown "witness named, no receipt yet" where it is ``true`` and "no witness
named" where it is ``false``. Under ``/3`` a reply may also carry receipts beside the envelope; a
vector carries them in the case's ``inputs.witness_receipts``, beside ``reply``, in the card's
receipt shape (vector-only, §9).

The set, ``vectors/inference-service-history-v3/``, is built on
``generate_inference_service_history_v2_vectors.py``: the same node stream, card, period policy
(floor 5) and envelopes under ``evidence-interop/1``, with definitions naming ``/3``.

Every expected status and line is stated by hand from the profile text; nothing here runs a
verifier. Deterministic. ``README.md`` is never rewritten, and every file in the set is listed in
its ``SHA256SUMS``.
"""
from __future__ import annotations

import argparse
import copy
import json
from pathlib import Path
from typing import Any, Callable

import generate_inference_service_history_v0_vectors as g
import generate_inference_service_history_v2_vectors as v2
import history_frame

ROOT = g.ROOT
DEFAULT_OUT = ROOT / "testdata" / "inference-service-history-v3"
SET = "aac-inference-service-history-v3"
SPEC = g.SPEC
HISTORY_PROFILE = "inference-service-history/3"
STANDARD = "service_history_example/3"
DETAILED = "service_history_detail_example/3"
README = "testdata/inference-service-history-v3/README.md"
WITNESS_READ = "node: witness configuration when each checkpoint was cut"  # §4.1 under /3
STATUS = ("Conformance vectors for inference-service-history/3 of the informational Inference-Service "
          "History Profile, over evidence-interop/1. Every key is a test key derived from a public seed; "
          "never use one for anything else.")
PENDING, NO_WITNESS = "card.witness_pending", "card.no_witness"  # the -3 pack's keys (§5.2)
ARTIFACT_FAIL = g.STANDARD_PROPS[:g.STANDARD_PROPS.index("artifact_form") + 1]  # §8.3


def standard_definition(profile: str = HISTORY_PROFILE) -> dict:
    d = g.standard_definition()
    d.update(profile=profile, name=STANDARD if profile == HISTORY_PROFILE else v2.STANDARD, spec=README)
    if profile == HISTORY_PROFILE:
        d["reads"] = [*d["reads"], WITNESS_READ]
    return d


def detailed_definition() -> dict:
    d = g.detailed_definition()
    d.update(profile=HISTORY_PROFILE, name=DETAILED, spec=README, reads=[*g.detailed_definition()["reads"], WITNESS_READ])
    return d


Keep = Callable[[int, str], bool]


def keep_all(i: int, witness: str) -> bool:
    return True


def keep_none(i: int, witness: str) -> bool:
    return False


def artifact(d: dict, members: dict, named: Any, *, last: int = 3, anchor: str = g.ANCHOR_N,
             keep: Keep = keep_all) -> dict:
    """§8.2 under ``/3``: the base artifact with the card's receipts that ``keep`` keeps, and
    ``witness_named`` set to ``named`` (left out where ``named`` is ``...``)."""
    a = g.artifact(d, anchor, last, members)
    card = a["history_card"]
    for i, h in enumerate(card["history"]):
        h["receipts"] = [r for r in h["receipts"] if keep(i, g.CHECKPOINTS[i][2])]
    a["history_card_digest"] = g.json_digest(card)
    if named is not ...:
        a["witness_named"] = named
    return a


def receipt(i: int, key: str = "witness", *, cover: int | None = None) -> dict:
    """A witness receipt over checkpoint ``i``, in the card's shape; ``cover`` names another
    checkpoint whose digest it carries instead."""
    cp = g.checkpoint(i if cover is None else cover)
    return g.signed({"checkpoint": g.json_digest(cp), "witness": g.PUB[key]}, key)


UNCONFIGURED, UNCOVERED, UNSIGNED = ("witness key not configured", "covers no checkpoint of the card",
                                     "signature does not verify")


def witness(*, counted: int, not_counted: list[Any], named: Any, carried: bool, last: int = 3) -> dict:
    """§5.2, §8.5 item 3, by hand: what a verifier shows of the receipts, and under ``/3`` the
    statement and the pack string shown where the History carries no receipt. Each of
    ``not_counted`` is a checkpoint index (a receipt under an unconfigured key), ``None`` (a
    receipt beside the envelope that covers no checkpoint of the card) or ``(index, reason)``."""
    return {"checkpoints": last + 1, "witness_receipts_counted": counted,
            "witness_receipts_not_counted": [
                {"checkpoint": i[0], "reason": i[1]} if isinstance(i, tuple)
                else {"checkpoint": i, "reason": UNCONFIGURED if i is not None else UNCOVERED} for i in not_counted],
            "witness_named": None if named is ... else named,
            "no_receipt": None if carried else PENDING if named is True else NO_WITNESS}


# The base card's receipts at anchor 3: checkpoints 1 and 2 under the configured witness key, 3 under
# another (g.CHECKPOINTS).
BASE_WITNESS = {"counted": 2, "not_counted": [3], "carried": True}


def cases() -> list[dict]:
    out: list[dict] = []
    d, dd = standard_definition(), detailed_definition()
    counts = v2.period_counts()

    def history_case(cid: str, title: str, cites: list[str], source: str, h: dict, shown: dict,
                     fail: str | None = None, *, level: str = "standard", exchanges: list[dict] | None = None) -> None:
        names = g.STANDARD_PROPS if level == "standard" else g.DETAILED_PROPS
        hprops = g.props(names, **({fail: "FAIL"} if fail else {}))
        if fail == "artifact_form":
            hprops = {k: hprops[k] for k in ARTIFACT_FAIL}
        elif fail == "definition_form":
            hprops = {k: hprops[k] for k in ("definition_form", "definition_binding")}
        shows: dict[str, Any] = {"witness": shown}
        if exchanges is not None:
            shows["exchanges"] = exchanges
        out.append({"id": cid, "title": title, "cites": cites, "source": source, "kind": "history",
                    "pins": g.pins(), "inputs": h,
                    "expected": {"exchange": g.answered(h["reply"]), "history_properties": hprops,
                                 "coverage": g.standard_coverage() if level == "standard" else g.DETAILED_COVERAGE,
                                 "shows": shows, "accepted": fail is None, "fails": [fail] if fail else []}})

    def std(named: Any, *, keep: Keep = keep_all, c: dict | None = None, nonce: str = "requester-1/v3",
            at: str = "2026-10-04T00:00:05Z", defn: dict | None = None) -> dict:
        dn = defn or d
        return g.history(dn, nonce, artifact(dn, {"period_counts": c or counts}, named, keep=keep), at)

    # --- What a verifier shows (§5.2, §8.5 item 3) ------------------------------------------------
    history_case("v3-standard-served", "The served-only History under /3, witness named, with its receipts",
                 ["§5.2", "§8.2", "§8.5", "§9.7"], "constructed: the /2 base History with witness_named true",
                 std(True), witness(named=True, **BASE_WITNESS))
    pending = std(True, keep=keep_none)
    history_case("v3-witness-named-no-receipt", "A witness named and no receipt yet",
                 ["§5.2", "§8.2", "§8.5", "§9.7"],
                 "constructed: v3-standard-served with every receipt left out of the card",
                 pending, witness(named=True, counted=0, not_counted=[], carried=False))
    history_case("v3-no-witness", "No witness named and no receipt", ["§5.2", "§8.2", "§8.5", "§9.7"],
                 "constructed: v3-witness-named-no-receipt with witness_named false",
                 std(False, keep=keep_none), witness(named=False, counted=0, not_counted=[], carried=False))
    history_case("v3-receipt-not-counted", "A witness named and one receipt, under a key the relying party "
                 "has not configured: the receipt is shown not counted, and neither line",
                 ["§5.2", "§8.5", "§9.7"],
                 "constructed: v3-standard-served with only checkpoint 3's receipt, under the other witness key",
                 std(True, keep=lambda i, w: w == "other-witness"),
                 witness(named=True, counted=0, not_counted=[3], carried=True))
    beside = copy.deepcopy(pending)
    beside["witness_receipts"] = [receipt(3)]
    history_case("v3-receipt-beside", "The reply of v3-witness-named-no-receipt with one receipt carried beside "
                 "the envelope: it is counted, and neither line is shown", ["§5.2", "§8.5", "§9.7"],
                 "constructed: v3-witness-named-no-receipt, the same signed reply, with checkpoint 3's receipt under "
                 "the configured witness key in inputs.witness_receipts",
                 beside, witness(named=True, counted=1, not_counted=[], carried=True))
    wrong = copy.deepcopy(pending)
    wrong["witness_receipts"] = [receipt(3, cover=4)]
    history_case("v3-receipt-beside-not-covering", "A receipt beside the envelope over a checkpoint the "
                 "card does not hold: shown not counted, and the History still accepted", ["§5.2", "§9.7", "§12"],
                 "constructed: v3-receipt-beside with the receipt over checkpoint 4, past the anchor",
                 wrong, witness(named=True, counted=0, not_counted=[None], carried=False))
    forged = copy.deepcopy(pending)
    forged["witness_receipts"] = [dict(receipt(3), sig="00" * 64)]
    history_case("v3-receipt-beside-bad-signature", "A receipt beside the envelope whose signature does "
                 "not verify: shown not counted, and the History still accepted", ["§5.2", "§9.7", "§12"],
                 "constructed: v3-receipt-beside with the receipt's signature replaced by zeros",
                 forged, witness(named=True, counted=0, not_counted=[(3, UNSIGNED)], carried=True))
    repeated = std(True)
    card_receipt = copy.deepcopy(g.card(3)["history"][1]["receipts"][0])
    repeated["witness_receipts"] = [receipt(3), receipt(3), card_receipt]
    history_case("v3-receipts-repeated", "Receipts carried twice beside the envelope and once both there and in "
                 "the card: each counts once", ["§5.2", "§9.7"],
                 "constructed: v3-standard-served with checkpoint 3's receipt under the configured key beside it "
                 "twice, and checkpoint 1's card receipt beside it again",
                 repeated, witness(named=True, counted=3, not_counted=[3], carried=True))

    # --- The Detailed level ----------------------------------------------------------------------
    p1 = g.peer_half("x-1", "2026-10-02T09:00:00Z")
    entries = [g.entry("x-1", g.node_half("x-1", "2026-10-02T09:00:01Z", p1), p1, "peer_confirmed"),
               g.entry("x-2", g.node_half("x-2", "2026-10-02T10:00:01Z", None), None, "self_reported")]
    hd = g.history(dd, "recipient/v3-detailed", artifact(dd, {"exchanges": entries}, True, keep=keep_none),
                   "2026-10-04T00:00:30Z")
    history_case("v3-detailed-witness-named", "A Detailed History under /3: a witness named, no receipt yet",
                 ["§5.2", "§7.2", "§8.2", "§9.7"], "constructed: two exchanges of the Detailed History, one "
                 "peer-confirmed, with every receipt left out of the card and witness_named true",
                 hd, witness(named=True, counted=0, not_counted=[], carried=False), level="detailed",
                 exchanges=g.shown(entries, [g.PEER_CONFIRMED, g.ONE_SIDED]))

    # --- /2's rules under /3 (§6.2 item 6) ---------------------------------------------------------
    one = v2.period_counts({"model-a": 1, "model-b": 5, "model-c": 9})
    assert one["periods"][1]["cells"][-1].get("suppressed") == "complementary"
    history_case("v3-one-value", "Models 1, 5 and 9 under /3: the rest of 6 can only be 1 and 5, so the total "
                 "is withheld", ["§6.2", "§9.7"], "constructed: v2-one-value-least under /3, witness named",
                 std(True, c=one), witness(named=True, **BASE_WITNESS))
    leak = copy.deepcopy(one)
    total = leak["periods"][1]["cells"][-1]
    del total["suppressed"]
    total["value"] = 15
    history_case("mutant-v3-one-value", "v3-one-value with its total of 15 published", ["§6.2", "§9.7"],
                 "constructed: v3-one-value with 2 October's total published", std(True, c=leak),
                 witness(named=True, **BASE_WITNESS), "period_floor")

    # --- The member's form (§8.2, §8.3) ------------------------------------------------------------
    history_case("mutant-v3-witness-named-missing", "A /3 artifact without witness_named", ["§8.2", "§8.3", "§9.7"],
                 "constructed: v3-standard-served with witness_named left out", std(...),
                 witness(named=..., **BASE_WITNESS), "artifact_form")
    history_case("mutant-v3-witness-named-not-boolean", "A /3 artifact whose witness_named is the text \"yes\"",
                 ["§8.2", "§8.3", "§9.7"], "constructed: v3-standard-served with witness_named \"yes\"",
                 std("yes"), witness(named="yes", **BASE_WITNESS), "artifact_form")
    named_declared = artifact(d, {"period_counts": counts}, True)
    named_declared["declared"] = sorted([*named_declared["declared"], "witness_named"])
    history_case("mutant-v3-witness-named-declared", "A /3 artifact that lists witness_named in declared",
                 ["§8.2", "§8.3", "§9.7"], "constructed: v3-standard-served with witness_named in declared",
                 g.history(d, "requester-1/v3", named_declared, "2026-10-04T00:00:05Z"),
                 witness(named=True, **BASE_WITNESS), "artifact_form")
    d2 = standard_definition(v2.HISTORY_PROFILE)
    history_case("mutant-v2-witness-named", "A /2 artifact carrying witness_named, a member /2 does not allow",
                 ["§8.2", "§8.3", "§9.7"], "constructed: v2-standard-served with witness_named true",
                 std(True, defn=d2, nonce="requester-1/v2"), g.witness(3), "artifact_form")
    host = standard_definition(v2.HISTORY_PROFILE)
    host["members"] = [*host["members"], {
        "name": "witness_named", "required": True, "reads": ["node: host flag"],
        "units": [{"where": "witness_named", "unit": "records"}]}]
    host["reads"] = [*host["reads"], "node: host flag"]
    hosted = g.artifact(host, g.ANCHOR_N, 3, {"period_counts": counts, "witness_named": {"records": 0}})
    history_case("v2-host-member-witness-named", "A /2 definition's own member named witness_named: allowed, as /2 "
                 "reserves no such name", ["§4.1", "§8.2", "§9.7"],
                 "constructed: v2-standard-served with a host member witness_named, declared",
                 g.history(host, "requester-1/v2-host", hosted, "2026-10-04T00:00:05Z"), g.witness(3))
    reserved = standard_definition()
    reserved["members"] = [*reserved["members"], {
        "name": "witness_named", "required": False, "reads": ["node: witness configuration"],
        "units": [{"where": "witness_named", "unit": "records"}]}]
    reserved["reads"] = [*reserved["reads"][:-1], "node: witness configuration", WITNESS_READ]
    history_case("mutant-v3-member-named-witness-named", "A /3 definition with a member named witness_named, "
                 "the artifact's own member", ["§4.1", "§8.3", "§9.7"],
                 "constructed: the /3 Standard definition with an optional member witness_named",
                 std(True, defn=reserved), witness(named=True, **BASE_WITNESS), "definition_form")

    # --- The refusal (§8.4) --------------------------------------------------------------------------
    req = g.request(g.json_digest(d), "requester-1/v3-unknown")
    rep = g.refusal(req, "policy_declined", "2026-10-04T00:00:40Z")
    out.append({"id": "refused-v3-witness-state-unknown",
                "title": "A /3 History at an anchor whose witness_named value the node does not hold",
                "cites": ["§8.4", "§9.7", "IP §6.3"], "source": "constructed", "kind": "refusal",
                "pins": g.pins(), "inputs": {"definition": d, "request": req, "reply": rep},
                "expected": {"message_type": "refusal", "reason": "policy_declined", "properties": g.ref_props(),
                             "requirements": {g.REQUIREMENT: g.mapped("refusal-withheld")},
                             "claim": {"evidence": [g.ref(g.shx(rep["octets_text"].encode()))], "proofs": []}}})

    # --- Two anchors (§8.2): the value is the one held when each checkpoint was cut ------------------
    first = std(False)
    again = std(False, nonce="requester-2/v3", at="2026-10-05T00:00:10Z")
    four = {"periods": [{"cells": v2.period_cells(c), "from": g.DAY[i], "to": g.DAY[i + 1]}
                        for i, c in enumerate([*g.SERVED, g.SERVED_4])], "policy": g.POLICY_DIGEST}
    later = g.history(d, "requester-1/v3-later",
                      artifact(d, {"period_counts": four}, True, last=5, anchor=g.ANCHOR_N1),
                      "2026-10-05T00:00:05Z", anchor=g.ANCHOR_N1)
    histories = [first, again, later]
    out.append({"id": "v3-two-anchors", "title": "Witnessing turned on between two anchors: the first anchor's "
                "History says false whenever it is answered, the later one says true",
                "cites": ["§6.1", "§6.3", "§8.2", "§9.7"],
                "source": "constructed: v3-standard-served with witness_named false, the same History asked again "
                          "after the next boundary, and the History at that boundary with witness_named true",
                "kind": "pair", "pins": g.pins(), "inputs": {"histories": histories},
                "expected": {"exchanges": [g.answered(h["reply"]) for h in histories],
                             "period_fixed": "PASS", "accepted": True, "fails": []}})
    return out


def check_frame(all_cases: list[dict]) -> None:
    """HF §6.3: ``/3``'s counting table and wording pack are ``/2``'s with the instance and the fixed
    ``profile`` changed, ``witness_named`` added to the artifact members and ``card.witness_pending``
    added to the pack, and every case states what its definition's revision gives."""
    t3, p3 = history_frame.load(HISTORY_PROFILE)
    t2, p2 = history_frame.load(v2.HISTORY_PROFILE)
    want = copy.deepcopy(t2)
    want["instance"] = HISTORY_PROFILE
    want["definition_fixed"]["profile"] = HISTORY_PROFILE
    want["artifact_members"] = [*t2["artifact_members"], "witness_named"]
    assert t3 == want, "counting table differs from /2's but for the instance and witness_named"
    assert p3 == dict(p2, instance=HISTORY_PROFILE,
                      strings=dict(p2["strings"], **{PENDING: "witness named, no receipt yet"})), \
        "wording pack differs from /2's but for the instance and card.witness_pending"
    for c in all_cases:
        hs = c["inputs"]["histories"] if c["kind"] == "pair" else [c["inputs"]]
        for h in hs:
            assert h["definition"]["profile"] == (v2.HISTORY_PROFILE if "v2-" in c["id"]
                                                  else HISTORY_PROFILE), c["id"]
        e = c["expected"]
        if "history_properties" in e:
            assert e["accepted"] is history_frame.accepted(e["history_properties"], t3["may_be_not_checked"]), c["id"]
            line = e["shows"]["witness"].get("no_receipt")
            assert line is None or line in p3["strings"], c["id"]


def build() -> dict[str, bytes]:
    all_cases = cases()
    ids = [c["id"] for c in all_cases]
    assert len(ids) == len(set(ids)), "duplicate case id"
    check_frame(all_cases)
    corpus: dict[str, Any] = {
        "set": SET, "status": STATUS, "profile": g.PROFILE, "history_profile": HISTORY_PROFILE, "spec": SPEC,
        "example_definitions": [STANDARD, DETAILED],
        "test_keys": {"note": "TEST-ONLY. Each private key is the 32-byte Ed25519 seed SHA-256(seed_label).",
                      "keys": {n: {"seed_label": g.SEED_LABELS[n], "public": g.PUB[n]} for n in g.SEED_LABELS}},
        "contract": {"document": g.CONTRACT, "document_jcs": g.jcs(g.CONTRACT), "contract_ref": g.CONTRACT_REF,
                     "contract_digest": g.CONTRACT_DIGEST, "schema": g.EC_SCHEMA},
        "period_policy": {"document": g.POLICY, "digest": g.POLICY_DIGEST},
        "standard_properties": g.STANDARD_PROPS,
        "count": len(all_cases), "cases": all_cases,
    }
    files = {"vectors.json": g._dump(corpus)}
    files["manifest.json"] = g._dump({
        "set": SET, "status": STATUS, "spec": SPEC,
        "generator": "python/scripts/generate_inference_service_history_v3_vectors.py",
        "files": [{"path": n, "sha256": g.shx(b), "count": json.loads(b).get("count")}
                  for n, b in sorted(files.items())],
    })
    return files


def main() -> None:
    parser = argparse.ArgumentParser(description=(__doc__ or "").splitlines()[0])
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    v2.write(args.out or DEFAULT_OUT, build())


if __name__ == "__main__":
    main()
