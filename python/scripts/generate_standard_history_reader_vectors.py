#!/usr/bin/env python3
# SPDX-License-Identifier: BSD-3-Clause
"""Generate the standard history reader vectors: how a card check handles its inputs.

``vectors/standard-history-v0/`` states what SH §6 says of a card. This set pins what the
reference implementations do with input SH does not describe, so every language's check reads
it the same way: a request token that is not one of ``standard_history/1`` to ``/9``, a card
whose own ``derivation`` is unknown or missing, a value that is not a card, a card nested past
the shared 128-level JSON limit (``vectors/json-nesting/``), a malformed policy window, as-of
time or deal entry, and a number spelled as a float where an integer is required.

Each case's ``inputs`` always names its request token (``derivation``) and gives the card as a
JSON value (``card``) or, for the two nesting cases, as JSON text (``card_text``), since the
file itself must stay within the limit for strict decoders; a case expects either
the six properties of SH §6 (``properties``, ``standard``, ``fails``) or ``error: true``, an
input the check refuses before reporting (Python ``ValueError``; Go an error, from decoding the
inputs or from ``CheckAs``; TypeScript ``StandardHistoryInputError``). Every expectation is
stated here by hand. The base cards are this repository's standard-history-v0 cards, built by
that set's generator, so the two sets cannot drift apart.

Output: ``vectors/standard-history-reader/`` (or ``--out DIR``). Deterministic. ``README.md`` is
never rewritten; every file in the directory is listed in ``SHA256SUMS``. Standard library only.
"""
from __future__ import annotations

import argparse
import copy
import hashlib
import json
from pathlib import Path
from typing import Any

import generate_standard_history_v0_vectors as sh

ROOT = Path(__file__).resolve().parents[2]
DEFAULT_OUT = ROOT / "testdata" / "standard-history-reader"
SET = "aac-standard-history-reader"
SPEC = "spec/standard-history-v0.md"
GENERATOR = "python/scripts/generate_standard_history_reader_vectors.py"
STATUS = ("Conformance vectors for the input handling of the reference standard_history card checks "
          "(spec/standard-history-v0.md section 6): what Python, Go and TypeScript do with input the "
          "specification does not describe. Not a requirement of the specification.")
TOKENS = (sh.SH1, sh.SH2, sh.SH3, sh.SH4, sh.SH5, sh.SH6, sh.SH7, sh.SH8, sh.SH9)
# The shared JSON nesting limit (vectors/json-nesting/).
MAX_NESTING_DEPTH = 128
NC = "NOT_CHECKED"

# The first standard case of each token whose six properties all PASS with every input given.
BASE_IDS = {sh.SH1: "person-3-months", sh.SH2: "unpriced-counted", sh.SH3: "outcomes-from-rows",
            sh.SH4: "no-witness-time-counted", sh.SH5: "shop-purchases-counted",
            sh.SH6: "counts-by-kind", sh.SH7: "provisional-and-final", sh.SH8: "seller-tallies",
            sh.SH9: "label-only"}


def base(token: str) -> dict:
    found = {c["id"]: c for c in sh.cases() + sh.cases_2() + sh.cases_3() + sh.cases_4() + sh.cases_5()
             + sh.cases_6() + sh.cases_7() + sh.cases_8() + sh.cases_9()}
    c = copy.deepcopy(found[BASE_IDS[token]])
    assert all(v == "PASS" for v in c["expected"]["properties"].values()), c["id"]
    inputs = c["inputs"]
    assert all(k in inputs for k in ("card", "policy", "as_of", "deals")), c["id"]
    inputs["derivation"] = token
    return inputs


def props(**over: str) -> dict:
    p = {k: "PASS" for k in sh.PROPERTIES}
    p.update(over)
    return p


