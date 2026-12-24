#!/usr/bin/env python3
"""The draw of ``sample-manifest/v2`` (spec/judge-record-family-v1.md section 4.1) over a witness's
listing, its vectors (``testdata/judge/draw-v2/vectors.json``) and the record's schema examples
(``testdata/judge/sample-manifest/``, the three ``v2`` files).

A listing entry stands for what a verifier has after checking it: its subject, ``leaf_index`` and,
when its statement was supplied and its signature verified, what the statement is. The Receipt
signature is given as hex; signatures and Receipts themselves are the witness's formats.

``--check`` compares the committed files with what this writes; check_judge_record_examples.py runs it.
"""
from __future__ import annotations

import hashlib
import json
import sys
from pathlib import Path

OUT = Path(__file__).resolve().parents[1] / "testdata" / "judge" / "draw-v2" / "vectors.json"
SIDES = ("buyer", "seller")
RULE = {"sample_size": 2, "digest": "d" * 64}


def subject(side: str, attempt: int) -> str:
    return f"example-pair/2026-W39/{side}/{attempt}"


def entry(leaf: int, side: str, kind: str, attempt: int = 1, **more) -> dict:
    return {"leaf_index": leaf, "subject": subject(side, attempt), "statement": kind, **more}


def commit(leaf: int, side: str, refs: list, attempt: int = 1, rule: str = RULE["digest"],
           unheld: tuple = ()) -> dict:
    """``list``: each deal with whether the list carries its records' digests (``records``)."""
    # A stand-in for the signature: it differs whenever the statement does.
    sig = hashlib.sha256(json.dumps([leaf, side, refs, sorted(unheld), attempt, rule]).encode()).hexdigest() * 2
    return entry(leaf, side, "commitment", attempt, list=[{"reference": r, "records": r not in unheld} for r in refs],
                 rule_digest=rule, receipt_signature=sig)


def ordering(seed: str, ref: str) -> str:
    s = seed.encode()
    return hashlib.sha256(len(s).to_bytes(4, "big") + s + ref.encode()).hexdigest()


def closed(listing: list, attempt: int) -> bool:
    """Whether a counting move closes ``attempt``."""
    under = {side: [e for e in listing if e["subject"] == subject(side, attempt)] for side in SIDES}
    moves = {side: [e["leaf_index"] for e in under[side] if e["statement"] == "move"] for side in SIDES}
    if not all(moves.values()):
        return False
    later = max(min(v) for v in moves.values())
    return any(all(e["statement"] == "move" or e["leaf_index"] > later for e in under[side]) for side in SIDES)


def compare(listing: list, attempt: int, withheld: list) -> dict | None:
    """Each side's first supplied commitment's list against the other's; None only when a side has none.
    ``unexplained``: an earlier entry nobody supplies, so that commitment may not be the counting one."""
    counting = {}
    unexplained = False
    for side in SIDES:
        for e in sorted((e for e in listing if e["subject"] == subject(side, attempt)), key=lambda e: e["leaf_index"]):
            if e["statement"] == "unobtained":
                unexplained = True
            if e["statement"] == "commitment":
                counting[side] = e
                break
        if side not in counting:
            return None
    lists = {s: {d["reference"] for d in counting[s]["list"]} for s in SIDES}
    held = {s: {d["reference"] for d in counting[s]["list"] if d["records"]} for s in SIDES}
    both = lists["buyer"] & lists["seller"]
    candidates = held["buyer"] | held["seller"]
    return {
        "counting": counting,
        "unexplained": unexplained,
        "candidates": candidates,
        "missing": [s for s in SIDES if held[s] & set(withheld)],
        "members": {
            "candidate_count": len(candidates),
            "unbacked_shared_count": len(both - candidates),
            "one_sided": [{"reference": r, "listed_by": s, "backed": r in held[s]}
                          for s in SIDES for r in sorted(lists[s] - both)],
        },
    }


