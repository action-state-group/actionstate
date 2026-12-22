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

#: The scripts whose argparse help the operator skill is checked against, and the two shell scripts, whose options
#: are read from their own text.
PY_SCRIPTS = {"demo.py": "demo.py", "countersigner.py": "countersigner.py", "goose/open-windows.py": "goose/open-windows.py",
              "testbed.py": "testbed.py"}
SH_SCRIPTS = {"setup.sh": "setup.sh", "testbed.sh": "testbed.sh"}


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
    """Tools the text names that no window of its audience offers, and limit parameters the msat registration lacks."""
    problems = [f"names {t}, which no window of its audience registers" for t in sorted(tools_named(text) - set(offered))]
    named = {p for p in LIMIT_PARAMS if p in text}
    for t in sorted(LIMIT_TOOLS & tools_named(text)):
        for p in sorted(named - set(msat.get(t, ()))):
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


def test_the_check_sees_a_tool_no_window_offers_and_a_wrong_parameter():
    offered = {"ard_assess": (), "ard_find_sellers": ("ask", "per_order_msat")}
    assert tool_problems("call `ard_assess`", offered, offered) == []
    assert tool_problems("call `ard_assess` then `ard_rank`", offered, offered) == [
        "names ard_rank, which no window of its audience registers"]
    assert tool_problems("`ard_find_sellers` with `weekly_msat`", offered, offered) == [
        "names weekly_msat for ard_find_sellers, which the msat registration does not take"]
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
    """The options the script itself offers: argparse's ``--help`` for a Python script, the option words of a shell one."""
    if script in SH_SCRIPTS:
        return flags_named((HERE / script).read_text())
    return set(re.findall(r"(?m)^\s+(?:-\w, )?(--[a-z][a-z-]*)", live_help(script)))


def row_script(row: str) -> str | None:
    found = [s for s in (*PY_SCRIPTS, *SH_SCRIPTS) if re.search(rf"(?<![\w/.-]){re.escape(s)}(?![\w.])", row)]
    return max(found, key=len) if found else None


def flag_problems(section: str, flags_of=live_flags) -> list[str]:
    """A flag a command row names that its script lacks, and a flag a Python script offers that no row of it names."""
    rows = [r for r in section.splitlines() if r.startswith("| ") and not r.startswith("| To ") and not r.startswith("|---")]
    named: dict[str, set[str]] = {}
    problems = []
    for row in rows:
        for script in {s for s in (*PY_SCRIPTS, *SH_SCRIPTS) if re.search(rf"(?<![\w/.-]){re.escape(s)}(?![\w.])", row)}:
            named.setdefault(script, set()).update(flags_named(row))
    for script, flags in sorted(named.items()):
        problems += [f"{script}: names {f}, which the script lacks" for f in sorted(flags - flags_of(script) - {"--help"})]
    for script in sorted(PY_SCRIPTS):
        problems += [f"{script}: offers {f}, which the skill does not name"
                     for f in sorted(flags_of(script) - named.get(script, set()) - {"--help"})]
    return problems


def test_the_operator_skill_names_the_flags_the_scripts_offer():
    text = (SKILLS / "ard-operator" / "SKILL.md").read_text()
    assert flag_problems(_commands_section(text)) == []


def test_the_operator_skill_names_every_subcommand_the_scripts_take():
    section = _commands_section((SKILLS / "ard-operator" / "SKILL.md").read_text())
    for script, words in {"demo.py": ("seed", "run", "reset"), "countersigner.py": ("up", "down"),
                          "testbed.py": ("up", "reopen", "down", "env")}.items():
        help_text = live_help(script)
        for w in words:
            assert re.search(rf"[{{,]{w}[,}}]", help_text), f"{script} no longer takes {w}"
            assert w in section, f"the skill does not name {script} {w}"


def test_the_flag_check_sees_a_missing_and_an_extra_flag():
    fake = {"demo.py": {"--rail", "--auto"}, "countersigner.py": set(), "goose/open-windows.py": set(), "testbed.py": set(),
            "setup.sh": set(), "testbed.sh": set()}
    ok = "| Run | `demo.py run [--rail x] [--auto]` |"
    assert flag_problems(ok, fake.__getitem__) == []
    assert flag_problems("| Run | `demo.py run [--rail x]` |", fake.__getitem__) == [
        "demo.py: offers --auto, which the skill does not name"]
    assert flag_problems("| Run | `demo.py run [--rail x] [--auto] [--bogus]` |", fake.__getitem__) == [
        "demo.py: names --bogus, which the script lacks"]