def checked(cid: str, description: str, inputs: dict, properties: dict) -> dict:
    fails = [k for k in sh.PROPERTIES if properties[k] == "FAIL"]
    standard = not fails and all(properties[k] == "PASS" for k in ("card_form", "counts_integral", "denominator"))
    return {"id": cid, "description": description, "inputs": inputs,
            "expected": {"properties": properties, "standard": standard, "fails": fails}}


def refused(cid: str, description: str, inputs: dict) -> dict:
    return {"id": cid, "description": description, "inputs": inputs, "expected": {"error": True}}


def card_only(token: str, card: Any) -> dict:
    return {"card": card, "derivation": token}


def card_text(token: str, card: Any) -> dict:
    """The card as JSON text, for a card nested so deep that the vector file itself, read as JSON,
    would pass the nesting limit; a reader decodes it on its own."""
    return {"card_text": json.dumps(card, separators=(",", ":")), "derivation": token}


# A value that is not a card: card_form fails; counts_integral reads its numbers (none or all
# integral here), so it passes; nothing else is checked without the other inputs.
NOT_A_CARD = props(card_form="FAIL", denominator=NC, window_from_policy=NC, as_of=NC, counts_recompute=NC)


def nested(depth: int) -> Any:
    """``depth`` arrays, the innermost holding the number 1: ``[1]`` is one level."""
    value: Any = 1
    for _ in range(depth):
        value = [value]
    return value


def cases() -> list:
    out = []
    one = base(sh.SH1)
    for token in ("standard_history/0", "standard_history/10", "", "Standard_History/1", "standard_history/1 "):
        out.append(refused(f"token-not-known-{token.replace('/', '-').replace(' ', '_') or 'empty'}",
                           f"The request names {token!r}, which is not a standard_history token",
                           {**copy.deepcopy(one), "derivation": token}))
    for token in TOKENS:
        card = copy.deepcopy(base(token)["card"])
        card["derivation"] = "standard_history/10"
        n = token.rsplit("/", 1)[1]
        out.append(checked(f"card-derivation-unknown-under-{n}",
                           f"A {token} card whose own derivation says standard_history/10, checked under {token}",
                           card_only(token, card), NOT_A_CARD))
    card = copy.deepcopy(base(sh.SH2)["card"])
    del card["derivation"]
    out.append(checked("card-derivation-missing", "A /2 card without its derivation member, checked under /2",
                       card_only(sh.SH2, card), NOT_A_CARD))
    out.append(checked("card-null", "The card is JSON null", card_only(sh.SH1, None), NOT_A_CARD))
    out.append(checked("card-array", "The card is an array of numbers", card_only(sh.SH1, [1, 2]), NOT_A_CARD))
    out.append(checked("card-string", "The card is a string", card_only(sh.SH1, "standard_history/1"), NOT_A_CARD))
    out.append(checked(f"card-nested-{MAX_NESTING_DEPTH}",
                       f"A value nested {MAX_NESTING_DEPTH} levels deep, the shared limit: read, not a card",
                       card_text(sh.SH1, nested(MAX_NESTING_DEPTH)), NOT_A_CARD))
    out.append(checked(f"card-nested-{MAX_NESTING_DEPTH + 1}",
                       f"A value nested {MAX_NESTING_DEPTH + 1} levels deep reads as no card: counts_integral "
                       "fails too, and a policy check fails",
                       {**card_text(sh.SH1, nested(MAX_NESTING_DEPTH + 1)), "policy": one["policy"]},
                       props(card_form="FAIL", counts_integral="FAIL", denominator=NC, window_from_policy="FAIL",
                             as_of=NC, counts_recompute=NC)))
    for cid, window in (("policy-window-zero-months", {"months": 0}),
                        ("policy-window-fraction", {"months": 2.5}),
                        ("policy-window-all-false", {"all": False})):
        out.append(refused(cid, f"The policy's window {window!r} is not a policy window",
                           {**copy.deepcopy(one), "policy": {**one["policy"], "window": window}}))
    out.append(checked("policy-window-months-spelled-3.0",
                       "The policy's window is 3.0 months, which is 3: the card's window of 3 is the policy's",
                       {**copy.deepcopy(one), "policy": {**one["policy"], "window": {"months": 3.0}}}, props()))
    out.append(refused("as-of-impossible-date", "The first checkpoint time names 30 February",
                       {**copy.deepcopy(one), "as_of": {**one["as_of"], "first_checkpoint_time": "2026-02-30T09:00:00Z"}}))
    out.append(refused("as-of-second-60", "The anchor time names second 60, which is not an IP time",
                       {**copy.deepcopy(one), "as_of": {**one["as_of"], "anchor_time": "2026-10-28T12:00:60Z"}}))
    three = base(sh.SH3)
    as_of = {k: v for k, v in three["as_of"].items() if k != "anchor_time"}
    out.append(refused("as-of-shelf-without-anchor-time",
                       "A /3 check whose as_of has no anchor_time, which the coverage-start rule reads",
                       {**copy.deepcopy(three), "as_of": as_of}))
    bad = copy.deepcopy(one)
    bad["deals"][0]["role"] = "lent"
    out.append(refused("deal-malformed", "A deal entry's role is not provided or bought, and the counts are "
                                         "recomputed", bad))
    unread = {k: v for k, v in copy.deepcopy(bad).items() if k != "as_of"}
    out.append(checked("deal-malformed-not-read",
                       "The same malformed deal entry without as_of: the counts are not recomputed, so the "
                       "entries are not read", unread, props(as_of=NC, counts_recompute=NC)))
    later = copy.deepcopy(one)
    later["deals"][0]["returns"] = [{}]
    next(d for d in later["deals"] if d["disputes"])["disputes"][0]["row_kind"] = 5
    out.append(checked("deal-v6-members-under-1",
                       "A /1 deal entry carrying /6 members /1 does not read (a returns member with an empty "
                       "return, a dispute whose row_kind is not a string): the entry reads as it always has",
                       later, props()))
    scaled = copy.deepcopy(one)
    priced = next(d for d in scaled["deals"] if "amount" in d)
    priced["amount"]["assetScale"] = float(priced["amount"]["assetScale"])
    out.append(refused("deal-asset-scale-spelled-2.0",
                       "A deal amount's assetScale is written 2.0: an integer is required, so a check that keeps "
                       "number spellings refuses it", scaled))
    return out


