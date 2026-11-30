# SPDX-License-Identifier: Apache-2.0
"""The buyer's spending limit on x-deal-v1 deals: capsule-engine's Everyday Rules (``guard check --limits``; with one
limit set alone, ``--unchecked-caps`` too, which only capsule-engine main has) pinned as her profile's rules checker, so
capsulectl's ``deal check`` runs them on every payment and seals what they said in the check's verdict (evidencebook#890).

The limits are the ones the person confirmed (evidencebook-skills#361, #562): her agent proposes the most she said she
will pay on one order and the most over a rolling week, and only her yes to an amount makes it a limit, sealed in her own
book, one record per amount, with the words she saw and her answer (:func:`seal`; Steven's design, u550: an intent
proposes a limit and never applies one, true for each amount). Every tool reads the sealed limits (:func:`sealed`), never
the agent's reading of her words. A book from before #562 holds one record with one figure and no period: it is both
limits at that figure. A limit she has not set is left unchecked, not defaulted: the checker is told so (:func:`unchecked_args`), and the
demo's lines say so ("You haven't set a 7-day limit, so your total over 7 days isn't checked.").
Until she confirms one, no checker is pinned and the demo behaves as before. The limits file is Maya's own configuration, read at each check: the pin hashes
the engine alone, and the ruleset's digest is the pack's with or without it. So what shows her limit was applied is each
caps finding's ``limit``, which :func:`read` holds to her figure, refusing an order whose findings carry another.

A failing caps finding on a person-set limit holds the order for the person's OK (Steven, ops u325, 2026-10-12), and
so does any other failing ASK rule: one ask that lists every reason, each in the rule's own words (Sherlock2,
2026-11-23, rules doc section 4.5). This module reads the check's sealed findings into those reasons; the question is
:func:`screens.hold_question`."""
from __future__ import annotations

import json
import os
import re
import shutil
from dataclasses import dataclass, field
from pathlib import Path

from typing import TYPE_CHECKING

if TYPE_CHECKING:  # annotations only: the limit itself is read without the evidencebook checkout (open-windows.py)
    import party as pt

#: The action class Everyday Rules 0.3.8 caps a purchase under (capsulectl seals it on a pay check).
ACTION_CLASS = "money.purchase"
#: The caps findings' periods (everyday-0.3.8 r05), by the suffix of the finding's id, and the name the question uses.
CAPS_PERIODS = {"7d": "weekly", "per_purchase": "per_order"}
#: The two limits a person sets, by the name the sealed record and the tools use.
PER_ORDER, WEEKLY = "per_order", "weekly"
PERIODS = (PER_ORDER, WEEKLY)
#: A finding the ruleset declares and the checker does not measure: never a reason.
DECLARED = "declared, not measured"
#: The rules whose disposition is ASK (Everyday Rules 27 v0.2): a failing one holds the order. Rules 1 to 4 are DO (a
#: failing one only withholds an allowance) and 23 to 25 are NEVER (capsulectl refuses those; nothing is asked).
ASK_RULES = frozenset(range(5, 23)) | {26, 27}


#: The record a confirmed spending limit is sealed as, in the buyer's own book (:func:`seal`).
LIMIT_SET = "spending_limit_set"


class LimitError(RuntimeError):
    """The limit could not be applied: no engine, or a check whose caps findings do not carry
    the person's figure. Nothing was paid."""


def check_amount(limit: object) -> int:
    """``limit`` as a spending limit: a whole number of msat above 0."""
    if not isinstance(limit, int) or isinstance(limit, bool) or limit <= 0:
        raise LimitError(f"a spending limit is a whole number of msat above 0, not {limit!r}")
    return limit


@dataclass(frozen=True)
class Limits:
    """The limits the person confirmed, in msat: the most for one order and the most over 7 days; ``None`` for one not set."""
    per_order: int | None = None
    weekly: int | None = None

    def get(self, period: str) -> int | None:
        return {PER_ORDER: self.per_order, WEEKLY: self.weekly}[period]

    def __bool__(self) -> bool:
        return self.per_order is not None or self.weekly is not None

    def replace(self, period: str, amount: int) -> "Limits":
        return Limits(**{PER_ORDER: self.per_order, WEEKLY: self.weekly, period: amount})


def seal(buyer: pt.Party, limit: int, said: str, period: str | None = None) -> None:
    """Seal the spending limit the person confirmed, with ``said``: the question they saw and the answer they chose,
    as the host showed them (the demo: its dialog and button). ``period`` is ``per_order`` or ``weekly``; with none, the
    one figure is both limits, as two records with the same words. From then on it is their limit (:func:`sealed`); a
    later confirmed limit for the same period replaces it."""
    check_amount(limit)
    if not said.strip():
        raise LimitError("a spending limit is set only with the person's answer: nothing was set")
    if period is not None and period not in PERIODS:
        raise LimitError(f"a spending limit is per_order or weekly, not {period!r}")
    for p in (period,) if period else PERIODS:
        buyer.note(LIMIT_SET, {"period": p, "limit_msat": limit, "said": said})


