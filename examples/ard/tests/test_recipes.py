# SPDX-License-Identifier: Apache-2.0
"""Each Goose window's recipe is thin: the party's facts and the rail, then the skill it follows, read from this
repository's skills (#169). No engine needed."""
from __future__ import annotations

import base64
import importlib.util
import json
import re
from pathlib import Path

import pytest

import wording

HERE = Path(__file__).resolve().parents[1]
ROOT = HERE.parents[1]
_spec = importlib.util.spec_from_file_location("open_windows", HERE / "goose" / "open-windows.py")
ow = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(ow)


@pytest.fixture(autouse=True)
def env(monkeypatch):
    monkeypatch.setenv("CAPSULE_ENGINE", "/bin/true")
    monkeypatch.setenv("ARD_EVIDENCEBOOK", "/nonexistent/evidencebook")
    monkeypatch.setenv("CAPSULECTL_DEAL", "/opt/capsulectl-deal")


def _recipe(link: str) -> dict:
    config = link.split("config=", 1)[1]
    return json.loads(base64.urlsafe_b64decode(config + "=" * (-len(config) % 4)))


def test_no_recipe_link_ends_in_base64_padding():
    # Goose Desktop drops a link whose config ends in "=": every window must open, whatever its recipe's length.
    for role in ("alder", "kestrel", "adjudicator", "maya"):
        for rail in ("fake", "lightning"):
            link = ow.link(role, rail)
            assert not link.endswith("=") and "=" not in link.split("config=", 1)[1]
            assert _recipe(link)["extensions"][0]["name"] == f"ard_{role}"


def _skill_body(name: str) -> str:
    return (ROOT / "skills" / name / "SKILL.md").read_text().split("\n---\n", 1)[1].strip()


def test_maya_follows_the_buyer_skill_with_her_facts_and_the_rail():
    text = _recipe(ow.link("maya", "fake"))["instructions"]
    assert text.startswith("You are Maya's buying agent. Maya needs 200 conference badges by Friday. ")
    assert "no money moves" in text and "Follow the buy-with-evidence skill below" in text
    assert _skill_body("buy-with-evidence") in text and "name: buy-with-evidence" not in text


def test_maya_is_given_the_registry_the_stage_serves(monkeypatch):
    # stage.py serves POST /search on the same variable and default
    assert 'HTTP_PORT = int(os.environ.get("ARD_STAGE_PORT", "47481"))' in (HERE / "stage.py").read_text()
    text = _recipe(ow.link("maya", "fake"))["instructions"]
    assert "The ARD registry to search is http://127.0.0.1:47481/search" in text
    assert "registry to search" not in _recipe(ow.link("alder", "fake"))["instructions"]
    monkeypatch.setenv("ARD_STAGE_PORT", "48000")
    r = _recipe(ow.link("maya", "fake"))
    assert "http://127.0.0.1:48000/search" in r["instructions"] and "ARD_STAGE_PORT=48000" in r["extensions"][0]["args"]


def test_maya_s_window_is_given_the_dialog_give_up_time_a_test_run_sets(monkeypatch):
    monkeypatch.delenv("ARD_DIALOG_GIVE_UP_S", raising=False)
    assert not [a for a in _recipe(ow.link("maya", "fake"))["extensions"][0]["args"] if a.startswith("ARD_DIALOG_GIVE_UP_S")]
    monkeypatch.setenv("ARD_DIALOG_GIVE_UP_S", "30")
    assert "ARD_DIALOG_GIVE_UP_S=30" in _recipe(ow.link("maya", "fake"))["extensions"][0]["args"]


def test_every_window_is_given_capsulectl_deal(monkeypatch):
    # every deal record is capsulectl-deal's, the adjudicator's ruling too
    for role in ("alder", "kestrel", "adjudicator", "maya"):
        args = _recipe(ow.link(role, "fake"))["extensions"][0]["args"]
        assert "CAPSULECTL_DEAL=/opt/capsulectl-deal" in args


def test_a_real_rail_says_real_money_moves():
    assert "real money moves" in _recipe(ow.link("maya", "lightning"))["instructions"]


def test_the_sellers_follow_the_seller_skill():
    for role in ("alder", "kestrel"):
        r = _recipe(ow.link(role, "fake"))
        assert "Follow the sell-with-evidence skill below" in r["instructions"]
        assert _skill_body("sell-with-evidence") in r["instructions"]
        assert r["extensions"][0]["name"] == f"ard_{role}"


