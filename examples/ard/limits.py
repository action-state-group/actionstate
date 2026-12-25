# SPDX-License-Identifier: Apache-2.0
"""The buyer's spending limit on x-deal-v1 deals: the Everyday Rules 0.3.8 (``guard check --pack --limits``; with one
limit set alone, ``--unchecked-caps`` too) run by the public ``capsulectl-actionstate`` launcher, pinned as her profile's
rules checker, so capsulectl's ``deal check`` runs them on every payment and seals what they said in the check's verdict
(evidencebook#890, #1816).

The limits are the ones the person confirmed (evidencebook-skills#361, #562): her agent proposes the most she said she
will pay on one order and the most over a rolling week, and only her yes to an amount makes it a limit, sealed in her own
book, one record per amount, with the words she saw and her answer (:func:`seal`; Steven's design, u550: an intent
proposes a limit and never applies one, true for each amount). Every tool reads the sealed limits (:func:`sealed`), never
the agent's reading of her words. A book from before #562 holds one record with one figure and no period: it is both
limits at that figure. A limit she has not set is left unchecked, not defaulted: the checker is told so (:func:`unchecked_args`), and the
demo's lines say so ("You haven't set a 7-day limit, so your total over 7 days isn't checked.").
Until she confirms one, no checker is pinned and the demo behaves as before. The limits file is Maya's own configuration, read at each check: the pin hashes
the launcher alone, and the ruleset's digest is the pack's with or without it. So what shows her limit was applied is each
caps finding's ``limit``, which :func:`read` holds to her figure, refusing an order whose findings carry another.

A failing caps finding on a person-set limit holds the order for the person's OK (Steven, ops u325, 2026-10-12), and
so does any other rule that asks: one ask that lists every reason (Steven, 2026-11-23, evidencebook-skills#270 item 3).
Which findings hold the order is capsule-engine's to say (each finding's ``disposition``, capsule-engine#347) and how
each reads is capsulectl's (``deal check``'s ``words``, evidencebook#1241): this module reads them, keeps no wording or
rule list of its own, and refuses output that lacks them (Sherlock2's ruling (A) on evidencebook-skills#783). The
question is :func:`screens.hold_question`."""
from __future__ import annotations

import json
import os
import shutil
from dataclasses import dataclass, field
from pathlib import Path

from typing import TYPE_CHECKING

import folders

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
#: A finding's effective disposition (capsule-engine ``guard check``, capsule-engine#347): what its result did to the
#: order on its own. The engine sets one on every failing finding and on an unevaluated one only where it moved the
#: decision; the demo never decides it from a rule's id.
DISPOSITIONS = ("ask", "deny")
# the rules answered, but in a form the demo cannot act on: the order stops here, and the person reads first that nothing
# was paid. Never "not checked", which since #783 means a finding that could not be checked (Sherlock2 on PR #909)
UNUSABLE = "Nothing was paid: your rules' answer could not be used \u2014 "


#: The record a confirmed spending limit is sealed as, in the buyer's own book (:func:`seal`).
LIMIT_SET = "spending_limit_set"


class LimitError(RuntimeError):
    """The limit could not be applied: no engine, or a check whose caps findings do not carry
    the person's figure. Nothing was paid."""


def _dollar_run() -> bool:
    """The dollar run (``ARD_RAIL=ucp``, evidencebook#2027): this module is read without the demo's modules, so the rail is
    read from the environment."""
    return os.environ.get("ARD_RAIL") == "ucp"


def check_amount(limit: object) -> int:
    """``limit`` as a spending limit: a whole number of msat above 0 (of cents on the dollar run, ARD_RAIL=ucp: this module is read without the demo's modules, so the rail is read from the environment)."""
    if not isinstance(limit, int) or isinstance(limit, bool) or limit <= 0:
        unit = "cents" if _dollar_run() else "msat"
        raise LimitError(f"a spending limit is a whole number of {unit} above 0, not {limit!r}")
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
        # a limit of the dollar run says so (cents): one sealed on the Lightning run has no currency key, as ever, and each run
        # reads only its own, so a profile used on both never reads 3,000 msat as $30.00
        buyer.note(LIMIT_SET, {"period": p, "limit_msat": limit, "said": said, **({"currency": "USD"} if _dollar_run() else {})})


