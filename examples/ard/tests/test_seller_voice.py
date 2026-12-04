# SPDX-License-Identifier: Apache-2.0
"""The seller's owner types in a seller's window, so its agent and its tools speak to them as "you" (Sherlock2's ruling
on evidencebook-skills#456, ops 32b9aa6d): no line a seller's agent reads or shows says "the seller", "this seller",
"the audience" or "the presenter", and a deal made in this run is never "the only real deal". Checked on what reaches
the window: the seller recipes' instructions (skill included), the seller tools' descriptions, the lines the selling
process says in its activity, and the tools' returned text. No binary is run."""
from __future__ import annotations

import ast
import importlib.util
import re
import threading
from pathlib import Path

import pytest

import desktop_server as ds
import flow
import pages
import receipt
import screens

HERE = Path(__file__).resolve().parents[1]
ROOT = HERE.parents[1]
SELLER_ROLES = ("alder", "kestrel")

#: The words the ruling removes from a seller's window, and the shape the v0.1.3 rerun found: the shop's name in the
#: possessive or "its" for the owner's own records ("Kestrel Print's records", "its History card"). The shop's name as a
#: plain label ("Alder Print Co.: your receipt") stays allowed; a seller's profile, card and card-page headers name no shop.
RULING = r"\b(the|this) seller\b|\bthe audience\b|\bthe presenter\b|\bpresenter's\b|\breal deal\b"
SHAPE = r"|\b(Kestrel Print|Alder Print Co\.)['\u2019]s\b|\bits (own )?(History card|records|book|receipt)\b"
BANNED = re.compile(RULING + SHAPE, re.I)
#: What the agent reads (the skill, a tool's description, the recipe) is held to the ruling's words; what reaches the person
#: (a tool's returned lines, the lines the selling process says) is also held to the shape above.
BANNED_READ = re.compile(RULING, re.I)


def clean(text: str, shown: bool = True) -> list[str]:
    """The banned phrases ``text`` holds, with their context, for an assertion message: ``shown``, text that reaches
    the person; otherwise text the agent reads."""
    return [text[max(0, m.start() - 40):m.end() + 40] for m in (BANNED if shown else BANNED_READ).finditer(text)]


def test_the_banned_words_are_caught():
    for bad in ("The seller delivered only 150", "for the audience", "on the presenter's screen",
                "this seller's books", "the only real deal in this run", "Here's Kestrel Print's History card",
                "Kestrel Print's records say", "Alder Print Co.'s own book", "Its History card shows", "its own records"):
        assert clean(bad), bad
    assert not clean("your delivery record says so; the buyer says it paid; a seller's card; "
                     "Kestrel Print: your own History card; Alder Print Co.: your receipt")


@pytest.fixture
def ow(monkeypatch):
    monkeypatch.setenv("CAPSULE_ENGINE", "/bin/true")
    monkeypatch.setenv("ARD_EVIDENCEBOOK", "/nonexistent/evidencebook")
    monkeypatch.setenv("CAPSULECTL_DEAL", "/opt/capsulectl-deal")
    spec = importlib.util.spec_from_file_location("open_windows", HERE / "goose" / "open-windows.py")
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


@pytest.mark.parametrize("role", SELLER_ROLES)
@pytest.mark.parametrize("rail", ("fake", "lightning"))
def test_a_seller_windows_instructions_speak_to_its_owner(ow, role, rail):
    text = ow.instructions(role, rail)
    assert "sell-with-evidence" in text and not clean(text, shown=False), clean(text, shown=False)
    assert "owner: say I for yourself and you for them" in text


def test_the_seller_skill_files_say_none_of_the_words():
    for name in ("SKILL.md", "AGENTS.md"):
        text = (ROOT / "skills" / "sell-with-evidence" / name).read_text()
        assert not clean(text, shown=False), (name, clean(text, shown=False))
    assert "the only deal made in this run (simulated payment, no money moved)" in " ".join(text.split())


