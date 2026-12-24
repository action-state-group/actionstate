# SPDX-License-Identifier: Apache-2.0
"""The R1 failure object (``capsule-cli-result/v1``) for Python MCP tool results and HTTP error bodies.

capsulectl prints this object on every failed command (capsule-evidence ``capsulectl/cli/failure.go``,
``classifyFailure`` and ``addFailureFields``); it is unexported Go. It lives here so that an installed
``capsule-engine[mcp]`` needs no other package of this repository (evidencebook#2494); ``python/evidencebook/failure.py``,
in this repository's source, holds the same table (evidencebook#2430), and ``tests/test_mcp_r1.py`` compares the two.

``requirement``, ``reason`` and ``error_class`` or ``status`` come from a fixed cause, never from error text
or any input (R2): ``reason`` is the sentence of the built-in wording pack. ``test/r1/test_cross_surface.py`` compares
the other copy's table with the wording pack of a real capsulectl, and the surfaces' output with that capsulectl's.
"""
from __future__ import annotations

from collections.abc import Mapping, Sequence
from typing import Any

SPEC_VERSION = "capsule-cli-result/v1"

# cause -> (status, error_class, requirement, reason, retryable). Exactly one of status and error_class is set.
# The reasons are capsulectl's wording pack (cli/assets/wording/capsulectl-en.json, say.error.cause.* and say.error.other).
_OTHER = "That step didn't finish. I'll check what happened before I try it again."
CAUSES: Mapping[str, tuple[str | None, str | None, str, str, bool]] = {
    "input": (None, "invalid_input", "input", "Something in the request was not right.", False),
    "conflict": (None, "conflict", "conflict", "It clashes with what is already recorded.", False),
    "partial": ("INSUFFICIENT", None, "partial", "Part of it could not be checked.", False),
    "pending": ("UNRESOLVED", None, "pending", "It is still waiting on something.", True),
    # A governed action that already ran: running it again would run it twice (Go's errActionRan).
    "pending_ran": ("UNRESOLVED", None, "pending", "It is still waiting on something.", False),
    "paused": (None, "paused", "paused", "It needs your OK first.", True),
    "no_answer": (None, "no_answer", "no_answer", "The other side did not answer.", True),
    "not_set_up": (None, "not_set_up", "not_set_up", "Record keeping is not set up on this device yet.", True),
    "refused": (None, "refused", "other", _OTHER, False),
    "other": (None, "operation_failed", "other", _OTHER, False),
}


#: The members R1 owns (schema ``capsule-cli-result-v1.json``): a surface's own additive members never use these names.
RESERVED = frozenset({"spec_version", "status", "error_class", "requirement", "reason", "retryable", "retry_after",
                      "available_actions", "policy"})


def failure(
    cause: str,
    *,
    retryable: bool | None = None,
    retry_after: str | None = None,
    actions: Sequence[str] = (),
    **members: Any,
) -> dict[str, Any]:
    """The R1 object for ``cause`` (a key of :data:`CAUSES`).

    ``actions`` are next steps the producer itself chose (local config, installed capabilities), never text read
    from a request or a counterparty. ``retryable`` overrides the cause's default for a temporary fault (a rate
    limit). ``members`` are the surface's own additive members (``ok``, ``error``, ``detail``); one named like an R1 field is a
    caller bug and raises ``ValueError``.
    A cause that is not in the table is a bug in the caller and raises ``KeyError``.
    """
    status, error_class, requirement, reason, default_retryable = CAUSES[cause]
    clash = RESERVED & set(members)
    if clash:
        raise ValueError(f"{sorted(clash)} are R1 fields the cause fixes; a surface adds only its own members")
    out: dict[str, Any] = dict(members)
    out.update({
        "spec_version": SPEC_VERSION,
        "requirement": requirement,
        "reason": reason,
        "retryable": default_retryable if retryable is None else bool(retryable),
        "available_actions": [{"action": a} for a in actions],
    })
    if status is not None:
        out["status"] = status
    else:
        out["error_class"] = error_class
    if retry_after is not None:
        out["retry_after"] = retry_after
    return out


def from_cli(printed: Any) -> dict[str, Any] | None:
    """The R1 fields of a failure object a capsulectl command printed, or ``None`` when ``printed`` is not one
    (an older capsulectl, a plugin's own output). An MCP server that runs capsulectl passes the command's own
    classification on instead of making one up: the same failure keeps the same object."""
    if not isinstance(printed, dict) or printed.get("spec_version") != SPEC_VERSION:
        return None
    if ("status" in printed) == ("error_class" in printed):
        return None
    if not all(k in printed for k in ("requirement", "reason", "retryable", "available_actions")):
        return None
    return {k: printed[k] for k in RESERVED if k in printed}