def sealed(buyer: pt.Party) -> Limits:
    """The person's spending limits in msat: for each period the last one they confirmed (:func:`seal`), none for one
    they have not. A record with no period (a book from before the two limits were set apart) is both."""
    got: dict[str, int] = {}
    for note in buyer.notes(LIMIT_SET):
        st = note["statement"]
        if st.get("currency", "msat") != ("USD" if _dollar_run() else "msat"):
            continue
        for p in ((st["period"],) if st.get("period") else PERIODS):
            got[p] = int(st["limit_msat"])
    return Limits(per_order=got.get(PER_ORDER), weekly=got.get(WEEKLY))


#: The record of her strict rule (actionstate#2036), in the buyer's own book.
CARD_RULE = "fresh_card_rule"
#: The rule as the screens say it: a rule of hers, never a fault of the seller's card.
CARD_RULE_LINE = "Your strict rule asks for a History card stamped after you asked to buy."


def seal_card_rule(buyer: pt.Party, on: bool, said: str) -> None:
    """Seal the person's own yes (or no) to the strict rule, with ``said``, the question and answer as shown: from then
    on a purchase first asks the seller for a card stamped after she asked."""
    if not said.strip():
        raise LimitError("the strict rule is set only with the person's answer: nothing was set")
    buyer.note(CARD_RULE, {"on": on, "said": said})


def card_rule(buyer: pt.Party) -> bool:
    """Whether her last answer set the strict rule."""
    notes = buyer.notes(CARD_RULE)
    return bool(notes) and notes[-1]["statement"]["on"] is True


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
UNCHECKED_CAPS_NAMES = {PER_ORDER: "per_action", WEEKLY: "window"}
#: In the words a capsulectl-deal whose core no longer pins a rules checker without a protocol refuses it with
#: (``profile update``, capsule-cli#838): that build pins it with the plugin's own ``pin`` (evidencebook#1675),
#: which the published release does not have (evidencebook-skills#1221).
PINNED_BY_DEAL_PLUGIN = "pinned by the deal plugin"


def unchecked_args(limits: Limits) -> list[str]:
    """The checker's arguments that leave unchecked each period the person's sealed limits leave unset, and only those
    (never a default): none when both are set."""
    unset = [UNCHECKED_CAPS_NAMES[p] for p in PERIODS if limits.get(p) is None]
    return [UNCHECKED_CAPS_FLAG, ",".join(unset)] if unset else []


#: The pack the demo's limits run under, and the definition digest it reports (engine/go/packs/everyday-0.3.8/PROVENANCE.json).
#: ``--pack`` selects by id alone, so the digest is pinned too: ``deal check`` refuses an answer under another definition
#: (``ruleset_changed``) instead of sealing it. The launcher's own default for a buyer is a newer pack.
PACK_ID = "asg/everyday/0.3.8"
DEFINITION_DIGEST = "ac7697061fd1c50177000648e2458f6236068679fc67ae924870ee8fb1cd8488"


def launcher() -> str:
    """The ``capsulectl-actionstate`` launcher (the public rules check of the capsulectl release), which ``CAPSULECTL_ACTIONSTATE``
    names; setup.sh installs it into ``~/ard-demo/bin``, beside the engine and never as a plugin."""
    path = os.environ.get("CAPSULECTL_ACTIONSTATE", "")
    if not path or not Path(path).is_file():
        raise LimitError("set CAPSULECTL_ACTIONSTATE to the capsulectl-actionstate launcher (setup.sh installs it into "
                         f"{folders.shown('~/ard-demo/bin')}) to use a spending limit")
    return str(Path(path).resolve())


