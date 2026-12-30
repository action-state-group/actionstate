#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""The ARD demo as a Goose extension (an MCP server over stdio), one per party's window, so each party's Goose in
Goose Desktop runs its own steps. Every tool returns the text a person reads (:mod:`screens`); a refusal is a line
starting ``REFUSED:`` and changes nothing.

``ARD_ROLE`` picks whose window this is:

``maya``   the buyer:
    ard_find_sellers  ->  her ask and ARD discovery
    ard_set_limit     ->  her spending limit, set only from her yes to the amount her agent proposed
    ard_show_listing  ->  a seller's ARD listing, as the search fetched and checked it
    ard_show_history  ->  each seller's History card, fetched and checked
    ard_assess        ->  the assessment of each seller under her pack
    ard_pick          ->  the pick (a seller outside its limit ends here: no deal opens, nothing is paid)
    ard_pay           ->  the deal and the payment; the one tool that moves money (Maya approves in a dialog)
    ard_dispute       ->  her dispute of a deal's delivery, sent to the seller and to the deal's adjudicator
    ard_confirm_received -> her statement that she received what she paid for, only after her yes in a dialog
``alder`` / ``kestrel``   a seller, its own profile and keys; its agent answers on its own:
    ard_seller_activity  ->  what its agent did: the deal, the delivery, a dispute, a ruling, its card now
