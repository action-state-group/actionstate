# SPDX-License-Identifier: Apache-2.0
"""The buyer agent says only what a tool line or the person's words give (evidencebook-skills#561).

What a model writes cannot be tested without a model. This tests what can be: :func:`ungrounded`, a check a transcript's
reply must pass (every figure in it appears in a tool line or a person message; no back-reference to an earlier turn
when the conversation holds none), fails on the issue's two sentences and passes on their grounded versions; and the
skill carries the rule, byte-identical in AGENTS.md. Its limits: a figure that appears in a tool line for another
meaning ("200 ordered", "200 held") passes, and a figure combined across lines that equals one a line also holds passes;
the hand run of the buyer window is the check on those."""
from __future__ import annotations

import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
SKILL = ROOT / "skills" / "buy-with-evidence"

#: Words that point at an earlier turn.
EARLIER = re.compile(r"\b(a minute ago|moments? ago|earlier|as before|same (answer|card) as|unchanged from|as I (said|showed))\b", re.I)
FIGURE = re.compile(r"\d[\d,]*(?:\.\d+)?")


def ungrounded(reply: str, tool_lines: list[str], person: list[str], earlier_turns: int = 0) -> list[str]:
    """What in ``reply`` no tool line or person message supports: each figure not found in them, and an earlier-turn
    remark when the conversation holds ``earlier_turns`` = 0 turns before this reply's tool call."""
    given = {f.replace(",", "") for text in tool_lines + person for f in FIGURE.findall(text)}
    found = [f"figure {f}" for f in FIGURE.findall(reply) if f.replace(",", "") not in given]
    if not earlier_turns:
        found += [f"earlier turn: {m.group(0)}" for m in EARLIER.finditer(reply)]
    return found


CONFIRM = ('{"result":"Your statement sent to Aldermoss Badge Works: you received what you paid for.\\nYour receipt for deal '
           'c139be6c now says: payment: met so far; delivery: met so far."}')
SHORT = 'Kestrelwick Badge Works\'s delivery record says 150 of 200 badges were shipped.\nYou ordered 200 badges. If fewer arrived, you can dispute the delivery.'
CARD = "Your own History card, as of your checkpoint at 19:48 CST\n  2 deals · you fell short on none"
PERSON = ["Order 200 more badges", "Only 150 arrived. Dispute the delivery.", "I received all 200."]


def test_the_issues_total_and_comparison_are_caught():
    reply = "That leaves you with 350 badges: 150 from Kestrelwick and 200 from Aldermoss. That's more than the 200 you needed by Friday."
    assert ungrounded(reply, [CONFIRM, SHORT], PERSON, earlier_turns=3) == ["figure 350"]


def test_the_issues_earlier_turn_in_a_new_chat_is_caught():
    reply = "Here it is as of 19:48 CST, unchanged from a minute ago:"
    assert ungrounded(reply, [CARD], ["Show your History card."], earlier_turns=0) == ["earlier turn: unchanged from", "earlier turn: a minute ago"]


def test_grounded_replies_pass():
    assert not ungrounded("Done. Your receipt for deal c139be6c now says payment and delivery are met so far.",
                          [CONFIRM], PERSON, earlier_turns=3)
    assert not ungrounded("Kestrelwick Badge Works's delivery record says 150 of 200 badges were shipped. If fewer arrived, you can dispute the delivery.",
                          [SHORT], PERSON, earlier_turns=1)
    assert not ungrounded("Here is your card as of 19:48 CST: 2 deals, you fell short on none.", [CARD],
                          ["Show your History card."], earlier_turns=0)
    # a remark on an earlier turn is allowed once the conversation holds one
    assert not ungrounded("Same answer as before.", [CARD], [], earlier_turns=2)


def test_the_skill_carries_the_rule_and_agents_md_is_identical():
    text = (SKILL / "SKILL.md").read_text()
    flat = " ".join(text.split())
    for must in ("Say only what a tool line or the person's own words give",
                 "say you cannot see one",
                 "never add, subtract or compare figures from different lines",
                 "Say nothing about an earlier turn",
                 "say the tool's line that gives the dispute option and ask nothing",
                 "never offer to confirm, count or check how many arrived",
                 "call `ard_dispute` only after they ask to dispute",
                 "never what you expect next, and never a judgment of your own",
                 'Never say how many badges are short, missing or still needed ("50 short")',
                 'what the adjudicator "will now" or "will next" do',
                 'or make an offer of your own to order again or to pick another seller',
                 "Never say you have no card of your own",
                 "Never add notes about the demo, its code or its issues"):
        assert must in flat, must
    assert "ask whether they want to dispute" not in flat and "ask only whether to dispute" not in flat
    assert (SKILL / "AGENTS.md").read_bytes() == (SKILL / "SKILL.md").read_bytes()
