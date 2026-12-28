# SPDX-License-Identifier: Apache-2.0
"""The form a stated website and time take: anything else is the agent's free
text, which is neither compared nor sealed."""
from __future__ import annotations

import re
from collections.abc import Mapping
from datetime import datetime

__all__ = ["INSTRUCTION_SOURCES", "USER_CONTROL_STATES", "UNREADABLE", "one_of", "refund_terms", "sealed_report", "sealed_terms", "sealed_site", "site", "rfc3339"]

#: The values a host may report; any other is free text, neither compared nor
#: sealed.
INSTRUCTION_SOURCES = ("user", "web", "email", "document", "tool")
USER_CONTROL_STATES = ("active", "paused", "halted", "audit")

_HOST = re.compile(r"[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+", re.ASCII)
_TIME = re.compile(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)", re.ASCII)

#: What is sealed in place of a time that cannot be read, so a replay of the
#: record still reads it as unreadable.
UNREADABLE = "unreadable"

GRANTED_BY = ("seller", "site", "law_as_stated")
_MAX_SAFE = 2**53 - 1


def site(domain: str | None) -> str | None:
    """``domain`` as websites are compared: a bare host name, or None."""
    if domain is None:
        return None
    host = domain.strip().rstrip(".").lower()
    return host if _HOST.fullmatch(host) else None


def rfc3339(value: str) -> str | None:
    return value if _TIME.fullmatch(value) else None


def sealed_site(domain: str | None) -> str | None:
    return site(domain)


def refund_terms(value: object) -> list[dict] | None:
    """``value`` as a list of refund terms, each exactly {until, cost_minor,
    granted_by}, or None when it cannot be read as one."""
    if not isinstance(value, (list, tuple)):
        return None
    terms = []
    for term in value:
        if not isinstance(term, Mapping) or set(term) != {"until", "cost_minor", "granted_by"}:
            return None
        until, cost, by = term["until"], term["cost_minor"], term["granted_by"]
        if not (isinstance(until, str) and rfc3339(until) and _instant(until)):
            return None
        if type(cost) is not int or not 0 <= cost <= _MAX_SAFE or one_of(by, GRANTED_BY) is None:
            return None
        terms.append({"until": until, "cost_minor": cost, "granted_by": by})
    return terms


def sealed_terms(value: object) -> list[dict] | str | None:
    """What a record keeps of stated refund terms: the terms, "unreadable",
    or nothing when none were stated."""
    if value is None:
        return None
    terms = refund_terms(value)
    if terms is None:
        return UNREADABLE
    return terms or None


def _instant(value: str) -> datetime | None:
    try:
        return datetime.fromisoformat(value.replace("Z", "+00:00"))
    except ValueError:
        return None


def one_of(value: object, allowed: tuple[str, ...]) -> str | None:
    return value if isinstance(value, str) and value in allowed else None


def sealed_report(value: object, allowed: tuple[str, ...]) -> str | None:
    """What a record keeps of a host-reported value: the value, "unreadable"
    for one that cannot be read, so a replay asks again, or nothing when none
    was reported."""
    return None if value is None else one_of(value, allowed) or UNREADABLE