``adjudicator``   the demo's adjudicator (its own capsulectl-deal profile, run by the demo operator):
    ard_case          ->  the cases sent to it: what the adjudicator ruled and why, and what each side's books show
                          (it rules without a person: evidencebook-skills#416)
    ard_ruling        ->  what the adjudicator ruled and why, under the line that it is not independent (#446)
    ard_open_case_page ->  a ruled case as a page in the browser, with the adjudicator's reason in chat (#1768)
    ard_case_activity ->  whether each party entered the ruling in its own book
Every party's window also has ard_open_card_page and ard_open_receipt_page: its own History card and its own receipt,
each as a page (the adjudicator holds no deal of its own, so not those). Maya's also has ard_show_limit.

Environment (``demo.py --help`` lists it): ``CAPSULECTL_DEAL``, ``CAPSULE_ENGINE``, ``ARD_EVIDENCEBOOK``,
``ARD_HOME``, ``ARD_RAIL`` (``fake``, ``lightning`` or ``local``; default ``fake``). Seed the
home first with ``demo.py seed``. See RUNBOOK.md."""
from __future__ import annotations

import fcntl
import functools
from decimal import Decimal
import inspect
import itertools
import json
import io
import math
import os
import re
import secrets
import subprocess
import sys
import threading
import time
import html
from dataclasses import asdict
from datetime import datetime, timezone
from pathlib import Path
from typing import Callable

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))

try:  # mcp >= 2 renamed FastMCP to MCPServer
    from mcp.server.mcpserver import Context, MCPServer as FastMCP
except ImportError:  # mcp < 2
    from mcp.server.fastmcp import Context, FastMCP

import adjudicator as adj  # noqa: E402
import ard  # noqa: E402
import buyer  # noqa: E402
import buyer_b  # noqa: E402
import dnsaid  # noqa: E402
import feeds  # noqa: E402
import finder  # noqa: E402
import flow  # noqa: E402
import folders  # noqa: E402
import link  # noqa: E402
import limits  # noqa: E402
import pack as packs  # noqa: E402
import party as pt  # noqa: E402
import pay  # noqa: E402
import r1  # noqa: E402
import reset  # noqa: E402
import screens  # noqa: E402
import authorize as az  # noqa: E402
import seller_b  # noqa: E402
import stage  # noqa: E402
from acp import demo as acp_demo  # noqa: E402
from ucp import checkout as ucp_checkout  # noqa: E402
from ucp import demo as ucp_demo  # noqa: E402
from ucp import shopper as ucp_shopper  # noqa: E402
import wire  # noqa: E402
import wording  # noqa: E402
from cast import ADJUDICATOR, BUYER, HELD_FROM, SAMPLE_DEALS, SCENARIO, SELLERS, label  # noqa: E402

ROLE = os.environ.get("ARD_ROLE", BUYER)
if ROLE not in (BUYER, ADJUDICATOR, *SELLERS):
    raise SystemExit(f"ARD_ROLE must be {', '.join((BUYER, *SELLERS))} or {ADJUDICATOR}, not {ROLE!r}")

DEFAULT_HOME = folders.HOME_DEFAULT


def _home() -> Path:
    return folders.home()


# EXPERIMENTAL, off unless ARD_EVENTS_WAKE=1: offers the MCP Events extension (events_wake.py, #1199). Imported only then,
# so a server on the older SDK (no ``extensions``, above) starts as before.
_extra: dict = {}
if os.environ.get("ARD_EVENTS_WAKE") == "1":
    import events_wake
    _extra = {"extensions": events_wake.extensions(_home, ROLE)}
server = FastMCP(f"ard_{ROLE}", **_extra)


def _rail_name() -> str:
    return os.environ.get("ARD_RAIL", "fake")


def _real() -> bool:
    return _rail_name() in ("lightning", "local")


def _lock(role: str) -> object:
    """One server per party and demo home: a second Goose chat's server would wait on the first's store."""
    home = _home()
    home.mkdir(parents=True, exist_ok=True)
    handle = open(home / f".desktop-{role}.lock", "w")
    try:
        fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except OSError:
        raise RuntimeError(f"another Goose chat already runs the {role} side on this home: "
                           "use that chat, or close it first") from None
    return handle


def _seeded() -> None:
    if not pt.profile_exists(_home(), BUYER):
        if dnsaid.sellers() == "hosted":  # the hosted path's seed makes Maya's profile only (#566)
            raise RuntimeError("no profile for Maya yet: run `python demo.py seed --hosted` first")
        raise RuntimeError("no sample history yet: run `python demo.py seed` first")


# -- dialogs ------------------------------------------------------------------------------------------

def dialog_text(text: str) -> str:
    """The words a dialog shows for ``text``, with no backslash or double quote (they are replaced, as when the dialogs
    were drawn by AppleScript, so the words sealed with an answer stay the same). A record of the person's answer
    commits to these words, the ones the person saw."""
    return text.replace("\\", " ").replace('"', "'")


#: How a dialog ended other than yes (#239 finding 11: a dialog nobody answered is never called a decline).
NO, NO_ANSWER, NOT_SHOWN = "no", "no_answer", "not_shown"
#: What the person is told when the dialog did not end in yes (Sherlock2's words for no answer, #239 finding 11).
NOT_YES = {NO: "You chose Cancel",
           NO_ANSWER: "no answer in time",
           NOT_SHOWN: "the dialog could not be shown"}


#: How long a dialog waits for the presenter before it gives up (run finding F6a, 2026-11-25: 3 minutes was too short
#: when a person first has to find the dialog): a typed reply waits this long; a form waits until the window ends it,
#: at most this long, which with Goose 1.59.2 is 5 minutes (FORM_LIMIT_S). The window's MCP tool timeout
#: (open-windows.py TOOL_TIMEOUT_S) covers it and the rest of the longest call, ard_pay.
DEFAULT_DIALOG_GIVE_UP_S = 600


def dialog_give_up_s(environ=None) -> float:
    """:data:`DEFAULT_DIALOG_GIVE_UP_S`, or ``ARD_DIALOG_GIVE_UP_S`` (seconds) when a test run sets it, so a timeout is
    checked in 30 s or less, not by waiting 10 minutes (#1101). Read once, at start; a value that is not a positive
    number is refused, never ignored."""
    raw = (os.environ if environ is None else environ).get("ARD_DIALOG_GIVE_UP_S")
    if raw is None or raw == "":
        return DEFAULT_DIALOG_GIVE_UP_S
    try:
        value = float(raw)
    except ValueError:
        value = 0.0
    if not value > 0 or value == float("inf"):
        raise SystemExit(f"ARD_DIALOG_GIVE_UP_S={raw!r}: give a number of seconds above 0")
    return value


DIALOG_GIVE_UP_S = dialog_give_up_s()
#: The one field of a dialog's form in the window. Its key is the words a person reads: Goose Desktop 1.59.2 labels the
#: field with its key, not its ``title`` (#418's hand run on 2026-11-27 showed "answer *"), so key and title are the same.
ANSWER_FIELD = ANSWER_LABEL = "Your answer"
#: The key of the form in a 2026-07-28 input round (``input_requests`` and the client's ``input_responses``).
ROUND_KEY = "dialog"
#: A form the window ends sooner than this after it was asked was not shown to anyone: Goose Desktop 1.59.2 ends a form
#: it cannot draw at once, and one it drew only after 300 s (FORM_LIMIT_S).
SHOWN_AT_LEAST_S = 30

#: The MCP request of the tool call running on this thread (set by :func:`_tool`): a dialog is asked in that call's
#: own window. Each tool call runs on its own worker thread (mcp's ``anyio.to_thread``), so a thread-local is that call's.
_call = threading.local()


def answer_schema(yes: str, no: str) -> dict:
    """The form a dialog is in the party's window: one required choice between its two answers, the safe one (``no``)
    first and preset, so Submit without a change sends it."""
    return {"type": "object", "required": [ANSWER_FIELD],
            "properties": {ANSWER_FIELD: {"type": "string", "title": ANSWER_LABEL, "enum": [no, yes], "default": no}}}


def dialog_message(title: str, text: str) -> str:
    """The words of a dialog in the window: its title, then its text. Goose 1.59.2 shows a form's message as one paragraph
    (ElicitationRequest.tsx draws it in a span), so a line with no closing punctuation, such as each reason a held order
    lists, ends with a full stop here and does not run into the next. The words are those sealed with the answer."""
    lines = [line.strip() for line in dialog_text(f"{title}\n{text}").splitlines() if line.strip()]
    return " ".join(line if line.endswith((".", "?", "!", ":")) else line + "." for line in lines)


#: The tool call's ``_meta`` keys Goose Desktop reads back from a form it is sent, to put the form in the chat and tool
#: call that asked it (goose v1.59.2 crates/goose/src/session_context.rs; without them Goose refuses a form while two
#: of the window's tool calls run, mcp_client.rs resolve_tool_call_request_id).
ECHOED_META = ("agent-session-id", "agent-tool-call-request-id")


def echoed_meta(ctx) -> dict | None:
    """The keys of the call's ``_meta`` Goose reads back from a form it is sent (:data:`ECHOED_META`)."""
    if ctx is None:
        return None
    meta = ctx.request_context.meta or {}  # a dict in mcp 2.3.0, a model in older mcp
    asked_by = meta if isinstance(meta, dict) else meta.model_dump(by_alias=True)
    return {k: asked_by[k] for k in ECHOED_META if k in asked_by} or None


def _ask_window(ctx, message: str, schema: dict, wait_s: float):
    """One elicitation in the window of the tool call ``ctx`` belongs to, ended after ``wait_s``; raises TimeoutError
    then. Runs on the tool's worker thread, so the request itself goes through the server's event loop."""
    import anyio
    import anyio.from_thread
    from mcp import types as mt
    from mcp.shared.message import ServerMessageMetadata

    rc = ctx.request_context
    echo = echoed_meta(ctx)
    request = mt.ElicitRequest(params=mt.ElicitRequestFormParams(message=message, requested_schema=schema, _meta=echo))

    async def ask():
        with anyio.fail_after(wait_s):
            return await rc.session.send_request(request, mt.ElicitResult,
                                                 metadata=ServerMessageMetadata(related_request_id=ctx.request_id))
    return anyio.from_thread.run(ask, token=getattr(_call, "loop", None))


def dialog_answer(title: str, text: str, yes: str, no: str = "Cancel") -> str:
    """A dialog in this party's own Goose window, as a form with a choice between ``no`` (preset) and ``yes`` and
    Goose's Submit button, and how it ended: ``"yes"`` (``yes`` submitted), :data:`NO` (``no`` submitted),
    :data:`NO_ANSWER` (nothing submitted before the window ended the form) or :data:`NOT_SHOWN` (no window, or any error
    before it was shown). The form goes from the server to the window (MCP elicitation) and its answer straight back:
    the window's agent neither sees the answer before the tool returns nor has any tool that gives one. It is asked
    once: Goose ends a form after 5 minutes (:data:`FORM_LIMIT_S`) and fails the call, so it cannot be shown again.
    Where the window cannot show a form, Maya's dialog is asked by typed reply instead (:func:`_typed_answer`), and so is
    a scenario B seller owner's (evidencebook#1818: Claude Code ACP draws no form, and a counter or claim not shown
    would read as the owner's no); through the Claude Code ACP adapter it is asked that way at once
    (:func:`_claude_code_call`, evidencebook#2044)."""
    job = getattr(_call, "job", None)
    typed_role = ROLE == BUYER or ROLE in _B_SELLERS
    if job is not None and typed_role and not job.typed_window and _claude_code_call():
        # Through the Claude Code ACP adapter a form reaches Goose Desktop 1.59.2, which declines it at once, and the
        # window's next turn is then stored but never drawn (evidencebook#2044): the dialog is asked by typed reply
        # without trying a form. Goose's own provider (its agent-session-id) still gets the form first.
        job.typed_window = True
    if job is not None and job.typed_window and typed_role:
        # An earlier dialog of this same call showed no form: the next one is asked by typed reply at once. Asking the
        # form again would go to a request the call has already answered (no back-channel), and the client would be
        # handed a form it cannot draw (#562: the 7-day dialog after the per-order one).
        return _typed_answer(title, text, yes, no)
    how = _form_answer(title, text, yes, no)
    if how == NOT_SHOWN and typed_role and job is not None:  # ard_confirm is Maya's and the scenario B sellers'
        job.typed_window = True
        return _typed_answer(title, text, yes, no)
    return how


def _claude_code_call() -> bool:
    """Whether this tool call came through the Claude Code ACP adapter: Claude Code's ``claudecode/toolUseId`` and no
    ``agent-session-id`` of Goose's own provider (:func:`chat_of` tells the two routes apart the same way)."""
    meta = _call_meta()
    return bool(meta.get("claudecode/toolUseId")) and not meta.get("agent-session-id")


def _ended(title: str, asked: float, what) -> str:
    """How a form that ended without a submitted answer ended: at once, the window could not draw it (:data:`NOT_SHOWN`);
    later, it was on screen and nobody answered (:data:`NO_ANSWER`). Goose 1.59.2 offers a person no decline (only
    Submit), and a client that cannot draw the form declines or cancels it at once (the Claude Code adapter without
    form support auto-declines), so none of these is ever the presenter's no."""
    if time.monotonic() - asked < SHOWN_AT_LEAST_S:
        _log(f"dialog {title!r}: the window drew no form ({what!r}); the question goes to chat where the role allows it")
        return NOT_SHOWN
    _log(f"dialog {title!r}: nobody answered before the window ended it ({what!r})")
    return NO_ANSWER


def _form_answer(title: str, text: str, yes: str, no: str) -> str:
    """The dialog as a form in the window (:func:`dialog_answer`), asked once. It waits until the window ends it, at
    most :data:`DIALOG_GIVE_UP_S` (with Goose, :data:`FORM_LIMIT_S`); it is never asked again."""
    _call.typed = None
    ctx = getattr(_call, "ctx", None)
    if ctx is None:
        return NOT_SHOWN
    message, schema = dialog_message(title, text), answer_schema(yes, no)
    asked = time.monotonic()
    try:
        result = _ask_window(ctx, message, schema, DIALOG_GIVE_UP_S)
    except TimeoutError:
        return NO_ANSWER
    except Exception as exc:  # noqa: BLE001: no window, a closed chat, a client without forms, Goose's limit
        if type(exc).__name__ == "NoBackChannelError" and getattr(_call, "job", None) is not None:
            return _form_round(title, yes, no, message, schema)
        return _ended(title, asked, exc)
    if result.action == "accept":
        got = (result.content or {}).get(ANSWER_FIELD)
        return "yes" if got == yes else NO if got == no else NO_ANSWER
    return _ended(title, asked, result.action)


#: How long Goose 1.59.2 keeps a form it showed: it answers the form request after at most 300 s, with an error when
#: nobody submitted (crates/goose/src/agents/mcp_client.rs:418-435), and on the 2026-07-28 protocol rmcp 3.4.1 then
#: fails the whole call, with no retry (src/service/client.rs fulfill_input_request). So with Goose a form waits 5
#: minutes and is never shown again; evidencebook-skills#438.
FORM_LIMIT_S = 300
#: How long a form round waits for the client's retry: past Goose's limit the call has failed and no retry comes.
def round_wait_s(give_up_s: float) -> float:
    """How long a form round waits for the client's retry: Goose's limit and 30 s of slack, but never past the
    give-up time, so an answer that arrives after a test run's 30 s is not taken. The call itself still ends only when
    Goose ends the form (its 5 minutes): the server has no result to hand back before the client's retry."""
    return min(FORM_LIMIT_S + 30, give_up_s)


ROUND_WAIT_S = round_wait_s(DIALOG_GIVE_UP_S)


def _reply_parts(reply) -> tuple[str | None, dict]:
    if reply is None:
        return None, {}
    if isinstance(reply, dict):
        return reply.get("action"), reply.get("content") or {}
    return getattr(reply, "action", None), getattr(reply, "content", None) or {}


def _form_round(title: str, yes: str, no: str, message: str, schema: dict) -> str:
    """The form on a 2026-07-28 connection, which has no back-channel: the call returns it as its input_required result,
    the client (Goose's MCP client) shows it in the window and retries the call with the answer, and this thread reads
    the answer from that retry (:func:`_tool`). As :func:`_form_answer`, asked once. The form cannot carry the call's ids
    (ECHOED_META) here: the 2026-07-28 surface of mcp 2.3.0 drops ``_meta`` from an embedded request, and rmcp reads them
    only from there; so Goose can place the form only while the window runs one call, as the skill has its agent do
    (one tool per message). Otherwise Goose fails the call, and nothing is done."""
    job = _call.job
    asked = time.monotonic()
    job.pause_form(message, schema)
    if not job.replied.wait(ROUND_WAIT_S):  # Goose failed the call at its limit: nobody answered
        _log(f"dialog {title!r}: no answer came back from the window")
        return NO_ANSWER
    action, content = _reply_parts(job.reply)
    if action == "accept":
        got = content.get(ANSWER_FIELD)
        return "yes" if got == yes else NO if got == no else NO_ANSWER
    return _ended(title, asked, action)


# -- the typed reply: when the window cannot show a form ----------------------------------------------------------------
#
# With the Claude Code (ACP) provider the window cannot show a form: the adapter forwards it to Goose 1.59.2, which
# declines it at once, and the window's next turn could then go undrawn (evidencebook#2044), so on that route the
# dialog is not tried as a form at all (:func:`_claude_code_call`). The dialog is then asked
# in the chat (Ethan, 2026-11-26: "弹不出表单就用文字让用户确认"): the tool returns its words and the exact reply to
# type, and its work waits on its own thread. The answer is read from Goose's own record of the chat, the person's next
# typed message after the question (Goose writes it only from what is typed in the window), never from the agent: the
# agent cannot type the person's reply. Only the exact reply is yes; anything else, or no reply within
# DIALOG_GIVE_UP_S, is the safe answer.

#: How often the record is read for the person's reply.
REPLY_POLL_S = 2.0
#: The words a seal adds after the dialog's words when the answer was a typed reply (proposed; awaiting Sherlock2's
#: wording review).
TYPED_NOTE = "Answered by a typed reply in the chat"


def goose_db() -> Path:
    """Goose's record of its chats (crates/goose/src/session/session_manager.rs SESSIONS_FOLDER, DB_NAME at v1.59.2):
    ``ARD_GOOSE_DB``, which open-windows.py sets, else the one under ``GOOSE_PATH_ROOT``, else the demo's Goose root."""
    if os.environ.get("ARD_GOOSE_DB"):
        return Path(os.environ["ARD_GOOSE_DB"]).expanduser()
    if os.environ.get("GOOSE_PATH_ROOT"):
        return Path(os.environ["GOOSE_PATH_ROOT"]).expanduser() / "data" / "sessions" / "sessions.db"
    import reset
    return reset.goose_root() / "data" / "sessions" / "sessions.db"


def _read_db(query: str, args: tuple) -> list[tuple]:
    import sqlite3
    db = goose_db()
    if not db.is_file():
        return []
    con = sqlite3.connect(f"file:{db}?mode=ro", uri=True, timeout=5)
    try:
        return con.execute(query, args).fetchall()
    finally:
        con.close()


def chat_of(meta: dict) -> str | None:
    """The Goose chat (session id) a tool call came from: Goose's own ``agent-session-id`` (a provider Goose runs), or the
    chat whose recorded tool request has the id Claude Code gives the call (``claudecode/toolUseId``, Claude Code ACP)."""
    if meta.get("agent-session-id"):
        return str(meta["agent-session-id"])
    use = meta.get("claudecode/toolUseId")
    if not use:
        return None
    import json
    for sid, content in _read_db("SELECT session_id, content_json FROM messages WHERE role = 'assistant' AND "
                                 "content_json LIKE ? ORDER BY id DESC", (f'%{use}%',)):
        try:
            if any(c.get("type") == "toolRequest" and c.get("id") == use for c in json.loads(content)):
                return sid
        except (ValueError, AttributeError):
            continue
    return None


def last_record_id() -> int:
    """The id of the newest message in Goose's record (its ids only grow): a reply counts only if recorded after it."""
    rows = _read_db("SELECT COALESCE(MAX(id), 0) FROM messages", ())
    return int(rows[0][0]) if rows else 0


def typed_reply(chat: str, after_id: int) -> tuple[int, str] | None:
    """The person's first message typed in ``chat`` after the record's message ``after_id``, with its id, or None yet.
    A tool's result and the turn context Goose adds are recorded as the user's too, so only a plain typed text counts."""
    for mid, content in _read_db("SELECT id, content_json FROM messages WHERE session_id = ? AND role = 'user' AND "
                                 "id > ? ORDER BY id", (chat, after_id)):
        if (text := _typed_text(content)) is not None:
            return int(mid), text
    return None


def _typed_text(content: str) -> str | None:
    """The text of a user message's ``content_json`` when the person typed it, else None."""
    import json
    try:
        parts = json.loads(content)
    except ValueError:
        return None
    texts = [c.get("text", "") for c in parts if isinstance(c, dict) and c.get("type") == "text"]
    if not texts or len(texts) != len(parts) or texts[0].lstrip().startswith("<turn-context>"):
        return None
    return "\n".join(texts)


#: The whole of a message that picks a seller, as the RUNBOOK's do ("Pick Aldermoss Badge Works", "Pick Kestrelwick Badge Works, the
#: cheaper one."): a pick verb, the seller's name, and at most ", the cheaper one" or the like. Anything else is no pick of the
#: person's: capsulectl's card then says the agent picked (evidencebook-skills#1134).
_PICKS = re.compile(r"\s*(?:(?:ok(?:ay)?|yes)[,.!]?\s+)?(?:please\s+)?(?:pick|choose|go with|order from|buy from)\s+"
                    r"(?:the\s+)?(?P<name>[a-z]+)(?P<rest>(?:\s+(?:badge\s+works|desk\s+supply|refurb))?)(?:\s*,\s*the\s+(?:cheaper|cheapest|other|first|second)\s+one)?\s*[.!]*\s*", re.IGNORECASE)
_NEGATES = re.compile(r"\b(?:not|no|never|don['’]?t|cannot|can['’]?t)\b", re.IGNORECASE)


def _call_meta() -> dict:
    ctx = getattr(_call, "ctx", None)
    raw = (ctx.request_context.meta or {}) if ctx is not None else {}
    return raw if isinstance(raw, dict) else raw.model_dump(by_alias=True)


def typed_pick(earlier: dict, key: str) -> str:
    """The person's latest typed message in this window's chat, when it picks the seller ``key`` and no other, else "":
    a pick they typed is theirs even when the agent left its words out of ``ard_pick`` (evidencebook-skills#1134).
    ``earlier`` is the meta of an earlier call of this chat (the assessment): Goose records Claude Code's own call only
    once it has returned, so the current call may not name its chat yet."""
    import sqlite3
    try:
        chat, now = chat_of(earlier), chat_of(_call_meta())
        if not chat or (now and now != chat):  # another chat's words are never this pick's
            return ""
        for (content,) in _read_db("SELECT content_json FROM messages WHERE session_id = ? AND role = 'user' "
                                   "ORDER BY id DESC", (chat,)):
            text = _typed_text(content)
            if text is not None:
                break
        else:
            return ""
    except sqlite3.Error as exc:
        _log(f"the typed pick could not be looked for: {exc}")
        return ""
    pick = _PICKS.fullmatch(text)
    # what follows the first word is that seller's own name or nothing: "Kestrelwick Refurb" names no seller
    own = " ".join(SELLERS[key]["label"].lower().split()[1:]) if key in SELLERS else ""
    if (pick and " ".join(pick["rest"].lower().split()) in ("", own) and not _NEGATES.search(text)
            and buyer.named_how(pick["name"], key) and buyer.named_how(text, key)):
        return text.strip()
    return ""


def reply_matches(reply: str, yes: str) -> bool:
    """Whether the typed reply is exactly ``yes``: case, surrounding spaces and a closing full stop aside."""
    return reply.strip().rstrip(".").strip().casefold() == yes.casefold()


#: One question waits for a typed reply at a time, so one reply never answers two questions.
_typed_one = threading.Lock()
#: Set to end every wait for a typed reply at once (tests; a window closing).
_shutdown = threading.Event()
#: How many typed questions this window has asked: a reply after a newer one is never read as late for an older one.
_typed_asked = 0


def _typed_answer(title: str, text: str, yes: str, no: str) -> str:
    """The dialog asked by typed reply (above): this call's tool returns the question, and this thread waits for the
    person's reply in Goose's record. While one question waits, another is not asked: it is not shown."""
    job, ctx = _call.job, _call.ctx
    raw = (ctx.request_context.meta or {}) if ctx is not None else {}
    meta = raw if isinstance(raw, dict) else raw.model_dump(by_alias=True)
    if not (meta.get("agent-session-id") or meta.get("claudecode/toolUseId")):
        _log(f"dialog {title!r}: this call names no chat, so it cannot be answered by a typed reply")
        return NOT_SHOWN
    if not _typed_one.acquire(blocking=False):
        _log(f"dialog {title!r}: another question already waits for a typed reply")
        return NOT_SHOWN
    global _typed_asked
    try:
        _typed_asked += 1  # under _typed_one
        after = last_record_id()  # before the question goes out: an earlier message never answers it
        job.pause(title, text, yes, no)
        chat = None  # Goose records the call's own request only once the call has returned the question
        end = time.monotonic() + (job.deadline - time.time())
        while time.monotonic() < end and not _shutdown.is_set():
            chat = chat or chat_of(meta)
            got = typed_reply(chat, after) if chat else None
            if got is not None and time.monotonic() >= end:
                break  # the read ran past the deadline the question names: that reply is late (answered_late reads it)
            if got is not None:
                after, reply = got
                if reply_matches(reply, yes) or reply_matches(reply, no):
                    _call.typed = reply
                    return "yes" if reply_matches(reply, yes) else NO
                # Not an answer (evidencebook-skills#572): the question stays open from this reply on, so the exact
                # answer typed next is taken without the agent reopening the dialog, and the agent is told what was
                # read instead of guessing at it.
                _log(f"dialog {title!r}: a typed reply that was not the exact answer: {reply!r}")
                job.pause(title, text, yes, no, read=reply)  # ard_confirm collects it
                end = time.monotonic() + (job.deadline - time.time())  # the new question names its own deadline, so it gets it
                continue
            _shutdown.wait(REPLY_POLL_S)
        if chat is None:
            _log(f"dialog {title!r}: its chat was not found in Goose's record ({goose_db()})")
        else:
            job.unanswered = (chat, after, yes, no, _typed_asked)
        return NO_ANSWER
    finally:
        _typed_one.release()
        job.dialog_ended()


def answered_late(unanswered: tuple) -> bool:
    """Whether the person typed one of the two answers after the wait for that question ended (``_Job.unanswered``): the
    wait read the record until its time ran out, so an answer it did not read came too late. False once a newer question
    was asked, whose answer it may be, and when the record cannot be read, so the outcome already written stands."""
    import sqlite3
    chat, after, yes, no, asked = unanswered
    try:
        while (got := typed_reply(chat, after)) is not None:
            after, reply = got
            if reply_matches(reply, yes) or reply_matches(reply, no):
                return asked == _typed_asked  # checked after the read: a question asked during it counts
    except sqlite3.Error as exc:
        _log(f"a late answer could not be looked for: {exc}")
    return False


def _wait_words(seconds: float) -> str:
    """The wait as the question says it: whole minutes when it is a whole number of them, else seconds as set."""
    if seconds >= 60 and seconds % 60 == 0:
        minutes = int(seconds) // 60
        return f"{minutes} minute" + ("" if minutes == 1 else "s")
    return f"{seconds:g} seconds"


def not_yes(how: str, table: dict) -> str:
    """Why a dialog did not end in yes, in ``table``'s words. A typed reply that was not the exact answer never ends a
    dialog (:func:`_typed_answer`), so NO is the person's own exact decline."""
    return table[how]


def typed_note() -> str:
    """The line a seal adds when this thread's last dialog was answered by a typed reply, else ""."""
    reply = getattr(_call, "typed", None)
    return f"\n{TYPED_NOTE}: {dialog_text(reply)}" if reply is not None else ""


def ask_person(title: str, text: str, yes: str, no: str = "Cancel") -> bool:
    """True only for ``yes`` (:func:`dialog_answer`)."""
    return dialog_answer(title, text, yes, no) == "yes"


def gate_off() -> bool:
    """``ARD_APPROVAL=none`` answers every dialog yes, on the simulated rail only (tests; the tool says so)."""
    if os.environ.get("ARD_APPROVAL") != "none":
        return False
    if _real():
        raise RuntimeError(f"ARD_APPROVAL=none is refused on the {_rail_name()} rail, which moves real money: unset it")
    print("(approval dialog off: ARD_APPROVAL=none, simulated rail, tests only)")
    return True


# -- the buyer's session ------------------------------------------------------------------------------

#: How often the loop polls the cadence for Maya's book, and the longest one poll may hold her book (Session.tick).
TICK_POLL_S = 15
TICK_WAIT_S = 20


class Session:
    """Maya's run: her profile, the sellers found, the evidence, the assessments, the pick and the deals."""

    def __init__(self) -> None:
        packs.engine(), packs.skills_checkout()
        _seeded()
        self._lock = _lock(BUYER)
        stage.ensure_stage(_home())
        self.home = _home()
        self.maya = pt.Party(self.home, BUYER)
        finder.attach(self.home, self.maya)  # her link to the sellers' MCP endpoints, before anything is sent or read
        self.adjudicator = adj.Adjudicator(self.home)
        self.rail: pay.Rail = pay.from_env(_rail_name())
        self.entries: list[dict] = []
        self.evidence: dict[str, buyer.Evidence] = {}
        self.assessed: dict[str, buyer.Assessment] = {}
        self.pack: packs.Pack | None = None
        self.ask = ""  # what she asked for, in her own words (ard_find_sellers): each deal's intent seals it
        #: the sellers picked under the last search, each with Maya's own words naming it ("" when the agent picked)
        self.picked: dict[str, str] = {}
        self.deals: list[buyer.Deal] = buyer.deals_from_notes(self.maya)  # a reopened window keeps its deals
        _restore_b_products(self.maya, self.deals)  # and the product each scenario B deal was for (evidencebook#2146)
        _b_restore(self.maya)  # and the negotiations still open when the window was closed (evidencebook#3967)
        self.pay_lock = threading.Lock()
        self.active = time.monotonic()  # the window's start; her book's last write is party.wrote_at (:meth:`tick`)
        self.ticked_at = float("-inf")  # when the loop last polled the cadence
        self.log: list[str] = []
        self.failing: set[str] = set()  # the trying-again lines said since the last other line
        self.finished_at: dict[str, float] = {}  # when each deal's delivery was first seen (buyer.hosted_sellers_awaited)
        self.polled_at: dict[str, float] = {}  # when each hosted seller was last asked by the loop (buyer.sellers_due)
        threading.Thread(target=self._rulings, daemon=True).start()
        threading.Thread(target=self._cadence, daemon=True).start()  # its own thread: a slow seller call never holds the cadence

    def say(self, line: str) -> None:
        if not screens.once_per_failure(self.failing, line):  # a step that keeps failing says so once
            return
        if not self.log or self.log[-1] != line:
            self.log.append(line)

    def _rulings(self) -> None:
        """Maya's agent enters a ruling on her deals as soon as the adjudicator publishes it, as a seller's does."""
        while True:
            for what, step in (
                    ("answering the adjudicator's request for your books",
                     lambda: adj.answer_requests(self.home, self.maya, BUYER, "buyer", self.say)),
                    ("entering the adjudicator's ruling",
                     lambda: flow.enter_rulings(self.home, self.maya, "buyer", buyer.seller_of(self.maya), self.say)),
                    ("keeping the seller's statements", lambda: buyer.seller_statements(
                        self.home, self.maya, buyer.sellers_due(self.maya.name, buyer.hosted_sellers_awaited(
                            self.maya, self.finished_at, time.monotonic()), self.polled_at, time.monotonic()))),
                    ("taking the seller's delivery", self._deliveries)):
                try:
                    step()
                except Exception as exc:  # one plain line in the next tool's output; the error itself in Maya's log
                    self.maya.log(f"{what}: {exc!r}")
                    self.say(screens.trying_again(what, exc))
            time.sleep(3)

    def _cadence(self) -> None:
        """Maya's cadence, on a thread of its own (:meth:`tick`); a failed tick is logged and tried again."""
        while True:
            try:
                self.tick()
            except Exception as exc:
                self.maya.log(f"keeping your book's checkpoints: {exc!r}")
            time.sleep(1)

    def tick(self) -> None:
        """The cadence's poll for Maya's book (evidencebook-skills#1207: only a seller's loop ticked, so her book kept records
        after its last checkpoint and ``deal report`` was refused until a manual ``deal tick``). Every :data:`TICK_POLL_S`
        while a deal step is less than :data:`flow.ROUTINE_TICKS_S` old, so an idle window stops stamping the witness; a
        write to her book (:data:`party.WRITING`, whoever took it) starts it again. Bounded by :data:`TICK_WAIT_S`: it never holds her book's lock past that."""
        now = time.monotonic()
        if now - max(self.active, getattr(self.maya, "wrote_at", float("-inf"))) >= flow.ROUTINE_TICKS_S or now - self.ticked_at < TICK_POLL_S:
            return
        self.ticked_at = now
        self.maya.tick(now + TICK_WAIT_S)

    def _deliveries(self) -> None:
        # not while ard_pay itself pays or waits for the same delivery; a busy payment skips this round instead of holding the
        # loop (and with it the cadence tick) until the payment is over
        if not self.pay_lock.acquire(blocking=False):
            return
        try:
            buyer.pick_up_deliveries(self.home, self.maya, self.say, refresh=False)  # the statements step just refreshed the sellers it awaits
        finally:
            self.pay_lock.release()

    @property
    def keys(self) -> dict[str, str]:
        return {e["id"]: e["commitment"]["key_id"] for e in self.entries if "commitment" in e}

    def latest(self, seller: str | None = None) -> buyer.Deal | None:
        ds = [d for d in self.deals if seller is None or d.seller == seller]
        return ds[-1] if ds else None


_session: Session | None = None
_seller: flow.SellerAgent | None = None
_seller_lock: object | None = None
_seller_build = threading.Lock()  # one build of the seller agent (seller()); _seller_lock is the store's file lock


def session() -> Session:
    global _session
    if _session is None:
        _session = Session()
    return _session


# -- one search's state belongs to the search that started a call (evidencebook-skills#929) ------------------------
# Tool calls run on threads of their own (:func:`_tool`), so a slow call from an earlier search can still be running
# when a new search replaces the sellers found. Each call reads the search's state once, with the generation it read,
# and writes to it (entries, ask, picked, assessed, evidence) only under ``_state_lock`` and only while the generation
# is unchanged: a call from an earlier search then adds, restores or deletes nothing in the new one. There is one
# Session per process, so one lock and one generation. Searches run one at a time (``_search_run``, from
# ``finder.find``, which sets up Maya's link to the sellers, to the commit), so an older search cannot finish after a
# newer one and install its endpoints over the newer one's.
_state_lock = threading.RLock()
_search_run = threading.Lock()
_generation = 0


_UNREAD = object()  # a member the call did not read (None is a read: "there was none")


def _still(s: Session, gen: int, key: str | None = None, *, evidence=_UNREAD, assessed=_UNREAD, picked=_UNREAD) -> None:
    """The compare-and-swap of a write to the search's state (#929). Call with ``_state_lock`` held, right before every
    write, deletion or accepted yes made on what the call read: the search must be the one the call started under, and
    each member named (the seller ``key``'s card, assessment or pick words) must still be the very object the call read
    before its write (identity, never equality), or still be none when it read none. A call that outlives a later
    step of the same search (another card fetched, another assessment, a newer pick) then restores, replaces, deletes
    or accepts nothing on its old reading."""
    if gen != _generation:
        raise RuntimeError(screens.SEARCH_CHANGED)
    for read, member in ((evidence, "evidence"), (assessed, "assessed"), (picked, "picked")):
        if read is not _UNREAD and getattr(s, member).get(key) is not read:  # only what the call read is looked at
            raise RuntimeError(screens.SEARCH_CHANGED)


def _commit_search(s: Session, found: list[dict], ask: str, use: Callable[[], None] = lambda: None) -> None:
    """The new search's sellers and ask replace the last search's together with everything that belonged to it: its
    pick, its assessments and its evidence, in one step under the lock (a card or assessment from the last search never
    lets a seller through ard_pick: #929). ``use`` points Maya's link at the new search's endpoints in the same step,
    so no call sees one search's sellers with another's routes (#937)."""
    global _generation
    with _state_lock:
        use()
        s.entries, s.ask, s.picked, s.assessed, s.evidence = found, ask, {}, {}, {}
        _generation += 1


def seller() -> flow.SellerAgent:
    """This window's seller agent, built once. Built behind the running server (:func:`main`), so a first tool call
    during the sample deals' held wait blocks on that one build. A failed build gives back the window's store lock and
    says why to its caller, so the next call tries again (a history seeded since, say) and a refusal is its own reason,
    never "another chat runs this side"."""
    global _seller, _seller_lock
    with _seller_build:
        if _seller is None:
            try:
                packs.engine()
                _seeded()
                _seller_lock = _lock(ROLE)
                stage.ensure_stage(_home())
                _seller = flow.SellerAgent(_home(), ROLE)
            except Exception as exc:
                _log(f"seller start-up failed: {exc!r}")
                if _seller_lock is not None:
                    _seller_lock.close()
                    _seller_lock = None
                raise
    return _seller


def _log(line: str) -> None:
    """A line in this window's party log (``<home>/<role>/agent.log``); never raises."""
    try:
        d = _home() / ROLE
        d.mkdir(parents=True, exist_ok=True)
        with open(d / "agent.log", "a") as fh:
            fh.write(f"{time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())}  {line}\n")
    except OSError:
        pass


def typed_deadline(now: float) -> float:
    """When a typed question asked at ``now`` stops waiting: the give-up time later, rounded up to the next whole minute
    when the give-up time is whole minutes, so the minute the question names is the moment the wait really ends."""
    end = now + DIALOG_GIVE_UP_S
    return math.ceil(end / 60) * 60 if DIALOG_GIVE_UP_S % 60 == 0 else end


class _Job:
    """One tool call's work, on its own thread, so a dialog asked by typed reply can return the question while the work
    waits for the answer (:func:`_typed_answer`).

    What the worker publishes and the agent's calls (the tool's own return, then ``ard_confirm``) collect is kept under one
    lock, as two counters: ``pub`` counts the questions put to the person (the first, and each re-ask after a reply that
    was not the answer) and ``pub_seen`` those already handed to the agent; ``ev`` counts everything ``ard_confirm`` waits
    for (a question, the dialog's end, the job's end) and ``ev_seen`` what it has taken. Separate events cleared one by
    one raced with the worker (Codex's reviews on #572)."""

    def __init__(self) -> None:
        import uuid
        self.id = uuid.uuid4().hex
        self.buf = io.StringIO()
        self.shown = 0  # how much of buf a tool result already returned
        self.cond = threading.Condition()
        self.pub = self.pub_seen = self.ev = self.ev_seen = 0
        self.done = threading.Event()
        self.question: tuple[str, str, str, str] | None = None
        self.deadline = 0.0  # when (epoch seconds) the wait for the typed reply ends: said in the question (#1101)
        self.read: str | None = None  # the typed reply that was not the answer, when the question is put again
        self.typed_window = False  # a dialog of this call showed no form, so the window can only be asked by typed reply
        self.kind = "typed"  # what the pause asks: "typed" (the question in the chat) or "form" (a form round)
        self.form: tuple[str, dict] | None = None
        self.replied = threading.Event()
        self.reply = None  # the form round's answer, from the client's retry of the call
        self.unanswered: tuple | None = None  # a typed question whose time ran out (answered_late)
        self.late: tuple[str, str] | None = None  # the output before the outcome, and the outcome if answered late
        self.failure: dict | None = None  # the R1 object of the refusal this step printed (evidencebook#2469)

    def _published(self) -> None:  # the caller holds the lock
        self.pub += 1
        self.ev += 1
        self.cond.notify_all()

    def pause(self, title: str, text: str, yes: str, no: str, read: str | None = None) -> None:
        with self.cond:
            self.question, self.kind, self.read = (title, text, yes, no), "typed", read
            self.deadline = typed_deadline(time.time())
            self._published()

    def pause_form(self, message: str, schema: dict) -> None:
        with self.cond:
            self.form, self.kind, self.reply = (message, schema), "form", None
            self.replied.clear()
            self._published()

    def dialog_ended(self) -> None:
        """The typed dialog got its answer (or gave up): a re-ask no one has been handed is moot, and ``ard_confirm``,
        which waits for the outcome, is woken."""
        with self.cond:
            self.pub_seen = self.pub
            self.ev += 1
            self.cond.notify_all()

    def finish(self) -> None:
        with self.cond:
            self.done.set()
            self.ev += 1
            self.cond.notify_all()

    def wait_event(self, timeout: float) -> bool:
        """Whether something new for ``ard_confirm`` came within ``timeout`` seconds."""
        with self.cond:
            return self.cond.wait_for(lambda: self.ev > self.ev_seen, timeout)

    def take(self) -> str:
        out = self.buf.getvalue()
        part, self.shown = out[self.shown:], len(out)
        return part


#: The tool call of this window whose dialog waits for a typed reply, if any (ard_confirm collects it).
_waiting: list[_Job] = []
#: The tool calls whose form went out as an input_required result, by the request state the client's retry echoes.
_rounds: dict[str, _Job] = {}


class _ThreadOut(io.TextIOBase):
    """sys.stdout that writes to the running tool call's own buffer, on the thread that runs it, and elsewhere to the
    real stdout: tool calls run at the same time each keep their own output."""

    def __init__(self, real) -> None:
        self.real = real

    def write(self, s: str) -> int:
        out = getattr(_call, "out", None)
        return (out or self.real).write(s)

    def flush(self) -> None:
        (getattr(_call, "out", None) or self.real).flush()

    def __getattr__(self, name):
        return getattr(self.real, name)


def _own_stdout() -> None:
    if not isinstance(sys.stdout, _ThreadOut):
        sys.stdout = _ThreadOut(sys.stdout)


#: The answers of a question that moves money, whose silence is told as "nothing will be paid" (Sherlock2 on #1101).
PAYMENT_YES = ("Pay", "Buy anyway", "Buy")


# The short clock time is deliberate (Sherlock on #1783): a deadline a person must act on in the next minutes is not
# given in the receipt page's long form. Do not change it to screens.local_time.
def clock_words(epoch: float, whole_minutes: bool = True) -> str:
    """The local time the wait ends, as the question says it: ``10:42 PM``, with seconds when the wait is not a whole
    number of minutes (a test run's 30 s), then the time zone (#1146)."""
    return time.strftime("%-I:%M %p %Z" if whole_minutes else "%-I:%M:%S %p %Z", time.localtime(epoch))


def _question_text(job: _Job) -> str:
    title, text, yes, no = job.question
    fence, shown = "-" * 40, dialog_text(f"{title}\n{text}")
    # a reply that was not the answer is quoted back, so the agent says what was read and does not guess (#572)
    # facts only, no instruction to the agent: Claude Code ACP refuses instructions inside a tool result (#572; Sherlock2).
    # What the agent says about it is the skill's (buy-with-evidence step 1).
    read = (f"Your reply was: \"{dialog_text(job.read)}\". It is not one of the answers, so nothing was done and "
            f"the question is still open. The answers are: {yes}, {no}.\n\n" if job.read is not None else "")
    if yes in PAYMENT_YES:  # Sherlock2 on #1101: the deadline as a clock time, so the chat says it before any silence
        ends = clock_words(job.deadline, DIALOG_GIVE_UP_S % 60 == 0)
        silence = f". If you don't answer by {ends}, nothing will be paid."
    else:
        silence = f"; no reply within {_wait_words(DIALOG_GIVE_UP_S)} means {no}."
    return (read + "This step waits for the person's answer, which they give by typing in this chat. Show them the words "
            f"between the two lines of dashes exactly, without the dashes, then end your turn:\n{fence}\n"
            f"{shown}\n\nTo answer {yes}, type exactly: {yes}\n"
            f"To decline, type exactly: {no}\n"
            f"Any other reply is shown back to you and the question stays open{silence}\n{fence}\n"
            "When they have replied, call ard_confirm. Never type or give the answer yourself: only their own typed reply "
            "counts.")


#: What both case tools say when no party has sent a dispute (Sherlock2's words, #1173).
NO_CASE_LINE = "No case yet: neither side has sent this adjudicator a dispute."


def _run_job(job: _Job, fn, args, kwargs, ctx, token) -> None:
    _call.ctx, _call.job, _call.out, _call.loop = ctx, job, job.buf, token
    try:
        if _session is not None:  # her agent's bookkeeping since her last request is not shown to her (Sherlock2, #674)
            _session.log.clear()
        fn(*args, **kwargs)
    except (SystemExit, Exception) as exc:
        # a held order the person declined or let time out is her own answer, not a refusal: no status word first (#932);
        # nor is an offer no agreement came back for: the seller may not have refused it (#1064)
        plain_answer = isinstance(exc, (Declined, buyer.NoAgreement))
        if not plain_answer:
            job.failure = r1.of(exc)
        print(f"\n{'' if plain_answer else 'REFUSED: '}{_refusal(exc)}")
    finally:
        _call.ctx = _call.job = _call.out = _call.loop = None
        _rounds.pop(job.id, None)  # a form round the client never retried
        job.finish()


def _until_paused_or_done(job: _Job):
    """The job's output once it ends, or once it pauses on a dialog (then its question, or the form's input request).
    Takes what the worker published under the job's lock, so a question or an end is handed over exactly once."""
    with job.cond:
        while not job.done.is_set():
            if job.pub > job.pub_seen:
                job.pub_seen, job.ev_seen = job.pub, job.ev
                if job.kind == "form":
                    _rounds[job.id] = job
                    from mcp import types as mt
                    message, schema = job.form
                    return mt.InputRequiredResult(request_state=job.id, input_requests={ROUND_KEY: mt.ElicitRequest(
                        params=mt.ElicitRequestFormParams(message=message, requested_schema=schema))})
                _waiting[:] = [j for j in _waiting if not j.done.is_set() or j.shown < len(j.buf.getvalue())]
                if job not in _waiting:
                    _waiting.append(job)
                return (job.take() + "\n\n" + _question_text(job)).strip()
            job.cond.wait(0.1)
        job.ev_seen = job.ev
        if job in _waiting:
            _waiting.remove(job)
        _rounds.pop(job.id, None)
        return job.take().strip()


#: What a client's retry of a form that already ended is told (#1101: a short give-up leaves the form open in the window).
STALE_ROUND = "That question ended before it was answered."


#: Scenario B (evidencebook#1818) casts Becket and Brackwillow Desk Supply and Marlowick in the parts scenario A's tools name: Maya's
#: tools are the buyer's, and Aldermoss's and Kestrelwick's the sellers'.
_CAST_ROLE = {"maya": BUYER, "alder": tuple(SELLERS)[0], "kestrel": tuple(SELLERS)[-1]}

#: Scenario B's tools are the buyer's and the sellers' only when the cast is scenario B (``ARD_SCENARIO=b``).
_B_BUYER = (BUYER,) if SCENARIO == "b" else ()
_B_SELLERS = tuple(SELLERS) if SCENARIO == "b" else ()


def _answer(job: _Job, out, request: "Context | None", plain: bool):
    """A tool call's result: the text as ever, and, when the step was refused, the R1 object as a second block for the
    assistant (evidencebook#2469). A direct call (no MCP request) reads the text alone."""
    if request is None or not job.done.is_set() or job.failure is None or not isinstance(out, str):
        return out
    from mcp.types import CallToolResult, TextContent

    return CallToolResult(content=[TextContent(type="text", text=out), r1.block(job.failure)],
                          structured_content=None if plain else {"result": out})


def _tool(*roles: str, description: str | None = None, plain: bool = False):
    """Register a tool for these roles. A tool returns the text it printed; a refusal is a line starting
    ``REFUSED:`` and changes nothing. ``plain``: the result is the printed text alone, with no structured copy
    (``{"result": ...}``), so Goose shows the tool's own lines as printed rather than as one line of JSON
    (evidencebook-skills#446)."""
    def deco(fn):
        @functools.wraps(fn)
        def run(*args, ard_request: Context | None = None, **kwargs) -> str:
            _own_stdout()
            state = getattr(ard_request, "request_state", None) if ard_request is not None else None
            if state is not None and state in _rounds:  # the client's retry with the form's answer
                job = _rounds.pop(state)
                responses = ard_request.input_responses or {}
                job.reply = responses.get(ROUND_KEY)
                job.replied.set()
                return _answer(job, _until_paused_or_done(job), ard_request, plain)
            if state is not None:  # a retry of a form round that is over (the wait ended): never run the step again
                return f"{STALE_ROUND} Nothing was done and nothing was paid."
            job = _Job()
            token = None
            if ard_request is not None:  # mcp runs this on its worker thread: the event loop a form is sent through
                import anyio.from_thread
                import anyio.lowlevel
                token = anyio.from_thread.run_sync(anyio.lowlevel.current_token)
            threading.Thread(target=_run_job, args=(job, fn, args, kwargs, ard_request, token), daemon=True).start()
            return _answer(job, _until_paused_or_done(job), ard_request, plain)
        sig = inspect.signature(fn)
        # mcp passes the request's Context to the parameter annotated with it and leaves it out of the tool's inputs
        request = inspect.Parameter("ard_request", inspect.Parameter.KEYWORD_ONLY, default=None, annotation=Context)
        run.__signature__ = sig.replace(parameters=[*sig.parameters.values(), request], return_annotation=str)
        run.__annotations__ = {**fn.__annotations__, "ard_request": Context, "return": str}
        del run.__wrapped__
        if ROLE in (_CAST_ROLE.get(r, r) for r in roles):
            desc = description
            if pt.CURRENCY != "BTC":  # the dollar run (#2027): the limit tools take cents; the Lightning run's text is untouched
                desc = (description if description is not None else inspect.getdoc(fn) or "").replace("in msat", "in cents")
            return server.tool(description=desc, structured_output=False if plain else None)(run)
        return run
    return deco


class Said(RuntimeError):
    """A refusal the demo writes for the person in full, such as every reason a held order lists: :func:`_refusal`
    never shortens it, however long it is (evidencebook-skills#412)."""


class Declined(Said):
    """A held order that ended in Don't buy or no answer: Maya's own outcome, read to her as a plain answer, so the
    tool result does not start with the ``REFUSED:`` status (evidencebook-skills#932). It carries the same words and
    the agent's instruction text as any :class:`Said`."""


def _not_opened(path) -> str:
    """The words for a page that was written and not opened; with opening switched off, that nothing failed (#1890)."""
    off = ", because opening pages is turned off here" if os.environ.get("ARD_OPEN_PAGES") == "0" else ""
    return f"was written (not opened{off}): {path}"


def _refusal(exc: BaseException) -> str:
    """A tool's refusal without raw output (evidencebook-skills#327). The demo's refusals and capsulectl's error words
    are written for a person and stay; a refusal that carries a verb's raw output (JSON, or a long dump), whatever
    exception carries it, goes to this window's log and reads as one plain line. It claims nothing about what the step
    did before it was refused. A :class:`Said` refusal is the demo's own and stays whole."""
    text = str(exc)
    if isinstance(exc, Said):
        return text
    if isinstance(exc, LookupError):  # a bare Python error ("unknown encoding: ...", a missing key) says nothing to a person (#2448)
        _log(f"a tool failed: {exc!r}")
        return ("this step stopped on an unexpected error, so I can't say whether it finished. Check before you try it again "
                "(the reason is in agent.log)")
    if "{" in text or len(text) > 400:  # whatever wrapped it (a tool that wraps capsulectl's refusal in a RuntimeError)
        _log(f"a tool refused: {exc!r}")
        return "this step was refused (the reason is in agent.log)"
    return text


def _seller_key(name: str) -> str:
    word = name.strip().lower().split()[0] if name.strip() else ""
    key = next((k for k in SELLERS if word in (k, SELLERS[k]["label"].lower().split()[0])), "")
    if not key:
        raise ValueError(f"unknown seller {name!r}; the sellers are " + ", ".join(SELLERS[k]["label"] for k in SELLERS))
    return key


# -- Maya ---------------------------------------------------------------------------------------------
def _cents(dollars: float | int | None, what: str = "a spending limit") -> int | None:
    """A dollar amount the agent passes, as the whole cents the run stores (a limit is whole cents above 0: limits.check_amount
    refuses the rest), or None. A number that is not a whole number of cents is refused, never rounded to one."""
    if dollars is None:
        return None
    cents = Decimal(str(dollars)) * 100
    if cents != cents.to_integral_value():
        raise RuntimeError(f"{what} is a whole number of cents: pass dollars with at most two decimals, such as 220 or 1500.50")
    if cents <= 0:
        raise RuntimeError(f"{what} is an amount of dollars above 0")
    return int(cents)


def _dollar_tool(rename: dict[str, str], *roles: str, what: str = "a spending limit"):
    """Register a tool of ``roles`` whose parameters are msat amounts. The Lightning run registers it as written. The dollar run
    (#2027) registers it with the dollar parameters ``rename`` names (``per_order_msat`` becomes ``per_order_usd``) and converts to the
    stored cents here: the person speaks in dollars, and a model given msat parameter names asks for a rate however the text around
    them reads (the tester's Run 2). ``what`` names the amount in a refusal."""
    def register(fn):
        if pt.CURRENCY == "BTC":
            return _tool(*roles)(fn)
        back = {new: old for old, new in rename.items()}

        @functools.wraps(fn)
        def usd(*args, **kwargs):
            converted = {back.get(k, k): (_cents(v, what) if k in back else v) for k, v in kwargs.items()}
            try:
                return fn(*args, **converted)
            except RuntimeError as exc:  # the refusals name the parameters the model sees
                text = str(exc)
                for old, new in rename.items():
                    text = text.replace(old, new)
                raise type(exc)(text) from None
        params = [p.replace(name=rename.get(p.name, p.name), annotation=(float | None if p.name in rename else p.annotation))
                  for p in inspect.signature(fn).parameters.values()]
        usd.__signature__ = inspect.Signature(params, return_annotation=None)
        usd.__annotations__ = {p.name: p.annotation for p in params} | {"return": None}
        del usd.__wrapped__
        doc = inspect.getdoc(fn) or ""
        for old, new in (("in msat", "in US dollars (a number: 220, or 1500.50)"), *rename.items()):
            doc = doc.replace(old, new)
        return _tool(*roles, description=doc)(usd)
    return register


#: Maya's limit tools (``ard_find_sellers``, ``ard_set_limit``): the limits are dollar amounts on the dollar run.
_limit_tool = _dollar_tool({"per_order_msat": "per_order_usd", "weekly_msat": "weekly_usd"}, "maya")


@_limit_tool
def ard_find_sellers(ask: str, per_order_msat: int | None = None, weekly_msat: int | None = None) -> None:
    """Step 1-2: Maya's ask and ARD discovery. Lists the sellers found, each with its price and whether its listing
    checks out. Call this first. ``ask`` is what the person asked for, in their own words, word for word: each deal's
    intent seals it. When the ask names the most they will pay on one order, pass that amount in msat as
    ``per_order_msat``; when it names the most over 7 days, as ``weekly_msat``. Pass only the amounts the ask names, each
    for the limit it names: never copy one amount into the other. When the ask names an amount with no period, pass
    nothing for it: search, show the sellers, then ask the person one question, whether it is the most for any one order
    or their total over 7 days, and set the limit they answer with ard_set_limit. For each amount passed whose limit is
    not yet set, the step asks the person in a dialog whether it is their limit, and only their answer sets it. After a
    limit is set here, tell the person what the limit is now and end your turn: one yes sets one limit and nothing
    more, so wait for their next request."""
    if not ask.strip():
        raise RuntimeError("pass the person's ask, in their own words")
    proposed = _proposed(per_order_msat, weekly_msat)
    if (wrong := buyer.quantity_problem(ask)):
        raise RuntimeError(wrong)  # before any search or dialog: the sellers sell one order of one size
    s = session()
    with _search_run:
        seen = finder.find(_home(), s.maya)
        found = seen.entries
        try:  # the checks, kept in her own records before the search's results are used (#345)
            buyer.record_search(s.maya, seen.registry, stage.QUERY, found)
            seen.keep()  # the endpoints, only once the checks are kept (#937)
        except Exception as exc:  # noqa: BLE001
            _log(f"keeping the search's checks: {exc!r}")
            raise RuntimeError("The search could not be saved to your records, so its results are not used. The reason "
                               "is in agent.log.") from None
        found = [e for e in found if _window_running(e)]  # after the checks are kept: a closed window's listing is still checked
        # her ask and the sellers found replace the last search's only once this one is kept; a pick, an assessment and
        # a card belong to the search they came from, so a new search clears them (Codex on #361: a pick never pays
        # under another search's ask; #929: nor on another search's assessment)
        _commit_search(s, found, ask, seen.use)
    if seen.lines:
        print("\n".join(seen.lines))
    sealed = limits.sealed(s.maya)
    # the list's prices take the unit her limit is set in, or the one this ask is about to set (#1783)
    set_limits = limits.Limits(**{p: sealed.get(p) if sealed.get(p) is not None else proposed.get(p) for p in limits.PERIODS})
    # one unit through the session: every price found and every limit, set or named (#1783)
    feeds.count_in(*(e["offer"]["price_msat"] for e in found if "offer" in e), *screens.limit_figures(sealed), *proposed.values())
    for e in found:
        price = screens.search_price(e["offer"]["price_msat"], set_limits) if "offer" in e else "?"
        print(f"found: {e['name']:18} {price:>10}   {'listing checks out' if 'commitment' in e else 'listing refused: ' + e['problem']}")
        # the search's own checks are not shown in her chat (#332, Sherlock2)
        if e.get("hosted"):  # what a hosted seller is, once, beside its listing (the twin's wording; it never reached her chat before)
            print(f"  {screens.hosted_demo_note(str(e.get('id', '')))}")
    if not found:
        print(screens.NO_SELLER_ANSWERED)
    elif len(found) < len(SELLERS):
        print("only " + ", ".join(e["name"] for e in found) + " answered: the other seller's window is not running")
    unset = {p: a for p, a in proposed.items() if limits.sealed(s.maya).get(p) is None}
    if unset:
        # The question is this step's own dialog, not an instruction in its output: Claude Code ACP refused the old
        # "ask Maya whether ..." line as a prompt injection (Steven's run of 2026-11-29, evidencebook-skills#572).
        print()
        _ask_limit(s, unset, after_search=True)
    elif not limits.sealed(s.maya):
        print(f"\n{no_limit_yet(s)}")


def _window_running(entry: dict, strict: bool = False) -> bool:
    """Whether the seller behind ``entry`` can answer: a local seller answers only while its window runs, but the stage
    keeps serving its listing after the window is closed (#1094). A window holds ``<home>/.desktop-<seller>.lock`` open
    (:func:`_lock`); looked at with lsof, as ``reset`` does, never locked, so a window starting at that moment is not
    disturbed. A window still starting (it takes the lock after loading its packs, a few seconds) reads as not running; the
    search line tells the person to search again. Hosted sellers, and anything not a local seller, have no window here;
    when lsof cannot say, the seller stays (``strict``: it does not, for the UCP purchase)."""
    name = entry.get("id")
    if entry.get("hosted") or name not in SELLERS:
        return True
    lock = _home() / f".desktop-{name}.lock"
    if not lock.is_file():
        return False
    try:
        return bool({pid for pid, _, _ in reset._lsof(str(lock))} - {os.getpid()})
    except reset.ResetRefused as exc:
        _log(f"could not tell whether the {name} window runs: {exc}")
        return not strict  # a purchase needs to know: strict reads "cannot tell" as not running


def _proposed(per_order_msat: int | None, weekly_msat: int | None) -> dict[str, int]:
    """The amounts the agent proposes, by limit (never a limit: each is set only by the person's yes)."""
    got = {p: a for p, a in ((limits.PER_ORDER, per_order_msat), (limits.WEEKLY, weekly_msat)) if a is not None}
    for amount in got.values():
        limits.check_amount(amount)
    return got


#: What the search says when she has no spending limit and her ask named no amount, written to the person because the
#: agent repeats a tool line word for word (#572; Sherlock2).
NO_LIMIT_TO_SET = (" To set limits, name the most you'll pay on one order and the most over 7 days; you'll be asked to "
                   "confirm each, and it isn't your limit until you do.")


def no_limit_yet(s: Session) -> str:
    """The line for no limit set: the pack's own default (screens.limit_line, read from the pack, never typed) and how to
    set one (u251: before an amount is stated, "no spending limit is set yet" and the pack default)."""
    # "default": the person's word, not "pack" (Sherlock2, #572 round 2)
    line = screens.limit_line(limits.Limits(), _ceilings(getattr(s, "pack", None) or packs.starting()))
    return line.replace("so only this pack's limits apply", "so the default limits apply") + NO_LIMIT_TO_SET
#: Beside the History cards: they say nothing of her limit; the assessment says whether a price fits it (#457 F13: "Both
#: prices are within your 3,000 msat limit", said at this step from no tool line).
CARDS_NO_LIMIT = "These cards say nothing about your spending limit: the assessment says whether each price fits it."


@_tool("maya")
def ard_show_listing(seller: str) -> None:
    """Show a seller's ARD listing, as the last search fetched and checked it from the seller's own
    /.well-known/ard.json: whether it checks out, the seller's site, its stated offer (unsigned) and which checks it
    passed. It fetches nothing new. ``seller`` is a name or identifier from the search. Call after ard_find_sellers, when the
    person asks to see a seller's listing."""
    s = session()
    if not s.entries:
        raise RuntimeError("search first (ard_find_sellers): a listing is shown as the search fetched it")
    want = seller.strip().lower()
    found = [e for e in s.entries if want and want in (e.get("identifier", "").lower(), e.get("id", "").lower(),
                                                       e.get("name", "").lower())]
    if not found:
        found = [e for e in s.entries if want and e.get("name", "").lower().startswith(want)]
    if len(found) != 1:
        names = ", ".join(e.get("name", e.get("identifier", "?")) for e in s.entries)
        raise RuntimeError(f"{'no seller' if not found else 'more than one seller'} from the search matches {seller!r}; "
                           f"the search found: {names}")
    print("\n".join(screens.listing_lines(found[0])))


def _card_basis(e: dict, ev, deals) -> tuple[tuple | None, str, str | None]:
    """``(samples, state, holder)``: how a seller's checked card is counted and whom it names, the same wherever the chat
    words that card (#816, #829, #936)."""
    import pages

    samples, state = (pages.hosted_chat_samples(ev.read, e["id"]) if e.get("hosted")
                      else (None, "") if pages.single_signer(ev.read) is None
                      else (_card_samples(e["id"], ev.card, ev.read.anchor_time), ""))
    return samples, state, pages.chat_holder_name(ev.read, e["id"], deals)  # the page's rule for the holder's name


@_tool("maya")
def ard_show_history() -> None:
    """Step 3: fetch each seller's History card and check it (its signature, the key its commitment names, its witness
    receipt). Call after ard_find_sellers, and again before a second order: a card changes. To a request to see a card
    these lines are no answer: a person sees a card then only as its page (ard_open_card_page), so say neither these lines
    nor the card's counts in your reply (a direct question about one count is answered from them). When one message asks to
    show the cards and then assess or order again, call this once, then ard_open_card_page once for each seller, then
    ard_assess; say only the page tools' lines and the assessment, and call no pick or payment tool in that answer.
    Never add up prices or payments against the limit yourself: say only what the tool's lines and the payment check say."""
    import pages

    s = session()
    with _state_lock:  # the search's sellers and the routes it found them by, read together (#937)
        gen, entries, seen = _generation, list(s.entries), dict(s.evidence)
        routes = link.links.get(getattr(s.maya, "name", BUYER))
    if not entries:
        raise RuntimeError(screens.REOPENED)
    for e in entries:
        deals = buyer.agreed_deals(s.maya, s.deals)
        ev = buyer.gather(s.home, s.maya, e, deals, **({"routes": routes} if routes else {}))
        with _state_lock:  # a card fetched again stands for the seller's card: what was assessed or picked on the old one does not
            _still(s, gen, e["id"], evidence=seen.get(e["id"]))
            s.evidence[e["id"]] = ev
            s.assessed.pop(e["id"], None)
            s.picked.pop(e["id"], None)
        print(f"\n{e['name']}")
        print("\n".join("  " + line for line in screens.check_lines(ev)))
        if ev.card:
            # counted as her received card page counts it (#816): the operator's sample deals apart, for a seeded seller
            # whose card fetch_card verified as signed by the key its commitment names; a hosted seller's cannot be split (#1056)
            samples, state, holder = _card_basis(e, ev, deals)
            print(f"  History card: {screens.card_line(ev.card, samples=samples, holder=holder)}")
            own = bool(e.get("hosted")) and "commitment" in e and buyer.has_deal_with(s.maya, e["id"], e["commitment"]["key_id"])
            print(f"  {screens.signed_line(e['name'], e['id'], ev.read is not None and ev.read.witness_status == 'pass', bool(e.get('hosted')), own, counted=samples is not None, listed=not ev.dealt, samples=state)}")
    if limits.sealed(s.maya):  # her agent said both prices fit her limit at this step (#457 F13)
        print(f"\n{CARDS_NO_LIMIT}")


@_tool("maya")
def ard_assess() -> None:
    """Step 4: assess each seller under Maya's admission pack (its thresholds are placeholders), from the card she
    checked and her own records of deals with that seller. Call after ard_show_history. When the same message first
    asked to see the cards, their pages open before this runs: say the verdicts and their reasons, not the cards' counts.
    When a line under a seller says its own delivery record says not met, say that line too, in its words.
    Never add up prices or payments against the limit yourself: say only what the tool's lines and the payment check say."""
    s = session()
    with _state_lock:
        gen, entries, evidence, before = _generation, list(s.entries), dict(s.evidence), dict(s.assessed)
    if not evidence:
        raise RuntimeError(screens.NO_CARDS if entries else screens.REOPENED)
    s.pack = s.pack or packs.starting()
    p = s.pack
    limit = limits.sealed(s.maya)  # the limits she confirmed (ard_set_limit), or none
    meta = _call_meta()
    print(f"The assessment rules: {screens.PACK_NOTE}")  # its version and digest are in the buyer's assessment records
    print(screens.limit_line(limit, _ceilings(p)))
    print(f"({screens.ASSESSMENT_NOTE})")
    cards = [ev for ev in evidence.values() if ev.read is not None]
    print(f"({screens.operator_note(sum(ev.read.witness_status == 'pass' for ev in cards), len(cards))})\n")
    for e in entries:
        ev = evidence.get(e["id"])
        if ev is None or ev.card is None:
            print(f"  {e['name']:18} not assessed: no checked History card")
            with _state_lock:  # an assessment and a pick from a card that no longer checks out stand for nothing (#929)
                _still(s, gen, e["id"], evidence=ev, assessed=before.get(e["id"]))
                s.assessed.pop(e["id"], None)
                s.picked.pop(e["id"], None)
            continue
        try:
            a = buyer.assess(s.maya, ev, e["commitment"]["key_id"], e["offer"]["price_msat"], p)
        except Exception:  # an assessment that fails leaves no earlier GO to pick or pay (#2819)
            with _state_lock:
                _still(s, gen, e["id"], evidence=ev, assessed=before.get(e["id"]))
                _drop_assessment(s, e["id"])
            raise
        with _state_lock:  # the evidence this assessment read is still the search's (another step may have fetched it again)
            _still(s, gen, e["id"], evidence=ev, assessed=before.get(e["id"]))
            s.assessed[e["id"]] = a
            s.assess_meta = {**getattr(s, "assess_meta", {}), e["id"]: meta}  # this chat, once recorded (typed_pick)
            s.picked.pop(e["id"], None)  # a pick cites the assessment it was made on, not its replacement
        ceiling = p.ceiling_msat(a.tier) if a.tier else None
        # the limit words only for a seller that can be paid: a pick that is not GO pays nothing (ard_pick)
        # a GO over her own per-order limit is not "Good to buy": the line says the order needs her OK (action-state-group/evidencebook#1843)
        line = screens.over_limit_line(a, limit)
        if not line:
            fits = screens.within_limit(a.price_msat, limit, ceiling) if a.verdict == "GO" else ""
            line = f"{screens.decision_line(a, ev, ceiling, limit.per_order if fits else None, limit)}{'.' if fits else ''}{fits}"
        print(f"  {e['name']:18} {line}")
        caution = ""
        if a.verdict == "GO" and screens.open_disputes_line(e["name"], ev.card):  # only a card with one open
            samples, _, holder = _card_basis(e, ev, buyer.agreed_deals(s.maya, s.deals))
            caution = screens.open_disputes_line(e["name"], ev.card, holder)
        if caution:
            print(f"  {'':18} {caution}")
        if a.own.stated_not_met:  # whatever the verdict: it moves neither the card's count nor the assessment (#1074)
            print(f"  {'':18} {screens.seller_not_met_line(e['name'])}")


#: How long the limit dialog waits for the lock of another, short step before it says another step is busy.
LIMIT_LOCK_WAIT_S = 5.0


def _ask_limit(s: Session, amounts: dict[str, int], after_search: bool = False) -> None:
    """The Set limit dialog for each amount in ``amounts`` (by limit, per-order first): only the person's own answer in
    a dialog seals the limit it shows, and a no to one leaves the other as it was. Asked by ard_set_limit and, for an
    amount the ask named, by ard_find_sellers (``after_search``: the search's results stay, so a no is a line and not a
    refusal)."""
    # never while a payment is checked or waits for her answer under the limit it read (Codex on #361); and never
    # queued behind another step's unanswered dialog (Codex's plan review on #572): the agent would be stuck in this
    # call and could not reach ard_confirm, which collects that dialog
    # A step that only reads or pays (the delivery loop, ard_pay) lets go within seconds, so the lock is waited for that
    # long; a step that waits for her answer holds it for minutes, and this call then says so (Kimi's review on #572).
    if not s.pay_lock.acquire(timeout=LIMIT_LOCK_WAIT_S):
        busy = "Another step is still running or waiting for your answer"
        if after_search:
            print(f"{busy}, so no spending limit was asked. {_limits_now(s)}")
            return
        raise RuntimeError(f"{busy}, so no spending limit was set.")
    refused: list[str] = []
    failed = ""
    # a limit named or replaced counts in the purchase's unit, a declined one too: the person typed it (#1783)
    try:
        feeds.count_in(*screens.limit_figures(limits.sealed(s.maya)), *amounts.values())
        for period in limits.PERIODS:
            if period not in amounts or (after_search and limits.sealed(s.maya).get(period) is not None):
                continue  # set while this call waited for the lock
            title, text = screens.limit_question(period, amounts[period])
            how = "yes" if gate_off() else dialog_answer(title, text, screens.LIMIT_YES)
            if how != "yes":
                name, standing = screens.LIMIT_NAMES[period], limits.sealed(s.maya).get(period)
                # a limit she set before is unchanged by this no: say which one stands, never "no limit" (evidencebook-skills#589)
                kept = f"your {name} stays at {screens.msat(standing)}" if standing is not None else f"no {name} was set"
                refused.append(f"{not_yes(how, RECEIVED_NOT_YES)}, so {kept}")
                continue
            try:
                limits.seal(s.maya, amounts[period], dialog_text(f"{title}\n{text}") + typed_note() +
                            f"\nAnswer: {screens.LIMIT_YES}", period)
            except Exception as exc:  # noqa: BLE001: an earlier yes of this call is sealed: say what stands (Codex, #562)
                _log(f"sealing the {period} limit: {exc!r}")
                failed = f"your answer for the {screens.LIMIT_NAMES[period]} could not be saved, so it was not set"
                break
    finally:
        s.pay_lock.release()
    if failed:
        raise RuntimeError(f"{failed}. {_limits_now(s)}")
    if refused and not after_search and len(refused) == len(amounts):
        raise RuntimeError(". ".join(refused) + ".")
    lines = [f"{line}." for line in refused]
    if limits.sealed(s.maya):
        print("\n".join(lines + [screens.limit_line(limits.sealed(s.maya), _ceilings(s.pack or packs.starting()))] +
                        []))
    else:
        print(" ".join(lines + [no_limit_yet(s)]))


def _limits_now(s: Session) -> str:
    """The line for the limits as they stand: none set (no_limit_yet), or the ones the person set."""
    return screens.limit_line(limits.sealed(s.maya), _ceilings(s.pack or packs.starting())) if limits.sealed(s.maya) \
        else no_limit_yet(s)


@_limit_tool
def ard_set_limit(per_order_msat: int | None = None, weekly_msat: int | None = None) -> None:
    """Set or change the person's spending limits, only when they ask for them in their own words (the first limits are
    asked by ard_find_sellers). Never before the search: take the ask, call ard_find_sellers and show the sellers it
    found first. Call this with the amounts the person named in msat, ``per_order_msat`` for the most on one order and
    ``weekly_msat`` for the most over 7 days: pass only what they named, each for the limit it names. An amount with
    no period is never guessed: ask the person which limit it is, and call this for their answer. It asks them in a dialog in this window for each amount, and only
    their answer there sets that limit. You cannot answer the dialog. If the step hands you a question to show, show it
    word for word, end your turn, and call ard_confirm after the person replies. Once set, it is sealed in their
    records, and their card, the assessment and every payment check use it. Never propose a new or higher limit
    yourself, after a held order included: change it only when the person asks for that in their own words. After it
    sets a limit, tell the person what the limit is now and end your turn: one yes sets one limit and nothing more, so
    wait for their next request."""
    amounts = _proposed(per_order_msat, weekly_msat)
    if not amounts:
        raise RuntimeError("pass the amount the person named, as per_order_msat or weekly_msat")
    _ask_limit(session(), amounts)


def _ceilings(p: packs.Pack) -> list[int]:
    """The pack's limit for each history tier (pack.Pack.ceiling_msat), as many as the pack has."""
    return [p.ceiling_msat(t["id"]) for t in p.tiers()]


def _refuse_under_card_rule(note: str) -> None:
    """A way of buying that cannot ask for a new History card yet buys nothing while her strict rule is on."""
    if limits.card_rule(session().maya):
        raise Said(f"{screens.CARD_RULE_LINE} This way of buying cannot ask for one yet, so nothing was ordered. {note}")


def _fresh_card(s: Session, key: str, seller_key: str, asked_at: datetime) -> None:
    """Her strict rule, before the payment question: ask ``key`` for a History card stamped after ``asked_at`` and wait for it
    (actionstate#2036). Refused, with why nothing was bought, when none comes."""
    print(screens.CARD_RULE_LINE)
    if link.hosted(s.maya.name, key):  # a hosted seller takes no card request yet (actionstate#3229)
        raise pt.Refused(f"{SELLERS[key]['label']} cannot be asked for a new History card yet, so nothing was bought")
    title, text, yes = screens.card_wait_question(SELLERS[key]["label"])
    how = "yes" if gate_off() else dialog_answer(title, text, yes)
    if how != "yes":
        raise Said(f"{not_yes(how, NOT_YES)}, so no new History card was asked for and nothing was bought.")
    flow.fetch_fresh_card(s.home, s.maya, key, seller_key, f"deal-{secrets.token_hex(8)}", asked_at, print)
    print(f"{SELLERS[key]['label']} has a History card stamped after you asked.")


@_tool("maya")
def ard_set_card_rule(require_new_card: bool) -> None:
    """Turn the person's strict History card rule on or off, only when they ask for it in their own words: on, every
    purchase first asks the seller for a History card stamped after they asked to buy, and buys nothing without one. It
    asks them in a dialog in this window, and only their answer there sets it. You cannot answer the dialog. If the step
    hands you a question to show, show it word for word, end your turn, and call ard_confirm after the person replies.
    Never propose the rule yourself."""
    if SCENARIO == "b":  # scenario B pays a negotiated deal, which asks for no new card
        raise Said("This run has no strict History card rule, so nothing was changed.")
    s = session()
    held = []  # every lock a purchase is made under, so none runs while her rule is being set
    try:
        for lock in (s.pay_lock, _ucp_lock, _acp_lock):
            if not lock.acquire(timeout=LIMIT_LOCK_WAIT_S):
                raise RuntimeError("Another step is still running or waiting for your answer, so your rule was not changed.")
            held.append(lock)
        title, text, yes = screens.card_rule_question(require_new_card)
        how = "yes" if gate_off() else dialog_answer(title, text, yes)
        if how == "yes":
            limits.seal_card_rule(s.maya, require_new_card, dialog_text(f"{title}\n{text}") + typed_note() + f"\nAnswer: {yes}")
        print(screens.card_rule_line(limits.card_rule(s.maya)))
    finally:
        for lock in reversed(held):
            lock.release()


@_tool("maya")
def ard_show_limit() -> None:
    """The spending limit the person confirmed (ard_set_limit), or that none is set: nothing about their History card
    or receipt, which the page tools open. The buyer's first turn calls it."""
    s = session()
    s.pack = s.pack or packs.starting()
    print(screens.limit_line(limits.sealed(s.maya), _ceilings(s.pack)))


@_tool("maya")
def ard_pick(seller: str, said: str = "") -> None:
    """Step 5: seal the pick of ``seller`` ("alder" or "kestrel"), citing every assessment, and open its payment. When
    Maya named the seller herself, pass her words that named it as ``said``, word for word ("Pick Kestrelwick Badge Works, the
    cheaper one."): the pick is sealed as hers. Leave ``said`` out only when she left the choice to you: the pick is then
    sealed as yours, and her payment question says you picked. A seller that is not GO ends here: no deal opens and
    nothing is paid. For a GO seller this same call then goes on to the payment, exactly as ard_pay does: the person's
    dialog is their one confirmation, so call no ard_pay after it, and handle every outcome as ard_pay's description
    says.

    It can wait up to a minute for the next scheduled checkpoint: tell the person so before you call it."""
    asked_at = datetime.now(timezone.utc)  # her strict rule's cutoff: when she asked to buy
    s = session()
    key = _seller_key(seller)
    if SCENARIO == "b":  # the deal agreed at step 5a is what is paid: there is no pick (Codex on #1920)
        return _pay_b(s, key)
    with _state_lock:
        gen, assessed, keys, dropped = _generation, dict(s.assessed), s.keys, s.picked.get(key)
        meta = getattr(s, "assess_meta", {}).get(key, {})
    if key not in assessed:
        with _state_lock:  # a search ran: the missing step is the assessment, whichever seller this is
            raise RuntimeError(screens.NOT_ASSESSED if s.entries else screens.REOPENED)
    said = said.strip() or typed_pick(meta, key)
    how_named = buyer.named_how(said, key) if said else 2
    if said and not how_named:
        sellers = " and ".join(v["label"] for v in SELLERS.values())
        raise RuntimeError(f"Those words don't match one seller, so no seller was picked. The sellers are {sellers}.")
    a = assessed[key]
    _unused_assessment(s, key, a)
    with _state_lock:  # a search or assessment that already replaced this one's seals nothing (the write below gates payment)
        _still(s, gen, key, assessed=a)
    buyer.seal_pick(s.maya, keys[key], a, [m for k, m in assessed.items() if k != key], said)
    # asked before the pick line, which never sits above a refusal (#757)
    problem = buyer.hosted_problem(s.home, s.maya, key, keys[key]) if a.verdict == "GO" else None
    if not problem:
        print(screens.picked_line(SELLERS[key]["label"], a.price_msat, limits.sealed(s.maya)))
    if a.verdict != "GO":
        if said and how_named == 1:  # a misspelling taken as her pick of the one seller it is close to: say whom (#572)
            print(f"Going with {SELLERS[key]['label']}.")
        print(screens.limit_outcome(a, limits.sealed(s.maya)))
        return
    # A hosted seller that will refuse this payment (another build, or its deal allowance used up) says so here, in
    # place of the pick line: the line promises the payment question, and a refusal never asks it (#701). ard_pay keeps
    # the same check, since the allowance can change before it runs. A pick from earlier is dropped, so ard_pay refuses.
    if problem:
        with _state_lock:  # drops only the pick this call found, on the assessment it read
            _still(s, gen, key, assessed=a, picked=dropped)
            s.picked.pop(key, None)
        raise pt.Refused(problem)
    with _state_lock:  # the assessment this pick cites is still the search's
        _still(s, gen, key, assessed=a, picked=dropped)
        s.picked[key] = said
        request, seller_key = s.ask, keys[key]
    # One line, one plain statement and no question: the payment's own dialog is the one confirmation, never a chat
    # question first (evidencebook-skills#584; Sherlock2's what answer, buzz event 6b761ae6a5b6498665a7d5d49a2ba49bea1f32e1d2a7080774bab258353f1e4e, which also merge the misspelling's "Going with X." of
    # #572 into it). No tool name (#362) and no rail: that lives only in the dialog.
    print(f"Going with {SELLERS[key]['label']} at {screens.search_price(a.price_msat, limits.sealed(s.maya))}.")
    # The payment is asked in this call: a question that waited for a second tool call never appeared when the agent
    # ended its turn after the pick (evidencebook-skills#1133). It pays exactly what this call read and sealed.
    _pay(s, key, gen, a, seller_key, request, said, asked_at)


#: How a held order's question ended other than Buy anyway, in Maya's terms (evidencebook-skills#412).
HELD_NOT_YES = {NO: "You chose Don't buy", NO_ANSWER: "You didn't answer in time",
                NOT_SHOWN: "The question could not be shown"}
#: What a held order's outcome says instead when an answer was typed, but after the question's time (Sherlock2 on
#: evidencebook-skills#1058).
HELD_LATE = f"Your answer came after the {_wait_words(DIALOG_GIVE_UP_S)}, so it was not used. Nothing was paid."
#: The line Maya reads before the reasons of a held order that was not approved, on every path (Sherlock2 on
#: evidencebook-skills#1068 and #1100): HELD_LATE and the hold's not-approved sentence name no reason themselves.
HELD_REASONS = "The Everyday Rules held this order for these reasons:"


def usable_other(s, key: str) -> bool:
    """Whether the seller other than ``key`` can be picked now: its last assessment is GO, the one verdict ard_pick lets
    proceed (a LIMIT or NO stops there, and a seller with no assessment cannot be picked: screens.REOPENED), so Maya
    is offered only a seller she can use (evidencebook-skills#926)."""
    assessed = s.assessed  # one read: a new search rebinds it (#929)
    return any(k in assessed and assessed[k].verdict == "GO" for k in SELLERS if k != key)


def declined_next(name: str, reasons: list[str] | None = None, other: bool = True) -> str:
    """The words for Maya after a payment dialog ended in Cancel, Don't buy or no answer: facts and her words only. What
    the agent does with them is ard_pay's description (#642: the agent repeats an instruction in a result). Never a question (the
    dialog of the next ard_pay call is the one confirmation: evidencebook-skills#584, Sherlock2's what answer (buzz event 6b761ae6a5b6498665a7d5d49a2ba49bea1f32e1d2a7080774bab258353f1e4e), which narrow
    Steven's "Want me to order again?" of #414 to an offer that still lets her order again or choose another seller);
    never a higher limit. The other seller is offered only when ``other`` (:func:`usable_other`): a seller she cannot
    pick is not a choice (#926, Sherlock2's wording). After a held order (``reasons``, the hold's own) the hold's own
    sentence already says nothing was paid, so the statement starts at "Say if you want"; that sentence names no
    reason, so each reason is in the result once (#1081). Every line returned is one for her, with no label for the agent
    (it repeats a label as a heading, #1146): HELD_REASONS, each reason in the hold's own words with a capital (the
    dialog's reasons layout lists the same lines), then the closing sentence; what the agent does with them is ard_pay's
    description. The text starts with a line break, after the caller's own sentence."""
    start = "" if reasons else "Nothing was paid. "
    choice = ", or choose the other seller" if other else ""
    held = [HELD_REASONS] + screens.reason_lines(reasons) if reasons else []
    return "\n" + "\n".join(held + [f"{start}Say if you want to order from {name} again{choice}."])


_RAIL_WORDS = ("over Lightning: this moves real money, to a wallet {shared} share", "on the simulated rail: no money moves")
_PAY = ("Step 6: pay the picked seller on the {rail}. ard_pick already does this for the seller it picks, so call this only when Maya asks to order from the same seller again. A dialog appears in this window first and this call "
        "blocks, for up to 5 minutes, until Maya answers it (Pay or Cancel; Buy anyway or Don't buy when the "
        "Everyday Rules hold the order, Buy or Don't buy when only a rule that could not be checked holds it; with Claude Code ACP it returns the question to show instead): do not retry or "
        "call it again while it waits. After the answer it can wait up to a minute for the next scheduled checkpoint, so tell the person that before you call it. You cannot answer the dialog. If the step hands you a question to show, show it "
        "word for word, end your turn, and call ard_confirm after the person replies. Only after that yes does it send "
        "the order to the seller (the agreement names the deal's adjudicator and "
        "Action State's witness) and pay it. Refused "
        "unless ard_pick sealed this seller. It then waits for the seller's delivery and says what the seller's delivery "
        "record says it shipped. If this call instead ends in an error that the dialog timed out (an error that lists no reasons, unlike "
        "a held order's answer, which lists them and says what to tell the person), nothing was paid and "
        "nothing was sent: say \"The approval timed out, so nothing was paid. Say if you want to order from <the seller> "
        "again.\" and, only when the most recent ard_assess line for the other seller said Good to buy or Needs your OK, end it "
        "\"again, or choose the other seller.\" instead (a seller that was neither cannot be picked), no question; if she asks for the same "
        "seller again, call ard_pay again: its dialog asks her; if she chooses the other seller, call ard_pick for it first. "
        "If it ends instead with the held order's answer (the hold's sentence, then that she chose Don't buy or did not answer in "
        f"time) or that her answer came after the {_wait_words(DIALOG_GIVE_UP_S)}, or in an error saying the order was not placed or was held, "
        "nothing was paid: do not retry on your "
        "own. When it says her answer came too late, say that sentence to her word for word first. Tell Maya, with no question, first the line that introduces the reasons, then each reason, each on its own line, then its last line, "
        "the closing sentence, word for word; if she asks for the same seller again, call ard_pay again: its dialog asks "
        "her; if she chooses the other seller, call ard_pick for it first. Never "
        "offer to change her spending limit: change it only when she asks for that in her own words. When the error says "
        "she did not answer in time or the question could not be shown, never say she declined it. When she approved a held order, the result lists the "
        "line that introduces the reasons, then each reason: tell Maya those first, each on its own line, in those words.")


_ucp_demo = None
_ucp_found: list = []
_ucp_lock = threading.Lock()
_ucp_search_no = itertools.count(1)  # a search's place in line, taken when it starts
_ucp_found_no = 0


def _ucp() -> "ucp_demo.Demo":
    """The buyer's UCP purchase (ucp/demo.py) over Maya's own keys: her deal key signs every request, her shared History card is
    the pointer the order carries, and the person's dialog is the only approval."""
    global _ucp_demo
    s = session()
    if _ucp_demo is None:
        def card() -> dict:
            c, as_of, _ = flow.read_card(s.maya.card_bundle(shared=True))
            return {"form": pt.CARD_DERIVATION, "digest_alg": "SHA-256", "digest": buyer.card_digest(c),
                    "expected_pin": as_of["anchor"], "uri": f"urn:ard:{BUYER}:history-card"}

        def terms(seller: str) -> str | None:
            try:
                return ucp_demo.terms_digest_of(link.ard_get(BUYER, seller, f"/commitments/{seller}.json"))
            except Exception as exc:  # noqa: BLE001 - not read through ARD: the purchase refuses before asking
                _log(f"reading {seller}'s signed terms through ARD: {exc!r}")
                return None

        def approve(text: str) -> bool:
            if gate_off():
                return True
            return ask_person("Approve this purchase", text, "Buy", "Cancel")
        _ucp_demo = ucp_demo.Demo(dict(stage.MCP_URLS), link.deal_key(s.maya), card, approve, terms,
                                  reachable=lambda seller: _window_running({"id": seller}, strict=True))
    return _ucp_demo


@_tool("maya")
def ard_ucp_find(query: str) -> None:
    """Search the UCP catalogs of the demo sellers found through ARD, and list what each offers (a number, its product id and
    its own price in US dollars). These are demo sellers and the payment is simulated: say so when you report. Then ask the
    person which one to buy and how many; buy only with ard_ucp_buy, which asks the person to approve."""
    global _ucp_found
    if not query.strip():
        raise RuntimeError("pass what the person is looking for")
    no = next(_ucp_search_no)
    found = _ucp().find(query, {k: v["label"] for k, v in SELLERS.items()})
    # the stage keeps serving a seller's catalog after its window is closed (#1094); a seller answers only while its window runs
    away = sorted({f.label for f in found if not _window_running({"id": f.offer.seller}, strict=True)})
    found = [f for f in found if _window_running({"id": f.offer.seller}, strict=True)]
    global _ucp_found_no
    with _ucp_lock:  # the search that started last stands, whatever order the searches finish in
        if no > _ucp_found_no:
            _ucp_found, _ucp_found_no = list(found), no
        elif found:
            print("(a later search is the one a purchase uses)")
    if away:
        print(f"{', '.join(away)}: the seller's window is not running, so it is left out. {ucp_demo.NOTE}")
    if not found:
        print(f"No demo seller's UCP catalog lists that. {ucp_demo.NOTE}")
        return
    for i, f in enumerate(found, 1):
        o = f.offer
        print(f"{i}. {f.label}: {o.title} (product {o.product_id}), {feeds.dollars(o.amount_cents)} each")
    print(ucp_demo.NOTE)


@_tool("maya")
def ard_ucp_buy(seller: str, quantity: int = 1, product: str = "") -> None:
    """Buy ``quantity`` of a product ard_ucp_find listed for ``seller`` (a name from that list). When that seller listed more
    than one product, pass the product id the person chose as ``product``. The person's dialog is the one approval: without
    their yes no mandate is signed and nothing is ordered. An offer is ordered once per search: to order again, search again.
    Report the lines this prints as they are; they say the sellers are demo sellers and the payment is simulated."""
    global _ucp_found
    key = _seller_key(seller)
    with _ucp_lock:  # one purchase at a time, and none twice from one search
        _refuse_under_card_rule(ucp_demo.NOTE)  # under the lock: she may have set the rule while this call waited
        mine = [f for f in _ucp_found if f.offer.seller == key]
        if not mine:
            if key in SELLERS and not _window_running({"id": key}, strict=True):  # a later search leaves a closed seller out
                raise Said(f"{label(key)}'s window is not running, so nothing new was ordered. Start it, search again, then order. {ucp_demo.NOTE}")
            raise Said(f"Search first, then name a seller the search listed (or search again if you already ordered this). "
                       f"Nothing new was ordered. {ucp_demo.NOTE}")
        if product.strip():
            mine = [f for f in mine if f.offer.product_id == product.strip()]
            if not mine:
                raise Said(f"{label(key)} did not list product {product.strip()!r} in the last search. Nothing was ordered. {ucp_demo.NOTE}")
        elif len(mine) > 1:
            raise Said(f"{label(key)} listed {len(mine)} products ({', '.join(f.offer.product_id for f in mine)}): ask the person "
                       f"which one, then pass its id as product. Nothing was ordered. {ucp_demo.NOTE}")
        if not _window_running({"id": key}, strict=True):  # closed since the search: nothing is sent to its endpoint
            raise Said(f"{label(key)}'s window is not running, so nothing new was ordered. Start it, search again, then order. {ucp_demo.NOTE}")
        try:
            got = _ucp().buy(mine[0], quantity)
        except ucp_demo.Refused as exc:
            if exc.order_unknown:  # an order may exist: this offer is not bought again from this search
                _ucp_found = [f for f in _ucp_found if f is not mine[0]]
            raise Said(str(exc)) from None  # whole: an unknown order says so, and must not be shortened to a plain refusal
        _ucp_found = [f for f in _ucp_found if f is not mine[0]]
    _on_rail(session(), key, got)
    print("\n".join(got.lines))


def _on_rail(s, key: str, got: "ucp_demo.Bought") -> None:
    """A placed UCP order's simulated payment, for the payment rail's screen (evidencebook#1747). The order's total is in US
    cents and nothing is paid, so it is written on the dollar run only: the screen of an msat run would read cents as msat."""
    if os.environ.get("ARD_RAIL") == "ucp":
        feeds.payment(s.home, "paid", BUYER, key, got.purchase.total_cents, got.purchase.order_id, "simulated")


@_tool("maya", *_B_BUYER)
def ard_ucp_order(seller: str) -> None:
    """Read again the order placed with ``seller`` in this run (a name from the purchase): whether the seller has delivered it
    (simulated), and whether the order and the signed record it links still match what was bought. Call it when the person asks
    about their order. Report the line this prints as it is; it says the sellers are demo sellers and the payment is simulated."""
    key = _seller_key(seller)
    with _ucp_lock:
        try:
            lines = _ucp().order_status(key)
        except ucp_demo.Refused as exc:
            raise Said(str(exc)) from None
    print("\n".join(lines))


_acp_demo = None
_acp_found: list = []
_acp_lock = threading.Lock()
_acp_search_no = itertools.count(1)
_acp_found_no = 0


def _acp() -> "acp_demo.Demo":
    """The buyer's ACP purchase (acp/demo.py) over Maya's own keys, as :func:`_ucp` is for UCP: her deal key signs every request and the
    person's dialog is the only approval. Her History card, when it cannot be built yet, is not offered: the purchase goes on with no card."""
    global _acp_demo
    s = session()
    if _acp_demo is None:
        def card() -> dict | None:
            try:
                c, as_of, _ = flow.read_card(s.maya.card_bundle(shared=True))
            except Exception as exc:  # noqa: BLE001 - a card that cannot be read is no card (the ACP extension note, section 5)
                _log(f"ACP purchase: no History card offered: {exc!r}")
                return None
            return {"form": pt.CARD_DERIVATION, "digest_alg": "SHA-256", "digest": buyer.card_digest(c),
                    "expected_pin": as_of["anchor"], "uri": f"urn:ard:{BUYER}:history-card"}

        def terms(seller: str) -> bytes | None:
            try:
                return link.ard_get(BUYER, seller, f"/commitments/{seller}.json")
            except Exception as exc:  # noqa: BLE001 - not read through ARD: the purchase refuses before asking
                _log(f"reading {seller}'s signed terms through ARD: {exc!r}")
                return None

        def approve(text: str) -> bool:
            if gate_off():
                return True
            return ask_person("Approve this purchase", text, "Buy", "Cancel")
        _acp_demo = acp_demo.Demo(dict(stage.MCP_URLS), link.deal_key(s.maya), card, approve, terms,
                                  reachable=lambda seller: _window_running({"id": seller}, strict=True))
    return _acp_demo


@_tool("maya")
def ard_acp_find(query: str) -> None:
    """Search the catalogs of the demo sellers that offer ACP checkout (the ACP run, beside the UCP one), and list what each offers
    (a number, its product id and its own price in US dollars). These are demo sellers and the payment is simulated: say so when you
    report. Then ask the person which one to buy and how many; buy only with ard_acp_buy, which asks the person to approve."""
    global _acp_found, _acp_found_no
    if not query.strip():
        raise RuntimeError("pass what the person is looking for")
    no = next(_acp_search_no)
    found = _acp().find(query, {k: v["label"] for k, v in SELLERS.items()})
    away = sorted({f.label for f in found if not _window_running({"id": f.offer.seller}, strict=True)})
    found = [f for f in found if _window_running({"id": f.offer.seller}, strict=True)]
    with _acp_lock:  # the search that started last stands, whatever order the searches finish in
        if no > _acp_found_no:
            _acp_found, _acp_found_no = list(found), no
        elif found:
            print("(a later search is the one a purchase uses)")
    if away:
        print(f"{', '.join(away)}: the seller's window is not running, so it is left out. {acp_demo.NOTE}")
    if not found:
        print(f"No demo seller's ACP catalog lists that. {acp_demo.NOTE}")
        return
    for i, f in enumerate(found, 1):
        o = f.offer
        print(f"{i}. {f.label}: {o.title} (product {o.product_id}), {feeds.dollars(o.amount_cents)} each")
    print(acp_demo.NOTE)


@_tool("maya")
def ard_acp_buy(seller: str, quantity: int = 1, product: str = "") -> None:
    """Buy ``quantity`` of a product ard_acp_find listed for ``seller`` through the seller's ACP checkout session. When that seller
    listed more than one product, pass the product id the person chose as ``product``. The person's dialog is the one approval: it shows
    the seller's checked terms, and without their yes the session is not completed and nothing is ordered. An offer is ordered once per
    search: to order again, search again. Report the lines this prints as they are; they say the sellers are demo sellers, the payment
    is simulated, and that ACP carries no signed approval."""
    global _acp_found
    key = _seller_key(seller)
    with _acp_lock:  # one purchase at a time, and none twice from one search
        _refuse_under_card_rule(acp_demo.NOTE)  # under the lock: she may have set the rule while this call waited
        mine = [f for f in _acp_found if f.offer.seller == key]
        if not mine:
            if key in SELLERS and not _window_running({"id": key}, strict=True):  # a later search leaves a closed seller out
                raise Said(f"{label(key)}'s window is not running, so nothing new was ordered. Start it, search again, then order. {acp_demo.NOTE}")
            raise Said(f"Search first, then name a seller the search listed (or search again if you already ordered this). "
                       f"Nothing new was ordered. {acp_demo.NOTE}")
        if product.strip():
            mine = [f for f in mine if f.offer.product_id == product.strip()]
            if not mine:
                raise Said(f"{label(key)} did not list product {product.strip()!r} in the last search. Nothing was ordered. {acp_demo.NOTE}")
        elif len(mine) > 1:
            raise Said(f"{label(key)} listed {len(mine)} products ({', '.join(f.offer.product_id for f in mine)}): ask the person "
                       f"which one, then pass its id as product. Nothing was ordered. {acp_demo.NOTE}")
        if not _window_running({"id": key}, strict=True):
            raise Said(f"{label(key)}'s window is not running, so nothing new was ordered. Start it, search again, then order. {acp_demo.NOTE}")
        try:
            got = _acp().buy(mine[0], quantity)
        except acp_demo.Refused as exc:
            if exc.order_unknown:  # an order may exist: this offer is not bought again from this search
                _acp_found = [f for f in _acp_found if f is not mine[0]]
            raise Said(str(exc)) from None
        _acp_found = [f for f in _acp_found if f is not mine[0]]
    print("\n".join(got.lines))


@_tool("maya", *_B_BUYER)
def ard_acp_order(seller: str) -> None:
    """Read again the order placed with ``seller`` through ard_acp_buy in this run: whether the seller has delivered it (simulated), and
    whether the session and the signed record it links still match what was bought. ACP has no API for reading an order, so this reads
    the checkout session again; a real seller sends order events instead. Report the line this prints as it is."""
    key = _seller_key(seller)
    with _acp_lock:
        try:
            lines = _acp().order_status(key)
        except acp_demo.Refused as exc:
            raise Said(str(exc)) from None
    print("\n".join(lines))


@_tool("maya", description=_PAY.format(rail="real Lightning rail: THIS MOVES REAL MONEY" if _real() else "SIMULATED rail: no money moves"))
def ard_pay(seller: str = "") -> None:
    if not seller.strip():  # a call with no seller reads as a plain line, not the framework's error (#1136)
        names = " or ".join(v["label"] for v in SELLERS.values()) if SCENARIO == "b" else "Aldermoss or Kestrelwick"  # A unchanged
        raise RuntimeError(f"Say which seller to pay, {names}. Nothing was paid.")
    asked_at = datetime.now(timezone.utc)  # her strict rule's cutoff: when she asked to buy
    s = session()
    key = _seller_key(seller)
    if SCENARIO == "b":  # the deal was agreed before the payment (ard_accept, ard_counter): pay that one
        return _pay_b(s, key)
    with _state_lock:  # the pick, its assessment and its words as of the search this call started under (#929)
        gen = _generation
        if key not in s.picked:
            # said to the person as it stands, so it names no tool (Sherlock2 on #702)
            raise RuntimeError(f"No pick of {SELLERS[key]['label']} can be paid now, so nothing was paid. Pick a seller first.")
        a, seller_key, request, picked = s.assessed[key], s.keys[key], s.ask, s.picked[key]
    _unused_assessment(s, key, a)
    _pay(s, key, gen, a, seller_key, request, picked, asked_at)


def _drop_assessment(s, key: str) -> None:
    """Forget the seller's assessment and the pick made on it. Call with ``_state_lock`` held."""
    s.assessed.pop(key, None)
    s.picked.pop(key, None)


def _assess_again(s, key: str, price_msat: int) -> None:
    """:func:`buyer.assess_again` for the Buy just pressed; unless it says GO, the earlier assessment is forgotten."""
    if getattr(s, "evidence", None) is None:  # a test's stand-in session, with no search to assess from
        return
    before = s.assessed.get(key)
    try:
        buyer.assess_again(s.maya, s.evidence.get(key), key, s.keys.get(key), price_msat, s.pack)
    except Exception as exc:  # an assessment that fails leaves no earlier GO either
        with _state_lock:
            if s.assessed.get(key) is before:  # a newer search's assessment, made while this one waited, stays
                _drop_assessment(s, key)
        if isinstance(exc, pt.Refused):
            raise Said(str(exc)) from exc
        raise


def _pay(s, key: str, gen: int, a, seller_key: str, request: str, picked: str, asked_at: datetime) -> None:
    """Pay the seller ``key``: the question, then the deal, from the search, assessment and pick the caller read."""
    name = SELLERS[key]["label"]
    shared = f"{SELLERS['alder']['label']} and {SELLERS['kestrel']['label']}"
    words = _RAIL_WORDS[0].format(shared=shared) if _real() else _RAIL_WORDS[1]
    summary = f"Pay {name} {screens.search_price(a.price_msat, limits.sealed(s.maya))} {words}."
    with s.pay_lock:
        answer: dict = {}

        def ask(q: buyer.Question) -> str:
            answer["q"] = q
            if gate_off():
                answer["how"] = "yes"
            else:
                answer["how"] = dialog_answer(q.title, q.text, q.yes, q.no)
                q.shown = answer["how"] in ("yes", "no")  # no answer or no window: nothing shows the person saw them
            if answer["how"] == "yes":  # the search, pick or assessment changed while she answered: nothing is sent or paid (#929)
                with _state_lock:  # her Don't buy or no answer sends nothing, and is recorded and told as it was
                    _still(s, gen, key, assessed=a, picked=picked)
                _assess_again(s, key, a.price_msat)
                with _state_lock:  # the wait for the checkpoint takes up to a minute: the pick is read again (#2033)
                    _still(s, gen, key, assessed=a, picked=picked)
                if q.held is not None:  # said before the payment it announces, not after it (evidencebook#1832)
                    print(screens.rules_approved(q.held.over_limit))
                    # the skill asks for the reasons after an approval too, and without these lines the agent left them
                    # out (#591); what to do with them is ard_pay's description, never a line of the result (#1146)
                    print("\n".join([HELD_REASONS] + screens.reason_lines(q.held.reasons)))
            return answer["how"]
        with _state_lock:  # waiting for the lock above may have taken as long as another payment's dialog: the pick must
            _still(s, gen)
            if s.picked.get(key) is not picked or s.assessed.get(key) is not a:  # what _still checks, said as a pick gone
                raise RuntimeError(f"No pick of {name} can be paid now, so nothing was paid. Pick a seller first.")
        _unused_assessment(s, key, a)  # another payment, waited for above, may have used it (evidencebook#2589)
        if limits.card_rule(s.maya):
            _fresh_card(s, key, seller_key, asked_at)
        made = buyer.open_and_pay(s.home, s.maya, key, seller_key, a, s.adjudicator.named(), s.rail, summary, ask,
                                  print, simulated=not _real(), said=lambda w: dialog_text(w) + typed_note(), rail_words=words,
                                  request=request, picked=picked)
        held = getattr(answer.get("q"), "held", None)
        if made is None:
            how = answer.get("how", NOT_SHOWN)
            if held is not None:  # the hold's own sentence first for Maya to read (#412); the reasons follow once, in declined_next (#1081)
                cls = Declined if how in (NO, NO_ANSWER) else Said  # her answer, or none: no status word; not shown: a failure
                job = getattr(_call, "job", None)
                if how == NO_ANSWER and job is not None and job.unanswered:  # ard_confirm says this if she answered late
                    job.late = (job.buf.getvalue(), HELD_LATE + declined_next(name, held.reasons, usable_other(s, key)))
                raise cls(screens.HELD_NOT_APPROVED + f" {not_yes(how, HELD_NOT_YES)}, so nothing was sent to {screens.stop(name)}"
                           + declined_next(name, held.reasons, usable_other(s, key)))
            raise Said(f"{not_yes(how, NOT_YES)}, so the order was not placed: nothing was sent to the seller." + declined_next(name, other=usable_other(s, key)))
        deal, payment = made
        s.deals.append(deal)
        who = ("the simulated rail paid it (no money moved)" if not _real() else "your wallet paid it")
        print(screens.paid_line(payment.invoice_msat, payment.fee_msat, payment.status, _real(), who=f"; {who}", limits=limits.sealed(s.maya)))
        print(f"waiting for {name}'s delivery")
        try:  # still under the lock: Maya's agent does not take this delivery while the payment tool waits for it
            observed = buyer.await_delivery(s.home, s.maya, deal)
        except pt.Refused as exc:
            print(f"{exc}.")
            return
    shipped = buyer.shipped(observed)
    print(screens.delivered_line(name, shipped))
    print(buyer.after_delivery(key, shipped, link.hosted(deal.me, deal.seller)))


#: How the receipt dialog ended other than Received, in Maya's terms (Sherlock2 on #304: "presenter" is our word).
RECEIVED_NOT_YES = {NO: "You chose Cancel", NO_ANSWER: "You didn't answer in time",
                    NOT_SHOWN: "the dialog could not be shown"}


@_tool("maya")
def ard_confirm_received(seller: str, deal: str = "") -> None:
    """Ask Maya, in a dialog in this window, whether she received what she paid for in her deal with
    ``seller``; only her yes seals her statement that she did and sends it to the seller. Call only when Maya says she
    received the delivery, never on your own after a payment or a delivery. If it ends in an error that nothing was sent,
    do not retry on your own: tell Maya, and ask her before calling it again. You cannot answer the dialog. If the step hands you a question to show, show it word for word, end your turn, and call ard_confirm after the person replies. With
    more than one deal with that seller still to confirm, pass ``deal`` (the deal id, or its first characters).

    It can wait up to a minute for the next scheduled checkpoint: tell the person so before you call it."""
    s = session()
    key = _seller_key(seller)
    name = SELLERS[key]["label"]
    mine = [d for d in s.deals if d.seller == key]
    if not mine:
        raise RuntimeError(f"You have no deal with {name} in this run")
    if deal:  # the deal she named, among all her deals with this seller
        found = [d for d in mine if d.deal_id.removeprefix("deal-").startswith(deal.removeprefix("deal-"))]
        if len(found) != 1:
            raise RuntimeError(f"{'no' if not found else 'more than one'} deal with {name} matches {deal!r}: your deals "
                               "with it are " + ", ".join(d.deal_id[5:13] for d in mine))
        target = found[0]
    else:  # the one still to confirm; with none, her latest
        open_ = buyer.to_confirm(s.maya, mine)
        if len(open_) > 1:
            raise RuntimeError(f"You have {len(open_)} deals with {name} still to confirm (" +
                               ", ".join(d.deal_id[5:13] for d in open_) + "): ask which one, then pass it as deal")
        target = open_[0] if open_ else mine[-1]
    if buyer.received_said(s.maya, target):
        print(f"You already said you received it: {name} has your statement for deal {target.deal_id[5:13]}.")
        _deal_state(s.maya, target.deal_id)
        return
    if buyer.disputed(s.maya, target):
        raise RuntimeError(f"You disputed your delivery from {name} (deal {target.deal_id[5:13]}): your dispute stands, "
                           "and nothing was sent")
    with s.pay_lock:  # not while the payment tool or Maya's agent takes the same delivery
        observed = buyer.take_delivery(s.home, s.maya, target)
    if observed is None:
        raise RuntimeError(f"{name} has not delivered yet, so there is nothing to confirm")
    text = (f"Did you receive what you paid for from {name}? Its delivery record says {buyer.shipped(observed)} were "
            f"shipped. Choosing Received sends {name} your statement that you received it.")
    how = "yes" if gate_off() else dialog_answer("Confirm what you received", text, "Received")
    if how != "yes":
        raise RuntimeError(f"{not_yes(how, RECEIVED_NOT_YES)}, so nothing was sent in your name.")
    with s.pay_lock:
        buyer.close_received(s.home, s.maya, target)
    print(f"Your statement sent to {name}: you received what you paid for.")
    _deal_state(s.maya, target.deal_id)


def _deal_state(p: pt.Party, deal_id: str) -> None:
    """The deal's rows as her receipt says them now, so the deal's state is the receipt's, never the agent's own word
    ("complete" for a deal still open to dispute, evidencebook-skills#457). A report rests on a checkpoint and her
    statement was sealed after the last one, so a checkpoint is taken first (as the card page does); a report still
    unread says why."""
    import receipt

    try:
        p.wait_checkpoint(pt.STAMP_WAIT_S, witness=False)
    except pt.Refused as exc:
        p.log(f"stamp for the deal's state after her statement: {exc!r}")
    try:
        rep = p.report(deal_id)
    except pt.Refused as exc:
        p.log(f"report of {deal_id} after her statement: {exc!r}")
        print(f"Your receipt for deal {deal_id[5:13]} could not be read, so its state is not shown here: "
              f"{receipt.unreadable(exc, receipt.whose(receipt.YOU))}.")
        return
    guest = _guest(deal_id)
    try:
        shown = receipt.shown_rows(p, deal_id)
    except (pt.Refused, receipt.ReceiptError) as exc:
        p.log(f"the receipt's rows of {deal_id} after her statement: {exc!r}")
        print(f"Your receipt for deal {deal_id[5:13]} could not be read, so its state is not shown here: "
              f"{receipt.unreadable(exc, receipt.whose(receipt.YOU))}.")
        return
    lines = receipt.row_lines(rep.get("report", rep), shown, record=flow.delivery_record(p, deal_id), real=_real(), guest=guest)
    print(f"Your receipt for deal {deal_id[5:13]} now says:")
    for line in lines:
        print(f"{line[:1].upper()}{line[1:]}.")
    if guest:
        print(wording.HOSTED_CANNOT_DISPUTE)


def _guest(deal_id: str) -> bool:
    """Whether this is Maya's deal with a hosted seller, whose guest run takes no dispute (evidencebook-skills#990)."""
    return ROLE == BUYER and any(d.deal_id == deal_id and link.hosted(BUYER, d.seller) for d in session().deals)


@_tool("maya")
def ard_countersign(seller: str, deal: str = "") -> None:
    """Have the demo's countersigner countersign Maya's own records of her latest deal with ``seller`` (the countersign
    upgrade, after a deal is done). Call only when Maya asks for it, never on your own. It sends the countersigner her
    own records as digests with their seal times, and her own payments' amounts, fees, references and status (never a
    payment's secret, never the seller's records), and nothing to the seller. With more than one deal with that
    seller, pass ``deal`` (the deal id, or its first characters)."""
    import countersigner as cs
    import receipt

    s = session()
    key = _seller_key(seller)
    name = SELLERS[key]["label"]
    mine = [d for d in s.deals if d.seller == key]
    if not mine:
        raise RuntimeError(f"You have no deal with {name} in this run")
    if deal:
        found = [d for d in mine if d.deal_id.removeprefix("deal-").startswith(deal.removeprefix("deal-"))]
        if len(found) != 1:
            raise RuntimeError(f"{'no' if not found else 'more than one'} deal with {name} matches {deal!r}: your deals "
                               "with it are " + ", ".join(d.deal_id[5:13] for d in mine))
        target = found[0]
    else:
        target = mine[-1]
    try:
        service = cs.env(Path(os.environ.get("ARD_COUNTERSIGN_DIR") or cs.default_dir(s.home)))
    except cs.CountersignerError as exc:
        raise RuntimeError(str(exc)) from None
    with s.pay_lock:  # not while another of Maya's steps writes her book
        stamp = s.maya.countersign(target.deal_id, service)
    print(f"Your deal {target.deal_id[5:13]} with {name}: " + receipt.countersign_line(stamp, receipt.YOU))


#: One ard_confirm collects a step's outcome at a time.
_collect = threading.Lock()
#: How long ard_confirm waits for the person's reply to reach Goose's record before it says there is none yet.
CONFIRM_WAIT_S = 6


@_tool("maya", *_B_SELLERS)
def ard_confirm() -> None:
    """Only after you showed the person a question a step asked them to answer by typing in this chat, word for word,
    and they replied: the outcome of that step. Their reply is read from this chat's own record, never from you, so
    never call this to answer it yourself. It says when no reply has come yet."""
    if not _collect.acquire(timeout=CONFIRM_WAIT_S):
        raise RuntimeError("another ard_confirm is collecting that step's outcome")
    try:
        if not _waiting:
            raise RuntimeError("no step is waiting for a typed reply")
        job = _waiting[0]
        shown = job.shown
        if not job.wait_event(CONFIRM_WAIT_S):
            print("No reply from the person yet. Show them the question exactly as the step gave it, then end your "
                  "turn.")
            return
        out = _until_paused_or_done(job)
        if job.done.is_set() and job.failure is not None:  # the collected step was refused: this call answers with its object
            _call.job.failure = job.failure
        if job.done.is_set() and job.late and answered_late(job.unanswered):
            before, outcome = job.late
            out = f"{before[shown:]}\n{outcome}".strip()
        print(out)
    finally:
        _collect.release()


#: How the dispute dialog ended other than Dispute, in Maya's terms (as RECEIVED_NOT_YES).
DISPUTE_NOT_YES = {NO: "You chose Cancel", NO_ANSWER: "You didn't answer in time",
                   NOT_SHOWN: "the dialog could not be shown"}


@_tool("maya")
def ard_dispute(seller: str, deal: str = "") -> None:
    """Dispute the delivery of Maya's deal with ``seller``, only after her yes in a dialog in this window
    (evidencebook-skills#333): her signed statement that it was not met, and a dispute, sent to the seller and to the
    adjudicator the agreement names, which then asks each side for its books. It moves no money. Call only when Maya
    says the delivery was short or did not come. This call blocks, for up to 5 minutes, until she answers Dispute or
    Cancel (with Claude Code ACP it returns the question to show instead): do not call it again while it waits; you
    cannot answer the dialog. If the step hands you a question to show, show it word for word, end your turn, and call ard_confirm after the person replies. With more than one deal with that
    seller, pass ``deal`` (the deal id, or its first characters). If it ends in an error that nothing was sent, do not
    retry on your own: tell Maya, and ask her before calling it again."""
    s = session()
    key = _seller_key(seller)
    name = SELLERS[key]["label"]
    if link.hosted(s.maya.name, key):  # before any dialog: a hosted seller takes no dispute, so there is nothing to ask
        raise RuntimeError(screens.HOSTED_NO_DISPUTE)
    # only deals the seller agreed: an offer withdrawn unanswered (buyer.open_deal) is no deal to dispute. Not "paid":
    # a payment can move money and still fail to reach the seller's records
    mine = buyer.agreed_deals(s.maya, [d for d in s.deals if d.seller == key])
    if not mine:
        raise RuntimeError(f"You have no deal with {name} that {name} agreed to in this run, so there is nothing to dispute")
    if deal:
        found = [d for d in mine if d.deal_id.removeprefix("deal-").startswith(deal.removeprefix("deal-"))]
        if len(found) != 1:
            raise RuntimeError(f"{'no' if not found else 'more than one'} deal with {name} matches {deal!r}: your deals "
                               "with it are " + ", ".join(d.deal_id[5:13] for d in mine))
        target = found[0]
    elif len(mine) > 1:  # never a guess between two orders that look the same in the dialog
        raise RuntimeError(f"You have {len(mine)} deals with {name} (" + ", ".join(d.deal_id[5:13] for d in mine) +
                           "): ask which one, then pass it as deal")
    else:
        target = mine[0]
    if buyer.disputed(s.maya, target):
        print(f"You already disputed this delivery: {name} and the adjudicator have it (deal {target.deal_id[5:13]}).")
        return
    if buyer.received_said(s.maya, target):
        raise RuntimeError(f"You already said you received what you paid for from {name} (deal "
                           f"{target.deal_id[5:13]}): nothing was sent")
    with s.pay_lock:  # not while the payment tool or Maya's agent takes the same delivery
        observed = buyer.take_delivery(s.home, s.maya, target)
    record = (f"Its delivery record says {buyer.shipped(observed)} were shipped." if observed is not None
              else f"{name} has sent no delivery record yet.")
    which = f" (deal {target.deal_id[5:13]})" if len([d for d in s.deals if d.seller == key]) > 1 else ""
    text = (f"Dispute your delivery from {name}{which}? {record} Choosing Dispute sends {name} and the adjudicator your signed "
            "statement that the delivery was not met. It moves no money.")
    how = "yes" if gate_off() else dialog_answer("Dispute this delivery", text, "Dispute")
    if how != "yes":
        raise RuntimeError(f"{not_yes(how, DISPUTE_NOT_YES)}, so nothing was sent in your name.")
    buyer.dispute(s.home, s.maya, target)
    print(screens.DISPUTE_RAISED.format(seller=name))
    with s.pay_lock:  # read again: a delivery record can arrive while the dialog waits (Codex on #464)
        observed = buyer.take_delivery(s.home, s.maya, target)
    print(screens.dispute_stated(name, buyer.shipped(observed) if observed is not None else None))


# -- scenario B: asking a seller for its offer, countering, agreeing (evidencebook#1818) --------------------------------

#: Each seller's negotiation in this window: its thread id and the seller offer that stands now.
_b_offers: dict[str, tuple[str, "buyer_b.Answer"]] = {}
#: What a counter may ask for, in the words a person reads.
_B_TERM_WORDS = seller_b.TERM_WORDS


def _b_terms(terms: dict) -> str:
    return seller_b.terms_words(terms)


def _b_answer_lines(key: str, a: "buyer_b.Answer", unsigned: bool = False) -> None:
    """The seller's answer as the buyer reads it: the terms, and what the seller said it relied on."""
    name = SELLERS[key]["label"]
    if a.kind == "offer":
        print(f"{name} offers: {_b_terms(a.terms)}.")
    elif a.kind == "agree":
        print(f"{name} agreed: {_b_terms(a.terms)}." + ("" if unsigned else " Both sides signed the agreement."))
    elif a.kind == "decline":
        print(f"{name} declined your counter, signed. Its offer still stands: {_b_terms((a.stands or {}).get('terms', {}))}.")
    elif a.kind == "held":
        print(f"{name} is asking its owner about your counter. Ask for its answer again in a minute.")
    if a.why.get("rows"):
        print(f"It read {a.why['rows']}.")
    if a.why.get("cites"):
        print(f"Under its owner's sealed terms file {a.why['cites'][:12]}.")
    if a.why.get("rule"):  # the used-returns rule, with the card row behind it (design note §3.3 step 3a, Returns)
        print(a.why["rule"])
    if a.why.get("standing") and a.kind == "agree":  # why the standing approval covers this buyer (Sherlock2, Buzz ec7aa63c)
        print(f"It agreed on your record: {a.why['standing']}.")
    if said := wording.taken_in_only(a.why.get("rows", ""), a.why.get("standing", "") if a.kind == "agree" else ""):
        print(said.strip())  # once for the block: the seller's card rows and record count lost disputes (#3792)
    # a decline by the seller's pack says only seller_b.DECLINED, which the line above the offer already says
    if a.why.get("reason") not in (None, "", seller_b.DECLINED) and a.kind == "decline":
        print(f"Why: {seller_b.reason_words(a.why['reason'])}.")


#: The open negotiations, kept in the buyer's folder so a reopened window carries them on (evidencebook#3967).
_B_KEPT = "open-negotiations.json"
_b_keep_lock = threading.Lock()  # one writer: tools run on their own threads
#: The sellers whose agreed deal a payment was approved for: no longer open, so never brought back to be paid again.
_b_paying: set[str] = set()
#: The negotiations taken back from the file and not yet assessed in this window, each with the person's ask it was under.
_b_restored: dict[str, str] = {}
#: Each seller's latest answer of any kind (a decline too), for when the person asks what it answered.
_b_last: dict[str, "buyer_b.Answer"] = {}


def _b_keep(s) -> bool:
    """Write every open negotiation as it stands. A failure to write never hides the answer just read: it is said beside it.
    False when it could not be written: the file then still holds what it held before."""
    if getattr(s.maya, "dir", None) is None:  # a test's stand-in session, with no folder to write in
        return True
    with _b_keep_lock:
        doc = {key: {"thread": thread, "answer": asdict(a), "held": asdict(_b_held[key]) if key in _b_held else None,
                     "unconfirmed": key in _b_unconfirmed, "asked": dict(_b_asked.get(key, {})), "words": _b_words.get(key, ""),
                     "product": _b_product(key), "last": asdict(_b_last[key]) if key in _b_last else None} for key, (thread, a) in list(_b_offers.items()) if key not in _b_paying}
        try:
            path = s.maya.dir / _B_KEPT
            new = path.with_suffix(".new")
            new.touch(mode=0o600)
            new.write_text(json.dumps(doc))
            os.replace(new, path)
        except OSError as exc:
            _log(f"keeping the open negotiations: {exc!r}")
            print("Note: this negotiation could not be saved, so closing this window would lose it.")
            return False
        return True


def _b_restore(maya: pt.Party) -> None:
    """Take back the negotiations a closed window left open (:func:`_b_keep`). A file that cannot be read restores nothing."""
    try:
        doc = json.loads((maya.dir / _B_KEPT).read_text())
        kept = [(key, n["thread"], buyer_b.Answer(**n["answer"]), buyer_b.Answer(**n["held"]) if n["held"] else None,
                 n["unconfirmed"], dict(n["asked"]), n["words"], n["product"], buyer_b.Answer(**n["last"]) if n.get("last") else None) for key, n in doc.items() if key in SELLERS]
    except FileNotFoundError:
        return
    except (OSError, ValueError, KeyError, TypeError, AttributeError) as exc:
        _log(f"reading the open negotiations: {exc!r}")
        return
    for key, thread, answer, held, unconfirmed, asked, words, product, last in kept:
        _b_offers[key], _b_products[key], _b_restored[key] = (thread, answer), product, words
        _b_asked[key], _b_words[key] = asked, words
        if last:
            _b_last[key] = last
        if held:
            _b_held[key] = held
        if unconfirmed:
            _b_unconfirmed.add(key)


def _b_resume(s, key: str) -> None:
    """A reopened window has its negotiations back but not its search, the seller's card or its assessment: they are lost
    with the window's memory only, so they are made again here, under the ask the negotiation was under, with nothing for
    the person to say. A search or an assessment made in this window since it was opened is kept as it is."""
    ask = _b_restored.get(key)  # kept until a new ask: a later search clears this assessment, and it is made again
    if ask is None:
        return
    with _search_run:
        if not any(e["id"] == key for e in s.entries):
            seen = finder.find(_home(), s.maya)
            buyer.record_search(s.maya, seen.registry, stage.QUERY, seen.entries)
            seen.keep()
            _commit_search(s, [e for e in seen.entries if _window_running(e)], ask, seen.use)
    with _state_lock:  # the seller's entry and card, the search they are from and that search's routes, read together
        before = s.evidence.get(key)
        gen, routes = _generation, link.links.get(getattr(s.maya, "name", BUYER))
        entry = next((e for e in s.entries if e["id"] == key), None)
    if entry is None:  # quitting the app closes the sellers' windows too, and a closed seller cannot answer
        raise RuntimeError(f"{SELLERS[key]['label']}'s window is not running, so nothing was sent or paid. Start it, then "
                           "ask again.")
    if s.assessed.get(key) is None:
        ev = buyer.gather(s.home, s.maya, entry, buyer.agreed_deals(s.maya, s.deals), **({"routes": routes} if routes else {}))
        s.pack = s.pack or packs.starting()
        a = buyer.assess(s.maya, ev, entry["commitment"]["key_id"], entry["offer"]["price_msat"], s.pack) if ev.card else None
        with _state_lock:
            _still(s, gen, key, evidence=before, assessed=None)  # not over a card or assessment made meanwhile
            s.evidence[key] = ev
            if a is not None:
                s.assessed[key] = a
        if a is None:  # no card to assess from: nothing for the person to do but the same step again, which tries again
            raise RuntimeError(f"I could not check {SELLERS[key]['label']}'s History card just now, so nothing was sent "
                               "or paid. Try that again.")


def _b_found(s, key: str) -> None:
    """Before a step that needs the seller's key: what a reopened window lost is made again (:func:`_b_resume`)."""
    _b_resume(s, key)
    if key not in getattr(s, "keys", {key: ""}):  # (a test's stand-in session has no search)
        raise RuntimeError(screens.REOPENED)


def _b_negotiation(key: str) -> tuple[str, "buyer_b.Answer"]:
    if key not in _b_offers:
        raise RuntimeError(f"No offer from {SELLERS[key]['label']} yet. Ask it for its offer first. Nothing was sent.")
    return _b_offers[key]


def _b_opening(s, key: str, price_msat: int, confirming: bool = False) -> "buyer_b.Opening":
    """What Becket's agreement at ``price_msat`` seals: the assessment of that amount, never of another (the listing
    assessed is not always the item agreed: Codex on #1920), which must be GO; the person's words for this ask; what
    they asked for."""
    deal_id = _b_negotiation(key)[1].deal_id
    a = s.assessed.get(key)
    if a is None:
        raise RuntimeError(f"{SELLERS[key]['label']} is not assessed yet. Assess it first. Nothing was sent.")
    kept = s.maya.admitted.get(deal_id)  # a retry of this deal: what was sealed for it, never decided again
    if kept is None and a.price_msat != price_msat:
        try:
            a = buyer.assess(s.maya, s.evidence[key], s.keys[key], price_msat, s.pack)
        except Exception:  # an assessment that fails leaves no earlier GO (#2819)
            with _state_lock:
                _drop_assessment(s, key)
            raise
    if kept is None and a.verdict != "GO":  # Sherlock2 on #1920 (Buzz fbfa0a47): a seller that already agreed is said to have
        if confirming:
            raise Said(f"{SELLERS[key]['label']} agreed to your counter, but the assessment rules do not say Good to buy at "
                       f"{screens.msat(price_msat)}. You have not agreed, and nothing was paid.")
        raise Said(f"The assessment rules do not say Good to buy for {SELLERS[key]['label']} at "
                   f"{screens.msat(price_msat)}, so nothing was agreed.")
    if kept is None:
        _unused_assessment(s, key, a, deal_id, agreed=confirming)
    item = seller_b.catalog()[key][_b_product(key)]["title"]  # the item the person asked about (ard_ask_offer)
    asked = {"item": item, "conditions": {k: str(v) for k, v in _b_asked.get(key, {}).items() if k != "price_msat"}}
    return buyer_b.Opening(kept or a.decision, _b_words.get(key) or s.ask, SELLERS[key]["label"], s.rail.SEALED,
                           buyer.payee(BUYER, key), asked)


def _unused_assessment(s, key: str, a, deal_id: str = "", agreed: bool = False) -> None:
    """Refuse, before anything is sealed or sent, an assessment whose decision another deal already used
    (evidencebook#2589). ``agreed``: the seller has already agreed to the buyer's counter. Sherlock's words (buzz e1824edb)."""
    if not getattr(s.maya, "admitted", None) or not s.maya.used_elsewhere(a.decision, deal_id):
        return  # nothing admitted yet in this window, or this decision admitted no other deal
    name = SELLERS[key]["label"]
    if agreed:
        raise Said(f"{name} agreed to your counter, but I already used my assessment of it for an earlier purchase. You have "
                   "not agreed, and nothing was paid. Ask me to assess the sellers again.")
    raise Said(f"I already used my assessment of {name} for an earlier purchase, so nothing was sent and nothing was paid. "
               "Ask me to assess the sellers again.")


#: The terms the person asked to change with each seller, from their own counters (ard_counter): sealed as theirs.
_b_asked: dict[str, dict[str, int]] = {}
#: The person's own words for each seller's ask, when they asked about another item than their search's (ard_ask_offer).
_b_words: dict[str, str] = {}


@_tool(*_B_BUYER)
def ard_ask_offer(seller: str, product: str = "", said: str = "") -> None:
    """Ask ``seller`` for its offer on ``product`` (its listed product when empty; Marlowick also lists
    ``laptop-x1-used``). When Becket asks for another item than his search's, pass his words that asked for it as
    ``said``, word for word ("Ask it for its offer on the used laptop."): a deal on it seals those words as his, not his
    search's. Becket's shared History card goes with it, and his signed yes that the listed price is within the
    per-order limit he set, when it is. Prints the seller's offer, the card rows it read and the terms file it cites.

    It can wait up to a minute for the next scheduled checkpoint: tell the person so before you call it."""
    s = session()
    key = _seller_key(seller)
    if key not in s.keys:
        raise RuntimeError("Find sellers first. Nothing was sent.")
    product = product.strip() or SELLERS[key]["product"]
    if product != SELLERS[key]["product"] and not said.strip():  # the search's words are about another item (Codex on #1920)
        raise RuntimeError("Pass the person's words that asked for this item as said. Nothing was sent.")
    listed = seller_b.listed(key, product)
    with _state_lock:  # one search's ask and key, read before the wait: a search made meanwhile is another negotiation's
        ask, seller_key = getattr(s, "ask", ""), s.keys.get(key)
    if seller_key is None:
        raise RuntimeError("Find sellers first. Nothing was sent.")
    thread, a = buyer_b.ask_offer(s.home, s.maya, key, seller_key, product, listed["price_msat"])
    _b_offers[key], _b_products[key] = (thread, a), product
    _b_held.pop(key, None)
    _b_asked[key] = {}  # a new negotiation: only what the person asks in it
    _b_words[key] = said.strip() or ask  # this negotiation's own ask, whatever is searched next
    _b_unconfirmed.discard(key)
    _b_paying.discard(key)
    _b_restored.pop(key, None)
    _b_last[key] = a
    _b_keep(s)
    _b_answer_lines(key, a)


@_dollar_tool({"price_msat": "price_usd"}, *_B_BUYER, what="a price")
def ard_counter(seller: str, price_msat: int | None = None, delivery_days: int | None = None,
                warranty_days: int | None = None, battery_min_pct: int | None = None, return_days: int | None = None) -> None:
    """Counter ``seller``'s offer with only the terms the person asked to change (each left out stays as offered).
    Nothing else goes: never the person's words, reasons, budget, deadline or limits. Sends nothing when the new price
    is outside the per-order limit. Prints the seller's answer: agreed, its own counter, a signed decline with the offer
    that still stands, or that it is asking its owner."""
    s = session()
    key = _seller_key(seller)
    thread, offer = _b_negotiation(key)
    change = {k: v for k, v in (("price_msat", price_msat), ("delivery_days", delivery_days),
                                ("warranty_days", warranty_days), ("battery_min_pct", battery_min_pct),
                                ("return_days", return_days)) if v is not None}
    if not change:
        raise RuntimeError("Say which term to change. Nothing was sent.")
    if key in _b_held:  # one answer at a time (Codex on #1920)
        raise RuntimeError(f"{SELLERS[key]['label']} is still asking its owner about your counter. Check for its answer first. "
                           "Nothing was sent.")
    _b_resume(s, key)
    a = s.assessed.get(key)
    if a is None:
        raise RuntimeError(f"{SELLERS[key]['label']} is not assessed yet. Assess it first. Nothing was sent.")
    _unused_assessment(s, key, a, offer.deal_id)
    try:
        _, answer = buyer_b.counter(s.home, s.maya, key, s.keys[key], thread, offer, change, a.pack_digest)
    except buyer_b.NotCovered as exc:
        raise Said(str(exc)) from None
    _b_asked.setdefault(key, {}).update(change)  # only what was sent is kept as asked
    _b_after(s, key, thread, offer, answer)


def _b_after(s, key: str, thread: str, offer: "buyer_b.Answer", answer: "buyer_b.Answer") -> None:
    try:
        _b_take(s, key, thread, offer, answer)
    finally:
        _b_keep(s)  # also when the confirm is refused: the seller's agreement is kept for later


def _b_take(s, key: str, thread: str, offer: "buyer_b.Answer", answer: "buyer_b.Answer") -> None:
    _b_last[key] = answer
    if answer.kind == "agree" and answer.mine:
        # the seller's agreement is kept before Becket confirms it, so a confirm his limits or the rules refuse now can be
        # made later, with ard_accept, once they allow it (Sherlock2 on #1920, Buzz fbfa0a47); nothing pays it until then
        _b_offers[key] = (thread, answer)
        _b_unconfirmed.add(key)
        if getattr(s, "assessed", {}).get(key) is None:  # a reopened window has no assessment yet: the answer is still shown
            _b_answer_lines(key, answer, unsigned=True)
            print("You have not agreed yet. Ask me to find the sellers again, show their History cards and assess them, "
                  "then accept.")
            return
        try:
            buyer_b.confirm(s.home, s.maya, key, answer, _b_opening(s, key, answer.terms["price_msat"], confirming=True))
        except buyer_b.NotCovered as exc:
            raise Said(str(exc)) from None
        _b_unconfirmed.discard(key)
    if answer.kind in ("offer", "agree"):
        _b_offers[key] = (thread, answer)
    elif answer.kind == "held":
        _b_held[key] = answer
    _b_answer_lines(key, answer)


#: A counter a seller holds while its owner is asked: the buyer asks again for the answer.
_b_held: dict[str, "buyer_b.Answer"] = {}
#: The sellers whose agreement to Becket's counter he has not confirmed yet (refused by his limits or the rules then).
_b_unconfirmed: set[str] = set()


@_tool(*_B_BUYER)
def ard_counter_answer(seller: str) -> None:
    """What ``seller`` answered: call this when the person asks. The answer to a counter it is asking its owner about, else
    its latest answer as it stands. Prints it as ard_counter does."""
    s = session()
    key = _seller_key(seller)
    thread, offer = _b_negotiation(key)
    held = _b_held.get(key)
    if held is None:  # nothing is waiting: what it last answered is still its answer (also after the window is reopened)
        return _b_answer_lines(key, _b_last.get(key, offer), unsigned=key in _b_unconfirmed)
    _b_resume(s, key)  # before the answer is read: an agreement is confirmed under an assessment
    answer = buyer_b.answer_to(s.home, s.maya, key, held.under, held.mine, seconds=30)
    if answer.kind != "held":
        _b_held.pop(key, None)
    _b_after(s, key, thread, offer, answer)


@_tool(*_B_BUYER)
def ard_accept(seller: str) -> None:
    """Agree to ``seller``'s offer as it stands, with Becket's signed yes for its price: Becket agrees first, then the
    seller. Nothing is paid; ard_pay pays the agreed deal on the person's yes."""
    s = session()
    key = _seller_key(seller)
    thread, offer = _b_negotiation(key)
    _b_resume(s, key)
    if key in _b_unconfirmed:  # the seller agreed to his counter and he has not: confirmed now, if his limits allow
        return _b_after(s, key, thread, offer, offer)
    if offer.kind != "offer":
        raise RuntimeError(f"The deal with {SELLERS[key]['label']} is already agreed. Pay it with ard_pay.")
    if key in _b_held:  # one answer at a time: the seller's owner may still agree to the counter (Codex on #1920)
        raise RuntimeError(f"{SELLERS[key]['label']} is still asking its owner about your counter. Check for its answer first. "
                           "Nothing was agreed.")
    _b_found(s, key)
    try:
        answer = buyer_b.accept(s.home, s.maya, key, s.keys[key], thread, offer,
                                _b_opening(s, key, offer.terms["price_msat"]))
    except buyer_b.NotCovered as exc:
        raise Said(str(exc)) from None
    _b_after(s, key, thread, offer, answer)


def _count_order(s, deal_id: str, cents: int) -> None:
    """Note an order against the 7-day limit. A failure to note it never hides the order's own outcome: it is said beside it."""
    try:
        with s.pay_lock:
            az.note_paid(s.maya, deal_id, cents)
    except Exception as exc:  # noqa: BLE001 - the order is placed or uncertain whatever the book says
        print(f"Note: this order could not be counted against your 7-day limit ({exc}). Check your limit before ordering again.")


def _open_deal(s, deal: "buyer.Deal", key: str, product: str) -> None:
    """The placed order is the agreed deal's payment: this window holds the deal as paid, so the warranty claim and the return
    (evidencebook#2142) find it as they do after ``_pay_b``. The claim and return rest on the agreement, not on a payer leg.
    A failure to note it never hides the order's own outcome (as :func:`_count_order`): it is said beside it."""
    try:  # the book first: a deal held only in memory would break the ruling's lookup of its seller (buyer.seller_of)
        s.maya.note(buyer.DEAL_OPENED, {"deal_id": deal.deal_id, "seller": deal.seller_key, "seller_name": key,
                                        "price_msat": deal.price_msat, "offer": "", "rail": deal.rail, "me": BUYER,
                                        "product": product})
    except Exception as exc:  # noqa: BLE001 - the order is placed whatever the book says
        print(f"Note: this order could not be saved ({exc}), so a warranty claim or return on it is not available. Contact the seller directly.")
        return
    s.deals.append(deal)


def _pay_b_ucp(s, key: str, name: str, agreed: "buyer_b.Answer", product: str | None = None) -> None:
    """Scenario B's order on the dollar run (evidencebook#2030): the seller's single-use code carries the agreed price to its UCP
    checkout, and the order is placed only at exactly that total. The person's dialog is the approval, as ``ard_ucp_buy``'s."""
    if not agreed.code:
        raise RuntimeError(f"{name} sent no code for the agreed price, so nothing was ordered. Ask {name} for its offer again.")
    if not _window_running({"id": key}, strict=True):
        raise Said(f"{name}'s window is not running, so nothing was ordered. Start it, then order. {ucp_demo.NOTE}")
    product = product or _b_product(key)  # read with the agreement (_pay_b): a later ask about another item must not change this deal's
    deal = buyer_b.agreed_deal(key, s.keys[key], agreed, s.rail.SEALED, BUYER)  # read before the order: a failure here orders nothing
    deal.product = product
    with _ucp_lock:
        # the code may be spent: refuse before asking them to approve (#2448). Read under the lock, so a second call waits
        # for the first's outcome; an order that may exist, or one this window could not save, counts too
        spent = vars(s).setdefault("spent_codes", set())
        if agreed.deal_id in spent or any(d.deal_id == agreed.deal_id for d in s.deals):
            raise Said(f"{ucp_shopper.CODE_WORDS['discount_code_used'].format(seller=name)} {ucp_demo.NOTE}")
        _b_paying.add(key)  # before the order: a window closed mid-order must not offer to order again
        if not _b_keep(s):
            _b_paying.discard(key)
            raise Said(f"This could not be saved, so nothing was ordered from {name}. Try the payment again.")
        try:
            got = _ucp().buy_agreed(key, name, product, agreed.terms["price_msat"], agreed.code, agreed.deal_id,
                                    seller_b.terms_words({k: v for k, v in agreed.terms.items() if k != "price_msat"}))
        except ucp_demo.Refused as exc:
            if exc.order_unknown:  # an order may exist: the limit counts the agreed amount, as it would for a placed order
                spent.add(agreed.deal_id)
                _count_order(s, agreed.deal_id, agreed.terms["price_msat"])
            else:  # nothing was ordered: the negotiation is still open
                _b_paying.discard(key)
                _b_keep(s)
            raise Said(str(exc)) from None
        spent.add(agreed.deal_id)
        _count_order(s, agreed.deal_id, got.purchase.total_cents)  # the 7-day limit counts this order (the claim and return follow)
        deal.price_msat = got.purchase.total_cents  # cents on the dollar run
        _on_rail(s, key, got)
        _open_deal(s, deal, key, product)
        if hasattr(s.maya, "ordered"):  # a return is of this item
            s.maya.ordered(deal.deal_id, seller_b.catalog()[key][product or _b_product(key)]["title"])
    print("\n".join(got.lines))


def _pay_b(s, key: str) -> None:
    """Scenario B's payment: the agreed deal's, on its own item and price, on the person's yes."""
    thread, agreed = _b_negotiation(key)
    product = _b_product(key)  # read with the agreement it belongs to, before any wait: a later ask about another item must not change it
    if agreed.kind != "agree" or key in _b_unconfirmed:
        raise RuntimeError(f"No deal with {SELLERS[key]['label']} is agreed yet. Nothing was paid.")
    # both sides hold the agreement before the payment (buy-with-evidence step 5a): Becket's own agreement to the
    # seller's agreement on his counter may still wait in his queue (Codex on #1920)
    if agreed.mine and link.still_queued(s.home, BUYER, key, agreed.deal_id, seller_b.AGREE):
        raise RuntimeError(f"{SELLERS[key]['label']} does not have your agreement yet, so nothing was paid. "
                           "Try the payment again in a moment.")
    name = SELLERS[key]["label"]
    _b_found(s, key)
    if os.environ.get("ARD_RAIL") == "ucp":  # the dollar run: the agreed price is ordered through the seller's UCP checkout
        return _pay_b_ucp(s, key, name, agreed, product)
    item = seller_b.catalog()[key][product]["title"]  # the agreed offer's item, by the product asked about
    words = _RAIL_WORDS[1] if not _real() else _RAIL_WORDS[0].format(shared=name)
    deal = buyer_b.agreed_deal(key, s.keys[key], agreed, s.rail.SEALED, BUYER)
    deal.product = product
    summary = f"Pay {name} {screens.msat(deal.price_msat)} {words}."
    with s.pay_lock:
        if any(d.deal_id == agreed.deal_id for d in getattr(s, "deals", ())):  # a second call that waited on the lock
            raise Said(f"You already paid the deal with {name}. Nothing was paid again.")
        started = vars(s).setdefault("started_payments", set())  # approved, and not known to have moved nothing (#3970)
        if agreed.deal_id in started:
            raise Said(f"A payment to {name} was started and its outcome was not recorded, so nothing was paid again. Check "
                       f"with {name} whether it arrived before you do anything else with this deal.")

        def ask(q: buyer.Question) -> str:
            how = "yes" if gate_off() else dialog_answer(q.title, q.text, q.yes, q.no)
            q.shown = how in ("yes", "no")
            if how == "yes":
                _assess_again(s, key, deal.price_msat)
                _b_paying.add(key)  # before anything is sent: a window closed mid-payment must not offer to pay again
                if not _b_keep(s):  # the file still holds the deal as open, so nothing may be sent
                    _b_paying.discard(key)
                    raise Said(f"This could not be saved, so nothing was paid to {name}. Try the payment again.")
                started.add(agreed.deal_id)
            return how
        try:
            payment = buyer_b.pay_agreed(s.home, s.maya, deal, item, name, s.rail, summary, ask, simulated=not _real(),
                                         payee=buyer.payee(BUYER, key), rail_words=words)
        except pay.PaymentFailed:  # the rail says no money moved: the deal is open again, and can be paid
            started.discard(agreed.deal_id)
            _b_paying.discard(key)
            _b_keep(s)
            raise
        if payment is None:
            raise Said(f"You did not approve the payment, so nothing was paid to {name}.")
        s.deals.append(deal)
        s.maya.note(buyer.DEAL_OPENED, {"deal_id": deal.deal_id, "seller": deal.seller_key, "seller_name": key,
                                        "price_msat": deal.price_msat, "offer": "", "rail": deal.rail, "me": BUYER,
                                        "product": product})
        print(screens.paid_line(payment.invoice_msat, payment.fee_msat, payment.status, _real()))
        print(f"waiting for {name}'s delivery")
        try:  # as scenario A's payment: the delivery is taken under the lock, and said in the cast's words
            observed = buyer.await_delivery(s.home, s.maya, deal)
        except pt.Refused as exc:
            print(f"{exc}.")
            return
    print(f"{name}'s delivery record says it shipped {flow.buyer_words(observed)}.")  # one item: never "were shipped"


def _owner_dialog(q: dict) -> tuple[str, str]:
    """The owner's question about a buyer's counter (design note §3.3 step 3a), in Sherlock2's words (#1920, Buzz
    45cda9fa): each term the buyer asked to change, from and to; whether the terms file allows it; the card rows the shop
    relies on, or that it has none it could check; and what a yes and a no each sign."""
    who = label(q["buyer"])
    # every price the dialog puts side by side, in one unit
    prices = list(q["asked"].get("price_msat", ())) + [q["terms"].get("price_msat")]
    prices = [v for v in prices if isinstance(v, int)]
    said = dict(zip(prices, screens.amounts(*prices))) if prices else {}

    def term(k: str, v: int) -> str:
        return f"price {said[v]}" if k == "price_msat" else seller_b.term_text(k, v)

    def terms_said() -> str:
        return "; ".join(term(k, v) for k, v in seller_b.in_reading_order(q["terms"]))

    changed = "; ".join(f"{term(k, was)} → {term(k, to).removeprefix(_B_TERM_WORDS.get(k, k) + ' ')}"
                        if isinstance(was, int) else term(k, to) for k, (was, to) in q["asked"].items())
    card = (f"{who}'s History card shows: {q['card']}.{wording.taken_in_only(q['card'])}" if q.get("card") else
            f"Your shop has no History card from {who} that it could check, so it treats {who} as having no record.")
    if q["counter_terms"]:
        allows = "That is more than your terms file allows."
        yes = f"your shop sends {who} a signed counter at the terms your file sets for counters: {terms_said()}."
    else:
        allows = "Your terms file allows this."
        yes = f"your shop signs an agreement with {who} on these terms: {terms_said()}."
    return (f"{who}'s counter", f"{who} asks to change your offer: {changed}. {allows} {card} If you say yes, {yes} If "
            "you say no, or don't answer, your shop signs a decline and your offer stands.")


#: How many of the seller agent's activity lines this window's ard_seller_watch (or ard_seller_activity) has shown.
_watched = 0
#: How long one ard_seller_watch call waits for something new before it returns, and how often it looks: the recipe has
#: the agent call it again, so the window shows each event as it happens (Sherlock2's long poll, #1819 §3), well inside
#: Goose's tool timeout.
WATCH_S, WATCH_EVERY_S = 50, 1.0
#: All a watch prints when nothing changed; the seller recipe names it (goose/open-windows.py, SELLER_B_PROMPT).
NOTHING_CHANGED = "Nothing has changed."


#: Whether this window has asked its owner to approve the shop's offer-terms file (once per window: a no is not asked
#: again on every watch).
_approval_asked = False


#: How a bound of the terms file reads in the owner's approval question (Sherlock2 on #1920, Buzz ec7aa63c): the term,
#: then its bound and the side of it a counter may fall on (offer_terms.TERMS: "min" terms the buyer wants lower).
_BOUND_WORDS = {"delivery_days": "delivery is {v:,} days",
                "price_msat": "the price is {m}",
                "warranty_days": "the warranty is {v:,} days", "battery_min_pct": "the battery floor is {v:,}%",
                "return_days": "returns are {v:,} days"}


def _approval_dialog(t) -> tuple[str, str]:
    """The owner's standing approval of a terms file with ``auto_agree`` (design note §3.3 step 3a (i) and (ii);
    Steven's "yes auto", evidencebook#1818 issuecomment-7699248172): what a yes seals and does, every limit filled from
    the file, and what a no leaves (Sherlock2's words on #1920, Buzz ec7aa63c)."""
    pb = t.per_buyer
    clean, other = pb.get("clean_record", {}), [pb[k] for k in ("no_record", "any_dispute_lost") if k in pb]
    offers = []
    if "return_days" in clean:
        offers.append(f"{clean['return_days']}-day returns to a buyer on record with no disputes lost")
    if other and all(o.get("return_days") == other[0].get("return_days") for o in other) and "return_days" in other[0]:
        offers.append(f"{other[0]['return_days']}-day returns to any other buyer")
    items = seller_b.catalog()[t.seller]
    agrees = []
    for product, b in t.bounds.items():
        bounds = [_BOUND_WORDS[k].format(v=v, m=pt.money(v)) + (" or more" if seller_b.ot.TERMS[k] == "min" else " or less")
                  for k, v in b.limits.items()]
        agrees.append(f"a counter on the {items[product]['title']} if {', '.join(bounds)}")
    a = t.auto_agree
    u = t.used_returns_rule
    if u:  # the rule is a term the owner approves with the file (design note §3.3 step 3a, Returns)
        offers.append(f"{u['return_days']}-day returns, refunded after inspecting the item, to a buyer whose card shows "
                      f"{u['min']} or more used returns in the last {u['months']} months"
                      + (f" (this applies to that buyer in place of the {clean['return_days']}-day offer)"
                         if "return_days" in clean else ""))
    lost = "no disputes lost" if a["disputes_lost_max"] == 0 else f"at most {a['disputes_lost_max']} disputes lost"
    record = f"the buyer has {a['bought_min']} or more deals as buyer on record, paid or not, and {lost}"
    rounds = f"up to {t.max_rounds} counter{'s' if t.max_rounds != 1 else ''}"
    return ("Your offer-terms file",
            "Approve your offer-terms file as standing approval for your shop? If you say yes, your shop seals the "
            "file's digest in its records and does the following without asking you, citing the file each time. "
            + (f"It offers {', and '.join(offers)}. " if offers else "")
            + f"It agrees to {'; and to '.join(agrees)}, and {record}. "
            f"It answers {rounds} in one negotiation and declines anything else. If you say no, or don't answer, your "
            "shop offers only its listing and agrees to nothing off it.")


#: The answer page's sentence when acting on the owner's answer failed: it claims neither that it was done nor undone.
ANSWER_NOT_FINISHED = "Your shop could not finish acting on your answer. Ask in this window what happened."


def _standing_approval(agent) -> str:
    """Scenario B: before its shop serves a deal under a terms file with ``auto_agree`` (Brackwillow Desk Supply's), the owner approves
    the file in a dialog, and only their yes seals its digest in the shop's records (:func:`authorize.seal_terms`): a
    file never sealed approves nothing. Asked once per window; nothing for a file already sealed or with no standing
    approval. Prints and returns what the answer did, "" when nothing was asked: the caller passes it to
    :func:`_log_owner_answer` once it has moved its cursor."""
    global _approval_asked
    b = getattr(agent, "b", None)
    if b is None or b.t.auto_agree is None or _approval_asked or az.sealed_digest(b.p, b.t):
        return ""
    _approval_asked = True
    if dialog_answer(*_approval_dialog(b.t), "Approve", "Not now") == "yes":
        _act_on_answer(agent, lambda: az.seal_terms(b.p, b.t))
        said = (f"You approved your offer-terms file {b.t.digest[:12]}: your shop sealed its digest, and agrees to counters "
                "within the file's limits without asking you.")
    else:
        said = ("You did not approve your offer-terms file, so your shop offers only its listing and agrees to nothing off "
                "it. To be asked again, reopen this window.")
    print(said)
    _answer_page(agent, said)
    return said


def _answer_page(agent, said: str) -> None:
    """The owner's answer on a page of its own, opened as History and receipt pages are (:func:`pages.open_page`, a
    person's windows only): its title, the sentence the tool printed and the time with its zone. A tool's words reach the
    chat only if the window's agent writes them, and it can end its turn without doing so (actionstate#3871). Nothing is
    read back from it, and a page that cannot be written stops nothing. One written and not opened is said with its
    path, as the other pages are, so it can still be found."""
    import pages

    when = screens.local_time(datetime.now(timezone.utc).isoformat(timespec="seconds"))
    try:
        path = pages.write(getattr(agent, "name", ROLE), "answer",
                           '<!doctype html><meta charset="utf-8"><title>Your answer</title><h1>Your answer</h1>'
                           f"<p>{html.escape(said)}</p><p>{html.escape(when)}</p>\n")
        if not pages.open_page(path):
            print(f"Your answer page {_not_opened(path)}")
    except OSError:
        pass  # the sentence is in the tool's lines and the shop's activity


def _act_on_answer(agent, act):
    """What the owner's answer does. When it fails part way, the answer page still opens and says so, and the failure
    goes on to the tool's caller (actionstate#3871)."""
    try:
        return act()
    except Exception:
        _answer_page(agent, ANSWER_NOT_FINISHED)
        raise


def _log_owner_answer(agent, said: str) -> None:
    """The owner's answer as one new line of the shop's activity, so the next ``ard_seller_watch`` returns with it: a
    Goose window's agent says what a watch brings, not what the result of the call that asked held (actionstate#3871).
    Called after that call moved its cursor, so that call does not consume the line."""
    if said:
        agent.say(said)


def _claim_dialog(c: dict) -> tuple[str, str]:
    """The owner's question about a warranty claim, in Sherlock2's words (#1818 Act 2, Buzz 7830dfab), its numbers from
    the records: what the buyer says it reads, what the shop shipped, the agreed floor and days, and what a yes does."""
    who = label(c["buyer"])
    shipped = f"You shipped it at {c['shipped_pct']}% and agreed" if c.get("shipped_pct") is not None else "You agreed"
    return (f"{who}'s warranty claim",
            f"{who} says the battery now reads {c['reads_pct']}%. {shipped} it would stay at {c['floor_pct']}% or above "
            f"for {c['days']} days. Accept the claim? If you say yes, you sign that the warranty was not met, and the "
            "adjudicator can rule against you on that.")


_ucp_orders_seen = 0  # the UCP orders this window has told its owner of (evidencebook#2108)
_ucp_orders_lock = threading.Lock()  # two watch calls at once tell an order once: the lines taken and the cursor move together


def _ucp_order_lines(agent) -> list[str]:
    """One line for each UCP order the seller's endpoint placed, oldest first. It says "placed", not paid or delivered. What it
    says of the History card rests on a fact the endpoint recorded when it placed the order, not on a count the card may not
    show yet (the buyer's signature may still be on its way): an order placed with a seller-issued agreed-price code is on a deal
    the seller agreed, which the card counts once when both agreements are in and its next checkpoint covers it, with or without the witness's
    time (a /6 card counts a deal with no witness time and flags it; Sherlock's wording, #2011);
    an order with no code has no agreement signed by both sides, and the card does not count it. A notice noted before the
    endpoint recorded this (no ``agreed``) says nothing of the card."""
    out = []
    if getattr(agent, "home", None) is None:  # a window with no home of its own (a test's stand-in) has no orders to tell of
        return out
    shipped = ucp_checkout.read_deliveries(ucp_checkout.deliveries_path(agent.home, agent.name))
    told: set[str] = set()  # a notice written twice is one order: one line
    for n in ucp_checkout.read_orders(ucp_checkout.orders_path(agent.home, agent.name)):
        if n["order_id"] in told:
            continue
        told.add(n["order_id"])
        if n["order_id"] not in shipped:  # the seller's window ships what it has told its owner of (simulated: nothing is sent)
            ucp_checkout.note_delivery(ucp_checkout.deliveries_path(agent.home, agent.name), n["order_id"])
        what = ", ".join(f"{q} x {t}" for t, q in n.get("lines", []))
        link = (f"It carries the buyer's evidence link (deal {n['deal_id']})." if n.get("deal_id")
                else "It carries no evidence link.")
        card = {True: " This order is on a deal you agreed. Your History card counts that deal once, after your shop has both "
                      "signatures and the card's next checkpoint covers it.",
                False: " Your History card does not count this order: there is no agreement signed by both sides."
                }.get(n.get("agreed"), "")
        via = "ACP checkout" if n.get("protocol") == "acp" else "UCP catalog"
        out.append(f"Order placed through your {via}: {what}, {feeds.dollars(int(n.get('total', 0)))} in all, "
                   f"order {n['order_id']}. {link} The payment is simulated: no money moved. "
                   f"Your shop marked the order delivered; the delivery is simulated too, so nothing was shipped.{card}")
    return out


@_tool("alder", "kestrel", *_B_SELLERS, plain=True)  # scenario A too: #2108 has the watch show a UCP order
def ard_seller_watch() -> None:
    """What your owner's shop did since this was last called, one line per event (the buyer found, the card read, an
    offer, a counter, an agreement), then each buyer's counter waiting for the owner's yes, one dialog each: a yes
    agrees (or counters at the terms file's counter_at); a no, a closed dialog or no answer declines the counter, signed, and
    the shop's offer stands. Waits up to 50 seconds for something new first, so call it again each time it returns.
    Prints what was sent; when nothing at all changed, only that."""
    global _watched, _ucp_orders_seen
    agent = seller()
    answered = _standing_approval(agent)
    stop = time.monotonic() + (0 if answered else WATCH_S)
    while (len(agent.log) <= _watched and len(_ucp_order_lines(agent)) <= _ucp_orders_seen and time.monotonic() < stop
           and not (agent.b is not None and (agent.b.claims() or agent.b.owner_questions()))):
        time.sleep(WATCH_EVERY_S)
    lines = list(agent.log)
    fresh = lines[_watched:]  # one slice: another watch can move the cursor while this one prints
    for line in fresh:
        print(line)
    with _ucp_orders_lock:
        orders = _ucp_order_lines(agent)
        new_orders, _ucp_orders_seen = orders[_ucp_orders_seen:], len(orders)
    for line in new_orders:
        print(line)
    news = bool(answered or fresh or new_orders)
    if agent.b is not None:  # scenario B: this window watches until the person types, so a ruling entered is said in
        # full here, as the activity says it; the person never has to stop the watch to read it (hand run of #1920)
        new = {l.split(flow.RULING_ENTERED_LINE + " ", 1)[1][:8] for l in fresh if flow.RULING_ENTERED_LINE in l}
        for n in (agent.party.notes(flow.RULING_ENTERED) if new else []):
            if n["statement"]["deal_id"][5:13] in new:
                _ruling_lines(agent, n["statement"]["deal_id"], n["statement"].get("stamped_at", ""))
    _watched = len(lines)
    _log_owner_answer(agent, answered)
    claims = agent.b.claims() if agent.b is not None else []
    for c in claims:
        how = dialog_answer(*_claim_dialog(c), "Accept", "Don't accept")
        _act_on_answer(agent, lambda: agent.b.claim_answer(c["deal_id"], how == "yes"))
        said = (f"You accepted {label(c['buyer'])}'s warranty claim: your shop signed that the warranty was not met, and "
                "the adjudicator can rule against you on that." if how == "yes" else
                f"You did not accept {label(c['buyer'])}'s warranty claim: nothing was signed, and the case needs a person.")
        print(said)
        _answer_page(agent, said)
    questions = agent.b.owner_questions() if agent.b is not None else []
    if not questions:  # an empty watch says nothing that reads as news (#3996)
        print("No counter is waiting for your yes." if news or claims else NOTHING_CHANGED)
        return
    for q in questions:
        title, text = _owner_dialog(q)
        how = dialog_answer(title, text, "Yes", "No")
        done = _act_on_answer(agent, lambda: agent.b.owner_answer(q["counter"], how == "yes"))
        said = {"agreed": "You said yes: your shop agreed and signed.",
                "countered": "You said yes: your shop sent its signed counter.",
                "declined": "Your shop declined the counter, signed; your offer stands.",
                "closed": f"{label(BUYER)} had already accepted your earlier offer, so this counter is closed and nothing was "
                          "sent. The deal stands on that offer's terms."}[done]
        print(said)
        _answer_page(agent, said)


@_tool(*_B_BUYER)
def ard_claim_warranty(seller: str, battery_pct: int) -> None:
    """Claim the warranty on the deal paid to ``seller``: the person's word for what the battery reads now, as a whole
    percent, and their statement that the warranty was not met, sent to the seller and to the adjudicator. The seller's
    owner then accepts the claim or not; a ruling rests only on the seller's own signed answer."""
    s = session()
    key = _seller_key(seller)
    deal = s.latest(key)
    if deal is None:
        raise RuntimeError(f"No deal with {SELLERS[key]['label']} is paid in this window. Nothing was sent.")
    try:
        buyer_b.claim_warranty(s.home, s.maya, deal, battery_pct, print)
    except pt.Refused as exc:
        raise Said(f"{exc}.") from None
    print(f"{SELLERS[key]['label']}'s owner is asked to accept it.")


@_tool(*_B_BUYER)
def ard_return_item(seller: str, condition: str, words: str, item: str = "") -> None:
    """Return the item on the deal paid to ``seller``, as ``used`` or ``unused`` (what the person says it is).
    ``seller`` is "" if the person named no shop: never guess it.
    ``words`` is what the person said, copied exactly, never written for them; they must say used or unused: if the
    person did not, ask them first. When they then only name the item, ``words`` stays their earlier used or unused answer. ``item`` is what the person said naming which item goes back, copied exactly ("The
    Brackwillow Desk Supply dock."), or "" if they named none: never guess it. With more than one item bought, nothing is returned
    until ``item`` names one. The return is an event on that deal: the shop records it received, and the two records pair on the History card.
    Returns stay free; only returns both sides record as used count toward a shop's used-returns rule."""
    s = session()
    key = _seller_key(seller) if seller.strip() else None  # none named: the item, or the question, decides
    deal = s.latest(key) if key else next(iter(s.deals), None)
    if len(s.deals) > 1:  # every deal here was paid or ordered: more than one, and the person's words must name it
        rows = [(SELLERS[d.seller]["label"], _b_title(d.seller, d), d.deal_id) for d in s.deals]
        chosen = buyer_b.which_return(rows, item)
        if chosen is None or (key and s.deals[chosen].seller != key):
            back = frozenset(d.deal_id for d in s.deals if buyer_b._noted(s.maya, buyer_b.RETURN_SENT, d.deal_id))
            raise Said(f"{buyer_b.which_question(rows, back)}.")
        deal = s.deals[chosen]
    if deal is None:
        at = f" with {SELLERS[key]['label']}" if key else ""
        raise RuntimeError(f"No deal{at} is paid in this window. Nothing was sent.")
    key = key or deal.seller
    try:
        buyer_b.return_item(s.home, s.maya, deal, _b_title(key, deal),
                            SELLERS[key]["label"], condition, print, payee=buyer.payee(BUYER, key),
                            said=words)
    except pt.Refused as exc:
        raise Said(f"{exc}.") from None


def _b_title(key: str, deal) -> str:
    return seller_b.catalog()[key][getattr(deal, "product", None) or _b_product(key)]["title"]


#: The product each seller's negotiation in this window is about.
_b_products: dict[str, str] = {}


def _b_product(key: str) -> str:
    return _b_products.get(key, SELLERS[key]["product"])


def _restore_b_products(maya: pt.Party, deals: list) -> None:
    """A reopened window takes each scenario B deal's product back from the note that opened it, newest last: the return and the
    order name the item the deal was for, not the seller's default (evidencebook#2146). A note without one (older) changes nothing."""
    for n in maya.notes(buyer.DEAL_OPENED):
        st = n["statement"]
        if st.get("product") and st.get("seller_name"):
            _b_products[st["seller_name"]] = st["product"]
            for d in deals:
                if d.deal_id == st["deal_id"]:
                    d.product = st["product"]  # the deal's own item: a later ask about another one never changes it


# -- the sellers --------------------------------------------------------------------------------------

@_tool("alder", "kestrel", plain=True)
def ard_help() -> None:
    """The one line for a question none of the other tools answers: what your owner can ask for."""
    print(screens.SELLER_HELP)


_later, _card_lags = flow.later, flow.card_lags


def _ruling_lines(sel, deal_id: str, stamped_at: str, indent: str = "", until: float | None = None) -> bool:
    """Print what the ruling on ``deal_id`` this seller entered says, from its own records (screens.ruled_for_seller);
    False when its report could not be read, which is said instead."""
    import receipt

    try:
        rep = receipt.read_report(sel.party, deal_id, until)  # takes the checkpoint a report needs (#565)
    except pt.Refused as exc:  # one deal's report never hides the others or the card
        sel.party.log(f"report of {deal_id} for the ruling line: {exc!r}")
        print(f"{indent}ruling on deal {deal_id[5:13]}: its report could not be read: "
              f"{receipt.unreadable(exc, receipt.whose(receipt.YOU))}.")
        return False
    lines = screens.ruled_for_seller(rep.get("report", rep), stamped_at, flow.delivery_record(sel.party, deal_id))
    for line in lines:
        print(f"{indent}ruling on deal {deal_id[5:13]}: {line}")
    return bool(lines)


def _await_ruling_stamps(p: pt.Party, stop: float) -> dict:
    return flow.await_ruling_stamps(p, stop, ENTRY_EVERY_S)


#: The heading over the rulings in a seller's activity, which are read from its records each time they are shown.
RULINGS_NOW = "Every ruling in your records, as it stands now:"


def _disputes_after(party_dir: Path, at: str | None) -> list[tuple[str, str]]:
    """``(deal_id, when)`` for each dispute this seller kept after ``at``, its card's time, oldest first
    (evidencebook-skills#871: "0 open" beside a dispute that came after the card read as no dispute). One it rejected
    was never kept (its mark says so). With no card time nothing is claimed. The time is the one just before the seller
    sealed it into its book, so a card that counts it is never said to leave it out, and one that arrived while the
    window was closed, and was sealed only after the reopened window cut its card, is named, and so is one a failed
    try left unsealed (its time is the try that sealed it, evidencebook#1832). It errs to silence: when the book says
    an earlier try already kept it, the first try's time stands, so a counted one is never called uncounted."""
    if not at:
        return []
    found = []
    for mark in (party_dir / "handled").glob("*.dispute"):
        try:
            kept = datetime.fromtimestamp(float(mark.read_text()), timezone.utc).isoformat(timespec="seconds")
        except ValueError:  # "rejected", or a mark with no time: nothing is claimed
            continue
        if _later(kept, at):
            found.append((mark.name.removesuffix(".dispute"), kept))
    return sorted(found, key=lambda d: d[1])


@_tool("alder", "kestrel", plain=True)
def ard_seller_activity() -> None:
    """What your owner's shop did on its own, in their words: the offer it published, the deal asked of them, the
    payment, their delivery, a dispute and a ruling, then each ruling entered as their records hold it now (the
    outcome, when Action State's witness stamped it, and any refund), and their own History card now."""
    sel = seller()
    answered = _standing_approval(sel)  # scenario B: before the shop serves a deal under its terms file
    stop = time.monotonic() + ENTRY_WAIT_S  # one bound for the entry, the checkpoint and the ruling's stamp together
    # a ruling that has already arrived is waited for until this window's agent has entered it, so a first answer after
    # a reopen does not miss one a second behind (evidencebook-skills#1127)
    flow.await_entry(sel.home, sel.party, stop, ENTRY_EVERY_S)
    try:  # the witness's stamp is taken before any line below is read, so none of them is a stamp behind (#630)
        if (left := stop - time.monotonic()) >= pt.STAMP_TRY_S:  # an entry wait that used the bound leaves no stamp wait
            sel.party.wait_checkpoint(min(pt.STAMP_WAIT_S, left), until=stop)
    except pt.Refused as exc:  # what the card or a ruling cannot show yet says so below; the cause goes to the log
        sel.party.log(f"stamp for the activity: {exc!r}")
    entered = _await_ruling_stamps(sel.party, stop)
    print("Your own profile, keys and records (this window only)")  # no shop name: the agent echoes a name it is handed (#456, u263)
    global _watched
    lines = list(sel.log)
    for line in lines:
        print("  " + line)
    _watched = max(_watched, len(lines))  # ard_seller_watch then shows only what came after these
    _log_owner_answer(sel, answered)
    global _ucp_orders_seen
    orders = _ucp_order_lines(sel)  # the orders placed through the shop's UCP catalog, kept in a file so a reopen shows them
    for line in orders:
        print("  " + line)
    with _ucp_orders_lock:
        _ucp_orders_seen = max(_ucp_orders_seen, len(orders))
    ruled = set()  # the deals whose ruling lines are printed below
    shown = []  # when each ruling whose lines are printed below was entered: the lag line speaks of those only
    # the note's own commit time, not the witness's stamp of the ruling, which can come later than the entry (Codex on #474)
    entered_at = {n["statement"]["deal_id"]: n.get("committed_at", "") for n in sel.party.notes(flow.RULING_ENTERED)}
    import receipt

    if entered:  # read from her records now, so said apart from the lines above: an old ruling is not a new one (#1194)
        print(f"  {RULINGS_NOW}")
    for deal_id, stamped_at in entered.items():
        if _ruling_lines(sel, deal_id, stamped_at, "  ", until=stop):
            shown.append(entered_at.get(deal_id, ""))
            ruled.add(deal_id)
    # the card as of its last checkpoint, said with that time: it can lag the lines above by one stamp, and a line
    # that read "now" beside a deal it does not count yet read as a contradiction (#456's hand run)
    card, as_of, _ = flow.read_card(sel.party.card_bundle(shared=True))
    at = (as_of or {}).get("anchor_time")
    when = f", as of your checkpoint at {screens.local_time(at, date=True)}" if at else ""
    # the count names the sample deals itself, so an answer that repeats it says so too (#814)
    samples = _card_samples(sel.name, card, at)
    print(f"your History card{when}: {screens.card_line(card, own=True, samples=samples)}")
    if at and any(_later(stamp, at) for stamp in shown):
        # a ruling entered after the card's checkpoint: the card cannot count it yet (#474); said here so the agent
        # never explains the difference with a cause no tool gave
        print(f"  A ruling above was entered after that checkpoint, and {pt.WITNESS_NAME} has not taken a later one, "
              "so this card does not count it yet.")
    elif ruled and _card_lags(card, len(entered)):
        # the checkpoint is later than the ruling's entry and the card still holds the dispute open (#727): only what
        # the card's own counts show is said, never why
        print("  A ruling shown above is not on this card yet, so the card still counts that dispute as open.")
    for deal_id, kept_at in _disputes_after(sel.party.dir, at):
        print(f"  The dispute on deal {deal_id[5:13]} reached you at {screens.local_time(kept_at, date=True)}, after the "
              "period this card covers, so the card doesn't count it.")
    print("  " + screens.own_sample_note(sel.name, flow.deals_made(sel.party), _real(), counted=samples is not None))


# -- the adjudicator ----------------------------------------------------------------------------------

def _adjudicator() -> adj.Adjudicator:
    global _seller_lock
    if _seller_lock is None:
        _seller_lock = _lock(ADJUDICATOR)
        stage.ensure_stage(_home())
        threading.Thread(target=_ask_on_arrival, daemon=True).start()
    return adj.Adjudicator(_home())


#: How often the adjudicator's window looks for a dispute that has arrived and a case it can rule (_ask_on_arrival).
ASK_EVERY_S = 3


def _ask_on_arrival() -> None:
    """The adjudicator's own work, with no person (Ethan, 2026-11-26, evidencebook-skills#416): it asks each side for
    its books as soon as a dispute arrives (evidencebook-skills#326), rules each case the books decide
    (``Adjudicator.rule_decided``), and sends again any ruling not yet sent or stamped (``Adjudicator.resume``). This loop is the only place a ruling is sealed in this window; ``ard_case`` only reads.
    Each step is idempotent; a failure is written to the adjudicator's log and tried again on the next round."""
    a = adj.Adjudicator(_home())
    while True:
        for step in (a.ask, a.rule_decided, a.resume):
            try:
                step()
            except Exception as exc:  # noqa: BLE001: a background step never ends the window's server
                a.party.log(f"{step.__name__}: {exc!r}")
        time.sleep(ASK_EVERY_S)


@_tool("adjudicator", plain=True)
def ard_case() -> None:
    """Show the disputes sent to this adjudicator: what the adjudicator ruled and why, or why it has not; who answered
    its request for their books (each side's agent answers on its own, with its own book and the copy it holds of the
    other side's); and what the books show (the seller's own signed delivery record, each side's statement on the disputed part).
    The adjudicator rules without a person; this tool decides nothing and records nothing. Its output is the
    whole answer: the person reads it as printed."""
    a = _adjudicator()
    cases = _settle(a, a.gather(RECORDS_WAIT_S))
    if not cases:
        print(NO_CASE_LINE)
        return
    print(screens.independence_line())
    for raw in cases:
        print()
        print("\n".join(flow.case_lines(flow.case_view(raw, flow.case_names(raw)), flow.case_names(raw))))
        _sent_line(raw)


@_tool("adjudicator", plain=True)
def ard_ruling() -> None:
    """Show what this adjudicator ruled on each case and why, or why it has not, in the adjudicator's own lines, under
    the line that it is not independent of the parties. Call it whenever the person asks about the ruling, its reason or
    the adjudicator's independence. It reads only: it asks no one, decides nothing and records nothing. Its output is
    the whole answer: the person reads it as printed."""
    a = _adjudicator()
    cases = _settle(a, a.cases())
    if not cases:
        print(NO_CASE_LINE)
        return
    print(screens.independence_line())
    for raw in cases:
        names = flow.case_names(raw)
        c = flow.case_view(raw, names)
        print()
        print(flow.case_header(c, names))
        print("\n".join(f"  {line}" for line in flow.ruling_lines(c, names)))
        _sent_line(raw)


@_tool("adjudicator", plain=True)
def ard_open_case_page(deal: str = "") -> None:
    """Open a ruled case as a page in the browser: capsulectl's own receipt page of the copy a party sent this adjudicator
    with the ruling entered, then the adjudicator's reason in chat. Call it when the person asks to see the case or the
    ruling as a page or in the browser. Leave `deal` empty for the ruled case raised last, or pass a deal number a tool
    printed, never a guess. It reads only. Its output is the whole answer: the person reads it as printed."""
    import case_page
    import pages

    a = _adjudicator()
    cases = [c for c in a.cases() if c["deal_id"][5:].startswith(deal.strip().lower())]
    if not cases:
        print(NO_CASE_LINE)
        return
    case = next((c for c in reversed(cases) if c["ruling"]), cases[-1])  # in the order they were raised
    try:
        page = case_page.case_page(a, case)
    except pt.Refused as exc:
        print(str(exc))
        return
    opened = pages.open_page(page.path)
    print("The case page opened in the browser." if opened else f"The case page was written (not opened): {page.path}")
    print("\n".join(page.lines))


def _settle(a: adj.Adjudicator, cases: list[dict]) -> list[dict]:
    """``cases`` once each case that was asked is ruled or settled: the window's loop checks and rules within a round or
    two of the second answer, so a view waits up to :data:`CASE_WAIT_S` for it, and for a first or second answer that
    is on its way (#630)."""
    stop = time.monotonic() + CASE_WAIT_S
    while time.monotonic() < stop and any(c["asked_at"] and not c["ruling"] and not _settled(c) for c in cases):
        time.sleep(1)
        cases = a.cases()
    return cases


def _sent_line(raw: dict) -> None:
    """Whether the ruling went to both parties, or its stamp is still being asked for."""
    r = raw["ruling"]
    if not r:
        return
    # sent only once both parties were handed it (Adjudicator._send_ruling writes the mark last): a ruling is sealed before
    # stamp() waits for the witness and sends it, and a failed send is sent again by the window's loop (resume)
    if not wire.path(_home(), ADJUDICATOR, raw["deal_id"], "ruling-sent").is_file():
        print(NOT_SENT_LINE)
        return
    print("Sent to both parties; each enters it in its own records.")
    if pt.witnessed() and not adj.stamped(_home(), raw["deal_id"]):
        # how long, in words that hold at today's pins: a timed-out delivery backs off up to an hour (capsulectl), and the
        # demo's stamp (deal tick) has no early retry yet (capsule-cli#690); no promise beyond that (#685)
        print(SLOW_STAMP_LINE)


#: The ruling's stamp is still pending (a slow witness): what the adjudicator's window says after the sent line (#685; RUNBOOK
#: Runs 9 and 10 quote it).
SLOW_STAMP_LINE = ("Its time-stamp is not taken yet. While this window is open it keeps asking the witness and sends the ruling "
                   "again with its time-stamp once the witness takes it. After the witness has been slow, that can take up to "
                   "an hour.")

#: A ruling sealed but not handed to the parties yet: stamp() first waits a few seconds for the witness (Codex on #681).
NOT_SENT_LINE = ("Not sent to the parties yet: while this window is open it keeps sending it to both, with its time-stamp "
                 "if the witness has taken it by then. Ask again to see it sent.")  # no time: a failed send is only retried

#: How long ard_case waits for both sides' records.
RECORDS_WAIT_S = 30

#: How long ard_case waits for the window's loop to rule a case whose answers are both in.
CASE_WAIT_S = 30


def _settled(case: dict) -> bool:
    """The adjudicator checked this case on the answers it has now and the check did not decide it (a decisive check
    is waited on until its ruling is sealed)."""
    return adj.needs_person(case.get("decision"), case["answers"])


#: How long ard_case_activity waits for a ruling, its stamp and both parties' stamped entries before it says what is
#: still pending (the witness under load took 13 to 46 s, evidencebook-skills#370).
ENTRY_WAIT_S = 60
ENTRY_EVERY_S = 2


def _entries(a: adj.Adjudicator, case: dict, stop: float) -> list[dict] | None:
    """The case's entries, or None when capsulectl refused the read or it was not over by ``stop`` (the cause goes to the
    log): the wait tries again, so one failed read never ends it or hides the other cases."""
    try:
        return a.entries(case, stop)
    except pt.Refused as exc:
        a.party.log(f"ruling entries of {case['deal_id']}: {exc!r}")
        return None


@_tool("adjudicator", plain=True)
def ard_case_activity() -> None:
    """Whether each party entered this adjudicator's ruling in its own records, read from the books they sent back:
    the ruling's own time-stamp, then each party's entry and whether it is time-stamped. It waits for them (up to
    about 60 seconds); a line that still says something is pending is what is pending, and nothing needs asking again.
    Call it only when the person asks whether each party entered the ruling, never to show the case."""
    a = _adjudicator()
    stop = time.monotonic() + ENTRY_WAIT_S
    read: dict[str, list[dict]] = {}  # each case's last successful read
    while True:
        cases = a.cases()
        open_ = [c for c in cases if c["ruling"] and not flow.entries_settled(read.get(c["deal_id"], []))]
        for i, c in enumerate(open_):  # each gets its share of the time left, so a slow one never starves the next
            now = time.monotonic()
            rows = _entries(a, c, now + max(0.0, stop - now) / (len(open_) - i))
            if rows is not None:
                read[c["deal_id"]] = rows
        ruled = [(c, read.get(c["deal_id"])) for c in cases if c["ruling"]]
        # a ruling on its way, or a ruling whose stamp or entries are not all in
        waiting = (any(c["asked_at"] and not c["ruling"] and not _settled(c) for c in cases)
                   or any(rows is None or not flow.entries_settled(rows) for _, rows in ruled))
        if not waiting or time.monotonic() >= stop:
            break
        time.sleep(min(ENTRY_EVERY_S, max(0.0, stop - time.monotonic())))
        if time.monotonic() >= stop:  # a read started now could not finish: what the last one found is the answer
            break
    if not ruled:
        print("no ruling yet")
        return
    for c, rows in ruled:
        print(f"deal {c['deal_id'][5:13]}: the entries could not be read just now; the cause is in this window's log"
              if rows is None else "\n".join(flow.entry_lines(c["deal_id"], rows, flow.case_names(c))))


# -- every party: its own card and receipt ---------------------------------------------------------------

def _own() -> tuple[pt.Party, str]:
    if ROLE in SELLERS:
        sel = seller()
        return sel.party, sel.label
    return session().maya, label(BUYER)  # Becket in scenario B, Maya in A


def _labelled(name: str, line: str) -> str:
    """A seller's line starts with its own label; Maya's never names her, since the person types in her window (#671)."""
    if ROLE in SELLERS:
        return f"{name}: {line}"
    line = line[:1].upper() + line[1:]
    return line if line.endswith((".", "?", "!")) else line + "."


def _own_deal() -> tuple[pt.Party, str, str | None]:
    p, name = _own()
    if ROLE in SELLERS:
        ids = [d["deal_id"] for d in p.deals() if d.get("version") == "x-deal-v1"]
        live = [i for i in ids if (p.dir / "handled" / f"{i}.offer").exists()]
        return p, name, (live[-1] if live else None)
    d = session().latest()
    return p, name, (d.deal_id if d else None)


def _my_deals() -> list[tuple[str, str]]:
    """This window's deals: each one's id, and the seller's label for a buyer."""
    if ROLE in SELLERS:
        p, _ = _own()
        ids = [d["deal_id"] for d in p.deals() if d.get("version") == "x-deal-v1"
               and (p.dir / "handled" / f"{d['deal_id']}.offer").exists()]
        mine = [(i, "") for i in ids]
    else:
        mine = [(d.deal_id, SELLERS[d.seller]["label"]) for d in session().deals]
    return mine


def _listed(mine: list[tuple[str, str]]) -> str:
    return ", ".join(i[5:13] + (f" ({who})" if who else "") for i, who in mine)  # a buyer's deals say whose they are


def _deal_numbered(number: str, name: str) -> str | None:
    """The id of the deal whose id, after ``deal-``, starts with ``number`` (the 8
    characters a receipt prints, or more). Prints the refusal and gives no id when there is none or more than one."""
    mine = _my_deals()
    want = number.strip().lower().removeprefix("deal-")
    # the deal id's first characters (the sibling tools' wording, stricter here); an empty string or other words name no deal
    found = [m for m in mine if re.fullmatch(r"[0-9a-f]+", want) and m[0][5:].lower().startswith(want)]
    if len(found) == 1:
        return found[0][0]
    if not mine:
        print(_labelled(name, "no deal yet, so no receipt"))
        return None
    have = _listed(mine)
    said = number.strip()
    said = said if len(said) <= 24 else said[:24] + "..."
    why = f"no deal is numbered {said}" if not found else f"more than one deal's number starts with {said}"
    print(_labelled(name, f"{why}, so no receipt is shown; your deals are {have}."))
    return None


def _open_receipt_page(deal: str, seller: str = "", earlier: bool = False) -> None:
    import pages
    import receipt

    p, name, deal_id = _own_deal()
    if earlier and not deal.strip():  # which earlier deal is the person's to say: never guessed (hand run of 58c1361)
        mine = _my_deals()
        if seller.strip():
            label = SELLERS[_seller_key(seller)]["label"]
            mine = [m for m in mine if m[1] == label]
        print(_labelled(name, f"say which deal by its number; your deals are {_listed(mine)}." if len(mine) > 1
                        else "there is no earlier deal, so no receipt page"))
        return
    if deal.strip():
        deal_id = _deal_numbered(deal, name)
        if deal_id is None:
            return
    elif seller.strip():  # only Maya's window takes a seller: her latest deal with that one, never another's
        key = _seller_key(seller)
        d = session().latest(key)
        if d is None:
            print(_labelled(name, f"no deal with {SELLERS[key]['label']} yet, so no receipt page"))
            return
        deal_id = d.deal_id
    elif deal_id is None:
        print(_labelled(name, "no deal yet, so no receipt page"))
        return
    try:
        path = receipt.receipt_page(p, name, deal_id, rail=_rail_name(), seller=ROLE in SELLERS, guest=_guest(deal_id))
    except receipt.ReceiptError as exc:
        p.log(f"receipt page of {deal_id}: {exc!r}")
        print(_labelled(name, f"no receipt page was written: {receipt.unreadable(exc, receipt.whose(receipt.YOU))}."))
        return
    opened = pages.open_page(path)
    head = f"{name}: your" if ROLE in SELLERS else "Your"  # Maya is spoken to, never named or called "its" (#659)
    print(f"{head} receipt page " + ("opened in the browser." if opened else _not_opened(path)))


@_tool("alder", "kestrel", plain=True)  # a seller's answers are the tool's lines alone (#456)
def ard_open_receipt_page(deal: str = "", earlier: bool = False) -> None:
    """Open your receipt for a deal as a page in the browser. Call it at once for every request for a receipt, in any
    words, writing nothing first (except your History card's line, when the same message also asks for your card). Leave both inputs empty for the latest deal. `deal`: a deal number your owner gave or a
    tool printed, never a guess. `earlier`: true when they ask for an earlier deal and there is no such number; the answer
    then lists the numbers to choose from. Afterwards say only this tool's line."""
    _open_receipt_page(deal, earlier=earlier)


@_tool("maya")
def ard_open_receipt_page(deal: str = "", seller: str = "", earlier: bool = False) -> None:  # noqa: F811 -- one tool per window
    """Open THIS window's own receipt for a deal as a page in the browser: capsulectl's own
    page of its copy of the deal (deal report --html), with capsulectl's verify report, with nothing added. This is the
    tool for every request for a receipt, in any words, whether or not they say "page" or "browser", and however they
    name the deal: never ask for a number before calling for a request that names no deal, or only who it was with. With no input it is the latest deal; `deal` is the deal number
    the receipt prints (for example 71ccc09d). When they ask for an earlier deal ("my earlier deal", "the first one") and no number was given or printed for it, set `earlier`: the tool answers with the numbers to choose from. Never pick one yourself. When they name a shop and gave no number, pass `seller` ("alder" or "kestrel"): the latest deal with that shop, never another one. A number that matches none of this window's deals, or more than
    one, opens no page and names the deals it has; pass only a number the person gave or a tool printed, never a guess.
    The page opens in the browser, so say that and nothing more about it: never copy or link the file, and give its path
    only when the tool says it was written, not opened."""
    _open_receipt_page(deal, seller, earlier)


def _samples(key: str) -> tuple[int, float] | None:
    """``(n, held_from)`` for a seller this demo seeded: its count of sample deals (cast.SAMPLE_DEALS) and the seed's
    sample-held-from time (pages._sample_boundary), or None. Known only for the local sellers, not the hosted ones, and
    only once the seed finished: it writes HELD_FROM after every seller's samples are made, and a seed that stopped
    partway leaves a card with fewer of them (seed.py). For a seller seeded here, the received card page, Maya's card lines
    and a seller's own card line all take the count from here, so none counts a card another way (#816); a hosted seller's
    card page and card line take :func:`pages.own_hosted_samples`."""
    import pages

    n = SAMPLE_DEALS.get(key)
    if not n or dnsaid.sellers() != "local" or not (_home() / HELD_FROM).is_file():
        return None
    try:
        return n, pages._sample_boundary(key)
    except pt.Refused:  # an unreadable record: no count is said
        return None


def _card_samples(key: str, card: dict, anchor_time) -> tuple[int, dict | None] | None:
    """screens.card_line's ``samples`` for a card of ``key`` already verified as signed by that seller's key: the sample
    count and the card's real counts under the page's own rule (pages.real_counts), or None when ``key`` was not seeded
    here."""
    import pages

    got = _samples(key)
    return (got[0], pages.real_counts(card, anchor_time, *got)) if got else None


def _predates_a_deal(home: Path, card: dict, mine: list) -> bool:
    """Whether the card page just drawn is older than one of ``mine``, the deals this seller agreed (#1092). Each deal's time
    is when the seller's agreement reached the buyer: that file's own time on this computer. Her book's listing gives the
    offer's time instead, minutes earlier when the person was slow to answer the payment question."""
    import pages
    import wire

    def arrived(d) -> float | None:
        try:
            return wire.path(home, d.me, d.deal_id, "agree").stat().st_mtime
        except OSError:  # no such file: nothing is claimed about this deal
            return None

    return pages.card_predates(card, [(d.seller_key, arrived(d)) for d in mine])


def _open_card_page(seller: str) -> None:
    import pages

    if seller.strip():  # only Maya's window takes a seller (its tool has the input), and only one she has fetched and checked
        s = session()
        key = _seller_key(seller)
        ev = s.evidence.get(key)
        if ev is None or ev.read is None:  # never looked at, or refused when last looked at (it may be published since)
            if not s.entries:  # no sellers, so ard_show_history cannot fetch it either: the reason and the next step (#1055)
                print(screens.REOPENED)  # said as is: a refusal's "REFUSED:" is read out with it (#1060's hand run)
                return
            raise RuntimeError(f"{SELLERS[key]['label']}'s card has not been fetched and checked yet: call ard_show_history first")
        got, hosted = _samples(key), pages.own_hosted_samples(key)  # seeded here, or one of the demo's hosted sellers
        agreed, drawn = buyer.agreed_deals(s.maya, s.deals), []
        path = pages.received_card_page(s.maya, ev.read, key, agreed, got[0] if got else hosted, ev.listing,
                                        hosted=hosted is not None, on_drawn=drawn.append)
        opened = pages.open_page(path)
        print(f"{SELLERS[key]['label']}'s History card page " + ("opened in the browser." if opened else _not_opened(path)))
        if drawn and _predates_a_deal(s.home, drawn[0], [d for d in agreed if d.seller == key]):
            print(f"This page is from before your latest deal with {SELLERS[key]['label']}, so that deal may not be on it yet.")
        return
    p, name = _own()
    path = pages.card_page(p, name, rail=_rail_name(), seller=ROLE in SELLERS)
    opened = pages.open_page(path)
    print("Your History card page " + ("opened in the browser." if opened else _not_opened(path)))


@_tool("alder", "kestrel", plain=True)  # a seller's answers are the tool's lines alone (#456)
def ard_open_card_page() -> None:
    """Open your own History card as a page in the browser. Call it at once for every request for your History card, in
    any words. Before calling it write exactly this line and nothing else: "Making your History card. This can take up to a minute, so it includes your latest deals."
    Afterwards say only this tool's line: no summary and no counts of the card, not even ones an earlier tool printed."""
    _open_card_page("")


@_tool("maya")
def ard_open_card_page(seller: str = "") -> None:  # noqa: F811 -- one tool per window: a seller's has no input
    """Open a History card as a page in the browser. With no ``seller``, Maya's own card: only for that one, before calling,
    write exactly this line, once: "Making your History card. This can take up to a minute, so it includes your latest deals."
    With ``seller`` ("alder" or
    "kestrel"), that seller's published card, the one ard_show_history last fetched and checked, headed with the
    seller's name when Maya's own deal with that seller, agreed by it, names the same key, and before that with the name from its ARD
    listing, said to be not checked, when the card is signed by the key that listing's commitment names. When the tool also says
    the card is from before a newer deal of hers with that seller, say that line too. Call it for every
    request to see a History card, in any words, whether or not they say "page" or "browser": once for each card they
    ask for (both sellers' cards: once with "alder", once with "kestrel"). Answer with this tool's line only (and its second line, when it prints one): assess
    only when the person's message asks for it, and repeat no assessment. Showing a card again opens the one already
    checked: call ard_show_history first only when no card has been fetched yet, when they ask for the cards fresh, or
    when the same message goes on to assess or order again (a fetch clears the assessment and the pick); do not repeat
    its lines in your reply, and right after that fetch open each card's page: the fetch's lines are not the answer. Also call it when this tool says the card has not been fetched and checked yet, then this tool once more.
    Call ard_show_history at most once in one answer. If this tool still says the card has not been fetched and checked, make no further call for that card in
    that answer, no fetch or retry for it, and say only "That card's page can't be opened right now." (Sherlock2's words),
    naming no tool; the other card they asked for is still opened, and any assessment the message asked for still follows. Any other refusal is said as the tool gives it. When ard_show_history refuses because there are no sellers to work from,
    still call this tool and say its line. The page opens in the browser, so say only the tool's lines about it: never copy or link the file, and give its path only when the tool says it
    was written, not opened."""
    _open_card_page(seller)


def _start_seller() -> None:
    try:
        seller()
    except Exception:  # said by seller() in the party log; the next seller tool call says it to the person
        pass


def main() -> None:
    if ROLE in SELLERS:
        # A seller's agent runs from the moment its window opens, so the buyer finds it. Built behind the server, which
        # must answer Goose's connect (30 s) first: on a fresh seed the build waits up to two minutes for the sample
        # deals to count as held (evidencebook-skills#469).
        threading.Thread(target=_start_seller, name="seller-start", daemon=True).start()
    elif ROLE == ADJUDICATOR:
        _adjudicator()
    server.run()


if __name__ == "__main__":
    main()