def pin(maya: pt.Party, limits: Limits) -> None:
    """Pin the Everyday Rules with Maya's limits as her profile's rules checker (``profile update --rules-checker``, or
    ``pin --rules-checker`` where ``profile update`` says the deal plugin pins it, :data:`PINNED_BY_DEAL_PLUGIN`).
    capsulectl runs a checker only from a trusted plugin root, and runs Maya's profile with her folder as its home, so
    the launcher is copied into her own root (``<her folder>/.local/lib/capsulectl/plugins``); the limits file goes in
    her folder too, at an absolute path, written fresh with ``limits``."""
    root = maya.dir / ".local" / "lib" / "capsulectl" / "plugins"
    root.mkdir(parents=True, exist_ok=True, mode=0o700)
    for d in (maya.dir / ".local", maya.dir / ".local" / "lib", maya.dir / ".local" / "lib" / "capsulectl", root):
        d.chmod(0o700)
    copy = root / "capsulectl-actionstate"
    shutil.copyfile(launcher(), copy)
    copy.chmod(0o700)
    limits_file = (maya.dir / "spending-limit.json").resolve()
    limits_file.write_text(json.dumps(limits_profile(limits)))
    limits_file.chmod(0o600)
    pin_file = maya.write("rules-checker.json", {"command": [str(copy.resolve()), "guard", "check", "--pack", PACK_ID, "--limits", str(limits_file),
                                                           *unchecked_args(limits)],
                                           "definition_digest": DEFINITION_DIGEST})
    from party import Refused  # not at the top: party needs the evidencebook checkout

    try:
        maya.run("profile", "update", "--rules-checker", pin_file)
        verb = "profile update"
    except Refused as error:
        if PINNED_BY_DEAL_PLUGIN not in str(error):
            raise
        maya.run("pin", "--rules-checker", pin_file)
        verb = "pin"
    maya.log(f"rules checker pinned with `{verb}`")  # agent.log: which verb the build took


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
    """Why the rules refused a check (its verdict ``deny``): each failing finding in capsulectl's words (``deal check``
    prints ``words`` on each finding, evidencebook#1241). A failing finding without them is not worded here: the check's
    output is refused instead (nothing is paid either way)."""
    out = [_words(f) for f in _findings(check) if f.get("verdict") == "fail"]
    return list(dict.fromkeys(out)) or ["the Everyday Rules refused it"]


@dataclass
class Held:
    """What the rules said about an order, read from the check's rules block as capsulectl printed it."""
    reasons: list[str] = field(default_factory=list)  # every finding that holds it, in capsulectl's words
    limits: dict = field(default_factory=dict)  # each failing caps finding's (limit, value): "weekly", "per_order"
    over_limit: bool = False  # every finding that holds it is a spending limit: the question shows the limit's figures
    # every figure the reasons and the card compare the price with: her set limits and each failing caps finding's (limit, value)
    compared: tuple[int, ...] = ()
    unchecked_only: bool = False  # no rule failed: it is held only because a rule could not be checked


def _period(finding: dict) -> str:
    fid = str(finding.get("id", ""))
    return fid.rsplit("#", 1)[1] if str(finding.get("check", "")).startswith("caps/") and "#" in fid else ""


def _findings(check: dict) -> list[dict]:
    return (check.get("rules") or {}).get("findings") or []


def _words(finding: dict) -> str:
    """capsulectl's words for ``finding`` (``deal check``'s per-finding ``words``, evidencebook#1241): the one wording of
    a rules finding. Output without them is not a check this demo can show, so it is refused, never worded here."""
    words = finding.get("words")
    if not isinstance(words, str) or not words.strip():
        raise LimitError(UNUSABLE + f"capsulectl gave no words for rule {finding.get('id') or '?'} (its deal check is too old).")
    return words


def _unchecked(finding: dict) -> bool:
    """A rule the checker could not evaluate on this order, which capsulectl pauses on (``rules_not_evaluable``). One the
    ruleset only declares and no check measures (that reason, and no check named) never does (``isDeclaredRule``)."""
    declared = finding.get("reason") == DECLARED and not finding.get("check")
    return finding.get("verdict") == "not_evaluable" and not declared


def _history_alone(check: dict) -> bool:
    """A deny the counterparty's History alone caused, which capsulectl asks about (``pause``) and never refuses
    (``received_history.alone_deny``, evidencebook ``effectiveRulesVerdict``)."""
    rules = check.get("rules") or {}
    return rules.get("verdict") == "deny" and (rules.get("received_history") or {}).get("alone_deny") is True