def seller_tools() -> list[str]:
    """Every tool a seller's window registers: ``@_tool(...)`` naming alder or kestrel, read from the source."""
    tree = ast.parse((HERE / "desktop_server.py").read_text())
    out = []
    for fn in tree.body:
        if not isinstance(fn, ast.FunctionDef):
            continue
        for d in fn.decorator_list:
            if isinstance(d, ast.Call) and getattr(d.func, "id", "") == "_tool" and any(
                    isinstance(a, ast.Constant) and a.value in SELLER_ROLES for a in d.args):
                out.append(fn.name)
    return out


def test_every_seller_tools_description_says_none_of_the_words():
    tools = seller_tools()
    assert {"ard_seller_activity", "ard_show_card", "ard_show_receipt", "ard_open_receipt_page",
            "ard_open_card_page", "ard_help"} <= set(tools)
    for name in tools:
        doc = getattr(ds, name).__doc__ or ""
        assert not clean(doc, shown=False), (name, clean(doc, shown=False))


def _said_text(node: ast.AST) -> str:
    """The literal text of an argument: a string, or an f-string's literal parts."""
    if isinstance(node, ast.Constant) and isinstance(node.value, str):
        return node.value
    if isinstance(node, ast.JoinedStr):
        return "".join(v.value for v in node.values if isinstance(v, ast.Constant))
    if isinstance(node, ast.BinOp):
        return _said_text(node.left) + _said_text(node.right)
    if isinstance(node, ast.IfExp):
        return _said_text(node.body) + " " + _said_text(node.orelse)
    return ""


def test_every_line_the_selling_process_says_speaks_to_its_owner():
    # what reaches the seller's window from flow.SellerAgent: what it says (say, event), a failed step's name
    # (failed), and a delivery its own check held, said as the refusal's text; its own agent.log (party.log) is not
    # shown and is left as it is
    tree = ast.parse((HERE / "flow.py").read_text())
    agent = next(n for n in tree.body if isinstance(n, ast.ClassDef) and n.name == "SellerAgent")
    # a line said by name (self.say(REOPENED)) is the module constant's text
    consts = {t.id: _said_text(n.value) for n in tree.body if isinstance(n, ast.Assign)
              for t in n.targets if isinstance(t, ast.Name)}
    said = []
    for call in ast.walk(agent):
        if not isinstance(call, ast.Call):
            continue
        f = call.func
        if (isinstance(f, ast.Attribute) and f.attr in ("say", "event", "failed")
                and getattr(f.value, "id", "") == "self") or (isinstance(f, ast.Attribute) and f.attr == "Refused"):
            said += [consts.get(a.id, "") if isinstance(a, ast.Name) else _said_text(a) for a in call.args]
    # the loop's step names, said through self.failed(what, ...), and a reopened window's lines rebuilt from its records
    # (_replay's (mark, line) pairs)
    for t in ast.walk(agent):
        if isinstance(t, ast.Tuple) and len(t.elts) == 2 and isinstance(t.elts[0], ast.Constant):
            said += [_said_text(t.elts[0]), _said_text(t.elts[1])]
    # the event lines it says through flow's helpers, which a reopened window rebuilds with too
    for fn in tree.body:
        if isinstance(fn, ast.FunctionDef) and fn.name in ("paid_line", "delivered_line", "dispute_line"):
            said += [_said_text(n.value) for n in ast.walk(fn) if isinstance(n, ast.Return)]
            said += [_said_text(n.value) for n in ast.walk(fn) if isinstance(n, ast.Assign)]
    text = "\n".join(s for s in said if s)
    assert "your delivery record says so" in text and "your History card" in text and "held by your own check" in text
    assert "your own wallet is not checked here" in text and "asks for your" in text
    assert "window opened again: the lines above are read from your own records" in text
    assert not clean(text), clean(text)


