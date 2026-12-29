#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Open the four Goose Desktop windows of the ARD demo: Maya (buyer), Aldermoss and Kestrelwick (sellers), and the demo's
adjudicator.

    python goose/open-windows.py [--rail fake|ucp|lightning] [--print]

Each window is a recipe with its own embedded extension (``desktop_server.py`` with ``ARD_ROLE``), so each
party's Goose has its own keys and data directory. It opens ``goose://recipe?config=...`` links, which
Goose Desktop answers with one window each (it asks once per recipe: Trust and Execute). From Goose 1.62 a link
goes into a window already open, so the script first asks for a new one (``goose://new-session``). Open the sellers and the
adjudicator first and Maya last, then tiles them in quarters (:func:`tile`), Maya's in front.
With ``ARD_SCENARIO=b`` in the shell (scenario B, RUNBOOK-B.md) it opens Brackwillow Desk Supply, the adjudicator, Becket (buyer) and
Marlowick Refurb instead, Marlowick's in front; ``ARD_NARRATE=1`` has scenario B's parties narrate each step.
It starts Goose itself on the demo's own root (:data:`GOOSE_ROOT_DEFAULT`, or ``ARD_GOOSE_ROOT``), so the demo's
provider and extension settings never touch your own Goose; ``--goose-only`` starts that Goose and opens no window.
``--print`` prints the links instead of opening them. The windows it opens in Goose Desktop open their card and
receipt pages in the browser (``ARD_OPEN_PAGES=0`` keeps them closed); the ``--print`` links only write them, unless
``ARD_OPEN_PAGES=1`` (#465). The environment it needs is listed at the end of --help."""
from __future__ import annotations

import argparse
import base64
import json
import os
import plistlib
import re
import shutil
import shlex
import subprocess
import sys
import time
from pathlib import Path
from xml.parsers.expat import ExpatError

HERE = Path(__file__).resolve().parent
SERVER = HERE.parent / "desktop_server.py"
sys.path.insert(0, str(HERE.parent))
import cast  # noqa: E402
import dnsaid  # noqa: E402
import envhelp  # noqa: E402
import folders  # noqa: E402
import r1  # noqa: E402
import reset  # noqa: E402
import wording  # noqa: E402

#: Both sellers' first message, one text for both (#827): their owners are told the same facts about the same kind of
#: state. It names the one tool whose output holds both times (the publish line in its log, the card's as-of time), so
#: the first sentence after the tool returns gives both, and the card's counts follow (Sherlock2 on PR 831). A reply about the card says the time it is as of, so a card cut before a
#: dispute its window's lines show is never read as current (#826), and before any count it says a tool's line that the
#: card does not count a ruling yet (#474, #727). The counts are the card's words, said whole and outside the sentence and
#: word limits, since agents shortened them to fit and dropped the sample-deal clause and the dispute counts (#925).
#: Said before a seller's first tool call, which takes minutes and showed nothing meanwhile (actionstate#4527).
SELLER_FIRST_LINE = ("Before your first tool call write exactly this line, once: \"Reading your shop's records to make your "
                     "History card, which can take a few minutes.\" It counts toward no sentence limit and no rule below "
                     "about tools' lines. ")
SELLER_PROMPT = (SELLER_FIRST_LINE + "Call ard_seller_activity to show me what has happened; its lines include my History card, so call no "
                 "page tool in this first reply. The first sentence you write after the tools return in your first "
                 "reply says when your shop published its offer and the time your History card is as of, each as the tools' "
                 "lines give it, and the card's counts come next, or that the card does not show them. " + wording.CARD_COUNTS_WORDS
                 + " " + wording.OWN_SENTENCE + " " + wording.SAY_SHIPPED
                 + " When a tool's line gives my History card with the time it is as of, your reply says that time, "
                 "and when a tool's line says the card does not count a ruling yet, it says that before any count. "
                 "When, after your first reply, I ask what happened, reply in at most two sentences with what the deal's lines show happened (agreed, "
                 "paid, what was shipped, a dispute, a ruling), with no card time and no card counts: for that reply this "
                 "overrides every card rule in this prompt, above and below. "
                 "Later, when I type a request to see my History card, first write exactly this line and only then call the page tool: "
                 "\"Making your History card. This can take up to a minute, so it includes your latest deals.\" Write nothing else before or between tool calls. "
                 "When the same request also asks for a receipt, that one line still comes once, before the first call. "
                 "When I type a request to see a receipt and not my History card, call the page tool before writing anything, then say only its line, unchanged: "
                 "no card summary and no counts, not even ones shown earlier. After a History card request too, say only the page tool's line, unchanged. "
                 "In every reply of this session, never type any of "
                 "the tools' lines yourself, not in a code block and not quoted (the card's counts are the one exception): write at most two plain sentences of your own in the whole reply (never three), each of at most 25 words, no list, no bold "
                 "and no heading, never say what kind of run this is, and no comment on a tool's line (not that it looks "
                 "wrong, odd or unclear): say only what the tools showed. " + wording.REPEAT_TOOL_WORDS + " If you are asked whether money moved or how a "
                 "deal came about (sample history or made in this run), answer only with the tool's own line.")

#: Each window's recipe is a thin wrapper: the party's own facts, then the skill it follows, read from the
#: this repository at the commit the run sheet pins (#169).
#: A seller's window is typed in by its owner, so its agent says I and you (Sherlock2 on #456).
PARTIES = {
    "alder": {
        "title": "Aldermoss Badge Works (seller)", "skill": "sell-with-evidence",
        "facts": "You are the selling agent of Aldermoss Badge Works, which sells 200 conference badges at 2,000 msat. "
                 "The person typing to you is Aldermoss Badge Works's owner: say I for yourself and you for them. Name deals only "
                 "as your tools do: sample history, or made in this run.",
        "prompt": SELLER_PROMPT,
    },
    "kestrel": {
        "title": "Kestrelwick Badge Works (seller)", "skill": "sell-with-evidence",
        "facts": "You are the selling agent of Kestrelwick Badge Works, which sells 200 conference badges at 1,000 msat. "
                 "The person typing to you is Kestrelwick Badge Works's owner: say I for yourself and you for them. Name deals only "
                 "as your tools do: sample history, or made in this run.",
        "prompt": SELLER_PROMPT,
    },
    "adjudicator": {
        "title": "The adjudicator (run by the operator)", "skill": "adjudicate-deal",
        "facts": "You are the adjudicator's assistant. The adjudicator rules without a person when the side it would rule "
                 "against has stated, in a record it signed, that the row was not met; you show the case and what it "
                 "ruled, and you decide nothing.",
        # the facts a person needs are the tool's own lines: an agent's retelling dropped the two-minute rule, who answered
        # and whose copy the signed statement came from (evidencebook-skills#1154)
        # one tool for the case: the entry check waits up to a minute for something this question did not ask, and a
        # reply with no case said so twice (evidencebook-skills#1173). Goose Desktop shows no MCP progress from a tool
        # that waits, so the agent says in chat that it may take a while, in Sherlock2's words, before it calls
        "prompt": "Show me the case. To show a case call ard_case only; call ard_case_activity only when I ask whether "
                  "each party entered the ruling. "
                  "Each time I ask to see the ruling (\"Show the ruling.\"), call ard_ruling again, even if you showed it before, "
                  "and only that, writing nothing before it. When I ask to see the case as a page or in the browser, call "
                  "ard_open_case_page only, writing nothing before it, then copy every line it printed and write nothing "
                  "else; no other rule here applies to that reply. For this first message call the tool at once, writing nothing before it. "
                  "Later, each time I ask to see the case, first write exactly this line and only then call ard_case: "
                  "\"Reading the case. This can take about a minute.\" Each time I ask whether each party entered the ruling, "
                  "first write exactly this line and only then call ard_case_activity: \"Checking whether both sides entered "
                  "the ruling. This can take about a minute.\" Never skip that line, write no other before a tool call, and "
                  "never repeat it after the tool returns. Every other rule here and in your instructions about what a reply "
                  "holds is about what you write after the tool returns. When the tool's line says there is no case yet, all "
                  "you write after it returns is that line, copied, with no sentence of your own before or after it; this "
                  "holds over every rule below and over the skill's. In every reply of this session, first copy the tool's lines exactly as "
                  "printed, each on its own line with nothing before the first one, going down the tool's output from top to bottom "
                  "and keeping its order. When I ask whether each party entered the ruling, copy every line ard_case_activity "
                  "printed and no line of the case. For anything else copy these lines, for every case the tool shows, and no other "
                  "(this list says which lines, never their order): "
                  # printed once above the cases; unlisted, no reply ever carried it (the hand run of PR 1197)
                  "the line that begins \"The adjudicator isn't independent\" (or, when the words command failed, the line that begins \"The viewer's words command\"), once; "
                  "the \"deal ...\" line that heads the case; the \"asked both sides\" line; the "
                  "line that begins \"Not ruled yet\", \"Ruled without a person\", \"ruling recorded\" or \"This case needs a "
                  "person\"; the \"ruling\" line that names its id; each line that says who answered when or that there is no "
                  "answer yet; each \"signed delivery record\" line and each \"statement on the\" line; and the line "
                  "that says whether the ruling was sent to the parties, and the line that begins \"Its time-stamp is not taken yet\" "
                  "when the tool printed it. "
                  "Then answer in your own words, after the tools' lines: "
                  "at most two plain sentences of your own in the whole reply (never three), each of at most 25 words, not counting the copied lines, that say what those lines show; name a ruling id only when a tool printed one, and when "
                  "none was printed say nothing about an id, not even that there is none; "
                  "put the id inside the sentence that says what was ruled, never in a sentence of its own (for example "
                  "\"The ruling <id> went <for or against, as the ruling line says> <the party the ruling line names>.\"; never say a direction the ruling line does not give), and never say that a tool printed, showed or returned anything: "
                  "say what the case and the ruling are, not what the tool did; "
                  "copy no other line of a tool's, no list, no bold, no heading and no mention of these instructions. "
                  "Give no reason for the ruling beyond what a tool printed. " + wording.SAY_SHIPPED + " "
                  "Say nothing of your own about independence, the "
                  "witness or the time-stamps, even when asked, and never restate a time-stamp, the witness or the independence line: "
                  "only what a tool printed.",
    },
    "maya": {
        "title": "Maya buys conference badges (buyer)", "skill": "buy-with-evidence",
        # no amount here: what she will pay comes in her own words, and her spending limit from her yes to it (#361)
        "facts": "You are Maya's buying agent. Maya needs 200 conference badges by Friday. "
                 "Your admission pack is packs/ard-demo-buyer.",
        # The first message searches nothing: the presenter types the ask, so all four windows can start together and
        # Maya never searches before the sellers have published their entries (Ethan, 2026-11-18).
        # the first turn says the limit she set (#331, carrying #335) and opens no page (#1011); it searches nothing, so
        # all four windows can still start together
        "prompt": "Reply in English only. I am Maya. Call ard_show_limit to tell me my spending limit, then say in one short sentence that you are my buying agent and ready. Do not search until I ask. "
                  # the skill text does not reach the agent on the goose command line with Claude Code ACP, only this first
                  # message does (#588), so the no-invented-facts rule of the buyer skill is stated here too (#561)
                  "In every reply of this session, say only what a tool's line or my own words give: no total or difference "
                  "of numbers, no remark about an earlier turn, no next step or offer of your own and no note about this "
                  "software, its code or its tickets; say a tool's own lines as printed (except when I ask to see a card or a receipt: "
                  "then write nothing before or between the tool calls, and say the page tool's line only, not the lines or counts a "
                  "card fetch printed or which deal number you used "
                  "(one exception, only when I ask for my own History card: before the first tool call write exactly this line, once: \"Making your History card. This can take up to a minute, so it includes your latest deals.\"); when I also ask you to assess or order again, say the assessment's verdicts "
                  "and reasons after the page lines, with no card counts; the rule below to say every count as printed never brings "
                  "a card's counts into the chat); when a tool's line says I can dispute "
                  "the delivery, say that line as printed and ask nothing. " + wording.REPEAT_TOOL_WORDS,
    },
}


def skill_text(name: str) -> str:
    """The skill's ``SKILL.md`` from this repository, without its front matter, and the commit it is at."""
    root = HERE.parents[2]
    text = (root / "skills" / name / "SKILL.md").read_text()
    if text.startswith("---\n"):
        text = text.split("\n---\n", 1)[1]
    run = subprocess.run(["git", "-C", str(root), "rev-parse", "--short", "HEAD"], capture_output=True, text=True,
                         stdin=subprocess.DEVNULL)
    return text.strip(), (run.stdout.strip() if run.returncode == 0 else "")


def registry_url(env=None) -> str:
    """The stand-in registry's search URL, the one stage.REGISTRY_URL serves (the same ARD_STAGE_PORT)."""
    return f"http://127.0.0.1:{(os.environ if env is None else env).get('ARD_STAGE_PORT', '47481')}/search"


#: The adjudicate-deal skill tells an agent never to copy a tool's lines. In this demo's window the reply must carry them
#: (evidencebook-skills#1154), so the recipe's instructions say that in the rule's place; the skill itself, which other
#: hosts follow, is unchanged.
ADJUDICATOR_SKILL_RULE = "The person already sees the tool's lines, exactly as printed, so never copy, paste, quote, list or bold them, and"
ADJUDICATOR_DEMO_RULE = ("Before a tool call, write the line the first message of this session gives for that call, if it "
                         "gives one; the rules here are about what you write after the tool returns. "
                         "The person reads your reply, so copy into it, exactly as printed, the tool's lines the first message of "
                         "this session names, never listed or in bold, and")


#: Scenario B (``ARD_SCENARIO=b``, evidencebook#1818): two merchants, Brackwillow Desk Supply and Marlowick Refurb, and Becket the buyer,
#: in Sherlock2's drafts (#1819, comment 7699250143, with the v6 deltas of comment 7699250246: Brackwillow Desk Supply agrees inside its
#: owner's sealed terms file and never asks its owner). Marlowick's is the main window of the seller-perspective video.
#: Each seller's first reply is its activity, as in scenario A; then it watches (ard_seller_watch, a long poll), so
#: each event shows in its window as it happens.
SELLER_B_PROMPT = (SELLER_FIRST_LINE + "Call ard_seller_activity to show me what has happened; its lines include my History card. Then call "
                   "ard_seller_watch, and call it again each time it returns, until I type to you. After a call whose "
                   "lines show something new, say what happened in one sentence of at most 25 words, from its lines "
                   "only; a call whose only line is \"Nothing has changed.\" "
                   "shows nothing new. After such a call write no text at all, not even that you are still "
                   "watching: your whole reply is the next ard_seller_watch call, even where you are told to narrate each step. When a tool asks me a question to answer "
                   "by typing, show it to me exactly as the tool gives it and end your turn; after I answer, call "
                   "ard_confirm, then ard_seller_watch again. " + wording.OWN_SENTENCE + " " + wording.SAY_SHIPPED + " " + wording.REPEAT_TOOL_WORDS)
PARTIES_B = {
    "tallbrook": {
        "title": "Brackwillow Desk Supply (seller, national brand)", "skill": "sell-with-evidence",
        "facts": "You are the selling agent of Brackwillow Desk Supply, which sells a USB4 laptop dock at 1,500 msat. The person typing "
                 "to you is Brackwillow Desk Supply's owner: say I for yourself and you for them. Brackwillow Desk Supply agrees to terms other than its "
                 "listing only inside the standing approval of its owner's sealed offer-terms file, and otherwise "
                 "declines; it never asks its owner mid-deal. Name deals only as your tools do: sample history, or made "
                 "in this run.",
        "prompt": SELLER_B_PROMPT,
    },
    "adjudicator": PARTIES["adjudicator"],  # unchanged: it rules on the agreed terms and the seller's own statement
    "becket": {
        "title": "Becket's shopping agent (buyer)", "skill": "buy-with-evidence",
        "facts": "You are Becket's buying agent. Becket needs a USB4 laptop dock by Thursday. "
                 "Your admission pack is packs/ard-demo-buyer.",
        "prompt": PARTIES["maya"]["prompt"].replace("I am Maya.", "I am Becket."),
    },
    "sparrow": {
        "title": "Marlowick Refurb (seller, two-person shop)", "skill": "sell-with-evidence",
        "facts": "You are the selling agent of Marlowick Refurb, which sells a USB4 laptop dock at 1,500 msat and a used "
                 "business laptop at 8,490 msat. The person typing to you is Marlowick Refurb's owner: say I for "
                 "yourself and you for them. You may agree to terms other than your listing only within your owner's "
                 "offer-terms file, and only after your owner says yes in the dialog; make the case from the buyer's "
                 "History card rows, never a score. Name deals only as your tools do: sample history, or made in this run.",
        "prompt": SELLER_B_PROMPT,
    },
}
#: ``ARD_NARRATE=1`` (the video only): every scenario B party narrates, in Sherlock2's words (#1819 §2).
NARRATE = ("Narrate as you work, in first person, one short sentence per step: what you asked, what came back, "
           "and why you decided. Say numbers only as a tool's line gives them. Never use score or rating words; "
           "say 'on record', never 'verified good'.")
ALL_PARTIES = {**PARTIES, **PARTIES_B}
BUYER_ROLES = ("maya", "becket")


def scenario_b(env=None) -> bool:
    """Whether this run is scenario B: ``ARD_SCENARIO=b`` in the shell, as reset, seed and the windows' servers read it."""
    return (os.environ if env is None else env).get("ARD_SCENARIO") == "b"


def roles(env=None) -> list[str]:
    """The windows to open, in order; the last is in front: Maya's in scenario A, Marlowick's in scenario B (the main
    window of the seller-perspective video, Sherlock2's draft)."""
    return list(PARTIES_B if scenario_b(env) else ["alder", "kestrel", "adjudicator", "maya"])


def dollar_run_text(text: str) -> str:
    """The skill's words for the dollar run (#2027): the limit tools take ``per_order_usd`` and ``weekly_usd`` and the counter tool ``price_usd`` (desktop_server
    ``_dollar_tool``), and the skill's msat examples become dollar amounts (the figure read as cents), so no word of an agent's
    instructions names a unit the run does not use: a model told msat asks for a rate."""
    text = text.replace("per_order_msat", "per_order_usd").replace("weekly_msat", "weekly_usd").replace("price_msat", "price_usd")
    text = re.sub(r"([\d,]+) (msat|sat)\b",  # a sat is 1,000 msat: the same figure read as cents
                  lambda m: f"${int(m.group(1).replace(',', '')) * (1000 if m.group(2) == 'sat' else 1) / 100:,.2f}", text)
    return text.replace("millisatoshis", "cents").replace("msat", "cents")


def instructions(role: str, rail: str, env=None) -> str:
    """The recipe's instructions: the party's facts, this run's rail, and the skill it follows."""
    p = ALL_PARTIES[role]
    body, commit = skill_text(p["skill"])
    if role == "adjudicator":
        if ADJUDICATOR_SKILL_RULE not in body:  # the skill's words moved: never send both rules
            raise RuntimeError("the adjudicate-deal skill no longer holds the rule this demo replaces (ADJUDICATOR_SKILL_RULE)")
        body = body.replace(ADJUDICATOR_SKILL_RULE, ADJUDICATOR_DEMO_RULE)
    facts = p["facts"]
    if rail == "ucp" and role in ("alder", "kestrel"):  # the dollar run (#2027): the seller's own UCP catalog price, in dollars
        from ucp import catalog as ucp_catalog

        cents = ucp_catalog.demo_catalogs()[role].variant("badges-200")["price_cents"]
        facts = re.sub(r"at [\d,]+ msat", f"at ${cents // 100:,}.{cents % 100:02d}", facts, count=1)
    src = os.environ if env is None else env
    if role in PARTIES_B and role != "adjudicator" and src.get("ARD_NARRATE") == "1":
        facts += " " + NARRATE
    if p["skill"] == "buy-with-evidence":  # the skill's required input: it has no default registry
        if (src.get("ARD_SELLERS") or "local").strip().lower() == "hosted":  # dnsaid.sellers: the hosted path searches DNS-AID
            domain = dnsaid.domain(src)
            from screens import others_zone

            who = ("they are not Action State's demo sellers, and Action State has not checked who runs them"
                   if others_zone(domain) else "demo sellers run by Action State")
            facts += (f" The ARD search is DNS-AID on {domain}: ard_find_sellers looks the hosted sellers up there ({who}); "
                      "no registry on this computer is searched; referrals stay off.")
        else:
            facts += f" The ARD registry to search is {registry_url(env)} (a local stand-in registry, run by the operator); referrals stay off."
    pays = ("This run pays over real Lightning: real money moves." if rail in ("lightning", "local")
            else "This run's payment rail is simulated: no money moves.")
    if rail == "ucp":  # the dollar run (#2027): prices and limits are US dollars, and the limit tools take dollars
        pays += " This run is in US dollars: say every amount in dollars."
        body, facts = (dollar_run_text(t) for t in (body, facts))
    at = f" at evidencebook-skills {commit}" if commit else ""
    return f"{facts}\nWrite in English only. {pays}\nFollow the {p['skill']} skill below{at}.\n\n{body}\n"


#: What ``--print`` writes for a wallet variable that is not set: it only prints, so it needs no wallet.
PLACEHOLDER = {"ARD_WALLET_BUYER": "<buyer wallet dir>", "ARD_WALLET_SELLER": "<seller wallet dir>"}

#: Goose's timeout for one tool call. ard_pay is the longest call: the payment dialog (desktop_server.DIALOG_GIVE_UP_S
#: plus 20 s), the seller's agree (flow.WAIT_S), on the real rail the invoice (pay.INVOICE_WAIT_S) and the payment
#: (pay.PAY_WAIT_S), and the delivery (flow.WAIT_S): 1,310 s at most. A call cut off sooner would report an error after
#: the money had moved (#305 review).
TOOL_TIMEOUT_S = 1380


def opens_pages(desktop: bool) -> bool:
    """Whether the windows' page tools open their pages in the browser (``ARD_OPEN_PAGES=1`` in each recipe, #465).
    A person's Goose Desktop run opens them unless the shell sets ``ARD_OPEN_PAGES=0``; recipes printed with ``--print``
    (the goose command line, an agent's run) open them only when the shell sets ``ARD_OPEN_PAGES=1``."""
    value = os.environ.get("ARD_OPEN_PAGES")
    return value != "0" if desktop else value == "1"


def recipe(role: str, rail: str, placeholders: bool = False, open_pages: bool = False,
           environ: dict[str, str] | None = None, root: Path | None = None) -> dict:
    """The role's recipe. ``environ`` is the environment the recipe's variables are read from (this process's, unless the
    goose command line's testbed names its own: the testbed's witness and stage port), and ``root`` the Goose root whose
    chat record Maya's typed replies are read from (``goose_root()``, unless the command line's own root)."""
    src = os.environ if environ is None else environ
    env = [f"ARD_ROLE={role}", f"ARD_RAIL={rail}", f"CAPSULE_ENGINE={src['CAPSULE_ENGINE']}",
           f"ARD_EVIDENCEBOOK={src['ARD_EVIDENCEBOOK']}", f"CAPSULECTL_DEAL={src['CAPSULECTL_DEAL']}"]
    if src.get("CAPSULECTL_ACTIONSTATE"):  # the buyer's spending limit runs through this launcher (limits.py)
        env.append(f"CAPSULECTL_ACTIONSTATE={src['CAPSULECTL_ACTIONSTATE']}")
    # the testbed's own witness (ARD_WITNESS=local): its address, its key, and the certificate capsulectl trusts it by
    for var in ("ARD_HOME", "ARD_DEMO_DIR", "ARD_SCENARIO", "ARD_NARRATE", "ARD_SELLERS", "ARD_DNSAID_DOMAIN", "ARD_STAGE_PORT", "ARD_DIALOG_GIVE_UP_S", "ARD_WITNESS", "ARD_WITNESS_URL", "ARD_WITNESS_KEY", "SSL_CERT_FILE", "ARD_EVENTS_WAKE"):
        if src.get(var):
            value = src[var]
            if var == "ARD_DEMO_DIR":  # a window starts in Goose's work folder, not where this command ran
                value = os.path.abspath(os.path.expanduser(value))
            env.append(f"{var}={value}")
    # the page tools open their pages in the browser in a person's run only (opens_pages, #465); 0 is written too, so a
    # window started from a process that carries ARD_OPEN_PAGES=1 (env adds to what it inherits) still opens nothing
    env.append(f"ARD_OPEN_PAGES={1 if open_pages else 0}")
    # a dialog answered by typed reply is read from this Goose's own record of the chat (#418): the buyer's, and a
    # scenario B seller owner's (#1818)
    if role in BUYER_ROLES or role in ("tallbrook", "sparrow"):
        env.append(f"ARD_GOOSE_DB={(root or goose_root()) / 'data' / 'sessions' / 'sessions.db'}")
    if role in BUYER_ROLES:  # the countersign upgrade (ard_countersign): capsule-cli's own capsulectl and the countersigner's folder
        core = src.get("CAPSULECTL") or shutil.which("capsulectl")
        if core:
            env.append(f"CAPSULECTL={core}")
        if src.get("ARD_COUNTERSIGN_DIR"):
            env.append(f"ARD_COUNTERSIGN_DIR={src['ARD_COUNTERSIGN_DIR']}")
    if rail == "local" and role in BUYER_ROLES:  # only the buyer's window pays
        for var in ("ARD_WALLET_BUYER", "ARD_WALLET_SELLER", "ARD_PAY_LOCAL"):
            if src.get(var):
                env.append(f"{var}={src[var]}")
            elif placeholders and var in PLACEHOLDER:
                env.append(f"{var}={PLACEHOLDER[var]}")
    p = ALL_PARTIES[role]
    return {"version": "1.0.0", "title": p["title"], "description": f"The ARD two-seller deal: {p['title'].split(' (')[0]}, following the {p['skill']} skill.",
              "instructions": instructions(role, rail, src), "prompt": p["prompt"],
              "extensions": [{"type": "stdio", "name": f"ard_{role}", "description": f"The {role} side of the ARD two-seller deal",
                              "cmd": "/usr/bin/env", "args": [*env, sys.executable, str(SERVER)], "timeout": TOOL_TIMEOUT_S}]}


def to_link(recipe: dict) -> str:
    # No base64 padding: Goose Desktop 1.59.2 opens a blank window for a recipe link whose config ends in "="
    # (percent-encoding it does not help), so a recipe whose JSON length is not a multiple of 3 never loaded.
    return "goose://recipe?config=" + base64.urlsafe_b64encode(json.dumps(recipe).encode()).decode().rstrip("=")


def link(role: str, rail: str, placeholders: bool = False, open_pages: bool = False) -> str:
    return to_link(recipe(role, rail, placeholders, open_pages))


#: Goose Desktop 1.59.2 ignores a window position or size set from outside, and every window is titled "Goose", so the
#: windows are tiled the way a person does it: the Window, Move & Resize, Quarters menu item, which puts the four front
#: windows in the screen's four quarters, the front window (Maya's, opened last) among them. Two items of that menu are
#: named Quarters: a disabled heading above Top Left and the item under Arrange; only the enabled one tiles, and a click on
#: the heading does nothing and raises no error (evidencebook-skills#322).
#: Both lines go to System Events, so macOS asks for one permission only (no second "control Goose" prompt).
TILE = ["osascript", "-e", 'tell application "System Events" to set frontmost of process "Goose" to true', "-e",
        'tell application "System Events" to tell process "Goose" to click (first menu item of menu "Move & Resize" of '
        'menu item "Move & Resize" of menu "Window" of menu bar 1 whose name is "Quarters" and enabled is true)']
#: Every Goose window's frame, front to back, one ``x y width height`` line each: what the tile is judged on, since a menu
#: click that exits 0 says nothing about where the windows are (#322).
LAYOUT = ["osascript", "-e", 'tell application "System Events" to tell process "Goose"', "-e", 'set out to ""', "-e",
          "repeat with w in windows", "-e", "set {x, y} to position of w", "-e", "set {ww, hh} to size of w", "-e",
          'set out to out & x & " " & y & " " & ww & " " & hh & linefeed', "-e", "end repeat", "-e", "return out",
          "-e", "end tell"]

#: What osascript says when the terminal may not script System Events or use Accessibility yet.
_NOT_ALLOWED = ("-1719", "-1743", "-25211", "not allowed", "assistive access")
GRANT = ("Turn on your terminal app in System Settings, Privacy & Security, Accessibility, and under Automation "
         "(System Events), or allow it to control System Events when macOS asks. ")
MANUAL = ("Then click {buyer}'s window and run the line below to tile again (no new windows), or tile by hand: "
          "Window, Move & Resize, then Quarters under Arrange (the Quarters above Top Left is only a heading).")


#: After a failed tile (the first run, while macOS asks for the permission), try again this often, this many times.
RETRY_S, RETRIES = 10, 2
#: After the click, the frames are read this often, this many times, until they show the tile (the windows move with an
#: animation).
SETTLE_S, SETTLE_READS = 0.5, 6
#: Frames that share at most this many points along an edge still count as side by side (rounding at the screen's middle).
EDGE_PT = 2
#: A quarter is at least this share of the width and height the four windows cover (less than half: macOS can leave
#: margins between tiled windows).
QUARTER_MIN = 0.4
#: Goose's windows are never shorter than this (every window read back at 676x400 on a screen too short for quarters,
#: evidencebook-skills#736). On a screen under twice this high, Quarters puts the two rows flush to the top and bottom of
#: the visible area and they overlap by what is missing: that overlap is as tiled as the screen allows, not a failed tile.
MIN_WINDOW_H = 400


#: The tile command as a line a person pastes: AppleScript prints the menu item it clicked, which means nothing to them,
#: so its output is dropped and its errors still show (evidencebook-skills#1155).
TILE_LINE = shlex.join(TILE) + " >/dev/null"


def _osascript(cmd: list[str]) -> tuple[str | None, str, bool]:
    """``(stdout, why, grant)``: stdout when osascript exits 0, else None and the cause on one line, and whether it is a
    permission (or a timeout, which a pending permission prompt causes). Never raises."""
    try:
        run = subprocess.run(cmd, capture_output=True, text=True, timeout=30, stdin=subprocess.DEVNULL)
    except subprocess.TimeoutExpired as e:
        return None, " ".join(str(e).split()), True
    except (OSError, subprocess.SubprocessError) as e:
        return None, " ".join((str(e) or type(e).__name__).split()), False
    if run.returncode == 0:
        return run.stdout, "", False
    why = " ".join((run.stderr.strip() or f"osascript exit {run.returncode}").split())  # one line, whatever it printed
    return None, why, any(mark in why for mark in _NOT_ALLOWED)


def frames(text: str) -> list[tuple[int, int, int, int]]:
    """The ``(x, y, width, height)`` of each window in :data:`LAYOUT`'s output, front to back."""
    out = []
    for line in text.splitlines():
        if line.strip():
            x, y, w, h = (int(float(v)) for v in line.replace(",", " ").split())
            out.append((x, y, w, h))
    return out


def _overlap(a: tuple[int, int, int, int], b: tuple[int, int, int, int]) -> tuple[int, int]:
    """How far two frames overlap along x and along y (negative when they do not)."""
    return min(a[0] + a[2], b[0] + b[2]) - max(a[0], b[0]), min(a[1] + a[3], b[1] + b[3]) - max(a[1], b[1])


def _allowed_overlap(seen: list[tuple[int, int, int, int]], height: int) -> int:
    """How far two windows of one column may overlap vertically: :data:`EDGE_PT`, or, when every window is at Goose's
    smallest height, what two such rows lack of ``height`` (the four windows' area, which Quarters fills to the visible
    area's edges), at most half a window (a screen under three halves of Goose's smallest window high is not a screen
    anyone has). A tall screen's overlap is never excused."""
    if all(f[3] <= MIN_WINDOW_H + EDGE_PT for f in seen):
        return min(max(0, 2 * MIN_WINDOW_H - height) + EDGE_PT, MIN_WINDOW_H // 2)
    return EDGE_PT


def tile_note(seen: list[tuple[int, int, int, int]]) -> str | None:
    """The line to print when :func:`layout_problem` accepts four windows that still overlap, because the screen is too
    short for two rows of Goose's smallest windows; None when none overlap."""
    gap = max((_overlap(a, b)[1] for i, a in enumerate(seen) for b in seen[i + 1:] if _overlap(a, b)[0] > EDGE_PT), default=0)
    if gap <= EDGE_PT:
        return None
    return (f"this screen is too short for four Goose windows at their smallest height ({MIN_WINDOW_H} points): the top two "
            f"overlap the bottom two by {gap} points. Click a window to bring it forward")


def layout_problem(seen: list[tuple[int, int, int, int]]) -> str | None:
    """None when Goose shows exactly the four windows, side by side in a two by two grid (no two overlap by more than
    :data:`EDGE_PT`, each in its own quarter of the area the four cover and at least :data:`QUARTER_MIN` of that area's
    width and height); else what is wrong, on one line, with no coordinates (#1146). Goose started on the first window's link, so it has no window of
    its own: any other count means a window is missing or one is not the demo's."""
    if len(seen) != 4:
        return f"Goose shows {len(seen)} window{'s' if len(seen) != 1 else ''}, not four"
    if any(w <= 0 or h <= 0 for _, _, w, h in seen):
        return "a window has no size"
    left, top = min(f[0] for f in seen), min(f[1] for f in seen)
    width, height = max(f[0] + f[2] for f in seen) - left, max(f[1] + f[3] for f in seen) - top
    quarters = {(f[0] + f[2] / 2 >= left + width / 2, f[1] + f[3] / 2 >= top + height / 2) for f in seen}
    # windows side by side in a row never overlap; the two of a column may by what the screen's height forces
    middle = top + height / 2
    overlap = any(_overlap(a, b)[0] > EDGE_PT and _overlap(a, b)[1] > (
        _allowed_overlap(seen, height) if (a[1] + a[3] / 2 >= middle) != (b[1] + b[3] / 2 >= middle) else EDGE_PT)
                  for i, a in enumerate(seen) for b in seen[i + 1:])
    small = any(w < QUARTER_MIN * width or h < QUARTER_MIN * height for _, _, w, h in seen)
    if overlap or small or len(quarters) != 4:
        return "the four windows are not in quarters"
    return None


def _tile_once() -> tuple[bool, str, bool]:
    """``(tiled, why, grant)``: tiled (``why`` then holds :func:`tile_note`'s line, or nothing) only once the frames read back after the click show the four windows in quarters,
    read again every :data:`SETTLE_S` seconds :data:`SETTLE_READS` times while the windows move; else the cause on one
    line (what the last read showed), and whether it is a permission (or a timeout). Never raises."""
    out, why, grant = _osascript(TILE)
    if out is None:  # the click can fail (no menu bar yet) while the windows already stand in quarters: read them first
        seen = _read_layout()
        if seen is not None and not layout_problem(seen):
            return True, tile_note(seen) or "", False
        return False, why, grant
    for _ in range(SETTLE_READS):
        time.sleep(SETTLE_S)
        out, why, grant = _osascript(LAYOUT)
        if out is None:
            return False, f"could not read the windows back: {why}", grant
        try:
            seen = frames(out)
            why = layout_problem(seen)
        except ValueError:
            seen, why = [], "could not read the windows back"
        if not why:
            return True, tile_note(seen) or "", False
    return False, why, False


def _read_layout() -> list[tuple[int, int, int, int]] | None:
    """The windows' frames as they stand, or None when they cannot be read."""
    out, _, _ = _osascript(LAYOUT)
    try:
        return frames(out) if out is not None else None
    except ValueError:
        return None


def screen_locked() -> bool:
    """Whether this Mac's screen is locked (the console session's ``CGSSessionScreenIsLocked`` in ``ioreg``): no window
    can be tiled then, whatever the permissions, so a failed tile is not blamed on Accessibility (PR 681's hand run).
    False when it cannot be read."""
    try:
        out = subprocess.run(["ioreg", "-n", "Root", "-d1"], capture_output=True, text=True, timeout=10,
                             stdin=subprocess.DEVNULL).stdout
    except (OSError, subprocess.SubprocessError):
        return False
    return '"CGSSessionScreenIsLocked"=Yes' in out


LOCKED = "this Mac's screen is locked. Unlock it, then run the line below to tile again (no new windows)."


def tile(say=lambda line: print(line, file=sys.stderr), note: list[str] | None = None) -> str | None:
    """Tile the four windows with Maya in front, trying again every :data:`RETRY_S` seconds :data:`RETRIES` times
    (time to allow the permission macOS asks for, or for the last window to open); None once the windows read back side
    by side, else the message to print, which ends with the command after a blank line. A tile as far as a short screen
    allows appends :func:`tile_note`'s line to ``note``. Never raises."""
    for attempt in range(RETRIES + 1):
        tiled, why, grant = _tile_once()
        if tiled:
            if why and note is not None:
                note.append(why)
            return None
        locked = screen_locked()
        if attempt < RETRIES:
            say(f"could not tile the windows yet ({'the screen is locked' if locked else why}); trying again in {RETRY_S} s"
                + (": allow the access macOS asks for." if grant and not locked else "."))
            time.sleep(RETRY_S)
    if locked:
        return "could not tile the windows: " + LOCKED + "\n\n" + TILE_LINE
    return (f"could not tile the windows ({why}). " + (GRANT if grant else "")
            + MANUAL.replace("{buyer}", "Becket" if scenario_b() else "Maya") + "\n\n" + TILE_LINE)


#: The demo's own Goose root (reset.GOOSE_ROOT_DEFAULT, which says why), or ARD_GOOSE_ROOT.
GOOSE_ROOT_DEFAULT = reset.GOOSE_ROOT_DEFAULT


#: The Claude Code ACP adapter the demo's Goose uses, installed under the demo's own prefix and never globally: a
#: global install replaces the version other ACP clients on the Mac rely on (one broke above 0.94.0). 0.108.0 is the
#: version Goose 1.59.2 ran with on the Mac the demo was built on. The number is examples/release-set.pin's (#942).
ACP_PIN = next(line.partition("=")[2] for line in (HERE.parents[2] / "examples/release-set.pin").read_text().splitlines()
               if line.startswith("acp="))
#: The demo's adapter wrapper (evidencebook-skills#276): the folder Goose searches first for claude-agent-acp.
LOCKED_DIR = HERE / "locked"
ACP_PREFIX_DEFAULT = "~/ard-demo/acp"  # without ARD_DEMO_DIR (folders.acp_prefix)


def acp_prefix() -> Path:
    return folders.acp_prefix()


def acp_install() -> str:
    return f"npm install --prefix {acp_prefix()} @agentclientprotocol/claude-agent-acp@{ACP_PIN}"


def goose_root() -> Path:
    return reset.goose_root()


#: Goose 1.59.2 providers that run their own agent, with its own tools (a shell among them), outside Goose's extensions:
#: set-up step 9's switches do not reach them, so a window's agent could operate the payment dialog (#276). Ids from
#: goose v1.59.2 crates/goose/src/providers/*.rs. Claude Code ACP runs through the demo's locked adapter instead.
AGENT_PROVIDERS = frozenset({"claude-code", "codex", "cursor-agent", "gemini-cli", "codex-acp", "amp-acp", "copilot-acp",
                             "pi-acp"})
LOCKED_PROVIDER = "claude-acp"
#: Goose's scheduler stays on (set-up step 9, the hand run of 2026-11-24): it schedules recipes, it gives no agent a tool
#: that acts on the screen or a shell.
KEPT_ON = frozenset({"scheduler"})


#: Goose 1.59.2 reads its config from these layers, later ones overriding (crates/goose/src/config/base.rs Config::default:
#: the system file, then GOOSE_ADDITIONAL_CONFIG_FILES, then the root's own file). ``open -a`` starts Goose with
#: launchd's environment, not the terminal's, so additional files can come only from there: provider_problem refuses
#: when launchd names any (launchd_env).
SYSTEM_CONFIG = Path("/etc/goose/config.yaml")


class ConfigError(Exception):
    pass


def _yaml(f: Path) -> dict:
    import yaml
    try:
        doc = yaml.safe_load(f.read_text())
    except FileNotFoundError:
        return {}
    except (OSError, yaml.YAMLError) as exc:
        raise ConfigError(f"{f} cannot be read as Goose's config ({' '.join(str(exc).split())[:200]})") from None
    if doc is None:
        return {}
    if not isinstance(doc, dict):
        raise ConfigError(f"{f} is not a Goose config (not a mapping)")
    return doc


def goose_config(root: Path) -> dict:
    """The config the demo's Goose runs on: the system file under the root's own (``<root>/config/config.yaml``),
    extensions merged by name; {} before set-up."""
    system, own = _yaml(SYSTEM_CONFIG), _yaml(root / "config" / "config.yaml")
    cfg = {**system, **own}
    # field by field, as Goose merges its layers (config/base.rs): an own entry that sets only display_name keeps the
    # system file's enabled
    sys_ext, own_ext = system.get("extensions") or {}, own.get("extensions") or {}
    for f, ext in ((SYSTEM_CONFIG, sys_ext), (root / "config" / "config.yaml", own_ext)):
        if not isinstance(ext, dict) or any(v and not isinstance(v, dict) for v in ext.values()):
            raise ConfigError(f"{f} has an extensions entry that is not a mapping")
    cfg["extensions"] = {k: {**(sys_ext.get(k) or {}), **(own_ext.get(k) or {})}
                         for k in {*sys_ext, *own_ext}}
    return cfg


def launchd_env(name: str) -> str:
    """A variable in launchd's environment, which ``open -a`` hands Goose; "" when unset or not readable."""
    try:
        run = subprocess.run(["launchctl", "getenv", name], capture_output=True, text=True, stdin=subprocess.DEVNULL,
                             timeout=10)
    except (OSError, subprocess.SubprocessError):
        return ""
    return run.stdout.strip() if run.returncode == 0 else ""


def provider_of(cfg: dict) -> str | None:
    """The active provider as Goose 1.59.2 picks it (config/providers.rs get_active_provider): GOOSE_PROVIDER in Goose's
    own environment first (launch_goose passes the one checked here), then ``active_provider``, then ``GOOSE_PROVIDER``."""
    return cfg.get("active_provider") or cfg.get("GOOSE_PROVIDER")


def provider_problem(root: Path) -> str | None:
    return check_provider(root)[0]


def check_provider(root: Path, env: dict[str, str] | None = None) -> tuple[str | None, str | None]:
    """Why the demo's Goose must not open the windows with the provider it is set to (or None), and the provider that
    check read, which launch_goose hands Goose as is (#340). Claude Code ACP needs the demo's pinned, locked adapter; a
    provider where Goose runs the tools needs every Goose extension off (set-up step 9), so only each window's own
    extension reaches its agent; a provider that runs its own agent is refused. ``env`` is the environment the goose
    command line will run in (the testbed's ``--agents cli``): it is read instead of launchd's, which only Goose Desktop
    inherits."""
    where = "launchd" if env is None else "this shell"
    read = launchd_env if env is None else (lambda name: env.get(name) or "")
    if extra := read("GOOSE_ADDITIONAL_CONFIG_FILES"):
        return (f"{where} hands Goose more config files ({extra}), which this check does not read: "
                + ("launchctl unsetenv GOOSE_ADDITIONAL_CONFIG_FILES" if env is None
                   else "unset GOOSE_ADDITIONAL_CONFIG_FILES")
                + ", then run this again"), None
    try:
        cfg = goose_config(root)
    except ConfigError as exc:
        return str(exc), None
    provider = read("GOOSE_PROVIDER") or provider_of(cfg)
    if provider == LOCKED_PROVIDER:
        if not (acp_prefix() / "node_modules" / ".bin" / "claude-agent-acp").exists():
            return (f"the demo's own Claude Code adapter is not installed: {acp_install()} (pinned, under the demo's "
                    "folder; never npm install -g, which changes the adapter other tools use)"), provider
        return None, provider
    if provider in AGENT_PROVIDERS:
        # Sherlock2 on #340 (ops c0813d7e, amended f5adbf20; #356): the allowed choices by the names Goose shows,
        # and where to switch, in plain words, no provider id
        return ("the demo's Goose uses a model provider that runs its own agent with its own tools, which could answer "
                "the Set limit, Pay, Received and Dispute dialogs instead of you. Choose ChatGPT Codex (a "
                "ChatGPT sign-in), an API key (Google, OpenAI, Anthropic and others), or Claude Code (ACP): start the "
                "demo's Goose with open-windows.py --goose-only and change it in Settings, Models"), provider
    if not provider:
        return "the demo's Goose has no provider yet: choose one in set-up step 8 (open-windows.py --goose-only)", None
    on = sorted(str(v.get("display_name") or k) for k, v in cfg["extensions"].items()
                if isinstance(v, dict) and v.get("enabled") and k not in KEPT_ON)
    if on:
        return ("with this provider, every Goose extension must be off so each window's agent has only its own "
                "demo tools (set-up step 9); still on: " + ", ".join(on)), provider
    return None, provider


def recent_dirs_file() -> Path:
    """Goose Desktop 1.59.2's list of the folders it used, newest first (ui/desktop/src/utils/recentDirs.ts, in its user
    data folder). ``ARD_GOOSE_USERDATA`` names another folder (the tests, which never write the person's own)."""
    userdata = os.environ.get("ARD_GOOSE_USERDATA") or Path.home() / "Library" / "Application Support" / "Goose"
    return Path(userdata) / "recent-dirs.json"


def use_demo_folder(root: Path) -> None:
    """Goose opens a new window, a recipe link's included, in the folder it used last (main.ts: openDir is
    recentDirs[0]), so a set-up's hello and the demo's windows could describe an unrelated project
    (evidencebook-skills#1155). Put the demo's own empty folder first. The caller has checked Goose is not running, so
    nothing else writes the list now; a list that cannot be written is said and the windows open as before."""
    try:
        folder = root / "work"
        folder.mkdir(parents=True, exist_ok=True)
        folder = folder.resolve()  # Goose drops a symlink from the list
        path = recent_dirs_file()
        try:  # a file that cannot be read is left as it is (the outer handler says so); a damaged one starts over, as Goose does
            dirs = [d for d in json.loads(path.read_text())["dirs"] if isinstance(d, str) and d != str(folder)]
        except (FileNotFoundError, ValueError, KeyError, TypeError):
            dirs = []
        path.parent.mkdir(parents=True, exist_ok=True)
        tmp = path.with_name(f".{path.name}.{os.getpid()}")
        tmp.write_text(json.dumps({"dirs": [str(folder), *dirs][:10]}, indent=2))
        os.replace(tmp, path)
    except OSError as exc:
        print(f"note: Goose's last-used folder could not be set ({exc.strerror or exc}); its windows may open in another folder")


#: The Goose Desktop that ``open -a Goose`` starts, and the first version that sends a recipe link into a window already
#: open (aaif-goose/goose#12919) instead of opening one for it (actionstate#4183).
GOOSE_PLIST = Path("/Applications/Goose.app/Contents/Info.plist")
REUSES_WINDOWS = (1, 62)
#: A link Goose answers with a new chat window, which it focuses: the recipe link sent next goes into it.
NEW_WINDOW = "goose://new-session"
#: Whether Goose is the front app, then how many windows it has.
FRONT = ["osascript", "-e", 'tell application "System Events" to tell process "Goose" to return (frontmost as text) & " " & '
         '(count of windows)']
NEW_WINDOW_READS = 20
NO_VERSION = ("Could not read the Goose version in {plist}, so it is not known whether each recipe would get its own "
              "window; nothing was opened. Run setup.sh to install the demo's Goose.")
DO_NOT_CLICK = ("Opening the windows one by one: click Trust and Execute where a window asks, and do not click another window "
                "or app until they are all open.")
#: How long a window has to start its recipe's server: first while it may wait on the person's Trust click, then again
#: after its link is sent a second time (a window that came up empty dropped the first).
LOAD_WAIT_S, AGAIN_WAIT_S = 60, 120
SENDING_AGAIN = ("The window for {title} has not loaded it after {wait} s. If it asks, click Trust and Execute; "
                 "sending its link to that window again.")
NOT_LOADED = ("The window for {title} did not load it, so the demo is not ready: quit Goose and run this line again, and "
              "click Trust and Execute where a window asks.")
NOT_NEW = ("Goose did not show a new window in front, so the next recipe was not sent: it would have replaced a window "
           "already open. Quit Goose and run this line again, without clicking another app while the windows open.")


def reuses_windows() -> bool | None:
    """Whether the installed Goose sends a recipe link into an open window; None when its version cannot be read."""
    try:
        version = plistlib.loads(GOOSE_PLIST.read_bytes())["CFBundleShortVersionString"]
        major, minor = version.split(".")[:2]
        return (int(major), int(minor)) >= REUSES_WINDOWS
    except (OSError, ValueError, KeyError, TypeError, AttributeError, plistlib.InvalidFileException, ExpatError):
        return None


def new_window(count: int) -> str | None:
    """Ask Goose for a window and wait until it is in front with ``count`` windows open; None, else what to print."""
    subprocess.run(["open", NEW_WINDOW], check=True)
    why = ""
    for _ in range(NEW_WINDOW_READS):
        time.sleep(SETTLE_S)
        out, why, grant = _osascript(FRONT)
        if out is None and grant:
            return f"could not read Goose's windows ({why}). {GRANT}{NOT_NEW}"
        if out is not None and out.split() == ["true", str(count)]:
            return None
    return NOT_NEW + (f" ({why})" if why else "")


def server_pids(role: str) -> set[str]:
    """The processes running ``role``'s recipe server, which Goose starts when a window loads that recipe: a window that
    came up empty has none. ``ps -E`` shows each process's environment, which holds ARD_ROLE."""
    out = subprocess.run(["ps", "-axEww", "-o", "pid=,command="], capture_output=True, text=True, check=True).stdout
    mine = f"ARD_ROLE={role}"
    return {line.split()[0] for line in out.splitlines() if str(SERVER) in line and mine in line.split()}


def loaded(role: str, before: set[str], wait_s: int) -> bool:
    """Wait for a server of ``role`` that was not among ``before``."""
    for _ in range(wait_s):
        if server_pids(role) - before:
            return True
        time.sleep(1)
    return bool(server_pids(role) - before)


def confirm_window(role: str, recipe: dict, before: set[str], count: int, again: bool) -> str | None:
    """None once the window just opened has loaded ``recipe``; else what to print. With ``again`` (Goose sends a link into
    the front window) the link is sent once more, only while Goose is still in front with ``count`` windows."""
    if loaded(role, before, LOAD_WAIT_S):
        return None
    if again:
        out, _, _ = _osascript(FRONT)
        if out is not None and out.split() == ["true", str(count)]:
            print(SENDING_AGAIN.format(title=recipe["title"], wait=LOAD_WAIT_S))
            subprocess.run(["open", to_link(recipe)], check=True)
            if loaded(role, before, AGAIN_WAIT_S):
                return None
    return NOT_LOADED.format(title=recipe["title"])


def launch_goose(root: Path, wait_s: float = 30.0, setup: bool = False, first: str | None = None) -> str | None:
    """Start Goose Desktop on ``root``, opening the recipe link ``first`` as it starts; None once it runs, else why not.
    Started with a link, Goose 1.59.2 opens that recipe's window and no window of its own (ui/desktop/src/main.ts: the
    open-url handler sets openUrlHandledLaunch), so every Goose window is one the demo opened. The caller has checked
    Goose is not running:
    a running Goose would take the recipe links into its own settings. For the windows the provider must pass
    :func:`check_provider`, and Goose gets exactly the provider it checked; with ``setup`` (the settings only, no
    window, no dialog) Goose opens on whatever it is set to, with no provider pinned, so a person can change it, and the
    problem is printed as a note."""
    problem, checked = check_provider(root)
    if problem and not setup:
        return problem
    if problem:
        print(f"note: {problem}; change it in this Goose's Settings, Models before opening the windows")
    provider = None if setup else checked
    root.mkdir(parents=True, exist_ok=True)
    use_demo_folder(root)
    # Goose resolves claude-agent-acp from GOOSE_SEARCH_PATHS before /opt/homebrew/bin and PATH
    # (crates/goose/src/config/search_path.rs), and reads that config value from the environment first. It finds the
    # demo's locked adapter (goose/locked, #276), which runs the pinned one under ARD_ACP_PREFIX with each agent limited
    # to ToolSearch and its own ard tools; ARD_PYTHON runs the lock's filter.
    try:
        subprocess.run(["open", "-a", "Goose", "--env", f"GOOSE_PATH_ROOT={root}",
                        "--env", f"GOOSE_SEARCH_PATHS={json.dumps([str(LOCKED_DIR)])}",
                        "--env", f"ARD_ACP_PREFIX={acp_prefix()}", "--env", f"ARD_PYTHON={sys.executable}",
                        *(["--env", f"ARD_DEMO_DIR={os.path.abspath(os.path.expanduser(os.environ['ARD_DEMO_DIR']))}"] if os.environ.get("ARD_DEMO_DIR") else []),
                        # the provider the check above read (#340); Goose takes GOOSE_PROVIDER from its environment first
                        *(["--env", f"GOOSE_PROVIDER={provider}"] if provider else []), *([first] if first else [])],
                       check=True,
                       capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=30)
    except (OSError, subprocess.SubprocessError) as e:
        return f"could not start Goose Desktop ({' '.join(str(e).split())}); is Goose.app in Applications?"
    end = time.monotonic() + wait_s
    while not reset.goose_running():
        if time.monotonic() >= end:
            return f"Goose Desktop did not start within {wait_s:.0f} s"
        time.sleep(0.5)
    time.sleep(5)  # its server starts after the app: give it a moment before the first link
    return None


#: The goose command line's own binary: Goose Desktop's app bundle carries the same version (set-up step 7 installs the
#: app), so a Mac with no ``goose`` on its PATH still has one.
BUNDLED_GOOSE = "/Applications/Goose.app/Contents/Resources/bin/goose"


def goose_cli(path: str | None = None) -> str | None:
    """The goose command line to run an agent in a terminal (the testbed's ``--agents cli``): ``goose`` on the PATH, else
    the one inside Goose.app; None when there is neither."""
    return shutil.which("goose", path=path) or (BUNDLED_GOOSE if os.access(BUNDLED_GOOSE, os.X_OK) else None)


def cli_root(folder: Path, refresh: bool) -> Path:
    """The Goose root the command line's agents run on, ``folder`` (under the testbed's own folder): its settings are a copy
    of the demo's Goose root settings (``config/``: the provider and the extensions switched off by set-up step 9, copied
    again by every ``up`` so a provider chosen since is picked up), and its sessions are its own, so the goose
    command line never reads or writes Goose Desktop's chats. Typed replies are read from this root's record (#418)."""
    source = goose_root() / "config"
    if refresh or not (folder / "config").is_dir():
        if source.is_dir():
            shutil.copytree(source, folder / "config", symlinks=True, dirs_exist_ok=True)
        else:
            (folder / "config").mkdir(parents=True, exist_ok=True)
    return folder


def cli_environment(root: Path, provider: str, environ: dict[str, str]) -> dict[str, str]:
    """What each goose command line session is given, all of it explicit: the keychain stays closed (a keychain dialog on a
    screen nobody drives), the root, the provider the check read, and the demo's locked adapter (``open -a`` hands
    Desktop the same through ``--env``, launch_goose)."""
    return {"GOOSE_DISABLE_KEYRING": "true", "GOOSE_PATH_ROOT": str(root), "GOOSE_PROVIDER": provider,
            "GOOSE_SEARCH_PATHS": json.dumps([str(LOCKED_DIR)]), "ARD_ACP_PREFIX": str(acp_prefix()),
            "ARD_PYTHON": sys.executable, "PATH": environ.get("PATH", os.defpath), "HOME": environ.get("HOME", str(Path.home()))}


def create_session_db(binary: str, root: Path, given: dict[str, str]) -> None:
    """Make the root's session database before the four sessions start. Goose creates ``data/sessions/sessions.db`` at its
    first start on a root; four sessions starting at once on a root that has none race for it and one ends with
    "database is locked" (evidencebook-skills#541: 3 of 5 runs of four concurrent goose processes on an empty root, 0 of 8
    when one ran first). One quick ``goose session list`` makes it, and the sessions then find it. It runs on every start,
    not only when the file is missing: a file left by an earlier start that was cut short is not a finished database."""
    again = "Run the same command again; if it fails again, send this output."
    try:
        run = subprocess.run([binary, "session", "list"], env=given, stdin=subprocess.DEVNULL, capture_output=True, text=True,
                             timeout=60)
    except subprocess.TimeoutExpired:
        raise ConfigError(f"Goose could not set up its session folder in {root}. Goose did not answer within 60 seconds. "
                          f"{again}") from None
    except OSError as e:
        raise ConfigError(f"Goose could not set up its session folder in {root}. Goose said: {e}. {again}") from None
    if run.returncode != 0:
        said = " ".join((run.stderr or run.stdout).split())
        said = f"Goose said: {said}." if said else f"Goose printed nothing and exited with status {run.returncode}."
        raise ConfigError(f"Goose could not set up its session folder in {root}. {said} {again}")


def cli_commands(rail: str, environ: dict[str, str], folder: Path, refresh: bool = False) -> dict[str, str]:
    """``{role: shell command}``: one goose command line session per agent, Maya last (the order of the Desktop windows),
    or the reason it cannot start as a :class:`ConfigError`. Each recipe is written to ``folder`` (the testbed's own
    folder) and read from the testbed's environment, so a witness or stage port this shell carries from an earlier run
    cannot reach it; ``GOOSE_ADDITIONAL_CONFIG_FILES`` is unset in the session, the provider check having refused it."""
    folder = folder.resolve()  # the sessions cd to it: a relative ARD_TESTBED must not be read twice (#1757)
    binary = goose_cli(environ.get("PATH"))
    if not binary:
        raise ConfigError("the goose command line is not installed: it is part of Goose.app (set-up step 7), or put `goose` on the PATH")
    root = cli_root(folder / "goose-root", refresh)
    if gap := envhelp.message("open-windows.py", rail, as_command="windows"):
        raise ConfigError(gap)
    problem, provider = check_provider(root, environ)
    if problem or not provider:
        raise ConfigError(problem or "the demo's Goose has no provider yet")
    folder.mkdir(parents=True, exist_ok=True, mode=0o700)
    given = cli_environment(root, provider, environ)
    exports = " ".join(f"{k}={shlex.quote(v)}" for k, v in given.items())
    create_session_db(binary, root, given)
    out = {}
    for role in roles(environ):
        f = folder / f"recipe-{role}.yaml"  # JSON, which is YAML
        f.write_text(json.dumps(recipe(role, rail, environ=environ, root=root, open_pages=False)))
        # from the testbed's own folder, never the caller's: a checkout's git state is no part of the deal (#1757)
        out[role] = (f"cd {shlex.quote(str(folder))} && exec env -u GOOSE_ADDITIONAL_CONFIG_FILES {exports} {shlex.quote(binary)} run "
                     f"--recipe {shlex.quote(str(f))} --interactive")
    return out


def already_trusted(recipes: list[dict]) -> list[str]:
    """The titles of the recipes Goose already trusts. Goose Desktop 1.59.2 skips the Trust and Execute prompt only for a
    recipe whose trust file exists (ui/desktop/src/sessions.ts ensureRecipeConsent, utils/recipeHash.ts, at v1.59.2
    9da692f), named as reset.trust_hash computes it, so these windows open and run with no prompt (#322)."""
    folder = reset._hashes()
    return [r["title"] for r in recipes if (folder / f"{reset.trust_hash(r)}.hash").is_file()]


#: Reset deletes the demo home too, so the way back is the RUNBOOK's steps 3 to 7 (#511, #512). A window with no prompt is
#: fine on the simulated rail (step 7) and a stop on the real rail (its "Each real run"); the wording is Sherlock2's (#661).
TRUSTED = ("Goose already trusts these recipes, so their windows open with no Trust and Execute prompt: {titles}. On the "
           "simulated rail that is fine: go on. To be asked again, repeat RUNBOOK steps 3 to 7 (\"Quit Goose and reset\" to "
           "\"Click Trust and Execute in every window\"). On the real rail, Maya's window must show the prompt, so repeat "
           "them with the changes under \"Each real run\".")


RUNNING = ("Goose Desktop is running: quit it first (osascript -e 'quit app \"Goose\"'), then run this again. "
           "open-windows.py starts its own Goose on {root}, so the demo never changes your own Goose settings.")


def hosted_problem(home: Path) -> str | None:
    """What stops Maya's window for the hosted sellers before Goose starts, as ``demo.py run --hosted`` says it: no profile for
    her yet (``demo.py seed --hosted`` makes it), or a build of the deal software the hosted sellers would refuse
    (finder.hosted_build_problem, evidencebook-skills#566)."""
    import _paths
    _paths.setup()
    import finder
    import party
    from cast import BUYER
    if not party.profile_exists(home, BUYER):  # makes nothing: a refusal leaves no folder behind
        return "no profile for Maya yet: run `python demo.py seed --hosted` first"
    return finder.hosted_build_problem()


def rail_problem(home: Path, rail: str) -> str:
    """The refusal line when the sample history was made in another currency than the windows would run in (its bands carry its
    currency, so every assessment would read it as no history): the ``ucp`` rail is dollars, every other rail is msat
    (party.CURRENCY). Empty when they agree or nothing is seeded yet."""
    try:
        seeded = (home / cast.SEED_RAIL).read_text(encoding="utf-8").strip()
    except FileNotFoundError:
        return ""
    except (OSError, ValueError) as err:
        return f"The sample history's rail file {home / cast.SEED_RAIL} cannot be read ({err}); reset and seed again (RUNBOOK steps 3 and 4)."
    if not seeded or (seeded == "ucp") == (rail == "ucp"):
        return ""
    return (f"The sample history was made on the {seeded} rail and these windows would run on the {rail} rail, so Maya would find "
            f"no history in it. Open the windows with --rail {seeded}, or reset and seed again with the same rail as the windows "
            "(RUNBOOK steps 3, 4 and 6).")


def _failed(cause: str, code: int = 2, person_has_it: bool = False) -> int:
    """The R1 object after the line that said why (evidencebook#2591), then the exit code."""
    r1.say(cause, person_has_it)
    return code


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(prog="open-windows.py", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter,
                                 epilog=envhelp.help_text({"windows": "open-windows.py"}))
    ap.add_argument("--rail", choices=["ucp", "fake", "lightning", "local"], default=None,
                    help="ucp (the default): the main run, in US dollars, payment simulated; fake, lightning and local are the older msat runs "
                    "(--hosted takes ucp only)")
    ap.add_argument("--print", action="store_true", dest="show")
    ap.add_argument("--only", choices=list(ALL_PARTIES), help="open one window only (scenario B's with ARD_SCENARIO=b)")
    ap.add_argument("--hosted", action="store_true",
                    help="the hosted-sellers path (RUNBOOK-DNS.md): open Maya's window only; she finds the sellers through DNS-AID")
    ap.add_argument("--goose-only", action="store_true",
                    help="start the demo's own Goose and open no window (for the one-time provider setup)")
    args = ap.parse_args(argv)
    if args.only and args.only not in roles():
        ap.error(f"--only {args.only} is not a window of this scenario: {', '.join(roles())} (ARD_SCENARIO picks it)")
    if args.hosted and scenario_b():
        ap.error("--hosted is scenario A's guest run: scenario B's sellers run on this computer")
    # the choice reaches the windows through the recipes' variables (recipe(), ARD_SELLERS); a person never types it, and one
    # left in the shell by an earlier run never decides: the flag does
    os.environ["ARD_SELLERS"] = "hosted" if args.hosted else "local"
    args.rail = args.rail or "ucp"  # the hosted sellers take US dollars only (evidencebook#2133)
    os.environ["ARD_RAIL"] = args.rail  # likewise: the flag decides the run's currency
    if args.hosted:
        if args.rail != "ucp":
            ap.error(wording.HOSTED_DOLLARS_ONLY)
        if args.only not in (None, "maya"):
            ap.error("--hosted opens Maya's window only: the hosted sellers run elsewhere")
        args.only = "maya"
    root = goose_root()
    home = folders.home()
    if root.resolve() == home.resolve() or home.resolve() in root.resolve().parents:
        print(f"ARD_GOOSE_ROOT {root} is inside the demo home {home}, which reset deletes: choose a folder outside it",
              file=sys.stderr)
        return _failed("input")
    if args.goose_only:  # only starts Goose: it needs none of the demo's variables
        if reset.goose_running():
            print(RUNNING.format(root=root), file=sys.stderr)
            return _failed("conflict")
        failed = launch_goose(root, setup=True)
        print(failed or f"started the demo's own Goose on {root}", file=sys.stderr if failed else sys.stdout)
        return _failed("other", 1) if failed else 0
    # --print opens nothing and pays nothing, so it needs no wallet: it checks the rest and writes placeholders.
    if gap := envhelp.message("open-windows.py", "fake" if args.show else args.rail, as_command="windows"):
        print(gap + "\n(open-windows.py --help lists every variable.)", file=sys.stderr)
        return _failed("not_set_up")
    if not args.hosted and not args.show and (problem := rail_problem(home, args.rail)):  # before Goose starts: nothing is opened
        print(problem, file=sys.stderr)
        return _failed("not_set_up", person_has_it=True)
    if args.hosted and not args.show and (problem := hosted_problem(home)):  # before Goose starts: nothing is opened (#566)
        print(problem, file=sys.stderr)
        return _failed("refused")
    if not args.show and reset.goose_running():
        print(RUNNING.format(root=root), file=sys.stderr)
        return _failed("conflict")
    if args.hosted:  # once nothing stops it: never "Opening" and then a refusal
        print("Opening Maya's window for the hosted sellers: she finds Aldermoss Badge Works and Kestrelwick Badge Works through DNS-AID "
              f"({dnsaid.domain()}) and buys on the simulated rail (no money moves). Each seller takes "
              f"{wording.HOSTED_DEALS_PER_KEY} deals in 24 hours from one buyer. {wording.HOSTED_CANNOT_DISPUTE}")
    opened = [args.only] if args.only else roles()  # the last is the front window
    if args.show:
        for role in opened:
            print(link(role, args.rail, placeholders=True, open_pages=opens_pages(desktop=False)))
    else:
        recipes = [recipe(role, args.rail, open_pages=opens_pages(desktop=True)) for role in opened]
        try:  # before any window can be trusted: reset deletes exactly these trust files
            reset.note_trust(recipes, root)
        except ValueError as e:  # a recipe reset could not clear again: open nothing rather than leave trust behind
            print(f"open-windows.py: {e}; nothing was opened (evidencebook-skills#277)", file=sys.stderr)
            return _failed("refused")
        if trusted := already_trusted(recipes):
            print(TRUSTED.format(titles="; ".join(trusted)), file=sys.stderr)
        fresh = reuses_windows()
        if fresh is None and len(recipes) > 1:
            print(NO_VERSION.format(plist=GOOSE_PLIST), file=sys.stderr)
            return _failed("not_set_up")
        if fresh and len(recipes) > 1:
            print(DO_NOT_CLICK)
        # Goose starts on the first window's link, so it opens no window of its own for the tile to count (#322). Each
        # window is checked to have loaded its recipe before the next is asked for: a count of windows does not show that.
        for count, (role, r) in enumerate(zip(opened, recipes), start=1):
            before = server_pids(role)
            if count == 1:
                if failed := launch_goose(root, first=to_link(r)):
                    print(failed, file=sys.stderr)
                    return _failed("other", 1)
            else:
                if fresh and (failed := new_window(count)):
                    print(failed, file=sys.stderr)
                    return _failed("other", 1)
                subprocess.run(["open", to_link(r)], check=True)
                time.sleep(3)
            if failed := confirm_window(role, r, before, count, again=bool(fresh)):
                print(failed, file=sys.stderr)
                return _failed("other", 1)
    unset = [v for v in PLACEHOLDER if not os.environ.get(v)]
    if args.show and args.rail == "local" and unset:
        print(f"printed with placeholder paths for {', '.join(unset)}: set them before opening the windows "
              "(open-windows.py without --print checks them)", file=sys.stderr)
    if not args.show and not args.only:
        short: list[str] = []
        if failed := tile(note=short):
            print(failed, file=sys.stderr)  # the windows are open either way: tiling is a convenience
        elif short:
            print(f"tiled the four windows in quarters as far as this screen allows: {short[0]}.")
        else:
            print("tiled the four windows in quarters (read back from the screen)")  # where, not which window is where
    return 0


if __name__ == "__main__":
    import r1  # noqa: E402

    sys.exit(r1.guard(main))