def draw(listing: list, attempt: int, withheld: list) -> dict:
    """``withheld``: references whose records, named by digest in a list, were not supplied."""
    compared = compare(listing, attempt, withheld)

    def not_checked(reason: str) -> dict:
        shown = {} if compared is None else {"one_sided": [
            {k: o[k] for k in ("reference", "listed_by")} for o in compared["members"]["one_sided"]]}
        return {"outcome": "not_checked", "reason": reason, **shown}

    def not_supplied() -> dict:
        return not_checked(f"the {compared['missing'][0]} did not supply a listed record")

    unexplained = "an earlier entry under this subject is unexplained"

    def no_draw(reason: str) -> dict:
        if compared and compared["unexplained"]:
            return not_checked(unexplained)
        if compared and compared["missing"]:
            return not_supplied()
        return {"outcome": "no_draw", "reason": reason, **(compared["members"] if compared else {})}

    if closed(listing, attempt):
        return no_draw("attempt_closed")
    if not all(closed(listing, k) for k in range(1, attempt)):
        return no_draw("earlier_attempt_open")
    for side in SIDES:
        under = sorted((e for e in listing if e["subject"] == subject(side, attempt)), key=lambda e: e["leaf_index"])
        first = next((e for e in under if e["statement"] in ("unobtained", "commitment")), None)
        if first is None:
            return no_draw("missing_commitment")
        if first["statement"] == "unobtained":
            return not_checked(unexplained)
    first, second = (compared["counting"][s] for s in SIDES)
    if first["rule_digest"] != second["rule_digest"]:
        return no_draw("different_rules")
    if compared["missing"]:
        return not_supplied()
    candidates = compared["candidates"]
    if not candidates:
        return no_draw("no_candidate")
    later = max(first, second, key=lambda e: e["leaf_index"])
    seed = hashlib.sha256(bytes.fromhex(later["receipt_signature"])).hexdigest()
    cases = sorted(sorted(candidates, key=lambda r: (ordering(seed, r), r))[:RULE["sample_size"]])
    return {"outcome": "drawn", "seed": seed, "candidates": sorted(candidates), "cases": cases, **compared["members"]}


BUYER = ["d1", "d2", "d3", "d4"]
SELLER = ["d1", "d2", "d4"]