def read(check: dict, limits: Limits | None) -> Held | None:
    """The rules' hold on a check (``deal check``'s output), or ``None`` when the rules did not hold it. With limits
    set, the check's rules must have been evaluated with each set figure as its period's caps finding's ``limit``; a
    period not set is not checked (:func:`unchecked_args`) and is never read as the person's limit."""
    rules = check.get("rules") or {}
    if not limits:
        return None
    if rules.get("status") != "evaluated":
        raise LimitError(f"your spending limit was not checked: {rules.get('reason') or 'no rules checker answered'}; "
                         "nothing was paid")
    findings = rules.get("findings") or []
    caps = {CAPS_PERIODS[_period(f)]: f for f in findings if _period(f) in CAPS_PERIODS}
    if any(limits.get(p) is not None and (p not in caps or caps[p].get("limit") != limits.get(p)) for p in PERIODS):
        raise LimitError("the rules checker did not apply your spending limit (its caps findings carry another figure); "
                         "nothing was paid")
    # what the check acts on: capsulectl pauses on an escalation, and on a deny the counterparty's History alone
    # caused, which never refuses on its own (it asks); any other deny is refused before this (buyer.open_and_pay)
    history_alone = _history_alone(check)
    if check.get("verdict") != "pause":
        return None
    # any finding that denies refuses the order on its own, whatever its verdict (a check that fails closed can read
    # not_applicable) and whatever the rules verdict: a pause never shows one unless History alone caused the deny
    for f in findings:
        disposition = f.get("disposition")
        if disposition is not None and disposition not in DISPOSITIONS:
            raise LimitError(UNUSABLE + f"rule {f.get('id') or '?'} has an unknown disposition {disposition!r}.")
        if disposition == "deny" and not history_alone:
            raise LimitError(UNUSABLE + f"rule {f.get('id') or '?'} refuses this order, yet the check asked for your OK.")
    if rules.get("verdict") == "deny" and not history_alone:  # a deny is never asked about unless History alone caused it
        raise LimitError(UNUSABLE + "the rules refuse this order, yet the check asked for your OK.")
    unasked = rules.get("verdict") != "escalate" and not history_alone  # no rule asked for her OK
    if unasked and not any(map(_unchecked, findings)):
        return None  # a pause for another reason: the payment question, with the card
    # which findings hold the order is capsule-engine's to say (each finding's disposition, capsule-engine#347), and how
    # each reads is capsulectl's (its words, evidencebook#1241): output without either is refused before the question,
    # so a hold never reads as an ordinary payment and nothing is paid on it
    held: list[dict] = []
    for f in findings:
        failed = f.get("verdict") == "fail"
        if failed and f.get("disposition") is None:  # a failing finding always moved the decision, so it says how
            raise LimitError(UNUSABLE + f"rule {f.get('id') or '?'} has no ask or deny (an older capsule-engine).")
        # with no rule asking, only what could not be checked holds it (Sherlock2 on #904)
        if (failed and not unasked) or _unchecked(f):
            held.append(f)  # an unevaluated one is never dropped and never read as passed (Sherlock2 on #783)
    if not held:
        raise LimitError(UNUSABLE + "the rules held the order but named no rule.")
    # one line per failing sentence (two rules on one check can fail with the same words), and one per finding that could
    # not be checked, even when two say the same: each is a check that was not made (Sherlock2 on #783: its own line)
    failing = list(dict.fromkeys(_words(f) for f in held if f.get("verdict") == "fail"))
    out = Held(reasons=failing + [_words(f) for f in held if f.get("verdict") != "fail"], unchecked_only=not failing)
    for f in held:
        period = CAPS_PERIODS.get(_period(f), "")
        if f.get("verdict") == "fail" and period and limits.get(period) is not None and isinstance(f.get("limit"), int) \
                and isinstance(f.get("value"), int):
            out.limits[period] = (f["limit"], f["value"])
    out.over_limit = bool(out.limits) and len(out.limits) == len(held)
    out.compared = (*(limits.get(p) for p in PERIODS if limits.get(p) is not None),
                    *(figure for pair in out.limits.values() for figure in pair))
    return out
