# SPDX-License-Identifier: Apache-2.0
"""The presenter's dialogs (Set limit, the payment's, Received, Dispute, the ruling's), each a form in the party's own
Goose window (MCP elicitation, evidencebook-skills#418): only the yes answer approves; everything else refuses. The
window is a real MCP client over memory streams here, so no Goose and no engine is needed."""
from __future__ import annotations

import os
import re
import subprocess
import time
import sys
from pathlib import Path

import types

import anyio
import pytest
from mcp import types as mt
from mcp.client.client import Client

import desktop_server as ds

HERE = Path(__file__).resolve().parents[1]


def pay_dialog(summary: str) -> bool:
    return ds.ask_person("Approve this payment", summary, "Pay")


# -- the mapping from the window's answer, with the window stubbed ----------------------------------------------------

def window(monkeypatch, *answers, took=60.0):
    """The window answers each ask in turn: an ElicitResult, or an exception to raise. ``took`` seconds pass per ask."""
    asked, clock = [], [0.0]
    monkeypatch.setattr(ds.time, "monotonic", lambda: clock[0])
    queue = list(answers)

    def ask(ctx, message, schema, wait_s):
        asked.append((message, schema, wait_s))
        clock[0] += min(took, wait_s)
        a = queue.pop(0)
        if isinstance(a, BaseException):
            raise a
        return a
    monkeypatch.setattr(ds, "_ask_window", ask)
    monkeypatch.setattr(ds._call, "ctx", object(), raising=False)
    return asked


def said(answer: str) -> mt.ElicitResult:
    return mt.ElicitResult(action="accept", content={ds.ANSWER_FIELD: answer})


def test_only_the_pay_answer_approves(monkeypatch):
    window(monkeypatch, said("Pay"))
    assert pay_dialog("Pay Aldermoss 289 msat") is True


@pytest.mark.parametrize("answer,took,expected", [
    (said("Pay"), 60, "yes"),
    (said("Cancel"), 60, ds.NO),                                     # the preset safe answer, submitted
    (mt.ElicitResult(action="accept", content={}), 60, ds.NO_ANSWER),  # submitted with nothing chosen
    (said("pay"), 60, ds.NO_ANSWER),                                 # never a near match
    (RuntimeError("Elicitation not supported"), 0.1, ds.NOT_SHOWN),  # a window that cannot show a form
    # the Claude Code adapter auto-declines a form its client cannot draw: never the presenter's no
    (mt.ElicitResult(action="decline"), 0.1, ds.NOT_SHOWN),
])
def test_the_dialog_says_how_it_ended_so_a_timeout_is_never_called_a_decline(monkeypatch, answer, took, expected):
    # #239 finding 11: a dialog that timed out was reported as "declined"
    window(monkeypatch, answer, took=took)
    assert ds.dialog_answer("Approve this payment", "Pay X", "Pay") == expected
    assert expected == "yes" or "declined" not in ds.NOT_YES[expected] or expected == ds.NO


def test_a_form_the_window_did_not_draw_is_logged_as_that_never_as_a_decline(monkeypatch):
    """#1839: the line agent.log gets for a form ended at once says the window drew no form and the question goes
    to chat, so nobody reading it takes a chat-answered dialog for a decline."""
    lines = []
    monkeypatch.setattr(ds, "_log", lines.append)
    window(monkeypatch, mt.ElicitResult(action="decline"), took=0.1)
    assert ds.dialog_answer("Approve this payment", "Pay X", "Pay") == ds.NOT_SHOWN
    assert len(lines) == 1 and "the window drew no form" in lines[0] and "chat" in lines[0], lines
    assert "not shown" not in lines[0] and "decline" in lines[0]  # the raw end is still named, but not as the verdict


def test_no_window_means_not_shown(monkeypatch):
    monkeypatch.setattr(ds._call, "ctx", None, raising=False)
    assert ds.dialog_answer("Approve this payment", "Pay X", "Pay") == ds.NOT_SHOWN


@pytest.mark.parametrize("ended", [
    mt.ElicitResult(action="cancel"),                          # Goose Desktop's own expiry of the form it drew
    RuntimeError("Elicitation request timed out or failed"),  # Goose's MCP client at its 300 s (mcp_client.rs)
])
def test_a_form_goose_ends_after_it_was_shown_is_no_answer_and_never_asked_again(monkeypatch, ended):
    # #438: Goose 1.59.2 ends a form after 300 s and fails the call, so the form waits 5 minutes and is asked once
    asked = window(monkeypatch, ended, took=300)
    assert ds.dialog_answer("Approve this payment", "Pay X", "Pay") == ds.NO_ANSWER
    assert len(asked) == 1 and asked[0][2] == ds.DIALOG_GIVE_UP_S
    assert ds.FORM_LIMIT_S == 300 and ds.DIALOG_GIVE_UP_S == 600  # 600 is the typed reply's wait


def test_the_give_up_time_is_600_s_unless_a_test_run_sets_it():
    # #1101: a timeout is checked in 30 s or less, never by waiting 10 minutes
    assert ds.DEFAULT_DIALOG_GIVE_UP_S == 600 and ds.dialog_give_up_s({}) == 600 and ds.dialog_give_up_s({"ARD_DIALOG_GIVE_UP_S": ""}) == 600
    assert ds.dialog_give_up_s({"ARD_DIALOG_GIVE_UP_S": "30"}) == 30 and ds.dialog_give_up_s({"ARD_DIALOG_GIVE_UP_S": "2.5"}) == 2.5
    for bad in ("0", "-5", "soon", "inf", "nan"):
        with pytest.raises(SystemExit, match="ARD_DIALOG_GIVE_UP_S"):
            ds.dialog_give_up_s({"ARD_DIALOG_GIVE_UP_S": bad})


def test_the_question_says_its_wait_in_the_unit_it_is_set_in(monkeypatch):
    assert ds._wait_words(600) == "10 minutes" and ds._wait_words(30) == "30 seconds" and ds._wait_words(60) == "1 minute"
    assert ds._wait_words(90) == "90 seconds" and ds._wait_words(2.5) == "2.5 seconds"


def test_a_form_round_never_waits_past_the_give_up_time():
    # an answer after a test run's 30 s is not taken; the default keeps Goose's 300 s plus 30 s
    assert ds.round_wait_s(30) == 30 and ds.round_wait_s(600) == ds.FORM_LIMIT_S + 30 == 330


def test_the_deadline_is_a_local_clock_time_with_seconds_when_the_wait_is_not_whole_minutes():
    import time as t
    epoch = t.mktime((2026, 12, 9, 22, 42, 7, 0, 0, -1))
    zone = t.strftime("%Z", t.localtime(epoch))
    assert ds.clock_words(epoch) == f"10:42 PM {zone}" and ds.clock_words(epoch, False) == f"10:42:07 PM {zone}"


def test_the_named_minute_is_the_moment_the_wait_really_ends(monkeypatch):
    # Codex round 2: the question said 10:42 while the wait ran to 10:42:57; now the end is rounded up to the minute it names
    import time as t
    now = t.mktime((2026, 12, 9, 22, 32, 57, 0, 0, -1))
    assert ds.DIALOG_GIVE_UP_S == 600
    end = ds.typed_deadline(now)
    zone = t.strftime("%Z", t.localtime(end))
    assert ds.clock_words(end) == f"10:43 PM {zone}" and end % 60 == 0 and 600 <= end - now < 660
    monkeypatch.setattr(ds, "DIALOG_GIVE_UP_S", 30)  # a test run's wait is not rounded
    assert ds.typed_deadline(now) == now + 30
    monkeypatch.setattr(ds, "DIALOG_GIVE_UP_S", 600)
    monkeypatch.setattr(ds.time, "time", lambda: now)
    job = ds._Job()
    job.pause("Approve this payment", "Pay X", "Pay", "Cancel")
    assert f"If you don't answer by 10:43 PM {zone}, nothing will be paid." in ds._question_text(job)


