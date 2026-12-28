# SPDX-License-Identifier: Apache-2.0
"""The form a stated website and time take: anything else is the agent's free
text, which is neither compared nor sealed."""
from __future__ import annotations

import re

__all__ = ["INSTRUCTION_SOURCES", "USER_CONTROL_STATES", "one_of", "sealed_site", "sealed_time", "site", "rfc3339"]

#: The values a host may report; any other is free text, neither compared nor
#: sealed.
INSTRUCTION_SOURCES = ("user", "web", "email", "document", "tool")
USER_CONTROL_STATES = ("active", "paused", "halted", "audit")

_HOST = re.compile(r"[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+", re.ASCII)
_TIME = re.compile(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)", re.ASCII)

#: What is sealed in place of a time that cannot be read, so a replay of the
#: record still reads it as unreadable.
UNREADABLE = "unreadable"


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


def sealed_time(value: str | None) -> str | None:
    return None if value is None else rfc3339(value) or UNREADABLE


def one_of(value: object, allowed: tuple[str, ...]) -> str | None:
    return value if isinstance(value, str) and value in allowed else None