def test_the_recipe_carries_nothing_of_its_own_beyond_the_facts():
    text = _recipe(ow.link("maya", "fake"))["instructions"]
    own = text.split("Follow the buy-with-evidence skill below", 1)[0]
    assert len(own.splitlines()) <= 3, own


def test_every_demo_tool_a_skill_names_is_a_tool_of_this_demo():
    tools = set(re.findall(r'^def (ard_\w+)\(', (HERE / "desktop_server.py").read_text(), re.M))
    for name in ("buy-with-evidence", "sell-with-evidence", "adjudicate-deal"):
        named = set(re.findall(r"`(ard_\w+)`", (ROOT / "skills" / name / "SKILL.md").read_text()))
        assert named and named <= tools, (name, named - tools)


def test_what_each_window_shows_names_no_demo():
    # Ethan, 2026-11-18: no mention of the demo anywhere a person sees or an agent can repeat. The recipe's own text
    # (title, description, first message, extension description, the facts before the skill) says none; the pack's
    # directory name (packs/ard-demo-buyer) is a path, left as it is.
    for role in ("alder", "kestrel", "adjudicator", "maya"):
        for rail in ("fake", "local"):
            r = _recipe(ow.link(role, rail))
            head = r["instructions"].split("\n\n", 1)[0].replace("packs/ard-demo-buyer", "")
            own = " ".join([r["title"], r["description"], r["prompt"], r["extensions"][0]["description"], head])
            assert "demo" not in own.lower(), own
    maya = _recipe(ow.link("maya", "fake"))["instructions"]
    assert "(a local stand-in registry, run by the operator)" in maya  # u545: the registry is named a stand-in


def test_mayas_first_message_searches_nothing():
    # The presenter types the ask; a first message that searched could run before the sellers publish their entries.
    prompt = _recipe(ow.link("maya", "fake"))["prompt"]
    assert "I am Maya." in prompt and "Do not search until I ask" in prompt and "Find sellers" not in prompt
    assert "ard_show_limit" in prompt  # the first turn says her limit (#331), opens no page and searches nothing
    # only the first message reaches the agent on the goose command line (#588): the buyer's no-invented-facts rule is in it
    for rule in ("say only what a tool's line or my own words give", "no total or difference of numbers",
                 "no remark about an earlier turn", "no next step or offer of your own", "say a tool's own lines as printed",
                 "when a tool's line says I can dispute the delivery, say that line as printed and ask nothing"):
        assert rule in prompt, rule