def test_every_line_a_party_says_about_its_books_speaks_to_it():
    # the shared steps a seller's window shows in its activity (Maya's too, where "your" is also hers): answering the
    # adjudicator, entering a ruling, sending the book and its stamp, and a retried step's line
    said = []
    for file, names in (("adjudicator.py", ("answer_requests", "books_sent_line", "send_book", "send_proof_once_witnessed")),
                        ("flow.py", ("enter_rulings",)), ("screens.py", ("trying_again",)), ("party.py", ("wait_checkpoint",))):
        tree = ast.parse((HERE / file).read_text())
        for fn in ast.walk(tree):
            if not (isinstance(fn, ast.FunctionDef) and fn.name in names):
                continue
            for node in ast.walk(fn):
                if isinstance(node, ast.Call) and getattr(node.func, "id", "") == "say":
                    said += [_said_text(a) for a in node.args]
                if isinstance(node, ast.Assign) and any(getattr(t, "id", "") == "what" for t in node.targets):
                    said.append(_said_text(node.value))
                if isinstance(node, ast.Return) and fn.name in ("trying_again", "books_sent_line"):
                    said.append(_said_text(node.value))
    text = "\n".join(s for s in said if s)
    assert "the adjudicator asked for your books" in text and "entered in your records" in text
    assert "the reason is in agent.log" in text and "your checkpoint did not go through" in text
    assert not clean(text) and "this party" not in text, text


@pytest.mark.parametrize("made,real", [(0, False), (1, False), (3, False), (1, True)])
def test_a_sellers_own_lines_say_none_of_the_words(made, real):
    lines = [screens.own_sample_note("kestrel", made, real), screens.seller_credit_note(1000)]
    for line in lines:
        assert not clean(line), clean(line)
    assert "your wallet" in screens.seller_credit_note(1000)


RULED_AGAINST_SELLER = {"as_of": "2026-11-26T05:49:28Z", "rows": [
    {"id": "paid_as_agreed", "status": "agreed", "value": "met", "owed": {"amount_minor": 1000}},
    {"id": "delivered", "status": "ruled", "ruling": {"value": "not_met", "against": "seller"}}]}


class _Party:
    name = "kestrel"

    def report(self, deal_id):
        return {"report": RULED_AGAINST_SELLER}

    def log(self, line):
        pass


@pytest.mark.parametrize("real", [False, True])
def test_a_sellers_receipt_says_you(monkeypatch, real):
    monkeypatch.setattr(receipt, "_proof", lambda p, deal_id, name="": ([], ""))
    monkeypatch.setattr(receipt, "_countersigned", lambda p, deal_id: None)
    monkeypatch.setattr(flow, "delivery_record", lambda p, deal_id: None)
    out = receipt.receipt_text(_Party(), "Kestrel Print", "deal-fedcba9876543210", real=real, seller=True)
    assert out.startswith("Kestrel Print: your receipt for deal fedcba98, from your own records"), out
    assert "the adjudicator ruled it not met, against you" in out
    assert ("What your wallet was credited" in out) == real
    assert not clean(out), clean(out)
    # the buyer's receipt still names the side ruled against
    maya = receipt.receipt_text(_Party(), "Maya", "deal-fedcba9876543210", real=real, seller=False,
                                counterparty="Kestrel Print")
    assert "the adjudicator ruled it not met, against the seller" in maya


class _Agent(flow.SellerAgent):
    def __init__(self, tmp_path):  # no binary: its log and its party only
        self.log, self._lock, self.label, self.name, self.home = [], threading.Lock(), "Kestrel Print", "kestrel", tmp_path
        self.party = type("P", (), {"log": lambda self, line: None, "notes": lambda self, kind: [],
                                    "card_bundle": lambda self, shared: "card.json", "dir": tmp_path / "kestrel",
                                    "wait_checkpoint": lambda self, seconds=0, say=None: {}})()