def cases() -> list:
    out = []

    def case(cid: str, description: str, listing: list, expect: str, reason: str | None = None,
             attempt: int = 1, withheld: list | None = None) -> dict:
        withheld = [] if withheld is None else withheld
        result = draw(listing, attempt, withheld)
        both = all(any(e["statement"] == "commitment" and e["subject"] == subject(s, attempt) for e in listing)
                   for s in SIDES)
        assert ("one_sided" in result) == both, (cid, "two lists must always show their differences", result)
        assert (result["outcome"], result.get("reason")) == (expect, reason), (cid, result)
        out.append({"id": cid, "description": description,
                    "inputs": {"sample_size": RULE["sample_size"], "attempt": attempt, "listing": listing,
                               "withheld": withheld}, "expected": result})
        return result

    base = [commit(10, "buyer", BUYER), commit(20, "seller", SELLER)]
    drawn = case("drawn", "The seller leaves d3 off its list: d3, backed, is a candidate, and two of the four "
                 "are drawn", base, "drawn")
    assert drawn["candidates"] == BUYER
    full = case("both-list-everything", "The seller lists d3 too: the same candidates, and no finding",
                [commit(10, "buyer", BUYER), commit(20, "seller", BUYER)], "drawn")
    assert full["candidates"] == drawn["candidates"] and not full["one_sided"]
    padded = [commit(10, "buyer", BUYER),
              commit(20, "seller", SELLER + ["x1", "x2"], unheld=("x1", "x2"))]
    out_padded = case("invented-references", "The seller adds two references with no record both signed: named, "
                      "closed, and the same candidates", padded, "drawn")
    assert out_padded["candidates"] == drawn["candidates"]
    case("record-withheld", "The records the buyer's list names for d3 are not supplied: not checked, never "
         "closed as unbacked", base, "not_checked", "the buyer did not supply a listed record", withheld=["d3"])
    case("record-withheld-on-a-shared-deal", "Both list d1, only the buyer's list names its records, and they are "
         "not supplied: not checked", [commit(10, "buyer", BUYER), commit(20, "seller", SELLER, unheld=("d1",))],
         "not_checked", "the buyer did not supply a listed record", withheld=["d1"])
    assert out[-1]["expected"]["one_sided"] == [{"reference": "d3", "listed_by": "buyer"}]
    case("nothing-backed", "No list carries records for any deal, one of them on both: no candidate",
         [commit(10, "buyer", ["x1", "z1"], unheld=("x1", "z1")), commit(20, "seller", ["y1", "z1"], unheld=("y1", "z1"))],
         "no_draw", "no_candidate")
    moves = [entry(11, "buyer", "move"), entry(12, "seller", "move")]
    case("move-closes-attempt", "A move registered under both subjects before the seller committed; the seller's "
         "later commitment under the old attempt draws nothing",
         [commit(10, "buyer", BUYER), *moves, commit(20, "seller", SELLER)], "no_draw", "attempt_closed")
    case("after-a-move", "The new attempt, after the counting move, draws",
         [commit(10, "buyer", BUYER), *moves, commit(13, "buyer", BUYER, 2), commit(20, "seller", SELLER, 2),
          commit(30, "seller", SELLER)], "drawn", attempt=2)
    case("move-after-seed", "A move registered after both commitments does not count: the old attempt still draws",
         base + [entry(21, "buyer", "move"), entry(22, "seller", "move")], "drawn")
    case("move-held-back", "One half of a move registered before the seller committed, the other after: at the "
         "later one both subjects had a commitment, so it does not count",
         [commit(10, "buyer", BUYER), entry(11, "buyer", "move"), commit(20, "seller", SELLER),
          entry(21, "seller", "move")], "drawn")
    case("move-under-one-subject", "A move registered under one subject only does not count",
         base + [entry(21, "buyer", "move")], "drawn")
    case("second-attempt-without-a-move", "A second attempt while the first is still open draws nothing",
         base + [commit(30, "buyer", BUYER, 2), commit(31, "seller", SELLER, 2)], "no_draw",
         "earlier_attempt_open", attempt=2)
    case("unobtained-earlier-entry", "An entry before the seller's commitment whose statement nobody supplies",
         [commit(10, "buyer", BUYER), entry(15, "seller", "unobtained"), commit(20, "seller", SELLER)],
         "not_checked", "an earlier entry under this subject is unexplained")
    moved = [entry(11, "buyer", "move"), entry(12, "seller", "move")]
    hidden = entry(15, "seller", "unobtained")
    for cid, description, listing, k in (
            ("unobtained-buyer-entry", "An entry before the buyer's commitment whose statement nobody supplies",
             [entry(5, "buyer", "unobtained"), commit(10, "buyer", BUYER), commit(20, "seller", SELLER)], 1),
            ("unobtained-on-a-closed-attempt", "A closed attempt with an unexplained entry: not checked, not no_draw",
             [commit(10, "buyer", BUYER), *moved, hidden, commit(20, "seller", SELLER)], 1),
            ("unobtained-on-an-early-second-attempt", "A second attempt, the first still open, with an unexplained entry",
             base + [commit(30, "buyer", BUYER, 2), entry(31, "seller", "unobtained", 2), commit(32, "seller", SELLER, 2)], 2)):
        case(cid, description, listing, "not_checked", "an earlier entry under this subject is unexplained", attempt=k)
    case("record-withheld-on-a-closed-attempt", "A closed attempt, and a listed record is not supplied",
         [commit(10, "buyer", BUYER), *moved, commit(20, "seller", SELLER)], "not_checked",
         "the buyer did not supply a listed record", withheld=["d3"])
    case("record-withheld-on-an-early-second-attempt", "A second attempt, the first still open, and a listed record "
         "is not supplied", base + [commit(30, "buyer", BUYER, 2), commit(31, "seller", SELLER, 2)], "not_checked",
         "the buyer did not supply a listed record", attempt=2, withheld=["d3"])
    case("record-withheld-with-different-rules", "The commitments carry different rules, and a listed record is not "
         "supplied", [commit(10, "buyer", BUYER), commit(20, "seller", SELLER, rule="e" * 64)], "not_checked",
         "the buyer did not supply a listed record", withheld=["d3"])
    case("unobtained-and-no-commitment", "An unexplained entry and no commitment of the seller: nothing to compare",
         [commit(10, "buyer", BUYER), entry(15, "seller", "unobtained")], "not_checked",
         "an earlier entry under this subject is unexplained")
    case("missing-commitment", "The seller committed nothing", [commit(10, "buyer", BUYER)], "no_draw",
         "missing_commitment")
    other = case("different-rules", "The seller leaves d3 off and commits to a different rule: no draw, and d3 is "
                 "still named", [commit(10, "buyer", BUYER), commit(20, "seller", SELLER, rule="e" * 64)],
                 "no_draw", "different_rules")
    assert [o["reference"] for o in other["one_sided"]] == ["d3"]
    return out


