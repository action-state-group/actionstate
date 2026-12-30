# SPDX-License-Identifier: Apache-2.0
"""The RUNBOOK's steps that Steven's hand run of 2026-11-26 found missing or wrong, held to the code's own words, so
the walkthrough and Maya's tools cannot drift apart (evidencebook-skills#411, #412, #413, #414)."""
from __future__ import annotations

import inspect
import re
from pathlib import Path

import adjudicator
import flow
import screens

RUNBOOK = (Path(__file__).resolve().parents[1] / "RUNBOOK.md").read_text()


def _run(n: int) -> str:
    """Run ``n`` of "The steps": its section, up to the next heading."""
    m = re.search(rf"^### Run {n}\. .*?(?=^### |^## |\Z)", RUNBOOK, re.M | re.S)
    assert m, f"no Run {n}"
    return m.group(0)


def test_maya_opens_her_kestrel_receipt_after_the_ruling_before_ordering_again():
    """#411: after the adjudicator's not-met ruling (Run 10) and its entry (Run 11), Maya opens her receipt as a page
    while her latest deal is Kestrelwick's, so the seal shows; then the second order."""
    assert "Show the ruling." in _run(10) and "against Kestrelwick Badge Works" in _run(10)  # ruled with no person (#416)
    step = _run(13)
    page, order = step.index("Show your receipt."), step.index("Order 200 more badges.")
    assert page < order
    assert "Didn't go as agreed" in step and "Provisionally ruled: Delivery not met" in step


def test_the_runbook_says_what_a_provisional_ruling_means_where_it_shows_one():
    """actionstate#3390: the window is the adjudicator's own (adjudicator.py CHALLENGE_DAYS)."""
    note = (f'"Provisionally" means either side may still challenge the ruling for {adjudicator.CHALLENGE_DAYS} days; '
            "nothing is asked of you.")
    shown = [line for line in RUNBOOK.splitlines() if "Provisionally ruled: Delivery not met" in line]
    assert len(shown) == 2 and all(note in line for line in shown), shown


def test_before_you_type_gives_no_time_bound_and_says_what_to_do_when_a_card_cannot_be_read():
    """#991: a hosted Run 3 took 76 s against "up to a minute"."""
    para = RUNBOOK.split("\n### Before you type\n\n", 1)[1].split("\n", 1)[0]
    assert not re.search(r"\b(seconds?|minutes?|hours?)\b|\d\s*(s|secs?|min)\b", para)
    assert "wait for the tool's answer before you type again" in para
    assert "In Run 3, if a seller's History card cannot be read or the step ends in an error, do not wait for a retry: type `Show me each seller's History card.` again" in para
    words = "agent is not running"  # the words of a seller on this computer with no card published
    assert f"{words} and its window is closed, open it first" in para and words in inspect.getsource(flow.fetch_card)
    assert "its window is open and still starting, wait until its first answer gives the time its History card is as of" in para
    assert "the `--rail` you opened the windows with" in para and "see [Troubleshooting 5](#troubleshooting)" in para
    assert "Show me each seller's History card." in _run(3)  # the line it says to type is Run 3's
    assert "(#variant-the-seller-who-goes-dark)" in para and "--only kestrel --print" in RUNBOOK  # how to open one window


def test_before_you_type_renders_its_key_links_and_only_the_typed_things_as_code():
    """#1019: the bare backtick of Cmd+` paired with the next one, so the page showed half the paragraph as code."""
    para = RUNBOOK.split("\n### Before you type\n\n", 1)[1].split("\n", 1)[0]
    # As Markdown reads it: left to right, an escaped character is text and a backtick opens a code span.
    spans = re.compile(r"\\(.)|`([^`]*)`")
    assert [m[2] for m in spans.finditer(para) if m[2] is not None] == [
        "Show me each seller's History card.", "--only alder", "--rail"]
    # Only an escaped backtick loses its backslash here: any other escape, as before a link's bracket, stays and fails.
    text = spans.sub(lambda m: "" if m[1] is None else m[1] if m[1] == "`" else m[0], para)
    assert "(Cmd+` moves between windows)" in text
    shown = re.sub(r"<!--.*?-->|^ *```.*?^ *```", "", RUNBOOK, flags=re.M | re.S)  # no heading in these renders
    anchors = {re.sub(r"[^\w\- ]", "", h.lower()).replace(" ", "-") for h in re.findall(r"^#+ (.*)$", shown, re.M)}
    for words, anchor in (("the seller who goes dark", "variant-the-seller-who-goes-dark"),
                          ("Troubleshooting 5", "troubleshooting")):
        assert re.search(rf"(?<![\\!])\[{words}\]\(#{anchor}\)", text), words
        assert anchor in anchors, anchor


