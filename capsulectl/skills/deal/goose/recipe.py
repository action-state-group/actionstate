#!/usr/bin/env python3
"""Print the goose:// link that opens a Goose Desktop window set up to follow the deal skill.

    python3 capsulectl/skills/deal/goose/recipe.py --profile-dir DIR [--print-json]

The recipe's instructions are the text of SKILL.md (a host loads the skill's entry file; the agent opens the reference
files itself, as the skill tells it to) and the deal profile the agent uses. Its one extension is Goose's built-in `developer` extension (shell and file tools), the
way the agent runs `capsulectl`. The recipe sets no environment: the person starts Goose with the variables RUNBOOK.md
names, which the `developer` extension's shell inherits. Claude Code ACP, the provider RUNBOOK.md names, is given only the
recipe's first message, not its instructions (as in examples/ard/goose), so that message tells the agent to read SKILL.md. Same link shape as examples/ard/goose/open-windows.py: base64url
JSON without "=" padding (Goose Desktop 1.59.2 opens a blank window for a link whose config ends in "=").
"""
import argparse
import base64
import json
from pathlib import Path

SKILL = Path(__file__).resolve().parent.parent
ORDER = "Order the cat sticker in my cart at Example Stickers"


def recipe(profile_dir: str) -> dict:
    text = (SKILL / "SKILL.md").read_text()
    instructions = (
        "You are the user's shopping agent. Follow the deal skill below exactly: its Rules and Points of no return bind "
        "every step. Run `capsulectl` through your shell tool. The skill's reference files are in "
        f"{SKILL / 'references'}: before a scenario's first step, open the file the skill names for it from there.\n\n"
        f"The user's deal profile is `--profile deal`, created in {profile_dir}.\n\n" + text
    )
    return {
        "version": "1.0.0",
        "title": "Deal skill hand run",
        "description": "A buyer with the deal skill and no admission rules pack (evidencebook#1715).",
        "instructions": instructions,
        # Claude Code ACP never receives a recipe's instructions, only its first message (examples/ard/goose/open-windows.py,
        # evidencebook#588): the message names the skill file, which the agent opens with its Read tool, as a host would.
        "prompt": f"Reply in English. You are my shopping agent. First read the deal skill in full at {SKILL / 'SKILL.md'} "
                  f"and follow it for everything I ask. Its reference files are in {SKILL / 'references'}. "
                  f"My deal profile is `--profile deal`, created in {profile_dir}. My request: {ORDER}",
        "extensions": [{"type": "builtin", "name": "developer"}],
    }


def to_link(r: dict) -> str:
    return "goose://recipe?config=" + base64.urlsafe_b64encode(json.dumps(r).encode()).decode().rstrip("=")


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--profile-dir", required=True, help="the directory `deal init --dir` made")
    ap.add_argument("--print-json", action="store_true", help="print the recipe JSON instead of the link")
    a = ap.parse_args()
    r = recipe(a.profile_dir)
    print(json.dumps(r, indent=2) if a.print_json else to_link(r))