def test_the_reply_rule_is_in_the_first_message_of_every_agent_but_maya():
    # On the goose command line with Claude Code ACP the recipe's instructions do not reach the agent, only its first
    # message does, and a rule stated there holds for the session (#588): drop the sentence and the sellers and the
    # adjudicator answer with lists and retype the tools' lines again.
    for role in ("alder", "kestrel", "adjudicator"):
        assert "tools' lines" in _recipe(ow.link(role, "fake"))["prompt"], role
    for role in ("alder", "kestrel"):
        assert "not in a code block and not quoted (the card's counts are the one exception)" in _recipe(ow.link(role, "fake"))["prompt"]
        assert "never type any of the tools' lines yourself" in _recipe(ow.link(role, "fake"))["prompt"]
        # #715 item 3 (the 2026-12-02 hand run): Kestrelwick's agent reworded its card as "still open to dispute"
        assert wording.REPEAT_TOOL_WORDS in _recipe(ow.link(role, "fake"))["prompt"]
        assert "at most two plain sentences of your own in the whole reply (never three), each of at most 25 words, no list, no bold and no heading" in _recipe(ow.link(role, "fake"))["prompt"]
        # #466: no word for the kind of run (the first message may not say "demo" itself) and no comment on a tool's line, in every reply of the session
        assert "never say what kind of run this is, and no comment on a tool's line" in _recipe(ow.link(role, "fake"))["prompt"]
        # #665 (Sherlock2): the same session never answers a money or history question in its own words; #703: asked in
        # the tools' words for a deal, so the word "real" never reaches the agent from its own first message
        prompt = _recipe(ow.link(role, "fake"))["prompt"]
        assert ("If you are asked whether money moved or how a deal came about (sample history or made in this run), answer "
                "only with the tool's own line.") in prompt
        # #704: the facts line stays "as your tools do"; a "say it in those words" sentence would contradict the
        # never-retype rule above (Sherlock2, hand run of 5a6749b)
        facts = ow.PARTIES[role]["facts"]
        assert facts.endswith("as your tools do: sample history, or made in this run."), facts
        assert "real" not in prompt.lower(), prompt  # the first message itself never uses the word
    # the adjudicator answers in its own words after the tools' lines (Ethan's ruling on #643, replacing #613's
    # no-sentence rule): at most two sentences, the ruling id, no pasted line but the ones #1154 names; and still nothing of its own about its
    # independence
    adj = _recipe(ow.link("adjudicator", "fake"))["prompt"]
    assert "answer in your own words, after the tools' lines: at most two plain sentences of your own in the whole reply (never three), each of at most 25 words, not counting the copied lines" in adj
    # #658: a ruling id only when there is a ruling, never a word about a missing one; the stamp and the independence
    # line stay the tools' lines
    assert "name a ruling id only when a tool printed one, and when none was printed say nothing about an id" in adj
    assert "never restate a time-stamp, the witness or the independence line" in adj  # #674: Run 11 restated the witness
    # #674/#715: Steven's 12-01c run: the id was a third sentence, then "ruling id ... was printed" described the tool
    assert "put the id inside the sentence that says what was ruled, never in a sentence of its own" in adj
    assert "never say that a tool printed, showed or returned anything" in adj
    assert "not what the tool did" in adj
    # the example takes the direction from the ruling line: a ruling for the seller must not be copied as "against"
    assert "went <for or against, as the ruling line says>" in adj and "went against" not in adj
    assert "never say a direction the ruling line does not give" in adj
    # Sherlock2 (PR 730): the party slot takes the party the ruling line names too, never a fixed "the seller"
    assert "<the party the ruling line names>" in adj and "<the seller>" not in adj
    skill = (ROOT / "skills" / "adjudicate-deal" / "SKILL.md").read_text()
    assert "say so" not in skill.lower().split("## rules")[1].split("a ruling against")[0]  # the tool's line says it, not the agent
    sell = (ROOT / "skills" / "sell-with-evidence" / "SKILL.md").read_text()
    assert "say so when you speak of it" not in sell and "you add nothing of your own about the witness" in sell  # #466
    assert "with no ruling, say\n   nothing about an id" in skill and "never restate the witness's\n  time-stamp" in skill
    # evidencebook-skills#1154: the case's facts are the tool's own lines, copied; no other line of a tool's is
    assert "first copy the tool's lines exactly as printed" in adj and "copy no other line of a tool's" in adj
    # evidencebook-skills#1173: the case question calls the case tool only, and with no case the reply is that line alone
    assert "To show a case call ard_case only; call ard_case_activity only when I ask whether each party entered the ruling" in adj
    assert "all you write after it returns is that line, copied, with no sentence of your own before or after it" in adj
    assert adj.index("there is no case yet") < adj.index("In every reply of this session")
    # and, since Goose shows nothing of a running tool, the agent says the call may take a while, in these exact words
    assert "For this first message call the tool at once, writing nothing before it" in adj
    assert ('each time I ask to see the case, first write exactly this line and only then call ard_case: '
            '"Reading the case. This can take about a minute."') in adj
    assert ('first write exactly this line and only then call ard_case_activity: '
            '"Checking whether both sides entered the ruling. This can take about a minute."') in adj
    # no rule about the reply may talk the agent out of that line, in the first message or in the skill it is given
    assert "about what a reply holds is about what you write after the tool returns" in adj
    assert "Before a tool call, write the line the first message of this session gives" in _recipe(ow.link("adjudicator", "fake"))["instructions"]
    # the PR 1162 hand run: the reply moved lines about, and Run 11 repeated the case instead of the entry check's lines
    assert "keeping its order" in adj and "this list says which lines, never their order" in adj
    # the instructions embed the skill, which says never to copy a tool's lines: the recipe says the opposite in its place
    sent = _recipe(ow.link("adjudicator", "fake"))["instructions"]
    assert "so never copy, paste, quote" in skill and "never copy, paste, quote" not in sent
    assert "copy into it, exactly as printed, the tool's lines the first message of this session names" in sent
    assert "When I ask whether each party entered the ruling, copy every line ard_case_activity printed and no line of the case" in adj
    for line in ('the "deal ..." line', "asked both sides", "answered when", "signed delivery record", "statement on the",
                 "whether the ruling was sent"):
        assert line in adj, line
    assert "no list, no bold, no heading and no mention of these instructions" in adj
    assert "Give no reason for the ruling beyond what a tool printed" in adj
    assert "add nothing of your own after the tools' lines" not in adj
    assert "Say nothing of your own about independence, the witness or the time-stamps, even when asked" in adj
    # the adjudicator's recipe fact says no person rules, in words that cannot be read as independence
    facts = _recipe(ow.link("adjudicator", "fake"))["instructions"]
    assert "rules without a person" in facts and "on its own" not in facts


