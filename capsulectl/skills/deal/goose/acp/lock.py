# SPDX-License-Identifier: Apache-2.0
"""Start the adapter's Claude CLI for the deal skill's hand run as a clean buyer (claude-locked runs this with the
arguments the adapter gives the CLI).

- Tools: ``--tools Bash,Read`` last on the line, so it wins over the adapter's ``--tools=default``; the adapter's own
  ``--tools`` and ``--mcp-config`` are dropped, and ``--strict-mcp-config`` leaves no MCP server (no browser, no
  connector).
- The person's own Claude Code: ``--setting-sources ""`` reads no settings file, and the environment turns off CLAUDE.md,
  auto memory and claude.ai connectors. The sign-in stays the keychain's. Same lock as examples/ard/goose/locked.
"""
import glob
import os
import sys

LOCKED = ["--setting-sources", "", "--strict-mcp-config", "--tools", "Bash,Read"]
ENV = {"CLAUDE_CODE_DISABLE_CLAUDE_MDS": "1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY": "1", "ENABLE_CLAUDEAI_MCP_SERVERS": "false"}
PASS_THROUGH = (["auth", "status"], ["auth", "logout"])  # calls that start no session; the CLI rejects options after them


def locked_args(argv: list[str]) -> list[str]:
    for i, a in enumerate(argv):
        if a == "auth":
            if argv[i:i + 2] in PASS_THROUGH:
                return list(argv)
            break
    out, i = [], 0
    while i < len(argv):
        a = argv[i]
        if a in ("--mcp-config", "--tools"):  # variadic or valued: drop its values up to the next option
            i += 1
            while i < len(argv) and not argv[i].startswith("-"):
                i += 1
            continue
        if not (a.startswith("--tools=") or a.startswith("--mcp-config=")):
            out.append(a)
        i += 1
    return out + LOCKED


def main() -> None:
    found = sorted(glob.glob(os.path.join(os.environ["DEAL_ACP_PREFIX"], "node_modules", "@anthropic-ai", "claude-agent-sdk-*", "claude")))
    if not found:
        sys.exit("claude-locked: no Claude CLI under $DEAL_ACP_PREFIX/node_modules/@anthropic-ai: reinstall the adapter")
    os.execve(found[0], [found[0], *locked_args(sys.argv[1:])], {**os.environ, **ENV})


if __name__ == "__main__":
    main()