def test_the_limit_question_comes_after_the_search_and_one_yes_sets_only_the_limit():
    """#413."""
    step = _run(2)
    assert "no History card and no assessment yet" in step
    assert "your yes sets the limit and nothing more" in step


def test_the_dark_seller_variant_closes_kestrels_window_before_the_dispute():
    """#484: the one variant kept, the seller who goes dark, closes Kestrelwick's window before Run 7 (a window that is open
    answers within seconds), shows the no-answer lines the hand run read, and rejoins the main path at Run 13."""
    heads = re.findall(r"^## (.*)$", RUNBOOK, re.M)
    assert heads.index("Variant: the seller who goes dark") == heads.index("Troubleshooting") - 1
    section = RUNBOOK.split("\n## Variant: the seller who goes dark\n", 1)[1].split("\n## ", 1)[0]
    assert "close Kestrelwick's window" in section and "Kestrelwick Badge Works: no answer yet" in section
    assert "before Run 7, close Kestrelwick's window" in section
    assert "Runs 13 to 16" in section
    last = max(int(n) for n in re.findall(r"^### Run (\d+)\.", RUNBOOK, re.M))
    cited = [int(n) for m in re.findall(r"\bRuns? (\d+)(?: to (\d+))?", section) for n in m if n]
    assert cited and max(cited) <= last


def test_the_dark_seller_variant_says_what_to_do_when_the_card_lacks_the_ruling():
    """#869: the card page's own line, quoted, and what to type then."""
    import pages
    section = RUNBOOK.split("\n## Variant: the seller who goes dark\n", 1)[1].split("\n## ", 1)[0]
    step = section.split("\n5. ", 1)[1]
    assert f'"{pages.LAG_LINE}"' in step and "type `Show my History card.` again" in step


def _leftover_check() -> str:
    """The "nothing of the demo is left running" line of the RUNBOOK's end of run (evidencebook-skills#660)."""
    lines = re.findall(r"^ps -axo .*$", RUNBOOK, re.M)
    assert len(lines) == 1, lines
    return lines[0]


def test_the_leftover_check_skips_a_shell_that_only_names_the_demo_folder(tmp_path):
    """#660: the line printed the shell that ran it (its command line named ~/ard-demo/), so "nothing printed" failed
    for a reason that was not the demo. Fed a process list, it keeps the demo's own processes (a testbed script, its tmux server) and drops each `-c` shell."""
    import subprocess

    fake = tmp_path / "ps.txt"
    demo = ("/Users/x/.config/ard-commerce-demo/.venv/bin/python -m uvicorn "
            "--ssl-keyfile /Users/x/.config/ard-commerce-demo/tls.key")
    fake.write_text("\n".join([
        "  101 /bin/zsh -c cd ~/ard-demo/evidencebook-skills; ps -ax",
        "  102 -zsh",
        "  103 bash -c cd /Users/x/ard-demo/ && ps -ax",
        "  104 sh -c ls /Users/x/ard-demo/",
        "  105 tmux new -s demo cd /Users/x/ard-demo/",
        "  111 tmux new -s ard -c /Users/x/ard-demo/evidencebook-skills",
        "  112 tmux new -s ard /Users/x/ard-demo/evidencebook-skills/examples/ard/testbed.sh",
        "  113 tmux new -s ardent cd /Users/x/ard-demo/",
        # Steven's 12-01c run: the real set-up terminal, whose command line carries the set-up script (#674)
        "  114 tmux new -s ard bash /Users/x/ard-demo/setup.sh 2>&1 | tee /Users/x/ard-demo/setup.log; exec $SHELL",
        "  115 tmux new -s ard bash /Users/x/ard-demo/evidencebook-skills/examples/ard/testbed.sh",
        "  116 tmux new -s ard /Users/x/ard-demo/evidencebook-skills/examples/ard/setup.sh --main",  # no bash, with an argument
        "  117 tmux new -s ard bash /Users/x/ard-demo/evidencebook-skills/examples/ard/setup.sh",  # bash, no argument
        "  118 tmux new -s ard /Users/x/ard-demo/evidencebook-skills/examples/ard/setup.sh2",  # not the set-up script
        "  109 /bin/bash /Users/x/ard-demo/evidencebook-skills/examples/ard/testbed.sh",
        "  110 tmux -L ard-testbed new-session -d -c /Users/x/ard-demo/evidencebook-skills",
        f"  106 {demo}",
        "  107 /Users/x/ard-demo/evidencebook-skills/.venv/bin/python examples/ard/stage.py",
        "  108 /usr/sbin/cfprefsd agent",
    ]) + "\n")
    line = _leftover_check().replace("ps -axo pid=,command=", f"cat {fake}", 1)
    out = subprocess.run(["/bin/bash", "-c", line], capture_output=True, text=True).stdout.split("\n")
    # a shell run with -c is the checking shell; a script or tmux server of the demo is a real leftover
    assert [l.split()[0] for l in out if l] == ["105", "112", "113", "115", "118", "109", "110", "106", "107"]  # #674: only the set-up lines (111 with a -c folder; 114, 116, 117 running setup.sh, with or without bash and arguments) are skipped
    assert subprocess.run(["/bin/bash", "-c", line.replace(str(fake), "/dev/null")], capture_output=True,
                          text=True).stdout == ""


