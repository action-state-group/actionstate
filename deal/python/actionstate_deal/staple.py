# SPDX-License-Identifier: Apache-2.0
"""A staple's card check, made by this package's own checker (docs/design/
standard-history-home.md §4.2).

The store (:mod:`capsule_evidence_store.staple`) keeps the staple itself: the
holder, the signed envelope, the request and the cap. The card's own check is
the host's: :func:`check_staple` here passes it :func:`card_checker`, which is
:mod:`actionstate_deal.standard_history_card`, so a stapled ``standard_history/1`` or
``/3`` card with a ``FAIL`` property is refused as it always was. This module
re-exports the store's other names so ``actionstate_deal.staple`` stays one place."""
from __future__ import annotations

import importlib

_store = importlib.import_module("capsule_evidence_store.staple")  # the module, not the package's ``staple`` function
from capsule_evidence_store.staple import (  # noqa: F401  (the store's names, unchanged)
    CARD_ACCEPT, CARD_NOT_CHECKED, CARD_REFUSE, DERIVATION_STANDARD_HISTORY, DERIVATION_STANDARD_HISTORY_3,
    CardChecker, CardCheckFailedError, CardNotCheckedError, CardRefusedError, CardVerdict, PropertyRow, Staple,
    StapleCheck, staple)

from . import standard_history_card as sh
from capsule_evidence_store.request import strict_json

__all__ = [*_store.__all__, "card_checker", "CARD_TOKENS"]

#: The tokens :func:`card_checker` answers for; a staple carries /1 and /3 only.
CARD_TOKENS = (sh.DERIVATION, sh.DERIVATION_3)


def card_checker(token: str, card: bytes) -> CardVerdict:
    """The staple receiver's check of a card (:data:`CardChecker`): ``refuse``
    when a property of SH §6 is ``FAIL`` (the rows are the properties),
    ``accept`` when none is, ``not_checked`` for any other token. A card that
    is not JSON fails its form."""
    if token not in CARD_TOKENS:
        return CardVerdict(CARD_NOT_CHECKED)
    try:
        parsed = strict_json(card)
    except ValueError:
        parsed = None
    properties = sh.check_card(parsed, derivation=token)
    if any(status == "FAIL" for status in properties.values()):
        return CardVerdict(CARD_REFUSE, tuple(PropertyRow(name, status) for name, status in properties.items()))
    return CardVerdict(CARD_ACCEPT)


def check_staple(s: Staple, holder: str, checker: CardChecker | None = card_checker) -> StapleCheck:
    """The store's :func:`~capsule_evidence_store.staple.check_staple` with this
    package's card check. Every failure of the staple itself is
    :class:`~capsule_evidence_store.errors.InvalidError`; a card the checker refuses is
    :class:`CardRefusedError` (an ``InvalidError``), one it does not check
    :class:`CardNotCheckedError`, and ``checker=None`` (no checker) never
    succeeds."""
    return _store.check_staple(s, holder, checker)
