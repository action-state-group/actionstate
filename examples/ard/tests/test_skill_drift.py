# SPDX-License-Identifier: Apache-2.0
"""The demo's skills name only tools and flags the demo has (evidencebook#1799, REQUIREMENT.md R3).

The buyer, seller and adjudicator skills (skills/buy-with-evidence, sell-with-evidence, adjudicate-deal) name the
``ard_*`` tools of the window each serves; the operator skill (skills/ard-operator) names the commands and flags
RUNBOOK.md has a person type. Each name is read from the demo itself: the tools by listing what each role's MCP
server registers (the probe of test_approval.py, per role and scenario), the flags from the scripts' own ``--help``.
"""
import json
import os
import re
import subprocess
import sys
from functools import lru_cache
from pathlib import Path

import pytest

HERE = Path(__file__).resolve().parents[1]
ROOT = HERE.parents[1]
SKILLS = ROOT / "skills"

#: The windows each agent skill serves, as (role, scenario): scenario B's buyer and sellers ask and counter, so the
#: buy and sell skills name those tools too (ard_ask_offer, ard_counter, ...).
AUDIENCE = {
    "buy-with-evidence": [("maya", "a"), ("becket", "b")],
    "sell-with-evidence": [("alder", "a"), ("kestrel", "a"), ("tallbrook", "b"), ("sparrow", "b")],
    "adjudicate-deal": [("adjudicator", "a")],
}
#: The dollar run renames the two limit tools' parameters (desktop_server._limit_tool); the skills name the msat ones,
#: which the Lightning (msat) registration has as written.
LIMIT_PARAMS = {"per_order_msat", "weekly_msat"}
LIMIT_TOOLS = {"ard_find_sellers", "ard_set_limit"}

LIST = """
import anyio, json
from mcp.client.client import Client
import desktop_server as ds
async def run():
    async with Client(ds.server, mode="legacy") as c:
        return {t.name: sorted(t.input_schema.get("properties", {})) for t in (await c.list_tools()).tools}
print(json.dumps(anyio.run(run)))
"""

#: The operator commands the skill names: argparse scripts (their ``--help`` is the reference) and shell scripts
#: (the options of their own ``case`` block, less the ones the script sets for itself).
PY_SCRIPTS = ("demo.py", "countersigner.py", "goose/open-windows.py", "testbed.py")
SH_SCRIPTS = ("setup.sh", "testbed.sh")
SH_INTERNAL = {"--continue"}  # setup.sh's hand-over to the checkout's own copy, set by the script itself
#: testbed.sh takes ``--main`` itself and hands every other argument to ``testbed.py up``.
TESTBED_SH_OWN = {"--main"}

def _env(**extra):
    env = {**os.environ, "ARD_EVIDENCEBOOK": os.environ.get("ARD_EVIDENCEBOOK", str(ROOT)),
           "PYTHONPATH": os.pathsep.join([str(HERE), *sys.path])}
    for k in ("ARD_ROLE", "ARD_RAIL", "ARD_SCENARIO"):
        env.pop(k, None)
    env.update(extra)
    return env


@lru_cache(maxsize=None)
def registered(role: str, scenario: str, rail: str = "ucp") -> dict[str, tuple[str, ...]]:
    """What ``role``'s window offers its agent: tool name -> parameter names."""
    run = subprocess.run([sys.executable, "-c", LIST], cwd=HERE, stdin=subprocess.DEVNULL, capture_output=True, text=True,
                         timeout=120, env=_env(ARD_ROLE=role, ARD_RAIL=rail, ARD_SCENARIO=scenario))
    assert run.returncode == 0, run.stderr
    return {k: tuple(v) for k, v in json.loads(run.stdout).items()}


def tools_named(text: str) -> set[str]:
    """The ``ard_*`` tool names a skill text uses (not the tail of a longer word such as ``standard_history``)."""
    return set(re.findall(r"(?<![A-Za-z0-9_])ard_[a-z_]+", text))


def tool_problems(text: str, offered: dict[str, tuple[str, ...]], msat: dict[str, tuple[str, ...]]) -> list[str]:
    """Tools the text names that no window of its audience offers; amount parameters (``*_msat``, ``*_usd``) it names that no
    registration of its audience has; and a limit tool it names with a limit parameter the msat registration does not take."""
    problems = [f"names {t}, which no window of its audience registers" for t in sorted(tools_named(text) - set(offered))]
    known = {p for params in (*offered.values(), *msat.values()) for p in params}
    named = set(re.findall(r"`([a-z]+(?:_[a-z]+)*_(?:msat|usd))`", text))
    problems += [f"names parameter {p}, which no registration of its audience has" for p in sorted(named - known)]
    for t in sorted(LIMIT_TOOLS & tools_named(text)):
        for p in sorted((named & LIMIT_PARAMS) - set(msat.get(t, ()))):
            problems.append(f"names {p} for {t}, which the msat registration does not take")
    return problems