def sealed(buyer: pt.Party) -> Limits:
    """The person's spending limits in msat: for each period the last one they confirmed (:func:`seal`), none for one
    they have not. A record with no period (a book from before the two limits were set apart) is both."""
    got: dict[str, int] = {}
    for note in buyer.notes(LIMIT_SET):
        st = note["statement"]
        for p in ((st["period"],) if st.get("period") else PERIODS):
            got[p] = int(st["limit_msat"])
    return Limits(per_order=got.get(PER_ORDER), weekly=got.get(WEEKLY))


def limits_profile(limits: Limits) -> dict:
    """The person's limits as capsule-engine's ``policy-profile/v0``: ``per_action_minor`` is the most for one order and
    ``caps_minor`` the most over 7 days. A limit the person has not set has no key here: the checker is told to leave
    it unchecked (:func:`unchecked_args`), never to apply a default."""
    if not limits:
        raise LimitError("no spending limit is set")
    caps = {key: {ACTION_CLASS: limits.get(period)} for key, period in (("caps_minor", WEEKLY), ("per_action_minor", PER_ORDER))
            if limits.get(period) is not None}
    return {"format": "policy-profile/v0", "packs": [{"pack": "asg/everyday", "parameters": {"caps": caps}}]}


#: capsule-engine's names for the two caps periods in ``guard check --unchecked-caps`` (capsule-engine#340): the one
#: place that depends on how the engine is told to leave a period unchecked.
UNCHECKED_CAPS_FLAG = "--unchecked-caps"
#: How an engine without the flag refuses it: the first words of its usage text (capsule-engine go/v0.8.0 prints them).
ENGINE_USAGE = "usage: capsule-engine guard check"
UNCHECKED_CAPS_NAMES = {PER_ORDER: "per_action", WEEKLY: "window"}


def unchecked_args(limits: Limits) -> list[str]:
    """The checker's arguments that leave unchecked each period the person's sealed limits leave unset, and only those
    (never a default): none when both are set."""
    unset = [UNCHECKED_CAPS_NAMES[p] for p in PERIODS if limits.get(p) is None]
    return [UNCHECKED_CAPS_FLAG, ",".join(unset)] if unset else []


def engine() -> str:
    path = os.environ.get("CAPSULE_ENGINE", "")
    if not path or not Path(path).is_file():
        raise LimitError("set CAPSULE_ENGINE to a capsule-engine binary to use a spending limit; with only one of the two "
                         f"limits set, its guard check must accept {UNCHECKED_CAPS_FLAG} (capsule-engine main; not in go/v0.8.0)")
    return str(Path(path).resolve())


def pin(maya: pt.Party, limits: Limits) -> None:
    """Pin the Everyday Rules with Maya's limits as her profile's rules checker (``profile update --rules-checker``).
    capsulectl runs a checker only from a trusted plugin root, and runs Maya's profile with her folder as its home, so
    the engine is copied into her own root (``<her folder>/.local/lib/capsulectl/plugins``); the limits file goes in
    her folder too, at an absolute path, written fresh with ``limits``."""
    root = maya.dir / ".local" / "lib" / "capsulectl" / "plugins"
    root.mkdir(parents=True, exist_ok=True, mode=0o700)
    for d in (maya.dir / ".local", maya.dir / ".local" / "lib", maya.dir / ".local" / "lib" / "capsulectl", root):
        d.chmod(0o700)
    copy = root / "capsule-engine"
    shutil.copyfile(engine(), copy)
    copy.chmod(0o700)
    limits_file = (maya.dir / "spending-limit.json").resolve()
    limits_file.write_text(json.dumps(limits_profile(limits)))
    limits_file.chmod(0o600)
    pin_file = maya.write("rules-checker.json", {"command": [str(copy.resolve()), "guard", "check", "--limits", str(limits_file),
                                                           *unchecked_args(limits)]})
    maya.run("profile", "update", "--rules-checker", pin_file)


def unpin(maya: pt.Party) -> None:
    """With no limit set, remove the checker :func:`pin` set (``profile update --rules-checker ""``), so a profile used
    with a limit before does not keep it. Only the demo's own pin: a profile with no limits file of the demo's is left
    as it is."""
    limits = maya.dir / "spending-limit.json"
    if not limits.exists():
        return
    maya.run("profile", "update", "--rules-checker", "")
    limits.unlink()