def test_a_retry_of_a_form_round_that_is_over_runs_nothing(monkeypatch):
    # Codex round 2: after a short give-up the form can still be open in the window; its late answer must not run the step again
    from types import SimpleNamespace
    ran = []

    @ds._tool("maya")
    def probe() -> None:
        ran.append(1)
        print("ran")
    out = probe(ard_request=SimpleNamespace(request_state="gone", input_responses={}))
    assert ran == [] and out == f"{ds.STALE_ROUND} Nothing was done and nothing was paid."


def test_a_question_that_does_not_move_money_keeps_its_wait_words(monkeypatch):
    job = ds._Job()
    job.pause("Set your per-order limit", "Set 1,000 msat.", "Set limit", "Cancel")
    out = ds._question_text(job)
    assert "no reply within 10 minutes means Cancel." in out and "nothing will be paid" not in out


def test_a_late_answer_sentence_keeps_its_words_at_the_default_wait():
    assert ds.HELD_LATE == "Your answer came after the 10 minutes, so it was not used. Nothing was paid."


def test_the_dialog_s_own_end_is_no_answer(monkeypatch):
    window(monkeypatch, TimeoutError())
    assert ds.dialog_answer("Approve this payment", "Pay X", "Pay") == ds.NO_ANSWER


def test_a_form_ended_at_once_was_not_shown_and_is_not_asked_again(monkeypatch):
    # a window that cannot draw the form cancels it at once
    asked = window(monkeypatch, mt.ElicitResult(action="cancel"), took=0.1)
    assert ds.dialog_answer("Approve this payment", "Pay X", "Pay") == ds.NOT_SHOWN
    assert len(asked) == 1


@pytest.mark.parametrize("title,yes,no", [
    ("Set your spending limit", "Set limit", "Cancel"),
    ("Approve this payment", "Pay", "Cancel"),
    ("This order needs your OK", "Buy anyway", "Don't buy"),
    ("Confirm what you received", "Received", "Cancel"),
    ("Dispute this delivery", "Dispute", "Cancel"),
])
def test_every_dialog_presets_the_safe_answer(monkeypatch, title, yes, no):
    asked = window(monkeypatch, said(no))
    assert ds.dialog_answer(title, "the words", yes, no) == ds.NO
    message, schema, _ = asked[0]
    field = schema["properties"][ds.ANSWER_FIELD]
    assert field["enum"] == [no, yes] and field["default"] == no and schema["required"] == [ds.ANSWER_FIELD]
    assert message.startswith(title) and message.endswith("the words.")


def test_quotes_in_the_words_are_shown_as_they_are_sealed(monkeypatch):
    asked = window(monkeypatch, said("Cancel"))
    pay_dialog('x" & (do shell script "id") & "')
    assert asked[0][0] == "Approve this payment. " + ds.dialog_text('x" & (do shell script "id") & "') + "."


def test_the_dialog_names_no_demo(monkeypatch):
    asked = window(monkeypatch, said("Cancel"))
    pay_dialog("Pay Aldermoss Badge Works 289 msat over Lightning: this moves real money.")
    assert asked[0][0].startswith("Approve this payment.") and "demo" not in asked[0][0].lower()


def test_no_osascript_in_the_dialogs():
    src = Path(ds.__file__).read_text()
    assert "osascript" not in src and "display dialog" not in src and "display notification" not in src


def test_summary_wording_names_the_rail():
    # the text the presenter reads: real money on the real rails, none on the simulated one, and no word of a demo
    src = open(ds.__file__).read()
    assert 'over Lightning: this moves real money, to a wallet {shared} share"' in src and '"on the simulated rail: no money moves"' in src
    assert "REAL Lightning rail" not in src
    assert "settles to the demo" not in src and "ARD demo: approve" not in src


def test_the_assess_tool_description_names_no_demo():
    # the agent may repeat its tool description on screen
    assert "demo" not in (ds.ard_assess.__doc__ or "").lower()