def test_every_sentence_of_an_agent_s_own_is_held_to_25_words():
    # #674 (hand run Job 6): two sentences kept, but Kestrelwick's Run 8 first sentence ran to about 60 words, which defeats
    # the limit a person reads. 25 words is about a line and a half of a Goose window, so a reply is at most about 50, the card's counts (said whole since #925) apart.
    for role in ("alder", "kestrel", "adjudicator"):
        assert "each of at most 25 words" in _recipe(ow.link(role, "fake"))["prompt"], role


def test_a_seller_writes_amounts_and_names_as_the_tools_do():
    # #639 (coordinator's hand run at e0f4897e, Run 8): Kestrelwick's agent wrote "millisatoshis" and "your selling process"
    # where the tools' lines say "msat" and what happened.
    for role in ("alder", "kestrel"):
        facts = _recipe(ow.link(role, "fake"))["instructions"]
        assert 'never "millisatoshis"' in facts and 'never speak of "the selling process"' in facts, role


def test_both_sellers_first_answers_are_asked_for_the_same_facts():
    # #827 (the PR 825 hand run, step 7): Kestrelwick's first answer gave its publish time and its card's as-of time,
    # Aldermoss's neither. Both windows now open with one prompt, which asks the first reply for both times as the tools'
    # lines give them, and every reply that gives the card with its as-of time for that time (#826).
    prompts = {role: _recipe(ow.link(role, "fake"))["prompt"] for role in ("alder", "kestrel")}
    assert prompts["alder"] == prompts["kestrel"] == ow.SELLER_PROMPT
    assert ow.SELLER_PROMPT.startswith(ow.SELLER_FIRST_LINE + "Call ard_seller_activity to show me what has happened; its lines include my History card, so call no page tool in this first reply. ")
    assert ("The first sentence you write after the tools return in your first reply says when your shop published its offer and the time your History card "
            "is as of, each as the tools' lines give it, and the card's counts come next, or that the card does "
            "not show them. ") in ow.SELLER_PROMPT
    # #925 (the 2026-12-05 hand run): Kestrelwick's agent shortened the card to fit the sentence and word limits and dropped
    # the sample-deal clause and, after the ruling, the dispute counts. Both sellers' generated recipes now say the counts
    # whole, as the card prints them, outside those limits
    for role in ("alder", "kestrel"):
        assert wording.CARD_COUNTS_WORDS in prompts[role], role
    # Codex (plan review): a later card answer (Run 8) keeps the as-of time and the not-counted-yet line, before any count
    # and only where a tool's line gives that time (a page tool gives none: Codex, PR round 1)
    assert ("When a tool's line gives my History card with the time it is as of, your reply says that time, and when a "
            "tool's line says the card does not count a ruling yet, it says that before any count.") in ow.SELLER_PROMPT
    assert "stays in the tool's lines" not in ow.SELLER_PROMPT
    # #1146: asked later what happened, the reply is the events, over every card rule in the same prompt; the first reply keeps them
    assert ("When, after your first reply, I ask what happened, reply in at most two sentences") in ow.SELLER_PROMPT
    assert "with no card time and no card counts" in ow.SELLER_PROMPT and "overrides every card rule in this prompt" in ow.SELLER_PROMPT
    assert ow.PARTIES["alder"]["prompt"] is ow.PARTIES["kestrel"]["prompt"]


def test_the_adjudicator_copies_the_independence_line_and_both_agents_say_shipped():
    """The hand run of PR 1197: no reply carried the independence line, which the list of lines to copy left out, and
    both agents retold "shipped" as "delivered"."""
    import screens
    adj = _recipe(ow.link("adjudicator", "fake"))["prompt"]
    start = "The adjudicator isn't independent"
    assert screens.independence_line().startswith(start)  # the line the prompt names by its first words
    assert f'the line that begins "{start}" (or, when the words command failed, the line that begins "The viewer\'s words command"), once' in adj
    for role in ("adjudicator", "alder", "kestrel"):
        assert wording.SAY_SHIPPED in _recipe(ow.link(role, "fake"))["prompt"], role


