"""The dispute copy (PROFILE §10, actionstate#3542): a copy the holder makes
for one named decider, under the person's recorded yes. Nothing writes one
yet; these are what a reader reads."""

from __future__ import annotations

#: The journal record of the yes: inert for act authorization.
TYPE_DISCLOSURE_YES = "disclosure_yes"

#: Bounds the yes record's JCS bytes.
MAX_DISCLOSURE_YES = 262_144


def refusal(body: dict, block: dict, size: int, absent: object) -> str | None:
    """Why the record rules refuse the yes, ``None`` when they pass (Go ``checkDisclosureYes``)."""
    if block["seq"] != 0 or any(
        block[m] not in (absent, None) for m in ("agreement_ref", "refs", "counterparty")
    ) or block["seen"] is not absent:
        return "a disclosure_yes carries no seq, seen, agreement_ref, refs or counterparty"
    if size > MAX_DISCLOSURE_YES:
        return f"a disclosure_yes is at most {MAX_DISCLOSURE_YES} bytes"
    seen: set[str] = set()
    for entry in body["manifest"]:
        if entry["digest"] in seen:
            return f"the manifest names the record {entry['digest']} twice"
        seen.add(entry["digest"])
    return None
