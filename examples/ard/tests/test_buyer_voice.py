# SPDX-License-Identifier: Apache-2.0
"""Maya's owner types in Maya's window, so her agent and her tools speak to them as "you" or "she" (evidencebook-skills#604,
the buyer side of #456; "presenter" is our word, not the person's, #304): no tool's description, no line a tool returns
and no text a tool prints says "the presenter" or "the audience". The adjudicator's tool says it "rules without a
person" (#570's words), never "on its own, with no person". Checked on the source: Maya's tool descriptions, the text
literals her tools say, the words the demo keeps in one place (``desktop_server.py``, ``screens.py``), and the buyer
skill her agent reads (``skills/buy-with-evidence/SKILL.md`` and its byte-identical ``AGENTS.md``). No binary is run."""
from __future__ import annotations

import ast
import re
from pathlib import Path

import desktop_server as ds
import screens

HERE = Path(__file__).resolve().parents[1]
BANNED = re.compile(r"\b(the|a|an) presenter\b|\bpresenters?['’]?s?\b|\b(the|an?) audience\b|\baudiences?\b", re.I)


def clean(text: str) -> list[str]:
    """The banned words ``text`` holds, with their context, for an assertion message."""
    return [text[max(0, m.start() - 40):m.end() + 40] for m in BANNED.finditer(text)]


def test_the_banned_words_are_caught():
    for bad in ("until the presenter answers it", "the presenter declined it", "the presenter's pick", "for the audience",
                "A Presenter"):
        assert clean(bad), bad
    assert not clean("until Maya answers it; she declined it; your pick decides who is paid")


def maya_tools() -> list[ast.FunctionDef]:
    """Every function registered with ``@_tool(...)`` naming maya, read from the source (a tool she shares with the
    sellers is hers too)."""
    out = []
    for fn in ast.parse((HERE / "desktop_server.py").read_text()).body:
        if not isinstance(fn, ast.FunctionDef):
            continue
        for d in fn.decorator_list:
            if isinstance(d, ast.Call) and getattr(d.func, "id", "") == "_tool" and any(
                    isinstance(a, ast.Constant) and a.value == "maya" for a in d.args):
                out.append(fn)
            elif isinstance(d, ast.Name) and d.id == "_limit_tool":  # Maya's two limit tools (dollar parameters on the dollar run)
                out.append(fn)
    return out


def _strings(node: ast.AST) -> list[str]:
    """Every string literal under ``node``, an f-string's literal parts included."""
    return [n.value for n in ast.walk(node) if isinstance(n, ast.Constant) and isinstance(n.value, str)]


def test_every_maya_tools_description_says_neither_word():
    tools = maya_tools()
    names = {fn.name for fn in tools}
    assert {"ard_find_sellers", "ard_set_limit", "ard_assess", "ard_pick", "ard_pay", "ard_dispute",
            "ard_confirm_received", "ard_show_limit", "ard_open_receipt_page"} <= names, names
    for name in names:
        doc = getattr(ds, name).__doc__ or ""
        assert not clean(doc), (name, clean(doc))
    # ard_pay's description is the step text its decorator formats (the function's docstring is not what the agent reads)
    for rail in ("real Lightning rail: THIS MOVES REAL MONEY", "SIMULATED rail: no money moves"):
        assert not clean(ds._PAY.format(rail=rail)), clean(ds._PAY)
    assert "until Maya answers it (Pay or Cancel" in ds._PAY


def test_every_text_a_maya_tool_says_says_neither_word():
    # the literals in the tools' own bodies: what they print, refuse with or tell the agent
    for fn in maya_tools():
        for text in _strings(fn):
            assert not clean(text), (fn.name, clean(text))