def test_the_runbook_s_ruling_step_has_the_ruling_tool_answer_at_once():
    # the hand run of #1297 at 1f1972a8: "Show the ruling." answered through ard_ruling at once. A ruling exists, so nothing is
    # read for a minute: the recipe and the RUNBOOK give that tool and no waiting line
    runbook = (HERE / "RUNBOOK.md").read_text()
    run10 = re.search(r"^### Run 10\. .*?(?=^### )", runbook, re.M | re.S).group(0)
    prompt = _recipe(ow.link("adjudicator", "fake"))["prompt"]
    assert 'Each time I ask to see the ruling ("Show the ruling."), call ard_ruling again, even if you showed it before, and only that, writing nothing before it.' in prompt
    assert "calls the ruling tool" in run10 and "no line before it" in run10
    assert "Reading the case" not in run10 and "case tool" not in run10
    assert "call ard_case again" not in prompt  # one rule for the ruling, not two
    # with a slow witness the tool prints a line of its own after the sent line, and the reply copies it too
    import desktop_server as ds
    start = ds.SLOW_STAMP_LINE.split(".")[0]
    assert f'the line that begins "{start}" when the tool printed it' in prompt


# -- scenario B (evidencebook#1818): Brackwillow Desk Supply, the adjudicator, Becket and Marlowick Refurb, Sherlock2's drafts (#1819) --

@pytest.fixture
def b(monkeypatch):
    monkeypatch.setenv("ARD_SCENARIO", "b")


def test_scenario_b_opens_its_own_four_windows_sparrows_in_front(b, monkeypatch):
    assert ow.roles() == ["tallbrook", "adjudicator", "becket", "sparrow"]
    monkeypatch.delenv("ARD_SCENARIO")
    assert ow.roles() == ["alder", "kestrel", "adjudicator", "maya"]  # scenario A unchanged


def test_scenario_b_recipes_carry_the_scenario_and_their_skills(b):
    for role, skill in (("tallbrook", "sell-with-evidence"), ("sparrow", "sell-with-evidence"),
                        ("becket", "buy-with-evidence"), ("adjudicator", "adjudicate-deal")):
        r = _recipe(ow.link(role, "fake"))
        args = r["extensions"][0]["args"]
        assert f"ARD_ROLE={role}" in args and "ARD_SCENARIO=b" in args, args
        assert f"Follow the {skill} skill below" in r["instructions"]
        if role != "adjudicator":  # the adjudicator's body swaps one rule for the window's (ADJUDICATOR_DEMO_RULE)
            assert _skill_body(skill) in r["instructions"]
    becket = _recipe(ow.link("becket", "fake"))
    assert any(a.startswith("ARD_GOOSE_DB=") for a in becket["extensions"][0]["args"])  # typed answers, as Maya's
    assert "I am Becket." in becket["prompt"] and "Do not search until I ask" in becket["prompt"]
    assert "ard_show_limit" in becket["prompt"]


def test_scenario_b_sellers_watch_and_narrate_only_when_asked(b, monkeypatch):
    for role in ("tallbrook", "sparrow"):
        r = _recipe(ow.link(role, "fake"))
        assert "ard_seller_activity" in r["prompt"] and "ard_seller_watch" in r["prompt"]
        assert "each of at most 25 words" not in r["prompt"] and "at most 25 words" in r["prompt"]
        assert ow.NARRATE not in r["instructions"]
        assert "demo" not in " ".join([r["title"], r["description"], r["prompt"]]).lower()
    assert "after your owner says yes in the dialog" in _recipe(ow.link("sparrow", "fake"))["instructions"]
    assert "never asks its owner mid-deal" in _recipe(ow.link("tallbrook", "fake"))["instructions"]
    monkeypatch.setenv("ARD_NARRATE", "1")
    for role in ("tallbrook", "sparrow", "becket"):
        r = _recipe(ow.link(role, "fake"))
        assert ow.NARRATE in r["instructions"] and "ARD_NARRATE=1" in r["extensions"][0]["args"]
    assert ow.NARRATE not in _recipe(ow.link("adjudicator", "fake"))["instructions"]


def test_only_opens_a_window_of_the_scenario_the_shell_names(b, capsys):
    with pytest.raises(SystemExit):
        ow.main(["--print", "--only", "maya"])
    assert "not a window of this scenario" in capsys.readouterr().err
    with pytest.raises(SystemExit):
        ow.main(["--print", "--hosted"])


def test_scenario_b_sellers_take_a_typed_answer_where_no_form_is_drawn(b):
    # Claude Code ACP draws no form: the owner's counter, claim and terms-file questions are asked by typed reply,
    # which is read from the window's own Goose record (#1818)
    for role in ("tallbrook", "sparrow"):
        r = _recipe(ow.link(role, "fake"))
        assert any(a.startswith("ARD_GOOSE_DB=") for a in r["extensions"][0]["args"])
        assert "call ard_confirm, then ard_seller_watch again" in r["prompt"]
    assert not any(a.startswith("ARD_GOOSE_DB=") for a in _recipe(ow.link("adjudicator", "fake"))["extensions"][0]["args"])
