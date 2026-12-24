# SPDX-License-Identifier: Apache-2.0
"""The adjudicator's page of a ruled case (#1768): capsulectl's own receipt page of the book a party sent this
adjudicator once it entered the ruling (``deal report --html --copy``), and the lines said beside it in chat. The page is
drawn from that file alone, never from a party's own folder, and carries no unsigned text: the adjudicator's reason is
said in chat, as the adjudicator's own."""
from __future__ import annotations

import json
import tempfile
from dataclasses import dataclass
from pathlib import Path

import adjudicator as adj
import flow
import party as pt
import screens
import wire

REASON = "The adjudicator's reason, which the signed ruling does not carry:"
NOT_RULED = "There is no ruling on this case yet, so there is no case page to show."  # Sherlock's words (Buzz b058726a)
ENDED = "This case ended without a ruling, so there is no case page to show."
NO_BOOK = ("The ruling is made, but neither side has sent back records that show it was entered and what it rests on, "
           "so there is no case page to show.")


@dataclass(frozen=True)
class CasePage:
    path: Path
    lines: list[str]  # what is said in chat beside the page


def _copy_holds(path: Path, deal_id: str, ruling: str, record: str) -> bool:
    """Whether the file is a copy of this deal, made for an adjudicator, that relies on the ruling whose digest is
    ``ruling`` (the party entered it) and holds ``record``, its own or relied on, not merely as a reference in one."""
    try:
        bundle = json.loads(path.read_text())
        sealed = bundle["extensions"]["x-deal-report/v0"]["agent_input"]
        relied = bundle["extensions"]["x-deal-v1"]["book"]["relied_on"]
        held = set(relied) | {r["capsule_id"] for r in bundle["records"]}
        return (sealed["audience"] == "adjudicator" and sealed["deal_id"] == deal_id
                and any(ruling in r["header"]["payload_commitments"] for r in relied.values())
                and (not record or record in held))
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        return False


def books_of(home: Path, deal_id: str, ruling: str, record: str = "") -> list[Path]:
    """The copies of the deal the adjudicator holds that have the case's ruling entered and also hold ``record``, the one
    the ruling rests on (a party's copy need not hold the other side's statement): the buyer's first, then the seller's."""
    paths = (wire.path(home, adj.ADJUDICATOR, deal_id, f"book-{side}") for side in ("buyer", "seller"))
    return [p for p in paths if p.is_file() and _copy_holds(p, deal_id, ruling, record)]


def _ended(case: dict) -> bool:
    """Both sides answered and the check, on exactly these answers, does not decide: no person rules in this demo, so no
    ruling will come."""
    return len(case["answers"]) == 2 and adj.needs_person(case["decision"], case["answers"])


def case_page(a: adj.Adjudicator, case: dict) -> CasePage:
    """The page of ``case`` (one of :meth:`adjudicator.Adjudicator.cases`), written to a folder of its own."""
    if not case["ruling"]:
        raise pt.Refused(ENDED if _ended(case) else NOT_RULED)
    books = books_of(a.home, case["deal_id"], case["ruling"]["ruling"], case["ruling"].get("decided_by", ""))
    if not books:
        raise pt.Refused(NO_BOOK)
    out = Path(tempfile.mkdtemp(prefix="ard-case-")) / f"case-{case['deal_id'][5:13]}.html"
    for i, book in enumerate(books):  # a copy that does not verify is refused: the other side's may
        try:
            a.party.run("report", "--copy", str(book), "--html", str(out))
            break
        except pt.Refused as exc:
            if i == len(books) - 1:
                raise
            a.party.log(f"the case page of {case['deal_id']} from {book.name}: {exc}")
    names = flow.case_names(case)
    view = flow.case_view(case, names)
    return CasePage(out, [screens.independence_line(), flow.case_header(view, names), REASON,
                          *(f"  {line}" for line in flow.ruling_lines(view, names))])
