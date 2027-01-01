# SPDX-License-Identifier: Apache-2.0
"""The count wording the person reads, defined once (evidencebook-skills#740).

Every ruling about how a count is worded (Sherlock2 on #455, #462, #715 item 3 and PR 739: buzz 0f981e8d, ec98a3d6) is one
edit here. The tools (:mod:`screens`), the Goose prompts (``goose/open-windows.py``), the skills and the docs read these
strings or are pinned to them by ``tests/test_wording.py``; nothing else spells a count phrase out.

The rulings in force:

* a card's counts line, the owner's own included, is the viewer's (``capsule-viewer-words counts``, evidencebook#1783):
  :func:`screens.counts_line`; never "open" for that count, since the History page already uses "open" for an open deal and
  an open dispute;
* a card read about another party keeps the third-party words: "didn't go as agreed", "not final yet";
* a single deal's own line, which is not a count, keeps "still open to dispute";
* the page's "still open" (an open deal) and the Disputes tile's "0 open" stay as they are.

Stdlib only, so the scan test and the docs can import it without the demo's own modules.
"""
from __future__ import annotations

import re

#: The owner's own count of deals whose terms can still be disputed (Sherlock2, buzz 0f981e8d: never "open").
CAN_STILL_BE_DISPUTED = "can still be disputed"
#: The owner's own card while every counted deal can still be disputed (Sherlock2 on #1084, buzz f6ce31a0).
NONE_DECIDED_YET = "none decided yet"
#: The third-party label for the same deals (a card read about another party; Steven's #272 item 4 words around it).
NOT_FINAL_YET = "not final yet"
DIDNT_GO_AS_AGREED = "didn't go as agreed"
EVERY_ONE_WENT_AS_AGREED = "every one went as agreed"
#: The same for a card that counts exactly one deal, as the received card page words it (#828, ops u706).
AND_IT_WENT_AS_AGREED = "and it went as agreed"
#: One deal's own state, not a count (Sherlock2, buzz ec98a3d6: "about one deal's own state, not a count, so they keep open").
DEAL_STILL_OPEN = "still open to dispute"
#: How long a deal can still be disputed on the hosted demo (the window the hosted card's wording names).
DISPUTE_DAYS = 7


#: What a card with sample deals carries beside its counts, in the History page's words (capsule-viewer
#: ``card.sample.of`` / ``card.sample.may``; Sherlock's ruling on evidencebook#2422, H4 and H5): the counts are the signed
#: card's own totals, sample deals labelled, never subtracted. In a chat it stands inside the count's own sentence: an agent
#: that repeats the count drops a sentence of its own (the hand run of evidencebook#2766; #814).
def sample_clause(n: int, of: int, split: bool) -> str:
    """``split``: the page is given how the ``n`` sample deals went (pages.real_counts is not None), so it says how many of
    the ``of`` they are; without it, only that there may be some."""
    if not split:
        return "(this history may include sample data; the signed file does not mark which deals)"
    return f"({n} of these {of} deals {'is' if n == 1 else 'are'} sample data; the signed file does not mark which)"


#: A holder's own card page (the deals page) counts the deals made in this run and keeps the operator's sample deals in
#: a tile of their own (#814, #816), so the owner's chat line does the same, naming who made them.
def sample_deals_not_counted(n: int) -> str:
    return (f"(plus the operator's {n} sample deal{'' if n == 1 else 's'}, not counted here; "
            f"the buyer's page counts {'it' if n == 1 else 'them'}, labelled as sample data)")


def outcomes_not_shown(n: int) -> str:
    return f"Outcome counts not shown: this history includes the operator's {n} sample deal{'' if n == 1 else 's'}"


DISPUTES_NOT_SHOWN = "Dispute counts not shown: this history includes sample deals."


#: Said wherever a History card's dispute count is printed (evidencebook#3792, Steven's ruling; wording key
#: ``disputes.taken_in_only``): a card counts a dispute raised against its holder only if the holder took
#: in its file.
DISPUTES_TAKEN_IN_ONLY = ("A dispute raised against the card's holder is counted only if the holder took in its file, so "
                          "none shown does not mean that none was raised.")