@pytest.mark.parametrize("opened", [True, False])
def test_the_seller_tools_return_lines_say_none_of_the_words(tmp_path, monkeypatch, opened):
    agent = _Agent(tmp_path)
    agent.say("delivered to the buyer: 150 of 200 badges (your delivery record says so)")
    (tmp_path / "kestrel").mkdir()
    agent._mark("deal-fedcba9876543210", "agree")  # the buyer's agreement it kept: one deal made in this run
    monkeypatch.setattr(ds, "ROLE", "kestrel")
    monkeypatch.setattr(ds, "seller", lambda: agent)
    monkeypatch.setattr(ds, "_own", lambda: (agent.party, "Kestrel Print"))
    monkeypatch.setattr(ds, "_own_deal", lambda: (agent.party, "Kestrel Print", "deal-fedcba9876543210"))
    # Codex's PR review: a card that has not counted the deal yet (it waits for a stamp) still leaves it made in this run
    monkeypatch.setattr(flow, "read_card", lambda b: ({"outcomes": {"of": 10, "held": 10, "did_not_hold": 0,
                                                                    "undecided": 0}}, {"anchor_time": "2026-11-27T21:15:00Z"},
                                                      None))
    monkeypatch.setattr(pages, "card_page", lambda *a, **k: tmp_path / "history.html")
    monkeypatch.setattr(receipt, "receipt_page", lambda *a, **k: tmp_path / "receipt.html")
    monkeypatch.setattr(pages, "open_page", lambda path: opened)
    outs = {"activity": ds.ard_seller_activity(), "card page": ds.ard_open_card_page(),
            "receipt page": ds.ard_open_receipt_page()}
    assert outs["activity"].startswith("Your own profile, keys and records")
    assert "Kestrel Print" not in outs["activity"].splitlines()[0]  # a name the agent is handed is a name it echoes (#456, u263)
    # the card line says which checkpoint it is as of, since it can lag the deal lines above it
    assert f"your History card, as of your checkpoint at {screens.local_time('2026-11-27T21:15:00Z', date=True)}: " in (
        outs["activity"])
    assert "the only deal made in this run (simulated payment, no money moved)" in outs["activity"]
    assert outs["card page"].startswith("Your History card page")
    assert outs["receipt page"].startswith("Kestrel Print: your receipt page")
    for what, out in outs.items():
        assert not clean(out), (what, clean(out))


@pytest.mark.parametrize("finding", [None, "not_countersigned", "self_countersigned", "unverified", "other"])
def test_a_sellers_witness_and_countersign_lines_say_your_book(monkeypatch, finding):
    # the shop's name in the possessive ("Kestrel Print's own book") read as the agent speaking about someone else
    # in the v0.1.3 rerun's seller receipt (#456); the buyer's receipt still names her
    monkeypatch.setattr(receipt.pt, "witnessed", lambda: True)
    cs = None if finding is None else {"finding": finding}
    for name, own in ((receipt.YOU, True), ("Kestrel Print", False)):
        lines = [receipt.countersign_line(cs, name, "the other side"),
                 receipt.witness_line({"status": "verified", "at": "2026-11-29T09:00:00Z"}, name),
                 receipt.witness_line({"status": "failed"}, name), receipt.witness_line({"status": "withheld"}, name),
                 receipt.witness_line({"status": "withheld", "reason": "no witness receipt is held"}, name)]
        text = "\n".join(lines)
        assert ("your" in text and "Kestrel Print's" not in text) if own else ("Kestrel Print's" in text), text
        if own:
            assert not clean(text), clean(text)
    assert receipt.whose(receipt.YOU) == "your" and receipt.whose("Maya") == "Maya's"


def test_a_sellers_ruling_lines_and_help_line_say_none_of_the_words():
    # the lines a seller's window shows for a ruled deal (the buyer-side lines that name the seller to Maya,
    # screens.ruled_for_buyer, are not drawn there) and the one line for a question no tool answers
    report = {"rows": [{"id": "delivered", "status": "ruled", "ruling": {"value": "not_met", "against": "seller"}}]}
    lines = [*screens.ruled_for_seller(report, "2026-11-29T09:00:00Z", None), screens.SELLER_HELP]
    assert any("ruled against you" in x for x in lines) and "your" in screens.SELLER_HELP
    for line in lines:
        assert not clean(line), clean(line)


LAG = ("A ruling above was entered after that checkpoint, and Action State's witness has not taken a later one, so "
       "this card does not count it yet.")


NOT_ON_CARD = "A ruling shown above is not on this card yet, so the card still counts that dispute as open."


@pytest.mark.parametrize("entered,stamped,lags", [
    ("2026-11-27T21:16:00Z", "2026-11-27T21:16:00Z", True), ("2026-11-27T21:14:00Z", "2026-11-27T21:14:00Z", False),
    # entered after the checkpoint, its witness stamp (which came back later) before it: the card still lacks it
    ("2026-11-27T21:16:00Z", "2026-11-27T21:14:00Z", True),
    # entered before the checkpoint, stamped after it: the card has it
    ("2026-11-27T21:14:00Z", "2026-11-27T21:16:00Z", False), ("", "", False)])