@pytest.mark.parametrize("skill", sorted(AUDIENCE))
def test_an_agent_skill_names_only_tools_its_windows_offer(skill):
    offered: dict[str, tuple[str, ...]] = {}
    msat: dict[str, tuple[str, ...]] = {}
    for role, scenario in AUDIENCE[skill]:
        offered |= registered(role, scenario)
        msat |= registered(role, scenario, "fake")
    assert tool_problems((SKILLS / skill / "SKILL.md").read_text(), offered, msat) == []
    # the dollar run (the default) offers the same limit tools under their renamed parameters (desktop_server._limit_tool)
    for tool in LIMIT_TOOLS & offered.keys():
        assert {p.replace("_msat", "_usd") for p in msat[tool] if p in LIMIT_PARAMS} <= set(offered[tool]), tool


def test_the_check_sees_a_tool_no_window_offers_and_a_wrong_parameter():
    offered = {"ard_assess": (), "ard_find_sellers": ("ask", "per_order_msat", "weekly_msat")}
    msat_only = {"ard_find_sellers": ("ask", "per_order_msat")}
    assert tool_problems("call `ard_assess`", offered, offered) == []
    assert tool_problems("call `ard_assess` then `ard_rank`", offered, offered) == [
        "names ard_rank, which no window of its audience registers"]
    assert tool_problems("`ard_find_sellers` with `weekly_msat`", offered, msat_only) == [
        "names weekly_msat for ard_find_sellers, which the msat registration does not take"]
    assert tool_problems("`ard_find_sellers` with `per_ordr_msat`", offered, offered) == [
        "names parameter per_ordr_msat, which no registration of its audience has"]
    assert tools_named("a standard_history card and ard_pay") == {"ard_pay"}


# -- the operator skill --------------------------------------------------------------------------------------------------

def _commands_section(text: str) -> str:
    return text.split("\n## Commands\n", 1)[1].split("\n## ", 1)[0]


def flags_named(text: str) -> set[str]:
    return set(re.findall(r"(?<![\w-])--[a-z][a-z-]*", text))


@lru_cache(maxsize=None)
def live_help(script: str) -> str:
    run = subprocess.run([sys.executable, str(HERE / script), "--help"], cwd=HERE, stdin=subprocess.DEVNULL, capture_output=True,
                         text=True, timeout=120, env=_env())
    assert run.returncode == 0, run.stderr
    return run.stdout


def live_flags(script: str) -> set[str]:
    """The options a script offers: argparse's ``--help`` for a Python script, the ``case`` arms of a shell one."""
    if script == "setup.sh":
        return set(re.findall(r"(?m)^\s+(?:-h\|)?(--[a-z][a-z-]*)\)", (HERE / script).read_text())) - SH_INTERNAL
    if script == "testbed.sh":
        return TESTBED_SH_OWN | live_flags("testbed.py")
    return set(re.findall(r"(?m)^\s+(?:-\w, )?(--[a-z][a-z-]*)", live_help(script)))


def live_choices(script: str) -> dict[str, set[str]]:
    """``{"": subcommands, "--rail": values, ...}``: each choice list argparse's usage shows as ``{a,b}``."""
    out: dict[str, set[str]] = {}
    for opt, group in re.findall(r"(?:(--[a-z][a-z-]*) )?\{([a-z,]+)\}", live_help(script).split("\n\n", 1)[0]):
        out[opt] = set(group.split(","))
    return out


def rows_of(section: str) -> list[str]:
    return [r for r in section.splitlines() if r.startswith("| ") and not r.startswith("| To ") and not r.startswith("|---")]


def row_scripts(row: str) -> list[str]:
    return [s for s in (*PY_SCRIPTS, *SH_SCRIPTS) if re.search(rf"(?<![\w/.-]){re.escape(s)}(?![\w.])", row)]


def words_after(row: str, script: str, option: str = "") -> set[str]:
    """The ``a|b|c`` word list that follows ``script`` (its subcommands) or ``script ... option`` (its values) in a row."""
    lead = re.escape(script) + (rf"[^`]*?{re.escape(option)}" if option else "")
    return {w for m in re.findall(lead + r"\s+([a-z]+(?:\\?\|[a-z]+)*)", row) for w in re.split(r"\\?\|", m)}


def flag_problems(section: str, flags_of=live_flags) -> list[str]:
    """A flag a row names that its script lacks; a flag a script offers that no row of it names; a script no row names."""
    named: dict[str, set[str]] = {}
    for row in rows_of(section):
        for script in row_scripts(row):
            named.setdefault(script, set()).update(flags_named(row))
    problems = [f"{s}: no row names it" for s in (*PY_SCRIPTS, *SH_SCRIPTS) if s not in named]
    for script, flags in sorted(named.items()):
        problems += [f"{script}: names {f}, which the script lacks" for f in sorted(flags - flags_of(script) - {"--help"})]
        problems += [f"{script}: offers {f}, which the skill does not name" for f in sorted(flags_of(script) - flags - {"--help"})]
    return problems


#: Option values the skill names as a placeholder, not one by one (``--only <window>``).
PLACEHOLDER = {("goose/open-windows.py", "--only")}