def test_the_words_the_tools_keep_in_one_place_say_neither_word():
    for table in (ds.NOT_YES, ds.RECEIVED_NOT_YES, ds.HELD_NOT_YES, ds.DISPUTE_NOT_YES):
        for how, text in table.items():
            assert not clean(text), (how, clean(text))
    assert ds.NOT_YES[ds.NO] == "You chose Cancel"
    assert not clean(screens.ASSESSMENT_NOTE) and screens.ASSESSMENT_NOTE.startswith("the agent's assessment of each seller; your pick")
    # the module-level text of both files: the demo's own constants (comments are not text a tool says or reads)
    for file in ("desktop_server.py", "screens.py"):
        tree = ast.parse((HERE / file).read_text())
        for node in tree.body:
            if isinstance(node, ast.Assign):
                for text in _strings(node):
                    assert not clean(text), (file, clean(text))
        assert not clean(ast.get_docstring(tree) or ""), (file, clean(ast.get_docstring(tree)))


def test_the_adjudicator_tools_say_it_rules_without_a_person():
    doc = " ".join(ds.ard_case.__doc__.split())
    assert "The adjudicator rules without a person" in doc and "on its own, with no person" not in doc, doc
    source = (HERE / "desktop_server.py").read_text()
    assert "(it rules without a person: evidencebook-skills#416)" in source and "rules on its own" not in source


SKILL_DIR = HERE.parents[1] / "skills" / "buy-with-evidence"


def test_the_buyer_skill_text_says_neither_word():
    # the skill is what Maya's agent reads: it calls her owner "the person", never "the presenter" or "the audience"
    for name in ("SKILL.md", "AGENTS.md"):
        text = (SKILL_DIR / name).read_text()
        assert "the person's approval dialog" in text and "the person's screen" in text, name
        assert not clean(text), (name, clean(text))
    assert (SKILL_DIR / "SKILL.md").read_bytes() == (SKILL_DIR / "AGENTS.md").read_bytes()


def test_no_tool_line_in_the_buyers_window_names_her_or_speaks_of_her_665():
    """#665 (Sherlock2): every line Maya's own window shows speaks to the person in the second person."""
    import ast
    import re
    from pathlib import Path
    pat = re.compile(r"Maya chose|Maya did not|Maya's (statement|side|answer|deal|name|books)|Maya already|Maya disputed|Maya has|Maya ordered|"
                     r"she can |she received|she paid|Her receipt|her deals|the buyer's wallet|this buyer's books")
    for name in ("desktop_server.py", "buyer.py"):
        tree = ast.parse((Path(__file__).parent.parent / name).read_text())
        docs = {id(n.body[0].value) for n in ast.walk(tree) if isinstance(n, (ast.Module, ast.FunctionDef, ast.ClassDef))
                and n.body and isinstance(n.body[0], ast.Expr) and isinstance(getattr(n.body[0], "value", None), ast.Constant)}
        for n in ast.walk(tree):
            if isinstance(n, ast.Constant) and isinstance(n.value, str) and id(n) not in docs:
                assert not pat.search(n.value), (name, n.lineno, n.value)


def test_no_f_string_label_built_from_name_reaches_the_buyer_671():
    """#671: a line that starts ``{name}: `` is a seller's own label (its label is the window's name); the one place that
    builds it is ``_labelled``, which drops it for Maya. The literal scan above cannot see such a label."""
    import ast
    from pathlib import Path
    tree = ast.parse((Path(__file__).parent.parent / "desktop_server.py").read_text())
    inside = {id(n) for f in ast.walk(tree) if isinstance(f, ast.FunctionDef) and f.name == "_labelled" for n in ast.walk(f)}
    # an f-string chosen only when ``ROLE in SELLERS`` is a seller's line too
    inside |= {id(n.body) for n in ast.walk(tree) if isinstance(n, ast.IfExp) and ast.unparse(n.test) == "ROLE in SELLERS"}
    for n in ast.walk(tree):
        if not (isinstance(n, ast.JoinedStr) and len(n.values) >= 2 and id(n) not in inside):
            continue
        first, second = n.values[0], n.values[1]
        assert not (isinstance(first, ast.FormattedValue) and isinstance(first.value, ast.Name) and first.value.id == "name"
                    and isinstance(second, ast.Constant) and str(second.value).startswith(":")), (n.lineno, ast.unparse(n))