def test_the_activity_says_when_the_card_lags_a_ruling(tmp_path, monkeypatch, entered, stamped, lags):  # #474
    agent = _Agent(tmp_path)
    agent.party.notes = lambda kind: ([{"statement": {"deal_id": "deal-fedcba9876543210"}, "committed_at": entered}]
                                      if kind == flow.RULING_ENTERED else [])
    (tmp_path / "kestrel").mkdir()
    monkeypatch.setattr(ds, "ROLE", "kestrel")
    monkeypatch.setattr(ds, "seller", lambda: agent)
    monkeypatch.setattr(flow, "rulings_entered", lambda p: {"deal-fedcba9876543210": stamped})
    monkeypatch.setattr(agent.party, "report", lambda d: {"report": {"rows": []}}, raising=False)
    monkeypatch.setattr(screens, "ruled_for_seller", lambda *a, **k: ["The adjudicator ruled against you."])
    monkeypatch.setattr(flow, "delivery_record", lambda p, d: None)
    monkeypatch.setattr(flow, "read_card", lambda b: ({"outcomes": {"of": 10, "held": 10, "did_not_hold": 0,
                                                                    "undecided": 0}}, {"anchor_time": "2026-11-27T21:15:00Z"},
                                                      None))
    out = ds.ard_seller_activity()
    assert (LAG in out) == lags, out
    assert not clean(out), clean(out)


@pytest.mark.parametrize("received,lags", [
    ({"by_outcome": {"open": 1}}, True),  # the ruling is above, the card still says 1 open and counts none decided
    ({"by_outcome": {"against": 1, "open": 0}}, False),  # the card counts it
    ({"by_outcome": {"against": 1, "open": 1}}, False),  # another dispute is open: not this ruling
    ({}, False)])
def test_the_activity_says_when_the_card_counts_a_dispute_open_beside_its_ruling(tmp_path, monkeypatch, received, lags):  # #727
    agent = _Agent(tmp_path)
    # entered 12:37:14, checkpoint 12:38:00: the time test alone says nothing, but the card did not count the ruling
    agent.party.notes = lambda kind: ([{"statement": {"deal_id": "deal-fedcba9876543210"},
                                        "committed_at": "2026-11-27T21:14:00Z"}] if kind == flow.RULING_ENTERED else [])
    (tmp_path / "kestrel").mkdir()
    monkeypatch.setattr(ds, "ROLE", "kestrel")
    monkeypatch.setattr(ds, "seller", lambda: agent)
    monkeypatch.setattr(flow, "rulings_entered", lambda p: {"deal-fedcba9876543210": "2026-11-27T21:14:30Z"})
    monkeypatch.setattr(agent.party, "report", lambda d: {"report": {"rows": []}}, raising=False)
    monkeypatch.setattr(screens, "ruled_for_seller", lambda *a, **k: ["The adjudicator ruled against you."])
    monkeypatch.setattr(flow, "delivery_record", lambda p, d: None)
    card = {"outcomes": {"of": 11, "held": 10, "did_not_hold": 0, "undecided": 1}, "disputes": {"received": received}}
    monkeypatch.setattr(flow, "read_card", lambda b: (card, {"anchor_time": "2026-11-27T21:15:00Z"}, None))
    out = ds.ard_seller_activity()
    assert (NOT_ON_CARD in out) == lags and LAG not in out, out
    assert not clean(out), clean(out)