def refusal(check: dict) -> list[str]:
    """Why the rules refused a check (its verdict ``deny``): each failing rule in its own words."""
    findings = (check.get("rules") or {}).get("findings") or []
    out = [words(f) for f in findings if f.get("verdict") == "fail"]
    return list(dict.fromkeys(out)) or ["the Everyday Rules refused it"]


@dataclass
class Held:
    """What the rules said about an order, read from the check's sealed rules block."""
    reasons: list[str] = field(default_factory=list)  # every failing ASK rule, in the rule's own words
    limits: dict = field(default_factory=dict)  # each failing caps finding's (limit, value): "weekly", "per_order"

    @property
    def over_limit(self) -> bool:
        """Every reason is a spending limit: the question shows the limit's figures."""
        return bool(self.limits) and len(self.limits) == len(self.reasons)


def _period(finding: dict) -> str:
    fid = str(finding.get("id", ""))
    return fid.rsplit("#", 1)[1] if str(finding.get("check", "")).startswith("caps/") and "#" in fid else ""


def _is_ask(finding: dict) -> bool:
    m = re.match(r"r(\d{2})", str(finding.get("id", "")))
    return str(finding.get("check", "")).startswith("caps/") or (bool(m) and int(m.group(1)) in ASK_RULES)


def words(finding: dict) -> str:
    """The rule's own words for the person: the engine's reason without a trailing parenthetical about how it looked
    (Sherlock2, 2026-11-23); a caps finding reads as its figures (Sherlock2 on evidencebook-skills#270); any other
    amount with commas and its unit."""
    limit, value = finding.get("limit"), finding.get("value")
    if isinstance(limit, int) and isinstance(value, int):
        period = CAPS_PERIODS.get(_period(finding), "")
        if period == WEEKLY:
            return f"over your 7-day limit: {value:,} msat with this order, limit {limit:,} msat"
        if period == PER_ORDER:
            return f"over your per-order limit: this order {value:,} msat, limit {limit:,} msat"
    words = re.sub(r"\s*\([^)]*\)$", "", str(finding.get("reason") or finding.get("id", "")))
    # an amount in the engine's words reads with commas and its unit, never a bare figure (Steven, #272 item 1)
    return re.sub(r"(?<![\w.,])(\d{4,})(?![\w.,])", lambda m: f"{int(m.group(1)):,} msat", words)


def read(check: dict, limits: Limits | None) -> Held | None:
    """The rules' hold on a check (``deal check``'s output), or ``None`` when the rules did not hold it. With limits
    set, the check's rules must have been evaluated with each set figure as its period's caps finding's ``limit``; a
    period not set is not checked (:func:`unchecked_args`) and is never read as the person's limit."""
    rules = check.get("rules") or {}
    if not limits:
        return None
    if rules.get("status") != "evaluated":
        reason = str(rules.get("reason") or "")
        if ENGINE_USAGE in reason and unchecked_args(limits):  # an engine that does not know the flag answers with its usage text
            raise LimitError("Nothing was paid: your spending limit was not checked, because this capsule-engine is too old "
                             f"to check one limit set alone (its guard check has no {UNCHECKED_CAPS_FLAG}). Build "
                             "capsule-engine from main and set CAPSULE_ENGINE to it.")
        raise LimitError(f"your spending limit was not checked: {rules.get('reason') or 'no rules checker answered'}; "
                         "nothing was paid")
    findings = rules.get("findings") or []
    caps = {CAPS_PERIODS[_period(f)]: f for f in findings if _period(f) in CAPS_PERIODS}
    if any(limits.get(p) is not None and (p not in caps or caps[p].get("limit") != limits.get(p)) for p in PERIODS):
        raise LimitError("the rules checker did not apply your spending limit (its caps findings carry another figure); "
                         "nothing was paid")
    # what the check acts on: capsulectl pauses on an escalation, and on a deny the counterparty's History alone
    # caused, which never refuses on its own (it asks); any other deny is refused before this (buyer.open_and_pay)
    if check.get("verdict") != "pause" or rules.get("verdict") not in ("escalate", "deny"):
        return None
    asking = [f for f in findings if f.get("verdict") == "fail" and _is_ask(f)]
    unchecked = [f for f in findings if f.get("verdict") == "not_evaluable" and f.get("reason") != DECLARED]
    reasons = list(dict.fromkeys([words(f) for f in asking] + [words(f) + " (could not be checked)" for f in unchecked]))
    held = Held(reasons=reasons or ["the Everyday Rules asked for your OK"])
    for f in asking:
        period = CAPS_PERIODS.get(_period(f), "")
        if period and limits.get(period) is not None and isinstance(f.get("limit"), int) and isinstance(f.get("value"), int):
            held.limits[period] = (f["limit"], f["value"])
    return held
