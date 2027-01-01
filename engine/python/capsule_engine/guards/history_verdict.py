# SPDX-License-Identifier: Apache-2.0
"""How a sealed record was decided, read with how the call ended
(actionstate#4624).

A record says ``disposition.decision`` and ``disposition.verdict_class``. One
saying ``accept`` beside ``blocked`` or ``denied`` was a refused call, and is
never read as accepted (Go: ``disposition.refusedAsAccepted``).
"""
from __future__ import annotations

ACCEPT = "accept"
REFUSED_CLASSES = ("blocked", "denied")


def refused_as_accepted(capsule: dict) -> bool:
    """Whether ``capsule`` says its call was accepted and also that it was
    blocked or denied."""
    disposition = capsule.get("disposition")
    return (isinstance(disposition, dict) and disposition.get("decision") == ACCEPT
            and disposition.get("verdict_class") in REFUSED_CLASSES)


def sealed_decision(capsule: dict) -> object:
    """``capsule``'s ``disposition.decision``, or ``"reject"`` for a refused
    call written as accepted; ``None`` without one."""
    if refused_as_accepted(capsule):
        return "reject"
    disposition = capsule.get("disposition")
    return disposition.get("decision") if isinstance(disposition, dict) else None