def test_a_ruling_whose_report_cannot_be_read_does_not_hide_another_rulings_lag(tmp_path, monkeypatch):  # #727, Codex
    agent = _Agent(tmp_path)
    agent.party.notes = lambda kind: ([{"statement": {"deal_id": d}, "committed_at": "2026-11-27T21:14:00Z"}
                                       for d in ("deal-aaaaaaaaaaaaaaaa", "deal-bbbbbbbbbbbbbbbb")]
                                      if kind == flow.RULING_ENTERED else [])
    (tmp_path / "kestrel").mkdir()
    monkeypatch.setattr(ds, "ROLE", "kestrel")
    monkeypatch.setattr(ds, "seller", lambda: agent)
    monkeypatch.setattr(flow, "rulings_entered", lambda p: {"deal-aaaaaaaaaaaaaaaa": "2026-11-27T21:14:30Z",
                                                            "deal-bbbbbbbbbbbbbbbb": "2026-11-27T21:14:30Z"})

    def report(deal_id):
        if deal_id == "deal-aaaaaaaaaaaaaaaa":
            raise ds.pt.Refused("no report")
        return {"report": {"rows": []}}
    monkeypatch.setattr(agent.party, "report", report, raising=False)
    monkeypatch.setattr(screens, "ruled_for_seller", lambda *a, **k: ["The adjudicator ruled against you."])
    monkeypatch.setattr(flow, "delivery_record", lambda p, d: None)
    card = {"outcomes": {"of": 11, "held": 9, "did_not_hold": 1, "undecided": 1},
            "disputes": {"received": {"by_outcome": {"against": 1, "open": 1}}}}
    monkeypatch.setattr(flow, "read_card", lambda b: (card, {"anchor_time": "2026-11-27T21:15:00Z"}, None))
    out = ds.ard_seller_activity()
    assert NOT_ON_CARD in out, out


def test_the_buyer_is_told_to_search_before_asking_the_limit():  # #476
    skill = (ROOT / "skills/buy-with-evidence/SKILL.md").read_text()
    assert "never ask about a limit before the search has run" in " ".join(skill.split())
    doc = " ".join(ds.ard_set_limit.__doc__.split())
    assert "Never before the search" in doc and "call ard_find_sellers and show the sellers it found first" in doc


def test_the_lag_line_is_not_printed_when_no_ruling_line_was_shown(tmp_path, monkeypatch):  # #474, Codex round 1
    agent = _Agent(tmp_path)
    agent.party.notes = lambda kind: [{"statement": {"deal_id": "deal-fedcba9876543210"}, "committed_at": "2026-11-27T21:16:00Z"}]
    (tmp_path / "kestrel").mkdir()
    monkeypatch.setattr(ds, "ROLE", "kestrel")
    monkeypatch.setattr(ds, "seller", lambda: agent)
    monkeypatch.setattr(flow, "rulings_entered", lambda p: {"deal-fedcba9876543210": "2026-11-27T21:16:00Z"})

    def refused(deal_id):
        raise ds.pt.Refused("no report")
    monkeypatch.setattr(agent.party, "report", refused, raising=False)
    monkeypatch.setattr(flow, "read_card", lambda b: ({"outcomes": {"of": 10, "held": 10, "did_not_hold": 0,
                                                                    "undecided": 0}}, {"anchor_time": "2026-11-27T21:15:00Z"},
                                                      None))
    out = ds.ard_seller_activity()
    assert "its report could not be read" in out and LAG not in out, out
    assert not ds._later("2026-11-27T21:16:00", "2026-11-27T21:15:00Z")  # a time with no zone is never compared


#: #826: the hand run of PR 825 (Run 8): Kestrel's card said "0 open" after Maya's dispute had reached Kestrel, and the
#: reply gave no as-of time. Both seller card tools print the card's as-of time beside the shop's own dated lines, and the
#: sellers' shared first message (test_recipes) has every card reply say it; #827: the activity also has the publish time.
CHECKPOINT = "2026-11-27T21:15:00Z"