def test_run_13_names_the_page_as_it_appears():
    """#660: the page Maya opens is the receipt, not a "Deal report"."""
    assert "a receipt page for Kestrelwick" in _run(13)
    assert "Deal report" not in RUNBOOK


def test_step_6_recovery_line_is_the_one_open_windows_prints():
    """#660: the line that puts overlapping windows back in quarters is open-windows.py's own TILE command, as the
    script prints it after a failed tile, so the RUNBOOK and the script cannot drift apart."""
    import importlib.util
    spec = importlib.util.spec_from_file_location("open_windows", Path(__file__).resolve().parents[1] / "goose" / "open-windows.py")
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    step = re.search(r"^### 6\. .*?(?=^### )", RUNBOOK, re.M | re.S).group(0)
    assert f"```\n{mod.TILE_LINE}\n```" in step
    assert "Window, Move & Resize, then Quarters under Arrange" in step  # the by-hand way stays for a failed osascript


def test_no_step_tells_the_guest_to_click_submit():
    """#679: with Claude Code ACP every question is a typed answer, so no step says "Submit"; the form's button is
    named only as "the form's button" for a provider that draws one."""
    assert "Submit" not in RUNBOOK
    assert "cannot see or answer" not in RUNBOOK  # Maya's agent does see a typed question (Sherlock2): only the answer is the guest's
    assert "dialog" not in RUNBOOK.split("\n## Troubleshooting\n")[0]  # a guest sees questions (Sherlock2); item 8 is the terminal's
    for n in (2, 6, 7, 14):
        assert "and Submit" not in _run(n)
    assert "answer Buy anyway" in _run(6) and "answer Dispute" in _run(7) and "answer Received" in _run(14)


def test_step_1_has_one_command_and_says_what_each_choice_leads_to():
    """#1852, #1837: an outsider sees one command, each choice says what appears and what to type, and the Expect line
    shows the check passed (setup.sh's last line). Action State's own commands have their own section."""
    step = re.search(r"^### 1\. .*?(?=^### )", RUNBOOK, re.M | re.S).group(0)
    assert len(re.findall(r"^```$", step, re.M)) == 2 and "--main" not in step.split("**Expect:**")[0].replace("`--main`", "")
    assert "has you check that the model answers `hello`" in step
    assert "type **1**" in step and "type **2**" in step and "Type `hello` in the chat" in step
    assert "Set-up is done at evidencebook-skills" in step and "provider" in step.split("**Expect:**")[1]
    own = RUNBOOK.split("\n## Action State's own set-up\n", 1)[1].split("\n## ", 1)[0]
    assert "setup.sh\" --main" not in step and len(re.findall(r"^```$", own, re.M)) == 4


def test_the_steps_run_1_to_8_then_the_runs_and_the_shut_down_is_not_a_third_numbering():
    """#651: the shut-down after Run 16 is a heading of its own, not "9."; RUNBOOK-DNS.md names it by title."""
    nums = [int(n) for n in re.findall(r"^### (\d+)\. ", RUNBOOK, re.M)]
    assert nums == list(range(1, 9))
    assert re.search(r"^### Shut down and reset \(after Run 16\)$", RUNBOOK, re.M)
    dns = (Path(__file__).resolve().parents[1] / "RUNBOOK-DNS.md").read_text()
    assert 'shut down with "Shut down and reset" in RUNBOOK.md' in dns and "step 9" not in dns
    assert "answered your `hello`" not in RUNBOOK  # setup.sh does not check the hello: the guest does
    assert not re.search(r"\bsteps? (?:\d+ to )?9\b", RUNBOOK + dns), "step 9 no longer exists"