def test_approval_none_is_refused_on_a_real_rail(monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    monkeypatch.setenv("ARD_RAIL", "local")
    with pytest.raises(RuntimeError, match="refused on the local rail"):
        ds.gate_off()


# -- through a real MCP client: the form goes to the window, and only the window's answer comes back ------------------

@ds._tool(ds.ROLE)
def ard_test_dialog(words: str) -> None:
    """A tool that asks one dialog, for these tests only."""
    print(ds.dialog_answer("Approve this payment", words, "Pay"))


def call(answer, timeout_s: float = 30, meta: dict | None = None):
    """Call ard_test_dialog through an MCP client whose window answers with ``answer(params)``; its text and the
    forms the window was asked."""
    forms = []

    async def elicit(context, params):
        forms.append(params)
        return answer(params)

    async def run():
        async with Client(ds.server, mode="legacy", elicitation_callback=elicit) as client:
            with anyio.fail_after(timeout_s):
                result = await client.call_tool("ard_test_dialog", {"words": "Pay Aldermoss 289 msat"}, meta=meta)
        return result.content[0].text, forms
    return anyio.run(run)


def test_the_form_reaches_the_window_and_its_answer_comes_back():
    text, forms = call(lambda p: said("Pay"))
    assert text == "yes" and len(forms) == 1
    assert forms[0].message == "Approve this payment. Pay Aldermoss 289 msat."
    assert forms[0].requested_schema["properties"][ds.ANSWER_FIELD]["default"] == "Cancel"


def test_the_safe_answer_from_the_window_refuses():
    assert call(lambda p: said("Cancel"))[0] == ds.NO


def test_a_window_without_forms_is_not_shown():
    assert call(lambda p: mt.ErrorData(code=mt.INVALID_REQUEST, message="Elicitation not supported"))[0] == ds.NOT_SHOWN


def test_the_form_carries_back_the_tool_call_goose_named():
    # Goose puts a form in the chat and tool call whose ids it reads back from the form's _meta (ds.ECHOED_META)
    meta = {"agent-session-id": "s-1", "agent-tool-call-request-id": "call-7", "other": "x"}
    _, forms = call(lambda p: said("Pay"), meta=meta)
    got = forms[0].meta if isinstance(forms[0].meta, dict) else forms[0].meta.model_dump(by_alias=True)
    assert {k: got.get(k) for k in ds.ECHOED_META} == {"agent-session-id": "s-1", "agent-tool-call-request-id": "call-7"}
    assert "other" not in got


def test_two_calls_at_once_each_get_their_own_answer():
    # two dialogs open at the same time in one window: each answer reaches only the call that asked it
    async def elicit(context, params):
        await anyio.sleep(0.2 if "first" in params.message else 0)  # the second is answered first
        return said("Pay" if "first" in params.message else "Cancel")

    async def run():
        out = {}
        async with Client(ds.server, mode="legacy", elicitation_callback=elicit) as client:
            async def one(words):
                out[words] = (await client.call_tool("ard_test_dialog", {"words": words})).content[0].text
            with anyio.fail_after(30):
                async with anyio.create_task_group() as tg:
                    tg.start_soon(one, "first")
                    tg.start_soon(one, "second")
        return out
    assert anyio.run(run) == {"first": "yes", "second": ds.NO}


def test_the_request_context_is_no_input_of_any_tool():
    async def run():
        async with Client(ds.server, mode="legacy") as client:
            return (await client.list_tools()).tools
    for tool in anyio.run(run):
        assert "ard_request" not in tool.input_schema.get("properties", {}), tool.name


# -- the party's own agent cannot answer its own dialog ----------------------------------------------------------------

#: Every tool each window's agent has, and its inputs. A dialog's answer comes only from the window's form, or from the
#: person's own typed message in Goose's record of the chat (the tests above and below); none of these tools takes an
#: answer (ard_confirm takes no input and only collects what the record says), so the agent has no button to press.
#: A new tool fails this test until it is added here, after checking that it answers no dialog.
TOOLS = {
    "maya": {"ard_find_sellers": ["ask", "per_order_msat", "weekly_msat"],
             "ard_set_limit": ["per_order_msat", "weekly_msat"], "ard_show_listing": ["seller"],
             "ard_set_card_rule": ["require_new_card"],
             "ard_show_history": [], "ard_assess": [], "ard_pick": ["said", "seller"], "ard_pay": ["seller"],
             "ard_confirm_received": ["seller", "deal"], "ard_countersign": ["seller", "deal"],
             "ard_dispute": ["seller", "deal"], "ard_show_limit": [], "ard_open_card_page": ["seller"],
             "ard_open_receipt_page": ["deal", "seller", "earlier"], "ard_confirm": [],
             "ard_ucp_find": ["query"], "ard_ucp_buy": ["product", "quantity", "seller"],
             "ard_ucp_order": ["seller"],  # the buy's dialog is the window's form (ucp/demo.py)
            "ard_acp_find": ["query"], "ard_acp_buy": ["product", "quantity", "seller"],
            "ard_acp_order": ["seller"]},  # the ACP run's tools, the same (acp/demo.py, evidencebook#2053)
    "alder": {"ard_help": [], "ard_seller_activity": [], "ard_seller_watch": [], "ard_open_card_page": [],
              "ard_open_receipt_page": ["deal", "earlier"]},
    "adjudicator": {"ard_case": [], "ard_case_activity": [], "ard_open_case_page": ["deal"], "ard_ruling": []},  # it rules on its own: no tool records a ruling (#416)
}
TOOLS["kestrel"] = TOOLS["alder"]

LIST = """
import anyio, json, sys
from mcp.client.client import Client
import desktop_server as ds
async def run():
    async with Client(ds.server, mode="legacy") as c:
        return {t.name: sorted(t.input_schema.get("properties", {})) for t in (await c.list_tools()).tools}
print(json.dumps(anyio.run(run)))
"""


DESCRIBE_PAY = """
import anyio, sys
from mcp.client.client import Client
import desktop_server as ds
async def run():
    async with Client(ds.server, mode="legacy") as c:
        return {t.name: t.description for t in (await c.list_tools()).tools}["ard_pay"]
print(anyio.run(run))
"""


def test_after_a_payment_dialog_times_out_maya_is_told_so_and_asked_nothing():
    # Sherlock2 on #418 (2026-11-27): Goose ends a form after 5 minutes with an error that replaces the step's text, so
    # the pay tool's description, as Maya's window lists it, says what to say: nothing was paid, and the offer to order
    # again that follows Don't buy, as a statement and never a question (#584: the next dialog is the one confirmation)
    env = {**os.environ, "ARD_ROLE": "maya", "PYTHONPATH": os.pathsep.join([str(HERE), *sys.path])}
    env.pop("ARD_RAIL", None)
    run = subprocess.run([sys.executable, "-c", DESCRIBE_PAY], env=env, capture_output=True, text=True, cwd=HERE,
                         stdin=subprocess.DEVNULL, timeout=60)
    assert run.returncode == 0, run.stderr
    doc = " ".join(run.stdout.split())
    # #926: the other seller only when its assessment said GO, as the dialog's own "Nothing was paid" sentence does
    assert ('say "The approval timed out, so nothing was paid. Say if you want to order from <the seller> again." and, only when '
            "the most recent ard_assess line for the other seller said Good to buy or Needs your OK, end it \"again, or choose the other seller.\" "
            "instead (a seller that was neither cannot be picked), no question; if she asks for the same seller again, call ard_pay "
            "again: its dialog asks her; if she chooses the other seller, call ard_pick for it first.") in doc
    assert "Want me to order again" not in doc


@pytest.mark.parametrize("role", sorted(TOOLS))
def test_no_tool_of_the_agent_answers_a_dialog(role):
    env = {**os.environ, "ARD_ROLE": role, "PYTHONPATH": os.pathsep.join([str(HERE), *sys.path])}
    run = subprocess.run([sys.executable, "-c", LIST], env=env, capture_output=True, text=True, cwd=HERE,
                         stdin=subprocess.DEVNULL, timeout=60)
    assert run.returncode == 0, run.stderr
    import json
    assert json.loads(run.stdout) == {k: sorted(v) for k, v in TOOLS[role].items()}
    src = Path(ds.__file__).read_text()
    # the only place a dialog's answer is read: the window's own response to the form it was sent
    assert src.count("_ask_window(") == 2 and src.count("result.content") == 1


# -- the typed reply, when the window cannot show a form (Claude Code ACP) --------------------------------------------

import json as _json
import threading
import sqlite3 as _sqlite3


class Record:
    """Goose's record of its chats (sessions.db), as Goose 1.59.2 writes it: the tables and columns the dialog reads."""

    def __init__(self, path):
        self.path = path
        con = _sqlite3.connect(path)
        con.execute("CREATE TABLE messages (id INTEGER PRIMARY KEY AUTOINCREMENT, message_id TEXT, session_id TEXT NOT "
                    "NULL, role TEXT NOT NULL, content_json TEXT NOT NULL, created_timestamp INTEGER NOT NULL)")
        con.commit()
        con.close()

    def add(self, session, role, content, at=None):
        con = _sqlite3.connect(self.path)
        con.execute("INSERT INTO messages (session_id, role, content_json, created_timestamp) VALUES (?, ?, ?, ?)",
                    (session, role, _json.dumps(content), int(at if at is not None else __import__("time").time())))
        con.commit()
        con.close()

    def typed(self, session, text, at=None):
        self.add(session, "user", [{"type": "text", "text": text}], at)


@pytest.fixture
def record(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_GOOSE_DB", str(tmp_path / "sessions.db"))
    monkeypatch.setenv("ARD_HOME", str(tmp_path / "home"))
    monkeypatch.setattr(ds, "REPLY_POLL_S", 0.05)
    monkeypatch.setattr(ds, "CONFIRM_WAIT_S", 2)
    ds._waiting.clear()
    yield Record(tmp_path / "sessions.db")
    # end every worker this test started before its patches go: none may read a later test's record
    ds._shutdown.set()
    for job in list(ds._waiting) + list(ds._rounds.values()):
        job.done.wait(5)
    ds._waiting.clear()
    ds._rounds.clear()
    ds._shutdown.clear()


def no_form(monkeypatch):
    monkeypatch.setattr(ds, "_form_answer", lambda *a: ds.NOT_SHOWN)


@ds._tool(ds.ROLE)
def ard_test_typed() -> None:
    """A tool that asks one dialog, for these tests only."""
    print("before the question")
    how = ds.dialog_answer("Approve this payment", "Pay Kestrelwick Badge Works 1,000 msat.", "Buy anyway", "Don't buy")
    print(f"answer: {how}{ds.typed_note()!r}")


def call_typed_tool(monkeypatch, tool, meta=None):
    ctx = types.SimpleNamespace(request_context=types.SimpleNamespace(meta={"agent-session-id": "chat-1"} if meta is None else meta, session=None),
                                request_id="1")
    real = ds._run_job
    monkeypatch.setattr(ds, "_run_job", lambda job, fn, a, k, c, tok: real(job, fn, a, k, ctx, tok))
    return tool()


def call_typed(monkeypatch, meta):
    return call_typed_tool(monkeypatch, ard_test_typed, meta)


@ds._tool(ds.ROLE)
def ard_test_search_limit() -> None:
    """A tool shaped like ard_find_sellers' end: sellers listed, then the Set limit dialogs for the amounts the ask named
    (2,000 msat per order, 3,000 msat over 7 days), for these tests only."""
    import limits
    s = types.SimpleNamespace(pay_lock=threading.Lock(), maya=object(), pack=None)
    print("found: Seller Two   2,000 msat   listing checks out")
    sealed = {}
    orig_seal, orig_sealed = limits.seal, limits.sealed
    limits.seal = lambda maya, limit, said, period=None: sealed.__setitem__(period, (limit, said))
    limits.sealed = lambda maya: limits.Limits(**{p: v[0] for p, v in sealed.items()})
    try:
        ds._ask_limit(s, {"per_order": 2000, "weekly": 3000}, after_search=True)
    finally:
        limits.seal, limits.sealed = orig_seal, orig_sealed
    print(f"sealed: {sealed!r}")


def test_the_search_s_limit_dialogs_by_typed_reply_ask_one_amount_at_a_time_and_seal_each_on_its_own_exact_reply(
        monkeypatch, record):
    # Kimi's round 1 on #572 (the search's yes path on the Claude Code route: results, then the question, then the
    # outcome by ard_confirm with the typed reply sealed beside the dialog's words), with two amounts (#562): the second
    # question waits for its own reply, and the first reply never answers it. A window that showed no form for the first
    # dialog is not asked a form again for the second: the hand run found the call's request already answered then, and
    # the client was handed a form it cannot draw
    asked = []

    def one_form_try(*a):
        asked.append(a[0])
        assert len(asked) == 1, f"a form was asked again for {a[0]!r} after the window showed none"
        return ds.NOT_SHOWN
    monkeypatch.setattr(ds, "_form_answer", one_form_try)
    ctx = types.SimpleNamespace(request_context=types.SimpleNamespace(meta={"agent-session-id": "chat-1"}, session=None),
                                request_id="1")
    real = ds._run_job
    monkeypatch.setattr(ds, "_run_job", lambda job, fn, a, k, c, tok: real(job, fn, a, k, ctx, tok))
    first = ard_test_search_limit()
    assert first.startswith("found: Seller Two") and "Set your per-order limit to 2 sat" in first
    assert "type exactly: Set limit" in first and "sealed:" not in first and "7-day" not in first
    record.typed("chat-1", "set limit to 2000")
    assert 'Your reply was: "set limit to 2000"' in ds.ard_confirm()
    record.typed("chat-1", "Set limit.")
    second = ds.ard_confirm()  # the first yes seals the per-order limit only; the 7-day limit is asked next
    assert "Set your 7-day limit to 3 sat" in second and "type exactly: Set limit" in second
    assert "sealed:" not in second and "No reply from the person yet" in ds.ard_confirm()  # the first reply is not this one's
    record.typed("chat-1", "Set limit")
    out = ds.ard_confirm()
    assert "Your spending limits: 2 sat for any one order; 3 sat in total over 7 days" in out
    assert "'per_order': (2000, " in out and "'weekly': (3000, " in out
    assert "Answered by a typed reply in the chat: Set limit." in out and "Answer: Set limit" in out


@ds._tool(ds.ROLE)
def ard_test_two_dialogs() -> None:
    """A tool that asks two dialogs in one call, for these tests only."""
    first = ds.dialog_answer("Set your per-order limit", "Set it?", "Set limit")
    second = ds.dialog_answer("Set your 7-day limit", "Set it?", "Set limit")
    print(f"answers: {first} {second}")


def test_a_window_that_showed_the_first_form_is_asked_the_second_as_a_form_too(monkeypatch, record):
    # Codex on #562: on Goose's own provider typed_window is set only by a fallback, so Goose Desktop (forms drawn) never
    # gets typed replies; the Claude Code ACP route sets it at once (#2044, the test below)
    forms, typed = [], []
    monkeypatch.setattr(ds, "_form_answer", lambda title, *a: forms.append(title) or "yes")
    monkeypatch.setattr(ds, "_typed_answer", lambda title, *a: typed.append(title) or "yes")
    assert "answers: yes yes" in call_typed_tool(monkeypatch, ard_test_two_dialogs)
    assert forms == ["Set your per-order limit", "Set your 7-day limit"] and typed == []


def test_under_claude_code_every_dialog_is_asked_by_typed_reply_without_a_form(monkeypatch, record):
    # evidencebook#2044: through the Claude Code ACP adapter a form reaches Goose Desktop 1.59.2, which declines it, and
    # the window's next turn is stored but never drawn; so no form is tried on that route, for the first dialog either
    forms, typed = [], []
    monkeypatch.setattr(ds, "_form_answer", lambda title, *a: forms.append(title) or "yes")
    monkeypatch.setattr(ds, "_typed_answer", lambda title, *a: typed.append(title) or "yes")
    out = call_typed_tool(monkeypatch, ard_test_two_dialogs, {"claudecode/toolUseId": "toolu_abc"})
    assert "answers: yes yes" in out
    assert forms == [] and typed == ["Set your per-order limit", "Set your 7-day limit"]


def test_under_claude_code_a_scenario_b_seller_s_dialog_is_asked_by_typed_reply_without_a_form(monkeypatch, record):
    # #2044 on a seller window: the tester's hand run of #1920 found Brackwillow Desk Supply's terms-file question tried as a form and
    # declined first (agent.log "dialog 'Your offer-terms file' not shown: 'decline'"); the scenario B sellers' dialogs
    # are typed (#1818), so on the Claude Code route they skip the form too
    monkeypatch.setattr(ds, "ROLE", "tallbrook")
    monkeypatch.setattr(ds, "_B_SELLERS", ("tallbrook", "sparrow"))
    forms, typed = [], []
    monkeypatch.setattr(ds, "_form_answer", lambda title, *a: forms.append(title) or "yes")
    monkeypatch.setattr(ds, "_typed_answer", lambda title, *a: typed.append(title) or "yes")
    assert "answers: yes yes" in call_typed_tool(monkeypatch, ard_test_two_dialogs, {"claudecode/toolUseId": "toolu_abc"})
    assert forms == [] and typed == ["Set your per-order limit", "Set your 7-day limit"]


def test_goose_s_own_provider_still_gets_the_form_first_even_with_a_claude_code_id(monkeypatch, record):
    # the route is Claude Code's only without Goose's agent-session-id (chat_of tells them apart the same way)
    forms, typed = [], []
    monkeypatch.setattr(ds, "_form_answer", lambda title, *a: forms.append(title) or "yes")
    monkeypatch.setattr(ds, "_typed_answer", lambda title, *a: typed.append(title) or "yes")
    call_typed_tool(monkeypatch, ard_test_two_dialogs, {"agent-session-id": "chat-1", "claudecode/toolUseId": "toolu_abc"})
    assert forms == ["Set your per-order limit", "Set your 7-day limit"] and typed == []


def test_the_typed_fallback_ends_with_its_call_and_the_next_call_tries_a_form_first(monkeypatch, record):
    forms, typed = [], []
    monkeypatch.setattr(ds, "_form_answer", lambda title, *a: forms.append(title) or ds.NOT_SHOWN)
    monkeypatch.setattr(ds, "_typed_answer", lambda title, *a: typed.append(title) or "yes")
    for _ in range(2):
        assert "answers: yes yes" in call_typed_tool(monkeypatch, ard_test_two_dialogs)
    # per call: one form try (the first dialog), then both dialogs by typed reply; the second call starts over
    assert forms == ["Set your per-order limit"] * 2
    assert typed == ["Set your per-order limit", "Set your 7-day limit"] * 2


def test_without_a_form_the_tool_returns_the_question_and_the_exact_reply(monkeypatch, record):
    no_form(monkeypatch)
    out = call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    assert out.startswith("before the question")
    # Sherlock2 on #433: the words to show are fenced, and the agent's own instructions stay outside the fence
    fence = "-" * 40
    shown = out.split(fence)[1]
    assert "Approve this payment\nPay Kestrelwick Badge Works 1,000 msat." in shown
    assert "type exactly: Buy anyway" in shown and "type exactly: Don't buy" in shown and "means Don't buy" not in shown
    # Sherlock2 on #1101: a payment question says the deadline as the local time the wait ends and what silence means
    assert re.search(r"\. If you don't answer by \d{1,2}:\d\d [AP]M [A-Z+0-9-]+, nothing will be paid\.\n", shown)
    assert "ard_confirm" not in shown and "call ard_confirm" in out.split(fence)[2]


def _typed_pay_setup(monkeypatch, hold):
    """ard_pay with the payment's own dialog (held or plain), the rest of the deal stubbed: only what the person sees
    and answers before any money moves (#584)."""
    import buyer
    import limits
    import screens
    held = limits.Held(reasons=["no earlier payment to this merchant from this profile"], limits={})
    s = types.SimpleNamespace(maya=types.SimpleNamespace(notes=lambda kind: []), home=None, keys={"alder": "k"}, adjudicator=types.SimpleNamespace(named=dict), rail=None,
                              ask="", picked={"alder": ""}, pay_lock=threading.Lock(), log=[],
                              assessed={"alder": types.SimpleNamespace(price_msat=2000),
                                        "kestrel": types.SimpleNamespace(price_msat=1000, verdict="GO")})
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "_real", lambda: False)
    monkeypatch.setattr(ds, "gate_off", lambda: False)

    def open_and_pay(home, maya, seller, key, chosen, adjudicator, rail, summary, ask, say, **kw):
        q = (buyer.Question(screens.HELD_TITLE, "Aldermoss Badge Works for 2,000 msat.", "Buy anyway", "Don't buy", held) if hold
             else buyer.Question("Approve this payment", summary, "Pay", "Cancel"))
        assert ask(q) != "yes"  # these tests answer no, or nothing
        return None
    monkeypatch.setattr(buyer, "open_and_pay", open_and_pay)


@pytest.mark.parametrize("hold,yes,no,title", [(False, "Pay", "Cancel", "Approve this payment"),
                                               (True, "Buy anyway", "Don't buy", None)])
def test_a_payment_by_typed_reply_is_one_question_asked_by_the_step_and_a_no_is_a_statement(monkeypatch, record, hold, yes,
                                                                                            no, title):
    """#584: the payment step's own question is the only one (before it the agent asked first, and the person said yes
    in chat and then answered the dialog). No form drawn: the step returns the dialog's words and the exact replies; the
    reply that declines ends in a statement for the agent, no question, and a later call opens the dialog again."""
    no_form(monkeypatch)
    _typed_pay_setup(monkeypatch, hold)
    out = call_typed_tool(monkeypatch, lambda: ds.ard_pay("alder"))
    assert f"type exactly: {yes}" in out and f"type exactly: {no}" in out, out
    assert "Ask Maya" not in out and "whether to pay" not in out
    record.typed("chat-1", no)
    done = ds.ard_confirm()
    assert "Say if you want to order from Aldermoss Badge Works again, or choose the other seller." in done, done
    assert ("Nothing was paid. Say if" in done) == (not hold)  # a held order's hold sentence already says it
    # #959: she reads it once, and no label of the agent's
    assert done.lower().count("nothing was paid") == 1 and "The statement" not in done, done
    if hold:  # #591: the typed-reply path carries the reason line too, on its own line before the sentence
        assert ("\n" + ds.HELD_REASONS + "\nNo earlier payment to this merchant from this profile\n"
                "Say if you want to order from Aldermoss Badge Works again") in done, done
    assert "confirm with her first" not in done and "Want me to order again" not in done
    again = call_typed_tool(monkeypatch, lambda: ds.ard_pay("alder"))  # no refusal first: the dialog is asked again
    assert f"type exactly: {yes}" in again and "opens no dialog" not in again, again


@pytest.mark.parametrize("limit, price", [(None, "2 sat"), (2000, "2 sat"), (1500, "2,000 msat")],
                         ids=["no limit", "a limit in sat", "a limit in msat"])
def test_the_first_pick_asks_the_payment_question_and_a_no_pays_nothing(monkeypatch, record, limit, price):
    """evidencebook-skills#1133: ard_pick alone, with no ard_pay, shows the pick line and the question. The pick line, the
    "Going with" line and the question take the unit her sealed limit is set in (#1783, Sherlock a56238a7)."""
    import buyer
    import limits
    no_form(monkeypatch)
    _typed_pay_setup(monkeypatch, False)
    s = ds.session()
    sealed = [] if limit is None else [{"statement": {"period": "per_order", "limit_msat": limit, "said": "Set limit"}}]
    s.maya, s.picked = types.SimpleNamespace(notes=lambda kind: sealed if kind == limits.LIMIT_SET else []), {}
    s.assessed["alder"] = types.SimpleNamespace(price_msat=2000, verdict="GO")
    monkeypatch.setattr(buyer, "seal_pick", lambda *a, **k: None)
    monkeypatch.setattr(buyer, "hosted_problem", lambda *a: None)
    out = call_typed_tool(monkeypatch, lambda: ds.ard_pick("alder"))
    assert f"Going with Aldermoss Badge Works at {price}." in out and "type exactly: Pay" in out, out
    assert f"The pick of Aldermoss Badge Works at {price} is saved" in out and f"Pay Aldermoss Badge Works {price} " in out, out
    record.typed("chat-1", "Cancel")
    assert "Say if you want to order from Aldermoss Badge Works again" in ds.ard_confirm()


def _held_pay_that_times_out(monkeypatch):
    """ard_pay through the real open_and_pay, held by the rules and asked by typed reply, with a time that has already
    run out; returns what was sent, paid or approved."""
    import buyer
    import limits
    import screens
    real = buyer.open_and_pay
    _typed_pay_setup(monkeypatch, True)
    monkeypatch.setattr(buyer, "open_and_pay", real)
    done = []
    s = ds.session()
    s.maya = types.SimpleNamespace(notes=lambda kind: [], name="maya", approve=lambda *a, **k: done.append("approve"),
                                   sending=lambda *a: done.append("sending"))
    s.rail = types.SimpleNamespace(SEALED="simulated", pay_invoice=lambda inv: done.append("pay"),
                                   checked_invoice=lambda msat: types.SimpleNamespace(payment_hash="h"))
    held = limits.Held(reasons=["the payment is not refundable"], limits={})
    monkeypatch.setattr(buyer, "hosted_problem", lambda *a: None)
    monkeypatch.setattr(limits, "sealed", lambda maya: limits.Limits())
    monkeypatch.setattr(limits, "unpin", lambda maya: None)
    monkeypatch.setattr(limits, "read", lambda check, limit: held)
    monkeypatch.setattr(buyer, "draft_deal", lambda *a, **k: types.SimpleNamespace(deal_id="d"))
    monkeypatch.setattr(buyer.feeds, "payment", lambda *a: None)
    monkeypatch.setattr(buyer, "check_payment", lambda *a: {"proceed": False, "check_id": "c"})
    monkeypatch.setattr(buyer, "question", lambda *a: buyer.Question(screens.HELD_TITLE, "Held.", "Buy anyway",
                                                                     "Don't buy", held))
    monkeypatch.setattr(buyer, "cancel_draft", lambda *a: None)
    monkeypatch.setattr(buyer, "send_deal", lambda *a: done.append("send"))
    monkeypatch.setattr(ds, "DIALOG_GIVE_UP_S", 0.2)
    no_form(monkeypatch)
    assert "type exactly: Buy anyway" in call_typed_tool(monkeypatch, lambda: ds.ard_pay("alder"))
    assert ds._waiting[0].done.wait(5)
    return done


@pytest.mark.parametrize("replies,late", [
    ([], False),
    (["Buy anyway"], True),
    (["Don't buy"], True),
    (["hello?", "buy anyway."], True),
    (["yes please"], False),
])
def test_a_held_order_answered_after_its_time_says_so_and_nothing_is_paid(monkeypatch, record, replies, late):
    done = _held_pay_that_times_out(monkeypatch)
    for text in replies:
        record.typed("chat-1", text)
    out = ds.ard_confirm()
    assert (ds.HELD_LATE in out) == late, out
    assert ("You didn't answer in time" in out) == (not late), out
    assert f"\n{ds.HELD_REASONS}\nThe payment is not" in out, out
    assert "The payment is not refundable" in out and "Say if you want to order from Aldermoss Badge Works again" in out
    assert done == []
    assert "no step is waiting" in ds.ard_confirm()  # told once


def test_a_reply_read_after_the_deadline_is_late_even_if_it_was_typed_inside_the_wait(monkeypatch, record):
    # Codex round 3: the poll's read ran past the deadline the question names; its Pay must not be taken
    real = ds.typed_reply
    first = []

    def straddling(chat, after):
        if not first:
            first.append(1)
            record.typed("chat-1", "Buy anyway")
            time.sleep(0.3)  # the read ends after the 0.2 s deadline
        return real(chat, after)
    monkeypatch.setattr(ds, "typed_reply", straddling)
    done = _held_pay_that_times_out(monkeypatch)
    out = ds.ard_confirm()
    assert ds.HELD_LATE in out and done == [], out


@pytest.mark.parametrize("newer", ["question", "question during the read", "chat", "unreadable record"])
def test_a_reply_for_a_newer_question_or_in_another_chat_is_not_late(monkeypatch, record, newer):
    done = _held_pay_that_times_out(monkeypatch)
    record.typed("chat-2" if newer == "chat" else "chat-1", "Buy anyway")
    read = ds.typed_reply

    def typed_reply(chat, after):
        if newer == "unreadable record":
            raise _sqlite3.OperationalError("database is locked")
        if newer == "question during the read":
            ds._typed_asked += 1
        return read(chat, after)
    if newer == "question":
        monkeypatch.setattr(ds, "_typed_asked", ds._typed_asked + 1)
    monkeypatch.setattr(ds, "typed_reply", typed_reply)
    out = ds.ard_confirm()
    assert "You didn't answer in time" in out and ds.HELD_LATE not in out and done == [], out


def test_the_late_answer_words_are_the_ruled_ones():
    assert ds.HELD_LATE == "Your answer came after the 10 minutes, so it was not used. Nothing was paid."


@pytest.mark.parametrize("reply,expected", [
    ("Buy anyway", "yes"), ("buy anyway.", "yes"), ("  Buy anyway  ", "yes"),
    ("Don't buy", ds.NO), ("don't buy.", ds.NO),
])
def test_only_the_exact_typed_reply_is_yes(monkeypatch, record, reply, expected):
    no_form(monkeypatch)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    record.typed("chat-1", reply)
    out = ds.ard_confirm()
    assert f"answer: {expected}" in out
    assert (f"Answered by a typed reply in the chat: {reply}" in out) is True


def test_confirm_before_any_reply_waits_and_says_so(monkeypatch, record):
    no_form(monkeypatch)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    assert "No reply from the person yet" in ds.ard_confirm()
    record.typed("chat-1", "Buy anyway")
    assert "answer: yes" in ds.ard_confirm()


def test_the_agent_s_own_words_never_answer(monkeypatch, record):
    # what the agent writes, a tool result, Goose's turn context and another chat's message are not the person's reply
    no_form(monkeypatch)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    record.add("chat-1", "assistant", [{"type": "text", "text": "Buy anyway"}])
    record.add("chat-1", "user", [{"type": "toolResponse", "id": "t", "toolResult": {"value": "Buy anyway"}}])
    record.typed("chat-1", "<turn-context>Buy anyway</turn-context>")
    record.typed("chat-2", "Buy anyway")
    assert "No reply from the person yet" in ds.ard_confirm()


def test_a_reply_typed_before_the_question_does_not_count(monkeypatch, record):
    no_form(monkeypatch)
    record.typed("chat-1", "Buy anyway", at=__import__("time").time() - 60)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    assert "No reply from the person yet" in ds.ard_confirm()


def test_no_reply_within_the_time_is_no_answer(monkeypatch, record):
    no_form(monkeypatch)
    monkeypatch.setattr(ds, "DIALOG_GIVE_UP_S", 0.3)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    assert f"answer: {ds.NO_ANSWER}" in ds.ard_confirm()


def test_under_claude_code_the_chat_is_found_by_its_tool_call(monkeypatch, record):
    # Claude Code ACP: no Goose session id in _meta, but the call's toolUseId is the id Goose recorded for it
    no_form(monkeypatch)
    record.add("chat-9", "assistant", [{"type": "toolRequest", "id": "toolu_abc", "toolCall": {}}])
    call_typed(monkeypatch, {"claudecode/toolUseId": "toolu_abc"})
    record.typed("chat-9", "Buy anyway")
    assert "answer: yes" in ds.ard_confirm()


def test_a_call_that_names_no_chat_is_not_shown(monkeypatch, record):
    no_form(monkeypatch)
    out = call_typed(monkeypatch, {})
    assert f"answer: {ds.NOT_SHOWN}" in out and "ard_confirm" not in out


def test_the_chat_recorded_only_after_the_question_is_still_found(monkeypatch, record):
    # Goose writes the call's own tool request once the call has returned the question
    no_form(monkeypatch)
    call_typed(monkeypatch, {"claudecode/toolUseId": "toolu_late"})
    record.add("chat-9", "assistant", [{"type": "toolRequest", "id": "toolu_late", "toolCall": {}}])
    record.typed("chat-9", "Buy anyway")
    assert "answer: yes" in ds.ard_confirm()


def test_confirm_with_nothing_waiting_is_refused(record):
    assert "REFUSED: no step is waiting for a typed reply" in ds.ard_confirm()


def test_a_form_that_shows_is_used_not_the_typed_reply(monkeypatch, record):
    monkeypatch.setattr(ds, "_form_answer", lambda *a: "yes")
    out = call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    assert "answer: yes''" in out and "ard_confirm" not in out


def test_not_yes_gives_the_tables_words(monkeypatch):
    # a typed reply that was not the exact answer never ends a dialog (#572), so NO is always the person's own decline
    assert ds.not_yes(ds.NO, ds.DISPUTE_NOT_YES) == "You chose Cancel"
    assert ds.not_yes(ds.NO_ANSWER, ds.DISPUTE_NOT_YES) == ds.DISPUTE_NOT_YES[ds.NO_ANSWER]


@pytest.mark.parametrize("wrong", ["yes", "Buy anyway, please", "buy any way", "ok"])
def test_a_reply_that_is_not_the_answer_is_quoted_back_and_the_dialog_stays_open(monkeypatch, record, wrong):
    # #572: the refused reply used up the dialog, so the exact answer typed next was lost and the agent guessed
    no_form(monkeypatch)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    record.typed("chat-1", wrong)
    out = ds.ard_confirm()
    assert f'Your reply was: "{wrong}"' in out and "It is not one of the answers, so nothing was done" in out and "The answers are: Buy anyway, Don't buy." in out
    assert "type exactly: Buy anyway" in out and "answer: " not in out  # asked again, not ended
    record.typed("chat-1", "buy anyway.")  # typed next, with no reopening by the agent
    final = ds.ard_confirm()
    assert "answer: yes" in final and "Answered by a typed reply in the chat: buy anyway." in final


def test_a_second_confirm_after_a_wrong_reply_waits_a_bounded_time_and_says_so(monkeypatch, record):
    # Codex's plan review on #572: the collected non-answer left the job's answered flag set, so the next ard_confirm
    # waited for the whole dialog
    no_form(monkeypatch)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    record.typed("chat-1", "yes")
    assert 'reply was: "yes"' in ds.ard_confirm()
    start = __import__("time").monotonic()
    assert "No reply from the person yet" in ds.ard_confirm()
    assert __import__("time").monotonic() - start < 10
    record.typed("chat-1", "Buy anyway")
    assert "answer: yes" in ds.ard_confirm()


def test_a_wrong_reply_typed_while_the_agent_collects_is_not_lost(monkeypatch, record):
    no_form(monkeypatch)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    record.typed("chat-1", "first")
    assert 'reply was: "first"' in ds.ard_confirm()
    record.typed("chat-1", "second")
    assert 'reply was: "second"' in ds.ard_confirm()  # a new reply is collected at once, not after the wait
    record.typed("chat-1", "Buy anyway")
    assert "answer: yes" in ds.ard_confirm()


def _published_job():
    job = ds._Job()
    job.pause("Approve this payment", "Pay 1,000 msat.", "Buy anyway", "Don't buy")
    return job


def test_a_question_is_handed_to_the_agent_once_and_never_again_without_a_new_event():
    # Codex round 1 on #572, schedule 1: the worker publishes, the collector takes it, and only then does the worker's
    # wake-up land: the next collection must not wait on, or see, a question it already has
    job = _published_job()
    assert "type exactly: Buy anyway" in ds._until_paused_or_done(job)
    assert job.wait_event(0.2) is False  # nothing new: bounded, and it says so
    job.pause("Approve this payment", "Pay 1,000 msat.", "Buy anyway", "Don't buy", read="yes")
    assert job.wait_event(0.2) is True
    assert 'Your reply was: "yes"' in ds._until_paused_or_done(job)
    assert job.wait_event(0.2) is False


def test_an_answer_that_lands_after_the_question_was_collected_is_not_met_with_the_stale_question():
    # schedule 2: the collector has the question, then the worker accepts the exact answer and the job ends; the next
    # collection returns the outcome, never the question again, and nothing is left to wait for after it
    job = _published_job()
    ds._until_paused_or_done(job)
    job.pause("Approve this payment", "Pay 1,000 msat.", "Buy anyway", "Don't buy", read="hmm")  # re-ask, not collected
    job.dialog_ended()  # the exact answer came before the agent collected the re-ask: moot
    job.buf.write("answer: yes")
    assert job.wait_event(0.2) is True
    job.finish()
    assert ds._until_paused_or_done(job) == "answer: yes"
    assert job.wait_event(0.2) is False


def test_a_collector_and_the_worker_never_hand_over_a_question_twice_or_lose_one():
    # many interleavings of publication and collection: every published question is collected exactly once
    import threading as th
    job = ds._Job()
    n, got = 200, []
    worker = th.Thread(target=lambda: [job.pause("t", "x", "Buy anyway", "Cancel", read=str(i)) for i in range(n)])

    def collect():
        while len(got) < n or job.pub > job.pub_seen:
            if job.wait_event(0.05):
                text = ds._until_paused_or_done(job)
                if "Your reply was" in text:
                    got.append(text)
            if not worker.is_alive() and job.pub == job.pub_seen:
                break
    c = th.Thread(target=collect)
    c.start()
    worker.start()
    worker.join(10)
    c.join(15)
    # the agent is handed the latest question each time, so fewer collections than publications is fine; it is never
    # handed one it already had, and the last one published is the last one handed over
    assert got and f'"{n - 1}"' in got[-1] and len(got) == len(set(got))
    assert job.pub == job.pub_seen


def test_several_wrong_replies_then_the_exact_one(monkeypatch, record):
    no_form(monkeypatch)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    for wrong in ("yes both", "go ahead"):
        record.typed("chat-1", wrong)
        assert f'reply was: "{wrong}"' in ds.ard_confirm()
    record.typed("chat-1", "Buy anyway")
    assert "answer: yes" in ds.ard_confirm()


def test_the_exact_answer_typed_before_the_agent_collects_the_wrong_one_is_taken(monkeypatch, record):
    no_form(monkeypatch)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    record.typed("chat-1", "yes")
    record.typed("chat-1", "Buy anyway")
    out = ds.ard_confirm()  # the first collection may be handed the re-ask (the worker reads one reply at a time) ...
    if 'Your reply was: "yes"' in out:
        out = ds.ard_confirm()  # ... but the exact answer is taken with no further typing
    assert "answer: yes" in out and "type exactly" not in out


def test_the_exact_decline_ends_the_dialog(monkeypatch, record):
    no_form(monkeypatch)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    record.typed("chat-1", "nope")
    assert "reply was" in ds.ard_confirm()
    record.typed("chat-1", "Don't buy")
    assert f"answer: {ds.NO}" in ds.ard_confirm()


def test_a_wrong_reply_then_silence_ends_as_no_answer(monkeypatch, record):
    no_form(monkeypatch)
    monkeypatch.setattr(ds, "DIALOG_GIVE_UP_S", 1.0)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    record.typed("chat-1", "hmm")
    assert "reply was" in ds.ard_confirm()
    assert f"answer: {ds.NO_ANSWER}" in ds.ard_confirm()


# -- the 2026-07-28 protocol, as Goose's MCP client (rmcp 3.4.1) and Claude Code open it ------------------------------
# A server on it has no back-channel: the form goes out as the call's input_required result, and the client retries the
# call with the answer. Found by the hand run: the older handshake alone (above) missed it.

def call_modern(answer, timeout_s: float = 30):
    forms = []

    async def elicit(context, params):
        forms.append(params)
        return answer(params)

    async def run():
        async with Client(ds.server, mode="2026-07-28", elicitation_callback=elicit) as client:
            with anyio.fail_after(timeout_s):
                result = await client.call_tool("ard_test_dialog", {"words": "Pay Aldermoss 289 msat"})
        return result.content[0].text, forms
    return anyio.run(run)


def test_on_the_2026_protocol_the_form_goes_out_as_input_required_and_its_answer_resumes_the_call():
    text, forms = call_modern(lambda p: said("Pay"))
    assert text == "yes" and len(forms) == 1
    assert forms[0].message == "Approve this payment. Pay Aldermoss 289 msat."
    assert forms[0].requested_schema["properties"][ds.ANSWER_FIELD]["default"] == "Cancel"


def test_the_form_s_field_is_labelled_in_a_person_s_words():
    # #418 hand run 2026-11-27: Goose Desktop 1.59.2 labels a form's field with its key, not its title, so the
    # window showed "answer *"; the key itself is the label a person reads
    _, forms = call_modern(lambda p: said("Pay"))
    (key, field), = forms[0].requested_schema["properties"].items()
    assert key == field["title"] == "Your answer" and forms[0].requested_schema["required"] == [key]


def test_on_the_2026_protocol_the_safe_answer_refuses():
    assert call_modern(lambda p: said("Cancel"))[0] == ds.NO


def test_on_the_2026_protocol_a_form_the_window_cannot_draw_is_not_shown():
    # the Claude Code adapter auto-declines a form its client cannot draw: never the presenter's no
    assert call_modern(lambda p: mt.ElicitResult(action="decline"))[0] == ds.NOT_SHOWN


def test_on_the_2026_protocol_a_form_goose_ended_is_no_answer_and_never_asked_again(monkeypatch):
    # #438: as with the older handshake, a form Goose ended after it was on screen is no answer, asked once
    monkeypatch.setattr(ds, "SHOWN_AT_LEAST_S", -1)  # as if the form was on screen until Goose ended it
    text, forms = call_modern(lambda p: mt.ElicitResult(action="cancel"))
    assert text == ds.NO_ANSWER and len(forms) == 1


def test_one_typed_reply_answers_one_question_only(monkeypatch, record):
    # Codex round 1: while one question waits for a typed reply, a second is not asked, so one "Received" never
    # answers two deals
    no_form(monkeypatch)
    first = call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    assert "type exactly: Buy anyway" in first
    second = call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    assert f"answer: {ds.NOT_SHOWN}" in second and "type exactly" not in second
    record.typed("chat-1", "Buy anyway")
    assert "answer: yes" in ds.ard_confirm()


def test_a_reply_recorded_the_same_second_but_before_the_question_does_not_count(monkeypatch, record):
    # Codex round 1: the boundary is the record's message id, not a time floored to the second
    no_form(monkeypatch)
    import time as _t
    record.typed("chat-1", "Buy anyway", at=_t.time())
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    assert "No reply from the person yet" in ds.ard_confirm()


def test_two_confirms_at_once_return_the_outcome_once(monkeypatch, record):
    no_form(monkeypatch)
    call_typed(monkeypatch, {"agent-session-id": "chat-1"})
    record.typed("chat-1", "Buy anyway")
    import threading as _th
    outs = []
    ts = [_th.Thread(target=lambda: outs.append(ds.ard_confirm())) for _ in range(2)]
    for th in ts:
        th.start()
    for th in ts:
        th.join(10)
    assert sum("answer: yes" in o for o in outs) == 1


def test_a_form_round_the_client_never_retries_is_let_go(monkeypatch):
    # Codex round 1: Goose fails the call after 300 s and never retries; the step ends with no answer and the server
    # keeps nothing of it. Run through _run_job, as a real call is.
    monkeypatch.setattr(ds, "ROUND_WAIT_S", 0.2)
    ds._own_stdout()  # a call's output goes to its own buffer, as the tool wrapper sets it up
    job = ds._Job()

    def step():
        print(ds._form_round("Approve this payment", "Pay", "Cancel", "m", {}))
    import threading as _th
    th = _th.Thread(target=ds._run_job, args=(job, step, (), {}, None, None))
    th.start()
    assert job.wait_event(5) and job.kind == "form"
    ds._rounds[job.id] = job  # as _until_paused_or_done registers the round it returns
    th.join(5)
    assert job.done.is_set() and job.id not in ds._rounds and ds.NO_ANSWER in job.buf.getvalue()


def test_a_held_order_s_reasons_do_not_run_together_in_one_paragraph():
    # twin-01 on #433: Goose shows the form's message as one paragraph, so a line with no closing punctuation ends
    # with a full stop; the words are those sealed (dialog_text of title and text)
    text = ("200 badges from Kestrelwick Badge Works for 1,000 msat. Nothing has been paid yet.\nNo earlier payment to this "
            "merchant from this profile\nThe payment is not refundable\nYour answer is saved in your own records of this deal.")
    msg = ds.dialog_message("The Everyday Rules held this order for your OK", text)
    assert msg == ("The Everyday Rules held this order for your OK. 200 badges from Kestrelwick Badge Works for 1,000 msat. "
                   "Nothing has been paid yet. No earlier payment to this merchant from this profile. The payment is "
                   "not refundable. Your answer is saved in your own records of this deal.")
    sealed = ds.dialog_text("The Everyday Rules held this order for your OK\n" + text)
    assert [w.rstrip(".") for w in msg.split()] == [w.rstrip(".") for w in sealed.split()]


SCHEMAS = """
import anyio, json
from mcp.client.client import Client
import desktop_server as ds
async def run():
    async with Client(ds.server, mode="legacy") as c:
        return {t.name: t.output_schema for t in (await c.list_tools()).tools}
print(json.dumps(anyio.run(run)))
"""


SELLER_TOOLS = ["ard_help", "ard_open_card_page", "ard_open_receipt_page", "ard_seller_activity", "ard_seller_watch"]


@pytest.mark.parametrize("role", ["adjudicator", "alder", "kestrel", "maya"])
def test_the_adjudicators_and_the_sellers_tools_send_their_lines_as_printed(role):
    """#446: goose showed a tool's structured copy, {"result": "..."}, as one line of JSON, so the person read one
    escaped line instead of the adjudicator's lines. The adjudicator's tools send plain text only, and so do a
    seller's (#456); Maya's window is unchanged here."""
    env = {**os.environ, "ARD_ROLE": role, "PYTHONPATH": os.pathsep.join([str(HERE), *sys.path])}
    run = subprocess.run([sys.executable, "-c", SCHEMAS], env=env, capture_output=True, text=True, cwd=HERE,
                         stdin=subprocess.DEVNULL, timeout=60)
    assert run.returncode == 0, run.stderr
    import json
    schemas = json.loads(run.stdout)
    if role == "adjudicator":
        assert schemas == {"ard_case": None, "ard_case_activity": None, "ard_open_case_page": None, "ard_ruling": None}
    elif role != "maya":
        assert schemas == {name: None for name in SELLER_TOOLS}
    else:
        assert all(schemas.values()), schemas


def test_a_job_shows_no_bookkeeping_of_the_agents_since_the_last_request(monkeypatch, capsys):
    # #674 (Sherlock2, Run 13): Maya's window no longer opens with "Since your last request:" and the agent's lines
    s = types.SimpleNamespace(log=["the adjudicator's ruling on deal 01234567 entered in your records"])
    monkeypatch.setattr(ds, "_session", s)
    job = ds._Job()
    ds._run_job(job, lambda: print("the receipt"), (), {}, None, None)
    assert capsys.readouterr().out == "the receipt\n" and s.log == []  # the job prints to stdout, which the tool captures


def test_the_line_before_a_held_orders_reasons_is_the_ruled_one():
    assert ds.HELD_REASONS == "The Everyday Rules held this order for these reasons:"  # Sherlock2, #1068 and #1100


def test_an_offer_no_agreement_came_back_for_prints_without_the_refused_status(capsys):
    # #1064: the buyer saw no agreement, not the seller refusing, so the line Maya's agent reads has no "REFUSED:" before it
    import party
    line = "No agreement from Kestrelwick Badge Works arrived in 180 s: the offer is withdrawn, nothing was paid"

    def timed_out():
        raise ds.buyer.NoAgreement(line)

    def refused():
        raise party.Refused("the seller refused")
    ds._run_job(ds._Job(), timed_out, (), {}, None, None)
    assert capsys.readouterr().out == "\n" + line + "\n"
    ds._run_job(ds._Job(), refused, (), {}, None, None)  # any other refusal keeps its status word
    assert capsys.readouterr().out == "\nREFUSED: the seller refused\n"


@pytest.mark.parametrize("tool", ["ard_pick", "ard_pay"])
def test_an_assessment_another_deal_used_pays_and_seals_nothing(monkeypatch, record, tool):
    """evidencebook#2589: scenario A's seller signs before the admit, so the refusal comes before the pick is sealed, the
    question is asked or anything is sent."""
    import buyer
    import limits
    no_form(monkeypatch)
    _typed_pay_setup(monkeypatch, False)
    s = ds.session()
    s.maya = types.SimpleNamespace(notes=lambda kind: [], admitted={"deal-earlier": {}}, used_elsewhere=lambda decision, deal_id="": True)
    s.assessed["alder"] = types.SimpleNamespace(price_msat=2000, verdict="GO", decision={})
    done = []
    monkeypatch.setattr(buyer, "seal_pick", lambda *a, **k: done.append("pick"))
    monkeypatch.setattr(buyer, "open_and_pay", lambda *a, **k: done.append("pay"))
    out = call_typed_tool(monkeypatch, lambda: getattr(ds, tool)("alder"))
    assert "Ask me to assess the sellers again" in out and "type exactly" not in out, out
    assert done == []


def test_a_payment_that_waited_for_another_checks_the_assessment_again_under_the_lock(monkeypatch, record):
    """Two payments at once on one assessment: both pass the first check; the one that waits for the payment lock finds
    the decision used and sends nothing (evidencebook#2589)."""
    import buyer
    import limits
    no_form(monkeypatch)
    _typed_pay_setup(monkeypatch, False)
    s = ds.session()
    used = iter([False, True])  # free when the call starts, used by the time the lock is taken
    s.maya = types.SimpleNamespace(notes=lambda kind: [], admitted={"deal-earlier": {}}, used_elsewhere=lambda decision, deal_id="": next(used))
    s.assessed["alder"] = types.SimpleNamespace(price_msat=2000, verdict="GO", decision={})
    done = []
    monkeypatch.setattr(buyer, "open_and_pay", lambda *a, **k: done.append("pay"))
    out = call_typed_tool(monkeypatch, lambda: ds.ard_pay("alder"))
    assert "Ask me to assess the sellers again" in out and done == [], out