def taken_in_only(*said: object) -> str:
    """:data:`DISPUTES_TAKEN_IN_ONLY` with a leading space where a line in ``said`` counts lost disputes (the shop's lines
    about a buyer's card: "disputes lost 0", "no disputes lost"), else ""."""
    return f" {DISPUTES_TAKEN_IN_ONLY}" if any(re.search(r"\bdisputes? lost\b", str(s)) for s in said) else ""


#: The page's order for the buckets of the disputes a received card counts (history-view.iife.js DISPUTE_OUTCOMES), each
#: with the page's own words (its ``card.disputes.*`` strings, capsule-viewer 0.34.0). "against" and "for" name the
#: holder; without a name the page says "them".
_DISPUTE_BUCKETS = (("against", "{n} ruled against {who}"), ("open", "{n} still open"), ("for", "{n} ruled for {who}"),
                    ("split", "{n} split"), ("no_finding", "{n} no finding"), ("withdrawn", "{n} withdrawn"))


def _is_tally(r: dict, by: dict) -> bool:
    """The page's own check of a received-disputes tally (history-view.iife.js readReceivedDisputes): whole counts, outcome
    buckets and forum buckets each adding up to ``of``, with no bucket the page does not know."""
    def count(x) -> bool:
        return isinstance(x, int) and not isinstance(x, bool) and x >= 0

    keys = [k for k, _ in _DISPUTE_BUCKETS]
    forums = ("auto", "network", "rail", "external")
    bf = r.get("by_forum")
    if not (isinstance(by, dict) and isinstance(bf, dict) and count(r.get("of")) and count(by.get("of")) and count(bf.get("of"))):
        return False
    if set(by) - {"of", *keys} or set(bf) - {"of", *forums}:
        return False
    of = r["of"]
    return (by["of"] == of and bf["of"] == of and all(count(by.get(k)) for k in keys)
            and all(count(bf.get(k)) for k in forums)
            and sum(by[k] for k in keys) == of and sum(bf[k] for k in forums) == of)


def received_disputes(card: dict, name: str | None) -> str:
    """The disputes a received card counts, in the words the History page draws for the same card (#829: page and chat
    never word one card two ways) followed by :data:`DISPUTES_TAKEN_IN_ONLY`, or "" where the page draws no such line: none when ``received.of`` is zero or absent
    (the page's ``disputesLine``), else the total, then only the buckets above zero in the page's order. ``name`` is the
    holder's name by the page's own rule (pages.received_holder_name), or None."""
    ds = card.get("disputes") if isinstance(card, dict) else None
    r = ds.get("received") if isinstance(ds, dict) else None
    if not isinstance(r, dict) or not r.get("of"):
        return ""
    total, by = r["of"], r.get("by_outcome")
    if not _is_tally(r, by):  # the page refuses such a card whole (readReceivedDisputes); the chat states no count of it
        return ""
    parts = [fmt.format(n=f"{by[k]:,}", who=name or "them") for k, fmt in _DISPUTE_BUCKETS if by.get(k, 0) > 0]
    return f"Disputes received from other parties, across all counted deals: {total:,} (" + ", ".join(parts) + f"). {DISPUTES_TAKEN_IN_ONLY}"


#: What the guest run cannot do, in ``open-windows.py --hosted``'s start line (the after-deal message says it after its
#: 7-day window, in a sentence of its own: Sherlock2, buzz ff7a8207). A feature, not a count: a hosted card can count deals that didn't go as agreed with no dispute at all (evidencebook-skills#979).
HOSTED_CANNOT_DISPUTE = "You cannot dispute a deal in the guest run."
#: After a guest's deal with a hosted seller: where it stands, and what this demo cannot show. The deal is the subject
#: (Sherlock2, buzz ec98a3d6).
HOSTED_AFTER_DEAL = ("Your deal is on this seller's card within about a minute. "
                     f"Its record keeps a {DISPUTE_DAYS}-day dispute window, so until then it counts as not final. "
                     f"{HOSTED_CANNOT_DISPUTE} "
                     f"It counts as final after {DISPUTE_DAYS} days; this demo cannot show you that, and the seller may be replaced "
                     "before then. This seller's history is shared by every guest and grows with each deal.")