@pytest.mark.parametrize("tool", ["activity", "card"])
@pytest.mark.parametrize("role", SELLER_ROLES)
def test_both_seller_card_tools_give_the_cards_as_of_time_and_the_activity_the_publish_time(tmp_path, monkeypatch, tool, role):
    from types import SimpleNamespace
    agent = _Agent(tmp_path)
    agent.name, agent.label = role, ds.SELLERS[role]["label"]
    real = agent.party
    # the line flow.SellerAgent.advertise itself gives the window's log, with its clock time (its signing stubbed, as
    # test_seed_hosted does)
    agent.party = SimpleNamespace(notes=lambda kind: [1], node=None, key_id="0" * 64)
    monkeypatch.setattr(flow.cm, "build", lambda node, settings: ({"lcap": {"policy_uri": "p.json"}}, b"{}"))
    monkeypatch.setattr(flow.ard, "commitment_octets", lambda doc: b"{}")
    agent.advertise()
    agent.party = real
    agent.party.dir = tmp_path / role
    agent.party.dir.mkdir()
    agent._mark("deal-fedcba9876543210", "dispute")  # kept after the card's checkpoint: the card says 0 open
    agent.say(flow.dispute_line("deal-fedcba9876543210"))
    monkeypatch.setattr(ds, "ROLE", role)
    monkeypatch.setattr(ds, "seller", lambda: agent)
    monkeypatch.setattr(ds, "_own", lambda: (agent.party, agent.label))
    card = {"outcomes": {"of": 11, "held": 10, "did_not_hold": 0, "undecided": 1},
            "disputes": {"received": {"of": 0, "by_outcome": {"of": 0, "open": 0}}}}
    monkeypatch.setattr(flow, "read_card", lambda b: (card, {"anchor_time": CHECKPOINT}, None))
    out = ds.ard_seller_activity() if tool == "activity" else ds.ard_show_card()
    assert "REFUSED" not in out, out
    assert f"as of your checkpoint at {screens.local_time(CHECKPOINT, date=True)}" in out, out
    # both tools show the dispute's own time beside the card's, to compare (Sherlock2 on PR 831: Run 8 asks for the card)
    assert re.search(r"^  \d\d:\d\d:\d\d \S+  dispute received: ", out, re.M), out
    if tool == "activity":
        assert re.search(r"^  \d\d:\d\d:\d\d \S+  your shop published its offer at ", out, re.M), out
    assert not clean(out), clean(out)


def test_a_sellers_card_with_no_dispute_shows_no_dispute_line(tmp_path, monkeypatch):
    agent = _Agent(tmp_path)
    monkeypatch.setattr(ds, "ROLE", "kestrel")
    monkeypatch.setattr(ds, "seller", lambda: agent)
    monkeypatch.setattr(ds, "_own", lambda: (agent.party, agent.label))
    monkeypatch.setattr(flow, "read_card", lambda b: ({"outcomes": {"of": 10, "held": 10, "did_not_hold": 0, "undecided": 0}},
                                                      {"anchor_time": CHECKPOINT}, None))
    out = ds.ard_show_card()
    assert "REFUSED" not in out and "dispute received" not in out, out


def test_a_sellers_card_shows_only_its_latest_dispute_it_took(tmp_path, monkeypatch):  # Codex, PR round 4
    import os
    agent = _Agent(tmp_path)
    (tmp_path / "kestrel").mkdir()
    agent.say("deal agreed: 1,000 msat for 200 badges, dispute received: as the buyer wrote it")  # not a dispute
    for deal_id, at, value in (("deal-aaaaaaaa00000000", 1_795_000_000, ""), ("deal-bbbbbbbb00000000", 1_795_000_100, ""),
                               ("deal-cccccccc00000000", 1_795_000_200, "rejected")):
        agent._mark(deal_id, "dispute", value)
        os.utime(tmp_path / "kestrel" / "handled" / f"{deal_id}.dispute", (at, at))
    monkeypatch.setattr(ds, "ROLE", "kestrel")
    monkeypatch.setattr(ds, "_own", lambda: (agent.party, agent.label))
    monkeypatch.setattr(flow, "read_card", lambda b: ({"outcomes": {"of": 10, "held": 10, "did_not_hold": 0, "undecided": 0}},
                                                      {"anchor_time": CHECKPOINT}, None))
    out = ds.ard_show_card()
    lines = [line for line in out.splitlines() if "dispute received" in line]
    assert lines == [f"  {flow._clock(1_795_000_100)}  {flow.dispute_line('deal-bbbbbbbb00000000')}"], out
    assert "REFUSED" not in out, out


def test_a_mark_is_written_whole(tmp_path, monkeypatch):  # Codex, PR round 5: no empty "rejected" mark is ever seen
    import wire
    agent = _Agent(tmp_path)
    (tmp_path / "kestrel").mkdir()
    seen = []
    monkeypatch.setattr(wire, "write_atomic", lambda path, data: seen.append((path.name, data)))
    agent._mark("deal-fedcba9876543210", "dispute", "rejected")
    assert seen == [("deal-fedcba9876543210.dispute", b"rejected")]
