---
name: check-allowlist
description: The static allow-list check plugin for capsulectl: before a consequential action, run it through `capsulectl record action` and read the answer.
---

# check-allowlist

This is the example check plugin of the `check-plugin/v0` contract (docs/CHECK-PLUGIN.md). It allows the actions named in its pin, asks a person about the ones named with `--ask`, and refuses everything else.

**Read the JSON.** Run `export CAPSULECTL_JSON=1` before the first command. It
matters when your tool runs a command in a terminal: a `capsulectl` that prints
plain lines there prints its JSON object instead, and an older one ignores the
variable. Output that is piped or captured is the same with or without it. A
command that prints text unless given `--json` still needs `--json`.

## Use

Run a consequential action through the check, never around it:

    capsulectl record action --profile NAME --name ACTION [--payload FILE] -- COMMAND [ARG...]

- `allow`: the command ran; the result names the answer capsule and the action record.
- `refuse` (exit 8): the command did not run. Report the reasons; do not retry another way.
- `ask_human` (exit 7): the command did not run. Stop and ask the person; they answer with `capsulectl record answer`, and only then do you rerun the same command with `--approval FILE`. If the rerun says "approval used, command did not run, ask again", stop and ask the person to answer again.

## Must never

- run the action by another route after a refuse or ask_human
- answer an ask_human yourself or reuse an approval