#: A hosted seller takes this many deals from one buyer key in 24 hours (hosted/hostlimits.py).
HOSTED_DEALS_PER_KEY = 3
#: ``--hosted`` with any other rail (``demo.py run`` and ``goose/open-windows.py``; Sherlock2, buzz 670b45c8).
HOSTED_DOLLARS_ONLY = "--hosted is the guest run: the hosted sellers take US dollars, payment simulated (no --rail other than ucp)"
#: What the hosted card's own note says of its "not final yet" deals (the twin's wording, 2026-11-30).
HOSTED_NOT_FINAL_NOTE = f"\"{NOT_FINAL_YET.capitalize()}\" deals are still inside their {DISPUTE_DAYS}-day dispute window."
def hosted_card_note(n: int | None, own_deal: bool) -> str:
    """What a hosted seller's card line says of the deals it counts, when its totals are shown: they are guests' deals, and
    the demo's ``n`` sample deals are older than the card's window (Sherlock2 on #1056). ``n`` None: another deployment's
    seller, whose history this demo did not make and whose deals it cannot describe: only the not-final note. With the
    totals hidden nothing is said (screens.signed_line)."""
    if not n:
        return HOSTED_NOT_FINAL_NOTE
    who = "yours included, each about a minute after the witness stamps it" if own_deal else "yours included once you have made one"
    return (f"These counts are guests' deals with this demo seller, {who}; the operator's {n} sample deals are older than "
            f"the card's window. {HOSTED_NOT_FINAL_NOTE}")


#: The one instruction every agent gets, in the buyer's and both sellers' first message (``goose/open-windows.py``) and in
#: both skills (``skills/*/SKILL.md`` and ``AGENTS.md``, pinned verbatim by ``tests/test_wording.py``): a skill is plain
#: text and cannot import this module. It names no count phrase, so a ruling changes the tools and this file only.
REPEAT_TOOL_WORDS = ("Say every count a tool gives in the tool's own words, exactly as printed: never reword, shorten or "
                     "paraphrase it, and never swap one of its words for another (above all, never call a count \"open\" in place of the card's own word; "
                     "a word the card prints, such as \"still open\" in a dispute count, is said as printed).")

#: A seller's owner asks for the card, and the card's counts are the one thing its agent says that is not its own
#: sentence: the agents shortened them to fit the sentence and word limits and dropped the sample-deal clause and the
#: dispute counts (evidencebook-skills#925; the 2026-12-05 hand run, RUNBOOK step 7 and Runs 8 and 12). It names no
#: count's word, so it never tells an agent to call one "open" (REPEAT_TOOL_WORDS).
CARD_COUNTS_WORDS = ("When you say a History card's counts, say them whole, exactly as the card prints them: its deal count with "
                     "the plus-sample-deals clause, and every dispute count it prints. They are the card's words, not "
                     "sentences of yours, so they are outside the limit on your sentences and on their words; add no count "
                     "the card does not print. A card's line that says there are no disputes, or shows none, comes with its "
                     "own sentence on which disputes it can show: that sentence is part of the count, so whenever you say "
                     "there are no disputes, in any words, say that sentence whole in the same reply.")

#: A seller's agent quoted a card line inside a sentence of its own ("Your card shows No deals yet ..."; #870,
#: Sherlock2's words).
OWN_SENTENCE = "When you repeat a line a tool printed, give it as its own sentence; never put it inside one of yours."

#: What a delivery record says is what was shipped; both agents retold it as delivered (the hand run of PR 1197).
SAY_SHIPPED = ("What a delivery record says is what was shipped: say shipped, never delivered or arrived; only the buyer "
               "can say what arrived.")

