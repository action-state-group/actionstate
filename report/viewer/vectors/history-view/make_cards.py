# SPDX-License-Identifier: Apache-2.0
"""Writes the History view's card-page vectors (#384) into cases.json and refusals.json.

A card page carries its signed object, so each vector embeds a bundle. These
bundles are synthetic and small: they hold only what the view reads (the root
record's id, key and time, the card it discloses, and capsulectl's
x-standard-history/v0 block). The view draws and never verifies signatures, so
a synthetic bundle exercises it fully; the binding to capsulectl's answer is
the SHA-256 of the object's canonical JSON, which is computed here. The cards
and deal entries come from AAC's standard_history/3 vector `outcomes-from-rows`
(tests/testdata/standard-history/aac/vectors-3.json) and the real /1 fixture
person-own (tests/testdata/standard-history/). The one exception is `card-theirs-v6`, which carries the real sealed bundle
v6-counts-by-kind-shared and capsulectl's recorded verify answer (#1569). A test with a real capsulectl
bundle and its real verify output is in ts/test/history-view-card.test.ts.

    python3 vectors/history-view/make_cards.py
"""
from __future__ import annotations

import copy
import hashlib
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
SH = ROOT / "tests" / "testdata" / "standard-history"
KEY = "5b0d2c1f0a9e8d7c6b5a49382716051f4e3d2c1b0a99887766554433221100ff"


def jcs(value) -> str:
    """Canonical JSON (RFC 8785) for these documents: strings, integers, objects and lists only."""
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def bundle(card: dict, block: dict, signed_at: str) -> tuple[str, str]:
    cid = hashlib.sha256(jcs(card).encode()).hexdigest()
    doc = {"records": [{"capsule_id": cid, "key_id": KEY, "timestamp": signed_at}],
           "disclosures": {cid: {"agent_input": card}},
           "extensions": {"x-standard-history/v0": block}}
    text = jcs(doc)
    return text, hashlib.sha256(text.encode()).hexdigest()


def verify(digest: str, *, verdict="VALID", witness=None, **checks) -> dict:
    out = {"verdict": verdict, "bundle_digest": digest,
           "checks": {"producer_signatures": "pass", "interval_coverage": "pass", "graph_closure": "pass",
                      "per_record_membership": "pass", "checkpoint": "pass", "witnesses": "withheld"}}
    out["checks"].update(checks)
    if witness:
        out["checks"]["witnesses"] = "pass"
        out["witness"] = witness
    return out


def real(name: str) -> tuple[str, str, dict]:
    """A sealed fixture bundle as its canonical text and digest, with `capsulectl verify`'s recorded answer for it."""
    doc = json.loads((SH / f"{name}.bundle.json").read_text())
    out = json.loads((SH / "verify" / f"{name}.json").read_text())
    text = jcs(doc)
    digest = hashlib.sha256(text.encode()).hexdigest()
    assert out["bundle_digest"] == digest, f"{name}: the recorded verify answer is for another bundle"
    keys = ("producer_signatures", "interval_coverage", "graph_closure", "per_record_membership", "checkpoint", "witnesses")
    return text, digest, {"verdict": out["verdict"], "bundle_digest": digest,
                          "checks": {k: out[k]["status"] for k in keys}}


def base(reader: str, name: str) -> dict:
    return {"view": "history-view/v0", "kind": "deal", "surface": "neutral", "reader": reader,
            "holder": {"name": name}, "audience": {"kind": "private" if reader == "owner" else "shared"},
            "built_at": "2026-11-27T03:15:00Z",
            "checked": {"where": "builder", "by": "capsulectl verify, on the card this page carries"},
            "rows": [], "checks": []}