def _dump(value: Any) -> bytes:
    return (json.dumps(value, indent=2, ensure_ascii=False) + "\n").encode("utf-8")


def build() -> dict:
    all_cases = cases()
    ids = [c["id"] for c in all_cases]
    assert len(ids) == len(set(ids)), "duplicate case id"
    corpus = {"set": SET, "status": STATUS, "spec": SPEC, "properties": list(sh.PROPERTIES),
              "count": len(all_cases), "cases": all_cases}
    files = {"vectors.json": _dump(corpus)}
    files["manifest.json"] = _dump({
        "set": SET, "status": STATUS, "spec": SPEC, "generator": GENERATOR,
        "files": [{"path": name, "sha256": hashlib.sha256(data).hexdigest(), "count": json.loads(data)["count"]}
                  for name, data in sorted(files.items())],
    })
    return files


def write(out: Path) -> None:
    out.mkdir(parents=True, exist_ok=True)
    for name, data in build().items():
        (out / name).write_bytes(data)
    files = sorted((p.relative_to(out).as_posix(), p) for p in out.rglob("*") if p.is_file())
    lines = [f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {rel}" for rel, p in files if rel != "SHA256SUMS"]
    (out / "SHA256SUMS").write_text("\n".join(lines) + "\n", encoding="utf-8")


def main() -> None:
    parser = argparse.ArgumentParser(description=(__doc__ or "").splitlines()[0])
    parser.add_argument("--out", type=Path, default=DEFAULT_OUT)
    args = parser.parse_args()
    write(args.out)


if __name__ == "__main__":
    main()
