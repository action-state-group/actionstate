"""An outside party's word (PROFILE, "An outside party's word"; proposed,
actionstate#3559): a journal evidence record whose body names the party's
role. It is shown with its name and never changes a row's status."""

from __future__ import annotations

from typing import Any

#: The one basis each check goes with; ``holder_record_only`` goes with any.
CHECKED_BASIS = {"signed_by_them": "signed", "sender_signature_checked": "email"}

#: The Go structs of the body (``OutsideWordBody`` and ``OutsideTie``), as the type table writes one.
STRUCTS: dict[str, list[dict]] = {
    "OutsideWordBody": [
        {"name": "source", "type": "string"},
        {"name": "verified", "type": "bool"},
        {"name": "role", "type": "string"},
        {"name": "row", "type": "string", "omitzero": True},
        {"name": "basis", "type": "string"},
        {"name": "checked", "type": "string"},
        {"name": "tie", "type": {"struct": "OutsideTie"}},
        {"name": "detail_commitment", "type": "string"},
    ],
    "OutsideTie": [
        {"name": "how", "type": "string"},
        {"name": "fields", "type": {"slice": "string"}},
    ],
}
BODY = {"struct": "OutsideWordBody"}


def names_a_role(body: Any) -> bool:
    """Whether an evidence body is an outside party's word."""
    return isinstance(body, dict) and "role" in body


def refusal(body: dict, block: dict, absent: Any) -> str | None:
    """Why the record rules refuse the word, ``None`` when they pass (Go ``checkOutsideWord``)."""
    if block.get("refs", absent) not in (absent, None):
        return "an outside party's word carries no refs: a ref would name a record the holder's yes may not list"
    if block.get("counterparty", absent) not in (absent, None):
        return "an outside party's word carries no counterparty block: it is not the other side's identifiers"
    basis = CHECKED_BASIS.get(body["checked"])
    if basis is not None and body["basis"] != basis:
        return f"{body['checked']} goes only with basis {basis}"
    return None