def choice_problems(section: str, choices_of=live_choices) -> list[str]:
    """The subcommands and the option values the rows name for a script, against the ones its usage line lists."""
    problems = []
    for script in (*PY_SCRIPTS, "testbed.sh"):
        rows = [r for r in rows_of(section) if script in row_scripts(r)]
        live_of = choices_of("testbed.py" if script == "testbed.sh" else script)
        for opt, live in sorted(live_of.items()):
            # testbed.sh's commands are testbed.py's, which the testbed.py row names
            if (script, opt) in PLACEHOLDER or (script == "testbed.sh" and opt == ""):
                continue
            named = set().union(*(words_after(r, script, opt) for r in rows)) if rows else set()
            what = opt or "command"
            problems += [f"{script} {what}: the skill does not name {w}" for w in sorted(live - named)]
            problems += [f"{script} {what}: names {w}, which the script does not take" for w in sorted(named - live)]
    return problems


#: Flags that belong to one subcommand: the row naming the flag must name that subcommand (``--end-of-run`` is reset's).
SUBCOMMAND_FLAGS = {"--end-of-run": "reset"}


def subcommand_flag_problems(section: str) -> list[str]:
    return [f"`{row.split('|')[2].strip()}` names {flag} without {sub}" for row in rows_of(section)
            for flag, sub in SUBCOMMAND_FLAGS.items() if flag in row and not re.search(rf"demo\.py {sub}\b", row)]


def test_a_subcommand_flag_stays_on_its_subcommand():
    section = _commands_section((SKILLS / "ard-operator" / "SKILL.md").read_text())
    assert subcommand_flag_problems(section) == []
    assert subcommand_flag_problems("| Seed | `demo.py seed --end-of-run` |") == ["``demo.py seed --end-of-run`` names --end-of-run without reset"]


def test_the_operator_skill_names_the_flags_the_scripts_offer():
    text = (SKILLS / "ard-operator" / "SKILL.md").read_text()
    assert flag_problems(_commands_section(text)) == []


def test_the_operator_skill_names_every_subcommand_and_rail_the_scripts_take():
    text = (SKILLS / "ard-operator" / "SKILL.md").read_text()
    assert choice_problems(_commands_section(text)) == []


def test_the_flag_check_sees_a_missing_extra_and_unlisted_script():
    fake = {s: set() for s in (*PY_SCRIPTS, *SH_SCRIPTS)} | {"demo.py": {"--rail", "--auto"}}
    ok = "| Run | `demo.py run [--rail x] [--auto]` |"
    only_demo = [f"{s}: no row names it" for s in (*PY_SCRIPTS, *SH_SCRIPTS) if s != "demo.py"]
    assert flag_problems(ok, fake.__getitem__) == only_demo
    assert flag_problems("| Run | `demo.py run [--rail x]` |", fake.__getitem__) == [
        *only_demo, "demo.py: offers --auto, which the skill does not name"]
    assert flag_problems("| Run | `demo.py run [--rail x] [--auto] [--bogus]` |", fake.__getitem__) == [
        *only_demo, "demo.py: names --bogus, which the script lacks"]


def test_the_choice_check_sees_a_wrong_subcommand_and_rail():
    live = {"demo.py": {"": {"seed", "run"}, "--rail": {"ucp", "fake"}}}
    only = lambda script: live.get(script, {})  # noqa: E731
    ok = "| Run | `demo.py seed\\|run [--rail ucp\\|fake]` |"
    assert choice_problems(ok, only) == []
    assert choice_problems("| Run | `demo.py bogus [--rail ucp\\|fake]` |", only) == [
        "demo.py command: the skill does not name run", "demo.py command: the skill does not name seed",
        "demo.py command: names bogus, which the script does not take"]
    assert choice_problems("| Run | `demo.py seed\\|run [--rail ucp\\|bogus]` |", only) == [
        "demo.py --rail: the skill does not name fake", "demo.py --rail: names bogus, which the script does not take"]


def test_the_operator_skill_covers_ucp_show_as_the_module_documents_it():
    """``python -m ucp.show`` (RUNBOOK-UCP.md) has no argparse: its subcommands and flag are its docstring's usage lines."""
    doc = (HERE / "ucp" / "show.py").read_text().split('"""')[1]
    subs = set(re.findall(r"(?m)^    python -m ucp\.show ([a-z]+)", doc))
    flags = flags_named(doc.split("Run from")[0])
    row = next(r for r in rows_of(_commands_section((SKILLS / "ard-operator" / "SKILL.md").read_text())) if "ucp.show" in r)
    assert subs == {"profile", "search", "checkout", "record", "order", "steps"}
    assert subs == words_after(row, "ucp.show"), "the skill's ucp.show subcommands differ from the module's usage"
    assert flags <= flags_named(row), "the skill's ucp.show row lacks a flag the module documents"
    assert "RUNBOOK-UCP.md" in (SKILLS / "ard-operator" / "SKILL.md").read_text()
