# SPDX-License-Identifier: Apache-2.0
"""The host's side of the store's Standard History seam (docs/design/
standard-history-home.md §4.1): the card a book serves is derived here, by
:mod:`actionstate_deal.standard_history_card`, and registered with the store as a
:class:`~capsule_evidence_store.book.CardDerivation`. The store keeps the gate,
the anchor, the reply envelope and the seal."""
from __future__ import annotations

import json
from collections.abc import Callable, Mapping, Sequence
from dataclasses import dataclass
from typing import Any

from agent_action_capsule.canonical import jcs
from capsule_evidence_store.book import CardDerivation, DeriveInput
from capsule_evidence_store.errors import InvalidError

from . import standard_history_card as sh

__all__ = ["StandardHistorySource", "derive_standard_history", "CardDerivation", "DeriveInput"]


def derive_standard_history(holder_kind: str, *, anchor: str, anchor_time: str, first_checkpoint_time: str,
                            policy: Mapping[str, Any], deals: Sequence[Mapping[str, Any]]) -> bytes:
    """The ``standard_history/1`` card as of the anchor, in its JCS octets.
    Before it returns, the card is checked against the very inputs it was
    derived from (SH §6), so inputs that make no standard card are
    :class:`InvalidError`, never a card."""
    controller = sh.CONTROLLER_CLASSES.get(holder_kind)
    if controller is None:
        raise InvalidError(f"standard history holder kind {holder_kind!r} is neither person nor node")
    as_of = {"anchor": anchor, "anchor_time": anchor_time, "first_checkpoint_time": first_checkpoint_time}
    try:
        card = jcs(sh.derive_card(holder_kind=holder_kind, controller_class=controller, anchor=anchor,
                                  anchor_time=anchor_time, first_checkpoint_time=first_checkpoint_time,
                                  policy=policy, deals=list(deals)))
        properties = sh.check_card(json.loads(card), policy=policy, as_of=as_of, deals=list(deals))
    except (ValueError, KeyError, TypeError, AttributeError) as err:
        raise InvalidError(f"standard history: {err}") from None
    for name in sh.PROPERTIES:
        if properties[name] != "PASS":
            raise InvalidError(f"standard history: the card fails {name} against its own inputs")
    return card


@dataclass(frozen=True)
class StandardHistorySource:
    """What a host supplies for a book to answer ``standard_history/1`` over
    ``full_history`` (Go ``StandardHistorySource``). ``holder_kind`` is
    ``"person"`` or ``"node"``; ``inputs(derive_input, records)`` returns the
    policy in force at the anchor (``{"digest", "window"}``, SH §5.1) and one
    deal entry (SH §5.2) per deal ``records`` make, and its result must depend
    on its arguments only, so the card does not depend on who asks.

    ``Book(..., card_derivations=source.card_derivations())`` registers the
    derivation made here, by :mod:`actionstate_deal.standard_history_card`: the store
    calls it after the book's lock is released, so it must not call back into
    the book. ``derive_input`` is the store's :class:`DeriveInput` (its
    ``anchor`` digest, ``anchor_time`` and ``first_checkpoint_time``) and
    ``records`` the servable records as a list."""

    holder_kind: str
    inputs: Callable[[DeriveInput, list[Any]], tuple[Mapping[str, Any], Sequence[Mapping[str, Any]]]]

    def validate(self) -> None:
        if self.holder_kind not in sh.CONTROLLER_CLASSES:
            raise InvalidError(f"standard history holder kind {self.holder_kind!r} is neither person nor node")
        if not callable(self.inputs):
            raise InvalidError("standard history needs its inputs")

    def card_derivations(self) -> dict[str, CardDerivation]:
        self.validate()

        def derive(derive_input: DeriveInput) -> bytes:
            policy, deals = self.inputs(derive_input, list(derive_input.records))
            return derive_standard_history(
                self.holder_kind, anchor=derive_input.anchor, anchor_time=derive_input.anchor_time,
                first_checkpoint_time=derive_input.first_checkpoint_time, policy=policy, deals=deals)

        return {sh.DERIVATION: CardDerivation(derive)}