#: Phrasings the rulings retired. ``tests/test_wording.py`` scans every prompt, skill, recipe, doc and source under
#: ``examples/ard`` and ``skills`` and fails on a match. Each is (label, regex).
_NUM = r"(?:\d+|N|one|two|three|none)"
RETIRED = (
    ("a count with 'still open to dispute'", re.compile(rf"\b{_NUM}\s+(?:deals?\s+)?(?:with terms\s+)?(?:still\s+)?open to dispute", re.I)),
    ("'with terms still open'", re.compile(r"with terms still open", re.I)),
    ("a deal count called 'open' on the owner's card", re.compile(rf"(?:fell short on[^\n.]*?|fall short on[^\n.]*?|·)\s*{_NUM}\s+(?:deals?\s+)?(?:still\s+)?open\b(?!\s+(?:deal|dispute))", re.I)),
    ("'open to dispute' for several deals", re.compile(r"\bdeals\s+(?:that are |which are )?(?:still )?open to dispute", re.I)),
    ("'not final yet' on the owner's own card", re.compile(r"\b(?:fell|fall) short\b[^\n.]*\bnot final yet", re.I)),
    ("'still open' for the can-still-be-disputed count", re.compile(r"\bcan still be disputed\b[^\n.]{0,12}\bopen\b", re.I)),
)

#: What each doc must quote from this module, so it fails when a doc drifts (``tests/test_wording.py``): path under
#: ``examples/ard`` -> strings that must appear in it verbatim.
DOC_PINS = {
    "RUNBOOK.md": ("1 not met",),
    "RUNBOOK-DNS.md": (f"not final for {DISPUTE_DAYS} days", NOT_FINAL_YET),
    "hosted/DESIGN.md": (NOT_FINAL_YET, DEAL_STILL_OPEN.capitalize()),
    "hosted/DEPLOY.md": (f"not final for {DISPUTE_DAYS} days", NOT_FINAL_YET),
}

#: What each item a seller's evidence commitment names is, in two lines (what you get; what it shows and does not show),
#: word for word the table of agent-action-capsule spec/bindings/evidence-commitment-words-v0.md (evidencebook#3630),
#: with "the seller" where the table says "the responder", as the table allows.
COMMITMENT_ITEMS = {
    "checkpoints": ("You can ask for signed snapshots of one log, with any outside receipts for them. No records. The seller may refuse.",
                    "Once checked, an answer shows what the log committed to. It does not show what any record says, or that everything was recorded."),
    "history_card/2": ("You can ask for a sample of signed snapshots of one log, with any outside receipts, each after the first with a proof that it extends the one listed before. No record content. The seller may refuse.",
                       "Once checked, it shows the listed snapshots are one history. It does not show what happened in any deal, or that everything was recorded."),
    "standard_history/6": ("You can ask for one History card: counts from one log, over a stated time window, of how its deals turned out and their disputes, the returns the seller made as a buyer, and the deliveries it owed as a seller. No names or items; money appears only as size ranges. The seller may refuse.",
                           "The counts are the seller's own. They are recomputed only by someone given the records behind them. The card does not show what happened in any one deal, or that everything was recorded."),
    "full_history": ("You can ask for every original record of one log, up to the snapshot the answer names. The seller may refuse.",
                     "Once checked against that snapshot, an answer shows what the log held up to it. It does not show that a record is true, or that everything was recorded."),
}
#: Beside a commitment's ``answers_within``, and after a commitment: no page says one is current or valid (evidencebook#3630).
COMMITMENT_PROMISE = "Its own promise. Nothing enforces it."


def commitment_within(duration: str) -> str:
    """A commitment's ``answers_within`` (ISO 8601: days, hours, minutes, seconds) in words; anything else, and a zero time, as written."""
    m = re.fullmatch(r"P(?:(\d+)D)?(?:T(?=\d)(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?", duration)
    parts = [f"{int(n)} {unit}{'' if int(n) == 1 else 's'}"
             for n, unit in zip(m.groups() if m else (), ("day", "hour", "minute", "second")) if n and int(n)]
    return " and ".join([", ".join(parts[:-1]), parts[-1]] if len(parts) > 1 else parts) or duration


def commitment_signed(issued_at: str) -> str:
    return f"Signed on {issued_at[:10]}. No newer one was found here."


def commitment_items(names: list[str]) -> str:
    """One line per item a commitment names, with its two lines of plain words."""
    return "".join(f"\n- {n}: {' '.join(COMMITMENT_ITEMS.get(n, ('No plain description of this item.',)))}" for n in names)