def test_the_testbed_section_names_the_goose_cli_path_for_bring_up_reentry_and_shut_down():
    """#726: PR 637 dropped the `--agents cli` path PR 538 documented; an agent with no screen needs all three."""
    section = RUNBOOK.split("\n## The testbed: every role in one step\n", 1)[1].split("\n## ", 1)[0]
    assert "testbed.sh --agents cli" in section
    assert "Ctrl-C until it prints \"session closed\"" in section and "testbed.py reopen --agents cli" in section
    assert "testbed.py down --agents cli" in section


def _step(n: int) -> str:
    m = re.search(rf"^### {n}\. .*?(?=^### |^## |\Z)", RUNBOOK, re.M | re.S)
    assert m, f"no step {n}"
    return m.group(0)


def test_the_wait_before_the_windows_sits_in_step_6_with_its_reason():
    """#737: step 5 sends the reader straight to step 6, so the wait for the time step 4 printed is stated there, with
    what goes wrong without it, not only in step 4."""
    assert "two minutes" not in _step(4)
    six = _step(6)
    assert six.index("First wait until the time step 4 printed") < six.index("```")
    assert "waits until that time to publish its card" in six
    assert "once the time step 4 printed has come" in _step(5)


def test_dns_aid_is_glossed_where_the_runbook_first_names_it():
    """#738."""
    first = RUNBOOK.index("DNS-AID")
    assert RUNBOOK[first:first + 120].startswith("DNS-AID (a way for an agent to find a seller by looking its name up")


def test_step_6_does_not_send_a_short_screens_overlap_to_the_retile_line():
    """#736: the overlap the script reports as the screen's cannot be removed by tiling again."""
    six = _step(6)
    assert "as far as this screen allows" in six and "which this line cannot remove" in six


def test_the_testbed_section_waits_for_the_printed_time_like_step_6():
    """#737: no place says "two minutes after the sample history" while step 6 says to wait until the printed time."""
    assert "two minutes after the sample history" not in RUNBOOK.lower()
    assert RUNBOOK.lower().count("wait until the time the sample history line printed") == 2


def test_runs_2_4_13_and_14_hold_alder_over_a_220_dollar_order_limit_in_the_codes_words(monkeypatch):
    """#1844, #2037: Run 2's per-order limit sits between the two prices, so Run 4 shows the over-limit line for Aldermoss in the
    words screens.over_limit_line prints, Run 13 points back to it, and Run 14's held question gains that reason. The runs are
    written in dollars (the main run); the msat figures of the older run are one stated sentence in "Before you type"."""
    import types

    import limits
    import party
    monkeypatch.setattr(party, "CURRENCY", "USD")  # the dollar run's words, as the process prints them with ARD_RAIL=ucp
    # the viewer's form, stood in: the macOS job runs this file without the words command (test_units asks for the real one)
    monkeypatch.setattr(party, "money", lambda cents: f"${cents // 100:,}.{cents % 100:02d}")
    assert "$220 for any one order and $440 over 7 days" in _run(2)
    alder = types.SimpleNamespace(verdict="GO", price_msat=24000)
    line = screens.over_limit_line(alder, limits.Limits(per_order=22000, weekly=44000))
    assert line and f'"{line}"' in _run(4), line
    assert '"Good to buy" for Kestrelwick at $200.00' in _run(4) and '"Good to buy" for both' not in _run(4)
    assert screens.OVER_LIMIT_PREFIX in _run(13) and "$220.00 limit for one order" in _run(13)
    assert "Over your $220 per-order limit" in _run(14) and "the 7-day total is $440.00" in _run(14)
    assert "1,500 msat for any one order and 3,000 msat over 7 days" in _run(2)  # the older run's message stays beside it
    assert "read each dollar figure as its msat one: Kestrelwick Badge Works 1 sat, Aldermoss Badge Works 2 sat" in RUNBOOK


def test_run_8_expects_the_sellers_short_reply_and_points_to_the_folded_tool_lines():
    """#1898 F1: the seller's skill answers "what happened" in one or two sentences, the events being in the tool's lines,
    which Goose Desktop folds; Run 8 expected a list in the reply."""
    step = _run(8)
    assert "the list: deal agreed" not in step
    assert "one or two sentences" in step and "Goose shows them folded" in step