def main() -> None:
    v3 = json.loads((SH / "aac" / "vectors-3.json").read_text())
    case = next(c for c in v3["cases"] if c["id"] == "outcomes-from-rows")["inputs"]
    card3 = copy.deepcopy(case["card"])
    deals3 = copy.deepcopy(case["deals"])
    for d in deals3:  # the view reads no member AAC's entry has beyond these
        for row in d.get("rows", []):
            row.pop("local", None)
    as_of = {"anchor": card3.get("anchor", "0" * 64), "anchor_time": "2026-11-27T03:12:00Z",
             "first_checkpoint_time": "2026-09-01T00:00:00Z"}
    own1 = json.loads((SH / "person-own.bundle.json").read_text())
    card1 = own1["disclosures"][own1["records"][0]["capsule_id"]]["agent_input"]
    block1 = own1["extensions"]["x-standard-history/v0"]
    witness = {"by": "Action State's witness", "at": "2026-11-27T03:13:00Z"}

    cases, refusals = {}, {}
    # Their History: the counts-only card someone was sent.
    text, digest = bundle(card3, {"as_of": as_of, "policy": case.get("policy", {})}, "2026-11-27T03:12:30Z")
    theirs = base("recipient", "Alder Print Co.") | {
        "sample": 10, "sample_outcomes": {"held": 0, "did_not_hold": 5, "undecided": 5},
        "machine": {"file": "alder-history-card.json", "text": text, "verify": verify(digest, witness=witness)}}
    cases["card-theirs"] = theirs
    # Sample deals without their split: no outcome split is drawn (V9).
    cases["card-theirs-sample-unsplit"] = theirs | {"sample_outcomes": None}
    del cases["card-theirs-sample-unsplit"]["sample_outcomes"]
    cases["card-theirs-failed"] = base("recipient", "Alder Print Co.") | {
        "machine": {"file": "alder-history-card.json", "text": text,
                    "verify": verify(digest, verdict="INVALID", checkpoint="fail")}}
    # #923 (Sherlock2, u705): a listing's name heads a card someone was sent and nothing else; the reader's own
    # record's name wins where both are given, and a card whose signature check failed keeps "History card".
    listed = base("recipient", "") | {"holder": {"listed_name": "Kestrel Print"}}
    cases["card-theirs-listed"] = listed | {
        "machine": {"file": "alder-history-card.json", "text": text, "verify": verify(digest, witness=witness)}}
    cases["card-theirs-listed-and-named"] = cases["card-theirs-listed"] | {
        "holder": {"name": "Alder Print Co.", "listed_name": "Kestrel Print"}}
    cases["card-theirs-listed-signature-failed"] = listed | {
        "machine": {"file": "alder-history-card.json", "text": text,
                    "verify": verify(digest, verdict="INVALID", producer_signatures="fail")}}
    t1, d1 = bundle(card1, {k: v for k, v in block1.items() if k != "deals"}, "2026-10-01T09:00:00Z")
    cases["card-theirs-v1-unwitnessed"] = base("recipient", "Kestrel Print") | {
        "machine": {"file": "kestrel.json", "text": t1, "verify": verify(d1)}}

    # standard_history/6 (SH 15, capsule-viewer#1561, #1569): the sealed bundle of evidencebook's vector `counts-by-kind`
    # (tests/testdata/standard-history/v6-counts-by-kind-shared.bundle.json, cut by a real capsulectl) as a card someone
    # was sent, with capsulectl verify's own answer for it. No witness receipt is in that bundle, so none is drawn.
    t6, d6, v6 = real("v6-counts-by-kind-shared")
    cases["card-theirs-v6"] = base("recipient", "Alder Print Co.") | {
        "machine": {"file": "alder-history-card-v6.json", "text": t6, "verify": v6}}

    # Your History: the holder's own copy, one row per deal entry.
    own_text, own_digest = bundle(card3, {"as_of": as_of, "policy": case.get("policy", {}), "deals": deals3},
                                  "2026-11-27T03:12:30Z")
    ids = [d["deal"] for d in deals3]
    extras = {
        ids[0]: {"item": "200 conference badges, delivered by Friday",
                 "amount": {"value": "1000000", "assetCode": "BTC", "assetScale": 11},
                 "recorded": {"state": "passed", "at": "2026-11-27T03:12:00Z"},
                 "time_stamped": {"state": "passed", "by": "Action State's witness", "at": "2026-11-27T03:13:00Z"},
                 "countersigned": {"state": "not_checked"},
                 "receipt": "maya-receipt-deal-301.html"},
        ids[3]: {"item": "Logo stickers",
                 "recorded": {"state": "passed", "at": "2026-11-27T03:12:00Z", "through": {"k": 3, "n": 5}},
                 "time_stamped": {"state": "none"}},
        ids[6]: {"recorded": {"state": "none"}, "time_stamped": {"state": "failed"},
                 "countersigned": {"state": "passed", "by": "Ledger Notary", "at": "2026-11-20T10:00:00Z"}},
    }
    yours = base("owner", "Maya") | {
        "machine": {"file": "maya-history-card.json", "text": own_text, "verify": verify(own_digest, witness=witness)},
        "deals": extras}
    cases["card-yours"] = yours
    # The same History with every deal settled: each row also names its settling record.
    cases["card-yours-settled"] = yours | {"deals": {
        i: extras.get(i, {}) | {"settle": {"record": f"settle-{i}", "digest": "ab" * 32}} for i in dict.fromkeys([*extras, *ids])}}
    # Your History with sample deals (#597, V1 and V9 in owner mode): the page counts the real deals alone and the
    # sample tile holds the rest; without the split it shows no outcome split at all.
    cases["card-yours-sample"] = yours | {
        "sample": 3, "sample_outcomes": {"held": 0, "did_not_hold": 2, "undecided": 1}}
    cases["card-yours-sample-unsplit"] = yours | {"sample": 3}
    empty_card = copy.deepcopy(card3)
    empty_card["outcomes"] = {"of": 0, "held": 0, "did_not_hold": 0, "undecided": 0}
    et, ed = bundle(empty_card, {"as_of": as_of, "policy": {}, "deals": []}, "2026-11-27T03:12:30Z")
    cases["card-yours-empty"] = base("owner", "Maya") | {
        "machine": {"file": "maya-history-card.json", "text": et, "verify": verify(ed)}}
    final = [dict(deals3[0], deal="deal-final", rows=[
        {"owed_by": "holder", "status": "uncontested", "value": "met"},
        {"owed_by": "counterparty", "status": "ruled", "value": "met", "remedy": "none"}])]
    ft, fd = bundle(card3, {"as_of": as_of, "policy": case.get("policy", {}), "deals": final}, "2026-11-27T03:12:30Z")
    cases["card-yours-final-terms"] = base("owner", "Maya") | {
        "machine": {"file": "maya-history-card.json", "text": ft, "verify": verify(fd)},
        "deals": {"deal-final": {"amount": {"value": "999", "assetCode": "BTC", "assetScale": 11},
                                 "recorded": {"state": "passed", "at": "2026-11-27T03:12:00Z", "through": {"k": 1, "n": 2}}}}}
    # One deal whose Witnessed and Countersigned slots passed through step 2 of 4
    # only: both stamps are rings reading "... through step k of n", never filled
    # (#481; the receipt's partial stamp; capsule-viewer#610).
    part = {"k": 2, "n": 4}
    pt, pd = bundle(card3, {"as_of": as_of, "policy": case.get("policy", {}), "deals": [deals3[0]]},
                    "2026-11-27T03:12:30Z")
    cases["card-yours-partial-stamps"] = base("owner", "Maya") | {
        "machine": {"file": "maya-history-card.json", "text": pt, "verify": verify(pd, witness=witness)},
        "deals": {ids[0]: {
            "item": "200 conference badges, delivered by Friday",
            "time_stamped": {"state": "passed", "by": "Action State's witness",
                             "at": "2026-11-27T03:13:00Z", "through": part},
            "countersigned": {"state": "passed", "by": "Ledger Notary",
                              "at": "2026-11-27T03:14:00Z", "through": part}}}}
    ot1, od1 = bundle(card1, block1, "2026-10-01T09:00:00Z")
    cases["card-yours-v1"] = base("owner", "Rowan") | {
        "machine": {"file": "rowan-card.json", "text": ot1, "verify": verify(od1, witnesses="fail")}}

    # Refusals.
    def refused(name, value):
        refusals[name] = value
    other_text, _ = bundle(card1, {k: v for k, v in block1.items() if k != "deals"}, "2026-10-01T09:00:00Z")
    refused("card-answer-for-another-bundle", base("recipient", "Alder Print Co.") | {
        "machine": {"file": "a.json", "text": other_text, "verify": verify(digest)}})
    refused("card-theirs-carries-deals", base("recipient", "Alder Print Co.") | {
        "machine": {"file": "a.json", "text": own_text, "verify": verify(own_digest)}})
    refused("card-yours-without-deals", base("owner", "Maya") | {
        "machine": {"file": "a.json", "text": text, "verify": verify(digest)}})
    refused("card-receipt-not-a-file-name", yours | {"deals": {ids[0]: {"receipt": "javascript:alert(1)//x.html"}}})
    refused("card-receipt-path", yours | {"deals": {ids[0]: {"receipt": "../other/x.html"}}})
    refused("card-file-not-plain", theirs | {"machine": theirs["machine"] | {"file": "card\".json"}})
    refused("card-extra-for-unknown-deal", yours | {"deals": {"deal-999": {"item": "x"}}})
    refused("card-deals-on-their-card", theirs | {"deals": {}})
    refused("card-sample-split-without-sample", {k: v for k, v in theirs.items() if k != "sample"})
    refused("card-sample-split-does-not-add-up", theirs | {"sample_outcomes": {"held": 0, "did_not_hold": 5, "undecided": 4}})
    refused("card-sample-split-more-than-card", theirs | {"sample": 10, "sample_outcomes": {"held": 0, "did_not_hold": 6, "undecided": 4}})
    refused("card-yours-listed-name", yours | {"holder": {"name": "Maya", "listed_name": "Maya's Shop"}})
    refused("card-rows-given", theirs | {"rows": [{"kind": "deal"}]})
    refused("card-witness-without-time", theirs | {"machine": theirs["machine"] | {
        "verify": verify(digest) | {"checks": verify(digest)["checks"] | {"witnesses": "pass"}}}})

    path = HERE / "cases.json"
    doc = json.loads(path.read_text())
    # A card case keeps its place and a new one goes last, so a rerun changes only what a value changed.
    kept = {k: cases.get(k, v) for k, v in doc["cases"].items() if k in cases or not k.startswith("card-")}
    doc["cases"] = kept | {k: v for k, v in cases.items() if k not in kept}
    path.write_text(json.dumps(doc, indent=2, ensure_ascii=False) + "\n")
    # A refusal's reasons are the view's own; fill_card_reasons.mjs writes them from the TypeScript view,
    # and the view is then held to them.
    path = HERE / "refusals.json"
    doc = json.loads(path.read_text())
    old = {c["name"]: c.get("reasons") for c in doc["cases"]}
    new = {k: {"name": k, "input": v, "reasons": old.get(k) or []} for k, v in refusals.items()}
    doc["cases"] = [new.get(c["name"], c) for c in doc["cases"] if c["name"] in new or not c["name"].startswith("card-")]
    doc["cases"] += [c for k, c in new.items() if k not in old]
    path.write_text(json.dumps(doc, indent=2, ensure_ascii=False) + "\n")


if __name__ == "__main__":
    main()