def rendered() -> str:
    return json.dumps({"set": "sample-manifest-draw-v2", "spec": "spec/judge-record-family-v1.md",
                       "sides": list(SIDES), "cases": cases()}, indent=2) + "\n"


def manifests() -> dict:
    """The schema examples of sample-manifest/v2: drawn, no_draw, and a drawn one without its seed."""
    folder = OUT.parents[1] / "sample-manifest"
    v1 = json.loads((folder / "pos-example-org-sample-manifest.json").read_text(encoding="utf-8"))
    drawn = {
        **{k: v1[k] for k in ("epistemic_type", "generated_at", "policy")},
        "record_version": "sample-manifest/v2",
        "record_id": "sm-example-org-2",
        "stratification": {"held_out": 2},
        "draw_rule": {
            "witness": "https://witness.example.org", "operator": "Example Witness Operator",
            "key_id": "example-receipt-key",
            "period": {"from": "2026-09-21T00:00:00Z", "until": "2026-09-28T00:00:00Z"},
            "sample_size": 2, "subjects": {s: subject(s, 1).rsplit("/", 1)[0] for s in SIDES},
        },
        "attempt": 1,
        "lists": {"buyer": {"digest": "a" * 64, "count": 4}, "seller": {"digest": "b" * 64, "count": 3}},
        "outcome": "drawn",
        "seed": "5" * 64,
        "cases": ["d1", "d3"],
        "candidate_count": 4, "unbacked_shared_count": 0,
        "one_sided": [{"reference": "d3", "listed_by": "buyer", "backed": True}],
    }
    no_draw = {k: v for k, v in drawn.items() if k not in ("seed", "cases", "one_sided", "candidate_count",
                                                     "unbacked_shared_count")}
    no_draw.update(outcome="no_draw", no_draw_reason="the seller registered no commitment for the period",
                   lists={"buyer": drawn["lists"]["buyer"]})
    named = {"pos-example-org-sample-manifest-drawn": drawn, "pos-example-org-sample-manifest-no-draw": no_draw,
             "neg-drawn-without-seed": {k: v for k, v in drawn.items() if k != "seed"}}
    return {folder / f"{name}.json": json.dumps(doc, indent=2, sort_keys=True) + "\n" for name, doc in named.items()}


def main_check() -> int:
    files = {OUT: rendered(), **manifests()}
    stale = [p.name for p, text in files.items() if p.read_text(encoding="utf-8") != text]
    print(f"draw vectors: stale {stale}" if stale else "OK  draw vectors and sample-manifest/v2 examples")
    return 1 if stale else 0


def main() -> int:
    files = {OUT: rendered(), **manifests()}
    if sys.argv[1:] == ["--check"]:
        return main_check()
    OUT.parent.mkdir(parents=True, exist_ok=True)
    for p, text in files.items():
        p.write_text(text, encoding="utf-8")
    return 0


if __name__ == "__main__":
    sys.exit(main())
