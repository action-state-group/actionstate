# SPDX-License-Identifier: Apache-2.0
"""credential_pattern check: regular-expression match over outgoing content.

Fails when ``Action.outgoing_content`` matches any configured pattern (for
example a one-time code or a password). Nothing derived from the content --
no hash, no length -- reaches the capsule: the evidence carries only the ids
of the patterns that matched and of the patterns checked. A hash of short
content such as a six-digit code would be reversible by enumeration from the
sealed ``evidence_digest``, so two contents with the same matches seal the
same digest by design.
"""
from __future__ import annotations

import re
from typing import TypedDict

from ..action import Action
from ..capsule import ConstraintOutcome, not_applicable_evidence
from .base import CheckOutcome

__all__ = ["CredentialEvidence", "CredentialPattern", "check_credential_pattern"]

_CHECK_ID = "credential_pattern"
_METHOD = "regex_match_v0"


class CredentialPattern(TypedDict):
    """One entry of the credential_pattern wicket's ``patterns`` config."""

    id: str
    regex: str


class CredentialEvidence(TypedDict):
    matched_pattern_ids: list[str]
    pattern_ids: list[str]


#: The characters read as a plain space under ``normalise_spaces``: the Go
#: check's set (unicode.IsSpace).
_SPACES = frozenset(map(chr, (*range(0x09, 0x0E), 0x20, 0x85, 0xA0, 0x1680, *range(0x2000, 0x200B), 0x2028,
                              0x2029, 0x202F, 0x205F, 0x3000)))


#: The zero of every run of ten non-ASCII decimal digits (Unicode 17.0), pinned
#: so Go and Python read the same digits whatever Unicode version each was built
#: with. The same list is in the Go check's digitZeros.
_DIGIT_ZEROS = (
    0x660, 0x6F0, 0x7C0, 0x966, 0x9E6, 0xA66, 0xAE6, 0xB66, 0xBE6, 0xC66, 0xCE6, 0xD66, 0xDE6,
    0xE50, 0xED0, 0xF20, 0x1040, 0x1090, 0x17E0, 0x1810, 0x1946, 0x19D0, 0x1A80, 0x1A90, 0x1B50,
    0x1BB0, 0x1C40, 0x1C50, 0xA620, 0xA8D0, 0xA900, 0xA9D0, 0xA9F0, 0xAA50, 0xABF0, 0xFF10, 0x104A0,
    0x10D30, 0x10D40, 0x11066, 0x110F0, 0x11136, 0x111D0, 0x112F0, 0x11450, 0x114D0, 0x11650,
    0x116C0, 0x116D0, 0x116DA, 0x11730, 0x118E0, 0x11950, 0x11BF0, 0x11C50, 0x11D50, 0x11DA0,
    0x11DE0, 0x11F50, 0x16130, 0x16A60, 0x16AC0, 0x16B50, 0x16D70, 0x1CCF0, 0x1D7CE, 0x1D7D8,
    0x1D7E2, 0x1D7EC, 0x1D7F6, 0x1E140, 0x1E2F0, 0x1E4F0, 0x1E5F1, 0x1E950, 0x1FBF0,
)
_DIGITS = {zero + value: str(value) for zero in _DIGIT_ZEROS for value in range(10)}


def _plain_text(content: str) -> str:
    """Every space a plain one, every decimal digit an ASCII one."""
    return "".join(" " if c in _SPACES else _DIGITS.get(ord(c), c) for c in content)


def check_credential_pattern(
    action: Action, *, patterns: list[CredentialPattern], normalise_spaces: bool = False
) -> CheckOutcome:
    if action.outgoing_content is None:
        return CheckOutcome(
            constraint=ConstraintOutcome(
                id=_CHECK_ID,
                result="n/a",
                reason="the action sends no outgoing content",
                evidence=not_applicable_evidence(_CHECK_ID, in_scope=False),
                check_type="policy",
                method=_METHOD,
            )
        )
    content, flags = action.outgoing_content, 0
    if normalise_spaces:
        # \s, \d and \b then mean what they mean in Go: ASCII, after every
        # space and digit has been made an ASCII one.
        content, flags = _plain_text(content), re.ASCII
    matched = sorted(p["id"] for p in patterns if re.search(p["regex"], content, flags))
    evidence = CredentialEvidence(matched_pattern_ids=matched, pattern_ids=sorted(p["id"] for p in patterns))
    if matched:
        return CheckOutcome(
            constraint=ConstraintOutcome(
                id=_CHECK_ID,
                result="fail",
                reason=f"outgoing content matches {matched}",
                evidence=evidence,
                check_type="policy",
                method=_METHOD,
            )
        )
    return CheckOutcome(
        constraint=ConstraintOutcome(
            id=_CHECK_ID,
            result="pass",
            reason="outgoing content matches no configured pattern",
            evidence=evidence,
            check_type="policy",
            method=_METHOD,
        )
    )
